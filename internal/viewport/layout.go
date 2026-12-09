// Package viewport places scrolling content in its parent's local coordinates.
package viewport

import (
	"math"

	"github.com/golang-gui/goui/core/geometry"
)

type Child interface {
	Arrange(geometry.Rectangle)
}

// Layout belongs to the container allocating the moving children. Only live
// children with nonzero scroll offsets need their content origins retained.
type Layout struct {
	children map[Child]placement
}

type placement struct {
	origin, offset geometry.Point
}

func (l *Layout) viewportLayout() *Layout { return l }

// Of returns the layout of a scrolling container, if it has one.
func Of(owner any) *Layout {
	if v, ok := owner.(interface{ viewportLayout() *Layout }); ok {
		return v.viewportLayout()
	}
	return nil
}

// Arrange allocates bounds translated by the logical viewport offset. Publish
// before calling the child so a nested allocation or removal takes precedence.
func Arrange(l *Layout, child Child, bounds geometry.Rectangle, offset geometry.Point) {
	if offset == (geometry.Point{}) {
		delete(l.children, child)
	} else {
		if l.children == nil {
			l.children = make(map[Child]placement)
		}
		l.children[child] = placement{bounds.Pos, offset}
	}
	bounds.X -= offset.X
	bounds.Y -= offset.Y
	child.Arrange(bounds)
}

func Forget(owner any, child Child) {
	if l := Of(owner); l != nil {
		delete(l.children, child)
	}
}

// AlignedOffset returns the presentation offset in DIP at the given target
// resolution. Zero resolution preserves continuous logical coordinates.
func AlignedOffset(offset, scale float32) float64 {
	if scale <= 0 || math.IsNaN(float64(scale)) || math.IsInf(float64(scale), 0) {
		return float64(offset)
	}
	return math.Floor(float64(offset)*float64(scale)+.5) / float64(scale)
}

// Origin maps a committed allocation near the viewport before narrowing to
// float32. An independently positioned child follows its actual allocation.
func Origin(l *Layout, child Child, rect geometry.Rectangle, scale float32) (x, y float64) {
	x, y = float64(rect.X), float64(rect.Y)
	if l == nil {
		return
	}
	p, ok := l.children[child]
	if !ok {
		return
	}
	if p.offset.X != 0 && rect.X == p.origin.X-p.offset.X {
		x = float64(p.origin.X) - AlignedOffset(p.offset.X, scale)
	}
	if p.offset.Y != 0 && rect.Y == p.origin.Y-p.offset.Y {
		y = float64(p.origin.Y) - AlignedOffset(p.offset.Y, scale)
	}
	return
}
