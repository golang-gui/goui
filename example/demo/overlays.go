package main

import (
	"fmt"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/example/demo/resource"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/mlang"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/theme/modern"
	"github.com/golang-gui/goui/ui"
	wui "github.com/golang-gui/goui/widgets/ui"
)

// overlaysDemo owns this feature for the lifetime of the gallery.
// host is borrowed for shared assets and application operations.
type overlaysDemo struct {
	host            *demo
	panel           ui.State[bool]
	mask            ui.State[bool]
	popup           gui.Popover
	toast           wui.ToastHandle
	commandEnabled  ui.State[bool]
	commandCount    ui.State[int]
	commandChecked  ui.State[bool]
	inWindowMenu    ui.State[bool]
	followAnchor    ui.State[bool]
	animateBackdrop ui.State[bool]
}

func (d *overlaysDemo) View() ui.View { return ui.Build(d.view) }

func (d *overlaysDemo) view() ui.View {
	long := make([]*ui.MenuItemDecl, 45)
	for i := range long {
		long[i] = ui.MenuItem(fmt.Sprintf(resource.LongMenuItem(), i+1), func() { d.host.report(fmt.Sprintf(resource.MenuSelected(), i+1)) })
	}
	base := page("overlay-content", resource.Overlays(), resource.OverlaysHint(),
		section("MenuBar",
			ui.Build(d.menuBar),
			ui.Build(func() ui.View {
				return wui.Switch(resource.InWindowMenuBar()).ID("menu-bar-in-window").Checked(d.inWindowMenu.Get()).OnChange(d.inWindowMenu.Set)
			}),
			ui.Label(resource.MenuBarHint()).WrapMode(gui.WrapWordChar).Style(modern.MutedText)),
		section("PopoverMenu",
			wui.Switch(resource.FollowAnchor()).ID("popover-follow").Checked(d.followAnchor.Get()).OnChange(d.followAnchor.Set),
			ui.HWrap(ui.MenuButton(resource.ActionsMenu()).ID("command-menu").Menu(ui.MenuItem(resource.Execute()).Command("demo.execute"), d.moreActions(), ui.MenuItem(resource.DisabledMenuItem(), nil).Enabled(false), ui.MenuSeparator(), ui.MenuItem(resource.ShowToast(), func() { d.showToast(resource.MenuToast()) })),
				ui.MenuButton(resource.LongMenu()).Menu(long...),
				ui.Button(resource.Popover()).ID("popover-anchor").OnClick(d.openPopover),
				ui.Button(resource.Popover()+" (Overlay)").ID("popover-overlay-anchor").OnClick(func() { d.openPopoverMode("popover-overlay-anchor", gui.PopoverPresentationOverlay) })).Spacing(12).LineSpacing(8),
			ui.Build(func() ui.View {
				return wui.Switch(resource.CommandEnabled()).ID("command-enabled").Checked(d.commandEnabled.Get()).OnChange(d.commandEnabled.Set)
			}),
			ui.Build(func() ui.View {
				return ui.Label(fmt.Sprintf(resource.CommandCount(), d.commandCount.Get())).ID("command-count")
			}),
			ui.Build(func() ui.View {
				return wui.Switch(resource.CheckedCommand()).ID("command-checked").Checked(d.commandChecked.Get()).OnChange(d.commandChecked.Set)
			}),
			ui.Label(resource.CommandHint()).WrapMode(gui.WrapWordChar).Style(modern.MutedText)),
		section("Overlay",
			wui.Switch(resource.AnimateBackdrop()).ID("dialog-animated").Checked(d.animateBackdrop.Get()).OnChange(d.animateBackdrop.Set),
			ui.HWrap(ui.Button(resource.SearchPanel()).ID("open-panel").OnClick(func() { d.panel.Set(!d.panel.Get()) }),
				ui.Button(resource.MaskDialog()).ID("open-dialog").OnClick(func() {
					if d.popup != nil {
						d.popup.Hide()
					}
					d.mask.Set(true)
				}),
				ui.Button(resource.ToastButton()).ID("open-toast").OnClick(func() { d.showToast(resource.ToastHint()) })).Spacing(12).LineSpacing(8),
			ui.TextInput().BindText(&d.host.input), ui.Button(resource.BackgroundAction()).OnClick(func() { d.host.report(resource.BackgroundClicked()) }),
			ui.Label(resource.ModalHint()).WrapMode(gui.WrapWordChar)),
		section(resource.ScrollableBackground(), ui.VBox(chipsCopy(25)...).Spacing(12)),
	)
	panel := ui.VBox(ui.Label(resource.Search()).Style("demo-subheading"), ui.TextInput().BindText(&d.host.input), ui.Button(resource.ClosePanel()).OnClick(func() { d.panel.Set(false) })).Padding(16).Spacing(12).CrossAlign(layout.CrossStretch).Style(modern.Card).MinWidth(300).MaxWidth(330).Visible(d.panel.Get())
	return ui.Overlay(base,
		ui.OverlayItem(panel).OnPosition(func(a, s geometry.Size, p *geometry.Point) { *p = geometry.Point{X: max(0, a.Width-s.Width-20), Y: 20} }),
	).ID("page-overlays").MainWeight(1)
}

