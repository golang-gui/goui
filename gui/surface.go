package gui

import (
	"fmt"
	"slices"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/gui/textedit"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/style"
)

// SurfaceOptions contains immutable preferences for a system-provided host.
type SurfaceOptions struct {
	// PopoverPresentation selects the default for independent Auto popovers.
	// Auto uses Overlay. Native prefers a native popup and falls back to Overlay
	// when native resource creation is unsupported or unavailable.
	PopoverPresentation PopoverPresentation
}

func (o SurfaceOptions) Validate() error {
	return validatePopoverPresentation(o.PopoverPresentation)
}

// Surface owns a logical presentation host and its Widget tree. It observes
// native geometry, focus and lifecycle without requesting window management.
// Calls belong to the UI thread. Losing a drawing target does not end its life.
type Surface interface {
	Root

	ID() string

	SetID(string)

	SetWidget(Widget)

	// StyleName is the explicit host background style name; empty uses "window".
	// It is not inherited by Widgets and does not customize managed window chrome geometry.
	StyleName() string

	// SetStyleName selects this host's background and requests a repaint.
	// Only BackgroundColor is consumed; empty restores the default style name.
	SetStyleName(string)

	// Transparent reports the immutable creation configuration, not pixel opacity.
	Transparent() bool

	// Shortcuts returns the window-owned controller. Its default Bubble phase
	// runs after the focused widget's tree; modal targets receive input first.
	Shortcuts() *ShortcutController

	// InputPanel returns the same panel service throughout the Surface lifetime.
	InputPanel() InputPanel

	// Visible reports the latest known native visibility. Managed desktop
	// windows derive it from presentation state; Unknown preserves the last
	// observation. It does not report occlusion or focus.
	Visible() bool

	Focused() bool

	FocusedWidget() Widget

	SetFocusedWidget(Widget) bool

	// PlatformWindow returns the underlying platform window.
	PlatformWindow() platform.Window

	// SetModalTarget forwards keys and blocks owner pointer input. Popovers
	// observe outside presses and owner focus via signals. Other targets receive
	// RequestDismiss on an outside press or deactivation. Nil clears the target.
	SetModalTarget(ModalTarget)

	// Destroy releases this host and its Widget tree. It does not request that
	// the operating system close or terminate a system-owned application.
	Destroy()

	Snapshot() SurfaceInfo

	DispatchEvent(event events.Event) error

	// CommitText submits confirmed UTF-8 text to the current editable logical
	// focus through IMContext, without changing focus or activating the host.
	// Call on the GUI thread. A blocked/unavailable target or active preedit
	// returns an error; an empty string is a no-op on a valid target. Success
	// means synchronous dispatch, not completed layout/paint or native typing.
	CommitText(text string) error

	// Popovers returns a copy of the currently shown popovers owned by this
	// Surface, in registration order. Each borrowed GUI-thread target belongs to
	// one visible occurrence and expires on close, including a hide/show cycle
	// on the same Popover or SharedPopover. It exposes no host ownership.
	Popovers() []PopoverTarget

	// ConnectDestroy runs once, after the host is marked destroyed and before
	// its resources are released. Reentrant Destroy calls do not interrupt the
	// notification; normal Handle blocking and disconnection still apply.
	ConnectDestroy(func()) signal.Handle

	// ConnectFocus receives focus changes while the host is alive.
	ConnectFocus(func(focused bool)) signal.Handle
}

type surface struct{ surfaceBase }

// surfaceBase shares presentation, input and lifetime state. Window adds only
// management and decoration. host preserves public Root identity in composition.
type surfaceBase struct {
	rootBase
	defaultPopoverPresentation PopoverPresentation

	host           Surface
	claimed        bool
	visible        bool
	ownedPopovers  map[*popover]struct{}
	tooltip        tooltipState
	id             string
	styleName      string
	platformWindow platform.Window
	editMenuID     uint64
	root           Widget
	focused        bool
	imWidget       Widget // owner of the current binding, independent of pending focus
	imRevision     uint64 // invalidates reentrant binding requests
	imClient       *platform.InputMethodClient
	imBinding      uint64 // changes only when a binding actually changes
	imResetting    bool
	imResetClient  *platform.InputMethodClient
	activeIM       IMContext // the focused text widget's context bound to the native IME; nil when none
	panel          *inputPanel
	inputMethod    platform.InputMethod // this host's native IME; nil when unsupported
	cursor         platform.Cursor      // this host's cursor capability; nil when unsupported
	lastCursor     platform.CursorShape // last shape applied to cursor; dedupes redundant native calls
	cursorPosition geometry.Point       // last client-local pointer position for chrome queries
	cursorInside   bool
	destroyed      bool
	destroyPending bool        // resource cleanup waits for active frames and lifecycle callbacks
	inputBlocked   bool        // private host input boundary during an owned native dialog
	modalTarget    ModalTarget // the modal element intercepting this host's input; nil when none
	popoversShown  uint64      // changes whenever an owned surface is shown
	keyOrigin      *popover    // synchronous source of explicit modeless key forwarding
	overlayInput   overlayInputState
	popovers       []*popover // currently shown surfaces; lifecycle stays with each popover
	destroy        signal.Signal0
	focusChanged   signal.Signal1[bool]

	shortcutChanges signal.Signal0
}

