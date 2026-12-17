package widgets

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/color"
	"math"
	"testing"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/graphics/software"
	"github.com/golang-gui/goui/style"
)

func sliderInput() (*Slider, *tabInputHost, *gui.EventDispatcher) {
	s := NewSlider()
	s.Arrange(geometry.Rect(0, 0, 124, 48))
	return s, &tabInputHost{root: s, focus: s}, new(gui.EventDispatcher)
}

func TestSliderValues(t *testing.T) {
	s := NewSlider()
	changes := 0
	s.ConnectChange(func(float32) { changes++ })
	if s.Value() != 0 || s.Min() != 0 || s.Max() != 1 || s.Step() != 0 || s.PageStep() != 0 || !s.Focusable() {
		t.Fatal("默认状态错误")
	}
	s.SetRange(-2, 8)
	s.SetStep(3)
	for _, tc := range []struct{ input, want float32 }{
		{-9, -2}, {-2, -2}, {-.5, 1}, {2, 1}, {2.5, 4}, {5.9, 7}, {7.4, 7}, {7.5, 8}, {9, 8},
	} {
		s.SetValue(tc.input)
		if s.Value() != tc.want {
			t.Fatalf("%v 得到 %v，预期 %v", tc.input, s.Value(), tc.want)
		}
		s.SetValue(s.Value())
		if s.Value() != tc.want {
			t.Fatal("量化不幂等")
		}
	}
	for _, invalid := range []float32{float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1))} {
		s.SetValue(invalid)
		s.SetRange(invalid, 10)
		s.SetRange(0, invalid)
		s.SetStep(invalid)
		s.SetPageStep(invalid)
		if s.Value() != 8 || s.Min() != -2 || s.Max() != 8 || s.Step() != 3 || s.PageStep() != 0 {
			t.Fatal("非有限设置污染状态")
		}
	}
	s.SetStep(30)
	s.SetValue(3)
	if s.Value() != 8 {
		t.Fatal("超大步长中点未选择最大端点")
	}
	s.SetStep(-1)
	s.SetValue(3.25)
	if s.Value() != 3.25 || s.Step() != 0 {
		t.Fatal("连续值被量化")
	}
	s.SetRange(4, 1)
	if s.Value() != 4 || s.Min() != 4 || s.Max() != 4 || changes != 0 {
		t.Fatal("范围收拢或静默 setter 错误")
	}
	// 有限端点的差可能溢出 float32；内部比例计算仍须有效。
	s.SetRange(-math.MaxFloat32, math.MaxFloat32)
	s.SetValue(0)
	s.Arrange(geometry.Rect(0, 0, 124, 48))
	if s.normalize(0) != 0 || s.thumbCenter().X != 62 {
		t.Fatal("大范围计算溢出")
	}
}

func TestSliderInactiveGeometryAndAncestor(t *testing.T) {
	s, h, d := sliderInput()
	s.SetValue(.5)
	changes, ends := 0, 0
	s.ConnectChange(func(float32) { changes++ })
	s.ConnectChangeEnd(func(float32, bool) { ends++ })
	for _, kind := range []events.EventType{events.PointerDown, events.PointerUp} {
		if err := d.DispatchEvent(h, events.PointerEvent{EventType: kind, Button: events.PointerButtonRight, Position: geometry.Point{X: 100, Y: 24}}); err != nil {
			t.Fatal(err)
		}
	}
	if s.Value() != .5 || changes != 0 || ends != 0 {
		t.Fatal("右键调节 Slider")
	}
	s.SetRange(.5, .5)
	switchKey(t, d, h, events.KeyHome, false)
	dispatchTabPointer(t, d, h, events.PointerDown, 12, 24)
	dispatchTabPointer(t, d, h, events.PointerUp, 12, 24)
	if s.Value() != .5 || changes != 0 || ends != 0 {
		t.Fatal("固定范围仍接受调节")
	}
	s.SetRange(0, 1)
	s.Arrange(geometry.Rect(0, 0, 16, 16))
	dispatchTabPointer(t, d, h, events.PointerDown, 8, 8)
	dispatchTabPointer(t, d, h, events.PointerMove, 100, 8)
	dispatchTabPointer(t, d, h, events.PointerUp, 100, 8)
	if s.Value() != .5 || changes != 0 {
		t.Fatal("零行程改变值")
	}
	parent := gui.NewFixed()
	parent.AddChild(s)
	parent.Arrange(geometry.Rect(0, 0, 124, 48))
	s.Arrange(geometry.Rect(0, 0, 124, 48))
	h.root = parent
	canceled := 0
	s.ConnectChangeEnd(func(_ float32, cancel bool) {
		if cancel {
			canceled++
		}
	})
	dispatchTabPointer(t, d, h, events.PointerDown, 62, 24)
	parent.SetEnabled(false)
	dispatchTabPointer(t, d, h, events.PointerUp, 112, 24)
	if s.Value() != .5 || canceled != 1 || s.editing || gui.IsEnabled(s) || !s.Enabled() {
		t.Fatal("祖先禁用未取消或覆盖自身设置")
	}
}

