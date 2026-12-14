package software

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/internal/diagnostic"
	"github.com/golang-gui/goui/platform/common"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/graphics/utils"
	"github.com/golang-gui/goui/platform/typography"
	"github.com/golang-gui/scanFT"
)

type testDrawer struct {
	result image.Image
}

// 诊断只计操作，不改变像素输出、Update 时机或延迟释放；失败与幂等调用不重复计数。
func TestDiagnosticResourceCountsPreservePixelsAndLifetime(t *testing.T) {
	render := func(capture bool) ([]byte, diagnostic.Values) {
		var session *diagnostic.Session
		if capture {
			var err error
			session, err = diagnostic.Start()
			if err != nil {
				t.Fatal(err)
			}
			defer session.Stop()
		}
		d := new(testDrawer)
		base, err := NewPainter(d)
		if err != nil {
			t.Fatal(err)
		}
		p := base.(*Painter)
		pixels := image.NewRGBA(image.Rect(0, 0, 2, 2))
		for i := range pixels.Pix {
			pixels.Pix[i] = 255
		}
		img, err := p.NewImage(pixels)
		if err != nil {
			t.Fatal(err)
		}
		p.Begin(16, 16, 1)
		p.Clear(graphics.Color{})
		if err := img.Update(pixels); err != nil {
			t.Fatal(err)
		}
		p.DrawImage(graphics.Rect(2, 3, 8, 8), img)
		img.Destroy()
		img.Destroy()
		if len(p.images) != 1 {
			t.Fatal("诊断改变了帧内延迟释放")
		}
		p.End()
		if len(p.images) != 0 {
			t.Fatal("End 未释放图像")
		}
		if err := img.Update(pixels); err == nil {
			t.Fatal("诊断允许更新已销毁资源")
		}
		if _, err := p.NewImage(nil); err == nil {
			t.Fatal("接受无效创建")
		}
		_, err = p.NewImage(pixels)
		if err != nil {
			t.Fatal(err)
		}
		r, g, b, a := d.result.At(3, 4).RGBA()
		if r != 65535 || g != 65535 || b != 65535 || a != 65535 {
			t.Fatal("验证场景未实际画出图像")
		}
		result := graphics.CopyToBitmap(d.result, graphics.PixelFormatRGBA, nil).Pixels
		p.Destroy()
		if session == nil {
			return result, diagnostic.Values{}
		}
		return result, session.Values()
	}
	a, _ := render(false)
	b, c := render(true)
	if !bytes.Equal(a, b) {
		t.Fatal("开启诊断改变像素")
	}
	if c[diagnostic.ImageCreate] != 2 || c[diagnostic.ImageUpdate] != 1 || c[diagnostic.ImageDestroy] != 2 || c[diagnostic.ImageBytes] != 48 {
		t.Fatal("成功操作、失败、销毁或字节计数错误", c)
	}
}

type testTextLayout struct {
	scale        float32
	logicalScale float32
	regions      []image.Rectangle
	bitmap       typography.TextBitmap
	rasterizes   int
	changed      signal.Signal0
	destroyed    signal.Signal0
	didDestroy   bool
}

func (l *testTextLayout) Destroy() {
	if l.didDestroy {
		return
	}
	l.didDestroy = true
	l.destroyed.Emit()
}
func (l *testTextLayout) Rasterize(scale float32, region image.Rectangle, _ []byte) (typography.TextBitmap, error) {
	l.scale = scale
	l.regions = append(l.regions, region)
	l.rasterizes++
	b := typography.TextBitmap{Width: region.Dx(), Height: region.Dy(), Stride: region.Dx() * 4}
	b.Pixels = make([]byte, b.Stride*b.Height)
	for y := max(0, region.Min.Y); y < min(l.bitmap.Height, region.Max.Y); y++ {
		for x := max(0, region.Min.X); x < min(l.bitmap.Width, region.Max.X); x++ {
			si, di := l.bitmap.PixOffset(x, y), b.PixOffset(x-region.Min.X, y-region.Min.Y)
			copy(b.Pixels[di:di+4], l.bitmap.Pixels[si:si+4])
		}
	}
	return b, nil
}
func (l *testTextLayout) ConnectChanged(fn func()) signal.Handle { return l.changed.Connect(fn) }
func (l *testTextLayout) ConnectDestroy(fn func()) signal.Handle { return l.destroyed.Connect(fn) }
func (*testTextLayout) Text() string                             { return "test" }
func (*testTextLayout) Format() typography.TextFormat            { return typography.TextFormat{} }
func (*testTextLayout) Size() (float32, float32)                 { return 0, 0 }
func (l *testTextLayout) SetSize(float32, float32)               { l.changed.Emit() }
func (l *testTextLayout) SetTextAlignment(typography.TextAlignment) {
	l.changed.Emit()
}
func (l *testTextLayout) SetWrapMode(typography.WrapMode) { l.changed.Emit() }
func (l *testTextLayout) SetTabWidth(float32)             { l.changed.Emit() }
func (l *testTextLayout) SetTextFont(int, int, typography.FontInfo) {
	l.changed.Emit()
}
func (l *testTextLayout) SetTextColor(int, int, color.Color)                 { l.changed.Emit() }
func (l *testTextLayout) SetUnderline(int, int, bool)                        { l.changed.Emit() }
func (l *testTextLayout) SetStrikethrough(int, int, bool)                    { l.changed.Emit() }
func (l *testTextLayout) SetPlaceholder(int, *typography.PlaceholderMetrics) { l.changed.Emit() }
func (l *testTextLayout) MeasureSize() (float32, float32) {
	scale := l.logicalScale
	if scale == 0 {
		scale = 1
	}
	return float32(l.bitmap.Width) / scale, float32(l.bitmap.Height) / scale
}
func (*testTextLayout) MeasureMetrics() ([]typography.TextLine, []typography.TextCluster) {
	return nil, nil
}

func TestLinearGradientPixels(t *testing.T) {
	img := renderGradient(t, graphics.LinearGradient{
		Start:      graphics.Point{X: 0.5},
		End:        graphics.Point{X: 9.5},
		StartColor: graphics.RGB(255, 0, 0),
		EndColor:   graphics.RGB(0, 0, 255),
	})

	assertColorNear(t, img.At(0, 0), color.RGBA{R: 255, A: 255}, 1)
	assertColorNear(t, img.At(9, 0), color.RGBA{B: 255, A: 255}, 1)
	assertColorNear(t, img.At(5, 0), color.RGBA{R: 113, B: 142, A: 255}, 2)
}

func TestLinearGradientTransformAndDegeneratePoint(t *testing.T) {
	var d testDrawer
	painter, err := NewPainter(&d)
	if err != nil {
		t.Fatal(err)
	}
	painter.Begin(20, 1, 1)
	painter.Clear(graphics.RGB(0, 0, 0))
	painter.SetTransform(geometry.Translate(5, 0))
	painter.FillRect(graphics.Rect(0, 0, 10, 1), graphics.LinearGradient{
		Start:      graphics.Point{},
		End:        graphics.Point{X: 10},
		StartColor: graphics.RGB(255, 0, 0),
		EndColor:   graphics.RGB(0, 0, 255),
	})
	painter.SetTransform(geometry.Identity())
	painter.FillRect(graphics.Rect(0, 0, 1, 1), graphics.LinearGradient{
		StartColor: graphics.RGB(0, 255, 0),
		EndColor:   graphics.RGB(0, 0, 255),
	})
	painter.End()

	assertColorNear(t, d.result.At(5, 0), color.RGBA{R: 242, B: 13, A: 255}, 3)
	assertColorNear(t, d.result.At(0, 0), color.RGBA{G: 255, A: 255}, 1)
}

func TestLinearGradientPremultipliedAlpha(t *testing.T) {
	color := interpolateGradientColor(graphics.RGBA(255, 0, 0, 255), graphics.RGBA(0, 0, 255, 0), 0.5)
	if color.A != 0.5 || color.R != 0.5 || color.G != 0 || color.B != 0 {
		t.Fatalf("unexpected premultiplied interpolation: %+v", color)
	}
}

func TestPainterTransformUsesLogicalCoordinatesAtHiDPI(t *testing.T) {
	var d testDrawer
	painter, err := NewPainter(&d)
	if err != nil {
		t.Fatal(err)
	}
	painter.Begin(40, 8, 2)
	painter.Clear(graphics.RGB(0, 0, 0))
	painter.SetTransform(geometry.Translate(3, 0))
	painter.FillRect(graphics.Rect(0, 0, 2, 2), graphics.RGB(255, 0, 0))
	painter.End()

	assertColorNear(t, d.result.At(5, 1), color.RGBA{A: 255}, 1)
	assertColorNear(t, d.result.At(6, 1), color.RGBA{R: 255, A: 255}, 1)
	assertColorNear(t, d.result.At(9, 3), color.RGBA{R: 255, A: 255}, 1)
	assertColorNear(t, d.result.At(10, 3), color.RGBA{A: 255}, 1)
}

func TestLinearGradientSharesHiDPITransformWithGeometry(t *testing.T) {
	var d testDrawer
	painter, err := NewPainter(&d)
	if err != nil {
		t.Fatal(err)
	}
	painter.Begin(40, 2, 2)
	painter.Clear(graphics.RGB(0, 0, 0))
	painter.SetTransform(geometry.Translate(3, 0))
	painter.FillRect(graphics.Rect(0, 0, 2, 1), graphics.LinearGradient{
		Start:      graphics.Point{},
		End:        graphics.Point{X: 2},
		StartColor: graphics.RGB(255, 0, 0),
		EndColor:   graphics.RGB(0, 0, 255),
	})
	painter.End()

	assertColorNear(t, d.result.At(6, 0), color.RGBA{R: 223, B: 32, A: 255}, 3)
	assertColorNear(t, d.result.At(9, 0), color.RGBA{R: 32, B: 223, A: 255}, 3)
}

func TestPainterRotatesRectGeometryInsteadOfBoundingBox(t *testing.T) {
	var d testDrawer
	painter, err := NewPainter(&d)
	if err != nil {
		t.Fatal(err)
	}
	painter.Begin(100, 100, 1)
	painter.Clear(graphics.RGB(0, 0, 0))
	painter.SetTransform(geometry.Translate(50, 50).Rotate(45))
	painter.FillRect(graphics.Rect(0, 0, 20, 10), graphics.RGB(255, 0, 0))
	painter.End()

	// 顺时针45度后，局部(10,4)约落在(54,60)，局部(23,5)约落在(63,70)。
	assertColorNear(t, d.result.At(54, 60), color.RGBA{R: 255, A: 255}, 1)
	assertColorNear(t, d.result.At(63, 70), color.RGBA{A: 255}, 1)
}

func TestStrokePrimitivesApplyWidthBeforeBuildingPath(t *testing.T) {
	tests := []struct {
		name string
		draw func(graphics.Painter)
	}{
		{
			name: "rectangle",
			draw: func(p graphics.Painter) {
				p.DrawRect(graphics.Rect(8, 6, 16, 21), 4, graphics.RGB(255, 255, 255))
			},
		},
		{
			name: "rounded rectangle",
			draw: func(p graphics.Painter) {
				p.DrawRoundRect(graphics.Rect(8, 6, 16, 21), 4, 4, graphics.RGB(255, 255, 255))
			},
		},
		{
			name: "ellipse",
			draw: func(p graphics.Painter) {
				p.DrawEllipse(graphics.Point{X: 16, Y: 16.5}, 8, 8, 4, graphics.RGB(255, 255, 255))
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			img := renderPainter(t, 32, 33, 1, geometry.Identity(), graphics.Rectangle{}, test.draw)
			assertAlphaRange(t, img.At(5, 16), 0, 5)
			assertAlphaRange(t, img.At(6, 16), 250, 255)
			assertAlphaRange(t, img.At(9, 16), 250, 255)
			assertAlphaRange(t, img.At(10, 16), 0, 5)
		})
	}
}

func TestStrokeWidthDoesNotLeakBetweenDrawCalls(t *testing.T) {
	img := renderPainter(t, 48, 32, 1, geometry.Identity(), graphics.Rectangle{}, func(p graphics.Painter) {
		p.DrawRect(graphics.Rect(8, 6, 12, 20), 6, graphics.RGB(255, 255, 255))
		p.DrawRect(graphics.Rect(32, 6, 12, 20), 2, graphics.RGB(255, 255, 255))
	})

	assertAlphaRange(t, img.At(29, 16), 0, 5)
	assertAlphaRange(t, img.At(30, 16), 0, 5)
	assertAlphaRange(t, img.At(31, 16), 250, 255)
	assertAlphaRange(t, img.At(32, 16), 250, 255)
}

