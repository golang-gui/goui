package ui

import (
	"math"
	"slices"
	"testing"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/events"
	baseui "github.com/golang-gui/goui/ui"
	"github.com/golang-gui/goui/widgets"
)

// 使用已有普通 Container 协调替身验证绑定；通用协调仍由 ui 包测试负责。
type tableBindingModel struct {
	*gui.SliceListModel[string]
	connections, deliveries int
}

func (m *tableBindingModel) RowID(index int) string { return m.ItemAt(index) }
func (m *tableBindingModel) ConnectItems(fn func()) signal.Handle {
	m.connections++
	return m.SliceListModel.ConnectItems(func() { m.deliveries++; fn() })
}
func newTableBindingModel() *tableBindingModel {
	return &tableBindingModel{SliceListModel: gui.NewSliceListModel([]string{"a", "b", "c"})}
}
func tableBindingArrange(v *widgets.TableView) {
	size := geometry.Size{Width: 300, Height: 180}
	v.Measure(layout.Tight(size))
	v.Arrange(geometry.Rectangle{Size: size})
}

func TestTableViewBarOptionsUpdateAndRestore(t *testing.T) {
	m, ctx := newTableBindingModel(), new(treeBindingContext)
	build := func() *TableViewView[string] {
		return TableView(m, TableColumn("value", "Value", func(_ widgets.TableRow, value string) baseui.View { return baseui.Label(value) }).Width(200))
	}
	h := baseui.ScrollBarOptions{Policy: baseui.ScrollBarHidden, Thickness: 10, ThumbThickness: 6, Spacing: 3}
	v := baseui.ScrollBarOptions{Policy: baseui.ScrollBarAlways, Thickness: 20, ThumbThickness: 8, Spacing: 4}
	declaration := build().HScrollBarOptions(h).VScrollBarOptions(v)
	table := declaration.Mount(ctx).(*widgets.TableView)
	defer table.SetModel(nil)
	defer declaration.Unmount(ctx, table)
	declaration.Update(ctx, table)
	tableBindingArrange(table)
	column, connections := table.Columns()[0], m.connections
	if table.HScrollBarOptions() != h || table.VScrollBarOptions() != v {
		t.Fatal("表格声明没有转发两轴配置")
	}
	declaration.Update(ctx, table)
	build().Update(ctx, table)
	tableBindingArrange(table)
	want := baseui.ScrollBarOptions{Thickness: 8, ThumbThickness: 8}
	if table.HScrollBarOptions() != want || table.VScrollBarOptions() != want || table.Columns()[0] != column || m.connections != connections {
		t.Fatal("省略配置没有恢复默认，或重新安装了列／模型")
	}
}

func TestTableViewSmoothWheelUpdatesAndRestores(t *testing.T) {
	m, ctx := newTableBindingModel(), new(treeBindingContext)
	build := func() *TableViewView[string] {
		return TableView(m, TableColumn("value", "Value", func(_ widgets.TableRow, value string) baseui.View { return baseui.Label(value) }).Width(200))
	}
	v := build()
	table := v.Mount(ctx).(*widgets.TableView)
	defer v.Unmount(ctx, table)
	defer table.SetModel(nil)
	v.Update(ctx, table)
	column, connections := table.Columns()[0], m.connections
	if table.SmoothWheel() || !table.TouchInertia() {
		t.Fatal("表格滚动默认错误")
	}
	build().SmoothWheel(true).TouchInertia(false).Update(ctx, table)
	if !table.SmoothWheel() || table.TouchInertia() || table.Columns()[0] != column || m.connections != connections {
		t.Fatal("滚轮配置重建列／模型，或未转发")
	}
	build().Update(ctx, table)
	if table.SmoothWheel() || !table.TouchInertia() {
		t.Fatal("省略配置未恢复默认")
	}
}

