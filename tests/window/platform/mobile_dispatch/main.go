//go:build android || ios

// 移动平台原生 UI 主线程验收，不依赖桌面、GUI/UI 或测试 C/Objective-C 宿主。
// 环境：Android API29+ ARM64；iOS ARM64 Simulator/device。启动、操作、逐项预期、
// 差异和复位见 README.md。通过 cmd/goui 构建，默认优先 OpenGL ES，支持显式 Software。
// 初始：多语言文字、绿色块和蓝色图片。线程错误或资源创建失败立即 panic。
// 周期投递仅为验收负载，不作为生产帧调度。触摸显示标记并记录序列；IME、Popup 不属于本例范围。
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/typography"
)

// 空值验证平台默认选择；显式后端通过 -ldflags '-X main.painterName=software' 指定。
// 降级验收可另设 -X main.expectedPainter=Software，平台请求保持空值。
var painterName string
var expectedPainter string

type application struct {
	backend                                               platform.Platform
	loop                                                  platform.EventLoop
	window                                                platform.Window
	text                                                  typography.Context
	layout                                                typography.TextLayout
	painter                                               graphics.Painter
	actualPainter                                         string
	image                                                 graphics.Image
	dir                                                   string
	nonce                                                 int64
	startup                                               uint64
	ui                                                    uint64
	size                                                  events.SizeEvent
	frames                                                int
	posts                                                 int
	lost                                                  int
	visible                                               bool
	focused                                               bool
	stopped                                               bool
	gc                                                    bool
	deliveries                                            int
	touches                                               map[events.PointerID]geometry.Point
	touchTrace                                            []events.PointerEvent
	touchDown, touchMove, touchUp, touchCancel, touchPeak int
	done                                                  chan struct{}
	exited                                                atomic.Bool
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	if mainThread() {
		panic("启动入口不应阻塞原生 UI 主线程")
	}
	if painterName != "" {
		must(os.Setenv("GOUI_PLAT_PAINTER", painterName))
	} else {
		painterName = os.Getenv("GOUI_PLAT_PAINTER")
	}
	a := &application{nonce: time.Now().UnixNano(), startup: threadID(), done: make(chan struct{})}
	a.dir = reportDirectory()
	must(os.MkdirAll(a.dir, 0700))
	var err error
	a.backend, err = platform.NewPlatform(platform.DefaultName(), "org.golanggui.MobileDispatch")
	must(err)
	a.loop, err = a.backend.NewEventLoop()
	must(err)
	source, ok := a.backend.(platform.WindowSource)
	if !ok {
		panic("移动平台缺少系统宿主交付能力")
	}
	must(source.SetWindowHandler(a.start))
	if _, err := a.backend.NewWindow(geometry.Size{Width: 320, Height: 480}, nil, platform.WindowOptions{}); !errors.Is(err, platform.ErrUnsupported) {
		panic(fmt.Sprintf("系统宿主交付模式仍接受 NewWindow：%v", err))
	}
	a.loop.Run()
	a.loop.Destroy()
	if !a.exited.Load() {
		panic("Run 在原生停止回调返回前结束")
	}
	write(filepath.Join(a.dir, "completed.json"), map[string]any{
		"nonce": a.nonce, "callbackReturned": true, "frames": a.frames,
	})
}

func (a *application) checkThread() {
	if !mainThread() || threadID() == a.startup || (a.ui != 0 && a.ui != threadID()) {
		panic("GUI 操作没有归属原生 UI 主线程")
	}
	a.ui = threadID()
}

func (a *application) start(window platform.Window) platform.EventHandler {
	a.checkThread()
	a.deliveries++
	if a.deliveries != 1 {
		panic("同一逻辑宿主被重复交付")
	}
	a.window = window
	// 默认 GPU 的目标就绪检查不能把首次 Scene 到达前的状态当成降级原因。
	if runtime.GOOS == "ios" && painterName == "" && !window.SurfaceState().Ready {
		early, err := a.backend.NewPainter(window)
		if early != nil {
			early.Destroy()
		}
		if early != nil || !errors.Is(err, platform.ErrUnavailable) {
			panic("iOS 默认后端在目标就绪前未报告暂不可用")
		}
	}
	must(os.Setenv("GOUI_PLAT_PAINTER", "unknown"))
	rejected, rejectedErr := a.backend.NewPainter(window)
	must(os.Setenv("GOUI_PLAT_PAINTER", painterName))
	if rejected != nil {
		rejected.Destroy()
	}
	if rejected != nil || !errors.Is(rejectedErr, platform.ErrUnsupported) {
		panic("未知后端请求被误当成自动选择")
	}
	var err error
	a.text, err = a.backend.NewTypography()
	must(err)
	a.layout, err = a.text.NewTextLayout("GOUI native UI thread\n中文 日本語 한국어 العربية", typography.TextFormat{
		Font: typography.FontInfo{Size: 18}, TextColor: color.RGBA{R: 24, G: 40, B: 56, A: 255}, WrapMode: typography.WrapWordChar,
	}, 320, 100)
	must(err)
	if _, managed := a.window.(platform.WindowManagement); managed {
		panic("系统宿主不应伪造窗口管理能力")
	}
	// 更换交付函数不得重新交付已有宿主，也不得更换现有事件处理函数。
	source := a.backend.(platform.WindowSource)
	must(source.SetWindowHandler(func(platform.Window) platform.EventHandler {
		panic("重复交付现有宿主")
	}))
	a.save()
	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-a.done:
				return
			case <-ticker.C:
				a.loop.Post(a.tick)
			}
		}
	}()
	return a.event
}

