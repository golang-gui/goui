// Popover 的原生与窗口内呈现验证，不依赖 DevServer。
// 环境：桌面窗口系统或 Android/iOS 宿主；记录实际后端、缩放和窗口管理器。
// 启动：go run ./tests/window/gui/popover；-auto 通过正常 DispatchEvent 验证后退出。
// -presentation overlay|native 选择自动模式；-scale 1.25 缩放锚点并验证关联浮层。
// 初始：两种呈现的打开按钮、背景点击计数，窗口内面板含菜单、DropDown、输入框。
// 操作与预期：
//  1. 打开 Overlay：内容完整，圆角和阴影不清空背景；菜单及下拉继续在窗口内打开。
//  2. 点击面板按钮只增加面板计数；展开级联菜单，触摸选择和滚动不触发鼠标悬停切换。
//  3. 菜单/下拉按 Escape 关闭后，父面板仍保持模态；点面板外关闭，不触发背景按钮。
//  4. 重复打开/关闭、移动并缩放窗口、把窗口靠近屏幕边缘：浮层不超出可用区域。
//  5. 桌面打开 Native：内容与 Overlay 一致，独立原生承载不抢 owner 焦点；
//     移动端 Native 返回真实不支持错误。切换承载通过重新打开，不在显示中切换。
//     鼠标移到 TextInput 应为 I-beam；拖选越过面板边缘时保持，释放后恢复悬停形状。
//     关闭重开后再次检查。Direct2D 透明表面的灰度 AA 可与不透明 owner 的 ClearType 不同。
//  6. 面板显示时隐藏或销毁宿主：无残留浮层；移动端后台恢复后可重新打开。
//
// 自动预期：布局完成再推进；内部点击、嵌套菜单、下拉、Escape、外部关闭、重开和
// 旧 PopoverTarget 失效均有断言；15 秒超时退出失败。PASS 后退出。
// 副作用：只创建本程序宿主及原生 Popup，不改系统配置或外部文件。
// 复位：重新启动。退出：关闭窗口；移动端由系统管理宿主生命周期。
package main

import (
	"flag"
	"fmt"
	"log"
	"math"
	"runtime"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/theme/modern"
	"github.com/golang-gui/goui/widgets"
)

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
func require(ok bool, message string) {
	if !ok {
		log.Fatal("FAIL ", message)
	}
}

type scenario struct {
	app                             gui.Application
	host                            gui.Surface
	popup                           gui.Popover
	anchor, action, menu            *gui.Button
	menuButton                      *gui.MenuButton
	drop                            *widgets.DropDown
	status                          *gui.Label
	count, background, frames, step int
	auto                            bool
	timer                           *gui.Timer
	deadline                        time.Time
	old                             gui.PopoverTarget
	body                            gui.Widget
	presentation                    gui.PopoverPresentation
	scale                           float32
}

func main() {
	auto := flag.Bool("auto", false, "自动派发普通输入并退出")
	presentation := flag.String("presentation", "overlay", "自动验证的承载：overlay 或 native")
	scale := flag.Float64("scale", 1, "锚点及关联浮层缩放倍率")
	flag.Parse()
	mode := gui.PopoverPresentationOverlay
	if *presentation == "native" {
		mode = gui.PopoverPresentationNative
	} else if *presentation != "overlay" {
		log.Fatal("presentation 必须是 overlay 或 native")
	}
	if !(float32(*scale) > 0) || math.IsInf(float64(float32(*scale)), 0) {
		log.Fatal("scale 必须是有限正数")
	}
	app, err := gui.NewApplication("org.golanggui.PopoverPresentations")
	must(err)
	s := &scenario{app: app, auto: *auto, deadline: time.Now().Add(15 * time.Second), presentation: mode, scale: float32(*scale)}
	app.SetStyleSheet(modern.Sheet(modern.Options{}))
	app.ConnectActivate(func() {
		if s.host != nil {
			return
		}
		if runtime.GOOS == "android" || runtime.GOOS == "ios" {
			s.host, err = app.NewSurface(nil)
		} else {
			s.host, err = app.NewWindow(&gui.WindowOptions{Size: geometry.Size{Width: 760, Height: 650}})
		}
		must(err)
		s.build()
		s.host.ConnectAfterPaint(func(gui.Painter, geometry.Rectangle) { s.frames++ })
		if w, ok := s.host.(gui.Window); ok {
			must(w.SetTitle("GOUI Popover | Native and Overlay"))
			must(w.Show())
		}
		if s.auto {
			s.timer = app.NewTimer()
			s.timer.ConnectTimeout(s.tick)
			must(s.timer.Start(20 * time.Millisecond))
		}
	})
	must(app.Run())
}

