package ui

import (
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/gui"
)

// TransformInfo shares gui.TransformInfo, including accumulated clockwise degrees.
type TransformInfo = gui.TransformInfo
type TransformOperations = gui.TransformOperations
type TransformSource = gui.TransformSource

const (
	TransformPan      = gui.TransformPan
	TransformScale    = gui.TransformScale
	TransformRotate   = gui.TransformRotate
	TransformAll      = gui.TransformAll
	TransformTouch    = gui.TransformTouch
	TransformTouchpad = gui.TransformTouchpad
	TransformSystem   = gui.TransformSystem
)

// TransformGestureDecl declares one persistent gesture controller on a widget.
// Rebuilding callbacks preserves the active gesture; removing the modifier or
// changing recognition options cancels it through the GUI controller.
type TransformGestureDecl struct {
	operations         TransformOperations
	minTouches         int
	begin, update, end func(gui.EventContext, TransformInfo)
	canceled           func(gui.GestureCancelReason)
}

// TransformGestureView is an alias for TransformGestureDecl.
//
// Deprecated: Use TransformGestureDecl instead.
type TransformGestureView = TransformGestureDecl

func TransformGesture() *TransformGestureDecl {
	return &TransformGestureDecl{operations: TransformAll, minTouches: 2}
}
func (v *TransformGestureDecl) Operations(value TransformOperations) *TransformGestureDecl {
	v.operations = value
	return v
}
func (v *TransformGestureDecl) MinTouches(value int) *TransformGestureDecl {
	v.minTouches = value
	return v
}
func (v *TransformGestureDecl) OnBegin(fn func(gui.EventContext, TransformInfo)) *TransformGestureDecl {
	v.begin = fn
	return v
}
func (v *TransformGestureDecl) OnUpdate(fn func(gui.EventContext, TransformInfo)) *TransformGestureDecl {
	v.update = fn
	return v
}
func (v *TransformGestureDecl) OnEnd(fn func(gui.EventContext, TransformInfo)) *TransformGestureDecl {
	v.end = fn
	return v
}
func (v *TransformGestureDecl) OnCanceled(fn func(gui.GestureCancelReason)) *TransformGestureDecl {
	v.canceled = fn
	return v
}
func (b *ViewBase[T]) TransformGesture(value *TransformGestureDecl) *T {
	b.transformGesture = value
	b.fields.Set(viewTransformGesture, true)
	return b.self()
}

type transformGestureBinding struct {
	controller *gui.TransformEventController
	callbacks  TransformGestureDecl
	handles    []signal.Handle
	generation uint64
}

func (b *transformGestureBinding) update(w gui.Widget, view *TransformGestureDecl) {
	if view == nil {
		b.clear(w)
		return
	}
	b.generation++
	generation := b.generation
	b.callbacks = *view
	if b.controller == nil {
		c := gui.NewTransformEventController()
		b.controller = c
		b.handles = []signal.Handle{
			c.ConnectBegin(func(ctx gui.EventContext, i TransformInfo) {
				if b.callbacks.begin != nil {
					b.callbacks.begin(ctx, i)
				}
			}),
			c.ConnectUpdate(func(ctx gui.EventContext, i TransformInfo) {
				if b.callbacks.update != nil {
					b.callbacks.update(ctx, i)
				}
			}),
			c.ConnectEnd(func(ctx gui.EventContext, i TransformInfo) {
				if b.callbacks.end != nil {
					b.callbacks.end(ctx, i)
				}
			}),
			c.ConnectCanceled(func(reason gui.GestureCancelReason) {
				if b.callbacks.canceled != nil {
					b.callbacks.canceled(reason)
				}
			}),
		}
		w.AddEventController(c)
	}
	if b.generation != generation || b.controller == nil {
		return
	}
	b.controller.SetOperations(view.operations)
	if b.generation != generation || b.controller == nil {
		return
	}
	b.controller.SetMinTouches(view.minTouches)
}
func (b *transformGestureBinding) clear(w gui.Widget) {
	b.generation++
	controller, handles := b.controller, b.handles
	b.controller, b.handles = nil, nil
	b.callbacks = TransformGestureDecl{}
	for _, h := range handles {
		h.Disconnect()
	}
	if controller != nil {
		w.RemoveEventController(controller)
	}
}
