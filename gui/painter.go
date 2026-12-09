package gui

import (
	"fmt"
	"image"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/typography"
)

// Painter is the widget-local drawing context supplied to Widget.Paint.
//
// A Painter is valid only during Widget.Paint, a DrawingArea draw function,
// or a Root.AfterPaint callback.
// Widgets draw themselves in local logical coordinates; the GUI traversal
// owns child painting and restores state before entering a child or sibling.
type Painter interface {
	// Save pushes the current clip, transform and pixel snapping state.
	// Pair every Save with Restore before the current paint callback returns.
	Save()
	// Restore restores the state most recently pushed by Save. Restore panics
	// if it would cross the current paint callback boundary.
	Restore()
	// NewImage snapshots src into a resource owned by the current platform
	// Painter. The returned Image follows graphics.Image's lifecycle contract.
	// Images created in a DrawingArea draw function are local to that callback.
	NewImage(src image.Image) (graphics.Image, error)
	// PixelScale is the physical-pixels-per-DIP scale needed for raster content
	// under the current transform (including its maximum stretch and HiDPI).
	// A zero result means the effective scale is zero or non-finite.
	PixelScale() float32
	// SetClipRect replaces the current explicit clip within the Widget's
	// structural bounds. rect is in Widget-local layout coordinates. Logical
	// intersections precede conservative rounding to intersecting physical
	// pixels; adjacent clips can share a boundary pixel. Path AA is preserved.
	SetClipRect(rect geometry.Rectangle)
	// IntersectClipRect narrows the current clip by a local layout rectangle.
	// Restore can return to the outer clip after nested drawing.
	IntersectClipRect(rect geometry.Rectangle)
	// SetTransform replaces the current Widget-local drawing transform. It
	// affects only the current Widget, not its descendants.
	SetTransform(matrix geometry.Transform)
	// SetPixelSnap controls automatic device-grid alignment for rectangular
	// primitives, axis-aligned lines and one-to-one bitmaps. Each paint
	// callback starts with it enabled. Save and Restore include this setting.
	SetPixelSnap(enabled bool)
	// SnapRect returns a Widget-local DIP rectangle using the same device-grid
	// alignment as FillRect. It includes Widget placement, the drawing
	// transform and device scale. The query is idempotent and independent of
	// SetPixelSnap. Compound shapes can use the result as common geometry.
	SnapRect(rect geometry.Rectangle) geometry.Rectangle
	FillRect(rect geometry.Rectangle, brush graphics.Brush)
	FillRoundRect(rect geometry.Rectangle, radius float32, brush graphics.Brush)
	FillEllipse(center geometry.Point, xRadius, yRadius float32, brush graphics.Brush)
	FillPath(path graphics.Path, brush graphics.Brush)
	// ClearPath erases existing pixels under the filled path, including content
	// underneath this Widget. It respects the current transform and structural
	// clip; it does not establish a clip for subsequent drawing.
	ClearPath(path graphics.Path)
	DrawLine(p0, p1 geometry.Point, strokeWidth float32, brush graphics.Brush)
	DrawRect(rect geometry.Rectangle, strokeWidth float32, brush graphics.Brush)
	DrawRoundRect(rect geometry.Rectangle, radius, strokeWidth float32, brush graphics.Brush)
	DrawEllipse(center geometry.Point, xRadius, yRadius, strokeWidth float32, brush graphics.Brush)
	DrawPath(path graphics.Path, strokeWidth float32, brush graphics.Brush)
	DrawTextLayout(origin geometry.Point, layout typography.TextLayout)
	// DrawImage maps immutable pixels to rect. With pixel snapping enabled,
	// a one-to-one bitmap under a translation or positive uniform scale has
	// its origin aligned by the backend.
	DrawImage(rect geometry.Rectangle, img graphics.Image)
	// DrawBoxShadow draws in local DIP under the ordinary structural clip.
	// Reserve room inside the widget bounds for the shadow.
	DrawBoxShadow(rect geometry.Rectangle, radius geometry.CornerRadius, shadow graphics.BoxShadow)
}

// painter maps local drawing commands onto a surface. The caller supplies
// origins and clip limits for each callback.
type painter struct {
	base     graphics.Painter
	bounds   geometry.Rectangle
	state    painterState
	saves    []painterState
	callback paintCallback
	scale    float32

	appliedSnapDisabled bool
	appliedClip         geometry.Rectangle
	appliedXform        geometry.Transform
	clipApplied         bool
	xformApplied        bool
}

