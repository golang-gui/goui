// Widget子树缩放验证与体验。
// 环境：桌面窗口；Software／OpenGL，Windows另可Direct2D；设备1x／2x。
// 启动：go run ./tests/window/gui/zoom；-popovers初始缩放整个左栏；
// -auto按完成帧和可观察状态自动断言后退出，-popovers -auto验证关联浮层。
// 初始：125%，左侧仅编辑区缩放，右侧10000行虚拟列表内容缩放、滚动条保持大小。
// 操作与预期：
//  1. 切换75%至200%；正文、图标和按钮清晰绘制，裁剪和点击位置随倍率变化。
//     新倍率首次绘制后左右栏宽度保持稳定，不经历先放大再逐帧缩小。
//  2. 切换“Editor only／Whole pane”；左侧工具栏是否缩放随选择变化。
//     选择“Nested 125%”后倍率复合；倍率变化不重建编辑器或清空输入与选区。
//  3. 在左右区域滚轮／拖动滚动条，编辑正文、拖选、Tab导航，检查位置和输入法候选框。
//     右侧行点击会更新底部计数；“Last row”定位最后一行，可完整看见其按钮。
//  4. 选择Whole pane，打开Menu及两级More，悬停Count，打开DropDown和Edit。
//     预期：菜单、提示、下拉框和可编辑Popover的内容及外壳跟随倍率，点击与文字选区正确。
//     Edit内点击Cycle owner zoom：浮层保持打开，已输入文字不丢失，内容和外壳同步变大。
//  5. 点击Popup zoom切换为Fixed；内层Zoom不再影响浮层大小，定位仍跟随完整缩放。
//     再开启Nested 125%：浮层仍继承外层125%，DropDown主体宽度至少等于缩放后的锚点。
//
// 自动模式检查：通过Window.DispatchEvent点击倍率、范围、嵌套和行按钮，派发滚轮／键盘；
// 验证各倍率首帧与后续帧几何稳定、倍率复合、编辑器身份、选区保留、虚拟行数量及末行可达，最长25秒。
// 自动模式使用独立桌面，真实指针留在窗口外；浮层模式通过Shift+Tab触发提示，鼠标停留另行检查。
// Edit预置文字供选择和缩放观察；原生Popup IME仍按既有支持边界，自动确认输入通过CommitText。
// 平台差异：字体影响换行和行高，不要求跨平台金图；系统原生窗口装饰不参与缩放。
// 副作用：仅本例窗口及日志，不改剪贴板或系统设置，不启动DevServer。
// 复位：Reset恢复倍率、范围和嵌套，不清空已编辑文档。退出：关闭窗口。
package main

import (
	"flag"
	"fmt"
	"log"
	"strings"

	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/icon/svg"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/theme/modern"
	"github.com/golang-gui/goui/ui"
	wui "github.com/golang-gui/goui/widgets/ui"
)

type demoState struct {
	scale             float32
	whole, nested     bool
	fixedPopovers     bool
	selected          int
	clicks, rowClicks int
}

type demo struct {
	state       ui.State[demoState]
	model       *gui.TextModel
	rows        *gui.SliceListModel[int]
	icon        gui.IconSource
	app         ui.App
	choices     *gui.SliceListModel[wui.DropDownItem]
	popup       gui.Popover
	popupEditor *gui.TextInput
}

