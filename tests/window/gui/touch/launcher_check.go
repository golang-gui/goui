package main

import (
	"math"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/platform/events"
)

// 功能首页的有界窗口验收；点击仍通过 Surface.DispatchEvent，不能直接调用选择回调。
func (l *touchLauncher) exercise() {
	require(time.Now().Before(l.deadline), "功能首页自动验收超时")
	if l.frames == 0 || l.backend == "" || !l.host.Focused() {
		return
	}
	if l.step >= len(touchFeatures)*2 {
		l.verified = true
		l.save()
		l.app.Quit()
		return
	}
	view := "gui"
	if l.step >= len(touchFeatures) {
		view = "ui"
	}
	feature := touchFeatures[l.step%len(touchFeatures)]
	if l.active == nil {
		settings := gui.FindWidget(l.host, "launcher-startup-settings")
		if settings == nil || settings.Rect().Height <= 0 {
			return
		}
		area := settings.Snapshot().Bounds
		for _, id := range []string{"launcher-painter", "launcher-scale", "pixel-snap", "launcher-save"} {
			control := gui.FindWidget(l.host, id)
			require(control != nil, "首页缺少启动配置："+id)
			bounds := control.Snapshot().Bounds
			require(bounds.Y >= area.Y && bounds.Y+bounds.Height <= area.Y+area.Height, "启动配置没有集中摆放："+id)
		}
		if l.settings.View != view {
			l.click("launcher-view")
			return
		}
		if l.settings.Dark != (view == "ui") {
			l.click("launcher-theme")
			return
		}
		l.phase = 0
		l.click("case-" + feature.id)
		return
	}
	if a := l.scenario; a != nil && a.host != nil && a.frames > 0 {
		page := gui.FindWidget(l.host, "page").Snapshot().Bounds
		viewport := gui.FindWidget(l.host, "scroll").Snapshot().Bounds
		require(viewport.Height >= page.Height*.7, "滚动视口没有占据主要测试高度")
		require(gui.FindWidget(l.host, "pixel-snap") == nil, "启动设置挤占了滚动测试区域")
		if feature.auto {
			if !a.finished {
				return
			}
			require(a.verified && !a.timer.Active(), "自动校验未通过或完成后仍推进计时器")
		} else if feature.fractional {
			if a.stage < 5 {
				return
			}
		} else {
			if l.phase == 0 {
				if l.click("action") {
					l.phase = 1
				}
				return
			}
			if a.count != 1 || gui.FindWidget(l.host, "status").(*gui.Label).Text() != a.statusText() {
				return
			}
		}
	} else if a := l.transform; a != nil && a.host != nil && a.frames > 0 {
		if feature.auto {
			if !a.finished {
				return
			}
			require(a.ends == 2 && a.pixelChecks == 2 && !a.timer.Active(), "双向变换及像素自动校验未结束")
		} else {
			if l.phase == 0 {
				bounds := a.area.Snapshot().Bounds
				for _, stage := range []int{0, 1, 2} {
					a.input(bounds, stage)
				}
				require(math.Abs(float64(a.scale-2)) < 0.001, "手动变换入口未接通")
				l.phase = 1
				return
			}
			if l.phase == 1 {
				if l.click("transform-reset") {
					l.phase = 2
				}
				return
			}
			require(a.scale == 1 && a.angle == 0, "Reset 未复位变换")
		}
	} else {
		return
	}
	a, transform := l.scenario, l.transform
	if !l.click("launcher-back") {
		return
	}
	// 返回动作经 UI 队列执行；下一次 Post 在其后核对旧场景已停止。
	l.app.Post(func() {
		if a != nil {
			require(a.stopped && !a.timer.Active(), "返回后旧触摸场景未停止")
		}
		if transform != nil {
			require(transform.stopped && !transform.timer.Active(), "返回后旧画布未停止")
		}
		l.step++
	})
}

func (l *touchLauncher) click(id string) bool {
	widget := gui.FindWidget(l.host, id)
	if widget == nil {
		return false
	}
	bounds := widget.Snapshot().Bounds
	if bounds.Width <= 0 || bounds.Height <= 0 {
		return false
	}
	if scroll, ok := gui.FindWidget(l.host, "launcher-scroll").(*gui.ScrollView); ok {
		viewport := scroll.Snapshot().Bounds
		if bounds.Y < viewport.Y || bounds.Y+bounds.Height > viewport.Y+viewport.Height {
			scroll.SetScrollY(scroll.ScrollY() + bounds.Y - viewport.Y - 8)
			return false
		}
	}
	point := bounds.Center()
	for _, kind := range []events.EventType{events.PointerDown, events.PointerUp} {
		must(l.host.DispatchEvent(events.PointerEvent{PointerType: gui.PointerTypeTouch, ID: 3101, EventType: kind, Position: geometry.Point{X: point.X, Y: point.Y}}))
	}
	return true
}
