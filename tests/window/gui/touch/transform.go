package main

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/gui/diagnostics"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/theme/modern"
	"github.com/golang-gui/goui/ui"
)

// -transform 显示蓝色不对称图形和红色定位点。双指平移、捏合和旋转应同时生效；
// 整个页面通过 ContentBox 退让，状态、画布与 Reset 共用建议摆放区域。
// 增减手指不跳变，切换应用取消且不回滚已应用的图形。普通鼠标仍可操作 Reset。
// -auto 使用正常分发的采样包断言两指合成变换；-native 使用系统触摸注入（Windows）。
// 顺时针90度放大两倍，再逆时针90度缩小恢复；两次都等待下一帧，
// 用RenderWidget采样红点的独立预期位置并保存PNG。30秒上限。
// 手工：初始红点在中心左上；顺时针转90度后应在右上，反向旋转应跟随。
// 报告目录 transform.json 含实际后端、控件边界、手势值和生命周期计数。
// 副作用：自己的窗口、报告和 PixelSnap 选择文件；原生注入只面向本窗口。
// 首页的像素对齐按钮保存下次进程启动的策略；关闭或创建 stop 正常退出。
var nativeTransformInput func(gui.Surface, geometry.Rectangle, int) error
var verifyNativeTransform func()
var verifyTransformOnce sync.Once

type transformScenario struct {
	capture                                                   *diagnostics.Capture
	ownsCapture                                               bool
	timer                                                     *gui.Timer
	shutdown                                                  signal.Handle
	observed                                                  gui.Widget
	inputObserver                                             *transformObserver
	onComplete                                                func()
	stopped, finished                                         bool
	backend                                                   string
	pixelSnap                                                 *pixelSnapPreference
	host                                                      gui.Surface
	app                                                       gui.Application
	status                                                    *gui.Label
	viewValue                                                 ui.State[string]
	area                                                      gui.Widget
	dir                                                       string
	info                                                      gui.TransformInfo
	begins, updates, ends, cancels, downs, ups, frames, stage int
	auto, native                                              bool
	deadline                                                  time.Time
	baseline, current                                         geometry.Transform
	scale, angle, pixelScale                                  float32
	pixelChecks, lastUpdates                                  int
}

func runTransformScenario(dir string, auto, native bool, preference *pixelSnapPreference) {
	a := newTransformScenario(dir, auto, native, preference)
	if native {
		require(nativeTransformInput != nil, "此目标没有原生触摸注入器")
	}
	if viewMode == "ui" {
		must(ui.Run("org.golanggui.Touch", func(app ui.App) ui.RootView {
			content := a.uiContent()
			after := func(gui.Painter, geometry.Rectangle) {
				a.frames++
				if a.host == nil {
					a.start(gui.App, app.FindSurface("main"))
				}
			}
			root := ui.Root().StyleSheet(modern.Sheet(modern.Options{}))
			if mobile() {
				return root.Surface(ui.Surface("main").Content(content).OnAfterPaint(after))
			}
			return root.Windows(ui.Window("main").Title("GOUI Transform | PixelSnap "+pixelSnapPolicy()).Size(640, 560).Content(content).OnAfterPaint(after))
		}))
		return
	}
	app, err := gui.NewApplication("org.golanggui.Touch")
	must(err)
	app.SetStyleSheet(modern.Sheet(modern.Options{}))
	app.ConnectActivate(func() {
		var host gui.Surface
		if mobile() {
			host, err = app.NewSurface(nil)
		} else {
			host, err = app.NewWindow(&gui.WindowOptions{Size: geometry.Size{Width: 640, Height: 560}})
		}
		must(err)
		host.SetWidget(a.guiContent())
		host.ConnectAfterPaint(func(gui.Painter, geometry.Rectangle) { a.frames++ })
		a.start(app, host)
		if w, ok := host.(gui.Window); ok {
			must(w.SetTitle("GOUI Transform | PixelSnap " + pixelSnapPolicy()))
			must(w.Show())
		}
	})
	must(app.Run())
}

func newTransformScenario(dir string, auto, native bool, preference *pixelSnapPreference) *transformScenario {
	return &transformScenario{dir: dir, pixelSnap: preference, auto: auto, native: native, deadline: time.Now().Add(30 * time.Second), viewValue: ui.MakeState("Two fingers: pan / zoom / rotate"), baseline: geometry.Identity(), current: geometry.Identity(), scale: 1}
}

