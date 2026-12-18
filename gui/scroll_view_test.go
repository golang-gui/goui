package gui

import (
	"errors"
	"fmt"
	"image/color"
	"math"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/graphics/software"
	"github.com/golang-gui/goui/style"
)

func TestScrollViewCoupledBarsAndResize(t *testing.T) {
	for _, size := range []geometry.Size{{Width: 96, Height: 200}, {Width: 200, Height: 96}} {
		sv := NewScrollView()
		sv.SetChild(&mockWidget{size: size})
		sv.Measure(layout.Tight(geometry.Size{Width: 100, Height: 100}))
		sv.Arrange(geometry.Rect(0, 0, 100, 100))
		if !sv.vbar.Visible() || !sv.hbar.Visible() || sv.viewport.Rect() != geometry.Rect(0, 0, 92, 92) {
			t.Fatalf("bar-induced overflow not resolved: size=%v viewport=%v", size, sv.viewport.Rect())
		}
		info := sv.Snapshot()
		if info.MaxScrollX != size.Width-92 || info.MaxScrollY != size.Height-92 {
			t.Fatalf("snapshot ranges disagree with viewport: %+v", info)
		}
		sv.SetScrollX(1000)
		sv.SetScrollY(1000)
		sv.Arrange(geometry.Rect(0, 0, 220, 220))
		if sv.hbar.Visible() || sv.vbar.Visible() || sv.ScrollX() != 0 || sv.ScrollY() != 0 || sv.viewport.Rect() != geometry.Rect(0, 0, 220, 220) {
			t.Fatal("old bars or offsets survived a larger allocation")
		}
	}
}

// 独立列出 DIP 几何，不用被测占位函数生成预期；Measure 不能发布新几何。
func TestScrollViewBarOptionsGeometry(t *testing.T) {
	customH := ScrollBarOptions{Thickness: 10, ThumbThickness: 6, Spacing: 3}
	customV := ScrollBarOptions{Thickness: 20, ThumbThickness: 8, Spacing: 4}
	for _, tc := range []struct {
		name      string
		h, v      ScrollBarOptions
		direction ScrollDirection
		content   geometry.Size
		want      ScrollGeometry
		maximum   geometry.Point
	}{
		{"默认", ScrollBarOptions{}, ScrollBarOptions{}, ScrollBoth, geometry.Size{Width: 200, Height: 300},
			ScrollGeometry{geometry.Rect(0, 0, 92, 92), geometry.Rect(0, 92, 92, 8), geometry.Rect(92, 0, 8, 92), geometry.Rect(92, 92, 8, 8)}, geometry.Point{X: 108, Y: 208}},
		{"两轴独立厚度和间距", customH, customV, ScrollBoth, geometry.Size{Width: 200, Height: 300},
			ScrollGeometry{geometry.Rect(0, 0, 76, 87), geometry.Rect(0, 90, 76, 10), geometry.Rect(80, 0, 20, 87), geometry.Rect(80, 90, 20, 10)}, geometry.Point{X: 124, Y: 213}},
		{"隐藏不禁止滚动", ScrollBarOptions{Policy: ScrollBarHidden, Spacing: 20}, ScrollBarOptions{Policy: ScrollBarHidden, Spacing: 20}, ScrollBoth, geometry.Size{Width: 200, Height: 300},
			ScrollGeometry{Viewport: geometry.Rect(0, 0, 100, 100)}, geometry.Point{X: 100, Y: 200}},
		{"无范围仍占位", ScrollBarOptions{Policy: ScrollBarAlways}, ScrollBarOptions{Policy: ScrollBarAlways}, ScrollBoth, geometry.Size{Width: 20, Height: 20},
			ScrollGeometry{geometry.Rect(0, 0, 92, 92), geometry.Rect(0, 92, 92, 8), geometry.Rect(92, 0, 8, 92), geometry.Rect(92, 92, 8, 8)}, geometry.Point{}},
		{"Always迫使另一轴溢出", ScrollBarOptions{Policy: ScrollBarAlways}, ScrollBarOptions{}, ScrollBoth, geometry.Size{Width: 80, Height: 95},
			ScrollGeometry{geometry.Rect(0, 0, 92, 92), geometry.Rect(0, 92, 92, 8), geometry.Rect(92, 0, 8, 92), geometry.Rect(92, 92, 8, 8)}, geometry.Point{Y: 3}},
		{"禁止轴优先于Always", ScrollBarOptions{Policy: ScrollBarAlways}, ScrollBarOptions{}, ScrollVertical, geometry.Size{Width: 200, Height: 300},
			ScrollGeometry{Viewport: geometry.Rect(0, 0, 92, 100), VScrollBar: geometry.Rect(92, 0, 8, 100)}, geometry.Point{Y: 200}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sv := NewScrollView()
			sv.SetHScrollBarOptions(tc.h)
			sv.SetVScrollBarOptions(tc.v)
			sv.SetDirection(tc.direction)
			sv.SetChild(&mockWidget{size: tc.content})
			sv.Measure(layout.Tight(geometry.Size{Width: 100, Height: 100}))
			sv.Arrange(geometry.Rect(7, 9, 100, 100))
			info := sv.Snapshot()
			if got := sv.ScrollGeometry(); got != tc.want || sv.viewport.Rect() != tc.want.Viewport || sv.hbar.Rect() != tc.want.HScrollBar || sv.vbar.Rect() != tc.want.VScrollBar {
				t.Fatalf("布局=%+v，预期=%+v", got, tc.want)
			}
			if info.MaxScrollX != tc.maximum.X || info.MaxScrollY != tc.maximum.Y || len(info.Children) != 1 {
				t.Fatalf("范围或业务子树错误：%+v", info)
			}
			sv.Measure(layout.Loose(geometry.Size{Width: 25, Height: 31}))
			if sv.ScrollGeometry() != tc.want || sv.Snapshot().MaxScrollX != tc.maximum.X || sv.Snapshot().MaxScrollY != tc.maximum.Y {
				t.Fatal("独立测量覆盖了排列后的几何或范围")
			}
		})
	}
}

func TestScrollViewBarOptionsNormalizeAndClamp(t *testing.T) {
	sv := NewScrollView()
	sv.SetHScrollBarOptions(ScrollBarOptions{Policy: 255, Thickness: float32(math.NaN()), ThumbThickness: float32(math.Inf(1)), Spacing: -3})
	want := ScrollBarOptions{Thickness: 8, ThumbThickness: 8}
	if sv.HScrollBarOptions() != want || sv.VScrollBarOptions() != want {
		t.Fatalf("默认或非法输入未归一化：%+v / %+v", sv.HScrollBarOptions(), sv.VScrollBarOptions())
	}
	options := ScrollBarOptions{Policy: ScrollBarAlways, Thickness: 20, ThumbThickness: 30, Spacing: 40}
	sv.SetHScrollBarOptions(options)
	sv.SetVScrollBarOptions(options)
	for _, size := range []geometry.Size{{}, {Width: 5, Height: 4}, {Width: 50, Height: 60}} {
		sv.Arrange(geometry.Rectangle{Size: size})
		g := sv.ScrollGeometry()
		for _, r := range []geometry.Rectangle{g.Viewport, g.HScrollBar, g.VScrollBar, g.Corner} {
			if r.Width < 0 || r.Height < 0 || r.X < 0 || r.Y < 0 || r.X+r.Width > size.Width || r.Y+r.Height > size.Height {
				t.Fatalf("极小布局越界：size=%v geometry=%+v", size, g)
			}
		}
	}
	if sv.HScrollBarOptions() != options || sv.VScrollBarOptions() != options {
		t.Fatal("父布局钳制改写了期望配置")
	}
	sv.Arrange(geometry.Rect(0, 0, 5, 4))
	if sv.ScrollGeometry().Corner != geometry.Rect(0, 0, 5, 4) {
		t.Fatal("极小分配没有先保留条厚，再钳制间距")
	}
}

func TestScrollViewHiddenBarsKeepInputAndReveal(t *testing.T) {
	sv := NewScrollView()
	content := &mockWidget{size: geometry.Size{Width: 500, Height: 500}}
	field := newTestWidget()
	field.SetFocusable(true)
	content.WidgetBase.AddChild(content, field)
	field.Arrange(geometry.Rect(480, 480, 8, 8))
	sv.SetChild(content)
	sv.SetHScrollBarOptions(ScrollBarOptions{Policy: ScrollBarHidden})
	sv.SetVScrollBarOptions(ScrollBarOptions{Policy: ScrollBarHidden})
	win := testWindowWithSurface(&window{})
	win.SetWidget(sv)
	defer win.Destroy()
	sv.Arrange(geometry.Rect(0, 0, 100, 100))
	if err := win.DispatchEvent(events.WheelEvent{Position: geometry.Point{X: 10, Y: 10}, DeltaX: 20, DeltaY: 30, Mode: events.WheelDeltaPixel}); err != nil {
		t.Fatal(err)
	}
	if sv.ScrollX() != 20 || sv.ScrollY() != 30 {
		t.Fatal("隐藏条禁止了滚轮")
	}
	if err := win.DispatchEvent(shortcutPress(events.KeyTab, 0)); err != nil {
		t.Fatal(err)
	}
	if win.FocusedWidget() != field || sv.ScrollX() != 388 || sv.ScrollY() != 388 {
		t.Fatal("隐藏条阻止了键盘焦点的可见请求")
	}
	sv.ScrollIntoView(geometry.Rect(499, 499, 1, 1))
	if sv.ScrollX() != 400 || sv.ScrollY() != 400 || sv.hbar.Visible() || sv.vbar.Visible() {
		t.Fatal("隐藏条影响了末端 Reveal 或重新占位")
	}
}

func TestScrollViewOptionsCancelActiveBarDrag(t *testing.T) {
	sv := NewScrollView()
	// 显式留出两侧各2 DIP，继续验证滑块外的轨道带可以抓取并取消。
	sv.SetVScrollBarOptions(ScrollBarOptions{Thickness: 12})
	sv.SetChild(&mockWidget{size: geometry.Size{Width: 500, Height: 500}})
	win := testWindowWithSurface(&window{})
	win.SetWidget(sv)
	defer win.Destroy()
	sv.Arrange(geometry.Rect(0, 0, 100, 100))
	editorPointer(t, win, events.PointerDown, geometry.Point{X: 89, Y: 5}, 0)
	if !sv.vbar.State().Has(style.Pressed) {
		t.Fatal("未在滑块留白带开始拖动")
	}
	sv.SetVScrollBarOptions(ScrollBarOptions{Thickness: 20, Spacing: 4})
	if sv.vbar.State().Has(style.Pressed) {
		t.Fatal("配置变化保留了旧拖动")
	}
	before := sv.ScrollY()
	sv.Arrange(sv.Rect())
	editorPointer(t, win, events.PointerMove, geometry.Point{X: 89, Y: 60}, 0)
	editorPointer(t, win, events.PointerUp, geometry.Point{X: 89, Y: 60}, 0)
	if sv.ScrollY() != before {
		t.Fatal("已取消手势继续修改滚动位置")
	}
}

// Always 预留的条宽必须参与自然高度测量，不能先按整宽换行再挤出新溢出。
func TestScrollViewAlwaysBarMeasuresReducedCrossAxis(t *testing.T) {
	sv := NewScrollView()
	sv.SetDirection(ScrollVertical)
	sv.SetVScrollBarOptions(ScrollBarOptions{Policy: ScrollBarAlways, Thickness: 16, Spacing: 4})
	sv.SetChild(&responsiveScrollWidget{length: 400})
	if got := sv.Measure(layout.Loose(geometry.Size{Width: 100, Height: 300})).Size; got != (geometry.Size{Width: 100, Height: 100}) {
		t.Fatalf("预留20 DIP后应按80 DIP宽度测量五行，得到%v", got)
	}
	content := &responsiveScrollWidget{length: 400}
	sv.SetChild(content)
	sv.SetVScrollBarOptions(ScrollBarOptions{Policy: ScrollBarAlways, Thickness: 96, Spacing: 128})
	if got := sv.Measure(layout.Unbounded()).Size; got != (geometry.Size{Width: 624, Height: 20}) {
		t.Fatalf("无界自然宽度应包含224 DIP槽位，得到%v", got)
	}
	for _, c := range content.constraints {
		if c.Max.Width != layout.Inf {
			t.Fatalf("槽位扣减破坏了无界约束：%+v", c)
		}
	}
}

// responsiveScrollWidget models wrapping without fonts or a desktop. Its
// natural text extent is 400 DIP; each wrapped line/column takes 20 DIP.
type responsiveScrollWidget struct {
	WidgetBase
	horizontal  bool
	length      float32
	constraints []layout.Constraint
}

func (w *responsiveScrollWidget) Measure(c layout.Constraint) layout.Measurement {
	w.constraints = append(w.constraints, c)
	cross := c.Max.Width
	if w.horizontal {
		cross = c.Max.Height
	}
	cross = min(w.length, cross)
	lines := float32(1)
	if cross > 0 {
		lines = float32(math.Ceil(float64(w.length / cross)))
	}
	size := geometry.Size{Width: cross, Height: 20 * lines}
	if w.horizontal {
		size.Width, size.Height = size.Height, size.Width
	}
	return layout.Measured(size).Constrain(c)
}

func TestScrollViewSingleAxisMeasuresActualViewport(t *testing.T) {
	for _, direction := range []ScrollDirection{ScrollVertical, ScrollHorizontal} {
		horizontal := direction == ScrollHorizontal
		sv := NewScrollView()
		sv.SetDirection(direction)
		content := &responsiveScrollWidget{length: 400, horizontal: horizontal}
		sv.SetChild(content)
		size := geometry.Size{Width: 100, Height: 60}
		if horizontal {
			size.Width, size.Height = size.Height, size.Width
		}
		sv.Measure(layout.Tight(size))
		sv.Arrange(geometry.Rectangle{Size: size})
		wantContent, wantArea := geometry.Size{Width: 92, Height: 100}, geometry.Size{Width: 92, Height: 60}
		if horizontal {
			wantContent.Width, wantContent.Height = wantContent.Height, wantContent.Width
			wantArea.Width, wantArea.Height = wantArea.Height, wantArea.Width
		}
		if content.Rect().Size != wantContent || sv.viewport.Rect().Size != wantArea || sv.vbar.Visible() == horizontal || sv.hbar.Visible() != horizontal {
			t.Fatalf("single-axis layout: direction=%v content=%v viewport=%v", direction, content.Rect(), sv.viewport.Rect())
		}
		last := content.constraints[len(content.constraints)-1]
		if !horizontal && (last.Min.Width != 92 || last.Max.Width != 92 || last.Max.Height != layout.Inf) ||
			horizontal && (last.Min.Height != 92 || last.Max.Height != 92 || last.Max.Width != layout.Inf) {
			t.Fatalf("not measured at bar-reduced cross extent: %+v", last)
		}
		// Reveal requests, including an overflowing cross-axis rectangle, may
		// only move the configured axis. The visible end is 100 - 60 = 40.
		sv.ScrollIntoView(geometry.Rect(200, 200, 1, 1))
		if !horizontal && (sv.ScrollX() != 0 || sv.ScrollY() != 40) || horizontal && (sv.ScrollX() != 40 || sv.ScrollY() != 0) {
			t.Fatalf("reveal ignored direction: %g/%g", sv.ScrollX(), sv.ScrollY())
		}
		content.length = 60
		sv.Arrange(geometry.Rectangle{Size: size})
		if sv.hbar.Visible() || sv.vbar.Visible() || sv.ScrollX() != 0 || sv.ScrollY() != 0 {
			t.Fatal("content shrink retained scrollbar or offset")
		}
		// Short content fills only the cross axis, not the scrolling axis.
		want := geometry.Size{Width: 100, Height: 20}
		if horizontal {
			want.Width, want.Height = want.Height, want.Width
		}
		if content.Rect().Size != want {
			t.Fatalf("short content stretched along the scrolling axis: %v", content.Rect())
		}
	}
}

// Measure 可以被父布局或状态样式比较单独调用，不能覆盖已排列的范围。
// 400 DIP 内容每行/列 20 DIP；长内容的交叉轴须始终扣除 8 DIP 滚动条。
func TestScrollViewRemeasurePreservesArrangedGeometry(t *testing.T) {
	for _, direction := range []ScrollDirection{ScrollVertical, ScrollHorizontal} {
		t.Run(map[ScrollDirection]string{ScrollVertical: "vertical", ScrollHorizontal: "horizontal"}[direction], func(t *testing.T) {
			horizontal := direction == ScrollHorizontal
			sv := NewScrollView()
			sv.SetDirection(direction)
			content := &responsiveScrollWidget{length: 400, horizontal: horizontal}
			sv.SetChild(content)
			for _, cross := range []float32{100, 120, 80, 400, 100} {
				size := geometry.Size{Width: cross, Height: 60}
				area := size
				if cross < 400 {
					area.Width -= 8
				}
				extent := geometry.Size{Width: area.Width, Height: 20 * float32(math.Ceil(400/float64(area.Width)))}
				if horizontal {
					size.Width, size.Height = size.Height, size.Width
					area.Width, area.Height = area.Height, area.Width
					extent.Width, extent.Height = extent.Height, extent.Width
				}
				sv.Measure(layout.Tight(size))
				sv.Arrange(geometry.Rectangle{Size: size})
				if content.Rect().Size != extent || sv.viewport.Rect().Size != area {
					t.Fatalf("初次排列尺寸错误：content=%v viewport=%v，预期 %v / %v", content.Rect(), sv.viewport.Rect(), extent, area)
				}
				before := sv.Snapshot()
				viewport, vbar, hbar := sv.viewport.Rect(), sv.vbar.Rect(), sv.hbar.Rect()
				for _, c := range []layout.Constraint{layout.Tight(size), layout.Loose(geometry.Size{Width: 800, Height: 500}), layout.Unbounded()} {
					sv.Measure(c)
					if sv.contentWidth != extent.Width || sv.contentHeight != extent.Height {
						t.Fatalf("重测覆盖了已排列内容尺寸：%g×%g，预期 %v，约束 %v", sv.contentWidth, sv.contentHeight, extent, c)
					}
					if after := sv.Snapshot(); after.MaxScrollX != before.MaxScrollX || after.MaxScrollY != before.MaxScrollY {
						t.Fatalf("重测改变了快照滚动范围：%g/%g -> %g/%g", before.MaxScrollX, before.MaxScrollY, after.MaxScrollX, after.MaxScrollY)
					}
					if horizontal {
						sv.SetScrollX(sv.ScrollX() + 10)
					} else {
						sv.SetScrollY(sv.ScrollY() + 10)
					}
					if content.Rect().Size != extent || sv.viewport.Rect() != viewport || sv.vbar.Rect() != vbar || sv.hbar.Rect() != hbar {
						t.Fatalf("重测后滚动改变了尺寸或滚动条占位：content=%v viewport=%v", content.Rect(), sv.viewport.Rect())
					}
				}
			}
		})
	}
}

func TestScrollViewDirectionOffsetsWheelAndSnapshot(t *testing.T) {
	sv := NewScrollView()
	sv.SetChild(&mockWidget{size: geometry.Size{Width: 500, Height: 500}})
	sv.Arrange(geometry.Rect(0, 0, 100, 100))
	sv.SetScrollX(20)
	sv.SetScrollY(30)
	sv.SetDirection(ScrollVertical)
	if sv.ScrollX() != 0 || sv.ScrollY() != 30 {
		t.Fatal("direction change did not reset just the disabled offset")
	}
	sv.Arrange(sv.Rect())
	sv.SetScrollX(50)
	win := testWindowWithSurface(&window{})
	win.SetWidget(sv)
	defer win.Destroy()
	_ = win.DispatchEvent(events.WheelEvent{Position: geometry.Point{X: 20, Y: 20}, DeltaX: 40, DeltaY: 10, Mode: events.WheelDeltaPixel})
	info := sv.Snapshot()
	if sv.ScrollX() != 0 || sv.ScrollY() != 40 || info.MaxScrollX != 0 || sv.hbar.Visible() {
		t.Fatal("vertical mode accepted horizontal input or exposed a disabled range")
	}
	sv.SetDirection(ScrollHorizontal)
	sv.Arrange(sv.Rect())
	sv.SetScrollY(50)
	_ = win.DispatchEvent(events.WheelEvent{Position: geometry.Point{X: 20, Y: 20}, DeltaY: 10, Modifiers: events.ModifierShift, Mode: events.WheelDeltaPixel})
	info = sv.Snapshot()
	if sv.ScrollX() != 10 || sv.ScrollY() != 0 || info.MaxScrollY != 0 || sv.vbar.Visible() {
		t.Fatal("horizontal mode did not honor Shift-wheel or exposed a disabled range")
	}
	sv.SetDirection(255)
	if sv.Direction() != ScrollBoth {
		t.Fatal("invalid direction was not normalized")
	}
}

func TestScrollViewUnboundedCrossAxisAndOwnMaximum(t *testing.T) {
	sv := NewScrollView()
	sv.SetDirection(ScrollVertical)
	content := &responsiveScrollWidget{length: 400}
	sv.SetChild(content)
	if got := sv.Measure(layout.Unbounded()).Size; got != (geometry.Size{Width: 400, Height: 20}) {
		t.Fatalf("unbounded viewport invented a cross size: %v", got)
	}
	sv.SetMaxSize(geometry.Size{Width: 100})
	// 最大外宽100，Auto纵条占8，最后一次换行测量必须使用92。
	content.constraints = nil
	if got := sv.Measure(layout.Loose(geometry.Size{Width: 200, Height: 60})).Width; got != 100 || content.constraints[0].Max.Width != 100 || content.constraints[len(content.constraints)-1].Max.Width != 92 {
		t.Fatalf("own maximum did not reach content measurement: width=%g", got)
	}
}