func TestStrokeWidthUsesPhysicalPixelsAtHiDPI(t *testing.T) {
	img := renderPainter(t, 48, 40, 2, geometry.Identity(), graphics.Rectangle{}, func(p graphics.Painter) {
		p.DrawRect(graphics.Rect(4.5, 3, 12, 14), 1, graphics.RGB(255, 255, 255))
	})

	assertAlphaRange(t, img.At(7, 20), 0, 5)
	assertAlphaRange(t, img.At(8, 20), 250, 255)
	assertAlphaRange(t, img.At(9, 20), 250, 255)
	assertAlphaRange(t, img.At(10, 20), 0, 5)
}

func TestDrawTextLayoutUsesTransformRasterScaleAndLogicalSize(t *testing.T) {
	pixels := make([]byte, 6*3*4)
	for i := 0; i < len(pixels); i += 4 {
		pixels[i], pixels[i+3] = 255, 255
	}
	layout := &testTextLayout{bitmap: typography.TextBitmap{
		Width: 6, Height: 3, Stride: 6 * 4, Pixels: pixels,
	}, logicalScale: 3}
	var d testDrawer
	painter, err := NewPainter(&d)
	if err != nil {
		t.Fatal(err)
	}

	painter.Begin(30, 20, 2)
	painter.Clear(graphics.Color{})
	painter.SetTransform(geometry.Translate(2, 2).Scale(1.5, 1.5))
	painter.DrawTextLayout(graphics.Point{}, layout)
	painter.End()

	if math.Abs(float64(layout.scale-3)) > 1e-5 {
		t.Fatalf("text raster scale = %v, want 3", layout.scale)
	}
	assertAlphaRange(t, d.result.At(9, 5), 250, 255)
	assertAlphaRange(t, d.result.At(10, 5), 0, 0)
}

func TestDrawTextLayoutCachesImageAcrossPositionsAndFrames(t *testing.T) {
	pixels := make([]byte, 4*2*4)
	for i := 0; i < len(pixels); i += 4 {
		pixels[i], pixels[i+3] = 255, 255
	}
	layout := &testTextLayout{bitmap: typography.TextBitmap{
		Width: 4, Height: 2, Stride: 4 * 4, Pixels: pixels,
	}}
	var d testDrawer
	base, err := NewPainter(&d)
	if err != nil {
		t.Fatal(err)
	}
	painter := base.(*Painter)
	defer painter.Destroy()

	painter.Begin(40, 20, 1)
	painter.Clear(graphics.Color{})
	painter.DrawTextLayout(graphics.Point{}, layout)
	painter.DrawTextLayout(graphics.Point{X: 10}, layout)
	painter.End()

	painter.Begin(40, 20, 1)
	painter.Clear(graphics.Color{})
	painter.SetTransform(geometry.Translate(3, 2))
	painter.DrawTextLayout(graphics.Point{X: 4}, layout)
	painter.End()

	if layout.rasterizes != 1 {
		t.Fatalf("stable layout rasterized %d times, want 1", layout.rasterizes)
	}
	if len(painter.images) != 1 {
		t.Fatalf("cached image count = %d, want 1", len(painter.images))
	}

	layout.SetSize(20, 10)
	if len(painter.images) != 0 {
		t.Fatalf("changed layout retained %d images", len(painter.images))
	}
	painter.Begin(40, 20, 1)
	painter.DrawTextLayout(graphics.Point{}, layout)
	painter.End()
	if layout.rasterizes != 2 {
		t.Fatalf("changed layout rasterized %d times, want 2", layout.rasterizes)
	}

	layout.Destroy()
	if len(painter.images) != 0 {
		t.Fatalf("destroyed layout retained %d images", len(painter.images))
	}
}

func TestDrawTextLayoutDefersFrameInvalidationAndSupportsMultiplePainters(t *testing.T) {
	pixels := make([]byte, 2*2*4)
	for i := 0; i < len(pixels); i += 4 {
		pixels[i+1], pixels[i+3] = 255, 255
	}
	layout := &testTextLayout{bitmap: typography.TextBitmap{
		Width: 2, Height: 2, Stride: 2 * 4, Pixels: pixels,
	}}
	var firstDrawer, secondDrawer testDrawer
	firstBase, _ := NewPainter(&firstDrawer)
	secondBase, _ := NewPainter(&secondDrawer)
	first := firstBase.(*Painter)
	second := secondBase.(*Painter)
	defer first.Destroy()
	defer second.Destroy()

	first.Begin(10, 10, 1)
	first.DrawTextLayout(graphics.Point{}, layout)
	oldImage, ok := first.textImages.Lookup(layout, 1, layout.regions[0])
	if !ok {
		t.Fatal("first painter did not cache the layout")
	}
	layout.SetTextAlignment(typography.TextAlignCenter)
	if !oldImage.(*imageResource).pendingDestroy {
		t.Fatal("frame-active invalidation destroyed or retained the old cache entry")
	}
	first.DrawTextLayout(graphics.Point{}, layout)
	if len(first.images) != 2 {
		t.Fatalf("active frame image count = %d, want old and replacement", len(first.images))
	}
	first.End()
	if !oldImage.(*imageResource).destroyed || len(first.images) != 1 {
		t.Fatal("pending text image was not released after End")
	}

	second.Begin(10, 10, 1)
	second.DrawTextLayout(graphics.Point{}, layout)
	second.End()
	if len(first.images) != 1 || len(second.images) != 1 {
		t.Fatalf("independent cache sizes = %d, %d, want 1, 1", len(first.images), len(second.images))
	}

	layout.Destroy()
	if len(first.images) != 0 || len(second.images) != 0 {
		t.Fatalf("layout destroy cache sizes = %d, %d, want 0, 0", len(first.images), len(second.images))
	}
}

// 在预乘RGBA图像内部采样两个不对称标记；远离边缘，整数90度无需抗锯齿容差。
func TestPainterRotationFollowsScreenDirection(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		for _, tc := range []struct {
			degrees    float32
			red, green image.Point
		}{
			{90, image.Pt(32, 42), image.Pt(44, 32)},
			{-90, image.Pt(32, 22), image.Pt(20, 32)},
		} {
			t.Run(fmt.Sprintf("scale=%g/degrees=%g", scale, tc.degrees), func(t *testing.T) {
				p, err := NewPainter(&testDrawer{})
				if err != nil {
					t.Fatal(err)
				}
				defer p.Destroy()
				img, err := p.RenderImage(int(80*scale), int(80*scale), scale, func() {
					p.Clear(graphics.Color{})
					p.SetTransform(geometry.Translate(32, 32).Rotate(tc.degrees))
					p.SetClipRect(graphics.Rect(10, 10, 50, 50))
					p.FillRect(graphics.Rect(8, -2, 4, 4), graphics.RGBA(255, 0, 0, 128))
					p.FillRect(graphics.Rect(-2, -14, 4, 4), graphics.RGB(0, 255, 0))
				})
				if err != nil {
					t.Fatal(err)
				}
				for _, sample := range []struct {
					point image.Point
					want  color.RGBA
				}{{tc.red, color.RGBA{R: 128, A: 128}}, {tc.green, color.RGBA{G: 255, A: 255}}} {
					x, y := int(float32(sample.point.X)*scale), int(float32(sample.point.Y)*scale)
					assertColorNear(t, img.At(x, y), sample.want, 0)
				}
			})
		}
	}
}

func TestDrawBitmapRotationUsesBilinearSampling(t *testing.T) {
	bitmap := graphics.MakeBitmap(0, 0, 4, 4, graphics.PixelFormatRGBA, nil)
	for y := 0; y < 4; y++ {
		for x := 0; x < 2; x++ {
			bitmap.SetPixel(x, y, 255, 255, 255, 255)
		}
	}

	var d testDrawer
	base, err := NewPainter(&d)
	if err != nil {
		t.Fatal(err)
	}
	painter := base.(*Painter)
	painter.Begin(24, 24, 1)
	painter.Clear(graphics.Color{})
	painter.SetTransform(geometry.Translate(10.5, 10.5).Rotate(30).Translate(-2, -2))
	painter.drawBitmap(graphics.Rect(0, 0, 4, 4), bitmap)
	painter.End()

	// Device pixel (10,10) maps to local (2,2), exactly halfway between the
	// opaque and transparent source columns. Nearest-neighbor sampling returned
	// zero here; bilinear sampling preserves an intermediate coverage value.
	assertAlphaRange(t, d.result.At(10, 10), 120, 136)
}

func TestSampleBitmapBilinearInterpolatesPremultipliedFormats(t *testing.T) {
	tests := []struct {
		name   string
		format graphics.PixelFormat
		pixels []byte
	}{
		{
			name:   "rgba",
			format: graphics.PixelFormatRGBA,
			pixels: []byte{128, 0, 0, 128, 0, 0, 0, 0},
		},
		{
			name:   "bgra",
			format: graphics.PixelFormatBGRA,
			pixels: []byte{0, 0, 128, 128, 0, 0, 0, 0},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bitmap := graphics.Bitmap{
				Width: 2, Height: 1, Stride: 8, Format: tt.format, Pixels: tt.pixels,
			}
			got := sampleBitmapBilinear(bitmap, 0.5, 0)
			want := color.RGBA{B: 64, A: 64}
			if got != want {
				t.Fatalf("midpoint color = %+v, want %+v", got, want)
			}

			got = sampleBitmapBilinear(bitmap, -0.5, 0)
			want = color.RGBA{B: 128, A: 128}
			if got != want {
				t.Fatalf("clamped edge color = %+v, want %+v", got, want)
			}
		})
	}
}

func TestPainterCompositesTransparentBrushAndPreservesClip(t *testing.T) {
	var d testDrawer
	painter, err := NewPainter(&d)
	if err != nil {
		t.Fatal(err)
	}
	painter.Begin(6, 2, 1)
	painter.Clear(graphics.RGB(0, 0, 255))
	painter.SetClipRect(graphics.Rect(2, 0, 2, 2))
	painter.FillRect(graphics.Rect(0, 0, 6, 2), graphics.RGBA(255, 0, 0, 128))
	painter.End()

	assertColorNear(t, d.result.At(1, 0), color.RGBA{B: 255, A: 255}, 1)
	assertColorNear(t, d.result.At(2, 0), color.RGBA{R: 128, B: 127, A: 255}, 2)
	assertColorNear(t, d.result.At(4, 0), color.RGBA{B: 255, A: 255}, 1)
}

func TestImageResourceSnapshotsReusesAndCompositesPixels(t *testing.T) {
	var d testDrawer
	painter, err := NewPainter(&d)
	if err != nil {
		t.Fatal(err)
	}
	src := image.NewNRGBA(image.Rect(3, 4, 5, 5))
	src.SetNRGBA(3, 4, color.NRGBA{R: 255, A: 128})
	src.SetNRGBA(4, 4, color.NRGBA{G: 255, A: 255})
	resource, err := painter.NewImage(src)
	if err != nil {
		t.Fatal(err)
	}
	defer resource.Destroy()
	if width, height := resource.Size(); width != 2 || height != 1 {
		t.Fatalf("resource size = %dx%d, want 2x1", width, height)
	}

	// NewImage snapshots the source. Later mutations must not affect rendering.
	src.SetNRGBA(3, 4, color.NRGBA{B: 255, A: 255})
	painter.Begin(4, 2, 1)
	painter.Clear(graphics.RGB(0, 0, 255))
	painter.SetClipRect(graphics.Rect(0, 0, 3, 2))
	painter.DrawImage(graphics.Rect(0, 0, 4, 2), resource)
	painter.End()

	assertColorNear(t, d.result.At(0, 0), color.RGBA{R: 128, B: 127, A: 255}, 1)
	// 像素中心映射到源 x=.75；预乘红/绿插值后，再与蓝色背景合成。
	assertColorNear(t, d.result.At(2, 0), color.RGBA{R: 32, G: 191, B: 32, A: 255}, 1)
	assertColorNear(t, d.result.At(3, 0), color.RGBA{B: 255, A: 255}, 1)
}

func TestDrawImageAlignedScaleUsesBilinear(t *testing.T) {
	p, err := NewPainter(new(testDrawer))
	if err != nil {
		t.Fatal(err)
	}
	defer p.Destroy()
	src := image.NewRGBA(image.Rect(0, 0, 2, 1))
	src.SetRGBA(0, 0, color.RGBA{A: 255})
	src.SetRGBA(1, 0, color.RGBA{255, 255, 255, 255})
	im, err := p.NewImage(src)
	if err != nil {
		t.Fatal(err)
	}
	defer im.Destroy()
	for _, snap := range []bool{false, true} {
		for _, x := range []float32{0, .25, .75} {
			result, err := p.RenderImage(40, 10, 1, func() {
				p.Clear(graphics.Color{})
				if snap {
					p.SetPixelSnap(graphics.PixelSnapPrefer)
				} else {
					p.SetPixelSnap(graphics.PixelSnapNone)
				}
				p.DrawImage(graphics.Rect(x, 0, 32, 8), im)
			})
			if err != nil {
				t.Fatal(err)
			}
			origin := float64(x)
			if snap {
				origin = math.Floor(origin + .5)
			}
			// 独立按设备像素中心映射源像素中心。显式开启只对齐原点，非 1:1 图片仍使用线性采样；
			// 关闭时保留原有 .25 DIP 小数采样覆盖，容差 1 仅覆盖 8 位预乘 sRGB 舍入。
			gray := uint8(math.Round(((16.5-origin)/16 - .5) * 255))
			assertColorNear(t, result.At(16, 4), color.RGBA{gray, gray, gray, 255}, 1)
		}
	}
}

