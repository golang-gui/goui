package widgets

import (
	"errors"
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/style"
	"github.com/golang-gui/goui/theme/basic"
	"github.com/golang-gui/goui/theme/modern"
)

func TestDialogContentLayoutAndSnapshot(t *testing.T) {
	useProgressApplication(t, &progressTestApplication{sheet: style.Sheet(
		style.Name("dialog").Part("card").BackgroundColor(color.White),
	)})
	d := NewDialog()
	child := splitTestChild(120, 60)
	d.SetChild(child)
	if d.Padding() != geometry.UniformInsets(24) || d.CloseOnOutside() || d.BackdropCaption() || d.BackdropCaptionHeight() != 40 {
		t.Fatal("默认参数不符合确认层约定")
	}
	m := d.Measure(layout.Loose(geometry.Size{Width: 400, Height: 300}))
	if m.Size != (geometry.Size{Width: 168, Height: 108}) {
		t.Fatalf("尺寸应由内容和 Padding 决定：%+v", m)
	}
	d.Arrange(geometry.Rect(9, 17, 400, 300))
	if d.card != geometry.Rect(116, 96, 168, 108) || d.content.Rect() != geometry.Rect(140, 120, 120, 60) || child.Rect() != geometry.Rect(0, 0, 120, 60) {
		t.Fatalf("卡片应在局部坐标居中：card=%+v child=%+v", d.card, child.Rect())
	}
	for _, p := range []geometry.Point{{X: 117, Y: 97}, {X: 280, Y: 200}, {X: 150, Y: 120}} {
		if !pointInRect(d.card, p) {
			t.Fatal("卡片内边距和内容区域应使用同一个命中矩形")
		}
	}
	d.Arrange(geometry.Rect(0, 0, 30, 20))
	if d.card.Width > 30 || d.card.Height > 20 || child.Rect().Width < 0 || child.Rect().Height < 0 {
		t.Fatal("父级硬约束未优先")
	}
	info := d.Snapshot()
	if info.Role != RoleDialog || len(info.Children) != 1 || len(info.Actions) != 0 {
		t.Fatal("语义不应伪造标题、动作或隐藏子树")
	}
	other := splitTestChild(20, 10)
	d.SetChild(other)
	if child.Parent() != nil || child.Destroyed() || other.Parent() != &d.content || d.content.Parent() != d {
		t.Fatal("替换内容不应销毁旧 Widget")
	}
}

func TestDialogRequestsCloseThroughInput(t *testing.T) {
	d := NewDialog()
	child := gui.NewButton()
	child.SetChild(gui.NewLabel("content"))
	d.SetChild(child)
	d.Arrange(geometry.Rect(0, 0, 400, 300))
	h := &tabInputHost{root: d, focus: child}
	dispatcher := new(gui.EventDispatcher)
	closed := 0
	d.ConnectCloseRequest(func() { closed++ })
	click := func(start, end geometry.Point) {
		t.Helper()
		for i, kind := range []events.EventType{events.PointerDown, events.PointerUp} {
			p := start
			if i != 0 {
				p = end
			}
			if err := dispatcher.DispatchEvent(h, events.PointerEvent{EventType: kind, Position: p, Button: events.PointerButtonLeft}); err != nil {
				t.Fatal(err)
			}
		}
	}
	outside := geometry.Point{X: 10, Y: 10}
	padding := d.card.Pos.Add(geometry.Point{X: 4, Y: 4})
	click(outside, outside)
	if closed != 0 {
		t.Fatal("默认不应点击外部关闭")
	}
	d.SetCloseOnOutside(true)
	click(padding, padding)
	if closed != 0 {
		t.Fatal("卡片内边距被当成外部点击")
	}
	click(outside, outside)
	if closed != 1 || !d.Visible() {
		t.Fatal("外部点击只应发出请求，不自动隐藏")
	}
	d.SetBackdropCaption(true)
	click(outside, outside)
	if closed != 1 {
		t.Fatal("Caption 不应同时触发关闭")
	}
	d.SetBackdropCaption(false)
	handled := false
	_ = dispatcher.DispatchEvent(h, events.KeyEvent{EventType: events.KeyDown, Key: events.KeyEscape, Handled: &handled})
	if !handled || closed != 2 {
		t.Fatal("未消费的 Escape 应触发关闭请求")
	}
	keys := gui.NewKeyEventController()
	keys.ConnectKeyDown(func(ctx gui.EventContext, e events.KeyEvent) { ctx.StopPropagation(); e.PreventDefault() })
	child.AddEventController(keys)
	_ = dispatcher.DispatchEvent(h, events.KeyEvent{EventType: events.KeyDown, Key: events.KeyEscape})
	if closed != 2 {
		t.Fatal("内容已消费的 Escape 不应再关闭 Dialog")
	}
}

