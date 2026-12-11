package gui

import (
	"fmt"
	"math"
	"slices"
	"sync"
	"testing"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/events"
)

var listContentSizeBenchmark geometry.Size

func TestListViewMeasureSeparatesNaturalWidthFromViewport(t *testing.T) {
	lv := NewListView()
	model := NewSliceListModel([]int{0, 1, 2})
	d := newMockListDelegate(nil)
	d.widths = map[int]float32{0: 120, 1: 200, 2: 80}
	lv.SetModel(model)
	lv.SetDelegate(d)
	t.Cleanup(func() { lv.SetModel(nil) })
	for _, width := range []float32{800, 300, 100, 800} {
		lv.LayoutVisible(geometry.Size{Width: width, Height: 30}, geometry.Point{})
		before, bounds, setups, binds := lv.ContentSize(), lv.items[0].Rect(), d.setups, len(d.binds)
		for _, tc := range []struct {
			c    layout.Constraint
			want geometry.Size
		}{
			{layout.Unbounded(), geometry.Size{Width: 200, Height: 30}},
			{layout.Loose(geometry.Size{Width: 100, Height: 20}), geometry.Size{Width: 100, Height: 20}},
			{layout.Tight(geometry.Size{Width: 600, Height: 50}), geometry.Size{Width: 600, Height: 50}},
		} {
			if got := lv.Measure(tc.c).Size; got != tc.want {
				t.Fatalf("视口=%g，测量=%v，期望=%v", width, got, tc.want)
			}
		}
		if lv.ContentSize() != before || lv.items[0].Rect() != bounds || d.setups != setups || len(d.binds) != binds {
			t.Fatal("测量查询改写已分配几何或重新实现行")
		}
		if before.Width != max(width, 200) {
			t.Fatal("滚动范围没有保留视口下限", before)
		}
	}
	lv.SetMinSize(geometry.Size{Width: 250, Height: 40})
	if got := lv.Measure(layout.Unbounded()).Size; got != (geometry.Size{Width: 250, Height: 40}) {
		t.Fatal("自身最小尺寸失效", got)
	}
	lv.SetMaxSize(geometry.Size{Width: 180, Height: 20})
	if got := lv.Measure(layout.Unbounded()).Size; got != (geometry.Size{Width: 180, Height: 20}) {
		t.Fatal("自身最大尺寸失效", got)
	}
	lv.SetMinSize(geometry.Size{})
	lv.SetMaxSize(geometry.Size{})
	model.Remove(1)
	if got := lv.Measure(layout.Unbounded()).Size; got != (geometry.Size{Width: 120, Height: 20}) {
		t.Fatal("删除最宽项没有更新自然期望尺寸", got)
	}
	if lv.ContentSize().Width != 800 {
		t.Fatal("删除最宽项丢失已分配视口下限")
	}
	model.SetItems(nil)
	if lv.Measure(layout.Unbounded()).Size != (geometry.Size{}) || lv.ContentSize() != (geometry.Size{}) {
		t.Fatal("清空模型未清理自然尺寸和范围")
	}
}

func TestListViewNaturalWidthInvalidatesWithinViewport(t *testing.T) {
	setTestApplication(t, nil)
	lv := NewListView()
	model := NewSliceListModel(make([]int, 100))
	d := newMockListDelegate(nil)
	d.widths = make(map[int]float32)
	for i := range 100 {
		d.widths[i] = 100
	}
	d.widths[5], d.widths[10] = 200, 500
	lv.SetModel(model)
	lv.SetDelegate(d)
	scroll := NewScrollView()
	scroll.SetChild(lv)
	win := testWindowWithSurface(&window{surfaceBase: surfaceBase{rootBase: rootBase{width: 300, height: 20}}})
	win.SetWidget(scroll)
	t.Cleanup(win.Destroy)
	settle := func() {
		t.Helper()
		for range 8 {
			win.updateStateStyles()
			win.layoutFrame(scroll)
			if !win.layoutDirty && len(win.stateStyles) == 0 {
				return
			}
		}
		t.Fatal("列表布局未收敛")
	}
	settle()
	before := lv.ContentSize()
	scroll.SetScrollY(50)
	if lv.ContentSize() != before || !win.layoutDirty || lv.Measure(layout.Unbounded()).Width != 200 {
		t.Fatal("范围不变时自然宽度增长未正确失效", before, lv.ContentSize(), win.layoutDirty)
	}
	settle()
	scroll.SetScrollY(60)
	if win.layoutDirty {
		t.Fatal("自然尺寸与范围都不变的行更替失效了根布局")
	}
	scroll.SetScrollY(100)
	if !win.layoutDirty {
		t.Fatal("宽项进入后没有保留滚动范围变化通知")
	}
	settle()
	if scroll.Snapshot().MaxScrollX <= 0 {
		t.Fatal("横向范围没有更新")
	}
	model.Remove(10)
	d.widths[10] = 100
	settle()
	if scroll.Snapshot().MaxScrollX != 0 || lv.Measure(layout.Unbounded()).Width != 200 {
		t.Fatal("删除最宽项破坏范围或离屏自然宽度缓存")
	}
}

func TestListViewNaturalWidthTracksCachedMeasurements(t *testing.T) {
	lv := NewListView()
	model := NewSliceListModel(make([]int, 8))
	d := newMockListDelegate(nil)
	d.widths = map[int]float32{0: 500, 1: 500, 2: 400, 3: 300, 4: 120, 5: 120, 6: 120, 7: 120}
	lv.SetModel(model)
	lv.SetDelegate(d)
	t.Cleanup(func() { lv.SetModel(nil) })
	check := func(want float32) {
		t.Helper()
		// 独立扫描作为缓存摘要的参考，不依赖生产代码的更新路径。
		var widest float32
		for _, width := range lv.widths {
			widest = max(widest, width)
		}
		if lv.naturalWidthDirty || lv.naturalWidth != widest || widest != want {
			t.Fatalf("自然宽度摘要=%g，缓存最大值=%g，预期=%g，待重建=%t", lv.naturalWidth, widest, want, lv.naturalWidthDirty)
		}
		if got := lv.Measure(layout.Unbounded()).Width; got != want {
			t.Fatalf("自然宽度测量=%g，预期=%g", got, want)
		}
		if got := lv.ContentSize().Width; got != max(want, lv.viewport.Width) {
			t.Fatal("滚动范围未应用视口下限", got)
		}
	}
	lv.LayoutVisible(geometry.Size{Width: 800, Height: 80}, geometry.Point{})
	check(500)
	viewport := geometry.Size{Width: 800, Height: 20}
	lv.LayoutVisible(viewport, geometry.Point{})
	setups := d.setups
	d.widths[0], d.widths[1] = 450, 450
	lv.Refresh()
	lv.LayoutVisible(viewport, geometry.Point{})
	check(450) // 同一批中多个并列最大值收缩，视口仍主导滚动宽度。
	d.widths[0] = 300
	lv.Refresh()
	lv.LayoutVisible(viewport, geometry.Point{})
	check(450) // 另一并列最大值没有收缩。
	lv.items[1].SetVisible(false)
	lv.LayoutVisible(viewport, geometry.Point{})
	check(400) // 隐藏最大项按零宽计入，保留其他缓存行。
	if lv.ContentSize().Height != 70 {
		t.Fatal("隐藏项的高度更新被宽度摘要干扰", lv.ContentSize())
	}
	d.widths[2] = 250
	lv.Refresh()
	lv.LayoutVisible(viewport, geometry.Point{})
	check(300)
	if d.setups != setups || len(lv.items) != 3 || len(lv.widths) != 8 {
		t.Fatal("重建宽度摘要重新实现了离屏行", d.setups, len(lv.items), len(lv.widths))
	}
	lv.items[1].SetVisible(true)
	d.widths[1] = 600
	lv.Refresh()
	lv.LayoutVisible(viewport, geometry.Point{})
	check(600)
	model.Remove(1)
	check(300)
	model.Insert(0, 42)
	check(300) // 插入只重映射已知宽度，不测量新行。
	model.SetItems([]int{0, 1})
	if lv.naturalWidth != 0 || len(lv.widths) != 0 || lv.Measure(layout.Unbounded()).Width != 0 {
		t.Fatal("粗粒度重载未清理自然宽度摘要")
	}
	lv.LayoutVisible(viewport, geometry.Point{})
	check(600)
	lv.SetDelegate(newMockListDelegate(nil))
	if lv.naturalWidth != 0 || lv.naturalWidthDirty {
		t.Fatal("替换Delegate未清理自然宽度摘要")
	}
}

func BenchmarkListViewContentSize(b *testing.B) {
	for _, count := range []int{1000, 10000, 1000000} {
		b.Run(fmt.Sprintf("items=%d", count), func(b *testing.B) {
			lv := NewListView()
			lv.SetModel(NewSliceListModel(make([]int, count)))
			lv.SetDelegate(newMockListDelegate(nil))
			lv.LayoutVisible(geometry.Size{Width: 100, Height: 30}, geometry.Point{})
			b.Cleanup(func() { lv.SetModel(nil) })
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				listContentSizeBenchmark = lv.ContentSize()
			}
		})
	}
}

