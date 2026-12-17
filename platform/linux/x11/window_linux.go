package x11

import (
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"time"
	"unsafe"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/common"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/graphics/opengl"
	"github.com/golang-gui/goui/platform/internal/frame"
	"github.com/golang-gui/goui/platform/internal/input"
	"github.com/golang-gui/goui/platform/internal/workarea"
	"github.com/golang-gui/goui/platform/internal/xerrors"
	"github.com/golang-gui/goui/platform/linux/libs/xrandr"
	"github.com/golang-gui/goui/platform/linux/libs/xrender"
	"github.com/golang-gui/goui/platform/linux/libs/xsync"

	"github.com/golang-gui/goui/platform/linux/libs/glx"
	"github.com/golang-gui/goui/platform/linux/libs/xlib"

	"github.com/goexlib/cgo"
)

type Window struct {
	inputClock       input.MillisecondClock
	touches          input.Touches
	xiScroll         bool
	inputRevision    uint64
	gestureID        uint64
	nativePinches    map[int32]nativePinch
	pressedKeys      [256]bool
	pressedShortcuts [256]events.Key
	modifierKeys     [32]byte // separate from XIM-delivered repeat tracking
	wid              xlib.Window
	visual           *xlib.Visual
	depth            int
	transparent      bool
	fb               glx.FBConfig
	cmap             xlib.Colormap
	parent           common.Window
	onEvent          events.EventHandler
	width            int32
	height           int32
	clientOrigin     [2]int
	originKnown      bool
	geometrySerial   uint64 // popup geometry query supersedes older native configurations
	title            string
	gc               xlib.GC
	buttons          events.PointerButtons
	minW             float32      // logical (DIP) minimum size; 0 = unbounded
	minH             float32      // logical (DIP) minimum size; 0 = unbounded
	initialPosition  *[2]int32    // client-origin pixels requested while withdrawn
	im               *inputMethod // this window's IME (nil when none); the key loop consults it
	cursor           *cursor      // this window's cursor capability (nil when none)
	resizeSync       resizeSync
	dnd              *dragService
	paintPending     bool
	paintPacer       frame.Pacer
	paintPeriod      time.Duration
	moveResize       bool // a WM interaction was requested; a raced release must cancel it
	dragPress        bool // an original left press may start moving on native motion
	state            common.WindowState
	hiddenMode       common.WindowState // last observed mode, used only when showing a withdrawn window
	overrideRedirect bool
}

// newNativeWindow creates the X11 InputOutput window shared by both top-level
// windows and popups: it picks a GL-capable visual, creates the colormap, and
// registers the window for event routing. overrideRedirect makes a borderless,
// WM-bypassing surface (popups); width/height is the initial size in pixels.
func newNativeWindow(onEvent events.EventHandler, overrideRedirect bool, width, height int, transparent bool) (*Window, error) {
	win := &Window{
		onEvent:          onEvent,
		state:            common.WindowStateUnknown,
		overrideRedirect: overrideRedirect,
		transparent:      transparent,
	}

	visual := platform.defScreen.RootVisual
	depth := int(platform.defScreen.RootDepth)

	fbConfig := opengl.FBConfig{
		PixelFormat: opengl.DefaultConfig.PixelFormat,
	}
	fbConfig.Transparent = transparent
	if transparent {
		composited, err := platform.composited()
		if err != nil {
			return nil, fmt.Errorf("query X11 composition: %w", err)
		}
		if !composited {
			return nil, fmt.Errorf("transparent surface requires an X11 compositor: %w", common.ErrUnavailable)
		}
	}

	if fb, err := opengl.ChooseGLXFBConfig(fbConfig); err == nil {
		vi := glx.GetVisualFromFBConfig(platform.display, fb)
		if vi != nil {
			defer xlib.Free(vi)

			win.fb = fb
			visual = vi.Visual
			depth = int(vi.Depth)
		}
		// TODO: add error log
	}

	if transparent && win.fb == 0 {
		visual, depth = softwareARGBVisual(), 32
		if visual == nil {
			return nil, fmt.Errorf("ARGB visual: %w", common.ErrUnsupported)
		}
	}
	win.visual, win.depth = visual, depth
	win.cmap = platform.display.CreateColormap(platform.defScreen.Root, visual, xlib.ColormapAllocNone)

	attr := xlib.SetWindowAttributes{
		BorderPixel: 0,
		Colormap:    win.cmap,
		BitGravity:  xlib.NorthWestGravity,
		EventMask: xlib.EventMaskStructureNotify |
			xlib.EventMaskExposure |
			xlib.EventMaskPropertyChange |
			xlib.EventMaskKeyPress |
			xlib.EventMaskKeyRelease |
			xlib.EventMaskFocusChange |
			xlib.EventMaskKeymapState |
			xlib.EventMaskButtonPress |
			xlib.EventMaskButtonRelease |
			xlib.EventMaskPointerMotion |
			xlib.EventMaskEnterWindow |
			xlib.EventMaskLeaveWindow,
	}

	valueMask := uint(xlib.CwBorderPixel | xlib.CwColormap | xlib.CwEventMask | xlib.CwBitGravity)
	if transparent {
		valueMask |= xlib.CwBackPixel
	}
	if overrideRedirect {
		attr.OverrideRedirect = 1
		valueMask |= xlib.CwOverrideRedirect
	}

	win.wid = platform.display.CreateWindow(platform.defScreen.Root,
		0, 0, width, height, 0,
		depth, xlib.WindowClassInputOutput, visual, valueMask, &attr)

	if win.wid == 0 {
		platform.display.FreeColormap(win.cmap)
		return nil, errors.New("create x11 window failed")
	}

	win.selectXInput()
	windowMap[win.wid] = win
	return win, nil
}

func newWindow(size geometry.Size, onEvent events.EventHandler, options common.WindowOptions) (common.Window, error) {
	if err := common.ValidateWindowSize(size); err != nil {
		return nil, err
	}
	if err := options.Validate(); err != nil {
		return nil, err
	}
	if options.Chrome == common.WindowChromeIntegrated {
		return nil, fmt.Errorf("integrated window chrome: %w", common.ErrUnsupported)
	}
	scale := currentScale()
	win, err := newNativeWindow(onEvent, false, physical(size.Width, scale), physical(size.Height, scale), options.Transparent)
	if err != nil {
		return nil, err
	}
	win.applyDecoration(options.Chrome)
	if options.SkipTaskbar {
		// Before mapping, the client supplies initial EWMH states directly.
		// Keep the window WM-managed: taskbar suppression is not a popup role.
		states := []xlib.Atom{platform.atoms._NET_WM_STATE_SKIP_TASKBAR}
		platform.display.ChangeProperty(win.wid, platform.atoms._NET_WM_STATE,
			xlib.AtomAtom, 32, xlib.PropModeReplace, cgo.CSlice(states), len(states))
	}
	win.applyNormalHints()
	win.setApplicationClass()

	// Declare WM protocols for top-level windows before they are mapped. The
	// resize-sync protocol is advertised only after its counter property exists.
	syncEnabled := false
	if platform.resizeSyncAvailable &&
		platform.atoms.WM_PROTOCOLS != 0 &&
		platform.atoms._NET_WM_SYNC_REQUEST != 0 &&
		platform.atoms._NET_WM_SYNC_REQUEST_COUNTER != 0 {
		syncEnabled = win.resizeSync.initialize(
			platform.display,
			win.wid,
			platform.atoms._NET_WM_SYNC_REQUEST_COUNTER,
		)
	}
	if platform.atoms.WM_PROTOCOLS != 0 {
		protocols := []xlib.Atom{platform.atoms.WM_DELETE_WINDOW}
		if syncEnabled {
			protocols = append(protocols, platform.atoms._NET_WM_SYNC_REQUEST)
		}
		platform.display.SetWMProtocols(win.wid, protocols)
	}

	return win, nil
}

