package widgets

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/mlang"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/typography"
	"github.com/golang-gui/goui/style"
	widgetstyle "github.com/golang-gui/goui/widgets/style"
)

// 布局、溢出与页面顺序同步。

func TestTabGlyphLocalizedSnapshot(t *testing.T) {
	previous := mlang.Language()
	t.Cleanup(func() { _ = mlang.SetLanguage(previous) })
	_ = mlang.SetLanguage("zh-CN")
	for _, tc := range []struct {
		direction int
		text      string
	}{{0, "关闭标签页"}, {-1, "向左滚动标签页"}, {1, "向右滚动标签页"}} {
		glyph := &tabGlyph{direction: tc.direction}
		info := glyph.Snapshot()
		if info.Text != tc.text || info.Role != gui.RoleImage || len(info.Actions) != 0 {
			t.Fatalf("decorative glyph lost text/role or fabricated an action: %+v", info)
		}
	}
}

func TestAllocateTabWidth(t *testing.T) {
	for _, tc := range []struct {
		count                             int
		available, minimum, maximum, want float32
		overflow                          bool
	}{
		{0, 0, 96, 200, 0, false},
		{1, 500, 96, 200, 200, false},
		{3, 800, 96, 200, 200, false},
		{3, 608, 96, 200, 200, false},
		{3, 458, 96, 200, 150, false},
		{3, 296, 96, 200, 96, false},
		{3, 295, 96, 200, 96, true},
		{3, 296.75, 96, 200, 96.25, false},
		{3, 0, 96, 200, 96, true},
		{1, 95, 96, 200, 96, true},
		{3, 608, 200, 200, 200, false},
		{3, 607, 200, 200, 200, true},
	} {
		width, overflow := allocateTabWidth(tc.count, tc.available, tc.minimum, tc.maximum)
		if width != tc.want || overflow != tc.overflow {
			t.Fatalf("%+v: got width=%g overflow=%v", tc, width, overflow)
		}
	}
}

func TestTabWidthThresholdStableAndReveal(t *testing.T) {
	bar, view, pages := dragTestBar()
	bar.SetTabWidthRange(0, 0) // restore defaults after the fixed-width input fixture
	view.SetCurrent(pages[2])
	for _, available := range []float32{800, 458, 344, 343, 344, 343, 458} {
		for repeat := 0; repeat < 3; repeat++ {
			bar.Arrange(geometry.Rect(0, 0, available, 40))
			wantWidth := float32(112)
			if available >= 344 {
				wantWidth = min(240, (available-8)/3)
			}
			if bar.overflow != (available < 344) {
				t.Fatalf("threshold oscillated at width=%g", available)
			}
			for i, page := range pages {
				got := bar.items[page].Rect()
				if got.Width != wantWidth || got.X != float32(i)*(wantWidth+4)-bar.scroll {
					t.Fatalf("slots disagree with allocation: %v", got)
				}
			}
			last := bar.items[pages[2]].Rect()
			if last.X < 0 || last.X+last.Width > bar.viewportWidth {
				t.Fatal("resize lost current tab visibility")
			}
			if !bar.overflow && bar.scroll != 0 {
				t.Fatal("shrink mode retained scroll")
			}
		}
	}
	bar.Arrange(geometry.Rect(0, 0, 343, 40))
	bar.setScroll(0)
	bar.Arrange(bar.Rect())
	if bar.scroll != 0 {
		t.Fatal("ordinary layout undid manual scroll")
	}
	bar.beginDrag(pages[0], geometry.Point{X: 44, Y: 20})
	bar.Arrange(geometry.Rect(0, 0, 458, 40))
	if bar.dragPage != nil || bar.lifted != nil {
		t.Fatal("resize retained stale drag geometry")
	}
	bar.beginDrag(pages[0], geometry.Point{X: 20, Y: 20})
	bar.SetTabWidthRange(100, 100)
	if bar.dragPage != nil || bar.lifted != nil {
		t.Fatal("range change retained drag")
	}
}

type tabTestIcon struct{}

func (tabTestIcon) Image(int, int, gui.Color) image.Image { return nil }

func TestTabWidthRangeNormalizationAndAccessoryFloor(t *testing.T) {
	if minimum, maximum := NewTabBar().TabWidthRange(); minimum != 112 || maximum != 240 {
		t.Fatalf("constructor defaults: %g..%g", minimum, maximum)
	}
	bar, _, pages := dragTestBar()
	for _, tc := range []struct{ min, max, wantMin, wantMax float32 }{
		{0, 0, 112, 240}, {-1, -1, 112, 240},
		{float32(math.NaN()), float32(math.Inf(1)), 112, 240},
		{240, 100, 240, 240},
	} {
		bar.SetTabWidthRange(tc.min, tc.max)
		if minimum, maximum := bar.TabWidthRange(); minimum != tc.wantMin || maximum != tc.wantMax {
			t.Fatalf("normalization: %g..%g", minimum, maximum)
		}
	}
	pages[0].SetIcon(tabTestIcon{})
	pages[1].SetClosable(false)
	pages[2].SetTitle("A much longer title must not alter equal widths")
	bar.SetTabWidthRange(10, 10)
	bar.Arrange(geometry.Rect(0, 0, 300, 40))
	for _, page := range pages {
		if width := bar.items[page].Rect().Width; width != 70 {
			t.Fatalf("mixed accessories/titles broke common safety floor: %g", width)
		}
	}
	// A single slot wider than an extremely small viewport retains its minimum;
	// arrow rectangles must not overlap or extend outside the host.
	bar.Arrange(geometry.Rect(0, 0, 30, 40))
	if bar.previous.Rect().Width != 15 || bar.next.Rect().X != 15 || bar.viewportWidth != 0 {
		t.Fatal("tiny viewport produced invalid arrow geometry")
	}
	bar.SetTabWidthRange(100, 220)
	if got := bar.Measure(layout.Unbounded()).Width; got != 668 {
		t.Fatalf("preferred strip width did not follow max: %g", got)
	}
}

func TestTabBarScrollButtonsFollowOverflow(t *testing.T) {
	bar, _, _ := dragTestBar()
	defer bar.SetView(nil)
	host, d := &tabInputHost{root: bar}, new(gui.EventDispatcher)
	check := func(width float32, visible bool) {
		t.Helper()
		bar.Arrange(geometry.Rect(0, 0, width, 40))
		for _, button := range []*tabArrowSlot{bar.previous, bar.next} {
			if button.ClipMode() != gui.ClipChildren || button.button.Parent() != button ||
				button.button.Rect().Size != button.Rect().Size {
				t.Fatalf("箭头按钮与裁剪区域不一致：%v / %v", button.button.Rect(), button.Rect())
			}
			if button.Visible() != visible || (button.Rect().Width > 0) != visible {
				t.Fatalf("栏宽 %g，按钮可见性 %v，分配 %v", width, button.Visible(), button.Rect())
			}
		}
		if got := bar.Measure(layout.Unbounded()).Width; got != 308 {
			t.Fatalf("按钮显隐改变了标签栏自然宽度，得到 %g", got)
		}
	}
	click := func(x, want float32) {
		t.Helper()
		dispatchTabPointer(t, d, host, events.PointerDown, x, 20)
		dispatchTabPointer(t, d, host, events.PointerUp, x, 20)
		bar.Arrange(bar.Rect())
		if bar.scroll != want {
			t.Fatalf("点击 x=%g 后滚动偏移为 %g，期望 %g", x, bar.scroll, want)
		}
	}
	// 三个 100 DIP 标签加两个 4 DIP 间隔，刚好容纳时无需箭头。
	check(308, false)
	for range 2 {
		check(180, true)
		// 可见宽度 132，向右滚动至第二个标签右边缘 204。
		click(168, 72)
		click(12, 0)
		check(400, false)
	}
}

// 页面同步与边缘滚动。

// 实际标签和箭头仅在栏可滚动时消费滚轮；空白区保持被动，不影响 Caption。
func TestTabBarWheelPropagation(t *testing.T) {
	for _, tc := range []struct {
		name      string
		width     float32
		x         float32
		initial   float32
		delta     geometry.Point
		want      float32
		propagate bool
	}{
		{name: "tab", width: 180, x: 34, delta: geometry.Point{Y: 12}, want: 12},
		{name: "horizontal", width: 180, x: 34, delta: geometry.Point{X: 12}, want: 12},
		{name: "previous button", width: 180, x: 12, delta: geometry.Point{Y: 12}, want: 12},
		{name: "next button", width: 180, x: 168, delta: geometry.Point{Y: 12}, want: 12},
		{name: "start", width: 180, x: 34, delta: geometry.Point{Y: -12}},
		{name: "end", width: 180, x: 34, initial: 176, delta: geometry.Point{Y: 12}, want: 176},
		{name: "no overflow", width: 400, x: 10, delta: geometry.Point{Y: 12}, propagate: true},
		{name: "blank", width: 400, x: 360, delta: geometry.Point{Y: 12}, propagate: true},
		{name: "zero", width: 180, x: 34, propagate: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bar, _, _ := dragTestBar()
			bar.Arrange(geometry.Rect(0, 0, tc.width, 40))
			bar.setScroll(tc.initial)
			bar.Arrange(bar.Rect())
			root := new(gui.WidgetBase)
			root.Arrange(geometry.Rect(0, 0, 400, 100))
			root.AddChild(root, bar)
			defer bar.SetView(nil)
			parentReceived := false
			wheel := gui.NewWheelEventController()
			wheel.ConnectScroll(func(gui.EventContext, gui.WheelInfo) {
				parentReceived = true
			})
			root.AddEventController(wheel)
			d := new(gui.EventDispatcher)
			if err := d.DispatchEvent(&tabInputHost{root: root}, events.WheelEvent{
				Position: geometry.Point{X: tc.x, Y: 20}, DeltaX: tc.delta.X, DeltaY: tc.delta.Y,
				Mode: events.WheelDeltaPixel,
			}); err != nil {
				t.Fatal(err)
			}
			if bar.scroll != tc.want || parentReceived != tc.propagate {
				t.Fatalf("scroll = %g, want %g; parent received = %v, want %v", bar.scroll, tc.want, parentReceived, tc.propagate)
			}
		})
	}
}

