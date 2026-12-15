package gui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/graphics/software"
	"github.com/golang-gui/goui/platform/typography"
	"github.com/golang-gui/goui/style"
)

func TestButtonSnapshot(t *testing.T) {
	button := NewButton()
	button.SetID("confirm")
	button.Arrange(geometry.Rect(1, 2, 80, 30))

	info := button.Snapshot()
	if info.ID != "confirm" {
		t.Fatalf("unexpected snapshot id: %q", info.ID)
	}
	if info.Role != RoleButton {
		t.Fatalf("unexpected snapshot role: %q", info.Role)
	}
	if !info.Focusable {
		t.Fatal("button should be focusable")
	}
	if info.Text != "" {
		t.Fatalf("button should not own content text, got %q", info.Text)
	}
	if len(info.Actions) != 1 || info.Actions[0] != ActionClick {
		t.Fatalf("unexpected snapshot actions: %v", info.Actions)
	}
}

func TestButtonKeyboardActivationAfterTab(t *testing.T) {
	for _, key := range []events.Key{events.KeySpace, events.KeyEnter} {
		t.Run(fmt.Sprint(key), func(t *testing.T) {
			button := NewButton()
			win := testWindowWithSurface(&window{})
			win.SetWidget(button)
			t.Cleanup(win.Destroy)
			clicks := 0
			button.ConnectClicked(func() { clicks++ })
			_ = win.DispatchEvent(shortcutPress(events.KeyTab, 0))
			if !button.Focused() || !button.FocusVisible() {
				t.Fatal("Tab did not focus the button")
			}
			press := func(mod events.Modifiers, repeat bool) bool {
				handled := false
				_ = win.DispatchEvent(events.KeyEvent{EventType: events.KeyDown, Key: key, Modifiers: mod, Repeat: repeat, Handled: &handled})
				return handled
			}
			if !press(0, false) || clicks != 1 {
				t.Fatal("focused button did not activate")
			}
			if !press(0, true) || clicks != 1 {
				t.Fatal("repeat reactivated button")
			}
			_ = win.DispatchEvent(events.KeyEvent{EventType: events.KeyUp, Key: key})
			if clicks != 1 || press(events.ModifierControl, false) || clicks != 1 {
				t.Fatal("release or modified key activated button")
			}
			button.SetEnabled(false)
			press(0, false)
			if clicks != 1 {
				t.Fatal("disabled button activated")
			}
			button.SetEnabled(true)
			win.SetFocusedWidget(button)
			button.ConnectClicked(win.Destroy)
			button.ConnectClicked(func() { t.Fatal("callback ran after destruction") })
			press(0, false)
		})
	}
}

func TestButtonKeyboardFeedback(t *testing.T) {
	for _, key := range []events.Key{events.KeySpace, events.KeyEnter} {
		t.Run(fmt.Sprint(key), func(t *testing.T) {
			q := newTimerTestQueue(t)
			win := testWindowWithSurface(&window{})
			win.app = q.app
			defer win.Destroy()
			b := NewButton()
			win.SetWidget(b)
			clicks := 0
			b.ConnectClicked(func() {
				clicks++
				if !b.State().Has(style.Pressed | style.FocusVisible) {
					t.Fatal("点击回调未观察到按下及键盘焦点")
				}
			})
			_ = win.DispatchEvent(shortcutPress(events.KeyTab, 0))
			down := func() { _ = win.DispatchEvent(shortcutPress(key, 0)) }
			up := func() {
				_ = win.DispatchEvent(events.KeyEvent{EventType: events.KeyUp, Key: key, Modifiers: events.ModifierShift})
			}
			down()
			q.advance(20 * time.Millisecond)
			up()
			q.advance(43 * time.Millisecond)
			if clicks != 1 || !b.State().Has(style.Pressed) || len(q.posts) != 0 {
				t.Fatal("短按应立即点击并从按下起保留 64ms 反馈")
			}
			q.advance(time.Millisecond)
			q.dispatch(t)
			if b.State().Has(style.Pressed) || !b.FocusVisible() || clicks != 1 {
				t.Fatal("短按结束后应只保留焦点")
			}

			// 上一轮定时唤醒已投递，新按下必须使其失效。
			down()
			up()
			q.advance(64 * time.Millisecond)
			down()
			q.dispatch(t)
			q.advance(time.Second)
			_ = win.DispatchEvent(events.KeyEvent{EventType: events.KeyDown, Key: key, Repeat: true})
			_ = win.DispatchEvent(events.KeyEvent{EventType: events.KeyUp, Key: events.KeyA})
			if clicks != 3 || !b.State().Has(style.Pressed) {
				t.Fatal("长按被旧回调或其他键打断，或发生重复点击")
			}
			up()
			if clicks != 3 || b.State().Has(style.Pressed) || len(q.s.queue) != 0 {
				t.Fatal("长按松开未立即结束")
			}
		})
	}
}

func TestButtonKeyboardFeedbackCancellation(t *testing.T) {
	for _, action := range []string{"转移焦点", "窗口失焦", "隐藏", "禁用", "卸载", "销毁"} {
		t.Run(action, func(t *testing.T) {
			for _, released := range []bool{false, true} {
				q := newTimerTestQueue(t)
				win := testWindowWithSurface(&window{})
				win.app = q.app
				defer win.Destroy()
				b := NewButton()
				group := NewButtonGroup()
				group.AddChild(b)
				group.AddChild(NewButton())
				win.SetWidget(group)
				_ = win.DispatchEvent(shortcutPress(events.KeyTab, 0))
				_ = win.DispatchEvent(shortcutPress(events.KeySpace, 0))
				if released {
					_ = win.DispatchEvent(events.KeyEvent{EventType: events.KeyUp, Key: events.KeySpace})
				}
				if !b.State().Has(style.Pressed) {
					t.Fatal("未建立反馈")
				}
				switch action {
				case "转移焦点":
					_ = win.DispatchEvent(shortcutPress(events.KeyTab, 0))
				case "窗口失焦":
					_ = win.DispatchEvent(events.FocusEvent{Focused: false})
				case "隐藏":
					group.SetVisible(false)
				case "禁用":
					group.SetEnabled(false)
					group.SetEnabled(true)
				case "卸载":
					win.SetWidget(nil)
				case "销毁":
					win.Destroy()
				}
				if b.State().Has(style.Pressed) || len(q.s.queue) != 0 {
					t.Fatalf("取消后仍保留键盘反馈，已松开=%v", released)
				}
			}
		})
	}
}

