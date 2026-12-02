package widgets

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"runtime"
	"slices"
	"testing"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/style"
)

// 内存模型、无字体行和正常 EventDispatcher 路径，不依赖桌面。
type treeTestDelegate struct {
	binds, setups int
	unbound       []TreeRow
	view          *TreeView
	bindings      map[*TreeExpander]TreeRow
}

func (d *treeTestDelegate) Setup() gui.Widget {
	d.setups++
	e := NewTreeExpander()
	e.SetChild(splitTestChild(160, 20))
	e.ConnectToggle(func() {
		if row, ok := d.bindings[e]; ok && d.view != nil {
			d.view.SetExpanded(row.ID, !d.view.Expanded(row.ID))
		}
	})
	return e
}
func (d *treeTestDelegate) Bind(row TreeRow, w gui.Widget) {
	d.binds++
	e := w.(*TreeExpander)
	if d.bindings == nil {
		d.bindings = make(map[*TreeExpander]TreeRow)
	}
	d.bindings[e] = row
	e.SetDepth(row.Depth)
	e.SetExpandable(row.Expandable)
	e.SetExpanded(row.Expanded)
	if d.view != nil {
		e.SetIndentation(d.view.Indentation())
	}
}
func (d *treeTestDelegate) Unbind(row TreeRow, w gui.Widget) {
	d.unbound = append(d.unbound, row)
	delete(d.bindings, w.(*TreeExpander))
	w.(*TreeExpander).SetExpandable(false)
}
func treeFixture() (*TreeView, *TreeStore[string]) {
	m := NewTreeStore[string]()
	m.Modify(func(m *TreeStore[string]) {
		m.Append("", "root", "Root")
		m.Append("root", "a", "A")
		m.Append("root", "b", "B")
		m.Append("a", "nested", "Nested")
		m.Append("", "other", "Other")
	})
	v := NewTreeView()
	v.SetModel(m)
	v.SetDelegate(&treeTestDelegate{view: v})
	return v, m
}
func treeLayout(v *TreeView, height, y float32) {
	v.Arrange(geometry.Rect(0, 0, 300, height))
	v.LayoutVisible(geometry.Size{Width: 300, Height: height}, geometry.Point{Y: y})
}
func checkTreeState(t *testing.T, v *TreeView, current string, selected ...string) {
	t.Helper()
	if v.Current() != current || !slices.Equal(v.Selection(), selected) {
		t.Fatalf("current=%q selected=%v, want %q %v", v.Current(), v.Selection(), current, selected)
	}
}
func TestTreeViewStateIsolationCollapseAndRemoval(t *testing.T) {
	v, m := treeFixture()
	other := NewTreeView()
	other.SetModel(m)
	v.SetExpandedIDs([]string{"root", "a"})
	v.SetSelectionMode(SelectionMultiple)
	v.SetCurrent("nested")
	v.SetSelection([]string{"other", "nested", "a", "missing", "a"})
	checkTreeState(t, v, "nested", "a", "nested", "other")
	v.SetExpanded("a", false)
	checkTreeState(t, v, "a", "a", "other")
	v.SetExpanded("root", false)
	checkTreeState(t, v, "root", "root", "other")
	if other.Expanded("root") || other.Current() != "" || len(other.Selection()) != 0 {
		t.Fatal("shared model polluted state")
	}
	v.SetExpanded("root", true)
	v.SetCurrent("b")
	v.SetSelection([]string{"b"})
	m.Remove("b")
	checkTreeState(t, v, "root", "root")
	v.SetCurrent("other")
	v.SetSelection(nil)
	m.Remove("other")
	checkTreeState(t, v, "a")
	v.SetModel(m)
	if v.Expanded("root") {
		t.Fatal("explicit reinstallation retained expansion")
	}
	checkTreeState(t, v, "")
	v.SetModel(NewTreeStore[string]())
	checkTreeState(t, v, "")
}
func TestTreeViewSignalsCommitCopyAndReentrancy(t *testing.T) {
	v, m := treeFixture()
	var order []string
	v.ConnectExpanded(func(id string, expanded bool) {
		order = append(order, "expanded")
		if id == "root" && expanded && len(v.rows) != 4 {
			t.Fatal("not committed before signal")
		}
	})
	v.SetExpanded("root", true)
	v.SetSelectionMode(SelectionMultiple)
	v.ConnectSelection(func(ids []string) {
		order = append(order, "selection")
		if len(ids) > 0 {
			ids[0] = "changed"
		}
	})
	v.ConnectSelection(func(ids []string) {
		if len(ids) > 0 && ids[0] == "changed" {
			t.Fatal("receiver shared slice")
		}
	})
	v.ConnectCurrent(func(string) { order = append(order, "current") })
	v.choose("a", false, false)
	if !slices.Equal(order, []string{"expanded", "selection", "current"}) {
		t.Fatal(order)
	}
	checkTreeState(t, v, "a", "a")
	v.ConnectExpanded(func(id string, expanded bool) {
		if id == "a" && expanded {
			m.Remove("a")
		}
	})
	v.SetExpanded("a", true)
	if v.Expanded("a") || v.current != "root" {
		t.Fatal("reentrant model update lost")
	}
}
func TestTreeViewNavigationSelectionAndDisclosure(t *testing.T) {
	v, _ := treeFixture()
	v.SetExpanded("root", true)
	v.SetSelectionMode(SelectionMultiple)
	treeLayout(v, 180, 0)
	host := &tabInputHost{root: v}
	dispatcher := new(gui.EventDispatcher)
	key := func(k events.Key, mods events.Modifiers) {
		if err := dispatcher.DispatchEvent(host, events.KeyEvent{EventType: events.KeyDown, Key: k, Modifiers: mods}); err != nil {
			t.Fatal(err)
		}
	}
	host.SetFocusedWidget(v)
	key(events.KeyArrowDown, 0)
	checkTreeState(t, v, "root", "root")
	key(events.KeyArrowDown, events.ModifierShift)
	checkTreeState(t, v, "a", "root", "a")
	key(events.KeyArrowDown, events.ModifierShift)
	checkTreeState(t, v, "b", "root", "a", "b")
	key(events.KeyArrowUp, events.ModifierShift)
	checkTreeState(t, v, "a", "root", "a")
	primary, _ := gui.ModPrimary.Resolve()
	key(events.KeyArrowDown, primary)
	checkTreeState(t, v, "b", "root", "a")
	key(events.KeySpace, primary)
	checkTreeState(t, v, "b", "root", "a", "b")
	key(events.KeyA, primary)
	checkTreeState(t, v, "b", "root", "a", "b", "other")
	key(events.KeyArrowLeft, 0)
	checkTreeState(t, v, "root", "root")
	key(events.KeyArrowLeft, 0)
	if v.Expanded("root") {
		t.Fatal("left did not collapse")
	}
	key(events.KeyArrowRight, 0)
	if !v.Expanded("root") {
		t.Fatal("right did not expand")
	}
	treeLayout(v, 180, 0)
	v.SetSelection(nil)
	v.SetCurrent("")
	dispatchTabPointer(t, dispatcher, host, events.PointerDown, 14, 14)
	dispatchTabPointer(t, dispatcher, host, events.PointerUp, 14, 14)
	if v.Expanded("root") || len(v.Selection()) != 0 {
		t.Fatal("expander altered selection or failed")
	}
}

func TestTreeViewBodyActivation(t *testing.T) {
	for _, tc := range []struct {
		name, id       string
		expanded, bare bool
		y              float32
	}{
		{name: "折叠分支", id: "root", y: 14},
		{name: "展开分支", id: "root", expanded: true, y: 14},
		{name: "叶子", id: "other", y: 42},
		{name: "无展开器的自定义行", id: "root", bare: true, y: 14},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v, _ := treeFixture()
			if tc.bare {
				v.SetDelegate(treeContentDelegate{setup: func() gui.Widget { return splitTestChild(160, 20) }})
			}
			v.SetExpanded("root", tc.expanded)
			treeLayout(v, 180, 0)
			var activated []string
			v.ConnectActivate(func(id string) { activated = append(activated, id) })
			d, host := new(gui.EventDispatcher), &tabInputHost{root: v}
			for range 2 {
				dispatchTabPointer(t, d, host, events.PointerDown, 60, tc.y)
				dispatchTabPointer(t, d, host, events.PointerUp, 60, tc.y)
			}
			if !slices.Equal(activated, []string{tc.id}) || v.Expanded("root") != tc.expanded {
				t.Fatalf("行体双击必须只激活一次，不自动展开：activate=%v expanded=%v", activated, v.Expanded("root"))
			}
			checkTreeState(t, v, tc.id, tc.id)
			host.SetFocusedWidget(v)
			if err := d.DispatchEvent(host, events.KeyEvent{EventType: events.KeyDown, Key: events.KeyEnter}); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(activated, []string{tc.id, tc.id}) || v.Expanded("root") != tc.expanded {
				t.Fatalf("Enter 与双击的激活语义不一致：%v", activated)
			}
		})
	}
}

