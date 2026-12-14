// ContentBox 的 GUI/UI 窗口验收，不使用 DevServer。
// 环境：桌面独立会话，Android API29+ ARM64，或 iOS ARM64 Simulator/device。
// 启动：桌面 go run ./tests/window/gui/content_box；移动用 cmd/goui 和指向本目录的
// 配置生成：GOUI_GENERATE_DIR=/tmp/goui-check go generate ./tests/window/gui/content_box；
// goui build -config /tmp/goui-check/tests/window/gui/content_box/goui.toml
// -target android/arm64 -package apk -o /tmp/content-box.apk；iOS 使用 simulator/app。
// 配置构建，id=org.golanggui.ContentBox。-ldflags '-X main.viewMode=ui' 选择 UI；
// -X main.painterName=software/opengl 选择并核对后端；默认 GUI/Software。
// 移动 OpenGL 后端要求 OpenGL ES3；只有 ES2 的设备使用 Software。
// -X main.scaleValue=1.5 覆盖像素/DIP 比例，核对建议区域和命中仍保持一致。
// 初始：完整蓝色外层 ContentBox（只选 Top），透明内层 ContentBox（选四边），绿色按钮。
// 自动步骤：完成有效绘制后，核对按钮边界等于原生 SafeArea；通过正常 DispatchEvent
// 在按钮内注入一次触摸，确认只点击一次；有退让区域时在那里再触摸，确认没有额外点击。
// 操作：旋转、改变系统栏、前后台恢复。逐项预期：外层保持完整客户区；内层不重复扣减
// 顶部；按钮始终位于最新建议区域；背景仍覆盖区域外；焦点与状态遵守原有控件行为。
// 覆盖缩放后，在可见内容边界内/外分别触摸，核对原生输入与客户区 DIP 一致。
// 后台时显式请求一帧，帧数必须停止；恢复后须继续绘制，报告 BackgroundRequested/Resumed。
// 报告：Android os.TempDir()/content-box/report.json；iOS Documents/ContentBox/report.json；
// 桌面 os.TempDir()/content-box/report.json。Passed 表示几何、语义、后端及模拟输入通过；
// 不代表设备触屏或所有平台已经验收。60秒内未完成初始自动步骤会失败。
// 等待依据报告中的实际区域、绘制和 Passed，轮询间隔不作为完成保证。
// 副作用：仅本程序窗口和报告。系统设置变化仅在私有设备执行并复位。
// 复位：删除本应用报告并重启。退出：报告目录创建 stop，桌面也可关闭窗口。
//go:generate go run generate.go

package main

import (
	"encoding/json"
	"errors"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/gui/diagnostics"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/style"
	"github.com/golang-gui/goui/ui"
)

var painterName = "software"
var viewMode = "gui"
var scaleValue string

type sample struct {
	Safe, Outer, Inner, Content geometry.Rectangle
	Target                      platform.SurfaceState
	Scale                       float32
}

type scenario struct {
	app                                                          gui.Application
	host                                                         gui.Surface
	timer                                                        *gui.Timer
	capture                                                      *diagnostics.Capture
	dir, backend                                                 string
	deadline                                                     time.Time
	frames, clicks                                               int
	probeQueued, passed, outsideApplicable, stopped, layoutValid bool
	backgroundRequested, resumed                                 bool
	backgroundFrames                                             int
	records                                                      []sample
}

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

