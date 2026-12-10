package gui

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"reflect"
	"testing"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/graphics/software"
	"github.com/golang-gui/goui/platform/typography"
	"github.com/golang-gui/goui/style"
)

type showTestWindow struct {
	platform.WindowManagement
	show   func() error
	paints int
}

func (n *showTestWindow) Show() error         { return n.show() }
func (n *showTestWindow) Destroy()            {}
func (n *showTestWindow) RequestPaint() error { n.paints++; return nil }

func TestWindowShow(t *testing.T) {
	// 每次 Show 都提交原生请求；不直接伪造焦点或状态，不修改逻辑焦点。
	native := &showTestWindow{}
	w := testWindowWithSurface(&window{surfaceBase: surfaceBase{platformWindow: native}})
	w.frameSuspended = true
	w.focusedWidget = newTestWidget()
	focused := w.focusedWidget
	calls, notifications := 0, 0
	w.ConnectFocus(func(bool) { notifications++ })
	w.ConnectState(func(WindowState) { notifications++ })
	native.show = func() error { calls++; return nil }
	for range 2 {
		if err := w.Show(); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 2 || w.Visible() || w.Focused() || notifications != 0 || w.focusedWidget != focused || w.frameSuspended || native.paints == 0 {
		t.Fatalf("Show 未保留请求与观察的边界：calls=%d focus=%v notifications=%d paints=%d", calls, w.Focused(), notifications, native.paints)
	}

	w.frameSuspended = true
	want := errors.New("native show failed")
	native.show = func() error { return want }
	if err := w.Show(); !errors.Is(err, want) || !w.frameSuspended {
		t.Fatalf("Show 失败应保留错误且不恢复绘制：%v", err)
	}
}

func TestWindowShowDestroyedDuringActivation(t *testing.T) {
	native := &showTestWindow{}
	w := testWindowWithSurface(&window{surfaceBase: surfaceBase{platformWindow: native}})
	native.show = func() error {
		// Win32/AppKit 原生激活可同步回调到应用，应用允许在回调中销毁窗口。
		w.Destroy()
		return nil
	}
	if err := w.Show(); !errors.Is(err, platform.ErrUnavailable) || native.paints != 0 || !w.frameSuspended {
		t.Fatalf("销毁后不应恢复帧或访问原生窗口：err=%v paints=%d", err, native.paints)
	}
	if err := w.Show(); !errors.Is(err, platform.ErrUnavailable) {
		t.Fatalf("已销毁窗口应返回不可用：%v", err)
	}
}

func TestWindowSetWidget(t *testing.T) {
	win := testWindowWithSurface(&window{})
	root := newTestWidget()

	win.SetWidget(root)

	if win.Widget() != root {
		t.Fatal("window root widget was not set")
	}
	if root.Window() != win {
		t.Fatal("root widget window was not set")
	}

	win.SetWidget(nil)
	if root.Window() != nil {
		t.Fatal("old root widget window was not cleared")
	}
}

func TestWindowRequestPaintWithoutPlatformWindow(t *testing.T) {
	win := testWindowWithSurface(&window{})

	if err := win.RequestPaint(); err != nil {
		t.Fatal(err)
	}
}

type windowCursorRecorder struct{ shape platform.CursorShape }

func (c *windowCursorRecorder) SetShape(shape platform.CursorShape) { c.shape = shape }
func (*windowCursorRecorder) Destroy()                              {}

func TestWindowCapturedDragOwnsCursor(t *testing.T) {
	for _, end := range []string{"release", "cancel", "hide", "disable", "unmount", "focus-loss", "native-takeover"} {
		t.Run(end, func(t *testing.T) {
			root, handle, other := newTestWidget(), newTestWidget(), newTestWidget()
			root.Arrange(geometry.Rect(0, 0, 300, 100))
			handle.Arrange(geometry.Rect(10, 0, 8, 100))
			other.Arrange(geometry.Rect(50, 0, 200, 100))
			handle.SetCursor(CursorResizeHorizontal)
			other.SetCursor(CursorText)
			root.AddChild(handle)
			root.AddChild(other)
			drag := NewDragEventController()
			handle.AddEventController(drag)
			motion := NewMotionEventController()
			other.AddEventController(motion)
			cursor := new(windowCursorRecorder)
			win := testWindowWithSurface(&window{surfaceBase: surfaceBase{cursor: cursor}})
			win.SetWidget(root)
			t.Cleanup(win.Destroy)
			pointer := func(kind events.EventType, x float32, down bool) {
				t.Helper()
				buttons := events.PointerButtons(0)
				if down {
					buttons = events.PointerButtonLeftDown
				}
				if err := win.DispatchEvent(events.PointerEvent{EventType: kind, Position: geometry.Point{X: x, Y: 30}, Button: events.PointerButtonLeft, Buttons: buttons}); err != nil {
					t.Fatal(err)
				}
			}
			pointer(events.PointerMove, 14, false)
			pointer(events.PointerDown, 14, true)
			// 大幅移动，且不执行布局：模拟快速拖动及尺寸达到限制后越过手柄。
			pointer(events.PointerMove, 200, true)
			if win.dispatcher.captureTarget != handle || !motion.Hover() {
				t.Fatal("drag capture and live hover must remain independent")
			}
			if cursor.shape != platform.CursorResizeHorizontal {
				t.Fatalf("captured cursor=%v, want horizontal resize", cursor.shape)
			}
			win.applyCursor() // A paint-side cursor refresh must not restore hover early.
			if cursor.shape != platform.CursorResizeHorizontal {
				t.Fatal("paint refresh overrode captured cursor")
			}
			switch end {
			case "release":
				pointer(events.PointerUp, 200, false)
			case "cancel":
				drag.Reset()
			case "hide":
				handle.SetVisible(false)
			case "disable":
				handle.SetEnabled(false)
			case "unmount":
				root.RemoveChild(handle)
			case "focus-loss":
				_ = win.DispatchEvent(events.FocusEvent{Focused: false})
			case "native-takeover":
				win.dispatcher.gesture.takeOver()
			}
			win.applyCursor()
			if win.dispatcher.captureTarget != nil || cursor.shape != platform.CursorText {
				t.Fatalf("%s left capture/cursor: %v %v", end, win.dispatcher.captureTarget, cursor.shape)
			}
		})
	}
}

func TestWindowStyleNameOnlyInvalidatesOwnPaint(t *testing.T) {
	win, other := testWindowWithSurface(&window{}), testWindowWithSurface(&window{})
	root := newTestWidget()
	root.SetStyleName("content-style")
	win.SetWidget(root)
	win.paintDirty, win.layoutDirty = false, false
	before := win.Snapshot()
	win.SetStyleName("special-window")
	if win.StyleName() != "special-window" || !win.paintDirty || win.layoutDirty {
		t.Fatal("window style must request paint, not change layout")
	}
	if other.StyleName() != "" || other.paintDirty || root.StyleName() != "content-style" || !reflect.DeepEqual(win.Snapshot(), before) {
		t.Fatal("window style leaked to other windows, child styles or semantic geometry")
	}
	win.paintDirty = false
	win.SetStyleName("special-window")
	if win.paintDirty {
		t.Fatal("setting the same window style must be a no-op")
	}
	win.SetStyleName("")
	if win.StyleName() != "" || !win.paintDirty {
		t.Fatal("empty style name must restore the default background")
	}
	win.Destroy()
	win.paintDirty = false
	win.SetStyleName("after-destroy")
	if win.StyleName() != "" || win.paintDirty {
		t.Fatal("destroyed window accepted a style change")
	}
}

// 物理像素采样远离圆角和抗锯齿：x=2 DIP、y=30 DIP 位于窗口背景边缘，
// 不在 5 DIP 的控件绘制区内；(30,30) 位于辅助窗的实色内容中。输出按预乘
// RGBA 精确比较，不涉及字体。分别覆盖应用 1x/2x 的独立背景、多窗口和重绘。
func TestWindowBackgroundStyleIsIsolated(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		t.Run(fmt.Sprintf("%gx", scale), func(t *testing.T) {
			rules := func(background color.Color) style.StyleSheet {
				return style.Sheet(
					style.Name("window").BackgroundColor(background),
					// These geometry fields must not override GUI-owned chrome.
					style.Name("transparent-window").BackgroundColor(color.Transparent).Radius(40).BorderWidth(20),
					style.Name("dark-window").BackgroundColor(color.Gray{32}),
				)
			}
			app := &application{style: rules(color.Gray{245})}
			useTestApplication(t, app)
			makeWindow := func(framed bool) (*window, *transparentFrame) {
				output := &transparentFrame{}
				p, err := software.NewPainter(output)
				if err != nil {
					t.Fatal(err)
				}
				w := testWindowWithSurface(&window{surfaceBase: surfaceBase{rootBase: rootBase{width: 80, height: 60,
					pixelWidth: 80 * scale, pixelHeight: 60 * scale, transparent: true, painter: p}}, clientChrome: framed})
				w.SetWidget(newPainterTestWidget(func(p Painter) {
					p.FillRect(geometry.Rect(16, 16, 48, 28), graphics.RGB(12, 34, 56))
				}))
				t.Cleanup(w.Destroy)
				return w, output
			}
			pixel := func(output *transparentFrame, x, y float32) color.RGBA {
				return color.RGBAModel.Convert(output.image.At(int(x*scale), int(y*scale))).(color.RGBA)
			}
			main, mainOutput := makeWindow(true)
			aux, auxOutput := makeWindow(false)
			main.paint()
			aux.paint()
			if got := pixel(mainOutput, 2, 30); got != (color.RGBA{245, 245, 245, 255}) {
				t.Fatalf("default main background: %v", got)
			}
			aux.SetStyleName("transparent-window")
			aux.paint()
			main.paint()
			if got := pixel(auxOutput, 2, 30); got != (color.RGBA{}) {
				t.Fatalf("auxiliary window did not clear its own background: %v", got)
			}
			if got := pixel(auxOutput, 30, 30); got != (color.RGBA{12, 34, 56, 255}) {
				t.Fatalf("transparent background changed content painting: %v", got)
			}
			if got := pixel(mainOutput, 2, 30); got != (color.RGBA{245, 245, 245, 255}) || main.resizeBorderWidth() != 5 {
				t.Fatalf("auxiliary style changed the main background or chrome: %v", got)
			}
			aux.SetStyleName("dark-window")
			aux.paint()
			if pixel(auxOutput, 2, 30) != (color.RGBA{32, 32, 32, 255}) ||
				aux.decorationPalette(true).frame.Y != 90 || main.decorationPalette(true).frame.Y != 165 {
				t.Fatal("decoration palettes must follow each window's own background")
			}
			aux.SetStyleName("")
			aux.paint()
			if got := pixel(auxOutput, 2, 30); got != (color.RGBA{245, 245, 245, 255}) {
				t.Fatalf("empty style did not restore the default: %v", got)
			}
			aux.SetStyleName("transparent-window")
			app.style = rules(color.Gray{40})
			main.paint()
			aux.paint()
			if pixel(mainOutput, 2, 30) != (color.RGBA{40, 40, 40, 255}) || pixel(auxOutput, 2, 30) != (color.RGBA{}) {
				t.Fatal("application theme update lost independent background selection")
			}
			another, anotherOutput := makeWindow(false)
			another.SetStyleName("transparent-window")
			aux.Destroy()
			main.paint()
			another.paint()
			if pixel(mainOutput, 2, 30) != (color.RGBA{40, 40, 40, 255}) || pixel(anotherOutput, 2, 30) != (color.RGBA{}) {
				t.Fatal("closing one transparent window changed other windows")
			}
		})
	}
}

