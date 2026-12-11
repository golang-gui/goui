package ui

import (
	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"testing"
)

// 只验证声明协调和 Painter 传递，不创建任何原生绘图资源。
type drawingAreaPainter struct{ gui.Painter }

func TestDrawingAreaLatestCallbacks(t *testing.T) {
	root := newRoot()
	defer root.unmountHost()
	generation, calls, got := 1, 0, 0
	painter := &drawingAreaPainter{}
	view := func() View {
		captured := generation
		return DrawingArea(func(p Painter, size geometry.Size) {
			calls++
			got = captured
			if p != painter || size != (geometry.Size{Width: 40, Height: 20}) {
				t.Fatal("没有传递当前 Painter 或局部尺寸")
			}
		}).ID("drawing").MinSize(40, 20)
	}
	a := root.update(view()).(*gui.DrawingArea)
	a.Arrange(geometry.Rect(0, 0, 40, 20))
	a.Paint(painter)
	a.Paint(painter)
	if calls != 2 || got != 1 {
		t.Fatal("普通 Paint 未执行最新声明", calls, got)
	}
	generation = 2
	if root.update(view()) != a {
		t.Fatal("重建替换了控件")
	}
	a.Paint(painter)
	if calls != 3 || got != 2 {
		t.Fatal("代理没有调用最新闭包", calls, got)
	}
	root.update(DrawingArea(nil).ID("drawing").MinSize(40, 20))
	a.Paint(painter)
	if calls != 3 {
		t.Fatal("nil 声明未清空回调")
	}
}

func TestDrawingAreaUnmountClearsCallbacks(t *testing.T) {
	root := newRoot()
	called := 0
	a := root.update(DrawingArea(func(Painter, geometry.Size) { called++ }).ID("drawing")).(*gui.DrawingArea)
	a.Arrange(geometry.Rect(0, 0, 8, 5))
	borrowed := a.DrawFunc()
	root.unmountHost()
	borrowed(nil, geometry.Size{Width: 8, Height: 5})
	a.Paint(nil)
	if called != 0 {
		t.Fatal("卸载后仍访问声明闭包", called)
	}
}

func TestDrawingAreaDeclarationTransfersLatestState(t *testing.T) {
	a, b := transferRoots()
	defer a.unmountHost()
	defer b.unmountHost()
	source := a.update(VBox(DrawingArea(func(Painter, geometry.Size) {}).ID("moving"))).(*gui.LinearBox)
	target := b.update(VBox()).(*gui.LinearBox)
	moving := source.Children()[0].(*gui.DrawingArea)
	if err := (&Coordinator{owner: a.root}).TransferChild(moving, target, func() error { source.RemoveChild(moving); target.AddChild(moving); return nil }, nil); err != nil {
		t.Fatal(err)
	}
	called := 0
	b.update(VBox(DrawingArea(func(Painter, geometry.Size) { called++ }).ID("moving")))
	a.unmountHost()
	moving.Arrange(geometry.Rect(0, 0, 8, 5))
	moving.Paint(nil)
	if called != 1 || target.Children()[0] != moving {
		t.Fatal("移交后使用旧闭包或替换控件", called)
	}
}
