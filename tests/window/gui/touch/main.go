// 直接触摸、点击/滚动竞争和声明式 Surface 窗口验收，不使用 DevServer。
// 环境：Android API29+ ARM64、iOS ARM64 Simulator/device，或桌面独立会话。
// 启动：默认显示功能首页，移动端通过本目录 goui.toml 构建，无需传递环境变量。
// 首页选择 GUI/UI、明暗与功能，测试页可返回首页。后端/缩放保存后，在系统中结束
// 应用进程并重新打开才生效；首页分别显示当前实际后端、倍率和下次启动设置。
// 桌面 -auto/-motion/-fractional/-transform 保留直接验收入口，-ui 选择声明式；
// -launcher -auto 验证首页的14次进入/返回和复位。显式 -painter 核对实际后端。
// -pixel-snap auto/custom/none 在创建应用前设置环境，GUI/UI 与移动端使用相同路径。
// 首页集中显示下次启动的后端、缩放与像素对齐设置；启动参数、环境、保存选择依次优先。
// 有启动覆盖时选择按钮禁用，保存不改变当前绘制，须终止进程后重启。
// 首页及“手感 A/B”面板可独立开关标准Diagnostic HUD；默认关闭，跨功能保留。
// HUD不占布局、不拦截输入，安全区变化后重新定位；退出释放资源。
// 基础触摸页右上角“手感 A/B”展开普通Overlay调试面板；滑杆、加减或数值输入调整
// 初速与阻力倍率；移动端点击数值打开自带数字面板，确认并应用；桌面用TextInput。
// 参数从下次甩动生效，不改写当前运动。
// 拖动时提示文字变化不改变滑杆宽度；配置区固定保留滚动条占位。
// A默认1/1，B初始0.85/0.35；切换互不覆盖，恢复默认只影响当前组，保存后重启保留。
// “收起并试滑”保留列表与偏移；横屏配置区可滚动，收起后仍保留大面积滚动视口。
// 测试列表中间轻推、普通滑动、快速甩动后再打开面板，查看观测时长、距离和速度图。
// 自动回归使用默认参数，不读取手工配置；删除inertia.json恢复两组默认设置。
// 基础触摸页：Tap 0、Outside 0、滚动容器外的普通按钮、输入框、Tap、Switch 和行按钮。
// 页面由 ContentBox 按四边建议区域摆放，内部保留8 DIP间距；列表共64项 Row 00—63。
// 状态与普通按钮共用一行，启动配置只放在首页；横屏时列表占据主要可用高度。
// 旋转后状态栏、普通按钮和滚动视口仍在建议区域内；上下滑动可到达列表首尾。
// 操作及预期：轻点 Tap 仅抬起后计数；从 Tap/输入框上纵向滑动只滚动，不点击、
// 不改变选区；Switch 横向拖动切换、纵向滑动滚动。Slider 横向拖动实时调值，
// 纵向滑动只滚动不改值，轻点轨道抬起后跳转；两指分别操作不同控件互不覆盖。
// 快速触摸滑动不出现按钮按压色；按住约100ms显示按压色，再滑动立即撤销。
// 两类按钮的短轻点都立即执行点击并保留短暂可见反馈；鼠标按压与键盘激活仍即时处理。
// 按住时切后台应撤销按压，恢复后旧接触不能激活，新的触摸仍可用。
// -auto 通过正常 Surface.DispatchEvent 注入 Touch，等待绘制后的布局条件，
// 20 秒超时。自动通过不代表原生触屏通过；桌面目前只验证鼠标回归和合成触摸。
// 报告含边界、计数、滚动和选区，便于独立断言，不以启动或截图作为通过。
// -auto等待普通按钮/容器内按钮的短轻点反馈实际绘制并结束，再验证按住后滑动取消。
// 副作用：测试窗口、报告和私有 PixelSnap 选择文件；不启动键盘、访问剪贴板或修改系统配置。
// 复位：返回首页后重新进入；删除 settings.json 和 pixel-snap 可恢复启动设置默认值。
// 退出：窗口关闭或报告目录创建 stop；移动也可系统终止。
// 运动验收：-motion（可加 -ui）验证滚轮经过中间帧再到80 DIP；正常Up后偏移继续增加；
// 合成输入先按平台参考终点验证自然停止，再次甩动后轻点只停止惯性、不激活行。
// 20秒超时非零退出，成功输出MOTION PASS。
// Windows 加 -native 通过系统注入验证原生采样时间；未加时是GUI分发模拟，不算设备验收。
// 手工：快速滑动后松手应减速，停住再松手不滑行；惯性中再次按下并继续拖动应跟手。
// 连续绘制：-fractional（可加-ui）使相邻行采用不同的小数高度，每个已绘制帧前进
// 0.1 DIP。观察文字、圆角和背景的相对位置是否稳定，停止后不能逐行跳回。
// 加-auto逐帧检查三行连续DIP几何，并在整数物理像素位移处比较整块像素；
// 至少100帧后停到整数物理像素位移，检查正常鼠标事件分发命中并退出；FRACTIONAL PASS
// 仅表示几何、整数位移像素和输入断言通过，视觉需观察；可用-painter指定Software/OpenGL/Direct2D，
// -dark检查暗色，GOUI_PLAT_SCALE选择可覆盖的平台倍率。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/gui/diagnostics"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/style"
	"github.com/golang-gui/goui/theme/modern"
	"github.com/golang-gui/goui/ui"
	"github.com/golang-gui/goui/widgets"
	wui "github.com/golang-gui/goui/widgets/ui"
)

var painterName string
var viewMode = "gui"
var activePixelSnap string

const rowCount = 64

