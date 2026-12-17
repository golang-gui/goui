package widgets

import (
	"math"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/style"
)

const defaultSplitHandleSize float32 = 5

// SplitView lays out two independently styled panes separated by a draggable
// handle. Horizontal means left/right, Vertical means top/bottom. Nest views
// for more panes. Only the normal separator part's BorderWidth reserves space.
// Its Radius/CornerRadius shapes the visible fill without changing input bounds.
// The transparent handle overlaps pane edges and has pointer/drag priority over
// their contents, including nested handles. Applications must inset competing
// controls themselves. All operations and signals belong to the GUI thread.
type SplitView struct {
	gui.WidgetBase
	direction          layout.Direction
	handleSize         float32
	start, end         *splitPane
	handle             *splitHandle
	separator          *splitSeparator
	preference         splitPreference
	startSize, endSize float32
	resize             signal.Signal3[float32, float32, func() bool]
	changingChildren   bool
	notifyingResize    bool
}

type splitSizing uint8

const (
	splitAuto splitSizing = iota
	splitRatio
	splitStart
	splitEnd
)

// Automatic sizing becomes proportional at the first nonempty two-pane
// arrangement. Constraints clamp allocations, never this preferred value.
type splitPreference struct {
	mode  splitSizing
	value float32
}

func NewSplitView(direction layout.Direction) *SplitView {
	v := &SplitView{direction: layout.DirectionHorizontal, handleSize: defaultSplitHandleSize}
	v.start, v.end = newSplitPane(), newSplitPane()
	v.handle = newSplitHandle(v)
	v.separator = &splitSeparator{view: v}
	v.WidgetBase.AddChild(v, v.start)
	v.WidgetBase.AddChild(v, v.end)
	v.WidgetBase.AddChild(v, v.separator)
	// Last-child picking gives the handle the same priority for hover, cursor
	// selection and pointer down, without a parent fallback gesture.
	v.WidgetBase.AddChild(v, v.handle)
	v.SetLayoutManager(&splitLayout{view: v})
	v.SetMainWeight(1)
	v.SetDirection(direction)
	v.ConnectUnmount(v.handle.cancel)
	return v
}

func (v *SplitView) Direction() layout.Direction { return v.direction }
func (v *SplitView) SetDirection(direction layout.Direction) {
	if v.Destroyed() || (direction != layout.DirectionHorizontal && direction != layout.DirectionVertical) || v.direction == direction {
		return
	}
	v.handle.cancel()
	if v.Destroyed() {
		return
	}
	v.direction = direction
	v.handle.updateCursor()
	v.RequestLayout()
}

// HandleSize returns the preferred pointer grab thickness in DIP.
// It is a width for left/right panes and a height for top/bottom panes.
func (v *SplitView) HandleSize() float32 { return v.handleSize }

// SetHandleSize sets the transparent pointer grab thickness, not pane spacing.
// Zero restores the default of 5 DIP; negative and non-finite values are ignored.
// The grab rectangle is centered on the line and clipped to this SplitView.
// It wins pointer targeting over covered pane contents. Applications must inset
// competing buttons, scrollbars and text interactions; no padding is added here.
// The separator part independently controls line width and color.
func (v *SplitView) SetHandleSize(size float32) {
	if v.Destroyed() || !splitFinite(size) || size < 0 {
		return
	}
	if size == 0 {
		size = defaultSplitHandleSize
	}
	if v.handleSize == size {
		return
	}
	before := v.handleSize
	v.handle.cancel()
	if v.Destroyed() || v.handleSize != before {
		return
	}
	v.handleSize = size
	v.RequestLayout()
}

func (v *SplitView) StartChild() gui.Widget { return v.start.child }
func (v *SplitView) EndChild() gui.Widget   { return v.end.child }

