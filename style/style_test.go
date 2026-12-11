package style

import (
	"fmt"
	"image/color"
	"math/rand"
	"slices"
	"testing"

	"github.com/golang-gui/goui/core/colors"
	"github.com/golang-gui/goui/core/geometry"
)

// 以原有分阶段匹配规则为参考，覆盖全部公开状态组合和未知名称／Part。
func TestSheetResolutionMatchesOrderedRules(t *testing.T) {
	random := rand.New(rand.NewSource(71))
	parts := []string{"", "text", "indicator"}
	var rules []Rule
	for name := range 4 {
		for _, part := range parts {
			rules = append(rules, Name(fmt.Sprintf("control-%d", name)).Part(part).Radius(float32(name+1)))
		}
	}
	for i := range 100 {
		rule := Name(fmt.Sprintf("control-%d", random.Intn(4))).Part(parts[random.Intn(len(parts))]).State(State(random.Intn(1 << 10)))
		if i%2 == 0 {
			rule = rule.BorderWidth(float32(i % 5))
		} else {
			rule = rule.ForegroundColor(color.NRGBA{R: uint8(i), G: 90, A: 128})
		}
		rules = append(rules, rule)
	}
	random.Shuffle(len(rules), func(i, j int) { rules[i], rules[j] = rules[j], rules[i] })
	sheet := Sheet(rules...)
	ordered := slices.Clone(rules)
	slices.SortStableFunc(ordered, func(a, b Rule) int {
		ka, kb := stateOrder(a.Sel.State), stateOrder(b.Sel.State)
		if ka < kb {
			return -1
		}
		if ka > kb {
			return 1
		}
		return 0
	})
	for name := range 5 {
		for _, part := range append(parts, "unknown") {
			for state := range 1 << 10 {
				sel := Sel{Name: fmt.Sprintf("control-%d", name), Part: part, State: State(state)}
				var want Style
				for _, rule := range ordered {
					if rule.Sel.Name == sel.Name && rule.Sel.Part == PartDefault && rule.Sel.State == Normal {
						want = want.merge(rule.Style)
					}
				}
				if part != PartDefault {
					for _, rule := range ordered {
						if rule.Sel.Name == sel.Name && rule.Sel.Part == part && rule.Sel.State == Normal {
							want = want.merge(rule.Style)
						}
					}
				}
				for _, rule := range ordered {
					if rule.Sel.Name == sel.Name && rule.Sel.Part == part && rule.Sel.State != Normal && sel.State.Normalized().Has(rule.Sel.State) {
						want = want.merge(rule.Style)
					}
				}
				if got := sheet.Resolve(sel); !sameStyle(got, want) {
					t.Fatalf("选择器%+v与有序规则结果不一致", sel)
				}
			}
		}
	}
}

var resolvedStyleBenchmark Style

func BenchmarkSheetResolution(b *testing.B) {
	for _, count := range []int{100, 1000, 10000} {
		b.Run(fmt.Sprintf("rules=%d", count), func(b *testing.B) {
			rules := make([]Rule, 0, count+2)
			for i := range count {
				rules = append(rules, Name(fmt.Sprintf("unrelated-%d", i)).Radius(4))
			}
			rules = append(rules, Name("button").Radius(4), Name("button").State(Hovered).BorderWidth(2))
			sheet := Sheet(rules...)
			sel := Sel{Name: "button", State: Hovered | Focused}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				resolvedStyleBenchmark = sheet.Resolve(sel)
			}
		})
	}
}

