package gui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/common"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/graphics/software"
	"github.com/golang-gui/goui/platform/typography"
	"github.com/golang-gui/goui/style"
)

func TestPainterUsesWidgetLocalCoordinates(t *testing.T) {
	backend := new(recordingPainterBackend)
	bounds := geometry.Rect(0, 0, 200, 100)
	widget := newPainterTestWidget(func(p Painter) {
		p.SetClipRect(geometry.Rect(4, 6, 20, 10))
		p.FillRect(geometry.Rect(1, 2, 3, 4), graphics.RGB(1, 2, 3))
	})
	widget.Arrange(geometry.Rect(10, 5, 100, 80))

	paintWidget(widget, newPainter(backend, bounds))

	if len(backend.fills) != 1 {
		t.Fatalf("expected one fill, got %d", len(backend.fills))
	}
	fill := backend.fills[0]
	if fill.rect != geometry.Rect(1, 2, 3, 4) {
		t.Fatalf("draw coordinates must remain Widget-local, got %+v", fill.rect)
	}
	if fill.clip != geometry.Rect(14, 11, 20, 10) {
		t.Fatalf("unexpected translated clip: %+v", fill.clip)
	}
	if fill.transform != geometry.Translate(10, 5) {
		t.Fatalf("unexpected Widget transform: %+v", fill.transform)
	}
	if backend.clip != (geometry.Rectangle{}) {
		t.Fatalf("subtree exit must restore the full target clip, got %+v", backend.clip)
	}
	if backend.transform != geometry.Identity() {
		t.Fatalf("subtree exit must restore the identity transform, got %+v", backend.transform)
	}
}

func TestPainterAutomaticallyPaintsChildrenInTreeOrder(t *testing.T) {
	backend := new(recordingPainterBackend)
	bounds := geometry.Rect(0, 0, 200, 100)
	parent := newPainterTestWidget(fillAt(1))
	first := newPainterTestWidget(fillAt(2))
	hidden := newPainterTestWidget(fillAt(3))
	last := newPainterTestWidget(fillAt(4))
	parent.Arrange(bounds)
	first.Arrange(geometry.Rect(0, 0, 20, 20))
	hidden.Arrange(geometry.Rect(20, 0, 20, 20))
	last.Arrange(geometry.Rect(40, 0, 20, 20))
	hidden.SetVisible(false)
	parent.AddChild(first)
	parent.AddChild(hidden)
	parent.AddChild(last)

	paintWidget(parent, newPainter(backend, bounds))

	if parent.paints != 1 || first.paints != 1 || hidden.paints != 0 || last.paints != 1 {
		t.Fatalf("unexpected paint counts: parent=%d first=%d hidden=%d last=%d",
			parent.paints, first.paints, hidden.paints, last.paints)
	}
	if len(backend.fills) != 3 {
		t.Fatalf("expected three visible fills, got %d", len(backend.fills))
	}
	for i, wantX := range []float32{1, 2, 4} {
		if backend.fills[i].rect.X != wantX {
			t.Fatalf("fill %d has X=%v, want %v", i, backend.fills[i].rect.X, wantX)
		}
	}
}

func TestWidgetBaseDefaultPaintStillTraversesChildren(t *testing.T) {
	backend := new(recordingPainterBackend)
	bounds := geometry.Rect(0, 0, 100, 100)
	parent := new(painterTestContainer)
	child := newPainterTestWidget(fillAt(7))
	parent.Arrange(bounds)
	child.Arrange(geometry.Rect(5, 6, 20, 20))
	parent.AddChild(child)

	paintWidget(parent, newPainter(backend, bounds))

	if child.paints != 1 || len(backend.fills) != 1 {
		t.Fatalf("WidgetBase.Paint should be a no-op without suppressing descendants: paints=%d fills=%d",
			child.paints, len(backend.fills))
	}
}

func TestPainterRestoresParentStateBeforePaintingChild(t *testing.T) {
	backend := new(recordingPainterBackend)
	bounds := geometry.Rect(0, 0, 200, 100)
	parent := newPainterTestWidget(func(p Painter) {
		p.SetClipRect(geometry.Rect(1, 1, 5, 5))
		p.SetTransform(geometry.Scale(2, 2))
	})
	child := newPainterTestWidget(func(p Painter) {
		p.FillRect(geometry.Rect(0, 0, 30, 20), graphics.RGB(1, 2, 3))
	})
	child.mode = ClipSelf
	parent.Arrange(geometry.Rect(5, 5, 100, 80))
	child.Arrange(geometry.Rect(20, 10, 30, 20))
	parent.AddChild(child)

	paintWidget(parent, newPainter(backend, bounds))

	if len(backend.fills) != 1 {
		t.Fatalf("expected child fill, got %d", len(backend.fills))
	}
	fill := backend.fills[0]
	if fill.clip != geometry.Rect(25, 15, 30, 20) {
		t.Fatalf("parent explicit clip leaked to child: %+v", fill.clip)
	}
	if fill.transform != geometry.Translate(25, 15) {
		t.Fatalf("parent transform leaked to child: %+v", fill.transform)
	}
}

func TestPainterStructuralViewportClipDoesNotMoveWithContent(t *testing.T) {
	backend := new(recordingPainterBackend)
	bounds := geometry.Rect(0, 0, 200, 200)
	root := newPainterTestWidget(nil)
	viewport := newPainterTestWidget(nil)
	content := newPainterTestWidget(func(p Painter) {
		p.FillRect(geometry.Rect(0, 0, 100, 300), graphics.RGB(1, 2, 3))
	})
	viewport.mode = ClipChildren
	root.Arrange(bounds)
	viewport.Arrange(geometry.Rect(20, 20, 100, 100))
	content.Arrange(geometry.Rect(0, -50, 100, 300))
	root.AddChild(viewport)
	viewport.AddChild(content)

	paintWidget(root, newPainter(backend, bounds))

	if len(backend.fills) != 1 {
		t.Fatalf("expected one fill, got %d", len(backend.fills))
	}
	fill := backend.fills[0]
	if fill.clip != geometry.Rect(20, 20, 100, 100) {
		t.Fatalf("viewport clip moved with content: %+v", fill.clip)
	}
	if fill.transform != geometry.Translate(20, -30) {
		t.Fatalf("unexpected scrolled content transform: %+v", fill.transform)
	}
}

// 先求完整逻辑交集；各层分别扩大到像素会让本已分离的子项重新变成可绘制。
func TestPainterKeepsFractionalIntersectionsUntilBackend(t *testing.T) {
	backend := new(recordingPainterBackend)
	parent := newPainterTestWidget(nil)
	child := newPainterTestWidget(func(p Painter) {
		p.SetClipRect(geometry.Rect(.75, 0, 5, 8))
		p.FillRect(geometry.Rect(0, 0, 20, 20), graphics.RGB(255, 0, 0))
	})
	outside := newPainterTestWidget(fillAt(2))
	parent.mode = ClipChildren
	child.mode = ClipSelf
	outside.mode = ClipSelf
	parent.Arrange(geometry.Rect(10.25, 20.25, 10.5, 10.5))
	child.Arrange(geometry.Rect(-.5, .5, 11.5, 11.5))
	outside.Arrange(geometry.Rect(10.625, 0, .125, 1))
	parent.AddChild(child)
	parent.AddChild(outside)

	paintWidget(parent, newPainter(backend, geometry.Rect(0, 0, 100, 100)))
	if len(backend.fills) != 1 || outside.paints != 0 {
		t.Fatalf("逻辑分离的子项不应绘制：fills=%d outside=%d", len(backend.fills), outside.paints)
	}
	if got, want := backend.fills[0].clip, geometry.Rect(10.5, 20.75, 5, 8); got != want {
		t.Fatalf("后端应接收未取整的最终交集：%v，预期%v", got, want)
	}
}

func TestPainterSuppressesEmptyClipAndCanSetAnotherClip(t *testing.T) {
	backend := new(recordingPainterBackend)
	bounds := geometry.Rect(0, 0, 100, 100)
	widget := newPainterTestWidget(func(p Painter) {
		p.SetClipRect(geometry.Rect(200, 200, 10, 10))
		p.FillRect(bounds, graphics.RGB(1, 2, 3))

		// SetClipRect replaces the explicit clip within this Widget's structural
		// boundary; an empty preceding clip does not make later clips empty.
		p.SetClipRect(geometry.Rect(10, 10, 20, 20))
		p.FillRect(bounds, graphics.RGB(4, 5, 6))
	})
	widget.Arrange(bounds)

	paintWidget(widget, newPainter(backend, bounds))

	if len(backend.fills) != 1 {
		t.Fatalf("expected drawing to resume with a non-empty clip, got %d fills", len(backend.fills))
	}
	if backend.fills[0].clip != geometry.Rect(10, 10, 20, 20) {
		t.Fatalf("unexpected replacement clip: %+v", backend.fills[0].clip)
	}
}

func TestPainterSaveRestoreRestoresClipAndTransform(t *testing.T) {
	backend := new(recordingPainterBackend)
	bounds := geometry.Rect(0, 0, 100, 100)
	widget := newPainterTestWidget(func(p Painter) {
		p.FillRect(geometry.Rect(1, 0, 1, 1), graphics.RGB(1, 2, 3))
		p.Save()
		p.SetClipRect(geometry.Rect(2, 3, 10, 11))
		p.FillRect(geometry.Rect(2, 0, 1, 1), graphics.RGB(1, 2, 3))
		p.Save()
		p.SetTransform(geometry.Scale(2, 3))
		p.FillRect(geometry.Rect(3, 0, 1, 1), graphics.RGB(1, 2, 3))
		p.Restore()
		p.FillRect(geometry.Rect(4, 0, 1, 1), graphics.RGB(1, 2, 3))
		p.Restore()
		p.FillRect(geometry.Rect(5, 0, 1, 1), graphics.RGB(1, 2, 3))
	})
	widget.mode = ClipSelf
	widget.Arrange(geometry.Rect(10, 5, 80, 70))

	paintWidget(widget, newPainter(backend, bounds))

	if len(backend.fills) != 5 {
		t.Fatalf("expected five fills, got %d", len(backend.fills))
	}
	defaultClip := geometry.Rect(10, 5, 80, 70)
	defaultTransform := geometry.Translate(10, 5)
	if backend.fills[0].clip != defaultClip || backend.fills[0].transform != defaultTransform {
		t.Fatalf("unexpected initial state: %+v", backend.fills[0])
	}
	narrowClip := geometry.Rect(12, 8, 10, 11)
	if backend.fills[1].clip != narrowClip || backend.fills[1].transform != defaultTransform {
		t.Fatalf("unexpected outer saved state: %+v", backend.fills[1])
	}
	wantTransform := defaultTransform.Multiply(geometry.Scale(2, 3))
	if backend.fills[2].clip != narrowClip || backend.fills[2].transform != wantTransform {
		t.Fatalf("unexpected nested saved state: %+v", backend.fills[2])
	}
	if backend.fills[3].clip != narrowClip || backend.fills[3].transform != defaultTransform {
		t.Fatalf("inner Restore did not restore the outer state: %+v", backend.fills[3])
	}
	if backend.fills[4].clip != defaultClip || backend.fills[4].transform != defaultTransform {
		t.Fatalf("outer Restore did not restore initial state: %+v", backend.fills[4])
	}
}

