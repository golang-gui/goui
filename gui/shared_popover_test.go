package gui

import (
	"errors"
	"testing"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
)

type popoverPressController struct {
	EventControllerBase
	pressed bool
}

func (c *popoverPressController) HandleEvent(ctx EventContext) {
	if e, ok := ctx.Event().(events.PointerEvent); ok && e.EventType == events.PointerDown {
		c.pressed = true
	}
}

func (c *popoverPressController) Reset() { c.pressed = false }

func TestPopoverHideResetsNestedControllers(t *testing.T) {
	for _, kind := range []string{"ordinary", "shared"} {
		t.Run(kind, func(t *testing.T) {
			_, _, newPopup := transientFixture(t)
			client := newPopup(nil)
			var p interface {
				SetWidget(Widget)
				Show() error
				Hide()
				Destroy()
				DispatchEvent(events.Event) error
			} = client
			if kind == "ordinary" {
				p = NewPopover(client.Anchor(), nil)
				t.Cleanup(p.Destroy)
			}
			root, child := newTestWidget(), newTestWidget()
			root.SetMinSize(geometry.Size{Width: 100, Height: 60})
			root.AddChild(child)
			capture := &popoverPressController{EventControllerBase: NewEventControllerBase(PhaseCapture)}
			target := &popoverPressController{EventControllerBase: NewEventControllerBase(PhaseTarget)}
			root.AddEventController(capture)
			child.AddEventController(target)
			p.SetWidget(root)
			if err := p.Show(); err != nil {
				t.Fatal(err)
			}
			root.Arrange(geometry.Rect(0, 0, 100, 60))
			child.Arrange(geometry.Rect(5, 5, 90, 50))
			if err := p.DispatchEvent(events.PointerEvent{EventType: events.PointerDown, Position: child.windowRect().Center(), Button: events.PointerButtonLeft}); err != nil {
				t.Fatal(err)
			}
			if !capture.pressed || !target.pressed {
				t.Fatal("正常输入未到达父控件和子控件的控制器")
			}
			p.Hide()
			if capture.pressed || target.pressed {
				t.Fatal("关闭后父控件或子控件的控制器仍保留按压状态")
			}
		})
	}
}

func TestSharedPopoverOwnsOnlyClientState(t *testing.T) {
	w, plat, newPopup := transientFixture(t)
	p, q := newPopup(nil), newPopup(nil)
	a, b := p.Widget(), q.Widget()
	if _, ok := any(p).(Root); ok {
		t.Fatal("SharedPopover 意外实现 Root")
	}
	if a.Root() != nil || b.Root() != nil || w.shared != nil || len(plat.natives) != 0 {
		t.Fatal("构造或 SetWidget 提前挂载/分配宿主")
	}
	mounts, unmounts := 0, 0
	a.ConnectMount(func() { mounts++ })
	a.ConnectUnmount(func() { unmounts++ })
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	root := a.Root()
	if actual, ok := root.(*popover); !ok || actual != w.shared.popup {
		t.Fatal("共享内容没有使用 Surface 缓存的普通 Popover")
	}
	native, painter := testPopoverPopup(testSharedCore(p)), testSharedCore(p).painter
	p.Hide()
	if a.Root() != root || mounts != 1 || unmounts != 0 {
		t.Fatal("Hide 没有保留唯一缓存树")
	}
	before := plat.natives[0].paints
	a.RequestLayout()
	a.RequestPaint()
	if plat.natives[0].paints != before {
		t.Fatal("隐藏内容仍调度原生绘制")
	}
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	if a.Root() != root || mounts != 1 || unmounts != 0 {
		t.Fatal("同一内容重开重新挂载")
	}
	if err := q.Show(); err != nil {
		t.Fatal(err)
	}
	if a.Root() != nil || b.Root() != root || unmounts != 1 || testPopoverPopup(testSharedCore(q)) != native || testSharedCore(q).painter != painter {
		t.Fatal("换内容没有复用唯一 GUI/原生宿主")
	}
	p.SetStyleName("old")
	p.SetModal(true)
	p.SetAutoAdjust(true)
	p.SetOffset(geometry.Point{X: 90, Y: 90})
	p.SetPlacement(PopoverPlacementBottom)
	if !q.Visible() || testSharedCore(q).styleName != "" || q.slot.popup.modal || q.slot.popup.autoAdjust || q.slot.popup.offset != (geometry.Point{}) {
		t.Fatal("失活客户端的配置污染当前显示")
	}
	p.Hide()
	p.Destroy()
	if !q.Visible() || len(plat.natives) != 1 || len(plat.painters) != 1 {
		t.Fatal("旧客户端销毁干扰当前客户端或重建资源")
	}
}

