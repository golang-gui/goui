package widgets

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"slices"
	"testing"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/graphics/software"
	"github.com/golang-gui/goui/style"
)

// 表格逻辑、无字体测量及正常输入分发回归；不创建原生窗口。
func TestTableFormattedHeaderSnapshot(t *testing.T) {
	source := `\{format\}\{bold:列名\}`
	column := NewTableColumn("column", source)
	header := newTableHeader(NewTableView(), column)
	if column.Title() != source || header.Snapshot().Text != "列名" {
		t.Fatal("表头语义应为纯文本，源标题不变")
	}
}

type tableRecord struct {
	id            string
	units, height float32
}
type tableTestModel struct {
	*gui.SliceListModel[tableRecord]
	connections, deliveries int
}

func (m *tableTestModel) RowID(index int) string { return m.ItemAt(index).id }
func (m *tableTestModel) ConnectItems(fn func()) signal.Handle {
	m.connections++
	return m.SliceListModel.ConnectItems(func() { m.deliveries++; fn() })
}

type tableTestContent struct {
	gui.WidgetBase
	units, height float32
	measures      int
	ink           graphics.Color
}

func (w *tableTestContent) Paint(p gui.Painter) {
	p.FillRect(geometry.Rectangle{Size: w.Rect().Size}, w.ink)
}

func (w *tableTestContent) Measure(c layout.Constraint) layout.Measurement {
	w.measures++
	width := min(w.units, c.Max.Width)
	lines := float32(1)
	if width > 0 {
		lines = max(1, float32(math.Ceil(float64(w.units/width))))
	}
	return layout.Measured(c.Clamp(geometry.Size{Width: width, Height: lines * w.height}))
}

type tableTestDelegate struct {
	model         *tableTestModel
	setups, binds int
	unbound       []TableRow
	setup         func() gui.Widget
	onUnbind      func()
}

func (d *tableTestDelegate) Setup() gui.Widget {
	d.setups++
	if d.setup != nil {
		return d.setup()
	}
	return &tableTestContent{}
}
func (d *tableTestDelegate) Bind(row TableRow, w gui.Widget) {
	d.binds++
	if content, ok := w.(*tableTestContent); ok {
		record := d.model.ItemAt(row.Index)
		content.units, content.height = record.units, record.height
		content.RequestLayout()
	}
}
func (d *tableTestDelegate) Unbind(row TableRow, _ gui.Widget) {
	d.unbound = append(d.unbound, row)
	if d.onUnbind != nil {
		d.onUnbind()
	}
}
func tableFixture(n int) (*TableView, *tableTestModel, *TableColumn, *tableTestDelegate) {
	data := make([]tableRecord, n)
	for i := range data {
		data[i] = tableRecord{fmt.Sprintf("r%d", i), 60, 20}
	}
	m := &tableTestModel{SliceListModel: gui.NewSliceListModel(data)}
	v := NewTableView()
	c := NewTableColumn("name", "Name")
	d := &tableTestDelegate{model: m}
	c.SetDelegate(d)
	v.SetColumns(c)
	v.SetModel(m)
	return v, m, c, d
}
func tableArrange(v *TableView, width, height float32) {
	size := geometry.Size{Width: width, Height: height}
	v.Measure(layout.Tight(size))
	v.Arrange(geometry.Rectangle{Size: size})
}
func tableKey(t *testing.T, d *gui.EventDispatcher, host gui.EventTarget, key events.Key, modifiers events.Modifiers) {
	t.Helper()
	if err := d.DispatchEvent(host, events.KeyEvent{EventType: events.KeyDown, Key: key, Modifiers: modifiers}); err != nil {
		t.Fatal(err)
	}
}
func tablePanic(t *testing.T, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatal("expected model/column contract panic")
		}
	}()
	fn()
}

// 边框、内容几何和斑马色；不创建桌面窗口或字体资源。
func TestTableViewCellContentFillsAllocation(t *testing.T) {
	old := gui.App
	gui.App = &separatorApp{sheet: style.Sheet(
		style.Name("table-view").Part("grid-horizontal").BorderWidth(5),
		style.Name("table-view").Part("grid-bottom").BorderWidth(5),
		style.Name("table-view").Part("grid-vertical").BorderWidth(7),
		style.Name("table-view").Part("grid-right").BorderWidth(7),
	)}
	t.Cleanup(func() { gui.App = old })
	v, m, column, _ := tableFixture(2)
	defer v.SetModel(nil)
	column.SetWidth(100)
	column.SetDelegate(&tableTestDelegate{model: m, setup: func() gui.Widget {
		return splitTestChild(20, 12)
	}})
	other := NewTableColumn("tall", "Tall")
	other.SetWidth(70)
	other.SetDelegate(&tableTestDelegate{model: m, setup: func() gui.Widget {
		return splitTestChild(30, 64)
	}})
	v.SetColumns(column, other)
	tableArrange(v, 220, 180)
	row := v.realized["r0"]
	if row.Rect().Height != 69 || row.cells[0].Rect().Height != 64 {
		t.Fatalf("row must use the tallest content plus one grid band: %v", row.Rect())
	}
	for i, want := range []geometry.Rectangle{geometry.Rect(0, 0, 93, 64), geometry.Rect(0, 0, 63, 64)} {
		if got := row.cells[i].content.Rect(); got != want {
			t.Fatalf("cell %d content=%v, want full allocation %v", i, got, want)
		}
	}
	// 末行同样预留独立底线，保持完整内容高度。
	if last := v.realized["r1"]; last.Rect().Height != 69 || last.cells[0].content.Rect().Height != 64 {
		t.Fatal("末行没有预留底线或压缩了内容高度")
	}
	column.SetMinWidth(0)
	column.SetWidth(3)
	tableArrange(v, 220, 180)
	if got := row.cells[0].content.Rect(); got != geometry.Rect(0, 0, 0, 64) {
		t.Fatalf("grid wider than the column produced an invalid content allocation: %v", got)
	}
}

func TestTableViewDecorationLayout(t *testing.T) {
	old := gui.App
	app := &separatorApp{sheet: style.Sheet(
		style.Name("table-view").BorderWidth(2).BorderColor(color.Black),
		// 完整表格样式把内部滚动宿主留为无框背景，本组仅验证最外层边框。
		style.Name("table-view").Part("frame").BackgroundColor(color.Transparent).BorderWidth(0).Radius(0),
		style.Name("table-view").Part("outline-horizontal").BorderWidth(0),
		style.Name("table-view").Part("outline-vertical").BorderWidth(0),
		style.Name("table-view").Part("outer-horizontal").BorderWidth(3),
		style.Name("table-view").Part("outer-vertical").BorderWidth(5),
		style.Name("table-view").Part("grid-horizontal").BorderWidth(6).BorderColor(color.Black),
		style.Name("table-view").Part("grid-bottom").BorderWidth(6).BorderColor(color.Black),
		style.Name("table-view").Part("grid-vertical").BorderWidth(12).BorderColor(color.Black),
		style.Name("table-view").Part("grid-right").BorderWidth(12).BorderColor(color.Black),
		// 本组只验证视口外框；完整内容边缘在独立回归中启用。
		style.Name("table-view").Part("grid-top").BorderWidth(0),
		style.Name("table-view").Part("grid-left").BorderWidth(0),
		style.Name("table-view").Part("header-separator").BorderWidth(3).ForegroundColor(color.Black),
	)}
	gui.App = app
	t.Cleanup(func() { gui.App = old })
	v, _, c, _ := tableFixture(2)
	c.SetWidth(80)
	other := NewTableColumn("other", "Other")
	other.SetWidth(80)
	c.SetResizable(false) // grid must not depend on the resize handle
	v.SetColumns(c, other)
	tableArrange(v, 200, 200)
	if v.headerViewport.Rect().Pos != (geometry.Point{X: 5, Y: 3}) || v.headerViewport.Rect().Height != 35 || v.scroll.Rect().X != 5 || v.scroll.Rect().Y != 38 || v.scroll.Rect().Width != 190 || v.scroll.Rect().Height != 159 {
		t.Fatalf("outer frame not reserved: header=%v scroll=%v", v.headerViewport.Rect(), v.scroll.Rect())
	}
	row := v.realized["r0"]
	content := row.cells[0].content.(*tableTestContent)
	if content.Rect() != geometry.Rect(0, 0, 68, 32) || row.Rect().Height != 38 || row.cells[0].Rect().Height != 32 {
		t.Fatalf("content squeezed by grid: content=%v row=%v cell=%v", content.Rect(), row.Rect(), row.cells[0].Rect())
	}
	if v.realized["r1"].Rect().Height != 38 || v.columnLineWidth(other) != 12 || row.cells[1].Rect().X != 80 {
		t.Fatal("末项未预留网格或改变了列位置")
	}
	for _, cell := range row.cells {
		h := v.headers[cell.column]
		if h.Rect().X != cell.Rect().X || h.Rect().Width != cell.Rect().Width {
			t.Fatal("header/cell allocation differs")
		}
	}
	if v.headers[c].handle.Visible() || len(v.Snapshot().Children) != 4 {
		t.Fatal("decoration changed handles or semantic child count")
	}
	t.Run("scrolled header retains outer frame offset", func(t *testing.T) {
		other.SetWidth(180)
		// 此用例验证横向滚动与外框，显式保持基础列宽。
		c.SetMinWidth(80)
		other.SetMinWidth(180)
		tableArrange(v, 200, 200)
		v.scroll.SetScrollX(32)
		tableArrange(v, 200, 200)
		if v.headerViewport.Rect().X != 5 || v.headerViewport.Rect().Y != 3 || v.headerRow.Rect().X != -32 || row.Rect().X != -32 {
			t.Fatal("horizontal synchronization discarded the frame inset")
		}
		if cell, header := row.cells[0].Snapshot().Bounds, v.headers[c].Snapshot().Bounds; cell.X != header.X || cell.Width != header.Width {
			t.Fatalf("scrolled cell/header geometry: %v %v", cell, header)
		}
	})

	t.Run("width changes remeasure but transparent color retains geometry", func(t *testing.T) {
		app.sheet = style.Sheet(style.Name("table-view").Part("grid-vertical").BorderWidth(12).BorderColor(color.Transparent))
		// Production SetStyleSheet uses the existing style invalidation path.
		// In this window-free fixture Refresh invalidates the bound cell layout.
		v.Refresh()
		tableArrange(v, 200, 200)
		if content.Rect().Width != 68 || row.Rect().Height != 32 {
			t.Fatal("transparent color unexpectedly released line space")
		}
		app.sheet = style.Sheet(style.Name("table-view").Part("grid-vertical").BorderWidth(0))
		v.Refresh()
		tableArrange(v, 200, 200)
		if content.Rect().Width != 80 || row.Rect().Height != 32 {
			t.Fatalf("grid removal retained stale measurement: %v %v", content.Rect(), row.Rect())
		}
	})
	t.Run("extreme widths and tiny viewport", func(t *testing.T) {
		app.sheet = style.Sheet(style.Name("table-view").BorderWidth(400), style.Name("table-view").Part("grid-vertical").BorderWidth(400))
		v.Refresh()
		tableArrange(v, 1, 1)
		if v.scroll.Rect().Width != 0 || v.scroll.Rect().Height != 0 || v.headerViewport.Rect().Pos != (geometry.Point{X: .5, Y: .5}) {
			t.Fatal("oversized frame produced negative geometry")
		}
		for _, width := range []float32{-1, float32(math.NaN()), float32(math.Inf(1))} {
			app.sheet = style.Sheet(style.Name("table-view").BorderWidth(width))
			if h, w := v.borderWidths(); h != 0 || w != 0 {
				t.Fatal("invalid line width entered geometry")
			}
		}
	})
}

type tablePixelSurface struct{ pixels *image.RGBA }

func (*tablePixelSurface) Transparent() bool { return true }
func (s *tablePixelSurface) Draw(img image.Image) error {
	s.pixels = image.NewRGBA(img.Bounds())
	draw.Draw(s.pixels, s.pixels.Bounds(), img, img.Bounds().Min, draw.Src)
	return nil
}

// Only adapt the operations used by these Paint methods, not GUI traversal.
type tablePixelPainter struct {
	gui.Painter
	native graphics.Painter
}

func (p *tablePixelPainter) SnapRect(r geometry.Rectangle) geometry.Rectangle {
	return p.native.SnapRect(r)
}

func (p *tablePixelPainter) FillRect(r geometry.Rectangle, ink graphics.Brush) {
	p.native.FillRect(r, ink)
}
func (p *tablePixelPainter) FillRoundRect(r geometry.Rectangle, radius float32, ink graphics.Brush) {
	p.native.FillRoundRect(r, radius, ink)
}
func (p *tablePixelPainter) DrawRect(r geometry.Rectangle, width float32, ink graphics.Brush) {
	p.native.DrawRect(r, width, ink)
}
func (p *tablePixelPainter) DrawRoundRect(r geometry.Rectangle, radius, width float32, ink graphics.Brush) {
	p.native.DrawRoundRect(r, radius, width, ink)
}
func tablePixels(t *testing.T, size geometry.Size, scale float32, paint func(*tablePixelPainter)) *image.RGBA {
	t.Helper()
	surface := new(tablePixelSurface)
	native, err := software.NewPainter(surface)
	if err != nil {
		t.Fatal(err)
	}
	defer native.Destroy()
	native.Begin(size.Width*scale, size.Height*scale, scale)
	native.Clear(graphics.Color{})
	func() {
		defer native.End()
		paint(&tablePixelPainter{native: native})
	}()
	return surface.pixels
}

func TestTableViewDecorationPixels(t *testing.T) {
	old := gui.App
	app := &separatorApp{}
	gui.App = app
	t.Cleanup(func() { gui.App = old })
	for _, scale := range []float32{1, 2} {
		t.Run(fmt.Sprintf("%gx", scale), func(t *testing.T) {
			app.sheet = style.Sheet(
				style.Name("table-view").Part("row").BackgroundColor(color.Transparent),
				style.Name("table-view").Part("grid-vertical").BorderWidth(12).BorderColor(color.NRGBA{R: 255, A: 128}),
				style.Name("table-view").Part("grid-right").BorderWidth(12).BorderColor(color.NRGBA{R: 255, A: 128}),
				style.Name("table-view").Part("grid-horizontal").BorderWidth(6).BorderColor(color.NRGBA{R: 255, A: 128}),
				style.Name("table-view").Part("grid-bottom").BorderWidth(6).BorderColor(color.NRGBA{R: 255, A: 128}),
			)
			v, _, c, _ := tableFixture(2)
			c.SetWidth(80)
			other := NewTableColumn("other", "Other")
			other.SetWidth(80)
			v.SetColumns(c, other)
			tableArrange(v, 200, 200)
			row := v.realized["r0"]
			content := row.cells[0].content.(*tableTestContent)
			content.ink = graphics.ColorOf(color.RGBA{G: 255, A: 255})
			pixels := tablePixels(t, row.Rect().Size, scale, func(p *tablePixelPainter) {
				row.Paint(p)
				p.native.SetTransform(geometry.Translate(content.Rect().X, content.Rect().Y))
				content.Paint(p) // fills every allocated content pixel, drawn after the lines
			})
			// Integer DIP bands have full physical-pixel coverage at 1x/2x.
			// Compare premultiplied RGBA, with 1 channel step for 8-bit rounding.
			for _, sample := range []struct {
				x, y int
				want color.RGBA
			}{{69, 20, color.RGBA{R: 128, A: 128}}, {79, 37, color.RGBA{R: 128, A: 128}}, {100, 33, color.RGBA{R: 128, A: 128}}, {0, 0, color.RGBA{G: 255, A: 255}}, {67, 31, color.RGBA{G: 255, A: 255}}, {67, 20, color.RGBA{G: 255, A: 255}}, {159, 20, color.RGBA{R: 128, A: 128}}} {
				got := pixels.RGBAAt(sample.x*int(scale), sample.y*int(scale))
				for i, channel := range []uint8{got.R, got.G, got.B, got.A} {
					want := []uint8{sample.want.R, sample.want.G, sample.want.B, sample.want.A}[i]
					if abs := math.Abs(float64(channel) - float64(want)); abs > 1 {
						t.Fatalf("sample (%d,%d): %v want %v", sample.x, sample.y, got, sample.want)
					}
				}
			}
			// Outer corner belongs to the horizontal side exactly once.
			app.sheet = style.Sheet(style.Name("table-view").BackgroundColor(color.Transparent).BorderWidth(4).BorderColor(color.NRGBA{R: 255, A: 128}))
			pixels = tablePixels(t, v.Rect().Size, scale, func(p *tablePixelPainter) { v.Paint(p) })
			if got := pixels.RGBAAt(int(scale), int(scale)); got != (color.RGBA{R: 128, A: 128}) {
				t.Fatalf("outer corner painted more than once: %v", got)
			}
			// Header vertical lines remain when the column is not resizable.
			app.sheet = style.Sheet(style.Name("table-view").Part("grid-vertical").BorderWidth(12).BorderColor(color.Black))
			c.SetResizable(false)
			h := v.headers[c]
			pixels = tablePixels(t, h.Rect().Size, scale, func(p *tablePixelPainter) { h.Paint(p) })
			if got := pixels.RGBAAt(79*int(scale), 4*int(scale)); got != (color.RGBA{A: 255}) {
				t.Fatalf("nonresizable header lost its grid: %v", got)
			}
		})
	}
}

