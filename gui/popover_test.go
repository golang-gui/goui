package gui

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"log"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/graphics/software"
	"github.com/golang-gui/goui/style"
)

// 原生资源检查保留在测试侧，不给通用 Popover 增加原生访问接口。
func testPopoverPopup(p *popover) platform.Popup {
	if p != nil {
		if n, ok := p.presentation.(*nativePopoverPresentation); ok {
			return n.popup
		}
	}
	return nil
}

type popoverMeasureWidget struct {
	WidgetBase
	size      geometry.Size
	onMeasure func()
}

func TestWindowPopoversFollowVisibleLifetime(t *testing.T) {
	p, native, _, app := placementFixture(t, geometry.Rect(0, 0, 1000, 1000))
	w := app.windows[0]
	maps, unmaps := 0, 0
	p.Widget().ConnectMap(func() { maps++ })
	p.Widget().ConnectUnmap(func() { unmaps++ })
	if IsMapped(p.Widget()) {
		t.Fatal("未显示的 Popover 不应映射内容")
	}
	if len(w.Popovers()) != 0 {
		t.Fatal("unshown popover was enumerated")
	}
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	if got := w.Popovers(); len(got) != 1 || got[0].Widget() != p.Widget() {
		t.Fatalf("shown popovers=%v", got)
	} else {
		got[0] = nil
		if w.Popovers()[0].Widget() != p.Widget() {
			t.Fatal("Popovers exposed the internal slice")
		}
	}
	if err := p.Show(); err != nil || len(w.Popovers()) != 1 {
		t.Fatal("repeated Show registered the same object twice")
	}
	if maps != 1 || unmaps != 0 || !IsMapped(p.Widget()) {
		t.Fatal("重复显示应仅触发一次 Map")
	}
	p.Hide()
	if maps != 1 || unmaps != 1 || IsMapped(p.Widget()) {
		t.Fatal("隐藏时应解除内容映射")
	}
	if len(w.Popovers()) != 0 {
		t.Fatal("hidden popover retained by window")
	}
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	other := testWindowWithSurface(&window{surfaceBase: surfaceBase{platformWindow: native}})
	other.SetWidget(p.Anchor()) // unmount releases the old native surface
	if len(w.Popovers()) != 0 {
		t.Fatal("anchor migration left an old window entry")
	}
	if err := p.Show(); err != nil || len(other.Popovers()) != 1 {
		t.Fatalf("new owner did not register popover: %v", err)
	}
	p.Destroy()
	if len(other.Popovers()) != 0 {
		t.Fatal("destroyed popover retained by window")
	}
}

func TestWindowPopoversRemoveBeforeClosedCallbacks(t *testing.T) {
	p, _, _, app := placementFixture(t, geometry.Rect(0, 0, 1000, 1000))
	w := app.windows[0]
	p.ConnectClosed(func() {
		if len(w.Popovers()) != 0 {
			t.Fatal("closed callback observed stale visible popovers")
		}
	})
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	p.Anchor().base().detachRoot(p.Anchor())
	if len(w.Popovers()) != 0 {
		t.Fatal("anchor unmount retained popup")
	}
}

type failedShowPopup struct{ platform.Popup }

func (*failedShowPopup) Show() error { return errors.New("native Show failed") }

type failedShowPlatform struct{ *placementPlatform }

func (p *failedShowPlatform) NewPopup(owner platform.Window, size geometry.Size, handler platform.EventHandler, options platform.PopupOptions) (platform.Popup, error) {
	native, err := p.placementPlatform.NewPopup(owner, size, handler, options)
	if err != nil {
		return nil, err
	}
	return &failedShowPopup{native}, nil
}

func TestWindowPopoversExcludeFailedShowAndOwnerDestruction(t *testing.T) {
	p, _, plat, app := placementFixture(t, geometry.Rect(0, 0, 1000, 1000))
	w := app.windows[0]
	app.platform = &failedShowPlatform{plat}
	if err := p.Show(); err == nil || len(w.Popovers()) != 0 || p.Visible() {
		t.Fatal("failed native Show registered a visible popup")
	}
	p.releasePresentation()
	app.platform = plat
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	w.Destroy()
	if len(w.Popovers()) != 0 || p.Visible() {
		t.Fatal("owner destruction retained a shown popup")
	}
}

func TestPopoverTabFocusAndModalIsolation(t *testing.T) {
	ownerRoot := newTestWidget()
	ownerRoot.SetFocusable(true)
	win := testWindowWithSurface(&window{})
	win.SetWidget(ownerRoot)
	win.SetFocusedWidget(ownerRoot)
	root, first, second := newTestWidget(), newTestWidget(), newTestWidget()
	first.SetFocusable(true)
	second.SetFocusable(true)
	root.AddChild(first)
	root.AddChild(second)
	p := &popover{modal: true, visible: true}
	p.SetWidget(root)
	win.SetModalTarget(p)
	var changes []bool
	first.ConnectFocused(func(focused bool) { changes = append(changes, focused) })
	for _, want := range []Widget{first, second, first} {
		handled := false
		e := shortcutPress(events.KeyTab, 0)
		e.Handled = &handled
		_ = win.DispatchEvent(e)
		if !handled || p.FocusedWidget() != want || !want.Focused() || !root.ContainsFocus() || win.FocusedWidget() != ownerRoot {
			t.Fatalf("modal Tab: focus=%p want=%p handled=%v", p.FocusedWidget(), want, handled)
		}
	}
	root.RemoveChild(first)
	if p.FocusedWidget() != nil || first.Focused() || root.ContainsFocus() {
		t.Fatal("popover detach retained focus")
	}
	if len(changes) != 4 || !changes[0] || changes[1] || !changes[2] || changes[3] {
		t.Fatalf("focus signals=%v, want [true false true false]", changes)
	}
	win.SetModalTarget(nil)
	p.SetFocusedWidget(second)
	p.Hide()
	if p.FocusedWidget() != nil || second.Focused() || root.ContainsFocus() {
		t.Fatal("hiding popover retained logical focus")
	}
}

func TestPopoverFocusVisibleIsolationAndReset(t *testing.T) {
	ownerRoot, popupRoot := newTestWidget(), newTestWidget()
	for _, widget := range []*testWidget{ownerRoot, popupRoot} {
		widget.SetFocusable(true)
		widget.Arrange(geometry.Rect(0, 0, 100, 100))
	}
	win := testWindowWithSurface(&window{})
	win.SetWidget(ownerRoot)
	p := &popover{rootBase: rootBase{width: 100, height: 100}, modal: true, visible: true}
	p.SetWidget(popupRoot)
	t.Cleanup(func() { p.SetWidget(nil); win.SetWidget(nil) })
	_ = win.DispatchEvent(shortcutPress(events.KeyTab, 0))
	win.SetModalTarget(p)
	_ = win.DispatchEvent(shortcutPress(events.KeyTab, 0))
	if !ownerRoot.FocusVisible() || !popupRoot.FocusVisible() {
		t.Fatal("modal navigation changed the owner's input mode")
	}
	_ = p.DispatchEvent(events.PointerEvent{EventType: events.PointerDown, Position: geometry.Point{X: 5, Y: 5}, Button: events.PointerButtonLeft})
	if !ownerRoot.FocusVisible() || popupRoot.FocusVisible() || !popupRoot.Focused() {
		t.Fatal("popup pointer mode leaked to owner or changed logical focus")
	}
	_ = win.DispatchEvent(shortcutPress(events.KeyTab, 0))
	// 透明角内按下只清理本层焦点提示。
	_ = p.DispatchEvent(events.PointerEvent{EventType: events.PointerDown, Position: geometry.Point{X: -1, Y: -1}})
	if popupRoot.FocusVisible() || !ownerRoot.FocusVisible() {
		t.Fatal("popup outside press did not independently clear hints")
	}
	_ = win.DispatchEvent(shortcutPress(events.KeyTab, 0))
	p.target = &popoverTarget{host: p}
	p.ConnectOutsidePress(func(events.PointerEvent) { p.Hide(); win.SetModalTarget(nil) })
	_ = win.DispatchEvent(events.PointerEvent{EventType: events.PointerDown})
	if ownerRoot.FocusVisible() || !ownerRoot.Focused() || popupRoot.FocusVisible() || p.FocusedWidget() != nil {
		t.Fatal("owner outside press or popup Hide retained keyboard hints")
	}
	// Reopening and programmatically focusing starts without the old popup mode.
	p.visible = true
	p.SetFocusedWidget(popupRoot)
	if popupRoot.FocusVisible() {
		t.Fatal("reopened popup inherited the hidden session's keyboard mode")
	}
}

func (w *popoverMeasureWidget) Measure(layout.Constraint) layout.Measurement {
	if w.onMeasure != nil {
		w.onMeasure()
	}
	return layout.Measured(w.size)
}

type recordingPlatformPopup struct {
	width, height float32
	observed      *geometry.Size
}

func (*recordingPlatformPopup) NativeHandle() uintptr           { return 1 }
func (*recordingPlatformPopup) Transparent() bool               { return false }
func (*recordingPlatformPopup) Draw(image.Image) error          { return nil }
func (*recordingPlatformPopup) RequestPaint() error             { return nil }
func (*recordingPlatformPopup) Destroy()                        {}
func (*recordingPlatformPopup) SetPosition(float32, float32)    {}
func (p *recordingPlatformPopup) SetSize(width, height float32) { p.width, p.height = width, height }
func (*recordingPlatformPopup) Show() error                     { return nil }
func (*recordingPlatformPopup) Hide() error                     { return nil }
func (p *recordingPlatformPopup) ClientSize() (geometry.Size, geometry.Size, error) {
	size := geometry.Size{Width: p.width, Height: p.height}
	if p.observed != nil {
		size = *p.observed
	}
	return size, size, nil
}
func (*recordingPlatformPopup) Repaint() error { return nil }

// 模态层独占键盘和指针输入，外部按下和失焦只发送信号。
func TestWindowForwardsToPopover(t *testing.T) {
	winRoot := newTestWidget()
	winRoot.Arrange(geometry.Rect(0, 0, 100, 100))
	var winCalls []string
	winRoot.AddEventController(newRecordingController("win", PhaseTarget, &winCalls, nil))
	win := testWindowWithSurface(&window{surfaceBase: surfaceBase{root: winRoot}})

	content := newTestWidget()
	content.Arrange(geometry.Rect(0, 0, 60, 40))
	var popCalls []string
	content.AddEventController(newRecordingController("pop", PhaseTarget, &popCalls, nil))

	p := &popover{modal: true}
	p.SetWidget(content)
	p.visible = true
	p.target = &popoverTarget{host: p}
	win.addPopover(p)
	win.SetModalTarget(p)

	dismisses := 0
	p.ConnectOutsidePress(func(events.PointerEvent) { dismisses++ })
	p.ConnectOwnerFocus(func(focused bool) {
		if !focused {
			dismisses++
		}
	})

	// Outside click (the owner only ever receives clicks outside the popover).
	win.DispatchEvent(events.PointerEvent{EventType: events.PointerDown, Position: geometry.Point{X: 5, Y: 5}})
	if dismisses != 1 {
		t.Fatalf("PointerDown: dismisses=%d, want 1", dismisses)
	}
	if len(winCalls) != 0 {
		t.Fatalf("PointerDown should be swallowed, winCalls=%v", winCalls)
	}

	// Escape 只进入键盘分发。
	win.DispatchEvent(events.KeyEvent{EventType: events.KeyDown, Key: events.KeyEscape})
	if dismisses != 1 {
		t.Fatalf("Esc: dismisses=%d, want 1", dismisses)
	}

	// A non-Esc key is forwarded to the popover's content, not the window's tree.
	win.DispatchEvent(events.KeyEvent{EventType: events.KeyDown, Key: events.KeyEnter})
	if dismisses != 1 {
		t.Fatalf("non-Esc key must not dismiss, dismisses=%d", dismisses)
	}
	if len(popCalls) == 0 {
		t.Fatalf("non-Esc key should reach popover content, popCalls empty")
	}
	if len(winCalls) != 0 {
		t.Fatalf("non-Esc key should not reach window tree, winCalls=%v", winCalls)
	}

	// 失焦仅发送通知。
	win.DispatchEvent(events.FocusEvent{Focused: false})
	if dismisses != 2 {
		t.Fatalf("FocusEvent{false}: dismisses=%d, want 2", dismisses)
	}
}

// A widget hosted in a popover reaches the popover as its host for repaint and
// layout requests — Window() is nil there, so those must go through Root.
func TestPopoverHostsWidgetForRepaintAndLayout(t *testing.T) {
	p := &popover{}
	content := newTestWidget()
	p.SetWidget(content)

	if content.Root() != Root(p) {
		t.Fatalf("content.Root() should be the popover")
	}
	if content.Window() != nil {
		t.Fatalf("content.Window() should be nil for a popover-hosted widget")
	}

	p.layoutDirty = false
	content.RequestLayout()
	if !p.layoutDirty {
		t.Fatalf("RequestLayout on popover content should reach the popover (mark it dirty)")
	}
}

func TestPopoverResizeKeepsObservedNativeSizeUntilSizeEvent(t *testing.T) {
	// 可见实例提交尺寸：原生按整数像素向外取整，查询和通知仍报告实际 50 DIP。
	native := &recordingPlatformPopup{observed: &geometry.Size{Width: 120, Height: 50}}
	p := &popover{rootBase: rootBase{width: 120, height: 50, pixelWidth: 120, pixelHeight: 50},
		presentation: &nativePopoverPresentation{popup: native},
		visible:      true,
		widget:       &popoverMeasureWidget{size: geometry.Size{Width: 120, Height: 49.65625}}}

	p.measureAndSize()
	if native.width != 120 || native.height != 49.65625 {
		t.Fatalf("native size request = %gx%g, want 120x49.65625", native.width, native.height)
	}
	if p.width != 120 || p.height != 50 {
		t.Fatalf("host size changed before SizeEvent: %gx%g, want authoritative 120x50", p.width, p.height)
	}

	p.onEvent(events.SizeEvent{Width: 120, Height: 51, PixelWidth: 120, PixelHeight: 51})
	if p.width != 120 || p.height != 51 {
		t.Fatalf("host size after SizeEvent = %gx%g, want 120x51", p.width, p.height)
	}
}

// A modal popover registers itself as the window's modal target and resigns when
// it stops being modal — through the public Window.SetModalTarget API only.
func TestPopoverModalTogglesWindowModalTarget(t *testing.T) {
	win := testWindowWithSurface(&window{surfaceBase: surfaceBase{root: newTestWidget()}})
	p := &popover{owner: win, visible: true}

	p.becomeModalTarget()
	if win.modalTarget == nil {
		t.Fatalf("a modal popover should register itself as the owner's modal target")
	}
	p.resignModalTarget()
	if win.modalTarget != nil {
		t.Fatalf("resigning should clear the window's modal target")
	}
}

func TestPopoverSetWidgetMigratesFromWindow(t *testing.T) {
	win := testWindowWithSurface(&window{})
	content := newTestWidget()
	win.SetWidget(content)

	unmounted := false
	content.ConnectUnmount(func() { unmounted = true })

	// Migrating the widget from the window into the popover must emit the
	// unmount notification and re-mount under the
	// popover.
	p := &popover{}
	p.SetWidget(content)
	if !unmounted {
		t.Fatal("migration to popover should emit unmount on the old root")
	}
	if win.Widget() != nil {
		t.Error("原窗口仍持有内容")
	}
	win.Destroy()
	if content.Destroyed() {
		t.Fatal("原窗口销毁了浮层的内容")
	}
	if content.Root() != p {
		t.Fatalf("content should be mounted under the popover, got %v", content.Root())
	}
	if p.Widget() != content {
		t.Fatal("popover content should be set")
	}
}

func TestPopoverConnectClosedFiresOnHideOnce(t *testing.T) {
	p := NewPopover(newTestWidget(), nil)
	closed := 0
	p.ConnectClosed(func() { closed++ })

	p.Hide() // not visible yet → no fire
	if closed != 0 {
		t.Fatalf("Hide on a hidden popover must not fire closed, got %d", closed)
	}
}

func TestPopoverSurfacePreservesBorderSides(t *testing.T) {
	p, _, _, app := placementFixture(t, geometry.Rect(0, 0, 200, 150))
	p.SetStyleName("popover")
	for _, sides := range []style.BorderSides{0, style.BorderTop | style.BorderBottom, style.BorderAll} {
		app.style = style.Sheet(style.Name("popover").BorderWidth(2).BorderColor(color.Black).BorderSides(sides))
		_, border, _ := p.surfaceStyle()
		if got, set := border.BorderSides(); !set || got != sides {
			t.Fatalf("宿主重建边框样式丢失边集合：%v/%v，期望%v", got, set, sides)
		}
	}
}

// 非模态表面不抢键盘，外部按下关闭后仍沿原窗口事件路径完成一次点击。
func TestPopoverModelessDismissalAndExplicitKeys(t *testing.T) {
	p, _, _, app := placementFixture(t, geometry.Rect(0, 0, 1000, 800))
	w := app.windows[0]
	anchor := p.anchor
	w.SetWidget(nil)
	root := newTestWidget()
	root.AddChild(anchor)
	other := NewButton()
	root.AddChild(other)
	w.SetWidget(root)
	root.Arrange(geometry.Rect(0, 0, 400, 300))
	anchor.Arrange(geometry.Rect(20, 20, 100, 40))
	other.Arrange(geometry.Rect(200, 20, 100, 40))
	t.Cleanup(w.Destroy)
	keys, ownerKeys, clicks, dismissed := 0, 0, 0, 0
	key := NewKeyEventController()
	key.ConnectKeyDown(func(EventContext, events.KeyEvent) { keys++ })
	p.Widget().AddEventController(key)
	p.Widget().SetFocusable(true)
	ownerKey := NewKeyEventController()
	ownerKey.ConnectKeyDown(func(EventContext, events.KeyEvent) { ownerKeys++ })
	anchor.AddEventController(ownerKey)
	other.ConnectClicked(func() { clicks++ })
	var outside []geometry.Point
	p.ConnectOutsidePress(func(e events.PointerEvent) {
		outside = append(outside, e.Position)
		if !containsPoint(anchor.base().windowRect(), e.Position) {
			dismissed++
			p.Hide()
		}
	})
	p.ConnectOwnerFocus(func(focused bool) {
		if !focused {
			dismissed++
			p.Hide()
		}
	})
	show := func() {
		t.Helper()
		if err := p.Show(); err != nil {
			t.Fatal(err)
		}
		p.SetFocusedWidget(p.Widget())
	}
	if p.Modal() {
		t.Fatal("默认策略不是被动非模态面")
	}

	show()
	w.SetFocusedWidget(anchor)
	if err := w.DispatchEvent(shortcutPress(events.KeyQ, 0)); err != nil {
		t.Fatal(err)
	}
	if ownerKeys != 1 || keys != 0 {
		t.Fatal("非模态面自动抢走了键盘")
	}
	if err := p.DispatchEvent(shortcutPress(events.KeyQ, 0)); err != nil {
		t.Fatal(err)
	}
	if keys != 1 {
		t.Fatal("显式键盘转发没有进入普通控制器")
	}
	press := func(x float32) {
		t.Helper()
		for _, kind := range []events.EventType{events.PointerDown, events.PointerUp} {
			if err := w.DispatchEvent(events.PointerEvent{EventType: kind, Position: geometry.Point{X: x, Y: 30}, Button: events.PointerButtonLeft}); err != nil {
				t.Fatal(err)
			}
		}
	}
	press(40)
	if !p.Visible() || dismissed != 0 || len(outside) != 1 || outside[0] != (geometry.Point{X: 40, Y: 30}) {
		t.Fatal("锚点按下应发送 Owner 坐标，由调用方决定是否关闭")
	}
	press(220)
	if p.Visible() || clicks != 1 || dismissed != 1 {
		t.Fatal("外部关闭吞掉、重复或阻止了原点击", clicks, dismissed)
	}
	if err := p.DispatchEvent(shortcutPress(events.KeyQ, 0)); err == nil {
		t.Fatal("隐藏面仍接受键盘")
	}
	show()
	w.SetFocusedWidget(anchor)
	handled := false
	e := shortcutPress(events.KeyEscape, 0)
	e.Handled = &handled
	if err := w.DispatchEvent(e); err != nil {
		t.Fatal(err)
	}
	// 非模态表面不拦截 Owner 的 Escape。
	if !p.Visible() || dismissed != 1 || handled || keys != 1 || ownerKeys != 2 {
		t.Fatal("非模态表面拦截了 Escape", keys, ownerKeys, dismissed)
	}
	p.SetModal(true)
	show()
	if err := w.DispatchEvent(shortcutPress(events.KeyEscape, 0)); err != nil {
		t.Fatal(err)
	}
	if !p.Visible() || dismissed != 1 || keys != 2 {
		t.Fatal("持久模态面的 Esc 没有交给内容", keys, dismissed)
	}

	if err := w.DispatchEvent(events.FocusEvent{Focused: false}); err != nil {
		t.Fatal(err)
	}
	if p.Visible() || dismissed != 2 {
		t.Fatal("失焦没有请求关闭")
	}
}

// 原生面被替换后，旧面的延迟释放不能撤销新的模态登记。
func TestPopoverResignKeepsReplacementTarget(t *testing.T) {
	w := testWindowWithSurface(&window{})
	old, next := &popover{owner: w}, &popover{owner: w}
	w.SetModalTarget(next)
	old.resignModalTarget()
	if w.modalTarget != next {
		t.Fatal("旧面清除了替换目标")
	}
	next.resignModalTarget()
	if w.modalTarget != nil {
		t.Fatal("当前目标没有正确撤销")
	}
}

