package gotext

import (
	"bytes"
	"image"
	"math"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/go-text/typesetting/font"

	"github.com/golang-gui/goui/platform/typography"
)

func TestClusterBoundaries(t *testing.T) {
	c := newContext(t)
	const text = "e\u0301\r\n👨‍👩‍👧‍👦\nאב\n"
	l := newLayout(t, c, text, typography.TextFormat{WrapMode: typography.WrapChar}, 200)
	lines, cl := l.MeasureMetrics()
	if len(lines) != 4 || len(cl) != 4 || lines[3].Start != len(text) || lines[3].Height <= 0 {
		t.Fatalf("段落或交互单元错误 %v %v", lines, cl)
	}
	for i, s := range []string{"e\u0301", "👨‍👩‍👧‍👦", "א", "ב"} {
		if text[cl[i].Start:cl[i].Start+cl[i].Length] != s {
			t.Fatalf("交互单元 %d 的字节范围错误 %+v", i, cl[i])
		}
	}
	if cl[2].Direction != typography.TextRightToLeft || cl[2].X <= cl[3].X {
		t.Fatalf("RTL 位置错误 %v", cl)
	}
	l.SetSize(1, 200)
	_, after := l.MeasureMetrics()
	if len(after) != 4 || after[1].Length != cl[1].Length {
		t.Fatal("窄行拆开了组合字符")
	}
}

func TestWrapAndAlignment(t *testing.T) {
	c := newContext(t)
	l := newLayout(t, c, "AA BB", typography.TextFormat{}, 400)
	_, cs := l.MeasureMetrics()
	if len(cs) != 5 {
		t.Fatal("ASCII 交互单元数量", len(cs))
	}
	width := cs[3].X + cs[3].Width/2
	l.SetSize(width, 100)
	l.SetWrapMode(typography.WrapWordChar)
	l.SetTextAlignment(typography.TextAlignEnd)
	lines, cs := l.MeasureMetrics()
	if len(lines) != 2 || lines[1].Start != 3 || lines[0].Length != 3 {
		t.Fatalf("词边界错误 %v", lines)
	}
	for _, ln := range lines {
		if math.Abs(float64(ln.X+ln.Width-width)) > 0.001 {
			t.Fatalf("行末未对齐 %v", ln)
		}
	}
	if cs[3].X != lines[1].X || cs[3].LineIndex != 1 {
		t.Fatal("换行度量未更新")
	}
	l.SetWrapMode(typography.WrapNone)
	l.SetSize(400, 100)
	l.SetTextAlignment(typography.TextAlignCenter)
	lines, _ = l.MeasureMetrics()
	if len(lines) != 1 || lines[0].X != (400-lines[0].Width)/2 {
		t.Fatalf("居中错误 %v", lines)
	}
}

func TestInvisibleSpaces(t *testing.T) {
	l := newLayout(t, newContext(t), "A\u205fB", typography.TextFormat{}, 300)
	_, cs := l.MeasureMetrics()
	if len(cs) != 3 || cs[1].Length != 3 || cs[1].Width <= 0 {
		t.Fatalf("空格度量错误 %v", cs)
	}
	if _, err := l.Rasterize(1, image.Rect(0, 0, 300, 60), nil); err != nil {
		t.Fatal(err)
	}
}

func TestJustifiedLines(t *testing.T) {
	c := newContext(t)
	for _, text := range []string{"中文排版测试", "かなカナ文字", "一二三四\n五六", "一二\ufffc三四五六"} {
		l := newLayout(t, c, text, typography.TextFormat{WrapMode: typography.WrapWordChar}, 400)
		if i := strings.IndexRune(text, '\ufffc'); i >= 0 {
			l.SetPlaceholder(i, &typography.PlaceholderMetrics{Width: 4, Height: 8, Baseline: 6})
		}
		_, plain := l.MeasureMetrics()
		w := plain[3].X + plain[3].Width/2
		l.SetSize(w, 200)
		natural, _ := l.MeasureMetrics()
		l.SetTextAlignment(typography.TextAlignFill)
		lines, cs := l.MeasureMetrics()
		if len(lines) < 2 || len(lines) != len(natural) || math.Abs(float64(lines[0].Width-w)) > 1e-4 || lines[0].Length != natural[0].Length {
			t.Errorf("两端对齐未填满首行或改变断行 %q %.3f %v", text, w, lines)
		}
		for i, line := range lines {
			if i == len(lines)-1 || strings.HasPrefix(text[line.Start+line.Length:], "\n") {
				if line.Width != natural[i].Width {
					t.Fatalf("拉伸段末行 %q %v", text, line)
				}
			}
		}
		for _, cl := range cs {
			if text[cl.Start:cl.Start+cl.Length] == "\ufffc" && cl.Width != 4 {
				t.Fatal("占位符被拉伸")
			}
		}
	}
}