// 末行、末列的网格属于数据区；内容少于视口时也必须收口。
// 无背景透明画布，整数DIP色带在1x／2x满覆盖，比较预乘RGBA，容差仅一级8位量化。
func TestTableViewTrailingGrid(t *testing.T) {
	old := gui.App
	app := &separatorApp{}
	gui.App = app
	t.Cleanup(func() { gui.App = old })
	for _, rows := range []int{0, 1, 3} {
		for _, columns := range []int{1, 3} {
			for _, widths := range []geometry.Size{{}, {Height: 2}, {Width: 4}, {Width: 4, Height: 2}} {
				for _, alpha := range []uint8{128, 255} {
					for _, scale := range []float32{1, 2} {
						t.Run(fmt.Sprintf("rows%d/cols%d/lines%v/a%d/%gx", rows, columns, widths, alpha, scale), func(t *testing.T) {
							ink := color.RGBA{R: alpha, A: alpha}
							green := color.RGBA{G: 255, A: 255}
							blue := color.RGBA{B: 255, A: 255}
							app.sheet = style.Sheet(
								style.Name("table-view").Part("grid-vertical").BorderWidth(widths.Width).BorderColor(ink),
								style.Name("table-view").Part("grid-right").BorderWidth(widths.Width).BorderColor(ink),
								style.Name("table-view").Part("grid-horizontal").BorderWidth(widths.Height).BorderColor(ink),
								style.Name("table-view").Part("grid-bottom").BorderWidth(widths.Height).BorderColor(ink),
								style.Name("table-view").Part("header-separator").BorderWidth(2).ForegroundColor(blue),
							)
							if rows == 0 {
								app.sheet = style.Sheet(
									style.Name("table-view").Part("grid-vertical").BorderWidth(widths.Width).BorderColor(ink),
									style.Name("table-view").Part("grid-right").BorderWidth(widths.Width).BorderColor(ink),
									style.Name("table-view").Part("grid-bottom").BorderWidth(2).BorderColor(blue),
								)
							}
							v, m, first, _ := tableFixture(rows)
							defer v.SetModel(nil)
							all := []*TableColumn{first}
							for i := 1; i < columns; i++ {
								all = append(all, NewTableColumn(fmt.Sprint(i), "Column"))
							}
							for _, c := range all {
								c.SetWidth(80)
								c.SetDelegate(&tableTestDelegate{model: m})
							}
							v.SetColumns(all...)
							tableArrange(v, 320, 220)
							pixel := func(img *image.RGBA, x, y float32, want color.RGBA) {
								t.Helper()
								got := img.RGBAAt(int(x*scale), int(y*scale))
								for i, channel := range []uint8{got.R, got.G, got.B, got.A} {
									if delta := int(channel) - int([]uint8{want.R, want.G, want.B, want.A}[i]); delta < -1 || delta > 1 {
										t.Fatalf("网格像素(%g,%g)=%v，预期%v", x, y, got, want)
									}
								}
							}
							for _, row := range v.realized {
								if row.Rect().Height != 32+widths.Height {
									t.Fatalf("行%q未预留底线或压缩内容：%v", row.bound.ID, row.Rect())
								}
								img := tablePixels(t, geometry.Size{Width: v.columnWidth + 8, Height: row.Rect().Height + 8}, scale, func(p *tablePixelPainter) {
									row.Paint(p)
									for _, cell := range row.cells {
										content := cell.content.(*tableTestContent)
										if content.Rect().Size != (geometry.Size{Width: 80 - widths.Width, Height: 32}) {
											t.Fatalf("单元格没有避让尾边：%v", content.Rect())
										}
										content.ink = graphics.ColorOf(green)
										p.native.SetTransform(geometry.Translate(cell.Rect().X+content.Rect().X, content.Rect().Y))
										content.Paint(p) // 后画且填满内容，不能覆盖已预留的网格。
									}
								})
								vertical, horizontal := green, green
								if widths.Width > 0 {
									vertical = ink
								}
								if widths.Height > 0 {
									horizontal = ink
								}
								pixel(img, v.columnWidth-1, 10, vertical)
								pixel(img, 10, row.Rect().Height-1, horizontal)
								corner := vertical
								if widths.Height > 0 {
									corner = ink // 横线拥有交点，半透明alpha不能叠加。
								}
								pixel(img, v.columnWidth-1, row.Rect().Height-1, corner)
								pixel(img, v.columnWidth+2, 10, color.RGBA{})
								pixel(img, 10, row.Rect().Height+2, color.RGBA{})
							}
							if len(v.realized) != rows {
								t.Fatalf("少量／空数据生成了错误的行数：%d，预期%d", len(v.realized), rows)
							}
							header := v.headers[all[len(all)-1]]
							img := tablePixels(t, header.Rect().Size, scale, func(p *tablePixelPainter) { header.Paint(p) })
							want := color.RGBA{}
							if widths.Width > 0 {
								want = ink
							}
							pixel(img, 79, 10, want)
							pixel(img, 79, header.Rect().Height-1, blue)
						})
					}
				}
			}
		}
	}
}

func TestTableViewTrailingGridChanges(t *testing.T) {
	old := gui.App
	gui.App = &separatorApp{sheet: style.Sheet(
		style.Name("table-view").Part("grid-vertical").BorderWidth(4),
		style.Name("table-view").Part("grid-right").BorderWidth(4),
		style.Name("table-view").Part("grid-horizontal").BorderWidth(2),
		style.Name("table-view").Part("grid-bottom").BorderWidth(2),
	)}
	t.Cleanup(func() { gui.App = old })
	v, m, first, _ := tableFixture(2)
	defer v.SetModel(nil)
	first.SetWidth(80)
	last := NewTableColumn("last", "Last")
	last.SetWidth(80)
	last.SetDelegate(&tableTestDelegate{model: m})
	v.SetColumns(first, last)
	check := func(count int, column *TableColumn) {
		t.Helper()
		tableArrange(v, 320, 220)
		row := v.realized[m.RowID(count-1)]
		cell := row.cells[len(row.cells)-1]
		if len(v.realized) != count || cell.column != column || cell.content.Rect().Width != 76 ||
			row.Rect().Height != 34 || cell.content.Rect().Height != 32 ||
			v.headers[column].Rect().X != cell.Rect().X {
			t.Fatalf("增删／隐藏后末项没有保持网格避让：rows=%d row=%v cell=%v", len(v.realized), row.Rect(), cell.content.Rect())
		}
	}
	check(2, last)
	last.SetVisible(false)
	check(2, first)
	m.Append(tableRecord{"new", 60, 20})
	check(3, first)
	m.Modify(func(rows []tableRecord) []tableRecord { return rows[:2] })
	check(2, first)
	last.SetVisible(true)
	check(2, last)
}

func TestTableViewCurrentFocusAppearance(t *testing.T) {
	old := gui.App
	app := &separatorApp{}
	gui.App = app
	t.Cleanup(func() { gui.App = old })
	for _, scale := range []float32{1, 2} {
		t.Run(fmt.Sprintf("%gx", scale), func(t *testing.T) {
			rules := []style.Rule{
				style.Name("table-view").Part("row").BackgroundColor(color.White).BorderWidth(0).Radius(4),
				style.Name("table-view").Part("row-selected").BackgroundColor(color.RGBA{G: 255, A: 255}),
				// current 故意有不透明背景，不能覆盖选中底色。
				style.Name("table-view").Part("row-current").BackgroundColor(color.RGBA{R: 255, A: 255}).BorderColor(color.RGBA{B: 255, A: 255}).BorderWidth(0),
				style.Name("table-view").Part("row-current").State(style.FocusVisible).BorderWidth(1),
			}
			app.sheet = style.Sheet(rules...)
			v, _, column, _ := tableFixture(2)
			column.SetResizable(false)        // Isolate the row hint from focusable resize handles.
			owner := gui.NewPopover(nil, nil) // Lazy root: no native surface or desktop.
			owner.SetWidget(v)
			defer owner.Destroy()
			tableArrange(v, 300, 180)
			row := v.realized["r0"]
			input := owner.(gui.ModalTarget)
			dispatch := func(event events.Event) {
				t.Helper()
				if err := input.DispatchEvent(event); err != nil {
					t.Fatal(err)
				}
			}
			click := func() {
				point := row.Snapshot().Bounds.Pos.Add(geometry.Point{X: 20, Y: 10})
				dispatch(events.PointerEvent{EventType: events.PointerDown, Position: point, Button: events.PointerButtonLeft, Buttons: events.PointerButtonLeftDown})
				dispatch(events.PointerEvent{EventType: events.PointerUp, Position: point, Button: events.PointerButtonLeft})
			}
			check := func(x int, want color.RGBA) {
				t.Helper()
				pixels := tablePixels(t, row.Rect().Size, scale, func(p *tablePixelPainter) { row.Paint(p) })
				// Sample the straight left edge (away from the rounded corners)
				// and the interior in opaque premultiplied sRGB. Integer DIP
				// bands have full coverage at 1x/2x, so no tolerance is needed.
				if got := pixels.RGBAAt(x*int(scale), 12*int(scale)); got != want {
					t.Fatalf("sample x=%d: %v, want %v (focus-visible=%v)", x, got, want, v.FocusVisible())
				}
				// 行壳撑满视口，背景和Current轮廓仍只能占用实际列宽。
				if got := pixels.RGBAAt(int((v.columnWidth+1)*scale), 12*int(scale)); got != (color.RGBA{}) {
					t.Fatalf("焦点／背景超出末列：%v (focus-visible=%v)", got, v.FocusVisible())
				}
			}
			green, blue := color.RGBA{G: 255, A: 255}, color.RGBA{B: 255, A: 255}
			click()
			if !v.Focused() || v.FocusVisible() || v.Current() != "r0" || !slices.Equal(v.Selection(), []string{"r0"}) {
				t.Fatal("pointer input did not focus/select the current record without a keyboard hint")
			}
			check(0, green)
			dispatch(events.KeyEvent{EventType: events.KeyDown, Key: events.KeyTab})
			if !v.FocusVisible() {
				t.Fatal("Tab did not enable the keyboard hint")
			}
			check(0, blue)
			check(int(v.columnWidth)-1, blue)
			check(1, green)
			check(10, green)
			dispatch(events.PointerEvent{EventType: events.PointerMove, Position: row.Snapshot().Bounds.Pos.Add(geometry.Point{X: 25, Y: 12})})
			check(0, blue) // Hover alone must not clear the keyboard hint.
			click()
			if v.FocusVisible() {
				t.Fatal("click on the same current record retained the keyboard hint")
			}
			check(0, green)
			// The widget forwards state instead of prohibiting pointer outlines:
			// applications may explicitly opt into their own current decoration.
			app.sheet = style.Sheet(append(rules, style.Name("table-view").Part("row-current").BorderWidth(2))...)
			check(1, blue)
			check(int(v.columnWidth)-1, blue)
			owner.(gui.EventTarget).SetFocusedWidget(nil)
			check(1, green)
		})
	}
}

func TestTableViewAlternateRowsAndStatePriority(t *testing.T) {
	old := gui.App
	app := &separatorApp{sheet: style.Sheet(
		style.Name("table-view").Part("row").BackgroundColor(color.White),
		style.Name("table-view").Part("row-alternate").BackgroundColor(color.RGBA{R: 220, G: 220, B: 220, A: 255}),
		style.Name("table-view").Part("row").State(style.Hovered).BackgroundColor(color.RGBA{B: 255, A: 255}),
		style.Name("table-view").Part("row").State(style.Pressed).BackgroundColor(color.RGBA{G: 255, A: 255}),
		style.Name("table-view").Part("row-selected").BackgroundColor(color.RGBA{R: 255, A: 255}),
	)}
	gui.App = app
	t.Cleanup(func() { gui.App = old })
	v, m, column, _ := tableFixture(1000)
	tableArrange(v, 200, 160)
	check := func(row *tableRow, want color.RGBA) {
		t.Helper()
		for _, scale := range []float32{1, 2} {
			pixels := tablePixels(t, row.Rect().Size, scale, func(p *tablePixelPainter) { row.Paint(p) })
			// 均采样直边内的满覆盖像素，预乘RGBA精确相等；末列外侧应保持透明。
			for _, x := range []float32{0, v.columnWidth - 2} {
				if got := pixels.RGBAAt(int(x*scale), int(10*scale)); got != want {
					t.Fatalf("row=%s index=%d background=%v want=%v at %gx x=%g", row.bound.ID, row.bound.Index, got, want, scale, x)
				}
			}
			if got := pixels.RGBAAt(int((v.columnWidth+1)*scale), int(10*scale)); got != (color.RGBA{}) {
				t.Fatalf("行%q背景超出末列：%v at %gx", row.bound.ID, got, scale)
			}
		}
	}
	check(v.realized["r0"], color.RGBA{R: 255, G: 255, B: 255, A: 255})
	row := v.realized["r1"]
	check(row, color.RGBA{R: 220, G: 220, B: 220, A: 255})
	testWidgetHover(t, row, true)
	check(row, color.RGBA{B: 255, A: 255})
	row.SetState(style.Pressed, true)
	check(row, color.RGBA{G: 255, A: 255})
	v.SetSelection([]string{"r1"})
	check(row, color.RGBA{R: 255, A: 255})
	v.SetSelection(nil)
	testWidgetHover(t, row, false)
	row.SetState(style.Pressed, false)
	m.Modify(func(rows []tableRecord) []tableRecord { rows[0], rows[1] = rows[1], rows[0]; return rows })
	tableArrange(v, 200, 160)
	check(v.realized["r1"], color.RGBA{R: 255, G: 255, B: 255, A: 255})
	v.Reveal("r999")
	tableArrange(v, 200, 160)
	check(v.realized["r999"], color.RGBA{R: 220, G: 220, B: 220, A: 255})
	column.SetExpand(true)
	tableArrange(v, 260, 160)
	if v.columnWidth <= column.Width() {
		t.Fatal("伸展列没有占用额外视口宽度")
	}
	check(v.realized["r999"], color.RGBA{R: 220, G: 220, B: 220, A: 255})
	column.SetExpand(false)
	tableArrange(v, 260, 160)
	if v.realized["r999"].Rect().Width <= v.columnWidth {
		t.Fatal("回归场景没有形成末列右侧空白")
	}
	check(v.realized["r999"], color.RGBA{R: 220, G: 220, B: 220, A: 255})
}
func TestTableViewColumnsAndIdentity(t *testing.T) {
	t.Run("configuration and ownership", func(t *testing.T) {
		v, _, c, _ := tableFixture(3)
		if c.Width() != 160 || c.MinWidth() != 40 || c.MaxWidth() != 0 || !c.Resizable() || c.Sortable() || !v.Focusable() || v.MainWeight() != 1 {
			t.Fatal("wrong defaults")
		}
		calls := 0
		c.ConnectResize(func(float32) { calls++ })
		c.SetWidth(-1)
		if c.Width() != 40 {
			t.Fatal("minimum not honored")
		}
		c.SetMinWidth(80)
		c.SetMaxWidth(60)
		c.SetWidth(100)
		if c.Width() != 80 {
			t.Fatal("inverted range not normalized")
		}
		c.SetMinWidth(float32(math.NaN()))
		c.SetMaxWidth(float32(math.Inf(1)))
		c.SetWidth(120)
		if c.Width() != 120 || calls != 0 {
			t.Fatal("programmatic width emitted user Resize")
		}
		copy := v.Columns()
		copy[0] = nil
		if v.Columns()[0] != c {
			t.Fatal("Columns leaked backing slice")
		}
		other := NewTableView()
		tablePanic(t, func() { other.SetColumns(c) })
		tablePanic(t, func() { v.SetColumns(c, NewTableColumn(c.ID(), "duplicate")) })
		if c.owner != v || len(v.Columns()) != 1 {
			t.Fatal("invalid collection partially mutated ownership")
		}
		v.SetColumns()
		other.SetColumns(c)
		if c.owner != other {
			t.Fatal("removed column not reusable")
		}
	})
	t.Run("invalid model IDs", func(t *testing.T) {
		for _, ids := range [][]string{{""}, {"x", "x"}} {
			tablePanic(t, func() {
				v, m, _, _ := tableFixture(0)
				data := make([]tableRecord, len(ids))
				for i, id := range ids {
					data[i].id = id
				}
				m.SetItems(data)
				v.SetModel(m)
			})
		}
	})
	t.Run("zero columns and empty model", func(t *testing.T) {
		v, m, c, d := tableFixture(0)
		c.SetWidth(500)
		c.SetMinWidth(500) // 空模型仍须保留超出视口的最小列宽。
		tableArrange(v, 200, 150)
		if v.scroll.Snapshot().MaxScrollX <= 0 || d.setups != 0 {
			t.Fatal("empty model lost column extent or realized rows")
		}
		m.Append(tableRecord{"one", 60, 20})
		v.SetColumns()
		tableArrange(v, 200, 150)
		if len(v.rowIDs) != 1 || len(v.realized) != 0 {
			t.Fatal("zero columns lost data or realized records")
		}
	})
}
func TestTableViewStateModelAndSignals(t *testing.T) {
	v, m, c, _ := tableFixture(5)
	defer v.SetModel(nil)
	v.SetSelectionMode(SelectionMultiple)
	v.SetSelection([]string{"r3", "r1", "missing", "r1"})
	v.SetCurrent("r2")
	if !slices.Equal(v.Selection(), []string{"r1", "r3"}) || v.Current() != "r2" {
		t.Fatal("state normalization")
	}
	changes := 0
	v.ConnectSelection(func(ids []string) {
		changes++
		if len(ids) > 0 {
			ids[0] = "mutated"
		}
	})
	v.ConnectSelection(func(ids []string) {
		if len(ids) > 0 && ids[0] == "mutated" {
			t.Fatal("signal receivers share a slice")
		}
	})
	m.Modify(func(rows []tableRecord) []tableRecord { slices.Reverse(rows); return rows })
	if changes != 0 || v.Current() != "r2" || !slices.Equal(v.Selection(), []string{"r3", "r1"}) {
		t.Fatal("reorder changed logical selection")
	}
	v.SetCurrent("r3")
	m.Remove(1) // r3 at index 1; next record r2
	if v.Current() != "r2" || !slices.Equal(v.Selection(), []string{"r2", "r1"}) {
		t.Fatalf("delete normalization: %s %v", v.Current(), v.Selection())
	}
	v.SetSelection(nil)
	v.SetCurrent("r0")
	m.Remove(m.ItemsCount() - 1)
	if len(v.Selection()) != 0 || v.Current() != "r1" {
		t.Fatal("deleting unselected Current introduced selection")
	}
	c.SetSortable(true)
	v.SetSort(c.ID(), SortDescending)
	tableArrange(v, 200, 120)
	v.scroll.SetScrollY(20)
	v.SetModel(m)
	if m.connections != 2 || v.Current() != "" || len(v.Selection()) != 0 || v.sortOrder != SortNone || v.scroll.ScrollY() != 0 {
		t.Fatal("same model installation did not reset state")
	}
	m.Append(tableRecord{"new", 60, 20})
	if m.deliveries != 4 {
		t.Fatalf("subscription leak: %d", m.deliveries)
	}
	v.SetSelectionMode(SelectionSingle)
	v.SetSelection([]string{"new", "r1"})
	if !slices.Equal(v.Selection(), []string{"new"}) {
		t.Fatal("single selection input order")
	}
	other := NewTableView()
	other.SetModel(m)
	defer other.SetModel(nil)
	if len(other.Selection()) != 0 {
		t.Fatal("shared model shared view state")
	}
}
func TestTableViewLayoutVirtualizationAndRefresh(t *testing.T) {
	v, m, c, d := tableFixture(10000)
	defer v.SetModel(nil)
	second := NewTableColumn("other", "Other")
	second.SetWidth(120)
	// 固定宽度的虚拟化与横向滚动场景；收缩另有独立回归。
	c.SetMinWidth(160)
	second.SetMinWidth(120)
	v.SetColumns(c, second)
	m.Set(0, tableRecord{"r0", 360, 20})
	tableArrange(v, 240, 180)
	row := v.realized["r0"]
	// Basic now supplies the existing 1 DIP horizontal grid by default. It
	// reserves a separate band; the wrapped cell keeps all 60 DIP of content.
	if row.Rect().Height != 61 || row.cells[0].Rect().Height != 60 || row.cells[0].Rect().Width != 160 || row.cells[1].Rect().X != 160 {
		t.Fatalf("fixed column wrapping: row=%v cells=%v", row.Rect(), row.cells[0].Rect())
	}
	preferred := v.Measure(layout.Unbounded())
	// The scrollable body still has no intrinsic viewport width. Basic's
	// 1 DIP outer border contributes exactly 2 DIP to the measured width.
	if len(v.realized) > 8 || d.setups > 8 || preferred.Height > 1000 || preferred.Width != 2 {
		t.Fatalf("table measurement/virtualization: preferred=%v realized=%d setups=%d", preferred, len(v.realized), d.setups)
	}
	v.scroll.SetScrollX(32)
	v.scroll.SetScrollY(1500)
	if v.headerRow.Rect().X != -32 || v.headerViewport.Rect().Y != 1 || v.headerViewport.Rect().Width != v.body.Rect().Width {
		t.Fatalf("header not synchronized inside 1 DIP frame: header=%v viewport=%v body=%v", v.headerRow.Rect(), v.headerViewport.Rect(), v.body.Rect())
	}
	for _, r := range v.realized {
		if r.Rect().X != -32 || r.cells[1].Rect().X != 160 {
			t.Fatal("header/body column geometry diverged")
		}
	}
	for i := 0; i < 100; i++ {
		v.scroll.SetScrollY(float32(i * 1000))
	}
	if d.setups > 20 {
		t.Fatalf("unbounded row pool: setups=%d", d.setups)
	}
	v.scroll.SetScrollY(0)
	tableArrange(v, 240, 180)
	row = v.realized["r0"]
	shell := row.cells[0].content
	c.SetMinWidth(40)
	c.SetWidth(80)
	tableArrange(v, 240, 180)
	if row.cells[0].content != shell || row.Rect().Height != 101 || row.cells[0].Rect().Height != 100 || row.cells[1].Rect().X != 80 {
		t.Fatalf("resize lost content or cached old height: %v", row.Rect())
	}
	content := shell.(*tableTestContent)
	content.height = 30
	content.RequestLayout()
	tableArrange(v, 240, 180)
	if row.Rect().Height != 151 || row.cells[0].Rect().Height != 150 {
		t.Fatalf("local layout invalidation ignored: %v", row.Rect())
	}
	v.Refresh()
	tableArrange(v, 240, 180)
	if row.Rect().Height != 101 || row.cells[0].Rect().Height != 100 {
		t.Fatal("Refresh did not rebind content")
	}
	bindings := d.binds
	tableArrange(v, 240, 180)
	if d.binds != bindings {
		t.Fatal("ordinary layout rebinds every row")
	}
	v.SetColumns(second, c)
	tableArrange(v, 240, 180)
	if row.cells[1].content != shell || row.cells[1].Rect().X != 120 {
		t.Fatal("column reorder recreated retained content")
	}
}
func TestTableViewUnboundedMeasurement(t *testing.T) {
	v, _, _, d := tableFixture(10000)
	defer v.SetModel(nil)
	// Make the header tall enough to expose sentinel subtraction regardless
	// of the platform's font metrics (Inf - 80 is a finite float32 value).
	v.headerRow.SetMinSize(geometry.Size{Height: 80})
	for _, tc := range []struct {
		name string
		max  geometry.Size
		want geometry.Size
	}{
		{"both-unbounded", geometry.Size{Width: layout.Inf, Height: layout.Inf}, geometry.Size{Width: 2, Height: 82}},
		{"height-unbounded", geometry.Size{Width: 200, Height: layout.Inf}, geometry.Size{Width: 200, Height: 82}},
		{"width-unbounded", geometry.Size{Width: layout.Inf, Height: 180}, geometry.Size{Width: 2, Height: 180}},
		{"finite", geometry.Size{Width: 200, Height: 180}, geometry.Size{Width: 200, Height: 180}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := v.Measure(layout.Loose(tc.max)).Size; got != tc.want {
				t.Fatalf("measurement=%v, want %v", got, tc.want)
			}
			if len(v.realized) != 0 || d.setups != 0 {
				t.Fatalf("Measure realized rows: realized=%d setups=%d", len(v.realized), d.setups)
			}
		})
	}
}
func TestTableViewDelegateLifecycleAndFocus(t *testing.T) {
	v, m, c, d := tableFixture(50)
	host := gui.NewPopover(nil, nil)
	host.SetWidget(v)
	defer host.Destroy()
	tableArrange(v, 240, 160)
	old := len(v.realized)
	replacement := &tableTestDelegate{model: m}
	c.SetDelegate(replacement)
	if len(d.unbound) != old || len(replacement.unbound) != 0 {
		t.Fatal("replacement unbound with new delegate")
	}
	tableArrange(v, 240, 160)
	before := replacement.setups
	c.SetDelegate(replacement)
	tableArrange(v, 240, 160)
	if replacement.setups <= before {
		t.Fatal("explicit same delegate reinstall retained its shells")
	}
	row := v.realized["r0"]
	content := row.cells[0].content.(*tableTestContent)
	content.SetFocusable(true)
	focusHost := host.(gui.EventTarget)
	focusHost.SetFocusedWidget(content)
	v.scroll.SetScrollY(1000)
	if focusHost.FocusedWidget() != v {
		t.Fatal("recycled cell carried focus to another record")
	}
	count := len(replacement.unbound)
	host.SetWidget(nil)
	if len(replacement.unbound) <= count {
		t.Fatal("unmount failed to unbind visible cells")
	}
	count = len(replacement.unbound)
	host.SetWidget(v)
	tableArrange(v, 240, 160)
	if len(replacement.unbound) != count {
		t.Fatal("remount duplicated Unbind")
	}
	count = len(replacement.unbound)
	visible := len(v.list.VisibleIndexes())
	v.SetColumns()
	if len(replacement.unbound)-count != visible {
		t.Fatal("column removal failed to unbind each cell exactly once")
	}
}