func BenchmarkListViewWidthHistory(b *testing.B) {
	for _, count := range []int{1000, 100000} {
		for _, operation := range []string{"Measure", "ContentSize", "ViewportResize", "Unchanged", "Growth", "MaxShrinkCycle"} {
			b.Run(fmt.Sprintf("cached=%d/%s", count, operation), func(b *testing.B) {
				model := NewSliceListModel(make([]int, count))
				lv := NewListView()
				d := newMockListDelegate(nil)
				d.widths = make(map[int]float32)
				for i := range 32 {
					d.widths[i] = 128
				}
				lv.SetModel(model)
				lv.SetDelegate(d)
				viewport := geometry.Size{Width: 100, Height: 320}
				lv.LayoutVisible(viewport, geometry.Point{})
				// 模拟已滚动过大量行留下的宽度缓存；不创建离屏Widget。
				for i := range count {
					lv.widths[i] = 128
				}
				// 走模型增量路径建立摘要，兼容修复前实现的对照运行。
				model.Append(0)
				lv.LayoutVisible(viewport, geometry.Point{})
				b.Cleanup(func() { lv.SetModel(nil) })
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					switch operation {
					case "Measure":
						listContentSizeBenchmark = lv.Measure(layout.Unbounded()).Size
					case "ContentSize":
						listContentSizeBenchmark = lv.ContentSize()
					case "ViewportResize":
						viewport.Width = 100 + float32(i%2)
						lv.LayoutVisible(viewport, geometry.Point{})
					default:
						width := float32(128)
						if operation == "Growth" {
							width += float32(i)
						} else if operation == "MaxShrinkCycle" {
							width = 256 + 256*float32(i%2)
						}
						for index := range 32 {
							d.widths[index] = width
						}
						lv.Refresh()
						lv.LayoutVisible(viewport, geometry.Point{})
					}
					d.binds, d.unbinds = d.binds[:0], d.unbinds[:0]
				}
			})
		}
	}
}

func TestListViewMeasuredHeightAccounting(t *testing.T) {
	model := NewSliceListModel(make([]int, 100))
	lv := NewListView()
	d := newMockListDelegate(map[int]float32{0: 10.25, 1: 20.5})
	lv.SetModel(model)
	lv.SetDelegate(d)
	t.Cleanup(func() { lv.SetModel(nil) })
	viewport := geometry.Size{Width: 100, Height: 30}
	lv.LayoutVisible(viewport, geometry.Point{})
	if got := lv.ContentSize().Height; got != 1537.5 {
		t.Fatal("首屏高度应包含98个估计行及两个实测行", got)
	}
	check := func() {
		t.Helper()
		var sum float64
		for _, height := range lv.heights {
			sum += float64(height)
		}
		if lv.heightSum != sum {
			t.Fatalf("增量总和=%g，独立遍历=%g", lv.heightSum, sum)
		}
		var total float64
		for i := range model.ItemsCount() {
			total += float64(lv.heightAt(i))
		}
		if got := lv.ContentSize().Height; float64(got) < total || float64(math.Nextafter32(got, float32(math.Inf(-1)))) >= total {
			t.Fatalf("范围=%g未以最小可表示值覆盖逐行独立计算%g", got, total)
		}
	}
	check()
	row := lv.items[0].(*mockListWidget)
	row.height = 30.75
	row.RequestLayout()
	lv.LayoutVisible(viewport, geometry.Point{})
	if got := lv.ContentSize().Height; got != 2562.5 {
		t.Fatal("替换实测行高后未更新总和与平均值", got)
	}
	check()
	model.Insert(0, 1)
	if got := lv.ContentSize().Height; got != 2588.125 {
		t.Fatal("插入未测量行后范围错误", got)
	}
	check()
	model.Remove(1)
	if got := lv.ContentSize().Height; got != 2557.375 {
		t.Fatal("删除实测行后仍保留其高度", got)
	}
	check()
	for _, width := range []float32{80, 120, 80} {
		lv.LayoutVisible(geometry.Size{Width: width, Height: 30}, geometry.Point{})
		check()
	}
	for i := range 100 {
		lv.LayoutVisible(viewport, geometry.Point{Y: float32(i * 5)})
		check()
	}
	model.SetItems(nil)
	if lv.heightSum != 0 || len(lv.heights) != 0 || lv.ContentSize() != (geometry.Size{}) {
		t.Fatal("重置模型没有清理统计")
	}
}

func TestListViewFractionalPrefixContainsLastRow(t *testing.T) {
	const count = 10000
	height := float32(.1)
	heights := make(map[int]float32, count)
	for i := range count {
		heights[i] = height
	}
	lv := NewListView()
	lv.SetModel(NewSliceListModel(make([]int, count)))
	lv.SetDelegate(newMockListDelegate(heights))
	t.Cleanup(func() { lv.SetModel(nil) })
	scroll := NewScrollView()
	scroll.SetDirection(ScrollVertical)
	scroll.SetChild(lv)
	viewport := geometry.Rect(0, 0, 100, 10)
	scroll.Arrange(viewport)
	total := float64(height) * count
	extent := lv.ContentSize().Height
	if float64(extent) < total || float64(math.Nextafter32(extent, float32(math.Inf(-1)))) >= total {
		t.Fatal("内容范围未以最小可表示值覆盖独立总高度", extent, total)
	}
	scroll.SetScrollY(scroll.Snapshot().MaxScrollY)
	last := lv.items[count-1]
	if last == nil || last.Rect().Y < 0 || last.Rect().Y+last.Rect().Height > viewport.Height {
		t.Fatal("小数行高累计后末行不完整", lv.VisibleIndexes())
	}
	lv.Reveal(count - 1)
	for range 10 {
		scroll.Arrange(viewport)
		if !lv.revealPending {
			break
		}
	}
	if lv.revealPending {
		t.Fatal("已完整可见的末行Reveal没有完成")
	}
}

func TestListViewRevealExactViewportAfterFractionalPrefix(t *testing.T) {
	lv := NewListView()
	lv.SetModel(NewSliceListModel(make([]int, 4)))
	lv.SetDelegate(newMockListDelegate(map[int]float32{0: .1, 1: .2, 2: 100, 3: 100}))
	t.Cleanup(func() { lv.SetModel(nil) })
	scroll := NewScrollView()
	scroll.SetChild(lv)
	viewport := geometry.Rect(0, 0, 200, 100)
	scroll.Arrange(viewport)
	completed := 0
	lv.ConnectRevealed(func(index int) {
		if index != 2 {
			t.Fatal("错误的Reveal目标", index)
		}
		completed++
	})
	lv.Reveal(2)
	for range 20 {
		scroll.Arrange(viewport)
		if !lv.revealPending {
			break
		}
	}
	if completed != 1 || lv.revealPending {
		t.Fatal("等高行的小数前缀不能精确表示时Reveal未完成", completed, scroll.ScrollY())
	}
	row := lv.items[2]
	spacing := math.Nextafter32(scroll.ScrollY(), float32(math.Inf(1))) - scroll.ScrollY()
	if row == nil || row.Rect().Y < 0 || row.Rect().Y > spacing {
		t.Fatal("等高行未到达可表示的前缘", row)
	}
}

// 变高行的大跨度Reveal完成后，悬停／焦点只能更新状态，不能重估整份文档。
// 使用真实DispatchEvent与样式／布局／绘制遍历，不创建原生窗口。
func TestListViewRevealEndSurvivesPointerAndFocus(t *testing.T) {
	setTestApplication(t, nil)
	lv := NewListView()
	lv.SetFocusable(true)
	lv.SetModel(NewSliceListModel(make([]int, 10000)))
	d := newMockListDelegate(make(map[int]float32))
	d.widths = make(map[int]float32)
	for i := 0; i < 10000; i++ {
		d.heights[i], d.widths[i] = 55, 1100
		if i%7 == 0 {
			d.heights[i] = 124
		}
	}
	lv.SetDelegate(d)
	sv := NewScrollView()
	sv.SetChild(lv)
	win := testWindowWithSurface(&window{surfaceBase: surfaceBase{rootBase: rootBase{width: 320, height: 500}}})
	win.SetWidget(sv)
	defer win.Destroy()
	settle := func() {
		t.Helper()
		for range 20 {
			win.updateStateStyles()
			win.layoutFrame(sv)
			paintStyleTestWidget(sv)
			if !win.layoutDirty && len(win.stateStyles) == 0 {
				return
			}
		}
		t.Fatal("列表布局没有收敛")
	}
	settle()
	completed := 0
	lv.ConnectRevealed(func(index int) {
		if index != 9999 {
			t.Fatalf("Reveal完成目标错误：%d", index)
		}
		completed++
	})
	lv.Reveal(9999)
	settle()
	last := lv.items[9999]
	if completed != 1 || last == nil || last.Rect().Y < 0 || last.Rect().Y+last.Rect().Height > lv.viewport.Height {
		t.Fatalf("末行未完整到达视口：completed=%d visible=%v", completed, lv.VisibleIndexes())
	}
	before, extent, rect := sv.Snapshot(), lv.ContentSize(), last.Rect()
	indexes := lv.VisibleIndexes()
	measured, setups, binds := len(lv.heights), d.setups, len(d.binds)
	if measured <= len(indexes) || lv.heights[0] != 124 {
		t.Fatal("回归场景必须保留首屏的离屏行高")
	}
	point := last.Snapshot().Bounds.Pos.Add(geometry.Point{X: 10, Y: 5})
	for _, event := range []events.Event{
		events.PointerEvent{EventType: events.PointerMove, Position: point},
		events.PointerEvent{EventType: events.PointerDown, Position: point, Button: events.PointerButtonLeft, Buttons: events.PointerButtonLeftDown},
		events.PointerEvent{EventType: events.PointerUp, Position: point, Button: events.PointerButtonLeft},
		events.PointerEvent{EventType: events.PointerLeave, Position: point},
		events.KeyEvent{EventType: events.KeyDown, Key: events.KeyTab},
	} {
		if err := win.DispatchEvent(event); err != nil {
			t.Fatal(err)
		}
		settle()
		// 滚动条消费端使用SetScrollY；这里单独验证已在末尾时的重复设置。
		sv.SetScrollY(sv.Snapshot().MaxScrollY)
		settle()
		if lv.ContentSize() != extent || len(lv.heights) != measured || lv.heights[0] != 124 ||
			sv.ScrollY() != before.ScrollY || sv.Snapshot().MaxScrollY != before.MaxScrollY ||
			lv.items[9999] != last || last.Rect() != rect || !slices.Equal(lv.VisibleIndexes(), indexes) ||
			d.setups != setups || len(d.binds) != binds || completed != 1 {
			t.Fatalf("%T使末尾回跳或丢失测量：offset=%g/%g extent=%v/%v cached=%d/%d visible=%v", event,
				sv.ScrollY(), before.ScrollY, lv.ContentSize(), extent, len(lv.heights), measured, lv.VisibleIndexes())
		}
	}
}