func TestSharedPopoverRecomputesZoomForEachClient(t *testing.T) {
	w, plat, makePopup := transientFixture(t)
	root, a, b := newTestWidget(), newTestWidget(), newTestWidget()
	first, second := NewZoom(), NewZoom()
	first.SetScale(1.25)
	second.SetScale(2)
	second.SetScalePopovers(false)
	first.SetChild(a)
	second.SetChild(b)
	root.AddChild(first)
	root.AddChild(second)
	w.SetWidget(root)
	root.Arrange(geometry.Rect(0, 0, 800, 600))
	first.Arrange(geometry.Rect(20, 20, 100, 40))
	second.Arrange(geometry.Rect(200, 20, 100, 40))
	p, q := makePopup(a), makePopup(b)
	var native platform.Popup
	for _, tc := range []struct {
		client       *sharedPopover
		scale, width float32
	}{
		{p, 1.25, 125}, {q, 1, 100}, {p, 1.25, 125},
	} {
		content := tc.client.Widget().(*popoverMeasureWidget)
		measures := 0
		content.onMeasure = func() {
			anchor := tc.client.Anchor()
			want := geometry.Size{Width: 80, Height: 32}
			if tc.client == q {
				want = geometry.Size{Width: 100, Height: 40}
			}
			if got, ok := MapSize(anchor, content, anchor.Rect().Size); !ok || got != want {
				t.Fatal("共享宿主测量使用了前一客户端的坐标倍率", got, ok, want)
			}
			measures++
		}
		if err := tc.client.Show(); err != nil {
			t.Fatal(err)
		}
		actual := testSharedCore(tc.client)
		if native == nil {
			native = testPopoverPopup(actual)
		}
		if measures == 0 || actual.widgetScale() != tc.scale || actual.requestedSize.Width != tc.width ||
			testPopoverPopup(actual) != native || len(plat.natives) != 1 || actual.Widget() != tc.client.Widget() {
			t.Fatal("共享缓存残留旧倍率或重建资源", actual.widgetScale(), actual.requestedSize)
		}
		tc.client.Hide()
	}
}

func TestPopoverTargetsExpirePerShow(t *testing.T) {
	w, _, newPopup := transientFixture(t)
	p := newPopup(nil)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	first := w.Popovers()[0]
	root := p.Widget().Root()
	closed := 0
	first.ConnectClosed(func() { closed++ })
	p.Hide()
	if first.Visible() || first.Widget() != nil || closed != 1 {
		t.Fatal("关闭没有作废当次目标")
	}
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	second := w.Popovers()[0]
	if second == first || p.Widget().Root() != root {
		t.Fatal("重开未保留 Root 或复用了过期输入身份")
	}
	for _, e := range []events.Event{events.KeyEvent{EventType: events.KeyDown, Key: events.KeyEscape}, events.PointerEvent{EventType: events.PointerDown}} {
		if err := first.DispatchEvent(e); err == nil {
			t.Fatal("旧目标向重新显示的内容投递了输入")
		}
	}
	if err := first.CommitText("old"); err == nil || !second.Visible() || closed != 1 {
		t.Fatal("旧目标提交或关闭影响重新显示")
	}
}

func TestSharedPopoverInactiveFocusAndInput(t *testing.T) {
	_, _, newPopup := transientFixture(t)
	p, q := newPopup(nil), newPopup(nil)
	a := newTestWidget()
	a.SetFocusable(true)
	p.SetWidget(a)
	b := newTestWidget()
	b.SetFocusable(true)
	q.SetWidget(b)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	if !p.SetFocusedWidget(a) || p.SetFocusedWidget(b) {
		t.Fatal("焦点未限制到当前子树")
	}
	if err := q.Show(); err != nil {
		t.Fatal(err)
	}
	if p.FocusedWidget() != nil || p.SetFocusedWidget(a) || p.SetFocusedWidget(b) {
		t.Fatal("旧客户端仍拥有焦点操作权限")
	}
	if err := p.DispatchEvent(events.PointerEvent{EventType: events.PointerDown}); err == nil {
		t.Fatal("旧客户端仍可投递指针输入")
	}
	if !q.SetFocusedWidget(b) || q.FocusedWidget() != b {
		t.Fatal("当前客户端无法设置自己的焦点")
	}
	root := b.Root()
	q.Hide()
	if root.(EventTarget).SetFocusedWidget(b) || b.Focused() {
		t.Fatal("隐藏的实际宿主仍可获取逻辑焦点")
	}
	if err := q.DispatchEvent(events.PointerEvent{EventType: events.PointerDown}); err == nil {
		t.Fatal("隐藏缓存仍接收指针输入")
	}
}

