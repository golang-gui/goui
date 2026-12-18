package mobile

import (
	"errors"
	"image"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/common"
	"github.com/golang-gui/goui/platform/events"
)

type testWindowHost struct{ closed int }

func TestInputPanelObservations(t *testing.T) {
	var p InputPanel
	if _, err := p.State(); err != common.ErrUnavailable {
		t.Fatal("未观察到面板时不应报告隐藏")
	}
	state := common.InputPanelState{Visibility: common.InputPanelVisible}
	if !p.Update(state, nil) || p.Update(state, nil) {
		t.Fatal("初次观察或去重错误")
	}
	state.OccludedRects = []geometry.Rectangle{}
	if !p.Update(state, nil) {
		t.Fatal("范围未知与已知无遮挡必须区分")
	}
	if got, err := p.State(); err != nil || got.OccludedRects == nil {
		t.Fatal("空范围快照变为未知")
	}
	state.OccludedRects = []geometry.Rectangle{geometry.Rect(20, 30, 40, 50)}
	if !p.Update(state, nil) || p.Update(state, nil) {
		t.Fatal("矩形变化通知错误")
	}
	got, _ := p.State()
	got.OccludedRects[0].X = 99
	next, _ := p.State()
	if next.OccludedRects[0].X != 20 {
		t.Fatal("调用者修改了后续快照")
	}
	state.Insets.Bottom = 10
	if !p.Update(state, nil) {
		t.Fatal("边缘变化未通知")
	}
	if !p.Update(state, common.ErrUnavailable) || p.Update(state, common.ErrUnavailable) {
		t.Fatal("失效应只通知一次")
	}
	if got, err := p.State(); err != common.ErrUnavailable || got.OccludedRects != nil {
		t.Fatal("失效后仍返回旧范围")
	}
	if !p.Update(state, nil) {
		t.Fatal("恢复后未通知")
	}
}

func TestInputPanelNotification(t *testing.T) {
	loop := newTestEventLoop(t)
	defer loop.Destroy()
	count := 0
	w, err := NewWindow(loop, func(event events.Event) {
		if _, ok := event.(events.InputPanelEvent); ok {
			count++
		}
	}, &testWindowHost{})
	if err != nil {
		t.Fatal(err)
	}
	loop.Post(func() {
		w.Source().InputPanelChanged()
		w.Destroy()
		w.Source().InputPanelChanged()
		loop.Quit()
	})
	loop.Run()
	if count != 1 {
		t.Fatalf("面板通知依赖绘制目标或销毁后仍交付：%d", count)
	}
}

func TestSafeAreaNotificationWithoutDrawingTarget(t *testing.T) {
	loop := newTestEventLoop(t)
	defer loop.Destroy()
	count := 0
	w, err := NewWindow(loop, func(event events.Event) {
		if _, ok := event.(events.SafeAreaEvent); ok {
			count++
		}
	}, &testWindowHost{})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := any(w).(common.WindowSafeArea); ok {
		t.Fatal("共享移动 Window 不应通过空实现提供 SafeArea 能力")
	}
	loop.Post(func() {
		w.Source().SafeAreaChanged()
		w.Destroy()
		w.Source().SafeAreaChanged()
		loop.Quit()
	})
	loop.Run()
	if count != 1 || w.SurfaceState().Ready {
		t.Fatalf("通知依赖绘制目标或销毁后仍交付：count=%d", count)
	}
}

func (*testWindowHost) SetVisible(bool) error { return nil }
func (h *testWindowHost) Close()              { h.closed++ }

