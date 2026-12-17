package gui

import (
	"errors"
	"image/color"
	"testing"
	"time"

	"github.com/golang-gui/goui/core/colors"
	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui/textformat"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/typography"
	"github.com/golang-gui/goui/style"
)

// 使用真实 GUI 事件分发及可推进的计时器，不需要窗口系统或 sleep。
func tooltipFixture(t *testing.T) (*window, *testWidget, *testWidget, *testWidget, *timerTestQueue, *placementPlatform) {
	t.Helper()
	q := newTimerTestQueue(t)
	plat := &placementPlatform{syncSize: true}
	app := &application{platform: plat, timers: q.s}
	useTestApplication(t, app)
	w := testWindowWithSurface(&window{surfaceBase: surfaceBase{platformWindow: &placementWindow{area: geometry.Rect(0, 0, 1000, 800)}, focused: true}})
	w.app, w.width, w.height = app, 400, 300
	app.windows = []*window{w}
	root, a, b := newTestWidget(), newTestWidget(), newTestWidget()
	root.AddChild(a)
	root.AddChild(b)
	w.SetWidget(root)
	root.Arrange(geometry.Rect(0, 0, 400, 300))
	a.Arrange(geometry.Rect(20, 20, 100, 40))
	b.Arrange(geometry.Rect(150, 20, 100, 40))
	a.SetTooltip("first")
	b.SetTooltip("second")
	t.Cleanup(w.Destroy)
	return w, root, a, b, q, plat
}

func tooltipMove(t *testing.T, w *window, x, y float32) {
	t.Helper()
	if err := w.DispatchEvent(events.PointerEvent{EventType: events.PointerMove, Position: geometry.Point{X: x, Y: y}}); err != nil {
		t.Fatal(err)
	}
}

func tooltipAdvance(t *testing.T, q *timerTestQueue, delay time.Duration) {
	t.Helper()
	q.advance(delay)
	for len(q.posts) > 0 {
		q.dispatch(t)
	}
}

func TestTooltipTextIsIndependentAndDetached(t *testing.T) {
	w := newTestWidget()
	w.SetName("name")
	w.SetTooltip("help\nsecond line")
	if w.Tooltip() != "help\nsecond line" || w.Snapshot().Tooltip != w.Tooltip() || w.Name() != "name" || len(w.EventControllers()) != 0 {
		t.Fatal("提示改变了名称、语义或创建了控制器")
	}
	w.SetTooltip("")
	if w.Tooltip() != "" || w.Snapshot().Tooltip != "" {
		t.Fatal("空字符串没有移除提示")
	}
}

func TestTooltipFormattedDisplayAndSnapshot(t *testing.T) {
	for _, tc := range []struct {
		source, plain      string
		formatted, invalid bool
	}{
		{`\{format\}\{bold:帮助\}`, "帮助", true, false},
		{`\{format\}先\{warning:保存\{bold:修改\}\}。`, "先保存修改。", true, false},
		{`\{format\}\{unknown:帮助\}`, "帮助", true, false},
		{`\{format\}\{bold:未闭合`, `\{format\}\{bold:未闭合`, false, true},
		{`普通 <>& \{bold:字面值\}`, `普通 <>& \{bold:字面值\}`, false, false},
		{`\{format\}`, "", true, false},
		{textformat.Literal(`\{format\}\{bold:源码\}`), `\{format\}\{bold:源码\}`, true, false},
	} {
		w := newTestWidget()
		w.SetTooltip(tc.source)
		if w.Tooltip() != tc.source || w.Snapshot().Tooltip != tc.plain {
			t.Fatalf("Tooltip 源文/语义错误：%q / %q，期望 %q / %q", w.Tooltip(), w.Snapshot().Tooltip, tc.source, tc.plain)
		}
		content := newTooltipContent(w, tc.source)
		found := 0
		var inspect func(WidgetInfo)
		inspect = func(info WidgetInfo) {
			if info.Role == RoleTooltip || info.Role == RoleLabel {
				found++
				if info.Text != tc.plain {
					t.Fatalf("%s 显示语义=%q，期望=%q", info.Role, info.Text, tc.plain)
				}
				if info.Role == RoleLabel {
					meta, _ := info.Attributes[LabelInfoKey].(LabelInfo)
					if meta.Formatted != tc.formatted || (meta.FormatError != "") != tc.invalid {
						t.Fatal("提示没有沿用 Label 的格式状态/错误回退", tc.source, meta)
					}
				}
			}
			for _, child := range info.Children {
				inspect(child)
			}
		}
		inspect(content.Snapshot())
		if found != 2 {
			t.Fatal("没有验证 Tooltip 和实际 Label 两个节点")
		}
	}
}

