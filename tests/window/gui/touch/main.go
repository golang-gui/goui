// 直接触摸、点击/滚动竞争和声明式 Surface 窗口验收，不使用 DevServer。
// 环境：Android API29+ ARM64、iOS ARM64 Simulator/device，或桌面独立会话。
// 启动：桌面 go run ./tests/window/gui/touch [-auto] [-ui]；移动通过本目录
// goui.toml 构建，-X main.viewMode=ui 切换声明式；-X main.painterName=opengl
// 选择 GLES/OpenGL。默认 Software。支持时以 GOUI_PLAT_SCALE 检查不同倍率。
// 初始：Count: 0、输入框、Tap 按钮、Switch 和可滚动的行按钮。
// 操作及预期：轻点 Tap 仅抬起后计数；从 Tap/输入框上纵向滑动只滚动，不点击、
// 不改变选区；Switch 横向拖动切换、纵向滑动滚动。两指分别操作不同控件互不覆盖。
// 按住时切后台应撤销按压，恢复后旧接触不能激活，新的触摸仍可用。
// -auto 通过正常 Surface.DispatchEvent 注入 Touch，等待绘制后的布局条件，
// 20 秒超时。自动通过不代表原生触屏通过；桌面目前只验证鼠标回归和合成触摸。
// 报告含边界、计数、滚动和选区，便于独立断言，不以启动或截图作为通过。
// 副作用：仅测试窗口及自己的报告；不启动键盘、访问剪贴板或修改系统配置。
// 复位：重启并清理报告。退出：窗口关闭或报告目录创建 stop；移动也可系统终止。
// 运动验收：-motion（可加 -ui）验证滚轮经过中间帧再到80 DIP；正常Up后偏移继续增加；
// 再次轻点只停止惯性、不激活行。20秒超时非零退出，成功输出MOTION PASS。
// Windows 加 -native 通过系统注入验证原生采样时间；未加时是GUI分发模拟，不算设备验收。
// 手工：快速滑动后松手应减速，停住再松手不滑行；惯性中再次按下并继续拖动应跟手。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/gui/diagnostics"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/theme/modern"
	"github.com/golang-gui/goui/ui"
	"github.com/golang-gui/goui/widgets"
	wui "github.com/golang-gui/goui/widgets/ui"
)

var painterName = "software"
var viewMode = "gui"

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

type scenario struct {
	capture                  *diagnostics.Capture
	backend                  string
	app                      gui.Application
	host                     gui.Surface
	timer                    *gui.Timer
	dir                      string
	count, rows, frames      int
	motionAuto, nativeMotion bool
	releaseOffset            float32
	motionPoint              geometry.Point
	sampledTime              time.Duration
	nativeSamples            int
	down, up, cancel         int
	stage                    int
	auto, stopped, verified  bool
	deadline                 time.Time
	value                    ui.State[int]
}

