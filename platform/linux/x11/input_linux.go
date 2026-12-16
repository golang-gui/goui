package x11

import (
	"math"
	"unsafe"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/internal/xerrors"
	"github.com/golang-gui/goui/platform/linux/libs/xi"
	"github.com/golang-gui/goui/platform/linux/libs/xlib"
)

// There is one current native input dispatch on the platform thread. Do not
// retain an XEvent pointer or restore an outer press after nested dispatch.
type nativePress struct {
	window *Window
	event  xlib.ButtonEvent
	motion bool
}

var moveResizePress nativePress

func (w *Window) emitEvent(event events.Event) {
	moveResizePress = nativePress{}
	if focus, ok := event.(events.FocusEvent); ok && !focus.Focused {
		w.dragPress = false
	}
	if w.wid != 0 {
		w.onEvent(event)
	}
}

func (w *Window) handlePointerMove(event *xlib.MotionEvent) {
	w.dispatchMouse(events.PointerEvent{
		Timestamp: w.inputClock.Timestamp(uint32(event.Time)), EventType: events.PointerMove, Position: point(event.X, event.Y),
		Buttons: buttonsFromState(event.State, w.buttons), Modifiers: modifiersFromState(event.State),
	}, xlib.ButtonEvent{Type: xlib.MotionNotify, Window: event.Window, Root: event.Root, Time: event.Time,
		XRoot: event.XRoot, YRoot: event.YRoot, State: event.State, Button: xlib.Button1, SendEvent: event.SendEvent, SameScreen: event.SameScreen})
}

func (w *Window) handlePointerCrossing(eventType events.EventType, event *xlib.CrossingEvent) {
	// Scroll axes may have advanced outside our windows. Keep crossings on the
	// core route and refresh their cumulative baselines on native entry.
	if w.xiScroll && eventType == events.PointerEnter && event.SendEvent == 0 {
		platform.refreshScrollDevices()
	}
	w.dispatchMouse(events.PointerEvent{
		Timestamp: w.inputClock.Timestamp(uint32(event.Time)), EventType: eventType, Position: point(event.X, event.Y),
		Buttons: buttonsFromState(event.State, w.buttons), Modifiers: modifiersFromState(event.State),
	}, xlib.ButtonEvent{})
}

func (w *Window) handleButton(eventType events.EventType, event *xlib.ButtonEvent) {
	if event.Type == xlib.ButtonPress && !w.xiScroll {
		if wheel, ok := wheelEvent(event, buttonsFromState(event.State, w.buttons)); ok {
			w.emitEvent(wheel)
			return
		}
	}
	button := pointerButton(event.Button)
	if button == events.PointerButtonNone {
		return
	}
	buttons := buttonsFromState(event.State, w.buttons)
	flag := pointerButtonFlag(button)
	if eventType == events.PointerDown {
		buttons |= flag
	} else {
		buttons &^= flag
	}
	w.dispatchMouse(events.PointerEvent{Timestamp: w.inputClock.Timestamp(uint32(event.Time)), EventType: eventType, Position: point(event.X, event.Y),
		Button: button, Buttons: buttons, Modifiers: modifiersFromState(event.State)}, *event)
}

// Core and XI2 delivery are alternatives, not duplicate streams. Share their
// mouse state and synchronous native-action lifetime without narrowing XI2 DIP
// positions. The ButtonEvent value is only the native move/drag context; it is
// never dispatched as a synthetic core event or passed through XIM.
func (w *Window) dispatchMouse(pointer events.PointerEvent, native xlib.ButtonEvent) {
	moveResizePress = nativePress{}
	w.buttons = pointer.Buttons
	original := native.Window == w.wid && native.SendEvent == 0 && native.SameScreen != 0
	if pointer.Button == events.PointerButtonLeft {
		w.dragPress = pointer.EventType == events.PointerDown && original
		if pointer.EventType == events.PointerDown {
			w.moveResize = false
		} else if w.moveResize {
			// The WM may consume the release after taking over an implicit grab.
			w.moveResize = false
			w.sendMoveResize(&native, 11)
		}
	}
	if original && (pointer.EventType == events.PointerDown && pointer.Button == events.PointerButtonLeft && native.Type == xlib.ButtonPress ||
		pointer.EventType == events.PointerMove && w.dragPress && pointer.Buttons&events.PointerButtonLeftDown != 0) {
		moveResizePress = nativePress{window: w, event: native, motion: pointer.EventType == events.PointerMove}
	}
	defer func() { moveResizePress = nativePress{} }()
	if w.wid != 0 {
		w.onEvent(pointer)
	}
}

