package basic

import (
	"image/color"

	"github.com/golang-gui/goui/style"
)

func sliderRules() []style.Rule {
	track := color.RGBA{R: 220, G: 220, B: 224, A: 255}
	accent := color.RGBA{R: 48, G: 104, B: 190, A: 255}
	disabled := color.RGBA{R: 205, G: 205, B: 208, A: 255}
	rules := []style.Rule{style.Name("slider").BackgroundColor(color.Transparent).BorderWidth(0)}
	for _, part := range []string{"track", "fill"} {
		fill := track
		if part == "fill" {
			fill = accent
		}
		rules = append(rules,
			style.Name("slider").Part(part).BackgroundColor(fill).BorderWidth(0).Radius(2),
			style.Name("slider").Part(part).State(style.Disabled).BackgroundColor(disabled),
		)
	}
	return append(rules,
		style.Name("slider").Part("track").State(style.Disabled).BackgroundColor(color.RGBA{R: 232, G: 232, B: 235, A: 255}),
		style.Name("slider").Part("thumb").BackgroundColor(color.White).BorderColor(color.RGBA{R: 190, G: 190, B: 195, A: 255}).BorderWidth(1),
		style.Name("slider").Part("thumb").State(style.Hovered).BackgroundColor(color.RGBA{R: 245, G: 245, B: 245, A: 255}).BorderColor(color.RGBA{R: 175, G: 175, B: 180, A: 255}),
		style.Name("slider").Part("thumb").State(style.Pressed).BackgroundColor(color.RGBA{R: 235, G: 235, B: 235, A: 255}).BorderColor(color.RGBA{R: 160, G: 160, B: 165, A: 255}),
		style.Name("slider").Part("thumb").State(style.Disabled).BackgroundColor(color.RGBA{R: 244, G: 244, B: 246, A: 255}).BorderColor(disabled),
		style.Name("slider").Part("focus").BorderWidth(0),
		style.Name("slider").Part("focus").State(style.FocusVisible).BorderColor(accent).BorderWidth(3),
	)
}