func (w *Window) Transparent() bool { return w.transparent }

func (w *Window) NativeHandle() uintptr {
	return uintptr(w.wid)
}

func (w *Window) NativeFBConfig() glx.FBConfig {
	return w.fb
}

func (w *Window) Destroy() {
	w.destroyNative(false)
}

func (w *Window) destroyNative(external bool) {
	if moveResizePress.window == w {
		moveResizePress = nativePress{}
	}
	w.moveResize = false
	if w.wid == 0 {
		return
	}
	w.cancelTouches()
	if w.wid == 0 {
		return
	}
	id := w.wid
	w.wid = 0
	cancelFileDialogs(w)
	w.paintPending = false
	w.paintPacer.Reset()
	w.dragPress = false
	delete(windowMap, id)
	if w.dnd != nil {
		w.dnd.Destroy()
	}

	if w.im != nil {
		w.im.Destroy()
	}
	if w.gc != 0 {
		platform.display.FreeGC(w.gc)
		w.gc = 0
	}
	w.resizeSync.destroy(platform.display)
	if !external {
		platform.display.DestroyWindow(id)
	}
	if w.cmap != 0 {
		platform.display.FreeColormap(w.cmap)
		w.cmap = 0
	}
	platform.display.Flush()
	if w.onEvent != nil {
		w.onEvent(events.DestroyEvent{})
	}
}

func (w *Window) Parent() common.Window {
	return w.parent
}

func (w *Window) SetParent(parent common.Window) error {
	if parent != nil {
		w.parent = parent
		platform.display.SetTransientForHint(w.wid, xlib.Window(parent.NativeHandle()))
	} else {
		w.parent = nil
		platform.display.DeleteProperty(w.wid, xlib.AtomWmTransientFor)
	}
	return nil
}

func (w *Window) Title() string {
	return w.title
}

func (w *Window) SetTitle(title string) (err error) {
	if len(title) != 0 {
		w.title = title
		cTitle := cgo.CStringTemp(title)
		platform.display.ChangeProperty(w.wid, platform.atoms._NET_WM_NAME, platform.atoms.UTF8_STRING, 8,
			xlib.PropModeReplace, cTitle, len(title))
		runtime.KeepAlive(cTitle)
		platform.display.StoreName(w.wid, title)
	} else {
		w.title = ""
		platform.display.DeleteProperty(w.wid, platform.atoms._NET_WM_NAME)
		platform.display.DeleteProperty(w.wid, xlib.AtomWmName)
	}
	return nil
}

func (w *Window) Show() error {
	var err error
	if w.hiddenMode == common.WindowStateFullscreen || w.hiddenMode == common.WindowStateMaximized {
		mode := w.hiddenMode
		w.hiddenMode = common.WindowStateNormal
		err = w.RequestState(mode)
	} else {
		err = w.mapWindow()
	}
	if err != nil {
		return err
	}
	// The WM owns stacking, deiconification and focus policy. CurrentTime (0)
	// is used until there has been native user input; never invent a timestamp
	// or bypass focus-stealing prevention with XSetInputFocus.
	message := activationMessage(w.wid, platform.atoms._NET_ACTIVE_WINDOW, platform.lastUserTime)
	if platform.display.SendEvent(platform.defScreen.Root, false,
		xlib.EventMaskSubstructureRedirect|xlib.EventMaskSubstructureNotify, &message) == 0 {
		return fmt.Errorf("send _NET_ACTIVE_WINDOW failed")
	}
	platform.display.Flush()
	return nil
}

func activationMessage(window xlib.Window, atom xlib.Atom, timestamp xlib.Time) xlib.Event {
	var message xlib.Event
	*message.ClientMessageEvent() = xlib.ClientMessageEvent{
		Type: xlib.ClientMessage, Window: window, MessageType: atom,
		Format: 32, L: [5]int64{1, int64(uint32(timestamp)), 0, 0, 0},
	}
	return message
}

// mapWindow also deiconifies managed windows, without an activation request.
// Popup and explicit state changes share this operation, not Window.Show.
func (w *Window) mapWindow() error {
	if w.wid == 0 {
		return common.ErrUnavailable
	}
	platform.display.MapWindow(w.wid)
	platform.display.Flush()
	return nil
}

func (w *Window) Hide() error {
	w.paintPacer.Reset()
	if w.wid == 0 {
		return common.ErrUnavailable
	}
	if w.overrideRedirect {
		platform.display.UnmapWindow(w.wid)
	} else {
		if state := w.State(); state == common.WindowStateFullscreen || state == common.WindowStateMaximized {
			w.hiddenMode = state
		}
		if platform.display.WithdrawWindow(w.wid, platform.display.DefaultScreen()) == 0 {
			return fmt.Errorf("XWithdrawWindow failed")
		}
	}
	platform.display.Flush()
	return nil
}

func (w *Window) RequestClose() error {
	if w.wid == 0 {
		return nil
	}
	w.emitEvent(events.CloseEvent{})
	return nil
}

func (w *Window) RequestPaint() error {
	if w.wid == 0 || w.state == common.WindowStateHidden || w.state == common.WindowStateMinimized {
		return nil
	}
	if platform.eventLoop == nil {
		w.schedulePaint()
		return nil
	}
	w.paintPacer.Request(w.framePeriod(), platform.eventLoop.Post, w.schedulePaint)
	return nil
}

func (w *Window) schedulePaint() {
	if w == nil || w.wid == 0 || w.paintPending {
		return
	}
	w.paintPending = true
	paint := func() {
		w.paintPending = false
		if w.wid == 0 {
			return
		}
		w.paintPacer.Painted(w.framePeriod())
		w.emitEvent(events.PaintEvent{})
		// Paint callbacks are synchronous. OpenGL has swapped its buffers and the
		// software painter has presented before the callback returns, so this is
		// the common completion point for the EWMH resize handshake. A handler with
		// nothing to paint must also release the WM instead of leaving it waiting.
		w.resizeSync.complete(platform.display)
	}
	if platform.eventLoop != nil {
		platform.eventLoop.Post(paint)
	} else {
		paint()
	}
}

func (w *Window) SetMinSize(width, height float32) {
	if w.wid == 0 {
		return
	}
	// Store logical (DIP) values; physical pixels are derived from the display
	// scale when the hints are written, keeping the hint correct if the scale
	// ever changes (X11 currently uses a static display-global scale).
	w.minW, w.minH = width, height
	w.applyNormalHints()
}

// applyNormalHints writes both logical minimum sizes and any pre-map position,
// so changing one does not erase the other from WM_NORMAL_HINTS.
func (w *Window) applyNormalHints() {
	hints := w.normalHints(currentScale())
	if hints.Flags == 0 {
		platform.display.DeleteProperty(w.wid, xlib.AtomWmNormalHints)
	} else {
		platform.display.SetWMNormalHints(w.wid, &hints)
	}
	platform.display.Flush()
}

