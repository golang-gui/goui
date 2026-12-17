package gui

import (
	"errors"
	"fmt"
	"testing"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
)

func TestWindowObservedVisibility(t *testing.T) {
	// 桌面后端报告 StateEvent；状态通知内、公开查询与快照应观察到同一可见性。
	native := new(desktopTestWindow)
	w := testWindowWithSurface(&window{surfaceBase: surfaceBase{
		platformWindow: native, rootBase: rootBase{frameSuspended: true},
	}})
	if w.Visible() || w.Snapshot().Visible {
		t.Fatal("首次原生观察前不应报告可见")
	}
	var notified bool
	w.ConnectState(func(WindowState) {
		notified = true
		if w.Visible() != w.Snapshot().Visible || w.frameSuspended == w.Visible() {
			t.Fatal("状态通知早于可见性/帧状态更新")
		}
	})
	for _, step := range []struct {
		state   WindowState
		visible bool
	}{
		{WindowStateUnknown, false},
		{WindowStateNormal, true},
		{WindowStateUnknown, true},
		{WindowStateMaximized, true},
		{WindowStateMinimized, false},
		{WindowStateUnknown, false},
		{WindowStateMaximized, true},
		{WindowStateHidden, false},
		{WindowStateFullscreen, true},
		{WindowStateNormal, true},
	} {
		wasVisible := w.Visible()
		w.layoutDirty, notified = false, false
		if err := w.DispatchEvent(events.StateEvent{State: step.state}); err != nil {
			t.Fatal(err)
		}
		if !notified || w.Visible() != step.visible || w.Snapshot().Visible != step.visible || w.frameSuspended == step.visible {
			t.Fatalf("状态 %v：visible=%v snapshot=%v suspended=%v notified=%v", step.state, w.Visible(), w.Snapshot().Visible, w.frameSuspended, notified)
		}
		if step.visible && !wasVisible && !w.layoutDirty {
			t.Fatalf("状态 %v 恢复时未安排布局，已断开的控件动画无法重连", step.state)
		}
	}
	w.Destroy()
	_ = w.DispatchEvent(events.StateEvent{State: WindowStateNormal})
	if w.Visible() || w.Snapshot().Visible {
		t.Fatal("销毁后仍报告可见")
	}
}

func TestSystemSurfaceObservedVisibility(t *testing.T) {
	host := newSystemSurface(nil)
	host.claimed = true
	for _, visible := range []bool{true, false, true} {
		host.layoutDirty = false
		_ = host.DispatchEvent(events.VisibilityEvent{Visible: visible})
		if host.Visible() != visible || host.Snapshot().Visible != visible || host.frameSuspended == visible {
			t.Fatalf("系统宿主可见性未同步：visible=%v suspended=%v", host.Visible(), host.frameSuspended)
		}
		if visible && !host.layoutDirty {
			t.Fatal("系统宿主恢复时未安排布局")
		}
		// 系统 Surface 不解释桌面窗口管理事件。
		_ = host.DispatchEvent(events.StateEvent{State: WindowStateHidden})
		if host.Visible() != visible {
			t.Fatal("桌面状态改变了系统 Surface 的可见性")
		}
	}
}