func TestSliderPointerAndKeyboard(t *testing.T) {
	s, h, d := sliderInput()
	s.SetValue(.5)
	changes, ends := 0, 0
	s.ConnectChange(func(value float32) {
		if value != s.Value() {
			t.Fatal("先通知后赋值")
		}
		changes++
	})
	s.ConnectChangeEnd(func(_ float32, canceled bool) {
		if canceled {
			t.Fatal("正常操作被取消")
		}
		ends++
	})
	dispatchTabPointer(t, d, h, events.PointerDown, 67, 24)
	if s.Value() != .5 {
		t.Fatal("滑块按下时跳动")
	}
	// 新端点留白为 14 DIP，有效行程 96 DIP；9.6 DIP 对应范围的 10%。
	dispatchTabPointer(t, d, h, events.PointerMove, 76.6, 24)
	if math.Abs(float64(s.Value()-.6)) > 1e-6 {
		t.Fatal("抓取偏移未保留", s.Value())
	}
	s.SetValue(s.Value())
	if !s.drag.Dragging() {
		t.Fatal("同值重建打断拖动")
	}
	dispatchTabPointer(t, d, h, events.PointerMove, 300, 24)
	dispatchTabPointer(t, d, h, events.PointerUp, 300, 24)
	if s.Value() != 1 || changes != 2 || ends != 1 || s.State().Has(style.Pressed) {
		t.Fatal("越界捕获或结束通知错误")
	}
	dispatchTabPointer(t, d, h, events.PointerDown, 12, 24)
	if s.Value() != 0 {
		t.Fatal("鼠标轨道按下未跳转")
	}
	dispatchTabPointer(t, d, h, events.PointerUp, 12, 24)
	s.SetRange(0, 10)
	s.SetStep(6)
	s.SetValue(10)
	switchKey(t, d, h, events.KeyArrowLeft, false)
	if s.Value() != 6 {
		t.Fatal("最大端点没有退到前一个合法值")
	}
	switchKey(t, d, h, events.KeyArrowRight, true)
	if s.Value() != 10 {
		t.Fatal("重复键不能到达末端")
	}
	switchKey(t, d, h, events.KeyHome, false)
	switchKey(t, d, h, events.KeyPageUp, false)
	if s.Value() != 10 {
		t.Fatal("默认大步进错误")
	}
	s.SetStep(0)
	s.SetValue(5)
	s.SetPageStep(2)
	switchKey(t, d, h, events.KeyPageDown, false)
	if s.Value() != 3 {
		t.Fatal("显式大步进无效")
	}
	s.SetEnabled(false)
	switchKey(t, d, h, events.KeyEnd, false)
	if s.Value() != 3 || !s.Focusable() {
		t.Fatal("禁用值变化或丢失焦点设置")
	}
}