func TestScrollViewTinyAllocationAndClear(t *testing.T) {
	sv := NewScrollView()
	sv.SetChild(&mockWidget{size: geometry.Size{Width: 200, Height: 200}})
	for _, size := range []geometry.Size{{}, {Width: 3, Height: 4}, {Width: 8, Height: 8}} {
		sv.Arrange(geometry.Rectangle{Size: size})
		for _, r := range []geometry.Rectangle{sv.viewport.Rect(), sv.vbar.Rect(), sv.hbar.Rect()} {
			if r.X < 0 || r.Y < 0 || r.Width < 0 || r.Height < 0 || r.X+r.Width > size.Width || r.Y+r.Height > size.Height {
				t.Fatalf("structural allocation outside tiny viewport %v: %v", size, r)
			}
		}
	}
	sv.SetChild(nil)
	sv.Arrange(sv.Rect())
	info := sv.Snapshot()
	if info.MaxScrollX != 0 || info.MaxScrollY != 0 || sv.hbar.Visible() || sv.vbar.Visible() {
		t.Fatal("cleared child retained its extent")
	}
}

type extentScrollContent struct {
	WidgetBase
	size      geometry.Size
	discover  geometry.Size
	viewports []geometry.Size
}

func (w *extentScrollContent) ContentSize() geometry.Size { return w.size }

func (w *extentScrollContent) LayoutVisible(viewport geometry.Size, offset geometry.Point) {
	w.viewports = append(w.viewports, viewport)
	if w.discover != (geometry.Size{}) {
		w.size, w.discover = w.discover, geometry.Size{}
	}
}

func TestScrollViewVirtualExtentAndDisabledAxis(t *testing.T) {
	sv := NewScrollView()
	content := &extentScrollContent{discover: geometry.Size{Width: 96, Height: 200}}
	sv.SetChild(content)
	sv.Measure(layout.Tight(geometry.Size{Width: 100, Height: 100}))
	sv.Arrange(geometry.Rect(0, 0, 100, 100))
	if len(content.viewports) != 2 || content.Rect() != geometry.Rect(0, 0, 92, 92) || content.viewports[1] != (geometry.Size{Width: 92, Height: 92}) {
		t.Fatalf("lazy extent did not update the actual viewport: %v / %v", content.viewports, content.Rect())
	}
	sv.SetDirection(ScrollVertical)
	sv.Arrange(sv.Rect())
	if content.ContentSize().Width != 96 || sv.Snapshot().MaxScrollX != 0 || sv.hbar.Visible() || content.Rect() != geometry.Rect(0, 0, 92, 100) {
		t.Fatal("host changed virtual content policy instead of disabling its scroll axis")
	}
}

// 虚拟内容也只在排列时发布新范围；Measure 不应让滚动范围先于视口变化。
func TestScrollViewVirtualRemeasurePreservesArrangedExtent(t *testing.T) {
	sv := NewScrollView()
	content := &extentScrollContent{size: geometry.Size{Width: 200, Height: 300}}
	sv.SetChild(content)
	sv.Measure(layout.Tight(geometry.Size{Width: 100, Height: 100}))
	sv.Arrange(geometry.Rect(0, 0, 100, 100))
	content.size = geometry.Size{Width: 400, Height: 500}
	sv.Measure(layout.Tight(geometry.Size{Width: 100, Height: 100}))
	if info := sv.Snapshot(); info.MaxScrollX != 108 || info.MaxScrollY != 208 {
		t.Fatalf("重测提前发布了虚拟内容范围：%g/%g", info.MaxScrollX, info.MaxScrollY)
	}
	sv.Arrange(sv.Rect())
	if info := sv.Snapshot(); info.MaxScrollX != 308 || info.MaxScrollY != 408 || content.Rect().Size != (geometry.Size{Width: 92, Height: 92}) {
		t.Fatalf("重新排列没有发布新范围：%g/%g，content=%v", info.MaxScrollX, info.MaxScrollY, content.Rect())
	}
	content.size = geometry.Size{Width: 80, Height: 80}
	sv.Arrange(sv.Rect())
	if info := sv.Snapshot(); info.MaxScrollX != 0 || info.MaxScrollY != 0 || sv.vbar.Visible() || sv.hbar.Visible() || content.Rect().Size != (geometry.Size{Width: 100, Height: 100}) {
		t.Fatalf("虚拟内容缩短后仍保留旧范围或滚动条：%g/%g，content=%v", info.MaxScrollX, info.MaxScrollY, content.Rect())
	}
}

// --- ScrollView (viewport mode) ---

// mockWidget is a plain widget with a fixed measure size (no typography
// dependency), standing in for a real content tree in tests.
type mockWidget struct {
	WidgetBase
	size geometry.Size
}

type mockPaintWidget struct {
	mockWidget
}

func (m *mockPaintWidget) Paint(p Painter) {
	p.FillRect(geometry.Rect(0, 0, m.Rect().Width, m.Rect().Height), graphics.RGB(1, 2, 3))
}

func (m *mockWidget) Measure(c layout.Constraint) layout.Measurement {
	return layout.Measured(m.size)
}

func (m *mockWidget) Arrange(rect geometry.Rectangle) {
	m.WidgetBase.Arrange(rect)
}

func TestScrollViewClamp(t *testing.T) {
	sv := NewScrollView()
	sv.SetChild(&mockWidget{size: geometry.Size{Width: 100, Height: 500}})

	// Measure gives the viewport the parent constraint; content is unbounded.
	sv.Measure(layout.Constraint{Max: geometry.Size{Width: 100, Height: 200}})
	sv.Arrange(geometry.Rect(0, 0, 100, 200))
	if sv.contentHeight != 500 {
		t.Fatalf("content height should be 500, got %v", sv.contentHeight)
	}

	sv.SetScrollY(1000)
	// The vertical bar reduces width below 100, requiring a horizontal bar too.
	if got := sv.ScrollY(); got != 308 {
		t.Fatalf("SetScrollY(1000) should clamp to 308, got %v", got)
	}

	sv.SetScrollY(-50)
	if got := sv.ScrollY(); got != 0 {
		t.Fatalf("SetScrollY(-50) should clamp to 0, got %v", got)
	}
}

func TestScrollViewContentOffset(t *testing.T) {
	sv := NewScrollView()
	content := &mockWidget{size: geometry.Size{Width: 100, Height: 500}}
	sv.SetChild(content)

	sv.Measure(layout.Constraint{Max: geometry.Size{Width: 100, Height: 100}})
	sv.Arrange(geometry.Rect(0, 0, 100, 100))

	sv.SetScrollY(40)
	// Content should be arranged at -scrollY.
	if got := content.Rect().Y; got != -40 {
		t.Fatalf("content Y should be -40 after scrolling, got %v", got)
	}
}

func TestScrollViewSetChildReplaces(t *testing.T) {
	sv := NewScrollView()
	first := &mockWidget{size: geometry.Size{Width: 100, Height: 500}}
	second := &mockWidget{size: geometry.Size{Width: 100, Height: 500}}

	// SetChild is the Bin content API; it replaces the content inside the
	// structural viewport. The viewport and scrollbars remain regardless.
	sv.SetChild(first)
	if sv.Child() != first {
		t.Fatal("SetChild should set the content")
	}
	if first.Parent() != sv.viewport || !sliceContains(sv.viewport.Children(), first) {
		t.Fatalf("content should be mounted under the viewport, parent=%v children=%v", first.Parent(), sv.viewport.Children())
	}

	sv.SetChild(second)
	if sv.Child() != second {
		t.Fatal("SetChild should replace the previous content")
	}
	if second.Parent() != sv.viewport || !sliceContains(sv.viewport.Children(), second) {
		t.Fatalf("new content should be mounted under the viewport, parent=%v children=%v", second.Parent(), sv.viewport.Children())
	}
	if first.Parent() != nil || sliceContains(sv.viewport.Children(), first) {
		t.Fatal("previous content should be removed after replace")
	}

	// Clear via SetChild(nil): content slot is nil, scrollbars remain.
	sv.SetChild(nil)
	if sv.Child() != nil {
		t.Fatal("SetChild(nil) should clear the content")
	}
	if len(sv.viewport.Children()) != 0 || second.Parent() != nil {
		t.Fatal("viewport should not retain content after clear")
	}
}

func sliceContains(ws []Widget, w Widget) bool {
	for _, c := range ws {
		if c == w {
			return true
		}
	}
	return false
}

func TestScrollViewChildrenContainStructuralViewport(t *testing.T) {
	sv := NewScrollView()
	content := &mockWidget{size: geometry.Size{Width: 100, Height: 500}}
	sv.SetChild(content)

	// The real tree includes a viewport between ScrollView and content so paint
	// clipping and hit testing use the same structural boundary.
	children := sv.Children()
	if !sliceContains(children, sv.viewport) || sliceContains(children, content) {
		t.Fatalf("ScrollView children should contain the viewport, not content directly: %v", children)
	}
	if content.Parent() != sv.viewport || !sliceContains(sv.viewport.Children(), content) {
		t.Fatalf("viewport should contain content, parent=%v children=%v", content.Parent(), sv.viewport.Children())
	}
}

func TestScrollViewViewportDrivesPaintClipAndHitTesting(t *testing.T) {
	sv := NewScrollView()
	// 本组继续检查角区几何与正文裁剪，显式选择有底色的corner Part。
	scope := NewStyleScope()
	scope.SetStyleSheet(style.Sheet(style.Name("scroll-view").Part("corner").BackgroundColor(color.Black)))
	scope.SetChild(sv)
	defer scope.destroy(scope)
	content := &mockPaintWidget{mockWidget: mockWidget{
		size: geometry.Size{Width: 100, Height: 500},
	}}
	sv.SetChild(content)
	sv.Measure(layout.Constraint{Max: geometry.Size{Width: 100, Height: 100}})
	sv.Arrange(geometry.Rect(10, 20, 100, 100))
	sv.SetScrollY(40)

	wantViewport := geometry.Rect(0, 0, 100-scrollbarWidth, 100-scrollbarWidth)
	if sv.viewport.Rect() != wantViewport {
		t.Fatalf("unexpected viewport rect: got %v want %v", sv.viewport.Rect(), wantViewport)
	}

	backend := new(recordingPainterBackend)
	paintWidget(sv, newPainter(backend, geometry.Rect(0, 0, 200, 200)))
	if len(backend.fills) != 2 {
		t.Fatalf("期望角区与正文各一次填充，实际 %d 次", len(backend.fills))
	}
	if backend.fills[0].rect != geometry.Rect(92, 92, 8, 8) {
		t.Fatalf("角区未使用实际槽位：%v", backend.fills[0].rect)
	}
	fill := backend.fills[1]
	if fill.clip != geometry.Rect(10, 20, 100-scrollbarWidth, 100-scrollbarWidth) {
		t.Fatalf("content must be clipped by the viewport, got %v", fill.clip)
	}
	if fill.transform != geometry.Translate(10, -20) {
		t.Fatalf("unexpected scrolled content transform: %v", fill.transform)
	}

	// Scrollbars are later siblings than the viewport, so reverse-order hit
	// testing reaches the vertical bar before any content beneath it.
	if target := hitTest(sv, geometry.Point{X: 109, Y: 25}); target != sv.vbar {
		t.Fatalf("point over the scrollbar should hit vbar, got %T", target)
	}
}

func TestWheelEventControllerPublic(t *testing.T) {
	// WheelEventController is a public, reusable controller (like
	// MotionEventController): connect via signal, drive via HandleEvent.
	controller := NewWheelEventController()
	var got WheelInfo
	controller.ConnectScroll(func(_ EventContext, e WheelInfo) {
		got = e
	})
	ctx := &eventContext{event: events.WheelEvent{DeltaY: 5, Mode: events.WheelDeltaPixel}}
	controller.HandleEvent(ctx)
	if got.DeltaY != 5 {
		t.Fatalf("ConnectScroll should receive the wheel event, got %+v", got)
	}
	if ctx.PropagationStopped() {
		t.Fatal("a reusable wheel controller must leave consumption to its listener")
	}
}

// 通过窗口正常派发路径验证嵌套滚动：消费依据是请求轴的范围，不是本次偏移
// 是否改变。内层已到边界或小于整数 DIP 的输入也不能意外移动外层。
func TestScrollViewNestedWheelPropagation(t *testing.T) {
	for _, tc := range []struct {
		name      string
		direction ScrollDirection
		content   geometry.Size
		initial   geometry.Point
		delta     geometry.Point
		modifiers events.Modifiers
		wantInner geometry.Point
		wantOuter geometry.Point
		propagate bool
	}{
		{name: "vertical", content: geometry.Size{Width: 50, Height: 500}, delta: geometry.Point{Y: 12}, wantInner: geometry.Point{Y: 12}},
		{name: "bottom", content: geometry.Size{Width: 50, Height: 500}, initial: geometry.Point{Y: 400}, delta: geometry.Point{Y: 12}, wantInner: geometry.Point{Y: 400}},
		{name: "top", content: geometry.Size{Width: 50, Height: 500}, delta: geometry.Point{Y: -12}},
		{name: "fractional", content: geometry.Size{Width: 50, Height: 500}, delta: geometry.Point{Y: 0.2}, wantInner: geometry.Point{Y: 0.2}},
		{name: "horizontal", content: geometry.Size{Width: 500, Height: 50}, delta: geometry.Point{X: 12}, wantInner: geometry.Point{X: 12}},
		{name: "right", content: geometry.Size{Width: 500, Height: 50}, initial: geometry.Point{X: 400}, delta: geometry.Point{X: 12}, wantInner: geometry.Point{X: 400}},
		{name: "left", content: geometry.Size{Width: 500, Height: 50}, delta: geometry.Point{X: -12}},
		{name: "shift", content: geometry.Size{Width: 500, Height: 50}, delta: geometry.Point{Y: 12}, modifiers: events.ModifierShift, wantInner: geometry.Point{X: 12}},
		{name: "both axes", content: geometry.Size{Width: 500, Height: 500}, delta: geometry.Point{X: 8, Y: 12}, wantInner: geometry.Point{X: 8, Y: 12}},
		{name: "one matching axis consumes the event", direction: ScrollVertical, content: geometry.Size{Width: 500, Height: 500}, delta: geometry.Point{X: 8, Y: 12}, wantInner: geometry.Point{Y: 12}},
		{name: "short", content: geometry.Size{Width: 50, Height: 50}, delta: geometry.Point{Y: 12}, wantOuter: geometry.Point{Y: 12}, propagate: true},
		{name: "empty", delta: geometry.Point{Y: 12}, wantOuter: geometry.Point{Y: 12}, propagate: true},
		{name: "no vertical range", content: geometry.Size{Width: 500, Height: 50}, delta: geometry.Point{Y: 12}, wantOuter: geometry.Point{Y: 12}, propagate: true},
		{name: "disabled vertical axis", direction: ScrollHorizontal, content: geometry.Size{Width: 500, Height: 500}, delta: geometry.Point{Y: 12}, wantOuter: geometry.Point{Y: 12}, propagate: true},
		{name: "disabled horizontal axis", direction: ScrollVertical, content: geometry.Size{Width: 500, Height: 500}, delta: geometry.Point{Y: 12}, modifiers: events.ModifierShift, wantOuter: geometry.Point{X: 12}, propagate: true},
		{name: "zero", content: geometry.Size{Width: 500, Height: 500}, propagate: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inner := NewScrollView()
			inner.SetDirection(tc.direction)
			if tc.content != (geometry.Size{}) {
				inner.SetChild(&mockWidget{size: tc.content})
			}
			content := &mockWidget{size: geometry.Size{Width: 600, Height: 600}}
			content.AddChild(content, inner)
			outer := NewScrollView()
			outer.SetChild(content)
			win := testWindowWithSurface(&window{})
			win.SetWidget(outer)
			defer win.Destroy()
			outer.Arrange(geometry.Rect(0, 0, 300, 300))
			outer.SetScrollX(20)
			outer.SetScrollY(20)
			inner.Arrange(geometry.Rect(40, 40, 100, 100))
			inner.SetScrollX(tc.initial.X)
			inner.SetScrollY(tc.initial.Y)
			outerReceived := false
			outer.wheel.ConnectScroll(func(EventContext, WheelInfo) {
				outerReceived = true
			})
			if err := win.DispatchEvent(events.WheelEvent{
				Position: geometry.Point{X: 50, Y: 50}, DeltaX: tc.delta.X, DeltaY: tc.delta.Y,
				Mode: events.WheelDeltaPixel, Modifiers: tc.modifiers,
			}); err != nil {
				t.Fatal(err)
			}
			if got := (geometry.Point{X: inner.ScrollX(), Y: inner.ScrollY()}); got != tc.wantInner {
				t.Fatalf("inner offset = %v, want %v", got, tc.wantInner)
			}
			wantOuter := geometry.Point{X: 20 + tc.wantOuter.X, Y: 20 + tc.wantOuter.Y}
			if got := (geometry.Point{X: outer.ScrollX(), Y: outer.ScrollY()}); got != wantOuter || outerReceived != tc.propagate {
				t.Fatalf("outer offset = %v, want %v; received = %v, want %v", got, wantOuter, outerReceived, tc.propagate)
			}
		})
	}
}

func TestScrollViewScrollable(t *testing.T) {
	sv := NewScrollView()
	sv.SetChild(&mockWidget{size: geometry.Size{Width: 100, Height: 50}})

	sv.Measure(layout.Constraint{Max: geometry.Size{Width: 100, Height: 100}})
	sv.Arrange(geometry.Rect(0, 0, 100, 100))
	if sv.Scrollable() {
		t.Fatal("short content should not be scrollable")
	}

	sv.SetChild(&mockWidget{size: geometry.Size{Width: 100, Height: 500}})
	sv.Measure(layout.Constraint{Max: geometry.Size{Width: 100, Height: 100}})
	sv.Arrange(geometry.Rect(0, 0, 100, 100))
	if !sv.Scrollable() {
		t.Fatal("tall content should be scrollable")
	}
}

func TestScrollViewWheel(t *testing.T) {
	sv := NewScrollView()
	sv.SetChild(&mockWidget{size: geometry.Size{Width: 100, Height: 500}})
	sv.Measure(layout.Constraint{Max: geometry.Size{Width: 100, Height: 100}})
	sv.Arrange(geometry.Rect(0, 0, 100, 100))

	// Pixel mode: DeltaY directly translates to scroll.
	sv.wheel.HandleEvent(&eventContext{event: events.WheelEvent{DeltaY: 30, Mode: events.WheelDeltaPixel}})
	if got := sv.ScrollY(); got != 30 {
		t.Fatalf("pixel wheel should scroll 30, got %v", got)
	}

	// Step 模式保留既有步长，不取整逻辑位置。
	before := sv.ScrollY()
	sv.wheel.HandleEvent(&eventContext{event: events.WheelEvent{DeltaY: 2, Mode: events.WheelDeltaLine}})
	want := before + 2*sv.lineHeightPx()
	if got := sv.ScrollY(); got != want {
		t.Fatalf("line wheel should scroll to %v, got %v", want, got)
	}

	// Clamp at the end.
	sv.wheel.HandleEvent(&eventContext{event: events.WheelEvent{DeltaY: 10000, Mode: events.WheelDeltaPixel}})
	if got := sv.ScrollY(); got != 408 {
		t.Fatalf("wheel should clamp to 408 with both bars, got %v", got)
	}
}

// --- ScrollView (Scrollable mode) ---

// mockScrollContent is a minimal Scrollable for tests.
type mockScrollContent struct {
	WidgetBase
	height      float32
	layoutCalls []geometry.Point
}

// 回调只用于在正常布局边界重入，不直接修改 ScrollView 私有状态。
type intentScrollContent struct {
	WidgetBase
	onLayout func()
	onSize   func()
}

func (c *intentScrollContent) ContentSize() geometry.Size {
	if fn := c.onSize; fn != nil {
		c.onSize = nil
		fn()
	}
	return geometry.Size{Width: 1000, Height: 1000}
}
func (c *intentScrollContent) LayoutVisible(geometry.Size, geometry.Point) {
	if fn := c.onLayout; fn != nil {
		c.onLayout = nil
		fn()
	}
}

func TestScrollViewLatestPositionIntent(t *testing.T) {
	for _, axis := range []string{"X", "Y"} {
		for _, value := range []float32{0, -10, 20, 9999} {
			t.Run(fmt.Sprintf("%s/%g", axis, value), func(t *testing.T) {
				sv := NewScrollView()
				content := &intentScrollContent{}
				sv.SetChild(content)
				content.onLayout = func() {
					sv.ScrollIntoView(geometry.Rect(700, 700, 1, 1))
					if axis == "X" {
						sv.SetScrollX(value)
					} else {
						sv.SetScrollY(value)
					}
				}
				sv.Arrange(geometry.Rect(0, 0, 100, 100))
				want := min(float32(908), max(float32(0), value))
				x, y := want, float32(0)
				if axis == "Y" {
					x, y = y, x
				}
				if sv.ScrollX() != x || sv.ScrollY() != y {
					t.Fatalf("旧 Reveal 覆盖新偏移：(%g,%g)，预期 (%g,%g)", sv.ScrollX(), sv.ScrollY(), x, y)
				}
			})
		}
	}
}

func TestScrollViewRevealOrdering(t *testing.T) {
	for _, tc := range []struct {
		name   string
		action func(*ScrollView)
		want   float32
	}{
		{"新Reveal", func(s *ScrollView) { s.SetScrollY(0); s.ScrollIntoView(geometry.Rect(0, 400, 1, 1)) }, 309},
		{"NaN", func(s *ScrollView) { s.SetScrollY(float32(math.NaN())) }, 609},
		{"Inf", func(s *ScrollView) { s.SetScrollY(float32(math.Inf(1))) }, 609},
		{"禁用轴", func(s *ScrollView) { s.SetDirection(ScrollVertical); s.SetScrollX(0) }, 609},
		{"布局钳制", func(s *ScrollView) { s.clampScroll() }, 609},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sv := NewScrollView()
			content := &intentScrollContent{}
			sv.SetChild(content)
			content.onLayout = func() {
				sv.ScrollIntoView(geometry.Rect(0, 700, 1, 1))
				tc.action(sv)
			}
			sv.Arrange(geometry.Rect(0, 0, 100, 100))
			want := tc.want
			if tc.name == "禁用轴" {
				want = 601
			}
			if sv.ScrollY() != want {
				t.Fatalf("偏移=%g，预期 %g", sv.ScrollY(), want)
			}
		})
	}
}