type painterState struct {
	// The caller supplies layout and drawing origins with their clip limits.
	logical, target paintSpace
	// userXform is the transform supplied in callback-local coordinates.
	userXform         geometry.Transform
	pixelSnapDisabled bool
}

type paintCallback struct {
	name                    string
	saveDepth               int
	logicalClip, targetClip geometry.Rectangle // immutable limits for SetClipRect
}

// Accumulate origins in float64 so an offscreen content origin and a distant
// child can cancel before converting viewport-local coordinates to float32.
type paintSpace struct {
	x, y float64
	clip geometry.Rectangle
}

func (s paintSpace) intersect(r geometry.Rectangle) geometry.Rectangle {
	x, y := s.x+float64(r.X), s.y+float64(r.Y)
	left, top := max(float64(s.clip.X), x), max(float64(s.clip.Y), y)
	right := min(float64(s.clip.X)+float64(s.clip.Width), x+float64(r.Width))
	bottom := min(float64(s.clip.Y)+float64(s.clip.Height), y+float64(r.Height))
	if right <= left || bottom <= top {
		return geometry.Rectangle{}
	}
	return geometry.Rect(float32(left), float32(top), float32(right-left), float32(bottom-top))
}

func (s paintSpace) child(x, y float64, size geometry.Size) paintSpace {
	s.x += x
	s.y += y
	s.clip = s.intersect(geometry.Rectangle{Size: size})
	return s
}

func newPainter(base graphics.Painter, bounds geometry.Rectangle, scale float32) *painter {
	space := paintSpace{clip: bounds}
	return &painter{
		base:     base,
		scale:    scale,
		bounds:   bounds,
		state:    painterState{logical: space, target: space, userXform: geometry.Identity()},
		callback: paintCallback{logicalClip: bounds, targetClip: bounds},
	}
}

// drawIn isolates one synchronous drawing callback. Its caller supplies the
// coordinate spaces, structural clips and diagnostic name.
func (p *painter) drawIn(name string, logical, target paintSpace, draw func(Painter)) {
	parent, caller := p.state, p.callback
	depth := len(p.saves)
	p.callback = paintCallback{name: name, saveDepth: depth, logicalClip: logical.clip, targetClip: target.clip}
	p.state = painterState{logical: logical, target: target, userXform: geometry.Identity()}
	defer func() {
		failure := recover()
		unbalanced := len(p.saves) - depth
		p.saves = p.saves[:depth]
		p.state, p.callback = parent, caller
		p.applyState()
		if failure != nil {
			panic(failure)
		}
		if unbalanced != 0 {
			panic(fmt.Sprintf("gui: %s returned with %d unbalanced Painter.Save call(s)", name, unbalanced))
		}
	}()
	p.applyState()
	draw(p)
}

func (p *painter) paintInBounds(name string, draw func(Painter), bounds geometry.Rectangle) {
	space := paintSpace{clip: bounds}
	p.drawIn(name, space, space, draw)
}

func (p *painter) Save() {
	if p.callback.name == "" {
		panic("gui: Painter.Save called outside a paint callback")
	}
	p.saves = append(p.saves, p.state)
}

func (p *painter) Restore() {
	if p.callback.name == "" {
		panic("gui: Painter.Restore called outside a paint callback")
	}
	if len(p.saves) <= p.callback.saveDepth {
		panic(fmt.Sprintf(
			"gui: Painter.Restore without matching Save in %s",
			p.callback.name,
		))
	}
	last := len(p.saves) - 1
	p.state = p.saves[last]
	p.saves = p.saves[:last]
	p.applyState()
}

func (p *painter) NewImage(src image.Image) (graphics.Image, error) {
	return p.base.NewImage(src)
}

func (p *painter) SnapRect(rect geometry.Rectangle) geometry.Rectangle {
	return p.base.SnapRect(rect)
}

func (p *painter) PixelScale() float32 {
	return p.base.PixelScale()
}

func (p *painter) SetPixelSnap(enabled bool) {
	p.state.pixelSnapDisabled = !enabled
	p.applyPixelSnap()
}

func (p *painter) applyPixelSnap() {
	disabled := p.state.pixelSnapDisabled
	if p.appliedSnapDisabled == disabled {
		return
	}
	p.base.SetPixelSnap(!disabled)
	p.appliedSnapDisabled = disabled
}

func (p *painter) SetClipRect(rect geometry.Rectangle) {
	p.state.logical.clip = p.callback.logicalClip
	p.state.target.clip = p.callback.targetClip
	p.IntersectClipRect(rect)
}