func TestTooltipFormatOnlyUpdateAndEmptyDisplay(t *testing.T) {
	w, _, a, _, q, plat := tooltipFixture(t)
	first := `\{format\}\{warning:help\}`
	second := `\{format\}\{bold:help\}`
	a.SetTooltip(first)
	tooltipMove(t, w, 40, 40)
	tooltipAdvance(t, q, tooltipDelay)
	previous := w.tooltip.popup
	if previous == nil || a.Snapshot().Tooltip != "help" {
		t.Fatal("格式提示没有显示或隐藏语义错误")
	}
	a.SetTooltip(second)
	if !previous.destroyed || len(w.Popovers()) != 0 || a.Tooltip() != second || a.Snapshot().Tooltip != "help" {
		t.Fatal("仅格式改变没有使旧提示失效，或改写了源文/纯文本语义")
	}
	tooltipAdvance(t, q, tooltipDelay-time.Millisecond)
	if len(w.Popovers()) != 0 {
		t.Fatal("仅格式更新跳过了等待")
	}
	tooltipAdvance(t, q, time.Millisecond)
	if w.tooltip.popup == nil || w.tooltip.text != second || len(plat.natives) != 1 {
		t.Fatal("格式更新未显示或重建了底层 Popup", len(plat.natives))
	}
	a.SetTooltip(`\{format\}`)
	tooltipAdvance(t, q, tooltipDelay)
	if a.Tooltip() != `\{format\}` || a.Snapshot().Tooltip != "" || len(w.Popovers()) != 0 || w.tooltip.timer.Active() {
		t.Fatal("格式化空文案显示了空提示或丢失了源文")
	}
}

func TestTooltipFormattedRangesUseAnchorStyleScope(t *testing.T) {
	w, root, anchor, _, _, _ := tooltipFixture(t)
	typo := &labelFormatTypography{}
	w.app.typo = typo
	w.app.style = style.Sheet(style.Name("tooltip-text").FontFamily("Wrong Global Family").FontSize(99))
	scope := NewStyleScope()
	scope.SetStyleSheet(style.Sheet(
		style.Name("tooltip-text").FontFamily("Tooltip Family").FontSize(14).ForegroundColor(color.Black),
		style.Name("warning").ForegroundColor(color.RGBA{R: 180, A: 255}),
		style.Name("bold").FontWeight(style.FontWeightBold),
	))
	root.RemoveChild(anchor)
	scope.SetChild(anchor)
	root.AddChild(scope)
	content := newTooltipContent(anchor, `\{format\}Tip \{warning:危险\} \{bold:save\}`).(*StyleScope).Child().(*tooltipContent)
	t.Cleanup(content.label.releaseLayout)
	measureWidget(content.label, layout.Loose(geometry.Size{Width: 200, Height: 100}))
	if len(typo.records) != 1 || len(typo.records[0].fonts) != 2 {
		t.Fatal("提示没有通过 Label 的同一排版对象设置格式范围", typo.records)
	}
	r := typo.records[0]
	if r.fonts[0].start != 4 || r.fonts[0].length != 6 || !colors.Equal(r.ink[0], color.RGBA{R: 180, A: 255}) ||
		r.fonts[1].start != 11 || r.fonts[1].length != 4 || r.fonts[1].font.Weight != typography.FontWeightBold {
		t.Fatal("提示的 UTF-8 范围、颜色或字重没有应用到排版", r.fonts, r.ink)
	}
	for _, run := range r.fonts {
		if run.font.Family != "Tooltip Family" || run.font.Size != 14 {
			t.Fatal("提示格式文字未使用锚点的局部样式", run.font)
		}
	}
}