func TestTableViewIncrementalRowsPreserveEditorFocus(t *testing.T) {
	v, m, column, delegate := tableFixture(3)
	delegate.setup = func() gui.Widget { return gui.NewTextInput() }
	column.SetDelegate(delegate)
	host := gui.NewPopover(nil, nil)
	host.SetWidget(v)
	defer host.Destroy()
	tableArrange(v, 240, 260)
	row := v.realized["r2"]
	editor := row.cells[0].content.(*gui.TextInput)
	editor.SetText("abc")
	editor.SetSelection(gui.TextSelection{Anchor: 1, Caret: 2})
	focus := host.(gui.EventTarget)
	if !focus.SetFocusedWidget(editor) {
		t.Fatal("未建立编辑焦点")
	}
	unbound := len(delegate.unbound)
	check := func(index int) {
		t.Helper()
		if focus.FocusedWidget() != editor || v.realized["r2"] != row || row.cells[0].content != editor ||
			editor.Selection() != (gui.TextSelection{Anchor: 1, Caret: 2}) || row.bound.Index != index ||
			len(delegate.unbound) != unbound {
			t.Fatal("未受影响的编辑器、焦点、选区或绑定身份丢失", row.bound, delegate.unbound)
		}
	}
	m.Append(tableRecord{"new", 60, 20})
	tableArrange(v, 240, 260)
	check(2)
	m.Insert(0, tableRecord{"prefix", 60, 20})
	tableArrange(v, 240, 260)
	check(3)
	m.Remove(0)
	unbound++
	tableArrange(v, 240, 260)
	check(2)
	m.Remove(2)
	if focus.FocusedWidget() != v || editor.Root() != nil {
		t.Fatal("真正删除编辑行时未正常移交焦点")
	}
}

func TestTableRowChangeRanges(t *testing.T) {
	for _, tc := range []struct {
		name          string
		before, after []string
		want          gui.ListChange
	}{
		{"追加", []string{"a", "b"}, []string{"a", "b", "c"}, gui.ListChange{Position: 2, Added: 1}},
		{"插入", []string{"a", "b"}, []string{"a", "c", "b"}, gui.ListChange{Position: 1, Added: 1}},
		{"删除", []string{"a", "b", "c"}, []string{"a", "c"}, gui.ListChange{Position: 1, Removed: 1}},
		{"替换", []string{"a", "b", "c"}, []string{"a", "x", "c"}, gui.ListChange{Position: 1, Removed: 1, Added: 1}},
		{"重排", []string{"a", "b", "c", "d"}, []string{"a", "c", "b", "d"}, gui.ListChange{Position: 1, Removed: 2, Added: 2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tableRowChange(tc.before, tc.after); got != tc.want {
				t.Fatal("行结构范围错误", got, tc.want)
			}
		})
	}
}

func TestTableViewInputSortResizeAndContextMenu(t *testing.T) {
	v, _, c, _ := tableFixture(8)
	defer v.SetModel(nil)
	v.SetSelectionMode(SelectionMultiple)
	c.SetSortable(true)
	tableArrange(v, 300, 180)
	host, d := &tabInputHost{root: v}, new(gui.EventDispatcher)
	click := func(y float32, mods events.Modifiers) {
		for _, kind := range []events.EventType{events.PointerDown, events.PointerUp} {
			if err := d.DispatchEvent(host, events.PointerEvent{EventType: kind, Position: geometry.Point{X: 30, Y: y}, Button: events.PointerButtonLeft, Modifiers: mods}); err != nil {
				t.Fatal(err)
			}
		}
	}
	primary, _ := gui.ModPrimary.Resolve()
	click(48, 0)
	click(80, primary)
	click(112, events.ModifierShift)
	if !slices.Equal(v.Selection(), []string{"r1", "r2"}) || v.Current() != "r2" {
		t.Fatalf("click/range: %v %s", v.Selection(), v.Current())
	}
	host.focus = v
	tableKey(t, d, host, events.KeyArrowDown, primary)
	if v.Current() != "r3" || !slices.Equal(v.Selection(), []string{"r1", "r2"}) {
		t.Fatal("Primary navigation changed selection")
	}
	tableKey(t, d, host, events.KeyA, primary)
	if len(v.Selection()) != 8 {
		t.Fatal("Primary+A")
	}
	activated := ""
	v.ConnectActivate(func(id string) { activated = id })
	tableKey(t, d, host, events.KeyEnter, 0)
	if activated != "r3" {
		t.Fatal("Enter activate")
	}
	sorted := 0
	v.ConnectSortRequest(func(id string, order SortOrder) {
		sorted++
		if id != "name" || order != SortAscending {
			t.Fatal("wrong sort request")
		}
	})
	dispatchTabPointer(t, d, host, events.PointerDown, 30, 16)
	dispatchTabPointer(t, d, host, events.PointerUp, 30, 16)
	if sorted != 1 || v.sortOrder != SortNone || len(v.Selection()) != 8 {
		t.Fatal("header mutates sort/selection before confirmation")
	}
	widths := []float32{}
	c.ConnectResize(func(width float32) { widths = append(widths, width) })
	dispatchTabPointer(t, d, host, events.PointerDown, 156, 16)
	dispatchTabPointer(t, d, host, events.PointerMove, 196, 16)
	if c.Width() != 200 || sorted != 1 {
		t.Fatalf("resize competed with sort: width=%g sort=%d", c.Width(), sorted)
	}
	tableArrange(v, 300, 180)
	tableKey(t, d, host, events.KeyEscape, 0)
	if c.Width() != 160 || !slices.Equal(widths, []float32{200, 160}) {
		t.Fatalf("resize cancellation: %g %v", c.Width(), widths)
	}
	dispatchTabPointer(t, d, host, events.PointerUp, 196, 16)
	queryRow, queryCol := "", ""
	queries := 0
	v.ConnectContextMenu(func(row, col string, _ *gui.MenuModel) { queryRow, queryCol = row, col; queries++ })
	tableArrange(v, 300, 180)
	for _, kind := range []events.EventType{events.PointerDown, events.PointerUp} {
		d.DispatchEvent(host, events.PointerEvent{EventType: kind, Position: geometry.Point{X: 30, Y: 48}, Button: events.PointerButtonRight})
	}
	if queries != 1 || queryRow != "r0" || queryCol != "name" || len(v.Selection()) != 8 {
		t.Fatalf("row context menu %s/%s selected=%v queries=%d", queryRow, queryCol, v.Selection(), queries)
	}
	host.focus = v
	tableKey(t, d, host, events.KeyF10, events.ModifierShift)
	tableArrange(v, 300, 180)
	if queries != 2 || queryRow != v.Current() || queryCol != "" {
		t.Fatal("keyboard menu identity")
	}
	for _, kind := range []events.EventType{events.PointerDown, events.PointerUp} {
		d.DispatchEvent(host, events.PointerEvent{EventType: kind, Position: geometry.Point{X: 30, Y: 16}, Button: events.PointerButtonRight})
	}
	if queries != 2 {
		t.Fatal("header queried body menu")
	}
}
func TestTableViewInteractiveCellAndSnapshot(t *testing.T) {
	v, m, c, _ := tableFixture(20)
	defer v.SetModel(nil)
	clicks := 0
	c.SetDelegate(&tableTestDelegate{model: m, setup: func() gui.Widget {
		b := gui.NewButton()
		b.SetChild(splitTestChild(60, 20))
		b.ConnectClicked(func() { clicks++ })
		return b
	}})
	tableArrange(v, 220, 180)
	host, d := &tabInputHost{root: v}, new(gui.EventDispatcher)
	dispatchTabPointer(t, d, host, events.PointerDown, 30, 52)
	dispatchTabPointer(t, d, host, events.PointerUp, 30, 52)
	if clicks != 1 || v.Current() != "" || len(v.Selection()) != 0 {
		t.Fatal("interactive cell selected its row")
	}
	tableKey(t, d, host, events.KeyArrowDown, 0)
	if v.Current() != "" {
		t.Fatal("table stole child keyboard input")
	}
	v.SetCurrent("r0")
	v.SetSelection([]string{"r0"})
	tableArrange(v, 220, 180)
	info := v.Snapshot()
	table, ok := info.Attributes[TableInfoKey].(TableInfo)
	if info.Role != RoleTable || !ok || table.RowCount != 20 || table.ColumnCount != 1 || len(info.Children) > 8 {
		t.Fatal("table snapshot extent/virtualization")
	}
	header, ok := info.Children[0].Attributes[TableInfoKey].(TableInfo)
	if info.Children[0].Role != RoleColumnHeader || !ok || header.ColumnID != "name" {
		t.Fatal("header metadata")
	}
	row := info.Children[1]
	cell := row.Children[0]
	rowInfo, rowOK := row.Attributes[TableInfoKey].(TableInfo)
	cellInfo, cellOK := cell.Attributes[TableInfoKey].(TableInfo)
	if row.Role != RoleTableRow || !rowOK || rowInfo.RowID != "r0" || rowInfo.RowIndex != 1 || !row.Selected || !rowInfo.Current || cell.Role != RoleTableCell || !cellOK || cellInfo.ColumnIndex != 1 || cell.ID == "r0" {
		t.Fatal("row/cell semantic identity")
	}
}

func TestTableViewSnapshotAttributesIsolation(t *testing.T) {
	v, _, column, _ := tableFixture(1000)
	defer v.SetModel(nil)
	column.SetSortable(true)
	v.AddEventController(gui.NewDragSource())
	v.SetCurrent("r0")
	v.SetSelection([]string{"r0"})
	v.SetSort("name", SortAscending)
	tableArrange(v, 220, 180)
	old := v.Snapshot()
	oldTable := old.Attributes[TableInfoKey].(TableInfo)
	oldHeader := old.Children[0].Attributes[TableInfoKey].(TableInfo)
	oldRow := old.Children[1].Attributes[TableInfoKey].(TableInfo)
	oldCell := old.Children[1].Children[0].Attributes[TableInfoKey].(TableInfo)
	if old.DragDrop == nil || old.DragDrop.SourceActions != gui.DragCopy || oldHeader.Sort != "ascending" || !oldRow.Current || !oldCell.Current {
		t.Fatal("table attributes lost another capability, sort or current state")
	}
	v.SetCurrent("r1")
	v.SetSelection([]string{"r1"})
	v.SetSort("name", SortDescending)
	now := v.Snapshot()
	if now.Children[0].Attributes[TableInfoKey].(TableInfo).Sort != "descending" || now.Children[1].Attributes[TableInfoKey].(TableInfo).Current {
		t.Fatal("new snapshot did not capture changed state")
	}
	now.SetAttribute(TableInfoKey, TableInfo{})
	now.Children[0].SetAttribute(TableInfoKey, TableInfo{})
	now.Children[1].SetAttribute(TableInfoKey, TableInfo{})
	now.Children[1].Children[0].SetAttribute(TableInfoKey, TableInfo{})
	if old.Attributes[TableInfoKey].(TableInfo) != oldTable || old.Children[0].Attributes[TableInfoKey].(TableInfo) != oldHeader || old.Children[1].Attributes[TableInfoKey].(TableInfo) != oldRow || old.Children[1].Children[0].Attributes[TableInfoKey].(TableInfo) != oldCell || !old.Children[1].Selected {
		t.Fatal("previous table snapshot shares mutable state with a later snapshot")
	}
	data, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	if _, legacy := fields["table"]; legacy {
		t.Fatal("snapshot still emits the retired table field")
	}
	var attributes map[string]json.RawMessage
	if err := json.Unmarshal(fields["attributes"], &attributes); err != nil {
		t.Fatal(err)
	}
	var decoded TableInfo
	if err := json.Unmarshal(attributes[TableInfoKey], &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded != (TableInfo{RowCount: 1000, ColumnCount: 1}) || len(old.Children) > 8 {
		t.Fatalf("JSON changed the table schema or virtualized children: %+v / %d", decoded, len(old.Children))
	}
}
func TestTableViewRevealAndReentrantCallbacks(t *testing.T) {
	v, m, _, _ := tableFixture(1000)
	defer v.SetModel(nil)
	tableArrange(v, 220, 180)
	v.Reveal("r999")
	for i := 0; i < 12; i++ {
		tableArrange(v, 220, 180)
	}
	if v.realized["r999"] == nil || v.revealID != "" || v.scroll.ScrollY() == 0 {
		t.Fatal("Reveal did not converge")
	}
	v.Reveal("r500")
	m.Modify(func(rows []tableRecord) []tableRecord { slices.Reverse(rows); return rows })
	for i := 0; i < 12; i++ {
		tableArrange(v, 220, 180)
	}
	if v.realized["r500"] == nil {
		t.Fatal("model reorder lost pending ID reveal")
	}
	calls := 0
	v.ConnectSelection(func([]string) { v.SetModel(nil) })
	v.ConnectSelection(func([]string) { calls++ })
	v.SetSelection([]string{"r1"})
	if calls != 0 || v.Model() != nil {
		t.Fatal("stale signal receiver after model replacement")
	}
}

func TestTableViewColumnVisibility(t *testing.T) {
	v, m, first, _ := tableFixture(20)
	defer v.SetModel(nil)
	second := NewTableColumn("other", "Other")
	second.SetWidth(120)
	second.SetSortable(true)
	second.SetDelegate(&tableTestDelegate{model: m})
	v.SetColumns(first, second)
	v.SetSort("other", SortDescending)
	v.SetSelection([]string{"r0"})
	v.SetCurrent("r0")
	tableArrange(v, 320, 180)
	retained := v.realized["r0"].cells[0]
	first.SetWidth(180)
	second.SetVisible(false)
	second.SetVisible(false)
	tableArrange(v, 320, 180)
	if !first.Visible() || second.Visible() || len(v.Columns()) != 2 || second.owner != v || second.Width() != 120 {
		t.Fatal("隐藏列丢失了配置或归属")
	}
	if v.columnWidth != 180 || len(v.realized["r0"].cells) != 1 || v.realized["r0"].cells[0] != retained || v.headers[second].Visible() {
		t.Fatal("隐藏列仍占空间，或无关单元格被重建")
	}
	if id, order := v.Sort(); id != "other" || order != SortDescending || v.Current() != "r0" || !slices.Equal(v.Selection(), []string{"r0"}) {
		t.Fatal("隐藏列改变了排序、当前项或选择")
	}
	info := v.Snapshot()
	if info.Attributes[TableInfoKey].(TableInfo).ColumnCount != 1 {
		t.Fatal("快照列数仍包含隐藏列")
	}
	for _, row := range info.Children[1:] {
		if len(row.Children) != 1 || row.Children[0].Attributes[TableInfoKey].(TableInfo).ColumnID != "name" {
			t.Fatal("快照仍包含隐藏单元格")
		}
	}
	// 已配置列顺序包含隐藏列；重新显示时使用其最新位置，索引连续。
	v.SetColumns(second, first)
	second.SetVisible(true)
	tableArrange(v, 320, 180)
	row := v.realized["r0"]
	if row.cells[0].column != second || row.cells[1] != retained || row.cells[1].Rect().X != 120 || row.cells[0].bound.ID != "r0" {
		t.Fatal("重新显示后顺序、绑定或列宽不正确")
	}
	if header := v.headers[first].Snapshot().Attributes[TableInfoKey].(TableInfo); header.ColumnIndex != 2 {
		t.Fatal("显示列索引不连续")
	}
	// 全部隐藏会回收已实现行，恢复一列后仍使用原模型及交互状态。
	first.SetVisible(false)
	second.SetVisible(false)
	tableArrange(v, 320, 180)
	if v.list.ItemsCount() != 0 || len(v.realized) != 0 || len(v.Snapshot().Children) != 0 {
		t.Fatal("全部隐藏后仍有可交互表头或单元格")
	}
	first.SetVisible(true)
	tableArrange(v, 320, 180)
	if len(v.realized) == 0 || v.Model() != m || v.Current() != "r0" || !slices.Equal(v.Selection(), []string{"r0"}) {
		t.Fatal("恢复列丢失模型或交互状态")
	}
}

func TestTableViewHiddenColumnInputAndFocus(t *testing.T) {
	v, m, first, _ := tableFixture(2)
	second := NewTableColumn("other", "Other")
	second.SetDelegate(&tableTestDelegate{model: m, setup: func() gui.Widget {
		w := splitTestChild(60, 20)
		w.SetFocusable(true)
		return w
	}})
	v.SetColumns(first, second)
	owner := gui.NewPopover(nil, nil)
	defer owner.Destroy()
	owner.SetWidget(v)
	tableArrange(v, 400, 180)
	editor := v.realized["r0"].cells[1].content
	focus := owner.(gui.EventTarget)
	if !focus.SetFocusedWidget(editor) {
		t.Fatal("无法聚焦单元格内容")
	}
	second.SetVisible(false)
	if focus.FocusedWidget() != v || editor.Parent().Root() != nil {
		t.Fatal("隐藏列没有安全移交焦点或卸载内容")
	}
	first.SetVisible(false)
	second.SetVisible(true)
	tableArrange(v, 400, 180)
	columnID := ""
	v.ConnectContextMenu(func(_, column string, _ *gui.MenuModel) { columnID = column })
	d, host := new(gui.EventDispatcher), &tabInputHost{root: v}
	for _, kind := range []events.EventType{events.PointerDown, events.PointerUp} {
		if err := d.DispatchEvent(host, events.PointerEvent{EventType: kind, Position: geometry.Point{X: 30, Y: 48}, Button: events.PointerButtonRight}); err != nil {
			t.Fatal(err)
		}
	}
	if columnID != "other" || v.realized["r0"].cells[0].Snapshot().Attributes[TableInfoKey].(TableInfo).ColumnIndex != 1 {
		t.Fatal("命中或语义索引仍使用隐藏前的列顺序")
	}
}

func TestTableViewHideColumnCancelsResizeReentrantly(t *testing.T) {
	v, _, column, _ := tableFixture(2)
	defer v.SetModel(nil)
	other := NewTableColumn("other", "Other")
	v.SetColumns(column, other)
	tableArrange(v, 400, 180)
	d, host := new(gui.EventDispatcher), &tabInputHost{root: v}
	dispatchTabPointer(t, d, host, events.PointerDown, 156, 16)
	dispatchTabPointer(t, d, host, events.PointerMove, 196, 16)
	if column.Width() != 200 {
		t.Fatal("测试未开始列宽拖动")
	}
	column.ConnectResize(func(float32) { v.SetColumns(other) })
	column.SetVisible(false)
	tableArrange(v, 400, 180)
	if column.owner != nil || !column.Visible() || column.Width() != 160 || !slices.Equal(v.Columns(), []*TableColumn{other}) {
		t.Fatal("取消拖动后的重入导致半更新列集合")
	}
	v.Snapshot()
}

func TestTableViewColumnExpansionAllocation(t *testing.T) {
	for _, tc := range []struct {
		name     string
		viewport float32
		expand   [3]bool
		maximum  [3]float32
		want     [3]float32
	}{
		{"末列填充", 600, [3]bool{false, false, true}, [3]float32{}, [3]float32{100, 100, 400}},
		{"多列平分", 600, [3]bool{false, true, true}, [3]float32{}, [3]float32{100, 250, 250}},
		{"上限重新分配", 600, [3]bool{false, true, true}, [3]float32{0, 120, 0}, [3]float32{100, 120, 380}},
		{"全部达到上限", 600, [3]bool{false, true, true}, [3]float32{0, 120, 140}, [3]float32{100, 120, 140}},
		{"空间不足先收缩", 240, [3]bool{true, true, true}, [3]float32{}, [3]float32{80, 80, 80}},
		{"无界基础宽度", -1, [3]bool{true, true, true}, [3]float32{}, [3]float32{100, 100, 100}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := NewTableView()
			columns := []*TableColumn{NewTableColumn("a", "A"), NewTableColumn("b", "B"), NewTableColumn("c", "C")}
			for i, column := range columns {
				column.SetWidth(100)
				column.SetExpand(tc.expand[i])
				column.SetMaxWidth(tc.maximum[i])
			}
			v.SetColumns(columns...)
			if tc.viewport >= 0 {
				v.setColumnViewportWidth(tc.viewport)
			}
			x := float32(0)
			for i, column := range columns {
				if column.allocatedWidth != tc.want[i] || column.Width() != 100 || v.columnX[i] != x {
					t.Fatalf("第 %d 列分配=%g 基础宽度=%g，预期 %g/100", i, column.allocatedWidth, column.Width(), tc.want[i])
				}
				x += tc.want[i]
			}
		})
	}
}

