// 原生单次帧请求与空闲生命周期验收。
//
// 环境：桌面 Linux/X11、Windows、macOS；移动端 Android API29+、iOS15+。
// 启动：go run ./tests/window/platform/frame -auto；移动端用同目录 goui.toml 构建。
// 移动端验证 GLES 时增加构建参数 -ldflags "-X main.painterName=opengl"。
// 记录实际后端、缩放、显示模式；虚拟桌面/模拟器不能证明真实高刷或 VRR。
// 初始：色块连续改变。自动阶段每帧重复 RequestPaint，运行至少 600ms、6 帧，
// 然后停止请求；在有界安静观察后恢复。慢帧测试每 12 帧阻塞 35ms，不补播。
// -auto：两轮后输出 FRAME PASS 并退出；未加参数则继续，桌面点击客户区切换运行/空闲。
// 移动输入解码尚未接入；移动端创建/移除 pause 文件控制空闲，不宣称触摸验收。
// 人工：拖动尺寸、隐藏/恢复，移动到不同刷新率屏幕；移动端旋转、Home 后恢复。
// 逐项预期：持续变化、无卡死；空闲计数稳定；恢复继续；尺寸/表面代次更新；
// 销毁后无回调。帧间隔仅报告，不用单个 FPS 数字推断实际呈现或动态高刷。
// 自动失败有 10 秒上限。后台/恢复时应读取帧计数并结合原生可见性，不能只看截图。
// 副作用：原生窗口、终端日志、临时目录 frame.json；创建 stop 文件正常退出。
// 复位：重启。退出：关闭窗口、stop 文件或 -auto 完成；不会更改显示设置。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

// 移动打包入口没有命令行参数，以 linker 值选择同一公开后端配置。
var painterName string

