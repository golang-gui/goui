package widgets

import (
	"math"
	"slices"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/style"
)

const (
	RoleTable        gui.Role = "table"
	RoleColumnHeader gui.Role = "columnheader"
	RoleTableRow     gui.Role = "row"
	RoleTableCell    gui.Role = "cell"
)

// TableView is a record table with a fixed header and an internal, dual-axis
// ScrollView. It realizes only visible rows. Methods are GUI-thread-affine.
type TableView struct {
	gui.WidgetBase
	model                         TableModel
	modelHandle                   signal.Handle
	columns                       []*TableColumn
	visibleColumns                []*TableColumn
	columnX                       []float32
	columnWidth                   float32
	columnViewportWidth           float32
	columnViewportKnown           bool
	columnLayoutSize              geometry.Size
	columnResize                  *tableColumnResizeState
	rowIDs                        []string
	indices                       map[string]int
	selected                      map[string]bool
	current, anchor               string
	mode                          SelectionMode
	sortColumn                    string
	sortOrder                     SortOrder
	list                          *gui.ListView
	body                          *tableBody
	scroll                        *gui.ScrollView
	headerViewport                *tableHeaderViewport
	headerRow                     *gui.WidgetBase
	headers                       map[*TableColumn]*tableHeader
	realized                      map[string]*tableRow
	revision                      uint64
	synchronizing, syncPending    bool
	items                         signal.Signal1[gui.ListChange]
	selection                     signal.Signal2[[]string, uint64]
	currentSignal                 signal.Signal2[string, uint64]
	activate                      signal.Signal2[string, uint64]
	sortRequest                   signal.Signal3[string, SortOrder, uint64]
	menuQuery                     signal.Signal2[tableMenuQuery, uint64]
	menuError                     signal.Signal1[error]
	menu                          *gui.PopoverMenu
	menuID, menuPending, revealID string
}

func NewTableView() *TableView {
	v := &TableView{indices: make(map[string]int), selected: make(map[string]bool),
		headers: make(map[*TableColumn]*tableHeader), realized: make(map[string]*tableRow)}
	v.SetFocusable(true)
	v.SetMainWeight(1)
	v.headerViewport, v.headerRow = &tableHeaderViewport{view: v}, new(gui.WidgetBase)
	v.headerViewport.SetLayoutManager(layout.NewFillLayout())
	v.headerViewport.AddChild(v.headerViewport, v.headerRow)
	v.headerRow.SetLayoutManager(&tableHeaderLayout{view: v})
	v.list = gui.NewListView()
	v.list.SetModel(&tableListModel{view: v})
	v.list.SetDelegate(&tableListDelegate{view: v})
	v.body = &tableBody{view: v}
	v.body.WidgetBase.AddChild(v.body, v.list)
	v.scroll = gui.NewScrollView()
	v.scroll.SetStyleName(v.styleName())
	v.scroll.SetChild(v.body)
	v.WidgetBase.AddChild(v, v.headerViewport)
	v.WidgetBase.AddChild(v, v.scroll)
	v.SetLayoutManager(&tableLayout{view: v})
	keys := gui.NewKeyEventController()
	keys.SetPhase(gui.PhaseTarget)
	keys.ConnectKeyDown(v.keyDown)
	v.AddEventController(keys)
	blank := gui.NewClickEventController()
	blank.ConnectClicked(func(ctx gui.EventContext, _ gui.ClickInfo) {
		ctx.StopPropagation()
		v.SetSelection(nil)
	})
	v.body.AddEventController(blank)
	menu := gui.NewContextMenuEventController()
	menu.ConnectRequest(v.contextMenuRequested)
	v.body.AddEventController(menu)
	// Keyboard menu requests target the focused table, not its body.
	keyboardMenu := gui.NewContextMenuEventController()
	keyboardMenu.SetPhase(gui.PhaseTarget)
	keyboardMenu.ConnectRequest(func(ctx gui.EventContext, inputInfo gui.ContextMenuInfo) {
		if !inputInfo.HasPosition {
			v.contextMenuRequested(ctx, inputInfo)
		}
	})
	v.AddEventController(keyboardMenu)
	v.list.ConnectRevealed(func(index int) {
		if target, ok := v.indices[v.revealID]; ok && target == index {
			v.revealID = ""
		}
	})
	v.ConnectFocused(func(bool) { v.RequestPaint() })
	v.ConnectMount(func() {
		if v.model != nil && v.modelHandle == nil {
			v.connectModel()
			v.modelChanged()
		}
		v.Refresh()
	})
	v.ConnectUnmount(func() {
		v.revision++
		v.invalidateColumnResize()
		v.revealID = ""
		if v.modelHandle != nil {
			v.modelHandle.Disconnect()
			v.modelHandle = nil
		}
		v.closeMenu()
		if v.menu != nil {
			v.menu.SetMenu(nil)
			v.menu = nil
		}
		if v.Destroyed() {
			for _, c := range v.columns {
				if c.owner == v {
					c.owner = nil
				}
			}
		}
	})
	return v
}

// TouchInertia reports whether direct-touch scrolling decelerates on release.
func (v *TableView) TouchInertia() bool { return v.scroll.TouchInertia() }

// SetTouchInertia controls local inertia, independently of native momentum.
func (v *TableView) SetTouchInertia(enabled bool) { v.scroll.SetTouchInertia(enabled) }

// SmoothWheel reports whether the body animates unphased Step wheel input.
func (v *TableView) SmoothWheel() bool { return v.scroll.SmoothWheel() }

// SetSmoothWheel configures the body's wheel presentation without changing
// selection, columns or the independently owned external scroll clients.
func (v *TableView) SetSmoothWheel(enabled bool) { v.scroll.SetSmoothWheel(enabled) }

// HScrollBarOptions returns the normalized built-in horizontal bar options.
func (v *TableView) HScrollBarOptions() gui.ScrollBarOptions {
	return v.scroll.HScrollBarOptions()
}

// AutoLoad reports whether the body can request more items from its model.
func (v *TableView) AutoLoad() bool { return v.list.AutoLoad() }

// SetAutoLoad enables viewport-driven loading without canceling model-owned work.
func (v *TableView) SetAutoLoad(enabled bool) { v.list.SetAutoLoad(enabled) }

// PrefetchDistance returns the body's vertical prefetch distance in DIP.
func (v *TableView) PrefetchDistance() float32 { return v.list.PrefetchDistance() }

// SetPrefetchDistance uses the actual body viewport, excluding the header and
// scrollbar slots. The default is zero; negative and non-finite values become zero.
func (v *TableView) SetPrefetchDistance(distance float32) { v.list.SetPrefetchDistance(distance) }

// SetHScrollBarOptions configures horizontal bar layout without changing column
// base widths or emitting user resize notifications.
func (v *TableView) SetHScrollBarOptions(options gui.ScrollBarOptions) {
	before := v.scroll.HScrollBarOptions()
	v.scroll.SetHScrollBarOptions(options)
	if !v.Destroyed() && before != v.scroll.HScrollBarOptions() {
		v.Refresh()
	}
}

// BindScroll associates an external client with the table's scrolling body.
// The table retains ownership of its internal viewport; the external client is
// independently laid out and is not included in the table's borders or outline.
func (v *TableView) BindScroll(axis layout.Direction, client gui.ScrollClient) signal.Handle {
	if v.Destroyed() {
		return nil
	}
	return v.scroll.BindScroll(axis, client)
}

// VScrollBarOptions returns the normalized built-in vertical bar options.
func (v *TableView) VScrollBarOptions() gui.ScrollBarOptions {
	return v.scroll.VScrollBarOptions()
}

// SetVScrollBarOptions configures vertical bar layout without changing column
// base widths or emitting user resize notifications.
func (v *TableView) SetVScrollBarOptions(options gui.ScrollBarOptions) {
	before := v.scroll.VScrollBarOptions()
	v.scroll.SetVScrollBarOptions(options)
	if !v.Destroyed() && before != v.scroll.VScrollBarOptions() {
		v.Refresh()
	}
}

// SetStyleName selects this table's appearance, including its owned parts.
// Application-provided cell contents retain their own style names.
func (v *TableView) SetStyleName(name string) {
	if v.Destroyed() || v.StyleName() == name {
		return
	}
	v.WidgetBase.SetStyleName(name)
	v.scroll.SetStyleName(v.styleName())
	for _, h := range v.headers {
		h.label.SetStyleName(v.styleName())
		h.RequestLayout()
	}
	v.headerRow.RequestLayout()
	for _, row := range v.realized {
		for _, cell := range row.cells {
			cell.RequestLayout()
		}
		row.RequestLayout()
	}
}

type tableListModel struct{ view *TableView }

func (m *tableListModel) ItemsCount() int {
	if len(m.view.visibleColumns) == 0 {
		return 0
	}
	return len(m.view.rowIDs)
}
func (m *tableListModel) CanRequestItems() bool {
	requester, ok := m.view.model.(gui.ListItemsRequester)
	return !m.view.Destroyed() && len(m.view.visibleColumns) > 0 && ok && requester.CanRequestItems()
}
func (m *tableListModel) RequestItems() {
	if requester, ok := m.view.model.(gui.ListItemsRequester); ok && !m.view.Destroyed() && len(m.view.visibleColumns) > 0 {
		requester.RequestItems()
	}
}
func (m *tableListModel) ConnectItems(fn func()) signal.Handle {
	return m.view.items.Connect(func(gui.ListChange) { fn() })
}
func (m *tableListModel) ConnectItemsChanged(fn func(gui.ListChange)) signal.Handle {
	return m.view.items.Connect(fn)
}