func TestPainterRejectsRestoreAcrossWidgetBoundary(t *testing.T) {
	backend := new(recordingPainterBackend)
	bounds := geometry.Rect(0, 0, 100, 100)
	widget := newPainterTestWidget(func(p Painter) { p.Restore() })
	widget.SetID("broken")
	widget.Arrange(bounds)

	message := recoverMessage(func() {
		paintWidget(widget, newPainter(backend, bounds))
	})
	if !strings.Contains(message, "without matching Save") || !strings.Contains(message, `id "broken"`) {
		t.Fatalf("unexpected panic: %q", message)
	}
	if backend.clip != (geometry.Rectangle{}) || backend.transform != geometry.Identity() {
		t.Fatalf("failed Paint must restore backend state: clip=%+v transform=%+v", backend.clip, backend.transform)
	}
}

func TestPainterReportsUnbalancedSaveAndRestoresState(t *testing.T) {
	backend := new(recordingPainterBackend)
	bounds := geometry.Rect(0, 0, 100, 100)
	p := newPainter(backend, bounds)
	broken := newPainterTestWidget(func(p Painter) {
		p.Save()
		p.SetClipRect(geometry.Rect(1, 2, 3, 4))
	})
	broken.SetID("broken")
	broken.Arrange(bounds)

	message := recoverMessage(func() { paintWidget(broken, p) })
	if !strings.Contains(message, "1 unbalanced Painter.Save") || !strings.Contains(message, `id "broken"`) {
		t.Fatalf("unexpected panic: %q", message)
	}

	healthy := newPainterTestWidget(func(p Painter) {
		p.FillRect(bounds, graphics.RGB(1, 2, 3))
	})
	healthy.Arrange(bounds)
	paintWidget(healthy, p)
	if len(backend.fills) != 1 || backend.fills[0].clip != (geometry.Rectangle{}) {
		t.Fatalf("painter was not reusable after an unbalanced Save: %+v", backend.fills)
	}
}

func TestPainterRestoresStateAfterWidgetPanic(t *testing.T) {
	backend := new(recordingPainterBackend)
	bounds := geometry.Rect(0, 0, 100, 100)
	p := newPainter(backend, bounds)
	broken := newPainterTestWidget(func(p Painter) {
		p.Save()
		p.SetClipRect(geometry.Rect(1, 2, 3, 4))
		p.SetTransform(geometry.Scale(2, 2))
		panic("paint failed")
	})
	broken.Arrange(bounds)

	message := recoverMessage(func() { paintWidget(broken, p) })
	if message != "paint failed" {
		t.Fatalf("original Paint panic was not preserved: %q", message)
	}
	if backend.clip != (geometry.Rectangle{}) || backend.transform != geometry.Identity() {
		t.Fatalf("panic did not restore backend state: clip=%+v transform=%+v", backend.clip, backend.transform)
	}

	healthy := newPainterTestWidget(fillAt(9))
	healthy.Arrange(bounds)
	paintWidget(healthy, p)
	if len(backend.fills) != 1 || backend.fills[0].rect.X != 9 {
		t.Fatalf("painter was not reusable after panic: %+v", backend.fills)
	}
}

func recoverMessage(fn func()) (message string) {
	defer func() {
		if value := recover(); value != nil {
			message = fmt.Sprint(value)
		}
	}()
	fn()
	return ""
}

func fillAt(x float32) func(Painter) {
	return func(p Painter) {
		p.FillRect(geometry.Rect(x, 0, 1, 1), graphics.RGB(1, 2, 3))
	}
}

func paintWidget(widget Widget, p *painter) {
	tree := paintTree{p: p}
	tree.draw(widget, p.bounds)
}

type painterTestWidget struct {
	WidgetBase
	mode     ClipMode
	overflow geometry.Insets
	queries  int
	paint    func(Painter)
	paints   int
}

func (w *painterTestWidget) PaintBounds() geometry.Rectangle {
	w.queries++
	r := w.WidgetBase.PaintBounds()
	d := w.overflow
	return r.Insets(-d.Left, -d.Top, -d.Right, -d.Bottom)
}

func (w *painterTestWidget) ClipMode() ClipMode { return w.mode }

// 动态改变裁剪的控件需要通知宿主重画，原有后代可能已绘制在分配之外。
func (w *painterTestWidget) changeClip(mode ClipMode) {
	mode &= ClipAll
	if mode == w.mode {
		return
	}
	w.mode = mode
	if root := w.Root(); root != nil {
		_ = root.RequestPaint()
	}
}

type painterTestContainer struct {
	WidgetBase
}

func (w *painterTestContainer) AddChild(child Widget) {
	w.WidgetBase.AddChild(w, child)
}

func newPainterTestWidget(paint func(Painter)) *painterTestWidget {
	return &painterTestWidget{paint: paint}
}

func (w *painterTestWidget) AddChild(child Widget) {
	w.WidgetBase.AddChild(w, child)
}

func (w *painterTestWidget) Paint(p Painter) {
	w.paints++
	if w.paint != nil {
		w.paint(p)
	}
}

type recordedFill struct {
	rect      geometry.Rectangle
	clip      geometry.Rectangle
	transform geometry.Transform
}

type recordingPainterBackend struct {
	scale             float32
	pixelSnapDisabled bool
	pixelSnapMode     PixelSnapMode
	clip              geometry.Rectangle
	transform         geometry.Transform
	fills             []recordedFill
	shadows           []recordedShadow
	images            []recordedImage
}

func (p *recordingPainterBackend) Name() string                                     { return "recording" }
func (p *recordingPainterBackend) SnapRect(r geometry.Rectangle) geometry.Rectangle { return r }
func (p *recordingPainterBackend) Destroy()                                         {}
func (p *recordingPainterBackend) RenderImage(int, int, float32, func()) (image.Image, error) {
	return nil, fmt.Errorf("recording painter does not rasterize")
}
func (p *recordingPainterBackend) NewImage(src image.Image) (graphics.Image, error) {
	return newTestNativeImage(src), nil
}
func (p *recordingPainterBackend) Begin(width, height, scale float32) {
	p.scale = scale
	p.transform = geometry.Identity()
	p.pixelSnapDisabled = false
}
func (p *recordingPainterBackend) SetPixelSnap(mode PixelSnapMode) {
	p.pixelSnapMode = mode
	p.pixelSnapDisabled = mode == PixelSnapNone || mode == PixelSnapAuto && common.GetPixelSnapMode() != common.PixelSnapAuto
}
func (p *recordingPainterBackend) PixelScale() float32 {
	return p.scale * p.transform.MaxScale()
}
func (p *recordingPainterBackend) End() {}
func (p *recordingPainterBackend) SetClipRect(rect graphics.Rectangle) {
	p.clip = rect
}
func (p *recordingPainterBackend) Clear(color graphics.Color) {}
func (p *recordingPainterBackend) DrawBoxShadow(rect graphics.Rectangle, radius geometry.CornerRadius, shadow graphics.BoxShadow) {
	p.shadows = append(p.shadows, recordedShadow{rect, radius, shadow, p.clip, p.transform})
}
func (p *recordingPainterBackend) FillRect(rect graphics.Rectangle, brush graphics.Brush) {
	p.fills = append(p.fills, recordedFill{rect: rect, clip: p.clip, transform: p.transform})
}
func (p *recordingPainterBackend) FillRoundRect(rect graphics.Rectangle, radius float32, brush graphics.Brush) {
}
func (p *recordingPainterBackend) FillEllipse(center graphics.Point, xRadius, yRadius float32, brush graphics.Brush) {
}
func (p *recordingPainterBackend) FillPath(path graphics.Path, brush graphics.Brush) {}
func (p *recordingPainterBackend) DrawLine(p0, p1 graphics.Point, strokeWidth float32, brush graphics.Brush) {
}
func (p *recordingPainterBackend) DrawRect(rect graphics.Rectangle, strokeWidth float32, brush graphics.Brush) {
}
func (p *recordingPainterBackend) DrawRoundRect(rect graphics.Rectangle, radius, strokeWidth float32, brush graphics.Brush) {
}
func (p *recordingPainterBackend) DrawEllipse(center graphics.Point, xRadius, yRadius, strokeWidth float32, brush graphics.Brush) {
}
func (p *recordingPainterBackend) DrawPath(path graphics.Path, strokeWidth float32, brush graphics.Brush) {
}
func (p *recordingPainterBackend) DrawTextLayout(origin graphics.Point, layout typography.TextLayout) {
}
func (p *recordingPainterBackend) DrawImage(rect graphics.Rectangle, img graphics.Image) {
	p.images = append(p.images, recordedImage{rect, img, p.pixelSnapMode})
}

type recordedImage struct {
	rect          geometry.Rectangle
	image         graphics.Image
	pixelSnapMode PixelSnapMode
}

func (p *recordingPainterBackend) SetTransform(matrix geometry.Transform) {
	p.transform = matrix
}

type recordedShadow struct {
	rect      geometry.Rectangle
	radius    geometry.CornerRadius
	shadow    graphics.BoxShadow
	clip      geometry.Rectangle
	transform geometry.Transform
}

func TestPainterBoxShadowUsesLocalStateAndSuppressesEmptyClip(t *testing.T) {
	backend := new(recordingPainterBackend)
	shadow := graphics.BoxShadow{Color: graphics.RGB(10, 20, 30), Offset: geometry.Point{Y: 2}, BlurRadius: 6, SpreadRadius: 1}
	widget := newPainterTestWidget(func(p Painter) {
		p.DrawBoxShadow(geometry.Rect(4, 5, 20, 10), geometry.UniformCornerRadius(3), shadow)
		p.SetClipRect(geometry.Rect(200, 200, 1, 1))
		p.DrawBoxShadow(geometry.Rect(4, 5, 20, 10), geometry.UniformCornerRadius(3), shadow)
	})
	widget.mode = ClipSelf
	widget.Arrange(geometry.Rect(10, 15, 80, 60))
	paintWidget(widget, newPainter(backend, geometry.Rect(0, 0, 200, 200)))
	if len(backend.shadows) != 1 {
		t.Fatalf("shadow count=%d", len(backend.shadows))
	}
	got := backend.shadows[0]
	if got.rect != geometry.Rect(4, 5, 20, 10) || got.radius != geometry.UniformCornerRadius(3) || got.shadow != shadow || got.clip != geometry.Rect(10, 15, 80, 60) || got.transform != geometry.Translate(10, 15) {
		t.Fatalf("shadow state: %+v", got)
	}
}

func (p *recordingPainterBackend) ClearPath(path graphics.Path) {}

// 像素对齐随保存栈恢复，每个绘制回调重新从进程默认值开始，首次设置也不得被缓存跳过。
func TestPainterPixelSnapState(t *testing.T) {
	backend := &recordingPainterBackend{scale: 1.25, pixelSnapMode: PixelSnapPrefer}
	bounds := geometry.Rect(0, 0, 40, 40)
	p := newPainter(backend, bounds)
	check := func(want PixelSnapMode) {
		t.Helper()
		if backend.pixelSnapMode != want {
			t.Fatalf("模式=%v，预期%v", backend.pixelSnapMode, want)
		}
	}
	parent := newPainterTestWidget(func(draw Painter) {
		check(PixelSnapAuto)
		draw.Save()
		draw.SetPixelSnap(PixelSnapNone)
		draw.Save()
		draw.SetPixelSnap(PixelSnapPrefer)
		check(PixelSnapPrefer)
		draw.Restore()
		check(PixelSnapNone)
		draw.Restore()
		check(PixelSnapAuto)
		draw.SetPixelSnap(PixelSnapPrefer)
		draw.SetPixelSnap(PixelSnapAuto)
		check(PixelSnapAuto)
		draw.SetPixelSnap(PixelSnapNone)
	})
	parent.Arrange(bounds)
	for range 2 {
		child := newPainterTestWidget(func(draw Painter) { check(PixelSnapAuto); draw.SetPixelSnap(PixelSnapPrefer) })
		child.Arrange(geometry.Rect(2, 2, 30, 30))
		parent.AddChild(child)
	}
	paintWidget(parent, p)
	p.paintInBounds("AfterPaint", func(Painter) { check(PixelSnapAuto) }, bounds)
	check(PixelSnapAuto)
}

