package gui

import (
	"math"
	"strings"
	"testing"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/events"
)

type panelTestWindow struct {
	chromeTestWindow
	shows, hides int
	state        InputPanelState
	queries      int
	errPanel     error
}

func (w *panelTestWindow) ShowInputPanel() error { w.shows++; return nil }
func (w *panelTestWindow) HideInputPanel() error { w.hides++; return nil }
func (w *panelTestWindow) InputPanelState() (InputPanelState, error) {
	w.queries++
	return w.state, w.errPanel
}

func TestInputPanelRequestsAndObservation(t *testing.T) {
	native := &panelTestWindow{state: InputPanelState{Visibility: InputPanelHidden}}
	field := NewTextInput()
	h := contentHost(t, native, field, geometry.Size{Width: 320, Height: 600})
	h.inputMethod = &shortcutIMEProbe{}
	p := h.InputPanel()
	if p != h.InputPanel() || p.Show() != platform.ErrUnavailable || native.shows != 0 {
		t.Fatal("无编辑绑定时不能请求显示面板")
	}
	var changes int
	handle := p.ConnectChanged(func() {
		changes++
		if state, err := p.State(); err != nil || state.Visibility != InputPanelVisible || state.Insets.Bottom != 220 {
			t.Fatalf("通知中的状态错误：%v %v", state, err)
		}
	})
	if !h.SetFocusedWidget(field) || p.Show() != nil || native.shows != 1 {
		t.Fatal("有编辑绑定时应转发显示请求")
	}
	if state, err := p.State(); err != nil || state.Visibility != InputPanelHidden || changes != 0 {
		t.Fatal("请求自行改变了可见性")
	}
	native.state = InputPanelState{Visibility: InputPanelVisible, Insets: geometry.Insets{Bottom: 220}}
	h.layoutDirty = false
	if err := h.DispatchEvent(events.InputPanelEvent{}); err != nil || changes != 1 || !h.layoutDirty {
		t.Fatal("面板变化应通知观察者并请求下一帧布局", err)
	}
	if err := p.Hide(); err != nil || native.hides != 1 || h.FocusedWidget() != field || h.imClient == nil || changes != 1 {
		t.Fatal("隐藏不应改变编辑焦点或合成通知", err)
	}
	handle.Disconnect()
	field.SetReadOnly(true)
	if p.Show() != platform.ErrUnavailable || p.Hide() != nil || native.hides != 2 {
		t.Fatal("只读框不能请求显示，隐藏不依赖编辑绑定")
	}
	if state, err := p.State(); err != nil || state.Visibility != InputPanelVisible {
		t.Fatal("解绑不应丢弃窗口级状态")
	}
	p.ConnectChanged(h.Destroy)
	p.ConnectChanged(func() { t.Fatal("销毁后继续通知") })
	if err := h.DispatchEvent(events.InputPanelEvent{}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.State(); err != platform.ErrUnavailable || p.Show() != platform.ErrUnavailable || p.Hide() != platform.ErrUnavailable {
		t.Fatal("销毁后面板仍可用")
	}
}

func TestInputPanelUnsupported(t *testing.T) {
	h := contentHost(t, &chromeTestWindow{}, newTestWidget(), geometry.Size{Width: 320, Height: 600})
	p := h.InputPanel()
	if _, err := p.State(); err != platform.ErrUnsupported || p.Show() != platform.ErrUnsupported || p.Hide() != platform.ErrUnsupported {
		t.Fatal("没有原生面板能力的窗口应报告不支持")
	}
}

type panelAreaWindow struct {
	panelTestWindow
	area geometry.Rectangle
	err  error
}

func (w *panelAreaWindow) SafeArea() (geometry.Rectangle, error) { return w.area, w.err }

func TestContentBoxInputPanelEdges(t *testing.T) {
	native := &panelAreaWindow{area: geometry.Rect(10, 24, 340, 742)}
	outer, inner, leaf := NewContentBox(), NewContentBox(), newTestWidget()
	outer.SetChild(inner)
	inner.SetChild(leaf)
	h := contentHost(t, native, outer, geometry.Size{Width: 360, Height: 800})
	check := func(want geometry.Rectangle) {
		t.Helper()
		before := native.queries
		mustDispatch(t, h, events.InputPanelEvent{})
		h.layoutFrame(outer)
		if got := leaf.Snapshot().Bounds; got != want || native.queries != before+1 || h.height != 800 {
			t.Fatalf("正文区域 %v，预期 %v，查询次数 %d", got, want, native.queries-before)
		}
	}
	native.state = InputPanelState{Visibility: InputPanelVisible, Insets: geometry.Insets{Left: 4, Top: 32, Right: 20, Bottom: 336}}
	check(geometry.Rect(10, 32, 330, 432))
	outer.SetInsetEdges(InsetNone)
	inner.SetInsetEdges(InsetTop | InsetBottom)
	check(geometry.Rect(0, 32, 360, 432))
	inner.SetInsetEdges(InsetNone)
	check(geometry.Rect(0, 0, 360, 800))
	inner.SetInsetEdges(InsetAll)
	native.err = platform.ErrUnavailable
	check(geometry.Rect(4, 32, 336, 432))
	native.err = nil
	native.errPanel = platform.ErrUnavailable
	check(native.area)
	native.errPanel = nil
	native.state.Insets = geometry.Insets{Bottom: float32(math.NaN())}
	check(native.area)
	native.state.Insets = geometry.Insets{Bottom: 800}
	check(geometry.Rect(10, 24, 340, 0))
	native.state = InputPanelState{Visibility: InputPanelVisible, OccludedRects: []geometry.Rectangle{geometry.Rect(40, 100, 200, 200)}}
	check(native.area)
	native.state = InputPanelState{Visibility: InputPanelHidden}
	check(native.area)
}

func TestInputPanelScrollAndFocus(t *testing.T) {
	setTestApplication(t, &contractTypography{})
	native := &panelTestWindow{}
	root := NewContentBox()
	sv := NewScrollView()
	sv.SetDirection(ScrollVertical)
	form := NewLinearBox(layout.DirectionVertical)
	form.SetCrossAlign(layout.CrossStretch)
	var fields []*TextInput
	for range 12 {
		field := NewTextInput()
		field.SetMinSize(geometry.Size{Height: 50})
		form.AddChild(field)
		fields = append(fields, field)
	}
	sv.SetChild(form)
	root.SetChild(sv)
	h := contentHost(t, native, root, geometry.Size{Width: 320, Height: 400})
	h.inputMethod = &shortcutIMEProbe{}
	h.layoutFrame(root)
	h.SetFocusedWidget(fields[6])
	original := h.imClient
	native.state = InputPanelState{Visibility: InputPanelVisible, Insets: geometry.Insets{Bottom: 200}, OccludedRects: []geometry.Rectangle{geometry.Rect(0, 200, 320, 200)}}
	mustDispatch(t, h, events.InputPanelEvent{})
	if sv.ScrollY() != 0 {
		t.Fatal("不应在分发面板事件时使用旧视口滚动")
	}
	check := func(offset float32) {
		t.Helper()
		h.layoutFrame(root)
		if sv.ScrollY() != offset {
			t.Fatalf("偏移 %g，预期 %g，视口 %v，焦点框 %v", sv.ScrollY(), offset, sv.Rect(), h.FocusedWidget().Snapshot().Bounds)
		}
	}
	check(150)
	h.SetFocusedWidget(fields[9])
	check(300)
	if original.Apply(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "old"}) || fields[9].Text() != "" || native.hides != 0 || native.shows != 0 {
		t.Fatal("切换输入框不应接收旧绑定提交或显隐面板")
	}
	h.SetFocusedWidget(fields[1])
	check(50)
	h.SetFocusedWidget(fields[9])
	sv.SetScrollY(0)
	check(0)
	h.RequestLayout()
	check(0)
	if !h.imClient.Apply(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "x"}) {
		t.Fatal("输入失败")
	}
	check(300)
	native.state = InputPanelState{Visibility: InputPanelHidden}
	mustDispatch(t, h, events.InputPanelEvent{})
	check(200) // 只钳制到新的最大范围，不恢复为零。
	if h.FocusedWidget() != fields[9] || fields[9].Text() != "x" {
		t.Fatal("收起面板改变了编辑状态")
	}
	// 浮动面板不改变视口，实际被遮挡时就近显露。
	sv.SetScrollY(100)
	h.SetFocusedWidget(fields[5])
	native.state = InputPanelState{Visibility: InputPanelVisible, OccludedRects: []geometry.Rectangle{geometry.Rect(0, 180, 200, 100)}}
	mustDispatch(t, h, events.InputPanelEvent{})
	check(120)
	if sv.Rect().Height != 400 {
		t.Fatal("浮动面板不应压缩正文")
	}
}

