// 声明式剪贴板窗口验证。
//
// 环境：Linux/X11、Windows 或 macOS，使用可丢弃的测试桌面和系统剪贴板。
// 启动：go run ./tests/window/ui/clipboard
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

	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/ui"
)

const (
	sampleText      = "UI 剪贴板 café"
	sampleHTML      = "<b>UI 剪贴板 café</b>"
	privateFormat   = "application/vnd.goui.ui-clipboard-test"
	replacementText = "UI 新的纯文本"
)

var sampleBytes = []byte{0x55, 0xff, 0, 0}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	var status ui.State[string]
	status.Set("Ready")
	var failure error
	report := func(message string, err error) {
		if err != nil {
			failure = fmt.Errorf("%s: %w", message, err)
			message = fmt.Sprintf("FAIL %s: %v", message, err)
		}
		status.Set(message)
		fmt.Println(message)
	}

	err := ui.Run("org.golang-gui.UIClipboardProbe", func(app ui.App) ui.RootView {
		clip := app.Clipboard()
		formats := []string{ui.ClipboardText, ui.ClipboardHTML, privateFormat}
		read := func(caseName string, all bool) {
			err := clip.RequestData(formats, func(data ui.ClipboardData, err error) {
				if err == nil {
					err = checkData(data, all)
				}
				if err != nil {
					report("check "+caseName, err)
					return
				}
				report("PASS "+caseName, nil)
			})
			if err != nil {
				report("request "+caseName, err)
			}
		}

		return ui.Root().Windows(
			ui.Window("clipboard").Title("GOUI UI Clipboard").Size(480, 280).Center(true).Content(
				ui.VBox(
					ui.Button("Write all formats").OnClick(func() {
						var data ui.ClipboardData
						data.SetText(sampleText)
						data.SetBytes(ui.ClipboardHTML, []byte(sampleHTML))
						data.SetBytes(privateFormat, sampleBytes)
						report("Write all formats", clip.SetData(data))
					}),
					ui.Button("Check all formats").OnClick(func() { read("all formats", true) }),
					ui.Button("Write text only").OnClick(func() { report("Write text only", clip.SetText(replacementText)) }),
					ui.Button("Check text only").OnClick(func() { read("text only", false) }),
					ui.Label().BindText(&status),
				).Padding(16).Spacing(10).CrossAlign(layout.CrossStretch),
			),
		)
	})
	if err != nil {
		return err
	}
	return failure
}

func checkData(data ui.ClipboardData, all bool) error {
	wantText := replacementText
	if all {
		wantText = sampleText
	}
	if text, present := data.Text(); !present || text != wantText {
		return fmt.Errorf("text mismatch (present: %t)", present)
	}
	html, hasHTML := data.Bytes(ui.ClipboardHTML)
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