func (w *Window) normalHints(scale float32) xlib.SizeHints {
	var hints xlib.SizeHints
	if w.minW > 0 || w.minH > 0 {
		hints.Flags |= xlib.PMinSize
		hints.MinWidth = int32(max(0, w.minW) * scale)
		hints.MinHeight = int32(max(0, w.minH) * scale)
	}
	if p := w.initialPosition; p != nil {
		hints.Flags |= xlib.PPosition | xlib.PWinGravity
		hints.X, hints.Y = p[0], p[1]
		hints.WinGravity = xlib.StaticGravity
	}
	return hints
}

func (w *Window) Draw(img image.Image) error {
	bmp, ok := graphics.ToBitmap(img, graphics.PixelFormatBGRA)
	if !ok {
		bmp = graphics.CopyToBitmap(img, graphics.PixelFormatBGRA, nil)
	}
	return w.drawImage(bmp)
}

var windowMap = map[xlib.Window]*Window{}

func (p *Platform) recordUserTime(event *xlib.Event) {
	if event.AnyEvent().SendEvent != 0 || windowMap[event.AnyEvent().Window] == nil {
		return
	}
	switch event.Type {
	case xlib.ButtonPress:
		p.lastUserTime = event.ButtonEvent().Time
	case xlib.KeyPress:
		p.lastUserTime = event.KeyEvent().Time
	}
}

// TODO: process window event
func handleEvent(event xlib.Event) {
	// Any nested native dispatch expires the previous move/drag authorization.
	moveResizePress = nativePress{}
	if platform != nil && platform.handleXInput(&event) {
		return
	}
	// Capture actual user activity before XIM or drag handling consumes it.
	// Synthetic SendEvent input does not authorize foreground activation.
	if platform != nil {
		platform.recordUserTime(&event)
		if c := platform.clipboard; c != nil && c.ownerEvent != 0 && event.Type == c.ownerEvent &&
			event.AnyEvent().SendEvent == 0 && c.pending != nil && event.AnyEvent().Window == c.pending.requestor {
			c.finish(common.ClipboardData{}, common.ErrClipboardChanged)
			return
		}
	}
	// A native lifetime event must not be swallowed by XIM or drag filtering.
	if event.Type == xlib.DestroyNotify && event.AnyEvent().SendEvent == 0 {
		wid := event.DestroyWindowEvent().Window
		if platform != nil {
			platform.clipboardPeerDestroyed(wid)
		}
		if w := windowMap[wid]; w != nil {
			w.destroyNative(true)
			return
		}
	}
	if platform != nil && platform.randrEvent != 0 && (event.Type == xlib.EventType(platform.randrEvent)+xrandr.ScreenChangeNotify || event.Type == xlib.EventType(platform.randrEvent)+xrandr.Notify) {
		if event.Type == xlib.EventType(platform.randrEvent)+xrandr.ScreenChangeNotify {
			xrandr.UpdateConfiguration(&event)
		}
		platform.refreshKnown = false
		for _, w := range windowMap {
			w.paintPeriod = 0
		}
		return
	}
	if event.Type == xlib.MappingNotify {
		xlib.RefreshKeyboardMapping(event.MappingEvent())
		if platform != nil {
			platform.shortcutLetters = nil
			platform.numLockMask = platform.detectNumLockMask()
			platform.refreshModifierMapping()
		}
		return
	}
	if platform != nil {
		if platform.cursorTheme != nil {
			platform.cursorTheme.handleEvent(&event)
		} else if platform.xsettings != nil {
			platform.xsettings.handleEvent(&event)
		}
	}
	if event.Type == xlib.FocusOut {
		// A keyboard grab can hide releases without changing X input focus.
		if w := windowMap[event.AnyEvent().Window]; w != nil {
			w.pressedKeys = [256]bool{}
			w.pressedShortcuts = [256]events.Key{}
			w.modifierKeys = [32]byte{}
			w.dragPress = false
		}
	}
	if event.Type == xlib.KeymapNotify {
		// Xlib leaves Window=None. This is a keyboard-wide snapshot, queued
		// immediately after FocusIn/EnterNotify, not a query of a later state.
		// Do not seed repeat tracking: a pending XIM forward is still a first press.
		for _, w := range windowMap {
			w.modifierKeys = event.KeymapEvent().KeyVector
		}
	}
	// Give the input method first refusal on every event: during composition it
	// consumes the keys it needs (candidate navigation, preedit editing) and we
	// must drop them. Unconsumed keys fall through to normal handling below.
	filtered := false
	if platform != nil && platform.im != 0 {
		filtered = xlib.FilterEvent(&event, 0)
		// Native callbacks only copy preedit data. Notify GUI after XFilterEvent
		// returns, so a handler may safely reset/destroy its input context.
		flushPreedit()
	}
	var repeat bool
	if event.Type == xlib.KeyPress || event.Type == xlib.KeyRelease {
		ev := event.KeyEvent()
		if w := windowMap[ev.Window]; w != nil {
			repeat = w.trackKey(ev.KeyCode, event.Type == xlib.KeyPress, filtered)
		}
	}
	if filtered {
		return
	}
	if platform != nil && platform.dragSource != nil && platform.dragSource.handleNative(&event) {
		return
	}

	switch event.Type {
	case xlib.ClientMessage:
		ev := event.ClientMessageEvent()
		if window := windowMap[ev.Window]; window != nil && window.dnd != nil && window.dnd.handleClientMessage(ev) {
			return
		}
		if ev.MessageType == platform.atoms.WM_PROTOCOLS && ev.L[0] != 0 {
			if xlib.Atom(ev.L[0]) == platform.atoms.WM_DELETE_WINDOW {
				if window, ok := windowMap[ev.Window]; ok {
					window.emitEvent(events.CloseEvent{})
				}
			} else if xlib.Atom(ev.L[0]) == platform.atoms._NET_WM_SYNC_REQUEST {
				if window, ok := windowMap[ev.Window]; ok {
					window.resizeSync.request(uint32(ev.L[2]), int32(ev.L[3]))
				}
			}
		}
	// ping dnd
	case xlib.ConfigureNotify:
		ev := event.ConfigureEvent()
		if window, ok := windowMap[ev.Window]; ok {
			if window.geometrySerial != 0 && ev.Serial < window.geometrySerial && ev.SendEvent == 0 {
				return
			}
			window.paintPeriod = 0 // moving between native outputs can change the cadence
			sizeChanged := ev.Width != window.width || ev.Height != window.height
			if sizeChanged {
				window.width, window.height = ev.Width, ev.Height
				scale := currentScale()
				window.emitEvent(events.SizeEvent{
					Width:       float32(ev.Width) / scale,
					Height:      float32(ev.Height) / scale,
					PixelWidth:  float32(ev.Width),
					PixelHeight: float32(ev.Height),
				})
			}
			window.observeClientOrigin()
			if window.wid == 0 {
				return
			}
			syncPaint := window.resizeSync.configured()
			if sizeChanged || syncPaint {
				// Full-frame painters must redraw every new drawable extent. This is
				// required even when the WM does not implement resize synchronization.
				window.schedulePaint()
			}
		}

	case xlib.Expose:
		ev := event.ExposeEvent()
		if window, ok := windowMap[ev.Window]; ok {
			window.schedulePaint()
		}
	case xlib.PropertyNotify:
		ev := event.PropertyEvent()
		if platform.clipboard != nil && platform.clipboard.handleProperty(ev) {
			return
		}
		if platform.dragSource != nil && platform.dragSource.handleProperty(ev) {
			return
		}
		if platform.handleDragProperty(ev) {
			return
		}
		if ev.Atom == platform.atoms.WM_STATE || ev.Atom == platform.atoms._NET_WM_STATE {
			if window := windowMap[ev.Window]; window != nil {
				window.notifyState()
			}
		}
	case xlib.MapNotify:
		if window := windowMap[event.MapEvent().Window]; window != nil {
			window.notifyState()
			window.observeClientOrigin()
		}
	case xlib.UnmapNotify:
		if window := windowMap[event.UnmapEvent().Window]; window != nil {
			window.notifyState()
		}
	case xlib.SelectionClear:
		if platform.dragSource != nil && platform.dragSource.handleSelectionClear(event.SelectionClearEvent()) {
			return
		}
		if platform.clipboard != nil {
			platform.clipboard.handleSelectionClear(event.SelectionClearEvent())
		}
	case xlib.SelectionRequest:
		if platform.dragSource != nil && platform.dragSource.handleSelectionRequest(event.SelectionRequestEvent()) {
			return
		}
		if platform.clipboard != nil {
			platform.clipboard.handleSelectionRequest(event.SelectionRequestEvent())
		}
	case xlib.SelectionNotify:
		if platform.handleDragSelection(event.SelectionEvent()) {
			return
		}
		if platform.clipboard != nil {
			platform.clipboard.handleSelectionNotify(event.SelectionEvent())
		}
	case xlib.FocusIn, xlib.FocusOut:
		ev := event.FocusChangeEvent()
		// Grab/ungrab notifications describe temporary input redirection, not
		// a change of the focus window. Normal/WhileGrabbed report real changes.
		if ev.Mode == xlib.NotifyGrab || ev.Mode == xlib.NotifyUngrab {
			break
		}
		if window, ok := windowMap[ev.Window]; ok {
			if event.Type == xlib.FocusOut {
				window.cancelTouches()
			}
			window.emitEvent(events.FocusEvent{Focused: event.Type == xlib.FocusIn})
		}
	case xlib.MotionNotify:
		ev := event.MotionEvent()
		if window, ok := windowMap[ev.Window]; ok {
			window.handlePointerMove(ev)
		}
	case xlib.EnterNotify:
		ev := event.CrossingEvent()
		if window, ok := windowMap[ev.Window]; ok {
			window.handlePointerCrossing(events.PointerEnter, ev)
		}
	case xlib.LeaveNotify:
		ev := event.CrossingEvent()
		if window, ok := windowMap[ev.Window]; ok {
			window.handlePointerCrossing(events.PointerLeave, ev)
		}
	case xlib.ButtonPress:
		ev := event.ButtonEvent()
		if window, ok := windowMap[ev.Window]; ok {
			window.handleButton(events.PointerDown, ev)
		}
	case xlib.ButtonRelease:
		ev := event.ButtonEvent()
		if window, ok := windowMap[ev.Window]; ok {
			window.handleButton(events.PointerUp, ev)
		}
	case xlib.KeyPress:
		ev := event.KeyEvent()
		if window, ok := windowMap[ev.Window]; ok {
			window.handleKey(events.KeyDown, ev, repeat)
		}
	case xlib.KeyRelease:
		ev := event.KeyEvent()
		if window, ok := windowMap[ev.Window]; ok {
			window.handleKey(events.KeyUp, ev, false)
		}
	}
}