func (w *surfaceBase) owner() Surface {
	if w == nil {
		return nil
	}
	if w.host != nil {
		return w.host
	}
	return w
}
func (w *surfaceBase) surfaceCore() *surfaceBase { return w }
func surfaceCore(root Root) *surfaceBase {
	if h, ok := root.(interface{ surfaceCore() *surfaceBase }); ok {
		return h.surfaceCore()
	}
	return nil
}
func (w *surfaceBase) managed() *window { host, _ := w.host.(*window); return host }
func newSystemSurface(app *application) *surface {
	s := &surface{surfaceBase: surfaceBase{defaultPopoverPresentation: PopoverPresentationOverlay, rootBase: rootBase{app: app, layoutDirty: true, paintDirty: true, frameSuspended: true}}}
	s.host = s
	return s
}
func (w *surfaceBase) nativeChanged() {
	if host := w.managed(); host != nil && host.chrome != nil {
		host.chrome.nativeChanged()
	}
}
func (w *surfaceBase) ensurePainter() error {
	if w.painter != nil || w.platformWindow == nil || !w.platformWindow.SurfaceState().Ready {
		return nil
	}
	painter, err := w.app.platform.NewPainter(w.platformWindow)
	if err != nil {
		return fmt.Errorf("create surface painter: %w", err)
	}
	if w.destroyed {
		painter.Destroy()
		return platform.ErrUnavailable
	}
	w.painter = painter
	return nil
}
func (w *surfaceBase) bind(native platform.Window) {
	if w.destroyed || w.app.quitting.Load() {
		native.Destroy()
		return
	}
	w.platformWindow, w.surface = native, native
	w.transparent = native.Transparent()
	input, _ := w.app.platform.NewInputMethod(native)
	if w.destroyed {
		if input != nil {
			input.Destroy()
		}
		return
	}
	w.inputMethod = input
	cursor, _ := w.app.platform.NewCursor(native)
	if w.destroyed {
		if cursor != nil {
			cursor.Destroy()
		}
		return
	}
	w.cursor = cursor
	if w.focusedWidget != nil {
		w.updateInputMethod(w.focusedWidget)
		if !w.destroyed {
			w.imSetEnabled(w.activeIM != nil)
		}
	}
}
func (w *surfaceBase) paint() {
	if !w.claimed || w.destroyed || w.app != nil && w.app.quitting.Load() {
		return
	}
	defer w.finishDestroy()
	if err := w.ensurePainter(); err != nil {
		if w.destroyed {
			return
		}
		w.app.runError = err
		w.app.Quit()
		return
	}
	w.root = liveRoot(w.root)
	w.paintFrame(w.root, w.backgroundStyle())
}

// onInputMethod routes native
// input-method output to the focused widget's IMContext (see doc/DesignIME.md §3).
func (w *surfaceBase) onInputMethod(r platform.InputMethodResult) {
	previous := w.imBinding
	ensureModal(w.owner())
	if w.destroyed || w.activeIM == nil || previous != w.imBinding || (w.imResetting && w.imResetClient == w.imClient) {
		return
	}
	// A modal target owns keyboard input. A trailing native result must not
	// edit the underlying field; allow only the cancellation of its preedit.
	if (modalRootBlocked(w.owner()) || w.modalTarget != nil || w.focusedWidget == nil || !modalWidgetAllowed(w.focusedWidget)) && (r.Kind != platform.InputMethodPreedit || r.Text != "") {
		return
	}
	switch r.Kind {
	case platform.InputMethodCommit:
		w.activeIM.emitCommit(IMCommit{Text: r.Text, Composed: r.Composed})
	case platform.InputMethodPreedit:
		w.activeIM.contextIdentity().editPreedit(r.Text, r.Caret)
	}
}

func (w *surfaceBase) ID() string {
	return w.id
}

func (w *surfaceBase) SetID(id string) {
	w.id = id
}

func (w *surfaceBase) StyleName() string { return w.styleName }

func (w *surfaceBase) SetStyleName(name string) {
	if w.destroyed || w.styleName == name {
		return
	}
	w.styleName = name
	w.requestPaint()
}

func (w *surfaceBase) backgroundStyle() style.Style {
	name := w.styleName
	if name == "" {
		name = styleNameWindow
	}
	return ResolveStyle(name, style.PartDefault, style.Normal)
}

func (w *surfaceBase) Visible() bool { return !w.destroyed && w.visible }