func TestWindowDispatchEventHandlesSize(t *testing.T) {
	win := testWindowWithSurface(&window{})

	// SizeEvent carries both logical (DIP) and physical (pixel) size; scale is
	// derived as PixelWidth/Width (here 2x).
	if err := win.DispatchEvent(events.SizeEvent{
		Width: 320, Height: 240,
		PixelWidth: 640, PixelHeight: 480,
	}); err != nil {
		t.Fatal(err)
	}
	if win.width != 320 || win.height != 240 {
		t.Fatalf("unexpected logical size: %gx%g", win.width, win.height)
	}
	if win.pixelWidth != 640 || win.pixelHeight != 480 {
		t.Fatalf("unexpected physical size: %gx%g", win.pixelWidth, win.pixelHeight)
	}
	if !win.layoutDirty || !win.paintDirty {
		t.Fatal("size event did not request layout and paint")
	}
}

func TestWindowDispatchEventHandlesFocus(t *testing.T) {
	win := testWindowWithSurface(&window{})
	var calls []bool
	win.ConnectFocus(func(focused bool) {
		calls = append(calls, focused)
	})

	if err := win.DispatchEvent(events.FocusEvent{Focused: true}); err != nil {
		t.Fatal(err)
	}
	if !win.Focused() {
		t.Fatal("window focus was not set")
	}

	if err := win.DispatchEvent(events.FocusEvent{Focused: true}); err != nil {
		t.Fatal(err)
	}
	if err := win.DispatchEvent(events.FocusEvent{Focused: false}); err != nil {
		t.Fatal(err)
	}
	if win.Focused() {
		t.Fatal("window focus was not cleared")
	}

	if len(calls) != 2 || !calls[0] || calls[1] {
		t.Fatalf("unexpected focus changed calls: %v", calls)
	}
}

func TestWindowSetFocusedWidgetValidatesTarget(t *testing.T) {
	win := testWindowWithSurface(&window{})
	root := newTestWidget()
	child := newTestWidget()
	root.AddChild(child)
	win.SetWidget(root)

	if win.SetFocusedWidget(child) {
		t.Fatal("non-focusable widget should not be focused")
	}
	child.SetFocusable(true)
	if !win.SetFocusedWidget(child) {
		t.Fatal("focusable child should be focused")
	}
	if win.FocusedWidget() != child || !child.Focused() || !child.ContainsFocus() || !root.ContainsFocus() {
		t.Fatal("focused widget state was not set")
	}

	other := newTestWidget()
	other.SetFocusable(true)
	if win.SetFocusedWidget(other) {
		t.Fatal("unmounted widget should not be focused")
	}

	child.SetVisible(false)
	if win.SetFocusedWidget(child) {
		t.Fatal("hidden widget should not be focused")
	}
}

func TestWindowPaintPerformsPendingLayoutBeforePainting(t *testing.T) {
	painter := new(testGraphicsPainter)
	win := testWindowWithSurface(&window{surfaceBase: surfaceBase{rootBase: rootBase{
		painter:     painter,
		width:       320,
		height:      240,
		pixelWidth:  640,
		pixelHeight: 480,
	}},
	})
	root := newLayoutPassWidget()
	win.SetWidget(root)

	win.layoutDirty = false
	win.paintDirty = false

	root.RequestLayout()

	if !win.layoutDirty {
		t.Fatal("request layout did not mark window layout dirty")
	}
	if !win.paintDirty {
		t.Fatal("request layout did not request paint")
	}

	if err := win.DispatchEvent(events.PaintEvent{}); err != nil {
		t.Fatal(err)
	}

	if root.measures != 1 {
		t.Fatalf("expected one measure before paint, got %d", root.measures)
	}
	if root.arranges != 1 {
		t.Fatalf("expected one arrange before paint, got %d", root.arranges)
	}
	if root.paints != 1 {
		t.Fatalf("expected one paint, got %d", root.paints)
	}
	if root.measuredAvailable != (geometry.Size{Width: 320, Height: 240}) {
		t.Fatalf("unexpected measure available size: %+v", root.measuredAvailable)
	}
	if root.arrangedRect != geometry.Rect(0, 0, 320, 240) {
		t.Fatalf("unexpected arranged rect: %+v", root.arrangedRect)
	}
	if win.layoutDirty {
		t.Fatal("layout dirty was not cleared after paint")
	}
	if win.paintDirty {
		t.Fatal("paint dirty was not cleared after paint")
	}
	if painter.begins != 1 || painter.ends != 1 {
		t.Fatalf("unexpected painter calls: begin=%d end=%d", painter.begins, painter.ends)
	}
}