func TestPopoverModelessDismissalReentry(t *testing.T) {
	for _, action := range []string{"new surface", "new root", "destroy"} {
		t.Run(action, func(t *testing.T) {
			p, _, _, app := placementFixture(t, geometry.Rect(0, 0, 1000, 800))
			w := app.windows[0]
			w.SetWidget(nil)
			root := newTestWidget()
			root.AddChild(p.anchor)
			button := NewButton()
			root.AddChild(button)
			w.SetWidget(root)
			root.Arrange(geometry.Rect(0, 0, 400, 300))
			p.anchor.Arrange(geometry.Rect(0, 0, 80, 40))
			button.Arrange(geometry.Rect(150, 0, 100, 40))
			t.Cleanup(w.Destroy)

			var replacement Popover
			p.ConnectOutsidePress(func(events.PointerEvent) {
				p.Hide()
				switch action {
				case "new surface":
					replacement = NewPopover(p.anchor, nil)
					replacement.SetWidget(&popoverMeasureWidget{size: geometry.Size{Width: 20, Height: 20}})
					if err := replacement.Show(); err != nil {
						t.Fatal(err)
					}
					t.Cleanup(replacement.Destroy)
				case "new root":
					w.SetWidget(button)
					button.Arrange(geometry.Rect(0, 0, 400, 300))
				case "destroy":
					w.Destroy()
				}
			})
			if err := p.Show(); err != nil {
				t.Fatal(err)
			}
			if err := w.DispatchEvent(events.PointerEvent{EventType: events.PointerDown, Position: geometry.Point{X: 180, Y: 20}, Button: events.PointerButtonLeft}); err != nil {
				t.Fatal(err)
			}
			if button.State().Has(style.Pressed) {
				t.Fatal("旧事件泄漏给关闭回调改变后的界面")
			}
			if replacement != nil && !replacement.Visible() {
				t.Fatal("新面被原始关闭事件再次关闭")
			}
		})
	}
}

func TestPopoverReopenedDuringFocusReset(t *testing.T) {
	p, _, _, app := placementFixture(t, geometry.Rect(0, 0, 1000, 800))
	p.SetModal(true)

	p.Widget().SetFocusable(true)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	p.SetFocusedWidget(p.Widget())
	reopen, closed := true, 0
	p.ConnectClosed(func() { closed++ })
	p.Widget().ConnectFocused(func(focused bool) {
		if !focused && reopen {
			reopen = false
			if err := p.Show(); err != nil {
				t.Fatal(err)
			}
		}
	})
	p.Hide()
	w := app.windows[0]
	if !p.Visible() || w.modalTarget != p || len(w.Popovers()) != 1 || closed != 1 {
		t.Fatal("旧 Hide 清理了回调重新显示的面", p.Visible(), closed)
	}
	p.Hide()
	if p.Visible() || w.modalTarget != nil || closed != 2 {
		t.Fatal("重新显示后的正常关闭没有完成")
	}
}

// 使用原生浮窗替身，所有鼠标输入仍经过 Popover.DispatchEvent。
func popoverHoverFixture(t *testing.T) (*popover, *testWidget, *testWidget) {
	t.Helper()
	p, _, _, _ := placementFixture(t, geometry.Rect(0, 0, 1000, 800))
	root, first, second := newTestWidget(), newTestWidget(), newTestWidget()
	root.SetMinSize(geometry.Size{Width: 100, Height: 100})
	root.AddChild(first)
	root.AddChild(second)
	for _, row := range []*testWidget{first, second} {
		row.AddEventController(NewMotionEventController())
	}
	p.SetWidget(root)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	root.Arrange(geometry.Rect(0, 0, 100, 100))
	first.Arrange(geometry.Rect(5, 5, 90, 35))
	second.Arrange(geometry.Rect(5, 50, 90, 35))
	return p, first, second
}

func TestPopoverCloseClearsHover(t *testing.T) {
	for _, release := range []bool{false, true} {
		t.Run(fmt.Sprintf("release=%t", release), func(t *testing.T) {
			p, first, second := popoverHoverFixture(t)
			motion := first.EventControllers()[0].(*MotionEventController)
			second.SetState(style.Selected, true)
			leaves := 0
			motion.ConnectContainsHover(func(inside bool) {
				if !inside {
					leaves++
				}
			})
			for range 3 {
				if err := p.DispatchEvent(events.PointerEvent{EventType: events.PointerMove, Position: first.windowRect().Center()}); err != nil {
					t.Fatal(err)
				}
				if !first.State().Has(style.Hovered) || !motion.Hover() || !motion.ContainsHover() {
					t.Fatal("没有建立初始悬停")
				}
				before := leaves
				if release {
					p.releasePresentation()
				} else {
					p.Hide()
				}
				if p.Widget().State().Has(style.Hovered) || first.Snapshot().Hovered || second.Snapshot().Hovered ||
					motion.Hover() || motion.ContainsHover() || leaves != before+1 || !second.State().Has(style.Selected) {
					t.Fatal("关闭后控件、快照、控制器的悬停状态不一致，或错误清除了选中状态")
				}
				if err := p.Show(); err != nil {
					t.Fatal(err)
				}
				if err := p.DispatchEvent(events.PointerEvent{EventType: events.PointerMove, Position: second.windowRect().Center()}); err != nil {
					t.Fatal(err)
				}
				if first.Snapshot().Hovered || !second.Snapshot().Hovered || !second.Snapshot().Selected {
					t.Fatal("重新显示后保留旧行悬停，或丢失当前行的正常悬停／选中")
				}
			}
		})
	}
}

func TestPopoverHoverLeaveReentry(t *testing.T) {
	for _, action := range []string{"reopen", "replace", "destroy"} {
		t.Run(action, func(t *testing.T) {
			p, first, second := popoverHoverFixture(t)
			motion := first.EventControllers()[0].(*MotionEventController)
			armed, closed := true, 0
			p.ConnectClosed(func() { closed++ })
			motion.ConnectHover(func(inside bool) {
				if inside || !armed {
					return
				}
				armed = false
				if action == "destroy" {
					p.Destroy()
					return
				}
				if action == "replace" {
					second = newTestWidget()
					second.SetMinSize(geometry.Size{Width: 100, Height: 100})
					second.AddEventController(NewMotionEventController())
					p.SetWidget(second)
				}
				if err := p.Show(); err != nil {
					t.Fatal(err)
				}
				if action == "replace" {
					second.Arrange(geometry.Rect(0, 0, 100, 100))
				}
				if err := p.DispatchEvent(events.PointerEvent{EventType: events.PointerMove, Position: second.windowRect().Center()}); err != nil {
					t.Fatal(err)
				}
			})
			if err := p.DispatchEvent(events.PointerEvent{EventType: events.PointerMove, Position: first.windowRect().Center()}); err != nil {
				t.Fatal(err)
			}
			p.Hide()
			if action == "destroy" {
				if !p.destroyed || p.Visible() || first.State().Has(style.Hovered) {
					t.Fatal("离开回调销毁后仍保留悬停或浮窗")
				}
				return
			}
			currentMotion := second.EventControllers()[0].(*MotionEventController)
			if !p.Visible() || closed != 1 || !second.State().Has(style.Hovered) || !currentMotion.ContainsHover() || len(p.dispatcher.hoverPath) == 0 {
				t.Fatal("旧的关闭清理覆盖了离开回调中新显示表面的输入状态")
			}
			p.Hide()
			if p.Visible() || second.State().Has(style.Hovered) || currentMotion.ContainsHover() {
				t.Fatal("重新显示后的正常关闭未清理悬停")
			}
		})
	}
}

// 登记模态输入会取消 owner 手势，取消回调可能打开另一表面。
func TestPopoverModalShowReentryDoesNotOwnReplacement(t *testing.T) {
	p, _, _, app := placementFixture(t, geometry.Rect(0, 0, 1000, 800))
	w := app.windows[0]
	w.focused = true
	w.root.Arrange(geometry.Rect(0, 0, 100, 60))
	replacement := NewPopover(p.anchor, nil).(*popover)
	replacement.SetModal(true)

	replacement.SetWidget(&popoverMeasureWidget{size: geometry.Size{Width: 20, Height: 20}})
	t.Cleanup(replacement.Destroy)
	var click *ClickEventController
	for _, controller := range p.anchor.EventControllers() {
		if c, ok := controller.(*ClickEventController); ok {
			click = c
			break
		}
	}
	if click == nil {
		t.Fatal("anchor controller missing")
	}
	reentered := false
	click.ConnectPressedChanged(func(pressed bool) {
		if !pressed && !reentered {
			reentered = true
			if err := replacement.Show(); err != nil {
				t.Fatal(err)
			}
		}
	})
	if err := w.DispatchEvent(events.PointerEvent{EventType: events.PointerDown, Position: geometry.Point{X: 20, Y: 20}, Button: events.PointerButtonLeft}); err != nil {
		t.Fatal(err)
	}
	if !click.Pressed() || reentered || w.dispatcher.gesture == nil {
		t.Fatalf("无效的按下初态：pressed=%v reentered=%v", click.Pressed(), reentered)
	}
	p.SetModal(true)

	if err := p.Show(); err == nil {
		t.Fatalf("Show 在登记回调替换输入目标后仍报告成功：reentered=%v current=%p expected=%p", reentered, w.modalTarget, replacement)
	}
	if !reentered || !replacement.Visible() || w.modalTarget != replacement || p.Visible() {
		t.Fatal("失效的 Show 覆盖或保留了旧表面")
	}
}

func TestPopoverDismissalSkipsReopenedPresentation(t *testing.T) {
	p, _, _, app := placementFixture(t, geometry.Rect(0, 0, 1000, 800))

	p.ConnectOwnerFocus(func(bool) { p.Hide() })
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	next := NewPopover(p.anchor, nil)

	next.SetWidget(&popoverMeasureWidget{size: geometry.Size{Width: 20, Height: 20}})
	t.Cleanup(next.Destroy)
	next.ConnectOwnerFocus(func(bool) {
		next.Hide()
		p.Hide()
		if err := p.Show(); err != nil {
			t.Fatal(err)
		}
	})
	if err := next.Show(); err != nil {
		t.Fatal(err)
	}
	if err := app.windows[0].DispatchEvent(events.FocusEvent{Focused: false}); err != nil {
		t.Fatal(err)
	}
	if !p.Visible() || next.Visible() {
		t.Fatal("原事件关闭了回调重新显示的面")
	}
}

func TestPopoverCannotOpenFromOwnerDestroy(t *testing.T) {
	p, _, _, app := placementFixture(t, geometry.Rect(0, 0, 1000, 800))
	called := false
	app.windows[0].ConnectDestroy(func() {
		called = true
		if err := p.Show(); err == nil {
			t.Fatal("销毁中的 owner 仍创建了原生面")
		}
	})
	app.windows[0].Destroy()
	if !called || p.Visible() || testPopoverPopup(p) != nil {
		t.Fatal("销毁期间重入 Show 遗留资源")
	}
}

// 原生透明面仍接收阴影区域内的指针；非模态 Bottom 不得挡住锚点按钮。
func TestPopoverModelessAnchorExcludesShadow(t *testing.T) {
	for _, tc := range []struct {
		name                       string
		anchorY                    float32
		constrained                bool
		wantTop, wantBottom, wantY float32
	}{
		{"below", 40, true, 0, 24, 72},
		{"above", 160, true, 16, 0, 104},
		{"unconstrained", 40, false, 0, 24, 72},
		{"overlapping", 80, true, 16, 24, 64},
	} {
		t.Run(tc.name, func(t *testing.T) {
			height := float32(40)
			if tc.name == "overlapping" {
				height = 180
			}
			snapshot := popoverPlacementSnapshot{anchor: geometry.Rect(30, tc.anchorY, 80, 32), placement: PopoverPlacementBottom, workArea: geometry.Rect(0, 0, 300, 220), constrained: tc.constrained}
			i := snapshot.trimAnchorShadow(geometry.Size{Width: 100, Height: height}, popoverInsets{20, 16, 20, 24})
			if i.top != tc.wantTop || i.bottom != tc.wantBottom {
				t.Fatal("阴影裁剪错误", i)
			}
			pos := snapshot.position(geometry.Size{Width: 140, Height: height + i.top + i.bottom}, i)
			if tc.name == "overlapping" {
				if snapshot.anchorSide != 0 {
					t.Fatal("超高内容改变原滑移规则")
				}
				return
			}
			if pos.Y != tc.wantY {
				t.Fatal("主体没有贴住锚点", pos)
			}
			if snapshot.anchorSide > 0 && pos.Y < tc.anchorY+32 || snapshot.anchorSide < 0 && pos.Y+height+i.top+i.bottom > tc.anchorY {
				t.Fatal("原生表面挡住锚点", pos, i)
			}
			// 向外取整多半像素后仍不侵入锚点。
			rounded := snapshot.position(geometry.Size{Width: 140.5, Height: height + i.top + i.bottom + .5}, i)
			if snapshot.anchorSide > 0 && rounded.Y < tc.anchorY+32 || snapshot.anchorSide < 0 && rounded.Y+height+i.top+i.bottom+.5 > tc.anchorY+.5 {
				t.Fatal("原生取整改变锚点关系", rounded)
			}
		})
	}
}

func TestPopoverModelessNativeShadowDoesNotCoverAnchor(t *testing.T) {
	for _, above := range []bool{false, true} {
		t.Run(fmt.Sprint(above), func(t *testing.T) {
			p, _, _, app := placementFixture(t, geometry.Rect(0, 0, 400, 300))
			p.transparent = true
			p.SetStyleName("popover")
			app.style = style.Sheet(style.Name("popover").Shadow(style.Shadow{Color: color.Black, BlurRadius: 16, Offset: geometry.Point{Y: 4}}))
			anchor := geometry.Rect(80, 40, 60, 32)
			if above {
				anchor.Y = 260 // 主体本身放不下时才翻转，不能再依赖阴影触发。
			}
			p.anchor.Arrange(anchor)
			p.SetPlacement(PopoverPlacementBottom)
			if err := p.Show(); err != nil {
				t.Fatal(err)
			}
			settlePlacement(t, p)
			if above {
				if p.insets.bottom != 0 || p.requestedPosition.Y+p.height > anchor.Y {
					t.Fatal("原生阴影挡住上方菜单的锚点", p.requestedPosition, p.insets, p.height)
				}
			} else if p.insets.top != 0 || p.requestedPosition.Y < anchor.Y+anchor.Height {
				t.Fatal("原生阴影挡住下方菜单的锚点", p.requestedPosition, p.insets)
			}
		})
	}
}

func TestPopoverNativeTerminationPreservesContent(t *testing.T) {
	for _, inFrame := range []bool{false, true} {
		t.Run(fmt.Sprint(inFrame), func(t *testing.T) {
			p, _, plat, _ := placementFixture(t, geometry.Rect(0, 0, 1000, 1000))
			p.SetModal(true)
			content := p.Widget()
			if err := p.Show(); err != nil {
				t.Fatal(err)
			}
			settlePlacement(t, p)
			old := plat.natives[0]
			backend := &lifecyclePainter{}
			p.painter = backend
			p.presentation.(*nativePopoverPresentation).painter = backend // 探针替换实际资源所有者。
			closed := 0
			p.ConnectClosed(func() { closed++ })
			terminate := func() { old.handler(events.DestroyEvent{}) }
			if inFrame {
				backend.onBegin = terminate
				p.paint()
			} else {
				terminate()
			}
			old.handler(events.DestroyEvent{})
			old.handler(events.PaintEvent{})
			if p.Visible() || testPopoverPopup(p) != nil || p.painter != nil || p.destroyed || content.base().destroyed || p.Widget() != content || closed != 1 || !old.destroyed {
				t.Fatalf("终止后状态错误: visible=%v destroyed=%v closed=%d", p.Visible(), p.destroyed, closed)
			}
			want := []string{"destroy"}
			if inFrame {
				want = []string{"begin", "end", "destroy"}
			}
			if fmt.Sprint(backend.calls) != fmt.Sprint(want) {
				t.Fatalf("calls=%v want=%v", backend.calls, want)
			}
			if err := p.Show(); err != nil {
				t.Fatal(err)
			}
			if len(plat.natives) != 2 || p.Widget() != content || !p.Visible() {
				t.Fatal("内容没有在新原生表面中复用")
			}
			old.handler(events.DestroyEvent{})
			old.handler(events.PaintEvent{})
			if !p.Visible() || closed != 1 || testPopoverPopup(p) != plat.natives[1] {
				t.Fatal("旧表面的事件污染了重新打开的 Popover")
			}
			p.Destroy()
			if p.Widget() != nil || content.Root() != nil || closed != 2 {
				t.Fatal("最终 Destroy 没有解除内容的挂载")
			}
		})
	}
}

func (*recordingPlatformPopup) SurfaceState() platform.SurfaceState {
	return platform.SurfaceState{Ready: true, Generation: 1}
}

func TestPopoverFocusPolicyDoesNotInheritFromAnchor(t *testing.T) {
	root, anchor := newTestWidget(), newTestWidget()
	root.AddChild(anchor)
	root.SetCanContainFocus(false)
	win := testWindowWithSurface(&window{})
	win.SetWidget(root)
	p := &popover{anchor: anchor}
	popupRoot, child := newTestWidget(), newTestWidget()
	child.SetFocusable(true)
	popupRoot.AddChild(child)
	p.SetWidget(popupRoot)
	t.Cleanup(p.Destroy)
	t.Cleanup(win.Destroy)
	if !p.SetFocusedWidget(child) {
		t.Fatal("Popover从锚点错误继承了准入限制")
	}
	popupRoot.SetCanContainFocus(false)
	if p.FocusedWidget() != nil || p.SetFocusedWidget(child) || child.Focused() || popupRoot.ContainsFocus() {
		t.Fatal("Popover自身焦点准入没有生效")
	}
}

// --- Popover 锚点切换与资源复用 ---

func ordinaryReuseFixture(t *testing.T) (*popover, *window, *transientTestPlatform, *testWidget, *testWidget) {
	t.Helper()
	w, plat, makeClient := transientFixture(t)
	a, b := newTestWidget(), newTestWidget()
	tree := newTestWidget()
	tree.AddChild(a)
	tree.AddChild(b)
	w.SetWidget(tree)
	tree.Arrange(geometry.Rect(0, 0, 400, 300))
	a.Arrange(geometry.Rect(10, 20, 80, 30))
	b.Arrange(geometry.Rect(210, 40, 90, 30))
	p := NewPopover(a, nil).(*popover)
	p.SetWidget(makeClient(nil).Widget())
	t.Cleanup(p.Destroy)
	return p, w, plat, a, b
}

func TestPopoverSetAnchorReusesNativeWithinSurface(t *testing.T) {
	p, w, plat, a, b := ordinaryReuseFixture(t)
	mounts, unmounts, closed := 0, 0, 0
	content := newTestWidget()
	content.SetMinSize(geometry.Size{Width: 60, Height: 30})
	content.ConnectMount(func() { mounts++ })
	content.ConnectUnmount(func() { unmounts++ })
	p.SetWidget(content)
	p.ConnectClosed(func() { closed++ })
	p.SetPlacement(PopoverPlacementBottom)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	native, painter := testPopoverPopup(p), p.painter
	if len(w.ownedPopovers) != 1 {
		t.Fatal("可见实例没有登记资源归属")
	}
	p.SetAnchor(a)
	if !p.Visible() || closed != 0 {
		t.Fatal("相同锚点改变了显示")
	}
	p.SetAnchor(b)
	if p.Visible() || p.Anchor() != b || closed != 1 || len(plat.natives) != 1 {
		t.Fatal("SetAnchor 没有只结束旧显示并保留资源")
	}
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	if testPopoverPopup(p) != native || p.painter != painter || content.Root() != p || mounts != 1 || unmounts != 0 {
		t.Fatal("同 Surface 换锚点重建资源或重复挂载")
	}
	if p.requestedPosition != (geometry.Point{X: 210, Y: 70}) {
		t.Fatal("没有使用新锚点定位", p.requestedPosition)
	}
	w.Widget().(*testWidget).RemoveChild(a)
	if !p.Visible() {
		t.Fatal("旧锚点卸载关闭了新显示")
	}
	p.Hide()
	if len(w.Popovers()) != 0 || len(w.ownedPopovers) != 1 {
		t.Fatal("可见枚举与隐藏资源归属混淆")
	}
	w.Destroy()
	if !plat.natives[0].destroyed || p.painter != nil || content.Root() != nil || len(w.ownedPopovers) != 0 {
		t.Fatal("Surface 未释放隐藏普通 Popover")
	}
}

func TestPopoverSetAnchorRebuildsAcrossSurfaces(t *testing.T) {
	p, old, plat, _, _ := ordinaryReuseFixture(t)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	native, painter := testPopoverPopup(p), p.painter
	other := testWindowWithSurface(&window{surfaceBase: surfaceBase{platformWindow: &placementWindow{area: geometry.Rect(0, 0, 1000, 800)}}})
	t.Cleanup(other.Destroy)
	anchor := newTestWidget()
	other.SetWidget(anchor)
	anchor.Arrange(geometry.Rect(50, 60, 40, 30))
	p.SetAnchor(anchor)
	if testPopoverPopup(p) != native || len(plat.natives) != 1 {
		t.Fatal("SetAnchor 提前重建了原生窗口")
	}
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	if testPopoverPopup(p) == native || p.painter == painter || !plat.natives[0].destroyed || len(plat.natives) != 2 || p.Widget().Root() != p {
		t.Fatal("跨 Surface 未释放重建资源并保留 Go Root")
	}
	if len(old.ownedPopovers) != 0 || len(other.ownedPopovers) != 1 {
		t.Fatal("资源仍登记在旧 Surface")
	}
	current := testPopoverPopup(p)
	old.Destroy()
	if testPopoverPopup(p) != current || !p.Visible() || plat.natives[1].destroyed {
		t.Fatal("旧 Surface 销毁影响了新归属")
	}
}