func (w *surfaceBase) observeVisibility(visible bool) {
	if visible && !w.visible {
		// Widgets may have disconnected their frame listeners while hidden.
		// Arrange them again before painting, even if geometry is unchanged.
		w.layoutDirty = true
	}
	w.visible = visible
	if !visible {
		w.panelReveal.cancel()
	}
	if visible && (w.claimed || w.managed() != nil) {
		w.resumeFrames(w.platformWindow)
	} else {
		w.suspendFrames()
		for _, p := range slices.Clone(w.overlays) {
			p.Hide()
		}
		w.cancelInput(GestureInterrupted)
		w.overlayInput = overlayInputState{}
	}
	syncRootMapping(w.Widget())
	if host := w.managed(); host != nil && host.controls != nil {
		host.controls.syncMapping()
	}
}

func (w *surfaceBase) Focused() bool {
	return !w.destroyed && w.focused
}

func (w *surfaceBase) SetFocusedWidget(widget Widget) bool {
	ensureModal(w.owner())
	if widget == nil {
		w.setFocusedWidget(nil)
		return true
	}
	if w.destroyed || widget.Root() != w.owner() || !focusEligible(widget) {
		return false
	}
	if w.focusedWidget == widget {
		w.setFocusedWidget(widget)
		return true
	}

	w.setFocusedWidget(widget)
	return true
}

func (w *surfaceBase) Widget() Widget {
	w.root = liveRoot(w.root)
	return w.root
}

func (w *surfaceBase) SetWidget(widget Widget) {
	if w.destroyed || w.contentEdit == nil && w.root == widget {
		return
	}
	if widget != nil && widget.base().destroyed {
		return
	}
	if host := w.managed(); host != nil && host.chrome != nil {
		host.chrome.invalidateGeometry()
	}
	w.replaceContent(w.owner(), &w.root, widget)
	if w.destroyed || w.contentEdit != nil {
		return
	}
	modalChanged(w.owner())
	ensureModal(w.owner())
	w.dragControllersChanged()
	w.requestLayout()
}

func (w *surfaceBase) RequestPaint() error {
	return w.requestPaint()
}

func (w *surfaceBase) Destroy() {
	if w.destroyed {
		return
	}
	w.destroyed = true
	w.panelReveal.cancel()
	w.destroyPending = true
	w.destroyFrames()
	for p := range w.ownedPopovers {
		p.suspendFrames()
	}
	if w.shared != nil {
		w.shared.popup.suspendFrames()
	}
	w.finishDestroy()
}

func (w *surfaceBase) finishDestroy() {
	if !w.destroyPending || w.lifecycleDepth != 0 || w.framePainting || w.shared != nil && w.shared.transitioning {
		return
	}
	for p := range w.ownedPopovers {
		if p.transitioning() {
			return
		}
	}
	w.destroyPending = false
	w.imRevision++
	w.imBinding++
	if w.activeIM != nil {
		w.activeIM.setSurface(nil)
	}
	w.activeIM, w.imWidget = nil, nil
	w.tooltip.dismiss(false)
	if w.shared != nil {
		w.shared.destroy()
	}
	for p := range w.ownedPopovers {
		p.releasePresentation()
	}
	w.cancelInput(GestureHostClosed)
	w.drag.destroy()
	if c := w.dispatcher.shortcuts; c != nil {
		c.destroyed = true
		c.Clear()
	}
	if host := w.managed(); host != nil && host.chrome != nil {
		host.chrome.destroy()
	}
	w.destroy.Emit()

	w.dispatcher.decoration = nil
	if host := w.managed(); host != nil && host.controls != nil {
		host.controls.release()
		host.controls = nil
	}

	if w.root != nil {
		root := w.root
		root.base().detachRoot(root)
		root.base().destroy(root)
	}
	if w.inputMethod != nil {
		w.imClient = nil
		w.inputMethod.Destroy() // release the native input context before the window
		w.inputMethod = nil
	}
	if w.cursor != nil {
		w.cursor.Destroy()
		w.cursor = nil
	}
	if w.painter != nil {
		w.painter.Destroy()
		w.painter = nil
	}
	if w.platformWindow != nil {
		w.platformWindow.Destroy()
		w.platformWindow = nil
	}
	if w.app != nil {
		w.app.removeSurface(w.owner())
	}
}

func (w *surfaceBase) Snapshot() SurfaceInfo {
	info := SurfaceInfo{
		Visible: w.Visible(), Focused: w.Focused() && !w.destroyed,
		ID: w.ID(),
		Bounds: geometry.Rect(
			0,
			0,
			w.width,
			w.height,
		),
	}
	if w.root != nil {
		info.Widget = w.root.Snapshot()
	}
	if host := w.managed(); host != nil {
		info.Title = host.Title()
		if host.controls != nil && host.controls.Visible() {
			controls := host.controls.Snapshot()
			info.Controls = &controls
		}
	}
	return info
}

func (w *surfaceBase) Popovers() []PopoverTarget {
	result := make([]PopoverTarget, 0, len(w.popovers))
	if !w.destroyed {
		for _, p := range w.popovers {
			if p.target != nil {
				result = append(result, p.target)
			}
		}
	}
	return result
}

