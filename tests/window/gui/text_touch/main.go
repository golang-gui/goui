// 触摸文本编辑。桌面运行 go run ./tests/window/gui/text_touch -auto，
// Android 和 iOS 通过 GOUI CLI 将本目录构建为应用，初始为未选择的单行、空白、
// 只读、密码和多行文本。轻点单行应出现插入手柄，再点手柄显示横向菜单。
// 在 A中i文W 之间拖动水滴手柄，光标应保持同色、等宽、常亮。
// 长按单词并向两侧拖动，松开后出现两个手柄。拖动起始手柄越过另一端，
// 菜单应在拖动时隐藏，松开后恢复。复制并长按空框粘贴会读写系统剪贴板。
// 只读框不能剪切，密码框不能复制。多行快速滑动应滚动而不触发选词，
// 长按选词后拖动手柄到边缘应自动滚动。复位按钮恢复文本，不恢复剪贴板。
// 桌面鼠标仍走原有右键菜单。-auto 通过窗口分发模拟触摸，不修改剪贴板。
// 桌面加 -nested 使用移动端的两层滚动布局。上下滚动表单，让多行框仅露出一半，
// 拖动插入或选区手柄到可见边缘并停留，文本应持续滚动，光标应留在可见行。
// 将多行框滚到窗口中部，拖到边缘时应慢速滚动，越过边缘继续拉远应加速，
// 拉回时应减速。将多行框移到键盘上沿，再次拖动，无需越过键盘也能加速。
// 在下边缘轻微回抖应持续滚动。到达文档末尾后，表单应最多滚到露出末行及手柄。
// 水滴可伸出编辑器，靠近窗口底部时保持朝下，空间不足可裁剪。松开手柄应停止。
// -nested -auto 自动检查下边缘拖动、内外层滚动顺序及松手后的偏移。
// 移动端 IME 验收应先用系统键盘轻点第二个空框，输入英文单词，不按空格直接切到第一框。
// 再返回第二框，应保留刚输入的词。切换中文输入法，选中一个词，输入拼音并选择候选，
// 组合只在当前框显示，提交只替换一次。输入 Emoji 后退格应整体删除，移动光标后继续输入。
// Android 使用系统 LatinIME 点首框末尾，软键盘退格一次应完整删除 👩‍💻，
// 不残留 👩 或连接符。继续输入 test 并切到第二框，第一框末尾应为 test。点复位恢复。
// 在多行框按回车应换行。单行完成动作不能插入换行。点只读框可选词，不能输入。
// 点密码框应使用安全输入，已输入的文本不可作为候选上下文读出。系统收起键盘后再次
// 轻点原框应能继续编辑。横竖屏切换和后台恢复后，旧的候选不能写入另一个文本框。
// Android 启用系统安全键盘时，冷启动后先点第四框末尾，用软键盘输入两个测试字符再退格。
// 遮蔽字符应增加两个再减少一个。收起再唤起键盘、切到第二框再切回后重复，第二框内容
// 应保持不变。只用测试字符，勿输入真实密码。
// 移动端外接键盘时，冷启动后先按 Ctrl+S（iOS 为 Command+S），标题计数应增加一次。
// 按 Tab 切换焦点，在第二框输入 acxvzy，应原样显示。主修饰键+A 后按退格应清空。
// 切换俄语等非拉丁布局，普通按键应输入当前布局文字。用主修饰键与 S 对应键时，
// 若系统将组合交给应用，计数应再增加一次，不应插入字符。长按不应连续触发。
// 面板状态显示在第二行。普通停靠键盘显示时底部遮挡应大于零，若系统已经缩小
// 客户区则只报告剩余遮挡。旋转或更换键盘后再次核对。浮动键盘可只报告矩形，
// 平台没有提供范围时显示未知。收起后底部应为零，Android 10 可能只能报告未知。
// 键盘收起时点多行区靠下的一行，键盘展开后光标应仍在可见区。上下滚动表单，
// 将光标滚出视口，松手后展开、收起键盘工具栏，页面不应被拉回光标位置。
// 再次输入时应重新显露光标。保持光标可见时再让键盘增高并挡住光标，光标应重新露出。
// 若设备支持浮动键盘，将它移到可见光标上，应在可滚动范围内尝试避让。
// 切换前两框时键盘应保持展开，
// 切换密码框允许系统调整键盘高度，正文底部不应额外扣除导航栏高度。
// 移动端点“写入样例”再点“核对样例”，状态应显示 PASS，两端均检查含零字节的私有格式。
// Android 可用不同应用 ID 安装两份。第一份写入后切到第二份核对，预期同样通过。
// 可在核对前用 adb shell am kill <第一份包名> 回收后台进程，验证系统可重新启动 Provider。
// 在任一文本框复制其他文字后核对，预期显示内容不符。复制与写入覆盖系统剪贴板。
// iOS 16+ 使用系统编辑菜单，长按空框时需剪贴板中有文本才能看到粘贴命令。
// 关闭桌面窗口或从系统任务列表移除应用退出。-auto 仅用于桌面，有超时并自行退出。
package main

