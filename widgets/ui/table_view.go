package ui

import (
	"github.com/golang-gui/goui/core/bits"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/internal/identity"
	"github.com/golang-gui/goui/layout"
	baseui "github.com/golang-gui/goui/ui"
	"github.com/golang-gui/goui/widgets"
	"slices"
)

// TableColumnView is a column declaration, not a Widget View. Its ID preserves
// the imperative column and delegate across rebuilds of its owning TableView.
type TableColumnView[T any] struct {
	id, title                 string
	cell                      func(widgets.TableRow, T) baseui.View
	width, minWidth, maxWidth float32
	resizable, sortable       bool
	visible, expand, shrink   bool
	fields                    bits.Bitmap[uint8]
	onResize                  func(float32)
}

const tableColumnWidth = 0

func TableColumn[T any](id, title string, cell func(widgets.TableRow, T) baseui.View) *TableColumnView[T] {
	return &TableColumnView[T]{id: id, title: title, cell: cell, minWidth: 40, resizable: true, visible: true, shrink: true}
}

// Visible keeps the column declared while omitting its header and cells.
func (c *TableColumnView[T]) Visible(visible bool) *TableColumnView[T] {
	c.visible = visible
	return c
}

// Expand shares unused viewport width without changing the configured Width.
func (c *TableColumnView[T]) Expand(expand bool) *TableColumnView[T] {
	c.expand = expand
	return c
}

// Shrink allows allocation below Width, down to MinWidth. Omission restores
// the default of true. The user can still resize the column directly.
func (c *TableColumnView[T]) Shrink(shrink bool) *TableColumnView[T] {
	c.shrink = shrink
	return c
}

// Width is controlled when declared. Omission retains user resizing, including
// after a previously controlled declaration is removed.
func (c *TableColumnView[T]) Width(width float32) *TableColumnView[T] {
	c.width = width
	c.fields.Set(tableColumnWidth, true)
	return c
}
func (c *TableColumnView[T]) MinWidth(width float32) *TableColumnView[T] {
	c.minWidth = width
	return c
}
func (c *TableColumnView[T]) MaxWidth(width float32) *TableColumnView[T] {
	c.maxWidth = width
	return c
}
func (c *TableColumnView[T]) Resizable(enabled bool) *TableColumnView[T] {
	c.resizable = enabled
	return c
}
func (c *TableColumnView[T]) Sortable(enabled bool) *TableColumnView[T] {
	c.sortable = enabled
	return c
}
func (c *TableColumnView[T]) OnResize(fn func(float32)) *TableColumnView[T] {
	c.onResize = fn
	return c
}

// TableViewView binds explicit columns and a typed model. Omitted Selection,
// Current and Sort retain user state while a stable model pointer is reused.
type TableViewView[T any] struct {
	baseui.ViewBase[TableViewView[T]]
	model                 widgets.TableData[T]
	columns               []*TableColumnView[T]
	mode                  widgets.SelectionMode
	selection             []string
	current, sortColumn   string
	sortOrder             widgets.SortOrder
	fields                bits.Bitmap[uint8]
	onSelection           func([]string)
	onCurrent, onActivate func(string)
	onSortRequest         func(string, widgets.SortOrder)
	contextMenu           func(string, string) []*baseui.MenuItemDecl
	onContextMenuError    func(error)
	hScrollBar            baseui.ScrollBarOptions
	vScrollBar            baseui.ScrollBarOptions
	autoLoad              bool
	smoothWheel           bool
	touchInertia          bool
	prefetchDistance      float32
}

const (
	tableSelection = iota
	tableCurrent
	tableSort
)

// TableView declares a self-scrolling table. Reuse a non-nil model pointer to
// retain state. Value models reinstall on every update; typed nil is unsupported.
func TableView[T any](model widgets.TableData[T], columns ...*TableColumnView[T]) *TableViewView[T] {
	v := &TableViewView[T]{touchInertia: true, model: model, columns: slices.Clone(columns), autoLoad: true}
	v.Self = v
	return v
}
func (v *TableViewView[T]) Model(model widgets.TableData[T]) *TableViewView[T] {
	v.model = model
	return v
}
func (v *TableViewView[T]) Columns(columns ...*TableColumnView[T]) *TableViewView[T] {
	v.columns = slices.Clone(columns)
	return v
}

// TouchInertia controls local direct-touch deceleration. Omission restores true.
func (v *TableViewView[T]) TouchInertia(enabled bool) *TableViewView[T] {
	v.touchInertia = enabled
	return v
}

// SmoothWheel enables animated Step wheel input. Omission restores false.
func (v *TableViewView[T]) SmoothWheel(enabled bool) *TableViewView[T] {
	v.smoothWheel = enabled
	return v
}

