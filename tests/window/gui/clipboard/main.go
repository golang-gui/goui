// 命令式剪贴板窗口验证。
//
// 环境：Linux/X11、Windows 或 macOS，使用可丢弃的测试桌面和系统剪贴板。
// 启动：go run ./tests/window/gui/clipboard
// 初始：四个按钮和状态文字 Ready。启动时不访问剪贴板。
// 操作：
//  1. 点击 Write all formats，再点击 Check all formats。应显示 PASS all formats，
//     确认中文纯文本、HTML 及带尾部零字节的私有数据完整返回。
//  2. 点击 Write text only，再点击 Check text only。应显示 PASS text only，
//     确认新纯文本已替换上一步内容，HTML 和私有格式均缺失。
//
// 两条 PASS 是独立验收的完成条件。X11 由本程序持有 CLIPBOARD，验证期间持续运行；
// Windows/macOS 在本程序退出后可能仍保存测试数据。
// 副作用：两个 Write 按钮覆盖系统剪贴板。重启复位窗口状态；关闭窗口退出，出现 FAIL
// 后进程以非零状态退出。
package main

import (
	"fmt"
	"log"
	"slices"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
)

const (
	sampleText      = "GUI 剪贴板 café"
	sampleHTML      = "<b>GUI 剪贴板 café</b>"
	privateFormat   = "application/vnd.goui.gui-clipboard-test"
	replacementText = "GUI 新的纯文本"
)

var sampleBytes = []byte{0x47, 0xff, 0, 0}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	app, err := gui.NewApplication("org.golang-gui.GUIClipboardProbe")
	if err != nil {
		return err
	}
	var failure error
	app.ConnectActivate(func() {
		if err := openWindow(app, func(err error) { failure = err }); err != nil {
			failure = err
			app.Quit()
		}
	})
	if err := app.Run(); err != nil {
		return err
	}
	return failure
}

func openWindow(app gui.Application, fail func(error)) error {
	win, err := app.NewWindow(&gui.WindowOptions{Size: geometry.Size{Width: 480, Height: 280}, Center: true})
	if err != nil {
		return err
	}
	if err := win.SetTitle("GOUI GUI Clipboard"); err != nil {
		return err
	}

	clip := app.Clipboard()
	formats := []string{gui.ClipboardText, gui.ClipboardHTML, privateFormat}
	status := gui.NewLabel("Ready")
	closed := false
	win.ConnectDestroy(func() { closed = true })
	report := func(message string, err error) {
		if closed {
			return
		}
		if err != nil {
			fail(fmt.Errorf("%s: %w", message, err))
			message = fmt.Sprintf("FAIL %s: %v", message, err)
		}
		status.SetText(message)
		fmt.Println(message)
	}
	read := func(caseName string, all bool) {
		clip.RequestData(formats, func(data gui.ClipboardData, err error) {
			if err == nil {
				err = checkData(data, all)
			}
			if err != nil {
				report("check "+caseName, err)
				return
			}
			report("PASS "+caseName, nil)
		})
	}
	button := func(text string, fn func()) *gui.Button {
		b := gui.NewButton()
		b.SetChild(gui.NewLabel(text))
		b.ConnectClicked(fn)
		return b
	}

	root := gui.NewLinearBox(layout.DirectionVertical)
	root.SetPadding(geometry.UniformInsets(16))
	root.SetSpacing(10)
	root.SetCrossAlign(layout.CrossStretch)
	root.AddChild(button("Write all formats", func() {
		var data gui.ClipboardData
		data.SetText(sampleText)
		data.SetBytes(gui.ClipboardHTML, []byte(sampleHTML))
		data.SetBytes(privateFormat, sampleBytes)
		report("Write all formats", clip.SetData(data))
	}))
	root.AddChild(button("Check all formats", func() { read("all formats", true) }))
	root.AddChild(button("Write text only", func() { report("Write text only", clip.SetText(replacementText)) }))
	root.AddChild(button("Check text only", func() { read("text only", false) }))
	root.AddChild(status)
	win.SetWidget(root)
	return win.Show()
}

func checkData(data gui.ClipboardData, all bool) error {
	wantText := replacementText
	if all {
		wantText = sampleText
	}
	if text, present := data.Text(); !present || text != wantText {
		return fmt.Errorf("text mismatch (present: %t)", present)
	}
	html, hasHTML := data.Bytes(gui.ClipboardHTML)
	raw, hasPrivate := data.Bytes(privateFormat)
	if all {
		if !hasHTML || string(html) != sampleHTML {
			return fmt.Errorf("HTML mismatch (present: %t)", hasHTML)
		}
		if !hasPrivate || !slices.Equal(raw, sampleBytes) {
			return fmt.Errorf("private bytes mismatch (present: %t)", hasPrivate)
		}
	} else if hasHTML || hasPrivate {
		return fmt.Errorf("replaced formats still present (HTML: %t, private: %t)", hasHTML, hasPrivate)
	}
	return nil
}