func (w *Window) drawImage(img graphics.Bitmap) (err error) {
	if w.wid == 0 {
		return common.ErrUnavailable
	}
	var missing bool
	trap := xerrors.Begin(platform.display, []xlib.ID{xlib.ID(w.wid)}, &missing, xlib.BadWindow, xlib.BadDrawable)
	defer func() {
		trap.End()
		if missing {
			w.destroyNative(true)
			err = common.ErrUnavailable
		}
	}()
	// XCreateImage borrows the pixel address across subsequent XPutImage and
	// XDestroyImage calls. Keep it stable until the native image is released.
	var pixelsPin runtime.Pinner
	if len(img.Pixels) > 0 {
		pixelsPin.Pin(&img.Pixels[0])
	}
	defer pixelsPin.Unpin()
	if w.gc == 0 {
		w.gc = platform.display.CreateGC(xlib.Drawable(w.wid), 0, nil)
		if w.gc == 0 {
			return errors.New("create GC failed")
		}
	}

	width, height := img.Bounds().Dx(), img.Bounds().Dy()

	image := platform.display.CreateImage(w.visual, w.depth, xlib.ImageFormatZPixmap, 0, cgo.CSlice(img.Pixels), width, height, 32, img.Stride)
	if image == nil {
		return errors.New("create XImage failed")
	}
	defer image.Destroy()

	platform.display.PutImage(xlib.Drawable(w.wid), w.gc, image, 0, 0, 0, 0, width, height)
	image.Data = nil
	return nil
}

// Software must not depend on GLX being installed. Xlib owns this visual list
// for the display lifetime. Select the byte layout consumed by our BGRA upload.
func softwareARGBVisual() *xlib.Visual {
	for _, depth := range unsafe.Slice(platform.defScreen.Depths, platform.defScreen.NDepths) {
		if depth.Depth != 32 {
			continue
		}
		visuals := unsafe.Slice(depth.Visuals, depth.NVisuals)
		for i := range visuals {
			v := &visuals[i]
			f := xrender.FindVisualFormat(platform.display, v)
			if f != nil && f.Type == 1 && f.Depth == 32 &&
				f.Direct.Alpha == 24 && f.Direct.AlphaMask == 255 &&
				v.RedMask == 0xff0000 && v.GreenMask == 0xff00 && v.BlueMask == 0xff {
				return v
			}
		}
	}
	return nil
}

// Even None stays managed. No function mask is written: decoration must not
// disable native close, resize, minimize or maximize operations.
// Motif hints are requests, not observations of WM-owned decorations.
func (w *Window) applyDecoration(chrome common.WindowChrome) {
	if chrome != common.WindowChromeNone {
		return
	}
	hints := [5]uintptr{1 << 1} // decorations flag; hints[2] = no decorations
	platform.display.ChangeProperty(w.wid, platform.atoms._MOTIF_WM_HINTS,
		platform.atoms._MOTIF_WM_HINTS, 32, xlib.PropModeReplace, cgo.CSlice(hints[:]), len(hints))
}

func (w *Window) Chrome() common.WindowChrome {
	return common.WindowChromeUnknown
}

func (w *Window) ControlsRect() (geometry.Rectangle, error) {
	if w.wid == 0 {
		return geometry.Rectangle{}, common.ErrUnavailable
	}
	return geometry.Rectangle{}, common.ErrUnsupported
}

func (w *Window) SetControlsPosition(*geometry.Point) error {
	if w.wid == 0 {
		return common.ErrUnavailable
	}
	return common.ErrUnsupported
}

