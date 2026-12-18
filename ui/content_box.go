package ui

import (
	"github.com/golang-gui/goui/core/optional"
	"github.com/golang-gui/goui/gui"
)

type InsetEdges = gui.InsetEdges

const (
	InsetNone   = gui.InsetNone
	InsetLeft   = gui.InsetLeft
	InsetTop    = gui.InsetTop
	InsetRight  = gui.InsetRight
	InsetBottom = gui.InsetBottom
	InsetAll    = gui.InsetAll
)

// ContentBoxView reconciles safe-area placement owned by gui.ContentBox.
type ContentBoxView struct {
	ViewBase[ContentBoxView]
	child      View
	insetEdges optional.Optional[InsetEdges]
}

// ContentBox explicitly places one child within the host's safe area,
// including the remaining edge obstruction from the input panel.
// By default all physical edges are selected; ordinary containers do not inset.
func ContentBox(child View) *ContentBoxView {
	v := &ContentBoxView{child: child}
	v.Self = v
	return v
}

func (v *ContentBoxView) Child(child View) *ContentBoxView { v.child = child; return v }

// InsetEdges selects physical edges. InsetNone explicitly disables insetting.
func (v *ContentBoxView) InsetEdges(edges InsetEdges) *ContentBoxView {
	v.insetEdges.SetValue(edges)
	return v
}

func (v *ContentBoxView) Mount(BuildContext) gui.Widget { return gui.NewContentBox() }

func (v *ContentBoxView) Update(ctx BuildContext, widget gui.Widget) {
	b := widget.(*gui.ContentBox)
	edges := InsetEdges(InsetAll)
	if v.insetEdges.HasValue() {
		edges = v.insetEdges.Value()
	}
	b.SetInsetEdges(edges)
	ctx.UpdateChild(b, v.child)
}

func (*ContentBoxView) Unmount(BuildContext, gui.Widget) {}