func TestScrollViewRevealReentrantContentSize(t *testing.T) {
	for _, action := range []string{"position", "reveal", "replace", "destroy"} {
		t.Run(action, func(t *testing.T) {
			sv := NewScrollView()
			content := &intentScrollContent{}
			sv.SetChild(content)
			sv.Arrange(geometry.Rect(0, 0, 100, 100))
			content.onSize = func() {
				switch action {
				case "position":
					sv.SetScrollY(0)
				case "reveal":
					sv.ScrollIntoView(geometry.Rect(0, 400, 1, 1))
				case "replace":
					sv.SetChild(nil)
				case "destroy":
					sv.base().destroy(sv)
				}
			}
			sv.ScrollIntoView(geometry.Rect(0, 700, 1, 1))
			if action == "reveal" {
				// 替代请求留到下次布局，不递归用户回调。
				sv.Arrange(sv.Rect())
				if sv.ScrollY() != 309 {
					t.Fatalf("新 Reveal 丢失：%g", sv.ScrollY())
				}
			} else if sv.ScrollY() != 0 {
				t.Fatalf("过期 Reveal 被应用：%g", sv.ScrollY())
			}
		})
	}
}

func (m *mockScrollContent) Measure(c layout.Constraint) layout.Measurement {
	return layout.Measured(c.Clamp(geometry.Size{Width: 100, Height: m.height}))
}

func (m *mockScrollContent) ContentSize() geometry.Size {
	return geometry.Size{Width: 100, Height: m.height}
}

func (m *mockScrollContent) LayoutVisible(viewport geometry.Size, offset geometry.Point) {
	m.layoutCalls = append(m.layoutCalls, offset)
}

func TestScrollViewScrollableContentMode(t *testing.T) {
	sv := NewScrollView()
	content := &mockScrollContent{height: 500}
	sv.SetChild(content)

	sv.Measure(layout.Constraint{Max: geometry.Size{Width: 100, Height: 100}})
	sv.Arrange(geometry.Rect(0, 0, 100, 100))

	// The vertical bar reduces width below the content's fixed 100, so both
	// bars occupy space. Scrollable still controls its own width/wrapping policy.
	areaW := float32(100 - scrollbarWidth)

	if len(content.layoutCalls) != 1 {
		t.Fatalf("LayoutVisible should be called once on Arrange, got %d", len(content.layoutCalls))
	}
	if content.layoutCalls[0].Y != 0 {
		t.Fatalf("initial offset should be 0, got %v", content.layoutCalls[0])
	}
	// The content's own rect is the structural viewport area; its descendants
	// are laid out virtually for the requested offset.
	if got := content.Rect(); got != (geometry.Rect(0, 0, areaW, areaW)) {
		t.Fatalf("content rect should be the content area, got %v", got)
	}

	sv.SetScrollY(100)
	if len(content.layoutCalls) != 2 {
		t.Fatalf("LayoutVisible should be called again on SetScrollY, got %d calls", len(content.layoutCalls))
	}
	if content.layoutCalls[1].Y != 100 {
		t.Fatalf("offset should be 100, got %v", content.layoutCalls[1])
	}

	// 钳制：内容高500、视口高92，最大偏移408。
	sv.SetScrollY(999)
	if got := content.layoutCalls[len(content.layoutCalls)-1].Y; got != 408 {
		t.Fatalf("offset should clamp to 408, got %v", got)
	}
}

func TestScrollViewSnapshot(t *testing.T) {
	sv := NewScrollView()
	sv.SetChild(newTestWidget())
	sv.Measure(layout.Constraint{Max: geometry.Size{Width: 100, Height: 100}})
	sv.Arrange(geometry.Rect(0, 0, 100, 100))

	info := sv.Snapshot()
	if info.Role != RoleScrollView {
		t.Fatalf("role should be scrollview, got %q", info.Role)
	}
	if info.ScrollY != 0 {
		t.Fatalf("scrollY should be 0, got %v", info.ScrollY)
	}
	if len(info.Children) != 1 {
		t.Fatalf("viewport content should appear in the snapshot, got %d children", len(info.Children))
	}

	// Scrollable content: MaxScrollY reflects the range.
	content := &mockWidget{size: geometry.Size{Width: 100, Height: 400}}
	sv.SetChild(content)
	sv.Measure(layout.Constraint{Max: geometry.Size{Width: 100, Height: 100}})
	sv.Arrange(geometry.Rect(0, 0, 100, 100))
	sv.SetScrollY(50)
	info = sv.Snapshot()
	if info.ScrollY != 50 {
		t.Fatalf("scrollY should be 50, got %v", info.ScrollY)
	}
	if info.MaxScrollY != 308 {
		t.Fatalf("maxScrollY should be 308 with both bars, got %v", info.MaxScrollY)
	}
}

func TestScrollViewElasticMeasure(t *testing.T) {
	sv := NewScrollView()
	sv.SetChild(&mockScrollContent{height: 500})

	// A finite parent height is the viewport height; content height remains
	// cached separately for scrolling.
	if got := sv.Measure(layout.Constraint{Max: geometry.Size{Width: 100, Height: 100}}); got.Size != (geometry.Size{Width: 100, Height: 100}) {
		t.Fatalf("bounded measure should use the viewport height, got %v", got)
	}
	if sv.MainWeight() != 1 {
		t.Fatalf("ScrollView should default to MainWeight(1), got %v", sv.MainWeight())
	}
	// An unbounded height now follows content through the same Measure path.
	if got := sv.Measure(layout.Constraint{Max: geometry.Size{Width: 100, Height: layout.Inf}}); got.Size != (geometry.Size{Width: 100, Height: 500}) {
		t.Fatalf("unbounded measure should follow content height, got %v", got)
	}
	// Tight constraint (window root): c.Min == c.Max -> fills.
	if got := sv.Measure(layout.Tight(geometry.Size{Width: 800, Height: 600})); got.Size != (geometry.Size{Width: 800, Height: 600}) {
		t.Fatalf("elastic measure under Tight should fill, got %v", got)
	}
}

func TestScrollViewMeasureCombinesChildSizeWithParentConstraint(t *testing.T) {
	sv := NewScrollView()
	sv.SetChild(&mockScrollContent{height: 500})

	got := sv.Measure(layout.Constraint{
		Min: geometry.Size{Width: 120, Height: 20},
		Max: geometry.Size{Width: 200, Height: 100},
	})
	// Scrollable content fills the cross axis, so width is the parent's max
	// width, clamped to the constraint bounds.
	if got.Size != (geometry.Size{Width: 200, Height: 100}) {
		t.Fatalf("Measure should fill the cross axis and apply both parent bounds, got %v", got)
	}
}

func TestScrollViewFillsStretchedHBox(t *testing.T) {
	box := NewLinearBox(layout.DirectionHorizontal)
	box.SetCrossAlign(layout.CrossStretch)
	sv := NewScrollView()
	sv.SetChild(&mockScrollContent{height: 500})
	box.AddChild(sv)

	box.Arrange(geometry.Rect(0, 0, 800, 600))
	if got := sv.Rect(); got != geometry.Rect(0, 0, 800, 600) {
		t.Fatalf("single ScrollView should fill the viewport by default, got %v", got)
	}
}

func TestScrollViewFillsCrossAxisInVerticalLinearBox(t *testing.T) {
	box := NewLinearBox(layout.DirectionVertical)
	box.SetCrossAlign(layout.CrossStretch)
	sv := NewScrollView()
	sv.SetChild(&mockScrollContent{height: 500})
	box.AddChild(sv)

	box.Arrange(geometry.Rect(0, 0, 800, 600))
	if got := sv.Rect(); got != geometry.Rect(0, 0, 800, 600) {
		t.Fatalf("ScrollView should fill the cross axis in a VBox, got %v", got)
	}
}

func TestScrollViewCanHugContentWidthInVerticalLinearBox(t *testing.T) {
	box := NewLinearBox(layout.DirectionVertical)
	sv := NewScrollView()
	sv.SetChild(&mockScrollContent{height: 500})
	box.AddChild(sv)

	box.Arrange(geometry.Rect(0, 0, 800, 600))
	// Scrollable content fills the cross axis regardless of CrossAlign, so the
	// viewport spans the full 800 width.
	if got := sv.Rect(); got != geometry.Rect(0, 0, 800, 600) {
		t.Fatalf("ScrollView should fill the cross axis with Scrollable content, got %v", got)
	}
}

func TestScrollViewViewportModeUsesParentHeight(t *testing.T) {
	box := NewLinearBox(layout.DirectionVertical)
	sv := NewScrollView()
	content := &mockWidget{size: geometry.Size{Width: 100, Height: 1000}}
	sv.SetChild(content)
	box.AddChild(sv)

	box.Arrange(geometry.Rect(0, 0, 800, 600))
	if got := sv.Rect(); got != geometry.Rect(0, 0, 100, 600) {
		t.Fatalf("ScrollView should preserve content width and use the parent's height, got %v", got)
	}
	if got := content.Rect(); got != geometry.Rect(0, 0, 100, 1000) {
		t.Fatalf("content should retain its full scrollable height, got %v", got)
	}
}

func TestScrollViewSideBySideInLinearBox(t *testing.T) {
	// Regression: two ScrollViews in an HBox previously each reported c.Max
	// (the whole available width), overflowing the linear sum and pushing the
	// second list out of the container. ScrollView's MainWeight(1) splits the
	// main axis; the parent explicitly stretches the cross axis.
	box := NewLinearBox(layout.DirectionHorizontal)
	box.SetCrossAlign(layout.CrossStretch)
	left := NewScrollView()
	left.SetChild(&mockScrollContent{height: 500})
	right := NewScrollView()
	right.SetChild(&mockScrollContent{height: 500})
	box.AddChild(left)
	box.AddChild(right)

	box.Arrange(geometry.Rect(0, 0, 800, 600))
	if left.Rect() != geometry.Rect(0, 0, 400, 600) {
		t.Fatalf("left ScrollView should take half, got %v", left.Rect())
	}
	if right.Rect() != geometry.Rect(400, 0, 400, 600) {
		t.Fatalf("right ScrollView should take half, got %v", right.Rect())
	}
}

// 普通HBox，不使用Zoom。期望由自然宽度320/200和相等权重独立计算。
// 隐藏滚动条避免主题占位影响数值；历史视口不得参与下一次自然尺寸测量。
func TestScrollViewNaturalBasisDoesNotFollowPreviousViewport(t *testing.T) {
	for _, previous := range []float32{300, 800} {
		t.Run(fmt.Sprintf("previous=%g", previous), func(t *testing.T) {
			setTestApplication(t, nil)
			lv := NewListView()
			lv.SetModel(NewSliceListModel([]int{0, 1}))
			d := newMockListDelegate(nil)
			d.widths = map[int]float32{0: 200, 1: 200}
			lv.SetDelegate(d)
			lv.LayoutVisible(geometry.Size{Width: previous, Height: 20}, geometry.Point{})
			left, right := NewScrollView(), NewScrollView()
			left.SetChild(&mockWidget{size: geometry.Size{Width: 320, Height: 1000}})
			right.SetChild(lv)
			for _, scroll := range []*ScrollView{left, right} {
				scroll.SetHScrollBarOptions(ScrollBarOptions{Policy: ScrollBarHidden})
				scroll.SetVScrollBarOptions(ScrollBarOptions{Policy: ScrollBarHidden})
			}
			box := NewLinearBox(layout.DirectionHorizontal)
			box.SetCrossAlign(layout.CrossStretch)
			box.AddChild(left)
			box.AddChild(right)
			win := testWindowWithSurface(&window{surfaceBase: surfaceBase{rootBase: rootBase{height: 200}}})
			win.SetWidget(box)
			t.Cleanup(win.Destroy)
			for _, tc := range []struct{ width, left, right float32 }{{1000, 560, 440}, {1200, 660, 540}, {900, 510, 390}} {
				win.width = tc.width
				win.layoutDirty = true
				for frame := range 4 {
					win.updateStateStyles()
					win.layoutFrame(box)
					if left.Rect() != geometry.Rect(0, 0, tc.left, 200) || right.Rect() != geometry.Rect(tc.left, 0, tc.right, 200) {
						t.Fatalf("宽度=%g，第%d次布局=%v/%v，期望%g/%g", tc.width, frame, left.Rect(), right.Rect(), tc.left, tc.right)
					}
					if !win.layoutDirty {
						break
					}
					if frame == 3 {
						t.Fatal("稳定内容没有收敛")
					}
				}
			}
		})
	}
}

func TestScrollViewStackedInVerticalLinearBox(t *testing.T) {
	box := NewLinearBox(layout.DirectionVertical)
	top := NewScrollView()
	top.SetChild(&mockScrollContent{height: 500})
	bottom := NewScrollView()
	bottom.SetChild(&mockScrollContent{height: 500})
	box.AddChild(top)
	box.AddChild(bottom)

	box.Arrange(geometry.Rect(0, 0, 800, 600))
	// Scrollable content fills the cross axis, so the stacked viewports span
	// the full 800 width and split the height via main-axis weight.
	if top.Rect() != geometry.Rect(0, 0, 800, 300) {
		t.Fatalf("top ScrollView should fill the width and take half the height, got %v", top.Rect())
	}
	if bottom.Rect() != geometry.Rect(0, 300, 800, 300) {
		t.Fatalf("bottom ScrollView should fill the width and take half the height, got %v", bottom.Rect())
	}
}

// --- ScrollView slice 2: horizontal scroll + scrollbar interaction ---

func TestScrollViewScrollXClamp(t *testing.T) {
	sv := NewScrollView()
	sv.SetChild(&mockWidget{size: geometry.Size{Width: 500, Height: 100}})

	sv.Measure(layout.Constraint{Max: geometry.Size{Width: 200, Height: 100}})
	sv.Arrange(geometry.Rect(0, 0, 200, 100))

	// The horizontal bar reduces height below 100, requiring a vertical bar.
	sv.SetScrollX(1000)
	if got := sv.ScrollX(); got != 308 {
		t.Fatalf("SetScrollX(1000) should clamp to 308, got %v", got)
	}
	sv.SetScrollX(-50)
	if got := sv.ScrollX(); got != 0 {
		t.Fatalf("SetScrollX(-50) should clamp to 0, got %v", got)
	}
}

func TestScrollViewContentOffsetX(t *testing.T) {
	sv := NewScrollView()
	content := &mockWidget{size: geometry.Size{Width: 500, Height: 100}}
	sv.SetChild(content)

	sv.Measure(layout.Constraint{Max: geometry.Size{Width: 200, Height: 100}})
	sv.Arrange(geometry.Rect(0, 0, 200, 100))
	sv.SetScrollX(50)

	if got := content.Rect().X; got != -50 {
		t.Fatalf("content X should be -50 after horizontal scroll, got %v", got)
	}
}

func TestScrollViewHorizontalWheel(t *testing.T) {
	sv := NewScrollView()
	sv.SetChild(&mockWidget{size: geometry.Size{Width: 500, Height: 100}})

	sv.Measure(layout.Constraint{Max: geometry.Size{Width: 200, Height: 100}})
	sv.Arrange(geometry.Rect(0, 0, 200, 100))

	// Native horizontal wheel (DeltaX).
	sv.wheel.HandleEvent(&eventContext{event: events.WheelEvent{DeltaX: 30, Mode: events.WheelDeltaPixel}})
	if got := sv.ScrollX(); got != 30 {
		t.Fatalf("horizontal wheel should scroll X by 30, got %v", got)
	}

	// Shift+vertical → horizontal.
	sv.wheel.HandleEvent(&eventContext{event: events.WheelEvent{DeltaY: 20, Mode: events.WheelDeltaPixel, Modifiers: events.ModifierShift}})
	if got := sv.ScrollX(); got != 50 {
		t.Fatalf("Shift+wheel should scroll X by 20 more, got %v", got)
	}
}

func TestScrollViewScrollBarVisibility(t *testing.T) {
	sv := NewScrollView()
	content := &mockWidget{size: geometry.Size{Width: 500, Height: 500}}
	sv.SetChild(content)

	sv.Measure(layout.Constraint{Max: geometry.Size{Width: 200, Height: 200}})
	sv.Arrange(geometry.Rect(0, 0, 200, 200))

	// Both axes scrollable → both bars visible.
	if !sv.vbar.Visible() {
		t.Fatal("vertical bar should be visible when content is taller")
	}
	if !sv.hbar.Visible() {
		t.Fatal("horizontal bar should be visible when content is wider")
	}

	// Short content that fits → no bars.
	sv.SetChild(&mockWidget{size: geometry.Size{Width: 100, Height: 100}})
	sv.Measure(layout.Constraint{Max: geometry.Size{Width: 200, Height: 200}})
	sv.Arrange(geometry.Rect(0, 0, 200, 200))
	if sv.vbar.Visible() {
		t.Fatal("vertical bar should be hidden when content fits")
	}
	if sv.hbar.Visible() {
		t.Fatal("horizontal bar should be hidden when content fits")
	}
}

func TestScrollViewScrollBarDragUpdatesScroll(t *testing.T) {
	sv := NewScrollView()
	sv.SetChild(&mockWidget{size: geometry.Size{Width: 100, Height: 500}})

	sv.Measure(layout.Constraint{Max: geometry.Size{Width: 100, Height: 200}})
	sv.Arrange(geometry.Rect(0, 0, 100, 200))

	// maxY = 500 - 200 = 300. The vbar is arranged in the right column.
	// Press on the thumb and drag down; the scroll offset should follow.
	before := sv.ScrollY()
	bar := sv.vbar

	down := &eventContext{
		current: bar,
		event: events.PointerEvent{
			EventType: events.PointerDown,
			Button:    events.PointerButtonLeft,
			Position:  geometry.Point{X: bar.Rect().X, Y: bar.Rect().Y + 5},
		},
	}
	bar.drag.HandleEvent(down)

	move := &eventContext{
		current: bar,
		event: events.PointerEvent{
			EventType: events.PointerMove,
			Button:    events.PointerButtonLeft,
			Position:  geometry.Point{X: bar.Rect().X, Y: bar.Rect().Y + 80},
		},
	}
	bar.drag.HandleEvent(move)

	if sv.ScrollY() <= before {
		t.Fatalf("dragging the thumb down should increase scrollY, before=%v after=%v", before, sv.ScrollY())
	}

	up := &eventContext{
		current: bar,
		event: events.PointerEvent{
			EventType: events.PointerUp,
			Button:    events.PointerButtonLeft,
			Position:  geometry.Point{X: bar.Rect().X, Y: bar.Rect().Y + 80},
		},
	}
	bar.drag.HandleEvent(up)
	if bar.drag.Dragging() {
		t.Fatal("drag should end after pointer up")
	}
}

func TestScrollViewStyleNamePushDown(t *testing.T) {
	sv := NewScrollView()
	sv.SetChild(&mockWidget{size: geometry.Size{Width: 100, Height: 500}})
	sv.SetStyleName("my-scroll")

	if sv.vbar.StyleName() != "my-scroll" {
		t.Fatalf("vbar should inherit ScrollView StyleName, got %q", sv.vbar.StyleName())
	}
	if sv.hbar.StyleName() != "my-scroll" {
		t.Fatalf("hbar should inherit ScrollView StyleName, got %q", sv.hbar.StyleName())
	}
}

func TestScrollViewSnapshotScrollX(t *testing.T) {
	sv := NewScrollView()
	sv.SetChild(&mockWidget{size: geometry.Size{Width: 500, Height: 100}})

	sv.Measure(layout.Constraint{Max: geometry.Size{Width: 200, Height: 100}})
	sv.Arrange(geometry.Rect(0, 0, 200, 100))
	sv.SetScrollX(50)

	info := sv.Snapshot()
	if info.ScrollX != 50 {
		t.Fatalf("scrollX should be 50, got %v", info.ScrollX)
	}
	if info.MaxScrollX != 308 {
		t.Fatalf("maxScrollX should be 308 with both bars, got %v", info.MaxScrollX)
	}
	// Snapshot children filter out scrollbars.
	for _, c := range info.Children {
		if c.Role == RoleScrollBar {
			t.Fatal("snapshot should not include scrollbar children")
		}
	}
}

func TestScrollViewSnapshotFiltersScrollBars(t *testing.T) {
	sv := NewScrollView()
	sv.SetChild(&mockWidget{size: geometry.Size{Width: 100, Height: 500}})
	sv.Measure(layout.Constraint{Max: geometry.Size{Width: 100, Height: 100}})
	sv.Arrange(geometry.Rect(0, 0, 100, 100))

	info := sv.Snapshot()
	// Only the content child, not the scrollbars.
	if len(info.Children) != 1 {
		t.Fatalf("snapshot should have 1 child (content), got %d", len(info.Children))
	}
}

type replacingMeasuredContent struct {
	mockScrollContent
	replace func()
}

func (c *replacingMeasuredContent) Measure(cs layout.Constraint) layout.Measurement {
	c.replace()
	return c.mockScrollContent.Measure(cs)
}

func TestScrollViewStopsWhenMeasurementReplacesContent(t *testing.T) {
	scroll := NewScrollView()
	content := &replacingMeasuredContent{replace: func() { scroll.SetChild(nil) }}
	scroll.SetChild(content)
	if got := scroll.Measure(layout.Loose(geometry.Size{Width: 100, Height: 100})); got != (layout.Measurement{}) || scroll.Child() != nil {
		t.Fatalf("measurement retained replaced content: %+v", got)
	}
}

