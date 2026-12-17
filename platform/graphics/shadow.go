package graphics

import (
	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/graphics/internal/boxshadow"
)

// BoxShadow describes an outer shadow for a rectangle or rounded rectangle.
// All values use the same local logical coordinate space as the rectangle.
// Draw the shadow before the source shape when the source should cover the
// portion of the softened mask that falls inside it.
type BoxShadow struct {
	Color        Color
	Offset       Point
	BlurRadius   float32
	SpreadRadius float32
}

// Bounds returns the shadow's local logical bounds, excluding the source
// shape. Transparent or invalid shadows and collapsed contours return an
// empty rectangle. Device transforms and raster coverage are applied later.
func (s BoxShadow) Bounds(rect Rectangle, radius geometry.CornerRadius) Rectangle {
	if !(s.Color.A > 0) {
		return Rectangle{}
	}
	shape, ok := boxshadow.Normalize(rect, radius, s.Offset, s.BlurRadius, s.SpreadRadius)
	if !ok {
		return Rectangle{}
	}
	return shape.Bounds()
}