func TestSharedPopoverTargetClosedReentry(t *testing.T) {
	w, _, newPopup := transientFixture(t)
	p, next := newPopup(nil), newPopup(nil)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	ref := w.Popovers()[0]
	ref.ConnectClosed(func() {
		if err := next.Show(); err != nil {
			t.Fatal(err)
		}
	})
	p.Hide()
	if !next.Visible() || ref.Visible() {
		t.Fatal("目标关闭通知未在完成清理后允许重入")
	}
}

func TestSharedPopoverNestedHostsReuseAndClose(t *testing.T) {
	w, plat, newPopup := transientFixture(t)
	p := newPopup(nil)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	child := NewSharedPopover(p.Widget())
	child.SetWidget(newTestWidget())
	if err := child.Show(); err != nil {
		t.Fatal(err)
	}
	grandchild := NewSharedPopover(child.Widget())
	grandchild.SetWidget(newTestWidget())
	if err := grandchild.Show(); err != nil {
		t.Fatal(err)
	}
	if !p.Visible() || !child.Visible() || !grandchild.Visible() || len(plat.natives) != 3 {
		t.Fatal("父子层未独立显示")
	}
	p.Hide()
	if child.Visible() || grandchild.Visible() {
		t.Fatal("父层隐藏后子层仍显示")
	}
	for _, popup := range []SharedPopover{p, child, grandchild} {
		if err := popup.Show(); err != nil {
			t.Fatal(err)
		}
	}
	if len(plat.natives) != 3 || len(plat.painters) != 3 {
		t.Fatal("重开菜单链重新分配了原生资源")
	}
	child.Destroy()
	if !p.Visible() || grandchild.Visible() {
		t.Fatal("销毁子客户端未隔离父层或未关闭后代")
	}
	w.Destroy()
	for _, native := range plat.natives {
		if !native.destroyed {
			t.Fatal("宿主销毁未释放整条缓存链")
		}
	}
}

func TestSharedPopoverSupersededIsRecognizable(t *testing.T) {
	_, _, newPopup := transientFixture(t)
	a, b, c := newPopup(nil), newPopup(nil), newPopup(nil)
	if err := a.Show(); err != nil {
		t.Fatal(err)
	}
	a.ConnectClosed(func() {
		if err := c.Show(); err != nil {
			t.Fatal(err)
		}
	})
	if err := b.Show(); !errors.Is(err, ErrPopoverSuperseded) || b.Visible() || !c.Visible() {
		t.Fatalf("显示取消未保留较晚操作或不能识别：%v", err)
	}
}

func TestSharedPopoverUnmountCallbackDestroysOwner(t *testing.T) {
	for _, replaceVisible := range []bool{false, true} {
		t.Run(map[bool]string{false: "switch-hidden", true: "replace-visible"}[replaceVisible], func(t *testing.T) {
			w, plat, newPopup := transientFixture(t)
			p := newPopup(nil)
			if err := p.Show(); err != nil {
				t.Fatal(err)
			}
			content := p.Widget()
			content.ConnectUnmount(w.Destroy)
			if replaceVisible {
				p.SetWidget(newTestWidget())
			} else {
				p.Hide()
				q := newPopup(nil)
				if err := q.Show(); err == nil {
					t.Fatal("卸载回调结束 owner 后仍显示成功")
				}
			}
			if w.platformWindow != nil || !plat.natives[0].destroyed || w.shared.retained != nil || w.shared.current != nil {
				t.Fatal("卸载回调结束后遗留窗口或共享宿主")
			}
		})
	}
}

// --- 共享资源、抢占与宿主生命周期 ---

type transientTestPlatform struct {
	*placementPlatform
	painters []*lifecyclePainter
}

func (p *transientTestPlatform) NewPainter(platform.Surface) (graphics.Painter, error) {
	backend := &lifecyclePainter{}
	p.painters = append(p.painters, backend)
	return backend, nil
}

func transientFixture(t *testing.T) (*window, *transientTestPlatform, func(Widget) *sharedPopover) {
	t.Helper()
	base, _, native, app := placementFixture(t, geometry.Rect(0, 0, 1000, 800))
	plat := &transientTestPlatform{placementPlatform: native}
	app.platform = plat
	w := app.windows[0]
	t.Cleanup(w.Destroy)
	return w, plat, func(anchor Widget) *sharedPopover {
		if anchor == nil {
			anchor = base.anchor
		}
		p := NewSharedPopover(anchor).(*sharedPopover)
		p.SetWidget(&popoverMeasureWidget{size: geometry.Size{Width: 100, Height: 40}})
		t.Cleanup(p.Destroy)
		return p
	}
}

