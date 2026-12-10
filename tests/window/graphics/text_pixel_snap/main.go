// TextLayout 整体原点的像素对齐及连续定位窗口验证。
//
// 环境：独立 Linux X11、Windows 或 macOS 桌面。启动：
// GOUI_PLAT_PAINTER=software GOUI_PIXEL_SNAP=auto go run ./tests/window/graphics/text_pixel_snap [-auto]
// 使用 opengl（Windows 另有 direct2d）、custom/none 和 GOUI_PLAT_SCALE=1/1.25/1.5/2 对照。
// 初始：Auto、None、Prefer 三排多行半透明文字，逻辑位移为零。
// 操作与逐项预期：
//  1. 启动时 TEXT PIXELS PASS 检查 1/1.25/1.5/2x 下的三种局部模式、纯平移、
//     等比缩放、旋转、非均匀缩放和裁剪。独立计算整体原点，与 None 原生绘制比较；
//     不比较跨平台字体金图。所有图像为预乘 RGBA8，同后端逐像素完全一致。
//  2. F6 每次增加 1/8 物理像素的共同 X/Y 位移。auto 下第一、三排按像素移动，
//     第二排连续采样；custom 下仅第三排对齐；none 下三排均连续定位。
//     字距、换行和行间关系保持；整数物理像素平移后整块文字应保持原有像素。
//  3. F9 复位。改变窗口大小后再次 F6，模式和内部排版不改变。
//     FRAME 日志报告实际后端、缩放、进程策略和步数，后端不得意外回退。
//
// -auto 在像素断言及两个原生帧后退出，45 秒超时或提前关闭均失败；不代替步骤 2
// 的桌面合成/运动观感验收。平台原生 Hinting/抗锯齿允许差异。
// 副作用：创建窗口和日志，不写文件、系统设置或剪贴板。重启复位；Esc/关闭退出。
package main

import (
	"bytes"
	"flag"
	"fmt"
	"image"
	"image/color"
	"log"
	"math"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/typography"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	auto := flag.Bool("auto", false, "完成像素断言和两个原生帧后退出")
	flag.Parse()
	plat, err := platform.NewPlatform(platform.DefaultName(), "org.golang-gui.TextPixelSnap")
	if err != nil {
		return err
	}
	defer plat.Destroy()
	loop, err := plat.NewEventLoop()
	if err != nil {
		return err
	}
	defer loop.Destroy()
	typo, err := plat.NewTypography()
	if err != nil {
		return err
	}
	defer typo.Destroy()
	text, err := typo.NewTextLayout("Agpq 0123 — fractional\nSecond line stays together", typography.TextFormat{
		Font: typography.FontInfo{Family: "sans", Size: 17.25}, TextColor: color.NRGBA{R: 30, G: 70, B: 160, A: 180},
	}, 350, 90)
	if err != nil {
		return err
	}
	defer text.Destroy()
	var captions []typography.TextLayout
	for _, name := range []string{"Auto", "None", "Prefer"} {
		caption, err := typo.NewTextLayout(name, typography.TextFormat{Font: typography.FontInfo{Family: "sans", Size: 15}, TextColor: color.Black}, 100, 30)
		if err != nil {
			return err
		}
		defer caption.Destroy()
		captions = append(captions, caption)
	}
	var win platform.Window
	var p graphics.Painter
	var size events.SizeEvent
	var failure error
	frames, step := 0, 0
	paint := func() {
		if p == nil || size.Width <= 0 || failure != nil {
			return
		}
		if frames == 0 {
			if requested := os.Getenv("GOUI_PLAT_PAINTER"); requested != "" && !strings.EqualFold(requested, p.Name()) {
				failure = fmt.Errorf("后端回退：请求 %s，实际 %s", requested, p.Name())
			} else {
				failure = checkPixels(p, text)
			}
			if failure != nil {
				loop.Quit()
				return
			}
		}
		scale := size.PixelWidth / size.Width
		p.Begin(size.PixelWidth, size.PixelHeight, scale)
		p.Clear(graphics.RGB(250, 250, 250))
		for row, mode := range []graphics.PixelSnapMode{graphics.PixelSnapAuto, graphics.PixelSnapNone, graphics.PixelSnapPrefer} {
			p.SetTransform(geometry.Identity())
			p.SetPixelSnap(graphics.PixelSnapAuto)
			p.DrawTextLayout(geometry.Point{X: 20, Y: 24 + float32(row)*110}, captions[row])
			p.SetTransform(geometry.Translate(130, 24+float32(row)*110))
			p.SetPixelSnap(mode)
			p.DrawTextLayout(geometry.Point{X: float32(step) / (8 * scale), Y: float32(step) / (8 * scale)}, text)
		}
		p.End()
		frames++
		fmt.Printf("FRAME OS=%s painter=%s scale=%g process=%s step=%d frame=%d\n", runtime.GOOS, p.Name(), scale, os.Getenv("GOUI_PIXEL_SNAP"), step, frames)
		if *auto {
			if frames >= 2 {
				loop.Post(loop.Quit)
			} else {
				loop.Post(func() { failure = win.RequestPaint() })
			}
		}
	}
	win, err = plat.NewWindow(geometry.Size{Width: 560, Height: 370}, func(event platform.Event) {
		switch e := event.(type) {
		case events.SizeEvent:
			size = e
		case events.PaintEvent:
			paint()
		case events.CloseEvent:
			loop.Quit()
		case events.KeyEvent:
			if e.EventType != events.KeyDown {
				return
			}
			switch e.Key {
			case events.KeyF6:
				step++
			case events.KeyF9:
				step = 0
			case events.KeyEscape:
				loop.Quit()
			}
			failure = win.RequestPaint()
		}
	}, platform.WindowOptions{Chrome: platform.WindowChromeNative})
	if err != nil {
		return err
	}
	defer win.Destroy()
	if err := win.(platform.WindowManagement).SetTitle("GOUI Text PixelSnap | F6 step | F9 reset"); err != nil {
		return err
	}
	p, err = plat.NewPainter(win)
	if err != nil {
		return err
	}
	defer p.Destroy()
	if err := win.(platform.WindowManagement).Show(); err != nil {
		return err
	}
	if *auto {
		timer := time.AfterFunc(45*time.Second, func() {
			loop.Post(func() { failure = fmt.Errorf("等待窗口验证超时"); loop.Quit() })
		})
		defer timer.Stop()
	}
	loop.Run()
	if failure != nil {
		return failure
	}
	if *auto && frames < 2 {
		return fmt.Errorf("窗口在两个原生帧完成前关闭")
	}
	return nil
}

