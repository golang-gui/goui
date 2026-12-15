package gui

import (
	"fmt"
	"image"
	"reflect"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/typography"
)

// PixelSnapMode is shared with the graphics Painter.
type PixelSnapMode = graphics.PixelSnapMode

const (
	PixelSnapAuto   = graphics.PixelSnapAuto
	PixelSnapNone   = graphics.PixelSnapNone
	PixelSnapPrefer = graphics.PixelSnapPrefer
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
	// Images may be retained across callbacks while their owner Painter is alive.
	NewImage(src image.Image) (graphics.Image, error)
	// PixelScale is the physical-pixels-per-DIP scale needed for raster content
	// under the current transform (including its maximum stretch and HiDPI).
	// A zero result means the effective scale is zero or non-finite.
	PixelScale() float32
	// SetClipRect replaces the explicit clip within the host and ClipMode
	// limits. rect is in Widget-local layout coordinates. Logical
	// intersections precede conservative rounding to intersecting physical
	// pixels; adjacent clips can share a boundary pixel. Path AA is preserved.
	SetClipRect(rect geometry.Rectangle)
	// IntersectClipRect narrows the current clip by a local layout rectangle.
	// Restore can return to the outer clip after nested drawing.
	IntersectClipRect(rect geometry.Rectangle)
	// SetTransform replaces the current Widget-local drawing transform. It
	// affects only the current Widget, not its descendants.
	SetTransform(matrix geometry.Transform)
	// SetPixelSnap selects automatic device-grid alignment for rectangular
	// primitives, axis-aligned lines, bitmap draws and text layout origins.
	// Auto inherits the backend's captured policy, None preserves geometry, and Prefer
	// requests supported alignment.
	// Captured custom requires Prefer; captured none suppresses every request.
	// This local setting does not control explicit SnapRect queries.
	// Each callback starts with Auto; Save and Restore include this setting.
	SetPixelSnap(mode PixelSnapMode)
	// SnapRect returns a Widget-local DIP rectangle using the same device-grid
	// alignment as FillRect. It includes Widget placement, the drawing
	// transform and device scale. The query is idempotent and independent of
	// SetPixelSnap. Compound shapes can use the result as common geometry.
	// Rectangle{Pos: point} queries an aligned point while retaining zero size.
	// Captured none and unsupported transforms return the original rectangle.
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
	// DrawTextLayout aligns the complete layout origin according to PixelSnap.
	// Internal glyph positions, layout metrics and font hinting are unchanged.
	DrawTextLayout(origin geometry.Point, layout typography.TextLayout)
	// DrawImage maps immutable pixels to rect. Auto aligns the origin only under
	// a pure translation when destination physical extents equal source pixels;
	// Prefer also requests alignment for supported positive uniform transforms.
	// The backend shares SnapRect's point alignment. Size, aspect ratio,
	// transform, clip and linear sampling are preserved. This policy does not
	// depend on animation state.
	DrawImage(rect geometry.Rectangle, img graphics.Image)
	// DrawBoxShadow draws in local DIP under the ordinary structural clip.
	// Reserve room inside the widget bounds for the shadow.
	DrawBoxShadow(rect geometry.Rectangle, radius geometry.CornerRadius, shadow graphics.BoxShadow)
}

// painter maps local drawing commands onto a surface. The caller supplies
// origins and clip limits for each callback.
type painter struct {
	targetOrigin geometry.Point     // logical Root origin in the actual target
	targetClip   geometry.Rectangle // optional actual-target clip
	base         graphics.Painter
	bounds       geometry.Rectangle
	state        painterState
	saves        []painterState
	callback     paintCallback

	appliedSnap  PixelSnapMode
	snapApplied  bool
	appliedClip  geometry.Rectangle
	appliedXform geometry.Transform
	clipApplied  bool
	xformApplied bool
}

type painterState struct {
	origin    geometry.Point
	scale     float32
	clip      geometry.Rectangle
	userXform geometry.Transform
	pixelSnap PixelSnapMode
}

type paintCallback struct {
	name      string
	paintType reflect.Type
	id        string
	saveDepth int
	clip      geometry.Rectangle // immutable limit for SetClipRect
}

func (c paintCallback) String() string {
	if c.paintType == nil {
		return c.name
	}
	if c.id != "" {
		return fmt.Sprintf("%s.Paint (id %q)", c.paintType, c.id)
	}
	return c.paintType.String() + ".Paint"
}