func main() {
	must(os.Setenv("GOUI_PLAT_PAINTER", painterName))
	if scaleValue != "" {
		must(os.Setenv("GOUI_PLAT_SCALE", scaleValue))
	}
	dir := filepath.Join(os.TempDir(), "content-box")
	if runtime.GOOS == "ios" {
		home, err := os.UserHomeDir()
		must(err)
		dir = filepath.Join(home, "Documents", "ContentBox")
	}
	must(os.MkdirAll(dir, 0700))
	c := &scenario{dir: dir, deadline: time.Now().Add(60 * time.Second)}
	sheet := style.Sheet(append(gui.DefaultStyleRules(),
		style.Name("safe-background").BackgroundColor(color.RGBA{40, 80, 180, 255}),
		style.Name("safe-content").BackgroundColor(color.RGBA{32, 160, 96, 255}).BorderWidth(0).Radius(0),
	)...)
	if viewMode == "ui" {
		must(ui.Run("org.golanggui.ContentBox", func(handle ui.App) ui.RootView {
			content := ui.ContentBox(ui.ContentBox(ui.Button("Content").ID("content").Style("safe-content").OnClick(func() { c.clicks++ })).ID("inner")).InsetEdges(ui.InsetTop).ID("outer").Style("safe-background")
			after := func(p gui.Painter, _ geometry.Rectangle) {
				if c.host == nil {
					c.start(gui.App, handle.FindSurface("main"))
				}
				c.afterPaint(p)
			}
			root := ui.Root().StyleSheet(sheet)
			if mobile() {
				return root.Surface(ui.Surface("main").Content(content).OnAfterPaint(after))
			}
			return root.Windows(ui.Window("main").Title("GOUI ContentBox").Size(360, 800).Content(content).OnAfterPaint(after))
		}))
		return
	}
	app, err := gui.NewApplication("org.golanggui.ContentBox")
	must(err)
	app.SetStyleSheet(sheet)
	app.ConnectActivate(func() {
		var host gui.Surface
		if mobile() {
			host, err = app.NewSurface(nil)
		} else {
			host, err = app.NewWindow(&gui.WindowOptions{Size: geometry.Size{Width: 360, Height: 800}})
		}
		must(err)
		host.SetID("main")
		outer, inner := gui.NewContentBox(), gui.NewContentBox()
		button := gui.NewButton()
		outer.SetID("outer")
		outer.SetStyleName("safe-background")
		outer.SetInsetEdges(gui.InsetTop)
		inner.SetID("inner")
		button.SetID("content")
		button.SetStyleName("safe-content")
		button.SetChild(gui.NewLabel("Content"))
		button.ConnectClicked(func() { c.clicks++ })
		outer.SetChild(inner)
		inner.SetChild(button)
		host.SetWidget(outer)
		c.start(app, host)
		host.ConnectAfterPaint(func(p gui.Painter, _ geometry.Rectangle) { c.afterPaint(p) })
		if window, ok := host.(gui.Window); ok {
			must(window.Show())
		}
	})
	must(app.Run())
}

func (c *scenario) start(app gui.Application, host gui.Surface) {
	require(host != nil, "缺少 GUI 宿主")
	c.app, c.host = app, host
	var err error
	c.capture, err = diagnostics.Start(app, diagnostics.Options{})
	must(err)
	c.timer = app.NewTimer()
	c.timer.ConnectTimeout(c.tick)
	must(c.timer.Start(100 * time.Millisecond))
	app.ConnectShutdown(func() { c.stopped = true; c.timer.Stop(); c.save(); c.capture.Stop() })
}

func rectNear(a, b geometry.Rectangle) bool {
	// 仅容许布局 float32 的端点加减误差，远小于一个原生像素。
	return math.Abs(float64(a.X-b.X)) < 0.001 && math.Abs(float64(a.Y-b.Y)) < 0.001 && math.Abs(float64(a.Width-b.Width)) < 0.001 && math.Abs(float64(a.Height-b.Height)) < 0.001
}

func (c *scenario) afterPaint(p gui.Painter) {
	c.frames++
	c.layoutValid = false
	outer, inner, content := gui.FindWidget(c.host, "outer"), gui.FindWidget(c.host, "inner"), gui.FindWidget(c.host, "content")
	require(outer != nil && inner != nil && content != nil, "声明式或命令式子树丢失")
	bounds := outer.Snapshot().Bounds
	safe := bounds
	if provider, ok := c.host.PlatformWindow().(platform.WindowSafeArea); ok {
		var err error
		safe, err = provider.SafeArea()
		if errors.Is(err, platform.ErrUnavailable) {
			return
		}
		must(err)
	} else {
		require(!mobile(), "移动宿主没有可选安全区域")
	}
	actual := content.Snapshot()
	if !rectNear(actual.Bounds, safe) {
		return
	}
	require(outer.Snapshot().Role == gui.RoleBox && inner.Snapshot().Role == gui.RoleBox && len(outer.Snapshot().Actions) == 0, "容器语义角色或动作错误")
	require(actual.Role == gui.RoleButton, "内容按钮语义丢失")
	require(bounds.X == 0 && bounds.Y == 0 && bounds.Width >= safe.Width && bounds.Height >= safe.Height, "宿主默认缩进了根容器")
	entry := sample{safe, bounds, inner.Snapshot().Bounds, actual.Bounds, c.host.PlatformWindow().SurfaceState(), p.PixelScale()}
	if len(c.records) == 0 || c.records[len(c.records)-1] != entry {
		c.records = append(c.records, entry)
	}
	c.layoutValid = true
	if !c.probeQueued && safe.Width > 0 && safe.Height > 0 {
		c.probeQueued = true
		c.app.Post(c.probe)
	}
	c.save()
}

