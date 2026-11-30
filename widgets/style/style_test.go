package style

import (
	"image/color"
	"strings"
	"testing"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	basestyle "github.com/golang-gui/goui/style"
	"github.com/golang-gui/goui/theme/basic"
)

func TestRulesComposeWithoutRegistering(t *testing.T) {
	// Basic is now automatically applied. The legacy subset must still be
	// independently usable and must not mutate the cached default sheet.
	if !basestyle.SameRules(gui.DefaultStyleRules(), basic.Rules()) || !basestyle.SameRules(Rules(), basic.WidgetRules()) {
		t.Fatal("compatibility entry points diverged from Basic")
	}
	rules := append(gui.DefaultStyleRules(), Rules()...)
	sheet := basestyle.Sheet(rules...)
	for _, name := range []string{"tab-item-text", "tab-item-text-selected", "tab-close-button-text", "tab-scroll-button-text"} {
		s := sheet.Resolve(basestyle.Sel{Name: name})
		foreground, ok := s.ForegroundColor()
		if !ok || foreground != color.Black {
			t.Fatalf("missing readable foreground for %s", name)
		}
		fontSize, ok := s.FontSize()
		if !ok || fontSize <= 0 {
			t.Fatalf("missing font size for %s", name)
		}
		family, ok := s.FontFamily()
		defaultFamily, _ := gui.DefaultStyleSheet().Resolve(basestyle.Sel{Name: "label"}).FontFamily()
		if !ok || family != defaultFamily {
			t.Fatalf("font default changed for %s", name)
		}
	}
	selected := sheet.Resolve(basestyle.Sel{Name: "tab-item", Part: "selected"})
	bg, ok := selected.BackgroundColor()
	if !ok || bg != (color.RGBA{R: 210, G: 210, B: 210, A: 255}) {
		t.Fatal("missing selected appearance")
	}
	rules = append(rules, basestyle.Name("tab-item").Part("selected").BackgroundColor(color.White))
	bg, _ = basestyle.Sheet(rules...).Resolve(basestyle.Sel{Name: "tab-item", Part: "selected"}).BackgroundColor()
	if bg != color.White {
		t.Fatal("application override lost")
	}
	if bg, ok := gui.DefaultStyleSheet().Resolve(basestyle.Sel{Name: "tab-item", Part: "selected"}).BackgroundColor(); !ok || bg != (color.RGBA{R: 210, G: 210, B: 210, A: 255}) {
		t.Fatal("explicit override changed GUI fallback globally")
	}
	first, second := Rules(), Rules()
	first[0] = basestyle.Name("mutated")
	if second[0].Sel.Name != "tab-bar" {
		t.Fatal("rules share mutable backing storage")
	}
}

func TestProgressFallbackIsAutomatic(t *testing.T) {
	sheet := basestyle.Sheet(append(gui.DefaultStyleRules(), Rules()...)...)
	s := sheet.Resolve(basestyle.Sel{Name: "progress-bar"})
	bg, _ := s.BackgroundColor()
	fg, _ := s.ForegroundColor()
	radius, _ := s.CornerRadius()
	if bg != (color.RGBA{R: 225, G: 225, B: 225, A: 255}) ||
		fg != (color.RGBA{R: 70, G: 130, B: 220, A: 255}) || radius != geometry.UniformCornerRadius(2) {
		t.Fatal("missing progress track / foreground / radius")
	}
	if fg, ok := gui.DefaultStyleSheet().Resolve(basestyle.Sel{Name: "progress-bar"}).ForegroundColor(); !ok || fg != (color.RGBA{R: 70, G: 130, B: 220, A: 255}) {
		t.Fatal("default sheet lacks progress foreground")
	}
}

