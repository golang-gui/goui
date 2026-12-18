package basic

import (
	"image/color"

	"github.com/golang-gui/goui/style"
)

func sliderRules() []style.Rule {
	track := color.RGBA{R: 220, G: 220, B: 224, A: 255}
	accent := color.RGBA{R: 48, G: 104, B: 190, A: 255}
	disabledFill := color.RGBA{R: 200, G: 200, B: 206, A: 255}
	rules := []style.Rule{style.Name("slider").BackgroundColor(color.Transparent).BorderWidth(0)}
	for _, part := range []string{"track", "fill"} {
		fill, disabled := track, color.RGBA{R: 232, G: 232, B: 235, A: 255}
		if part == "fill" {
			fill, disabled = accent, disabledFill
		}
		rules = append(rules,
			style.Name("slider").Part(part).BackgroundColor(fill).BorderWidth(0).Radius(2),
			style.Name("slider").Part(part).State(style.Disabled).BackgroundColor(disabled),
		)
	}
	return append(rules,
		style.Name("slider").Part("thumb").BackgroundColor(color.White).BorderColor(color.RGBA{R: 180, G: 180, B: 188, A: 255}).BorderWidth(1),
		style.Name("slider").Part("thumb").State(style.Hovered).BackgroundColor(color.RGBA{R: 245, G: 245, B: 245, A: 255}).BorderColor(color.RGBA{R: 175, G: 175, B: 180, A: 255}),
		style.Name("slider").Part("thumb").State(style.Pressed).BackgroundColor(color.RGBA{R: 235, G: 235, B: 235, A: 255}).BorderColor(color.RGBA{R: 160, G: 160, B: 165, A: 255}),
		style.Name("slider").Part("thumb").State(style.Disabled).BackgroundColor(color.RGBA{R: 214, G: 214, B: 218, A: 255}).BorderColor(color.RGBA{R: 196, G: 196, B: 202, A: 255}),
		style.Name("slider").Part("focus").BorderWidth(0),
		style.Name("slider").Part("focus").State(style.FocusVisible).BorderColor(accent).BorderWidth(3),
		style.Name("slider").Part("filled").BackgroundColor(track).ForegroundColor(accent).Radius(12),
		style.Name("slider").Part("filled").State(style.Hovered).BackgroundColor(color.RGBA{R: 210, G: 210, B: 216, A: 255}).ForegroundColor(color.RGBA{R: 43, G: 94, B: 171, A: 255}),
		style.Name("slider").Part("filled").State(style.Pressed).BackgroundColor(color.RGBA{R: 200, G: 200, B: 208, A: 255}).ForegroundColor(color.RGBA{R: 38, G: 83, B: 152, A: 255}),
		style.Name("slider").Part("filled").State(style.Disabled).BackgroundColor(color.RGBA{R: 232, G: 232, B: 235, A: 255}).ForegroundColor(color.RGBA{R: 184, G: 184, B: 190, A: 255}),
		style.Name("slider").Part("filled-focus").State(style.FocusVisible).BorderWidth(2).BorderColor(color.Black).Radius(12),
		style.Name("slider-icon").ForegroundColor(color.Black),
		style.Name("slider-icon").State(style.Disabled).ForegroundColor(color.RGBA{R: 96, G: 96, B: 100, A: 255}),
	)
}
