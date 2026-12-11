package ui

import "github.com/golang-gui/goui/gui"

// ZoomView reconciles a layout-aware uniform scale around one child subtree.
type ZoomView struct {
	ViewBase[ZoomView]
	child View
	scale float32
}

// Zoom wraps child in a gui.Zoom. Scale defaults to 1 on each update.
func Zoom(child View) *ZoomView {
	v := &ZoomView{child: child, scale: 1}
	v.Self = v
	return v
}

func (v *ZoomView) Child(child View) *ZoomView { v.child = child; return v }

// Scale sets a positive uniform layout scale. Invalid values restore 1.
func (v *ZoomView) Scale(scale float32) *ZoomView { v.scale = scale; return v }

func (*ZoomView) Mount(BuildContext) gui.Widget { return gui.NewZoom() }

func (v *ZoomView) Update(ctx BuildContext, widget gui.Widget) {
	z := widget.(*gui.Zoom)
	z.SetScale(v.scale)
	ctx.UpdateChild(z, v.child)
}

func (*ZoomView) Unmount(BuildContext, gui.Widget) {}
