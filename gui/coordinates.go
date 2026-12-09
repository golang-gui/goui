package gui

import "github.com/golang-gui/goui/core/geometry"

// widgetOrigin accumulates committed parent-local positions before projecting
// them to the public DIP geometry used by drawing, picking and snapshots.
type widgetOrigin struct {
	x, y float64
}

func (o widgetOrigin) child(pos geometry.Point) widgetOrigin {
	return widgetOrigin{x: o.x + float64(pos.X), y: o.y + float64(pos.Y)}
}

func (o widgetOrigin) point() geometry.Point {
	return geometry.Point{X: float32(o.x), Y: float32(o.y)}
}

func widgetParentOrigin(base *WidgetBase) widgetOrigin {
	parent := base.parentWidget
	if parent == nil {
		return widgetOrigin{}
	}
	return widgetParentOrigin(parent.base()).child(parent.Rect().Pos)
}

// intersectLocalRect translates before intersecting. Keeping each extent
// separate from a distant local origin preserves visible subpixel rectangles.
func intersectLocalRect(clip geometry.Rectangle, origin geometry.Point, rect geometry.Rectangle) geometry.Rectangle {
	x, y := float64(origin.X)+float64(rect.X), float64(origin.Y)+float64(rect.Y)
	left, top := max(float64(clip.X), x), max(float64(clip.Y), y)
	right := min(float64(clip.X)+float64(clip.Width), x+float64(rect.Width))
	bottom := min(float64(clip.Y)+float64(clip.Height), y+float64(rect.Height))
	if right <= left || bottom <= top {
		return geometry.Rectangle{}
	}
	return geometry.Rect(float32(left), float32(top), float32(right-left), float32(bottom-top))
}

func containsPointAt(rect geometry.Rectangle, x, y float64) bool {
	return x >= float64(rect.X) && y >= float64(rect.Y) &&
		x < float64(rect.X)+float64(rect.Width) &&
		y < float64(rect.Y)+float64(rect.Height)
}