func TestWindowCloseRequestCanPreventDestroy(t *testing.T) {
	win := testWindowWithSurface(&window{})
	destroyed := false

	win.ConnectCloseRequest(func(allow *bool) {
		*allow = false
	})
	win.ConnectDestroy(func() {
		destroyed = true
	})

	if err := win.DispatchEvent(events.CloseEvent{}); err != nil {
		t.Fatal(err)
	}

	if destroyed {
		t.Fatal("destroy signal fired after close request was prevented")
	}
	if win.destroyed {
		t.Fatal("window was destroyed after close request was prevented")
	}
}

func TestWindowCloseRequestAllowsDestroy(t *testing.T) {
	win := testWindowWithSurface(&window{})
	destroyed := false

	win.ConnectDestroy(func() {
		destroyed = true
	})

	if err := win.DispatchEvent(events.CloseEvent{}); err != nil {
		t.Fatal(err)
	}

	if !destroyed {
		t.Fatal("destroy signal did not fire")
	}
	if !win.destroyed {
		t.Fatal("window was not destroyed")
	}
}

func TestWindowDestroyDestroysRootWidget(t *testing.T) {
	var calls []string
	win := testWindowWithSurface(&window{})
	root := newLifecycleWidget("root", &calls)
	child := newLifecycleWidget("child", &calls)
	root.AddChild(child)
	win.SetWidget(root)

	calls = nil
	win.Destroy()

	assertStrings(t, calls, []string{
		"child unmount",
		"root unmount",
	})
	if win.Widget() != nil {
		t.Fatal("destroyed window still has a root widget")
	}
}

func TestWindowSnapshot(t *testing.T) {
	win := testWindowWithSurface(&window{surfaceBase: surfaceBase{id: "main",

		rootBase: rootBase{
			width:  320,
			height: 240,
		}}, title: "Main",
	})
	root := newTestWidget()
	root.SetID("root")
	win.SetWidget(root)

	info := win.Snapshot()

	if info.ID != "main" || info.Title != "Main" {
		t.Fatalf("unexpected window info: %+v", info)
	}
	if info.Widget.ID != "root" {
		t.Fatalf("unexpected root widget info: %+v", info.Widget)
	}
}

type layoutPassWidget struct {
	WidgetBase
	measures          int
	arranges          int
	paints            int
	measuredAvailable geometry.Size
	arrangedRect      geometry.Rectangle
}

func newLayoutPassWidget() *layoutPassWidget {
	return new(layoutPassWidget)
}

func (w *layoutPassWidget) Measure(c layout.Constraint) layout.Measurement {
	w.measures++
	w.measuredAvailable = c.Max
	return layout.Measured(c.Max)
}

func (w *layoutPassWidget) Arrange(rect geometry.Rectangle) {
	w.arranges++
	w.arrangedRect = rect
	w.WidgetBase.Arrange(rect)
}

func (w *layoutPassWidget) Paint(p Painter) {
	w.paints++
}

type testGraphicsPainter struct {
	scale  float32
	begins int
	ends   int
}

func (p *testGraphicsPainter) Name() string                                     { return "test" }
func (p *testGraphicsPainter) SnapRect(r geometry.Rectangle) geometry.Rectangle { return r }

func (p *testGraphicsPainter) Destroy() {}
func (p *testGraphicsPainter) RenderImage(int, int, float32, func()) (image.Image, error) {
	return nil, errors.New("test painter does not rasterize")
}

func (p *testGraphicsPainter) NewImage(src image.Image) (graphics.Image, error) {
	return newTestNativeImage(src), nil
}

func (p *testGraphicsPainter) PixelScale() float32        { return p.scale }
func (p *testGraphicsPainter) SetPixelSnap(PixelSnapMode) {}

func (p *testGraphicsPainter) Begin(width, height, scale float32) {
	p.scale = scale
	p.begins++
}

func (p *testGraphicsPainter) End() {
	p.ends++
}

func (p *testGraphicsPainter) SetClipRect(rect graphics.Rectangle) {}

func (p *testGraphicsPainter) Clear(color graphics.Color) {}

func (p *testGraphicsPainter) DrawBoxShadow(rect graphics.Rectangle, radius geometry.CornerRadius, shadow graphics.BoxShadow) {
}

func (p *testGraphicsPainter) FillRect(rect graphics.Rectangle, brush graphics.Brush) {}

func (p *testGraphicsPainter) FillRoundRect(rect graphics.Rectangle, radius float32, brush graphics.Brush) {
}

func (p *testGraphicsPainter) FillEllipse(center graphics.Point, xRadius, yRadius float32, brush graphics.Brush) {
}

func (p *testGraphicsPainter) FillPath(path graphics.Path, brush graphics.Brush) {}

func (p *testGraphicsPainter) DrawLine(p0, p1 graphics.Point, strokeWidth float32, brush graphics.Brush) {
}

func (p *testGraphicsPainter) DrawRect(rect graphics.Rectangle, strokeWidth float32, brush graphics.Brush) {
}

func (p *testGraphicsPainter) DrawRoundRect(rect graphics.Rectangle, radius, strokeWidth float32, brush graphics.Brush) {
}

func (p *testGraphicsPainter) DrawEllipse(center graphics.Point, xRadius, yRadius, strokeWidth float32, brush graphics.Brush) {
}

func (p *testGraphicsPainter) DrawPath(path graphics.Path, strokeWidth float32, brush graphics.Brush) {
}

func (p *testGraphicsPainter) DrawTextLayout(origin graphics.Point, layout typography.TextLayout) {}

func (p *testGraphicsPainter) DrawImage(rect graphics.Rectangle, img graphics.Image) {}
func (p *testGraphicsPainter) SetTransform(matrix geometry.Transform)                {}

type recordedControlsPosition struct {
	Position    geometry.Point
	HasPosition bool
}

type desktopTestWindow struct {
	chromeTestWindow
	parent                                            platform.Window
	chrome                                            platform.WindowChrome
	state                                             WindowState
	controls                                          geometry.Rectangle
	nativeButtons                                     bool
	queryError, commandError, hitError, positionError error
	requests                                          []WindowState
	minimums                                          []geometry.Size
	hitTest                                           func(geometry.Point) platform.WindowHit
	moveRequests                                      int
	resizeRequests                                    []platform.WindowEdge
	positions                                         []recordedControlsPosition
	windowReference                                   platform.Window
	windowPosition                                    geometry.Point
	onMove                                            func()
	onState                                           func()
}

func (w *desktopTestWindow) Parent() platform.Window { return w.parent }
func (w *desktopTestWindow) SetParent(parent platform.Window) error {
	w.parent = parent
	return nil
}
func (*desktopTestWindow) SetTitle(string) error { return nil }
func (*desktopTestWindow) Hide() error           { return nil }