func TestPainterSnapRectTracksWidgetScope(t *testing.T) {
	// 使用真实 Software Painter，验证 GUI 局部坐标到后端像素网格的完整边界。
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, transform := range []geometry.Transform{
			geometry.Identity(), geometry.Translate(.25, -.5),
			geometry.Rotate(90), geometry.Scale(1.2, .8),
			{A11: 1, A12: .2, A22: 1},
		} {
			t.Run(fmt.Sprintf("scale=%g/transform=%v", scale, transform), func(t *testing.T) {
				backend, err := software.NewPainter(&widgetRenderSurface{})
				if err != nil {
					t.Fatal(err)
				}
				defer backend.Destroy()
				backend.Begin(120*scale, 100*scale, scale)
				defer backend.End()
				for _, r := range []geometry.Rectangle{geometry.Rect(.3, .7, 36.2, 20.4), {Pos: geometry.Point{X: .3, Y: .7}}} {
					want := r
					if transform.A11 == 1 && transform.A22 == 1 && transform.A12 == 0 && transform.A21 == 0 {
						// 父 (4.25,8.5) + 子 (10.25,4.5) + 子自身的用户平移。
						edge := func(v, offset float32) float32 {
							return float32(math.Floor(float64((v+offset)*scale)+.5))/scale - offset
						}
						x, y := float32(14.5)+transform.TX, float32(13)+transform.TY
						left, top := edge(r.X, x), edge(r.Y, y)
						want = geometry.Rect(left, top, edge(r.X+r.Width, x)-left, edge(r.Y+r.Height, y)-top)
					}
					painted := false
					child := newPainterTestWidget(func(p Painter) {
						painted = true
						p.SetTransform(transform)
						check := func() {
							t.Helper()
							got := p.SnapRect(r)
							delta := []float32{got.X - want.X, got.Y - want.Y, got.Width - want.Width, got.Height - want.Height}
							if p.SnapRect(got) != got || slices.ContainsFunc(delta, func(v float32) bool { return math.Abs(float64(v)) > 1e-5 }) {
								t.Fatalf("局部对齐/幂等错误：got=%v want=%v", got, want)
							}
						}
						check()
						p.Save()
						p.SetPixelSnap(graphics.PixelSnapNone)
						scaleBefore := p.PixelScale()
						p.SetClipRect(geometry.Rect(1000, 1000, 1, 1))
						check() // 空 clip 不应改变纯几何查询或变换。
						p.SetTransform(geometry.Rotate(15))
						if p.SnapRect(r) != r {
							t.Fatal("用户旋转被量化")
						}
						p.Restore()
						check()
						if p.PixelScale() != scaleBefore {
							t.Fatal("对齐开关或裁剪改变了栅格比例")
						}
					})
					parent := newPainterTestWidget(nil)
					parent.Arrange(geometry.Rect(4.25, 8.5, 100, 80))
					child.Arrange(geometry.Rect(10.25, 4.5, 64, 48))
					parent.AddChild(child)
					paintWidget(parent, newPainter(backend, geometry.Rect(0, 0, 120, 100)))
					if !painted {
						t.Fatal("没有经过实际控件绘制作用域")
					}
				}
			})
		}
	}
}

// --- 绘制可见性与绘制请求 ---

func TestDrawableMatchesStructuralPaintWithoutContainerTypes(t *testing.T) {
	w := testWindowWithSurface(&window{surfaceBase: surfaceBase{rootBase: rootBase{width: 80, height: 80, painter: &recordingPainterBackend{}}}})
	root := &painterTestContainer{}
	viewport := newPainterTestWidget(nil)
	content := &painterTestContainer{}
	inside, partial, outside := newPainterTestWidget(nil), newPainterTestWidget(nil), newPainterTestWidget(nil)
	escape := newPainterTestWidget(nil)
	viewport.mode = ClipChildren
	outside.mode = ClipAll
	inside.mode = ClipSelf
	partial.mode = ClipSelf
	root.AddChild(viewport)
	viewport.AddChild(content)
	content.AddChild(inside)
	content.AddChild(partial)
	content.AddChild(outside)
	outside.AddChild(escape)
	w.SetWidget(root)
	t.Cleanup(func() { w.SetWidget(nil) })
	root.Arrange(geometry.Rect(0, 0, 80, 80))
	viewport.Arrange(geometry.Rect(10, 5, 50, 40))
	content.Arrange(geometry.Rect(0, -100, 50, 300))
	inside.Arrange(geometry.Rect(0, 110, 20, 20))
	partial.Arrange(geometry.Rect(0, 130, 20, 20))
	outside.Arrange(geometry.Rect(0, 140, 20, 20))
	escape.Arrange(geometry.Rect(0, -130, 20, 20))
	if IsDrawable(inside) {
		t.Fatal("未准备宿主绘制区域时报告可绘制")
	}
	w.drawFrame(root, style.Style{})
	for _, tc := range []struct {
		name string
		w    *painterTestWidget
		want bool
	}{{"完全可见", inside, true}, {"部分可见", partial, true}, {"完全裁出", outside, false}, {"不能逃出父裁剪", escape, false}} {
		if IsDrawable(tc.w) != tc.want || (tc.w.paints > 0) != tc.want {
			t.Fatalf("%s：查询=%v Paint次数=%d", tc.name, IsDrawable(tc.w), tc.w.paints)
		}
	}
	if allocations := testing.AllocsPerRun(100, func() { _ = IsDrawable(inside) }); allocations != 0 {
		t.Fatal("父链查询发生堆分配", allocations)
	}
	if !outside.Snapshot().Visible {
		t.Fatal("裁出改变了语义 Visible")
	}
	viewport.SetVisible(false)
	if IsDrawable(inside) {
		t.Fatal("忽略隐藏祖先")
	}
	viewport.SetVisible(true)
	w.suspendFrames()
	if IsDrawable(inside) {
		t.Fatal("宿主暂停后仍可绘制")
	}
	w.frameSuspended = false
	if IsDrawable(inside) {
		t.Fatal("恢复后复用了旧根裁剪")
	}
	w.drawDecoratedFrame(root, style.Style{}, style.Style{}, 30)
	if IsDrawable(inside) {
		t.Fatal("查询忽略宿主安全裁剪")
	}
	inside.Arrange(geometry.Rectangle{})
	if IsDrawable(inside) || IsDrawable(nil) || IsDrawable(newPainterTestWidget(nil)) {
		t.Fatal("空尺寸或未挂载控件可绘制")
	}
}

func TestDrawableFiltersOnlyStableWidgetPaintRequests(t *testing.T) {
	d, app := startTestDiagnostics(t, true)
	w := testWindowWithSurface(&window{surfaceBase: surfaceBase{rootBase: rootBase{app: app, width: 100, height: 80, painter: &recordingPainterBackend{}}}})
	root := &painterTestContainer{}
	child := newPainterTestWidget(nil)
	child.mode = ClipSelf
	root.AddChild(child)
	w.SetWidget(root)
	t.Cleanup(func() { w.SetWidget(nil) })
	root.Arrange(geometry.Rect(0, 0, 100, 80))
	child.Arrange(geometry.Rect(0, 100, 20, 20))
	w.drawFrame(root, style.Style{})
	w.layoutDirty, w.paintDirty, w.framePending = false, false, false
	w.stateStyles = nil
	w.platformWindow = &showTestWindow{}
	r := diagnosticRoot(&w.rootBase)
	before := r.PaintRequests
	for range 100 {
		child.RequestPaint()
	}
	if r.PaintRequests != before || w.paintDirty {
		t.Fatal("离屏请求唤醒了宿主")
	}
	var intents uint64
	for _, stat := range d.Snapshot().Widgets {
		if stat.Type == "*gui.painterTestWidget" {
			intents += stat.PaintRequests
		}
	}
	if intents != 100 {
		t.Fatal("过滤丢失了请求意图计数", intents)
	}
	w.layoutDirty = true
	child.RequestPaint()
	if r.PaintRequests != before+1 {
		t.Fatal("使用旧矩形丢弃了待布局请求")
	}
	w.layoutDirty = false
	w.stateStyles = map[Widget]stateMeasurement{child: {}}
	child.RequestPaint()
	if r.PaintRequests != before+2 {
		t.Fatal("丢弃了状态样式可能引起的布局变化")
	}
	w.stateStyles = nil
	w.screenClipValid = false
	child.RequestPaint()
	if r.PaintRequests != before+3 {
		t.Fatal("未知根裁剪没有保守转发")
	}
	w.screenClipValid = true
	child.Arrange(geometry.Rect(0, 70, 20, 20))
	child.RequestPaint()
	if r.PaintRequests != before+4 {
		t.Fatal("部分可见请求没有转发")
	}
	w.suspendFrames()
	child.RequestPaint()
	if r.PaintRequests != before+4 {
		t.Fatal("暂停宿主仍转发 Widget 绘制请求")
	}
	child.RequestLayout()
	if !w.layoutDirty || r.PaintRequests != before+5 {
		t.Fatal("暂停或离屏导致布局失效丢失")
	}
}

func TestDrawableDoesNotRestrictRenderWidgetTarget(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		t.Run(map[float32]string{1: "1x", 2: "2x"}[scale], func(t *testing.T) {
			output := &transparentFrame{}
			backend, err := software.NewPainter(output)
			if err != nil {
				t.Fatal(err)
			}
			defer backend.Destroy()
			w := testWindowWithSurface(&window{surfaceBase: surfaceBase{rootBase: rootBase{width: 30, height: 20, pixelWidth: 30 * scale, pixelHeight: 20 * scale, transparent: true, painter: backend}}})
			root := &painterTestContainer{}
			value := graphics.RGBA(60, 100, 180, 128)
			child := newPainterTestWidget(func(p Painter) {
				p.SetTransform(geometry.Translate(1, 1))
				p.FillRect(geometry.Rect(0, 0, 8, 6), value)
			})
			child.mode = ClipSelf
			root.AddChild(child)
			w.SetWidget(root)
			defer w.SetWidget(nil)
			root.Arrange(geometry.Rect(0, 0, 30, 20))
			child.Arrange(geometry.Rect(2, 40, 10, 8))
			w.drawFrame(root, style.Style{})
			if IsDrawable(child) || child.paints != 0 {
				t.Fatal("屏幕裁出区域仍调用 Paint")
			}
			frames, after := 0, 0
			w.ConnectFrame(func(_ time.Time) { frames++ })
			w.ConnectAfterPaint(func(Painter, geometry.Rectangle) { after++ })
			clip := w.screenClip
			img, err := RenderWidget(child, scale)
			if err != nil {
				t.Fatal(err)
			}
			// 采样填充内部与透明边缘，预乘 RGBA8：分量乘以 128/255 并取整。
			inside := color.RGBAModel.Convert(img.At(3*int(scale), 3*int(scale))).(color.RGBA)
			outside := color.RGBAModel.Convert(img.At(0, 0)).(color.RGBA)
			if inside != (color.RGBA{R: 30, G: 50, B: 90, A: 128}) || outside != (color.RGBA{}) {
				t.Fatal("离屏裁剪、变换或预乘像素不正确", inside, outside)
			}
			if frames != 0 || after != 0 || w.screenClip != clip || IsDrawable(child) || child.paints != 1 {
				t.Fatal("离屏绘制影响了屏幕续帧或根裁剪")
			}
		})
	}
}

