package gui

import (
	"math"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/layout"
)

// Zoom scales one child subtree uniformly, including layout, drawing and input.
// Its own allocation and size hints are in parent-local DIP. Its child receives
// constraints and an allocation divided by Scale, and keeps ordinary local DIP.
// Nested Zooms compose. Painter.SetTransform remains local to each paint callback.
//
// Wrap a ScrollView to scale its bars as well as its content, or place Zoom
// inside a ScrollView to scale only the content. Scrollable children retain
// virtualization; viewport sizes, offsets, extents and reveal requests are
// converted at this boundary.
type Zoom struct {
	WidgetBase
	child            Widget
	scale            float32
	unscaledPopovers bool
	reveal           signal.Signal1[geometry.Rectangle]
	revealHandle     signal.Handle
}

// NewZoom creates a transparent single-child container at scale 1.
func NewZoom() *Zoom {
	z := &Zoom{}
	z.ConnectMount(z.connectReveal)
	z.ConnectUnmount(z.disconnectReveal)
	return z
}

func (z *Zoom) Child() Widget { return z.child }

func (z *Zoom) SetChild(child Widget) {
	if z.destroyed || z.child == child {
		return
	}
	z.disconnectReveal()
	old := z.child
	if old != nil {
		z.WidgetBase.RemoveChild(old)
	}
	if z.destroyed || z.child != old {
		return
	}
	z.child = child
	if child != nil {
		z.WidgetBase.AddChild(z, child)
	}
	if !z.destroyed {
		z.connectReveal()
		z.requestChildLayout(z, nil)
	}
}

// Scale returns the positive uniform scale; the zero value defaults to 1.
func (z *Zoom) Scale() float32 {
	if z.scale == 0 {
		return 1
	}
	return z.scale
}

// ScalePopovers reports whether this Zoom contributes its scale to popovers
// anchored in its child subtree. The default is true, including the zero value.
// Disabling it preserves outer UI zooms and does not change anchor positioning.
func (z *Zoom) ScalePopovers() bool { return !z.unscaledPopovers }

// SetScalePopovers controls associated menus, tooltips and other popovers.
// Disable it for document or canvas zooms whose floating UI should keep its size.
func (z *Zoom) SetScalePopovers(enabled bool) {
	if !z.destroyed && z.ScalePopovers() != enabled {
		z.unscaledPopovers = !enabled
		z.RequestLayout()
	}
}

// SetScale changes the layout scale. Nonpositive or non-finite values restore 1.
// It requests layout without changing child properties, system DPI or window size.
// It does not install shortcuts or recognize zoom gestures.
func (z *Zoom) SetScale(scale float32) {
	if z.destroyed {
		return
	}
	if scale <= 0 || math.IsNaN(float64(scale)) || math.IsInf(float64(scale), 0) {
		scale = 1
	}
	if z.Scale() != scale {
		z.scale = scale
		z.RequestLayout()
	}
}

func (z *Zoom) childCoordinateScale() float32 { return z.Scale() }

func (z *Zoom) liveChild() Widget {
	if z.child != nil && !z.child.base().destroyed && z.child.Parent() == z {
		return z.child
	}
	return nil
}

func scaleSize(size geometry.Size, scale float32) geometry.Size {
	return geometry.Size{Width: size.Width * scale, Height: size.Height * scale}
}

func unscaleSize(size geometry.Size, scale float32) geometry.Size {
	return geometry.Size{Width: size.Width / scale, Height: size.Height / scale}
}

func zoomConstraint(c layout.Constraint, scale float32) layout.Constraint {
	extent := func(v float32) float32 {
		if v >= layout.Inf {
			return layout.Inf
		}
		return min(layout.Inf, float32(float64(v)/float64(scale)))
	}
	return layout.Constraint{
		Min: geometry.Size{Width: extent(c.Min.Width), Height: extent(c.Min.Height)},
		Max: geometry.Size{Width: extent(c.Max.Width), Height: extent(c.Max.Height)},
	}
}

func (z *Zoom) Measure(c layout.Constraint) layout.Measurement {
	if z.destroyed || !z.Visible() {
		return layout.Measurement{}
	}
	c = z.layoutConstraint(c)
	scale := z.Scale()
	var m layout.Measurement
	if child := z.liveChild(); child != nil && child.Visible() {
		m = measureWidget(child, zoomConstraint(c, scale))
		if z.destroyed || child != z.liveChild() {
			return layout.Measurement{}
		}
		m.Size = scaleSize(m.Size, scale)
		m.Baseline *= scale
	}
	return m.Constrain(c)
}

