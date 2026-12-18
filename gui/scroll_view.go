package gui

import (
	"math"
	"runtime"
	"slices"
	"time"

	"github.com/golang-gui/goui/animation"
	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/style"
)

// Scrollable is implemented by scrollable content: the content knows
// its total size and can lay out only the visible portion for a given viewport
// and scroll offset.
type Scrollable interface {
	Widget
	// ContentSize returns the content's total size (used for clamping the
	// scroll offset and for the scrollbar proportions).
	ContentSize() geometry.Size
	// LayoutVisible lays out the visible portion of the content. viewport is
	// the visible area size; offset is the exact logical scroll position. The
	// widget stays at the viewport origin and owns its internal placement.
	LayoutVisible(viewport geometry.Size, offset geometry.Point)
}

// scrollingContent is also used by transparent coordinate boundaries. Keep
// the public Widget identity separate from this optional scrolling behavior.
type scrollingContent interface {
	ContentSize() geometry.Size
	LayoutVisible(geometry.Size, geometry.Point)
}

func scrollingWidget(widget Widget) scrollingContent {
	if wrapper, ok := widget.(interface{ scrollingContent() scrollingContent }); ok {
		return wrapper.scrollingContent()
	}
	content, _ := widget.(Scrollable)
	return content
}

// ScrollIntoViewRequester is optional scrolling-content behavior. Requests use
// content-local DIP coordinates before subtracting the scroll offset. A
// ScrollView connects to its content automatically; the content does not need
// to know its host or write the host's scroll state.
type ScrollIntoViewRequester interface {
	ConnectScrollIntoView(func(geometry.Rectangle)) signal.Handle
}

// ScrollClient receives scroll metrics in DIP and emits position requests.
// Setters must not emit requests. Implementations need not be Widgets. Each
// client must be associated with only one host axis at a time; multiple clients
// may control the same axis. All calls and handle operations are GUI-thread-only.
type ScrollClient interface {
	SetMax(float32)
	SetPageSize(float32)
	SetValue(float32)
	ConnectChange(func(float32)) signal.Handle
}

// ScrollDirection selects the axes available for scrolling. Single-axis modes
// measure ordinary content at the viewport's cross-axis size; Scrollable
// content retains responsibility for its own layout and wrapping policy.
type ScrollDirection uint8

const (
	// ScrollBoth preserves ordinary content's natural width and height.
	ScrollBoth ScrollDirection = iota
	// ScrollVertical fits ordinary content to the viewport width.
	ScrollVertical
	// ScrollHorizontal fits ordinary content to the viewport height.
	ScrollHorizontal
)

// ScrollView is a single-content scrolling container. The content may be a
// Scrollable (virtualized, e.g. ListView) or an ordinary widget tree (viewport
// mode: the tree is arranged at a negative offset and clipped to the viewport).
// Measure follows the child's requested height within the parent's constraints
// and its own MinSize/MaxSize. MainWeight controls remaining-space allocation.
//
// ScrollView is a Bin: SetChild/Child manage the content slot. The two
// ScrollBars and the content viewport are internal structural children; they
// are not exposed through Child/SetChild.
// The shared StyleName resolves frame, trough, thumb and corner parts. The
// corner decorates only the intersection of two visible bars, excluding gaps.
type ScrollView struct {
	WidgetBase
	content          Widget
	viewport         *scrollViewport
	direction        ScrollDirection
	scrollY          float32
	scrollX          float32 // horizontal scroll offset
	contentWidth     float32 // committed content extent at the allocated viewport
	contentHeight    float32 // Measure must not overwrite the current scroll geometry
	lineHeight       float32 // WheelDeltaStep distance; 0 = default text line height
	smoothWheel      bool
	touchInertia     bool
	inertiaParams    ScrollInertiaParams
	motion           scrollMotion
	touch            *scrollTouchController
	wheel            *WheelEventController
	vbar             *ScrollBar // vertical scrollbar (right column)
	hbar             *ScrollBar // horizontal scrollbar (bottom row)
	hOptions         ScrollBarOptions
	vOptions         ScrollBarOptions
	geometry         ScrollGeometry
	revealHandle     signal.Handle
	revealRect       geometry.Rectangle
	revealPending    bool
	revealCorrection bool
	scrollIntent     uint64 // invalidates requests across external content callbacks
	layoutDepth      int
	revealing        bool
	dragAutoScroll   bool
	dragMotion       *DragMotionEventController
	frameInset       float32
	clientBindings   []*scrollClientBinding
	barRevision      uint64
	barStates        [2]scrollAxisState
	barSyncing       bool
	barPending       bool
}

// scrollViewport gives scrolling content a real structural clipping boundary.
// It deliberately has no visual behavior; the GUI traversal paints its child
// automatically and intersects that child's clip with the viewport bounds.
type scrollViewport struct {
	WidgetBase
}

func (*scrollViewport) ClipMode() ClipMode { return ClipChildren }

// ScrollGeometry describes the last completed allocation in ScrollView-local
// DIP. Hidden bars and an absent junction have empty rectangles. Extra spacing
// is outside the bar rectangles and Corner. Measure does not change this value.
type ScrollGeometry struct {
	Viewport   geometry.Rectangle
	HScrollBar geometry.Rectangle
	VScrollBar geometry.Rectangle
	Corner     geometry.Rectangle
}

// ScrollGeometry returns the last completed allocation without forcing layout.
func (sv *ScrollView) ScrollGeometry() ScrollGeometry { return sv.geometry }

// HScrollBarOptions returns the normalized horizontal bar configuration.
func (sv *ScrollView) HScrollBarOptions() ScrollBarOptions { return sv.hOptions }

// SetHScrollBarOptions configures horizontal occupancy and thumb geometry.
// Hiding the bar leaves horizontal scrolling available when Direction allows it.
func (sv *ScrollView) SetHScrollBarOptions(options ScrollBarOptions) {
	sv.setScrollBarOptions(sv.hbar, &sv.hOptions, options)
}

// VScrollBarOptions returns the normalized vertical bar configuration.
func (sv *ScrollView) VScrollBarOptions() ScrollBarOptions { return sv.vOptions }

// SetVScrollBarOptions configures vertical occupancy and thumb geometry.
// Hiding the bar leaves vertical scrolling available when Direction allows it.
func (sv *ScrollView) SetVScrollBarOptions(options ScrollBarOptions) {
	sv.setScrollBarOptions(sv.vbar, &sv.vOptions, options)
}

func (sv *ScrollView) setScrollBarOptions(bar *ScrollBar, current *ScrollBarOptions, options ScrollBarOptions) {
	options = options.normalized()
	if sv.Destroyed() || *current == options {
		return
	}
	cancelGestureController(sv.Root(), bar.drag)
	if sv.Destroyed() {
		return
	}
	*current = options
	bar.SetThickness(options.Thickness)
	bar.SetThumbThickness(options.ThumbThickness)
	sv.RequestLayout()
}