func TestPopoverAnchorUnmountRetainsUntilOwnerEnds(t *testing.T) {
	p, w, plat, a, _ := ordinaryReuseFixture(t)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	native, painter := testPopoverPopup(p), p.painter
	tree := w.Widget().(*testWidget)
	tree.RemoveChild(a)
	if p.Visible() || testPopoverPopup(p) != native || p.painter != painter || plat.natives[0].destroyed {
		t.Fatal("锚点卸载销毁了仍有效的资源")
	}
	tree.AddChild(a)
	a.Arrange(geometry.Rect(10, 20, 80, 30))
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	if testPopoverPopup(p) != native || p.painter != painter {
		t.Fatal("重新挂载后没有复用")
	}
	w.Destroy()
	other := testWindowWithSurface(&window{surfaceBase: surfaceBase{platformWindow: &placementWindow{area: geometry.Rect(0, 0, 1000, 800)}}})
	t.Cleanup(other.Destroy)
	anchor := newTestWidget()
	other.SetWidget(anchor)
	anchor.Arrange(geometry.Rect(10, 10, 50, 30))
	p.SetAnchor(anchor)
	if err := p.Show(); err != nil || len(plat.natives) != 2 {
		t.Fatal("原 Surface 结束后 Popover 对象不能迁移", err)
	}
}

func TestPopoverSetAnchorClosedReentryKeepsLaterRequest(t *testing.T) {
	p, _, _, _, b := ordinaryReuseFixture(t)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	handle := p.ConnectClosed(func() {
		if p.Anchor() != b {
			t.Fatal("Closed 看不到新锚点请求")
		}
		if err := p.Show(); err != nil {
			t.Fatal(err)
		}
	})
	t.Cleanup(handle.Disconnect)
	p.SetAnchor(b)
	if !p.Visible() || p.Anchor() != b {
		t.Fatal("SetAnchor 的旧清理覆盖了回调重开")
	}
}

func TestPopoverPreparationFailureRetainsValidNative(t *testing.T) {
	p, w, plat, _, _ := ordinaryReuseFixture(t)
	p.SetAutoAdjust(true)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	native, painter := testPopoverPopup(p), p.painter
	p.Hide()
	w.platformWindow.(*placementWindow).err = platform.ErrUnavailable
	if err := p.Show(); !errors.Is(err, platform.ErrUnavailable) || p.Visible() {
		t.Fatal("查询失败仍显示或错误丢失", err)
	}
	if testPopoverPopup(p) != native || p.painter != painter || plat.natives[0].destroyed {
		t.Fatal("普通准备失败销毁了有效资源")
	}
}

func TestPopoverContentUnmountCanDestroyOwner(t *testing.T) {
	p, w, plat, _, _ := ordinaryReuseFixture(t)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	p.Widget().ConnectUnmount(func() {
		w.Destroy()
		if p.painter == nil || plat.natives[0].destroyed {
			t.Fatal("内容卸载回调尚未退出就释放了原生资源")
		}
	})
	p.SetWidget(newTestWidget())
	if w.platformWindow != nil || !plat.natives[0].destroyed || testPopoverPopup(p) != nil {
		t.Fatal("普通弹层内容卸载后未安全完成资源清理")
	}
}

func TestPopoverRejectsAnchorCycle(t *testing.T) {
	p, _, _, _, _ := ordinaryReuseFixture(t)
	p.SetAnchor(p.Widget())
	if err := p.Show(); err == nil {
		t.Fatal("接受了以自身内容为锚点的循环")
	}
}

func TestSharedSetAnchorSelectsExistingDestinationCache(t *testing.T) {
	w, plat, makeClient := transientFixture(t)
	a := makeClient(nil)
	if err := a.Show(); err != nil {
		t.Fatal(err)
	}
	source := w.shared.popup
	nativeSource := testPopoverPopup(source)
	other := testWindowWithSurface(&window{surfaceBase: surfaceBase{platformWindow: &placementWindow{area: geometry.Rect(0, 0, 1000, 800)}}})
	t.Cleanup(other.Destroy)
	anchor := newTestWidget()
	other.SetWidget(anchor)
	anchor.Arrange(geometry.Rect(10, 10, 50, 30))
	b := makeClient(anchor)
	if err := b.Show(); err != nil {
		t.Fatal(err)
	}
	destination := other.shared.popup
	nativeDestination := testPopoverPopup(destination)
	a.SetAnchor(anchor)
	if a.Visible() || testPopoverPopup(source) != nativeSource || plat.natives[0].destroyed {
		t.Fatal("共享客户端换锚点销毁或迁移了源缓存")
	}
	if err := a.Show(); err != nil {
		t.Fatal(err)
	}
	if b.Visible() || a.Widget().Root() != destination || testPopoverPopup(destination) != nativeDestination || len(plat.natives) != 2 {
		t.Fatal("未选择目标 Surface 已存在的缓存")
	}
	c := makeClient(nil)
	if err := c.Show(); err != nil {
		t.Fatal(err)
	}
	if c.Widget().Root() != source || testPopoverPopup(source) != nativeSource || len(plat.natives) != 2 {
		t.Fatal("源 Surface 不能继续复用缓存")
	}
}

// --- Popover 布局、样式与隐藏状态失效 ---

type popoverStyleMeasureWidget struct {
	WidgetBase
	measures int
}

func (w *popoverStyleMeasureWidget) Measure(c layout.Constraint) layout.Measurement {
	w.measures++
	size, _ := WidgetStyle(w, "popover-invalidation-content", style.PartDefault).FontSize()
	return layout.Measured(c.Clamp(geometry.Size{Width: 4 * size, Height: 2 * size}))
}

func popoverInvalidationSheet(size float32) style.StyleSheet {
	return style.Sheet(style.Name("popover-invalidation-content").FontSize(size))
}

func capturePopoverLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var output bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&output)
	t.Cleanup(func() { log.SetOutput(previous) })
	return &output
}

func TestHiddenPopoverDefersStyleLayout(t *testing.T) {
	for _, state := range []string{
		"ordinary-retained", "ordinary-detached", "ordinary-no-anchor", "ordinary-other-surface",
		"shared-retained", "shared-evicted", "shared-detached",
	} {
		t.Run(state, func(t *testing.T) {
			w, plat, makeClient := transientFixture(t)
			App.SetStyleSheet(popoverInvalidationSheet(10))
			anchor := w.Widget()
			anchorRect := anchor.Rect()
			content := new(popoverStyleMeasureWidget)
			var client *sharedPopover
			var p *popover
			shared := strings.HasPrefix(state, "shared-")
			if shared {
				client = makeClient(anchor)
				client.SetWidget(content)
				if err := client.Show(); err != nil {
					t.Fatal(err)
				}
				p = w.shared.popup
			} else {
				p = NewPopover(anchor, nil).(*popover)
				t.Cleanup(p.Destroy)
				p.SetWidget(content)
				if err := p.Show(); err != nil {
					t.Fatal(err)
				}
			}
			p.Hide()
			restore := func() {}
			queries := []*placementWindow{w.platformWindow.(*placementWindow)}
			migrated := false
			switch state {
			case "ordinary-detached", "shared-detached":
				w.SetWidget(nil)
				restore = func() { w.SetWidget(anchor); anchor.Arrange(anchorRect) }
			case "ordinary-no-anchor":
				p.SetAnchor(nil)
				restore = func() { p.SetAnchor(anchor) }
			case "ordinary-other-surface":
				native := &placementWindow{area: geometry.Rect(0, 0, 1000, 800)}
				other := testWindowWithSurface(&window{surfaceBase: surfaceBase{platformWindow: native}})
				t.Cleanup(other.Destroy)
				otherAnchor := newTestWidget()
				other.SetWidget(otherAnchor)
				otherAnchor.Arrange(geometry.Rect(40, 50, 80, 30))
				p.SetAnchor(otherAnchor)
				queries = append(queries, native)
				migrated = true
			case "shared-evicted":
				client.Destroy()
			}
			native, painter := testPopoverPopup(p), p.painter
			beforeMeasures := content.measures
			beforeQueries := 0
			for _, host := range queries {
				beforeQueries += len(host.points)
			}
			beforeSizes, beforePositions, beforePaints := len(plat.natives[0].sizes), len(plat.natives[0].positions), len(plat.painters[0].calls)
			output := capturePopoverLog(t)
			App.SetStyleSheet(popoverInvalidationSheet(20))
			afterQueries := 0
			for _, host := range queries {
				afterQueries += len(host.points)
			}
			if output.Len() != 0 || content.measures != beforeMeasures || afterQueries != beforeQueries {
				t.Fatalf("隐藏样式更新不应定位或测量：queries=%d→%d measures=%d→%d log=%s", beforeQueries, afterQueries, beforeMeasures, content.measures, output)
			}
			if p.Visible() || !p.layoutDirty || testPopoverPopup(p) != native || p.painter != painter || plat.natives[0].destroyed ||
				len(plat.natives[0].sizes) != beforeSizes || len(plat.natives[0].positions) != beforePositions || len(plat.painters[0].calls) != beforePaints {
				t.Fatal("隐藏样式更新操作了原生资源，或未保留待布局状态")
			}
			restore()
			if shared {
				if client.destroyed {
					client = makeClient(anchor)
					client.SetWidget(content)
				}
				if err := client.Show(); err != nil {
					t.Fatal(err)
				}
			} else if err := p.Show(); err != nil {
				t.Fatal(err)
			}
			if !p.Visible() || p.requestedSize != (geometry.Size{Width: 80, Height: 40}) || content.Rect().Size != p.bodyRect().Size {
				t.Fatalf("重开未采用新样式布局：requested=%v content=%v", p.requestedSize, content.Rect())
			}
			if migrated {
				if len(plat.natives) != 2 || !plat.natives[0].destroyed || testPopoverPopup(p) == native || p.painter == painter {
					t.Fatal("跨 Surface 重开未正确迁移资源")
				}
			} else if len(plat.natives) != 1 || testPopoverPopup(p) != native || p.painter != painter {
				t.Fatal("同 Surface 重开未复用原生资源")
			}
		})
	}
}

func TestHiddenPopoverSizeEventDefersPosition(t *testing.T) {
	p, _, plat, _, _ := ordinaryReuseFixture(t)
	p.SetOffset(geometry.Point{X: 900, Y: 650})
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	p.Hide()
	p.SetOffset(geometry.Point{X: 20, Y: 30})
	native := plat.natives[0]
	beforePositions, beforePaints := len(native.positions), native.paints
	native.handler(events.SizeEvent{Width: 200, Height: 100, PixelWidth: 300, PixelHeight: 150})
	if p.width != 200 || p.height != 100 || p.pixelWidth != 300 || p.pixelHeight != 150 || !p.layoutDirty {
		t.Fatal("隐藏时没有记录原生尺寸和待布局状态")
	}
	if len(native.positions) != beforePositions || native.paints != beforePaints {
		t.Fatal("隐藏尺寸通知使用旧定位快照移动或绘制了原生窗口")
	}
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	if p.requestedPosition != (geometry.Point{X: 30, Y: 50}) {
		t.Fatal("重开未按当前锚点和请求位置定位", p.requestedPosition)
	}
}

func TestVisiblePopoverStyleLayoutPreservesQueryErrors(t *testing.T) {
	p, w, _, _, _ := ordinaryReuseFixture(t)
	p.SetAutoAdjust(true)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	query := w.platformWindow.(*placementWindow)
	query.err = platform.ErrUnavailable
	before := len(query.points)
	output := capturePopoverLog(t)
	App.SetStyleSheet(popoverInvalidationSheet(20))
	if !p.Visible() || len(query.points) <= before || !strings.Contains(output.String(), "goui: popup layout: popover work area:") {
		t.Fatalf("可见状态未保留真实工作区查询失败：visible=%t queries=%d→%d log=%s", p.Visible(), before, len(query.points), output)
	}
}

func TestHiddenPopoverConfigurationDefersNativeWork(t *testing.T) {
	p, w, plat, a, _ := ordinaryReuseFixture(t)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	w.Widget().(*testWidget).RemoveChild(a)
	native, painter := testPopoverPopup(p), p.painter
	query := w.platformWindow.(*placementWindow)
	beforeQueries, beforePaints := len(query.points), len(plat.painters[0].calls)
	beforeSizes, beforePositions := len(plat.natives[0].sizes), len(plat.natives[0].positions)
	output := capturePopoverLog(t)
	content := new(popoverStyleMeasureWidget)
	p.SetWidget(content)
	p.SetStyleName("updated-popover")
	p.SetOffset(geometry.Point{X: 50, Y: 60})
	p.SetPlacement(PopoverPlacementBottom)
	content.RequestLayout()
	content.RequestPaint()
	App.SetStyleSheet(popoverInvalidationSheet(20))
	if output.Len() != 0 || content.measures != 0 || len(query.points) != beforeQueries || len(plat.painters[0].calls) != beforePaints ||
		len(plat.natives[0].sizes) != beforeSizes || len(plat.natives[0].positions) != beforePositions {
		t.Fatal("隐藏配置或内容失效提前执行了原生工作", output)
	}
	w.Widget().(*testWidget).AddChild(a)
	a.Arrange(geometry.Rect(70, 80, 50, 30))
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	if testPopoverPopup(p) != native || p.painter != painter || content.Rect().Size != (geometry.Size{Width: 80, Height: 40}) ||
		p.requestedPosition != (geometry.Point{X: 120, Y: 170}) || p.StyleName() != "updated-popover" {
		t.Fatal("重新挂载未应用隐藏期间的内容和配置")
	}
}

func TestVisiblePopoverStyleUpdateResizesRetainedResources(t *testing.T) {
	w, plat, makeClient := transientFixture(t)
	App.SetStyleSheet(popoverInvalidationSheet(10))
	client := makeClient(nil)
	content := new(popoverStyleMeasureWidget)
	client.SetWidget(content)
	if err := client.Show(); err != nil {
		t.Fatal(err)
	}
	p := w.shared.popup
	native, painter := testPopoverPopup(p), p.painter
	output := capturePopoverLog(t)
	App.SetStyleSheet(popoverInvalidationSheet(20))
	p.paint()
	if output.Len() != 0 || !client.Visible() || testPopoverPopup(p) != native || p.painter != painter || len(plat.natives) != 1 ||
		p.requestedSize != (geometry.Size{Width: 80, Height: 40}) || content.Rect().Size != p.bodyRect().Size {
		t.Fatal("可见样式更新未重新布局，或改变了资源归属", output)
	}
}

func TestPopoverEscapeContentPrecedesDismissal(t *testing.T) {
	p, _, _, _ := placementFixture(t, geometry.Rect(0, 0, 1000, 800))
	p.SetModal(true)

	controller := NewKeyEventController()
	controller.ConnectKeyDown(func(ctx EventContext, e events.KeyEvent) {
		if e.Key == events.KeyEscape {
			e.PreventDefault()
			ctx.StopPropagation()
		}
	})
	p.Widget().AddEventController(controller)
	dismissals := 0
	p.ConnectOutsidePress(func(events.PointerEvent) { dismissals++; p.Hide() })
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	if err := p.DispatchEvent(shortcutPress(events.KeyEscape, 0)); err != nil {
		t.Fatal(err)
	}
	if !p.Visible() || dismissals != 0 {
		t.Fatal("内容已处理 Esc，仍触发默认关闭")
	}
}

func TestPopoverPlacementConfiguration(t *testing.T) {
	root, anchor := newTestWidget(), newTestWidget()
	root.AddChild(anchor)
	win := testWindowWithSurface(&window{})
	win.SetWidget(root)
	anchor.Arrange(geometry.Rect(30, 40, 160, 32))
	p := NewPopover(anchor, nil).(*popover)
	if p.Placement() != PopoverPlacementManual || p.AutoAdjust() || p.Offset() != (geometry.Point{}) {
		t.Fatal("默认位置应为 Manual")
	}
	pos := geometry.Point{X: 5, Y: 6}
	p.SetOffset(pos)
	p.SetPlacement(PopoverPlacementBottom)
	snapshot, err := p.queryPlacement()
	if err != nil || snapshot.placement != PopoverPlacementBottom || snapshot.anchor != geometry.Rect(30, 40, 160, 32) || snapshot.offset != pos || p.Offset() != pos {
		t.Fatalf("anchor placement: %v %v", snapshot, err)
	}
	p.SetOffset(geometry.Point{X: 7, Y: 8})
	if p.Placement() != PopoverPlacementBottom {
		t.Fatal("SetOffset 改变了方向")
	}
	p.SetOffset(pos)
	p.SetPlacement(PopoverPlacementManual)
	snapshot, err = p.queryPlacement()
	if err != nil || snapshot.placement != PopoverPlacementManual || snapshot.anchor != geometry.Rect(35, 46, 0, 0) {
		t.Fatalf("point placement: %v %v", snapshot, err)
	}
	p.SetPlacement(PopoverPlacementBottom)
	p.SetPlacement(PopoverPlacement(255))
	if p.Placement() != PopoverPlacementManual || p.Offset() != pos || testPopoverPopup(p) != nil {
		t.Fatal("invalid enum normalization changed position or created a popup")
	}
	p.Destroy()
	win.Destroy()
}

// absOrigin sums each widget's parent-relative rect origin up the parent chain.
func TestPopoverAbsOrigin(t *testing.T) {
	root := newTestWidget()
	parent := newTestWidget()
	anchor := newTestWidget()
	root.Arrange(geometry.Rect(0, 0, 200, 200))
	parent.Arrange(geometry.Rect(10, 20, 100, 100))
	anchor.Arrange(geometry.Rect(5, 7, 40, 30))
	root.AddChild(parent)
	parent.AddChild(anchor)

	got := absOrigin(anchor)
	if got.X != 15 || got.Y != 27 { // 5+10+0, 7+20+0
		t.Fatalf("absOrigin = %+v, want (15, 27)", got)
	}
}

func TestPopoverPlacementGeometry(t *testing.T) {
	for _, tc := range []struct {
		name      string
		anchor    geometry.Rectangle
		size      geometry.Size
		placement PopoverPlacement
		insets    popoverInsets
		want      geometry.Point
	}{
		{"point", geometry.Rect(10, 20, 0, 0), geometry.Size{Width: 30, Height: 20}, PopoverPlacementManual, popoverInsets{}, geometry.Point{X: 10, Y: 20}},
		{"point slide", geometry.Rect(90, 90, 0, 0), geometry.Size{Width: 30, Height: 20}, PopoverPlacementManual, popoverInsets{}, geometry.Point{X: 70, Y: 80}},
		{"point top left", geometry.Rect(-30, -20, 0, 0), geometry.Size{Width: 30, Height: 20}, PopoverPlacementManual, popoverInsets{}, geometry.Point{}},
		{"below left", geometry.Rect(10, 10, 20, 10), geometry.Size{Width: 30, Height: 20}, PopoverPlacementBottom, popoverInsets{}, geometry.Point{X: 10, Y: 20}},
		{"below right", geometry.Rect(80, 10, 20, 10), geometry.Size{Width: 30, Height: 20}, PopoverPlacementBottom, popoverInsets{}, geometry.Point{X: 70, Y: 20}},
		{"above left", geometry.Rect(10, 85, 20, 10), geometry.Size{Width: 30, Height: 20}, PopoverPlacementBottom, popoverInsets{}, geometry.Point{X: 10, Y: 65}},
		{"above right", geometry.Rect(80, 85, 20, 10), geometry.Size{Width: 30, Height: 20}, PopoverPlacementBottom, popoverInsets{}, geometry.Point{X: 70, Y: 65}},
		{"slide before shrink", geometry.Rect(40, 40, 20, 20), geometry.Size{Width: 90, Height: 90}, PopoverPlacementBottom, popoverInsets{}, geometry.Point{X: 10, Y: 10}},
		{"shadow body alignment", geometry.Rect(10, 10, 20, 10), geometry.Size{Width: 38, Height: 30}, PopoverPlacementBottom, popoverInsets{3, 4, 5, 6}, geometry.Point{X: 7, Y: 16}},
		{"shadow alone does not flip", geometry.Rect(10, 70, 20, 10), geometry.Size{Width: 38, Height: 30}, PopoverPlacementBottom, popoverInsets{3, 4, 5, 6}, geometry.Point{X: 7, Y: 76}},
		{"actual rounded oversized", geometry.Rect(90, 90, 0, 0), geometry.Size{Width: 100.5, Height: 100.5}, PopoverPlacementManual, popoverInsets{}, geometry.Point{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := popoverPlacementSnapshot{anchor: tc.anchor, placement: tc.placement, workArea: geometry.Rect(0, 0, 100, 100), constrained: true}
			if got := s.position(tc.size, tc.insets); got != tc.want {
				t.Fatalf("%v, want %v", got, tc.want)
			}
		})
	}
	s := popoverPlacementSnapshot{workArea: geometry.Rect(-100, -50, 300, 200)}
	s.constrained = true
	s.anchor = geometry.Rect(-120, -70, 0, 0)
	if got := s.position(geometry.Size{Width: 50, Height: 40}, popoverInsets{}); got != (geometry.Point{X: -100, Y: -50}) {
		t.Fatal("negative workarea lost", got)
	}
	if limit, err := s.bodyLimit(); err != nil || limit != (geometry.Size{Width: 300, Height: 200}) {
		t.Fatal(limit, err)
	}
	s.workArea.Width = .5
	if _, err := s.bodyLimit(); err == nil {
		t.Fatal("accepted no body space")
	}
}

type placementWindow struct {
	desktopTestWindow
	area    geometry.Rectangle
	err     error
	points  []geometry.Point
	onQuery func()
}

