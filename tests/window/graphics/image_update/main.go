// Image.Update 帧内时序及原生像素验收。
//
// 环境：Linux X11、Windows 或 macOS 桌面；记录实际后端和缩放。
// 启动：go run ./tests/window/graphics/image_update [-auto]
// GOUI_PLAT_PAINTER=software/opengl，Windows 另可 direct2d；GOUI_PLAT_SCALE=1/2。
// 用 GOUI_PIXEL_SNAP=auto/custom/none 分别启动，检查进程默认策略及显式覆盖。
// 初始：自动执行 1x/1.5x/2x 离屏断言；窗口左侧蓝色或红色半透明块，右侧绿色块。
// 操作与预期：
//  1. 检查 PIXELS PASS：首次绘制前允许连续更新，绘制后更新被拒绝；拒绝不破坏
//     先前绘制，另一张图仍能更新，源像素随后改变不会影响已上传内容。
//  2. 点击窗口或按空格，两侧色块保持位置，左侧红蓝切换，右侧保持绿色；每帧输出
//     FRAME PASS。更新发生在 Begin/End 内，不能出现 context 丢失、崩溃或消失。
//  3. 以各后端和 1x/2x 重启；透明合成、Transform、clip 由离屏像素断言核验。
//     SAMPLING PASS 独立检查 1x/1.25x/1.5x/2x 整数与小数定位的图片缩放中间值；
//     下方两条非 1:1 黑白渐变保留 .25 DIP 位移；
//     两条均保留线性过滤，不能因整数定位变成硬边。
//     ONE-TO-ONE PASS 在相同缩放下检查原尺寸图片的 .21875／半像素偏移，
//     起点应对齐物理像素，源像素、尺寸及透明合成保持，clip 外内容不改变。
//     SCALED ORIGIN PASS 检查缩放与小数尺寸图片的连续定位、宽高保持、
//     线性过滤、预乘透明合成、clip 和显式关闭对齐。
//     PIXEL MAPPING PASS 检查纯平移 1:1、非 1:1、用户 Scale(2) 及显式关闭。
//     DEFAULT SNAP PASS 检查普通帧前后离屏绘制的启动默认值、局部覆盖、
//     图片与矩形的覆盖率；none 下 SnapRect 返回原始值，PixelScale/Transform/clip 不变。
//     ONE-TO-ONE 的锐利源像素检查使用 Prefer；none 下直接提供整数物理起点。
//     POLICY LIFETIME PASS 修改本进程环境后，已有 Painter 的普通帧、离屏绘制和
//     SnapRect 保持创建时策略；新建 Painter 使用新策略，检查后恢复原环境。
//     -auto 在两个原生帧提交及其间离屏检查后退出，不代替步骤 2 的视觉验收。
//
// 平台差异：窗口装饰使用原生样式；不依赖透明窗口或桌面合成器。
// 副作用：创建窗口与日志，不写文件、设置或剪贴板。重新启动复位；Escape/关闭退出。
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"log"
	"math"
	"os"
	"runtime"
	"strings"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
)

func main() {
	if err := run(); err != nil {
		log.Fatal("FAIL: ", err)
	}
}