func TestListViewDirectLayoutConsumesStyleBeforeRows(t *testing.T) {
	setTestApplication(t, nil)
	lv := NewListView()
	lv.SetModel(NewSliceListModel(make([]int, 100)))
	lv.SetDelegate(newMockListDelegate(nil))
	defer lv.SetModel(nil)
	// TableView等组合控件可以直接调用LayoutVisible，不经过ScrollView对ListView的Measure。
	lv.LayoutVisible(geometry.Size{Width: 100, Height: 30}, geometry.Point{})
	if !lv.styleValid {
		t.Fatal("直接布局未先消费样式通知，绘制阶段仍可能使测量失效")
	}
	before, count := lv.ContentSize(), len(lv.heights)
	paintStyleTestWidget(lv)
	if lv.ContentSize() != before || len(lv.heights) != count {
		t.Fatal("绘制阶段改变了刚完成的列表测量")
	}
}

func TestListViewRecyclingInvalidatesOnlyChangedExtents(t *testing.T) {
	for _, mode := range []string{"unchanged", "bin", "width", "callback", "unmount"} {
		t.Run(mode, func(t *testing.T) {
			setTestApplication(t, nil)
			lv := NewListView()
			lv.SetModel(NewSliceListModel(make([]int, 100)))
			d := &changingListDelegate{mockListDelegate: newMockListDelegate(nil)}
			// “unchanged”同时保持自然期望宽度和滚动范围不变。
			d.widths = map[int]float32{0: 100, 1: 100, 5: 100}
			if mode == "width" {
				d.widths[5] = 500
			}
			lv.SetDelegate(d)
			sv := NewScrollView()
			sv.SetChild(lv)
			win := testWindowWithSurface(&window{surfaceBase: surfaceBase{rootBase: rootBase{width: 150, height: 30}}})
			win.SetWidget(sv)
			t.Cleanup(win.Destroy)
			settle := func() {
				t.Helper()
				for range 10 {
					win.updateStateStyles()
					win.layoutFrame(sv)
					if !win.layoutDirty && len(win.stateStyles) == 0 {
						return
					}
				}
				t.Fatal("初始布局未收敛")
			}
			settle()
			// 模拟声明式Unbind释放行内子树，保留实际挂载／卸载顺序。
			old := lv.items[0]
			inner := new(WidgetBase)
			bin := NewButton()
			bin.SetChild(inner)
			old.base().AddChild(old, bin)
			settle()
			if mode == "unmount" {
				old.ConnectUnmount(lv.RequestLayout)
			}
			d.unbind = func() {
				if mode == "bin" {
					bin.SetChild(nil)
				} else {
					old.base().RemoveChild(bin)
				}
				if mode == "callback" {
					lv.RequestLayout()
				}
			}
			sv.SetScrollY(50)
			if lv.items[5] == nil {
				t.Fatal("滚动未实现目标行")
			}
			if want := mode != "unchanged" && mode != "bin"; win.layoutDirty != want {
				t.Fatalf("范围／外部请求=%s，根布局失效=%t，期望%t", mode, win.layoutDirty, want)
			}
			if old.base().recyclingChildren {
				t.Fatal("Unbind后仍保留行内树变更作用域")
			}
			info := lv.Snapshot()
			if info.Role != RoleList || info.ItemCount != 100 || info.VisibleStart != 5 || len(info.Children) == 0 || info.Children[0].Role != RoleListItem || info.Children[0].Bounds.Y != 0 {
				t.Fatal("虚拟行更替破坏了语义范围、角色或坐标", info)
			}
			if mode == "unchanged" || mode == "bin" {
				// 回滚会插入前面的行并整理兄弟顺序，也不能失效宿主测量。
				sv.SetScrollY(0)
				if win.layoutDirty || lv.items[0] == nil {
					t.Fatal("回滚仅更换可见行却请求了根布局")
				}
			} else {
				settle()
				if mode == "width" && sv.Snapshot().MaxScrollX <= 0 {
					t.Fatal("最宽行进入后未发布横向滚动范围")
				}
			}
		})
	}
}

func TestListViewRevealEstimatedVariableAndOversizedRows(t *testing.T) {
	for _, oversized := range []bool{false, true} {
		lv := NewListView()
		lv.SetModel(NewSliceListModel(make([]int, 1000)))
		heights := map[int]float32{999: 31.5}
		if oversized {
			heights[999] = 230
		}
		d := newMockListDelegate(heights)
		lv.SetDelegate(d)
		sv := NewScrollView()
		sv.SetChild(lv)
		var completed []int
		lv.ConnectRevealed(func(index int) { completed = append(completed, index) })
		lv.Reveal(999) // valid before any allocation or measured estimate
		for i := 0; i < 20; i++ {
			sv.Measure(layout.Tight(geometry.Size{Width: 200, Height: 100}))
			sv.Arrange(geometry.Rect(0, 0, 200, 100))
			if !lv.revealPending {
				break
			}
		}
		if lv.revealPending || !slices.Contains(lv.VisibleIndexes(), 999) || d.setups > 22 {
			t.Fatalf("reveal did not converge or created all rows: pending=%v visible=%v setups=%d", lv.revealPending, lv.VisibleIndexes(), d.setups)
		}
		if oversized && lv.items[999].Rect().Y < 0 || oversized && lv.items[999].Rect().Y >= 1 {
			t.Fatalf("oversized leading edge=%g", lv.items[999].Rect().Y)
		}
		sv.SetScrollY(0)
		sv.Arrange(sv.Rect())
		if sv.ScrollY() != 0 {
			t.Fatal("completed request stole user scroll")
		}
		if !slices.Equal(completed, []int{999}) {
			t.Fatalf("completion must be reported once, not on ordinary scrolling: %v", completed)
		}
		lv.Reveal(4)
		lv.Reveal(-1)
		if lv.revealIndex != 4 {
			t.Fatal("invalid request replaced valid target")
		}
		lv.SetModel(NewSliceListModel([]int{0}))
		if lv.revealPending {
			t.Fatal("model replacement retained old target")
		}
		if !slices.Equal(completed, []int{999}) {
			t.Fatal("cancelled reveal emitted completion")
		}
	}
}
func TestListViewDelegateReplacementUsesOldBindings(t *testing.T) {
	lv := NewListView()
	lv.SetModel(NewSliceListModel([]int{0, 1, 2}))
	old, next := newMockListDelegate(nil), newMockListDelegate(nil)
	lv.SetDelegate(old)
	lv.LayoutVisible(geometry.Size{Width: 100, Height: 30}, geometry.Point{})
	lv.SetDelegate(next)
	if len(old.unbinds) != 3 || len(next.unbinds) != 0 {
		t.Fatal("wrong delegate unbound old widgets")
	}
	lv.LayoutVisible(geometry.Size{Width: 100, Height: 30}, geometry.Point{})
	if next.setups != 3 {
		t.Fatal("new delegate reused incompatible shells")
	}
}

type listInstallModel struct {
	*SliceListModel[int]
	connections, deliveries int
}

func (m *listInstallModel) ConnectItems(fn func()) signal.Handle {
	m.connections++
	return m.SliceListModel.ConnectItems(func() { m.deliveries++; fn() })
}

func (m *listInstallModel) ConnectItemsChanged(fn func(ListChange)) signal.Handle {
	m.connections++
	return m.SliceListModel.ConnectItemsChanged(func(change ListChange) { m.deliveries++; fn(change) })
}

// 显式重新设置同一模型必须重连、解绑，但只有一个有效订阅。
func TestListViewExplicitReinstallation(t *testing.T) {
	m := &listInstallModel{SliceListModel: NewSliceListModel([]int{1, 2, 3})}
	lv := NewListView()
	d := newMockListDelegate(nil)
	lv.SetDelegate(d)
	lv.SetModel(m)
	lv.LayoutVisible(geometry.Size{Width: 100, Height: 30}, geometry.Point{})
	lv.SetModel(m)
	if m.connections != 2 || len(d.unbinds) != 3 {
		t.Fatalf("same model was not reinstalled: connections=%d unbinds=%d", m.connections, len(d.unbinds))
	}
	m.Set(0, 4)
	if m.deliveries != 1 {
		t.Fatal("old model subscription leaked")
	}
	lv.LayoutVisible(geometry.Size{Width: 100, Height: 30}, geometry.Point{})
	before := d.setups
	lv.SetDelegate(d)
	if len(d.unbinds) != 6 || len(lv.pool) != 0 {
		t.Fatal("same delegate retained old bindings or shells")
	}
	lv.LayoutVisible(geometry.Size{Width: 100, Height: 30}, geometry.Point{})
	if d.setups != before+3 {
		t.Fatal("explicit delegate installation reused the old pool")
	}
	lv.SetModel(nil)
	m.Set(0, 5)
	if m.deliveries != 1 || lv.ItemsCount() != 0 {
		t.Fatal("nil model did not disconnect")
	}
}

type listValueModel struct {
	*listInstallModel
	payload any
}
type listValueDelegate struct {
	*mockListDelegate
	payload any
}

func TestListViewInstallsInterfaceValuesWithoutComparing(t *testing.T) {
	for _, payload := range []any{[]int{1}, map[string]int{"x": 1}, func() {}} {
		m := listValueModel{&listInstallModel{SliceListModel: NewSliceListModel([]int{1})}, payload}
		d := listValueDelegate{newMockListDelegate(nil), payload}
		lv := NewListView()
		lv.SetModel(m)
		lv.SetDelegate(d)
		lv.LayoutVisible(geometry.Size{Width: 100, Height: 10}, geometry.Point{})
		lv.SetModel(m)
		lv.SetDelegate(d)
		if m.connections != 2 || len(d.unbinds) != 1 {
			t.Fatal("value reinstallation was skipped")
		}
		lv.SetModel(nil)
	}
}

// mockListWidget is a widget whose measured height is set explicitly
// (standing in for a real content widget; the delegate sets it during Bind).
type mockListWidget struct {
	WidgetBase
	height float32
	width  float32
}