func (w *desktopTestWindow) Chrome() platform.WindowChrome { return w.chrome }
func (w *desktopTestWindow) State() WindowState            { return w.state }
func (w *desktopTestWindow) RequestState(state WindowState) error {
	w.requests = append(w.requests, state)
	if w.onState != nil {
		w.onState()
	}
	return w.commandError
}
func (w *desktopTestWindow) ControlsRect() (geometry.Rectangle, error) {
	return w.controls, w.queryError
}
func (w *desktopTestWindow) SetControlsPosition(p *geometry.Point) error {
	if !w.nativeButtons {
		return platform.ErrUnsupported
	}
	var v recordedControlsPosition
	if p != nil {
		v = recordedControlsPosition{Position: *p, HasPosition: true}
	}
	w.positions = append(w.positions, v)
	if w.positionError != nil {
		return w.positionError
	}
	if p != nil {
		w.controls.Pos = *p
	} else {
		w.controls.Pos = geometry.Point{X: 12, Y: 8}
	}
	return nil
}
func (w *desktopTestWindow) SetMinSize(width, height float32) {
	w.minimums = append(w.minimums, geometry.Size{Width: width, Height: height})
}
func (w *desktopTestWindow) SetHitTest(f func(geometry.Point) platform.WindowHit) error {
	if w.hitError != nil {
		return w.hitError
	}
	w.hitTest = f
	return nil
}
func (w *desktopTestWindow) BeginMove() error {
	w.moveRequests++
	if w.onMove != nil {
		w.onMove()
	}
	return w.commandError
}
func (w *desktopTestWindow) BeginResize(edge platform.WindowEdge) error {
	w.resizeRequests = append(w.resizeRequests, edge)
	if w.onMove != nil {
		w.onMove()
	}
	return w.commandError
}

var _ platform.WindowManagement = (*desktopTestWindow)(nil)

func (w *desktopTestWindow) SetPosition(reference platform.Window, position geometry.Point) error {
	w.windowReference, w.windowPosition = reference, position
	return w.commandError
}

func (w *desktopTestWindow) Position(reference platform.Window) (geometry.Point, error) {
	w.windowReference = reference
	return w.windowPosition, w.queryError
}

func (*desktopTestWindow) WorkAreaAt(geometry.Point) (geometry.Rectangle, error) {
	return geometry.Rectangle{}, platform.ErrUnsupported
}

func TestWindowPositionDelegation(t *testing.T) {
	native, reference := &desktopTestWindow{}, &desktopTestWindow{}
	w, ref := testWindowWithSurface(&window{surfaceBase: surfaceBase{platformWindow: native}}), testWindowWithSurface(&window{surfaceBase: surfaceBase{platformWindow: reference}})
	p := geometry.Point{X: -20, Y: 40}
	for _, relativeTo := range []Window{nil, ref, w} {
		if err := w.SetPosition(relativeTo, p); err != nil {
			t.Fatal(err)
		}
		var want platform.Window
		if relativeTo != nil {
			want = relativeTo.PlatformWindow()
		}
		if native.windowReference != want || native.windowPosition != p {
			t.Fatal("GUI changed reference or coordinates")
		}
	}
	failure := errors.New("native positioning failed")
	native.commandError = failure
	if err := w.SetPosition(nil, p); err != failure {
		t.Fatalf("lost native error: %v", err)
	}
	// Destroy callbacks run before releasing the native window; no use is valid
	// once destruction starts, even while the native handle is still present.
	ref.destroyed = true
	if err := w.SetPosition(ref, p); !errors.Is(err, platform.ErrUnavailable) {
		t.Fatalf("accepted destroyed reference: %v", err)
	}
	if err := w.SetPosition(testWindowWithSurface(&window{}), p); !errors.Is(err, platform.ErrUnavailable) {
		t.Fatalf("nil reference handle became work-area positioning: %v", err)
	}
	w.destroyed = true
	if err := w.SetPosition(nil, p); !errors.Is(err, platform.ErrUnavailable) {
		t.Fatal(err)
	}
	if _, err := w.WorkAreaAt(p); !errors.Is(err, platform.ErrUnavailable) {
		t.Fatal(err)
	}
	w = testWindowWithSurface(&window{surfaceBase: surfaceBase{platformWindow: &chromeTestWindow{}}})
	if err := w.SetPosition(nil, p); !errors.Is(err, platform.ErrUnsupported) {
		t.Fatal(err)
	}
	if _, err := w.WorkAreaAt(p); !errors.Is(err, platform.ErrUnsupported) {
		t.Fatal(err)
	}
}

func TestWindowObservedPosition(t *testing.T) {
	native := &desktopTestWindow{windowPosition: geometry.Point{X: -6, Y: -28}}
	w := testWindowWithSurface(&window{surfaceBase: surfaceBase{platformWindow: native}})
	ref := testWindowWithSurface(&window{surfaceBase: surfaceBase{platformWindow: &desktopTestWindow{}}})
	for _, relativeTo := range []Window{nil, ref, w} {
		got, err := w.Position(relativeTo)
		if err != nil || got != native.windowPosition {
			t.Fatalf("observation changed: %v, %v", got, err)
		}
		var want platform.Window
		if relativeTo != nil {
			want = relativeTo.PlatformWindow()
		}
		if native.windowReference != want {
			t.Fatal("reference changed")
		}
	}
	// Observations change without a GUI SetPosition call.
	native.windowPosition = geometry.Point{X: 500, Y: 200}
	if got, err := w.Position(nil); err != nil || got != native.windowPosition {
		t.Fatal("returned a cached request", got, err)
	}
	for _, err := range []error{platform.ErrUnavailable, platform.ErrUnsupported, errors.New("native query failed")} {
		native.queryError = err
		if _, got := w.Position(nil); got != err {
			t.Fatal("native error changed", got)
		}
	}
	native.queryError = nil
	ref.destroyed = true // native object still present during destroy callbacks
	var nilRef *window
	for _, reference := range []Window{ref, testWindowWithSurface(&window{}), nilRef} {
		if _, err := w.Position(reference); !errors.Is(err, platform.ErrUnavailable) {
			t.Fatal("accepted unavailable reference", err)
		}
	}
	w.destroyed = true
	if _, err := w.Position(nil); !errors.Is(err, platform.ErrUnavailable) {
		t.Fatal("accepted destroyed target", err)
	}
	w = testWindowWithSurface(&window{surfaceBase: surfaceBase{platformWindow: &chromeTestWindow{}}})
	if _, err := w.Position(nil); !errors.Is(err, platform.ErrUnsupported) {
		t.Fatal("accepted non-desktop host", err)
	}
}

func TestWindowWorkAreaDelegation(t *testing.T) {
	native := &placementWindow{area: geometry.Rect(-80, -40, 1000, 700)}
	w := testWindowWithSurface(&window{surfaceBase: surfaceBase{platformWindow: native}})
	p := geometry.Point{X: 200, Y: -10}
	area, err := w.WorkAreaAt(p)
	if err != nil || area != native.area || len(native.points) != 1 || native.points[0] != p {
		t.Fatalf("query changed: %v %v %v", area, err, native.points)
	}
	native.err = errors.New("observation failed")
	if _, err := w.WorkAreaAt(p); err != native.err {
		t.Fatalf("lost native error: %v", err)
	}
}

