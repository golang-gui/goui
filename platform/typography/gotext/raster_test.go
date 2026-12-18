package gotext

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/golang-gui/goui/platform/typography"
)

func TestStyleIsolation(t *testing.T) {
	c := newContext(t)
	l := newLayout(t, c, "MMM", typography.TextFormat{}, 300)
	_, cl := l.MeasureMetrics()
	w, h := l.MeasureSize()
	l.SetTextColor(1, 1, color.NRGBA{R: 255, A: 128})
	l.SetUnderline(1, 1, true)
	if x, y := l.MeasureSize(); x != w || y != h {
		t.Fatal("绘制样式改变尺寸")
	}
	// 只检查中间 M 内部的预乘红色像素。两侧黑色 M 不应被染色。
	b, err := l.Rasterize(1, image.Rect(0, 0, 300, 60), nil)
	if err != nil {
		t.Fatal(err)
	}
	seen := false
	for y := 0; y < b.Height; y++ {
		for x := 0; x < b.Width; x++ {
			i := b.PixOffset(x, y)
			if b.Pixels[i] == 0 {
				continue
			}
			seen = true
			if x < int(cl[1].X) || x >= int(math.Ceil(float64(cl[2].X))) || b.Pixels[i] != b.Pixels[i+3] || b.Pixels[i] > 128 {
				t.Fatalf("颜色越界或预乘错误 %d %v", x, b.Pixels[i:i+4])
			}
		}
	}
	if !seen {
		t.Fatal("未绘制范围颜色")
	}
	cl[0].Start = 9
	_, again := l.MeasureMetrics()
	if again[0].Start != 0 {
		t.Fatal("返回的度量污染布局")
	}
}

func TestMaskReuse(t *testing.T) {
	c := newContext(t).(*context)
	region := image.Rect(-2, -2, 60, 40)
	render := func(l typography.TextLayout, scale float32) []byte {
		t.Helper()
		b, err := l.Rasterize(scale, region, nil)
		if err != nil {
			t.Fatal(err)
		}
		return b.Pixels
	}
	a := newLayout(t, c, "M", typography.TextFormat{}, 60)
	black := render(a, 1)
	if len(c.masks.entries) != 1 {
		t.Fatal("未缓存字形")
	}
	var key maskKey
	for k := range c.masks.entries {
		key = k
	}
	first := c.masks.get(key)
	original := bytes.Clone(black)
	clear(black)
	a.Destroy()
	b := newLayout(t, c, "M", typography.TextFormat{TextColor: color.NRGBA{R: 255, A: 128}}, 60)
	red := render(b, 1)
	if len(c.masks.entries) != 1 || c.masks.get(key) != first {
		t.Fatal("颜色或布局变化未复用遮罩")
	}
	// sRGB 预乘 RGBA。检查整张图，半透明纯红的红色分量必须等于 alpha。
	// 8 位遮罩乘 128/255 时允许最后一次整数舍入相差 1。
	seen := false
	for i := 0; i < len(red); i += 4 {
		alpha := int(red[i+3])
		want := int(original[i+3]) * 128 / 255
		if red[i] != red[i+3] || red[i+1] != 0 || red[i+2] != 0 || alpha < want-1 || alpha > want+1 {
			t.Fatalf("像素 %d 的覆盖、颜色或预乘错误 %v", i/4, red[i:i+4])
		}
		seen = seen || alpha > 0
	}
	if !seen {
		t.Fatal("缺少前景像素")
	}
	b.SetTextColor(0, 1, color.Black)
	if !bytes.Equal(original, render(b, 1)) {
		t.Fatal("返回的像素存储或后续颜色改变了遮罩")
	}
	render(b, 1.25)
	if len(c.masks.entries) != 2 {
		t.Fatal("缩放应使用独立遮罩")
	}
	b.SetTextAlignment(typography.TextAlignEnd)
	w, _ := b.MeasureSize()
	b.SetSize(w+0.25, 40)
	if bytes.Equal(original, render(b, 1)) || len(c.masks.entries) != 3 {
		t.Fatal("丢失分数位置")
	}
	b.SetSize(w+1.25, 40)
	render(b, 1)
	if len(c.masks.entries) != 3 {
		t.Fatal("整数平移后应复用同相位的遮罩")
	}
	other := newContext(t).(*context)
	if len(other.masks.entries) != 0 {
		t.Fatal("上下文不应共享缓存")
	}
}

