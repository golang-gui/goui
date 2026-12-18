// Slider 键鼠、合成触摸、滚动竞争和声明重建验收，不依赖 DevServer。
// 环境：可交互桌面；Linux 独立 X11 会话。记录后端及缩放；真实触摸另用
// tests/window/gui/touch 的 Slider 在移动设备验收，合成触摸不代表原生触屏通过。
// 启动：go run ./tests/window/widgets/slider；-auto 自动断言后退出，
// -fallback 使用 Basic 外观；-dark 使用深色 Modern；GOUI_PLAT_PAINTER=software/opengl，Windows 可 direct2d。
// -focus 在首次绘制后通过正常 Shift+Tab 分发聚焦连续滑块，便于比较键盘焦点外观。
// GOUI_PLAT_SCALE=2 请求 2x；-destroy-on-change 验证回调销毁后的通知失效。
// 外观：连续滑块使用 4 DIP 轨道和 18 DIP 手柄，离散滑块为 6 和 22 DIP；顶部 Button/Switch/TextInput 同屏比较，
// 连续/离散滑块采用紧凑设置行，滚动区域保留 48 DIP 触摸操作厚度。
// 初始：连续值 0，离散值 6，垂直值 50，两个 Filled 均 60%，滚动内值 0.5，浅色 Modern。
// 操作：1. 拖动连续滑块，数值实时变化；抓住边缘时按下不跳，越界到端点。
// 2. Tab 聚焦；方向键小步、PageUp/Down 大步、Home/End 到端点，重复键有效。
// 3. 离散值只能为 0/3/6/9/10；10 左移一次为 9。垂直值向上增大。
// 4. 拖动时 Esc 保留最新值、取消计数加一，随后抬起不再次结束。
// 5. 鼠标滚轮滚动下方列表，不调 Slider；触摸在 Slider 上横拖改值、纵拖滚动。
// 6. Dark 切换主题；Disable 禁用滚动区域以外的滑块，数值保留；Reset 恢复值并启用。
// 7. Rebuild 不改值；拖动过程也持续重建，滑块应继续跟随。F6/Check 断言语义、
// 值、控件身份和结束计数；1x/2x 检查 Tab 只将手柄边缘改为 3 DIP 焦点描边，
// 外径/圆心不变且没有额外外圈；Home/End 处保持完整，鼠标聚焦恢复普通边缘。
// 8. Filled 任意位置轻点不跳值；水平向右或垂直向上拖动全长的四分之一增加 25%。
// 拖过端点后反向立刻响应。Tab 焦点包围整条轨道，Home/End 后两端圆角均保持不变。
// 9. 两个 Filled 的图标分别固定在左端和底端。从图标上起手同样可拖动，
// 填充分界线经过图标背面；图标不移动，不遮挡焦点，也不单独接收 Tab。
// 副作用：窗口及终端日志，不操作系统设置或剪贴板。复位：Reset；退出：关闭窗口。
// 关闭验证已记录控件均销毁并输出 DESTROY PASS；自动条件等待上限 20 秒。
package main

import (
	"flag"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/icon/svg"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/theme/modern"
	"github.com/golang-gui/goui/ui"
	"github.com/golang-gui/goui/widgets"
	wui "github.com/golang-gui/goui/widgets/ui"
)

