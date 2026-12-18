package widgets

import (
	"math"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/graphics/utils"
	"github.com/golang-gui/goui/style"
)

const SliderInfoKey = "goui.slider"

const (
	sliderDefaultTrackThickness float32 = 4
	sliderDefaultThumbSize      float32 = 18
)

// SliderMode selects both the presentation and the pointer interaction.
type SliderMode uint8

const (
	// SliderModeStandard uses a thumb and absolute track positioning.
	SliderModeStandard SliderMode = iota
	// SliderModeFilled adjusts a two-color track by relative drag distance.
	SliderModeFilled
)

// SliderInfo supplements Range with the interaction mode and value-space increments.
type SliderInfo struct {
	Mode     SliderMode `json:"mode"`
	Step     float32    `json:"step"`
	PageStep float32    `json:"pageStep"`
}

// Slider selects one bounded value. Values change live; canceled input retains
// the last value. Methods and signals belong to the GUI thread.
type Slider struct {
	gui.WidgetBase
	value, min, max, step, pageStep float32
	orientation                     layout.Direction
	mode                            SliderMode
	trackThickness, thumbSize       float32
	icon                            *gui.Icon
	revision, interaction           uint64
	editing                         bool
	grabOffset                      float32
	dragOrigin, dragValue           float32
	drag                            *sliderDrag
	click                           *sliderClick
	change                          signal.Signal2[float32, func() bool]
	end                             signal.Signal3[float32, bool, func() bool]
}

// NewSlider creates a focusable horizontal continuous slider in [0,1], at zero.
// Its natural size is 160x32 DIP; touch layouts can allocate a 48 DIP cross axis.
func NewSlider() *Slider {
	s := &Slider{max: 1, orientation: layout.DirectionHorizontal, trackThickness: sliderDefaultTrackThickness, thumbSize: sliderDefaultThumbSize}
	s.SetFocusable(true)
	s.SetLayoutManager(sliderLayout{s})
	s.ConnectFocused(func(bool) { s.RequestPaint() })
	s.ConnectUnmount(s.cancelInput)
	s.AddEventController(gui.NewMotionEventController())
	s.click = &sliderClick{ClickEventController: gui.NewClickEventController(), owner: s}
	s.click.ConnectPressedChanged(func(bool) { s.syncPressed() })
	s.click.ConnectClicked(func(ctx gui.EventContext, info gui.ClickInfo) {
		if !s.adjustable() {
			return
		}
		ctx.StopPropagation()
		if s.mode == SliderModeFilled {
			return
		}
		s.beginEdit()
		id := s.interaction
		if !s.onThumb(info.Position, true) {
			s.grabOffset = 0
			s.dragTo(info.Position)
		}
		if s.editing && s.interaction == id {
			s.finishEdit(false)
		}
	})
	s.drag = &sliderDrag{DragEventController: gui.NewDragEventController(), owner: s}
	s.drag.ConnectBegin(func(_ gui.EventContext, info gui.DragInfo) {
		if !s.adjustable() {
			s.drag.Reset()
			return
		}
		s.grabOffset = 0
		if s.mode == SliderModeFilled {
			s.dragOrigin, s.dragValue = s.axis(info.Position), s.value
		} else if s.onThumb(info.Position, info.PointerType == gui.PointerTypeTouch) {
			s.grabOffset = s.axis(info.Position) - s.axis(s.thumbCenter())
		}
		s.beginEdit()
		s.dragTo(info.Position)
	})
	s.drag.ConnectUpdate(func(_ gui.EventContext, info gui.DragInfo) { s.dragTo(info.Position) })
	s.drag.ConnectEnd(func(_ gui.EventContext, info gui.DragInfo) {
		id := s.interaction
		s.dragTo(info.Position)
		if s.editing && id == s.interaction {
			s.finishEdit(false)
		}
	})
	s.drag.ConnectCanceled(func(gui.GestureCancelReason) { s.finishEdit(true) })
	// Click recognizes touch taps; immediate mouse drags own their whole press.
	s.AddEventController(s.click)
	s.AddEventController(s.drag)
	keys := gui.NewKeyEventController()
	keys.ConnectKeyDown(s.keyDown)
	s.AddEventController(keys)
	return s
}