func TestWindowSurfaceLifecycle(t *testing.T) {
	loop := newTestEventLoop(t)
	defer loop.Destroy()
	var types []events.EventType
	var size events.SizeEvent
	paints := 0
	w := &Window{loop: loop, native: &testWindowHost{}}
	if _, managed := any(w).(common.WindowManagement); managed {
		t.Fatal("系统内容宿主不应伪造窗口管理能力")
	}
	w.handler = func(e events.Event) {
		types = append(types, e.Type())
		if e, ok := e.(events.SizeEvent); ok {
			size = e
		}
		if e.Type() == events.Paint {
			paints++
			loop.Quit()
		}
	}
	w.RequestPaint()
	if w.SurfaceState().Ready || w.NativeHandle() != 0 {
		t.Fatal("未收到表面就报告可绘制")
	}
	old := &surfaceTarget{handle: 7, generation: 1, alive: true, present: func(image.Image) error { return nil }}
	w.attach(old, 800, 600, 2)
	w.setVisible(true)
	// 故意让旧 generation 的 Paint 已经排队，再用新目标替换。
	old.revoke()
	w.detach(old)
	next := &surfaceTarget{handle: 8, generation: 2, alive: true, present: func(image.Image) error { return nil }}
	w.attach(next, 900, 600, 3)
	loop.Run()
	if paints != 1 || size.Width != 300 || size.PixelWidth != 900 || w.NativeHandle() != 8 {
		t.Fatalf("恢复错误: paints=%d size=%+v", paints, size)
	}
	want := []events.EventType{events.Surface, events.Size, events.Visibility, events.Surface, events.Surface, events.Size, events.Paint}
	if !reflect.DeepEqual(types, want) {
		t.Fatalf("事件次序=%v，预期=%v", types, want)
	}
	if w.SurfaceState() != (common.SurfaceState{Ready: true, Generation: 2}) {
		t.Fatal(w.SurfaceState())
	}
}

func TestSurfaceRevocationJoinsPresent(t *testing.T) {
	entered, release, returned := make(chan struct{}), make(chan struct{}), make(chan struct{})
	target := &surfaceTarget{handle: 1, generation: 1, alive: true, present: func(image.Image) error { close(entered); <-release; return nil }}
	go func() { target.draw(image.NewRGBA(image.Rect(0, 0, 1, 1))); close(returned) }()
	<-entered
	revoked := make(chan struct{})
	go func() { target.revoke(); close(revoked) }()
	select {
	case <-revoked:
		t.Fatal("提交未完成就允许原生对象销毁")
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	select {
	case <-revoked:
	case <-time.After(time.Second):
		t.Fatal("撤销死锁")
	}
	<-returned
	if target.ready() || !errors.Is(target.draw(nil), common.ErrUnavailable) {
		t.Fatal("撤销后仍然允许原生访问")
	}
}

func TestNativeTargetLeaseRevocation(t *testing.T) {
	target := &surfaceTarget{handle: 17, generation: 3, alive: true}
	w := &Window{target: target}
	lease, err := w.AcquireTarget()
	if err != nil || lease.NativeHandle() != 17 || lease.Generation() != 3 {
		t.Fatalf("借用失败：%v", err)
	}
	finished := make(chan struct{})
	go func() { target.revoke(); close(finished) }()
	deadline := time.Now().Add(time.Second)
	for target.ready() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if target.ready() {
		t.Fatal("原生撤销没有立即拒绝新借用")
	}
	if _, err = w.AcquireTarget(); !errors.Is(err, common.ErrUnavailable) {
		t.Fatalf("撤销期间仍可借用：%v", err)
	}
	if err := target.draw(image.NewRGBA(image.Rect(0, 0, 1, 1))); !errors.Is(err, common.ErrUnavailable) {
		t.Fatalf("撤销期间 Draw 未拒绝：%v", err)
	}
	select {
	case <-finished:
		t.Fatal("借用未释放就完成撤销")
	default:
	}
	lease.Release()
	lease.Release()
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("释放后撤销未结束")
	}
}

func TestWindowDestroyFromCallback(t *testing.T) {
	loop := newTestEventLoop(t)
	defer loop.Destroy()
	host := &testWindowHost{}
	w := &Window{loop: loop, native: host}
	var got []events.EventType
	w.handler = func(e events.Event) {
		got = append(got, e.Type())
		if e.Type() == events.Surface {
			w.Destroy()
		}
	}
	target := &surfaceTarget{handle: 1, generation: 1, alive: true}
	w.attach(target, 320, 240, 1)
	w.Destroy()
	if !reflect.DeepEqual(got, []events.EventType{events.Surface, events.Destroy}) || host.closed != 1 || target.ready() {
		t.Fatalf("销毁重入错误: %v", got)
	}
	if w.NativeHandle() != 0 || !errors.Is(w.RequestPaint(), common.ErrUnavailable) {
		t.Fatal("销毁后仍可用")
	}
}

