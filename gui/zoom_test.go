package gui

import (
	"fmt"
	"image/color"
	"math"
	"testing"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/graphics/software"
	"github.com/golang-gui/goui/style"
)

type zoomMeasuredWidget struct {
	WidgetBase
	measurement layout.Measurement
	constraint  layout.Constraint
	onMeasure   func()
}

func (w *zoomMeasuredWidget) Measure(c layout.Constraint) layout.Measurement {
	w.constraint = c
	if w.onMeasure != nil {
		w.onMeasure()
	}
	return w.measurement.Constrain(c)
}

func TestZoomLayoutAndBaseline(t *testing.T) {
	z := NewZoom()
	leaf := &zoomMeasuredWidget{measurement: layout.MeasuredWithBaseline(geometry.Size{Width: 80, Height: 40}, 12)}
	z.SetChild(leaf)
	z.SetScale(1.25)
	if got := z.Measure(layout.Unbounded()); got != layout.MeasuredWithBaseline(geometry.Size{Width: 100, Height: 50}, 15) || leaf.constraint.Max != (geometry.Size{Width: layout.Inf, Height: layout.Inf}) {
		t.Fatal("自然尺寸、基线或无界约束错误", got, leaf.constraint)
	}
	c := layout.Tight(geometry.Size{Width: 250, Height: 125})
	if got := z.Measure(c); got.Size != c.Max || leaf.constraint != layout.Tight(geometry.Size{Width: 200, Height: 100}) {
		t.Fatal("约束未按倍率传入子树", got, leaf.constraint)
	}
	z.Arrange(geometry.Rect(7, 9, 250, 125))
	if z.Rect() != geometry.Rect(7, 9, 250, 125) || leaf.Rect() != geometry.Rect(0, 0, 200, 100) {
		t.Fatal("分配改变父坐标或没有反向换算", z.Rect(), leaf.Rect())
	}
	z.SetMinSize(geometry.Size{Width: 120, Height: 60})
	if got := z.Measure(layout.Unbounded()); got.Size != (geometry.Size{Width: 120, Height: 60}) {
		t.Fatal("容器尺寸限制必须使用父空间DIP", got)
	}
	for _, invalid := range []float32{0, -1, float32(math.NaN()), float32(math.Inf(1))} {
		z.SetScale(invalid)
		if z.Scale() != 1 {
			t.Fatal("非法倍率未恢复1", invalid)
		}
	}
	z.SetVisible(false)
	if z.Measure(c) != (layout.Measurement{}) {
		t.Fatal("隐藏容器仍参与布局")
	}
}

func TestZoomNestedPaintInputAndSnapshot(t *testing.T) {
	setTestApplication(t, nil)
	backend := &recordingPainterBackend{scale: 2}
	root := new(painterTestContainer)
	outer, inner := NewZoom(), NewZoom()
	outer.SetScale(1.25)
	inner.SetScale(1.6)
	var pixelScale float32
	leaf := newPainterTestWidget(func(p Painter) {
		pixelScale = p.PixelScale()
		p.SetClipRect(geometry.Rect(1, 2, 5, 4))
		p.SetTransform(geometry.Scale(3, 3))
		p.FillRect(geometry.Rect(0, 0, 20, 10), graphics.RGB(255, 0, 0))
	})
	outer.SetChild(inner)
	inner.SetChild(leaf)
	root.AddChild(outer)
	sibling := newPainterTestWidget(func(p Painter) { p.FillRect(geometry.Rect(0, 0, 10, 10), graphics.RGB(0, 0, 255)) })
	root.AddChild(sibling)
	win := testWindowWithSurface(&window{surfaceBase: surfaceBase{rootBase: rootBase{width: 220, height: 180, painter: backend}}})
	win.SetWidget(root)
	t.Cleanup(win.Destroy)
	root.Arrange(geometry.Rect(7, 9, 200, 160))
	outer.Arrange(geometry.Rect(11, 13, 100, 80))
	inner.Arrange(geometry.Rect(5, 6, 60, 40))
	leaf.Arrange(geometry.Rect(3, 4, 20, 10))
	sibling.Arrange(geometry.Rect(140, 10, 10, 10))
	paintWidget(root, newPainter(backend, geometry.Rect(0, 0, 220, 180)))
	want := geometry.Rect(30.25, 37.5, 40, 20)
	if pixelScale != 4 || leaf.Snapshot().Bounds != want || len(backend.fills) != 2 {
		t.Fatal("缩放未进入栅格分辨率或语义边界", pixelScale, leaf.Snapshot(), backend.fills)
	}
	fill := backend.fills[0]
	if fill.transform != geometry.Translate(30.25, 37.5).Scale(6, 6) || fill.clip != geometry.Rect(32.25, 41.5, 10, 8) || backend.fills[1].transform != geometry.Translate(147, 19) {
		t.Fatal("局部Transform、布局裁剪或兄弟隔离错误", backend.fills)
	}
	if Pick(leaf, geometry.Point{X: 5, Y: 6}) != leaf || Pick(root, geometry.Point{X: 33.25, Y: 40.5}) != leaf {
		t.Fatal("Pick未按同一子树坐标换算")
	}
	var position geometry.Point
	leaf.AddEventController(newRecordingController("zoom", PhaseTarget, new([]string), func(ctx EventContext) { position, _ = ctx.Position() }))
	if err := win.DispatchEvent(events.PointerEvent{EventType: events.PointerMove, Position: geometry.Point{X: 40.25, Y: 49.5}}); err != nil {
		t.Fatal(err)
	}
	if position != (geometry.Point{X: 5, Y: 6}) {
		t.Fatal("输入与绘制的局部坐标不一致", position)
	}
	if Pick(root, geometry.Point{X: 63.25, Y: 40.5}) == leaf {
		t.Fatal("右边界仍命中叶节点")
	}
}