func TestTransientPopupRetainsNativeAndPainterAcrossPresenters(t *testing.T) {
	w, plat, makePopup := transientFixture(t)
	var native platform.Popup
	var painter graphics.Painter
	frames := 0
	for range 30 {
		p := makePopup(nil)
		for range 3 {
			if err := p.Show(); err != nil {
				t.Fatal(err)
			}
			if native == nil {
				native, painter = testPopoverPopup(testSharedCore(p)), testSharedCore(p).painter
			}
			if testPopoverPopup(testSharedCore(p)) != native || testSharedCore(p).painter != painter || len(plat.natives) != 1 || len(plat.painters) != 1 {
				t.Fatal("切换或重新打开创建了新的 Popup/Painter")
			}
			frames++ // 每次 Show 现在同步完成首帧，Hide 不应新增绘制或销毁。
			calls := len(plat.painters[0].calls)
			p.Hide()
			if p.Visible() || len(w.Popovers()) != 0 || w.shared.current != nil || plat.natives[0].destroyed || len(plat.painters[0].calls) != calls {
				t.Fatal("关闭未归还宿主或销毁了缓存资源")
			}
		}
		p.Destroy()
	}
	w.Destroy()
	if !plat.natives[0].destroyed || len(plat.painters[0].calls) != frames*4+1 || plat.painters[0].calls[frames*4] != "destroy" {
		t.Fatal("窗口销毁没有恰好释放一次共享资源")
	}
}

func TestTransientPopupOrdinaryAndWindowIsolation(t *testing.T) {
	w, plat, makePopup := transientFixture(t)
	p := makePopup(nil)
	ordinary := NewPopover(p.anchor, nil).(*popover)
	ordinary.SetWidget(newTestWidget())
	t.Cleanup(ordinary.Destroy)
	other := testWindowWithSurface(&window{surfaceBase: surfaceBase{platformWindow: &placementWindow{area: geometry.Rect(0, 0, 1000, 800)}}})
	anchor := newTestWidget()
	other.SetWidget(anchor)
	t.Cleanup(other.Destroy)
	q := makePopup(anchor)
	for _, presenter := range []interface{ Show() error }{ordinary, p, q} {
		if err := presenter.Show(); err != nil {
			t.Fatal(err)
		}
	}
	if len(plat.natives) != 3 || len(plat.painters) != 3 || len(w.Popovers()) != 2 || len(other.Popovers()) != 1 || testPopoverPopup(testSharedCore(p)) == testPopoverPopup(testSharedCore(q)) || testSharedCore(p).painter == testSharedCore(q).painter {
		t.Fatal("普通 Popover 或不同窗口错误共用宿主")
	}
	p.Destroy()
	if !ordinary.Visible() || !q.Visible() || plat.natives[1].destroyed {
		t.Fatal("销毁逻辑 presenter 影响独立浮窗或共享缓存")
	}
}

func TestTransientPopupClosedReentryKeepsLatestPresentation(t *testing.T) {
	for _, reopen := range []bool{false, true} {
		t.Run(map[bool]string{false: "third", true: "same"}[reopen], func(t *testing.T) {
			w, plat, makePopup := transientFixture(t)
			first, second, latest := makePopup(nil), makePopup(nil), makePopup(nil)
			if reopen {
				latest = first
			}
			if err := first.Show(); err != nil {
				t.Fatal(err)
			}
			closedHandle := first.ConnectClosed(func() {
				if len(w.Popovers()) != 0 {
					t.Fatal("Closed 仍观察到旧浮窗")
				}
				if err := latest.Show(); err != nil {
					t.Fatal(err)
				}
			})
			if err := second.Show(); err == nil || second.Visible() || !latest.Visible() || w.shared.current != latest {
				t.Fatal("旧 Show 覆盖了关闭回调打开的新浮窗")
			}
			second.Destroy()
			if !latest.Visible() || len(plat.natives) != 1 || len(plat.painters) != 1 {
				t.Fatal("失败 presenter 的清理干扰了新浮窗")
			}
			// 避免清理测试窗口时再次打开。
			closedHandle.Disconnect()
		})
	}
}