func TestMaskBudget(t *testing.T) {
	for _, size := range []int{1, 128} {
		var cache maskCache
		n := min(maxMasks, maxMaskBytes/(size*size))
		for i := range n {
			cache.add(maskKey{id: font.GID(i)}, image.NewAlpha(image.Rect(0, 0, size, size)))
		}
		newest := cache.get(maskKey{})
		cache.add(maskKey{id: font.GID(n)}, image.NewAlpha(image.Rect(0, 0, size, size)))
		if newest == nil || cache.get(maskKey{}) != newest || cache.get(maskKey{id: 1}) != nil || cache.bytes != n*size*size || len(cache.entries) != n || cache.recent.Len() != n {
			t.Fatalf("未按最近使用顺序淘汰 %d×%d 遮罩", size, size)
		}
	}
}

func TestOversizedMask(t *testing.T) {
	c := newContext(t).(*context)
	l := newLayout(t, c, "W", typography.TextFormat{Font: typography.FontInfo{Size: 480}}, 900)
	b, err := l.Rasterize(1, image.Rect(0, 0, 900, 900), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.masks.entries) != 0 || bytes.Count(b.Pixels, []byte{0}) == len(b.Pixels) {
		t.Fatal("大字形应直接绘制，不占用遮罩缓存")
	}
}

func TestRasterBaselineDoesNotChangeLayout(t *testing.T) {
	c := newContext(t).(*context)
	l := newLayout(t, c, "M\nM", typography.TextFormat{Font: typography.FontInfo{Size: 11}}, 100)
	before, clusters := l.MeasureMetrics()
	const scale = 1.25
	if len(before) != 2 || math.Mod(float64(before[0].Baseline)*scale, 1) == 0 {
		t.Fatalf("测试需要非整数像素基线 %v", before)
	}
	// 两行只有同一个无偏移字形。基线取整后两行应共享同一相位，
	// 保留测量值，整张预乘 RGBA 位图与对应区域裁剪逐字节一致。
	region := image.Rect(-2, -2, 50, 70)
	b, err := l.Rasterize(scale, region, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.masks.entries) != 1 {
		t.Fatalf("同一字形的基线相位未统一 %d", len(c.masks.entries))
	}
	for key := range c.masks.entries {
		if math.Mod(key.y, 1) != 0 {
			t.Fatalf("基线未取整 %g", key.y)
		}
	}
	sub := image.Rect(3, 7, 18, 38)
	crop, err := l.Rasterize(scale, sub, nil)
	if err != nil {
		t.Fatal(err)
	}
	for y := 0; y < crop.Height; y++ {
		src := (sub.Min.Y-region.Min.Y+y)*b.Stride + (sub.Min.X-region.Min.X)*4
		if !bytes.Equal(b.Pixels[src:src+crop.Stride], crop.Pixels[y*crop.Stride:(y+1)*crop.Stride]) {
			t.Fatalf("第 %d 行区域裁剪不一致", y)
		}
	}
	after, updated := l.MeasureMetrics()
	if !reflect.DeepEqual(before, after) || !reflect.DeepEqual(clusters, updated) {
		t.Fatal("绘制改变了布局度量")
	}
}