// 滚动保持小数 DIP。图形直边各自吸附，1:1 图片仍逐像素保留源图。
func TestScrollViewPaintUsesContinuousOrigin(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, extent := range []float32{400, 1 << 25} {
			t.Run(fmt.Sprintf("scale=%g/extent=%g", scale, extent), func(t *testing.T) {
				backend, err := software.NewPainter(&widgetRenderSurface{})
				if err != nil {
					t.Fatal(err)
				}
				defer backend.Destroy()
				source := image.NewRGBA(image.Rect(0, 0, 4, 4))
				for y := range 4 {
					for x := range 4 {
						source.SetRGBA(x, y, color.RGBA{R: byte((x + y) % 2 * 255), A: 255})
					}
				}
				icon, err := backend.NewImage(source)
				if err != nil {
					t.Fatal(err)
				}
				defer icon.Destroy()
				content := new(painterTestContainer)
				content.SetMinSize(geometry.Size{Width: 160, Height: extent})
				rows := []float32{20.25, 60.75}
				for _, y := range rows {
					child := newPainterTestWidget(func(p Painter) {
						p.FillRoundRect(geometry.Rect(0, 0, 70.5, 25.5), 4, graphics.RGBA(70, 130, 190, 180))
						p.DrawImage(geometry.Rect(9, 7, 4/scale, 4/scale), icon)
						p.DrawLine(geometry.Point{X: 20, Y: 13.25}, geometry.Point{X: 55, Y: 13.25}, 1/scale, graphics.RGB(0, 0, 0))
					})
					content.AddChild(child)
					child.Arrange(geometry.Rect(10.25, y, 80, 30))
				}
				view := NewScrollView()
				view.SetChild(content)
				view.Measure(layout.Tight(geometry.Size{Width: 120, Height: 130}))
				view.Arrange(geometry.Rect(7.25, 9.5, 120, 130))
				for frame := 0; frame <= 20; frame++ {
					offset := float32(frame) / 10
					view.SetScrollY(offset)
					rect := content.Rect()
					img, err := backend.RenderImage(int(160*scale), int(170*scale), scale, func() { paintWidget(view, newPainter(backend, geometry.Rect(0, 0, 160, 170))) })
					if err != nil {
						t.Fatal(err)
					}
					if rect.Y != -offset || view.ScrollY() != offset || content.Rect() != rect || view.Snapshot().ScrollY != offset {
						t.Fatal("绘制改变了逻辑几何")
					}
					rgba := img.(*image.RGBA)
					snap := func(dip float32) int { return int(math.Floor(float64(dip*scale) + .5)) }
					for _, y := range rows {
						rowY := 9.5 + y - offset
						left, top := snap(7.25+10.25+9), snap(rowY+7)
						for iy := range 4 {
							for ix := range 4 {
								if got, want := rgba.RGBAAt(left+ix, top+iy), source.RGBAAt(ix, iy); got != want {
									t.Fatalf("偏移量 %g，图标像素 (%d,%d) = %v，预期 %v", offset, ix, iy, got, want)
								}
							}
						}
						// 在圆角和线帽之外检查完整的预乘色和透明边界。
						x := int(80 * scale)
						top, bottom := snap(rowY), snap(rowY+25.5)
						for py := top - 1; py <= bottom; py++ {
							var want color.RGBA
							if py >= top && py < bottom {
								want = color.RGBA{R: 49, G: 92, B: 134, A: 180}
							}
							if got := rgba.RGBAAt(x, py); got != want {
								t.Fatalf("偏移量 %g，背景像素 (%d,%d) = %v，预期 %v", offset, x, py, got, want)
							}
						}
						x, py := int(50*scale), snap(rowY+(13.25-.5/scale))
						if got := rgba.RGBAAt(x, py); got != (color.RGBA{A: 255}) {
							t.Fatalf("偏移量 %g，直线像素 (%d,%d) = %v", offset, x, py, got)
						}
					}
				}
			})
		}
	}
}

func TestScrollViewPaintShowsFractionalTrailingEdge(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, origin := range []float32{0, .25, .5, .8} {
			for _, height := range []float32{100.25, 100.5, 100.7} {
				for _, page := range []float32{40, 40.5, 39.2} {
					backend, err := software.NewPainter(&widgetRenderSurface{})
					if err != nil {
						t.Fatal(err)
					}
					content := new(painterTestContainer)
					content.SetMinSize(geometry.Size{Width: 80, Height: height})
					footer := newPainterTestWidget(func(p Painter) { p.FillRect(geometry.Rect(0, 0, 40, 1/scale), graphics.RGB(0, 255, 0)) })
					content.AddChild(footer)
					footer.Arrange(geometry.Rect(10, height-1/scale, 40, 1/scale))
					view := NewScrollView()
					view.SetDirection(ScrollVertical)
					view.SetChild(content)
					view.Measure(layout.Tight(geometry.Size{Width: 100, Height: page}))
					view.Arrange(geometry.Rect(0, origin, 100, page))
					view.SetScrollY(math.MaxFloat32)
					img, err := backend.RenderImage(int(120*scale), int(70*scale), scale, func() { paintWidget(view, newPainter(backend, geometry.Rect(0, 0, 120, 70))) })
					backend.Destroy()
					if err != nil {
						t.Fatal(err)
					}
					bottom := int(math.Ceil(float64((origin + page) * scale)))
					visible := false
					for y := bottom - 3; y < bottom; y++ {
						c := color.RGBAModel.Convert(img.At(int(25*scale), y)).(color.RGBA)
						visible = visible || c.G > 0
					}
					if !visible {
						t.Fatalf("末端底线被裁掉：scale=%g origin=%g extent=%g page=%g offset=%g", scale, origin, height, page, view.ScrollY())
					}
				}
			}
		}
	}
}

// 同一 Scrollable 自绘固定侧栏和移动正文；另有固定子控件。
// 采样不透明绿色填充的全部水平边缘（RGBA8，无容差），预期直接来自窗口 DIP * scale。
// 正文及显式 clip 使用相同局部坐标，父级不得因逻辑滚动给它追加平移。
func TestScrollViewScrollableKeepsFixedPaintOrigin(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, origin := range []float32{0, .25, .8} {
			t.Run(fmt.Sprintf("scale=%g/origin=%g", scale, origin), func(t *testing.T) {
				backend, err := software.NewPainter(&widgetRenderSurface{})
				if err != nil {
					t.Fatal(err)
				}
				defer backend.Destroy()
				content := &painterScrollableContent{}
				content.paint = func(p Painter) {
					p.Save()
					p.SetClipRect(geometry.Rect(23.75, 0, 70, 80))
					p.FillRect(geometry.Rect(50.25-content.offset.X, 26.25-content.offset.Y, 15.5, 12.5), graphics.RGB(0, 0, 255))
					p.Restore()
					p.FillRect(geometry.Rect(.25, 0, 23.5, 80), graphics.RGB(0, 255, 0))
				}
				marker := newPainterTestWidget(func(p Painter) { p.FillRect(geometry.Rect(0, 0, 3.5, 3.5), graphics.RGB(255, 0, 0)) })
				content.WidgetBase.AddChild(content, marker)
				marker.Arrange(geometry.Rect(8.25, 8.25, 5, 5))
				view := NewScrollView()
				view.SetChild(content)
				view.Measure(layout.Tight(geometry.Size{Width: 100, Height: 80}))
				view.Arrange(geometry.Rect(4+origin, 5+origin, 100, 80))
				base := view.Rect().Pos.Add(view.viewport.Rect().Pos)
				var fixed *image.RGBA
				for step := 0; step <= 24; step++ {
					offset := float32(step) / 8
					view.SetScrollX(offset)
					view.SetScrollY(offset)
					rect, bounds := content.Rect(), content.Snapshot().Bounds
					img, err := backend.RenderImage(int(130*scale), int(110*scale), scale, func() {
						paintWidget(view, newPainter(backend, geometry.Rect(0, 0, 130, 110)))
					})
					if err != nil {
						t.Fatal(err)
					}
					if content.Rect() != rect || content.Snapshot().Bounds != bounds || view.ScrollX() != offset || view.ScrollY() != offset || content.offset != (geometry.Point{X: offset, Y: offset}) {
						t.Fatal("绘制改变了逻辑偏移或几何")
					}
					rgba := img.(*image.RGBA)
					left := int(math.Floor(float64((base.X+.25)*scale) + .5))
					right := int(math.Floor(float64((base.X+23.75)*scale) + .5))
					y := int((base.Y + 45) * scale)
					for x := 0; x < int(35*scale); x++ {
						want := color.RGBA{}
						if x >= left && x < right {
							want = color.RGBA{G: 255, A: 255}
						}
						if got := rgba.RGBAAt(x, y); got != want {
							t.Fatalf("offset=%g 固定侧栏 x=%d got=%v want=%v，预期边缘 [%d,%d)", offset, x, got, want, left, right)
						}
					}
					if fixed == nil {
						fixed = rgba
					}
					for y := int((base.Y + 4) * scale); y < int((base.Y+20)*scale); y++ {
						for x := int((base.X + 4) * scale); x < int((base.X+18)*scale); x++ {
							if rgba.RGBAAt(x, y) != fixed.RGBAAt(x, y) {
								t.Fatalf("offset=%g 固定子控件发生位移 (%d,%d)", offset, x, y)
							}
						}
					}
					// 正文自己的小数 DIP 位置由底层原语吸附，不借用父级滚动修正。
					bx := int(math.Floor(float64((base.X+50.25-offset)*scale) + .5))
					by := int((base.Y + 30 - offset) * scale)
					if rgba.RGBAAt(bx, by) != (color.RGBA{B: 255, A: 255}) || rgba.RGBAAt(bx-1, by).B != 0 {
						t.Fatalf("offset=%g 正文没有按实际 DIP 绘制", offset)
					}
				}
			})
		}
	}
}

type painterScrollableContent struct {
	WidgetBase
	offset geometry.Point
	paint  func(Painter)
}

func (c *painterScrollableContent) ContentSize() geometry.Size {
	return geometry.Size{Width: 400, Height: 400}
}
func (c *painterScrollableContent) LayoutVisible(_ geometry.Size, offset geometry.Point) {
	c.offset = offset
}
func (c *painterScrollableContent) Paint(p Painter) { c.paint(p) }