func TestInputPanelRevealsTextViewCaret(t *testing.T) {
	setTestApplication(t, &contractTypography{})
	native := &panelTestWindow{}
	root, sv, view := NewContentBox(), NewScrollView(), NewTextView()
	sv.SetDirection(ScrollVertical)
	view.SetModel(NewTextModel(strings.Repeat("x\n", 50)))
	sv.SetChild(view)
	root.SetChild(sv)
	h := contentHost(t, native, root, geometry.Size{Width: 320, Height: 400})
	h.inputMethod = &shortcutIMEProbe{}
	h.layoutFrame(root)
	h.SetFocusedWidget(view)
	view.SetSelection(TextSelection{Anchor: 28, Caret: 28})
	h.layoutFrame(root)
	before, ok := h.imClient.CaretRect(28)
	if !ok || before.Y < 200 || before.Y+before.Height > 400 {
		t.Fatalf("初始光标位置错误 %v", before)
	}
	native.state = InputPanelState{Visibility: InputPanelVisible, Insets: geometry.Insets{Bottom: 200}}
	mustDispatch(t, h, events.InputPanelEvent{})
	h.layoutFrame(root)
	after, ok := h.imClient.CaretRect(28)
	if !ok || after.Y < 0 || after.Y+after.Height > 200 || sv.ScrollY() <= 0 {
		t.Fatalf("缩小视口后光标仍被遮挡 %v，偏移 %g", after, sv.ScrollY())
	}
}

