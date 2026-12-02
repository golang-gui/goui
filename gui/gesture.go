package gui

import (
	"slices"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/events"
)

// GestureController opts an EventController into pointer-sequence arbitration.
// It recognizes input in HandleEvent and joins the current press with JoinGesture.
type GestureController interface {
	EventController
	GestureAccepted(EventContext)
	GestureCanceled(GestureCancelReason)
}

type GestureCancelReason uint8

const (
	GestureRejected GestureCancelReason = iota
	GestureLost
	GestureInterrupted
	GestureDetached
	GestureHostClosed
)

// GestureParticipation belongs to one controller and one pointer press. Its
// methods are GUI-thread operations. A stale participation has no effect.
type GestureParticipation struct {
	sequence   *gestureSequence
	controller GestureController
	widget     Widget
	depth      int
	order      int
	state      gestureState
	delivered  uint64
}

// JoinGesture enrolls a controller only while its PointerDown is being
// dispatched. The same controller may join a sequence only once.
func JoinGesture(ctx EventContext) *GestureParticipation {
	c, ok := ctx.(*eventContext)
	if !ok || c.dispatcher == nil || c.controller == nil {
		return nil
	}
	g, ok := c.controller.(GestureController)
	if !ok || c.event == nil {
		return nil
	}
	e, ok := c.event.(events.PointerEvent)
	if !ok || e.EventType != events.PointerDown {
		return nil
	}
	s := c.sequence
	if s == nil {
		s = c.dispatcher.pointerSequence(e)
	}
	if s == nil || !s.active || s.button != e.Button || s.host != c.host {
		return nil
	}
	for _, p := range s.members {
		if p.controller == g {
			return p
		}
	}
	depth := -1
	order := len(s.members)
	if c.current != nil {
		depth = slices.Index(s.path, c.current)
		if depth < 0 {
			return nil
		}
		order = slices.Index(c.current.EventControllers(), c.controller)
		if order < 0 {
			return nil
		}
	}
	p := &GestureParticipation{sequence: s, controller: g, widget: c.current,
		depth: depth, order: order, delivered: s.serial}
	s.members = append(s.members, p)
	return p
}

// Claim requests ownership. Resolution occurs after all participants have
// processed the current native event, before DispatchEvent returns.
func (p *GestureParticipation) Claim() {
	if p != nil && p.state == gesturePending && p.sequence.active && p.sequence.delivering {
		p.state = gestureClaimed
	}
}

// Reject leaves the sequence. It also cancels an already accepted gesture.
func (p *GestureParticipation) Reject() {
	if p != nil && p.state != gestureEnded && p.sequence.active {
		p.sequence.cancelMember(p, GestureRejected)
	}
}

const gestureClickInterval = 500 * time.Millisecond
const gestureDefaultDistance float32 = 4
const gestureTouchDistance float32 = 8

type gestureState uint8

const (
	gesturePending gestureState = iota
	gestureClaimed
	gestureWon
	gestureEnded
)

type gestureSequence struct {
	dispatcher      *EventDispatcher
	host            EventTarget
	button          events.PointerButton
	buttonsObserved bool
	path            []Widget
	observers       []pointerObserver
	members         []*GestureParticipation
	winner          *GestureParticipation
	event           events.PointerEvent
	serial          uint64
	active          bool
	delivering      bool
}

func (s *gestureSequence) valid(p *GestureParticipation) bool {
	if !s.active || !s.current() || p.state == gestureEnded {
		return false
	}
	if p.widget == nil {
		return s.dispatcher.hostController == p.controller
	}
	if p.widget.base().destroyed || !IsEnabled(p.widget) || !modalInputAllowed(s.host, p.widget) || !visibleInTree(p.widget) ||
		!slices.Contains(p.widget.EventControllers(), EventController(p.controller)) {
		return false
	}
	root := s.dispatcher.treeRoot(s.host.Widget(), p.widget)
	return len(widgetPath(root, p.widget)) != 0 && (s.event.PointerType != events.PointerTypeTouch || s.pathValid(p.widget))
}

