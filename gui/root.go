package gui

import (
	"fmt"
	"image"
	"log"
	"math"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/internal/diagnostic"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/style"
)

// Root is the host a widget lives in — a Surface or a Popover. Widgets reach it
// via Root() and depend only on this interface, never on the concrete host type.
type Root interface {
	Widget() Widget
	RequestPaint() error
	RequestLayout()
	// ConnectFrame observes a GUI-thread update before layout and painting.
	// Connecting does not request drawing; request the first and subsequent
	// frames with RequestPaint. The timestamp is shared by all frame listeners.
	ConnectFrame(func(time.Time)) signal.Handle
	// ConnectBeforePaint prepares derived drawing data on the GUI thread after
	// this frame's layout and before Painter.Begin. It runs once per paint,
	// including frames without layout. Do not draw, mutate the widget tree or
	// synchronously rebuild UI here. RequestLayout and RequestPaint schedule
	// later work; they do not restart the current frame. Connecting does not
	// request frames, and RenderWidget does not emit this signal.
	ConnectBeforePaint(func()) signal.Handle
	// ConnectAfterPaint draws after the Widget trees and host decorations, before
	// presentation. bounds is the complete surface in local DIP. Each callback
	// starts with an identity transform and full clip; Save/Restore must balance.
	// Like Widget.Paint it must not mutate the tree, destroy the host or nest
	// rendering. Painter is borrowed only for this call. RenderWidget does not
	// emit this signal. Connecting does not request frames; use RequestPaint.
	ConnectAfterPaint(func(Painter, geometry.Rectangle)) signal.Handle
}

// paintRequester is the native surface capability a host notifies to schedule
// a repaint (platform.Window and platform.Popup both provide it).
type paintRequester interface {
	RequestPaint() error
}

// rootBase is the common internal state of every widget host (window, popover):
// frame, input, drag-and-drop and the current native surface. Each host embeds
// its own instance; native window and popover policy remains in those hosts.
type rootBase struct {
	lifecycleDepth int
	contentEdit    *contentEdit
	contextChanged signal.Signal0     // logical ancestry, enablement and modal context
	overlays       []*popover         // visible roots sharing this actual drawing target
	shared         *sharedPopoverSlot // one child presentation cache per actual host
	modal          *modalState
	app            *application
	dispatcher     EventDispatcher
	drag           dragHostState
	dragTarget     dragTargetState
	dragMotion     dragMotionState
	surfaceEpoch   uint64 // invalidates callbacks from a replaced native surface
	surface        platform.Surface
	transparent    bool // immutable native surface configuration, not its style
	painter        graphics.Painter
	width          float32 // logical (DIP)
	height         float32 // logical (DIP)
	pixelWidth     float32 // physical (backing) pixels
	pixelHeight    float32 // physical (backing) pixels
	contentScale   float32 // positive uniform Widget-to-surface scale; zero means 1
	stateStyles    map[Widget]stateMeasurement
	layoutDirty    bool
	paintDirty     bool
	focusedWidget  Widget
	focusVisible   bool // input-managed keyboard hint mode, independent per host
	frames         signal.Signal1[time.Time]
	beforePaint    signal.Signal0
	afterPaint     signal.Signal2[*painter, geometry.Rectangle]
	framePainting  bool
	framePending   bool
	frameSuspended bool
	frameDestroyed bool
	frameEpoch     uint64
	lastFrame      time.Time
	paintTime      time.Time // scoped to the current platform notification
	frameCapture   *diagnostic.FrameRecord
	frameTrace     *frameTrace
	frameRequester paintRequester

	screenClip      geometry.Rectangle // host-provided structural clip, never an offscreen target
	screenClipValid bool
	screenTarget    paintTarget
	screenPaint     uint64             // Per screen traversal, independent of the surface lifetime.
	safeArea        geometry.Rectangle // Placement observation for the last layout, in this Root's DIP.
	safeAreaValid   bool
	panelVisible    bool
	panelOcclusion  []geometry.Rectangle // Local obstructions inside the usable area, in client DIP.
	panelReveal     panelRevealRequest
}

func (b *rootBase) rootState() *rootBase { return b }

// Query the live lease, rather than relying on a queued SurfaceEvent. Native
// destruction can revoke it while the GOUI thread is still processing a frame.
func (b *rootBase) surfaceReady() bool {
	return b.surface == nil || b.surface.SurfaceState().Ready
}