func TestTreeViewNotificationsSurviveViewChanges(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*TreeView)
	}{
		{"展开", func(v *TreeView) { v.SetExpanded("root", true) }},
		{"更换行委托", func(v *TreeView) { v.SetDelegate(&treeTestDelegate{view: v}) }},
		{"刷新", func(v *TreeView) { v.Refresh() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Run("选择和当前项", func(t *testing.T) {
				v, _ := treeFixture()
				treeLayout(v, 180, 0)
				first, second, current := 0, 0, 0
				v.ConnectSelection(func([]string) { first++; tc.change(v) })
				v.ConnectSelection(func(ids []string) {
					second++
					if !slices.Equal(ids, []string{"root"}) {
						t.Fatalf("选择通知错误：%v", ids)
					}
				})
				v.ConnectCurrent(func(id string) {
					current++
					if id != "root" {
						t.Fatalf("当前项通知错误：%q", id)
					}
				})
				d, host := new(gui.EventDispatcher), &tabInputHost{root: v}
				dispatchTabPointer(t, d, host, events.PointerDown, 60, 14)
				dispatchTabPointer(t, d, host, events.PointerUp, 60, 14)
				if first != 1 || second != 1 || current != 1 {
					t.Fatalf("普通视图变化截断通知：first=%d second=%d current=%d", first, second, current)
				}
			})
			t.Run("激活", func(t *testing.T) {
				v, _ := treeFixture()
				v.SetCurrent("root")
				treeLayout(v, 180, 0)
				first, second := 0, 0
				v.ConnectActivate(func(string) { first++; tc.change(v) })
				v.ConnectActivate(func(id string) {
					second++
					if id != "root" {
						t.Fatalf("激活目标错误：%q", id)
					}
				})
				host := &tabInputHost{root: v, focus: v}
				if err := new(gui.EventDispatcher).DispatchEvent(host, events.KeyEvent{EventType: events.KeyDown, Key: events.KeyEnter}); err != nil {
					t.Fatal(err)
				}
				if first != 1 || second != 1 {
					t.Fatalf("普通视图变化截断激活：first=%d second=%d", first, second)
				}
			})
		})
	}
}

func TestTreeViewExpansionNotificationsReenter(t *testing.T) {
	v, _ := treeFixture()
	var expanded []string
	v.ConnectExpanded(func(id string, value bool) {
		if id == "root" && value {
			v.SetExpanded("a", true)
		}
	})
	v.ConnectExpanded(func(id string, value bool) {
		if value {
			expanded = append(expanded, id)
		}
	})
	v.SetExpanded("root", true)
	if !slices.Equal(expanded, []string{"a", "root"}) {
		t.Fatalf("另一分支展开不应截断有效通知：%v", expanded)
	}

	// 同一节点的状态被改回时，后续监听者不能再收到过期的 true。
	v, _ = treeFixture()
	var values []bool
	v.ConnectExpanded(func(id string, value bool) {
		if value {
			v.SetExpanded(id, false)
		}
	})
	v.ConnectExpanded(func(_ string, value bool) { values = append(values, value) })
	v.SetExpanded("root", true)
	if !slices.Equal(values, []bool{false}) {
		t.Fatalf("发送了过期的展开状态：%v", values)
	}
}

func TestTreeViewActivationInvalidatesWithModelOrHost(t *testing.T) {
	for _, change := range []string{"移除节点", "重装模型", "替换为同 ID 模型", "卸载", "卸载后重挂载"} {
		t.Run(change, func(t *testing.T) {
			v, m := treeFixture()
			owner := gui.NewPopover(nil, nil)
			defer owner.Destroy()
			owner.SetWidget(v)
			v.SetCurrent("root")
			treeLayout(v, 180, 0)
			first, second := 0, 0
			v.ConnectActivate(func(string) {
				first++
				switch change {
				case "移除节点":
					m.Remove("root")
				case "重装模型":
					v.SetModel(m)
				case "替换为同 ID 模型":
					next := NewTreeStore[string]()
					next.Append("", "root", "Another root")
					v.SetModel(next)
				case "卸载":
					owner.SetWidget(nil)
				case "卸载后重挂载":
					owner.SetWidget(nil)
					owner.SetWidget(v)
				}
			})
			v.ConnectActivate(func(string) { second++ })
			host := &tabInputHost{root: v, focus: v}
			if err := new(gui.EventDispatcher).DispatchEvent(host, events.KeyEvent{EventType: events.KeyDown, Key: events.KeyEnter}); err != nil {
				t.Fatal(err)
			}
			if first != 1 || second != 0 {
				t.Fatalf("失效的激活继续通知：first=%d second=%d", first, second)
			}
		})
	}
}

func TestTreeViewRowsSnapshotDelegateAndVirtualization(t *testing.T) {
	v, _ := treeFixture()
	v.SetExpandedIDs([]string{"root", "a"})
	treeLayout(v, 180, 0)
	v.SetSelection([]string{"nested"})
	v.SetCurrent("nested")
	info := v.Snapshot()
	if info.Role != RoleTree || info.ItemCount != 5 || len(info.Children) != 5 {
		t.Fatalf("tree snapshot %+v", info)
	}
	nested := info.Children[2]
	hierarchy, ok := nested.Attributes[HierarchyInfoKey].(HierarchyInfo)
	if nested.Role != RoleTreeItem || !ok || hierarchy.NodeID != "nested" || hierarchy.Level != 3 || !nested.Selected || !hierarchy.Current || nested.Focused {
		t.Fatal("hierarchy/current/focus incorrect")
	}
	if info.Children[0].Children[0].Children[0].Role != gui.RoleButton || info.Children[0].Children[0].Children[0].Name != "折叠" {
		t.Fatal("disclosure semantics")
	}
	old := v.Delegate().(*treeTestDelegate)
	newer := new(treeTestDelegate)
	v.SetDelegate(newer)
	if len(old.unbound) != 5 || len(newer.unbound) != 0 {
		t.Fatal("new delegate unbound old content")
	}
	m := NewTreeStore[int]()
	m.Modify(func(m *TreeStore[int]) {
		for i := 0; i < 10000; i++ {
			m.Append("", fmt.Sprint(i), i)
		}
	})
	v.SetModel(m)
	treeLayout(v, 140, 0)
	if len(v.realized) != 5 || newer.setups != 5 {
		t.Fatal("virtualization created all nodes")
	}
	treeLayout(v, 140, 28000)
	if len(v.realized) > 6 || newer.setups > 6 {
		t.Fatalf("jump grew widget pool: %d/%d", len(v.realized), newer.setups)
	}
	if hierarchy, ok := v.Snapshot().Children[0].Attributes[HierarchyInfoKey].(HierarchyInfo); !ok || hierarchy.NodeID != "1000" {
		t.Fatalf("scrolled range/order: %+v", hierarchy)
	}
}