func TestTabViewMoveAndBarOverflow(t *testing.T) {
	v := NewTabView()
	pages := []*TabPage{NewTabPage("One", nil), NewTabPage("Two", nil), NewTabPage("Three", nil)}
	for _, p := range pages {
		p.SetClosable(true)
		v.AppendPage(p)
	}
	v.SetCurrent(pages[1])
	bar := NewTabBar()
	bar.SetView(v)
	bar.SetReorderable(true)
	bar.Measure(layout.Loose(geometry.Size{Width: 110, Height: 40}))
	bar.Arrange(geometry.Rect(0, 0, 110, 40))
	if !bar.overflow || bar.viewport.Rect().Width != 110-2*tabButtonWidth {
		t.Fatalf("overflow viewport = %+v", bar.viewport.Rect())
	}
	for _, child := range bar.viewport.Children() {
		// Extreme host constraints clip the viewport, not the minimum tab width.
		if child.Rect().Width != 112 {
			t.Fatalf("overflow violated uniform minimum width: %+v", child.Rect())
		}
	}
	var moved []*TabPage
	v.ConnectMoved(func(page *TabPage, from, to int) {
		if from != 2 || to != 0 {
			t.Fatalf("move %d -> %d", from, to)
		}
		moved = append(moved, page)
	})
	v.MovePage(pages[2], 0)
	got := v.Pages()
	if got[0] != pages[2] || got[1] != pages[0] || got[2] != pages[1] || v.Current() != pages[1] || len(moved) != 1 {
		t.Fatalf("unexpected reorder: %v current=%p moved=%v", got, v.Current(), moved)
	}
	info := bar.Snapshot()
	if info.Role != RoleTabBar || len(info.Children) != 5 ||
		info.Children[1].Role != RoleTab || info.Children[1].Text != "Three" ||
		info.Children[2].Text != "One" || info.Children[3].Text != "Two" || !info.Children[3].Selected {
		t.Fatalf("semantic order or selection disagrees with pages: %+v", info)
	}
	bar.SetView(nil)
	if len(bar.items) != 0 {
		t.Fatal("unbinding retained tab rows")
	}
}

func TestTabBarReleaseOutsideViewportCancelsReorder(t *testing.T) {
	v := NewTabView()
	a, b := NewTabPage("One", nil), NewTabPage("Two", nil)
	v.AppendPage(a)
	v.AppendPage(b)
	bar := NewTabBar()
	bar.SetView(v)
	bar.SetReorderable(true)
	bar.Measure(layout.Loose(geometry.Size{Width: 300, Height: 40}))
	bar.Arrange(geometry.Rect(0, 0, 300, 40))
	bar.beginDrag(a, geometry.Point{X: 8, Y: 20})
	bar.endDrag(a, geometry.Point{X: 290, Y: 100})
	if pages := v.Pages(); pages[0] != a || pages[1] != b || bar.dragPage != nil {
		t.Fatalf("outside release reordered pages or kept drag active: %v", pages)
	}
}

func TestTabBarEdgeScrollKeepsDragActive(t *testing.T) {
	v := NewTabView()
	for _, title := range []string{"One", "Two", "Three", "Four"} {
		page := NewTabPage(title, nil)
		page.SetClosable(true)
		v.AppendPage(page)
	}
	bar := NewTabBar()
	bar.SetView(v)
	bar.SetReorderable(true)
	bar.Measure(layout.Loose(geometry.Size{Width: 110, Height: 40}))
	bar.Arrange(geometry.Rect(0, 0, 110, 40))
	if !bar.overflow || bar.scroll != 0 {
		t.Fatalf("initial overflow=%v scroll=%g", bar.overflow, bar.scroll)
	}
	page := v.Pages()[0]
	bar.beginDrag(page, geometry.Point{X: bar.viewport.Rect().X + 8, Y: 20})
	bar.pointer = geometry.Point{X: bar.viewport.Rect().X + bar.viewportWidth - 1, Y: 20}
	bar.advanceMotion(100 * time.Millisecond)
	forward := bar.scroll
	if forward <= 0 || bar.dragPage != page {
		t.Fatalf("right edge did not scroll during drag: scroll=%g", forward)
	}
	bar.pointer.X = bar.viewport.Rect().X + 1
	bar.advanceMotion(100 * time.Millisecond)
	if bar.scroll >= forward {
		t.Fatalf("left edge did not reverse scroll: before=%g after=%g", forward, bar.scroll)
	}
	bar.stopDrag()
}

// 输入、排序和关闭按钮。

func TestTabDragUsesSharedFramesAndStops(t *testing.T) {
	bar, _, pages := dragTestBar()
	owner := newProgressTestHost()
	owner.AddChild(owner, bar)
	t.Cleanup(func() { owner.RemoveChild(bar) })
	d := new(gui.EventDispatcher)
	host := &tabInputHost{root: bar}
	dispatchTabPointer(t, d, host, events.PointerDown, 20, 20)
	dispatchTabPointer(t, d, host, events.PointerMove, 30, 20)
	dispatchTabPointer(t, d, host, events.PointerMove, 140, 20)
	if bar.frameHandle == nil || owner.root.connects != 1 {
		t.Fatal("drag did not connect once to its root")
	}
	at := bar.lastTick
	owner.root.frames.Emit(at.Add(70 * time.Millisecond))
	x := bar.items[pages[1]].motion.x
	if x <= 0 || x >= 104 || owner.root.connects != 1 {
		t.Fatal("shared frame did not advance the neighbor or duplicated connection", x)
	}
	dispatchTabPointer(t, d, host, events.PointerUp, 140, 20)
	for i := 1; i <= 4; i++ {
		owner.root.frames.Emit(at.Add(70*time.Millisecond + time.Duration(i)*100*time.Millisecond))
	}
	if bar.moving() || bar.frameHandle != nil || bar.lifted != nil {
		t.Fatal("settled drag retained frame listener")
	}
	paints := owner.root.paints
	owner.root.frames.Emit(at.Add(time.Second))
	if owner.root.paints != paints {
		t.Fatal("idle frame requested paint")
	}
	dispatchTabPointer(t, d, host, events.PointerDown, 20, 20)
	dispatchTabPointer(t, d, host, events.PointerMove, 140, 20)
	if bar.frameHandle == nil {
		t.Fatal("second drag did not restart frame updates")
	}
	owner.RemoveChild(bar)
	paints = owner.root.paints
	owner.root.frames.Emit(at.Add(2 * time.Second))
	if bar.frameHandle != nil || owner.root.paints != paints {
		t.Fatal("unmounted bar retained frame activity")
	}
}

func TestTabDragFollowsPointerSlidesAndCommitsOnce(t *testing.T) {
	bar, view, pages := dragTestBar()
	view.SetCurrent(pages[2])
	moves := 0
	view.ConnectMoved(func(page *TabPage, from, to int) {
		moves++
		if page != pages[0] || from != 0 || to != 1 {
			t.Fatalf("unexpected move %s %d -> %d", page.Title(), from, to)
		}
	})
	d := new(gui.EventDispatcher)
	host := &tabInputHost{root: bar}
	dispatchTabPointer(t, d, host, events.PointerDown, 20, 20)
	dispatchTabPointer(t, d, host, events.PointerMove, 30, 20) // cross the drag threshold
	dispatchTabPointer(t, d, host, events.PointerMove, 140, 20)
	if !slices.Equal(view.Pages(), pages) || moves != 0 || view.Current() != pages[2] {
		t.Fatal("drag preview changed page order or selection")
	}
	a, b := bar.items[pages[0]], bar.items[pages[1]]
	if a.Rect().X != 120 || b.Rect().X != 104 || b.motion.target != 0 {
		t.Fatalf("drag must preserve its 20 DIP grab offset and begin neighbor slide: A=%v B=%v target=%g", a.Rect(), b.Rect(), b.motion.target)
	}
	bar.advanceMotion(70 * time.Millisecond)
	if a.Rect().X != 120 || b.Rect().X <= 0 || b.Rect().X >= 104 {
		t.Fatalf("neighbor jumped or dragged item lagged: A=%v B=%v", a.Rect(), b.Rect())
	}
	// The lifted item owns the overlapping hit area. Snapshot describes the
	// same back-to-front order and animated bounds used for drawing and picking.
	if target := gui.Pick(bar, geometry.Point{X: 140, Y: 20}); target != a.body {
		t.Fatalf("overlap did not hit raised tab body: %T", target)
	}
	info := bar.Snapshot()
	if info.Children[2].Text != "A" || info.Children[2].Bounds.X != 120 {
		t.Fatalf("snapshot lost paint order or animated bounds: %+v", info.Children)
	}
	dispatchTabPointer(t, d, host, events.PointerUp, 140, 20)
	if moves != 1 || !slices.Equal(view.Pages(), []*TabPage{pages[1], pages[0], pages[2]}) {
		t.Fatalf("release did not commit exactly once: moves=%d pages=%v", moves, view.Pages())
	}
	bar.advanceMotion(100 * time.Millisecond)
	bar.advanceMotion(100 * time.Millisecond)
	if a.Rect().X != 104 || b.Rect().X != 0 || bar.lifted != nil || bar.moving() || view.Current() != pages[2] {
		t.Fatal("drop did not settle or changed the retained selection")
	}
}