func TestDrawImageSamplingGeometryAndPremultipliedAlpha(t *testing.T) {
	p, err := NewPainter(new(testDrawer))
	if err != nil {
		t.Fatal(err)
	}
	defer p.Destroy()
	src := image.NewRGBA(image.Rect(0, 0, 2, 2))
	pixels := [4]color.RGBA{{}, {R: 128, A: 128}, {G: 64, A: 64}, {B: 255, A: 255}}
	for i, c := range pixels {
		src.SetRGBA(i%2, i/2, c)
	}
	im, err := p.NewImage(src)
	if err != nil {
		t.Fatal(err)
	}
	defer im.Destroy()
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, mode := range []string{"aligned", "fractional", "mirror-x", "mirror-y", "shear"} {
			t.Run(fmt.Sprintf("%g/%s", scale, mode), func(t *testing.T) {
				transform := geometry.Identity()
				if mode == "fractional" {
					transform = geometry.Translate(.25, .25)
				}
				if mode == "mirror-x" {
					transform = geometry.Translate(24, 0).Scale(-1, 1)
				}
				if mode == "mirror-y" {
					transform = geometry.Translate(0, 24).Scale(1, -1)
				}
				if mode == "shear" {
					transform.A12 = .25
				}
				result, err := p.RenderImage(40, 32, scale, func() {
					p.Clear(graphics.Color{})
					// 本例核对原始仿射采样；默认起点对齐由独立用例覆盖。
					p.SetPixelSnap(graphics.PixelSnapNone)
					p.SetClipRect(graphics.Rect(6, 6, 14, 14))
					p.SetTransform(transform)
					p.DrawImage(graphics.Rect(4, 4, 16, 16), im)
				})
				if err != nil {
					t.Fatal(err)
				}
				// 独立反算设备像素中心，双线性仅作用于预乘的8位通道，
				// 不用 painter 的 inverse 或 sampler 生成预期。采样远离多边形边缘。
				for _, pos := range []image.Point{{9, 9}, {12, 12}, {15, 9}, {9, 15}} {
					x, y := int(float32(pos.X)*scale), int(float32(pos.Y)*scale)
					lx, ly := (float64(x)+.5)/float64(scale), (float64(y)+.5)/float64(scale)
					switch mode {
					case "fractional":
						lx -= .25
						ly -= .25
					case "mirror-x":
						lx = 24 - lx
					case "mirror-y":
						ly = 24 - ly
					case "shear":
						lx -= .25 * ly
					}
					tx, ty := min(1., max(0., (lx-4)/8-.5)), min(1., max(0., (ly-4)/8-.5))
					var out [4]uint8
					for channel := range 4 {
						var value float64
						for i, c := range pixels {
							weightX, weightY := 1-tx, 1-ty
							if i%2 == 1 {
								weightX = tx
							}
							if i/2 == 1 {
								weightY = ty
							}
							value += float64([4]uint8{c.R, c.G, c.B, c.A}[channel]) * weightX * weightY
						}
						out[channel] = uint8(math.Round(value))
					}
					assertColorNear(t, result.At(x, y), color.RGBA{out[0], out[1], out[2], out[3]}, 1)
				}
				assertColorNear(t, result.At(int(5*scale), int(10*scale)), color.RGBA{}, 0)
			})
		}
	}
}

func TestDrawImageAlignedOneToOnePreservesPixels(t *testing.T) {
	p, err := NewPainter(new(testDrawer))
	if err != nil {
		t.Fatal(err)
	}
	defer p.Destroy()
	src := image.NewRGBA(image.Rect(0, 0, 2, 2))
	colors := []color.RGBA{{R: 43, A: 57}, {G: 127, A: 128}, {B: 255, A: 255}, {}}
	for i, c := range colors {
		src.SetRGBA(i%2, i/2, c)
	}
	im, err := p.NewImage(src)
	if err != nil {
		t.Fatal(err)
	}
	defer im.Destroy()
	for _, mirror := range []bool{false, true} {
		result, err := p.RenderImage(4, 4, 1, func() {
			p.Clear(graphics.Color{})
			if mirror {
				p.SetTransform(geometry.Translate(2, 2).Scale(-1, -1))
			}
			p.DrawImage(graphics.Rect(0, 0, 2, 2), im)
		})
		if err != nil {
			t.Fatal(err)
		}
		for i, c := range colors {
			x, y := i%2, i/2
			if mirror {
				x, y = 1-x, 1-y
			}
			assertColorNear(t, result.At(x, y), c, 0)
		}
	}
}

func TestDrawImageOneToOneSnapsDeviceOrigin(t *testing.T) {
	p, err := NewPainter(new(testDrawer))
	if err != nil {
		t.Fatal(err)
	}
	defer p.Destroy()
	// 非零原点、父图 stride 及预乘 RGBA；透明与半透明硬边使重复滤波直接破坏断言。
	parent := image.NewRGBA(image.Rect(0, 0, 9, 8))
	src := parent.SubImage(image.Rect(2, 3, 6, 6)).(*image.RGBA)
	colors := [12]color.RGBA{
		{}, {R: 43, A: 57}, {G: 127, A: 128}, {B: 255, A: 255},
		{R: 255, A: 255}, {}, {B: 63, A: 64}, {R: 80, G: 30, A: 128},
		{G: 255, A: 255}, {B: 17, A: 31}, {}, {R: 255, G: 255, B: 255, A: 255},
	}
	for i, c := range colors {
		src.SetRGBA(2+i%4, 3+i/4, c)
	}
	im, err := p.NewImage(src)
	if err != nil {
		t.Fatal(err)
	}
	defer im.Destroy()
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, phase := range []float32{.21875, .5, -.5} {
			for _, clipped := range []bool{false, true} {
				for _, matte := range []color.RGBA{{}, {R: 20, G: 40, B: 60, A: 255}} {
					t.Run(fmt.Sprintf("scale=%g/phase=%g/clip=%v/alpha=%d", scale, phase, clipped, matte.A), func(t *testing.T) {
						transform := geometry.Translate(.37, -.13)
						result, err := p.RenderImage(20, 16, scale, func() {
							p.Clear(graphics.ColorOf(matte))
							p.SetTransform(transform)
							if clipped {
								p.SetClipRect(graphics.Rect(8.2/scale, 5.2/scale, 1/scale, 2/scale))
							}
							p.DrawImage(graphics.Rect((7+phase)/scale-transform.TX, (5+phase)/scale-transform.TY, 4/scale, 3/scale), im)
						})
						if err != nil {
							t.Fatal(err)
						}
						// 预期直接按已知物理起点及 SourceOver 计算，不调用对齐或采样 helper。
						left, top := int(math.Floor(float64(7+phase)+.5)), int(math.Floor(float64(5+phase)+.5))
						for y := range 16 {
							for x := range 20 {
								want := matte
								if x >= left && x < left+4 && y >= top && y < top+3 && (!clipped || x >= 8 && x < 10 && y >= 5 && y < 8) {
									c := colors[(y-top)*4+x-left]
									inv := uint32(255 - c.A)
									want = color.RGBA{
										R: c.R + uint8((uint32(matte.R)*inv+127)/255),
										G: c.G + uint8((uint32(matte.G)*inv+127)/255),
										B: c.B + uint8((uint32(matte.B)*inv+127)/255),
										A: c.A + uint8((uint32(matte.A)*inv+127)/255),
									}
								}
								// 容差 1 仅覆盖预乘合成舍入；透明底必须逐字节保留源像素。
								assertColorNear(t, result.At(x, y), want, uint8(matte.A/255))
							}
						}
					})
				}
			}
		}
	}
}

func TestImageResourceRejectsWrongPainterAndDestroyedResource(t *testing.T) {
	var firstDrawer, secondDrawer testDrawer
	first, _ := NewPainter(&firstDrawer)
	second, _ := NewPainter(&secondDrawer)
	resource, err := first.NewImage(image.NewRGBA(image.Rect(0, 0, 1, 1)))
	if err != nil {
		t.Fatal(err)
	}

	second.Begin(1, 1, 1)
	assertPanics(t, func() { second.DrawImage(graphics.Rect(0, 0, 1, 1), resource) })
	second.End()

	resource.Destroy()
	first.Begin(1, 1, 1)
	assertPanics(t, func() { first.DrawImage(graphics.Rect(0, 0, 1, 1), resource) })
	first.End()
}

func TestImageDestroyDuringActiveFrame(t *testing.T) {
	var d testDrawer
	painter, err := NewPainter(&d)
	if err != nil {
		t.Fatal(err)
	}
	resource, err := painter.NewImage(image.NewRGBA(image.Rect(0, 0, 1, 1)))
	if err != nil {
		t.Fatal(err)
	}

	painter.Begin(1, 1, 1)
	painter.DrawImage(graphics.Rect(0, 0, 1, 1), resource)
	assertPanics(t, func() { _ = resource.Update(image.NewRGBA(image.Rect(0, 0, 1, 1))) })
	resource.Destroy()
	resource.Destroy()
	native := resource.(*imageResource)
	if !native.destroyed || !native.pendingDestroy || native.bitmap.Pixels == nil || painter.(*Painter).pendingImages != 1 {
		t.Fatal("image must be invalidated immediately, with storage retained until End")
	}
	if err := resource.Update(image.NewRGBA(image.Rect(0, 0, 1, 1))); err == nil {
		t.Fatal("destroyed image accepted update")
	}
	assertPanics(t, func() { painter.DrawImage(graphics.Rect(0, 0, 1, 1), resource) })
	assertPanics(t, painter.Destroy)
	painter.End()

	resource.Destroy()
	if native := resource.(*imageResource); !native.destroyed || native.owner != nil {
		t.Fatal("image was not destroyed after the frame")
	}
}

func TestImageUpdateReusesStorageAndDetachesSource(t *testing.T) {
	var d testDrawer
	painter, err := NewPainter(&d)
	if err != nil {
		t.Fatal(err)
	}
	resource, err := painter.NewImage(image.NewRGBA(image.Rect(0, 0, 1, 1)))
	if err != nil {
		t.Fatal(err)
	}
	defer resource.Destroy()
	native := resource.(*imageResource)
	pixels := &native.bitmap.Pixels[0]

	src := image.NewNRGBA(image.Rect(4, 5, 5, 6))
	src.SetNRGBA(4, 5, color.NRGBA{G: 255, A: 255})
	if err := resource.Update(src); err != nil {
		t.Fatal(err)
	}
	if &native.bitmap.Pixels[0] != pixels {
		t.Fatal("same-size update replaced the software pixel storage")
	}
	src.SetNRGBA(4, 5, color.NRGBA{B: 255, A: 255})

	painter.Begin(1, 1, 1)
	painter.Clear(graphics.RGB(0, 0, 0))
	painter.DrawImage(graphics.Rect(0, 0, 1, 1), resource)
	painter.End()
	assertColorNear(t, d.result.At(0, 0), color.RGBA{G: 255, A: 255}, 1)

	if err := resource.Update(image.NewRGBA(image.Rect(0, 0, 2, 1))); err == nil {
		t.Fatal("size-changing update succeeded")
	}
}

func assertPanics(t *testing.T, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	fn()
}

func BenchmarkDrawImageStatic1024(b *testing.B) {
	var d testDrawer
	painter, err := NewPainter(&d)
	if err != nil {
		b.Fatal(err)
	}
	src := image.NewRGBA(image.Rect(0, 0, 1024, 1024))
	for i := 3; i < len(src.Pix); i += 4 {
		src.Pix[i] = 255
	}
	resource, err := painter.NewImage(src)
	if err != nil {
		b.Fatal(err)
	}
	defer resource.Destroy()
	painter.Begin(1024, 1024, 1)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		painter.DrawImage(graphics.Rect(0, 0, 1024, 1024), resource)
	}
	b.StopTimer()
	painter.End()
}

func BenchmarkDrawImageRotated256(b *testing.B) {
	var d testDrawer
	painter, err := NewPainter(&d)
	if err != nil {
		b.Fatal(err)
	}
	src := image.NewRGBA(image.Rect(0, 0, 256, 256))
	for i := 3; i < len(src.Pix); i += 4 {
		src.Pix[i] = 255
	}
	resource, err := painter.NewImage(src)
	if err != nil {
		b.Fatal(err)
	}
	defer resource.Destroy()

	painter.Begin(512, 512, 1)
	painter.SetTransform(geometry.Translate(256, 256).Rotate(15).Translate(-128, -128))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		painter.DrawImage(graphics.Rect(0, 0, 256, 256), resource)
	}
	b.StopTimer()
	painter.End()
}

