// Widget 挂载、映射和跨窗口移交验收。桌面 X11、Windows 或 macOS，记录 WM、后端和倍率。
// 启动 go run ./tests/window/gui/widget_lifecycle，追加 -auto 可经 DispatchEvent 自动验证并退出。
// 初始左窗显示最近通知及编辑框状态，右窗显示可编辑内容；窗口管理器可能调整位置。
//  1. 输入任意文字，点 Toggle panel，编辑框自身仍 Visible，仅退出映射。再点恢复。
//  2. Toggle editor 仅切换编辑框。最小化再恢复右窗，已隐藏的编辑框不应跟随映射。
//  3. Detach / attach 两次，退出和卸载子先父，挂载和映射父先子，编辑内容保留。
//  4. Transfer 将内容移到新窗口后销毁旧窗口，输入仍可编辑。可重复。
//  5. 内容可见时点 Destroy on Unmap，右窗在退出回调中销毁，两个 Unmount 都应完成。
//  6. Reset 重建右窗并清空记录。关闭左窗退出。只操作本进程窗口，无持久副作用。
//
// 自动模式等待真实宿主映射和分配，检查顺序、身份及销毁，15 秒超时。最小化由手动验收。
package main

import (
	"flag"
	"fmt"
	"log"
	"slices"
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
		log.Fatal(err)
	}
}