func (w *Window) handleKey(eventType events.EventType, event *xlib.KeyEvent, repeat bool) {
	// When a text widget is focused, run key-downs through the input method: it
	// turns them into committed text (handler.Commit) or, for keys it does not
	// consume, a plain KeyEvent (see doc/DesignIME.md §4). Key-ups and the
	// no-IME case take the plain path below.
	if eventType == events.KeyDown && w.im != nil && w.im.enabled {
		w.im.handleKey(event, repeat)
		return
	}

	key, location := w.eventKey(eventType, event, repeat)
	var handled bool
	w.emitEvent(events.KeyEvent{
		EventType: eventType,
		Key:       key,
		Code:      events.KeyCodeUnknown,
		Location:  location,
		Modifiers: w.keyModifiers(eventType, key, event.KeyCode, event.State),
		Repeat:    repeat,
		Handled:   &handled,
	})
}

// Track the input stream delivered after XIM filtering, not its transport.
// XIM may consume an original press/release and later put the same event back
// into the queue. Counting both would mark a first press as auto-repeat, or
// let an original release clear state before a forwarded repeat arrives.
func (w *Window) trackKey(code uint32, down, filtered bool) bool {
	if filtered || code == 0 || code >= uint32(len(w.pressedKeys)) {
		return false
	}
	repeat := down && w.pressedKeys[code]
	w.pressedKeys[code] = down
	mask := byte(1 << (code % 8))
	if down {
		w.modifierKeys[code/8] |= mask
	} else {
		w.modifierKeys[code/8] &^= mask
	}
	return repeat
}

func (w *Window) eventKey(eventType events.EventType, event *xlib.KeyEvent, repeat bool) (events.Key, events.KeyLocation) {
	key, location := keyFromNativeEvent(event)
	return w.resolveShortcut(key, event.KeyCode, event.State, eventType, repeat), location
}

// Keep a borrowed letter through release even if Ctrl was released first.
// The native modifier state and standard location are unchanged.
func (w *Window) resolveShortcut(key events.Key, code, state uint32, eventType events.EventType, repeat bool) events.Key {
	if code == 0 || code >= uint32(len(w.pressedShortcuts)) {
		return key
	}
	saved := w.pressedShortcuts[code]
	if eventType == events.KeyDown && !repeat {
		saved = events.KeyUnknown
		if key == events.KeyUnknown {
			saved = platform.shortcutLetter(code, state)
		}
		w.pressedShortcuts[code] = saved
	} else if eventType == events.KeyUp {
		w.pressedShortcuts[code] = events.KeyUnknown
	}
	if saved != events.KeyUnknown {
		return saved
	}
	return key
}

func keyFromNativeEvent(event *xlib.KeyEvent) (events.Key, events.KeyLocation) {
	// XKB encodes the effective group in core state bits 13..14. Level zero
	// preserves the letter identity independently of Shift/CapsLock/AltGr;
	// text is obtained separately from XIM, never from this shortcut lookup.
	// XkbLookupKeySym applies each key's group wrap/redirect policy as well;
	// indexing group 1 directly would lose single-group function keys.
	keysym, _, _ := event.Display.XkbLookupKeySym(uint8(event.KeyCode), keyboardGroup(event.State)<<13)
	return keyFromKeysym(keysym, event.State, platform.numLockMask)
}

func keyboardGroup(state uint32) uint32 { return (state >> 13) & 3 }

func wheelEvent(event *xlib.ButtonEvent, buttons events.PointerButtons) (events.WheelEvent, bool) {
	wheel := events.WheelEvent{
		Position:   point(event.X, event.Y),
		Mode:       events.WheelDeltaStep,
		Continuity: events.WheelContinuityDiscrete,
		Buttons:    buttons,
		Modifiers:  modifiersFromState(event.State),
	}
	switch event.Button {
	case xlib.Button4:
		wheel.DeltaY = -1
	case xlib.Button5:
		wheel.DeltaY = 1
	case xlib.Button6:
		wheel.DeltaX = -1
	case xlib.Button7:
		wheel.DeltaX = 1
	default:
		return events.WheelEvent{}, false
	}
	return wheel, true
}

// point converts physical X11 pixel coordinates to logical (DIP) coordinates so
// pointer/wheel events share the gui layout coordinate space.
func point(x, y int32) geometry.Point {
	s := currentScale()
	return geometry.Point{
		X: float32(x) / s,
		Y: float32(y) / s,
	}
}

func pointerButton(button uint32) events.PointerButton {
	switch button {
	case xlib.Button1:
		return events.PointerButtonLeft
	case xlib.Button2:
		return events.PointerButtonMiddle
	case xlib.Button3:
		return events.PointerButtonRight
	case xlib.Button8:
		return events.PointerButtonBack
	case xlib.Button9:
		return events.PointerButtonForward
	default:
		return events.PointerButtonNone
	}
}

func pointerButtonFlag(button events.PointerButton) events.PointerButtons {
	switch button {
	case events.PointerButtonLeft:
		return events.PointerButtonLeftDown
	case events.PointerButtonRight:
		return events.PointerButtonRightDown
	case events.PointerButtonMiddle:
		return events.PointerButtonMiddleDown
	case events.PointerButtonBack:
		return events.PointerButtonBackDown
	case events.PointerButtonForward:
		return events.PointerButtonForwardDown
	default:
		return 0
	}
}

