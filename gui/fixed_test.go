package gui

import (
	"math"
	"slices"
	"testing"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/events"
)

func TestFixedMeasurementIgnoresChildren(t *testing.T) {
	fixed := NewFixed()
	child := &overlayMeasureWidget{measurement: layout.MeasuredWithBaseline(geometry.Size{Width: 800, Height: 600}, 20)}
	fixed.AddChild(child)
	fixed.SetChildPosition(child, geometry.Point{X: 1000, Y: -500})
	for _, c := range []layout.Constraint{layout.Unbounded(), layout.Loose(geometry.Size{Width: 100, Height: 80})} {
		if got := fixed.Measure(c); got != (layout.Measurement{}) {
			t.Fatalf("子项范围或基线影响了容器测量：%+v", got)
		}
	}
	if len(child.constraints) != 0 {
		t.Fatal("容器测量依赖了自由子项")
	}
	fixed.SetMinSize(geometry.Size{Width: 200, Height: 120})
	fixed.SetMaxSize(geometry.Size{Width: 200, Height: 120})
	if got := fixed.Measure(layout.Unbounded()).Size; got != (geometry.Size{Width: 200, Height: 120}) {
		t.Fatalf("显式尺寸未生效：%+v", got)
	}
	if got := fixed.Measure(layout.Tight(geometry.Size{Width: 50, Height: 40})).Size; got != (geometry.Size{Width: 50, Height: 40}) {
		t.Fatalf("容器没有服从父级紧约束：%+v", got)
	}
	child.SetVisible(false)
	if got := fixed.Measure(layout.Unbounded()).Size; got != (geometry.Size{Width: 200, Height: 120}) {
		t.Fatal("子项隐藏改变了容器期望尺寸")
	}
	fixed.SetVisible(false)
	if got := fixed.Measure(layout.Unbounded()); got != (layout.Measurement{}) {
		t.Fatal("隐藏容器仍参与布局")
	}
}

func TestFixedPreservesChildSizesAcrossAllocations(t *testing.T) {
	fixed := NewFixed()
	child := &overlayMeasureWidget{measurement: layout.Measured(geometry.Size{Width: 160, Height: 50})}
	child.SetMinSize(geometry.Size{Height: 60})
	child.SetMaxSize(geometry.Size{Width: 120, Height: 80})
	child.SetMainWeight(5)
	fixed.AddChild(child)
	fixed.SetChildPosition(child, geometry.Point{X: -20.5, Y: 10.25})
	for _, bounds := range []geometry.Rectangle{geometry.Rect(7, 9, 40, 30), geometry.Rect(0, 0, 500, 400)} {
		fixed.Arrange(bounds)
		if child.Rect() != geometry.Rect(-20.5, 10.25, 120, 60) {
			t.Fatalf("自然大小被容器分配或 MainWeight 改变：%+v", child.Rect())
		}
		if got := child.constraints[len(child.constraints)-1]; got != layout.Unbounded() {
			t.Fatalf("子项没有使用无界测量：%+v", got)
		}
	}
	child.SetMaxSize(geometry.Size{Width: 90})
	child.measurement.Size.Height = 70
	child.RequestLayout()
	fixed.Arrange(geometry.Rect(0, 0, 20, 10))
	if child.Rect() != geometry.Rect(-20.5, 10.25, 90, 70) || child.MinSize().Height != 60 || child.MainWeight() != 5 {
		t.Fatal("动态尺寸未重测或尺寸偏好被改写")
	}
	measurements := len(child.constraints)
	child.SetVisible(false)
	fixed.Arrange(geometry.Rect(0, 0, 10, 10))
	if len(child.constraints) != measurements {
		t.Fatal("隐藏子项仍被测量")
	}
	child.SetVisible(true)
	fixed.Arrange(geometry.Rect(0, 0, 10, 10))
	if child.Rect().Size != (geometry.Size{Width: 90, Height: 70}) {
		t.Fatal("重新显示丢失了子项尺寸")
	}
}