func TestTableViewExpansionFractionalWidths(t *testing.T) {
	// 横向滚动依据严格大于判断；浮点累加向上舍入也不能凭空产生滚动条。
	for count := 2; count <= 8; count++ {
		v := NewTableView()
		columns := make([]*TableColumn, count)
		for i := range columns {
			c := NewTableColumn(fmt.Sprint(i), "Column")
			c.SetWidth(100)
			c.SetExpand(true)
			columns[i] = c
		}
		v.SetColumns(columns...)
		for step := 1; step < 1000; step++ {
			width := float32(count*100) + float32(step)/10
			v.setColumnViewportWidth(width)
			if v.columnWidth > width || width-v.columnWidth > .001 {
				t.Fatalf("%d 列分配溢出或剩余过多：viewport=%g sum=%g", count, width, v.columnWidth)
			}
		}
	}
}

func TestTableViewExpansionUsesActualViewport(t *testing.T) {
	v, m, first, _ := tableFixture(100)
	defer v.SetModel(nil)
	first.SetWidth(100)
	last := NewTableColumn("last", "Last")
	last.SetWidth(100)
	last.SetExpand(true)
	last.SetDelegate(&tableTestDelegate{model: m})
	v.SetColumns(first, last)
	resizes := 0
	last.ConnectResize(func(float32) { resizes++ })
	check := func(width float32) {
		t.Helper()
		tableArrange(v, width, 180)
		if v.columnWidth != v.body.Rect().Width || v.scroll.Snapshot().MaxScrollX != 0 || first.Width() != 100 || last.Width() != 100 || resizes != 0 {
			t.Fatalf("额外滚动条或窗口分配改写基础宽度：columns=%g viewport=%g maxX=%g widths=%g/%g resizes=%d", v.columnWidth, v.body.Rect().Width, v.scroll.Snapshot().MaxScrollX, first.Width(), last.Width(), resizes)
		}
		for _, row := range v.realized {
			for _, cell := range row.cells {
				if cell.Rect().Width != v.headers[cell.column].Rect().Width || cell.Rect().X != v.headers[cell.column].Rect().X {
					t.Fatal("伸展列的表头和单元格未共享分配")
				}
			}
		}
	}
	for _, width := range []float32{400, 560, 400.25, 550.1, 220} {
		check(width)
	}
	tableArrange(v, 150, 180)
	if v.columnWidth != v.body.Rect().Width || first.Width() != 100 || last.Width() != 100 || v.scroll.Snapshot().MaxScrollX != 0 {
		t.Fatal("窄视口未先收缩或改写了基础列宽")
	}
	tableArrange(v, 70, 180)
	if first.allocatedWidth != 40 || last.allocatedWidth != 40 || v.scroll.Snapshot().MaxScrollX <= 0 {
		t.Fatal("达到最小列宽后没有横向滚动")
	}
	check(400)
	last.SetMaxWidth(180)
	tableArrange(v, 400, 180)
	if last.allocatedWidth != 180 || v.columnWidth != 280 {
		t.Fatal("只修改上限没有重新分配额外空间")
	}
	last.SetMaxWidth(0)
	check(400)
	withBar := last.allocatedWidth
	m.Modify(func(rows []tableRecord) []tableRecord { return rows[:1] })
	check(400)
	if last.allocatedWidth <= withBar {
		t.Fatal("垂直滚动条消失后没有回收其空间")
	}
	first.SetVisible(false)
	check(400)
	if last.allocatedWidth != v.body.Rect().Width {
		t.Fatal("隐藏列仍参与额外空间分配")
	}
	allocated, extent := last.allocatedWidth, v.columnWidth
	v.Measure(layout.Unbounded())
	if last.allocatedWidth != allocated || v.columnWidth != extent {
		t.Fatal("无界尺寸查询改写了已分配的伸展列宽")
	}
}

// 无界查询只计算期望尺寸；表头、单元格、快照及命中坐标保留实际列分配。
func TestTableViewMeasurePreservesColumnAllocation(t *testing.T) {
	v, m, first, delegate := tableFixture(100)
	defer v.SetModel(nil)
	first.SetWidth(100)
	first.SetExpand(true)
	last := NewTableColumn("last", "Last")
	last.SetWidth(100)
	last.SetExpand(true)
	last.SetDelegate(&tableTestDelegate{model: m})
	v.SetColumns(first, last)
	tableArrange(v, 400, 180)
	if first.allocatedWidth != 195 || last.allocatedWidth != 195 {
		t.Fatal("未建立扣除外框与滚动条的两列伸展场景")
	}
	before, binds := v.Snapshot(), delegate.binds
	for _, constraint := range []layout.Constraint{
		layout.Unbounded(), layout.Loose(geometry.Size{Width: 200, Height: 100}),
		layout.Tight(geometry.Size{Width: 400, Height: 180}),
	} {
		v.Measure(constraint)
		if first.allocatedWidth != 195 || last.allocatedWidth != 195 || v.columnX[1] != 195 ||
			v.realized["r0"].cells[1].Rect().X != 195 {
			t.Fatal("测量覆盖了已分配的列宽或命中坐标")
		}
		after, _ := json.Marshal(v.Snapshot())
		want, _ := json.Marshal(before)
		if string(after) != string(want) {
			t.Fatal("尺寸查询改写了表格语义快照")
		}
	}
	tableArrange(v, 400, 180)
	if delegate.binds != binds {
		t.Fatal("尺寸查询导致已绑定行被无意义重绑", binds, delegate.binds)
	}
}

// 表头自然高度使用基础列宽计算，不能为此修改列的实际分配。
func TestTableHeaderNaturalMeasureUsesBaseWidths(t *testing.T) {
	v := NewTableView()
	c := NewTableColumn("name", "Name")
	c.SetWidth(100)
	c.SetExpand(true)
	v.SetColumns(c)
	v.setColumnViewportWidth(300)
	probe := &tableTestContent{units: 360, height: 20}
	l := tableHeaderLayout{view: v}
	for _, tc := range []struct {
		constraint layout.Constraint
		want       geometry.Size
	}{
		{layout.Unbounded(), geometry.Size{Width: 100, Height: 80}},
		{layout.Loose(geometry.Size{Width: 300, Height: layout.Inf}), geometry.Size{Width: 300, Height: 40}},
	} {
		if got := l.Measure([]layout.Child{probe}, tc.constraint).Size; got != tc.want || c.allocatedWidth != 300 {
			t.Fatalf("表头测量=%v，预期 %v，实际列分配=%g", got, tc.want, c.allocatedWidth)
		}
	}
}

func TestTableViewExpandedColumnResizeAndCancel(t *testing.T) {
	v, _, column, _ := tableFixture(20)
	defer v.SetModel(nil)
	column.SetWidth(100)
	column.SetExpand(true)
	tableArrange(v, 400, 180)
	allocated := column.allocatedWidth
	var widths []float32
	column.ConnectResize(func(width float32) { widths = append(widths, width) })
	d, host := new(gui.EventDispatcher), &tabInputHost{root: v}
	bounds := v.headers[column].Snapshot().Bounds
	x := bounds.X + bounds.Width - 4
	dispatchTabPointer(t, d, host, events.PointerDown, x, 16)
	dispatchTabPointer(t, d, host, events.PointerMove, x+40, 16)
	if column.Width() != allocated+40 {
		t.Fatalf("拖动没有从实际分配边缘开始：got=%g actual=%g", column.Width(), allocated)
	}
	tableKey(t, d, host, events.KeyEscape, 0)
	tableArrange(v, 400, 180)
	if column.Width() != 100 || column.allocatedWidth != allocated || !column.Expand() || !slices.Equal(widths, []float32{allocated + 40, 100}) {
		t.Fatal("Esc 未恢复伸展前的基础宽度或发出了多余 Resize")
	}
}

func TestTableViewBalancedColumnWidthsAndNarrowViewport(t *testing.T) {
	v, m, c, _ := tableFixture(100)
	defer v.SetModel(nil)
	other := NewTableColumn("other", "Other")
	other.SetWidth(120)
	v.SetColumns(c, other)
	m.Set(0, tableRecord{"r0", 360, 20})
	// 290 DIP 扣除外框及滚动条后，列可用宽度恰为280。
	tableArrange(v, 290, 180)
	if v.realized["r0"].Rect().Height != 61 || v.realized["r0"].cells[0].Rect().Height != 60 {
		t.Fatal("initial wrap")
	}
	c.SetWidth(100)
	other.SetWidth(180)
	tableArrange(v, 290, 180)
	if v.columnWidth != 280 || v.realized["r0"].Rect().Height != 81 || v.realized["r0"].cells[0].Rect().Height != 80 || v.realized["r0"].cells[1].Rect().X != 100 {
		t.Fatal("same total width concealed per-column wrapping change")
	}
	v.scroll.SetScrollY(1500)
	c.SetWidth(80)
	other.SetWidth(200)
	tableArrange(v, 290, 180)
	v.scroll.SetScrollY(0)
	tableArrange(v, 290, 180)
	if v.realized["r0"].Rect().Height != 101 || v.realized["r0"].cells[0].Rect().Height != 100 {
		t.Fatal("offscreen row retained old column measurements")
	}
	tableArrange(v, 1, 1)
	tableArrange(v, 290, 180)
	if len(v.realized) == 0 {
		t.Fatal("narrow viewport did not recover")
	}
}
func TestTableViewColumnCallbacksCanChangeModelAndOwnership(t *testing.T) {
	t.Run("cancellation cannot partially remove columns", func(t *testing.T) {
		v, m, c, _ := tableFixture(10)
		defer v.SetModel(nil)
		other := NewTableColumn("other", "Other")
		v.SetColumns(c, other)
		tableArrange(v, 400, 180)
		host, d := &tabInputHost{root: v}, new(gui.EventDispatcher)
		dispatchTabPointer(t, d, host, events.PointerDown, 316, 16)
		dispatchTabPointer(t, d, host, events.PointerMove, 356, 16)
		other.ConnectResize(func(float32) { v.SetModel(m) })
		v.SetColumns()
		if len(v.Columns()) != 2 || c.owner != v || v.headers[c] == nil {
			t.Fatal("reentrant cancellation partially removed column ownership")
		}
		tableArrange(v, 400, 180)
		v.Snapshot()
	})
	t.Run("Unbind replaces model", func(t *testing.T) {
		v, m, c, d := tableFixture(10)
		defer v.SetModel(nil)
		other := NewTableColumn("other", "Other")
		v.SetColumns(c, other)
		tableArrange(v, 300, 180)
		d.onUnbind = func() { d.onUnbind = nil; v.SetModel(m) }
		v.SetColumns(other)
		tableArrange(v, 300, 180)
		for _, r := range v.realized {
			if len(r.cells) != 1 || len(r.Children()) != 1 || r.cells[0].column != other {
				t.Fatal("reentrant Unbind left orphan cells")
			}
		}
	})
	t.Run("resize removes column", func(t *testing.T) {
		v, _, c, _ := tableFixture(10)
		defer v.SetModel(nil)
		tableArrange(v, 300, 180)
		stale := 0
		c.ConnectResize(func(float32) { v.SetColumns() })
		c.ConnectResize(func(float32) { stale++ })
		host, d := &tabInputHost{root: v}, new(gui.EventDispatcher)
		dispatchTabPointer(t, d, host, events.PointerDown, 156, 16)
		dispatchTabPointer(t, d, host, events.PointerMove, 196, 16)
		dispatchTabPointer(t, d, host, events.PointerUp, 196, 16)
		if stale != 0 || len(v.Columns()) != 0 {
			t.Fatal("removed column delivered stale Resize")
		}
	})
	t.Run("selection destroys host", func(t *testing.T) {
		v, _, _, _ := tableFixture(10)
		host := gui.NewPopover(nil, nil)
		host.SetWidget(v)
		tableArrange(v, 300, 180)
		stale := 0
		v.ConnectSelection(func([]string) { host.Destroy() })
		v.ConnectCurrent(func(string) { stale++ })
		v.choose("r0", false, false)
		// A Popover releases its borrowed subtree rather than destroying it;
		// Unmount must still invalidate the in-flight notification generation.
		if v.Root() != nil || stale != 0 {
			t.Fatal("closed host delivered stale Current")
		}
	})
}

func tableBorderRules() []style.Rule {
	rules := []style.Rule{style.Name("table-view").BackgroundColor(color.Transparent).BorderWidth(0)}
	for _, part := range []string{"frame", "header", "header-separator", "row", "row-alternate", "grid-horizontal", "grid-vertical", "grid-top", "grid-bottom", "grid-left", "grid-right", "outline-horizontal", "outline-vertical"} {
		rules = append(rules, style.Name("table-view").Part(part).BackgroundColor(color.Transparent).BorderWidth(0).Radius(0))
	}
	return rules
}

func tableBorderApp(t *testing.T, rules ...style.Rule) {
	t.Helper()
	old := gui.App
	gui.App = &separatorApp{sheet: style.Sheet(append(tableBorderRules(), rules...)...)}
	t.Cleanup(func() { gui.App = old })
}

// 内部网格与数据四边分别占线带；sRGB预乘RGBA，1x/2x整数色带允许1级量化误差。
func TestTableDataOutlineIndependentOfInternalGrid(t *testing.T) {
	ink := color.NRGBA{R: 255, A: 128}
	tableBorderApp(t,
		style.Name("table-view").Part("grid-top").BorderWidth(4).BorderColor(ink),
		style.Name("table-view").Part("grid-bottom").BorderWidth(2).BorderColor(ink),
		style.Name("table-view").Part("grid-left").BorderWidth(5).BorderColor(ink),
		style.Name("table-view").Part("grid-right").BorderWidth(3).BorderColor(ink),
	)
	v, _, first, _ := tableFixture(2)
	defer v.SetModel(nil)
	first.SetWidth(80)
	last := NewTableColumn("last", "Last")
	last.SetWidth(60)
	v.SetColumns(first, last)
	tableArrange(v, 240, 180)
	row, end := v.realized["r0"], v.realized["r1"]
	if row.Rect().Height != 32 || end.Rect().Height != 34 || row.cells[0].content.Rect().Width != 75 || row.cells[1].Rect().Width-v.columnLineWidth(last) != 57 {
		t.Fatalf("独立轮廓未预留线带：first=%v last=%v first-content=%v last-line=%g", row.Rect(), end.Rect(), row.cells[0].content.Rect(), v.columnLineWidth(last))
	}
	for _, scale := range []float32{1, 2} {
		for _, r := range []*tableRow{row, end} {
			pixels := tablePixels(t, r.Rect().Size, scale, func(p *tablePixelPainter) { r.Paint(p) })
			for _, sample := range []struct {
				x, y int
				want color.RGBA
			}{{0, 1, color.RGBA{R: 128, A: 128}}, {139, 1, color.RGBA{R: 128, A: 128}}, {79, 10, color.RGBA{}}} {
				checkTableEdgePixel(t, pixels.RGBAAt(sample.x*int(scale), sample.y*int(scale)), sample.want)
			}
			bottom := color.RGBA{}
			if r == end {
				bottom = color.RGBA{R: 128, A: 128}
			}
			checkTableEdgePixel(t, pixels.RGBAAt(20*int(scale), (int(r.Rect().Height)-1)*int(scale)), bottom)
			checkTableEdgePixel(t, pixels.RGBAAt(139*int(scale), (int(r.Rect().Height)-1)*int(scale)), color.RGBA{R: 128, A: 128})
		}
	}
}

