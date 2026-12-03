package gui

import (
	"fmt"
	"image"
	"math"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/internal/diagnostic"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/typography"
)

// Painter is the widget-local drawing context supplied to Widget.Paint.
//
// A Painter is valid only during Widget.Paint, a DrawingArea draw function,
// or a Root.AfterPaint callback.
// Widgets draw themselves in local logical coordinates; the GUI traversal
// owns child painting and restores state before entering a child or sibling.
// A container may implement ChildPaintOffset() (offset, anchor geometry.Point)
// to align a shared child translation to device pixels. Both values are local
// DIP: offset is already included in child layout, and anchor is a stable point
// before that translation. Only child painting is corrected. Logical layout,
// input and semantic coordinates stay fractional and the container clip stays
// fixed. A scroll viewport anchors its trailing content edge so the final row
// remains visible; zero offset preserves its original raster placement.
type Painter interface {
	// Save pushes the current clip and transform. Every Save must be paired
	// with Restore before the current paint callback returns.
	Save()
	// Restore restores the state most recently pushed by Save. Restore panics
	// if it would cross the current paint callback boundary.
	Restore()
	// NewImage snapshots src into a resource owned by the current platform
	// Painter. The returned Image follows graphics.Image's lifecycle contract.
	NewImage(src image.Image) (graphics.Image, error)
	// PixelScale is the physical-pixels-per-DIP scale needed for raster content
	// under the current transform (including its maximum stretch and HiDPI).
	// A zero result means the scale is degenerate or non-finite.
	PixelScale() float32
	// SetClipRect replaces the current explicit clip within the Widget's
	// structural bounds. rect is in Widget-local layout coordinates. Logical
	// intersections precede conservative rounding to intersecting physical
	// pixels; adjacent clips can share a boundary pixel. Path AA is preserved.
	SetClipRect(rect geometry.Rectangle)
	// SetTransform replaces the current Widget-local drawing transform. It
	// affects only the current Widget, not its descendants.
	SetTransform(matrix geometry.Transform)
	// SnapRect returns a Widget-local rectangle aligned to the device pixel
	// grid, using the same rules as FillRect/FillRoundRect. Widget placement,
	// the current translation and HiDPI are included. Other user transforms
	// leave rect unchanged. It does not draw or change state; compound shapes
	// can use the returned rectangle as their common geometry.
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
	// DrawImage maps immutable pixels to rect. One-to-one physical-pixel images
	// under pure translation have their final origin aligned by the backend,
	// including Widget placement and HiDPI; size and structural clip stay intact.
	// Scaling and other user transforms retain their ordinary filtered geometry.
	DrawImage(rect geometry.Rectangle, img graphics.Image)
	// DrawBoxShadow draws in local DIP under the ordinary structural clip.
	// Reserve room inside the widget bounds for the shadow.
	DrawBoxShadow(rect geometry.Rectangle, radius geometry.CornerRadius, shadow graphics.BoxShadow)
}

// painter adapts a surface graphics.Painter to the local drawing context used
// by Widgets. There is one painter per frame traversal: widget scopes are
// represented by state, not by chains of delegating Painter objects.
type painter struct {
	base   graphics.Painter
	bounds geometry.Rectangle
	state  painterState
	saves  []painterState
	frames []painterFrame
	scale  float32

	appliedClip  geometry.Rectangle
	appliedXform geometry.Transform
	clipApplied  bool
	xformApplied bool
	offscreen    bool
}

type painterState struct {
	// scopeClip is the structural clip established by the Widget tree. A
	// Widget may replace its explicit clip within this boundary but cannot
	// widen it.
	scopeClip geometry.Rectangle
	clip      geometry.Rectangle
	// offset maps the current Widget's local origin to window coordinates.
	offset geometry.Point
	// userXform is the absolute transform set by the current Widget, expressed
	// in its local coordinates.
	userXform geometry.Transform
}

type painterFrame struct {
	widget    Widget
	saveDepth int
}

func newPainter(base graphics.Painter, bounds geometry.Rectangle, scale float32) *painter {
	return &painter{
		base:   base,
		scale:  scale,
		bounds: bounds,
		state: painterState{
			scopeClip: bounds,
			clip:      bounds,
			userXform: geometry.Identity(),
		},
	}
}

// paintWidget is the single GUI entry point for painting a Widget subtree.
// Each visible Widget paints itself first; its visible children are then
// painted in tree order with independent local drawing state.
func paintWidget(widget Widget, p *painter) {
	if widget == nil || !windowVisible(widget) {
		return
	}
	if !ensureWidgetStyle(widget) || !windowVisible(widget) {
		return
	}
	p.paintWidget(widget)
}

