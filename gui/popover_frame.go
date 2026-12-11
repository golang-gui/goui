package gui

import (
	"math"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/style"
)

// Frame geometry is shared by all presentations. Content consumes numeric
// insets and hit results without inspecting shell colors or rounded geometry.
func frameContentInset(widget Widget, name string) float32 {
	s := ResolveWidgetStyle(widget, name, style.PartDefault, style.Normal)
	radius, _ := s.CornerRadius()
	border, _ := s.BorderWidth()
	return popoverSafeInset(radius.Max(), border)
}

func popoverSafeInset(radius, border float32) float32 {
	inset := normalizeLayoutValue(border)
	if radius > 0 {
		inset = max(inset, radius*(1-1/math.Sqrt2)+1)
	}
	return inset
}

func (p *popover) resolvedStyle() style.Style {
	name := p.styleName
	if name == "" {
		name = styleNamePopover
	}
	return ResolveWidgetStyle(p.Widget(), name, style.PartDefault, style.Normal)
}

// surfaceStyle changes effective geometry, never the application's style sheet.
func (p *popover) surfaceStyle() (style.Style, style.Style, graphics.BoxShadow) {
	s := p.resolvedStyle()
	radius, _ := s.CornerRadius()
	radius = radius.Normalize(p.bodyRect().Size)
	if !p.transparent {
		radius = geometry.CornerRadius{}
	}
	width, _ := s.BorderWidth()
	color, _ := s.BorderColor()
	border := style.Name("").CornerRadius(radius).BorderWidth(normalizeLayoutValue(width)).BorderColor(color).BorderSides(styledBorderSides(s)).Style
	var shadow graphics.BoxShadow
	if p.transparent && p.insets != (popoverInsets{}) {
		v, _ := s.Shadow()
		shadow = graphics.BoxShadow{Color: graphics.ColorOf(v.Color), Offset: v.Offset, BlurRadius: v.BlurRadius, SpreadRadius: v.SpreadRadius}
	}
	return s, border, shadow
}

func (p *popover) bodyRect() geometry.Rectangle {
	i := p.insets
	return geometry.Rect(i.left, i.top, max(0, p.width-i.left-i.right), max(0, p.height-i.top-i.bottom))
}

func roundedBodyContains(rect geometry.Rectangle, radius geometry.CornerRadius, point geometry.Point) bool {
	return radius.Contains(rect, point)
}

func (p *popover) toOwner(point geometry.Point) geometry.Point {
	return geometry.Point{X: point.X + p.requestedPosition.X, Y: point.Y + p.requestedPosition.Y}
}
func (p *popover) fromOwner(point geometry.Point) geometry.Point {
	return geometry.Point{X: point.X - p.requestedPosition.X, Y: point.Y - p.requestedPosition.Y}
}
func (p *popover) bodyInOwner() geometry.Rectangle {
	r := p.bodyRect()
	r.Pos = p.toOwner(r.Pos)
	return r
}
func (p *popover) containsBody(point geometry.Point) bool {
	_, border, _ := p.surfaceStyle()
	radius, _ := border.CornerRadius()
	return roundedBodyContains(p.bodyRect(), radius, p.fromOwner(point))
}
func (p *popover) adjacentAnchor(row Widget, overlap, topInset float32) geometry.Rectangle {
	body := p.bodyRect()
	origin := absOrigin(row)
	overlap = min(overlap, body.Width/2)
	return geometry.Rect(body.X-origin.X+overlap, -topInset, max(0, body.Width-2*overlap), row.Rect().Height)
}

type popoverFrame struct {
	background, border style.Style
	shadow             graphics.BoxShadow
	body, safe         geometry.Rectangle
}

func (p *popover) frameGeometry() popoverFrame {
	background, border, shadow := p.surfaceStyle()
	radius, _ := border.CornerRadius()
	width, _ := border.BorderWidth()
	body := p.bodyRect()
	inset := popoverSafeInset(radius.Max(), width)
	return popoverFrame{background: background, border: border, shadow: shadow, body: body,
		safe: geometry.Rect(body.X+inset, body.Y+inset, max(0, body.Width-2*inset), max(0, body.Height-2*inset))}
}
