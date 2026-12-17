// Widget 分配边界与绘制裁剪窗口验证。
//
// 环境：桌面窗口，记录系统、绘制后端、缩放。Linux/X11 可用 Software、OpenGL，
// Windows 另可用 Direct2D。启动：go run ./tests/window/gui/clip_mode
// 加 -auto 逐帧检查相同场景并退出，超时或不符时报错。可分别设置
// GOUI_PLAT_PAINTER=software 或 opengl，GOUI_PLAT_SCALE=1 或 2。
// 初始：两条灰色标线之间是父控件的分配。红条由父控件绘制，蓝条由子控件绘制。
//  1. None：红条向左、蓝条向右越过标线。
//  2. Self：只截去红条左端。Children：只截去蓝条右端。
//  3. All：两条都限于标线内，中央两段颜色不变。
//  4. Zero：父控件宽度归零，两条都消失。点击 None 恢复初始画面。
//  5. 下方白色视口展示 PaintBounds。In view 显示绿色主体和左侧紫色阴影。
//     Shadow only 将主体和父容器移到视口右边，仅留下紫色阴影。
//     No shadow 移除阴影，ClipSelf 截断自身外扩，Outside 将整个范围移出视口，三者均为白底。
//     点击 In view 恢复。上下两组可以独立切换。
//
// 平台差异仅允许字体、窗口装饰和边缘抗锯齿不同。只创建本进程窗口并输出结果，
// 关闭窗口退出。自动模式使用当前后端 RenderWidget 采样，桌面呈现另按上述步骤观察。
package main

import (
	"flag"
	"fmt"
	"image/color"
	"log"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/style"
	"github.com/golang-gui/goui/theme/modern"
)

var (
	red   = color.RGBA{R: 220, G: 60, B: 40, A: 255}
	blue  = color.RGBA{R: 40, G: 100, B: 220, A: 255}
	green = color.RGBA{R: 12, G: 142, B: 112, A: 255}
	white = color.RGBA{R: 255, G: 255, B: 255, A: 255}
)

type sample struct {
	gui.WidgetBase
	child *gui.DrawingArea
	mode  gui.ClipMode
}

func (s *sample) ClipMode() gui.ClipMode { return s.mode }

func (s *sample) PaintBounds() geometry.Rectangle {
	return s.WidgetBase.PaintBounds().Insets(-80, 0, 0, 0)
}

func (s *sample) Arrange(r geometry.Rectangle) {
	s.WidgetBase.Arrange(r)
	// 即使父控件宽度为零，仍给子控件分配正尺寸。
	s.child.Arrange(geometry.Rect(80, 0, 160, 48))
}

func (*sample) Paint(p gui.Painter) {
	p.FillRect(geometry.Rect(-80, 0, 160, 48), graphics.ColorOf(red))
}

type card struct {
	gui.WidgetBase
	appearance style.Style
	mode       gui.ClipMode
	paints     int
}

func (c *card) ClipMode() gui.ClipMode { return c.mode }

func (c *card) PaintBounds() geometry.Rectangle {
	return gui.StyledBoxBounds(c.WidgetBase.PaintBounds(), c.appearance)
}

func (c *card) Paint(p gui.Painter) {
	c.paints++
	r := geometry.Rectangle{Size: c.Rect().Size}
	gui.PaintStyledShadow(p, r, c.appearance)
	gui.PaintStyledBox(p, r, c.appearance)
}

// 父容器和主体等大。父级没有外扩，主体阴影仍须通过父级到达视口。
type shadowViewport struct {
	gui.WidgetBase
	parent gui.WidgetBase
	offset float32
}

func (*shadowViewport) ClipMode() gui.ClipMode { return gui.ClipChildren }

func (v *shadowViewport) Arrange(r geometry.Rectangle) {
	v.WidgetBase.Arrange(r)
	v.parent.Arrange(geometry.Rect(r.Width+v.offset, 20, 120, 56))
}