// SetStartChild detaches the old child without destroying it. A new child must
// be detached, alive and distinct from the other pane (and this view).
func (v *SplitView) SetStartChild(child gui.Widget) { v.setChild(v.start, child) }
func (v *SplitView) SetEndChild(child gui.Widget)   { v.setChild(v.end, child) }
func (v *SplitView) setChild(pane *splitPane, child gui.Widget) {
	if v.Destroyed() || v.changingChildren || pane.child == child {
		return
	}
	if child != nil {
		if child.Parent() != nil || child.Root() != nil {
			return
		}
		if dead, ok := child.(interface{ Destroyed() bool }); ok && dead.Destroyed() {
			return
		}
		for parent := gui.Widget(v); parent != nil; parent = parent.Parent() {
			if parent == child {
				return
			}
		}
	}
	v.changingChildren = true
	defer func() { v.changingChildren = false }()
	v.handle.cancel()
	if v.Destroyed() {
		return
	}
	old := pane.child
	pane.child = nil
	if old != nil {
		pane.RemoveChild(old)
	}
	if v.Destroyed() || pane.Destroyed() {
		return
	}
	// Unmount/resize callbacks may have attached or destroyed the requested child.
	if child != nil {
		if child.Parent() != nil || child.Root() != nil {
			v.RequestLayout()
			return
		}
		if dead, ok := child.(interface{ Destroyed() bool }); ok && dead.Destroyed() {
			v.RequestLayout()
			return
		}
	}
	pane.child = child
	if child != nil {
		pane.WidgetBase.AddChild(pane, child)
		if child.Parent() != pane {
			pane.child = nil
		}
	}
	v.RequestLayout()
}

// SetStartSize keeps the preferred start extent in DIP on window resize.
// SetEndSize and SetRatio select different policies; the last setter wins.
// Non-finite values are ignored; negative sizes become zero.
func (v *SplitView) SetStartSize(size float32) { v.setPreference(splitStart, size) }
func (v *SplitView) SetEndSize(size float32)   { v.setPreference(splitEnd, size) }

// SetRatio keeps the preferred start share of the space excluding the normal
// separator line width. Values are clamped to [0,1]; non-finite values are ignored.
// Without any sizing setter, the initial share comes from child measurement.
func (v *SplitView) SetRatio(ratio float32) { v.setPreference(splitRatio, ratio) }
func (v *SplitView) setPreference(mode splitSizing, value float32) {
	if v.Destroyed() || !splitFinite(value) {
		return
	}
	value = max(0, value)
	if mode == splitRatio {
		value = min(1, value)
	}
	next := splitPreference{mode: mode, value: value}
	if v.preference == next {
		return
	}
	v.handle.cancel()
	if v.Destroyed() {
		return
	}
	v.preference = next
	v.RequestLayout()
}

// Sizes returns the latest allocation in DIP (zero before layout). It does not
// expose the preferred value, which may be temporarily clamped by constraints.
func (v *SplitView) Sizes() (start, end float32) { return v.startSize, v.endSize }

// ConnectResize receives user adjustments, including restoration on canceled
// drag. Measure, window resize and programmatic setters do not emit it. Layout
// is requested before notification; children are arranged on the next layout.
func (v *SplitView) ConnectResize(fn func(start, end float32)) signal.Handle {
	return v.resize.Connect(func(start, end float32, alive func() bool) {
		if alive() {
			fn(start, end)
		}
	})
}

func (v *SplitView) active() bool { return v.start.present() && v.end.present() }
func (v *SplitView) axis(size geometry.Size) float32 {
	if v.direction == layout.DirectionVertical {
		return size.Height
	}
	return size.Width
}
func (v *SplitView) size(main, cross float32) geometry.Size {
	if v.direction == layout.DirectionVertical {
		return geometry.Size{Width: cross, Height: main}
	}
	return geometry.Size{Width: main, Height: cross}
}
func (v *SplitView) point(point geometry.Point) float32 {
	if v.direction == layout.DirectionVertical {
		return point.Y
	}
	return point.X
}
func (v *SplitView) limits(available float32) (float32, float32) {
	return splitBounds(available, v.start.limits(v), v.end.limits(v))
}
func (v *SplitView) available() float32 { return max(0, v.axis(v.Rect().Size)-v.lineWidth()) }