func buttonsFromState(state uint32, current events.PointerButtons) events.PointerButtons {
	buttons := current & (events.PointerButtonBackDown | events.PointerButtonForwardDown)
	if state&xlib.Button1Mask != 0 {
		buttons |= events.PointerButtonLeftDown
	}
	if state&xlib.Button2Mask != 0 {
		buttons |= events.PointerButtonMiddleDown
	}
	if state&xlib.Button3Mask != 0 {
		buttons |= events.PointerButtonRightDown
	}
	return buttons
}

func modifiersFromState(state uint32) events.Modifiers {
	var mods events.Modifiers
	if state&xlib.ShiftMask != 0 {
		mods |= events.ModifierShift
	}
	if state&xlib.ControlMask != 0 {
		mods |= events.ModifierControl
	}
	if state&xlib.Mod1Mask != 0 {
		mods |= events.ModifierAlt
	}
	if platform != nil && state&platform.altGraphMasks[keyboardGroup(state)] != 0 {
		mods |= events.ModifierAltGraph
	}
	return mods
}

func (w *Window) keyModifiers(eventType events.EventType, key events.Key, code, state uint32) events.Modifiers {
	mods := keyModifiersFromState(state)
	bit := modifierForKey(key)
	if bit == 0 {
		return mods
	}
	if platform != nil && code < uint32(len(platform.modifierMasks)) {
		// One native modifier slot may represent more than one public bit
		// (e.g. Level3 assigned to Mod1). Release all of this key's contributions.
		bit |= keyModifiersFromState(platform.modifierMasks[code] | keyboardGroup(state)<<13)
	}
	switch key {
	case events.KeyShift, events.KeyControl, events.KeyAlt, events.KeySuper, events.KeyAltGraph:
		if eventType == events.KeyDown {
			mods |= bit
		} else {
			mods &^= bit
			// Core X11 state describes the instant BEFORE this release. Keep
			// the bit if another down key contributes the same native modifier.
			if platform != nil {
				for code, mask := range platform.modifierMasks {
					if w.modifierKeys[code/8]&(1<<uint(code%8)) != 0 {
						mods |= keyModifiersFromState(mask|keyboardGroup(state)<<13) & bit
					}
				}
			}
		}
	}
	return mods
}

func keyModifiersFromState(state uint32) events.Modifiers {
	mods := modifiersFromState(state)
	if state&xlib.Mod4Mask != 0 {
		mods |= events.ModifierSuper
	}
	return mods
}

func modifierForKey(key events.Key) events.Modifiers {
	switch key {
	case events.KeyShift:
		return events.ModifierShift
	case events.KeyControl:
		return events.ModifierControl
	case events.KeyAlt:
		return events.ModifierAlt
	case events.KeySuper:
		return events.ModifierSuper
	case events.KeyAltGraph:
		return events.ModifierAltGraph
	default:
		return 0
	}
}