func TestZoomSoftwareClipAndIsolation(t *testing.T) {
	setTestApplication(t, nil)
	for _, deviceScale := range []float32{1, 1.25, 2} {
		out := &transparentFrame{}
		backend, err := software.NewPainter(out)
		if err != nil {
			t.Fatal(err)
		}
		z := NewZoom()
		z.SetScale(1.5)
		z.SetChild(newPainterTestWidget(func(p Painter) {
			p.IntersectClipRect(geometry.Rect(5, 2, 20, 10))
			p.FillRect(geometry.Rect(0, 0, 40, 20), graphics.RGB(255, 0, 0))
		}))
		z.Arrange(geometry.Rect(20, 20, 60, 30))
		backend.Begin(100*deviceScale, 80*deviceScale, deviceScale)
		backend.Clear(graphics.RGBA(0, 0, 0, 0))
		paintWidget(z, newPainter(backend, geometry.Rect(0, 0, 100, 80)))
		backend.End()
		// 预乘sRGB RGBA；点位远离对齐、clip取整及抗锯齿边界，颜色允许误差为0。
		for _, sample := range []struct {
			x, y int
			want color.RGBA
		}{
			{32, 28, color.RGBA{255, 0, 0, 255}}, {22, 28, color.RGBA{}}, {62, 28, color.RGBA{}}, {32, 42, color.RGBA{}},
		} {
			got := color.RGBAModel.Convert(out.image.At(int(float32(sample.x)*deviceScale), int(float32(sample.y)*deviceScale))).(color.RGBA)
			if got != sample.want {
				t.Fatalf("设备倍率=%g 采样=(%d,%d)=%v，预期%v", deviceScale, sample.x, sample.y, got, sample.want)
			}
		}
		backend.Destroy()
	}
}

func TestZoomScrollableComposition(t *testing.T) {
	for _, scale := range []float32{.75, 1, 1.25, 2} {
		for _, outside := range []bool{false, true} {
			t.Run(fmt.Sprintf("scale=%g/outside=%t", scale, outside), func(t *testing.T) {
				setTestApplication(t, nil)
				lv := NewListView()
				lv.SetModel(NewSliceListModel(make([]int, 1000)))
				d := newMockListDelegate(nil)
				lv.SetDelegate(d)
				z, scroll := NewZoom(), NewScrollView()
				z.SetScale(scale)
				scroll.SetDirection(ScrollVertical)
				scroll.SetLineHeight(10)
				var root Widget = scroll
				localScale := float32(1)
				if outside {
					z.SetChild(scroll)
					scroll.SetChild(lv)
					root, localScale = z, scale
				} else {
					z.SetChild(lv)
					scroll.SetChild(z)
				}
				win := testWindowWithSurface(&window{surfaceBase: surfaceBase{rootBase: rootBase{width: 200, height: 80}}})
				win.SetWidget(root)
				t.Cleanup(win.Destroy)
				root.Measure(layout.Tight(geometry.Size{Width: 200, Height: 80}))
				root.Arrange(geometry.Rect(0, 0, 200, 80))
				if len(lv.VisibleIndexes()) == 0 || len(lv.VisibleIndexes()) > 20 || d.setups > 30 {
					t.Fatal("缩放导致虚拟化失效", lv.VisibleIndexes(), d.setups)
				}
				scroll.SetScrollY(50)
				point := scroll.viewport.windowRect().Center()
				if err := win.DispatchEvent(events.WheelEvent{Position: point, DeltaY: 20, Mode: events.WheelDeltaPixel}); err != nil {
					t.Fatal(err)
				}
				if got, want := scroll.ScrollY(), float32(50)+20/localScale; math.Abs(float64(got-want)) > 1e-4 {
					t.Fatal("像素滚轮未使用接收控件局部单位", got, want)
				}
				before := scroll.ScrollY()
				if err := win.DispatchEvent(events.WheelEvent{Position: point, DeltaY: 1, Mode: events.WheelDeltaStep}); err != nil {
					t.Fatal(err)
				}
				if scroll.ScrollY() != before+10 {
					t.Fatal("步进滚轮错误缩放了步数", scroll.ScrollY(), before)
				}
				lv.Reveal(999)
				for range 20 {
					root.Arrange(root.Rect())
					if !lv.revealPending {
						break
					}
				}
				last := lv.items[999]
				if lv.revealPending || last == nil {
					t.Fatal("缩放后的末行Reveal未完成", scroll.ScrollY(), lv.VisibleIndexes())
				}
				bounds, viewport := last.base().windowRect(), scroll.viewport.windowRect()
				if bounds.Y < viewport.Y-1e-3 || bounds.Y+bounds.Height > viewport.Y+viewport.Height+1e-3 {
					t.Fatal("末行未完整可见", bounds, viewport)
				}
				z.SetScale(1.5)
				root.Arrange(root.Rect())
				if len(lv.VisibleIndexes()) == 0 || d.setups > 60 {
					t.Fatal("运行时缩放破坏可见行复用", d.setups)
				}
			})
		}
	}
}