func button(text string, fn func()) *gui.Button {
	b := gui.NewButton()
	b.SetChild(gui.NewLabel(text))
	b.ConnectClicked(fn)
	return b
}
func (s *scenario) build() {
	root := gui.NewLinearBox(layout.DirectionVertical)
	root.SetPadding(geometry.UniformInsets(24))
	root.SetSpacing(16)
	root.SetCrossAlign(layout.CrossStart)
	root.AddChild(gui.NewLabel("Popover presentations: shared behavior, different backing"))
	s.status = gui.NewLabel("Open a panel; its menus and lists use the same presentation.")
	s.anchor = button("Open Overlay", func() { s.open(gui.PopoverPresentationOverlay) })
	root.AddChild(s.anchor)
	root.AddChild(button("Open Native", func() { s.open(gui.PopoverPresentationNative) }))
	root.AddChild(button("Background action", func() { s.background++; s.update() }))
	root.AddChild(gui.NewLabel("Outside presses dismiss the modal panel without clicking the background."))
	root.AddChild(s.status)
	scroll := gui.NewScrollView()
	rows := gui.NewLinearBox(layout.DirectionVertical)
	rows.SetSpacing(8)
	for i := 0; i < 30; i++ {
		rows.AddChild(gui.NewLabel(fmt.Sprintf("Background row %02d — check that closing restores this content.", i+1)))
	}
	scroll.SetChild(rows)
	scroll.SetMainWeight(1)
	root.AddChild(scroll)
	zoom := gui.NewZoom()
	zoom.SetScale(s.scale)
	zoom.SetChild(root)
	s.host.SetWidget(zoom)
}
func (s *scenario) open(mode gui.PopoverPresentation) {
	if s.popup != nil {
		s.popup.Destroy()
	}
	p := gui.NewPopover(s.anchor, &gui.PopoverOptions{Transparent: true, Presentation: mode})
	p.SetStyleName("menu")
	p.SetModal(true)
	p.SetAutoDismiss(true)
	p.SetPosition(geometry.Point{Y: s.anchor.Rect().Height + 8})
	body := gui.NewLinearBox(layout.DirectionVertical)
	body.SetPadding(geometry.UniformInsets(16))
	body.SetSpacing(10)
	body.SetCrossAlign(layout.CrossStretch)
	body.SetMinSize(geometry.Size{Width: 300})
	body.AddChild(gui.NewLabel("Independent Popover Root"))
	s.action = button("Panel action", func() { s.count++; s.update() })
	body.AddChild(s.action)
	s.menuButton = gui.NewMenuButton()
	s.menuButton.SetChild(gui.NewLabel("Nested menu"))
	s.menuButton.SetFocusOnPointer(true)
	branch := gui.NewMenuItem("More actions", nil)
	branch.SetSubmenu(gui.NewSliceListModel([]*gui.MenuItem{gui.NewMenuItem("Nested leaf", func() { s.count++; s.update() })}))
	s.menuButton.SetMenu(gui.NewSliceListModel([]*gui.MenuItem{gui.NewMenuItem("Action", func() { s.count++; s.update() }), branch}))
	s.menuButton.ConnectOpenError(func(err error) { log.Fatal(err) })
	body.AddChild(s.menuButton)
	s.drop = widgets.NewDropDown()
	s.drop.SetModel(gui.NewSliceListModel([]widgets.DropDownItem{{Text: "First"}, {Text: "Second"}, {Text: "Third"}, {Text: "Fourth"}, {Text: "Fifth"}, {Text: "Sixth"}}))
	s.drop.SetSelected(0)
	s.drop.ConnectOpenError(func(err error) { log.Fatal(err) })
	body.AddChild(s.drop)
	input := gui.NewTextInput()
	input.SetText("Logical focus stays inside this Root")
	body.AddChild(input)
	body.AddChild(button("Close panel", p.Hide))
	p.SetWidget(body)
	p.ConnectDismissRequest(p.Hide)
	s.popup, s.body = p, body
	if err := p.Show(); err != nil {
		if s.auto {
			log.Fatal(err)
		}
		s.status.SetText(err.Error())
		return
	}
	s.presentation = mode
	s.update()
}
func (s *scenario) update() {
	s.status.SetText(fmt.Sprintf("Panel actions: %d | Background actions: %d", s.count, s.background))
}
func (s *scenario) point(widget gui.Widget) geometry.Point {
	origin := s.anchor.Snapshot().Bounds.Pos
	offset := s.popup.Position()
	local := widget.Snapshot().Bounds.Center()
	body := s.body.Snapshot().Bounds.Pos
	return geometry.Point{X: origin.X + offset.X*s.scale + local.X - body.X, Y: origin.Y + offset.Y*s.scale + local.Y - body.Y}
}
func (s *scenario) tap(point geometry.Point) {
	s.tapTarget(s.host, point)
}
func (s *scenario) tapWidget(widget gui.Widget) {
	if s.presentation == gui.PopoverPresentationNative {
		s.tapTarget(s.popup, widget.Snapshot().Bounds.Center())
		return
	}
	s.tap(s.point(widget))
}
func (s *scenario) tapTarget(target interface{ DispatchEvent(events.Event) error }, point geometry.Point) {
	for _, kind := range []events.EventType{events.PointerDown, events.PointerUp} {
		must(target.DispatchEvent(events.PointerFrameEvent{Points: []events.PointerEvent{{PointerType: events.PointerTypeTouch, ID: 91, EventType: kind, Position: point}}}))
	}
}
func (s *scenario) escape() {
	must(s.host.DispatchEvent(events.KeyEvent{EventType: events.KeyDown, Key: events.KeyEscape}))
}
func (s *scenario) tick() {
	require(time.Now().Before(s.deadline), fmt.Sprintf("等待布局/状态超时：step=%d frames=%d", s.step, s.frames))
	if s.frames == 0 {
		return
	}
	switch s.step {
	case 0:
		s.open(s.presentation)
	case 1:
		if s.body.Rect().Width <= 0 || s.action.Rect().Height <= 0 {
			return
		}
		bounds := s.body.Snapshot().Bounds
		require(math.Abs(float64(bounds.Width/s.body.Rect().Width-s.scale)) < .001, "浮层内容倍率与锚点不一致")
		s.tapWidget(s.action)
		require(s.count == 1 && s.background == 0, "面板触摸未独立路由")
		s.old = s.host.Popovers()[0]
		s.tapWidget(s.menuButton)
	case 2:
		if len(s.host.Popovers()) != 2 {
			return
		}
		require(s.menuButton.Opened(), "菜单未展开")
		for _, key := range []events.Key{events.KeyArrowDown, events.KeyArrowDown, events.KeyArrowRight} {
			must(s.host.DispatchEvent(events.KeyEvent{EventType: events.KeyDown, Key: key}))
		}
	case 3:
		if len(s.host.Popovers()) != 3 {
			return
		}
		s.escape()
	case 4:
		require(s.menuButton.Opened() && len(s.host.Popovers()) == 2, "Escape 未逐层返回父菜单")
		s.escape()
	case 5:
		require(!s.menuButton.Opened() && s.popup.Visible(), "Escape 关闭了错误的层")
		s.tapWidget(s.drop)
	case 6:
		if !s.drop.Opened() || len(s.host.Popovers()) != 2 {
			return
		}
		s.escape()
	case 7:
		require(!s.drop.Opened() && s.popup.Visible(), "下拉关闭破坏父层")
		s.tap(geometry.Point{X: 700, Y: 600})
		require(!s.popup.Visible() && s.background == 0 && !s.old.Visible(), "外部关闭穿透或旧目标仍有效")
		s.open(s.presentation)
	case 8:
		if s.body.Rect().Width <= 0 {
			return
		}
		require(s.popup.Visible() && len(s.host.Popovers()) == 1, "重开丢失呈现")
		s.popup.Hide()
		s.timer.Stop()
		log.Printf("POPOVER PRESENTATION PASS mode=%v scale=%g frames=%d panel=%d background=%d", s.presentation, s.scale, s.frames, s.count, s.background)
		s.app.Quit()
	}
	s.step++
}
