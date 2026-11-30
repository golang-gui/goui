package widgets

import "github.com/golang-gui/goui/core/signal"

// TableColumn is mutable configuration owned by at most one TableView. Widths
// are DIP, including reserved grid lines. Cell content fills the remaining
// allocation; any padding or alignment belongs to that content Widget.
// It owns no native resources.
type TableColumn struct {
	id, title                 string
	width, minWidth, maxWidth float32
	allocatedWidth            float32
	resizable, sortable       bool
	visible, expand, shrink   bool
	delegate                  TableCellDelegate
	owner                     *TableView
	resize                    signal.Signal1[tableColumnResize]
}

type tableColumnResize struct {
	width    float32
	owner    *TableView
	revision uint64
}

func NewTableColumn(id, title string) *TableColumn {
	if id == "" {
		panic("widgets: empty table column ID")
	}
	return &TableColumn{id: id, title: title, width: 160, allocatedWidth: 160, minWidth: 40, resizable: true, visible: true, shrink: true}
}
func (c *TableColumn) ID() string    { return c.id }
func (c *TableColumn) Title() string { return c.title }
func (c *TableColumn) SetTitle(title string) {
	if c.title == title {
		return
	}
	c.title = title
	if c.owner != nil {
		c.owner.updateHeaders()
	}
}

// Visible reports whether the column participates in layout and input.
func (c *TableColumn) Visible() bool { return c.visible }

// SetVisible hides or shows the column without removing its configuration,
// width, display order or sort state. Hidden cell widgets may be recycled.
func (c *TableColumn) SetVisible(visible bool) {
	if c.visible == visible {
		return
	}
	if c.owner == nil || c.owner.Destroyed() {
		c.visible = visible
		return
	}
	c.owner.setColumnVisible(c, visible)
}

// Expand reports whether the column shares unused viewport width.
func (c *TableColumn) Expand() bool { return c.expand }

// SetExpand shares extra space equally among visible expanding columns, up to
// MaxWidth during automatic allocation. Allocation does not change Width or
// emit Resize.
func (c *TableColumn) SetExpand(expand bool) {
	if c.expand == expand {
		return
	}
	c.expand = expand
	if c.owner != nil {
		c.owner.columnsChanged()
	}
}

// Shrink reports whether allocation can reduce the column below Width.
func (c *TableColumn) Shrink() bool { return c.shrink }

// SetShrink lets automatic allocation and resizing another column reduce this
// column below Width, down to MinWidth. The default is true. Disabling shrink
// still lets the column give back extra space from Expand. Directly resizing
// this column continues to use Resizable and the configured width limits.
func (c *TableColumn) SetShrink(shrink bool) {
	if c.shrink == shrink {
		return
	}
	c.shrink = shrink
	if c.owner != nil {
		c.owner.columnsChanged()
	}
}

func (c *TableColumn) shrinkLimit() float32 {
	if c.shrink {
		return c.minWidth
	}
	return c.width
}

// Width returns the configured base width. Actual width follows Shrink and
// Expand; header and cell Snapshot bounds expose the allocation.
func (c *TableColumn) Width() float32    { return c.width }
func (c *TableColumn) MinWidth() float32 { return c.minWidth }
func (c *TableColumn) MaxWidth() float32 { return c.maxWidth }
func (c *TableColumn) clamp(width float32) float32 {
	if !splitFinite(width) {
		width = 0
	}
	width = max(c.minWidth, width)
	if c.maxWidth > 0 {
		width = min(width, max(c.minWidth, c.maxWidth))
	}
	return width
}

// SetWidth changes the base preference and resumes automatic column allocation.
// Setting the current value is a no-op, including controlled resize writeback.
func (c *TableColumn) SetWidth(width float32) {
	width = c.clamp(width)
	if c.width == width {
		return
	}
	c.width = width
	if c.owner != nil {
		c.owner.columnsChanged()
	} else {
		c.allocatedWidth = width
	}
}
func (c *TableColumn) SetMinWidth(width float32) {
	if !splitFinite(width) {
		width = 0
	}
	width = max(0, width)
	if c.minWidth == width {
		return
	}
	c.minWidth = width
	c.width = c.clamp(c.width)
	if c.owner != nil {
		c.owner.columnsChanged()
	} else {
		c.allocatedWidth = c.width
	}
}
func (c *TableColumn) SetMaxWidth(width float32) {
	if !splitFinite(width) {
		width = 0
	}
	width = max(0, width)
	if c.maxWidth == width {
		return
	}
	c.maxWidth = width
	c.width = c.clamp(c.width)
	if c.owner != nil {
		c.owner.columnsChanged()
	} else {
		c.allocatedWidth = c.width
	}
}
func (c *TableColumn) Resizable() bool { return c.resizable }
func (c *TableColumn) SetResizable(enabled bool) {
	if c.resizable == enabled {
		return
	}
	c.resizable = enabled
	if c.owner != nil {
		c.owner.updateHeaders()
	}
}
func (c *TableColumn) Sortable() bool { return c.sortable }
func (c *TableColumn) SetSortable(enabled bool) {
	if c.sortable == enabled {
		return
	}
	c.sortable = enabled
	if c.owner != nil {
		if !enabled && c.owner.sortColumn == c.id {
			c.owner.SetSort("", SortNone)
		}
		c.owner.updateHeaders()
	}
}
func (c *TableColumn) Delegate() TableCellDelegate { return c.delegate }

// SetDelegate explicitly reinstalls cell content, including the same object.
func (c *TableColumn) SetDelegate(delegate TableCellDelegate) {
	if c.owner == nil {
		c.delegate = delegate
		return
	}
	v := c.owner
	// Existing shells capture the previous delegate until unbound.
	c.delegate = delegate
	v.reinstallRows()
}

// ConnectResize observes user resizing and cancellation rollback. SetWidth is
// silent; declarative controlled widths can write application state here.
func (c *TableColumn) ConnectResize(fn func(float32)) signal.Handle {
	return c.resize.Connect(func(event tableColumnResize) {
		if c.width == event.width && c.owner == event.owner && event.owner.valid(event.revision) {
			fn(event.width)
		}
	})
}
func (c *TableColumn) emitResize() {
	if c.owner != nil {
		c.resize.Emit(tableColumnResize{c.width, c.owner, c.owner.revision})
	}
}