func run() error {
	auto := flag.Bool("auto", false, "完成像素断言及两个原生帧后退出")
	flag.Parse()
	plat, err := platform.NewPlatform(platform.DefaultName(), "org.golang-gui.ImageUpdate")
	if err != nil {
		return err
	}
	defer plat.Destroy()
	loop, err := plat.NewEventLoop()
	if err != nil {
		return err
	}
	defer loop.Destroy()
	var win platform.Window
	var p graphics.Painter
	var size events.SizeEvent
	var failure error
	var a, b, gradient graphics.Image
	frames := 0
	paint := func() {
		if p == nil || size.Width <= 0 || failure != nil {
			return
		}
		if frames == 0 {
			if failure = checkPixels(p); failure != nil {
				loop.Quit()
				return
			}
		}
		p.Begin(size.PixelWidth, size.PixelHeight, size.PixelWidth/size.Width)
		func() {
			defer p.End()
			p.Clear(graphics.RGB(240, 240, 240))
			ink := color.NRGBA{B: 255, A: 128}
			if frames%2 != 0 {
				ink = color.NRGBA{R: 255, A: 128}
			}
			if failure = a.Update(solid(ink)); failure != nil {
				return
			}
			p.DrawImage(graphics.Rect(20, 20, 180, 120), a)
			// 即使另一幅图片在 A 绘制之后更新，也不解除当前 GL context。
			if failure = b.Update(solid(color.NRGBA{G: 180, A: 255})); failure != nil {
				return
			}
			p.DrawImage(graphics.Rect(220, 20, 180, 120), b)
			p.DrawImage(graphics.Rect(20, 160, 360, 32), gradient)
			p.SetPixelSnap(graphics.PixelSnapNone)
			p.DrawImage(graphics.Rect(20.25, 208, 360, 32), gradient)
			p.SetPixelSnap(graphics.PixelSnapPrefer)
			failure = rejected(a, solid(ink))
		}()
		if failure != nil {
			loop.Quit()
			return
		}
		frames++
		fmt.Printf("FRAME PASS OS=%s painter=%s scale=%g frame=%d\n", runtime.GOOS, p.Name(), size.PixelWidth/size.Width, frames)
		if frames == 1 {
			// 普通帧之后插入离屏帧，下一普通帧仍能更新相同资源。
			if failure = checkPixels(p); failure != nil {
				loop.Quit()
				return
			}
		}
		if *auto {
			if frames >= 2 {
				loop.Post(loop.Quit)
			} else {
				loop.Post(func() { failure = win.RequestPaint() })
			}
		}
	}
	win, err = plat.NewWindow(geometry.Size{Width: 420, Height: 270}, func(event platform.Event) {
		switch e := event.(type) {
		case events.SizeEvent:
			size = e
		case events.PaintEvent:
			paint()
		case events.CloseEvent:
			loop.Quit()
		case events.KeyEvent:
			if e.Key == events.KeyEscape {
				loop.Quit()
			}
			if e.Key == events.KeySpace {
				_ = win.RequestPaint()
			}
		case events.PointerEvent:
			if e.EventType == events.PointerDown && win != nil {
				_ = win.RequestPaint()
			}
		}
	}, platform.WindowOptions{})
	if err != nil {
		return err
	}
	defer win.Destroy()
	_ = win.(platform.WindowManagement).SetTitle("GOUI Image.Update")
	p, err = plat.NewPainter(win)
	if err != nil {
		return err
	}
	defer p.Destroy()
	if err := checkPainterPolicyLifetime(plat, p.Name()); err != nil {
		return err
	}
	a, err = p.NewImage(solid(color.NRGBA{}))
	if err != nil {
		return err
	}
	defer a.Destroy()
	b, err = p.NewImage(solid(color.NRGBA{}))
	if err != nil {
		return err
	}
	defer b.Destroy()
	gradient, err = p.NewImage(samplingSource())
	if err != nil {
		return err
	}
	defer gradient.Destroy()
	if err = win.(platform.WindowManagement).Show(); err != nil {
		return err
	}
	loop.Run()
	if failure != nil {
		return failure
	}
	if frames < 2 {
		return fmt.Errorf("only %d native frames submitted, want at least 2", frames)
	}
	fmt.Println("IMAGE UPDATE PASS")
	return nil
}

func solid(ink color.NRGBA) *image.NRGBA {
	// 非零原点及带父图 stride 的图片，覆盖上传快照和格式转换。
	parent := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	src := parent.SubImage(image.Rect(2, 3, 4, 5)).(*image.NRGBA)
	for y := 3; y < 5; y++ {
		for x := 2; x < 4; x++ {
			src.SetNRGBA(x, y, ink)
		}
	}
	return src
}

func rejected(img graphics.Image, src image.Image) (err error) {
	defer func() {
		if value := recover(); value != nil {
			if !strings.Contains(fmt.Sprint(value), "update image after DrawImage") {
				err = fmt.Errorf("unexpected panic: %v", value)
			}
		} else {
			err = fmt.Errorf("update after DrawImage did not panic")
		}
	}()
	_ = img.Update(src)
	return nil
}