func TestDesktopRequestsDoNotPredictState(t *testing.T) {
	native := &desktopTestWindow{state: WindowStateNormal}
	win := testWindowWithSurface(&window{surfaceBase: surfaceBase{platformWindow: native}})
	defer win.Destroy()
	var changes []WindowState
	win.ConnectState(func(s WindowState) { changes = append(changes, s) })
	targets := []WindowState{WindowStateMinimized, WindowStateHidden, WindowStateMaximized, WindowStateFullscreen, WindowStateNormal}
	for _, state := range targets {
		win.RequestState(state)
		if win.State() != WindowStateNormal {
			t.Fatal("request predicted observation")
		}
	}
	if !reflect.DeepEqual(native.requests, targets) || len(changes) != 0 {
		t.Fatal("request manufactured state event")
	}
	for _, err := range []error{platform.ErrUnsupported, platform.ErrUnavailable, errors.New("native failure")} {
		native.commandError = err
		win.RequestState(WindowStateMaximized)
		if win.State() != WindowStateNormal || len(changes) != 0 {
			t.Fatal("failed request changed observation")
		}
	}
	native.state = WindowStateMaximized
	_ = win.DispatchEvent(events.StateEvent{State: native.state})
	if !reflect.DeepEqual(changes, []WindowState{WindowStateMaximized}) {
		t.Fatal("lost actual state")
	}
	win.Destroy()
	count := len(native.requests)
	win.RequestState(WindowStateNormal)
	if len(native.requests) != count || win.State() != WindowStateUnknown {
		t.Fatal("dead window request")
	}
}

type appearanceTestWindow struct {
	chromeTestWindow
	apply func(platform.WindowAppearanceMode) error
}

func (w *appearanceTestWindow) SetAppearance(mode platform.WindowAppearanceMode) error {
	return w.apply(mode)
}

func TestWindowAppearanceRequest(t *testing.T) {
	native := &appearanceTestWindow{}
	w := testWindowWithSurface(&window{surfaceBase: surfaceBase{platformWindow: native}})
	var requests []platform.WindowAppearanceMode
	failure := errors.New("native appearance failed")
	native.apply = func(mode platform.WindowAppearanceMode) error {
		requests = append(requests, mode)
		return failure
	}
	if err := w.SetAppearance(WindowAppearanceDark); !errors.Is(err, failure) {
		t.Fatalf("窗口外观设置应传递原生错误: %v", err)
	}
	if err := w.SetAppearance(WindowAppearanceMode(255)); err == nil || len(requests) != 1 || requests[0] != platform.WindowAppearanceDark {
		t.Fatalf("原生窗口收到错误的外观请求: %v, %v", requests, err)
	}
	unsupported := &window{surfaceBase: surfaceBase{platformWindow: &chromeTestWindow{}}}
	if err := unsupported.SetAppearance(WindowAppearanceLight); !errors.Is(err, ErrWindowAppearanceUnsupported) {
		t.Fatalf("基础宿主应报告不支持: %v", err)
	}
	native.apply = func(mode platform.WindowAppearanceMode) error {
		w.Destroy()
		return nil
	}
	if err := w.SetAppearance(WindowAppearanceSystem); !errors.Is(err, platform.ErrUnavailable) {
		t.Fatalf("原生调用期间销毁的窗口应报告不可用: %v", err)
	}
}

func TestNonDesktopWindowNeedsNoDesktopImplementation(t *testing.T) {
	native := &chromeTestWindow{}
	win := testWindowWithSurface(&window{surfaceBase: surfaceBase{platformWindow: native}})
	defer win.Destroy()
	if win.State() != WindowStateUnknown || win.Chrome() == nil {
		t.Fatal("invalid non-desktop contract")
	}
	var info ChromeInfo
	win.Chrome().ConnectInfo(func(v ChromeInfo) { info = v })
	if info.Enabled {
		t.Fatal("invented integration")
	}
	win.RequestState(WindowStateNormal)
	win.SetMinSize(geometry.Size{Width: 100, Height: 50})
	// 基础宿主不因恰好存在个别旧方法而被视为可管理窗口。
	if _, ok := any(native).(platform.WindowManagement); ok {
		t.Fatal("基础宿主意外具有窗口管理能力")
	}
	for _, err := range []error{win.Show(), win.SetTitle("unsupported"), win.RequestClose()} {
		if !errors.Is(err, platform.ErrUnsupported) {
			t.Fatalf("主动管理应明确返回不支持：%v", err)
		}
	}
	win.Destroy()
	if !native.destroyed {
		t.Fatal("基础宿主仍应由 GUI 释放")
	}
	if err := win.Show(); !errors.Is(err, platform.ErrUnavailable) {
		t.Fatalf("已释放宿主应返回不可用：%v", err)
	}
}

// 根的期望尺寸及 Widget.MinSize 都不能隐式变成原生窗口限制。
func TestWindowContentDoesNotDeclareMinimum(t *testing.T) {
	for _, widgetMinimum := range []bool{false, true} {
		t.Run(fmt.Sprintf("widgetMinimum=%t", widgetMinimum), func(t *testing.T) {
			native := &desktopTestWindow{state: WindowStateNormal}
			w := testWindowWithSurface(&window{surfaceBase: surfaceBase{platformWindow: native}})
			t.Cleanup(w.Destroy)
			w.width, w.height = 400, 300
			var content Widget = &countingMeasureWidget{size: geometry.Size{Width: 1600, Height: 900}}
			if widgetMinimum {
				content = newTestWidget()
				content.SetMinSize(geometry.Size{Width: 1600, Height: 900})
			}
			w.SetWidget(content)
			w.paint()
			w.RequestLayout()
			w.paint()
			if len(native.minimums) != 0 {
				t.Fatalf("内容测量不应设置原生最小尺寸：%v", native.minimums)
			}
			want := geometry.Rect(0, 0, 400, 300)
			if content.Rect() != want || w.Snapshot().Widget.Bounds != want {
				t.Fatalf("根布局及快照应服从客户区：rect=%v snapshot=%v", content.Rect(), w.Snapshot().Widget.Bounds)
			}
		})
	}
}

// 首次绘制前清除限制，也不能回落到内容测量；后续更新仍直接转发。
func TestWindowMinimumUpdatesAndClears(t *testing.T) {
	native := &desktopTestWindow{state: WindowStateNormal}
	w := testWindowWithSurface(&window{surfaceBase: surfaceBase{platformWindow: native}})
	t.Cleanup(w.Destroy)
	w.width, w.height = 400, 300
	w.SetWidget(&countingMeasureWidget{size: geometry.Size{Width: 1600, Height: 900}})
	minimum := geometry.Size{Width: 200, Height: 100}
	w.SetMinSize(minimum)
	w.SetMinSize(geometry.Size{})
	w.paint()
	want := []geometry.Size{minimum, {}}
	if !reflect.DeepEqual(native.minimums, want) {
		t.Fatalf("首次绘制恢复了已清除的限制：%v，期望 %v", native.minimums, want)
	}
	for _, size := range []geometry.Size{{Width: 240}, {Height: 120}, {}} {
		w.SetMinSize(size)
		want = append(want, size)
		w.SetWidget(&countingMeasureWidget{size: geometry.Size{Width: 2000, Height: 1200}})
		w.paint()
		if !reflect.DeepEqual(native.minimums, want) {
			t.Fatalf("内容变化覆盖了显式限制：%v，期望 %v", native.minimums, want)
		}
	}
	w.Destroy()
	w.SetMinSize(minimum)
	if !reflect.DeepEqual(native.minimums, want) {
		t.Fatal("销毁后仍提交了最小尺寸")
	}
}

func TestContentMeasurementOnlyParticipatesInLayout(t *testing.T) {
	size := geometry.Size{Width: 120, Height: 40}
	child := &countingMeasureWidget{size: size}
	win := testWindowWithSurface(&window{surfaceBase: surfaceBase{platformWindow: &chromeTestWindow{}, root: child}})
	win.SetMinSize(size)
	if child.measures != 0 {
		t.Fatal("non-desktop host measured desktop minimum")
	}
	if got := measureWidget(child, layout.Unbounded()).Size; got != size {
		t.Fatal("widget minimum lost")
	}
	win.Destroy()
	native := &desktopTestWindow{}
	child = &countingMeasureWidget{size: size}
	win = testWindowWithSurface(&window{surfaceBase: surfaceBase{platformWindow: native, root: child}})
	win.SetMinSize(size)
	if child.measures != 0 || !reflect.DeepEqual(native.minimums, []geometry.Size{size}) {
		t.Fatal("显式窗口限制不应测量内容")
	}
	if got := measureWidget(child, layout.Unbounded()).Size; got != size {
		t.Fatal("控件测量语义改变")
	}
	win.Destroy()
}