// 用 Go Regular 的 A/B 生成小型字体表，不依赖系统字体或外部图片。
func colorFont(t *testing.T, kind string) string {
	t.Helper()
	f, err := font.ParseTTF(bytes.NewReader(goregular.TTF))
	if err != nil {
		t.Fatal(err)
	}
	a, _ := f.NominalGlyph('A')
	b, _ := f.NominalGlyph('B')
	loader, err := ot.NewLoader(bytes.NewReader(goregular.TTF))
	if err != nil {
		t.Fatal(err)
	}
	var tables []ot.Table
	for _, tag := range loader.Tables() {
		if kind == "sbix" && (tag == ot.MustNewTag("glyf") || tag == ot.MustNewTag("loca")) {
			continue
		}
		data, err := loader.RawTable(tag)
		if err != nil {
			t.Fatal(err)
		}
		tables = append(tables, ot.Table{Tag: tag, Content: data})
	}
	add := func(name string, b []byte) { tables = append(tables, ot.Table{Tag: ot.MustNewTag(name), Content: b}) }
	var be = binary.BigEndian
	switch kind {
	case "sbix":
		maxp, _ := loader.RawTable(ot.MustNewTag("maxp"))
		count := int(be.Uint16(maxp[4:]))
		im := image.NewRGBA(image.Rect(0, 0, 16, 16))
		draw.Draw(im, im.Bounds(), image.NewUniform(color.RGBA{G: 255, A: 255}), image.Point{}, draw.Src)
		var buf bytes.Buffer
		if err := png.Encode(&buf, im); err != nil {
			t.Fatal(err)
		}
		// 16 ppem，左侧偏移 2 像素，图案底部位于基线。
		data := []byte{0, 1, 0, 1, 0, 0, 0, 1, 0, 0, 0, 12, 0, 16, 0, 72}
		offset := uint32(4 + 4*(count+1))
		for i := 0; i <= count; i++ {
			data = be.AppendUint32(data, offset)
			if i == int(a) {
				offset += uint32(8 + buf.Len())
			}
		}
		data = append(data, 0, 2, 0, 0, 'p', 'n', 'g', ' ')
		add(kind, append(data, buf.Bytes()...))
	case "SVG ":
		// 一个文档包含两个可见图案，A 是蓝色，B 是红色。两者都在基线上方。
		doc := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100"><g id="glyph%d"><path fill="#0000ff" d="M-8 -100C93 -102 100 -76 101 1L-8 0Z"/></g><path id="glyph%d" fill="red" d="M-8 -100C93 -102 100 -76 101 1L-8 0Z"/></svg>`, a, b)
		data := []byte{0, 0, 0, 0, 0, 10, 0, 0, 0, 0, 0, 1}
		data = be.AppendUint16(data, uint16(a))
		data = be.AppendUint16(data, uint16(b))
		data = be.AppendUint32(data, 14)
		data = be.AppendUint32(data, uint32(len(doc)))
		add(kind, append(data, doc...))
	case "COLR":
		// 两层完全重叠，先画红色，再画绿色。透明度应只在最后合成时应用一次。
		data := []byte{0, 0, 0, 1, 0, 0, 0, 14, 0, 0, 0, 20, 0, 2}
		for _, v := range []uint16{uint16(a), 0, 2, uint16(b), 0, uint16(b), 1} {
			data = be.AppendUint16(data, v)
		}
		add(kind, data)
		add("CPAL", []byte{0, 0, 0, 2, 0, 1, 0, 2, 0, 0, 0, 14, 0, 0, 0, 0, 255, 255, 0, 255, 0, 255})
	}
	slices.SortFunc(tables, func(a, b ot.Table) int { return int(a.Tag) - int(b.Tag) })
	path := filepath.Join(t.TempDir(), "test.ttf")
	if err := os.WriteFile(path, ot.WriteOpentype(tables, ot.TrueType), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestColorGlyphs(t *testing.T) {
	for _, kind := range []string{"sbix", "SVG ", "COLR"} {
		t.Run(kind, func(t *testing.T) {
			c := newContext(t)
			if err := c.AddFont(colorFont(t, kind)); err != nil {
				t.Fatal(err)
			}
			l := newLayout(t, c, "A", typography.TextFormat{Font: typography.FontInfo{Family: "Go", Size: 12}}, 80)
			lines, cs := l.MeasureMetrics()
			for _, scale := range []float32{1, 1.25, 1.375, 2, 1} {
				for _, alpha := range []uint8{255, 128} {
					l.SetTextColor(0, 1, color.NRGBA{R: 255, A: alpha})
					area := image.Rect(-5, -8, 70, 60)
					full, err := l.Rasterize(scale, area, nil)
					if err != nil {
						t.Fatal(err)
					}
					seen := false
					// 采样预乘 sRGB。COLR 的抗锯齿边界会露出下层红色，只在完全覆盖处验证绿色。
					for i := 0; i < len(full.Pixels); i += 4 {
						r, g, b, a := full.Pixels[i], full.Pixels[i+1], full.Pixels[i+2], full.Pixels[i+3]
						if r > a || g > a || b > a || a > alpha {
							t.Fatalf("预乘或透明度错误 %v", full.Pixels[i:i+4])
						}
						if a == alpha && ((kind == "SVG " && b == a && g == 0 && r == 0) || (kind != "SVG " && g == a && b == 0 && r == 0)) {
							seen = true
						}
					}
					if !seen {
						t.Fatalf("未发现目标原色 scale=%v alpha=%d", scale, alpha)
					}
					if kind != "COLR" {
						pen := int(math.Round(float64(lines[0].Baseline) * float64(scale)))
						i := full.PixOffset(8-area.Min.X, pen-6-area.Min.Y)
						if full.Pixels[i+3] != alpha {
							t.Fatal("图案未正确对齐到基线")
						}
					}
					sub := image.Rect(3, 2, 12, 16)
					crop, err := l.Rasterize(scale, sub, nil)
					if err != nil {
						t.Fatal(err)
					}
					for y := 0; y < crop.Height; y++ {
						i := full.PixOffset(sub.Min.X-area.Min.X, sub.Min.Y-area.Min.Y+y)
						if !bytes.Equal(full.Pixels[i:i+crop.Stride], crop.Pixels[y*crop.Stride:(y+1)*crop.Stride]) {
							t.Fatalf("区域绘制差异 %d", y)
						}
					}
				}
			}
			after, updated := l.MeasureMetrics()
			if !reflect.DeepEqual(after, lines) || !reflect.DeepEqual(updated, cs) {
				t.Fatal("颜色和倍率影响布局")
			}
		})
	}
}
