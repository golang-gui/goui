//go:build linux && !android

// X11 原生按键 / XIM 普通字符默认动作回归。
//
// 环境：Linux/X11 与真实事件循环；先用 XMODIFIERS=@im=none，再用实际输入法。
// 启动：go run ./tests/window/platform/keydefault；不使用 GUI、Painter 或 DevServer。
// 初始：原生空白窗口，标题显示按键与提交计数，stdout 输出 READY、KEY、COMMIT。
// 操作与预期：
//
//  1. 聚焦窗口，输入 a、数字和标点：每次有一次 KEY，再有一次 COMMIT。
//
//  2. Ctrl+,、Ctrl+1、Alt+1、Alt+2 被原生事件回调消费，只输出 KEY，无文字提交；
//     按住时 KEY 的 Repeat 反映实际重复，重复也不能提交文字。
//
//  3. Ctrl+9 故意不消费，平台允许其普通查询结果提交；GUI 是否接收由上层决定。
//
//  4. 普通 x 在按键回调中 Reset，普通 y 关闭再启用输入法；两者只输出 KEY，
//     不能将此前查到的 x/y 提交；随后普通字符仍能提交。
//
//  5. 实际布局的 AltGr、死键／Compose 和中文组合继续正常提交；真正的组合
//     COMMIT 不要求产生额外的物理 KEY，不能据其文字内容猜来源。
//
//  6. 加 -letters，在独立会话中切换到 ru：单按 ф 应为 KeyUnknown 并提交 ф；
//     Ctrl+ф 应为 KeyA、handled=true，先松 Ctrl 再松 ф，UP 仍为 KeyA，无文字提交。
//     依次检查 Ctrl+C/X/V/Z/Y、Ctrl+Shift+Z 及长按重复。切换为 fr,ru 的俄语组，
//     Ctrl+A 应跟随法语 A 位置，法语逗号位置不能与 M 同时触发 Ctrl+M。
//
// 平台差异：本入口仅验证 X11，Windows 入口验证原生消息队列。
// 副作用：仅创建自己的窗口并输出日志，不修改系统键盘布局或输入法配置。
// 复位：重新启动。退出：F12 或原生关闭按钮，退出码须为 0。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/events"
)

func main() {
	letters := flag.Bool("letters", false, "消费 Ctrl 字母快捷键并记录释放事件")
	flag.Parse()
	if err := run(*letters); err != nil {
		log.Fatal(err)
	}
}

func run(letters bool) error {
	p, err := platform.NewPlatform("x11", "org.golang-gui.KeyDefaultProbe")
	if err != nil {
		return err
	}
	defer p.Destroy()
	loop, err := p.NewEventLoop()
	if err != nil {
		return err
	}
	defer loop.Destroy()
	var w platform.Window
	var im platform.InputMethod
	var client platform.InputMethodClient
	keys, commits := 0, 0
	title := func() {
		if w != nil {
			if err := w.(platform.WindowManagement).SetTitle(fmt.Sprintf("GOUI key defaults / keys=%d commits=%d", keys, commits)); err != nil {
				panic(err)
			}
		}
	}
	w, err = p.NewWindow(geometry.Size{Width: 540, Height: 180}, func(event events.Event) {
		if _, close := event.(events.CloseEvent); close {
			loop.Quit()
		}
		if key, ok := event.(events.KeyEvent); ok && key.EventType == events.KeyUp && letters {
			fmt.Printf("UP key=%d mods=%d\n", key.Key, key.Modifiers)
		}
		if key, ok := event.(events.KeyEvent); ok && key.EventType == events.KeyDown {
			keys++
			mods := key.Modifiers &^ events.ModifierShift
			if letters && mods == events.ModifierControl && key.Key >= events.KeyA && key.Key <= events.KeyZ {
				key.PreventDefault()
			}
			if mods == events.ModifierControl && (key.Key == events.KeyComma || key.Key == events.Key1) ||
				mods == events.ModifierAlt && (key.Key == events.Key1 || key.Key == events.Key2) {
				key.PreventDefault()
			}
			if key.Modifiers == 0 {
				switch key.Key {
				case events.KeyX:
					im.Reset()
				case events.KeyY:
					im.SetClient(nil)
					im.SetClient(&client)
				case events.KeyF12:
					loop.Quit()
				}
			}
			data, _ := json.Marshal(map[string]any{"key": key.Key, "mods": key.Modifiers, "repeat": key.Repeat, "handled": *key.Handled})
			fmt.Println("KEY", string(data))
			title()
		}
	}, platform.WindowOptions{})
	if err != nil {
		return err
	}
	defer w.Destroy()
	im, err = p.NewInputMethod(w)
	client.Apply = func(result platform.InputMethodResult) bool {
		if result.Kind == platform.InputMethodCommit {
			commits++
			data, _ := json.Marshal(map[string]any{"text": result.Text, "composed": result.Composed})
			fmt.Println("COMMIT", string(data))
			title()
		}
		return true
	}
	if err != nil {
		return err
	}
	defer im.Destroy()
	im.SetClient(&client)
	title()
	if err := w.(platform.WindowManagement).Show(); err != nil {
		return err
	}
	fmt.Println("READY")
	loop.Run()
	return nil
}
