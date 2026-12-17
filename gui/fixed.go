package gui

import (
	"math"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/layout"
)

// Fixed places children at explicit container-local DIP positions. Its desired
// size depends only on its own size preferences and the parent's constraints,
// never on child bounds. Under loose constraints its default desired size is
// zero; give it size preferences or let its parent allocate space.
//
// Children are measured unbounded and keep their natural sizes, including their
// own MinSize/MaxSize preferences. MainWeight does not affect their allocation.
// NewFixed clips child painting to its bounds. Overflow never enlarges the
// container or a surrounding ScrollView's range. Fixed has no implicit padding,
// background, baseline or keyboard policy. Painting, picking, focus and snapshots
// use the ordinary child tree; later children paint above earlier children.
type Fixed struct {
	WidgetBase
	positions map[Widget]geometry.Point
}

func (*Fixed) ClipMode() ClipMode { return ClipChildren }

func NewFixed() *Fixed {
	return new(Fixed)
}

// AddChild appends a child at (0, 0). Adding an existing direct child preserves
// its position and stacking order. Re-adding a removed or reparented child starts
// at (0, 0) without changing its size preferences.
func (f *Fixed) AddChild(child Widget) {
	if f.destroyed || child == nil || child.Parent() == f {
		return
	}
	delete(f.positions, child)
	f.WidgetBase.AddChild(f, child)
}

// RemoveChild detaches a child without destroying it and discards its position.
func (f *Fixed) RemoveChild(child Widget) {
	delete(f.positions, child)
	f.WidgetBase.RemoveChild(child)
}

// ChildPosition returns the position of a live direct child. Hidden children
// retain their position; absent or destroyed children return false.
func (f *Fixed) ChildPosition(child Widget) (geometry.Point, bool) {
	if f.destroyed || child == nil || child.base().destroyed || child.Parent() != f {
		return geometry.Point{}, false
	}
	return f.positions[child], true
}

// SetChildPosition moves a live direct child without changing size preferences,
// tree order, mounting or focus. Negative positions are allowed; non-finite
// components become zero. Calls for unattached or destroyed children are ignored.
// A changed position requests ordinary layout, painting and semantic updates.
func (f *Fixed) SetChildPosition(child Widget, position geometry.Point) {
	current, ok := f.ChildPosition(child)
	if !ok {
		return
	}
	for _, component := range []*float32{&position.X, &position.Y} {
		if math.IsNaN(float64(*component)) || math.IsInf(float64(*component), 0) {
			*component = 0
		}
	}
	if current == position {
		return
	}
	if position == (geometry.Point{}) {
		delete(f.positions, child)
	} else {
		if f.positions == nil {
			f.positions = make(map[Widget]geometry.Point)
		}
		f.positions[child] = position
	}
	f.RequestLayout()
}

func (f *Fixed) Measure(c layout.Constraint) layout.Measurement {
	f.prunePositions()
	if f.destroyed || !f.Visible() {
		return layout.Measurement{}
	}
	return layout.Measurement{}.Constrain(f.layoutConstraint(c))
}

func (f *Fixed) Arrange(rect geometry.Rectangle) {
	f.rect = rect
	f.prunePositions()
	if f.destroyed || !f.Visible() {
		return
	}
	for _, child := range f.Children() {
		if _, attached := f.ChildPosition(child); !attached || !child.Visible() {
			continue
		}
		measured := measureWidget(child, layout.Unbounded())
		position, attached := f.ChildPosition(child)
		if attached && f.Visible() && child.Visible() {
			child.Arrange(geometry.Rectangle{Pos: position, Size: measured.Size})
		}
	}
}

func (f *Fixed) Snapshot() WidgetInfo {
	info := f.WidgetBase.Snapshot()
	info.Role = RoleBox
	return info
}

// Normal reparenting can bypass RemoveChild. The canonical tree remains the
// authority; discard metadata for detached children at the next layout pass.
func (f *Fixed) prunePositions() {
	for child := range f.positions {
		if _, attached := f.ChildPosition(child); !attached {
			delete(f.positions, child)
		}
	}
}

var _ Container = (*Fixed)(nil)