func TestSurfaceIdentityAndTextLifetime(t *testing.T) {
	host := newSystemSurface(nil)
	host.claimed = true
	host.frameSuspended = false
	var public Surface = host
	if _, managed := public.(Window); managed {
		t.Fatal("系统 Surface 暴露了窗口管理")
	}
	input := NewTextInput()
	input.SetText("before")
	mounts, unmounts := 0, 0
	input.ConnectMount(func() { mounts++ })
	input.ConnectUnmount(func() { unmounts++ })
	public.SetWidget(input)
	if input.Root() != public || input.Surface() != public || input.Window() != nil {
		t.Fatal("Widget 宿主身份不正确")
	}
	if err := public.DispatchEvent(events.FocusEvent{Focused: true}); err != nil {
		t.Fatal(err)
	}
	if !public.SetFocusedWidget(input) {
		t.Fatal("无法设置逻辑焦点")
	}
	input.SetSelection(TextSelection{Anchor: 6, Caret: 6})
	if err := public.CommitText(" after"); err != nil {
		t.Fatal(err)
	}
	if input.Text() != "before after" {
		t.Fatal(input.Text())
	}
	for generation := uint64(1); generation <= 3; generation++ {
		if err := public.DispatchEvent(events.SurfaceEvent{State: platform.SurfaceState{Ready: false, Generation: generation}}); err != nil {
			t.Fatal(err)
		}
		if err := public.DispatchEvent(events.SizeEvent{Width: 320, Height: 480, PixelWidth: 640, PixelHeight: 960}); err != nil {
			t.Fatal(err)
		}
		if err := public.DispatchEvent(events.SurfaceEvent{State: platform.SurfaceState{Ready: true, Generation: generation + 1}}); err != nil {
			t.Fatal(err)
		}
	}
	if public.Widget() != input || public.FocusedWidget() != input || input.Text() != "before after" || mounts != 1 || unmounts != 0 {
		t.Fatalf("目标替换破坏逻辑树：mount=%d unmount=%d", mounts, unmounts)
	}
	info := public.Snapshot()
	if info.Bounds.Size != (geometry.Size{Width: 320, Height: 480}) || info.Controls != nil || info.Title != "" || info.Widget.Text != "before after" {
		t.Fatalf("Surface 快照错误：%+v", info)
	}
	destroyed := 0
	public.ConnectDestroy(func() { destroyed++; public.Destroy(); public.SetWidget(NewLabel("resurrect")) })
	public.Destroy()
	public.Destroy()
	if destroyed != 1 || unmounts != 1 || !input.Destroyed() || public.Widget() != nil {
		t.Fatalf("销毁重入/释放错误：destroy=%d unmount=%d", destroyed, unmounts)
	}
}

func TestSurfaceApplicationEnumeration(t *testing.T) {
	app := &application{servicesReady: true}
	host := newSystemSurface(app)
	host.claimed = true
	host.SetID("content")
	app.systemSurface = host
	managed := testWindowWithSurface(&window{surfaceBase: surfaceBase{rootBase: rootBase{app: app}, id: "managed"}})
	app.windows = []*window{managed}
	if len(app.Surfaces()) != 2 || len(app.Windows()) != 1 || len(app.Snapshot().Surfaces) != 2 {
		t.Fatal("未统一枚举 Surface 或混淆窗口管理子集")
	}
	app.quitOnLastWindowClosed = true
	app.removeWindow(managed)
	if app.quitting.Load() || len(app.Surfaces()) != 1 {
		t.Fatal("仍有系统 Surface 时关闭管理窗口触发退出")
	}
	host.Destroy()
	if app.quitting.Load() || len(app.Surfaces()) != 0 {
		t.Fatal("Surface 释放被当作退出应用")
	}
}

