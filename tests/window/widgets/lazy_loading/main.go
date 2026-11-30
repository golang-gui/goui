// 列表、表格和树按需加载的真实窗口验收。
// 环境：Linux/X11（记录 WM）、Windows 或 macOS，记录后端和缩放。
// 启动：go run ./tests/window/widgets/lazy_loading；-gui 使用命令式入口。
// GOUI_PLAT_PAINTER=software/opengl/direct2d、GOUI_PLAT_SCALE=1/2。
// 初始：三个空模型，约 180 ms 一批，每批 8 行，最多 5 批；预取距离 60 DIP。
// 首屏自动补满，状态区显示已加载条数、请求数、等待、失败和空批次数。
//
// 操作及逐项预期：
//  1. 等首屏请求完成，状态中的请求数停止增长。三个区域均有实际记录和滚动条。
//     点击 Snapshot，逐项检查已加载数量与语义快照一致，输出 ASSERT PASS。
//  2. 分别滚轮滚到底、拖动滚动条到底；表格聚焦后按 End，树展开分支后按 End。
//     状态先显示 loading，下一批追加后已有选择和当前位置保留。
//  3. Toggle auto 关闭后，Reveal last、滚轮和窗口放大均不增加请求。
//     重新启用后按最终视口自动续读。Rebuild 保留三个模型、已加载数量和位置。
//  4. 点击 Fail next，再 Reveal last 或滚到底。相应区域出现 failed，已有数据仍可使用。
//     持续滚动或 Rebuild 不重试；点击 Retry 后从原游标请求并恢复追加。
//  5. Reset 后等待首屏稳定，点击 Empty next，再 Reveal last。
//     空批次计数增加并推进游标，数据数量不增加；状态通知仍允许继续取得后续批次。
//  6. 展开树的任一分支，子项分页独立于顶层分页。展开后代再向其末尾滚动，
//     父分支在展开区段的末尾续读，后面的兄弟节点保留。等待中折叠不强制重开。
//  7. 请求等待中 Reset，然后重复操作；旧计时器结果不得进入新数据。
//     缩窄、放大窗口及 1x/2x 下重复首屏和预取；读完后请求数停止。
//
// GUI 和 UI 两个入口均验收。平台差异：原生滚轮单位和标题栏不同。
// 副作用：仅内存、窗口、GUI 计时器和日志。Reset 复位；关闭窗口退出。
package main

import (
	"flag"
	"fmt"
	"log"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/theme/modern"
	"github.com/golang-gui/goui/ui"
	"github.com/golang-gui/goui/widgets"
	wui "github.com/golang-gui/goui/widgets/ui"
)

type page struct {
	cursor, requests, empty int
	pending, failed         bool
	timer                   *gui.Timer
}

func (p *page) text() string {
	state := "ready"
	if p.cursor == 5 {
		state = "done"
	}
	if p.pending {
		state = "loading"
	}
	if p.failed {
		state = "failed"
	}
	return fmt.Sprintf("pages=%d requests=%d empty=%d %s", p.cursor, p.requests, p.empty, state)
}

func schedule(p *page, done func()) {
	p.pending = true
	p.requests++
	p.timer = gui.App.NewTimer()
	p.timer.ConnectTimeout(func() {
		p.pending = false
		done()
	})
	if err := p.timer.StartOnce(180 * time.Millisecond); err != nil {
		log.Fatal(err)
	}
}

type itemsModel struct {
	items               []int
	state               page
	failNext, emptyNext bool
	changed             signal.Signal1[gui.ListChange]
	update              func()
}

func (m *itemsModel) ItemsCount() int        { return len(m.items) }
func (m *itemsModel) ItemAt(index int) int   { return m.items[index] }
func (m *itemsModel) RowID(index int) string { return fmt.Sprint(m.items[index]) }
func (m *itemsModel) ConnectItems(fn func()) signal.Handle {
	return m.changed.Connect(func(gui.ListChange) { fn() })
}
func (m *itemsModel) ConnectItemsChanged(fn func(gui.ListChange)) signal.Handle {
	return m.changed.Connect(fn)
}
func (m *itemsModel) CanRequestItems() bool {
	return !m.state.pending && !m.state.failed && m.state.cursor < 5
}
func (m *itemsModel) RequestItems() {
	if !m.CanRequestItems() {
		return
	}
	fail, empty := m.failNext, m.emptyNext
	m.failNext, m.emptyNext = false, false
	schedule(&m.state, func() {
		before := len(m.items)
		if fail {
			m.state.failed = true
		} else {
			if empty {
				m.state.empty++
			} else {
				for i := range 8 {
					m.items = append(m.items, m.state.cursor*8+i)
				}
			}
			m.state.cursor++
		}
		m.changed.Emit(gui.ListChange{Position: before, Added: len(m.items) - before})
		m.update()
	})
	m.update()
}
func (m *itemsModel) reset() {
	if m.state.timer != nil {
		m.state.timer.Stop()
	}
	m.state, m.items = page{}, nil
	m.failNext, m.emptyNext = false, false
	m.changed.Emit(gui.ListChange{Reset: true})
}
func (m *itemsModel) retry() {
	m.state.failed = false
	m.changed.Emit(gui.ListChange{})
}

