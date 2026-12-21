package gui

import (
	"math"
	"reflect"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/internal/diagnostic"
	"github.com/golang-gui/goui/platform/graphics/utils"
)

type paintTree struct {
	p           *painter
	offscreen   bool
	screenPaint uint64
}

func (t paintTree) draw(widget Widget, clip geometry.Rectangle) {
	var origin widgetOrigin
	if t.offscreen && widget != nil {
		// A standalone rendering starts at the root's own origin.
		pos := widget.Rect().Pos
		origin.x, origin.y = -float64(pos.X), -float64(pos.Y)
	} else if widget != nil {
		origin = widgetParentOrigin(widget.base())
	}
	t.paint(widget, origin, clip)
}

func (t paintTree) paint(widget Widget, origin widgetOrigin, clip geometry.Rectangle) {
	if emptyRect(clip) || !windowVisible(widget) {
		return
	}
	// Resolving a style may unmount or hide the widget.
	if !ensureWidgetStyle(widget) || !windowVisible(widget) {
		return
	}
	rect := widget.Rect()
	origin = origin.child(rect.Pos)
	selfClip, childClip := paintClips(widget, origin, rect.Size, clip, &t.p.paintTarget)
	if !emptyRect(selfClip) {
		if t.screenPaint != 0 {
			widget.base().lastScreenPaint = t.screenPaint
		}
		t.paintSelf(widget, origin, selfClip)
	}
	if emptyRect(childClip) {
		return
	}

	origin = origin.forChildren(widget)
	for _, child := range widget.base().children {
		t.paint(child, origin, childClip)
	}
}

// paintClips computes structural clips. Only test a widget's own paint
// eligibility when target is supplied. Ancestor queries only need the clip
// inherited by children, regardless of whether the parent itself paints.
func paintClips(widget Widget, origin widgetOrigin, size geometry.Size, clip geometry.Rectangle, target *paintTarget) (geometry.Rectangle, geometry.Rectangle) {
	if size.Width <= 0 || size.Height <= 0 {
		return geometry.Rectangle{}, geometry.Rectangle{}
	}
	self, children := clip, clip
	mode := widget.ClipMode() & ClipAll
	var allocated geometry.Rectangle
	if mode != ClipNone {
		allocated = intersectScaledRect(clip, origin.point(), origin.factor(), geometry.Rectangle{Size: size})
		if mode&ClipSelf != 0 {
			self = allocated
		}
		if mode&ClipChildren != 0 {
			children = allocated
			if v, ok := widget.(ChildrenClipper); ok && !emptyRect(children) {
				children = intersectChildrenClip(children, origin, v.ChildrenClipRect())
			}
		}
	}
	if target == nil || emptyRect(self) {
		return self, children
	}
	// An overlay can extend beyond the actual owner surface.
	visible := target.surfaceClip(self)
	if emptyRect(visible) {
		return geometry.Rectangle{}, children
	}
	if mode&ClipSelf == 0 {
		// PaintBounds always includes the allocation. Query it only when
		// the allocation itself misses the target. Keep the inherited clip.
		pos := origin.point().Add(target.targetOrigin)
		if !overlapsAllocation(pos, origin.factor(), size, visible) &&
			!mayPaintOverflow(widget.PaintBounds(), size, pos, origin.factor(), visible, target.deviceScale) {
			self = geometry.Rectangle{}
		}
	}
	return self, children
}

func intersectChildrenClip(clip geometry.Rectangle, origin widgetOrigin, rect geometry.Rectangle) geometry.Rectangle {
	for _, v := range [...]float32{rect.X, rect.Y, rect.Width, rect.Height} {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return geometry.Rectangle{}
		}
	}
	return intersectScaledRect(clip, origin.point(), origin.factor(), rect)
}

func overlapsAllocation(pos geometry.Point, scale float64, size geometry.Size, clip geometry.Rectangle) bool {
	x, y := float64(pos.X), float64(pos.Y)
	return x < float64(clip.X)+float64(clip.Width) && y < float64(clip.Y)+float64(clip.Height) &&
		x+float64(size.Width)*scale > float64(clip.X) && y+float64(size.Height)*scale > float64(clip.Y)
}

func mayPaintOverflow(bounds geometry.Rectangle, size geometry.Size, pos geometry.Point, scale float64, clip geometry.Rectangle, deviceScale float32) bool {
	// An invalid declaration cannot prove that the widget is invisible.
	if !(bounds.X <= 0 && bounds.Y <= 0 && bounds.X+bounds.Width >= size.Width && bounds.Y+bounds.Height >= size.Height) {
		return true
	}
	projected := bounds.Scale(float32(scale)).Translate(pos)
	return utils.MayAffectClip(projected, clip, deviceScale)
}

func (t paintTree) paintSelf(widget Widget, origin widgetOrigin, clip geometry.Rectangle) {
	if session := diagnostic.Current(); session != nil && session.WidgetsEnabled() {
		if stats := diagnosticWidgetFor(session, widget.base()); stats != nil {
			if t.offscreen {
				stats.OffscreenPaintCalls++
			} else {
				stats.PaintCalls++
			}
		}
	}
	// Format diagnostics only on a state error, including for overflow-capable
	// widgets that may receive Paint outside their allocation.
	callback := paintCallback{paintType: reflect.TypeOf(widget), id: widget.ID()}
	t.p.drawScaledIn(callback, origin.point(), float32(origin.factor()), clip, widget.Paint)
}