func keyFromKeysym(keysym xlib.KeySym, state, numLockMask uint32) (events.Key, events.KeyLocation) {
	if 'a' <= keysym && keysym <= 'z' {
		return events.Key(int(events.KeyA) + int(keysym-'a')), events.KeyLocationStandard
	}
	if 'A' <= keysym && keysym <= 'Z' {
		return events.Key(int(events.KeyA) + int(keysym-'A')), events.KeyLocationStandard
	}
	if '0' <= keysym && keysym <= '9' {
		return events.Key(int(events.Key0) + int(keysym-'0')), events.KeyLocationStandard
	}
	if xlib.XK_F1 <= keysym && keysym <= xlib.XK_F24 {
		return events.Key(int(events.KeyF1) + int(keysym-xlib.XK_F1)), events.KeyLocationStandard
	}
	if xlib.XK_KP_0 <= keysym && keysym <= xlib.XK_KP_9 {
		return events.Key(int(events.KeyNumpad0) + int(keysym-xlib.XK_KP_0)), events.KeyLocationNumpad
	}

	switch keysym {
	case xlib.XK_ISO_Level3_Shift:
		return events.KeyAltGraph, events.KeyLocationStandard
	case xlib.XK_Escape:
		return events.KeyEscape, events.KeyLocationStandard
	case xlib.XK_Menu:
		return events.KeyMenu, events.KeyLocationStandard
	case xlib.XK_Print:
		return events.KeyPrintScreen, events.KeyLocationStandard
	case xlib.XK_Scroll_Lock:
		return events.KeyScrollLock, events.KeyLocationStandard
	case xlib.XK_Pause, xlib.XK_Break:
		return events.KeyPause, events.KeyLocationStandard
	case xlib.XK_Return:
		return events.KeyEnter, events.KeyLocationStandard
	case xlib.XK_KP_Enter:
		return events.KeyNumpadEnter, events.KeyLocationNumpad
	case xlib.XK_Tab:
		return events.KeyTab, events.KeyLocationStandard
	case xlib.XK_BackSpace:
		return events.KeyBackspace, events.KeyLocationStandard
	case xlib.XK_Delete:
		return events.KeyDelete, events.KeyLocationStandard
	case xlib.XK_Insert:
		return events.KeyInsert, events.KeyLocationStandard
	case xlib.XK_Left:
		return events.KeyArrowLeft, events.KeyLocationStandard
	case xlib.XK_Right:
		return events.KeyArrowRight, events.KeyLocationStandard
	case xlib.XK_Up:
		return events.KeyArrowUp, events.KeyLocationStandard
	case xlib.XK_Down:
		return events.KeyArrowDown, events.KeyLocationStandard
	case xlib.XK_Home:
		return events.KeyHome, events.KeyLocationStandard
	case xlib.XK_End:
		return events.KeyEnd, events.KeyLocationStandard
	case xlib.XK_Page_Up:
		return events.KeyPageUp, events.KeyLocationStandard
	case xlib.XK_Page_Down:
		return events.KeyPageDown, events.KeyLocationStandard
	case xlib.XK_KP_Home:
		return keypadNavigationKey(events.KeyHome, events.KeyNumpad7, state, numLockMask)
	case xlib.XK_KP_Up:
		return keypadNavigationKey(events.KeyArrowUp, events.KeyNumpad8, state, numLockMask)
	case xlib.XK_KP_Page_Up:
		return keypadNavigationKey(events.KeyPageUp, events.KeyNumpad9, state, numLockMask)
	case xlib.XK_KP_Left:
		return keypadNavigationKey(events.KeyArrowLeft, events.KeyNumpad4, state, numLockMask)
	case xlib.XK_KP_Begin:
		return events.KeyNumpad5, events.KeyLocationNumpad
	case xlib.XK_KP_Right:
		return keypadNavigationKey(events.KeyArrowRight, events.KeyNumpad6, state, numLockMask)
	case xlib.XK_KP_End:
		return keypadNavigationKey(events.KeyEnd, events.KeyNumpad1, state, numLockMask)
	case xlib.XK_KP_Down:
		return keypadNavigationKey(events.KeyArrowDown, events.KeyNumpad2, state, numLockMask)
	case xlib.XK_KP_Page_Down:
		return keypadNavigationKey(events.KeyPageDown, events.KeyNumpad3, state, numLockMask)
	case xlib.XK_KP_Insert:
		return keypadNavigationKey(events.KeyInsert, events.KeyNumpad0, state, numLockMask)
	case xlib.XK_KP_Delete:
		return keypadNavigationKey(events.KeyDelete, events.KeyNumpadDecimal, state, numLockMask)
	case xlib.XK_Shift_L:
		return events.KeyShift, events.KeyLocationLeft
	case xlib.XK_Shift_R:
		return events.KeyShift, events.KeyLocationRight
	case xlib.XK_Control_L:
		return events.KeyControl, events.KeyLocationLeft
	case xlib.XK_Control_R:
		return events.KeyControl, events.KeyLocationRight
	case xlib.XK_Alt_L:
		return events.KeyAlt, events.KeyLocationLeft
	case xlib.XK_Alt_R:
		return events.KeyAlt, events.KeyLocationRight
	case xlib.XK_Super_L:
		return events.KeySuper, events.KeyLocationLeft
	case xlib.XK_Super_R:
		return events.KeySuper, events.KeyLocationRight
	case xlib.XK_Caps_Lock:
		return events.KeyCapsLock, events.KeyLocationStandard
	case xlib.XK_Num_Lock:
		return events.KeyNumLock, events.KeyLocationNumpad
	case ' ':
		return events.KeySpace, events.KeyLocationStandard
	case '-':
		return events.KeyMinus, events.KeyLocationStandard
	case '=':
		return events.KeyEqual, events.KeyLocationStandard
	case '[':
		return events.KeyBracketLeft, events.KeyLocationStandard
	case ']':
		return events.KeyBracketRight, events.KeyLocationStandard
	case '\\':
		return events.KeyBackslash, events.KeyLocationStandard
	case ';':
		return events.KeySemicolon, events.KeyLocationStandard
	case '\'':
		return events.KeyQuote, events.KeyLocationStandard
	case ',':
		return events.KeyComma, events.KeyLocationStandard
	case '.':
		return events.KeyPeriod, events.KeyLocationStandard
	case '/':
		return events.KeySlash, events.KeyLocationStandard
	case '`':
		return events.KeyBackquote, events.KeyLocationStandard
	case xlib.XK_KP_Add:
		return events.KeyNumpadAdd, events.KeyLocationNumpad
	case xlib.XK_KP_Subtract:
		return events.KeyNumpadSubtract, events.KeyLocationNumpad
	case xlib.XK_KP_Multiply:
		return events.KeyNumpadMultiply, events.KeyLocationNumpad
	case xlib.XK_KP_Divide:
		return events.KeyNumpadDivide, events.KeyLocationNumpad
	case xlib.XK_KP_Decimal:
		return events.KeyNumpadDecimal, events.KeyLocationNumpad
	default:
		return events.KeyUnknown, events.KeyLocationStandard
	}
}

