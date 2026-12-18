package ui

import (
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	baseui "github.com/golang-gui/goui/ui"
	"github.com/golang-gui/goui/widgets"
)

type SliderMode = widgets.SliderMode

const (
	SliderModeStandard = widgets.SliderModeStandard
	SliderModeFilled   = widgets.SliderModeFilled
)

// SliderView reconciles values and connections to one imperative Slider.
type SliderView struct {
	baseui.ViewBase[SliderView]
	value, min, max, step, pageStep float32
	orientation                     layout.Direction
	mode                            SliderMode
	trackThickness, thumbSize       float32
	icon                            gui.IconSource
	onChange                        func(float32)
	onEnd                           func(float32, bool)
}

// Slider declares a horizontal continuous slider in [0,1], initially at zero.
func Slider() *SliderView {
	v := &SliderView{max: 1, orientation: layout.DirectionHorizontal}
	v.Self = v
	return v
}

// Mode selects absolute positioning or relative adjustment on a filled track.
func (v *SliderView) Mode(mode SliderMode) *SliderView { v.mode = mode; return v }

// TrackThickness sets the Standard track thickness in DIP.
func (v *SliderView) TrackThickness(thickness float32) *SliderView {
	v.trackThickness = thickness
	return v
}

// ThumbSize sets the Standard thumb diameter in DIP.
func (v *SliderView) ThumbSize(size float32) *SliderView {
	v.thumbSize = size
	return v
}

// Icon sets a decorative source at the low end of the Filled track.
func (v *SliderView) Icon(source gui.IconSource) *SliderView {
	v.icon = source
	return v
}

func (v *SliderView) Value(value float32) *SliderView { v.value = value; return v }
func (v *SliderView) Range(minimum, maximum float32) *SliderView {
	v.min, v.max = minimum, maximum
	return v
}
func (v *SliderView) Step(step float32) *SliderView     { v.step = step; return v }
func (v *SliderView) PageStep(step float32) *SliderView { v.pageStep = step; return v }
func (v *SliderView) Orientation(direction layout.Direction) *SliderView {
	v.orientation = direction
	return v
}
func (v *SliderView) OnChange(fn func(float32)) *SliderView { v.onChange = fn; return v }
func (v *SliderView) OnChangeEnd(fn func(value float32, canceled bool)) *SliderView {
	v.onEnd = fn
	return v
}

type sliderState struct {
	onChange    func(float32)
	onEnd       func(float32, bool)
	connections signal.Handles
}

func (v *SliderView) Mount(ctx baseui.BuildContext) gui.Widget {
	s := widgets.NewSlider()
	state := new(sliderState)
	state.connections = signal.Handles{
		s.ConnectChange(func(value float32) {
			if state.onChange != nil {
				state.onChange(value)
			}
		}),
		s.ConnectChangeEnd(func(value float32, canceled bool) {
			if state.onEnd != nil {
				state.onEnd(value, canceled)
			}
		}),
	}
	ctx.SetState(state)
	return s
}

func (v *SliderView) Update(ctx baseui.BuildContext, widget gui.Widget) {
	s := widget.(*widgets.Slider)
	state := ctx.State().(*sliderState)
	state.onChange, state.onEnd = v.onChange, v.onEnd
	s.SetMode(v.mode)
	if s.Destroyed() {
		return
	}
	s.SetTrackThickness(v.trackThickness)
	if s.Destroyed() {
		return
	}
	s.SetThumbSize(v.thumbSize)
	if s.Destroyed() {
		return
	}
	s.SetIcon(v.icon)
	if s.Destroyed() {
		return
	}
	s.SetRange(v.min, v.max)
	if s.Destroyed() {
		return
	}
	s.SetStep(v.step)
	if s.Destroyed() {
		return
	}
	s.SetPageStep(v.pageStep)
	if s.Destroyed() {
		return
	}
	s.SetOrientation(v.orientation)
	if s.Destroyed() {
		return
	}
	s.SetValue(v.value)
}

func (v *SliderView) Unmount(ctx baseui.BuildContext, _ gui.Widget) {
	ctx.State().(*sliderState).connections.Disconnect()
}

var _ baseui.WidgetView = (*SliderView)(nil)