func TestButtonKeyboardFeedbackInPopover(t *testing.T) {
	for _, action := range []string{"窗口失焦", "结束模态"} {
		t.Run(action, func(t *testing.T) {
			p, _, _, app := placementFixture(t, geometry.Rect(0, 0, 1000, 1000))
			win := app.windows[0]
			b := NewButton()
			p.SetWidget(b)
			p.SetModal(true)
			if err := p.Show(); err != nil {
				t.Fatal(err)
			}
			_ = win.DispatchEvent(shortcutPress(events.KeyTab, 0))
			_ = win.DispatchEvent(shortcutPress(events.KeyEnter, 0))
			if !b.State().Has(style.Pressed) {
				t.Fatal("弹层内未建立键盘反馈")
			}
			if action == "窗口失焦" {
				_ = win.DispatchEvent(events.FocusEvent{Focused: false})
			} else {
				p.SetModal(false)
			}
			if b.State().Has(style.Pressed) || !b.Focused() || !p.Visible() {
				t.Fatal("弹层不再接收按键时应取消反馈并保留逻辑焦点")
			}
		})
	}
}

func TestButtonKeyboardAndPointerFeedback(t *testing.T) {
	for _, touch := range []bool{false, true} {
		t.Run(fmt.Sprintf("touch=%t", touch), func(t *testing.T) {
			q := newTimerTestQueue(t)
			win := testWindowWithSurface(&window{})
			win.app = q.app
			defer win.Destroy()
			b := NewButton()
			win.SetWidget(b)
			b.Arrange(geometry.Rect(0, 0, 80, 30))
			pointer := func(kind events.EventType) {
				if touch {
					touchInput(t, win, 1, kind, 10, 10)
				} else {
					_ = win.DispatchEvent(events.PointerEvent{EventType: kind, Button: events.PointerButtonLeft, Position: geometry.Point{X: 10, Y: 10}})
				}
			}
			_ = win.DispatchEvent(shortcutPress(events.KeyTab, 0))
			_ = win.DispatchEvent(shortcutPress(events.KeySpace, 0))
			pointer(events.PointerDown)
			pointer(events.PointerUp)
			q.advance(time.Second)
			if touch {
				q.dispatch(t)
			}
			if !b.State().Has(style.Pressed) {
				t.Fatal("指针反馈结束不应清除键盘按下状态")
			}
			_ = win.DispatchEvent(shortcutPress(events.KeyEnter, 0))
			q.advance(time.Second)
			_ = win.DispatchEvent(events.KeyEvent{EventType: events.KeyUp, Key: events.KeySpace})
			if !b.State().Has(style.Pressed) {
				t.Fatal("Enter 仍按住时释放 Space 不应清除反馈")
			}
			pointer(events.PointerDown)
			q.advance(time.Second)
			_ = win.DispatchEvent(events.KeyEvent{EventType: events.KeyUp, Key: events.KeyEnter})
			if !b.State().Has(style.Pressed) {
				t.Fatal("释放键盘不应清除指针反馈")
			}
			pointer(events.PointerUp)
			if b.State().Has(style.Pressed) {
				t.Fatal("全部松开后仍保留按下状态")
			}
		})
	}
}

func TestButtonKeyboardDoesNotActivateFromEditableChild(t *testing.T) {
	button := NewButton()
	child := newTestWidget()
	child.SetFocusable(true)
	button.SetChild(child)
	win := testWindowWithSurface(&window{})
	win.SetWidget(button)
	defer win.Destroy()
	win.SetFocusedWidget(child)
	button.ConnectClicked(func() { t.Fatal("child input activated parent button") })
	for _, key := range []events.Key{events.KeySpace, events.KeyEnter} {
		_ = win.DispatchEvent(shortcutPress(key, 0))
	}
}