// windowProperty32 reads a bounded ATOM/CARDINAL-style property, copying
// native unsigned longs to protocol uint32s before freeing the Xlib buffer.
// A missing property returns nil, nil. Malformed, truncated or failed queries
// return an error rather than an apparently valid empty state.
func windowProperty32(d xlib.Display, w xlib.Window, property, reqType xlib.Atom, maxItems int) ([]uint32, error) {
	if maxItems <= 0 {
		return nil, fmt.Errorf("property item limit must be positive")
	}
	var (
		actualType         xlib.Atom
		actualFormat       int32
		nitems, bytesAfter uint
		prop               *byte
	)
	status := d.GetWindowProperty(w, property, 0, maxItems, false, reqType,
		&actualType, &actualFormat, &nitems, &bytesAfter, &prop)
	if prop != nil {
		defer xlib.Free(prop)
	}
	if status != 0 {
		return nil, fmt.Errorf("XGetWindowProperty: status %d", status)
	}
	if actualType == xlib.AtomNone {
		return nil, nil
	}
	if actualFormat != 32 || (reqType != xlib.AtomAny && actualType != reqType) ||
		bytesAfter != 0 || nitems > uint(maxItems) || (nitems > 0 && prop == nil) {
		return nil, fmt.Errorf("invalid or oversized X11 property %d (type %d, format %d)", property, actualType, actualFormat)
	}
	data := make([]uint32, int(nitems))
	for i, value := range cgo.GoSliceNTemp[uintptr](cgo.Pointer(prop), int(nitems)) {
		data[i] = uint32(value)
	}
	return data, nil
}

func (w *Window) SetHitTest(func(geometry.Point) common.WindowHit) error {
	if w.wid == 0 {
		return common.ErrUnavailable
	}
	return common.ErrUnsupported
}

func (w *Window) BeginMove() error {
	return w.beginMoveResize(8)
}

func (w *Window) BeginResize(edge common.WindowEdge) error {
	if w.wid == 0 {
		return common.ErrUnavailable
	}
	direction, ok := resizeDirection(edge)
	if !ok {
		return fmt.Errorf("invalid window edge: %d", edge)
	}
	return w.beginMoveResize(direction)
}

func resizeDirection(edge common.WindowEdge) (int64, bool) {
	switch edge {
	case common.WindowEdgeTopLeft:
		return 0, true
	case common.WindowEdgeTop:
		return 1, true
	case common.WindowEdgeTopRight:
		return 2, true
	case common.WindowEdgeRight:
		return 3, true
	case common.WindowEdgeBottomRight:
		return 4, true
	case common.WindowEdgeBottom:
		return 5, true
	case common.WindowEdgeBottomLeft:
		return 6, true
	case common.WindowEdgeLeft:
		return 7, true
	default:
		return 0, false
	}
}

func (w *Window) beginMoveResize(direction int64) error {
	if w.wid == 0 {
		return common.ErrUnavailable
	}
	if w.overrideRedirect {
		return common.ErrUnsupported
	}
	if moveResizePress.window != w {
		return common.ErrUnavailable
	}
	if moveResizePress.motion && direction != 8 {
		return common.ErrUnavailable
	}
	supported, err := windowProperty32(platform.display, platform.defScreen.Root,
		platform.atoms._NET_SUPPORTED, xlib.AtomAtom, 4096)
	if err != nil {
		return err
	}
	if platform.atoms._NET_WM_MOVERESIZE == 0 || !slices.Contains(supported, uint32(platform.atoms._NET_WM_MOVERESIZE)) {
		return common.ErrUnsupported
	}
	event := moveResizePress.event
	// ButtonPress holds an implicit pointer grab. Release it before asking the
	// WM to grab for its native move/resize loop, using the original press time.
	platform.display.UngrabPointer(event.Time)
	if !w.sendMoveResize(&event, direction) {
		return fmt.Errorf("send _NET_WM_MOVERESIZE failed")
	}
	moveResizePress = nativePress{}
	w.dragPress = false
	// The WM may consume the release. Do not keep a stale native button state.
	w.buttons &^= events.PointerButtonLeftDown
	w.moveResize = true
	return nil
}

func moveResizeMessage(window xlib.Window, atom xlib.Atom, event *xlib.ButtonEvent, direction int64) xlib.Event {
	var message xlib.Event
	*message.ClientMessageEvent() = xlib.ClientMessageEvent{
		Type: xlib.ClientMessage, Window: window, MessageType: atom, Format: 32,
		L: [5]int64{int64(event.XRoot), int64(event.YRoot), direction, int64(event.Button), 1},
	}
	return message
}

func (w *Window) sendMoveResize(event *xlib.ButtonEvent, direction int64) bool {
	message := moveResizeMessage(w.wid, platform.atoms._NET_WM_MOVERESIZE, event, direction)
	ok := platform.display.SendEvent(platform.defScreen.Root, false,
		xlib.EventMaskSubstructureRedirect|xlib.EventMaskSubstructureNotify, &message)
	platform.display.Flush()
	return ok != 0
}

func (w *Window) State() (result common.WindowState) {
	if w.wid == 0 {
		return common.WindowStateUnknown
	}
	var missing bool
	trap := xerrors.Begin(platform.display, []xlib.ID{xlib.ID(w.wid)}, &missing, xlib.BadWindow)
	defer func() {
		trap.End()
		if missing {
			w.destroyNative(true)
			result = common.WindowStateUnknown
		}
	}()
	var attrs xlib.WindowAttributes
	if platform.display.GetWindowAttributes(w.wid, &attrs) == 0 {
		return common.WindowStateUnknown
	}
	wm, err := windowProperty32(platform.display, w.wid, platform.atoms.WM_STATE, platform.atoms.WM_STATE, 2)
	if err != nil {
		return common.WindowStateUnknown
	}
	if len(wm) == 0 || (len(wm) == 2 && wm[0] == 0) {
		if attrs.MapState == xlib.IsUnmapped {
			return common.WindowStateHidden
		}
		return common.WindowStateUnknown
	}
	if len(wm) != 2 {
		return common.WindowStateUnknown
	}
	if wm[0] == 3 {
		return common.WindowStateMinimized
	}
	if wm[0] != 1 {
		return common.WindowStateUnknown
	}
	// A normal WM_STATE can be unmapped on another workspace, not Hidden.
	states, err := windowProperty32(platform.display, w.wid, platform.atoms._NET_WM_STATE, xlib.AtomAtom, 4096)
	if err != nil {
		return common.WindowStateUnknown
	}
	return observedPresentation(states, platform.atoms._NET_WM_STATE_MAXIMIZED_HORZ,
		platform.atoms._NET_WM_STATE_MAXIMIZED_VERT, platform.atoms._NET_WM_STATE_FULLSCREEN)
}

func observedPresentation(states []uint32, horizontal, vertical, fullscreen xlib.Atom) common.WindowState {
	if states == nil {
		return common.WindowStateUnknown
	}
	if slices.Contains(states, uint32(fullscreen)) {
		return common.WindowStateFullscreen
	}
	if slices.Contains(states, uint32(horizontal)) && slices.Contains(states, uint32(vertical)) {
		return common.WindowStateMaximized
	}
	return common.WindowStateNormal
}