func TestBorderSidesAtomicOverride(t *testing.T) {
	if _, set := (Style{}).BorderSides(); set {
		t.Fatal("零样式不能把未设置与显式空集混淆")
	}
	base := Name("card").BorderWidth(2).BorderSides(BorderTop | BorderBottom)
	sheet := Sheet(base, Name("card").State(Hovered).BorderSides(BorderLeft), Name("card").State(Pressed).BorderSides(0))
	for state, want := range map[State]BorderSides{Normal: BorderTop | BorderBottom, Hovered: BorderLeft, Pressed: 0} {
		got, set := sheet.Resolve(Sel{Name: "card", State: state}).BorderSides()
		if !set || got != want {
			t.Fatalf("状态%v：边集合=%v/%v，期望%v", state, got, set, want)
		}
	}
	if got, _ := base.Style.BorderSides(); got != BorderTop|BorderBottom {
		t.Fatal("按值规则被后续修改污染", got)
	}
	for _, rule := range []Rule{Name("card").BorderSides(0), Name("card").BorderSides(BorderAll), Name("card")} {
		if SameRules([]Rule{base}, []Rule{rule}) {
			t.Fatal("规则比较遗漏边集合或存在标志")
		}
	}
	if !SameRules([]Rule{base}, []Rule{Name("card").BorderWidth(2).BorderSides(BorderTop | BorderBottom | 128)}) {
		t.Fatal("未知边标志没有忽略")
	}
	part := Sheet(base, Name("card").Part("focus").BorderSides(BorderAll)).Resolve(Sel{Name: "card", Part: "focus"})
	if got, _ := part.BorderSides(); got != BorderAll {
		t.Fatal("Part未覆盖完整边集合", got)
	}
}

func TestCornerRadiusAtomicOverride(t *testing.T) {
	r := geometry.CornerRadius{TopLeft: 12, TopRight: 6, BottomRight: 3}
	base := Name("card").Radius(8).CornerRadius(r)
	sheet := Sheet(base, Name("card").State(Hovered).BackgroundColor(color.White), Name("card").State(Pressed).Radius(0))
	for _, state := range []State{Normal, Hovered} {
		if got, set := sheet.Resolve(Sel{Name: "card", State: state}).CornerRadius(); !set || got != r {
			t.Fatal("完整圆角值未保留", got, set)
		}
	}
	if got, set := sheet.Resolve(Sel{Name: "card", State: Pressed}).CornerRadius(); !set || got != (geometry.CornerRadius{}) {
		t.Fatal("显式零没有关闭全部圆角", got, set)
	}
	if SameRules([]Rule{base}, []Rule{Name("card").CornerRadius(geometry.CornerRadius{TopLeft: 12, TopRight: 6, BottomLeft: 3})}) {
		t.Fatal("样式比较遗漏角部差异")
	}
	if !SameRules([]Rule{Name("card").Radius(8)}, []Rule{Name("card").CornerRadius(geometry.UniformCornerRadius(8))}) {
		t.Fatal("统一简便构造产生不同样式")
	}
	if got, _ := Sheet(Name("card").CornerRadius(r).Radius(4)).Resolve(Sel{Name: "card"}).CornerRadius(); got != geometry.UniformCornerRadius(4) {
		t.Fatal("后续统一圆角未整体覆盖", got)
	}
}

func TestResolveUsesSimpleStateFallback(t *testing.T) {
	normalBackground := color.RGBA{R: 210, G: 210, B: 210, A: 255}
	hoverBackground := color.RGBA{R: 230, G: 230, B: 230, A: 255}
	sheet := Sheet(
		Name("button").
			BackgroundColor(normalBackground).
			Radius(4),
		Name("button").
			State(Hovered).
			BackgroundColor(hoverBackground),
	)

	normal := sheet.Resolve(Sel{Name: "button", State: Normal})
	normalColor, ok := normal.BackgroundColor()
	if !ok || !colors.Equal(normalColor, normalBackground) {
		t.Fatalf("unexpected normal background: %v ok=%v", normalColor, ok)
	}

	hover := sheet.Resolve(Sel{Name: "button", State: Hovered})
	hoverColor, ok := hover.BackgroundColor()
	if !ok || !colors.Equal(hoverColor, hoverBackground) {
		t.Fatalf("unexpected hover background: %v ok=%v", hoverColor, ok)
	}
	radius, ok := hover.CornerRadius()
	if !ok || radius != geometry.UniformCornerRadius(4) {
		t.Fatalf("hover should keep normal radius, got %v ok=%v", radius, ok)
	}

	focused := sheet.Resolve(Sel{Name: "button", State: Focused})
	focusedColor, ok := focused.BackgroundColor()
	if !ok || !colors.Equal(focusedColor, normalColor) {
		t.Fatalf("focused should fall back to normal background: %v ok=%v", focusedColor, ok)
	}
}