// State-dependent color is feedback; width always comes from Normal so hover,
// press and keyboard focus cannot move the panes or their nested intersections.
func (v *SplitView) lineWidth() float32 {
	width, ok := v.partStyle("separator", 0).BorderWidth()
	if !ok {
		return 1
	}
	if !splitFinite(width) || width < 0 {
		return 0
	}
	return width
}

func (v *SplitView) adjust(start float32) {
	if v.Destroyed() || !v.active() {
		return
	}
	a := v.available()
	lo, hi := v.limits(a)
	start = min(hi, max(lo, start))
	if start == v.startSize {
		return
	}
	switch v.preference.mode {
	case splitStart:
		v.preference.value = start
	case splitEnd:
		v.preference.value = a - start
	default:
		if a <= 0 {
			return
		}
		v.preference = splitPreference{mode: splitRatio, value: start / a}
	}
	v.startSize, v.endSize = start, a-start
	v.RequestLayout()
	v.emitResize()
}

func (v *SplitView) emitResize() {
	// A callback may replace content or close its host, canceling this drag.
	// The resulting restoration must not recursively notify that same callback.
	if v.notifyingResize {
		return
	}
	v.notifyingResize = true
	defer func() { v.notifyingResize = false }()
	root := v.Root()
	v.resize.Emit(v.startSize, v.endSize, func() bool { return !v.Destroyed() && v.Root() == root })
}

func (v *SplitView) Snapshot() gui.WidgetInfo {
	info := v.WidgetBase.Snapshot()
	info.Role, info.Children = RoleSplitView, nil
	if child := v.StartChild(); child != nil {
		info.Children = append(info.Children, child.Snapshot())
	}
	if child := v.EndChild(); child != nil {
		info.Children = append(info.Children, child.Snapshot())
	}
	if v.handle.Visible() {
		info.Children = append(info.Children, v.handle.Snapshot())
	}
	return info
}

// The pane is a structural clip boundary, not a public styling container.
type splitPane struct {
	gui.WidgetBase
	child gui.Widget
}

func (*splitPane) ClipMode() gui.ClipMode { return gui.ClipChildren }

func newSplitPane() *splitPane {
	p := new(splitPane)
	p.SetLayoutManager(new(splitPaneLayout))
	return p
}
func (p *splitPane) present() bool { return p.child != nil && p.child.Visible() }

// A pane transparently forwards its allocation constraints. Loosening a tight
// allocation here would restart natural-size probes in every nested SplitView.
type splitPaneLayout struct{ layout.FillLayout }

func (*splitPaneLayout) Measure(children []layout.Child, c layout.Constraint) layout.Measurement {
	if len(children) == 0 {
		return layout.Measurement{}.Constrain(c)
	}
	return children[0].Measure(c).Constrain(c)
}

type splitLimit struct{ min, max float32 }

func (p *splitPane) limits(v *SplitView) splitLimit {
	if !p.present() {
		return splitLimit{max: layout.Inf}
	}
	lo, hi := v.axis(p.child.MinSize()), v.axis(p.child.MaxSize())
	if hi <= 0 {
		hi = layout.Inf
	}
	return splitLimit{min: lo, max: max(lo, hi)}
}

func splitFinite(value float32) bool {
	return !math.IsNaN(float64(value)) && !math.IsInf(float64(value), 0)
}

// splitBounds never returns an inverted range. Under impossible minima the
// hard parent wins by compressing both minima proportionally. With insufficient
// maxima, fill wins and maxima are relaxed (minima remain honored).
func splitBounds(available float32, start, end splitLimit) (lo, hi float32) {
	available = max(0, available)
	if sum := start.min + end.min; sum > available {
		position := available * (start.min / sum)
		return position, position
	}
	if start.max+end.max < available {
		return start.min, available - end.min
	}
	return max(start.min, available-end.max), min(start.max, available-end.min)
}