func (b *rootBase) surfaceChanged() {
	b.surfaceEpoch++
	b.framePending = false
	b.paintDirty = true
}

func (b *rootBase) cancelInput(reason GestureCancelReason) {
	b.dispatcher.cancelInput(reason)
	b.cancelDragInput()
}
func (b *rootBase) cancelDragInput() {
	b.clearDragMotion()
	state := b.dragTarget
	b.leaveDragTarget()
	if state.reading && state.offer != nil {
		_ = state.offer.Finish(0)
	}
}

func (b *rootBase) Transparent() bool { return b.transparent }

// FocusedWidget returns the widget holding keyboard focus, or nil.
func (b *rootBase) FocusedWidget() Widget { return b.focusedWidget }

// Keep the old host and its drawing resources available through synchronous
// widget callbacks. Destruction still revokes new work immediately.
type widgetLifecycle struct {
	surface *surfaceBase
	popup   *popover
}

func beginWidgetLifecycle(root Root) widgetLifecycle {
	if p, ok := root.(*popover); ok {
		p.lifecycleDepth++
		return widgetLifecycle{popup: p}
	}
	w := surfaceCore(root)
	if w != nil {
		w.lifecycleDepth++
	}
	return widgetLifecycle{surface: w}
}

func (l widgetLifecycle) end() {
	if p := l.popup; p != nil {
		p.lifecycleDepth--
		if p.lifecycleDepth == 0 {
			p.finishRelease()
		}
	}
	if w := l.surface; w != nil {
		w.lifecycleDepth--
		if w.lifecycleDepth == 0 {
			w.finishDestroy()
		}
	}
}

func rootClosing(root Root) bool {
	if p, ok := root.(*popover); ok {
		owner := surfaceCore(p.owner)
		return p.destroyed || p.releasePending || owner != nil && owner.destroyed
	}
	w := surfaceCore(root)
	return w != nil && w.destroyed
}

// SetWidget may be called from the old content's Unmap or Unmount. Keep
// the old binding intact until cleanup finishes, then honor the latest
// request (including an explicit nil) before mounting anything else.
type contentEdit struct {
	slot    *Widget
	next    Widget
	pending bool
}

func (b *rootBase) replaceContent(owner Root, slot *Widget, next Widget) {
	if edit := b.contentEdit; edit != nil {
		edit.next, edit.pending = next, true
		return
	}
	edit := &contentEdit{slot: slot, next: next, pending: true}
	b.contentEdit = edit
	defer func() { b.contentEdit = nil }()
	for edit.pending && !rootClosing(owner) {
		widget := edit.next
		edit.pending = false
		if *slot == widget || widget != nil && widget.base().destroyed {
			continue
		}
		if old := *slot; old != nil && old.Root() == owner {
			old.base().detachRoot(old)
		}
		if rootClosing(owner) {
			return
		}
		*slot = nil
		if edit.pending || widget == nil {
			continue
		}
		// Releasing the source can itself change the destination.
		if !releaseWidget(widget) || rootClosing(owner) || edit.pending {
			continue
		}
		*slot = widget
		widget.base().attachRoot(owner, widget)
	}
}

// Release both ends of an existing content binding. Auxiliary trees (for
// example window controls) never own the host's public content slot.
func releaseWidget(widget Widget) bool {
	b := widget.base()
	if b.destroyed || b.unmounting || b.reparenting {
		return false
	}
	if root := b.parentRoot; root != nil {
		host, ok := root.(interface {
			SetWidget(Widget)
			rootState() *rootBase
		})
		if !ok || root.Widget() != widget || rootClosing(root) {
			return false
		}
		if edit := host.rootState().contentEdit; edit != nil {
			// A transfer from the new content's own Map must complete
			// synchronously. Its host is already processing SetWidget.
			b.detachRoot(widget)
			// Destruction owns the outgoing tree until final cleanup,
			// even if its back-link has already been severed.
			if rootClosing(root) {
				return false
			}
			*edit.slot = nil
		} else {
			host.SetWidget(nil)
			if rootClosing(root) {
				return false
			}
		}
	} else if b.parentWidget != nil {
		b.setParent(widget, nil)
	}
	return !b.destroyed && b.parentRoot == nil && b.parentWidget == nil
}

