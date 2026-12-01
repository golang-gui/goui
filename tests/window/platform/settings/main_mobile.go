//go:build android || ios

// 移动原生设置验收。环境、启动、操作与逐项预期见 README.md。
// 平台查询和释放均在真实 UI 线程，不依赖 GUI/UI 或 DevServer。
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/typography"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	plat, err := platform.NewPlatform(platform.DefaultName(), "org.golanggui.MobileSettings")
	must(err)
	loop, err := plat.NewEventLoop()
	must(err)
	dir := os.TempDir()
	if home, err := os.UserHomeDir(); runtime.GOOS == "ios" && err == nil {
		dir = filepath.Join(home, "Documents")
	}
	must(os.MkdirAll(dir, 0700))
	var window platform.Window
	var settings platform.Settings
	var painter graphics.Painter
	var text typography.Context
	var label typography.TextLayout
	var size events.SizeEvent
	stopped := false
	reads, frames := 0, 0
	language, scheme := "", platform.ColorSchemeLight
	family, fontSize := "", float32(0)
	done := make(chan struct{})
	read := func() {
		language, err = settings.Language()
		must(err)
		if language == "" {
			panic("首选语言为空")
		}
		scheme, err = settings.ColorScheme()
		must(err)
		if scheme != platform.ColorSchemeLight && scheme != platform.ColorSchemeDark {
			panic("非法明暗值")
		}
		composited, e := settings.Composited()
		must(e)
		if !composited {
			panic("移动合成能力丢失")
		}
		family, err = settings.FontFamily()
		must(err)
		fontSize, err = settings.FontSize()
		must(err)
		if family == "" || fontSize <= 0 || math.IsNaN(float64(fontSize)) || math.IsInf(float64(fontSize), 0) {
			panic("普通文本字体或字号无效")
		}
		reads++
	}
	// 首次查询发生在宿主交付之前，与 GUI Activate 的服务初始化阶段对应。
	loop.Post(func() { settings, err = plat.NewSettings(); must(err); read() })
	must(plat.(platform.WindowSource).SetWindowHandler(func(w platform.Window) platform.EventHandler {
		if window != nil {
			panic("重复交付宿主")
		}
		window = w
		text, err = plat.NewTypography()
		must(err)
		label, err = text.NewTextLayout("", typography.TextFormat{Font: typography.FontInfo{Size: 18}, TextColor: graphics.RGB(20, 30, 40)}, 300, 220)
		must(err)
		return func(event platform.Event) {
			switch e := event.(type) {
			case events.SizeEvent:
				size = e
				label.SetSize(max(1, e.Width-32), 220)
			case events.PaintEvent:
				if painter == nil {
					painter, err = plat.NewPainter(window)
					must(err)
				}
				label.Destroy()
				label, err = text.NewTextLayout(fmt.Sprintf("Native Settings\nLanguage: %s\nAppearance: %s\nFont size: %.2f pt\nFamily: %s\nQueries: %d", language, scheme, fontSize, family, reads), typography.TextFormat{Font: typography.FontInfo{Family: family, Size: fontSize}, WrapMode: typography.WrapWordChar, TextColor: graphics.RGB(20, 30, 40)}, max(1, size.Width-32), max(1, size.Height-86))
				must(err)
				painter.Begin(size.PixelWidth, size.PixelHeight, size.PixelWidth/size.Width)
				painter.Clear(graphics.RGB(240, 244, 248))
				painter.DrawTextLayout(graphics.Point{X: 16, Y: 70}, label)
				painter.End()
				frames++
			}
		}
	}))
	go func() {
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				loop.Post(func() {
					if stopped {
						return
					}
					if _, e := os.Stat(filepath.Join(dir, "stop")); e == nil {
						stopped = true
						close(done)
						if painter != nil {
							painter.Destroy()
						}
						label.Destroy()
						text.Destroy()
						plat.Destroy()
						if _, e = settings.Language(); !errors.Is(e, platform.ErrUnavailable) {
							panic("销毁后仍查询语言")
						}
						if _, e = settings.ColorScheme(); !errors.Is(e, platform.ErrUnavailable) {
							panic("销毁后仍查询外观")
						}
						if _, e = settings.FontFamily(); !errors.Is(e, platform.ErrUnavailable) {
							panic("销毁后仍查询字体")
						}
						if _, e = settings.FontSize(); !errors.Is(e, platform.ErrUnavailable) {
							panic("销毁后仍查询字号")
						}
						loop.Quit()
						return
					}
					read()
					if window != nil {
						must(window.RequestPaint())
					}
					data, e := json.Marshal(map[string]any{"language": language, "scheme": scheme.String(), "family": family, "fontSize": fontSize, "reads": reads, "frames": frames})
					must(e)
					path := filepath.Join(dir, "settings.json")
					must(os.WriteFile(path+".tmp", data, 0600))
					must(os.Rename(path+".tmp", path))
				})
			}
		}
	}()
	loop.Run()
	loop.Destroy()
	if !stopped {
		panic("未完成资源释放")
	}
	must(os.WriteFile(filepath.Join(dir, "completed"), []byte("PASS"), 0600))
}
