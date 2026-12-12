package main

import (
	"fmt"
	"math"
	"runtime"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/gui/diagnostics"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/widgets"
)

func runPopoverAuto(d *demo) {
	win := d.app.FindWindow("zoom")
	capture, err := diagnostics.Start(gui.App, diagnostics.Options{})
	if err != nil {
		panic(err)
	}
	find := func(id string) gui.Widget {
		widget := d.app.FindWidget("zoom", id)
		require(widget != nil, "missing %s", id)
		return widget
	}
	click := func(target interface{ DispatchEvent(events.Event) error }, point geometry.Point) {
		for _, kind := range []events.EventType{events.PointerMove, events.PointerDown, events.PointerUp} {
			event := events.PointerEvent{EventType: kind, Position: point, Button: events.PointerButtonLeft}
			if kind == events.PointerDown {
				event.Buttons = events.PointerButtonLeftDown
			}
			if err := target.DispatchEvent(event); err != nil {
				panic(err)
			}
		}
	}
	clickOwner := func(id string) { click(win, find(id).Snapshot().Bounds.Center()) }
	key := func(target gui.PopoverTarget, value events.Key) {
		if err := target.DispatchEvent(events.KeyEvent{EventType: events.KeyDown, Key: value}); err != nil {
			panic(err)
		}
	}
	scaleOf := func(widget gui.Widget) float32 {
		if widget == nil || widget.Rect().Width <= 0 {
			return 0
		}
		return widget.Snapshot().Bounds.Width / widget.Rect().Width
	}
	closeTo := func(a, b float32) bool { return math.Abs(float64(a-b)) < .001 }
	var findText func(gui.WidgetInfo, string) (gui.WidgetInfo, bool)
	findText = func(info gui.WidgetInfo, text string) (gui.WidgetInfo, bool) {
		if info.Role == widgets.RoleOption && info.Text == text {
			return info, true
		}
		for _, child := range info.Children {
			if found, ok := findText(child, text); ok {
				return found, true
			}
		}
		return gui.WidgetInfo{}, false
	}
	var hasTooltip func(gui.WidgetInfo) bool
	hasTooltip = func(info gui.WidgetInfo) bool {
		if info.Role == gui.RoleTooltip {
			return true
		}
		for _, child := range info.Children {
			if hasTooltip(child) {
				return true
			}
		}
		return false
	}
	phase, stable := 0, 0
	var lastBounds geometry.Rectangle
	deadline := time.Now().Add(25 * time.Second)
	paint := win.ConnectAfterPaint(func(gui.Painter, geometry.Rectangle) {
		bounds := find("menu").Snapshot().Bounds
		if bounds == lastBounds && bounds.Width > 0 {
			stable++
		} else {
			lastBounds, stable = bounds, 1
		}
	})
	var popupRoot gui.Widget
	timer := gui.App.NewTimer()
	timer.ConnectTimeout(func() {
		require(time.Now().Before(deadline), "popover zoom timeout phase=%d", phase)
		popups := win.Popovers()
		switch phase {
		case 0:
			if !win.Focused() || stable < 2 {
				if err := win.RequestPaint(); err != nil {
					panic(err)
				}
				return
			}
			find("menu").(*gui.MenuButton).ConnectOpenError(func(err error) { panic(err) })
			clickOwner("menu")
			require(find("menu").(*gui.MenuButton).Opened(), "menu click missed: bounds=%v", find("menu").Snapshot().Bounds)
			phase = 1
		case 1:
			if len(popups) != 1 {
				return
			}
			require(closeTo(scaleOf(popups[0].Widget()), 1.25), "menu scale=%g", scaleOf(popups[0].Widget()))
			for _, value := range []events.Key{events.KeyHome, events.KeyArrowRight, events.KeyArrowRight} {
				key(popups[0], value)
			}
			popups = win.Popovers()
			require(len(popups) == 3, "cascade layers=%d", len(popups))
			for _, popup := range popups {
				require(closeTo(scaleOf(popup.Widget()), 1.25), "cascade multiplied scale=%g", scaleOf(popup.Widget()))
			}
			for range 3 {
				key(popups[0], events.KeyEscape)
			}
			require(len(win.Popovers()) == 0, "cascade Escape retained layers")
			clickOwner("choice")
			phase = 2
		case 2:
			if len(popups) != 1 {
				return
			}
			root := popups[0].Widget()
			require(closeTo(scaleOf(root), 1.25), "dropdown scale=%g", scaleOf(root))
			row, ok := findText(root.Snapshot(), "Option C")
			require(ok, "Option C missing")
			click(popups[0], row.Bounds.Center())
			require(find("choice").(*widgets.DropDown).Selected() == 2 && len(win.Popovers()) == 0, "dropdown selection missed input")
			clickOwner("popup-trigger")
			phase = 3
		case 3:
			if len(popups) != 1 || d.popup == nil || !d.popup.Visible() {
				return
			}
			popupRoot = popups[0].Widget()
			require(closeTo(scaleOf(popupRoot), 1.25), "editable popover scale=%g", scaleOf(popupRoot))
			modifier := events.ModifierControl
			if runtime.GOOS == "darwin" {
				modifier = events.ModifierCommand
			}
			if err := popups[0].DispatchEvent(events.KeyEvent{EventType: events.KeyDown, Key: events.KeyA, Modifiers: modifier}); err != nil {
				panic(err)
			}
			if err := popups[0].CommitText("Zoom keeps text / 保留输入"); err != nil {
				panic(err)
			}
			d.change(func(s *demoState) { s.scale = 1.5 })
			phase = 4
		case 4:
			if len(popups) != 1 || !closeTo(scaleOf(popups[0].Widget()), 1.5) {
				return
			}
			require(popups[0].Widget() == popupRoot && d.popupEditor.Text() == "Zoom keeps text / 保留输入" && d.popupEditor.Focused(), "live zoom lost editing identity/state")
			key(popups[0], events.KeyEscape)
			clickOwner("popup-policy")
			phase = 5
		case 5:
			if find("pane-zoom").(*gui.Zoom).ScalePopovers() {
				return
			}
			clickOwner("menu")
			phase = 6
		case 6:
			if len(popups) != 1 {
				return
			}
			require(closeTo(scaleOf(popups[0].Widget()), 1), "excluded zoom scale=%g", scaleOf(popups[0].Widget()))
			key(popups[0], events.KeyEscape)
			clickOwner("nested")
			phase = 7
		case 7:
			if find("nested-zoom").(*gui.Zoom).Scale() != 1.25 {
				return
			}
			clickOwner("choice")
			phase = 8
		case 8:
			if len(popups) != 1 {
				return
			}
			root := popups[0].Widget()
			require(closeTo(scaleOf(root), 1.25), "outer UI zoom lost: %g", scaleOf(root))
			require(root.Snapshot().Bounds.Width+.02 >= find("choice").Snapshot().Bounds.Width, "dropdown narrower than zoomed anchor")
			key(popups[0], events.KeyEscape)
			// 按正常Tab路径触发键盘提示，避免浮层隐藏后的原生鼠标重报
			// 覆盖模拟悬停；真实鼠标停留仍按入口说明单独检查。
			for attempts := 0; attempts < 8; attempts++ {
				if err := win.DispatchEvent(events.KeyEvent{EventType: events.KeyDown, Key: events.KeyTab, Modifiers: events.ModifierShift}); err != nil {
					panic(err)
				}
				if find("counter").Focused() {
					break
				}
			}
			require(find("counter").Focused() && find("counter").FocusVisible(), "Tab did not focus tooltip anchor")
			phase = 9
		case 9:
			if len(popups) != 1 || !hasTooltip(popups[0].Widget().Snapshot()) {
				return
			}
			require(closeTo(scaleOf(popups[0].Widget()), 1.25), "tooltip did not keep outer UI zoom")
			timer.Stop()
			paint.Disconnect()
			backend := "unknown"
			for _, root := range capture.Snapshot().Roots {
				if root.Backend != "" {
					backend = root.Backend
					break
				}
			}
			capture.Stop()
			fmt.Printf("POPOVER ZOOM PASS backend=%s menu/cascade/dropdown/editor/tooltip live-scale=125/150%% excluded=100%% outer=125%%\n", backend)
			d.app.Quit()
		}
	})
	if err := timer.Start(20 * time.Millisecond); err != nil {
		panic(err)
	}
}