// ownPopover retains hidden native resources until release or Surface cleanup.
func (w *surfaceBase) ownPopover(p *popover) {
	if w.ownedPopovers == nil {
		w.ownedPopovers = make(map[*popover]struct{})
	}
	w.ownedPopovers[p] = struct{}{}
}
func (w *surfaceBase) disownPopover(p *popover) { delete(w.ownedPopovers, p) }

func (w *surfaceBase) addPopover(p *popover) {
	w.popoversShown++
	if !w.destroyed && !slices.Contains(w.popovers, p) {
		w.popovers = append(w.popovers, p)
		w.dragControllersChanged()
	}
}

func (w *surfaceBase) removePopover(p *popover) {
	if i := slices.Index(w.popovers, p); i >= 0 {
		w.popovers = slices.Delete(w.popovers, i, i+1)
		w.dragControllersChanged()
	}
}

func (w *surfaceBase) CommitText(text string) error {
	return commitText(w.owner(), text)
}

func (w *surfaceBase) DispatchEvent(event events.Event) error {
	if frame, ok := event.(events.PointerFrameEvent); ok {
		return w.dispatchOverlayFrame(frame)
	}
	if _, ok := event.(events.DestroyEvent); ok {
		w.Destroy()
		return nil
	}
	if e, ok := event.(events.DragSourceEvent); ok {
		w.app.dispatchDragSourceEvent(e)
		return nil
	}
	if w.destroyed {
		return nil
	}
	switch e := event.(type) {
	case events.InputPanelEvent:
		w.preservePanelFocus()
		w.requestLayout()
		if w.panel != nil {
			w.panel.changed.Emit()
		}
		return nil
	case events.MenuEvent:
		if host := w.managed(); host != nil && host.menuBar != nil {
			host.menuBar.dispatchMenu(e)
		}
		return nil
	}

	if modalRootBlocked(w.owner()) {
		switch e := event.(type) {
		case events.KeyEvent:
			modalPreventDefault(e)
			return nil
		case events.PointerEvent:
			if e.PointerType != events.PointerTypeMouse {
				return nil
			}
			// Preserve pointer facts without running hover or gesture controllers.
			w.cursorPosition = e.Position
			w.cursorInside = e.EventType != events.PointerLeave && containsPoint(geometry.Rect(0, 0, w.width, w.height), e.Position)
			w.dispatcher.pointerEvent = e
			w.dispatcher.pointerInside = w.cursorInside
			return nil
		case events.EditMenuEvent, events.NativeGestureEvent, events.WheelEvent, events.CloseEvent:
			return nil
		case events.DragOfferEvent:
			if e.EventType == events.DragDrop {
				_ = e.Offer.Finish(0)
			}
			return nil
		case events.DragDataEvent:
			return nil
		}
	}
	ensureModal(w.owner())
	if w.destroyed {
		return nil
	}
	switch e := event.(type) {
	case events.WindowMoveEvent:
		w.ownerMoved()
		return nil
	case events.WindowFramePressEvent:
		// The system owns the gesture. Notify the same outside-press
		// listeners without starting a client pointer sequence.
		w.tooltip.dismiss(true)
		if w.destroyed {
			return nil
		}
		if w.modalTarget != nil {
			w.notifyModalPress(e.Press)
		} else {
			w.notifyPopovers(e.Press)
		}
		return nil
	}
	w.tooltip.dismissOnEvent(w.owner(), event)
	if w.destroyed {
		return nil
	}
	if handled := w.routeOverlayDrag(event); handled {
		return nil
	}
	if e, ok := event.(events.DragOfferEvent); ok {
		if w.modalTarget != nil {
			if e.EventType == events.DragDrop {
				_ = e.Offer.Finish(0)
			}
			return nil
		}
		w.dispatchDragOffer(w.owner(), e)
		return nil
	}
	if e, ok := event.(events.DragDataEvent); ok {
		w.dispatchDragData(w.owner(), e)
		return nil
	}
	switch e := event.(type) {
	case events.PointerEvent:
		if e.PointerType != events.PointerTypeMouse {
			break
		}
		moved := !w.cursorInside || w.cursorPosition != e.Position
		w.cursorPosition = e.Position
		w.cursorInside = e.EventType != events.PointerLeave && containsPoint(geometry.Rect(0, 0, w.width, w.height), e.Position)
		defer w.applyCursor()
		if moved && (e.EventType == events.PointerMove || e.EventType == events.PointerEnter) && w.observePopoverPointer(e) {
			return nil
		}
	case events.FocusEvent:
		if !e.Focused {
			w.cursorInside = false
		}
		defer w.applyCursor()
	case events.StateEvent, events.SizeEvent:
		defer w.applyCursor()
	}
	if controller := w.dispatcher.hostController; controller != nil {
		switch e := event.(type) {
		case events.FocusEvent:
			if !e.Focused {
				controller.Reset()
			}
		case events.StateEvent, events.SizeEvent:
			controller.Reset()
		}
		if w.modalTarget != nil {
			controller.Reset()
		}
	}
	// Only surfaces present at the start of this event may react to it. A close
	// callback can destroy the owner or install a different input target.
	modal := w.modalTarget
	if handled, err := w.routeOverlayInput(event); handled {
		return err
	}
	if w.notifyPopovers(event) || w.destroyed {
		return nil
	}
	if w.modalTarget == modal && w.routeToModalTarget(event) || w.destroyed {
		return nil
	}
	if wheel, ok := event.(events.WheelEvent); ok && w.notifySharedWheel(w.owner(), wheel) {
		return nil
	}
	switch event := event.(type) {
	case events.SafeAreaEvent:
		w.requestLayout()
	case events.SurfaceEvent:
		w.surfaceChanged()
		if !event.State.Ready {
			// Drawable replacement does not revoke an independent touch stream.
			if s := w.dispatcher.gesture; s != nil {
				s.cancel(GestureInterrupted)
			}
			w.cancelDragInput()
		}
		if event.State.Ready {
			w.requestLayout()
		}
	case events.VisibilityEvent:
		w.observeVisibility(event.Visible)
	case events.CloseEvent:
		if host := w.managed(); host != nil {
			allow := true
			host.closeRequest.Emit(&allow)
			if allow {
				host.Destroy()
			}
		}
	case events.SizeEvent:
		if event.Height < w.height || event.Width < w.width {
			w.preservePanelFocus()
		}
		w.width = event.Width
		w.height = event.Height
		w.pixelWidth = event.PixelWidth
		w.pixelHeight = event.PixelHeight
		w.requestLayout()
		w.nativeChanged()
	case events.FocusEvent:
		if host := w.managed(); host != nil && host.chrome != nil {
			host.chrome.focusChanged()
		}
		if w.destroyed {
			return nil
		}
		w.setFocused(event.Focused)
		if w.destroyed {
			return nil
		}
		return w.dispatcher.DispatchEvent(w.owner(), event)
	case events.StateEvent:
		if w.managed() == nil {
			return nil
		}
		switch event.State {
		case WindowStateHidden, WindowStateMinimized:
			w.observeVisibility(false)
		case WindowStateNormal, WindowStateMaximized, WindowStateFullscreen:
			w.observeVisibility(true)
		}
		w.nativeChanged()
		if w.destroyed {
			return nil
		}
		w.managed().stateChanged.Emit(event.State)
	case events.PaintEvent:
		if host := w.managed(); host != nil {
			w.paintAt(event.FrameTime, host.paint)
		} else {
			w.paintAt(event.FrameTime, w.paint)
		}
	case events.PointerEvent:
		err := w.dispatcher.DispatchEvent(w.owner(), event)
		return err
	case events.KeyEvent:
		err := w.dispatcher.DispatchEvent(w.owner(), event)
		w.applyCursor() // re-resolve in case the focused widget changed its cursor (e.g., hide-on-typing)
		return err
	default:
		return w.dispatcher.DispatchEvent(w.owner(), event)
	}
	return nil
}

