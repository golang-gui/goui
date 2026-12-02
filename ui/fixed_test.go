package ui

import (
	"math"
	"slices"
	"testing"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/events"
)

func TestFixedReconcilesPositionsAndChildIdentity(t *testing.T) {
	r := newRoot()
	t.Cleanup(r.unmountHost)
	build := func(x float32, visible bool, reverse bool) *FixedView {
		a := FixedItem(TextInput().ID("editor").Visible(visible).MinSize(80, 30).MaxSize(80, 30)).Position(x, -5)
		b := FixedItem(Button("Top").ID("top"))
		if reverse {
			return Fixed(b, a).MinSize(200, 120)
		}
		return Fixed(a, b).MinSize(200, 120)
	}
	fixed := r.update(build(10, true, false)).(*gui.Fixed)
	editor, top := fixed.Children()[0].(*gui.TextInput), fixed.Children()[1]
	editor.SetText("用户编辑内容")
	mounts, unmounts := 0, 0
	editor.ConnectMount(func() { mounts++ })
	editor.ConnectUnmount(func() { unmounts++ })
	for _, visible := range []bool{false, true} {
		if got := r.update(build(70, visible, true)); got != fixed {
			t.Fatal("更新替换了容器")
		}
		fixed.Arrange(geometry.Rect(20, 30, 100, 40))
		if !slices.Equal(fixed.Children(), []gui.Widget{top, editor}) || editor.Text() != "用户编辑内容" || editor.Visible() != visible {
			t.Fatal("重排或隐藏破坏了子项身份、文字或顺序")
		}
		if p, ok := fixed.ChildPosition(editor); !ok || p != (geometry.Point{X: 70, Y: -5}) {
			t.Fatal("更新后的坐标未应用到当前子项")
		}
	}
	if editor.Rect() != geometry.Rect(70, -5, 80, 30) || mounts != 0 || unmounts != 0 {
		t.Fatal("移动改变了自然尺寸或产生卸载/重挂载")
	}
	if got := fixed.Measure(layout.Unbounded()).Size; got != (geometry.Size{Width: 200, Height: 120}) {
		t.Fatal("声明式尺寸偏好未生效")
	}
	r.update(Fixed(FixedItem(TextInput().ID("editor")), FixedItem(Button("Top").ID("top"))))
	if p, ok := fixed.ChildPosition(editor); !ok || p != (geometry.Point{}) || fixed.MinSize() != (geometry.Size{}) {
		t.Fatal("省略位置或容器尺寸时没有恢复默认值")
	}
}

func TestFixedPointerRoutingAndSemanticOrder(t *testing.T) {
	r := newRoot()
	t.Cleanup(r.unmountHost)
	win := &overlayInputWindow{testWindow: newTestWindow()}
	counts := [2]int{}
	build := func(reverse bool) *FixedView {
		a := FixedItem(Button("A").ID("a").MinSize(60, 30).MaxSize(60, 30).OnClick(func() { counts[0]++ })).Position(10, 10)
		b := FixedItem(Button("B").ID("b").MinSize(60, 30).MaxSize(60, 30).OnClick(func() { counts[1]++ })).Position(20, 15)
		if reverse {
			return Fixed(b, a)
		}
		return Fixed(a, b)
	}
	fixed := r.updateHost(win, build(false)).(*gui.Fixed)
	click := func() {
		t.Helper()
		fixed.Arrange(geometry.Rect(0, 0, 100, 80))
		for _, kind := range []events.EventType{events.PointerDown, events.PointerUp} {
			if err := win.DispatchEvent(events.PointerEvent{EventType: kind, Position: geometry.Point{X: 30, Y: 20}, Button: events.PointerButtonLeft}); err != nil {
				t.Fatal(err)
			}
		}
	}
	click()
	r.updateHost(win, build(true))
	click()
	info := fixed.Snapshot()
	if counts != [2]int{1, 1} || info.Role != gui.RoleBox || len(info.Children) != 2 || info.Children[0].ID != "b" || info.Children[1].ID != "a" || info.Children[1].Bounds != geometry.Rect(10, 10, 60, 30) {
		t.Fatalf("声明顺序、命中或语义不一致：counts=%v info=%+v", counts, info)
	}
}

func TestFixedNilItemsReplacementAndNormalization(t *testing.T) {
	r := newRoot()
	t.Cleanup(r.unmountHost)
	builds := 0
	empty := &testCompositionView{builds: &builds}
	items := []*FixedItemDecl{FixedItem(Button("A").ID("a")).Position(10, 20)}
	view := Fixed(items...)
	items[0] = nil
	fixed := r.update(view).(*gui.Fixed)
	a := fixed.Children()[0]
	r.update(Fixed().Items(nil, FixedItem(nil), FixedItem(empty), FixedItem(Button("A").ID("a")).Position(float32(math.NaN()), float32(math.Inf(1)))))
	if builds != 1 || len(fixed.Children()) != 1 || fixed.Children()[0] != a {
		t.Fatal("空项目/组合节点改变了有 ID 子项的身份")
	}
	if p, _ := fixed.ChildPosition(a); p != (geometry.Point{}) {
		t.Fatal("声明式坐标绕过了 GUI 归一化")
	}
	r.update(Fixed(FixedItem(Label("replacement").ID("a")).Position(9, 8)))
	if fixed.Children()[0] == a || a.Parent() != nil {
		t.Fatal("类型替换没有移除旧子项")
	}
	if _, ok := fixed.ChildPosition(a); ok {
		t.Fatal("类型替换保留了旧位置")
	}
	r.update(Fixed().Items(FixedItem(Button("ignored"))).Items())
	if len(fixed.Children()) != 0 {
		t.Fatal("Items 没有整体替换声明")
	}
}