// NewScrollView creates a viewport with MainWeight 1 so it shares a linear
// parent's remaining space. SetMainWeight(0) opts out of that allocation.
func NewScrollView() *ScrollView {
	sv := &ScrollView{dragAutoScroll: true, touchInertia: true, inertiaParams: (ScrollInertiaParams{}).normalized()}
	sv.hOptions, sv.vOptions = (ScrollBarOptions{}).normalized(), (ScrollBarOptions{}).normalized()
	sv.SetMainWeight(1)

	sv.viewport = new(scrollViewport)
	sv.vbar = NewScrollBar(layout.DirectionVertical)
	sv.hbar = NewScrollBar(layout.DirectionHorizontal)
	sv.vbar.ConnectChange(func(v float32) { sv.SetScrollY(v) })
	sv.hbar.ConnectChange(func(v float32) { sv.SetScrollX(v) })

	// Attach structural children in paint order: content viewport first, then
	// scrollbars above it. setParent bypasses the Bin guard because SetChild /
	// Child describe only the public content slot.
	sv.viewport.base().setParent(sv.viewport, sv)
	sv.vbar.base().setParent(sv.vbar, sv)
	sv.hbar.base().setParent(sv.hbar, sv)

	sv.wheel = NewWheelEventController()
	sv.wheel.ConnectScroll(func(ctx EventContext, e WheelInfo) {
		if (e.Phase|e.MomentumPhase)&events.ScrollCancel != 0 {
			sv.stopScrollMotion()
			return
		}
		if e.Continuity == events.WheelContinuityContinuous || e.Phase != events.ScrollNone || e.MomentumPhase != events.ScrollNone {
			sv.stopScrollMotion()
		}
		dx, dy := e.DeltaX, e.DeltaY
		if math.IsNaN(float64(dx)) || math.IsInf(float64(dx), 0) {
			dx = 0
		}
		if math.IsNaN(float64(dy)) || math.IsInf(float64(dy), 0) {
			dy = 0
		}
		modifiers := e.Modifiers
		if context, ok := ctx.(*eventContext); ok && context.wheel != nil && context.wheel.target != nil && e.MomentumPhase != events.ScrollNone {
			// Releasing Shift must not redirect the tail of native momentum.
			// The public event and WheelInfo still carry the live modifiers.
			modifiers = context.wheel.modifiers
		}
		if dy != 0 && modifiers&events.ModifierShift != 0 {
			dx, dy = dy, 0
		}
		extent := sv.scrollRange()
		if (dx == 0 || extent.Width <= 0) && (dy == 0 || extent.Height <= 0) {
			return
		}
		// Own the whole event whenever a requested axis has a scroll range,
		// even at its boundary or below the position's representable precision.
		ctx.StopPropagation()
		if sv.smoothWheel && e.Mode == events.WheelDeltaStep && e.Continuity != events.WheelContinuityContinuous && e.Phase == events.ScrollNone && e.MomentumPhase == events.ScrollNone {
			sv.smoothWheelScroll(dx, dy)
		} else {
			sv.stopScrollMotion()
			sv.cancelReveal()
			sv.applyScrollPosition(geometry.Point{X: sv.wheelOffset(sv.scrollX, dx, e.Mode, extent.Width), Y: sv.wheelOffset(sv.scrollY, dy, e.Mode, extent.Height)})
		}
	})
	sv.AddEventController(sv.wheel)
	sv.touch = &scrollTouchController{EventControllerBase: NewEventControllerBase(PhaseCapture), owner: sv}
	sv.AddEventController(sv.touch)
	sv.AddEventController(&scrollMotionController{EventControllerBase: NewEventControllerBase(PhaseCapture), owner: sv})
	sv.dragMotion = NewDragMotionEventController()
	sv.dragMotion.passive = true
	sv.AddEventController(sv.dragMotion)
	sv.ConnectMount(sv.connectReveal)
	sv.ConnectUnmount(sv.disconnectReveal)
	sv.ConnectUnmount(sv.stopScrollMotion)
	sv.ConnectUnmount(func() {
		// Surface destruction detaches its root before destroying widgets.
		if !sv.scrollBindingAvailable() {
			for _, binding := range append([]*scrollClientBinding(nil), sv.clientBindings...) {
				binding.Disconnect()
			}
		}
	})
	sv.ConnectContainsFocus(func(bool) { sv.RequestPaint() })
	return sv
}

// StyleChanged reserves a stable inner rectangle for every focus state. A
// thicker focus border must not change wrapping or the scroll range.
func (sv *ScrollView) StyleChanged() {
	sv.frameInset = 0
	for _, state := range []style.State{style.Normal, style.Focused, style.FocusVisible, style.Disabled} {
		s := sv.partStyle("frame", state)
		border, _ := s.BorderWidth()
		radius, _ := s.CornerRadius()
		border = normalizeLayoutValue(border)
		maximum := radius.Max()
		inset := border
		if maximum > 0 {
			// Keep rectangular children inside the rounded border, including an
			// antialiasing margin, without requiring a rounded clipping API.
			inset += max(0, maximum-border)*(1-1/math.Sqrt2) + 1
		}
		sv.frameInset = max(sv.frameInset, inset)
	}
}

func (sv *ScrollView) partStyle(part string, state style.State) style.Style {
	name := sv.StyleName()
	if name == "" {
		name = styleNameScrollView
	}
	return ResolveWidgetStyle(sv, name, part, state)
}

func (sv *ScrollView) contentInset() float32 {
	ensureWidgetStyle(sv)
	return sv.frameInset
}

func (sv *ScrollView) innerRect() geometry.Rectangle {
	return (geometry.Rectangle{Size: sv.Rect().Size}).Inset(sv.contentInset())
}

// Paint draws the shared frame behind the viewport, both bars and their corner.
// Select an explicit StyleName to give the scroll container an editor frame.
func (sv *ScrollView) Paint(p Painter) {
	state := sv.State()
	if !IsEnabled(sv) {
		state = style.Disabled
	} else if sv.FocusVisible() {
		state |= style.FocusVisible
	} else if sv.Focused() || sv.ContainsFocus() {
		state |= style.Focused
		if host, ok := sv.Root().(EventTarget); ok {
			if focused := host.FocusedWidget(); focused != nil && focused.FocusVisible() {
				state |= style.FocusVisible
			}
		}
	}
	s := sv.partStyle("frame", state)
	r := geometry.Rectangle{Size: sv.Rect().Size}
	if bg, ok := s.BackgroundColor(); ok && bg != nil && graphics.ColorOf(bg).A > 0 {
		PaintStyledBox(p, r, s)
	} else {
		PaintStyledBorder(p, r, s)
	}
	if corner := sv.geometry.Corner; corner.Width > 0 && corner.Height > 0 {
		PaintStyledBox(p, corner, sv.partStyle("corner", state))
	}
}

// Direction returns the scrolling axes, initially ScrollBoth.
func (sv *ScrollView) Direction() ScrollDirection { return sv.direction }

// SetDirection selects the scrolling axes and requests layout. Offsets on a
// disabled axis are reset immediately. Invalid values select ScrollBoth.
func (sv *ScrollView) SetDirection(direction ScrollDirection) {
	if direction > ScrollHorizontal {
		direction = ScrollBoth
	}
	if sv.direction == direction {
		return
	}
	sv.cancelWheelSequence()
	sv.stopScrollMotion()
	sv.direction = direction
	if !sv.canScrollX() {
		sv.scrollX = 0
	}
	if !sv.canScrollY() {
		sv.scrollY = 0
	}
	sv.RequestLayout()
	sv.syncBars()
}

func (sv *ScrollView) canScrollX() bool { return sv.direction != ScrollVertical }
func (sv *ScrollView) canScrollY() bool { return sv.direction != ScrollHorizontal }

// DragAutoScroll reports whether native drag-and-drop scrolls at viewport edges.
func (sv *ScrollView) DragAutoScroll() bool { return sv.dragAutoScroll }
func (sv *ScrollView) SetDragAutoScroll(enabled bool) {
	if sv.dragAutoScroll == enabled {
		return
	}
	sv.dragAutoScroll = enabled
	if h, ok := sv.Root().(interface{ rootState() *rootBase }); ok {
		h.rootState().syncDragScroll()
	}
}

// SetChild sets the scrollable content. It may be a Scrollable (virtualized
// layout) or an ordinary widget tree (viewport mode). Setting a new content
// replaces the previous one.
func (sv *ScrollView) SetChild(content Widget) {
	if sv.content == content {
		return
	}
	sv.cancelWheelSequence()
	sv.stopScrollMotion()
	sv.disconnectReveal()
	if sv.content != nil {
		sv.viewport.WidgetBase.RemoveChild(sv.content)
	}
	sv.content = content
	if content == nil {
		sv.contentWidth, sv.contentHeight = 0, 0
		sv.scrollX, sv.scrollY = 0, 0
	}
	if content != nil {
		sv.viewport.WidgetBase.AddChild(sv.viewport, content)
	}
	sv.connectReveal()
	sv.requestChildLayout(sv, nil)
	if content == nil {
		sv.syncBars()
	}
}

func (sv *ScrollView) connectReveal() {
	if sv.revealHandle != nil || sv.destroyed {
		return
	}
	content := sv.content
	if requester, ok := content.(ScrollIntoViewRequester); ok {
		sv.revealHandle = requester.ConnectScrollIntoView(func(rect geometry.Rectangle) {
			if !sv.destroyed && sv.content == content {
				correction := false
				if source, ok := content.(interface{ layoutScrollCorrection() bool }); ok {
					correction = source.layoutScrollCorrection()
				}
				sv.scrollIntoView(rect, correction)
			}
		})
	}
}