func must(err error) {
	if err != nil {
		panic(err)
	}
}
func require(ok bool, message string) {
	if !ok {
		panic(message)
	}
}
func mobile() bool { return runtime.GOOS == "android" || runtime.GOOS == "ios" }

func pixelSnapPolicy() string {
	return activePixelSnap
}

// 只有命令行/构建参数明确指定后端时，才将平台回退视为验收失败。
func checkPainter(backend string) {
	if painterName == "" || backend == "" {
		return
	}
	want := ""
	switch painterName {
	case "software":
		want = "Software"
	case "opengl":
		want = "OpenGL"
	case "direct2d":
		want = "Direct2D"
	}
	require(want != "", "未知绘制后端："+painterName)
	require(backend == want, "绘制后端意外降级：期望"+want+"，实际"+backend)
}

type scenario struct {
	capture                         *diagnostics.Capture
	ownsCapture                     bool
	backend                         string
	dark                            bool
	pixelSnap                       *pixelSnapPreference
	app                             gui.Application
	host                            gui.Surface
	timer                           *gui.Timer
	dir                             string
	count, plainCount, rows, frames int
	motionAuto, nativeMotion        bool
	naturalStopVerified             bool
	fractional                      bool
	fractionalFrame                 int
	fractionalBounds                [3]geometry.Rectangle
	fractionalScale                 float32
	fractionalImage                 image.Image
	fractionalROI                   image.Rectangle
	fractionalPixelChecks           int
	releaseOffset                   float32
	motionPoint                     geometry.Point
	pressPoint                      geometry.Point
	feedbackPainted                 bool
	tapFeedbackPainted              bool
	plainFeedbackPainted            bool
	sampledTime                     time.Duration
	nativeSamples                   int
	down, up, cancel                int
	stage                           int
	auto, stopped, verified         bool
	finished                        bool
	onComplete                      func()
	shutdown                        signal.Handle
	observed                        gui.Widget
	inputObserver                   *observer
	scrollTrace                     *scrollTrace
	reportAfter                     time.Time
	reportOffset                    geometry.Point
	tuner                           *inertiaTuner
	observationFrame                time.Time
	observationReal                 time.Time
	observationFrameHandle          signal.Handle
	deadline                        time.Time
	value                           ui.State[[2]int]
	sliderValue                     ui.State[float32]
}

func main() {
	flag.StringVar(&painterName, "painter", painterName, "绘制后端（默认跟随平台配置）")
	auto := flag.Bool("auto", false, "通过正常分发注入触摸并退出")
	uiMode := flag.Bool("ui", false, "使用声明式 UI")
	transform := flag.Bool("transform", false, "双指变换画布")
	native := flag.Bool("native", false, "系统原生触摸注入")
	dark := flag.Bool("dark", false, "使用暗色主题")
	fractional := flag.Bool("fractional", false, "小数行高和连续位移绘制验收")
	motion := flag.Bool("motion", false, "验证平滑滚轮、触摸惯性和轻点接管后退出")
	launcher := flag.Bool("launcher", false, "显示功能首页；与-auto组合验证入口切换")
	flag.BoolVar(&scrollTraceEnabled, "trace-scroll", scrollTraceDefault == "true", "在内存记录最近一次触摸，静止后写出轨迹")
	flag.BoolVar(&liveScrollReports, "live-scroll-reports", liveScrollReportsDefault == "true", "滚动中实时生成完整报告，仅用于采集开销对照")
	pixelSnap := flag.String("pixel-snap", "", "启动像素对齐策略 auto/custom/none（优先于环境和保存的选择）")
	flag.Parse()
	if *pixelSnap != "" && !validPixelSnap(*pixelSnap) {
		fmt.Fprintln(os.Stderr, "-pixel-snap 只接受 auto、custom 或 none：", *pixelSnap)
		os.Exit(2)
	}
	dir := filepath.Join(os.TempDir(), "goui-touch")
	if runtime.GOOS == "ios" {
		home, err := os.UserHomeDir()
		must(err)
		dir = filepath.Join(home, "Documents", "Touch")
	}
	must(os.MkdirAll(dir, 0700))
	preference, err := loadPixelSnapPreference(dir, *pixelSnap)
	must(err)
	activePixelSnap = preference.current
	fmt.Println("TOUCH reports:", dir)
	fmt.Println("TOUCH PixelSnap:", pixelSnapPolicy())
	if *uiMode {
		viewMode = "ui"
	}
	if *launcher || !*auto && !*transform && !*fractional && !*motion && !*native {
		defaults := launcherSettings{View: viewMode, Painter: painterName, Scale: os.Getenv("GOUI_PLAT_SCALE"), Dark: *dark}
		if defaults.Painter == "" {
			defaults.Painter = os.Getenv("GOUI_PLAT_PAINTER")
		}
		settings, err := loadLauncherSettings(filepath.Join(dir, "settings.json"), defaults)
		flag.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "painter":
				settings.Painter = painterName
			case "ui":
				if *uiMode {
					settings.View = "ui"
				} else {
					settings.View = "gui"
				}
			case "dark":
				settings.Dark = *dark
			}
		})
		painterName = settings.Painter
		must(os.Setenv("GOUI_PLAT_PAINTER", settings.Painter))
		must(os.Setenv("GOUI_PLAT_SCALE", settings.Scale))
		runLauncher(dir, settings, *auto, err, preference)
		return
	}
	if painterName != "" {
		must(os.Setenv("GOUI_PLAT_PAINTER", painterName))
	}
	a := newScenario(dir, *auto, *motion, *native, *fractional, *dark, preference)
	if *transform {
		runTransformScenario(dir, *auto, *native, preference)
		return
	}
	if *uiMode || viewMode == "ui" {
		viewMode = "ui"
		must(ui.Run("org.golanggui.Touch", func(handle ui.App) ui.RootView {
			after := func(p gui.Painter, _ geometry.Rectangle) {
				if a.host == nil {
					a.start(gui.App, handle.FindSurface("main"))
				}
				a.afterPaint(p)
			}
			root := ui.Root().StyleSheet(modern.Sheet(modern.Options{Dark: a.dark}))
			if mobile() {
				return root.Surface(ui.Surface("main").Content(a.uiContent()).OnAfterPaint(after))
			}
			return root.Windows(ui.Window("main").Title("GOUI Touch | PixelSnap "+pixelSnapPolicy()).Size(420, 680).Content(a.uiContent()).OnAfterPaint(after))
		}))
	} else {
		app, err := gui.NewApplication("org.golanggui.Touch")
		must(err)
		app.SetStyleSheet(modern.Sheet(modern.Options{Dark: a.dark}))
		app.ConnectActivate(func() {
			var host gui.Surface
			if mobile() {
				host, err = app.NewSurface(nil)
			} else {
				host, err = app.NewWindow(&gui.WindowOptions{Size: geometry.Size{Width: 420, Height: 680}})
			}
			must(err)
			host.SetID("main")
			host.SetWidget(a.guiContent())
			a.start(app, host)
			host.ConnectAfterPaint(func(p gui.Painter, _ geometry.Rectangle) { a.afterPaint(p) })
			if w, ok := host.(gui.Window); ok {
				must(w.SetTitle("GOUI Touch | PixelSnap " + pixelSnapPolicy()))
				must(w.Show())
			}
		})
		must(app.Run())
	}
}

