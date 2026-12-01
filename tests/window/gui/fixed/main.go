// 命令式 Fixed 的桌面验证。
// 环境：桌面窗口，记录系统、绘制后端和缩放；本例不依赖 DevServer。
// 启动：go run ./tests/window/gui/fixed。
// 初始：320×240 DIP 的灰色区域；Back 与 Front 重叠，后加入的 Front 在上面；
// 右下 Clipped 只显示容器内部分，右侧 Outside 不应被越界内容覆盖。
// 操作：点重叠处只增加 Front；Order 后同处增加 Back；Hide 隐藏/恢复 Front；
// Move 移动 Front，层次不变；在输入框编辑后反复操作，文本与 Widget 身份保持。
// Text 切换长短换行文字，容器大小不变；Resize 只将容器改为 240×200，再点恢复。
// 点击可见的 Clipped 部分增加其计数，越界部分不能响应；Outside 始终单独响应。
// 每次操作后点 Check，完成实际布局后断言位置、自然尺寸、换行和输入框身份，
// 状态行显示 PASS、尺寸及四个计数，stdout 同时输出 JSON。重复点击应各增加一次。
// 窗口变大不拉伸子项；左上负坐标内容裁剪，远处的红色子项始终不可见。
// 平台差异：布局与点击预期相同；字体、原生边框和抗锯齿允许平台差异，不比较像素金图。
// 副作用：仅本进程窗口和 stdout；重新运行复位，Quit 或关闭窗口退出，断言失败非零退出。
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
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	app, err := gui.NewApplication("org.golang-gui.GUIFixed")
	if err != nil {
		return err
	}
	var failure error
	app.ConnectActivate(func() {
		if err := openWindow(app); err != nil {
			failure = err
			app.Quit()
		}
	})
	if err := app.Run(); err != nil {
		return err
	}
	return failure
}

