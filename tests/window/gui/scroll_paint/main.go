// 普通 ScrollView、固定兄弟控件及外部滚动条的原生窗口回归。
// 环境：独立桌面；Linux/X11 的 Software/OpenGL，Windows 另验 Direct2D。
// 启动：go run ./tests/window/gui/scroll_paint [-auto]；通过 GOUI_PLAT_PAINTER
// 与 GOUI_PLAT_SCALE 选择后端和倍率。建议 1、1.25、1.5、2；后端不得意外回退。
// -text 改为 TextView 多段正文，检查共同位移、固定外框及选区裁剪。
// 初始：绿色固定侧栏和 Fixed 标签，蓝色正文块、文字及半透明圆角随内容移动。
// 操作：拖动下方外部滚动条，正文横移，绿色侧栏和 Fixed 标签留在原位。
// -auto 每次等待布局与绘制确认后前进 0.125 DIP，检查 25 帧的固定像素、正文边缘、
// 随内容移动的显式裁剪、逻辑偏移和 Snapshot，最后派发点击侧栏、拖动外部滚动条的输入。
// 像素检查使用实际后端的 RenderWidget，RGBA8 预乘，不透明色块无容差；不比较字体金图。
// 自动通过不代表桌面合成已经逐帧采样，可另行采集真实客户区像素。
// 20 秒超时或断言失败非零退出；提前关窗不算通过。副作用仅测试窗口和终端输出。
// 复位：重启。退出：关闭窗口，自动模式通过后自行退出；不修改文件或系统设置。
package main