func require(ok bool, message string) {
	if !ok {
		panic(message)
	}
}
func must(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	auto := flag.Bool("auto", false, "自动断言后退出")
	fallback := flag.Bool("fallback", false, "使用 Basic 外观")
	darkMode := flag.Bool("dark", false, "使用深色 Modern 外观")
	focus := flag.Bool("focus", false, "启动时通过 Shift+Tab 聚焦连续滑块")
	destroy := flag.Bool("destroy-on-change", false, "首次变化时销毁窗口")
	flag.Parse()
	sun, err := svg.Parse(strings.NewReader(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><circle cx="12" cy="12" r="5" fill="#000"/><path d="M12 2V4 M12 20V22 M2 12H4 M20 12H22 M5 5L6.4 6.4 M17.6 17.6L19 19 M5 19L6.4 17.6 M17.6 6.4L19 5" stroke="#000" stroke-width="2" stroke-linecap="round"/></svg>`))
	must(err)
	values := map[string]float32{"continuous": 0, "discrete": 6, "vertical": 50, "scroll-slider": .5, "filled": .6, "filled-up": .6}
	previous := make(map[string]*widgets.Slider)
	changes, ends, cancels, late := 0, 0, 0, 0
	dark, enabled := *darkMode, true
	var referenceSwitch bool
	var referenceText string
	rowClicks := 0
	var timer *gui.Timer
	var frames, stage, observedFrame int
	var focusQueued bool
	var readyBounds geometry.Rectangle
	deadline := time.Now().Add(20 * time.Second)
	var changeFrom float32
	must(ui.Run("org.golanggui.Slider", func(app ui.App) ui.RootView {
		gui.App.SetQuitOnLastWindowClosed(false)
		win := func() gui.Window { return app.FindWindow("sliders") }
		update := func() { app.RequestUpdate() }
		change := func(id string) func(float32) {
			return func(value float32) {
				values[id] = value
				changes++
				fmt.Printf("CHANGE %s %.6f\n", id, value)
				if *destroy {
					win().Destroy()
				} else {
					update()
				}
			}
		}
		ended := func(_ float32, canceled bool) {
			ends++
			if canceled {
				cancels++
			}
			update()
		}
		check := func() {
			for id, want := range values {
				s, ok := gui.FindWidget(win(), id).(*widgets.Slider)
				require(ok, "找不到 Slider: "+id)
				require(previous[id] == nil || previous[id] == s, "重建替换 Slider: "+id)
				previous[id] = s
				info := s.Snapshot()
				require(info.Role == widgets.RoleSlider && info.Range != nil && info.Range.Value == want && s.Value() == want, "值或语义错误: "+id)
				require(info.Enabled == (enabled || id == "scroll-slider"), "启用状态错误: "+id)
				filled := id == "filled" || id == "filled-up"
				require((info.Attributes[widgets.SliderInfoKey].(widgets.SliderInfo).Mode == widgets.SliderModeFilled) == filled, "模式错误: "+id)
			}
			require(cancels <= ends, "取消计数超过结束计数")
			fmt.Printf("ASSERT PASS changes=%d ends=%d cancels=%d values=%v\n", changes, ends, cancels, values)
		}
		point := func(id string, fraction float32) geometry.Point {
			b := gui.FindWidget(win(), id).Snapshot().Bounds
			return geometry.Point{X: b.X + 14 + (b.Width-28)*fraction, Y: b.Y + b.Height/2}
		}
		pointer := func(kind events.EventType, p geometry.Point, touch bool) {
			e := events.PointerEvent{EventType: kind, Position: p, Button: events.PointerButtonLeft, Buttons: events.PointerButtonLeftDown}
			if kind == events.PointerUp {
				e.Buttons = 0
			}
			if touch {
				e.PointerType = gui.PointerTypeTouch
				e.ID = 701
				e.Button = events.PointerButtonNone
				e.Buttons = 0
			}
			must(win().DispatchEvent(e))
		}
		key := func(k events.Key) {
			must(win().DispatchEvent(events.KeyEvent{EventType: events.KeyDown, Key: k}))
			must(win().DispatchEvent(events.KeyEvent{EventType: events.KeyUp, Key: k}))
		}
		after := func(gui.Painter, geometry.Rectangle) {
			frames++
			if *focus && !focusQueued {
				focusQueued = true
				app.Post(func() {
					w := win()
					w.SetFocusedWidget(gui.FindWidget(w, "discrete"))
					must(w.DispatchEvent(events.KeyEvent{EventType: events.KeyDown, Key: events.KeyTab, Modifiers: events.ModifierShift}))
					must(w.DispatchEvent(events.KeyEvent{EventType: events.KeyUp, Key: events.KeyTab, Modifiers: events.ModifierShift}))
					require(gui.FindWidget(w, "continuous").FocusVisible(), "Shift+Tab 未建立滑块焦点")
					fmt.Println("FOCUS PASS")
				})
			}
			if !*auto || timer != nil {
				return
			}
			timer = gui.App.NewTimer()
			timer.ConnectTimeout(func() {
				require(time.Now().Before(deadline), "等待布局/绘制超时")
				if frames == observedFrame {
					return
				}
				observedFrame = frames
				if s := gui.FindWidget(win(), "continuous"); s == nil || s.Rect().Width < 100 {
					return
				}
				if stage == 0 {
					bounds := gui.FindWidget(win(), "continuous").Snapshot().Bounds
					// 原生激活及重排可能晚于首次绘制；两帧几何一致且宿主获得焦点后再输入。
					if !win().Focused() || readyBounds != bounds {
						readyBounds = bounds
						must(win().RequestPaint())
						return
					}
				}
				scroll := gui.FindWidget(win(), "scroll").(*gui.ScrollView)
				switch stage {
				case 0:
					check()
					pointer(events.PointerDown, point("continuous", .5), false)
					pointer(events.PointerMove, point("continuous", .75), false)
					changeFrom = values["continuous"]
					require(math.Abs(float64(changeFrom-.5)) < .001, fmt.Sprintf("鼠标拖动值 %.6f，预期 0.5，bounds=%v，frames=%d", changeFrom, gui.FindWidget(win(), "continuous").Snapshot().Bounds, frames))
				case 1:
					require(previous["continuous"] == gui.FindWidget(win(), "continuous"), "拖动重建替换控件")
					pointer(events.PointerMove, point("continuous", 1), false)
					pointer(events.PointerUp, point("continuous", 1), false)
					require(values["continuous"] == 1 && ends == 1, "重建打断拖动")
					win().SetFocusedWidget(gui.FindWidget(win(), "discrete"))
					key(events.KeyEnd)
					key(events.KeyArrowLeft)
					require(values["discrete"] == 9, "非整除步长最大端点错误")
				case 2:
					pointer(events.PointerDown, point("continuous", .5), false)
					key(events.KeyEscape)
					pointer(events.PointerUp, point("continuous", .9), false)
					require(values["continuous"] == 0 && cancels == 1, "Escape 没有取消或恢复了旧值")
				case 3:
					p := point("scroll-slider", .5)
					pointer(events.PointerDown, p, true)
					p.Y -= 40
					pointer(events.PointerMove, p, true)
					pointer(events.PointerUp, p, true)
					require(scroll.ScrollY() > 0 && values["scroll-slider"] == .5, "Slider 阻断纵向滚动")
					scroll.SetScrollY(0)
					update()
				case 4:
					p := point("scroll-slider", .5)
					pointer(events.PointerDown, p, true)
					p.X += 40
					pointer(events.PointerMove, p, true)
					pointer(events.PointerUp, p, true)
					require(scroll.ScrollY() == 0 && values["scroll-slider"] > .5, "横向调节失败")
					win().SetFocusedWidget(gui.FindWidget(win(), "vertical"))
					key(events.KeyArrowUp)
					require(values["vertical"] == 55, "垂直方向键错误")
				case 5:
					b := gui.FindWidget(win(), "filled").Snapshot().Bounds
					p := geometry.Point{X: b.X + b.Height/2, Y: b.Y + b.Height/2}
					pointer(events.PointerDown, p, true)
					pointer(events.PointerUp, p, true)
					require(values["filled"] == .6, "填充模式轻点跳值")
					pointer(events.PointerDown, p, true)
					p.X += b.Width / 4
					pointer(events.PointerMove, p, true)
					pointer(events.PointerUp, p, true)
					require(values["filled"] == .85, "填充模式未按相对位移调值")
				case 6:
					b := gui.FindWidget(win(), "filled-up").Snapshot().Bounds
					p := geometry.Point{X: b.X + b.Width/2, Y: b.Y + b.Height - b.Width/2}
					pointer(events.PointerDown, p, false)
					p.Y -= b.Height / 4
					pointer(events.PointerMove, p, false)
					pointer(events.PointerUp, p, false)
					require(values["filled-up"] == .85, "垂直填充模式方向或行程错误")
				case 7:
					check()
					timer.Stop()
					fmt.Println("AUTO PASS")
					win().Destroy()
					return
				}
				stage++
				update()
			})
			must(timer.Start(20 * time.Millisecond))
		}
		reset := func() {
			values["continuous"], values["discrete"], values["vertical"], values["scroll-slider"] = 0, 6, 50, .5
			values["filled"], values["filled-up"] = .6, .6
			enabled = true
			update()
		}
		rows := []ui.View{ui.Label("Touch: horizontal adjusts; vertical scrolls"), wui.Slider().ID("scroll-slider").Value(values["scroll-slider"]).MinSize(0, 48).OnChange(change("scroll-slider")).OnChangeEnd(ended)}
		for i := range 16 {
			rows = append(rows, ui.Button(fmt.Sprintf("Scroll row %02d", i)).MinSize(0, 40).OnClick(func() { rowClicks++; update() }))
		}
		setting := func(label, value string, slider *wui.SliderView) ui.View {
			return ui.HBox(ui.Label(label).MinWidth(172).MaxWidth(172), slider.MinWidth(260).MaxWidth(260), ui.Label(value).MinWidth(64)).Spacing(12).CrossAlign(layout.CrossCenter)
		}
		content := ui.VBox(
			ui.Label(fmt.Sprintf("Changes %d | Ends %d | Canceled %d | Row clicks %d", changes, ends, cancels, rowClicks)),
			ui.HBox(ui.Button("Reset").OnClick(reset), ui.Button("Dark").OnClick(func() { dark = !dark; update() }), ui.Button("Disable").OnClick(func() { enabled = !enabled; update() }), ui.Button("Rebuild").OnClick(update), ui.Button("Check / F6").OnClick(check)).Spacing(8),
			ui.HBox(ui.Label("Modern controls").MinWidth(172).MaxWidth(172), ui.Button("Button"), wui.Switch("Switch").Checked(referenceSwitch).OnChange(func(value bool) { referenceSwitch = value; update() }), ui.TextInput().Placeholder("TextInput").Text(referenceText).OnText(func(value string) { referenceText = value }).MinWidth(140).MaxWidth(160)).Spacing(12).CrossAlign(layout.CrossCenter),
			setting("Continuous [-1,1]", fmt.Sprintf("%.3f", values["continuous"]), wui.Slider().ID("continuous").Range(-1, 1).Value(values["continuous"]).Enabled(enabled).OnChange(change("continuous")).OnChangeEnd(ended)),
			setting("Discrete, step 3", fmt.Sprintf("%.0f", values["discrete"]), wui.Slider().ID("discrete").TrackThickness(6).ThumbSize(22).Range(0, 10).Step(3).Value(values["discrete"]).Enabled(enabled).OnChange(change("discrete")).OnChangeEnd(ended)),
			setting("Filled, relative", fmt.Sprintf("%.0f%%", values["filled"]*100), wui.Slider().ID("filled").Mode(wui.SliderModeFilled).Icon(sun).Value(values["filled"]).Enabled(enabled).OnChange(change("filled")).OnChangeEnd(ended)),
			ui.HBox(
				ui.VBox(ui.Label(fmt.Sprintf("Vertical: %.0f", values["vertical"])), wui.Slider().ID("vertical").Range(0, 100).Step(5).Value(values["vertical"]).Enabled(enabled).Orientation(layout.DirectionVertical).MinSize(48, 180).MaxSize(48, 180).OnChange(change("vertical")).OnChangeEnd(ended)).Spacing(4),
				ui.VBox(ui.Label(fmt.Sprintf("Filled: %.0f%%", values["filled-up"]*100)), wui.Slider().ID("filled-up").Mode(wui.SliderModeFilled).Icon(sun).Value(values["filled-up"]).Enabled(enabled).Orientation(layout.DirectionVertical).MinSize(56, 180).MaxSize(56, 180).OnChange(change("filled-up")).OnChangeEnd(ended)).Spacing(4),
				ui.ScrollView(ui.VBox(rows...).Spacing(8).CrossAlign(layout.CrossStretch)).ID("scroll").Direction(ui.ScrollVertical).MinSize(420, 220).MaxSize(1000, 220).MainWeight(1),
			).Spacing(24),
			ui.Label("Drag / arrows / Home / End / PageUp / PageDown. Esc cancels. Wheel scrolls."),
		).Padding(20).Spacing(10).CrossAlign(layout.CrossStretch).Shortcuts(ui.Shortcut(ui.KeyF6).OnActivate(check))
		window := ui.Window("sliders").Title("GOUI Slider").Size(820, 660).Content(content).OnAfterPaint(after).OnDestroy(func() {
			if timer != nil {
				timer.Stop()
			}
			app.Post(func() {
				for id, s := range previous {
					require(s.Destroyed(), "未销毁 Slider: "+id)
				}
				if *destroy {
					require(late == 0, "销毁后继续通知")
				}
				fmt.Println("DESTROY PASS")
				app.Quit()
			})
		})
		if *destroy {
			window = window.OnAfterPaint(func(p gui.Painter, r geometry.Rectangle) {
				after(p, r)
				s := gui.FindWidget(win(), "continuous").(*widgets.Slider)
				if previous["continuous"] == nil {
					previous["continuous"] = s
					s.ConnectChange(func(float32) { late++ })
				}
			})
		}
		root := ui.Root().Windows(window)
		if !*fallback {
			root = root.StyleSheet(modern.Sheet(modern.Options{Dark: dark}))
		}
		return root
	}))
}
