package widgets

import (
	"slices"
	"testing"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/events"
)

// 页面管理与关闭请求。

func TestTabFormattedTitleSnapshot(t *testing.T) {
	source := `\{format\}页\{bold:签\}`
	page := NewTabPage(source, nil)
	if page.Title() != source || page.Snapshot().Text != "页签" {
		t.Fatal("标签页面语义泄漏格式标记，或修改了源标题")
	}
	view := NewTabView()
	view.AppendPage(page)
	bar := NewTabBar()
	bar.SetView(view)
	if item := bar.items[page]; item == nil || item.Snapshot().Text != "页签" {
		t.Fatal("标签按钮语义泄漏格式标记")
	}
	for _, tc := range []struct{ source, plain string }{
		{`\{format\}\{italic:新标题\}`, "新标题"},
		{`\{format\}`, ""},
		{`\{format\}\{bold:错误`, `\{format\}\{bold:错误`},
	} {
		page.SetTitle(tc.source)
		if page.Title() != tc.source || page.Snapshot().Text != tc.plain || bar.items[page].Snapshot().Text != tc.plain {
			t.Fatal("修改标题没有同步源串、页面语义和标签显示")
		}
	}
}

func TestTabViewSelectionRemovalAndCloseRequest(t *testing.T) {
	v := NewTabView()
	a, b, c := NewTabPage("A", gui.NewLabel("a")), NewTabPage("B", gui.NewLabel("b")), NewTabPage("C", gui.NewLabel("c"))
	var selected []*TabPage
	v.ConnectCurrent(func(page *TabPage) { selected = append(selected, page) })
	v.AppendPage(a)
	v.AppendPage(b)
	v.AppendPage(c)
	if v.Current() != a || !a.Visible() || b.Visible() || c.Visible() {
		t.Fatal("first page must be the sole visible selection")
	}
	v.SetCurrent(b)
	if v.Current() != b || a.Visible() || !b.Visible() || !b.Child().Visible() {
		t.Fatal("selection must hide only the inactive page container")
	}
	requests := 0
	v.ConnectCloseRequest(func(page *TabPage) {
		if page != b {
			t.Fatalf("requested %p, want B", page)
		}
		requests++
	})
	v.RequestClose(b)
	if requests != 0 || v.Current() != b {
		t.Fatal("non-closable page sent a request or changed selection")
	}
	b.SetClosable(true)
	v.RequestClose(b)
	if requests != 1 || len(v.Pages()) != 3 {
		t.Fatal("close request should not remove the page")
	}
	v.RemovePage(b)
	if v.Current() != c || b.Parent() != nil || b.Child() == nil || !b.Visible() {
		t.Fatal("removing current must select right neighbor and detach intact page")
	}
	v.RemovePage(c)
	if v.Current() != a {
		t.Fatal("last page removal should select left neighbor")
	}
	v.RemovePage(a)
	if v.Current() != nil || len(v.Pages()) != 0 {
		t.Fatal("last removal should leave empty view")
	}
	if len(selected) != 5 || selected[0] != a || selected[1] != b || selected[2] != c || selected[3] != a || selected[4] != nil {
		t.Fatalf("unexpected current transitions: %v", selected)
	}
}

func TestTabPageIndicesMapToRelativeSiblingOrder(t *testing.T) {
	v := NewTabView()
	a, b, c, d := NewTabPage("A", nil), NewTabPage("B", nil), NewTabPage("C", nil), NewTabPage("D", nil)
	v.AppendPage(a)
	v.AppendPage(c)
	v.InsertPage(1, b)
	v.InsertPage(0, d)
	check := func(want ...*TabPage) {
		t.Helper()
		if !slices.Equal(v.Pages(), want) {
			t.Fatalf("page order=%v want=%v", v.Pages(), want)
		}
		info := v.Snapshot()
		if string(info.Role) != "tabview" || len(info.Children) != len(want) {
			t.Fatalf("snapshot=%+v", info)
		}
		for i, p := range want {
			child := info.Children[i]
			if string(child.Role) != "tabpanel" || child.Text != p.Title() || child.Selected != (p == a) {
				t.Fatalf("page snapshot=%+v", child)
			}
		}
	}
	check(d, a, b, c)
	v.MovePage(a, 3) // forward target index must account for removal
	check(d, b, c, a)
	v.MovePage(c, 0)
	check(c, d, b, a)
	v.MovePage(d, 2)
	check(c, b, d, a)
	if v.Current() != a {
		t.Fatal("reorder changed selected page")
	}
}

// 关闭回调安全。

func TestTabCloseRequestCallbacksCannotUseRemovedPage(t *testing.T) {
	view := NewTabView()
	page := NewTabPage("page", nil)
	page.SetClosable(true)
	view.AppendPage(page)
	view.ConnectCloseRequest(view.RemovePage)
	later := 0
	view.ConnectCloseRequest(func(*TabPage) { later++ })
	view.RequestClose(page)
	if later != 0 || len(view.Pages()) != 0 {
		t.Fatal("later handler used removed page")
	}
}

// 跨用例文件共享的固定布局与输入派发；不创建原生窗口。

func dragTestBar() (*TabBar, *TabView, []*TabPage) {
	view := NewTabView()
	pages := []*TabPage{NewTabPage("A", nil), NewTabPage("B", nil), NewTabPage("C", nil)}
	for _, page := range pages {
		page.SetClosable(true)
		view.AppendPage(page)
	}
	bar := NewTabBar()
	bar.SetView(view)
	bar.SetReorderable(true)
	// Fixed equal slots isolate input geometry from font/desktop measurement.
	bar.SetTabWidthRange(100, 100)
	bar.Measure(layout.Loose(geometry.Size{Width: 400, Height: 40}))
	bar.Arrange(geometry.Rect(0, 0, 400, 40))
	return bar, view, pages
}

type tabInputHost struct {
	root, focus gui.Widget
}

func (h *tabInputHost) Widget() gui.Widget                 { return h.root }
func (h *tabInputHost) FocusedWidget() gui.Widget          { return h.focus }
func (h *tabInputHost) SetFocusedWidget(w gui.Widget) bool { h.focus = w; return true }

func dispatchTabPointer(t *testing.T, d *gui.EventDispatcher, host *tabInputHost, kind events.EventType, x, y float32) {
	t.Helper()
	buttons := events.PointerButtonLeftDown
	if kind == events.PointerUp {
		buttons = 0
	}
	if err := d.DispatchEvent(host, events.PointerEvent{
		EventType: kind, Position: geometry.Point{X: x, Y: y},
		Button: events.PointerButtonLeft, Buttons: buttons,
	}); err != nil {
		t.Fatal(err)
	}
}

// 通过正常 crossing 路径设置指针事实；不向生产 API 增加测试专用 setter。
func testWidgetHover(t *testing.T, widget gui.Widget, hover bool) {
	t.Helper()
	host := &tabInputHost{root: widget}
	dispatcher := new(gui.EventDispatcher)
	point := widget.Rect().Pos.Add(geometry.Point{X: 1, Y: 1})
	if err := dispatcher.DispatchEvent(host, events.PointerEvent{EventType: events.PointerMove, Position: point}); err != nil {
		t.Fatal(err)
	}
	if !hover {
		if err := dispatcher.DispatchEvent(host, events.PointerEvent{EventType: events.PointerLeave, Position: point}); err != nil {
			t.Fatal(err)
		}
	}
}