func (v *TableView) Model() TableModel { return v.model }

// SetModel always reinstalls the subscription and resets interaction/scroll
// state, even for the same object. Columns remain. Nil clears the records.
func (v *TableView) SetModel(model TableModel) {
	if v.Destroyed() {
		return
	}
	if v.modelHandle != nil {
		v.modelHandle.Disconnect()
		v.modelHandle = nil
	}
	oldSelection, oldCurrent := v.Selection(), v.current
	v.revision++
	v.closeMenu()
	v.model = model
	clear(v.selected)
	v.current, v.anchor, v.revealID = "", "", ""
	v.SetSort("", SortNone)
	v.reindex()
	v.connectModel()
	version := v.revision
	v.items.Emit(gui.ListChange{Reset: true})
	if !v.valid(version) {
		return
	}
	v.scroll.SetScrollX(0)
	v.scroll.SetScrollY(0)
	v.notify(oldSelection, oldCurrent)
}
func (v *TableView) connectModel() {
	if v.model != nil && v.modelHandle == nil {
		v.modelHandle = v.model.ConnectItems(func() {
			if !v.Destroyed() {
				v.modelChanged()
			}
		})
	}
}
func (v *TableView) reindex() {
	oldLast := ""
	if len(v.rowIDs) > 0 {
		oldLast = v.rowIDs[len(v.rowIDs)-1]
	}
	wasEmpty := len(v.rowIDs) == 0
	ids := []string(nil)
	indices := make(map[string]int)
	if v.model != nil {
		for i := 0; i < v.model.ItemsCount(); i++ {
			id := v.model.RowID(i)
			if id == "" {
				panic("widgets: empty table row ID")
			}
			if _, exists := indices[id]; exists {
				panic("widgets: duplicate table row ID")
			}
			indices[id] = i
			ids = append(ids, id)
		}
	}
	v.rowIDs, v.indices = ids, indices
	if wasEmpty != (len(ids) == 0) {
		// An empty header owns the data bottom outline instead of an internal
		// header separator. Its measurement can therefore change with the model.
		for _, header := range v.headers {
			header.RequestLayout()
		}
	}
	newLast := ""
	if len(ids) > 0 {
		newLast = ids[len(ids)-1]
	}
	if oldLast != newLast {
		// Keep incremental row identities while remeasuring the two live rows
		// whose trailing band changes between an internal line and an outline.
		for _, id := range []string{oldLast, newLast} {
			if row := v.realized[id]; row != nil {
				row.RequestLayout()
			}
		}
	}
}
func (v *TableView) modelChanged() {
	v.revision++
	if v.synchronizing {
		v.syncPending = true
		return
	}
	v.synchronizing = true
	defer func() { v.synchronizing = false }()
	for {
		v.syncPending = false
		oldIDs, oldSelection, oldCurrent := v.rowIDs, v.Selection(), v.current
		oldIndex := v.indices[oldCurrent]
		wasSelected := v.selected[oldCurrent]
		v.reindex()
		for id := range v.selected {
			if _, ok := v.indices[id]; !ok {
				delete(v.selected, id)
			}
		}
		if _, ok := v.indices[oldCurrent]; oldCurrent != "" && !ok {
			v.current = ""
			if len(v.rowIDs) > 0 {
				v.current = v.rowIDs[min(oldIndex, len(v.rowIDs)-1)]
				if wasSelected {
					if v.mode == SelectionSingle {
						clear(v.selected)
					}
					v.selected[v.current] = true
				}
			}
		}
		if _, ok := v.indices[v.anchor]; !ok {
			v.anchor = v.current
		}
		v.closeMenu()
		version := v.revision
		if slices.Equal(oldIDs, v.rowIDs) {
			v.items.Emit(gui.ListChange{})
		} else {
			v.items.Emit(tableRowChange(oldIDs, v.rowIDs))
		}
		if v.valid(version) {
			if index, ok := v.indices[v.revealID]; ok {
				v.list.Reveal(index)
			} else {
				v.revealID = ""
			}
			v.notify(oldSelection, oldCurrent)
		}
		if v.Destroyed() || !v.syncPending {
			return
		}
	}
}

// Retain the unchanged prefix and suffix. A general reorder may replace the
// middle, but inserting or removing records preserves all other editors.
func tableRowChange(before, after []string) gui.ListChange {
	start := 0
	for start < len(before) && start < len(after) && before[start] == after[start] {
		start++
	}
	oldEnd, newEnd := len(before), len(after)
	for oldEnd > start && newEnd > start && before[oldEnd-1] == after[newEnd-1] {
		oldEnd--
		newEnd--
	}
	return gui.ListChange{Position: start, Removed: oldEnd - start, Added: newEnd - start}
}

// Columns returns all configured columns in display order, including hidden ones.
func (v *TableView) Columns() []*TableColumn { return slices.Clone(v.columns) }

// SetColumns validates the whole collection before changing ownership. Reused
// column objects retain their content; replacing an ID with a new object does not.
func (v *TableView) SetColumns(columns ...*TableColumn) {
	if v.Destroyed() {
		return
	}
	seen := make(map[string]bool)
	for _, c := range columns {
		if c == nil || c.id == "" || seen[c.id] {
			panic("widgets: invalid or duplicate table column")
		}
		if c.owner != nil && c.owner != v && !c.owner.Destroyed() {
			panic("widgets: table column already owned")
		}
		seen[c.id] = true
	}
	if slices.Equal(v.columns, columns) {
		return
	}
	v.revision++
	v.closeMenu()
	version := v.revision
	// Rollback can call application code. Finish every cancellation before
	// changing the collection, so a reentrant update cannot leave half-owned columns.
	for _, c := range slices.Clone(v.columns) {
		if !slices.Contains(columns, c) {
			v.headers[c].handle.cancel()
			if !v.valid(version) {
				return
			}
		}
	}
	for _, c := range v.columns {
		if !slices.Contains(columns, c) {
			v.headerRow.RemoveChild(v.headers[c])
			delete(v.headers, c)
			c.owner = nil
		}
	}
	wasEmpty := len(v.visibleColumns) == 0
	v.columns = slices.Clone(columns)
	v.updateColumnGeometry()
	for _, c := range v.columns {
		c.owner = v
		if v.headers[c] == nil {
			h := newTableHeader(v, c)
			v.headers[c] = h
			v.headerRow.AddChild(v.headerRow, h)
		}
		v.headerRow.MoveChildBefore(v.headers[c], nil)
		v.headers[c].SetVisible(c.visible)
		if !v.valid(version) {
			return
		}
	}
	for _, row := range v.realized {
		row.syncCells()
		if !v.valid(version) {
			return
		}
	}
	if c := v.column(v.sortColumn); c == nil || !c.sortable {
		v.SetSort("", SortNone)
	}
	v.columnsChanged()
	if wasEmpty || len(v.visibleColumns) == 0 {
		v.items.Emit(gui.ListChange{Reset: true})
	}
}

func (v *TableView) setColumnVisible(c *TableColumn, visible bool) {
	v.revision++
	version := v.revision
	header := v.headers[c]
	if !visible {
		// Cancellation can emit Resize and replace the column collection.
		header.handle.cancel()
		if !v.valid(version) || c.owner != v {
			return
		}
		tableRelinquishFocus(header, v)
		if !v.valid(version) || c.owner != v {
			return
		}
	}
	wasEmpty := len(v.visibleColumns) == 0
	c.visible = visible
	v.closeMenu()
	v.updateColumnGeometry()
	header.SetVisible(visible)
	if !v.valid(version) {
		return
	}
	for _, row := range v.realized {
		row.syncCells()
		if !v.valid(version) {
			return
		}
	}
	v.columnsChanged()
	if wasEmpty || len(v.visibleColumns) == 0 {
		v.items.Emit(gui.ListChange{Reset: true})
	}
}
func (v *TableView) column(id string) *TableColumn {
	for _, c := range v.columns {
		if c.id == id {
			return c
		}
	}
	return nil
}
func (v *TableView) columnsChanged() {
	v.updateColumnGeometry()
	v.updateHeaders()
	v.Refresh()
}
func (v *TableView) updateColumnGeometry() {
	v.invalidateColumnResize()
	v.visibleColumns = v.visibleColumns[:0]
	for _, c := range v.columns {
		if c.visible {
			v.visibleColumns = append(v.visibleColumns, c)
		}
	}
	v.columnX = make([]float32, len(v.visibleColumns))
	width := float64(0)
	for _, c := range v.visibleColumns {
		c.allocatedWidth = c.width
		width += float64(c.width)
	}
	remaining := max(0, float64(v.columnViewportWidth)-width)
	if v.columnViewportKnown && width > float64(v.columnViewportWidth) {
		tableShrinkColumns(v.visibleColumns, width-float64(v.columnViewportWidth))
	}
	tableGrowColumns(v.visibleColumns, remaining, false)
	v.updateColumnPositions()
}