func TestButtonFocusVisiblePixels(t *testing.T) {
	for _, kind := range []struct {
		name string
		new  func() Bin
	}{
		{"Button", func() Bin { return NewButton() }},
		{"MenuButton", func() Bin { return NewMenuButton() }},
	} {
		for _, scale := range []float32{1, 2} {
			t.Run(fmt.Sprintf("%s/%gx", kind.name, scale), func(t *testing.T) {
				setTestApplication(t, nil)
				backend, err := software.NewPainter(&widgetRenderSurface{})
				if err != nil {
					t.Fatal(err)
				}
				defer backend.Destroy()
				button := kind.new()
				win := testWindowWithSurface(&window{surfaceBase: surfaceBase{rootBase: rootBase{painter: backend}}})
				win.SetWidget(button)
				defer win.SetWidget(nil)
				button.Arrange(geometry.Rect(0, 0, 80, 30))
				softBorder := color.RGBA{R: 102, G: 147, B: 217, A: 255}
				check := func(want uint8, border color.RGBA, borderWidth int) {
					t.Helper()
					img, err := RenderWidget(button, scale)
					if err != nil {
						t.Fatal(err)
					}
					// Straight edges and interior, away from rounded corners/text.
					// Opaque premultiplied sRGB bytes: exact assertions (there is
					// no translucent tint or partial edge coverage at these points).
					body := color.RGBA{R: want, G: want, B: want, A: 255}
					pixels := int(scale)
					// Sample every physical pixel through the entire border and
					// the first interior pixel on all four sides (2/4 pixels at
					// 1x/2x for the default 2 DIP border).
					for depth := 0; depth <= borderWidth*pixels; depth++ {
						wantColor := body
						if depth < borderWidth*pixels {
							wantColor = border
						}
						for _, point := range []image.Point{{X: 40 * pixels, Y: depth}, {X: 40 * pixels, Y: 30*pixels - 1 - depth}, {X: depth, Y: 15 * pixels}, {X: 80*pixels - 1 - depth, Y: 15 * pixels}} {
							got := color.RGBAModel.Convert(img.At(point.X, point.Y)).(color.RGBA)
							if got != wantColor {
								t.Fatalf("pixel at %v (depth=%d px): %v want %v", point, depth, got, wantColor)
							}
						}
					}
					if got := color.RGBAModel.Convert(img.At(40*pixels, 15*pixels)).(color.RGBA); got != body {
						t.Fatalf("focus changed the interior: %v want %v", got, body)
					}
					if button.Rect() != geometry.Rect(0, 0, 80, 30) || img.Bounds() != image.Rect(0, 0, 80*int(scale), 30*int(scale)) {
						t.Fatal("focus changed layout or expanded rendering bounds")
					}
					if got := color.RGBAModel.Convert(img.At(0, 0)).(color.RGBA); got != (color.RGBA{}) {
						t.Fatalf("focus squared off the rounded corner: %v", got)
					}
				}
				check(210, color.RGBA{R: 210, G: 210, B: 210, A: 255}, 0)
				_ = win.DispatchEvent(shortcutPress(events.KeyTab, 0))
				check(210, softBorder, 2)
				if kind.name == "Button" {
					for _, key := range []events.Key{events.KeySpace, events.KeyEnter} {
						_ = win.DispatchEvent(shortcutPress(key, 0))
						check(180, softBorder, 2)
						_ = win.DispatchEvent(events.KeyEvent{EventType: events.KeyUp, Key: key})
						check(210, softBorder, 2)
					}
				}
				_ = win.DispatchEvent(events.PointerEvent{EventType: events.PointerMove, Position: geometry.Point{X: 10, Y: 10}})
				check(230, softBorder, 2) // Hover background is untouched.
				_ = win.DispatchEvent(events.PointerEvent{EventType: events.PointerDown, Position: geometry.Point{X: 10, Y: 10}, Button: events.PointerButtonLeft, Buttons: events.PointerButtonLeftDown})
				if !button.Focused() || button.FocusVisible() {
					t.Fatal("pointer press did not preserve focus while hiding the hint")
				}
				check(180, color.RGBA{R: 180, G: 180, B: 180, A: 255}, 0)
				_ = win.DispatchEvent(events.PointerEvent{EventType: events.PointerUp, Position: geometry.Point{X: 100, Y: 100}, Button: events.PointerButtonLeft})
				_ = win.DispatchEvent(events.PointerEvent{EventType: events.PointerMove, Position: geometry.Point{X: 100, Y: 100}})
				check(210, color.RGBA{R: 210, G: 210, B: 210, A: 255}, 0)
				// Generic Focused rules still control pointer focus; the more
				// specific default FocusVisible border controls keyboard focus.
				rules := append(DefaultStyleRules(), style.Name("button").Part("focus").State(style.Focused).
					BorderColor(color.RGBA{R: 255, A: 255}).BorderWidth(3))
				App.SetStyleSheet(style.Sheet(rules...))
				for _, keyboard := range []bool{false, true} {
					if keyboard {
						_ = win.DispatchEvent(shortcutPress(events.KeyTab, 0))
					}
					if keyboard {
						check(210, softBorder, 2)
					} else {
						check(210, color.RGBA{R: 255, A: 255}, 3)
					}
				}
				// Explicit keyboard overrides remain available, including disabling
				// the border without changing its underlying normal background.
				App.SetStyleSheet(style.Sheet(append(rules, style.Name("button").Part("focus").State(style.FocusVisible).BorderWidth(0))...))
				check(210, color.RGBA{R: 210, G: 210, B: 210, A: 255}, 0)
				for _, width := range []int{1, 3} {
					App.SetStyleSheet(style.Sheet(append(rules, style.Name("button").Part("focus").State(style.FocusVisible).
						BorderColor(color.RGBA{R: 255, A: 255}).BorderWidth(float32(width)))...))
					check(210, color.RGBA{R: 255, A: 255}, width)
				}
				child := newPainterTestWidget(func(p Painter) {
					p.FillRect(geometry.Rect(0, 0, 8, 8), graphics.RGB(0, 0, 255))
				})
				button.SetChild(child)
				child.Arrange(geometry.Rect(36, 11, 8, 8))
				img, err := RenderWidget(button, scale)
				if err != nil {
					t.Fatal(err)
				}
				if got := color.RGBAModel.Convert(img.At(40*int(scale), 15*int(scale))).(color.RGBA); got != (color.RGBA{B: 255, A: 255}) {
					t.Fatalf("focus border covered child painting: %v", got)
				}
			})
		}
	}
}

func TestButtonUsesWidgetBaseLayoutAndPaint(t *testing.T) {
	button := NewButton()
	child := newPaintCountingWidget()
	// Sized well above the skeleton floor so this test isolates the delegate +
	// padding behavior. The default button padding is 6, added on every side.
	manager := &testLayoutManager{
		measureSize: geometry.Size{Width: 120, Height: 60},
	}
	button.SetLayoutManager(manager)
	button.SetChild(child)

	size := button.Measure(layout.Loose(geometry.Size{Width: 300, Height: 200}))
	if size.Size != (geometry.Size{Width: 132, Height: 72}) {
		t.Fatalf("unexpected measured size: %+v", size)
	}
	if len(manager.measured) != 1 || layoutChildWidget(manager.measured[0]) != child {
		t.Fatalf("layout measured unexpected children: %v", manager.measured)
	}

	button.Arrange(geometry.Rect(0, 0, 80, 30))
	if manager.arrangeRect != geometry.Rect(6, 6, 68, 18) {
		t.Fatalf("unexpected layout arrange rect: %+v", manager.arrangeRect)
	}
	// 替身布局器只记录参数；绘制遍历现在只调用有可绘制分配的子控件。
	child.Arrange(manager.arrangeRect)

	backend := new(recordingPainterBackend)
	paintWidget(button, newPainter(backend, geometry.Rect(0, 0, 80, 30)))
	if child.paints != 1 {
		t.Fatalf("automatic traversal should paint the child, got %d", child.paints)
	}
}

func TestButtonDefaultLayoutCentersContent(t *testing.T) {
	button := NewButton()
	child := newSizedWidget(geometry.Size{Width: 20, Height: 10})
	button.SetChild(child)

	button.Arrange(geometry.Rect(0, 0, 80, 30))
	if child.Rect() != geometry.Rect(30, 10, 20, 10) {
		t.Fatalf("unexpected centered child rect: %+v", child.Rect())
	}
}

func TestButtonExplicitFillLayoutArrangesContent(t *testing.T) {
	button := NewButton()
	button.SetLayoutManager(layout.NewFillLayout())
	child := newTestWidget()
	button.SetChild(child)

	button.Arrange(geometry.Rect(0, 0, 80, 30))

	// Content is inset by the default button padding (6) on every side.
	if child.Rect() != geometry.Rect(6, 6, 68, 18) {
		t.Fatalf("unexpected child rect: %+v", child.Rect())
	}
}