func TestTreeViewSnapshotAttributesIsolation(t *testing.T) {
	v, _ := treeFixture()
	defer v.SetModel(nil)
	v.SetExpandedIDs([]string{"root", "a"})
	v.SetSelection([]string{"nested"})
	v.SetCurrent("nested")
	treeLayout(v, 180, 0)
	old := v.Snapshot()
	root := old.Children[0].Attributes[HierarchyInfoKey].(HierarchyInfo)
	nested := old.Children[2].Attributes[HierarchyInfoKey].(HierarchyInfo)
	v.SetSelection(nil)
	v.SetCurrent("root")
	v.SetExpanded("root", false)
	treeLayout(v, 180, 0)
	now := v.Snapshot()
	if got := now.Children[0].Attributes[HierarchyInfoKey].(HierarchyInfo); got.Expanded || !got.Current {
		t.Fatalf("new hierarchy did not capture changed state: %+v", got)
	}
	now.Children[0].SetAttribute(HierarchyInfoKey, HierarchyInfo{})
	if old.Children[0].Attributes[HierarchyInfoKey].(HierarchyInfo) != root || !root.Expanded || old.Children[2].Attributes[HierarchyInfoKey].(HierarchyInfo) != nested || !nested.Current || !old.Children[2].Selected {
		t.Fatal("previous tree snapshot shares mutable state with a later snapshot")
	}
	data, err := json.Marshal(old.Children[2])
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	if _, legacy := fields["hierarchy"]; legacy {
		t.Fatal("snapshot still emits the retired hierarchy field")
	}
	var attributes map[string]json.RawMessage
	if err := json.Unmarshal(fields["attributes"], &attributes); err != nil {
		t.Fatal(err)
	}
	var decoded HierarchyInfo
	if err := json.Unmarshal(attributes[HierarchyInfoKey], &decoded); err != nil {
		t.Fatal(err)
	}
	want := HierarchyInfo{NodeID: "nested", ParentID: "a", Level: 3, PositionInSet: 1, SetSize: 1, Current: true}
	if decoded != want {
		t.Fatalf("JSON changed the hierarchy schema: got %+v want %+v", decoded, want)
	}
}

type lazyTreeModel struct {
	*TreeStore[string]
	requests []string
	queried  []string
}

func (m *lazyTreeModel) Children(id string) []string {
	m.queried = append(m.queried, id)
	return m.TreeStore.Children(id)
}
func (m *lazyTreeModel) CanRequestChildren(id string) bool {
	return id == "lazy" && len(m.TreeStore.Children(id)) == 0
}
func (m *lazyTreeModel) RequestChildren(id string) {
	m.requests = append(m.requests, id)
	if len(m.Children(id)) == 0 {
		m.Append(id, id+"/child", "loaded")
	}
}
func TestTreeViewLazyLoadMountCyclesAndCollapsedQueries(t *testing.T) {
	app := newPagingTestApp(t)
	m := &lazyTreeModel{TreeStore: NewTreeStore[string]()}
	m.Append("", "lazy", "Lazy")
	m.SetExpandable("lazy", true)
	v := NewTreeView()
	v.SetModel(m)
	v.SetDelegate(&treeTestDelegate{view: v})
	v.SetExpanded("lazy", true)
	treeLayout(v, 100, 0)
	if len(m.requests) != 0 {
		t.Fatal("未挂载的树启动了加载")
	}
	host := newProgressTestHost()
	host.AddChild(host, v)
	treeLayout(v, 100, 0)
	if len(m.requests) != 0 {
		t.Fatal("加载应在布局完成后调度")
	}
	app.dispatch()
	if !slices.Equal(m.requests, []string{"lazy"}) || len(v.rows) != 2 {
		t.Fatal("初始受控展开没有加载子项")
	}
	treeLayout(v, 100, 0)
	app.dispatch()
	m.Set("lazy", "updated")
	treeLayout(v, 100, 0)
	app.dispatch()
	if len(m.requests) != 1 {
		t.Fatal("布局或普通刷新重复加载已完成分支")
	}
	v.SetExpanded("lazy", false)
	m.queried = nil
	m.Set("lazy", "changed")
	if !slices.Equal(m.queried, []string{""}) {
		t.Fatalf("折叠分支仍被查询：%v", m.queried)
	}
	v.SetExpanded("lazy", true)
	treeLayout(v, 100, 0)
	app.dispatch()
	if len(m.requests) != 1 {
		t.Fatal("再次展开忽略了模型的完成状态")
	}
	host.RemoveChild(v)
	m.Remove("lazy/child")
	host.AddChild(host, v)
	treeLayout(v, 100, 0)
	app.dispatch()
	if len(m.requests) != 2 {
		t.Fatal("重新挂载没有评估新数据")
	}
	host.RemoveChild(v)
}

type treeContentDelegate struct{ setup func() gui.Widget }

func (d treeContentDelegate) Setup() gui.Widget        { return d.setup() }
func (treeContentDelegate) Bind(TreeRow, gui.Widget)   {}
func (treeContentDelegate) Unbind(TreeRow, gui.Widget) {}

func TestTreeViewInteractiveContentAndDragCompetition(t *testing.T) {
	for _, dragging := range []bool{false, true} {
		t.Run(fmt.Sprint(dragging), func(t *testing.T) {
			v, _ := treeFixture()
			clicks, drags, selections, activations := 0, 0, 0, 0
			v.SetDelegate(treeContentDelegate{setup: func() gui.Widget {
				if dragging {
					w := splitTestChild(100, 20)
					controller := gui.NewDragEventController()
					controller.ConnectBegin(func(_ gui.EventContext, _ gui.DragInfo) {
						drags++
					})
					w.AddEventController(controller)
					return w
				}
				button := gui.NewButton()
				button.SetChild(splitTestChild(100, 20))
				button.ConnectClicked(func() { clicks++ })
				return button
			}})
			v.ConnectSelection(func([]string) { selections++ })
			v.ConnectActivate(func(string) { activations++ })
			treeLayout(v, 150, 0)
			host, dispatcher := &tabInputHost{root: v}, new(gui.EventDispatcher)
			// Row content starts after the 24 DIP disclosure/padding prefix.
			dispatchTabPointer(t, dispatcher, host, events.PointerDown, 60, 16)
			if dragging {
				dispatchTabPointer(t, dispatcher, host, events.PointerMove, 90, 16)
			}
			dispatchTabPointer(t, dispatcher, host, events.PointerUp, 90, 16)
			if selections != 0 || activations != 0 || v.Current() != "" {
				t.Fatal("content interaction leaked into row selection/activation")
			}
			if dragging && drags != 1 || !dragging && clicks != 1 {
				t.Fatalf("clicks=%d drags=%d", clicks, drags)
			}
		})
	}
}

func TestTreeViewRevealCompletesAndPreservesHorizontalOffset(t *testing.T) {
	v := NewTreeView()
	m := NewTreeStore[int]()
	m.Modify(func(m *TreeStore[int]) {
		for i := 0; i < 100; i++ {
			m.Append("", fmt.Sprint(i), i)
		}
	})
	v.SetModel(m)
	// 23.5 content height + 8 padding = 31.5 DIP: final content has a
	// fractional bottom edge while ScrollView floors its maximum offset.
	v.SetDelegate(treeContentDelegate{setup: func() gui.Widget { return splitTestChild(500, 23.5) }})
	scroll := gui.NewScrollView()
	scroll.SetChild(v)
	arrange := func() {
		scroll.Measure(layout.Tight(geometry.Size{Width: 200, Height: 100}))
		scroll.Arrange(geometry.Rect(0, 0, 200, 100))
	}
	arrange()
	scroll.SetScrollX(60)
	v.Reveal("99")
	for i := 0; i < 20 && v.revealID != ""; i++ {
		arrange()
	}
	if v.revealID != "" || v.realized["99"] == nil || scroll.ScrollX() != 60 {
		t.Fatalf("target=%q realized=%v x=%g", v.revealID, v.realized["99"] != nil, scroll.ScrollX())
	}
	scroll.SetScrollY(0)
	arrange()
	v.SetSelection([]string{"0"})
	arrange()
	if scroll.ScrollY() != 0 {
		t.Fatal("completed reveal stole scroll on a subsequent state change")
	}
}

func TestTreeViewHostDestructionStopsStaleReceivers(t *testing.T) {
	v, _ := treeFixture()
	owner := gui.NewPopover(nil, nil)
	owner.SetWidget(v)
	called := 0
	v.ConnectSelection(func([]string) { owner.Destroy() })
	v.ConnectSelection(func([]string) { called++ })
	v.ConnectCurrent(func(string) { called++ })
	v.choose("root", false, false)
	// A lazy Popover releases and unmounts content, but does not perform the
	// final Widget destruction owned by a Window. Unmount must invalidate the
	// notification version just as final destruction does.
	if v.Root() != nil || called != 0 {
		t.Fatal("unmounted tree dispatched stale notifications")
	}
}

type nonComparableTreeModel struct {
	*TreeStore[int]
	marker []int
}

