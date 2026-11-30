package main

import (
	"image/color"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/style"
	"github.com/golang-gui/goui/theme/modern"
	"github.com/golang-gui/goui/ui"
)

func (d *demo) styleRules(settings ui.Settings) []style.Rule {
	dark := d.mode == ui.WindowAppearanceDark || d.mode == ui.WindowAppearanceSystem && settings.ColorScheme() == ui.ColorSchemeDark
	accents := []color.Color{settings.AccentColor(), color.NRGBA{R: 118, G: 74, B: 213, A: 255}, color.NRGBA{R: 30, G: 151, B: 99, A: 255}, color.NRGBA{R: 217, G: 115, B: 36, A: 255}}
	rules := modern.Rules(modern.Options{Dark: dark, AccentColor: accents[d.accent], FontFamily: settings.FontFamily(), FontSize: settings.FontSize()})
	// Copy complete rules for custom names, including input selection, caret
	// and placeholder parts. These independent values introduce no inheritance.
	for _, rule := range rules {
		switch rule.Sel.Name {
		case "button":
			rule.Sel.Name = "demo-nav-current"
		case "text-input":
			rule.Sel.Name = "demo-cell-edit"
		case "table-view":
			rule.Sel.Name = "demo-records"
		case "tree-item":
			rule.Sel.Name = "demo-tree-row"
		default:
			continue
		}
		rules = append(rules, rule)
	}
	selected := [3]color.NRGBA{{R: 208, G: 208, B: 214, A: 255}, {R: 200, G: 200, B: 207, A: 255}, {R: 189, G: 189, B: 197, A: 255}}
	if dark {
		selected = [3]color.NRGBA{{R: 52, G: 52, B: 60, A: 255}, {R: 61, G: 61, B: 69, A: 255}, {R: 69, G: 69, B: 78, A: 255}}
	}
	rules = append(rules,
		style.Name("demo-nav-current").BackgroundColor(selected[0]),
		style.Name("demo-nav-current").State(style.Hovered).BackgroundColor(selected[1]),
		style.Name("demo-nav-current").State(style.Pressed).BackgroundColor(selected[2]),
	)
	fontSize := settings.FontSize()
	if fontSize <= 0 {
		fontSize = 14
	}
	bg, fg := color.NRGBA{R: 245, G: 246, B: 248, A: 255}, color.NRGBA{R: 40, G: 45, B: 52, A: 255}
	if dark {
		bg = color.NRGBA{R: 30, G: 32, B: 36, A: 255}
		fg = color.NRGBA{R: 234, G: 236, B: 239, A: 255}
	}
	rules = append(rules,
		style.Name("demo-background").BackgroundColor(bg),
		style.Name("demo-transparent-window").BackgroundColor(color.Transparent),
		style.Name("demo-title").ForegroundColor(fg).FontSize(fontSize).FontFamily(settings.FontFamily()),
		style.Name("demo-heading").ForegroundColor(fg).FontSize(22).FontFamily(settings.FontFamily()),
		style.Name("demo-subheading").ForegroundColor(fg).FontSize(16).FontFamily(settings.FontFamily()),
		style.Name("demo-accent-text").ForegroundColor(accents[d.accent]),
		style.Name("demo-swatch").ForegroundColor(accents[d.accent]),
		style.Name("demo-cell-edit").ForegroundColor(fg).FontFamily(settings.FontFamily()).FontSize(fontSize).BackgroundColor(color.Transparent).Radius(0).BorderWidth(0),
		style.Name("demo-cell-edit").State(style.Focused).BorderColor(accents[d.accent]).BorderWidth(1),
	)
	rules = append(rules, style.Name("demo-tree-row").Part("selected").Radius(6))
	if d.data != nil {
		rules = append(rules, tableLookRules(d.data.tableLook.Get())...)
	}

	for _, sample := range []struct {
		name   string
		radius geometry.CornerRadius
	}{
		{"demo-corner-first", geometry.CornerRadius{TopLeft: 24, TopRight: 4, BottomRight: 24, BottomLeft: 4}},
		{"demo-corner-second", geometry.CornerRadius{TopLeft: 4, TopRight: 24, BottomRight: 4, BottomLeft: 24}},
	} {
		fill, shadow := color.NRGBA{R: 237, G: 241, B: 248, A: 255}, color.NRGBA{A: 55}
		if dark {
			fill, shadow = color.NRGBA{R: 46, G: 52, B: 62, A: 255}, color.NRGBA{A: 130}
		}
		rules = append(rules, style.Name(sample.name).CornerRadius(sample.radius).
			BackgroundColor(fill).BorderColor(accents[d.accent]).BorderWidth(2).
			Shadow(style.Shadow{Color: shadow, Offset: geometry.Point{Y: 4}, BlurRadius: 12}))
	}
	for _, example := range borderExamples {
		fill := color.NRGBA{R: 237, G: 241, B: 248, A: 255}
		if dark {
			fill = color.NRGBA{R: 46, G: 52, B: 62, A: 255}
		}
		rules = append(rules, style.Name("demo-"+example.id).Radius(16).
			BackgroundColor(fill).BorderColor(accents[d.accent]).BorderWidth(4).
			BorderSides(example.sides))
	}
	return rules
}
