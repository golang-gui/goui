// 快捷键与键盘布局窗口验证。
//
// 环境：Windows/macOS/Linux 桌面；记录 OS、实际键盘布局、IME、后端和缩放。
// 启动：go run ./tests/window/ui/shortcuts；macOS 的 Primary 为 Command，其他为 Ctrl。
// 初始：全部计数为零；快捷键启用，输入框为空。
// 操作与预期：
//  1. 点击按钮获得非编辑焦点，Primary+S 保存计数加一；按住不连续增加。
//     F6 允许系统重复，按住会增加 repeat；Primary+Shift+S 不增加保存计数。
//  2. 输入框键入 abc，Primary+A 应全选文本，不能增加 window-A；按钮获得焦点后
//     Primary+A 应增加 window-A。输入框 F5 增加 local-F5，按钮 F5 增加 window-F5。
//     回归重点：每次 F5 按下后保持约 100～200ms 再抬起，连续三次应只让对应计数加三；
//     不能仅模拟同一时刻的按下/抬起。长按 F5 一秒只加一，抬起重按再加一；
//     输入框长按 F6 仍应重复增加 repeat。Linux 在输入法中/英文模式下分别验证。
//  3. 点击 Rebuild 多次后按 Primary+S，只增加一次；Disable 后不再增加，Enable 恢复。
//  4. 系统切换 French AZERTY / German QWERTZ（记录所用布局），按钮获得焦点后
//     按逻辑 Primary+Q、Primary+Y，对应 Q/Y 计数增加，不按美式固定键位判断。
//     开/关 CapsLock 并重复；显式 Shift 是额外修饰键，不匹配上述声明。
//  5. 输入框使用该布局的 AltGr/Option 字符、死键和中文 IME，预期正常提交且没有
//     多余命令计数；Primary+S 激活后不向文本插入 s 或控制字符。
//  6. 关闭窗口，应退出，无残留窗口。不要以程序启动代替以上步骤验收。
//  7. Linux 输入框和多行编辑器中，Ctrl+,、Ctrl+1、Alt+1、Alt+2 各使对应计数加一，
//     文本不变；关闭绑定后重复，计数和文本都不变。普通标点、数字、Shift 字符仍输入。
//     Ctrl+2 将焦点移到多行编辑器，两个编辑器都不能收到额外的 2。
//     Check 输出当前文本与独立计数；界面同步显示这些值，Rebuild 后继续核对。
//     X11 分别使用 XMODIFIERS=@im=none 和正常输入法，回归 AltGr、Compose／死键、
//     中文候选确认及长按。输入法实际消费的组合不要求激活窗口快捷键。
//
// 副作用：只改变程序内状态；如手动更改系统键盘布局/环境变量，退出后恢复原值。
// 复位：重新启动。系统保留组合可能被截获，不能要求应用收到 Win 等保留快捷键。
package main

import (
	"encoding/json"
	"fmt"
	"image"
	"log"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/ui"
)

func main() {
	save, repeat, windowA, localF5, windowF5, q, y := 0, 0, 0, 0, 0, 0, 0
	ctrlComma, ctrl1, alt1, alt2, focus := 0, 0, 0, 0, 0
	inputText, multilineText := "", ""
	model := ui.NewTextModel("")
	ready := false
	enabled := true
	if err := ui.Run("org.golang-gui.Shortcuts", func(app ui.App) ui.RootView {
		binding := func(key ui.Key, mods ui.KeyModifiers, counter *int) *ui.ShortcutDecl {
			return ui.Shortcut(key).Modifiers(mods).Enabled(enabled).OnActivate(func() {
				*counter++
				log.Printf("key=%d save=%d local-F5=%d window-F5=%d repeat=%d Q=%d Y=%d comma=%d ctrl1=%d alt1=%d alt2=%d", key, save, localF5, windowF5, repeat, q, y, ctrlComma, ctrl1, alt1, alt2)
				app.RequestUpdate()
			})
		}
		return ui.Window("shortcuts").Title("GOUI shortcuts / keyboard layouts").Size(780, 580).
			OnAfterPaint(func(p gui.Painter, _ geometry.Rectangle) {
				root := app.FindWindow("shortcuts").Widget()
				if ready || root.Rect().Width <= 0 || root.Rect().Height <= 0 {
					return
				}
				ready = true
				img, err := p.NewImage(image.NewRGBA(image.Rect(0, 0, 1, 1)))
				if err != nil {
					panic(err)
				}
				fmt.Printf("PAINTER %T scale=%g\n", img, p.PixelScale())
				img.Destroy()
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
				fmt.Println("READY", string(data))
			}).
			Shortcuts(binding(ui.KeyS, ui.ModPrimary, &save), binding(ui.KeyA, ui.ModPrimary, &windowA),
				binding(ui.KeyF5, 0, &windowF5), binding(ui.KeyF6, 0, &repeat).AutoRepeat(true),
				binding(ui.KeyQ, ui.ModPrimary, &q), binding(ui.KeyY, ui.ModPrimary, &y),
				binding(ui.KeyComma, ui.ModControl, &ctrlComma), binding(ui.Key1, ui.ModControl, &ctrl1),
				binding(ui.Key1, ui.ModAlt, &alt1), binding(ui.Key2, ui.ModAlt, &alt2),
				ui.Shortcut(ui.Key2).Modifiers(ui.ModControl).Enabled(enabled).OnActivate(func() {
					focus++
					app.FindWindow("shortcuts").SetFocusedWidget(app.FindWidget("shortcuts", "multiline"))
					app.RequestUpdate()
				})).
			Content(ui.VBox(
				ui.Label(fmt.Sprintf("save=%d repeat=%d window-A=%d\nlocal-F5=%d window-F5=%d Q=%d Y=%d", save, repeat, windowA, localF5, windowF5, q, y)),
				ui.Label(fmt.Sprintf("Ctrl+,=%d Ctrl+1=%d Alt+1=%d Alt+2=%d focus=%d", ctrlComma, ctrl1, alt1, alt2, focus)),
				ui.TextInput().ID("input").Placeholder("TextInput").Shortcuts(binding(ui.KeyF5, 0, &localF5)).OnText(func(text string) {
					inputText = text
					app.RequestUpdate()
				}),
				ui.TextView().ID("multiline").Model(model).Placeholder("TextView").MinSize(600, 100).MaxHeight(100).OnText(func(text string) {
					multilineText = text
					app.RequestUpdate()
				}),
				ui.Label(fmt.Sprintf("TextInput=%q\nTextView=%q", inputText, multilineText)).MaxWidth(760).WrapMode(ui.WrapWordChar),
				ui.Button("Rebuild / focus button").ID("rebuild").OnClick(func() { app.RequestUpdate() }),
				ui.Button(fmt.Sprintf("Enabled: %t (toggle)", enabled)).ID("toggle").OnClick(func() { enabled = !enabled; app.RequestUpdate() }),
				ui.Button("Check").ID("check").OnClick(func() {
					data, err := json.Marshal(map[string]any{
						"input":     app.FindWidget("shortcuts", "input").(*gui.TextInput).Text(),
						"multiline": model.Text(), "enabled": enabled, "comma": ctrlComma, "ctrl1": ctrl1,
						"alt1": alt1, "alt2": alt2, "focus": focus, "save": save, "repeat": repeat,
						"localF5": localF5, "windowF5": windowF5,
					})
					if err != nil {
						panic(err)
					}
					fmt.Println("CHECK", string(data))
				}),
				ui.Button("Quit").ID("quit").OnClick(app.Quit),
			).Spacing(12))
	}); err != nil {
		log.Fatal(err)
	}
}
