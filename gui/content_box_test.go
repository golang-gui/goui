package gui

import (
	"errors"
	"image/color"
	"math"
	"testing"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/graphics/software"
	"github.com/golang-gui/goui/style"
)

type contentSafeWindow struct {
	chromeTestWindow
	area    geometry.Rectangle
	err     error
	queries int
	onQuery func()
}

func (w *contentSafeWindow) SafeArea() (geometry.Rectangle, error) {
	w.queries++
	if w.onQuery != nil {
		w.onQuery()
	}
	return w.area, w.err
}

func contentHost(t *testing.T, native platform.Window, child Widget, size geometry.Size) *surface {
	t.Helper()
	h := newSystemSurface(nil)
	h.claimed, h.visible, h.frameSuspended = true, true, false
	h.platformWindow, h.surface = native, native
	h.width, h.height, h.pixelWidth, h.pixelHeight = size.Width, size.Height, size.Width, size.Height
	h.SetWidget(child)
	t.Cleanup(h.Destroy)
	return h
}

// 独立预期使用固定的四边距离，不复用被测几何函数。
func expectedContentArea(edges InsetEdges) geometry.Rectangle {
	x, y, w, h := float32(0), float32(0), float32(360), float32(800)
	if edges&InsetLeft != 0 {
		x = 12
		w -= 12
	}
	if edges&InsetTop != 0 {
		y = 24
		h -= 24
	}
	if edges&InsetRight != 0 {
		w -= 18
	}
	if edges&InsetBottom != 0 {
		h -= 34
	}
	return geometry.Rect(x, y, w, h)
}

func TestContentBoxEdgesAndNestedGeometry(t *testing.T) {
	native := &contentSafeWindow{area: geometry.Rect(12, 24, 330, 742)}
	outer, inner := NewContentBox(), NewContentBox()
	leaf := newTestWidget()
	outer.SetChild(inner)
	inner.SetChild(leaf)
	h := contentHost(t, native, outer, geometry.Size{Width: 360, Height: 800})
	if outer.InsetEdges() != InsetAll || outer.Focusable() || len(outer.EventControllers()) != 0 {
		t.Fatal("构造默认值或行为不正确")
	}
	for a := InsetNone; a <= InsetAll; a++ {
		for b := InsetNone; b <= InsetAll; b++ {
			outer.SetInsetEdges(a)
			inner.SetInsetEdges(b)
			h.layoutDirty = true
			before := native.queries
			h.layoutFrame(outer)
			if native.queries != before+1 {
				t.Fatal("嵌套容器重复查询原生区域")
			}
			if inner.Rect() != expectedContentArea(a) {
				t.Fatalf("外层选边 %d：%v", a, inner.Rect())
			}
			if outer.ChildrenClipRect() != inner.Rect() || inner.ChildrenClipRect() != leaf.Rect() {
				t.Fatalf("内外层裁剪未使用各自局部内容区：%v/%v", outer.ChildrenClipRect(), inner.ChildrenClipRect())
			}
			if got := leaf.Snapshot().Bounds; got != expectedContentArea(a|b) {
				t.Fatalf("内外层选边 %d/%d 重复或遗漏退让：%v", a, b, got)
			}
		}
	}
	outer.SetInsetEdges(InsetEdges(255))
	if outer.InsetEdges() != InsetAll {
		t.Fatal("未去除未知选边位")
	}
	info := outer.Snapshot()
	if info.Role != RoleBox || info.Bounds != geometry.Rect(0, 0, 360, 800) || len(info.Actions) != 0 || len(info.Children) != 1 {
		t.Fatalf("语义快照丢失原始边界或伪造动作：%+v", info)
	}
}