func (m *mockListWidget) Measure(c layout.Constraint) layout.Measurement {
	return layout.Measured(geometry.Size{Width: max(c.Min.Width, m.width), Height: m.height})
}

func (m *mockListWidget) Arrange(rect geometry.Rectangle) {
	m.WidgetBase.Arrange(rect)
}

// mockListDelegate records Setup/Bind/Unbind calls and serves per-index
// heights (the height is applied to the widget during Bind, so ListView's
// post-Bind measurement observes it).
type mockListDelegate struct {
	setups   int
	binds    []int
	unbinds  []int
	heights  map[int]float32
	widths   map[int]float32
	lastBind map[int]Widget
}

func newMockListDelegate(heights map[int]float32) *mockListDelegate {
	return &mockListDelegate{heights: heights, lastBind: make(map[int]Widget)}
}

func (d *mockListDelegate) Setup() Widget {
	d.setups++
	return &mockListWidget{height: 10} // shell default height
}

func (d *mockListDelegate) Bind(index int, w Widget) {
	d.binds = append(d.binds, index)
	d.lastBind[index] = w
	if h, ok := d.heights[index]; ok {
		w.(*mockListWidget).height = h
	}
	if width, ok := d.widths[index]; ok {
		w.(*mockListWidget).width = width
	}
}

func (d *mockListDelegate) Unbind(index int, w Widget) {
	d.unbinds = append(d.unbinds, index)
}

func TestListViewMeasurementInvalidation(t *testing.T) {
	t.Run("offscreen measurements remain estimates until rebound", func(t *testing.T) {
		lv := NewListView()
		d := newMockListDelegate(map[int]float32{})
		d.widths = make(map[int]float32)
		for i := 0; i < 100; i++ {
			d.heights[i] = 10
			d.widths[i] = 100
		}
		d.widths[0] = 500
		lv.SetModel(NewSliceListModel(make([]int, 100)))
		lv.SetDelegate(d)
		defer lv.SetModel(nil)
		viewport := geometry.Size{Width: 100, Height: 20}
		lv.LayoutVisible(viewport, geometry.Point{})
		lv.LayoutVisible(viewport, geometry.Point{Y: 100})
		d.widths[0], d.heights[0] = 700, 30
		lv.Refresh()
		lv.LayoutVisible(viewport, geometry.Point{Y: 100})
		if lv.ContentSize().Width != 500 || lv.heights[0] != 10 {
			t.Fatal("refresh discarded offscreen estimates and changed the scroll range")
		}
		lv.LayoutVisible(viewport, geometry.Point{})
		if lv.ContentSize().Width != 700 || lv.heights[0] != 30 {
			t.Fatal("rebound row treated historical dimensions as exact")
		}
	})
	t.Run("local layout and refresh preserve estimated extents", func(t *testing.T) {
		lv := NewListView()
		d := newMockListDelegate(map[int]float32{0: 10, 1: 20})
		lv.SetModel(NewSliceListModel(make([]int, 100)))
		lv.SetDelegate(d)
		viewport := geometry.Size{Width: 100, Height: 30}
		lv.LayoutVisible(viewport, geometry.Point{})
		row := d.lastBind[0].(*mockListWidget)
		row.height = 30
		row.RequestLayout()
		lv.LayoutVisible(viewport, geometry.Point{})
		if lv.heights[0] != 30 {
			t.Fatal("row RequestLayout was hidden by the index cache")
		}
		d.heights[0] = 50
		before := lv.ContentSize()
		lv.Refresh()
		if lv.ContentSize() != before {
			t.Fatal("Refresh discarded the estimated scroll extent")
		}
		lv.LayoutVisible(viewport, geometry.Point{})
		if lv.heights[0] != 50 {
			t.Fatal("Refresh did not rebind and remeasure visible rows")
		}
		lv.SetModel(nil)
	})
	t.Run("width invalidation repairs the locator prefix", func(t *testing.T) {
		lv := NewListView()
		lv.SetModel(NewSliceListModel(make([]int, 100)))
		lv.SetDelegate(newMockListDelegate(map[int]float32{1: 40}))
		lv.LayoutVisible(geometry.Size{Width: 100, Height: 80}, geometry.Point{})
		lv.LayoutVisible(geometry.Size{Width: 100, Height: 20}, geometry.Point{Y: 50})
		// Resizing invalidates offscreen measurements. The old prefix (10+40)
		// must not survive while heightAt now uses the original 10 DIP seed.
		lv.LayoutVisible(geometry.Size{Width: 80, Height: 20}, geometry.Point{Y: 50})
		visible := lv.VisibleIndexes()
		if len(visible) == 0 || visible[0] != 5 || lv.items[5].Rect().Y != 0 {
			t.Fatalf("stale locator after resize: visible=%v; want row 5 at y=0", visible)
		}
		lv.SetModel(nil)
	})
}

// --- ListView: layout & virtualization ---

func TestListViewVisibleRange(t *testing.T) {
	lv := NewListView()
	lv.SetModel(NewSliceListModel(make([]int, 100)))
	lv.SetDelegate(newMockListDelegate(nil))

	// All items measure 10 (delegate default) → waterfall layout.
	lv.LayoutVisible(geometry.Size{Width: 100, Height: 100}, geometry.Point{})
	got := lv.VisibleIndexes()
	if len(got) != 10 || got[0] != 0 || got[9] != 9 {
		t.Fatalf("visible at offset 0 should be [0..9], got %v", got)
	}

	lv.LayoutVisible(geometry.Size{Width: 100, Height: 100}, geometry.Point{Y: 50})
	got = lv.VisibleIndexes()
	if len(got) != 10 || got[0] != 5 || got[9] != 14 {
		t.Fatalf("visible at offset 50 should be [5..14], got %v", got)
	}

	// Offset at the content end (total 1000, max offset 900): last page.
	lv.LayoutVisible(geometry.Size{Width: 100, Height: 100}, geometry.Point{Y: 900})
	got = lv.VisibleIndexes()
	if len(got) != 10 || got[0] != 90 || got[9] != 99 {
		t.Fatalf("visible at offset 900 should be [90..99], got %v", got)
	}
}

func TestListViewVariableHeights(t *testing.T) {
	// Every other item is twice as tall.
	heights := make(map[int]float32)
	for i := 0; i < 10; i++ {
		heights[i] = 10
		if i%2 == 1 {
			heights[i] = 20
		}
	}
	lv := NewListView()
	lv.SetModel(NewSliceListModel(make([]int, 10)))
	lv.SetDelegate(newMockListDelegate(heights))

	// Heights: 10,20,10,20,... Cumulative: 10,30,40,60,70,90,100,120,130,150
	lv.LayoutVisible(geometry.Size{Width: 100, Height: 60}, geometry.Point{})
	got := lv.VisibleIndexes()
	// Viewport [0,60): item3 spans [40,60) and is visible; item4 starts at 60.
	if len(got) != 4 || got[0] != 0 || got[3] != 3 {
		t.Fatalf("visible should be [0..3], got %v", got)
	}

	// Scroll to y=60: item 4 starts at 60 → first=4, visible 4..7 (60..120)
	lv.LayoutVisible(geometry.Size{Width: 100, Height: 60}, geometry.Point{Y: 60})
	got = lv.VisibleIndexes()
	if len(got) != 4 || got[0] != 4 || got[3] != 7 {
		t.Fatalf("visible at 60 should be [4..7], got %v", got)
	}

	// ContentSize reflects exact heights once measured.
	if h := lv.ContentSize().Height; h != 150 {
		t.Fatalf("content height should be 150, got %v", h)
	}
}

func TestListViewItemReuse(t *testing.T) {
	lv := NewListView()
	lv.SetModel(NewSliceListModel(make([]int, 100)))
	d := newMockListDelegate(nil)
	lv.SetDelegate(d)

	lv.LayoutVisible(geometry.Size{Width: 100, Height: 100}, geometry.Point{})
	if d.setups != 10 {
		t.Fatalf("first layout should create 10 items, got %d", d.setups)
	}
	firstBinds := len(d.binds)

	// Scroll down one row (10px): item 0 scrolls out, item 10 comes in.
	lv.LayoutVisible(geometry.Size{Width: 100, Height: 100}, geometry.Point{Y: 10})
	if len(d.binds)-firstBinds != 1 {
		t.Fatalf("scroll down should bind 1 new item, got %d", len(d.binds)-firstBinds)
	}
	if len(d.unbinds) != 1 || d.unbinds[0] != 0 {
		t.Fatalf("scrolled-out item 0 should be unbound, got %v", d.unbinds)
	}
	if d.setups != 10 {
		t.Fatalf("scroll down should reuse the outgoing shell, setups=%d", d.setups)
	}

	// On the reverse scroll the incoming row precedes the outgoing row, so
	// one spare shell is created; further scrolling can reuse that spare.
	bindsBefore := len(d.binds)
	lv.LayoutVisible(geometry.Size{Width: 100, Height: 100}, geometry.Point{})
	if len(d.binds)-bindsBefore != 1 || d.setups != 11 {
		t.Fatalf("scroll back should re-bind cached item, binds=%d setups=%d", len(d.binds)-bindsBefore, d.setups)
	}
}