type treeModel struct {
	*widgets.TreeStore[string]
	pages               map[string]*page
	failNext, emptyNext bool
	update              func()
	changed             signal.Signal0
}

func (m *treeModel) state(id string) *page {
	if p := m.pages[id]; p != nil {
		return p
	}
	p := new(page)
	m.pages[id] = p
	return p
}
func (m *treeModel) CanRequestChildren(id string) bool {
	p := m.pages[id]
	return p == nil || (!p.pending && !p.failed && p.cursor < 5)
}
func (m *treeModel) RequestChildren(id string) {
	if !m.CanRequestChildren(id) {
		return
	}
	p := m.state(id)
	fail, empty := m.failNext, m.emptyNext
	m.failNext, m.emptyNext = false, false
	schedule(p, func() {
		m.Modify(func(store *widgets.TreeStore[string]) {
			if fail {
				p.failed = true
			} else {
				if empty {
					p.empty++
				} else {
					for i := range 8 {
						child := fmt.Sprintf("%s/%d", id, p.cursor*8+i)
						store.Append(id, child, child)
						// 顶层项和第一层子项还可展开，后续为普通叶子。
						store.SetExpandable(child, len(id) < 3)
					}
				}
				p.cursor++
			}
			// 每批同时更新父节点数据，覆盖无新增子项的状态通知。
			if id != "" {
				store.Set(id, id+" · "+p.text())
			}
		})
		if id == "" && (fail || empty) {
			// 根没有对应节点；普通模型通知携带根的可加载状态。
			m.changed.Emit()
		}
		m.update()
	})
	m.update()
}

func (m *treeModel) summary() string {
	total := *m.state("")
	total.requests, total.empty = 0, 0
	total.pending, total.failed = false, false
	for _, state := range m.pages {
		total.requests += state.requests
		total.empty += state.empty
		total.pending = total.pending || state.pending
		total.failed = total.failed || state.failed
	}
	return total.text()
}

func (m *treeModel) reset() {
	for _, p := range m.pages {
		if p.timer != nil {
			p.timer.Stop()
		}
	}
	m.pages = make(map[string]*page)
	m.failNext, m.emptyNext = false, false
	m.Modify(func(store *widgets.TreeStore[string]) {
		for _, id := range store.Children("") {
			store.Remove(id)
		}
	})
}

func (m *treeModel) ConnectItems(fn func()) signal.Handle {
	return signal.Handles{m.TreeStore.ConnectItems(fn), m.changed.Connect(fn)}
}

type probe struct {
	list, table *itemsModel
	tree        *treeModel
	auto        bool
	update      func()
	reveal      func()
	snapshot    func()
}

func newProbe() *probe {
	p := &probe{auto: true}
	update := func() {
		if p.update != nil {
			p.update()
		}
	}
	p.list, p.table = &itemsModel{update: update}, &itemsModel{update: update}
	p.tree = &treeModel{TreeStore: widgets.NewTreeStore[string](), pages: make(map[string]*page), update: update}
	return p
}
func (p *probe) status() string {
	return fmt.Sprintf("Auto=%t\nList %d rows · %s\nTable %d rows · %s\nTree %d roots · %s",
		p.auto, p.list.ItemsCount(), p.list.state.text(), p.table.ItemsCount(), p.table.state.text(), len(p.tree.Children("")), p.tree.summary())
}
func (p *probe) actions() []struct {
	title string
	run   func()
} {
	return []struct {
		title string
		run   func()
	}{
		{"Toggle auto", func() {
			p.auto = !p.auto
			p.update()
		}},
		{"Reveal last", func() { p.reveal() }},
		{"Fail next", func() { p.list.failNext, p.table.failNext, p.tree.failNext = true, true, true }},
		{"Empty next", func() { p.list.emptyNext, p.table.emptyNext, p.tree.emptyNext = true, true, true }},
		{"Retry", func() {
			p.list.retry()
			p.table.retry()
			for _, state := range p.tree.pages {
				state.failed = false
			}
			p.tree.changed.Emit()
			p.update()
		}},
		{"Reset", func() {
			p.list.reset()
			p.table.reset()
			p.tree.reset()
			p.tree.changed.Emit()
			p.update()
		}},
		{"Rebuild", func() { p.update() }},
		{"Snapshot", func() { p.snapshot() }},
	}
}

