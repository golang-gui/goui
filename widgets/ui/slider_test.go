package ui

import (
	"testing"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/widgets"
)

func TestSliderReconcile(t *testing.T) {
	ctx := new(tabContext)
	first, latest, ends := 0, 0, 0
	v := Slider().Range(-10, 10).Value(3).Step(2).PageStep(4).Orientation(layout.DirectionVertical).OnChange(func(float32) { first++ })
	s := v.Mount(ctx).(*widgets.Slider)
	v.Update(ctx, s)
	if s.Min() != -10 || s.Max() != 10 || s.Value() != 4 || s.Step() != 2 || s.PageStep() != 4 || s.Orientation() != layout.DirectionVertical || first != 0 {
		t.Fatal("初始声明错误")
	}
	for i := 0; i < 4; i++ {
		v = Slider().Value(.5).OnChange(func(float32) { latest++ }).OnChangeEnd(func(_ float32, canceled bool) {
			if canceled {
				t.Fatal("相同声明打断交互")
			}
			ends++
		})
		v.Update(ctx, s)
	}
	if s.Min() != 0 || s.Max() != 1 || s.Step() != 0 || s.PageStep() != 0 || s.Orientation() != layout.DirectionHorizontal || s.Value() != .5 {
		t.Fatal("默认值未恢复")
	}
	s.Arrange(geometry.Rect(0, 0, 128, 48))
	h := &checkInputHost{widget: s}
	d := new(gui.EventDispatcher)
	pointer := func(kind events.EventType, x float32) {
		t.Helper()
		buttons := events.PointerButtonLeftDown
		if kind == events.PointerUp {
			buttons = 0
		}
		if err := d.DispatchEvent(h, events.PointerEvent{EventType: kind, Position: geometry.Point{X: x, Y: 24}, Button: events.PointerButtonLeft, Buttons: buttons}); err != nil {
			t.Fatal(err)
		}
	}
	pointer(events.PointerDown, 64)
	pointer(events.PointerMove, 74)
	v.Value(s.Value())
	v.Update(ctx, s)
	pointer(events.PointerMove, 84)
	pointer(events.PointerUp, 84)
	if first != 0 || latest != 2 || ends != 1 || s.Value() != .7 {
		t.Fatal("重建中断拖动或保留旧连接", first, latest, ends, s.Value())
	}
	v.Unmount(ctx, s)
	pointer(events.PointerDown, 12)
	pointer(events.PointerUp, 12)
	if latest != 2 || ends != 1 || s.Value() != 0 || s.Destroyed() {
		t.Fatal("卸载未断开连接或夺走控件所有权")
	}
}