func (a *transformScenario) uiContent() ui.View {
	return ui.ContentBox(ui.VBox(ui.Build(func() ui.View { return ui.Label(a.viewValue.Get()).ID("transform-status") }), ui.DrawingArea(a.draw).MinSize(160, 160).MainWeight(1).ID("canvas").TransformGesture(ui.TransformGesture().OnBegin(a.begin).OnUpdate(a.update).OnEnd(a.end).OnCanceled(a.cancel)), ui.Button("Reset").ID("transform-reset").OnClick(a.reset)).CrossAlign(layout.CrossStretch).Spacing(12).Padding(16)).ID("transform-page")
}

func (a *transformScenario) guiContent() gui.Widget {
	root := gui.NewLinearBox(layout.DirectionVertical)
	root.SetCrossAlign(layout.CrossStretch)
	root.SetPadding(geometry.UniformInsets(16))
	root.SetSpacing(12)
	a.status = gui.NewLabel("Two fingers: pan / zoom / rotate")
	root.AddChild(a.status)
	area := gui.NewDrawingArea(a.draw)
	area.SetID("canvas")
	area.SetMinSize(geometry.Size{Width: 160, Height: 160})
	area.SetMainWeight(1)
	root.AddChild(area)
	c := gui.NewTransformEventController()
	c.ConnectBegin(a.begin)
	c.ConnectUpdate(a.update)
	c.ConnectEnd(a.end)
	c.ConnectCanceled(a.cancel)
	area.AddEventController(c)
	reset := gui.NewButton()
	reset.SetID("transform-reset")
	reset.SetChild(gui.NewLabel("Reset"))
	reset.ConnectClicked(a.reset)
	root.AddChild(reset)
	box := gui.NewContentBox()
	box.SetID("transform-page")
	box.SetChild(root)
	return box
}
func (a *transformScenario) draw(p gui.Painter, size geometry.Size) {
	a.pixelScale = p.PixelScale()
	p.FillRect(geometry.Rect(0, 0, size.Width, size.Height), graphics.RGB(238, 240, 244))
	p.SetTransform(geometry.Translate(size.Width/2, size.Height/2).Multiply(a.current))
	p.FillRoundRect(geometry.Rect(-55, -35, 110, 70), 8, graphics.RGB(40, 115, 210))
	p.FillRect(geometry.Rect(20, -55, 35, 25), graphics.RGB(40, 115, 210))
	p.FillEllipse(geometry.Point{X: -35, Y: -15}, 7, 7, graphics.RGB(230, 65, 65))
}
func (a *transformScenario) begin(_ gui.EventContext, _ gui.TransformInfo) {
	a.begins++
	a.baseline = a.current
}
func (a *transformScenario) update(_ gui.EventContext, i gui.TransformInfo) {
	a.updates++
	a.info = i
	a.scale = i.Scale
	a.angle = i.Rotation
	a.current = geometry.Translate(i.Translation.X, i.Translation.Y).Multiply(geometry.Rotate(i.Rotation * 180 / math.Pi)).Multiply(geometry.Scale(i.Scale, i.Scale)).Multiply(a.baseline)
	text := fmt.Sprintf("Scale %.3f  Rotation %.1f°  Fingers %d  Updates %d", i.Scale, i.Rotation*180/math.Pi, i.Touches, a.updates)
	if a.status != nil {
		a.status.SetText(text)
	} else {
		a.viewValue.Set(text)
	}
	if a.area != nil {
		a.area.RequestPaint()
	}
}
func (a *transformScenario) end(gui.EventContext, gui.TransformInfo) { a.ends++ }
func (a *transformScenario) cancel(gui.GestureCancelReason)          { a.cancels++ }
func (a *transformScenario) reset() {
	a.current = geometry.Identity()
	a.scale, a.angle = 1, 0
	if a.area != nil {
		for _, c := range a.area.EventControllers() {
			c.Reset()
		}
		a.area.RequestPaint()
	}
}
func (a *transformScenario) start(app gui.Application, host gui.Surface) {
	a.app, a.host = app, host
	verifyTransformOnce.Do(func() {
		if verifyNativeTransform != nil {
			verifyNativeTransform()
		}
	})
	if a.capture == nil {
		var err error
		a.capture, err = diagnostics.Start(app, diagnostics.Options{})
		must(err)
		a.ownsCapture = true
	}
	a.area = gui.FindWidget(host, "canvas")
	// 原始观察者可看见多个接触；Click 控制器有单接触资格，不用于计数。
	a.observed = gui.FindWidget(host, "transform-page")
	a.inputObserver = &transformObserver{EventControllerBase: gui.NewEventControllerBase(gui.PhaseCapture), owner: a}
	a.observed.AddEventController(a.inputObserver)
	a.timer = app.NewTimer()
	a.timer.ConnectTimeout(a.tick)
	must(a.timer.Start(50 * time.Millisecond))
	a.shutdown = app.ConnectShutdown(a.close)
}