func TestFixedPositionLifecycleAndInvalidation(t *testing.T) {
	fixed, other := NewFixed(), NewFixed()
	a, b := newTestWidget(), newTestWidget()
	fixed.AddChild(a)
	fixed.AddChild(b)
	win := testWindowWithSurface(&window{})
	win.SetWidget(fixed)
	if p, ok := fixed.ChildPosition(a); !ok || p != (geometry.Point{}) {
		t.Fatal("加入后默认位置错误")
	}
	win.layoutDirty = false
	fixed.SetChildPosition(a, geometry.Point{})
	if win.layoutDirty {
		t.Fatal("同值位置重复请求布局")
	}
	want := geometry.Point{X: -3.5, Y: 12}
	fixed.SetChildPosition(a, want)
	if p, ok := fixed.ChildPosition(a); !ok || p != want || !win.layoutDirty {
		t.Fatal("位置更新未生效或没有失效布局")
	}
	fixed.AddChild(a)
	if p, _ := fixed.ChildPosition(a); p != want || !slices.Equal(fixed.Children(), []Widget{a, b}) {
		t.Fatal("重复加入改变了位置或层次")
	}
	fixed.SetChildPosition(a, geometry.Point{X: float32(math.NaN()), Y: float32(math.Inf(-1))})
	if p, _ := fixed.ChildPosition(a); p != (geometry.Point{}) {
		t.Fatal("非有限坐标未归零")
	}
	fixed.SetChildPosition(a, want)
	a.SetVisible(false)
	if p, ok := fixed.ChildPosition(a); !ok || p != want {
		t.Fatal("隐藏丢失位置")
	}
	other.AddChild(a) // 外部重挂载会绕过旧容器的 RemoveChild。
	if _, ok := fixed.ChildPosition(a); ok {
		t.Fatal("旧父仍将重挂载子项报告为自己的成员")
	}
	fixed.AddChild(a) // 不依赖旧容器先执行一次布局。
	if p, ok := fixed.ChildPosition(a); !ok || p != (geometry.Point{}) || !slices.Equal(fixed.Children(), []Widget{b, a}) {
		t.Fatal("重新加入未恢复原点或没有放到最上层")
	}
	fixed.SetChildPosition(a, want)
	fixed.RemoveChild(a)
	if _, ok := fixed.ChildPosition(a); ok || len(fixed.positions) != 0 || a.destroyed {
		t.Fatal("移除未清理位置或错误地销毁了子项")
	}
	for _, invalid := range []Widget{nil, a, fixed} {
		fixed.SetChildPosition(invalid, want)
		if _, ok := fixed.ChildPosition(invalid); ok {
			t.Fatal("无效目标获取了位置配置")
		}
	}
	fixed.AddChild(fixed)
	fixed.AddChild(nil)
	win.Destroy()
	fixed.AddChild(a)
	if len(fixed.Children()) != 0 || !b.destroyed {
		t.Fatal("销毁未清理子树或死容器接受了子项")
	}
}

func TestFixedPaintingClippingAndSemanticBounds(t *testing.T) {
	fixed := NewFixed()
	positions := []geometry.Point{{X: -10}, {X: 90, Y: 70}, {X: 120}}
	for i, position := range positions {
		child := newPainterTestWidget(fillAt(float32(i + 1)))
		child.SetClipMode(ClipSelf)
		child.SetID([]string{"left", "right", "outside"}[i])
		child.SetMinSize(geometry.Size{Width: 30, Height: 20})
		fixed.AddChild(child)
		fixed.SetChildPosition(child, position)
	}
	fixed.Arrange(geometry.Rect(10, 20, 100, 80))
	backend := new(recordingPainterBackend)
	paintWidget(fixed, newPainter(backend, geometry.Rect(0, 0, 200, 200)))
	if len(backend.fills) != 2 || backend.fills[0].rect.X != 1 || backend.fills[1].rect.X != 2 {
		t.Fatal("容器额外绘制、层次错误或视口外子项仍被绘制")
	}
	if backend.fills[0].clip != geometry.Rect(10, 20, 20, 20) || backend.fills[1].clip != geometry.Rect(100, 90, 10, 10) {
		t.Fatalf("越界裁剪错误：%+v", backend.fills)
	}
	info := fixed.Snapshot()
	if info.Role != RoleBox || info.Bounds != geometry.Rect(10, 20, 100, 80) || len(info.Actions) != 0 || len(info.Children) != 3 {
		t.Fatalf("容器语义错误：%+v", info)
	}
	if info.Children[0].Bounds != geometry.Rect(0, 20, 30, 20) || info.Children[2].Bounds != geometry.Rect(130, 20, 30, 20) {
		t.Fatal("语义边界没有保留窗口坐标中的完整分配")
	}
}