func checkPainterPolicyLifetime(plat platform.Platform, backend string) error {
	original, present := os.LookupEnv("GOUI_PIXEL_SNAP")
	defer func() {
		if present {
			_ = os.Setenv("GOUI_PIXEL_SNAP", original)
		} else {
			_ = os.Unsetenv("GOUI_PIXEL_SNAP")
		}
	}()
	create := func() (graphics.Painter, func(), error) {
		win, err := plat.NewWindow(geometry.Size{Width: 32, Height: 32}, func(platform.Event) {}, platform.WindowOptions{})
		if err != nil {
			return nil, nil, err
		}
		painter, err := plat.NewPainter(win)
		if err != nil {
			win.Destroy()
			return nil, nil, err
		}
		return painter, func() { painter.Destroy(); win.Destroy() }, nil
	}
	for _, policy := range []string{"auto", "custom", "none"} {
		if err := func() error {
			if err := os.Setenv("GOUI_PIXEL_SNAP", policy); err != nil {
				return err
			}
			painter, destroy, err := create()
			if err != nil {
				return err
			}
			defer destroy()
			if painter.Name() != backend {
				return fmt.Errorf("策略检查后端回退：期望 %s，实际 %s", backend, painter.Name())
			}
			changed := "none"
			if policy == "none" {
				changed = "auto"
			}
			if err := os.Setenv("GOUI_PIXEL_SNAP", changed); err != nil {
				return err
			}
			rect := geometry.Rect(4.25, 4.25, 8, 8)
			want := geometry.Rect(4, 4, 8, 8)
			if policy == "none" {
				want = rect
			}
			for range 2 {
				painter.Begin(32, 32, 1)
				got := painter.SnapRect(rect)
				painter.End()
				if got != want {
					return fmt.Errorf("已有 %s Painter 普通帧策略被环境改变：%v，预期 %v", policy, got, want)
				}
			}
			img, err := painter.RenderImage(32, 32, 1, func() { painter.FillRect(rect, graphics.RGB(255, 255, 255)) })
			if err != nil {
				return err
			}
			wantChannel := uint32(191)
			if policy == "auto" {
				wantChannel = 255
			}
			r, g, b, a := img.At(8, 4).RGBA()
			for _, channel := range []uint32{r, g, b, a} {
				if math.Abs(float64(int(channel>>8)-int(wantChannel))) > 1 {
					return fmt.Errorf("已有 %s Painter 离屏策略被环境改变：通道=%d，预期 %d", policy, channel>>8, wantChannel)
				}
			}
			newer, destroyNewer, err := create()
			if err != nil {
				return err
			}
			defer destroyNewer()
			_, err = newer.RenderImage(32, 32, 1, func() { want = newer.SnapRect(rect) })
			if err != nil {
				return err
			}
			expected := rect
			if changed == "auto" {
				expected = geometry.Rect(4, 4, 8, 8)
			}
			if want != expected {
				return fmt.Errorf("新 Painter 未使用 %s：%v，预期 %v", changed, want, expected)
			}
			return nil
		}(); err != nil {
			return err
		}
	}
	fmt.Println("POLICY LIFETIME PASS", backend)
	return nil
}