// 追加项不解绑原行；插入/删除只平移保留行，不让焦点或声明子树离开原记录。
func TestListViewIncrementalChangesPreserveRows(t *testing.T) {
	model := NewSliceListModel([]int{1, 2, 3})
	lv := NewListView()
	d := newMockListDelegate(nil)
	lv.SetModel(model)
	lv.SetDelegate(d)
	defer lv.SetModel(nil)
	viewport := geometry.Size{Width: 100, Height: 100}
	lv.LayoutVisible(viewport, geometry.Point{})
	a, b, c := lv.items[0], lv.items[1], lv.items[2]
	model.Append(4)
	if lv.items[0] != a || lv.items[1] != b || lv.items[2] != c || len(d.unbinds) != 0 {
		t.Fatal("追加行解绑了原有可见行")
	}
	lv.LayoutVisible(viewport, geometry.Point{})
	model.Insert(1, 9)
	if lv.items[0] != a || lv.items[2] != b || lv.items[3] != c || len(d.unbinds) != 0 {
		t.Fatal("插入行没有平移保留项")
	}
	lv.LayoutVisible(viewport, geometry.Point{})
	model.Remove(1)
	if lv.items[0] != a || lv.items[1] != b || lv.items[2] != c || !slices.Equal(d.unbinds, []int{1}) {
		t.Fatal("删除新增行影响了其他记录", d.unbinds)
	}
	lv.LayoutVisible(viewport, geometry.Point{})
	if got := lv.Snapshot(); len(got.Children) != 4 || d.setups != 5 {
		t.Fatal("增量更新后的子树或回收数量错误", len(got.Children), d.setups)
	}
}

func TestSliceListModelChangeRanges(t *testing.T) {
	m := NewSliceListModel([]int{1, 2})
	var changes []ListChange
	legacy := 0
	m.ConnectItems(func() { legacy++ })
	h := m.ConnectItemsChanged(func(change ListChange) { changes = append(changes, change) })
	m.Append(3)
	m.Insert(1, 4)
	m.Remove(0)
	m.Set(0, 5)
	m.Modify(func(items []int) []int { return items })
	m.SetItems([]int{6})
	want := []ListChange{{Position: 2, Added: 1}, {Position: 1, Added: 1}, {Removed: 1},
		{Removed: 1, Added: 1}, {Reset: true}, {Reset: true}}
	if legacy != len(want) || !slices.Equal(changes, want) {
		t.Fatal("旧订阅或精确通知范围错误", legacy, changes)
	}
	h.Disconnect()
	m.Append(7)
	if legacy != 7 || len(changes) != 6 {
		t.Fatal("精确订阅断开影响旧订阅，或泄漏连接")
	}
	// 先连接的监听者同步修改模型，后连接者不能继续收到旧区间。
	nested := NewSliceListModel([]int{1})
	mutated := false
	nested.ConnectItems(func() {
		if !mutated {
			mutated = true
			nested.SetItems([]int{8, 9})
		}
	})
	changes = nil
	nested.ConnectItemsChanged(func(change ListChange) { changes = append(changes, change) })
	nested.Append(2)
	if !slices.Equal(changes, []ListChange{{Reset: true}, {Reset: true}}) {
		t.Fatal("重入后向观察者交付了过期区间", changes)
	}
}

func TestListViewIncrementalMeasurementsAndReveal(t *testing.T) {
	m := NewSliceListModel(make([]int, 10))
	lv := NewListView()
	d := newMockListDelegate(map[int]float32{0: 10, 1: 20})
	d.widths = map[int]float32{1: 500}
	lv.SetModel(m)
	lv.SetDelegate(d)
	defer lv.SetModel(nil)
	lv.LayoutVisible(geometry.Size{Width: 100, Height: 30}, geometry.Point{})
	row := lv.items[1]
	lv.Reveal(8)
	m.Insert(0, 1)
	if lv.items[2] != row || lv.heights[2] != 20 || lv.widths[2] != 500 || lv.revealIndex != 9 || !lv.revealPending {
		t.Fatal("索引平移丢失行、尺寸缓存或Reveal目标")
	}
	m.Remove(0)
	if lv.items[1] != row || lv.heights[1] != 20 || lv.revealIndex != 8 {
		t.Fatal("删除前置项没有恢复保留索引")
	}
	m.Remove(8)
	if lv.revealPending {
		t.Fatal("已删除的Reveal目标被转移到另一条记录")
	}
	m.Remove(1)
	if lv.ContentSize().Width != 100 {
		t.Fatal("删除最宽项后仍保留错误的横向范围", lv.ContentSize())
	}
	// 错误或过期范围必须重载，不保留错误身份，也不能访问越界索引。
	m.changed.Emit(ListChange{Position: 99, Added: 1}, m.revision)
	if len(lv.Children()) != 0 || lv.modelCount != m.ItemsCount() {
		t.Fatal("无法应用的范围未安全重载")
	}
}

type changingListDelegate struct {
	*mockListDelegate
	unbind func()
}

func (d *changingListDelegate) Unbind(index int, widget Widget) {
	d.mockListDelegate.Unbind(index, widget)
	if d.unbind != nil {
		fn := d.unbind
		d.unbind = nil
		fn()
	}
}

func TestListViewIncrementalUnbindReentry(t *testing.T) {
	for _, action := range []string{"reset", "model", "delegate"} {
		t.Run(action, func(t *testing.T) {
			m := NewSliceListModel([]int{1, 2, 3})
			lv := NewListView()
			d := &changingListDelegate{mockListDelegate: newMockListDelegate(nil)}
			lv.SetModel(m)
			lv.SetDelegate(d)
			defer lv.SetModel(nil)
			viewport := geometry.Size{Width: 100, Height: 100}
			lv.LayoutVisible(viewport, geometry.Point{})
			d.unbind = func() {
				switch action {
				case "reset":
					m.SetItems([]int{4, 5})
				case "model":
					lv.SetModel(NewSliceListModel([]int{6, 7}))
				case "delegate":
					lv.SetDelegate(newMockListDelegate(nil))
				}
			}
			m.Remove(0)
			lv.LayoutVisible(viewport, geometry.Point{})
			if len(lv.items) != 2 || len(lv.Children()) != 2 || lv.modelCount != 2 {
				t.Fatal("回调重入后留下旧行或错误数量", lv.VisibleIndexes(), len(lv.Children()))
			}
			for _, index := range []int{0, 1, 2} {
				count := 0
				for _, previous := range d.unbinds {
					if previous == index {
						count++
					}
				}
				if count != 1 {
					t.Fatal("旧绑定未恰好解绑一次", d.unbinds)
				}
			}
		})
	}
}

type listEditorRecord struct{ text string }
type listEditorDelegate struct {
	model *SliceListModel[*listEditorRecord]
}

func (*listEditorDelegate) Setup() Widget { return NewTextInput() }
func (d *listEditorDelegate) Bind(index int, widget Widget) {
	widget.(*TextInput).SetText(d.model.ItemAt(index).text)
}
func (*listEditorDelegate) Unbind(int, Widget) {}

// 真实输入分发和IME管理器替身；不创建原生窗口，不以重新Focus掩盖卸载。
func TestListViewIncrementalEditorComposition(t *testing.T) {
	_, win, _ := newInputFixture(t, "")
	m := NewSliceListModel([]*listEditorRecord{{}})
	lv := NewListView()
	lv.SetModel(m)
	lv.SetDelegate(&listEditorDelegate{model: m})
	win.SetWidget(lv)
	viewport := geometry.Size{Width: 200, Height: 200}
	lv.LayoutVisible(viewport, geometry.Point{})
	editor := lv.items[0].(*TextInput)
	win.SetFocusedWidget(editor)
	editor.ConnectText(func(text string) {
		m.ItemAt(0).text = text
		if m.ItemsCount() == 1 {
			m.Append(&listEditorRecord{})
		}
	})
	if err := win.CommitText("a"); err != nil {
		t.Fatal(err)
	}
	lv.LayoutVisible(viewport, geometry.Point{})
	if win.FocusedWidget() != editor || lv.items[0] != editor || m.ItemsCount() != 2 || editor.Text() != "a" {
		t.Fatal("输入新增行后丢失原编辑器或焦点")
	}
	editor.SetSelection(TextSelection{Anchor: 0, Caret: 1})
	win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodPreedit, Text: "中", Caret: 3})
	composition := editor.preedit
	m.Append(&listEditorRecord{})
	lv.LayoutVisible(viewport, geometry.Point{})
	if composition == nil || editor.preedit != composition || editor.Selection() != (TextSelection{Anchor: 0, Caret: 1}) || win.FocusedWidget() != editor {
		t.Fatal("追加其他行取消了已有预编辑或选区")
	}
	win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "文"})
	dispatchKey(t, win, events.KeyZ, textCommandModifier())
	if editor.Text() != "a" || win.FocusedWidget() != editor {
		t.Fatal("追加行丢失原编辑历史")
	}
}

func TestListViewReloadOnModelChange(t *testing.T) {
	model := NewSliceListModel(make([]int, 10))
	lv := NewListView()
	d := newMockListDelegate(nil)
	// 只公开旧通知接口，继续覆盖旧模型必须完整重载的兼容契约。
	lv.SetModel(struct{ ListModel }{model})
	lv.SetDelegate(d)

	lv.LayoutVisible(geometry.Size{Width: 100, Height: 100}, geometry.Point{})
	if d.setups != 10 {
		t.Fatalf("expected 10 setups, got %d", d.setups)
	}

	// Model mutation invalidates index bindings, not delegate-owned shells.
	model.Append(0)
	if len(d.unbinds) != 10 {
		t.Fatalf("reload should unbind all 10 items, got %v", d.unbinds)
	}
	lv.LayoutVisible(geometry.Size{Width: 100, Height: 100}, geometry.Point{})
	if d.setups != 10 || len(d.binds) != 20 {
		t.Fatalf("reload should rebind pooled shells, setups=%d binds=%d", d.setups, len(d.binds))
	}
	if got := lv.ItemsCount(); got != 11 {
		t.Fatalf("ItemsCount should follow model, got %d", got)
	}
}

