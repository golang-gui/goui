//go:build android || ios

// 原生 SafeArea 窗口验收，不依赖 GUI、UI 或 DevServer。
// 环境：Android API29+ ARM64，或 iOS ARM64 Simulator/device；使用正式 cmd/goui 构建。
// 配置生成：GOUI_GENERATE_DIR=/tmp/goui-check go generate ./tests/window/platform/safe_area。
// 然后 goui build -config /tmp/goui-check/tests/window/platform/safe_area/goui.toml
// -target android/arm64 -package apk -o /tmp/safe-area.apk；iOS 使用 simulator/app。
// 配置的 main 指向本目录，id 为 org.golanggui.SafeArea，Android debuggable=true；
// -ldflags '-X main.painterName=software' 或 opengl 明确选择后端。
// 移动 OpenGL 后端要求 OpenGL ES3；只有 ES2 的设备使用 Software。
// 初始：蓝色完整绘制区，绿色建议摆放区，橙色斜线标出客户区边界。
// 报告写入 os.TempDir()/safe-area/report.json。
// 操作：读取初始报告；旋转；切后台并恢复；Android 私有模拟器切换系统栏显示。
// Android 15 竖屏下与设置应用分屏，再交换上下位置。每次等待窗口尺寸和报告稳定，
// 对照 dumpsys window windows 中本应用的 frame 和报告最新记录的 Size.PixelWidth、
// Size.PixelHeight。两者应逐像素相等，不能少掉顶部状态栏或底部导航栏的高度。
// 橙线应连续延伸到系统栏下方，允许系统图标和对比度遮罩覆盖。绿色区域只避让一次。
// 全屏后再次核对。软件和 OpenGL 后端分别验证。
// 预期：每个有效区域有限、非负且在客户区内；线程和尺寸与实际宿主一致；区域变化
// 必须产生 SafeAreaEvent 并推进新帧。仅区域改变时无需更换 surface generation。
// 静止期间不持续请求绘制，报告轮询不作为状态已经完成的保证；操作等待上限30秒。
// 蓝色背景保持完整，绿色区域跟随原生建议位置；不检查具体屏幕硬件形状。
// 副作用：仅自己的应用、窗口和报告。系统设置的外部变更须在私有设备上恢复。
// 退出：在报告目录创建 stop，验证销毁后查询 ErrUnavailable；或由系统终止应用。
// 复位：删除本应用报告并重新启动。60秒内未取得首次有效观察会失败。
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
)

var painterName = "software"

type observation struct {
	Area   geometry.Rectangle
	Size   events.SizeEvent
	Target platform.SurfaceState
	Event  string
}

type check struct {
	backend               platform.Platform
	loop                  platform.EventLoop
	window                platform.Window
	safe                  platform.WindowSafeArea
	painter               graphics.Painter
	actualPainter         string
	size                  events.SizeEvent
	area                  geometry.Rectangle
	dir                   string
	started               time.Time
	valid                 bool
	frames, notifications int
	records               []observation
	done                  chan struct{}
	stopped               bool
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	must(os.Setenv("GOUI_PLAT_PAINTER", painterName))
	c := &check{started: time.Now(), done: make(chan struct{})}
	var err error
	c.backend, err = platform.NewPlatform(platform.DefaultName(), "org.golanggui.SafeArea")
	must(err)
	c.loop, err = c.backend.NewEventLoop()
	must(err)
	source, ok := c.backend.(platform.WindowSource)
	if !ok {
		panic("缺少系统宿主")
	}
	must(source.SetWindowHandler(func(window platform.Window) platform.EventHandler {
		c.window = window
		c.safe, ok = window.(platform.WindowSafeArea)
		if !ok {
			panic("移动宿主未提供可选 SafeArea 能力")
		}
		c.dir = filepath.Join(os.TempDir(), "safe-area")
		must(os.MkdirAll(c.dir, 0700))
		go func() {
			ticker := time.NewTicker(100 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-c.done:
					return
				case <-ticker.C:
					c.loop.Post(c.tick)
				}
			}
		}()
		return c.event
	}))
	c.loop.Run()
	c.loop.Destroy()
}