func TestSurfaceClaimAndShutdown(t *testing.T) {
	app := &application{servicesReady: true, windowSource: &activationTestSource{}}
	app.systemSurface = newSystemSurface(app)
	first, err := app.NewSurface(nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = app.NewSurface(nil); err != platform.ErrUnsupported {
		t.Fatalf("重复领取没有返回不支持：%v", err)
	}
	first.Destroy()
	second, err := app.NewSurface(nil)
	if err != nil || second == first {
		t.Fatalf("显式销毁后未重新创建逻辑宿主：%v", err)
	}
	root := NewLabel("owned")
	second.SetWidget(root)
	app.shutdown()
	if !root.Destroyed() || len(app.Surfaces()) != 0 {
		t.Fatal("Shutdown 没有最终释放系统 Surface")
	}
}

func TestSurfacePopoverUsesCommonOwner(t *testing.T) {
	p, native, _, app := placementFixture(t, geometry.Rect(0, 0, 300, 200))
	host := newSystemSurface(app)
	host.claimed = true
	// 只通过基础 Window 借用事实，不令逻辑 Surface 获得管理方法。
	host.platformWindow = struct{ platform.Window }{native}
	anchor := NewButton()
	host.SetWidget(anchor)
	anchor.Arrange(geometry.Rect(20, 20, 40, 30))
	app.systemSurface = host
	// 验证系统宿主仍可显式请求 Native，不以窗口管理接口推断 Popup 能力。
	p.requestedPresentation = PopoverPresentationNative
	p.anchor = anchor
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	if p.owner != host || len(host.Popovers()) != 1 || anchor.Surface() != host {
		t.Fatal("Popover 仍依赖管理窗口")
	}
	p.Hide()
	if len(host.Popovers()) != 0 {
		t.Fatal("隐藏后未从 Surface 注销")
	}
	host.Destroy()
}

type surfaceErrorLoop struct{ quitCountLoop }

func (*surfaceErrorLoop) Run() {}

type surfaceErrorNative struct {
	platform.Window
	ready     bool
	destroyed int
}

func (n *surfaceErrorNative) SurfaceState() platform.SurfaceState {
	return platform.SurfaceState{Ready: n.ready, Generation: 1}
}
func (n *surfaceErrorNative) RequestPaint() error { return nil }
func (n *surfaceErrorNative) Destroy()            { n.destroyed++; n.ready = false }

type surfaceErrorPlatform struct {
	platform.Platform
	failure error
}

func (p *surfaceErrorPlatform) NewPainter(platform.Surface) (graphics.Painter, error) {
	return nil, p.failure
}

func TestSurfacePainterFailure(t *testing.T) {
	for _, immediate := range []bool{true, false} {
		t.Run(fmt.Sprintf("ready-on-claim=%t", immediate), func(t *testing.T) {
			failure := errors.New("无法创建测试 Painter")
			native := &surfaceErrorNative{ready: immediate}
			app := &application{servicesReady: true, windowSource: &activationTestSource{}, loop: &surfaceErrorLoop{}, platform: &surfaceErrorPlatform{failure: failure}}
			core := newSystemSurface(app)
			app.systemSurface = core
			core.platformWindow, core.surface = native, native
			host, err := app.NewSurface(nil)
			if immediate {
				if !errors.Is(err, failure) || app.quitting.Load() || native.destroyed != 1 {
					t.Fatalf("同步失败未返回或错误退出：%v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			widget := newTestWidget()
			host.SetWidget(widget)
			native.ready = true
			_ = host.DispatchEvent(events.SurfaceEvent{State: native.SurfaceState()})
			_ = host.DispatchEvent(events.VisibilityEvent{Visible: true})
			_ = host.DispatchEvent(events.PaintEvent{})
			if !errors.Is(app.Run(), failure) || native.destroyed != 1 || !widget.Destroyed() {
				t.Fatal("异步创建失败未经 Run 返回或没有释放树")
			}
		})
	}
}

func TestSurfacePopoverPresentationCreationOptions(t *testing.T) {
	for _, mode := range []PopoverPresentation{PopoverPresentationAuto, PopoverPresentationNative, PopoverPresentationOverlay} {
		t.Run(fmt.Sprint(mode), func(t *testing.T) {
			app := &application{servicesReady: true, windowSource: &activationTestSource{}}
			app.systemSurface = newSystemSurface(app)
			options := SurfaceOptions{PopoverPresentation: mode}
			host, err := app.NewSurface(&options)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(host.Destroy)
			want := mode
			if want == PopoverPresentationAuto {
				want = PopoverPresentationOverlay
			}
			if surfaceCore(host).defaultPopoverPresentation != want || options.PopoverPresentation != mode {
				t.Fatal("未在领取时固定默认偏好，或修改了调用者的配置")
			}
			options.PopoverPresentation = PopoverPresentation(255)
			_ = host.DispatchEvent(events.SurfaceEvent{State: platform.SurfaceState{Ready: false, Generation: 2}})
			if surfaceCore(host).defaultPopoverPresentation != want {
				t.Fatal("调用者修改配置或目标失效改变了宿主偏好")
			}
		})
	}
	app := &application{servicesReady: true, windowSource: &activationTestSource{}}
	app.systemSurface = newSystemSurface(app)
	if host, err := app.NewSurface(&SurfaceOptions{PopoverPresentation: 255}); err == nil || host != nil || app.systemSurface.claimed {
		t.Fatal("非法配置消耗了系统宿主")
	}
	host, err := app.NewSurface(nil)
	if err != nil || surfaceCore(host).defaultPopoverPresentation != PopoverPresentationOverlay {
		t.Fatal("非法配置后未能以默认偏好领取宿主", err)
	}
	host.Destroy()
}

func TestSurfaceContentOwnershipTransfer(t *testing.T) {
	for _, intoContainer := range []bool{false, true} {
		from := testWindowWithSurface(&window{})
		to := newSystemSurface(&application{})
		to.claimed = true
		from.observeVisibility(true)
		to.observeVisibility(true)
		child, parent := newTestWidget(), newTestWidget()
		from.SetWidget(child)
		if intoContainer {
			to.SetWidget(parent)
			parent.AddChild(child)
		} else {
			to.SetWidget(child)
		}
		if from.Widget() != nil || child.Root() != to || !IsMapped(child) {
			t.Error("迁移后根内容归属错误", intoContainer)
		}
		from.Destroy()
		if child.Destroyed() || child.Root() != to || !IsMapped(child) {
			t.Error("原宿主销毁影响已迁出的控件", intoContainer)
		}
		to.Destroy()
	}
}

func TestRootSetWidgetReentry(t *testing.T) {
	for _, pop := range []bool{false, true} {
		var host interface {
			Root
			SetWidget(Widget)
			Destroy()
		}
		if pop {
			host = &popover{visible: true}
		} else {
			win := testWindowWithSurface(&window{})
			win.observeVisibility(true)
			host = win
		}
		first, obsolete, last := newTestWidget(), newTestWidget(), newTestWidget()
		host.SetWidget(first)
		first.ConnectUnmap(func() { host.SetWidget(last) })
		first.ConnectUnmount(func() {
			if first.Root() != host {
				t.Error("旧根控件过早断开")
			}
		})
		obsolete.ConnectMount(func() { t.Error("过期请求不应挂载") })
		host.SetWidget(obsolete)
		if host.Widget() != last || last.Root() != host || !IsMapped(last) || obsolete.Root() != nil || first.Root() != nil {
			t.Error("重入换根未保留最新内容", pop)
		}
		last.ConnectUnmount(func() { host.SetWidget(nil) })
		host.SetWidget(obsolete)
		if host.Widget() != nil || obsolete.Root() != nil || last.Root() != nil {
			t.Error("重入清空未生效", pop)
		}
		host.Destroy()
	}
}

func TestSurfaceContentTransferOnMap(t *testing.T) {
	a, b := testWindowWithSurface(&window{}), testWindowWithSurface(&window{})
	defer a.Destroy()
	defer b.Destroy()
	a.observeVisibility(true)
	b.observeVisibility(true)
	widget := newTestWidget()
	widget.ConnectMap(func() {
		if widget.Root() == a {
			b.SetWidget(widget)
		}
	})
	a.SetWidget(widget)
	if a.Widget() != nil || b.Widget() != widget || widget.Root() != b || !IsMapped(widget) {
		t.Fatal("初次映射回调跨宿主移交失败")
	}
}

func TestSurfaceContentTransferSourceClosing(t *testing.T) {
	from, to := testWindowWithSurface(&window{}), testWindowWithSurface(&window{})
	defer to.Destroy()
	from.observeVisibility(true)
	to.observeVisibility(true)
	w := newTestWidget()
	w.ConnectUnmap(from.Destroy)
	w.ConnectMap(func() {
		if w.Root() == from {
			to.SetWidget(w)
		}
	})
	from.SetWidget(w)
	if !w.Destroyed() || w.Root() != nil || IsMapped(w) || to.Widget() != nil {
		t.Fatal("源宿主在移交期间销毁，仍把内容转移到了目标宿主")
	}
}