func (s *Slider) Value() float32                { return s.value }
func (s *Slider) Min() float32                  { return s.min }
func (s *Slider) Max() float32                  { return s.max }
func (s *Slider) Step() float32                 { return s.step }
func (s *Slider) PageStep() float32             { return s.pageStep }
func (s *Slider) Orientation() layout.Direction { return s.orientation }
func (s *Slider) Mode() SliderMode              { return s.mode }
func (s *Slider) TrackThickness() float32       { return s.trackThickness }
func (s *Slider) ThumbSize() float32            { return s.thumbSize }

// SetTrackThickness sets the Standard track thickness in DIP. Nonpositive
// or non-finite values restore the 4 DIP default.
func (s *Slider) SetTrackThickness(thickness float32) {
	s.setStandardSize(&s.trackThickness, thickness, sliderDefaultTrackThickness)
}

// SetThumbSize sets the Standard thumb diameter in DIP. Nonpositive or
// non-finite values restore the 18 DIP default.
func (s *Slider) SetThumbSize(size float32) {
	s.setStandardSize(&s.thumbSize, size, sliderDefaultThumbSize)
}

func (s *Slider) setStandardSize(field *float32, value, fallback float32) {
	if value <= 0 || !sliderFinite(value) {
		value = fallback
	}
	if s.Destroyed() || *field == value {
		return
	}
	if s.mode == SliderModeFilled {
		*field = value
		return
	}
	if !s.prepare() {
		return
	}
	*field = value
	s.revision++
	s.RequestLayout()
	s.RequestPaint()
}

// Icon returns the optional decorative source for Filled mode.
func (s *Slider) Icon() gui.IconSource {
	if s.icon == nil {
		return nil
	}
	return s.icon.Source()
}

// SetIcon displays a fixed icon over the low end of the Filled track.
// As with Icon.SetSource, setting the same source refreshes its pixels.
func (s *Slider) SetIcon(source gui.IconSource) {
	if s.Destroyed() {
		return
	}
	if source == nil {
		if icon := s.icon; icon != nil {
			s.icon = nil
			icon.SetSource(nil)
			s.WidgetBase.RemoveChild(icon)
		}
		return
	}
	if s.icon != nil {
		s.icon.SetSource(source)
		return
	}
	s.icon = gui.NewIcon(source)
	s.icon.SetStyleName("slider-icon")
	s.icon.SetVisible(s.mode == SliderModeFilled)
	s.WidgetBase.AddStructuralChild(s, s.icon)
}

// SetMode cancels active input and preserves Value. Filled uses a 48 DIP
// cross axis and ignores taps. Unknown modes select Standard.
func (s *Slider) SetMode(mode SliderMode) {
	if mode != SliderModeFilled {
		mode = SliderModeStandard
	}
	if s.Destroyed() || s.mode == mode || !s.prepare() {
		return
	}
	s.mode = mode
	s.revision++
	if s.icon != nil {
		s.icon.SetVisible(mode == SliderModeFilled)
	}
	s.RequestLayout()
	s.RequestPaint()
}

// prepare interrupts input before configuration changes. A reentrant callback
// that changes state or destroys the widget supersedes the outer setter.
func (s *Slider) prepare() bool {
	revision := s.revision
	s.cancelInput()
	return !s.Destroyed() && revision == s.revision
}

// SetValue clamps and quantizes a finite value without emitting Change.
// An unchanged value preserves input. Interrupted input emits ChangeEnd(true).
func (s *Slider) SetValue(value float32) {
	if s.Destroyed() || !sliderFinite(value) {
		return
	}
	value = s.normalize(float64(value))
	if value == s.value || !s.prepare() {
		return
	}
	s.value = value
	s.revision++
	s.RequestPaint()
}

// SetRange updates both finite endpoints atomically. An inverted range collapses
// at min. Existing values are clamped/quantized without emitting Change.
func (s *Slider) SetRange(minimum, maximum float32) {
	if s.Destroyed() || !sliderFinite(minimum) || !sliderFinite(maximum) {
		return
	}
	maximum = max(minimum, maximum)
	if s.min == minimum && s.max == maximum || !s.prepare() {
		return
	}
	s.min, s.max = minimum, maximum
	s.value = s.normalize(float64(s.value))
	s.revision++
	s.RequestPaint()
}