// AutoLoad enables model requests from body viewport demand. Omission restores true.
func (v *TableViewView[T]) AutoLoad(enabled bool) *TableViewView[T] {
	v.autoLoad = enabled
	return v
}

// PrefetchDistance declares the body's vertical prefetch distance in DIP.
// Omission restores zero.
func (v *TableViewView[T]) PrefetchDistance(distance float32) *TableViewView[T] {
	v.prefetchDistance = distance
	return v
}

// HScrollBarOptions configures the table's built-in horizontal scrollbar.
// Omission restores the default geometry and Auto visibility.
func (v *TableViewView[T]) HScrollBarOptions(options baseui.ScrollBarOptions) *TableViewView[T] {
	v.hScrollBar = options
	return v
}

// VScrollBarOptions configures the table's built-in vertical scrollbar.
// Hidden preserves wheel, keyboard and programmatic scrolling.
func (v *TableViewView[T]) VScrollBarOptions(options baseui.ScrollBarOptions) *TableViewView[T] {
	v.vScrollBar = options
	return v
}

func (v *TableViewView[T]) SelectionMode(mode widgets.SelectionMode) *TableViewView[T] {
	v.mode = mode
	return v
}
func (v *TableViewView[T]) Selection(ids []string) *TableViewView[T] {
	v.selection = slices.Clone(ids)
	v.fields.Set(tableSelection, true)
	return v
}
func (v *TableViewView[T]) Current(id string) *TableViewView[T] {
	v.current = id
	v.fields.Set(tableCurrent, true)
	return v
}
func (v *TableViewView[T]) Sort(id string, order widgets.SortOrder) *TableViewView[T] {
	v.sortColumn = id
	v.sortOrder = order
	v.fields.Set(tableSort, true)
	return v
}
func (v *TableViewView[T]) OnSelection(fn func([]string)) *TableViewView[T] {
	v.onSelection = fn
	return v
}
func (v *TableViewView[T]) OnCurrent(fn func(string)) *TableViewView[T]  { v.onCurrent = fn; return v }
func (v *TableViewView[T]) OnActivate(fn func(string)) *TableViewView[T] { v.onActivate = fn; return v }
func (v *TableViewView[T]) OnSortRequest(fn func(string, widgets.SortOrder)) *TableViewView[T] {
	v.onSortRequest = fn
	return v
}
func (v *TableViewView[T]) ContextMenu(fn func(string, string) []*baseui.MenuItemDecl) *TableViewView[T] {
	v.contextMenu = fn
	return v
}
func (v *TableViewView[T]) OnContextMenuError(fn func(error)) *TableViewView[T] {
	v.onContextMenuError = fn
	return v
}

type tableState[T any] struct {
	ctx                   baseui.BuildContext
	model                 widgets.TableData[T]
	table                 *widgets.TableView
	columns               map[string]*tableColumnState[T]
	handles               signal.Handles
	onSelection           func([]string)
	onCurrent, onActivate func(string)
	onSortRequest         func(string, widgets.SortOrder)
	contextMenu           func(string, string) []*baseui.MenuItemDecl
	onError               func(error)
}
type tableColumnState[T any] struct {
	owner    *tableState[T]
	column   *widgets.TableColumn
	cell     func(widgets.TableRow, T) baseui.View
	onResize func(float32)
	handle   signal.Handle
}