func TestTransientPopupUnmountMigrationAndGeometry(t *testing.T) {
	w, plat, makePopup := transientFixture(t)
	p := makePopup(nil)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	native, painter := testPopoverPopup(testSharedCore(p)), testSharedCore(p).painter
	p.Hide()
	// 不改变原生尺寸、也不再发送 SizeEvent；新 presenter 必须继承实际像素尺寸。
	plat.natives[0].syncSize = false
	q := makePopup(nil)
	if err := q.Show(); err != nil || testSharedCore(q).width != 100 || testSharedCore(q).height != 40 || testSharedCore(q).pixelWidth != 100 || testSharedCore(q).pixelHeight != 40 {
		t.Fatalf("复用未继承实际尺寸：%v DIP=(%g,%g) pixels=(%g,%g)", err, testSharedCore(q).width, testSharedCore(q).height, testSharedCore(q).pixelWidth, testSharedCore(q).pixelHeight)
	}
	anchor := p.anchor
	w.SetWidget(nil)
	if q.Visible() || plat.natives[0].destroyed || w.shared.current != nil {
		t.Fatal("源控件卸载没有归还宿主或销毁了缓存")
	}
	w.SetWidget(anchor)
	if err := p.Show(); err != nil || testPopoverPopup(testSharedCore(p)) != native || testSharedCore(p).painter != painter {
		t.Fatalf("同窗重新挂载没有复用：%v", err)
	}
	other := testWindowWithSurface(&window{surfaceBase: surfaceBase{platformWindow: &placementWindow{area: geometry.Rect(0, 0, 1000, 800)}}})
	t.Cleanup(other.Destroy)
	other.SetWidget(anchor)
	if err := p.Show(); err != nil || testPopoverPopup(testSharedCore(p)) == native || testSharedCore(p).painter == painter || len(plat.natives) != 2 || plat.natives[0].destroyed {
		t.Fatalf("迁窗没有隔离资源：%v", err)
	}
}

func TestTransientPopupRoutesEventsToCurrentContent(t *testing.T) {
	_, plat, makePopup := transientFixture(t)
	first, second := makePopup(nil), makePopup(nil)
	calls := [2][]string{}
	for i, p := range []*sharedPopover{first, second} {
		content := newTestWidget()
		content.AddEventController(newRecordingController("pointer", PhaseTarget, &calls[i], nil))
		p.SetWidget(content)
		if err := p.Show(); err != nil {
			t.Fatal(err)
		}
		content.Arrange(geometry.Rect(0, 0, 100, 100))
	}
	plat.natives[0].handler(events.PointerEvent{EventType: events.PointerDown, Position: geometry.Point{X: 1, Y: 1}, Button: events.PointerButtonLeft})
	if len(calls[0]) != 0 || len(calls[1]) != 1 {
		t.Fatalf("复用后输入误投旧内容：%v", calls)
	}
	first.Destroy()
	if !second.Visible() || testPopoverPopup(testSharedCore(second)) == nil {
		t.Fatal("旧 presenter 销毁影响新内容")
	}
}

func TestTransientPopupDefersOwnerDestroyUntilFrameEnds(t *testing.T) {
	w, plat, makePopup := transientFixture(t)
	p := makePopup(nil)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	calls := len(plat.painters[0].calls)
	plat.painters[0].onBegin = func() {
		w.Destroy()
		if plat.natives[0].destroyed || w.platformWindow == nil || len(plat.painters[0].calls) != calls+1 {
			t.Fatal("活动帧中提前销毁共享资源或 owner")
		}
	}
	testSharedCore(p).paint()
	if !plat.natives[0].destroyed || w.platformWindow != nil || p.Visible() || w.shared.current != nil {
		t.Fatal("帧结束后未完成 owner 与宿主销毁")
	}
}

func TestTransientPopupFallbackOnceAndUnknownFailure(t *testing.T) {
	for _, failure := range []error{platform.ErrUnsupported, platform.ErrUnavailable, errors.New("fatal")} {
		t.Run(failure.Error(), func(t *testing.T) {
			_, plat, makePopup := transientFixture(t)
			plat.transparentErr = failure
			for range 3 {
				p := makePopup(nil)
				p.SetStyleName("popover")
				err := p.Show()
				if errors.Is(failure, platform.ErrUnsupported) || errors.Is(failure, platform.ErrUnavailable) {
					if err != nil || testSharedCore(p).Transparent() || len(plat.options) != 2 || len(plat.painters) != 1 {
						t.Fatalf("没有稳定复用不透明 fallback：%v", err)
					}
				} else if !errors.Is(err, failure) || len(plat.natives) != 0 || len(plat.painters) != 0 {
					t.Fatal("未知故障被忽略或残留资源")
				}
				p.Destroy()
			}
		})
	}
}

