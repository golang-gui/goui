package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"strings"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/gui/diagnostics"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/style"
	"github.com/golang-gui/goui/theme/modern"
)

// 同一视口内的多段文字和选区必须共享同一整数物理像素位移。
// 比较避开外框及视口裁剪的整块区域，预乘 RGBA8 每通道允许 1 级覆盖率量化误差；
// 固定外框逐像素比较，不容许位移或颜色误差。样例不依赖跨平台字体金图。
func runTextScenario(auto bool) {
	app, err := gui.NewApplication("org.golanggui.TextGrid")
	must(err)
	selection := color.NRGBA{R: 100, G: 170, B: 240, A: 255}
	rules := append(modern.Rules(modern.Options{}),
		style.Name("text-view").FontSize(13.25).ForegroundColor(color.Black).BackgroundColor(color.White).BorderColor(color.NRGBA{G: 255, A: 255}).BorderWidth(1.25),
		style.Name("text-view").Part("selection").BackgroundColor(selection))
	app.SetStyleSheet(style.Sheet(rules...))
	win, err := app.NewWindow(&gui.WindowOptions{Size: geometry.Size{Width: 360, Height: 280}})
	must(err)
	defer win.Destroy()
	must(win.SetTitle("GOUI TextView scroll paint"))
	editor := gui.NewTextView()
	editor.SetModel(gui.NewTextModel(strings.Repeat("MMMM gggg HHHH pppp 12345\n", 100)))
	editor.SetWrapMode(gui.WrapNone)
	editor.SetSelection(gui.TextSelection{Anchor: 2, Caret: 80})
	scroll := gui.NewScrollView()
	scroll.SetStyleName("text-view")
	scroll.SetChild(editor)
	scroll.SetMainWeight(1)
	root := gui.NewLinearBox(layout.DirectionVertical)
	root.SetCrossAlign(layout.CrossStretch)
	root.SetPadding(geometry.Insets{Left: 4.25, Top: 5.5, Right: 5.25, Bottom: 6.5})
	root.AddChild(scroll)
	win.SetWidget(root)
	capture, err := diagnostics.Start(app, diagnostics.Options{})
	must(err)
	defer capture.Stop()
	frames, lastFrame, step := 0, -1, 0
	var scale float32
	var reference image.Image
	win.ConnectAfterPaint(func(p gui.Painter, _ geometry.Rectangle) { frames++; scale = p.PixelScale() })
	passed := false
	if auto {
		deadline := time.Now().Add(20 * time.Second)
		timer := app.NewTimer()
		timer.ConnectTimeout(func() {
			check(time.Now().Before(deadline), "TextView 等待绘制超时")
			if frames == lastFrame || scale <= 0 || editor.Rect().Width < 100 || scroll.Snapshot().MaxScrollY <= 0 || len(capture.Snapshot().Roots) == 0 {
				return
			}
			lastFrame = frames
			backend := capture.Snapshot().Roots[0].Backend
			if requested := os.Getenv("GOUI_PLAT_PAINTER"); requested != "" {
				check(strings.EqualFold(requested, backend), "TextView 后端回退")
			}
			img, err := gui.RenderWidget(root, scale)
			must(err)
			if reference == nil {
				// 同一比较区域内必须确有字形和选区，空白帧也会满足平移等式。
				glyph, selected := false, false
				for y := int(45 * scale); y < int(200*scale); y++ {
					for x := int(20 * scale); x < int(240*scale); x++ {
						c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
						glyph = glyph || c.A == 255 && c.R < 64 && c.G < 64 && c.B < 64
						selected = selected || c == selection
					}
				}
				check(glyph && selected, "比较区域内缺少字形或选区")
				reference = img
			}
			offset := scroll.ScrollY()
			check(offset == float32(step)/8, "TextView 逻辑偏移被量化")
			check(editor.Selection() == (gui.TextSelection{Anchor: 2, Caret: 80}), "绘制修改选区")
			// 独立计算共同设备位移，不搜索一个可能掩盖局部错位的平移量。
			dy := -int(math.Floor(float64(offset)*float64(scale) + 0.5))
			matched := true
			for y := int(45 * scale); y < int(200*scale) && matched; y++ {
				for x := int(20 * scale); x < int(240*scale); x++ {
					r, g, b, a := img.At(x, y+dy).RGBA()
					rr, gg, bb, aa := reference.At(x, y).RGBA()
					for _, delta := range []int{int(r) - int(rr), int(g) - int(gg), int(b) - int(bb), int(a) - int(aa)} {
						if delta < -257 || delta > 257 {
							matched = false
							break
						}
					}
					if !matched {
						break
					}
				}
			}
			check(matched, fmt.Sprintf("TextView 正文段落或选区局部跳动 step=%d offset=%g scale=%g", step, offset, scale))
			bounds := editor.Snapshot().Bounds
			left, top := int(bounds.X*scale), int(bounds.Y*scale)
			right, bottom := int((bounds.X+bounds.Width)*scale), int((bounds.Y+bounds.Height)*scale)
			for y := top; y < bottom; y++ {
				for _, x := range []int{left, right - 1} {
					check(img.At(x, y) == reference.At(x, y), "TextView 固定外框抖动")
				}
			}
			if step == 24 {
				passed = true
				fmt.Printf("TEXT GRID PASS backend=%s scale=%g frames=%d\n", backend, scale, step+1)
				app.Quit()
				return
			}
			step++
			scroll.SetScrollY(float32(step) / 8)
		})
		must(timer.Start(10 * time.Millisecond))
	}
	must(win.Show())
	must(app.Run())
	if auto {
		check(passed, "TextView 窗口提前关闭")
	}
}