func (sv *ScrollView) disconnectReveal() {
	if sv.revealHandle != nil {
		sv.revealHandle.Disconnect()
		sv.revealHandle = nil
	}
	sv.cancelReveal()
}

func (sv *ScrollView) cancelImplicitReveal() {
	// A later scroll intent also supersedes a pending panel reveal, even
	// when the requested position already equals the current offset.
	root, ok := sv.Root().(interface{ rootState() *rootBase })
	if !ok || sv.content == nil {
		return
	}
	host := root.rootState()
	if sv.isDescendant(host.focusedWidget, sv.content) {
		host.panelReveal.cancel()
		if editor, ok := host.focusedWidget.(interface{ cancelDragScroll() }); ok {
			editor.cancelDragScroll()
		}
	}
}

func (sv *ScrollView) cancelReveal() {
	sv.cancelImplicitReveal()
	sv.scrollIntent++
	sv.revealPending = false
}

// ScrollIntoView minimally scrolls to show rect in unscrolled content-local
// coordinates. For a rectangle larger than the viewport its leading edge is
// preferred. Invalid rectangles are ignored. During layout only the latest
// request is retained and applied after the content extent has been refreshed.
// A later valid SetScrollX/Y cancels an older request, even at the same offset.
// Large coordinate conversions round toward keeping the target visible.
func (sv *ScrollView) ScrollIntoView(rect geometry.Rectangle) {
	if !sv.validReveal(rect) {
		return
	}
	sv.cancelImplicitReveal()
	sv.queueReveal(rect, false)
}

func (sv *ScrollView) validReveal(rect geometry.Rectangle) bool {
	if sv.destroyed || sv.content == nil || rect.Width < 0 || rect.Height < 0 {
		return false
	}
	for _, v := range []float32{rect.X, rect.Y, rect.Width, rect.Height, rect.X + rect.Width, rect.Y + rect.Height} {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return false
		}
	}
	return true
}

func (sv *ScrollView) scrollIntoView(rect geometry.Rectangle, correction bool) {
	if sv.validReveal(rect) {
		sv.queueReveal(rect, correction)
	}
}

func (sv *ScrollView) queueReveal(rect geometry.Rectangle, correction bool) {
	if correction && sv.revealPending && !sv.revealCorrection {
		return // An explicit request wins over a layout refinement.
	}
	if !correction {
		sv.cancelWheelSequence()
		sv.stopScrollMotion()
	}
	sv.scrollIntent++
	sv.revealRect, sv.revealPending, sv.revealCorrection = rect, true, correction
	sv.flushReveal()
}

func (sv *ScrollView) flushReveal() {
	if !sv.revealPending || sv.layoutDepth != 0 || sv.revealing || sv.destroyed || sv.content == nil {
		return
	}
	area := sv.contentAreaSize()
	if area.Width <= 0 || area.Height <= 0 {
		return // retain until the first allocation
	}
	sv.revealing = true
	defer sv.finishReveal()
	intent, rect, correction := sv.scrollIntent, sv.revealRect, sv.revealCorrection
	extentChanged := sv.refreshContentSize()
	if sv.destroyed || sv.content == nil || intent != sv.scrollIntent {
		return
	}
	sv.revealPending = false
	sv.applyReveal(rect, correction, extentChanged)
}

func (sv *ScrollView) finishReveal() {
	sv.revealing = false
	// A callback may replace this request. Never recurse into user layout.
	if sv.revealPending && !sv.destroyed {
		sv.RequestLayout()
	}
	sv.syncBars()
}

func (sv *ScrollView) canRevealNow() bool {
	area := sv.contentAreaSize()
	return area.Width > 0 && area.Height > 0 && sv.layoutDepth == 0 && !sv.revealing && !sv.revealPending &&
		sv.motion.kind == scrollMotionIdle && (sv.touch == nil || !sv.touch.dragging)
}

// Implicit focus reveals use the committed extent and never leave a
// rectangle queued for another editor or a later viewport allocation.
func (sv *ScrollView) revealNow(rect geometry.Rectangle) {
	if !sv.validReveal(rect) || !sv.canRevealNow() {
		return
	}
	area := sv.contentAreaSize()
	if rect.X >= sv.scrollX && rect.Y >= sv.scrollY &&
		rect.X+rect.Width <= sv.scrollX+area.Width && rect.Y+rect.Height <= sv.scrollY+area.Height {
		return
	}
	sv.revealing = true
	defer sv.finishReveal()
	sv.applyReveal(rect, false, false)
}

func (sv *ScrollView) applyReveal(rect geometry.Rectangle, correction, extentChanged bool) {
	area := sv.contentAreaSize()
	oldX, oldY := sv.scrollX, sv.scrollY
	sv.scrollX = revealOffset(oldX, area.Width, rect.X, rect.Width)
	sv.scrollY = revealOffset(oldY, area.Height, rect.Y, rect.Height)
	sv.clampScroll()
	if correction {
		sv.correctScrollMotion(geometry.Point{X: sv.scrollX - oldX, Y: sv.scrollY - oldY})
	}
	if extentChanged || oldX != sv.scrollX || oldY != sv.scrollY {
		sv.Arrange(sv.Rect())
		sv.RequestPaint()
	}
}

func revealOffset(offset, viewport, start, size float32) float32 {
	first, last := float64(start), float64(start)+float64(size)
	if first < float64(offset) {
		return floorScrollCoordinate(first)
	}
	if last > float64(offset)+float64(viewport) {
		return ceilScrollCoordinate(min(first, last-float64(viewport)))
	}
	return offset
}

// Directed conversion preserves containment when a document coordinate's
// float32 spacing exceeds one DIP. Exactly representable values stay unchanged.
func ceilScrollCoordinate(value float64) float32 {
	n := float32(value)
	if float64(n) < value {
		n = math.Nextafter32(n, float32(math.Inf(1)))
	}
	return n
}
func floorScrollCoordinate(value float64) float32 {
	n := float32(value)
	if float64(n) > value {
		n = math.Nextafter32(n, float32(math.Inf(-1)))
	}
	return n
}

func (sv *ScrollView) finishContentLayout() {
	sv.layoutDepth--
	sv.flushReveal()
	if sv.layoutDepth == 0 {
		sv.syncBars()
	}
}

// Child returns the scrollable content, or nil.
func (sv *ScrollView) Child() Widget {
	return sv.content
}

// SetStyleName pushes the style name down to both scrollbars so ScrollView and
// ScrollBar theme as a single unit.
func (sv *ScrollView) SetStyleName(name string) {
	sv.WidgetBase.SetStyleName(name)
	sv.vbar.SetStyleName(name)
	sv.hbar.SetStyleName(name)
}

// SetLineHeight sets the DIP distance per WheelDeltaStep unit.
// 0 (default) uses the default text line height. Pixel deltas are unchanged.
func (sv *ScrollView) SetLineHeight(h float32) {
	if sv.lineHeight == h {
		return
	}
	sv.lineHeight = h
}

func (sv *ScrollView) lineHeightPx() float32 {
	if sv.lineHeight > 0 {
		return sv.lineHeight
	}
	return textLineHeight(defaultFontSize)
}

// Use float64 until clamping so a large finite step cannot overflow to Inf.
func (sv *ScrollView) wheelOffset(offset, delta float32, mode events.WheelDeltaMode, extent float32) float32 {
	if math.IsNaN(float64(delta)) || math.IsInf(float64(delta), 0) {
		return offset
	}
	distance := float64(delta)
	if mode == events.WheelDeltaStep {
		distance *= float64(sv.lineHeightPx())
	}
	return float32(min(float64(extent), max(0, float64(offset)+distance)))
}

// SetScrollY sets the vertical scroll offset in DIP, preserving fractions.
// A valid request cancels current motion and any older pending ScrollIntoView,
// even at the same offset.
func (sv *ScrollView) SetScrollY(y float32) {
	if sv.destroyed || !sv.canScrollY() || math.IsNaN(float64(y)) || math.IsInf(float64(y), 0) {
		return
	}
	sv.cancelWheelSequence()
	sv.stopScrollMotion()
	sv.cancelReveal()
	sv.applyScrollPosition(geometry.Point{X: sv.scrollX, Y: y})
}

func (sv *ScrollView) ScrollY() float32 {
	return sv.scrollY
}

