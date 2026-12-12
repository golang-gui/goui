package gui

import (
	"math"

	"github.com/golang-gui/goui/core/geometry"
)

// MapSize maps size from one Widget's local layout coordinates to another's.
// Both sizes are in DIP. It includes ancestor Zooms and Root content scales;
// positions, device DPI and transforms set inside Paint do not participate.
// A Zoom's own scale applies to its children, not to its local coordinates.
//
// The widgets must belong to the same tree or to Roots associated with the same
// Surface. It uses current layout state without triggering layout or creating
// resources. Cross-Root mapping is available during Popover content measurement,
// once Show has established the owner and content scale; a hidden retained Root
// keeps its last scale. The destination need not have been arranged.
//
// MapSize returns a zero size and false for nil or destroyed widgets, unrelated
// coordinate spaces, or a non-finite scale or result. Call on the GUI thread,
// as with other Widget geometry queries.
func MapSize(from, to Widget, size geometry.Size) (geometry.Size, bool) {
	fromSpace, fromScale := widgetSizeSpace(from)
	toSpace, toScale := widgetSizeSpace(to)
	if fromSpace == (sizeMappingSpace{}) || fromSpace != toSpace {
		return geometry.Size{}, false
	}
	scale := fromScale / toScale
	mapped := geometry.Size{Width: float32(float64(size.Width) * scale), Height: float32(float64(size.Height) * scale)}
	if !(scale > 0) || math.IsInf(scale, 0) ||
		math.IsNaN(float64(mapped.Width)) || math.IsInf(float64(mapped.Width), 0) ||
		math.IsNaN(float64(mapped.Height)) || math.IsInf(float64(mapped.Height), 0) {
		return geometry.Size{}, false
	}
	return mapped, true
}

type sizeMappingSpace struct {
	root     Root
	detached *WidgetBase
}

func widgetSizeSpace(widget Widget) (sizeMappingSpace, float64) {
	scale := float64(1)
	for widget != nil {
		base := widget.base()
		if base.destroyed {
			return sizeMappingSpace{}, 0
		}
		if parent := widget.Parent(); parent != nil {
			scale *= (widgetOrigin{}).forChildren(parent).factor()
			widget = parent
			continue
		}
		root := widget.Root()
		if root == nil {
			return sizeMappingSpace{detached: base}, scale
		}
		if host, ok := root.(interface{ rootState() *rootBase }); ok && host.rootState().frameDestroyed {
			return sizeMappingSpace{}, 0
		}
		if host := surfaceCore(root); host != nil && host.destroyed {
			return sizeMappingSpace{}, 0
		}
		scale *= rootWidgetOrigin(root).factor()
		// Popover establishes this association before measuring hidden content.
		// Use the current host, rather than predicting the next Show from Anchor.
		if popup, ok := root.(*popover); ok {
			if popup.destroyed {
				return sizeMappingSpace{}, 0
			}
			if popup.owner != nil {
				root = popup.owner
				if owner := surfaceCore(popup.owner); owner != nil && owner.destroyed {
					return sizeMappingSpace{}, 0
				}
			}
		}
		return sizeMappingSpace{root: root}, scale
	}
	return sizeMappingSpace{}, 0
}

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