func TestInputPanelNestedZoomReveal(t *testing.T) {
	setTestApplication(t, &contractTypography{})
	native := &panelTestWindow{}
	root, zoom, outer, inner := NewContentBox(), NewZoom(), NewScrollView(), NewScrollView()
	zoom.SetScale(2)
	root.SetChild(zoom)
	zoom.SetChild(outer)
	outer.SetDirection(ScrollVertical)
	inner.SetDirection(ScrollVertical)
	inner.SetMinSize(geometry.Size{Width: 140, Height: 100})
	inner.SetMaxSize(geometry.Size{Width: 140, Height: 100})
	page, form := NewFixed(), NewFixed()
	page.SetMinSize(geometry.Size{Height: 400})
	page.AddChild(inner)
	page.SetChildPosition(inner, geometry.Point{Y: 140})
	outer.SetChild(page)
	form.SetMinSize(geometry.Size{Height: 300})
	field := NewTextInput()
	field.SetMaxSize(geometry.Size{Width: 120, Height: 30})
	field.SetMinSize(geometry.Size{Width: 120, Height: 30})
	form.AddChild(field)
	form.SetChildPosition(field, geometry.Point{Y: 60})
	inner.SetChild(form)
	h := contentHost(t, native, root, geometry.Size{Width: 360, Height: 500})
	h.inputMethod = &shortcutIMEProbe{}
	h.layoutFrame(root)
	h.SetFocusedWidget(field)
	native.state = InputPanelState{Visibility: InputPanelVisible, Insets: geometry.Insets{Bottom: 100}, OccludedRects: []geometry.Rectangle{geometry.Rect(0, 400, 360, 100)}}
	mustDispatch(t, h, events.InputPanelEvent{})
	h.layoutFrame(root)
	// 输入框在内层已经完整可见，外层向上移动 30 个局部 DIP 即可贴住面板。
	if outer.ScrollY() != 30 || inner.ScrollY() != 0 || field.Snapshot().Bounds.RightBottom().Y != 400 {
		t.Fatalf("外层 %g 内层 %g 目标 %v", outer.ScrollY(), inner.ScrollY(), field.Snapshot().Bounds)
	}
	form.SetChildPosition(field, geometry.Point{Y: 170})
	native.state.Insets.Bottom = 140
	native.state.OccludedRects = []geometry.Rectangle{geometry.Rect(0, 360, 360, 140)}
	mustDispatch(t, h, events.InputPanelEvent{})
	h.layoutFrame(root)
	if inner.ScrollY() != 100 || outer.ScrollY() != 60 || field.Snapshot().Bounds.RightBottom().Y != 360 {
		t.Fatalf("未按从内到外显露：外层 %g 内层 %g 目标 %v", outer.ScrollY(), inner.ScrollY(), field.Snapshot().Bounds)
	}
}
