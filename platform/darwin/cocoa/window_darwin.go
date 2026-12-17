package cocoa

import (
	"fmt"
	"image"
	"time"

	"github.com/ebitengine/purego/objc"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/common"
	darwinframe "github.com/golang-gui/goui/platform/darwin/internal/frame"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/internal/frame"
	"github.com/golang-gui/goui/platform/internal/input"
	"github.com/golang-gui/goui/platform/internal/workarea"

	. "github.com/golang-gui/goui/platform/darwin/frameworks/appkit"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/core_foundation"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/core_graphics"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/foundation"
	"github.com/golang-gui/goui/platform/darwin/frameworks/quartzcore"

	"github.com/goexlib/mathx"
)

type Window struct {
	touches           input.Touches
	touchRecognizer   NSGestureRecognizer
	nativeTouchPoints map[uint64]NSPoint
	touchPosition     NSPoint
	inputRevision     uint64
	gestureID         uint64
	gestureActive     bool
	gestureExplicit   bool

	window           NSWindow
	scaleOverride    float32 // captured at creation; 0 follows native backing scale
	delegate         NSWindowDelegate
	view             NSView
	trackingArea     NSTrackingArea
	onEvent          events.EventHandler
	displayLink      darwinframe.DisplayLink
	displayLinkTried bool
	paintPacer       frame.Pacer
	paintTime        time.Time
	paintQueued      bool // one native invalidation awaiting the main run loop
	closed           bool
	closing          bool // AppKit is already inside close; do not call it recursively
	destroying       bool
	menuHost         bool
	clientOrigin     NSPoint
	originKnown      bool

	parent    common.Window
	buttons   events.PointerButtons
	minWidth  float32
	minHeight float32

	im                  *inputMethod // this window's IME (nil when none); keyDown routes to it
	cursor              *cursor      // this window's cursor capability (nil when none)
	state               common.WindowState
	stateRequest        bool // guard reentrant target-state requests during native callbacks
	stateTarget         common.WindowState
	statePending        bool
	stateAwaiting       bool // native fullscreen/miniaturization completion is asynchronous
	stateAwaitingTarget common.WindowState
	minimizedFullscreen bool // restoration bookkeeping, never an observed state
	stateRevision       uint64
	stateQueued         bool
	fullscreenStyle     *NSWindowStyleMask // temporary native Resizable support for borderless fullscreen

	controlsPosition             *windowControlsPosition // value-only preference/defaults; no retained NSButton references
	controlsFullscreenTransition bool                    // native will/did/failure notifications, not requested state

	transparent   bool
	resize        *windowResize
	resizeRelease bool // consume the matching up even when a resize is cancelled
	dnd           *dragService
	menu          *nativeMenu // owned by this window; AppKit installs it as needed
	dragDown      NSEvent     // retained mouse-down event required by AppKit's dragging API
}

var _ common.WindowAppearance = (*Window)(nil)

// newNativeWindow creates the NSWindow shared by top-level windows and popups:
// it allocates the delegate/view, initializes the window with the given style
// and rect, wires the content view and delegate, and registers it for event
// routing. Callers apply role-specific setup (collection behavior / level).
func newNativeWindow(onEvent events.EventHandler, class NSWindowClass, styleMask NSWindowStyleMask, rect NSRect, transparent bool, scaleOverride float32) *Window {
	win := &Window{
		onEvent:       onEvent,
		state:         common.WindowStateUnknown,
		transparent:   transparent,
		scaleOverride: scaleOverride,
		menuHost:      class == windowClass,
	}
	AutoReleasePool(func() {
		win.delegate = delegateClass.Alloc()
		win.view = viewClass.Alloc().Init()

		win.window = class.Alloc().InitWith(rect, styleMask, NSBackingStoreBuffered, false)
		// Window owns its allocation, including when native code closes it first.
		win.window.SetReleasedWhenClosed(false)
		if transparent {
			win.window.SetOpaque(false)
			win.window.SetBackgroundColor(NSColorClassId.ClearColor())
		}
		if styleMask&NSWindowStyleMaskFullSizeContentView != 0 {
			// Keep the native frame and traffic lights. Only the title/background
			// are removed; the ordinary content view paints underneath them.
			win.window.SetTitleVisibility(NSWindowTitleHidden)
			win.window.SetTitlebarAppearsTransparent(true)
		}

		win.window.SetContentView(win.view)
		win.installTouch()
		// Window creation takes GOUI logical units. Match its point size to the
		// effective scale before publishing the initial backing dimensions.
		if class == popupClass {
			// Use this popup's backing scale before publishing its initial size.
			// Ordinary windows retain their existing native sizing behavior.
			win.window.SetContentSize(win.popupContentSize(float32(rect.Size.Width), float32(rect.Size.Height)))
		} else if styleMask&NSWindowStyleMaskFullSizeContentView != 0 || win.pointsPerLogicalUnit() != 1 {
			// Full-size content includes the titlebar area. Set the content view
			// size explicitly; do not add a guessed titlebar height to the request.
			win.window.SetContentSize(win.logicalContentSize(float32(rect.Size.Width), float32(rect.Size.Height)))
		}
		win.window.MakeFirstResponder(win.view.NSResponder)
		win.window.SetDelegate(win.delegate)
		// NSTrackingMouseMoved delivers motion to the tracking-area owner.
		// Leave acceptsMouseMovedEvents at its default (false): enabling the
		// separate first-responder path duplicates in-view motion and can also
		// deliver motion outside the view. Mouse-down/drag/up do not need it.
		win.window.SetRestorable(false)
	})
	windowMap[win.window] = win
	win.updateTrackingArea()
	win.sendCreatedEvents()
	return win
}

func newWindow(size geometry.Size, onEvent events.EventHandler, options common.WindowOptions) (*Window, error) {
	if err := common.ValidateWindowSize(size); err != nil {
		return nil, err
	}
	if err := options.Validate(); err != nil {
		return nil, err
	}
	styleMask := windowStyle(options)
	// SkipTaskbar needs no per-window mutation on AppKit: the Dock represents
	// the application. Keep the ordinary key-window class, activation policy
	// and native minimization behavior; do not turn this window into a popup.

	// newNativeWindow converts the requested logical content size to points.
	win := newNativeWindow(onEvent, windowClass, styleMask, NSMakeRect(0, 0, CGFloat(size.Width), CGFloat(size.Height)), options.Transparent, common.GetPreferScale())

	AutoReleasePool(func() {
		win.window.SetCollectionBehavior(NSWindowCollectionBehaviorManaged | NSWindowCollectionBehaviorFullScreenPrimary)
		// AppKit does not choose a default position for an explicit (0, 0)
		// content rect. Place ordinary windows while hidden; later SetPosition
		// requests override this, and Show must preserve their current position.
		win.window.Center()
		win.observeClientOrigin()
	})
	return win, nil
}