func (w *placementWindow) WorkAreaAt(p geometry.Point) (geometry.Rectangle, error) {
	w.points = append(w.points, p)
	if w.onQuery != nil {
		w.onQuery()
	}
	return w.area, w.err
}

type placementNative struct {
	recordingPlatformPopup
	handler   platform.EventHandler
	positions []geometry.Point
	sizes     []geometry.Size
	syncSize  bool
	onSize    func()
	destroyed bool
	shows     int
	showErr   error
	paints    int
}

func (p *placementNative) Show() error         { p.shows++; return p.showErr }
func (p *placementNative) RequestPaint() error { p.paints++; return nil }
func (p *placementNative) SetPosition(x, y float32) {
	p.positions = append(p.positions, geometry.Point{X: x, Y: y})
}
func (p *placementNative) SetSize(w, h float32) {
	p.recordingPlatformPopup.SetSize(w, h)
	p.sizes = append(p.sizes, geometry.Size{Width: w, Height: h})
	if p.onSize != nil {
		p.onSize()
	}
	if p.syncSize {
		p.handler(events.SizeEvent{Width: w, Height: h, PixelWidth: w, PixelHeight: h})
	}
}
func (p *placementNative) Repaint() error { p.handler(events.PaintEvent{}); return nil }
func (p *placementNative) Destroy()       { p.destroyed = true }

type placementPlatform struct {
	platform.Platform
	cursorFactory  func(platform.Surface) (platform.Cursor, error)
	natives        []*placementNative
	created        []geometry.Size
	syncSize       bool
	transparentErr error
	options        []platform.PopupOptions
}

func (p *placementPlatform) NewCursor(surface platform.Surface) (platform.Cursor, error) {
	if p.cursorFactory != nil {
		return p.cursorFactory(surface)
	}
	return nil, platform.ErrUnsupported
}

func (p *placementPlatform) NewPopup(_ platform.Window, size geometry.Size, handler platform.EventHandler, options platform.PopupOptions) (platform.Popup, error) {
	p.options = append(p.options, options)
	if options.Transparent && p.transparentErr != nil {
		return nil, p.transparentErr
	}
	n := &placementNative{handler: handler, syncSize: p.syncSize}
	n.recordingPlatformPopup.SetSize(size.Width, size.Height)
	p.natives, p.created = append(p.natives, n), append(p.created, size)
	if p.syncSize {
		handler(events.SizeEvent{Width: size.Width, Height: size.Height, PixelWidth: size.Width, PixelHeight: size.Height})
	}
	return n, nil
}
func (*placementPlatform) NewPainter(platform.Surface) (graphics.Painter, error) {
	return &recordingPainterBackend{}, nil
}

func placementFixture(t *testing.T, area geometry.Rectangle) (*popover, *placementWindow, *placementPlatform, *application) {
	t.Helper()
	native := &placementWindow{area: area}
	plat := &placementPlatform{syncSize: true}
	app := &application{platform: plat}
	useTestApplication(t, app)
	w := testWindowWithSurface(&window{surfaceBase: surfaceBase{platformWindow: native}})
	app.windows = []*window{w}
	anchor := NewButton()
	w.SetWidget(anchor)
	anchor.Arrange(geometry.Rect(80, 80, 20, 10))
	p := NewPopover(anchor, nil).(*popover)
	p.SetAutoAdjust(true)
	p.SetWidget(&popoverMeasureWidget{size: geometry.Size{Width: 30, Height: 20}})
	t.Cleanup(p.Destroy)
	return p, native, plat, app
}

func settlePlacement(t *testing.T, p *popover) {
	t.Helper()
	for range 8 {
		p.paint()
		if !p.layoutDirty {
			return
		}
	}
	t.Fatal("popup layout did not settle")
}

func TestPopoverPlacementVisibleUpdates(t *testing.T) {
	p, _, plat, _ := placementFixture(t, geometry.Rect(0, 0, 1000, 1000))
	p.SetModal(true)

	p.SetOffset(geometry.Point{X: 5, Y: 6})
	p.widget.SetFocusable(true)
	closed := 0
	p.ConnectClosed(func() { closed++ })
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	settlePlacement(t, p)
	p.SetFocusedWidget(p.widget)
	n := plat.natives[0]
	positions, queries := len(n.positions), len(plat.created)
	p.SetPlacement(PopoverPlacementBottom)
	if len(n.positions) != positions || len(plat.created) != queries {
		t.Fatal("setter synchronously moved or recreated popup")
	}
	settlePlacement(t, p)
	if p.requestedPosition != (geometry.Point{X: 85, Y: 96}) {
		t.Fatal("Bottom did not use the complete anchor", p.requestedPosition)
	}
	paints := n.paints
	p.SetOffset(geometry.Point{X: 21, Y: 22})
	if !p.layoutDirty || p.Placement() != PopoverPlacementBottom {
		t.Fatal("方向定位改变 Offset 后应重新布局并保留方向")
	}
	p.SetPlacement(PopoverPlacementManual)
	p.SetOffset(geometry.Point{X: 23, Y: 24})
	positions = len(n.positions)
	settlePlacement(t, p)
	if len(n.positions) != positions+1 || p.requestedPosition != (geometry.Point{X: 103, Y: 104}) {
		t.Fatal("batched Point configuration did not position once", n.positions)
	}
	if len(plat.created) != 1 || n.shows != 1 || closed != 0 || !p.Visible() || !p.Modal() || p.FocusedWidget() != p.widget || p.owner.(*window).modalTarget != p {
		t.Fatal("placement update changed surface, visibility, modal state or focus")
	}
	paints = n.paints
	p.SetPlacement(p.Placement())
	p.SetOffset(p.Offset())
	if p.layoutDirty || n.paints != paints {
		t.Fatal("equal setters requested layout")
	}
}

func TestPopoverPlacementSurvivesFailureAndHide(t *testing.T) {
	p, w, plat, _ := placementFixture(t, geometry.Rect(0, 0, 1000, 1000))
	pos := geometry.Point{X: 5, Y: 6}
	p.SetOffset(pos)
	p.SetPlacement(PopoverPlacementBottom)
	w.err = platform.ErrUnavailable
	if err := p.Show(); !errors.Is(err, platform.ErrUnavailable) || len(plat.created) != 0 {
		t.Fatal("query failure created a surface", err)
	}
	if p.Placement() != PopoverPlacementBottom || p.Offset() != pos {
		t.Fatal("failed Show changed configuration")
	}
	w.err = nil
	for range 2 {
		if err := p.Show(); err != nil {
			t.Fatal(err)
		}
		settlePlacement(t, p)
		if p.Placement() != PopoverPlacementBottom || p.Offset() != pos || p.requestedPosition != (geometry.Point{X: 85, Y: 96}) {
			t.Fatal("Show changed configuration or placement")
		}
		p.Hide()
	}
	if len(plat.created) != 1 {
		t.Fatal("Hide/Show unnecessarily recreated popup")
	}
}

func TestPopoverPlacementChangedDuringMeasure(t *testing.T) {
	for _, visible := range []bool{false, true} {
		for _, field := range []string{"placement", "position"} {
			t.Run(fmt.Sprintf("visible=%t/%s", visible, field), func(t *testing.T) {
				p, _, plat, _ := placementFixture(t, geometry.Rect(0, 0, 1000, 1000))
				if visible {
					if err := p.Show(); err != nil {
						t.Fatal(err)
					}
					settlePlacement(t, p)
				}
				content := p.widget.(*popoverMeasureWidget)
				content.onMeasure = func() {
					content.onMeasure = nil
					if field == "placement" {
						p.SetPlacement(PopoverPlacementBottom)
					} else {
						p.SetOffset(geometry.Point{X: 17, Y: 18})
					}
				}
				if visible {
					n := plat.natives[0]
					positions := len(n.positions)
					p.RequestLayout()
					p.paint()
					if len(n.positions) != positions || !p.layoutDirty {
						t.Fatal("stale solve moved surface or consumed new request")
					}
					settlePlacement(t, p)
				} else {
					if err := p.Show(); err == nil || len(plat.created) != 0 {
						t.Fatal("stale solve created surface", err)
					}
					if err := p.Show(); err != nil {
						t.Fatal(err)
					}
					settlePlacement(t, p)
				}
				want := geometry.Point{X: 97, Y: 98}
				if field == "placement" {
					want = geometry.Point{X: 80, Y: 90}
				}
				if p.requestedPosition != want {
					t.Fatal(p.requestedPosition, want)
				}
			})
		}
	}
}

func TestMenuPlacementFallbackAndModeSwitch(t *testing.T) {
	for _, placement := range []PopoverPlacement{PopoverPlacementManual, PopoverPlacementBottom} {
		t.Run(fmt.Sprint(placement), func(t *testing.T) {
			p, _, plat, app := placementFixture(t, geometry.Rect(0, 0, 1000, 1000))
			app.typo = &styleTypography{}
			app.style = textStyleSheet(10, color.Black)
			plat.transparentErr = platform.ErrUnsupported
			pm := NewPopoverMenu(p.anchor)
			m := NewMenu()
			m.Append("Text", nil)
			pm.SetMenu(m)
			t.Cleanup(func() {
				if pm.popover != nil {
					pm.popover.Destroy()
				}
			})
			pos := geometry.Point{X: 5, Y: 6}
			if err := pm.show(placement, pos); err != nil {
				t.Fatal(err)
			}
			menu := testSharedCore(pm.popover)
			settlePlacement(t, menu)
			if menu.Transparent() || menu.Placement() != placement || menu.Offset() != pos || len(plat.options) != 2 || !plat.options[0].Transparent || plat.options[1].Transparent {
				t.Fatal("opaque retry changed placement request", plat.options)
			}
			if err := pm.show(PopoverPlacementBottom, geometry.Point{}); err != nil {
				t.Fatal(err)
			}
			settlePlacement(t, menu)
			if menu.requestedPosition != (geometry.Point{X: 80, Y: 90}) {
				t.Fatal(menu.requestedPosition)
			}
			if err := pm.ShowAt(pos); err != nil {
				t.Fatal(err)
			}
			settlePlacement(t, menu)
			if menu.FollowAnchor() {
				t.Fatal("ShowAt 应固定右键菜单的打开位置")
			}
			if menu.Placement() != PopoverPlacementManual || menu.requestedPosition != (geometry.Point{X: 85, Y: 86}) || len(plat.created) != 1 {
				t.Fatal("ShowAt retained rectangle placement or recreated surface", menu.requestedPosition)
			}
		})
	}
}

func TestPopoverNativeFramePressIsOutsideOnly(t *testing.T) {
	for _, modal := range []bool{false, true} {
		w, p, _, _ := overlayFixture(t, 1)
		p.SetModal(modal)
		if err := p.Show(); err != nil {
			t.Fatal(err)
		}
		w.paint()
		// 集成标题栏的系统命中可以落在客户区内，不能启动下层按钮的点击序列。
		anchor := p.Anchor().(*Button)
		pressed := &popoverPressController{}
		anchor.AddEventController(pressed)
		down := events.PointerEvent{EventType: events.PointerDown, Position: anchor.Snapshot().Bounds.Center(),
			Button: events.PointerButtonLeft, Buttons: events.PointerButtonLeftDown}
		calls := 0
		p.ConnectOutsidePress(func(got events.PointerEvent) {
			if got != down {
				t.Fatal("原生装饰区域按下的坐标或按键发生变化", got)
			}
			calls++
			p.Hide()
		})
		p.ConnectOwnerMove(func() { t.Fatal("按下标题栏没有发生移动") })
		if err := w.DispatchEvent(events.WindowFramePressEvent{Press: down}); err != nil {
			t.Fatal(err)
		}
		if calls != 1 || p.Visible() || pressed.pressed || w.modalTarget != nil {
			t.Fatal("原生标题栏按下没有独立关闭弹层", modal, calls, pressed.pressed)
		}
	}
}

func TestPopoverOwnerMoveKeepsOverlayAndAllowsDestruction(t *testing.T) {
	w, p, _, _ := overlayFixture(t, 1)
	p.SetModal(true)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	w.paint()
	before, moves := p.requestedPosition, 0
	p.ConnectOwnerMove(func() { moves++ })
	if err := w.DispatchEvent(events.WindowMoveEvent{}); err != nil || !p.Visible() ||
		moves != 1 || p.requestedPosition != before || w.modalTarget != p {
		t.Fatal("移动不应关闭或偏移通用模态浮层", err, moves, p.requestedPosition)
	}
	p.ConnectOwnerMove(w.Destroy)
	p.ConnectOwnerMove(func() { t.Fatal("销毁宿主后仍继续通知") })
	if err := w.DispatchEvent(events.WindowMoveEvent{}); err != nil || !w.destroyed || p.Visible() {
		t.Fatal("移动回调未能安全销毁宿主", err)
	}
}

func TestPopoverOwnerMoveRepositionsNativeTreeWithoutPaint(t *testing.T) {
	p, native, plat, app := placementFixture(t, geometry.Rect(0, 0, 200, 200))
	p.SetFollowAnchor(false)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	child := NewPopover(p.Widget(), nil)
	t.Cleanup(child.Destroy)
	child.SetOffset(geometry.Point{X: 4, Y: 6})
	if err := child.Show(); err != nil {
		t.Fatal(err)
	}
	parentWin, childWin := plat.natives[0], plat.natives[1]
	for _, win := range plat.natives {
		win.positions, win.sizes = nil, nil
	}
	move := func(parent, nested geometry.Point) {
		t.Helper()
		if err := app.windows[0].DispatchEvent(events.WindowMoveEvent{}); err != nil {
			t.Fatal(err)
		}
		for win, want := range map[*placementNative]geometry.Point{parentWin: parent, childWin: nested} {
			if len(win.positions) != 1 || win.positions[0] != want || len(win.sizes) != 0 {
				t.Fatalf("窗口移动应立即重交一次位置 %v，实际位置 %v，尺寸请求 %v", want, win.positions, win.sizes)
			}
			win.positions = nil
		}
	}
	// 初始工作区足够大，局部位置不变也要重新提交。随后工作区右边界移至 100。
	move(geometry.Point{X: 80, Y: 80}, geometry.Point{X: 84, Y: 86})
	native.area.X = -100
	move(geometry.Point{X: 70, Y: 80}, geometry.Point{X: 74, Y: 86})
	native.area.X = 0
	move(geometry.Point{X: 80, Y: 80}, geometry.Point{X: 84, Y: 86})
}

func TestPopoverPlacementRefreshAndRounding(t *testing.T) {
	p, w, plat, _ := placementFixture(t, geometry.Rect(0, 0, 100, 100))
	p.SetOffset(geometry.Point{X: 5, Y: 5})
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	settlePlacement(t, p)
	n := plat.natives[0]
	if p.requestedPosition != (geometry.Point{X: 70, Y: 80}) || w.points[0] != (geometry.Point{X: 85, Y: 85}) {
		t.Fatal(p.requestedPosition, w.points)
	}
	queries := len(w.points)
	for range 4 {
		p.paint()
	}
	if len(w.points) != queries {
		t.Fatal("ordinary paint queried work area")
	}
	positions := len(n.positions)
	p.Hide()
	// Owner moved: native workarea shifts in owner-local coordinates.
	w.area = geometry.Rect(-20, -30, 100, 100)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	if len(n.positions) <= positions || p.requestedPosition != (geometry.Point{X: 50, Y: 50}) || p.Offset() != (geometry.Point{X: 5, Y: 5}) {
		t.Fatal("stale or cumulative placement", n.positions, p.Offset())
	}
	positions = len(n.positions)
	p.Hide()
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	if len(n.positions) != positions+1 {
		t.Fatal("Show deduped unchanged local position")
	}
	// Asynchronous rounded size: reposition without issuing another size request.
	n.syncSize = false
	queries, requests := len(w.points), len(n.sizes)
	p.onEvent(events.SizeEvent{Width: 30.5, Height: 20.5, PixelWidth: 61, PixelHeight: 41})
	if p.requestedPosition != (geometry.Point{X: 49.5, Y: 49.5}) || len(w.points) != queries || len(n.sizes) != requests {
		t.Fatal("rounding feedback", p.requestedPosition)
	}
	settlePlacement(t, p)
	if len(n.sizes) != requests || p.width != 30.5 {
		t.Fatal("rounded size overwritten or requested repeatedly")
	}
}

func TestPopoverPlacementErrorsAreNotTransparencyFailures(t *testing.T) {
	for _, queryErr := range []error{platform.ErrUnavailable, errors.New("native failure")} {
		p, w, plat, _ := placementFixture(t, geometry.Rect(0, 0, 100, 100))
		w.err = queryErr
		p.transparent = true
		err := p.Show()
		var creation *popoverCreationError
		if !errors.Is(err, queryErr) || errors.As(err, &creation) || len(plat.created) != 0 {
			t.Fatal(err, plat.created)
		}
	}
	p, w, plat, _ := placementFixture(t, geometry.Rect(0, 0, 100, 100))
	w.err = platform.ErrUnsupported
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	if p.requestedPosition != (geometry.Point{X: 80, Y: 80}) {
		t.Fatal("unsupported used fabricated area")
	}
	w.err = nil
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	settlePlacement(t, p)
	n := plat.natives[0]
	positions, sizes := len(n.positions), len(n.sizes)
	body, insets := p.bodyRect(), p.insets
	w.err = platform.ErrUnavailable
	p.RequestLayout()
	p.paint()
	if len(n.positions) != positions || len(n.sizes) != sizes || p.bodyRect() != body || p.insets != insets {
		t.Fatal("failed update partially committed")
	}
	// 可见时 Show 幂等；开始新显示后仍必须报告查询错误。
	p.Hide()
	if err := p.Show(); !errors.Is(err, platform.ErrUnavailable) {
		t.Fatal(err)
	}
	w.err, w.area = nil, geometry.Rectangle{}
	if err := p.Show(); !errors.Is(err, platform.ErrUnavailable) {
		t.Fatal("accepted invalid workarea", err)
	}
}

func TestPopoverPlacementConstrainsBeforeCreation(t *testing.T) {
	p, _, plat, app := placementFixture(t, geometry.Rect(0, 0, 200, 150))
	p.transparent = true
	p.SetStyleName("popover")
	app.style = style.Sheet(style.Name("popover").Shadow(style.Shadow{Color: color.Black, BlurRadius: 10}))
	p.SetWidget(&popoverMeasureWidget{size: geometry.Size{Width: 1000, Height: 2000}}) // deliberately ignores constraints
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	if plat.created[0] != (geometry.Size{Width: 200, Height: 150}) || p.insets != (popoverInsets{}) {
		t.Fatal(plat.created, p.insets)
	}
	settlePlacement(t, p)
	if p.widget.Rect().Size != (geometry.Size{Width: 200, Height: 150}) {
		t.Fatal(p.widget.Rect())
	}
	p.Hide()
	app.style = style.Sheet(style.Name("popover").Shadow(style.Shadow{Color: color.Black, BlurRadius: 1000}))
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	settlePlacement(t, p)
	if p.insets != (popoverInsets{}) || p.widget.Rect().Size != (geometry.Size{Width: 200, Height: 150}) || p.width != 200 || p.height != 150 {
		t.Fatal("放不下的阴影挤占主体或扩大原生表面", p.insets, p.widget.Rect(), p.width, p.height)
	}
}

func TestPopoverPlacementCancelledByCallbacks(t *testing.T) {
	for _, cancel := range []string{"hide", "destroy", "unmount"} {
		t.Run(cancel, func(t *testing.T) {
			p, w, plat, _ := placementFixture(t, geometry.Rect(0, 0, 100, 100))
			w.onQuery = func() {
				switch cancel {
				case "hide":
					p.Hide()
				case "destroy":
					p.Destroy()
				case "unmount":
					p.anchor.Window().SetWidget(nil)
				}
			}
			if err := p.Show(); err == nil || len(plat.created) != 0 {
				t.Fatal("created after cancellation", err)
			}
		})
	}
	p, _, plat, _ := placementFixture(t, geometry.Rect(0, 0, 100, 100))
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	n := plat.natives[0]
	n.onSize = p.Destroy
	p.SetWidget(&popoverMeasureWidget{size: geometry.Size{Width: 50, Height: 40}})
	if !n.destroyed {
		t.Fatal("resize callback did not destroy")
	}
	p.paint() // must not use released painter
}

func TestMenuPlacementScreenLimitAndInput(t *testing.T) {
	p, w, plat, app := placementFixture(t, geometry.Rect(0, 0, 240, 180))
	app.typo = &styleTypography{}
	app.style = textStyleSheet(10, color.Black)
	pm := NewPopoverMenu(p.anchor)
	t.Cleanup(func() {
		if pm.popover != nil {
			pm.popover.Destroy()
		}
	})
	m := NewMenu()
	activated := 0
	for range 30 {
		m.Append("Text", func() { activated++ })
	}
	pm.SetMenu(m)
	if err := pm.show(PopoverPlacementBottom, geometry.Point{}); err != nil {
		t.Fatal(err)
	}
	menu := testSharedCore(pm.popover)
	settlePlacement(t, menu)
	if w.points[0] != (geometry.Point{X: 90, Y: 85}) {
		t.Fatal("rectangle reference is not anchor center", w.points)
	}
	if plat.created[0].Height != 180 || pm.maxHeight != 0 || !pm.content.sv.vScrollable() || pm.content.sv.hScrollable() {
		t.Fatal(plat.created, pm.content.sv.contentWidth)
	}
	if menu.width != 160 {
		t.Fatalf("short scrollable menu width = %v, want default minimum 160", menu.width)
	}
	r := pm.content.list.items[0].(*menuItemRow)
	if r.trailingGap != menuScrollbarGap {
		t.Fatal("minimum width lost the menu/scrollbar gap", r.trailingGap)
	}
	position := r.base().windowRect().Center()
	for _, kind := range []events.EventType{events.PointerDown, events.PointerUp} {
		menu.DispatchEvent(events.PointerEvent{EventType: kind, Position: position, Button: events.PointerButtonLeft})
	}
	if activated != 1 || pm.Visible() {
		t.Fatal("placement changed local input coordinates")
	}
	// A short menu too tall for either side still fits the whole display.
	short := NewMenu()
	for range 4 {
		short.Append("Text", nil)
	}
	pm.SetMenu(short)
	if err := pm.show(PopoverPlacementBottom, geometry.Point{}); err != nil {
		t.Fatal(err)
	}
	settlePlacement(t, menu)
	if menu.bodyRect().Height != 4*menuItemMinHeight+2*menuContentPadding || pm.content.sv.vScrollable() {
		t.Fatal("premature side-based height limit", menu.bodyRect())
	}
}