func TestTableViewTextInputFillsCell(t *testing.T) {
	m := newTableBindingModel()
	ctx := new(treeBindingContext)
	v := TableView[string](m, TableColumn("note", "Note", func(_ widgets.TableRow, text string) baseui.View {
		return baseui.TextInput().Text(text)
	}).Width(200))
	table := v.Mount(ctx).(*widgets.TableView)
	defer table.SetModel(nil)
	defer v.Unmount(ctx, table)
	v.Update(ctx, table)
	tableBindingArrange(table)
	check := func(width float32) {
		t.Helper()
		if len(ctx.widgets) != 3 {
			t.Fatalf("unexpected realized editors: %d", len(ctx.widgets))
		}
		for _, widget := range ctx.widgets {
			input := widget.(*gui.TextInput)
			want := geometry.Rect(0, 0, width, 32)
			if input.Rect() != want || input.Parent().Rect() != want {
				t.Fatalf("UI shell must not shrink the editor: input=%v shell=%v want=%v", input.Rect(), input.Parent().Rect(), want)
			}
			if info := input.Snapshot(); info.Role != gui.RoleTextInput || !info.Focusable || info.Text == "" {
				t.Fatal("cell editor lost its own input semantics")
			}
		}
	}
	check(200)
	table.Columns()[0].SetWidth(240)
	tableBindingArrange(table)
	check(240)
	v.Update(ctx, table)
	tableBindingArrange(table)
	check(200)
}

type editingTableRecord struct{ id, text string }
type editingTableModel struct {
	*gui.SliceListModel[editingTableRecord]
}

func (m *editingTableModel) RowID(index int) string { return m.ItemAt(index).id }

// 绑定层保留原编辑器；完整UI协调和真实输入在table_editing窗口程序验证。
func TestTableViewInputAppendsRowWithoutLosingBinding(t *testing.T) {
	m := &editingTableModel{gui.NewSliceListModel([]editingTableRecord{{id: "first"}})}
	ctx := new(treeBindingContext)
	changes := 0
	build := func() *TableViewView[editingTableRecord] {
		return TableView(m, TableColumn("text", "Text", func(_ widgets.TableRow, record editingTableRecord) baseui.View {
			return baseui.TextInput().Text(record.text).OnText(func(text string) {
				changes++
				m.Modify(func(rows []editingTableRecord) []editingTableRecord {
					for i := range rows {
						if rows[i].id == record.id {
							rows[i].text = text
							if i == len(rows)-1 && text != "" {
								rows = append(rows, editingTableRecord{id: "next"})
							}
							break
						}
					}
					return rows
				})
			})
		}).Width(220))
	}
	v := build()
	table := v.Mount(ctx).(*widgets.TableView)
	v.Update(ctx, table)
	host := gui.NewPopover(nil, nil)
	host.SetWidget(table)
	defer host.Destroy()
	defer v.Unmount(ctx, table)
	tableBindingArrange(table)
	var editor *gui.TextInput
	for _, widget := range ctx.widgets {
		editor = widget.(*gui.TextInput)
	}
	focus := host.(gui.EventTarget)
	if editor == nil || !focus.SetFocusedWidget(editor) {
		t.Fatal("未建立首行编辑器及焦点")
	}
	editor.SetText("abcd")
	editor.SetSelection(gui.TextSelection{Anchor: 1, Caret: 3})
	v = build()
	v.Update(ctx, table)
	tableBindingArrange(table)
	if focus.FocusedWidget() != editor || editor.Root() != host || len(ctx.widgets) != 2 || m.ItemsCount() != 2 || changes != 1 ||
		editor.Selection() != (gui.TextSelection{Anchor: 1, Caret: 3}) {
		t.Fatal("追加行或重建丢失原单元格、焦点、选区或重复回调")
	}
	editor.SetText("abcde")
	tableBindingArrange(table)
	if m.ItemsCount() != 2 || changes != 2 || m.ItemAt(0).text != "abcde" || focus.FocusedWidget() != editor {
		t.Fatal("追加后的继续编辑失效或错误重复追加")
	}
	m.Remove(0)
	if focus.FocusedWidget() != table || editor.Root() != nil {
		t.Fatal("真实删除没有释放原绑定并移交焦点")
	}
}