// requestLayout schedules a relayout of the next frame.
func (b *rootBase) requestLayout(platform paintRequester) {
	if r := diagnosticRoot(b); r != nil {
		r.LayoutRequests++
	}
	b.layoutDirty = true
	b.requestPaint(platform)
}

// paintFrame runs one layout + paint frame for the host's content. The dirty
// flags are consumed *before* the work: layout and painting may issue new
// requests (e.g. a virtualized ListView measures its items during Arrange and
// requests a relayout), and those must survive to schedule the next frame
// instead of being cleared here.
func (b *rootBase) paintFrame(content Widget, background style.Style) {
	if b.painter == nil || !b.beginFrame() {
		return
	}
	defer b.endFrame()
	b.layoutFrame(content)
	if content != nil && content.Root() != nil {
		refreshAnchoredPopovers(content.Root())
	}
	b.drawFrame(content, background)
}

// layoutFrame is shared by windows and popovers. Windows seed controls bounds
// first, query the row height afterwards, and may apply one reservation pass.
func (b *rootBase) layoutFrame(content Widget) {
	b.layoutFrameIn(content, geometry.Rect(0, 0, b.width, b.height))
}

// layoutFrameIn lets a host reserve its own perimeter without wrapping the
// user's root or changing Widget-local coordinates. Popovers use the full frame.
func (b *rootBase) layoutFrameIn(content Widget, bounds geometry.Rectangle) {
	if b.modal != nil {
		host := b.modal.host
		ensureModal(host)
		if b.frameDestroyed || host.Widget() != content {
			return
		}
	}
	if content == nil {
		b.layoutDirty = false
		return
	}
	if b.layoutDirty {
		observation := b.observeLayout()
		defer observation.end()
		b.layoutDirty = false
		root := content.Root()
		b.refreshSafeArea()
		if b.frameDestroyed || content.Root() != root {
			return
		}
		measureWidget(content, layout.Tight(bounds.Size)) // hosts are extrinsic: content fills them
		if b.frameDestroyed || content.Root() != root {
			return
		}
		if windowVisible(content) {
			content.Arrange(bounds)
		} else {
			content.base().rect = geometry.Rectangle{}
		}
		// A stationary captured pointer may now be over another line or edge.
		// Wait until every ancestor has committed its viewport.
		if drag, ok := b.focusedWidget.(interface{ refreshDragAfterLayout() }); ok && !b.frameDestroyed && content.Root() == root {
			drag.refreshDragAfterLayout()
		}
	}
	if b.panelReveal.client != nil && !b.frameDestroyed {
		request := b.panelReveal
		b.panelReveal.client = nil
		if host := surfaceCore(content.Root()); host != nil && &host.rootBase == b {
			host.revealPanelFocus(request)
		}
	}
}

func (b *rootBase) drawFrame(content Widget, background style.Style, decorations ...Widget) {
	b.drawDecoratedFrame(content, background, style.Style{}, 0, decorations...)
}

func (b *rootBase) frameScale() float32 {
	if b.width > 0 && b.pixelWidth > 0 {
		return b.pixelWidth / b.width
	}
	return 1
}

func (b *rootBase) widgetScale() float32 {
	if b.contentScale == 0 {
		return 1
	}
	return b.contentScale
}

func (b *rootBase) drawDecoratedFrame(content Widget, background, border style.Style, inset float32, decorations ...Widget) {
	body := geometry.Rect(0, 0, b.width, b.height)
	safe := geometry.Rect(inset, inset, max(0, b.width-2*inset), max(0, b.height-2*inset))
	b.drawSurfaceFrame(content, background, border, body, safe, graphics.BoxShadow{}, nil, decorations...)
}

