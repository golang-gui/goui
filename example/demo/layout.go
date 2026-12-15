package main

import (
	"fmt"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/example/demo/resource"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/gui/textformat"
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
	zoomScale                ui.State[float32]
	zoomBars, zoomPopovers   ui.State[bool]
	zoomPrefix               ui.State[string]
	zoomFormat               ui.State[int]
	zoomFormats              *gui.SliceListModel[wui.DropDownItem]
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
		ui.Build(d.zoomCard),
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

func (d *layoutDemo) resetZoom() {
	d.zoomScale.Set(1)
	d.zoomBars.Set(false)
	d.zoomPopovers.Set(true)
}

func (d *layoutDemo) zoomCard() ui.View {
	scale := d.zoomScale.Get()
	var controls []ui.View
	for _, factor := range []float32{.75, 1, 1.25, 1.5, 2} {
		controls = append(controls, wui.CheckButton(fmt.Sprintf("%.0f%%", factor*100)).
			Appearance(wui.CheckAppearanceButton).Checked(scale == factor).FocusOnPointer(false).
			OnChange(func(state wui.CheckState) {
				if state == wui.CheckChecked {
					d.zoomScale.Set(factor)
				}
			}))
	}
	controls = append(controls, ui.Button(resource.ZoomReset()).FocusOnPointer(false).OnClick(d.resetZoom))
	return section("Zoom",
		wui.CheckButtonGroup(ui.HWrap(controls...).Spacing(8).LineSpacing(8)),
		ui.HWrap(
			wui.Switch(resource.ZoomBars()).Checked(d.zoomBars.Get()).FocusOnPointer(false).OnChange(d.zoomBars.Set),
			wui.Switch(resource.ZoomPopovers()).Checked(d.zoomPopovers.Get()).FocusOnPointer(false).OnChange(d.zoomPopovers.Set),
		).Spacing(20).LineSpacing(8),
		ui.Label(resource.ZoomHint()).WrapMode(ui.WrapWordChar).Style(modern.MutedText),
		d.zoomPreview(),
	)
}

func (d *layoutDemo) zoomPreview() *ui.ZoomView {
	// Keep the same editor and scroll view when moving the scale across the viewport.
	outer, inner := float32(1), d.zoomScale.Get()
	if d.zoomBars.Get() {
		outer, inner = inner, outer
	}
	popovers := d.zoomPopovers.Get()
	content := ui.VBox(
		ui.HWrap(
			ui.Icon(d.host.logo).Size(24),
			ui.TextInput().ID("zoom-prefix").BindText(&d.zoomPrefix).Placeholder(resource.InputPlaceholder()),
			wui.DropDown(d.zoomFormats).ID("zoom-format").MinWidth(88).Selected(d.zoomFormat.Get()).
				OnSelected(d.zoomFormat.Set).OnOpenError(func(err error) { d.host.result(resource.OpenDropDown(), err) }),
		).Spacing(10).LineSpacing(8).MainAlign(layout.MainCenter),
		ui.Build(d.zoomFiles),
	).Padding(12).Spacing(10).CrossAlign(layout.CrossStretch)
	scroll := ui.ScrollView(ui.Zoom(content).Scale(inner).ScalePopovers(popovers)).
		Direction(ui.ScrollVertical).ID("zoom-scroll")
	return ui.Zoom(scroll).Scale(outer).ScalePopovers(popovers).Style(modern.Sidebar).MinHeight(240).MaxHeight(240)
}

func (d *layoutDemo) zoomFiles() ui.View {
	prefix, ext := d.zoomPrefix.Get(), d.zoomFormats.ItemAt(d.zoomFormat.Get()).Text
	files := make([]ui.View, 10)
	for i := range files {
		name := textformat.Literal(fmt.Sprintf("%s-%02d%s", prefix, i+1, ext))
		files[i] = ui.Button().Style(modern.Flat).Content(ui.HBox(
			ui.Icon(d.host.icons[0]).Size(18).Style(modern.AccentIcon),
			ui.Label(name).WrapMode(ui.WrapWordChar).MainWeight(1),
		).Spacing(8).CrossAlign(layout.CrossCenter)).OnClick(func() { d.host.report(name) })
	}
	return ui.VBox(files...).Spacing(4).CrossAlign(layout.CrossStretch)
}

func chipsCopy(n int) []ui.View {
	rows := make([]ui.View, n)
	for i := range rows {
		rows[i] = ui.Label(fmt.Sprintf(resource.ScrollRow(), i+1))
	}
	return rows
}

func newLayoutDemo(host *demo) *layoutDemo {
	d := &layoutDemo{
		host: host, username: ui.MakeState("GOUI"), splitInput: newSampleInput(resource.SplitInputSample()),
		layoutStart: 200, layoutRatio: .4, zoomPrefix: ui.MakeState("GOUI"),
		zoomFormats: gui.NewSliceListModel([]wui.DropDownItem{{Text: ".svg"}, {Text: ".png"}, {Text: ".jpg"}, {Text: ".webp"}}),
	}
	d.resetZoom()
	return d
}
