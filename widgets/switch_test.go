package widgets

import (
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/golang-gui/goui/animation"
	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/graphics/software"
	"github.com/golang-gui/goui/style"
	"github.com/golang-gui/goui/theme/modern"
)

func switchInput() (*Switch, *tabInputHost, *gui.EventDispatcher) {
	b := NewSwitch()
	b.Arrange(geometry.Rect(0, 0, 120, 32))
	return b, &tabInputHost{root: b, focus: b}, new(gui.EventDispatcher)
}

func switchKey(t *testing.T, d *gui.EventDispatcher, h *tabInputHost, key events.Key, repeat bool) {
	t.Helper()
	if err := d.DispatchEvent(h, events.KeyEvent{EventType: events.KeyDown, Key: key, Repeat: repeat}); err != nil {
		t.Fatal(err)
	}
}

func TestSwitchSettersAndInput(t *testing.T) {
	b, h, d := switchInput()
	changes := 0
	b.ConnectChange(func(checked bool) {
		if checked != b.Checked() {
			t.Fatal("uncommitted signal")
		}
		changes++
	})
	if b.Checked() || !b.Animated() || !b.Enabled() || !b.Focusable() || b.Padding() != geometry.UniformInsets(6) {
		t.Fatal("unexpected defaults")
	}
	b.SetChecked(true)
	b.SetChecked(false)
	if changes != 0 {
		t.Fatal("setter emitted Change")
	}
	// Track and empty noninteractive content region both use valid-release clicks.
	for _, x := range []float32{16, 90} {
		before := b.Checked()
		dispatchTabPointer(t, d, h, events.PointerDown, x, 16)
		if b.Checked() != before {
			t.Fatal("changed before release")
		}
		dispatchTabPointer(t, d, h, events.PointerUp, x, 16)
	}
	if b.Checked() || changes != 2 {
		t.Fatal("click sequence incorrect")
	}
	// A press starting outside the track cannot turn into a switch drag.
	dispatchTabPointer(t, d, h, events.PointerDown, 90, 16)
	dispatchTabPointer(t, d, h, events.PointerMove, 150, 16)
	dispatchTabPointer(t, d, h, events.PointerUp, 150, 16)
	if b.Checked() || changes != 2 || b.State().Has(style.Pressed) {
		t.Fatal("outside release activated")
	}
	switchKey(t, d, h, events.KeySpace, false)
	switchKey(t, d, h, events.KeySpace, true)
	if !b.Checked() || changes != 3 {
		t.Fatal("key repeat toggled")
	}
	switchKey(t, d, h, events.KeyEnter, false)
	if b.Checked() || changes != 4 {
		t.Fatal("Enter failed")
	}
	b.SetEnabled(false)
	switchKey(t, d, h, events.KeySpace, false)
	if b.Checked() || !b.Focusable() || gui.IsEnabled(b) || changes != 4 {
		t.Fatal("disabled switch activated")
	}
	b.SetFocusable(false)
	b.SetEnabled(true)
	if b.Focusable() {
		t.Fatal("enabled lost focusable preference")
	}
	for _, value := range []float32{-1, float32(math.NaN()), float32(math.Inf(1))} {
		b.SetPadding(geometry.UniformInsets(value))
		if b.Padding() != (geometry.Insets{}) {
			t.Fatal("invalid padding retained")
		}
	}
}