func (s *gestureSequence) cancelMember(p *GestureParticipation, reason GestureCancelReason) {
	if p.state == gestureEnded {
		return
	}
	p.state = gestureEnded
	if s.winner == p {
		s.winner = nil
		if s.event.PointerType == events.PointerTypeMouse {
			s.dispatcher.captureTarget = nil
		}
	}
	p.controller.GestureCanceled(reason)
}

func (s *gestureSequence) cancel(reason GestureCancelReason) {
	if s == nil || !s.active {
		return
	}
	s.forget()
	s.active = false
	for _, p := range slices.Clone(s.members) {
		s.cancelMember(p, reason)
	}
	s.cancelObservers(nil)
}

func (s *gestureSequence) revalidate() {
	if s == nil || !s.active {
		return
	}
	if s.event.PointerType == events.PointerTypeTouch && len(s.path) > 0 && s.winner == nil && !s.pathValid(pathTarget(s.path)) {
		s.cancel(GestureDetached)
		return
	}
	for _, p := range slices.Clone(s.members) {
		if p.state != gestureEnded && !s.valid(p) {
			won := s.winner == p
			s.cancelMember(p, GestureDetached)
			if won {
				s.cancel(GestureDetached)
				return
			}
		}
	}
	for _, p := range s.members {
		if p.state != gestureEnded {
			return
		}
	}
	if s.event.PointerType == events.PointerTypeMouse {
		s.cancel(GestureRejected)
	}
}

func (s *gestureSequence) resolve() {
	if !s.active || s.winner != nil {
		return
	}
	var winner *GestureParticipation
	for _, p := range s.members {
		if p.state != gestureClaimed {
			continue
		}
		if !s.valid(p) {
			s.cancelMember(p, GestureDetached)
			continue
		}
		if winner == nil || p.depth > winner.depth || p.depth == winner.depth && p.order < winner.order {
			winner = p
		}
	}
	if winner == nil {
		return
	}
	winner.state = gestureWon
	s.winner = winner
	for _, p := range slices.Clone(s.members) {
		if p != winner && p.state != gestureEnded {
			s.cancelMember(p, GestureLost)
		}
	}
	if !s.valid(winner) {
		s.cancelMember(winner, GestureDetached)
		return
	}
	ctx := &eventContext{event: s.event, current: winner.widget, host: s.host, dispatcher: s.dispatcher, sequence: s, controller: winner.controller}
	winner.controller.GestureAccepted(ctx)
	if s.active && s.current() && s.winner == winner && !s.valid(winner) {
		s.cancelMember(winner, GestureDetached)
	}
	if s.active && s.winner == winner {
		if s.event.PointerType == events.PointerTypeMouse {
			s.dispatcher.captureTarget = winner.widget
		}
	}
}

// takeOver finishes GUI routing before a synchronous native move or drag.
func (s *gestureSequence) takeOver() {
	if s == nil || !s.active || s.event.PointerType != events.PointerTypeMouse {
		return
	}
	s.active = false
	if s.current() {
		s.dispatcher.gesture = nil
		if s.event.PointerType == events.PointerTypeMouse {
			s.dispatcher.captureTarget = nil
		}
		s.dispatcher.suppressUp = s.button
	}
	for _, p := range s.members {
		p.state = gestureEnded
	}
}

func (d *EventDispatcher) finishGesture(s *gestureSequence, e events.PointerEvent) {
	if s == nil || !s.current() || !s.active {
		return
	}
	s.delivering = false
	for _, p := range slices.Clone(s.members) {
		if p.state == gestureEnded || !s.valid(p) {
			s.cancelMember(p, GestureDetached)
		}
	}
	if !s.current() || !s.active {
		return
	}
	s.resolve()
	if e.PointerType == events.PointerTypeMouse && e.EventType == events.PointerDown && len(s.members) == 0 {
		s.active = false
		d.gesture = nil
		return
	}
	if e.EventType == events.PointerUp && e.Button == s.button {
		s.forget()
		s.active = false
		for _, p := range s.members {
			if p.state != gestureEnded {
				p.state = gestureEnded
				if p != s.winner {
					p.controller.GestureCanceled(GestureRejected)
				}
			}
		}
	}
}