// Hosts supply geometry; the frame renderer knows neither menu nor chrome policy.
func (b *rootBase) drawSurfaceFrame(content Widget, background, border style.Style, body, safe geometry.Rectangle, shadow graphics.BoxShadow, finish func(Painter), decorations ...Widget) {
	if b.painter == nil || b.frameDestroyed || b.frameSuspended || b.surfaceEpoch != b.frameEpoch || !b.surfaceReady() {
		return
	}
	overlays := b.prepareOverlays()
	drawn := false
	defer func() {
		// An interrupted traversal cannot prove that old pixels were erased.
		if !drawn {
			b.screenClipValid = false
		}
		for _, p := range overlays {
			if !drawn {
				p.screenClipValid = false
			}
			p.finishOverlayFrame()
		}
	}()
	b.traceFramePhase("goui.before-paint")
	if f := b.frameCapture; f != nil {
		started := time.Now()
		b.beforePaint.Emit()
		f.Callbacks += time.Since(started)
	} else {
		b.beforePaint.Emit()
	}
	for _, p := range overlays {
		if p.visible && !p.destroyed {
			p.beforePaint.Emit()
		}
	}
	if b.painter == nil || b.frameDestroyed || b.frameSuspended || b.surfaceEpoch != b.frameEpoch || !b.surfaceReady() {
		return
	}
	size := geometry.Size{Width: b.width, Height: b.height}
	// Begin takes the physical (backing) pixel size; scale = physical / logical.
	pixelWidth, pixelHeight := b.pixelWidth, b.pixelHeight
	scale := b.frameScale()
	if b.width <= 0 || b.pixelWidth <= 0 {
		pixelWidth, pixelHeight = size.Width, size.Height
	}

	bounds := geometry.Rect(0, 0, size.Width, size.Height)
	guiPainter := newPainter(b.painter, bounds)
	guiPainter.deviceScale = scale
	b.traceFramePhase("goui.begin")
	if f := b.frameCapture; f != nil {
		backend := b.painter // Preserve the receiver across user callbacks, like defer End below.
		started := time.Now()
		backend.Begin(pixelWidth, pixelHeight, scale)
		f.Begin += time.Since(started)
		defer func() {
			started := time.Now()
			b.endPainter(backend)
			f.End += time.Since(started)
			f.EndReturned = true
			f.Completed = drawn
		}()
		started = time.Now()
		defer func() { f.Paint += time.Since(started) }()
	} else {
		b.painter.Begin(pixelWidth, pixelHeight, scale)
		defer b.endPainter(b.painter)
	}
	b.traceFramePhase("goui.paint")
	if b.frameDestroyed || b.frameSuspended || b.surfaceEpoch != b.frameEpoch || !b.surfaceReady() {
		return
	}
	// Initialize storage independently of the visible body background. Opaque
	// surfaces use black for uncovered pixels; alpha surfaces use transparent zero.
	clearColor := graphics.Color{}
	if !b.transparent {
		clearColor.A = 1
	}
	b.painter.Clear(clearColor)
	guiPainter.applyState()
	b.drawRootContents(guiPainter, content, background, border, body, safe, shadow, finish, decorations...)
	for _, p := range overlays {
		p.drawOverlay(guiPainter)
	}
	if finish != nil {
		finish(guiPainter)
	}

	drawn = !b.frameDestroyed && !b.frameSuspended && b.surfaceEpoch == b.frameEpoch && b.surfaceReady()
}

// drawRootContents draws one logical Root into an already active target.
func (b *rootBase) drawRootContents(guiPainter *painter, content Widget, background, border style.Style, body, safe geometry.Rectangle, shadow graphics.BoxShadow, finish func(Painter), decorations ...Widget) {
	bounds := guiPainter.bounds
	scale := guiPainter.PixelScale()
	radius, _ := border.CornerRadius()
	if shadow.Color.A > 0 && body.Width > 0 && body.Height > 0 {
		b.painter.DrawBoxShadow(body, radius, shadow)
	}
	// Hosts choose their background geometry and structural content clip. A
	// final shape erasure permits full-client content with a rounded silhouette.
	if bg, ok := background.BackgroundColor(); ok && bg != nil {
		radius = radius.Normalize(body.Size)
		if finish == nil {
			insets := borderInsets(styledBorderSides(border), opaqueBorderInset(border))
			paintInsetBackground(guiPainter, body, radius, insets, graphics.ColorOf(bg))
		} else {
			guiPainter.FillRect(body, graphics.ColorOf(bg))
		}
	}
	b.screenClip, b.screenClipValid = safe.Intersect(bounds), true
	b.screenTarget = guiPainter.paintTarget
	b.screenPaint++
	if !emptyRect(safe) {
		tree := paintTree{p: guiPainter, screenPaint: b.screenPaint}
		tree.draw(content, safe)
		for _, decoration := range decorations {
			tree.draw(decoration, safe)
		}
	}
	// A final shape erasure supplies the outer AA boundary. Move the border's
	// outer contour beyond that boundary while preserving its inner contour,
	// so its own AA is not multiplied by the same boundary a second time.
	borderBounds := body
	if finish != nil && radius.Max() > 0 {
		width, _ := border.BorderWidth()
		if width > 0 {
			margin := 2 / scale
			borderBounds = body.Inset(-margin)
			color, _ := border.BorderColor()
			border = style.Default().CornerRadius(radius.Inset(-margin)).BorderWidth(width + margin).BorderColor(color).BorderSides(styledBorderSides(border)).Style
		}
	}
	PaintStyledBorder(guiPainter, borderBounds, border)
	b.afterPaint.Emit(guiPainter, bounds)
}