func main() {
	flag.StringVar(&painterName, "painter", painterName, "绘制后端")
	auto := flag.Bool("auto", false, "通过正常分发注入触摸并退出")
	uiMode := flag.Bool("ui", false, "使用声明式 UI")
	transform := flag.Bool("transform", false, "双指变换画布")
	native := flag.Bool("native", false, "系统原生触摸注入")
	motion := flag.Bool("motion", false, "验证平滑滚轮、触摸惯性和轻点接管后退出")
	flag.Parse()
	must(os.Setenv("GOUI_PLAT_PAINTER", painterName))
	dir := filepath.Join(os.TempDir(), "goui-touch")
	if runtime.GOOS == "ios" {
		home, err := os.UserHomeDir()
		must(err)
		dir = filepath.Join(home, "Documents", "Touch")
	}
	must(os.MkdirAll(dir, 0700))
	a := &scenario{dir: dir, auto: *auto, motionAuto: *motion, nativeMotion: *native, deadline: time.Now().Add(20 * time.Second), value: ui.MakeState(0)}
	fmt.Println("TOUCH reports:", dir)
	if *uiMode {
		viewMode = "ui"
	}
	if *transform {
		runTransformScenario(dir, *auto, *native)
		return
	}
	if *uiMode || viewMode == "ui" {
		viewMode = "ui"
		must(ui.Run("org.golanggui.Touch", func(handle ui.App) ui.RootView {
			after := func(gui.Painter, geometry.Rectangle) {
				if a.host == nil {
					a.start(gui.App, handle.FindSurface("main"))
				}
				a.frames++
			}
			root := ui.Root().StyleSheet(modern.Sheet(modern.Options{}))
			if mobile() {
				return root.Surface(ui.Surface("main").Content(a.uiContent()).OnAfterPaint(after))
			}
			return root.Windows(ui.Window("main").Title("GOUI Touch").Size(420, 680).Content(a.uiContent()).OnAfterPaint(after))
		}))
	} else {
		app, err := gui.NewApplication("org.golanggui.Touch")
		must(err)
		app.SetStyleSheet(modern.Sheet(modern.Options{}))
		app.ConnectActivate(func() {
			var host gui.Surface
			if mobile() {
				host, err = app.NewSurface()
			} else {
				host, err = app.NewWindow(&gui.WindowOptions{Size: geometry.Size{Width: 420, Height: 680}})
			}
			must(err)
			host.SetID("main")
			host.SetWidget(a.guiContent())
			a.start(app, host)
			host.ConnectAfterPaint(func(gui.Painter, geometry.Rectangle) { a.frames++ })
			if w, ok := host.(gui.Window); ok {
				must(w.SetTitle("GOUI Touch"))
				must(w.Show())
			}
		})
		must(app.Run())
	}
}
func (a *scenario) tapped() {
	a.count++
	a.value.Set(a.count)
	if viewMode != "ui" {
		gui.FindWidget(a.host, "status").(*gui.Label).SetText(fmt.Sprintf("Count: %d", a.count))
	}
}
func (a *scenario) guiContent() gui.Widget {
	root := gui.NewLinearBox(layout.DirectionVertical)
	root.SetPadding(geometry.Insets{Left: 16, Top: 64, Right: 16, Bottom: 16})
	root.SetSpacing(12)
	root.SetCrossAlign(layout.CrossStretch)
	status := gui.NewLabel("Count: 0")
	status.SetID("status")
	root.AddChild(status)
	content := gui.NewLinearBox(layout.DirectionVertical)
	content.SetSpacing(12)
	content.SetCrossAlign(layout.CrossStretch)
	input := gui.NewTextInput()
	input.SetID("editor")
	input.SetText("Touch to focus; slide to scroll")
	input.SetMinSize(geometry.Size{Height: 40})
	content.AddChild(input)
	button := gui.NewButton()
	button.SetID("action")
	button.SetChild(gui.NewLabel("Tap"))
	button.SetMinSize(geometry.Size{Height: 48})
	button.ConnectClicked(a.tapped)
	content.AddChild(button)
	toggle := widgets.NewSwitch()
	toggle.SetID("switch")
	toggle.SetChild(gui.NewLabel("Horizontal switch / vertical scroll"))
	toggle.SetMinSize(geometry.Size{Height: 40})
	content.AddChild(toggle)
	for i := range 24 {
		b := gui.NewButton()
		b.SetChild(gui.NewLabel(fmt.Sprintf("Row %02d", i)))
		b.SetMinSize(geometry.Size{Height: 40})
		b.ConnectClicked(func() { a.rows++ })
		content.AddChild(b)
	}
	scroll := gui.NewScrollView()
	scroll.SetID("scroll")
	scroll.SetDirection(gui.ScrollVertical)
	scroll.SetChild(content)
	scroll.SetMainWeight(1)
	root.AddChild(scroll)
	return root
}
func (a *scenario) uiContent() ui.View {
	children := []ui.View{ui.TextInput().ID("editor").Text("Touch to focus; slide to scroll").MinSize(0, 40), ui.Button("Tap").ID("action").MinSize(0, 48).OnClick(a.tapped), wui.Switch("Horizontal switch / vertical scroll").ID("switch").MinSize(0, 40)}
	for i := range 24 {
		children = append(children, ui.Button(fmt.Sprintf("Row %02d", i)).MinSize(0, 40).OnClick(func() { a.rows++ }))
	}
	return ui.VBox(ui.Build(func() ui.View { return ui.Label(fmt.Sprintf("Count: %d", a.value.Get())).ID("status") }), ui.ScrollView(ui.VBox(children...).Spacing(12).CrossAlign(layout.CrossStretch)).Direction(ui.ScrollVertical).ID("scroll")).Spacing(12).CrossAlign(layout.CrossStretch).Paddings(geometry.Insets{Left: 16, Top: 64, Right: 16, Bottom: 16})
}
func (a *scenario) start(app gui.Application, host gui.Surface) {
	require(host != nil, "没有呈现宿主")
	a.app, a.host = app, host
	var err error
	a.capture, err = diagnostics.Start(app, diagnostics.Options{})
	must(err)
	host.Widget().AddEventController(&observer{EventControllerBase: gui.NewEventControllerBase(gui.PhaseCapture), owner: a})
	app.ConnectShutdown(func() {
		a.stopped = true
		if a.capture != nil {
			defer a.capture.Stop()
		}
		if a.timer != nil {
			a.timer.Stop()
		}
		a.save()
	})
	a.timer = app.NewTimer()
	a.timer.ConnectTimeout(a.tick)
	interval := 50 * time.Millisecond
	if a.motionAuto {
		interval = 10 * time.Millisecond
	}
	must(a.timer.Start(interval))
}