func TestTabDragEscapeRestoresWithoutCommit(t *testing.T) {
	bar, view, pages := dragTestBar()
	d := new(gui.EventDispatcher)
	host := &tabInputHost{root: bar}
	dispatchTabPointer(t, d, host, events.PointerDown, 20, 20)
	dispatchTabPointer(t, d, host, events.PointerMove, 30, 20)
	dispatchTabPointer(t, d, host, events.PointerMove, 140, 20)
	if err := d.DispatchEvent(host, events.KeyEvent{EventType: events.KeyDown, Key: events.KeyEscape}); err != nil {
		t.Fatal(err)
	}
	dispatchTabPointer(t, d, host, events.PointerUp, 140, 20)
	bar.advanceMotion(100 * time.Millisecond)
	bar.advanceMotion(100 * time.Millisecond)
	if !slices.Equal(view.Pages(), pages) || bar.items[pages[0]].Rect().X != 0 || bar.lifted != nil {
		t.Fatal("Escape failed to restore original tab positions")
	}
}

func TestTabDragReverseAndExternalRemoval(t *testing.T) {
	bar, view, pages := dragTestBar()
	bar.beginDrag(pages[0], geometry.Point{X: 20, Y: 20})
	bar.updateDrag(pages[0], geometry.Point{X: 140, Y: 20})
	bar.advanceMotion(40 * time.Millisecond)
	x := bar.items[pages[1]].Rect().X
	bar.updateDrag(pages[0], geometry.Point{X: 140, Y: 20})
	if bar.insertAt != 1 {
		t.Fatal("stationary pointer changed slots while neighbor was animating")
	}
	bar.updateDrag(pages[0], geometry.Point{X: 40, Y: 20})
	if bar.insertAt != 0 || bar.items[pages[1]].Rect().X != x {
		t.Fatal("reversing direction jumped the animated neighbor")
	}
	bar.advanceMotion(40 * time.Millisecond)
	if bar.items[pages[1]].Rect().X <= x {
		t.Fatal("neighbor did not animate back")
	}
	view.RemovePage(pages[0])
	if bar.dragPage != nil || bar.lifted != nil || bar.moving() {
		t.Fatal("removing dragged page left a live transition")
	}
}

func TestTabDropCallbackCanUnbindBar(t *testing.T) {
	bar, view, pages := dragTestBar()
	view.ConnectMoved(func(*TabPage, int, int) { bar.SetView(nil) })
	bar.beginDrag(pages[0], geometry.Point{X: 20, Y: 20})
	bar.updateDrag(pages[0], geometry.Point{X: 140, Y: 20})
	bar.endDrag(pages[0], geometry.Point{X: 140, Y: 20})
	if bar.View() != nil || len(bar.items) != 0 || bar.dragPage != nil || bar.lifted != nil || bar.moving() {
		t.Fatal("drop callback retained the old binding or drag state")
	}
}

func TestTabBarBlankHitPathIsPassive(t *testing.T) {
	bar, _, pages := dragTestBar()
	for _, x := range []float32{102, 206} {
		if target := gui.Pick(bar, geometry.Point{X: x, Y: 20}); target != bar.viewport {
			t.Fatalf("4 DIP gap hit a tab at x=%g: %T", x, target)
		}
	}
	target := gui.Pick(bar, geometry.Point{X: 350, Y: 20})
	if target != bar.viewport {
		t.Fatalf("blank area hit an item: %T", target)
	}
	// HeaderBar already tests its conservative controller policy in gui. This
	// asserts the composition supplied to that policy: no focus or pointer input
	// controllers on the blank path, while actual tabs remain interactive.
	for w := target; w != nil; w = w.Parent() {
		if w.Focusable() {
			t.Fatalf("blank path includes focusable %T", w)
		}
		for _, controller := range w.EventControllers() {
			if _, ok := controller.(*gui.KeyEventController); !ok {
				t.Fatalf("blank path consumes pointer input through %T", controller)
			}
		}
	}
	if !bar.items[pages[0]].body.Focusable() {
		t.Fatal("tab body lost keyboard focus")
	}
	d := new(gui.EventDispatcher)
	host := &tabInputHost{root: bar}
	closed := 0
	bar.view.ConnectCloseRequest(func(page *TabPage) {
		closed++
		if page != pages[1] {
			t.Fatal("wrong close target")
		}
	})
	// An inactive tab discloses close only after hover has been laid out.
	dispatchTabPointer(t, d, host, events.PointerMove, 188, 20)
	bar.Arrange(bar.Rect())
	dispatchTabPointer(t, d, host, events.PointerDown, 188, 20)
	dispatchTabPointer(t, d, host, events.PointerUp, 188, 20)
	if closed != 1 || bar.view.Current() != pages[0] || bar.dragPage != nil {
		t.Fatal("close target selected or dragged the tab")
	}
}

func TestTabCloseDisclosureKeepsGeometryAndSnapshot(t *testing.T) {
	bar, view, pages := dragTestBar()
	a, b := bar.items[pages[0]], bar.items[pages[1]]
	if !a.close.Visible() || b.close.Visible() || b.close.Snapshot().Visible {
		t.Fatal("only the selected tab should initially disclose close")
	}
	before := b.Measure(layout.Unbounded())
	labelRect := b.body.label.Rect()
	if target := gui.Pick(bar, geometry.Point{X: 188, Y: 20}); target != b.body {
		t.Fatalf("hidden close space must hit the body: %T", target)
	}
	d := new(gui.EventDispatcher)
	host := &tabInputHost{root: bar}
	dispatchTabPointer(t, d, host, events.PointerMove, 130, 20)
	bar.Arrange(bar.Rect())
	if !b.close.Visible() || !b.close.Snapshot().Visible || b.Measure(layout.Unbounded()) != before || b.body.label.Rect() != labelRect {
		t.Fatal("hover disclosure changed geometry or lost snapshot visibility")
	}
	if target := gui.Pick(bar, geometry.Point{X: 179, Y: 20}); target != b.close {
		t.Fatalf("disclosed close has no hit target: %T", target)
	}
	dispatchTabPointer(t, d, host, events.PointerMove, 350, 20)
	bar.Arrange(bar.Rect())
	if b.close.Visible() || b.Measure(layout.Unbounded()) != before || b.body.label.Rect() != labelRect {
		t.Fatal("leaving the inactive tab failed to hide close without shifting text")
	}
	view.SetCurrent(pages[1])
	bar.Arrange(bar.Rect())
	if !b.close.Visible() || a.close.Visible() {
		t.Fatal("selection failed to transfer close disclosure")
	}
	pages[1].SetClosable(false)
	bar.Arrange(bar.Rect())
	if b.close.Visible() || b.body.Measure(layout.Unbounded()).Width+28 != a.body.Measure(layout.Unbounded()).Width {
		t.Fatal("non-closable tab retained button or reserved close space")
	}
	pages[1].SetClosable(true)
	bar.Arrange(bar.Rect())
	if !b.close.Visible() || b.Measure(layout.Unbounded()) != before {
		t.Fatal("restoring closability did not restore button/geometry")
	}
}

type tabIndicatorSource struct {
	pixels image.Image
	calls  int
}

func (s *tabIndicatorSource) Image(int, int, gui.Color) image.Image {
	s.calls++
	return s.pixels
}

// 使用切片验证 IconSource 无须可比较；状态图标不会通过接口相等判断刷新。
type tabIndicatorSlice []image.Image

func (s tabIndicatorSlice) Image(int, int, gui.Color) image.Image { return s[0] }