func TestButtonEmptyKeepsVisibleSkeleton(t *testing.T) {
	// A button with no content must not collapse to zero; it keeps at least a
	// font-derived skeleton so it stays visible and clickable (no user SetMinSize
	// needed). The floor is a line-height square, so it never drops below the
	// line height on either axis regardless of padding.
	button := NewButton()

	size := button.Measure(layout.Loose(geometry.Size{Width: 500, Height: 500}))

	minSkeleton := textLineHeight(defaultFontSize)
	if size.Width < minSkeleton || size.Height < minSkeleton {
		t.Fatalf("empty button collapsed: %+v (want at least %v on each axis)", size, minSkeleton)
	}
}

func TestButtonMeasurePropagatesContentBaselineThroughPadding(t *testing.T) {
	button := NewButton()
	button.SetLayoutManager(&testLayoutManager{
		measureSize:     geometry.Size{Width: 30, Height: 18},
		measureBaseline: 14,
		hasBaseline:     true,
	})
	button.SetChild(newTestWidget())

	measured := button.Measure(layout.Loose(geometry.Size{Width: 300, Height: 100}))
	if !measured.HasBaseline || measured.Baseline != 20 {
		t.Fatalf("button baseline should include default padding: %+v", measured)
	}
}

func TestButtonContentBaselineMatchesArrangement(t *testing.T) {
	constructors := []struct {
		name          string
		make          func() Bin
		naturalHeight float32
	}{
		{"Button", func() Bin { return NewButton() }, max(22, textLineHeight(defaultFontSize)+12)},
		{"MenuButton", func() Bin { return NewMenuButton() }, 22},
	}
	for _, constructor := range constructors {
		t.Run(constructor.name, func(t *testing.T) {
			cases := []struct {
				name     string
				min, max geometry.Size
				parent   layout.Constraint
				want     geometry.Size
			}{
				{name: "natural", parent: layout.Unbounded(), want: geometry.Size{Width: 32, Height: constructor.naturalHeight}},
				{name: "minimum", min: geometry.Size{Width: 80, Height: 50}, parent: layout.Unbounded(), want: geometry.Size{Width: 80, Height: 50}},
				{name: "maximum", max: geometry.Size{Width: 20, Height: 16}, parent: layout.Unbounded(), want: geometry.Size{Width: 20, Height: 16}},
				{name: "max-wins", min: geometry.Size{Width: 80, Height: 50}, max: geometry.Size{Width: 20, Height: 16}, parent: layout.Unbounded(), want: geometry.Size{Width: 20, Height: 16}},
				{name: "parent-wins", max: geometry.Size{Width: 20, Height: 16}, parent: layout.Tight(geometry.Size{Width: 100, Height: 60}), want: geometry.Size{Width: 100, Height: 60}},
				{name: "smaller-than-padding", parent: layout.Tight(geometry.Size{Width: 8, Height: 6}), want: geometry.Size{Width: 8, Height: 6}},
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					button := constructor.make()
					button.SetMinSize(tc.min)
					button.SetMaxSize(tc.max)
					child := &baselineSizedWidget{measurement: layout.MeasuredWithBaseline(
						geometry.Size{Width: 20, Height: 10}, 7,
					)}
					button.SetChild(child)
					measured := button.Measure(tc.parent)
					if measured.Size != tc.want || !measured.HasBaseline {
						t.Fatalf("measurement=%+v, want size=%+v with baseline", measured, tc.want)
					}
					button.Arrange(geometry.Rectangle{Pos: geometry.Point{X: 13, Y: 17}, Size: measured.Size})
					actual := child.Rect()
					if math.Abs(float64(actual.X-(measured.Width-actual.Width)/2)) > 0.0001 ||
						math.Abs(float64(actual.Y-(measured.Height-actual.Height)/2)) > 0.0001 {
						t.Fatalf("child not centered: parent=%+v child=%+v", measured.Size, actual)
					}
					if math.Abs(float64(measured.Baseline-(actual.Y+7))) > 0.0001 {
						t.Fatalf("baseline=%v does not match child baseline=%v", measured.Baseline, actual.Y+7)
					}
				})
			}
		})
	}
}

func TestCenteredButtonParticipatesInBaselineRow(t *testing.T) {
	button := NewButton()
	button.SetMinSize(geometry.Size{Height: 50})
	content := &baselineSizedWidget{measurement: layout.MeasuredWithBaseline(geometry.Size{Width: 20, Height: 10}, 7)}
	button.SetChild(content)
	label := &baselineSizedWidget{measurement: layout.MeasuredWithBaseline(geometry.Size{Width: 30, Height: 18}, 14)}
	row := NewLinearBox(layout.DirectionHorizontal)
	row.SetCrossAlign(layout.CrossBaseline)
	row.AddChild(label)
	row.AddChild(button)
	measured := row.Measure(layout.Unbounded())
	row.Arrange(geometry.Rectangle{Size: measured.Size})
	if label.Rect().Y+14 != button.Rect().Y+content.Rect().Y+7 {
		t.Fatalf("baseline mismatch: label=%+v button=%+v content=%+v", label.Rect(), button.Rect(), content.Rect())
	}
}

func TestButtonMeasuresWrappingContentWithinOwnMaximum(t *testing.T) {
	button := NewButton()
	button.SetMaxSize(geometry.Size{Width: 52})
	child := new(wrappingButtonChild)
	button.SetChild(child)
	measured := button.Measure(layout.Unbounded())
	if measured.Size != (geometry.Size{Width: 52, Height: 32}) {
		t.Fatalf("button did not measure two lines within its maximum width: %+v", measured)
	}
	button.Arrange(geometry.Rectangle{Size: measured.Size})
	if child.Rect() != geometry.Rect(6, 6, 40, 20) || measured.Baseline != 13 {
		t.Fatalf("wrapping content changed between Measure and Arrange: child=%+v measured=%+v", child.Rect(), measured)
	}
}

type wrappingButtonChild struct{ WidgetBase }

func (w *wrappingButtonChild) Measure(c layout.Constraint) layout.Measurement {
	size := geometry.Size{Width: 80, Height: 10}
	if c.Max.Width < size.Width {
		size.Width = c.Max.Width
		size.Height = 20
	}
	return layout.MeasuredWithBaseline(c.Clamp(size), 7)
}