func TestRevokedQueuedTargetIsIgnored(t *testing.T) {
	loop := newTestEventLoop(t)
	defer loop.Destroy()
	w := &Window{loop: loop, native: &testWindowHost{}, handler: func(events.Event) { t.Error("投递了已经撤销的目标") }}
	target := &surfaceTarget{handle: 9, generation: 1, alive: true}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); target.revoke() }()
	wg.Wait()
	w.attach(target, 300, 200, 1)
	if w.SurfaceState().Ready {
		t.Fatal("已丢失的目标被复活")
	}
}

func TestWindowDrawRequiresLiveVisibleTarget(t *testing.T) {
	loop := newTestEventLoop(t)
	defer loop.Destroy()
	w := &Window{loop: loop, native: &testWindowHost{}}
	presents := 0
	target := &surfaceTarget{handle: 11, generation: 1, alive: true, present: func(image.Image) error { presents++; return nil }}
	w.attach(target, 8, 6, 2)
	img := image.NewRGBA(image.Rect(0, 0, 8, 6))
	if !w.SurfaceState().Ready || !errors.Is(w.Draw(img), common.ErrUnavailable) {
		t.Fatal("目标就绪不等于内容可见")
	}
	w.setVisible(true)
	if !errors.Is(w.Draw(image.NewRGBA(image.Rect(0, 0, 4, 3))), common.ErrUnavailable) {
		t.Fatal("接受了 DIP 大小而非物理像素大小")
	}
	if err := w.Draw(img); err != nil {
		t.Fatal(err)
	}
	// 原生线程已撤销，但 GUI 队列尚未处理 detach：此时也必须拒绝呈现。
	target.revoke()
	if w.SurfaceState().Ready || w.NativeHandle() != 0 || !errors.Is(w.Draw(img), common.ErrUnavailable) {
		t.Fatal("队列延迟导致销毁后的原生访问")
	}
	if presents != 1 {
		t.Fatalf("原生调用次数=%d", presents)
	}
}

func TestWindowDeliveryHandler(t *testing.T) {
	loop := newTestEventLoop(t)
	defer loop.Destroy()
	host := &testWindowHost{}
	w, err := NewWindow(loop, nil, host)
	if err != nil {
		t.Fatal(err)
	}
	var got []events.EventType
	w.SetEventHandler(func(e events.Event) { got = append(got, e.Type()) })
	w.setVisible(true)
	w.Destroy()
	w.SetEventHandler(func(events.Event) { t.Fatal("销毁后重新安装了事件处理函数") })
	w.attach(&surfaceTarget{handle: 3, generation: 1, alive: true}, 100, 80, 1)
	w.setVisible(true)
	w.emit(events.PaintEvent{})
	if !w.Destroyed() || w.handler != nil || w.SurfaceState().Ready || host.closed != 1 {
		t.Fatalf("交付回调销毁后复活：destroyed=%v state=%+v closed=%d", w.Destroyed(), w.SurfaceState(), host.closed)
	}
	if !reflect.DeepEqual(got, []events.EventType{events.Visibility, events.Destroy}) {
		t.Fatalf("事件处理函数未安装或收到销毁后的事件：%v", got)
	}
}

func TestWindowCoreConstructor(t *testing.T) {
	loop := newTestEventLoop(t)
	defer loop.Destroy()
	if _, err := NewWindow(nil, nil, &testWindowHost{}); err == nil {
		t.Fatal("缺失事件循环仍构造宿主")
	}
	if _, err := NewWindow(loop, nil, nil); err == nil {
		t.Fatal("缺失原生适配仍构造宿主")
	}
	w, err := NewWindow(loop, nil, &testWindowHost{})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Destroy()
	if w.NativeHandle() != 0 || w.SurfaceState().Ready || w.visible {
		t.Fatal("核心宿主构造伪造了可绘制目标或可见性")
	}
}