func keypadNavigationKey(navigationKey, numlockKey events.Key, state, numLockMask uint32) (events.Key, events.KeyLocation) {
	if numLockMask != 0 && state&numLockMask != 0 {
		return numlockKey, events.KeyLocationNumpad
	}
	return navigationKey, events.KeyLocationNumpad
}

func (p *Platform) initXInput() {
	opcode, errorBase, found := p.display.QueryExtension("XInputExtension")
	if !found {
		return
	}
	major, minor, ok := xi.QueryVersion(p.display)
	if !ok || major < 2 || major == 2 && minor < 1 {
		return
	}
	p.xiOpcode, p.xiMinor, p.xiError = opcode, minor, errorBase
	p.touchDevices = make(map[int32]bool)
	p.refreshScrollDevices()
	p.selectXI(p.display.DefaultRootWindow(), 0, xi.HierarchyChanged, xi.DeviceChanged)
}
func (w *Window) selectXInput() {
	if platform.xiOpcode == 0 {
		return
	}
	// Subscribe only direct slave devices: selecting indirect touch streams would
	// suppress their native pointer fallback even if the GUI ignored the contacts.
	if platform.xiMinor >= 2 {
		for _, device := range xi.DirectTouchDevices(platform.display) {
			platform.touchDevices[device] = true
			platform.selectXI(w.wid, device, xi.TouchBegin, xi.TouchUpdate, xi.TouchEnd)
		}
	}
	// XISelectEvents replaces the mask for this device selector. Keep wheel and
	// pinch subscriptions together, including the rollback to core wheel input.
	w.xiScroll = platform.selectXI(w.wid, xi.AllMasterDevices, platform.masterEvents(true)...)
	if !w.xiScroll {
		platform.selectXI(w.wid, xi.AllMasterDevices, platform.masterEvents(false)...)
	}
}
func (p *Platform) handleXInput(event *xlib.Event) bool {
	if event.Type != xlib.GenericEvent || p.xiOpcode == 0 {
		return false
	}
	cookie := event.GenericEventCookie()
	if cookie.Extension != p.xiOpcode {
		return false
	}
	if !p.display.GetEventData(cookie) {
		return true
	}
	// Copy all values before callbacks, including native-cookie-backed pointers.
	kind := cookie.Evtype
	switch kind {

	case xi.Motion, xi.ButtonPress, xi.ButtonRelease:
		e := *(*xi.DeviceEvent)(cookie.Data)
		w := windowMap[e.Event]
		var wheel events.WheelEvent
		var pointer events.PointerEvent
		var press xlib.ButtonEvent
		var scroll, mouse bool
		if w != nil && w.xiScroll && !(e.Flags&xi.PointerEmulated != 0 && p.touchDevices[e.SourceID]) {
			wheel, scroll = p.xiWheel(w, kind, e)
			pointer, press, mouse = p.xiPointer(w, kind, e)
			if kind == xi.ButtonPress && e.SendEvent == 0 {
				p.lastUserTime = e.Time
			}
		}
		p.display.FreeEventData(cookie)
		var revision uint64
		if w != nil {
			revision = w.inputRevision
		}
		if mouse {
			w.dispatchMouse(pointer, press)
		}
		if scroll && windowMap[e.Event] == w && w.wid == e.Event && w.inputRevision == revision {
			w.emitEvent(wheel)
		}

	case xi.DeviceChanged:
		e := *(*xi.DeviceChangedEvent)(cookie.Data)
		p.display.FreeEventData(cookie)
		p.refreshScrollDevices()
		if e.Reason == 2 {
			for _, w := range windowMap {
				p.selectXI(w.wid, e.SourceID)
				for _, value := range w.touches.CancelMatching(func(key uint64) bool { return uint32(key>>32) == uint32(e.SourceID) }) {
					w.emitEvent(value)
				}
			}
			clear(p.touchDevices)
			for _, w := range windowMap {
				w.selectXInput()
			}
		}
	case xi.HierarchyChanged:
		e := *(*xi.HierarchyEvent)(cookie.Data)
		changes := append([]xi.HierarchyInfo(nil), unsafe.Slice(e.Info, int(e.NumInfo))...)
		p.display.FreeEventData(cookie)
		p.refreshScrollDevices()
		for _, change := range changes {
			delete(p.touchDevices, change.DeviceID)
			if change.Flags&((1<<3)|(1<<4)|(1<<5)|(1<<7)) == 0 {
				continue
			}
			for _, w := range windowMap {
				all := w.touches.CancelMatching(func(key uint64) bool { return uint32(key>>32) == uint32(change.DeviceID) })
				for _, value := range all {
					w.emitEvent(value)
				}
				if session, ok := w.nativePinches[change.DeviceID]; ok {
					delete(w.nativePinches, change.DeviceID)
					w.emitEvent(events.NativeGestureEvent{Source: events.GestureSourceTouchpad, ID: session.id, Phase: events.GestureCancel, Scale: 1})
				}
			}
		}
		for _, w := range windowMap {
			w.selectXInput()
		}
	case xi.TouchBegin, xi.TouchUpdate, xi.TouchEnd:
		e := *(*xi.DeviceEvent)(cookie.Data)
		p.display.FreeEventData(cookie)
		w := windowMap[e.Event]
		if w == nil {
			return true
		}
		if !p.touchDevices[e.SourceID] {
			return true
		}
		phase := events.PointerMove
		if kind == xi.TouchBegin {
			phase = events.PointerDown
			p.lastUserTime = e.Time
		}
		if kind == xi.TouchEnd {
			phase = events.PointerUp
		}
		scale := currentScale()
		value := events.PointerEvent{Timestamp: w.inputClock.Timestamp(uint32(e.Time)), EventType: phase, Position: geometry.Point{X: float32(e.EventX) / scale, Y: float32(e.EventY) / scale}, Modifiers: modifiersFromState(uint32(e.Mods.Effective))}
		if value, ok := w.touches.Update(uint64(uint32(e.SourceID))<<32|uint64(uint32(e.Detail)), value); ok {
			w.emitEvent(value)
		}
	case xi.GesturePinchBegin, xi.GesturePinchUpdate, xi.GesturePinchEnd:
		e := *(*xi.PinchEvent)(unsafe.Pointer(cookie.Data))
		p.display.FreeEventData(cookie)
		w := windowMap[e.Event]
		if w == nil {
			return true
		}
		phase := events.GestureUpdate
		session, exists := w.nativePinches[e.SourceID]
		if kind == xi.GesturePinchBegin {
			if exists {
				delete(w.nativePinches, e.SourceID)
				w.emitEvent(events.NativeGestureEvent{Source: events.GestureSourceTouchpad, ID: session.id, Phase: events.GestureCancel, Scale: 1})
				if w.wid == 0 {
					return true
				}
			}
			w.gestureID++
			session = nativePinch{id: w.gestureID, scale: 1}
			phase = events.GestureBegin
		} else if !exists {
			return true
		}
		if kind == xi.GesturePinchEnd {
			phase = events.GestureEnd
			if e.Flags&1 != 0 {
				phase = events.GestureCancel
			}
		}
		scale := currentScale()
		factor := float32(1)
		if e.Scale > 0 && session.scale > 0 {
			factor = float32(e.Scale) / session.scale
			session.scale = float32(e.Scale)
		}
		if w.nativePinches == nil {
			w.nativePinches = make(map[int32]nativePinch)
		}
		if kind == xi.GesturePinchEnd {
			delete(w.nativePinches, e.SourceID)
		} else {
			w.nativePinches[e.SourceID] = session
		}
		w.emitEvent(events.NativeGestureEvent{Source: events.GestureSourceTouchpad, ID: session.id, Phase: phase, Position: geometry.Point{X: float32(e.EventX) / scale, Y: float32(e.EventY) / scale}, Delta: geometry.Point{X: float32(e.DeltaX) / scale, Y: float32(e.DeltaY) / scale}, Scale: factor, Rotation: float32(e.DeltaAngle), Fingers: int(e.Detail), Modifiers: modifiersFromState(uint32(e.Mods.Effective))})

	default:
		p.display.FreeEventData(cookie)
	}
	return true
}
func (w *Window) cancelTouches() {
	w.inputRevision++
	revision, id, all := w.inputRevision, w.wid, w.touches.Cancel()
	sessions := w.nativePinches
	w.nativePinches = nil
	for _, session := range sessions {
		if w.wid != id || w.inputRevision != revision {
			break
		}
		w.emitEvent(events.NativeGestureEvent{Source: events.GestureSourceTouchpad, ID: session.id, Phase: events.GestureCancel, Scale: 1})
	}
	for _, e := range all {
		if w.wid != id || w.inputRevision != revision {
			break
		}
		w.emitEvent(e)
	}
}

