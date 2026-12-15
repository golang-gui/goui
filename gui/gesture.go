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

// MultiGestureController explicitly allows one controller to join multiple direct
// touch sequences. Mouse and native indirect gestures remain separate sessions.
type MultiGestureController interface {
	GestureController
	MultiTouch() bool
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
	joint      *gestureClaim
	delivered  uint64
	deadline   *timerRun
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
	var s *gestureSequence
	switch e := c.event.(type) {
	case events.PointerEvent:
		if e.EventType != events.PointerDown {
			return nil
		}
		s = c.sequence
		if s == nil {
			s = c.dispatcher.pointerSequence(e)
		}
	case events.NativeGestureEvent:
		if e.Phase != events.GestureBegin {
			return nil
		}
		s = c.sequence
	default:
		return nil
	}
	if s == nil || !s.active || s.host != c.host {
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

// claimAfter competes for a stationary touch on the GUI thread. resolve builds
// a fresh context from the live sequence, never retaining a borrowed context.
func (p *GestureParticipation) claimAfter(delay time.Duration) {
	s := p.sequence
	if s.pressScheduler == nil || s.event.PointerType != events.PointerTypeTouch || p.state != gesturePending || p.deadline != nil {
		return
	}
	run, err := s.pressScheduler.schedule(nil, delay, true, func() {
		p.deadline = nil
		if p.state != gesturePending || !s.valid(p) || s.winner != nil {
			return
		}
		// A nested event loop may run timers in the middle of a sample. Leave
		// resolution to the normal dispatch boundary in that case.
		if s.event.EventType != events.PointerDown && s.event.EventType != events.PointerMove {
			return
		}
		p.state = gestureClaimed
		if !s.delivering && s.dispatcher.frame == nil {
			s.resolve()
		}
	})
	if err == nil {
		p.deadline = run
	}
}

func (p *GestureParticipation) stopDeadline() {
	if p.deadline != nil {
		p.sequence.pressScheduler.cancel(p.deadline)
		p.deadline = nil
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
const gesturePressDelay = 100 * time.Millisecond

// pressFeedback is internal visual feedback, independent of gesture ownership
// and immediate input notifications. Embedding ClickEventController preserves
// it without adding a requirement to third-party GestureControllers.
type pressFeedback interface {
	pressFeedbackPending(*GestureParticipation) bool
	showPressFeedback(*GestureParticipation)
}

type gestureState uint8

const (
	gesturePending gestureState = iota
	gestureClaimed
	gestureWon
	gestureEnded
)

type gestureSequence struct {
	native          *events.NativeGestureEvent
	dispatcher      *EventDispatcher
	host            EventTarget
	button          events.PointerButton
	buttonsObserved bool
	path            []Widget // full structural ancestry, before modal propagation filtering
	observers       []pointerObserver
	members         []*GestureParticipation
	winner          *GestureParticipation
	event           events.PointerEvent
	serial          uint64
	active          bool
	delivering      bool
	pressScheduler  *timerScheduler
	pressDeadline   time.Time
	pressTimer      *timerRun
}

func (s *gestureSequence) initPressFeedback() {
	if host, ok := s.host.(interface{ rootState() *rootBase }); ok {
		if app := host.rootState().app; app != nil && app.timers != nil {
			s.pressScheduler = app.timers
			s.pressDeadline = app.timers.now().Add(gesturePressDelay)
		}
	}
}

func (s *gestureSequence) stopPressTimer() {
	if run := s.pressTimer; run != nil {
		s.pressTimer = nil
		s.pressScheduler.cancel(run)
	}
}

func (s *gestureSequence) pendingPress(p *GestureParticipation) bool {
	feedback, ok := p.controller.(pressFeedback)
	return ok && p.state != gestureEnded && (s.winner == nil || s.winner == p) && feedback.pressFeedbackPending(p)
}

func (s *gestureSequence) stopIdlePressTimer() {
	for _, p := range s.members {
		if s.pendingPress(p) {
			return
		}
	}
	s.stopPressTimer()
}

func (s *gestureSequence) updatePressFeedback() {
	if s.native != nil || s.event.PointerType != events.PointerTypeTouch || !s.active || !s.current() || s.dispatcher.dispatchDepth != 0 {
		return
	}
	candidates, pending := 0, false
	for _, p := range s.members {
		if s.valid(p) {
			candidates++
			pending = pending || s.pendingPress(p)
		}
	}
	if !pending {
		s.stopPressTimer()
		return
	}
	if candidates > 1 && s.winner == nil && s.pressScheduler != nil {
		if delay := s.pressDeadline.Sub(s.pressScheduler.now()); delay > 0 {
			if s.pressTimer != nil {
				return
			}
			run, err := s.pressScheduler.schedule(nil, delay, true, func() {
				s.pressTimer = nil
				s.updatePressFeedback()
			})
			if err == nil {
				s.pressTimer = run
				return
			}
			// Feedback is best effort; unavailable scheduling must not drop input.
		}
	}
	s.stopPressTimer()
	for _, p := range slices.Clone(s.members) {
		// A visual-state callback can cancel, detach or synchronously dispatch.
		if s.valid(p) && s.pendingPress(p) {
			p.controller.(pressFeedback).showPressFeedback(p)
		}
	}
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
	return len(widgetPath(root, p.widget)) != 0 && (s.mouse() || s.pathValid(p.widget))
}

func (s *gestureSequence) cancelMember(p *GestureParticipation, reason GestureCancelReason) {
	if p.state == gestureEnded {
		return
	}
	p.stopDeadline()
	p.state = gestureEnded
	if s.winner == p {
		s.winner = nil
		if s.mouse() {
			s.dispatcher.captureTarget = nil
		}
	}
	s.stopIdlePressTimer()
	p.controller.GestureCanceled(reason)
	s.updatePressFeedback()
}

func (s *gestureSequence) cancel(reason GestureCancelReason) {
	if s == nil || !s.active {
		return
	}
	s.forget()
	s.active = false
	s.stopPressTimer()
	for _, p := range slices.Clone(s.members) {
		s.cancelMember(p, reason)
	}
	s.cancelObservers(nil)
}

func (s *gestureSequence) revalidate() {
	if s == nil || !s.active {
		return
	}
	if !s.mouse() && len(s.path) > 0 && s.winner == nil && !s.pathValid(pathTarget(s.path)) {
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
	if s.mouse() {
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
	if winner.joint != nil {
		winner.joint.resolve()
		return
	}
	winner.stopDeadline()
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
	ctx := &eventContext{event: s.input(), current: winner.widget, host: s.host, dispatcher: s.dispatcher, sequence: s, controller: winner.controller}
	winner.controller.GestureAccepted(ctx)
	if s.active && s.current() && s.winner == winner && !s.valid(winner) {
		s.cancelMember(winner, GestureDetached)
	}
	if s.active && s.winner == winner {
		if s.mouse() {
			s.dispatcher.captureTarget = winner.widget
		}
	}
}

// takeOver finishes GUI routing before a synchronous native move or drag.
func (s *gestureSequence) takeOver() {
	if s == nil || !s.active || !s.mouse() {
		return
	}
	s.active = false
	if s.current() {
		s.dispatcher.gesture = nil
		if s.mouse() {
			s.dispatcher.captureTarget = nil
		}
		s.dispatcher.suppressUp = s.button
	}
	for _, p := range s.members {
		p.stopDeadline()
		p.state = gestureEnded
	}
}

func (d *EventDispatcher) finishGesture(s *gestureSequence, e events.PointerEvent) {
	if d.frame != nil {
		d.frame.finishes = append(d.frame.finishes, frameFinish{s, e, sSerial(s)})
		return
	}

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
		s.stopPressTimer()
		s.forget()
		s.active = false
		for _, p := range s.members {
			if p.state != gestureEnded {
				p.stopDeadline()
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
		ctx := &eventContext{event: s.input(), current: p.widget, host: s.host, dispatcher: d, controller: p.controller, sequence: s}
		d.observeFrame(ctx, p.controller)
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
func (s *gestureSequence) mouse() bool {
	return s.native == nil && s.event.PointerType == events.PointerTypeMouse
}
func (s *gestureSequence) input() events.Event {
	if s.native != nil {
		return *s.native
	}
	return s.event
}
func (s *gestureSequence) current() bool {
	if s.native != nil {
		return s.dispatcher.nativeGestures[s.native.ID] == s
	}
	return s.dispatcher.pointerSequence(s.event) == s
}
func (s *gestureSequence) forget() {
	if !s.current() {
		return
	}
	if s.native != nil {
		delete(s.dispatcher.nativeGestures, s.native.ID)
	} else if s.event.PointerType == events.PointerTypeTouch {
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
	for _, s := range d.nativeGestures {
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
	e, pointer := ctx.event.(events.PointerEvent)
	native, indirect := ctx.event.(events.NativeGestureEvent)
	if !pointer && !indirect {
		return true
	}
	if g, ok := controller.(GestureController); ok {
		for _, s := range d.sequences() {
			for _, p := range s.members {
				if p.controller == g && p.state != gestureEnded && s != ctx.sequence {
					if multi, ok := g.(MultiGestureController); ok && multi.MultiTouch() && pointer && e.PointerType == events.PointerTypeTouch && s.native == nil && s.event.PointerType == events.PointerTypeTouch {
						continue
					}
					return false
				}
			}
		}
		if pointer && e.PointerType == events.PointerTypeTouch && e.EventType != events.PointerDown || indirect && native.Phase != events.GestureBegin {
			for _, p := range ctx.sequence.members {
				if p.controller == g {
					if p.state != gestureEnded {
						d.observeFrame(ctx, controller)
					}
					return p.state != gestureEnded
				}
			}
			return false
		}
	} else if pointer && e.PointerType == events.PointerTypeTouch {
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
	d.observeFrame(ctx, controller)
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
	if s := host.rootState().dispatcher.wheel; s != nil && s.target != nil && s.target.base().isDescendant(s.target, widget) {
		s.cancel()
	}
	for _, s := range host.rootState().dispatcher.sequences() {
		branch := widget
		target := pathTarget(s.path)
		if !s.mouse() && s.winner != nil && s.winner.widget != nil && target != nil && target.base().isDescendant(target, widget) && !s.winner.widget.base().isDescendant(s.winner.widget, widget) {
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
		if !s.mouse() && s.winner == nil && target != nil && target.base().isDescendant(target, widget) {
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
	if s := host.rootState().dispatcher.wheel; s != nil && s.controller == controller {
		s.cancel()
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
			o.controller.HandleEvent(&eventContext{event: s.input(), current: o.widget, host: s.host})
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

// ClaimTogether requests all-or-nothing ownership of direct contacts belonging
// to this controller and host. Requests are resolved synchronously after input
// propagation, including all changes in the current native sample.
func (p *GestureParticipation) ClaimTogether(others ...*GestureParticipation) {
	if p == nil {
		return
	}
	all := append([]*GestureParticipation{p}, others...)
	claim := &gestureClaim{}
	delivering := false
	for _, member := range all {
		if member == nil || !member.sequence.valid(member) || member.controller != p.controller || member.sequence.host != p.sequence.host || member.sequence.native != nil || member.sequence.event.PointerType != events.PointerTypeTouch {
			return
		}
		if member.sequence.winner != nil && member.sequence.winner != member {
			return
		}
		if member.sequence.delivering {
			delivering = true
		}
		if !slices.Contains(claim.members, member) {
			claim.members = append(claim.members, member)
		}
	}
	if !delivering {
		return
	}
	for _, member := range claim.members {
		member.joint = claim
		if member.state == gesturePending {
			member.state = gestureClaimed
		}
	}
}

type gestureClaim struct {
	members   []*GestureParticipation
	resolving bool
}

func (g *gestureClaim) resolve() {
	if g.resolving {
		return
	}
	g.resolving = true
	defer func() { g.resolving = false }()
	for _, p := range g.members {
		if !p.sequence.valid(p) || p.state != gestureWon && p.state != gestureClaimed {
			return
		}
		if p.sequence.winner != nil && p.sequence.winner != p {
			return
		}
		for _, other := range p.sequence.members {
			if other != p && other.state == gestureClaimed && p.sequence.valid(other) && (other.depth > p.depth || other.depth == p.depth && other.order < p.order) {
				return
			}
		}
	}
	fresh := false
	for _, p := range g.members {
		if p.state != gestureWon {
			fresh = true
		}
		p.state = gestureWon
		p.sequence.winner = p
	}
	for _, p := range g.members {
		for _, other := range slices.Clone(p.sequence.members) {
			if other != p && other.state != gestureEnded {
				p.sequence.cancelMember(other, GestureLost)
			}
		}
	}
	for _, p := range g.members {
		if !p.sequence.valid(p) || p.sequence.winner != p {
			return
		}
	}
	if fresh {
		p := g.members[0]
		p.controller.GestureAccepted(&eventContext{event: p.sequence.input(), current: p.widget, host: p.sequence.host, dispatcher: p.sequence.dispatcher, sequence: p.sequence, controller: p.controller})
	}
}

// A frame is one native sample, not an input queue or paint-time coalescer.
type frameFinish struct {
	sequence *gestureSequence
	event    events.PointerEvent
	serial   uint64
}

// PointerFrameController receives one synchronous notification after all
// observed changes in a native sample, before gesture arbitration. It permits
// combined recognition without retaining a borrowed EventContext across events.
type PointerFrameController interface {
	EventController
	PointerFrameFinished(EventContext)
}
type pointerFrameCallback struct {
	controller PointerFrameController
	context    eventContext
	serial     uint64
}
type pointerFrame struct {
	finishes  []frameFinish
	callbacks []pointerFrameCallback
}

func (d *EventDispatcher) observeFrame(ctx *eventContext, controller EventController) {
	if d.frame == nil {
		return
	}
	if _, ok := ctx.event.(events.PointerEvent); !ok {
		return
	}
	c, ok := controller.(PointerFrameController)
	if !ok {
		return
	}
	for i, entry := range d.frame.callbacks {
		if entry.controller == c {
			d.frame.callbacks[i].context = *ctx
			d.frame.callbacks[i].serial = sSerial(ctx.sequence)
			return
		}
	}
	d.frame.callbacks = append(d.frame.callbacks, pointerFrameCallback{c, *ctx, sSerial(ctx.sequence)})
}

func sSerial(s *gestureSequence) uint64 {
	if s == nil {
		return 0
	}
	return s.serial
}
func (d *EventDispatcher) dispatchFrame(frame events.PointerFrameEvent, deliver func(events.Event) error) error {
	return d.withPointerFrame(func() error {
		for _, e := range frame.Points {
			if err := deliver(e); err != nil {
				return err
			}
		}
		return nil
	})
}

func (d *EventDispatcher) withPointerFrame(deliver func() error) error {
	parent := d.frame
	f := &pointerFrame{}
	d.frame = f
	defer func() {
		// External callbacks may synchronously dispatch independent input. They must
		// not append work to the native sample whose callbacks are now being drained.
		d.frame = nil
		defer func() { d.frame = parent }()
		for _, entry := range f.callbacks {
			ctx := entry.context
			if ctx.current == nil || ctx.current.base().destroyed || !slices.Contains(ctx.current.EventControllers(), EventController(entry.controller)) {
				continue
			}
			if ctx.sequence != nil && (!ctx.sequence.active || !ctx.sequence.current() || ctx.sequence.serial != entry.serial) {
				continue
			}
			if gesture, ok := entry.controller.(GestureController); ok && ctx.sequence != nil {
				valid := false
				for _, p := range ctx.sequence.members {
					if p.controller == gesture && ctx.sequence.valid(p) {
						valid = true
						break
					}
				}
				if !valid {
					continue
				}
			}
			widget, root, revision := ctx.current, ctx.current.Root(), ctx.current.base().enabledRevision
			ctx.alive = func() bool {
				return !widget.base().destroyed && widget.Root() == root && widget.base().enabledRevision == revision && IsEnabled(widget) && visibleInTree(widget) && (ctx.sequence == nil || ctx.sequence.active && ctx.sequence.current() && ctx.sequence.serial == entry.serial && (ctx.sequence.mouse() || ctx.sequence.pathValid(widget)))
			}
			entry.controller.PointerFrameFinished(&ctx)
		}
		for _, finish := range f.finishes {
			if finish.sequence == nil || finish.sequence.serial == finish.serial {
				d.finishGesture(finish.sequence, finish.event)
			}
		}
	}()
	return deliver()
}