func newScenario(dir string, auto, motion, native, fractional, dark bool, preference *pixelSnapPreference) *scenario {
	return &scenario{dir: dir, pixelSnap: preference, auto: auto, motionAuto: motion, nativeMotion: native, fractional: fractional, dark: dark, deadline: time.Now().Add(20 * time.Second), value: ui.MakeState([2]int{}), sliderValue: ui.MakeState(float32(.5))}
}

func (a *scenario) afterPaint(p gui.Painter) {
	a.frames++
	a.fractionalScale = p.PixelScale()
	a.traceScrollFrame()
	if a.tuner != nil {
		if scroll, ok := gui.FindWidget(a.host, "scroll").(*gui.ScrollView); ok {
			a.tuner.frame(scroll.ScrollY(), a.observationFrame)
			d := &a.tuner.diagnostic
			if d.enabled {
				if d.layoutChanged(scroll) || d.bounds.Width == 0 {
					if d.bounds.Width > 0 {
						d.finish("视口改变（冻结）")
					}
					b := scroll.Snapshot().Bounds
					v := scroll.ScrollGeometry().Viewport
					d.bounds = geometry.Rect(b.X+v.X, b.Y+v.Y, v.Width, v.Height)
				}
				if !d.active {
					d.scale = a.fractionalScale
				}
				d.frame(a.observationFrame, a.observationReal, scroll.ScrollY(), a.fractionalScale)
				if !a.tuner.expanded {
					d.draw(p, scroll.ScrollY())
				}
			}
		}
	}
	if button := gui.FindWidget(a.host, "action"); button != nil && button.State().Has(style.Pressed) {
		a.feedbackPainted = true
		if a.stage == 1 && a.count == 1 {
			a.tapFeedbackPainted = true
		}
	}
	if button := gui.FindWidget(a.host, "plain-action"); button != nil && button.State().Has(style.Pressed) && a.stage == 2 && a.plainCount == 1 {
		a.plainFeedbackPainted = true
	}
}
func (a *scenario) statusText() string {
	value := a.value.Get()
	return fmt.Sprintf("Tap %d · Outside %d · %s", value[0], value[1], pixelSnapPolicy())
}
func (a *scenario) tapped() {
	a.count++
	a.updateCounts()
}
func (a *scenario) plainTapped() {
	a.plainCount++
	a.updateCounts()
}
func (a *scenario) updateCounts() {
	a.value.Set([2]int{a.count, a.plainCount})
	if viewMode != "ui" {
		gui.FindWidget(a.host, "status").(*gui.Label).SetText(a.statusText())
	}
}
func (a *scenario) guiContent() gui.Widget {
	root := gui.NewLinearBox(layout.DirectionVertical)
	root.SetID("page")
	root.SetPadding(geometry.UniformInsets(8))
	root.SetSpacing(6)
	root.SetCrossAlign(layout.CrossStretch)
	header := gui.NewLinearBox(layout.DirectionHorizontal)
	header.SetID("touch-header")
	header.SetSpacing(8)
	status := gui.NewLabel(a.statusText())
	status.SetID("status")
	status.SetMainWeight(1)
	header.AddChild(status)
	plain := gui.NewButton()
	plain.SetID("plain-action")
	plain.SetChild(gui.NewLabel("Tap outside"))
	plain.SetMinSize(geometry.Size{Height: 48})
	plain.ConnectClicked(a.plainTapped)
	header.AddChild(plain)
	root.AddChild(header)
	content := gui.NewLinearBox(layout.DirectionVertical)
	content.SetSpacing(12)
	content.SetCrossAlign(layout.CrossStretch)
	input := gui.NewTextInput()
	input.SetID("editor")
	input.SetText("Touch to focus; slide to scroll")
	input.SetMinSize(geometry.Size{Height: 40})
	button := gui.NewButton()
	button.SetID("action")
	button.SetChild(gui.NewLabel("Tap"))
	button.SetMinSize(geometry.Size{Height: 48})
	button.ConnectClicked(a.tapped)
	toggle := widgets.NewSwitch()
	toggle.SetID("switch")
	toggle.SetChild(gui.NewLabel("Horizontal switch / vertical scroll"))
	toggle.SetMinSize(geometry.Size{Height: 40})
	sliderLabel := gui.NewLabel(fmt.Sprintf("Slider %.2f / horizontal adjust / vertical scroll", a.sliderValue.Get()))
	slider := widgets.NewSlider()
	slider.SetID("slider")
	slider.SetMinSize(geometry.Size{Height: 48})
	slider.SetValue(a.sliderValue.Get())
	slider.ConnectChange(func(value float32) {
		a.sliderValue.Set(value)
		sliderLabel.SetText(fmt.Sprintf("Slider %.2f / horizontal adjust / vertical scroll", value))
	})
	controls := []gui.Widget{input, button, toggle, sliderLabel, slider}
	if !a.fractional {
		for _, control := range controls {
			content.AddChild(control)
		}
	}
	for i := range rowCount {
		b := gui.NewButton()
		b.SetChild(gui.NewLabel(fmt.Sprintf("Row %02d", i)))
		b.SetID(fmt.Sprintf("row-%02d", i))
		b.SetMinSize(geometry.Size{Height: a.rowHeight(i)})
		b.ConnectClicked(func() { a.rows++ })
		content.AddChild(b)
	}
	if a.fractional {
		// 前三行完整参与像素对照；顶部余量覆盖自动场景的10 DIP位移。
		content.SetPadding(geometry.Insets{Top: 16})
		for _, control := range controls {
			content.AddChild(control)
		}
	}
	scroll := gui.NewScrollView()
	scroll.SetID("scroll")
	scroll.SetInertiaParams(a.inertiaParams())
	scroll.SetDirection(gui.ScrollVertical)
	scroll.SetChild(content)
	scroll.SetMainWeight(1)
	root.AddChild(scroll)
	box := gui.NewContentBox()
	box.SetID("safe-area")
	box.SetChild(root)
	return box
}
func (a *scenario) uiContent() ui.View {
	controls := []ui.View{ui.TextInput().ID("editor").Text("Touch to focus; slide to scroll").MinSize(0, 40), ui.Button("Tap").ID("action").MinSize(0, 48).OnClick(a.tapped), wui.Switch("Horizontal switch / vertical scroll").ID("switch").MinSize(0, 40)}
	controls = append(controls, ui.Build(func() ui.View {
		value := a.sliderValue.Get()
		return ui.VBox(ui.Label(fmt.Sprintf("Slider %.2f / horizontal adjust / vertical scroll", value)),
			wui.Slider().ID("slider").Value(value).MinSize(0, 48).OnChange(a.sliderValue.Set)).CrossAlign(layout.CrossStretch)
	}))
	var children []ui.View
	if !a.fractional {
		children = append(children, controls...)
	}
	for i := range rowCount {
		children = append(children, ui.Button(fmt.Sprintf("Row %02d", i)).ID(fmt.Sprintf("row-%02d", i)).MinSize(0, a.rowHeight(i)).OnClick(func() { a.rows++ }))
	}
	padding := geometry.Insets{}
	if a.fractional {
		padding.Top = 16
		children = append(children, controls...)
	}
	header := ui.HBox(
		ui.Build(func() ui.View { return ui.Label(a.statusText()).ID("status").MainWeight(1) }),
		ui.Button("Tap outside").ID("plain-action").MinSize(0, 48).OnClick(a.plainTapped),
	).Spacing(8).ID("touch-header")
	page := ui.VBox(header, ui.ScrollView(ui.VBox(children...).Spacing(12).Paddings(padding).CrossAlign(layout.CrossStretch)).Direction(ui.ScrollVertical).InertiaParams(a.inertiaParams()).ID("scroll")).Spacing(6).CrossAlign(layout.CrossStretch).Padding(8).ID("page")
	return ui.ContentBox(page).ID("safe-area")
}
func (a *scenario) start(app gui.Application, host gui.Surface) {
	require(host != nil, "没有呈现宿主")
	a.app, a.host = app, host
	if scrollTraceEnabled {
		a.scrollTrace = &scrollTrace{points: make([]scrollTracePoint, 0, 4096)}
	}
	if a.tuner != nil || scrollTraceEnabled {
		a.observationFrameHandle = host.ConnectFrame(func(now time.Time) { a.observationFrame, a.observationReal = now, time.Now() })
	}
	if a.capture == nil {
		var err error
		a.capture, err = diagnostics.Start(app, diagnostics.Options{})
		must(err)
		a.ownsCapture = true
	}
	a.observed = gui.FindWidget(host, "safe-area")
	a.inputObserver = &observer{EventControllerBase: gui.NewEventControllerBase(gui.PhaseCapture), owner: a}
	a.observed.AddEventController(a.inputObserver)
	a.shutdown = app.ConnectShutdown(a.close)
	a.timer = app.NewTimer()
	a.timer.ConnectTimeout(a.tick)
	interval := 50 * time.Millisecond
	if a.motionAuto || a.fractional {
		interval = 10 * time.Millisecond
	}
	must(a.timer.Start(interval))
}

