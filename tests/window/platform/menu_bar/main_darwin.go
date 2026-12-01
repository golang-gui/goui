// macOS 默认菜单的原生断言，启动和预期见 main.go 的 -localization。
// AppKit 操作在程序主线程及真实事件循环中执行，不访问 Cocoa 的私有状态。
package main

import (
	"fmt"
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/mlang"
	"github.com/golang-gui/goui/platform"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/appkit"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/foundation"
	"github.com/golang-gui/goui/platform/events"
)

func init() { verifyLocalization = verifyNativeMenuLocalization }

func verifyNativeMenuLocalization(timeout time.Duration) {
	previous := mlang.Language()
	defer func() { must(mlang.SetLanguage(previous)) }()
	must(mlang.SetLanguage("ja-JP"))
	p, err := platform.NewPlatform(platform.DefaultName(), "org.golang-gui.NativeMenuVerification")
	must(err)
	defer p.Destroy()

	// 身份与标题来自真实原生对象；预期句子独立于框架资源。
	var appName string
	AutoReleasePool(func() { appName = Cast[NSMenuItem](NSApp.MainMenu().ItemArray().ObjectAtIndex(0)).Title() })
	check := func(language string) (root objc.ID, identities [4]objc.ID) {
		want := map[string][4]string{
			"en": {"Hide " + appName, "Hide Others", "Show All", "Quit " + appName},
			"zh": {"隐藏 " + appName, "隐藏其他", "全部显示", "退出 " + appName},
			"ja": {appName + "を非表示", "ほかを非表示", "すべてを表示", appName + "を終了"},
			"de": {appName + " ausblenden", "Andere ausblenden", "Alle einblenden", appName + " beenden"},
		}[language]
		AutoReleasePool(func() {
			root = NSApp.MainMenu().ID
			items := Cast[NSMenuItem](NSApp.MainMenu().ItemArray().ObjectAtIndex(0)).Submenu().ItemArray()
			if items.Count() < 5 {
				panic("默认应用菜单不完整")
			}
			start := items.Count() - 5
			for i, offset := range []uintptr{0, 1, 2, 4} {
				item := Cast[NSMenuItem](items.ObjectAtIndex(start + offset))
				identities[i] = item.ID
				if got := item.Title(); got != want[i] {
					panic(fmt.Sprintf("%s: 默认项 %d=%q，期望 %q", language, i, got, want[i]))
				}
			}
		})
		return
	}
	base, baseItems := check("ja")
	must(mlang.SetLanguage("en"))
	if root, ids := check("en"); root != base || ids != baseItems {
		panic("无窗口语言刷新重建了菜单")
	}
	loop, err := p.NewEventLoop()
	must(err)
	defer loop.Destroy()
	var windows [2]platform.Window
	var menus [2]platform.WindowMenuBar
	for i := range windows {
		windows[i], err = p.NewWindow(geometry.Size{Width: 420, Height: 180}, func(event events.Event) {}, platform.WindowOptions{Chrome: platform.WindowChromeNative})
		must(err)
		defer windows[i].Destroy()
		menus[i] = windows[i].(platform.WindowMenuBar)
		must(windows[i].(platform.WindowManagement).SetTitle(fmt.Sprintf("Localized menu %c", 'A'+i)))
		must(menus[i].SetMenu([]platform.MenuItem{{ID: 1, Title: fmt.Sprintf("Source %c", 'A'+i), Enabled: true, Submenu: true, Children: []platform.MenuItem{
			{ID: 2, Title: "Custom", Enabled: true, AppMenuOrder: 1}, {ID: 3, Title: "Keep", Enabled: true},
		}}}))
	}
	must(mlang.SetLanguage("zh-CN"))
	must(windows[0].(platform.WindowManagement).Show())
	deadline := time.Now().Add(timeout)
	phase, complete := 0, false
	var poll func()
	poll = func() {
		if time.Now().After(deadline) {
			panic("原生本地化验收超时")
		}
		ready := false
		AutoReleasePool(func() {
			items := NSApp.MainMenu().ItemArray()
			expected := []string{"Source A", "Source B", "Source A"}[phase]
			ready = items.Count() == 2 && Cast[NSMenuItem](items.ObjectAtIndex(1)).Title() == expected
		})
		if ready {
			switch phase {
			case 0:
				root, ids := check("zh")
				must(mlang.SetLanguage("ja"))
				if next, nextIDs := check("ja"); next != root || nextIDs != ids {
					panic("窗口语言刷新改变了原生对象身份")
				}
				must(windows[1].(platform.WindowManagement).Show())
			case 1:
				root, ids := check("ja")
				must(mlang.SetLanguage("de"))
				if next, nextIDs := check("de"); next != root || nextIDs != ids {
					panic("后台窗口菜单保留旧语言或刷新重建")
				}
				must(menus[0].SetMenu([]platform.MenuItem{{ID: 10, Title: "Source A", Enabled: true, Submenu: true, Children: []platform.MenuItem{{ID: 11, Title: "New", Enabled: true}}}}))
				must(windows[0].(platform.WindowManagement).Show())
			case 2:
				check("de")
				must(menus[0].SetMenu(nil))
				if root, ids := check("de"); root != base || ids != baseItems {
					panic("撤下菜单后未复用已翻译的默认兜底")
				}
				complete = true
				loop.Quit()
				return
			}
			phase++
		}
		// 间隔只用于轮询主窗口来源，是否就绪由原生菜单内容决定。
		time.AfterFunc(20*time.Millisecond, func() { loop.Post(poll) })
	}
	loop.Post(poll)
	loop.Run()
	if !complete {
		panic("原生本地化验收提前退出")
	}
	for _, window := range windows {
		window.Destroy()
	}
	p.Destroy()
	must(mlang.SetLanguage("en")) // 销毁后切换不得访问已经释放的原生项目。
	fmt.Println("PASS native menu localization")
}