func TestTransientPopupTooltipNeverPreemptsMenu(t *testing.T) {
	w, _, a, _, q, plat := tooltipFixture(t)
	tooltipMove(t, w, 40, 40)
	q.advance(tooltipDelay) // 已排队的超时不能覆盖之后打开的菜单。
	menu := NewPopoverMenu(a)
	menu.SetMenu(NewSliceListModel([]*MenuItem{NewMenuItem("action", nil)}))
	if err := menu.ShowAt(geometry.Point{}); err != nil {
		t.Fatal(err)
	}
	for len(q.posts) > 0 {
		q.dispatch(t)
	}
	tooltipAdvance(t, q, 2*time.Second)
	if !menu.Visible() || w.tooltip.target != nil || w.tooltip.popup != nil || len(plat.natives) != 1 || w.shared.current != menu.popover {
		t.Fatal("过期 Tooltip 抢占了菜单")
	}
	menu.Hide()
	tooltipMove(t, w, 300, 200)
	tooltipMove(t, w, 40, 40)
	tooltipAdvance(t, q, tooltipDelay)
	if w.tooltip.popup == nil || len(plat.natives) != 1 {
		t.Fatal("关闭菜单后的 Tooltip 没有复用同一宿主")
	}
	if err := menu.ShowAt(geometry.Point{}); err != nil || w.tooltip.popup != nil || !menu.Visible() || len(plat.natives) != 1 {
		t.Fatalf("菜单没有接管 Tooltip 宿主：%v", err)
	}
}

type transientCreationPlatform struct {
	*transientTestPlatform
	onPainter func()
	failFirst bool
	attempts  int
}

func (p *transientCreationPlatform) NewPainter(surface platform.Surface) (graphics.Painter, error) {
	p.attempts++
	if p.onPainter != nil {
		p.onPainter()
	}
	if p.failFirst && p.attempts == 1 {
		// 模拟已创建 Popup 的 Painter 不支持；销毁该失败 Popup 的终态
		// 不能结束下一次 opaque 创建。真正的 DragSource 终态仍单独转交 app。
		p.natives[0].handler(events.SizeEvent{Width: 999, Height: 999})
		return nil, platform.ErrUnsupported
	}
	return p.transientTestPlatform.NewPainter(surface)
}

func TestTransientPopupPainterFallbackRetainsOnlySuccessfulResources(t *testing.T) {
	w, plat, makePopup := transientFixture(t)
	creation := &transientCreationPlatform{transientTestPlatform: plat, failFirst: true}
	App.(*application).platform = creation
	p := makePopup(nil)
	p.SetStyleName("popover")
	if err := p.Show(); err != nil || testSharedCore(p).Transparent() || len(plat.natives) != 2 || len(plat.painters) != 1 || !plat.natives[0].destroyed {
		t.Fatalf("Painter fallback 没有清理失败候选：%v", err)
	}
	// 失败候选的迟到尺寸和销毁通知不能落到当前 presenter。
	plat.natives[0].handler(events.SizeEvent{Width: 888, Height: 888})
	plat.natives[0].handler(events.DestroyEvent{})
	if !p.Visible() || testSharedCore(p).width != 100 || testSharedCore(p).height != 40 || w.shared.current != p {
		t.Fatal("失败候选的旧回调污染了已选中的共享宿主")
	}
	p.Hide()
	q := makePopup(nil)
	q.SetStyleName("popover")
	if err := q.Show(); err != nil || creation.attempts != 2 || testSharedCore(q).painter != plat.painters[0] {
		t.Fatalf("后续 presenter 再次尝试或创建 Painter：%v", err)
	}
}

func TestTransientPopupOwnerDestroyedDuringCreation(t *testing.T) {
	w, plat, makePopup := transientFixture(t)
	creation := &transientCreationPlatform{transientTestPlatform: plat, onPainter: w.Destroy}
	App.(*application).platform = creation
	p := makePopup(nil)
	if err := p.Show(); err == nil || p.Visible() || testPopoverPopup(testSharedCore(p)) != nil || testSharedCore(p).painter != nil || w.platformWindow != nil {
		t.Fatal("创建回调销毁 owner 后仍成功显示或残留借用资源")
	}
	if len(plat.natives) != 1 || !plat.natives[0].destroyed || len(plat.painters) != 1 || len(plat.painters[0].calls) != 1 || plat.painters[0].calls[0] != "destroy" {
		t.Fatal("取消创建后没有完整释放部分资源")
	}
}

func TestTransientPopupOwnerDestroyedDuringFocusCleanup(t *testing.T) {
	w, plat, makePopup := transientFixture(t)
	p := makePopup(nil)
	content := newTestWidget()
	content.SetFocusable(true)
	p.SetWidget(content)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	p.SetFocusedWidget(content)
	content.ConnectFocused(func(focused bool) {
		if !focused {
			w.Destroy()
			if plat.natives[0].destroyed {
				t.Fatal("归还过程的输入回调提前销毁原生宿主")
			}
		}
	})
	p.Hide()
	if !plat.natives[0].destroyed || w.platformWindow != nil || w.shared.current != nil || p.FocusedWidget() != nil {
		t.Fatal("焦点回调结束后未完成窗口清理")
	}
}