func TestZoomChildLifecycleAndSafeArea(t *testing.T) {
	setTestApplication(t, nil)
	z, box := NewZoom(), NewContentBox()
	z.SetScale(2)
	leaf := newTestWidget()
	box.SetChild(leaf)
	z.SetChild(box)
	h := contentHost(t, &contentSafeWindow{area: geometry.Rect(12, 24, 330, 742)}, z, geometry.Size{Width: 360, Height: 800})
	h.layoutFrame(z)
	if got := leaf.Snapshot().Bounds; got != geometry.Rect(12, 24, 330, 742) {
		t.Fatal("安全区域未换算", got)
	}
	if got := leaf.Rect(); got != geometry.Rect(6, 12, 165, 371) {
		t.Fatal("局部安全区域不是连续DIP", got)
	}
	z.SetChild(nil)
	if box.Parent() != nil || z.Child() != nil || len(z.Children()) != 0 {
		t.Fatal("清空子树仍残留结构")
	}
	replacement := newTestWidget()
	z.SetChild(replacement)
	replacement.base().destroy(replacement)
	if z.Measure(layout.Unbounded()).Size != (geometry.Size{}) {
		t.Fatal("已销毁子控件仍参与布局")
	}
}

func TestZoomWheelUnitsAcrossPropagation(t *testing.T) {
	setTestApplication(t, nil)
	outer, inner, leaf := NewZoom(), NewZoom(), newTestWidget()
	outer.SetScale(1.25)
	inner.SetScale(2)
	outer.SetChild(inner)
	inner.SetChild(leaf)
	win := testWindowWithSurface(&window{})
	win.SetWidget(outer)
	t.Cleanup(win.Destroy)
	outer.Arrange(geometry.Rect(0, 0, 250, 250))
	var values []float32
	for _, widget := range []Widget{leaf, inner, outer} {
		controller := NewWheelEventController()
		controller.ConnectScroll(func(ctx EventContext, info WheelInfo) {
			if ctx.Event().(events.WheelEvent).DeltaY != 20 {
				t.Fatal("改写了原始窗口事件")
			}
			values = append(values, info.DeltaY)
		})
		widget.AddEventController(controller)
	}
	for _, mode := range []events.WheelDeltaMode{events.WheelDeltaPixel, events.WheelDeltaStep} {
		values = nil
		if err := win.DispatchEvent(events.WheelEvent{Position: geometry.Point{X: 50, Y: 50}, DeltaY: 20, Mode: mode}); err != nil {
			t.Fatal(err)
		}
		want := []float32{8, 16, 20}
		if mode == events.WheelDeltaStep {
			want = []float32{20, 20, 20}
		}
		if len(values) != 3 {
			t.Fatal("滚轮未沿子树传播", values)
		}
		for i := range want {
			if values[i] != want[i] {
				t.Fatal("接收控件的滚轮单位错误", mode, values)
			}
		}
	}
}

type zoomCaretProbe struct {
	shortcutIMEProbe
	rect geometry.Rectangle
}

func (p *zoomCaretProbe) SetCaretRect(rect geometry.Rectangle) { p.rect = rect }

func TestZoomIMEAndPopoverCoordinates(t *testing.T) {
	setTestApplication(t, nil)
	z, leaf := NewZoom(), newTestWidget()
	z.SetScale(1.5)
	z.SetChild(leaf)
	win := testWindowWithSurface(&window{})
	win.SetWidget(z)
	t.Cleanup(win.Destroy)
	z.Arrange(geometry.Rect(10, 20, 150, 90))
	probe := new(zoomCaretProbe)
	win.inputMethod, win.focusedWidget = probe, leaf
	win.imSetCaretRect(geometry.Rect(4, 8, 1, 12))
	if probe.rect != geometry.Rect(16, 32, 1.5, 18) {
		t.Fatal("输入法候选框使用了未缩放局部坐标", probe.rect)
	}
	p := NewPopover(leaf, nil).(*popover)
	p.SetOffset(geometry.Point{X: 4, Y: 8})
	snapshot, err := p.queryPlacement()
	if err != nil || snapshot.anchor != geometry.Rect(16, 32, 0, 0) {
		t.Fatal("Point锚点未换算", snapshot.anchor, err)
	}
	p.SetPlacement(PopoverPlacementBottom)
	snapshot, err = p.queryPlacement()
	if err != nil || snapshot.anchor != geometry.Rect(10, 20, 150, 90) || snapshot.offset != (geometry.Point{X: 6, Y: 12}) {
		t.Fatal("相邻锚点未换算尺寸", snapshot.anchor, err)
	}
	area := geometry.Rect(2, 4, 30, 20)
	p.anchorArea = &area
	snapshot, err = p.queryPlacement()
	if err != nil || snapshot.anchor != geometry.Rect(13, 26, 45, 30) || snapshot.offset != (geometry.Point{X: 6, Y: 12}) {
		t.Fatal("局部锚定区域未换算", snapshot.anchor, err)
	}
}