// 目标末端不能先按 float32 相加；最终滚动值向可见方向取可表示的边界。
func TestRevealOffsetPreservesLargeTargetEdges(t *testing.T) {
	for _, tc := range []struct{ start, size, viewport float32 }{
		{270000032, 71, 400}, {1000000000, 67, 981.65686}, {268435456, 1, 401}, {20.25, 1, 100}, {20, 200, 100},
	} {
		got := revealOffset(0, tc.viewport, tc.start, tc.size)
		if tc.size > tc.viewport {
			if got > tc.start || float64(tc.start)-float64(got) >= 1 {
				t.Fatal("超宽目标没有对齐首端", tc, got)
			}
		} else if float64(got)+float64(tc.viewport) < float64(tc.start)+float64(tc.size) || got > tc.start {
			t.Fatal("目标末端仍在视口之外", tc, got)
		}
	}
}

// 最大偏移也必须允许显示内容末端，两个轴均按高精度差值向外取整。
func TestScrollViewLargeRangeContainsContentEnd(t *testing.T) {
	sv := NewScrollView()
	content := &extentScrollContent{size: geometry.Size{Width: 270000064, Height: 1000000000}}
	sv.SetChild(content)
	sv.Arrange(geometry.Rect(0, 0, 409, 219))
	area := sv.contentAreaSize()
	sv.SetScrollX(math.MaxFloat32)
	sv.SetScrollY(math.MaxFloat32)
	if float64(sv.ScrollX())+float64(area.Width) < float64(content.size.Width) || float64(sv.ScrollY())+float64(area.Height) < float64(content.size.Height) {
		t.Fatal("范围钳制隐藏内容末端", sv.ScrollX(), sv.ScrollY(), area, content.size)
	}
}

// 非 Widget 客户端保留实际状态，也能在同步中触发外部回调。
type scrollClientProbe struct {
	maximum, page, value float32
	change               signal.Signal1[float32]
	onSet                func(string)
	values               int
	onConnect            func()
}

func (p *scrollClientProbe) SetMax(v float32) {
	p.maximum = v
	if p.onSet != nil {
		p.onSet("max")
	}
}
func (p *scrollClientProbe) SetPageSize(v float32) {
	p.page = v
	if p.onSet != nil {
		p.onSet("page")
	}
}
func (p *scrollClientProbe) SetValue(v float32) {
	p.value = v
	p.values++
	if p.onSet != nil {
		p.onSet("value")
	}
}
func (p *scrollClientProbe) ConnectChange(fn func(float32)) signal.Handle {
	if p.onConnect != nil {
		p.onConnect()
	}
	return p.change.Connect(fn)
}

func TestScrollViewExternalClients(t *testing.T) {
	sv := NewScrollView()
	sv.SetChild(&mockWidget{size: geometry.Size{Width: 500, Height: 1000}})
	sv.SetHScrollBarOptions(ScrollBarOptions{Policy: ScrollBarHidden})
	sv.SetVScrollBarOptions(ScrollBarOptions{Policy: ScrollBarHidden})
	sv.Arrange(geometry.Rect(0, 0, 100, 100))
	x, y, other := new(scrollClientProbe), new(scrollClientProbe), new(scrollClientProbe)
	hx := sv.BindScroll(layout.DirectionHorizontal, x)
	hy := sv.BindScroll(layout.DirectionVertical, y)
	ho := sv.BindScroll(layout.DirectionVertical, other)
	defer signal.Handles{hx, hy, ho}.Disconnect()
	if x.maximum != 400 || x.page != 100 || y.maximum != 900 || y.page != 100 {
		t.Fatal("外部状态没有使用内容视口", x, y)
	}
	y.value = 10.4 // 模拟先改变自身显示值的数值控件。
	y.change.Emit(10.4)
	if sv.ScrollY() != 10.4 || y.value != 10.4 || other.value != 10.4 || x.value != 0 {
		t.Fatal("请求没有回传实际值或串扰其他轴")
	}
	// 同一实际位置的请求仍需纠正客户端自己提前显示的值。
	y.value = 99
	y.change.Emit(10.4)
	if y.value != 10.4 || sv.ScrollY() != 10.4 {
		t.Fatal("位置未改变时没有纠正客户端")
	}
	y.value = 10.2
	y.change.Emit(10.2)
	if y.value != 10.2 || other.value != 10.2 {
		t.Fatal("不足1 DIP的更新没有同步其他客户端")
	}
	y.change.Emit(float32(math.NaN()))
	if y.value != 10.2 {
		t.Fatal("非有限请求污染实际状态")
	}
	x.change.Emit(9999)
	if x.value != 400 || sv.ScrollX() != 400 {
		t.Fatal("没有钳制到末端")
	}
	sv.ScrollIntoView(geometry.Rect(0, 999, 1, 1))
	if y.value != 900 || other.value != 900 {
		t.Fatal("Reveal 没有同步外部条")
	}
	sv.Arrange(geometry.Rect(0, 0, 200, 300))
	if y.page != 300 || y.maximum != 700 || y.value != 700 || x.page != 200 || x.maximum != 300 {
		t.Fatal("重布局没有更新范围、页面或末端位置", x, y)
	}
	sv.SetDirection(ScrollHorizontal)
	y.change.Emit(70)
	if y.value != 0 || y.maximum != 0 || sv.ScrollY() != 0 {
		t.Fatal("禁止轴仍接受外部请求")
	}
	sv.SetChild(nil)
	if x.maximum != 0 || x.value != 0 || y.maximum != 0 {
		t.Fatal("清除内容后保留旧状态")
	}
}

func TestScrollViewExternalBindingLifetime(t *testing.T) {
	sv := NewScrollView()
	sv.SetChild(&mockWidget{size: geometry.Size{Width: 100, Height: 1000}})
	win := testWindowWithSurface(&window{})
	win.SetWidget(sv)
	defer win.Destroy()
	sv.Arrange(geometry.Rect(0, 0, 100, 100))
	client := new(scrollClientProbe)
	h := sv.BindScroll(layout.DirectionVertical, client)
	h.Block()
	h.Block()
	sv.SetScrollY(50)
	client.change.Emit(80)
	if sv.ScrollY() != 50 || client.value != 0 {
		t.Fatal("Block没有暂停双向关联")
	}
	h.Unblock()
	if client.value != 0 {
		t.Fatal("嵌套Block提前恢复")
	}
	h.Unblock()
	if client.value != 50 {
		t.Fatal("恢复关联时没有补发实际状态")
	}
	h.Disconnect()
	h.Disconnect()
	client.change.Emit(90)
	sv.SetScrollY(60)
	if client.value != 50 || sv.ScrollY() != 60 || len(sv.clientBindings) != 0 {
		t.Fatal("解绑后仍有连接")
	}
	h = sv.BindScroll(layout.DirectionVertical, client)
	win.Destroy()
	if len(sv.clientBindings) != 0 {
		t.Fatal("宿主销毁后仍保留连接，不能依赖调用方再次解绑")
	}
	client.change.Emit(100)
	h.Unblock()
	h.Disconnect()
	if len(sv.clientBindings) != 0 {
		t.Fatal("宿主销毁未清除连接")
	}
}

func TestScrollViewExternalSyncReentrancy(t *testing.T) {
	sv := NewScrollView()
	sv.SetChild(&mockWidget{size: geometry.Size{Width: 100, Height: 1000}})
	sv.Arrange(geometry.Rect(0, 0, 100, 100))
	first, second := new(scrollClientProbe), new(scrollClientProbe)
	h := sv.BindScroll(layout.DirectionVertical, first)
	defer h.Disconnect()
	sv.BindScroll(layout.DirectionVertical, second)
	once := false
	first.onSet = func(stage string) {
		if stage == "max" && !once {
			once = true
			sv.SetScrollY(80)
		}
		// 即使错误的适配器在接收状态时回发请求，也不能产生回声。
		first.change.Emit(500)
	}
	sv.SetScrollY(40)
	if !once || sv.ScrollY() != 80 || first.value != 80 || second.value != 80 {
		t.Fatal("旧同步覆盖重入后的状态", sv.ScrollY(), first, second)
	}
	first.onSet = func(stage string) {
		if stage == "max" {
			h.Disconnect()
		}
	}
	before := first.values
	sv.SetScrollY(90)
	if first.values != before || second.value != 90 {
		t.Fatal("解绑回调后仍调用客户端")
	}
}

func TestScrollViewExternalSyncUnchangedReentrantLayout(t *testing.T) {
	sv := NewScrollView()
	sv.SetChild(&mockWidget{size: geometry.Size{Width: 100, Height: 1000}})
	sv.Arrange(geometry.Rect(0, 0, 100, 100))
	client := new(scrollClientProbe)
	h := sv.BindScroll(layout.DirectionVertical, client)
	defer h.Disconnect()
	client.onSet = func(stage string) {
		if stage == "max" {
			sv.Arrange(sv.Rect())
		}
	}
	sv.SetScrollY(40)
	if client.value != 40 || sv.ScrollY() != 40 {
		t.Fatal("同值重入布局阻止提交实际偏移")
	}
}

func TestScrollViewExternalCallbackDestroysHost(t *testing.T) {
	for _, phase := range []string{"connect", "page", "deferred-page"} {
		t.Run(phase, func(t *testing.T) {
			sv := NewScrollView()
			sv.SetChild(&mockWidget{size: geometry.Size{Width: 100, Height: 1000}})
			win := testWindowWithSurface(&window{})
			win.SetWidget(sv)
			defer win.Destroy()
			sv.Arrange(geometry.Rect(0, 0, 100, 100))
			client := new(scrollClientProbe)
			if phase == "deferred-page" {
				win.framePainting = true
			}
			if phase == "connect" {
				client.onConnect = win.Destroy
			} else {
				client.onSet = func(stage string) {
					if stage == "page" {
						win.Destroy()
					}
				}
			}
			if h := sv.BindScroll(layout.DirectionVertical, client); h != nil || len(sv.clientBindings) != 0 || client.values != 0 {
				t.Fatalf("宿主在外部回调中销毁后仍完成了绑定或写入值：handle=%v bindings=%d values=%d destroyed=%t", h, len(sv.clientBindings), client.values, sv.Destroyed())
			}
			win.framePainting = false
			win.finishDestroy()
			client.change.Emit(90)
			if sv.ScrollY() != 0 {
				t.Fatal("销毁后的客户端仍请求滚动")
			}
		})
	}
}

// 小数内容/视口的末端必须可达；快照、滚动条、setter、Reveal和滚轮共享同一范围。
func TestScrollViewFractionalEndIsReachable(t *testing.T) {
	for _, virtual := range []bool{false, true} {
		for _, direction := range []ScrollDirection{ScrollBoth, ScrollVertical, ScrollHorizontal} {
			for _, method := range []string{"setter", "reveal", "wheel"} {
				t.Run(fmt.Sprintf("virtual=%t/direction=%v/%s", virtual, direction, method), func(t *testing.T) {
					size := geometry.Size{Width: 200.5, Height: 300.25}
					sv := NewScrollView()
					sv.SetDirection(direction)
					if virtual {
						sv.SetChild(&extentScrollContent{size: size})
					} else {
						sv.SetChild(&mockWidget{size: size})
					}
					win := testWindowWithSurface(&window{})
					win.width, win.height = 99.25, 100.75
					win.SetWidget(sv)
					defer win.SetWidget(nil)
					win.layoutContent()
					switch method {
					case "setter":
						sv.SetScrollX(1000)
						sv.SetScrollY(1000)
					case "reveal":
						sv.ScrollIntoView(geometry.Rect(size.Width-1, size.Height-1, 1, 1))
					case "wheel":
						if err := win.DispatchEvent(events.WheelEvent{Position: geometry.Point{X: 10, Y: 10}, DeltaX: 1000, DeltaY: 1000, Mode: events.WheelDeltaPixel}); err != nil {
							t.Fatal(err)
						}
					}
					area, info := sv.contentAreaSize(), sv.Snapshot()
					for _, axis := range []struct {
						enabled                                               bool
						content, viewport, offset, reported, barMax, barValue float32
					}{
						{sv.canScrollX(), sv.contentWidth, area.Width, sv.ScrollX(), info.MaxScrollX, sv.hbar.max, sv.hbar.value},
						{sv.canScrollY(), sv.contentHeight, area.Height, sv.ScrollY(), info.MaxScrollY, sv.vbar.max, sv.vbar.value},
					} {
						if !axis.enabled {
							if axis.offset != 0 || axis.reported != 0 {
								t.Fatal("禁用轴仍可滚动")
							}
							continue
						}
						end := float64(axis.offset) + float64(axis.viewport)
						if end < float64(axis.content) || end-float64(axis.content) >= float64(math.Nextafter32(axis.offset, float32(math.Inf(1)))-axis.offset) || axis.offset != axis.reported || axis.offset != axis.barMax || axis.offset != axis.barValue {
							t.Fatalf("末端被裁切、过量留白或范围不一致：%+v", axis)
						}
					}
				})
			}
		}
	}
}

func TestScrollViewSubDIPOverflowRemainsReachable(t *testing.T) {
	sv := NewScrollView()
	sv.SetDirection(ScrollVertical)
	sv.SetChild(&mockWidget{size: geometry.Size{Width: 20, Height: 100.25}})
	sv.Arrange(geometry.Rect(0, 0, 80, 100))
	sv.SetScrollY(1000)
	if sv.ScrollY() != .25 || sv.Snapshot().MaxScrollY != .25 || sv.vbar.max != .25 {
		t.Fatal("不足1 DIP的溢出仍被向下取整成不可滚动")
	}
}

// --- 滚动视口、内置条与外框绘制 ---

func scrollFrameScope(sv *ScrollView, radius float32) *StyleScope {
	sv.SetStyleName("editor")
	scope := NewStyleScope()
	scope.SetStyleSheet(style.Sheet(
		style.Name("editor").BorderWidth(0).Radius(0),
		style.Name("editor").Part("frame").BackgroundColor(color.White).BorderColor(color.RGBA{R: 255, A: 255}).BorderWidth(1).Radius(radius),
		style.Name("editor").Part("frame").State(style.Focused).BorderColor(color.RGBA{B: 255, A: 255}).BorderWidth(2),
		style.Name("editor").Part("frame").State(style.Disabled).BorderWidth(2),
		style.Name("editor").Part("trough").BackgroundColor(color.RGBA{G: 255, A: 255}).Radius(4),
		style.Name("editor").Part("thumb").BackgroundColor(color.RGBA{G: 128, A: 255}).Radius(4),
	))
	scope.SetChild(sv)
	return scope
}

func TestScrollViewFrameContainsViewportAndBars(t *testing.T) {
	sv := NewScrollView()
	content := &mockWidget{size: geometry.Size{Width: 200, Height: 300}}
	sv.SetChild(content)
	scope := scrollFrameScope(sv, 0)
	win := testWindowWithSurface(&window{})
	win.SetWidget(scope)
	defer win.Destroy()
	content.SetFocusable(true)
	sv.Measure(layout.Tight(geometry.Size{Width: 100, Height: 100}))
	sv.Arrange(geometry.Rect(10, 20, 100, 100))
	want := geometry.Rect(2, 2, 88, 88)
	if sv.viewport.Rect() != want || sv.vbar.Rect() != geometry.Rect(90, 2, 8, 88) || sv.hbar.Rect() != geometry.Rect(2, 90, 88, 8) {
		t.Fatalf("frame geometry: viewport=%v vbar=%v hbar=%v", sv.viewport.Rect(), sv.vbar.Rect(), sv.hbar.Rect())
	}
	if info := sv.Snapshot(); info.MaxScrollX != 112 || info.MaxScrollY != 212 || len(info.Children) != 1 {
		t.Fatalf("frame range or semantic children: %+v", info)
	}
	win.SetFocusedWidget(content)
	sv.Arrange(sv.Rect())
	if !sv.ContainsFocus() || sv.viewport.Rect() != want {
		t.Fatal("focus moved viewport")
	}
	sv.ScrollIntoView(geometry.Rect(199, 299, 1, 1))
	if sv.ScrollX() != 112 || sv.ScrollY() != 212 || content.Rect().Pos != (geometry.Point{X: -112, Y: -212}) {
		t.Fatal("framed reveal used outer coordinates")
	}
	sv.SetEnabled(false)
	sv.Arrange(sv.Rect())
	if sv.viewport.Rect() != want {
		t.Fatal("disabled frame changed wrapping")
	}
}

func TestScrollViewFrameMeasureAndTinyAllocations(t *testing.T) {
	sv := NewScrollView()
	sv.SetChild(&mockWidget{size: geometry.Size{Width: 30, Height: 20}})
	scope := scrollFrameScope(sv, 0)
	defer scope.destroy(scope)
	if got := sv.Measure(layout.Unbounded()).Size; got != (geometry.Size{Width: 34, Height: 24}) {
		t.Fatalf("unbounded frame measurement: %v", got)
	}
	for _, size := range []geometry.Size{{Width: 100, Height: 100}, {Width: 3, Height: 2}, {}, {Width: 1, Height: 100}} {
		sv.Measure(layout.Tight(size))
		sv.Arrange(geometry.Rectangle{Size: size})
		for _, w := range []Widget{sv.viewport, sv.vbar, sv.hbar} {
			r := w.Rect()
			if r.X < 0 || r.Y < 0 || r.Width < 0 || r.Height < 0 || r.X+r.Width > size.Width || r.Y+r.Height > size.Height {
				t.Fatalf("child outside tiny frame: size=%v rect=%v", size, r)
			}
		}
	}
	sv.Arrange(geometry.Rect(0, 0, 100, 100))
	if sv.vbar.Visible() || sv.hbar.Visible() || sv.viewport.Rect() != geometry.Rect(2, 2, 96, 96) {
		t.Fatal("short content should have a framed viewport without bars")
	}
}

type frameMeasuredContent struct {
	WidgetBase
	constraint layout.Constraint
	viewport   geometry.Size
}

func (c *frameMeasuredContent) Measure(cs layout.Constraint) layout.Measurement {
	c.constraint = cs
	return layout.MeasuredWithBaseline(cs.Clamp(geometry.Size{Width: 30, Height: 20}), 12)
}
func (c *frameMeasuredContent) ContentSize() geometry.Size {
	return geometry.Size{Width: 200, Height: 300}
}
func (c *frameMeasuredContent) LayoutVisible(size geometry.Size, _ geometry.Point) {
	c.viewport = size
}

func TestScrollViewFrameScrollableMeasurement(t *testing.T) {
	sv := NewScrollView()
	content := new(frameMeasuredContent)
	sv.SetChild(content)
	scope := scrollFrameScope(sv, 0)
	defer scope.destroy(scope)
	m := sv.Measure(layout.Loose(geometry.Size{Width: 100, Height: 100}))
	// 子项得到扣除稳定外框后的宽度；横条占高，基线仅增加顶部边距。
	if m.Size != (geometry.Size{Width: 100, Height: 32}) || !m.HasBaseline || m.Baseline != 14 || content.constraint.Min.Width != 96 || content.constraint.Max.Width != 96 {
		t.Fatalf("virtual frame measurement: result=%+v constraint=%+v", m, content.constraint)
	}
	sv.Arrange(geometry.Rect(0, 0, 100, 100))
	if content.viewport != (geometry.Size{Width: 88, Height: 88}) || content.Rect().Pos != (geometry.Point{}) {
		t.Fatalf("virtual content did not retain viewport-local coordinates: area=%v rect=%v", content.viewport, content.Rect())
	}
	m = sv.Measure(layout.Unbounded())
	if content.constraint.Max != (geometry.Size{Width: layout.Inf, Height: layout.Inf}) || m.Size != (geometry.Size{Width: 34, Height: 24}) || m.Baseline != 14 {
		t.Fatalf("unbounded virtual frame: result=%+v constraint=%+v", m, content.constraint)
	}
}

// 在无圆角的不透明预乘 sRGB 色带内部取样；整数和分数缩放均不使用容差。
// 角区独立于轨道，默认留白；半透明角区只合成一次，Spacing 不得误画成角区。
func TestScrollViewOptionsPixels(t *testing.T) {
	for _, scale := range []float32{1, 1.5, 2} {
		t.Run(fmt.Sprintf("%gx", scale), func(t *testing.T) {
			setTestApplication(t, nil)
			backend, err := software.NewPainter(&widgetRenderSurface{})
			if err != nil {
				t.Fatal(err)
			}
			defer backend.Destroy()
			sv := NewScrollView()
			sv.SetStyleName("options")
			sv.SetHScrollBarOptions(ScrollBarOptions{Thickness: 10, ThumbThickness: 6, Spacing: 3})
			sv.SetVScrollBarOptions(ScrollBarOptions{Thickness: 20, ThumbThickness: 8, Spacing: 4})
			content := newPainterTestWidget(func(p Painter) { p.FillRect(geometry.Rect(0, 0, 300, 300), graphics.RGB(255, 0, 255)) })
			content.SetMinSize(geometry.Size{Width: 300, Height: 300})
			sv.SetChild(content)
			scope := NewStyleScope()
			scope.SetChild(sv)
			win := testWindowWithSurface(&window{surfaceBase: surfaceBase{rootBase: rootBase{painter: backend}}})
			win.SetWidget(scope)
			defer win.Destroy()
			for _, corner := range []struct {
				name                  string
				rule                  style.Rule
				center, topLeft, left color.RGBA
			}{
				{"unset", style.Rule{}, color.RGBA{255, 255, 255, 255}, color.RGBA{255, 255, 255, 255}, color.RGBA{255, 255, 255, 255}},
				{"solid", style.Name("options").Part("corner").BackgroundColor(color.RGBA{B: 255, A: 255}).BorderWidth(0).Radius(0), color.RGBA{B: 255, A: 255}, color.RGBA{B: 255, A: 255}, color.RGBA{B: 255, A: 255}},
				{"alpha", style.Name("options").Part("corner").BackgroundColor(color.NRGBA{R: 255, A: 128}).BorderWidth(0).Radius(0), color.RGBA{255, 127, 127, 255}, color.RGBA{255, 127, 127, 255}, color.RGBA{255, 127, 127, 255}},
				// 4 DIP圆角使首个物理像素完全在圆外，避免把AA过渡误当成纯背景。
				{"rounded-border", style.Name("options").Part("corner").BackgroundColor(color.RGBA{B: 255, A: 255}).BorderColor(color.RGBA{R: 255, A: 255}).BorderWidth(1).Radius(4), color.RGBA{B: 255, A: 255}, color.RGBA{255, 255, 255, 255}, color.RGBA{R: 255, A: 255}},
			} {
				for _, translucent := range []bool{false, true} {
					track := color.Color(color.RGBA{G: 200, A: 255})
					wantTrack := color.RGBA{G: 200, A: 255}
					if translucent {
						track = color.NRGBA{R: 255, A: 128}
						wantTrack = color.RGBA{R: 255, G: 127, B: 127, A: 255}
					}
					rules := []style.Rule{
						style.Name("options").Part("frame").BackgroundColor(color.White).BorderWidth(0).Radius(0),
						style.Name("options").Part("trough").BackgroundColor(track).BorderWidth(0).Radius(0),
						style.Name("options").Part("thumb").BackgroundColor(color.RGBA{B: 255, A: 255}).BorderWidth(0).Radius(0),
					}
					if corner.name != "unset" {
						rules = append(rules, corner.rule)
					}
					scope.SetStyleSheet(style.Sheet(rules...))
					scope.Arrange(geometry.Rect(0, 0, 100, 100))
					img, err := RenderWidget(sv, scale)
					if err != nil {
						t.Fatal(err)
					}
					for _, sample := range []struct {
						x, y float32
						want color.RGBA
					}{
						{10, 10, color.RGBA{R: 255, B: 255, A: 255}},
						{78, 10, color.RGBA{255, 255, 255, 255}},
						{82, 10, wantTrack}, {96, 10, wantTrack},
						{88, 10, color.RGBA{B: 255, A: 255}},
						{10, 88, color.RGBA{255, 255, 255, 255}},
						{10, 90, wantTrack}, {10, 94, color.RGBA{B: 255, A: 255}},
						{78, 88, color.RGBA{255, 255, 255, 255}}, {85, 95, corner.center},
						{80, 90, corner.topLeft}, {80, 95, corner.left},
					} {
						got := color.RGBAModel.Convert(img.At(int(sample.x*scale), int(sample.y*scale))).(color.RGBA)
						if got != sample.want {
							t.Fatalf("角区=%s 半透明轨道=%t (%g,%g)=%v，预期%v", corner.name, translucent, sample.x, sample.y, got, sample.want)
						}
					}
				}
			}
		})
	}
}