func TestListViewUnbindOnScrollOut(t *testing.T) {
	lv := NewListView()
	lv.SetModel(NewSliceListModel(make([]int, 20)))
	d := newMockListDelegate(nil)
	lv.SetDelegate(d)

	lv.LayoutVisible(geometry.Size{Width: 100, Height: 100}, geometry.Point{})
	// Scroll far enough to evict everything (10px rows, viewport 100):
	// offset 100 → items 10..19, items 0..9 unbound.
	lv.LayoutVisible(geometry.Size{Width: 100, Height: 100}, geometry.Point{Y: 100})
	if len(d.unbinds) != 10 {
		t.Fatalf("expected 10 unbinds, got %v", d.unbinds)
	}
	for i := 0; i < 10; i++ {
		found := false
		for _, u := range d.unbinds {
			if u == i {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("item %d should have been unbound, got %v", i, d.unbinds)
		}
	}
}

func TestListViewEmpty(t *testing.T) {
	lv := NewListView()
	lv.SetDelegate(newMockListDelegate(nil))
	lv.LayoutVisible(geometry.Size{Width: 100, Height: 100}, geometry.Point{})
	if got := lv.VisibleIndexes(); len(got) != 0 {
		t.Fatalf("empty list should have no visible items, got %v", got)
	}

	lv.SetModel(NewSliceListModel(make([]int, 10)))
	lv.LayoutVisible(geometry.Size{Width: 100, Height: 100}, geometry.Point{})
	if got := lv.VisibleIndexes(); len(got) == 0 {
		t.Fatal("10 items should be visible")
	}
}

func TestListViewDropsUnregisteredChildren(t *testing.T) {
	lv := NewListView()
	lv.SetModel(NewSliceListModel(make([]int, 10)))
	lv.SetDelegate(newMockListDelegate(nil))
	lv.LayoutVisible(geometry.Size{Width: 100, Height: 100}, geometry.Point{})

	// Bypass the virtualization: mount a stray widget directly.
	stray := newTestWidget()
	lv.WidgetBase.AddChild(lv, stray)
	if len(lv.Children()) != 11 {
		t.Fatalf("stray child should be mounted, got %d children", len(lv.Children()))
	}

	// The next layout drops it: only registered items survive.
	lv.LayoutVisible(geometry.Size{Width: 100, Height: 100}, geometry.Point{})
	if len(lv.Children()) != 10 {
		t.Fatalf("stray child should be dropped, got %d children", len(lv.Children()))
	}
}

func TestListViewContentSizeEstimate(t *testing.T) {
	lv := NewListView()
	lv.SetModel(NewSliceListModel(make([]int, 100)))
	lv.SetDelegate(newMockListDelegate(nil))

	// Nothing measured and no seed yet: content height is 0. After the first
	// layout the setupHeight seed (10) drives the estimate for the rest.
	lv.LayoutVisible(geometry.Size{Width: 100, Height: 100}, geometry.Point{})
	if h := lv.ContentSize().Height; h != 1000 {
		t.Fatalf("content height should be 100*10, got %v", h)
	}

	// The estimate updates as the running mean of measured heights; with
	// uniform 10px rows it stays 10, so the total stays exact.
	if h := lv.ContentSize().Height; h != 1000 {
		t.Fatalf("content height should stay 1000, got %v", h)
	}
}

// --- SliceListModel (generic) ---

type row struct {
	name string
	n    int
}

func TestSliceListModelCRUD(t *testing.T) {
	m := NewSliceListModel([]string{"a", "b", "c"})
	if m.ItemsCount() != 3 {
		t.Fatalf("count should be 3, got %d", m.ItemsCount())
	}
	if m.ItemAt(1) != "b" {
		t.Fatal("ItemAt(1) should be b")
	}

	var changes int
	h := m.ConnectItems(func() { changes++ })

	m.Append("d")
	m.Insert(1, "x")
	m.Set(0, "A")
	m.Remove(2)
	if changes != 4 {
		t.Fatalf("expected 4 change notifications, got %d", changes)
	}
	if m.ItemsCount() != 4 {
		t.Fatalf("count should be 4, got %d", m.ItemsCount())
	}
	if m.ItemAt(0) != "A" || m.ItemAt(1) != "x" || m.ItemAt(2) != "c" || m.ItemAt(3) != "d" {
		t.Fatalf("unexpected items: %v", m.items)
	}

	h.Disconnect()
	m.Append("e")
	if changes != 4 {
		t.Fatalf("disconnected handler should not fire, got %d", changes)
	}
}

func TestSliceListModelStructs(t *testing.T) {
	m := NewSliceListModel([]row{{name: "first", n: 1}})
	m.Append(row{name: "second", n: 2})
	if got := m.ItemAt(1); got.name != "second" || got.n != 2 {
		t.Fatalf("unexpected item: %+v", got)
	}

	m.Set(0, row{name: "renamed", n: 10})
	if got := m.ItemAt(0); got.name != "renamed" {
		t.Fatalf("Set should replace the item, got %+v", got)
	}
}

func TestSliceListModelSetItems(t *testing.T) {
	m := NewSliceListModel([]int{1, 2})
	m.SetItems([]int{9, 8, 7, 6})
	if m.ItemsCount() != 4 || m.ItemAt(2) != 7 {
		t.Fatalf("SetItems should replace contents, got count=%d", m.ItemsCount())
	}
}

func TestSliceListModelModifyEmitsOnce(t *testing.T) {
	m := NewSliceListModel([]int{1, 2, 3, 4, 5})
	changes := 0
	h := m.ConnectItems(func() { changes++ })

	// Batch: remove evens, prepend 0, append 9 — all in one Modify → one emit.
	m.Modify(func(prev []int) []int {
		after := prev[:0]
		for _, v := range prev {
			if v%2 != 0 {
				after = append(after, v)
			}
		}
		return append(after, 9)
	})
	if changes != 1 {
		t.Fatalf("Modify should emit exactly once, got %d", changes)
	}
	if m.ItemsCount() != 4 {
		t.Fatalf("expected 4 items after batch, got %d", m.ItemsCount())
	}
	if m.ItemAt(0) != 1 || m.ItemAt(3) != 9 {
		t.Fatalf("unexpected items after batch: %v", m.items)
	}

	// In-place mutation without reallocation also works.
	m.Modify(func(prev []int) []int {
		for i := range prev {
			prev[i] *= 10
		}
		return prev
	})
	if changes != 2 {
		t.Fatalf("second Modify should emit once, got %d", changes)
	}
	if m.ItemAt(1) != 30 {
		t.Fatalf("in-place mutation should apply, got %v", m.items)
	}

	h.Disconnect()
}

func TestSliceListModelConcurrent(t *testing.T) {
	m := NewSliceListModel([]int{})
	const goroutines = 8
	const ops = 500

	var wg sync.WaitGroup
	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func(base int) {
			defer wg.Done()
			for i := 0; i < ops; i++ {
				m.Append(base*ops + i)
				if i%10 == 0 {
					// Batch mutation racing with appends: must not corrupt.
					m.Modify(func(prev []int) []int {
						return append(prev, -1)
					})
				}
				if n := m.ItemsCount(); n > 0 {
					_ = m.ItemAt(0)
				}
			}
		}(g)
	}
	wg.Wait()

	expected := goroutines*ops + goroutines*(ops/10)
	if got := m.ItemsCount(); got != expected {
		t.Fatalf("expected %d items, got %d", expected, got)
	}
	// Every appended value must be present (no lost updates). -1 markers from
	// Modify can sit anywhere, so scan everything and skip them.
	seen := make(map[int]bool)
	for i := 0; i < m.ItemsCount(); i++ {
		v := m.ItemAt(i)
		if v != -1 {
			seen[v] = true
		}
	}
	for v := 0; v < goroutines*ops; v++ {
		if !seen[v] {
			t.Fatalf("value %d lost under concurrency", v)
		}
	}
}

// --- signal.Handle integration ---

// shellZeroDelegate: the shell measures 0 (like an empty Label) and the
// bound item measures 10. The estimate seed must come from the post-Bind
// measurement, or ContentSize collapses to 0 and scrolling breaks.
type shellZeroDelegate struct{}

func (d *shellZeroDelegate) Setup() Widget { return &mockListWidget{height: 0} }
func (d *shellZeroDelegate) Bind(index int, w Widget) {
	w.(*mockListWidget).height = 10
}
func (d *shellZeroDelegate) Unbind(index int, w Widget) {}

func TestListViewEstimateSeedAfterBind(t *testing.T) {
	lv := NewListView()
	lv.SetModel(NewSliceListModel(make([]int, 100)))
	lv.SetDelegate(&shellZeroDelegate{})

	// First layout: the seed comes from the bound item, not the empty shell.
	lv.LayoutVisible(geometry.Size{Width: 100, Height: 100}, geometry.Point{})
	if lv.estimate != 10 {
		t.Fatalf("estimate seed should come from post-Bind measure, got %v", lv.estimate)
	}
	if h := lv.ContentSize().Height; h != 1000 {
		t.Fatalf("content height should be 100*10, got %v", h)
	}

	// A ScrollView hosting this list must become scrollable after layout.
	sv := NewScrollView()
	sv.SetChild(lv)
	sv.Measure(layout.Constraint{Max: geometry.Size{Width: 100, Height: 100}})
	sv.Arrange(geometry.Rect(0, 0, 100, 100))
	sv.Measure(layout.Constraint{Max: geometry.Size{Width: 100, Height: 100}})
	if !sv.Scrollable() {
		t.Fatalf("list viewport should be scrollable, content=%v rect=%v", sv.contentHeight, sv.Rect().Height)
	}
	sv.SetScrollY(50)
	if sv.ScrollY() != 50 {
		t.Fatalf("SetScrollY should take effect, got %v", sv.ScrollY())
	}
}

func TestListViewSetModelDisconnects(t *testing.T) {
	modelA := NewSliceListModel(make([]int, 5))
	modelB := NewSliceListModel(make([]int, 5))
	lv := NewListView()
	lv.SetModel(modelA)
	lv.SetDelegate(newMockListDelegate(nil))

	lv.LayoutVisible(geometry.Size{Width: 100, Height: 100}, geometry.Point{})
	if got := lv.ItemsCount(); got != 5 {
		t.Fatalf("count should follow modelA, got %d", got)
	}

	lv.SetModel(modelB)
	if got := lv.ItemsCount(); got != 5 {
		t.Fatalf("count should follow modelB, got %d", got)
	}

	// Mutating modelA must not affect the list anymore.
	modelA.Append(0)
	if got := lv.ItemsCount(); got != 5 {
		t.Fatalf("modelA mutation should be ignored after switch, got %d", got)
	}
}