func TestTabIndicatorDisclosureAndInput(t *testing.T) {
	bar, view, pages := dragTestBar()
	item := bar.items[pages[1]]
	labelRect := item.body.label.Rect()
	pages[1].SetIndicatorIcon(tabIndicatorSlice{image.NewRGBA(image.Rect(0, 0, 8, 8))})
	host := gui.NewPopover(nil, nil)
	host.SetWidget(bar)
	t.Cleanup(host.Destroy)
	focus := host.(gui.EventTarget)
	originalFocus := bar.items[pages[0]].body
	focus.SetFocusedWidget(originalFocus)
	closed := 0
	view.ConnectCloseRequest(func(p *TabPage) {
		if p != pages[1] {
			t.Fatal("状态槽位关闭了其他标签")
		}
		closed++
	})
	pointer := func(kind events.EventType, x float32) {
		t.Helper()
		buttons := events.PointerButtonLeftDown
		if kind == events.PointerUp {
			buttons = 0
		}
		if err := host.DispatchEvent(events.PointerEvent{EventType: kind, Position: geometry.Point{X: x, Y: 20},
			Button: events.PointerButtonLeft, Buttons: buttons}); err != nil {
			t.Fatal(err)
		}
	}
	check := func(glyph bool) {
		t.Helper()
		bar.Arrange(bar.Rect())
		if !item.close.Visible() || item.closeGlyph.Visible() != glyph || item.indicator.Visible() == glyph || item.body.label.Rect() != labelRect {
			t.Fatal("状态图标/叉号的显隐或标题几何错误")
		}
		if item.end.Parent() != item.close || item.end.Rect() != geometry.Rect(4, 4, 16, 16) {
			t.Fatalf("尾部槽位未复用按钮的居中区域：%+v", item.end.Rect())
		}
		info := item.Snapshot()
		if info.Attributes[TabInfoKey] != (TabInfo{Closable: true, IndicatorIcon: true}) || pages[1].Snapshot().Attributes[TabInfoKey] != info.Attributes[TabInfoKey] || info.Text != "B" {
			t.Fatal("快照丢失图标元数据或擅自解释业务状态")
		}
		if close := info.Children[1]; close.Role != gui.RoleButton || close.Name == "" || !slices.Contains(close.Actions, gui.ActionClick) {
			t.Fatal("显示自定义图标时丢失关闭名称或动作")
		}
		if _, err := json.Marshal(info); err != nil {
			t.Fatalf("快照不应暴露 IconSource：%v", err)
		}
	}
	for _, selected := range []*TabPage{pages[0], pages[1]} {
		view.SetCurrent(selected)
		pointer(events.PointerMove, 350)
		check(false) // 选中本身不覆盖状态图标。
		pointer(events.PointerMove, 130)
		check(true)
		pointer(events.PointerDown, 188)
		pointer(events.PointerMove, 350)
		check(false)
		pointer(events.PointerUp, 350)
		check(false)
		if closed != 0 || view.Current() != selected || focus.FocusedWidget() != originalFocus || bar.dragPage != nil {
			t.Fatal("取消按压改变了关闭、选择、焦点或拖动状态")
		}
	}
	if !focus.SetFocusedWidget(item.close) {
		t.Fatal("状态槽位不能通过正常焦点接口聚焦")
	}
	check(true)
	if err := host.DispatchEvent(events.KeyEvent{EventType: events.KeyDown, Key: events.KeySpace}); err != nil {
		t.Fatal(err)
	}
	if closed != 1 {
		t.Fatal("键盘未通过关闭请求激活")
	}
	focus.SetFocusedWidget(originalFocus)
	pointer(events.PointerMove, 130)
	check(true)
	pointer(events.PointerDown, 188)
	pointer(events.PointerUp, 188)
	if closed != 2 || focus.FocusedWidget() != originalFocus {
		t.Fatal("正常鼠标关闭失效或抢占焦点")
	}
	view.SetCurrent(pages[0])
	pointer(events.PointerMove, 350)
	pages[1].SetIndicatorIcon(nil)
	bar.Arrange(bar.Rect())
	if item.close.Visible() || item.indicator.Visible() || item.Snapshot().Attributes[TabInfoKey] != (TabInfo{Closable: true}) {
		t.Fatal("清除图标没有恢复未选中标签的隐藏规则")
	}
}

func TestTabIndicatorNonClosableUsesBodyInput(t *testing.T) {
	bar, view, pages := dragTestBar()
	page, item := pages[1], bar.items[pages[1]]
	page.SetClosable(false)
	bar.Arrange(bar.Rect())
	before := item.body.Measure(layout.Unbounded())
	page.SetIndicatorIcon(tabTestIcon{})
	bar.Arrange(bar.Rect())
	if item.close.Visible() || !item.indicator.Visible() || item.closeGlyph.Visible() || item.end.Parent() != item.body || item.end.Rect() != geometry.Rect(76, 12, 16, 16) {
		t.Fatal("不可关闭标签的图标未成为固定槽位的装饰")
	}
	if m := item.body.Measure(layout.Unbounded()); m.Width != before.Width+28 || m.Height != before.Height {
		t.Fatal("装饰图标未使用同一份预留空间")
	}
	info := item.indicator.Snapshot()
	if info.Role != gui.RoleImage || len(info.Actions) != 0 || info.Focusable {
		t.Fatal("装饰图标伪造了可交互语义")
	}
	dispatcher := new(gui.EventDispatcher)
	host := &tabInputHost{root: bar}
	closed := 0
	view.ConnectCloseRequest(func(*TabPage) { closed++ })
	dispatchTabPointer(t, dispatcher, host, events.PointerDown, 188, 20)
	dispatchTabPointer(t, dispatcher, host, events.PointerUp, 188, 20)
	if closed != 0 || view.Current() != page {
		t.Fatal("点装饰图标没有选择标签或误关闭")
	}
	view.SetCurrent(pages[0])
	dispatchTabPointer(t, dispatcher, host, events.PointerDown, 188, 20)
	dispatchTabPointer(t, dispatcher, host, events.PointerMove, 178, 20)
	dispatchTabPointer(t, dispatcher, host, events.PointerMove, 30, 20)
	dispatchTabPointer(t, dispatcher, host, events.PointerUp, 30, 20)
	if closed != 0 || view.Current() != pages[0] || !slices.Equal(view.Pages(), []*TabPage{pages[1], pages[0], pages[2]}) {
		t.Fatal("装饰图标未保留主体拖动排序行为")
	}
	page.SetClosable(true)
	bar.Arrange(bar.Rect())
	if item.end.Parent() != item.close || !item.close.Visible() {
		t.Fatal("切换为可关闭时没有切换槽位输入归属")
	}
	page.SetClosable(false)
	page.SetIndicatorIcon(nil)
	bar.Arrange(bar.Rect())
	if item.end.Visible() || item.body.Measure(layout.Unbounded()) != before {
		t.Fatal("清除不可关闭标签图标仍留下预留空间")
	}
}

func TestTabIndicatorAddedDuringBodyPressKeepsTarget(t *testing.T) {
	bar, view, pages := dragTestBar()
	item := bar.items[pages[1]]
	dispatcher := new(gui.EventDispatcher)
	host := &tabInputHost{root: bar}
	closed := 0
	view.ConnectCloseRequest(func(*TabPage) { closed++ })
	dispatchTabPointer(t, dispatcher, host, events.PointerDown, 188, 20)
	pages[1].SetIndicatorIcon(tabTestIcon{})
	bar.Arrange(bar.Rect())
	if item.close.Visible() || !item.indicator.Visible() {
		t.Fatal("按住主体时新增状态图标引入了关闭命中目标")
	}
	dispatchTabPointer(t, dispatcher, host, events.PointerUp, 188, 20)
	bar.Arrange(bar.Rect())
	if closed != 0 || view.Current() != pages[1] || !item.close.Visible() || !item.closeGlyph.Visible() {
		t.Fatal("新增图标后主体点击误关闭或未选择标签")
	}
}

type tabIndicatorNativeImage struct {
	graphics.Image
	destroys int
}

func (*tabIndicatorNativeImage) Size() (int, int) { return 16, 16 }
func (i *tabIndicatorNativeImage) Destroy()       { i.destroys++ }

type tabIndicatorPainter struct {
	gui.Painter
	images []*tabIndicatorNativeImage
}

func (*tabIndicatorPainter) PixelScale() float32 { return 1 }
func (p *tabIndicatorPainter) NewImage(image.Image) (graphics.Image, error) {
	i := new(tabIndicatorNativeImage)
	p.images = append(p.images, i)
	return i, nil
}
func (*tabIndicatorPainter) DrawImage(geometry.Rectangle, graphics.Image) {}

func TestTabIndicatorRefreshAndCacheIsolation(t *testing.T) {
	view := NewTabView()
	page := NewTabPage("cached", nil)
	page.SetClosable(true)
	source := &tabIndicatorSource{pixels: image.NewRGBA(image.Rect(0, 0, 16, 16))}
	page.SetIndicatorIcon(source)
	view.AppendPage(page)
	a, b := NewTabBar(), NewTabBar()
	a.SetView(view)
	b.SetView(view)
	box := gui.NewLinearBox(layout.DirectionVertical)
	box.AddChild(a)
	box.AddChild(b)
	host := gui.NewPopover(nil, nil)
	host.SetWidget(box)
	t.Cleanup(host.Destroy)
	box.Arrange(geometry.Rect(0, 0, 300, 80))
	a.Arrange(geometry.Rect(0, 0, 300, 40))
	b.Arrange(geometry.Rect(0, 40, 300, 40))
	paint := new(tabIndicatorPainter)
	a.items[page].indicator.Paint(paint)
	b.items[page].indicator.Paint(paint)
	if source.calls != 2 || len(paint.images) != 2 || a.items[page].indicator == b.items[page].indicator {
		t.Fatal("多个 TabBar 未隔离 Icon 和原生图片缓存")
	}
	icon, parent := a.items[page].indicator, a.items[page].indicator.Parent()
	for _, x := range []float32{30, 280, 30, 280} {
		if err := host.DispatchEvent(events.PointerEvent{EventType: events.PointerMove, Position: geometry.Point{X: x, Y: 20}}); err != nil {
			t.Fatal(err)
		}
		a.Arrange(a.Rect())
		icon.Paint(paint)
	}
	if source.calls != 2 || len(paint.images) != 2 || icon.Parent() != parent {
		t.Fatal("悬停切换重建图标、生成像素或上传原生图片")
	}
	page.SetIndicatorIcon(source) // 相同对象也显式刷新，原始像素未变可继续复用上传。
	if page.IndicatorIcon() != source {
		t.Fatal("属性未保存在页面上")
	}
	a.items[page].indicator.Paint(paint)
	b.items[page].indicator.Paint(paint)
	if source.calls != 4 || len(paint.images) != 2 {
		t.Fatal("相同源未刷新，或相同像素重复上传")
	}
	page.SetIndicatorIcon(nil)
	for _, img := range paint.images {
		if img.destroys != 1 {
			t.Fatal("清除源未释放每个 TabBar 自有的图片")
		}
	}
}