func (w *Window) RequestState(state common.WindowState) error {
	if w.wid == 0 {
		return common.ErrUnavailable
	}
	switch state {
	case common.WindowStateHidden:
		return w.Hide()
	case common.WindowStateMinimized:
		w.hiddenMode = common.WindowStateNormal
		if platform.display.IconifyWindow(w.wid, platform.display.DefaultScreen()) == 0 {
			return fmt.Errorf("XIconifyWindow failed")
		}
		platform.display.Flush()
		return nil
	case common.WindowStateNormal, common.WindowStateMaximized, common.WindowStateFullscreen:
	default:
		return fmt.Errorf("invalid window state: %d", state)
	}
	supported, err := windowProperty32(platform.display, platform.defScreen.Root, platform.atoms._NET_SUPPORTED, xlib.AtomAtom, 4096)
	if err != nil {
		return err
	}
	has := func(atom xlib.Atom) bool { return atom != 0 && slices.Contains(supported, uint32(atom)) }
	maxSupported := has(platform.atoms._NET_WM_STATE) &&
		has(platform.atoms._NET_WM_STATE_MAXIMIZED_HORZ) && has(platform.atoms._NET_WM_STATE_MAXIMIZED_VERT)
	fullSupported := has(platform.atoms._NET_WM_STATE) && has(platform.atoms._NET_WM_STATE_FULLSCREEN)
	if (state == common.WindowStateMaximized && !maxSupported) ||
		(state == common.WindowStateFullscreen && !fullSupported) {
		return common.ErrUnsupported
	}
	w.hiddenMode = common.WindowStateNormal
	// ADD/REMOVE are idempotent, unlike TOGGLE. Submit the explicit target even
	// when it matches today's observation: an earlier request may still be
	// queued at the WM and must not override this newer target.
	// Validate support before mapping. X requests stay ordered: map/deiconify
	// first, then request the explicit target rather than historical restore.
	if err := w.mapWindow(); err != nil {
		return err
	}
	// Leave fullscreen before setting the next presentation. A WM may restore
	// its pre-fullscreen state on exit, discarding a maximize request sent first.
	if fullSupported && state != common.WindowStateFullscreen {
		if err := w.sendWMState(false, platform.atoms._NET_WM_STATE_FULLSCREEN, 0); err != nil {
			return err
		}
	}
	if maxSupported {
		if err := w.sendWMState(state == common.WindowStateMaximized,
			platform.atoms._NET_WM_STATE_MAXIMIZED_HORZ, platform.atoms._NET_WM_STATE_MAXIMIZED_VERT); err != nil {
			return err
		}
	}
	if fullSupported && state == common.WindowStateFullscreen {
		if err := w.sendWMState(true, platform.atoms._NET_WM_STATE_FULLSCREEN, 0); err != nil {
			return err
		}
	}
	platform.display.Flush()
	return nil
}

func (w *Window) sendWMState(add bool, first, second xlib.Atom) error {
	var action int64
	if add {
		action = 1
	}
	var ev xlib.Event
	*ev.ClientMessageEvent() = xlib.ClientMessageEvent{
		Type: xlib.ClientMessage, Window: w.wid, MessageType: platform.atoms._NET_WM_STATE,
		Format: 32, L: [5]int64{action, int64(first), int64(second), 1, 0},
	}
	if platform.display.SendEvent(platform.defScreen.Root, false,
		xlib.EventMaskSubstructureRedirect|xlib.EventMaskSubstructureNotify, &ev) == 0 {
		return fmt.Errorf("send _NET_WM_STATE failed")
	}
	return nil
}

func (w *Window) notifyState() {
	state := w.State()
	if state == common.WindowStateHidden || state == common.WindowStateMinimized {
		w.paintPacer.Reset()
		w.cancelTouches()
	}
	if state != w.state {
		w.state = state
		w.emitEvent(events.StateEvent{State: state})
	}
}

// A reparenting WM can report frame-relative or synthetic root-relative
// ConfigureNotify positions. Compare the actual client origin in one space.
func (w *Window) observeClientOrigin() {
	if w.overrideRedirect || w.wid == 0 {
		return
	}
	x, y, ok := platform.display.TranslateCoordinatesChecked(w.wid, platform.defScreen.Root, 0, 0)
	if !ok {
		return
	}
	origin := [2]int{x, y}
	moved := w.originKnown && w.clientOrigin != origin
	w.clientOrigin, w.originKnown = origin, true
	if moved {
		w.emitEvent(events.WindowMoveEvent{})
	}
}

func (w *Window) Position(relativeTo common.Window) (geometry.Point, error) {
	if w.wid == 0 || platform == nil || platform.display == 0 {
		return geometry.Point{}, common.ErrUnavailable
	}
	var offset geometry.Point
	if relativeTo == nil {
		area, err := w.WorkAreaAt(geometry.Point{})
		if err != nil {
			return geometry.Point{}, err
		}
		offset, relativeTo = area.Pos, w
	}
	reference, ok := relativeTo.(*Window)
	if !ok {
		return geometry.Point{}, common.ErrUnsupported
	}
	if reference == nil || reference.wid == 0 {
		return geometry.Point{}, common.ErrUnavailable
	}
	d, root := platform.display, platform.defScreen.Root
	x, y, ok := d.TranslateCoordinatesChecked(w.wid, root, 0, 0)
	if !ok {
		return geometry.Point{}, common.ErrUnavailable
	}
	ox, oy := x, y
	if reference != w {
		ox, oy, ok = d.TranslateCoordinatesChecked(reference.wid, root, 0, 0)
		if !ok {
			return geometry.Point{}, common.ErrUnavailable
		}
	}
	scale := float64(currentScale())
	return geometry.Point{
		X: float32((float64(x)-float64(ox))/scale) - offset.X,
		Y: float32((float64(y)-float64(oy))/scale) - offset.Y,
	}, nil
}

func (w *Window) SetPosition(relativeTo common.Window, position geometry.Point) error {
	if err := workarea.ValidatePoint(position); err != nil {
		return err
	}
	if w.wid == 0 || platform == nil || platform.display == 0 {
		return common.ErrUnavailable
	}
	if relativeTo == nil {
		area, err := w.WorkAreaAt(geometry.Point{})
		if err != nil {
			return err
		}
		position.X += area.X
		position.Y += area.Y
		relativeTo = w
	}
	reference, ok := relativeTo.(*Window)
	if !ok {
		return common.ErrUnsupported
	}
	if reference == nil || reference.wid == 0 {
		return common.ErrUnavailable
	}
	d, root := platform.display, platform.defScreen.Root
	ox, oy, ok := d.TranslateCoordinatesChecked(reference.wid, root, 0, 0)
	if !ok {
		return common.ErrUnavailable
	}
	scale := float64(currentScale())
	x, y, err := workarea.NativePosition(float64(ox)+float64(position.X)*scale,
		float64(oy)+float64(position.Y)*scale)
	if err != nil {
		return err
	}
	wm, err := windowProperty32(d, w.wid, platform.atoms.WM_STATE, platform.atoms.WM_STATE, 2)
	if err != nil {
		return err
	}
	var attrs xlib.WindowAttributes
	if d.GetWindowAttributes(w.wid, &attrs) == 0 {
		return common.ErrUnavailable
	}
	if w.overrideRedirect || attrs.MapState == xlib.IsUnmapped && (len(wm) == 0 || wm[0] == 0) {
		// Core ConfigureWindow carries signed 16-bit coordinates, unlike EWMH.
		if x < math.MinInt16 || x > math.MaxInt16 || y < math.MinInt16 || y > math.MaxInt16 {
			return fmt.Errorf("initial window position outside X11 coordinate range: (%d, %d)", x, y)
		}
		// StaticGravity keeps the requested client origin when the WM adds
		// decoration. No future frame extents need to be guessed or awaited.
		if !w.overrideRedirect {
			w.initialPosition = &[2]int32{x, y}
			w.applyNormalHints()
		}
		d.MoveWindow(w.wid, int(x), int(y))
		d.Flush()
		return nil
	}
	atom := platform.atoms._NET_MOVERESIZE_WINDOW
	supported, err := windowProperty32(d, root, platform.atoms._NET_SUPPORTED, xlib.AtomAtom, 4096)
	if err != nil {
		return err
	}
	if atom == 0 || !slices.Contains(supported, uint32(atom)) {
		return common.ErrUnsupported
	}
	message := positionMessage(w.wid, atom, x, y)
	if d.SendEvent(root, false, xlib.EventMaskSubstructureRedirect|xlib.EventMaskSubstructureNotify, &message) == 0 {
		return fmt.Errorf("send _NET_MOVERESIZE_WINDOW failed")
	}
	d.Flush()
	return nil
}