func (w *Window) Transparent() bool { return w.transparent }

func (w *Window) NativeHandle() uintptr {
	if w.closed {
		return 0
	}
	return uintptr(w.window.ID)
}

func (w *Window) Destroy() {
	if w.destroying || !w.window.Valid() {
		return
	}
	w.destroying = true
	w.cancelTouches()
	if platform != nil && platform.menus != nil && platform.menus.current == w {
		platform.menus.setWindow(nil)
	}
	if w.menu != nil {
		w.menu.destroy()
		w.menu = nil
	}
	cancelFileDialogs(w)
	defer func() { w.destroying = false }()
	notify := !w.closed
	w.closed, w.paintQueued = true, false
	w.displayLink.Destroy()
	w.paintPacer.Reset()
	if w.dnd != nil {
		w.dnd.Destroy()
	}
	w.clearDragDown()
	w.resize = nil
	w.controlsPosition = nil
	if movePress.window == w {
		movePress = nativePress{}
	}
	if !w.window.Valid() {
		return
	}

	AutoReleasePool(func() {
		delete(windowMap, w.window)
		if w.trackingArea.Valid() {
			w.view.RemoveTrackingArea(w.trackingArea)
			w.trackingArea = NSTrackingArea{}
		}
		w.window.OrderOut(0)
		w.window.SetDelegate(NSWindowDelegate{})
		w.delegate.Release()
		delete(touchWindows, w.touchRecognizer)
		w.touchRecognizer.Release()
		w.touchRecognizer = NSGestureRecognizer{}
		w.view.Release()
		if !w.closing {
			w.window.Close()
		}
		w.window.Release()
		w.window = NSWindow{}
		w.delegate = NSWindowDelegate{}
		w.view = NSView{}
	})
	if notify && w.onEvent != nil {
		w.onEvent(events.DestroyEvent{})
	}
}

func (w *Window) Parent() common.Window {
	return w.parent
}

func (w *Window) SetParent(parent common.Window) error {
	AutoReleasePool(func() {
		if w.parent != parent {
			if w.parent != nil {
				var window NSWindow
				window.ID = ID(w.parent.NativeHandle())
				window.RemoveChildWindow(w.window)
			}
			if parent != nil {
				var window NSWindow
				window.ID = ID(parent.NativeHandle())
				window.AddChildWindow(w.window, NSWindowAbove)
			}
			w.parent = parent
		}
	})
	return nil
}

func (w *Window) Title() (v string) {
	AutoReleasePool(func() {
		v = w.window.Title()
	})
	return
}

func (w *Window) SetTitle(title string) (err error) {
	AutoReleasePool(func() {
		w.window.SetTitle(title)
		w.updateControlsPosition()
	})
	return nil
}

func (w *Window) SetAppearance(mode common.WindowAppearanceMode) (err error) {
	if w.closed || w.destroying || !w.window.Valid() {
		return common.ErrUnavailable
	}
	if err := mode.Validate(); err != nil {
		return err
	}
	native := w.window
	if !native.RespondsToSelector("setAppearance:") {
		return common.ErrUnsupported
	}
	AutoReleasePool(func() {
		var appearance NSAppearance // nil inherits the AppKit appearance
		if mode != common.WindowAppearanceSystem {
			name := NSAppearanceNameAqua
			if mode == common.WindowAppearanceDark {
				name = NSAppearanceNameDarkAqua
			}
			appearance = NSAppearanceClassId.AppearanceNamed(name)
			if !appearance.Valid() {
				err = common.ErrUnsupported
				return
			}
		}
		native.Retain()
		defer native.Release()
		native.SetAppearance(appearance)
		if !w.closed && !w.destroying && w.window.Valid() {
			// AppKit can lay out the titlebar again when its appearance changes.
			// Restore the requested placement on the resulting native controls.
			w.updateControlsPosition()
		}
	})
	if w.closed || w.destroying || !w.window.Valid() {
		return common.ErrUnavailable
	}
	return err
}

func (w *Window) Show() (err error) {
	if w.closed || !w.window.Valid() {
		return common.ErrUnavailable
	}
	AutoReleasePool(func() {
		// AppKit notifications can reenter Go and destroy this window. Keep the
		// native receiver alive, and stop after callbacks end its GUI lifetime.
		native := w.window
		native.Retain()
		defer native.Release()
		if w.minimizedFullscreen {
			err = w.RequestState(common.WindowStateFullscreen)
			if err != nil {
				return
			}
		} else if native.IsMiniaturized() {
			native.Deminiaturize(0)
		}
		if w.closed || !w.window.Valid() {
			err = common.ErrUnavailable
			return
		}
		NSApp.ActivateIgnoringOtherApps(true)
		if w.closed || !w.window.Valid() {
			err = common.ErrUnavailable
			return
		}
		native.MakeKeyAndOrderFront(0)
		if w.closed || !w.window.Valid() {
			err = common.ErrUnavailable
			return
		}
		w.updateControlsPosition()
		// The content view became first responder during creation. Repeated
		// Show must not reset native editing or the logical widget focus.
	})
	return err
}

func (w *Window) Hide() error {
	w.paintTime = time.Time{}
	w.displayLink.Cancel()
	w.paintPacer.Reset()
	w.resize = nil
	if w.closed || !w.window.Valid() {
		return nil
	}
	AutoReleasePool(func() {
		w.window.OrderOut(0)
	})
	return nil
}

func (w *Window) RequestClose() error {
	if w.closed || !w.window.Valid() {
		return nil
	}

	// Programmatic close still uses the vetoable notification when the native
	// close button is disabled/absent. PerformClose would only beep in that case.
	w.emitEvent(events.CloseEvent{})
	return nil
}