func (a *scenario) close() {
	if a.stopped {
		return
	}
	a.stopped = true
	if a.observationFrameHandle != nil {
		a.observationFrameHandle.Disconnect()
	}
	if a.tuner != nil {
		a.tuner.motion.active = false
		a.tuner.motion.tracking = false
		a.tuner.diagnostic.finish("离开页面（冻结）")
		a.tuner.diagnostic.release()
		a.tuner.updateSummary()
	}
	if a.timer != nil {
		a.timer.Stop()
	}
	if a.shutdown != nil {
		a.shutdown.Disconnect()
	}
	if a.observed != nil {
		a.observed.RemoveEventController(a.inputObserver)
	}
	a.closeScrollTrace()
	a.save()
	if a.ownsCapture {
		a.capture.Stop()
	}
}

func (a *scenario) complete() {
	a.finished = true
	a.timer.Stop()
	a.writeScrollTrace()
	a.save()
	if a.onComplete != nil {
		a.onComplete()
	} else {
		a.app.Quit()
	}
}

type observer struct {
	gui.EventControllerBase
	owner *scenario
}

func (o *observer) HandleEvent(ctx gui.EventContext) {
	if e, ok := ctx.Event().(events.PointerEvent); ok && e.PointerType == events.PointerTypeTouch {
		o.owner.traceInput(e)
		if a := o.owner; a.tuner != nil && e.EventType != events.PointerMove {
			// 在本次输入分发完成后读取最终偏移，避免把Up末次拖动计入惯性首帧。
			a.app.Post(func() {
				if !a.stopped {
					if scroll, ok := gui.FindWidget(a.host, "scroll").(*gui.ScrollView); ok {
						a.tuner.input(e, scroll)
					}
				}
			})
		}
		if o.owner.motionAuto && o.owner.nativeMotion {
			fmt.Printf("MOTION native type=%v time=%s pos=%v\n", e.EventType, e.Timestamp, e.Position)
		}
		if e.Timestamp > 0 {
			o.owner.sampledTime = e.Timestamp
			o.owner.nativeSamples++
		}
		switch e.EventType {
		case events.PointerDown:
			o.owner.down++
		case events.PointerUp:
			o.owner.up++
		case events.PointerCancel:
			o.owner.cancel++
		}
	}
}
func (a *scenario) touch(id gui.PointerID, kind events.EventType, p geometry.Point) {
	must(a.host.DispatchEvent(events.PointerEvent{PointerType: gui.PointerTypeTouch, ID: id, EventType: kind, Position: p}))
}
func (a *scenario) tick() {
	if a.stopped || a.finished {
		return
	}
	if a.tuner != nil {
		a.tuner.settle(time.Now())
		a.tuner.diagnostic.poll(time.Now(), a.capture, a.host)
	}
	a.flushScrollTrace()
	if a.deferScrollReports(time.Now()) {
		return
	}
	if a.tuner != nil {
		before := a.tuner.summary.Peek()
		a.tuner.updateSummary()
		if a.tuner.expanded && before != a.tuner.summary.Peek() {
			if graph := gui.FindWidget(a.host, "tuning-graph"); graph != nil {
				graph.RequestPaint()
			}
		}
	}
	if _, err := os.Stat(filepath.Join(a.dir, "stop")); err == nil {
		a.app.Quit()
		return
	}
	for _, r := range a.capture.Snapshot().Roots {
		if r.ID == "main" {
			a.backend = r.Backend
		}
	}
	if a.frames > 0 {
		checkPainter(a.backend)
	}
	if a.fractional {
		a.exerciseFractional()
	} else if a.motionAuto {
		a.exerciseMotion()
	} else if a.auto {
		a.exercise()
	}
	a.save()
}
func (a *scenario) exercise() {
	require(time.Now().Before(a.deadline), "触摸自动场景超时")
	if a.frames == 0 || !a.host.Focused() {
		return
	}
	button := gui.FindWidget(a.host, "action")
	plain := gui.FindWidget(a.host, "plain-action")
	scroll := gui.FindWidget(a.host, "scroll").(*gui.ScrollView)
	if button.Snapshot().Bounds.Width <= 0 || button.Snapshot().Bounds.Height <= 0 || a.host.Widget().Rect().Width <= 0 || scroll.Snapshot().MaxScrollY <= 0 {
		return
	}
	switch a.stage {
	case 0:
		p := button.Snapshot().Bounds.Center()
		a.touch(1001, events.PointerDown, p)
		require(a.count == 0 && !button.Snapshot().Pressed, "短轻点按下提前点击或显示按压")
		a.touch(1001, events.PointerUp, p)
		require(a.count == 1 && button.Snapshot().Pressed, "轻点未立即执行或缺少完成反馈")
		a.stage = 1
	case 1:
		if !a.tapFeedbackPainted || button.Snapshot().Pressed || gui.FindWidget(a.host, "status").(*gui.Label).Text() != a.statusText() {
			return
		}
		p := plain.Snapshot().Bounds.Center()
		a.touch(1005, events.PointerDown, p)
		require(plain.Snapshot().Pressed && a.plainCount == 0, "无竞争按钮按下反馈被延迟或提前点击")
		a.touch(1005, events.PointerUp, p)
		require(a.plainCount == 1 && plain.Snapshot().Pressed, "普通按钮短轻点缺少立即点击或可见反馈")
		a.stage = 2
	case 2:
		if !a.plainFeedbackPainted || plain.Snapshot().Pressed {
			return
		}
		p := button.Snapshot().Bounds.Center()
		a.touch(1002, events.PointerDown, p)
		require(!button.State().Has(style.Pressed), "快速滑动前闪现按压反馈")
		p.Y -= 40
		a.touch(1002, events.PointerMove, p)
		require(!button.Snapshot().Pressed, "快速滑动保留按压反馈")
		a.touch(1002, events.PointerUp, p)
		require(a.count == 1 && scroll.ScrollY() == 40, "点击与滚动竞争错误")
		scroll.SetScrollY(0)
		a.stage = 3
	case 3:
		if gui.FindWidget(a.host, "status").(*gui.Label).Text() != a.statusText() {
			return
		}
		input := gui.FindWidget(a.host, "editor").(*gui.TextInput)
		before := input.Selection()
		p := input.Snapshot().Bounds.Center()
		a.touch(1003, events.PointerDown, p)
		require(a.host.FocusedWidget() != input, "文本提前聚焦")
		p.Y -= 30
		a.touch(1003, events.PointerMove, p)
		a.touch(1003, events.PointerUp, p)
		require(input.Selection() == before && scroll.ScrollY() == 30, "编辑器抢占滚动或更改选区")
		scroll.SetScrollY(0)
		a.stage = 4
	case 4:
		if scroll.ScrollY() != 0 {
			return
		}
		a.feedbackPainted = false
		a.pressPoint = button.Snapshot().Bounds.Center()
		a.touch(1004, events.PointerDown, a.pressPoint)
		require(!button.Snapshot().Pressed, "有滚动竞争的按下未等待反馈期限")
		a.stage = 5
	case 5:
		if !a.feedbackPainted {
			return
		}
		require(button.Snapshot().Pressed && a.count == 1 && scroll.ScrollY() == 0, "按住反馈与业务状态不一致")
		a.pressPoint.Y -= 40
		a.touch(1004, events.PointerMove, a.pressPoint)
		require(!button.State().Has(style.Pressed) && !button.Snapshot().Pressed, "滑动开始后未立即取消已绘制反馈")
		a.touch(1004, events.PointerUp, a.pressPoint)
		require(a.count == 1 && scroll.ScrollY() == 40, "按住后滑动误点或未滚动")
		a.verified = true
		a.save()
		fmt.Println("TOUCH PASS", viewMode, a.backend)
		a.complete()
	}
}
func (a *scenario) save() {
	if a.tuner != nil {
		a.tuner.diagnostic.save(a.dir)
	}
	if a.host == nil {
		return
	}
	bounds := map[string]geometry.Rectangle{}
	for _, id := range []string{"safe-area", "page", "editor", "action", "plain-action", "switch", "scroll", "status", "pixel-snap", "row-00", fmt.Sprintf("row-%02d", rowCount-1)} {
		if w := gui.FindWidget(a.host, id); w != nil {
			bounds[id] = w.Snapshot().Bounds
		}
	}
	scroll := float32(0)
	maxScroll := float32(0)
	params := gui.ScrollInertiaParams{VelocityScale: 1, DecelerationScale: 1}
	selection := gui.TextSelection{}
	checked := false
	pressed := false
	plainPressed := false
	if w := gui.FindWidget(a.host, "scroll"); w != nil {
		scroll = w.(*gui.ScrollView).ScrollY()
		maxScroll = w.Snapshot().MaxScrollY
		params = w.(*gui.ScrollView).InertiaParams()
	}
	if w := gui.FindWidget(a.host, "editor"); w != nil {
		selection = w.(*gui.TextInput).Selection()
	}
	if w := gui.FindWidget(a.host, "switch"); w != nil {
		checked = w.(*widgets.Switch).Checked()
	}
	if w := gui.FindWidget(a.host, "action"); w != nil {
		pressed = w.Snapshot().Pressed
	}
	if w := gui.FindWidget(a.host, "plain-action"); w != nil {
		plainPressed = w.Snapshot().Pressed
	}
	data, err := json.MarshalIndent(map[string]any{"pid": os.Getpid(), "focused": a.host.Focused(), "view": viewMode, "painter": painterName, "backend": a.backend, "pixelSnap": pixelSnapPolicy(), "nextPixelSnap": a.pixelSnap.next.Get(), "pixelSnapOverride": a.pixelSnap.overridden, "auto": a.auto || a.motionAuto, "motion": a.motionAuto, "naturalStopVerified": a.naturalStopVerified, "fractional": a.fractional, "fractionalPixelChecks": a.fractionalPixelChecks, "stage": a.stage, "sampleTime": a.sampledTime.String(), "samples": a.nativeSamples, "verified": a.verified, "stopped": a.stopped, "count": a.count, "plainCount": a.plainCount, "rows": a.rows, "rowCount": rowCount, "frames": a.frames, "down": a.down, "up": a.up, "cancel": a.cancel, "bounds": bounds, "scroll": scroll, "maxScroll": maxScroll, "selection": selection, "checked": checked, "pressed": pressed, "plainPressed": plainPressed, "feedbackPainted": a.feedbackPainted, "tapFeedbackPainted": a.tapFeedbackPainted, "plainFeedbackPainted": a.plainFeedbackPainted, "visible": a.host.Visible(), "inertiaParams": params, "inertiaObservation": a.inertiaObservation(), "scrollDiagnostics": a.scrollDiagnosticReport()}, "", "  ")
	must(err)
	path := filepath.Join(a.dir, "touch.json")
	must(os.WriteFile(path+".tmp", data, 0600))
	must(os.Rename(path+".tmp", path))
}

