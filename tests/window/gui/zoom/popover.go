package main

import (
	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
)

// 与声明式窗口共用普通Popover，检查独立Root的身份、编辑状态和动态倍率。
func (d *demo) showPopover() {
	if d.popup == nil {
		anchor := d.app.FindWidget("zoom", "popup-trigger")
		d.popup = gui.NewPopover(anchor, &gui.PopoverOptions{Transparent: true})
		d.popup.SetPlacement(gui.PopoverPlacementBottom)
		d.popup.SetModal(true)
		d.popup.SetAutoDismiss(true)
		d.popup.ConnectDismissRequest(d.popup.Hide)
		box := gui.NewLinearBox(layout.DirectionVertical)
		box.SetPadding(geometry.UniformInsets(12))
		box.SetSpacing(8)
		box.SetCrossAlign(layout.CrossStretch)
		box.AddChild(gui.NewLabel("Editable Popover / 可编辑浮层"))
		d.popupEditor = gui.NewTextInput()
		d.popupEditor.SetMinSize(geometry.Size{Width: 230})
		d.popupEditor.SetText("Select this text / 选择文字")
		d.popupEditor.SetTooltip("Tooltip inside a scaled Popover")
		box.AddChild(d.popupEditor)
		resize := gui.NewButton()
		resize.SetChild(gui.NewLabel("Cycle owner zoom"))
		resize.ConnectClicked(func() {
			d.change(func(s *demoState) {
				if s.scale < 2 {
					s.scale += .25
				} else {
					s.scale = .75
				}
			})
		})
		box.AddChild(resize)
		d.popup.SetWidget(box)
	}
	if err := d.popup.Show(); err != nil {
		panic(err)
	}
	if !d.popup.(gui.EventTarget).SetFocusedWidget(d.popupEditor) {
		panic("popover editor could not receive focus")
	}
}