type transparentFrame struct{ image image.Image }

func (*transparentFrame) Transparent() bool            { return true }
func (f *transparentFrame) Draw(img image.Image) error { f.image = img; return nil }

// 根布局、滚动条和 Snapshot 铺满完整客户区；缩放热区只影响输入。
func TestIntegratedContentLayoutFillsResizeEdges(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 2} {
		t.Run(fmt.Sprintf("%gx", scale), func(t *testing.T) {
			w, native := chromeFixture(t, false, false)
			w.clientChrome = true
			w.pixelWidth, w.pixelHeight = w.width*scale, w.height*scale
			w.Chrome().ConnectQueryRegion(w.chrome.queryFrameRegion)
			content := newTestWidget()
			content.SetMinSize(geometry.Size{Width: 1000, Height: 1000})
			scroll := NewScrollView()
			scroll.SetChild(content)
			w.SetWidget(scroll)
			for _, state := range []WindowState{WindowStateNormal, WindowStateMaximized, WindowStateFullscreen, WindowStateNormal} {
				native.state = state
				_ = w.DispatchEvent(events.StateEvent{State: state})
				w.paint()
				want := geometry.Rect(0, 0, w.width, w.height)
				if scroll.Rect() != want || w.Snapshot().Widget.Bounds != want {
					t.Fatalf("state=%v: root/snapshot=%v/%v, want %v", state, scroll.Rect(), w.Snapshot().Widget.Bounds, want)
				}
				for _, bar := range []*ScrollBar{scroll.vbar, scroll.hbar} {
					r := bar.windowRect()
					if !bar.Visible() || r.Intersect(want) != r || hitTest(scroll, r.Center()) != bar {
						t.Fatalf("state=%v: scrollbar painted/hit outside content: %v", state, r)
					}
					if bar == scroll.vbar && (r.Width != 8 || r.X+r.Width != want.X+want.Width) ||
						bar == scroll.hbar && (r.Height != 8 || r.Y+r.Height != want.Y+want.Height) {
						t.Fatalf("scrollbar is not full-width and flush with content: %v", r)
					}
				}
				if state == WindowStateNormal {
					for _, p := range []geometry.Point{{X: 2, Y: 100}, {X: w.width - 2, Y: 100}, {X: 100, Y: 2}, {X: 100, Y: w.height - 2}} {
						if hitTest(scroll, p) == nil || w.chrome.queryRegion(p) < ChromeRegionTop {
							t.Fatalf("resize edge lost full content or chrome hit: %v", p)
						}
					}
				}
			}
			// 普通原生 Integrated、Native 和 None 都不因相同样式或透明能力而内缩。
			w.clientChrome = false
			w.RequestLayout()
			w.paint()
			if scroll.Rect() != geometry.Rect(0, 0, w.width, w.height) {
				t.Fatal("GUI resize inset leaked to native/None hosts")
			}
		})
	}
}

func TestIntegratedMinimumOnlyUsesExplicitCalls(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		w, native := chromeFixture(t, false, false)
		w.clientChrome = true
		native.minimums = nil
		content := newTestWidget()
		content.SetMinSize(geometry.Size{Width: 120, Height: 60})
		w.SetWidget(content)
		if explicit {
			w.SetMinSize(geometry.Size{Width: 200, Height: 100})
		}
		w.paint()
		var want []geometry.Size
		if explicit {
			want = []geometry.Size{{Width: 200, Height: 100}}
		}
		if !reflect.DeepEqual(native.minimums, want) {
			t.Fatalf("explicit=%v: minimums=%v, want %v", explicit, native.minimums, want)
		}
		// 分数缩放和原生状态变化均不能添加或覆盖窗口限制。
		w.pixelWidth = w.width * 1.25
		for _, state := range []WindowState{WindowStateNormal, WindowStateMaximized, WindowStateFullscreen, WindowStateNormal} {
			native.state = state
			_ = w.DispatchEvent(events.StateEvent{State: state})
			w.RequestLayout()
			w.paint()
			if !reflect.DeepEqual(native.minimums, want) {
				t.Fatalf("explicit=%t state=%v: 最小尺寸被状态或缩放覆盖：%v", explicit, state, native.minimums)
			}
		}
	}
}

// 在滑块中段采样避开圆角 AA；默认轨道与滑块都为8 DIP，没有两侧留白。
// 逐物理像素验证滑块及覆盖在最外沿的1 DIP窗口边框。
func TestIntegratedScrollbarPixelsKeepFullWidth(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		t.Run(fmt.Sprintf("%gx", scale), func(t *testing.T) {
			useTestApplication(t, &application{style: style.Sheet(
				style.Name("window").BackgroundColor(color.White),
				style.Name("scroll-view").Part("trough").BackgroundColor(color.RGBA{R: 230, G: 230, B: 230, A: 255}).Radius(0),
				style.Name("scroll-view").Part("thumb").BackgroundColor(color.RGBA{R: 40, G: 100, B: 200, A: 255}).Radius(4),
			)})
			w, _ := chromeFixture(t, false, false)
			w.clientChrome, w.transparent = true, true
			w.pixelWidth, w.pixelHeight = w.width*scale, w.height*scale
			output := &transparentFrame{}
			p, err := software.NewPainter(output)
			if err != nil {
				t.Fatal(err)
			}
			w.painter = p
			child := newTestWidget()
			child.SetMinSize(geometry.Size{Width: 1000, Height: 1000})
			scroll := NewScrollView()
			scroll.SetChild(child)
			w.SetWidget(scroll)
			w.paint()
			want := color.RGBA{40, 100, 200, 255}
			for _, bar := range []*ScrollBar{scroll.vbar, scroll.hbar} {
				thumb := bar.thumbRect().Translate(bar.windowRect().Pos)
				start, end := int(thumb.X*scale), int((thumb.X+thumb.Width)*scale)
				fixed := int(thumb.Center().Y * scale)
				if bar == scroll.hbar {
					start, end = int(thumb.Y*scale), int((thumb.Y+thumb.Height)*scale)
					fixed = int(thumb.Center().X * scale)
				}
				if end-start != int(8*scale) {
					t.Fatalf("thumb pixel width=%d", end-start)
				}
				for n := start; n < end; n++ {
					x, y := n, fixed
					if bar == scroll.hbar {
						x, y = fixed, n
					}
					got := color.RGBAModel.Convert(output.image.At(x, y)).(color.RGBA)
					expected := want
					if n >= end-int(scale) {
						expected = color.RGBA{165, 165, 165, 255}
					}
					if got != expected {
						t.Fatalf("bar=%v pixel=(%d,%d): %v, want %v", bar.Orientation(), x, y, got, expected)
					}
				}
				outer := bar.windowRect()
				for _, band := range []struct {
					inset float32
					want  color.RGBA
				}{{2, want}, {1, color.RGBA{165, 165, 165, 255}}} {
					x, y := int((outer.X+outer.Width-band.inset)*scale), fixed
					if bar == scroll.hbar {
						x, y = fixed, int((outer.Y+outer.Height-band.inset)*scale)
					}
					if got := color.RGBAModel.Convert(output.image.At(x, y)).(color.RGBA); got != band.want {
						t.Fatalf("轨道／窗口边框像素(%d,%d)=%v，预期%v", x, y, got, band.want)
					}
				}
			}
		})
	}
}