// Grow towards base preferences first, or distribute surplus to expanding columns.
func tableGrowColumns(columns []*TableColumn, remaining float64, restore bool) float64 {
	limit := func(c *TableColumn) float64 {
		if restore {
			return float64(c.width)
		}
		if c.maxWidth > 0 {
			return float64(max(c.minWidth, c.maxWidth))
		}
		return math.MaxFloat32
	}
	var expanding []*TableColumn
	for _, c := range columns {
		if (restore || c.expand) && float64(c.allocatedWidth) < limit(c) {
			expanding = append(expanding, c)
		}
	}
	for len(expanding) > 0 && remaining > 0 {
		share := remaining / float64(len(expanding))
		used := float64(0)
		next := expanding[:0]
		for _, c := range expanding {
			target := min(float64(c.allocatedWidth)+share, limit(c))
			allocated := float32(target)
			// Round shares down: a subpixel rounding excess must not create
			// a horizontal scrollbar when the columns fit the viewport.
			if float64(allocated) > target {
				allocated = math.Nextafter32(allocated, 0)
			}
			used += float64(allocated) - float64(c.allocatedWidth)
			c.allocatedWidth = allocated
			if float64(c.allocatedWidth) < limit(c) {
				next = append(next, c)
			}
		}
		remaining = max(0, remaining-used)
		// Without a newly capped column, another pass only redistributes
		// floating-point residue; no column can make meaningful progress.
		if len(next) == len(expanding) || used <= 0 {
			break
		}
		expanding = next
	}
	return remaining
}

func (v *TableView) updateColumnPositions() {
	width := float64(0)
	for i, c := range v.visibleColumns {
		v.columnX[i] = float32(width)
		width += float64(c.allocatedWidth)
	}
	v.columnWidth = float32(width)
}

// Shrink equally from current allocations, redistributing a capped column's share.
// The base preferences and user-resize signals are never changed by allocation.
func tableShrinkColumns(columns []*TableColumn, deficit float64) {
	var shrinking []*TableColumn
	for _, c := range columns {
		if c.allocatedWidth > c.shrinkLimit() {
			shrinking = append(shrinking, c)
		}
	}
	for len(shrinking) > 0 && deficit > 0 {
		share := deficit / float64(len(shrinking))
		used := float64(0)
		next := shrinking[:0]
		for _, c := range shrinking {
			limit := c.shrinkLimit()
			target := max(float64(limit), float64(c.allocatedWidth)-share)
			allocated := float32(target)
			// Keep the sum within a fractional viewport without crossing the limit.
			if float64(allocated) > target {
				allocated = math.Nextafter32(allocated, 0)
			}
			allocated = max(limit, allocated)
			used += float64(c.allocatedWidth) - float64(allocated)
			c.allocatedWidth = allocated
			if allocated > limit {
				next = append(next, c)
			}
		}
		deficit = max(0, deficit-used)
		if len(next) == len(shrinking) || used <= 0 {
			break
		}
		shrinking = next
	}
}

func (v *TableView) setColumnViewportWidth(width float32) {
	if v.columnViewportKnown && v.columnViewportWidth == width {
		return
	}
	old := make([]float32, len(v.visibleColumns))
	for i, c := range v.visibleColumns {
		old[i] = c.allocatedWidth
	}
	v.columnViewportWidth = width
	v.columnViewportKnown = true
	if v.columnResize != nil {
		v.columnResize.allocate(v)
	} else {
		v.updateColumnGeometry()
	}
	for i, c := range v.visibleColumns {
		if old[i] != c.allocatedWidth {
			v.headerRow.RequestLayout()
			v.list.Refresh()
			return
		}
	}
}
func (v *TableView) updateHeaders() {
	if v.Destroyed() {
		return
	}
	for _, c := range v.columns {
		v.headers[c].update()
	}
	v.headerRow.RequestLayout()
	v.RequestLayout()
	v.RequestPaint()
}
func (v *TableView) reinstallRows() {
	if v.Destroyed() {
		return
	}
	v.revision++
	v.closeMenu()
	v.list.SetDelegate(&tableListDelegate{view: v})
	v.RequestLayout()
}

func (v *TableView) SelectionMode() SelectionMode { return v.mode }
func (v *TableView) SetSelectionMode(mode SelectionMode) {
	if v.Destroyed() || mode > SelectionMultiple || v.mode == mode {
		return
	}
	v.mode = mode
	if ids := v.Selection(); mode == SelectionSingle && len(ids) > 1 {
		v.SetSelection(ids[:1])
	}
}

// Selection returns a copy in current model order.
func (v *TableView) Selection() []string {
	var ids []string
	for _, id := range v.rowIDs {
		if v.selected[id] {
			ids = append(ids, id)
		}
	}
	return ids
}
func (v *TableView) SetSelection(ids []string) {
	if v.Destroyed() {
		return
	}
	next := make(map[string]bool)
	for _, id := range ids {
		if _, exists := v.indices[id]; exists {
			next[id] = true
			if v.mode == SelectionSingle {
				break
			}
		}
	}
	if treeEqualSet(next, v.selected) {
		return
	}
	oldSelection, oldCurrent := v.Selection(), v.current
	v.selected = next
	v.notify(oldSelection, oldCurrent)
}
func (v *TableView) Current() string { return v.current }

// SetCurrent does not change selection or scroll. Empty clears Current.
func (v *TableView) SetCurrent(id string) {
	if v.Destroyed() {
		return
	}
	if _, exists := v.indices[id]; id != "" && !exists {
		return
	}
	if v.current == id {
		return
	}
	old := v.current
	v.current = id
	v.notify(v.Selection(), old)
}
func (v *TableView) Reveal(id string) {
	if i, ok := v.indices[id]; ok && !v.Destroyed() {
		v.revealID = id
		v.list.Reveal(i)
	}
}

// Refresh rebinds visible cells, retaining IDs, columns, scroll and row shells.
func (v *TableView) Refresh() {
	if !v.Destroyed() {
		v.list.Refresh()
		v.RequestLayout()
	}
}
func (v *TableView) valid(version uint64) bool { return !v.Destroyed() && v.revision == version }
func (v *TableView) selectionMatches(ids []string) bool {
	if len(ids) != len(v.selected) {
		return false
	}
	for _, id := range ids {
		if !v.selected[id] {
			return false
		}
	}
	return true
}
func (v *TableView) notify(oldSelection []string, oldCurrent string) {
	if v.Destroyed() {
		return
	}
	version, selection, current := v.revision, v.Selection(), v.current
	for id, row := range v.realized {
		row.SetState(style.Selected, v.selected[id])
		for _, cell := range row.cells {
			cell.SetState(style.Selected, v.selected[id])
		}
	}
	v.RequestLayout()
	v.RequestPaint()
	// A model reorder alone must not emit a selection change.
	if !v.selectionMatches(oldSelection) {
		v.selection.Emit(selection, version)
	}
	if v.valid(version) && current == v.current && current != oldCurrent {
		v.currentSignal.Emit(current, version)
	}
}
func (v *TableView) ConnectSelection(fn func([]string)) signal.Handle {
	return v.selection.Connect(func(ids []string, version uint64) {
		if v.valid(version) && v.selectionMatches(ids) {
			fn(slices.Clone(ids))
		}
	})
}
func (v *TableView) ConnectCurrent(fn func(string)) signal.Handle {
	return v.currentSignal.Connect(func(id string, version uint64) {
		if v.valid(version) && id == v.current {
			fn(id)
		}
	})
}
func (v *TableView) ConnectActivate(fn func(string)) signal.Handle {
	return v.activate.Connect(func(id string, version uint64) {
		if v.valid(version) {
			fn(id)
		}
	})
}
func (v *TableView) Sort() (string, SortOrder) { return v.sortColumn, v.sortOrder }