func TestSliderCancellationAndReentry(t *testing.T) {
	for _, kind := range []string{"escape", "focus", "disable", "hide", "setter", "range", "step", "orientation"} {
		t.Run(kind, func(t *testing.T) {
			s, h, d := sliderInput()
			ends := 0
			s.ConnectChangeEnd(func(value float32, canceled bool) {
				if !canceled || value != .5 {
					t.Fatal("取消结果错误", value, canceled)
				}
				ends++
			})
			dispatchTabPointer(t, d, h, events.PointerDown, 62, 24)
			switch kind {
			case "escape":
				switchKey(t, d, h, events.KeyEscape, false)
			case "focus":
				if err := d.DispatchEvent(h, events.FocusEvent{Focused: false}); err != nil {
					t.Fatal(err)
				}
			case "disable":
				s.SetEnabled(false)
			case "hide":
				s.SetVisible(false)
			case "setter":
				s.SetValue(.2)
			case "range":
				s.SetRange(0, 2)
			case "step":
				s.SetStep(.1)
			case "orientation":
				s.SetOrientation(layout.DirectionVertical)
			}
			dispatchTabPointer(t, d, h, events.PointerUp, 110, 24)
			want := float32(.5)
			if kind == "setter" {
				want = .2
			}
			if ends != 1 || s.editing || s.drag.Dragging() || s.State().Has(style.Pressed) || s.Value() != want {
				t.Fatal("旧输入继续生效", s.Value(), ends)
			}
		})
	}
	s, h, d := sliderInput()
	late, ends := 0, 0
	s.ConnectChange(func(float32) { s.SetValue(.8) })
	s.ConnectChange(func(float32) { late++ })
	s.ConnectChangeEnd(func(_ float32, canceled bool) {
		if !canceled {
			t.Fatal("被替代的操作正常结束")
		}
		ends++
	})
	dispatchTabPointer(t, d, h, events.PointerDown, 62, 24)
	dispatchTabPointer(t, d, h, events.PointerUp, 112, 24)
	if s.Value() != .8 || late != 0 || ends != 1 {
		t.Fatal("重入后继续通知旧变化", s.Value(), late, ends)
	}
	// 取消回调的新值优先于触发取消的外层 setter。
	s, h, d = sliderInput()
	dispatchTabPointer(t, d, h, events.PointerDown, 62, 24)
	s.ConnectChangeEnd(func(float32, bool) { s.SetValue(.9) })
	s.SetValue(.1)
	if s.Value() != .9 {
		t.Fatal("外层 setter 覆盖重入值")
	}
}

