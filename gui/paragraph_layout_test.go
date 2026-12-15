package gui

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui/textedit"
	"github.com/golang-gui/goui/platform/typography"
)

// 固定每字符 10 DIP，独立预期不读取被测宽度索引。未测末块只包含实际剩余字节。
func TestParagraphLayoutPartialLastWidth(t *testing.T) {
	for _, tail := range []int{1, 128, paragraphBlockBytes - 1, paragraphBlockBytes} {
		length := 20*paragraphBlockBytes + tail
		text := strings.Repeat("a", length)
		p := NewParagraphLayout(&editorTypography{}, typography.TextFormat{WrapMode: WrapNone}, 800, length,
			func(r textedit.Range) (string, error) { return text[r.Start:r.End], nil })
		t.Cleanup(p.Destroy)
		if !p.Prepare(geometry.Rect(0, 0, 800, 100), true) {
			t.Fatal("首屏未就绪", p.Err())
		}
		want := float32(length * 10)
		if got := p.Size().Width; got != want {
			t.Fatalf("末块字节数=%d：估宽=%g，独立预期=%g", tail, got, want)
		}
		for range 3 {
			p.Prepare(geometry.Rect(want-800, 0, 800, 100), true)
		}
		if p.Size().Width != want || p.VisibleRange().End != length {
			t.Fatal("末屏没有收敛到 EOF", tail, p.Size(), p.VisibleRange())
		}
	}
}

// 每行固定推进 20 DIP，各原生窗口首行基线不同；拼接后基线仍应保持全段连续。
func TestParagraphLayoutPageBaselines(t *testing.T) {
	text := strings.Repeat("a", 5*paragraphBlockBytes)
	p := NewParagraphLayout(&paragraphInsetContext{}, typography.TextFormat{WrapMode: WrapWordChar}, 100, len(text),
		func(r textedit.Range) (string, error) { return text[r.Start:r.End], nil })
	defer p.Destroy()
	for i := range 4 {
		if p.page(i, time.Now().Add(time.Second)) == nil {
			t.Fatal("分页未就绪", i, p.Err())
		}
	}
	for i := range 4 {
		page := p.pages[i]
		_, y := p.origin(page)
		for _, line := range page.lines {
			want := float64(18 + line.Start/10*20)
			if got := y + float64(line.Baseline); got != want {
				t.Fatalf("页 %d，字节 %d：基线=%g，独立预期=%g", i, line.Start, got, want)
			}
		}
	}
}

type paragraphInsetContext struct {
	editorTypography
	created int
}

func (c *paragraphInsetContext) NewTextLayout(text string, f typography.TextFormat, w, h float32) (typography.TextLayout, error) {
	native, err := c.editorTypography.NewTextLayout(text, f, w, h)
	l := native.(*testTextLayout)
	inset := []float32{3, -2, 1, 4}[c.created%4]
	c.created++
	for i := range l.lines {
		l.lines[i].Y += inset
		l.lines[i].Baseline += inset
	}
	for i := range l.clusters {
		l.clusters[i].Y += inset
	}
	return l, err
}

type paragraphBoundContext struct {
	typography.Context
	t       *testing.T
	maximum int
	hook    func()
}

func (c *paragraphBoundContext) NewTextLayout(text string, f typography.TextFormat, w, h float32) (typography.TextLayout, error) {
	c.maximum = max(c.maximum, len(text))
	if len(text) > 8192 {
		c.t.Fatalf("原生送测超过上限：%d", len(text))
	}
	native, err := c.Context.NewTextLayout(text, f, w, h)
	if c.hook != nil {
		fn := c.hook
		c.hook = nil
		fn()
	}
	return native, err
}