// 只供断言读取当前实际宿主；未取得宿主的轻量对象没有 GUI 运行状态。
func testSharedCore(p SharedPopover) *popover {
	if p := p.(*sharedPopover); p.slot != nil {
		return p.slot.popup
	}
	return &popover{}
}

func TestNestedSharedPopoverCloseCanReplaceParentContent(t *testing.T) {
	_, _, newPopup := transientFixture(t)
	p := newPopup(nil)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	child := NewSharedPopover(p.Widget())
	child.SetWidget(newTestWidget())
	if err := child.Show(); err != nil {
		t.Fatal(err)
	}
	old := p.Widget()
	latest := newTestWidget()
	obsolete := newTestWidget()
	child.ConnectClosed(func() { p.SetWidget(latest) })
	p.SetWidget(obsolete)
	if p.Widget() != latest || latest.Root() == nil || old.Root() != nil || obsolete.Root() != nil {
		t.Fatal("旧内容替换覆盖了关闭回调的新内容")
	}
}

func TestOwnerDestroyReleasesOrdinaryPopoverChildCache(t *testing.T) {
	w, _, makePopup := transientFixture(t)
	p := NewPopover(makePopup(nil).anchor, nil).(*popover)
	p.SetWidget(newTestWidget())
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	child := NewSharedPopover(p.Widget()).(*sharedPopover)
	child.SetWidget(newTestWidget())
	if err := child.Show(); err != nil {
		t.Fatal(err)
	}
	slot := p.shared
	w.Destroy()
	if !slot.closed || !slot.popup.destroyed || child.slot != nil || child.Visible() {
		t.Fatal("原生所有者销毁没有释放普通弹层持有的子缓存")
	}
}

func TestSharedPopoverCapabilityFallbackRetainsTransparencyAndReuse(t *testing.T) {
	for _, stage := range []string{"popup", "painter"} {
		t.Run(stage, func(t *testing.T) {
			w, base, _, plat := overlayFixture(t, 1)
			w.defaultPopoverPresentation = PopoverPresentationNative
			if stage == "popup" {
				plat.failure = platform.ErrUnsupported
			} else {
				plat.painterFailure = platform.ErrUnavailable
			}
			p := NewSharedPopover(base.anchor)
			p.SetStyleName("popover")
			t.Cleanup(p.Destroy)
			p.SetWidget(&overlayPaintWidget{size: geometry.Size{Width: 60, Height: 40}})
			if err := p.Show(); err != nil {
				t.Fatal(err)
			}
			core := testSharedCore(p)
			if core.presentationMode != PopoverPresentationOverlay || !core.Transparent() || plat.requests != 2 {
				t.Fatal("透明、不透明 Native 协商后未保留透明意图降级")
			}
			for _, native := range plat.natives {
				if !native.destroyed {
					t.Fatal("失败候选没有释放")
				}
			}
			p.Hide()
			if err := p.Show(); err != nil || testSharedCore(p) != core || plat.requests != 2 {
				t.Fatal("重开时重复探测 Native 或替换共享槽", err)
			}
		})
	}
}

func TestSharedPopoverUndecoratedClientNeedsAlpha(t *testing.T) {
	w, base, _, plat := overlayFixture(t, 1)
	w.defaultPopoverPresentation = PopoverPresentationNative
	plat.transparentErr = platform.ErrUnsupported
	decorated, plain := NewSharedPopover(base.anchor), NewSharedPopover(base.anchor)
	defer decorated.Destroy()
	defer plain.Destroy()
	decorated.SetStyleName("popover")
	size := geometry.Size{Width: 60, Height: 40}
	decorated.SetWidget(&overlayPaintWidget{size: size})
	plain.SetWidget(&overlayPaintWidget{size: size})
	if err := decorated.Show(); err != nil {
		t.Fatal(err)
	}
	core := testSharedCore(decorated)
	if core.Transparent() || core.presentationMode != PopoverPresentationNative {
		t.Fatal("有外观的客户端应可使用不透明原生回退")
	}
	if err := plain.Show(); err != nil {
		t.Fatal(err)
	}
	if testSharedCore(plain) != core || !core.Transparent() || core.presentationMode != PopoverPresentationOverlay || core.StyleName() != "" || plat.requests != 3 {
		t.Fatalf("无外观客户端继承了旧外壳或不透明呈现：%v %q %d", core.presentationMode, core.StyleName(), plat.requests)
	}
}

