package gui

import (
	"reflect"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/internal/diagnostic"
)

type paintTree struct {
	p         *painter
	offscreen bool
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
	selfClip, childClip := paintClips(widget, origin, rect.Size, clip)
	if !emptyRect(selfClip) {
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

// paintClips uses the same window-space intersections for traversal and IsDrawable.
func paintClips(widget Widget, origin widgetOrigin, size geometry.Size, clip geometry.Rectangle) (geometry.Rectangle, geometry.Rectangle) {
	if size.Width <= 0 || size.Height <= 0 {
		return geometry.Rectangle{}, geometry.Rectangle{}
	}
	selfClip, childClip := clip, clip
	if mode := widget.ClipMode(); mode != ClipNone {
		bounded := intersectScaledRect(clip, origin.point(), origin.factor(), geometry.Rectangle{Size: size})
		if mode&ClipSelf != 0 {
			selfClip = bounded
		}
		if mode&ClipChildren != 0 {
			childClip = bounded
			// Inset containers protect their reserved area as well as the outer edge.
			if v, ok := widget.(interface{ childClipRect() geometry.Rectangle }); ok {
				childClip = intersectScaledRect(childClip, origin.point(), origin.factor(), v.childClipRect())
			}
		}
	}
	return selfClip, childClip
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