func TestTableViewColumnIdentityAndUncontrolledState(t *testing.T) {
	m := newTableBindingModel()
	ctx := new(treeBindingContext)
	column := func(title string) *TableColumnView[string] {
		return TableColumn("name", title, func(_ widgets.TableRow, text string) baseui.View { return baseui.Label(title + text) })
	}
	v := TableView[string](m, column("old:"))
	table := v.Mount(ctx).(*widgets.TableView)
	defer table.SetModel(nil)
	defer v.Unmount(ctx, table)
	v.Update(ctx, table)
	tableBindingArrange(table)
	c := table.Columns()[0]
	delegate := c.Delegate()
	c.SetWidth(220)
	table.SetSelection([]string{"b"})
	table.SetCurrent("b")
	v = TableView[string](m, column("new:"))
	v.Update(ctx, table)
	tableBindingArrange(table)
	if m.connections != 1 || table.Columns()[0] != c || c.Delegate() != delegate || c.Width() != 220 || table.Current() != "b" || !slices.Equal(table.Selection(), []string{"b"}) {
		t.Fatal("uncontrolled rebuild reset columns/model/state")
	}
	found := false
	for _, w := range ctx.widgets {
		if label, ok := w.(*gui.Label); ok && label.Text() == "new:b" {
			found = true
		}
	}
	if !found {
		t.Fatal("stable delegate used old builder")
	}
	callbacks := 0
	v = TableView[string](m, column("controlled").Width(120).Sortable(true)).Selection([]string{"c"}).Current("a").Sort("name", widgets.SortDescending).OnSelection(func([]string) { callbacks++ })
	v.Update(ctx, table)
	if callbacks != 0 || c.Width() != 120 || table.Current() != "a" || !slices.Equal(table.Selection(), []string{"c"}) {
		t.Fatal("controlled update feedback or wrong state")
	}
	id, order := table.Sort()
	if id != "name" || order != widgets.SortDescending {
		t.Fatal("confirmed sort declaration missing")
	}
	v = TableView[string](m, column("omitted").Sortable(true))
	v.Update(ctx, table)
	if c.Width() != 120 || table.Current() != "a" {
		t.Fatal("removing declaration did not release control")
	}
	m.Set(0, "new")
	if m.deliveries != 1 {
		t.Fatal("duplicate model subscription")
	}
}
func TestTableViewHiddenColumnRetainsDeclaration(t *testing.T) {
	m := newTableBindingModel()
	ctx := new(treeBindingContext)
	column := func(visible bool, prefix string) *TableColumnView[string] {
		return TableColumn("name", "Name", func(_ widgets.TableRow, value string) baseui.View {
			return baseui.Label(prefix + value)
		}).Visible(visible).Sortable(true)
	}
	v := TableView[string](m, column(true, "before:"))
	table := v.Mount(ctx).(*widgets.TableView)
	defer table.SetModel(nil)
	defer v.Unmount(ctx, table)
	v.Update(ctx, table)
	tableBindingArrange(table)
	c := table.Columns()[0]
	c.SetWidth(220)
	table.SetSort("name", widgets.SortAscending)
	v = TableView[string](m, column(false, "hidden:"))
	v.Update(ctx, table)
	tableBindingArrange(table)
	if c.Visible() || table.Columns()[0] != c || c.Width() != 220 || len(ctx.widgets) != 0 || len(ctx.State().(*tableState[string]).columns) != 1 {
		t.Fatal("隐藏列删除了协调状态、列宽或保留了声明子树")
	}
	if id, order := table.Sort(); id != "name" || order != widgets.SortAscending {
		t.Fatal("隐藏声明清除了排序状态")
	}
	v = TableView[string](m, column(true, "after:"))
	v.Update(ctx, table)
	tableBindingArrange(table)
	if !c.Visible() || table.Columns()[0] != c || c.Width() != 220 || m.connections != 1 || len(ctx.widgets) != 3 {
		t.Fatal("重新显示列重装了模型或列配置")
	}
	for _, widget := range ctx.widgets {
		if label := widget.(*gui.Label); label.Text() != "after:a" && label.Text() != "after:b" && label.Text() != "after:c" {
			t.Fatal("恢复列没有使用最新的单元格声明")
		}
	}
}

