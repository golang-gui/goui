package android

import (
	"time"

	"github.com/golang-gui/goui/core/geometry"
	native "github.com/golang-gui/goui/platform/android/libs/android"
	"github.com/golang-gui/goui/platform/android/libs/jni"
	"github.com/golang-gui/goui/platform/android/sdk"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/internal/mobile"
)

func (h *nativeApplication) cancelTouches() {
	h.inputRevision++
	revision := h.inputRevision
	all, w := h.touches.Cancel(), h.bound
	for _, e := range all {
		if w == nil || h.bound != w || w.Destroyed() || revision != h.inputRevision {
			break
		}
		w.Source().Pointer(e)
	}
}

func (h *nativeApplication) onTouch(env jni.Env, _ jni.Object, token int64, event jni.Object, nanos int64) (handled uint8) {
	withNativeThread(func() {
		a, w := h.activityFor(token), h.bound
		if a == nil || w == nil || w.Destroyed() || !w.visible.Load() {
			return
		}
		sample, err := sdk.MotionEvent(event).Read(env)
		if err != nil {
			h.cancelTouches()
			return
		}
		points := h.decodeTouches(sample, a.density, time.Duration(nanos))
		if len(points) > 0 {
			handled = 1
			w.Source().PointerFrame(events.PointerFrameEvent{Points: points})
		}
	})
	return
}

func (h *nativeApplication) decodeTouches(sample sdk.Motion, scale float32, timestamp time.Duration) []events.PointerEvent {
	action := sample.Action
	var kind events.EventType
	switch action & native.MotionActionMask {
	case native.MotionActionDown, native.MotionActionPointerDown:
		kind = events.PointerDown
	case native.MotionActionUp, native.MotionActionPointerUp:
		kind = events.PointerUp
		if sample.Flags&native.MotionFlagCanceled != 0 {
			kind = events.PointerCancel
		}
	case native.MotionActionMove:
		kind = events.PointerMove
	case native.MotionActionCancel:
		kind = events.PointerCancel
	default:
		return nil
	}
	modifiers := androidModifiers(sample.Meta)
	device := uint64(uint32(sample.Device)) << 32
	var points []events.PointerEvent
	for i, p := range sample.Pointers {
		if kind != events.PointerMove && action&native.MotionActionMask != native.MotionActionCancel && i != int((action&native.MotionActionPointerIndexMask)>>native.MotionActionPointerIndexShift) {
			continue
		}
		if (kind == events.PointerDown || kind == events.PointerMove) && p.Tool != native.MotionToolFinger {
			continue
		}
		key := device | uint64(uint32(p.ID))
		position := mobile.ClientPoint(geometry.Point{X: p.X / scale, Y: p.Y / scale}, scale)
		e := events.PointerEvent{Timestamp: timestamp, EventType: kind, Position: position, Modifiers: modifiers}
		if point, ok := h.touches.Update(key, e); ok {
			points = append(points, point)
		}
	}
	return points
}

// Keys belong to the window, even when no text editor is bound. Only
// PreventDefault suppresses the View's subsequent native character handling.
func (h *nativeApplication) onKey(_ jni.Env, _ jni.Object, token int64, device, code, meta, base, repeat int32, down uint8) (result uint8) {
	withNativeThread(func() {
		a, w := h.activityFor(token), h.bound
		if a == nil || !a.started || !a.focused || w == nil || w.Destroyed() {
			return
		}
		e := a.keyboard.event(device, code, meta, base, repeat, down != 0)
		if e.Key == events.KeyUnknown && base == 0 {
			return
		}
		handled := false
		e.Handled = &handled
		w.Source().Key(e)
		if handled || h.activity != a || h.bound != w || w.Destroyed() || !a.focused || !a.started {
			result = 1
		}
	})
	return
}

// android.view.KeyEvent constants for non-character keys. KEYCODE_BACK and
// system keys remain under the Activity's normal dispatch.
var androidKeys = map[int32]events.Key{
	19: events.KeyArrowUp, 20: events.KeyArrowDown, 21: events.KeyArrowLeft, 22: events.KeyArrowRight,
	57: events.KeyAlt, 58: events.KeyAlt, 59: events.KeyShift, 60: events.KeyShift,
	61: events.KeyTab, 62: events.KeySpace, 66: events.KeyEnter, 67: events.KeyBackspace,
	92: events.KeyPageUp, 93: events.KeyPageDown, 111: events.KeyEscape, 112: events.KeyDelete,
	113: events.KeyControl, 114: events.KeyControl, 115: events.KeyCapsLock, 116: events.KeyScrollLock,
	117: events.KeySuper, 118: events.KeySuper, 120: events.KeyPrintScreen, 121: events.KeyPause,
	122: events.KeyHome, 123: events.KeyEnd, 124: events.KeyInsert, 143: events.KeyNumLock,
	154: events.KeyNumpadDivide, 155: events.KeyNumpadMultiply, 156: events.KeyNumpadSubtract,
	157: events.KeyNumpadAdd, 158: events.KeyNumpadDecimal, 160: events.KeyNumpadEnter,
}

func androidModifiers(meta int32) events.Modifiers {
	var modifiers events.Modifiers
	if meta&native.MetaShiftOn != 0 {
		modifiers |= events.ModifierShift
	}
	if meta&native.MetaAltOn != 0 {
		modifiers |= events.ModifierAlt
	}
	if meta&native.MetaCtrlOn != 0 {
		modifiers |= events.ModifierControl
	}
	if meta&native.MetaMetaOn != 0 {
		modifiers |= events.ModifierSuper
	}
	return modifiers
}

func androidKey(code int32, base rune, mods events.Modifiers) (events.Key, events.KeyLocation) {
	location := events.KeyLocationStandard
	switch code {
	case 57, 59, 113, 117:
		location = events.KeyLocationLeft
	case 58, 60, 114, 118:
		location = events.KeyLocationRight
	}
	switch {
	case code >= 131 && code <= 142:
		return events.KeyF1 + events.Key(code-131), location
	case code >= 144 && code <= 153:
		return events.KeyNumpad0 + events.Key(code-144), events.KeyLocationNumpad
	case code >= 154 && code <= 163:
		return androidKeys[code], events.KeyLocationNumpad
	}
	if key := androidKeys[code]; key != events.KeyUnknown {
		return key, location
	}
	var fallback events.Key
	if mods&^events.ModifierShift == events.ModifierControl && code >= 29 && code <= 54 {
		fallback = events.KeyA + events.Key(code-29)
	}
	return mobile.CharacterKey(base, fallback), location
}

type keyID struct{ device, code int32 }
type keyboard struct{ pressed map[keyID]events.Key }

func (k *keyboard) event(device, code, meta, base, repeat int32, down bool) events.KeyEvent {
	mods := androidModifiers(meta)
	key, location := androidKey(code, base, mods)
	id := keyID{device, code}
	if saved, ok := k.pressed[id]; ok && (!down || repeat > 0) {
		key = saved
	}
	kind := events.KeyUp
	if down {
		kind = events.KeyDown
		if k.pressed == nil {
			k.pressed = make(map[keyID]events.Key)
		}
		k.pressed[id] = key
	} else {
		delete(k.pressed, id)
	}
	return events.KeyEvent{EventType: kind, Key: key, Location: location, Modifiers: mods, Repeat: down && repeat > 0}
}