func TestZoomPopoverScalePolicy(t *testing.T) {
	setTestApplication(t, nil)
	outer, document, anchor := NewZoom(), NewZoom(), newTestWidget()
	outer.SetScale(1.25)
	document.SetScale(2)
	document.SetScalePopovers(false)
	outer.SetChild(document)
	document.SetChild(anchor)
	win := testWindowWithSurface(&window{})
	win.SetWidget(outer)
	t.Cleanup(win.Destroy)
	outer.Arrange(geometry.Rect(10, 20, 300, 150))
	anchor.Arrange(geometry.Rect(0, 0, 80, 20))
	if !outer.ScalePopovers() || !new(Zoom).ScalePopovers() {
		t.Fatal("默认或零值没有启用浮层缩放")
	}
	if anchorPopoverScale(anchor) != 1.25 || anchor.Snapshot().Bounds != geometry.Rect(10, 20, 200, 50) {
		t.Fatal("文档倍率没有只从浮层尺寸中排除", anchor.Snapshot())
	}
	document.SetScalePopovers(true)
	if anchorPopoverScale(anchor) != 2.5 {
		t.Fatal("嵌套倍率没有组合")
	}
	outer.SetScalePopovers(false)
	if anchorPopoverScale(anchor) != 2 {
		t.Fatal("排除外层倍率清除了内层倍率")
	}
	if anchorPopoverScale(nil) != 1 {
		t.Fatal("空锚点的倍率不是1")
	}
}

func TestMapSizeWithinLayoutTree(t *testing.T) {
	setTestApplication(t, nil)
	root, from, to := newTestWidget(), newTestWidget(), newTestWidget()
	outer, source, target := NewZoom(), NewZoom(), NewZoom()
	outer.SetScale(1.25)
	source.SetScale(2)
	target.SetScale(.5)
	source.SetChild(from)
	target.SetChild(to)
	root.AddChild(source)
	root.AddChild(target)
	outer.SetChild(root)
	for _, mounted := range []bool{false, true} {
		if mounted {
			win := testWindowWithSurface(&window{surfaceBase: surfaceBase{rootBase: rootBase{contentScale: 1.5, width: 100, pixelWidth: 300}}})
			win.SetWidget(outer)
			t.Cleanup(win.Destroy)
			// 平移、尺寸分配和设备DPI不应改变同一布局树中的尺寸映射。
			from.Arrange(geometry.Rect(100000, -90000, 17, 23))
			to.Arrange(geometry.Rect(-12000, 13000, 19, 29))
		}
		for _, tc := range []struct {
			from, to Widget
			size     geometry.Size
			want     geometry.Size
		}{
			{from, to, geometry.Size{Width: 8, Height: 5}, geometry.Size{Width: 32, Height: 20}},
			{to, from, geometry.Size{Width: 32, Height: 20}, geometry.Size{Width: 8, Height: 5}},
			{from, source, geometry.Size{Width: 8, Height: 5}, geometry.Size{Width: 16, Height: 10}},
			{source, target, geometry.Size{Width: 8, Height: 5}, geometry.Size{Width: 8, Height: 5}},
			{from, from, geometry.Size{Width: 8, Height: 5}, geometry.Size{Width: 8, Height: 5}},
			{from, to, geometry.Size{}, geometry.Size{}},
		} {
			if got, ok := MapSize(tc.from, tc.to, tc.size); !ok || got != tc.want {
				t.Fatalf("已挂载=%t，映射结果=%v/%t，预期=%v", mounted, got, ok, tc.want)
			}
		}
	}
}