func TestTableInternalGridDoesNotCreateDataOutline(t *testing.T) {
	tableBorderApp(t,
		style.Name("table-view").Part("grid-horizontal").BorderWidth(2).BorderColor(color.Black),
		style.Name("table-view").Part("grid-vertical").BorderWidth(3).BorderColor(color.Black),
	)
	v, _, first, _ := tableFixture(2)
	defer v.SetModel(nil)
	first.SetWidth(80)
	last := NewTableColumn("last", "Last")
	last.SetWidth(60)
	v.SetColumns(first, last)
	tableArrange(v, 240, 180)
	row, end := v.realized["r0"], v.realized["r1"]
	if row.Rect().Height != 34 || end.Rect().Height != 32 || v.columnLineWidth(first) != 3 || v.columnLineWidth(last) != 0 {
		t.Fatal("内部网格仍兼任末行或末列的外边线")
	}
	pixels := tablePixels(t, row.Rect().Size, 1, func(p *tablePixelPainter) { row.Paint(p) })
	if pixels.RGBAAt(79, 10) != (color.RGBA{A: 255}) || pixels.RGBAAt(139, 10) != (color.RGBA{}) {
		t.Fatal("内部竖线或无轮廓末列的像素错误")
	}
	// 空表的表头底边也由数据轮廓决定，不能借用内部表头分隔线冒充。
	v.SetModel(nil)
	tableArrange(v, 240, 180)
	if v.headers[first].Rect().Height != 32 {
		t.Fatal("空表保留了内部横线占位")
	}
}

func TestTableOutlineWithScrollSlots(t *testing.T) {
	for _, tc := range []struct {
		name          string
		rows          int
		column        float32
		wantX, wantY  bool
		width, height float32
	}{
		{"无条紧包数据", 2, 70, false, false, 148, 102},
		{"仅横条仍在底部", 2, 140, true, false, 240, 180},
		{"仅纵条", 20, 70, false, true, 240, 180},
		{"双条", 20, 140, true, true, 240, 180},
		{"空表仅表头", 0, 70, false, false, 148, 38},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tableBorderApp(t,
				style.Name("table-view").Part("outline-horizontal").BorderWidth(3).BorderColor(color.NRGBA{R: 255, A: 128}),
				style.Name("table-view").Part("outline-vertical").BorderWidth(4).BorderColor(color.NRGBA{R: 255, A: 128}),
			)
			v, _, first, _ := tableFixture(tc.rows)
			defer v.SetModel(nil)
			first.SetMinWidth(tc.column)
			first.SetWidth(tc.column)
			last := NewTableColumn("last", "Last")
			last.SetMinWidth(tc.column)
			last.SetWidth(tc.column)
			v.SetColumns(first, last)
			tableArrange(v, 240, 180)
			info := v.Snapshot()
			if (info.MaxScrollX > 0) != tc.wantX || (info.MaxScrollY > 0) != tc.wantY || v.headerViewport.Rect().X != 4 || v.headerViewport.Rect().Y != 3 {
				t.Fatalf("轮廓未参与布局或滚动条显隐错误：header=%v maxScroll=%g,%g", v.headerViewport.Rect(), info.MaxScrollX, info.MaxScrollY)
			}
			if tc.wantX {
				for _, child := range v.scroll.Children() {
					if bar, ok := child.(*gui.ScrollBar); ok && bar.Visible() && bar.Rect().Width > bar.Rect().Height {
						if v.scroll.Rect().Y+bar.Rect().Y+bar.Rect().Height != 177 {
							t.Fatal("横向滚动条被移到短数据尾部")
						}
					}
				}
			}
			for _, scale := range []float32{1, 2} {
				pixels := tablePixels(t, v.Rect().Size, scale, func(p *tablePixelPainter) { v.Paint(p) })
				for _, point := range []geometry.Point{{X: 1, Y: 1}, {X: tc.width - 1, Y: 10}, {X: 12, Y: tc.height - 1}, {X: tc.width - 1, Y: tc.height - 1}} {
					checkTableEdgePixel(t, pixels.RGBAAt(int(point.X*scale), int(point.Y*scale)), color.RGBA{R: 128, A: 128})
				}
				if !tc.wantX && !tc.wantY && pixels.RGBAAt(200*int(scale), 140*int(scale)) != (color.RGBA{}) {
					t.Fatal("紧包围轮廓错误扩展到整个空白视口")
				}
			}
			if info.ItemCount != tc.rows || len(info.Children) != len(v.visibleColumns)+len(v.realized) {
				t.Fatal("轮廓或滚动槽产生了伪造的语义行列")
			}
		})
	}
}

func TestTableDataOutlineTracksIncrementalLastRow(t *testing.T) {
	tableBorderApp(t,
		style.Name("table-view").Part("grid-horizontal").BorderWidth(2),
		style.Name("table-view").Part("grid-bottom").BorderWidth(8),
	)
	v, model, column, _ := tableFixture(2)
	defer v.SetModel(nil)
	tableArrange(v, 240, 240)
	oldLast := v.realized["r1"]
	content := oldLast.cells[0].content
	model.Modify(func(rows []tableRecord) []tableRecord { return append(rows, tableRecord{"r2", 60, 20}) })
	tableArrange(v, 240, 240)
	if v.realized["r1"] != oldLast || oldLast.cells[0].content != content || oldLast.Rect().Height != 34 || v.realized["r2"].Rect().Height != 40 {
		t.Fatal("追加记录未迁移末行线带，或替换了原单元格")
	}
	model.Modify(func(rows []tableRecord) []tableRecord { return rows[:2] })
	tableArrange(v, 240, 240)
	if oldLast.Rect().Height != 40 || oldLast.cells[0].content != content {
		t.Fatal("删除末行未恢复新末行的轮廓线带")
	}
	v.SetModel(nil)
	tableArrange(v, 240, 240)
	if v.headers[column].Rect().Height != 40 {
		t.Fatal("清空数据未把独立底边迁移到表头")
	}
}

func TestTableOutlineCornerAndZebraStayInTheirAreas(t *testing.T) {
	tableBorderApp(t,
		style.Name("table-view").Part("outline-horizontal").BorderWidth(2).BorderColor(color.NRGBA{B: 255, A: 128}),
		style.Name("table-view").Part("outline-vertical").BorderWidth(2).BorderColor(color.NRGBA{B: 255, A: 128}),
		style.Name("table-view").Part("trough").BackgroundColor(color.NRGBA{R: 255, A: 128}),
		// 交汇角现在显式使用独立Part，保留原有半透明合成与区域断言。
		style.Name("table-view").Part("corner").BackgroundColor(color.NRGBA{R: 255, A: 128}),
		style.Name("table-view").Part("row-alternate").BackgroundColor(color.NRGBA{G: 255, A: 128}),
	)
	v, _, first, _ := tableFixture(20)
	defer v.SetModel(nil)
	first.SetMinWidth(160)
	first.SetWidth(160)
	last := NewTableColumn("last", "Last")
	last.SetMinWidth(160)
	last.SetWidth(160)
	v.SetColumns(first, last)
	tableArrange(v, 240, 180)
	for _, scale := range []float32{1, 2} {
		pixels := tablePixels(t, v.Rect().Size, scale, func(p *tablePixelPainter) {
			v.Paint(p)
			// 角区属于内部 ScrollView；模拟其真实局部变换，不再要求父表格重画。
			p.native.SetTransform(geometry.Translate(v.scroll.Rect().X, v.scroll.Rect().Y))
			v.scroll.Paint(p)
		})
		checkTableEdgePixel(t, pixels.RGBAAt(235*int(scale), 175*int(scale)), color.RGBA{R: 128, A: 128})
		checkTableEdgePixel(t, pixels.RGBAAt(239*int(scale), 179*int(scale)), color.RGBA{B: 128, A: 128})
	}
	// 关闭溢出后，斑马色只覆盖最后实际列；轮廓外的视口空白保持透明。
	first.SetMinWidth(40)
	first.SetWidth(60)
	last.SetMinWidth(40)
	last.SetWidth(60)
	v.model.(*tableTestModel).Modify(func(rows []tableRecord) []tableRecord { return rows[:2] })
	tableArrange(v, 240, 180)
	row := v.realized["r1"]
	pixels := tablePixels(t, row.Rect().Size, 1, func(p *tablePixelPainter) { row.Paint(p) })
	checkTableEdgePixel(t, pixels.RGBAAt(10, 10), color.RGBA{G: 128, A: 128})
	checkTableEdgePixel(t, pixels.RGBAAt(160, 10), color.RGBA{})
	if v.Snapshot().MaxScrollX != 0 || v.Snapshot().MaxScrollY != 0 {
		t.Fatal("数据缩小后滚动槽没有释放")
	}
}

// Hidden 有范围却没有槽，Always 无范围却有槽；不能继续按 MaxScroll 判断包络。
func TestTableBarOptionsDriveOutline(t *testing.T) {
	for _, tc := range []struct {
		name          string
		rows          int
		column        float32
		policy        gui.ScrollBarPolicy
		width, height float32
		wantX, wantY  bool
	}{
		{"隐藏横条不包底部空白", 2, 140, gui.ScrollBarHidden, 240, 100, true, false},
		{"隐藏纵条不包右侧空白", 20, 70, gui.ScrollBarHidden, 144, 180, false, true},
		{"Always无范围也包固定槽", 2, 70, gui.ScrollBarAlways, 240, 180, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ink := color.NRGBA{R: 255, A: 128}
			tableBorderApp(t,
				style.Name("table-view").Part("outline-horizontal").BorderWidth(2).BorderColor(ink),
				style.Name("table-view").Part("outline-vertical").BorderWidth(2).BorderColor(ink))
			v, _, first, _ := tableFixture(tc.rows)
			defer v.SetModel(nil)
			first.SetMinWidth(tc.column)
			first.SetWidth(tc.column)
			last := NewTableColumn("last", "Last")
			last.SetMinWidth(tc.column)
			last.SetWidth(tc.column)
			v.SetColumns(first, last)
			v.SetHScrollBarOptions(gui.ScrollBarOptions{Policy: tc.policy})
			v.SetVScrollBarOptions(gui.ScrollBarOptions{Policy: tc.policy})
			tableArrange(v, 240, 180)
			info := v.Snapshot()
			if (info.MaxScrollX > 0) != tc.wantX || (info.MaxScrollY > 0) != tc.wantY {
				t.Fatalf("范围错误：%g/%g", info.MaxScrollX, info.MaxScrollY)
			}
			for _, scale := range []float32{1, 1.5, 2} {
				pixels := tablePixels(t, v.Rect().Size, scale, func(p *tablePixelPainter) { v.Paint(p) })
				for _, point := range []geometry.Point{{X: tc.width - 1, Y: 10}, {X: 10, Y: tc.height - 1}, {X: tc.width - 1, Y: tc.height - 1}} {
					checkTableEdgePixel(t, pixels.RGBAAt(int(point.X*scale), int(point.Y*scale)), color.RGBA{R: 128, A: 128})
				}
				if tc.width < 240 && pixels.RGBAAt(239*int(scale), 10*int(scale)) != (color.RGBA{}) ||
					tc.height < 180 && pixels.RGBAAt(10*int(scale), 179*int(scale)) != (color.RGBA{}) {
					t.Fatal("不存在的内置槽位扩大了紧包围轮廓")
				}
			}
		})
	}
}

func TestTableOutlineExtremeAllocation(t *testing.T) {
	tableBorderApp(t,
		style.Name("table-view").Part("outline-horizontal").BorderWidth(12),
		style.Name("table-view").Part("outline-vertical").BorderWidth(20),
	)
	v, _, _, _ := tableFixture(3)
	defer v.SetModel(nil)
	for _, size := range []geometry.Size{{}, {Width: 1, Height: 1}, {Width: 40, Height: 10}} {
		tableArrange(v, size.Width, size.Height)
		for _, rect := range []geometry.Rectangle{v.headerViewport.Rect(), v.scroll.Rect()} {
			if rect.Width < 0 || rect.Height < 0 || rect.X < 0 || rect.Y < 0 || rect.X+rect.Width > size.Width || rect.Y+rect.Height > size.Height {
				t.Fatalf("%s得到越界分配：%v", fmt.Sprint(size), rect)
			}
		}
	}
}

func completeTableEdgeSheet() style.StyleSheet {
	ink := color.NRGBA{R: 255, A: 128}
	return style.Sheet(
		style.Name("table-view").BackgroundColor(color.Transparent).BorderWidth(0),
		style.Name("table-view").Part("header").BackgroundColor(color.Transparent).BorderWidth(0),
		style.Name("table-view").Part("row").BackgroundColor(color.Transparent).BorderWidth(0).Radius(0),
		style.Name("table-view").Part("grid-horizontal").BorderColor(ink).BorderWidth(2),
		style.Name("table-view").Part("grid-bottom").BorderColor(ink).BorderWidth(2),
		style.Name("table-view").Part("grid-vertical").BorderColor(ink).BorderWidth(3),
		style.Name("table-view").Part("grid-right").BorderColor(ink).BorderWidth(3),
		style.Name("table-view").Part("grid-top").BorderColor(ink).BorderWidth(4),
		style.Name("table-view").Part("grid-left").BorderColor(ink).BorderWidth(5),
		style.Name("table-view").Part("header-separator").ForegroundColor(ink).BorderWidth(2),
	)
}

// 整数DIP色带在1x/2x满覆盖；比较sRGB预乘RGBA，容差仅1级8位量化。
// 同色半透明角点应只合成一次，自绘内容不得覆盖任何边线。
func TestTableCompleteCellEdgesLayoutAndPixels(t *testing.T) {
	old := gui.App
	gui.App = &separatorApp{sheet: completeTableEdgeSheet()}
	t.Cleanup(func() { gui.App = old })
	for _, scale := range []float32{1, 2} {
		t.Run(fmt.Sprint(scale), func(t *testing.T) {
			v, _, c, _ := tableFixture(2)
			defer v.SetModel(nil)
			c.SetWidth(80)
			other := NewTableColumn("other", "Other")
			other.SetWidth(60)
			v.SetColumns(c, other)
			tableArrange(v, 200, 200)
			row, h := v.realized["r0"], v.headers[c]
			content := row.cells[0].content.(*tableTestContent)
			if content.Rect() != geometry.Rect(5, 0, 72, 32) || h.Rect().Height != 38 || h.label.Rect().X != 13 {
				t.Fatalf("首列左边/表头上边没有独立预留：content=%v header=%v label=%v", content.Rect(), h.Rect(), h.label.Rect())
			}
			content.ink = graphics.ColorOf(color.RGBA{G: 255, A: 255})
			body := tablePixels(t, row.Rect().Size, scale, func(p *tablePixelPainter) {
				row.Paint(p)
				p.native.SetTransform(geometry.Translate(content.Rect().X, content.Rect().Y))
				content.Paint(p)
			})
			header := tablePixels(t, h.Rect().Size, scale, func(p *tablePixelPainter) { h.Paint(p) })
			line, green := color.RGBA{R: 128, A: 128}, color.RGBA{G: 255, A: 255}
			for _, sample := range []struct {
				x, y int
				want color.RGBA
			}{{0, 0, line}, {1, 20, line}, {0, 33, line}, {79, 33, line}, {139, 20, line}, {5, 0, green}, {76, 31, green}, {145, 10, color.RGBA{}}} {
				got := body.RGBAAt(sample.x*int(scale), sample.y*int(scale))
				checkTableEdgePixel(t, got, sample.want)
			}
			for _, point := range [][2]int{{0, 0}, {79, 0}, {0, 10}, {79, 10}, {0, 37}, {79, 37}} {
				checkTableEdgePixel(t, header.RGBAAt(point[0]*int(scale), point[1]*int(scale)), line)
			}
			if header.RGBAAt(10*int(scale), 10*int(scale)) != (color.RGBA{}) {
				t.Fatal("边线侵入表头内容区域")
			}
		})
	}
}

func checkTableEdgePixel(t *testing.T, got, want color.RGBA) {
	t.Helper()
	for i, x := range []uint8{got.R, got.G, got.B, got.A} {
		y := []uint8{want.R, want.G, want.B, want.A}[i]
		if int(x)-int(y) > 1 || int(y)-int(x) > 1 {
			t.Fatalf("边线像素%v，预期%v；可能重复合成或内容盖线", got, want)
		}
	}
}

func TestTableLeftEdgeFollowsFirstVisibleColumn(t *testing.T) {
	old := gui.App
	gui.App = &separatorApp{sheet: completeTableEdgeSheet()}
	t.Cleanup(func() { gui.App = old })
	v, m, c, _ := tableFixture(2)
	defer v.SetModel(nil)
	c.SetWidth(80)
	other := NewTableColumn("other", "Other")
	other.SetWidth(60)
	other.SetDelegate(&tableTestDelegate{model: m})
	v.SetColumns(c, other)
	for _, change := range []string{"initial", "reorder", "hide", "restore"} {
		switch change {
		case "reorder":
			v.SetColumns(other, c)
		case "hide":
			other.SetVisible(false)
		case "restore":
			other.SetVisible(true)
		}
		tableArrange(v, 200, 200)
		for i, cell := range v.realized["r0"].cells {
			want := float32(0)
			if i == 0 {
				want = 5
			}
			if cell.content.Rect().X != want || v.headers[cell.column].label.Rect().X != want+8 {
				t.Fatalf("%s：左边线没有跟随首个可见列", change)
			}
		}
	}
	c.SetMinWidth(0)
	c.SetWidth(1)
	other.SetVisible(false)
	tableArrange(v, 1, 1)
	if cell := v.realized["r0"]; cell != nil {
		for _, c := range cell.cells {
			if c.content.Rect().Width < 0 || c.content.Rect().Height < 0 {
				t.Fatal("极窄列得到负的内容分配")
			}
		}
	}
}

func TestEmptyTableHasOnlyHeaderEdges(t *testing.T) {
	old := gui.App
	gui.App = &separatorApp{sheet: completeTableEdgeSheet()}
	t.Cleanup(func() { gui.App = old })
	v, _, c, _ := tableFixture(0)
	defer v.SetModel(nil)
	c.SetWidth(80)
	tableArrange(v, 240, 180)
	if len(v.realized) != 0 {
		t.Fatal("空模型虚构了内容行")
	}
	h := v.headers[c]
	pixels := tablePixels(t, h.Rect().Size, 1, func(p *tablePixelPainter) { h.Paint(p) })
	checkTableEdgePixel(t, pixels.RGBAAt(0, 0), color.RGBA{R: 128, A: 128})
}

type tableHeaderLineRecorder struct {
	gui.Painter
	rects []geometry.Rectangle
}

func (p *tableHeaderLineRecorder) FillRect(rect geometry.Rectangle, _ graphics.Brush) {
	p.rects = append(p.rects, rect)
}