// 环境覆盖值属于逻辑 Window；更换原生目标不重新读取环境，系统密度仍可变化。
func TestWindowCapturesScaleOverride(t *testing.T) {
	for _, setting := range []string{"", "1.25", "invalid"} {
		t.Run(setting, func(t *testing.T) {
			t.Setenv("GOUI_PLAT_SCALE", setting)
			loop := newTestEventLoop(t)
			defer loop.Destroy()
			var sizes []events.SizeEvent
			w, err := NewWindow(loop, func(event events.Event) {
				if size, ok := event.(events.SizeEvent); ok {
					sizes = append(sizes, size)
				}
			}, &testWindowHost{})
			if err != nil {
				t.Fatal(err)
			}
			defer w.Destroy()
			t.Setenv("GOUI_PLAT_SCALE", "3")
			first := &surfaceTarget{handle: 1, generation: 1, alive: true}
			w.attach(first, 800, 600, 2)
			first.revoke()
			w.detach(first)
			w.attach(&surfaceTarget{handle: 2, generation: 2, alive: true}, 900, 600, 3)
			want := []events.SizeEvent{
				{Width: 400, Height: 300, PixelWidth: 800, PixelHeight: 600},
				{Width: 300, Height: 200, PixelWidth: 900, PixelHeight: 600},
			}
			if setting == "1.25" {
				want[0].Width, want[0].Height = 640, 480
				want[1].Width, want[1].Height = 720, 480
			}
			if !reflect.DeepEqual(sizes, want) {
				t.Fatalf("目标重建改变了启动覆盖或冻结了系统密度：%+v，预期 %+v", sizes, want)
			}
			var newerSize events.SizeEvent
			newer, err := NewWindow(loop, func(event events.Event) {
				if size, ok := event.(events.SizeEvent); ok {
					newerSize = size
				}
			}, &testWindowHost{})
			if err != nil {
				t.Fatal(err)
			}
			defer newer.Destroy()
			newer.attach(&surfaceTarget{handle: 3, generation: 3, alive: true}, 900, 600, 2)
			if newerSize != (events.SizeEvent{Width: 300, Height: 200, PixelWidth: 900, PixelHeight: 600}) {
				t.Fatalf("新 Window 没有读取更新后的覆盖值：%+v", newerSize)
			}
		})
	}
}

// 保留取消前的回调以模拟原生已投递、无法撤回的通知。
type frameWindowHost struct {
	testWindowHost
	callbacks     []func(time.Time)
	cancellations int
}

func (h *frameWindowHost) SchedulePaint(fn func(time.Time)) { h.callbacks = append(h.callbacks, fn) }
func (h *frameWindowHost) CancelPaint()                     { h.cancellations++ }
func TestNativeFrameDemandAndTargetReplacement(t *testing.T) {
	loop := newTestEventLoop(t)
	defer loop.Destroy()
	h := &frameWindowHost{}
	paints := 0
	var sample time.Time
	w, err := NewWindow(loop, func(e events.Event) {
		if event, ok := e.(events.PaintEvent); ok {
			sample = event.FrameTime
			paints++
		}
	}, h)
	if err != nil {
		t.Fatal(err)
	}
	target := func(g uint64) *surfaceTarget { return &surfaceTarget{handle: uintptr(g), generation: g, alive: true} }
	w.attach(target(1), 100, 100, 1)
	w.setVisible(true)
	for range 10 {
		_ = w.RequestPaint()
	}
	if len(h.callbacks) != 1 || paints != 0 {
		t.Fatal("未使用原生帧机会或未合并")
	}
	old := h.callbacks[0]
	w.setVisible(false)
	w.setVisible(true)
	old(time.Time{})
	if paints != 0 || !w.paintPending {
		t.Fatal("旧可见周期回调消费了新请求")
	}
	stamp := time.Now().Add(-time.Millisecond)
	h.callbacks[1](stamp)
	if paints != 1 || w.paintPending || sample != stamp {
		t.Fatal("恢复未绘制一次")
	}
	_ = w.RequestPaint()
	stale := h.callbacks[2]
	w.detach(w.target)
	w.attach(target(2), 100, 100, 1)
	stale(time.Time{})
	if paints != 1 || !w.paintPending {
		t.Fatal("旧目标回调污染新目标")
	}
	h.callbacks[3](time.Time{})
	if paints != 2 || !sample.IsZero() {
		t.Fatal("目标替换未恢复")
	}
	_ = w.RequestPaint()
	destroyed := h.callbacks[4]
	w.Destroy()
	destroyed(time.Time{})
	if paints != 2 || h.closed != 1 || h.cancellations != 3 {
		t.Fatalf("销毁未取消：paint=%d close=%d cancel=%d", paints, h.closed, h.cancellations)
	}
}