func TestTreeViewNonComparableModelNotifications(t *testing.T) {
	m := NewTreeStore[int]()
	m.Append("", "a", 1)
	v := NewTreeView()
	v.SetModel(nonComparableTreeModel{TreeStore: m})
	m.Append("", "b", 2)
	if v.Snapshot().ItemCount != 2 {
		t.Fatal("non-comparable model subscription ignored notifications")
	}
}

type treeInstallModel struct {
	*TreeStore[int]
	connections, deliveries int
}

func (m *treeInstallModel) ConnectItems(fn func()) signal.Handle {
	m.connections++
	return m.TreeStore.ConnectItems(func() { m.deliveries++; fn() })
}

func TestTreeViewExplicitModelAndDelegateReinstallation(t *testing.T) {
	m := &treeInstallModel{TreeStore: NewTreeStore[int]()}
	m.Append("", "root", 0)
	m.Append("root", "child", 1)
	v, d := NewTreeView(), new(treeTestDelegate)
	v.SetModel(m)
	v.SetDelegate(d)
	v.SetExpanded("root", true)
	v.SetSelection([]string{"child"})
	v.SetCurrent("child")
	treeLayout(v, 100, 0)
	before := d.setups
	v.SetDelegate(d)
	checkTreeState(t, v, "child", "child")
	if !v.Expanded("root") || len(d.unbound) != 2 {
		t.Fatal("delegate reinstall lost state or retained bindings")
	}
	treeLayout(v, 100, 0)
	if d.setups != before+2 {
		t.Fatal("same delegate kept its old row shells")
	}
	selections, currents := 0, 0
	v.ConnectSelection(func([]string) { selections++ })
	v.ConnectCurrent(func(string) { currents++ })
	v.Reveal("child")
	v.SetModel(m)
	checkTreeState(t, v, "")
	if v.Expanded("root") || v.revealID != "" || m.connections != 2 || selections != 1 || currents != 1 {
		t.Fatal("same model did not fully reinstall and report actual state changes")
	}
	v.SetModel(m)
	if m.connections != 3 || selections != 1 || currents != 1 {
		t.Fatal("empty state emitted false changes or failed to reconnect")
	}
	m.Set("root", 2)
	if m.deliveries != 1 {
		t.Fatal("old subscription still receives items")
	}
	v.SetModel(nil)
	m.Set("root", 3)
	if m.deliveries != 1 {
		t.Fatal("cleared model retained a subscription")
	}
}

type treeValueModel struct {
	*treeInstallModel
	payload any
}
type treeValueDelegate struct {
	*treeTestDelegate
	payload any
}

func TestTreeViewInstallsInterfaceValuesWithoutComparing(t *testing.T) {
	for _, payload := range []any{[]int{1}, map[string]int{"x": 1}, func() {}} {
		m := treeValueModel{&treeInstallModel{TreeStore: NewTreeStore[int]()}, payload}
		m.Append("", "root", 0)
		d := treeValueDelegate{new(treeTestDelegate), payload}
		v := NewTreeView()
		v.SetModel(m)
		v.SetDelegate(d)
		treeLayout(v, 100, 0)
		v.SetModel(m)
		v.SetDelegate(d)
		if m.connections != 2 || len(d.unbound) != 1 {
			t.Fatal("value reinstallation was skipped")
		}
		v.SetModel(nil)
	}
}

func TestTreeViewUnmountReleasesLastBindings(t *testing.T) {
	v, _ := treeFixture()
	v.SetExpanded("root", true)
	owner := gui.NewPopover(nil, nil)
	owner.SetWidget(v)
	treeLayout(v, 180, 0)
	d := v.Delegate().(*treeTestDelegate)
	v.SetSelection([]string{"a"})
	treeLayout(v, 180, 0) // rebind state before checking the Unbind snapshot
	owner.SetWidget(nil)
	if len(d.unbound) != 4 || len(v.realized) != 0 {
		t.Fatal("unmount retained row bindings")
	}
	selected := slices.IndexFunc(d.unbound, func(row TreeRow) bool { return row.ID == "a" })
	if selected < 0 || !d.unbound[selected].Selected {
		t.Fatal("unbind did not receive the last binding snapshot")
	}
	owner.SetWidget(v)
	treeLayout(v, 180, 0)
	if len(v.realized) != 4 || len(d.unbound) != 4 {
		t.Fatal("remount did not bind clean rows or unbound twice")
	}
	owner.Destroy()
	if len(d.unbound) != 8 {
		t.Fatal("second host release lost row cleanup")
	}
}

func TestTreeViewStableIDsSurviveRenameReorderAndReparent(t *testing.T) {
	v, m := treeFixture()
	m.SetExpandable("other", true)
	v.SetExpandedIDs([]string{"root", "a", "other"})
	v.SetCurrent("nested")
	v.SetSelection([]string{"nested"})
	m.Modify(func(m *TreeStore[string]) {
		m.Set("nested", "renamed")
		// A custom model may sort or reparent; TreeStore's private records let
		// this package test express that atomic model notification without
		// adding production mutation APIs solely for the test.
		m.nodes["a"].children = nil
		m.nodes["other"].children = []string{"nested"}
		m.nodes["nested"].parent = "other"
		slices.Reverse(m.roots)
		m.notify()
	})
	checkTreeState(t, v, "nested", "nested")
	treeLayout(v, 180, 0)
	rows := v.Snapshot().Children
	parent, parentOK := rows[0].Attributes[HierarchyInfoKey].(HierarchyInfo)
	child, childOK := rows[1].Attributes[HierarchyInfoKey].(HierarchyInfo)
	if !parentOK || !childOK || parent.NodeID != "other" || child.NodeID != "nested" || child.ParentID != "other" || child.Level != 2 {
		t.Fatal("stable identity lost hierarchy or visible order")
	}
}

// 仅第一行很宽；它滚出视口后，选择、当前项或 Refresh 不能丢失水平范围。
type treeWidthDelegate struct {
	treeTestDelegate
	model *TreeStore[float32]
}

func (d *treeWidthDelegate) Bind(row TreeRow, w gui.Widget) {
	d.treeTestDelegate.Bind(row, w)
	w.(*TreeExpander).Child().SetMinSize(geometry.Size{Width: d.model.Item(row.ID), Height: 20})
}

func TestTreeViewStateRefreshRetainsMeasurementsAndBindings(t *testing.T) {
	m := NewTreeStore[float32]()
	m.Modify(func(m *TreeStore[float32]) {
		for i := 0; i < 200; i++ {
			width := float32(80)
			if i == 0 {
				width = 1000
			}
			m.Append("", fmt.Sprint(i), width)
		}
	})
	v, d := NewTreeView(), &treeWidthDelegate{model: m}
	v.SetModel(m)
	v.SetDelegate(d)
	s := gui.NewScrollView()
	s.SetChild(v)
	arrange := func() {
		for i := 0; i < 3; i++ {
			s.Measure(layout.Tight(geometry.Size{Width: 200, Height: 100}))
			s.Arrange(geometry.Rect(0, 0, 200, 100))
		}
	}
	arrange()
	s.SetScrollX(80)
	s.SetScrollY(280)
	arrange()
	row, before := v.realized["10"], d.binds
	if row == nil {
		t.Fatal("test row is not realized")
	}
	v.SetSelection([]string{"10"})
	arrange()
	// 10的Selected及11的PreviousSelected改变；9离屏，不为邻接信息额外实现它。
	if d.binds-before != 2 || v.realized["10"] != row || !v.realized["11"].bound.PreviousSelected || s.ScrollX() != 80 {
		t.Fatalf("selection rebuilt rows or lost width: binds=%d x=%g", d.binds-before, s.ScrollX())
	}
	before = d.binds
	v.SetCurrent("10")
	arrange()
	if d.binds-before != 1 || s.ScrollX() != 80 {
		t.Fatal("current change rebuilt unrelated bindings or lost width")
	}
	setups, unbound := d.setups, len(d.unbound)
	m.Set("10", 90)
	arrange()
	if d.setups != setups || len(d.unbound) != unbound || v.realized["10"] != row || row.content.(*TreeExpander).Child().MinSize().Width != 90 {
		t.Fatal("data-only refresh replaced shells/bindings or kept stale content")
	}
	v.Refresh()
	arrange()
	if s.ScrollX() != 80 {
		t.Fatal("explicit refresh discarded an offscreen width estimate")
	}
	// 结构变更必须解绑旧 ID，但不应再创建同规模视口的行壳。
	m.Append("", "new", 80)
	arrange()
	if d.setups != setups || len(d.unbound) == unbound {
		t.Fatal("structural reload did not reuse unbound shells")
	}
}

