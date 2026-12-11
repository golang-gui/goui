// DrawingArea 直接绘图与 UI 协调窗口验收；需要真实桌面，不使用 DevServer。
// 启动：go run ./tests/window/ui/drawing_area；-auto 经 Window.DispatchEvent 自动验收。
// GOUI_PLAT_PAINTER=software/opengl（Windows 另可 direct2d），GOUI_PLAT_SCALE=1/2；
// -dark 使用暗色。初始为 360×160 DIP，绘图使用与窗口相同的 Painter 后端。
// 操作及预期：
//  1. Paint 请求重绘，DRAW 计数增加；Change content 重建声明，立即使用最新内容版本。
//  2. Wider 改变绘图区域，内容使用当前 DIP 尺寸；Light / Dark 更新主题及绘图配色。
//     半透明形状、局部 Transform 和 clip 正确，后续标签／按钮不受绘图状态影响。
//  3. Frames on / off 显式申请和停止连续帧。停止并处理完待绘制帧后，DRAW 不再增加；
//     再点 Paint 仍执行绘图，不需要额外缓存失效策略。
//  4. Check 输出实际回调／宿主图片后端、PixelScale 和语义边界；两种后端必须相同。
//     右侧橙色图片由回调首次创建，跨帧复用并在窗口销毁时释放。
//
// 自动模式额外验证控件身份、最新闭包、尺寸、主题、跨帧资源、RenderWidget 同后端
// 离屏绘制及图片像素、离屏不触发宿主 Frame／AfterPaint、空闲后不主动续帧。
// 等待以布局／绘制／资源状态为准，25 秒内未完成会报告步骤。
// 副作用为测试窗口、焦点及终端输出，不写用户文件、设置或剪贴板；重启复位。
// 关闭退出；自动成功输出 DRAWING AUTO PASS，提前退出或断言失败为失败。
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"math"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/theme/modern"
	"github.com/golang-gui/goui/ui"
)