func TestTableViewExpansionBindingPreservesBaseWidth(t *testing.T) {
	m := newTableBindingModel()
	ctx := new(treeBindingContext)
	resizes := 0
	column := func(expand bool) *TableColumnView[string] {
		return TableColumn[string]("name", "Name", nil).Expand(expand).OnResize(func(float32) { resizes++ })
	}
	v := TableView[string](m, column(true))
	table := v.Mount(ctx).(*widgets.TableView)
	defer table.SetModel(nil)
	defer v.Unmount(ctx, table)
	v.Update(ctx, table)
	tableBindingArrange(table)
	c := table.Columns()[0]
	if !c.Expand() || c.Width() != 160 || table.Snapshot().Children[0].Bounds.Width <= c.Width() || resizes != 0 {
		t.Fatal("声明伸展未生效或自动分配产生了 Resize")
	}
	c.SetWidth(180)
	v = TableView[string](m, column(true))
	v.Update(ctx, table)
	tableBindingArrange(table)
	if table.Columns()[0] != c || c.Width() != 180 || resizes != 0 || m.connections != 1 {
		t.Fatal("重建改写了基础宽度、列身份或模型订阅")
	}
	v = TableView[string](m, column(false))
	v.Update(ctx, table)
	tableBindingArrange(table)
	if c.Expand() || table.Snapshot().Children[0].Bounds.Width != 180 || resizes != 0 {
		t.Fatal("取消伸展后没有使用保留的基础宽度")
	}
}

func TestTableViewColumnRemovalReorderAndModelReplacement(t *testing.T) {
	m, next := newTableBindingModel(), newTableBindingModel()
	ctx := new(treeBindingContext)
	column := func(id string) *TableColumnView[string] {
		return TableColumn(id, id, func(_ widgets.TableRow, text string) baseui.View { return baseui.Label(text) })
	}
	v := TableView[string](m, column("one"), column("two"))
	table := v.Mount(ctx).(*widgets.TableView)
	defer table.SetModel(nil)
	defer v.Unmount(ctx, table)
	v.Update(ctx, table)
	tableBindingArrange(table)
	old := table.Columns()
	v = TableView[string](m, column("two"), column("one"))
	v.Update(ctx, table)
	tableBindingArrange(table)
	if table.Columns()[0] != old[1] || table.Columns()[1] != old[0] {
		t.Fatal("column reorder did not preserve ID identity")
	}
	if len(ctx.widgets) != 6 {
		t.Fatal("cell subtrees unexpectedly recreated/leaked")
	}
	v = TableView[string](m, column("one"))
	v.Update(ctx, table)
	tableBindingArrange(table)
	if len(ctx.widgets) != 3 || len(ctx.State().(*tableState[string]).columns) != 1 {
		t.Fatal("removed column retained declarative content/state")
	}
	table.SetCurrent("b")
	table.SetSelection([]string{"b"})
	v = TableView[string](next, column("one")).Current("c").Selection([]string{"c"})
	v.Update(ctx, table)
	if next.connections != 1 || table.Current() != "c" || !slices.Equal(table.Selection(), []string{"c"}) {
		t.Fatal("new model not installed before controlled state")
	}
	m.Set(0, "old")
	next.Set(0, "fresh")
	if m.deliveries != 0 || next.deliveries != 1 {
		t.Fatal("old subscription retained")
	}
	v = TableView[string](nil)
	v.Update(ctx, table)
	next.Set(1, "detached")
	if table.Model() != nil || table.Current() != "" || len(table.Columns()) != 0 || next.deliveries != 1 {
		t.Fatal("nil model/zero columns did not clear")
	}
}

type tableBindingHost struct{ widget, focus gui.Widget }