func TestBoxShadowFullAndSingleBottomEdge(t *testing.T) {
	img := renderPainter(t, 40, 35, 1, geometry.Identity(), graphics.Rectangle{}, func(p graphics.Painter) {
		p.DrawBoxShadow(graphics.Rect(10, 10, 20, 10), geometry.UniformCornerRadius(3), graphics.BoxShadow{
			Color:      graphics.RGBA(255, 0, 0, 255),
			BlurRadius: 4,
		})
	})
	assertAlphaRange(t, img.At(20, 15), 250, 255)
	assertAlphaRange(t, img.At(20, 9), 90, 160)
	assertAlphaRange(t, img.At(20, 5), 0, 4)
	assertAlphaRange(t, img.At(5, 15), 0, 4)
	assertAlphaRange(t, img.At(20, 3), 0, 0)

	img = renderPainter(t, 40, 35, 1, geometry.Identity(), graphics.Rectangle{}, func(p graphics.Painter) {
		blur := float32(4)
		rect := graphics.Rect(10, 10, 20, 10)
		p.DrawBoxShadow(rect, geometry.UniformCornerRadius(2), graphics.BoxShadow{
			Color:        graphics.RGBA(0, 0, 0, 220),
			Offset:       graphics.Point{Y: blur},
			BlurRadius:   blur,
			SpreadRadius: -blur,
		})
		p.FillRect(rect, graphics.RGB(255, 255, 255))
	})
	assertAlphaRange(t, img.At(20, 22), 20, 210)
	assertAlphaRange(t, img.At(20, 8), 0, 2)
	assertAlphaRange(t, img.At(8, 15), 0, 7)
	assertAlphaRange(t, img.At(31, 15), 0, 7)
}

func TestBoxShadowCompositionClipTransformAndHiDPI(t *testing.T) {
	img := renderPainter(t, 60, 40, 1, geometry.Identity(), graphics.Rect(15, 0, 30, 40), func(p graphics.Painter) {
		p.DrawBoxShadow(graphics.Rect(10, 10, 20, 10), geometry.UniformCornerRadius(0), graphics.BoxShadow{
			Color: graphics.ColorOf(color.NRGBA{R: 255, A: 128}), BlurRadius: 4,
		})
		p.DrawBoxShadow(graphics.Rect(10, 10, 20, 10), geometry.UniformCornerRadius(0), graphics.BoxShadow{
			Color: graphics.ColorOf(color.NRGBA{B: 255, A: 128}), Offset: graphics.Point{X: 2}, BlurRadius: 4,
		})
	})
	assertColorNear(t, img.At(20, 15), color.RGBA{R: 85, B: 170, A: 192}, 3)
	assertAlphaRange(t, img.At(14, 15), 0, 2)
	assertAlphaRange(t, img.At(15, 15), 40, 200)

	img = renderPainter(t, 80, 50, 2, geometry.Translate(10, 10).Rotate(90), graphics.Rectangle{}, func(p graphics.Painter) {
		p.DrawBoxShadow(graphics.Rect(0, -4, 8, 4), geometry.UniformCornerRadius(0), graphics.BoxShadow{
			Color: graphics.RGBA(0, 255, 0, 255), BlurRadius: 1,
		})
	})
	// 局部(4,-2)顺时针旋转到(2,4)，平移到(12,14)，
	// 再缩放到设备像素(24,28)。
	assertAlphaRange(t, img.At(24, 28), 240, 255)
	assertAlphaRange(t, img.At(5, 5), 0, 2)

	img = renderPainter(t, 50, 30, 1, geometry.Translate(5, 5).Scale(2, 1), graphics.Rectangle{}, func(p graphics.Painter) {
		p.DrawBoxShadow(graphics.Rect(0, 0, 5, 5), geometry.UniformCornerRadius(0), graphics.BoxShadow{
			Color: graphics.RGBA(0, 255, 0, 255), BlurRadius: 1,
		})
	})
	assertAlphaRange(t, img.At(10, 7), 240, 255)
	assertAlphaRange(t, img.At(2, 7), 0, 2)
}

func TestBoxShadowFractionalHiDPI(t *testing.T) {
	img := renderPainter(t, 40, 30, 1.25, geometry.Identity(), graphics.Rectangle{}, func(p graphics.Painter) {
		p.DrawBoxShadow(graphics.Rect(8, 6, 8, 8), geometry.UniformCornerRadius(3), graphics.BoxShadow{
			Color: graphics.RGBA(20, 40, 80, 200), BlurRadius: 2,
		})
	})
	assertAlphaRange(t, img.At(15, 12), 185, 200)
	assertAlphaRange(t, img.At(2, 12), 0, 0)
}

func TestBoxShadowTransparentColorAndContractedEmptyAreNoOps(t *testing.T) {
	img := renderPainter(t, 20, 20, 1, geometry.Identity(), graphics.Rectangle{}, func(p graphics.Painter) {
		p.DrawBoxShadow(graphics.Rect(4, 4, 8, 8), geometry.UniformCornerRadius(2), graphics.BoxShadow{
			Color: graphics.RGBA(255, 0, 0, 0), BlurRadius: 4,
		})
		p.DrawBoxShadow(graphics.Rect(4, 4, 8, 8), geometry.UniformCornerRadius(2), graphics.BoxShadow{
			Color: graphics.RGB(255, 0, 0), SpreadRadius: -4,
		})
	})
	assertAlphaRange(t, img.At(8, 8), 0, 2)
}

func renderPainter(t *testing.T, width, height int, scale float32, transform geometry.Transform, clip graphics.Rectangle, draw func(graphics.Painter)) image.Image {
	t.Helper()
	var d testDrawer
	painter, err := NewPainter(&d)
	if err != nil {
		t.Fatal(err)
	}
	painter.Begin(float32(width), float32(height), scale)
	painter.Clear(graphics.Color{})
	painter.SetTransform(transform)
	if clip != (graphics.Rectangle{}) {
		painter.SetClipRect(clip)
	}
	draw(painter)
	painter.End()
	return d.result
}

func assertAlphaRange(t *testing.T, actual color.Color, minAlpha, maxAlpha uint8) {
	t.Helper()
	_, _, _, alpha := actual.RGBA()
	got := uint8(alpha >> 8)
	if got < minAlpha || got > maxAlpha {
		t.Fatalf("alpha = %d, want [%d,%d]", got, minAlpha, maxAlpha)
	}
}

func renderGradient(t *testing.T, gradient graphics.LinearGradient) image.Image {
	t.Helper()
	var d testDrawer
	painter, err := NewPainter(&d)
	if err != nil {
		t.Fatal(err)
	}
	painter.Begin(10, 1, 1)
	painter.FillRect(graphics.Rect(0, 0, 10, 1), gradient)
	painter.End()
	return d.result
}

func assertColorNear(t *testing.T, actual color.Color, want color.RGBA, tolerance uint8) {
	t.Helper()
	r, g, b, a := actual.RGBA()
	got := color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: uint8(a >> 8)}
	for _, value := range []struct{ got, want uint8 }{{got.R, want.R}, {got.G, want.G}, {got.B, want.B}, {got.A, want.A}} {
		if uint8(math.Abs(float64(value.got)-float64(value.want))) > tolerance {
			t.Fatalf("color = %+v, want %+v (tolerance %d)", got, want, tolerance)
		}
	}
}

func (d *testDrawer) Transparent() bool {
	return false
}

func (d *testDrawer) Draw(img image.Image) error {
	d.result = img
	return nil
}

func TestPainter(t *testing.T) {
	var d testDrawer
	painter, err := NewPainter(&d)
	if err != nil {
		t.Fatal(err)
	}

	defer painter.Destroy()
	painter.Begin(800, 600, 2.0)
	painter.Clear(graphics.RGBA(90, 160, 200, 255))
	painter.FillRoundRect(graphics.Rect(50, 50, 100, 60), 12, graphics.RGBA(90, 50, 50, 255))
	painter.DrawPath(utils.QuadBezierTo(graphics.MoveTo(200, 50), 250, 100, 300, 50), 2, graphics.RGBA(100, 0, 0, 255))
	painter.DrawPath(graphics.MoveTo(310, 50).LineTo(360, 50).ArcTo(20, 20, 0, 0, 0, 380, 70), 2, graphics.RGBA(0, 100, 0, 255))
	painter.DrawEllipse(graphics.Point{X: 480, Y: 100}, 50, 50, 2, graphics.RGBA(50, 130, 60, 255))
	painter.FillEllipse(graphics.Point{X: 480, Y: 100}, 30, 30, graphics.RGBA(50, 50, 130, 255))
	painter.DrawLine(graphics.Point{X: 480 - 50, Y: 100}, graphics.Point{X: 480 + 50, Y: 100}, 2, graphics.RGB(130, 0, 0))
	painter.DrawLine(graphics.Point{X: 480, Y: 100 - 50}, graphics.Point{X: 480, Y: 100 + 50}, 2, graphics.RGB(130, 0, 0))
	painter.DrawRoundRect(graphics.Rect(430, 200, 260, 180), 12, 4, graphics.RGB(30, 100, 30))
	painter.DrawRect(graphics.Rect(450, 220, 220, 140), 4, graphics.RGB(30, 100, 30))
	painter.End()

	var buf bytes.Buffer
	err = png.Encode(&buf, d.result)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(t.TempDir(), "output.png"), buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
}

type renderImageSurface struct{ presents int }

func (s *renderImageSurface) Transparent() bool      { return true }
func (s *renderImageSurface) Draw(image.Image) error { s.presents++; return nil }

func TestRenderImage(t *testing.T) {
	surface := &renderImageSurface{}
	backend, _ := NewPainter(surface)
	p := backend.(*Painter)
	defer p.Destroy()
	src := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for i := 0; i < len(src.Pix); i += 4 {
		src.Pix[i], src.Pix[i+3] = 128, 128
	}
	native, err := p.NewImage(src)
	if err != nil {
		t.Fatal(err)
	}
	defer native.Destroy()
	// A real surface frame first: offscreen rendering must not overwrite it.
	p.Begin(20, 16, 1)
	p.Clear(graphics.RGB(0, 255, 0))
	p.End()
	for _, scale := range []float32{1, 2} {
		img, err := p.RenderImage(int(12*scale), int(10*scale), scale, func() {
			p.SetClipRect(graphics.Rect(2, 2, 5, 5))
			p.SetTransform(geometry.Translate(2, 2))
			p.DrawImage(graphics.Rect(0, 0, 8, 8), native)
			if _, err := p.RenderImage(1, 1, 1, func() {}); err == nil {
				t.Fatal("nested rendering accepted")
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		// Interior samples avoid antialiasing. RGBA is premultiplied.
		for _, tc := range []struct {
			x, y int
			want color.RGBA
		}{
			{0, 0, color.RGBA{}}, {3, 3, color.RGBA{R: 128, A: 128}}, {8, 3, color.RGBA{}},
		} {
			got := color.RGBAModel.Convert(img.At(tc.x*int(scale), tc.y*int(scale))).(color.RGBA)
			if got != tc.want {
				t.Fatalf("scale=%g at %d,%d: %v want %v", scale, tc.x, tc.y, got, tc.want)
			}
		}
		if p.bgra.Pix[1] != 255 || p.bgra.Rect.Dx() != 20 || p.scale != 1 {
			t.Fatal("surface target changed")
		}
		_, err = p.RenderImage(12, 10, 1, func() { p.Clear(graphics.RGB(0, 0, 255)) })
		if err != nil {
			t.Fatal(err)
		}
		if img.At(0, 0) != (color.RGBA{}) {
			t.Fatal("returned image aliases reusable storage")
		}
	}
	if surface.presents != 1 {
		t.Fatalf("offscreen rendering presented %d times", surface.presents)
	}
	p.Begin(20, 16, 1)
	p.Clear(graphics.Color{})
	p.DrawImage(graphics.Rect(0, 0, 2, 2), native)
	p.End()
	if p.bgra.Pix[2] != 128 || p.bgra.Pix[3] != 128 {
		t.Fatal("cached image no longer usable on surface")
	}
}

func TestRenderImagePanicAndImageLifetime(t *testing.T) {
	backend, _ := NewPainter(&renderImageSurface{})
	p := backend.(*Painter)
	defer p.Destroy()
	var retained graphics.Image
	func() {
		defer func() {
			if recover() != "paint failure" {
				t.Fatal("paint panic not propagated")
			}
		}()
		_, _ = p.RenderImage(8, 8, 1, func() {
			retained, _ = p.NewImage(image.NewRGBA(image.Rect(0, 0, 2, 2)))
			retired, _ := p.NewImage(image.NewRGBA(image.Rect(0, 0, 2, 2)))
			p.DrawImage(graphics.Rect(0, 0, 2, 2), retired)
			retired.Destroy()
			panic("paint failure")
		})
	}()
	if p.activeFrame || p.pendingImages != 0 || len(p.images) != 1 {
		t.Fatal("panic did not clean frame or removed retained image")
	}
	if _, err := p.RenderImage(8, 8, 1, func() { p.DrawImage(graphics.Rect(0, 0, 2, 2), retained) }); err != nil {
		t.Fatal(err)
	}
	retained.Destroy()
}

func TestRenderImageInvalidArguments(t *testing.T) {
	p, _ := NewPainter(&renderImageSurface{})
	defer p.Destroy()
	for _, tc := range []struct {
		w, h  int
		scale float32
	}{
		{0, 2, 1}, {2, -1, 1}, {16385, 1, 1}, {16384, 16384, 1}, {2, 2, 0}, {2, 2, -1}, {2, 2, float32(math.NaN())}, {2, 2, float32(math.Inf(1))},
	} {
		if _, err := p.RenderImage(tc.w, tc.h, tc.scale, func() { t.Fatal("invalid callback invoked") }); err == nil {
			t.Fatalf("accepted %+v", tc)
		}
	}
	if _, err := p.RenderImage(2, 2, 1, nil); err == nil {
		t.Fatal("nil callback accepted")
	}
	p.Begin(2, 2, 1)
	if _, err := p.RenderImage(2, 2, 1, func() {}); err == nil {
		t.Fatal("active frame accepted")
	}
	p.End()
}

type surface struct {
	transparent bool
	pixels      graphics.Bitmap
}

func (s *surface) Transparent() bool { return s.transparent }
func (s *surface) Draw(img image.Image) error {
	s.pixels = graphics.CopyToBitmap(img, graphics.PixelFormatBGRA, nil)
	return nil
}
func pixel(s *surface, x, y int) color.RGBA {
	r, g, b, a := s.pixels.GetPixel(x, y)
	return color.RGBA{r, g, b, a}
}
func reference(src, bg color.Color) color.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, 1, 1))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(bg), image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), image.NewUniform(src), image.Point{}, draw.Over)
	return dst.RGBAAt(0, 0)
}
func near(a, b color.RGBA) bool {
	av, bv := []uint8{a.R, a.G, a.B, a.A}, []uint8{b.R, b.G, b.B, b.A}
	for i, v := range av {
		d := int(v) - int(bv[i])
		if d < -1 || d > 1 {
			return false
		}
	}
	return true
}