func (d *EventDispatcher) deliverGestureRemainder(s *gestureSequence) {
	if s == nil || !s.current() || !s.active {
		return
	}
	for _, p := range slices.Clone(s.members) {
		if p.state == gestureEnded || p.delivered == s.serial {
			continue
		}
		if !s.valid(p) {
			s.cancelMember(p, GestureDetached)
			continue
		}
		p.delivered = s.serial
		ctx := &eventContext{event: s.event, current: p.widget, host: s.host, dispatcher: d, controller: p.controller, sequence: s}
		p.controller.HandleEvent(ctx)
		if !s.current() || !s.active {
			return
		}
	}
}

func pointerButtonMask(button events.PointerButton) events.PointerButtons {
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
	}
	return 0
}

func gestureMoved(a, b geometry.Point, threshold float32) bool {
	dx, dy := a.X-b.X, a.Y-b.Y
	return dx*dx+dy*dy > threshold*threshold
}

// pointerSequence keeps mouse hover/capture independent of touch routes.
func (d *EventDispatcher) pointerSequence(e events.PointerEvent) *gestureSequence {
	if e.PointerType == events.PointerTypeTouch {
		return d.touches[e.ID]
	}
	return d.gesture
}
func (s *gestureSequence) current() bool { return s.dispatcher.pointerSequence(s.event) == s }
func (s *gestureSequence) forget() {
	if !s.current() {
		return
	}
	if s.event.PointerType == events.PointerTypeTouch {
		delete(s.dispatcher.touches, s.event.ID)
	} else {
		s.dispatcher.gesture = nil
		s.dispatcher.captureTarget = nil
	}
}
func (d *EventDispatcher) sequences() []*gestureSequence {
	all := make([]*gestureSequence, 0, len(d.touches)+1)
	if d.gesture != nil {
		all = append(all, d.gesture)
	}
	for _, s := range d.touches {
		all = append(all, s)
	}
	return all
}
func (s *gestureSequence) pathValid(widget Widget) bool {
	if widget == nil || widget.base().destroyed || !IsEnabled(widget) || !visibleInTree(widget) || !modalInputAllowed(s.host, widget) {
		return false
	}
	at := slices.Index(s.path, widget)
	if at < 0 {
		return false
	}
	root := s.dispatcher.treeRoot(s.host.Widget(), widget)
	return slices.Equal(widgetPath(root, widget), s.path[:at+1])
}

type pointerObserver struct {
	widget     Widget
	controller EventController
}

// Gesture controllers are admitted per contact before they can mutate state.
// Raw controllers keep normal propagation and may observe several contacts.
func (d *EventDispatcher) admit(ctx *eventContext, controller EventController) bool {
	e, ok := ctx.event.(events.PointerEvent)
	if !ok {
		return true
	}
	if g, ok := controller.(GestureController); ok {
		for _, s := range d.sequences() {
			for _, p := range s.members {
				if p.controller == g && p.state != gestureEnded && s != ctx.sequence {
					return false
				}
			}
		}
		if e.PointerType == events.PointerTypeTouch && e.EventType != events.PointerDown {
			for _, p := range ctx.sequence.members {
				if p.controller == g {
					return p.state != gestureEnded
				}
			}
			return false
		}
	} else if e.PointerType == events.PointerTypeTouch {
		observer := pointerObserver{ctx.current, controller}
		if e.EventType == events.PointerDown && !slices.Contains(ctx.sequence.observers, observer) {
			ctx.sequence.observers = append(ctx.sequence.observers, observer)
		}
		if e.EventType == events.PointerUp {
			if at := slices.Index(ctx.sequence.observers, observer); at >= 0 {
				ctx.sequence.observers = slices.Delete(ctx.sequence.observers, at, at+1)
			}
		}
	}
	return true
}