func checkPixels(p graphics.Painter, text typography.TextLayout) error {
	w, h := text.MeasureSize()
	deadline := time.Now().Add(40 * time.Second)
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, linear := range []geometry.Transform{geometry.Identity(), geometry.Scale(1.5, 1.5), geometry.Rotate(13), geometry.Scale(1.5, .75)} {
			transform := geometry.Translate(24.25/scale, 20.375/scale).Multiply(linear)
			for _, clipped := range []bool{false, true} {
				var firstContinuous []byte
				for _, phase := range []float32{0, .125, .75} {
					for _, mode := range []graphics.PixelSnapMode{graphics.PixelSnapAuto, graphics.PixelSnapNone, graphics.PixelSnapPrefer} {
						origin := geometry.Point{X: (.125 + phase) / scale, Y: (.125 + phase) / scale}
						want := origin
						process := os.Getenv("GOUI_PIXEL_SNAP")
						enabled := process != "none" && (mode == graphics.PixelSnapPrefer || mode == graphics.PixelSnapAuto && process != "custom")
						if enabled && linear.A11 > 0 && linear.A11 == linear.A22 && linear.A12 == 0 && linear.A21 == 0 {
							device := transform.TransformPoint(origin)
							want.X = float32((math.Floor(float64(device.X*scale)+.5)/float64(scale) - float64(transform.TX)) / float64(transform.A11))
							want.Y = float32((math.Floor(float64(device.Y*scale)+.5)/float64(scale) - float64(transform.TY)) / float64(transform.A22))
						}
						var actual image.Image
						for _, reference := range []bool{false, true} {
							img, err := p.RenderImage(420, 240, scale, func() {
								p.SetTransform(transform)
								p.SetPixelSnap(mode)
								at := origin
								if reference {
									p.SetPixelSnap(graphics.PixelSnapNone)
									at = want
								}
								if clipped {
									p.SetClipRect(graphics.Rect(30/scale, 24/scale, 180/scale, 65/scale))
								}
								p.DrawTextLayout(at, text)
							})
							if err != nil {
								return err
							}
							if !reference {
								actual = img
								continue
							}
							a := graphics.CopyToBitmap(actual, graphics.PixelFormatRGBA, nil).Pixels
							b := graphics.CopyToBitmap(img, graphics.PixelFormatRGBA, nil).Pixels
							if !bytes.Equal(a, b) {
								return fmt.Errorf("整体定位错误：scale=%g mode=%d transform=%v clip=%t phase=%g", scale, mode, linear, clipped, phase)
							}
							if mode == graphics.PixelSnapNone {
								if phase == 0 {
									firstContinuous = a
								} else if phase == .125 && bytes.Equal(firstContinuous, a) {
									return fmt.Errorf("None 仍在隐式量化：scale=%g transform=%v clip=%t", scale, linear, clipped)
								}
							}
						}
						if time.Now().After(deadline) {
							return fmt.Errorf("文字像素验证超时")
						}
					}
				}
			}
		}
	}
	if width, height := text.MeasureSize(); width != w || height != h {
		return fmt.Errorf("绘制修改排版尺寸：%g×%g -> %g×%g", w, h, width, height)
	}
	fmt.Printf("TEXT PIXELS PASS OS=%s painter=%s process=%s\n", runtime.GOOS, p.Name(), os.Getenv("GOUI_PIXEL_SNAP"))
	return nil
}