func (w *Window) RequestPaint() error {
	if w.closed || !w.window.Valid() {
		return nil
	}
	if !w.displayLinkTried {
		w.displayLinkTried = true
		if w.window.RespondsToSelector("displayLinkWithTarget:selector:") {
			w.displayLink.Init(func(target NSObject, selector objc.SEL) quartzcore.CADisplayLink {
				return w.window.DisplayLinkWithTarget(target, selector)
			})
		}
	}
	if w.displayLink.Ready() {
		w.displayLink.Request(func(at time.Time) { w.paintTime = at; w.schedulePaint() })
	} else if platform.loop != nil {
		hz := 0.0
		if screen := w.window.Screen(); screen.Valid() && screen.RespondsToSelector("maximumFramesPerSecond") {
			hz = float64(screen.MaximumFramesPerSecond())
		}
		w.paintPacer.Request(frame.Interval(hz), platform.loop.Post, w.schedulePaint)
	} else {
		w.schedulePaint()
	}
	return nil
}

func (w *Window) schedulePaint() {
	if w.closed || !w.window.Valid() || w.paintQueued {
		return
	}
	// AppKit may clear a dirty flag set from inside drawRect: when that draw
	// returns. Submit after the native draw unwinds, rather than leaving the
	// GUI waiting forever for a paint that AppKit discarded. The main run loop
	// owns its copied block; it retains only this Go window until execution.
	w.paintQueued = true
	loop := CFRunLoopGetMain()
	block := objc.NewBlock(func(_ objc.Block) {
		w.paintQueued = false
		if !w.closed && w.window.Valid() {
			AutoReleasePool(func() { w.view.SetNeedsDisplay(true) })
		}
	})
	CFRunLoopPerformBlock(loop, KCFRunLoopCommonModes, block)
	block.Release()
	CFRunLoopWakeUp(loop)
}

func (w *Window) SetMinSize(width, height float32) {
	if w.closed || !w.window.Valid() {
		return
	}
	w.minWidth, w.minHeight = width, height
	AutoReleasePool(func() {
		// A zero size clears the constraint.
		w.window.SetContentMinSize(w.logicalContentSize(width, height))
	})
}

func (w *Window) Draw(img image.Image) error {
	if w.closed {
		return common.ErrUnavailable
	}
	bmp, ok := graphics.ToBitmap(img, graphics.PixelFormatRGBA)
	if !ok {
		bmp = graphics.CopyToBitmap(img, graphics.PixelFormatRGBA, nil)
	}
	return w.drawImage(bmp)
}

var (
	windowClass   NSWindowClass
	popupClass    NSWindowClass
	delegateClass NSWindowDelegateClass
	viewClass     NSViewClass
	windowMap     = map[NSWindow]*Window{}
)

func initWindowClass() (err error) {
	if err = initTouchClass(); err != nil {
		return
	}
	windowClass, err = ImplementNSWindow("GouiWindow", NSWindowOverride{
		SendEvent: windowSendEvent,
		CanBecomeKeyWindow: func(self NSWindow) bool {
			return true
		},
		CanBecomeMainWindow: func(self NSWindow) bool {
			return true
		},
	})
	if err != nil {
		return fmt.Errorf("implement NSWindow err: %v", err)
	}
	// Popups accept pointer input without taking native keyboard/main-window
	// status from their owner. Keyboard routing remains with the owner window.
	popupClass, err = ImplementNSWindow("GouiPopupWindow", NSWindowOverride{
		CanBecomeKeyWindow:  func(NSWindow) bool { return false },
		CanBecomeMainWindow: func(NSWindow) bool { return false },
	})
	if err != nil {
		return fmt.Errorf("implement popup NSWindow err: %v", err)
	}

	delegateClass, err = ImplementNSWindowDelegate("GouiWindowDelegate", NSWindowDelegateOverride{
		WindowDidChangeOcclusionState:  windowDidChangeManagement,
		WindowShouldClose:              windowShouldClose,
		WindowWillClose:                windowWillClose,
		WindowDidMove:                  windowDidMove,
		WindowDidResize:                windowDidResize,
		WindowDidBecomeKey:             windowDidBecomeKey,
		WindowDidResignKey:             windowDidResignKey,
		WindowDidBecomeMain:            windowDidBecomeMain,
		WindowDidResignMain:            windowDidResignMain,
		WindowDidMiniaturize:           windowDidChangePresentation,
		WindowDidDeminiaturize:         windowDidChangePresentation,
		WindowWillEnterFullScreen:      windowWillChangeFullscreen,
		WindowWillExitFullScreen:       windowWillChangeFullscreen,
		WindowDidEnterFullScreen:       windowDidChangeFullscreen,
		WindowDidExitFullScreen:        windowDidChangeFullscreen,
		WindowDidFailToEnterFullScreen: windowDidFailChangeFullscreen,
		WindowDidFailToExitFullScreen:  windowDidFailChangeFullscreen,
	})
	if err != nil {
		return fmt.Errorf("implement NSWindowDelegate err: %v", err)
	}

	viewClass, err = ImplementNSView("GouiContentView", NSViewOverride{
		CanBecomeKeyView: func(self NSView) bool {
			return true
		},
		AcceptsFirstResponder: func(self NSView) bool {
			return true
		},
		// Content input belongs to the caller, including under an Integrated
		// titlebar. Starting a native drag requires an explicit BeginMove;
		// otherwise one press could both move the window and activate a Widget.
		MouseDownCanMoveWindow:         func(NSView) bool { return false },
		ViewDidChangeBackingProperties: viewDidChangeBackingProperties,
		DrawRect:                       drawRect,
		UpdateTrackingAreas:            updateTrackingAreas,
		MouseEntered:                   mouseEntered,
		MouseExited:                    mouseExited,
		MouseMoved:                     mouseMoved,
		MouseDragged:                   mouseDragged,
		MouseDown:                      mouseDown,
		MouseUp:                        mouseUp,
		RightMouseDown:                 rightMouseDown,
		RightMouseUp:                   rightMouseUp,
		RightMouseDragged:              rightMouseDragged,
		OtherMouseDown:                 otherMouseDown,
		OtherMouseUp:                   otherMouseUp,
		OtherMouseDragged:              otherMouseDragged,
		ScrollWheel:                    scrollWheel,
		Magnify:                        magnify,
		Rotate:                         rotate,
		BeginGesture:                   beginNativeGesture,
		EndGesture:                     endNativeGesture,
		KeyDown:                        keyDown,
		KeyUp:                          keyUp,
		FlagsChanged:                   flagsChanged,
	})
	if err != nil {
		return fmt.Errorf("implement NSView err: %v", err)
	}

	err = ImplementNSTextInputClient(viewClass, NSTextInputClientOverride{
		InsertText:                   imInsertText,
		SetMarkedText:                imSetMarkedText,
		UnmarkText:                   imUnmarkText,
		HasMarkedText:                imHasMarkedText,
		MarkedRange:                  imMarkedRange,
		SelectedRange:                imSelectedRange,
		FirstRectForCharacterRange:   imFirstRect,
		AttributedSubstring:          imAttributedSubstring,
		ValidAttributesForMarkedText: imValidAttributes,
		CharacterIndexForPoint:       imCharacterIndexForPoint,
		DoCommandBySelector:          imDoCommandBySelector,
	})
	if err != nil {
		return fmt.Errorf("implement NSTextInputClient err: %v", err)
	}
	if err = ImplementNSDragging(viewClass, DraggingOverride{
		Entered: dragEntered, Updated: dragUpdated, Exited: dragExited,
		Perform: dragPerformed, Conclude: dragConcluded,
		SourceMask: dragSourceMask, Ended: dragSourceEnded,
	}); err != nil {
		return fmt.Errorf("implement NSDragging err: %v", err)
	}

	return
}