func require(ok bool, message string) {
	if !ok {
		panic(message)
	}
}
func must(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	auto := flag.Bool("auto", false, "通过正常窗口输入自动验收")
	dark := flag.Bool("dark", false, "初始暗色")
	flag.Parse()
	var app ui.App
	var frames signal.Handle
	var native graphics.Image
	var original *gui.DrawingArea
	callbackKind, targetKind := "", ""
	var targetScale float32
	generation, observed, draws, uploads := 1, 0, 0, 0
	painted, frameCalls, step := 0, 0, 0
	width := float32(360)
	observedDark := false
	started, complete := false, false
	var lastPaint, stableSince time.Time
	var baseline, baselinePaint int
	area := func() *gui.DrawingArea { return app.FindWidget("drawing", "area").(*gui.DrawingArea) }
	paint := func() { must(app.FindWindow("drawing").RequestPaint()) }
	toggleFrames := func() {
		if frames != nil {
			frames.Disconnect()
			frames = nil
			return
		}
		frames = app.FindWindow("drawing").ConnectFrame(func(time.Time) { frameCalls++; paint() })
		paint()
	}
	check := func() {
		a := area()
		if original == nil {
			original = a
		}
		require(a == original, "UI 重建替换了 DrawingArea")
		info := a.Snapshot()
		require(info.Role == gui.RoleWidget && len(info.Actions) == 0 && !info.Focusable, "伪造了绘图区域交互语义")
		require(callbackKind == targetKind, "回调与宿主不是同一绘制后端")
		fmt.Printf("DRAWING CHECK draws=%d generation=%d observed=%d callback=%s target=%s scale=%g uploads=%d bounds=%v\n", draws, generation, observed, callbackKind, targetKind, targetScale, uploads, info.Bounds)
	}
	must(ui.Run("org.golang-gui.DrawingArea", func(a ui.App) ui.RootView {
		app = a
		if !started {
			started = true
			if *auto {
				deadline := time.Now().Add(25 * time.Second)
				app.TickFunc(40*time.Millisecond, func() {
					require(time.Now().Before(deadline), fmt.Sprintf("等待第 %d 步超时", step))
					if painted == 0 || targetScale == 0 || area().Rect().Width == 0 {
						return
					}
					w := app.FindWindow("drawing")
					click := func(id string) {
						r := app.FindWidget("drawing", id).Snapshot().Bounds
						p := geometry.Point{X: r.X + r.Width/2, Y: r.Y + r.Height/2}
						for _, kind := range []events.EventType{events.PointerMove, events.PointerDown, events.PointerUp} {
							must(w.DispatchEvent(events.PointerEvent{EventType: kind, Position: p, Button: events.PointerButtonLeft}))
						}
					}
					switch step {
					case 0:
						check()
						require(draws > 0, "首次没有绘制")
						baseline, baselinePaint = draws, painted
						click("paint")
					case 1:
						if painted == baselinePaint {
							return
						}
						require(draws > baseline && observed == 1, "普通 Paint 没有执行回调")
						baselinePaint = painted
						click("change")
					case 2:
						if painted == baselinePaint || observed != generation {
							return
						}
						require(generation == 2, "没有更新内容版本")
						baselinePaint = painted
						click("wider")
					case 3:
						if painted == baselinePaint || area().Rect().Width != width {
							return
						}
						require(width == 520, "没有采用当前区域尺寸")
						baselinePaint = painted
						click("theme")
					case 4:
						if painted == baselinePaint || observedDark != *dark {
							return
						}
						priorPaint, priorFrame, priorDraw := painted, frameCalls, draws
						img, err := gui.RenderWidget(area(), 1)
						must(err)
						require(painted == priorPaint && frameCalls == priorFrame && draws == priorDraw+1, "离屏绘制改变了宿主活动")
						require(img.Bounds().Dx() == int(math.Ceil(float64(width))), "离屏尺寸错误")
						got := color.RGBAModel.Convert(img.At(int(width)-26, 74)).(color.RGBA)
						require(got == (color.RGBA{R: 255, G: 100, B: 30, A: 255}), fmt.Sprintf("离屏图片像素错误：%v", got))
						baseline, baselinePaint = draws, painted
						click("frames")
					case 5:
						if draws < baseline+4 || painted < baselinePaint+4 {
							return
						}
						click("frames")
					case 6:
						if time.Since(lastPaint) < 300*time.Millisecond {
							return
						}
						baseline, baselinePaint = draws, painted
						stableSince = time.Now()
					case 7:
						require(draws == baseline && painted == baselinePaint, "停止后仍主动绘制")
						if time.Since(stableSince) < 300*time.Millisecond {
							return
						}
						click("paint")
					case 8:
						if painted == baselinePaint {
							return
						}
						require(draws > baseline && uploads == 1, "空闲后未绘制或重建了用户图片")
						check()
						complete = true
						fmt.Printf("DRAWING AUTO PASS backend=%s scale=%g draws=%d\n", targetKind, targetScale, draws)
						app.Quit()
					}
					step++
				})
			}
		}
		captured, capturedDark := generation, *dark
		drawing := ui.DrawingArea(func(p ui.Painter, size geometry.Size) {
			draws++
			observed, observedDark = captured, capturedDark
			if native == nil {
				src := image.NewRGBA(image.Rect(0, 0, 2, 2))
				for y := range 2 {
					for x := range 2 {
						src.SetRGBA(x, y, color.RGBA{R: 255, G: 100, B: 30, A: 255})
					}
				}
				var err error
				native, err = p.NewImage(src)
				must(err)
				uploads++
				callbackKind = fmt.Sprintf("%T", native)
			}
			ink := graphics.RGBA(25, 65, 115, 190)
			if capturedDark {
				ink = graphics.RGBA(80, 150, 220, 190)
			}
			p.FillRoundRect(geometry.Rectangle{Size: size}.Inset(1), 12, ink)
			p.FillEllipse(geometry.Point{X: 65 + float32(captured%3)*8, Y: 75}, 38, 38, graphics.RGBA(220, 20, 20, 128))
			p.FillEllipse(geometry.Point{X: 100, Y: 75}, 38, 38, graphics.RGBA(20, 20, 220, 128))
			p.Save()
			p.SetClipRect(geometry.Rect(155, 20, 120, 110))
			p.SetTransform(geometry.Translate(155, 20))
			p.FillRect(geometry.Rect(0, 0, float32(20+captured%20*4), 110), graphics.RGB(50, 180, 80))
			p.Restore()
			p.DrawImage(geometry.Rect(size.Width-36, 64, 20, 20), native)
		}).ID("area").MinSize(width, 160).MaxSize(width, 160)
		return ui.Root().StyleSheet(modern.Sheet(modern.Options{Dark: *dark})).Windows(ui.Window("drawing").Title("GOUI DrawingArea").Chrome(ui.WindowChromeIntegrated).Size(820, 560).Center(true).Content(
			ui.VBox(ui.HeaderBar(ui.Label("DrawingArea — direct custom drawing")), drawing,
				ui.HWrap(ui.Button("Paint").ID("paint").OnClick(paint), ui.Button("Change content").ID("change").OnClick(func() { generation++; app.RequestUpdate() }), ui.Button("Wider").ID("wider").OnClick(func() {
					if width == 360 {
						width = 520
					} else {
						width = 360
					}
					app.RequestUpdate()
				})).Spacing(8).LineSpacing(8),
				ui.HWrap(ui.Button("Frames on / off").ID("frames").OnClick(toggleFrames), ui.Button("Light / Dark").ID("theme").OnClick(func() { *dark = !*dark; app.RequestUpdate() }), ui.Button("Check").ID("check").OnClick(check)).Spacing(8).LineSpacing(8),
				ui.Label(fmt.Sprintf("Content version %d", generation)),
				ui.Label("Every paint draws current content. Frame requests control animation; the orange image is explicitly reused.").WrapMode(gui.WrapWordChar),
			).Padding(16).Spacing(16).CrossAlign(layout.CrossStart),
		).OnAfterPaint(func(p gui.Painter, _ geometry.Rectangle) {
			painted++
			lastPaint = time.Now()
			targetScale = p.PixelScale()
			if targetKind == "" {
				img, err := p.NewImage(image.NewRGBA(image.Rect(0, 0, 1, 1)))
				must(err)
				targetKind = fmt.Sprintf("%T", img)
				img.Destroy()
			}
		}).OnDestroy(func() {
			if frames != nil {
				frames.Disconnect()
				frames = nil
			}
			if native != nil {
				native.Destroy()
				native = nil
			}
		}))
	}))
	if *auto {
		require(complete, "自动验收提前退出")
	}
}
