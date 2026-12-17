package main

import (
	"fmt"
	"log"
	"math"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/platform/events"
)

// 固定宿主局部原点，窗口本身移动时仍需跟随。保留面板以便观察原生标题栏事件。
func (s *scenario) openMovePanel() {
	if s.popup != nil {
		s.popup.Destroy()
	}
	p := gui.NewPopover(s.moveAnchor, &gui.PopoverOptions{Presentation: s.requested})
	p.SetFollowAnchor(false)
	p.SetStyleName("popover")
	p.SetWidget(gui.NewLabel("Owner-relative position"))
	p.SetPlacement(gui.PopoverPlacementBottom)
	p.SetAutoAdjust(true)
	update := func() {
		s.status.SetText(fmt.Sprintf("Moves %d / outside presses %d", s.moves, s.presses))
	}
	p.ConnectOutsidePress(func(e events.PointerEvent) {
		s.presses++
		log.Printf("OUTSIDE %v", e.Position)
		update()
	})
	p.ConnectOwnerMove(func() {
		s.moves++
		update()
	})
	s.popup = p
	must(p.Show())
	update()
}

func (s *scenario) verifyMoves(w gui.Window) {
	var from geometry.Point
	var before int
	s.timer.ConnectTimeout(func() {
		require(time.Now().Before(s.deadline), fmt.Sprintf("宿主移动超时 step=%d moves=%d", s.step, s.moves))
		if s.frames == 0 || !w.Focused() || s.moveAnchor.Rect().Width <= 0 {
			return
		}
		if s.step == 0 {
			s.tap(s.moveAnchor.Snapshot().Bounds.Center())
			require(s.popup != nil && s.popup.Visible(), "面板没有打开")
		} else {
			now, err := w.Position(nil)
			must(err)
			if s.moves == before || now == from {
				return
			}
			require(s.popup.Visible() && len(w.Popovers()) == 1, "移动后应只保留常驻面板")
			require(!s.defaultMenu.Opened() && !s.defaultDrop.Opened(), "临时菜单仍然打开")
			if s.step == 2 {
				s.timer.Stop()
				log.Printf("OWNER MOVE PASS moves=%d requested=%v", s.moves, s.requested)
				s.step = 20
				s.app.Quit()
				return
			}
		}
		if s.step == 0 {
			s.tap(s.defaultMenu.Snapshot().Bounds.Center())
			require(s.defaultMenu.Opened(), "菜单没有打开")
		} else {
			s.tap(s.defaultDrop.Snapshot().Bounds.Center())
			require(s.defaultDrop.Opened(), "下拉框没有打开")
		}
		var err error
		from, err = w.Position(nil)
		must(err)
		before = s.moves
		next := geometry.Point{X: 60, Y: 90}
		if math.Abs(float64(from.X-next.X)) < 30 {
			next.X += 80
		}
		s.step++
		must(w.SetPosition(nil, next))
	})
}