func (a *transformScenario) close() {
	if a.stopped {
		return
	}
	a.stopped = true
	if a.timer != nil {
		a.timer.Stop()
	}
	if a.shutdown != nil {
		a.shutdown.Disconnect()
	}
	if a.observed != nil {
		a.observed.RemoveEventController(a.inputObserver)
	}
	if a.area != nil {
		a.save()
	}
	if a.ownsCapture {
		a.capture.Stop()
	}
}

func (a *transformScenario) complete() {
	a.finished = true
	a.timer.Stop()
	if a.onComplete != nil {
		a.onComplete()
	} else {
		a.app.Quit()
	}
}

type transformObserver struct {
	gui.EventControllerBase
	owner *transformScenario
}

func (o *transformObserver) HandleEvent(ctx gui.EventContext) {
	if e, ok := ctx.Event().(events.PointerEvent); ok && e.PointerType == gui.PointerTypeTouch {
		if e.EventType == events.PointerDown {
			o.owner.downs++
		}
		if e.EventType == events.PointerUp {
			o.owner.ups++
		}
	}
}
func (a *transformScenario) tick() {
	if a.stopped || a.finished {
		return
	}
	if _, err := os.Stat(filepath.Join(a.dir, "stop")); err == nil {
		a.app.Quit()
		return
	}
	if a.host == nil || a.area == nil {
		return
	}
	for _, root := range a.capture.Snapshot().Roots {
		a.backend = root.Backend
	}
	if a.frames > 0 {
		checkPainter(a.backend)
	}
	if a.auto {
		require(time.Now().Before(a.deadline), "组合手势场景超时")
	}
	if a.auto && a.frames > 0 && a.host.Focused() {
		bounds := a.area.Snapshot().Bounds
		// 首次绘制可能早于原生客户区尺寸到达；等待画布完成最小布局后再注入触点。
		if bounds.Width < 160 || bounds.Height < 160 {
			return
		}
		switch a.stage {
		case 0:
			a.input(bounds, 0)
			a.stage = 1
		case 1:
			if a.downs >= 2 {
				a.input(bounds, 1)
				a.stage = 2
			}
		case 2:
			if a.updates > 0 {
				require(math.Abs(float64(a.info.Scale-2)) < 0.001 && math.Abs(float64(a.info.Rotation)-math.Pi/2) < 0.001 && a.begins == 1, "原生/合成组合变换错误")
				a.input(bounds, 2)
				a.stage = 3
			}
		case 3:
			if a.ends == 1 && a.ups == 2 {
				a.stage = 4
				a.frames = 0
				a.area.RequestPaint()
			}
		case 4:
			if a.frames > 0 {
				a.checkMarker(geometry.Point{X: 30, Y: -70}, "clockwise")
				a.lastUpdates = a.updates
				a.input(bounds, 3)
				a.stage = 5
			}
		case 5:
			if a.downs >= 4 {
				a.input(bounds, 4)
				a.stage = 6
			}
		case 6:
			if a.updates > a.lastUpdates {
				require(math.Abs(float64(a.info.Scale-.5)) < .001 && math.Abs(float64(a.info.Rotation)+math.Pi/2) < .001 && a.begins == 2, "逆时针组合变换错误")
				a.input(bounds, 5)
				a.stage = 7
			}
		case 7:
			if a.ends == 2 && a.ups == 4 {
				a.stage = 8
				a.frames = 0
				a.area.RequestPaint()
			}
		case 8:
			if a.frames > 0 {
				a.checkMarker(geometry.Point{X: -35, Y: -15}, "counterclockwise")
				require(a.cancels == 0 && a.pixelChecks == 2, "旋转验收没有完成或意外取消")
				a.save()
				fmt.Println("TRANSFORM PASS", viewMode, a.backend, "native", a.native, "clockwise/counterclockwise pixels", a.pixelChecks)
				a.complete()
				return
			}
		}
	}
	a.save()
}
func (a *transformScenario) input(bounds geometry.Rectangle, stage int) {
	if a.native {
		must(nativeTransformInput(a.host, bounds, stage))
		return
	}
	points := transformContacts(bounds, stage)
	kind := events.PointerDown
	if stage%3 == 1 {
		kind = events.PointerMove
	}
	if stage%3 == 2 {
		kind = events.PointerUp
	}
	var changes []events.PointerEvent
	for i, p := range points {
		changes = append(changes, events.PointerEvent{ID: gui.PointerID(i + 1), PointerType: gui.PointerTypeTouch, EventType: kind, Position: p})
	}
	must(a.host.DispatchEvent(events.PointerFrameEvent{Points: changes}))
}