func TestTreeViewNotificationsSeparateCurrentAndSelection(t *testing.T) {
	v, _ := treeFixture()
	var selections [][]string
	var currents []string
	v.ConnectSelection(func([]string) { v.SetCurrent("other") })
	v.ConnectSelection(func(ids []string) { selections = append(selections, ids) })
	v.ConnectCurrent(func(id string) { currents = append(currents, id) })
	v.choose("root", false, false)
	if len(selections) != 1 || !slices.Equal(selections[0], []string{"root"}) || !slices.Equal(currents, []string{"other"}) {
		t.Fatalf("unrelated notification suppressed or stale current delivered: %v %v", selections, currents)
	}
	// 同一种状态在回调里改变时，后续监听者只收到最新状态。
	v, _ = treeFixture()
	selections = nil
	v.ConnectSelection(func(ids []string) {
		if slices.Equal(ids, []string{"root"}) {
			v.SetSelection([]string{"other"})
		}
	})
	v.ConnectSelection(func(ids []string) { selections = append(selections, ids) })
	v.SetSelection([]string{"root"})
	if len(selections) != 1 || !slices.Equal(selections[0], []string{"other"}) {
		t.Fatalf("stale selection delivered: %v", selections)
	}
}

func TestTreeViewModelReentryInvalidatesPendingNotifications(t *testing.T) {
	v, m := treeFixture()
	v.SetExpanded("root", true)
	v.SetCurrent("a")
	v.SetSelection([]string{"a"})
	var selections [][]string
	v.ConnectSelection(func(ids []string) {
		if slices.Equal(ids, []string{"root"}) {
			m.Remove("root")
		}
	})
	v.ConnectSelection(func(ids []string) {
		for _, id := range ids {
			if _, exists := m.Parent(id); !exists {
				t.Fatalf("notification contains deleted node %q", id)
			}
		}
		selections = append(selections, ids)
	})
	m.Remove("a")
	checkTreeState(t, v, "other", "other")
	if len(selections) != 1 || !slices.Equal(selections[0], []string{"other"}) {
		t.Fatalf("final state not delivered: %v", selections)
	}
}

type treeRightClickController struct {
	gui.EventControllerBase
	calls   *int
	consume bool
}

func (c *treeRightClickController) HandleEvent(ctx gui.EventContext) {
	if e, ok := ctx.Event().(events.PointerEvent); ok && e.EventType == events.PointerDown && e.Button == events.PointerButtonRight {
		*c.calls++
		if c.consume {
			ctx.StopPropagation()
		}
	}
}

func TestTreeViewContextMenuBubblesAfterContent(t *testing.T) {
	for _, consume := range []bool{false, true} {
		t.Run(fmt.Sprint(consume), func(t *testing.T) {
			v, _ := treeFixture()
			childCalls, queries := 0, 0
			v.SetDelegate(treeContentDelegate{setup: func() gui.Widget {
				w := splitTestChild(100, 20)
				w.AddEventController(&treeRightClickController{
					EventControllerBase: gui.NewEventControllerBase(gui.PhaseTarget), calls: &childCalls, consume: consume,
				})
				return w
			}})
			v.ConnectContextMenu(func(id string, _ *gui.MenuModel) {
				queries++
				if childCalls != 1 || id != "root" {
					t.Fatal("tree queried before child or targeted the wrong row")
				}
			})
			treeLayout(v, 100, 0)
			dispatcher, host := new(gui.EventDispatcher), &tabInputHost{root: v}
			err := dispatcher.DispatchEvent(host, events.PointerEvent{
				EventType: events.PointerDown, Button: events.PointerButtonRight,
				Buttons: events.PointerButtonRightDown, Position: geometry.Point{X: 60, Y: 14},
			})
			if runtime.GOOS == "windows" && !consume {
				err = dispatcher.DispatchEvent(host, events.PointerEvent{EventType: events.PointerUp, Button: events.PointerButtonRight, Position: geometry.Point{X: 60, Y: 14}})
			}
			wantQueries := 1
			if consume {
				wantQueries = 0
			}
			if err != nil || childCalls != 1 || queries != wantQueries {
				t.Fatalf("err=%v child=%d tree=%d", err, childCalls, queries)
			}
		})
	}
}

type treePaintRecorder struct {
	gui.Painter
	fills, borders int
	ink            graphics.Brush
}

func (p *treePaintRecorder) SnapRect(r geometry.Rectangle) geometry.Rectangle { return r }

func (p *treePaintRecorder) FillRoundRect(geometry.Rectangle, float32, graphics.Brush) { p.fills++ }
func (p *treePaintRecorder) DrawRoundRect(geometry.Rectangle, float32, float32, graphics.Brush) {
	p.borders++
}
func (p *treePaintRecorder) DrawLine(_ geometry.Point, _ geometry.Point, _ float32, ink graphics.Brush) {
	p.ink = ink
}

func TestTreeViewCurrentOnlyPaintsOutlineAndDisclosureUsesOwnState(t *testing.T) {
	old := gui.App
	defer func() { gui.App = old }()
	// current 故意不指定透明背景：继承到的默认背景也不能覆盖 selected。
	gui.App = &separatorApp{sheet: style.Sheet(
		style.Name("tree-item").Radius(4).BackgroundColor(color.White),
		style.Name("tree-item").Part("selected").BackgroundColor(color.Black),
		style.Name("tree-item").Part("current").BorderWidth(1).BorderColor(color.Black),
		// 完整自定义行样式显式关闭新增装饰Part，保留本组原有背景／焦点断言。
		style.Name("tree-item").Part("content").BackgroundColor(color.Transparent).BorderWidth(0).Radius(0),
		style.Name("tree-expander").ForegroundColor(color.Black),
		style.Name("tree-expander").State(style.Hovered).ForegroundColor(color.RGBA{R: 255, A: 255}),
		style.Name("tree-expander").State(style.Pressed).ForegroundColor(color.RGBA{B: 255, A: 255}),
	)}
	v, _ := treeFixture()
	v.choose("root", false, false)
	treeLayout(v, 100, 0)
	host, dispatcher := &tabInputHost{root: v}, new(gui.EventDispatcher)
	host.SetFocusedWidget(v)
	// Focus crossing uses the same dispatcher route as real input.
	if err := dispatcher.DispatchEvent(host, events.FocusEvent{Focused: true}); err != nil {
		t.Fatal(err)
	}
	p := new(treePaintRecorder)
	r := v.realized["root"]
	r.Paint(p)
	if p.fills != 1 || p.borders != 1 {
		t.Fatalf("fills=%d borders=%d focused=%v", p.fills, p.borders, v.Focused())
	}
	dispatchTabPointer(t, dispatcher, host, events.PointerMove, 14, 14)
	r.content.(*TreeExpander).button.Paint(p)
	if p.ink != graphics.ColorOf(color.RGBA{R: 255, A: 255}) {
		t.Fatal("disclosure ignored hover")
	}
	dispatchTabPointer(t, dispatcher, host, events.PointerDown, 14, 14)
	r.content.(*TreeExpander).button.Paint(p)
	if p.ink != graphics.ColorOf(color.RGBA{B: 255, A: 255}) {
		t.Fatal("disclosure ignored press")
	}
	dispatchTabPointer(t, dispatcher, host, events.PointerUp, 14, 14)
	v.LayoutVisible(geometry.Size{Width: 300, Height: 100}, geometry.Point{})
	for _, row := range v.realized {
		if row.content.(*TreeExpander).button.State().Has(style.Pressed) {
			t.Fatal("recycled disclosure retained pressed state")
		}
	}
}