func (c *check) event(event platform.Event) {
	if c.stopped {
		return
	}
	switch e := event.(type) {
	case events.SizeEvent:
		c.size = e
		c.observe("size")
	case events.SafeAreaEvent:
		c.notifications++
		c.observe("safe-area")
		must(c.window.RequestPaint())
	case events.PaintEvent:
		if !c.window.SurfaceState().Ready || c.size.Width <= 0 {
			return
		}
		c.observe("paint")
		if c.painter == nil {
			var err error
			c.painter, err = c.backend.NewPainter(c.window)
			must(err)
			want := "Software"
			if painterName == "opengl" {
				want = "OpenGL"
			}
			if c.painter.Name() != want {
				panic("实际绘制后端不符合请求")
			}
			c.actualPainter = c.painter.Name()
		}
		c.painter.Begin(c.size.PixelWidth, c.size.PixelHeight, c.size.PixelWidth/c.size.Width)
		c.painter.Clear(graphics.RGB(40, 80, 180))
		if c.valid {
			c.painter.FillRect(c.area, graphics.RGB(32, 160, 96))
		}
		// 四条边均穿过图案，区分客户区绘制与窗口装饰填充同色背景。
		w, h := c.size.Width, c.size.Height
		ink := graphics.RGB(255, 170, 40)
		c.painter.DrawLine(geometry.Point{X: w / 4}, geometry.Point{X: 3 * w / 4, Y: h}, 6, ink)
		c.painter.DrawLine(geometry.Point{Y: 3 * h / 4}, geometry.Point{X: w, Y: h / 4}, 6, ink)
		c.painter.End()
		c.frames++
		c.save()
	}
}

func (c *check) observe(kind string) {
	area, err := c.safe.SafeArea()
	if err != nil {
		if errors.Is(err, platform.ErrUnavailable) {
			c.valid = false
			return
		}
		panic(err)
	}
	for _, v := range []float32{area.X, area.Y, area.Width, area.Height} {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) || v < 0 {
			panic("建议区域包含非法数值")
		}
	}
	if c.size.Width <= 0 || c.size.Height <= 0 {
		return
	}
	// 原生返回及 SizeEvent 使用相同 DIP；容差仅覆盖 float32 端点运算。
	if area.X+area.Width > c.size.Width+0.001 || area.Y+area.Height > c.size.Height+0.001 {
		panic(fmt.Sprintf("建议区域超出客户区：%v / %v", area, c.size))
	}
	c.area, c.valid = area, true
	next := observation{area, c.size, c.window.SurfaceState(), kind}
	if len(c.records) == 0 || c.records[len(c.records)-1].Area != area || c.records[len(c.records)-1].Size != c.size || kind == "safe-area" {
		c.records = append(c.records, next)
	}
}

func (c *check) tick() {
	if c.stopped {
		return
	}
	if _, err := os.Stat(filepath.Join(c.dir, "stop")); err == nil {
		c.stopped = true
		close(c.done)
		if c.painter != nil {
			c.painter.Destroy()
		}
		c.window.Destroy()
		if _, err := c.safe.SafeArea(); !errors.Is(err, platform.ErrUnavailable) {
			panic("销毁后的 SafeArea 未报告不可用")
		}
		c.backend.Destroy()
		c.save()
		c.loop.Quit()
		return
	}
	if !c.valid && time.Since(c.started) > 60*time.Second {
		panic("60秒未取得有效安全区域")
	}
	c.save()
}

func (c *check) save() {
	data, err := json.MarshalIndent(struct {
		OS                    string
		Backend               string
		Valid                 bool
		Frames, Notifications int
		Records               []observation
		Stopped               bool
	}{runtime.GOOS, c.actualPainter, c.valid, c.frames, c.notifications, c.records, c.stopped}, "", "  ")
	must(err)
	path := filepath.Join(c.dir, "report.json")
	must(os.WriteFile(path+".tmp", data, 0600))
	must(os.Rename(path+".tmp", path))
}
