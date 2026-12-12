package gui

import (
	"fmt"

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
	if widget == nil || !windowVisible(widget) {
		return
	}
	// Resolving a style may unmount or hide the widget.
	if !ensureWidgetStyle(widget) || !windowVisible(widget) {
		return
	}
	rect := widget.Rect()
	origin = origin.child(rect.Pos)
	clip = intersectScaledRect(clip, origin.point(), origin.factor(), geometry.Rectangle{Size: rect.Size})
	if emptyRect(clip) {
		return
	}

	if session := diagnostic.Current(); session != nil && session.WidgetsEnabled() {
		if stats := diagnosticWidgetFor(session, widget.base()); stats != nil {
			if t.offscreen {
				stats.OffscreenPaintCalls++
			} else {
				stats.PaintCalls++
			}
		}
	}
	var name string
	if id := widget.ID(); id != "" {
		name = fmt.Sprintf("%T.Paint (id %q)", widget, id)
	} else {
		name = fmt.Sprintf("%T.Paint", widget)
	}
	t.p.drawScaledIn(name, origin.point(), float32(origin.factor()), clip, widget.Paint)

	origin = origin.forChildren(widget)
	for _, child := range widget.base().children {
		t.paint(child, origin, clip)
	}
}