// Cancellation is a terminal logical route event, never an invented release.
// Forget observers before callbacks so reentry cannot cancel a new route.
func (s *gestureSequence) cancelObservers(subtree Widget) {
	var canceled []pointerObserver
	kept := s.observers[:0]
	for _, o := range s.observers {
		if subtree == nil || o.widget.base().isDescendant(o.widget, subtree) {
			canceled = append(canceled, o)
		} else {
			kept = append(kept, o)
		}
	}
	s.observers = kept
	e := s.event
	e.EventType = events.PointerCancel
	for _, o := range canceled {
		if !s.observerAlive(o) {
			continue
		}
		o.controller.HandleEvent(&eventContext{event: e, current: o.widget, host: s.host})
	}
}
func cancelGestureSubtree(root Root, widget Widget) {
	host, ok := root.(interface{ rootState() *rootBase })
	if !ok || widget == nil {
		return
	}
	for _, s := range host.rootState().dispatcher.sequences() {
		branch := widget
		target := pathTarget(s.path)
		if s.event.PointerType == events.PointerTypeTouch && s.winner != nil && s.winner.widget != nil && target != nil && target.base().isDescendant(target, widget) && !s.winner.widget.base().isDescendant(s.winner.widget, widget) {
			// A recycled shell may mount again under the same parent. Permanently
			// prune the old descendant route before callbacks, rather than recognizing
			// that shell as the original target when its address reappears.
			at := slices.Index(s.path, s.winner.widget)
			if at >= 0 && at+1 < len(s.path) {
				branch = s.path[at+1]
				s.path = slices.Clone(s.path[:at+1])
			}
		}
		s.cancelObservers(branch)
		if !s.active {
			continue
		}
		target = pathTarget(s.path)
		if s.event.PointerType == events.PointerTypeTouch && s.winner == nil && target != nil && target.base().isDescendant(target, widget) {
			s.cancel(GestureDetached)
			continue
		}
		for _, p := range slices.Clone(s.members) {
			if p.state != gestureEnded && p.widget != nil && p.widget.base().isDescendant(p.widget, widget) {
				won := s.winner == p
				s.cancelMember(p, GestureDetached)
				if won {
					s.cancel(GestureDetached)
					break
				}
			}
		}
		s.revalidate()
	}
}
func cancelGestureController(root Root, controller EventController) {
	host, ok := root.(interface{ rootState() *rootBase })
	if !ok {
		return
	}
	for _, s := range host.rootState().dispatcher.sequences() {
		for _, p := range slices.Clone(s.members) {
			if p.state != gestureEnded && EventController(p.controller) == controller {
				won := s.winner == p
				s.cancelMember(p, GestureDetached)
				if won {
					s.cancel(GestureDetached)
					break
				}
			}
		}
		// Removing a raw observer also ends its route before the controller is reset.
		var rest, canceled []pointerObserver
		for _, o := range s.observers {
			if o.controller == controller {
				canceled = append(canceled, o)
			} else {
				rest = append(rest, o)
			}
		}
		s.observers = rest
		for _, o := range canceled {
			if s.observerAlive(o) {
				e := s.event
				e.EventType = events.PointerCancel
				controller.HandleEvent(&eventContext{event: e, current: o.widget, host: s.host})
			}
		}

		s.revalidate()
	}
}

// Terminal cleanup reaches every surviving raw observer of Down, even if an
// intervening handler stopped this Up's ordinary propagation.
func (d *EventDispatcher) deliverTouchReleases(s *gestureSequence) {
	if s == nil || !s.active || !s.current() || s.event.PointerType != events.PointerTypeTouch || s.event.EventType != events.PointerUp {
		return
	}
	all := s.observers
	s.observers = nil
	for _, o := range all {
		if !s.active || !s.current() {
			return
		}
		if s.observerAlive(o) {
			o.controller.HandleEvent(&eventContext{event: s.event, current: o.widget, host: s.host})
		}
	}
}

func (s *gestureSequence) observerAlive(o pointerObserver) bool {
	if o.widget == nil || o.widget.base().destroyed || !slices.Contains(o.widget.EventControllers(), o.controller) {
		return false
	}
	if root, ok := s.host.(Root); ok && o.widget.Root() != root {
		return false
	}
	return true
}