// 第二次手势从第一次终点反向返回；两次使用相同触点身份。
func transformContacts(bounds geometry.Rectangle, stage int) []geometry.Point {
	center := bounds.Center()
	if stage >= 1 && stage <= 3 {
		return []geometry.Point{{X: center.X, Y: center.Y - 80}, {X: center.X, Y: center.Y + 80}}
	}
	return []geometry.Point{{X: center.X - 40, Y: center.Y}, {X: center.X + 40, Y: center.Y}}
}

// 在红点内部采样8位预乘RGBA；离开抗锯齿边缘，颜色转换仅允许1级量化误差。
// 预期偏移直接给出，不通过Rotate或当前矩阵推导；RenderWidget使用实际宿主后端，
// 在Timer中执行，既有桌面帧完成条件不能替代这里的绘制方向断言。
func (a *transformScenario) checkMarker(offset geometry.Point, name string) {
	got := a.current.TransformPoint(geometry.Point{X: -35, Y: -15})
	require(math.Abs(float64(got.X-offset.X)) < .001 && math.Abs(float64(got.Y-offset.Y)) < .001, name+"定位点矩阵方向错误")
	require(a.pixelScale > 0, "没有有效的绘制倍率")
	img, err := gui.RenderWidget(a.area, a.pixelScale)
	must(err)
	size := a.area.Rect().Size
	point := image.Pt(int(math.Floor(float64((size.Width/2+offset.X)*a.pixelScale))), int(math.Floor(float64((size.Height/2+offset.Y)*a.pixelScale))))
	require(point.In(img.Bounds()), "定位点像素超出画布")
	pixel := color.RGBAModel.Convert(img.At(point.X, point.Y)).(color.RGBA)
	require(absChannel(pixel.R, 230) <= 1 && absChannel(pixel.G, 65) <= 1 && absChannel(pixel.B, 65) <= 1 && pixel.A == 255, fmt.Sprintf("%s红点绘制方向错误：像素%v得到%v", name, point, pixel))
	file, err := os.Create(filepath.Join(a.dir, "transform-"+name+".png"))
	must(err)
	err = png.Encode(file, img)
	closeErr := file.Close()
	must(err)
	must(closeErr)
	a.pixelChecks++
}

func absChannel(a, b uint8) int {
	d := int(a) - int(b)
	if d < 0 {
		return -d
	}
	return d
}

func (a *transformScenario) save() {
	data, err := json.MarshalIndent(map[string]any{"pid": os.Getpid(), "view": viewMode, "painter": painterName, "backend": a.backend, "pixelSnap": pixelSnapPolicy(), "nextPixelSnap": a.pixelSnap.next.Get(), "pixelSnapOverride": a.pixelSnap.overridden, "bounds": a.area.Snapshot().Bounds, "begins": a.begins, "updates": a.updates, "ends": a.ends, "cancels": a.cancels, "down": a.downs, "up": a.ups, "info": a.info, "stage": a.stage, "frames": a.frames, "pixelChecks": a.pixelChecks}, "", "  ")
	must(err)
	must(os.WriteFile(filepath.Join(a.dir, "transform.json"), data, 0600))
}