func TestTouchesIdentityAndCancellation(t *testing.T) {
	var contacts Touches
	down := events.PointerEvent{EventType: events.PointerDown, Button: events.PointerButtonLeft, Buttons: events.PointerButtonLeftDown}
	a, ok := contacts.Update(9, down)
	if !ok || a.ID == 0 || a.PointerType != events.PointerTypeTouch || a.Button != events.PointerButtonNone || a.Buttons != 0 {
		t.Fatalf("触点 Down：%+v %v", a, ok)
	}
	if _, ok := contacts.Update(9, down); ok {
		t.Fatal("重复 Down 覆盖了活动接触")
	}
	b, _ := contacts.Update(3, down)
	move := events.PointerEvent{EventType: events.PointerMove}
	if e, ok := contacts.Update(9, move); !ok || e.ID != a.ID {
		t.Fatalf("原生条目顺序改变导致身份改变：%+v", e)
	}
	if _, ok := contacts.Update(17, move); ok {
		t.Fatal("未知 Move 被当作新接触")
	}
	up, _ := contacts.Update(9, events.PointerEvent{EventType: events.PointerUp})
	if up.ID != a.ID {
		t.Fatal("Up 身份改变")
	}
	c, _ := contacts.Update(9, down)
	if c.ID == a.ID || c.ID == b.ID {
		t.Fatal("重用原生 ID 后公开 ID 被重用")
	}
	canceled := contacts.Cancel()
	if len(canceled) != 2 || canceled[0].ID != b.ID || canceled[1].ID != c.ID {
		t.Fatalf("取消快照或顺序错误：%+v", canceled)
	}
	for _, e := range canceled {
		if e.EventType != events.PointerCancel {
			t.Fatal("取消伪造 Up")
		}
	}
	if len(contacts.Cancel()) != 0 {
		t.Fatal("重复结束接触")
	}
	if _, ok := contacts.Update(9, events.PointerEvent{EventType: events.PointerUp}); ok {
		t.Fatal("迟到 Up 复活接触")
	}
	// 回调中新 Down 不得被旧取消快照删除。
	d, _ := contacts.Update(9, down)
	if e, ok := contacts.Update(9, move); !ok || e.ID != d.ID {
		t.Fatal("取消后新接触丢失")
	}
}

func TestTargetLostBeforeReplacementAndDestroy(t *testing.T) {
	loop := newTestEventLoop(t)
	defer loop.Destroy()
	var order []string
	w, err := NewWindow(loop, func(e events.Event) {
		if s, ok := e.(events.SurfaceEvent); ok {
			if s.State.Ready {
				order = append(order, "ready")
			} else {
				order = append(order, "lost")
			}
		}
	}, &testWindowHost{})
	if err != nil {
		t.Fatal(err)
	}
	src := w.Source()
	if src.ConnectTargetLost(func() {}) != nil {
		t.Fatal("不能在其他线程登记绑定清理")
	}
	loop.Post(func() {
		h := src.ConnectTargetLost(func() { order = append(order, "release") })
		defer h.Disconnect()
		src.Attach(9, 1, 100, 100, 1, nil)
		src.Attach(9, 2, 100, 100, 1, nil)
		src.Revoke()
		src.Revoke()
		src.Attach(9, 3, 100, 100, 1, nil)
		w.Destroy()
		loop.Quit()
	})
	loop.Run()
	want := []string{"ready", "release", "ready", "release", "lost", "ready", "release"}
	if !reflect.DeepEqual(order, want) {
		t.Fatalf("目标清理次序=%v, 预期=%v", order, want)
	}
}
