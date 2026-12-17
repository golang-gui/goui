// Popover 的原生与窗口内呈现验证，不依赖 DevServer。
// 环境：桌面窗口系统或 Android/iOS 宿主；记录实际后端、缩放和窗口管理器。
// 启动：go run ./tests/window/gui/popover；-auto 通过正常 DispatchEvent 验证后退出。
// -host-presentation auto|native|overlay 设置宿主默认偏好；
// -presentation auto|overlay|native 选择自动验证的面板偏好；-scale 1.25 验证关联缩放。
// -move 仅用于桌面。选好 -presentation 后启动，点击 Keep open，再拖动系统标题栏。
// 面板应一直贴着按钮下方，宿主移动计数增加；点击标题栏但不移动时，Windows/macOS
// 原生装饰按下计数增加。X11 窗口管理器独占标题栏时无按下通知。分别打开顶层菜单、
// 下拉框再拖动，它们应关闭，常驻面板保留。关闭窗口复位。-move -auto 通过真实
// Window.SetPosition 移动本窗口，限时检查通知、菜单和下拉关闭；手动核对实际画面。
// -bare 使用默认无装饰表面。面板控件之间的留白应露出底层，菜单与下拉仍有独立外观。
// 初始：Auto/Overlay/Native 面板按钮、顶层菜单和 DropDown，面板内也有菜单、下拉和输入框。
// 操作与预期：
//  1. 先打开顶层菜单、下拉与 Auto 面板：桌面宿主 Auto/Native 使用原生 Popup，
//     Overlay 宿主全部在客户区内呈现；悬停打开按钮可检查 Tooltip 的同一默认偏好。
//     再打开 Overlay：内容完整，圆角和阴影不清空背景；菜单及下拉继续在窗口内打开。
//  2. 点击面板按钮只增加面板计数；展开级联菜单，触摸选择和滚动不触发鼠标悬停切换。
//  3. 菜单/下拉按 Escape 关闭后，父面板仍保持模态；点面板外关闭，不触发背景按钮。
//  4. 重复打开/关闭、移动并缩放窗口、把窗口靠近屏幕边缘：浮层不超出可用区域。
//  5. 桌面打开 Native：内容与 Overlay 一致，独立原生承载不抢 owner 焦点；
//     移动端 Native 能力不可用时降级为 Overlay。切换承载通过重新打开，不在显示中切换。
//     鼠标移到 TextInput 应为 I-beam；拖选越过面板边缘时保持，释放后恢复悬停形状。
//     右键输入框：Select All 应全选，Delete 应清空，Ctrl/Cmd+Z 应恢复；父面板和焦点保持。
//     关闭重开后再次检查。Direct2D 透明表面的灰度 AA 可与不透明 owner 的 ClearType 不同。
//  6. 面板显示时隐藏或销毁宿主：无残留浮层；移动端后台恢复后可重新打开。
//  7. 分别展开面板下拉框和输入框右键菜单，点击 Panel action：第一次只关闭子层，
//     第二次才增加计数。再次展开下拉框后切换到其他应用，父子浮层都应消失。
//
// 自动预期：布局完成再推进；顶层菜单/下拉、级联动作、编辑菜单全选/删除/撤销、Escape、外部关闭、重开和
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

const panelText = "Logical focus stays inside this Root"

type scenario struct {
	app                                       gui.Application
	host                                      gui.Surface
	popup                                     gui.Popover
	anchor, action, menu                      *gui.Button
	menuButton, defaultMenu                   *gui.MenuButton
	drop, defaultDrop                         *widgets.DropDown
	status                                    *gui.Label
	input                                     *gui.TextInput
	count, background, frames, step           int
	auto, bare, move                          bool
	moveAnchor                                *gui.Button
	moves, presses                            int
	timer                                     *gui.Timer
	deadline                                  time.Time
	old                                       gui.PopoverTarget
	body                                      gui.Widget
	presentation, requested, hostPresentation gui.PopoverPresentation
	scale                                     float32
}