func TestScrollViewRoundedFramePixels(t *testing.T) {
	for _, scale := range []float32{1, 1.5, 2} {
		t.Run(fmt.Sprintf("%gx", scale), func(t *testing.T) {
			setTestApplication(t, nil)
			backend, err := software.NewPainter(&widgetRenderSurface{})
			if err != nil {
				t.Fatal(err)
			}
			defer backend.Destroy()
			content := newPainterTestWidget(func(p Painter) { p.FillRect(geometry.Rect(0, 0, 200, 300), graphics.RGB(255, 0, 255)) })
			content.SetMinSize(geometry.Size{Width: 200, Height: 300})
			sv := NewScrollView()
			sv.SetChild(content)
			scope := scrollFrameScope(sv, 12)
			win := testWindowWithSurface(&window{surfaceBase: surfaceBase{rootBase: rootBase{painter: backend}}})
			win.SetWidget(scope)
			defer win.Destroy()
			// 固定不透明 sRGB 色，采样远离文字和抗锯齿边缘；角落应保持透明。
			// 整条中心直边至少覆盖一物理像素，不采用平台字体金图或放宽容差。
			sv.Measure(layout.Tight(geometry.Size{Width: 100, Height: 100}))
			sv.Arrange(geometry.Rect(0, 0, 100, 100))
			viewport := sv.viewport.Rect()
			for _, focused := range []bool{false, true} {
				if focused {
					content.SetFocusable(true)
					win.SetFocusedWidget(content)
				}
				sv.Arrange(sv.Rect())
				if sv.viewport.Rect() != viewport {
					t.Fatal("rounded focus frame changed viewport")
				}
				img, err := RenderWidget(sv, scale)
				if err != nil {
					t.Fatal(err)
				}
				corner := color.RGBAModel.Convert(img.At(0, 0)).(color.RGBA)
				edge := color.RGBAModel.Convert(img.At(0, int(50*scale))).(color.RGBA)
				want := color.RGBA{R: 255, A: 255}
				if focused {
					want = color.RGBA{B: 255, A: 255}
				}
				if corner.A != 0 || edge != want {
					t.Fatalf("frame overwritten: corner=%v edge=%v want=%v", corner, edge, want)
				}
				// 正文和滚动条都必须留在安全内矩形，不能覆盖外框或圆角。
				for y := 0; y < img.Bounds().Dy(); y++ {
					for x := 0; x < img.Bounds().Dx(); x++ {
						c := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
						if c != (color.RGBA{R: 255, B: 255, A: 255}) && c != (color.RGBA{G: 255, A: 255}) && c != (color.RGBA{G: 128, A: 255}) {
							continue
						}
						px, py := (float32(x)+.5)/scale, (float32(y)+.5)/scale
						inner := sv.innerRect()
						if px < inner.X-.5/scale || py < inner.Y-.5/scale || px > inner.X+inner.Width+.5/scale || py > inner.Y+inner.Height+.5/scale {
							t.Fatalf("child ink escaped frame at %d,%d", x, y)
						}
					}
				}
			}
		})
	}
}

func TestScrollViewTouchCancelsChildAndSurvivesRowRecycle(t *testing.T) {
	q := newTimerTestQueue(t)
	sv := NewScrollView()
	sv.SetDirection(ScrollVertical)
	content := &mockWidget{size: geometry.Size{Width: 100, Height: 600}}
	row := newTestWidget()
	content.WidgetBase.AddChild(content, row)
	click := NewClickEventController()
	row.AddEventController(click)
	row.Arrange(geometry.Rect(0, 0, 90, 90))
	row.SetFocusable(true)
	clicked, canceled, released := 0, 0, 0
	click.ConnectClicked(func(EventContext, ClickInfo) { clicked++ })
	click.ConnectCanceled(func(GestureCancelReason) { canceled++ })
	click.ConnectReleased(func(EventContext, ClickInfo) { released++ })
	sv.SetChild(content)
	win := testWindowWithSurface(&window{})
	win.app = q.app
	win.SetWidget(sv)
	t.Cleanup(win.Destroy)
	sv.Measure(layout.Tight(geometry.Size{Width: 100, Height: 100}))
	sv.Arrange(geometry.Rect(0, 0, 100, 100))
	touchInput(t, win, 1, events.PointerDown, 20, 60)
	if click.Pressed() || win.FocusedWidget() != nil {
		t.Fatal("竞争中的轻点候选提前反馈或聚焦")
	}
	touchInput(t, win, 1, events.PointerMove, 20, 20)
	if sv.ScrollY() != 40 || canceled != 1 || released != 0 || clicked != 0 {
		t.Fatalf("首段位移或竞争错误：scroll=%v cancel=%d", sv.ScrollY(), canceled)
	}
	content.WidgetBase.RemoveChild(row)
	touchInput(t, win, 1, events.PointerMove, 20, 0)
	if sv.ScrollY() != 60 {
		t.Fatal("原始行回收取消了已获胜的 ScrollView", sv.ScrollY())
	}
	touchInput(t, win, 1, events.PointerUp, 20, 0)
	if len(win.dispatcher.touches) != 0 || win.FocusedWidget() != nil {
		t.Fatal("滚动残留路由或转移焦点")
	}
}

func TestScrollViewTouchNestedDirectionAndOwnership(t *testing.T) {
	for _, innerRange := range []bool{false, true} {
		t.Run(fmt.Sprint(innerRange), func(t *testing.T) {
			outer, inner := NewScrollView(), NewScrollView()
			outer.SetDirection(ScrollVertical)
			inner.SetDirection(ScrollVertical)
			content := &mockWidget{size: geometry.Size{Width: 100, Height: 600}}
			content.WidgetBase.AddChild(content, inner)
			height := float32(30)
			if innerRange {
				height = 500
			}
			inner.SetChild(&mockWidget{size: geometry.Size{Width: 80, Height: height}})
			outer.SetChild(content)
			win := testWindowWithSurface(&window{})
			win.SetWidget(outer)
			t.Cleanup(win.Destroy)
			outer.Measure(layout.Tight(geometry.Size{Width: 100, Height: 100}))
			outer.Arrange(geometry.Rect(0, 0, 100, 100))
			inner.Measure(layout.Tight(geometry.Size{Width: 80, Height: 90}))
			inner.Arrange(geometry.Rect(0, 0, 80, 90))
			touchInput(t, win, 1, events.PointerDown, 20, 70)
			touchInput(t, win, 1, events.PointerMove, 20, 40)
			if innerRange {
				if inner.ScrollY() != 30 || outer.ScrollY() != 0 {
					t.Fatal("内层没有优先获得滚动")
				}
			} else {
				if outer.ScrollY() != 30 || inner.ScrollY() != 0 {
					t.Fatal("无范围内层阻断父滚动")
				}
			}
			if innerRange {
				inner.SetScrollY(10000)
				touchInput(t, win, 1, events.PointerMove, 20, -1000)
				if outer.ScrollY() != 0 {
					t.Fatal("获胜后在边界转移了所有权")
				}
			}
			touchInput(t, win, 1, events.PointerUp, 20, 40)
		})
	}
}

func TestScrollViewTouchCancelAndDrawableReplacement(t *testing.T) {
	sv := NewScrollView()
	sv.SetChild(&mockWidget{size: geometry.Size{Width: 400, Height: 500}})
	win := testWindowWithSurface(&window{})
	win.SetWidget(sv)
	t.Cleanup(win.Destroy)
	sv.Measure(layout.Tight(geometry.Size{Width: 100, Height: 100}))
	sv.Arrange(geometry.Rect(0, 0, 100, 100))
	touchInput(t, win, 1, events.PointerDown, 60, 60)
	touchInput(t, win, 1, events.PointerMove, 40, 30)
	if sv.ScrollX() != 20 || sv.ScrollY() != 30 {
		t.Fatal("二维触摸滚动丢失位移")
	}
	if err := win.DispatchEvent(events.SurfaceEvent{}); err != nil {
		t.Fatal(err)
	}
	touchInput(t, win, 1, events.PointerMove, 30, 20)
	if sv.ScrollX() != 30 || sv.ScrollY() != 40 {
		t.Fatal("绘制目标撤销错误地取消触摸")
	}
	touchInput(t, win, 1, events.PointerCancel, 30, 20)
	touchInput(t, win, 1, events.PointerMove, 0, 0)
	if sv.ScrollX() != 30 || sv.ScrollY() != 40 {
		t.Fatal("原生取消后继续滚动")
	}
}

func TestScrollViewTouchButtonTap(t *testing.T) {
	setTestApplication(t, &editorTypography{})
	q := newTimerTestQueue(t)
	sv := NewScrollView()
	content := NewLinearBox(layout.DirectionVertical)
	button := NewButton()
	button.SetMinSize(geometry.Size{Height: 48})
	button.SetChild(NewLabel("Tap"))
	content.AddChild(button)
	filler := &mockWidget{size: geometry.Size{Width: 80, Height: 500}}
	content.AddChild(filler)
	sv.SetChild(content)
	win := testWindowWithSurface(&window{})
	win.app = q.app
	win.SetWidget(sv)
	t.Cleanup(win.Destroy)
	sv.Measure(layout.Tight(geometry.Size{Width: 100, Height: 100}))
	sv.Arrange(geometry.Rect(0, 0, 100, 100))
	clicks := 0
	button.ConnectClicked(func() { clicks++ })
	p := button.Snapshot().Bounds.Center()
	touchInput(t, win, 1, events.PointerDown, p.X, p.Y)
	if button.Snapshot().Pressed {
		t.Fatal("短轻点在竞争等待期提前显示按压")
	}
	touchInput(t, win, 1, events.PointerUp, p.X, p.Y)
	if clicks != 1 {
		t.Fatalf("ScrollView 中 Button 轻点失败：clicked=%d button=%v target=%T", clicks, button.Snapshot(), win.dispatcher.pick(sv, p))
	}
	if !button.Snapshot().Pressed || !button.State().Has(style.Pressed) {
		t.Fatal("点击已经完成但短轻点没有可见反馈")
	}
	q.advance(64 * time.Millisecond)
	q.dispatch(t)
	if button.Snapshot().Pressed || button.State().Has(style.Pressed) || clicks != 1 {
		t.Fatal("完成反馈未结束或重复执行点击")
	}
	touchInput(t, win, 2, events.PointerDown, p.X, p.Y)
	q.advance(100 * time.Millisecond)
	q.dispatch(t)
	if !button.Snapshot().Pressed || !button.State().Has(style.Pressed) {
		t.Fatal("按住后样式与语义快照未同时显示按压")
	}
	touchInput(t, win, 2, events.PointerMove, p.X, p.Y-12)
	if button.Snapshot().Pressed || button.State().Has(style.Pressed) || sv.ScrollY() != 12 {
		t.Fatal("滚动获胜后样式或语义残留按压")
	}
	touchInput(t, win, 2, events.PointerUp, p.X, p.Y-12)
	if clicks != 1 || len(q.s.queue) != 0 {
		t.Fatal("按住再滚动误点或残留任务")
	}
}

func TestScrollViewTouchIndependentViewports(t *testing.T) {
	root := NewFixed()
	views := [2]*ScrollView{NewScrollView(), NewScrollView()}
	for i, sv := range views {
		sv.SetMinSize(geometry.Size{Width: 100, Height: 100})
		sv.SetMaxSize(geometry.Size{Width: 100, Height: 100})
		sv.SetDirection(ScrollVertical)
		sv.SetChild(&mockWidget{size: geometry.Size{Width: 90, Height: 600}})
		root.AddChild(sv)
		root.SetChildPosition(sv, geometry.Point{X: float32(i * 150)})
	}
	win := testWindowWithSurface(&window{})
	win.SetWidget(root)
	t.Cleanup(win.Destroy)
	root.Measure(layout.Tight(geometry.Size{Width: 250, Height: 100}))
	root.Arrange(geometry.Rect(0, 0, 250, 100))
	touchInput(t, win, 1, events.PointerDown, 20, 70)
	touchInput(t, win, 2, events.PointerDown, 170, 70)
	touchInput(t, win, 1, events.PointerMove, 20, 40)
	touchInput(t, win, 2, events.PointerMove, 170, 20)
	if views[0].ScrollY() != 30 || views[1].ScrollY() != 50 {
		t.Fatal("独立视口抢占或串扰")
	}
	touchInput(t, win, 1, events.PointerCancel, 20, 40)
	touchInput(t, win, 2, events.PointerMove, 170, 0)
	touchInput(t, win, 2, events.PointerUp, 170, 0)
	if views[0].ScrollY() != 30 || views[1].ScrollY() != 70 || len(win.dispatcher.touches) != 0 {
		t.Fatal("取消一个视口影响了另一触点")
	}
}

func TestScrollViewFractionalInputAndGeometry(t *testing.T) {
	sv := NewScrollView()
	content := &mockWidget{size: geometry.Size{Width: 200.5, Height: 300.25}}
	sv.SetChild(content)
	win := testWindowWithSurface(&window{})
	win.width, win.height = 100, 100
	win.SetWidget(sv)
	defer win.Destroy()
	win.layoutContent()
	var local geometry.Point
	motion := NewMotionEventController()
	motion.ConnectMotion(func(_ EventContext, info MotionInfo) { local = info.Position })
	content.AddEventController(motion)
	sv.SetScrollX(.125)
	sv.SetScrollY(.25)
	if content.Rect().X != -.125 || content.Rect().Y != -.25 || content.Snapshot().Bounds.Y != -.25 {
		t.Fatal("布局或语义重新量化位置", content.Rect(), content.Snapshot().Bounds)
	}
	if err := win.DispatchEvent(events.PointerEvent{EventType: events.PointerMove, Position: geometry.Point{X: 10, Y: 20}}); err != nil {
		t.Fatal(err)
	}
	if local != (geometry.Point{X: 10.125, Y: 20.25}) {
		t.Fatal("命中与实际偏移不一致", local)
	}
	send := func(e events.WheelEvent) {
		t.Helper()
		e.Position = geometry.Point{X: 10, Y: 20}
		if err := win.DispatchEvent(e); err != nil {
			t.Fatal(err)
		}
	}
	for range 8 {
		send(events.WheelEvent{DeltaY: .125})
	}
	if sv.ScrollY() != 1.25 {
		t.Fatal("细分距离没有逐次累积", sv.ScrollY())
	}
	sv.SetLineHeight(2.5)
	send(events.WheelEvent{DeltaY: .125, Mode: events.WheelDeltaStep, Continuity: events.WheelContinuityContinuous})
	if sv.ScrollY() != 1.5625 {
		t.Fatal("连续Step误作Pixel或丢失小数", sv.ScrollY())
	}
	send(events.WheelEvent{DeltaY: .25, Modifiers: events.ModifierShift})
	if sv.ScrollX() != .375 {
		t.Fatal("Shift转向量化", sv.ScrollX())
	}
	send(events.WheelEvent{DeltaY: 1, Phase: events.ScrollEnd, MomentumPhase: events.ScrollBegin})
	if sv.ScrollY() != 2.5625 {
		t.Fatal("双阶段重复累计位移")
	}
	for _, e := range []events.WheelEvent{{Phase: events.ScrollEnd}, {DeltaY: 50, Phase: events.ScrollCancel}, {DeltaY: 50, MomentumPhase: events.ScrollCancel}, {DeltaY: float32(math.NaN())}, {DeltaY: float32(math.Inf(1))}} {
		send(e)
	}
	if sv.ScrollY() != 2.5625 {
		t.Fatal("空阶段／取消／无效样本改变位置")
	}
	sv.SetScrollY(float32(math.NaN()))
	sv.SetScrollY(float32(math.Inf(1)))
	if sv.ScrollY() != 2.5625 {
		t.Fatal("非有限setter污染位置")
	}
	send(events.WheelEvent{DeltaY: math.MaxFloat32, Mode: events.WheelDeltaStep})
	if sv.ScrollY() != 208.25 || sv.vbar.value != 208.25 {
		t.Fatal("有限大步长溢出或条状态不一致", sv.ScrollY())
	}
	sv.ScrollIntoView(geometry.Rect(.125, 2.125, .25, .25))
	if sv.ScrollY() != 2.125 || sv.ScrollX() != .125 {
		t.Fatal("Reveal没有保留目标小数", sv.ScrollX(), sv.ScrollY())
	}
}

func TestScrollViewTouchRetainsSubDIPMotion(t *testing.T) {
	sv := NewScrollView()
	sv.SetDirection(ScrollVertical)
	sv.SetChild(&mockWidget{size: geometry.Size{Width: 80, Height: 500}})
	win := testWindowWithSurface(&window{})
	win.width, win.height = 100, 100
	win.SetWidget(sv)
	defer win.Destroy()
	win.layoutContent()
	touchInput(t, win, 1, events.PointerDown, 20, 80)
	touchInput(t, win, 1, events.PointerMove, 20, 60.125)
	for _, y := range []float32{60, 59.875, 59.75, 60, 60.25} {
		touchInput(t, win, 1, events.PointerMove, 20, y)
		if sv.ScrollY() != 80-y {
			t.Fatal("慢速触摸丢失小数或反向位移", y, sv.ScrollY())
		}
	}
	touchInput(t, win, 1, events.PointerUp, 20, 60.25)
	if sv.ScrollY() != 19.75 || len(win.dispatcher.touches) != 0 {
		t.Fatal("结束残留或生成额外位移")
	}
}

// 使用已有帧时钟验证实际分发和逐帧几何，不依赖等待或原生桌面。
func scrollMotionFixture(t *testing.T) (*ScrollView, *window, *time.Time, func(time.Duration)) {
	t.Helper()
	now := time.Unix(100, 0)
	app := &application{timers: newTimerScheduler(func(func()) {}, func() time.Time { return now })}
	w := testWindowWithSurface(&window{surfaceBase: surfaceBase{rootBase: rootBase{app: app}, platformWindow: &showTestWindow{}}})
	w.width, w.height = 100, 100
	sv := NewScrollView()
	sv.SetChild(&mockWidget{size: geometry.Size{Width: 1000, Height: 2000}})
	sv.SetLineHeight(40)
	w.SetWidget(sv)
	w.layoutContent()
	t.Cleanup(w.Destroy)
	advance := func(delta time.Duration) {
		t.Helper()
		now = now.Add(delta)
		if !w.beginFrame() {
			t.Fatal("帧源拒绝测试帧")
		}
		w.endFrame()
	}
	return sv, w, &now, advance
}

func sendScrollWheel(t *testing.T, w *window, e events.WheelEvent) {
	t.Helper()
	e.Position = geometry.Point{X: 20, Y: 20}
	if err := w.DispatchEvent(e); err != nil {
		t.Fatal(err)
	}
}

func TestScrollViewSmoothWheelTargetsAndGeometry(t *testing.T) {
	sv, w, _, advance := scrollMotionFixture(t)
	if sv.SmoothWheel() {
		t.Fatal("默认改变了即时滚轮行为")
	}
	sv.SetSmoothWheel(true)
	send := func(delta float32) {
		sendScrollWheel(t, w, events.WheelEvent{DeltaY: delta, Mode: events.WheelDeltaStep})
	}
	send(1)
	send(1)
	if sv.ScrollY() != 0 || sv.motion.target.Y != 80 {
		t.Fatal("尚未绘制就提前提交目标，或同向累计丢失", sv.ScrollY(), sv.motion.target)
	}
	advance(60 * time.Millisecond)
	// EaseOutCubic 在一半时刻完成7/8距离；各观察者必须仍看到实际70 DIP。
	if sv.ScrollY() != 70 || sv.Child().Rect().Y != -70 || sv.Snapshot().ScrollY != 70 || sv.vbar.value != 70 {
		t.Fatal("实际位置、布局、语义或滚动条不同步", sv.ScrollY(), sv.Child().Rect())
	}
	send(-.25)
	if sv.motion.target.Y != 60 || sv.ScrollY() != 70 {
		t.Fatal("反向输入沿旧目标继续前进", sv.motion.target, sv.ScrollY())
	}
	advance(120 * time.Millisecond)
	if sv.ScrollY() != 60 || sv.motion.kind != scrollMotionIdle || sv.motion.frame != nil || sv.motion.context != nil {
		t.Fatal("目标未精确到达或残留连接")
	}
	send(1)
	sv.SetSmoothWheel(false)
	if sv.ScrollY() != 100 || sv.motion.kind != scrollMotionIdle {
		t.Fatal("关闭平滑没有落实未完成目标")
	}
}

