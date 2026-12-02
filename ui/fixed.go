package ui

import (
	"slices"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
)

// FixedItemDecl describes a child and its position in a Fixed. It is not a View
// and creates no wrapper widget. Visibility and size preferences belong to child.
type FixedItemDecl struct {
	child    View
	position geometry.Point
}

// FixedItemView is an alias for FixedItemDecl.
//
// Deprecated: Use FixedItemDecl instead.
type FixedItemView = FixedItemDecl

// FixedItem places child at (0, 0) until Position is specified.
func FixedItem(child View) *FixedItemDecl { return &FixedItemDecl{child: child} }

// Position sets the child's top-left position in Fixed-local DIP. Negative
// positions are allowed; the GUI setter normalizes non-finite components to zero.
func (v *FixedItemDecl) Position(x, y float32) *FixedItemDecl {
	v.position = geometry.Point{X: x, Y: y}
	return v
}

// FixedView reconciles gui.Fixed and its ordered child declarations.
type FixedView struct {
	ViewBase[FixedView]
	items []*FixedItemDecl
}

// Fixed positions children without using their bounds to determine its desired
// size. Use its size preferences or a parent allocation to give it space. Child
// views keep their natural sizes. Later declarations paint above earlier ones.
// Nil items and children building to nil are omitted. Reconciliation uses child
// IDs and concrete View types, or declaration position when un-IDed.
func Fixed(items ...*FixedItemDecl) *FixedView {
	v := &FixedView{items: slices.Clone(items)}
	v.Self = v
	return v
}

// Items replaces the child declarations. Omitted positions reset to (0, 0).
func (v *FixedView) Items(items ...*FixedItemDecl) *FixedView {
	v.items = slices.Clone(items)
	return v
}

func (v *FixedView) Mount(BuildContext) gui.Widget { return gui.NewFixed() }

func (v *FixedView) Update(ctx BuildContext, widget gui.Widget) {
	fixed := widget.(*gui.Fixed)
	children := make([]View, len(v.items))
	for i, item := range v.items {
		if item != nil {
			children[i] = item.child
		}
	}
	ctx.UpdateChildren(fixed, children, func(i int, child gui.Widget) {
		if child != nil {
			fixed.SetChildPosition(child, v.items[i].position)
		}
	})
}

func (v *FixedView) Unmount(BuildContext, gui.Widget) {}