import (
	"bytes"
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
	nested := flag.Bool("nested", false, "使用嵌套滚动的移动端布局")
	dark := flag.Bool("dark", false, "使用暗色外观")
	flag.Parse()
	app, err := gui.NewApplication("org.golanggui.TextTouch")
	must(err)
	app.SetStyleSheet(modern.Sheet(modern.Options{Dark: *dark}))
	app.ConnectActivate(func() {
		var host gui.Surface
		mobile := runtime.GOOS == "android" || runtime.GOOS == "ios"
		if mobile {
			host, err = app.NewSurface(nil)
		} else {
			height := float32(720)
			if *nested {
				height = 360
			}
			host, err = app.NewWindow(&gui.WindowOptions{Size: geometry.Size{Width: 380, Height: height}})
		}
		must(err)
		root := gui.NewContentBox()
		box := gui.NewLinearBox(layout.DirectionVertical)
		box.SetPadding(geometry.UniformInsets(16))
		box.SetSpacing(10)
		box.SetCrossAlign(layout.CrossStretch)
		title := gui.NewLabel("GOUI   /   触摸文本编辑")
		box.AddChild(title)
		hint := gui.NewLabel("轻点后拖动水滴，长按选词")
		box.AddChild(hint)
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
		var form *gui.ScrollView
		if mobile || *nested {
			// 内层滚动文档，外层滚动表单。键盘压缩视口后仍可访问所有字段。
			scroll.SetMinSize(geometry.Size{Height: 180})
			scroll.SetMaxSize(geometry.Size{Height: 180})
			form = gui.NewScrollView()
			form.SetDirection(gui.ScrollVertical)
			form.SetChild(box)
			root.SetChild(form)
			panel := host.InputPanel()
			updatePanel := func() {
				state, err := panel.State()
				if err != nil {
					hint.SetText("面板状态不可用")
					return
				}
				visibility := "未知"
				switch state.Visibility {
				case gui.InputPanelHidden:
					visibility = "隐藏"
				case gui.InputPanelVisible:
					visibility = "显示"
				}
				area := "未知"
				if state.OccludedRects != nil {
					area = fmt.Sprintf("%d 块", len(state.OccludedRects))
				}
				hint.SetText(fmt.Sprintf("面板%s  底部 %.1f DIP  范围%s", visibility, state.Insets.Bottom, area))
			}
			panel.ConnectChanged(updatePanel)
			updatePanel()
			gesture := gui.KeyGesture{Key: gui.KeyS, Modifiers: gui.ModPrimary}
			shortcut := gui.NewShortcut(gesture)
			count := 0
			shortcut.ConnectActivate(func() {
				count++
				title.SetText(fmt.Sprintf("%s × %d", gesture.DisplayText(), count))
			})
			host.Shortcuts().AddShortcut(shortcut)
			box.AddChild(clipboardRow(app.Clipboard(), reset, status))
		} else {
			root.SetChild(box)
			scroll.SetMainWeight(1)
			box.AddChild(reset)
		}
		restore(input, empty, read, secret, view, status)
		host.SetWidget(root)
		if w, ok := host.(gui.Window); ok {
			must(w.SetTitle("GOUI Text Touch"))
			must(w.Show())
		}
		if *auto && form != nil {
			checkNested(app, host, form, scroll, view)
		} else if *auto {
			check(app, host, input, view, scroll)
		}
	})
	must(app.Run())
}