func TestWindowFrameErasureKeepsFullContentLayout(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		w, native := chromeFixture(t, false, false)
		w.clientChrome, w.transparent = true, true
		w.pixelWidth, w.pixelHeight = w.width*scale, w.height*scale
		output := &transparentFrame{}
		p, err := software.NewPainter(output)
		if err != nil {
			t.Fatal(err)
		}
		w.painter = p
		content := newPainterTestWidget(func(p Painter) {
			// 任意显式裁剪和变换都不能覆盖宿主最终的圆角擦除。
			p.SetClipRect(geometry.Rect(-100, -100, 10000, 10000))
			p.Save()
			p.SetTransform(geometry.Translate(-20, -20))
			p.FillRect(geometry.Rect(0, 0, 10000, 10000), graphics.RGB(40, 100, 200))
			p.Restore()
		})
		w.SetWidget(content)
		w.paint()
		edge := w.resizeBorderWidth()
		bounds := geometry.Rect(0, 0, w.width, w.height)
		if content.Rect() != bounds || content.base().windowRect() != bounds {
			t.Fatalf("content layout differs from full client: %v", content.Rect())
		}
		if hitTest(content, geometry.Point{X: 2, Y: 100}) != content || hitTest(content, geometry.Point{X: 20, Y: 100}) != content {
			t.Fatal("Widget hit bounds differ from full allocation")
		}
		if edge < 5 || math.Abs(float64(edge*scale)-math.Round(float64(edge*scale))) > 1e-5 {
			t.Fatalf("unsafe pixel alignment: %v at %v", edge, scale)
		}
		pixel := func(x, y int) color.RGBA {
			return color.RGBAModel.Convert(output.image.At(x, y)).(color.RGBA)
		}
		if got := pixel(0, 0); got.A != 0 {
			t.Fatalf("corner not transparent: %v", got)
		}
		if got := pixel(int(2*scale), int(100*scale)); got != (color.RGBA{40, 100, 200, 255}) {
			t.Fatalf("Widget background did not fill frame at %vx: %v", scale, got)
		}
		if got := pixel(int(20*scale), int(100*scale)); got != (color.RGBA{40, 100, 200, 255}) {
			t.Fatalf("content missing: %v", got)
		}
		if got := pixel(0, int(100*scale)); got == (color.RGBA{255, 255, 255, 255}) || got.A == 0 {
			t.Fatalf("border inherited content clip: %v", got)
		}
		for _, state := range []WindowState{WindowStateMaximized, WindowStateFullscreen, WindowStateNormal} {
			native.state = state
			_ = w.DispatchEvent(events.StateEvent{State: state})
			w.paint()
			edge = w.resizeBorderWidth()
			want := geometry.Rect(0, 0, w.width, w.height)
			if content.Rect() != want {
				t.Fatalf("state=%v: content=%v, want %v", state, content.Rect(), want)
			}
			if state == WindowStateNormal {
				if pixel(0, 0).A != 0 || edge == 0 {
					t.Fatal("normal frame not restored")
				}
			} else if pixel(0, 0) != (color.RGBA{40, 100, 200, 255}) || edge != 0 {
				t.Fatal("maximized/fullscreen retained corner erasure")
			}
		}
		w.clientChrome = false
		w.RequestLayout()
		w.paint()
		if pixel(0, 0) != (color.RGBA{40, 100, 200, 255}) {
			t.Fatal("frame leaked to native/None")
		}
	}
}

type cornerPathPainter struct {
	Painter
	scale     float32
	transform geometry.Transform
	paths     []graphics.Path
	positions []geometry.Transform
}

func (p *cornerPathPainter) PixelScale() float32               { return p.scale }
func (p *cornerPathPainter) SetTransform(t geometry.Transform) { p.transform = t }
func (p *cornerPathPainter) ClearPath(path graphics.Path) {
	p.paths = append(p.paths, path)
	p.positions = append(p.positions, p.transform)
}

// 闭合直边必须处于表面之外；与窗口边缘重合会在圆弧切点形成零宽尖端。
// 直接检查生产路径几何，包含四角反射、非零起点、缩放和小窗口半径钳制。
func TestRoundCornerClosuresStayOutsideSurface(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, rect := range []geometry.Rectangle{geometry.Rect(0, 0, 128, 96), geometry.Rect(7, 11, 8, 6)} {
			p := &cornerPathPainter{scale: scale}
			clearRoundCorners(p, rect, 12)
			if len(p.paths) != 4 || p.transform != geometry.Identity() {
				t.Fatal("未擦除完整四角或未恢复单位变换")
			}
			for i, path := range p.paths {
				var first, prev geometry.Point
				arcs := 0
				path.Range(func(op graphics.PathOperation, args []float32) bool {
					next := geometry.Point{X: args[len(args)-2], Y: args[len(args)-1]}
					switch op {
					case graphics.PathMoveTo:
						first = next
					case graphics.PathArcTo:
						arcs++
						want := min(float32(12), min(rect.Width, rect.Height)/2)
						if args[0] != want || args[1] != want || prev != (geometry.Point{X: want}) || next != (geometry.Point{Y: want}) {
							t.Fatal("圆弧半径或相切点发生移动")
						}
					case graphics.PathClose:
						next = first
					}
					if op == graphics.PathLineTo || op == graphics.PathClose {
						mid := p.positions[i].TransformPoint(geometry.Point{X: (prev.X + next.X) / 2, Y: (prev.Y + next.Y) / 2})
						if mid.X >= rect.X && mid.X <= rect.X+rect.Width && mid.Y >= rect.Y && mid.Y <= rect.Y+rect.Height {
							t.Errorf("scale=%g corner=%d: 闭合边进入表面或与其边缘重合: %v", scale, i, mid)
						}
					}
					prev = next
					return op == graphics.PathClose
				})
				if arcs != 1 {
					t.Fatalf("每角应有一段圆弧，得到 %d", arcs)
				}
			}
		}
	}
}

func TestFrameStructuralClipIncludesChildrenAndDecorations(t *testing.T) {
	backend := &recordingPainterBackend{}
	root := rootBase{width: 100, height: 80, pixelWidth: 100, pixelHeight: 80, painter: backend, layoutDirty: true}
	full := geometry.Rect(0, 0, 100, 80)
	draw := func(p Painter) {
		p.SetClipRect(full)
		p.FillRect(full, graphics.RGB(255, 0, 0))
	}
	parent := &painterTestContainer{}
	child := newPainterTestWidget(draw)
	parent.AddChild(child)
	root.layoutFrame(parent)
	child.Arrange(full)
	decoration := newPainterTestWidget(draw)
	decoration.Arrange(full)
	root.drawDecoratedFrame(parent, style.Style{}, style.Style{}, 5, decoration)
	if len(backend.fills) != 2 {
		t.Fatalf("fills: %v", backend.fills)
	}
	for _, fill := range backend.fills {
		if fill.clip != geometry.Rect(5, 5, 90, 70) {
			t.Fatalf("escaped structural clip: %v", fill.clip)
		}
	}
	if backend.clip != (geometry.Rectangle{}) || backend.transform != geometry.Identity() {
		t.Fatal("frame state not restored")
	}
	// An empty safe area suppresses drawing, never disables clipping and leaks.
	backend.fills = nil
	root.drawDecoratedFrame(parent, style.Style{}, style.Style{}, 60, decoration)
	if len(backend.fills) != 0 {
		t.Fatal("empty safe area drew content")
	}
}

func (p *testGraphicsPainter) ClearPath(path graphics.Path) {}

