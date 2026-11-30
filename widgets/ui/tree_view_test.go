package ui

import (
	"reflect"
	"slices"
	"testing"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/platform/events"
	baseui "github.com/golang-gui/goui/ui"
	"github.com/golang-gui/goui/widgets"
)

type treeBindingModel struct {
	*widgets.TreeStore[string]
	connections, deliveries int
}

func (m *treeBindingModel) ConnectItems(fn func()) signal.Handle {
	m.connections++
	return m.TreeStore.ConnectItems(func() { m.deliveries++; fn() })
}

func newTreeBindingModel() *treeBindingModel {
	m := &treeBindingModel{TreeStore: widgets.NewTreeStore[string]()}
	m.Append("", "root", "Root")
	m.Append("root", "child", "Child")
	return m
}

func TestTreeViewAdapterOnlyInstallsChangedModelPointers(t *testing.T) {
	a, b := newTreeBindingModel(), newTreeBindingModel()
	ctx := new(treeBindingContext)
	v := TreeView[string](a, func(_ widgets.TreeRow, text string) baseui.View { return baseui.Label(text) })
	tree := v.Mount(ctx).(*widgets.TreeView)
	defer tree.SetModel(nil)
	defer v.Unmount(ctx, tree)
	v.Update(ctx, tree)
	if a.connections != 1 {
		t.Fatal("first declaration installed more than once")
	}
	delegate := tree.Delegate()
	tree.SetExpanded("root", true)
	tree.SetSelection([]string{"child"})
	tree.SetCurrent("child")
	tree.LayoutVisible(geometry.Size{Width: 200, Height: 100}, geometry.Point{})
	v = TreeView[string](a, func(_ widgets.TreeRow, text string) baseui.View { return baseui.Label("new:" + text) })
	v.Update(ctx, tree)
	if a.connections != 1 || tree.Delegate() != delegate || !tree.Expanded("root") || tree.Current() != "child" || !slices.Equal(tree.Selection(), []string{"child"}) {
		t.Fatal("uncontrolled rebuild reinstalled model/delegate or reset user state")
	}
	a.Set("child", "Changed")
	if a.deliveries != 1 {
		t.Fatal("same-model rebuild leaked subscriptions")
	}
	// 新实例内容相同，也必须执行安装。先重置，再应用受控展开、选择和 Current。
	b.Set("child", "Changed")
	callbacks := 0
	v = TreeView[string](b, nil).Expanded([]string{"root"}).Selection([]string{"child"}).Current("child").OnSelection(func([]string) { callbacks++ })
	v.Update(ctx, tree)
	if b.connections != 1 || tree.Model() != b || tree.Delegate() != delegate || !tree.Expanded("root") || tree.Current() != "child" || !slices.Equal(tree.Selection(), []string{"child"}) || callbacks != 0 {
		t.Fatal("replacement did not apply controlled state in order, or sent update feedback")
	}
	a.Set("root", "old")
	b.Set("root", "new")
	if a.deliveries != 1 || b.deliveries != 1 {
		t.Fatal("replacement subscription ownership is incorrect")
	}
	v = TreeView[string](nil, nil)
	v.Update(ctx, tree)
	b.Set("root", "detached")
	if tree.Model() != nil || b.deliveries != 1 || len(tree.ExpandedIDs()) != 0 || len(tree.Selection()) != 0 || tree.Current() != "" {
		t.Fatal("nil declaration retained model or state")
	}
}

type treeBindingValue struct {
	*treeBindingModel
	payload any
}