func clipboardRow(clip gui.Clipboard, reset *gui.Button, status *gui.Label) *gui.LinearBox {
	const plain = "GOUI 中文 café 👩‍💻"
	const html = "<b>" + plain + "</b>"
	const private = "application/vnd.goui.clipboard-test"
	binary := []byte{0, 0xff, 7, 0}
	row := gui.NewLinearBox(layout.DirectionHorizontal)
	row.SetSpacing(6)
	add := func(label string, run func()) {
		b := gui.NewButton()
		b.SetMinSize(geometry.Size{Height: 44})
		b.SetChild(gui.NewLabel(label))
		b.SetMainWeight(1)
		b.ConnectClicked(run)
		row.AddChild(b)
	}
	add("写入样例", func() {
		var data gui.ClipboardData
		data.SetText(plain)
		data.SetBytes(gui.ClipboardHTML, []byte(html))
		data.SetBytes(private, binary)
		if err := clip.SetData(data); err != nil {
			status.SetText(err.Error())
			return
		}
		status.SetText("已写入样例")
	})
	add("核对样例", func() {
		clip.RequestData([]string{private, gui.ClipboardHTML, gui.ClipboardText}, func(data gui.ClipboardData, err error) {
			if status.Destroyed() {
				return
			}
			text, _ := data.Text()
			markup, _ := data.Bytes(gui.ClipboardHTML)
			raw, ok := data.Bytes(private)
			switch {
			case err != nil:
				status.SetText(err.Error())
			case text != plain:
				status.SetText("文本不符")
			case string(markup) != html:
				status.SetText("HTML 不符")
			case !ok || !bytes.Equal(raw, binary):
				status.SetText("私有数据不符")
			default:
				status.SetText("PASS   Text + HTML + MIME")
			}
		})
	})
	reset.SetMainWeight(1)
	row.AddChild(reset)
	return row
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

func checkNested(app gui.Application, host gui.Surface, form, scroll *gui.ScrollView, view *gui.TextView) {
	timer := app.NewTimer()
	deadline := time.Now().Add(15 * time.Second)
	stage := 0
	var point geometry.Point
	var start, stop float32
	var before int
	var id events.PointerID
	send := func(kind events.EventType) {
		if kind == events.PointerDown {
			id++
		}
		must(host.DispatchEvent(events.PointerFrameEvent{Points: []events.PointerEvent{{PointerType: events.PointerTypeTouch, ID: id, EventType: kind, Position: point}}}))
	}
	timer.ConnectTimeout(func() {
		if time.Now().After(deadline) {
			panic(fmt.Sprintf("嵌套拖动阶段 %d 超时，窗口 %v，文本 %v，偏移 %g/%g", stage, form.Snapshot().Bounds, view.Snapshot().Bounds, scroll.ScrollY(), form.ScrollY()))
		}
		if !host.Focused() || view.Rect().Width <= 0 {
			return
		}
		edge := form.Snapshot().Bounds.RightBottom().Y
		b := view.Snapshot().Bounds
		switch stage {
		case 0:
			form.SetScrollY(form.ScrollY() + b.Y + 90 - edge)
			start = form.ScrollY()
		case 1:
			if height := edge - b.Y; height < 80 || height > 100 {
				return
			}
			point = geometry.Point{X: b.X + 32, Y: b.Y + 28}
			send(events.PointerDown)
			send(events.PointerUp)
		case 2:
			for _, p := range host.Popovers() {
				if p.Anchor() == view && p.Widget().Name() == "text-selection-handle" && p.Widget().Rect().Width > 0 {
					point = b.Pos.Add(p.Widget().Root().(gui.Popover).Offset()).Add(p.Widget().Rect().Center())
					send(events.PointerDown)
					point.Y = edge - 1
					send(events.PointerMove)
					before = view.Selection().Caret
					stage++
					return
				}
			}
			return
		case 3:
			if scroll.ScrollY() < 60 || view.Selection().Caret <= before {
				return
			}
			if form.ScrollY() != start {
				panic(fmt.Sprintf("文档可滚动时表单发生移动 %g→%g，文档 %g", start, form.ScrollY(), scroll.ScrollY()))
			}
			send(events.PointerUp)
			stop = scroll.ScrollY()
		case 4:
			if stop != scroll.ScrollY() || form.ScrollY() != start {
				panic("松手后仍滚动")
			}
			fmt.Println("NESTED TOUCH PASS", view.Selection(), stop, start)
			timer.Stop()
			app.Quit()
		}
		stage++
	})
	must(timer.Start(100 * time.Millisecond))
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