// SetSort records confirmed application state; the view never sorts the model.
func (v *TableView) SetSort(id string, order SortOrder) {
	if v.Destroyed() || order > SortDescending {
		return
	}
	if order == SortNone {
		id = ""
	} else if c := v.column(id); c == nil || !c.sortable {
		return
	}
	v.sortColumn, v.sortOrder = id, order
	v.updateHeaders()
}
func (v *TableView) ConnectSortRequest(fn func(string, SortOrder)) signal.Handle {
	return v.sortRequest.Connect(func(id string, order SortOrder, version uint64) {
		if c := v.column(id); v.valid(version) && c != nil && c.sortable {
			fn(id, order)
		}
	})
}
func (v *TableView) requestSort(c *TableColumn) {
	if v.Destroyed() || c.owner != v || !c.sortable {
		return
	}
	order := SortAscending
	if v.sortColumn == c.id && v.sortOrder == SortAscending {
		order = SortDescending
	}
	v.sortRequest.Emit(c.id, order, v.revision)
}
func (v *TableView) rowState(index int) TableRow {
	id := v.rowIDs[index]
	return TableRow{ID: id, Index: index, Selected: v.selected[id], Current: v.current == id}
}
func (v *TableView) Paint(p gui.Painter) {
	name := v.styleName()
	r := geometry.Rect(0, 0, v.Rect().Width, v.Rect().Height)
	s := gui.ResolveWidgetStyle(v, name, "", style.Normal)
	if bg, ok := s.BackgroundColor(); ok && bg != nil {
		p.FillRect(r, graphics.ColorOf(bg))
	}
	v.paintHeaderScrollGap(p)
	v.paintOutline(p)
	h, w := v.borderWidths()
	h, w = min(h, r.Height/2), min(w, r.Width/2)
	horizontal := gui.ResolveWidgetStyle(v, name, "outer-horizontal", style.Normal)
	vertical := gui.ResolveWidgetStyle(v, name, "outer-vertical", style.Normal)
	tablePaintLine(p, geometry.Rect(0, 0, r.Width, h), horizontal)
	tablePaintLine(p, geometry.Rect(0, r.Height-h, r.Width, h), horizontal)
	// Horizontal sides own the corners, including translucent intersections.
	tablePaintLine(p, geometry.Rect(0, h, w, max(0, r.Height-2*h)), vertical)
	tablePaintLine(p, geometry.Rect(r.Width-w, h, w, max(0, r.Height-2*h)), vertical)
}
func (v *TableView) Snapshot() gui.WidgetInfo {
	info := v.WidgetBase.Snapshot()
	info.Role, info.ItemCount = RoleTable, len(v.rowIDs)
	info.SetAttribute(TableInfoKey, TableInfo{RowCount: len(v.rowIDs), ColumnCount: len(v.visibleColumns)})
	scroll, list := v.scroll.Snapshot(), v.list.Snapshot()
	info.ScrollX, info.ScrollY, info.MaxScrollX, info.MaxScrollY = scroll.ScrollX, scroll.ScrollY, scroll.MaxScrollX, scroll.MaxScrollY
	info.VisibleStart, info.VisibleEnd = list.VisibleStart, list.VisibleEnd
	info.Children = nil
	for _, c := range v.visibleColumns {
		info.Children = append(info.Children, v.headers[c].Snapshot())
	}
	info.Children = append(info.Children, list.Children...)
	return info
}

type tableHeader struct {
	gui.WidgetBase
	view   *TableView
	column *TableColumn
	label  *gui.Label
	handle *tableResizeHandle
}

// The independently clipped header shares the body's horizontal paint grid.
type tableHeaderViewport struct {
	gui.WidgetBase
	view *TableView
}

func (v *tableHeaderViewport) ChildPaintOffset() (geometry.Point, geometry.Point) {
	// Match the body's window-space anchor even when the scroll frame has
	// fractional insets. Both independently clipped subtrees move together.
	bodyX := v.view.scroll.Rect().X + v.view.scroll.ScrollGeometry().Viewport.X
	return v.view.headerRow.Rect().Pos, geometry.Point{X: v.view.columnWidth + bodyX - v.Rect().X}
}

func newTableHeader(v *TableView, c *TableColumn) *tableHeader {
	h := &tableHeader{view: v, column: c, label: gui.NewLabel(c.title)}
	h.label.SetStyleName(v.styleName())
	h.label.SetStylePart("header-text")
	h.handle = newTableResizeHandle(h)
	h.WidgetBase.AddChild(h, h.label)
	h.WidgetBase.AddChild(h, h.handle)
	h.SetLayoutManager(&tableHeaderCellLayout{header: h})
	motion := gui.NewMotionEventController()
	h.AddEventController(motion)
	click := gui.NewClickEventController()
	click.ConnectPressedChanged(func(pressed bool) { h.SetState(style.Pressed, pressed) })
	click.ConnectClicked(func(ctx gui.EventContext, _ gui.ClickInfo) {
		ctx.StopPropagation()
		v.requestSort(c)
	})
	h.AddEventController(click)
	keys := gui.NewKeyEventController()
	keys.SetPhase(gui.PhaseTarget)
	keys.ConnectKeyDown(func(ctx gui.EventContext, e events.KeyEvent) {
		if c.sortable && e.Modifiers == 0 && (e.Key == events.KeyEnter || e.Key == events.KeySpace) {
			ctx.StopPropagation()
			e.PreventDefault()
			if !e.Repeat {
				v.requestSort(c)
			}
		}
	})
	h.AddEventController(keys)
	h.update()
	return h
}
func (h *tableHeader) update() {
	h.label.SetText(h.column.title)
	h.SetFocusable(h.column.sortable)
	h.handle.SetVisible(h.column.resizable)
	if !h.column.resizable {
		h.handle.cancel()
	}
	h.RequestLayout()
	h.RequestPaint()
}
func (h *tableHeader) Paint(p gui.Painter) {
	state := h.State()
	if !h.column.sortable {
		state &^= style.Hovered | style.Pressed
	}
	r := geometry.Rect(0, 0, h.Rect().Width, h.Rect().Height)
	gui.PaintStyledBox(p, r, h.view.partStyle("header", state))
	line := min(r.Height, tableHeaderLineWidth(h.view))
	top := min(max(0, r.Height-line), tableLineWidth(tableGridStyle(h.view, "top")))
	w := h.view.columnLineWidth(h.column)
	left := h.view.columnLeadingWidth(h.column)
	tablePaintLine(p, geometry.Rect(0, 0, r.Width, top), tableGridStyle(h.view, "top"))
	tablePaintLine(p, geometry.Rect(0, top, left, max(0, r.Height-line-top)), tableGridStyle(h.view, "left"))
	tablePaintLine(p, geometry.Rect(r.Width-w, top, w, max(0, r.Height-line-top)), h.view.columnLineStyle(h.column))
	tablePaintHeaderLine(p, geometry.Rect(0, r.Height-line, r.Width, line), h.view, state)
	if h.view.sortColumn == h.column.id && h.view.sortOrder != SortNone {
		if color, ok := h.view.partStyle("header-sort", state).ForegroundColor(); ok && color != nil {
			x, y := max(0, r.Width-w-20), max(0, r.Height-line)/2
			dy := float32(3)
			if h.view.sortOrder == SortDescending {
				dy = -dy
			}
			ink := graphics.ColorOf(color)
			p.DrawLine(geometry.Point{X: x - 3, Y: y + dy/2}, geometry.Point{X: x, Y: y - dy/2}, 1, ink)
			p.DrawLine(geometry.Point{X: x, Y: y - dy/2}, geometry.Point{X: x + 3, Y: y + dy/2}, 1, ink)
		}
	}
}
func (h *tableHeader) Snapshot() gui.WidgetInfo {
	info := h.WidgetBase.Snapshot()
	info.Role, info.Text = RoleColumnHeader, h.label.PlainText()
	data := TableInfo{ColumnID: h.column.id, ColumnIndex: slices.Index(h.view.visibleColumns, h.column) + 1}
	if h.view.sortColumn == h.column.id {
		if h.view.sortOrder == SortAscending {
			data.Sort = "ascending"
		} else if h.view.sortOrder == SortDescending {
			data.Sort = "descending"
		}
	}
	info.SetAttribute(TableInfoKey, data)
	info.Children = nil
	if h.column.resizable {
		info.Children = append(info.Children, h.handle.Snapshot())
	}
	if info.Enabled && h.column.sortable {
		info.Actions = append(info.Actions, gui.ActionClick)
	}
	return info
}

type tableHeaderCellLayout struct{ header *tableHeader }

func (l *tableHeaderCellLayout) Measure(children []layout.Child, c layout.Constraint) layout.Measurement {
	reserve := tableHeaderPadding.Horizontal() + l.header.view.columnLineWidth(l.header.column) + l.header.view.columnLeadingWidth(l.header.column)
	if l.header.column.sortable {
		reserve += 16
	}
	m := children[0].Measure(layout.Loose(geometry.Size{Width: max(0, c.Max.Width-reserve), Height: layout.Inf}))
	return layout.Measured(c.Clamp(geometry.Size{Width: l.header.column.allocatedWidth, Height: max(tableMinHeight, m.Height+tableHeaderPadding.Vertical()) + tableHeaderLineWidth(l.header.view) + tableLineWidth(tableGridStyle(l.header.view, "top"))}))
}
func (l *tableHeaderCellLayout) Arrange(children []layout.Child, rect geometry.Rectangle) {
	left := l.header.view.columnLeadingWidth(l.header.column)
	reserve := tableHeaderPadding.Horizontal() + l.header.view.columnLineWidth(l.header.column) + left
	if l.header.column.sortable {
		reserve += 16
	}
	separator := min(rect.Height, tableHeaderLineWidth(l.header.view))
	top := min(max(0, rect.Height-separator), tableLineWidth(tableGridStyle(l.header.view, "top")))
	height := max(0, rect.Height-separator-top)
	available := max(0, rect.Width-left-l.header.view.columnLineWidth(l.header.column))
	m := children[0].Measure(layout.Loose(geometry.Size{Width: max(0, rect.Width-reserve), Height: max(0, height-tableHeaderPadding.Vertical())}))
	children[0].Arrange(geometry.Rect(left+min(tableHeaderPadding.Left, available),
		top+tableHeaderPadding.Top+max(0, (height-tableHeaderPadding.Vertical()-m.Height)/2), m.Width, m.Height))
	l.header.handle.Arrange(geometry.Rect(max(0, rect.Width-8), 0, min(8, rect.Width), rect.Height))
}