func TestTooltipDelayJitterSwitchAndCleanup(t *testing.T) {
	w, root, a, b, q, _ := tooltipFixture(t)
	tooltipMove(t, w, 40, 40)
	if w.tooltip.target != a || w.tooltip.timer == nil || len(w.Popovers()) != 0 {
		t.Fatal("悬停没有等待或过早创建浮层")
	}
	tooltipAdvance(t, q, 300*time.Millisecond)
	tooltipMove(t, w, 42, 40)
	tooltipAdvance(t, q, 399*time.Millisecond)
	if len(w.Popovers()) != 0 {
		t.Fatal("初始等待不足 700ms")
	}
	tooltipAdvance(t, q, time.Millisecond)
	if len(w.Popovers()) != 1 || w.tooltip.popup == nil || w.tooltip.popup.Modal() || w.FocusedWidget() != nil {
		t.Fatal("提示没有显示或抢走了焦点／键盘")
	}
	first := w.tooltip.popup
	tooltipMove(t, w, 160, 40)
	tooltipAdvance(t, q, 699*time.Millisecond)
	if len(w.Popovers()) != 0 || !first.destroyed || w.tooltip.target != b {
		t.Fatal("切换目标没有释放旧提示或跳过了等待")
	}
	tooltipAdvance(t, q, time.Millisecond)
	if len(w.Popovers()) != 1 || w.tooltip.text != "second" {
		t.Fatal("切换目标等待 700ms 后没有显示提示")
	}
	tooltipMove(t, w, 300, 200)
	tooltipMove(t, w, 160, 40)
	tooltipAdvance(t, q, 699*time.Millisecond)
	if len(w.Popovers()) != 0 {
		t.Fatal("重进原目标没有完整等待 700ms")
	}
	tooltipAdvance(t, q, time.Millisecond)
	if len(w.Popovers()) != 1 {
		t.Fatal("重进原目标等待 700ms 后没有显示提示")
	}
	root.RemoveChild(b)
	if len(w.Popovers()) != 0 || w.tooltip.target != nil || w.tooltip.timer.Active() {
		t.Fatal("卸载没有清除提示和计时")
	}
}

func TestTooltipMovementAndQueuedCancellation(t *testing.T) {
	w, _, a, _, q, plat := tooltipFixture(t)
	tooltipMove(t, w, 40, 40)
	tooltipAdvance(t, q, 400*time.Millisecond)
	tooltipMove(t, w, 50, 40)
	tooltipAdvance(t, q, 100*time.Millisecond)
	if len(w.Popovers()) != 0 {
		t.Fatal("明显移动没有重新等待")
	}
	q.advance(600 * time.Millisecond) // 通知已投递，尚未在 GUI 线程执行。
	a.SetVisible(false)
	for len(q.posts) > 0 {
		q.dispatch(t)
	}
	if len(w.Popovers()) != 0 || len(plat.created) != 0 || w.tooltip.target != nil {
		t.Fatal("取消后过期的投递仍创建原生提示")
	}
}

// 按钮本身与其 Label 子控件共享同一提示目标，四周留白也必须参与命中。
func TestTooltipButtonPaddingAndContent(t *testing.T) {
	w, _, _, _, q, _ := tooltipFixture(t)
	button := NewButton()
	label := NewLabel("content")
	button.SetChild(label)
	button.SetTooltip("button help")
	w.SetWidget(button)
	button.Arrange(geometry.Rect(20, 20, 180, 60))
	label.Arrange(geometry.Rect(30, 16, 120, 28))
	for _, point := range []geometry.Point{{X: 2, Y: 30}, {X: 178, Y: 30}, {X: 90, Y: 2}, {X: 90, Y: 58}, {X: 90, Y: 30}} {
		tooltipMove(t, w, 300, 200)
		tooltipMove(t, w, 20+point.X, 20+point.Y)
		tooltipAdvance(t, q, 699*time.Millisecond)
		if !button.State().Has(style.Hovered) || w.tooltip.target != button || len(w.Popovers()) != 0 {
			t.Fatalf("位置 %v 没有命中按钮、丢失 Hover 或过早显示提示", point)
		}
		tooltipAdvance(t, q, time.Millisecond)
		p := w.tooltip.popup
		tooltipAdvance(t, q, 2*time.Second)
		if p == nil || w.tooltip.popup != p || !p.Visible() || !button.State().Has(style.Hovered) {
			t.Fatalf("位置 %v 的提示或 Hover 没有保持稳定", point)
		}
	}
}

