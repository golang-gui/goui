// 触摸文本编辑。桌面运行 go run ./tests/window/gui/text_touch -auto，
// Android 用 GOUI CLI 将本目录构建为应用。初始为未选择的单行、空白、
// 只读、密码和多行文本。轻点单行应出现插入手柄，再点手柄显示横向菜单。
// 在 A中i文W 之间拖动水滴手柄，光标应保持同色、等宽、常亮。
// 长按单词并向两侧拖动，松开后出现两个手柄。拖动起始手柄越过另一端，
// 菜单应在拖动时隐藏，松开后恢复。复制并长按空框粘贴会读写系统剪贴板。
// 只读框不能剪切，密码框不能复制。多行快速滑动应滚动而不触发选词，
// 长按选词后拖动手柄到边缘应自动滚动。复位按钮恢复文本，不恢复剪贴板。
// 桌面鼠标仍走原有右键菜单。-auto 通过窗口分发模拟触摸，不修改剪贴板。
// 关闭桌面窗口或从系统任务列表移除应用退出。自动验证有超时并自行退出。
package main

import (
	"flag"
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/theme/modern"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	auto := flag.Bool("auto", false, "注入触摸并检查选择和弹层")
	dark := flag.Bool("dark", false, "使用暗色外观")
	flag.Parse()
	app, err := gui.NewApplication("org.golanggui.TextTouch")
	must(err)
	app.SetStyleSheet(modern.Sheet(modern.Options{Dark: *dark}))
	app.ConnectActivate(func() {
		var host gui.Surface
		if runtime.GOOS == "android" || runtime.GOOS == "ios" {
			host, err = app.NewSurface(nil)
		} else {
			host, err = app.NewWindow(&gui.WindowOptions{Size: geometry.Size{Width: 380, Height: 720}})
		}
		must(err)
		root := gui.NewContentBox()
		box := gui.NewLinearBox(layout.DirectionVertical)
		box.SetPadding(geometry.UniformInsets(16))
		box.SetSpacing(10)
		box.SetCrossAlign(layout.CrossStretch)
		root.SetChild(box)
		title := gui.NewLabel("GOUI   /   触摸文本编辑")
		box.AddChild(title)
		box.AddChild(gui.NewLabel("轻点后拖动水滴，长按选词"))
		field := func() *gui.TextInput {
			v := gui.NewTextInput()
			v.SetMinSize(geometry.Size{Height: 46})
			box.AddChild(v)
			return v
		}
		input, empty, read, secret := field(), field(), field(), field()
		empty.SetPlaceholder("长按此处粘贴")
		read.SetReadOnly(true)
		secret.SetObscured(true)
		box.AddChild(gui.NewLabel("多行文本   /   拖到边缘自动滚动"))
		view := gui.NewTextView()
		scroll := gui.NewScrollView()
		scroll.SetStyleName("text-view")
		scroll.SetDirection(gui.ScrollVertical)
		scroll.SetChild(view)
		scroll.SetMainWeight(1)
		box.AddChild(scroll)
		status := gui.NewLabel("")
		box.AddChild(status)
		updateStatus := func(s gui.TextSelection) { status.SetText(fmt.Sprintf("Anchor  %d      Caret  %d", s.Anchor, s.Caret)) }
		input.ConnectSelection(updateStatus)
		empty.ConnectSelection(updateStatus)
		read.ConnectSelection(updateStatus)
		view.ConnectSelection(updateStatus)
		reset := gui.NewButton()
		reset.SetChild(gui.NewLabel("复位"))
		reset.SetMinSize(geometry.Size{Height: 44})
		reset.ConnectClicked(func() { host.SetFocusedWidget(nil); restore(input, empty, read, secret, view, status) })
		box.AddChild(reset)
		restore(input, empty, read, secret, view, status)
		host.SetWidget(root)
		if w, ok := host.(gui.Window); ok {
			must(w.SetTitle("GOUI Text Touch"))
			must(w.Show())
		}
		if *auto {
			check(app, host, input, view, scroll)
		}
	})
	must(app.Run())
}

