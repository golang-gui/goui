package x11

import (
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/linux/libs/xlib"
)

// shortcutLetters contains only fallback letters, by effective XKB group and
// keycode. Build it on the first unresolved Ctrl chord after a mapping change.
type shortcutLetters [4][256]events.Key

func (p *Platform) shortcutLetter(code, state uint32) events.Key {
	if keyModifiersFromState(state)&^events.ModifierShift != events.ModifierControl {
		return events.KeyUnknown
	}
	if p.shortcutLetters == nil {
		p.shortcutLetters = buildShortcutLetters(p.display.XkbLookupKeySym, p.display.XkbKeyNames)
	}
	return p.shortcutLetters[keyboardGroup(state)][code]
}

func buildShortcutLetters(lookup func(uint8, uint32) (xlib.KeySym, uint32, bool), names func() [256][4]byte) *shortcutLetters {
	var candidates [256]events.Key
	var used [26]bool
	var present [4][26]bool
	var printable [4][256]bool
	// Consult level zero in configuration order. Reserve each letter at its
	// first position, even if a later layout puts it on a different key.
	for group := range present {
		for code := 8; code < len(candidates); code++ {
			sym, _, ok := lookup(uint8(code), uint32(group)<<13)
			if !ok {
				continue
			}
			key, _ := keyFromKeysym(sym, 0, 0)
			if key >= events.KeyA && key <= events.KeyZ {
				i := key - events.KeyA
				present[group][i] = true
				if !used[i] && candidates[code] == events.KeyUnknown {
					candidates[code] = key
				}
				used[i] = true
			}
			// Legacy character sets and Unicode keysyms. Never borrow a
			// letter for NoSymbol, dead keys, modifiers or vendor commands.
			printable[group][code] = sym >= 0xa0 && sym <= 0x20ff || sym >= 0x01000100 && sym <= 0x0110ffff
		}
	}
	// Never fill individual gaps in a Latin layout with US positions.
	if used == [26]bool{} {
		for code, name := range names() {
			candidates[code] = usPositionLetters[string(name[:])]
		}
	}
	var result shortcutLetters
	for group := range result {
		for code, key := range candidates {
			if key != events.KeyUnknown && printable[group][code] && !present[group][key-events.KeyA] {
				result[group][code] = key
			}
		}
	}
	return &result
}

// XKB row/column names identify physical positions across different server
// keycode assignments. Unrecognized names intentionally have no fallback.
var usPositionLetters = map[string]events.Key{
	"AD01": events.KeyQ, "AD02": events.KeyW, "AD03": events.KeyE, "AD04": events.KeyR, "AD05": events.KeyT,
	"AD06": events.KeyY, "AD07": events.KeyU, "AD08": events.KeyI, "AD09": events.KeyO, "AD10": events.KeyP,
	"AC01": events.KeyA, "AC02": events.KeyS, "AC03": events.KeyD, "AC04": events.KeyF, "AC05": events.KeyG,
	"AC06": events.KeyH, "AC07": events.KeyJ, "AC08": events.KeyK, "AC09": events.KeyL,
	"AB01": events.KeyZ, "AB02": events.KeyX, "AB03": events.KeyC, "AB04": events.KeyV, "AB05": events.KeyB,
	"AB06": events.KeyN, "AB07": events.KeyM,
}