func TestResolveUsesPartFallback(t *testing.T) {
	defaultRadius := float32(4)
	selectionColor := color.RGBA{R: 40, G: 90, B: 180, A: 255}
	hoverColor := color.RGBA{R: 50, G: 120, B: 220, A: 255}
	sheet := Sheet(
		Name("text-input").Radius(defaultRadius),
		Name("text-input").Part("selection").ForegroundColor(selectionColor),
		Name("text-input").Part("selection").State(Hovered).BackgroundColor(hoverColor),
	)

	resolved := sheet.Resolve(Sel{
		Name:  "text-input",
		Part:  "selection",
		State: Hovered,
	})

	background, ok := resolved.BackgroundColor()
	if !ok || !colors.Equal(background, hoverColor) {
		t.Fatalf("unexpected selection hover background: %v ok=%v", background, ok)
	}
	foreground, ok := resolved.ForegroundColor()
	if !ok || !colors.Equal(foreground, selectionColor) {
		t.Fatalf("selection hover should keep selection normal foreground: %v ok=%v", foreground, ok)
	}
	radius, ok := resolved.CornerRadius()
	if !ok || radius != geometry.UniformCornerRadius(defaultRadius) {
		t.Fatalf("selection should fall back to text input default radius: %v ok=%v", radius, ok)
	}
}

func TestResolveFocusVisibleFallback(t *testing.T) {
	for _, part := range []string{PartDefault, "focus"} {
		t.Run("part="+part, func(t *testing.T) {
			rules := []Rule{
				Name("button").BackgroundColor(color.White).BorderWidth(1).Radius(6),
				Name("button").Part(part).ForegroundColor(color.Black),
				Name("button").Part(part).State(Focused).BackgroundColor(color.Transparent).BorderColor(color.Black).BorderWidth(2),
				Name("button").Part(part).State(FocusVisible).BackgroundColor(color.NRGBA{A: 24}),
				// Later, unrelated parts/states/names must not leak into the chain.
				Name("button").Part("other").State(Focused).BorderWidth(8),
				Name("button").Part(part).State(Hovered).BorderWidth(9),
				Name("label").Part(part).State(Focused).BorderWidth(10),
			}
			sheet := Sheet(rules...)
			sel := Sel{Name: "button", Part: part, State: FocusVisible}
			resolved := sheet.Resolve(sel)
			bg, ok := resolved.BackgroundColor()
			if !ok || !colors.Equal(bg, color.NRGBA{A: 24}) {
				t.Fatalf("visible background: %v, set=%v", bg, ok)
			}
			if width, ok := resolved.BorderWidth(); !ok || width != 2 {
				t.Fatalf("Focused border not inherited: %g, set=%v", width, ok)
			}
			if radius, ok := resolved.CornerRadius(); !ok || radius != geometry.UniformCornerRadius(6) {
				t.Fatalf("normal radius not inherited: %v, set=%v", radius, ok)
			}
			// Explicit zero/transparent values still override the Focused step.
			custom := Sheet(append(rules, Name("button").Part(part).State(FocusVisible).
				BackgroundColor(color.Transparent).BorderWidth(0))...)
			if width, _ := custom.Resolve(sel).BorderWidth(); width != 0 {
				t.Fatal("FocusVisible could not disable a Focused border")
			}
			if bg, _ := custom.Resolve(sel).BackgroundColor(); !colors.Equal(bg, color.Transparent) {
				t.Fatal("FocusVisible could not disable its tint")
			}
			sel.State = Focused
			if bg, _ := sheet.Resolve(sel).BackgroundColor(); !colors.Equal(bg, color.Transparent) {
				t.Fatal("FocusVisible leaked into ordinary Focused")
			}
		})
	}
	// A non-default part must not inherit a different part's Focused state.
	sheet := Sheet(Name("button").BorderWidth(1), Name("button").State(Focused).BorderWidth(7))
	if width, _ := sheet.Resolve(Sel{Name: "button", Part: "focus", State: FocusVisible}).BorderWidth(); width != 1 {
		t.Fatal("FocusVisible inherited another part's Focused rule")
	}
}