func positionMessage(window xlib.Window, atom xlib.Atom, x, y int32) xlib.Event {
	var message xlib.Event
	*message.ClientMessageEvent() = xlib.ClientMessageEvent{
		Type: xlib.ClientMessage, Window: window, MessageType: atom, Format: 32,
		// Static gravity: client origin. Only x/y change; source 1 = application.
		L: [5]int64{xlib.StaticGravity | 1<<8 | 1<<9 | 1<<12, int64(x), int64(y)},
	}
	return message
}

func (w *Window) WorkAreaAt(point geometry.Point) (geometry.Rectangle, error) {
	if err := workarea.ValidatePoint(point); err != nil {
		return geometry.Rectangle{}, err
	}
	if w.wid == 0 || platform == nil || platform.display == 0 {
		return geometry.Rectangle{}, common.ErrUnavailable
	}
	d, root := platform.display, platform.defScreen.Root
	major, minor, ok := xrandr.QueryVersion(d)
	if !ok || major < 1 || major == 1 && minor < 5 {
		return geometry.Rectangle{}, common.ErrUnsupported
	}
	monitors, count := xrandr.GetMonitors(d, root, true)
	if monitors == nil {
		return geometry.Rectangle{}, common.ErrUnavailable
	}
	defer xrandr.FreeMonitors(monitors)
	if count <= 0 || count > 4096 {
		return geometry.Rectangle{}, common.ErrUnavailable
	}
	ox, oy, translated := d.TranslateCoordinatesChecked(w.wid, root, 0, 0)
	if !translated {
		return geometry.Rectangle{}, common.ErrUnavailable
	}
	scale := currentScale()
	bounds := make([]geometry.Rectangle, count)
	for i, m := range unsafe.Slice(monitors, int(count)) {
		bounds[i] = geometry.Rect(float32(m.X)/scale-float32(ox)/scale, float32(m.Y)/scale-float32(oy)/scale,
			float32(m.Width)/scale, float32(m.Height)/scale)
	}
	index := workarea.Nearest(bounds, point)
	if index < 0 {
		return geometry.Rectangle{}, common.ErrUnavailable
	}
	if w.State() == common.WindowStateFullscreen {
		var attrs xlib.WindowAttributes
		if d.GetWindowAttributes(w.wid, &attrs) == 0 {
			return geometry.Rectangle{}, common.ErrUnavailable
		}
		client := geometry.Rect(0, 0, float32(attrs.Width)/scale, float32(attrs.Height)/scale)
		// Fullscreen bypasses desktop struts only on displays occupied by this
		// window. Queries on another display retain its ordinary work area.
		if index == workarea.Nearest(bounds, client.Center()) || bounds[index].Intersect(client) == bounds[index] {
			return bounds[index], nil
		}
	}
	supported, err := windowProperty32(d, root, platform.atoms._NET_SUPPORTED, xlib.AtomAtom, 4096)
	if err != nil {
		return geometry.Rectangle{}, err
	}
	read := func(name string, limit int) ([]uint32, error) {
		atom := d.InternAtom(name, true)
		if atom == 0 || !slices.Contains(supported, uint32(atom)) {
			return nil, common.ErrUnsupported
		}
		values, err := windowProperty32(d, root, atom, xlib.AtomCardinal, limit)
		if err != nil {
			return nil, err
		}
		if len(values) == 0 {
			return nil, common.ErrUnavailable
		}
		return values, nil
	}
	desktop, err := read("_NET_CURRENT_DESKTOP", 1)
	if err != nil {
		return geometry.Rectangle{}, err
	}
	areas, err := read("_NET_WORKAREA", 16384)
	if err != nil {
		return geometry.Rectangle{}, err
	}
	area, err := desktopWorkArea(desktop[0], areas)
	if err != nil {
		return geometry.Rectangle{}, err
	}
	// EWMH 3.9 already specifies workarea relative to the desktop viewport.
	// RandR geometry and XTranslateCoordinates are root/viewport coordinates;
	// subtracting _NET_DESKTOP_VIEWPORT here would apply the offset twice.
	area.X, area.Y = (area.X-float32(ox))/scale, (area.Y-float32(oy))/scale
	area.Width, area.Height = area.Width/scale, area.Height/scale
	result := area.Intersect(bounds[index])
	if !workarea.Valid(result) {
		return geometry.Rectangle{}, common.ErrUnavailable
	}
	return result, nil
}

// setApplicationClass runs only for managed top-level windows, before mapping.
// WM_CLASS is desktop identity, not icon pixels; StartupWMClass in the installed
// desktop entry should match res_class exactly.
func (w *Window) setApplicationClass() {
	class := platform.appId
	if class == "" {
		class = platform.instanceName
	}
	name := cgo.CStringTemp(platform.instanceName)
	className := cgo.CStringTemp(class)
	hint := xlib.ClassHint{ResName: (*byte)(name), ResClass: (*byte)(className)}
	platform.display.SetClassHint(w.wid, &hint)
	runtime.KeepAlive(name)
	runtime.KeepAlive(className)
}

func desktopWorkArea(desktop uint32, areas []uint32) (geometry.Rectangle, error) {
	if len(areas)%4 != 0 || uint64(desktop) >= uint64(len(areas)/4) {
		return geometry.Rectangle{}, fmt.Errorf("invalid EWMH workarea for desktop %d: %w", desktop, common.ErrUnavailable)
	}
	a := areas[int(desktop)*4:][:4]
	r := geometry.Rect(float32(a[0]), float32(a[1]), float32(a[2]), float32(a[3]))
	if !workarea.Valid(r) {
		return geometry.Rectangle{}, common.ErrUnavailable
	}
	return r, nil
}

var _ common.WindowManagement = (*Window)(nil)

func (w *Window) SurfaceState() common.SurfaceState {
	return common.SurfaceState{Ready: w.NativeHandle() != 0, Generation: 1}
}