func TestButtonPaintsBackgroundForPointerStates(t *testing.T) {
	button := NewButton()
	button.Arrange(geometry.Rect(0, 0, 80, 30))
	win := testWindowWithSurface(&window{})
	win.SetWidget(button)

	painter := new(testButtonBackgroundPainter)
	button.Paint(painter)
	if painter.brush != graphics.RGB(210, 210, 210) {
		t.Fatalf("unexpected normal background: %+v", painter.brush)
	}

	if err := win.DispatchEvent(events.PointerEvent{
		EventType: events.PointerMove,
		Position:  geometry.Point{X: 10, Y: 10},
	}); err != nil {
		t.Fatal(err)
	}
	painter = new(testButtonBackgroundPainter)
	button.Paint(painter)
	if painter.brush != graphics.RGB(230, 230, 230) {
		t.Fatalf("unexpected hover background: %+v", painter.brush)
	}

	if err := win.DispatchEvent(events.PointerEvent{
		EventType: events.PointerMove,
		Position:  geometry.Point{X: 100, Y: 100},
	}); err != nil {
		t.Fatal(err)
	}
	painter = new(testButtonBackgroundPainter)
	button.Paint(painter)
	if painter.brush != graphics.RGB(210, 210, 210) {
		t.Fatalf("unexpected hover leave background: %+v", painter.brush)
	}

	if err := win.DispatchEvent(events.PointerEvent{
		EventType: events.PointerMove,
		Position:  geometry.Point{X: 10, Y: 10},
	}); err != nil {
		t.Fatal(err)
	}
	if err := win.DispatchEvent(events.PointerEvent{
		EventType: events.PointerDown,
		Position:  geometry.Point{X: 10, Y: 10},
		Button:    events.PointerButtonLeft,
		Buttons:   events.PointerButtonLeftDown,
	}); err != nil {
		t.Fatal(err)
	}
	painter = new(testButtonBackgroundPainter)
	button.Paint(painter)
	if painter.brush != graphics.RGB(180, 180, 180) {
		t.Fatalf("unexpected pressed background: %+v", painter.brush)
	}

	if err := win.DispatchEvent(events.PointerEvent{
		EventType: events.PointerMove,
		Position:  geometry.Point{X: 100, Y: 100},
	}); err != nil {
		t.Fatal(err)
	}
	painter = new(testButtonBackgroundPainter)
	button.Paint(painter)
	if painter.brush != graphics.RGB(210, 210, 210) {
		t.Fatalf("unexpected pressed leave background: %+v", painter.brush)
	}
}
func TestButtonHoverUsesContainedChildHover(t *testing.T) {
	button := NewButton()
	child := newTestWidget()
	button.SetChild(child)
	button.Arrange(geometry.Rect(0, 0, 80, 30))
	child.Arrange(geometry.Rect(0, 0, 80, 30))
	win := testWindowWithSurface(&window{})
	win.SetWidget(button)

	if err := win.DispatchEvent(events.PointerEvent{
		EventType: events.PointerMove,
		Position:  geometry.Point{X: 10, Y: 10},
	}); err != nil {
		t.Fatal(err)
	}

	painter := new(testButtonBackgroundPainter)
	button.Paint(painter)
	if painter.brush != graphics.RGB(230, 230, 230) {
		t.Fatalf("button should hover while child is hovered, got %+v", painter.brush)
	}
}

func TestButtonClickedSignal(t *testing.T) {
	button := NewButton()
	button.Arrange(geometry.Rect(0, 0, 80, 30))
	win := testWindowWithSurface(&window{})
	win.SetWidget(button)

	clicked := 0
	button.ConnectClicked(func() {
		clicked++
	})

	if err := win.DispatchEvent(events.PointerEvent{
		EventType: events.PointerDown,
		Position:  geometry.Point{X: 10, Y: 10},
		Button:    events.PointerButtonLeft,
		Buttons:   events.PointerButtonLeftDown,
	}); err != nil {
		t.Fatal(err)
	}
	if err := win.DispatchEvent(events.PointerEvent{
		EventType: events.PointerUp,
		Position:  geometry.Point{X: 10, Y: 10},
		Button:    events.PointerButtonLeft,
	}); err != nil {
		t.Fatal(err)
	}

	if clicked != 1 {
		t.Fatalf("unexpected clicked count: %d", clicked)
	}
}

func TestButtonClickedSignalThroughChildContent(t *testing.T) {
	button := NewButton()
	child := newTestWidget()
	button.SetChild(child)
	button.Arrange(geometry.Rect(0, 0, 80, 30))
	child.Arrange(geometry.Rect(0, 0, 80, 30))
	win := testWindowWithSurface(&window{})
	win.SetWidget(button)

	clicked := 0
	button.ConnectClicked(func() {
		clicked++
	})

	if err := win.DispatchEvent(events.PointerEvent{
		EventType: events.PointerDown,
		Position:  geometry.Point{X: 10, Y: 10},
		Button:    events.PointerButtonLeft,
		Buttons:   events.PointerButtonLeftDown,
	}); err != nil {
		t.Fatal(err)
	}
	if err := win.DispatchEvent(events.PointerEvent{
		EventType: events.PointerUp,
		Position:  geometry.Point{X: 10, Y: 10},
		Button:    events.PointerButtonLeft,
	}); err != nil {
		t.Fatal(err)
	}

	if clicked != 1 {
		t.Fatalf("unexpected clicked count: %d", clicked)
	}
}

func TestButtonClickHandlesChildDownAndButtonUp(t *testing.T) {
	button := NewButton()
	child := newTestWidget()
	button.SetChild(child)
	button.Arrange(geometry.Rect(0, 0, 80, 30))
	child.Arrange(geometry.Rect(0, 0, 80, 30))
	win := testWindowWithSurface(&window{})
	win.SetWidget(button)

	clicked := 0
	button.ConnectClicked(func() {
		clicked++
	})

	if err := win.DispatchEvent(events.PointerEvent{
		EventType: events.PointerDown,
		Position:  geometry.Point{X: 10, Y: 10},
		Button:    events.PointerButtonLeft,
		Buttons:   events.PointerButtonLeftDown,
	}); err != nil {
		t.Fatal(err)
	}

	child.SetVisible(false)
	if err := win.DispatchEvent(events.PointerEvent{
		EventType: events.PointerUp,
		Position:  geometry.Point{X: 10, Y: 10},
		Button:    events.PointerButtonLeft,
	}); err != nil {
		t.Fatal(err)
	}

	if clicked != 1 {
		t.Fatalf("unexpected clicked count: %d", clicked)
	}
}