func TestResolveRequiresFullSelectorMatch(t *testing.T) {
	red := color.RGBA{R: 255, A: 255}
	blue := color.RGBA{B: 255, A: 255}
	hover := color.RGBA{G: 255, A: 255}
	sheet := Sheet(
		Name("button").State(Hovered).BackgroundColor(hover),
		Name("button").Part("icon").BackgroundColor(red),
		Name("label").State(Hovered).BackgroundColor(blue),
	)

	resolved := sheet.Resolve(Sel{Name: "button", State: Hovered})
	background, ok := resolved.BackgroundColor()
	if !ok {
		t.Fatal("button hover background was not resolved")
	}
	if colors.Equal(background, red) {
		t.Fatal("button hover default part should not match button icon rule")
	}
	if colors.Equal(background, blue) {
		t.Fatal("button hover should not match label hover rule")
	}
	if !colors.Equal(background, hover) {
		t.Fatalf("unexpected button hover background: %v", background)
	}
}

func TestResolvePreservesExplicitZeroValues(t *testing.T) {
	// A more-specific rule that sets an explicit zero/transparent value overrides
	// a non-zero base along the fallback chain (the optional-field model).
	sheet := Sheet(
		Name("button").BorderWidth(2).Radius(8),
		Name("button").State(Hovered).
			BorderWidth(0).
			Radius(0).
			BackgroundColor(color.Transparent),
	)

	resolved := sheet.Resolve(Sel{Name: "button", State: Hovered})

	borderWidth, ok := resolved.BorderWidth()
	if !ok || borderWidth != 0 {
		t.Fatalf("explicit zero border width was not preserved: ok=%v value=%v", ok, borderWidth)
	}
	radius, ok := resolved.CornerRadius()
	if !ok || radius != geometry.UniformCornerRadius(0) {
		t.Fatalf("explicit zero radius was not preserved: ok=%v value=%v", ok, radius)
	}
	background, ok := resolved.BackgroundColor()
	if !ok || !colors.Equal(background, color.Transparent) {
		t.Fatalf("explicit transparent background was not preserved: %v ok=%v", background, ok)
	}
}

func TestSameRulesComparesStyleValues(t *testing.T) {
	a := []Rule{
		Name("button").BackgroundColor(color.RGBA{R: 1, A: 255}).Radius(4),
	}
	b := []Rule{
		Name("button").BackgroundColor(color.RGBA{R: 1, A: 255}).Radius(4),
	}
	c := []Rule{
		Name("button").BackgroundColor(color.RGBA{R: 2, A: 255}).Radius(4),
	}

	if !SameRules(a, b) {
		t.Fatal("equivalent rules should compare equal")
	}
	if SameRules(a, c) {
		t.Fatal("different rules should not compare equal")
	}
}