func newPainter(base graphics.Painter, bounds geometry.Rectangle) *painter {
	return &painter{
		base:     base,
		bounds:   bounds,
		state:    painterState{clip: bounds, userXform: geometry.Identity()},
		callback: paintCallback{clip: bounds},
	}
}

// drawIn isolates one synchronous drawing callback. Its caller supplies the
// origin, structural clip and diagnostic name.
func (p *painter) drawIn(name string, origin geometry.Point, clip geometry.Rectangle, draw func(Painter)) {
	p.drawScaledIn(paintCallback{name: name}, origin, 1, clip, draw)
}

func (p *painter) drawScaledIn(callback paintCallback, origin geometry.Point, scale float32, clip geometry.Rectangle, draw func(Painter)) {
	parent, caller := p.state, p.callback
	depth := len(p.saves)
	callback.saveDepth, callback.clip = depth, clip
	p.callback = callback
	p.state = painterState{origin: origin, scale: scale, clip: clip, userXform: geometry.Identity()}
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
			panic(fmt.Sprintf("gui: %s returned with %d unbalanced Painter.Save call(s)", callback, unbalanced))
		}
	}()
	p.applyState()
	draw(p)
}

func (p *painter) paintInBounds(name string, draw func(Painter), bounds geometry.Rectangle) {
	p.drawIn(name, geometry.Point{}, bounds, draw)
}

func (p *painter) Save() {
	if p.callback.name == "" && p.callback.paintType == nil {
		panic("gui: Painter.Save called outside a paint callback")
	}
	p.saves = append(p.saves, p.state)
}

func (p *painter) Restore() {
	if p.callback.name == "" && p.callback.paintType == nil {
		panic("gui: Painter.Restore called outside a paint callback")
	}
	if len(p.saves) <= p.callback.saveDepth {
		panic(fmt.Sprintf(
			"gui: Painter.Restore without matching Save in %s",
			p.callback,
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

func (p *painter) SetPixelSnap(mode PixelSnapMode) {
	p.state.pixelSnap = mode
	p.applyPixelSnap()
}

func (p *painter) applyPixelSnap() {
	mode := p.state.pixelSnap
	if p.snapApplied && p.appliedSnap == mode {
		return
	}
	p.base.SetPixelSnap(mode)
	p.appliedSnap, p.snapApplied = mode, true
}

func (p *painter) SetClipRect(rect geometry.Rectangle) {
	p.state.clip = p.callback.clip
	p.IntersectClipRect(rect)
}

func (p *painter) IntersectClipRect(rect geometry.Rectangle) {
	p.state.clip = intersectScaledRect(p.state.clip, p.state.origin, float64(p.localScale()), rect)
	p.applyClip()
}

func (p *painter) SetTransform(matrix geometry.Transform) {
	p.state.userXform = matrix
	p.applyTransform()
}

// fullTransform maps Widget-local coordinates through the Widget's own
// transform and then into window coordinates.
func (p *painter) fullTransform() geometry.Transform {
	transform := geometry.Translate(p.state.origin.X+p.targetOrigin.X, p.state.origin.Y+p.targetOrigin.Y)
	if scale := p.localScale(); scale != 1 {
		transform = transform.Scale(scale, scale)
	}
	return transform.Multiply(p.state.userXform)
}

func (p *painter) localScale() float32 {
	if p.state.scale == 0 {
		return 1
	}
	return p.state.scale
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
	if emptyRect(p.state.clip) {
		return false
	}
	if p.targetClip != (geometry.Rectangle{}) {
		clip := p.state.clip
		clip.X += p.targetOrigin.X
		clip.Y += p.targetOrigin.Y
		return !emptyRect(clip.Intersect(p.targetClip))
	}
	return true
}

func (p *painter) applyClip() {
	clip := p.state.clip
	// graphics.Painter uses the zero rectangle to disable native clipping. A
	// full-target GUI clip has the same native representation. An empty GUI
	// clip is also represented this way at the backend, but canDraw suppresses
	// every draw until a non-empty state is restored.
	if !p.canDraw() {
		clip = geometry.Rectangle{}
	} else if p.targetClip != (geometry.Rectangle{}) {
		clip.X += p.targetOrigin.X
		clip.Y += p.targetOrigin.Y
		clip = clip.Intersect(p.targetClip)
	} else if clip == p.bounds {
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