func TestSwitchDragAndCancellation(t *testing.T) {
	for _, tc := range []struct {
		name    string
		initial bool
		end     float32
		want    bool
		changes int
	}{
		{"on", false, 32, true, 1}, {"off", true, 16, false, 1},
		{"same-off", false, 21, false, 0}, {"same-on", true, 27, true, 0},
		{"mid-off", false, 24, false, 0}, {"mid-on", true, 24, true, 0},
		{"captured-outside", false, 150, true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, h, d := switchInput()
			b.SetAnimated(false)
			b.SetChecked(tc.initial)
			changes := 0
			b.ConnectChange(func(bool) { changes++ })
			x := float32(16)
			if tc.initial {
				x = 32
			}
			dispatchTabPointer(t, d, h, events.PointerDown, x, 16)
			dispatchTabPointer(t, d, h, events.PointerMove, tc.end, 16)
			if !b.drag.Dragging() || b.Checked() != tc.initial || changes != 0 {
				t.Fatal("drag changed committed state / failed to capture")
			}
			b.SetChecked(tc.initial) // A rebuild with the old committed value must not cancel.
			if !b.drag.Dragging() {
				t.Fatal("same setter canceled drag")
			}
			dispatchTabPointer(t, d, h, events.PointerUp, tc.end, 16)
			if b.Checked() != tc.want || changes != tc.changes || b.position != b.target() || b.drag.Dragging() {
				t.Fatalf("drag result checked=%v position=%v changes=%d", b.Checked(), b.position, changes)
			}
		})
	}
	for _, kind := range []string{"escape", "focus", "disabled", "hidden", "setter"} {
		t.Run(kind, func(t *testing.T) {
			b, h, d := switchInput()
			changes := 0
			b.ConnectChange(func(bool) { changes++ })
			dispatchTabPointer(t, d, h, events.PointerDown, 16, 16)
			dispatchTabPointer(t, d, h, events.PointerMove, 28, 16)
			switch kind {
			case "escape":
				switchKey(t, d, h, events.KeyEscape, false)
			case "focus":
				if err := d.DispatchEvent(h, events.FocusEvent{Focused: false}); err != nil {
					t.Fatal(err)
				}
			case "disabled":
				b.SetEnabled(false)
			case "hidden":
				b.SetVisible(false)
			case "setter":
				b.SetChecked(true)
			}
			dispatchTabPointer(t, d, h, events.PointerUp, 28, 16)
			if b.Checked() != (kind == "setter") || changes != 0 || b.drag.Dragging() || b.State().Has(style.Pressed) || b.position != b.target() {
				t.Fatal("canceled drag committed / retained interaction")
			}
		})
	}
	// A vertical drag must remain available to a parent gesture controller.
	b, h, d := switchInput()
	parent := gui.NewLinearBox(layout.DirectionVertical)
	parent.AddChild(b)
	parent.Arrange(geometry.Rect(0, 0, 120, 32))
	b.Arrange(geometry.Rect(0, 0, 120, 32))
	h.root = parent
	outer := gui.NewDragEventController()
	outer.SetThreshold(4)
	parent.AddEventController(outer)
	dispatchTabPointer(t, d, h, events.PointerDown, 16, 16)
	dispatchTabPointer(t, d, h, events.PointerMove, 17, 25)
	if !outer.Dragging() || b.drag.Dragging() {
		t.Fatal("switch stole vertical parent drag")
	}
	dispatchTabPointer(t, d, h, events.PointerUp, 17, 25)
	if b.Checked() {
		t.Fatal("vertical drag became click")
	}
}

func TestSwitchContentAndReentry(t *testing.T) {
	b, h, d := switchInput()
	child := new(gui.WidgetBase)
	child.SetLayoutManager(checkBaselineLayout{})
	clicks := 0
	click := gui.NewClickEventController()
	click.ConnectClicked(func(_ gui.EventContext, _ gui.ClickInfo) {
		clicks++
	})
	child.AddEventController(click)
	b.SetChild(child)
	b.Arrange(geometry.Rect(0, 0, 120, 32))
	dispatchTabPointer(t, d, h, events.PointerDown, 60, 16)
	dispatchTabPointer(t, d, h, events.PointerUp, 60, 16)
	if clicks != 1 || b.Checked() || b.State().Has(style.Pressed) {
		t.Fatal("interactive child also activated parent")
	}
	child.RemoveEventController(click)
	dispatchTabPointer(t, d, h, events.PointerDown, 60, 16)
	dispatchTabPointer(t, d, h, events.PointerUp, 60, 16)
	if !b.Checked() {
		t.Fatal("noninteractive content failed to activate")
	}
	for _, destroy := range []bool{false, true} {
		b, h, d := switchInput()
		owner := gui.NewPopover(nil, nil)
		owner.SetWidget(b)
		late := 0
		b.ConnectChange(func(bool) {
			if destroy {
				owner.Destroy()
			} else {
				b.SetChecked(false)
			}
		})
		b.ConnectChange(func(bool) { late++ })
		dispatchTabPointer(t, d, h, events.PointerDown, 16, 16)
		dispatchTabPointer(t, d, h, events.PointerUp, 16, 16)
		if late != 0 || destroy && b.Root() != nil || !destroy && b.Checked() {
			t.Fatal("stale notification survived callback")
		}
		owner.Destroy()
	}
}