func checkPixels(p graphics.Painter) error {
	if err := checkPixelSnapDefault(p); err != nil {
		return err
	}
	a, err := p.NewImage(solid(color.NRGBA{}))
	if err != nil {
		return err
	}
	defer a.Destroy()
	b, err := p.NewImage(solid(color.NRGBA{}))
	if err != nil {
		return err
	}
	defer b.Destroy()
	for _, scale := range []float32{1, 1.5, 2} {
		for frame := 0; frame < 2; frame++ {
			var failure error
			result, err := p.RenderImage(48, 32, scale, func() {
				p.Clear(graphics.Color{})
				p.DrawImage(graphics.Rect(0, 0, 0, 16), a)
				if err := a.Update(image.NewRGBA(image.Rect(0, 0, 3, 2))); err == nil {
					failure = fmt.Errorf("resized update accepted")
					return
				}
				if err := a.Update(nil); err == nil {
					failure = fmt.Errorf("nil update accepted")
					return
				}
				if failure = a.Update(solid(color.NRGBA{R: 255, A: 255})); failure != nil {
					return
				}
				src := solid(color.NRGBA{B: 255, A: 128})
				if failure = a.Update(src); failure != nil {
					return
				}
				for i := range src.Pix {
					src.Pix[i] = 0
				}
				p.SetClipRect(graphics.Rect(2, 2, 10, 10))
				p.DrawImage(graphics.Rect(0, 0, 16, 16), a)
				if failure = rejected(a, solid(color.NRGBA{R: 255, A: 255})); failure != nil {
					return
				}
				if failure = b.Update(solid(color.NRGBA{G: 180, A: 255})); failure != nil {
					return
				}
				p.SetClipRect(graphics.Rectangle{})
				p.SetTransform(geometry.Translate(16, 0))
				p.DrawImage(graphics.Rect(0, 0, 8, 8), b)
			})
			if err != nil {
				return err
			}
			if failure != nil {
				return failure
			}
			// 采样均远离边缘；预乘 8 位通道只允许格式转换/合成的一次量化误差。
			for _, sample := range []struct {
				x, y float32
				want color.RGBA
			}{
				{6, 6, color.RGBA{B: 128, A: 128}}, {1, 6, color.RGBA{}}, {14, 6, color.RGBA{}},
				{20, 4, color.RGBA{G: 180, A: 255}},
			} {
				r, g, b, a := result.At(int(sample.x*scale), int(sample.y*scale)).RGBA()
				got := color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(a >> 8)}
				for i, v := range [4]uint8{got.R, got.G, got.B, got.A} {
					want := [4]uint8{sample.want.R, sample.want.G, sample.want.B, sample.want.A}[i]
					if abs(int(v)-int(want)) > 1 {
						return fmt.Errorf("scale=%g frame=%d at(%g,%g)=%v want=%v", scale, frame, sample.x, sample.y, got, sample.want)
					}
				}
			}
			if err := a.Update(solid(color.NRGBA{})); err != nil {
				return err
			}
		}
	}
	fmt.Printf("PIXELS PASS painter=%s scales=1,1.5,2\n", p.Name())
	if err := checkSampling(p); err != nil {
		return err
	}
	if err := checkOneToOne(p); err != nil {
		return err
	}
	if err := checkScaledOrigins(p); err != nil {
		return err
	}
	return checkPixelMapping(p)
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func samplingSource() image.Image {
	src := image.NewRGBA(image.Rect(0, 0, 2, 1))
	src.SetRGBA(0, 0, color.RGBA{A: 255})
	src.SetRGBA(1, 0, color.RGBA{255, 255, 255, 255})
	return src
}

func checkSampling(p graphics.Painter) error {
	im, err := p.NewImage(samplingSource())
	if err != nil {
		return err
	}
	defer im.Destroy()
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, offset := range []float32{0, .25} {
			result, err := p.RenderImage(40, 12, scale, func() {
				p.Clear(graphics.Color{})
				// 原始小数采样独立于默认对齐策略。
				p.SetPixelSnap(graphics.PixelSnapNone)
				p.DrawImage(graphics.Rect(offset, 0, 32, 8), im)
			})
			if err != nil {
				return err
			}
			x, y := int(16*scale), int(4*scale)
			// 独立像素中心映射；预乘 sRGB 通道插值，2级误差覆盖 GPU 纹理插值和量化。
			weight := ((float64(x)+.5)/float64(scale)-float64(offset))/16 - .5
			want := int(weight*255 + .5)
			r, g, b, a := result.At(x, y).RGBA()
			if abs(int(r>>8)-want) > 2 || abs(int(g>>8)-want) > 2 || abs(int(b>>8)-want) > 2 || a != 65535 {
				return fmt.Errorf("sampling scale=%g offset=%g got=%d,%d,%d,%d want=%d", scale, offset, r>>8, g>>8, b>>8, a>>8, want)
			}
		}
	}
	fmt.Printf("SAMPLING PASS painter=%s scales=1,1.25,1.5,2\n", p.Name())
	return nil
}