// 仅 Windows 的原生注入入口替换此函数；其他平台不伪装成原生触摸。
var nativeScrollInput = func(gui.Surface, geometry.Point, events.EventType) error {
	return fmt.Errorf("本平台没有原生触摸注入入口")
}

func (a *scenario) motionTouch(kind events.EventType, position geometry.Point, at time.Duration) {
	if a.nativeMotion {
		must(nativeScrollInput(a.host, position, kind))
		return
	}
	must(a.host.DispatchEvent(events.PointerEvent{Timestamp: at, PointerType: gui.PointerTypeTouch, ID: 2001, EventType: kind, Position: position}))
}

func (a *scenario) exerciseMotion() {
	require(time.Now().Before(a.deadline), fmt.Sprintf("滚动运动自动场景超时，stage=%d", a.stage))
	if a.frames == 0 || !a.host.Focused() {
		return
	}
	scroll := gui.FindWidget(a.host, "scroll").(*gui.ScrollView)
	bounds, viewport := scroll.Snapshot().Bounds, scroll.ScrollGeometry().Viewport
	if a.host.Widget().Rect().Width <= 0 || a.host.Widget().Rect().Height <= 0 || bounds.Width <= 0 || bounds.Height <= 0 || viewport.Width <= 0 || viewport.Height <= 0 || scroll.Snapshot().MaxScrollY < 300 {
		return
	}
	switch a.stage {
	case 0:
		scroll.SetLineHeight(40)
		scroll.SetSmoothWheel(true)
		a.motionPoint = scroll.Snapshot().Bounds.Center()
		must(a.host.DispatchEvent(events.WheelEvent{Position: a.motionPoint, DeltaY: 2, Mode: events.WheelDeltaStep}))
		require(scroll.ScrollY() == 0, "平滑滚轮提前跳到目标")
		a.stage = 1
	case 1:
		if scroll.ScrollY() == 0 {
			return
		}
		require(scroll.ScrollY() < 80, "未观察到滚轮过渡帧")
		fmt.Printf("MOTION wheel intermediate=%g\n", scroll.ScrollY())
		a.stage = 2
	case 2:
		if scroll.ScrollY() != 80 {
			return
		}
		scroll.SetScrollY(0)
		a.motionPoint = scroll.Snapshot().Bounds.Center()
		a.motionTouch(events.PointerDown, a.motionPoint, time.Second)
		a.stage = 3
	case 3:
		if a.down < 1 {
			return
		}
		a.motionPoint.Y -= 30
		a.motionTouch(events.PointerMove, a.motionPoint, time.Second+25*time.Millisecond)
		a.stage = 4
	case 4:
		if scroll.ScrollY() < 29 {
			return
		}
		a.motionPoint.Y -= 30
		a.motionTouch(events.PointerMove, a.motionPoint, time.Second+50*time.Millisecond)
		a.stage = 5
	case 5:
		if scroll.ScrollY() < 59 {
			return
		}
		a.motionPoint.Y -= 30
		a.motionTouch(events.PointerMove, a.motionPoint, time.Second+75*time.Millisecond)
		a.stage = 6
	case 6: // 等待最后Move已交付，再以相同坐标Up，符合Windows注入契约。
		if scroll.ScrollY() < 89 {
			return
		}
		a.motionTouch(events.PointerUp, a.motionPoint, time.Second+100*time.Millisecond)
		a.stage = 7
	case 7:
		if a.up < 1 || scroll.ScrollY() <= 91 {
			return
		}
		require(a.count == 0 && a.rows == 0, "触摸滚动误触子项")
		if a.nativeMotion {
			require(a.nativeSamples >= 4 && a.sampledTime > 0, "原生触摸缺少采样时间")
		}
		if !a.nativeMotion && !a.naturalStopVerified {
			// 固定输入的最后运动速度为1200 DIP/s，释放位置为90 DIP。
			// Up重复最后位置，不应把速度压低为包含停留时间的平均速度。
			// 终点来自独立参考，不根据等待时长猜测惯性已经结束。
			want := float32(288.33333333333337)
			switch runtime.GOOS {
			case "android":
				want = 356.67547544069333
			case "ios":
				want = 684.4048014680811
			}
			require(scroll.ScrollY() <= want+.001, "惯性越过平台参考终点")
			if math.Abs(float64(scroll.ScrollY()-want)) > .001 {
				return
			}
			a.naturalStopVerified = true
			fmt.Printf("MOTION natural stop=%g\n", scroll.ScrollY())
			scroll.SetScrollY(0)
			a.motionPoint = scroll.Snapshot().Bounds.Center()
			a.motionTouch(events.PointerDown, a.motionPoint, 2*time.Second)
			for i := 1; i <= 3; i++ {
				a.motionPoint.Y -= 25
				kind := events.PointerMove
				if i == 3 {
					kind = events.PointerUp
				}
				a.motionTouch(kind, a.motionPoint, 2*time.Second+time.Duration(i)*25*time.Millisecond)
			}
			return
		}
		fmt.Printf("MOTION inertia offset=%g native=%t sampled=%s\n", scroll.ScrollY(), a.nativeMotion, a.sampledTime)
		a.motionPoint = scroll.Snapshot().Bounds.Center()
		a.motionTouch(events.PointerDown, a.motionPoint, 3*time.Second)
		a.stage = 8
	case 8:
		if a.down < 2 {
			return
		}
		a.releaseOffset = scroll.ScrollY()
		a.motionTouch(events.PointerUp, a.motionPoint, 3*time.Second+25*time.Millisecond)
		a.stage = 9
	case 9:
		if a.up < 2 {
			return
		}
		require(scroll.ScrollY() == a.releaseOffset && a.count == 0 && a.rows == 0, "停止惯性的轻点移动了内容或触发点击")
		scroll.SetTouchInertia(false)
		require(!scroll.TouchInertia(), "触摸惯性配置无效")
		a.verified = true
		a.save()
		fmt.Println("MOTION PASS", viewMode, a.backend, "native=", a.nativeMotion)
		a.complete()
	}
}