func TestSwitchLayoutAndSnapshot(t *testing.T) {
	b := NewSwitch()
	if m := b.Measure(layout.Unbounded()); m.Size != (geometry.Size{Width: 48, Height: 32}) || m.HasBaseline {
		t.Fatalf("empty measure=%+v", m)
	}
	child := new(gui.WidgetBase)
	child.SetID("content")
	child.SetLayoutManager(checkBaselineLayout{})
	b.SetChild(child)
	m := b.Measure(layout.Unbounded())
	b.Arrange(geometry.Rectangle{Size: m.Size})
	if m.Size != (geometry.Size{Width: 96, Height: 32}) || !m.HasBaseline || m.Baseline != 19 || child.Rect() != geometry.Rect(50, 10, 40, 12) {
		t.Fatalf("child layout=%+v measure=%+v", child.Rect(), m)
	}
	b.Arrange(geometry.Rect(0, 0, 200, 80))
	if r := b.trackRect(); r.Width != 36 || r.Height != 20 {
		t.Fatal("track expanded with available space")
	}
	b.SetPadding(geometry.Insets{})
	b.Arrange(geometry.Rect(0, 0, 18, 10))
	if b.trackRect().Size != (geometry.Size{Width: 18, Height: 10}) {
		t.Fatal("tight track did not scale uniformly")
	}
	b.SetChecked(true)
	info := b.Snapshot()
	if info.Role != RoleSwitch || len(info.Children) != 1 || info.Children[0].ID != "content" || info.Selected || info.Attributes[SwitchInfoKey].(SwitchInfo).Checked != true {
		t.Fatal("incorrect semantics")
	}
	data, err := json.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Attributes map[string]struct{ Checked bool }
	}
	if json.Unmarshal(data, &decoded) != nil || !decoded.Attributes[SwitchInfoKey].Checked {
		t.Fatal("nonserializable selection")
	}
	b.SetChecked(false)
	if !info.Attributes[SwitchInfoKey].(SwitchInfo).Checked {
		t.Fatal("snapshot aliases state")
	}
	b.SetEnabled(false)
	if info := b.Snapshot(); info.Enabled || len(info.Actions) != 0 || !info.Focusable {
		t.Fatal("disabled semantics advertise activation")
	}
	child.SetVisible(false)
	b.SetPadding(geometry.UniformInsets(6))
	if m := b.Measure(layout.Unbounded()); m.HasBaseline || m.Width != 48 {
		t.Fatal("hidden child retained gap / baseline")
	}
}

func TestSwitchAnimation(t *testing.T) {
	for _, tc := range []struct {
		elapsed time.Duration
		want    float32
	}{{-time.Second, 0}, {0, 0}, {30 * time.Millisecond, .578125}, {60 * time.Millisecond, .875}, {120 * time.Millisecond, 1}, {time.Second, 1}} {
		progress := min(1, max(0, float64(tc.elapsed)/float64(switchDuration)))
		if got := animation.Float32(0, 1, animation.EaseOutCubic(progress)); got != tc.want {
			t.Fatalf("position at %s=%v want %v", tc.elapsed, got, tc.want)
		}
		if got := animation.Float32(1, 0, animation.EaseOutCubic(progress)); got != 1-tc.want {
			t.Fatal("reverse animation differs")
		}
	}
	app := &progressTestApplication{}
	useProgressApplication(t, app)
	host := newProgressTestHost()
	b := NewSwitch()
	host.WidgetBase.AddChild(host, b)
	b.Arrange(geometry.Rect(0, 0, 48, 32))
	host.root.err = errors.New("schedule")
	b.SetChecked(true)
	if len(app.timers) != 0 || b.transition.Running() || b.position != 1 {
		t.Fatal("frame request failure froze transition")
	}
	host.root.err = nil
	b.SetChecked(false)
	host.root.frames.Emit(time.Now().Add(60 * time.Millisecond))
	position := b.position
	b.stopAnimation()
	if b.position != position || b.transition.Running() || position < 0 || position > .125 {
		t.Fatalf("Stop changed cached position: %v", b.position)
	}
	b.SetChecked(true)
	if b.position != position || !b.transition.Running() || !b.Checked() {
		t.Fatal("retarget lost the last displayed sample")
	}
	connections := host.root.connects
	b.SetChecked(true)
	if !b.transition.Running() || host.root.connects != connections {
		t.Fatal("same setter restarted / snapped animation")
	}
	b.SetAnimated(false)
	if b.transition.Running() || b.position != 1 {
		t.Fatal("animation disable did not finish")
	}
	b.SetAnimated(true)
	b.SetChecked(false)
	host.WidgetBase.RemoveChild(b)
	if b.mounted || b.transition.Running() || b.position != 0 {
		t.Fatal("unmount retained animation")
	}
	owner := gui.NewPopover(nil, nil)
	owner.SetWidget(b)
	b.SetChecked(true)
	owner.Destroy()
	if b.mounted || b.transition.Running() {
		t.Fatal("destroy retained animation")
	}
}