type nativePinch struct {
	id    uint64
	scale float32
}

// A source may disappear between XIQueryDevice and XISelectEvents. Scope only
// the expected BadDevice/BadWindow failures to this native subscription request.
func (p *Platform) selectXI(window xlib.Window, device int32, types ...int32) bool {
	if window == 0 {
		return false
	}
	var vanished bool
	trap := xerrors.Begin(p.display, []xlib.ID{xlib.ID(window), xlib.ID(device)}, &vanished, xlib.BadWindow, uint8(p.xiError))
	status := xi.SelectEvents(p.display, window, device, types...)
	trap.End()
	// Confirm subscription errors before choosing XI or the core fallback. This
	// round trip occurs only when subscriptions change, never for wheel samples.
	p.display.Sync(false)
	return status == 0 && !vanished
}

func (p *Platform) masterEvents(scroll bool) []int32 {
	var types []int32
	if scroll {
		// Crossing events keep their existing core route; unlike device motion
		// and buttons, core and XI2 crossings can both be delivered.
		types = append(types, xi.Motion, xi.ButtonPress, xi.ButtonRelease)
	}
	if p.xiMinor >= 4 {
		types = append(types, xi.GesturePinchBegin, xi.GesturePinchUpdate, xi.GesturePinchEnd)
	}
	return types
}

