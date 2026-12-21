package gui

import (
	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/layout"
)

// InsetEdges selects the physical edges constrained by the system safe area
// and the remaining edge obstruction from the input panel.
// Zero applies no additional insetting. The value is independent of text direction.
type InsetEdges uint8

const InsetNone InsetEdges = 0

const (
	InsetLeft InsetEdges = 1 << iota
	InsetTop
	InsetRight
	InsetBottom
	InsetAll = InsetLeft | InsetTop | InsetRight | InsetBottom
)

// ContentBox places one child within the selected safe-area edges using its
// actual allocated position. It keeps its full bounds for its own decoration.
// Nested boxes do not inset the same edge twice when already inside the area.
// Measure reports natural content size without position-dependent insets or a
// text baseline. Arrange fits content into the space allocated by the parent;
// use a page or a filled layout slot when the content needs the remaining space.
type ContentBox struct {
	WidgetBase
	child      Widget
	insetEdges InsetEdges
}

func (*ContentBox) ClipMode() ClipMode { return ClipChildren }

// NewContentBox creates a transparent single-child container with InsetAll.
// Hosts and ordinary containers never apply this placement policy implicitly.
func NewContentBox() *ContentBox {
	return &ContentBox{insetEdges: InsetAll}
}

// ChildrenClipRect confines descendants to the content allocated after insetting.
func (b *ContentBox) ChildrenClipRect() geometry.Rectangle {
	if child := b.liveChild(); child != nil {
		return child.Rect()
	}
	return geometry.Rectangle{}
}

func (b *ContentBox) Child() Widget { return b.child }

func (b *ContentBox) SetChild(child Widget) {
	if b.destroyed || b.child == child {
		return
	}
	old := b.child
	if old != nil {
		b.WidgetBase.RemoveChild(old)
	}
	if b.destroyed || b.child != old {
		return
	}
	b.child = child
	if child != nil {
		b.WidgetBase.AddChild(b, child)
	}
	if !b.destroyed {
		b.requestChildLayout(b, nil)
	}
}

func (b *ContentBox) InsetEdges() InsetEdges { return b.insetEdges }

// SetInsetEdges selects the physical edges to inset. Unknown bits are removed.
func (b *ContentBox) SetInsetEdges(edges InsetEdges) {
	if b.destroyed {
		return
	}
	edges &= InsetAll
	if b.insetEdges != edges {
		b.insetEdges = edges
		b.RequestLayout()
	}
}

func (b *ContentBox) liveChild() Widget {
	if b.child != nil && !b.child.base().destroyed && b.child.Parent() == b {
		return b.child
	}
	return nil
}

func (b *ContentBox) Measure(c layout.Constraint) layout.Measurement {
	if b.destroyed || !b.Visible() {
		return layout.Measurement{}
	}
	c = b.layoutConstraint(c)
	var size geometry.Size
	if child := b.liveChild(); child != nil && child.Visible() {
		size = measureWidget(child, c).Size
		if b.destroyed {
			return layout.Measurement{}
		}
		if child != b.liveChild() {
			size = geometry.Size{}
		}
	}
	return layout.Measured(c.Clamp(size))
}

func (b *ContentBox) Arrange(rect geometry.Rectangle) {
	if b.destroyed {
		return
	}
	b.rect = rect
	child := b.liveChild()
	if child == nil || !child.Visible() {
		return
	}
	root := b.Root()
	area := geometry.Rect(0, 0, max(0, rect.Width), max(0, rect.Height))
	if host, ok := root.(interface{ rootState() *rootBase }); ok && b.insetEdges != InsetNone {
		state := host.rootState()
		if !state.frameDestroyed && state.safeAreaValid {
			origin := widgetCoordinates(b)
			safe := geometry.Rectangle{Pos: origin.localPoint(state.safeArea.Pos), Size: unscaleSize(state.safeArea.Size, float32(origin.factor()))}
			area = contentBoxArea(geometry.Rectangle{Size: rect.Size}, safe, b.insetEdges)
		}
	}
	m := measureWidget(child, layout.Tight(area.Size))
	if b.destroyed || child != b.liveChild() || b.Root() != root {
		return
	}
	child.Arrange(geometry.Rectangle{Pos: area.Pos, Size: m.Size})
}

// contentBoxArea clamps each selected edge separately. Empty intersections keep
// their position at the box boundary rather than jumping to the Root origin.
func contentBoxArea(rect, safe geometry.Rectangle, edges InsetEdges) geometry.Rectangle {
	w, h := max(0, rect.Width), max(0, rect.Height)
	x0, y0, x1, y1 := float32(0), float32(0), w, h
	if edges&InsetLeft != 0 {
		x0 = min(max(safe.X-rect.X, 0), w)
	}
	if edges&InsetTop != 0 {
		y0 = min(max(safe.Y-rect.Y, 0), h)
	}
	if edges&InsetRight != 0 {
		x1 = min(max(safe.X+safe.Width-rect.X, 0), w)
	}
	if edges&InsetBottom != 0 {
		y1 = min(max(safe.Y+safe.Height-rect.Y, 0), h)
	}
	return geometry.Rect(x0, y0, x1-x0, y1-y0)
}

func (b *ContentBox) Paint(p Painter) { PaintWidgetStyle(p, b, "content-box") }

func (b *ContentBox) Snapshot() WidgetInfo {
	info := b.WidgetBase.Snapshot()
	info.Role = RoleBox
	return info
}

var _ Bin = (*ContentBox)(nil)