func TestSliderTouchAndScroll(t *testing.T) {
	for _, vertical := range []bool{false, true} {
		for _, moveAlong := range []bool{false, true} {
			t.Run(fmt.Sprint(vertical, moveAlong), func(t *testing.T) {
				s := NewSlider()
				if vertical {
					s.SetOrientation(layout.DirectionVertical)
				}
				s.SetMinSize(geometry.Size{Width: 124, Height: 80})
				s.SetMaxSize(geometry.Size{Width: 124, Height: 80})
				content := gui.NewFixed()
				content.SetMinSize(geometry.Size{Width: 500, Height: 500})
				content.AddChild(s)
				scroll := gui.NewScrollView()
				scroll.SetDirection(gui.ScrollBoth)
				scroll.SetChild(content)
				h := &tabInputHost{root: scroll}
				d := new(gui.EventDispatcher)
				scroll.Measure(layout.Tight(geometry.Size{Width: 150, Height: 120}))
				scroll.Arrange(geometry.Rect(0, 0, 150, 120))
				changes, ends := 0, 0
				s.ConnectChange(func(float32) { changes++ })
				s.ConnectChangeEnd(func(float32, bool) { ends++ })
				touch := func(kind events.EventType, id events.PointerID, x, y float32) {
					t.Helper()
					if err := d.DispatchEvent(h, events.PointerEvent{PointerType: gui.PointerTypeTouch, ID: id, EventType: kind, Position: geometry.Point{X: x, Y: y}}); err != nil {
						t.Fatal(err)
					}
				}
				x, y := float32(12), float32(40)
				if vertical {
					x, y = 62, 68
				}
				touch(events.PointerDown, 1, x, y)
				if s.Value() != 0 {
					t.Fatal("触摸按下提前改值")
				}
				if moveAlong {
					if vertical {
						y -= 30
					} else {
						x += 30
					}
				} else {
					if vertical {
						x -= 30
					} else {
						y -= 30
					}
				}
				touch(events.PointerMove, 1, x, y)
				touch(events.PointerUp, 1, x, y)
				if moveAlong {
					if changes == 0 || ends != 1 || scroll.ScrollX() != 0 || scroll.ScrollY() != 0 {
						t.Fatal("轴向调节未获胜", s.Value(), ends, scroll.ScrollX(), scroll.ScrollY())
					}
				} else if changes != 0 || ends != 0 || scroll.ScrollX()+scroll.ScrollY() == 0 {
					t.Fatal("垂直方向未交给滚动", changes, ends, scroll.ScrollX(), scroll.ScrollY())
				}
			})
		}
	}
	s, h, d := sliderInput()
	for _, event := range []events.PointerEvent{
		{PointerType: gui.PointerTypeTouch, ID: 1, EventType: events.PointerDown, Position: geometry.Point{X: 12, Y: 24}},
		{PointerType: gui.PointerTypeTouch, ID: 1, EventType: events.PointerMove, Position: geometry.Point{X: 42, Y: 24}},
		{PointerType: gui.PointerTypeTouch, ID: 2, EventType: events.PointerDown, Position: geometry.Point{X: 100, Y: 24}},
		{PointerType: gui.PointerTypeTouch, ID: 2, EventType: events.PointerUp, Position: geometry.Point{X: 100, Y: 24}},
	} {
		if err := d.DispatchEvent(h, event); err != nil {
			t.Fatal(err)
		}
	}
	if s.Value() != .3125 || !s.editing {
		t.Fatal("第二指接管同一控件", s.Value())
	}
	if err := d.DispatchEvent(h, events.PointerEvent{PointerType: gui.PointerTypeTouch, ID: 1, EventType: events.PointerCancel}); err != nil {
		t.Fatal(err)
	}
	s.SetValue(0)
	touch := func(kind events.EventType, x float32) {
		t.Helper()
		if err := d.DispatchEvent(h, events.PointerEvent{PointerType: gui.PointerTypeTouch, ID: 1, EventType: kind, Position: geometry.Point{X: x, Y: 24}}); err != nil {
			t.Fatal(err)
		}
	}
	touch(events.PointerDown, 90)
	if s.Value() != 0 {
		t.Fatal("轻点按下提前改值")
	}
	touch(events.PointerUp, 90)
	if math.Abs(float64(s.Value()-float32(19.0/24))) > 1e-6 {
		t.Fatal("轻点轨道无效", s.Value())
	}
}