func TestFixedPointerStackingAndFocus(t *testing.T) {
	fixed := NewFixed()
	back, front := NewButton(), NewButton()
	counts := [2]int{}
	for i, button := range []*Button{back, front} {
		button.SetMinSize(geometry.Size{Width: 60, Height: 30})
		button.ConnectClicked(func() { counts[i]++ })
		fixed.AddChild(button)
		fixed.SetChildPosition(button, geometry.Point{X: 10, Y: 10})
	}
	win := testWindowWithSurface(&window{})
	win.SetWidget(fixed)
	fixed.Arrange(geometry.Rect(0, 0, 100, 80))
	click := func(p geometry.Point) {
		t.Helper()
		for _, kind := range []events.EventType{events.PointerDown, events.PointerUp} {
			if err := win.DispatchEvent(events.PointerEvent{EventType: kind, Position: p, Button: events.PointerButtonLeft}); err != nil {
				t.Fatal(err)
			}
		}
	}
	click(geometry.Point{X: 20, Y: 20})
	if counts != [2]int{0, 1} || !win.SetFocusedWidget(front) {
		t.Fatal("上层命中或正常焦点失败")
	}
	fixed.SetChildPosition(front, geometry.Point{X: 90, Y: 10})
	fixed.Arrange(geometry.Rect(0, 0, 100, 80))
	if win.FocusedWidget() != front || !slices.Equal(fixed.Children(), []Widget{back, front}) {
		t.Fatal("移动改变了焦点或层次")
	}
	click(geometry.Point{X: 20, Y: 20})
	click(geometry.Point{X: 95, Y: 20})
	click(geometry.Point{X: 110, Y: 20}) // 在子项内部，但超出 Fixed 的裁剪区域。
	if counts != [2]int{1, 2} {
		t.Fatalf("移动或裁剪命中错误：%v", counts)
	}
	mask := newTestWidget() // 没有绘制和控制器，仍按普通矩形阻挡命中。
	mask.SetMinSize(geometry.Size{Width: 60, Height: 30})
	fixed.AddChild(mask)
	fixed.SetChildPosition(mask, geometry.Point{X: 10, Y: 10})
	fixed.Arrange(geometry.Rect(0, 0, 100, 80))
	click(geometry.Point{X: 20, Y: 20})
	if counts != [2]int{1, 2} || Pick(fixed, geometry.Point{X: 20, Y: 20}) != mask {
		t.Fatal("透明上层被错误地当作点击穿透")
	}
	mask.SetVisible(false)
	click(geometry.Point{X: 20, Y: 20})
	if counts != [2]int{2, 2} {
		t.Fatal("隐藏上层未恢复下层命中")
	}
}

func TestFixedDoesNotExtendScrollRange(t *testing.T) {
	fixed := NewFixed()
	fixed.SetMinSize(geometry.Size{Width: 200, Height: 150})
	child := newSizedWidget(geometry.Size{Width: 500, Height: 400})
	fixed.AddChild(child)
	scroll := NewScrollView()
	scroll.SetHScrollBarOptions(ScrollBarOptions{Policy: ScrollBarHidden})
	scroll.SetVScrollBarOptions(ScrollBarOptions{Policy: ScrollBarHidden})
	scroll.SetChild(fixed)
	for _, p := range []geometry.Point{{}, {X: 600, Y: -300}} {
		fixed.SetChildPosition(child, p)
		scroll.Measure(layout.Tight(geometry.Size{Width: 100, Height: 80}))
		scroll.Arrange(geometry.Rect(0, 0, 100, 80))
		if info := scroll.Snapshot(); info.MaxScrollX != 100 || info.MaxScrollY != 70 {
			t.Fatalf("自由子项改变了滚动范围：%+v", info)
		}
	}
}