// 默认行随两个滚动轴移动，自定义布局可以固定一轴或两轴。
// 预期来自预设行高和连续 DIP 位移，采样避开圆角与线帽。
func TestListViewPaintTranslationScope(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, mode := range []string{"default", "fixed", "vertical"} {
			t.Run(fmt.Sprintf("scale=%g/layout=%s", scale, mode), func(t *testing.T) {
				backend, err := software.NewPainter(&widgetRenderSurface{})
				if err != nil {
					t.Fatal(err)
				}
				defer backend.Destroy()
				list := NewListView()
				delegate := &painterListDelegate{}
				switch mode {
				case "fixed":
					list.SetDelegate(&painterFixedListDelegate{painterListDelegate: delegate})
				case "vertical":
					list.SetDelegate(&painterVerticalListDelegate{painterFixedListDelegate: &painterFixedListDelegate{painterListDelegate: delegate}})
				default:
					list.SetDelegate(delegate)
				}
				list.SetModel(NewSliceListModel(make([]int, 8)))
				defer list.SetModel(nil)
				view := NewScrollView()
				view.SetChild(list)
				for range 3 {
					view.Measure(layout.Tight(geometry.Size{Width: 120, Height: 145}))
					view.Arrange(geometry.Rect(7.25, 9.5, 120, 145))
				}
				for step := 0; step <= 24; step++ {
					offset := float32(step) / 8
					view.SetScrollX(offset)
					if mode != "fixed" {
						view.SetScrollY(offset)
					}
					img, err := backend.RenderImage(int(160*scale), int(180*scale), scale, func() {
						paintWidget(view, newPainter(backend, geometry.Rect(0, 0, 160, 180)))
					})
					if err != nil {
						t.Fatal(err)
					}
					rgba := img.(*image.RGBA)
					x, y := float32(7.25), float32(9.5)
					if mode == "default" {
						x -= offset
					}
					if mode != "fixed" {
						y -= offset
					}
					snap := func(dip float32) int { return int(math.Floor(float64(dip*scale) + .5)) }
					for _, rowTop := range []float32{0, 40.25, 81} {
						left, right := snap(x+8.25), snap(x+78.75)
						py := int((y + rowTop + 13) * scale)
						for px := left - 1; px <= right; px++ {
							var want color.RGBA
							if px >= left && px < right {
								want = color.RGBA{R: 49, G: 92, B: 134, A: 180}
							}
							if got := rgba.RGBAAt(px, py); got != want {
								t.Fatalf("偏移量 %g，行像素 (%d,%d) = %v，预期 %v", offset, px, py, got, want)
							}
						}
					}
				}
			})
		}
	}
}

type painterListDelegate struct{}

func (*painterListDelegate) Setup() Widget {
	return newPainterTestWidget(func(p Painter) {
		p.FillRoundRect(geometry.Rect(8.25, 5.5, 70.5, 25.5), 4, graphics.RGBA(70, 130, 190, 180))
		p.DrawLine(geometry.Point{X: 20, Y: 18.25}, geometry.Point{X: 55, Y: 18.25}, 1, graphics.RGB(0, 0, 0))
	})
}
func (*painterListDelegate) Bind(index int, w Widget) {
	w.SetMinSize(geometry.Size{Width: 400.5, Height: 40.25 + float32(index%2)*.5})
}
func (*painterListDelegate) Unbind(int, Widget) {}

type painterFixedListDelegate struct {
	*painterListDelegate
}

func (d *painterFixedListDelegate) ItemLayout(_ int, item Widget, bounds, viewport geometry.Rectangle) (geometry.Rectangle, geometry.Point) {
	return geometry.Rect(0, bounds.Y-viewport.Y, viewport.Width, bounds.Height), geometry.Point{}
}

type painterVerticalListDelegate struct{ *painterFixedListDelegate }

func (d *painterVerticalListDelegate) ItemLayout(_ int, item Widget, bounds, viewport geometry.Rectangle) (geometry.Rectangle, geometry.Point) {
	return geometry.Rect(0, bounds.Y, viewport.Width, bounds.Height), geometry.Point{Y: viewport.Y}
}

// 仅改变屏幕外的内容高度或视口的远端边缘。可见区域内的不透明绿条及其
// 两侧透明 RGBA8 像素应逐字节相同，两个变量分别与同一帧比较。
func TestScrollViewPaintIsIndependentOfExtentAndViewportSize(t *testing.T) {
	backend, err := software.NewPainter(&widgetRenderSurface{})
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Destroy()
	content := new(painterTestContainer)
	child := newPainterTestWidget(func(p Painter) { p.FillRect(geometry.Rect(0, 0, 50, 18), graphics.RGB(0, 255, 0)) })
	content.AddChild(child)
	child.Arrange(geometry.Rect(10.25, 30.25, 60, 24))
	view := NewScrollView()
	view.SetChild(content)
	var ref *image.RGBA
	for _, size := range []struct{ extent, page float32 }{{400, 130}, {400.5, 130}, {400, 130.5}} {
		content.SetMinSize(geometry.Size{Width: 160, Height: size.extent})
		view.Measure(layout.Tight(geometry.Size{Width: 120, Height: size.page}))
		view.Arrange(geometry.Rect(7.25, 9.5, 120, size.page))
		view.SetScrollY(.375)
		img, err := backend.RenderImage(160, 170, 1, func() { paintWidget(view, newPainter(backend, geometry.Rect(0, 0, 160, 170))) })
		if err != nil {
			t.Fatal(err)
		}
		current := img.(*image.RGBA)
		if ref == nil {
			if current.RGBAAt(30, 45) != (color.RGBA{G: 255, A: 255}) {
				t.Fatal("缺少用于比较的绿条")
			}
			ref = current
			continue
		}
		for y := 20; y < 80; y++ {
			for x := 10; x < 100; x++ {
				if got, want := current.RGBAAt(x, y), ref.RGBAAt(x, y); got != want {
					t.Fatalf("extent/page=%v (%d,%d)=%v want=%v", size, x, y, got, want)
				}
			}
		}
	}
}

type testViewport struct {
	scrollViewport
}

func (v *testViewport) AddChild(child Widget) { v.WidgetBase.AddChild(v, child) }

// 三层内容各移动 -.375 DIP；只有最终底线按窗口设备像素对齐。
func TestPainterNestedContentOriginsKeepClipAttached(t *testing.T) {
	backend, err := software.NewPainter(&widgetRenderSurface{})
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Destroy()
	root := new(testViewport)
	root.Arrange(geometry.Rect(5, 5, 20, 20))
	parent := root
	for range 3 {
		body := new(testViewport)
		parent.AddChild(body)
		body.Arrange(geometry.Rect(0, -.375, 20, 20))
		parent = body
	}
	marker := newPainterTestWidget(func(p Painter) { p.FillRect(geometry.Rect(0, 0, 5, 1), graphics.RGB(0, 255, 0)) })
	marker.Arrange(geometry.Rect(2, 19, 5, 1))
	parent.AddChild(marker)
	img, err := backend.RenderImage(40, 40, 1, func() { paintWidget(root, newPainter(backend, geometry.Rect(0, 0, 40, 40))) })
	if err != nil {
		t.Fatal(err)
	}
	if got := color.RGBAModel.Convert(img.At(8, 23)).(color.RGBA); got != (color.RGBA{G: 255, A: 255}) {
		t.Fatal("嵌套结构 clip 裁掉可见底线", got)
	}
}

// 外层平移使远处的行回到视口；绘制与语义共同采用已经提交的 float32 分配。
func TestScrolledAllocationUsesCommittedGeometry(t *testing.T) {
	root := new(testViewport)
	root.Arrange(geometry.Rect(.25, 0, 40, 20))
	content := new(testViewport)
	root.AddChild(content)
	content.Arrange(geometry.Rect(-4096, 0, 8192, 20))
	row := newPainterTestWidget(fillAt(0))
	content.AddChild(row)
	for _, offset := range []float32{0, .1, .3, .5, .625} {
		row.Arrange(geometry.Rect(4100.25-offset, 2, 8, 6))
		b := new(recordingPainterBackend)
		paintWidget(root, newPainter(b, geometry.Rect(0, 0, 40, 20)))
		want := float32(float64(row.Rect().X) - 4095.75)
		if len(b.fills) != 1 || b.fills[0].transform.TX != want || row.Snapshot().Bounds.X != want {
			t.Fatalf("滚动 %g 后绘制和语义原点应为 %g：%v，%v", offset, want, b.fills, row.Snapshot().Bounds)
		}
	}
}

// 两个偏移在 float32 内容坐标中产生相同分配，绘制、语义、命中都必须使用该分配。
func TestListAllocationHistorySharesCoordinates(t *testing.T) {
	backend := new(recordingPainterBackend)
	win := testWindowWithSurface(&window{surfaceBase: surfaceBase{rootBase: rootBase{
		width: 40, height: 20, painter: backend,
	}}})
	root := new(painterTestContainer)
	list := NewListView()
	delegate := new(painterAllocationDelegate)
	list.SetDelegate(delegate)
	list.SetModel(NewSliceListModel([]int{0}))
	root.AddChild(list)
	win.SetWidget(root)
	t.Cleanup(func() { win.SetWidget(nil) })
	root.Arrange(geometry.Rect(.25, 0, 40, 20))
	list.Arrange(geometry.Rect(-4096, 0, 8192, 20))
	var first geometry.Rectangle
	var positions []geometry.Point
	for index, offset := range []float32{.2499, .2501} {
		delegate.offset = offset
		list.LayoutVisible(geometry.Size{Width: 8192, Height: 20}, geometry.Point{})
		row := list.items[0]
		if index == 0 {
			first = row.Rect()
			row.AddEventController(newRecordingController("row", PhaseTarget, new([]string), func(ctx EventContext) {
				point, ok := ctx.Position()
				if !ok {
					t.Fatal("指针事件缺少局部位置")
				}
				positions = append(positions, point)
			}))
		}
		if got, want := row.Rect(), geometry.Rect(4100.25, 0, 8, 6); got != want || got != first {
			t.Fatalf("偏移 %g 的分配 %v，预期 %v", offset, got, want)
		}
		backend.fills = nil
		win.drawFrame(root, style.Style{})
		want := geometry.Rect(4.5, 0, 8, 6)
		if len(backend.fills) != 1 || backend.fills[0].transform != geometry.Translate(want.X, want.Y) ||
			backend.fills[0].clip != want || row.Snapshot().Bounds != want || !IsDrawable(row) {
			t.Fatalf("偏移 %g 的坐标不一致，绘制 %v，语义 %v，可绘制 %v",
				offset, backend.fills, row.Snapshot().Bounds, IsDrawable(row))
		}
		point := geometry.Point{X: 4.5, Y: 2}
		if Pick(row, geometry.Point{Y: 2}) != row || hitTest(root, point) != row {
			t.Fatal("控件左边界未命中")
		}
		if err := win.DispatchEvent(events.PointerEvent{EventType: events.PointerDown, Position: point}); err != nil {
			t.Fatal(err)
		}
		if len(positions) != index+1 || positions[index] != (geometry.Point{Y: 2}) {
			t.Fatal("事件局部坐标与绘制原点不一致", positions)
		}
		if hitTest(root, geometry.Point{X: math.Nextafter32(4.5, 0), Y: 2}) == row ||
			hitTest(root, geometry.Point{X: 12.5, Y: 2}) == row {
			t.Fatal("控件外侧或右边界仍被命中")
		}
	}
}

type painterAllocationDelegate struct{ offset float32 }