func TestSliderLayoutSnapshotAndPixels(t *testing.T) {
	s := NewSlider()
	if got := s.Measure(layout.Unbounded()); got.Size != (geometry.Size{Width: 160, Height: 32}) || got.HasBaseline {
		t.Fatal("自然尺寸错误", got)
	}
	s.SetOrientation(layout.DirectionVertical)
	if got := s.Measure(layout.Unbounded()); got.Size != (geometry.Size{Width: 32, Height: 160}) {
		t.Fatal("垂直尺寸错误", got)
	}
	s.SetRange(-1, 1)
	s.SetStep(.1)
	s.SetValue(.5)
	info := s.Snapshot()
	if info.Role != RoleSlider || info.Range.Value != .5 || info.Range.Min != -1 || info.Range.Max != 1 || info.Range.Direction != layout.DirectionVertical || info.Attributes[SliderInfoKey].(SliderInfo).Step != .1 {
		t.Fatal("语义范围错误", info)
	}
	info.Range.Value = 0
	if s.Value() != .5 {
		t.Fatal("快照引用可变状态")
	}
	if _, err := json.Marshal(info); err != nil {
		t.Fatal(err)
	}
	// 透明背景，预乘 sRGB RGBA8；采样轨道/滑块内部，避开 AA。
	// 半透明红色应为 (128,0,0,128)，允许一个字节舍入误差。
	useProgressApplication(t, &progressTestApplication{sheet: style.Sheet(
		style.Name("slider").Part("track").BackgroundColor(color.NRGBA{R: 255, A: 128}).BorderWidth(0).Radius(2),
		style.Name("slider").Part("fill").BackgroundColor(color.RGBA{G: 255, A: 255}).BorderWidth(0).Radius(2),
		style.Name("slider").Part("thumb").BackgroundColor(color.RGBA{B: 255, A: 255}).BorderWidth(0),
	)})
	for _, scale := range []float32{1, 1.25, 2} {
		for _, vertical := range []bool{false, true} {
			out := new(progressPixelSurface)
			p, err := software.NewPainter(out)
			if err != nil {
				t.Fatal(err)
			}
			s = NewSlider()
			s.SetValue(.5)
			if vertical {
				s.SetOrientation(layout.DirectionVertical)
				s.Arrange(geometry.Rect(0, 0, 48, 124))
			} else {
				s.Arrange(geometry.Rect(0, 0, 124, 48))
			}
			p.Begin(180*scale, 180*scale, scale)
			p.Clear(graphics.Color{})
			p.SetTransform(geometry.Translate(10, 8))
			p.SetClipRect(geometry.Rect(10, 8, 124, 124))
			s.Paint(checkPixelPainter{native: p})
			p.End()
			p.Destroy()
			pixel := func(x, y float32) color.RGBA { return out.pixels.RGBAAt(int((x+10)*scale), int((y+8)*scale)) }
			x, y := float32(62), float32(24)
			if vertical {
				x, y = y, x
			}
			if pixel(x, y) != (color.RGBA{B: 255, A: 255}) {
				t.Fatal("滑块中心颜色错误", scale, vertical, pixel(x, y))
			}
			if vertical {
				x, y = 24, 100
			} else {
				x, y = 24, 24
			}
			if pixel(x, y) != (color.RGBA{G: 255, A: 255}) {
				t.Fatal("已选轨道错误", scale, vertical, pixel(x, y))
			}
			if vertical {
				x, y = 24, 24
			} else {
				x, y = 100, 24
			}
			got := pixel(x, y)
			if math.Abs(float64(got.R)-128) > 1 || math.Abs(float64(got.A)-128) > 1 || got.G != 0 || got.B != 0 {
				t.Fatal("轨道预乘合成错误", got)
			}
		}
	}
}

