package modern

import (
	"image/color"

	"github.com/golang-gui/goui/style"
)

func sliderRules(p palette, accent, focus color.RGBA, dark bool) []style.Rule {
	active := contrastColor(accent, p.text, []color.RGBA{p.window}, 3)
	thumb, black := rgb(0xFFFFFF), rgb(0)
	edge := rgb(0xB4B4BC)
	disabledTrack := mix(p.window, p.text, .08)
	disabledFill := mix(p.window, p.text, .22)
	disabledThumb := mix(p.window, p.text, .15)
	disabledEdge := mix(p.window, p.text, .24)
	if dark {
		thumb = rgb(0xECECEE)
		edge = mix(thumb, p.window, .25)
		disabledFill = mix(p.window, p.text, .18)
		disabledThumb = mix(thumb, p.window, .65)
		disabledEdge = mix(p.window, p.text, .20)
	}
	// Either half can occupy the entire track. Keep pointer feedback and
	// keyboard focus visible even for a black or white system accent.
	filledTrack := mix(p.window, p.text, .14)
	filledAccent := contrastColor(accent, p.text, []color.RGBA{filledTrack}, 3)
	feedback, filledFocus := p.text, p.text
	if contrast(filledAccent, p.text) < 2 {
		feedback, filledFocus = p.window, p.disabled
	}
	// The value boundary can pass through the icon. Use a single ink that
	// stays legible on both sides without recoloring during a drag.
	icon := p.text
	legibility := func(ink color.RGBA) float64 {
		return min(contrast(ink, filledTrack), contrast(ink, filledAccent))
	}
	for _, ink := range []color.RGBA{black, rgb(0xFFFFFF), rgb(0x77777C)} {
		if legibility(ink) > legibility(icon) {
			icon = ink
		}
	}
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
		style.Name("slider").Part("thumb").State(style.Disabled).BackgroundColor(disabledThumb).BorderColor(disabledEdge),
		style.Name("slider").Part("focus").BorderWidth(0),
		style.Name("slider").Part("focus").State(style.FocusVisible).BorderColor(focus).BorderWidth(3),
		style.Name("slider").Part("filled").BackgroundColor(filledTrack).ForegroundColor(filledAccent).Radius(12),
		style.Name("slider").Part("filled").State(style.Hovered).BackgroundColor(mix(p.window, p.text, .18)).ForegroundColor(mix(filledAccent, feedback, .08)),
		style.Name("slider").Part("filled").State(style.Pressed).BackgroundColor(mix(p.window, p.text, .22)).ForegroundColor(mix(filledAccent, feedback, .16)),
		style.Name("slider").Part("filled").State(style.Disabled).BackgroundColor(disabledTrack).ForegroundColor(mix(p.window, p.text, .30)),
		style.Name("slider").Part("filled-focus").State(style.FocusVisible).BorderWidth(2).BorderColor(filledFocus).Radius(12),
		style.Name("slider-icon").ForegroundColor(icon),
		style.Name("slider-icon").State(style.Disabled).ForegroundColor(p.muted),
	)
}