// 关闭分隔线必须不发出填充命令；不能依赖各后端对退化矩形的不同栅格化结果。
func TestTableHeaderSeparatorSkipsEmptyGeometry(t *testing.T) {
	tableBorderApp(t, style.Name("table-view").Part("header-separator").ForegroundColor(color.Black))
	v, _, _, _ := tableFixture(2)
	defer v.SetModel(nil)
	for _, rect := range []geometry.Rectangle{geometry.Rect(0, 32, 100, 0), geometry.Rect(0, 32, 0, 2), geometry.Rect(0, 32, 100, -1)} {
		p := new(tableHeaderLineRecorder)
		tablePaintHeaderLine(p, rect, v, style.Normal)
		if len(p.rects) != 0 {
			t.Fatalf("零线宽或空几何仍发出绘制命令：%v", p.rects)
		}
	}
	p := new(tableHeaderLineRecorder)
	tablePaintHeaderLine(p, geometry.Rect(0, 32, 100, 2), v, style.Normal)
	if len(p.rects) != 1 || p.rects[0] != geometry.Rect(0, 32, 100, 2) {
		t.Fatal("有效分隔线没有按独立预期完整提交")
	}
}

// 表头槽位上方是否延续线条由包围范围决定，数据边线不能伸入框外滚动槽。
// 窄数据还有未使用的表头空白；有包围框时必须与槽位接成同一条连续分隔线。
// 采样sRGB预乘RGBA，在1x/2x整像素色带内取点，容差为1级8位量化。
func TestTableHeaderGapFollowsEnclosingFrame(t *testing.T) {
	for _, scope := range []string{"data", "inner", "outline", "outer", "horizontal-only-frame"} {
		for _, columnWidth := range []float32{70, 180} {
			for _, offset := range []float32{0, 32, 1000} {
				t.Run(fmt.Sprintf("%s/width%g/scroll%g", scope, columnWidth, offset), func(t *testing.T) {
					rules := []style.Rule{
						style.Name("table-view").Part("header").BackgroundColor(color.NRGBA{R: 255, A: 128}),
						style.Name("table-view").Part("header-separator").ForegroundColor(color.NRGBA{B: 255, A: 128}).BorderWidth(2),
					}
					switch scope {
					case "data":
						rules = append(rules, style.Name("table-view").Part("grid-right").BorderWidth(2))
					case "outline":
						rules = append(rules, style.Name("table-view").Part("outline-vertical").BorderWidth(2))
					case "outer":
						rules = append(rules, style.Name("table-view").Part("outer-vertical").BorderWidth(2))
					case "horizontal-only-frame":
						rules = append(rules, style.Name("table-view").Part("outline-horizontal").BorderWidth(2))
					}
					tableBorderApp(t, rules...)
					v, _, first, _ := tableFixture(20)
					defer v.SetModel(nil)
					first.SetMinWidth(columnWidth)
					first.SetWidth(columnWidth)
					last := NewTableColumn("last", "Last")
					last.SetMinWidth(columnWidth)
					last.SetWidth(columnWidth)
					v.SetColumns(first, last)
					tableArrange(v, 240, 180)
					v.scroll.SetScrollX(offset)
					header := v.headerViewport.Rect()
					enclosed := scope == "outline" || scope == "outer"
					for _, scale := range []float32{1, 2} {
						pixels := tablePixels(t, v.Rect().Size, scale, func(p *tablePixelPainter) { v.Paint(p) })
						want := color.RGBA{R: 128, A: 128}
						if enclosed {
							want = color.RGBA{R: 64, B: 128, A: 192}
						}
						// 纵向槽上方：框外模式只有背景，框内模式有分隔线。
						x, y := header.X+header.Width+2, header.Y+header.Height-1
						checkTableEdgePixel(t, pixels.RGBAAt(int(x*scale), int(y*scale)), want)
						if columnWidth == 70 {
							blank := color.RGBA{}
							if enclosed {
								blank = want
							}
							checkTableEdgePixel(t, pixels.RGBAAt(int((header.X+180)*scale), int(y*scale)), blank)
						}
						// 父控件不重复覆盖真实表头，避免半透明背景重复合成。
						checkTableEdgePixel(t, pixels.RGBAAt(int((header.X+10)*scale), int((header.Y+10)*scale)), color.RGBA{})
					}
				})
			}
		}
	}
}

func TestTableHeaderGapStopsAtNearerTightOutline(t *testing.T) {
	tableBorderApp(t,
		style.Name("table-view").Part("header").BackgroundColor(color.NRGBA{R: 255, A: 128}),
		style.Name("table-view").Part("header-separator").ForegroundColor(color.NRGBA{B: 255, A: 128}).BorderWidth(2),
		style.Name("table-view").Part("outline-vertical").BorderWidth(2),
		style.Name("table-view").Part("outer-vertical").BorderWidth(2),
	)
	v, _, first, _ := tableFixture(2)
	defer v.SetModel(nil)
	first.SetWidth(70)
	last := NewTableColumn("last", "Last")
	last.SetWidth(70)
	v.SetColumns(first, last)
	tableArrange(v, 240, 180)
	header := v.headerViewport.Rect()
	pixels := tablePixels(t, v.Rect().Size, 1, func(p *tablePixelPainter) { v.Paint(p) })
	if got := pixels.RGBAAt(180, int(header.Y+header.Height)-1); got != (color.RGBA{}) {
		t.Fatalf("无条时表头补位穿过紧包围边界，延伸到整体外框：%v", got)
	}
}

// 同一页面的不同表格按Name+Part独立绘制，不能落回全局表头或行选择器。
func TestTablePartsUseOwnerStyleName(t *testing.T) {
	old := gui.App
	gui.App = &separatorApp{sheet: style.Sheet(
		style.Name("orders").Part("header").BackgroundColor(color.RGBA{R: 255, A: 255}).BorderWidth(0),
		style.Name("orders").Part("row").BackgroundColor(color.RGBA{G: 255, A: 255}).BorderWidth(0),
		style.Name("orders").Part("row-selected").BackgroundColor(color.RGBA{B: 255, A: 255}).BorderWidth(0),
		style.Name("test").Part("header").BackgroundColor(color.RGBA{G: 255, A: 255}).BorderWidth(0),
		style.Name("test").Part("row").BackgroundColor(color.RGBA{R: 255, A: 255}).BorderWidth(0),
	)}
	t.Cleanup(func() { gui.App = old })
	for _, tc := range []struct {
		name        string
		header, row color.RGBA
	}{
		{"orders", color.RGBA{R: 255, A: 255}, color.RGBA{G: 255, A: 255}},
		{"test", color.RGBA{G: 255, A: 255}, color.RGBA{R: 255, A: 255}},
	} {
		v, _, c, _ := tableFixture(1)
		defer v.SetModel(nil)
		v.SetStyleName(tc.name)
		tableArrange(v, 240, 180)
		h, row := v.headers[c], v.realized["r0"]
		header := tablePixels(t, h.Rect().Size, 1, func(p *tablePixelPainter) { h.Paint(p) })
		body := tablePixels(t, row.Rect().Size, 1, func(p *tablePixelPainter) { row.Paint(p) })
		// sRGB、不透明预乘RGBA，整像素内区，无AA，不需要容差。
		if header.RGBAAt(12, 12) != tc.header || body.RGBAAt(12, 12) != tc.row {
			t.Fatalf("%s未使用所属表格Part：header=%v row=%v", tc.name, header.RGBAAt(12, 12), body.RGBAAt(12, 12))
		}
		if h.label.StyleName() != tc.name || h.label.StylePart() != "header-text" {
			t.Fatal("表头文字没有明确的所属Name/Part")
		}
		if tc.name == "orders" {
			v.SetSelection([]string{"r0"})
			body = tablePixels(t, row.Rect().Size, 1, func(p *tablePixelPainter) { row.Paint(p) })
			if body.RGBAAt(12, 12) != (color.RGBA{B: 255, A: 255}) {
				t.Fatal("选中行没有使用独立Part")
			}
		}
	}
}

func TestTableStyleNameUpdatesOwnedPartsWithoutRebindingContent(t *testing.T) {
	old := gui.App
	gui.App = &separatorApp{sheet: style.Sheet(
		style.Name("orders").Part("grid-vertical").BorderWidth(3),
		style.Name("orders").Part("grid-right").BorderWidth(3),
		style.Name("other").Part("grid-vertical").BorderWidth(7),
		style.Name("other").Part("grid-right").BorderWidth(7),
	)}
	t.Cleanup(func() { gui.App = old })
	v, _, c, d := tableFixture(4)
	defer v.SetModel(nil)
	v.SetStyleName("orders")
	tableArrange(v, 240, 180)
	row := v.realized["r0"]
	content := row.cells[0].content
	before := content.Rect().Width
	binds := d.binds
	v.SetStyleName("other")
	tableArrange(v, 240, 180)
	if content.Rect().Width != before-4 || d.binds != binds || row.cells[0].content != content || v.headers[c].label.StyleName() != "other" {
		t.Fatalf("修改StyleName未更新网格测量，或重绑了业务内容：before=%g after=%g binds=%d/%d", before, content.Rect().Width, binds, d.binds)
	}
	v.SetStyleName("")
	tableArrange(v, 240, 180)
	if v.headers[c].label.StyleName() != "table-view" {
		t.Fatal("清除StyleName未恢复默认部件名称")
	}
}

func TestTablePartsDoNotRenameApplicationCellContent(t *testing.T) {
	v, _, c, d := tableFixture(1)
	defer v.SetModel(nil)
	d.setup = func() gui.Widget { l := gui.NewLabel("cell"); l.SetStyleName("application-cell"); return l }
	c.SetDelegate(d)
	v.SetStyleName("orders")
	tableArrange(v, 240, 180)
	content := v.realized["r0"].cells[0].content
	v.SetStyleName("other")
	tableArrange(v, 240, 180)
	if content.StyleName() != "application-cell" {
		t.Fatal("表格Part污染了应用提供的单元格样式")
	}
}

func tableActualWidths(v *TableView) []float32 {
	widths := make([]float32, len(v.visibleColumns))
	for i, c := range v.visibleColumns {
		widths[i] = c.allocatedWidth
	}
	return widths
}

func tableCheckWidths(t *testing.T, v *TableView, want []float32) {
	t.Helper()
	// float32小数边界累计允许0.001 DIP误差，2x下仍小于0.002物理像素。
	for i, width := range tableActualWidths(v) {
		if math.Abs(float64(width-want[i])) > .001 {
			t.Fatalf("列%d实际宽度=%g，预期%g；整组=%v", i, width, want[i], tableActualWidths(v))
		}
	}
}

// 从真实分配边缘派发输入，每次移动后布局，不能只断言基础Width。
func TestTableResizeSequentialShrunkColumns(t *testing.T) {
	v, _, first, _ := tableFixture(100)
	defer v.SetModel(nil)
	columns := []*TableColumn{first, NewTableColumn("note", "Notes"), NewTableColumn("action", "Action"), NewTableColumn("size", "Size"), NewTableColumn("description", "Description")}
	for i, c := range columns {
		c.SetWidth([]float32{240, 200, 100, 140, 420}[i])
		c.SetMinWidth([]float32{80, 80, 80, 40, 40}[i])
	}
	v.SetColumns(columns...)
	tableArrange(v, 856, 180)
	before := tableActualWidths(v)
	d, host := new(gui.EventDispatcher), &tabInputHost{root: v}
	for _, index := range []int{3, 4} {
		start := tableActualWidths(v)
		bounds := v.headers[columns[index]].Snapshot().Bounds
		x := bounds.X + bounds.Width - 4
		dispatchTabPointer(t, d, host, events.PointerDown, x, 16)
		dispatchTabPointer(t, d, host, events.PointerMove, x+12, 16)
		tableArrange(v, 856, 180)
		want := slices.Clone(start)
		want[index] += 12
		if index == 3 {
			want[4] -= 12
		}
		tableCheckWidths(t, v, want)
		dispatchTabPointer(t, d, host, events.PointerUp, x+12, 16)
		v.Refresh()
		v.SetColumns(columns...) // 相同声明式列集合不能触发重新分配。
		tableArrange(v, 856, 180)
		tableCheckWidths(t, v, want)
	}
	if math.Abs(float64(columns[3].Width()-before[3]-12)) > .001 || math.Abs(float64(columns[4].Width()-before[4])) > .001 || v.scroll.Snapshot().MaxScrollX <= 0 {
		t.Fatalf("连续拖动未保留选择的基础宽度/末列溢出：%g/%g maxX=%g", columns[3].Width(), columns[4].Width(), v.scroll.Snapshot().MaxScrollX)
	}
}

// 条的外观或槽位变化沿现有视口分配处理，不能抹掉已经确认的手动列边缘。
func TestTableResizeSurvivesBarOptions(t *testing.T) {
	v, _, first, _ := tableFixture(100)
	defer v.SetModel(nil)
	middle, last := NewTableColumn("middle", "Middle"), NewTableColumn("last", "Last")
	for _, column := range []*TableColumn{first, middle, last} {
		column.SetWidth(100)
		column.SetMinWidth(60)
	}
	v.SetColumns(first, middle, last)
	tableArrange(v, 310, 180)
	d, host := new(gui.EventDispatcher), &tabInputHost{root: v}
	x := v.headers[middle].Snapshot().Bounds.X + middle.allocatedWidth - 4
	dispatchTabPointer(t, d, host, events.PointerDown, x, 16)
	dispatchTabPointer(t, d, host, events.PointerMove, x+20, 16)
	dispatchTabPointer(t, d, host, events.PointerUp, x+20, 16)
	tableArrange(v, 310, 180)
	tableCheckWidths(t, v, []float32{100, 120, 80})
	for _, column := range []*TableColumn{first, middle, last} {
		column.ConnectResize(func(float32) { t.Fatal("更改滚动条配置产生用户Resize") })
	}
	for _, tc := range []struct {
		options gui.ScrollBarOptions
		want    []float32
	}{
		{gui.ScrollBarOptions{ThumbThickness: 6}, []float32{100, 120, 80}},
		{gui.ScrollBarOptions{Thickness: 20, Spacing: 4}, []float32{100, 120, 64}},
		{gui.ScrollBarOptions{Policy: gui.ScrollBarHidden}, []float32{100, 120, 88}},
		{gui.ScrollBarOptions{}, []float32{100, 120, 80}},
	} {
		v.SetVScrollBarOptions(tc.options)
		tableArrange(v, 310, 180)
		tableCheckWidths(t, v, tc.want)
		if first.Width() != 100 || middle.Width() != 120 || last.Width() != 100 {
			t.Fatal("自动分配改写了基础宽度")
		}
	}
}

func TestTableResizeRightAllocationAndCancel(t *testing.T) {
	for _, expand := range []bool{false, true} {
		t.Run(map[bool]string{false: "保留空白", true: "右侧伸展"}[expand], func(t *testing.T) {
			v, _, first, _ := tableFixture(100)
			defer v.SetModel(nil)
			middle, last := NewTableColumn("middle", "Middle"), NewTableColumn("last", "Last")
			for _, c := range []*TableColumn{first, middle, last} {
				c.SetWidth(100)
			}
			middle.SetMinWidth(80)
			middle.SetMaxWidth(180)
			last.SetMinWidth(90)
			last.SetExpand(expand)
			last.SetResizable(false) // 间接分配不受直接拖动开关影响。
			v.SetColumns(first, middle, last)
			tableArrange(v, 310, 180)
			tableCheckWidths(t, v, []float32{100, 100, 100})
			var notifications []float32
			middle.ConnectResize(func(width float32) { notifications = append(notifications, width) })
			last.ConnectResize(func(float32) { t.Fatal("右侧自动分配发出Resize") })
			d, host := new(gui.EventDispatcher), &tabInputHost{root: v}
			bounds := v.headers[middle].Snapshot().Bounds
			x := bounds.X + bounds.Width - 4
			dispatchTabPointer(t, d, host, events.PointerDown, x, 16)
			for _, step := range []struct {
				delta float32
				want  []float32
			}{
				{30, []float32{100, 130, 90}},
				{5, []float32{100, 105, 95}},
				{-50, []float32{100, 80, map[bool]float32{false: 100, true: 120}[expand]}},
				{0, []float32{100, 100, 100}},
				{12, []float32{100, 112, 90}},
			} {
				dispatchTabPointer(t, d, host, events.PointerMove, x+step.delta, 16)
				tableArrange(v, 310, 180)
				tableCheckWidths(t, v, step.want)
			}
			tableKey(t, d, host, events.KeyEscape, 0)
			tableArrange(v, 310, 180)
			tableCheckWidths(t, v, []float32{100, 100, 100})
			if !slices.Equal(notifications, []float32{130, 105, 80, 100, 112, 100}) || last.Width() != 100 {
				t.Fatalf("通知或右侧基础宽度错误：%v/%g", notifications, last.Width())
			}
		})
	}
}

func TestTableResizeKeepsProtectedNeighborBaseWidth(t *testing.T) {
	v, _, first, _ := tableFixture(0)
	defer v.SetModel(nil)
	protected, last := NewTableColumn("protected", "Protected"), NewTableColumn("last", "Last")
	for _, c := range []*TableColumn{first, protected, last} {
		c.SetWidth(100)
	}
	protected.SetShrink(false)
	protected.SetExpand(true)
	v.SetColumns(first, protected, last)
	// 表格外框两侧各占 1 DIP，内容视口宽 320 DIP。
	tableArrange(v, 322, 180)
	tableCheckWidths(t, v, []float32{100, 120, 100})
	var resized []float32
	protected.ConnectResize(func(width float32) { resized = append(resized, width) })
	d, host := new(gui.EventDispatcher), &tabInputHost{root: v}
	x := v.headers[first].Snapshot().Bounds.X + first.allocatedWidth - 4
	dispatchTabPointer(t, d, host, events.PointerDown, x, 16)
	dispatchTabPointer(t, d, host, events.PointerMove, x+50, 16)
	tableArrange(v, 322, 180)
	tableCheckWidths(t, v, []float32{150, 100, 70})
	dispatchTabPointer(t, d, host, events.PointerMove, x+110, 16)
	tableArrange(v, 322, 180)
	tableCheckWidths(t, v, []float32{210, 100, 40})
	if v.scroll.Snapshot().MaxScrollX <= 0 || len(resized) != 0 || protected.Width() != 100 {
		t.Fatal("相邻列拖宽时应保留受保护的基础宽度并允许横滚")
	}
	tableKey(t, d, host, events.KeyEscape, 0)
	dispatchTabPointer(t, d, host, events.PointerUp, x+110, 16)
	tableArrange(v, 322, 180)
	tableCheckWidths(t, v, []float32{100, 120, 100})

	x = v.headers[protected].Snapshot().Bounds.X + protected.allocatedWidth - 4
	dispatchTabPointer(t, d, host, events.PointerDown, x, 16)
	dispatchTabPointer(t, d, host, events.PointerMove, x-40, 16)
	dispatchTabPointer(t, d, host, events.PointerUp, x-40, 16)
	tableArrange(v, 322, 180)
	tableCheckWidths(t, v, []float32{100, 80, 100})
	if protected.Width() != 80 || protected.Shrink() || !slices.Equal(resized, []float32{80}) {
		t.Fatalf("直接拖窄未更新基础宽度，或改变收缩配置：base=%g signals=%v", protected.Width(), resized)
	}
}

// 受控应用写入新值后，旧输入和Esc都不能恢复旧快照。
func TestTableResizeExplicitWriteInvalidatesGesture(t *testing.T) {
	v, _, column, _ := tableFixture(100)
	defer v.SetModel(nil)
	tableArrange(v, 300, 180)
	d, host := new(gui.EventDispatcher), &tabInputHost{root: v}
	dispatchTabPointer(t, d, host, events.PointerDown, 156, 16)
	dispatchTabPointer(t, d, host, events.PointerMove, 176, 16)
	column.SetWidth(210)
	dispatchTabPointer(t, d, host, events.PointerMove, 186, 16)
	tableKey(t, d, host, events.KeyEscape, 0)
	dispatchTabPointer(t, d, host, events.PointerUp, 186, 16)
	if column.Width() != 210 {
		t.Fatalf("旧手势覆盖应用的新宽度：%g", column.Width())
	}
}