func TestSwitchSoftwarePixels(t *testing.T) {
	// Premultiplied sRGB RGBA8, interior centers away from AA boundaries.
	// Half-alpha red is (128,0,0,128); one byte rounding is allowed.
	red, blue := color.NRGBA{R: 255, A: 128}, color.RGBA{B: 255, A: 255}
	useProgressApplication(t, &progressTestApplication{sheet: style.Sheet(
		style.Name("switch").Part("track").BackgroundColor(red).BorderWidth(0).Radius(10),
		style.Name("switch").Part("track-checked").BackgroundColor(red).BorderWidth(0).Radius(10),
		style.Name("switch").Part("thumb").BackgroundColor(blue).BorderWidth(0),
		style.Name("switch").Part("thumb-checked").BackgroundColor(blue).BorderWidth(0),
	)})
	for _, scale := range []float32{1, 2} {
		b := NewSwitch()
		b.Arrange(geometry.Rect(0, 0, 48, 32))
		out := new(progressPixelSurface)
		native, err := software.NewPainter(out)
		if err != nil {
			t.Fatal(err)
		}
		draw := func(checked, transform bool) {
			b.SetChecked(checked)
			native.Begin(100*scale, 70*scale, scale)
			native.Clear(graphics.Color{})
			if transform {
				native.SetTransform(geometry.Translate(10, 8))
				native.SetClipRect(geometry.Rect(10, 8, 40, 32))
			} else {
				native.SetClipRect(geometry.Rect(0, 0, 40, 32))
			}
			b.Paint(checkPixelPainter{native: native})
			native.End()
		}
		pixel := func(x, y int) color.RGBA { return out.pixels.RGBAAt(x*int(scale), y*int(scale)) }
		draw(false, false)
		if pixel(16, 16) != blue || pixel(6, 6).A != 0 || pixel(3, 16).A != 0 {
			t.Fatal("thumb / capsule / padding geometry incorrect")
		}
		if got := pixel(32, 16); math.Abs(float64(got.R)-128) > 1 || math.Abs(float64(got.A)-128) > 1 || got.G != 0 || got.B != 0 {
			t.Fatalf("premultiplied track: %v", got)
		}
		draw(true, true)
		if pixel(42, 24) != blue || pixel(51, 24).A != 0 || pixel(13, 24).A != 0 {
			t.Fatal("translation / window clip / padding incorrect")
		}
		// A 90-degree affine rotation maps local (32,16) to window (44,42).
		native.Begin(100*scale, 70*scale, scale)
		native.Clear(graphics.Color{})
		native.SetClipRect(geometry.Rect(30, 10, 32, 40))
		native.SetTransform(geometry.Transform{A12: -1, A21: 1, TX: 60, TY: 10})
		b.Paint(checkPixelPainter{native: native})
		native.End()
		if pixel(44, 42) != blue || pixel(54, 16).A != 0 {
			t.Fatal("rotated circular thumb / capsule corner incorrect")
		}
		if got := pixel(44, 26); math.Abs(float64(got.R)-128) > 1 || math.Abs(float64(got.A)-128) > 1 || got.G != 0 || got.B != 0 {
			t.Fatalf("rotated alpha track: %v", got)
		}
		native.Destroy()
	}
}