func TestMenuPlacementMinimumWidth(t *testing.T) {
	for _, tt := range []struct {
		name      string
		label     string
		areaWidth float32
		shadow    bool
		bodyWidth float32
		surfaceW  float32
	}{
		{"short Chinese", "复制", 240, false, 160, 160},
		{"narrow work area", "复制", 100, false, 100, 100},
		{"shadow excluded", "复制", 240, true, 160, 176},
		{"narrow with shadow", "Copy", 100, true, 100, 100},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p, _, plat, app := placementFixture(t, geometry.Rect(0, 0, tt.areaWidth, 180))
			app.typo, app.style = &styleTypography{}, textStyleSheet(10, color.Black)
			if tt.shadow {
				app.style = style.Sheet(
					style.Name(styleNameMenuItemText).FontFamily("Test Sans").FontSize(10).ForegroundColor(color.Black),
					style.Name(styleNameMenu).Shadow(style.Shadow{Color: color.Black, BlurRadius: 10}),
				)
			}
			pm := NewPopoverMenu(p.anchor)
			t.Cleanup(func() {
				if pm.popover != nil {
					pm.popover.Destroy()
				}
			})
			model := NewMenu()
			model.Append(tt.label, nil)
			pm.SetMenu(model)
			if err := pm.ShowAt(geometry.Point{}); err != nil {
				t.Fatal(err)
			}
			menu := testSharedCore(pm.popover)
			settlePlacement(t, menu)
			if menu.bodyRect().Size != (geometry.Size{Width: tt.bodyWidth, Height: 40}) || plat.created[0].Width != tt.surfaceW {
				t.Fatalf("body = %v, created surface = %v", menu.bodyRect(), plat.created[0])
			}
			if pm.content.sv.hScrollable() || pm.content.sv.vScrollable() {
				t.Fatal("preferred minimum caused unnecessary scrollbars")
			}
			row := pm.content.list.items[0].(*menuItemRow)
			info := row.Snapshot()
			if pm.content.Snapshot().Role != RoleMenu || info.Role != RoleMenuItem || info.Text != tt.label || info.Bounds != row.base().windowRect() {
				t.Fatal("minimum width changed menu semantics", info)
			}
			if row.Rect().Width != tt.bodyWidth-2*menuContentPadding {
				t.Fatal("row did not occupy the wider body", row.Rect())
			}
			// A general Popover keeps its own content size; it must not inherit menu defaults.
			if err := p.Show(); err != nil {
				t.Fatal(err)
			}
			settlePlacement(t, p)
			if p.bodyRect().Size != (geometry.Size{Width: 30, Height: 20}) {
				t.Fatal("menu minimum leaked into general Popover", p.bodyRect())
			}
		})
	}
}

func TestMenuPlacementLabelChangesResizeBody(t *testing.T) {
	p, _, _, app := placementFixture(t, geometry.Rect(0, 0, 1000, 1000))
	app.typo, app.style = &styleTypography{}, textStyleSheet(10, color.Black)
	pm := NewPopoverMenu(p.anchor)
	t.Cleanup(func() {
		if pm.popover != nil {
			pm.popover.Destroy()
		}
	})
	model := NewMenu()
	item := model.Append("复制", nil)
	pm.SetMenu(model)
	if err := pm.ShowAt(geometry.Point{}); err != nil {
		t.Fatal(err)
	}
	menu := testSharedCore(pm.popover)
	for _, tt := range []struct {
		label string
		width float32
	}{
		{"复制", 160},
		{"A very long menu item", 238},
		{"Copy", 160},
	} {
		item.SetLabel(tt.label)
		settlePlacement(t, menu)
		if menu.bodyRect().Size != (geometry.Size{Width: tt.width, Height: 40}) {
			t.Fatalf("%q: body = %v, want %vx40", tt.label, menu.bodyRect(), tt.width)
		}
		if pm.content.sv.hScrollable() || pm.content.sv.vScrollable() {
			t.Fatal("content change caused unnecessary scrollbars")
		}
	}
}

func TestMenuPlacementHorizontalOverflow(t *testing.T) {
	p, _, _, app := placementFixture(t, geometry.Rect(0, 0, 100, 100))
	app.typo, app.style = &styleTypography{}, textStyleSheet(10, color.Black)
	model := NewMenu()
	for range 8 {
		model.Append("A very long menu item", nil)
	}
	content := newMenuContent(model, 0, nil)
	p.SetWidget(content)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	settlePlacement(t, p)
	if p.width != 100 || p.height != 100 || !content.sv.hScrollable() || !content.sv.vScrollable() {
		t.Fatal("oversized menu not reachable by scrolling")
	}
	content.sv.SetScrollX(10000)
	content.sv.SetScrollY(10000)
	settlePlacement(t, p)
	if content.sv.scrollX <= 0 || content.sv.scrollY <= 0 {
		t.Fatal("cannot scroll overflow")
	}
	for _, widget := range content.list.items {
		row := widget.(*menuItemRow)
		if want := float32(len("A very long menu item")) * 10; row.label.Rect().Width < want {
			t.Fatalf("horizontal scroll clips text tail: label width %v, want >= %v", row.label.Rect().Width, want)
		}
	}
}

func TestPopoverPlacementRejectsInvalidPoint(t *testing.T) {
	p, _, plat, _ := placementFixture(t, geometry.Rect(0, 0, 100, 100))
	p.SetOffset(geometry.Point{X: float32(math.Inf(1))})
	if err := p.Show(); err == nil || len(plat.created) != 0 {
		t.Fatal(err)
	}
}

// 阴影只负责装饰；工作区边缘不能把仍可容纳的主体推离锚点。
func TestPopoverShadowDoesNotDisplaceBody(t *testing.T) {
	for _, tc := range []struct {
		name      string
		anchor    geometry.Rectangle
		placement PopoverPlacement
		want      geometry.Point
	}{
		{"point left", geometry.Rect(0, 40, 0, 0), PopoverPlacementManual, geometry.Point{X: 0, Y: 40}},
		{"point right", geometry.Rect(100, 40, 0, 0), PopoverPlacementManual, geometry.Point{X: 70, Y: 40}},
		{"point top", geometry.Rect(40, 0, 0, 0), PopoverPlacementManual, geometry.Point{X: 40, Y: 0}},
		{"point bottom", geometry.Rect(40, 100, 0, 0), PopoverPlacementManual, geometry.Point{X: 40, Y: 80}},
		{"below left", geometry.Rect(0, 10, 20, 10), PopoverPlacementBottom, geometry.Point{X: 0, Y: 20}},
		{"below right", geometry.Rect(80, 10, 20, 10), PopoverPlacementBottom, geometry.Point{X: 70, Y: 20}},
		{"below shadow clipped", geometry.Rect(40, 60, 20, 10), PopoverPlacementBottom, geometry.Point{X: 40, Y: 70}},
		{"above body", geometry.Rect(40, 85, 20, 10), PopoverPlacementBottom, geometry.Point{X: 40, Y: 65}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, _, _, app := placementFixture(t, geometry.Rect(0, 0, 100, 100))
			p.transparent = true
			p.SetStyleName("popover")
			app.style = style.Sheet(style.Name("popover").Shadow(style.Shadow{Color: color.Black, BlurRadius: 10}))
			p.anchor.Arrange(tc.anchor)
			p.SetPlacement(tc.placement)
			clicks := 0
			click := NewClickEventController()
			click.ConnectClicked(func(EventContext, ClickInfo) { clicks++ })
			p.Widget().AddEventController(click)
			if err := p.Show(); err != nil {
				t.Fatal(err)
			}
			settlePlacement(t, p)
			body := p.bodyRect()
			got := geometry.Point{X: p.requestedPosition.X + body.X, Y: p.requestedPosition.Y + body.Y}
			if got != tc.want || body.Size != (geometry.Size{Width: 30, Height: 20}) {
				t.Fatalf("主体位置/大小 got=%+v/%+v want=%+v/30x20", got, body.Size, tc.want)
			}
			if p.requestedPosition.X < 0 || p.requestedPosition.Y < 0 || p.requestedPosition.X+p.width > 100 || p.requestedPosition.Y+p.height > 100 {
				t.Fatal("不可见阴影仍占用工作区外的原生表面", p.requestedPosition, p.width, p.height)
			}
			if p.Widget().Snapshot().Bounds != body {
				t.Fatal("裁剪阴影后语义边界与主体不一致", p.Widget().Snapshot().Bounds, body)
			}
			for _, typ := range []events.EventType{events.PointerDown, events.PointerUp} {
				if err := p.DispatchEvent(events.PointerEvent{EventType: typ, Button: events.PointerButtonLeft, Position: body.Center()}); err != nil {
					t.Fatal(err)
				}
			}
			if clicks != 1 {
				t.Fatal("阴影裁剪改变了主体正常输入路径的命中", clicks)
			}
		})
	}
}

func TestPopoverShadowClippingUsesCurrentWorkArea(t *testing.T) {
	p, w, plat, app := placementFixture(t, geometry.Rect(-40, -20, 100, 100))
	p.transparent = true
	p.SetStyleName("popover")
	app.style = style.Sheet(style.Name("popover").Shadow(style.Shadow{Color: color.Black, BlurRadius: 10}))
	p.anchor.Arrange(geometry.Rect(-40, 0, 20, 10))
	p.SetPlacement(PopoverPlacementBottom)
	for _, left := range []float32{-40, -80, -40} {
		w.area.X = left
		if err := p.Show(); err != nil {
			t.Fatal(err)
		}
		settlePlacement(t, p)
		wantInset := float32(16)
		if left == -40 {
			wantInset = 0
		}
		if p.insets.left != wantInset || p.requestedPosition.X+p.bodyRect().X != -40 {
			t.Fatal("复用资源重开沿用了先前的阴影裁剪/退避", left, p.insets, p.requestedPosition)
		}
		p.Hide()
	}
	if len(plat.natives) != 1 {
		t.Fatal("工作区变化重建了原生表面", len(plat.natives))
	}
}

func TestPopoverClippedShadowNativeRounding(t *testing.T) {
	p, _, plat, app := placementFixture(t, geometry.Rect(0, 0, 100, 100))
	p.transparent = true
	p.SetStyleName("popover")
	app.style = style.Sheet(style.Name("popover").Shadow(style.Shadow{Color: color.Black, BlurRadius: 10}))
	p.anchor.Arrange(geometry.Rect(0, 10.25, 20, 10.5))
	p.SetPlacement(PopoverPlacementBottom)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	settlePlacement(t, p)
	n := plat.natives[0]
	requests := len(n.sizes)
	p.onEvent(events.SizeEvent{Width: p.width + .5, Height: p.height + .5, PixelWidth: p.width + .5, PixelHeight: p.height + .5})
	settlePlacement(t, p)
	if p.requestedPosition.X+p.bodyRect().X != 0 || p.requestedPosition.Y+p.bodyRect().Y != 20.75 || len(n.sizes) != requests {
		t.Fatal("原生取整改变主体贴边或引发反复调整尺寸", p.requestedPosition, p.bodyRect(), n.sizes)
	}
}

func TestPopoverSidePlacement(t *testing.T) {
	for _, tc := range []struct {
		name   string
		anchor geometry.Rectangle
		side   PopoverPlacement
		body   geometry.Size
		want   geometry.Point
	}{
		{"right", geometry.Rect(100, 60, 20, 20), PopoverPlacementRight, geometry.Size{Width: 40, Height: 50}, geometry.Point{X: 120, Y: 60}},
		{"flip-left", geometry.Rect(180, 60, 20, 20), PopoverPlacementRight, geometry.Size{Width: 40, Height: 50}, geometry.Point{X: 140, Y: 60}},
		{"continue-left", geometry.Rect(100, 60, 20, 20), PopoverPlacementLeft, geometry.Size{Width: 40, Height: 50}, geometry.Point{X: 60, Y: 60}},
		{"flip-right", geometry.Rect(5, 60, 20, 20), PopoverPlacementLeft, geometry.Size{Width: 40, Height: 50}, geometry.Point{X: 25, Y: 60}},
		{"slide-up", geometry.Rect(100, 140, 20, 20), PopoverPlacementRight, geometry.Size{Width: 40, Height: 50}, geometry.Point{X: 120, Y: 100}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snapshot := popoverPlacementSnapshot{anchor: tc.anchor, placement: tc.side, workArea: geometry.Rect(0, 0, 200, 150), constrained: true}
			if got := snapshot.bodyPosition(tc.body); got != tc.want {
				t.Fatal("侧向退避不符合预期", got, tc.want)
			}
		})
	}
}

// 原生尺寸立即生效，通知可同步、延迟或完全不再发送；查询独立读取实际值。
type presentationPopup struct {
	recordingPlatformPopup
	handler    platform.EventHandler
	actual     events.SizeEvent
	scale      float32
	syncSize   bool
	position   geometry.Point
	positions  []geometry.Point
	image      image.Image
	queries    int
	shows      int
	repaints   int
	queryError error
	onQuery    func()
	onRepaint  func()
	onPosition func()
	onShow     func()
}

func (p *presentationPopup) SetSize(w, h float32) {
	p.actual.PixelWidth = float32(math.Ceil(float64(w * p.scale)))
	p.actual.PixelHeight = float32(math.Ceil(float64(h * p.scale)))
	p.actual.Width, p.actual.Height = p.actual.PixelWidth/p.scale, p.actual.PixelHeight/p.scale
	if p.syncSize {
		p.handler(p.actual)
	}
}

func (p *presentationPopup) ClientSize() (geometry.Size, geometry.Size, error) {
	p.queries++
	if p.onQuery != nil {
		p.onQuery()
	}
	return geometry.Size{Width: p.actual.Width, Height: p.actual.Height},
		geometry.Size{Width: p.actual.PixelWidth, Height: p.actual.PixelHeight}, p.queryError
}

func (p *presentationPopup) SetPosition(x, y float32) {
	p.position = geometry.Point{X: x, Y: y}
	p.positions = append(p.positions, p.position)
	if p.onPosition != nil {
		p.onPosition()
	}
}

func (p *presentationPopup) Show() error {
	p.shows++
	if p.onShow != nil {
		p.onShow()
	}
	// 对应 Windows Show 内部的同步 WM_PAINT，提交前仍应暂停。
	p.handler(events.PaintEvent{})
	return nil
}

func (p *presentationPopup) Repaint() error {
	p.repaints++
	if p.onRepaint != nil {
		p.onRepaint()
	}
	p.handler(events.PaintEvent{})
	return nil
}

func (p *presentationPopup) Draw(src image.Image) error {
	p.image = graphics.CopyToBitmap(src, graphics.PixelFormatRGBA, nil)
	return nil
}

type presentationPlatform struct {
	*placementPlatform
	native   *presentationPopup
	scale    float32
	syncSize bool
	onShow   func()
}

func (p *presentationPlatform) NewPopup(_ platform.Window, size geometry.Size, handler platform.EventHandler, _ platform.PopupOptions) (platform.Popup, error) {
	p.native = &presentationPopup{handler: handler, scale: p.scale, syncSize: p.syncSize, onShow: p.onShow}
	p.native.SetSize(size.Width, size.Height)
	return p.native, nil
}

func (*presentationPlatform) NewPainter(surface platform.Surface) (graphics.Painter, error) {
	return software.NewPainter(surface)
}

type presentationWidget struct {
	WidgetBase
	size      geometry.Size
	color     color.RGBA
	onArrange func()
}

func (w *presentationWidget) Measure(c layout.Constraint) layout.Measurement {
	return layout.Measured(c.Clamp(w.size))
}

func (w *presentationWidget) Arrange(r geometry.Rectangle) {
	w.WidgetBase.Arrange(r)
	if w.onArrange != nil {
		w.onArrange()
	}
}

func (w *presentationWidget) Paint(p Painter) {
	p.FillRect(geometry.Rectangle{Size: w.Rect().Size}, graphics.ColorOf(w.color))
}

type testPopoverPresentation interface {
	Widget() Widget
	SetWidget(Widget)
	SetModal(bool)
	SetPlacement(PopoverPlacement)
	SetAutoAdjust(bool)
	Show() error
	Hide()
	Destroy()
}

func testPresentationCore(p testPopoverPresentation) *popover {
	if ordinary, ok := p.(*popover); ok {
		return ordinary
	}
	return testSharedCore(p.(SharedPopover))
}

func TestTransientPresentationGeometryAndFirstFrame(t *testing.T) {
	for _, shared := range []bool{false, true} {
		t.Run(fmt.Sprintf("shared=%t", shared), func(t *testing.T) {
			for _, synchronous := range []bool{false, true} {
				for _, scale := range []float32{1, 1.5, 2} {
					t.Run(fmt.Sprintf("sync=%t/scale=%g", synchronous, scale), func(t *testing.T) {
						base, _, plat, app := placementFixture(t, geometry.Rect(0, 0, 500, 400))
						w := app.windows[0]
						t.Cleanup(w.Destroy)
						base.anchor.Arrange(geometry.Rect(460, 340, 30, 20))
						backend := &presentationPlatform{placementPlatform: plat, scale: scale, syncSize: synchronous}
						app.platform = backend
						var current testPopoverPresentation
						var content *presentationWidget
						var wantPosition geometry.Point
						backend.onShow = func() {
							n := backend.native
							if n.image == nil || color.RGBAModel.Convert(n.image.At(n.image.Bounds().Dx()/2, n.image.Bounds().Dy()/2)).(color.RGBA) != (color.RGBA{}) {
								t.Fatal("原生显示前没有丢弃旧内容；慢绘制会暴露上次像素")
							}
							if testPresentationCore(current).requestedPosition != wantPosition || n.position != wantPosition || content.Rect().Size != (geometry.Size{Width: n.actual.Width, Height: n.actual.Height}) {
								t.Fatalf("显示前仍有旧几何：position=%v native=%v want=%v content=%v actual=%v", testPresentationCore(current).requestedPosition, n.position, wantPosition, content.Rect(), n.actual)
							}
						}
						// 独立预期：小面可在下方右对齐，大面只能在上方右对齐。
						for i, size := range []geometry.Size{{Width: 100, Height: 30}, {Width: 220, Height: 150}, {Width: 100, Height: 30}, {Width: 100, Height: 30}} {
							if shared {
								current = NewSharedPopover(base.anchor)
							} else if current == nil {
								current = NewPopover(base.anchor, &PopoverOptions{Transparent: true})
							}
							t.Cleanup(current.Destroy)
							content = &presentationWidget{size: size, color: color.RGBA{R: uint8(30 + i*40), G: 80, B: 160, A: 255}}
							current.SetWidget(content)
							current.SetModal(true)
							current.SetPlacement(PopoverPlacementBottom)
							current.SetAutoAdjust(true)
							wantPosition = geometry.Point{X: 490 - size.Width, Y: 360}
							if i == 1 {
								wantPosition.Y = 340 - size.Height
							}
							if err := current.Show(); err != nil {
								t.Fatal(err)
							}
							n := backend.native
							if n.queries == 0 || n.repaints != (i+1)*2 || n.image == nil {
								t.Fatal("Show 返回时没有查询实际尺寸并完成当前内容首帧")
							}
							// 软件像素采用预乘 RGBA，采样主体中心；不涉及边缘抗锯齿，无容差。
							got := color.RGBAModel.Convert(n.image.At(n.image.Bounds().Dx()/2, n.image.Bounds().Dy()/2)).(color.RGBA)
							if got != content.color || current.Widget().Snapshot().Bounds.Size != content.Rect().Size {
								t.Fatalf("首帧或语义仍属旧控件：pixel=%v want=%v snapshot=%v", got, content.color, current.Widget().Snapshot().Bounds)
							}
							current.Hide()
						}
					})
				}
			}
		})
	}
}

func TestTransientPresentationRefinesLayoutBeforeShow(t *testing.T) {
	base, _, plat, app := placementFixture(t, geometry.Rect(0, 0, 500, 400))
	t.Cleanup(app.windows[0].Destroy)
	backend := &presentationPlatform{placementPlatform: plat, scale: 1.5}
	app.platform = backend
	p := NewSharedPopover(base.anchor).(*sharedPopover)
	t.Cleanup(p.Destroy)
	content := &presentationWidget{size: geometry.Size{Width: 100, Height: 30}}
	content.onArrange = func() {
		content.onArrange = nil
		content.size = geometry.Size{Width: 180.25, Height: 90.25}
		content.RequestLayout()
	}
	p.SetWidget(content)
	backend.onShow = func() {
		// 原生 ceil(180.25*1.5)=271，ceil(90.25*1.5)=136。
		if content.Rect().Size != (geometry.Size{Width: 271 / float32(1.5), Height: 136 / float32(1.5)}) || testSharedCore(p).requestedSize != content.size {
			t.Fatalf("显示后才细化布局：requested=%v content=%v", testSharedCore(p).requestedSize, content.Rect())
		}
	}
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	backend.native.queryError = platform.ErrUnavailable
	p.Hide()
	shows := backend.native.shows
	if err := p.Show(); !errors.Is(err, platform.ErrUnavailable) || p.Visible() || backend.native.shows != shows {
		t.Fatalf("尺寸查询失败仍显示或丢失原错误：%v", err)
	}
}