func check(p *probe, list *gui.ListView, table *widgets.TableView, tree *widgets.TreeView) {
	l, t, r := list.Snapshot(), table.Snapshot(), tree.Snapshot()
	var countChildren func(string) int
	countChildren = func(parent string) int {
		children := p.tree.Children(parent)
		count := len(children)
		for _, id := range children {
			if tree.Expanded(id) {
				count += countChildren(id)
			}
		}
		return count
	}
	expectedTreeCount := countChildren("")
	if l.ItemCount != p.list.ItemsCount() || t.ItemCount != p.table.ItemsCount() ||
		r.ItemCount != expectedTreeCount || r.ItemCount < len(r.Children) || l.Role != gui.RoleList || t.Role != widgets.RoleTable || r.Role != widgets.RoleTree {
		panic("按需加载的已加载数量或语义边界错误")
	}
	fmt.Printf("ASSERT PASS list=%d table=%d tree-visible-order=%d\n%s\n", l.ItemCount, t.ItemCount, r.ItemCount, p.status())
}

type treeDelegate struct{ tree *widgets.TreeView }
type treeContent struct {
	*widgets.TreeExpander
	id string
}

func (d *treeDelegate) Setup() gui.Widget {
	content := &treeContent{TreeExpander: widgets.NewTreeExpander()}
	content.SetChild(gui.NewLabel(""))
	content.ConnectToggle(func() {
		if content.id != "" {
			d.tree.SetExpanded(content.id, !d.tree.Expanded(content.id))
		}
	})
	return content
}
func (d *treeDelegate) Bind(row widgets.TreeRow, widget gui.Widget) {
	content := widget.(*treeContent)
	content.id = row.ID
	content.SetDepth(row.Depth)
	content.SetExpandable(row.Expandable)
	content.SetExpanded(row.Expanded)
	content.Child().(*gui.Label).SetText(d.tree.Model().(*treeModel).Item(row.ID))
}
func (*treeDelegate) Unbind(_ widgets.TreeRow, widget gui.Widget) {
	widget.(*treeContent).id = ""
}

type listDelegate struct{ model *itemsModel }

func (*listDelegate) Setup() gui.Widget {
	label := gui.NewLabel("")
	label.SetMinSize(geometry.Size{Height: 30})
	return label
}
func (d *listDelegate) Bind(index int, widget gui.Widget) {
	widget.(*gui.Label).SetText(fmt.Sprintf("Item %02d", d.model.ItemAt(index)))
}
func (*listDelegate) Unbind(int, gui.Widget) {}

type cellDelegate struct{ model *itemsModel }

func (*cellDelegate) Setup() gui.Widget { return gui.NewLabel("") }
func (d *cellDelegate) Bind(row widgets.TableRow, widget gui.Widget) {
	widget.(*gui.Label).SetText(fmt.Sprintf("Record %02d", d.model.ItemAt(row.Index)))
}
func (*cellDelegate) Unbind(widgets.TableRow, gui.Widget) {}