func TestSwitchDefaultSoftwarePixels(t *testing.T) {
	// No custom sheet. Opaque premultiplied sRGB RGBA8, sampled inside the
	// track and thumb away from AA boundaries at both 1x and 2x.
	useProgressApplication(t, new(progressTestApplication))
	for _, scale := range []float32{1, 2} {
		b := NewSwitch()
		b.SetAnimated(false)
		b.Arrange(geometry.Rect(0, 0, 48, 32))
		out := new(progressPixelSurface)
		native, err := software.NewPainter(out)
		if err != nil {
			t.Fatal(err)
		}
		draw := func() {
			native.Begin(48*scale, 32*scale, scale)
			native.Clear(graphics.Color{})
			b.Paint(checkPixelPainter{native: native})
			native.End()
		}
		pixel := func(x, y int) color.RGBA { return out.pixels.RGBAAt(x*int(scale), y*int(scale)) }
		draw()
		if pixel(16, 16) != (color.RGBA{255, 255, 255, 255}) || pixel(32, 16) != (color.RGBA{199, 199, 201, 255}) {
			t.Fatal("default off track / white thumb missing")
		}
		b.SetChecked(true)
		draw()
		if pixel(16, 16) != (color.RGBA{70, 130, 220, 255}) || pixel(32, 16) != (color.RGBA{255, 255, 255, 255}) {
			t.Fatal("default on track / white thumb missing")
		}
		b.SetEnabled(false)
		draw()
		if pixel(16, 16) != (color.RGBA{193, 203, 217, 255}) || pixel(32, 16) != (color.RGBA{246, 246, 246, 255}) {
			t.Fatal("default disabled track / thumb missing")
		}
		if pixel(6, 6) != (color.RGBA{}) || pixel(3, 16) != (color.RGBA{}) {
			t.Fatal("default switch escaped capsule / padding")
		}
		native.Destroy()
	}
}

func TestSwitchBasicCapsuleCoverage(t *testing.T) {
	// Exercise the automatically applied fallback, not a composed custom sheet.
	testSwitchCapsuleCoverage(t, nil)
}

func TestSwitchModernCapsuleCoverage(t *testing.T) {
	for _, dark := range []bool{false, true} {
		t.Run(fmt.Sprintf("dark=%v", dark), func(t *testing.T) {
			testSwitchCapsuleCoverage(t, modern.Sheet(modern.Options{Dark: dark, AccentColor: color.RGBA{R: 70, G: 130, B: 220, A: 255}}))
		})
	}
}

func testSwitchCapsuleCoverage(t *testing.T, sheet style.StyleSheet) {
	for _, scale := range []float32{1, 1.25, 2} {
		for _, offset := range []float32{0, .25} {
			for _, state := range []style.State{style.Normal, style.Hovered, style.Pressed, style.Disabled} {
				t.Run(fmt.Sprintf("scale=%g/offset=%g/state=%d", scale, offset, state), func(t *testing.T) {
					useProgressApplication(t, &progressTestApplication{sheet: sheet})
					b, host, dispatcher := switchInput()
					b.SetAnimated(false)
					b.SetChecked(true)
					switch state {
					case style.Hovered:
						dispatchTabPointer(t, dispatcher, host, events.PointerMove, 16, 16)
					case style.Pressed:
						dispatchTabPointer(t, dispatcher, host, events.PointerDown, 16, 16)
					case style.Disabled:
						b.SetEnabled(false)
					}
					out := new(progressPixelSurface)
					native, err := software.NewPainter(out)
					if err != nil {
						t.Fatal(err)
					}
					defer native.Destroy()
					native.Begin(100*scale, 40*scale, scale)
					native.Clear(graphics.Color{})
					native.SetTransform(geometry.Translate(offset, offset))
					b.Paint(checkPixelPainter{native: native})
					native.End()

					track := gui.ResolveStyle("switch", "track-checked", state)
					bg, _ := track.BackgroundColor()
					ink := color.RGBAModel.Convert(bg).(color.RGBA)
					if ink.A != 255 {
						t.Fatal("coverage reference requires an opaque track")
					}
					// Sample the left semicircle, where the checked thumb cannot cover
					// the track. The independent reference integrates an exact radius-10
					// circle in physical pixels; it does not redraw the same path.
					// Compare premultiplied sRGB RGBA8 over transparent. Ten byte levels
					// allow 26.6 path quantization, the cubic circle approximation and
					// RGBA8 rounding, but reject the former ~25% double-AA coverage error.
					// 胶囊外框先按物理像素对齐；独立圆面积公式使用更新后的边界，
					// 不调用 Painter 的对齐 helper，也不扩大既有 10/255 容差。
					radius := float64(10 * scale)
					corner := math.Floor(float64((6+offset)*scale) + .5)
					cx, cy := corner+radius, corner+radius
					boundary := 0
					for y := 0; y < out.pixels.Bounds().Dy(); y++ {
						for x := 0; float64(x+1) <= cx; x++ {
							coverage := switchCircleCoverage(x, y, cx, cy, radius)
							if coverage > 0 && coverage < 1 {
								boundary++
							}
							got := out.pixels.RGBAAt(x, y)
							for i, channel := range [4]uint8{got.R, got.G, got.B, got.A} {
								want := float64([4]uint8{ink.R, ink.G, ink.B, ink.A}[i]) * coverage
								if math.Abs(float64(channel)-want) > 10 {
									t.Fatalf("capsule (%d,%d) channel %d=%d want %.2f (coverage %.4f)", x, y, i, channel, want, coverage)
								}
							}
						}
					}
					if boundary == 0 {
						t.Fatal("no antialiased boundary pixels sampled")
					}
				})
			}
		}
	}
}