func windowWillClose(self NSWindowDelegate, notification NSNotification) {
	sender := Cast[NSWindow](notification.Object())
	w := windowMap[sender]
	if w == nil || w.closed {
		return
	}
	// GUI teardown can release these allocations. Keep them alive beyond the
	// enclosing AppKit close call, in its outer autorelease pool, not a new pool.
	sender.Retain()
	defer sender.AutoRelease()
	self.Retain()
	defer self.AutoRelease()
	view := w.view
	view.Retain()
	defer view.AutoRelease()
	w.closed, w.closing, w.paintQueued = true, true, false
	w.displayLink.Destroy()
	w.paintPacer.Reset()
	cancelFileDialogs(w)
	defer func() { w.closing = false }()
	if w.onEvent != nil {
		w.onEvent(events.DestroyEvent{})
	}
}

func windowShouldClose(self NSWindowDelegate, sender NSWindow) bool {
	self.Retain()
	defer self.Release()

	if window, has := windowMap[sender]; has {
		window.emitEvent(events.CloseEvent{})
		return false
	}
	return true
}

// makeSizeEvent builds a SizeEvent carrying both the logical size and
// the physical (backing pixel) size of the view.
func (w *Window) makeSizeEvent(view NSView) events.SizeEvent {
	rect := view.Bounds()
	fbRect := view.ConvertRectToBacking(rect)
	// An override affects layout units, never the native drawable dimensions.
	// Inventing backing sizes here makes glViewport extend beyond the actual
	// surface and clips translated/scaled geometry out of the window.
	if scale := w.scaleOverride; scale > 0 {
		return events.SizeEvent{
			Width:       float32(fbRect.Size.Width) / scale,
			Height:      float32(fbRect.Size.Height) / scale,
			PixelWidth:  float32(fbRect.Size.Width),
			PixelHeight: float32(fbRect.Size.Height),
		}
	}
	return events.SizeEvent{
		Width:       float32(rect.Size.Width),
		Height:      float32(rect.Size.Height),
		PixelWidth:  float32(fbRect.Size.Width),
		PixelHeight: float32(fbRect.Size.Height),
	}
}

// AppKit's frame origin is bottom-left. Our positioning reference is
// the top-left of the content, which can also move during a resize.
func (w *Window) observeClientOrigin() {
	if !w.menuHost || w.closed || !w.window.Valid() {
		return
	}
	content := w.window.ContentRectForFrameRect(w.window.Frame())
	origin := NSPoint{X: content.Origin.X, Y: content.Origin.Y + content.Size.Height}
	moved := w.originKnown && w.clientOrigin != origin
	w.clientOrigin, w.originKnown = origin, true
	if moved {
		w.emitEvent(events.WindowMoveEvent{})
	}
}

func windowDidMove(self NSWindowDelegate, notification NSNotification) {
	self.Retain()
	defer self.Release()
	if window := windowMap[Cast[NSWindow](notification.Object())]; window != nil {
		window.observeClientOrigin()
	}
}

func windowDidResize(self NSWindowDelegate, notification NSNotification) {
	self.Retain()
	defer self.Release()

	if window, has := windowMap[Cast[NSWindow](notification.Object())]; has {
		window.updateControlsPosition()
		window.notifyState()
		if !window.window.Valid() {
			return
		}
		window.emitEvent(window.makeSizeEvent(window.view))
		window.observeClientOrigin()
	}
}

func windowDidBecomeKey(self NSWindowDelegate, notification NSNotification) {
	self.Retain()
	defer self.Release()

	if window, has := windowMap[Cast[NSWindow](notification.Object())]; has {
		window.updateControlsPosition()
		window.emitEvent(events.FocusEvent{Focused: true})
	}
}

func windowDidResignKey(self NSWindowDelegate, notification NSNotification) {
	self.Retain()
	defer self.Release()

	if window, has := windowMap[Cast[NSWindow](notification.Object())]; has {
		window.cancelTouches()
		window.resize = nil
		window.updateControlsPosition()
		window.emitEvent(events.FocusEvent{Focused: false})
	}
}

func viewDidChangeBackingProperties(self NSView) {
	self.Retain()
	defer self.Release()

	if window, has := windowMap[self.Window()]; has {
		window.SetMinSize(window.minWidth, window.minHeight)
		window.updateControlsPosition()
		// Both the backing size and the point-to-logical conversion may change.
		window.emitEvent(window.makeSizeEvent(self))
	}
}

func drawRect(self NSView, rect NSRect) {
	self.Retain()
	defer self.Release()

	if window, has := windowMap[self.Window()]; has {
		window.displayLink.Cancel()
		hz := 0.0
		if screen := window.window.Screen(); screen.Valid() && screen.RespondsToSelector("maximumFramesPerSecond") {
			hz = float64(screen.MaximumFramesPerSecond())
		}
		window.paintPacer.Painted(frame.Interval(hz))
		at := window.paintTime
		window.paintTime = time.Time{}
		window.emitEvent(events.PaintEvent{FrameTime: at})
	}
}

func (w *Window) sendCreatedEvents() {
	w.emitEvent(w.makeSizeEvent(w.view))
}

