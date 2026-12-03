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
		w.emitEvent(events.NativeGestureEvent{Source: events.GestureSourceTouchpad, ID: session.id, Phase: phase, Position: geometry.Point{X: float32(e.EventX) / scale, Y: float32(e.EventY) / scale}, Delta: geometry.Point{X: float32(e.DeltaX) / scale, Y: float32(e.DeltaY) / scale}, Scale: factor, Rotation: float32(e.DeltaAngle * math.Pi / 180), Fingers: int(e.Detail), Modifiers: modifiersFromState(uint32(e.Mods.Effective))})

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