func switchCircleCoverage(x, y int, cx, cy, radius float64) float64 {
	distance := math.Hypot(float64(x)+.5-cx, float64(y)+.5-cy)
	if distance < radius-1 {
		return 1
	}
	if distance > radius+1 {
		return 0
	}
	const samples = 128
	inside := 0
	for j := 0; j < samples; j++ {
		py := float64(y) + (float64(j)+.5)/samples - cy
		for i := 0; i < samples; i++ {
			px := float64(x) + (float64(i)+.5)/samples - cx
			if px*px+py*py <= radius*radius {
				inside++
			}
		}
	}
	return float64(inside) / (samples * samples)
}

func TestSwitchAsymmetricPadding(t *testing.T) {
	b := NewSwitch()
	child := new(gui.WidgetBase)
	child.SetLayoutManager(checkBaselineLayout{})
	b.SetChild(child)
	b.SetPadding(geometry.Insets{Left: 10, Top: 2, Right: 6, Bottom: 4})

	m := b.Measure(layout.Unbounded())
	if m.Size != (geometry.Size{Width: 100, Height: 26}) || !m.HasBaseline || m.Baseline != 15 {
		t.Fatalf("asymmetric switch measurement/baseline=%+v", m)
	}
	b.Arrange(geometry.Rectangle{Size: m.Size})
	if got := child.Rect(); got != geometry.Rect(54, 6, 40, 12) {
		t.Fatalf("asymmetric switch child=%+v", got)
	}
}

func TestSwitchThumbUsesPaintedTrack(t *testing.T) {
	// 红色轨道不含蓝通道；透明底上的预乘 RGBA8 蓝通道单独表示滑块覆盖率。
	// 用像素面积重心验证圆心，允许 0.03 物理像素的路径/定点量化误差，
	// 不用取整后的包围盒代替重心，否则会漏掉半像素偏移。
	rules := []style.Rule{}
	for _, suffix := range []string{"", "-checked"} {
		rules = append(rules,
			style.Name("switch").Part("track"+suffix).BackgroundColor(color.RGBA{R: 255, A: 255}).BorderWidth(0).Radius(10),
			style.Name("switch").Part("thumb"+suffix).BackgroundColor(color.RGBA{B: 255, A: 255}).BorderWidth(0),
		)
	}
	useProgressApplication(t, &progressTestApplication{sheet: style.Sheet(rules...)})
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, height := range []float32{32, 33, 29.5} {
			for _, offset := range []float32{0, .25, .5, .75} {
				t.Run(fmt.Sprintf("scale=%g/height=%g/offset=%g", scale, height, offset), func(t *testing.T) {
					out := new(progressPixelSurface)
					p, err := software.NewPainter(out)
					if err != nil {
						t.Fatal(err)
					}
					defer p.Destroy()
					b := NewSwitch()
					b.SetAnimated(false)
					b.Arrange(geometry.Rect(0, 0, 48, height))
					// 独立公式：两端在窗口物理坐标取最近整数，再按最终轨道求圆心。
					factor := min(float64(1), float64(height-12)/20)
					edge := func(v float64) float64 { return math.Floor((v+float64(offset))*float64(scale) + .5) }
					left, right := edge(6), edge(6+36*factor)
					top := edge(6 + (float64(height)-12-20*factor)/2)
					bottom := edge(6 + (float64(height)-12+20*factor)/2)
					cy, diameter := (top+bottom)/2, (bottom-top)*.8
					for _, position := range []float32{0, .25, .5, .75, 1} {
						b.SetChecked(position >= .5)
						b.position = position // 包内绘制回归覆盖过渡/拖动的中间位置。
						p.Begin(64*scale, 48*scale, scale)
						p.Clear(graphics.Color{})
						p.SetTransform(geometry.Translate(offset, offset))
						p.SetClipRect(geometry.Rect(0, 0, 64, 48))
						b.Paint(checkPixelPainter{native: p})
						p.End()
						var mass, mx, my, xx, yy float64
						for y := 0; y < out.pixels.Bounds().Dy(); y++ {
							for x := 0; x < out.pixels.Bounds().Dx(); x++ {
								w := float64(out.pixels.RGBAAt(x, y).B) / 255
								px, py := float64(x)+.5, float64(y)+.5
								mass += w
								mx, my = mx+px*w, my+py*w
								xx, yy = xx+px*px*w, yy+py*py*w
							}
						}
						if mass == 0 {
							t.Fatal("滑块没有绘制")
						}
						cx := left + (bottom-top)/2 + float64(position)*(right-left-(bottom-top))
						gx, gy := mx/mass, my/mass
						if math.Abs(gx-cx) > .03 || math.Abs(gy-cy) > .03 {
							t.Fatalf("position=%g 滑块重心=(%.4f,%.4f)，最终轨道要求=(%.4f,%.4f)", position, gx, gy, cx, cy)
						}
						// 圆盘每轴方差为 r²/4；像素面积积分允许 0.2 px² 量化差异。
						wantVariance := diameter * diameter / 16
						for _, variance := range []float64{xx/mass - gx*gx, yy/mass - gy*gy} {
							if math.Abs(variance-wantVariance) > .2 {
								t.Fatalf("滑块圆形/大小改变：variance=%.4f，预期 %.4f", variance, wantVariance)
							}
						}
					}
				})
			}
		}
	}
}