func TestTreeViewValueModelsReinstallWithoutComparison(t *testing.T) {
	for _, payload := range []any{1, []int{1}, map[string]int{"x": 1}, func() {}} {
		m := treeBindingValue{newTreeBindingModel(), payload}
		ctx := new(treeBindingContext)
		v := TreeView[string](m, nil)
		tree := v.Mount(ctx).(*widgets.TreeView)
		v.Update(ctx, tree)
		if m.connections != 1 {
			t.Fatal("first declaration installed more than once")
		}
		tree.SetExpanded("root", true)
		tree.SetSelection([]string{"child"})
		tree.SetCurrent("child")
		v.Update(ctx, tree)
		if m.connections != 2 || tree.Expanded("root") || len(tree.Selection()) != 0 || tree.Current() != "" {
			t.Fatal("value model was treated as stable identity")
		}
		m.Set("root", "changed")
		if m.deliveries != 1 {
			t.Fatal("old subscription leaked")
		}
		v.Unmount(ctx, tree)
		tree.SetModel(nil)
	}
}

// 绑定级替身只负责普通行的 Mount/Update/Unmount。通用协调、延迟完成和跨 Root
// 迁移由 ui/list_view_test.go 使用真实 root 验证，不在此重复实现协调算法。
type treeBindingContext struct {
	tabContext
	rows     map[baseui.Container]baseui.WidgetView
	widgets  map[baseui.Container]gui.Widget
	contexts map[baseui.Container]*tabContext
}

