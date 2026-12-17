package ios

import (
	"unicode/utf8"

	"github.com/ebitengine/purego/objc"
	"github.com/golang-gui/goui/platform/common"
	cg "github.com/golang-gui/goui/platform/darwin/frameworks/core_graphics"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/foundation"
	ui "github.com/golang-gui/goui/platform/darwin/frameworks/uikit"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/internal/mobile"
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

// UIKeyboardHIDUsage identifies special keys and sides. Character keys are
// translated from UIKey strings instead of assuming a US keyboard.
var specialKeys = map[uintptr]events.Key{
	0x28: events.KeyEnter, 0x29: events.KeyEscape, 0x2a: events.KeyBackspace, 0x2b: events.KeyTab, 0x2c: events.KeySpace,
	0x39: events.KeyCapsLock, 0x46: events.KeyPrintScreen, 0x47: events.KeyScrollLock, 0x48: events.KeyPause,
	0x49: events.KeyInsert, 0x4a: events.KeyHome, 0x4b: events.KeyPageUp, 0x4c: events.KeyDelete, 0x4d: events.KeyEnd, 0x4e: events.KeyPageDown,
	0x4f: events.KeyArrowRight, 0x50: events.KeyArrowLeft, 0x51: events.KeyArrowDown, 0x52: events.KeyArrowUp,
	0x53: events.KeyNumLock, 0x54: events.KeyNumpadDivide, 0x55: events.KeyNumpadMultiply, 0x56: events.KeyNumpadSubtract,
	0x57: events.KeyNumpadAdd, 0x58: events.KeyNumpadEnter, 0x62: events.KeyNumpad0, 0x63: events.KeyNumpadDecimal,
	0xe0: events.KeyControl, 0xe1: events.KeyShift, 0xe2: events.KeyOption, 0xe3: events.KeyCommand,
	0xe4: events.KeyControl, 0xe5: events.KeyShift, 0xe6: events.KeyOption, 0xe7: events.KeyCommand,
}

func iosKey(code uintptr, base, modified string, mods events.Modifiers) (events.Key, events.KeyLocation) {
	location := events.KeyLocationStandard
	switch {
	case code >= 0xe0 && code <= 0xe3:
		location = events.KeyLocationLeft
	case code >= 0xe4 && code <= 0xe7:
		location = events.KeyLocationRight
	case code >= 0x59 && code <= 0x61:
		return events.KeyNumpad1 + events.Key(code-0x59), events.KeyLocationNumpad
	case code >= 0x54 && code <= 0x63:
		location = events.KeyLocationNumpad
	case code >= 0x3a && code <= 0x45:
		return events.KeyF1 + events.Key(code-0x3a), location
	case code >= 0x68 && code <= 0x73:
		return events.KeyF13 + events.Key(code-0x68), location
	}
	if key := specialKeys[code]; key != events.KeyUnknown {
		return key, location
	}
	var fallback events.Key
	if mods&^events.ModifierShift == events.ModifierCommand {
		if len(modified) == 1 {
			key := mobile.CharacterKey(rune(modified[0]), events.KeyUnknown)
			if key >= events.KeyA && key <= events.KeyZ {
				return key, location
			}
		}
		if code >= 4 && code <= 29 {
			fallback = events.KeyA + events.Key(code-4)
		}
	}
	r, n := utf8.DecodeRuneInString(base)
	if n == 0 || n != len(base) {
		return events.KeyUnknown, location
	}
	return mobile.CharacterKey(r, fallback), location
}

type keyboard struct{ pressed map[uintptr]events.Key }

func (k *keyboard) event(code uintptr, base, modified string, mods events.Modifiers, down bool) events.KeyEvent {
	key, location := iosKey(code, base, modified, mods)
	saved, held := k.pressed[code]
	if held {
		key = saved
	}
	kind := events.KeyUp
	if down {
		kind = events.KeyDown
		if k.pressed == nil {
			k.pressed = make(map[uintptr]events.Key)
		}
		k.pressed[code] = key
	} else {
		delete(k.pressed, code)
	}
	return events.KeyEvent{EventType: kind, Key: key, Location: location, Modifiers: mods, Repeat: down && held}
}

// UIKit owns text insertion, including composition. Only route hardware
// presses that reach the content controller through the responder chain.
func (h *nativeState) keyPress(controller ui.UIViewController, key ui.UIKey, down bool) (handled bool) {
	onSystemThread(func() {
		w := h.bound
		if h.controller.ID != controller.ID || w == nil || w.Destroyed() || !h.foreground || !h.wanted.Load() || !h.window.IsKeyWindow() {
			return
		}
		flags := key.ModifierFlags()
		var mods events.Modifiers
		if flags&ui.UIKeyModifierShift != 0 {
			mods |= events.ModifierShift
		}
		if flags&ui.UIKeyModifierControl != 0 {
			mods |= events.ModifierControl
		}
		if flags&ui.UIKeyModifierAlternate != 0 {
			mods |= events.ModifierOption
		}
		if flags&ui.UIKeyModifierCommand != 0 {
			mods |= events.ModifierCommand
		}
		e := h.keyboard.event(key.KeyCode(), key.CharactersIgnoringModifiers(), key.Characters(), mods, down)
		e.Handled = &handled
		previous := w.dispatchingKeyDown
		w.dispatchingKeyDown = down
		defer func() { w.dispatchingKeyDown = previous }()
		w.Source().Key(e)
		if h.bound != w || w.Destroyed() || h.controller.ID != controller.ID || !h.foreground {
			handled = true
		}
	})
	return
}