func TestSwitchOpaqueTrackCoverage(t *testing.T) {
	for _, theme := range []struct {
		name  string
		sheet style.StyleSheet
	}{{"Basic", nil}, {"ModernLight", modern.Sheet(modern.Options{})}, {"ModernDark", modern.Sheet(modern.Options{Dark: true})}} {
		for _, checked := range []bool{false, true} {
			for _, state := range []style.State{style.Normal, style.Hovered, style.Pressed, style.Disabled} {
				for _, scale := range []float32{1, 1.25, 1.5, 2} {
					t.Run(fmt.Sprintf("%s/checked=%v/state=%v/scale=%g", theme.name, checked, state, scale), func(t *testing.T) {
						useProgressApplication(t, &progressTestApplication{sheet: theme.sheet})
						b, host, dispatcher := switchInput()
						b.SetAnimated(false)
						b.Arrange(geometry.Rect(0, 0, 48, 33))
						b.SetChecked(checked)
						switch state {
						case style.Hovered:
							dispatchTabPointer(t, dispatcher, host, events.PointerMove, 16, 16)
						case style.Pressed:
							dispatchTabPointer(t, dispatcher, host, events.PointerDown, 16, 16)
						case style.Disabled:
							b.SetEnabled(false)
						}
						p, err := software.NewPainter(new(progressPixelSurface))
						if err != nil {
							t.Fatal(err)
						}
						defer p.Destroy()
						img, err := p.RenderImage(int(48*scale), int(math.Ceil(float64(33*scale))), scale, func() { b.Paint(checkPixelPainter{native: p}) })
						if err != nil {
							t.Fatal(err)
						}
						// 独立胶囊方程：1x 半 DIP 顶边先对齐，半径保持10 DIP。
						// 预乘 sRGB RGBA8，整颗像素连同0.05 px余量在形内时alpha必须255。
						left, top := math.Floor(float64(6*scale)+.5), math.Floor(float64(6.5*scale)+.5)
						radius := float64(10 * scale)
						right := math.Floor(float64(42*scale) + .5)
						inside := 0
						for y := 0; y < img.Bounds().Dy(); y++ {
							for x := 0; x < img.Bounds().Dx(); x++ {
								covered := true
								for _, d := range [][2]float64{{-.05, -.05}, {1.05, -.05}, {-.05, 1.05}, {1.05, 1.05}} {
									px, py := float64(x)+d[0], float64(y)+d[1]
									cx := max(left+radius, min(right-radius, px))
									if math.Hypot(px-cx, py-top-radius) >= radius {
										covered = false
									}
								}
								if covered {
									inside++
									if c := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA); c.A != 255 {
										t.Fatalf("Switch形内漏底 (%d,%d)=%v，alpha须为255", x, y, c)
									}
								}
							}
						}
						if inside < 100 || b.Snapshot().Attributes[SwitchInfoKey].(SwitchInfo).Checked != checked {
							t.Fatal("采样不足或绘制改变了语义状态")
						}
					})
				}
			}
		}
	}
}