// SetScrollX sets the horizontal scroll offset in DIP, preserving fractions.
// A valid request cancels current motion and any older pending ScrollIntoView,
// even at the same offset.
func (sv *ScrollView) SetScrollX(x float32) {
	if sv.destroyed || !sv.canScrollX() || math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) {
		return
	}
	sv.cancelWheelSequence()
	sv.stopScrollMotion()
	sv.cancelReveal()
	sv.applyScrollPosition(geometry.Point{X: x, Y: sv.scrollY})
}

func (sv *ScrollView) cancelWheelSequence() {
	if host, ok := sv.Root().(interface{ rootState() *rootBase }); ok {
		if s := host.rootState().dispatcher.wheel; s != nil && s.target == sv {
			s.cancel()
		}
	}
}

// applyScrollPosition is shared by direct input and frame-driven movement.
// Callers decide whether this is a new intent or a sample of an existing one.
func (sv *ScrollView) applyScrollPosition(position geometry.Point) {
	if sv.destroyed || position == (geometry.Point{X: sv.scrollX, Y: sv.scrollY}) {
		return
	}
	sv.scrollX, sv.scrollY = position.X, position.Y
	sv.clampScroll()
	sv.arrangeContent(true)
	sv.syncBars()
	sv.RequestPaint()
}

func (sv *ScrollView) ScrollX() float32 {
	return sv.scrollX
}

// BindScroll associates an independently owned client with one scroll axis.
// It immediately supplies the current metrics without forcing layout. Requests
// use normal scrolling and always receive the actual, clamped value.
// Binding does not change built-in bar options, client layout, style or ownership.
// Disconnect is idempotent. Block suspends both directions; the final Unblock
// supplies current metrics. Host destruction disconnects all clients; callers
// release bindings when clients leave their own lifetime. A nil client or dead
// host returns nil. An invalid axis panics.
func (sv *ScrollView) BindScroll(axis layout.Direction, client ScrollClient) signal.Handle {
	if axis != layout.DirectionHorizontal && axis != layout.DirectionVertical {
		panic("gui: invalid scroll axis")
	}
	if client == nil || !sv.scrollBindingAvailable() {
		return nil
	}
	b := &scrollClientBinding{owner: sv, axis: axis, client: client, dirty: true}
	sv.clientBindings = append(sv.clientBindings, b)
	request := client.ConnectChange(func(value float32) {
		if b.owner == nil || b.blocks != 0 || b.pushing || !sv.scrollBindingAvailable() {
			return
		}
		b.dirty = true
		if axis == layout.DirectionHorizontal {
			sv.SetScrollX(value)
		} else {
			sv.SetScrollY(value)
		}
		sv.syncBars()
	})
	// Connecting is external code and may destroy the host before returning.
	if b.owner == nil || !sv.scrollBindingAvailable() {
		if request != nil {
			request.Disconnect()
		}
		b.Disconnect()
		return nil
	}
	b.request = request
	sv.syncBars()
	if b.owner == nil || !sv.scrollBindingAvailable() {
		b.Disconnect()
		return nil
	}
	return b
}

// Scrollable reports whether the content can scroll vertically (content taller
// than the content area).
func (sv *ScrollView) Scrollable() bool {
	return sv.canScrollY() && sv.contentHeight > sv.contentAreaSize().Height
}

// vScrollable reports whether the vertical scrollbar should be shown.
func (sv *ScrollView) vScrollable() bool {
	_, _, vertical := sv.scrollGeometry()
	return vertical
}

// hScrollable reports whether the horizontal scrollbar should be shown.
func (sv *ScrollView) hScrollable() bool {
	_, horizontal, _ := sv.scrollGeometry()
	return horizontal
}

func (sv *ScrollView) scrollGeometry() (area geometry.Size, horizontal, vertical bool) {
	return sv.scrollGeometryFor(sv.innerRect().Size, geometry.Size{Width: sv.contentWidth, Height: sv.contentHeight})
}

// Resolve both bars from their policies, independently of their old visibility.
// Each pass can only add an Auto bar, so three evaluations settle both axes.
// Measure uses local content metrics; it must not publish a new scroll range.
func (sv *ScrollView) scrollGeometryFor(size, content geometry.Size) (area geometry.Size, horizontal, vertical bool) {
	horizontal = sv.canScrollX() && sv.hOptions.Policy == ScrollBarAlways
	vertical = sv.canScrollY() && sv.vOptions.Policy == ScrollBarAlways
	for range 3 {
		area = sv.scrollArea(size, horizontal, vertical)
		h := horizontal || sv.canScrollX() && sv.hOptions.Policy == ScrollBarAuto && content.Width > area.Width
		v := vertical || sv.canScrollY() && sv.vOptions.Policy == ScrollBarAuto && content.Height > area.Height
		if h == horizontal && v == vertical {
			return
		}
		horizontal, vertical = h, v
	}
	area = sv.scrollArea(size, horizontal, vertical)
	return
}

func (sv *ScrollView) scrollArea(size geometry.Size, horizontal, vertical bool) geometry.Size {
	if horizontal {
		space, _ := sv.hOptions.space(size.Height)
		if size.Height < layout.Inf {
			size.Height -= space
		}
	}
	if vertical {
		space, _ := sv.vOptions.space(size.Width)
		if size.Width < layout.Inf {
			size.Width -= space
		}
	}
	size.Width = max(0, size.Width)
	size.Height = max(0, size.Height)
	return size
}

// contentAreaSize returns the content area dimensions: the full viewport minus
// the space occupied by visible scrollbars.
func (sv *ScrollView) contentAreaSize() geometry.Size {
	area, _, _ := sv.scrollGeometry()
	return area
}

func (sv *ScrollView) scrollRange() geometry.Size {
	area := sv.contentAreaSize()
	var extent geometry.Size
	if sv.canScrollX() {
		extent.Width = scrollExtent(sv.contentWidth, area.Width)
	}
	if sv.canScrollY() {
		extent.Height = scrollExtent(sv.contentHeight, area.Height)
	}
	return extent
}

// scrollExtent contains the far edge with directed float32 conversion, without
// quantizing logical offsets to a DIP or physical-pixel lattice.
// Editors which own or constrain an offset use the same range as ScrollView.
func scrollExtent(content, viewport float32) float32 {
	return ceilScrollCoordinate(max(0, float64(content)-float64(viewport)))
}

// contentAreaRect returns the content area in ScrollView-local coordinates.
func (sv *ScrollView) contentAreaRect() geometry.Rectangle {
	return geometry.Rectangle{Pos: sv.innerRect().Pos, Size: sv.contentAreaSize()}
}

func (sv *ScrollView) Snapshot() WidgetInfo {
	info := sv.WidgetBase.Snapshot()
	info.Role = RoleScrollView
	info.ScrollY = sv.scrollY
	info.ScrollX = sv.scrollX
	extent := sv.scrollRange()
	info.MaxScrollY, info.MaxScrollX = extent.Height, extent.Width
	// Filter out the scrollbars: the snapshot exposes only the content child
	// so automation sees the real content tree, not structural bars.
	info.Children = nil
	if sv.content != nil {
		info.Children = append(info.Children, sv.content.Snapshot())
	}
	return info
}