func main() {
	auto := flag.Bool("auto", false, "自动派发普通输入并退出")
	move := flag.Bool("move", false, "验证桌面窗口移动和原生标题栏按下")
	bare := flag.Bool("bare", false, "使用无装饰的透明表面")
	presentation := flag.String("presentation", "auto", "自动验证的面板偏好：auto、overlay 或 native")
	hostPresentation := flag.String("host-presentation", "auto", "宿主默认偏好：auto、overlay 或 native")
	scale := flag.Float64("scale", 1, "锚点及关联浮层缩放倍率")
	flag.Parse()
	mode, hostMode := parsePresentation(*presentation), parsePresentation(*hostPresentation)
	if !(float32(*scale) > 0) || math.IsInf(float64(float32(*scale)), 0) {
		log.Fatal("scale 必须是有限正数")
	}
	app, err := gui.NewApplication("org.golanggui.PopoverPresentations")
	must(err)
	s := &scenario{app: app, auto: *auto, move: *move, bare: *bare, deadline: time.Now().Add(15 * time.Second), requested: mode, hostPresentation: hostMode, scale: float32(*scale)}
	app.SetStyleSheet(modern.Sheet(modern.Options{}))
	app.ConnectActivate(func() {
		if s.host != nil {
			return
		}
		if runtime.GOOS == "android" || runtime.GOOS == "ios" {
			s.host, err = app.NewSurface(&gui.SurfaceOptions{PopoverPresentation: hostMode})
		} else {
			s.host, err = app.NewWindow(&gui.WindowOptions{Size: geometry.Size{Width: 760, Height: 650}, PopoverPresentation: hostMode})
		}
		must(err)
		if s.move {
			_, desktop := s.host.(gui.Window)
			require(desktop, "-move 需要桌面窗口")
		}
		s.build()
		s.host.ConnectAfterPaint(func(gui.Painter, geometry.Rectangle) { s.frames++ })
		if w, ok := s.host.(gui.Window); ok {
			must(w.SetTitle("GOUI Popover | Host " + *hostPresentation))
			must(w.Show())
		}
		if s.auto {
			s.timer = app.NewTimer()
			if s.move {
				s.verifyMoves(s.host.(gui.Window))
			} else {
				s.timer.ConnectTimeout(s.tick)
			}
			must(s.timer.Start(20 * time.Millisecond))
		}
	})
	must(app.Run())
	if s.auto && s.step != 20 {
		log.Fatalf("窗口在验证完成前退出，step=%d", s.step)
	}
}

func parsePresentation(value string) gui.PopoverPresentation {
	switch value {
	case "auto":
		return gui.PopoverPresentationAuto
	case "native":
		return gui.PopoverPresentationNative
	case "overlay":
		return gui.PopoverPresentationOverlay
	default:
		log.Fatal("presentation 必须是 auto、overlay 或 native")
	}
	return gui.PopoverPresentationAuto
}

// 仅用于自动输入的目标选择；承载选择由 GUI 完成，不由用例修改。
func (s *scenario) expectedPresentation(mode gui.PopoverPresentation) gui.PopoverPresentation {
	if mode == gui.PopoverPresentationAuto {
		mode = s.hostPresentation
	}
	if runtime.GOOS == "android" || runtime.GOOS == "ios" {
		return gui.PopoverPresentationOverlay
	}
	if mode == gui.PopoverPresentationAuto {
		return gui.PopoverPresentationNative
	}
	return mode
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
	s.anchor = button("Open Auto (host default)", func() { s.open(gui.PopoverPresentationAuto) })
	s.anchor.SetTooltip("Auto popovers and shared controls use this host's default preference.")
	root.AddChild(s.anchor)
	root.AddChild(button("Open Overlay", func() { s.open(gui.PopoverPresentationOverlay) }))
	root.AddChild(button("Open Native", func() { s.open(gui.PopoverPresentationNative) }))
	shared := gui.NewLinearBox(layout.DirectionHorizontal)
	shared.SetSpacing(12)
	s.defaultMenu = gui.NewMenuButton()
	s.defaultMenu.SetFocusOnPointer(true)
	s.defaultMenu.SetChild(gui.NewLabel("Host default menu"))
	s.defaultMenu.SetMenu(gui.NewSliceListModel([]*gui.MenuItem{gui.NewMenuItem("Default action", func() { s.count++; s.update() })}))
	s.defaultMenu.ConnectOpenError(func(err error) { log.Fatal(err) })
	shared.AddChild(s.defaultMenu)
	s.defaultDrop = widgets.NewDropDown()
	s.defaultDrop.SetModel(gui.NewSliceListModel([]widgets.DropDownItem{{Text: "Host first"}, {Text: "Host second"}, {Text: "Host third"}}))
	s.defaultDrop.SetSelected(0)
	s.defaultDrop.ConnectOpenError(func(err error) { log.Fatal(err) })
	shared.AddChild(s.defaultDrop)
	root.AddChild(shared)
	root.AddChild(button("Background action", func() { s.background++; s.update() }))
	root.AddChild(gui.NewLabel("Outside presses dismiss the modal panel without clicking the background."))
	root.AddChild(s.status)
	if s.move {
		s.moveAnchor = button("Keep open", s.openMovePanel)
		root.AddChild(s.moveAnchor)
	}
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
	if !s.bare {
		p.SetStyleName("menu")
	}
	p.SetModal(true)
	p.SetAutoAdjust(true)
	p.SetPlacement(gui.PopoverPlacementBottom)
	p.SetOffset(geometry.Point{Y: 8})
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
	s.input = gui.NewTextInput()
	s.input.SetText(panelText)
	body.AddChild(s.input)
	body.AddChild(button("Close panel", p.Hide))
	p.SetWidget(body)
	p.ConnectOutsidePress(func(events.PointerEvent) { p.Hide() })
	p.ConnectOwnerFocus(func(focused bool) {
		if !focused {
			p.Hide()
		}
	})
	popupKeys := gui.NewKeyEventController()
	popupKeys.SetPhase(gui.PhaseBubble)
	popupKeys.ConnectKeyDown(func(ctx gui.EventContext, e events.KeyEvent) {
		if e.Key == events.KeyEscape && (e.Handled == nil || !*e.Handled) {
			e.PreventDefault()
			ctx.StopPropagation()
			p.Hide()
		}
	})
	p.Widget().AddEventController(popupKeys)
	s.popup, s.body = p, body
	if err := p.Show(); err != nil {
		if s.auto {
			log.Fatal(err)
		}
		s.status.SetText(err.Error())
		return
	}
	s.presentation = s.expectedPresentation(mode)
	s.update()
}
func (s *scenario) update() {
	s.status.SetText(fmt.Sprintf("Panel actions: %d | Background actions: %d", s.count, s.background))
}
func (s *scenario) point(widget gui.Widget) geometry.Point {
	origin := s.anchor.Snapshot().Bounds.LeftBottom()
	offset := s.popup.Offset()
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
	s.key(events.KeyEscape, 0)
}
func (s *scenario) key(key events.Key, modifiers events.Modifiers) {
	must(s.host.DispatchEvent(events.KeyEvent{EventType: events.KeyDown, Key: key, Modifiers: modifiers}))
}