func TestTreeSelectionAdjacencyUsesExpandedLogicalOrder(t *testing.T) {
	v, _ := treeFixture()
	defer v.SetModel(nil)
	v.SetExpandedIDs([]string{"root", "a"})
	v.SetSelectionMode(SelectionMultiple)
	v.SetSelection([]string{"root", "a", "nested", "other"})
	treeLayout(v, 140, 0)
	for _, tc := range []struct {
		id       string
		selected bool
		previous bool
		next     bool
	}{
		{"root", true, false, true}, {"a", true, true, true}, {"nested", true, true, false},
		{"b", false, true, true}, {"other", true, false, false},
	} {
		row := v.realized[tc.id].bound
		if row.Selected != tc.selected || row.PreviousSelected != tc.previous || row.NextSelected != tc.next {
			t.Fatalf("%s的绑定快照=%+v", tc.id, row)
		}
		at, _, ok := v.RowAt(v.realized[tc.id].Rect().Pos.Add(geometry.Point{X: 10, Y: 2}))
		if !ok || at != row {
			t.Fatal("RowAt与绑定快照的邻接信息不一致", at, row)
		}
	}
	// 不同层级的相邻行连续连接；未选中行仍如实报告两侧的事实。
	if v.realized["root"].bound.Depth == v.realized["a"].bound.Depth || len(v.Snapshot().Children) != 5 {
		t.Fatal("用例没有覆盖跨层级或语义行数量改变")
	}
}

func TestTreeSelectionAdjacencyRebindsOnlyChangedNeighbors(t *testing.T) {
	v, _ := treeFixture()
	defer v.SetModel(nil)
	v.SetExpandedIDs([]string{"root", "a"})
	v.SetSelectionMode(SelectionMultiple)
	calls := map[string]int{}
	v.SetRowStyle(func(row TreeRow) string {
		calls[row.ID]++
		return fmt.Sprintf("row-%t-%t", row.PreviousSelected, row.NextSelected)
	})
	v.SetSelection([]string{"root", "a"})
	treeLayout(v, 140, 0)
	root := v.realized["root"]
	content, rect := root.content, root.Rect()
	clear(calls)
	v.SetSelection([]string{"root"})
	treeLayout(v, 140, 0)
	if len(calls) != 3 || calls["root"] != 1 || calls["a"] != 1 || calls["nested"] != 1 {
		t.Fatal("未更新相邻行，或重新绑定了无关行", calls)
	}
	if v.realized["root"] != root || root.content != content || root.Rect() != rect || root.StyleName() != "row-false-false" {
		t.Fatal("邻接变化替换了控件／几何，或没有更新RowStyle")
	}
	info := root.Snapshot()
	if info.Role != RoleTreeItem || !info.Selected || !slices.Contains(info.Actions, gui.ActionClick) || len(info.Children) != 1 {
		t.Fatal("选区分组改变了行语义或交互能力", info)
	}
}

func TestTreeSelectionAdjacencySurvivesVirtualizationAndStructure(t *testing.T) {
	v, m := treeFixture()
	defer v.SetModel(nil)
	v.SetExpandedIDs([]string{"root", "a"})
	v.SetSelectionMode(SelectionMultiple)
	v.SetSelection([]string{"root", "a", "nested", "b", "other"})
	treeLayout(v, 28, 0)
	if !v.realized["root"].bound.NextSelected || len(v.realized) != 1 {
		t.Fatal("离屏邻居没有参与计算，或为此实现了离屏行")
	}
	treeLayout(v, 28, 56)
	shell := v.realized["nested"]
	if shell == nil || !shell.bound.PreviousSelected || !shell.bound.NextSelected || len(v.realized) != 1 {
		t.Fatal("视口边缘被错误当作选区边缘")
	}
	v.SetSelection(nil)
	treeLayout(v, 28, 112)
	if v.realized["other"] != shell || shell.bound.PreviousSelected || shell.bound.NextSelected || shell.bound.Selected {
		t.Fatal("复用壳保留了旧选区位置", shell.bound)
	}
	v.SetSelection([]string{"a", "nested", "b"})
	v.SetExpanded("a", false)
	treeLayout(v, 112, 0)
	if row := v.realized["a"].bound; row.PreviousSelected || !row.NextSelected {
		t.Fatal("折叠后没有按新的平铺顺序计算", row)
	}
	m.Remove("b")
	treeLayout(v, 112, 0)
	if row := v.realized["a"].bound; row.PreviousSelected || row.NextSelected {
		t.Fatal("删除邻居后仍连接旧选区", row)
	}
	last := v.realized["a"]
	v.SetModel(nil)
	if last.bound != (TreeRow{}) || len(v.realized) != 0 {
		t.Fatal("解绑没有清除邻接状态", last.bound)
	}
}

func TestTreeSelectionAdjacencyRejectsReentrantStyleResult(t *testing.T) {
	v, _ := treeFixture()
	defer v.SetModel(nil)
	v.SetExpanded("root", true)
	v.SetSelectionMode(SelectionMultiple)
	v.SetSelection([]string{"root", "a"})
	v.SetRowStyle(func(row TreeRow) string {
		if row.ID == "root" && row.NextSelected {
			v.SetSelection([]string{"root"})
			return "obsolete-neighbor"
		}
		return "current-neighbor"
	})
	treeLayout(v, 112, 0)
	if v.realized["root"].StyleName() == "obsolete-neighbor" {
		t.Fatal("回调改变邻接状态后提交了旧结果")
	}
	treeLayout(v, 112, 0)
	if row := v.realized["root"]; row.bound.NextSelected || row.StyleName() != "current-neighbor" {
		t.Fatal("后续布局没有修正绑定快照", row.bound, row.StyleName())
	}
}

type selectionPixelPainter struct{ *treeStylePixelPainter }

func (p *selectionPixelPainter) SnapRect(rect geometry.Rectangle) geometry.Rectangle {
	return p.native.SnapRect(rect)
}

func selectionPixels(t *testing.T, v *TreeView, scale float32) *image.RGBA {
	t.Helper()
	return tablePixels(t, v.Rect().Size, scale, func(p *tablePixelPainter) {
		for _, child := range v.list.Children() {
			row := child.(*treeRow)
			r := row.Rect()
			p.native.SetTransform(geometry.Translate(r.X, r.Y))
			p.native.SetClipRect(graphics.Rect(r.X, r.Y, r.Width, r.Height))
			row.Paint(&selectionPixelPainter{&treeStylePixelPainter{p}})
		}
	})
}

// 不透明与半透明sRGB预乘色带内取样；接合处逐像素断言，无抗锯齿／字体金图容差。
func TestTreeSelectionConnectedCornersAndSingleRows(t *testing.T) {
	old := gui.App
	t.Cleanup(func() { gui.App = old })
	gui.App = &separatorApp{sheet: style.Sheet(
		style.Name("selection-row").BackgroundColor(color.Transparent).BorderWidth(0).Radius(8),
		style.Name("selection-row").Part("selected").BackgroundColor(color.NRGBA{B: 255, A: 128}),
		style.Name("selection-row").Part("content").BackgroundColor(color.Transparent).BorderWidth(0).Radius(0),
	)}
	for _, selected := range [][]string{{"root"}, {"root", "a"}, {"root", "a", "nested"}, {"root", "nested"}} {
		for _, scale := range []float32{1, 2} {
			t.Run(fmt.Sprintf("%v/%gx", selected, scale), func(t *testing.T) {
				v, _ := treeFixture()
				defer v.SetModel(nil)
				v.SetExpandedIDs([]string{"root", "a"})
				v.SetSelectionMode(SelectionMultiple)
				v.SetSelection(selected)
				v.SetRowStyle(func(TreeRow) string { return "selection-row" })
				layoutHorizontalTree(v, 80, 140, 0, 0)
				pixels := selectionPixels(t, v, scale)
				for i, id := range []string{"root", "a", "nested", "b", "other"} {
					center := color.RGBA{}
					if slices.Contains(selected, id) {
						center = color.RGBA{B: 128, A: 128}
					}
					if got := pixels.RGBAAt(int(40*scale), int(float32(i*28+14)*scale)); got != center {
						t.Fatalf("行%s中心=%v，预期%v", id, got, center)
					}
					for _, edge := range []int{0, 27} {
						want := color.RGBA{}
						neighbor := i - 1
						if edge == 27 {
							neighbor = i + 1
						}
						ids := []string{"root", "a", "nested", "b", "other"}
						if slices.Contains(selected, id) && neighbor >= 0 && neighbor < len(ids) && slices.Contains(selected, ids[neighbor]) {
							want = color.RGBA{B: 128, A: 128}
						}
						for _, x := range []int{0, 79} {
							if got := pixels.RGBAAt(x*int(scale), (i*28+edge)*int(scale)); got != want {
								t.Fatalf("行%s edge=%d x=%d像素=%v，预期%v", id, edge, x, got, want)
							}
						}
					}
				}
			})
		}
	}
}