func (p *painter) paintWidget(widget Widget) {
	parentState := p.state
	offset, scopeClip := widgetClip(parentState.offset, parentState.scopeClip, widget.Rect())
	if emptyRect(scopeClip) {
		return
	}
	saveDepth := len(p.saves)
	p.frames = append(p.frames, painterFrame{widget: widget, saveDepth: saveDepth})
	p.state = painterState{
		scopeClip: scopeClip,
		clip:      scopeClip,
		offset:    offset,
		userXform: geometry.Identity(),
	}
	p.applyState()

	defer func() {
		// Every exit path, including a panic from Widget.Paint, restores the
		// parent before control reaches a sibling or the host.
		p.saves = p.saves[:saveDepth]
		p.state = parentState
		p.frames = p.frames[:len(p.frames)-1]
		p.applyState()
	}()

	p.paintSelf(widget, saveDepth)
	if scope, ok := widget.(interface {
		ChildPaintOffset() (geometry.Point, geometry.Point)
	}); ok {
		offset, anchor := scope.ChildPaintOffset()
		// Only the device-pixel phase matters. Reduce before snapping so
		// subtracting distant content edges cannot lose a fractional DIP.
		phase := func(v float32) float32 {
			if p.scale > 0 {
				return float32(math.Mod(float64(v)*float64(p.scale), 1) / float64(p.scale))
			}
			return v
		}
		anchor = geometry.Point{X: phase(anchor.X), Y: phase(anchor.Y)}
		before := p.base.SnapRect(geometry.Rectangle{Pos: anchor}).Pos
		after := p.base.SnapRect(geometry.Rectangle{Pos: geometry.Point{X: anchor.X + offset.X, Y: anchor.Y + offset.Y}}).Pos
		// SnapRect returns local DIP, whose subtraction can retain rounding
		// noise at fractional DPI. Recover the integral device displacement.
		aligned := func(v float32) float32 { return float32(math.Round(float64(v)*float64(p.scale))) / p.scale }
		dx, dy := aligned(after.X-before.X)-offset.X, aligned(after.Y-before.Y)-offset.Y
		if !math.IsNaN(float64(dx)) && !math.IsInf(float64(dx), 0) && !math.IsNaN(float64(dy)) && !math.IsInf(float64(dy), 0) {
			p.state.offset.X += dx
			p.state.offset.Y += dy
		}
	}

	// WidgetBase owns the canonical child slice. Reading it directly avoids a
	// defensive Children() copy for every Widget on every frame. Paint is
	// required not to mutate the tree.
	for _, child := range widget.base().children {
		paintWidget(child, p)
	}
}

func (p *painter) paintSelf(widget Widget, saveDepth int) {
	if session := diagnostic.Current(); session != nil && session.WidgetsEnabled() {
		if s := diagnosticWidgetFor(session, widget.base()); s != nil {
			if p.offscreen {
				s.OffscreenPaintCalls++
			} else {
				s.PaintCalls++
			}
		}
	}
	p.paintCall(widgetPaintName(widget), saveDepth, func() { widget.Paint(p) })
}

func (p *painter) paintAfter(fn func(Painter, geometry.Rectangle), bounds geometry.Rectangle) {
	p.paintInBounds("Root.AfterPaint", func(p Painter) { fn(p, bounds) }, bounds)
}

func (p *painter) paintInBounds(name string, fn func(Painter), bounds geometry.Rectangle) {
	state := p.state
	depth := len(p.saves)
	p.frames = append(p.frames, painterFrame{saveDepth: depth})
	p.state = painterState{scopeClip: bounds, clip: bounds, userXform: geometry.Identity()}
	p.applyState()
	defer func() {
		p.frames = p.frames[:len(p.frames)-1]
		p.state = state
		p.applyState()
	}()
	p.paintCall(name, depth, func() { fn(p) })
}

func (p *painter) paintCall(name string, saveDepth int, draw func()) {
	entryState := p.state
	defer func() {
		recovered := recover()
		unbalanced := len(p.saves) - saveDepth
		p.saves = p.saves[:saveDepth]
		p.state = entryState
		p.applyState()

		if recovered != nil {
			panic(recovered)
		}
		if unbalanced != 0 {
			panic(fmt.Sprintf(
				"gui: %s returned with %d unbalanced Painter.Save call(s)",
				name, unbalanced,
			))
		}
	}()

	draw()
}

func widgetPaintName(widget Widget) string {
	if widget == nil {
		return "Root.AfterPaint"
	}
	if id := widget.ID(); id != "" {
		return fmt.Sprintf("%T.Paint (id %q)", widget, id)
	}
	return fmt.Sprintf("%T.Paint", widget)
}

func (p *painter) Save() {
	if len(p.frames) == 0 {
		panic("gui: Painter.Save called outside a paint callback")
	}
	p.saves = append(p.saves, p.state)
}

func (p *painter) Restore() {
	if len(p.frames) == 0 {
		panic("gui: Painter.Restore called outside a paint callback")
	}
	frame := p.frames[len(p.frames)-1]
	if len(p.saves) <= frame.saveDepth {
		panic(fmt.Sprintf(
			"gui: Painter.Restore without matching Save in %s",
			widgetPaintName(frame.widget),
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
	result := float64(p.scale) * float64(p.state.userXform.MaxScale())
	if result <= 0 || result > math.MaxFloat32 || math.IsNaN(result) {
		return 0
	}
	return float32(result)
}

func (p *painter) SetClipRect(rect geometry.Rectangle) {
	// Clip rectangles are layout-space rectangles: translate the Widget-local
	// value to window coordinates, then restrict it to the immutable tree clip.
	p.state.clip = p.state.scopeClip.Intersect(rect.Translate(p.state.offset))
	p.applyClip()
}

func (p *painter) SetTransform(matrix geometry.Transform) {
	p.state.userXform = matrix
	p.applyTransform()
}

// fullTransform maps Widget-local coordinates through the Widget's own
// transform and then into window coordinates.
func (p *painter) fullTransform() geometry.Transform {
	return geometry.Translate(p.state.offset.X, p.state.offset.Y).Multiply(p.state.userXform)
}

func (p *painter) applyState() {
	p.applyClip()
	p.applyTransform()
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
	return !emptyRect(p.state.clip)
}

func (p *painter) applyClip() {
	clip := p.state.clip
	// graphics.Painter uses the zero rectangle to disable native clipping. A
	// full-target GUI clip has the same native representation. An empty GUI
	// clip is also represented this way at the backend, but canDraw suppresses
	// every draw until a non-empty state is restored.
	if emptyRect(clip) || clip == p.bounds {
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