type tableResizeHandle struct {
	gui.WidgetBase
	header   *tableHeader
	drag     *gui.DragEventController
	dragging bool
	startX   float32
	resize   *tableColumnResizeState
}

func newTableResizeHandle(header *tableHeader) *tableResizeHandle {
	h := &tableResizeHandle{header: header}
	h.SetFocusable(true)
	h.SetCursor(gui.CursorResizeHorizontal)
	h.drag = gui.NewDragEventController()
	h.drag.ConnectBegin(func(_ gui.EventContext, inputInfo gui.DragInfo) {
		point := inputInfo.Position
		if h.Destroyed() || header.view.Destroyed() || header.column.owner != header.view || !header.column.visible || !header.column.resizable {
			h.drag.Reset()
			return
		}
		h.dragging = true
		h.startX = tablePoint(h, point, header.view).X + header.view.scroll.ScrollX()
		h.resize = header.view.beginColumnResize(header.column)
	})
	h.drag.ConnectUpdate(func(_ gui.EventContext, inputInfo gui.DragInfo) {
		point := inputInfo.Position
		h.move(point)
	})
	h.drag.ConnectEnd(func(_ gui.EventContext, inputInfo gui.DragInfo) {
		point := inputInfo.Position
		r := h.resize
		h.move(point)
		if r != nil && h.resize == r {
			h.dragging, h.resize = false, nil
			if r.width == r.widths[r.index] && r.column.width == r.before {
				header.view.columnResize = r.previous
			}
			r.previous = nil
		}
	})
	h.drag.ConnectCanceled(func(_ gui.GestureCancelReason) {
		h.cancel()
	})
	h.AddEventController(h.drag)
	keys := gui.NewKeyEventController()
	keys.SetPhase(gui.PhaseTarget)
	keys.ConnectKeyDown(func(ctx gui.EventContext, e events.KeyEvent) {
		if e.Key == events.KeyEscape && e.Modifiers == 0 && h.dragging {
			ctx.StopPropagation()
			e.PreventDefault()
			h.cancel()
		}
	})
	h.AddEventController(keys)
	h.ConnectUnmount(h.cancel)
	return h
}

func (h *tableResizeHandle) move(point geometry.Point) {
	if !h.dragging {
		return
	}
	v, c, r := h.header.view, h.header.column, h.resize
	if v.Destroyed() || c.owner != v || !c.resizable || r == nil || v.columnResize != r {
		h.cancel()
		return
	}
	delta := tablePoint(h, point, v).X + v.scroll.ScrollX() - h.startX
	width := c.clamp(r.widths[r.index] + delta)
	base := width
	if width == r.widths[r.index] {
		base = r.before
	}
	if width == r.width && base == c.width {
		return
	}
	c.width, r.width = base, width
	r.allocate(v)
	v.columnResizeChanged()
	if !v.Destroyed() && c.owner == v && v.columnResize == r && c.width == base {
		c.emitResize()
	}
}

func (h *tableResizeHandle) discard() {
	h.dragging, h.resize = false, nil
	h.drag.Reset()
}

func (h *tableResizeHandle) cancel() {
	if !h.dragging {
		return
	}
	v, c, r := h.header.view, h.header.column, h.resize
	h.discard()
	if v.Destroyed() || c.owner != v || r == nil || v.columnResize != r {
		return
	}
	changed := c.width != r.before || r.width != r.widths[r.index]
	c.width = r.before
	for i, column := range v.visibleColumns {
		column.allocatedWidth = r.widths[i]
	}
	v.columnResize = r.previous
	r.previous = nil
	v.updateColumnPositions()
	version := v.revision
	v.columnResizeChanged()
	if changed && v.valid(version) && c.owner == v && c.width == r.before {
		c.emitResize()
	}
}

func (h *tableResizeHandle) Snapshot() gui.WidgetInfo {
	info := h.WidgetBase.Snapshot()
	info.Role = RoleSeparator
	c := h.header.column
	maximum := c.maxWidth
	if maximum == 0 {
		maximum = layout.Inf
	}
	info.Range = &gui.RangeInfo{Value: c.allocatedWidth, Min: c.minWidth, Max: max(c.minWidth, maximum), Direction: layout.DirectionHorizontal}
	if info.Enabled {
		info.Actions = []gui.Action{gui.ActionFocus}
	}
	return info
}

func tablePoint(widget gui.Widget, point geometry.Point, table *TableView) geometry.Point {
	for w := widget; w != nil && w != table; w = w.Parent() {
		point = point.Add(w.Rect().Pos)
	}
	return point
}

func (v *TableView) choose(id string, primary, shift bool) {
	index, ok := v.indices[id]
	if !ok || v.Destroyed() {
		return
	}
	oldSelection, oldCurrent := v.Selection(), v.current
	v.current = id
	if v.mode == SelectionSingle || !primary && !shift {
		clear(v.selected)
		v.selected[id] = true
		v.anchor = id
	} else if shift {
		anchor, ok := v.indices[v.anchor]
		if !ok {
			anchor = index
			v.anchor = id
		}
		if !primary {
			clear(v.selected)
		}
		for i := min(anchor, index); i <= max(anchor, index); i++ {
			v.selected[v.rowIDs[i]] = true
		}
	} else {
		if v.selected[id] {
			delete(v.selected, id)
		} else {
			v.selected[id] = true
		}
		v.anchor = id
	}
	v.notify(oldSelection, oldCurrent)
}

func (v *TableView) keyDown(ctx gui.EventContext, e events.KeyEvent) {
	if v.Destroyed() || len(v.rowIDs) == 0 || len(v.columns) == 0 {
		return
	}
	primary, shift := treeModifiers(e.Modifiers)
	allowed, _ := (gui.ModPrimary | gui.ModShift).Resolve()
	if e.Modifiers & ^allowed != 0 {
		return
	}
	index, hasCurrent := v.indices[v.current]
	if !hasCurrent {
		index = 0
		if ids := v.Selection(); len(ids) > 0 {
			index = v.indices[ids[0]]
		}
	}
	target, navigation := index, true
	switch e.Key {
	case events.KeyArrowUp:
		if hasCurrent {
			target--
		}
	case events.KeyArrowDown:
		if hasCurrent {
			target++
		}
	case events.KeyHome:
		target = 0
	case events.KeyEnd:
		target = len(v.rowIDs) - 1
	case events.KeyPageUp:
		target -= max(1, len(v.list.VisibleIndexes())-1)
	case events.KeyPageDown:
		target += max(1, len(v.list.VisibleIndexes())-1)
	case events.KeySpace:
		v.choose(v.rowIDs[index], primary, false)
		navigation = false
	case events.KeyEnter:
		if !hasCurrent {
			return
		}
		v.activate.Emit(v.current, v.revision)
		navigation = false
	case events.KeyA:
		if !primary || v.mode != SelectionMultiple {
			return
		}
		v.SetSelection(v.rowIDs)
		navigation = false
	default:
		return
	}
	ctx.StopPropagation()
	e.PreventDefault()
	if navigation && !v.Destroyed() && len(v.rowIDs) > 0 {
		id := v.rowIDs[max(0, min(target, len(v.rowIDs)-1))]
		if primary && !shift {
			v.SetCurrent(id)
		} else {
			v.choose(id, primary && shift, shift)
		}
		if !v.Destroyed() {
			v.Reveal(id)
		}
	}
}

type tableMenuQuery struct {
	row, column string
	result      *gui.MenuModel
}

func (v *TableView) ConnectContextMenu(fn func(string, string, *gui.MenuModel)) signal.Handle {
	return v.menuQuery.Connect(func(query tableMenuQuery, version uint64) {
		if v.valid(version) {
			fn(query.row, query.column, query.result)
		}
	})
}

func (v *TableView) ConnectContextMenuError(fn func(error)) signal.Handle {
	return v.menuError.Connect(func(err error) {
		if !v.Destroyed() {
			fn(err)
		}
	})
}

func (v *TableView) closeMenu() {
	v.menuID, v.menuPending = "", ""
	if v.menu != nil {
		v.menu.SetMenu(nil)
	}
}

func (v *TableView) showMenu(row, column string, position geometry.Point) {
	if v.Destroyed() {
		return
	}
	v.closeMenu()
	version := v.revision
	var model gui.MenuModel
	v.menuQuery.Emit(tableMenuQuery{row, column, &model}, version)
	if !v.valid(version) || model == nil || model.ItemsCount() == 0 {
		return
	}
	if row != "" {
		if _, ok := v.indices[row]; !ok {
			return
		}
	}
	if v.menu == nil {
		v.menu = gui.NewPopoverMenu(v.body)
		v.menu.ConnectClosed(v.closeMenu)
	}
	v.menuID = row
	v.menu.SetMenu(model)
	if err := v.menu.ShowAt(position); err != nil {
		v.closeMenu()
		v.menuError.Emit(err)
	}
}