func TestButtonClickIsCanceledAfterPointerLeaves(t *testing.T) {
	button := NewButton()
	button.Arrange(geometry.Rect(0, 0, 80, 30))
	win := testWindowWithSurface(&window{})
	win.SetWidget(button)

	clicked := 0
	button.ConnectClicked(func() {
		clicked++
	})

	if err := win.DispatchEvent(events.PointerEvent{
		EventType: events.PointerDown,
		Position:  geometry.Point{X: 10, Y: 10},
		Button:    events.PointerButtonLeft,
		Buttons:   events.PointerButtonLeftDown,
	}); err != nil {
		t.Fatal(err)
	}
	if err := win.DispatchEvent(events.PointerEvent{
		EventType: events.PointerMove,
		Position:  geometry.Point{X: 100, Y: 100},
		Buttons:   events.PointerButtonLeftDown,
	}); err != nil {
		t.Fatal(err)
	}
	if err := win.DispatchEvent(events.PointerEvent{
		EventType: events.PointerMove,
		Position:  geometry.Point{X: 10, Y: 10},
		Buttons:   events.PointerButtonLeftDown,
	}); err != nil {
		t.Fatal(err)
	}
	if err := win.DispatchEvent(events.PointerEvent{
		EventType: events.PointerUp,
		Position:  geometry.Point{X: 10, Y: 10},
		Button:    events.PointerButtonLeft,
	}); err != nil {
		t.Fatal(err)
	}

	if clicked != 0 {
		t.Fatalf("unexpected clicked count: %d", clicked)
	}
}

func TestButtonDoesNotClickWithoutPointerDown(t *testing.T) {
	button := NewButton()
	button.Arrange(geometry.Rect(0, 0, 80, 30))
	win := testWindowWithSurface(&window{})
	win.SetWidget(button)

	clicked := 0
	button.ConnectClicked(func() {
		clicked++
	})

	if err := win.DispatchEvent(events.PointerEvent{
		EventType: events.PointerUp,
		Position:  geometry.Point{X: 10, Y: 10},
		Button:    events.PointerButtonLeft,
	}); err != nil {
		t.Fatal(err)
	}

	if clicked != 0 {
		t.Fatalf("unexpected clicked count: %d", clicked)
	}
}

func TestButtonIgnoresNonLeftButton(t *testing.T) {
	button := NewButton()
	button.Arrange(geometry.Rect(0, 0, 80, 30))
	win := testWindowWithSurface(&window{})
	win.SetWidget(button)

	clicked := 0
	button.ConnectClicked(func() {
		clicked++
	})

	if err := win.DispatchEvent(events.PointerEvent{
		EventType: events.PointerDown,
		Position:  geometry.Point{X: 10, Y: 10},
		Button:    events.PointerButtonRight,
		Buttons:   events.PointerButtonRightDown,
	}); err != nil {
		t.Fatal(err)
	}
	if err := win.DispatchEvent(events.PointerEvent{
		EventType: events.PointerUp,
		Position:  geometry.Point{X: 10, Y: 10},
		Button:    events.PointerButtonRight,
	}); err != nil {
		t.Fatal(err)
	}

	if clicked != 0 {
		t.Fatalf("unexpected clicked count: %d", clicked)
	}
}

func TestButtonSetChildReplaces(t *testing.T) {
	button := NewButton()
	first := newPaintCountingWidget()
	second := newPaintCountingWidget()

	// SetChild is the single-content API; it replaces the previous content.
	button.SetChild(first)
	if button.Child() != first {
		t.Fatal("SetChild should set the content")
	}
	children := button.Children()
	if len(children) != 1 || children[0] != first {
		t.Fatalf("content should be the only child, got %v", children)
	}

	button.SetChild(second)
	if button.Child() != second {
		t.Fatal("SetChild should replace the previous content")
	}
	children = button.Children()
	if len(children) != 1 || children[0] != second {
		t.Fatalf("content should be the only child after replace, got %v", children)
	}

	// Clear via SetChild(nil).
	button.SetChild(nil)
	if button.Child() != nil {
		t.Fatal("SetChild(nil) should clear the content")
	}
	if len(button.Children()) != 0 {
		t.Fatal("children should be empty after clear")
	}
}

func TestButtonAddChildBypassIsRefused(t *testing.T) {
	button := NewButton()
	label := NewLabel("stray")

	// Direct mounting on a Bin without SetChild registration is refused: the
	// child slot stays empty and the tree stays clean.
	button.WidgetBase.AddChild(button, label)
	if button.Child() != nil {
		t.Fatal("direct AddChild must not desync the child slot")
	}
	if len(button.Children()) != 0 {
		t.Fatalf("direct AddChild must be refused, got children %v", button.Children())
	}

	// The semantic path still works after the refused bypass.
	button.SetChild(label)
	if button.Child() != label || len(button.Children()) != 1 {
		t.Fatal("SetChild should still work after a refused bypass")
	}
}

type paintCountingWidget struct {
	WidgetBase
	paints int
}

func newPaintCountingWidget() *paintCountingWidget {
	return new(paintCountingWidget)
}

func (w *paintCountingWidget) Paint(p Painter) {
	w.paints++
}

type testButtonBackgroundPainter struct {
	fillPath        graphics.Path
	rect            geometry.Rectangle
	radius          float32
	brush           graphics.Brush
	boxBrush        graphics.Brush
	drawRect        geometry.Rectangle
	drawRadius      float32
	drawStrokeWidth float32
	drawBrush       graphics.Brush
}

func (p *testButtonBackgroundPainter) Save()               {}
func (p *testButtonBackgroundPainter) Restore()            {}
func (p *testButtonBackgroundPainter) PixelScale() float32 { return 1 }

func (p *testButtonBackgroundPainter) NewImage(src image.Image) (graphics.Image, error) {
	return newTestNativeImage(src), nil
}

func (p *testButtonBackgroundPainter) IntersectClipRect(rect geometry.Rectangle) {}
func (p *testButtonBackgroundPainter) SetClipRect(rect geometry.Rectangle)       {}