func (w *Window) drawImage(img graphics.Bitmap) (err error) {
	if width, height := img.Width, img.Height; width != 0 && height != 0 {
		context := NSGraphicsContextClassId.CurrentContext().CGContext()

		data := CFDataCreate(0, img.Pixels)
		defer CFRelease(data)

		dataProvider := CGDataProviderCreateWithCFData(data)
		defer CGDataProviderRelease(dataProvider)

		colorSpace := CGColorSpaceCreateDeviceRGB()
		defer CGColorSpaceRelease(colorSpace)

		bitmapInfo := CGImageAlphaLast
		if w.transparent {
			bitmapInfo = CGImageAlphaPremultipliedLast
		}
		cgImage := CGImageCreate(uint(width), uint(height), 8, 32, uint(img.Stride), colorSpace, bitmapInfo, dataProvider, nil, false, CGRenderingIntentDefault)
		if cgImage != 0 {
			defer CGImageRelease(cgImage)
			// The bitmap is in physical (backing) pixels; draw it into the view's
			// logical point rect so the retina CGContext maps it 1:1 onto the
			// backing store instead of upscaling a point-sized image.
			frame := w.view.Frame()
			if w.transparent {
				CGContextClearRect(context, NSMakeRect(0, 0, frame.Size.Width, frame.Size.Height))
			}
			CGContextDrawImage(context, NSMakeRect(0, 0, frame.Size.Width, frame.Size.Height), cgImage)
		}
	}
	return nil
}

func windowStyle(options common.WindowOptions) NSWindowStyleMask {
	style := NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable
	if options.Chrome != common.WindowChromeNone {
		style |= NSWindowStyleMaskTitled | NSWindowStyleMaskResizable
	}
	// None uses explicitly requested client resizing. Native border tracking
	// must not compete with the custom region's original mouse-down.
	if options.Chrome == common.WindowChromeIntegrated {
		style |= NSWindowStyleMaskFullSizeContentView
	}
	return style
}

func (w *Window) Chrome() common.WindowChrome {
	if w.closed || !w.window.Valid() {
		return common.WindowChromeUnknown
	}
	style := w.window.StyleMask()
	if style&NSWindowStyleMaskTitled == 0 {
		return common.WindowChromeNone
	}
	if style&NSWindowStyleMaskFullSizeContentView != 0 {
		if w.window.TitleVisibility() == NSWindowTitleHidden && w.window.TitlebarAppearsTransparent() {
			return common.WindowChromeIntegrated
		}
		return common.WindowChromeUnknown
	}
	return common.WindowChromeNative
}

func (w *Window) ControlsRect() (geometry.Rectangle, error) {
	if w.closed || !w.window.Valid() || !w.view.Valid() {
		return geometry.Rectangle{}, common.ErrUnavailable
	}
	// Visibility is not required for convertRect:toView:. A prepared hidden
	// window already owns its native buttons and must expose their actual
	// geometry before the first layout/show. Fullscreen transitions can move
	// them to another window; the ownership checks below still reject that.
	if w.window.IsMiniaturized() {
		return geometry.Rectangle{}, common.ErrUnavailable
	}
	var result geometry.Rectangle
	bounds := w.view.Bounds()
	scale := w.pointsPerLogicalUnit()
	for _, kind := range [...]NSWindowButton{NSWindowCloseButton, NSWindowMiniaturizeButton, NSWindowZoomButton} {
		button := w.window.StandardWindowButton(kind)
		if !button.Valid() || button.IsHiddenOrHasHiddenAncestor() {
			continue
		}
		// AppKit can temporarily host fullscreen controls in another window.
		// Cross-window convertRect:toView: is not a valid observation.
		if button.Window() != w.window {
			return geometry.Rectangle{}, common.ErrUnavailable
		}
		r := controlsRectInDIP(button.ConvertRectToView(button.Bounds(), w.view), bounds, scale)
		if r.Width <= 0 || r.Height <= 0 {
			continue
		}
		if result.Width == 0 {
			result = r
		} else {
			x, y := min(result.X, r.X), min(result.Y, r.Y)
			result = geometry.Rect(x, y,
				max(result.X+result.Width, r.X+r.Width)-x,
				max(result.Y+result.Height, r.Y+r.Height)-y)
		}
	}
	return result, nil
}

// The content view is unflipped; GOUI uses top-left client coordinates.
func controlsRectInDIP(rect, bounds NSRect, pointsPerDIP CGFloat) geometry.Rectangle {
	return geometry.Rect(
		float32((rect.Origin.X-bounds.Origin.X)/pointsPerDIP),
		float32((bounds.Origin.Y+bounds.Size.Height-rect.Origin.Y-rect.Size.Height)/pointsPerDIP),
		float32(rect.Size.Width/pointsPerDIP), float32(rect.Size.Height/pointsPerDIP))
}

func (w *Window) SetHitTest(func(geometry.Point) common.WindowHit) error {
	if w.closed || !w.window.Valid() {
		return common.ErrUnavailable
	}
	return common.ErrUnsupported
}

func (w *Window) BeginMove() error {
	if !w.window.Valid() || movePress.window != w || !movePress.event.Valid() || w.resize != nil {
		return common.ErrUnavailable
	}
	event, native := movePress.event, w.window
	movePress = nativePress{}
	w.buttons &^= events.PointerButtonLeftDown
	// AppKit may enter a modal loop, consume mouseUp and reenter Go callbacks.
	// Keep the native objects alive even if one of those callbacks destroys w.
	native.Retain()
	defer native.Release()
	event.Retain()
	defer event.Release()
	native.PerformWindowDrag(event)
	return nil
}

func (w *Window) Position(relativeTo common.Window) (result geometry.Point, err error) {
	if w.closed || !w.window.Valid() {
		return result, common.ErrUnavailable
	}
	var offset geometry.Point
	if relativeTo == nil {
		area, queryErr := w.WorkAreaAt(geometry.Point{})
		if queryErr != nil {
			return result, queryErr
		}
		offset, relativeTo = area.Pos, w
	}
	reference, ok := relativeTo.(*Window)
	if !ok {
		return result, common.ErrUnsupported
	}
	if reference == nil || !reference.window.Valid() {
		return result, common.ErrUnavailable
	}
	AutoReleasePool(func() {
		client := w.window.ContentRectForFrameRect(w.window.Frame())
		content := reference.window.ContentRectForFrameRect(reference.window.Frame())
		scale := reference.pointsPerLogicalUnit()
		result = geometry.Point{
			X: float32((client.Origin.X-content.Origin.X)/scale) - offset.X,
			Y: float32((content.Origin.Y+content.Size.Height-client.Origin.Y-client.Size.Height)/scale) - offset.Y,
		}
	})
	return result, workarea.ValidatePoint(result)
}