func (sv *ScrollView) Measure(c layout.Constraint) layout.Measurement {
	if !sv.Visible() || sv.content == nil {
		return layout.Measurement{}
	}
	inset := sv.contentInset()
	inner := sv.layoutConstraint(c).Inset(inset)
	// Insetting the measured frame must leave room for the requested content.
	// Rounding down by even one float32 step can trigger an Auto scrollbar.
	framed := func(size geometry.Size) geometry.Size {
		frame := 2 * float64(inset)
		return sv.constrain(c, geometry.Size{
			Width:  ceilScrollCoordinate(float64(size.Width) + frame),
			Height: ceilScrollCoordinate(float64(size.Height) + frame),
		})
	}
	if sc := scrollingWidget(sv.content); sc != nil {
		content := sv.content
		if !ensureWidgetStyle(content) {
			return layout.Measurement{}
		}
		// Measure determines the requested viewport; ContentSize remains the
		// independent (possibly virtualized) scrolling extent. Give the content
		// the actual cross width and a loose height so short content can hug.
		childConstraint := inner
		childConstraint.Min.Height = 0
		if childConstraint.Max.Width < layout.Inf {
			childConstraint.Min.Width = childConstraint.Max.Width
		}
		measured := measureWidget(content, childConstraint)
		if sv.Destroyed() || sv.content != content || content.base().destroyed {
			return layout.Measurement{}
		}
		size := sc.ContentSize()
		// A Scrollable fills its viewport's cross axis: the viewport is always
		// sized from the parent constraint, not from ContentSize().Width. The
		// reported content width drives the horizontal scrollbar (hScrollable),
		// never the size of the viewport itself — feeding a content or
		// bar-influenced width back here would shrink the viewport each layout.
		width := sv.viewportWidth(inner)
		if childConstraint.Max.Width >= layout.Inf {
			width = measured.Width
		}
		height := measured.Height
		_, horizontal, vertical := sv.scrollGeometryFor(inner.Max, size)
		if horizontal {
			space, _ := sv.hOptions.space(inner.Max.Height)
			height += space
		}
		if vertical && inner.Max.Width >= layout.Inf {
			space, _ := sv.vOptions.space(inner.Max.Width)
			width += space
		}
		measured.Size = framed(geometry.Size{Width: width, Height: height})
		if measured.HasBaseline {
			measured.Baseline += min(inset, measured.Height/2)
		}
		return measured
	}
	contentSize := sv.measureContent(inner.Max)
	if sv.direction != ScrollBoth {
		// A reserved bar changes wrapping on the non-scrolling axis. Measure
		// that axis at the same width/height Arrange will give the content.
		area, _, _ := sv.scrollGeometryFor(inner.Max, contentSize)
		if area != inner.Max {
			contentSize = sv.measureContent(area)
		}
	}
	size := contentSize
	if sv.direction == ScrollVertical {
		if inner.Max.Width < layout.Inf {
			size.Width = sv.viewportWidth(inner)
		}
	}
	if sv.direction == ScrollHorizontal {
		size.Width, size.Height = sv.viewportWidth(inner), contentSize.Height
	}
	_, horizontal, vertical := sv.scrollGeometryFor(inner.Max, contentSize)
	if horizontal {
		space, _ := sv.hOptions.space(inner.Max.Height)
		size.Height += space
	}
	if vertical && sv.vOptions.Policy == ScrollBarAlways {
		space, _ := sv.vOptions.space(inner.Max.Width)
		size.Width += space
	}
	return layout.Measured(framed(size))
}

// measureContent releases scrolling axes, keeping a finite non-scrolling
// axis tight. With an unbounded cross axis there is no invented viewport size.
// Measurement queries do not publish new geometry for an existing allocation.
func (sv *ScrollView) measureContent(viewport geometry.Size) geometry.Size {
	c := layout.Unbounded()
	if sv.direction == ScrollVertical && viewport.Width < layout.Inf {
		c.Min.Width, c.Max.Width = max(0, viewport.Width), max(0, viewport.Width)
	}
	if sv.direction == ScrollHorizontal && viewport.Height < layout.Inf {
		c.Min.Height, c.Max.Height = max(0, viewport.Height), max(0, viewport.Height)
	}
	return measureWidget(sv.content, c).Constrain(c).Size
}

func (sv *ScrollView) viewportWidth(c layout.Constraint) float32 {
	if c.Max.Width >= layout.Inf {
		return 0
	}
	return c.Max.Width
}

func (sv *ScrollView) Arrange(rect geometry.Rectangle) {
	sv.layoutDepth++
	defer sv.finishContentLayout()
	sv.WidgetBase.Arrange(rect)
	inner := sv.innerRect()
	if sc := scrollingWidget(sv.content); sc != nil {
		if ensureWidgetStyle(sv.content) {
			// Seed first-pass growth, but retain the allocated extent until
			// LayoutVisible refreshes it. Editors can temporarily report a small
			// estimate while replacing text or deferring width-sensitive work.
			// Dropping the old extent here would remove a bar for one pass and
			// lay out the retained text at the wrong width.
			size := sc.ContentSize()
			sv.contentWidth = max(sv.contentWidth, size.Width)
			sv.contentHeight = max(sv.contentHeight, size.Height)
		}
	} else if sv.content != nil {
		// Begin at the full cross extent on each allocation, then remeasure at
		// the bar-reduced extent. Width-sensitive forms wrap at their actual
		// viewport width, including after a resize or content shrink.
		size := sv.measureContent(inner.Size)
		sv.contentWidth, sv.contentHeight = size.Width, size.Height
		if sv.direction != ScrollBoth {
			area := sv.contentAreaSize()
			if area != inner.Size {
				size = sv.measureContent(area)
				sv.contentWidth, sv.contentHeight = size.Width, size.Height
			}
		}
	}
	sv.clampScroll()
	for range 3 {
		area, x, y := sv.contentAreaSize(), sv.scrollX, sv.scrollY
		sv.arrangeContent(false)
		if !sv.refreshContentSize() {
			break
		}
		sv.clampScroll()
		if area == sv.contentAreaSize() && x == sv.scrollX && y == sv.scrollY {
			break
		}
		if sv.destroyed {
			return
		}
	}
	sv.viewport.Arrange(sv.contentAreaRect())
	sv.layoutScrollBars(inner)
	sv.syncBars()
}

// refreshContentSize publishes a Scrollable content's extent for layout or a
// reveal request. LayoutVisible may measure items lazily, so layout also calls
// this after arranging to catch first-pass growth.
func (sv *ScrollView) refreshContentSize() bool {
	sc := scrollingWidget(sv.content)
	if sc == nil {
		return false
	}
	content := sv.content
	if !ensureWidgetStyle(content) {
		return false
	}
	size := sc.ContentSize()
	if sv.destroyed || sv.content != content || content.base().destroyed {
		return false
	}
	if size.Width == sv.contentWidth && size.Height == sv.contentHeight {
		return false
	}
	sv.contentWidth, sv.contentHeight = size.Width, size.Height
	return true
}

func (sv *ScrollView) arrangeContent(moving bool) {
	sv.layoutDepth++
	defer sv.finishContentLayout()
	if !ensureWidgetStyle(sv.content) {
		return
	}
	area := sv.contentAreaSize()
	if sc := scrollingWidget(sv.content); sc != nil {
		sv.content.Arrange(geometry.Rect(0, 0, area.Width, area.Height))
		sc.LayoutVisible(area, geometry.Point{X: sv.scrollX, Y: sv.scrollY})
	} else {
		// Always dispatch Arrange to the content, including custom widgets.
		// Only WidgetBase can reuse its manager's existing local allocations.
		base := sv.content.base()
		old := base.scrollMove
		base.scrollMove = moving
		defer func() { base.scrollMove = old }()
		sv.content.Arrange(geometry.Rect(-sv.scrollX, -sv.scrollY, sv.contentWidth, sv.contentHeight))
	}
}

// layoutScrollBars positions the scrollbars and toggles their visibility
// based on scrollability. A hidden bar is arranged to a zero-size rect.
func (sv *ScrollView) layoutScrollBars(rect geometry.Rectangle) {
	area, hScroll, vScroll := sv.scrollGeometry()
	g := ScrollGeometry{Viewport: geometry.Rectangle{Pos: rect.Pos, Size: area}}

	if vScroll {
		_, thickness := sv.vOptions.space(rect.Width)
		g.VScrollBar = geometry.Rect(rect.X+rect.Width-thickness, rect.Y, thickness, area.Height)
		sv.vbar.SetVisible(true)
		sv.vbar.Arrange(g.VScrollBar)
	} else {
		sv.vbar.SetVisible(false)
		sv.vbar.Arrange(geometry.Rect(0, 0, 0, 0))
	}

	if hScroll {
		_, thickness := sv.hOptions.space(rect.Height)
		g.HScrollBar = geometry.Rect(rect.X, rect.Y+rect.Height-thickness, area.Width, thickness)
		sv.hbar.SetVisible(true)
		sv.hbar.Arrange(g.HScrollBar)
	} else {
		sv.hbar.SetVisible(false)
		sv.hbar.Arrange(geometry.Rect(0, 0, 0, 0))
	}
	if hScroll && vScroll {
		g.Corner = geometry.Rect(g.VScrollBar.X, g.HScrollBar.Y, g.VScrollBar.Width, g.HScrollBar.Height)
	}
	if !sv.Destroyed() {
		sv.geometry = g
	}
}