func (a *scenario) rowHeight(i int) float32 {
	if a.fractional {
		return 40.25 + float32(i%2)*.5
	}
	return 40
}
func (a *scenario) exerciseFractional() {
	if a.auto {
		require(time.Now().Before(a.deadline), "连续绘制场景超时")
	}
	if a.frames == a.fractionalFrame || a.backend == "" {
		return
	}
	scroll := gui.FindWidget(a.host, "scroll").(*gui.ScrollView)
	row := gui.FindWidget(a.host, "row-00")
	if a.host.Widget().Rect().Width <= 0 || row == nil || row.Snapshot().Bounds.Height <= 0 || scroll.Snapshot().MaxScrollY <= 0 {
		return
	}
	a.fractionalFrame = a.frames
	actual := scroll.ScrollY()
	for i := range a.fractionalBounds {
		bounds := gui.FindWidget(a.host, fmt.Sprintf("row-%02d", i)).Snapshot().Bounds
		if a.stage == 0 {
			a.fractionalBounds[i] = bounds
		}
		original := a.fractionalBounds[i]
		require(math.Abs(float64(bounds.Y+actual-original.Y)) < .001, fmt.Sprintf("行%d的语义位置与连续滚动位移不一致", i))
		if a.auto {
			require(bounds.X == original.X && bounds.Width == original.Width && bounds.Height == original.Height, fmt.Sprintf("行%d的小数滚动改变了横向位置或尺寸", i))
		}
	}
	if a.auto {
		a.compareFractionalPixels(row)
	}
	if a.auto && a.stage >= 100 {
		physical := float64(actual * a.fractionalScale)
		if math.Abs(physical-math.Round(physical)) > .001 {
			scroll.SetScrollY(float32(math.Ceil(physical)) / a.fractionalScale)
			a.stage++
			return
		}
		require(a.fractionalPixelChecks > 0, "未验证整数物理像素位移的绘制结果")
		point := row.Snapshot().Bounds.Center()
		for _, kind := range []events.EventType{events.PointerDown, events.PointerUp} {
			buttons := events.PointerButtons(0)
			if kind == events.PointerDown {
				buttons = events.PointerButtonLeftDown
			}
			must(a.host.DispatchEvent(events.PointerEvent{EventType: kind, Button: events.PointerButtonLeft, Buttons: buttons, Position: point}))
		}
		require(a.rows == 1, "连续小数滚动后鼠标未命中实际行")
		a.verified = true
		fmt.Println("FRACTIONAL PIXELS PASS", viewMode, a.backend, "PixelSnap=", pixelSnapPolicy(), "checks=", a.fractionalPixelChecks)
		fmt.Println("FRACTIONAL PASS", viewMode, a.backend, "geometry and hit testing")
		a.complete()
		return
	}
	next := actual + .1
	if a.auto {
		next = float32(a.stage+1) / 10
	}
	if !a.auto && next > 100 {
		next = 0
	}
	scroll.SetScrollY(next)
	a.stage++
}