func TestTooltipDisabledAncestorAndClickPropagation(t *testing.T) {
	w, _, a, _, q, _ := tooltipFixture(t)
	icon := newTestWidget()
	a.AddChild(icon)
	icon.Arrange(geometry.Rect(0, 0, 50, 40))
	a.SetEnabled(false)
	tooltipMove(t, w, 40, 40)
	tooltipAdvance(t, q, tooltipDelay)
	if len(w.Popovers()) != 1 || w.tooltip.target != a || a.Enabled() || icon.Tooltip() != "" {
		t.Fatal("禁用控件或图标没有找到父级说明")
	}
	a.SetEnabled(true)
	clicks := 0
	c := NewClickEventController()
	c.ConnectClicked(func(_ EventContext, _ ClickInfo) {
		clicks++
	})
	a.AddEventController(c)
	for _, kind := range []events.EventType{events.PointerDown, events.PointerUp} {
		if err := w.DispatchEvent(events.PointerEvent{EventType: kind, Position: geometry.Point{X: 80, Y: 40}, Button: events.PointerButtonLeft}); err != nil {
			t.Fatal(err)
		}
	}
	if clicks != 1 || len(w.Popovers()) != 0 {
		t.Fatal("提示关闭吞掉了原控件的点击")
	}
}

func TestTooltipOwnerMove(t *testing.T) {
	for _, shown := range []bool{false, true} {
		w, _, _, _, q, _ := tooltipFixture(t)
		tooltipMove(t, w, 40, 40)
		if shown {
			tooltipAdvance(t, q, tooltipDelay)
			if len(w.Popovers()) != 1 {
				t.Fatal("提示未显示")
			}
		}
		if err := w.DispatchEvent(events.WindowMoveEvent{}); err != nil {
			t.Fatal(err)
		}
		tooltipAdvance(t, q, tooltipDelay)
		if len(w.Popovers()) != 0 || w.tooltip.target != nil {
			t.Fatal("宿主移动没有清理待显示或已显示的提示")
		}
		w.Destroy()
	}
}

func TestTooltipEscapeFocusAndWindowLifetime(t *testing.T) {
	w, _, a, b, q, _ := tooltipFixture(t)
	a.SetFocusable(true)
	b.SetFocusable(true)
	if err := w.DispatchEvent(shortcutPress(events.KeyTab, 0)); err != nil {
		t.Fatal(err)
	}
	tooltipAdvance(t, q, tooltipDelay)
	if w.FocusedWidget() != a || !a.FocusVisible() || len(w.Popovers()) != 1 {
		t.Fatal("Tab 焦点提示没有显示")
	}
	_ = w.DispatchEvent(shortcutPress(events.KeyEscape, 0))
	tooltipAdvance(t, q, time.Second)
	if len(w.Popovers()) != 0 || w.FocusedWidget() != a {
		t.Fatal("Escape 后提示重开或改变了焦点")
	}
	_ = w.DispatchEvent(shortcutPress(events.KeyTab, 0))
	tooltipAdvance(t, q, tooltipDelay)
	if w.FocusedWidget() != b || len(w.Popovers()) != 1 {
		t.Fatal("下一个键盘目标没有显示提示")
	}
	_ = w.DispatchEvent(events.FocusEvent{Focused: false})
	if len(w.Popovers()) != 0 || w.tooltip.timer.Active() {
		t.Fatal("窗口失焦没有清理提示")
	}
	_ = w.DispatchEvent(events.FocusEvent{Focused: true})
	tooltipMove(t, w, 40, 40)
	w.Destroy()
	tooltipAdvance(t, q, time.Second)
	if len(w.Popovers()) != 0 || w.tooltip.target != nil || w.tooltip.timer.Active() {
		t.Fatal("销毁后仍保留任务或提示")
	}
}