func TestTrailingSpaceAndBidiIsolation(t *testing.T) {
	c := newContext(t)
	l := newLayout(t, c, "a b cdef", typography.TextFormat{WrapMode: typography.WrapWordChar}, 400)
	_, plain := l.MeasureMetrics()
	width := plain[4].X + plain[4].Width/2
	l.SetSize(width, 100)
	l.SetTextAlignment(typography.TextAlignFill)
	lines, cs := l.MeasureMetrics()
	if cs[1].Width <= plain[1].Width || cs[3].Width != plain[3].Width || lines[0].Width != width {
		t.Errorf("行尾空格参与了扩展 %v", lines)
	}
	// 外部的首个强字符在隔离段之后，基方向应为 LTR。
	iso := newLayout(t, c, "\u2067אב\u2069abc", typography.TextFormat{}, 400)
	lines, _ = iso.MeasureMetrics()
	if lines[0].X != 0 {
		t.Errorf("隔离段改变了段落方向 %+v", lines)
	}
}

func TestBidiSoftWrap(t *testing.T) {
	// 段内的空格原本位于两个 RTL 单词之间。换行后它成为 LTR 行的末尾，
	// 应位于第一个单词的右侧，同时保留原始字节位置。
	const text = "a אב גד"
	l := newLayout(t, newContext(t), text, typography.TextFormat{WrapMode: typography.WrapWordChar}, 400)
	_, cs := l.MeasureMetrics()
	if len(cs) != 7 || cs[4].Direction != typography.TextRightToLeft {
		t.Fatalf("未形成预期的段内 RTL 空格 %+v", cs)
	}
	var width float32
	for _, cl := range cs[:5] {
		width += cl.Width
	}
	l.SetSize(width+cs[5].Width/2, 80)
	lines, wrapped := l.MeasureMetrics()
	if len(lines) != 2 || lines[1].Start != len("a אב ") || len(wrapped) != len(cs) {
		t.Fatalf("换行位置错误 %+v", lines)
	}
	space := wrapped[4]
	if space.Start != cs[4].Start || space.Direction != typography.TextLeftToRight || space.X <= wrapped[2].X {
		t.Fatalf("换行后未重置行尾空格方向 %+v", wrapped)
	}
}

func TestWrapKerning(t *testing.T) {
	c := newContext(t)
	if err := c.AddFont(filepath.Join("..", "test", "testdata", "MiSansLatin-Normal.ttf")); err != nil {
		t.Fatal(err)
	}
	f := typography.TextFormat{Font: typography.FontInfo{Family: "MiSans Latin", Size: 30}}
	width := func(s string) float32 {
		w, _ := newLayout(t, c, s, f, 400).MeasureSize()
		return w
	}
	// AV 的字距调整只对同一行生效。段落中的前两个字母可以挤进这个宽度，
	// 真正的独立 AV 则放不下，排版器必须退回前一个断点。
	const text = "AVAV"
	wide := newLayout(t, c, text, f, 400)
	_, cs := wide.MeasureMetrics()
	pair := width("AV")
	if len(cs) != 4 || cs[2].X >= pair || cs[0].Width >= width("A") {
		t.Fatalf("固定字体缺少预期的字距调整 %v", cs)
	}
	for _, mode := range []typography.WrapMode{typography.WrapChar, typography.WrapWordChar} {
		f.WrapMode = mode
		l := newLayout(t, c, text, f, (cs[2].X+pair)/2)
		lines, clusters := l.MeasureMetrics()
		if len(lines) != 4 || len(clusters) != 4 {
			t.Fatalf("换行后未按实际字宽回退断点 %v", lines)
		}
		for i, line := range lines {
			if line.Start != i || line.Length != 1 || line.Width != width(text[i:i+1]) || clusters[i].Width != line.Width {
				t.Fatalf("跨行字距污染行宽或交互单元 %v", lines)
			}
		}
		l.SetSize(pair, 200)
		pairs, _ := l.MeasureMetrics()
		if len(pairs) != 2 || pairs[0].Width != pair || pairs[1].Width != pair {
			t.Fatalf("相邻行的字距没有独立计算 %v", pairs)
		}
		l.SetSize((cs[2].X+pair)/2, 200)
		again, after := l.MeasureMetrics()
		if !reflect.DeepEqual(lines, again) || !reflect.DeepEqual(clusters, after) {
			t.Fatal("宽度往返改变了断行或交互单元")
		}
	}
}