func TestMapSizeRejectsUnavailableSpacesAndNonFiniteResults(t *testing.T) {
	setTestApplication(t, nil)
	from, to, other := newTestWidget(), newTestWidget(), newTestWidget()
	source := NewZoom()
	source.SetScale(2)
	source.SetChild(from)
	root := newTestWidget()
	root.AddChild(source)
	root.AddChild(to)
	destroyed := newTestWidget()
	destroyed.base().destroy(destroyed)
	for _, tc := range []struct {
		from, to Widget
		size     geometry.Size
	}{
		{nil, to, geometry.Size{}}, {from, nil, geometry.Size{}},
		{from, other, geometry.Size{}}, {destroyed, destroyed, geometry.Size{}},
		{from, to, geometry.Size{Width: float32(math.NaN())}},
		{from, to, geometry.Size{Height: float32(math.Inf(1))}},
		{from, to, geometry.Size{Width: math.MaxFloat32}},
	} {
		if got, ok := MapSize(tc.from, tc.to, tc.size); ok || got != (geometry.Size{}) {
			t.Fatal("无有效映射仍返回尺寸", got, ok)
		}
	}
	first, second := testWindowWithSurface(&window{}), testWindowWithSurface(&window{})
	first.SetWidget(root)
	second.SetWidget(other)
	t.Cleanup(first.Destroy)
	t.Cleanup(second.Destroy)
	if got, ok := MapSize(from, other, geometry.Size{Width: 8, Height: 5}); ok || got != (geometry.Size{}) {
		t.Fatal("不同Surface间仍允许映射", got, ok)
	}
}

func TestMapSizeDuringPopoverMeasurement(t *testing.T) {
	p, _, plat, app := placementFixture(t, geometry.Rect(0, 0, 1000, 800))
	anchor, win := p.anchor, app.windows[0]
	win.SetWidget(nil)
	outer, document := NewZoom(), NewZoom()
	outer.SetScale(1.25)
	document.SetScale(2)
	outer.SetChild(document)
	document.SetChild(anchor)
	win.SetWidget(outer)
	outer.Arrange(geometry.Rect(10, 20, 200, 50))
	content := new(zoomMeasuredWidget)
	p.SetWidget(content)
	if got, ok := MapSize(anchor, content, anchor.Rect().Size); ok || got != (geometry.Size{}) || len(plat.created) != 0 {
		t.Fatal("查询提前关联未知Root或创建资源", got, ok)
	}
	var previous geometry.Size
	for _, tc := range []struct {
		outer, document bool
		want            geometry.Size
	}{
		{true, false, geometry.Size{Width: 160, Height: 40}},
		{true, true, geometry.Size{Width: 80, Height: 20}},
		{false, true, geometry.Size{Width: 100, Height: 25}},
	} {
		outer.SetScalePopovers(tc.outer)
		document.SetScalePopovers(tc.document)
		if previous.Width > 0 {
			if got, ok := MapSize(anchor, content, anchor.Rect().Size); !ok || got != previous {
				t.Fatal("查询预测了下次Show的策略而非使用当前Root倍率", got, ok, previous)
			}
		}
		measures := 0
		content.onMeasure = func() {
			mapped, ok := MapSize(anchor, content, anchor.Rect().Size)
			if !ok || mapped != tc.want {
				t.Fatal("隐藏测量没有使用当前目标Root的倍率", mapped, ok, tc.want)
			}
			content.measurement = layout.Measured(mapped)
			measures++
		}
		if err := p.Show(); err != nil {
			t.Fatal(err)
		}
		if measures == 0 || p.requestedSize != (geometry.Size{Width: 200, Height: 50}) {
			t.Fatal("跨Root等宽重复缩放或未在Show中测量", measures, p.requestedSize)
		}
		p.pixelWidth = p.width * 3
		win.width, win.pixelWidth = 500, 1000
		if got, ok := MapSize(content, anchor, tc.want); !ok || got != anchor.Rect().Size {
			t.Fatal("反向映射不能还原尺寸", got, ok)
		}
		p.Hide()
		if got, ok := MapSize(anchor, content, anchor.Rect().Size); !ok || got != tc.want {
			t.Fatal("隐藏使已建立的布局映射失效", got, ok)
		}
		previous = tc.want
	}
	if len(plat.created) != 1 {
		t.Fatal("尺寸映射或重新Show重建了原生资源", len(plat.created))
	}
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	childPopup := NewPopover(content, nil)
	t.Cleanup(childPopup.Destroy)
	zoom, child := NewZoom(), newTestWidget()
	zoom.SetScale(2)
	child.SetMinSize(geometry.Size{Width: 20, Height: 10})
	zoom.SetChild(child)
	childPopup.SetWidget(zoom)
	if err := childPopup.Show(); err != nil {
		t.Fatal(err)
	}
	if got, ok := MapSize(anchor, child, anchor.Rect().Size); !ok || got != (geometry.Size{Width: 50, Height: 12.5}) {
		t.Fatal("级联Root或目标子树Zoom重复计入倍率", got, ok)
	}
}

