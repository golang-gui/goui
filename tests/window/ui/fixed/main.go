// 声明式 Fixed 的桌面验证。
// 环境：桌面窗口，记录系统、绘制后端和缩放，不依赖 DevServer。
// 启动：go run ./tests/window/ui/fixed。
// 初始与 GUI 入口一致：320×240 DIP 灰色区域，Front 遮住 Back 的交集，
// Clipped 仅右下可见部分响应；Outside 不受越界子项影响，负坐标文字在左上裁剪。
// 操作：在输入框编辑；交替使用 Move、Order、Hide、Text、Resize，再点 Check。
// 重建后输入框对象和文字保持；Move 不置顶，Order 只改变声明顺序，Hide 保留对象。
// Text 使文字按 160 DIP 上限换行，Fixed 不变大；Resize 仅切换 240×200/320×240，
// 子项保持大小和坐标。重叠处、可见裁剪处、Outside 的点击分别只增加一个计数。
// Check 在真实绘制后断言几何/身份，显示 PASS、容器尺寸、四个计数和输入内容，
// stdout 输出可核对的 JSON；Quit 或关闭窗口退出，断言失败非零退出。
// 退出回归：首次显示后直接 Quit、操作后 Quit、Check 后立即 Quit，以及点击原生关闭按钮，
// 均须退出码为 0；重复启动交替操作，检查退出期间没有无效宿主的绘制回调或 panic。
// 平台差异：布局与点击预期相同；字体、原生边框和抗锯齿允许平台差异，不比较像素金图。
// 副作用：仅本进程窗口和 stdout；重新启动复位。
package main

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"log"
	"slices"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/style"
	"github.com/golang-gui/goui/theme/modern"
	"github.com/golang-gui/goui/ui"
)

