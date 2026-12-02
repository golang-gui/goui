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

func (p *Platform) initTouch() {
	opcode, errorBase, found := p.display.QueryExtension("XInputExtension")
	if !found {
		return
	}
	major, minor, ok := xi.QueryVersion(p.display)
	if !ok || major < 2 || major == 2 && minor < 2 {
		return
	}
	p.xiOpcode, p.xiMinor, p.xiError = opcode, minor, errorBase
	p.touchDevices = make(map[int32]bool)
	p.selectXI(p.display.DefaultRootWindow(), 0, xi.HierarchyChanged, xi.DeviceChanged)
}
func (w *Window) selectTouch() {
	if platform.xiOpcode == 0 {
		return
	}
	// Subscribe only direct slave devices: selecting indirect touch streams would
	// suppress their native pointer fallback even if the GUI ignored the contacts.
	for _, device := range xi.DirectTouchDevices(platform.display) {
		platform.touchDevices[device] = true
		platform.selectXI(w.wid, device, xi.TouchBegin, xi.TouchUpdate, xi.TouchEnd)
	}
	if platform.xiMinor >= 4 {
		platform.selectXI(w.wid, xi.AllMasterDevices, xi.GesturePinchBegin, xi.GesturePinchUpdate, xi.GesturePinchEnd)
	}

}
func (p *Platform) handleTouch(event *xlib.Event) bool {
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
	case xi.DeviceChanged:
		e := *(*xi.DeviceChangedEvent)(cookie.Data)
		p.display.FreeEventData(cookie)
		if e.Reason == 2 {
			for _, w := range windowMap {
				p.selectXI(w.wid, e.SourceID)
				for _, value := range w.touches.CancelMatching(func(key uint64) bool { return uint32(key>>32) == uint32(e.SourceID) }) {
					w.emitEvent(value)
				}
			}
			clear(p.touchDevices)
			for _, w := range windowMap {
				w.selectTouch()
			}
		}
	case xi.HierarchyChanged:
		e := *(*xi.HierarchyEvent)(cookie.Data)
		changes := append([]xi.HierarchyInfo(nil), unsafe.Slice(e.Info, int(e.NumInfo))...)
		p.display.FreeEventData(cookie)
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
			w.selectTouch()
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
		value := events.PointerEvent{EventType: phase, Position: geometry.Point{X: float32(e.EventX) / scale, Y: float32(e.EventY) / scale}, Modifiers: modifiersFromState(uint32(e.Mods.Effective))}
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
func (p *Platform) selectXI(window xlib.Window, device int32, types ...int32) {
	if window == 0 {
		return
	}
	var vanished bool
	trap := xerrors.Begin(p.display, []xlib.ID{xlib.ID(window), xlib.ID(device)}, &vanished, xlib.BadWindow, uint8(p.xiError))
	xi.SelectEvents(p.display, window, device, types...)
	trap.End()
}
