package gui

import (
	"math"
	"strings"
	"testing"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui/textedit"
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

// 窗口持有原生焦点后，编辑器需要可控的光标闪烁计时器。
func panelTestApplication(t *testing.T) {
	t.Helper()
	q := newTimerTestQueue(t)
	q.app.typo = &contractTypography{}
	old := App
	App = q.app
	t.Cleanup(func() { App = old })
}

func panelForm(t *testing.T) (*surface, *panelTestWindow, *ScrollView, []*TextInput) {
	t.Helper()

	panelTestApplication(t)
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
	mustDispatch(t, h, events.FocusEvent{Focused: true})
	h.layoutFrame(root)
	return h, native, sv, fields
}

func TestInputPanelScrollAndFocus(t *testing.T) {
	h, native, sv, fields := panelForm(t)
	root := h.Widget()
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

func TestInputPanelPreservesVisibleCaret(t *testing.T) {
	h, native, sv, fields := panelForm(t)
	h.SetFocusedWidget(fields[5]) // 第六个字段在 [250,300]。
	check := func(state InputPanelState, want float32) {
		t.Helper()
		native.state = state
		mustDispatch(t, h, events.InputPanelEvent{})
		h.layoutFrame(h.Widget())
		if sv.ScrollY() != want {
			t.Fatalf("面板 %v，偏移 %g，预期 %g", state, sv.ScrollY(), want)
		}
	}
	check(InputPanelState{Visibility: InputPanelVisible, Insets: geometry.Insets{Bottom: 80}}, 0)
	check(InputPanelState{Visibility: InputPanelVisible, Insets: geometry.Insets{Bottom: 160}}, 60)
	check(InputPanelState{Visibility: InputPanelVisible, OccludedRects: []geometry.Rectangle{geometry.Rect(0, 300, 200, 90)}}, 60)
	check(InputPanelState{Visibility: InputPanelVisible, OccludedRects: []geometry.Rectangle{geometry.Rect(0, 190, 200, 90)}}, 110)
}

func TestInputPanelRespectsChildrenClip(t *testing.T) {
	for _, tc := range []struct {
		bottom, wantOffset float32
	}{{300, 100}, {299, 100}, {250, 0}} {
		h, native, sv, fields := panelForm(t)
		root := h.Widget().(*ContentBox)
		root.SetChild(nil)
		panel := new(testClipPanel)
		panel.mode = ClipChildren
		panel.clip = geometry.Rect(0, 0, 320, tc.bottom)
		panel.SetLayoutManager(layout.NewFillLayout())
		panel.AddChild(sv)
		root.SetChild(panel)
		h.layoutFrame(root)
		h.SetFocusedWidget(fields[5])
		h.layoutFrame(root)
		// 第六项在 [250,300)。裁掉底部 1 DIP 时插入点仍可见，整行裁出时不应追随。
		native.state = InputPanelState{Visibility: InputPanelVisible, Insets: geometry.Insets{Bottom: 200}}
		mustDispatch(t, h, events.InputPanelEvent{})
		h.layoutFrame(root)
		if sv.ScrollY() != tc.wantOffset || h.FocusedWidget() != fields[5] {
			t.Fatalf("裁剪下缘 %g，滚动 %g，期望 %g 且焦点不变", tc.bottom, sv.ScrollY(), tc.wantOffset)
		}
	}
}

func TestInputPanelRevealsTextViewCaret(t *testing.T) {
	panelTestApplication(t)
	native := &panelTestWindow{}
	root, sv, view := NewContentBox(), NewScrollView(), NewTextView()
	sv.SetDirection(ScrollVertical)
	view.SetModel(NewTextModel(strings.Repeat("x\n", 50)))
	sv.SetChild(view)
	root.SetChild(sv)
	h := contentHost(t, native, root, geometry.Size{Width: 320, Height: 400})
	h.inputMethod = &shortcutIMEProbe{}
	mustDispatch(t, h, events.FocusEvent{Focused: true})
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
	panelTestApplication(t)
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
	mustDispatch(t, h, events.FocusEvent{Focused: true})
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
	// 内层显露触发应用回调时，外层更新的定位优先于同一轮显露。
	inner.SetScrollY(0)
	outer.SetScrollY(0)
	client := new(scrollClientProbe)
	defer inner.BindScroll(layout.DirectionVertical, client).Disconnect()
	client.onSet = func(property string) {
		if property == "value" && client.value > 0 {
			outer.SetScrollY(10)
		}
	}
	if !h.imClient.Apply(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "x"}) {
		t.Fatal("输入失败")
	}
	h.layoutFrame(root)
	if inner.ScrollY() != 100 || outer.ScrollY() != 10 {
		t.Fatalf("内层回调被旧显露覆盖：外层 %g 内层 %g", outer.ScrollY(), inner.ScrollY())
	}
}

func TestInputPanelBrowsing(t *testing.T) {
	// 第十个字段在 [450,500]。先在已打开键盘的表单里聚焦它，再主动滚回顶部。
	for _, tc := range []struct {
		name string
		want float32
	}{
		{"键盘升高", 0}, {"键盘变矮", 0}, {"浮动面板平移", 0}, {"只缩小窗口宽度", 0},
		{"面板恢复", 0}, {"更新文本", 0}, {"相同选区", 0}, {"程序选择", 0}, {"输入法重复选区", 0},
		{"拒绝输入", 0}, {"输入法输入", 300}, {"输入法移动选区", 300}, {"键盘移动光标", 300},
		{"标记现有文本", 0}, {"标记后编辑", 300}, {"预编辑", 300}, {"输入法替换", 300}, {"撤销", 300}, {"重做", 300},
		{"过滤器指定偏移", 30}, {"输入回调指定偏移", 30}, {"输入回调指定区域", 30}, {"切换后指定区域", 30},
		{"零视口后失焦", 0}, {"零视口后切换", 0}, {"切换后窗口失焦", 0}, {"切换后重绑", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, native, sv, fields := panelForm(t)
			frame := func() { h.layoutFrame(h.Widget()) }
			panel := func(height float32) {
				native.state = InputPanelState{Visibility: InputPanelVisible, Insets: geometry.Insets{Bottom: height}}
				mustDispatch(t, h, events.InputPanelEvent{})
			}
			f := fields[9]
			f.SetText("abc")
			panel(200)
			frame()
			h.SetFocusedWidget(f)
			frame()
			if sv.ScrollY() != 300 {
				t.Fatalf("聚焦后偏移错误：%g", sv.ScrollY())
			}
			sv.SetScrollY(0)
			frame()
			if sv.ScrollY() != 0 {
				t.Fatal("未保持浏览位置")
			}
			region := func() { sv.ScrollIntoView(geometry.Rect(0, 30, 1, 200)) }
			commit := func() bool {
				return h.imClient.Apply(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "x"})
			}
			switch tc.name {
			case "键盘升高":
				panel(250)
			case "键盘变矮":
				panel(150)
			case "浮动面板平移":
				native.state = InputPanelState{Visibility: InputPanelVisible, OccludedRects: []geometry.Rectangle{geometry.Rect(10, 20, 50, 50)}}
				mustDispatch(t, h, events.InputPanelEvent{})
				frame()
				sv.SetScrollY(0)
				native.state.OccludedRects[0].X = 110
				mustDispatch(t, h, events.InputPanelEvent{})
			case "只缩小窗口宽度":
				mustDispatch(t, h, events.SizeEvent{Width: 300, Height: 400, PixelWidth: 300, PixelHeight: 400})
			case "面板恢复":
				native.errPanel = platform.ErrUnavailable
				mustDispatch(t, h, events.InputPanelEvent{})
				frame()
				native.errPanel = nil
				panel(200)
			case "更新文本":
				f.SetText("updated")
			case "相同选区":
				f.SetSelection(f.Selection())
			case "程序选择":
				f.SetSelection(TextSelection{Anchor: 1, Caret: 1})
			case "输入法重复选区", "输入法移动选区":
				at := f.Selection().Caret
				if tc.name == "输入法移动选区" {
					at = 1
				}
				if !h.imClient.Apply(platform.InputMethodResult{Kind: platform.InputMethodSelect, Anchor: at, Caret: at}) {
					t.Fatal("选区请求失败")
				}
			case "键盘移动光标":
				mustDispatch(t, h, events.KeyEvent{EventType: events.KeyDown, Key: events.KeyArrowLeft})
			case "标记现有文本", "标记后编辑":
				f.SetSelection(TextSelection{Anchor: 1, Caret: 1})
				if !h.imClient.Apply(platform.InputMethodResult{Kind: platform.InputMethodMark, Start: 0, End: 3}) || mustIMState(t, h.imClient).Caret != 1 {
					t.Fatal("标记原有文字时改变了选区")
				}
				if tc.name == "标记后编辑" {
					h.imClient.Apply(platform.InputMethodResult{Kind: platform.InputMethodPreedit, Text: "abcd", Caret: 4})
				}
			case "预编辑":
				h.imClient.Apply(platform.InputMethodResult{Kind: platform.InputMethodPreedit, Text: "ab", Caret: 2})
			case "拒绝输入":
				f.SetInputFilter(func(textedit.Input) (string, bool) { return "", false })
				if commit() {
					t.Fatal("过滤未生效")
				}
			case "输入法替换":
				if !h.imClient.Apply(platform.InputMethodResult{Kind: platform.InputMethodReplace, Start: 0, End: 1, Text: "A"}) || f.Text() != "Abc" {
					t.Fatal("替换失败")
				}
			case "撤销", "重做":
				if !commit() {
					t.Fatal("输入失败")
				}
				after := f.Text()
				key := func(mod events.Modifiers) {
					frame()
					sv.SetScrollY(0)
					frame()
					mustDispatch(t, h, events.KeyEvent{EventType: events.KeyDown, Key: events.KeyZ, Modifiers: textCommandModifier() | mod})
				}
				key(0)
				if f.Text() != "abc" {
					t.Fatal("撤销失败")
				}
				if tc.name == "重做" {
					key(events.ModifierShift)
					if f.Text() != after {
						t.Fatal("重做失败")
					}
				}
			case "输入法输入", "过滤器指定偏移", "输入回调指定偏移", "输入回调指定区域":
				if tc.name == "过滤器指定偏移" {
					f.SetInputFilter(func(in textedit.Input) (string, bool) {
						sv.SetScrollY(30)
						return in.Text, true
					})
				}
				if tc.name == "输入回调指定偏移" {
					f.ConnectText(func(string) { sv.SetScrollY(30) })
				}
				if tc.name == "输入回调指定区域" {
					f.ConnectText(func(string) { region() })
				}
				if !commit() {
					t.Fatal("输入失败")
				}
			case "切换后指定区域":
				h.SetFocusedWidget(fields[8])
				region()
			case "切换后窗口失焦":
				h.SetFocusedWidget(fields[8])
				mustDispatch(t, h, events.FocusEvent{Focused: false})
			case "切换后重绑":
				h.SetFocusedWidget(fields[8])
				fields[8].SetReadOnly(true)
				fields[8].SetReadOnly(false)
			case "零视口后失焦", "零视口后切换":
				panel(400)
				h.SetFocusedWidget(fields[8])
				frame()
				if tc.name == "零视口后失焦" {
					h.SetFocusedWidget(nil)
				} else {
					h.SetFocusedWidget(fields[1])
				}
				native.state = InputPanelState{Visibility: InputPanelHidden}
				mustDispatch(t, h, events.InputPanelEvent{})
			default:
				t.Fatalf("未处理场景 %q", tc.name)
			}
			frame()
			if sv.ScrollY() != tc.want {
				t.Fatalf("偏移 %g，预期 %g", sv.ScrollY(), tc.want)
			}
		})
	}
}