func (b *rootBase) endPainter(backend graphics.Painter) {
	if b.frameTrace == nil {
		backend.End()
		return
	}
	b.traceFramePhase("goui.end")
	defer b.traceFramePhase("")
	backend.End()
}

// ConnectBeforePaint observes the host's real presentation frame only.
func (b *rootBase) ConnectBeforePaint(fn func()) signal.Handle {
	if fn == nil || b.frameDestroyed {
		return signal.Handles(nil)
	}
	return b.beforePaint.Connect(func() {
		if !b.frameDestroyed && !b.frameSuspended && b.surfaceEpoch == b.frameEpoch && b.surfaceReady() {
			fn()
		}
	})
}

// ConnectAfterPaint observes the host's real presentation frame only.
func (b *rootBase) ConnectAfterPaint(fn func(Painter, geometry.Rectangle)) signal.Handle {
	if fn == nil || b.frameDestroyed {
		return signal.Handles(nil)
	}
	return b.afterPaint.Connect(func(p *painter, bounds geometry.Rectangle) {
		if !b.frameDestroyed {
			p.paintInBounds("Root.AfterPaint", func(draw Painter) { fn(draw, bounds) }, bounds)
		}
	})
}

func (b *rootBase) renderWidgetImage(widget Widget, scale float32) (image.Image, error) {
	if b.painter == nil {
		return nil, fmt.Errorf("gui: render widget without a painter")
	}
	if scale == 0 {
		scale = b.frameScale()
	}
	rect := widget.Rect()
	w, h := math.Ceil(float64(rect.Width)*float64(scale)), math.Ceil(float64(rect.Height)*float64(scale))
	if scale <= 0 || math.IsNaN(w) || math.IsNaN(h) || w <= 0 || h <= 0 || w > 16384 || h > 16384 {
		return nil, fmt.Errorf("gui: invalid widget render size or scale")
	}
	if r := diagnosticRoot(b); r != nil {
		r.Offscreen++
	}
	return b.painter.RenderImage(int(w), int(h), scale, func() {
		p := newPainter(b.painter, geometry.Rect(0, 0, rect.Width, rect.Height))
		p.deviceScale = scale
		tree := paintTree{p: p, offscreen: true}
		tree.draw(widget, p.bounds)
	})
}

// ConnectFrame observes updates before layout and paint on the GUI thread.
// The sample uses the native frame clock when available, otherwise the
// current monotonic time. It is not a presentation timestamp.
// Connecting does not request a frame. RenderWidget does not emit this signal.
func (b *rootBase) ConnectFrame(fn func(time.Time)) signal.Handle {
	if b.frameDestroyed {
		return signal.Handles(nil)
	}
	return b.frames.Connect(func(now time.Time) {
		if !b.frameDestroyed && !b.frameSuspended && b.surfaceEpoch == b.frameEpoch && b.surfaceReady() {
			fn(now)
		}
	})
}

func (b *rootBase) requestPaint(native paintRequester) error {
	if r := diagnosticRoot(b); r != nil {
		r.PaintRequests++
	}
	b.paintDirty = true
	b.frameRequester = native
	if native == nil || b.frameDestroyed || b.frameSuspended || b.framePainting || b.framePending || !b.surfaceReady() {
		return nil
	}
	return b.submitFrame()
}

func (b *rootBase) frameNow() time.Time {
	if b.app != nil && b.app.timers != nil {
		return b.app.timers.now()
	}
	return time.Now()
}

func (b *rootBase) submitFrame() error {
	if !b.paintDirty || b.framePending || b.frameDestroyed || b.frameSuspended || b.frameRequester == nil || !b.surfaceReady() {
		return nil
	}
	b.framePending = true
	if err := b.frameRequester.RequestPaint(); err != nil {
		b.framePending = false
		return err
	}
	return nil
}