func TestContentBoxPartialEmptyAndMovedAllocation(t *testing.T) {
	native := &contentSafeWindow{area: geometry.Rect(0, 24, 360, 742)}
	b := NewContentBox()
	leaf := newTestWidget()
	b.SetChild(leaf)
	h := contentHost(t, native, b, geometry.Size{Width: 360, Height: 800})
	h.layoutFrame(b)
	for _, tc := range []struct{ rect, want geometry.Rectangle }{
		{geometry.Rect(20, 10, 300, 100), geometry.Rect(0, 14, 300, 86)},
		{geometry.Rect(20, 80, 300, 100), geometry.Rect(0, 0, 300, 100)},
		{geometry.Rect(0, 780, 360, 20), geometry.Rect(0, 0, 360, 0)},
		{geometry.Rect(0, 0, 360, 10), geometry.Rect(0, 10, 360, 0)},
		{geometry.Rect(0, 0, 0, 0), geometry.Rectangle{}},
	} {
		b.Arrange(tc.rect)
		if leaf.Rect() != tc.want {
			t.Fatalf("实际位置 %v：得到 %v，期望 %v", tc.rect, leaf.Rect(), tc.want)
		}
	}
	// 同尺寸、不同位置必须在 Arrange 当次重算，不能使用测量缓存中的旧间距。
	b.Arrange(geometry.Rect(20, 10, 300, 100))
	b.Arrange(geometry.Rect(20, 80, 300, 100))
	if leaf.Rect() != geometry.Rect(0, 0, 300, 100) {
		t.Fatal("位置变化沿用了旧退让")
	}
	// 小数 DIP 保留原值，绘制像素对齐不参与布局。
	native.area = geometry.Rect(0, 24.25, 360, 741.5)
	h.layoutDirty = true
	h.layoutFrame(b)
	if leaf.Rect() != native.area {
		t.Fatalf("小数区域被取整：%v", leaf.Rect())
	}
}

func TestContentBoxSiblingsAndOrdinaryPadding(t *testing.T) {
	native := &contentSafeWindow{area: geometry.Rect(12, 24, 330, 742)}
	row := NewLinearBox(layout.DirectionHorizontal)
	row.SetCrossAlign(layout.CrossStretch)
	left, right := NewContentBox(), NewContentBox()
	a, b := newTestWidget(), newTestWidget()
	left.SetMainWeight(1)
	right.SetMainWeight(1)
	left.SetChild(a)
	right.SetChild(b)
	row.AddChild(left)
	row.AddChild(right)
	h := contentHost(t, native, row, geometry.Size{Width: 360, Height: 800})
	h.layoutFrame(row)
	if native.queries != 1 || a.Snapshot().Bounds != geometry.Rect(12, 24, 168, 742) || b.Snapshot().Bounds != geometry.Rect(180, 24, 162, 742) {
		t.Fatalf("兄弟容器互相消费退让：left=%v right=%v queries=%d", a.Snapshot().Bounds, b.Snapshot().Bounds, native.queries)
	}
	h.SetWidget(nil)
	column := NewLinearBox(layout.DirectionVertical)
	column.SetCrossAlign(layout.CrossStretch)
	column.SetPadding(geometry.UniformInsets(40))
	box := NewContentBox()
	box.SetMainWeight(1)
	leaf := newTestWidget()
	box.SetChild(leaf)
	column.AddChild(box)
	h.SetWidget(column)
	h.layoutFrame(column)
	if leaf.Rect() != geometry.Rect(0, 0, 280, 720) {
		t.Fatalf("普通 Padding 已完成退让后又被扣减：%v", leaf.Rect())
	}
}