func TestCheckButtonFallbackParts(t *testing.T) {
	sheet := basestyle.Sheet(append(gui.DefaultStyleRules(), Rules()...)...)
	for _, part := range []string{"indicator", "indicator-checked", "indicator-mixed", "radio", "radio-checked", "button", "button-checked", "button-mixed"} {
		for _, state := range []basestyle.State{basestyle.Normal, basestyle.Hovered, basestyle.Pressed, basestyle.Disabled} {
			s := sheet.Resolve(basestyle.Sel{Name: "check-button", Part: part, State: state})
			if bg, ok := s.BackgroundColor(); !ok || bg == nil {
				t.Fatalf("missing %s background", part)
			} else if part == "button-checked" || part == "button-mixed" {
				r, g, b, _ := bg.RGBA()
				if r != g || g != b {
					t.Fatalf("%s state=%v should have a neutral fill, got %v", part, state, bg)
				}
			}
			wantWidth := float32(1)
			if part == "radio-checked" || part == "indicator-checked" || part == "indicator-mixed" {
				// Selected shapes are one solid fill, not a fill plus same-color stroke.
				wantWidth = 0
			}
			if part == "button" || part == "button-checked" || part == "button-mixed" {
				// Bare GUI Button is borderless. The explicit widget fallback
				// follows that policy instead of forcing a different appearance.
				wantWidth = 0
			}
			if width, ok := s.BorderWidth(); !ok || width != wantWidth {
				t.Fatalf("%s state=%v border=%v; want %v", part, state, width, wantWidth)
			}
		}
	}
	if size, _ := sheet.Resolve(basestyle.Sel{Name: "check-button-text"}).FontSize(); size <= 0 {
		t.Fatal("label needs independent font")
	}
	if fg, ok := gui.DefaultStyleSheet().Resolve(basestyle.Sel{Name: "check-button", Part: "indicator-checked"}).ForegroundColor(); !ok || fg != color.White {
		t.Fatal("default sheet lacks the checkbox mark")
	}
}

func TestCheckButtonFallbackMatchesButtons(t *testing.T) {
	sheet := basestyle.Sheet(append(gui.DefaultStyleRules(), Rules()...)...)
	for _, state := range []basestyle.State{basestyle.Normal, basestyle.Hovered, basestyle.Pressed, basestyle.Disabled} {
		ordinary := sheet.Resolve(basestyle.Sel{Name: "button", State: state})
		toggle := sheet.Resolve(basestyle.Sel{Name: "check-button", Part: "button", State: state})
		wantBG, _ := ordinary.BackgroundColor()
		gotBG, _ := toggle.BackgroundColor()
		wantRadius, _ := ordinary.CornerRadius()
		gotRadius, _ := toggle.CornerRadius()
		wantEdge, _ := ordinary.BorderColor()
		gotEdge, _ := toggle.BorderColor()
		if gotBG != wantBG || gotRadius != wantRadius || gotEdge != wantEdge {
			t.Fatalf("unchecked state=%v does not match bare Button", state)
		}
		for _, selection := range []string{"", "-checked", "-mixed"} {
			s := sheet.Resolve(basestyle.Sel{Name: "check-button", Part: "indicator" + selection, State: state})
			if radius, _ := s.CornerRadius(); radius != geometry.UniformCornerRadius(4) {
				t.Fatal("checkbox radius is not 4 DIP")
			}
			if state != basestyle.Disabled {
				edge, _ := s.BorderColor()
				wantEdge, _ := sheet.Resolve(basestyle.Sel{Name: "check-button", Part: "indicator" + selection}).BorderColor()
				if selection != "" {
					wantEdge, _ = s.BackgroundColor()
					if fg, _ := s.ForegroundColor(); fg != color.White {
						t.Fatal("selected checkbox must use white ink")
					}
				}
				if edge != wantEdge {
					t.Fatal("hover/press changes indicator outline")
				}
			}
		}
	}
	if width, _ := sheet.Resolve(basestyle.Sel{Name: "check-button", Part: "focus", State: basestyle.FocusVisible}).BorderWidth(); width != 2 {
		t.Fatal("missing independent 2 DIP keyboard focus")
	}
}

func TestTreeFallbackStatesAndIndependentText(t *testing.T) {
	sheet := basestyle.Sheet(append(gui.DefaultStyleRules(), Rules()...)...)
	var previous color.Color
	for _, state := range []basestyle.State{basestyle.Normal, basestyle.Hovered, basestyle.Pressed} {
		bg, ok := sheet.Resolve(basestyle.Sel{Name: "tree-item", Part: "selected", State: state}).BackgroundColor()
		if !ok || bg == previous {
			t.Fatalf("missing selected state %v", state)
		}
		previous = bg
	}
	for _, name := range []string{"tree-item-text", "tree-item-icon", "tree-expander"} {
		fg, ok := sheet.Resolve(basestyle.Sel{Name: name}).ForegroundColor()
		if !ok || fg != color.Black {
			t.Fatalf("%s relies on inherited foreground", name)
		}
	}
}