func (z *Zoom) Arrange(rect geometry.Rectangle) {
	if z.destroyed {
		return
	}
	z.rect = rect
	child := z.liveChild()
	if child == nil || !child.Visible() {
		return
	}
	area := geometry.Rectangle{Size: unscaleSize(rect.Size, z.Scale())}
	measureWidget(child, layout.Tight(area.Size))
	if !z.destroyed && child == z.liveChild() {
		child.Arrange(area)
	}
}

func (z *Zoom) Paint(p Painter) { PaintWidgetStyle(p, z, "zoom") }

func (z *Zoom) Snapshot() WidgetInfo {
	info := z.WidgetBase.Snapshot()
	info.Role = RoleBox
	return info
}

// ConnectScrollIntoView forwards child-local requests in this container's DIP.
func (z *Zoom) ConnectScrollIntoView(fn func(geometry.Rectangle)) signal.Handle {
	return z.reveal.Connect(fn)
}

func (z *Zoom) connectReveal() {
	if z.revealHandle != nil || z.destroyed {
		return
	}
	child := z.liveChild()
	if requester, ok := child.(ScrollIntoViewRequester); ok {
		z.revealHandle = requester.ConnectScrollIntoView(func(rect geometry.Rectangle) {
			if !z.destroyed && child == z.liveChild() {
				s := float64(z.Scale())
				x, y := floorScrollCoordinate(float64(rect.X)*s), floorScrollCoordinate(float64(rect.Y)*s)
				width := ceilScrollCoordinate((float64(rect.X)+float64(rect.Width))*s - float64(x))
				height := ceilScrollCoordinate((float64(rect.Y)+float64(rect.Height))*s - float64(y))
				z.reveal.Emit(geometry.Rect(x, y, width, height))
			}
		})
	}
}

func (z *Zoom) disconnectReveal() {
	if z.revealHandle != nil {
		z.revealHandle.Disconnect()
		z.revealHandle = nil
	}
}

func (z *Zoom) layoutScrollCorrection() bool {
	if source, ok := z.liveChild().(interface{ layoutScrollCorrection() bool }); ok {
		return source.layoutScrollCorrection()
	}
	return false
}

func scaleRectangle(rect geometry.Rectangle, scale float32) geometry.Rectangle {
	return geometry.Rect(rect.X*scale, rect.Y*scale, rect.Width*scale, rect.Height*scale)
}

// A Zoom only adapts virtual scrolling when its current child supports it.
// Ordinary content must keep ScrollView's direction-aware measurement path.
func (z *Zoom) scrollingContent() scrollingContent {
	if child := z.liveChild(); child != nil {
		if content := scrollingWidget(child); content != nil {
			return zoomScrollingContent{z, child, content}
		}
	}
	return nil
}

type zoomScrollingContent struct {
	zoom    *Zoom
	child   Widget
	content scrollingContent
}

func (c zoomScrollingContent) ContentSize() geometry.Size {
	if c.zoom.destroyed || c.child != c.zoom.liveChild() {
		return geometry.Size{}
	}
	size, scale := c.content.ContentSize(), float64(c.zoom.Scale())
	return geometry.Size{Width: ceilScrollCoordinate(float64(size.Width) * scale), Height: ceilScrollCoordinate(float64(size.Height) * scale)}
}

func (c zoomScrollingContent) LayoutVisible(viewport geometry.Size, offset geometry.Point) {
	if c.zoom.destroyed || c.child != c.zoom.liveChild() {
		return
	}
	scale := c.zoom.Scale()
	// Round toward keeping trailing content reachable in representable DIP.
	// Page size only depends on allocation, never on the scrolling offset
	// (which would cause width-sensitive content to reflow while scrolling).
	s := float64(scale)
	page := geometry.Size{Width: ceilScrollCoordinate(float64(viewport.Width) / s), Height: ceilScrollCoordinate(float64(viewport.Height) / s)}
	position := geometry.Point{X: ceilScrollCoordinate(float64(offset.X) / s), Y: ceilScrollCoordinate(float64(offset.Y) / s)}
	c.content.LayoutVisible(page, position)
}

var _ Bin = (*Zoom)(nil)