func (*painterAllocationDelegate) Setup() Widget {
	return &painterTestWidget{mode: ClipSelf, paint: fillAt(0)}
}
func (*painterAllocationDelegate) Bind(_ int, widget Widget) {
	widget.SetMinSize(geometry.Size{Width: 8, Height: 6})
}
func (*painterAllocationDelegate) Unbind(int, Widget) {}
func (d *painterAllocationDelegate) ItemLayout(_ int, _ Widget, bounds, _ geometry.Rectangle) (geometry.Rectangle, geometry.Point) {
	return geometry.Rect(4100.5, bounds.Y, 8, 6), geometry.Point{X: d.offset}
}

// 根到叶的累计在大坐标相消前保留小数，所有消费者在同一位置转换为公开 DIP。
func TestWidgetCoordinatesPreserveNestedCancellation(t *testing.T) {
	const distant = 1 << 25
	backend := new(recordingPainterBackend)
	win := testWindowWithSurface(&window{surfaceBase: surfaceBase{rootBase: rootBase{
		width: 40, height: 20, painter: backend,
	}}})
	root, middle := new(painterTestContainer), new(painterTestContainer)
	child := newPainterTestWidget(fillAt(0))
	child.mode = ClipSelf
	root.AddChild(middle)
	middle.AddChild(child)
	win.SetWidget(root)
	t.Cleanup(func() { win.SetWidget(nil) })
	root.Arrange(geometry.Rect(-distant, 0, distant*2, 20))
	middle.Arrange(geometry.Rect(.25, 0, distant*2, 20))
	child.Arrange(geometry.Rect(distant, 2, 8, 6))
	win.drawFrame(root, style.Style{})
	want := geometry.Rect(.25, 2, 8, 6)
	if len(backend.fills) != 1 || backend.fills[0].transform != geometry.Translate(.25, 2) ||
		backend.fills[0].clip != want || child.Snapshot().Bounds != want || !IsDrawable(child) {
		t.Fatalf("大坐标相消改变定位，绘制 %v，语义 %v", backend.fills, child.Snapshot().Bounds)
	}
	if hitTest(root, geometry.Point{X: .125, Y: 3}) == child ||
		hitTest(root, geometry.Point{X: .5, Y: 3}) != child ||
		Pick(child, geometry.Point{X: .25, Y: 1}) != child {
		t.Fatal("大坐标子树命中与绘制不一致")
	}
	var positions []geometry.Point
	child.AddEventController(newRecordingController("child", PhaseTarget, new([]string), func(ctx EventContext) {
		position, ok := ctx.Position()
		if !ok {
			t.Fatal("指针事件缺少位置")
		}
		positions = append(positions, position)
	}))
	if err := win.DispatchEvent(events.PointerEvent{EventType: events.PointerDown, Position: geometry.Point{X: .5, Y: 3}}); err != nil {
		t.Fatal(err)
	}
	if len(positions) != 1 || positions[0] != (geometry.Point{X: .25, Y: 1}) {
		t.Fatal("大坐标局部位置不一致", positions)
	}
}

// 父控件可通过 Rect 提供自己的分配，子项的绘制、查询和命中应共同遵守它。
func TestWidgetCoordinatesUseParentRect(t *testing.T) {
	backend := new(recordingPainterBackend)
	win := testWindowWithSurface(&window{surfaceBase: surfaceBase{rootBase: rootBase{
		width: 40, height: 20, painter: backend,
	}}})
	root := new(painterTestContainer)
	parent := &painterRectWidget{allocation: geometry.Rect(5.25, 2, 20, 15)}
	child := newPainterTestWidget(fillAt(0))
	child.mode = ClipSelf
	root.AddChild(parent)
	parent.WidgetBase.AddChild(parent, child)
	win.SetWidget(root)
	if got := parent.PaintBounds(); got != (geometry.Rectangle{Size: parent.Rect().Size}) {
		t.Fatalf("默认绘制范围未采用实际控件分配：%v", got)
	}
	t.Cleanup(func() { win.SetWidget(nil) })
	root.Arrange(geometry.Rect(0, 0, 40, 20))
	parent.Arrange(geometry.Rect(0, 0, 20, 15))
	child.Arrange(geometry.Rect(.5, 3, 5, 5))
	win.drawFrame(root, style.Style{})
	want := geometry.Rect(5.75, 5, 5, 5)
	if len(backend.fills) != 1 || backend.fills[0].transform != geometry.Translate(want.X, want.Y) ||
		backend.fills[0].clip != want || child.Snapshot().Bounds != want || !IsDrawable(child) {
		t.Fatalf("父 Rect 未被一致使用，绘制 %v，语义 %v", backend.fills, child.Snapshot().Bounds)
	}
	if Pick(parent, geometry.Point{X: .75, Y: 3.25}) != child ||
		hitTest(parent, geometry.Point{X: 6, Y: 5.25}) != child {
		t.Fatal("覆写父 Rect 后命中失败")
	}
	if got := widgetLocalPoint(child, geometry.Point{X: 6, Y: 5.25}); got != (geometry.Point{X: .25, Y: .25}) {
		t.Fatal("覆写父 Rect 后局部坐标错误", got)
	}
}

type painterRectWidget struct {
	WidgetBase
	allocation geometry.Rectangle
}

func (w *painterRectWidget) Rect() geometry.Rectangle { return w.allocation }

func TestScrolledAllocationClearsOnArrangeAndReparent(t *testing.T) {
	root := new(testViewport)
	root.Arrange(geometry.Rect(0, 0, 30, 10))
	item := newPainterTestWidget(fillAt(0))
	root.AddChild(item)
	check := func(want float32) {
		t.Helper()
		b := new(recordingPainterBackend)
		paintWidget(root, newPainter(b, geometry.Rect(0, 0, 30, 10)))
		if len(b.fills) != 1 || b.fills[0].transform.TX != want {
			t.Fatalf("原点应为 %g：%v", want, b.fills)
		}
	}
	bounds, offset := geometry.Rect(4, 0, 10, 5), geometry.Point{X: .375}
	item.Arrange(bounds.Translate(offset.Scale(-1)))
	check(3.625)
	// 相同矩形的重复提交保持位置，独立分配立即生效。
	item.Arrange(item.Rect())
	check(3.625)
	item.Arrange(bounds)
	check(4)
	item.Arrange(bounds.Translate(offset.Scale(-1)))
	root.RemoveChild(item)
	root.AddChild(item)
	check(3.625)
	other := new(painterTestContainer)
	other.Arrange(geometry.Rect(2, 0, 28, 10))
	root.AddChild(other)
	root.RemoveChild(item)
	other.AddChild(item)
	check(5.625)
	item.Arrange(bounds)
	check(6)
}

// 映射后和视口重叠的裁剪矩形，在逻辑空间仅接触边缘；后端不得收到绘制。
func TestScrolledExplicitClipRejectsLogicallyEmptyIntersection(t *testing.T) {
	root := &painterTestWidget{mode: ClipChildren}
	root.Arrange(geometry.Rect(0, 0, 10, 10))
	item := newPainterTestWidget(func(p Painter) {
		p.SetClipRect(geometry.Rect(10.625, 0, .25, 5))
		p.FillRect(geometry.Rect(0, 0, 20, 5), graphics.RGB(255, 0, 0))
		p.SetClipRect(geometry.Rect(9.625, 0, 1, 5))
		p.FillRect(geometry.Rect(0, 0, 20, 5), graphics.RGB(0, 255, 0))
	})
	root.AddChild(item)
	item.Arrange(geometry.Rect(-.625, 0, 20, 5))
	b := new(recordingPainterBackend)
	paintWidget(root, newPainter(b, geometry.Rect(0, 0, 30, 20)))
	if len(b.fills) != 1 || b.fills[0].clip != geometry.Rect(9, 0, 1, 5) {
		t.Fatal("页面裁剪保留了逻辑空交集或错误移动了视口", b.fills)
	}
}

// 直接用数值原点和裁剪调用 Painter。相交、替换、空交集和恢复均独立于控件树。
func TestPainterIntersectClipRectInDrawingCallback(t *testing.T) {
	b := new(recordingPainterBackend)
	p := newPainter(b, geometry.Rect(0, 0, 40, 40))
	origin := geometry.Point{X: 3.25, Y: 4.5}
	clip := geometry.Rect(4, 6, 20, 18)
	fill := func(draw Painter) { draw.FillRect(geometry.Rect(0, 0, 30, 30), graphics.RGB(255, 0, 0)) }
	p.drawIn("test", origin, clip, func(draw Painter) {
		draw.SetTransform(geometry.Scale(2, 3))
		draw.SetClipRect(geometry.Rect(2, 3, 12, 11))
		draw.Save()
		draw.IntersectClipRect(geometry.Rect(7, 1, 12, 6))
		fill(draw)
		draw.IntersectClipRect(geometry.Rect(19, 2, 2, 2))
		fill(draw)
		draw.IntersectClipRect(geometry.Rect(7, 1, 12, 6))
		fill(draw)
		draw.Restore()
		fill(draw)
		draw.SetClipRect(geometry.Rect(0, 0, 30, 30))
		fill(draw)
	})
	want := []geometry.Rectangle{geometry.Rect(10.25, 7.5, 7, 4), geometry.Rect(5.25, 7.5, 12, 11), clip}
	if len(b.fills) != len(want) {
		t.Fatalf("空交集仍有绘制 %v", b.fills)
	}
	for i, r := range want {
		if b.fills[i].clip != r {
			t.Fatalf("第%d次裁剪 %v，预期 %v", i, b.fills[i].clip, r)
		}
	}
	if b.clip != (geometry.Rectangle{}) || b.transform != geometry.Identity() {
		t.Fatal("回调结束后绘制状态泄漏")
	}
}

func TestPainterIntersectClipRebasesLargeLocalCoordinates(t *testing.T) {
	const origin = 1 << 28
	b := new(recordingPainterBackend)
	bounds := geometry.Rect(0, 0, 20, 10)
	p := newPainter(b, bounds)
	p.drawIn("clip", geometry.Point{X: -origin}, bounds, func(p Painter) {
		p.SetClipRect(geometry.Rect(origin, 1, 6, 6))
		p.IntersectClipRect(geometry.Rect(origin, 3, 4, 8))
		p.FillRect(geometry.Rect(origin, 0, 10, 10), graphics.RGB(0, 255, 0))
	})
	if len(b.fills) != 1 || b.fills[0].clip != geometry.Rect(0, 3, 4, 4) {
		t.Fatal("大坐标相交应保留视口内的局部宽高", b.fills)
	}
}