func (p *testButtonBackgroundPainter) FillRect(rect geometry.Rectangle, brush graphics.Brush) {
	p.rect = rect
	p.brush = brush
	p.boxBrush = brush
}

func (*testButtonBackgroundPainter) SetPixelSnap(PixelSnapMode)                         {}
func (p *testButtonBackgroundPainter) SnapRect(r geometry.Rectangle) geometry.Rectangle { return r }

func (p *testButtonBackgroundPainter) FillRoundRect(rect geometry.Rectangle, radius float32, brush graphics.Brush) {
	p.rect = rect
	p.radius = radius
	p.brush = brush
	p.boxBrush = brush
}

func (p *testButtonBackgroundPainter) FillEllipse(center geometry.Point, xRadius, yRadius float32, brush graphics.Brush) {
}

func (p *testButtonBackgroundPainter) FillPath(path graphics.Path, brush graphics.Brush) {
	p.fillPath = path
	p.brush = brush
}

func (p *testButtonBackgroundPainter) DrawLine(p0, p1 geometry.Point, strokeWidth float32, brush graphics.Brush) {
}

func (p *testButtonBackgroundPainter) DrawRect(rect geometry.Rectangle, strokeWidth float32, brush graphics.Brush) {
	p.drawRect = rect
	p.drawStrokeWidth = strokeWidth
	p.drawBrush = brush
}

func (p *testButtonBackgroundPainter) DrawRoundRect(rect geometry.Rectangle, radius, strokeWidth float32, brush graphics.Brush) {
	p.drawRect = rect
	p.drawRadius = radius
	p.drawStrokeWidth = strokeWidth
	p.drawBrush = brush
}

func (p *testButtonBackgroundPainter) DrawEllipse(center geometry.Point, xRadius, yRadius, strokeWidth float32, brush graphics.Brush) {
}

func (p *testButtonBackgroundPainter) DrawPath(path graphics.Path, strokeWidth float32, brush graphics.Brush) {
}

func (p *testButtonBackgroundPainter) DrawTextLayout(origin geometry.Point, layout typography.TextLayout) {
}

func (p *testButtonBackgroundPainter) DrawImage(rect geometry.Rectangle, img graphics.Image) {}
func (p *testButtonBackgroundPainter) SetTransform(matrix geometry.Transform)                {}

func (p *testButtonBackgroundPainter) DrawBoxShadow(rect geometry.Rectangle, radius geometry.CornerRadius, shadow graphics.BoxShadow) {
}

func (p *testButtonBackgroundPainter) ClearPath(path graphics.Path) {}

func TestButtonAsymmetricPadding(t *testing.T) {
	button := NewButton()
	button.SetPadding(geometry.Insets{Left: 10, Top: 2, Right: 6, Bottom: 4})
	button.SetLayoutManager(&testLayoutManager{
		measureSize:     geometry.Size{Width: 20, Height: 30},
		measureBaseline: 7,
		hasBaseline:     true,
	})
	button.SetChild(newTestWidget())

	measured := button.Measure(layout.Unbounded())
	if measured.Size != (geometry.Size{Width: 36, Height: 36}) || !measured.HasBaseline || measured.Baseline != 9 {
		t.Fatalf("asymmetric padding measure = %+v", measured)
	}

	filled := NewButton()
	filled.SetPadding(geometry.Insets{Left: 10, Top: 2, Right: 6, Bottom: 4})
	filled.SetLayoutManager(layout.NewFillLayout())
	filled.SetChild(newTestWidget())
	filled.Arrange(geometry.Rect(0, 0, 100, 60))
	if got := filled.Child().Rect(); got != geometry.Rect(10, 2, 84, 54) {
		t.Fatalf("asymmetric padding arrange = %+v", got)
	}
}

// --- 按钮组成员、布局与连接边缘 ---

// 无背景、预乘RGBA：接缝与外框的交点应满覆盖，不能因斜切端点而变浅。
// 各段主轴长度为40／32 DIP，在所测缩放上接缝均对齐物理像素；
// 分别验证完整直边像素，将路径闭合缺口与独立AA层的分数像素拼接区分。
func TestButtonGroupSeamEnds(t *testing.T) {
	for _, vertical := range []bool{false, true} {
		for _, scale := range []float32{1, 1.25, 1.5, 2} {
			for _, width := range []float32{1, 2, 4} {
				for _, radius := range []geometry.CornerRadius{geometry.UniformCornerRadius(8), {TopLeft: 24, TopRight: 2, BottomRight: 12, BottomLeft: 4}} {
					for _, alpha := range []uint8{128, 255} {
						t.Run(fmt.Sprintf("vertical=%v/%gx/w%g/r%v/a%d", vertical, scale, width, radius, alpha), func(t *testing.T) {
							setTestApplication(t, nil)
							backend, err := software.NewPainter(&widgetRenderSurface{})
							if err != nil {
								t.Fatal(err)
							}
							defer backend.Destroy()
							ink := color.RGBA{R: 60, G: 80, B: 110, A: alpha}
							scope := NewStyleScope()
							scope.SetStyleSheet(style.Sheet(style.Name("seam").BorderColor(ink).BorderWidth(width).CornerRadius(radius)))
							group := NewButtonGroup()
							scope.SetChild(group)
							win := testWindowWithSurface(&window{surfaceBase: surfaceBase{rootBase: rootBase{painter: backend}}})
							win.SetWidget(scope)
							defer win.Destroy()
							for range 3 {
								b := NewButton()
								b.SetStyleName("seam")
								b.SetMinSize(geometry.Size{Width: 40, Height: 32})
								group.AddChild(b)
							}
							size, along, across := geometry.Size{Width: 120, Height: 32}, float32(40), float32(32)
							if vertical {
								group.SetDirection(layout.DirectionVertical)
								size, along, across = geometry.Size{Width: 40, Height: 96}, 32, 40
							}
							group.Arrange(geometry.Rectangle{Size: size})
							img, err := RenderWidget(group, scale)
							if err != nil {
								t.Fatal(err)
							}
							checked := 0
							for _, edge := range []float32{0, across - width} {
								for cross := int(math.Ceil(float64(edge * scale))); cross < int(math.Floor(float64((edge+width)*scale))); cross++ {
									for _, seam := range []float32{along, along * 2} {
										for axis := int((seam - width - 1) * scale); axis < int((seam+width+1)*scale); axis++ {
											x, y := axis, cross
											if vertical {
												x, y = cross, axis
											}
											got := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
											for c, value := range []uint8{got.R, got.G, got.B, got.A} {
												want := []uint8{ink.R, ink.G, ink.B, ink.A}[c]
												if delta := int(value) - int(want); delta < -2 || delta > 2 {
													t.Fatalf("接缝端点(%d,%d)不连续：%v，预期满覆盖%v", x, y, got, ink)
												}
											}
											checked++
										}
									}
								}
							}
							if checked == 0 {
								t.Fatal("未检查到满覆盖交点")
							}
							if radius, _ := WidgetStyle(group.Children()[0], "seam", "").CornerRadius(); radius == (geometry.CornerRadius{}) {
								t.Fatal("回归未使用圆角样式")
							}
						})
					}
				}
			}
		}
	}
}