// SetStep selects continuous input with zero, or a value-space grid anchored at
// Min. Max is always an additional legal endpoint. Negative values become zero;
// non-finite inputs are ignored. Setting Step never emits Change.
func (s *Slider) SetStep(step float32) {
	if s.Destroyed() || !sliderFinite(step) {
		return
	}
	step = max(0, step)
	if s.step == step || !s.prepare() {
		return
	}
	s.step = step
	s.value = s.normalize(float64(s.value))
	s.revision++
	s.RequestPaint()
}

// SetPageStep sets the keyboard page increment. Zero selects ten small steps.
// Negative values become zero; non-finite inputs are ignored.
func (s *Slider) SetPageStep(step float32) {
	if s.Destroyed() || !sliderFinite(step) {
		return
	}
	step = max(0, step)
	if s.pageStep == step || !s.prepare() {
		return
	}
	s.pageStep = step
	s.revision++
	s.RequestPaint()
}

// SetOrientation selects horizontal (increasing right) or vertical (increasing
// up). Unknown directions select horizontal.
func (s *Slider) SetOrientation(direction layout.Direction) {
	if direction != layout.DirectionVertical {
		direction = layout.DirectionHorizontal
	}
	if s.Destroyed() || s.orientation == direction || !s.prepare() {
		return
	}
	s.orientation = direction
	s.revision++
	s.RequestLayout()
}

// ConnectChange reports effective user-caused changes after Value is updated.
func (s *Slider) ConnectChange(fn func(float32)) signal.Handle {
	return s.change.Connect(func(value float32, valid func() bool) {
		if valid() {
			fn(value)
		}
	})
}

// ConnectChangeEnd reports the end of an accepted pointer adjustment or one
// keyboard adjustment. Cancellation retains Value. Pending gestures that lose
// to scrolling never start an adjustment. Destruction suppresses notifications.
func (s *Slider) ConnectChangeEnd(fn func(value float32, canceled bool)) signal.Handle {
	return s.end.Connect(func(value float32, canceled bool, valid func() bool) {
		if valid() {
			fn(value, canceled)
		}
	})
}

func sliderFinite(v float32) bool { return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) }

func (s *Slider) normalize(v float64) float32 {
	lo, hi := float64(s.min), float64(s.max)
	v = max(lo, min(hi, v))
	if s.step > 0 && hi > lo {
		step := float64(s.step)
		lower := lo + math.Floor((v-lo)/step)*step
		upper := min(hi, lower+step)
		if v-lower < upper-v {
			v = lower
		} else {
			v = upper
		}
	}
	return float32(max(lo, min(hi, v)))
}

func (s *Slider) adjustable() bool { return !s.Destroyed() && gui.IsEnabled(s) && s.max > s.min }
func (s *Slider) beginEdit()       { s.editing = true; s.interaction++; s.syncPressed() }
func (s *Slider) validity() func() bool {
	revision, id := s.revision, s.interaction
	return func() bool { return !s.Destroyed() && s.revision == revision && s.interaction == id }
}
func (s *Slider) setUserValue(value float64) {
	value32 := s.normalize(value)
	if !s.adjustable() || value32 == s.value {
		return
	}
	s.value = value32
	s.revision++
	s.RequestPaint()
	s.change.Emit(s.value, s.validity())
}
func (s *Slider) finishEdit(canceled bool) {
	if !s.editing {
		s.syncPressed()
		return
	}
	s.editing = false
	s.interaction++
	s.syncPressed()
	if !s.Destroyed() {
		s.end.Emit(s.value, canceled, s.validity())
	}
}
func (s *Slider) cancelInput() {
	if s.click != nil {
		s.click.Reset()
	}
	if s.drag != nil {
		s.drag.Reset()
	}
	s.finishEdit(true)
}
func (s *Slider) syncPressed() {
	pressed := s.editing || s.click != nil && s.click.Pressed()
	s.SetState(style.Pressed, pressed)
	s.RequestPaint()
}