type scrollAxis struct {
	number, direction int32
	increment, value  float64
	valid, preferred  bool
}

func (p *Platform) refreshScrollDevices() {
	devices := make(map[int32][]scrollAxis)
	ptr, count := xi.QueryDevice(p.display, xi.AllDevices)
	if ptr != nil {
		for _, info := range unsafe.Slice(ptr, int(count)) {
			if info.Enabled == 0 || info.Use == xi.MasterPointer || info.Use == xi.MasterKeyboard {
				continue
			}
			devices[info.DeviceID] = scrollAxes(unsafe.Slice(info.Classes, int(info.NumClasses)))
		}
		xi.FreeDeviceInfo(ptr)
	}
	// Device/source/class changes discard every old cumulative baseline. No
	// native class pointers or device-owned memory survive this query.
	p.scrollDevices = devices
}

func scrollAxes(classes []*xi.AnyClass) []scrollAxis {
	var axes []scrollAxis
	for _, class := range classes {
		if class == nil || class.Type != xi.ScrollClassType {
			continue
		}
		c := (*xi.ScrollClass)(unsafe.Pointer(class))
		if c.Number < 0 || c.Increment == 0 || math.IsNaN(c.Increment) || math.IsInf(c.Increment, 0) ||
			(c.ScrollType != xi.ScrollVertical && c.ScrollType != xi.ScrollHorizontal) {
			continue
		}
		a := scrollAxis{number: c.Number, direction: c.ScrollType, increment: c.Increment, preferred: c.Flags&xi.ScrollPreferred != 0}
		for _, class := range classes {
			if class == nil || class.Type != xi.ValuatorClassType {
				continue
			}
			v := (*xi.ValuatorClass)(unsafe.Pointer(class))
			if v.Number == a.number && v.SourceID == c.SourceID {
				a.value = v.Value
				a.valid = !math.IsNaN(v.Value) && !math.IsInf(v.Value, 0)
				break
			}
		}
		replaced := false
		for i := range axes {
			if axes[i].direction == a.direction {
				if a.preferred && !axes[i].preferred {
					axes[i] = a
				}
				replaced = true
				break
			}
		}
		if !replaced {
			axes = append(axes, a)
		}
	}
	return axes
}

func (a *scrollAxis) delta(value float64) float64 {
	previous, valid := a.value, a.valid
	a.value = value
	a.valid = !math.IsNaN(value) && !math.IsInf(value, 0)
	if !valid || !a.valid {
		return 0
	}
	delta := (value - previous) / a.increment
	if math.IsNaN(delta) || math.IsInf(delta, 0) {
		return 0
	}
	return delta
}

func (p *Platform) xiWheel(w *Window, kind int32, e xi.DeviceEvent) (events.WheelEvent, bool) {
	scale := float64(currentScale())
	wheel := events.WheelEvent{Position: geometry.Point{X: float32(e.EventX / scale), Y: float32(e.EventY / scale)}, Mode: events.WheelDeltaStep,
		Buttons: xiButtons(e.Buttons, w.buttons), Modifiers: modifiersFromState(uint32(e.Mods.Effective))}
	axes := p.scrollDevices[e.SourceID]
	if kind == xi.Motion {
		if e.Valuators.MaskLen <= 0 || e.Valuators.Mask == nil || e.Valuators.Values == nil {
			return wheel, false
		}
		// Values are packed densely in ascending order of the sparse axis mask.
		mask := unsafe.Slice(e.Valuators.Mask, int(e.Valuators.MaskLen))
		values := e.Valuators.Values
		for byteIndex, bits := range mask {
			for bit := 0; bit < 8; bit++ {
				if bits&(1<<bit) == 0 {
					continue
				}
				value := *values
				values = (*float64)(unsafe.Add(unsafe.Pointer(values), unsafe.Sizeof(*values)))
				for i := range axes {
					if axes[i].number != int32(byteIndex*8+bit) {
						continue
					}
					delta := axes[i].delta(value)
					// Public deltas are float32; discard non-representable samples rather
					// than handing an infinity to the GUI. The baseline is still updated.
					if delta > math.MaxFloat32 || delta < -math.MaxFloat32 {
						continue
					}
					if axes[i].direction == xi.ScrollHorizontal {
						wheel.DeltaX += float32(delta)
					} else {
						wheel.DeltaY += float32(delta)
					}
				}
			}
		}
		wheel.Continuity = events.WheelContinuityContinuous
	} else if kind == xi.ButtonPress {
		direction := int32(xi.ScrollVertical)
		switch e.Detail {
		case 4:
			wheel.DeltaY = -1
		case 5:
			wheel.DeltaY = 1
		case 6:
			wheel.DeltaX = -1
			direction = xi.ScrollHorizontal
		case 7:
			wheel.DeltaX = 1
			direction = xi.ScrollHorizontal
		default:
			return wheel, false
		}
		for _, axis := range axes {
			if axis.direction == direction {
				return wheel, false
			}
		}
		wheel.Continuity = events.WheelContinuityDiscrete
	} else {
		return wheel, false
	}
	return wheel, wheel.DeltaX != 0 || wheel.DeltaY != 0
}