// Compare full-coverage pixels with image/draw, independently of the backend.
func TestSoftwareContract(t *testing.T) {
	ink := color.NRGBA{R: 255, A: 128}
	c := graphics.ColorOf(ink)
	rect := graphics.Rect(4, 4, 16, 16)
	path := graphics.MoveTo(4, 4).LineTo(20, 4).LineTo(20, 20).LineTo(4, 20).Close()
	cases := []struct {
		name  string
		x, y  int
		paint func(graphics.Painter)
	}{
		{"Clear", 12, 12, func(p graphics.Painter) { p.Clear(c) }},
		{"FillRect", 12, 12, func(p graphics.Painter) { p.FillRect(rect, c) }},
		{"FillRoundRect", 12, 12, func(p graphics.Painter) { p.FillRoundRect(rect, 3, c) }},
		{"FillEllipse", 12, 12, func(p graphics.Painter) { p.FillEllipse(graphics.Point{X: 12, Y: 12}, 8, 8, c) }},
		{"FillPath", 12, 12, func(p graphics.Painter) { p.FillPath(path, c) }},
		{"DrawLine", 12, 12, func(p graphics.Painter) { p.DrawLine(graphics.Point{X: 4, Y: 12}, graphics.Point{X: 20, Y: 12}, 4, c) }},
		{"DrawRect", 12, 4, func(p graphics.Painter) { p.DrawRect(rect, 4, c) }},
		{"DrawRoundRect", 12, 4, func(p graphics.Painter) { p.DrawRoundRect(rect, 3, 4, c) }},
		{"DrawEllipse", 12, 4, func(p graphics.Painter) { p.DrawEllipse(graphics.Point{X: 12, Y: 12}, 8, 8, 4, c) }},
		{"DrawPath", 12, 4, func(p graphics.Painter) { p.DrawPath(path, 4, c) }},
		{"ConstantGradient", 12, 12, func(p graphics.Painter) {
			p.FillRect(rect, graphics.LinearGradient{Start: graphics.Point{X: 4}, End: graphics.Point{X: 20}, StartColor: c, EndColor: c})
		}},
		{"DegenerateGradient", 12, 12, func(p graphics.Painter) { p.FillRect(rect, graphics.LinearGradient{StartColor: c, EndColor: c}) }},
		{"ShadowClear", 12, 12, func(p graphics.Painter) {
			p.DrawBoxShadow(rect, geometry.UniformCornerRadius(0), graphics.BoxShadow{Color: c})
		}},
		{"ShadowSoftInterior", 12, 12, func(p graphics.Painter) {
			p.DrawBoxShadow(rect, geometry.UniformCornerRadius(0), graphics.BoxShadow{Color: c, BlurRadius: 1})
		}},
		{"DrawImage", 12, 12, func(p graphics.Painter) {
			src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
			draw.Draw(src, src.Bounds(), image.NewUniform(ink), image.Point{}, draw.Src)
			img, e := p.NewImage(src)
			if e != nil {
				panic(e)
			}
			p.DrawImage(rect, img) /* released with painter after End */
		}},
	}
	for _, scale := range []float32{1, 2} {
		for _, tc := range cases {
			t.Run(fmt.Sprintf("%s/%gx", tc.name, scale), func(t *testing.T) {
				s := &surface{transparent: true}
				p, e := NewPainter(s)
				if e != nil {
					t.Fatal(e)
				}
				defer p.Destroy()
				p.Begin(32*scale, 32*scale, scale)
				p.Clear(graphics.Color{})
				tc.paint(p)
				p.End()
				got, want := pixel(s, tc.x*int(scale), tc.y*int(scale)), reference(ink, color.Transparent)
				if !near(got, want) {
					t.Errorf("premultiplied RGBA got=%v want=%v", got, want)
				}
			})
		}
	}
}

func TestOpacityAndBackground(t *testing.T) {
	for _, transparent := range []bool{true, false} {
		for _, alpha := range []uint8{0, 64, 128, 192, 255} {
			ink := color.NRGBA{R: 255, A: alpha}
			s := &surface{transparent: transparent}
			p, e := NewPainter(s)
			if e != nil {
				t.Fatal(e)
			}
			p.Begin(16, 16, 1)
			p.Clear(graphics.RGB(255, 255, 255))
			p.FillRect(graphics.Rect(0, 0, 16, 16), graphics.ColorOf(ink))
			p.End()
			got, want := pixel(s, 8, 8), reference(ink, color.White)
			p.Destroy()
			t.Logf("surfaceTransparent=%v alpha=%d over white: got=%v want=%v", transparent, alpha, got, want)
			if !near(got, want) {
				t.Errorf("incorrect source-over")
			}
		}
	}
}

func TestVaryingGradient(t *testing.T) {
	// At t=0.5 interpolate premultiplied (64,0,0,64) and (0,0,192,192).
	for _, scale := range []float32{1, 2} {
		s := &surface{transparent: true}
		p, e := NewPainter(s)
		if e != nil {
			t.Fatal(e)
		}
		offset := .5 / scale
		p.Begin(32*scale, 32*scale, scale)
		p.Clear(graphics.Color{})
		p.FillRect(graphics.Rect(4, 4, 16, 16), graphics.LinearGradient{
			Start: graphics.Point{X: 4 + offset}, End: graphics.Point{X: 20 + offset},
			StartColor: graphics.ColorOf(color.NRGBA{R: 255, A: 64}), EndColor: graphics.ColorOf(color.NRGBA{B: 255, A: 192}),
		})
		p.End()
		got, want := pixel(s, 12*int(scale), 12*int(scale)), (color.RGBA{R: 32, B: 96, A: 128})
		p.Destroy()
		if !near(got, want) {
			t.Errorf("%gx gradient midpoint got=%v want=%v", scale, got, want)
		}
	}
}

func TestRawRasterizerReference(t *testing.T) {
	for _, bg := range []color.Color{color.Transparent, color.White} {
		dst := image.NewRGBA(image.Rect(0, 0, 1, 1))
		draw.Draw(dst, dst.Bounds(), image.NewUniform(bg), image.Point{}, draw.Src)
		p := scanFT.NewRGBAPainter(dst)
		p.Op = draw.Over
		ink := color.NRGBA{R: 255, A: 128}
		p.SetColor(graphics.ColorOf(ink))
		p.Paint([]scanFT.Span{{Y: 0, X0: 0, X1: 1, Alpha: 65535}}, true, image.Rectangle{})
		got, want := dst.RGBAAt(0, 0), reference(ink, bg)
		if got != want {
			t.Errorf("raw scanner got=%v want=%v", got, want)
		} else {
			t.Logf("raw scanner matches image/draw: %v", got)
		}
	}
}

// 交集面积独立给出覆盖率，检查负坐标不会把画布外面积计入最外行/列。
// 关闭自动对齐以比较矩形与 Path 的小数边界覆盖。
// 预乘 sRGB 各分量乘面积，允许 scanFT 12 位覆盖率到 8 位通道的 1/255 量化误差。
func TestSubpixelCoverageAtCanvasBounds(t *testing.T) {
	ink := graphics.Color{R: .5, G: .25, B: .125, A: .5}
	for _, rect := range []graphics.Rectangle{
		graphics.Rect(-.25, 1, .5, 1),
		graphics.Rect(1, -.25, 1, .5),
		graphics.Rect(-.25, -.25, .5, .5),
		graphics.Rect(.25, .25, 2.5, 2.5),
		graphics.Rect(-1.75, -1.75, 1.5, 1.5),
		graphics.Rect(-.25, -.25, 4.5, 4.5),
	} {
		for _, scale := range []float32{1, 1.25, 1.5, 2} {
			for _, gradient := range []bool{false, true} {
				for _, shape := range []string{"rect", "path", "reverse-path"} {
					t.Run(fmt.Sprintf("%v/%gx/gradient=%v/%s", rect, scale, gradient, shape), func(t *testing.T) {
						p, err := NewPainter(&renderImageSurface{})
						if err != nil {
							t.Fatal(err)
						}
						defer p.Destroy()
						img, err := p.RenderImage(4, 4, scale, func() {
							p.Clear(graphics.Color{})
							var brush graphics.Brush = ink
							if gradient {
								brush = graphics.LinearGradient{End: graphics.Point{X: 4}, StartColor: ink, EndColor: ink}
							}
							if shape == "rect" {
								p.SetPixelSnap(graphics.PixelSnapNone)
								p.FillRect(rect, brush)
								return
							}
							x0, y0, x1, y1 := rect.X, rect.Y, rect.X+rect.Width, rect.Y+rect.Height
							path := graphics.MoveTo(x0, y0)
							if shape == "path" {
								path = path.LineTo(x1, y0).LineTo(x1, y1).LineTo(x0, y1)
							} else {
								path = path.LineTo(x0, y1).LineTo(x1, y1).LineTo(x1, y0)
							}
							p.FillPath(path.Close(), brush)
						})
						if err != nil {
							t.Fatal(err)
						}
						x0, y0 := float64(rect.X*scale), float64(rect.Y*scale)
						x1, y1 := float64((rect.X+rect.Width)*scale), float64((rect.Y+rect.Height)*scale)
						for y := 0; y < img.Bounds().Dy(); y++ {
							for x := 0; x < img.Bounds().Dx(); x++ {
								w := math.Max(0, math.Min(float64(x+1), x1)-math.Max(float64(x), x0))
								h := math.Max(0, math.Min(float64(y+1), y1)-math.Max(float64(y), y0))
								component := func(v float64) uint8 { return uint8(math.Round(v * w * h)) }
								want := color.RGBA{R: component(128), G: component(64), B: component(32), A: component(128)}
								got := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
								if !near(got, want) {
									t.Fatalf("(%d,%d)=%v，面积 %.4f，期望预乘颜色 %v±1", x, y, got, w*h, want)
								}
							}
						}
					})
				}
			}
		}
	}
}

// 26.6 定点使用最近值量化，正负坐标对称；不把浮点尾差截退一格。
func TestFixedPointConversionRoundsNearest(t *testing.T) {
	for _, test := range []struct {
		value float32
		want  int32
	}{
		{1 - 1e-7, 64}, {-1 + 1e-7, -64},
		{.49 / 64, 0}, {.51 / 64, 1}, {-.51 / 64, -1},
		{1.5 / 64, 2}, {-1.5 / 64, -2},
	} {
		point := toFixedP(test.value, -test.value)
		if int32(point.X) != test.want || int32(point.Y) != -test.want || int32(toFixedI(test.value)) != test.want {
			t.Fatalf("%g 的 26.6 定点转换=%v/%v，期望 %d", test.value, point, toFixedI(test.value), test.want)
		}
	}
}