func TestTransientPresentationPreparationCancellation(t *testing.T) {
	for _, action := range []string{"unmount", "destroy", "hide", "nonconverging"} {
		t.Run(action, func(t *testing.T) {
			base, _, plat, app := placementFixture(t, geometry.Rect(0, 0, 500, 400))
			w := app.windows[0]
			t.Cleanup(w.Destroy)
			backend := &presentationPlatform{placementPlatform: plat, scale: 1}
			app.platform = backend
			p := NewSharedPopover(base.anchor).(*sharedPopover)
			t.Cleanup(p.Destroy)
			content := &presentationWidget{size: geometry.Size{Width: 100, Height: 30}}
			content.onArrange = func() {
				switch action {
				case "unmount":
					w.SetWidget(nil)
				case "destroy":
					w.Destroy()
				case "hide":
					p.Hide()
				case "nonconverging":
					content.RequestLayout()
				}
			}
			p.SetWidget(content)
			if err := p.Show(); err == nil || p.Visible() || backend.native.shows != 0 || p.Visible() {
				t.Fatalf("取消或不收敛后仍提交显示：%v", err)
			}
		})
	}
}

func TestTransientPresentationFirstFrameCancellation(t *testing.T) {
	base, _, plat, app := placementFixture(t, geometry.Rect(0, 0, 500, 400))
	w := app.windows[0]
	t.Cleanup(w.Destroy)
	backend := &presentationPlatform{placementPlatform: plat, scale: 1}
	app.platform = backend
	p := NewSharedPopover(base.anchor).(*sharedPopover)
	t.Cleanup(p.Destroy)
	p.SetWidget(&presentationWidget{size: geometry.Size{Width: 100, Height: 30}})
	p.Widget().ConnectMount(func() {
		p.Widget().Root().ConnectFrame(func(_ time.Time) {
			if !p.Visible() || len(w.Popovers()) != 1 || w.Popovers()[0].Widget() != p.Widget() {
				t.Fatal("首帧回调观察到未提交的可见状态")
			}
			p.Hide()
		})
	})
	if err := p.Show(); err == nil || p.Visible() || w.shared.current != nil || len(w.Popovers()) != 0 {
		t.Fatalf("首帧取消后仍报告显示成功或保留借用：%v", err)
	}
}

func TestTransientPresentationMoveChangesNativeScale(t *testing.T) {
	base, _, plat, app := placementFixture(t, geometry.Rect(0, 0, 500, 400))
	t.Cleanup(app.windows[0].Destroy)
	backend := &presentationPlatform{placementPlatform: plat, scale: 1}
	app.platform = backend
	p := NewSharedPopover(base.anchor).(*sharedPopover)
	t.Cleanup(p.Destroy)
	p.SetWidget(&presentationWidget{size: geometry.Size{Width: 100, Height: 30}})
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	p.Hide()
	base.anchor.Arrange(geometry.Rect(460, 340, 30, 20))
	p.SetModal(true)
	p.SetAutoAdjust(true)
	p.SetPlacement(PopoverPlacementBottom)
	n := backend.native
	n.onPosition = func() {
		n.onPosition = nil
		// 移到另一显示器后，原生 backing 保持原像素，逻辑尺寸先按新 scale 报告；
		// 没有额外尺寸通知，呈现器必须查询后按新 scale 重新提交请求。
		n.scale = 2
		n.actual.Width, n.actual.Height = n.actual.PixelWidth/2, n.actual.PixelHeight/2
	}
	n.onShow = func() {
		if testSharedCore(p).width != 100 || testSharedCore(p).height != 30 || testSharedCore(p).pixelWidth != 200 || testSharedCore(p).pixelHeight != 60 || n.position != (geometry.Point{X: 390, Y: 360}) {
			t.Fatalf("换屏后仍使用旧 backing 或旧位置：logical=(%g,%g) pixels=(%g,%g) position=%v", testSharedCore(p).width, testSharedCore(p).height, testSharedCore(p).pixelWidth, testSharedCore(p).pixelHeight, n.position)
		}
	}
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
}

func TestTransientPresentationClosedCallbackCannotNestNativePaint(t *testing.T) {
	_, _, makePopup := transientFixture(t)
	first, next := makePopup(nil), makePopup(nil)
	first.Widget().ConnectMount(func() { first.Widget().Root().ConnectFrame(func(time.Time) { first.Hide() }) })
	called := false
	first.ConnectClosed(func() {
		called = true
		if err := next.Show(); err == nil || next.Visible() {
			t.Fatal("原生绘制分发尚未退出，就将同一个绘制上下文借给了另一个 presenter")
		}
	})
	if err := first.Show(); err == nil || !called {
		t.Fatal("没有完成首帧取消及关闭通知")
	}
	if err := next.Show(); err != nil {
		t.Fatalf("原生分发退出后仍不能借用：%v", err)
	}
}

func TestSharedPresentationCancelWhileClearing(t *testing.T) {
	base, _, plat, app := placementFixture(t, geometry.Rect(0, 0, 500, 400))
	t.Cleanup(app.windows[0].Destroy)
	backend := &presentationPlatform{placementPlatform: plat, scale: 1}
	app.platform = backend
	p := NewSharedPopover(base.anchor).(*sharedPopover)
	t.Cleanup(p.Destroy)
	content := &presentationWidget{size: geometry.Size{Width: 100, Height: 30}}
	// 初次 Arrange 时 native 已创建；在隐藏清除回调取消显示。
	content.onArrange = func() { backend.native.onRepaint = func() { p.Hide() } }
	p.SetWidget(content)
	if err := p.Show(); !errors.Is(err, ErrPopoverSuperseded) || backend.native.shows != 0 || p.Visible() || len(app.windows[0].Popovers()) != 0 {
		t.Fatalf("清除期间取消后仍 Map 或留下失活显示：%v", err)
	}
}

type invalidatingPresentationPainter struct {
	graphics.Painter
	backend *invalidatingPresentationPlatform
}

func (p *invalidatingPresentationPainter) InvalidatePresentation() error {
	p.backend.invalidations++
	return p.backend.failure
}

type invalidatingPresentationPlatform struct {
	*presentationPlatform
	failure       error
	invalidations int
}

func (p *invalidatingPresentationPlatform) NewPainter(surface platform.Surface) (graphics.Painter, error) {
	painter, err := p.presentationPlatform.NewPainter(surface)
	return &invalidatingPresentationPainter{Painter: painter, backend: p}, err
}

func TestSharedPresentationInvalidationFailure(t *testing.T) {
	base, _, plat, app := placementFixture(t, geometry.Rect(0, 0, 500, 400))
	t.Cleanup(app.windows[0].Destroy)
	failure := errors.New("discard failed")
	backend := &invalidatingPresentationPlatform{presentationPlatform: &presentationPlatform{placementPlatform: plat, scale: 1}, failure: failure}
	app.platform = backend
	p := NewSharedPopover(base.anchor)
	t.Cleanup(p.Destroy)
	p.SetWidget(&presentationWidget{size: geometry.Size{Width: 100, Height: 30}})
	closed := 0
	p.ConnectClosed(func() { closed++ })
	if err := p.Show(); !errors.Is(err, failure) || backend.native.shows != 0 || p.Visible() || closed != 0 {
		t.Fatalf("失效失败仍显示或丢失错误：%v", err)
	}
	native := backend.native
	backend.failure = nil
	if err := p.Show(); err != nil || backend.native != native || !p.Visible() || backend.invalidations != 2 {
		t.Fatalf("失效失败后的重开重建了资源或未重新失效：%v", err)
	}
}

func TestPopoverFirstVisibleFrameArrangesContent(t *testing.T) {
	p, _, _, app := placementFixture(t, geometry.Rect(0, 0, 1000, 1000))
	defer app.windows[0].Destroy()
	content := &presentationWidget{size: geometry.Size{Width: 100, Height: 60}}
	visibleArranges := 0
	content.onArrange = func() {
		if p.Visible() {
			visibleArranges++
		}
	}
	p.SetWidget(content)
	for i := 1; i <= 2; i++ {
		if err := p.Show(); err != nil {
			t.Fatal(err)
		}
		if visibleArranges != i {
			t.Fatalf("第 %d 次显示没有在可见状态重新布局：%d", i, visibleArranges)
		}
		p.Hide()
	}
}

// --- 窗口内呈现：真实 Software 像素和正常输入路径 ---

type overlayCountPainter struct {
	graphics.Painter
	active       bool
	begins, ends int
}

func (p *overlayCountPainter) Begin(w, h, scale float32) {
	if p.active {
		panic("嵌套 Begin")
	}
	p.active = true
	p.begins++
	p.Painter.Begin(w, h, scale)
}
func (p *overlayCountPainter) End() { p.Painter.End(); p.ends++; p.active = false }

type overlayPaintWidget struct {
	WidgetBase
	size  geometry.Size
	paint func(Painter)
}

func (w *overlayPaintWidget) Measure(c layout.Constraint) layout.Measurement {
	return layout.Measured(c.Clamp(w.size))
}
func (w *overlayPaintWidget) Paint(p Painter) {
	if w.paint != nil {
		w.paint(p)
	}
}

type overlayFactoryPlatform struct {
	*placementPlatform
	failure        error
	painterFailure error
	onPopup        func()
	requests       int
	painterCalls   int
}

func (p *overlayFactoryPlatform) NewPopup(owner platform.Window, size geometry.Size, handler platform.EventHandler, options platform.PopupOptions) (platform.Popup, error) {
	p.requests++
	if p.onPopup != nil {
		p.onPopup()
	}
	if p.failure != nil {
		return nil, p.failure
	}
	return p.placementPlatform.NewPopup(owner, size, handler, options)
}

func (p *overlayFactoryPlatform) NewPainter(surface platform.Surface) (graphics.Painter, error) {
	p.painterCalls++
	if p.painterFailure != nil {
		return nil, p.painterFailure
	}
	return p.placementPlatform.NewPainter(surface)
}

func overlayFixture(t *testing.T, scale float32) (*window, *popover, *transparentFrame, *overlayFactoryPlatform) {
	t.Helper()
	plat := &overlayFactoryPlatform{placementPlatform: &placementPlatform{syncSize: true}}
	app := &application{platform: plat}
	useTestApplication(t, app)
	app.style = style.Sheet(style.Name("popover").BackgroundColor(color.NRGBA{B: 255, A: 255}))
	output := &transparentFrame{}
	backend, err := software.NewPainter(output)
	if err != nil {
		t.Fatal(err)
	}
	native := &desktopTestWindow{}
	w := testWindowWithSurface(&window{surfaceBase: surfaceBase{platformWindow: native, rootBase: rootBase{
		app: app, painter: &overlayCountPainter{Painter: backend}, surface: native, width: 200, height: 140, pixelWidth: 200 * scale, pixelHeight: 140 * scale,
	}}})
	app.windows = []*window{w}
	root := &overlayPaintWidget{size: geometry.Size{Width: 200, Height: 140}}
	root.paint = func(p Painter) {
		p.FillRect(geometry.Rect(0, 0, 200, 140), graphics.ColorOf(color.NRGBA{R: 255, A: 255}))
	}
	anchor := NewButton()
	root.WidgetBase.AddChild(root, anchor)
	anchor.Arrange(geometry.Rect(20, 20, 20, 10))
	w.SetWidget(root)
	p := NewPopover(anchor, &PopoverOptions{Presentation: PopoverPresentationOverlay}).(*popover)
	p.SetStyleName("popover")
	p.SetWidget(&overlayPaintWidget{size: geometry.Size{Width: 60, Height: 40}})
	p.SetAutoAdjust(true)
	p.SetPlacement(PopoverPlacementBottom)
	t.Cleanup(w.Destroy)
	return w, p, output, plat
}

func TestPopoverDefaultSurface(t *testing.T) {
	for _, tc := range []struct {
		name        string
		options     *PopoverOptions
		transparent bool
	}{
		{"nil", nil, false},
		{"zero", &PopoverOptions{}, false},
		{"transparent", &PopoverOptions{Transparent: true}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base, _, plat, app := placementFixture(t, geometry.Rect(0, 0, 500, 400))
			backend := &presentationPlatform{placementPlatform: plat, scale: 1.5}
			app.platform = backend
			app.style = style.Sheet(style.Name("popover").BackgroundColor(color.White).Radius(8).
				BorderWidth(2).Shadow(style.Shadow{Color: color.Black, BlurRadius: 8}))
			p := NewPopover(base.anchor, tc.options).(*popover)
			t.Cleanup(p.Destroy)
			p.SetWidget(&overlayPaintWidget{size: geometry.Size{Width: 60, Height: 40}})
			if err := p.Show(); err != nil {
				t.Fatal(err)
			}
			full := geometry.Rect(0, 0, 60, 40)
			if p.Transparent() != tc.transparent || p.Widget().Rect() != full || p.frameGeometry().safe != full || p.requestedSize != full.Size {
				t.Fatalf("空样式不应占用内容空间：%v %v", p.Widget().Rect(), p.frameGeometry())
			}
			// 预乘 RGBA8，取空内容内部像素，清空值不经过抗锯齿。
			want := color.RGBA{}
			if !tc.transparent {
				want.A = 255
			}
			if got := color.RGBAModel.Convert(backend.native.image.At(12, 12)); got != want {
				t.Fatalf("空样式背景 %v，期望 %v", got, want)
			}
		})
	}
}

func TestBarePopoverPreservesSurfaceAndWidgetClips(t *testing.T) {
	w, base, out, _ := overlayFixture(t, 1)
	p := NewPopover(base.anchor, &PopoverOptions{Transparent: true, Presentation: PopoverPresentationOverlay})
	defer p.Destroy()
	p.SetPlacement(PopoverPlacementBottom)
	root := &overlayPaintWidget{size: geometry.Size{Width: 60, Height: 40}}
	child := newPainterTestWidget(func(draw Painter) {
		draw.FillRect(geometry.Rect(-40, -40, 120, 120), graphics.RGB(0, 255, 0))
	})
	root.AddChild(root, child)
	child.overflow = geometry.Insets{Left: 40, Top: 40, Right: 70, Bottom: 70}
	child.Arrange(geometry.Rect(10, 10, 10, 10))
	p.SetWidget(root)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	// 表面位于 (20,30)，子项位于 (30,40)。取预乘 RGBA8 实色内部点，
	// 绿为子项绘制，红为透出的 Owner；两者均不透明，精确比较。
	red, green := color.RGBA{R: 255, A: 255}, color.RGBA{G: 255, A: 255}
	for _, mode := range []ClipMode{ClipNone, ClipSelf} {
		child.mode = mode
		w.paint()
		margin := green
		if mode == ClipSelf {
			margin = red
		}
		for x, want := range map[int]color.RGBA{15: red, 25: margin, 35: green, 75: margin, 85: red} {
			if got := color.RGBAModel.Convert(out.image.At(x, 45)); got != want {
				t.Fatalf("模式 %d x=%d：得到 %v，期望 %v", mode, x, got, want)
			}
		}
	}
}

func TestPopoverOverlayClearsExplicitStyle(t *testing.T) {
	w, p, out, _ := overlayFixture(t, 1)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	// 预乘 RGBA8，采样主体内部。显式蓝色样式与后方红色 Owner 均为不透明原色。
	for _, tc := range []struct {
		name string
		want color.RGBA
	}{
		{"popover", color.RGBA{B: 255, A: 255}},
		{"", color.RGBA{R: 255, A: 255}},
		{"popover", color.RGBA{B: 255, A: 255}},
	} {
		p.SetStyleName(tc.name)
		w.paint()
		if got := color.RGBAModel.Convert(out.image.At(30, 40)); got != tc.want {
			t.Fatalf("样式 %q 得到 %v，期望 %v", tc.name, got, tc.want)
		}
	}
}

func TestPopoverOverlaySharesOneFrameAndRestoresBackdrop(t *testing.T) {
	for _, scale := range []float32{1, 1.5, 2} {
		t.Run(fmt.Sprint(scale), func(t *testing.T) {
			w, p, out, plat := overlayFixture(t, scale)
			var order []string
			p.ConnectFrame(func(time.Time) { order = append(order, "frame") })
			p.ConnectBeforePaint(func() {
				if w.painter.(*overlayCountPainter).active {
					t.Fatal("BeforePaint 位于 Begin 内")
				}
				order = append(order, "before")
			})
			p.ConnectAfterPaint(func(draw Painter, bounds geometry.Rectangle) {
				order = append(order, "after")
				if bounds != geometry.Rect(0, 0, p.width, p.height) {
					t.Fatal("浮层回调坐标不是 Root 局部", bounds)
				}
				draw.FillRect(geometry.Rect(0, 0, 3, 3), graphics.ColorOf(color.NRGBA{G: 255, A: 255}))
			})
			if err := p.Show(); err != nil {
				t.Fatal(err)
			}
			if out.image != nil {
				t.Fatal("Show 嵌套绘制了 owner")
			}
			w.paint()
			if backend := w.painter.(*overlayCountPainter); backend.begins != 1 || backend.ends != 1 {
				t.Fatal("浮层独立提交了帧", backend.begins, backend.ends)
			}
			if fmt.Sprint(order) != "[frame before after]" {
				t.Fatal("浮层帧回调顺序", order)
			}
			// 不透明 sRGB 原色，预乘值不变；取内部完整像素，不包含 AA 边界，无容差。
			sample := func(x, y float32) color.NRGBA {
				return color.NRGBAModel.Convert(out.image.At(int(x*scale), int(y*scale))).(color.NRGBA)
			}
			if got := sample(30, 40); got != (color.NRGBA{B: 255, A: 255}) {
				t.Fatal("浮层未按 owner 原点绘制", got, p.requestedPosition)
			}
			if got := sample(21, 31); got != (color.NRGBA{G: 255, A: 255}) {
				t.Fatal("AfterPaint 未采用浮层原点", got)
			}
			if got := sample(2, 2); got != (color.NRGBA{R: 255, A: 255}) {
				t.Fatal("浮层清空了 owner", got)
			}
			if plat.requests != 0 || p.painter != w.painter || len(w.Popovers()) != 1 {
				t.Fatal("Overlay 创建了原生资源或丢失独立 Root")
			}
			target := p.target
			p.Hide()
			w.paint()
			if target.Visible() || len(w.Popovers()) != 0 || sample(30, 40) != (color.NRGBA{R: 255, A: 255}) {
				t.Fatal("隐藏未恢复底层或旧句柄有效")
			}
			if err := p.Show(); err != nil {
				t.Fatal(err)
			}
			p.Destroy()
			w.paint()
			if sample(30, 40) != (color.NRGBA{R: 255, A: 255}) {
				t.Fatal("销毁误释放 owner Painter")
			}
		})
	}
}

func TestPopoverOverlayInputCaptureAndOutsideDismiss(t *testing.T) {
	w, p, _, _ := overlayFixture(t, 1)
	button := NewButton()
	button.SetChild(NewLabel("popup"))
	p.SetWidget(button)
	var popupClicks, backgroundClicks int
	button.ConnectClicked(func() { popupClicks++ })
	background := NewClickEventController()
	background.ConnectClicked(func(EventContext, ClickInfo) { backgroundClicks++ })
	w.Widget().AddEventController(background)
	p.SetModal(true)

	p.ConnectOutsidePress(func(events.PointerEvent) { p.Hide() })
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	w.paint()
	send := func(kind events.EventType, point geometry.Point) {
		t.Helper()
		if err := w.DispatchEvent(events.PointerEvent{EventType: kind, PointerType: events.PointerTypeTouch, ID: 1, Position: point}); err != nil {
			t.Fatal(err)
		}
	}
	point := p.toOwner(button.Rect().Center())
	send(events.PointerDown, point)
	send(events.PointerUp, point)
	if popupClicks != 1 || backgroundClicks != 0 || !p.Visible() {
		t.Fatal("浮层内部触摸被判定为外部", popupClicks, backgroundClicks, p.Visible())
	}
	send(events.PointerDown, geometry.Point{X: 190, Y: 130})
	send(events.PointerUp, geometry.Point{X: 190, Y: 130})
	if p.Visible() || backgroundClicks != 0 {
		t.Fatal("外部关闭穿透背景", backgroundClicks)
	}
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	w.paint()
	point = p.toOwner(button.Rect().Center())
	send(events.PointerDown, point)
	p.Hide()
	send(events.PointerMove, geometry.Point{X: 190, Y: 130})
	send(events.PointerUp, geometry.Point{X: 190, Y: 130})
	if popupClicks != 1 || backgroundClicks != 0 {
		t.Fatal("已取消的浮层序列迁移到背景", popupClicks, backgroundClicks)
	}
}

func TestPopoverNativePreferenceFallsBackForUnavailablePopup(t *testing.T) {
	for _, mode := range []PopoverPresentation{PopoverPresentationAuto, PopoverPresentationNative} {
		for _, failure := range []error{platform.ErrUnsupported, platform.ErrUnavailable, errors.New("native failure")} {
			t.Run(fmt.Sprint(mode)+"/"+failure.Error(), func(t *testing.T) {
				w, p, _, plat := overlayFixture(t, 1)
				p.requestedPresentation = mode
				plat.failure = failure
				err := p.Show()
				if errors.Is(failure, platform.ErrUnsupported) || errors.Is(failure, platform.ErrUnavailable) {
					if err != nil || p.presentationMode != PopoverPresentationOverlay || !p.Visible() {
						t.Fatal("未采用窗口内呈现", err)
					}
					w.paint()
				} else if !errors.Is(err, failure) || p.Visible() {
					t.Fatal("普通原生故障被错误降级", err)
				}
			})
		}
	}
}