func main() {
	auto := flag.Bool("auto", false, "通过正常窗口输入自动验证后退出")
	popovers := flag.Bool("popovers", false, "初始缩放整个左栏，便于体验关联浮层")
	flag.Parse()
	icon, err := svg.Parse(strings.NewReader(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24"><path fill="currentColor" d="M4 3h12l4 4v14H4zm3 5h7V6H7zm0 5h10v-2H7zm0 4h10v-2H7z"/></svg>`))
	if err != nil {
		log.Fatal(err)
	}
	text := "GOUI subtree zoom / Widget 子树缩放\n\nEdit and select this text. Zoom changes the layout constraints, drawing and input coordinates together.\n可以输入中文，检查候选框、光标、选区与滚动的位置。\n\n"
	for i := range 80 {
		text += fmt.Sprintf("%02d  This is a wrapping paragraph with buttons and toolbar outside the editor. 缩放后内容在新的可用宽度内换行。\n", i+1)
	}
	d := &demo{state: ui.MakeState(demoState{scale: 1.25, whole: *popovers}), model: gui.NewTextModel(text), rows: gui.NewSliceListModel(make([]int, 10000)), icon: icon,
		choices: gui.NewSliceListModel([]wui.DropDownItem{{Text: "Option A"}, {Text: "Option B"}, {Text: "Option C"}})}
	title := "GOUI Widget Zoom — Preview"
	if *popovers {
		title = "GOUI Popover Zoom — Preview"
	}
	started := false
	err = ui.Run("org.golang-gui.WidgetZoom", func(app ui.App) ui.RootView {
		d.app = app
		if *auto && !started {
			started = true
			app.Post(func() {
				if *popovers {
					runPopoverAuto(d)
				} else {
					runAuto(d)
				}
			})
		}
		return ui.Root().StyleSheet(modern.Sheet(modern.Options{})).Windows(
			ui.Window("zoom").Title(title).Size(1200, 820).Content(ui.Build(d.content)),
		)
	})
	if err != nil {
		log.Fatal(err)
	}
}

func (d *demo) change(f func(*demoState)) {
	d.state.Update(func(s demoState) demoState { f(&s); return s })
}

func (d *demo) content() ui.View {
	s := d.state.Get()
	buttons := []ui.View{ui.Label(fmt.Sprintf("Zoom %.0f%%", s.scale*100))}
	for _, scale := range []float32{.75, 1, 1.25, 1.5, 2} {
		buttons = append(buttons, ui.Button(fmt.Sprintf("%.0f%%", scale*100)).ID(fmt.Sprintf("scale-%d", int(scale*100))).FocusOnPointer(false).OnClick(func() { d.change(func(s *demoState) { s.scale = scale }) }))
	}
	scope := "Editor only"
	if s.whole {
		scope = "Whole pane"
	}
	buttons = append(buttons,
		ui.Button(scope).ID("scope").FocusOnPointer(false).OnClick(func() { d.change(func(s *demoState) { s.whole = !s.whole }) }),
		ui.Button(fmt.Sprintf("Nested 125%%: %t", s.nested)).ID("nested").FocusOnPointer(false).OnClick(func() { d.change(func(s *demoState) { s.nested = !s.nested }) }),
		ui.Button("Reset").ID("reset").FocusOnPointer(false).OnClick(func() { d.change(func(s *demoState) { s.scale = 1.25; s.whole = false; s.nested = false }) }),
	)
	toolbar := ui.HBox(
		ui.Icon(d.icon).Size(24),
		ui.Button(fmt.Sprintf("Count %d", s.clicks)).ID("counter").Tooltip("This anchor follows its subtree scale.").OnClick(func() { d.change(func(s *demoState) { s.clicks++ }) }),
		ui.MenuButton("Menu").ID("menu").Menu(
			ui.MenuItem("More").Submenu(ui.MenuItem("Deeper").Submenu(ui.MenuItem("Leaf"))),
			ui.MenuItem("First action"), ui.MenuItem("Second action")),
		ui.Button("Edit").ID("popup-trigger").OnClick(d.showPopover),
	).Spacing(8)
	choice := wui.DropDown(d.choices).Selected(s.selected).ID("choice").OnSelected(func(index int) {
		d.change(func(s *demoState) { s.selected = index })
	})
	workScale, editorScale, nestedScale := float32(1), s.scale, float32(1)
	if s.whole {
		workScale, editorScale = s.scale, 1
	}
	if s.nested {
		nestedScale = 1.25
	}
	editor := ui.Zoom(ui.ScrollView(ui.TextView().Model(d.model).WrapMode(ui.WrapWordChar).Padding(12).ID("editor")).Style("text-view").ID("editor-scroll")).Scale(editorScale).ScalePopovers(!s.fixedPopovers).ID("editor-zoom").MainWeight(1)
	left := ui.VBox(
		ui.Label("Zoom(ScrollView(Editor)) — bars scale too"),
		ui.Zoom(ui.Zoom(ui.VBox(toolbar, choice, editor).Spacing(10).CrossAlign(layout.CrossStretch)).Scale(workScale).ScalePopovers(!s.fixedPopovers).ID("pane-zoom")).Scale(nestedScale).ID("nested-zoom").MainWeight(1),
	).Spacing(10).MainWeight(1).CrossAlign(layout.CrossStretch)
	list := ui.ListView(d.rows, func(index, _ int) ui.View {
		return ui.Button(fmt.Sprintf("Row %05d — click / 点击", index+1)).OnClick(func() { d.change(func(s *demoState) { s.rowClicks++ }) })
	}).ID("list")
	right := ui.VBox(
		ui.HBox(ui.Label("ScrollView(Zoom(List)) — fixed bars"), ui.Button("Last row").ID("last").OnClick(func() { d.app.FindWidget("zoom", "list").(*gui.ListView).Reveal(9999) })).Spacing(8),
		ui.ScrollView(ui.Zoom(list).Scale(s.scale).ID("list-zoom")).Direction(ui.ScrollVertical).ID("list-scroll"),
	).Spacing(10).MainWeight(1).CrossAlign(layout.CrossStretch)
	policy := "Popup zoom: Follow"
	if s.fixedPopovers {
		policy = "Popup zoom: Fixed"
	}
	return ui.VBox(
		ui.HBox(buttons...).Spacing(8),
		ui.HBox(ui.Button(policy).ID("popup-policy").FocusOnPointer(false).OnClick(func() {
			d.change(func(s *demoState) { s.fixedPopovers = !s.fixedPopovers })
		}), ui.Label("Whole pane: try Menu, Count tooltip, DropDown and Edit.")).Spacing(12),
		ui.HBox(left, right).Spacing(24).CrossAlign(layout.CrossStretch).MainWeight(1),
		ui.Label(fmt.Sprintf("Toolbar clicks: %d   List clicks: %d   Virtual records: 10000", s.clicks, s.rowClicks)).ID("status"),
	).Spacing(14).Padding(18).CrossAlign(layout.CrossStretch)
}