func (p *painter) IntersectClipRect(rect geometry.Rectangle) {
	p.state.logical.clip = p.state.logical.intersect(rect)
	p.state.target.clip = p.state.target.intersect(rect)
	p.applyClip()
}

func (p *painter) SetTransform(matrix geometry.Transform) {
	p.state.userXform = matrix
	p.applyTransform()
}

// fullTransform maps Widget-local coordinates through the Widget's own
// transform and then into window coordinates.
func (p *painter) fullTransform() geometry.Transform {
	return geometry.Translate(float32(p.state.target.x), float32(p.state.target.y)).Multiply(p.state.userXform)
}

func (p *painter) applyState() {
	p.applyClip()
	p.applyTransform()
	p.applyPixelSnap()
}

func (p *painter) applyTransform() {
	transform := p.fullTransform()
	if p.xformApplied && p.appliedXform == transform {
		return
	}
	p.base.SetTransform(transform)
	p.appliedXform = transform
	p.xformApplied = true
}

// Draw methods pass Widget-local coordinates through unchanged. The effective
// transform applies their window offset in the platform Painter.

func (p *painter) FillRect(rect geometry.Rectangle, brush graphics.Brush) {
	if p.canDraw() {
		p.base.FillRect(rect, brush)
	}
}

func (p *painter) FillRoundRect(rect geometry.Rectangle, radius float32, brush graphics.Brush) {
	if p.canDraw() {
		p.base.FillRoundRect(rect, radius, brush)
	}
}

func (p *painter) FillEllipse(center geometry.Point, xRadius, yRadius float32, brush graphics.Brush) {
	if p.canDraw() {
		p.base.FillEllipse(center, xRadius, yRadius, brush)
	}
}

func (p *painter) FillPath(path graphics.Path, brush graphics.Brush) {
	if p.canDraw() {
		p.base.FillPath(path, brush)
	}
}

func (p *painter) ClearPath(path graphics.Path) {
	if p.canDraw() {
		p.base.ClearPath(path)
	}
}

func (p *painter) DrawLine(p0, p1 geometry.Point, strokeWidth float32, brush graphics.Brush) {
	if p.canDraw() {
		p.base.DrawLine(p0, p1, strokeWidth, brush)
	}
}

func (p *painter) DrawRect(rect geometry.Rectangle, strokeWidth float32, brush graphics.Brush) {
	if p.canDraw() {
		p.base.DrawRect(rect, strokeWidth, brush)
	}
}

func (p *painter) DrawRoundRect(rect geometry.Rectangle, radius, strokeWidth float32, brush graphics.Brush) {
	if p.canDraw() {
		p.base.DrawRoundRect(rect, radius, strokeWidth, brush)
	}
}

func (p *painter) DrawEllipse(center geometry.Point, xRadius, yRadius, strokeWidth float32, brush graphics.Brush) {
	if p.canDraw() {
		p.base.DrawEllipse(center, xRadius, yRadius, strokeWidth, brush)
	}
}

func (p *painter) DrawPath(path graphics.Path, strokeWidth float32, brush graphics.Brush) {
	if p.canDraw() {
		p.base.DrawPath(path, strokeWidth, brush)
	}
}

func (p *painter) DrawTextLayout(origin geometry.Point, layout typography.TextLayout) {
	if p.canDraw() {
		p.base.DrawTextLayout(origin, layout)
	}
}

func (p *painter) DrawImage(rect geometry.Rectangle, img graphics.Image) {
	if p.canDraw() {
		p.base.DrawImage(rect, img)
	}
}

func (p *painter) canDraw() bool {
	return !emptyRect(p.state.logical.clip) && !emptyRect(p.state.target.clip)
}

func (p *painter) applyClip() {
	clip := p.state.target.clip
	// graphics.Painter uses the zero rectangle to disable native clipping. A
	// full-target GUI clip has the same native representation. An empty GUI
	// clip is also represented this way at the backend, but canDraw suppresses
	// every draw until a non-empty state is restored.
	if !p.canDraw() || clip == p.bounds {
		clip = geometry.Rectangle{}
	}
	if p.clipApplied && p.appliedClip == clip {
		return
	}
	p.base.SetClipRect(clip)
	p.appliedClip = clip
	p.clipApplied = true
}

func emptyRect(rect geometry.Rectangle) bool {
	return rect.Width <= 0 || rect.Height <= 0
}

func (p *painter) DrawBoxShadow(rect geometry.Rectangle, radius geometry.CornerRadius, shadow graphics.BoxShadow) {
	if p.canDraw() {
		p.base.DrawBoxShadow(rect, radius, shadow)
	}
}