func splitAllocate(available float32, preference splitPreference, naturalStart, naturalEnd float32, start, end splitLimit) float32 {
	target := available / 2
	switch preference.mode {
	case splitStart:
		target = preference.value
	case splitEnd:
		target = available - preference.value
	case splitRatio:
		target = available * preference.value
	case splitAuto:
		if total := naturalStart + naturalEnd; total > 0 {
			target = available * (naturalStart / total)
		}
	}
	lo, hi := splitBounds(available, start, end)
	return min(hi, max(lo, target))
}

type splitLayout struct{ view *SplitView }

func (l *splitLayout) natural(children []layout.Child, maximum geometry.Size) (start, end layout.Measurement) {
	// Wrappers always occupy the first two tree positions. Measuring through
	// layout.Child preserves GUI's cache and style-notification path.
	if l.view.start.present() {
		start = children[0].Measure(layout.Loose(maximum))
	}
	if l.view.end.present() {
		end = children[1].Measure(layout.Loose(maximum))
	}
	return
}

func (l *splitLayout) Measure(children []layout.Child, c layout.Constraint) layout.Measurement {
	v := l.view
	// A bounded tight main axis and an explicit preference already determine
	// the allocation. Natural probes would only evict the final-size caches,
	// multiplying repeated work in nested splits.
	fixed := v.active() && v.preference.mode != splitAuto && v.axis(c.Min) == v.axis(c.Max) && v.axis(c.Max) < layout.Inf
	var s, e layout.Measurement
	if !fixed {
		s, e = l.natural(children, c.Max)
	}
	main := v.axis(s.Size) + v.axis(e.Size)
	if v.active() {
		main += v.lineWidth()
	}
	if fixed {
		main = v.axis(c.Max)
	}
	cross := max(v.cross(s.Size), v.cross(e.Size))
	result := c.Clamp(v.size(main, cross))
	// Re-measure at the allocated width/height for wrapping content. This is
	// observational: Measure must not establish or overwrite the saved ratio.
	if v.active() {
		a := max(0, v.axis(result)-v.lineWidth())
		position := splitAllocate(a, v.preference, v.axis(s.Size), v.axis(e.Size), v.start.limits(v), v.end.limits(v))
		crossMin := float32(0)
		if fixed {
			crossMin = v.cross(c.Min)
		}
		s = children[0].Measure(layout.Constraint{Min: v.size(position, crossMin), Max: v.size(position, v.cross(c.Max))})
		e = children[1].Measure(layout.Constraint{Min: v.size(a-position, crossMin), Max: v.size(a-position, v.cross(c.Max))})
		result = c.Clamp(v.size(v.axis(result), max(v.cross(s.Size), v.cross(e.Size))))
	}
	return layout.Measured(result)
}

func (l *splitLayout) Arrange(children []layout.Child, rect geometry.Rectangle) {
	v := l.view
	main, cross := max(0, v.axis(rect.Size)), max(0, v.cross(rect.Size))
	var s, e layout.Measurement
	if v.preference.mode == splitAuto && v.active() {
		s, e = l.natural(children, rect.Size)
	}
	start, end, gap := float32(0), float32(0), float32(0)
	if v.active() {
		gap = min(v.lineWidth(), main)
		a := main - gap
		if v.preference.mode == splitAuto && a > 0 {
			ratio := float32(.5)
			if total := v.axis(s.Size) + v.axis(e.Size); total > 0 {
				ratio = v.axis(s.Size) / total
			}
			v.preference = splitPreference{mode: splitRatio, value: ratio}
		}
		start = splitAllocate(a, v.preference, v.axis(s.Size), v.axis(e.Size), v.start.limits(v), v.end.limits(v))
		end = a - start
	} else if v.start.present() {
		start = main
	} else if v.end.present() {
		end = main
	}
	v.startSize, v.endSize = start, end
	for i, allocation := range []struct{ pos, extent float32 }{{0, start}, {start + gap, end}} {
		childSize := v.size(allocation.extent, cross)
		children[i].Measure(layout.Tight(childSize))
		childRect := geometry.Rectangle{Size: childSize}
		if v.direction == layout.DirectionVertical {
			childRect.Y = allocation.pos
		} else {
			childRect.X = allocation.pos
		}
		children[i].Arrange(childRect)
	}
	v.handle.SetVisible(v.active())
	v.separator.SetVisible(v.active())
	if !v.active() {
		v.handle.cancel()
		return
	}
	axisRect := func(position, extent float32) geometry.Rectangle {
		r := geometry.Rectangle{Size: v.size(extent, cross)}
		if v.direction == layout.DirectionVertical {
			r.Y = position
		} else {
			r.X = position
		}
		return r
	}
	v.separator.Arrange(axisRect(start, gap))
	// Clip, rather than shift, the centered grab band at container edges.
	// Its last-child order owns the covered pane edges, including intersections.
	left := max(0, start+gap/2-v.handleSize/2)
	right := min(main, start+gap/2+v.handleSize/2)
	v.handle.Arrange(axisRect(left, max(0, right-left)))
}

