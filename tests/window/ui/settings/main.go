// Settings 声明式窗口／移动 Surface 验收，不使用 DevServer。
// 环境、启动与操作见 README.md。UI 只读取既有 Settings，不手动 RequestUpdate。
// 系统变化应自动重建；应用固定语言/主题、绑定文本和 Widget 身份均保留。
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
	"github.com/golang-gui/goui/mlang"
	"github.com/golang-gui/goui/theme/modern"
	"github.com/golang-gui/goui/ui"
)

var fixedTheme = "false"
var painterName = "software"

func must(err error) {
	if err != nil {
		panic(err)
	}
}
func main() {
	must(os.Setenv("GOUI_PLAT_PAINTER", painterName))
	must(mlang.SetLanguage("fr"))
	dir := os.TempDir()
	if runtime.GOOS != "android" && runtime.GOOS != "ios" {
		var err error
		dir, err = os.MkdirTemp("", "goui-ui-settings-")
		must(err)
		fmt.Println("Reports:", dir)
	}
	if runtime.GOOS == "ios" {
		home, e := os.UserHomeDir()
		must(e)
		dir = filepath.Join(home, "Documents")
	}
	must(os.MkdirAll(dir, 0700))
	write := func(name string, v any) {
		data, e := json.Marshal(v)
		must(e)
		path := filepath.Join(dir, name)
		must(os.WriteFile(path+".tmp", data, 0600))
		must(os.Rename(path+".tmp", path))
	}
	text := ui.MakeState("kept")
	builds, frames, shutdowns := 0, 0, 0
	var input *gui.TextInput
	var timer *gui.Timer
	started, exercised := false, false
	mobile := runtime.GOOS == "android" || runtime.GOOS == "ios"
	must(ui.Run("org.golanggui.UISettings", func(app ui.App) ui.RootView {
		builds++
		s := app.Settings()
		sheet := modern.FromSettings(s)
		if fixedTheme == "true" {
			sheet = modern.Sheet(modern.Options{})
		}
		content := ui.VBox(
			ui.Label("UI / System preferences"),
			ui.Label(fmt.Sprintf("System: %s / %s\nFont size: %.2f pt\nFamily: %s\nApp language: %s\nFixed light: %s | Builds: %d", s.Language(), s.ColorScheme(), s.FontSize(), s.FontFamily(), mlang.Language(), fixedTheme, builds)).WrapMode(ui.WrapWordChar),
			ui.TextInput().ID("editor").BindText(&text).MinSize(240, 36),
			ui.Button("Quit").OnClick(app.Quit),
		).Spacing(12).Paddings(geometry.Insets{Left: 20, Top: 70, Right: 20, Bottom: 20})
		painted := func(gui.Painter, geometry.Rectangle) {
			frames++
			if started {
				return
			}
			started = true
			var host gui.Surface
			if mobile {
				host = app.FindSurface("main")
			} else {
				host = app.FindWindow("main")
			}
			input = app.FindWidget("main", "editor").(*gui.TextInput)
			timer = gui.App.NewTimer()
			timer.ConnectTimeout(func() {
				if _, e := os.Stat(filepath.Join(dir, "stop")); e == nil {
					app.Quit()
					return
				}
				if !exercised && host.Focused() && input.Snapshot().Bounds.Height > 0 {
					if !host.SetFocusedWidget(input) {
						panic("无法设置焦点")
					}
					input.SetSelection(gui.TextSelection{Anchor: 4, Caret: 4})
					must(host.CommitText(" edited"))
					exercised = true
				}
				if mlang.Language() != "fr" || exercised && (text.Get() != "kept edited" || input.Text() != "kept edited" || app.FindWidget("main", "editor") != input) {
					panic("重建破坏应用语言/输入状态/控件身份")
				}
				snapshot := app.Settings()
				write("settings.json", map[string]any{"language": snapshot.Language(), "scheme": snapshot.ColorScheme().String(), "family": snapshot.FontFamily(), "fontSize": snapshot.FontSize(), "inputHeight": input.Snapshot().Bounds.Height, "appLanguage": mlang.Language(), "fixed": fixedTheme, "builds": builds, "frames": frames, "text": text.Get(), "exercised": exercised, "visible": host.Visible(), "width": host.Snapshot().Bounds.Width, "height": host.Snapshot().Bounds.Height})
			})
			must(timer.Start(100 * time.Millisecond))
			gui.App.ConnectShutdown(func() { shutdowns++; timer.Stop() })
		}
		root := ui.Root().StyleSheet(sheet)
		if mobile {
			return root.Surface(ui.Surface("main").Content(content).OnAfterPaint(painted))
		}
		return root.Windows(ui.Window("main").Title("GOUI UI Settings").Size(480, 360).Content(content).OnAfterPaint(painted))
	}))
	if shutdowns != 1 || input == nil || !input.Destroyed() {
		panic("UI 退出未完成控件清理")
	}
	write("completed.json", map[string]any{"shutdowns": shutdowns, "builds": builds, "destroyed": input.Destroyed()})
}