func (w *surfaceBase) Shortcuts() *ShortcutController {
	if w.dispatcher.shortcuts == nil {
		w.dispatcher.shortcuts = NewShortcutController()
		w.dispatcher.shortcuts.changed.Connect(w.shortcutChanges.Emit)
		w.dispatcher.shortcuts.destroyed = w.destroyed
	}
	return w.dispatcher.shortcuts
}

func (w *surfaceBase) ConnectDestroy(fn func()) signal.Handle {
	if w.destroyed {
		return signal.Handles(nil)
	}
	return w.destroy.Connect(fn)
}

func (w *surfaceBase) ConnectFocus(fn func(bool)) signal.Handle {
	if w.destroyed {
		return signal.Handles(nil)
	}
	return w.focusChanged.Connect(func(focused bool) {
		if !w.destroyed {
			fn(focused)
		}
	})
}

func (w *surfaceBase) onEvent(event events.Event) {
	_ = w.DispatchEvent(event)
}

// SetModalTarget installs (or with nil clears) the window's modal input target.
// See the Window interface.
func (w *surfaceBase) SetModalTarget(target ModalTarget) {
	if w.destroyed {
		return
	}
	if target != nil && !modalTargetAllowed(w.owner(), target) {
		return
	}
	previous := w.modalTarget
	epoch := w.tooltip.epoch
	w.tooltip.dismiss(false)
	if w.destroyed || w.tooltip.epoch != epoch+1 {
		return
	}
	w.modalTarget = target
	if old, ok := previous.(*popover); ok && old != target {
		old.dispatcher.cancelKeyFeedback()
	}
	if target != nil {
		w.blockOverlayStreams()
	}
	notifyRootContext(w.owner())
	if w.destroyed || w.modalTarget != target {
		return
	}
	if target != nil {
		w.cancelInput(GestureInterrupted)
		if w.destroyed || w.modalTarget != target {
			return
		}
	}
	if old, ok := previous.(*popover); ok && target != nil && old != target && old.visible && !popoverModalContext(old, target) {
		// A gesture begun on the old modal root must not resume when its
		// child closes, even if its release arrives after focus is restored.
		old.cancelInput(GestureInterrupted)
		if w.destroyed || w.modalTarget != target {
			return
		}
	}
	if target != nil && previous == nil {
		w.imReset()
		if w.destroyed {
			return
		}
	}
	w.imSetEnabled(w.activeIM != nil)
	w.applyCursor()
}

