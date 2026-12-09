package gui

import (
	"fmt"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/internal/diagnostic"
	"github.com/golang-gui/goui/internal/viewport"
)

type paintTree struct {
	p         *painter
	offscreen bool
}

func (t paintTree) draw(widget Widget, clip geometry.Rectangle) {
	space := paintSpace{clip: clip}
	if t.offscreen && widget != nil {
		// A standalone rendering starts at the root's own origin.
		pos := widget.Rect().Pos
		space.x, space.y = -float64(pos.X), -float64(pos.Y)
	}
	t.paint(widget, space, space, nil)
}

func (t paintTree) paint(widget Widget, logical, target paintSpace, parent *viewport.Layout) {
	if widget == nil || !windowVisible(widget) {
		return
	}
	// Resolving a style may unmount or hide the widget.
	if !ensureWidgetStyle(widget) || !windowVisible(widget) {
		return
	}
	rect := widget.Rect()
	logical = logical.child(float64(rect.X), float64(rect.Y), rect.Size)
	if emptyRect(logical.clip) {
		return
	}
	x, y := viewport.Origin(parent, widget, rect, t.p.scale)
	target = target.child(x, y, rect.Size)
	if emptyRect(target.clip) {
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
	t.p.drawIn(name, logical, target, widget.Paint)

	placements := viewport.Of(widget)
	for _, child := range widget.base().children {
		t.paint(child, logical, target, placements)
	}
}
