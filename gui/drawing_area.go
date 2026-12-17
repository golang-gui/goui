package gui

import (
	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/layout"
)

// DrawFunc paints DrawingArea content synchronously on the GUI thread.
// Coordinates and size are local DIP. The Painter is borrowed from the current
// paint target and must not escape the callback. Images follow the ordinary
// Painter resource lifecycle. Do not mutate the widget tree or layout from draw.
type DrawFunc func(p Painter, size geometry.Size)

// DrawingArea is a leaf widget that invokes its draw function on each actual
// paint. It has no natural size, automatic decoration, focus or input action.
// Configure layout constraints and event controllers as for any other widget.
// DrawingArea does not cache pixels or request continuous frames.
type DrawingArea struct {
	WidgetBase
	draw     DrawFunc
	painting bool
}

func (*DrawingArea) ClipMode() ClipMode { return ClipSelf }

// NewDrawingArea creates an area with the given draw function. A nil function
// paints nothing, leaving previously drawn content underneath unchanged.
// ClipSelf limits the callback to the area.
func NewDrawingArea(draw DrawFunc) *DrawingArea {
	return &DrawingArea{draw: draw}
}

func (a *DrawingArea) DrawFunc() DrawFunc { return a.draw }

// SetDrawFunc replaces the function and requests a repaint, even when passed
// the same function. Replacement during a callback takes effect on the next paint.
func (a *DrawingArea) SetDrawFunc(draw DrawFunc) {
	if a.Destroyed() {
		return
	}
	a.draw = draw
	a.RequestPaint()
}

func (a *DrawingArea) Measure(c layout.Constraint) layout.Measurement {
	if !a.Visible() {
		return layout.Measurement{}
	}
	return layout.Measured(a.constrain(c, geometry.Size{}))
}

func (a *DrawingArea) Paint(p Painter) {
	if a.Destroyed() || !a.Visible() || a.painting || a.draw == nil {
		return
	}
	size := a.Rect().Size
	if !(size.Width > 0 && size.Height > 0) {
		return
	}
	a.painting = true
	defer func() { a.painting = false }()
	a.draw(p, size)
}