func (h *tableBindingHost) Widget() gui.Widget                 { return h.widget }
func (h *tableBindingHost) FocusedWidget() gui.Widget          { return h.focus }
func (h *tableBindingHost) SetFocusedWidget(w gui.Widget) bool { h.focus = w; return true }
func TestTableViewResizeUsesLatestCallbackAndDisconnects(t *testing.T) {
	m := newTableBindingModel()
	ctx := new(treeBindingContext)
	first, latest := 0, 0
	v := TableView[string](m, TableColumn[string]("name", "Name", nil).OnResize(func(float32) { first++ }))
	table := v.Mount(ctx).(*widgets.TableView)
	defer table.SetModel(nil)
	v.Update(ctx, table)
	tableBindingArrange(table)
	v = TableView[string](m, TableColumn[string]("name", "Name", nil).OnResize(func(float32) { latest++ }))
	v.Update(ctx, table)
	tableBindingArrange(table)
	host, d := &tableBindingHost{widget: table}, new(gui.EventDispatcher)
	dispatch := func(kind events.EventType, x float32) {
		buttons := events.PointerButtonLeftDown
		if kind == events.PointerUp {
			buttons = 0
		}
		if err := d.DispatchEvent(host, events.PointerEvent{EventType: kind, Position: geometry.Point{X: x, Y: 16}, Button: events.PointerButtonLeft, Buttons: buttons}); err != nil {
			t.Fatal(err)
		}
	}
	dispatch(events.PointerDown, 156)
	dispatch(events.PointerMove, 186)
	dispatch(events.PointerUp, 186)
	if first != 0 || latest != 1 || table.Columns()[0].Width() != 190 {
		t.Fatalf("resize latest callback: first=%d latest=%d width=%g", first, latest, table.Columns()[0].Width())
	}
	v = TableView[string](m, TableColumn[string]("name", "Name", nil).Width(200).OnResize(func(float32) { latest++ }))
	v.Update(ctx, table)
	if latest != 1 {
		t.Fatal("declarative width emitted user callback")
	}
	v.Unmount(ctx, table)
	tableBindingArrange(table)
	dispatch(events.PointerDown, 196)
	dispatch(events.PointerMove, 216)
	dispatch(events.PointerUp, 216)
	if latest != 1 {
		t.Fatal("unmounted binding retained user signal")
	}
}

type tableBindingValue struct {
	*tableBindingModel
	payload any
}

func TestTableViewValueModelsReinstallWithoutComparison(t *testing.T) {
	for _, payload := range []any{1, []int{1}, map[string]int{"a": 1}, func() {}} {
		m := tableBindingValue{newTableBindingModel(), payload}
		ctx := new(treeBindingContext)
		v := TableView[string](m, TableColumn[string]("name", "Name", nil))
		table := v.Mount(ctx).(*widgets.TableView)
		v.Update(ctx, table)
		table.SetCurrent("b")
		v.Update(ctx, table)
		if m.connections != 2 || table.Current() != "" {
			t.Fatal("value model guessed identity instead of reinstalling")
		}
		v.Unmount(ctx, table)
		table.SetModel(nil)
	}
}

// 受控OnResize写回及普通重建都保留手调实际分配，不另建声明式调整状态机。
func TestTableViewControlledResizeKeepsAllocation(t *testing.T) {
	m, ctx := newTableBindingModel(), new(treeBindingContext)
	widths := map[string]float32{"name": 200, "size": 200, "description": 200}
	notifications := map[string]int{}
	build := func() *TableViewView[string] {
		columns := make([]*TableColumnView[string], 0, 3)
		for _, id := range []string{"name", "size", "description"} {
			columns = append(columns, TableColumn[string](id, id, nil).Width(widths[id]).OnResize(func(w float32) { widths[id] = w; notifications[id]++ }))
		}
		return TableView[string](m, columns...)
	}
	v := build()
	table := v.Mount(ctx).(*widgets.TableView)
	defer table.SetModel(nil)
	defer v.Unmount(ctx, table)
	v.Update(ctx, table)
	arrange := func() {
		size := geometry.Size{Width: 320, Height: 180}
		table.Measure(layout.Tight(size))
		table.Arrange(geometry.Rectangle{Size: size})
	}
	arrange()
	columns := table.Columns()
	host, d := &tableBindingHost{widget: table}, new(gui.EventDispatcher)
	for _, index := range []int{1, 2} {
		before := table.Snapshot()
		bounds := before.Children[index].Bounds
		x := bounds.X + bounds.Width - 4
		for _, step := range []struct {
			kind  events.EventType
			delta float32
		}{{events.PointerDown, 0}, {events.PointerMove, 12}, {events.PointerUp, 12}} {
			buttons := events.PointerButtonLeftDown
			if step.kind == events.PointerUp {
				buttons = 0
			}
			if err := d.DispatchEvent(host, events.PointerEvent{EventType: step.kind, Position: geometry.Point{X: x + step.delta, Y: 16}, Button: events.PointerButtonLeft, Buttons: buttons}); err != nil {
				t.Fatal(err)
			}
			v = build()
			v.Update(ctx, table)
			arrange()
		}
		after := table.Snapshot()
		for i := 0; i <= index; i++ {
			want := before.Children[i].Bounds.Width
			if i == index {
				want += 12
			}
			if math.Abs(float64(after.Children[i].Bounds.Width-want)) > .001 || table.Columns()[i] != columns[i] {
				t.Fatalf("受控重建改变列%d身份或分配：%g，预期%g", i, after.Children[i].Bounds.Width, want)
			}
		}
	}
	if notifications["name"] != 0 || notifications["size"] != 1 || notifications["description"] != 1 || m.connections != 1 {
		t.Fatalf("额外通知或订阅：%v/%d", notifications, m.connections)
	}
}

