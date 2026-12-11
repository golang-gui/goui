package gui

import (
	"slices"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/events"
)

type overlayContact struct {
	kind events.PointerType
	id   events.PointerID
}
type overlayStream struct {
	target  *popoverTarget
	blocked bool
}
type overlayInputState struct {
	contacts      map[overlayContact]overlayStream
	hover         *popoverTarget
	gesture       overlayStream
	gestureActive bool
	frame         []*popover
	drag          *popoverTarget
}

func (w *surfaceBase) overlayAllowed(p *popover) bool {
	if p == nil || !p.visible || p.destroyed || p.presentation == nil || p.presentation.drawingHost() != &w.rootBase || !modalWidgetAllowed(p.anchor) {
		return false
	}
	if w.modalTarget == nil {
		return true
	}
	for ancestor := p; ancestor != nil; {
		if ancestor == w.modalTarget {
			return true
		}
		if ancestor.anchor == nil {
			break
		}
		ancestor, _ = ancestor.anchor.Root().(*popover)
	}
	return false
}

func (w *surfaceBase) overlayAt(point geometry.Point) *popoverTarget {
	list := w.overlays
	if w.overlayInput.frame != nil {
		list = w.overlayInput.frame
	}
	for i := len(list) - 1; i >= 0; i-- {
		p := list[i]
		if w.overlayAllowed(p) && containsPoint(geometry.Rectangle{Pos: p.requestedPosition, Size: geometry.Size{Width: p.width, Height: p.height}}, point) {
			return p.target
		}
	}
	return nil
}

func (w *surfaceBase) dispatchOverlayFrame(frame events.PointerFrameEvent) error {
	previous := w.overlayInput.frame
	list := append([]*popover{}, w.overlays...)
	w.overlayInput.frame = list
	defer func() { w.overlayInput.frame = previous }()
	shown, modal := w.popoversShown, w.modalTarget
	deliver := func() error {
		for _, point := range frame.Points {
			if point.EventType == events.PointerDown && (w.popoversShown != shown || w.modalTarget != modal) {
				if w.overlayInput.contacts == nil {
					w.overlayInput.contacts = make(map[overlayContact]overlayStream)
				}
				w.overlayInput.contacts[overlayContact{point.PointerType, point.ID}] = overlayStream{blocked: true}
				continue
			}
			if err := w.DispatchEvent(point); err != nil {
				return err
			}
		}
		return nil
	}

	for _, p := range list {
		next, root := deliver, p
		deliver = func() error { return root.dispatcher.withPointerFrame(next) }
	}
	return w.dispatcher.withPointerFrame(deliver)
}

func (w *surfaceBase) blockOverlayStreams() {
	for key, stream := range w.overlayInput.contacts {
		if stream.target == nil || !w.overlayAllowed(stream.target.host) {
			stream.blocked = true
			w.overlayInput.contacts[key] = stream
		}
	}
}

func (w *surfaceBase) routeOverlayInput(event events.Event) (bool, error) {
	switch e := event.(type) {
	case events.PointerEvent:
		key := overlayContact{e.PointerType, e.ID}
		stream, active := w.overlayInput.contacts[key]
		if e.EventType == events.PointerDown && (!active || e.Buttons == 0 || e.PointerType == events.PointerTypeTouch) {
			stream = overlayStream{target: w.overlayAt(e.Position)}
			stream.blocked = stream.target == nil && w.modalTarget != nil
			if w.overlayInput.contacts == nil {
				w.overlayInput.contacts = make(map[overlayContact]overlayStream)
			}
			w.overlayInput.contacts[key] = stream
			active = true
		}
		if e.EventType == events.PointerUp && e.Buttons == 0 || e.EventType == events.PointerCancel {
			delete(w.overlayInput.contacts, key)
		}
		if active {
			if stream.blocked {
				// The initial outside Down still asks the modal target to dismiss.
				return e.EventType != events.PointerDown, nil
			}
			if stream.target == nil {
				return false, nil
			}
			if !stream.target.Visible() || !w.overlayAllowed(stream.target.host) {
				return true, nil
			}
			e.Position = stream.target.host.fromOwner(e.Position)
			return true, stream.target.DispatchEvent(e)
		}
		if e.PointerType != events.PointerTypeMouse {
			return false, nil
		}
		target := w.overlayAt(e.Position)
		if e.EventType == events.PointerLeave {
			target = nil
		}
		old := w.overlayInput.hover
		if target != old {
			w.overlayInput.hover = target
			shown := w.popoversShown
			if old != nil && old.Visible() {
				local := e
				local.Position = old.host.fromOwner(e.Position)
				old.host.dispatcher.clearHover(local)
			}
			if target != nil {
				w.dispatcher.clearHover(e)
			}
			if w.destroyed || w.popoversShown != shown || target != nil && !target.Visible() {
				return true, nil
			}
		}
		if target != nil {
			e.Position = target.host.fromOwner(e.Position)
			return true, target.DispatchEvent(e)
		}
	case events.WheelEvent:
		if target := w.overlayAt(e.Position); target != nil {
			e.Position = target.host.fromOwner(e.Position)
			return true, target.DispatchEvent(e)
		}
	case events.NativeGestureEvent:
		if e.Phase == events.GestureBegin || !w.overlayInput.gestureActive {
			w.overlayInput.gesture = overlayStream{target: w.overlayAt(e.Position)}
			w.overlayInput.gesture.blocked = w.overlayInput.gesture.target == nil && w.modalTarget != nil
			w.overlayInput.gestureActive = true
		}
		stream := w.overlayInput.gesture
		if e.Phase == events.GestureEnd || e.Phase == events.GestureCancel {
			w.overlayInput.gestureActive = false
		}
		if stream.blocked {
			return true, nil
		}
		if stream.target != nil {
			if !stream.target.Visible() || !w.overlayAllowed(stream.target.host) {
				return true, nil
			}
			e.Position = stream.target.host.fromOwner(e.Position)
			return true, stream.target.DispatchEvent(e)
		}
	}
	return false, nil
}

func (w *surfaceBase) routeOverlayDrag(event events.Event) bool {
	switch e := event.(type) {
	case events.DragOfferEvent:
		target := w.overlayAt(e.Position)
		if e.EventType == events.DragLeave {
			target = nil
		}
		old := w.overlayInput.drag
		if target != old {
			w.overlayInput.drag = target
			if old != nil && old.Visible() {
				old.host.leaveDragTarget()
			} else {
				w.leaveDragTarget()
			}
		}
		if target != nil && target.Visible() {
			e.Position = target.host.fromOwner(e.Position)
			_ = target.DispatchEvent(e)
			return true
		}
	case events.DragDataEvent:
		for _, p := range slices.Clone(w.overlays) {
			if state := p.dragTarget; state.reading && state.offer != nil && state.offer.ID() == e.OfferID {
				p.dispatchDragData(p, e)
				return true
			}
		}
	}
	return false
}

// A modeless descendant can receive forwarded keys within an active modal
// ancestor. Unrelated presentations remain outside that input context.
func popoverModalContext(p *popover, target ModalTarget) bool {
	if target == nil {
		return true
	}
	for current := p; current != nil; {
		if current == target {
			return true
		}
		if current.anchor == nil {
			break
		}
		current, _ = current.anchor.Root().(*popover)
	}
	return false
}

func (w *surfaceBase) allowsForwardedPopoverKey(p *popover) bool {
	source := w.keyOrigin
	return source != nil && source.Visible() && source == w.modalTarget &&
		source.focusedWidget != nil && source.focusedWidget == p.anchor && popoverModalContext(p, source)
}
