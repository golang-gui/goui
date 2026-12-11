package gui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"testing"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/graphics/software"
)

// 没有软件绘制或上传能力；回调必须直接借用传入的 Painter。
type drawingAreaTarget struct{ Painter }

func TestDrawingAreaUsesCallerPainter(t *testing.T) {
	target := &drawingAreaTarget{}
	calls := 0
	area := NewDrawingArea(func(p Painter, size geometry.Size) {
		calls++
		if p != target || size != (geometry.Size{Width: 8, Height: 5}) {
			t.Fatalf("回调没有使用传入的 Painter 和局部 DIP 尺寸：%T %v", p, size)
		}
	})
	area.Arrange(geometry.Rect(10, 20, 8, 5))
	area.Paint(target)
	area.Paint(target)
	if calls != 2 {
		t.Fatal("每次实际 Paint 都应执行回调", calls)
	}
}

func TestDrawingAreaFunctionReplacementAndPaintRequest(t *testing.T) {
	win := testWindowWithSurface(&window{})
	defer win.Destroy()
	calls := 0
	a := NewDrawingArea(func(Painter, geometry.Size) { calls++ })
	win.SetWidget(a)
	a.Arrange(geometry.Rect(0, 0, 8, 5))
	win.paintDirty = false
	a.Paint(nil)
	if calls != 1 || win.paintDirty {
		t.Fatal("绘图自身请求了持续帧")
	}
	fn := func(Painter, geometry.Size) { calls += 10 }
	a.SetDrawFunc(fn)
	if !win.paintDirty {
		t.Fatal("替换函数未请求绘制")
	}
	a.Paint(nil)
	win.paintDirty = false
	a.SetDrawFunc(fn)
	if !win.paintDirty {
		t.Fatal("同一函数不能显式请求绘制")
	}
	a.Paint(nil)
	if calls != 21 {
		t.Fatal("函数替换未生效", calls)
	}
	a.SetDrawFunc(nil)
	a.Paint(nil)
	if calls != 21 || a.DrawFunc() != nil {
		t.Fatal("nil 函数仍绘制")
	}
	a.base().destroy(a)
	win.paintDirty = false
	a.SetDrawFunc(fn)
	a.Paint(nil)
	if calls != 21 || win.paintDirty {
		t.Fatal("销毁后仍绘制或接受更新")
	}
}

func TestDrawingAreaCallbackLifecycle(t *testing.T) {
	for _, action := range []string{"destroy", "unmount", "replace", "panic"} {
		t.Run(action, func(t *testing.T) {
			win := testWindowWithSurface(&window{})
			defer win.Destroy()
			calls := 0
			var a *DrawingArea
			a = NewDrawingArea(func(p Painter, size geometry.Size) {
				calls++
				switch action {
				case "destroy":
					a.base().destroy(a)
				case "unmount":
					win.SetWidget(nil)
				case "replace":
					a.SetDrawFunc(func(Painter, geometry.Size) { calls += 10 })
				case "panic":
					panic("drawing failure")
				}
			})
			win.SetWidget(a)
			a.Arrange(geometry.Rect(0, 0, 8, 5))
			func() {
				defer func() {
					failure := recover()
					if action == "panic" && failure != "drawing failure" {
						t.Fatal("没有传播原始异常", failure)
					}
					if action != "panic" && failure != nil {
						t.Fatal(failure)
					}
				}()
				a.Paint(nil)
			}()
			if a.painting || calls != 1 {
				t.Fatal("回调后未解除重入保护", calls)
			}
			switch action {
			case "destroy":
				a.Paint(nil)
				if calls != 1 {
					t.Fatal("销毁后执行了回调")
				}
			case "unmount":
				win.SetWidget(a)
				a.SetDrawFunc(func(Painter, geometry.Size) { calls++ })
				a.Paint(nil)
				if calls != 2 {
					t.Fatal("重新挂载后不能绘制")
				}
			case "replace":
				a.Paint(nil)
				if calls != 11 {
					t.Fatal("替换没有留待下一次 Paint", calls)
				}
			case "panic":
				a.SetDrawFunc(func(Painter, geometry.Size) { calls++ })
				a.Paint(nil)
				if calls != 2 {
					t.Fatal("异常后不能继续绘制")
				}
			}
		})
	}
}