func TestContentBoxSafeAreaAvailabilityAndNotification(t *testing.T) {
	for _, tc := range []struct {
		name string
		area geometry.Rectangle
		err  error
		want geometry.Rectangle
	}{
		{"正常", geometry.Rect(0, 24, 360, 742), nil, geometry.Rect(0, 24, 360, 742)},
		{"完整", geometry.Rect(0, 0, 360, 800), nil, geometry.Rect(0, 0, 360, 800)},
		{"有效空区域", geometry.Rect(0, 24, 360, 0), nil, geometry.Rect(0, 24, 360, 0)},
		{"暂不可用", geometry.Rectangle{}, platform.ErrUnavailable, geometry.Rect(0, 0, 360, 800)},
		{"原生错误", geometry.Rectangle{}, errors.New("native query failed"), geometry.Rect(0, 0, 360, 800)},
		{"越界", geometry.Rect(0, 0, 361, 800), nil, geometry.Rect(0, 0, 360, 800)},
		{"非有限", geometry.Rect(0, float32(math.NaN()), 360, 800), nil, geometry.Rect(0, 0, 360, 800)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			native := &contentSafeWindow{area: tc.area, err: tc.err}
			b := NewContentBox()
			leaf := newTestWidget()
			b.SetChild(leaf)
			h := contentHost(t, native, b, geometry.Size{Width: 360, Height: 800})
			h.layoutFrame(b)
			if leaf.Rect() != tc.want {
				t.Fatalf("得到 %v，期望 %v", leaf.Rect(), tc.want)
			}
			// 静止、同尺寸下只派发安全区域事件，必须自行安排重新布局。
			native.area, native.err = geometry.Rect(0, 40, 360, 720), nil
			h.layoutDirty, h.paintDirty = false, false
			mustDispatch(t, h, events.SafeAreaEvent{})
			if !h.layoutDirty || !h.paintDirty || h.width != 360 || h.height != 800 {
				t.Fatal("安全区域通知未请求布局/绘制，或修改了客户区尺寸")
			}
			h.layoutFrame(b)
			if leaf.Rect() != native.area {
				t.Fatal("新通知仍使用旧的有效性或区域")
			}
		})
	}
	// 不支持能力的普通宿主和未挂载容器都不退让。
	b := NewContentBox()
	leaf := newTestWidget()
	b.SetChild(leaf)
	b.Arrange(geometry.Rect(0, 0, 360, 800))
	if leaf.Rect() != geometry.Rect(0, 0, 360, 800) {
		t.Fatal("未挂载时擅自退让")
	}
	h := contentHost(t, &chromeTestWindow{}, b, geometry.Size{Width: 360, Height: 800})
	h.layoutFrame(b)
	if leaf.Rect() != geometry.Rect(0, 0, 360, 800) {
		t.Fatal("无能力时伪造安全区域")
	}
}

func mustDispatch(t *testing.T, host Surface, event events.Event) {
	t.Helper()
	if err := host.DispatchEvent(event); err != nil {
		t.Fatal(err)
	}
}

func TestContentBoxRootIsolationAndPointerDispatch(t *testing.T) {
	native := &contentSafeWindow{area: geometry.Rect(12, 24, 330, 742)}
	b := NewContentBox()
	leaf := newTestWidget()
	b.SetChild(leaf)
	h := contentHost(t, native, b, geometry.Size{Width: 360, Height: 800})
	h.layoutFrame(b)
	clicks := 0
	c := NewClickEventController()
	c.ConnectClicked(func(EventContext, ClickInfo) { clicks++ })
	leaf.AddEventController(c)
	for _, point := range []geometry.Point{{X: 20, Y: 10}, {X: 20, Y: 30}} {
		mustDispatch(t, h, events.PointerEvent{EventType: events.PointerDown, Position: point, Button: events.PointerButtonLeft, Buttons: events.PointerButtonLeftDown})
		mustDispatch(t, h, events.PointerEvent{EventType: events.PointerUp, Position: point, Button: events.PointerButtonLeft})
	}
	if clicks != 1 {
		t.Fatalf("命中未跟随子控件实际退让区域：clicks=%d", clicks)
	}
	other := contentHost(t, &contentSafeWindow{area: geometry.Rect(0, 40, 360, 700)}, nil, geometry.Size{Width: 360, Height: 800})
	h.SetWidget(nil)
	other.SetWidget(b)
	other.layoutFrame(b)
	if leaf.Rect() != geometry.Rect(0, 40, 360, 700) || h.Widget() != nil {
		t.Fatal("宿主迁移沿用了旧区域或根节点")
	}
	// Popover 使用自己的 Root；不能沿所属 Surface 借用 owner 的客户坐标。
	p := &popover{}
	p.SetWidget(b)
	b.Arrange(geometry.Rect(0, 0, 100, 80))
	if leaf.Rect() != geometry.Rect(0, 0, 100, 80) {
		t.Fatal("Popover 借用了 owner 的安全区域")
	}
	p.SetWidget(nil)
}

