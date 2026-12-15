package ui

import (
	"testing"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/platform/events"
	baseui "github.com/golang-gui/goui/ui"
	"github.com/golang-gui/goui/widgets"
)

func TestDialogDeclarationReconcile(t *testing.T) {
	ctx := new(tabContext)
	first, latest := 0, 0
	v := Dialog(baseui.Label("body")).Padding(10).Animated(false).BackdropCaption(true).BackdropCaptionHeight(64).CloseOnOutside(true).OnCloseRequest(func() { first++ })
	d := v.Mount(ctx).(*widgets.Dialog)
	v.Update(ctx, d)
	child := d.Child()
	if d.Animated() || child == nil || d.Padding() != geometry.UniformInsets(10) || d.BackdropCaptionMode() != BackdropCaptionAll || !d.CloseOnOutside() || d.BackdropCaptionHeight() != 64 {
		t.Fatal("声明属性未应用")
	}
	v = Dialog(baseui.Label("top")).BackdropCaptionMode(BackdropCaptionTop).BackdropCaptionHeight(72).CloseOnOutside(true)
	v.Update(ctx, d)
	if !d.Animated() || d.Child() != child || d.BackdropCaptionMode() != BackdropCaptionTop || !d.BackdropCaption() || !d.CloseOnOutside() || d.BackdropCaptionHeight() != 72 {
		t.Fatal("顶部模式未应用到已有 Dialog")
	}
	v = Dialog(baseui.Label("zero")).BackdropCaptionMode(BackdropCaptionTop).BackdropCaptionHeight(0)
	v.Update(ctx, d)
	if d.Child() != child || d.BackdropCaptionHeight() != 0 {
		t.Fatal("显式零高度被当成未设置")
	}
	v = Dialog(baseui.Label("updated")).OnCloseRequest(func() { latest++ })
	v.Update(ctx, d)
	if d.Child() != child || d.Padding() != geometry.UniformInsets(24) || d.BackdropCaption() || d.CloseOnOutside() || d.BackdropCaptionHeight() != 40 {
		t.Fatal("重建未复用内容或恢复默认值")
	}
	d.Arrange(geometry.Rect(0, 0, 500, 300))
	h := &checkInputHost{widget: d}
	dispatcher := new(gui.EventDispatcher)
	_ = dispatcher.DispatchEvent(h, events.KeyEvent{EventType: events.KeyDown, Key: events.KeyEscape})
	if first != 0 || latest != 1 || !d.Visible() {
		t.Fatal("关闭请求重复、使用旧回调或隐式关闭")
	}
	v.Unmount(ctx, d)
	_ = dispatcher.DispatchEvent(h, events.KeyEvent{EventType: events.KeyDown, Key: events.KeyEscape})
	if latest != 1 {
		t.Fatal("卸载后仍保留关闭连接")
	}
}

func TestDialogOpenBinding(t *testing.T) {
	ctx := new(tabContext)
	var states []bool
	v := Dialog().Opened(false).OnOpen(func(open bool) { states = append(states, open) })
	d := v.Mount(ctx).(*widgets.Dialog)
	v.Update(ctx, d)
	v.Update(ctx, d)
	if d.Opened() || !d.Visible() || len(states) != 1 || states[0] {
		t.Fatalf("初始关闭状态错误 %v", states)
	}
	latest := 0
	v = Dialog().OnOpen(func(open bool) {
		if open {
			latest++
		}
	})
	v.Update(ctx, d)
	if !d.Opened() || latest != 1 || len(states) != 1 {
		t.Fatal("未恢复默认打开状态或使用了旧回调")
	}
	v.Unmount(ctx, d)
	d.Close()
	d.Open()
	if latest != 1 {
		t.Fatal("卸载后未清除打开状态回调")
	}
}