func main() {
	text := ui.MakeState("Keep this text")
	counts := [4]int{}
	moved, reversed, hidden, long, narrow, pending, ready := false, false, false, false, false, false, false
	status := "Ready — edit text, use the controls, then Check"
	var originalInput gui.Widget
	shortHeight := float32(0)
	sheet := style.Sheet(append(modern.Rules(modern.Options{}),
		style.Name("fixed-background").BackgroundColor(color.NRGBA{R: 220, G: 224, B: 230, A: 255}),
		style.Name("fixed-back").BackgroundColor(color.NRGBA{R: 90, G: 155, B: 230, A: 255}),
		style.Name("fixed-front").BackgroundColor(color.NRGBA{R: 235, G: 140, B: 100, A: 255}),
	)...)
	if err := ui.Run("org.golang-gui.UIFixed", func(app ui.App) ui.RootView {
		width, height := float32(320), float32(240)
		if narrow {
			width, height = 240, 200
		}
		frontX, frontY := float32(80), float32(40)
		if moved {
			frontX, frontY = 180, 20
		}
		count := func(i int) func() {
			return func() { counts[i]++; status = fmt.Sprint("Clicks: ", counts); app.RequestUpdate() }
		}
		back := ui.FixedItem(ui.Button("Back").ID("back").Style("fixed-back").MinSize(120, 60).MaxSize(120, 60).OnClick(count(0))).Position(20, 20)
		front := ui.FixedItem(ui.Button("Front").ID("front").Style("fixed-front").MinSize(120, 60).MaxSize(120, 60).Visible(!hidden).OnClick(count(1))).Position(frontX, frontY)
		items := []*ui.FixedItemDecl{
			ui.FixedItem(ui.VBox().Style("fixed-background").MinSize(width, height).MaxSize(width, height)),
			ui.FixedItem(ui.Label("Negative edge").ID("negative")).Position(-20, -4),
			back, front,
		}
		if reversed {
			items[2], items[3] = front, back
		}
		label := "Short label"
		if long {
			label = "A longer label wraps using its own maximum width; free child bounds never enlarge Fixed."
		}
		items = append(items,
			ui.FixedItem(ui.Button("Clipped").ID("clipped").MinSize(100, 50).MaxSize(100, 50).OnClick(count(2))).Position(280, 200),
			ui.FixedItem(ui.TextInput().ID("input").BindText(&text).MinSize(180, 32).MaxSize(180, 32)).Position(20, 110),
			ui.FixedItem(ui.VBox(ui.Label(label).ID("label").WrapMode(ui.WrapWordChar)).MaxWidth(160)).Position(20, 160),
			ui.FixedItem(ui.VBox().Style("fixed-front").MinSize(400, 400)).Position(330, 0),
		)
		return ui.Root().StyleSheet(sheet).Windows(
			ui.Window("fixed").Title("GOUI UI Fixed").Size(740, 450).Center(true).OnAfterPaint(func(p gui.Painter, _ geometry.Rectangle) {
				fixed := app.FindWidget("fixed", "fixed").(*gui.Fixed)
				input := app.FindWidget("fixed", "input")
				front := app.FindWidget("fixed", "front")
				back := app.FindWidget("fixed", "back")
				if !ready {
					ready = true
					originalInput = input
					shortHeight = app.FindWidget("fixed", "label").Rect().Height
					img, err := p.NewImage(image.NewRGBA(image.Rect(0, 0, 1, 1)))
					if err != nil {
						panic(err)
					}
					fmt.Printf("PAINTER %T scale=%g\n", img, p.PixelScale())
					img.Destroy()
					fmt.Println("READY", geometryJSON(app.FindWindow("fixed").Widget()))
				}
				if !pending {
					return
				}
				pending = false
				children := fixed.Children()
				if fixed.Rect().Size != (geometry.Size{Width: width, Height: height}) || front.Rect() != geometry.Rect(frontX, frontY, 120, 60) || app.FindWidget("fixed", "clipped").Rect().Size != (geometry.Size{Width: 100, Height: 50}) {
					panic(fmt.Sprintf("声明式几何错误：Fixed=%v Front=%v Clipped=%v", fixed.Rect(), front.Rect(), app.FindWidget("fixed", "clipped").Rect()))
				}
				if input != originalInput || front.Visible() == hidden || (slices.Index(children, front) < slices.Index(children, back)) != reversed {
					panic("声明式 Fixed 的身份、层次或可见性断言失败")
				}
				if labelRect := app.FindWidget("fixed", "label").Rect(); long && labelRect.Height <= shortHeight {
					panic(fmt.Sprintf("长文字未换行：label=%v，短文字高度=%g", labelRect, shortHeight))
				}
				message := fmt.Sprintf("PASS %.0fx%.0f · Back=%d Front=%d Clipped=%d Outside=%d · %s", width, height, counts[0], counts[1], counts[2], counts[3], text.Get())
				fmt.Println("CHECK", geometryJSON(app.FindWindow("fixed").Widget()))
				fmt.Println(message)
				app.Post(func() { status = message; app.RequestUpdate() })
			}).Content(ui.VBox(
				ui.Label("Fixed: natural child sizes; declaration order controls overlap"),
				ui.HBox(
					ui.Button("Move").ID("move").OnClick(func() { moved = !moved; app.RequestUpdate() }),
					ui.Button("Order").ID("order").OnClick(func() { reversed = !reversed; app.RequestUpdate() }),
					ui.Button("Hide").ID("hide").OnClick(func() { hidden = !hidden; app.RequestUpdate() }),
					ui.Button("Text").ID("text").OnClick(func() { long = !long; app.RequestUpdate() }),
					ui.Button("Resize").ID("resize").OnClick(func() { narrow = !narrow; app.RequestUpdate() }),
					ui.Button("Check").ID("check").OnClick(func() { pending = true; _ = app.FindWindow("fixed").RequestPaint() }),
					ui.Button("Quit").ID("quit").OnClick(app.Quit),
				).Spacing(8),
				ui.HBox(ui.Fixed(items...).ID("fixed").MinSize(width, height).MaxSize(width, height), ui.Button("Outside").ID("outside").OnClick(count(3))).Spacing(16).CrossAlign(layout.CrossStart),
				ui.Label(status).WrapMode(ui.WrapWordChar).MaxWidth(700),
			).Padding(16).Spacing(12)),
		)
	}); err != nil {
		log.Fatal(err)
	}
}

func geometryJSON(root gui.Widget) string {
	bounds := map[string]geometry.Rectangle{}
	var walk func(gui.WidgetInfo)
	walk = func(info gui.WidgetInfo) {
		if info.ID != "" {
			bounds[info.ID] = info.Bounds
		}
		for _, child := range info.Children {
			walk(child)
		}
	}
	walk(root.Snapshot())
	data, err := json.Marshal(bounds)
	if err != nil {
		panic(err)
	}
	return string(data)
}