func (v *TableViewView[T]) Mount(ctx baseui.BuildContext) gui.Widget {
	table := widgets.NewTableView()
	s := &tableState[T]{ctx: ctx, table: table, columns: make(map[string]*tableColumnState[T])}
	s.handles = signal.Handles{
		table.ConnectSelection(func(ids []string) {
			if s.onSelection != nil {
				s.onSelection(ids)
			}
		}),
		table.ConnectCurrent(func(id string) {
			if s.onCurrent != nil {
				s.onCurrent(id)
			}
		}),
		table.ConnectActivate(func(id string) {
			if s.onActivate != nil {
				s.onActivate(id)
			}
		}),
		table.ConnectSortRequest(func(id string, order widgets.SortOrder) {
			if s.onSortRequest != nil {
				s.onSortRequest(id, order)
			}
		}),
		table.ConnectContextMenu(func(row, column string, result *gui.MenuModel) {
			if s.contextMenu != nil {
				*result = baseui.MenuFor(ctx, s.contextMenu(row, column)...)
			}
		}),
		table.ConnectContextMenuError(func(err error) {
			if s.onError != nil {
				s.onError(err)
			}
		}),
	}
	ctx.SetState(s)
	return table
}
func (v *TableViewView[T]) Update(ctx baseui.BuildContext, widget gui.Widget) {
	s, table := ctx.State().(*tableState[T]), widget.(*widgets.TableView)
	seen := make(map[string]bool)
	for _, c := range v.columns {
		if c == nil || c.id == "" || seen[c.id] {
			panic("widgets/ui: invalid or duplicate table column")
		}
		seen[c.id] = true
	}
	s.model = v.model
	s.onSelection = v.onSelection
	s.onCurrent = v.onCurrent
	s.onActivate = v.onActivate
	s.onSortRequest = v.onSortRequest
	s.contextMenu = v.contextMenu
	s.onError = v.onContextMenuError
	s.handles.Block()
	defer s.handles.Unblock()
	table.SetHScrollBarOptions(v.hScrollBar)
	table.SetVScrollBarOptions(v.vScrollBar)
	table.SetAutoLoad(v.autoLoad)
	table.SetSmoothWheel(v.smoothWheel)
	table.SetTouchInertia(v.touchInertia)
	table.SetPrefetchDistance(v.prefetchDistance)
	var next []*widgets.TableColumn
	var blocked signal.Handles
	defer func() { blocked.Unblock() }()
	for _, declaration := range v.columns {
		c := s.columns[declaration.id]
		if c == nil {
			c = &tableColumnState[T]{owner: s, column: widgets.NewTableColumn(declaration.id, declaration.title)}
			c.column.SetDelegate(c)
			c.handle = c.column.ConnectResize(func(width float32) {
				if c.owner.ctx != nil && c.onResize != nil {
					c.onResize(width)
				}
			})
			s.columns[declaration.id] = c
		}
		c.cell, c.onResize = declaration.cell, declaration.onResize
		c.handle.Block()
		blocked = append(blocked, c.handle)
		c.column.SetTitle(declaration.title)
		c.column.SetMinWidth(declaration.minWidth)
		c.column.SetMaxWidth(declaration.maxWidth)
		c.column.SetResizable(declaration.resizable)
		c.column.SetSortable(declaration.sortable)
		c.column.SetVisible(declaration.visible)
		c.column.SetExpand(declaration.expand)
		c.column.SetShrink(declaration.shrink)
		if declaration.fields.Check(tableColumnWidth) {
			c.column.SetWidth(declaration.width)
		}
		next = append(next, c.column)
	}
	table.SetColumns(next...)
	// SetColumns unbinds removed cells before their borrowed contexts expire.
	for id, c := range s.columns {
		if !seen[id] {
			c.handle.Disconnect()
			c.cell, c.onResize = nil, nil
			delete(s.columns, id)
		}
	}
	if !identity.SamePointer(table.Model(), v.model) {
		table.SetModel(v.model)
	}
	table.SetSelectionMode(v.mode)
	if v.fields.Check(tableSelection) {
		table.SetSelection(v.selection)
	}
	if v.fields.Check(tableCurrent) {
		table.SetCurrent(v.current)
	}
	if v.fields.Check(tableSort) {
		table.SetSort(v.sortColumn, v.sortOrder)
	}
	table.Refresh()
}
func (*TableViewView[T]) Unmount(ctx baseui.BuildContext, widget gui.Widget) {
	widget.(*widgets.TableView).SetAutoLoad(false)
	s := ctx.State().(*tableState[T])
	s.handles.Disconnect()
	for _, c := range s.columns {
		c.handle.Disconnect()
		c.cell, c.onResize = nil, nil
	}
	s.ctx, s.model = nil, nil
	s.onSelection, s.onCurrent, s.onActivate = nil, nil, nil
	s.onSortRequest, s.contextMenu, s.onError = nil, nil, nil
}

// This ordinary Container carries one declared subtree without imposing a
// second linear layout. Padding and alignment belong to the returned View.
type tableCellContent struct{ gui.WidgetBase }

func (w *tableCellContent) AddChild(child gui.Widget) { w.WidgetBase.AddChild(w, child) }

func (c *tableColumnState[T]) Setup() gui.Widget {
	w := new(tableCellContent)
	w.SetLayoutManager(layout.NewFillLayout())
	return w
}
func (c *tableColumnState[T]) Bind(row widgets.TableRow, widget gui.Widget) {
	s := c.owner
	ctx := s.ctx
	if ctx == nil {
		return
	}
	var view baseui.View
	if c.cell != nil && s.model != nil {
		view = c.cell(row, s.model.ItemAt(row.Index))
	}
	ctx.UpdateChildren(widget.(*tableCellContent), []baseui.View{view})
}
func (c *tableColumnState[T]) Unbind(_ widgets.TableRow, widget gui.Widget) {
	if ctx := c.owner.ctx; ctx != nil {
		ctx.UpdateChildren(widget.(*tableCellContent), nil)
	}
}