func TestTooltipTextScopeAndClipping(t *testing.T) {
	w, root, a, _, q, _ := tooltipFixture(t)
	scope := NewStyleScope()
	scope.SetStyleSheet(style.Sheet(style.Name("tooltip").BackgroundColor(color.RGBA{R: 21, A: 255})))
	root.RemoveChild(a)
	scope.SetChild(a)
	root.AddChild(scope)
	scope.Arrange(geometry.Rect(20, 20, 50, 40))
	a.Arrange(geometry.Rect(-20, 0, 100, 40))
	tooltipMove(t, w, 40, 40)
	tooltipAdvance(t, q, tooltipDelay)
	p := w.tooltip.popup
	if p == nil || w.tooltip.bounds != geometry.Rect(20, 20, 50, 40) {
		t.Fatal("提示没有使用目标的可见区域")
	}
	bg, _ := testSharedCore(p).resolvedStyle().BackgroundColor()
	if bg != (color.RGBA{R: 21, A: 255}) {
		t.Fatal("提示没有使用目标的样式作用域")
	}
	a.SetTooltip("updated")
	if !p.destroyed || len(w.Popovers()) != 0 {
		t.Fatal("文本更新保留了旧浮层")
	}
	tooltipAdvance(t, q, tooltipDelay)
	if w.tooltip.popup == nil || w.tooltip.text != "updated" {
		t.Fatal("更新后的提示没有显示")
	}
	scope.SetVisible(false)
	if len(w.Popovers()) != 0 {
		t.Fatal("隐藏父级没有关闭提示")
	}
}

func TestTooltipReentrantPreparationAndFailedCreation(t *testing.T) {
	t.Run("reentrant", func(t *testing.T) {
		w, _, a, _, q, plat := tooltipFixture(t)
		native := w.platformWindow.(*placementWindow)
		native.onQuery = func() {
			native.onQuery = nil
			a.SetTooltip("")
		}
		tooltipMove(t, w, 40, 40)
		tooltipAdvance(t, q, tooltipDelay)
		if len(w.Popovers()) != 0 || w.tooltip.target != nil || len(plat.created) != 0 {
			t.Fatal("工作区查询回调取消后仍创建了提示")
		}
	})
	t.Run("fatal-creation", func(t *testing.T) {
		w, _, _, _, q, plat := tooltipFixture(t)
		plat.transparentErr = errors.New("不可恢复的创建故障")
		tooltipMove(t, w, 40, 40)
		tooltipAdvance(t, q, tooltipDelay)
		if len(w.Popovers()) != 0 || w.tooltip.target != nil || w.tooltip.timer.Active() || len(plat.options) != 1 {
			t.Fatal("不可恢复的故障未取消等待状态，或错误地重试创建")
		}
	})
	for _, unavailable := range []bool{false, true} {
		t.Run(map[bool]string{false: "opaque-fallback", true: "opaque-unavailable"}[unavailable], func(t *testing.T) {
			w, _, _, _, q, plat := tooltipFixture(t)
			plat.transparentErr = platform.ErrUnsupported
			if unavailable {
				plat.transparentErr = platform.ErrUnavailable
			}
			tooltipMove(t, w, 40, 40)
			tooltipAdvance(t, q, tooltipDelay)
			if len(w.Popovers()) != 1 || testSharedCore(w.tooltip.popup).Transparent() || len(plat.options) != 2 {
				t.Fatal("共享宿主不支持或无法创建 alpha 时没有降级为不透明提示")
			}
		})
	}
}

