// Settings 命令式窗口／移动 Surface 验收，不使用 DevServer。
// 环境与操作：见 README.md。桌面 go run ./tests/window/gui/settings；移动通过 goui.toml。
// 系统变化更新可见标签；应用语言固定为 fr，主题可跟随系统或固定亮色。
// 移动原生触摸尚未接入，仅在布局和焦点就绪后通过普通事件路径提交一次测试文本。
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/mlang"
	"github.com/golang-gui/goui/theme/modern"
)

var fixedTheme = "false"
var painterName = "software"

func must(err error) {
	if err != nil {
		panic(err)
	}
}
func reportDir() string {
	if runtime.GOOS == "ios" {
		home, err := os.UserHomeDir()
		must(err)
		return filepath.Join(home, "Documents")
	}
	if runtime.GOOS == "android" {
		return os.TempDir()
	}
	dir, err := os.MkdirTemp("", "goui-gui-settings-")
	must(err)
	fmt.Println("Reports:", dir)
	return dir
}
func write(path string, v any) {
	data, err := json.Marshal(v)
	must(err)
	must(os.WriteFile(path+".tmp", data, 0600))
	must(os.Rename(path+".tmp", path))
}
func main() {
	must(os.Setenv("GOUI_PLAT_PAINTER", painterName))
	must(mlang.SetLanguage("fr"))
	app, err := gui.NewApplication("org.golanggui.GUISettings")
	must(err)
	dir := reportDir()
	must(os.MkdirAll(dir, 0700))
	var host gui.Surface
	var input *gui.TextInput
	var timer *gui.Timer
	changes, frames, shutdowns := 0, 0, 0
	exercised := false
	var refresh func()
	app.ConnectActivate(func() {
		if runtime.GOOS == "android" || runtime.GOOS == "ios" {
			host, err = app.NewSurface(nil)
		} else {
			var w gui.Window
			w, err = app.NewWindow(&gui.WindowOptions{Size: geometry.Size{Width: 480, Height: 360}})
			host = w
			if err == nil {
				must(w.SetTitle("GOUI GUI Settings"))
			}
		}
		must(err)
		label := gui.NewLabel("")
		label.SetWrapMode(gui.WrapWordChar)
		input = gui.NewTextInput()
		input.SetID("editor")
		input.SetText("kept")
		input.SetMinSize(geometry.Size{Width: 240, Height: 36})
		box := gui.NewLinearBox(layout.DirectionVertical)
		box.SetPadding(geometry.Insets{Left: 20, Top: 70, Right: 20, Bottom: 20})
		box.SetSpacing(12)
		box.AddChild(gui.NewLabel("GUI / System preferences"))
		box.AddChild(label)
		box.AddChild(input)
		quit := gui.NewButton()
		quit.SetChild(gui.NewLabel("Quit"))
		quit.ConnectClicked(app.Quit)
		box.AddChild(quit)
		host.SetWidget(box)
		refresh = func() {
			s := app.Settings()
			if fixedTheme == "true" {
				app.SetStyleSheet(modern.Sheet(modern.Options{}))
			} else {
				app.SetStyleSheet(modern.FromSettings(s))
			}
			label.SetText(fmt.Sprintf("System: %s / %s\nFont size: %.2f pt\nFamily: %s\nApp language: %s\nFixed light: %s | Changes: %d", s.Language(), s.ColorScheme(), s.FontSize(), s.FontFamily(), mlang.Language(), fixedTheme, changes))
			if mlang.Language() != "fr" {
				panic("系统设置改写应用语言")
			}
		}
		refresh()
		connection := app.Settings().ConnectChanged(func() { changes++; refresh() })
		app.ConnectShutdown(func() { connection.Disconnect() })
		host.ConnectAfterPaint(func(gui.Painter, geometry.Rectangle) { frames++ })
		if w, ok := host.(gui.Window); ok {
			must(w.Show())
		}
		timer = app.NewTimer()
		timer.ConnectTimeout(func() {
			if _, e := os.Stat(filepath.Join(dir, "stop")); e == nil {
				app.Quit()
				return
			}
			if !exercised && frames > 0 && host.Focused() && input.Snapshot().Bounds.Height > 0 {
				if !host.SetFocusedWidget(input) {
					panic("无法设置焦点")
				}
				input.SetSelection(gui.TextSelection{Anchor: 4, Caret: 4})
				must(host.CommitText(" edited"))
				exercised = true
			}
			if exercised && (input.Text() != "kept edited" || gui.FindWidget(host, "editor") != input) {
				panic("设置变化破坏输入状态/控件身份")
			}
			s := app.Settings()
			write(filepath.Join(dir, "settings.json"), map[string]any{"language": s.Language(), "scheme": s.ColorScheme().String(), "family": s.FontFamily(), "fontSize": s.FontSize(), "inputHeight": input.Snapshot().Bounds.Height, "appLanguage": mlang.Language(), "fixed": fixedTheme, "changes": changes, "frames": frames, "text": input.Text(), "exercised": exercised, "visible": host.Visible(), "width": host.Snapshot().Bounds.Width, "height": host.Snapshot().Bounds.Height})
		})
		must(timer.Start(100 * time.Millisecond))
	})
	app.ConnectShutdown(func() {
		shutdowns++
		if timer != nil {
			timer.Stop()
		}
	})
	must(app.Run())
	if shutdowns != 1 || input == nil || !input.Destroyed() {
		panic("退出未完成控件清理")
	}
	write(filepath.Join(dir, "completed.json"), map[string]any{"shutdowns": shutdowns, "changes": changes, "destroyed": input.Destroyed()})
}
