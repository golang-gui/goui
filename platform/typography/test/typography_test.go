package test

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/graphics/software"
	"github.com/golang-gui/goui/platform/typography"
	"github.com/golang-gui/goui/platform/typography/gotext"
	"github.com/golang-gui/goui/platform/typography/internal/typographytest"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
)

func TestMain(m *testing.M) { os.Exit(typographytest.Main(m)) }

// 每个叶子测试在实际调用原生 API 的 goroutine 锁线程，并独立拥有排版上下文。
// 字体来自固定 testdata，不连接桌面，也不让父测试的线程锁掩盖子测试的问题。
func newTestContext(t *testing.T, create func() (typography.Context, error)) typography.Context {
	t.Helper()
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	ctx, err := create()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ctx.Destroy)
	if err := ctx.AddFont("testdata/MiSansLatin-Normal.ttf"); err != nil {
		t.Fatal(err)
	}
	return ctx
}

func TestTypography(t *testing.T) {
	testTypography(t, newContext)
}

func TestGoTextTypography(t *testing.T) {
	testTypography(t, gotext.NewIsolatedContext)
}

func testTypography(t *testing.T, create func() (typography.Context, error)) {
	// 当前布局起始边固定在左侧。RTL 只改变行内顺序，软换行与硬分段都沿用同一对齐框。
	t.Run("LayoutAlignment", func(t *testing.T) {
		ctx := newTestContext(t, create)
		const width = 320
		const text = "אבג\nabc\nאבג 123"
		l, err := ctx.NewTextLayout(text, typography.TextFormat{Font: typography.FontInfo{Size: 12}}, width, 200)
		if err != nil {
			t.Fatal(err)
		}
		defer l.Destroy()
		for _, wrap := range []typography.WrapMode{typography.WrapNone, typography.WrapWordChar} {
			l.SetWrapMode(wrap)
			for _, align := range []typography.TextAlignment{typography.TextAlignBegin, typography.TextAlignEnd, typography.TextAlignCenter, typography.TextAlignFill} {
				l.SetTextAlignment(align)
				lines, cs := l.MeasureMetrics()
				if len(lines) != 3 || len(cs) < 3 || cs[0].Direction != typography.TextRightToLeft || cs[0].X <= cs[1].X {
					t.Fatalf("RTL 行内排列错误 %v %v", lines, cs)
				}
				for _, line := range lines {
					var want float32
					switch align {
					case typography.TextAlignEnd:
						want = width - line.Width
					case typography.TextAlignCenter:
						want = (width - line.Width) / 2
					}
					// 原生排版器可能把起点取整到相邻的整 DIP。
					if math.Abs(float64(line.X-want)) > .5 {
						t.Fatalf("换行 %v 对齐 %v 行首 %d 的 X=%g，期望 %g", wrap, align, line.Start, line.X, want)
					}
				}
				if cs[2].X != lines[0].X {
					t.Fatalf("RTL 最左交互单元 %g 与行起点 %g 不一致", cs[2].X, lines[0].X)
				}
			}
		}
	})

	t.Run("Bidi", func(t *testing.T) {
		ctx := newTestContext(t, create)
		// 两段希伯来文包围数字，逻辑顺序与视觉顺序不同。各后端的
		// 字体、字宽可以不同，但数字仍应从左向右，两侧单词应交换位置。
		const text = "abc אבג 123 דהו xyz"
		l, err := ctx.NewTextLayout(text, typography.TextFormat{WrapMode: typography.WrapWordChar}, 800, 100)
		if err != nil {
			t.Fatal(err)
		}
		defer l.Destroy()
		lines, cs := l.MeasureMetrics()
		if len(lines) != 1 {
			t.Fatalf("意外换行 %v", lines)
		}
		x := func(r rune) float32 {
			for _, c := range cs {
				if text[c.Start:c.Start+c.Length] == string(r) {
					return c.X
				}
			}
			t.Fatalf("未找到 %c 的交互单元 %v", r, cs)
			return 0
		}
		last := x('a')
		for _, r := range "bcוהד123גבאxyz" {
			pos := x(r)
			if pos <= last {
				t.Fatalf("嵌套方向排列错误，%c 的横坐标 %v 应大于 %v，%v", r, pos, last, cs)
			}
			last = pos
		}
		l.SetSize(35, 100)
		l.MeasureMetrics()
		l.SetSize(800, 100)
		reflow, after := l.MeasureMetrics()
		if !reflect.DeepEqual(lines, reflow) || !reflect.DeepEqual(cs, after) {
			t.Fatal("宽度往返后双向排版改变")
		}
	})

	red := graphics.RGB(180, 0, 0)
	green := graphics.RGB(0, 180, 0)
	blue := graphics.RGB(0, 0, 180)
	gray := graphics.RGB(160, 160, 160)
	white := graphics.RGB(250, 250, 250)

	fontName := "MiSans Latin Normal"
	wrap := typography.WrapWordChar
	align := typography.TextAlignEnd

	t.Run("rasterize", func(t *testing.T) {
		ctx := newTestContext(t, create)
		layout, err := newRichTextLayout(ctx, 200, 100, fontName, wrap, align, white)
		if err != nil {
			t.Fatal(err)
		}
		defer layout.Destroy()

		// Each call is a fresh rasterization result owned by the caller.
		bmp1, err := layout.Rasterize(1.0, typographytest.RasterRegion(layout, 1.0), nil)
		if err != nil {
			t.Fatal(err)
		}
		if bmp1.Pixels == nil {
			t.Fatal("first call should return pixels")
		}

		reuse := make([]byte, len(bmp1.Pixels))
		bmp2, err := layout.Rasterize(1.0, typographytest.RasterRegion(layout, 1.0), reuse[:0])
		if err != nil {
			t.Fatal(err)
		}
		if len(bmp2.Pixels) != 0 && &bmp2.Pixels[0] != &reuse[0] {
			t.Fatal("Rasterize did not reuse a sufficiently large caller buffer")
		}
		if !bytes.Equal(bmp1.Pixels, bmp2.Pixels) {
			t.Fatal("repeated rasterization produced different pixels")
		}

		// A different scale changes physical dimensions.
		bmp3, err := layout.Rasterize(2.0, typographytest.RasterRegion(layout, 2.0), nil)
		if err != nil {
			t.Fatal(err)
		}
		if bmp3.Pixels == nil {
			t.Fatal("different-scale call should return pixels")
		}
		if bmp3.Width == bmp1.Width {
			t.Fatal("different scale should produce different width")
		}

		// Layout mutations affect subsequent rasterization.
		layout.SetTextColor(0, 3, color.RGBA{R: 200, G: 30, B: 30, A: 255})
		bmp4, err := layout.Rasterize(1.0, typographytest.RasterRegion(layout, 1.0), nil)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Equal(bmp1.Pixels, bmp4.Pixels) {
			t.Fatal("pixels should change after a rendering setter")
		}
		if _, err := layout.Rasterize(0, typographytest.RasterRegion(layout, 0), nil); err == nil {
			t.Fatal("zero raster scale did not return an error")
		}
	})

	t.Run("lifecycle", func(t *testing.T) {
		ctx := newTestContext(t, create)
		layout, err := ctx.NewTextLayout("lifecycle", typography.TextFormat{
			Font:      typography.FontInfo{Family: fontName, Size: 12},
			WrapMode:  typography.WrapNone,
			TextAlign: typography.TextAlignBegin,
			TextColor: color.Black,
		}, 100, 30)
		if err != nil {
			t.Fatal(err)
		}

		changed, destroyed := 0, 0
		changedHandle := layout.ConnectChanged(func() { changed++ })
		destroyHandle := layout.ConnectDestroy(func() { destroyed++ })
		layout.SetSize(120, 30)
		layout.SetSize(120, 30)
		if changed != 1 {
			t.Fatalf("changed notifications = %d, want 1", changed)
		}
		changedHandle.Disconnect()
		layout.SetTextAlignment(typography.TextAlignCenter)
		if changed != 1 {
			t.Fatal("disconnected changed listener was called")
		}

		layout.Destroy()
		layout.Destroy()
		if destroyed != 1 {
			t.Fatalf("destroy notifications = %d, want 1", destroyed)
		}
		if _, err := layout.Rasterize(1, image.Rectangle{}, nil); err == nil {
			t.Fatal("destroyed layout could still be rasterized")
		}
		destroyHandle.Disconnect()
	})

	t.Run("text", func(t *testing.T) {
		ctx := newTestContext(t, create)
		layout, err := newRichTextLayout(ctx, 200, 100, fontName, wrap, align, white)
		if err != nil {
			t.Fatal(err)
		}
		defer layout.Destroy()

		bitmap, err := layout.Rasterize(1.0, typographytest.RasterRegion(layout, 1.0), nil)
		if err != nil {
			t.Fatal(err)
		}

		err = savePng(filepath.Join(t.TempDir(), "text-1x.png"), bitmap)
		if err != nil {
			t.Fatal(err)
		}

		bitmap, err = layout.Rasterize(2.0, typographytest.RasterRegion(layout, 2.0), nil)
		if err != nil {
			t.Fatal(err)
		}

		err = savePng(filepath.Join(t.TempDir(), "text-2x.png"), bitmap)
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("normal", func(t *testing.T) {
		ctx := newTestContext(t, create)
		layout, err := newRichTextLayout(ctx, 200, 100, fontName, wrap, align, white)
		if err != nil {
			t.Fatal(err)
		}
		defer layout.Destroy()

		bitmap, err := layout.Rasterize(1.0, typographytest.RasterRegion(layout, 1.0), nil)
		if err != nil {
			t.Fatal(err)
		}

		err = savePng(filepath.Join(t.TempDir(), "normal-text.png"), bitmap)
		if err != nil {
			t.Fatal(err)
		}

		painter, err := newTestPainter(ctx)
		if err != nil {
			t.Fatal(err)
		}

		defer painter.Destroy()
		painter.Begin(200, 100, 1.0)
		drawLayoutMetrics(painter, layout, green, blue, gray, red)
		painter.End()

		err = savePng(filepath.Join(t.TempDir(), "normal-output.png"), painter.result)
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("small", func(t *testing.T) {
		ctx := newTestContext(t, create)
		layout, err := newRichTextLayout(ctx, 200, 20, fontName, wrap, align, white)
		if err != nil {
			t.Fatal(err)
		}
		defer layout.Destroy()

		bitmap, err := layout.Rasterize(1.0, typographytest.RasterRegion(layout, 1.0), nil)
		if err != nil {
			t.Fatal(err)
		}

		err = savePng(filepath.Join(t.TempDir(), "small-text.png"), bitmap)
		if err != nil {
			t.Fatal(err)
		}

		painter, err := newTestPainter(ctx)
		if err != nil {
			t.Fatal(err)
		}

		defer painter.Destroy()
		painter.Begin(200, 100, 1.0)
		drawLayoutMetrics(painter, layout, green, blue, gray, red)
		painter.End()

		err = savePng(filepath.Join(t.TempDir(), "small-output.png"), painter.result)
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("large", func(t *testing.T) {
		ctx := newTestContext(t, create)
		layout, err := newRichTextLayout(ctx, 400, 400, fontName, wrap, align, white)
		if err != nil {
			t.Fatal(err)
		}
		defer layout.Destroy()

		bitmap, err := layout.Rasterize(1.0, typographytest.RasterRegion(layout, 1.0), nil)
		if err != nil {
			t.Fatal(err)
		}

		err = savePng(filepath.Join(t.TempDir(), "large-text.png"), bitmap)
		if err != nil {
			t.Fatal(err)
		}

		painter, err := newTestPainter(ctx)
		if err != nil {
			t.Fatal(err)
		}

		defer painter.Destroy()
		painter.Begin(400, 400, 1.0)
		drawLayoutMetrics(painter, layout, green, blue, gray, red)
		painter.End()

		err = savePng(filepath.Join(t.TempDir(), "large-output.png"), painter.result)
		if err != nil {
			t.Fatal(err)
		}
	})
}

func savePng(filename string, img image.Image) (err error) {
	var buf bytes.Buffer
	buf.Grow(img.Bounds().Dx() * img.Bounds().Dy())
	err = png.Encode(&buf, img)
	if err != nil {
		return
	}
	return os.WriteFile(filename, buf.Bytes(), 0666)
}

func newRichTextLayout(ctx typography.Context, width, height int, font string, wrap typography.WrapMode, align typography.TextAlignment, textColor graphics.Color) (typography.TextLayout, error) {
	text := "abp中国中文👨‍👩‍👧‍👦 مشروع "
	format := typography.TextFormat{
		Font: typography.FontInfo{
			Family: font,
			Size:   12,
		},
		WrapMode:  wrap,
		TextAlign: align,
		TextColor: textColor,
	}

	layout, err := ctx.NewTextLayout(text, format, float32(width), float32(height))
	if err != nil {
		return nil, err
	}

	//layout.SetTextFont(0, 3, typography.FontInfo{
	//	Family: "mono sans",
	//	Size:   24,
	//})
	layout.SetTextColor(0, 3, color.RGBA{R: 160, A: 255})
	layout.SetUnderline(0, 1, true)
	layout.SetStrikethrough(1, 2, true)
	return layout, nil
}

func drawLayoutMetrics(painter graphics.Painter, layout typography.TextLayout, layoutColor, lineColor, baselineColor, clusterColor graphics.Color) {
	width, height := layout.MeasureSize()
	lines, clusters := layout.MeasureMetrics()
	painter.DrawRect(graphics.Rect(0, 0, width, height), 1, layoutColor)
	painter.DrawTextLayout(graphics.Point{}, layout)

	for _, line := range lines {
		p0 := graphics.Point{X: line.X, Y: line.Baseline}
		p1 := graphics.Point{X: line.X + line.Width, Y: line.Baseline}
		painter.DrawLine(p0, p1, 1, baselineColor)
		rect := graphics.Rect(line.X, line.Y, line.Width, line.Height)
		painter.DrawRect(rect, 1, lineColor)
	}

	for _, cluster := range clusters {
		rect := graphics.Rect(cluster.X, cluster.Y, cluster.Width, cluster.Height)
		painter.DrawRect(rect, 1, clusterColor)
	}
}

type testPainter struct {
	result image.Image
	graphics.Painter
}

func (*testPainter) Transparent() bool { return false }

func newTestPainter(typo typography.Context) (_ *testPainter, err error) {
	p := new(testPainter)
	p.Painter, err = software.NewPainter(p)
	if err != nil {
		return nil, err
	}
	return p, nil
}

func (d *testPainter) Draw(img image.Image) error {
	d.result = img
	return nil
}

// MiSans Latin 缺少 U+266A，Go 和 Go Mono 均有独立字形且 advance 不同。
// 直接请求两个实际字体作为参照，检查同一布局中的独立范围、覆盖与快照。
func TestFontFallback(t *testing.T) {
	t.Run("Native", func(t *testing.T) { testFontFallback(t, newTestContext(t, newContext)) })
	t.Run("GoText", func(t *testing.T) { testFontFallback(t, newTestContext(t, gotext.NewIsolatedContext)) })
}

func testFontFallback(t *testing.T, ctx typography.Context) {
	dir := t.TempDir()
	for name, data := range map[string][]byte{"Go": goregular.TTF, "Go Mono": gomono.TTF} {
		path := filepath.Join(dir, name+".ttf")
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		if err := ctx.AddFont(path); err != nil {
			t.Fatal(err)
		}
	}
	makeLayout := func(text string, font typography.FontInfo) typography.TextLayout {
		t.Helper()
		l, err := ctx.NewTextLayout(text, typography.TextFormat{Font: font}, 800, 120)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(l.Destroy)
		return l
	}
	width := func(l typography.TextLayout) float32 { w, _ := l.MeasureSize(); return w }
	const sample = "♪"
	primary := typography.FontInfo{Family: "MiSans Latin", Size: 36}
	a := width(makeLayout(sample, typography.FontInfo{Family: "Go", Size: 36}))
	b := width(makeLayout(sample, typography.FontInfo{Family: "Go Mono", Size: 36}))
	if math.Abs(float64(a-b)) < 1 {
		t.Fatalf("参照字体无法区分 %v %v", a, b)
	}
	// 通用主字体的拉丁字形必须优先于显式回退。缺字时才选择回退。
	plain := typography.FontInfo{Size: 36}
	with := plain
	with.Fallback = "Go Mono"
	if width(makeLayout("iiii", plain)) != width(makeLayout("iiii", with)) {
		t.Fatal("回退覆盖了默认主字体")
	}
	if err := ctx.SetFontFallback("GOUI missing", "Go", "Go Mono"); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetFontFallback("Go Mono", ""); err == nil {
		t.Fatal("接受非法回退")
	}
	old := makeLayout(sample, primary)
	if w := width(old); w != a {
		t.Fatalf("全局回退 %v，预期 %v (另一候选 %v)", w, a, b)
	}
	local := primary
	local.Fallback = typography.FontFallbacks("Go Mono", "Go")
	l := makeLayout(sample+sample+sample, local)
	if l.Format().Font != local {
		t.Fatal("基础字体被内部名称覆盖")
	}
	if _, err := ctx.NewTextLayout(sample, typography.TextFormat{Font: typography.FontInfo{Fallback: "Go\x00"}}, 800, 120); err == nil {
		t.Fatal("接受非法基础回退")
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("接受非法范围回退")
			}
		}()
		l.SetTextFont(0, len(sample), typography.FontInfo{Fallback: "Go\x00"})
	}()
	if err := ctx.SetFontFallback("Go Mono"); err != nil {
		t.Fatal(err)
	}
	if w := width(makeLayout(sample, primary)); w != b {
		t.Fatalf("新布局回退 %v，预期 %v", w, b)
	}
	if err := ctx.SetFontFallback(); err != nil {
		t.Fatal(err)
	}
	old.SetSize(500, 120)
	old.SetTextFont(0, len(sample), primary)
	if width(old) != a {
		t.Fatal("旧布局字体环境变化")
	}
	l.SetTextFont(len(sample), len(sample), primary)
	_, clusters := l.MeasureMetrics()
	if len(clusters) != 3 {
		t.Fatal(clusters)
	}
	for i, want := range []float32{b, a, b} {
		// 三个相邻 advance 经原生累计坐标相减，允许 1/1024 DIP 的 Pango 单位误差。
		if math.Abs(float64(clusters[i].Width-want)) > 1.0/1024 {
			t.Fatalf("范围 %d 实际 %v，预期 %v，候选 %v / %v", i, clusters, want, a, b)
		}
	}
	if _, err := l.Rasterize(1.5, typographytest.RasterRegion(l, 1.5), nil); err != nil {
		t.Fatal(err)
	}
	l.SetTextFont(0, len(l.Text()), primary)
	if w := width(l); math.Abs(float64(w-3*a)) > 1.0/1024 {
		t.Fatalf("清除范围回退后宽度 %v，预期 %v", w, 3*a)
	}
	for _, text := range []string{"", "A\n\nA\n"} {
		plain := makeLayout(text, primary)
		with := makeLayout(text, local)
		a, _ := plain.MeasureMetrics()
		b, _ := with.MeasureMetrics()
		if !reflect.DeepEqual(a, b) {
			t.Fatalf("回退改变主字体行度量 %q: %v / %v", text, a, b)
		}
	}
}

func TestFontCollectionSnapshot(t *testing.T) {
	t.Run("Native", func(t *testing.T) { testFontCollectionSnapshot(t, newContext) })
	t.Run("GoText", func(t *testing.T) { testFontCollectionSnapshot(t, gotext.NewIsolatedContext) })
}

func testFontCollectionSnapshot(t *testing.T, create func() (typography.Context, error)) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	c, err := create()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Destroy()
	other, err := create()
	if err != nil {
		t.Fatal(err)
	}
	defer other.Destroy()
	format := typography.TextFormat{Font: typography.FontInfo{Family: "Go Mono", Size: 36}}
	makeLayout := func(c typography.Context) typography.TextLayout {
		l, err := c.NewTextLayout("iiiWWW", format, 800, 120)
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	old := makeLayout(c)
	defer old.Destroy()
	w, h := old.MeasureSize()
	file := filepath.Join(t.TempDir(), "mono.ttf")
	if err := os.WriteFile(file, gomono.TTF, 0600); err != nil {
		t.Fatal(err)
	}
	if err := c.AddFont(file); err != nil {
		t.Fatal(err)
	}
	old.SetSize(700, 120)
	old.SetTextFont(0, len(old.Text()), format.Font)
	peer := makeLayout(other)
	defer peer.Destroy()
	for _, l := range []typography.TextLayout{old, peer} {
		if x, y := l.MeasureSize(); x != w || y != h {
			t.Fatalf("私有注册污染旧布局或其他 Context: %v,%v -> %v,%v", w, h, x, y)
		}
	}
	fresh := makeLayout(c)
	defer fresh.Destroy()
	_, clusters := fresh.MeasureMetrics()
	if len(clusters) != 6 || clusters[0].Width != clusters[3].Width {
		t.Fatalf("私有等宽字体未生效: %v", clusters)
	}
}