// X11 has no mandatory per-window frame callback. Pace explicit requests using
// the intersecting output's current mode, without claiming compositor/VRR sync.
type refreshMonitor struct {
	x, y, width, height int32
	hz                  float64
}

func (w *Window) framePeriod() time.Duration {
	if w.paintPeriod != 0 {
		return w.paintPeriod
	}
	w.paintPeriod = frame.Interval(0)
	p := platform
	if p == nil || p.randrEvent == 0 || w.wid == 0 {
		return w.paintPeriod
	}
	if !p.refreshKnown {
		p.refreshKnown = true
		p.refreshMonitors = nil
		r := xrandr.GetScreenResourcesCurrent(p.display, p.defScreen.Root)
		if r != nil {
			defer xrandr.FreeScreenResources(r)
			if r.NCrtc >= 0 && r.NCrtc < 1024 && r.NMode >= 0 && r.NMode < 65536 {
				for _, id := range unsafe.Slice(r.Crtcs, int(r.NCrtc)) {
					c := xrandr.GetCrtcInfo(p.display, r, id)
					if c == nil {
						continue
					}
					if c.Mode != 0 {
						for _, m := range unsafe.Slice(r.Modes, int(r.NMode)) {
							if m.ID == c.Mode && m.HTotal > 0 && m.VTotal > 0 && m.DotClock > 0 {
								hz := float64(m.DotClock) / float64(m.HTotal) / float64(m.VTotal)
								if m.ModeFlags&xrandr.Interlace != 0 {
									hz *= 2
								}
								if m.ModeFlags&xrandr.DoubleScan != 0 {
									hz /= 2
								}
								p.refreshMonitors = append(p.refreshMonitors, refreshMonitor{c.X, c.Y, int32(c.Width), int32(c.Height), hz})
							}
						}
					}
					xrandr.FreeCrtcInfo(c)
				}
			}
		}
	}
	x, y, ok := p.display.TranslateCoordinatesChecked(w.wid, p.defScreen.Root, 0, 0)
	if !ok {
		return w.paintPeriod
	}
	var best int64
	for _, m := range p.refreshMonitors {
		area := int64(max(0, min(int64(x)+int64(w.width), int64(m.x)+int64(m.width))-max(int64(x), int64(m.x)))) * max(0, min(int64(y)+int64(w.height), int64(m.y)+int64(m.height))-max(int64(y), int64(m.y)))
		if area > best {
			best = area
			w.paintPeriod = frame.Interval(m.hz)
		}
	}
	return w.paintPeriod
}

type resizeSyncState uint8

const (
	resizeSyncNone resizeSyncState = iota
	resizeSyncWaitConfigure
	resizeSyncWaitPaint
)

// resizeSync owns the EWMH _NET_WM_SYNC_REQUEST state for one top-level
// window. It deliberately stays in the X11 layer: renderers only need to
// finish presenting before the synchronous PaintEvent callback returns.
type resizeSync struct {
	counter xsync.Counter
	value   xsync.Value
	state   resizeSyncState
}

func (s *resizeSync) initialize(display xlib.Display, window xlib.Window, property xlib.Atom) bool {
	if display == 0 || window == 0 || property == 0 || s.counter != 0 {
		return false
	}

	s.counter = xsync.CreateCounter(display, xsync.Value{})
	if s.counter == 0 {
		return false
	}

	// XChangeProperty's format is 32 bits on the wire, but Xlib expects each
	// format-32 element to occupy a native-long slot in client memory.
	counter := uintptr(s.counter)
	display.ChangeProperty(
		window,
		property,
		xlib.AtomCardinal,
		32,
		xlib.PropModeReplace,
		cgo.Pointer(&counter),
		1,
	)
	return true
}

func (s *resizeSync) request(lo uint32, hi int32) {
	if s.counter == 0 {
		return
	}
	s.value = xsync.Value{Lo: lo, Hi: hi}
	s.state = resizeSyncWaitConfigure
}

// configured pairs the most recently received sync request with its following
// ConfigureNotify, as required by EWMH. It reports whether a paint is needed to
// complete the handshake.
func (s *resizeSync) configured() bool {
	if s.state != resizeSyncWaitConfigure {
		return false
	}
	s.state = resizeSyncWaitPaint
	return true
}

func (s *resizeSync) finishPaint() (xsync.Counter, xsync.Value, bool) {
	if s.state != resizeSyncWaitPaint {
		return 0, xsync.Value{}, false
	}
	value := s.value
	s.value = xsync.Value{}
	s.state = resizeSyncNone
	if s.counter == 0 {
		return 0, xsync.Value{}, false
	}
	return s.counter, value, true
}

func (s *resizeSync) complete(display xlib.Display) {
	counter, value, ok := s.finishPaint()
	if !ok {
		return
	}
	xsync.SetCounter(display, counter, value)
	// Paint tasks run after the native-event drain, so there may be no later X11
	// event processing to flush the acknowledgement promptly.
	display.Flush()
}

func (s *resizeSync) destroy(display xlib.Display) {
	counter := s.counter
	*s = resizeSync{}
	if counter != 0 {
		xsync.DestroyCounter(display, counter)
	}
}

// X11 has no per-window scale factor. We derive a single display-global scale
// and cache it. Dynamic changes (XSETTINGS/Xft.dpi updates) are not yet
// applied to window geometry. Settings and cursors share an X11 subscription;
// TODO(hidpi): dynamic scale change -> synthesize SizeEvent.
var scaleCache struct {
	once  sync.Once
	value float32
}

// currentScale returns the display-global logical->physical scale factor.
func currentScale() float32 {
	scaleCache.once.Do(func() {
		scaleCache.value = detectScale()
	})
	return scaleCache.value
}

// physical converts a logical size to a physical pixel count, clamped to >= 1.
func physical(logical, scale float32) int {
	if p := int(logical * scale); p >= 1 {
		return p
	}
	return 1
}

func detectScale() float32 {
	// Explicit override via environment variable.
	if scale := common.GetPreferScale(); scale > 0 {
		return scale
	}
	// Explicit override, honoring the common GDK_SCALE convention.
	if v := os.Getenv("GDK_SCALE"); v != "" {
		if f, err := strconv.ParseFloat(v, 32); err == nil && f > 0 {
			return float32(f)
		}
	}

	// Read native XSETTINGS directly. Window scale remains a startup snapshot;
	// dynamic geometry scaling is a separate contract.
	if platform != nil && platform.display != 0 {
		if dpi, err := platform.desktopSettings().integer("Xft/DPI"); err == nil && dpi > 0 {
			return float32(dpi) / 1024 / 96
		}
		resources := platform.display.InternAtom("RESOURCE_MANAGER", false)
		data := cursorProperty(platform.display, platform.display.DefaultRootWindow(), resources, xlib.AtomString)
		if db := xlib.GetStringDatabase(string(data)); db != 0 {
			defer db.Destroy()
			if value, ok := db.GetResource("Xft.dpi", "Xft.Dpi"); ok {
				if dpi, err := strconv.ParseFloat(value, 32); err == nil && dpi > 0 && !math.IsInf(dpi, 0) {
					return float32(dpi) / 96
				}
			}
		}
	}

	// 96dpi = 1x is the X11 baseline fact, not an invented default.
	return 1
}
