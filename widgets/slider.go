package widgets

import (
	"math"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/style"
)

const SliderInfoKey = "goui.slider"

const sliderEndInset float32 = 14
const sliderThumbRadius float32 = 9

// SliderInfo supplements Range with value-space increments, not DIP distances.
type SliderInfo struct {
	Step     float32 `json:"step"`
	PageStep float32 `json:"pageStep"`
}

// Slider selects one bounded value. Values change live; canceled input retains
// the last value. Methods and signals belong to the GUI thread.
type Slider struct {
	gui.WidgetBase
	value, min, max, step, pageStep float32
	orientation                     layout.Direction
	revision, interaction           uint64
	editing                         bool
	grabOffset                      float32
	drag                            *sliderDrag
	click                           *sliderClick
	change                          signal.Signal2[float32, func() bool]
	end                             signal.Signal3[float32, bool, func() bool]
}

// NewSlider creates a focusable horizontal continuous slider in [0,1], at zero.
// Its natural size is 160x32 DIP; touch layouts can allocate a 48 DIP cross axis.
func NewSlider() *Slider {
	s := &Slider{max: 1, orientation: layout.DirectionHorizontal}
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
		if s.onThumb(info.Position, info.PointerType == gui.PointerTypeTouch) {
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
func (s *Slider) thumbCenter() geometry.Point {
	length, cross := s.dimensions()
	margin := min(sliderEndInset, length/2)
	fraction := float64(0)
	if s.max > s.min {
		fraction = (float64(s.value) - float64(s.min)) / (float64(s.max) - float64(s.min))
	}
	position := margin + float32(fraction)*max(0, length-2*margin)
	if s.orientation == layout.DirectionVertical {
		return geometry.Point{X: cross / 2, Y: length - position}
	}
	return geometry.Point{X: position, Y: cross / 2}
}
func (s *Slider) onThumb(p geometry.Point, touch bool) bool {
	center := s.thumbCenter()
	radius := sliderThumbRadius
	if touch {
		radius = 24
	}
	return math.Abs(float64(p.X-center.X)) <= float64(radius) && math.Abs(float64(p.Y-center.Y)) <= float64(radius)
}
func (s *Slider) dragTo(p geometry.Point) {
	if !s.editing {
		return
	}
	length, _ := s.dimensions()
	margin := min(sliderEndInset, length/2)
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
	margin := min(sliderEndInset, length/2)
	thickness := min(float32(4), cross)
	track := geometry.Rect(margin, (cross-thickness)/2, max(0, length-2*margin), thickness)
	center := s.thumbCenter()
	fill := track
	if s.orientation == layout.DirectionVertical {
		track = geometry.Rect(track.Y, margin, thickness, track.Width)
		fill = geometry.Rect(track.X, center.Y, thickness, max(0, length-margin-center.Y))
	} else {
		fill.Width = max(0, center.X-margin)
	}
	name := s.StyleName()
	if name == "" {
		name = "slider"
	}
	state := s.State()
	if !gui.IsEnabled(s) || s.min == s.max {
		state = style.Disabled
	}
	paintStyledBox(s, p, track, name, "track", state)
	if fill.Width > 0 && fill.Height > 0 {
		paintStyledBox(s, p, fill, name, "fill", state)
	}
	radius := min(sliderThumbRadius, min(length, cross)/2)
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

func (s *Slider) Snapshot() gui.WidgetInfo {
	info := s.WidgetBase.Snapshot()
	info.Role = RoleSlider
	info.Range = &gui.RangeInfo{Value: s.value, Min: s.min, Max: s.max, Direction: s.orientation}
	info.SetAttribute(SliderInfoKey, SliderInfo{Step: s.step, PageStep: s.pageStep})
	return info
}

type sliderLayout struct{ slider *Slider }

func (l sliderLayout) Measure(_ []layout.Child, c layout.Constraint) layout.Measurement {
	size := geometry.Size{Width: 160, Height: 32}
	if l.slider.orientation == layout.DirectionVertical {
		size.Width, size.Height = size.Height, size.Width
	}
	return layout.Measurement{Size: c.Clamp(size)}
}
func (sliderLayout) Arrange([]layout.Child, geometry.Rectangle) {}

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