func TestScrollViewSmoothWheelDirectInputAndEmptyPhases(t *testing.T) {
	for _, sample := range []events.WheelEvent{
		{DeltaY: .25, Mode: events.WheelDeltaPixel},
		{DeltaY: .25, Mode: events.WheelDeltaStep, Continuity: events.WheelContinuityContinuous},
		{DeltaY: .25, Mode: events.WheelDeltaStep, Phase: events.ScrollUpdate},
		{DeltaY: .25, Mode: events.WheelDeltaStep, MomentumPhase: events.ScrollUpdate},
		{Phase: events.ScrollBegin}, {Phase: events.ScrollCancel}, {MomentumPhase: events.ScrollEnd},
	} {
		t.Run(fmt.Sprintf("%+v", sample), func(t *testing.T) {
			sv, w, _, _ := scrollMotionFixture(t)
			sv.SetSmoothWheel(true)
			sendScrollWheel(t, w, events.WheelEvent{DeltaY: 1, Mode: events.WheelDeltaStep})
			sendScrollWheel(t, w, sample)
			want := sample.DeltaY
			if sample.Mode == events.WheelDeltaStep {
				want *= 40
			}
			if sv.ScrollY() != want || sv.motion.kind != scrollMotionIdle {
				t.Fatal("连续输入被插值、继承旧目标或空阶段未终止运动", sv.ScrollY(), sv.motion)
			}
		})
	}
}

func TestScrollViewSmoothWheelExplicitTakeoverAndLifecycle(t *testing.T) {
	for _, operation := range []string{"same", "reveal", "hide", "disable", "host", "detach", "replace", "direction", "press"} {
		t.Run(operation, func(t *testing.T) {
			sv, w, _, advance := scrollMotionFixture(t)
			sv.SetSmoothWheel(true)
			sendScrollWheel(t, w, events.WheelEvent{DeltaY: 1, Mode: events.WheelDeltaStep})
			switch operation {
			case "same":
				sv.SetScrollY(0)
			case "reveal":
				sv.ScrollIntoView(geometry.Rect(0, 150, 1, 1))
			case "hide":
				sv.SetVisible(false)
			case "disable":
				sv.SetEnabled(false)
			case "host":
				_ = w.DispatchEvent(events.VisibilityEvent{Visible: false})
			case "detach":
				w.SetWidget(nil)
			case "replace":
				sv.SetChild(&mockWidget{size: geometry.Size{Width: 500, Height: 500}})
			case "direction":
				sv.SetDirection(ScrollHorizontal)
			case "press":
				editorPointer(t, w, events.PointerDown, geometry.Point{X: 20, Y: 20}, 0)
			}
			if sv.motion.kind != scrollMotionIdle || sv.motion.frame != nil || sv.motion.context != nil {
				t.Fatal("接管或生命周期变化保留了旧运动")
			}
			before := sv.ScrollY()
			if operation == "host" {
				_ = w.DispatchEvent(events.VisibilityEvent{Visible: true})
			}
			advance(time.Second)
			if sv.ScrollY() != before {
				t.Fatal("旧帧覆盖了接管后的实际位置")
			}
		})
	}
}

func TestScrollViewSmoothWheelRefinementAndRange(t *testing.T) {
	sv, w, _, advance := scrollMotionFixture(t)
	sv.SetSmoothWheel(true)
	sendScrollWheel(t, w, events.WheelEvent{DeltaY: 2, Mode: events.WheelDeltaStep})
	advance(60 * time.Millisecond)
	// 模拟排版将浏览锚点下移10 DIP；当前和后续目标必须一起平移。
	sv.scrollIntoView(geometry.Rect(0, sv.ScrollY()+10, 92, 92), true)
	if sv.motion.kind != scrollMotionWheel || sv.motion.from.Y != 10 || sv.motion.target.Y != 90 || sv.ScrollY() != 80 {
		t.Fatal("布局校正被当成显式导航或未修正运动基准", sv.ScrollY(), sv.motion)
	}
	advance(60 * time.Millisecond)
	if sv.ScrollY() != 90 {
		t.Fatal("下一帧撤销了锚点校正", sv.ScrollY())
	}
	sendScrollWheel(t, w, events.WheelEvent{DeltaY: 100, Mode: events.WheelDeltaStep})
	content := sv.Child().(*mockWidget)
	content.size.Height = 200
	content.RequestLayout()
	sv.Arrange(sv.Rect())
	if sv.motion.target.Y != 108 {
		t.Fatal("范围收缩未钳制目标", sv.motion.target)
	}
	content.size.Height = 2000
	content.RequestLayout()
	sv.Arrange(sv.Rect())
	advance(120 * time.Millisecond)
	if sv.ScrollY() != 108 {
		t.Fatal("范围恢复后重放了已丢弃的滚动距离")
	}
}

func TestScrollViewSmoothWheelClientReentry(t *testing.T) {
	for _, destroy := range []bool{false, true} {
		t.Run(fmt.Sprint(destroy), func(t *testing.T) {
			sv, w, now, advance := scrollMotionFixture(t)
			sv.SetSmoothWheel(true)
			client := &scrollClientProbe{}
			h := sv.BindScroll(layout.DirectionVertical, client)
			defer h.Disconnect()
			client.onSet = func(property string) {
				if property != "value" || client.value == 0 {
					return
				}
				client.onSet = nil
				if destroy {
					w.Destroy()
				} else {
					sv.SetScrollY(7)
				}
			}
			sendScrollWheel(t, w, events.WheelEvent{DeltaY: 1, Mode: events.WheelDeltaStep})
			*now = now.Add(60 * time.Millisecond)
			if w.beginFrame() {
				w.endFrame()
			}
			if sv.motion.kind != scrollMotionIdle || sv.motion.frame != nil || !destroy && sv.ScrollY() != 7 {
				t.Fatal("旧帧覆盖了同步客户端的接管", sv.ScrollY(), sv.motion)
			}
			if !destroy {
				advance(time.Second)
				if sv.ScrollY() != 7 {
					t.Fatal("残留帧再次写入位置")
				}
			}
		})
	}
}

func TestScrollViewSmoothWheelFrameCadence(t *testing.T) {
	for _, cadence := range []time.Duration{time.Second / 60, time.Second / 120, time.Second / 144, 500 * time.Millisecond} {
		t.Run(cadence.String(), func(t *testing.T) {
			sv, w, _, advance := scrollMotionFixture(t)
			sv.SetSmoothWheel(true)
			sendScrollWheel(t, w, events.WheelEvent{DeltaY: 2, Mode: events.WheelDeltaStep})
			previous := float32(0)
			for elapsed := time.Duration(0); elapsed < 120*time.Millisecond; {
				delta := min(cadence, 120*time.Millisecond-elapsed)
				advance(delta)
				elapsed += delta
				if sv.ScrollY() < previous || sv.ScrollY() > 80 {
					t.Fatal("不同帧间隔造成反向或越界")
				}
				previous = sv.ScrollY()
			}
			if sv.ScrollY() != 80 || sv.motion.kind != scrollMotionIdle {
				t.Fatal("帧率影响最终距离或终止")
			}
		})
	}
}

func timedScrollTouch(t *testing.T, w *window, id events.PointerID, kind events.EventType, at time.Duration, x, y float32) {
	t.Helper()
	if err := w.DispatchEvent(events.PointerEvent{Timestamp: at, PointerType: events.PointerTypeTouch, ID: id, EventType: kind, Position: geometry.Point{X: x, Y: y}}); err != nil {
		t.Fatal(err)
	}
}

func flingScrollFixture(t *testing.T, sv *ScrollView, w *window) {
	t.Helper()
	timedScrollTouch(t, w, 1, events.PointerDown, time.Second, 80, 80)
	timedScrollTouch(t, w, 1, events.PointerMove, time.Second+20*time.Millisecond, 70, 60)
	timedScrollTouch(t, w, 1, events.PointerMove, time.Second+40*time.Millisecond, 60, 40)
	timedScrollTouch(t, w, 1, events.PointerUp, time.Second+60*time.Millisecond, 50, 20)
	if sv.ScrollX() != 30 || sv.ScrollY() != 60 || sv.motion.kind != scrollMotionInertia {
		t.Fatal("正常触摸释放未开始惯性", sv.ScrollX(), sv.ScrollY(), sv.motion)
	}
	if len(w.dispatcher.touches) != 0 || w.dispatcher.captureTarget != nil || sv.touch.gesture != nil {
		t.Fatal("惯性保留了原始触摸会话／捕获")
	}
}

func TestTouchInertiaPlatformCurves(t *testing.T) {
	// 固定参考值：Android 按 Android 15 OverScroller 的控制点独立二分求值，
	// iOS 按 0.998 的逐毫秒衰减率独立计算。时间窄化到纳秒的误差小于容差。
	for _, tc := range []struct {
		goos                       string
		speed, seconds, at100, end float64
	}{
		{"android", 500, 0.33327026489836276, 38.4113787004874, 58.32229635721348},
		{"android", 1000, 0.5551817750854164, 88.73692086708714, 194.31362127989576},
		{"android", 3000, 1.2465913970501308, 291.8353913740617, 1308.9209669026375},
		{"ios", 500, 1.9540548385546919, 45.31292539449359, 244.75491825156283},
		{"ios", 1000, 2.3002817396041833, 90.62585078898718, 494.50483483479024},
		{"ios", 3000, 2.8490383945085207, 271.8775523669615, 1493.5045011676998},
		{"linux", 1000, .7675283643313486, 75.1980606509956, 165},
		{"windows", 1000, .7675283643313486, 75.1980606509956, 165},
		{"darwin", 1000, .7675283643313486, 75.1980606509956, 165},
	} {
		t.Run(fmt.Sprintf("%s/%g", tc.goos, tc.speed), func(t *testing.T) {
			curve := newTouchInertiaCurve(tc.goos, tc.speed, 1)
			if math.Abs(curve.duration.Seconds()-tc.seconds) > 1e-9 {
				t.Fatal("惯性持续时间偏离参考", curve.duration, tc.seconds)
			}
			if curve.distance(-time.Second) != 0 || curve.distance(0) != 0 {
				t.Fatal("释放时刻产生位移")
			}
			for _, sample := range []struct {
				at   time.Duration
				want float64
			}{{100 * time.Millisecond, tc.at100}, {curve.duration, tc.end}, {curve.duration + time.Second, tc.end}} {
				if got := curve.distance(sample.at) * tc.speed; math.Abs(got-sample.want) > 1e-5 {
					t.Fatal("惯性位移偏离独立参考", sample.at, got, sample.want)
				}
			}
			var previous, previousStep float64
			for at := time.Millisecond; at < curve.duration; at += time.Millisecond {
				value := curve.distance(at) * tc.speed
				step := value - previous
				if step <= 0 || previousStep > 0 && step > previousStep+1e-9 {
					t.Fatal("惯性反向或加速", at, step, previousStep)
				}
				previous, previousStep = value, step
			}
		})
	}
	for _, goos := range []string{"android", "ios", "linux"} {
		for _, speed := range []float64{0, -100, 39.99, math.NaN(), math.Inf(1), math.Inf(-1)} {
			curve := newTouchInertiaCurve(goos, speed, 1)
			if curve.duration != 0 || curve.distance(time.Second) != 0 {
				t.Fatal("无效速度产生惯性", goos, speed, curve)
			}
		}
		if newTouchInertiaCurve(goos, scrollInertiaMinSpeed, 1).duration <= 0 {
			t.Fatal("最小有效速度无法启动惯性", goos)
		}
	}
	if curve := newTouchInertiaCurve("android", math.MaxFloat64, 1); curve.duration != 0 {
		t.Fatal("不可表示的持续时间发生溢出", curve)
	}
}

func TestTouchInertiaAndroidTail(t *testing.T) {
	// Android 15 控制点独立高精度二分参考，保留释放后400–550 ms的低速尾段。
	curve := newTouchInertiaCurve("android", 1000, 1)
	for _, sample := range []struct {
		milliseconds int
		want         float64
	}{
		{400, 187.1344548943109},
		{450, 191.21731271457656},
		{500, 193.50974262799852},
		{550, 194.30690752691268},
	} {
		got := 1000 * curve.distance(time.Duration(sample.milliseconds)*time.Millisecond)
		if math.Abs(got-sample.want) > 1e-5 {
			t.Fatal("Android尾段提前结束或偏离原生样条", sample.milliseconds, got, sample.want)
		}
	}
	// 最后一帧只剩亚像素位移；不能以有感速度切断后跳到终点。
	end := 1000 * curve.distance(curve.duration)
	last := 1000 * curve.distance(curve.duration-time.Second/60)
	if remaining := end - last; remaining <= 0 || remaining > .1 {
		t.Fatal("Android结束时仍有明显位移", remaining)
	}
}

func TestScrollViewTouchInertiaMobileCurvesAndCadence(t *testing.T) {
	for _, tc := range []struct {
		goos       string
		at100, end float32
	}{{"android", 88.73692086708714, 194.31362127989584}, {"ios", 90.62585078898718, 494.50483483479024}} {
		for _, cadence := range []time.Duration{time.Second / 60, time.Second / 120, time.Second / 144, time.Second} {
			t.Run(tc.goos+"/"+cadence.String(), func(t *testing.T) {
				sv, w, _, advance := scrollMotionFixture(t)
				flingScrollFixture(t, sv, w)
				// 在真实分发产生的活动上选择另一平台的纯计算值，桌面也能验证
				// 移动曲线与同一套帧、几何和边界管理的组合。终点采用独立参考。
				sv.motion.curve = newTouchInertiaCurve(tc.goos, 1000, 1)
				sv.motion.target = geometry.Point{X: 30 + tc.end/2, Y: 60 + tc.end}
				advance(100 * time.Millisecond)
				if math.Abs(float64(sv.ScrollY()-(60+tc.at100))) > .001 || math.Abs(float64(sv.ScrollX()-(30+tc.at100/2))) > .001 {
					t.Fatal("移动端曲线未保持释放初速与两轴相对方向", sv.ScrollX(), sv.ScrollY())
				}
				previous := sv.ScrollY()
				for elapsed := 100 * time.Millisecond; elapsed < sv.motion.curve.duration; {
					delta := min(cadence, sv.motion.curve.duration-elapsed)
					advance(delta)
					elapsed += delta
					if sv.ScrollY() < previous || sv.Child().Rect().Y != -sv.ScrollY() || sv.vbar.value != sv.ScrollY() || sv.Child().Snapshot().Bounds.Y != -sv.ScrollY() {
						t.Fatal("帧间隔改变方向或几何关系", elapsed, sv.ScrollY())
					}
					previous = sv.ScrollY()
				}
				if sv.motion.kind != scrollMotionIdle || sv.motion.frame != nil || math.Abs(float64(sv.ScrollY()-(60+tc.end))) > .001 {
					t.Fatal("移动端惯性未到达截断终点并停止", sv.ScrollY(), sv.motion)
				}
			})
		}
	}
}

func TestScrollViewTouchInertiaMobileAxisBounds(t *testing.T) {
	for _, tc := range []struct {
		goos       string
		at100, end float32
	}{{"android", 88.73692086708714, 194.31362127989584}, {"ios", 90.62585078898718, 494.50483483479024}} {
		t.Run(tc.goos, func(t *testing.T) {
			sv, w, _, advance := scrollMotionFixture(t)
			edge := sv.scrollRange().Width
			sv.SetScrollX(edge - 40)
			timedScrollTouch(t, w, 1, events.PointerDown, time.Second, 80, 80)
			timedScrollTouch(t, w, 1, events.PointerMove, time.Second+20*time.Millisecond, 70, 60)
			timedScrollTouch(t, w, 1, events.PointerMove, time.Second+40*time.Millisecond, 60, 40)
			timedScrollTouch(t, w, 1, events.PointerUp, time.Second+60*time.Millisecond, 50, 20)
			if sv.motion.kind != scrollMotionInertia || sv.ScrollX() != edge-10 {
				t.Fatal("边界前释放没有产生惯性", sv.ScrollX(), sv.motion)
			}
			sv.motion.curve = newTouchInertiaCurve(tc.goos, 1000, 1)
			sv.motion.target = geometry.Point{X: edge, Y: 60 + tc.end}
			advance(100 * time.Millisecond)
			if sv.ScrollX() != edge || math.Abs(float64(sv.ScrollY()-(60+tc.at100))) > .001 {
				t.Fatal("一轴到边界改变了另一轴曲线", sv.ScrollX(), sv.ScrollY())
			}
			content := sv.Child().(*mockWidget)
			content.size.Width += 100
			content.RequestLayout()
			sv.Arrange(sv.Rect())
			advance(sv.motion.curve.duration)
			if sv.ScrollX() != edge || math.Abs(float64(sv.ScrollY()-(60+tc.end))) > .001 || sv.motion.kind != scrollMotionIdle {
				t.Fatal("范围增长重放旧位移或改变另一轴终点", sv.ScrollX(), sv.ScrollY(), sv.motion)
			}
		})
	}
}

func TestScrollViewTouchInertiaZoomCoordinates(t *testing.T) {
	sv, w, _, advance := scrollMotionFixture(t)
	w.SetWidget(nil)
	zoom := NewZoom()
	zoom.SetScale(2)
	zoom.SetChild(sv)
	w.SetWidget(zoom)
	w.layoutContent()
	timedScrollTouch(t, w, 1, events.PointerDown, time.Second, 80, 80)
	timedScrollTouch(t, w, 1, events.PointerMove, time.Second+20*time.Millisecond, 80, 60)
	timedScrollTouch(t, w, 1, events.PointerMove, time.Second+40*time.Millisecond, 80, 40)
	timedScrollTouch(t, w, 1, events.PointerUp, time.Second+60*time.Millisecond, 80, 20)
	if sv.ScrollY() != 30 || sv.motion.kind != scrollMotionInertia || sv.motion.velocity.Y != 500 {
		t.Fatal("释放速度没有从窗口坐标转换到局部 DIP", sv.ScrollY(), sv.motion)
	}
	advance(100 * time.Millisecond)
	want := float32(30 + 37.5990303254978)
	switch runtime.GOOS {
	case "android":
		want = 30 + 38.4113787004874
	case "ios":
		want = 30 + 45.31292539449359
	}
	if math.Abs(float64(sv.ScrollY()-want)) > .001 || sv.Child().Rect().Y != -sv.ScrollY() || sv.Child().Snapshot().Bounds.Y != -2*sv.ScrollY() {
		t.Fatal("惯性重复缩放或语义边界与布局不一致", sv.ScrollY(), want, sv.Child().Snapshot().Bounds)
	}
}

func TestScrollViewTouchInertiaMotionAndCadence(t *testing.T) {
	for _, cadence := range []time.Duration{time.Second / 60, time.Second / 120, time.Second / 144, time.Second} {
		t.Run(cadence.String(), func(t *testing.T) {
			sv, w, _, advance := scrollMotionFixture(t)
			if !sv.TouchInertia() {
				t.Fatal("默认未启用触摸惯性")
			}
			flingScrollFixture(t, sv, w)
			duration := sv.motion.curve.duration
			reference := func(seconds float64) float32 {
				return float32(60 + 1000.0/6*(1-math.Exp(-6*seconds)))
			}
			wantEnd := float32(225)
			switch runtime.GOOS {
			case "android":
				reference = func(seconds float64) float32 {
					u := min(1, seconds/.5551817750854164)
					// 独立按原始 Bezier 控制点二分反求时间，不调用生产求值器。
					low, high := 0.0, 1.0
					for range 40 {
						q := (low + high) / 2
						x := 3*q*(1-q)*((1-q)*.175+q*.35) + q*q*q
						if x < u {
							low = q
						} else {
							high = q
						}
					}
					q := (low + high) / 2
					y := 3*q*(1-q)*((1-q)*.5+q) + q*q*q
					return float32(60 + 194.31362127989584*y)
				}
				wantEnd = 60 + 194.31362127989584
			case "ios":
				reference = func(seconds float64) float32 {
					return float32(60 + 1000/2.0020026706730794*(1-math.Pow(.998, 1000*seconds)))
				}
				wantEnd = 60 + 494.50483483479024
			}
			var previous float32 = 60
			for elapsed := time.Duration(0); elapsed < duration; {
				dt := min(cadence, duration-elapsed)
				advance(dt)
				elapsed += dt
				want := reference(elapsed.Seconds())
				if math.Abs(float64(sv.ScrollY()-want)) > .001 || sv.ScrollY() < previous || sv.Child().Rect().Y != -sv.ScrollY() || sv.vbar.value != sv.ScrollY() || sv.Child().Snapshot().Bounds.Y != -sv.ScrollY() {
					t.Fatal("惯性不按真实时间／统一几何前进", elapsed, sv.ScrollY(), want)
				}
				previous = sv.ScrollY()
			}
			if sv.motion.kind != scrollMotionIdle || sv.motion.frame != nil || math.Abs(float64(sv.ScrollY()-wantEnd)) > .001 {
				t.Fatal("惯性未终止或帧率改变总距离", sv.ScrollY(), sv.motion)
			}
		})
	}
}