func (c *treeBindingContext) UpdateChildren(target baseui.Container, views []baseui.View, apply ...func(int, gui.Widget)) []gui.Widget {
	if c.rows == nil {
		c.rows = make(map[baseui.Container]baseui.WidgetView)
		c.widgets = make(map[baseui.Container]gui.Widget)
		c.contexts = make(map[baseui.Container]*tabContext)
	}
	var next baseui.WidgetView
	if len(views) > 0 && views[0] != nil {
		next = views[0].(baseui.WidgetView)
	}
	old, widget := c.rows[target], c.widgets[target]
	if old != nil && (next == nil || reflect.TypeOf(old) != reflect.TypeOf(next)) {
		old.Unmount(c.contexts[target], widget)
		target.RemoveChild(widget)
		delete(c.rows, target)
		delete(c.widgets, target)
		delete(c.contexts, target)
		widget = nil
	}
	if next == nil {
		return nil
	}
	if widget == nil {
		c.contexts[target] = new(tabContext)
		widget = next.Mount(c.contexts[target])
		target.AddChild(widget)
	}
	next.Update(c.contexts[target], widget)
	c.rows[target], c.widgets[target] = next, widget
	if len(apply) != 0 && apply[0] != nil {
		apply[0](0, widget)
	}
	return []gui.Widget{widget}
}
func TestTreeViewControlledUncontrolledAndCallbacks(t *testing.T) {
	m := widgets.NewTreeStore[string]()
	m.Append("", "root", "Root")
	m.Append("root", "child", "Child")
	c := new(treeBindingContext)
	calls := 0
	v := TreeView(m, func(_ widgets.TreeRow, title string) baseui.View { return baseui.Label(title) }).Expanded([]string{"root"}).Selection([]string{"child"}).Current("child").OnSelection(func([]string) { calls++ })
	tree := v.Mount(c).(*widgets.TreeView)
	v.Update(c, tree)
	if calls != 0 || !tree.Expanded("root") || tree.Current() != "child" || !slices.Equal(tree.Selection(), []string{"child"}) {
		t.Fatal("controlled update feedback or wrong application order")
	}
	tree.LayoutVisible(geometry.Size{Width: 200, Height: 100}, geometry.Point{})
	if len(c.widgets) != 2 {
		t.Fatal("rows were not built")
	}
	var label *gui.Label
	for _, widget := range c.widgets {
		if widget.(*gui.Label).Text() == "Child" {
			label = widget.(*gui.Label)
		}
	}
	if label == nil {
		t.Fatal("typed row data missing")
	}
	v = TreeView(m, func(_ widgets.TreeRow, title string) baseui.View { return baseui.Label("new:" + title) }).OnSelection(func([]string) { calls += 10 })
	v.Update(c, tree)
	tree.LayoutVisible(geometry.Size{Width: 200, Height: 100}, geometry.Point{})
	if label.Text() != "new:Child" || tree.Current() != "child" || !tree.Expanded("root") {
		t.Fatal("uncontrolled rebuild reset state or retained old builder")
	}
	tree.SetSelection([]string{"root"})
	if calls != 10 {
		t.Fatal("latest callback not used")
	}
	v = TreeView(m, nil).Expanded(nil).Selection(nil).Current("").Indentation(0)
	v.Update(c, tree)
	if tree.Current() != "" || len(tree.Selection()) != 0 || len(tree.ExpandedIDs()) != 0 || tree.Indentation() != 0 {
		t.Fatal("explicit zero values not applied")
	}
	v = TreeView(m, nil)
	v.Update(c, tree)
	if tree.Indentation() != 16 {
		t.Fatal("omission did not restore indentation default")
	}
	v.Unmount(c, tree)
	tree.SetSelection([]string{"root"})
	if calls != 10 {
		t.Fatal("unmounted binding retained callback")
	}
}
func TestTreeViewActivationBindings(t *testing.T) {
	m := newTreeBindingModel()
	c := new(treeBindingContext)
	old, latest, after := 0, 0, 0
	v := TreeView[string](m, nil).OnActivate(func(string) { old++ })
	tree := v.Mount(c).(*widgets.TreeView)
	defer v.Unmount(c, tree)
	v.Update(c, tree)
	tree.Arrange(geometry.Rect(0, 0, 200, 100))
	tree.LayoutVisible(geometry.Size{Width: 200, Height: 100}, geometry.Point{})
	d, host := new(gui.EventDispatcher), &splitUIHost{root: tree}
	// 声明层自动组合的 TreeExpander 不应拦截分支行体激活。
	for range 2 {
		for _, kind := range []events.EventType{events.PointerDown, events.PointerUp} {
			buttons := events.PointerButtonLeftDown
			if kind == events.PointerUp {
				buttons = 0
			}
			if err := d.DispatchEvent(host, events.PointerEvent{
				EventType: kind, Position: geometry.Point{X: 60, Y: 14},
				Button: events.PointerButtonLeft, Buttons: buttons,
			}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if old != 1 || tree.Expanded("root") {
		t.Fatalf("声明层分支双击错误：old=%d expanded=%v", old, tree.Expanded("root"))
	}
	v = TreeView[string](m, nil).OnActivate(func(id string) {
		latest++
		tree.SetExpanded(id, true)
	})
	v.Update(c, tree)
	tree.ConnectActivate(func(string) { after++ })
	host.SetFocusedWidget(tree)
	if err := d.DispatchEvent(host, events.KeyEvent{EventType: events.KeyDown, Key: events.KeyEnter}); err != nil {
		t.Fatal(err)
	}
	if old != 1 || latest != 1 || after != 1 || !tree.Expanded("root") {
		t.Fatalf("最新回调或回调中展开截断通知：old=%d latest=%d after=%d expanded=%v", old, latest, after, tree.Expanded("root"))
	}
}

func TestTreeViewRowUnbindAndContentReplacement(t *testing.T) {
	m := widgets.NewTreeStore[int]()
	m.Append("", "a", 1)
	c := new(treeBindingContext)
	v := TreeView(m, func(widgets.TreeRow, int) baseui.View { return baseui.Label("old") })
	tree := v.Mount(c).(*widgets.TreeView)
	v.Update(c, tree)
	tree.LayoutVisible(geometry.Size{Width: 200, Height: 50}, geometry.Point{})
	var old gui.Widget
	for _, w := range c.widgets {
		old = w
	}
	v = TreeView(m, func(widgets.TreeRow, int) baseui.View { return baseui.Button("replacement") })
	v.Update(c, tree)
	tree.LayoutVisible(geometry.Size{Width: 200, Height: 50}, geometry.Point{})
	if old.Parent() != nil || len(c.widgets) != 1 {
		t.Fatal("row replacement retained old child")
	}
	m.Remove("a")
	if len(c.widgets) != 0 {
		t.Fatal("removed node retained coordinated content")
	}
	v.Unmount(c, tree)
}

type treeAppearanceViewAPI interface {
	RowStyle(func(widgets.TreeRow, string) string) *TreeViewView[string]
	RowContentDepth(func(widgets.TreeRow, string) (int, bool)) *TreeViewView[string]
}

// 本组绑定替身不执行通用ViewBase修饰器，独立标签在自身Update设置自己的样式。
type treeOwnStyleLabel struct{ *baseui.LabelView }

func (v *treeOwnStyleLabel) Update(ctx baseui.BuildContext, widget gui.Widget) {
	v.LabelView.Update(ctx, widget)
	widget.SetStyleName("own-label")
}

func styledTreeView(t *testing.T, v *TreeViewView[string], name func(widgets.TreeRow, string) string, depth func(widgets.TreeRow, string) (int, bool)) *TreeViewView[string] {
	t.Helper()
	api, ok := any(v).(treeAppearanceViewAPI)
	if !ok {
		t.Fatal("声明式TreeView缺少RowStyle／RowContentDepth")
	}
	api.RowStyle(name)
	api.RowContentDepth(depth)
	return v
}

func treeOuterRowAt(t *testing.T, tree *widgets.TreeView, y float32) gui.Widget {
	t.Helper()
	w := gui.Pick(tree, geometry.Point{X: 80, Y: y})
	for w != nil && w.Snapshot().Role != widgets.RoleTreeItem {
		w = w.Parent()
	}
	if w == nil {
		t.Fatalf("y=%g没有树行", y)
	}
	return w
}

func TestTreeRowAppearanceAdapterLatestCallbacksAndOmission(t *testing.T) {
	m := newTreeBindingModel()
	c := new(treeBindingContext)
	item := func(_ widgets.TreeRow, text string) baseui.View { return &treeOwnStyleLabel{baseui.Label(text)} }
	oldCalls, newCalls, depths := 0, 0, 0
	v := styledTreeView(t, TreeView(m, item).Expanded([]string{"root"}), func(row widgets.TreeRow, text string) string {
		oldCalls++
		return "old-" + text
	}, func(row widgets.TreeRow, text string) (int, bool) {
		depths++
		if row.ID == "child" && (row.Depth != 1 || text != "Child") {
			t.Error("深度回调没有获得当前绑定快照和数据")
		}
		return 0, true
	})
	tree := v.Mount(c).(*widgets.TreeView)
	defer tree.SetModel(nil)
	defer func() { v.Unmount(c, tree) }()
	v.Update(c, tree)
	layout := func(offset float32) {
		tree.Arrange(geometry.Rect(0, 0, 200, 56))
		tree.LayoutVisible(geometry.Size{Width: 200, Height: 56}, geometry.Point{Y: offset})
	}
	layout(0)
	row := treeOuterRowAt(t, tree, 42)
	delegate := tree.Delegate()
	if row.StyleName() != "old-Child" || oldCalls != 2 || depths != 2 {
		t.Fatal("首次绑定未应用外层样式或深度回调", row.StyleName(), oldCalls, depths)
	}
	for _, label := range c.widgets {
		if label.StyleName() != "own-label" {
			t.Fatal("外层行样式泄漏到声明式内容")
		}
	}
	tree.SetCurrent("child")
	tree.SetSelection([]string{"child"})
	layout(0)
	before := oldCalls
	v = styledTreeView(t, TreeView(m, item), func(row widgets.TreeRow, text string) string {
		newCalls++
		if row.ID == "child" && (!row.Selected || !row.Current) {
			t.Error("样式回调的Selected／Current快照过期")
		}
		return "new-" + text
	}, nil)
	v.Update(c, tree)
	layout(0)
	if treeOuterRowAt(t, tree, 42) != row || row.StyleName() != "new-Child" || oldCalls != before || newCalls != 2 || tree.Delegate() != delegate || m.connections != 1 {
		t.Fatal("重建未使用最新回调，或替换了行壳／委托／模型订阅")
	}
	for _, id := range []string{"x", "y", "z"} {
		m.Append("", id, id)
	}
	layout(84)
	for _, y := range []float32{14, 42} {
		w := treeOuterRowAt(t, tree, y)
		if w.StyleName() == "new-Child" || w.StyleName() == "old-Child" {
			t.Fatal("离屏回收保留了原节点的外层样式")
		}
	}
	v = TreeView(m, item)
	v.Update(c, tree)
	layout(0)
	if treeOuterRowAt(t, tree, 42).StyleName() != "" || tree.Current() != "child" || !slices.Equal(tree.Selection(), []string{"child"}) || !tree.Expanded("root") {
		t.Fatal("省略未恢复默认外观，或改变了用户状态")
	}
}

type treeStyleLookupModel struct {
	*treeBindingModel
	onItem func()
}

func (m *treeStyleLookupModel) Item(id string) string {
	if fn := m.onItem; fn != nil {
		m.onItem = nil
		fn()
	}
	return m.treeBindingModel.Item(id)
}

func TestTreeRowAppearanceAdapterStopsAfterLookupUnmounts(t *testing.T) {
	for _, depth := range []bool{false, true} {
		t.Run(map[bool]string{false: "样式", true: "深度"}[depth], func(t *testing.T) {
			m := &treeStyleLookupModel{treeBindingModel: newTreeBindingModel()}
			c := new(treeBindingContext)
			calls := 0
			var name func(widgets.TreeRow, string) string
			var origin func(widgets.TreeRow, string) (int, bool)
			if depth {
				origin = func(widgets.TreeRow, string) (int, bool) { calls++; return 9, true }
			} else {
				name = func(widgets.TreeRow, string) string { calls++; return "stale" }
			}
			v := styledTreeView(t, TreeView[string](m, nil), name, origin)
			tree := v.Mount(c).(*widgets.TreeView)
			defer tree.SetModel(nil)
			v.Update(c, tree)
			m.onItem = func() { v.Unmount(c, tree) }
			tree.Arrange(geometry.Rect(0, 0, 200, 56))
			tree.LayoutVisible(geometry.Size{Width: 200, Height: 56}, geometry.Point{})
			if calls != 0 {
				t.Fatal("读取模型卸载声明式宿主后仍调用旧外观回调")
			}
		})
	}
}

func TestTreeRowInsetsAdapterUpdatesAndOmissionResets(t *testing.T) {
	m := newTreeBindingModel()
	ctx := new(treeBindingContext)
	item := func(_ widgets.TreeRow, title string) baseui.View { return baseui.Label(title) }
	v := TreeView(m, item).Expanded([]string{"root"}).RowInsets(12, 18)
	tree := v.Mount(ctx).(*widgets.TreeView)
	defer tree.SetModel(nil)
	defer func() { v.Unmount(ctx, tree) }()
	v.Update(ctx, tree)
	layout := func() {
		tree.Arrange(geometry.Rect(0, 0, 200, 56))
		tree.LayoutVisible(geometry.Size{Width: 200, Height: 56}, geometry.Point{X: 40})
	}
	layout()
	row := treeOuterRowAt(t, tree, 42)
	if row.Rect() != (geometry.Rect(12, 28, 170, 28)) {
		t.Fatal("声明内缩没有应用到实际行", row.Rect())
	}
	tree.SetCurrent("child")
	tree.SetSelection([]string{"child"})
	for _, insets := range [][2]float32{{20, 5}, {0, 0}} {
		v = TreeView(m, item)
		if insets != [2]float32{} {
			v.RowInsets(insets[0], insets[1])
		}
		v.Update(ctx, tree)
		layout()
		left, right := tree.RowInsets()
		if left != insets[0] || right != insets[1] || treeOuterRowAt(t, tree, 42) != row ||
			row.Rect() != (geometry.Rect(left, 28, 200-left-right, 28)) || tree.Current() != "child" || !tree.Expanded("root") {
			t.Fatal("更新／省略没有恢复几何，或重置了行身份与树状态", left, right, row.Rect())
		}
	}
}

func TestTreeSelectionAdjacencyReachesDeclarativeCallbacks(t *testing.T) {
	m := newTreeBindingModel()
	ctx := new(treeBindingContext)
	built, styled, decorated := map[string]widgets.TreeRow{}, map[string]widgets.TreeRow{}, map[string]widgets.TreeRow{}
	v := TreeView(m, func(row widgets.TreeRow, title string) baseui.View {
		built[row.ID] = row
		return baseui.Label(title)
	}).Expanded([]string{"root"}).SelectionMode(widgets.SelectionMultiple).Selection([]string{"root", "child"}).
		RowStyle(func(row widgets.TreeRow, _ string) string {
			styled[row.ID] = row
			if row.NextSelected {
				return "joined"
			}
			return "single"
		}).RowContentDepth(func(row widgets.TreeRow, _ string) (int, bool) { decorated[row.ID] = row; return 0, false })
	tree := v.Mount(ctx).(*widgets.TreeView)
	defer tree.SetModel(nil)
	defer v.Unmount(ctx, tree)
	v.Update(ctx, tree)
	layout := func() {
		tree.Arrange(geometry.Rect(0, 0, 200, 56))
		tree.LayoutVisible(geometry.Size{Width: 200, Height: 56}, geometry.Point{})
	}
	layout()
	original := built["root"]
	root := treeOuterRowAt(t, tree, 14)
	delegate := tree.Delegate()
	if original.PreviousSelected || !original.NextSelected || !built["child"].PreviousSelected || built["child"].NextSelected {
		t.Fatal("首次声明没有获得相邻选中信息", built)
	}
	tree.SetSelection([]string{"root"})
	layout()
	for _, snapshots := range []map[string]widgets.TreeRow{built, styled, decorated} {
		if snapshots["root"].NextSelected || !snapshots["root"].Selected || snapshots["child"].Selected || !snapshots["child"].PreviousSelected {
			t.Fatal("自身Selected未变时邻接快照没有更新", snapshots)
		}
	}
	if !original.NextSelected || treeOuterRowAt(t, tree, 14) != root || root.StyleName() != "single" || tree.Delegate() != delegate || tree.Model() != m {
		t.Fatal("快照并非独立值，或邻接变化替换了声明式身份")
	}
	if info := root.Snapshot(); info.Role != widgets.RoleTreeItem || !info.Selected || info.Focused {
		t.Fatal("样式回调改变了真实行语义", info)
	}
}

func TestTreeViewLoadingOptionsReconcileWithoutReinstall(t *testing.T) {
	model, ctx := newTreeBindingModel(), new(treeBindingContext)
	build := func() *TreeViewView[string] { return TreeView[string](model, nil) }
	v := build().Expanded([]string{"root"}).AutoLoad(false).PrefetchDistance(120)
	tree := v.Mount(ctx).(*widgets.TreeView)
	defer tree.SetModel(nil)
	defer v.Unmount(ctx, tree)
	v.Update(ctx, tree)
	delegate := tree.Delegate()
	if tree.AutoLoad() || tree.PrefetchDistance() != 120 {
		t.Fatal("声明没有转发树加载配置")
	}
	build().Update(ctx, tree)
	if !tree.AutoLoad() || tree.PrefetchDistance() != 0 || !tree.Expanded("root") ||
		tree.Delegate() != delegate || model.connections != 1 {
		t.Fatal("省略加载配置未恢复默认，或重置展开、委托与模型")
	}
	v.Unmount(ctx, tree)
	if tree.AutoLoad() {
		t.Fatal("声明式会话卸载后仍允许树取数")
	}
}