func main() {
	auto := flag.Bool("auto", false, "自动验证")
	flag.Parse()
	app, err := gui.NewApplication("org.golang-gui.WidgetLifecycle")
	must(err)
	app.SetStyleSheet(modern.Sheet(modern.Options{}))
	window := func(title string, x, width, height float32) gui.Window {
		w, err := app.NewWindow(&gui.WindowOptions{Size: geometry.Size{Width: width, Height: height}})
		must(err)
		must(w.SetTitle(title))
		_ = w.SetPosition(nil, geometry.Point{X: x, Y: 90})
		return w
	}
	control := window("GOUI  ·  Widget lifecycle", 55, 550, 480)
	defer control.Destroy()
	control.ConnectCloseRequest(func(_ *bool) { app.Quit() })
	box := gui.NewLinearBox(layout.DirectionVertical)
	box.SetPadding(geometry.UniformInsets(20))
	box.SetSpacing(12)
	control.SetWidget(box)
	status, history := gui.NewLabel(""), gui.NewLabel("")
	var host gui.Window
	var panel *gui.LinearBox
	var editor *gui.TextInput
	var eventsLog []string
	var generation int
	refresh := func() {
		if status.Destroyed() {
			return
		}
		status.SetText(fmt.Sprintf("Editor    Visible %t   IsVisible %t   IsMapped %t\nRoot attached %t     Destroyed %t", editor.Visible(), gui.IsVisible(editor), gui.IsMapped(editor), editor.Root() != nil, editor.Destroyed()))
		history.SetText(strings.Join(eventsLog, "\n"))
	}
	observe := func(w gui.Widget, name string) {
		record := func(what string) func() {
			return func() {
				eventsLog = append(eventsLog, name+"  "+what)
				if !*auto && len(eventsLog) > 10 {
					eventsLog = eventsLog[1:]
				}
				app.Post(refresh)
			}
		}
		w.ConnectMount(record("Mount"))
		w.ConnectMap(record("Map"))
		w.ConnectUnmap(record("Unmap"))
		w.ConnectUnmount(record("Unmount"))
	}
	open := func() {
		generation++
		host = window(fmt.Sprintf("GOUI  ·  Content %d", generation), 640, 390, 156)
		host.ConnectDestroy(func() { app.Post(refresh) })
		host.SetWidget(panel)
		must(host.Show())
	}
	reset := func() {
		if host != nil {
			host.Destroy()
		}
		eventsLog = nil
		panel = gui.NewLinearBox(layout.DirectionVertical)
		panel.SetPadding(geometry.UniformInsets(20))
		panel.SetCrossAlign(layout.CrossStretch)
		panel.SetSpacing(12)
		panel.AddChild(gui.NewLabel("Edit, detach or transfer this panel"))
		editor = gui.NewTextInput()
		editor.SetText("Retained text")
		panel.AddChild(editor)
		observe(panel, "Panel")
		observe(editor, "Editor")
		open()
		refresh()
	}
	var buttons []*gui.Button
	var row *gui.LinearBox
	add := func(name string, act func()) {
		if len(buttons)%3 == 0 {
			row = gui.NewLinearBox(layout.DirectionHorizontal)
			row.SetSpacing(8)
			box.AddChild(row)
		}
		b := gui.NewButton()
		b.SetChild(gui.NewLabel(name))
		b.ConnectClicked(func() { act(); refresh() })
		row.AddChild(b)
		buttons = append(buttons, b)
	}
	add("Toggle panel", func() { panel.SetVisible(!panel.Visible()) })
	add("Toggle editor", func() { editor.SetVisible(!editor.Visible()) })
	add("Detach / attach", func() {
		if panel.Root() != nil {
			host.SetWidget(nil)
		} else if !panel.Destroyed() {
			host.SetWidget(panel)
		}
	})
	add("Transfer", func() {
		if panel.Destroyed() {
			return
		}
		old := host
		open()
		old.Destroy()
	})
	add("Destroy on Unmap", func() {
		if !gui.IsMapped(editor) {
			return
		}
		editor.ConnectUnmap(host.Destroy)
		host.SetWidget(nil)
	})
	add("Reset", reset)
	box.AddChild(status)
	box.AddChild(gui.NewLabel("Recent events   /   oldest first"))
	box.AddChild(history)
	must(control.Show())
	reset()
	defer func() { host.Destroy() }()
	done := false
	if *auto {
		timer := app.NewTimer()
		deadline := time.Now().Add(15 * time.Second)
		click := func(i int) {
			p := buttons[i].Snapshot().Bounds.Center()
			for _, kind := range []events.EventType{events.PointerDown, events.PointerUp} {
				must(control.DispatchEvent(events.PointerEvent{EventType: kind, Position: p, Button: events.PointerButtonLeft}))
			}
		}
		check := func(want ...string) {
			if !slices.Equal(eventsLog, want) {
				log.Fatalf("通知 %v，期望 %v", eventsLog, want)
			}
			eventsLog = nil
		}
		mount := []string{"Panel  Mount", "Editor  Mount", "Panel  Map", "Editor  Map"}
		unmount := []string{"Editor  Unmap", "Panel  Unmap", "Editor  Unmount", "Panel  Unmount"}
		before := host
		timer.ConnectTimeout(func() {
			if time.Now().After(deadline) {
				log.Fatal("等待窗口超时", eventsLog)
			}
			if !gui.IsDrawable(buttons[0]) || !gui.IsDrawable(editor) {
				return
			}
			if host == before {
				check(mount...)
				click(0)
				check("Editor  Unmap", "Panel  Unmap")
				if !editor.Visible() || gui.IsVisible(editor) || gui.IsMapped(editor) {
					log.Fatal("隐藏祖先状态错误")
				}
				click(0)
				check("Panel  Map", "Editor  Map")
				click(1)
				click(1)
				check("Editor  Unmap", "Editor  Map")
				click(2)
				check(unmount...)
				click(2)
				check(mount...)
				click(3)
				return
			}
			check(append(unmount, mount...)...)
			if before.Widget() != nil || editor.Root() != host || editor.Text() != "Retained text" || !gui.IsMapped(editor) {
				log.Fatal("内容迁移错误")
			}
			click(4)
			check(unmount...)
			if !editor.Destroyed() || !panel.Destroyed() || gui.IsMapped(editor) {
				log.Fatal("销毁不完整")
			}
			timer.Stop()
			done = true
			app.Quit()
		})
		must(timer.Start(30 * time.Millisecond))
	}
	must(app.Run())
	if *auto {
		if !done {
			log.Fatal("提前结束")
		}
		fmt.Println("Widget lifecycle PASS")
	}
}