// syncBars supplies the current scroll state to built-in bars and external
// clients so each reflects the actual offset and range.
func (sv *ScrollView) syncBars() {
	sv.barPending = true
	if sv.layoutDepth != 0 || sv.revealing || !sv.scrollBindingAvailable() {
		return
	}
	extent, area := sv.scrollRange(), sv.contentAreaSize()
	states := [2]scrollAxisState{{extent.Width, area.Width, sv.scrollX}, {extent.Height, area.Height, sv.scrollY}}
	if sv.barStates != states {
		sv.barStates = states
		sv.barRevision++
	}
	if sv.barSyncing {
		return
	}
	sv.barSyncing = true
	defer func() { sv.barSyncing = false }()
	for sv.barPending && sv.scrollBindingAvailable() {
		sv.barPending = false
		revision := sv.barRevision
		h, v := sv.barStates[0], sv.barStates[1]
		sv.hbar.SetMax(h.max)
		sv.hbar.SetPageSize(h.page)
		sv.hbar.SetValue(h.value)
		sv.vbar.SetMax(v.max)
		sv.vbar.SetPageSize(v.page)
		sv.vbar.SetValue(v.value)
		for _, binding := range append([]*scrollClientBinding(nil), sv.clientBindings...) {
			state := v
			if binding.axis == layout.DirectionHorizontal {
				state = h
			}
			binding.sync(state, revision)
			if !sv.scrollBindingAvailable() || sv.barRevision != revision {
				break
			}
		}
	}
}

type scrollAxisState struct{ max, page, value float32 }

type scrollClientBinding struct {
	owner   *ScrollView
	axis    layout.Direction
	client  ScrollClient
	request signal.Handle
	blocks  int
	pushing bool
	dirty   bool
	last    scrollAxisState
}

func (b *scrollClientBinding) Block() { b.blocks++ }

func (b *scrollClientBinding) Unblock() {
	if b.blocks > 0 {
		b.blocks--
		if b.blocks == 0 && b.owner != nil {
			b.dirty = true
			b.owner.syncBars()
		}
	}
}

func (b *scrollClientBinding) Disconnect() {
	if sv := b.owner; sv != nil {
		b.owner = nil
		i := slices.Index(sv.clientBindings, b)
		if i >= 0 {
			sv.clientBindings = slices.Delete(sv.clientBindings, i, i+1)
		}
		b.client = nil
		if b.request != nil {
			b.request.Disconnect()
			b.request = nil
		}
	}
}

func (b *scrollClientBinding) sync(state scrollAxisState, revision uint64) {
	sv := b.owner
	if sv == nil || b.blocks != 0 || !b.dirty && b.last == state {
		return
	}
	b.pushing = true
	defer func() { b.pushing = false }()
	valid := func() bool {
		return b.owner == sv && sv.scrollBindingAvailable() && b.blocks == 0 && sv.barRevision == revision
	}
	b.client.SetMax(state.max)
	if !valid() {
		return
	}
	b.client.SetPageSize(state.page)
	if !valid() {
		return
	}
	b.client.SetValue(state.value)
	if valid() {
		b.last, b.dirty = state, false
	}
}

// A host can defer widget destruction until its current frame ends. Stop
// external calls as soon as final host destruction starts, while keeping
// explicitly bound, temporarily detached widgets usable.
func (sv *ScrollView) scrollBindingAvailable() bool {
	if sv.Destroyed() {
		return false
	}
	if host, ok := sv.Root().(interface{ rootState() *rootBase }); ok {
		return !host.rootState().frameDestroyed
	}
	return true
}

// clampScroll keeps offsets within the outward, representable scroll range.
func (sv *ScrollView) clampScroll() {
	extent := sv.scrollRange()
	oldX, oldY := sv.scrollX, sv.scrollY
	maxY := extent.Height
	if sv.scrollY > maxY {
		sv.scrollY = maxY
	}
	if sv.scrollY < 0 {
		sv.scrollY = 0
	}
	maxX := extent.Width
	if sv.scrollX > maxX {
		sv.scrollX = maxX
	}
	if sv.scrollX < 0 {
		sv.scrollX = 0
	}
	if sv.motion.kind != scrollMotionIdle {
		sv.motion.target.X = min(maxX, max(0, sv.motion.target.X))
		sv.motion.target.Y = min(maxY, max(0, sv.motion.target.Y))
		if sv.motion.kind == scrollMotionInertia {
			// A shrinking range that forces an axis to its boundary ends that axis;
			// growing it again must not replay the discarded outward movement.
			if sv.scrollX != oldX {
				sv.motion.from.X, sv.motion.target.X, sv.motion.velocity.X = sv.scrollX, sv.scrollX, 0
			}
			if sv.scrollY != oldY {
				sv.motion.from.Y, sv.motion.target.Y, sv.motion.velocity.Y = sv.scrollY, sv.scrollY, 0
			}
		} else {
			sv.motion.from.X = min(maxX, max(0, sv.motion.from.X))
			sv.motion.from.Y = min(maxY, max(0, sv.motion.from.Y))
		}
	}
}

const smoothWheelDuration = 120 * time.Millisecond

type scrollMotionKind uint8

const (
	scrollMotionIdle scrollMotionKind = iota
	scrollMotionWheel
	scrollMotionInertia
)

// scrollMotion owns only a pending movement. ScrollView's offsets remain the
// single source of actual geometry for content, hit testing and scroll clients.
type scrollMotion struct {
	kind           scrollMotionKind
	from, target   geometry.Point
	velocity       geometry.Point
	curve          touchInertiaCurve
	started        time.Time
	revision       uint64
	root           Root
	frame, context signal.Handle
}

// TouchInertia reports whether a completed direct-touch scroll decelerates.
// It is initially true and does not control momentum delivered by the OS.
func (sv *ScrollView) TouchInertia() bool { return sv.touchInertia }

// InertiaParams returns the normalized local inertia configuration.
func (sv *ScrollView) InertiaParams() ScrollInertiaParams { return sv.inertiaParams }

// SetInertiaParams configures subsequent releases. An active movement
// retains its captured velocity and curve; the current position is unchanged.
func (sv *ScrollView) SetInertiaParams(params ScrollInertiaParams) {
	if !sv.destroyed {
		sv.inertiaParams = params.normalized()
	}
}

// SetTouchInertia changes direct-touch release behavior. Disabling it stops
// local inertia immediately without moving the current scroll position.
func (sv *ScrollView) SetTouchInertia(enabled bool) {
	if sv.destroyed || sv.touchInertia == enabled {
		return
	}
	sv.touchInertia = enabled
	if !enabled && sv.motion.kind == scrollMotionInertia {
		sv.stopScrollMotion()
	}
}

// SmoothWheel reports whether unphased, non-continuous Step input animates.
// It is initially false. Pixel, continuous and native phase input stays direct.
func (sv *ScrollView) SmoothWheel() bool { return sv.smoothWheel }

// SetSmoothWheel changes the wheel presentation policy. Turning it off finishes
// an outstanding wheel target immediately; it does not change native deltas.
func (sv *ScrollView) SetSmoothWheel(enabled bool) {
	if sv.destroyed || sv.smoothWheel == enabled {
		return
	}
	sv.smoothWheel = enabled
	if !enabled && sv.motion.kind == scrollMotionWheel {
		target := sv.motion.target
		sv.stopScrollMotion()
		sv.applyScrollPosition(target)
	}
}

func (sv *ScrollView) scrollMotionAllowed(root Root) bool {
	if root == nil || sv.destroyed || sv.Root() != root || !visibleInTree(sv) || !IsEnabled(sv) {
		return false
	}
	if host, ok := root.(interface{ rootState() *rootBase }); ok {
		state := host.rootState()
		if state.frameDestroyed || state.frameSuspended {
			return false
		}
	}
	if host, ok := root.(EventTarget); ok && !modalInputAllowed(host, sv) {
		return false
	}
	return true
}

func (sv *ScrollView) scrollMotionNow() time.Time {
	if host, ok := sv.Root().(interface{ rootState() *rootBase }); ok {
		return host.rootState().frameNow()
	}
	return time.Now()
}

func (sv *ScrollView) stopScrollMotion() {
	m := &sv.motion
	m.revision++
	m.kind, m.root = scrollMotionIdle, nil
	if m.frame != nil {
		m.frame.Disconnect()
		m.frame = nil
	}
	if m.context != nil {
		m.context.Disconnect()
		m.context = nil
	}
}