func (v *TableView) contextMenuRequested(ctx gui.EventContext, inputInfo gui.ContextMenuInfo) {
	point, pointer := inputInfo.Position, inputInfo.HasPosition
	if !pointer {
		if v.current != "" {
			ctx.StopPropagation()
			v.menuPending = v.current
			v.Reveal(v.current)
		}
		return
	}
	// This controller belongs to the body: point excludes the fixed header and
	// scrollbars. Only the body can query a record context menu.
	ctx.StopPropagation()
	version := v.revision
	rowID, columnID := "", ""
	for _, row := range v.realized {
		r := row.Rect()
		if point.Y >= r.Y && point.Y < r.Y+r.Height {
			rowID = row.bound.ID
			break
		}
	}
	x := point.X + v.scroll.ScrollX()
	for i, c := range v.visibleColumns {
		if x >= v.columnX[i] && x < v.columnX[i]+c.allocatedWidth {
			columnID = c.id
			break
		}
	}
	if rowID != "" {
		if v.selected[rowID] {
			v.SetCurrent(rowID)
		} else {
			v.choose(rowID, false, false)
		}
	}
	if v.valid(version) {
		v.showMenu(rowID, columnID, point)
	}
}

const tableMinHeight float32 = 32

var tableHeaderPadding = geometry.Insets{Left: 8, Top: 4, Right: 8, Bottom: 4}

type tableLayout struct{ view *TableView }

func (l *tableLayout) Measure(children []layout.Child, c layout.Constraint) layout.Measurement {
	h, w := l.view.borderWidths()
	oh, ow := l.view.outlineWidths()
	h, w = h+oh, w+ow
	width, height := c.Max.Width, c.Max.Height
	// Inf is a finite sentinel. Preserve it when reserving the frame/header,
	// otherwise ScrollView mistakes an unbounded axis for a huge viewport.
	if width < layout.Inf {
		width = max(0, width-2*w)
	}
	if height < layout.Inf {
		height = max(0, height-2*h)
	}
	header := children[0].Measure(layout.Loose(geometry.Size{Width: width, Height: layout.Inf}))
	if height < layout.Inf {
		height = max(0, height-header.Height)
	}
	bodyConstraint := layout.Loose(geometry.Size{Width: width, Height: height})
	// A table explicitly fills its bounded body area. ScrollView itself now
	// follows its child's measured height under loose constraints.
	if height < layout.Inf {
		bodyConstraint.Min.Height = height
	}
	body := children[1].Measure(bodyConstraint)
	// The header's summed column width is scrollable content, not a minimum
	// viewport width. Use the same viewport policy as the internal ScrollView.
	return layout.Measured(c.Clamp(geometry.Size{Width: body.Width + 2*w, Height: header.Height + body.Height + 2*h}))
}

func (l *tableLayout) Arrange(children []layout.Child, rect geometry.Rectangle) {
	v := l.view
	h, w := v.layoutInsets(rect.Size)
	width, height := max(0, rect.Width-2*w), max(0, rect.Height-2*h)
	size := geometry.Size{Width: width, Height: height}
	if v.columnLayoutSize != size && v.columnResize != nil {
		// A new externally allocated area starts automatic allocation again.
		// Scrollbar changes inside this area retain the manual allocation context.
		v.updateColumnGeometry()
		v.list.Refresh()
	}
	v.columnLayoutSize = size
	header := children[0].Measure(layout.Loose(geometry.Size{Width: width, Height: layout.Inf}))
	headerHeight := min(height, header.Height)
	v.headerViewport.Arrange(geometry.Rect(w, h, width, headerHeight))
	children[1].Measure(layout.Tight(geometry.Size{Width: width, Height: max(0, height-headerHeight)}))
	children[1].Arrange(geometry.Rect(w, h+headerHeight, width, max(0, height-headerHeight)))
}

type tableHeaderLayout struct{ view *TableView }

func (l *tableHeaderLayout) Measure(children []layout.Child, c layout.Constraint) layout.Measurement {
	height, width := tableMinHeight, float32(0)
	for i, child := range children {
		column := l.view.visibleColumns[i]
		columnWidth := column.allocatedWidth
		if c.Max.Width >= layout.Inf {
			// A natural-size query has no extra space to distribute, but must
			// preserve the actual column geometry used by painting and input.
			columnWidth = column.width
		}
		m := child.Measure(layout.Loose(geometry.Size{Width: columnWidth, Height: layout.Inf}))
		height = max(height, m.Height)
		width += columnWidth
	}
	return layout.Measured(c.Clamp(geometry.Size{Width: width, Height: height}))
}

func (l *tableHeaderLayout) Arrange(children []layout.Child, rect geometry.Rectangle) {
	for i, child := range children {
		size := geometry.Size{Width: l.view.visibleColumns[i].allocatedWidth, Height: rect.Height}
		child.Measure(layout.Tight(size))
		child.Arrange(geometry.Rectangle{Pos: geometry.Point{X: l.view.columnX[i]}, Size: size})
	}
}

type tableBody struct {
	gui.WidgetBase
	view          *TableView
	contentHeight float32 // last arranged data extent, avoiding an O(rows) paint query
}

func (b *tableBody) ContentSize() geometry.Size {
	size := b.view.list.ContentSize()
	size.Width = b.view.columnWidth
	return size
}

func (b *tableBody) ConnectScrollIntoView(fn func(geometry.Rectangle)) signal.Handle {
	return b.view.list.ConnectScrollIntoView(fn)
}

func (b *tableBody) LayoutVisible(viewport geometry.Size, offset geometry.Point) {
	v := b.view
	if v.Destroyed() {
		return
	}
	// ScrollView owns scrollbar occupancy. Allocate from its actual viewport,
	// never from the TableView's outer width or the sum of column preferences.
	v.setColumnViewportWidth(viewport.Width)
	headerRect := v.headerViewport.Rect()
	headerRect.Width = max(0, viewport.Width)
	v.headerViewport.Arrange(headerRect)
	v.headerRow.Arrange(geometry.Rect(-offset.X, 0, max(viewport.Width, v.columnWidth), v.headerViewport.Rect().Height))
	v.list.Arrange(geometry.Rect(0, 0, max(0, viewport.Width), max(0, viewport.Height)))
	version := v.revision
	for _, index := range v.list.VisibleIndexes() {
		if index < len(v.rowIDs) {
			if row := v.realized[v.rowIDs[index]]; row != nil && row.bound != v.rowState(index) {
				v.list.Delegate().Bind(index, row)
				if !v.valid(version) {
					return
				}
			}
		}
	}
	v.list.LayoutVisible(viewport, offset)
	if !v.valid(version) {
		return
	}
	b.contentHeight = v.list.ContentSize().Height
	if v.menuID != "" && v.realized[v.menuID] == nil {
		v.closeMenu()
	}
	if id := v.menuPending; id != "" && v.revealID == "" {
		if row := v.realized[id]; row != nil {
			v.menuPending = ""
			v.showMenu(id, "", row.Rect().Pos.Add(geometry.Point{Y: row.Rect().Height}))
		}
	}
}

type tableRowLayout struct{ row *tableRow }

func (l *tableRowLayout) Measure(children []layout.Child, c layout.Constraint) layout.Measurement {
	height := tableMinHeight
	for i, child := range children {
		m := child.Measure(layout.Loose(geometry.Size{Width: l.row.cells[i].column.allocatedWidth, Height: layout.Inf}))
		height = max(height, m.Height)
	}
	return layout.Measured(c.Clamp(geometry.Size{Width: l.row.view.columnWidth, Height: height + l.row.lineHeight()}))
}

func (l *tableRowLayout) Arrange(children []layout.Child, rect geometry.Rectangle) {
	height := max(0, rect.Height-l.row.lineHeight())
	for i, child := range children {
		size := geometry.Size{Width: l.row.cells[i].column.allocatedWidth, Height: height}
		child.Measure(layout.Tight(size))
		child.Arrange(geometry.Rectangle{Pos: geometry.Point{X: l.row.view.columnX[i]}, Size: size})
	}
}

// tableCellLayout measures content within its column, not the list's unbounded
// width. layout.Child keeps GUI's measurement/style cache in the normal path.
type tableCellLayout struct{ cell *tableCell }

func (l *tableCellLayout) Measure(children []layout.Child, c layout.Constraint) layout.Measurement {
	line := l.cell.row.view.columnLineWidth(l.cell.column)
	line += l.cell.row.view.columnLeadingWidth(l.cell.column)
	size := geometry.Size{Width: line}
	if len(children) > 0 {
		m := children[0].Measure(layout.Loose(geometry.Size{Width: max(0, c.Max.Width-line), Height: c.Max.Height}))
		size.Width += m.Width
		size.Height = m.Height
	}
	return layout.Measured(c.Clamp(size))
}

func (l *tableCellLayout) Arrange(children []layout.Child, rect geometry.Rectangle) {
	if len(children) == 0 {
		return
	}
	left := l.cell.row.view.columnLeadingWidth(l.cell.column)
	content := geometry.Rect(left, 0, max(0, rect.Width-left-l.cell.row.view.columnLineWidth(l.cell.column)), rect.Height)
	children[0].Measure(layout.Tight(content.Size))
	children[0].Arrange(content)
}

// Line widths reserve layout space even when their color is transparent. Color
// changes therefore do not change geometry; use width zero to remove a line.
func tableLineWidth(s style.Style) float32 {
	w, _ := s.BorderWidth()
	if w <= 0 || math.IsNaN(float64(w)) || math.IsInf(float64(w), 0) {
		return 0
	}
	return w
}