func TestTreeSelectionKeepsIndependentBorderFocusAndContent(t *testing.T) {
	old := gui.App
	t.Cleanup(func() { gui.App = old })
	gui.App = &separatorApp{sheet: style.Sheet(
		style.Name("selection-row").BackgroundColor(color.Transparent).BorderWidth(0).Radius(8),
		style.Name("selection-row").Part("selected").BackgroundColor(color.NRGBA{B: 255, A: 128}).BorderColor(color.RGBA{R: 255, A: 255}).BorderWidth(2),
		style.Name("selection-row").Part("current").BackgroundColor(color.Transparent).BorderColor(color.RGBA{R: 255, G: 255, A: 255}).BorderWidth(1),
		style.Name("selection-row").Part("content").BackgroundColor(color.Transparent).BorderColor(color.RGBA{G: 255, A: 255}).BorderWidth(2).BorderSides(style.BorderTop).Radius(0),
	)}
	v, _ := treeFixture()
	owner := gui.NewPopover(nil, nil)
	owner.SetWidget(v)
	defer owner.Destroy()
	v.SetExpandedIDs([]string{"root", "a"})
	v.SetSelectionMode(SelectionMultiple)
	v.SetSelection([]string{"root", "a", "nested"})
	v.SetRowStyle(func(TreeRow) string { return "selection-row" })
	v.SetCurrent("a")
	layoutHorizontalTree(v, 80, 140, 0, 0)
	for _, scale := range []float32{1, 2} {
		pixels := selectionPixels(t, v, scale)
		for _, sample := range []struct {
			x, y int
			want color.RGBA
		}{
			{0, 28, color.RGBA{B: 128, A: 128}}, // 中间行背景连接，但圆形单行边框不占据角外。
			{32, 28, color.RGBA{R: 255, A: 255}},
			{0, 42, color.RGBA{R: 255, A: 255}},
			{32, 42, color.RGBA{B: 128, A: 128}},
			{45, 28, color.RGBA{G: 255, A: 255}}, // content仍在展开槽之后独立叠加。
		} {
			if got := pixels.RGBAAt(sample.x*int(scale), sample.y*int(scale)); got != sample.want {
				t.Fatalf("scale=%g (%d,%d)=%v，预期%v", scale, sample.x, sample.y, got, sample.want)
			}
		}
	}
	if err := owner.(gui.ModalTarget).DispatchEvent(events.KeyEvent{EventType: events.KeyDown, Key: events.KeyTab}); err != nil {
		t.Fatal(err)
	}
	row := v.realized["a"]
	if !v.Focused() || !v.FocusVisible() || row.Focused() || row.Snapshot().Focused {
		t.Fatal("选区组合伪造行焦点，或丢失树的真实键盘焦点")
	}
	pixels := selectionPixels(t, v, 1)
	if got := pixels.RGBAAt(32, 28); got != (color.RGBA{R: 255, G: 255, A: 255}) {
		t.Fatal("current框未独立叠加", got)
	}
	if radius, _ := gui.ResolveWidgetStyle(row, "selection-row", "selected", row.State()).CornerRadius(); radius != geometry.UniformCornerRadius(8) {
		t.Fatal("绘制修改了共享样式值", radius)
	}
}

func TestTreeSelectionNormalizesOuterRadiusBeforeJoining(t *testing.T) {
	old := gui.App
	t.Cleanup(func() { gui.App = old })
	gui.App = &separatorApp{sheet: style.Sheet(
		style.Name("selection-row").BackgroundColor(color.Transparent).BorderWidth(0).Radius(100),
		style.Name("selection-row").Part("selected").BackgroundColor(color.NRGBA{B: 255, A: 128}),
		style.Name("selection-row").Part("content").BackgroundColor(color.Transparent).BorderWidth(0).Radius(0),
	)}
	v, _ := treeFixture()
	defer v.SetModel(nil)
	v.SetExpanded("root", true)
	v.SetSelectionMode(SelectionMultiple)
	v.SetSelection([]string{"root", "a"})
	v.SetRowStyle(func(TreeRow) string { return "selection-row" })
	layoutHorizontalTree(v, 80, 140, 0, 0)
	// 28 DIP行高将原100 DIP半径归一到14；像素(1,9)四角均在圆内。
	// 先去掉另一端再归一会错误增大外缘半径，使该点完全落到圆外。
	for _, scale := range []float32{1, 2} {
		pixels := selectionPixels(t, v, scale)
		if got := pixels.RGBAAt(int(scale), int(9*scale)); got != (color.RGBA{B: 128, A: 128}) {
			t.Fatalf("scale=%g外缘半径被接合行为改变：%v", scale, got)
		}
	}
}

func TestTreeSelectionTranslucentBorderKeepsSingleBackgroundPass(t *testing.T) {
	old := gui.App
	t.Cleanup(func() { gui.App = old })
	gui.App = &separatorApp{sheet: style.Sheet(
		style.Name("selection-row").BackgroundColor(color.Transparent).BorderWidth(0).Radius(8),
		style.Name("selection-row").Part("selected").BackgroundColor(color.NRGBA{B: 255, A: 128}).
			BorderColor(color.NRGBA{R: 255, A: 128}).BorderWidth(2),
		style.Name("selection-row").Part("content").BackgroundColor(color.Transparent).BorderWidth(0).Radius(0),
	)}
	v, _ := treeFixture()
	defer v.SetModel(nil)
	v.SetExpandedIDs([]string{"root", "a"})
	v.SetSelectionMode(SelectionMultiple)
	v.SetSelection([]string{"root", "a", "nested"})
	v.SetRowStyle(func(TreeRow) string { return "selection-row" })
	layoutHorizontalTree(v, 80, 140, 0, 0)
	for _, scale := range []float32{1, 2} {
		pixels := selectionPixels(t, v, scale)
		for _, point := range [][2]int{{32, 28}, {0, 42}} {
			// 标准库image/draw.Over独立预期：16位合成后截为8位，蓝为63而非四舍五入的64。
			if got := pixels.RGBAAt(point[0]*int(scale), point[1]*int(scale)); got != (color.RGBA{R: 128, B: 63, A: 192}) {
				t.Fatalf("scale=%g边框合成=%v", scale, got)
			}
		}
		if got := pixels.RGBAAt(0, int(28*scale)); got != (color.RGBA{B: 128, A: 128}) {
			t.Fatal("圆角单行框之外背景被重复叠加", got)
		}
	}
}

func TestTreeSelectionFractionalHeightHasNoAlphaSeam(t *testing.T) {
	old := gui.App
	t.Cleanup(func() { gui.App = old })
	gui.App = &separatorApp{sheet: style.Sheet(
		style.Name("selection-row").BackgroundColor(color.Transparent).BorderWidth(0).Radius(8),
		style.Name("selection-row").Part("selected").BackgroundColor(color.NRGBA{B: 255, A: 128}),
		style.Name("selection-row").Part("content").BackgroundColor(color.Transparent).BorderWidth(0).Radius(0),
	)}
	for _, scale := range []float32{1, 2} {
		v, _ := treeFixture()
		v.SetExpandedIDs([]string{"root", "a"})
		v.SetSelectionMode(SelectionMultiple)
		v.SetSelection([]string{"root", "a", "nested"})
		v.SetRowStyle(func(TreeRow) string { return "selection-row" })
		layoutHorizontalTree(v, 80, 140, 0, 0)
		for _, row := range v.realized {
			row.SetMinSize(geometry.Size{Height: 31.5})
		}
		layoutHorizontalTree(v, 80, 140, 0, 0)
		pixels := selectionPixels(t, v, scale)
		for _, boundary := range []float32{31.5, 63} {
			for y := int(boundary*scale) - 2; y <= int(boundary*scale)+2; y++ {
				for x := 0; x < int(80*scale); x++ {
					if got := pixels.RGBAAt(x, y); got != (color.RGBA{B: 128, A: 128}) {
						t.Fatalf("scale=%g 接合%g像素(%d,%d)=%v", scale, boundary, x, y, got)
					}
				}
			}
		}
		v.SetModel(nil)
	}
}