func TestDrawingAreaUnmountReentryAndPaintRequest(t *testing.T) {
	win := testWindowWithSurface(&window{})
	defer win.Destroy()
	calls := 0
	var a *DrawingArea
	a = NewDrawingArea(func(p Painter, _ geometry.Size) {
		calls++
		a.Paint(p)
		a.RequestPaint()
	})
	win.SetWidget(a)
	a.Arrange(geometry.Rect(0, 0, 8, 5))
	win.paintDirty = false
	a.Paint(nil)
	if calls != 1 || !win.paintDirty {
		t.Fatal("重入保护或后续帧请求错误")
	}
	a.Paint(nil)
	if calls != 2 {
		t.Fatal("后续 Paint 没有直接绘制")
	}
	win.SetWidget(nil)
	win.SetWidget(a)
	a.Paint(nil)
	if calls != 3 {
		t.Fatal("重新挂载后未绘制")
	}
}

func TestDrawingAreaPaintStateAndPanicCleanup(t *testing.T) {
	backend, err := software.NewPainter(&widgetRenderSurface{})
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Destroy()
	a := NewDrawingArea(func(p Painter, _ geometry.Size) { p.Save() })
	a.Arrange(geometry.Rect(0, 0, 8, 5))
	func() {
		defer func() {
			failure := recover()
			if failure == nil || !strings.Contains(fmt.Sprint(failure), "DrawingArea.Paint") {
				t.Fatal("没有复用 Widget.Paint 的 Save 边界", failure)
			}
		}()
		_, _ = backend.RenderImage(8, 5, 1, func() { paintWidget(a, newPainter(backend, geometry.Rect(0, 0, 8, 5))) })
	}()
	if a.painting {
		t.Fatal("异常后仍处于绘制状态")
	}
	a.SetDrawFunc(func(p Painter, _ geometry.Size) { p.Save(); p.SetTransform(geometry.Translate(1, 1)); p.Restore() })
	if _, err := backend.RenderImage(8, 5, 1, func() { paintWidget(a, newPainter(backend, geometry.Rect(0, 0, 8, 5))) }); err != nil {
		t.Fatal(err)
	}
}

