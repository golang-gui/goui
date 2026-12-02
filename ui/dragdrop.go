package ui

import (
	"slices"

	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/gui"
)

type DragAction = gui.DragAction

const (
	DragCopy DragAction = gui.DragCopy
	DragMove DragAction = gui.DragMove
	DragLink DragAction = gui.DragLink
)

type DragFormat = gui.DragFormat

const (
	DragFormatText  DragFormat = gui.DragFormatText
	DragFormatFiles DragFormat = gui.DragFormatFiles
	DragFormatURLs  DragFormat = gui.DragFormatURLs
)

func MIMEFormat(mediaType string) DragFormat { return gui.MIMEFormat(mediaType) }
func LocalFormat(name string) DragFormat     { return gui.LocalFormat(name) }

type DragData = gui.DragData
type DragPrepare = gui.DragPrepare
type DragResult = gui.DragResult
type DragMotion = gui.DragMotion
type DropRequest = gui.DropRequest

// DragSourceDecl declares one optional drag source controller on a widget.
// Rebuilding the descriptor only updates its controller; it does not start a drag.
// For virtualized rows, declare the source on the stable list or tree and resolve
// the item in OnPrepare. Removing the source or its owning view cancels the
// session; removing or recycling the owner's children does not.
type DragSourceDecl struct {
	enabled bool
	actions DragAction
	data    *DragData
	prepare func(*DragPrepare)
	begin   func()
	end     func(DragResult)
}

// DragSourceView is an alias for DragSourceDecl.
//
// Deprecated: Use DragSourceDecl instead.
type DragSourceView = DragSourceDecl

func DragSource() *DragSourceDecl { return &DragSourceDecl{enabled: true, actions: DragCopy} }

// Data supplies the initial data for each Prepare. OnPrepare can add a preview,
// replace Data, or set it to nil to decline this drag. Data is frozen by GUI
// after Prepare; rebuilding the view affects only subsequent drags.
func (v *DragSourceDecl) Data(data *DragData) *DragSourceDecl { v.data = data; return v }

func (v *DragSourceDecl) Enabled(value bool) *DragSourceDecl              { v.enabled = value; return v }
func (v *DragSourceDecl) Actions(value DragAction) *DragSourceDecl        { v.actions = value; return v }
func (v *DragSourceDecl) OnPrepare(fn func(*DragPrepare)) *DragSourceDecl { v.prepare = fn; return v }
func (v *DragSourceDecl) OnBegin(fn func()) *DragSourceDecl               { v.begin = fn; return v }
func (v *DragSourceDecl) OnEnd(fn func(DragResult)) *DragSourceDecl       { v.end = fn; return v }

func (v DragSourceDecl) prepareRequest(request *DragPrepare) {
	request.Data = v.data
	if v.prepare != nil {
		v.prepare(request)
	}
}

func (b *ViewBase[T]) DragSource(source *DragSourceDecl) *T {
	b.dragSource = source
	b.fields.Set(viewDragSource, true)
	return b.self()
}

// DropTargetDecl declares one optional drop target. Formats are tried in order.
type DropTargetDecl struct {
	enabled bool
	actions DragAction
	formats []DragFormat
	enter   func(*DragMotion)
	motion  func(*DragMotion)
	leave   func()
	drop    func(*DropRequest)
	onError func(error)
}

// DropTargetView is an alias for DropTargetDecl.
//
// Deprecated: Use DropTargetDecl instead.
type DropTargetView = DropTargetDecl

func DropTarget(formats ...DragFormat) *DropTargetDecl {
	return &DropTargetDecl{enabled: true, actions: DragCopy, formats: slices.Clone(formats)}
}

func (v *DropTargetDecl) Enabled(value bool) *DropTargetDecl       { v.enabled = value; return v }
func (v *DropTargetDecl) Actions(value DragAction) *DropTargetDecl { v.actions = value; return v }
func (v *DropTargetDecl) Formats(formats ...DragFormat) *DropTargetDecl {
	v.formats = slices.Clone(formats)
	return v
}
func (v *DropTargetDecl) OnEnter(fn func(*DragMotion)) *DropTargetDecl  { v.enter = fn; return v }
func (v *DropTargetDecl) OnMotion(fn func(*DragMotion)) *DropTargetDecl { v.motion = fn; return v }
func (v *DropTargetDecl) OnLeave(fn func()) *DropTargetDecl             { v.leave = fn; return v }
func (v *DropTargetDecl) OnDrop(fn func(*DropRequest)) *DropTargetDecl  { v.drop = fn; return v }
func (v *DropTargetDecl) OnError(fn func(error)) *DropTargetDecl        { v.onError = fn; return v }