// 原生后端的8位预乘RGBA对照，容许每通道1级的覆盖率量化误差。
// 仅在整数物理像素位移处要求整块像素平移一致；分数帧允许按策略重新采样。
// 位移由连续DIP几何独立给出，不逐行搜索或猜测匹配位置。
func (a *scenario) compareFractionalPixels(row gui.Widget) {
	scale := a.fractionalScale
	require(scale > 0, "没有有效的绘制倍率")
	shift := float64((row.Snapshot().Bounds.Y - a.fractionalBounds[0].Y) * scale)
	if math.Abs(shift-math.Round(shift)) > .001 {
		return
	}
	img, err := gui.RenderWidget(a.host.Widget(), scale)
	must(err)
	viewport := gui.FindWidget(a.host, "scroll").Snapshot().Bounds
	clip := image.Rect(int(math.Ceil(float64(viewport.X*scale))), int(math.Ceil(float64(viewport.Y*scale))), int(math.Floor(float64((viewport.X+viewport.Width)*scale))), int(math.Floor(float64((viewport.Y+viewport.Height)*scale))))
	if a.fractionalImage == nil {
		first, last := row.Snapshot().Bounds, gui.FindWidget(a.host, "row-02").Snapshot().Bounds
		a.fractionalROI = image.Rect(int((first.X+4)*scale), int((first.Y+4)*scale), int((first.X+first.Width-4)*scale), int((last.Y+last.Height-4)*scale))
		require(!a.fractionalROI.Empty() && a.fractionalROI.In(img.Bounds()) && a.fractionalROI.In(clip), "像素对照需要在视口内完整显示前三行，请增大窗口或可用桌面")
		a.fractionalImage = img
		return
	}
	dy := int(math.Round(shift))
	moved := a.fractionalROI.Add(image.Pt(0, dy))
	require(moved.In(img.Bounds()) && moved.In(clip), "整数位移后的像素对照区域越过窗口或视口")
	for y := a.fractionalROI.Min.Y; y < a.fractionalROI.Max.Y; y++ {
		for x := a.fractionalROI.Min.X; x < a.fractionalROI.Max.X; x++ {
			r, g, b, alpha := img.At(x, y+dy).RGBA()
			rr, gg, bb, aa := a.fractionalImage.At(x, y).RGBA()
			for _, d := range []int{int(r) - int(rr), int(g) - int(gg), int(b) - int(bb), int(alpha) - int(aa)} {
				if d < -257 || d > 257 {
					panic(fmt.Sprintf("整数物理像素位移后绘制不一致：frame=%d backend=%s scale=%g snap=%s shift=%d pixel=(%d,%d)", a.stage, a.backend, scale, pixelSnapPolicy(), dy, x, y))
				}
			}
		}
	}
	a.fractionalPixelChecks++
}

func (a *scenario) inertiaParams() gui.ScrollInertiaParams {
	if a.tuner != nil {
		return a.tuner.current()
	}
	return gui.ScrollInertiaParams{}
}

func (a *scenario) inertiaObservation() map[string]any {
	if a.tuner != nil {
		return a.tuner.observation()
	}
	return nil
}

func (a *scenario) scrollDiagnosticReport() any {
	if a.tuner != nil {
		return a.tuner.diagnostic.report()
	}
	return nil
}