func TestTabHiddenClosePressSelectsEvenAcrossFrame(t *testing.T) {
	bar, view, pages := dragTestBar()
	d := new(gui.EventDispatcher)
	host := &tabInputHost{root: bar}
	closed := 0
	view.ConnectCloseRequest(func(*TabPage) { closed++ })
	// No preceding hover frame: the user has not seen a close affordance.
	dispatchTabPointer(t, d, host, events.PointerDown, 188, 20)
	bar.Arrange(bar.Rect())
	if bar.items[pages[1]].close.Visible() {
		t.Fatal("disclosed a close target under an ongoing body press")
	}
	dispatchTabPointer(t, d, host, events.PointerUp, 188, 20)
	bar.Arrange(bar.Rect())
	if closed != 0 || view.Current() != pages[1] || !bar.items[pages[1]].close.Visible() {
		t.Fatal("hidden close area must select, never close")
	}
}

func TestTabCloseDisclosurePreservesCloseFocusOnly(t *testing.T) {
	bar, _, pages := dragTestBar()
	b := bar.items[pages[1]]
	d := new(gui.EventDispatcher)
	host := &tabInputHost{root: bar}
	focus := func(widget gui.Widget) {
		host.SetFocusedWidget(widget)
		if err := d.DispatchEvent(host, events.FocusEvent{Focused: true}); err != nil {
			t.Fatal(err)
		}
		bar.Arrange(bar.Rect())
	}
	focus(b.body)
	if b.close.Visible() || !b.body.Focused() || !b.ContainsFocus() {
		t.Fatal("inactive body focus must remain without disclosing close")
	}
	// Only focus a visible button, as a keyboard user would after disclosure.
	dispatchTabPointer(t, d, host, events.PointerMove, 130, 20)
	bar.Arrange(bar.Rect())
	focus(b.close)
	dispatchTabPointer(t, d, host, events.PointerMove, 350, 20)
	bar.Arrange(bar.Rect())
	if !b.close.Visible() || !b.close.Focused() {
		t.Fatal("leaving hover hid the focused close button")
	}
	focus(b.body) // focus remains within the same item
	if b.close.Visible() || b.close.Snapshot().Visible {
		t.Fatal("moving focus back to body did not hide inactive close")
	}
}

// 使用正常事件分发和惰性宿主验证焦点来源；Software 仅作跨平台离屏像素参考。
func TestTabKeyboardFocusAppearance(t *testing.T) {
	old := gui.App
	gui.App = &separatorApp{}
	t.Cleanup(func() { gui.App = old })
	white, green := color.RGBA{255, 255, 255, 255}, color.RGBA{G: 255, A: 255}
	blue, red := color.RGBA{B: 255, A: 255}, color.RGBA{R: 255, A: 255}
	hover := color.RGBA{210, 210, 210, 255}
	rules := []style.Rule{
		style.Name("tab-item").BackgroundColor(white).BorderWidth(0).Radius(0),
		style.Name("tab-item").State(style.Hovered).BackgroundColor(hover),
		style.Name("tab-item").Part("selected").BackgroundColor(green),
		style.Name("tab-item").Part("focus").BackgroundColor(color.Transparent).BorderWidth(0),
		style.Name("tab-item").Part("focus").State(style.FocusVisible).BorderColor(blue).BorderWidth(2),
		style.Name("tab-close-button").BackgroundColor(white).BorderWidth(0).Radius(0),
		style.Name("tab-close-button").Part("focus").BackgroundColor(color.Transparent).BorderWidth(0),
		style.Name("tab-close-button").Part("focus").State(style.FocusVisible).BorderColor(red).BorderWidth(2),
	}
	for _, scale := range []float32{1, 2} {
		t.Run(fmt.Sprintf("%gx", scale), func(t *testing.T) {
			bar, view, pages := dragTestBar()
			scope := gui.NewStyleScope()
			scope.SetStyleSheet(style.Sheet(rules...))
			scope.SetChild(bar)
			host := gui.NewPopover(nil, nil)
			host.SetWidget(scope)
			t.Cleanup(host.Destroy)
			scope.Arrange(geometry.Rect(0, 0, 400, 40))
			bar.Arrange(geometry.Rect(0, 0, 400, 40))
			a, b := bar.items[pages[0]], bar.items[pages[1]]
			labelRect, bodyRect, closeRect := b.body.label.Rect(), b.body.Rect(), a.close.Rect()
			measured := b.Measure(layout.Unbounded())
			dispatch := func(e events.Event) {
				t.Helper()
				if err := host.DispatchEvent(e); err != nil {
					t.Fatal(err)
				}
				bar.Arrange(bar.Rect())
			}
			key := func(mod events.Modifiers) {
				dispatch(events.KeyEvent{EventType: events.KeyDown, Key: events.KeyTab, Modifiers: mod})
			}
			click := func(x float32) {
				dispatch(events.PointerEvent{EventType: events.PointerDown, Position: geometry.Point{X: x, Y: 20}, Button: events.PointerButtonLeft, Buttons: events.PointerButtonLeftDown})
				dispatch(events.PointerEvent{EventType: events.PointerUp, Position: geometry.Point{X: x, Y: 20}, Button: events.PointerButtonLeft})
			}
			checkBody := func(item *tabItem, edge, inside color.RGBA, width int) {
				t.Helper()
				pixels := tablePixels(t, item.Rect().Size, scale, func(p *tablePixelPainter) {
					item.Paint(p)
					item.body.Paint(p)
				})
				// 在无圆角直边和内部采样不透明预乘 sRGB；1x/2x 整数像素带无需容差。
				for x := 0; x <= width*int(scale); x++ {
					want := inside
					if x < width*int(scale) {
						want = edge
					}
					if got := pixels.RGBAAt(x, 20*int(scale)); got != want {
						t.Fatalf("主体边缘 x=%d=%v，期望 %v；FocusVisible=%v", x, got, want, item.body.FocusVisible())
					}
				}
				if got := pixels.RGBAAt(50*int(scale), 20*int(scale)); got != inside {
					t.Fatalf("焦点部件覆盖了标签底色：%v，期望 %v", got, inside)
				}
			}
			checkClose := func(item *tabItem, edge color.RGBA) {
				t.Helper()
				pixels := tablePixels(t, item.close.Rect().Size, scale, func(p *tablePixelPainter) { item.close.Paint(p) })
				if got := pixels.RGBAAt(0, 12*int(scale)); got != edge {
					t.Fatalf("关闭按钮边缘=%v，期望 %v", got, edge)
				}
			}
			click(20)
			if !a.body.Focused() || a.body.FocusVisible() {
				t.Fatal("鼠标聚焦主体不应显示键盘提示")
			}
			checkBody(a, green, green, 0)
			key(0)
			if !a.close.FocusVisible() || a.body.Focused() || !a.close.Snapshot().FocusVisible {
				t.Fatal("Tab 没有将实际焦点移到关闭按钮")
			}
			checkBody(a, green, green, 0)
			checkClose(a, red)
			key(events.ModifierShift)
			if !a.body.FocusVisible() || a.Focused() || !a.ContainsFocus() || a.Snapshot().FocusVisible || !a.body.Snapshot().FocusVisible {
				t.Fatal("主体／父项焦点归属或语义快照错误")
			}
			checkBody(a, blue, green, 2)
			checkClose(a, white)
			key(0)
			key(0)
			if !b.body.FocusVisible() || b.close.Visible() || view.Current() != pages[0] {
				t.Fatal("未选中标签的主体焦点改变了选择或关闭按钮显隐")
			}
			checkBody(b, blue, white, 2)
			dispatch(events.PointerEvent{EventType: events.PointerMove, Position: geometry.Point{X: 130, Y: 20}})
			checkBody(b, blue, hover, 2)
			focused := 0
			b.body.ConnectFocused(func(bool) { focused++ })
			click(130)
			if !b.body.Focused() || b.body.FocusVisible() || focused != 0 {
				t.Fatal("同一主体的鼠标按下未只清除提示，或重复发送焦点通知")
			}
			checkBody(b, green, green, 0)
			key(events.ModifierShift)
			key(0)
			checkBody(b, blue, green, 2)
			for _, width := range []float32{0, 3} {
				scope.SetStyleSheet(style.Sheet(append(slices.Clone(rules), style.Name("tab-item").Part("focus").State(style.FocusVisible).BorderColor(red).BorderWidth(width))...))
				checkBody(b, red, green, int(width))
			}
			if b.body.label.Rect() != labelRect || b.body.Rect() != bodyRect || b.close.Rect() != closeRect || b.Measure(layout.Unbounded()) != measured {
				t.Fatal("焦点绘制或样式覆盖改变了标签几何")
			}
			b.SetEnabled(false)
			checkBody(b, green, green, 0)
			if b.body.FocusVisible() {
				t.Fatal("禁用标签仍有键盘焦点提示")
			}
			b.SetEnabled(true)
			if b.body.Focused() {
				t.Fatal("重新启用恢复了旧焦点")
			}
			host.(gui.EventTarget).SetFocusedWidget(b.body)
			view.RemovePage(pages[1])
			if b.body.Focused() || b.body.FocusVisible() || host.(gui.EventTarget).FocusedWidget() == b.body {
				t.Fatal("卸载标签后保留了旧焦点")
			}
		})
	}
}