// Visible popovers may coordinate their descendants with pointer facts from
// the native owner. This observation does not redirect or consume owner input;
// only callbacks that replace its input context stop the original event.
func (w *surfaceBase) observePopoverPointer(event events.PointerEvent) bool {
	root, modal, shown := w.Widget(), w.modalTarget, w.popoversShown
	for _, p := range slices.Clone(w.popovers) {
		if !p.Visible() || p.owner != w.owner() || p.ownerPointer == nil || modal != nil && modal != p || !modalWidgetAllowed(p.anchor) {
			continue
		}
		p.ownerPointer(event)
		if w.destroyed || w.Widget() != root || w.modalTarget != modal || w.popoversShown != shown {
			return true
		}
	}
	return false
}

// ownerMoved takes one snapshot for both dismissal and positioning. Callbacks
// may replace even a cached host with a new occurrence of the same popover.
func (w *surfaceBase) ownerMoved() {
	targets := make([]*popoverTarget, 0, len(w.popovers))
	for _, p := range w.popovers {
		if p.target != nil {
			targets = append(targets, p.target)
		}
	}
	w.tooltip.dismiss(true)
	for i := len(targets) - 1; i >= 0 && !w.destroyed; i-- {
		if target := targets[i]; target.Visible() {
			target.host.ownerMove.Emit(target)
		}
	}
	// Re-submit parent before child. A desktop move can leave the entire
	// widget tree unchanged and may never cause a paint notification.
	for _, target := range targets {
		if w.destroyed {
			return
		}
		p := target.host
		if !target.Visible() || p.presentationMode != PopoverPresentationNative {
			continue
		}
		p.positionValid = false
		if !p.refreshAnchor() && target.Visible() {
			// Keep tracking during the native move loop even when the new
			// work area requires measuring and allocating the body again.
			p.reposition()
			if target.Visible() {
				p.RequestLayout()
			}
		}
	}
}

// Capture occurrences before callbacks can reopen a surface or borrow its host.
// The owner continues a modeless press only if its original target still exists.
func (w *surfaceBase) notifyPopovers(event events.Event) bool {
	press, pointer := event.(events.PointerEvent)
	focus, focusing := event.(events.FocusEvent)
	if !focusing && (!pointer || press.EventType != events.PointerDown || w.modalTarget != nil) {
		return false
	}
	modal := w.modalTarget
	var root, picked Widget
	shown := w.popoversShown
	if pointer && len(w.popovers) > 0 {
		root = w.Widget()
		picked = w.dispatcher.pick(root, press.Position)
	}
	entries := make([]*popoverTarget, 0, len(w.popovers))
	for _, p := range w.popovers {
		if p.target != nil && (focusing || !p.modal) {
			entries = append(entries, p.target)
		}
	}
	if focusing && !focus.Focused && modal != nil {
		if _, ok := modal.(*popover); !ok {
			modal.RequestDismiss()
		}
	}
	for i := len(entries) - 1; i >= 0 && !w.destroyed; i-- {
		entry := entries[i]
		if !entry.Visible() {
			continue
		}
		p := entry.host
		if focusing {
			if !focus.Focused {
				p.dispatcher.cancelKeyFeedback()
			}
			p.ownerFocus.Emit(entry, focus.Focused)
			continue
		}
		p.outsidePress.Emit(entry, press)
		if w.destroyed || w.modalTarget != modal || w.popoversShown != shown || w.Widget() != root || w.dispatcher.pick(root, press.Position) != picked {
			return true
		}
	}
	return w.destroyed
}

func (w *surfaceBase) notifyModalPress(e events.PointerEvent) {
	if p, ok := w.modalTarget.(*popover); ok {
		p.outsidePress.Emit(p.target, e)
	} else if w.modalTarget != nil {
		w.modalTarget.RequestDismiss()
	}
}

// Modal input never reaches the underlying owner, even if a callback hides
// the active target. Escape follows the normal keyboard dispatch path.
func (w *surfaceBase) routeToModalTarget(event events.Event) bool {
	if w.modalTarget == nil {
		return false
	}
	switch e := event.(type) {
	case events.KeyEvent:
		e.PreventDefault() // never deliver owner text after forwarding to a popup
		// Escape is also a key: its meaning belongs to the target's policy.
		// Give it a separate result after suppressing the owner's native default.
		handled := false
		e.Handled = &handled
		_ = w.modalTarget.DispatchEvent(e)
		return true
	case events.PointerEvent:
		if e.EventType == events.PointerDown {
			setFocusVisible(w.owner(), false)
			w.notifyModalPress(e)
			if w.destroyed {
				return true
			}
			w.cancelInput(GestureInterrupted)
		}
		return true // swallow the window's own pointer while a modal target is open
	case events.NativeGestureEvent, events.WheelEvent:
		return true
	}
	return false
}