func TestSharedPopoverInheritsOverlayAndKeepsClientIsolation(t *testing.T) {
	w, parent, _, plat := overlayFixture(t, 1)
	anchor := NewButton()
	anchor.SetChild(NewLabel("nested"))
	parent.SetWidget(anchor)
	if err := parent.Show(); err != nil {
		t.Fatal(err)
	}
	w.paint()
	a, b := NewSharedPopover(anchor), NewSharedPopover(anchor)
	a.SetWidget(NewLabel("first"))
	b.SetWidget(NewLabel("second"))
	a.SetFollowAnchor(false)
	if err := a.Show(); err != nil {
		t.Fatal(err)
	}
	root := a.Widget().Root()
	if a.FollowAnchor() || root.(Popover).FollowAnchor() {
		t.Fatal("共享客户端未传递固定位置设置")
	}
	old := w.Popovers()[1]
	if err := b.Show(); err != nil {
		t.Fatal(err)
	}
	if a.Visible() || old.Visible() || b.Widget().Root() != root || !parent.Visible() || plat.requests != 0 {
		t.Fatal("共享 Overlay 丢失 Root/归属隔离")
	}
	if !b.FollowAnchor() || !root.(Popover).FollowAnchor() {
		t.Fatal("共享弹窗沿用了上个客户端的固定位置设置")
	}
	b.SetFollowAnchor(false)
	if root.(Popover).FollowAnchor() {
		t.Fatal("显示期间更新跟随设置未生效")
	}
	w.paint()
	parent.Hide()
	if b.Visible() || len(w.Popovers()) != 0 {
		t.Fatal("父浮层隐藏未关闭子层")
	}
}

type overlayFrameObserver struct {
	EventControllerBase
	points, frames int
	handle         func(EventContext)
}

func (o *overlayFrameObserver) HandleEvent(ctx EventContext) {
	if o.handle != nil {
		o.handle(ctx)
	}
	if _, ok := ctx.Event().(events.PointerEvent); ok {
		o.points++
	}
}
func (o *overlayFrameObserver) PointerFrameFinished(EventContext) { o.frames++ }

func TestPopoverOverlayPreservesPointerFrameAndMultipleRoots(t *testing.T) {
	w, p, _, _ := overlayFixture(t, 1)
	content := &overlayPaintWidget{size: geometry.Size{Width: 60, Height: 40}}
	observer := &overlayFrameObserver{EventControllerBase: NewEventControllerBase(PhaseBubble)}
	content.AddEventController(observer)
	p.SetWidget(content)
	background := &overlayFrameObserver{EventControllerBase: NewEventControllerBase(PhaseBubble)}
	w.Widget().AddEventController(background)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	w.paint()
	points := []events.PointerEvent{
		{EventType: events.PointerDown, PointerType: events.PointerTypeTouch, ID: 1, Position: geometry.Point{X: 30, Y: 40}},
		{EventType: events.PointerDown, PointerType: events.PointerTypeTouch, ID: 2, Position: geometry.Point{X: 40, Y: 45}},
		{EventType: events.PointerDown, PointerType: events.PointerTypeTouch, ID: 3, Position: geometry.Point{X: 180, Y: 130}},
	}
	if err := w.DispatchEvent(events.PointerFrameEvent{Points: points}); err != nil {
		t.Fatal(err)
	}
	if observer.points != 2 || observer.frames != 1 || background.points != 1 || background.frames != 1 {
		t.Fatal("拆分 Root 改变了原生采样边界", observer, background)
	}
}

type overlaySafeWindow struct {
	desktopTestWindow
	area geometry.Rectangle
	err  error
}

func (w *overlaySafeWindow) SafeArea() (geometry.Rectangle, error) { return w.area, w.err }