func checkOneToOne(p graphics.Painter) error {
	src := image.NewRGBA(image.Rect(3, 4, 5, 6))
	colors := [4]color.RGBA{{R: 43, A: 57}, {G: 127, A: 128}, {B: 255, A: 255}, {}}
	for i, c := range colors {
		src.SetRGBA(3+i%2, 4+i/2, c)
	}
	im, err := p.NewImage(src)
	if err != nil {
		return err
	}
	defer im.Destroy()
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, phase := range []float32{.21875, .5, -.5} {
			for _, clipped := range []bool{false, true} {
				for _, matte := range []color.RGBA{{}, {R: 20, G: 40, B: 60, A: 255}} {
					transform := geometry.Translate(.37, -.13)
					result, err := p.RenderImage(20, 16, scale, func() {
						p.Clear(graphics.ColorOf(matte))
						p.SetPixelSnap(graphics.PixelSnapPrefer)
						p.SetTransform(transform)
						if clipped {
							p.SetClipRect(graphics.Rect(8.2/scale, 5.2/scale, 1/scale, 2/scale))
						}
						x, y := float32(7+phase), float32(5+phase)
						if os.Getenv("GOUI_PIXEL_SNAP") == "none" {
							x, y = float32(math.Floor(float64(x)+.5)), float32(math.Floor(float64(y)+.5))
						}
						p.DrawImage(graphics.Rect(x/scale-transform.TX, y/scale-transform.TY, 2/scale, 2/scale), im)
					})
					if err != nil {
						return err
					}
					left, top := int(math.Floor(float64(7+phase)+.5)), int(math.Floor(float64(5+phase)+.5))
					for y := range 16 {
						for x := range 20 {
							want := matte
							if x >= left && x < left+2 && y >= top && y < top+2 && (!clipped || x >= 8 && x < 10 && y >= 5 && y < 8) {
								c := colors[(y-top)*2+x-left]
								inv := uint32(255 - c.A)
								want = color.RGBA{
									R: c.R + uint8((uint32(matte.R)*inv+127)/255),
									G: c.G + uint8((uint32(matte.G)*inv+127)/255),
									B: c.B + uint8((uint32(matte.B)*inv+127)/255),
									A: c.A + uint8((uint32(matte.A)*inv+127)/255),
								}
							}
							r, g, b, a := result.At(x, y).RGBA()
							got := color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(a >> 8)}
							// 预乘 sRGB/RGBA8；容差 1 仅覆盖 GPU 合成与量化，不容许重复滤波。
							for _, pair := range [][2]uint8{{got.R, want.R}, {got.G, want.G}, {got.B, want.B}, {got.A, want.A}} {
								if abs(int(pair[0])-int(pair[1])) > 1 {
									return fmt.Errorf("one-to-one scale=%g phase=%g clip=%v matte=%v (%d,%d)=%v want=%v", scale, phase, clipped, matte, x, y, got, want)
								}
							}
						}
					}
				}
			}
		}
	}
	fmt.Printf("ONE-TO-ONE PASS painter=%s scales=1,1.25,1.5,2\n", p.Name())
	return nil
}

func checkScaledOrigins(p graphics.Painter) error {
	src := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for i, c := range []color.RGBA{{A: 128}, {R: 128, A: 128}, {G: 96, A: 128}, {R: 128, G: 96, B: 64, A: 128}} {
		src.SetRGBA(i%2, i/2, c)
	}
	im, err := p.NewImage(src)
	if err != nil {
		return err
	}
	defer im.Destroy()
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, phase := range []float32{.21875, .5, -.5} {
			for _, width := range []float32{7.25, math.Nextafter32(8, 0), 8, 8.01} {
				for _, local := range []graphics.PixelSnapMode{graphics.PixelSnapAuto, graphics.PixelSnapNone, graphics.PixelSnapPrefer} {
					for _, clipped := range []bool{false, true} {
						for _, matte := range []color.RGBA{{}, {R: 20, G: 40, B: 60, A: 255}} {
							transform := geometry.Translate(.37, -.13).Scale(1.5, 1.5)
							result, err := p.RenderImage(20, 16, scale, func() {
								p.Clear(graphics.ColorOf(matte))
								p.SetPixelSnap(local)
								if clipped {
									p.SetClipRect(graphics.Rect(9/scale, 6/scale, 3/scale, 2/scale))
								}
								p.SetTransform(transform)
								p.DrawImage(graphics.Rect(((7+phase)/scale-transform.TX)/1.5, ((5+phase)/scale-transform.TY)/1.5, width/(scale*1.5), 5.5/(scale*1.5)), im)
							})
							if err != nil {
								return err
							}
							left, top := float64(7+phase), float64(5+phase)
							if local == graphics.PixelSnapPrefer && os.Getenv("GOUI_PIXEL_SNAP") != "none" {
								left, top = math.Floor(left+.5), math.Floor(top+.5)
							}
							for _, point := range []image.Point{{0, 0}, {8, 6}, {10, 7}, {12, 8}} {
								want := matte
								if point.X != 0 && (!clipped || point.X >= 9 && point.X < 12 && point.Y >= 6 && point.Y < 8) {
									// 采样远离四边 AA；独立像素中心映射同时约束原始宽、高。
									// 预乘 sRGB/RGBA8，容差 2 覆盖 GPU 纹理插值及合成量化。
									u := min(1., max(0., (float64(point.X)+.5-left)/float64(width)*2-.5))
									v := min(1., max(0., (float64(point.Y)+.5-top)/5.5*2-.5))
									want = color.RGBA{
										R: uint8(math.Round(128*u + float64(matte.R)*127/255)),
										G: uint8(math.Round(96*v + float64(matte.G)*127/255)),
										B: uint8(math.Round(64*u*v + float64(matte.B)*127/255)),
										A: uint8(math.Round(128 + float64(matte.A)*127/255)),
									}
								}
								r, g, b, a := result.At(point.X, point.Y).RGBA()
								got := color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(a >> 8)}
								for i, channel := range [4]uint8{got.R, got.G, got.B, got.A} {
									if abs(int(channel)-int([4]uint8{want.R, want.G, want.B, want.A}[i])) > 2 {
										return fmt.Errorf("scaled origin scale=%g phase=%g width=%g snap=%v clip=%v matte=%v at%v=%v want=%v", scale, phase, width, local, clipped, matte, point, got, want)
									}
								}
							}
						}
					}
				}
			}
		}
	}
	fmt.Printf("SCALED ORIGIN PASS painter=%s scales=1,1.25,1.5,2\n", p.Name())
	return nil
}