// PlatformWindow is the escape hatch to the underlying platform window.
func (w *surfaceBase) PlatformWindow() platform.Window { return w.platformWindow }

// RequestLayout satisfies Root: schedule a relayout of this host.
func (w *surfaceBase) RequestLayout() { w.requestLayout() }

func (w *surfaceBase) requestLayout() {
	w.rootBase.requestLayout(w.platformWindow)
}

func (w *surfaceBase) requestPaint() error {
	return w.rootBase.requestPaint(w.platformWindow)
}

func (w *surfaceBase) setFocused(focused bool) {
	if w.focused == focused {
		return
	}
	w.focused = focused
	if !focused {
		w.panelReveal.cancel()
	}
	w.focusChanged.Emit(focused)
}

func (w *surfaceBase) setFocusedWidget(widget Widget) {
	if w.focusedWidget == widget {
		w.syncWidgetFocus()
		return
	}
	w.focusedWidget = widget
	w.updateInputMethod(widget)
	if w.focusedWidget == widget && w.panelVisible {
		w.revealPanelEditor()
	}
	w.syncWidgetFocus()
	w.requestPaint()
}

// Changing logical widget focus is not a native window focus observation.
// In particular, it must not cancel a tap while that tap is committing focus.
func (w *surfaceBase) syncWidgetFocus() {
	w.dispatcher.updateFocus(w.dispatcher.treeRoot(w.Widget(), w.focusedWidget), w.focusedWidget)
	e := events.FocusEvent{Focused: w.focused}
	w.tooltip.dismissOnEvent(w.owner(), e)
	w.tooltip.afterEvent(w.owner(), e, false)
}

// updateInputMethod queries before disturbing the old binding. Queries and
// native reset may call application code; a newer request owns the result.
func (w *surfaceBase) updateInputMethod(focused Widget) {
	w.imRevision++
	revision := w.imRevision
	im := imContextOf(focused)
	if w.destroyed || revision != w.imRevision || w.focusedWidget != focused {
		return
	}
	if focused != nil && (focused.base().destroyed || focused.Root() != w.owner()) {
		return
	}
	if w.imWidget == focused && sameIMContext(w.activeIM, im) {
		return
	}
	if w.activeIM != nil {
		w.imReset()
		if w.destroyed || revision != w.imRevision {
			return
		}
		w.activeIM.setSurface(nil)
	}
	w.imBinding++
	w.activeIM, w.imWidget = im, focused
	if im != nil {
		im.setSurface(w.owner().(inputMethodHost))
	}
	w.imSetEnabled(im != nil)
}

// IMContext can be embedded in non-comparable application wrappers. Compare
// the sealed context identity, never the interface's dynamic wrapper value.
func sameIMContext(a, b IMContext) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.contextIdentity() == b.contextIdentity()
}

func (w *surfaceBase) imMethod() platform.InputMethod {
	if w.destroyed || w.imClient == nil {
		return nil
	}
	return w.inputMethod
}

func (w *surfaceBase) imSetEnabled(enabled bool) {
	w.panelReveal.cancel()
	if w.inputMethod == nil {
		return
	}
	ctx := w.activeIM
	if enabled && ctx != nil && !modalRootBlocked(w.owner()) && w.modalTarget == nil {
		w.imClient = w.newIMClient()
		w.inputMethod.SetClient(w.imClient)
		return
	}
	// A modal target can suspend input while the editor keeps GUI focus.
	// Native Reset need not report an empty preedit. Revoke the binding first
	// and cancel only the projection that belonged to this suspension.
	w.imClient = nil
	w.inputMethod.SetClient(nil)
	if !w.destroyed && w.imClient == nil && ctx != nil && sameIMContext(ctx, w.activeIM) && ctx.hasPreedit() {
		ctx.emitPreedit("", 0)
	}
}

// imSetCaretRect is called by the active IMContext: it offsets the context's
// widget-local caret rect into window coordinates and forwards it to the platform.
func (w *surfaceBase) imSetCaretRect(local geometry.Rectangle) {
	if w.inputMethod == nil || w.focusedWidget == nil {
		return
	}
	w.inputMethod.SetCaretRect(widgetCoordinates(w.focusedWidget).rect(local))
}

// Native reset cannot recurse. Only the client being reset is silenced:
// SetClient may synchronously deliver input to a new binding before Reset returns.
func (w *surfaceBase) imReset() {
	if w.inputMethod != nil && !w.imResetting {
		w.imResetting, w.imResetClient = true, w.imClient
		defer func() { w.imResetting, w.imResetClient = false, nil }()
		w.inputMethod.Reset()
	}
}

