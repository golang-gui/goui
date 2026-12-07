package main

import (
	"fmt"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/example/demo/resource"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/theme/modern"
	"github.com/golang-gui/goui/ui"
	wui "github.com/golang-gui/goui/widgets/ui"
)

// layoutDemo owns this feature for the lifetime of the gallery.
// host is borrowed for shared assets and application operations.
type layoutDemo struct {
	host                     *demo
	username                 ui.State[string]
	splitInput               sampleInput
	scrollValue              ui.State[float32]
	smoothWheel              ui.State[bool]
	layoutStart, layoutRatio float32
}

func (d *layoutDemo) View() ui.View { return ui.Build(d.view) }

func (d *layoutDemo) view() ui.View {
	chips := make([]ui.View, 18)
	for i := range chips {
		chips[i] = ui.Button(fmt.Sprintf(resource.WrapItem(), i+1)).OnClick(func() { d.host.report(fmt.Sprintf(resource.WrapClicked(), i+1)) })
	}
	vertical := make([]ui.View, 8)
	for i := range vertical {
		vertical[i] = ui.Label(fmt.Sprintf("VWrap %02d", i+1))
	}
	return page("layout", resource.Layout(), resource.LayoutHint(),
		section(resource.ScrollBarTitle(), ui.Build(func() ui.View {
			return ui.VBox(scrollBar(d.scrollValue.Get(), d.scrollValue.Set).ID("layout-scrollbar"), ui.Label(fmt.Sprintf(resource.ScrollPosition(), d.scrollValue.Get())).ID("scroll-value")).Spacing(12).CrossAlign(layout.CrossStretch)
		})),
		section(resource.ExternalScrollBar(),
			wui.Switch(resource.SmoothWheel()).ID("smooth-wheel").Checked(d.smoothWheel.Get()).OnChange(d.smoothWheel.Set),
			ui.Label(resource.SmoothWheelHint()).WrapMode(ui.WrapWordChar).Style(modern.MutedText),
			ui.Label(resource.ExternalScrollHint()).WrapMode(ui.WrapWordChar).Style(modern.MutedText),
			ui.HBox(
				ui.ScrollView(ui.VBox(chipsCopy(30)...).Spacing(10).Padding(12)).ID("external-scroll-target").
					Direction(ui.ScrollVertical).SmoothWheel(d.smoothWheel.Get()).VScrollBarOptions(ui.ScrollBarOptions{Policy: ui.ScrollBarHidden}).MainWeight(1),
				ui.ScrollBar(layout.DirectionVertical, "external-scroll-target").ID("external-scrollbar").Thickness(14).ThumbThickness(8),
			).Spacing(8).CrossAlign(layout.CrossStretch).MinHeight(150).MaxHeight(150)),
		section("Fixed",
			ui.Label(resource.FixedHint()).WrapMode(ui.WrapWordChar).Style(modern.MutedText),
			ui.Fixed(
				ui.FixedItem(ui.Button(resource.NormalButton()).ID("fixed-back").MinWidth(160).
					OnClick(func() { d.host.report(resource.NormalClicked()) })).Position(12, 12),
				ui.FixedItem(ui.Button().ID("fixed-front").Content(ui.Label(resource.PrimaryButton()).Style(modern.PrimaryContent)).
					Style(modern.Primary).MinWidth(160).OnClick(func() { d.host.report(resource.PrimaryClicked()) })).Position(90, 28),
			).ID("layout-fixed").MinHeight(90).MaxHeight(90).Style(modern.Sidebar)),
		section("HBox / VBox / Baseline",
			ui.HBox(ui.Label(resource.Username()), ui.TextInput().BindText(&d.username).MainWeight(1), ui.Button(resource.OK())).CrossAlign(layout.CrossBaseline).Spacing(12),
			ui.HBox(ui.HBox(ui.Label(resource.WeightOne())).Padding(12).Style(modern.Card).MainWeight(1), ui.HBox(ui.Label(resource.WeightTwo())).Padding(12).Style(modern.Card).MainWeight(2)).Spacing(12)),
		section(resource.EdgePadding(), ui.VBox(ui.Label(resource.EdgePaddingHint()).WrapMode(ui.WrapWordChar)).Paddings(geometry.Insets{Left: 28, Top: 8, Right: 12, Bottom: 20}).Style(modern.Sidebar)),
		section(resource.HWrapTitle(), ui.HWrap(chips...).Spacing(8).LineSpacing(8)),
		section(resource.VWrapTitle(), ui.VWrap(vertical...).Spacing(8).LineSpacing(20).MinHeight(95).MaxHeight(95)),
		section(resource.SplitTitle(),
			wui.HSplit(ui.ScrollView(ui.VBox(ui.Label(resource.Left()), ui.Label(resource.StartSizeHint()), ui.TextInput().ID("split-input").BindText(&d.splitInput)).Spacing(12).Padding(12)),
				wui.VSplit(ui.ScrollView(ui.VBox(ui.Label(resource.RightTop()), ui.Label(resource.AutoSize()))).MinHeight(70),
					ui.ScrollView(ui.VBox(chipsCopy(12)...).Spacing(10).Padding(12))).Ratio(d.layoutRatio).
					OnResize(func(start, end float32) {
						if start+end > 0 {
							d.layoutRatio = start / (start + end)
						}
					})).StartSize(d.layoutStart).OnResize(func(start, _ float32) { d.layoutStart = start }).MinHeight(280).MaxHeight(280)),
	)
}
func chipsCopy(n int) []ui.View {
	rows := make([]ui.View, n)
	for i := range rows {
		rows[i] = ui.Label(fmt.Sprintf(resource.ScrollRow(), i+1))
	}
	return rows
}

func newLayoutDemo(host *demo) *layoutDemo {
	return &layoutDemo{host: host, username: ui.MakeState("GOUI"), splitInput: newSampleInput(resource.SplitInputSample()), layoutStart: 200, layoutRatio: .4}
}