func (v *SplitView) cross(size geometry.Size) float32 {
	if v.direction == layout.DirectionVertical {
		return size.Width
	}
	return size.Height
}

type splitHandle struct {
	gui.WidgetBase
	view       *SplitView
	drag       *gui.DragEventController
	dragging   bool
	before     splitPreference
	grabOffset float32
}

func newSplitHandle(view *SplitView) *splitHandle {
	h := &splitHandle{view: view}
	h.SetFocusable(true)
	h.SetVisible(false)
	h.updateCursor()
	motion := gui.NewMotionEventController()
	h.AddEventController(motion)
	h.ConnectFocused(func(bool) { h.RequestPaint() })
	h.drag = gui.NewDragEventController()
	h.connectDrag()
	h.AddEventController(h.drag)
	h.ConnectUnmount(h.cancel)
	key := gui.NewKeyEventController()
	key.ConnectKeyDown(h.keyDown)
	h.AddEventController(key)
	return h
}

func (h *splitHandle) updateCursor() {
	cursor := gui.CursorResizeHorizontal
	if h.view.direction == layout.DirectionVertical {
		cursor = gui.CursorResizeVertical
	}
	h.SetCursor(cursor)
}

func (h *splitHandle) connectDrag() {
	view, drag := h.view, h.drag
	drag.ConnectBegin(func(_ gui.EventContext, info gui.DragInfo) {
		if view.Destroyed() || !view.active() {
			drag.Reset()
			return
		}
		h.dragging, h.before = true, view.preference
		h.grabOffset = view.point(info.Position.Add(h.Rect().Pos)) - view.startSize
		h.SetState(style.Pressed, true)
		if host, ok := view.Root().(gui.EventTarget); ok {
			host.SetFocusedWidget(h)
		}
		if h.Destroyed() || view.Destroyed() || !view.active() || !h.dragging {
			drag.Reset()
			return
		}
		h.RequestPaint()
	})
	move := func(info gui.DragInfo) {
		if h.dragging {
			view.adjust(view.point(info.Position.Add(h.Rect().Pos)) - h.grabOffset)
		}
	}
	drag.ConnectUpdate(func(_ gui.EventContext, info gui.DragInfo) { move(info) })
	drag.ConnectEnd(func(_ gui.EventContext, info gui.DragInfo) {
		move(info)
		if h.Destroyed() {
			return
		}
		h.dragging = false
		h.SetState(style.Pressed, false)
		h.RequestPaint()
	})
	drag.ConnectCanceled(func(gui.GestureCancelReason) { h.cancel() })
}

func (h *splitHandle) cancel() {
	wasDragging := h.dragging
	h.dragging = false // Reset may recursively deliver ConnectCanceled.
	h.drag.Reset()
	if !wasDragging {
		return
	}
	h.SetState(style.Pressed, false)
	v := h.view
	if v.Destroyed() || h.Destroyed() {
		return
	}
	v.preference = h.before
	if v.active() {
		a := v.available()
		position := splitAllocate(a, v.preference, 0, 0, v.start.limits(v), v.end.limits(v))
		changed := position != v.startSize
		v.startSize, v.endSize = position, a-position
		v.RequestLayout()
		if changed {
			v.emitResize()
		}
	} else {
		v.RequestLayout()
	}
	if !h.Destroyed() {
		h.RequestPaint()
	}
}