func restore(input, empty, read, secret *gui.TextInput, view *gui.TextView, status *gui.Label) {
	input.SetText("Alpha beta   A中i文W   e\u0301   👩‍💻")
	empty.SetText("")
	read.SetText("Read only   /   只读文本")
	secret.SetText("sample password")
	for _, v := range []*gui.TextInput{input, empty, read, secret} {
		v.SetSelection(gui.TextSelection{})
	}
	view.SetModel(gui.NewTextModel(strings.Repeat("Alpha beta gamma   中文段落\n组合字符 e\u0301   👩‍💻   العربية   123\n拖动手柄，跨行选择文字。\n\n", 18)))
	status.SetText("Anchor  0      Caret  0")
}

func check(app gui.Application, host gui.Surface, input *gui.TextInput, view *gui.TextView, scroll *gui.ScrollView) {
	timer := app.NewTimer()
	deadline := time.Now().Add(12 * time.Second)
	stage := 0
	var point geometry.Point
	var id events.PointerID
	send := func(kind events.EventType, p geometry.Point) {
		if kind == events.PointerDown {
			id++
		}
		must(host.DispatchEvent(events.PointerFrameEvent{Points: []events.PointerEvent{{PointerType: events.PointerTypeTouch, ID: id, EventType: kind, Position: p}}}))
	}
	timer.ConnectTimeout(func() {
		if time.Now().After(deadline) {
			panic(fmt.Sprintf("阶段 %d 超时 input=%+v view=%+v popovers=%d", stage, input.Selection(), view.Selection(), len(host.Popovers())))
		}
		if !host.Focused() || input.Rect().Width == 0 {
			return
		}
		switch stage {
		case 0:
			b := input.Snapshot().Bounds
			point = geometry.Point{X: b.X + 16, Y: b.Center().Y}
			send(events.PointerDown, point)
		case 1:
			if input.Selection() != (gui.TextSelection{Caret: 5}) {
				return
			}
			send(events.PointerUp, point)
		case 2:
			if len(host.Popovers()) != 3 {
				return
			}
			for _, p := range host.Popovers() {
				if p.Modal() || p.Anchor() != input || p.Widget().Rect().Width == 0 {
					return
				}
			}
			if !input.Focused() {
				panic("菜单抢走编辑器焦点")
			}
			b := view.Snapshot().Bounds
			point = geometry.Point{X: b.X + 16, Y: b.Y + 12}
			send(events.PointerDown, point)
		case 3:
			if view.Selection() != (gui.TextSelection{Caret: 5}) {
				return
			}
			send(events.PointerMove, geometry.Point{X: point.X + 110, Y: point.Y + 32})
			send(events.PointerUp, geometry.Point{X: point.X + 110, Y: point.Y + 32})
		case 4:
			if view.Selection().Anchor != 0 || view.Selection().Caret <= 5 || len(host.Popovers()) != 3 {
				return
			}
			b := scroll.Snapshot().Bounds
			point = b.Center()
			send(events.PointerDown, point)
			point.Y -= 60
			send(events.PointerMove, point)
			send(events.PointerUp, point)
		case 5:
			if scroll.Snapshot().ScrollY <= 0 {
				return
			}
			for _, p := range host.Popovers() {
				if p.Widget().Name() == "text-selection-toolbar" {
					panic("滚动后菜单仍可见")
				}
			}
			if view.Selection().Anchor != 0 || view.Selection().Caret <= 5 {
				panic("滚动改变了选区")
			}
			fmt.Println("TEXT TOUCH PASS", view.Selection(), scroll.Snapshot().ScrollY)
			timer.Stop()
			app.Quit()
		}
		stage++
	})
	must(timer.Start(30 * time.Millisecond))
}