func (d *overlaysDemo) dialog() ui.View {
	return wui.Dialog(ui.VBox(
		ui.Label(resource.ConfirmQuestion()).Style("demo-subheading"),
		ui.Label(resource.ModalHint()).WrapMode(gui.WrapWordChar),
		ui.TextInput().ID("dialog-input").Placeholder(resource.InputPlaceholder()),
		ui.HBox(ui.Button(resource.Cancel()).ID("dialog-cancel").OnClick(d.closeDialog),
			ui.Button().ID("dialog-confirm").Content(ui.Label(resource.Confirm()).Style(modern.PrimaryContent)).Style(modern.Primary).OnClick(func() { d.closeDialog(); d.showToast(resource.Confirmed()) })).Spacing(12).MainAlign(layout.MainEnd),
	).Spacing(16).CrossAlign(layout.CrossStretch).MaxWidth(450)).Padding(24).
		BackdropCaptionMode(wui.BackdropCaptionTop).CloseOnOutside(true).
		OnCloseRequest(d.closeDialog).ID("demo-dialog").Animated(d.animateBackdrop.Get()).Opened(d.mask.Get())
}
func (d *overlaysDemo) closeDialog() { d.mask.Set(false) }
func (d *overlaysDemo) stop() {
	_ = d.toast.Close() // Best effort: the declaration can already have been released.
	if d.popup != nil {
		d.popup.Destroy()
		d.popup = nil
	}
	d.panel.Set(false)
	d.mask.Set(false)
}

func (d *overlaysDemo) openPopover() {
	d.openPopoverMode("popover-anchor", gui.PopoverPresentationAuto)
}