func TestInactiveTabCloseHidesAfterCanceledPointerPress(t *testing.T) {
	for _, tc := range []struct {
		name          string
		arrangeOnMove bool
		leaveWindow   bool
	}{
		{"移出后布局", true, false},
		{"松开后布局", false, false},
		{"移出窗口", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bar, view, pages := dragTestBar()
			item := bar.items[pages[1]]
			// 未显示的无锚点 Popover 只提供真实 GUI Root，不创建原生资源。
			host := gui.NewPopover(nil, nil)
			host.SetWidget(bar)
			t.Cleanup(host.Destroy)
			focusHost := host.(gui.EventTarget)
			originalFocus := bar.items[pages[0]].body
			if !focusHost.SetFocusedWidget(originalFocus) {
				t.Fatal("无法建立原有标签焦点")
			}
			closed := 0
			view.ConnectCloseRequest(func(page *TabPage) {
				if page != pages[1] {
					t.Fatal("关闭请求指向其他标签")
				}
				closed++
			})
			pointer := func(kind events.EventType, x, y float32) {
				t.Helper()
				buttons := events.PointerButtonLeftDown
				if kind == events.PointerUp {
					buttons = 0
				}
				if err := host.DispatchEvent(events.PointerEvent{EventType: kind,
					Position: geometry.Point{X: x, Y: y}, Button: events.PointerButtonLeft, Buttons: buttons}); err != nil {
					t.Fatal(err)
				}
			}
			labelRect := item.body.label.Rect()
			pointer(events.PointerMove, 188, 20)
			bar.Arrange(bar.Rect())
			pointer(events.PointerDown, 188, 20)
			if !item.close.Visible() || !item.close.State().Has(style.Pressed) {
				t.Fatal("未按下已显示的关闭按钮")
			}
			if tc.leaveWindow {
				pointer(events.PointerLeave, 350, 70)
			} else {
				pointer(events.PointerMove, 350, 20)
			}
			if tc.arrangeOnMove {
				bar.Arrange(bar.Rect())
				if item.close.Visible() {
					t.Fatal("移出后的布局仍保留未选中标签的关闭按钮")
				}
			}
			pointer(events.PointerUp, 350, 70)
			bar.Arrange(bar.Rect())
			if item.close.Visible() || item.close.Snapshot().Visible || item.close.State().Has(style.Pressed) || item.State().Has(style.Hovered) {
				t.Fatal("取消按压后仍有关闭按钮或按压/悬停残留")
			}
			if focusHost.FocusedWidget() != originalFocus || !originalFocus.Focused() {
				t.Fatal("关闭按钮的鼠标操作改变了原焦点")
			}
			if closed != 0 || view.Current() != pages[0] || !slices.Equal(view.Pages(), pages) || bar.dragPage != nil {
				t.Fatal("取消关闭误触发关闭、选择或排序")
			}
			if item.body.label.Rect() != labelRect || gui.Pick(bar, geometry.Point{X: 188, Y: 20}) != item.body {
				t.Fatal("关闭按钮隐藏后改变布局或仍拦截命中")
			}
			// 再次悬停并完成点击，确认取消后的下一次关闭仍只请求一次。
			pointer(events.PointerMove, 188, 20)
			bar.Arrange(bar.Rect())
			pointer(events.PointerDown, 188, 20)
			pointer(events.PointerUp, 188, 20)
			if closed != 1 || view.Current() != pages[0] || focusHost.FocusedWidget() != originalFocus {
				t.Fatal("后续关闭请求失效、重复或改变选择/焦点")
			}
		})
	}
}

func TestInactiveTabCloseHidesAfterDrag(t *testing.T) {
	for _, ending := range []string{"commit", "escape", "outside"} {
		t.Run(ending, func(t *testing.T) {
			bar, view, pages := dragTestBar()
			item := bar.items[pages[1]]
			d := new(gui.EventDispatcher)
			host := &tabInputHost{root: bar}
			closed := 0
			view.ConnectCloseRequest(func(*TabPage) { closed++ })
			dispatchTabPointer(t, d, host, events.PointerMove, 130, 20)
			bar.Arrange(bar.Rect())
			dispatchTabPointer(t, d, host, events.PointerDown, 130, 20)
			// The test host stores focus; deliver its focus notification through
			// the dispatcher, just as a real host does when focus changes.
			if err := d.DispatchEvent(host, events.FocusEvent{Focused: true}); err != nil {
				t.Fatal(err)
			}
			dispatchTabPointer(t, d, host, events.PointerMove, 120, 20)
			dispatchTabPointer(t, d, host, events.PointerMove, 30, 20)
			if bar.dragPage != pages[1] {
				t.Fatal("fixture did not start an inactive tab drag")
			}
			switch ending {
			case "escape":
				if err := d.DispatchEvent(host, events.KeyEvent{EventType: events.KeyDown, Key: events.KeyEscape}); err != nil {
					t.Fatal(err)
				}
				dispatchTabPointer(t, d, host, events.PointerUp, 30, 20)
			case "outside":
				dispatchTabPointer(t, d, host, events.PointerMove, 30, 70)
				dispatchTabPointer(t, d, host, events.PointerUp, 30, 70)
			default:
				dispatchTabPointer(t, d, host, events.PointerUp, 30, 20)
			}
			bar.advanceMotion(100 * time.Millisecond)
			bar.advanceMotion(100 * time.Millisecond)
			if err := d.DispatchEvent(host, events.PointerEvent{EventType: events.PointerMove, Position: geometry.Point{X: 350, Y: 20}}); err != nil {
				t.Fatal(err)
			}
			bar.Arrange(bar.Rect())
			want := pages
			if ending == "commit" {
				want = []*TabPage{pages[1], pages[0], pages[2]}
			}
			if !slices.Equal(view.Pages(), want) || view.Current() != pages[0] || closed != 0 {
				t.Fatal("drag changed selection, closed a page or committed the wrong order")
			}
			if !item.body.Focused() || !item.ContainsFocus() || host.FocusedWidget() != item.body {
				t.Fatal("hiding close must not clear tab focus")
			}
			if item.State().Has(style.Hovered) || item.close.Visible() || item.close.Snapshot().Visible {
				t.Fatal("inactive close stayed visible after drag and pointer leave")
			}
			point := geometry.Point{X: item.Rect().X + 84, Y: 20}
			if target := gui.Pick(bar, point); target != item.body {
				t.Fatalf("hidden close area intercepted input: %T", target)
			}
		})
	}
}

func TestTabHiddenCloseSpaceCanStartReorder(t *testing.T) {
	bar, view, pages := dragTestBar()
	d := new(gui.EventDispatcher)
	host := &tabInputHost{root: bar}
	closed := 0
	view.ConnectCloseRequest(func(*TabPage) { closed++ })
	dispatchTabPointer(t, d, host, events.PointerDown, 188, 20)
	bar.Arrange(bar.Rect())
	dispatchTabPointer(t, d, host, events.PointerMove, 178, 20)
	bar.Arrange(bar.Rect())
	dispatchTabPointer(t, d, host, events.PointerMove, 30, 20)
	dispatchTabPointer(t, d, host, events.PointerUp, 30, 20)
	if closed != 0 || view.Current() != pages[0] || !slices.Equal(view.Pages(), []*TabPage{pages[1], pages[0], pages[2]}) {
		t.Fatal("hidden close space did not behave as a draggable tab body")
	}
}

func TestTabSpacingMeasureOverflowAndReveal(t *testing.T) {
	bar, view, pages := dragTestBar()
	if width := bar.Measure(layout.Unbounded()).Width; width != 308 {
		t.Fatalf("three 100 DIP tabs plus two 4 DIP gaps measured %g", width)
	}
	// The gaps alone cause overflow: they must count in both measurement and
	// the effective scroll extent, with no extra gap after the last tab.
	bar.Arrange(geometry.Rect(0, 0, 300, 40))
	if !bar.overflow || bar.contentWidth != 308 || bar.viewportWidth != 252 {
		t.Fatalf("spacing lost in overflow: content=%g viewport=%g", bar.contentWidth, bar.viewportWidth)
	}
	view.SetCurrent(pages[2])
	bar.Arrange(geometry.Rect(0, 0, 300, 40))
	last := bar.items[pages[2]].Rect()
	if bar.scroll != 56 || last.X+last.Width != 252 {
		t.Fatalf("last tab reveal left trailing space or clipped its edge: scroll=%g last=%v", bar.scroll, last)
	}
	bar.Arrange(geometry.Rect(0, 0, 308, 40))
	if bar.overflow || bar.scroll != 0 {
		t.Fatal("exact fit should have neither arrows nor scroll offset")
	}
	for i, child := range bar.Snapshot().Children {
		if child.Bounds.X != float32(i*104) || child.Bounds.Width != 100 {
			t.Fatalf("snapshot lost spaced slot %d: %v", i, child.Bounds)
		}
	}
	view.RemovePage(pages[2])
	view.RemovePage(pages[1])
	if width := bar.Measure(layout.Unbounded()).Width; width != 100 {
		t.Fatalf("single tab acquired a trailing gap: %g", width)
	}
	view.RemovePage(pages[0])
	if width := bar.Measure(layout.Unbounded()).Width; width != 0 {
		t.Fatalf("empty strip measured %g", width)
	}
}

