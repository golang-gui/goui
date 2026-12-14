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
		var previous color.RGBA
		for i, state := range []style.State{style.Normal, style.Hovered, style.Pressed} {
			fill, _ := sheet.Resolve(style.Sel{Name: "slider", Part: "thumb", State: state}).BackgroundColor()
			if i > 0 && rgba(fill) == previous {
				t.Fatal("手柄交互状态没有表面变化")
			}
			previous = rgba(fill)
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