func TestInputPanelSharedModelKeepsBrowsingPosition(t *testing.T) {
	panelTestApplication(t)
	native := &panelTestWindow{state: InputPanelState{Visibility: InputPanelVisible, Insets: geometry.Insets{Bottom: 200}}}
	root, sv, view := NewContentBox(), NewScrollView(), NewTextView()
	model := NewTextModel(strings.Repeat("x\n", 100))
	view.SetModel(model)
	sv.SetDirection(ScrollVertical)
	sv.SetChild(view)
	root.SetChild(sv)
	h := contentHost(t, native, root, geometry.Size{Width: 320, Height: 400})
	h.inputMethod = &shortcutIMEProbe{}
	mustDispatch(t, h, events.FocusEvent{Focused: true})
	h.layoutFrame(root)
	h.SetFocusedWidget(view)
	view.SetSelection(TextSelection{Anchor: 40, Caret: 40})
	h.layoutFrame(root)
	sv.SetScrollY(0)
	h.layoutFrame(root)
	if err := model.Replace(TextRange{Start: model.Len(), End: model.Len()}, "appended"); err != nil {
		t.Fatal(err)
	}
	h.layoutFrame(root)
	if sv.ScrollY() != 0 || view.Selection().Caret != 40 {
		t.Fatalf("共享文档末尾更新干扰浏览：偏移 %g，选区 %v", sv.ScrollY(), view.Selection())
	}
}