func checkPixelMapping(p graphics.Painter) error {
	src := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			c := uint8(0)
			if x%2 == 1 {
				c = 255
			}
			src.SetRGBA(x, y, color.RGBA{c, c, c, 255})
		}
	}
	img, err := p.NewImage(src)
	if err != nil {
		return err
	}
	defer img.Destroy()
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, stretch := range []float32{1, 2} {
			for _, extent := range []float32{7.99, 8, 8.01} {
				for _, local := range []graphics.PixelSnapMode{graphics.PixelSnapAuto, graphics.PixelSnapNone, graphics.PixelSnapPrefer} {
					transform := geometry.Translate(.37, -.13).Scale(stretch, stretch)
					rect := graphics.Rect((4.21875/scale-transform.TX)/stretch, (3.21875/scale-transform.TY)/stretch, extent/(scale*stretch), extent/(scale*stretch))
					var queryError error
					result, err := p.RenderImage(20, 16, scale, func() {
						p.Clear(graphics.Color{})
						p.SetPixelSnap(local)
						p.SetTransform(transform)
						point := p.SnapRect(graphics.Rectangle{Pos: rect.Pos})
						at := transform.TransformPoint(point.Pos)
						wantX, wantY := float32(4), float32(3)
						if os.Getenv("GOUI_PIXEL_SNAP") == "none" {
							wantX, wantY = 4.21875, 3.21875
						}
						if point.Size != (geometry.Size{}) || p.SnapRect(point) != point || math.Abs(float64(at.X*scale-wantX)) > 1e-5 || math.Abs(float64(at.Y*scale-wantY)) > 1e-5 {
							queryError = fmt.Errorf("point query scale=%g stretch=%g snap=%v got=%v device=%v", scale, stretch, local, point, at)
						}
						p.DrawImage(rect, img)
					})
					if queryError != nil {
						return queryError
					}
					if err != nil {
						return err
					}
					aligned := os.Getenv("GOUI_PIXEL_SNAP") != "none" && (local == graphics.PixelSnapPrefer || local == graphics.PixelSnapAuto && os.Getenv("GOUI_PIXEL_SNAP") != "custom" && stretch == 1 && extent == 8)
					left := float64(4.21875)
					if aligned {
						left = 4
					}
					for _, x := range []int{5, 6, 9} {
						u := (float64(x)+.5-left)/float64(extent)*8 - .5
						start := int(math.Floor(u))
						fraction := u - float64(start)
						c0, c1 := float64(0), float64(255)
						if start%2 == 1 {
							c0, c1 = 255, 0
						}
						want := int(math.Round(c0*(1-fraction) + c1*fraction))
						r, g, b, a := result.At(x, 6).RGBA()
						if math.Abs(float64(r>>8)-float64(want)) > 2 || math.Abs(float64(g>>8)-float64(want)) > 2 || math.Abs(float64(b>>8)-float64(want)) > 2 || a != 65535 {
							return fmt.Errorf("pixel mapping backend=%s scale=%g transformScale=%g extent=%g snap=%v pixel(%d,6)=%d,%d,%d,%d want gray=%d aligned=%v", p.Name(), scale, stretch, extent, local, x, r>>8, g>>8, b>>8, a>>8, want, aligned)
						}
					}
					if scale == 1 && extent == 8 {
						r, _, _, _ := result.At(5, 6).RGBA()
						fmt.Printf("MAPPING SAMPLE backend=%s transformScale=%g snap=%v gray=%d\n", p.Name(), stretch, local, r>>8)
					}
				}
			}
		}
	}
	fmt.Printf("PIXEL MAPPING PASS backend=%s scales=1,1.25,1.5,2\n", p.Name())
	return nil
}