// 文字字段按存在性叠加；显式正常字形和 false 必须取消前层值。
func TestTextStyleFieldsAndEquality(t *testing.T) {
	initial := Name("text").FontWeight(FontWeightBold).FontStyle(FontStyleItalic).Underline(true).Strikethrough(true)
	reset := Name("text").State(Disabled).FontWeight(FontWeightNormal).FontStyle(FontStyleNormal).Underline(false).Strikethrough(false)
	result := Sheet(initial, reset).Resolve(Sel{Name: "text", State: Disabled})
	if v, ok := result.FontWeight(); !ok || v != FontWeightNormal {
		t.Fatal("字重没有重置", v, ok)
	}
	if v, ok := result.FontStyle(); !ok || v != FontStyleNormal {
		t.Fatal("字形没有显式重置", v, ok)
	}
	if v, ok := result.Underline(); !ok || v {
		t.Fatal("下划线没有显式关闭", v, ok)
	}
	if v, ok := result.Strikethrough(); !ok || v {
		t.Fatal("删除线没有显式关闭", v, ok)
	}
	for _, rule := range []Rule{Name("text").FontWeight(FontWeightBold), Name("text").FontStyle(FontStyleNormal), Name("text").Underline(false), Name("text").Strikethrough(false)} {
		if SameRules([]Rule{Name("text")}, []Rule{rule}) {
			t.Fatal("文字字段变化没有进入样式比较", rule)
		}
	}
}

// 组合规则按包含关系匹配；绘制状态不会被悬停/按下压成单个枚举。
func TestResolveCombinedStates(t *testing.T) {
	s := Sheet(
		Name("control").State(Hovered|Selected).BackgroundColor(color.White),
		Name("control").State(Pressed).BackgroundColor(color.Black),
		Name("control").State(Hovered).BackgroundColor(color.Gray{90}),
		Name("control").State(Focused).BorderWidth(1),
		Name("control").State(FocusVisible).BorderColor(color.White),
		Name("control").State(Checked).Radius(9),
		Name("control").State(Disabled).BackgroundColor(color.Gray{40}),
		Name("control").State(Disabled|Checked).Radius(3),
		Name("control").BackgroundColor(color.Gray{10}),
	)
	for _, tc := range []struct {
		state          State
		bg             color.Color
		radius, border float32
	}{
		{Hovered | Pressed, color.Black, 0, 0},
		{Hovered | Pressed | Selected, color.White, 0, 0},
		{Hovered | FocusVisible | Checked, color.Gray{90}, 9, 1},
		{Disabled | Hovered | Pressed | FocusVisible | Checked, color.Gray{40}, 3, 0},
	} {
		got := s.Resolve(Sel{Name: "control", State: tc.state})
		bg, _ := got.BackgroundColor()
		radius, _ := got.CornerRadius()
		border, _ := got.BorderWidth()
		if !colors.Equal(bg, tc.bg) || radius != geometry.UniformCornerRadius(tc.radius) || border != tc.border {
			t.Fatalf("state=%v bg=%v radius=%v border=%v", tc.state, bg, radius, border)
		}
	}
	focus := s.Resolve(Sel{Name: "control", State: FocusVisible | Hovered})
	if c, ok := focus.BorderColor(); !ok || !colors.Equal(c, color.White) {
		t.Fatal("悬停覆盖了键盘焦点提示")
	}
}

func TestResolveStatePartIsolationAndStableDuplicates(t *testing.T) {
	rules := []Rule{
		Name("control").Radius(4),
		Name("control").State(Hovered).BackgroundColor(color.Black),
		Name("control").Part("indicator").BackgroundColor(color.White),
		Name("control").Part("indicator").State(Checked | Hovered).BorderWidth(2),
		Name("control").Part("indicator").State(Checked | Hovered).BorderWidth(3),
	}
	s := Sheet(rules...)
	rules[0] = Name("control").Radius(99) // Sheet 不保留调用方切片。
	got := s.Resolve(Sel{Name: "control", Part: "indicator", State: Checked | Hovered | Pressed})
	bg, _ := got.BackgroundColor()
	radius, _ := got.CornerRadius()
	border, _ := got.BorderWidth()
	if !colors.Equal(bg, color.White) || radius != geometry.UniformCornerRadius(4) || border != 3 {
		t.Fatalf("Part 隔离/重复规则顺序错误: bg=%v radius=%v border=%v", bg, radius, border)
	}
	if !((Hovered | Checked).Has(Hovered | Checked)) || (Hovered | Checked).Has(Pressed) || !Normal.Has(Normal) {
		t.Fatal("Has 必须测试全部标志")
	}
}
