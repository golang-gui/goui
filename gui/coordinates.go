package gui

import "github.com/golang-gui/goui/core/geometry"

// widgetOrigin accumulates committed placement and positive uniform child
// scales before projecting to the DIP geometry used by all tree consumers.
type widgetOrigin struct {
	x, y  float64
	scale float64 // zero is the identity, including a zero-value root
}

func (o widgetOrigin) factor() float64 {
	if o.scale == 0 {
		return 1
	}
	return o.scale
}

func (o widgetOrigin) child(pos geometry.Point) widgetOrigin {
	s := o.factor()
	return widgetOrigin{x: o.x + float64(pos.X)*s, y: o.y + float64(pos.Y)*s, scale: o.scale}
}

func (o widgetOrigin) forChildren(widget Widget) widgetOrigin {
	if scaled, ok := widget.(interface{ childCoordinateScale() float32 }); ok {
		o.scale = o.factor() * float64(scaled.childCoordinateScale())
	}
	return o
}

func (o widgetOrigin) point() geometry.Point {
	return geometry.Point{X: float32(o.x), Y: float32(o.y)}
}

func (o widgetOrigin) rect(rect geometry.Rectangle) geometry.Rectangle {
	return geometry.Rectangle{Pos: o.child(rect.Pos).point(), Size: scaleSize(rect.Size, float32(o.factor()))}
}

func (o widgetOrigin) localPoint(point geometry.Point) geometry.Point {
	// Match the projected origin used by drawing and snapshots.
	origin := o.point()
	return geometry.Point{X: float32((float64(point.X) - float64(origin.X)) / o.factor()), Y: float32((float64(point.Y) - float64(origin.Y)) / o.factor())}
}

func widgetCoordinates(widget Widget) widgetOrigin {
	return widgetParentOrigin(widget.base()).child(widget.Rect().Pos)
}

func widgetParentOrigin(base *WidgetBase) widgetOrigin {
	parent := base.parentWidget
	if parent == nil {
		return rootWidgetOrigin(base.parentRoot)
	}
	return widgetCoordinates(parent).forChildren(parent)
}

// A host's content scale is separate from its native DIP and device scale.
func rootWidgetOrigin(root Root) widgetOrigin {
	if host, ok := root.(interface{ rootState() *rootBase }); ok {
		return widgetOrigin{scale: float64(host.rootState().contentScale)}
	}
	return widgetOrigin{}
}

func anchorPopoverScale(anchor Widget) float32 {
	if anchor == nil {
		return 1
	}
	scale := rootWidgetOrigin(anchor.Root()).factor()
	for parent := anchor.Parent(); parent != nil; parent = parent.Parent() {
		if zoom, ok := parent.(*Zoom); ok && zoom.ScalePopovers() {
			scale *= float64(zoom.Scale())
		}
	}
	return float32(scale)
}

// Transform before intersecting. Keeping each extent separate from a distant
// local origin preserves visible subpixel rectangles.
func intersectScaledRect(clip geometry.Rectangle, origin geometry.Point, scale float64, rect geometry.Rectangle) geometry.Rectangle {
	x, y := float64(origin.X)+float64(rect.X)*scale, float64(origin.Y)+float64(rect.Y)*scale
	left, top := max(float64(clip.X), x), max(float64(clip.Y), y)
	right := min(float64(clip.X)+float64(clip.Width), x+float64(rect.Width)*scale)
	bottom := min(float64(clip.Y)+float64(clip.Height), y+float64(rect.Height)*scale)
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