// 采样预乘 sRGB RGBA8；采样点远离抗锯齿边缘，使用精确颜色断言。
func TestDrawingAreaPixelsClipScaleAndCurrentSize(t *testing.T) {
	for _, scale := range []float32{1, 1.5, 2} {
		t.Run(fmt.Sprint(scale), func(t *testing.T) {
			setTestApplication(t, nil)
			native, err := software.NewPainter(&widgetRenderSurface{})
			if err != nil {
				t.Fatal(err)
			}
			defer native.Destroy()
			calls := 0
			ink := graphics.RGBA(200, 40, 10, 128)
			a := NewDrawingArea(func(p Painter, size geometry.Size) {
				calls++
				if p.PixelScale() != scale {
					t.Fatal("没有沿用目标倍率", p.PixelScale())
				}
				p.FillRect(geometry.Rectangle{Size: size}, ink)
				p.Save()
				p.SetClipRect(geometry.Rect(2, 1, 2, 2))
				p.SetTransform(geometry.Translate(1, 0))
				p.FillRect(geometry.Rect(0, 0, 9, 9), graphics.RGB(0, 0, 255))
				p.Restore()
			})
			win := testWindowWithSurface(&window{surfaceBase: surfaceBase{rootBase: rootBase{painter: native}}})
			win.SetWidget(a)
			defer win.SetWidget(nil)
			a.Arrange(geometry.Rect(0, 0, 6, 4))
			img, err := RenderWidget(a, scale)
			if err != nil {
				t.Fatal(err)
			}
			pixel := func(x, y int) color.RGBA { return color.RGBAModel.Convert(img.At(x, y)).(color.RGBA) }
			if pixel(0, 0) != (color.RGBA{R: 100, G: 20, B: 5, A: 128}) || pixel(int(3*scale), int(2*scale)) != (color.RGBA{B: 255, A: 255}) {
				t.Fatal("预乘颜色或局部裁剪／变换错误", scale)
			}
			ink = graphics.RGBA(20, 160, 80, 128)
			img, err = RenderWidget(a, scale)
			if err != nil {
				t.Fatal(err)
			}
			if calls != 2 || pixel(0, 0) != (color.RGBA{R: 10, G: 80, B: 40, A: 128}) {
				t.Fatal("后续 Paint 没有读取当前内容", scale)
			}
			a.Arrange(geometry.Rect(0, 0, 10, 8))
			img, err = RenderWidget(a, scale)
			if err != nil {
				t.Fatal(err)
			}
			if calls != 3 || pixel(int(8*scale), int(6*scale)) != (color.RGBA{R: 10, G: 80, B: 40, A: 128}) {
				t.Fatal("尺寸变化仍使用旧范围", scale)
			}
		})
	}
	a := NewDrawingArea(nil)
	if a.Measure(layout.Unbounded()).Size != (geometry.Size{}) {
		t.Fatal("存在默认自然尺寸")
	}
	a.SetMinSize(geometry.Size{Width: 10, Height: 12})
	if a.Measure(layout.Unbounded()).Size != (geometry.Size{Width: 10, Height: 12}) {
		t.Fatal("没有服从布局约束")
	}
	info := a.Snapshot()
	if info.Role != RoleWidget || info.Focusable || len(info.Actions) != 0 {
		t.Fatal("伪造了交互语义")
	}
	calls := 0
	a.SetDrawFunc(func(Painter, geometry.Size) { calls++ })
	a.SetVisible(false)
	a.Paint(nil)
	a.SetVisible(true)
	a.Arrange(geometry.Rectangle{})
	a.Paint(nil)
	if calls != 0 {
		t.Fatal("隐藏或空区域仍绘制")
	}
}

// 控件与父级裁剪先求交；返回后父级的蓝线仍可使用完整调用者裁剪。
func TestDrawingAreaRespectsCallerClip(t *testing.T) {
	backend, err := software.NewPainter(&widgetRenderSurface{})
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Destroy()
	area := NewDrawingArea(func(p Painter, size geometry.Size) {
		p.FillRect(geometry.Rectangle{Size: size}, graphics.RGB(0, 255, 0))
		p.SetTransform(geometry.Translate(100, 0))
		p.SetPixelSnap(PixelSnapNone)
	})
	area.Arrange(geometry.Rect(0, 0, 6, 4))
	bounds := geometry.Rect(0, 0, 8, 4)
	img, err := backend.RenderImage(8, 4, 1, func() {
		p := newPainter(backend, bounds)
		p.paintInBounds("caller", func(draw Painter) {
			draw.SetClipRect(geometry.Rect(2, 0, 5, 4))
			tree := paintTree{p: p}
			tree.draw(area, p.state.clip)
			draw.FillRect(geometry.Rect(0, 0, 8, 1), graphics.RGB(0, 0, 255))
		}, bounds)
	})
	if err != nil {
		t.Fatal(err)
	}
	for y := range 4 {
		for x := range 8 {
			want := color.RGBA{}
			switch {
			case y == 0 && x >= 2 && x < 7:
				want = color.RGBA{B: 255, A: 255}
			case y > 0 && x >= 2 && x < 6:
				want = color.RGBA{G: 255, A: 255}
			}
			if got := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA); got != want {
				t.Fatalf("像素 (%d,%d) 为 %v，预期 %v", x, y, got, want)
			}
		}
	}
}