// 给定固定度量检查连续块的分页、上下文与重入；真实字体参考另在集成测试中保留。
func TestParagraphLayoutProvidedMetrics(t *testing.T) {
	for _, tc := range []struct{ name, text string }{
		{"ASCII", strings.Repeat("a9+Z/Bh4q2AZbng7 latencyword ", 4000)},
		{"Unicode", strings.Repeat("中文 e\u0301 ffi 👩‍💻 word 123 \t", 2400)},
		{"RTL", "עברית " + strings.Repeat("עברית العربية 123 abc ", 1800)},
		{"Isolate", "start \u2067" + strings.Repeat("עברית abc 123 ", 1800) + "\u2069 end"},
		{"Override", "start \u202e" + strings.Repeat("abc 123 العربية עברית e\u0301 ffi \t ", 1800) + "END\u202c"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			context, _ := newContractContext()
			defer context.Destroy()
			model := textedit.NewModel(tc.text)
			format := typography.TextFormat{Font: typography.FontInfo{Family: "monospace", Size: 12}, WrapMode: typography.WrapWordChar, TabWidth: 32}
			reference, err := context.NewTextLayout(tc.text, format, 280, 1<<24)
			if err != nil {
				t.Fatal(err)
			}
			defer reference.Destroy()
			want, wantClusters := reference.MeasureMetrics()
			clustersByStart := map[int]typography.TextCluster{}
			for _, c := range wantClusters {
				clustersByStart[c.Start] = c
			}
			byStart := map[int]typography.TextLine{}
			for _, line := range want {
				byStart[line.Start] = line
			}
			observed := &paragraphBoundContext{Context: context, t: t}
			p := NewParagraphLayout(observed, format, 280, model.Len(), model.Slice)
			defer p.Destroy()
			for i := 0; i < 4; i++ {
				page := p.page(i, time.Now().Add(time.Second))
				if page == nil {
					t.Fatalf("第 %d 块未就绪：%v", i, p.Err())
				}
				_, originY := p.origin(page)
				for _, line := range page.lines {
					r, ok := byStart[line.Start]
					if !ok || r.Length != line.Length || math.Abs(float64(r.Width-line.Width)) > .1 || math.Abs(float64(float32(float64(r.Y)-originY)-line.Y)) > .1 {
						t.Fatalf("块 %d 行 %+v、Y=%g 与完整参考 %+v 不一致", i, line, originY, r)
					}
				}
				for _, c := range page.clusters {
					w, ok := clustersByStart[c.Start]
					if !ok || w.Length != c.Length || w.Direction != c.Direction || math.Abs(float64(w.X-c.X)) > .1 || math.Abs(float64(w.Width-c.Width)) > .1 {
						t.Fatalf("块 %d cluster=%+v 与完整参考 %+v 不一致", i, c, w)
					}
				}
			}
			if tc.name == "ASCII" {
				other := NewParagraphLayout(observed, format, 280, model.Len(), model.Slice)
				observed.hook = other.Destroy
				if other.GeometryAt(0) != nil || len(other.pages) != 0 {
					t.Fatal("销毁后发布了过期原生窗口")
				}
				other.Destroy()
			}
			if observed.maximum > 8192 {
				t.Fatal("原生输入越界")
			}
			view := geometry.Rect(0, 0, 280, 180)
			for i := 0; i < 8 && !p.Prepare(view, true); i++ {
			}
			if p.VisibleRange().End == 0 {
				t.Fatal("首屏没有可见文本")
			}
			if tc.name == "ASCII" {
				at := p.pages[0].range_.End + 5
				if p.GeometryAt(at) == nil {
					t.Fatal("接缝编辑位置未就绪")
				}
				for n := 0; n < 20; n++ {
					edit := textedit.Edit{Range: textedit.Range{Start: at, End: at}, Text: "Q"}
					if err := model.Replace(edit.Range, edit.Text); err != nil {
						t.Fatal(err)
					}
					p.Change(model.Len(), []textedit.Edit{edit})
					at++
					g := p.GeometryAt(at)
					if g == nil || g.Snap(at, false) != at {
						t.Fatalf("接缝连续输入 %d 后光标回退：%d", n, at)
					}
				}
			}
		})
	}
}

// 绘制与命中共用局部度量；不能先平移到数亿 DIP 后再做单精度相减。
type paragraphPaintPositions struct {
	Painter
	points []geometry.Point
}

func (p *paragraphPaintPositions) Save()                                {}
func (p *paragraphPaintPositions) Restore()                             {}
func (p *paragraphPaintPositions) IntersectClipRect(geometry.Rectangle) {}
func (p *paragraphPaintPositions) DrawTextLayout(at geometry.Point, _ typography.TextLayout) {
	p.points = append(p.points, at)
}