import (
	"flag"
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
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/theme/modern"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}
func check(ok bool, message string) {
	if !ok {
		panic(message)
	}
}

type content struct{ gui.WidgetBase }

func (c *content) Paint(p gui.Painter) {
	p.FillRect(geometry.Rectangle{Size: c.Rect().Size}, graphics.RGB(245, 245, 245))
	p.FillRect(geometry.Rect(80.25, 46.25, 20.5, 14.5), graphics.RGB(0, 0, 255))
	p.FillRoundRect(geometry.Rect(120.25, 40.75, 90.5, 30.5), 4, graphics.RGBA(180, 60, 20, 128))
	p.Save()
	p.IntersectClipRect(geometry.Rect(0, 0, 260.25, c.Rect().Height))
	p.FillRect(geometry.Rect(-100, 140, 2000, 12), graphics.RGB(200, 0, 200))
	p.Restore()
}

type sidebar struct{ gui.WidgetBase }

func (g *sidebar) Paint(p gui.Painter) {
	p.FillRect(geometry.Rectangle{Size: g.Rect().Size}, graphics.RGB(245, 245, 245))
	p.FillRect(geometry.Rect(.25, 0, 31.5, g.Rect().Height), graphics.RGB(0, 255, 0))
}

func main() {
	auto := flag.Bool("auto", false, "自动逐帧验证并退出")
	text := flag.Bool("text", false, "验证 TextView 正文绘制作用域")
	flag.Parse()
	if *text {
		runTextScenario(*auto)
		return
	}
	app, err := gui.NewApplication("org.golanggui.ScrollPaint")
	must(err)
	app.SetStyleSheet(modern.Sheet(modern.Options{}))
	win, err := app.NewWindow(&gui.WindowOptions{Size: geometry.Size{Width: 420, Height: 260}})
	must(err)
	defer win.Destroy()
	must(win.SetTitle("GOUI fixed scroll paint"))
	c := new(content)
	c.SetMinSize(geometry.Size{Width: 1600.5, Height: 1200.25})
	label := gui.NewLabel("Fractional content: text and graphics")
	c.WidgetBase.AddChild(c, label)
	label.Arrange(geometry.Rect(70.25, 90.5, 280, 28))
	gutter := new(sidebar)
	gutter.SetMinSize(geometry.Size{Width: 36})
	gutter.SetMaxSize(geometry.Size{Width: 36})
	fixed := gui.NewLabel("Fixed")
	gutter.WidgetBase.AddChild(gutter, fixed)
	fixed.Arrange(geometry.Rect(2.25, 8.25, 28, 28))
	hits := 0
	click := gui.NewClickEventController()
	click.ConnectClicked(func(gui.EventContext, gui.ClickInfo) { hits++ })
	gutter.AddEventController(click)
	scroll := gui.NewScrollView()
	scroll.SetChild(c)
	scroll.SetHScrollBarOptions(gui.ScrollBarOptions{Policy: gui.ScrollBarHidden})
	bar := gui.NewScrollBar(layout.DirectionHorizontal)
	binding := scroll.BindScroll(layout.DirectionHorizontal, bar)
	defer binding.Disconnect()
	row := gui.NewLinearBox(layout.DirectionHorizontal)
	row.SetCrossAlign(layout.CrossStretch)
	row.SetMainWeight(1)
	row.AddChild(gutter)
	row.AddChild(scroll)
	root := gui.NewLinearBox(layout.DirectionVertical)
	root.SetCrossAlign(layout.CrossStretch)
	root.SetPadding(geometry.Insets{Left: 4.25, Top: 5.5, Right: 5.25, Bottom: 6.5})
	root.AddChild(row)
	root.AddChild(bar)
	win.SetWidget(root)
	capture, err := diagnostics.Start(app, diagnostics.Options{})
	must(err)
	defer capture.Stop()
	frames, lastFrame, step := 0, -1, 0
	var scale float32
	var reference image.Image
	win.ConnectAfterPaint(func(p gui.Painter, _ geometry.Rectangle) { frames++; scale = p.PixelScale() })
	passed := false
	if *auto {
		deadline := time.Now().Add(20 * time.Second)
		timer := app.NewTimer()
		timer.ConnectTimeout(func() {
			check(time.Now().Before(deadline), "等待布局/绘制超时")
			page := scroll.ScrollGeometry().Viewport
			if frames == lastFrame || scale <= 0 || page.Width < 270 || page.Height < 155 || scroll.Snapshot().MaxScrollX <= 0 || len(capture.Snapshot().Roots) == 0 {
				return
			}
			lastFrame = frames
			backend := capture.Snapshot().Roots[0].Backend
			if requested := os.Getenv("GOUI_PLAT_PAINTER"); requested != "" {
				check(strings.EqualFold(requested, backend), "实际后端意外回退："+backend)
			}
			offset := float32(step) / 8
			check(scroll.ScrollX() == offset && scroll.ScrollY() == offset && bar.Snapshot().Range.Value == offset, "逻辑偏移与外部滚动条不同步")
			check(c.Rect().Pos == (geometry.Point{X: -offset, Y: -offset}), "正文分配丢失小数偏移")
			bounds := gutter.Snapshot().Bounds
			view := scroll.Snapshot().Bounds.Pos.Add(scroll.ScrollGeometry().Viewport.Pos)
			check(math.Abs(float64(label.Snapshot().Bounds.X-view.X-(70.25-offset))) < .001, "语义坐标被绘制修正改变")
			img, err := gui.RenderWidget(root, scale)
			if err != nil {
				panic(fmt.Sprintf("截取第 %d 帧，root=%v viewport=%v scale=%g：%v", step, root.Rect(), page, scale, err))
			}
			if reference == nil {
				reference = img
			}
			pixel := func(x, y int) color.RGBA { return color.RGBAModel.Convert(img.At(x, y)).(color.RGBA) }
			left := int(math.Floor(float64((bounds.X+.25)*scale) + .5))
			right := int(math.Floor(float64((bounds.X+31.75)*scale) + .5))
			y := int((bounds.Y + 125) * scale)
			for x := left - 1; x <= right; x++ {
				want := color.RGBA{R: 245, G: 245, B: 245, A: 255}
				if x >= left && x < right {
					want = color.RGBA{G: 255, A: 255}
				}
				if x >= int(math.Ceil(float64(bounds.X*scale))) {
					check(pixel(x, y) == want, fmt.Sprintf("侧栏边缘抖动 step=%d x=%d got=%v want=%v", step, x, pixel(x, y), want))
				}
			}
			for y := int((bounds.Y + 4) * scale); y < int((bounds.Y+35)*scale); y++ {
				for x := int((bounds.X + 2) * scale); x < int((bounds.X+29)*scale); x++ {
					check(img.At(x, y) == reference.At(x, y), "固定文字或背景发生位移")
				}
			}
			shift := int(math.Floor(float64(offset)*float64(scale) + .5))
			bx := int(math.Floor(float64((view.X+80.25)*scale)+.5)) - shift
			by := int((view.Y+51)*scale) - shift
			check(pixel(bx, by) == (color.RGBA{B: 255, A: 255}) && pixel(bx-1, by).B != 255, "正文未使用实际 DIP 坐标")
			clipRight := int(math.Ceil(float64(view.X+260.25)*float64(scale))) - shift
			check(pixel(clipRight-1, int((view.Y+145)*scale)-shift) == (color.RGBA{R: 200, B: 200, A: 255}), "显式裁剪缺少内部像素")
			check(pixel(clipRight, int((view.Y+145)*scale)-shift) == (color.RGBA{R: 245, G: 245, B: 245, A: 255}), "显式裁剪向外漂移")
			if step == 24 {
				point := bounds.Pos.Add(geometry.Point{X: 16, Y: 65})
				for _, kind := range []events.EventType{events.PointerDown, events.PointerUp} {
					buttons := events.PointerButtons(0)
					if kind == events.PointerDown {
						buttons = events.PointerButtonLeftDown
					}
					must(win.DispatchEvent(events.PointerEvent{EventType: kind, Position: point, Button: events.PointerButtonLeft, Buttons: buttons}))
				}
				check(hits == 1, "固定区域点击未经过正常事件路径命中")
				track := bar.Snapshot().Bounds
				start := geometry.Point{X: track.X + track.Width/2, Y: track.Y + track.Height/2}
				end := start.Add(geometry.Point{X: 32})
				must(win.DispatchEvent(events.PointerEvent{EventType: events.PointerDown, Position: start, Button: events.PointerButtonLeft, Buttons: events.PointerButtonLeftDown}))
				must(win.DispatchEvent(events.PointerEvent{EventType: events.PointerMove, Position: end, Buttons: events.PointerButtonLeftDown}))
				must(win.DispatchEvent(events.PointerEvent{EventType: events.PointerUp, Position: end, Button: events.PointerButtonLeft}))
				check(scroll.ScrollX() > offset && bar.Snapshot().Range.Value == scroll.ScrollX() && scroll.ScrollY() == offset, "外部滚动条未通过输入驱动正文")
				fmt.Printf("PASS fixed scroll paint backend=%s scale=%g frames=%d\n", backend, scale, step+1)
				passed = true
				app.Quit()
				return
			}
			step++
			scroll.SetScrollX(float32(step) / 8)
			scroll.SetScrollY(float32(step) / 8)
		})
		must(timer.Start(10 * time.Millisecond))
	}
	must(win.Show())
	must(app.Run())
	if *auto {
		check(passed, "窗口提前关闭，未完成验证")
	}
}