func TestTableResizeBlankRestoreAndExistingOverflow(t *testing.T) {
	for _, tc := range []struct {
		name           string
		viewport       float32
		widths, minima []float32
		expand         int
		delta          float32
		want           []float32
	}{
		{"先用空白", 400, []float32{100, 100, 100}, nil, -1, 40, []float32{100, 140, 100}},
		{"再借右侧", 400, []float32{100, 100, 100}, nil, -1, 120, []float32{100, 220, 80}},
		{"先恢复基础", 300, []float32{200, 200, 200, 200}, nil, 3, -30, []float32{75, 45, 90, 90}},
		{"先减少已有溢出", 100, []float32{100, 100, 100}, []float32{80, 40, 80}, -1, -40, []float32{80, 40, 80}},
		{"不重分配已有溢出", 100, []float32{100, 100, 100}, []float32{80, 40, 80}, -1, 12, []float32{80, 52, 80}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := NewTableView()
			columns := make([]*TableColumn, len(tc.widths))
			for i, width := range tc.widths {
				c := NewTableColumn(string(rune('a'+i)), "Column")
				c.SetWidth(width)
				if tc.minima != nil {
					c.SetMinWidth(tc.minima[i])
				}
				c.SetExpand(i == tc.expand)
				columns[i] = c
			}
			v.SetColumns(columns...)
			v.setColumnViewportWidth(tc.viewport)
			r := v.beginColumnResize(columns[1])
			r.width = columns[1].clamp(r.width + tc.delta)
			columns[1].width = r.width
			r.allocate(v)
			tableCheckWidths(t, v, tc.want)
		})
	}
}

func TestTableResizeNoMovementAndReturnToOrigin(t *testing.T) {
	for _, expand := range []bool{false, true} {
		v, _, c, _ := tableFixture(100)
		c.SetWidth(200)
		c.SetExpand(expand)
		width := float32(120)
		if expand {
			width = 400
		}
		tableArrange(v, width, 180)
		before := c.allocatedWidth
		resizes := 0
		c.ConnectResize(func(float32) { resizes++ })
		d, host := new(gui.EventDispatcher), &tabInputHost{root: v}
		bounds := v.headers[c].Snapshot().Bounds
		x := bounds.X + bounds.Width - 4
		dispatchTabPointer(t, d, host, events.PointerDown, x, 16)
		dispatchTabPointer(t, d, host, events.PointerUp, x, 16)
		if c.Width() != 200 || c.allocatedWidth != before || resizes != 0 {
			t.Fatal("点击将实际宽度写回基础偏好")
		}
		dispatchTabPointer(t, d, host, events.PointerDown, x, 16)
		dispatchTabPointer(t, d, host, events.PointerMove, x-12, 16)
		tableArrange(v, width, 180)
		dispatchTabPointer(t, d, host, events.PointerMove, x, 16)
		tableArrange(v, width, 180)
		dispatchTabPointer(t, d, host, events.PointerUp, x, 16)
		if c.Width() != 200 || c.allocatedWidth != before || resizes != 2 {
			t.Fatal("拖回原边缘未恢复原偏好/产生重复通知")
		}
		v.SetModel(nil)
	}
}

func TestTableResizeScrollbarOccupancyAndAutomaticResume(t *testing.T) {
	v, _, first, _ := tableFixture(4)
	defer v.SetModel(nil)
	middle, last := NewTableColumn("middle", "Middle"), NewTableColumn("last", "Last")
	for _, c := range []*TableColumn{first, middle, last} {
		c.SetWidth(100)
	}
	v.SetColumns(first, middle, last)
	tableArrange(v, 310, 172)
	if v.scroll.Snapshot().MaxScrollY != 0 {
		t.Fatal("初始四行应能放下")
	}
	d, host := new(gui.EventDispatcher), &tabInputHost{root: v}
	bounds := v.headers[last].Snapshot().Bounds
	x := bounds.X + bounds.Width - 4
	dispatchTabPointer(t, d, host, events.PointerDown, x, 16)
	dispatchTabPointer(t, d, host, events.PointerMove, x+20, 16)
	tableArrange(v, 310, 172)
	tableCheckWidths(t, v, []float32{100, 100, 120})
	if v.scroll.Snapshot().MaxScrollY <= 0 || v.scroll.Snapshot().MaxScrollX <= 0 {
		t.Fatal("未建立横向条促使纵向条出现的场景")
	}
	dispatchTabPointer(t, d, host, events.PointerUp, x+20, 16)
	tableArrange(v, 310, 172)
	tableCheckWidths(t, v, []float32{100, 100, 120})
	// 外部尺寸变化后允许全列重新分配，但保留用户基础偏好。
	tableArrange(v, 400, 172)
	tableCheckWidths(t, v, []float32{100, 100, 120})
	tableArrange(v, 250, 172)
	if first.allocatedWidth >= 100 || last.Width() != 120 || v.columnResize != nil {
		t.Fatal("真实尺寸变化未恢复自动收缩")
	}
}

func TestTableResizeCancelRestoresPreviousManualAllocation(t *testing.T) {
	v, _, first, _ := tableFixture(100)
	defer v.SetModel(nil)
	last := NewTableColumn("last", "Last")
	v.SetColumns(first, last)
	tableArrange(v, 250, 180)
	d, host := new(gui.EventDispatcher), &tabInputHost{root: v}
	drag := func(c *TableColumn, delta float32, cancel bool) {
		bounds := v.headers[c].Snapshot().Bounds
		x := bounds.X + bounds.Width - 4
		dispatchTabPointer(t, d, host, events.PointerDown, x, 16)
		dispatchTabPointer(t, d, host, events.PointerMove, x+delta, 16)
		tableArrange(v, 250, 180)
		if cancel {
			tableKey(t, d, host, events.KeyEscape, 0)
		}
		dispatchTabPointer(t, d, host, events.PointerUp, x+delta, 16)
		tableArrange(v, 250, 180)
	}
	drag(first, 12, false)
	before := tableActualWidths(v)
	drag(last, 20, true)
	tableCheckWidths(t, v, before)
	if v.columnResize == nil || v.columnResize.previous != nil {
		t.Fatal("取消未恢复前一分配/保留无界手势历史")
	}
}

func TestTableResizeTracksContentCoordinatesWhileScrolling(t *testing.T) {
	v, _, first, _ := tableFixture(100)
	defer v.SetModel(nil)
	middle, last := NewTableColumn("middle", "Middle"), NewTableColumn("last", "Last")
	first.SetMinWidth(160)
	last.SetMinWidth(160)
	v.SetColumns(first, middle, last)
	tableArrange(v, 310, 180)
	v.scroll.SetScrollX(40)
	before := middle.allocatedWidth
	d, host := new(gui.EventDispatcher), &tabInputHost{root: v}
	bounds := v.headers[middle].Snapshot().Bounds
	x := bounds.X + bounds.Width - 4
	dispatchTabPointer(t, d, host, events.PointerDown, x, 16)
	dispatchTabPointer(t, d, host, events.PointerMove, x+24, 16)
	tableArrange(v, 310, 180)
	v.scroll.SetScrollX(52)
	dispatchTabPointer(t, d, host, events.PointerMove, x+24, 16)
	tableArrange(v, 310, 180)
	tableCheckWidths(t, v, []float32{160, before + 36, 160})
	after := v.headers[middle].Snapshot().Bounds
	if math.Abs(float64(after.X+after.Width-bounds.X-bounds.Width-24)) > .001 {
		t.Fatal("内容偏移变化后屏幕边缘没有保持在指针处")
	}
	dispatchTabPointer(t, d, host, events.PointerUp, x+24, 16)
}

func TestTableResizeGeometryChangesInvalidateOldInput(t *testing.T) {
	for _, name := range []string{"min", "max", "expand", "order", "other-width"} {
		t.Run(name, func(t *testing.T) {
			v, _, first, _ := tableFixture(100)
			defer v.SetModel(nil)
			other := NewTableColumn("other", "Other")
			v.SetColumns(first, other)
			tableArrange(v, 400, 180)
			d, host := new(gui.EventDispatcher), &tabInputHost{root: v}
			dispatchTabPointer(t, d, host, events.PointerDown, 156, 16)
			dispatchTabPointer(t, d, host, events.PointerMove, 176, 16)
			switch name {
			case "min":
				first.SetMinWidth(120)
			case "max":
				first.SetMaxWidth(190)
			case "expand":
				first.SetExpand(true)
			case "order":
				v.SetColumns(other, first)
			case "other-width":
				other.SetWidth(190)
			}
			tableArrange(v, 400, 180)
			before := tableActualWidths(v)
			dispatchTabPointer(t, d, host, events.PointerMove, 196, 16)
			tableKey(t, d, host, events.KeyEscape, 0)
			dispatchTabPointer(t, d, host, events.PointerUp, 196, 16)
			tableArrange(v, 400, 180)
			tableCheckWidths(t, v, before)
			if first.Width() != 180 {
				t.Fatal("旧手势覆盖了应用的新列配置")
			}
		})
	}
}

func TestTableResizeClampedMotionPreservesBasePreference(t *testing.T) {
	v, _, c, _ := tableFixture(100)
	defer v.SetModel(nil)
	tableArrange(v, 50, 180)
	if c.allocatedWidth != c.MinWidth() {
		t.Fatal("未建立最小宽度场景")
	}
	c.ConnectResize(func(float32) { t.Fatal("被下限挡住的位移发送Resize") })
	d, host := new(gui.EventDispatcher), &tabInputHost{root: v}
	bounds := v.headers[c].Snapshot().Bounds
	x := bounds.X + bounds.Width - 4
	dispatchTabPointer(t, d, host, events.PointerDown, x, 16)
	dispatchTabPointer(t, d, host, events.PointerMove, x-12, 16)
	dispatchTabPointer(t, d, host, events.PointerUp, x-12, 16)
	if c.Width() != 160 {
		t.Fatal("无有效位移时改写了基础偏好")
	}
}

func TestTableResizeActualChangeWithSameBaseStillNotifies(t *testing.T) {
	v, _, c, _ := tableFixture(100)
	defer v.SetModel(nil)
	c.SetWidth(100)
	c.SetExpand(true)
	tableArrange(v, 400, 180)
	before := c.allocatedWidth
	var widths []float32
	c.ConnectResize(func(w float32) { widths = append(widths, w) })
	d, host := new(gui.EventDispatcher), &tabInputHost{root: v}
	bounds := v.headers[c].Snapshot().Bounds
	x := bounds.X + bounds.Width - 4
	dispatchTabPointer(t, d, host, events.PointerDown, x, 16)
	dispatchTabPointer(t, d, host, events.PointerMove, x+100-before, 16)
	tableArrange(v, 400, 180)
	tableCheckWidths(t, v, []float32{100})
	tableKey(t, d, host, events.KeyEscape, 0)
	tableArrange(v, 400, 180)
	tableCheckWidths(t, v, []float32{before})
	if !slices.Equal(widths, []float32{100, 100}) {
		t.Fatalf("实际变化被相同基础宽度过滤：%v", widths)
	}
}

// 真实表体组合不能因小数视口把末行底线裁掉，不能调整应用分配的高度。
func TestTableLastRowFullyVisibleAtFractionalViewport(t *testing.T) {
	for _, height := range []float32{100.1, 100.25, 100.5, 100.75, 120.9} {
		v, _, _, _ := tableFixture(3)
		tableArrange(v, 240, height)
		v.scroll.SetScrollY(math.MaxFloat32)
		tableArrange(v, 240, height)
		row := v.realized["r2"]
		if row == nil {
			t.Fatal("滚到底未实现末行")
		}
		end := row.Rect().Y + row.Rect().Height
		viewport := v.body.Rect().Height
		if end > viewport || viewport-end >= 1 || v.Rect().Height != height || v.Snapshot().ScrollY != v.Snapshot().MaxScrollY {
			t.Fatalf("末行底部被裁切或分配高度被改写：height=%g end=%g viewport=%g", height, end, viewport)
		}
		v.SetModel(nil)
	}
}

func TestTableBarOptionsGeometryAndInput(t *testing.T) {
	tableBorderApp(t)
	v, _, first, _ := tableFixture(20)
	defer v.SetModel(nil)
	last := NewTableColumn("last", "Last")
	for _, c := range []*TableColumn{first, last} {
		c.SetMinWidth(140)
		c.SetWidth(140)
	}
	v.SetColumns(first, last)
	notifications := 0
	first.ConnectResize(func(float32) { notifications++ })
	last.ConnectResize(func(float32) { notifications++ })
	h := gui.ScrollBarOptions{Thickness: 10, ThumbThickness: 6, Spacing: 3}
	vertical := gui.ScrollBarOptions{Thickness: 20, ThumbThickness: 8, Spacing: 4}
	v.SetHScrollBarOptions(h)
	v.SetVScrollBarOptions(vertical)
	tableArrange(v, 240, 180)
	if v.HScrollBarOptions() != (gui.ScrollBarOptions{Thickness: 10, ThumbThickness: 6, Spacing: 3}) || v.VScrollBarOptions() != vertical {
		t.Fatal("表格没有转发配置")
	}
	want := gui.ScrollGeometry{Viewport: geometry.Rect(0, 0, 216, 135), HScrollBar: geometry.Rect(0, 138, 216, 10), VScrollBar: geometry.Rect(220, 0, 20, 135), Corner: geometry.Rect(220, 138, 20, 10)}
	if g := v.scroll.ScrollGeometry(); g != want || v.headerViewport.Rect() != geometry.Rect(0, 0, 216, 32) {
		t.Fatalf("自定义槽位造成表头／正文不齐：geometry=%+v header=%v", g, v.headerViewport.Rect())
	}
	for _, row := range v.realized {
		for i, cell := range row.cells {
			if cell.Rect().X != v.headers[v.visibleColumns[i]].Rect().X || cell.Rect().Width != 140 {
				t.Fatal("单元格没有沿用表头的实际列几何")
			}
		}
	}
	v.SetSelection([]string{"r0"})
	v.SetCurrent("r0")
	d, host := new(gui.EventDispatcher), &tabInputHost{root: v}
	// 正文右侧间距：视口止于216，轨道始于220，不能清选、排序或激活。
	dispatchTabPointer(t, d, host, events.PointerDown, 218, 50)
	dispatchTabPointer(t, d, host, events.PointerUp, 218, 50)
	if len(v.Selection()) != 1 || v.Current() != "r0" {
		t.Fatal("间距被当成正文点击")
	}
	v.SetVScrollBarOptions(gui.ScrollBarOptions{Policy: gui.ScrollBarHidden})
	tableArrange(v, 240, 180)
	if v.scroll.ScrollGeometry().VScrollBar != (geometry.Rectangle{}) || v.scroll.Snapshot().MaxScrollY == 0 || first.Width() != 140 || last.Width() != 140 || notifications != 0 {
		t.Fatal("隐藏内置条改变了基础列宽／通知，或禁止了滚动")
	}
}

func tableVerticalBar(t *testing.T, v *TableView) *gui.ScrollBar {
	t.Helper()
	for _, child := range v.scroll.Children() {
		if b, ok := child.(*gui.ScrollBar); ok && b.Orientation() == layout.DirectionVertical {
			return b
		}
	}
	t.Fatal("缺少内部纵向ScrollBar")
	return nil
}

func TestTableScrollStyleNameFollowsOwner(t *testing.T) {
	old := gui.App
	want := map[string]color.RGBA{
		"table-view": {R: 200, A: 255},
		"orders":     {G: 200, A: 255},
		"test":       {B: 200, A: 255},
	}
	var rules []style.Rule
	for name, ink := range want {
		rules = append(rules, style.Name(name).Part("corner").BackgroundColor(ink).BorderWidth(0).Radius(0))
	}
	rules = append(rules, style.Name("scroll-view").Part("corner").BackgroundColor(color.RGBA{R: 255, B: 255, A: 255}))
	gui.App = &separatorApp{sheet: style.Sheet(rules...)}
	t.Cleanup(func() { gui.App = old })
	v, _, column, _ := tableFixture(100)
	defer v.SetModel(nil)
	column.SetMinWidth(300)
	column.SetWidth(300)
	for _, name := range []string{"table-view", "orders", "test", "table-view"} {
		if name == "table-view" {
			v.SetStyleName("")
		} else {
			v.SetStyleName(name)
		}
		tableArrange(v, 240, 180)
		if v.scroll.StyleName() != name || tableVerticalBar(t, v).StyleName() != name {
			t.Fatalf("内部滚动部件未随所属表格切换：scroll=%q bar=%q want=%q", v.scroll.StyleName(), tableVerticalBar(t, v).StyleName(), name)
		}
		corner := v.scroll.ScrollGeometry().Corner
		if corner.Width <= 0 || corner.Height <= 0 {
			t.Fatal("未建立双轴交汇角")
		}
		pixels := tablePixels(t, v.scroll.Rect().Size, 1, func(p *tablePixelPainter) { v.scroll.Paint(p) })
		got := pixels.RGBAAt(int(corner.X+corner.Width/2), int(corner.Y+corner.Height/2))
		if got != want[name] {
			t.Fatalf("corner未使用所属样式或未随Name切换：name=%s got=%v want=%v", name, got, want[name])
		}
	}
}

// sRGB预乘RGBA；整数色带在1x/2x满覆盖，半透明合成只允许1级8位量化误差。
func TestTableHeaderScrollGapPixels(t *testing.T) {
	old := gui.App
	gui.App = &separatorApp{sheet: style.Sheet(
		style.Name("table-view").BackgroundColor(color.Transparent).BorderWidth(0),
		style.Name("table-view").Part("frame").BackgroundColor(color.Transparent).BorderWidth(0).Radius(0),
		// 本组验证有包围框时的槽位补画；框外范围在独立端点回归中覆盖。
		style.Name("table-view").Part("outline-vertical").BorderWidth(1),
		style.Name("table-view").Part("header").BackgroundColor(color.NRGBA{R: 255, A: 128}).BorderWidth(0),
		style.Name("table-view").Part("header-separator").ForegroundColor(color.NRGBA{B: 255, A: 128}).BorderWidth(2),
	)}
	t.Cleanup(func() { gui.App = old })
	v, _, _, _ := tableFixture(100)
	defer v.SetModel(nil)
	tableArrange(v, 240, 180)
	header := v.headerViewport.Rect()
	x := int(header.X+header.Width) + 2
	if x >= 240 {
		t.Fatal("没有建立纵向滚动槽空位")
	}
	for _, scale := range []float32{1, 2} {
		pixels := tablePixels(t, v.Rect().Size, scale, func(p *tablePixelPainter) { v.Paint(p) })
		for _, sample := range []struct {
			x, y int
			want color.RGBA
		}{
			{x, 2, color.RGBA{R: 128, A: 128}},
			{x, int(header.Height) - 1, color.RGBA{R: 64, B: 128, A: 192}},
			{12, 12, color.RGBA{}},                    // 已有表头由其自身绘制，父控件不得重复铺底。
			{x, int(header.Height) + 4, color.RGBA{}}, // 不把表头背景伸入表体。
		} {
			checkTableEdgePixel(t, pixels.RGBAAt(sample.x*int(scale), sample.y*int(scale)), sample.want)
		}
	}
	requests := 0
	v.columns[0].SetSortable(true)
	v.ConnectSortRequest(func(string, SortOrder) { requests++ })
	d, host := new(gui.EventDispatcher), &tabInputHost{root: v}
	dispatchTabPointer(t, d, host, events.PointerDown, float32(x), 4)
	dispatchTabPointer(t, d, host, events.PointerUp, float32(x), 4)
	if requests != 0 || v.Current() != "" || len(v.Selection()) != 0 {
		t.Fatal("表头装饰补位区被当成列或内容行")
	}
	// 无需纵向滚动时不虚构补位区，也不扩展实际单元格边线。
	v.SetModel(nil)
	tableArrange(v, 240, 180)
	pixels := tablePixels(t, v.Rect().Size, 1, func(p *tablePixelPainter) { v.Paint(p) })
	if pixels.RGBAAt(238, 4) != (color.RGBA{}) {
		t.Fatal("无纵向滚动仍绘制补位区")
	}
}

