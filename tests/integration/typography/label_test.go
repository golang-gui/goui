//go:build linux || windows || darwin

package typography_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/typography"
	"github.com/golang-gui/goui/style"
)

// Chat 同构气泡：短文本经 padding 往返后保持单行，真正变窄时正常换行。
// 每个叶子测试独立锁定原生线程；不创建窗口、不依赖桌面缩放或绘制后端。
func TestLabelNativeMeasuredBubble(t *testing.T) {
	for _, family := range nativeFamilies {
		for _, size := range []float32{12, 14, 15} {
			for _, text := range []string{"好的", "OK"} {
				for _, align := range []layout.CrossAlign{layout.CrossStart, layout.CrossEnd} {
					t.Run(fmt.Sprintf("%s/%g/%s/%d", family, size, text, align), func(t *testing.T) {
						context := nativeContext(t)
						useTypography(t, context, style.Sheet(append(gui.DefaultStyleRules(),
							style.Name("label").FontFamily(family).FontSize(size))...))
						format := typography.TextFormat{
							Font:     typography.FontInfo{Family: family, Size: size},
							WrapMode: typography.WrapWordChar,
						}
						reference, err := context.NewTextLayout(text, format, 1000, 1000)
						if err != nil {
							t.Fatal(err)
						}
						t.Cleanup(reference.Destroy)
						rawWidth, rawHeight := reference.MeasureSize()
						lines, _ := reference.MeasureMetrics()
						if len(lines) != 1 || rawWidth <= 0 || rawHeight <= 0 {
							t.Fatalf("独立原生参考应为非空单行：metrics=%gx%g lines=%v", rawWidth, rawHeight, lines)
						}

						label := gui.NewLabel(text)
						label.SetWrapMode(gui.WrapWordChar)
						bubble := gui.NewLinearBox(layout.DirectionVertical)
						bubble.SetPadding(geometry.Insets{Left: 14, Right: 14, Top: 9, Bottom: 9})
						bubble.SetMaxSize(geometry.Size{Width: 440, Height: layout.Inf})
						bubble.AddChild(label)
						row := gui.NewLinearBox(layout.DirectionVertical)
						row.SetCrossAlign(align)
						row.AddChild(bubble)
						ownWidget(t, row)
						want := geometry.Size{
							Width:  float32(math.Ceil(float64(rawWidth))) + 28,
							Height: float32(math.Ceil(float64(rawHeight))) + 18,
						}
						wide := layout.Constraint{Min: geometry.Size{Width: 500}, Max: geometry.Size{Width: 500, Height: layout.Inf}}
						for range 3 {
							m := row.Measure(wide)
							row.Arrange(geometry.Rect(.125, .375, m.Width, m.Height))
							if bubble.Rect().Size != want || m.Height != want.Height {
								t.Fatalf("气泡没有按单行期望尺寸布局：bubble=%v row=%v want=%v", bubble.Rect(), m, want)
							}
							draw := new(paragraphDraw)
							label.Paint(draw)
							if len(draw.layouts) != 1 {
								t.Fatal("没有取得 Label 实际绘制的排版")
							}
							painted := draw.layouts[0]
							paintedLines, _ := painted.MeasureMetrics()
							w, h := painted.MeasureSize()
							if len(paintedLines) != 1 || w != rawWidth || h != rawHeight || paintedLines[0].Baseline != lines[0].Baseline {
								t.Fatalf("最终排版改变了行数或原生度量：metrics=%gx%g lines=%v reference=%v", w, h, paintedLines, lines)
							}
							if label.Rect().Width < w || label.Rect().Height < h {
								t.Fatal("原生文字超出气泡分配的内容尺寸", label.Rect(), w, h)
							}
							if bounds := label.Snapshot().Bounds; bounds.X != float32(math.Floor(float64(bounds.X)))+.125 || bounds.Y != 9.375 {
								t.Fatal("语义边界丢失了连续布局位置", bounds)
							}
						}

						// 小于双字自然宽度但足以放下单字；硬约束仍须产生两行及对应高度。
						width := rawWidth*.75 + 28
						narrow := layout.Constraint{Min: geometry.Size{Width: width}, Max: geometry.Size{Width: width, Height: layout.Inf}}
						m := row.Measure(narrow)
						row.Arrange(geometry.Rect(.125, .375, m.Width, m.Height))
						draw := new(paragraphDraw)
						label.Paint(draw)
						if len(draw.layouts) != 1 {
							t.Fatal("窄气泡没有实际文本排版")
						}
						paintedLines, _ := draw.layouts[0].MeasureMetrics()
						_, height := draw.layouts[0].MeasureSize()
						if len(paintedLines) != 2 || height > label.Rect().Height || bubble.Rect().Width > width || m.Height != float32(math.Ceil(float64(height)))+18 {
							t.Fatalf("窄约束没有正确换行或重测高度：lines=%v height=%g label=%v bubble=%v row=%v", paintedLines, height, label.Rect(), bubble.Rect(), m)
						}
					})
				}
			}
		}
	}
}