func (w *Window) SetPosition(relativeTo common.Window, position geometry.Point) error {
	if err := workarea.ValidatePoint(position); err != nil {
		return err
	}
	if w.closed || !w.window.Valid() {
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
	if reference == nil || !reference.window.Valid() {
		return common.ErrUnavailable
	}
	if err := workarea.ValidatePoint(position); err != nil {
		return err
	}
	AutoReleasePool(func() {
		content := reference.window.ContentRectForFrameRect(reference.window.Frame())
		scale := reference.pointsPerLogicalUnit()
		native := w.window
		native.Retain()
		defer native.Release()
		point := NSPoint{
			X: content.Origin.X + CGFloat(position.X)*scale,
			Y: content.Origin.Y + content.Size.Height - CGFloat(position.Y)*scale,
		}
		frame := native.Frame()
		ownContent := native.ContentRectForFrameRect(frame)
		point.X -= ownContent.Origin.X - frame.Origin.X
		point.Y += frame.Origin.Y + frame.Size.Height - ownContent.Origin.Y - ownContent.Size.Height
		native.SetFrameTopLeftPoint(point)
	})
	return nil
}

func (w *Window) WorkAreaAt(point geometry.Point) (result geometry.Rectangle, err error) {
	if err = workarea.ValidatePoint(point); err != nil {
		return
	}
	if w.closed || !w.window.Valid() {
		return result, common.ErrUnavailable
	}
	AutoReleasePool(func() {
		// Use the same content origin and scale as Popup.SetPosition.
		content := w.window.ContentRectForFrameRect(w.window.Frame())
		scale := w.pointsPerLogicalUnit()
		toClient := func(r NSRect) geometry.Rectangle {
			return geometry.Rect(float32((r.Origin.X-content.Origin.X)/scale),
				float32((content.Origin.Y+content.Size.Height-r.Origin.Y-r.Size.Height)/scale),
				float32(r.Size.Width/scale), float32(r.Size.Height/scale))
		}
		screens := NSScreenClassId.Screens()
		bounds := make([]geometry.Rectangle, screens.Count())
		for i := range bounds {
			var screen NSScreen
			screen.ID = screens.ObjectAtIndex(uintptr(i))
			bounds[i] = toClient(screen.Frame())
		}
		index := workarea.Nearest(bounds, point)
		if index < 0 {
			err = common.ErrUnavailable
			return
		}
		var screen NSScreen
		screen.ID = screens.ObjectAtIndex(uintptr(index))
		result = toClient(screen.VisibleFrame())
		if w.State() == common.WindowStateFullscreen && screen.ID == w.window.Screen().ID {
			// AppKit owns fullscreen content geometry, including displays whose
			// camera/safe area is outside the actual window content rectangle.
			client := geometry.Rect(0, 0, float32(content.Size.Width/scale), float32(content.Size.Height/scale))
			result = toClient(screen.Frame()).Intersect(client)
		}
		if !workarea.Valid(result) {
			result, err = geometry.Rectangle{}, common.ErrUnavailable
		}
	})
	return
}

func (w *Window) State() common.WindowState {
	if w.closed || !w.window.Valid() {
		return common.WindowStateUnknown
	}
	if w.window.IsMiniaturized() {
		return common.WindowStateMinimized
	}
	if !w.window.IsVisible() {
		return common.WindowStateHidden
	}
	if w.window.StyleMask()&NSWindowStyleMaskFullScreen != 0 {
		return common.WindowStateFullscreen
	}
	// Maximized is the platform's enlarged state, not a promise to fill the
	// work area. AppKit owns the standard/user frames used by zoom/unzoom.
	// AppKit can report isZoomed=true for a non-resizable, borderless
	// window even at its initial size. Such None windows have no native zoom
	// operation (RequestState rejects it), so this is not an enlarged state.
	if w.window.StyleMask()&NSWindowStyleMaskResizable != 0 && w.window.IsZoomed() {
		return common.WindowStateMaximized
	}
	return common.WindowStateNormal
}

func (w *Window) RequestState(state common.WindowState) error {
	if w.closed || !w.window.Valid() {
		return common.ErrUnavailable
	}
	switch state {
	case common.WindowStateNormal, common.WindowStateHidden, common.WindowStateMinimized, common.WindowStateMaximized, common.WindowStateFullscreen:
	default:
		return fmt.Errorf("invalid window state: %d", state)
	}
	mask := w.window.StyleMask()
	if w.fullscreenStyle != nil {
		mask = *w.fullscreenStyle
	}
	if state == common.WindowStateMinimized && mask&NSWindowStyleMaskMiniaturizable == 0 {
		return common.ErrUnsupported
	}
	if state == common.WindowStateMaximized && mask&NSWindowStyleMaskResizable == 0 {
		return common.ErrUnsupported
	}
	if state == common.WindowStateNormal || state == common.WindowStateMaximized || state == common.WindowStateFullscreen {
		w.minimizedFullscreen = false
	}
	w.stateTarget, w.statePending = state, true
	w.stateRevision++
	return w.applyStateRequest()
}

// Requests remain separate from State: native notifications and queries are
// authoritative, including intermediate states and rejected transitions.
func (w *Window) applyStateRequest() (err error) {
	if w.closed || !w.window.Valid() {
		return common.ErrUnavailable
	}
	if !w.statePending || w.stateRequest || w.stateAwaiting || w.controlsFullscreenTransition {
		return nil
	}
	w.stateRequest = true
	defer func() {
		w.stateRequest = false
		w.queueStateRequest()
	}()
	target, revision := w.stateTarget, w.stateRevision
	complete := func() {
		if w.stateRevision == revision {
			w.statePending = false
		}
	}
	native := w.window
	native.Retain()
	defer native.Release()
	AutoReleasePool(func() {
		if w.State() == target {
			complete()
			return
		}
		if target == common.WindowStateHidden {
			complete()
			err = w.Hide()
			return
		}
		if native.IsMiniaturized() {
			w.stateAwaiting, w.stateAwaitingTarget = true, target
			native.Deminiaturize(0)
			return
		}
		if native.StyleMask()&NSWindowStyleMaskFullScreen != 0 && target != common.WindowStateFullscreen {
			if target == common.WindowStateMinimized {
				w.minimizedFullscreen = true
			}
			w.stateAwaiting, w.stateAwaitingTarget = true, target
			native.ToggleFullScreen(0)
			return
		}
		if target == common.WindowStateMinimized {
			w.stateAwaiting, w.stateAwaitingTarget = true, target
			native.Miniaturize(0)
			return
		}
		if !native.IsVisible() {
			native.MakeKeyAndOrderFront(0)
		}
		if w.closed || !w.window.Valid() {
			err = common.ErrUnavailable
			return
		}
		if w.stateRevision != revision {
			return // a native callback installed a newer target
		}
		if target == common.WindowStateFullscreen {
			if native.StyleMask()&NSWindowStyleMaskFullScreen != 0 {
				complete()
				return
			}
			if mask := native.StyleMask(); mask&NSWindowStyleMaskResizable == 0 {
				w.fullscreenStyle = &mask
				native.SetStyleMask(mask | NSWindowStyleMaskResizable)
			}
			if w.closed || !w.window.Valid() {
				err = common.ErrUnavailable
				return
			}
			w.stateAwaiting, w.stateAwaitingTarget = true, target
			native.ToggleFullScreen(0)
			return
		}
		complete()
		wantZoom := target == common.WindowStateMaximized
		if native.StyleMask()&NSWindowStyleMaskResizable != 0 && native.IsZoomed() != wantZoom {
			native.Zoom(0)
		}
		if w.closed || !w.window.Valid() {
			err = common.ErrUnavailable
			return
		}
		w.notifyState()
	})
	if w.closed || !w.window.Valid() {
		return common.ErrUnavailable
	}
	return err
}

func (w *Window) queueStateRequest() {
	if !w.statePending || w.stateRequest || w.stateAwaiting || w.controlsFullscreenTransition || w.stateQueued || w.closed || !w.window.Valid() {
		return
	}
	w.stateQueued = true
	loop := CFRunLoopGetMain()
	block := objc.NewBlock(func(_ objc.Block) {
		w.stateQueued = false
		if !w.closed && w.window.Valid() {
			_ = w.applyStateRequest()
		}
	})
	CFRunLoopPerformBlock(loop, KCFRunLoopCommonModes, block)
	block.Release()
	CFRunLoopWakeUp(loop)
}

func (w *Window) restoreFullscreenStyle() {
	if w.fullscreenStyle != nil && !w.closed && w.window.Valid() && w.window.StyleMask()&NSWindowStyleMaskFullScreen == 0 {
		mask := *w.fullscreenStyle
		w.fullscreenStyle = nil
		w.window.SetStyleMask(mask)
	}
}

func windowDidChangePresentation(self NSWindowDelegate, notification NSNotification) {
	self.Retain()
	defer self.Release()
	if w := windowMap[Cast[NSWindow](notification.Object())]; w != nil {
		w.finishStateRequest(false, false)
	}
}

func (w *Window) finishStateRequest(fullscreen, failed bool) {
	requesting := w.stateRequest
	w.stateRequest = true
	defer func() {
		w.stateRequest = requesting
		w.queueStateRequest()
	}()
	w.stateAwaiting = false
	if fullscreen {
		w.controlsFullscreenTransition = false
		if failed && w.stateTarget == w.stateAwaitingTarget {
			w.statePending = false
		}
		w.restoreFullscreenStyle()
	}
	if w.closed || !w.window.Valid() {
		return
	}
	w.updateControlsPosition()
	if w.closed || !w.window.Valid() {
		return
	}
	w.notifyState()
}

func (w *Window) notifyState() {
	state := w.State()
	if state == common.WindowStateHidden || state == common.WindowStateMinimized {
		w.paintTime = time.Time{}
		w.displayLink.Cancel()
		w.paintPacer.Reset()
		w.cancelTouches()
	}
	if state != w.state {
		w.state = state
		w.emitEvent(events.StateEvent{State: state})
	}
}

func windowDidChangeManagement(self NSWindowDelegate, notification NSNotification) {
	self.Retain()
	defer self.Release()
	if window := windowMap[Cast[NSWindow](notification.Object())]; window != nil {
		window.updateControlsPosition()
		window.notifyState()
	}
}

type windowControlsPosition struct {
	position      geometry.Point // copied GOUI DIP preference
	defaultOrigin NSPoint        // native top-left point offset, independent of GOUI scale
	defaultHeight CGFloat        // original titlebar-container height in native points
}

func (w *Window) SetControlsPosition(position *geometry.Point) (err error) {
	if w.closed || !w.window.Valid() {
		return common.ErrUnavailable
	}
	if w.Chrome() != common.WindowChromeIntegrated {
		return common.ErrUnsupported
	}
	if position != nil {
		if err := validateControlsPosition(*position); err != nil {
			return err
		}
		if w.controlsPlacementSuspended() {
			return common.ErrUnavailable
		}
	}
	AutoReleasePool(func() {
		if position == nil {
			if w.controlsPosition == nil {
				return
			}
			if !w.controlsPlacementSuspended() {
				err = w.restoreControlsPosition()
				if err != nil {
					return // a failed reset keeps the previous preference
				}
			}
			w.controlsPosition = nil
			return
		}
		var controls nativeWindowControls
		controls, err = w.nativeControls()
		if err != nil {
			return
		}
		var next windowControlsPosition
		if w.controlsPosition != nil {
			next = *w.controlsPosition
		} else {
			bounds, group := w.view.Bounds(), controls.bounds(w.view)
			next.defaultOrigin = NSPoint{X: group.Origin.X - bounds.Origin.X,
				Y: bounds.Origin.Y + bounds.Size.Height - group.Origin.Y - group.Size.Height}
			next.defaultHeight = controls.container.Frame().Size.Height
		}
		next.position = *position
		origin := controlsPositionInPoints(next.position, w.pointsPerLogicalUnit())
		height := max(next.defaultHeight, controls.bounds(w.view).Size.Height+2*origin.Y)
		if err = controls.place(w.view, origin, height); err == nil {
			w.controlsPosition = &next
		}
	})
	return err
}

func validateControlsPosition(position geometry.Point) error {
	for _, value := range []float32{position.X, position.Y} {
		if value < 0 || mathx.IsNaN(value) || mathx.IsInf(value, 0) {
			return fmt.Errorf("invalid controls position: %v", position)
		}
	}
	return nil
}

func (w *Window) controlsPlacementSuspended() bool {
	return w.controlsFullscreenTransition || w.window.StyleMask()&NSWindowStyleMaskFullScreen != 0
}

func (w *Window) updateControlsPosition() {
	if w.controlsPosition == nil || !w.window.Valid() || w.controlsPlacementSuspended() {
		return
	}
	// Native layout may be temporarily unavailable during show/miniaturization.
	// Keep the preference for the next native update; ControlsRect still reads
	// the real buttons, never this stored value. Do not reposition from a getter.
	if controls, err := w.nativeControls(); err == nil {
		origin := controlsPositionInPoints(w.controlsPosition.position, w.pointsPerLogicalUnit())
		height := max(w.controlsPosition.defaultHeight, controls.bounds(w.view).Size.Height+2*origin.Y)
		_ = controls.place(w.view, origin, height)
	}
}

func (w *Window) restoreControlsPosition() error {
	controls, err := w.nativeControls()
	if err != nil {
		return err
	}
	return controls.place(w.view, w.controlsPosition.defaultOrigin, w.controlsPosition.defaultHeight)
}

// Native buttons remain in AppKit's hierarchy and retain their actions,
// accessibility and tracking. As in Electron, only their container frame and
// origins are adjusted; there are no private selectors or replacement buttons.
// Rediscover these borrowed views each time: AppKit may recreate the controls.
type nativeWindowControls struct {
	buttons   [3]NSButton
	parent    NSView
	container NSView
}

func (w *Window) nativeControls() (nativeWindowControls, error) {
	var controls nativeWindowControls
	for i, kind := range [...]NSWindowButton{NSWindowCloseButton, NSWindowMiniaturizeButton, NSWindowZoomButton} {
		button := w.window.StandardWindowButton(kind)
		if !button.Valid() || button.Window() != w.window || button.IsHiddenOrHasHiddenAncestor() {
			return controls, common.ErrUnavailable
		}
		if i == 0 {
			controls.parent = button.Superview()
		} else if button.Superview() != controls.parent {
			return controls, common.ErrUnavailable
		}
		if bounds := button.Bounds(); bounds.Size.Width <= 0 || bounds.Size.Height <= 0 {
			return controls, common.ErrUnavailable
		}
		controls.buttons[i] = button
	}
	if !controls.parent.Valid() {
		return controls, common.ErrUnavailable
	}
	controls.container = controls.parent.Superview()
	if !controls.container.Valid() || !controls.container.Superview().Valid() ||
		controls.container.Window() != w.window || controls.container == w.view || controls.parent == w.view {
		return controls, common.ErrUnavailable
	}
	return controls, nil
}

func (c nativeWindowControls) bounds(view NSView) NSRect {
	result := c.buttons[0].ConvertRectToView(c.buttons[0].Bounds(), view)
	for _, button := range c.buttons[1:] {
		r := button.ConvertRectToView(button.Bounds(), view)
		x, y := min(result.Origin.X, r.Origin.X), min(result.Origin.Y, r.Origin.Y)
		result = NSMakeRect(x, y,
			max(result.Origin.X+result.Size.Width, r.Origin.X+r.Size.Width)-x,
			max(result.Origin.Y+result.Size.Height, r.Origin.Y+r.Size.Height)-y)
	}
	return result
}

func (c nativeWindowControls) place(view NSView, origin NSPoint, height CGFloat) error {
	bounds, group := view.Bounds(), c.bounds(view)
	// Do not silently clamp an impossible request or extend a titlebar container
	// beyond the client. A later resize can make an accepted preference unfit;
	// the caller can observe that via ControlsRect and choose a new position.
	if origin.X+group.Size.Width > bounds.Size.Width || height > bounds.Size.Height {
		return fmt.Errorf("controls position does not fit client: %w", common.ErrUnavailable)
	}
	var frames [3]NSRect
	for i, button := range c.buttons {
		frames[i] = button.Frame()
	}
	from := c.parent.ConvertPointFromView(group.Origin, view)
	frame := c.container.Frame()
	next := controlsContainerFrame(frame, height)
	if next != frame {
		c.container.SetFrame(next)
	}
	// The container may autoresize its descendants. Translate the saved button
	// frames, preserving their sizes and gaps even if native autoresizing moved
	// them. The destination conversion must use the new container geometry.
	target := controlsTargetOrigin(bounds, group.Size, origin)
	to := c.parent.ConvertPointFromView(target, view)
	dx, dy := to.X-from.X, to.Y-from.Y
	for i, button := range c.buttons {
		r := frames[i]
		r.Origin.X += dx
		r.Origin.Y += dy
		if r != button.Frame() {
			button.SetFrame(r)
		}
	}
	return nil
}

func controlsPositionInPoints(position geometry.Point, pointsPerDIP CGFloat) NSPoint {
	return NSPoint{X: CGFloat(position.X) * pointsPerDIP, Y: CGFloat(position.Y) * pointsPerDIP}
}

func controlsTargetOrigin(bounds NSRect, size NSSize, topLeft NSPoint) NSPoint {
	return NSPoint{X: bounds.Origin.X + topLeft.X, Y: bounds.Origin.Y + bounds.Size.Height - topLeft.Y - size.Height}
}

func controlsContainerFrame(frame NSRect, height CGFloat) NSRect {
	frame.Origin.Y += frame.Size.Height - height // keep the native top edge fixed
	frame.Size.Height = height
	return frame
}

func windowWillChangeFullscreen(self NSWindowDelegate, notification NSNotification) {
	self.Retain()
	defer self.Release()
	if w := windowMap[Cast[NSWindow](notification.Object())]; w != nil {
		if w.controlsPosition != nil && !w.controlsPlacementSuspended() {
			_ = w.restoreControlsPosition()
		}
		w.controlsFullscreenTransition = true
	}
}

func windowDidChangeFullscreen(self NSWindowDelegate, notification NSNotification) {
	self.Retain()
	defer self.Release()
	if w := windowMap[Cast[NSWindow](notification.Object())]; w != nil {
		w.finishStateRequest(true, false)
	}
}

func windowDidFailChangeFullscreen(self NSWindowDelegate, window NSWindow) {
	self.Retain()
	defer self.Release()
	if w := windowMap[window]; w != nil {
		w.finishStateRequest(true, true)
	}
}

var _ common.WindowManagement = (*Window)(nil)

func (w *Window) SurfaceState() common.SurfaceState {
	return common.SurfaceState{Ready: w.NativeHandle() != 0, Generation: 1}
}

func windowDidBecomeMain(self NSWindowDelegate, notification NSNotification) {
	self.Retain()
	defer self.Release()
	if w := windowMap[Cast[NSWindow](notification.Object())]; w != nil {
		if platform != nil && platform.menus != nil {
			platform.menus.setWindow(w)
		}
	}
}
func windowDidResignMain(self NSWindowDelegate, notification NSNotification) {
	self.Retain()
	defer self.Release()
	if w := windowMap[Cast[NSWindow](notification.Object())]; w != nil {
		if platform != nil && platform.menus != nil && platform.menus.current == w {
			platform.menus.setWindow(nil)
		}
	}
}