func TestSharedPopoverOwnerMoveReentry(t *testing.T) {
	w, _, makePopup := transientFixture(t)
	first, next := makePopup(nil), makePopup(nil)
	moves := 0
	first.ConnectOwnerMove(func() {
		if err := next.Show(); err != nil {
			t.Fatal(err)
		}
	})
	first.ConnectOwnerMove(func() { t.Fatal("旧客户端在关闭后收到移动通知") })
	next.ConnectOwnerMove(func() { moves++ })
	if err := first.Show(); err != nil {
		t.Fatal(err)
	}
	for _, want := range []int{0, 1} {
		if err := w.DispatchEvent(events.WindowMoveEvent{}); err != nil {
			t.Fatal(err)
		}
		if !next.Visible() || moves != want {
			t.Fatal("共享客户端跨显示代次接收了移动通知", moves, want)
		}
	}
	next.Hide()
	if err := w.DispatchEvent(events.WindowMoveEvent{}); err != nil || moves != 1 {
		t.Fatal("已隐藏的客户端仍收到移动通知", err, moves)
	}
}

func TestSharedPopoverInputBelongsToOccurrence(t *testing.T) {
	w, _, makePopup := transientFixture(t)
	first, next := makePopup(nil), makePopup(nil)
	first.SetAutoAdjust(true)
	first.SetPlacement(PopoverPlacementLeft)
	first.SetOffset(geometry.Point{X: 3, Y: 4})
	if err := first.Show(); err != nil {
		t.Fatal(err)
	}
	host := first.slot.popup
	if !host.AutoAdjust() || host.Placement() != PopoverPlacementLeft || host.Offset() != first.Offset() {
		t.Fatal("共享宿主未应用首个客户端配置")
	}
	var pressed int
	first.ConnectOutsidePress(func(e events.PointerEvent) {
		if e.Position != (geometry.Point{X: 88, Y: 85}) {
			t.Fatal("外部按下没有保留 Owner 坐标", e.Position)
		}
		if err := next.Show(); err != nil {
			t.Fatal(err)
		}
	})
	first.ConnectOutsidePress(func(events.PointerEvent) { t.Fatal("已结束的显示仍在发送按下通知") })
	next.ConnectOutsidePress(func(events.PointerEvent) { pressed++ })
	var focus []bool
	next.ConnectOwnerFocus(func(focused bool) { focus = append(focus, focused) })
	send := func(e events.Event) {
		t.Helper()
		if err := w.DispatchEvent(e); err != nil {
			t.Fatal(err)
		}
	}
	send(events.PointerEvent{EventType: events.PointerDown, Position: geometry.Point{X: 88, Y: 85}, PointerType: events.PointerTypeTouch, ID: 3})
	send(events.PointerEvent{EventType: events.PointerUp, Position: geometry.Point{X: 88, Y: 85}, PointerType: events.PointerTypeTouch, ID: 3})
	if !next.Visible() || pressed != 0 || host != next.slot.popup || host.AutoAdjust() || host.Placement() != PopoverPlacementManual || host.Offset() != (geometry.Point{}) {
		t.Fatal("新客户端继承了旧配置或旧事件")
	}
	send(events.FocusEvent{Focused: true})
	send(events.FocusEvent{Focused: false})
	if len(focus) != 2 || !focus[0] || focus[1] || !next.Visible() {
		t.Fatal("焦点信号不应隐式关闭客户端", focus)
	}
	next.Hide()
	send(events.FocusEvent{Focused: true})
	if len(focus) != 2 {
		t.Fatal("隐藏后仍收到焦点信号")
	}
}

func TestSharedPopoverDoesNotReclaimTransferredContent(t *testing.T) {
	_, _, makePopup := transientFixture(t)
	p := makePopup(nil)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	p.Hide()
	w := testWindowWithSurface(&window{})
	defer w.Destroy()
	content := p.Widget()
	w.SetWidget(content)
	if p.Widget() != nil || p.slot.popup.Widget() != nil {
		t.Error("缓存仍持有移出的内容")
	}
	_ = p.Show()
	if w.Widget() != content || content.Root() != w {
		t.Error("重开浮层夺回了窗口内容")
	}
}

func TestSharedPopoverExplicitContentTransfer(t *testing.T) {
	_, _, makePopup := transientFixture(t)
	p := makePopup(nil)
	w := testWindowWithSurface(&window{})
	defer w.Destroy()
	content := newTestWidget()
	content.SetMinSize(geometry.Size{Width: 100, Height: 50})
	w.SetWidget(content)
	p.SetWidget(content)
	if p.Widget() != content || content.Root() != w {
		t.Fatal("显式内容在首次显示之前丢失或提前迁移")
	}
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	if w.Widget() != nil || content.Root() != p.slot.popup || !IsMapped(content) {
		t.Fatal("显示时未移交显式指定的内容")
	}
}