func tableGridStyle(v *TableView, part string) style.Style {
	return v.partStyle("grid-"+part, style.Normal)
}

func (v *TableView) partStyle(part string, state style.State) style.Style {
	return gui.ResolveWidgetStyle(v, v.styleName(), part, state)
}

func (v *TableView) styleName() string {
	if name := v.StyleName(); name != "" {
		return name
	}
	return "table-view"
}

func (v *TableView) borderWidths() (horizontal, vertical float32) {
	name := v.styleName()
	return tableLineWidth(gui.ResolveWidgetStyle(v, name, "outer-horizontal", style.Normal)),
		tableLineWidth(gui.ResolveWidgetStyle(v, name, "outer-vertical", style.Normal))
}

// Internal separators and the trailing data outline have independent styles.
// Both reserve space inside the owning column/row before content is arranged.
func (v *TableView) columnLineStyle(c *TableColumn) style.Style {
	if len(v.visibleColumns) > 0 && v.visibleColumns[len(v.visibleColumns)-1] == c {
		return tableGridStyle(v, "right")
	}
	return tableGridStyle(v, "vertical")
}

func (v *TableView) columnLineWidth(c *TableColumn) float32 {
	if len(v.visibleColumns) == 0 {
		return 0
	}
	return min(c.allocatedWidth, tableLineWidth(v.columnLineStyle(c)))
}

func (v *TableView) columnLeadingWidth(c *TableColumn) float32 {
	if len(v.visibleColumns) == 0 || v.visibleColumns[0] != c {
		return 0
	}
	return min(max(0, c.allocatedWidth-v.columnLineWidth(c)), tableLineWidth(tableGridStyle(v, "left")))
}

func (r *tableRow) lineHeight() float32 {
	if r.bound.ID == "" {
		return 0
	}
	return tableLineWidth(r.lineStyle())
}

func (r *tableRow) lineStyle() style.Style {
	if r.bound.Index == len(r.view.rowIDs)-1 {
		return tableGridStyle(r.view, "bottom")
	}
	return tableGridStyle(r.view, "horizontal")
}

func tablePaintLine(p gui.Painter, rect geometry.Rectangle, s style.Style) {
	if rect.Width <= 0 || rect.Height <= 0 {
		return
	}
	if ink, ok := s.BorderColor(); ok && ink != nil {
		p.FillRect(rect, graphics.ColorOf(ink))
	}
}

func (r *tableRow) paintGrid(p gui.Painter, rect geometry.Rectangle) {
	h := min(rect.Height, r.lineHeight())
	if len(r.view.visibleColumns) > 0 {
		left := r.view.columnLeadingWidth(r.view.visibleColumns[0])
		tablePaintLine(p, geometry.Rect(0, 0, left, max(0, rect.Height-h)), tableGridStyle(r.view, "left"))
	}
	for i, c := range r.view.visibleColumns {
		w := r.view.columnLineWidth(c)
		// Stop above the horizontal band: translucent intersections must not
		// be painted twice. Content uses the same non-overlapping geometry.
		tablePaintLine(p, geometry.Rect(r.view.columnX[i]+c.allocatedWidth-w, 0, w, max(0, rect.Height-h)), r.view.columnLineStyle(c))
	}
	tablePaintLine(p, geometry.Rect(0, rect.Height-h, min(rect.Width, r.view.columnWidth), h), r.lineStyle())
}

func tableHeaderLineWidth(v *TableView) float32 {
	if len(v.rowIDs) == 0 {
		return tableLineWidth(tableGridStyle(v, "bottom"))
	}
	return tableLineWidth(v.partStyle("header-separator", style.Normal))
}

func tablePaintHeaderLine(p gui.Painter, rect geometry.Rectangle, v *TableView, state style.State) {
	// A disabled separator must emit no primitive. In particular, a zero-height
	// rectangle can still produce a fill fringe in an antialiased path backend.
	if rect.Width <= 0 || rect.Height <= 0 {
		return
	}
	if len(v.rowIDs) == 0 {
		tablePaintLine(p, rect, tableGridStyle(v, "bottom"))
		return
	}
	if ink, ok := v.partStyle("header-separator", state).ForegroundColor(); ok && ink != nil {
		p.FillRect(rect, graphics.ColorOf(ink))
	}
}

func (v *TableView) outlineWidths() (horizontal, vertical float32) {
	return tableLineWidth(v.partStyle("outline-horizontal", style.Normal)),
		tableLineWidth(v.partStyle("outline-vertical", style.Normal))
}

// layoutInsets reserves both independently styled frames. The overall frame
// owns the outside band; the tight outline owns the next band inside it.
func (v *TableView) layoutInsets(size geometry.Size) (horizontal, vertical float32) {
	h, w := v.borderWidths()
	oh, ow := v.outlineWidths()
	return min(size.Height/2, h+oh), min(size.Width/2, w+ow)
}

func (v *TableView) hasScrollSlots() bool {
	g := v.scroll.ScrollGeometry()
	return g.VScrollBar.Width > 0 || g.HScrollBar.Height > 0
}

// The tight outline encloses visible data together with the fixed scroll slots.
// A visible bar spans an allocated viewport axis, so their rectangular envelope
// fills the inner allocation. With neither bar it hugs the measured data only.
func (v *TableView) paintOutline(p gui.Painter) {
	oh, ow := v.outlineWidths()
	if oh == 0 && ow == 0 || len(v.visibleColumns) == 0 {
		return
	}
	h, w := v.borderWidths()
	size := v.Rect().Size
	h, w = min(h, size.Height/2), min(w, size.Width/2)
	r := geometry.Rect(w, h, max(0, size.Width-2*w), max(0, size.Height-2*h))
	oh, ow = min(oh, r.Height/2), min(ow, r.Width/2)
	if !v.hasScrollSlots() {
		r.Width = min(r.Width, min(v.headerViewport.Rect().Width, v.columnWidth)+2*ow)
		r.Height = min(r.Height, v.headerViewport.Rect().Height+min(v.body.contentHeight, v.body.Rect().Height)+2*oh)
	}
	tablePaintLine(p, geometry.Rect(r.X, r.Y, r.Width, oh), v.partStyle("outline-horizontal", style.Normal))
	tablePaintLine(p, geometry.Rect(r.X, r.Y+r.Height-oh, r.Width, oh), v.partStyle("outline-horizontal", style.Normal))
	tablePaintLine(p, geometry.Rect(r.X, r.Y+oh, ow, max(0, r.Height-2*oh)), v.partStyle("outline-vertical", style.Normal))
	tablePaintLine(p, geometry.Rect(r.X+r.Width-ow, r.Y+oh, ow, max(0, r.Height-2*oh)), v.partStyle("outline-vertical", style.Normal))
}

// Decorate only unused header space. An enclosing vertical frame connects the
// separator across that space and the scroll slot; a data-only outline does not.
// Real headers retain their own state colors and exclusive paint ownership.
func (v *TableView) paintHeaderScrollGap(p gui.Painter) {
	if len(v.visibleColumns) == 0 {
		return
	}
	header := v.headerViewport.Rect()
	right := max(0, v.scroll.Rect().X+v.scroll.Rect().Width)
	x := min(right, max(0, header.X+header.Width))
	_, outer := v.borderWidths()
	_, outline := v.outlineWidths()
	enclosed := outer > 0 || outline > 0
	if outline > 0 && !v.hasScrollSlots() {
		// With no bars the nearer outline hugs the data, even if the overall
		// viewport frame is also enabled. Do not cross that inner boundary.
		right = min(right, header.X+v.columnWidth)
		x = min(x, right)
	}
	if outer > 0 || outline > 0 && v.scroll.ScrollGeometry().VScrollBar.Width > 0 {
		// A short data header can leave blank space before the scrollbar. Fill
		// that gap too, without repainting or assigning semantics to a data cell.
		x = min(x, max(header.X, header.X+v.columnWidth-v.scroll.ScrollX()))
	}
	gap := geometry.Rect(x, header.Y, right-x, header.Height)
	if gap.Width <= 0 || gap.Height <= 0 {
		return
	}
	if bg, ok := v.partStyle("header", style.Normal).BackgroundColor(); ok && bg != nil {
		p.FillRect(gap, graphics.ColorOf(bg))
	}
	line := min(gap.Height, tableHeaderLineWidth(v))
	if enclosed && line > 0 {
		tablePaintHeaderLine(p, geometry.Rect(gap.X, gap.Y+gap.Height-line, gap.Width, line), v, style.Normal)
	}
}

// A manual allocation survives release and ordinary relayout. A column geometry
// change or a new external layout area discards it and resumes automatic sizing.
type tableColumnResizeState struct {
	column   *TableColumn
	index    int
	widths   []float32
	before   float32
	width    float32
	viewport float32
	previous *tableColumnResizeState
}

func (v *TableView) beginColumnResize(c *TableColumn) *tableColumnResizeState {
	r := &tableColumnResizeState{column: c, index: slices.Index(v.visibleColumns, c),
		before: c.width, width: c.allocatedWidth, viewport: v.columnViewportWidth, previous: v.columnResize}
	for _, column := range v.visibleColumns {
		r.widths = append(r.widths, column.allocatedWidth)
	}
	v.columnResize = r
	return r
}