// 取不透明白色图元直边上的像素。关闭对齐后覆盖 3/4 像素面积，
// 预乘 RGBA8 的各通道相等，只允许扫描到 8 位通道的 1/255 量化误差。
func TestSetPixelSnapControlsPrimitiveCoverage(t *testing.T) {
	const child = "GOUI_TEST_PIXEL_SNAP_DEFAULT"
	mode := os.Getenv(child)
	if mode == "" {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		for _, setting := range []string{"auto", "custom", "none"} {
			t.Run(setting, func(t *testing.T) {
				t.Setenv("GOUI_PIXEL_SNAP", setting)
				t.Setenv(child, setting)
				if out, err := exec.Command(exe, "-test.run=^TestSetPixelSnapControlsPrimitiveCoverage$").CombinedOutput(); err != nil {
					t.Fatalf("%s: %v\n%s", setting, err, out)
				}
			})
		}
		return
	}
	changed := "none"
	if mode == "none" {
		changed = "auto"
	}
	p, err := NewPainter(&renderImageSurface{})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Destroy()
	// 创建之后修改环境，已有 Painter 的普通帧和离屏绘制仍使用原策略。
	t.Setenv("GOUI_PIXEL_SNAP", changed)
	for range 2 {
		p.Begin(16, 16, 1)
		got := p.(*Painter).snapMode
		p.SetPixelSnap(graphics.PixelSnapPrefer)
		p.End()
		if got != graphics.PixelSnapAuto {
			t.Fatal("普通帧没有恢复 Auto")
		}
	}
	white := graphics.RGB(255, 255, 255)
	source := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			source.SetRGBA(x, y, color.RGBA{255, 255, 255, 255})
		}
	}
	bitmap, err := p.NewImage(source)
	if err != nil {
		t.Fatal(err)
	}
	defer bitmap.Destroy()
	text := &testTextLayout{bitmap: typography.TextBitmap{Width: 8, Height: 8, Stride: source.Stride, Pixels: source.Pix}}
	box := graphics.Rect(4.25, 4.25, 8, 8)
	newer, err := NewPainter(&renderImageSurface{})
	if err != nil {
		t.Fatal(err)
	}
	defer newer.Destroy()
	if _, err := newer.RenderImage(16, 16, 1, func() {
		want := box
		if changed == "auto" {
			want = graphics.Rect(4, 4, 8, 8)
		}
		if got := newer.SnapRect(box); got != want {
			t.Fatalf("新 Painter 未读取更新后的环境：%v，预期 %v", got, want)
		}
	}); err != nil {
		t.Fatal(err)
	}
	line := geometry.Point{X: 4.25, Y: 4.75}
	for _, tc := range []struct {
		name     string
		at       image.Point
		draw     func()
		explicit bool
	}{
		{"FillRect", image.Pt(8, 4), func() { p.FillRect(box, white) }, false},
		{"FillRoundRect", image.Pt(8, 4), func() { p.FillRoundRect(box, 2, white) }, false},
		{"DrawRect", image.Pt(8, 4), func() { p.DrawRect(box.Inset(.5), 1, white) }, false},
		{"DrawRoundRect", image.Pt(8, 4), func() { p.DrawRoundRect(box.Inset(.5), 1.5, 1, white) }, false},
		{"DrawLine", image.Pt(8, 4), func() { p.DrawLine(line, line.Add(geometry.Point{X: 8}), 1, white) }, false},
		{"DrawImage", image.Pt(8, 4), func() { p.DrawImage(box, bitmap) }, false},
		{"DrawTextLayout", image.Pt(8, 4), func() { p.DrawTextLayout(box.Pos, text) }, false},
		{"SnapRect+FillRect", image.Pt(8, 4), func() { p.FillRect(p.SnapRect(box), white) }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, local := range []graphics.PixelSnapMode{graphics.PixelSnapAuto, graphics.PixelSnapPrefer, graphics.PixelSnapNone, graphics.PixelSnapAuto} {
				p.SetPixelSnap(graphics.PixelSnapPrefer)
				img, err := p.RenderImage(16, 16, 1, func() {
					p.SetPixelSnap(local)
					wantRect := graphics.Rect(4, 4, 8, 8)
					if mode == "none" {
						wantRect = box
					}
					if p.SnapRect(box) != wantRect || p.PixelScale() != 1 {
						t.Fatal("模式影响显式查询或像素比例")
					}
					tc.draw()
				})
				if err != nil {
					t.Fatal(err)
				}
				enabled := mode != "none" && (tc.explicit || local == graphics.PixelSnapPrefer || local == graphics.PixelSnapAuto && mode == "auto")
				want := uint8(191)
				if enabled {
					want = 255
				}
				assertColorNear(t, img.At(tc.at.X, tc.at.Y), color.RGBA{want, want, want, want}, 1)
				if p.(*Painter).snapMode != graphics.PixelSnapPrefer {
					t.Fatal("离屏绘制未恢复原有模式")
				}
			}
		})
	}
}

// 期望来自独立的物理像素边界公式；直边必须完整覆盖，不能分摊至相邻像素。
// 检查预乘 RGBA；中段避开圆角和线帽，角部仍须保留抗锯齿。
func TestAxisAlignedPrimitivePixelSnap(t *testing.T) {
	ink := graphics.Color{R: .5, G: .25, B: .125, A: .5}
	outer := graphics.Rect(8.25, 8.25, 24, 20.25)
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, offset := range []geometry.Point{{}, {X: .25, Y: .5}, {X: -.25, Y: -.5}} {
			for _, pixels := range []int{1, 2} {
				for _, shape := range []string{"fill", "round-fill", "stroke", "round-stroke", "horizontal", "vertical"} {
					t.Run(fmt.Sprintf("%gx/%v/%dpx/%s", scale, offset, pixels, shape), func(t *testing.T) {
						width := float32(pixels) / scale
						p, err := NewPainter(&renderImageSurface{})
						if err != nil {
							t.Fatal(err)
						}
						defer p.Destroy()
						img, err := p.RenderImage(48, 48, scale, func() {
							p.Clear(graphics.Color{})
							p.SetTransform(geometry.Translate(offset.X, offset.Y))
							switch shape {
							case "fill":
								p.FillRect(outer, ink)
							case "round-fill":
								p.FillRoundRect(outer, 4, ink)
							case "stroke":
								p.DrawRect(outer.Inset(width/2), width, ink)
							case "round-stroke":
								p.DrawRoundRect(outer.Inset(width/2), 4-width/2, width, ink)
							case "horizontal":
								p.DrawLine(outer.LeftTop(), geometry.Point{X: outer.X + outer.Width, Y: outer.Y}, width, ink)
							case "vertical":
								p.DrawLine(outer.LeftTop(), geometry.Point{X: outer.X, Y: outer.Y + outer.Height}, width, ink)
							}
						})
						if err != nil {
							t.Fatal(err)
						}
						edge := func(v, translation float32) int {
							return int(math.Floor(float64((v+translation)*scale) + .5))
						}
						left, top := edge(outer.X, offset.X), edge(outer.Y, offset.Y)
						right, bottom := edge(outer.X+outer.Width, offset.X), edge(outer.Y+outer.Height, offset.Y)
						check := func(x, y int, covered bool) {
							t.Helper()
							want := color.RGBA{}
							if covered {
								want = color.RGBA{R: 128, G: 64, B: 32, A: 128}
							}
							assertColorNear(t, img.At(x, y), want, 0)
						}
						if shape != "vertical" {
							for y := 0; y < img.Bounds().Dy(); y++ {
								covered := y >= top && y < bottom
								if shape == "stroke" || shape == "round-stroke" {
									covered = covered && (y < top+pixels || y >= bottom-pixels)
								} else if shape == "horizontal" {
									start := edge(outer.Y-width/2, offset.Y)
									covered = y >= start && y < start+pixels
								}
								check((left+right)/2, y, covered)
							}
						}
						if shape != "horizontal" {
							for x := 0; x < img.Bounds().Dx(); x++ {
								covered := x >= left && x < right
								if shape == "stroke" || shape == "round-stroke" {
									covered = covered && (x < left+pixels || x >= right-pixels)
								} else if shape == "vertical" {
									start := edge(outer.X-width/2, offset.X)
									covered = x >= start && x < start+pixels
								}
								check(x, (top+bottom)/2, covered)
							}
						}
						if shape == "round-fill" || shape == "round-stroke" {
							antialiased := false
							for y := top; y < top+int(4*scale); y++ {
								for x := left; x < left+int(4*scale); x++ {
									_, _, _, a := img.At(x, y).RGBA()
									antialiased = antialiased || (a > 0 && a < 128*257)
								}
							}
							if !antialiased {
								t.Fatal("圆角抗锯齿被禁用")
							}
						}
					})
				}
			}
		}
	}
}

// A disjoint intersection must suppress drawing, not become scanFT's zero-size
// "no clip" sentinel. Text selection in the last cached paragraph exposed this:
// wrapped rows outside the viewport painted over the window's status bar.
func TestDisjointShapeClip(t *testing.T) {
	r := graphics.Rect(16, 16, 8, 8)
	start := graphics.Point{X: 16, Y: 16}
	center := graphics.Point{X: 20, Y: 20}
	path := graphics.MoveTo(16, 16).LineTo(24, 16).LineTo(24, 24).LineTo(16, 24).Close()
	red := graphics.RGBA(255, 0, 0, 128)
	for _, tc := range []struct {
		name string
		draw func(graphics.Painter, graphics.Image)
	}{
		{"rect", func(p graphics.Painter, _ graphics.Image) { p.FillRect(r, red) }},
		{"roundrect", func(p graphics.Painter, _ graphics.Image) { p.FillRoundRect(r, 2, red) }},
		{"ellipse", func(p graphics.Painter, _ graphics.Image) { p.FillEllipse(center, 4, 3, red) }},
		{"path", func(p graphics.Painter, _ graphics.Image) { p.FillPath(path, red) }},
		{"line", func(p graphics.Painter, _ graphics.Image) { p.DrawLine(start, center, 2, red) }},
		{"stroke-rect", func(p graphics.Painter, _ graphics.Image) { p.DrawRect(r, 2, red) }},
		{"stroke-roundrect", func(p graphics.Painter, _ graphics.Image) { p.DrawRoundRect(r, 2, 2, red) }},
		{"stroke-ellipse", func(p graphics.Painter, _ graphics.Image) { p.DrawEllipse(center, 4, 3, 2, red) }},
		{"stroke-path", func(p graphics.Painter, _ graphics.Image) { p.DrawPath(path, 2, red) }},
		{"shadow", func(p graphics.Painter, _ graphics.Image) {
			p.DrawBoxShadow(r, geometry.UniformCornerRadius(2), graphics.BoxShadow{Color: red, BlurRadius: 2})
		}},
		{"gradient", func(p graphics.Painter, _ graphics.Image) {
			p.FillRect(r, graphics.LinearGradient{Start: start, End: center, StartColor: red, EndColor: graphics.RGB(0, 255, 0)})
		}},
		{"image", func(p graphics.Painter, img graphics.Image) { p.DrawImage(r, img) }},
	} {
		for _, scale := range []float32{1, 2} {
			for _, rotated := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%gx/rotated=%v", tc.name, scale, rotated), func(t *testing.T) {
					var d testDrawer
					p, err := NewPainter(&d)
					if err != nil {
						t.Fatal(err)
					}
					defer p.Destroy()
					src := image.NewRGBA(image.Rect(0, 0, 1, 1))
					src.SetRGBA(0, 0, color.RGBA{R: 128, A: 128})
					img, err := p.NewImage(src)
					if err != nil {
						t.Fatal(err)
					}
					defer img.Destroy()
					for _, clipped := range []bool{true, false} {
						p.Begin(48*scale, 48*scale, scale)
						p.Clear(graphics.RGB(0, 0, 255))
						if clipped {
							p.SetClipRect(graphics.Rect(2, 2, 6, 6))
						}
						if rotated {
							p.SetTransform(geometry.Translate(4, 4).Rotate(8).Scale(1.1, 1.2))
						}
						tc.draw(p, img)
						if clipped {
							// A skipped shape must not leave path segments or scanner
							// state that corrupt the next draw in the same frame.
							p.SetTransform(geometry.Identity())
							p.FillRect(graphics.Rect(2, 2, 2, 2), graphics.RGB(0, 255, 0))
						}
						p.End()
						// Outside the green control rectangle, no pixel may change.
						// No rasterization or color tolerance applies: the opaque blue
						// destination must remain byte-exact (premultiplied sRGB bytes).
						changed := 0
						for y := 0; y < int(48*scale); y++ {
							for x := 0; x < int(48*scale); x++ {
								want := color.RGBA{B: 255, A: 255}
								if clipped && x >= int(2*scale) && x < int(4*scale) && y >= int(2*scale) && y < int(4*scale) {
									want = color.RGBA{G: 255, A: 255}
								}
								if color.RGBAModel.Convert(d.result.At(x, y)) != want {
									changed++
								}
							}
						}
						if clipped && changed != 0 || !clipped && changed == 0 {
							t.Fatalf("clipped=%v: %d changed pixels", clipped, changed)
						}
					}
				})
			}
		}
	}
}

