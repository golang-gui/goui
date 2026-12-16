package ios

import (
	"github.com/ebitengine/purego/objc"
	"github.com/golang-gui/goui/platform/common"
	cg "github.com/golang-gui/goui/platform/darwin/frameworks/core_graphics"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/foundation"
	ui "github.com/golang-gui/goui/platform/darwin/frameworks/uikit"
	"github.com/golang-gui/goui/platform/events"
)

var _ common.WindowEditMenu = (*Window)(nil)

type editMenu struct {
	request     common.EditMenu
	interaction ui.UIEditMenuInteraction
	view        ui.UIView
	acquired    bool
}

func (w *Window) ShowEditMenu(request common.EditMenu) error {
	if ui.UIEditMenuInteractionClassId.Class == 0 {
		return common.ErrUnsupported
	}
	h := w.state
	if request.ID == 0 || request.Commands == 0 || w.Destroyed() || h.bound != w ||
		!h.foreground || h.scale <= 0 || !h.view.Valid() || !h.window.IsKeyWindow() {
		return common.ErrUnavailable
	}
	w.closeEditMenu()
	if w.Destroyed() || h.bound != w || !h.view.Valid() || w.editMenu != nil {
		return common.ErrUnavailable
	}
	view := h.view
	editing := w.im != nil && w.im.view.Valid() && w.im.view.IsFirstResponder()
	m := &editMenu{request: request, view: view, acquired: !editing && !view.IsFirstResponder()}
	m.interaction = ui.UIEditMenuInteractionClassId.New(view)
	if !m.interaction.Valid() {
		return common.ErrUnavailable
	}
	w.editMenu = m
	view.AddInteraction(m.interaction)
	if m.acquired && !view.BecomeFirstResponder() || w.editMenu != m {
		w.HideEditMenu(request.ID)
		return common.ErrUnavailable
	}

	// Convert client DIP to UIKit points, accounting for the application scale.
	point := request.Anchor.Center()
	if scale := common.GetPreferScale(); scale > 0 {
		point = point.Scale(scale / h.scale)
	}
	origin := view.Bounds().Origin
	config := ui.UIEditMenuConfigurationClassId.Configuration(cg.CGPoint{X: origin.X + float64(point.X), Y: origin.Y + float64(point.Y)})
	if !config.Valid() {
		w.HideEditMenu(request.ID)
		return common.ErrUnavailable
	}
	m.interaction.Present(config)
	return nil
}

func (w *Window) HideEditMenu(id uint64) {
	if m := w.editMenu; m != nil && m.request.ID == id {
		w.closeEditMenu()
	}
}

func (w *Window) closeEditMenu() {
	m := w.editMenu
	if m == nil {
		return
	}
	w.editMenu = nil
	m.interaction.Dismiss()
	m.view.RemoveInteraction(m.interaction)
	if m.acquired && w.editMenu == nil && m.view.IsFirstResponder() {
		m.view.ResignFirstResponder()
	}
	m.interaction.Release()
}

func (h *nativeState) activeEditMenu(view ui.UIView) *editMenu {
	if w := h.bound; w != nil && !w.Destroyed() && view.ID == h.view.ID {
		return w.editMenu
	}
	return nil
}

func editCommand(action SEL) common.EditCommand {
	switch action {
	case ui.UIEditMenuSel.Cut:
		return common.EditCut
	case ui.UIEditMenuSel.Copy:
		return common.EditCopy
	case ui.UIEditMenuSel.Paste:
		return common.EditPaste
	case ui.UIEditMenuSel.SelectAll:
		return common.EditSelectAll
	}
	return 0
}

func (h *nativeState) editMenuOverrides() *ui.UIViewEditMenuOverride {
	return &ui.UIViewEditMenuOverride{
		CanBecome: func(view ui.UIView) bool { return h.activeEditMenu(view) != nil },
		CanPerform: func(view ui.UIView, action SEL, sender ID) bool {
			cmd := editCommand(action)
			if cmd == 0 {
				return objc.SendSuper[bool](view.ID, ui.UIEditMenuSel.CanPerform, action, sender)
			}
			m := h.activeEditMenu(view)
			return m != nil && m.request.Commands&cmd != 0 && (cmd != common.EditPaste || ui.UIPasteboardClassId.GeneralPasteboard().HasStrings())
		},
		Suggested: func(view ui.UIView, interaction ui.UIEditMenuInteraction, actions NSArray) ui.UIMenu {
			var items []ID
			if m := h.activeEditMenu(view); m != nil && m.interaction.ID == interaction.ID {
				s := ui.UIEditMenuSel
				for _, action := range []SEL{s.Cut, s.Copy, s.Paste, s.SelectAll} {
					if m.request.Commands&editCommand(action) != 0 {
						if cmd := ui.FindCommand(actions, action); cmd != 0 {
							items = append(items, cmd)
						}
					}
				}
				// UIKit need not send a dismissal for an empty menu.
				if len(items) == 0 {
					h.bound.deferDismiss(m)
				}
			}
			return ui.UIMenuClassId.MenuWithChildren(NSArrayClassId.ArrayWithObjects(items))
		},
		Perform: func(view ui.UIView, action SEL) {
			onSystemThread(func() {
				m := h.activeEditMenu(view)
				cmd := editCommand(action)
				if m != nil && m.request.Commands&cmd != 0 {
					h.bound.finishEditMenu(m, cmd)
				}
			})
		},
		WillDismiss: func(view ui.UIView, interaction ui.UIEditMenuInteraction) {
			onSystemThread(func() {
				m := h.activeEditMenu(view)
				if m != nil && m.interaction.ID == interaction.ID {
					h.bound.deferDismiss(m)
				}
			})
		},
	}
}

// UIKit can begin dismissal before sending the selected action. An action
// consumes this interaction synchronously, invalidating the pending dismissal.
func (w *Window) deferDismiss(m *editMenu) {
	if loop := iosApplication.loop.Load(); loop != nil {
		loop.Post(func() { w.finishEditMenu(m, 0) })
	}
}

func (w *Window) finishEditMenu(m *editMenu, command common.EditCommand) {
	if w.editMenu != m || w.Destroyed() {
		return
	}
	w.closeEditMenu()
	if !w.Destroyed() && w.state.bound == w {
		w.Source().EditMenu(events.EditMenuEvent{ID: m.request.ID, Command: command})
	}
}
