package ui

import (
	"image"
	"testing"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/widgets"
)

func TestSliderSizeAndIconReconcile(t *testing.T) {
	ctx := new(tabContext)
	v := Slider().TrackThickness(7).ThumbSize(26)
	s := v.Mount(ctx).(*widgets.Slider)
	v.Update(ctx, s)
	if s.TrackThickness() != 7 || s.ThumbSize() != 26 {
		t.Fatal("未应用轨道与手柄设置")
	}
	source := tabDeclarationIcon{image.NewRGBA(image.Rect(0, 0, 16, 16))}
	v = Slider().Mode(SliderModeFilled).Icon(source)
	v.Update(ctx, s)
	if s.TrackThickness() != 4 || s.ThumbSize() != 18 || len(s.Children()) != 1 {
		t.Fatal("尺寸复位或图标创建错误")
	}
	child := s.Children()[0]
	v.Update(ctx, s)
	if got, ok := s.Icon().(tabDeclarationIcon); !ok || got[0] != source[0] || s.Children()[0] != child {
		t.Fatal("不可比较的图标源未保留子控件")
	}
	Slider().Mode(SliderModeFilled).Update(ctx, s)
	if s.Icon() != nil || child.Parent() != nil {
		t.Fatal("移除声明后仍保留图标")
	}
	v.Unmount(ctx, s)
}

func TestSliderReconcile(t *testing.T) {
	ctx := new(tabContext)
	first, latest, ends := 0, 0, 0
	v := Slider().Mode(SliderModeFilled).Range(-10, 10).Value(3).Step(2).PageStep(4).Orientation(layout.DirectionVertical).OnChange(func(float32) { first++ })
	s := v.Mount(ctx).(*widgets.Slider)
	v.Update(ctx, s)
	if s.Mode() != SliderModeFilled || s.Min() != -10 || s.Max() != 10 || s.Value() != 4 || s.Step() != 2 || s.PageStep() != 4 || s.Orientation() != layout.DirectionVertical || first != 0 {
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
	if s.Mode() != SliderModeStandard || s.Min() != 0 || s.Max() != 1 || s.Step() != 0 || s.PageStep() != 0 || s.Orientation() != layout.DirectionHorizontal || s.Value() != .5 {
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
	v.Mode(SliderModeFilled).Value(.25)
	v.Update(ctx, s)
	pointer(events.PointerDown, 80)
	pointer(events.PointerMove, 96)
	v.Value(s.Value())
	v.Update(ctx, s)
	pointer(events.PointerUp, 112)
	if s.Value() != .5 || latest != 4 || ends != 2 {
		t.Fatal("填充模式重建丢失相对拖动基准", s.Value(), latest, ends)
	}
	v.Mode(SliderModeStandard).Value(.7)
	v.Update(ctx, s)
	v.Unmount(ctx, s)
	pointer(events.PointerDown, 12)
	pointer(events.PointerUp, 12)
	if latest != 4 || ends != 2 || s.Value() != 0 || s.Destroyed() {
		t.Fatal("卸载未断开连接或夺走控件所有权")
	}
}