func TestTouchScrollVelocityReleaseSamples(t *testing.T) {
	for _, tc := range []struct {
		name    string
		delay   time.Duration
		fresh   bool
		unknown bool
		want    float32
	}{
		{"重复位置", 20 * time.Millisecond, false, false, 1000},
		{"相同时间的重复位置", 0, false, false, 1000},
		{"尚未停住", 49 * time.Millisecond, false, false, 1000},
		{"停住再松手", 50 * time.Millisecond, false, false, 0},
		{"长时间停住", 200 * time.Millisecond, false, false, 0},
		{"新的末次位置", 20 * time.Millisecond, true, false, 1000},
		{"未知释放时间", 0, false, true, 0},
		{"倒序释放时间", -time.Millisecond, false, false, 0},
		{"同时间的新位置", 0, true, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var tracker touchScrollVelocity
			for i := range 4 {
				tracker.add(events.PointerEvent{EventType: events.PointerMove, Timestamp: time.Second + time.Duration(i)*20*time.Millisecond, Position: geometry.Point{Y: -float32(i) * 20}})
			}
			at := time.Second + 60*time.Millisecond + tc.delay
			if tc.unknown {
				at = 0
			}
			y := float32(-60)
			if tc.fresh {
				y = -80
			}
			tracker.add(events.PointerEvent{EventType: events.PointerUp, Timestamp: at, Position: geometry.Point{Y: y}})
			got := tracker.estimate()
			if got.X != 0 || math.Abs(float64(got.Y-tc.want)) > .001 {
				t.Fatal("抬手改变了真实末端速度或绕过停住保护", got, tc.want)
			}
			if !tc.fresh && !tc.unknown && tc.delay >= 0 && tracker.count != 4 {
				t.Fatal("重复抬手位置成为了运动样本", tracker.count)
			}
		})
	}
}

func TestTouchScrollVelocityQuadraticFit(t *testing.T) {
	for _, tc := range []struct {
		name  string
		times []int
		point func(float32) geometry.Point
		want  geometry.Point
	}{
		{"末段加速", []int{0, 20, 40, 60, 80}, func(ms float32) geometry.Point {
			return geometry.Point{X: ms * ms / 400, Y: -ms * ms / 200}
		}, geometry.Point{X: -400, Y: 800}},
		{"非均匀采样", []int{0, 10, 30, 50, 80}, func(ms float32) geometry.Point {
			return geometry.Point{X: ms * ms / 400, Y: -ms * ms / 200}
		}, geometry.Point{X: -400, Y: 800}},
		{"末段减速到零", []int{0, 20, 40, 60, 80}, func(ms float32) geometry.Point {
			return geometry.Point{X: 4*ms/5 - ms*ms/200, Y: -8*ms/5 + ms*ms/100}
		}, geometry.Point{}},
		{"真实反向", []int{0, 20, 40, 60, 80}, func(ms float32) geometry.Point {
			return geometry.Point{Y: ms*ms/100 - 4*ms/5}
		}, geometry.Point{Y: -800}},
		{"超过历史窗口", []int{0, 20, 40, 60, 80, 100, 120, 140, 160}, func(ms float32) geometry.Point {
			return geometry.Point{X: ms * ms / 400, Y: -ms * ms / 200}
		}, geometry.Point{X: -800, Y: 1600}},
	} {
		// 位置、时间原点不应影响导数；预期来自给定匀加速轨迹的解析速度。
		for _, origin := range []time.Duration{time.Second, 1 << 60} {
			t.Run(fmt.Sprintf("%s/%s", tc.name, origin), func(t *testing.T) {
				var tracker touchScrollVelocity
				for _, ms := range tc.times {
					p := tc.point(float32(ms)).Add(geometry.Point{X: 1e6, Y: 2e6})
					tracker.add(events.PointerEvent{EventType: events.PointerMove, Timestamp: origin + time.Duration(ms)*time.Millisecond, Position: p})
				}
				last := tracker.samples[tracker.count-1]
				tracker.add(events.PointerEvent{EventType: events.PointerUp, Timestamp: last.at + 20*time.Millisecond, Position: last.point})
				got := tracker.estimate()
				if math.Abs(float64(got.X-tc.want.X)) > .001 || math.Abs(float64(got.Y-tc.want.Y)) > .001 {
					t.Fatal("没有估算最后运动时刻的速度", got, tc.want)
				}
			})
		}
	}
	t.Run("急停不反向且两轴独立", func(t *testing.T) {
		var tracker touchScrollVelocity
		for i, x := range []float32{0, 20, 40, 40, 40} {
			tracker.add(events.PointerEvent{EventType: events.PointerMove, Timestamp: time.Second + time.Duration(i)*20*time.Millisecond, Position: geometry.Point{X: x, Y: -float32(i) * 20}})
		}
		last := tracker.samples[tracker.count-1]
		tracker.add(events.PointerEvent{EventType: events.PointerUp, Timestamp: last.at + 5*time.Millisecond, Position: last.point})
		if got := tracker.estimate(); got.X != 0 || math.Abs(float64(got.Y-1000)) > .001 {
			t.Fatal("二阶外推使急停轴反向甩动或改变另一轴", got)
		}
	})
	t.Run("近重合时间退回一阶", func(t *testing.T) {
		var tracker touchScrollVelocity
		for _, dt := range []time.Duration{0, time.Nanosecond, 20 * time.Millisecond} {
			tracker.add(events.PointerEvent{EventType: events.PointerMove, Timestamp: time.Second + dt, Position: geometry.Point{Y: -float32(dt.Seconds() * 1000)}})
		}
		if got := tracker.estimate(); math.Abs(float64(got.Y-1000)) > .001 {
			t.Fatal("退化拟合没有保留线性速度", got)
		}
	})
	t.Run("少于三个运动样本不甩动", func(t *testing.T) {
		var tracker touchScrollVelocity
		tracker.add(events.PointerEvent{EventType: events.PointerDown, Timestamp: time.Second})
		tracker.add(events.PointerEvent{EventType: events.PointerMove, Timestamp: time.Second + 20*time.Millisecond, Position: geometry.Point{Y: -20}})
		tracker.add(events.PointerEvent{EventType: events.PointerUp, Timestamp: time.Second + 30*time.Millisecond, Position: geometry.Point{Y: -20}})
		if got := tracker.estimate(); got != (geometry.Point{}) {
			t.Fatal("重复抬手绕过最少运动采样数量", got)
		}
	})
}

func TestScrollViewTouchInertiaRepeatedRelease(t *testing.T) {
	for _, held := range []bool{false, true} {
		t.Run(fmt.Sprint(held), func(t *testing.T) {
			sv, w, _, _ := scrollMotionFixture(t)
			timedScrollTouch(t, w, 1, events.PointerDown, time.Second, 80, 80)
			timedScrollTouch(t, w, 1, events.PointerMove, time.Second+20*time.Millisecond, 80, 60)
			timedScrollTouch(t, w, 1, events.PointerMove, time.Second+40*time.Millisecond, 80, 40)
			timedScrollTouch(t, w, 1, events.PointerMove, time.Second+60*time.Millisecond, 80, 20)
			at := time.Second + 80*time.Millisecond
			if held {
				at = time.Second + 110*time.Millisecond
			}
			timedScrollTouch(t, w, 1, events.PointerUp, at, 80, 20)
			if sv.ScrollY() != 60 || len(w.dispatcher.touches) != 0 || sv.touch.gesture != nil {
				t.Fatal("释放改变实际位置或保留原手势")
			}
			if held {
				if sv.motion.kind != scrollMotionIdle {
					t.Fatal("停住再松手仍然甩动", sv.motion)
				}
			} else if sv.motion.kind != scrollMotionInertia || sv.motion.velocity.Y != 1000 {
				t.Fatal("重复抬手降低了惯性初速", sv.motion)
			}
		})
	}
}

func TestScrollViewTouchInertiaSamplingAndCancellation(t *testing.T) {
	for _, mode := range []string{"unknown", "duplicate", "backwards", "held", "cancel", "disabled", "few", "invalid"} {
		t.Run(mode, func(t *testing.T) {
			sv, w, _, advance := scrollMotionFixture(t)
			if mode == "disabled" {
				sv.SetTouchInertia(false)
			}
			times := []time.Duration{time.Second, time.Second + 20*time.Millisecond, time.Second + 40*time.Millisecond, time.Second + 60*time.Millisecond}
			if mode == "unknown" {
				times = []time.Duration{0, 0, 0, 0}
			}
			if mode == "duplicate" {
				times[2] = times[1]
			}
			if mode == "backwards" {
				times[2] = times[1] - time.Millisecond
			}
			if mode == "held" {
				times[3] = times[2] + 150*time.Millisecond
			}
			timedScrollTouch(t, w, 1, events.PointerDown, times[0], 80, 80)
			timedScrollTouch(t, w, 1, events.PointerMove, times[1], 80, 60)
			if mode != "few" {
				timedScrollTouch(t, w, 1, events.PointerMove, times[2], 80, 40)
			}
			kind, y := events.PointerUp, float32(20)
			if mode == "held" {
				y = 40
			}
			if mode == "cancel" {
				kind = events.PointerCancel
			}
			if mode == "invalid" {
				y = float32(math.NaN())
			}
			if mode == "few" {
				times[3] = 0
			}
			timedScrollTouch(t, w, 1, kind, times[3], 80, y)
			before := sv.ScrollY()
			advance(time.Second)
			if sv.motion.kind != scrollMotionIdle || sv.ScrollY() != before || math.IsNaN(float64(before)) {
				t.Fatal("无效／取消释放产生惯性", sv.ScrollY(), sv.motion)
			}
		})
	}
	var tracker touchScrollVelocity
	for i := range 4 {
		tracker.add(events.PointerEvent{Timestamp: time.Second + time.Duration(i)*10*time.Millisecond, Position: geometry.Point{X: float32(i) * 10000, Y: float32(i) * 10000}})
	}
	speed := tracker.estimate()
	if math.Hypot(float64(speed.X), float64(speed.Y)) > scrollInertiaMaxSpeed+.001 {
		t.Fatal("速度没有上限", speed)
	}
}

func TestScrollViewTouchInertiaTakeoverAndLifecycle(t *testing.T) {
	for _, mode := range []string{"same-setter", "reveal", "hide", "disable", "host-hide", "detach", "replace", "direction", "mouse", "key", "wheel", "option"} {
		t.Run(mode, func(t *testing.T) {
			sv, w, _, advance := scrollMotionFixture(t)
			flingScrollFixture(t, sv, w)
			advance(50 * time.Millisecond)
			switch mode {
			case "same-setter":
				sv.SetScrollY(sv.ScrollY())
			case "reveal":
				sv.ScrollIntoView(geometry.Rect(0, 0, 10, 10))
			case "hide":
				sv.SetVisible(false)
			case "disable":
				sv.SetEnabled(false)
			case "host-hide":
				w.suspendFrames()
				w.frameSuspended = false
			case "detach":
				w.SetWidget(nil)
			case "replace":
				sv.SetChild(&mockWidget{size: geometry.Size{Width: 1000, Height: 2000}})
			case "direction":
				sv.SetDirection(ScrollVertical)
			case "mouse":
				_ = w.DispatchEvent(events.PointerEvent{EventType: events.PointerDown, Button: events.PointerButtonLeft, Position: geometry.Point{X: 30, Y: 30}})
			case "key":
				sv.SetFocusable(true)
				w.SetFocusedWidget(sv)
				_ = w.DispatchEvent(events.KeyEvent{EventType: events.KeyDown, Key: events.KeyArrowDown})
			case "wheel":
				sendScrollWheel(t, w, events.WheelEvent{DeltaY: 1})
			case "option":
				sv.SetTouchInertia(false)
			}
			before := sv.ScrollY()
			advance(time.Second)
			if sv.motion.kind != scrollMotionIdle || sv.motion.frame != nil || sv.ScrollY() != before {
				t.Fatal("接管／生命周期未停止惯性", mode, sv.ScrollY(), before, sv.motion)
			}
		})
	}
}

func TestScrollViewTouchStopsInertiaWithoutClick(t *testing.T) {
	sv, w, _, advance := scrollMotionFixture(t)
	content := sv.Child()
	click := NewClickEventController()
	content.AddEventController(click)
	clicks := 0
	click.ConnectClicked(func(EventContext, ClickInfo) { clicks++ })
	flingScrollFixture(t, sv, w)
	advance(20 * time.Millisecond)
	timedScrollTouch(t, w, 2, events.PointerDown, 2*time.Second, 50, 50)
	if sv.motion.kind != scrollMotionIdle || !sv.touch.dragging {
		t.Fatal("触摸未立即接管惯性")
	}
	before := sv.ScrollY()
	timedScrollTouch(t, w, 2, events.PointerUp, 2*time.Second+20*time.Millisecond, 50, 50)
	advance(time.Second)
	if clicks != 0 || sv.ScrollY() != before || len(w.dispatcher.touches) != 0 {
		t.Fatal("停止惯性的轻点触发子项或保留会话", clicks)
	}
	// 第二次普通轻点恢复点击；新的按下后继续拖动仍能滚动。
	timedScrollTouch(t, w, 3, events.PointerDown, 3*time.Second, 50, 50)
	timedScrollTouch(t, w, 3, events.PointerUp, 3*time.Second+20*time.Millisecond, 50, 50)
	if clicks != 1 {
		t.Fatal("停止后普通轻点失效", clicks)
	}
	sv.startTouchInertia(geometry.Point{Y: 1000})
	timedScrollTouch(t, w, 4, events.PointerDown, 4*time.Second, 50, 70)
	timedScrollTouch(t, w, 4, events.PointerMove, 4*time.Second+20*time.Millisecond, 50, 40)
	timedScrollTouch(t, w, 4, events.PointerUp, 4*time.Second+40*time.Millisecond, 50, 10)
	if sv.ScrollY() != before+60 || sv.motion.kind != scrollMotionInertia || clicks != 1 {
		t.Fatal("接管后继续拖动／释放失效")
	}
}

func TestScrollViewTouchInertiaBoundsAndRangeGrowth(t *testing.T) {
	sv, w, _, advance := scrollMotionFixture(t)
	flingScrollFixture(t, sv, w)
	content := sv.Child().(*mockWidget)
	content.size = geometry.Size{Width: 132, Height: 2000}
	content.RequestLayout()
	sv.Arrange(sv.Rect())
	advance(30 * time.Millisecond)
	if sv.ScrollX() != 40 || sv.ScrollY() <= 60 || sv.motion.kind != scrollMotionInertia {
		t.Fatal("单轴到边界终止另一轴", sv.ScrollX(), sv.ScrollY())
	}
	content.size.Width = 1000
	content.RequestLayout()
	sv.Arrange(sv.Rect())
	advance(time.Second)
	if sv.ScrollX() != 40 || sv.ScrollY() <= 100 {
		t.Fatal("范围恢复重放越界债务或丢失另一轴")
	}
}

func TestScrollViewTouchInertiaReentry(t *testing.T) {
	sv, w, _, advance := scrollMotionFixture(t)
	client := &scrollClientProbe{}
	handle := sv.BindScroll(layout.DirectionVertical, client)
	defer handle.Disconnect()
	flingScrollFixture(t, sv, w)
	client.onSet = func(property string) {
		if property == "value" {
			client.onSet = nil
			sv.SetScrollY(7)
		}
	}
	advance(20 * time.Millisecond)
	advance(time.Second)
	if sv.ScrollY() != 7 || sv.motion.kind != scrollMotionIdle {
		t.Fatal("旧惯性覆盖客户端接管")
	}
}

func TestScrollViewSmoothWheelTextReflowKeepsMotion(t *testing.T) {
	sv, w, _, advance := scrollMotionFixture(t)
	typo := &editorTypography{}
	setTestApplication(t, typo)
	w.app.typo = typo
	text := NewTextView()
	text.SetWrapMode(WrapWordChar)
	text.Model().SetText(strings.Repeat("abcdefghij abcdefghij abcdefghij\n", 200))
	sv.SetDirection(ScrollVertical)
	sv.SetChild(text)
	w.width = 220
	w.layoutContent()
	sv.SetScrollY(400)
	sv.SetSmoothWheel(true)
	sendScrollWheel(t, w, events.WheelEvent{DeltaY: 2, Mode: events.WheelDeltaStep})
	advance(30 * time.Millisecond)
	before := sv.ScrollY()
	target := sv.motion.target.Y
	w.width = 160
	w.layoutContent()
	correction := sv.ScrollY() - before
	if correction == 0 || sv.motion.kind != scrollMotionWheel || abs32(sv.motion.target.Y-(target+correction)) > .001 {
		t.Fatal("真实文本重排取消了运动或未平移目标", before, sv.ScrollY(), target, sv.motion)
	}
	advance(90 * time.Millisecond)
	if sv.motion.kind != scrollMotionIdle || abs32(sv.ScrollY()-(target+correction)) > .001 {
		t.Fatal("重排后的帧撤销锚点修正", sv.ScrollY())
	}
}

func TestScrollViewMotionRangeShrinksPastOrigin(t *testing.T) {
	for _, inertia := range []bool{false, true} {
		t.Run(fmt.Sprint(inertia), func(t *testing.T) {
			sv, w, _, advance := scrollMotionFixture(t)
			sv.SetScrollY(200)
			if inertia {
				sv.startTouchInertia(geometry.Point{Y: 1000})
			} else {
				sv.SetSmoothWheel(true)
				sendScrollWheel(t, w, events.WheelEvent{DeltaY: 10, Mode: events.WheelDeltaStep})
			}
			advance(30 * time.Millisecond)
			content := sv.Child().(*mockWidget)
			content.size.Height = 142
			content.RequestLayout()
			sv.Arrange(sv.Rect())
			if sv.ScrollY() != 50 {
				t.Fatal("缩小范围未钳制实际位置")
			}
			content.size.Height = 2000
			content.RequestLayout()
			sv.Arrange(sv.Rect())
			advance(time.Second)
			if sv.ScrollY() != 50 || sv.motion.kind != scrollMotionIdle {
				t.Fatal("范围恢复重放了越界运动", sv.ScrollY(), sv.motion)
			}
		})
	}
}

func TestScrollViewTextCorrectionReentryKeepsExplicitIntent(t *testing.T) {
	sv, w, _, _ := scrollMotionFixture(t)
	typo := &editorTypography{}
	setTestApplication(t, typo)
	w.app.typo = typo
	text := NewTextView()
	text.Model().SetText(strings.Repeat("line\n", 100))
	// 先注册用户回调，保证嵌套请求发生在宿主收到外层校正之前。
	once := true
	text.ConnectScrollIntoView(func(geometry.Rectangle) {
		if once {
			once = false
			text.emitReveal(geometry.Rect(0, 600, 10, 10))
		}
	})
	sv.SetChild(text)
	w.layoutContent()
	sv.SetSmoothWheel(true)
	sendScrollWheel(t, w, events.WheelEvent{DeltaY: 2, Mode: events.WheelDeltaStep})
	text.emitLayoutScrollCorrection(geometry.Rect(0, 10, 92, 92))
	if sv.motion.kind != scrollMotionIdle || text.layoutScrollCorrection() || sv.ScrollY() != 610-sv.contentAreaSize().Height {
		t.Fatal("嵌套显式请求被当成布局校正")
	}
}

type scrollFrameFailureWindow struct{ showTestWindow }

func (*scrollFrameFailureWindow) RequestPaint() error { return errors.New("测试帧申请失败") }

func TestScrollViewMotionFrameRequestFailure(t *testing.T) {
	for _, inertia := range []bool{false, true} {
		t.Run(fmt.Sprint(inertia), func(t *testing.T) {
			sv, w, _, _ := scrollMotionFixture(t)
			w.platformWindow = &scrollFrameFailureWindow{}
			w.framePending = false
			if inertia {
				sv.startTouchInertia(geometry.Point{Y: 1000})
			} else {
				sv.SetSmoothWheel(true)
				sendScrollWheel(t, w, events.WheelEvent{DeltaY: 2, Mode: events.WheelDeltaStep})
			}
			want := float32(80)
			if inertia {
				want = 0
			}
			if sv.motion.kind != scrollMotionIdle || sv.motion.frame != nil || sv.motion.context != nil || sv.ScrollY() != want {
				t.Fatal("帧失败未清理活动或兜底位置错误", sv.ScrollY(), sv.motion)
			}
		})
	}
}

func TestScrollViewTouchReleaseCallbackTakesOver(t *testing.T) {
	sv, w, _, advance := scrollMotionFixture(t)
	client := &scrollClientProbe{}
	handle := sv.BindScroll(layout.DirectionVertical, client)
	defer handle.Disconnect()
	client.onSet = func(property string) {
		if property == "value" && client.value == 60 {
			client.onSet = nil
			sv.SetScrollY(7)
		}
	}
	timedScrollTouch(t, w, 1, events.PointerDown, time.Second, 80, 80)
	timedScrollTouch(t, w, 1, events.PointerMove, time.Second+20*time.Millisecond, 80, 60)
	timedScrollTouch(t, w, 1, events.PointerMove, time.Second+40*time.Millisecond, 80, 40)
	timedScrollTouch(t, w, 1, events.PointerUp, time.Second+60*time.Millisecond, 80, 20)
	advance(time.Second)
	if sv.motion.kind != scrollMotionIdle || sv.ScrollY() != 7 || len(w.dispatcher.touches) != 0 {
		t.Fatal("释放回调接管后重新启动旧惯性", sv.ScrollY(), sv.motion)
	}
}

func TestScrollViewMotionVirtualizedRowsUseActualPosition(t *testing.T) {
	sv, w, _, advance := scrollMotionFixture(t)
	lv := NewListView()
	lv.SetModel(NewSliceListModel(make([]int, 1000)))
	d := newMockListDelegate(make(map[int]float32))
	for i := range 1000 {
		d.heights[i] = 20
	}
	lv.SetDelegate(d)
	sv.SetChild(lv)
	w.layoutContent()
	sv.SetSmoothWheel(true)
	sendScrollWheel(t, w, events.WheelEvent{DeltaY: 10, Mode: events.WheelDeltaStep})
	if lv.scrollY != 0 {
		t.Fatal("虚拟化提前使用目标位置")
	}
	advance(60 * time.Millisecond)
	if sv.ScrollY() != 350 || lv.scrollY != 350 || lv.items[17] == nil || lv.items[17].Snapshot().Bounds.Y != -10 {
		t.Fatal("虚拟行／语义与实际小数位置不同步", sv.ScrollY(), lv.scrollY)
	}
	lv.Reveal(100)
	w.layoutContent()
	before := sv.ScrollY()
	advance(time.Second)
	if sv.motion.kind != scrollMotionIdle || sv.ScrollY() != before || lv.items[100] == nil {
		t.Fatal("虚拟行Reveal未接管运动")
	}
}