func TestTooltipInsideModalPopoverUsesOwnerCoordinates(t *testing.T) {
	w, _, a, _, q, _ := tooltipFixture(t)
	parent := NewPopover(a, nil).(*popover)
	t.Cleanup(parent.Destroy)
	content, child := newTestWidget(), newTestWidget()
	content.SetMinSize(geometry.Size{Width: 120, Height: 60})
	content.AddChild(child)
	child.Arrange(geometry.Rect(10, 10, 40, 20))
	child.SetTooltip("inside")
	parent.SetWidget(content)
	parent.SetOffset(geometry.Point{X: 200, Y: 80})
	parent.SetModal(true)

	if err := parent.Show(); err != nil {
		t.Fatal(err)
	}
	settlePlacement(t, parent)
	if err := parent.DispatchEvent(events.PointerEvent{EventType: events.PointerMove, Position: geometry.Point{X: 20, Y: 20}}); err != nil {
		t.Fatal(err)
	}
	tooltipAdvance(t, q, tooltipDelay)
	tip := w.tooltip.popup
	if tip == nil || !tip.Visible() || testSharedCore(tip).owner != w || testSharedCore(tip).placementSnapshot.anchor != geometry.Rect(230, 110, 40, 20) {
		t.Fatalf("嵌套提示没有转换为原生所有者坐标: %v", tip)
	}
	parent.Hide()
	if w.tooltip.target != nil || !tip.destroyed || len(w.Popovers()) != 0 {
		t.Fatal("父浮层关闭后仍保留提示")
	}
}

func TestTooltipFollowsUIZoomAndExcludesDocumentZoom(t *testing.T) {
	w, _, anchor, _, q, _ := tooltipFixture(t)
	outer, document := NewZoom(), NewZoom()
	outer.SetScale(1.25)
	document.SetScale(2)
	document.SetScalePopovers(false)
	outer.SetChild(document)
	document.SetChild(anchor)
	w.SetWidget(outer)
	outer.Arrange(geometry.Rect(10, 20, 300, 150))
	anchor.Arrange(geometry.Rect(0, 0, 80, 20))
	tooltipMove(t, w, 40, 40)
	tooltipAdvance(t, q, tooltipDelay)
	tip := w.tooltip.popup
	if tip == nil || !tip.Visible() {
		t.Fatal("缩放后未显示提示")
	}
	actual := testSharedCore(tip)
	if actual.widgetScale() != 1.25 || actual.placementSnapshot.anchor != geometry.Rect(10, 20, 200, 50) {
		t.Fatal("提示内容倍率与完整锚点几何混淆", actual.widgetScale(), actual.placementSnapshot.anchor)
	}
}

func TestTooltipCloseCallbacksPreserveNewModalTarget(t *testing.T) {
	w, _, a, _, q, _ := tooltipFixture(t)
	tooltipMove(t, w, 40, 40)
	tooltipAdvance(t, q, tooltipDelay)
	outer, replacement := NewPopover(a, nil).(*popover), NewPopover(a, nil).(*popover)
	t.Cleanup(outer.Destroy)
	t.Cleanup(replacement.Destroy)
	w.tooltip.popup.ConnectClosed(func() { w.SetModalTarget(replacement) })
	w.SetModalTarget(outer)
	if w.modalTarget != replacement {
		t.Fatal("关闭提示的回调设置的新模态目标被旧操作覆盖")
	}
	w.SetModalTarget(nil)
	tooltipMove(t, w, 160, 40)
	tooltipAdvance(t, q, tooltipDelay)
	w.tooltip.popup.ConnectClosed(w.Destroy)
	_ = w.DispatchEvent(events.PointerEvent{EventType: events.PointerDown, Position: geometry.Point{X: 160, Y: 40}, Button: events.PointerButtonLeft})
	if !w.destroyed || w.tooltip.target != nil {
		t.Fatal("事件取消提示时销毁窗口后仍继续旧操作")
	}
}

// Windows 创建原生 Popup 时会同步报告初始 Hidden；它不是锚点窗口隐藏。
type tooltipInitialStatePlatform struct{ *placementPlatform }

func (p tooltipInitialStatePlatform) NewPopup(owner platform.Window, size geometry.Size, handler platform.EventHandler, options platform.PopupOptions) (platform.Popup, error) {
	handler(events.StateEvent{State: WindowStateHidden})
	handler(events.FocusEvent{Focused: false})
	return p.placementPlatform.NewPopup(owner, size, handler, options)
}

func TestTooltipCreationIgnoresItsOwnNativeState(t *testing.T) {
	w, _, _, _, q, plat := tooltipFixture(t)
	w.app.platform = tooltipInitialStatePlatform{plat}
	tooltipMove(t, w, 40, 40)
	tooltipAdvance(t, q, tooltipDelay)
	if len(w.Popovers()) != 1 || w.tooltip.popup == nil || !w.tooltip.popup.Visible() || !w.focused {
		t.Fatal("提示表面自己的初始状态取消了锚点会话")
	}
}