func TestSwitchTouchDirectionAndScrollCompetition(t *testing.T) {
	for _, horizontal := range []bool{false, true} {
		t.Run(fmt.Sprint(horizontal), func(t *testing.T) {
			b := NewSwitch()
			b.SetAnimated(false)
			content := gui.NewFixed()
			content.SetMinSize(geometry.Size{Width: 120, Height: 500})
			content.AddChild(b)
			b.SetMinSize(geometry.Size{Width: 120, Height: 32})
			b.SetMaxSize(geometry.Size{Width: 120, Height: 32})
			sv := gui.NewScrollView()
			sv.SetDirection(gui.ScrollVertical)
			sv.SetChild(content)
			host := &tabInputHost{root: sv}
			d := new(gui.EventDispatcher)
			sv.Measure(layout.Tight(geometry.Size{Width: 140, Height: 100}))
			sv.Arrange(geometry.Rect(0, 0, 140, 100))
			dispatch := func(kind events.EventType, x, y float32) {
				t.Helper()
				if err := d.DispatchEvent(host, events.PointerEvent{PointerType: events.PointerTypeTouch, ID: 1, EventType: kind, Position: geometry.Point{X: x, Y: y}}); err != nil {
					t.Fatal(err)
				}
			}
			dispatch(events.PointerDown, 16, 16)
			if horizontal {
				dispatch(events.PointerMove, 36, 16)
				dispatch(events.PointerUp, 36, 16)
				if !b.Checked() || sv.ScrollY() != 0 {
					t.Fatal("水平拖动没有操作开关")
				}
			} else {
				dispatch(events.PointerMove, 16, -20)
				dispatch(events.PointerUp, 16, -20)
				if b.Checked() || sv.ScrollY() != 36 {
					t.Fatal("开关阻断父级纵向滑动", b.Checked(), sv.ScrollY())
				}
			}
			if b.State().Has(style.Pressed) {
				t.Fatal("触摸结束后残留按压状态")
			}
		})
	}
}

func TestSwitchFocusRingCoverage(t *testing.T) {
	for _, theme := range []struct {
		name  string
		sheet style.StyleSheet
	}{{"Basic", nil}, {"ModernLight", modern.Sheet(modern.Options{})}, {"ModernDark", modern.Sheet(modern.Options{Dark: true})}} {
		t.Run(theme.name, func(t *testing.T) {
			useProgressApplication(t, &progressTestApplication{sheet: theme.sheet})
			b := NewSwitch()
			b.SetAnimated(false)
			host := gui.NewPopover(nil, nil)
			defer host.Destroy()
			host.SetWidget(b)
			b.Arrange(geometry.Rect(0, 0, 48, 32))
			if err := host.DispatchEvent(events.KeyEvent{EventType: events.KeyDown, Key: events.KeyTab}); err != nil || !b.FocusVisible() {
				t.Fatal("Tab 未建立键盘焦点", err)
			}
			out := new(progressPixelSurface)
			p, err := software.NewPainter(out)
			if err != nil {
				t.Fatal(err)
			}
			defer p.Destroy()
			for _, scale := range []float32{1, 1.25, 1.5, 2} {
				for _, offset := range []float32{0, .25} {
					for _, checked := range []bool{false, true} {
						b.SetChecked(checked)
						p.Begin(48*scale, 32*scale, scale)
						p.Clear(graphics.Color{})
						p.SetTransform(geometry.Translate(offset, offset))
						b.Paint(checkPixelPainter{native: p})
						p.End()

						// 采样透明背景上左右半圆的预乘 sRGB RGBA8 alpha。轨道与焦点环
						// 共用圆心，半径分别为 10、11、13 DIP，间隙应保留背景。
						// 沿用轨道覆盖率测试的 10/255 误差，包含曲线近似和定点量化。
						s := float64(scale)
						cy := math.Round(float64((6+offset)*scale)) + 10*s
						right := math.Round(float64((42+offset)*scale)) - 10*s
						for y := range out.pixels.Bounds().Dy() {
							for x := range out.pixels.Bounds().Dx() {
								cx := cy
								if float64(x) >= right {
									cx = right
								} else if float64(x+1) > cx {
									continue
								}
								coverage := func(r float64) float64 { return switchCircleCoverage(x, y, cx, cy, r*s) }
								want := 255 * (coverage(13) - coverage(11) + coverage(10))
								if got := out.pixels.RGBAAt(x, y).A; math.Abs(float64(got)-want) > 10 {
									t.Fatalf("缩放 %g 平移 %g 开启 %v，(%d,%d) alpha=%d，预期 %.2f", scale, offset, checked, x, y, got, want)
								}
							}
						}
					}
				}
			}
		})
	}
}