func (b *rootBase) paintAt(at time.Time, paint func()) {
	previous := b.paintTime
	b.paintTime = at
	defer func() { b.paintTime = previous }()
	paint()
}

func (b *rootBase) beginFrame() bool {
	if b.frameDestroyed || b.frameSuspended {
		return false
	}
	if !b.surfaceReady() {
		b.framePending, b.paintDirty = false, true
		return false
	}
	if b.framePainting {
		// A synchronous redraw may have consumed a previously armed notification.
		// Leave a fresh request for the outer frame instead of nesting painters.
		b.framePending, b.paintDirty = false, true
		return false
	}
	b.framePending, b.paintDirty = false, false
	b.framePainting = true
	now := b.frameNow()
	at := b.paintTime
	if at.IsZero() || at.After(now) {
		at = now
	}
	// A synchronous repaint may have sampled a later time than the
	// native callback that follows it. Never move animations backwards.
	if at.Before(b.lastFrame) {
		at = b.lastFrame
	}
	b.lastFrame, b.frameEpoch = at, b.surfaceEpoch
	b.frameCapture = b.beginDiagnosticFrame()
	ready := false
	if b.beginTraceFrame() {
		// The caller only installs endFrame after beginFrame returns successfully.
		defer func() {
			if !ready {
				b.endTraceFrame()
			}
		}()
	}
	if f := b.frameCapture; f != nil {
		started := time.Now()
		b.frames.Emit(b.lastFrame)
		f.Callbacks = time.Since(started)
		b.traceFramePhase("goui.styles")
		started = time.Now()
		b.updateStateStyles()
		f.Styles = time.Since(started)
	} else {
		b.frames.Emit(b.lastFrame)
		b.traceFramePhase("goui.styles")
		b.updateStateStyles()
	}
	b.traceFramePhase("")
	if b.frameDestroyed || b.frameSuspended || b.surfaceEpoch != b.frameEpoch || !b.surfaceReady() {
		b.endFrame()
		return false
	}
	// Arm known demand before layout and presentation can delay the next
	// native frame. On failure the demand survives for endFrame to retry.
	_ = b.submitFrame()
	ready = true
	return true
}

func (b *rootBase) endFrame() {
	if f := b.frameCapture; f != nil {
		b.frameCapture = nil
		f.Finish()
	}
	b.endTraceFrame()
	b.framePainting = false
	if err := b.submitFrame(); err != nil {
		log.Printf("goui: request frame: %v", err)
	}
}

func (b *rootBase) suspendFrames() {
	b.frameSuspended = true
	b.screenClipValid = false
	b.framePending = false
	// Suspension changes the host's effective interaction context as well as
	// its frame eligibility. Observers release transient activity synchronously.
	b.contextChanged.Emit()
}

func (b *rootBase) resumeFrames(native paintRequester) {
	b.frameSuspended = false
	_ = b.requestPaint(native)
}

func (b *rootBase) destroyFrames() {
	b.frameDestroyed = true
	b.modal = nil
	b.stateStyles = nil
	b.suspendFrames()
	b.frameRequester = nil
}

type stateMeasurement struct {
	constraint layout.Constraint
	result     layout.Measurement
	valid      bool
}

func (b *rootBase) updateStateStyles() {
	pending := b.stateStyles
	b.stateStyles = nil // callbacks can schedule a later notification
	for widget, before := range pending {
		if b.frameDestroyed {
			return
		}
		root := widget.Root()
		owner, ok := root.(interface{ rootState() *rootBase })
		if widget.base().destroyed || !ok || owner.rootState() != b {
			continue
		}
		if !ensureWidgetStyle(widget) || widget.Root() != root {
			continue
		}
		if !b.layoutDirty && before.valid {
			after := measureWidget(widget, before.constraint)
			if widget.base().destroyed || widget.Root() != root {
				continue
			}
			if after != before.result {
				widget.RequestLayout()
			}
		}
	}
}

// notifyRootContext publishes logical input/lifecycle context, independently of
// layout and painting. Observers compare their own effective state before work.
func notifyRootContext(root Root) {
	if host, ok := root.(interface{ rootState() *rootBase }); ok {
		host.rootState().contextChanged.Emit()
	}
}