func (s *Slider) axis(p geometry.Point) float32 {
	if s.orientation == layout.DirectionVertical {
		return -p.Y
	}
	return p.X
}
func (s *Slider) dimensions() (length, cross float32) {
	if s.orientation == layout.DirectionVertical {
		return max(0, s.Rect().Height), max(0, s.Rect().Width)
	}
	return max(0, s.Rect().Width), max(0, s.Rect().Height)
}
func (s *Slider) fraction() float32 {
	if s.max <= s.min {
		return 0
	}
	return float32((float64(s.value) - float64(s.min)) / (float64(s.max) - float64(s.min)))
}

// Leave 5 DIP beyond the actual thumb at either end, including when a
// constrained allocation reduces the preferred diameter.
func (s *Slider) thumbGeometry(length, cross float32) (radius, margin float32) {
	radius = min(s.thumbSize, length, cross) / 2
	return radius, min(radius+5, length/2)
}

func (s *Slider) thumbCenter() geometry.Point {
	length, cross := s.dimensions()
	_, margin := s.thumbGeometry(length, cross)
	position := margin + s.fraction()*max(0, length-2*margin)
	if s.orientation == layout.DirectionVertical {
		return geometry.Point{X: cross / 2, Y: length - position}
	}
	return geometry.Point{X: position, Y: cross / 2}
}
func (s *Slider) onThumb(p geometry.Point, touch bool) bool {
	center := s.thumbCenter()
	radius, _ := s.thumbGeometry(s.dimensions())
	if touch {
		radius = max(24, radius)
	}
	return math.Abs(float64(p.X-center.X)) <= float64(radius) && math.Abs(float64(p.Y-center.Y)) <= float64(radius)
}
func (s *Slider) dragTo(p geometry.Point) {
	if !s.editing {
		return
	}
	length, cross := s.dimensions()
	if s.mode == SliderModeFilled {
		if length <= 0 {
			return
		}
		// Keep sub-step motion. Rebase only at the continuous limits so an
		// overshoot never has to be undone before reversing direction.
		position := s.axis(p)
		delta := (float64(position) - float64(s.dragOrigin)) / float64(length)
		lo, hi := float64(s.min), float64(s.max)
		value := float64(s.dragValue) + delta*(hi-lo)
		if value < lo || value > hi {
			value = max(lo, min(hi, value))
			s.dragOrigin, s.dragValue = position, float32(value)
		}
		s.setUserValue(value)
		return
	}
	_, margin := s.thumbGeometry(length, cross)
	travel := length - 2*margin
	if travel <= 0 {
		return
	}
	position := s.axis(p) - s.grabOffset
	if s.orientation == layout.DirectionVertical {
		position += length
	}
	fraction := max(0, min(1, float64(position-margin)/float64(travel)))
	s.setUserValue(float64(s.min) + fraction*(float64(s.max)-float64(s.min)))
}

func (s *Slider) keyDown(ctx gui.EventContext, e events.KeyEvent) {
	if (gui.KeyGesture{Key: gui.KeyEscape}).Matches(e) && (s.editing || s.drag.armed) {
		ctx.StopPropagation()
		e.PreventDefault()
		s.cancelInput()
		return
	}
	if !s.adjustable() {
		return
	}
	small := float64(s.step)
	if small == 0 {
		small = (float64(s.max) - float64(s.min)) / 100
	}
	page := float64(s.pageStep)
	if page == 0 {
		page = 10 * small
	}
	value := float64(s.value)
	matched := false
	for _, action := range []struct {
		key   gui.Key
		delta float64
	}{
		{gui.KeyArrowLeft, -small}, {gui.KeyArrowDown, -small},
		{gui.KeyArrowRight, small}, {gui.KeyArrowUp, small},
		{gui.KeyPageDown, -page}, {gui.KeyPageUp, page},
	} {
		if (gui.KeyGesture{Key: action.key}).Matches(e) {
			value += action.delta
			// Max may be off-grid: decreasing by one small step must visit
			// its immediately preceding legal value.
			if s.step > 0 && action.delta == -small && s.value == s.max {
				value = float64(s.min) + (math.Ceil((float64(s.max)-float64(s.min))/small)-1)*small
			}
			matched = true
			break
		}
	}
	if (gui.KeyGesture{Key: gui.KeyHome}).Matches(e) {
		value, matched = float64(s.min), true
	}
	if (gui.KeyGesture{Key: gui.KeyEnd}).Matches(e) {
		value, matched = float64(s.max), true
	}
	if !matched {
		return
	}
	ctx.StopPropagation()
	e.PreventDefault()
	if !s.prepare() {
		return
	}
	s.beginEdit()
	id := s.interaction
	s.setUserValue(value)
	if s.editing && id == s.interaction {
		s.finishEdit(false)
	}
}

