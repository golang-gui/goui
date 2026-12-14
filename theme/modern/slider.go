package modern

import (
	"image/color"

	"github.com/golang-gui/goui/style"
)

func sliderRules(p palette, accent, focus color.RGBA, dark bool) []style.Rule {
	active := contrastColor(accent, p.text, []color.RGBA{p.window}, 3)
	thumb, black := rgb(0xFFFFFF), rgb(0)
	if dark {
		thumb = rgb(0xECECEE)
	}
	edge := mix(thumb, p.text, .25)
	if dark {
		edge = mix(thumb, p.window, .25)
	}
	disabledTrack := mix(p.window, p.text, .08)
	disabledFill := mix(p.window, p.text, .18)
	rules := []style.Rule{style.Name("slider").BackgroundColor(color.Transparent).BorderWidth(0)}
	for _, part := range []string{"track", "fill"} {
		fill, disabled := mix(p.window, p.text, .14), disabledTrack
		if part == "fill" {
			fill = active
			disabled = disabledFill
		}
		rules = append(rules,
			style.Name("slider").Part(part).BackgroundColor(fill).BorderWidth(0).Radius(2),
			style.Name("slider").Part(part).State(style.Disabled).BackgroundColor(disabled),
		)
	}
	return append(rules,
		style.Name("slider").Part("thumb").BackgroundColor(thumb).BorderColor(edge).BorderWidth(1),
		style.Name("slider").Part("thumb").State(style.Hovered).BackgroundColor(mix(thumb, black, .04)).BorderColor(mix(edge, black, .08)),
		style.Name("slider").Part("thumb").State(style.Pressed).BackgroundColor(mix(thumb, black, .08)).BorderColor(mix(edge, black, .16)),
		style.Name("slider").Part("thumb").State(style.Disabled).BackgroundColor(mix(thumb, p.window, .65)).BorderColor(mix(p.window, p.text, .20)),
		style.Name("slider").Part("focus").BorderWidth(0),
		style.Name("slider").Part("focus").State(style.FocusVisible).BorderColor(focus).BorderWidth(2),
	)
}
