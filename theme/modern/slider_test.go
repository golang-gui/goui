package modern

import (
	"image/color"
	"testing"

	"github.com/golang-gui/goui/style"
	"github.com/golang-gui/goui/theme/basic"
)

func TestSliderStyles(t *testing.T) {
	sheets := []style.StyleSheet{basic.Sheet()}
	for _, dark := range []bool{false, true} {
		for _, accent := range []color.Color{nil, color.Black, color.White, rgb(0xD03030)} {
			sheets = append(sheets, Sheet(Options{Dark: dark, AccentColor: accent}))
		}
	}
	for _, sheet := range sheets {
		checkFilledSliderStyle(t, sheet)
		for _, state := range []style.State{style.Normal, style.Hovered, style.Pressed, style.Disabled, style.Disabled | style.Hovered | style.Pressed} {
			for _, part := range []string{"track", "fill", "thumb"} {
				s := sheet.Resolve(style.Sel{Name: "slider", Part: part, State: state})
				fill, ok := s.BackgroundColor()
				if !ok || rgba(fill).A != 255 {
					t.Fatal("Slider 外观不完整", part, state)
				}
				want := float32(0)
				if part == "thumb" {
					want = 1
				}
				if width, _ := s.BorderWidth(); width != want {
					t.Fatal("轨道须无描边，手柄须有 1 DIP 独立轮廓")
				}
			}
			track, _ := sheet.Resolve(style.Sel{Name: "slider", Part: "track", State: state}).BackgroundColor()
			fill, _ := sheet.Resolve(style.Sel{Name: "slider", Part: "fill", State: state}).BackgroundColor()
			thumb, _ := sheet.Resolve(style.Sel{Name: "slider", Part: "thumb", State: state}).BackgroundColor()
			if rgba(track) == rgba(fill) || rgba(thumb) == rgba(fill) {
				t.Fatal("手柄、已选轨道和底轨缺少独立表面", state)
			}
			c := rgba(thumb)
			if int(max(c.R, c.G, c.B))-int(min(c.R, c.G, c.B)) > 4 {
				t.Fatal("手柄被主题色染色", c)
			}
		}
		thumbColors := func(state style.State) (color.RGBA, color.RGBA) {
			s := sheet.Resolve(style.Sel{Name: "slider", Part: "thumb", State: state})
			face, _ := s.BackgroundColor()
			edge, _ := s.BorderColor()
			return rgba(face), rgba(edge)
		}
		normal, normalEdge := thumbColors(style.Normal)
		disabled, disabledEdge := thumbColors(style.Disabled)
		// 最小值时已选轨道完全消失。手柄本身须明显变暗，超过悬停和按下时的轻微变化。
		if luminance(disabled) >= luminance(normal) || contrast(normal, disabled) < 1.4 {
			t.Errorf("禁用手柄与常态过于接近，常态 %v，禁用 %v", normal, disabled)
		}
		if contrast(disabled, disabledEdge) >= contrast(normal, normalEdge) {
			t.Errorf("禁用手柄的轮廓应弱于常态，常态 %v/%v，禁用 %v/%v", normal, normalEdge, disabled, disabledEdge)
		}
		if face, edge := thumbColors(style.Disabled | style.Hovered | style.Pressed); face != disabled || edge != disabledEdge {
			t.Error("禁用手柄仍响应悬停或按下样式")
		}
		var previous color.RGBA
		for i, state := range []style.State{style.Normal, style.Hovered, style.Pressed} {
			face, _ := thumbColors(state)
			if i > 0 && face == previous {
				t.Fatal("手柄交互状态没有表面变化")
			}
			previous = face
		}
		for _, state := range []style.State{style.Normal, style.Focused, style.FocusVisible} {
			s := sheet.Resolve(style.Sel{Name: "slider", Part: "focus", State: state})
			width, _ := s.BorderWidth()
			want := float32(0)
			if state == style.FocusVisible {
				want = 3
			}
			if width != want {
				t.Fatal("焦点提示错误", state, width)
			}
		}
	}
}

func checkFilledSliderStyle(t *testing.T, sheet style.StyleSheet) {
	t.Helper()
	ink, hasInk := sheet.Resolve(style.Sel{Name: "slider-icon"}).ForegroundColor()
	if !hasInk || ink == nil {
		t.Fatal("缺少填充模式图标颜色")
	}
	focus := sheet.Resolve(style.Sel{Name: "slider", Part: "filled-focus", State: style.FocusVisible})
	edge, ok := focus.BorderColor()
	if width, _ := focus.BorderWidth(); !ok || width != 2 {
		t.Fatal("填充模式缺少整体焦点轮廓")
	}
	var lastTrack, lastFill color.RGBA
	for _, state := range []style.State{style.Normal, style.Hovered, style.Pressed, style.Disabled} {
		s := sheet.Resolve(style.Sel{Name: "slider", Part: "filled", State: state})
		bg, b := s.BackgroundColor()
		fg, f := s.ForegroundColor()
		if !b || !f || rgba(bg) == rgba(fg) {
			t.Fatal("填充模式的两段必须可区分", state)
		}
		track, fill := rgba(bg), rgba(fg)
		if state == style.Normal && (contrast(track, rgba(ink)) < 2 || contrast(fill, rgba(ink)) < 2) {
			t.Fatal("固定图标在部分轨道上不清晰", track, fill, rgba(ink))
		}
		if state != style.Normal && (lastTrack == track || lastFill == fill) {
			t.Fatal("空值和满值都应保留状态反馈", state, track, fill)
		}
		if state == style.Normal && (contrast(track, fill) < 3 || contrast(fill, rgba(edge)) < 1.5 || contrast(track, rgba(edge)) < 1.5) {
			t.Fatal("填充模式常态配色或端点焦点对比度过低", track, fill, rgba(edge))
		}
		lastTrack, lastFill = track, fill
	}
}