func TestButtonGroupLayoutAndMembership(t *testing.T) {
	group := NewButtonGroup()
	children := []Widget{NewButton(), NewMenuButton(), NewButton()}
	for _, child := range children {
		child.SetMinSize(geometry.Size{Width: 40, Height: 40})
		group.AddChild(child)
	}
	if got := group.Measure(layout.Unbounded()).Size; got != (geometry.Size{Width: 120, Height: 40}) {
		t.Fatal("没有按子项自然尺寸测量", got)
	}
	group.Arrange(geometry.Rect(0, 0, 120, 50))
	for i, child := range children {
		if child.Parent() != group || child.Rect() != geometry.Rect(float32(i)*40, 0, 40, 50) {
			t.Fatal("没有零间距连排或交叉轴拉伸", child.Rect())
		}
	}
	children[1].SetVisible(false)
	group.MoveChildBefore(children[2], children[0])
	group.SetDirection(layout.DirectionVertical)
	group.Arrange(geometry.Rect(0, 0, 70, 80))
	if children[2].Rect() != geometry.Rect(0, 0, 70, 40) || children[0].Rect() != geometry.Rect(0, 40, 70, 40) {
		t.Fatal("隐藏或重排后布局错误")
	}
	corners, edge, ok := buttonSegment(children[2])
	if !ok || corners != buttonTopLeft|buttonTopRight || edge != 2 {
		t.Fatal("垂直首项几何错误", corners, edge)
	}
	group.RemoveChild(children[0])
	corners, edge, ok = buttonSegment(children[2])
	if !ok || corners != buttonAllCorners || edge != -1 {
		t.Fatal("单项没有完整轮廓")
	}
	if children[0].base().destroyed || children[0].Parent() != nil {
		t.Fatal("移除错误销毁了子项")
	}
	info := group.Snapshot()
	if info.Role != RoleVBox || info.Focusable || len(info.Actions) != 0 || len(info.Children) != 2 || info.Children[0].Role != RoleButton {
		t.Fatal("容器语义或子树错误", info)
	}
}

// 像素是预乘 sRGB RGBA。中段整数对齐的直线不含部分覆盖，逐字节精确断言；
// 圆角只采样确定在轮廓外的角点，不比较后端抗锯齿曲线。
func TestButtonGroupPixels(t *testing.T) {
	for _, vertical := range []bool{false, true} {
		for _, scale := range []float32{1, 2} {
			t.Run(fmt.Sprintf("vertical=%v/%gx", vertical, scale), func(t *testing.T) {
				setTestApplication(t, nil)
				backend, err := software.NewPainter(&widgetRenderSurface{})
				if err != nil {
					t.Fatal(err)
				}
				defer backend.Destroy()
				bg, line := color.RGBA{R: 40, G: 100, B: 150, A: 255}, color.RGBA{A: 255}
				scope := NewStyleScope()
				scope.SetStyleSheet(style.Sheet(style.Name("button").BackgroundColor(bg).BorderColor(line).BorderWidth(1).Radius(8), style.Name("button").Part("focus").BorderColor(color.RGBA{R: 255, A: 255}).BorderWidth(2).Radius(8)))
				group := NewButtonGroup()
				scope.SetChild(group)
				win := testWindowWithSurface(&window{surfaceBase: surfaceBase{rootBase: rootBase{painter: backend}}})
				win.SetWidget(scope)
				defer win.Destroy()
				for range 3 {
					button := NewButton()
					button.SetMinSize(geometry.Size{Width: 40, Height: 30})
					group.AddChild(button)
				}
				size := geometry.Size{Width: 120, Height: 30}
				if vertical {
					group.SetDirection(layout.DirectionVertical)
					size = geometry.Size{Width: 40, Height: 90}
				}
				group.Arrange(geometry.Rectangle{Size: size})
				img, err := RenderWidget(group, scale)
				if err != nil {
					t.Fatal(err)
				}
				pixel := func(x, y int, want color.RGBA) {
					t.Helper()
					got := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
					if got != want {
						t.Fatalf("像素(%d,%d)=%v，预期%v", x, y, got, want)
					}
				}
				n := int(scale)
				pixel(0, 0, color.RGBA{})
				pixel(int(size.Width)*n-1, int(size.Height)*n-1, color.RGBA{})
				// 前项不画尾边，后项只拥有 1 DIP 的前边；每条接缝两侧都是背景。
				for _, seam := range []int{1, 2} {
					for depth := -2 * n; depth <= 2*n; depth++ {
						want := bg
						if depth >= 0 && depth < n {
							want = line
						}
						if vertical {
							pixel(20*n, seam*30*n+depth, want)
						} else {
							pixel(seam*40*n+depth, 15*n, want)
						}
					}
				}
				// 内侧角为直角；外侧角保留圆角。
				if vertical {
					pixel(3*n, 29*n, bg)
				} else {
					pixel(39*n, 3*n, bg)
				}
				if !vertical {
					_ = win.DispatchEvent(shortcutPress(events.KeyTab, 0))
					if !group.Children()[0].FocusVisible() {
						t.Fatal("焦点没有落到首按钮")
					}
					img, err = RenderWidget(group, scale)
					if err != nil {
						t.Fatal(err)
					}
					// 焦点必须补齐首项右侧边，不受共享接缝省略影响。
					pixel(39*n, 15*n, color.RGBA{R: 255, A: 255})
					pixel(37*n, 15*n, bg)
				}
			})
		}
	}
}
