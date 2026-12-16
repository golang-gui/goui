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
	var modifiers events.Modifiers
	meta := sample.Meta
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