func (a *application) event(event platform.Event) {
	a.checkThread()
	if a.stopped {
		return
	}
	switch e := event.(type) {
	case events.PointerFrameEvent:
		for _, point := range e.Points {
			a.event(point)
		}
		return
	case events.PointerEvent:
		if e.PointerType != events.PointerTypeTouch || e.ID == 0 || e.Button != events.PointerButtonNone || e.Buttons != 0 {
			panic("原生触摸来源或按钮错误")
		}
		if a.touches == nil {
			a.touches = make(map[events.PointerID]geometry.Point)
		}
		_, active := a.touches[e.ID]
		switch e.EventType {
		case events.PointerDown:
			if active {
				panic("触摸重复 Down")
			}
			a.touchDown++
			a.touches[e.ID] = e.Position
		case events.PointerMove:
			if !active {
				panic("触摸 Move 缺少 Down")
			}
			a.touchMove++
			a.touches[e.ID] = e.Position
		case events.PointerUp, events.PointerCancel:
			if !active {
				panic("触摸重复结束或缺少 Down")
			}
			if e.EventType == events.PointerUp {
				a.touchUp++
			} else {
				a.touchCancel++
			}
			delete(a.touches, e.ID)
		default:
			panic("触摸产生鼠标 Enter/Leave")
		}
		a.touchPeak = max(a.touchPeak, len(a.touches))
		a.touchTrace = append(a.touchTrace, e)
		if len(a.touchTrace) > 40 {
			a.touchTrace = a.touchTrace[len(a.touchTrace)-40:]
		}
		must(a.window.RequestPaint())
	case events.SizeEvent:
		a.size = e
		a.layout.SetSize(max(1, e.Width-32), 100)
	case events.VisibilityEvent:
		a.visible = e.Visible
	case events.FocusEvent:
		a.focused = e.Focused
	case events.SurfaceEvent:
		if !e.State.Ready {
			a.lost++
		}
	case events.PaintEvent:
		a.paint()
	}
	a.save()
}

func (a *application) paint() {
	if a.size.Width <= 0 || !a.window.SurfaceState().Ready {
		panic("绘制先于有效尺寸或原生目标")
	}
	if a.painter == nil {
		var err error
		a.painter, err = a.backend.NewPainter(a.window)
		must(err)
		wantName := "Software"
		if painterName == "" || painterName == "opengl" {
			wantName = "OpenGL"
		}
		if expectedPainter != "" {
			wantName = expectedPainter
		}
		a.actualPainter = a.painter.Name()
		if a.painter.Name() != wantName {
			panic(fmt.Sprintf("实际绘制后端为 %s，期望 %s", a.painter.Name(), wantName))
		}
		pixels := image.NewRGBA(image.Rect(0, 0, 8, 8))
		for y := range 8 {
			for x := range 8 {
				pixels.SetRGBA(x, y, color.RGBA{R: 48, G: 128, B: 224, A: 255})
			}
		}
		a.image, err = a.painter.NewImage(pixels)
		must(err)
	}
	a.painter.Begin(a.size.PixelWidth, a.size.PixelHeight, a.size.PixelWidth/a.size.Width)
	a.painter.Clear(graphics.RGB(244, 247, 250))
	a.painter.DrawTextLayout(graphics.Point{X: 16, Y: 40}, a.layout)
	a.painter.FillRect(graphics.Rect(16, 150, 100, 60), graphics.RGB(32, 144, 96))
	a.painter.DrawImage(graphics.Rect(136, 150, 60, 60), a.image)
	for _, p := range a.touches {
		a.painter.FillRect(graphics.Rect(p.X-8, p.Y-8, 16, 16), graphics.RGB(240, 64, 96))
	}
	a.painter.End()
	a.frames++
}

func (a *application) tick() {
	a.checkThread()
	if _, err := os.Stat(filepath.Join(a.dir, "stop")); err == nil {
		a.stop()
		return
	}
	a.posts++
	if a.frames > 0 && !a.gc {
		runtime.GC()
		a.checkThread()
		a.gc = true
	}
	must(a.window.RequestPaint())
	a.save()
}

func (a *application) stop() {
	a.checkThread()
	a.stopped = true
	defer a.exited.Store(true)
	close(a.done)
	if a.image != nil {
		a.image.Destroy()
	}
	if a.painter != nil {
		a.painter.Destroy()
	}
	a.layout.Destroy()
	a.text.Destroy()
	a.window.Destroy()
	invalid, invalidErr := a.backend.NewPainter(a.window)
	if invalid != nil {
		invalid.Destroy()
	}
	if invalid != nil || !errors.Is(invalidErr, platform.ErrUnavailable) {
		panic("已销毁的宿主仍接受新 Painter")
	}
	a.backend.Destroy()
	a.save()
	a.loop.Quit()
}

func (a *application) save() {
	write(filepath.Join(a.dir, "dispatch.json"), map[string]any{
		"nonce": a.nonce, "startupThread": a.startup, "uiThread": a.ui, "mainThread": mainThread(),
		"frames": a.frames, "posts": a.posts, "lost": a.lost, "visible": a.visible, "stopped": a.stopped,
		"surface": a.window.SurfaceState(), "size": a.size, "painter": painterName, "backend": a.actualPainter,
		"touchDown": a.touchDown, "touchMove": a.touchMove, "touchUp": a.touchUp, "touchCancel": a.touchCancel, "touchPeak": a.touchPeak, "touchActive": len(a.touches), "touchTrace": a.touchTrace,
		"gc": a.gc, "deliveries": a.deliveries, "focused": a.focused,
	})
}

func write(path string, value any) {
	data, err := json.MarshalIndent(value, "", "  ")
	must(err)
	must(os.WriteFile(path+".tmp", data, 0600))
	must(os.Rename(path+".tmp", path))
}