// 请求任务只在测试显式派发时执行，复用已有无排版应用与挂载替身。
type pagingTestApp struct {
	separatorApp
	tasks []func()
}

func newPagingTestApp(t *testing.T) *pagingTestApp {
	t.Helper()
	previous := gui.App
	app := new(pagingTestApp)
	gui.App = app
	t.Cleanup(func() { gui.App = previous })
	return app
}
func (a *pagingTestApp) Post(fn func()) { a.tasks = append(a.tasks, fn) }
func (a *pagingTestApp) dispatch() {
	tasks := a.tasks
	a.tasks = nil
	for _, fn := range tasks {
		fn()
	}
}

type pagingTreeModel struct {
	*TreeStore[string]
	ready, pending map[string]bool
	requests       []string
	onQuery        func()
	onRequest      func(string)
}

func (m *pagingTreeModel) CanRequestChildren(id string) bool {
	if fn := m.onQuery; fn != nil {
		m.onQuery = nil
		fn()
	}
	return m.ready[id] && !m.pending[id]
}
func (m *pagingTreeModel) RequestChildren(id string) {
	if !m.CanRequestChildren(id) {
		return
	}
	m.pending[id] = true
	m.requests = append(m.requests, id)
	if m.onRequest != nil {
		m.onRequest(id)
	}
}
func (m *pagingTreeModel) complete(id string, children []string, ready bool) {
	m.pending[id], m.ready[id] = false, ready
	m.Modify(func(store *TreeStore[string]) {
		for _, child := range children {
			store.Append(id, child, child)
		}
		// 空批次和失败重试同样发布已提交的模型状态。
		store.notify()
	})
}

func pagingTreeFixture(t *testing.T) (*TreeView, *pagingTreeModel, *pagingTestApp, *progressTestHost) {
	t.Helper()
	app := newPagingTestApp(t)
	m := &pagingTreeModel{TreeStore: NewTreeStore[string](), ready: map[string]bool{}, pending: map[string]bool{}}
	v := NewTreeView()
	v.SetModel(m)
	v.SetDelegate(&treeTestDelegate{view: v})
	host := newProgressTestHost()
	host.AddChild(host, v)
	t.Cleanup(func() { host.RemoveChild(v) })
	return v, m, app, host
}

func TestTreeViewPagingRootAndNestedBranchEnd(t *testing.T) {
	v, m, app, _ := pagingTreeFixture(t)
	m.ready[""] = true
	treeLayout(v, 56, 0)
	app.dispatch()
	if !slices.Equal(m.requests, []string{""}) {
		t.Fatal("虚拟根没有加载首批", m.requests)
	}
	m.complete("", []string{"a", "sibling"}, false)
	m.Append("a", "nested", "Nested")
	m.Append("nested", "deep-1", "Deep 1")
	m.Append("nested", "deep-2", "Deep 2")
	m.SetExpandable("a", true)
	v.SetExpandedIDs([]string{"a", "nested"})
	treeLayout(v, 56, 0)
	app.dispatch()
	// 重新就绪后，a 的分页边界应在 deep-2 下方，不能在 nested 行处请求。
	m.ready["a"] = true
	m.complete("a", nil, true)
	treeLayout(v, 56, 0)
	app.dispatch()
	if len(m.requests) != 1 {
		t.Fatal("展开后代未计入父分支末尾", m.requests)
	}
	v.SetPrefetchDistance(55)
	treeLayout(v, 56, 0)
	app.dispatch()
	if len(m.requests) != 1 {
		t.Fatal("进入预取区之前已请求父分支")
	}
	v.SetPrefetchDistance(56)
	treeLayout(v, 56, 0)
	app.dispatch()
	if !slices.Equal(m.requests, []string{"", "a"}) {
		t.Fatal("树中段分支的预取边界没有独立触发", m.requests)
	}
	m.complete("a", []string{"a-next"}, true)
	treeLayout(v, 56, 0)
	app.dispatch()
	if len(m.requests) != 2 || v.rows[len(v.rows)-1].id != "sibling" {
		t.Fatal("追加后仍在旧边界重复请求或丢失后续兄弟")
	}
	treeLayout(v, 56, 28)
	app.dispatch()
	if len(m.requests) != 3 || m.requests[2] != "a" {
		t.Fatal("新分支末尾进入预取区后没有继续请求", m.requests)
	}
}

func TestTreeViewPagingSharedEmptyPauseAndRetry(t *testing.T) {
	a, m, app, _ := pagingTreeFixture(t)
	m.ready[""] = true
	b := NewTreeView()
	b.SetModel(m)
	b.SetDelegate(&treeTestDelegate{view: b})
	host := newProgressTestHost()
	host.AddChild(host, b)
	defer host.RemoveChild(b)
	treeLayout(a, 56, 0)
	treeLayout(b, 56, 0)
	app.dispatch()
	if len(m.requests) != 1 {
		t.Fatal("共享根模型产生重复请求")
	}
	m.complete("", nil, true)
	treeLayout(a, 56, 0)
	treeLayout(b, 56, 0)
	app.dispatch()
	if len(m.requests) != 2 {
		t.Fatal("空批次未继续或共享去重失效")
	}
	m.complete("", []string{"branch"}, false)
	m.SetExpandable("branch", true)
	m.ready["branch"] = true
	a.SetAutoLoad(false)
	b.SetAutoLoad(false)
	a.SetExpanded("branch", true)
	b.SetExpanded("branch", true)
	treeLayout(a, 56, 0)
	treeLayout(b, 56, 0)
	app.dispatch()
	if len(m.requests) != 2 {
		t.Fatal("暂停自动加载时仍请求展开分支")
	}
	a.SetAutoLoad(true)
	treeLayout(a, 56, 0)
	app.dispatch()
	if len(m.requests) != 3 || !m.pending["branch"] {
		t.Fatal("重新启用未激活展开分支")
	}
	m.complete("branch", nil, false)
	treeLayout(a, 56, 0)
	app.dispatch()
	for range 3 {
		a.Refresh()
		treeLayout(a, 56, 0)
		app.dispatch()
	}
	if len(m.requests) != 3 {
		t.Fatal("失败或结束后反复请求")
	}
	m.complete("branch", nil, true)
	treeLayout(a, 56, 0)
	app.dispatch()
	if len(m.requests) != 4 {
		t.Fatal("仅状态改变的通知没有唤醒重试")
	}
}

func TestTreeViewPagingQueuedRequestsStopAfterChanges(t *testing.T) {
	for _, change := range []string{"collapse", "ancestor-collapse", "pause", "unmount", "hidden", "model", "query-unmount"} {
		t.Run(change, func(t *testing.T) {
			v, m, app, host := pagingTreeFixture(t)
			m.Append("", "ancestor", "Ancestor")
			m.Append("ancestor", "branch", "Branch")
			m.SetExpandable("branch", true)
			v.SetExpandedIDs([]string{"ancestor", "branch"})
			m.ready["branch"] = true
			treeLayout(v, 56, 0)
			switch change {
			case "collapse":
				v.SetExpanded("branch", false)
			case "ancestor-collapse":
				v.SetExpanded("ancestor", false)
			case "pause":
				v.SetAutoLoad(false)
			case "unmount":
				host.RemoveChild(v)
			case "hidden":
				host.SetVisible(false)
			case "model":
				v.SetModel(NewTreeStore[string]())
			case "query-unmount":
				m.onQuery = func() { host.RemoveChild(v) }
			}
			app.dispatch()
			if len(m.requests) != 0 {
				t.Fatal("过期请求越过生命周期或展开边界", m.requests)
			}
		})
	}
}

func TestTreeViewTouchRowSelection(t *testing.T) {
	v, _ := treeFixture()
	defer v.SetModel(nil)
	treeLayout(v, 180, 0)
	host, d := &tabInputHost{root: v}, new(gui.EventDispatcher)
	for _, kind := range []events.EventType{events.PointerDown, events.PointerUp} {
		if err := d.DispatchEvent(host, events.PointerEvent{PointerType: events.PointerTypeTouch, ID: 1, EventType: kind, Position: geometry.Point{X: 60, Y: 14}}); err != nil {
			t.Fatal(err)
		}
		if kind == events.PointerDown && len(v.Selection()) != 0 {
			t.Fatal("树行触摸按下提前选择")
		}
	}
	checkTreeState(t, v, "root", "root")
}