// applyCursor uses the accepted gesture's owner while captured, otherwise the
// live hover path. The innermost non-Default cursor wins. Hover still updates
// during capture; ending or handing off the gesture restores that live cursor.
func (w *surfaceBase) applyCursor() {
	if w.destroyed || w.cursor == nil {
		return
	}
	dispatcher, root := &w.dispatcher, w.Widget()
	if target := w.overlayInput.hover; target != nil && target.Visible() {
		dispatcher, root = &target.host.dispatcher, target.Widget()
	}
	for _, stream := range w.overlayInput.contacts {
		if stream.target != nil && stream.target.Visible() && stream.target.host.dispatcher.captureTarget != nil {
			dispatcher, root = &stream.target.host.dispatcher, stream.target.Widget()
			break
		}
	}
	shape := resolveCursor(root, dispatcher)
	if host := w.managed(); host != nil {
		if frame := host.frameCursor(); frame != CursorDefault {
			shape = frame
		}
	}
	if w.destroyed || w.cursor == nil {
		return
	}
	platformShape := platform.CursorShape(shape)
	if platformShape == w.lastCursor {
		return
	}
	w.lastCursor = platformShape
	w.cursor.SetShape(platformShape)
}

// Bind callbacks to this particular focus grant. A late native callback must
// never resolve its target by looking up the window's new focused widget.
func (w *surfaceBase) newIMClient() *platform.InputMethodClient {
	client := new(platform.InputMethodClient)
	ctx := w.activeIM.contextIdentity()
	widget := w.focusedWidget
	current := func() bool {
		return !w.destroyed && w.imClient == client && w.focusedWidget == widget &&
			widget != nil && !widget.base().destroyed && w.modalTarget == nil &&
			!modalRootBlocked(w.owner()) && modalWidgetAllowed(widget)
	}
	t := ctx.editor
	client.Apply = func(r platform.InputMethodResult) bool {
		if w.imResetClient == client || !current() {
			return false
		}
		ensureModal(w.owner())
		if !current() {
			return false
		}
		if t != nil && (t.suspended || t.readOnly || !IsEnabled(widget)) {
			return false
		}
		switch r.Kind {
		case platform.InputMethodCommit:
			if t == nil {
				w.onInputMethod(r)
				return current()
			}
			model, rev := t.model, t.model.Revision()
			empty := r.Text == "" && t.selection.Anchor == t.selection.Caret
			w.onInputMethod(r)
			return current() && t.model == model && (model.Revision() == rev+1 || empty && model.Revision() == rev)
		case platform.InputMethodPreedit:
			w.onInputMethod(r)
			if !current() {
				return false
			}
			if t != nil && t.preedit != nil {
				if r.HasSelection {
					a := textedit.ClampOffset(r.Text, r.Anchor)
					start := t.preedit.Replacement().Start
					t.compositionSelection = TextSelection{Anchor: start + len(t.normalizeInput(r.Text[:a])), Caret: start + t.preedit.Caret()}
				}
				t.retainOnBlur = r.RetainOnBlur
			}
			return true
		case platform.InputMethodCancel:
			ctx.emitPreedit("", 0)
			return true
		}
		if t == nil {
			return false
		}
		return t.applyIM(r, current)
	}
	if t == nil {
		return client
	}
	client.State = func() platform.InputMethodState {
		if current() {
			return t.imState()
		}
		return platform.InputMethodState{ComposingStart: -1, ComposingEnd: -1}
	}
	client.Text = func(start, end int) string {
		if !current() {
			return ""
		}
		return t.imText(start, end)
	}
	client.CaretRect = func(pos int) (geometry.Rectangle, bool) {
		if !current() || pos < 0 || pos > t.imState().Length {
			return geometry.Rectangle{}, false
		}
		index := t.displayLineAt(pos)
		p := t.paragraph(index)
		if !current() {
			return geometry.Rectangle{}, false
		}
		caret, ok := t.documentPosition(index, p, textedit.Position{Offset: pos, Upstream: pos == t.displayCaret().Offset && t.caretUpstream})
		return widgetCoordinates(widget).rect(caret.rect(float64(t.offset.X), float64(t.offset.Y))), ok
	}
	client.SelectionRects = func(start, end int) []geometry.Rectangle {
		if !current() || start < 0 || start >= end || end > t.imState().Length {
			return nil
		}
		origin := widgetCoordinates(widget)
		var result []geometry.Rectangle
		for i := max(t.displayLineAt(start), t.heights.At(max(0, t.offset.Y-t.padding.Top))); i < t.displayLineCount(); i++ {
			if t.heights.Top64(i)+float64(t.padding.Top-t.offset.Y) >= float64(t.viewport.Height) {
				break
			}
			rng := t.displayLineRange(i)
			if rng.Start >= end {
				break
			}
			if p := t.paragraphs[i]; p != nil && rng.End > start {
				point := t.paragraphOrigin(i, p)
				for _, rect := range t.visibleSelection(p, TextRange{Start: start - rng.Start, End: end - rng.Start}, point) {
					result = append(result, origin.rect(rect.Translate(point)))
				}
			}
		}
		return result
	}
	client.PositionAt = func(point geometry.Point) (int, bool) {
		if !current() {
			return 0, false
		}
		pos := t.hitText(widgetCoordinates(widget).localPoint(point))
		return pos.Offset, current()
	}
	return client
}