func TestDrawingAreaFinalDeviceCoordinates(t *testing.T) {
	t.Setenv("GOUI_PIXEL_SNAP", "auto")
	backend, err := software.NewPainter(&widgetRenderSurface{})
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Destroy()
	var got geometry.Rectangle
	area := NewDrawingArea(func(p Painter, size geometry.Size) {
		if size != (geometry.Size{Width: 6.25, Height: 2.2}) || p.PixelScale() != 1.5 {
			t.Fatal("回调没有保留分数 DIP 和目标倍率", size, p.PixelScale())
		}
		got = p.SnapRect(geometry.Rect(.25, .25, 0, 0))
	})
	area.Arrange(geometry.Rect(.25, .75, 6.25, 2.2))
	if _, err := backend.RenderImage(16, 12, 1.5, func() { paintWidget(area, newPainter(backend, geometry.Rect(0, 0, 10, 8))) }); err != nil {
		t.Fatal(err)
	}
	if math.Abs(float64(got.X-(float32(1)/1.5-.25))) > 1e-6 || math.Abs(float64(got.Y-(float32(2)/1.5-.75))) > 1e-6 {
		t.Fatal("像素对齐没有包含控件实际位置", got)
	}
}

func TestDrawingAreaImagesUseOrdinaryPainterLifetime(t *testing.T) {
	setTestApplication(t, nil)
	backend, err := software.NewPainter(&widgetRenderSurface{})
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Destroy()
	var held graphics.Image
	created, released := 0, 0
	src := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for y := range 2 {
		for x := range 2 {
			src.SetRGBA(x, y, color.RGBA{R: 80, G: 40, B: 20, A: 255})
		}
	}
	area := NewDrawingArea(func(p Painter, size geometry.Size) {
		if held == nil {
			var err error
			held, err = p.NewImage(src)
			if err != nil {
				t.Fatal(err)
			}
			created++
		}
		p.DrawImage(geometry.Rectangle{Size: size}, held)
	})
	area.ConnectUnmount(func() {
		if held != nil {
			held.Destroy()
			held = nil
			released++
		}
	})
	win := testWindowWithSurface(&window{surfaceBase: surfaceBase{rootBase: rootBase{painter: backend}}})
	win.SetWidget(area)
	defer win.SetWidget(nil)
	area.Arrange(geometry.Rect(0, 0, 2, 2))
	for range 3 {
		img, err := RenderWidget(area, 1)
		if err != nil {
			t.Fatal(err)
		}
		if color.RGBAModel.Convert(img.At(1, 1)).(color.RGBA) != (color.RGBA{R: 80, G: 40, B: 20, A: 255}) {
			t.Fatal("跨帧图片没有使用当前目标")
		}
	}
	if created != 1 {
		t.Fatal("跨帧重建了用户图片", created)
	}
	win.SetWidget(nil)
	if held != nil || released != 1 {
		t.Fatal("用户图片没有按显式生命周期释放")
	}
}

// ClearPath 直接擦除当前目标已有内容，限于控件边界；透明零值逐像素精确比较。
func TestDrawingAreaClearPathUsesCurrentTarget(t *testing.T) {
	backend, err := software.NewPainter(&widgetRenderSurface{})
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Destroy()
	area := NewDrawingArea(func(p Painter, _ geometry.Size) {
		p.ClearPath(graphics.MoveTo(-2, -2).LineTo(6, -2).LineTo(6, 6).LineTo(-2, 6).Close())
	})
	area.Arrange(geometry.Rect(2, 1, 4, 2))
	img, err := backend.RenderImage(8, 4, 1, func() {
		backend.FillRect(geometry.Rect(0, 0, 8, 4), graphics.RGB(255, 0, 0))
		paintWidget(area, newPainter(backend, geometry.Rect(0, 0, 8, 4)))
	})
	if err != nil {
		t.Fatal(err)
	}
	for y := range 4 {
		for x := range 8 {
			want := color.RGBA{R: 255, A: 255}
			if x >= 2 && x < 6 && y >= 1 && y < 3 {
				want = color.RGBA{}
			}
			if got := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA); got != want {
				t.Fatalf("擦除像素(%d,%d)=%v，预期%v", x, y, got, want)
			}
		}
	}
}