func TestZoomPopoverLayoutPaintAndSurfaceInput(t *testing.T) {
	p, _, _, app := placementFixture(t, geometry.Rect(0, 0, 1000, 800))
	win, anchor := app.windows[0], p.anchor
	win.SetWidget(nil)
	z := NewZoom()
	z.SetScale(1.5)
	z.SetChild(anchor)
	win.SetWidget(z)
	z.Arrange(geometry.Rect(10, 20, 150, 60))
	var pixelScale float32
	leaf := newPainterTestWidget(func(draw Painter) {
		pixelScale = draw.PixelScale()
		draw.SetClipRect(geometry.Rect(4, 3, 12, 8))
		draw.FillRect(geometry.Rect(0, 0, 40, 20), graphics.RGB(255, 0, 0))
	})
	leaf.SetMinSize(geometry.Size{Width: 40, Height: 20})
	p.SetWidget(leaf)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	settlePlacement(t, p)
	backend := p.painter.(*recordingPainterBackend)
	backend.fills = nil
	p.pixelWidth, p.pixelHeight = p.width*2, p.height*2
	var afterScale float32
	var afterBounds geometry.Rectangle
	p.ConnectAfterPaint(func(draw Painter, bounds geometry.Rectangle) {
		afterScale, afterBounds = draw.PixelScale(), bounds
	})
	p.paint()
	if leaf.Rect() != geometry.Rect(0, 0, 40, 20) || leaf.Snapshot().Bounds != geometry.Rect(0, 0, 60, 30) ||
		pixelScale != 3 || p.frameScale() != 2 || afterScale != 2 || afterBounds != geometry.Rect(0, 0, 60, 30) {
		t.Fatal("浮层缩放污染本地分配、DPI或AfterPaint", leaf.Rect(), leaf.Snapshot(), pixelScale, afterScale, afterBounds)
	}
	fill := backend.fills[len(backend.fills)-1]
	if fill.transform != geometry.Scale(1.5, 1.5) || fill.clip != geometry.Rect(6, 4.5, 18, 12) || !IsDrawable(leaf) {
		t.Fatal("绘制、结构裁剪或可见性没有使用统一映射", fill)
	}
	var local, raw geometry.Point
	leaf.AddEventController(newRecordingController("popup", PhaseTarget, new([]string), func(ctx EventContext) {
		if event, ok := ctx.Event().(events.PointerEvent); ok {
			local, _ = ctx.Position()
			raw = event.Position
		}
	}))
	point := geometry.Point{X: 30, Y: 15}
	if err := p.DispatchEvent(events.PointerEvent{EventType: events.PointerMove, Position: point}); err != nil {
		t.Fatal(err)
	}
	if local != (geometry.Point{X: 20, Y: 10}) || raw != point || Pick(leaf, local) != leaf {
		t.Fatal("输入被重复缩放或改写了原始事件", local, raw)
	}
	var delta float32
	wheel := NewWheelEventController()
	wheel.ConnectScroll(func(_ EventContext, info WheelInfo) { delta = info.DeltaY })
	leaf.AddEventController(wheel)
	if err := p.DispatchEvent(events.WheelEvent{Position: point, DeltaY: 15, Mode: events.WheelDeltaPixel}); err != nil || delta != 10 {
		t.Fatal("浮层滚轮没有使用内容DIP", delta, err)
	}
}

func TestZoomPopoverConstraintsAndLiveUpdate(t *testing.T) {
	p, _, plat, app := placementFixture(t, geometry.Rect(0, 0, 100, 80))
	win, anchor := app.windows[0], p.anchor
	win.SetWidget(nil)
	z := NewZoom()
	z.SetScale(2)
	z.SetChild(anchor)
	win.SetWidget(z)
	z.Arrange(geometry.Rect(0, 0, 80, 40))
	leaf := &zoomMeasuredWidget{measurement: layout.Measured(geometry.Size{Width: 80, Height: 60})}
	leaf.SetFocusable(true)
	p.SetWidget(leaf)
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	settlePlacement(t, p)
	if p.requestedSize != (geometry.Size{Width: 100, Height: 80}) || leaf.Rect().Size != (geometry.Size{Width: 50, Height: 40}) {
		t.Fatal("工作区约束没有反向转换", p.requestedSize, leaf.Rect())
	}
	p.SetFocusedWidget(leaf)
	native, backend := testPopoverPopup(p), p.painter
	closed := 0
	p.ConnectClosed(func() { closed++ })
	z.SetScale(.75)
	z.Arrange(geometry.Rect(0, 0, 80, 40))
	refreshAnchoredPopovers(win)
	if !p.layoutDirty {
		t.Fatal("宿主完成布局后没有使可见浮层失效")
	}
	settlePlacement(t, p)
	if p.requestedSize != (geometry.Size{Width: 60, Height: 45}) || p.widgetScale() != .75 ||
		testPopoverPopup(p) != native || p.painter != backend || len(plat.natives) != 1 || p.FocusedWidget() != leaf || closed != 0 {
		t.Fatal("动态缩放未更新尺寸或重建了呈现/焦点", p.requestedSize, p.widgetScale(), closed)
	}
	z.SetScalePopovers(false)
	refreshAnchoredPopovers(win)
	settlePlacement(t, p)
	if p.widgetScale() != 1 || p.requestedSize != (geometry.Size{Width: 80, Height: 60}) || p.FocusedWidget() != leaf || closed != 0 {
		t.Fatal("可见期间切换关联策略没有保留内容和焦点", p.requestedSize, p.widgetScale())
	}
}