type panelEditor struct {
	WidgetBase
	im             InputMethodContext
	anchor, target geometry.Rectangle
	available      bool
}

func (v *panelEditor) InputMethodContext() InputMethodContext       { return v.im }
func (v *panelEditor) InputPanelAnchor() (geometry.Rectangle, bool) { return v.anchor, v.available }
func (v *panelEditor) InputPanelRevealRect(size geometry.Size) (geometry.Rectangle, bool) {
	return v.target, v.available
}

func TestInputPanelCustomEditor(t *testing.T) {
	panelTestApplication(t)
	native := &panelTestWindow{}
	root, sv := NewContentBox(), NewScrollView()
	sv.SetDirection(ScrollVertical)
	v := &panelEditor{im: NewInputMethodContext(), anchor: geometry.Rect(0, 250, 1, 15), target: geometry.Rect(0, 280, 1, 20), available: true}
	v.SetFocusable(true)
	v.SetMinSize(geometry.Size{Width: 120, Height: 620})
	sv.SetChild(v)
	root.SetChild(sv)
	h := contentHost(t, native, root, geometry.Size{Width: 320, Height: 400})
	h.inputMethod = &shortcutIMEProbe{}
	mustDispatch(t, h, events.FocusEvent{Focused: true})
	h.layoutFrame(root)
	h.SetFocusedWidget(v)
	h.layoutFrame(root)
	native.state = InputPanelState{Visibility: InputPanelVisible, Insets: geometry.Insets{Bottom: 200}}
	mustDispatch(t, h, events.InputPanelEvent{})
	h.layoutFrame(root)
	if got := sv.ScrollY(); got != 100 {
		t.Fatalf("未按局部目标显露：%g", got)
	}
	request := PrepareInputPanelReveal(v)
	sv.SetScrollY(0)
	request()
	h.layoutFrame(root)
	if sv.ScrollY() != 0 {
		t.Fatal("较早的显露覆盖了主动滚动")
	}
	v.available = false
	PrepareInputPanelReveal(v)()
	h.layoutFrame(root)
	if sv.ScrollY() != 0 {
		t.Fatal("无几何时滚动了整个控件")
	}
	v.available = true
	PrepareInputPanelReveal(v)()
	h.layoutFrame(root)
	if sv.ScrollY() != 100 {
		t.Fatal("主动编辑后没有返回插入点", sv.ScrollY())
	}
}