func TestSingleTabWithoutTransferStaysLocal(t *testing.T) {
	bar, view, pages := dragTestBar()
	view.RemovePage(pages[2])
	view.RemovePage(pages[1])
	bar.Arrange(bar.Rect())
	errors, requests := 0, 0
	bar.ConnectTransferError(func(error) { errors++ })
	bar.ConnectDetachRequest(func(*TabDetachRequest, *bool) { requests++ })
	d := new(gui.EventDispatcher)
	host := &tabInputHost{root: bar}
	dispatchTabPointer(t, d, host, events.PointerDown, 20, 20)
	dispatchTabPointer(t, d, host, events.PointerMove, 40, 20)
	dispatchTabPointer(t, d, host, events.PointerMove, 140, 70)
	if bar.dragPage != pages[0] || bar.nativeDrag != nil || errors != 0 || requests != 0 {
		t.Fatalf("single tab left local drag: page=%v errors=%d requests=%d", bar.dragPage, errors, requests)
	}
	if bar.items[pages[0]].Rect().X <= 0 {
		t.Fatal("single tab did not follow pointer")
	}
	dispatchTabPointer(t, d, host, events.PointerUp, 140, 70)
	for range 20 {
		bar.advanceMotion(50 * time.Millisecond)
	}
	if bar.dragPage != nil || bar.items[pages[0]].Rect().X != 0 || view.Current() != pages[0] || len(view.Pages()) != 1 {
		t.Fatal("single tab did not return to its original slot")
	}
}

func TestTabSpacingDragThresholdWithCompressedWidths(t *testing.T) {
	bar, _, pages := dragTestBar()
	bar.SetTabWidthRange(60, 140)
	bar.Arrange(geometry.Rect(0, 0, 308, 40)) // shrink all three slots to 100
	bar.beginDrag(pages[0], geometry.Point{X: 20, Y: 20})
	// B starts at 104, with midpoint 154. A's right edge must cross that
	// midpoint before swapping, not the old no-gap midpoint of 150.
	bar.updateDrag(pages[0], geometry.Point{X: 74, Y: 20})
	if bar.insertAt != 0 {
		t.Fatal("swapped before crossing the spaced neighbor midpoint")
	}
	bar.updateDrag(pages[0], geometry.Point{X: 75, Y: 20})
	if bar.insertAt != 1 || bar.items[pages[1]].motion.target != 0 {
		t.Fatal("did not swap after crossing the neighbor midpoint")
	}
	// B now targets x=0, midpoint 50; A stays in slot 1 until its left
	// edge crosses that midpoint in the reverse direction.
	bar.updateDrag(pages[0], geometry.Point{X: 70, Y: 20})
	if bar.insertAt != 1 {
		t.Fatal("reverse threshold included the wrong gap")
	}
	bar.updateDrag(pages[0], geometry.Point{X: 69, Y: 20})
	if bar.insertAt != 0 || bar.items[pages[1]].motion.target != 104 {
		t.Fatal("reverse crossing failed to restore spaced slots")
	}
	bar.cancelDrag()
}

// 分隔线绘制与状态。

type separatorPainter struct {
	gui.Painter
	rects []geometry.Rectangle
}

func (p *separatorPainter) FillRect(rect geometry.Rectangle, _ graphics.Brush) {
	p.rects = append(p.rects, rect)
}

type separatorApp struct {
	gui.Application
	sheet style.StyleSheet
}

func (*separatorApp) Typography() typography.Context { return nil }

func (a *separatorApp) StyleSheet() style.StyleSheet { return a.sheet }

func TestTabSeparatorStatesAndGeometry(t *testing.T) {
	old := gui.App
	app := &separatorApp{sheet: style.Sheet(append(gui.DefaultStyleRules(), widgetstyle.Rules()...)...)}
	gui.App = app
	defer func() { gui.App = old }()
	bar, view, pages := dragTestBar()
	check := func(want ...geometry.Rectangle) {
		t.Helper()
		p := new(separatorPainter)
		bar.viewport.Paint(p)
		if len(p.rects) != len(want) {
			t.Fatalf("separators=%v want=%v", p.rects, want)
		}
		for i, rect := range want {
			if p.rects[i] != rect {
				t.Fatalf("separator=%v want=%v", p.rects[i], rect)
			}
		}
	}
	check(geometry.Rect(205.5, 12, 1, 16)) // only B|C, never A|B
	if target := gui.Pick(bar, geometry.Point{X: 206, Y: 20}); target != bar.viewport {
		t.Fatal("separator changed picking")
	}
	if len(bar.Snapshot().Children) != 3 {
		t.Fatal("separator became a semantic child")
	}
	d := new(gui.EventDispatcher)
	host := &tabInputHost{root: bar}
	for _, x := range []float32{130, 230} {
		dispatchTabPointer(t, d, host, events.PointerMove, x, 20)
		check() // hovering either neighbor hides their separator
	}
	dispatchTabPointer(t, d, host, events.PointerMove, 350, 20)
	check(geometry.Rect(205.5, 12, 1, 16))
	view.SetCurrent(pages[1])
	check()
	view.SetCurrent(pages[2])
	check(geometry.Rect(101.5, 12, 1, 16))
	bar.beginDrag(pages[0], geometry.Point{X: 20, Y: 20})
	bar.updateDrag(pages[0], geometry.Point{X: 140, Y: 20})
	check()
	bar.cancelDrag()
	check() // also hidden during return animation
	bar.advanceMotion(100 * time.Millisecond)
	bar.advanceMotion(100 * time.Millisecond)
	check(geometry.Rect(101.5, 12, 1, 16))
	view.SetCurrent(pages[0])
	bar.Arrange(geometry.Rect(0, 0, 300, 40))
	bar.setScroll(56)
	bar.Arrange(bar.Rect())
	check(geometry.Rect(149.5, 12, 1, 16))
	bar.Arrange(geometry.Rect(0, 0, 300, 10))
	check(geometry.Rect(149.5, 0, 1, 10)) // short hosts cap the line height
	app.sheet = style.Sheet(style.Name("tab-bar").Part("separator").ForegroundColor(color.Transparent))
	check() // transparent style disables decoration without changing geometry
}

// 上下文菜单、目标与生命周期。

func TestTabContextMenuQueriesTargetInOrderAndMayReuseModel(t *testing.T) {
	view := NewTabView()
	a, b := NewTabPage("A", nil), NewTabPage("B", nil)
	view.AppendPage(a)
	view.AppendPage(b)
	bar := NewTabBar()
	bar.SetView(view)
	menu := gui.NewMenu()
	menu.Append("Close B", func() { view.RequestClose(b) })
	var order []int
	first := bar.ConnectContextMenu(func(page *TabPage, result *gui.MenuModel) {
		if page != b || *result != nil {
			t.Fatal("query did not start with the requested inactive page and nil model")
		}
		order = append(order, 1)
		*result = menu
	})
	second := bar.ConnectContextMenu(func(page *TabPage, result *gui.MenuModel) {
		if page != b || *result != menu {
			t.Fatal("later handler did not receive previous result")
		}
		order = append(order, 2)
		*result = nil
	})
	if bar.menuForPage(b) != nil || !slices.Equal(order, []int{1, 2}) || view.Current() != a {
		t.Fatal("query order, cancellation or selection changed")
	}
	second.Disconnect()
	if bar.menuForPage(b) != menu || bar.menuForPage(b) != menu {
		t.Fatal("a shared menu model could not be reused")
	}
	first.Disconnect()
	if bar.menuForPage(b) != nil {
		t.Fatal("disconnected handler remained active")
	}
}

func TestTabContextMenuBarsSharingViewHaveIndependentQueries(t *testing.T) {
	bar, view, pages := dragTestBar()
	other := NewTabBar()
	other.SetView(view)
	first, second := gui.NewMenu(), gui.NewMenu()
	first.Append("first", nil)
	second.Append("second", nil)
	menus := []gui.MenuModel{first, second}
	calls := [2]int{}
	bar.ConnectContextMenu(func(page *TabPage, result *gui.MenuModel) {
		if page != pages[1] {
			t.Fatal("first bar queried the wrong page")
		}
		calls[0]++
		*result = menus[0]
	})
	other.ConnectContextMenu(func(page *TabPage, result *gui.MenuModel) {
		if page != pages[1] {
			t.Fatal("second bar queried the wrong page")
		}
		calls[1]++
		*result = menus[1]
	})
	if bar.menuForPage(pages[1]) != menus[0] || calls != [2]int{1, 0} {
		t.Fatal("first bar invoked or used another bar's provider")
	}
	if other.menuForPage(pages[1]) != menus[1] || calls != [2]int{1, 1} || view.Current() != pages[0] {
		t.Fatal("second bar shared another bar's menu or changed selection")
	}
	bar.SetView(nil)
	if bar.menuForPage(pages[1]) != nil || other.menuForPage(pages[1]) != menus[1] || calls != [2]int{1, 2} {
		t.Fatal("unbinding one bar invalidated another bar's provider")
	}
}