func openWindow(app gui.Application) error {
	app.SetStyleSheet(style.Sheet(append(modern.Rules(modern.Options{}),
		style.Name("fixed-background").BackgroundColor(color.NRGBA{R: 220, G: 224, B: 230, A: 255}),
		style.Name("fixed-back").BackgroundColor(color.NRGBA{R: 90, G: 155, B: 230, A: 255}),
		style.Name("fixed-front").BackgroundColor(color.NRGBA{R: 235, G: 140, B: 100, A: 255}),
	)...))
	win, err := app.NewWindow(&gui.WindowOptions{Size: geometry.Size{Width: 740, Height: 450}, Center: true})
	if err != nil {
		return err
	}
	if err := win.SetTitle("GOUI GUI Fixed"); err != nil {
		return err
	}
	counts := [4]int{}
	moved, reversed, hidden, long, narrow, pending, ready := false, false, false, false, false, false, false
	status := gui.NewLabel("Ready — edit text, use the controls, then Check")
	status.SetMaxSize(geometry.Size{Width: 700})
	status.SetWrapMode(gui.WrapWordChar)
	fixed := gui.NewFixed()
	fixed.SetID("fixed")
	background := gui.NewLinearBox(layout.DirectionVertical)
	background.SetStyleName("fixed-background")
	fixed.AddChild(background)
	negative := gui.NewLabel("Negative edge")
	fixed.AddChild(negative)
	fixed.SetChildPosition(negative, geometry.Point{X: -20, Y: -4})
	button := func(id, text string, fn func()) *gui.Button {
		b := gui.NewButton()
		b.SetID(id)
		b.SetChild(gui.NewLabel(text))
		b.ConnectClicked(fn)
		return b
	}
	back := button("back", "Back", func() { counts[0]++; status.SetText(fmt.Sprint("Clicks: ", counts)) })
	front := button("front", "Front", func() { counts[1]++; status.SetText(fmt.Sprint("Clicks: ", counts)) })
	clipped := button("clipped", "Clipped", func() { counts[2]++; status.SetText(fmt.Sprint("Clicks: ", counts)) })
	outside := button("outside", "Outside", func() { counts[3]++; status.SetText(fmt.Sprint("Clicks: ", counts)) })
	back.SetStyleName("fixed-back")
	front.SetStyleName("fixed-front")
	for _, child := range []gui.Widget{back, front} {
		child.SetMinSize(geometry.Size{Width: 120, Height: 60})
		child.SetMaxSize(geometry.Size{Width: 120, Height: 60})
		fixed.AddChild(child)
	}
	clipped.SetMinSize(geometry.Size{Width: 100, Height: 50})
	clipped.SetMaxSize(geometry.Size{Width: 100, Height: 50})
	fixed.AddChild(clipped)
	input := gui.NewTextInput()
	input.SetID("input")
	input.SetText("Keep this text")
	input.SetMinSize(geometry.Size{Width: 180, Height: 32})
	input.SetMaxSize(geometry.Size{Width: 180, Height: 32})
	fixed.AddChild(input)
	label := gui.NewLabel("Short label")
	label.SetWrapMode(gui.WrapWordChar)
	labelBox := gui.NewLinearBox(layout.DirectionVertical)
	labelBox.SetMaxSize(geometry.Size{Width: 160})
	labelBox.AddChild(label)
	fixed.AddChild(labelBox)
	far := gui.NewLinearBox(layout.DirectionVertical)
	far.SetStyleName("fixed-front")
	far.SetMinSize(geometry.Size{Width: 400, Height: 400})
	fixed.AddChild(far)
	fixed.SetChildPosition(back, geometry.Point{X: 20, Y: 20})
	fixed.SetChildPosition(front, geometry.Point{X: 80, Y: 40})
	fixed.SetChildPosition(clipped, geometry.Point{X: 280, Y: 200})
	fixed.SetChildPosition(input, geometry.Point{X: 20, Y: 110})
	fixed.SetChildPosition(labelBox, geometry.Point{X: 20, Y: 160})
	fixed.SetChildPosition(far, geometry.Point{X: 330})
	resize := func() {
		size := geometry.Size{Width: 320, Height: 240}
		if narrow {
			size = geometry.Size{Width: 240, Height: 200}
		}
		for _, widget := range []gui.Widget{fixed, background} {
			widget.SetMinSize(size)
			widget.SetMaxSize(size)
		}
	}
	resize()
	toolbar := gui.NewLinearBox(layout.DirectionHorizontal)
	toolbar.SetSpacing(8)
	for _, control := range []*gui.Button{
		button("move", "Move", func() {
			moved = !moved
			position := geometry.Point{X: 80, Y: 40}
			if moved {
				position = geometry.Point{X: 180, Y: 20}
			}
			fixed.SetChildPosition(front, position)
		}),
		button("order", "Order", func() {
			reversed = !reversed
			if reversed {
				fixed.MoveChildBefore(front, back)
			} else {
				fixed.MoveChildAfter(front, back)
			}
		}),
		button("hide", "Hide", func() { hidden = !hidden; front.SetVisible(!hidden) }),
		button("text", "Text", func() {
			long = !long
			text := "Short label"
			if long {
				text = "A longer label wraps using its own maximum width; free child bounds never enlarge Fixed."
			}
			label.SetText(text)
		}),
		button("resize", "Resize", func() { narrow = !narrow; resize() }),
		button("check", "Check", func() { pending = true; _ = win.RequestPaint() }),
		button("quit", "Quit", app.Quit),
	} {
		toolbar.AddChild(control)
	}
	area := gui.NewLinearBox(layout.DirectionHorizontal)
	area.SetSpacing(16)
	area.SetCrossAlign(layout.CrossStart)
	area.AddChild(fixed)
	area.AddChild(outside)
	root := gui.NewLinearBox(layout.DirectionVertical)
	root.SetPadding(geometry.UniformInsets(16))
	root.SetSpacing(12)
	root.AddChild(gui.NewLabel("Fixed: natural child sizes; insertion order controls overlap"))
	root.AddChild(toolbar)
	root.AddChild(area)
	root.AddChild(status)
	win.SetWidget(root)
	shortHeight := float32(0)
	win.ConnectAfterPaint(func(p gui.Painter, _ geometry.Rectangle) {
		if !ready {
			ready = true
			shortHeight = label.Rect().Height
			img, err := p.NewImage(image.NewRGBA(image.Rect(0, 0, 1, 1)))
			if err != nil {
				panic(err)
			}
			fmt.Printf("PAINTER %T scale=%g\n", img, p.PixelScale())
			img.Destroy()
			fmt.Println("READY", geometryJSON(root))
		}
		if !pending {
			return
		}
		pending = false
		want := geometry.Size{Width: 320, Height: 240}
		if narrow {
			want = geometry.Size{Width: 240, Height: 200}
		}
		if fixed.Rect().Size != want {
			panic(fmt.Sprintf("Fixed 尺寸：实际 %v，期望 %v", fixed.Rect().Size, want))
		}
		if front.Rect().Size != (geometry.Size{Width: 120, Height: 60}) || clipped.Rect().Size != (geometry.Size{Width: 100, Height: 50}) {
			panic(fmt.Sprintf("自然尺寸改变：Front=%v Clipped=%v", front.Rect(), clipped.Rect()))
		}
		if long && label.Rect().Height <= shortHeight {
			panic(fmt.Sprintf("长文字未换行：label=%v，短文字高度=%g", label.Rect(), shortHeight))
		}
		position := geometry.Point{X: 80, Y: 40}
		if moved {
			position = geometry.Point{X: 180, Y: 20}
		}
		children := fixed.Children()
		if front.Rect().Pos != position || front.Visible() == hidden || (slices.Index(children, gui.Widget(front)) < slices.Index(children, gui.Widget(back))) != reversed || gui.FindWidget(win, "input") != input || negative.Rect().Pos != (geometry.Point{X: -20, Y: -4}) {
			panic("位置、层次、身份或可见性断言失败")
		}
		message := fmt.Sprintf("PASS %.0fx%.0f · Back=%d Front=%d Clipped=%d Outside=%d · %s", want.Width, want.Height, counts[0], counts[1], counts[2], counts[3], input.Text())
		fmt.Println("CHECK", geometryJSON(root))
		fmt.Println(message)
		app.Post(func() { status.SetText(message) })
	})
	return win.Show()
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