func (h *splitHandle) keyDown(ctx gui.EventContext, event events.KeyEvent) {
	v := h.view
	if v.Destroyed() || !v.active() {
		return
	}
	if (gui.KeyGesture{Key: gui.KeyEscape}).Matches(event) && h.dragging {
		ctx.StopPropagation()
		event.PreventDefault()
		h.cancel()
		return
	}
	decrease, increase := gui.KeyArrowLeft, gui.KeyArrowRight
	if v.direction == layout.DirectionVertical {
		decrease, increase = gui.KeyArrowUp, gui.KeyArrowDown
	}
	for _, modifiers := range []gui.KeyModifiers{0, gui.ModShift} {
		step := float32(1)
		if modifiers != 0 {
			step = 10
		}
		for _, action := range []struct {
			key   gui.Key
			value float32
		}{
			{decrease, v.startSize - step}, {increase, v.startSize + step},
		} {
			if (gui.KeyGesture{Key: action.key, Modifiers: modifiers}).Matches(event) {
				ctx.StopPropagation()
				event.PreventDefault()
				v.adjust(action.value)
				return
			}
		}
	}
	lo, hi := v.limits(v.available())
	for _, action := range []struct {
		key   gui.Key
		value float32
	}{{gui.KeyHome, lo}, {gui.KeyEnd, hi}} {
		if (gui.KeyGesture{Key: action.key}).Matches(event) {
			ctx.StopPropagation()
			event.PreventDefault()
			v.adjust(action.value)
			return
		}
	}
}

func (h *splitHandle) paintState() style.State {
	state := h.State() &^ (style.Focused | style.FocusVisible | style.ContainsFocus)
	if !gui.IsEnabled(h) {
		return style.Disabled
	}
	if h.FocusVisible() {
		state |= style.Focused | style.FocusVisible
	}
	return state
}

func (v *SplitView) partStyle(part string, state style.State) style.Style {
	name := v.StyleName()
	if name == "" {
		name = "split-view"
	}
	return gui.ResolveWidgetStyle(v, name, part, state)
}

// The line and grab band have separate bounds: neither clips nor enlarges the
// other. Radius/CornerRadius shape only the painted line; rounded corners never
// change its rectangular grab band or layout. Zero radius keeps nested lines
// continuous. This decoration is omitted from SplitView's semantic snapshot.
type splitSeparator struct {
	gui.WidgetBase
	view *SplitView
}

func (s *splitSeparator) Paint(p gui.Painter) {
	v := s.view
	if s.Rect().Width <= 0 || s.Rect().Height <= 0 {
		return
	}
	appearance := v.partStyle("separator", v.handle.paintState())
	if ink, ok := appearance.ForegroundColor(); ok && ink != nil {
		radius, _ := appearance.CornerRadius()
		// BorderWidth already defines the line's allocation, not a box stroke.
		fill := style.Default().BackgroundColor(ink).CornerRadius(radius).Style
		gui.PaintStyledBackground(p, geometry.Rectangle{Size: s.Rect().Size}, fill)
	}
}

func (h *splitHandle) StyleChanged() {
	if h.view.separator != nil {
		h.view.separator.RequestPaint()
	}
}

func (h *splitHandle) Snapshot() gui.WidgetInfo {
	info := h.WidgetBase.Snapshot()
	info.Role = RoleSeparator
	info.Enabled = info.Enabled && h.view.active()
	lo, hi := h.view.limits(h.view.available())
	info.Range = &gui.RangeInfo{Value: h.view.startSize, Min: lo, Max: hi, Direction: h.view.direction}
	if info.Enabled {
		info.Actions = []gui.Action{gui.ActionFocus}
	}
	return info
}