type observer struct {
	gui.EventControllerBase
	owner *scenario
}

func (o *observer) HandleEvent(ctx gui.EventContext) {
	if e, ok := ctx.Event().(events.PointerEvent); ok && e.PointerType == events.PointerTypeTouch {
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
	if _, err := os.Stat(filepath.Join(a.dir, "stop")); err == nil {
		a.app.Quit()
		return
	}
	for _, r := range a.capture.Snapshot().Roots {
		if r.ID == "main" {
			a.backend = r.Backend
		}
	}
	if a.frames > 0 && a.backend != "" {
		want := "Software"
		if painterName == "opengl" {
			want = "OpenGL"
		}
		if painterName == "direct2d" {
			want = "Direct2D"
		}
		require(a.backend == want, "绘制后端意外降级："+a.backend)
	}
	if a.motionAuto {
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
	scroll := gui.FindWidget(a.host, "scroll").(*gui.ScrollView)
	if button.Snapshot().Bounds.Width <= 0 || button.Snapshot().Bounds.Height <= 0 || a.host.Widget().Rect().Width <= 0 || scroll.Snapshot().MaxScrollY <= 0 {
		return
	}
	switch a.stage {
	case 0:
		p := button.Snapshot().Bounds.Center()
		a.touch(1001, events.PointerDown, p)
		require(a.count == 0, "按下提前点击")
		a.touch(1001, events.PointerUp, p)
		require(a.count == 1, "轻点未执行一次动作")
		a.touch(1002, events.PointerDown, p)
		p.Y -= 40
		a.touch(1002, events.PointerMove, p)
		a.touch(1002, events.PointerUp, p)
		require(a.count == 1 && scroll.ScrollY() == 40, "点击与滚动竞争错误")
		scroll.SetScrollY(0)
		a.stage = 1
	case 1:
		if gui.FindWidget(a.host, "status").(*gui.Label).Text() != "Count: 1" {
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
		a.verified = true
		a.save()
		fmt.Println("TOUCH PASS", viewMode, painterName)
		a.app.Quit()
	}
}
func (a *scenario) save() {
	if a.host == nil {
		return
	}
	bounds := map[string]geometry.Rectangle{}
	for _, id := range []string{"editor", "action", "switch", "scroll", "status"} {
		if w := gui.FindWidget(a.host, id); w != nil {
			bounds[id] = w.Snapshot().Bounds
		}
	}
	scroll := float32(0)
	selection := gui.TextSelection{}
	checked := false
	if w := gui.FindWidget(a.host, "scroll"); w != nil {
		scroll = w.(*gui.ScrollView).ScrollY()
	}
	if w := gui.FindWidget(a.host, "editor"); w != nil {
		selection = w.(*gui.TextInput).Selection()
	}
	if w := gui.FindWidget(a.host, "switch"); w != nil {
		checked = w.(*widgets.Switch).Checked()
	}
	data, err := json.MarshalIndent(map[string]any{"pid": os.Getpid(), "focused": a.host.Focused(), "view": viewMode, "painter": painterName, "backend": a.backend, "auto": a.auto || a.motionAuto, "motion": a.motionAuto, "stage": a.stage, "sampleTime": a.sampledTime.String(), "samples": a.nativeSamples, "verified": a.verified, "stopped": a.stopped, "count": a.count, "rows": a.rows, "frames": a.frames, "down": a.down, "up": a.up, "cancel": a.cancel, "bounds": bounds, "scroll": scroll, "selection": selection, "checked": checked, "visible": a.host.Visible()}, "", "  ")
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
		fmt.Printf("MOTION inertia offset=%g native=%t sampled=%s\n", scroll.ScrollY(), a.nativeMotion, a.sampledTime)
		a.motionPoint = scroll.Snapshot().Bounds.Center()
		a.motionTouch(events.PointerDown, a.motionPoint, 2*time.Second)
		a.stage = 8
	case 8:
		if a.down < 2 {
			return
		}
		a.releaseOffset = scroll.ScrollY()
		a.motionTouch(events.PointerUp, a.motionPoint, 2*time.Second+25*time.Millisecond)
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
		fmt.Println("MOTION PASS", viewMode, painterName, "native=", a.nativeMotion)
		a.app.Quit()
	}
}
