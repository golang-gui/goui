package ui

import (
	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
)

type DrawFunc = gui.DrawFunc

// DrawingAreaView coordinates a direct drawing callback with a GUI DrawingArea.
type DrawingAreaView struct {
	ViewBase[DrawingAreaView]
	draw DrawFunc
}

// DrawingArea declares local DIP drawing with no natural size. Set layout
// constraints as needed. The callback runs on each actual paint on the GUI
// thread, using the current target's borrowed Painter. It must not retain the
// Painter or mutate layout. Drawing callbacks do not track State dependencies.
func DrawingArea(draw DrawFunc) *DrawingAreaView {
	v := &DrawingAreaView{draw: draw}
	v.Self = v
	return v
}

type drawingAreaState struct{ draw DrawFunc }

func (v *DrawingAreaView) Mount(ctx BuildContext) gui.Widget {
	s := &drawingAreaState{draw: v.draw}
	ctx.SetState(s)
	return gui.NewDrawingArea(func(p gui.Painter, size geometry.Size) {
		if s.draw != nil {
			s.draw(p, size)
		}
	})
}
func (v *DrawingAreaView) Update(ctx BuildContext, widget gui.Widget) {
	ctx.State().(*drawingAreaState).draw = v.draw
	widget.RequestPaint()
}
func (*DrawingAreaView) Unmount(ctx BuildContext, _ gui.Widget) {
	if s, ok := ctx.State().(*drawingAreaState); ok {
		s.draw = nil
	}
}

var _ WidgetView = (*DrawingAreaView)(nil)