func TestDialogTouchContentAndBackdrop(t *testing.T) {
	host := gui.NewPopover(nil, nil)
	t.Cleanup(host.Destroy)
	overlay := gui.NewOverlay()
	d := NewDialog()
	button := gui.NewButton()
	button.SetMinSize(geometry.Size{Width: 120, Height: 60})
	d.SetChild(button)
	d.SetCloseOnOutside(true)
	overlay.AddOverlay(d)
	overlay.SetOverlayFill(d, true)
	host.SetWidget(overlay)
	scope := gui.NewModalScope(d)
	overlay.Measure(layout.Tight(geometry.Size{Width: 400, Height: 300}))
	overlay.Arrange(geometry.Rect(0, 0, 400, 300))
	clicked, closed := 0, 0
	button.ConnectClicked(func() { clicked++ })
	d.ConnectCloseRequest(func() { closed++ })
	tap := func(p geometry.Point) {
		t.Helper()
		for _, kind := range []events.EventType{events.PointerDown, events.PointerUp} {
			if err := host.DispatchEvent(events.PointerEvent{PointerType: events.PointerTypeTouch, ID: 1, EventType: kind, Position: p}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if !scope.Active() {
		t.Fatal("测试没有建立真实的模态边界")
	}
	tap(button.Snapshot().Bounds.Center())
	tap(d.card.Pos.Add(geometry.Point{X: 4, Y: 4}))
	if clicked != 1 || closed != 0 || d.Snapshot().Role != RoleDialog {
		t.Fatal("卡片内容轻点无效，或内边距触发了遮罩关闭", clicked, closed)
	}
	tap(geometry.Point{X: 10, Y: 10})
	if clicked != 1 || closed != 1 || !d.Visible() {
		t.Fatal("遮罩轻点未完成一次关闭请求，或擅自隐藏 Dialog", clicked, closed)
	}
}

func TestDialogTopBackdropCaptionOutsideClicks(t *testing.T) {
	d := NewDialog()
	d.SetChild(splitTestChild(120, 60))
	d.Arrange(geometry.Rect(0, 0, 400, 300))
	d.SetBackdropCaptionMode(BackdropCaptionTop)
	d.SetCloseOnOutside(true)
	host := &tabInputHost{root: d}
	dispatcher := new(gui.EventDispatcher)
	closed := 0
	d.ConnectCloseRequest(func() { closed++ })

	// 跨界端点相距不足拖动阈值，验证按下和松开各自都受区域限制。
	above := geometry.Point{X: 10, Y: d.BackdropCaptionHeight() - 0.5}
	side := geometry.Point{X: 10, Y: d.BackdropCaptionHeight()}
	cardTopSide := geometry.Point{X: 10, Y: d.card.Y}
	aboveCard := geometry.Point{X: 200, Y: d.card.Y - 1}
	below := geometry.Point{X: 200, Y: 290}
	right := geometry.Point{X: 390, Y: d.card.Center().Y}
	card := geometry.Point{X: d.card.X + 0.5, Y: d.card.Center().Y}
	cardOutside := geometry.Point{X: d.card.X - 0.5, Y: card.Y}
	sideFar := geometry.Point{X: side.X, Y: side.Y + 24}
	for _, tc := range []struct {
		name       string
		down, up   geometry.Point
		wantClosed bool
		move       *geometry.Point
	}{
		{"顶部", above, above, false, nil},
		{"窄带下边界", side, side, true, nil},
		{"窄带下方但仍在卡片上方", aboveCard, aboveCard, true, nil},
		{"卡片顶部同高的左侧", cardTopSide, cardTopSide, true, nil},
		{"右侧", right, right, true, nil},
		{"底部", below, below, true, nil},
		{"卡片内边距", card, card, false, nil},
		{"顶部按下侧边松开", above, side, false, nil},
		{"侧边按下顶部松开", side, above, false, nil},
		{"侧边按下卡片松开", cardOutside, card, false, nil},
		{"卡片按下侧边松开", card, cardOutside, false, nil},
		{"侧边在远处松开", side, sideFar, false, nil},
		{"侧边拖远后回到起点", side, side, false, &sideFar},
	} {
		t.Run(tc.name, func(t *testing.T) {
			closed = 0
			send := func(kind events.EventType, p geometry.Point) {
				t.Helper()
				if err := dispatcher.DispatchEvent(host, events.PointerEvent{EventType: kind, Position: p, Button: events.PointerButtonLeft}); err != nil {
					t.Fatal(err)
				}
			}
			send(events.PointerDown, tc.down)
			if tc.move != nil {
				send(events.PointerMove, *tc.move)
				send(events.PointerMove, tc.down)
			}
			send(events.PointerUp, tc.up)
			want := 0
			if tc.wantClosed {
				want = 1
			}
			if closed != want || !d.Visible() {
				t.Fatalf("关闭请求次数 %d，预期 %d，Dialog 可见 %t", closed, want, d.Visible())
			}
		})
	}
}

func TestDialogBackdropCaptionHeight(t *testing.T) {
	useProgressApplication(t, &progressTestApplication{sheet: style.Sheet(
		style.Name("dialog").Part("card").BackgroundColor(color.White),
	)})
	d := NewDialog()
	d.SetChild(splitTestChild(120, 60))
	d.Arrange(geometry.Rect(9, 17, 400, 300))
	d.SetBackdropCaptionMode(BackdropCaptionTop)
	d.SetCloseOnOutside(true)
	before, childBefore := d.Rect(), d.Child().Rect()
	for _, height := range []float32{0, 24, 40, 64.5, 150, 1000} {
		d.SetBackdropCaptionHeight(height)
		if d.BackdropCaptionHeight() != height || d.Rect() != before || d.Child().Rect() != childBefore {
			t.Fatalf("高度 %g 未保存或改变了布局", height)
		}
		for _, p := range []geometry.Point{
			{X: 10, Y: 0}, {X: 10, Y: height - 0.25}, {X: 10, Y: height},
			{X: 10, Y: 80}, {X: 200, Y: 80}, {X: 200, Y: 100},
			{X: -1, Y: 10}, {X: 400, Y: 10}, {X: 10, Y: -1}, {X: 10, Y: 300},
		} {
			inside := p.X >= 0 && p.X < 400 && p.Y >= 0 && p.Y < 300
			// 此例卡片固定为 (116,96)-(284,204)，独立于待测区域辅助函数。
			inCard := p.X >= 116 && p.X < 284 && p.Y >= 96 && p.Y < 204
			caption := inside && !inCard && p.Y < height
			if d.captionAt(p) != caption || d.closesAt(p) != (inside && !inCard && !caption) {
				t.Fatalf("height=%g point=%+v：Caption/关闭区域错误", height, p)
			}
		}
	}
	for _, invalid := range []float32{-1, float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1))} {
		d.SetBackdropCaptionHeight(invalid)
		if d.BackdropCaptionHeight() != 0 || d.captionAt(geometry.Point{X: 10, Y: 10}) {
			t.Fatalf("非法高度 %g 未归零", invalid)
		}
	}
	// 高度只影响 Top；None/All 及旧布尔入口的语义不变。
	d.SetBackdropCaption(true)
	if d.BackdropCaptionMode() != BackdropCaptionAll || !d.captionAt(geometry.Point{X: 10, Y: 100}) || d.captionAt(d.card.Center()) {
		t.Fatal("All 受顶部高度影响或覆盖卡片")
	}
	d.SetBackdropCaption(false)
	if d.captionAt(geometry.Point{X: 10, Y: 10}) || !d.closesAt(geometry.Point{X: 10, Y: 10}) {
		t.Fatal("None 未恢复完整的外围取消区域")
	}
}

func TestDialogCloseCallbacksStopAfterLifecycleChange(t *testing.T) {
	for _, destroy := range []bool{false, true} {
		d := NewDialog()
		host := gui.NewPopover(nil, nil)
		host.SetWidget(d)
		defer host.Destroy()
		called := 0
		d.ConnectCloseRequest(func() {
			if destroy {
				host.Destroy()
			} else {
				d.SetVisible(false)
			}
		})
		d.ConnectCloseRequest(func() { called++ })
		d.requestClose()
		if called != 0 {
			t.Fatal("销毁或隐藏后仍执行了剩余关闭回调")
		}
	}
}

func TestDialogToastSurfaceThemes(t *testing.T) {
	for name, sheet := range map[string]style.StyleSheet{"basic": basic.Sheet(), "light": modern.Sheet(modern.Options{}), "dark": modern.Sheet(modern.Options{Dark: true})} {
		t.Run(name, func(t *testing.T) {
			for _, sel := range []style.Sel{{Name: "dialog", Part: "card"}, {Name: "toast"}} {
				s := sheet.Resolve(sel)
				bg, ok := s.BackgroundColor()
				radius, _ := s.CornerRadius()
				width, _ := s.BorderWidth()
				if !ok || bg == nil || radius.Max() <= 0 || width != 1 || surfaceInsets(s) == (geometry.Insets{}) {
					t.Fatalf("缺少完整外观：%s/%s", sel.Name, sel.Part)
				}
			}
			bg, ok := sheet.Resolve(style.Sel{Name: "dialog", Part: "backdrop"}).BackgroundColor()
			if !ok || bg == nil {
				t.Fatal("缺少遮罩颜色")
			}
			_, _, _, a := bg.RGBA()
			if a == 0 || a == 65535 {
				t.Fatal("遮罩应半透明")
			}
		})
	}
}

func TestDialogBackdropTransition(t *testing.T) {
	host := newProgressTestHost()
	d := NewDialog()
	child := splitTestChild(48, 24)
	d.SetChild(child)
	d.Close()
	host.AddChild(host, d)
	defer host.RemoveChild(d)
	if !d.Animated() || gui.IsMapped(d) || host.root.connects != 0 {
		t.Fatal("初始隐藏不应播放动画")
	}
	d.Open()
	d.Arrange(geometry.Rect(0, 0, 320, 200))
	if !gui.IsMapped(d) || !d.transition.Running() || d.transition.CurrentValue() != 0 || gui.Pick(d, d.card.Center()) != child {
		t.Fatal("打开时内容未立即参与命中，或遮罩没有从透明开始")
	}
	d.Open()
	if host.root.connects != 1 {
		t.Fatal("重复声明重启了动画")
	}
	host.root.frames.Emit(time.Now().Add(time.Second))
	if d.transition.Running() || d.transition.CurrentValue() != 1 {
		t.Fatal("打开结束后仍续帧或遮罩未到达目标")
	}
	requests := 0
	d.ConnectCloseRequest(func() { requests++; d.Close() })
	d.ConnectCloseRequest(func() { t.Fatal("隐藏请求未中断剩余回调") })
	d.requestClose()
	d.requestClose()
	d.Close()
	if requests != 1 || !gui.IsMapped(d) || host.root.connects != 2 || !child.Visible() || child.Parent() != &d.content || gui.IsMapped(child) || gui.Pick(d, d.card.Center()) != d || len(d.Snapshot().Children) != 0 {
		t.Fatal("退出期间应只保留遮罩并停止内容交互")
	}
	d.Open()
	if !gui.IsMapped(d) || d.transition.CurrentValue() != 1 || gui.Pick(d, d.card.Center()) != child {
		t.Fatal("退出首帧前重开未恢复内容")
	}
	d.Close()
	host.root.frames.Emit(time.Now().Add(time.Second))
	if gui.IsMapped(d) || d.transition.Running() || d.transition.CurrentValue() != 0 {
		t.Fatal("退出结束后未隐藏")
	}
	d.Open()
	d.SetAnimated(false)
	if !gui.IsMapped(d) || d.transition.Running() || d.transition.CurrentValue() != 1 {
		t.Fatal("禁用动效未立即完成打开")
	}
	d.Close()
	if gui.IsMapped(d) || d.transition.Running() {
		t.Fatal("禁用动效时应立即隐藏")
	}
	d.Open()
	d.SetAnimated(true)
	if d.transition.Running() {
		t.Fatal("启用动效不应补播")
	}
	child.SetVisible(false)
	d.Close()
	d.SetAnimated(false)
	if gui.IsMapped(d) || child.Visible() || d.transition.Running() {
		t.Fatal("关闭期间禁用动效应到达目标并保留子控件设置")
	}
}

func TestDialogTransitionLifetime(t *testing.T) {
	host := newProgressTestHost()
	d := NewDialog()
	host.AddChild(host, d)
	if !d.transition.Running() {
		t.Fatal("挂入可见宿主没有播放入场动画")
	}
	host.RemoveChild(d)
	if d.transition.Running() || !d.Opened() || gui.IsMapped(d) {
		t.Fatal("卸载后保留了动画或改写了显示目标")
	}
	host.root.visible = false
	host.AddChild(host, d)
	d.Close()
	if gui.IsMapped(d) || d.transition.Running() {
		t.Fatal("不可见宿主不能等待退出帧")
	}
	host.RemoveChild(d)
	host.root.visible = true
	host.AddChild(host, d)
	host.root.err = errors.New("schedule")
	d.Open()
	if !gui.IsMapped(d) || d.transition.CurrentValue() != 1 || d.transition.Running() {
		t.Fatal("首帧调度失败未回到最终状态")
	}
	host.root.err = nil
	d.Close()
	host.root.err = errors.New("next frame")
	host.root.frames.Emit(time.Time{})
	if gui.IsMapped(d) || d.transition.Running() {
		t.Fatal("后续帧调度失败遗留模态遮罩")
	}
	host.root.err = nil
	d.Open()
	host.root.frames.Emit(time.Now().Add(time.Second))
	d.Close()
	host.RemoveChild(d)
	if gui.IsMapped(d) || d.transition.Running() {
		t.Fatal("退出期间卸载未立即停止")
	}
}

func TestDialogBackdropPixels(t *testing.T) {
	// 透明底上的预乘 RGBA8。避开边缘，取遮罩左上和卡片中心，偶数通道减半可精确表示。
	useProgressApplication(t, &progressTestApplication{sheet: style.Sheet(
		style.Name("dialog").Part("backdrop").BackgroundColor(color.RGBA{80, 40, 20, 120}),
		style.Name("dialog").Part("card").BackgroundColor(color.White),
	)})
	d := NewDialog()
	d.Arrange(geometry.Rect(0, 0, 80, 60))
	d.transition.SetValue(.5)
	for _, scale := range []int{1, 2} {
		img := renderProgressTest(t, d, float32(scale))
		want := color.RGBA{40, 20, 10, 60}
		if img.At(2*scale, 2*scale) != want || img.At(40*scale, 30*scale) != (color.RGBA{255, 255, 255, 255}) {
			t.Fatalf("%dx 遮罩或卡片颜色不对: %v %v", scale, img.At(2*scale, 2*scale), img.At(40*scale, 30*scale))
		}
	}
	host := newProgressTestHost()
	host.AddChild(host, d)
	defer host.RemoveChild(d)
	d.transition.SetValue(.5)
	d.Close()
	if !d.transition.Running() || d.transition.CurrentValue() != .5 || renderProgressTest(t, d, 1).At(40, 30) != (color.RGBA{40, 20, 10, 60}) {
		t.Fatal("退出首帧未保留当前遮罩强度或仍绘制卡片")
	}
	d.Open()
	if !d.transition.Running() || d.transition.CurrentValue() != .5 {
		t.Fatal("反向播放未从当前遮罩强度开始")
	}
}

func TestDialogOpenAndVisibility(t *testing.T) {
	host := newProgressTestHost()
	d := NewDialog()
	d.SetChild(gui.NewButton())
	host.AddChild(host, d)
	defer host.RemoveChild(d)
	var changes []bool
	d.ConnectOpen(func(open bool) { changes = append(changes, open) })
	d.SetVisible(false)
	if !d.Opened() || d.Visible() || gui.IsMapped(d) || d.transition.Running() {
		t.Fatal("Visible 应立即隐藏且不改变 Opened")
	}
	d.Close()
	d.SetVisible(true)
	if !d.Visible() || !gui.IsVisible(d) || gui.IsMapped(d) || d.Snapshot().Visible || gui.Pick(d, geometry.Point{}) != nil {
		t.Fatal("关闭的弹窗不应参与呈现")
	}
	d.Open()
	d.Open()
	if !gui.IsMapped(d.Child()) || len(changes) != 2 || changes[0] || !changes[1] {
		t.Fatalf("打开状态通知错误 %v", changes)
	}
}

func TestDialogVisibilityDuringDismissal(t *testing.T) {
	host := newProgressTestHost()
	d := NewDialog()
	d.SetChild(gui.NewButton())
	host.AddChild(host, d)
	defer host.RemoveChild(d)
	host.root.frames.Emit(time.Now().Add(time.Second))
	d.Close()
	d.SetVisible(true)
	if !gui.IsMapped(d) || !d.transition.Running() {
		t.Fatal("重复应用可见设置中断渐隐")
	}
	d.SetVisible(false)
	if gui.IsMapped(d) || d.transition.Running() || d.Opened() {
		t.Fatal("显式隐藏应立即结束渐隐")
	}
	d.Open()
	if d.Visible() || gui.IsMapped(d) || d.transition.Running() {
		t.Fatal("隐藏期间打开不应绕过 Visible")
	}
	d.SetVisible(true)
	if !gui.IsMapped(d.Child()) || !d.Opened() {
		t.Fatal("恢复可见性后内容未映射")
	}
}

func TestDialogMappingReentryDuringEntrance(t *testing.T) {
	host := newProgressTestHost()
	d := NewDialog()
	child := splitTestChild(48, 24)
	d.SetChild(child)
	maps, unmaps := 0, 0
	child.ConnectMap(func() {
		maps++
		if maps == 1 {
			d.SetVisible(false)
		}
	})
	child.ConnectUnmap(func() { unmaps++ })
	host.AddChild(host, d)
	if d.transition.Running() || gui.IsMapped(d) || maps != 1 || unmaps != 1 {
		t.Fatal("入场期间隐藏后未完成退出")
	}
	d.SetVisible(true)
	if !d.transition.Running() || !gui.IsMapped(child) || maps != 2 || unmaps != 1 {
		t.Fatal("重新显示后映射或动画未恢复")
	}
	host.RemoveChild(d)
	if d.transition.Running() || gui.IsMapped(d) || maps != 2 || unmaps != 2 {
		t.Fatal("卸载后动画或映射残留")
	}
}
