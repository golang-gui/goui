package gui

import (
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/events"
)

// PointerType and PointerID preserve platform input identity in GUI callbacks.
type PointerType = events.PointerType
type PointerID = events.PointerID

const (
	PointerTypeMouse = events.PointerTypeMouse
	PointerTypeTouch = events.PointerTypeTouch
)

// ClickInfo describes one phase of a pointer press. Position is widget-local DIP.
// Count is assigned on press and retained on release and successful click;
// Position, Buttons and Modifiers describe the phase being reported.
type ClickInfo struct {
	// Timestamp preserves PointerEvent.Timestamp; zero means unknown.
	Timestamp   time.Duration
	PointerType PointerType
	ID          PointerID
	Position    geometry.Point
	Button      events.PointerButton
	Buttons     events.PointerButtons
	Modifiers   events.Modifiers
	Count       int
}

// DragInfo describes a pointer drag in widget-local DIP. Begin reports the
// original press information; Update and End report the current input.
// Button identifies the driving mouse button, including during motion; it is
// None for direct touch, whose identity is carried by PointerType and ID.
type DragInfo struct {
	// Timestamp preserves the reported phase; Begin retains the press timestamp.
	Timestamp   time.Duration
	PointerType PointerType
	ID          PointerID
	Position    geometry.Point
	Button      events.PointerButton
	Buttons     events.PointerButtons
	Modifiers   events.Modifiers
}

// WheelInfo carries a wheel input in widget-local DIP. Pixel deltas follow the
// subtree scale; Step deltas retain their unitless native values. EventContext
// still exposes the original window-local platform event.
type WheelInfo struct {
	Position   geometry.Point
	DeltaX     float32
	DeltaY     float32
	Mode       events.WheelDeltaMode
	Buttons    events.PointerButtons
	Modifiers  events.Modifiers
	Continuity events.WheelContinuity
	// Native phase-only samples may have zero deltas.
	Phase         events.ScrollPhase
	MomentumPhase events.ScrollPhase
}

// ContextMenuInfo describes a context-menu request. Position is widget-local
// DIP when HasPosition is true. Keyboard requests have no pointer position;
// the control chooses a caret, selection or other meaningful anchor.
type ContextMenuInfo struct {
	Position    geometry.Point
	HasPosition bool
	Modifiers   events.Modifiers
}

// clickSequence tracks consecutive presses, not gesture ownership or actions.
// Each controller owns its state and invalidates it when its input is canceled.
// Text selection additionally resets it when its model or selection unit changes.
type clickSequence struct {
	pointerType events.PointerType
	at          time.Time
	position    geometry.Point
	button      events.PointerButton
	count       int
}

func (s *clickSequence) press(now time.Time, position geometry.Point, button events.PointerButton) int {
	count := 1
	if s.count > 0 && s.button == button && !s.at.IsZero() && now.Sub(s.at) >= 0 &&
		now.Sub(s.at) <= gestureClickInterval && !gestureMoved(position, s.position, gestureDefaultDistance) {
		count = s.count + 1
	}
	s.at, s.position, s.button, s.count = now, position, button, count
	return count
}

func (s *clickSequence) reset() { *s = clickSequence{} }

// inputNotification keeps external callback reentry from continuing an obsolete
// signal emission. The context is borrowed for synchronous dispatch only.
type inputNotification struct {
	ctx   EventContext
	valid func() bool
}

func newInputNotification(ctx EventContext, valid func() bool) inputNotification {
	var widget Widget
	var root Root
	var revision uint64
	if c, ok := ctx.(*eventContext); ok && c.current != nil {
		widget, root, revision = c.current, c.current.Root(), c.current.base().enabledRevision
	}
	return inputNotification{ctx: ctx, valid: func() bool {
		if valid != nil && !valid() {
			return false
		}
		if c, ok := ctx.(*eventContext); ok && c.alive != nil && !c.alive() {
			return false
		}
		return widget == nil || !widget.base().destroyed && widget.Root() == root &&
			widget.base().enabledRevision == revision && IsEnabled(widget) && visibleInTree(widget)
	}}
}

func (s *clickSequence) pressPointer(now time.Time, position geometry.Point, e events.PointerEvent) int {
	if s.pointerType != e.PointerType {
		s.reset()
	}
	count := s.press(now, position, e.Button)
	s.pointerType = e.PointerType
	return count
}

// A confirmed touch tap moves focus before emitting its business action.
// Mouse focus remains a dispatcher default on Down.
func focusTouchTap(ctx EventContext) {
	if c, ok := ctx.(*eventContext); ok && c.host != nil && c.current != nil {
		if e, ok := c.event.(events.PointerEvent); ok && e.PointerType == events.PointerTypeTouch {
			focusNearest(c.host, c.current)
		}
	}
}

func touchTapEligible(ctx EventContext, start geometry.Point) bool {
	e, ok := ctx.Event().(events.PointerEvent)
	if !ok || gestureMoved(e.Position, start, gestureTouchDistance) {
		return false
	}
	if c, ok := ctx.(*eventContext); ok && c.current != nil && c.dispatcher != nil && c.host != nil {
		// Rechecking containment decides tap eligibility only; it never redirects the
		// contact to a different control. This also respects ancestor viewport clips.
		picked := c.dispatcher.pick(c.host.Widget(), e.Position)
		return picked != nil && picked.base().isDescendant(picked, c.current)
	}
	return true
}