// AfterPaint 在子树及装饰之后执行；每个回调的 Clip/Transform/Save 栈独立。
func TestAfterPaintOrderIsolationAndErasure(t *testing.T) {
	output := &transparentFrame{}
	backend, err := software.NewPainter(output)
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Destroy()
	b := rootBase{width: 32, height: 24, pixelWidth: 64, pixelHeight: 48, transparent: true, painter: backend}
	content := newPainterTestWidget(func(p Painter) { p.FillRect(geometry.Rect(0, 0, 32, 24), graphics.RGB(30, 80, 160)) })
	content.Arrange(geometry.Rect(0, 0, 32, 24))
	calls := 0
	first := b.ConnectAfterPaint(func(p Painter, bounds geometry.Rectangle) {
		if bounds != geometry.Rect(0, 0, 32, 24) || p.PixelScale() != 2 {
			t.Fatalf("bounds=%v scale=%v", bounds, p.PixelScale())
		}
		calls++
		p.SetClipRect(geometry.Rect(0, 0, 2, 2))
		p.SetTransform(geometry.Translate(2, 2))
		p.Save()
		p.Restore()
	})
	second := b.ConnectAfterPaint(func(p Painter, _ geometry.Rectangle) {
		calls++
		p.Save()
		p.ClearPath(graphics.MoveTo(4, 4).LineTo(12, 4).LineTo(12, 12).LineTo(4, 12).Close())
		p.FillRect(geometry.Rect(16, 4, 4, 4), graphics.RGB(200, 30, 20))
		p.Restore()
	})
	b.drawFrame(content, style.Style{})
	assert := func(x, y int, want color.RGBA) {
		t.Helper()
		if got := color.RGBAModel.Convert(output.image.At(x, y)).(color.RGBA); got != want {
			t.Fatalf("(%d,%d)=%v want %v", x, y, got, want)
		}
	}
	assert(16, 16, color.RGBA{})
	assert(36, 12, color.RGBA{R: 200, G: 30, B: 20, A: 255})
	assert(4, 4, color.RGBA{R: 30, G: 80, B: 160, A: 255})
	if calls != 2 {
		t.Fatal("回调没有按连接顺序执行")
	}
	first.Block()
	second.Disconnect()
	b.drawFrame(content, style.Style{})
	assert(16, 16, color.RGBA{R: 30, G: 80, B: 160, A: 255})
	if calls != 2 {
		t.Fatal("Block/Disconnect 未生效")
	}
	first.Unblock()
	if _, err := b.renderWidgetImage(content, 1); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatal("RenderWidget 误触发宿主 AfterPaint")
	}
	b.destroyFrames()
	b.drawFrame(content, style.Style{})
	if calls != 2 {
		t.Fatal("销毁后仍执行回调")
	}
}

func TestAfterPaintRejectsUnbalancedSaveAndRestoresState(t *testing.T) {
	backend := new(recordingPainterBackend)
	b := rootBase{width: 20, height: 20, pixelWidth: 20, pixelHeight: 20, painter: backend}
	b.ConnectAfterPaint(func(p Painter, _ geometry.Rectangle) {
		p.SetClipRect(geometry.Rect(2, 2, 3, 3))
		p.SetTransform(geometry.Translate(3, 4))
		p.Save()
	})
	defer func() {
		if r := recover(); r == nil {
			t.Error("未配对 Save 没有报错")
		}
		if backend.transform != geometry.Identity() || backend.clip != (geometry.Rectangle{}) {
			t.Error("回调异常污染状态")
		}
	}()
	b.drawFrame(nil, style.Style{})
}

// 绘制铺满后仍由宿主接管缩放，不因覆盖范围内的 Button 抢占手势或焦点。
func TestIntegratedResizeEdgesConsumeWidgetPress(t *testing.T) {
	w, native := chromeFixture(t, false, false)
	w.clientChrome = true
	w.Chrome().ConnectQueryRegion(w.chrome.queryFrameRegion)
	button := NewButton()
	clicks := 0
	button.ConnectClicked(func() { clicks++ })
	w.SetWidget(button)
	w.paint()
	before := w.FocusedWidget()
	for _, p := range []geometry.Point{{X: 2, Y: 100}, {X: w.width - 2, Y: 100}, {X: 100, Y: 2}, {X: 100, Y: w.height - 2}, {X: 2, Y: 2}, {X: w.width - 2, Y: w.height - 2}} {
		clickAt(w, p)
		if clicks != 0 || button.State().Has(style.Pressed) || w.FocusedWidget() != before {
			t.Fatal("缩放按下泄漏到控件交互或焦点")
		}
	}
	if len(native.resizeRequests) != 6 {
		t.Fatalf("resize=%v", native.resizeRequests)
	}
	w.Chrome().ConnectQueryRegion(func(_ geometry.Point, result *ChromeRegion) { *result = ChromeRegionClient })
	clickAt(w, geometry.Point{X: 2, Y: 100})
	if clicks != 1 || w.FocusedWidget() != button {
		t.Fatal("显式 Client 未恢复普通控件输入")
	}
}

// 模拟原生回调重入 Begin/End，确保宿主终止立即停止帧，资源等帧退出后释放。
type lifecyclePainter struct {
	recordingPainterBackend
	calls   []string
	active  bool
	onBegin func()
}

func (p *lifecyclePainter) Begin(float32, float32, float32) {
	p.active = true
	p.calls = append(p.calls, "begin")
	if p.onBegin != nil {
		p.onBegin()
	}
}
func (p *lifecyclePainter) End() { p.calls = append(p.calls, "end"); p.active = false }
func (p *lifecyclePainter) Destroy() {
	if p.active {
		panic("Painter destroyed between Begin and End")
	}
	p.calls = append(p.calls, "destroy")
}

func TestWindowNativeTermination(t *testing.T) {
	for _, inFrame := range []bool{false, true} {
		t.Run(fmt.Sprint(inFrame), func(t *testing.T) {
			loop := &quitCountLoop{}
			app := &application{loop: loop, quitOnLastWindowClosed: true}
			native := &chromeTestWindow{}
			backend := &lifecyclePainter{}
			w := testWindowWithSurface(&window{surfaceBase: surfaceBase{platformWindow: native, rootBase: rootBase{app: app, width: 40, height: 30, pixelWidth: 40, pixelHeight: 30, painter: backend}}})
			app.windows = []*window{w}
			root := newTestWidget()
			w.SetWidget(root)
			closeRequests, destroys := 0, 0
			w.ConnectCloseRequest(func(close *bool) { closeRequests++; *close = false })
			w.ConnectDestroy(func() { destroys++; w.Destroy() })
			w.DispatchEvent(events.CloseEvent{})
			if closeRequests != 1 || w.destroyed {
				t.Fatal("关闭请求不能绕过否决")
			}
			terminate := func() {
				w.DispatchEvent(events.DestroyEvent{})
				if !w.frameDestroyed {
					t.Fatal("终止没有停止后续帧")
				}
				if inFrame && native.destroyed {
					t.Fatal("资源在活动帧内提前释放")
				}
			}
			if inFrame {
				backend.onBegin = terminate
				w.paint()
			} else {
				terminate()
			}
			w.DispatchEvent(events.DestroyEvent{})
			w.DispatchEvent(events.PaintEvent{})
			w.Destroy()
			if destroys != 1 || closeRequests != 1 || !root.Destroyed() || !native.destroyed || len(app.Windows()) != 0 || loop.quits != 1 {
				t.Fatalf("destroy=%d close=%d root=%v native=%v windows=%d quits=%d", destroys, closeRequests, root.Destroyed(), native.destroyed, len(app.Windows()), loop.quits)
			}
			want := []string{"destroy"}
			if inFrame {
				want = []string{"begin", "end", "destroy"}
			}
			if !reflect.DeepEqual(backend.calls, want) {
				t.Fatalf("calls=%v want=%v", backend.calls, want)
			}
		})
	}
}