func runGUI() error {
	app, err := gui.NewApplication("org.golang-gui.LazyLoading.GUI")
	if err != nil {
		return err
	}
	app.SetStyleSheet(modern.Sheet(modern.Options{}))
	window, err := app.NewWindow(&gui.WindowOptions{Size: geometry.Size{Width: 1100, Height: 700}})
	if err != nil {
		return err
	}
	defer window.Destroy()
	if err = window.SetTitle("GOUI Lazy Loading GUI"); err != nil {
		return err
	}
	p := newProbe()
	list := gui.NewListView()
	list.SetModel(p.list)
	list.SetDelegate(&listDelegate{p.list})
	list.SetPrefetchDistance(60)
	listScroll := gui.NewScrollView()
	listScroll.SetChild(list)
	table := widgets.NewTableView()
	column := widgets.NewTableColumn("record", "Record")
	column.SetExpand(true)
	column.SetDelegate(&cellDelegate{p.table})
	table.SetColumns(column)
	table.SetModel(p.table)
	table.SetPrefetchDistance(60)
	tree := widgets.NewTreeView()
	tree.SetModel(p.tree)
	tree.SetDelegate(&treeDelegate{tree})
	tree.SetPrefetchDistance(60)
	treeScroll := gui.NewScrollView()
	treeScroll.SetChild(tree)
	status := gui.NewLabel(p.status())
	p.update = func() {
		list.SetAutoLoad(p.auto)
		table.SetAutoLoad(p.auto)
		tree.SetAutoLoad(p.auto)
		status.SetText(p.status())
	}
	p.reveal = func() {
		list.Reveal(p.list.ItemsCount() - 1)
		if n := p.table.ItemsCount(); n > 0 {
			table.Reveal(p.table.RowID(n - 1))
		}
		if roots := p.tree.Children(""); len(roots) > 0 {
			tree.Reveal(roots[len(roots)-1])
		}
	}
	p.snapshot = func() { check(p, list, table, tree) }
	toolbar := gui.NewLinearBox(layout.DirectionHorizontal)
	toolbar.SetSpacing(8)
	for _, action := range p.actions() {
		button := gui.NewButton()
		button.SetChild(gui.NewLabel(action.title))
		button.ConnectClicked(action.run)
		toolbar.AddChild(button)
	}
	body := gui.NewLinearBox(layout.DirectionHorizontal)
	body.SetSpacing(12)
	body.SetCrossAlign(layout.CrossStretch)
	body.SetMainWeight(1)
	for _, content := range []gui.Widget{listScroll, table, treeScroll} {
		content.SetMainWeight(1)
		content.SetMinSize(geometry.Size{Width: 340})
		content.SetMaxSize(geometry.Size{Width: 340})
		body.AddChild(content)
	}
	root := gui.NewLinearBox(layout.DirectionVertical)
	root.SetSpacing(8)
	root.SetCrossAlign(layout.CrossStretch)
	root.SetPadding(geometry.Insets{Left: 12, Top: 12, Right: 12, Bottom: 12})
	root.AddChild(toolbar)
	root.AddChild(status)
	root.AddChild(body)
	window.SetWidget(root)
	if err = window.Show(); err != nil {
		return err
	}
	app.Run()
	return nil
}

func runUI() error {
	p := newProbe()
	return ui.Run("org.golang-gui.LazyLoading.UI", func(app ui.App) ui.RootView {
		p.update = app.RequestUpdate
		p.reveal = func() {
			list := app.FindWidget("paging", "list").(*gui.ListView)
			table := app.FindWidget("paging", "table").(*widgets.TableView)
			tree := app.FindWidget("paging", "tree").(*widgets.TreeView)
			list.Reveal(p.list.ItemsCount() - 1)
			if n := p.table.ItemsCount(); n > 0 {
				table.Reveal(p.table.RowID(n - 1))
			}
			if roots := p.tree.Children(""); len(roots) > 0 {
				tree.Reveal(roots[len(roots)-1])
			}
		}
		p.snapshot = func() {
			check(p, app.FindWidget("paging", "list").(*gui.ListView), app.FindWidget("paging", "table").(*widgets.TableView), app.FindWidget("paging", "tree").(*widgets.TreeView))
		}
		var buttons []ui.View
		for _, action := range p.actions() {
			buttons = append(buttons, ui.Button(action.title).OnClick(action.run))
		}
		list := ui.ListView[int](p.list, func(_ int, value int) ui.View {
			return ui.Label(fmt.Sprintf("Item %02d", value)).MinHeight(30)
		}).ID("list").AutoLoad(p.auto).PrefetchDistance(60)
		column := wui.TableColumn[int]("record", "Record", func(_ widgets.TableRow, value int) ui.View {
			return ui.Label(fmt.Sprintf("Record %02d", value))
		}).Expand(true)
		table := wui.TableView(p.table, column).ID("table").AutoLoad(p.auto).PrefetchDistance(60).
			MinWidth(340).MaxWidth(340).MainWeight(1)
		tree := wui.TreeView(p.tree, func(_ widgets.TreeRow, value string) ui.View {
			return ui.Label(value)
		}).ID("tree").AutoLoad(p.auto).PrefetchDistance(60)
		return ui.Root().StyleSheet(modern.Sheet(modern.Options{})).Windows(
			ui.Window("paging").Title("GOUI Lazy Loading UI").Size(1100, 700).Content(
				ui.VBox(
					ui.HBox(buttons...).Spacing(8),
					ui.Label(p.status()),
					ui.HBox(
						ui.ScrollView(list).MinWidth(340).MaxWidth(340).MainWeight(1),
						table,
						ui.ScrollView(tree).MinWidth(340).MaxWidth(340).MainWeight(1),
					).Spacing(12).CrossAlign(layout.CrossStretch).MainWeight(1),
				).Spacing(8).CrossAlign(layout.CrossStretch).Padding(12),
			),
		)
	})
}

func main() {
	imperative := flag.Bool("gui", false, "使用命令式 GUI")
	flag.Parse()
	var err error
	if *imperative {
		err = runGUI()
	} else {
		err = runUI()
	}
	if err != nil {
		log.Fatal(err)
	}
}