func main() {
	runtime.LockOSThread()
	auto := flag.Bool("auto", false, "自动检查后退出")
	flag.Parse()
	if painterName != "" {
		must(os.Setenv("GOUI_PLAT_PAINTER", painterName))
	}
	p, err := platform.NewPlatform(platform.DefaultName(), "org.golanggui.Frame")
	must(err)
	defer p.Destroy()
	loop, err := p.NewEventLoop()
	must(err)
	defer loop.Destroy()
	directory, err := os.MkdirTemp("", "goui-frame-")
	must(err)
	if runtime.GOOS == "ios" {
		home, err := os.UserHomeDir()
		must(err)
		directory = filepath.Join(home, "Documents")
		must(os.MkdirAll(directory, 0700))
	}
	if runtime.GOOS == "android" {
		directory = os.TempDir()
	}
	fmt.Println("FRAME reports:", directory)
	var w platform.Window
	var painter graphics.Painter
	backendName := ""
	var size events.SizeEvent
	var samples []time.Duration
	var last, started time.Time
	frames, round, quietFrames := 0, 0, 0
	phase, visible := "starting", false
	verified, destroyed := false, false
	filePaused := false
	quit := func() {
		if destroyed {
			return
		}
		destroyed = true
		if painter != nil {
			painter.Destroy()
			painter = nil
		}
		if w != nil {
			w.Destroy()
		}
		loop.Quit()
	}
	report := func() {
		if w == nil {
			return
		}
		data, err := json.MarshalIndent(struct {
			Backend                      string
			Phase                        string
			Frames, Round                int
			Visible, Verified, Destroyed bool
			Generation                   uint64
			Width, Height                float32
		}{backendName, phase, frames, round, visible, verified, destroyed, w.SurfaceState().Generation, size.Width, size.Height}, "", "  ")
		must(err)
		must(os.WriteFile(filepath.Join(directory, "frame.json"), data, 0600))
	}
	request := func() { must(w.RequestPaint()); must(w.RequestPaint()) }
	begin := func() { round++; phase = "running"; started = time.Now(); last = time.Time{}; request() }
	var quiet func(time.Time)
	quiet = func(deadline time.Time) {
		time.AfterFunc(180*time.Millisecond, func() {
			loop.Post(func() {
				if destroyed {
					return
				}
				if frames != quietFrames {
					if time.Now().After(deadline) {
						panic("停止请求后无法进入空闲")
					}
					quietFrames = frames
					quiet(deadline)
					return
				}
				if round < 2 {
					begin()
					return
				}
				verified = true
				phase = "interactive"
				report()
				sorted := append([]time.Duration(nil), samples...)
				sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
				fmt.Printf("FRAME PASS OS=%s painter=%s scale=%g frames=%d intervals(min/median/max)=%v/%v/%v\n", runtime.GOOS, painter.Name(), size.PixelWidth/size.Width, frames, sorted[0], sorted[len(sorted)/2], sorted[len(sorted)-1])
				if *auto {
					quit()
				} else {
					request()
				}
			})
		})
	}
	handler := func(window platform.Window) events.EventHandler {
		w = window
		return func(event events.Event) {
			switch e := event.(type) {
			case events.SizeEvent:
				size = e
			case events.VisibilityEvent:
				visible = e.Visible
				report()
			case events.StateEvent:
				visible = e.State == platform.WindowStateNormal || e.State == platform.WindowStateMaximized || e.State == platform.WindowStateFullscreen
			case events.SurfaceEvent:
				report()
			case events.CloseEvent:
				quit()
			case events.DestroyEvent:
				if !destroyed {
					panic("意外销毁")
				}
			case events.PointerEvent:
				if e.EventType == events.PointerDown && verified {
					if phase == "interactive" {
						phase = "idle"
					} else {
						phase = "interactive"
						request()
					}
				}
			case events.PaintEvent:
				if destroyed {
					panic("销毁后仍有 Paint")
				}
				if size.PixelWidth <= 0 || size.PixelHeight <= 0 {
					return
				}
				if painter == nil {
					painter, err = p.NewPainter(w)
					must(err)
					backendName = painter.Name()
				}
				now := time.Now()
				frames++
				if !last.IsZero() && (phase == "running" || phase == "interactive") {
					samples = append(samples, now.Sub(last))
				}
				last = now
				painter.Begin(size.PixelWidth, size.PixelHeight, size.PixelWidth/size.Width)
				painter.Clear(graphics.RGB(240, 242, 245))
				painter.FillRect(graphics.Rect(float32(frames%100), 30, 80, 80), graphics.RGB(40, 120, 210))
				painter.End()
				if phase == "starting" {
					begin()
				} else if phase == "running" {
					if frames >= 6 && now.Sub(started) >= 600*time.Millisecond {
						phase = "quiet"
						quietFrames = frames
						quiet(time.Now().Add(2 * time.Second))
					} else {
						if frames%12 == 0 {
							time.Sleep(35 * time.Millisecond)
						}
						request()
					}
				} else if phase == "interactive" {
					request()
				}
			}
		}
	}
	if source, ok := p.(platform.WindowSource); ok {
		must(source.SetWindowHandler(handler))
	} else {
		// 初始尺寸事件可在 NewWindow 返回前同步到达。
		dispatch := handler(nil)
		w, err = p.NewWindow(geometry.Size{Width: 340, Height: 240}, dispatch, platform.WindowOptions{})
		must(err)
		defer func() { destroyed = true; w.Destroy() }()
		must(w.(platform.WindowManagement).SetTitle("GOUI native frames"))
		must(w.(platform.WindowManagement).Show())
	}
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		ticker := time.NewTicker(200 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				loop.Post(func() {
					if destroyed {
						return
					}
					if _, err := os.Stat(filepath.Join(directory, "stop")); err == nil {
						quit()
						report()
						return
					}
					if verified {
						_, err := os.Stat(filepath.Join(directory, "pause"))
						if err == nil && !filePaused {
							filePaused = true
							phase = "idle"
						} else if os.IsNotExist(err) && filePaused {
							filePaused = false
							phase = "interactive"
							request()
						}
					}
					report()
				})
			}
		}
	}()
	watchdog := time.AfterFunc(10*time.Second, func() {
		loop.Post(func() {
			if !verified {
				panic(fmt.Sprintf("原生帧请求未在上限内完成：phase=%s frames=%d visible=%v", phase, frames, visible))
			}
		})
	})
	defer watchdog.Stop()
	loop.Run()
	if !verified {
		panic("未完成两轮帧请求验证")
	}
	report()
}