func TestTableScrollBarUsesOwnerPartsAndPointerStates(t *testing.T) {
	old := gui.App
	trough, normal, hover, pressed := color.RGBA{R: 230, G: 230, B: 230, A: 255}, color.RGBA{R: 80, A: 255}, color.RGBA{G: 80, A: 255}, color.RGBA{B: 80, A: 255}
	gui.App = &separatorApp{sheet: style.Sheet(
		style.Name("orders").BackgroundColor(color.White).BorderWidth(0),
		style.Name("orders").Part("frame").BackgroundColor(color.Transparent).BorderWidth(0).Radius(0),
		style.Name("orders").Part("trough").BackgroundColor(trough).BorderWidth(0).Radius(0),
		style.Name("orders").Part("thumb").BackgroundColor(normal).BorderWidth(0).Radius(2),
		style.Name("orders").Part("thumb").State(style.Hovered).BackgroundColor(hover),
		style.Name("orders").Part("thumb").State(style.Pressed).BackgroundColor(pressed),
		style.Name("test").BackgroundColor(color.White).BorderWidth(0),
		style.Name("test").Part("frame").BackgroundColor(color.Transparent).BorderWidth(0).Radius(0),
		style.Name("test").Part("trough").BackgroundColor(color.RGBA{G: 200, A: 255}).BorderWidth(0).Radius(0),
		style.Name("scroll-view").Part("trough").BackgroundColor(color.RGBA{R: 255, B: 255, A: 255}),
	)}
	t.Cleanup(func() { gui.App = old })
	v, _, _, _ := tableFixture(100)
	defer v.SetModel(nil)
	v.SetStyleName("orders")
	tableArrange(v, 240, 180)
	b := tableVerticalBar(t, v)
	check := func(want color.RGBA) {
		t.Helper()
		pixels := tablePixels(t, b.Rect().Size, 1, func(p *tablePixelPainter) { b.Paint(p) })
		if pixels.RGBAAt(4, 10) != want || pixels.RGBAAt(0, int(b.Rect().Height)-1) != trough {
			t.Fatalf("滚动条没有使用所属Part/方形轨道：thumb=%v corner=%v", pixels.RGBAAt(4, 10), pixels.RGBAAt(0, int(b.Rect().Height)-1))
		}
	}
	check(normal)
	d, host := new(gui.EventDispatcher), &tabInputHost{root: v}
	x, y := v.scroll.Rect().X+b.Rect().X+4, v.scroll.Rect().Y+b.Rect().Y+10
	dispatchTabPointer(t, d, host, events.PointerMove, x, y)
	check(hover)
	dispatchTabPointer(t, d, host, events.PointerDown, x, y)
	check(pressed)
	dispatchTabPointer(t, d, host, events.PointerMove, x, y+30)
	dispatchTabPointer(t, d, host, events.PointerUp, x, y+30)
	if v.scroll.ScrollY() <= 0 || b.Snapshot().Role != gui.RoleScrollBar {
		t.Fatal("样式整合破坏了真实滚动输入或滚动条语义")
	}
	v.SetStyleName("test")
	tableArrange(v, 240, 180)
	pixels := tablePixels(t, b.Rect().Size, 1, func(p *tablePixelPainter) { b.Paint(p) })
	if pixels.RGBAAt(0, int(b.Rect().Height)-1) != (color.RGBA{G: 200, A: 255}) {
		t.Fatal("切换所属表格样式后，滚动条仍使用旧Name或全局Part")
	}
}

func TestTableExternalScrollBarKeepsHeaderAndBodyAligned(t *testing.T) {
	tableBorderApp(t)
	v, _, first, _ := tableFixture(30)
	defer v.SetModel(nil)
	first.SetMinWidth(400)
	first.SetWidth(400)
	v.SetHScrollBarOptions(gui.ScrollBarOptions{Policy: gui.ScrollBarHidden})
	v.SetVScrollBarOptions(gui.ScrollBarOptions{Policy: gui.ScrollBarHidden})
	tableArrange(v, 240, 180)
	h, vertical := gui.NewScrollBar(layout.DirectionHorizontal), gui.NewScrollBar(layout.DirectionVertical)
	handle := v.BindScroll(layout.DirectionHorizontal, h)
	defer handle.Disconnect()
	handleY := v.BindScroll(layout.DirectionVertical, vertical)
	defer handleY.Disconnect()
	v.scroll.SetScrollX(80.125)
	v.scroll.SetScrollY(100.25)
	if h.Snapshot().Range.Value != 80.125 || vertical.Snapshot().Range.Value != 100.25 || h.PageSize() != 240 || vertical.PageSize() != 148 {
		t.Fatal("表格外部条没有按正文视口同步")
	}
	if v.headerRow.Rect().X != -80.125 || v.scroll.ScrollGeometry().HScrollBar.Width != 0 || v.scroll.ScrollGeometry().VScrollBar.Height != 0 || first.Width() != 400 {
		t.Fatal("外部关联改变表头对齐、列宽或隐藏槽位")
	}
}

// 基础宽度是偏好值；不足时平分缺口，达到各自下限后由其余列继续承担。
func TestTableColumnShrinkAllocation(t *testing.T) {
	for _, tc := range []struct {
		name     string
		viewport float32
		minimum  [3]float32
		want     [3]float32
	}{
		{"等量收缩", 240, [3]float32{40, 40, 40}, [3]float32{80, 80, 80}},
		{"下限重新分配", 180, [3]float32{90, 40, 40}, [3]float32{90, 45, 45}},
		{"固定首列", 200, [3]float32{100, 40, 40}, [3]float32{100, 50, 50}},
		{"全部达到下限", 100, [3]float32{80, 40, 40}, [3]float32{80, 40, 40}},
		{"零视口仍保留下限", 0, [3]float32{80, 40, 40}, [3]float32{80, 40, 40}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := NewTableView()
			columns := make([]*TableColumn, 3)
			resizes := 0
			for i := range columns {
				c := NewTableColumn(fmt.Sprint(i), "Column")
				c.SetWidth(100)
				c.SetMinWidth(tc.minimum[i])
				c.SetResizable(false) // 手动调整开关不能禁止自动分配。
				c.ConnectResize(func(float32) { resizes++ })
				columns[i] = c
			}
			v.SetColumns(columns...)
			v.setColumnViewportWidth(tc.viewport)
			x := float32(0)
			for i, c := range columns {
				if c.Width() != 100 || c.allocatedWidth != tc.want[i] || v.columnX[i] != x {
					t.Fatalf("列%d：base=%g actual=%g x=%g，预期100/%g/%g", i, c.Width(), c.allocatedWidth, v.columnX[i], tc.want[i], x)
				}
				x += tc.want[i]
			}
			if resizes != 0 || v.columnWidth != x {
				t.Fatalf("自动分配发出Resize或总宽错误：resizes=%d sum=%g", resizes, v.columnWidth)
			}
		})
	}
}

func TestTableColumnShrinkFractionalAndRestore(t *testing.T) {
	for count := 2; count <= 8; count++ {
		v := NewTableView()
		columns := make([]*TableColumn, count)
		for i := range columns {
			columns[i] = NewTableColumn(fmt.Sprint(i), "Column")
			columns[i].SetWidth(100)
			columns[i].SetMinWidth(20 + float32(i)*3.25)
		}
		v.SetColumns(columns...)
		minimum := float32(0)
		for _, c := range columns {
			minimum += c.MinWidth()
		}
		for step := 0; step <= 1000; step++ {
			width := minimum + (float32(count*100)-minimum)*float32(step)/1000
			v.setColumnViewportWidth(width)
			if v.columnWidth > width || width-v.columnWidth > .001 {
				t.Fatalf("%d列小数视口误溢出/过量收缩：viewport=%g actual=%g", count, width, v.columnWidth)
			}
			for _, c := range columns {
				if c.allocatedWidth < c.MinWidth() || c.allocatedWidth > c.Width() || math.IsNaN(float64(c.allocatedWidth)) {
					t.Fatalf("实际列宽越界：%g，范围[%g,%g]", c.allocatedWidth, c.MinWidth(), c.Width())
				}
			}
		}
		v.setColumnViewportWidth(2000)
		for _, c := range columns {
			if c.Width() != 100 || c.allocatedWidth != 100 {
				t.Fatal("空间恢复后未恢复基础宽度")
			}
		}
		columns[count-1].SetExpand(true)
		if v.columnWidth != 2000 {
			t.Fatal("收缩后未恢复伸展策略")
		}
	}
}

func TestTableColumnShrinkProtectionReallocatesSilently(t *testing.T) {
	v, _, first, _ := tableFixture(0)
	defer v.SetModel(nil)
	other := NewTableColumn("other", "Other")
	first.SetWidth(180)
	first.SetMinWidth(60)
	first.SetExpand(true)
	other.SetWidth(100)
	other.SetMinWidth(60)
	v.SetColumns(first, other)
	for _, c := range v.Columns() {
		c.ConnectResize(func(float32) { t.Fatal("切换自动收缩或改变视口不应发送 Resize") })
	}
	if !first.Shrink() || !other.Shrink() {
		t.Fatal("列默认应参与收缩")
	}
	tableArrange(v, 222, 180)
	tableCheckWidths(t, v, []float32{150, 70})
	first.SetShrink(false)
	tableArrange(v, 222, 180)
	tableCheckWidths(t, v, []float32{180, 60})
	if v.scroll.Snapshot().MaxScrollX <= 0 || first.MinWidth() != 60 || first.Width() != 180 || other.Width() != 100 {
		t.Fatal("保护基础宽度后的横滚或基础配置错误")
	}
	tableArrange(v, 342, 180)
	tableCheckWidths(t, v, []float32{240, 100})
	tableArrange(v, 222, 180)
	tableCheckWidths(t, v, []float32{180, 60})
	first.SetShrink(true)
	tableArrange(v, 222, 180)
	tableCheckWidths(t, v, []float32{150, 70})
	if v.scroll.Snapshot().MaxScrollX != 0 {
		t.Fatal("恢复收缩后仍有横向溢出")
	}
}

func TestTableColumnShrinkViewportAndResizeCancel(t *testing.T) {
	v, _, first, _ := tableFixture(100)
	defer v.SetModel(nil)
	other := NewTableColumn("other", "Other")
	v.SetColumns(first, other)
	var resizes []float32
	first.ConnectResize(func(width float32) { resizes = append(resizes, width) })
	tableArrange(v, 200, 180)
	if v.columnWidth != v.body.Rect().Width || v.scroll.Snapshot().MaxScrollX != 0 || first.allocatedWidth >= first.Width() || len(resizes) != 0 {
		t.Fatal("收缩没有使用扣除滚动条后的实际视口，或修改了用户宽度")
	}
	allocated := first.allocatedWidth
	d, host := new(gui.EventDispatcher), &tabInputHost{root: v}
	bounds := v.headers[first].Snapshot().Bounds
	x := bounds.X + bounds.Width - 4
	dispatchTabPointer(t, d, host, events.PointerDown, x, 16)
	dispatchTabPointer(t, d, host, events.PointerMove, x+20, 16)
	if first.Width() != allocated+20 {
		t.Fatal("手动拖动未从收缩后的实际边缘开始")
	}
	tableKey(t, d, host, events.KeyEscape, 0)
	tableArrange(v, 200, 180)
	if first.Width() != 160 || first.allocatedWidth != allocated || !slices.Equal(resizes, []float32{allocated + 20, 160}) {
		t.Fatal("取消未恢复基础宽度或发出额外Resize")
	}
	tableArrange(v, 60, 180)
	if first.allocatedWidth != 40 || other.allocatedWidth != 40 || v.scroll.Snapshot().MaxScrollX <= 0 {
		t.Fatal("达到下限仍不足时没有横向滚动")
	}
	tableArrange(v, 400, 180)
	if first.allocatedWidth != 160 || other.allocatedWidth != 160 || first.Width() != 160 {
		t.Fatal("放大后未恢复基础宽度")
	}
}

type pagingTableModel struct {
	*tableTestModel
	ready, pending bool
	requests       int
}

func (m *pagingTableModel) CanRequestItems() bool { return m.ready && !m.pending }
func (m *pagingTableModel) RequestItems() {
	if m.CanRequestItems() {
		m.pending = true
		m.requests++
	}
}
func (m *pagingTableModel) complete(added int, ready bool) {
	m.pending, m.ready = false, ready
	m.Modify(func(rows []tableRecord) []tableRecord {
		before := len(rows)
		for i := range added {
			rows = append(rows, tableRecord{fmt.Sprintf("r%d", before+i), 60, 20})
		}
		return rows
	})
}

func TestTableViewPagingKeepsRowsAndStateNotifications(t *testing.T) {
	app := newPagingTestApp(t)
	v, base, column, _ := tableFixture(0)
	m := &pagingTableModel{tableTestModel: base, ready: true}
	v.SetModel(m)
	host := newProgressTestHost()
	host.AddChild(host, v)
	defer host.RemoveChild(v)
	tableArrange(v, 300, 200)
	if m.requests != 0 {
		t.Fatal("表体布局同步发起了取数")
	}
	app.dispatch()
	if m.requests != 1 {
		t.Fatal("空表没有请求首批")
	}
	m.complete(1, true)
	tableArrange(v, 300, 200)
	v.SetCurrent("r0")
	v.SetSelection([]string{"r0"})
	row := v.realized["r0"]
	app.dispatch()
	if m.requests != 2 {
		t.Fatal("短表没有继续补满")
	}
	m.complete(0, false)
	tableArrange(v, 300, 200)
	app.dispatch()
	if v.realized["r0"] != row || v.Current() != "r0" || !slices.Equal(v.Selection(), []string{"r0"}) {
		t.Fatal("空批次状态通知丢失行身份或选择")
	}
	m.complete(0, true)
	tableArrange(v, 300, 200)
	app.dispatch()
	if m.requests != 3 {
		t.Fatal("仅加载状态改变没有唤醒重试")
	}
	m.complete(30, true)
	tableArrange(v, 300, 200)
	app.dispatch()
	if m.requests != 3 || v.Snapshot().ItemCount != 31 {
		t.Fatal("已覆盖表体视口时仍继续取数，或快照计入未加载数据")
	}
	column.SetVisible(false)
	tableArrange(v, 300, 200)
	app.dispatch()
	if m.requests != 3 {
		t.Fatal("没有可见列时仍取数")
	}
	column.SetVisible(true)
	v.SetAutoLoad(false)
	tableArrange(v, 300, 200)
	v.scroll.SetScrollY(v.scroll.Snapshot().MaxScrollY)
	tableArrange(v, 300, 200)
	app.dispatch()
	if m.requests != 3 {
		t.Fatal("暂停没有覆盖程序滚动")
	}
	v.SetAutoLoad(true)
	tableArrange(v, 300, 200)
	app.dispatch()
	if m.requests != 4 {
		t.Fatal("恢复后未根据真实表体末尾请求")
	}
}

func TestTableViewPagingSharedModelAndExpiredRequest(t *testing.T) {
	app := newPagingTestApp(t)
	a, base, _, _ := tableFixture(0)
	m := &pagingTableModel{tableTestModel: base, ready: true}
	a.SetModel(m)
	b, _, _, _ := tableFixture(0)
	b.SetModel(m)
	hosts := []*progressTestHost{newProgressTestHost(), newProgressTestHost()}
	for i, table := range []*TableView{a, b} {
		host := hosts[i]
		host.AddChild(host, table)
		defer host.RemoveChild(table)
		tableArrange(table, 300, 180)
	}
	app.dispatch()
	if m.requests != 1 {
		t.Fatal("共享模型收到重复的在途请求")
	}
	m.complete(0, true)
	tableArrange(a, 300, 180)
	a.SetModel(nil)
	app.dispatch()
	if m.requests != 1 {
		t.Fatal("已排队的旧表格模型仍取数")
	}
}

func TestTableViewPagingKeyboardEnd(t *testing.T) {
	app := newPagingTestApp(t)
	table, base, _, _ := tableFixture(30)
	model := &pagingTableModel{tableTestModel: base, ready: true}
	table.SetModel(model)
	host := newProgressTestHost()
	host.AddChild(host, table)
	defer host.RemoveChild(table)
	tableArrange(table, 300, 180)
	input := &tabInputHost{root: table, focus: table}
	tableKey(t, new(gui.EventDispatcher), input, events.KeyEnd, 0)
	for range 6 {
		tableArrange(table, 300, 180)
	}
	app.dispatch()
	if model.requests != 1 || table.Current() != "r29" {
		t.Fatal("End导航未定位已加载末行并触发分页", table.Current(), model.requests)
	}
}

func TestTableViewTouchRowSelection(t *testing.T) {
	v, _, _, _ := tableFixture(8)
	defer v.SetModel(nil)
	tableArrange(v, 300, 180)
	host, d := &tabInputHost{root: v}, new(gui.EventDispatcher)
	for _, kind := range []events.EventType{events.PointerDown, events.PointerUp} {
		if err := d.DispatchEvent(host, events.PointerEvent{PointerType: events.PointerTypeTouch, ID: 1, EventType: kind, Position: geometry.Point{X: 30, Y: 48}}); err != nil {
			t.Fatal(err)
		}
		if kind == events.PointerDown && len(v.Selection()) != 0 {
			t.Fatal("表格触摸按下提前选择")
		}
	}
	if v.Current() != "r0" || !slices.Equal(v.Selection(), []string{"r0"}) {
		t.Fatal("表格轻点未选择行", v.Current(), v.Selection())
	}
}

// 固定表头与正文分别裁剪，但在小数内缩/倍率下必须共享同一横向绘制网格。
// GUI的离屏回归验证该契约的实际遍历，这里验证表格真实布局提供的两个参考点。
func TestTableHeaderSharesBodyPaintGrid(t *testing.T) {
	old := gui.App
	gui.App = &separatorApp{sheet: style.Sheet(style.Name("table-view").Part("frame").BorderWidth(.25))}
	t.Cleanup(func() { gui.App = old })
	v, _, c, _ := tableFixture(20)
	defer v.SetModel(nil)
	c.SetWidth(600.5)
	c.SetMinWidth(600.5)
	tableArrange(v, 240, 180)
	v.Arrange(geometry.Rect(13.25, 7.5, 240, 180))
	body := v.scroll.Child().Parent().(interface {
		ChildPaintOffset() (geometry.Point, geometry.Point)
	})
	for _, scale := range []float32{1, 1.25, 2} {
		for step := 0; step <= 20; step++ {
			v.scroll.SetScrollX(float32(step) / 10)
			ho, ha := v.headerViewport.ChildPaintOffset()
			bo, ba := body.ChildPaintOffset()
			headerX := v.Rect().X + v.headerViewport.Rect().X
			bodyX := v.Rect().X + v.scroll.Rect().X + v.scroll.ScrollGeometry().Viewport.X
			snap := func(anchor, offset float32) float64 {
				return math.Floor(float64((anchor+offset)*scale)+.5) - math.Floor(float64(anchor*scale)+.5)
			}
			if got, want := snap(headerX+ha.X, ho.X), snap(bodyX+ba.X, bo.X); got != want || ho.Y != 0 {
				t.Fatalf("倍率%g 偏移%g 表头位移%g 正文%g", scale, v.scroll.ScrollX(), got, want)
			}
		}
	}
}