func (v *shadowViewport) Paint(p gui.Painter) {
	p.FillRect(geometry.Rectangle{Size: v.Rect().Size}, graphics.ColorOf(white))
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func main() {
	auto := flag.Bool("auto", false, "逐帧检查裁剪并退出")
	flag.Parse()
	app, err := gui.NewApplication("org.golang-gui.ClipMode")
	must(err)
	app.SetStyleSheet(modern.Sheet(modern.Options{}))
	win, err := app.NewWindow(&gui.WindowOptions{Size: geometry.Size{Width: 600, Height: 430}})
	must(err)
	defer win.Destroy()
	must(win.SetTitle("GOUI  /  PaintBounds & ClipMode"))
	root := gui.NewLinearBox(layout.DirectionVertical)
	root.SetPadding(geometry.UniformInsets(16))
	root.SetSpacing(12)
	root.AddChild(gui.NewLabel("Red: self     Blue: child"))
	stage := gui.NewFixed()
	stage.SetMinSize(geometry.Size{Width: 480, Height: 96})
	bg := gui.NewDrawingArea(func(p gui.Painter, size geometry.Size) {
		p.FillRect(geometry.Rectangle{Size: size}, graphics.ColorOf(white))
		for _, x := range []float32{160, 320} {
			p.FillRect(geometry.Rect(x-1, 4, 2, 88), graphics.RGBA(90, 90, 90, 255))
		}
	})
	bg.SetMinSize(stage.MinSize())
	stage.AddChild(bg)
	s := &sample{child: gui.NewDrawingArea(func(p gui.Painter, size geometry.Size) {
		p.FillRect(geometry.Rectangle{Size: size}, graphics.ColorOf(blue))
	})}
	s.AddChild(s, s.child)
	stage.AddChild(s)
	stage.SetChildPosition(s, geometry.Point{X: 160, Y: 24})
	root.AddChild(stage)
	row := gui.NewLinearBox(layout.DirectionHorizontal)
	row.SetSpacing(6)
	root.AddChild(row)
	cases := []struct {
		name  string
		mode  gui.ClipMode
		width float32
		want  [4]color.RGBA
	}{
		{"None", gui.ClipNone, 160, [4]color.RGBA{red, red, blue, blue}},
		{"Self", gui.ClipSelf, 160, [4]color.RGBA{white, red, blue, blue}},
		{"Children", gui.ClipChildren, 160, [4]color.RGBA{red, red, blue, white}},
		{"All", gui.ClipAll, 160, [4]color.RGBA{white, red, blue, white}},
		{"Zero", gui.ClipNone, 0, [4]color.RGBA{white, white, white, white}},
	}
	show := func(i int) {
		s.mode = cases[i].mode
		must(win.RequestPaint())
		s.SetMinSize(geometry.Size{Width: cases[i].width, Height: 48})
	}
	for i, tc := range cases {
		button := gui.NewButton()
		button.SetChild(gui.NewLabel(tc.name))
		button.ConnectClicked(func() { show(i) })
		row.AddChild(button)
	}
	show(0)

	root.AddChild(gui.NewLabel("PaintBounds   /   Green card and violet shadow"))
	viewport := new(shadowViewport)
	viewport.SetMinSize(geometry.Size{Width: 480, Height: 96})
	c := new(card)
	viewport.AddChild(viewport, &viewport.parent)
	viewport.parent.SetLayoutManager(layout.NewFillLayout())
	viewport.parent.AddChild(&viewport.parent, c)
	root.AddChild(viewport)
	buttons := gui.NewLinearBox(layout.DirectionHorizontal)
	buttons.SetSpacing(6)
	root.AddChild(buttons)
	shadowCases := []struct {
		name             string
		offset           float32
		mode             gui.ClipMode
		shadow, drawable bool
	}{
		{"In view", -220, gui.ClipNone, true, true},
		{"Shadow only", 6, gui.ClipNone, true, true},
		{"No shadow", 6, gui.ClipNone, false, false},
		{"ClipSelf", 6, gui.ClipSelf, true, false},
		{"Outside", 100, gui.ClipNone, true, false},
	}
	base := style.Default().BackgroundColor(green).Radius(12)
	raised := base.Shadow(style.Shadow{Color: color.NRGBA{R: 119, G: 66, B: 208, A: 220}, Offset: geometry.Point{X: -42, Y: 5}, BlurRadius: 10})
	showShadow := func(i int) {
		tc := shadowCases[i]
		c.appearance = base.Style
		if tc.shadow {
			c.appearance = raised.Style
		}
		if viewport.offset != tc.offset {
			viewport.offset = tc.offset
			viewport.RequestLayout()
		}
		if c.mode != tc.mode {
			c.mode = tc.mode
			must(win.RequestPaint())
		}
		c.RequestPaint()
	}
	for i, tc := range shadowCases {
		button := gui.NewButton()
		button.SetChild(gui.NewLabel(tc.name))
		button.ConnectClicked(func() { showShadow(i) })
		buttons.AddChild(button)
	}
	showShadow(0)
	win.SetWidget(root)
	done := false
	if *auto {
		step := 0
		var scale float32
		win.ConnectAfterPaint(func(p gui.Painter, _ geometry.Rectangle) { scale = p.PixelScale() })
		deadline := time.Now().Add(15 * time.Second)
		timer := app.NewTimer()
		timer.ConnectTimeout(func() {
			if time.Now().After(deadline) {
				log.Fatalf("等待步骤 %d 完成绘制超时", step)
			}
			if scale <= 0 {
				return
			}
			tc := cases[step%len(cases)]
			if s.Rect().Width != tc.width || gui.IsDrawable(s.child) != (tc.width > 0) {
				log.Fatalf("%s 分配或可绘制性错误：%v", tc.name, s.Rect())
			}
			img, err := gui.RenderWidget(stage, scale)
			must(err)
			// 在四段中心采样预乘 sRGB RGBA8 不透明实色，远离边界，要求精确一致。
			for j, x := range []float32{120, 200, 280, 360} {
				got := color.RGBAModel.Convert(img.At(int(x*scale), int(48*scale)))
				if got != tc.want[j] {
					log.Fatalf("%s x=%g：得到 %v，期望 %v", tc.name, x, got, tc.want[j])
				}
			}
			shadowCase := shadowCases[step%len(shadowCases)]
			if gui.IsDrawable(c) != shadowCase.drawable {
				log.Fatalf("%s 可绘制性错误", shadowCase.name)
			}
			before := c.paints
			shadowImg, err := gui.RenderWidget(viewport, scale)
			must(err)
			if (c.paints != before) != shadowCase.drawable {
				log.Fatalf("%s 离屏 Paint 次数错误", shadowCase.name)
			}
			// 在实色内部精确比较预乘 RGBA8。柔化阴影内部只检查紫色通道次序，
			// 避免将各后端的高斯近似误差当成剔除失败。
			sampleAt := func(dx float32) color.RGBA {
				return color.RGBAModel.Convert(shadowImg.At(int((viewport.Rect().Width-dx)*scale), int(48*scale))).(color.RGBA)
			}
			right := sampleAt(16)
			switch shadowCase.name {
			case "In view":
				if sampleAt(160) != green || right != white {
					log.Fatalf("初始卡片颜色错误 %v / %v", sampleAt(160), right)
				}
			case "Shadow only":
				if !(right.B > right.R && right.R > right.G && right.A == 255) {
					log.Fatalf("漏绘或截断阴影 %v", right)
				}
			default:
				if right != white {
					log.Fatalf("%s 视口仍有阴影 %v", shadowCase.name, right)
				}
			}
			if step == len(cases) {
				timer.Stop()
				done = true
				fmt.Printf("PASS ClipMode PaintBounds scale=%g\n", scale)
				win.Destroy()
				return
			}
			step++
			scale = 0
			show(step % len(cases))
			showShadow(step % len(shadowCases))
		})
		must(timer.Start(30 * time.Millisecond))
	}
	must(win.Show())
	must(app.Run())
	if *auto && !done {
		log.Fatal("验证完成前窗口已关闭")
	}
}