func TestZoomPopoverScalesShellWithoutMutatingStyle(t *testing.T) {
	p, _, _, app := placementFixture(t, geometry.Rect(0, 0, 1000, 800))
	win, anchor := app.windows[0], p.anchor
	win.SetWidget(nil)
	z := NewZoom()
	z.SetScale(2)
	z.SetChild(anchor)
	win.SetWidget(z)
	z.Arrange(geometry.Rect(200, 200, 100, 50))
	p.transparent = true
	p.SetStyleName("popover")
	app.style = style.Sheet(style.Name("popover").Radius(8).BorderWidth(1.5).BorderColor(color.Black).
		Shadow(style.Shadow{Color: color.Black, Offset: geometry.Point{X: 2, Y: 3}, BlurRadius: 4, SpreadRadius: 1}))
	if err := p.Show(); err != nil {
		t.Fatal(err)
	}
	_, border, shadow := p.surfaceStyle()
	radius, _ := border.CornerRadius()
	width, _ := border.BorderWidth()
	if radius != geometry.UniformCornerRadius(16) || width != 3 || shadow.Offset != (geometry.Point{X: 4, Y: 6}) ||
		shadow.BlurRadius != 8 || shadow.SpreadRadius != 2 || p.requestedSize != (geometry.Size{Width: 90, Height: 70}) {
		t.Fatal("浮层外壳或阴影分配没有统一缩放", radius, width, shadow, p.requestedSize)
	}
	original := p.resolvedStyle()
	originalRadius, _ := original.CornerRadius()
	originalWidth, _ := original.BorderWidth()
	if originalRadius != geometry.UniformCornerRadius(8) || originalWidth != 1.5 {
		t.Fatal("绘制修改了应用样式")
	}
}

func TestZoomPopoverSoftwareAndStandaloneRendering(t *testing.T) {
	for _, deviceScale := range []float32{1, 1.25, 2} {
		t.Run(fmt.Sprint(deviceScale), func(t *testing.T) {
			p, _, _, app := placementFixture(t, geometry.Rect(0, 0, 1000, 800))
			app.windows[0].SetWidget(nil)
			z := NewZoom()
			z.SetScale(2)
			z.SetChild(p.anchor)
			app.windows[0].SetWidget(z)
			z.Arrange(geometry.Rect(0, 0, 100, 60))
			app.SetStyleSheet(style.Sheet(style.Name("popover").BackgroundColor(color.RGBA{})))
			p.transparent = true
			p.SetStyleName("popover")
			leaf := newPainterTestWidget(func(draw Painter) {
				draw.FillRect(geometry.Rect(5, 4, 10, 8), graphics.RGB(255, 0, 0))
			})
			leaf.SetMinSize(geometry.Size{Width: 40, Height: 20})
			p.SetWidget(leaf)
			if err := p.Show(); err != nil {
				t.Fatal(err)
			}
			out := new(transparentFrame)
			backend, err := software.NewPainter(out)
			if err != nil {
				t.Fatal(err)
			}
			p.painter = backend
			p.pixelWidth, p.pixelHeight = p.width*deviceScale, p.height*deviceScale
			p.paint()
			// 预乘sRGB；远离边缘的采样必须精确一致，不依赖平台字体金图。
			for _, sample := range []struct {
				x, y int
				want color.RGBA
			}{
				{20, 12, color.RGBA{R: 255, A: 255}}, {8, 12, color.RGBA{}}, {32, 12, color.RGBA{}},
			} {
				got := color.RGBAModel.Convert(out.image.At(int(float32(sample.x)*deviceScale), int(float32(sample.y)*deviceScale))).(color.RGBA)
				if got != sample.want {
					t.Fatalf("设备倍率=%g，表面采样=(%d,%d)：%v，预期%v", deviceScale, sample.x, sample.y, got, sample.want)
				}
			}
			image, err := RenderWidget(leaf, 1)
			if err != nil || image.Bounds().Dx() != 40 || image.Bounds().Dy() != 20 ||
				color.RGBAModel.Convert(image.At(6, 5)).(color.RGBA) != (color.RGBA{R: 255, A: 255}) {
				t.Fatal("独立渲染继承了浮层或设备倍率", err)
			}
		})
	}
}

func TestZoomChildReplacementDuringMeasure(t *testing.T) {
	z := NewZoom()
	first := &zoomMeasuredWidget{measurement: layout.Measured(geometry.Size{Width: 80, Height: 40})}
	replacement := newTestWidget()
	first.onMeasure = func() { z.SetChild(replacement) }
	z.SetChild(first)
	z.SetScale(2)
	if got := z.Measure(layout.Unbounded()); got != (layout.Measurement{}) || z.Child() != replacement {
		t.Fatal("测量继续使用已替换子控件", got)
	}
	first.onMeasure = func() { z.base().destroy(z) }
	z.SetChild(first)
	z.Arrange(geometry.Rect(0, 0, 200, 100))
	if first.Rect() != (geometry.Rectangle{}) {
		t.Fatal("销毁后仍继续Arrange")
	}
}