// 主体外左侧采样自身红色，右侧采样孙控件蓝色。预乘 RGBA8，
// 采样均在实色内部或完全透明处，避开抗锯齿边缘，要求精确一致。
func TestClipModePixels(t *testing.T) {
	for _, scale := range []int{1, 2} {
		out := new(transparentFrame)
		backend, err := software.NewPainter(out)
		if err != nil {
			t.Fatal(err)
		}
		defer backend.Destroy()
		red, blue := color.RGBA{R: 255, A: 255}, color.RGBA{B: 255, A: 255}
		outer := newPainterTestWidget(nil)
		outer.mode = ClipChildren
		outer.Arrange(geometry.Rect(2, 0, 26, 10))
		parent := newPainterTestWidget(func(p Painter) {
			p.FillRect(geometry.Rect(-10, 0, 15, 10), graphics.ColorOf(red))
			p.SetClipRect(geometry.Rect(0, 0, 1, 1))
		})
		parent.overflow.Left = 10
		if parent.ClipMode() != ClipNone {
			t.Fatal("默认不应限制自身或后代")
		}
		parent.Arrange(geometry.Rect(8, 0, 10, 10))
		outer.AddChild(parent)
		mid := newPainterTestWidget(nil)
		mid.Arrange(geometry.Rect(0, 0, 1, 1))
		parent.AddChild(mid)
		grandchild := newPainterTestWidget(func(p Painter) {
			p.SetClipRect(geometry.Rect(-50, -50, 100, 100))
			p.FillRect(geometry.Rect(5, 0, 15, 10), graphics.ColorOf(blue))
		})
		grandchild.overflow.Right = 19
		grandchild.Arrange(geometry.Rect(0, 0, 1, 1))
		mid.AddChild(grandchild)
		clear := color.RGBA{}
		for _, tc := range []struct {
			mode        ClipMode
			left, right color.RGBA
		}{
			{ClipNone, red, blue}, {ClipSelf, clear, blue}, {ClipChildren, red, clear}, {ClipAll, clear, clear},
		} {
			parent.mode = tc.mode
			backend.Begin(float32(30*scale), float32(10*scale), float32(scale))
			backend.Clear(Color{})
			paintWidget(outer, newPainter(backend, geometry.Rect(0, 0, 30, 10)))
			backend.End()
			for x, want := range map[int]color.RGBA{1: clear, 6: tc.left, 12: red, 17: blue, 24: tc.right, 29: clear} {
				if got := color.RGBAModel.Convert(out.image.At(x*scale, 5*scale)); got != want {
					t.Fatalf("倍率 %d，模式 %d，x=%d：得到 %v，期望 %v", scale, tc.mode, x, got, want)
				}
			}
		}
	}
}

type testClipPanel struct {
	painterTestWidget
	clip        geometry.Rectangle
	clipQueries int
}

func (p *testClipPanel) AddChild(child Widget) { p.WidgetBase.AddChild(p, child) }

func (p *testClipPanel) ChildrenClipRect() geometry.Rectangle {
	p.clipQueries++
	return p.clip
}

func TestChildrenClipperModes(t *testing.T) {
	bounds := geometry.Rect(0, 0, 80, 60)
	root := newPainterTestWidget(nil)
	root.mode = ClipChildren
	root.Arrange(bounds)
	target := geometry.Rect(0, 0, 100, 100)
	allocated := geometry.Rect(10, 20, 40, 30)
	local := geometry.Rect(2.25, 3.5, 25, 15)
	inset := geometry.Rect(12.25, 23.5, 25, 15)
	panel := new(testClipPanel)
	root.AddChild(panel)
	panel.Arrange(allocated)
	panel.paint = func(p Painter) {
		p.FillRect(local, graphics.RGB(255, 0, 0))
		p.SetClipRect(geometry.Rect(0, 0, 1, 1))
	}
	for range 2 {
		child := newPainterTestWidget(func(p Painter) {
			p.SetClipRect(geometry.Rect(-100, -100, 300, 300))
			p.FillRect(geometry.Rectangle{Size: allocated.Size}, graphics.RGB(0, 0, 255))
		})
		child.Arrange(geometry.Rect(0, 0, 40, 30))
		panel.AddChild(child)
	}
	for _, tc := range []struct {
		mode                 ClipMode
		rect, self, children geometry.Rectangle
		queries              int
	}{
		{ClipNone, local, bounds, bounds, 0},
		{ClipSelf, local, allocated, bounds, 0},
		{ClipChildren, local, bounds, inset, 1},
		{ClipAll, local, allocated, inset, 1},
		{ClipAll, geometry.Rect(-10, -10, 80, 60), allocated, allocated, 1},
		{ClipChildren, geometry.Rect(-5, 2, 10, 40), bounds, geometry.Rect(10, 22, 5, 28), 1},
	} {
		panel.mode, panel.clip, panel.clipQueries = tc.mode, tc.rect, 0
		backend := new(recordingPainterBackend)
		paintWidget(root, newPainter(backend, target))
		fills := backend.fills
		if panel.clipQueries != tc.queries || len(fills) != 3 || fills[0].clip != tc.self ||
			fills[1].clip != tc.children || fills[2].clip != tc.children {
			t.Fatalf("模式 %v，局部裁剪 %v：查询 %d 次，绘制 %v", tc.mode, tc.rect, panel.clipQueries, fills)
		}
	}
	nan, inf := float32(math.NaN()), float32(math.Inf(1))
	panel.mode = ClipChildren
	for _, r := range []geometry.Rectangle{
		{}, geometry.Rect(0, 0, -1, 12), geometry.Rect(40, 0, 10, 30),
		geometry.Rect(nan, 0, 8, 8), geometry.Rect(0, -inf, 8, 8),
		geometry.Rect(0, 0, inf, 8), geometry.Rect(0, 0, 8, nan),
	} {
		panel.clip = r
		backend := new(recordingPainterBackend)
		paintWidget(root, newPainter(backend, target))
		if len(backend.fills) != 1 || backend.fills[0].clip != bounds {
			t.Fatalf("空或非法裁剪 %v 应只绘制父控件，实际 %v", r, backend.fills)
		}
	}
}

func TestChildrenClipperNestedDrawing(t *testing.T) {
	out := new(transparentFrame)
	backend, err := software.NewPainter(out)
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Destroy()
	w := testWindowWithSurface(&window{surfaceBase: surfaceBase{rootBase: rootBase{
		width: 64, height: 48, pixelWidth: 128, pixelHeight: 96, transparent: true, painter: backend,
	}}})
	outer, inner := new(testClipPanel), new(testClipPanel)
	outer.mode, inner.mode = ClipChildren, ClipAll
	outer.clip = geometry.Rect(12, 0, 30, 48)
	inner.clip = geometry.Rect(2, 4, 32, 16)
	zoom := NewZoom()
	zoom.SetScale(1.5)
	zoom.SetChild(inner)
	outer.AddChild(zoom)
	child := newPainterTestWidget(func(p Painter) {
		p.SetClipRect(geometry.Rect(-100, -100, 200, 200))
		p.FillRect(geometry.Rect(0, 0, 40, 24), graphics.RGBA(0, 0, 255, 128))
	})
	inner.AddChild(child)
	w.SetWidget(outer)
	defer w.SetWidget(nil)
	outer.Arrange(geometry.Rect(0, 0, 64, 48))
	zoom.Arrange(geometry.Rect(2, 4, 60, 36))
	child.Arrange(geometry.Rect(0, 0, 40, 24))
	original := child.Snapshot().Bounds
	// 内层经 Zoom 映射到 [5,53)×[10,34)，再由外层限制横向范围。
	// 在各边内外的整数像素中心检查预乘 sRGB RGBA8，无抗锯齿误差。
	blue := color.RGBA{B: 128, A: 128}
	clear := color.RGBA{}
	check := func(img image.Image, x, y int, want color.RGBA) {
		t.Helper()
		if got := color.RGBAModel.Convert(img.At(x, y)); got != want {
			t.Fatalf("像素 (%d,%d)=%v，期望 %v", x, y, got, want)
		}
	}
	w.drawFrame(outer, style.Style{})
	for _, xy := range [][2]int{{24, 20}, {83, 67}} {
		check(out.image, xy[0], xy[1], blue)
	}
	for _, xy := range [][2]int{{23, 40}, {84, 40}, {40, 19}, {40, 68}} {
		check(out.image, xy[0], xy[1], clear)
	}
	if !IsDrawable(child) || testing.AllocsPerRun(100, func() { _ = IsDrawable(child) }) != 0 {
		t.Fatal("祖先裁剪下可绘制性错误或查询发生堆分配")
	}
	// 两个边界映射到同一物理像素，但逻辑上仍有间隙。
	outer.clip = geometry.Rect(0, 0, 5.125, 48)
	inner.clip = geometry.Rect(2.25, 4, 32, 16)
	w.layoutDirty, w.paintDirty = false, false
	if err := outer.Root().RequestPaint(); err != nil || !w.paintDirty || w.layoutDirty {
		t.Fatalf("仅改变裁剪时应无需布局即可重绘：%v", err)
	}
	w.drawFrame(outer, style.Style{})
	if IsDrawable(child) || child.paints != 1 || !child.Snapshot().Visible || child.Snapshot().Bounds != original {
		t.Fatal("裁空后仍绘制或改变了子项语义")
	}
	if Pick(outer, geometry.Point{X: 20, Y: 20}) != child {
		t.Fatal("绘制裁剪改变了普通命中范围")
	}
	check(out.image, 40, 40, clear)
	w.paintDirty = false
	child.RequestPaint()
	if w.paintDirty {
		t.Fatal("稳定裁空的后代不应请求重绘")
	}
	// 独立渲染内层时忽略外层和祖先 Zoom，但保留内层对后代的裁剪。
	img, err := RenderWidget(inner, 1)
	if err != nil {
		t.Fatal(err)
	}
	check(img, 1, 10, clear)
	check(img, 10, 10, blue)
	if IsDrawable(child) {
		t.Fatal("离屏绘制改变了屏幕可绘制性")
	}
	outer.clip = geometry.Rect(0, 0, 64, 48)
	if err := outer.Root().RequestPaint(); err != nil {
		t.Fatal(err)
	}
	w.drawFrame(outer, style.Style{})
	check(out.image, 40, 40, blue)
	if !IsDrawable(child) || child.Snapshot().Bounds != original {
		t.Fatal("恢复裁剪失败或改变了布局")
	}
}

func TestClipModeEmptyAllocationSkipsSubtree(t *testing.T) {
	w := testWindowWithSurface(&window{surfaceBase: surfaceBase{rootBase: rootBase{width: 40, height: 40, painter: new(recordingPainterBackend)}}})
	root := new(painterTestContainer)
	parent, child := newPainterTestWidget(nil), newPainterTestWidget(nil)
	root.AddChild(parent)
	parent.AddChild(child)
	w.SetWidget(root)
	t.Cleanup(func() { w.SetWidget(nil) })
	root.Arrange(geometry.Rect(0, 0, 40, 40))
	// 即使子控件仍保留正尺寸，空分配的祖先也应阻止整个子树绘制。
	child.Arrange(geometry.Rect(0, 0, 8, 8))
	for _, mode := range []ClipMode{ClipNone, ClipSelf, ClipChildren, ClipAll} {
		parent.mode = mode
		for _, size := range []geometry.Size{{Height: 12}, {Width: 12}, {}, {Width: 12, Height: 12}} {
			parent.Arrange(geometry.Rectangle{Size: size})
			parent.paints, child.paints = 0, 0
			w.drawFrame(root, style.Style{})
			want := size.Width > 0 && size.Height > 0
			if IsDrawable(parent) != want || IsDrawable(child) != want || (parent.paints > 0) != want || (child.paints > 0) != want {
				t.Fatalf("模式 %d，分配 %v：自身与后代查询 %v/%v，绘制次数 %d/%d", mode, size, IsDrawable(parent), IsDrawable(child), parent.paints, child.paints)
			}
		}
	}
}