func (b *ViewBase[T]) DropTarget(target *DropTargetDecl) *T {
	b.dropTarget = target
	b.fields.Set(viewDropTarget, true)
	return b.self()
}

type dragSourceBinding struct {
	controller *gui.DragSource
	handles    []signal.Handle
	callbacks  DragSourceDecl
	generation uint64
}

func (b *dragSourceBinding) update(w gui.Widget, view *DragSourceDecl) {
	if view == nil {
		b.clear(w)
		return
	}
	b.generation++
	generation := b.generation
	if b.controller == nil {
		b.controller = gui.NewDragSource()
		b.callbacks = *view
		b.handles = []signal.Handle{
			b.controller.ConnectPrepare(func(e *gui.DragPrepare) {
				current := b.callbacks
				current.prepareRequest(e)
			}),
			b.controller.ConnectBegin(func() {
				if b.callbacks.begin != nil {
					b.callbacks.begin()
				}
			}),
			b.controller.ConnectEnd(func(e gui.DragResult) {
				if b.callbacks.end != nil {
					b.callbacks.end(e)
				}
			}),
		}
		b.controller.SetActions(view.actions)
		b.controller.SetEnabled(view.enabled)
		w.AddEventController(b.controller)
		return
	}
	b.callbacks = *view
	controller := b.controller
	controller.SetActions(view.actions)
	if b.generation == generation {
		controller.SetEnabled(view.enabled)
	}
}

func (b *dragSourceBinding) clear(w gui.Widget) {
	b.generation++
	controller, handles := b.controller, b.handles
	b.controller = nil
	b.handles = nil
	b.callbacks = DragSourceDecl{}
	if controller != nil {
		for _, handle := range handles {
			handle.Disconnect()
		}
		w.RemoveEventController(controller)
	}
}

type dropTargetBinding struct {
	controller *gui.DropTarget
	handles    []signal.Handle
	callbacks  DropTargetDecl
	generation uint64
}

func (b *dropTargetBinding) update(w gui.Widget, view *DropTargetDecl) {
	if view == nil {
		b.clear(w)
		return
	}
	b.generation++
	generation := b.generation
	if b.controller == nil {
		b.controller = gui.NewDropTarget()
		b.callbacks = *view
		b.handles = []signal.Handle{
			b.controller.ConnectEnter(func(e *gui.DragMotion) {
				if b.callbacks.enter != nil {
					b.callbacks.enter(e)
				}
			}),
			b.controller.ConnectMotion(func(e *gui.DragMotion) {
				if b.callbacks.motion != nil {
					b.callbacks.motion(e)
				}
			}),
			b.controller.ConnectLeave(func() {
				if b.callbacks.leave != nil {
					b.callbacks.leave()
				}
			}),
			b.controller.ConnectDrop(func(e *gui.DropRequest) {
				if b.callbacks.drop != nil {
					b.callbacks.drop(e)
				}
			}),
			b.controller.ConnectError(func(e error) {
				if b.callbacks.onError != nil {
					b.callbacks.onError(e)
				}
			}),
		}
		b.controller.SetFormats(view.formats...)
		b.controller.SetActions(view.actions)
		b.controller.SetEnabled(view.enabled)
		w.AddEventController(b.controller)
		return
	}
	b.callbacks = *view
	controller := b.controller
	controller.SetFormats(view.formats...)
	if b.generation != generation {
		return
	}
	controller.SetActions(view.actions)
	if b.generation == generation {
		controller.SetEnabled(view.enabled)
	}
}

func (b *dropTargetBinding) clear(w gui.Widget) {
	b.generation++
	controller, handles := b.controller, b.handles
	b.controller = nil
	b.handles = nil
	b.callbacks = DropTargetDecl{}
	if controller != nil {
		for _, handle := range handles {
			handle.Disconnect()
		}
		w.RemoveEventController(controller)
	}
}