func TestZoomOrdinaryScrollWrapping(t *testing.T) {
	z, scroll := NewZoom(), NewScrollView()
	z.SetScale(2)
	leaf := &zoomMeasuredWidget{measurement: layout.Measured(geometry.Size{Width: 120, Height: 300})}
	z.SetChild(leaf)
	scroll.SetDirection(ScrollVertical)
	scroll.SetChild(z)
	scroll.Arrange(geometry.Rect(0, 0, 200, 100))
	if scrollingWidget(z) != nil || leaf.constraint.Min.Width != scroll.contentAreaSize().Width/2 || leaf.Rect().Height != 300 {
		t.Fatal("普通内容误用虚拟路径或丢失纵向换行宽度", leaf.constraint, leaf.Rect())
	}
	scroll.SetScrollY(100)
	if z.Rect().Y != -100 || leaf.Rect().Y != 0 {
		t.Fatal("普通内容滚动没有留在父局部坐标", z.Rect(), leaf.Rect())
	}
}

func TestZoomTouchScrollUsesLocalDistance(t *testing.T) {
	setTestApplication(t, nil)
	z, scroll := NewZoom(), NewScrollView()
	z.SetScale(2)
	z.SetChild(scroll)
	scroll.SetTouchInertia(false)
	scroll.SetDirection(ScrollVertical)
	scroll.SetChild(&mockWidget{size: geometry.Size{Width: 80, Height: 600}})
	win := testWindowWithSurface(&window{})
	win.SetWidget(z)
	t.Cleanup(win.Destroy)
	z.Arrange(geometry.Rect(0, 0, 200, 200))
	touchInput(t, win, 1, events.PointerDown, 40, 120)
	touchInput(t, win, 1, events.PointerMove, 40, 80)
	if scroll.ScrollY() != 20 {
		t.Fatal("触摸距离没有反向换算到局部DIP", scroll.ScrollY())
	}
	touchInput(t, win, 1, events.PointerUp, 40, 80)
	if scroll.ScrollY() != 20 {
		t.Fatal("触摸结束重复施加位移", scroll.ScrollY())
	}
}

func TestZoomVirtualRecyclingKeepsRootLayoutClean(t *testing.T) {
	setTestApplication(t, nil)
	lv, z, scroll := NewListView(), NewZoom(), NewScrollView()
	lv.SetModel(NewSliceListModel(make([]int, 1000)))
	lv.SetDelegate(newMockListDelegate(nil))
	z.SetScale(1.25)
	z.SetChild(lv)
	scroll.SetChild(z)
	scroll.SetDirection(ScrollVertical)
	win := testWindowWithSurface(&window{surfaceBase: surfaceBase{rootBase: rootBase{width: 200, height: 90}}})
	win.SetWidget(scroll)
	t.Cleanup(win.Destroy)
	for range 10 {
		win.updateStateStyles()
		win.layoutFrame(scroll)
		if !win.layoutDirty {
			break
		}
	}
	if win.layoutDirty {
		t.Fatal("初始布局未收敛")
	}
	for i := range 100 {
		scroll.SetScrollY(float32(i) * 1.25)
		if win.layoutDirty {
			t.Fatal("缩放的虚拟行更替请求了整窗布局", i)
		}
	}
	z.SetScale(1.5)
	if !win.layoutDirty {
		t.Fatal("倍率修改没有请求布局")
	}
}

func TestZoomTabRevealsInContentCoordinates(t *testing.T) {
	for _, outside := range []bool{false, true} {
		t.Run(fmt.Sprintf("outside=%t", outside), func(t *testing.T) {
			setTestApplication(t, nil)
			z, scroll := NewZoom(), NewScrollView()
			z.SetScale(2)
			document := &mockWidget{size: geometry.Size{Width: 80, Height: 300}}
			button := NewButton()
			document.WidgetBase.AddChild(document, button)
			var root Widget = scroll
			if outside {
				z.SetChild(scroll)
				scroll.SetChild(document)
				root = z
			} else {
				scroll.SetChild(z)
				z.SetChild(document)
			}
			scroll.SetDirection(ScrollVertical)
			win := testWindowWithSurface(&window{})
			win.SetWidget(root)
			t.Cleanup(win.Destroy)
			root.Arrange(geometry.Rect(0, 0, 200, 80))
			button.Arrange(geometry.Rect(0, 200, 20, 10))
			if err := win.DispatchEvent(events.KeyEvent{EventType: events.KeyDown, Key: events.KeyTab}); err != nil {
				t.Fatal(err)
			}
			bounds, page := button.Snapshot().Bounds, scroll.viewport.windowRect()
			if win.FocusedWidget() != button || scroll.ScrollY() <= 0 || bounds.Y < page.Y || bounds.Y+bounds.Height > page.Y+page.Height {
				t.Fatal("Tab没有在缩放内容坐标中Reveal", bounds, page, scroll.ScrollY())
			}
		})
	}
}