// Compile-time interface assertions.
var (
	_ ListData[int]    = (*SliceListModel[int])(nil)
	_ ListData[row]    = (*SliceListModel[row])(nil)
	_ ListItemDelegate = (*mockListDelegate)(nil)
)

func TestListViewSnapshot(t *testing.T) {
	lv := NewListView()
	lv.SetModel(NewSliceListModel(make([]int, 100)))
	lv.SetDelegate(&shellZeroDelegate{})

	lv.LayoutVisible(geometry.Size{Width: 100, Height: 100}, geometry.Point{})
	info := lv.Snapshot()
	if info.Role != RoleList {
		t.Fatalf("role should be list, got %q", info.Role)
	}
	if info.ItemCount != 100 {
		t.Fatalf("itemCount should be 100, got %d", info.ItemCount)
	}
	if info.VisibleStart != 0 || info.VisibleEnd != 9 {
		t.Fatalf("visible range should be 0..9, got %d..%d", info.VisibleStart, info.VisibleEnd)
	}
	if len(info.Children) != 10 {
		t.Fatalf("snapshot should include 10 visible rows, got %d", len(info.Children))
	}
	for _, child := range info.Children {
		if child.Role != RoleListItem {
			t.Fatalf("row role should be listitem, got %q", child.Role)
		}
	}

	// Empty list: no visible range, zero children.
	empty := NewListView()
	info = empty.Snapshot()
	if info.Role != RoleList || info.ItemCount != 0 {
		t.Fatalf("empty list snapshot wrong: %q %d", info.Role, info.ItemCount)
	}
	if info.VisibleStart != 0 || info.VisibleEnd != 0 {
		t.Fatalf("empty list should omit visible range, got %d..%d", info.VisibleStart, info.VisibleEnd)
	}
}

type viewportItemDelegate struct {
	*mockListDelegate
	bounds   []geometry.Rectangle
	viewport geometry.Rectangle
	during   func()
}

func (d *viewportItemDelegate) ItemLayout(_ int, item Widget, bounds, viewport geometry.Rectangle) (geometry.Rectangle, geometry.Point) {
	d.bounds = append(d.bounds, bounds)
	d.viewport = viewport
	if d.during != nil {
		d.during()
	}
	return geometry.Rect(0, bounds.Y, viewport.Width, bounds.Height), geometry.Point{Y: viewport.Y}
}

func TestListViewOptionalItemAllocationAndDefault(t *testing.T) {
	for _, custom := range []bool{false, true} {
		t.Run(map[bool]string{false: "普通行保留自然宽度", true: "视口行保留自然测量"}[custom], func(t *testing.T) {
			lv := NewListView()
			d := newMockListDelegate(map[int]float32{0: 10, 1: 10})
			d.widths = map[int]float32{0: 600, 1: 20}
			lv.SetModel(NewSliceListModel([]int{0, 1}))
			delegate := &viewportItemDelegate{mockListDelegate: d}
			if custom {
				lv.SetDelegate(delegate)
			} else {
				lv.SetDelegate(d)
			}
			defer lv.SetModel(nil)
			lv.LayoutVisible(geometry.Size{Width: 100, Height: 20}, geometry.Point{X: 400})
			if lv.ContentSize().Width != 600 || lv.widths[1] != 20 {
				t.Fatal("行分配反向污染自然宽度", lv.ContentSize(), lv.widths)
			}
			want := geometry.Rect(-400, 10, 100, 10)
			if custom {
				want.X = 0
				if len(delegate.bounds) != 2 || delegate.bounds[0] != (geometry.Rect(0, 0, 600, 10)) || delegate.viewport != geometry.Rect(400, 0, 100, 20) {
					t.Fatal("分配委托未收到原始内容几何", delegate.bounds)
				}
			}
			if got := lv.items[1].Rect(); got != want {
				t.Fatalf("短行=%v，预期%v", got, want)
			}
		})
	}
}

func TestListViewNaturalWidthCacheSurvivesViewportResize(t *testing.T) {
	lv := NewListView()
	m := NewSliceListModel(make([]int, 100))
	d := newMockListDelegate(nil)
	d.widths = make(map[int]float32)
	for i := range 100 {
		d.widths[i] = 50
	}
	d.widths[0] = 600
	lv.SetModel(m)
	lv.SetDelegate(d)
	defer lv.SetModel(nil)
	layout := func(width, y float32) {
		lv.LayoutVisible(geometry.Size{Width: width, Height: 20}, geometry.Point{Y: y})
	}
	layout(200, 0)
	layout(200, 100)
	for _, width := range []float32{120, 800, 100} {
		layout(width, 100)
		if lv.ContentSize().Width != max(width, 600) || lv.widths[0] != 600 || lv.items[0] != nil {
			t.Fatal("调整视口丢失离屏自然宽度或重新实现离屏行", width, lv.ContentSize(), lv.widths[0])
		}
	}
	m.Remove(0)
	if lv.ContentSize().Width != 100 {
		t.Fatal("删除最宽行没有收缩估计范围", lv.ContentSize())
	}
	// 改小视口后，短行的旧分配宽度不得冒充自然宽度而撑出滚动范围。
	lv.SetModel(NewSliceListModel([]int{0}))
	d.widths[0] = 20
	layout(300, 0)
	layout(100, 0)
	if lv.ContentSize().Width != 100 || lv.widths[0] != 20 {
		t.Fatal("缓存了视口撑宽后的值", lv.ContentSize(), lv.widths)
	}
}

func TestListViewItemAllocationStopsAfterLifecycleChange(t *testing.T) {
	for _, destroy := range []bool{false, true} {
		t.Run(map[bool]string{false: "更换模型", true: "销毁列表"}[destroy], func(t *testing.T) {
			lv := NewListView()
			d := &viewportItemDelegate{mockListDelegate: newMockListDelegate(nil)}
			lv.SetModel(NewSliceListModel([]int{0, 1, 2}))
			lv.SetDelegate(d)
			d.during = func() {
				if destroy {
					lv.destroy(lv)
				} else {
					lv.SetModel(nil)
				}
			}
			lv.LayoutVisible(geometry.Size{Width: 100, Height: 30}, geometry.Point{})
			if len(d.bounds) != 1 || !destroy && len(lv.items) != 0 {
				t.Fatal("生命周期失效后继续分配旧行", d.bounds, lv.VisibleIndexes())
			}
		})
	}
}

// 分页替身只使用内存和明确的任务队列，覆盖请求时序及模型通知。
type listPagingModel struct {
	count, requests int
	ready, pending  bool
	changed         signal.Signal1[ListChange]
	onQuery         func()
	onCount         func()
	onRequest       func()
}

func (m *listPagingModel) ItemsCount() int {
	if m.onCount != nil {
		m.onCount()
	}
	return m.count
}
func (m *listPagingModel) ConnectItems(fn func()) signal.Handle {
	return m.changed.Connect(func(ListChange) { fn() })
}
func (m *listPagingModel) ConnectItemsChanged(fn func(ListChange)) signal.Handle {
	return m.changed.Connect(fn)
}
func (m *listPagingModel) CanRequestItems() bool {
	if fn := m.onQuery; fn != nil {
		m.onQuery = nil
		fn()
	}
	return m.ready && !m.pending
}
func (m *listPagingModel) RequestItems() {
	if !m.CanRequestItems() {
		return
	}
	m.pending = true
	m.requests++
	if m.onRequest != nil {
		m.onRequest()
	}
}
func (m *listPagingModel) complete(added int, ready bool) {
	before := m.count
	m.count += added
	m.pending, m.ready = false, ready
	m.changed.Emit(ListChange{Position: before, Added: added})
}

func listPagingFixture(t *testing.T, count int) (*ListView, *listPagingModel, *activationTestLoop, *window) {
	t.Helper()
	setTestApplication(t, nil)
	loop := &activationTestLoop{tasks: make(chan func(), 32)}
	App.(*application).loop = loop
	m := &listPagingModel{count: count, ready: true}
	v := NewListView()
	v.SetModel(m)
	v.SetDelegate(newMockListDelegate(nil))
	win := testWindowWithSurface(&window{})
	win.visible = true
	win.SetWidget(v)
	t.Cleanup(win.Destroy)
	return v, m, loop, win
}

func dispatchListPaging(t *testing.T, loop *activationTestLoop) {
	t.Helper()
	select {
	case task := <-loop.tasks:
		task()
	default:
		t.Fatal("没有预期的分页任务")
	}
}

func TestListViewPagingInitialShortAppendAndEmptyBatch(t *testing.T) {
	v, m, loop, _ := listPagingFixture(t, 0)
	layout := func() {
		v.LayoutVisible(geometry.Size{Width: 100, Height: 60}, geometry.Point{})
	}
	layout()
	layout()
	if m.requests != 0 || len(loop.tasks) != 1 {
		t.Fatal("空列表应合并需求并在布局之外请求")
	}
	dispatchListPaging(t, loop)
	if m.requests != 1 || !m.pending {
		t.Fatal("首批没有进入加载状态")
	}
	for range 4 {
		v.Refresh()
		layout()
	}
	if len(loop.tasks) != 0 || m.requests != 1 {
		t.Fatal("重建或刷新重复请求在途批次")
	}
	m.complete(3, true)
	layout()
	first := v.items[0]
	dispatchListPaging(t, loop)
	m.complete(0, true)
	layout()
	if v.items[0] != first || len(loop.tasks) != 1 {
		t.Fatal("空批次状态通知未唤醒请求或替换了行")
	}
	dispatchListPaging(t, loop)
	m.complete(8, true)
	layout()
	if m.requests != 3 || len(loop.tasks) != 0 || v.Snapshot().ItemCount != 11 {
		t.Fatal("补满视口后应停止，快照只统计已加载数据")
	}
	v.LayoutVisible(geometry.Size{Width: 100, Height: 60}, geometry.Point{Y: 40})
	if len(loop.tasks) != 0 {
		t.Fatal("末尾还在视口外时不应请求")
	}
	v.SetPrefetchDistance(10)
	v.LayoutVisible(geometry.Size{Width: 100, Height: 60}, geometry.Point{Y: 40})
	dispatchListPaging(t, loop)
	if m.requests != 4 {
		t.Fatal("预取边界没有请求下一批")
	}
	m.complete(0, false)
	layout()
	if len(loop.tasks) != 0 {
		t.Fatal("结束或失败后仍继续加载")
	}
	m.complete(0, true)
	v.LayoutVisible(geometry.Size{Width: 100, Height: 60}, geometry.Point{Y: 40})
	dispatchListPaging(t, loop)
	if m.requests != 5 {
		t.Fatal("就绪状态通知未唤醒重试")
	}
}