func (s *Slider) Paint(p gui.Painter) {
	length, cross := s.dimensions()
	if !s.Visible() || length <= 0 || cross <= 0 {
		return
	}
	name := s.StyleName()
	if name == "" {
		name = "slider"
	}
	state := s.State()
	if !gui.IsEnabled(s) || s.min == s.max {
		state = style.Disabled
	}
	if s.mode == SliderModeFilled {
		s.paintFilled(p, name, state)
		return
	}
	radius, margin := s.thumbGeometry(length, cross)
	thickness := min(s.trackThickness, cross)
	track := geometry.Rect(margin, (cross-thickness)/2, max(0, length-2*margin), thickness)
	center := s.thumbCenter()
	fill := track
	if s.orientation == layout.DirectionVertical {
		track = geometry.Rect(track.Y, margin, thickness, track.Width)
		fill = geometry.Rect(track.X, center.Y, thickness, max(0, length-margin-center.Y))
	} else {
		fill.Width = max(0, center.X-margin)
	}
	paintStyledBox(s, p, track, name, "track", state)
	if fill.Width > 0 && fill.Height > 0 {
		paintStyledBox(s, p, fill, name, "fill", state)
	}
	appearance := gui.ResolveWidgetStyle(s, name, "thumb", state)
	outline := appearance
	if s.FocusVisible() {
		focus := gui.ResolveWidgetStyle(s, name, "focus", state|style.FocusVisible)
		width, _ := focus.BorderWidth()
		if edge, ok := focus.BorderColor(); ok && edge != nil && width > 0 {
			outline = focus
		}
	}
	var face, edge graphics.Color
	if bg, ok := appearance.BackgroundColor(); ok && bg != nil {
		face = graphics.ColorOf(bg)
	}
	if c, ok := outline.BorderColor(); ok && c != nil {
		edge = graphics.ColorOf(c)
	}
	width, _ := outline.BorderWidth()
	width = min(max(0, width), radius)
	// Cover the antialiased outer edge only once. Translucent styles
	// need the original fill under the stroke and no border under the center.
	if width > 0 && face.A == 1 && edge.A == 1 {
		p.FillEllipse(center, radius, radius, edge)
		if inner := radius - width; inner > 0 {
			p.FillEllipse(center, inner, inner, face)
		}
		return
	}
	if face.A > 0 {
		p.FillEllipse(center, radius, radius, face)
	}
	if width > 0 && edge.A > 0 {
		p.DrawEllipse(center, radius-width/2, radius-width/2, width, edge)
	}
}

func (s *Slider) paintFilled(p gui.Painter, name string, state style.State) {
	track := p.SnapRect(geometry.Rectangle{Size: s.Rect().Size})
	if track.Width <= 0 || track.Height <= 0 {
		return
	}
	part := gui.ResolveWidgetStyle(s, name, "filled", state)
	radius, _ := part.CornerRadius()
	var fill, base graphics.Color
	if c, _ := part.ForegroundColor(); c != nil {
		fill = graphics.ColorOf(c)
	}
	if c, _ := part.BackgroundColor(); c != nil {
		base = graphics.ColorOf(c)
	}
	// One contour preserves both rounded ends, even when the split crosses a
	// corner. Center a 1 DIP transition on the value without overlapping fills.
	var brush graphics.Brush
	switch f := s.fraction(); f {
	case 0:
		brush = base
	case 1:
		brush = fill
	default:
		g := graphics.LinearGradient{StartColor: fill, EndColor: base}
		if s.orientation == layout.DirectionVertical {
			y := track.Y + track.Height*(1-f)
			g.Start.Y, g.End.Y = y+.5, y-.5
		} else {
			x := track.X + track.Width*f
			g.Start.X, g.End.X = x-.5, x+.5
		}
		brush = g
	}
	p.FillPath(utils.RoundRectPath(track, radius), brush)
	if s.FocusVisible() {
		focus := gui.ResolveWidgetStyle(s, name, "filled-focus", state|style.FocusVisible)
		gui.PaintStyledBorder(p, track, focus)
	}
}