// 声明式重建不能把自动收缩后的实际宽度写回基础配置或发出用户调整通知。
func TestTableViewShrinkBindingPreservesUserWidth(t *testing.T) {
	m := newTableBindingModel()
	ctx := new(treeBindingContext)
	resizes := 0
	build := func(protect bool) *TableViewView[string] {
		column := TableColumn[string]("name", "Name", nil).MinWidth(80).OnResize(func(float32) { resizes++ })
		if protect {
			column.Shrink(false)
		}
		return TableView[string](m, column)
	}
	v := build(false)
	table := v.Mount(ctx).(*widgets.TableView)
	defer table.SetModel(nil)
	defer v.Unmount(ctx, table)
	v.Update(ctx, table)
	c := table.Columns()[0]
	c.SetWidth(200)
	for _, step := range []struct {
		width   float32
		protect bool
	}{{120, false}, {40, false}, {320, false}, {120, false}, {120, true}, {120, false}, {320, false}} {
		width := step.width
		v = build(step.protect)
		v.Update(ctx, table)
		size := geometry.Size{Width: width, Height: 180}
		table.Measure(layout.Tight(size))
		table.Arrange(geometry.Rectangle{Size: size})
		allocated := table.Snapshot().Children[0].Bounds.Width
		if c.Width() != 200 || table.Columns()[0] != c || resizes != 0 || m.connections != 1 {
			t.Fatal("自动收缩/重建改变基础宽度、列身份、用户信号或订阅")
		}
		if c.Shrink() == step.protect {
			t.Fatal("显式关闭或省略 Shrink 未协调到列配置")
		}
		if step.protect {
			if allocated != 200 || table.Snapshot().MaxScrollX <= 0 {
				t.Fatal("关闭收缩后应保留基础宽度并横滚")
			}
			continue
		}
		if width == 40 && allocated != 80 || width == 120 && (allocated < 80 || allocated >= 120) || width == 320 && allocated != 200 {
			t.Fatalf("视口%g时实际列宽%g未遵守下限/恢复规则", width, allocated)
		}
	}
}

func TestTableViewLoadingOptionsReconcileWithoutReinstall(t *testing.T) {
	model, ctx := newTableBindingModel(), new(treeBindingContext)
	build := func() *TableViewView[string] {
		return TableView(model, TableColumn[string]("value", "Value", nil))
	}
	v := build().AutoLoad(false).PrefetchDistance(120)
	table := v.Mount(ctx).(*widgets.TableView)
	defer table.SetModel(nil)
	defer v.Unmount(ctx, table)
	v.Update(ctx, table)
	column := table.Columns()[0]
	if table.AutoLoad() || table.PrefetchDistance() != 120 {
		t.Fatal("声明没有转发表体加载配置")
	}
	build().Update(ctx, table)
	if !table.AutoLoad() || table.PrefetchDistance() != 0 || table.Columns()[0] != column || model.connections != 1 {
		t.Fatal("省略加载配置未恢复默认，或改变列与模型身份")
	}
	v.Unmount(ctx, table)
	if table.AutoLoad() {
		t.Fatal("声明式会话卸载后仍允许表格取数")
	}
}