func TestParagraphCoordinatesProvidedMetrics(t *testing.T) {
	for _, family := range []string{"monospace", "sans"} {
		t.Run(family, func(t *testing.T) {
			context, _ := newContractContext()
			defer context.Destroy()
			const index = 16384
			const base = index * paragraphBlockBytes
			read := func(r textedit.Range) (string, error) {
				const pattern = "i W l M "
				var out strings.Builder
				for at := r.Start; at < r.End; {
					n := min(r.End-at, len(pattern)-at%len(pattern))
					out.WriteString(pattern[at%len(pattern) : at%len(pattern)+n])
					at += n
				}
				return out.String(), nil
			}
			format := typography.TextFormat{Font: typography.FontInfo{Family: family, Size: 12}, WrapMode: typography.WrapNone}
			p := NewParagraphLayout(&paragraphBoundContext{Context: context, t: t}, format, 1<<20, base+2*paragraphBlockBytes, read)
			defer p.Destroy()
			if p.page(0, time.Now().Add(time.Second)) == nil {
				t.Fatal("首窗口失败")
			}
			// 虚拟 ASCII 前缀的状态由样本定义独立确认，无需分配或排版 64 MiB 文本。
			state := paragraphContext{at: base, runes: base, base: '\u200e', strong: '\u200e'}
			p.scanned, p.state = base, state
			p.checkpoints = append(p.checkpoints, state)
			a := p.page(index, time.Now().Add(time.Second))
			b := p.page(index+1, time.Now().Add(time.Second))
			if a == nil || b == nil {
				t.Fatal("远端片段失败", p.Err())
			}
			frame := p.snapshot([]int{index, index + 1})
			if frame.X < 1<<28 {
				t.Fatal("样本未覆盖巨大坐标", frame.X)
			}
			if frame.LineCount() != 1 {
				t.Fatal("水平片段被错误地当成显示行", frame.LineCount())
			}
			text, _ := read(textedit.Range{Start: base, End: base + 2*paragraphBlockBytes})
			reference, err := context.NewTextLayout(text, format, 1<<20, 1<<20)
			if err != nil {
				t.Fatal(err)
			}
			defer reference.Destroy()
			lines, clusters := reference.MeasureMetrics()
			want := textedit.NewGeometry(lines, clusters, len(text), 20)
			for at := paragraphBlockBytes - 24; at < paragraphBlockBytes+24; at++ {
				cell := want.Caret(textedit.Position{Offset: at})
				point := geometry.Point{X: cell.X + .25, Y: cell.Y + cell.Height/2}
				got := frame.Hit(point)
				if got.Offset != base+want.Hit(point).Offset {
					t.Fatalf("接缝命中 at=%d got=%v want=%v", at, got, want.Hit(point))
				}
				caret := frame.Caret(textedit.Position{Offset: base + at})
				if math.Abs(float64(caret.X-cell.X)) > .05 {
					t.Fatalf("光标错位 at=%d got=%v want=%v", at, caret, cell)
				}
			}
			r := textedit.Range{Start: paragraphBlockBytes - 20, End: paragraphBlockBytes + 20}
			got, wantRects := frame.Selection(textedit.Range{Start: base + r.Start, End: base + r.End}), want.Selection(r)
			if len(got) != 1 || len(wantRects) != 1 || math.Abs(float64(got[0].X-wantRects[0].X)) > .05 || math.Abs(float64(got[0].Width-wantRects[0].Width)) > .05 {
				t.Fatalf("连续选区不一致：%v want %v", got, wantRects)
			}
			p.geometry = frame
			p.active = []int{index, index + 1}
			draw := &paragraphPaintPositions{}
			origin := frame.RelativeTo(frame.X-123.25, -37.75)
			p.Paint(draw, origin)
			if len(draw.points) != 2 || draw.points[0] != origin || math.Abs(float64(draw.points[1].X-origin.X-a.width)) > .05 {
				t.Fatal("原生绘制与局部几何未衔接", draw.points, origin, a.width)
			}
		})
	}
}

// 分页裁剪应保留调用者已经设置的可见条带，返回后仍可在同一条带内绘制。
func TestParagraphPaintIntersectsCallerClip(t *testing.T) {
	const text = "abcdefghijk"
	paragraph := NewParagraphLayout(&editorTypography{}, typography.TextFormat{WrapMode: WrapNone}, 160, len(text),
		func(r textedit.Range) (string, error) { return text[r.Start:r.End], nil })
	defer paragraph.Destroy()
	paragraph.Prepare(geometry.Rect(0, 0, 160, 40), true)
	backend := &textGridRecordingBackend{scale: 1}
	bounds := geometry.Rect(0, 0, 160, 40)
	strip := geometry.Rect(13, 6, 9, 7)
	p := newPainter(backend, bounds)
	p.paintInBounds("paragraph", func(draw Painter) {
		draw.SetClipRect(strip)
		paragraph.Paint(forwardingPainter{draw}, geometry.Point{X: 5, Y: 4})
		fillAt(14)(draw)
	}, bounds)
	if len(backend.origins) != 1 || backend.textClip != strip || len(backend.fills) != 1 || backend.fills[0].clip != strip {
		t.Fatalf("分页未保留外层裁剪：文字 %v %v，后续绘制 %v", backend.origins, backend.textClip, backend.fills)
	}
}

// 水平分页按实际字宽拼接，单页不能附带相对于整个视口的对齐空白。
func TestUnwrappedRTLPageOrigin(t *testing.T) {
	const text = "العربية"
	for _, width := range []float32{50, 110} {
		p := NewParagraphLayout(&rtlEditorTypography{}, typography.TextFormat{WrapMode: WrapNone}, width, len(text),
			func(r textedit.Range) (string, error) { return text[r.Start:r.End], nil })
		t.Cleanup(p.Destroy)
		if !p.Prepare(geometry.Rect(0, 0, width, 60), true) {
			t.Fatal("分页未就绪", p.Err())
		}
		page := p.pages[0]
		if page.lines[0].X != 0 || page.width != 70 || page.clusters[0].X != 60 {
			t.Fatalf("页内字形位置与拼接宽度不一致：%+v", page)
		}
	}
}