func TestContentBoxMeasureAndQueryReentrancy(t *testing.T) {
	b := NewContentBox()
	child := &baselineSizedWidget{measurement: layout.MeasuredWithBaseline(geometry.Size{Width: 40, Height: 20}, 15)}
	b.SetChild(child)
	if got := b.Measure(layout.Unbounded()); got.Size != (geometry.Size{Width: 40, Height: 20}) || got.HasBaseline {
		t.Fatalf("自然测量加入了位置相关间距或基线：%v", got)
	}
	native := &contentSafeWindow{area: geometry.Rect(0, 24, 360, 742)}
	h := contentHost(t, native, b, geometry.Size{Width: 360, Height: 800})
	native.onQuery = func() { native.onQuery = nil; h.Destroy() }
	h.layoutFrame(b)
	if h.safeAreaValid || !h.destroyed {
		t.Fatal("查询回调销毁后继续保留观察")
	}
}

type contentMeasureChild struct {
	WidgetBase
	onMeasure func(layout.Constraint)
	arranged  int
}

func (w *contentMeasureChild) Measure(c layout.Constraint) layout.Measurement {
	if w.onMeasure != nil {
		w.onMeasure(c)
	}
	return layout.Measured(c.Min)
}
func (w *contentMeasureChild) Arrange(r geometry.Rectangle) { w.arranged++; w.WidgetBase.Arrange(r) }

func TestContentBoxChildReplacementDuringFinalMeasure(t *testing.T) {
	b := NewContentBox()
	old := &contentMeasureChild{}
	replacement := newTestWidget()
	b.SetChild(old)
	h := contentHost(t, &contentSafeWindow{area: geometry.Rect(0, 24, 360, 742)}, b, geometry.Size{Width: 360, Height: 800})
	old.onMeasure = func(c layout.Constraint) {
		if c.Max.Height == 742 {
			old.onMeasure = nil
			b.SetChild(replacement)
		}
	}
	h.layoutFrame(b)
	if old.arranged != 0 || old.Parent() != nil || replacement.Parent() != b || !h.layoutDirty {
		t.Fatal("测量回调替换后继续排列旧子控件，或丢失新的布局请求")
	}
	h.layoutFrame(b)
	if replacement.Rect() != geometry.Rect(0, 24, 360, 742) {
		t.Fatal("后续布局未正确排列替代控件")
	}
}

func TestContentBoxStyledSoftwarePainting(t *testing.T) {
	app := &application{style: style.Sheet(append(DefaultStyleRules(), style.Name("content-background").BackgroundColor(color.White))...)}
	useTestApplication(t, app)
	for _, scale := range []float32{1, 2} {
		out := &transparentFrame{}
		p, err := software.NewPainter(out)
		if err != nil {
			t.Fatal(err)
		}
		b := NewContentBox()
		b.SetStyleName("content-background")
		child := newPainterTestWidget(func(p Painter) { p.FillRect(geometry.Rect(0, 0, 80, 60), graphics.RGB(255, 0, 0)) })
		b.SetChild(child)
		h := contentHost(t, &contentSafeWindow{area: geometry.Rect(0, 8, 80, 44)}, b, geometry.Size{Width: 80, Height: 60})
		h.app = app
		h.layoutFrame(b)
		p.Begin(80*scale, 60*scale, scale)
		p.Clear(Color{})
		paintWidget(b, newPainter(p, geometry.Rect(0, 0, 80, 60)))
		p.End()
		// 预乘 RGBA、全不透明内部像素、零误差；采样远离裁剪边界和任何抗锯齿轮廓。
		for _, sample := range []struct {
			x, y int
			want color.RGBA
		}{{40, 4, color.RGBA{255, 255, 255, 255}}, {40, 30, color.RGBA{255, 0, 0, 255}}, {40, 56, color.RGBA{255, 255, 255, 255}}} {
			r, g, blue, a := out.image.At(sample.x*int(scale), sample.y*int(scale)).RGBA()
			got := color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(blue >> 8), uint8(a >> 8)}
			if got != sample.want {
				t.Fatalf("scale=%v pixel=(%d,%d)：%v，期望 %v", scale, sample.x, sample.y, got, sample.want)
			}
		}
		p.Destroy()
	}
}