func TestSliderFocusFitsEndpoints(t *testing.T) {
	// 使用惰性宿主及正常 Tab/指针输入，不创建原生窗口。透明底，预乘 sRGB RGBA8。
	// 红色为普通描边，绿色为焦点描边；焦点应替换普通描边且位于原 18 DIP 手柄内。
	old := gui.App
	gui.App = &separatorApp{}
	t.Cleanup(func() { gui.App = old })
	for _, scale := range []float32{1, 1.25, 2} {
		for _, vertical := range []bool{false, true} {
			for _, value := range []float32{0, .5, 1} {
				for _, body := range []color.RGBA{{R: 255, G: 255, B: 255, A: 255}, {R: 236, G: 236, B: 238, A: 255}} {
					s := NewSlider()
					s.SetValue(value)
					scope := gui.NewStyleScope()
					scope.SetStyleSheet(style.Sheet(
						style.Name("slider").Part("track").BackgroundColor(color.Transparent).BorderWidth(0),
						style.Name("slider").Part("fill").BackgroundColor(color.Transparent).BorderWidth(0),
						style.Name("slider").Part("thumb").BackgroundColor(body).BorderColor(color.RGBA{R: 255, A: 255}).BorderWidth(1),
						style.Name("slider").Part("focus").State(style.FocusVisible).BorderColor(color.RGBA{G: 255, A: 255}).BorderWidth(3),
					))
					scope.SetChild(s)
					host := gui.NewPopover(nil, nil)
					t.Cleanup(host.Destroy)
					host.SetWidget(scope)
					size := geometry.Size{Width: 128, Height: 32}
					if vertical {
						s.SetOrientation(layout.DirectionVertical)
						size.Width, size.Height = size.Height, size.Width
					}
					scope.Arrange(geometry.Rectangle{Size: size})
					s.Arrange(geometry.Rectangle{Size: size})
					out := new(progressPixelSurface)
					p, err := software.NewPainter(out)
					if err != nil {
						t.Fatal(err)
					}
					t.Cleanup(p.Destroy)
					draw := func() {
						p.Begin(180*scale, 180*scale, scale)
						p.Clear(graphics.Color{})
						// 宽松 clip 不会掩盖越界几何；真实树遍历会按控件边界裁剪。
						p.SetClipRect(geometry.Rect(0, 0, 180, 180))
						p.SetTransform(geometry.Translate(20, 20))
						s.Paint(checkPixelPainter{native: p})
						p.End()
					}
					draw()
					// 1x 水平中点在 (84,36)。像素 (81,27) 跨过半径 9 的外缘，
					// 完全位于半径 8 的内圆之外；透明底上只能留下预乘红色。
					checkEdge := scale == 1 && !vertical && value == .5
					if c := out.pixels.RGBAAt(81, 27); checkEdge && (c.A == 0 || c.A == 255 || c.R != c.A || c.G != 0 || c.B != 0) {
						t.Fatal("手柄外缘重复合成了底色", c)
					}
					normal := append([]byte(nil), out.pixels.Pix...)
					if err := host.DispatchEvent(events.KeyEvent{EventType: events.KeyDown, Key: events.KeyTab}); err != nil {
						t.Fatal(err)
					}
					if !s.FocusVisible() {
						t.Fatal("Tab 未建立键盘焦点")
					}
					draw()
					if c := out.pixels.RGBAAt(81, 27); checkEdge && (c.A == 0 || c.A == 255 || c.G != c.A || c.R != 0 || c.B != 0) {
						t.Fatal("焦点外缘重复合成了底色", c)
					}
					// 固定输入对应的独立几何预期：128 DIP 主轴，两端 14 DIP，半径 9 DIP。
					center := geometry.Point{X: 14 + 100*value, Y: 16}
					if vertical {
						center = geometry.Point{X: 16, Y: 128 - (14 + 100*value)}
					}
					left := int(math.Floor(float64((20 + center.X - 9) * scale)))
					right := int(math.Ceil(float64((20 + center.X + 9) * scale)))
					top := int(math.Floor(float64((20 + center.Y - 9) * scale)))
					bottom := int(math.Ceil(float64((20 + center.Y + 9) * scale)))
					painted, green := 0, 0
					for y := 0; y < out.pixels.Bounds().Dy(); y++ {
						for x := 0; x < out.pixels.Bounds().Dx(); x++ {
							c := out.pixels.RGBAAt(x, y)
							if c.A == 0 {
								continue
							}
							painted++
							if float32(x) < 20*scale || float32(y) < 20*scale || float32(x+1) > (20+size.Width)*scale || float32(y+1) > (20+size.Height)*scale {
								t.Fatalf("焦点圈越界 scale=%g vertical=%v value=%g pixel=(%d,%d)", scale, vertical, value, x, y)
							}
							if x < left || x >= right || y < top || y >= bottom {
								t.Fatalf("焦点扩大了手柄：scale=%g vertical=%v value=%g pixel=(%d,%d)", scale, vertical, value, x, y)
							}
							// 白/灰白表面和绿色焦点不应产生 R>B；允许一个字节舍入。
							if int(c.R) > int(c.B)+1 {
								t.Fatal("焦点叠加了普通红色描边", c)
							}
							if int(c.G) > int(c.R)+8 && int(c.G) > int(c.B)+8 {
								green++
							}
						}
					}
					if painted < 40 || green < 20 {
						t.Fatal("手柄或焦点描边没有绘制")
					}
					if got := out.pixels.RGBAAt(int((20+center.X)*scale), int((20+center.Y)*scale)); got != body {
						t.Fatal("焦点改变了手柄表面", got, body)
					}
					for _, kind := range []events.EventType{events.PointerDown, events.PointerUp} {
						buttons := events.PointerButtonLeftDown
						if kind == events.PointerUp {
							buttons = 0
						}
						if err := host.DispatchEvent(events.PointerEvent{EventType: kind, Position: center, Button: events.PointerButtonLeft, Buttons: buttons}); err != nil {
							t.Fatal(err)
						}
					}
					if s.FocusVisible() || s.Value() != value {
						t.Fatal("鼠标聚焦保留键盘提示或移动手柄")
					}
					draw()
					if !bytes.Equal(normal, out.pixels.Pix) {
						t.Fatal("鼠标聚焦没有恢复普通手柄轮廓")
					}
					p.Destroy()
					host.Destroy()
				}
			}
		}
	}
}