// xiButtons copies the native snapshot while the event cookie is still valid.
func xiButtons(state xi.ButtonState, fallback events.PointerButtons) events.PointerButtons {
	if state.MaskLen <= 0 || state.Mask == nil {
		return fallback
	}
	mask := unsafe.Slice(state.Mask, int(state.MaskLen))
	var buttons events.PointerButtons
	for _, button := range []struct {
		number int
		flag   events.PointerButtons
	}{
		{1, events.PointerButtonLeftDown}, {2, events.PointerButtonMiddleDown}, {3, events.PointerButtonRightDown},
		{8, events.PointerButtonBackDown}, {9, events.PointerButtonForwardDown},
	} {
		if button.number/8 < len(mask) && mask[button.number/8]&(1<<uint(button.number%8)) != 0 {
			buttons |= button.flag
		}
	}
	return buttons
}

func (p *Platform) xiPointer(w *Window, kind int32, e xi.DeviceEvent) (events.PointerEvent, xlib.ButtonEvent, bool) {
	var pointer events.PointerEvent
	var native xlib.ButtonEvent
	switch kind {
	case xi.Motion:
		// A scroll-only valuator update is not a cursor movement. Mixed samples
		// still deliver both their actual pointer position and wheel delta.
		if p.xiScrollOnly(e) {
			return pointer, native, false
		}
		pointer.EventType = events.PointerMove
		native.Type, native.Button = xlib.MotionNotify, xlib.Button1
	case xi.ButtonPress, xi.ButtonRelease:
		pointer.Button = pointerButton(uint32(e.Detail))
		if pointer.Button == events.PointerButtonNone {
			return pointer, native, false
		}
		pointer.EventType, native.Type = events.PointerDown, xlib.ButtonPress
		if kind == xi.ButtonRelease {
			pointer.EventType, native.Type = events.PointerUp, xlib.ButtonRelease
		}
		native.Button = uint32(e.Detail)
	default:
		return pointer, native, false
	}
	scale := float64(currentScale())
	pointer.Timestamp = w.inputClock.Timestamp(uint32(e.Time))
	pointer.Position = geometry.Point{X: float32(e.EventX / scale), Y: float32(e.EventY / scale)}
	pointer.Buttons = xiButtons(e.Buttons, w.buttons)
	pointer.Modifiers = modifiersFromState(uint32(e.Mods.Effective))
	native.Window, native.Root, native.Time = e.Event, e.Root, e.Time
	native.XRoot, native.YRoot = int32(math.Floor(e.RootX)), int32(math.Floor(e.RootY))
	native.SendEvent = xlib.Bool(e.SendEvent)
	if e.Root != 0 {
		native.SameScreen = 1
	}
	native.State = uint32(e.Mods.Effective) | uint32(e.Group.Effective&3)<<13
	for _, b := range []struct {
		flag events.PointerButtons
		mask uint32
	}{
		{events.PointerButtonLeftDown, xlib.Button1Mask}, {events.PointerButtonMiddleDown, xlib.Button2Mask}, {events.PointerButtonRightDown, xlib.Button3Mask},
	} {
		if pointer.Buttons&b.flag != 0 {
			native.State |= b.mask
		}
	}
	flag := pointerButtonFlag(pointer.Button)
	if kind == xi.ButtonPress {
		pointer.Buttons |= flag
	} else if kind == xi.ButtonRelease {
		pointer.Buttons &^= flag
	}
	return pointer, native, true
}

func (p *Platform) xiScrollOnly(e xi.DeviceEvent) bool {
	axes := p.scrollDevices[e.SourceID]
	if len(axes) == 0 || e.Valuators.MaskLen <= 0 || e.Valuators.Mask == nil {
		return false
	}
	any := false
	for i, bits := range unsafe.Slice(e.Valuators.Mask, int(e.Valuators.MaskLen)) {
		for bit := 0; bit < 8; bit++ {
			if bits&(1<<bit) == 0 {
				continue
			}
			any = true
			found := false
			for _, axis := range axes {
				if axis.number == int32(i*8+bit) {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
	}
	return any
}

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