func (sv *ScrollView) smoothWheelScroll(dx, dy float32) {
	actual := geometry.Point{X: sv.scrollX, Y: sv.scrollY}
	base := actual
	if sv.motion.kind == scrollMotionWheel {
		base = sv.motion.target
		if float64(dx)*float64(base.X-actual.X) < 0 {
			base.X = actual.X
		}
		if float64(dy)*float64(base.Y-actual.Y) < 0 {
			base.Y = actual.Y
		}
	}
	extent := sv.scrollRange()
	target := geometry.Point{X: sv.wheelOffset(base.X, dx, events.WheelDeltaStep, extent.Width), Y: sv.wheelOffset(base.Y, dy, events.WheelDeltaStep, extent.Height)}
	sv.stopScrollMotion()
	sv.cancelReveal()
	root := sv.Root()
	if !sv.scrollMotionAllowed(root) {
		sv.applyScrollPosition(target)
		return
	}
	if target == actual {
		return
	}
	m := &sv.motion
	m.kind, m.from, m.target, m.started, m.root = scrollMotionWheel, actual, target, sv.scrollMotionNow(), root
	sv.connectScrollMotion()
}

func (sv *ScrollView) connectScrollMotion() {
	m := &sv.motion
	root := m.root
	target := m.target
	revision := m.revision
	m.frame = root.ConnectFrame(func(now time.Time) {
		if m.revision == revision {
			sv.advanceScrollMotion(now)
		}
	})
	if host, ok := root.(interface{ rootState() *rootBase }); ok {
		m.context = host.rootState().contextChanged.Connect(func() {
			if m.revision == revision && !sv.scrollMotionAllowed(root) {
				sv.stopScrollMotion()
			}
		})
	}
	if err := root.RequestPaint(); err != nil && m.revision == revision {
		kind := m.kind
		sv.stopScrollMotion()
		if kind == scrollMotionWheel {
			sv.applyScrollPosition(target)
		}
	}
}

func (sv *ScrollView) advanceScrollMotion(now time.Time) {
	m := &sv.motion
	if m.kind == scrollMotionIdle {
		return
	}
	if !sv.scrollMotionAllowed(m.root) {
		sv.stopScrollMotion()
		return
	}
	revision := m.revision
	duration := smoothWheelDuration
	if m.kind == scrollMotionInertia {
		duration = m.curve.duration
	}
	elapsed := max(time.Duration(0), now.Sub(m.started))
	progress := min(1, float64(elapsed)/float64(duration))
	t := animation.EaseOutCubic(progress)
	next := geometry.Point{X: float32(float64(m.from.X) + (float64(m.target.X)-float64(m.from.X))*t), Y: float32(float64(m.from.Y) + (float64(m.target.Y)-float64(m.from.Y))*t)}
	if m.kind == scrollMotionInertia {
		distance := m.curve.distance(elapsed)
		clampAxis := func(from, target, speed float32) float32 {
			value := from + float32(float64(speed)*distance)
			return min(max(from, target), max(min(from, target), value))
		}
		next = geometry.Point{X: clampAxis(m.from.X, m.target.X, m.velocity.X), Y: clampAxis(m.from.Y, m.target.Y, m.velocity.Y)}
	}
	if progress == 1 {
		next = m.target
	}
	sv.applyScrollPosition(next)
	if m.revision != revision {
		return // Content/client callbacks may replace or cancel this movement.
	}
	if progress == 1 || (geometry.Point{X: sv.scrollX, Y: sv.scrollY}) == m.target {
		sv.stopScrollMotion()
	} else if err := m.root.RequestPaint(); err != nil && m.revision == revision {
		target, kind := m.target, m.kind
		sv.stopScrollMotion()
		if kind == scrollMotionWheel {
			sv.applyScrollPosition(target)
		}
	}
}

func (sv *ScrollView) correctScrollMotion(delta geometry.Point) {
	if sv.motion.kind != scrollMotionIdle {
		sv.motion.from = sv.motion.from.Add(delta)
		sv.motion.target = sv.motion.target.Add(delta)
		if sv.motion.kind == scrollMotionInertia {
			if sv.motion.velocity.X == 0 {
				sv.motion.from.X, sv.motion.target.X = sv.scrollX, sv.scrollX
			}
			if sv.motion.velocity.Y == 0 {
				sv.motion.from.Y, sv.motion.target.Y = sv.scrollY, sv.scrollY
			}
		}
		sv.clampScroll()
	}
	if sv.touch != nil && sv.touch.dragging {
		sv.touch.offset = sv.touch.offset.Add(delta)
	}
}

type scrollMotionController struct {
	EventControllerBase
	owner *ScrollView
}

func (c *scrollMotionController) HandleEvent(ctx EventContext) {
	switch event := ctx.Event().(type) {
	case events.PointerEvent:
		if event.EventType == events.PointerDown && event.PointerType != events.PointerTypeTouch {
			c.owner.stopScrollMotion()
		}
	case events.KeyEvent:
		if event.EventType == events.KeyDown {
			c.owner.stopScrollMotion()
		}
	case events.NativeGestureEvent:
		if event.Phase == events.GestureBegin {
			c.owner.stopScrollMotion()
		}
	}
}

// scrollTouchController interprets direct touch; wheel and external scrolling
// retain their existing paths. Ownership never transfers after acceptance.
type scrollTouchController struct {
	EventControllerBase
	owner                *ScrollView
	gesture              *GestureParticipation
	start, offset        geometry.Point
	dragging             bool
	horizontal, vertical bool
	velocity             touchScrollVelocity
}

func (c *scrollTouchController) Reset() {
	g := c.gesture
	c.gesture = nil
	c.dragging = false
	c.velocity = touchScrollVelocity{}
	g.Reject()
}
func (c *scrollTouchController) GestureCanceled(GestureCancelReason) {
	c.gesture = nil
	c.dragging = false
	c.velocity = touchScrollVelocity{}
}
func (c *scrollTouchController) GestureAccepted(ctx EventContext) { c.dragging = true; c.apply(ctx) }
func (c *scrollTouchController) apply(ctx EventContext) {
	e := ctx.Event().(events.PointerEvent)
	g := c.gesture
	valid := func() bool { return g != nil && c.gesture == g && g.sequence.valid(g) }
	if !valid() {
		return
	}
	next := geometry.Point{X: c.owner.ScrollX(), Y: c.owner.ScrollY()}
	scale := float32(widgetCoordinates(c.owner).factor())
	if c.horizontal {
		next.X = c.offset.X + (c.start.X-e.Position.X)/scale
	}
	if c.vertical {
		next.Y = c.offset.Y + (c.start.Y-e.Position.Y)/scale
	}
	c.owner.cancelReveal()
	c.owner.applyScrollPosition(next)
}
func (c *scrollTouchController) HandleEvent(ctx EventContext) {
	e, ok := ctx.Event().(events.PointerEvent)
	if !ok || e.PointerType != events.PointerTypeTouch {
		return
	}
	if math.IsNaN(float64(e.Position.X)) || math.IsNaN(float64(e.Position.Y)) || math.IsInf(float64(e.Position.X), 0) || math.IsInf(float64(e.Position.Y), 0) {
		c.Reset()
		return
	}
	switch e.EventType {
	case events.PointerDown:
		interrupted := c.owner.motion.kind == scrollMotionInertia
		c.owner.stopScrollMotion()
		if c.gesture != nil {
			return
		}
		extent := c.owner.scrollRange()
		if extent.Width <= 0 && extent.Height <= 0 {
			return
		}
		g := JoinGesture(ctx)
		if g == nil {
			return
		}
		c.gesture = g
		c.start = e.Position
		c.offset = geometry.Point{X: c.owner.ScrollX(), Y: c.owner.ScrollY()}
		c.velocity = touchScrollVelocity{}
		c.velocity.add(e)
		if interrupted {
			c.horizontal, c.vertical = extent.Width > 0, extent.Height > 0
			g.Claim() // This contact stops inertia; a tap must not activate its child.
		}
	case events.PointerMove:
		if c.gesture == nil {
			return
		}
		c.velocity.add(e)
		if c.dragging {
			c.apply(ctx)
			return
		}
		if !gestureMoved(e.Position, c.start, gestureTouchDistance) {
			return
		}
		dx, dy := e.Position.X-c.start.X, e.Position.Y-c.start.Y
		if dx < 0 {
			dx = -dx
		}
		if dy < 0 {
			dy = -dy
		}
		extent := c.owner.scrollRange()
		c.horizontal = extent.Width > 0
		c.vertical = extent.Height > 0
		if dx > dy && !c.horizontal || dy >= dx && !c.vertical {
			c.gesture.Reject()
			return
		}
		c.gesture.Claim()
	case events.PointerUp:
		if c.gesture == nil {
			return
		}
		dragging, gesture, revision := c.dragging, c.gesture, c.owner.motion.revision
		if dragging {
			c.apply(ctx)
		}
		// Applying the final position can synchronously detach or destroy the host.
		if c.gesture != gesture {
			return
		}
		c.velocity.add(e)
		velocity := c.velocity.estimate()
		scale := float32(widgetCoordinates(c.owner).factor())
		velocity.X, velocity.Y = velocity.X/scale, velocity.Y/scale
		if !c.horizontal {
			velocity.X = 0
		}
		if !c.vertical {
			velocity.Y = 0
		}
		if !dragging {
			c.gesture.Reject()
		}
		c.gesture, c.dragging = nil, false
		c.velocity = touchScrollVelocity{}
		if dragging && c.owner.motion.revision == revision {
			c.owner.startTouchInertia(velocity)
		}
	case events.PointerCancel:
		c.Reset()
	}
}