func TestTabContextMenuAndCloseRejectInvalidatedPages(t *testing.T) {
	for _, change := range []string{"remove", "transfer"} {
		t.Run(change, func(t *testing.T) {
			view, target := NewTabView(), NewTabView()
			page := NewTabPage("page", nil)
			page.SetClosable(true)
			view.AppendPage(page)
			bar := NewTabBar()
			bar.SetView(view)
			owner := gui.NewPopover(nil, nil)
			owner.SetWidget(view)
			defer owner.Destroy()
			invalidate := func() {
				switch change {
				case "remove":
					view.RemovePage(page)
				case "transfer":
					if err := view.TransferPage(page, target, 0); err != nil {
						t.Fatal(err)
					}
				}
			}
			later := 0
			bar.ConnectContextMenu(func(_ *TabPage, result *gui.MenuModel) {
				menu := gui.NewMenu()
				menu.Append("unused", nil)
				*result = menu
				invalidate()
			})
			bar.ConnectContextMenu(func(*TabPage, *gui.MenuModel) { later++ })
			if bar.menuForPage(page) != nil || later != 0 {
				t.Fatal("query returned a stale menu or invoked a handler after invalidation")
			}
			view.ConnectCloseRequest(func(*TabPage) { later++ })
			view.RequestClose(page)
			if later != 0 {
				t.Fatal("stale page sent a close request")
			}
		})
	}
}

func TestTabContextMenuPointerUsesActualTabNotCurrentOrBlank(t *testing.T) {
	bar, view, pages := dragTestBar()
	var queries []*TabPage
	bar.ConnectContextMenu(func(page *TabPage, _ *gui.MenuModel) { queries = append(queries, page) })
	closed := 0
	view.ConnectCloseRequest(func(*TabPage) { closed++ })
	d := new(gui.EventDispatcher)
	host := &tabInputHost{root: bar}
	for _, x := range []float32{130, 102, 350, 85} {
		if err := d.DispatchEvent(host, events.PointerEvent{
			EventType: events.PointerDown, Button: events.PointerButtonRight,
			Position: geometry.Point{X: x, Y: 20}, Buttons: events.PointerButtonRightDown,
		}); err != nil {
			t.Fatal(err)
		}
		if err := d.DispatchEvent(host, events.PointerEvent{
			EventType: events.PointerUp, Button: events.PointerButtonRight,
			Position: geometry.Point{X: x, Y: 20},
		}); err != nil {
			t.Fatal(err)
		}
	}
	// B body, gaps/blank ignored, then A's visible close button.
	if !slices.Equal(queries, []*TabPage{pages[1], pages[0]}) || view.Current() != pages[0] ||
		closed != 0 || bar.dragPage != nil || bar.contextMenu != nil {
		t.Fatal("secondary click selected/closed/dragged a page or consumed blank caption space")
	}
	if info := bar.Snapshot(); len(info.Children) != 3 || info.Children[1].Text != "B" || info.Children[1].Selected {
		t.Fatal("context query changed tab snapshot")
	}
}

func TestTabContextMenuPresentationFailureAndRebinding(t *testing.T) {
	bar, _, pages := dragTestBar()
	menu := gui.NewMenu()
	menu.Append("action", nil)
	bar.ConnectContextMenu(func(_ *TabPage, result *gui.MenuModel) { *result = menu })
	errors := 0
	bar.ConnectContextMenuError(func(err error) {
		if err == nil {
			t.Fatal("nil presentation error")
		}
		errors++
	})
	// An unmounted anchor cannot create a native popup; no desktop is involved.
	bar.showContextMenu(pages[1], geometry.Point{X: 130, Y: 20})
	if errors != 1 || bar.menuPage != nil || bar.contextMenu.Visible() || bar.contextMenu.Menu() != nil {
		t.Fatal("presentation failure retained page/model or was not reported once")
	}
	bar.ConnectContextMenu(func(*TabPage, *gui.MenuModel) { bar.SetView(nil) })
	later := 0
	bar.ConnectContextMenu(func(*TabPage, *gui.MenuModel) { later++ })
	bar.showContextMenu(pages[1], geometry.Point{X: 130, Y: 20})
	if errors != 1 || bar.View() != nil || bar.menuPage != nil || later != 0 {
		t.Fatal("query continued after callback unbound its bar")
	}
}

func TestTabContextMenuEmptyModelAndDragDoNotCreatePopup(t *testing.T) {
	bar, _, pages := dragTestBar()
	calls := 0
	bar.ConnectContextMenu(func(_ *TabPage, result *gui.MenuModel) {
		calls++
		*result = gui.NewMenu()
	})
	bar.showContextMenu(pages[0], geometry.Point{})
	bar.beginDrag(pages[0], geometry.Point{X: 20, Y: 20})
	bar.showContextMenu(pages[0], geometry.Point{})
	if calls != 1 || bar.contextMenu != nil {
		t.Fatal("empty model created popup or active drag started a query")
	}
}

func TestTabContextMenuNestedQuerySupersedesOuterQuery(t *testing.T) {
	bar, _, pages := dragTestBar()
	queries, failures := 0, 0
	bar.ConnectContextMenu(func(page *TabPage, result *gui.MenuModel) {
		queries++
		menu := gui.NewMenu()
		menu.Append(page.Title(), nil)
		*result = menu
		if page == pages[0] {
			bar.showContextMenu(pages[1], geometry.Point{})
		}
	})
	bar.ConnectContextMenuError(func(error) { failures++ })
	bar.showContextMenu(pages[0], geometry.Point{})
	if queries != 2 || failures != 1 || bar.menuPage != nil || bar.contextMenu.Menu() != nil {
		t.Fatal("outer query replaced or presented after the nested query")
	}
}

func TestTabContextMenuCoordinatesAndKeyboardTarget(t *testing.T) {
	bar, view, pages := dragTestBar()
	bar.viewport.Arrange(geometry.Rect(24, 0, 200, 40))
	item := bar.items[pages[1]]
	item.Arrange(geometry.Rect(-30, 0, 100, 40))
	if got := item.contextMenuPosition(geometry.Point{X: 16, Y: 12}); got != (geometry.Point{X: 10, Y: 12}) {
		t.Fatalf("scrolled tab-local point not converted to bar DIP: %v", got)
	}
	owner := gui.NewPopover(nil, nil)
	owner.SetWidget(bar)
	defer owner.Destroy()
	host := owner.(gui.EventTarget)
	host.SetFocusedWidget(item.body)
	var requested *TabPage
	bar.ConnectContextMenu(func(page *TabPage, _ *gui.MenuModel) { requested = page })
	d := new(gui.EventDispatcher)
	if err := d.DispatchEvent(host, events.FocusEvent{Focused: true}); err != nil {
		t.Fatal(err)
	}
	if err := d.DispatchEvent(host, events.KeyEvent{EventType: events.KeyDown, Key: events.KeyF10, Modifiers: events.ModifierShift}); err != nil {
		t.Fatal(err)
	}
	if requested != pages[1] || view.Current() != pages[0] {
		t.Fatal("keyboard menu used selection instead of focused tab")
	}
}

func TestTabContextMenuQueryCannotOutliveBarMount(t *testing.T) {
	bar, _, pages := dragTestBar()
	owner := gui.NewPopover(nil, nil)
	owner.SetWidget(bar)
	defer owner.Destroy()
	bar.ConnectContextMenu(func(_ *TabPage, result *gui.MenuModel) {
		menu := gui.NewMenu()
		menu.Append("unused", nil)
		*result = menu
		owner.SetWidget(nil)
	})
	later := 0
	bar.ConnectContextMenu(func(*TabPage, *gui.MenuModel) { later++ })
	failures := 0
	bar.ConnectContextMenuError(func(error) { failures++ })
	bar.showContextMenu(pages[0], geometry.Point{})
	if bar.Root() != nil || bar.contextMenu != nil || failures != 0 || later != 0 {
		t.Fatal("unmounted bar continued the old query")
	}
}

func TestTabBarTouchPansWithoutMouseReorder(t *testing.T) {
	bar, view, pages := dragTestBar()
	bar.Arrange(geometry.Rect(0, 0, 180, 40))
	host := &tabInputHost{root: bar}
	d := new(gui.EventDispatcher)
	dispatch := func(id events.PointerID, kind events.EventType, x float32) {
		t.Helper()
		if err := d.DispatchEvent(host, events.PointerEvent{PointerType: events.PointerTypeTouch, ID: id, EventType: kind, Position: geometry.Point{X: x, Y: 20}}); err != nil {
			t.Fatal(err)
		}
	}
	dispatch(1, events.PointerDown, 80)
	dispatch(1, events.PointerMove, 45)
	dispatch(1, events.PointerUp, 45)
	if bar.scroll <= 0 || bar.dragPage != nil || !slices.Equal(view.Pages(), pages) {
		t.Fatal("手指滑动启动重排或没有滚动", bar.scroll, bar.dragPage)
	}
}

func TestTabBarTouchUsesHostCoordinatesAcrossLayout(t *testing.T) {
	bar, _, _ := dragTestBar()
	bar.Arrange(geometry.Rect(20, 30, 180, 40))
	host, d := &tabInputHost{root: bar}, new(gui.EventDispatcher)
	dispatch := func(kind events.EventType, x float32) {
		t.Helper()
		if err := d.DispatchEvent(host, events.PointerEvent{PointerType: events.PointerTypeTouch, ID: 1, EventType: kind, Position: geometry.Point{X: x, Y: 50}}); err != nil {
			t.Fatal(err)
		}
	}
	dispatch(events.PointerDown, 100)
	bar.Arrange(geometry.Rect(40, 30, 180, 40))
	dispatch(events.PointerMove, 65)
	if bar.scroll != 35 {
		t.Fatal("把布局移动混入手指位移", bar.scroll)
	}
	dispatch(events.PointerUp, 65)
}