func TestTableFallbackDecorationParts(t *testing.T) {
	sheet := basestyle.Sheet(append(gui.DefaultStyleRules(), Rules()...)...)
	if bg, ok := sheet.Resolve(basestyle.Sel{Name: "table-view"}).BackgroundColor(); !ok || bg != color.White {
		t.Fatal("table fallback has no background")
	}
	for _, part := range []string{"outer-horizontal", "outer-vertical"} {
		if width, _ := sheet.Resolve(basestyle.Sel{Name: "table-view", Part: part}).BorderWidth(); width != 1 {
			t.Fatal("outer frame default missing")
		}
	}
	for part, want := range map[string]float32{"horizontal": 1, "vertical": 0, "top": 0, "left": 0} {
		s := sheet.Resolve(basestyle.Sel{Name: "table-view", Part: "grid-" + part})
		width, _ := s.BorderWidth()
		if ink, ok := s.BorderColor(); !ok || ink == nil || width != want {
			t.Fatalf("missing grid style %s", part)
		}
	}
	if width, _ := sheet.Resolve(basestyle.Sel{Name: "table-view", Part: "header-separator"}).BorderWidth(); width != 1 {
		t.Fatal("header separator is not style controlled")
	}
}

func TestSwitchFallback(t *testing.T) {
	sheet := basestyle.Sheet(append(gui.DefaultStyleRules(), Rules()...)...)
	for _, part := range []string{"track", "track-checked", "thumb", "thumb-checked"} {
		for _, state := range []basestyle.State{basestyle.Normal, basestyle.Hovered, basestyle.Pressed, basestyle.Disabled, basestyle.Hovered | basestyle.Pressed, basestyle.Disabled | basestyle.Hovered | basestyle.Pressed} {
			s := sheet.Resolve(basestyle.Sel{Name: "switch", Part: part, State: state})
			if bg, ok := s.BackgroundColor(); !ok || bg == nil {
				t.Fatal("missing background")
			}
			wantWidth := float32(1)
			if part == "track-checked" {
				wantWidth = 0
			}
			if strings.HasPrefix(part, "thumb") {
				wantWidth = 0
				if bg, _ := s.BackgroundColor(); state&basestyle.Disabled == 0 && color.RGBAModel.Convert(bg) != (color.RGBA{R: 255, G: 255, B: 255, A: 255}) {
					t.Fatal("enabled thumb must stay white")
				}
			}
			if width, _ := s.BorderWidth(); width != wantWidth {
				t.Fatal("unstable border")
			}
			if part == "track-checked" {
				bg, _ := s.BackgroundColor()
				edge, _ := s.BorderColor()
				if color.RGBAModel.Convert(bg) != color.RGBAModel.Convert(edge) {
					t.Fatal("checked track outline must follow its fill")
				}
			}
		}
	}
	if width, _ := sheet.Resolve(basestyle.Sel{Name: "switch", Part: "focus", State: basestyle.FocusVisible}).BorderWidth(); width != 2 {
		t.Fatal("missing focus")
	}
	if size, _ := sheet.Resolve(basestyle.Sel{Name: "switch-text"}).FontSize(); size <= 0 {
		t.Fatal("missing independent font")
	}
	if bg, ok := gui.DefaultStyleSheet().Resolve(basestyle.Sel{Name: "switch", Part: "track-checked"}).BackgroundColor(); !ok || color.RGBAModel.Convert(bg) != (color.RGBA{R: 70, G: 130, B: 220, A: 255}) {
		t.Fatal("default sheet lacks the selected switch track")
	}
}

func TestDropDownFallbackRules(t *testing.T) {
	sheet := basestyle.Sheet(Rules()...)
	for _, name := range []string{"drop-down", "drop-down-popup"} {
		s := sheet.Resolve(basestyle.Sel{Name: name})
		if width, _ := s.BorderWidth(); width != 1 {
			t.Fatal("missing surface outline")
		}
		if radius, _ := s.CornerRadius(); radius.Max() <= 0 {
			t.Fatal("missing surface radius")
		}
	}
	if width, _ := sheet.Resolve(basestyle.Sel{Name: "drop-down", Part: "focus", State: basestyle.FocusVisible}).BorderWidth(); width != 2 {
		t.Fatal("focus-visible width")
	}
	for _, name := range []string{"drop-down-text", "drop-down-item-text", "drop-down-item-text-disabled", "drop-down-placeholder"} {
		s := sheet.Resolve(basestyle.Sel{Name: name})
		if _, ok := s.FontSize(); !ok {
			t.Fatal("child implicitly inherits typography")
		}
		if fg, ok := s.ForegroundColor(); !ok || fg == nil {
			t.Fatal("missing child foreground")
		}
	}
}