func TestClipModeDrawableAndInvalidation(t *testing.T) {
	w := testWindowWithSurface(&window{surfaceBase: surfaceBase{rootBase: rootBase{width: 40, height: 40, painter: new(recordingPainterBackend)}}})
	root := new(painterTestContainer)
	parent, child := newPainterTestWidget(nil), newPainterTestWidget(nil)
	root.AddChild(parent)
	parent.AddChild(child)
	w.SetWidget(root)
	t.Cleanup(func() { w.SetWidget(nil) })
	root.Arrange(geometry.Rect(0, 0, 40, 40))
	parent.Arrange(geometry.Rect(50, 0, 10, 10))
	parent.overflow.Left = 20 // 自身离屏时仍有声明的绘制范围进入窗口。
	child.Arrange(geometry.Rect(-50, 0, 10, 10))
	child.mode = ClipSelf
	w.drawFrame(root, style.Style{})
	for _, tc := range []struct {
		mode        ClipMode
		self, child bool
	}{
		{ClipSelf, false, true}, {ClipChildren, true, false}, {ClipAll, false, false}, {ClipNone, true, true},
	} {
		parent.paints, child.paints = 0, 0
		w.layoutDirty, w.paintDirty = false, false
		parent.changeClip(tc.mode | 0x80)
		if parent.ClipMode() != tc.mode || !w.paintDirty || w.layoutDirty {
			t.Fatalf("模式切换应仅重绘，模式 %v", tc.mode)
		}
		w.drawFrame(root, style.Style{})
		if IsDrawable(parent) != tc.self || IsDrawable(child) != tc.child || (parent.paints != 0) != tc.self || (child.paints != 0) != tc.child {
			t.Fatalf("模式 %d：自身与后代查询 %v/%v，绘制次数 %d/%d", tc.mode, IsDrawable(parent), IsDrawable(child), parent.paints, child.paints)
		}
		w.paintDirty = false
		parent.changeClip(tc.mode)
		if w.paintDirty {
			t.Fatal("相同模式不应再次请求绘制")
		}
	}
}

// 主体完全位于视口右侧，硬阴影向左偏移到视口内。使用预乘 RGBA8，
// 在远离边界的实色与透明处精确采样，同时验证祖先裁剪不可突破。
func TestClipModeShadowOutsideAllocation(t *testing.T) {
	out := new(transparentFrame)
	backend, err := software.NewPainter(out)
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Destroy()
	viewport := newPainterTestWidget(nil)
	viewport.mode = ClipChildren
	viewport.Arrange(geometry.Rect(4, 0, 8, 10))
	box := newPainterTestWidget(func(p Painter) {
		p.DrawBoxShadow(geometry.Rect(0, 0, 10, 10), geometry.CornerRadius{}, graphics.BoxShadow{Color: graphics.RGB(255, 0, 0), Offset: geometry.Point{X: -14}})
	})
	box.overflow.Left = 14
	box.Arrange(geometry.Rect(12, 0, 10, 10))
	viewport.AddChild(box)
	for _, mode := range []ClipMode{ClipNone, ClipSelf} {
		box.mode = mode
		backend.Begin(32, 10, 1)
		backend.Clear(Color{})
		paintWidget(viewport, newPainter(backend, geometry.Rect(0, 0, 32, 10)))
		backend.End()
		want := color.RGBA{}
		if mode == ClipNone {
			want = color.RGBA{R: 255, A: 255}
		}
		if got := color.RGBAModel.Convert(out.image.At(8, 5)); got != want {
			t.Fatalf("模式 %v 的阴影像素 %v，期望 %v", mode, got, want)
		}
		if _, _, _, a := out.image.At(2, 5).RGBA(); a != 0 {
			t.Fatal("阴影突破祖先裁剪")
		}
	}
}

// 逐层越过普通容器，只有声明的外扩进入视口。改变外扩后必须清掉旧画面。
func TestPaintBoundsOverflowAndInvalidation(t *testing.T) {
	out := new(transparentFrame)
	backend, err := software.NewPainter(out)
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Destroy()
	w := testWindowWithSurface(&window{surfaceBase: surfaceBase{rootBase: rootBase{width: 64, height: 24, painter: backend, transparent: true}}})
	viewport := &painterTestWidget{mode: ClipChildren}
	parent := newPainterTestWidget(nil)
	middle := newPainterTestWidget(nil)
	child := newPainterTestWidget(func(p Painter) {
		p.FillRect(geometry.Rect(-32, 0, 40, 8), graphics.RGB(255, 0, 0))
	})
	viewport.AddChild(parent)
	parent.AddChild(middle)
	middle.AddChild(child)
	w.SetWidget(viewport)
	t.Cleanup(func() { w.SetWidget(nil) })
	viewport.Arrange(geometry.Rect(8, 0, 24, 20))
	parent.Arrange(geometry.Rect(40, 0, 10, 10))
	middle.Arrange(geometry.Rect(2, 0, 8, 8))
	child.Arrange(geometry.Rect(0, 0, 8, 8))
	child.overflow.Left = 32
	w.drawFrame(viewport, style.Style{})
	if parent.paints != 0 || middle.paints != 0 || child.paints != 1 || !IsDrawable(child) || IsDrawable(parent) {
		t.Fatalf("祖先不得按自身范围裁掉后代：%d/%d/%d", parent.paints, middle.paints, child.paints)
	}
	// 预乘 sRGB RGBA8，x=24 在红色实心内部，x=36 超出视口，避开 AA 边界，精确比较。
	pixel := func(x int) color.RGBA { return color.RGBAModel.Convert(out.image.At(x, 4)).(color.RGBA) }
	if pixel(24) != (color.RGBA{R: 255, A: 255}) || pixel(36) != (color.RGBA{}) {
		t.Fatalf("视口内外像素 %v %v", pixel(24), pixel(36))
	}
	if Pick(viewport, geometry.Point{X: 16, Y: 4}) == child || child.Snapshot().Bounds != geometry.Rect(50, 0, 8, 8) {
		t.Fatal("外扩改变了命中或语义范围")
	}
	child.overflow = geometry.Insets{}
	child.paint = nil
	w.layoutDirty, w.paintDirty = false, false
	if IsDrawable(child) {
		t.Fatal("外扩已移除仍可绘制")
	}
	child.RequestPaint()
	if !w.paintDirty {
		t.Fatal("范围收缩漏掉清除旧像素所需的重绘")
	}
	w.drawFrame(viewport, style.Style{})
	if pixel(24) != (color.RGBA{}) || child.paints != 1 {
		t.Fatal("未清除旧像素或重复绘制离屏控件")
	}
	w.paintDirty = false
	if _, err := RenderWidget(child, 1.25); err != nil {
		t.Fatal(err)
	}
	child.RequestPaint()
	if w.paintDirty || child.paints != 2 {
		t.Fatal("离屏渲染污染了屏幕绘制记录")
	}
	child.overflow.Left = 32
	child.RequestPaint()
	if !w.paintDirty {
		t.Fatal("范围扩展后未请求绘制")
	}
	middle.mode = ClipChildren
	w.drawFrame(viewport, style.Style{})
	if IsDrawable(child) || child.paints != 2 {
		t.Fatal("外扩突破了完全离屏的裁剪祖先")
	}
}

func TestPaintBoundsCullsWithoutChangingClip(t *testing.T) {
	backend := new(recordingPainterBackend)
	viewport := &painterTestWidget{mode: ClipChildren}
	viewport.Arrange(geometry.Rect(10.25, 5, 40, 30))
	inside, partial, outside := newPainterTestWidget(fillAt(0)), newPainterTestWidget(fillAt(0)), newPainterTestWidget(fillAt(0))
	clipped := &painterTestWidget{mode: ClipSelf, overflow: geometry.UniformInsets(200)}
	for _, c := range []*painterTestWidget{inside, partial, outside, clipped} {
		viewport.AddChild(c)
	}
	inside.Arrange(geometry.Rect(5, 5, 10, 10))
	partial.Arrange(geometry.Rect(-5, 5, 10, 10))
	outside.Arrange(geometry.Rect(60, 5, 10, 10))
	clipped.Arrange(outside.Rect())
	paintWidget(viewport, newPainter(backend, geometry.Rect(0, 0, 120, 60)))
	if len(backend.fills) != 2 || outside.paints != 0 || clipped.paints != 0 || inside.queries != 0 || partial.queries != 0 || clipped.queries != 0 || outside.queries != 1 {
		t.Fatalf("绘制次数 %d，范围查询 %d/%d/%d/%d", len(backend.fills), inside.queries, partial.queries, outside.queries, clipped.queries)
	}
	for _, f := range backend.fills {
		if f.clip != viewport.Rect() {
			t.Fatalf("剔除改变了实际裁剪：%v", f.clip)
		}
	}
}

func TestPaintBoundsZoomAndOverlay(t *testing.T) {
	viewport := &painterTestWidget{mode: ClipChildren}
	viewport.Arrange(geometry.Rect(0, 0, 40, 30))
	zoom := NewZoom()
	zoom.SetScale(2)
	child := newPainterTestWidget(fillAt(0))
	zoom.SetChild(child)
	viewport.AddChild(zoom)
	zoom.Arrange(geometry.Rect(10, 0, 80, 30))
	child.Arrange(geometry.Rect(20, 0, 5, 5))
	child.overflow.Left = 7
	backend := new(recordingPainterBackend)
	p := newPainter(backend, geometry.Rect(0, 0, 100, 50))
	p.deviceScale = 1.25
	// 子项原点为 50，外扩后的左边界为 36，进入 [0,40)。
	paintWidget(viewport, p)
	if child.paints != 1 || backend.fills[0].clip != viewport.Rect() {
		t.Fatalf("缩放后错误剔除或裁剪：%v", backend.fills)
	}
	p.targetOrigin = geometry.Point{X: 70}
	p.targetClip = p.bounds
	// 浮层向右移 70，外扩后仍然在实际输出范围以外。
	paintWidget(viewport, p)
	if child.paints != 1 {
		t.Fatal("没有考虑 Overlay 的目标偏移与裁剪")
	}
	child.overflow.Left = 12
	paintWidget(viewport, p)
	if child.paints != 2 || backend.fills[1].clip != geometry.Rect(70, 0, 30, 30) {
		t.Fatalf("外扩进入实际目标后绘制错误：%v", backend.fills)
	}
}

func TestPaintBoundsFractionalClip(t *testing.T) {
	// 裁剪右缘为 10.25，物理包络到 11。非对齐图形从 10.375 开始，
	// 预乘 sRGB RGBA8 中第 10 列仍应有红色覆盖。只验证覆盖与预乘关系。
	out := new(transparentFrame)
	backend, err := software.NewPainter(out)
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Destroy()
	parent := &painterTestWidget{mode: ClipChildren}
	parent.Arrange(geometry.Rect(0, 0, 10.25, 8))
	child := newPainterTestWidget(func(p Painter) {
		p.SetPixelSnap(PixelSnapNone)
		p.FillRect(geometry.Rect(0, 0, 5, 8), graphics.RGB(255, 0, 0))
	})
	child.Arrange(geometry.Rect(10.375, 0, 5, 8))
	parent.AddChild(child)
	backend.Begin(20, 10, 1)
	backend.Clear(Color{})
	paintWidget(parent, newPainter(backend, geometry.Rect(0, 0, 20, 10)))
	backend.End()
	r, g, b, a := out.image.At(10, 3).RGBA()
	if a == 0 || r != a || g != 0 || b != 0 {
		t.Fatalf("漏掉共享边界像素：%v", out.image.At(10, 3))
	}
}