func (v *TableView) invalidateColumnResize() {
	r := v.columnResize
	if r == nil {
		return
	}
	v.columnResize = nil
	r.previous = nil
	if header := v.headers[r.column]; header != nil && header.handle.resize == r {
		header.handle.discard()
	}
}

func (r *tableColumnResizeState) allocate(v *TableView) {
	total := float64(0)
	for i, c := range v.visibleColumns {
		c.allocatedWidth = r.widths[i]
		total += float64(c.allocatedWidth)
	}
	r.column.allocatedWidth = r.width
	right := v.visibleColumns[r.index+1:]
	delta := float64(r.width) - float64(r.widths[r.index])
	viewport := float64(r.viewport)
	// Scrollbar occupancy can change inside the same external allocation. Keep
	// its adjustment on the right as well, without moving the grabbed edge.
	adjustment := delta + viewport - float64(v.columnViewportWidth)
	if delta == 0 {
		// Returning to the starting edge restores the exact original allocation.
		adjustment = 0
	}
	if adjustment > 0 {
		// Consume existing blank space, then borrow only the new growth from the
		// right. Existing overflow must not make the first motion redistribute it.
		tableShrinkColumns(right, max(0, adjustment-max(0, viewport-total)))
	} else if adjustment < 0 {
		// Reduce existing overflow before restoring compressed right-hand columns.
		remaining := max(0, -adjustment-max(0, total-viewport))
		remaining = tableGrowColumns(right, remaining, true)
		tableGrowColumns(right, remaining, false)
	}
	v.updateColumnPositions()
}

func (v *TableView) columnResizeChanged() {
	v.updateHeaders()
	v.Refresh()
}

type tableListDelegate struct{ view *TableView }

func (d *tableListDelegate) Setup() gui.Widget {
	r := &tableRow{view: d.view}
	r.SetLayoutManager(&tableRowLayout{row: r})
	r.motion = gui.NewMotionEventController()
	r.AddEventController(r.motion)
	r.click = gui.NewClickEventController()
	r.click.ConnectPressedChanged(func(pressed bool) { r.SetState(style.Pressed, pressed) })
	r.click.ConnectClicked(func(ctx gui.EventContext, inputInfo gui.ClickInfo) {
		count := inputInfo.Count
		if r.bound.ID == "" || r.view.Destroyed() {
			return
		}
		ctx.StopPropagation()
		id, version := r.bound.ID, r.view.revision
		primary, shift := treeModifiers(inputInfo.Modifiers)
		r.view.choose(id, primary, shift)
		if count == 2 && r.view.valid(version) && r.bound.ID == id {
			r.view.activate.Emit(id, version)
		}
	})
	r.AddEventController(r.click)
	r.ConnectUnmount(func() { d.Unbind(0, r) })
	return r
}
func (d *tableListDelegate) Bind(index int, widget gui.Widget) {
	v, r := d.view, widget.(*tableRow)
	if v.Destroyed() || index < 0 || index >= len(v.rowIDs) {
		return
	}
	version := v.revision
	row := v.rowState(index)
	if r.bound.ID != "" && r.bound.ID != row.ID {
		d.Unbind(index, r)
	}
	if !v.valid(version) {
		return
	}
	r.syncCells()
	if !v.valid(version) {
		return
	}
	r.bound = row
	r.SetState(style.Selected, row.Selected)
	v.realized[row.ID] = r
	for _, cell := range slices.Clone(r.cells) {
		cell.bound = row
		cell.SetState(style.Selected, row.Selected)
		if cell.delegate != nil && cell.content != nil {
			cell.delegate.Bind(row, cell.content)
		}
		if !v.valid(version) || r.bound.ID != row.ID {
			return
		}
		cell.RequestLayout()
	}
	r.RequestLayout()
}
func (d *tableListDelegate) Unbind(_ int, widget gui.Widget) {
	r := widget.(*tableRow)
	old := r.bound
	if old.ID == "" {
		return
	}
	r.bound = TableRow{}
	r.SetState(style.Selected, false)
	if d.view.realized[old.ID] == r {
		delete(d.view.realized, old.ID)
	}
	// Focus must not follow a shell into a different business record.
	tableRelinquishFocus(r, d.view)
	r.motion.Reset()
	r.click.Reset()
	for _, cell := range slices.Clone(r.cells) {
		cell.unbind()
	}
}

type tableRow struct {
	gui.WidgetBase
	view   *TableView
	bound  TableRow
	cells  []*tableCell
	motion *gui.MotionEventController
	click  *gui.ClickEventController
}

func (r *tableRow) syncCells() {
	v := r.view
	version := v.revision
	for _, cell := range slices.Clone(r.cells) {
		if !slices.Contains(v.visibleColumns, cell.column) {
			r.cells = slices.DeleteFunc(r.cells, func(previous *tableCell) bool { return previous == cell })
			cell.unbind()
			r.RemoveChild(cell)
			if !v.valid(version) {
				return
			}
		}
	}
	next := make([]*tableCell, 0, len(v.visibleColumns))
	for _, c := range v.visibleColumns {
		var cell *tableCell
		for _, previous := range r.cells {
			if previous.column == c {
				cell = previous
				break
			}
		}
		if cell == nil {
			cell = &tableCell{row: r, column: c, delegate: c.delegate}
			cell.SetLayoutManager(&tableCellLayout{cell: cell})
			if cell.delegate != nil {
				cell.content = cell.delegate.Setup()
			}
			if !v.valid(version) {
				return
			}
			if cell.content != nil {
				dead, _ := cell.content.(interface{ Destroyed() bool })
				if dead != nil && dead.Destroyed() || cell.content.Parent() != nil || cell.content.Root() != nil {
					panic("widgets: table cell Setup must return a live detached widget")
				}
				cell.WidgetBase.AddChild(cell, cell.content)
			}
			r.cells = append(r.cells, cell)
			r.WidgetBase.AddChild(r, cell)
			if !v.valid(version) {
				return
			}
		}
		r.MoveChildBefore(cell, nil)
		next = append(next, cell)
	}
	r.cells = next
	r.RequestLayout()
}

func (r *tableRow) Paint(p gui.Painter) {
	if r.bound.ID == "" {
		return
	}
	state := r.State()
	part := "row"
	if state.Has(style.Selected) {
		part = "row-selected"
	} else if state&(style.Hovered|style.Pressed) == 0 && r.bound.Index%2 == 1 {
		part = "row-alternate"
	}
	// ListView may allocate a viewport-wide shell. Row decoration follows the
	// allocated columns, leaving the rest to the table's viewport background.
	rect := geometry.Rect(0, 0, min(r.Rect().Width, r.view.columnWidth), r.Rect().Height)
	gui.PaintStyledBox(p, rect, r.view.partStyle(part, state))
	r.paintGrid(p, rect)
	if r.view.current == r.bound.ID && r.view.Focused() {
		state |= style.Focused
		if r.view.FocusVisible() {
			state |= style.FocusVisible
		}
		paintStyledBorder(p, rect, r.view.partStyle("row-current", state))
	}
}

func (r *tableRow) Snapshot() gui.WidgetInfo {
	info := r.WidgetBase.Snapshot()
	info.Role = RoleTableRow
	info.Selected = r.State().Has(style.Selected)
	info.SetAttribute(TableInfoKey, TableInfo{RowID: r.bound.ID, RowIndex: r.bound.Index + 1, Current: r.view.current == r.bound.ID})
	if info.Enabled {
		info.Actions = append(info.Actions, gui.ActionClick)
	}
	return info
}

type tableCell struct {
	gui.WidgetBase
	row      *tableRow
	column   *TableColumn
	delegate TableCellDelegate
	content  gui.Widget
	bound    TableRow
}

func (c *tableCell) unbind() {
	old := c.bound
	if old.ID == "" {
		return
	}
	c.bound = TableRow{}
	c.SetState(style.Selected, false)
	tableRelinquishFocus(c, c.row.view)
	if c.delegate != nil && c.content != nil {
		c.delegate.Unbind(old, c.content)
	}
}

func tableRelinquishFocus(widget gui.Widget, view *TableView) {
	if view.Destroyed() {
		return
	}
	if host, ok := widget.Root().(gui.EventTarget); ok {
		// Query actual focus; ContainsFocus is a crossing notification and may
		// not yet have been delivered for a programmatic focus change.
		for focused := host.FocusedWidget(); focused != nil; focused = focused.Parent() {
			if focused == widget {
				host.SetFocusedWidget(view)
				return
			}
		}
	}
}

func (c *tableCell) Snapshot() gui.WidgetInfo {
	info := c.WidgetBase.Snapshot()
	info.Role = RoleTableCell
	index := slices.Index(c.row.view.visibleColumns, c.column)
	info.SetAttribute(TableInfoKey, TableInfo{RowID: c.bound.ID, RowIndex: c.bound.Index + 1, ColumnID: c.column.id, ColumnIndex: index + 1, Current: c.row.view.current == c.bound.ID})
	info.Selected = c.State().Has(style.Selected)
	return info
}