func (s *scenario) tick() {
	require(time.Now().Before(s.deadline), fmt.Sprintf("等待布局/状态超时：step=%d frames=%d focused=%t menu=%t popovers=%d menuBounds=%v", s.step, s.frames, s.host.Focused(), s.defaultMenu.Opened(), len(s.host.Popovers()), s.defaultMenu.Snapshot().Bounds))
	if s.frames == 0 {
		return
	}
	if s.step == 0 && !s.host.Focused() {
		return
	}
	// 等待共享控件到达显式指定的宿主留白，再使用快照坐标派发输入。
	if s.step == 0 && math.Abs(float64(s.defaultMenu.Snapshot().Bounds.X-24*s.scale)) > .001 {
		return
	}
	switch s.step {
	case 0:
		point := s.defaultMenu.Snapshot().Bounds.Center()
		s.tap(point)
		require(s.defaultMenu.Opened(), fmt.Sprintf("顶层菜单触摸未打开：point=%v bounds=%v focused=%t frames=%d", point, s.defaultMenu.Snapshot().Bounds, s.host.Focused(), s.frames))
	case 1:
		if !s.defaultMenu.Opened() || len(s.host.Popovers()) != 1 {
			return
		}
		s.escape()
		require(!s.defaultMenu.Opened(), "顶层菜单 Escape 未关闭")
		s.tap(s.defaultDrop.Snapshot().Bounds.Center())
	case 2:
		if !s.defaultDrop.Opened() || len(s.host.Popovers()) != 1 {
			return
		}
		for _, key := range []events.Key{events.KeyArrowDown, events.KeyEnter} {
			must(s.host.DispatchEvent(events.KeyEvent{EventType: events.KeyDown, Key: key}))
		}
	case 3:
		require(!s.defaultDrop.Opened() && s.defaultDrop.Selected() == 1 && len(s.host.Popovers()) == 0, "顶层下拉确认错误")
		s.open(s.requested)
	case 4:
		if s.body.Rect().Width <= 0 || s.action.Rect().Height <= 0 {
			return
		}
		bounds := s.body.Snapshot().Bounds
		if s.bare {
			require(s.popup.Transparent() && s.popup.StyleName() == "" && bounds.Pos == (geometry.Point{}), "显式透明的空样式表面不应有装饰占位")
		}
		require(math.Abs(float64(bounds.Width/s.body.Rect().Width-s.scale)) < .001, "浮层内容倍率与锚点不一致")
		s.tapWidget(s.action)
		require(s.count == 1 && s.background == 0, "面板触摸未独立路由")
		s.old = s.host.Popovers()[0]
		s.tapWidget(s.menuButton)
	case 5:
		if len(s.host.Popovers()) != 2 {
			return
		}
		require(s.menuButton.Opened(), "菜单未展开")
		for _, key := range []events.Key{events.KeyArrowDown, events.KeyArrowDown, events.KeyArrowRight} {
			must(s.host.DispatchEvent(events.KeyEvent{EventType: events.KeyDown, Key: key}))
		}
	case 6:
		if len(s.host.Popovers()) != 3 {
			return
		}
		s.escape()
	case 7:
		require(s.menuButton.Opened() && len(s.host.Popovers()) == 2, "Escape 未逐层返回父菜单")
		s.escape()
	case 8:
		require(!s.menuButton.Opened() && s.popup.Visible(), "Escape 关闭了错误的层")
		s.tapWidget(s.menuButton)
		for _, key := range []events.Key{events.KeyHome, events.KeyArrowDown, events.KeyArrowRight, events.KeyHome, events.KeyEnter} {
			s.key(key, 0)
		}
		require(s.count == 2 && !s.menuButton.Opened() && s.popup.Visible() && len(s.host.Popovers()) == 1, "级联菜单动作未执行或破坏父层")
		s.tapWidget(s.drop)
	case 9:
		if !s.drop.Opened() || len(s.host.Popovers()) != 2 {
			return
		}
		s.escape()
	case 10:
		require(!s.drop.Opened() && s.popup.Visible(), "下拉关闭破坏父层")
		s.tapWidget(s.input)
		s.key(events.KeyHome, 0)
		s.key(events.KeyF10, events.ModifierShift)
	case 11:
		if len(s.host.Popovers()) != 2 {
			return
		}
		s.key(events.KeyEnd, 0)
		s.key(events.KeyEnter, 0)
	case 12:
		require(s.input.Selection() == (gui.TextSelection{Anchor: 0, Caret: len(panelText)}) && s.input.Focused() && s.popup.Visible() && len(s.host.Popovers()) == 1, "编辑菜单 Select All 未执行或丢失父层焦点")
		s.key(events.KeyF10, events.ModifierShift)
	case 13:
		if len(s.host.Popovers()) != 2 {
			return
		}
		for _, key := range []events.Key{events.KeyEnd, events.KeyArrowUp, events.KeyEnter} {
			s.key(key, 0)
		}
	case 14:
		require(s.input.Text() == "" && s.input.Selection() == (gui.TextSelection{}) && s.input.Focused() && s.popup.Visible() && len(s.host.Popovers()) == 1, "编辑菜单 Delete 未执行或丢失父层焦点")
		primary, _ := gui.ModPrimary.Resolve()
		s.key(events.KeyZ, primary)
	case 15:
		require(s.input.Text() == panelText && s.input.Selection() == (gui.TextSelection{Anchor: 0, Caret: len(panelText)}) && s.input.Focused(), "菜单删除未保持原子撤销或编辑焦点")
		s.tap(geometry.Point{X: 700, Y: 600})
		require(!s.popup.Visible() && s.background == 0 && !s.old.Visible(), "外部关闭穿透或旧目标仍有效")
		s.open(s.requested)
	case 16:
		if s.body.Rect().Width <= 0 {
			return
		}
		require(s.popup.Visible() && len(s.host.Popovers()) == 1, "重开丢失呈现")
		s.tapWidget(s.drop)
	case 17:
		if !s.drop.Opened() || len(s.host.Popovers()) != 2 {
			return
		}
		s.tapWidget(s.action)
		require(!s.drop.Opened() && s.popup.Visible() && s.count == 2, "点击父面板未仅关闭下拉框")
		s.tapWidget(s.input)
		s.key(events.KeyF10, events.ModifierShift)
	case 18:
		if len(s.host.Popovers()) != 2 {
			return
		}
		s.tapWidget(s.action)
		require(s.popup.Visible() && len(s.host.Popovers()) == 1 && s.count == 2, "编辑菜单外部点击穿透父面板")
		s.tapWidget(s.action)
		require(s.count == 3, "子菜单关闭后父面板输入没有恢复")
		s.tapWidget(s.drop)
	case 19:
		if !s.drop.Opened() || len(s.host.Popovers()) != 2 {
			return
		}
		must(s.host.DispatchEvent(events.FocusEvent{Focused: false}))
		require(!s.popup.Visible() && !s.drop.Opened() && len(s.host.Popovers()) == 0, "失焦后嵌套面板残留")
		s.timer.Stop()
		log.Printf("POPOVER PRESENTATION PASS bare=%v host=%v requested=%v expected=%v scale=%g frames=%d panel=%d background=%d context=SelectAll,Delete,Undo", s.bare, s.hostPresentation, s.requested, s.presentation, s.scale, s.frames, s.count, s.background)
		s.app.Quit()
	}
	s.step++
}