// Direct-touch motion is analytical in frame time. Sampling uses only native
// pointer time; the two clock domains never need a shared epoch.
const (
	scrollInertiaMinSpeed  = 40.0
	scrollInertiaStopSpeed = 10.0
	scrollInertiaMaxSpeed  = 8000.0
	touchScrollStoppedTime = 50 * time.Millisecond
)

func (sv *ScrollView) startTouchInertia(velocity geometry.Point) {
	root := sv.Root()
	if !sv.TouchInertia() || !sv.scrollMotionAllowed(root) {
		return
	}
	x := float64(velocity.X) * float64(sv.inertiaParams.VelocityScale)
	y := float64(velocity.Y) * float64(sv.inertiaParams.VelocityScale)
	if speed := math.Hypot(x, y); speed > scrollInertiaMaxSpeed {
		x, y = x/speed*scrollInertiaMaxSpeed, y/speed*scrollInertiaMaxSpeed
	}
	velocity = geometry.Point{X: float32(x), Y: float32(y)}
	actual := geometry.Point{X: sv.scrollX, Y: sv.scrollY}
	extent := sv.scrollRange()
	if actual.X <= 0 && velocity.X < 0 || actual.X >= extent.Width && velocity.X > 0 {
		velocity.X = 0
	}
	if actual.Y <= 0 && velocity.Y < 0 || actual.Y >= extent.Height && velocity.Y > 0 {
		velocity.Y = 0
	}
	speed := math.Max(math.Abs(float64(velocity.X)), math.Abs(float64(velocity.Y)))
	curve := newTouchInertiaCurve(runtime.GOOS, speed, float64(sv.inertiaParams.DecelerationScale))
	if curve.duration <= 0 {
		return
	}
	distance := curve.distance(curve.duration)
	target := geometry.Point{X: min(extent.Width, max(0, actual.X+float32(float64(velocity.X)*distance))), Y: min(extent.Height, max(0, actual.Y+float32(float64(velocity.Y)*distance)))}
	if target == actual {
		return
	}
	sv.stopScrollMotion()
	sv.cancelReveal()
	m := &sv.motion
	m.kind, m.root, m.from, m.target, m.velocity, m.curve, m.started = scrollMotionInertia, root, actual, target, velocity, curve, sv.scrollMotionNow()
	sv.connectScrollMotion()
}

type touchScrollSample struct {
	at    time.Duration
	point geometry.Point
}

type touchScrollVelocity struct {
	samples [16]touchScrollSample
	count   int
	latest  time.Duration
}

func (v *touchScrollVelocity) add(e events.PointerEvent) {
	if e.Timestamp <= 0 || math.IsNaN(float64(e.Position.X)) || math.IsNaN(float64(e.Position.Y)) || math.IsInf(float64(e.Position.X), 0) || math.IsInf(float64(e.Position.Y), 0) {
		v.count = 0
		return
	}
	if v.count > 0 {
		last := v.samples[v.count-1]
		repeatedUp := e.EventType == events.PointerUp && e.Position == last.point
		if e.Timestamp < v.latest || e.Timestamp == v.latest && !repeatedUp {
			v.count = 0
		} else if repeatedUp {
			// Liftoff can repeat the last position, including its timestamp.
			// Keep the last movement velocity; only advance the stopped clock.
			v.latest = e.Timestamp
			return
		}
	}
	v.latest = e.Timestamp
	first := 0
	for first < v.count && e.Timestamp-v.samples[first].at > 100*time.Millisecond {
		first++
	}
	if first > 0 {
		v.count = copy(v.samples[:], v.samples[first:v.count])
	}
	if v.count == len(v.samples) {
		v.count = copy(v.samples[:], v.samples[1:])
	}
	v.samples[v.count] = touchScrollSample{at: e.Timestamp, point: e.Position}
	v.count++
}

func (v *touchScrollVelocity) estimate() geometry.Point {
	if v.count < 3 {
		return geometry.Point{}
	}
	points := v.samples[:v.count]
	last := points[len(points)-1]
	span := last.at - points[0].at
	if span < 12*time.Millisecond {
		return geometry.Point{}
	}
	// A held finger does not preserve an earlier fling velocity on release.
	moved := len(points) - 1
	for moved > 0 && points[moved-1].point == last.point {
		moved--
	}
	if v.latest-points[moved].at >= touchScrollStoppedTime {
		return geometry.Point{}
	}
	var mt, mx, my float64
	for _, p := range points {
		mt += float64(p.at-last.at) / float64(span)
		mx += float64(p.point.X)
		my += float64(p.point.Y)
	}
	n := float64(len(points))
	mt /= n
	mx /= n
	my /= n
	var variance, cx, cy, cubic float64
	var minDX, maxDX, minDY, maxDY float64
	for i, p := range points {
		dt := float64(p.at-last.at)/float64(span) - mt
		variance += dt * dt
		cx += dt * (float64(p.point.X) - mx)
		cy += dt * (float64(p.point.Y) - my)
		cubic += dt * dt * dt
		if i > 0 {
			dx := float64(p.point.X) - float64(points[i-1].point.X)
			dy := float64(p.point.Y) - float64(points[i-1].point.Y)
			minDX, maxDX = min(minDX, dx), max(maxDX, dx)
			minDY, maxDY = min(minDY, dy), max(maxDY, dy)
		}
	}
	if variance <= 0 {
		return geometry.Point{}
	}
	x, y := cx/variance, cy/variance
	// Fit a quadratic and evaluate its derivative at the last movement.
	// Normalize time and orthogonalize its square against the constant
	// and linear terms, avoiding an ill-conditioned normal-equation solve.
	meanSquare, linear := variance/n, cubic/variance
	var square, qx, qy float64
	for _, p := range points {
		dt := float64(p.at-last.at)/float64(span) - mt
		q := dt*dt - meanSquare - linear*dt
		square += q * q
		qx += q * (float64(p.point.X) - mx)
		qy += q * (float64(p.point.Y) - my)
	}
	// Fall back to the linear fit when timestamps nearly coincide.
	if square > 1e-12*variance {
		derivative := -2*mt - linear
		x += qx / square * derivative
		y += qy / square * derivative
	}
	// A quadratic may overshoot at an abrupt stop. Monotonic samples do not
	// justify flinging in the opposite direction; actual reversals remain valid.
	if x < 0 && minDX >= 0 || x > 0 && maxDX <= 0 {
		x = 0
	}
	if y < 0 && minDY >= 0 || y > 0 && maxDY <= 0 {
		y = 0
	}
	x, y = -x/span.Seconds(), -y/span.Seconds()
	speed := math.Hypot(x, y)
	if speed > scrollInertiaMaxSpeed {
		x *= scrollInertiaMaxSpeed / speed
		y *= scrollInertiaMaxSpeed / speed
	}
	return geometry.Point{X: float32(x), Y: float32(y)}
}