func (d *overlaysDemo) openPopoverMode(anchorID string, presentation gui.PopoverPresentation) {
	if d.popup != nil {
		d.popup.Destroy()
		d.popup = nil
	}
	anchor := d.host.app.FindWidget("main", anchorID)
	if anchor == nil {
		return
	}
	p := gui.NewPopover(anchor, &gui.PopoverOptions{Presentation: presentation, Transparent: true})
	p.SetStyleName("popover")
	box := gui.NewLinearBox(layout.DirectionVertical)
	box.SetPadding(geometry.UniformInsets(16))
	box.SetSpacing(12)
	title := gui.NewLabel(resource.Popover())
	description := gui.NewLabel(resource.PopoverHint())
	closeLabel := gui.NewLabel(resource.Close())
	box.AddChild(title)
	box.AddChild(description)
	nested := gui.NewMenuButton()
	nested.SetChild(gui.NewLabel(resource.ActionsMenu()))
	nested.SetMenu(gui.NewSliceListModel([]*gui.MenuItem{gui.NewMenuItem(resource.Execute(), d.executeCommand), gui.NewMenuItem(resource.ShowToast(), func() { d.showToast(resource.MenuToast()) })}))
	box.AddChild(nested)
	button := gui.NewButton()
	button.SetChild(closeLabel)
	button.ConnectClicked(func() { p.Hide() })
	box.AddChild(button)
	p.SetWidget(box)
	p.SetAutoAdjust(true)
	p.SetFollowAnchor(d.followAnchor.Get())
	p.SetPlacement(gui.PopoverPlacementBottom)
	p.ConnectOutsidePress(func(events.PointerEvent) { p.Hide() })
	p.ConnectOwnerFocus(func(focused bool) {
		if !focused {
			p.Hide()
		}
	})
	languageChanged := mlang.ConnectChanged(func() {
		title.SetText(resource.Popover())
		description.SetText(resource.PopoverHint())
		closeLabel.SetText(resource.Close())
	})
	// This example creates a new popover for each open. Closed/failed surfaces
	// must not keep a global language listener or touch destroyed labels.
	p.ConnectClosed(languageChanged.Disconnect)
	d.popup = p
	err := p.Show()
	if err != nil {
		languageChanged.Disconnect()
	}
	d.host.result(resource.ShowPopover(), err)
}

func (d *overlaysDemo) showToast(text string) {
	if err := d.toast.Show(ui.Label(text).WrapMode(gui.WrapWordChar), 3*time.Second); err != nil {
		d.host.result(resource.ToastButton(), err)
	}
}

// The main window owns this command; menus and shortcuts only reference it.
func (d *overlaysDemo) command() *ui.CommandDecl {
	return ui.Command("demo.execute").BindEnabled(&d.commandEnabled).OnActivate(d.executeCommand)
}

func (d *overlaysDemo) checkedCommand() *ui.CommandDecl {
	return ui.Command("demo.checked").Checkable(true).BindChecked(&d.commandChecked).
		BindEnabled(&d.commandEnabled).OnActivate(func() {
		d.commandChecked.Set(!d.commandChecked.Get())
		d.host.report(resource.CheckedCommand())
	})
}

func (d *overlaysDemo) moreActions() *ui.MenuItemDecl {
	return ui.MenuItem(resource.MoreActions()).Submenu(
		ui.MenuItem(resource.CheckedCommand()).Command("demo.checked"),
		ui.MenuItem(resource.ViewMenu()).Submenu(
			ui.MenuItem(resource.Execute()).Command("demo.execute"),
			ui.MenuItem(resource.ShowToast(), func() { d.showToast(resource.MenuToast()) })),
	)
}

func (d *overlaysDemo) menuBar() ui.View {
	mode := gui.MenuBarAuto
	if d.inWindowMenu.Get() {
		mode = gui.MenuBarInWindow
	}
	return ui.MenuBar(
		ui.MenuItem(resource.FileMenu()).Submenu(ui.MenuItem(resource.Execute()).Command("demo.execute"), d.moreActions()),
		ui.MenuItem(resource.ViewMenu()).Submenu(
			ui.MenuItem(resource.CheckedCommand()).Command("demo.checked"),
			ui.MenuItem(resource.ShowToast(), func() { d.showToast(resource.MenuToast()) })),
	).ID("demo-menu-bar").Mode(mode).OnError(func(err error) { d.host.result("MenuBar", err) })
}

func (d *overlaysDemo) executeCommand() {
	d.commandCount.Update(func(value int) int { return value + 1 })
	d.host.report(fmt.Sprintf(resource.CommandCount(), d.commandCount.Get()))
}

func (d *overlaysDemo) toggleCommand() { d.commandEnabled.Set(!d.commandEnabled.Get()) }

func newOverlaysDemo(host *demo) *overlaysDemo {
	return &overlaysDemo{
		host: host, commandEnabled: ui.MakeState(true),
		followAnchor: ui.MakeState(true), animateBackdrop: ui.MakeState(true),
	}
}