func TestSoftHyphen(t *testing.T) {
	c := newContext(t)
	f := typography.TextFormat{WrapMode: typography.WrapWordChar}
	const text = "ab\u00adcd"
	l := newLayout(t, c, text, f, 400)
	ref := newLayout(t, c, "ab-", f, 400)
	w, _ := ref.MeasureSize()
	visible := func(l typography.TextLayout) []byte {
		t.Helper()
		// 只比较第一行内部的预乘 RGBA。同一字体、字号和原点应逐像素相同。
		lines, _ := l.MeasureMetrics()
		b, e := l.Rasterize(1, image.Rect(0, 0, 100, int(lines[0].Height)), nil)
		if e != nil {
			t.Fatal(e)
		}
		return b.Pixels
	}
	if !bytes.Equal(visible(l), visible(newLayout(t, c, "abcd", f, 400))) {
		t.Fatal("未换行时软连字符可见")
	}
	l.SetSize(w, 200)
	lines, cs := l.MeasureMetrics()
	if len(lines) != 2 || lines[0].Length != len("ab\u00ad") || lines[0].Width != w || cs[2].Length != 2 || cs[2].Width <= 0 || !bytes.Equal(visible(l), visible(ref)) {
		t.Fatalf("断行未绘制软连字符或丢失字节范围 %v", lines)
	}
	l.SetSize(w-1, 200)
	lines, _ = l.MeasureMetrics()
	for _, line := range lines {
		if line.Width > w-1 || line.Length == 0 {
			t.Fatalf("软连字符造成越界或空行 %v", lines)
		}
	}
}

// 让 Go Regular 用不同的拉丁字形表示 ب 的独立、尾、首、中形，
// 通过 HarfBuzz 的阿拉伯表现形式回退检查软换行两侧的上下文。
type joiningCmap struct{ font.Cmap }

func (m joiningCmap) Lookup(ch rune) (font.GID, bool) {
	switch ch {
	case 'ب':
		ch = 'A'
	case '\ufe8f':
		ch = 'B'
	case '\ufe90':
		ch = 'C'
	case '\ufe91':
		ch = 'D'
	case '\ufe92':
		ch = 'E'
	}
	return m.Cmap.Lookup(ch)
}

func TestWrapArabicContext(t *testing.T) {
	c := newContext(t).(*context)
	face := c.fonts.builtin
	face.Cmap = joiningCmap{face.Cmap}
	l := newLayout(t, c, "بببب", typography.TextFormat{WrapMode: typography.WrapChar}, 1).(*layout)
	lines, cs := l.MeasureMetrics()
	if len(lines) != 4 || len(cs) != 4 || len(l.items) != 4 {
		t.Fatalf("连写断行错误 %v", lines)
	}
	for i, ch := range "DEEC" {
		want, _ := face.NominalGlyph(ch)
		it := l.items[i]
		if len(it.glyphs) != 1 || it.glyphs[0].GlyphID != want || cs[i].Direction != typography.TextRightToLeft || cs[i].Start != i*2 {
			t.Fatalf("第 %d 行未保留连接形式，应为 %d，实际 %v", i, want, it.glyphs)
		}
	}
}