func TestScrollViewInertiaCorrectionBeyondRangeDoesNotReplay(t *testing.T) {
	sv, _, _, advance := scrollMotionFixture(t)
	sv.startTouchInertia(geometry.Point{Y: 1000})
	advance(30 * time.Millisecond)
	sv.scrollIntoView(geometry.Rect(0, 5000, 92, 92), true)
	before := sv.ScrollY()
	content := sv.Child().(*mockWidget)
	content.size.Height = 10000
	content.RequestLayout()
	sv.Arrange(sv.Rect())
	advance(30 * time.Millisecond)
	if sv.ScrollY() != before {
		t.Fatal("范围外布局校正的已终止轴在扩容后重放", before, sv.ScrollY())
	}
}

func TestScrollViewNativeWheelKeepsConsumer(t *testing.T) {
	root := newTestWidget()
	left, right := NewScrollView(), NewScrollView()
	for _, s := range []*ScrollView{left, right} {
		s.SetChild(&mockWidget{size: geometry.Size{Width: 80, Height: 600}})
		s.SetSmoothWheel(true)
	}
	root.AddChild(left)
	root.AddChild(right)
	win := testWindowWithSurface(&window{})
	win.SetWidget(root)
	t.Cleanup(win.Destroy)
	root.Arrange(geometry.Rect(0, 0, 240, 120))
	left.Measure(layout.Tight(geometry.Size{Width: 100, Height: 100}))
	left.Arrange(geometry.Rect(0, 0, 100, 100))
	right.Measure(layout.Tight(geometry.Size{Width: 100, Height: 100}))
	right.Arrange(geometry.Rect(120, 0, 100, 100))
	send := func(x, dy float32, phase, momentum events.ScrollPhase) {
		t.Helper()
		if err := win.DispatchEvent(events.WheelEvent{Position: geometry.Point{X: x, Y: 20}, DeltaY: dy, Mode: events.WheelDeltaPixel, Continuity: events.WheelContinuityContinuous, Phase: phase, MomentumPhase: momentum}); err != nil {
			t.Fatal(err)
		}
	}
	send(20, .25, events.ScrollBegin, 0)
	// 回收最初命中的内容壳，真正消费滚动的 ScrollView 保持挂载。
	left.viewport.WidgetBase.RemoveChild(left.content)
	left.viewport.WidgetBase.AddChild(left.viewport, left.content)
	send(140, .5, events.ScrollUpdate, 0)
	send(140, 0, events.ScrollEnd, events.ScrollBegin)
	send(140, .75, 0, events.ScrollUpdate)
	if left.ScrollY() != 1.5 || right.ScrollY() != 0 || left.motion.kind != scrollMotionIdle {
		t.Fatal("原生位移丢失、重定向或重复添加本地运动", left.ScrollY(), right.ScrollY())
	}
	send(140, 0, 0, events.ScrollEnd)
	send(140, 3, 0, events.ScrollUpdate)
	if left.ScrollY() != 1.5 || right.ScrollY() != 0 {
		t.Fatal("已结束的惯性重新命中")
	}
	send(140, 2, events.ScrollBegin, 0)
	if right.ScrollY() != 2 {
		t.Fatal("新序列未重新命中")
	}
}

// 经过窗口的正常分发验证方向解释；公共输入仍应保留当前样本的实时修饰键。
func TestScrollViewNativeWheelModifiers(t *testing.T) {
	wheel := func(dx, dy float32, phase, momentum events.ScrollPhase, modifiers events.Modifiers) events.Event {
		return events.WheelEvent{Position: geometry.Point{X: 20, Y: 20}, DeltaX: dx, DeltaY: dy,
			Mode: events.WheelDeltaPixel, Continuity: events.WheelContinuityContinuous,
			Phase: phase, MomentumPhase: momentum, Modifiers: modifiers}
	}
	shiftUp := events.KeyEvent{EventType: events.KeyUp, Key: events.KeyShift}
	for _, tc := range []struct {
		name    string
		samples []events.Event
		want    geometry.Point
	}{
		{"合并结束与惯性开始", []events.Event{
			wheel(0, 10, events.ScrollBegin, 0, events.ModifierShift),
			wheel(0, 0, events.ScrollEnd, events.ScrollBegin, 0), shiftUp,
			wheel(0, 5, 0, events.ScrollUpdate, 0),
			wheel(0, 2, 0, events.ScrollEnd, 0),
			wheel(0, 100, 0, events.ScrollUpdate, 0),
		}, geometry.Point{X: 17}},
		{"松开后独立结束事件", []events.Event{
			wheel(0, 10, events.ScrollBegin, 0, events.ModifierShift), shiftUp,
			wheel(0, 0, events.ScrollEnd, 0, 0),
			wheel(0, 5, 0, events.ScrollBegin, 0),
			wheel(0, 2, 0, events.ScrollUpdate, 0),
		}, geometry.Point{X: 17}},
		{"沿用最后实际消费的普通样本", []events.Event{
			wheel(0, 10, events.ScrollBegin, 0, events.ModifierShift), shiftUp,
			wheel(0, 5, events.ScrollUpdate, 0, 0),
			wheel(0, 0, events.ScrollEnd, events.ScrollBegin, events.ModifierShift),
			wheel(0, 5, 0, events.ScrollUpdate, events.ModifierShift),
		}, geometry.Point{X: 10, Y: 10}},
		{"空开始不固定滚动方向", []events.Event{
			wheel(0, 0, events.ScrollMayBegin, 0, events.ModifierShift), shiftUp,
			wheel(0, 10, events.ScrollUpdate, 0, 0),
			wheel(0, 5, 0, events.ScrollBegin, events.ModifierShift),
		}, geometry.Point{Y: 15}},
		{"首事件只有惯性", []events.Event{
			wheel(0, 10, 0, events.ScrollBegin, events.ModifierShift), shiftUp,
			wheel(0, 5, 0, events.ScrollUpdate, 0),
		}, geometry.Point{X: 15}},
		{"空普通阶段后首个位移来自惯性", []events.Event{
			wheel(0, 0, events.ScrollMayBegin, 0, events.ModifierShift), shiftUp,
			wheel(0, 10, 0, events.ScrollBegin, 0),
			wheel(0, 5, 0, events.ScrollUpdate, events.ModifierShift),
		}, geometry.Point{Y: 15}},
		{"原生横向增量不重复交换", []events.Event{
			wheel(10, 0, events.ScrollBegin, 0, events.ModifierShift), shiftUp,
			wheel(5, 0, 0, events.ScrollBegin, 0),
		}, geometry.Point{X: 15}},
		{"新开始重置旧方向", []events.Event{
			wheel(0, 10, events.ScrollBegin, 0, events.ModifierShift), shiftUp,
			wheel(0, 0, 0, events.ScrollEnd, 0),
			wheel(0, 5, events.ScrollBegin, 0, 0),
			wheel(0, 10, 0, events.ScrollBegin, events.ModifierShift),
		}, geometry.Point{X: 10, Y: 15}},
		{"取消后不复活方向或位移", []events.Event{
			wheel(0, 10, events.ScrollBegin, 0, events.ModifierShift),
			wheel(0, 100, events.ScrollCancel, 0, 0),
			wheel(0, 100, 0, events.ScrollUpdate, 0),
			wheel(0, 5, events.ScrollBegin, 0, 0),
		}, geometry.Point{X: 10, Y: 5}},
		{"按键中断后新开始", []events.Event{
			wheel(0, 10, events.ScrollBegin, 0, events.ModifierShift),
			events.KeyEvent{EventType: events.KeyDown, Key: events.KeyA},
			wheel(0, 100, 0, events.ScrollUpdate, 0),
			wheel(0, 5, events.ScrollBegin, 0, 0),
		}, geometry.Point{X: 10, Y: 5}},
		{"无阶段像素输入使用实时修饰键", []events.Event{
			wheel(0, 10, 0, 0, events.ModifierShift), shiftUp,
			wheel(0, 5, 0, 0, 0),
		}, geometry.Point{X: 10, Y: 5}},
		{"步进滚轮使用实时修饰键", []events.Event{
			events.WheelEvent{Position: geometry.Point{X: 20, Y: 20}, DeltaY: 1, Mode: events.WheelDeltaStep, Modifiers: events.ModifierShift}, shiftUp,
			events.WheelEvent{Position: geometry.Point{X: 20, Y: 20}, DeltaY: 1, Mode: events.WheelDeltaStep},
		}, geometry.Point{X: 40, Y: 40}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sv, win, _, _ := scrollMotionFixture(t)
			var current events.WheelEvent
			observed := 0
			observer := NewWheelEventController()
			observer.SetPhase(PhaseCapture)
			observer.ConnectScroll(func(ctx EventContext, info WheelInfo) {
				observed++
				if info.Modifiers != current.Modifiers || ctx.Event().(events.WheelEvent).Modifiers != current.Modifiers {
					t.Fatal("冻结滚动方向改写了公共输入事实", info, current)
				}
			})
			sv.AddEventController(observer)
			for _, sample := range tc.samples {
				current, _ = sample.(events.WheelEvent)
				if err := win.DispatchEvent(sample); err != nil {
					t.Fatal(err)
				}
			}
			if observed == 0 || sv.ScrollX() != tc.want.X || sv.ScrollY() != tc.want.Y || sv.Snapshot().ScrollX != tc.want.X || sv.Snapshot().ScrollY != tc.want.Y {
				t.Fatalf("实际偏移=(%g,%g)，期望=%v，收到样本=%d", sv.ScrollX(), sv.ScrollY(), tc.want, observed)
			}
		})
	}
}

func TestScrollViewNativeWheelCancellation(t *testing.T) {
	for _, operation := range []string{"hide", "disable", "detach", "controller", "set", "reveal", "replace", "direction", "key", "pointer", "focus"} {
		t.Run(operation, func(t *testing.T) {
			s := NewScrollView()
			s.SetChild(&mockWidget{size: geometry.Size{Width: 400, Height: 600}})
			win := testWindowWithSurface(&window{})
			win.SetWidget(s)
			t.Cleanup(win.Destroy)
			s.Measure(layout.Tight(geometry.Size{Width: 100, Height: 100}))
			s.Arrange(geometry.Rect(0, 0, 100, 100))
			send := func(phase, momentum events.ScrollPhase, delta float32) {
				t.Helper()
				if err := win.DispatchEvent(events.WheelEvent{Position: geometry.Point{X: 20, Y: 20}, DeltaY: delta, Mode: events.WheelDeltaPixel, Continuity: events.WheelContinuityContinuous, Phase: phase, MomentumPhase: momentum}); err != nil {
					t.Fatal(err)
				}
			}
			send(events.ScrollBegin, 0, 10)
			if s.ScrollY() != 10 {
				t.Fatal("首样本未交付")
			}
			switch operation {
			case "hide":
				s.SetVisible(false)
				s.SetVisible(true)
			case "disable":
				s.SetEnabled(false)
				s.SetEnabled(true)
			case "detach":
				win.SetWidget(nil)
				win.SetWidget(s)
			case "controller":
				s.RemoveEventController(s.wheel)
				s.AddEventController(s.wheel)
			case "set":
				s.SetScrollY(s.ScrollY())
			case "reveal":
				s.ScrollIntoView(geometry.Rect(0, 10, 1, 1))
			case "replace":
				s.SetChild(&mockWidget{size: geometry.Size{Width: 400, Height: 600}})
			case "direction":
				s.SetDirection(ScrollVertical)
			case "key":
				_ = win.DispatchEvent(events.KeyEvent{EventType: events.KeyDown, Key: events.KeyA})
			case "pointer":
				_ = win.DispatchEvent(events.PointerEvent{EventType: events.PointerDown, Button: events.PointerButtonLeft, Position: geometry.Point{X: 20, Y: 20}})
			case "focus":
				_ = win.DispatchEvent(events.FocusEvent{Focused: false})
			}
			before := s.ScrollY()
			send(events.ScrollEnd, events.ScrollBegin, 0)
			send(0, events.ScrollUpdate, 25)
			if s.ScrollY() != before {
				t.Fatal("取消后旧惯性重新驱动内容", s.ScrollY(), before)
			}
			send(events.ScrollBegin, 0, 1)
			if s.ScrollY() != before+1 {
				t.Fatal("取消后新序列不能开始", s.ScrollY(), before)
			}
		})
	}
}

func TestScrollViewInertiaParams(t *testing.T) {
	defaults := ScrollInertiaParams{VelocityScale: 1, DecelerationScale: 1}
	sv := NewScrollView()
	if sv.InertiaParams() != defaults {
		t.Fatal("惯性倍率默认值错误", sv.InertiaParams())
	}
	for _, invalid := range []float32{0, -1, float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1))} {
		sv.SetInertiaParams(ScrollInertiaParams{VelocityScale: invalid, DecelerationScale: .35})
		if sv.InertiaParams() != (ScrollInertiaParams{VelocityScale: 1, DecelerationScale: .35}) {
			t.Fatal("非法初速没有独立恢复默认")
		}
		sv.SetInertiaParams(ScrollInertiaParams{VelocityScale: .85, DecelerationScale: invalid})
		if sv.InertiaParams() != (ScrollInertiaParams{VelocityScale: .85, DecelerationScale: 1}) {
			t.Fatal("非法阻力没有独立恢复默认")
		}
	}
	sv.SetInertiaParams(ScrollInertiaParams{})
	if sv.InertiaParams() != defaults {
		t.Fatal("零值配置没有恢复默认")
	}
}

func TestTouchInertiaDecelerationScale(t *testing.T) {
	for _, goos := range []string{"android", "ios", "linux", "windows", "darwin"} {
		t.Run(goos, func(t *testing.T) {
			original := newTouchInertiaCurve(goos, 1000, 1)
			coast := newTouchInertiaCurve(goos, 1000, .5)
			ratio := 2.0
			if goos == "android" {
				ratio = math.Pow(2, 1/(androidFlingDecelerationRate-1))
			}
			if math.Abs(coast.duration.Seconds()-ratio*original.duration.Seconds()) > 3e-9 {
				t.Fatal("阻力没有按平台模型延长时长", original, coast)
			}
			if math.Abs(coast.distance(coast.duration)-ratio*original.distance(original.duration)) > 1e-8 {
				t.Fatal("阻力缩放没有保持模型的距离关系")
			}
			// 单独改变阻力不改变释放初速；1微秒内的位移应接近 v0*dt。
			if displacement := 1000 * coast.distance(time.Microsecond); math.Abs(displacement-.001) > 1e-7 {
				t.Fatal("修改阻力导致释放初速跳变", displacement)
			}
		})
	}
}

func TestScrollViewInertiaParamsApplyOnNextRelease(t *testing.T) {
	sv, w, _, advance := scrollMotionFixture(t)
	flingScrollFixture(t, sv, w)
	before := sv.motion
	options := ScrollInertiaParams{VelocityScale: .5, DecelerationScale: .25}
	sv.SetInertiaParams(options)
	if sv.motion.kind != before.kind || sv.motion.velocity != before.velocity || sv.motion.curve != before.curve || sv.motion.target != before.target || sv.motion.revision != before.revision || sv.ScrollY() != 60 {
		t.Fatal("配置变更重置或改写了当前运动")
	}
	advance(100 * time.Millisecond)
	want := float32(60 + 75.1980606509956)
	switch runtime.GOOS {
	case "android":
		want = 60 + 88.73692086708714
	case "ios":
		want = 60 + 90.62585078898718
	}
	if math.Abs(float64(sv.ScrollY()-want)) > .001 {
		t.Fatal("配置修改影响了进行中的曲线", sv.ScrollY(), want)
	}
	sv.SetScrollY(0)
	sv.SetScrollX(0)
	flingScrollFixture(t, sv, w)
	if sv.motion.velocity != (geometry.Point{X: 250, Y: 500}) {
		t.Fatal("新释放未应用初速倍率", sv.motion.velocity)
	}
	wantCurve := newTouchInertiaCurve(runtime.GOOS, 500, .25)
	if sv.motion.curve != wantCurve {
		t.Fatal("新释放未应用阻力倍率", sv.motion.curve, wantCurve)
	}
	// 连续像素输入是系统提供的距离，不能再套用本地初速或阻力。
	y := sv.ScrollY()
	mustDispatch(t, w, events.WheelEvent{Position: geometry.Point{X: 50, Y: 50}, DeltaY: 7, Mode: events.WheelDeltaPixel, Continuity: events.WheelContinuityContinuous})
	if sv.ScrollY() != y+7 || sv.motion.kind != scrollMotionIdle {
		t.Fatal("本地惯性配置改变了系统连续位移", sv.ScrollY(), y)
	}
}

func TestScrollViewTouchInertiaScaledSpeedLimits(t *testing.T) {
	sv, w, _, _ := scrollMotionFixture(t)
	flingScrollFixture(t, sv, w)
	sv.stopScrollMotion()
	sv.SetInertiaParams(ScrollInertiaParams{VelocityScale: math.MaxFloat32})
	sv.startTouchInertia(geometry.Point{X: 500, Y: 1000})
	speed := math.Hypot(float64(sv.motion.velocity.X), float64(sv.motion.velocity.Y))
	if math.IsNaN(speed) || math.Abs(speed-scrollInertiaMaxSpeed) > .001 {
		t.Fatal("倍率绕过了向量限速或溢出", sv.motion.velocity)
	}
	sv.stopScrollMotion()
	sv.SetInertiaParams(ScrollInertiaParams{VelocityScale: .25})
	sv.startTouchInertia(geometry.Point{Y: 100})
	if sv.motion.kind != scrollMotionIdle {
		t.Fatal("缩放后的初速绕过启动阈值")
	}
}

type scrollArrangeProbe struct {
	mockWidget
	arranges  int
	onArrange func()
}

func (c *scrollArrangeProbe) Arrange(rect geometry.Rectangle) {
	c.arranges++
	c.mockWidget.Arrange(rect)
	if c.onArrange != nil {
		c.onArrange()
	}
}

type scrollArrangeBox struct {
	*LinearBox
	positions []geometry.Point
}

func (b *scrollArrangeBox) Arrange(rect geometry.Rectangle) {
	b.positions = append(b.positions, rect.Pos)
	b.LinearBox.Arrange(rect)
}

func TestScrollViewMovesArrangedContent(t *testing.T) {
	sv := NewScrollView()
	sv.SetDirection(ScrollVertical)
	box := &scrollArrangeBox{LinearBox: NewLinearBox(layout.DirectionVertical)}
	child := &scrollArrangeProbe{mockWidget: mockWidget{size: geometry.Size{Width: 60, Height: 500}}}
	box.AddChild(child)
	sv.SetChild(box)
	bounds := geometry.Rect(0, 0, 100, 100)
	sv.Arrange(bounds)
	initial := child.arranges
	if initial == 0 {
		t.Fatal("初次分配未排列子树")
	}
	childRect := child.Rect()
	for _, y := range []float32{.25, 31.75, 10} {
		sv.SetScrollY(y)
		if box.positions[len(box.positions)-1].Y != -y || box.Rect().Y != -y || child.Rect() != childRect || child.arranges != initial {
			t.Fatalf("滚动 %g 后位置或排列次数错误: %v %v %d", y, box.positions, child.Rect(), child.arranges)
		}
	}
	// 仅测量不能清除尚未完成的排列需求。
	child.size.Height = 450
	child.RequestLayout()
	sv.Measure(layout.Tight(bounds.Size))
	child.onArrange = func() { child.onArrange = nil; child.RequestLayout() }
	sv.SetScrollY(20)
	if child.arranges != initial+1 || child.Rect().Height != 450 {
		t.Fatalf("后代失效丢失: %d %v", child.arranges, child.Rect())
	}
	sv.SetScrollY(21)
	if child.arranges != initial+2 {
		t.Fatal("排列中的再次失效丢失")
	}
	sv.Arrange(bounds)
	if child.arranges <= initial+2 {
		t.Fatal("完整布局被跳过")
	}
}

func BenchmarkScrollViewMoveContent(b *testing.B) {
	sv := NewScrollView()
	sv.SetDirection(ScrollVertical)
	box := NewLinearBox(layout.DirectionVertical)
	for range 64 {
		box.AddChild(&mockWidget{size: geometry.Size{Width: 60, Height: 40}})
	}
	sv.SetChild(box)
	sv.Arrange(geometry.Rect(0, 0, 400, 600))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sv.SetScrollY(float32(i%1000) + .25)
	}
}

// 外框加回去再减掉时，最接近的 float32 可能装不下原来的分数行高。
// 只要父布局给足期望大小，就不应凭空出现滚动条。
func TestScrollViewFractionalFrameFitsContent(t *testing.T) {
	const height float32 = 35.12267
	sv := NewScrollView()
	sv.SetDirection(ScrollVertical)
	sv.SetChild(&mockWidget{size: geometry.Size{Width: 100, Height: height}})
	ensureWidgetStyle(sv)
	sv.frameInset = 4.1715727
	m := sv.Measure(layout.Loose(geometry.Size{Width: 240, Height: 120}))
	sv.Arrange(geometry.Rectangle{Size: m.Size})
	if sv.vbar.Visible() || sv.Snapshot().MaxScrollY != 0 || sv.contentAreaSize().Height < height {
		t.Fatalf("分数外框产生滚动范围，测量=%v 视口=%v 范围=%g", m.Size, sv.contentAreaSize(), sv.Snapshot().MaxScrollY)
	}
	// 真正比内容小的视口仍需保留小数滚动范围。
	sv.Arrange(geometry.Rect(0, 0, m.Width, math.Nextafter32(m.Height, 0)))
	if !sv.vbar.Visible() || sv.Snapshot().MaxScrollY <= 0 {
		t.Fatal("小数溢出被忽略")
	}
}