func TestPopoverFollowsScrollWithoutRootLayout(t *testing.T) {
	for _, mode := range []PopoverPresentation{PopoverPresentationNative, PopoverPresentationOverlay} {
		t.Run(fmt.Sprint(mode), func(t *testing.T) {
			w, p, _, plat := overlayFixture(t, 1)
			p.requestedPresentation = mode
			anchor := p.Anchor()
			content := &overlayPaintWidget{size: geometry.Size{Width: 150, Height: 500}}
			content.WidgetBase.AddChild(content, anchor)
			anchor.Arrange(geometry.Rect(20, 60, 20, 10))
			scroll := NewScrollView()
			scroll.SetChild(content)
			w.SetWidget(scroll)
			w.paint()
			arranges := 0
			p.SetWidget(&presentationWidget{size: geometry.Size{Width: 30, Height: 20}, onArrange: func() { arranges++ }})
			show := func() {
				t.Helper()
				if err := p.Show(); err != nil {
					t.Fatal(err)
				}
				w.paint()
				if mode == PopoverPresentationNative {
					settlePlacement(t, p)
				}
			}
			check := func(y float32) {
				t.Helper()
				want := geometry.Point{X: 20, Y: y}
				if !p.Visible() || p.requestedPosition != want {
					t.Fatalf("锚点跟随错误，位置 %v，预期 %v", p.requestedPosition, want)
				}
				if mode == PopoverPresentationNative {
					positions := plat.natives[0].positions
					if positions[len(positions)-1] != want {
						t.Fatal("原生窗口未同步定位", positions)
					}
				}
			}
			if !p.FollowAnchor() {
				t.Fatal("默认未跟随锚点")
			}
			show()
			check(70)
			child := NewPopover(p.Widget(), nil).(*popover)
			child.SetWidget(&overlayPaintWidget{size: geometry.Size{Width: 12, Height: 8}})
			child.SetOffset(geometry.Point{X: 1, Y: 3})
			if err := child.Show(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(child.Destroy)
			w.paint()
			before := arranges
			scroll.SetScrollY(12.5)
			if w.layoutDirty {
				t.Fatal("纯滚动不应请求窗口布局")
			}
			w.paint()
			check(57.5)
			if child.requestedPosition != (geometry.Point{X: 21, Y: 60.5}) {
				t.Fatal("子弹层未跟随父弹层的纯位移", child.requestedPosition)
			}
			child.Hide()
			p.SetFollowAnchor(false)
			scroll.SetScrollY(30)
			w.paint()
			check(57.5)
			if arranges != before || p.layoutDirty {
				t.Fatal("仅移动触发了内容布局", arranges, before)
			}
			p.RequestLayout()
			w.paint()
			if mode == PopoverPresentationNative {
				settlePlacement(t, p)
			}
			check(57.5)
			p.Hide()
			show()
			check(40)
			scroll.SetScrollY(35)
			p.SetFollowAnchor(true)
			w.paint()
			if mode == PopoverPresentationNative {
				settlePlacement(t, p)
			}
			check(35)
			p.SetFollowAnchor(false)
			scroll.SetChild(nil)
			if p.Visible() {
				t.Fatal("固定位置的弹窗在锚点卸载后仍然可见")
			}
		})
	}
}

func TestPopoverOverlaySafeAreaResizeAndUnavailableOwner(t *testing.T) {
	w, p, _, _ := overlayFixture(t, 1)
	native := &overlaySafeWindow{area: geometry.Rect(5, 12, 180, 110)}
	w.platformWindow = native
	p.SetOffset(geometry.Point{X: 170, Y: 100})
	p.SetPlacement(PopoverPlacementManual)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	w.paint()
	if r := p.bodyInOwner(); r.Intersect(native.area) != r {
		t.Fatal("浮层超出安全区", r, native.area)
	}
	native.area = geometry.Rect(5, 12, 120, 80)
	w.requestLayout()
	w.paint()
	if r := p.bodyInOwner(); r.Intersect(native.area) != r {
		t.Fatal("安全区变化未重新定位", r, native.area)
	}
	w.observeVisibility(false)
	if p.Visible() || len(w.overlays) != 0 {
		t.Fatal("后台仍保留可交互浮层")
	}
	if err := p.Show(); !errors.Is(err, platform.ErrUnavailable) {
		t.Fatal("后台 Show 没有返回暂不可用", err)
	}
}

func TestPopoverOverlayNestedMenuKeepsPresentationIndependent(t *testing.T) {
	w, p, _, plat := overlayFixture(t, 1)
	anchor := NewButton()
	p.SetWidget(anchor)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	w.paint()
	menu := NewPopoverMenu(anchor)
	branch := NewMenuItem("branch", nil)
	branch.SetSubmenu(NewSliceListModel([]*MenuItem{NewMenuItem("leaf", nil)}))
	menu.SetMenu(NewSliceListModel([]*MenuItem{branch}))
	t.Cleanup(menu.Destroy)
	if err := menu.ShowAt(geometry.Point{}); err != nil {
		t.Fatal(err)
	}
	w.paint()
	menu.openChild(branch, true)
	w.paint()
	if menu.child == nil || !menu.child.Visible() || plat.requests != 0 || len(w.Popovers()) != 3 {
		t.Fatal("嵌套菜单依赖原生呈现", len(w.Popovers()), plat.requests)
	}
	p.Hide()
	if menu.Visible() || len(w.Popovers()) != 0 {
		t.Fatal("父层结束没有关闭完整菜单链")
	}
}

func TestPopoverRejectsInvalidPresentationBeforeResourceCreation(t *testing.T) {
	_, p, _, plat := overlayFixture(t, 1)
	p.requestedPresentation = PopoverPresentation(255)
	if err := p.Show(); err == nil || p.Visible() || plat.requests != 0 {
		t.Fatal("非法承载请求创建了资源或被当成成功", err)
	}
}

func TestPopoverOverlayNestedModalRestoresParent(t *testing.T) {
	w, parent, _, _ := overlayFixture(t, 1)
	anchor := NewButton()
	parent.SetWidget(anchor)
	parent.SetModal(true)
	if err := parent.Show(); err != nil {
		t.Fatal(err)
	}
	w.paint()
	child := NewSharedPopover(anchor)
	child.SetWidget(NewButton())
	child.SetModal(true)
	if err := child.Show(); err != nil {
		t.Fatal(err)
	}
	if w.modalTarget == parent {
		t.Fatal("子层未取得模态输入")
	}
	child.Hide()
	if w.modalTarget != parent || !parent.ownsModalInput() {
		t.Fatal("子层关闭丢失父模态输入")
	}
}

func TestPopoverOverlayForwardsKeysOnlyFromFocusedModalAnchor(t *testing.T) {
	w, parent, _, _ := overlayFixture(t, 1)
	menu := NewMenuButton()
	menu.SetChild(NewLabel("menu"))
	menu.SetMenu(NewSliceListModel([]*MenuItem{NewMenuItem("action", nil)}))
	menu.SetFocusOnPointer(true)
	// 组内菜单保留非模态键盘转发，独立菜单自己取得模态输入。
	group := NewMenuButtonGroup()
	group.AddChild(menu)
	parent.SetWidget(group)
	parent.SetModal(true)

	parent.ConnectOutsidePress(func(events.PointerEvent) { parent.Hide() })
	if err := parent.Show(); err != nil {
		t.Fatal(err)
	}
	w.paint()
	if err := menu.Open(); err != nil {
		t.Fatal(err)
	}
	child := menu.pm.popoverHost()
	if err := child.DispatchEvent(events.KeyEvent{EventType: events.KeyDown, Key: events.KeyEscape}); err == nil {
		t.Fatal("公共子层入口绕过模态所有权")
	}
	if err := w.DispatchEvent(events.KeyEvent{EventType: events.KeyDown, Key: events.KeyEscape}); err != nil {
		t.Fatal(err)
	}
	if menu.Opened() || !parent.Visible() {
		t.Fatal("焦点锚点未通过正常路径转发 Escape")
	}
}

func TestPopoverModalSelfAnchorEndsWithoutAncestryLoop(t *testing.T) {
	w, p, _, _ := overlayFixture(t, 1)
	p.SetModal(true)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	w.paint()
	p.SetAnchor(p.Widget())
	if p.Visible() || w.modalTarget != nil {
		t.Fatal("循环锚点未结束当前模态显示")
	}
	if err := p.Show(); err == nil {
		t.Fatal("循环锚点被接受")
	}
}

func TestPopoverOverlayIgnoresNewTargetsInCurrentPointerSample(t *testing.T) {
	w, p, _, _ := overlayFixture(t, 1)
	p.SetModal(true)

	p.ConnectOutsidePress(func(events.PointerEvent) { p.Hide() })
	observer := &overlayFrameObserver{EventControllerBase: NewEventControllerBase(PhaseCapture)}
	observer.handle = func(ctx EventContext) {
		if e, ok := ctx.Event().(events.PointerEvent); ok && e.EventType == events.PointerDown && e.ID == 1 {
			if err := p.Show(); err != nil {
				t.Fatal(err)
			}
		}
	}
	w.Widget().AddEventController(observer)
	w.paint()
	points := []events.PointerEvent{
		{PointerType: events.PointerTypeTouch, ID: 1, EventType: events.PointerDown, Position: geometry.Point{X: 170, Y: 120}},
		{PointerType: events.PointerTypeTouch, ID: 2, EventType: events.PointerDown, Position: geometry.Point{X: 180, Y: 125}},
	}
	if err := w.DispatchEvent(events.PointerFrameEvent{Points: points}); err != nil {
		t.Fatal(err)
	}
	if !p.Visible() {
		t.Fatal("当前采样的剩余触点关闭了刚打开的浮层")
	}
	for i := range points {
		points[i].EventType = events.PointerUp
	}
	if err := w.DispatchEvent(events.PointerFrameEvent{Points: points}); err != nil {
		t.Fatal(err)
	}
	if !p.Visible() {
		t.Fatal("被抑制触点的抬起穿透新浮层")
	}
}

func TestPopoverNativeTerminationDuringHiddenClearDefersRelease(t *testing.T) {
	p, _, plat, _ := placementFixture(t, geometry.Rect(0, 0, 1000, 1000))
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	p.Hide()
	native := plat.natives[0]
	backend := &lifecyclePainter{}
	backend.onBegin = func() { native.handler(events.DestroyEvent{}) }
	p.painter = backend
	p.presentation.(*nativePopoverPresentation).painter = backend
	if err := p.Show(); err == nil || p.Visible() {
		t.Fatal("隐藏清空期间终止仍然显示", err)
	}
	if fmt.Sprint(backend.calls) != "[begin end destroy]" {
		t.Fatal("原生资源在隐藏绘制中提前释放", backend.calls)
	}
}

func TestPopoverOverlayKeepsFinalOwnerShape(t *testing.T) {
	w, p, out, _ := overlayFixture(t, 1)
	w.clientChrome, w.transparent = true, true
	p.SetPlacement(PopoverPlacementManual)
	p.SetOffset(geometry.Point{X: -20, Y: -20})
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	w.paint()
	// sRGB 预乘 RGBA；角外完整像素必须透明，内部完整像素为浮层原色，不采样 AA 边。
	corner := color.RGBAModel.Convert(out.image.At(0, 0)).(color.RGBA)
	inside := color.RGBAModel.Convert(out.image.At(15, 15)).(color.RGBA)
	if corner != (color.RGBA{}) || inside != (color.RGBA{B: 255, A: 255}) {
		t.Fatal("浮层绘制覆盖了 owner 最终外形", corner, inside)
	}
}

func TestPopoverOverlayComposesZoomWithTargetOriginAndClip(t *testing.T) {
	for _, scale := range []float32{1, 1.5, 2} {
		t.Run(fmt.Sprint(scale), func(t *testing.T) {
			w, p, out, _ := overlayFixture(t, scale)
			child := &overlayPaintWidget{size: geometry.Size{Width: 20, Height: 12}}
			child.paint = func(draw Painter) {
				if draw.PixelScale() != 2*scale {
					t.Fatal("Zoom 与设备倍率未组合", draw.PixelScale())
				}
				draw.SetPixelSnap(PixelSnapNone)
				draw.SetClipRect(geometry.Rect(4, 3, 3, 2))
				draw.FillRect(geometry.Rect(0, 0, 20, 12), graphics.ColorOf(color.NRGBA{G: 255, A: 255}))
			}
			zoom := NewZoom()
			zoom.SetScale(2)
			zoom.SetChild(child)
			p.SetWidget(zoom)
			if err := p.Show(); err != nil {
				t.Fatal(err)
			}
			w.paint()
			if p.requestedPosition != (geometry.Point{X: 20, Y: 30}) {
				t.Fatal("浮层基准位置变化", p.requestedPosition)
			}
			// 不透明 sRGB 原色，预乘值不变；取完整内部像素，不包含 AA 边界，无容差。
			// child clip 经 2x Zoom 后为 (8,6,6,4)，再加 owner-local 位移 (20,30)。
			for _, sample := range []struct {
				x, y float32
				want color.NRGBA
			}{{29, 37, color.NRGBA{G: 255, A: 255}}, {27, 37, color.NRGBA{B: 255, A: 255}}, {35, 37, color.NRGBA{B: 255, A: 255}}, {10, 10, color.NRGBA{R: 255, A: 255}}} {
				got := color.NRGBAModel.Convert(out.image.At(int(sample.x*scale), int(sample.y*scale))).(color.NRGBA)
				if got != sample.want {
					t.Fatalf("(%g,%g)=%v，期望 %v", sample.x, sample.y, got, sample.want)
				}
			}
		})
	}
}

func TestPopoverOverlayFollowsAnchorZoomAndKeepsFrameCoordinates(t *testing.T) {
	for _, deviceScale := range []float32{1, 1.5, 2} {
		t.Run(fmt.Sprint(deviceScale), func(t *testing.T) {
			w, p, out, plat := overlayFixture(t, deviceScale)
			root := w.Widget()
			w.SetWidget(nil)
			zoom := NewZoom()
			zoom.SetScale(1.5)
			zoom.SetChild(root)
			w.SetWidget(zoom)
			zoom.Arrange(geometry.Rect(0, 0, 200, 140))
			var pixelScale, afterScale float32
			var afterBounds geometry.Rectangle
			leaf := &overlayPaintWidget{size: geometry.Size{Width: 40, Height: 20}}
			leaf.paint = func(draw Painter) {
				pixelScale = draw.PixelScale()
				draw.SetPixelSnap(PixelSnapNone)
				draw.FillRect(geometry.Rect(4, 3, 12, 8), graphics.RGB(0, 255, 0))
			}
			leaf.SetFocusable(true)
			var local, raw geometry.Point
			leaf.AddEventController(newRecordingController("overlay-zoom", PhaseTarget, new([]string), func(ctx EventContext) {
				if event, ok := ctx.Event().(events.PointerEvent); ok {
					local, _ = ctx.Position()
					raw = event.Position
				}
			}))
			p.SetWidget(leaf)
			p.ConnectAfterPaint(func(draw Painter, bounds geometry.Rectangle) {
				afterScale, afterBounds = draw.PixelScale(), bounds
			})
			if err := p.Show(); err != nil {
				t.Fatal(err)
			}
			w.paint()
			if p.requestedPosition != (geometry.Point{X: 30, Y: 45}) || p.requestedSize != (geometry.Size{Width: 60, Height: 30}) ||
				leaf.Rect() != geometry.Rect(0, 0, 40, 20) || leaf.Snapshot().Bounds != geometry.Rect(0, 0, 60, 30) ||
				pixelScale != 1.5*deviceScale || afterScale != deviceScale || afterBounds != geometry.Rect(0, 0, 60, 30) {
				t.Fatal("锚点缩放、内容坐标与目标DPI混淆", p.requestedPosition, p.requestedSize, leaf.Rect(), leaf.Snapshot(), pixelScale, afterScale, afterBounds)
			}
			// 预乘sRGB原色；采样在完整内部像素，无AA边界，无容差。
			// 内容矩形经1.5倍缩放后加浮层位移(30,45)，覆盖(36,49.5)-(54,61.5)。
			for _, sample := range []struct {
				x, y float32
				want color.RGBA
			}{{40, 54, color.RGBA{G: 255, A: 255}}, {34, 54, color.RGBA{B: 255, A: 255}}, {15, 15, color.RGBA{R: 255, A: 255}}} {
				got := color.RGBAModel.Convert(out.image.At(int(sample.x*deviceScale), int(sample.y*deviceScale))).(color.RGBA)
				if got != sample.want {
					t.Fatalf("设备倍率%g，采样(%g,%g)=%v，预期%v", deviceScale, sample.x, sample.y, got, sample.want)
				}
			}
			if err := w.DispatchEvent(events.PointerEvent{EventType: events.PointerMove, Position: geometry.Point{X: 60, Y: 60}}); err != nil {
				t.Fatal(err)
			}
			if local != (geometry.Point{X: 20, Y: 10}) || raw != (geometry.Point{X: 30, Y: 15}) {
				t.Fatal("owner位移或内容倍率重复应用到输入", local, raw)
			}
			if size, ok := MapSize(p.anchor, leaf, p.anchor.Rect().Size); !ok || size != (geometry.Size{Width: 20, Height: 10}) {
				t.Fatal("Overlay跨Root尺寸映射丢失共同坐标空间", size, ok)
			}
			p.SetFocusedWidget(leaf)
			presentation, backend := p.presentation, p.painter
			zoom.SetScale(.75)
			w.paint()
			if p.widgetScale() != .75 || p.requestedSize != (geometry.Size{Width: 30, Height: 15}) ||
				p.presentation != presentation || p.painter != backend || p.FocusedWidget() != leaf {
				t.Fatal("动态缩放丢失分配、呈现或焦点", p.widgetScale(), p.requestedSize)
			}
			zoom.SetScalePopovers(false)
			w.paint()
			if p.widgetScale() != 1 || p.requestedSize != (geometry.Size{Width: 40, Height: 20}) || plat.requests != 0 {
				t.Fatal("关闭关联缩放改变承载或保留旧倍率", p.widgetScale(), p.requestedSize, plat.requests)
			}
		})
	}
}

type popoverCursorRecorder struct {
	shape     platform.CursorShape
	destroyed int
	sets      int
}

func (c *popoverCursorRecorder) SetShape(shape platform.CursorShape) { c.shape = shape; c.sets++ }
func (c *popoverCursorRecorder) Destroy()                            { c.destroyed++ }

func TestNativePopoverOwnsCursorAndKeepsCaptureShape(t *testing.T) {
	p, _, plat, app := placementFixture(t, geometry.Rect(0, 0, 1000, 1000))
	ownerCursor := &popoverCursorRecorder{shape: platform.CursorCrosshair}
	app.windows[0].cursor = ownerCursor
	cursor, created := &popoverCursorRecorder{}, 0
	plat.cursorFactory = func(surface platform.Surface) (platform.Cursor, error) {
		created++
		if surface != plat.natives[len(plat.natives)-1] {
			t.Fatal("Cursor 未绑定当前 Popup")
		}
		return cursor, nil
	}
	root := &popoverMeasureWidget{size: geometry.Size{Width: 180, Height: 70}}
	left, right := NewButton(), NewButton()
	left.SetCursor(CursorText)
	right.SetCursor(CursorCrosshair)
	left.AddEventController(NewDragEventController())
	root.WidgetBase.AddChild(root, left)
	root.WidgetBase.AddChild(root, right)
	p.SetWidget(root)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	left.Arrange(geometry.Rect(0, 0, 50, 50))
	right.Arrange(geometry.Rect(80, 0, 80, 50))
	send := func(kind events.EventType, x float32, down bool) {
		t.Helper()
		buttons := events.PointerButtons(0)
		if down {
			buttons = events.PointerButtonLeftDown
		}
		point := absOrigin(root)
		point.X, point.Y = point.X+x, point.Y+20
		if err := p.DispatchEvent(events.PointerEvent{EventType: kind, Position: point, Button: events.PointerButtonLeft, Buttons: buttons}); err != nil {
			t.Fatal(err)
		}
	}
	send(events.PointerMove, 20, false)
	if cursor.shape != platform.CursorText || ownerCursor.sets != 0 {
		t.Fatal("悬停未更新独立 Popup Cursor", cursor.shape, ownerCursor.sets)
	}
	send(events.PointerDown, 20, true)
	send(events.PointerMove, 120, true)
	if cursor.shape != platform.CursorText || p.dispatcher.captureTarget != left {
		t.Fatal("拖选越界丢失捕获光标", cursor.shape, p.dispatcher.captureTarget)
	}
	send(events.PointerUp, 120, false)
	if cursor.shape != platform.CursorCrosshair {
		t.Fatal("捕获结束未恢复悬停光标", cursor.shape)
	}
	right.SetCursor(CursorNone)
	if err := p.DispatchEvent(events.KeyEvent{EventType: events.KeyDown, Key: events.KeyA}); err != nil {
		t.Fatal(err)
	}
	if cursor.shape != platform.CursorNone {
		t.Fatal("按键后未重读控件光标", cursor.shape)
	}
	send(events.PointerLeave, 220, false)
	if cursor.shape != platform.CursorDefault {
		t.Fatal("离开 Popup 后未恢复默认光标", cursor.shape)
	}
	right.SetCursor(CursorNone)
	send(events.PointerMove, 120, false)
	p.Hide()
	if cursor.shape != platform.CursorDefault || cursor.destroyed != 0 {
		t.Fatal("Hide 未复位隐藏光标或释放了可复用资源", cursor.shape, cursor.destroyed)
	}
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	if created != 1 {
		t.Fatal("重开重复创建 Cursor", created)
	}
	p.Destroy()
	if cursor.destroyed != 1 || ownerCursor.destroyed != 0 {
		t.Fatal("Cursor 生命周期归属错误", cursor.destroyed, ownerCursor.destroyed)
	}
}

func TestNativePopoverCursorCreationCanEndPresentation(t *testing.T) {
	p, _, plat, _ := placementFixture(t, geometry.Rect(0, 0, 1000, 1000))
	cursor := &popoverCursorRecorder{}
	plat.cursorFactory = func(platform.Surface) (platform.Cursor, error) {
		p.Destroy()
		return cursor, nil
	}
	if err := p.Show(); err == nil || p.Visible() || cursor.destroyed != 1 || !plat.natives[0].destroyed {
		t.Fatal("Cursor 工厂重入终止后仍发布资源", err, cursor.destroyed)
	}
}

func TestOverlayPopoverUsesOwnerCursor(t *testing.T) {
	w, p, _, plat := overlayFixture(t, 1)
	cursor, created := &popoverCursorRecorder{}, 0
	w.cursor = cursor
	plat.cursorFactory = func(platform.Surface) (platform.Cursor, error) {
		created++
		return &popoverCursorRecorder{}, nil
	}
	content := NewButton()
	content.SetCursor(CursorText)
	p.SetWidget(content)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	w.paint()
	point := p.toOwner(absOrigin(content))
	point.X, point.Y = point.X+content.Rect().Width/2, point.Y+content.Rect().Height/2
	if err := w.DispatchEvent(events.PointerEvent{EventType: events.PointerMove, Position: point}); err != nil {
		t.Fatal(err)
	}
	if created != 0 || cursor.shape != platform.CursorText {
		t.Fatal("Overlay 未借用 owner Cursor", created, cursor.shape)
	}
	p.Destroy()
	if cursor.destroyed != 0 {
		t.Fatal("Overlay 释放了 owner Cursor")
	}
}

func TestPopoverUsesHostDefaultAndExplicitPreference(t *testing.T) {
	for _, hostMode := range []PopoverPresentation{PopoverPresentationNative, PopoverPresentationOverlay} {
		for _, ownMode := range []PopoverPresentation{PopoverPresentationAuto, PopoverPresentationNative, PopoverPresentationOverlay} {
			t.Run(fmt.Sprintf("host=%d/popover=%d", hostMode, ownMode), func(t *testing.T) {
				w, p, _, plat := overlayFixture(t, 1)
				w.defaultPopoverPresentation, p.requestedPresentation = hostMode, ownMode
				want := ownMode
				if want == PopoverPresentationAuto {
					want = hostMode
				}
				if err := p.Show(); err != nil {
					t.Fatal(err)
				}
				if p.presentationMode != want || (want == PopoverPresentationNative) != (plat.requests == 1) {
					t.Fatal("宿主默认值或独立 Popover 显式覆盖无效")
				}
				p.Hide()
				if err := p.Show(); err != nil || plat.requests > 1 {
					t.Fatal("重开没有复用已选资源", err)
				}
			})
		}
	}
}

func TestPopoverPainterCapabilityFallbackCleansNativeResources(t *testing.T) {
	for _, failure := range []error{platform.ErrUnsupported, platform.ErrUnavailable, errors.New("painter failure")} {
		t.Run(failure.Error(), func(t *testing.T) {
			w, p, _, plat := overlayFixture(t, 1)
			p.requestedPresentation, p.transparent = PopoverPresentationNative, true
			plat.painterFailure = failure
			err := p.Show()
			if len(plat.natives) != 1 || !plat.natives[0].destroyed {
				t.Fatal("失败 Painter 的原生 Popup 没有清理")
			}
			if errors.Is(failure, platform.ErrUnsupported) || errors.Is(failure, platform.ErrUnavailable) {
				if err != nil || !p.Visible() || p.presentationMode != PopoverPresentationOverlay || !p.Transparent() {
					t.Fatal("Painter 能力不足未保留透明意图并降级", err)
				}
				plat.natives[0].handler(events.SizeEvent{Width: 999, Height: 999})
				plat.natives[0].handler(events.DestroyEvent{})
				if !p.Visible() || p.width == 999 {
					t.Fatal("失败候选回调污染了 Overlay")
				}
				w.paint()
			} else if !errors.Is(err, failure) || p.Visible() {
				t.Fatal("普通 Painter 故障被忽略", err)
			}
		})
	}
}

func TestPopoverCapabilityFallbackDoesNotReviveCancelledOperation(t *testing.T) {
	for _, cancel := range []string{"hide", "destroy", "owner", "anchor"} {
		t.Run(cancel, func(t *testing.T) {
			w, p, _, plat := overlayFixture(t, 1)
			p.requestedPresentation = PopoverPresentationNative
			plat.failure = platform.ErrUnavailable
			plat.onPopup = func() {
				switch cancel {
				case "hide":
					p.Hide()
				case "destroy":
					p.Destroy()
				case "owner":
					w.Destroy()
				case "anchor":
					p.anchor = NewButton()
				}
			}
			if err := p.Show(); err == nil || p.Visible() || len(w.overlays) != 0 || plat.requests != 1 {
				t.Fatal("已失效的创建被降级恢复", err)
			}
		})
	}
}

func TestPopoverFallbackRetainsBothFailureCauses(t *testing.T) {
	w, p, _, plat := overlayFixture(t, 1)
	p.requestedPresentation = PopoverPresentationNative
	plat.failure = platform.ErrUnsupported
	w.width, w.height = 0, 0
	if err := p.Show(); !errors.Is(err, platform.ErrUnsupported) || !errors.Is(err, platform.ErrUnavailable) || p.Visible() {
		t.Fatal("没有保留原生和 Overlay 的失败原因", err)
	}
}

func TestPopoverNestedNativeFailureDoesNotMixPresentations(t *testing.T) {
	w, parent, _, plat := overlayFixture(t, 1)
	w.defaultPopoverPresentation = PopoverPresentationOverlay
	parent.requestedPresentation = PopoverPresentationNative
	anchor := NewButton()
	parent.SetWidget(anchor)
	if err := parent.Show(); err != nil {
		t.Fatal(err)
	}
	child := NewPopover(anchor, nil).(*popover)
	t.Cleanup(child.Destroy)
	child.SetWidget(NewButton())
	plat.failure = platform.ErrUnsupported
	if err := child.Show(); !errors.Is(err, platform.ErrUnsupported) || child.Visible() || !parent.Visible() || len(w.overlays) != 0 {
		t.Fatal("Native 子层失败混入了 owner Overlay", err)
	}
}

func TestPopoverAutoUsesNewOwnerDefaultAfterMigration(t *testing.T) {
	w, p, _, plat := overlayFixture(t, 1)
	w.defaultPopoverPresentation, p.requestedPresentation = PopoverPresentationOverlay, PopoverPresentationAuto
	original := p.anchor
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	p.Hide()
	next := testWindowWithSurface(&window{surfaceBase: surfaceBase{platformWindow: &desktopTestWindow{}, defaultPopoverPresentation: PopoverPresentationNative}})
	t.Cleanup(next.Destroy)
	anchor := NewButton()
	next.SetWidget(anchor)
	anchor.Arrange(geometry.Rect(20, 20, 20, 10))
	p.SetAnchor(anchor)
	if err := p.Show(); err != nil || p.presentationMode != PopoverPresentationNative || p.owner != next || plat.requests != 1 {
		t.Fatal("迁移后沿用了旧宿主偏好", err)
	}
	p.Hide()
	p.SetAnchor(original)
	if err := p.Show(); err != nil || p.presentationMode != PopoverPresentationOverlay || p.owner != w || !plat.natives[0].destroyed {
		t.Fatal("迁回时未重建为原宿主偏好", err)
	}
}

func TestNativePopoverModalChildBlocksParentInput(t *testing.T) {
	w, parent, menu := modalPopoverMenuFixture(t, PopoverPresentationNative)
	button := parent.Widget().(*Button)
	button.SetMinSize(geometry.Size{Width: 80, Height: 30})
	settlePlacement(t, parent)
	clicks, presses, releases, wheels := 0, 0, 0, 0
	button.ConnectClicked(func() { clicks++ })
	var calls []string
	button.AddEventController(newRecordingController("父面板", PhaseTarget, &calls, func(ctx EventContext) {
		switch ctx.Event().Type() {
		case events.PointerDown:
			presses++
		case events.PointerUp:
			releases++
		case events.Wheel:
			wheels++
		}
	}))
	menu.SetMenu(NewSliceListModel([]*MenuItem{NewMenuItem("Action", nil)}))
	if err := menu.ShowAt(geometry.Point{Y: 40}); err != nil {
		t.Fatal(err)
	}
	pos := geometry.Point{X: 10, Y: 10}
	send := func(e events.Event) {
		t.Helper()
		if err := parent.DispatchEvent(e); err != nil {
			t.Fatal(err)
		}
	}
	click := func() {
		send(events.PointerEvent{EventType: events.PointerDown, Position: pos, Button: events.PointerButtonLeft, Buttons: events.PointerButtonLeftDown})
		send(events.PointerEvent{EventType: events.PointerUp, Position: pos, Button: events.PointerButtonLeft})
	}
	send(events.WheelEvent{Position: pos, DeltaY: 10})
	click()
	if menu.Visible() || w.modalTarget != parent || clicks != 0 || presses != 0 || releases != 0 || wheels != 0 {
		t.Fatalf("首次点击应仅关闭子菜单：菜单=%v 点击=%d 按下=%d 抬起=%d 滚轮=%d", menu.Visible(), clicks, presses, releases, wheels)
	}
	click()
	if clicks != 1 || presses != 1 || releases != 1 {
		t.Fatalf("父层没有恢复输入：%d %d %d", clicks, presses, releases)
	}

	// 第一根手指关闭菜单，同一帧的第二根手指也不能落入恢复的父层。
	if err := menu.ShowAt(geometry.Point{Y: 40}); err != nil {
		t.Fatal(err)
	}
	points := []events.PointerEvent{
		{EventType: events.PointerDown, PointerType: events.PointerTypeTouch, ID: 1, Position: pos},
		{EventType: events.PointerDown, PointerType: events.PointerTypeTouch, ID: 2, Position: pos},
	}
	send(events.PointerFrameEvent{Points: points})
	for i := range points {
		points[i].EventType = events.PointerUp
	}
	send(events.PointerFrameEvent{Points: points})
	if menu.Visible() || clicks != 1 || presses != 1 || releases != 1 {
		t.Fatalf("同帧触点穿透父层：点击=%d 按下=%d 抬起=%d", clicks, presses, releases)
	}

	// 子菜单出现之前已开始的按压不能在子菜单关闭后继续。
	send(events.PointerEvent{EventType: events.PointerDown, Position: pos, Button: events.PointerButtonLeft, Buttons: events.PointerButtonLeftDown})
	if err := menu.ShowAt(geometry.Point{Y: 40}); err != nil {
		t.Fatal(err)
	}
	menu.Hide()
	send(events.PointerEvent{EventType: events.PointerUp, Position: pos, Button: events.PointerButtonLeft})
	if clicks != 1 {
		t.Fatal("模态切换后旧按压仍触发了父按钮")
	}
}

func TestPopoverFocusLossDismissesNestedModalChain(t *testing.T) {
	for _, mode := range []PopoverPresentation{PopoverPresentationNative, PopoverPresentationOverlay} {
		t.Run(fmt.Sprint(mode), func(t *testing.T) {
			w, parent, menu := modalPopoverMenuFixture(t, mode)
			menu.SetMenu(NewSliceListModel([]*MenuItem{NewMenuItem("Action", nil)}))
			var closed []string

			h := parent.ConnectOwnerFocus(func(focused bool) {
				if !focused {
					parent.Hide()
				}
			})
			parent.ConnectClosed(func() { closed = append(closed, "parent") })
			menu.ConnectClosed(func() { closed = append(closed, "menu") })
			if err := menu.ShowAt(geometry.Point{}); err != nil {
				t.Fatal(err)
			}
			if err := w.DispatchEvent(events.FocusEvent{Focused: false}); err != nil {
				t.Fatal(err)
			}
			if fmt.Sprint(closed) != "[menu parent]" || w.modalTarget != nil || len(w.Popovers()) != 0 {
				t.Fatalf("失焦后应从子菜单到父面板各关闭一次，实际 %v，剩余 %d 层", closed, len(w.Popovers()))
			}

			h.Disconnect()
			if err := parent.Show(); err != nil {
				t.Fatal(err)
			}
			if err := menu.ShowAt(geometry.Point{}); err != nil {
				t.Fatal(err)
			}
			if err := w.DispatchEvent(events.FocusEvent{Focused: false}); err != nil {
				t.Fatal(err)
			}
			if menu.Visible() || !parent.Visible() || w.modalTarget != parent {
				t.Fatal("失焦应保留没有连接关闭策略的父面板并恢复其模态所有权")
			}
		})
	}
}

func TestPopoverOffsetAndOptionalAdjustment(t *testing.T) {
	base, w, _, _ := placementFixture(t, geometry.Rect(0, 0, 120, 100))
	p := NewPopover(base.anchor, nil).(*popover)
	t.Cleanup(p.Destroy)
	p.SetWidget(&popoverMeasureWidget{size: geometry.Size{Width: 30, Height: 20}})
	offset := geometry.Point{X: 3, Y: 4}
	p.SetOffset(offset)
	w.err = platform.ErrUnavailable
	// 锚点 (80,80,20,10)，即使工作区不可查询，默认也必须按首选位置显示。
	for _, tc := range []struct {
		mode PopoverPlacement
		want geometry.Point
	}{
		{PopoverPlacementManual, geometry.Point{X: 83, Y: 84}},
		{PopoverPlacementTop, geometry.Point{X: 83, Y: 64}},
		{PopoverPlacementLeft, geometry.Point{X: 53, Y: 84}},
		{PopoverPlacementRight, geometry.Point{X: 103, Y: 84}},
		{PopoverPlacementBottom, geometry.Point{X: 83, Y: 94}},
	} {
		p.SetPlacement(tc.mode)
		if !p.Visible() {
			if err := p.Show(); err != nil {
				t.Fatal(err)
			}
		}
		settlePlacement(t, p)
		if p.requestedPosition != tc.want || len(w.points) != 0 {
			t.Fatalf("未开启避让时方向 %d 的主体原点=%v 查询=%v", tc.mode, p.requestedPosition, w.points)
		}
	}
	w.err = nil
	p.SetAutoAdjust(true)
	settlePlacement(t, p)
	if len(w.points) == 0 || p.requestedPosition != (geometry.Point{X: 83, Y: 64}) || p.Offset() != offset || p.Placement() != PopoverPlacementBottom {
		t.Fatal("翻转后应保留偏移方向与原始请求", p.requestedPosition)
	}
	p.SetAutoAdjust(false)
	settlePlacement(t, p)
	if p.requestedPosition != (geometry.Point{X: 83, Y: 94}) {
		t.Fatal("关闭避让未恢复首选位置")
	}
	// 大偏移可使 Top 表面落在锚点下方，装饰裁剪不得更改请求的方向。
	p.SetPlacement(PopoverPlacementTop)
	p.SetOffset(geometry.Point{Y: 60})
	settlePlacement(t, p)
	if p.requestedPosition != (geometry.Point{X: 80, Y: 120}) {
		t.Fatal("大偏移意外翻转方向", p.requestedPosition)
	}
}

func TestPopoverOverlayAdjustmentOptIn(t *testing.T) {
	w, base, _, _ := overlayFixture(t, 1)
	p := NewPopover(base.anchor, &PopoverOptions{Presentation: PopoverPresentationOverlay}).(*popover)
	p.SetWidget(&overlayPaintWidget{size: geometry.Size{Width: 300, Height: 150}})
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	w.paint()
	if p.requestedSize != (geometry.Size{Width: 300, Height: 150}) || p.requestedPosition != (geometry.Point{X: 20, Y: 20}) {
		t.Fatal("默认布局不应按宿主裁减", p.requestedSize, p.requestedPosition)
	}
	p.SetAutoAdjust(true)
	w.paint()
	if p.requestedSize != (geometry.Size{Width: 200, Height: 140}) || p.requestedPosition != (geometry.Point{}) {
		t.Fatal("开启避让后应受宿主限制", p.requestedSize, p.requestedPosition)
	}
}

func TestOverlayArmsOwnerBeforePainting(t *testing.T) {
	w, p, _, _ := overlayFixture(t, 1)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	var shared time.Time
	p.ConnectFrame(func(at time.Time) {
		shared = at
		_ = p.RequestPaint()
	})
	checked := false
	p.ConnectBeforePaint(func() {
		checked = true
		if !w.framePending || !w.paintDirty {
			t.Fatal("仅浮层有动画，宿主未在绘制前预约")
		}
	})
	w.paint()
	if !checked || shared.IsZero() || shared != w.lastFrame {
		t.Fatal("浮层没有使用宿主帧时钟")
	}
}

func TestPopoverUnmapDefersOwnerDestruction(t *testing.T) {
	p, w, plat, _, _ := ordinaryReuseFixture(t)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	content := p.Widget()
	content.ConnectUnmap(func() {
		w.Destroy()
		if p.painter == nil || plat.natives[0].destroyed || content.Root() != p {
			t.Fatal("退出回调仍在使用的资源已释放")
		}
	})
	content.SetVisible(false)
	if !plat.natives[0].destroyed || content.Root() != nil || w.platformWindow != nil {
		t.Fatal("退出回调结束后未完成宿主销毁")
	}
}

func TestPopoverReopenDuringUnmap(t *testing.T) {
	p, _, _, _, _ := ordinaryReuseFixture(t)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	reopen := p.Widget().ConnectUnmap(func() {
		if err := p.Show(); err != nil {
			t.Error(err)
		}
	})
	p.Hide()
	reopen.Disconnect()
	if !p.Visible() || !IsMapped(p.Widget()) {
		t.Fatal("退出回调重开的浮层被旧操作隐藏")
	}
}