func (s *Slider) Snapshot() gui.WidgetInfo {
	info := s.WidgetBase.Snapshot()
	info.Role = RoleSlider
	info.Range = &gui.RangeInfo{Value: s.value, Min: s.min, Max: s.max, Direction: s.orientation}
	info.SetAttribute(SliderInfoKey, SliderInfo{Mode: s.mode, Step: s.step, PageStep: s.pageStep})
	return info
}

type sliderLayout struct{ slider *Slider }

func (l sliderLayout) Measure(_ []layout.Child, c layout.Constraint) layout.Measurement {
	size := geometry.Size{Width: 160, Height: max(32, l.slider.trackThickness, l.slider.thumbSize)}
	if l.slider.mode == SliderModeFilled {
		size.Height = 48
	}
	if l.slider.orientation == layout.DirectionVertical {
		size.Width, size.Height = size.Height, size.Width
	}
	return layout.Measurement{Size: c.Clamp(size)}
}

func (l sliderLayout) Arrange(children []layout.Child, rect geometry.Rectangle) {
	if len(children) == 0 {
		return
	}
	// The icon occupies the first square of the track without reducing travel.
	slot := min(rect.Width, rect.Height)
	edge := min(float32(24), slot/2)
	x, y := slot/2, rect.Height/2
	if l.slider.orientation == layout.DirectionVertical {
		x, y = rect.Width/2, rect.Height-slot/2
	}
	children[0].Arrange(geometry.Rect(x-edge/2, y-edge/2, edge, edge))
}

type sliderClick struct {
	*gui.ClickEventController
	owner *Slider
}

func (c *sliderClick) HandleEvent(ctx gui.EventContext) {
	if e, ok := ctx.Event().(events.PointerEvent); ok && e.PointerType == events.PointerTypeTouch && c.owner.adjustable() {
		if e.EventType == events.PointerDown && c.owner.editing {
			return
		}
		c.ClickEventController.HandleEvent(ctx)
	}
}

// Recognition filters directions; arbitration, pointer identity and capture
// remain owned by the shared GUI drag controller.
type sliderDrag struct {
	*gui.DragEventController
	owner *Slider
	armed bool
	start geometry.Point
}

func (d *sliderDrag) Reset() { d.armed = false; d.DragEventController.Reset() }
func (d *sliderDrag) GestureCanceled(reason gui.GestureCancelReason) {
	d.armed = false
	d.DragEventController.GestureCanceled(reason)
}
func (d *sliderDrag) HandleEvent(ctx gui.EventContext) {
	e, ok := ctx.Event().(events.PointerEvent)
	if !ok {
		return
	}
	switch e.EventType {
	case events.PointerDown:
		if d.owner.editing || !d.owner.adjustable() || e.PointerType != events.PointerTypeTouch && e.Button != events.PointerButtonLeft {
			return
		}
		d.armed, d.start = true, e.Position
		if e.PointerType == events.PointerTypeTouch {
			d.SetThreshold(8)
		} else {
			d.SetThreshold(0)
		}
	case events.PointerMove:
		if !d.armed {
			return
		}
		if e.PointerType == events.PointerTypeTouch && !d.Dragging() {
			main, cross := math.Abs(float64(e.Position.X-d.start.X)), math.Abs(float64(e.Position.Y-d.start.Y))
			if d.owner.orientation == layout.DirectionVertical {
				main, cross = cross, main
			}
			if cross > 8 && cross >= main {
				d.Reset()
				return
			}
			if main <= 8 {
				return
			}
		}
	case events.PointerUp:
		if !d.armed {
			return
		}
		d.armed = false
	}
	d.DragEventController.HandleEvent(ctx)
}