func TestListViewPagingQueuedLifecycleAndReadiness(t *testing.T) {
	for _, action := range []string{"pause", "model", "unmount", "destroy", "hidden", "host-hidden", "scroll-away", "query-replace"} {
		t.Run(action, func(t *testing.T) {
			v, m, loop, win := listPagingFixture(t, 10)
			v.LayoutVisible(geometry.Size{Width: 100, Height: 30}, geometry.Point{Y: 70})
			if len(loop.tasks) != 1 {
				t.Fatal("没有形成末尾需求")
			}
			switch action {
			case "pause":
				v.SetAutoLoad(false)
			case "model":
				v.SetModel(&listPagingModel{ready: true})
			case "unmount":
				win.SetWidget(nil)
			case "destroy":
				win.Destroy()
			case "hidden":
				v.SetVisible(false)
			case "host-hidden":
				win.visible = false
			case "scroll-away":
				v.LayoutVisible(geometry.Size{Width: 100, Height: 30}, geometry.Point{})
			case "query-replace":
				m.onQuery = func() { v.SetModel(nil) }
			}
			dispatchListPaging(t, loop)
			if m.requests != 0 {
				t.Fatal("过期、不可见或模型查询中失效的请求仍执行")
			}
		})
	}
}

func TestListViewPagingSharedModelAndSynchronousAppend(t *testing.T) {
	a, m, loop, _ := listPagingFixture(t, 0)
	b := NewListView()
	b.SetModel(m)
	b.SetDelegate(newMockListDelegate(nil))
	host := testWindowWithSurface(&window{})
	host.visible = true
	host.SetWidget(b)
	defer host.Destroy()
	for _, v := range []*ListView{a, b} {
		v.LayoutVisible(geometry.Size{Width: 100, Height: 30}, geometry.Point{})
	}
	for len(loop.tasks) > 0 {
		dispatchListPaging(t, loop)
	}
	if m.requests != 1 {
		t.Fatal("共享模型启动了重复的异步请求")
	}
	m.complete(0, true)
	m.onRequest = func() { m.complete(2, true) }
	for range 4 {
		a.LayoutVisible(geometry.Size{Width: 100, Height: 30}, geometry.Point{})
		if len(loop.tasks) > 0 {
			dispatchListPaging(t, loop)
		}
	}
	if m.count != 4 || m.requests != 3 || len(loop.tasks) != 0 {
		t.Fatalf("同步追加没有逐轮收敛：count=%d requests=%d queued=%d", m.count, m.requests, len(loop.tasks))
	}
}

func TestListViewPagingReenableResizeAndEstimateQuery(t *testing.T) {
	v, m, loop, _ := listPagingFixture(t, 10)
	v.SetAutoLoad(false)
	v.LayoutVisible(geometry.Size{Width: 100, Height: 30}, geometry.Point{Y: 70})
	if len(loop.tasks) != 0 {
		t.Fatal("暂停仍产生请求")
	}
	v.SetAutoLoad(true)
	v.LayoutVisible(geometry.Size{Width: 100, Height: 30}, geometry.Point{Y: 70})
	dispatchListPaging(t, loop)
	m.complete(0, false)
	v.LayoutVisible(geometry.Size{Width: 100, Height: 30}, geometry.Point{Y: 70})
	m.ready = true
	v.LayoutVisible(geometry.Size{Width: 100, Height: 100}, geometry.Point{})
	dispatchListPaging(t, loop)
	if m.requests != 2 {
		t.Fatal("视口变化未重新评估需求")
	}
	before := v.VisibleIndexes()
	for _, index := range []int{-1, 0, 8, 9, 10} {
		bounds, ok := v.ItemBounds(index)
		if ok != (index >= 0 && index < 10) {
			t.Fatal("估算查询的索引边界错误")
		}
		if ok && bounds != geometry.Rect(0, float32(index*10), 100, 10) {
			t.Fatal("估算查询的内容坐标错误", index, bounds)
		}
	}
	if !slices.Equal(v.VisibleIndexes(), before) {
		t.Fatal("几何查询改变了实现范围")
	}
	for _, distance := range []float32{-1, float32(math.Inf(1)), float32(math.NaN())} {
		v.SetPrefetchDistance(distance)
		if v.PrefetchDistance() != 0 {
			t.Fatal("非法预取距离没有归零")
		}
	}
}

func TestListViewPagingUsesNormalScrollInputAndReveal(t *testing.T) {
	for _, action := range []string{"wheel", "bar", "reveal"} {
		t.Run(action, func(t *testing.T) {
			v, m, loop, win := listPagingFixture(t, 30)
			win.SetWidget(nil)
			scroll := NewScrollView()
			scroll.SetChild(v)
			win.SetWidget(scroll)
			arrange := func() {
				scroll.Measure(layout.Tight(geometry.Size{Width: 120, Height: 80}))
				scroll.Arrange(geometry.Rect(0, 0, 120, 80))
			}
			arrange()
			switch action {
			case "wheel":
				if err := win.DispatchEvent(events.WheelEvent{Position: geometry.Point{X: 12, Y: 12}, DeltaY: 1000, Mode: events.WheelDeltaPixel}); err != nil {
					t.Fatal(err)
				}
			case "bar":
				bounds := scroll.vbar.Snapshot().Bounds
				down := geometry.Point{X: bounds.X + bounds.Width/2, Y: bounds.Y + 4}
				up := geometry.Point{X: down.X, Y: bounds.Y + bounds.Height - 4}
				for _, event := range []events.PointerEvent{
					{EventType: events.PointerDown, Position: down, Button: events.PointerButtonLeft, Buttons: events.PointerButtonLeftDown},
					{EventType: events.PointerMove, Position: up, Buttons: events.PointerButtonLeftDown},
					{EventType: events.PointerUp, Position: up, Button: events.PointerButtonLeft},
				} {
					if err := win.DispatchEvent(event); err != nil {
						t.Fatal(err)
					}
				}
			case "reveal":
				v.Reveal(29)
			}
			for range 6 {
				arrange()
			}
			for len(loop.tasks) > 0 {
				dispatchListPaging(t, loop)
			}
			if m.requests != 1 || scroll.ScrollY() != scroll.Snapshot().MaxScrollY {
				t.Fatalf("%s未通过正常滚动路径产生末尾需求：requests=%d scroll=%g max=%g", action, m.requests, scroll.ScrollY(), scroll.Snapshot().MaxScrollY)
			}
		})
	}
}

type listPagingUnbindDelegate struct {
	*mockListDelegate
	release func()
}

func (d *listPagingUnbindDelegate) Unbind(index int, widget Widget) {
	d.mockListDelegate.Unbind(index, widget)
	if fn := d.release; fn != nil {
		d.release = nil
		fn()
	}
}

func TestListViewPagingStopsWhenEmptyingRowsDestroysHost(t *testing.T) {
	view, model, _, host := listPagingFixture(t, 3)
	delegate := &listPagingUnbindDelegate{mockListDelegate: newMockListDelegate(nil)}
	view.SetDelegate(delegate)
	viewport := geometry.Size{Width: 100, Height: 30}
	view.LayoutVisible(viewport, geometry.Point{})
	delegate.release = func() {
		host.Destroy()
		model.onCount = func() { t.Fatal("解绑销毁宿主后仍读取已释放模型") }
	}
	model.count = 0
	view.LayoutVisible(viewport, geometry.Point{})
}

func TestListViewTouchScrollContinuesAfterVirtualRecycling(t *testing.T) {
	setTestApplication(t, nil)
	lv := NewListView()
	lv.SetModel(NewSliceListModel(make([]int, 100)))
	heights := make(map[int]float32)
	for i := range 100 {
		heights[i] = 30
	}
	lv.SetDelegate(newMockListDelegate(heights))
	sv := NewScrollView()
	sv.SetDirection(ScrollVertical)
	sv.SetChild(lv)
	win := testWindowWithSurface(&window{surfaceBase: surfaceBase{rootBase: rootBase{width: 180, height: 120}}})
	win.SetWidget(sv)
	t.Cleanup(win.Destroy)
	settle := func() {
		t.Helper()
		for range 10 {
			win.updateStateStyles()
			win.layoutFrame(sv)
			if !win.layoutDirty {
				return
			}
		}
		t.Fatal("虚拟列表布局不收敛")
	}
	settle()
	original := lv.items[0]
	if original == nil {
		t.Fatal("首行未挂载")
	}
	touchInput(t, win, 1, events.PointerDown, 20, 20)
	touchInput(t, win, 1, events.PointerMove, 20, -200)
	settle()
	if lv.items[0] != nil || sv.ScrollY() != 220 {
		t.Fatal("未实际回收源行或首段位移错误")
	}
	observer := &touchObserver{EventControllerBase: NewEventControllerBase(PhaseBubble)}
	original.AddEventController(observer)
	touchInput(t, win, 1, events.PointerMove, 20, -260)
	settle()
	if sv.ScrollY() != 280 {
		t.Fatal("虚拟回收中止了获胜滚动", sv.ScrollY())
	}
	touchInput(t, win, 1, events.PointerUp, 20, -260)
	if len(observer.events) != 0 {
		t.Fatal("回收行的新观察者继承了旧触点", observer.events)
	}
	if len(win.dispatcher.touches) != 0 {
		t.Fatal("虚拟滚动结束后残留接触")
	}
}