type lifetimeDrawer struct {
	transparent bool
	draw        func(image.Image) error
}

func (d *lifetimeDrawer) Transparent() bool          { return d.transparent }
func (d *lifetimeDrawer) Draw(img image.Image) error { return d.draw(img) }

func TestImageReleaseOnPresentFailure(t *testing.T) {
	for _, transparent := range []bool{false, true} {
		for _, panics := range []bool{false, true} {
			d := &lifetimeDrawer{transparent: transparent}
			native, err := NewPainter(d)
			if err != nil {
				t.Fatal(err)
			}
			p := native.(*Painter)
			img, err := p.NewImage(image.NewRGBA(image.Rect(0, 0, 2, 2)))
			if err != nil {
				t.Fatal(err)
			}
			resource := img.(*imageResource)
			want := errors.New("present failed")
			d.draw = func(image.Image) error {
				if !resource.pendingDestroy || resource.bitmap.Pixels == nil {
					t.Fatal("resource released before presentation")
				}
				if panics {
					panic(want)
				}
				return want
			}
			p.Begin(2, 2, 1)
			img.Destroy()
			func() {
				defer func() {
					got, ok := recover().(error)
					if !ok || !errors.Is(got, want) {
						t.Fatalf("lost present failure: %v", got)
					}
				}()
				p.End()
			}()
			if p.activeFrame || p.pendingImages != 0 || len(p.images) != 0 || resource.owner != nil || resource.bitmap.Pixels != nil || resource.pendingDestroy {
				t.Fatal("failed End retained image or frame state")
			}
			img.Destroy()
			p.Destroy()
		}
	}
}

func TestRecordedImageSurvivesDestroyAndReplacement(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		d := &alphaDrawer{}
		p, err := NewPainter(d)
		if err != nil {
			t.Fatal(err)
		}
		p.Begin(16*scale, 8*scale, scale)
		p.Clear(graphics.Color{})
		for n, ink := range []color.RGBA{{R: 128, A: 128}, {B: 128, A: 128}} {
			src := image.NewRGBA(image.Rect(0, 0, 2, 2))
			for i := 0; i < len(src.Pix); i += 4 {
				copy(src.Pix[i:], []byte{ink.R, ink.G, ink.B, ink.A})
			}
			img, err := p.NewImage(src)
			if err != nil {
				t.Fatal(err)
			}
			p.DrawImage(graphics.Rect(float32(n*8), 0, 8, 8), img)
			img.Destroy()
			img.Destroy()
		}
		p.End()
		// Interior samples, exact premultiplied RGBA; no edge AA involved.
		for n, want := range []color.RGBA{{R: 128, A: 128}, {B: 128, A: 128}} {
			got := color.RGBAModel.Convert(d.pixels.At((n*8+4)*int(scale), 4*int(scale)))
			if got != want {
				t.Fatalf("scale %g: got %v want %v", scale, got, want)
			}
		}
		if len(p.(*Painter).images) != 0 {
			t.Fatal("retired images leaked")
		}
		p.Destroy()
	}
}

func TestBoxShadowPremultipliedPixels(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, blur := range []float32{0, 4} {
			for _, layers := range []int{1, 2} {
				t.Run(fmt.Sprintf("scale=%g/blur=%g/layers=%d", scale, blur, layers), func(t *testing.T) {
					d := &alphaDrawer{}
					p, err := NewPainter(d)
					if err != nil {
						t.Fatal(err)
					}
					defer p.Destroy()
					p.Begin(64*scale, 64*scale, scale)
					p.Clear(graphics.Color{})
					// These are premultiplied RGB values, as produced by ColorOf.
					ink := color.RGBA{R: 96, G: 48, B: 24, A: 128}
					for range layers {
						p.DrawBoxShadow(graphics.Rect(16, 16, 32, 32), geometry.UniformCornerRadius(4), graphics.BoxShadow{
							Color: graphics.ColorOf(ink), BlurRadius: blur,
						})
					}
					p.End()
					want := ink
					if layers == 2 {
						want = color.RGBA{R: 144, G: 72, B: 36, A: 192}
					}
					assertColorNear(t, d.pixels.At(int(32*scale), int(32*scale)), want, 2)
					assertAlphaRange(t, d.pixels.At(0, 0), 0, 0)
					// Every feather pixel must preserve the premultiplied ratios.
					// Merely testing alpha or a black shadow cannot catch RGB*A twice.
					feather := 0
					for x := int(8 * scale); x < int(24*scale); x++ {
						r, g, b, a := d.pixels.At(x, int(32*scale)).RGBA()
						if a < 8*257 || a > 120*257 {
							continue
						}
						feather++
						assertColorNear(t, color.RGBA64{R: uint16(r), G: uint16(g), B: uint16(b), A: uint16(a)}, color.RGBA{
							R: uint8(a * 96 / 128 >> 8), G: uint8(a * 48 / 128 >> 8), B: uint8(a * 24 / 128 >> 8), A: uint8(a >> 8),
						}, 2)
					}
					if blur > 0 && feather == 0 {
						t.Fatal("soft shadow has no sampled feather pixels")
					}
				})
			}
		}
	}
}

type alphaDrawer struct{ pixels graphics.Bitmap }

func (*alphaDrawer) Transparent() bool { return true }
func (d *alphaDrawer) Draw(img image.Image) error {
	d.pixels = graphics.CopyToBitmap(img, graphics.PixelFormatBGRA, nil)
	return nil
}

func TestTransparentPresentation(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		d := &alphaDrawer{}
		p, err := NewPainter(d)
		if err != nil {
			t.Fatal(err)
		}
		p.Begin(8*scale, 8*scale, scale)
		p.Clear(graphics.Color{R: .5, G: .25, A: .5})
		p.End()
		// Premultiplied channels must reach the compositor without another RGB*A.
		got := d.pixels.Pixels[:4]
		if got[0] != 0 || got[1] < 63 || got[1] > 64 || got[2] < 127 || got[2] > 128 || got[3] < 127 || got[3] > 128 {
			t.Fatalf("scale %v: premultiplied BGRA = %v", scale, got)
		}
		p.Begin(8*scale, 8*scale, scale)
		// Transparent clear must remove the previous frame's content.
		p.Clear(graphics.Color{})
		p.End()
		if !bytes.Equal(d.pixels.Pixels, make([]byte, len(d.pixels.Pixels))) {
			t.Fatal("transparent clear retained RGB or previous-frame content")
		}
		p.Destroy()
	}
}

// 直接断言预乘 RGBA。半像素直边的解析覆盖率为 1/2，8 位量化允许 1；
// 完全覆盖及路径外采样远离 AA，必须精确。每个缩放使用相同物理采样位置。
func TestClearPathCoverageAndState(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		t.Run(fmt.Sprintf("%gx", scale), func(t *testing.T) {
			p, err := NewPainter(&testDrawer{})
			if err != nil {
				t.Fatal(err)
			}
			defer p.Destroy()
			for frame := 0; frame < 2; frame++ {
				result, err := p.RenderImage(32, 24, scale, func() {
					p.Clear(graphics.Color{R: .5, G: .25, B: .125, A: .5})
					x, y, w, h := float32(4.5)/scale, float32(4)/scale, float32(12)/scale, float32(12)/scale
					p.ClearPath(graphics.MoveTo(x, y).LineTo(x+w, y).LineTo(x+w, y+h).LineTo(x, y+h))
					p.ClearPath(graphics.Path{})
					// 擦除后绘制，验证恢复了普通 SourceOver 和原有扫描目标。
					p.FillRect(graphics.Rect(20/scale, 4/scale, 4/scale, 4/scale), graphics.RGBA(0, 0, 255, 128))
				})
				if err != nil {
					t.Fatal(err)
				}
				assertColorNear(t, result.At(4, 8), color.RGBA{R: 64, G: 32, B: 16, A: 64}, 1)
				assertColorNear(t, result.At(8, 8), color.RGBA{}, 0)
				assertColorNear(t, result.At(2, 8), color.RGBA{R: 128, G: 64, B: 32, A: 128}, 0)
				assertColorNear(t, result.At(21, 5), color.RGBA{R: 64, G: 32, B: 144, A: 192}, 1)
			}
		})
	}
}

func TestClearPathTransformAndClip(t *testing.T) {
	for _, transform := range []geometry.Transform{
		geometry.Translate(8, 8),
		geometry.Translate(16, 8).Rotate(90),
		geometry.Translate(8, 8).Scale(2, .5),
	} {
		p, err := NewPainter(&testDrawer{})
		if err != nil {
			t.Fatal(err)
		}
		result, err := p.RenderImage(40, 40, 1, func() {
			p.Clear(graphics.RGB(80, 120, 200))
			p.SetTransform(transform)
			p.SetClipRect(graphics.Rect(0, 0, 14, 40))
			p.ClearPath(graphics.MoveTo(0, 0).LineTo(8, 0).LineTo(8, 8).LineTo(0, 8).Close())
			if p.(*Painter).transform != transform {
				t.Fatal("擦除污染 Transform")
			}
			if p.(*Painter).clip != image.Rect(0, 0, 14, 40) {
				t.Fatal("擦除污染 Clip")
			}
		})
		p.Destroy()
		if err != nil {
			t.Fatal(err)
		}
		assertColorNear(t, result.At(11, 9), color.RGBA{}, 0)
		assertColorNear(t, result.At(15, 9), color.RGBA{R: 80, G: 120, B: 200, A: 255}, 0)
		assertColorNear(t, result.At(2, 2), color.RGBA{R: 80, G: 120, B: 200, A: 255}, 0)
	}
}

// 只有宿主不可用允许丢弃提交；意外绘制故障仍应保留诊断。
type unavailableDrawer struct {
	err         error
	transparent bool
}

func (d *unavailableDrawer) Draw(image.Image) error { return d.err }
func (d *unavailableDrawer) Transparent() bool      { return d.transparent }
func TestEndAfterNativeTermination(t *testing.T) {
	for _, alpha := range []bool{false, true} {
		t.Run(fmt.Sprint(alpha), func(t *testing.T) {
			for _, unavailable := range []bool{false, true} {
				func() {
					err := errors.New("unexpected presentation error")
					if unavailable {
						err = fmt.Errorf("closed: %w", common.ErrUnavailable)
					}
					p, e := NewPainter(&unavailableDrawer{err, alpha})
					if e != nil {
						t.Fatal(e)
					}
					defer p.Destroy()
					p.Begin(8, 8, 1)
					defer func() {
						got := recover()
						if unavailable && got != nil {
							t.Fatalf("宿主已终止仍 panic: %v", got)
						}
						if !unavailable && got == nil {
							t.Fatal("意外错误被静默吞掉")
						}
						if p.(*Painter).activeFrame {
							t.Fatal("提交后活动帧状态没有清理")
						}
					}()
					p.End()
				}()
			}
		})
	}
}