func checkPixelSnapDefault(p graphics.Painter) error {
	global := os.Getenv("GOUI_PIXEL_SNAP")
	defaultEnabled := global != "none" && global != "custom"
	src := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			c := uint8(0)
			if x%2 == 1 {
				c = 255
			}
			src.SetRGBA(x, y, color.RGBA{c, c, c, 255})
		}
	}
	bitmap, err := p.NewImage(src)
	if err != nil {
		return err
	}
	defer bitmap.Destroy()
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, override := range []bool{false, true, false} {
			enabled := defaultEnabled
			if override {
				enabled = !enabled
			}
			if global == "none" {
				enabled = false
			}
			var queryError error
			result, err := p.RenderImage(32, 24, scale, func() {
				p.Clear(graphics.Color{})
				if override {
					if enabled {
						p.SetPixelSnap(graphics.PixelSnapPrefer)
					} else {
						p.SetPixelSnap(graphics.PixelSnapNone)
					}
				}
				transform := geometry.Translate(.37, -.13)
				p.SetTransform(transform)
				p.SetClipRect(graphics.Rect(0, 0, 16/scale, 16/scale))
				origin := graphics.Point{X: 4.21875/scale - transform.TX, Y: 3.21875/scale - transform.TY}
				point := p.SnapRect(graphics.Rectangle{Pos: origin})
				at := transform.TransformPoint(point.Pos)
				wantX, wantY := float32(4), float32(3)
				if global == "none" {
					wantX, wantY = 4.21875, 3.21875
				}
				if point.Size != (geometry.Size{}) || p.SnapRect(point) != point || math.Abs(float64(at.X*scale-wantX)) > 1e-5 || math.Abs(float64(at.Y*scale-wantY)) > 1e-5 || p.PixelScale() != scale {
					queryError = fmt.Errorf("default snap query scale=%g enabled=%v point=%v scale=%g", scale, enabled, point, p.PixelScale())
				}
				p.DrawImage(graphics.Rectangle{Pos: origin, Size: graphics.Size{Width: 8 / scale, Height: 8 / scale}}, bitmap)
				p.FillRect(graphics.Rect(12.25/scale-transform.TX, 4.25/scale-transform.TY, 12/scale, 8/scale), graphics.RGB(255, 255, 255))
			})
			if err != nil {
				return err
			}
			if queryError != nil {
				return queryError
			}
			imageGray, edgeGray := uint8(199), uint8(191)
			if enabled {
				imageGray, edgeGray = 255, 255
			}
			// 预乘 sRGB/RGBA8；图片内部条纹按 .21875 像素线性插值，矩形边缘按 .75 面积覆盖。
			// 容差 2 仅覆盖 GPU 插值及 8 位量化；clip 外的透明像素严格为零。
			for _, sample := range []struct {
				x, y int
				want color.RGBA
			}{
				{5, 6, color.RGBA{imageGray, imageGray, imageGray, 255}},
				{13, 4, color.RGBA{edgeGray, edgeGray, edgeGray, edgeGray}},
				{20, 6, color.RGBA{}},
			} {
				got := color.RGBAModel.Convert(result.At(sample.x, sample.y)).(color.RGBA)
				tolerance := 2
				if sample.x == 20 {
					tolerance = 0
				}
				for _, channels := range [][2]uint8{{got.R, sample.want.R}, {got.G, sample.want.G}, {got.B, sample.want.B}, {got.A, sample.want.A}} {
					if abs(int(channels[0])-int(channels[1])) > tolerance {
						return fmt.Errorf("default snap scale=%g default=%v override=%v at(%d,%d)=%v want=%v", scale, defaultEnabled, override, sample.x, sample.y, got, sample.want)
					}
				}
			}
		}
	}
	fmt.Printf("DEFAULT SNAP PASS painter=%s enabled=%v scales=1,1.25,1.5,2\n", p.Name(), defaultEnabled)
	return nil
}