func (c *scenario) probe() {
	if c.stopped {
		return
	}
	content := gui.FindWidget(c.host, "content")
	require(content != nil, "输入前内容已丢失")
	area := content.Snapshot().Bounds
	c.touch(area.Center())
	require(c.clicks == 1, "内容内触摸未恰好点击一次")
	outer := gui.FindWidget(c.host, "outer").Snapshot().Bounds
	var point geometry.Point
	switch {
	case area.Y > outer.Y:
		point = geometry.Point{X: outer.Center().X, Y: (outer.Y + area.Y) / 2}
		c.outsideApplicable = true
	case area.X > outer.X:
		point = geometry.Point{X: (outer.X + area.X) / 2, Y: outer.Center().Y}
		c.outsideApplicable = true
	case area.Y+area.Height < outer.Y+outer.Height:
		point = geometry.Point{X: outer.Center().X, Y: (area.Y + area.Height + outer.Y + outer.Height) / 2}
		c.outsideApplicable = true
	}
	if c.outsideApplicable {
		c.touch(point)
		require(c.clicks == 1, "退让区域触摸错误命中内容")
	}
	c.passed = true
	c.save()
}

func (c *scenario) touch(point geometry.Point) {
	for _, kind := range []events.EventType{events.PointerDown, events.PointerUp} {
		must(c.host.DispatchEvent(events.PointerEvent{EventType: kind, PointerType: events.PointerTypeTouch, ID: 8101, Position: point}))
	}
}

func (c *scenario) tick() {
	if _, err := os.Stat(filepath.Join(c.dir, "stop")); err == nil {
		c.app.Quit()
		return
	}
	for _, root := range c.capture.Snapshot().Roots {
		if root.ID == "main" {
			c.backend = root.Backend
		}
	}
	if c.backend != "" {
		want := "Software"
		if painterName == "opengl" {
			want = "OpenGL"
		}
		require(c.backend == want, "实际后端不符合请求")
	}
	if !c.passed || c.backend == "" {
		require(time.Now().Before(c.deadline), "初始几何/输入验收超时")
	}
	if c.passed && !c.host.Visible() {
		if !c.backgroundRequested {
			c.backgroundRequested = true
			c.backgroundFrames = c.frames
			must(c.host.RequestPaint())
		}
		require(c.frames == c.backgroundFrames, "后台请求仍推进了绘制")
	}
	if c.backgroundRequested && c.host.Visible() && c.frames > c.backgroundFrames && c.layoutValid {
		c.resumed = true
	}
	c.save()
}

func (c *scenario) save() {
	data, err := json.MarshalIndent(struct {
		OS, Mode, Backend                               string
		Frames, Clicks                                  int
		Passed, OutsideApplicable, Stopped, LayoutValid bool
		Visible, Focused, BackgroundRequested, Resumed  bool
		BackgroundFrames                                int
		Records                                         []sample
	}{runtime.GOOS, viewMode, c.backend, c.frames, c.clicks, c.passed && c.backend != "" && c.layoutValid, c.outsideApplicable, c.stopped, c.layoutValid, c.host.Visible(), c.host.Focused(), c.backgroundRequested, c.resumed, c.backgroundFrames, c.records}, "", "  ")
	must(err)
	path := filepath.Join(c.dir, "report.json")
	must(os.WriteFile(path+".tmp", data, 0600))
	must(os.Rename(path+".tmp", path))
}