// 同一图片提交后才冻结；其他图片、下一帧和离屏目标互不污染。
func TestImageUpdateBeforeDraw(t *testing.T) {
	var d alphaDrawer
	p, err := NewPainter(&d)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Destroy()
	src := image.NewRGBA(image.Rect(0, 0, 2, 2))
	a, err := p.NewImage(src)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Destroy()
	b, err := p.NewImage(src)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Destroy()
	for frame := 0; frame < 3; frame++ {
		p.Begin(8, 4, 1)
		p.Clear(graphics.Color{})
		p.DrawImage(graphics.Rect(0, 0, 0, 4), a)
		src.SetRGBA(0, 0, color.RGBA{R: 128, A: 128})
		if err := a.Update(src); err != nil {
			t.Fatal(err)
		}
		src.SetRGBA(0, 0, color.RGBA{B: 128, A: 128})
		if err := a.Update(src); err != nil {
			t.Fatal(err)
		}
		src.SetRGBA(0, 0, color.RGBA{})
		p.DrawImage(graphics.Rect(0, 0, 4, 4), a)
		assertPanics(t, func() { _ = a.Update(src) })
		src.SetRGBA(0, 0, color.RGBA{G: 255, A: 255})
		if err := b.Update(src); err != nil {
			t.Fatal(err)
		}
		p.DrawImage(graphics.Rect(4, 0, 4, 4), b)
		p.End()
		// 透明呈现使用预乘 BGRA，内部采样允许一次 8 位量化误差。
		assertColorNear(t, d.pixels.At(0, 0), color.RGBA{B: 128, A: 128}, 1)
		assertColorNear(t, d.pixels.At(4, 0), color.RGBA{G: 255, A: 255}, 1)
		if err := a.Update(src); err != nil {
			t.Fatal(err)
		}
		_, err := p.RenderImage(4, 4, 1, func() {
			if err := a.Update(src); err != nil {
				t.Fatal(err)
			}
			p.DrawImage(graphics.Rect(0, 0, 4, 4), a)
			assertPanics(t, func() { _ = a.Update(src) })
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

type invalidatingDrawer struct {
	renderImageSurface
	invalidations int
	failure       error
}

func (d *invalidatingDrawer) InvalidatePresentation() error { d.invalidations++; return d.failure }
func TestInvalidateRetainedNativeUpload(t *testing.T) {
	d := &invalidatingDrawer{}
	painter, err := NewPainter(d)
	if err != nil {
		t.Fatal(err)
	}
	defer painter.Destroy()
	p := painter.(*Painter)
	img, err := p.NewImage(image.NewRGBA(image.Rect(0, 0, 2, 2)))
	if err != nil {
		t.Fatal(err)
	}
	defer img.Destroy()
	if err := p.InvalidatePresentation(); err != nil || d.invalidations != 1 {
		t.Fatal("没有转发 native upload 的呈现失效", err)
	}
	if width, height := img.Size(); width != 2 || height != 2 {
		t.Fatal("失效销毁了图片资源")
	}
	d.failure = errors.New("invalidate failed")
	if err := p.InvalidatePresentation(); !errors.Is(err, d.failure) {
		t.Fatal("丢失 native 呈现失效错误", err)
	}
	p.Begin(2, 2, 1)
	if err := p.InvalidatePresentation(); err == nil || d.invalidations != 2 {
		t.Fatal("允许在活动帧中失效呈现")
	}
	p.End()
}

// 硬裁剪保留与逻辑交集相交的完整物理像素，不额外乘一次边缘覆盖率。
func TestFractionalClipEnvelopeAndEmptyRestore(t *testing.T) {
	renderClip := func(scale float32, clip graphics.Rectangle, draw func(graphics.Painter)) image.Image {
		p, err := NewPainter(new(testDrawer))
		if err != nil {
			t.Fatal(err)
		}
		defer p.Destroy()
		img, err := p.RenderImage(12, 12, scale, func() { p.SetClipRect(clip); draw(p) })
		if err != nil {
			t.Fatal(err)
		}
		return img
	}

	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, clip := range []graphics.Rectangle{
			graphics.Rect(2.5/scale, 3.25/scale, 3/scale, 2.5/scale),
			graphics.Rect(-.5/scale, -.5/scale, 2/scale, 2/scale),
			graphics.Rect(1/scale, 1/scale, .1/scale, .1/scale),
			graphics.Rect(.5/scale, .5/scale, 0, 2/scale),
		} {
			img := renderClip(scale, clip, func(p graphics.Painter) {
				// 修改图元变换不能移动窗口局部裁剪。
				p.SetTransform(geometry.Translate(-4, -4))
				p.FillRect(graphics.Rect(0, 0, 30, 30), graphics.RGBA(255, 0, 0, 128))
			})
			left, top := int(math.Floor(float64(clip.X*scale))), int(math.Floor(float64(clip.Y*scale)))
			right, bottom := int(math.Ceil(float64((clip.X+clip.Width)*scale))), int(math.Ceil(float64((clip.Y+clip.Height)*scale)))
			for y := 0; y < 12; y++ {
				for x := 0; x < 12; x++ {
					want := color.RGBA{}
					if clip.Width > 0 && clip.Height > 0 && x >= left && x < right && y >= top && y < bottom {
						want = color.RGBA{R: 128, A: 128}
					}
					assertColorNear(t, img.At(x, y), want, 1)
				}
			}
		}
	}
	img := renderClip(1, graphics.Rectangle{}, func(p graphics.Painter) {
		p.SetClipRect(graphics.Rect(.5, .5, 0, 4))
		p.FillRect(graphics.Rect(0, 0, 12, 12), graphics.RGB(255, 0, 0))
		p.SetClipRect(graphics.Rectangle{})
		p.FillRect(graphics.Rect(2, 2, 2, 2), graphics.RGB(0, 255, 0))
		p.SetClipRect(graphics.Rect(8.1, 8.1, .1, .1))
		p.FillRect(graphics.Rect(0, 0, 12, 12), graphics.RGB(0, 0, 255))
	})
	assertColorNear(t, img.At(0, 0), color.RGBA{}, 0)
	assertColorNear(t, img.At(2, 2), color.RGBA{G: 255, A: 255}, 0)
	assertColorNear(t, img.At(8, 8), color.RGBA{B: 255, A: 255}, 0)
	assertColorNear(t, img.At(9, 8), color.RGBA{}, 0)
}

func TestRoundRectBorderCoverage(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, radius := range []geometry.CornerRadius{{TopLeft: 1, TopRight: 18, BottomRight: 5, BottomLeft: 0}, {TopLeft: 36, TopRight: 0, BottomRight: 36, BottomLeft: 0}, geometry.UniformCornerRadius(1)} {
			d := new(testDrawer)
			p, err := NewPainter(d)
			if err != nil {
				t.Fatal(err)
			}
			rect := geometry.Rect(4, 4, 48, 40)
			img, err := p.RenderImage(int(64*scale), int(54*scale), scale, func() {
				p.Clear(graphics.Color{})
				p.FillPath(utils.RoundRectBorderPath(rect, radius, 6), graphics.RGBA(200, 80, 40, 128))
			})
			if err != nil {
				t.Fatal(err)
			}
			outer := radius.Normalize(rect.Size)
			inner := rect.Inset(6)
			inside := outer.Inset(6).Normalize(inner.Size)
			mask := func(x, y float32) bool {
				pt := geometry.Point{X: x, Y: y}
				return outer.Contains(rect, pt) && !inside.Contains(inner, pt)
			}
			// 只对离真实几何边界至少0.75物理像素的位置断言满覆盖／零覆盖；
			// AA带内仍检查预乘及不重复合成，不把后端AA曲线压成金图。
			for y := 0; y < img.Bounds().Dy(); y++ {
				for x := 0; x < img.Bounds().Dx(); x++ {
					px, py := (float32(x)+.5)/scale, (float32(y)+.5)/scale
					value := mask(px, py)
					stable := true
					for _, dx := range []float32{-.75 / scale, 0, .75 / scale} {
						for _, dy := range []float32{-.75 / scale, 0, .75 / scale} {
							stable = stable && mask(px+dx, py+dy) == value
						}
					}
					pixel := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
					if pixel.A > 129 || pixel.R > pixel.A || pixel.G > pixel.A || pixel.B > pixel.A {
						t.Fatal("重复合成或非预乘像素", pixel)
					}
					if stable && ((value && pixel.A < 126) || (!value && pixel.A > 2)) {
						t.Fatalf("比例%g 圆角%+v 像素%d,%d：覆盖错误 %v 预期%v", scale, radius, x, y, pixel, value)
					}
				}
			}
			p.Destroy()
		}
	}
}

type patternedTextLayout struct {
	testTextLayout
	requests []image.Rectangle
}

func (*patternedTextLayout) MeasureSize() (float32, float32) { return 20000, 20 }
func (l *patternedTextLayout) Rasterize(_ float32, r image.Rectangle, _ []byte) (typography.TextBitmap, error) {
	l.requests = append(l.requests, r)
	b := typography.TextBitmap{Width: r.Dx(), Height: r.Dy(), Stride: r.Dx() * 4}
	b.Pixels = make([]byte, b.Stride*b.Height)
	for y := 0; y < b.Height; y++ {
		for x := 0; x < b.Width; x++ {
			i := b.PixOffset(x, y)
			b.Pixels[i], b.Pixels[i+3] = byte((x+r.Min.X)&127), 255
		}
	}
	return b, nil
}

// Expected values come from physical pixel coordinates, independently of the
// region planner. This catches misplaced regions and repeated per-region snaps.
func TestLongTextRegionPlacementAtFractionalScale(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 2} {
		l := &patternedTextLayout{}
		var drawer testDrawer
		base, err := NewPainter(&drawer)
		if err != nil {
			t.Fatal(err)
		}
		func() {
			defer base.Destroy()
			base.Begin(100, 40, scale)
			base.Clear(graphics.Color{})
			base.SetClipRect(geometry.Rect(8/scale, 0, 84/scale, 40/scale))
			origin := geometry.Point{X: -14999.75}
			base.DrawTextLayout(origin, l)
			base.End()
			// 绝对原点的半像素取舍与图片一致，保留跨零点的整数平移协变。
			start := int(math.Floor(float64(origin.X*scale) + 0.5))
			for x := 0; x < 100; x++ {
				want := color.RGBA{}
				if x >= 8 && x < 92 {
					want = color.RGBA{R: byte((x - start) & 127), A: 255}
				}
				got := color.RGBAModel.Convert(drawer.result.At(x, 5)).(color.RGBA)
				if got != want {
					t.Fatalf("scale=%g x=%d: %v want %v", scale, x, got, want)
				}
			}
			if len(l.requests) == 0 {
				t.Fatal("no raster request")
			}
			for _, r := range l.requests {
				if r.Min.X < 10000 || r.Dx() > 1024 || r.Dy() > 1024 {
					t.Fatal("unbounded or misplaced native request", r)
				}
			}
		}()
	}
}

// 独立输入的单个实色源像素，在设备整数平移后必须保持原像素，仅移动同样距离。
func TestDrawTextLayoutPreservesIntegerTranslationAcrossZero(t *testing.T) {
	pixels := make([]byte, 4*4*4)
	pixels[(1*4+2)*4] = 255
	pixels[(1*4+2)*4+3] = 255
	layout := &testTextLayout{bitmap: typography.TextBitmap{Width: 4, Height: 4, Stride: 16, Pixels: pixels}}
	base, err := NewPainter(&testDrawer{})
	if err != nil {
		t.Fatal(err)
	}
	defer base.Destroy()
	var reference *image.RGBA
	for shift := 0; shift < 2; shift++ {
		img, err := base.RenderImage(12, 12, 1, func() {
			base.SetTransform(geometry.Translate(float32(shift), 0))
			base.DrawTextLayout(geometry.Point{X: -.5, Y: 3}, layout)
		})
		if err != nil {
			t.Fatal(err)
		}
		rgba := img.(*image.RGBA)
		if got := rgba.RGBAAt(2+shift, 4); got != (color.RGBA{R: 255, A: 255}) {
			t.Fatalf("平移 %d 后预期的实色源像素丢失：%v", shift, got)
		}
		if reference == nil {
			reference = rgba
			continue
		}
		for y := 2; y < 9; y++ {
			for x := 0; x < 8; x++ {
				if got, want := rgba.RGBAAt(x+1, y), reference.RGBAAt(x, y); got != want {
					t.Fatalf("整数设备平移未保留源像素：(%d,%d) got=%v want=%v", x+1, y, got, want)
				}
			}
		}
	}
}

// 一个半透明红色源像素在分数平移后按双线性权重分布，预乘 RGBA8。
// 独立计算每个目标像素的权重；容差 1 仅覆盖 8 位采样量化。
func TestTextSubpixelPlacementPreservesRasterAndClip(t *testing.T) {
	base, err := NewPainter(&testDrawer{})
	if err != nil {
		t.Fatal(err)
	}
	defer base.Destroy()
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, stretch := range []float32{1, 1.5} {
			pixels := make([]byte, 4*4*4)
			pixels[(1*4+2)*4], pixels[(1*4+2)*4+3] = 128, 128
			layout := &testTextLayout{
				logicalScale: scale * stretch,
				bitmap:       typography.TextBitmap{Width: 4, Height: 4, Stride: 16, Pixels: pixels},
			}
			for _, clipped := range []bool{false, true} {
				for step := range 9 {
					dx := float32(step) / 8
					img, err := base.RenderImage(16, 16, scale, func() {
						base.SetTransform(geometry.Translate((3.25+dx)/scale, (4.5+dx)/scale).Scale(stretch, stretch))
						base.SetPixelSnap(graphics.PixelSnapNone)
						if clipped {
							base.SetClipRect(geometry.Rect(6/scale, 0, 10/scale, 16/scale))
						}
						base.DrawTextLayout(geometry.Point{}, layout)
					})
					if err != nil {
						t.Fatal(err)
					}
					for y := range 16 {
						for x := range 16 {
							wx := max(0, 1-math.Abs(float64(x)-(5.25+float64(dx))))
							wy := max(0, 1-math.Abs(float64(y)-(5.5+float64(dx))))
							v := uint8(math.Round(128 * wx * wy))
							if clipped && x < 6 {
								v = 0
							}
							assertColorNear(t, img.At(x, y), color.RGBA{R: v, A: v}, 1)
						}
					}
				}
				if layout.scale != scale*stretch || layout.rasterizes != 1 {
					t.Fatalf("平移或裁剪改变了栅格分辨率/复用：scale=%g stretch=%g raster=%g 次数=%d", scale, stretch, layout.scale, layout.rasterizes)
				}
			}
		}
	}
}
