package android

import (
	"time"

	"github.com/golang-gui/goui/core/geometry"
	native "github.com/golang-gui/goui/platform/android/libs/android"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/internal/mobile"
)

func (h *nativeApplication) onInputCreated(address, queue uintptr) {
	withNativeThread(func() {
		a := h.activityFor(address)
		if a == nil {
			return
		}
		a.detachInput()
		if h.activity != a {
			return
		}
		a.input = queue
		native.InputQueueAttachLooper(queue, native.LooperForThread(), native.LooperPollCallback, h.inputCallback, queue)
	})
}
func (h *nativeApplication) onInputDestroyed(address, queue uintptr) {
	withNativeThread(func() {
		if a := h.activityFor(address); a != nil && a.input == queue {
			a.detachInput()
		}
	})
}
func (a *activityState) detachInput() {
	if queue := a.input; queue != 0 {
		a.input = 0
		native.InputQueueDetachLooper(queue)
		androidApplication.cancelTouches()
	}
}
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
func (h *nativeApplication) onInput(_ int32, _ int32, queue uintptr) int32 {
	withNativeThread(func() {
		a := h.activity
		if a == nil || a.input != queue {
			return
		}
		for h.activity == a && a.input == queue {
			event, status := native.InputQueueGetEvent(queue)
			if status < 0 {
				return
			}
			if native.InputQueuePreDispatchEvent(queue, event) != 0 {
				continue
			}
			// Copy all native values and finish the borrowed event before entering user
			// callbacks, which can synchronously close the host or replace its queue.
			packet, handled := decodeTouches(event, a.density)
			native.InputQueueFinishEvent(queue, event, handled)
			w, revision := h.bound, h.inputRevision
			if w == nil || w.Destroyed() || !w.visible.Load() {
				continue
			}
			var points []events.PointerEvent
			for _, item := range packet {
				if h.activity != a || a.input != queue || h.bound != w || w.Destroyed() || !w.visible.Load() || revision != h.inputRevision {
					break
				}
				item.event.Position = mobile.ClientPoint(item.event.Position, a.density)
				if e, ok := h.touches.Update(item.key, item.event); ok {
					points = append(points, e)
				}
			}
			if len(points) != 0 {
				w.Source().PointerFrame(events.PointerFrameEvent{Points: points})
			}
		}
	})
	return 1
}

type touchSample struct {
	key   uint64
	event events.PointerEvent
}

func decodeTouches(event uintptr, scale float32) ([]touchSample, int32) {
	if native.InputEventGetType(event) != native.InputEventTypeMotion || native.InputEventGetSource(event)&native.InputSourceTouchscreen != native.InputSourceTouchscreen {
		return nil, 0
	}
	action := native.MotionEventGetAction(event)

	var kind events.EventType
	switch action & native.MotionActionMask {
	case native.MotionActionDown, native.MotionActionPointerDown:
		kind = events.PointerDown
	case native.MotionActionUp, native.MotionActionPointerUp:
		kind = events.PointerUp
		if native.MotionEventGetFlags(event)&native.MotionFlagCanceled != 0 {
			kind = events.PointerCancel
		}
	case native.MotionActionMove:
		kind = events.PointerMove
	case native.MotionActionCancel:
		kind = events.PointerCancel
	default:
		return nil, 0
	}
	var modifiers events.Modifiers
	meta := native.MotionEventGetMetaState(event)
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
	device := uint64(uint32(native.InputEventGetDeviceID(event))) << 32
	count := native.MotionEventGetPointerCount(event)
	var packet []touchSample
	for i := uintptr(0); i < count; i++ {
		if kind != events.PointerMove && action&native.MotionActionMask != native.MotionActionCancel && i != uintptr((action&native.MotionActionPointerIndexMask)>>native.MotionActionPointerIndexShift) {
			continue
		}
		if (kind == events.PointerDown || kind == events.PointerMove) && native.MotionEventGetToolType(event, i) != native.MotionToolFinger {
			continue
		}
		packet = append(packet, touchSample{
			key: device | uint64(uint32(native.MotionEventGetPointerId(event, i))),
			event: events.PointerEvent{
				Timestamp: time.Duration(native.MotionEventGetEventTime(event)), EventType: kind,
				Position:  geometry.Point{X: native.MotionEventGetX(event, i) / scale, Y: native.MotionEventGetY(event, i) / scale},
				Modifiers: modifiers,
			},
		})
	}
	if len(packet) == 0 {
		return nil, 0
	}
	return packet, 1
}