func TestTooltipStationaryPointerKeepsKeyboardHelp(t *testing.T) {
	w, _, a, b, q, _ := tooltipFixture(t)
	a.SetFocusable(true)
	tooltipMove(t, w, 160, 40)
	_ = w.DispatchEvent(shortcutPress(events.KeyTab, 0))
	tooltipAdvance(t, q, tooltipDelay)
	if w.tooltip.target != a || !w.tooltip.keyboard || w.tooltip.popup == nil {
		t.Fatal("键盘提示场景没有建立")
	}
	p := w.tooltip.popup
	tooltipMove(t, w, 160, 40) // 原生窗口显示可重新报告没有改变的真实鼠标位置。
	if w.tooltip.popup != p || w.tooltip.target != a || !w.tooltip.keyboard {
		t.Fatal("静止鼠标抢走了键盘提示")
	}
	tooltipMove(t, w, 161, 40)
	if w.tooltip.target != b || w.tooltip.keyboard || !p.destroyed {
		t.Fatal("真实移动没有切换为鼠标提示")
	}
}

func TestTooltipTabOnHoveredButton(t *testing.T) {
	for _, tc := range []struct {
		name    string
		wait    time.Duration
		reverse bool
		dismiss events.Key
	}{
		{"悬停等待中", 300 * time.Millisecond, false, events.KeySpace},
		{"悬停已显示", tooltipDelay, false, events.KeyEnter},
		{"反向导航", tooltipDelay, true, events.KeyEscape},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, _, _, _, q, _ := tooltipFixture(t)
			b := NewButton()
			b.SetChild(NewLabel("content"))
			b.SetTooltip("button help")
			clicks := 0
			b.ConnectClicked(func() { clicks++ })
			w.SetWidget(b)
			b.Arrange(geometry.Rect(20, 20, 180, 60))
			key := func(kind events.EventType, key events.Key, mods events.Modifiers) {
				t.Helper()
				if err := w.DispatchEvent(events.KeyEvent{EventType: kind, Key: key, Modifiers: mods}); err != nil {
					t.Fatal(err)
				}
			}
			tooltipMove(t, w, 110, 50)
			tooltipAdvance(t, q, tc.wait)
			if w.tooltip.target != b || w.tooltip.keyboard || (len(w.Popovers()) == 1) != (tc.wait == tooltipDelay) {
				t.Fatal("未建立预期的鼠标悬停提示")
			}
			var mods events.Modifiers
			if tc.reverse {
				mods = events.ModifierShift
				key(events.KeyDown, events.KeyShift, mods)
			}
			key(events.KeyDown, events.KeyTab, mods)
			key(events.KeyUp, events.KeyTab, mods)
			if tc.reverse {
				key(events.KeyUp, events.KeyShift, 0)
			}
			tooltipAdvance(t, q, 699*time.Millisecond)
			if !b.FocusVisible() || len(w.Popovers()) != 0 {
				t.Fatal("Tab 没有获得可见焦点，或沿用了旧悬停计时")
			}
			tooltipAdvance(t, q, time.Millisecond)
			if !w.tooltip.keyboard || w.tooltip.target != b || len(w.Popovers()) != 1 {
				t.Fatal("Tab 聚焦同一按钮后没有重新显示键盘提示")
			}
			key(events.KeyDown, tc.dismiss, 0)
			key(events.KeyUp, tc.dismiss, 0)
			tooltipMove(t, w, 110, 50)
			tooltipAdvance(t, q, time.Second)
			if len(w.Popovers()) != 0 || !b.FocusVisible() || w.tooltip.timer.Active() {
				t.Fatal("关闭后静止鼠标重新触发了提示或改变了焦点")
			}
			if tc.dismiss == events.KeyEscape && clicks != 0 || tc.dismiss != events.KeyEscape && clicks != 1 {
				t.Fatalf("按键激活次数错误：%d", clicks)
			}
		})
	}
}
