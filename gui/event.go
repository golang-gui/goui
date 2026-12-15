package gui

import (
	"maps"
	"slices"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/events"
)

type PropagationPhase int

const (
	PhaseCapture PropagationPhase = iota
	PhaseTarget
	PhaseBubble
)

type EventController interface {
	Phase() PropagationPhase
	Reset()
	HandleEvent(ctx EventContext)
	HandleCrossing(ctx CrossingContext)
}

type EventContext interface {
	Event() events.Event
	Position() (geometry.Point, bool)
	StopPropagation()
	PropagationStopped() bool
}

type CrossingType int

const (
	CrossingPointer CrossingType = iota
	CrossingFocus
)

type CrossingMode int

const (
	CrossingTarget CrossingMode = iota
	CrossingContains
)

type CrossingDirection int

const (
	CrossingEnter CrossingDirection = iota
	CrossingLeave
)

type CrossingContext interface {
	Type() CrossingType
	Mode() CrossingMode
	Direction() CrossingDirection
	Position() (geometry.Point, bool)
}

type EventControllerBase struct {
	phase PropagationPhase
}

func NewEventControllerBase(phase PropagationPhase) EventControllerBase {
	return EventControllerBase{phase: phase}
}

func (b *EventControllerBase) Phase() PropagationPhase {
	return b.phase
}

func (b *EventControllerBase) SetPhase(phase PropagationPhase) {
	b.phase = phase
}

func (b *EventControllerBase) Reset() {}

func (b *EventControllerBase) HandleEvent(ctx EventContext) {}

func (b *EventControllerBase) HandleCrossing(ctx CrossingContext) {}

type eventContext struct {
	dispatcher       *EventDispatcher
	sequence         *gestureSequence
	wheel            *wheelSequence
	host             EventTarget
	controller       EventController
	alive            func() bool
	event            events.Event
	target           Widget
	current          Widget
	position         geometry.Point
	hasPosition      bool
	explicitPosition bool
	stopped          bool
}

func (c *eventContext) Event() events.Event {
	return c.event
}

func (c *eventContext) Position() (geometry.Point, bool) {
	if c.explicitPosition {
		return c.position, c.hasPosition
	}
	return eventLocalPosition(c.current, c.event)
}

func (c *eventContext) StopPropagation() {
	if !c.stopped && c.wheel != nil && c.dispatcher != nil && c.current != nil && c.controller != nil {
		if e, ok := c.event.(events.WheelEvent); ok && (e.DeltaX != 0 || e.DeltaY != 0) && !c.wheel.canceled && c.dispatcher.wheel == c.wheel {
			if c.wheel.target == nil {
				c.wheel.target, c.wheel.controller = c.current, c.controller
				c.wheel.modifiers = e.Modifiers
			}
			if e.MomentumPhase == events.ScrollNone && c.wheel.target == c.current && c.wheel.controller == c.controller {
				c.wheel.modifiers = e.Modifiers
			}
		}
	}
	c.stopped = true
}

// One phased native wheel sequence belongs to the first consumer, rather than
// to the potentially recycled leaf originally under the pointer. An ended
// contact retains its route for the OS momentum that may immediately follow.
// Canceled sequences keep a tombstone until a new native Begin.
type wheelSequence struct {
	host       EventTarget
	root       Widget
	target     Widget
	controller EventController
	// Use the last consumed direct sample, or the first consumed momentum sample.
	modifiers events.Modifiers
	modal     uint64
	canceled  bool
}

func (s *wheelSequence) cancel() {
	if s != nil {
		s.canceled = true
		s.root, s.target, s.controller = nil, nil, nil
	}
}

func (d *EventDispatcher) prepareWheel(host EventTarget, root Widget, event events.Event) *wheelSequence {
	e, ok := event.(events.WheelEvent)
	if !ok {
		switch e := event.(type) {
		case events.PointerEvent:
			if e.EventType == events.PointerDown {
				d.wheel.cancel()
			}
		case events.KeyEvent:
			if e.EventType == events.KeyDown {
				d.wheel.cancel()
			}
		case events.NativeGestureEvent:
			if e.Phase == events.GestureBegin {
				d.wheel.cancel()
			}
		}
		return nil
	}
	if e.Phase == events.ScrollNone && e.MomentumPhase == events.ScrollNone {
		d.wheel.cancel()
		return nil
	}
	if d.wheel == nil || e.Phase&(events.ScrollBegin|events.ScrollMayBegin) != 0 {
		d.wheel.cancel()
		d.wheel = &wheelSequence{host: host, root: root, modal: modalRevision(host)}
	}
	s := d.wheel
	if s.host != host || s.root != root || s.modal != modalRevision(host) {
		s.cancel()
	}
	return s
}

func (c *eventContext) PropagationStopped() bool {
	return c.stopped
}

type crossingContext struct {
	crossingType CrossingType
	mode         CrossingMode
	direction    CrossingDirection
	position     geometry.Point
	hasPosition  bool
}

func (c *crossingContext) Type() CrossingType {
	return c.crossingType
}

func (c *crossingContext) Mode() CrossingMode {
	return c.mode
}

func (c *crossingContext) Direction() CrossingDirection {
	return c.direction
}

func (c *crossingContext) Position() (geometry.Point, bool) {
	return c.position, c.hasPosition
}

type EventDispatcher struct {
	shortcuts *ShortcutController
	// Optional window-owned decoration tree, above the application content.
	// Both trees use this dispatcher's hover, focus, capture and controllers.
	decoration Widget
	// Optional window-owned controller, dispatched before Widget controllers.
	// Popovers do not install one.
	hostController EventController
	hoverPath      []Widget
	pointerEvent   events.PointerEvent // last position, shared by all widget hosts
	pointerInside  bool
	focusPath      []Widget
	captureTarget  Widget // derived from the accepted gesture; used by chrome queries
	gesture        *gestureSequence
	touches        map[events.PointerID]*gestureSequence
	nativeGestures map[uint64]*gestureSequence
	wheel          *wheelSequence
	frame          *pointerFrame
	dispatchDepth  int                         // feedback waits for all nested input and frame arbitration
	keyFeedback    EventController             // focused keyboard feedback may outlive key-up
	tapFeedback    map[*clickFeedback]struct{} // visual feedback after gesture completion
	suppressUp     events.PointerButton        // native takeover may consume the matching release
}

// Losing native input need not clear the host's logical focus. A key-up
// may now be delivered elsewhere, so end any outstanding press feedback.
func (d *EventDispatcher) cancelKeyFeedback() {
	if d.keyFeedback != nil {
		d.keyFeedback.Reset()
	}
}

func (d *EventDispatcher) cancelInput(reason GestureCancelReason) {
	d.wheel.cancel()
	d.cancelKeyFeedback()
	all := d.sequences()
	feedbacks := maps.Clone(d.tapFeedback)
	d.captureTarget = nil
	d.suppressUp = events.PointerButtonNone
	for feedback := range feedbacks {
		if feedback.owner.feedback == feedback {
			feedback.owner.clearPressFeedback()
		}
	}
	for _, s := range all {
		s.cancel(reason)
	}
}

// EventTarget is a widget-tree host the dispatcher propagates events into — a
// window or a popover. It exposes only what propagation needs, keeping the
// dispatcher independent of the concrete host type.
type EventTarget interface {
	Widget() Widget
	FocusedWidget() Widget
	SetFocusedWidget(Widget) bool
}

func (d *EventDispatcher) DispatchEvent(host EventTarget, event events.Event) error {
	if host == nil {
		return nil
	}
	d.dispatchDepth++
	defer func() {
		d.dispatchDepth--
		if d.dispatchDepth == 0 && len(d.touches) != 0 {
			for _, s := range d.sequences() {
				s.updatePressFeedback()
			}
		}
	}()
	if frame, ok := event.(events.PointerFrameEvent); ok {
		return d.dispatchFrame(frame, func(e events.Event) error { return d.DispatchEvent(host, e) })
	}
	ensureModal(host)
	revision := modalRevision(host)

	if tips := tooltipsFor(host); tips != nil {
		moved := true
		if pointer, ok := event.(events.PointerEvent); ok {
			moved = !d.pointerInside || pointer.Position != d.pointerEvent.Position
		}
		tips.dismissOnEvent(host, event)
		defer tips.afterEvent(host, event, moved)
	}

	root := host.Widget()
	wheel := d.prepareWheel(host, root, event)
	if wheel != nil {
		defer func() {
			e := event.(events.WheelEvent)
			if d.wheel == wheel && (e.MomentumPhase&events.ScrollEnd != 0 || (e.Phase|e.MomentumPhase)&events.ScrollCancel != 0) {
				wheel.cancel()
			}
		}()
	}
	var sequence *gestureSequence
	if e, ok := event.(events.NativeGestureEvent); ok {
		sequence = d.nativeGestures[e.ID]
		if e.Phase == events.GestureBegin {
			if sequence != nil {
				sequence.cancel(GestureInterrupted)
			}
			if d.nativeGestures[e.ID] != nil || host.Widget() != root || root != nil && liveRoot(root) == nil {
				return nil
			}
			if d.nativeGestures == nil {
				d.nativeGestures = make(map[uint64]*gestureSequence)
			}
			sequence = &gestureSequence{dispatcher: d, host: host, native: &e, active: true, delivering: true, serial: 1}
			d.nativeGestures[e.ID] = sequence
		} else {
			if sequence == nil || sequence.host != host {
				return nil
			}
			sequence.native = &e
			sequence.serial++
			sequence.delivering = true
			if e.Phase == events.GestureCancel {
				sequence.cancel(GestureInterrupted)
				return nil
			}
			sequence.revalidate()
			if !sequence.active {
				return nil
			}
		}
		serial := sequence.serial
		defer func() {
			if !sequence.active || sequence.serial != serial {
				return
			}
			d.deliverGestureRemainder(sequence)
			sequence.resolve()
			sequence.delivering = false
			if e.Phase == events.GestureEnd && sequence.current() {
				sequence.forget()
				sequence.active = false
				for _, p := range sequence.members {
					if p.state != gestureEnded {
						p.state = gestureEnded
						if p != sequence.winner {
							p.controller.GestureCanceled(GestureRejected)
						}
					}
				}
			}
		}()
	}
	if pointer, ok := event.(events.PointerEvent); ok {
		if pointer.PointerType == events.PointerTypeTouch {
			if pointer.ID == 0 {
				return nil
			}
			switch pointer.EventType {
			case events.PointerDown:
				if d.touches[pointer.ID] != nil {
					return nil
				}
				if d.touches == nil {
					d.touches = make(map[events.PointerID]*gestureSequence)
				}
				setFocusVisible(host, false)
				sequence = &gestureSequence{dispatcher: d, host: host, event: pointer, active: true, delivering: true, serial: 1}
				sequence.initPressFeedback()
				d.touches[pointer.ID] = sequence
			case events.PointerMove, events.PointerUp, events.PointerCancel:
				sequence = d.touches[pointer.ID]
				if sequence == nil || sequence.host != host {
					return nil
				}
				sequence.event = pointer
				sequence.serial++
				sequence.delivering = true
				if pointer.EventType == events.PointerCancel {
					sequence.cancel(GestureInterrupted)
					return nil
				}
				sequence.revalidate()
				if !sequence.active {
					return nil
				}
			default:
				return nil
			}
		} else {
			if pointer.EventType == events.PointerDown {
				setFocusVisible(host, false)
				if d.gesture != nil {
					d.gesture.cancel(GestureInterrupted)
				}
				d.suppressUp = events.PointerButtonNone
				d.captureTarget = nil
				sequence = &gestureSequence{dispatcher: d, host: host, button: pointer.Button,
					buttonsObserved: pointer.Buttons&pointerButtonMask(pointer.Button) != 0,
					event:           pointer, active: true, delivering: true, serial: 1}
				d.gesture = sequence
			} else if d.gesture != nil {
				sequence = d.gesture
				sequence.event = pointer
				sequence.serial++
				sequence.delivering = true
				sequence.revalidate()
				if pointer.EventType == events.PointerMove && sequence.active {
					if pointer.Buttons&pointerButtonMask(sequence.button) != 0 {
						sequence.buttonsObserved = true
					} else if sequence.buttonsObserved {
						sequence.cancel(GestureInterrupted)
					}
				}
			}
			if pointer.EventType == events.PointerUp && pointer.Button == d.suppressUp {
				d.suppressUp = events.PointerButtonNone
				return nil
			}
			if pointer.EventType == events.PointerCancel {
				if sequence != nil {
					sequence.cancel(GestureInterrupted)
				}
				return nil
			}
		}
		serial := uint64(0)
		if sequence != nil {
			serial = sequence.serial
		}
		defer func() {
			if sequence != nil && sequence.serial != serial {
				return
			}
			d.deliverGestureRemainder(sequence)
			d.deliverTouchReleases(sequence)
			d.finishGesture(sequence, pointer)
		}()
	}
	if root == nil && d.decoration == nil && d.hostController == nil {
		if d.shortcuts != nil {
			d.shortcuts.HandleEvent(&eventContext{event: event})
		}
		return nil
	}

	if _, ok := event.(events.FocusEvent); ok {
		if e := event.(events.FocusEvent); !e.Focused {
			d.cancelInput(GestureInterrupted)
		}
		d.updateFocus(d.treeRoot(root, host.FocusedWidget()), host.FocusedWidget())
		return nil
	}

	if pointerEvent, ok := event.(events.PointerEvent); ok && pointerEvent.PointerType == events.PointerTypeMouse {
		switch pointerEvent.EventType {
		case events.PointerEnter, events.PointerMove, events.PointerDown, events.PointerUp:
			d.updateHover(host, root, pointerEvent)
			if pointerEvent.EventType == events.PointerEnter {
				return nil
			}
		case events.PointerLeave:
			d.clearHover(pointerEvent)
			return nil
		}
	}

	target := d.target(host, root, event)
	if target != nil && !IsEnabled(target) && modalScopeOf(host) != nil {
		modalPreventDefault(event)
	}
	if target == nil {
		// A host-owned pointer region need not belong to either Widget tree
		// (for example Window's resize perimeter). Keep its controller in the
		// same dispatch/gesture sequence even when Widget picking returns nil.
		if _, pointer := event.(events.PointerEvent); pointer && d.hostController != nil {
			ctx := &eventContext{dispatcher: d, host: host, event: event, controller: d.hostController, sequence: sequence}
			d.hostController.HandleEvent(ctx)
			if ctx.PropagationStopped() {
				return nil
			}
		}
		// Window shortcuts remain available when its entire content is disabled.
		if _, key := event.(events.KeyEvent); key && modalScopeOf(host) == nil {
			ctx := &eventContext{event: event}
			if d.shortcuts != nil {
				d.shortcuts.HandleEvent(ctx)
			}
			if !ctx.PropagationStopped() {
				d.navigateTab(host, event)
			}
		}
		if modalScopeOf(host) != nil {
			modalPreventDefault(event)
		}
		return nil
	}

	root = d.treeRoot(root, target)
	structuralPath := widgetPath(root, target)
	path := modalPath(host, structuralPath)
	if len(path) == 0 {
		return nil
	}

	enabledRevision := target.base().enabledRevision
	serial := uint64(0)
	if sequence != nil {
		serial = sequence.serial
	}
	ctx := &eventContext{
		dispatcher: d,
		sequence:   sequence,
		wheel:      wheel,
		host:       host,
		event:      event,
		target:     target,
		alive: func() bool {
			return (wheel == nil || d.wheel == wheel && !wheel.canceled) && (sequence == nil || sequence.active && sequence.current() && sequence.serial == serial) && liveRoot(root) != nil && !target.base().destroyed && IsEnabled(target) &&
				modalRevision(host) == revision && modalInputAllowed(host, target) &&
				target.base().enabledRevision == enabledRevision && visibleInTree(target) &&
				(host.Widget() == root || d.decoration == root) && len(widgetPath(root, target)) != 0
		},
	}
	if sequence != nil && (event.Type() == events.PointerDown || event.Type() == events.NativeGesture && sequence.native.Phase == events.GestureBegin) {
		// Modality limits propagation, not the ancestry used to validate a gesture.
		sequence.path = slices.Clone(structuralPath)
	}
	if d.hostController != nil {
		ctx.controller = d.hostController
		ctx.current = nil
		d.hostController.HandleEvent(ctx)
		if ctx.PropagationStopped() {
			return nil
		}
		if liveRoot(root) == nil || (host.Widget() != root && d.decoration != root) {
			return nil
		}
	}

	// Host-owned gestures may consume a press before it moves Widget focus.
	if pointer, ok := event.(events.PointerEvent); ok && pointer.EventType == events.PointerDown && pointer.PointerType == events.PointerTypeMouse {
		focusNearest(host, target)
		if ctx.alive != nil && !ctx.alive() {
			return nil
		}
	}
	d.dispatchShortcuts(ctx, PhaseCapture)
	if ctx.PropagationStopped() {
		return nil
	}
	d.dispatchPhase(ctx, path, PhaseCapture, event)
	if ctx.PropagationStopped() {
		return nil
	}

	d.dispatchPhase(ctx, path[len(path)-1:], PhaseTarget, event)
	if ctx.PropagationStopped() {
		return nil
	}
	d.dispatchShortcuts(ctx, PhaseTarget)
	if ctx.PropagationStopped() {
		return nil
	}

	slices.Reverse(path)
	d.dispatchPhase(ctx, path, PhaseBubble, event)
	if !ctx.PropagationStopped() {
		d.dispatchShortcuts(ctx, PhaseBubble)
	}
	if !ctx.PropagationStopped() {
		d.navigateTab(host, event)
	}
	return nil
}

func (d *EventDispatcher) dispatchShortcuts(ctx *eventContext, phase PropagationPhase) {
	if ctx.host != nil && modalScopeOf(ctx.host) != nil {
		return
	}
	if ctx.alive != nil && !ctx.alive() {
		ctx.StopPropagation()
		return
	}
	if d.shortcuts != nil && d.shortcuts.Phase() == phase {
		d.shortcuts.HandleEvent(ctx)
	}
}

func (d *EventDispatcher) target(host EventTarget, root Widget, event events.Event) Widget {
	if e, ok := event.(events.NativeGestureEvent); ok {
		if e.Phase == events.GestureBegin {
			return enabledAncestor(d.pick(root, e.Position))
		}
		s := d.nativeGestures[e.ID]
		if s == nil {
			return nil
		}
		if target := pathTarget(s.path); s.pathValid(target) {
			return target
		}
		s.cancel(GestureDetached)
		return nil
	}

	if e, ok := event.(events.PointerEvent); ok && e.PointerType == events.PointerTypeTouch && e.EventType != events.PointerDown {
		s := d.pointerSequence(e)
		if s == nil || !s.active {
			return nil
		}
		if target := pathTarget(s.path); s.pathValid(target) {
			return target
		}
		if s.winner != nil && s.valid(s.winner) {
			return s.winner.widget
		}
		s.cancel(GestureDetached)
		return nil
	}

	if d.gesture != nil && d.gesture.active && len(d.gesture.members) != 0 {
		if pe, ok := event.(events.PointerEvent); ok && pe.PointerType == events.PointerTypeMouse && (pe.EventType == events.PointerMove || pe.EventType == events.PointerUp) {
			for i := len(d.gesture.path) - 1; i >= 0; i-- {
				if visibleInTree(d.gesture.path[i]) && IsEnabled(d.gesture.path[i]) {
					return d.gesture.path[i]
				}
			}
		}
	}
	switch event := event.(type) {
	case events.PointerEvent:
		target := d.pick(root, event.Position)
		if target != nil && (!IsEnabled(target) || !modalInputAllowed(host, target)) {
			return nil
		}
		return target
	case events.WheelEvent:
		if event.Phase != events.ScrollNone || event.MomentumPhase != events.ScrollNone {
			if s := d.wheel; s != nil {
				if s.canceled {
					return nil
				}
				if s.target != nil {
					if visibleInTree(s.target) && IsEnabled(s.target) && modalInputAllowed(host, s.target) && slices.Contains(s.target.EventControllers(), s.controller) && len(widgetPath(s.root, s.target)) != 0 {
						return s.target
					}
					s.cancel()
					return nil
				}
			}
		}
		target := enabledAncestor(d.pick(root, event.Position))
		if target != nil && modalInputAllowed(host, target) {
			return target
		}
		return nil
	case events.EditMenuEvent:
		if focused := host.FocusedWidget(); focused != nil && IsEnabled(focused) && modalInputAllowed(host, focused) {
			return focused
		}
		return nil
	case events.KeyEvent:
		if focused := host.FocusedWidget(); focused != nil && IsEnabled(focused) && modalInputAllowed(host, focused) {
			return focused
		}
		if scope := modalScopeOf(host); scope != nil {
			return scope.widget
		}
		if root != nil && IsEnabled(root) {
			return root
		}
		if d.decoration != nil && IsEnabled(d.decoration) {
			return d.decoration
		}
		return nil
	default:
		return nil
	}
}

// focusNearest moves input focus to the nearest focusable widget in target's
// parent chain (the pointer-down target).
//
// If no focusable widget is found, the current focus is left unchanged. A
// click on a non-focusable surface — empty space, a :focusable=FALSE control
// like a menu-bar button, a label wrapper — does not steal or clear focus.
// Focusable and FocusOnPointer apply only to self. A closed containment gate
// or a nearest candidate that declines pointer focus preserves current focus;
// neither permits falling through to a more distant focusable ancestor.
func focusNearest(host EventTarget, target Widget) {
	if !focusContainmentAllowed(target) {
		return
	}
	for widget := target; widget != nil; widget = widget.Parent() {
		if !modalInputAllowed(host, widget) {
			return
		}
		if IsEnabled(widget) && widget.Focusable() {
			if widget.FocusOnPointer() {
				_ = host.SetFocusedWidget(widget)
			}
			return
		}
	}
}

func (d *EventDispatcher) dispatchPhase(ctx *eventContext, widgets []Widget, phase PropagationPhase, event events.Event) {
	for _, widget := range widgets {
		if ctx.alive != nil && !ctx.alive() {
			ctx.StopPropagation()
			return
		}
		if widget.base().destroyed || !IsEnabled(widget) {
			ctx.StopPropagation()
			return
		}
		ctx.current = widget
		for _, controller := range slices.Clone(widget.EventControllers()) {
			if !slices.Contains(widget.EventControllers(), controller) {
				continue
			}
			if controller == nil || controller.Phase() != phase {
				continue
			}
			ctx.controller = controller
			if !d.admit(ctx, controller) {
				continue
			}
			if s := ctx.sequence; s != nil {
				for _, p := range s.members {
					if p.controller == controller && p.widget == widget {
						p.delivered = s.serial
					}
				}
			}
			controller.HandleEvent(ctx)
			if ctx.alive != nil && !ctx.alive() {
				ctx.StopPropagation()
			}
			if ctx.PropagationStopped() {
				return
			}
		}
	}
}

func (d *EventDispatcher) updateHover(host EventTarget, root Widget, event events.PointerEvent) {
	d.pointerEvent, d.pointerInside = event, true
	target := d.pick(root, event.Position)
	path := enabledHoverPath(widgetPath(d.treeRoot(root, target), target))
	path = modalPath(host, path)
	d.updatePointerHoverPath(path, event)
}

func (d *EventDispatcher) updatePointerHoverPath(path []Widget, event events.PointerEvent) {
	oldPath := d.hoverPath
	d.hoverPath = path
	d.updateCrossingPath(CrossingPointer, oldPath, path, event.Position, true)
}

func (d *EventDispatcher) updateFocus(root, target Widget) {
	d.updateFocusPath(widgetPath(root, target))
}

func (d *EventDispatcher) updateFocusPath(path []Widget) {
	oldPath := d.focusPath
	// Publish the destination before signals: a callback can change focus again.
	// Crossing delivery below checks the latest path before changing each state.
	d.focusPath = path
	d.updateCrossingPath(CrossingFocus, oldPath, path, geometry.Point{}, false)
}

func (d *EventDispatcher) updateCrossingPath(crossingType CrossingType, oldPath, newPath []Widget, position geometry.Point, hasPosition bool) {
	oldTarget := pathTarget(oldPath)
	newTarget := pathTarget(newPath)

	if oldTarget != newTarget {
		d.notifyCrossing(oldTarget, crossingType, CrossingTarget, CrossingLeave, position, hasPosition)
	}

	for i := len(oldPath) - 1; i >= 0; i-- {
		if !slices.Contains(newPath, oldPath[i]) {
			d.notifyCrossing(oldPath[i], crossingType, CrossingContains, CrossingLeave, position, hasPosition)
		}
	}

	for _, widget := range newPath {
		if !slices.Contains(oldPath, widget) {
			d.notifyCrossing(widget, crossingType, CrossingContains, CrossingEnter, position, hasPosition)
		}
	}

	if oldTarget != newTarget {
		d.notifyCrossing(newTarget, crossingType, CrossingTarget, CrossingEnter, position, hasPosition)
	}
}

func (d *EventDispatcher) clearHover(event events.PointerEvent) {
	d.pointerEvent, d.pointerInside = event, false
	d.updatePointerHoverPath(nil, event)
}

func (d *EventDispatcher) notifyCrossing(widget Widget, crossingType CrossingType, mode CrossingMode, direction CrossingDirection, position geometry.Point, hasPosition bool) {
	if widget == nil {
		return
	}
	if direction == CrossingEnter && !IsEnabled(widget) {
		return
	}
	current := func() bool {
		path := d.focusPath
		if crossingType == CrossingPointer {
			path = d.hoverPath
		}
		inside := slices.Contains(path, widget)
		if mode == CrossingTarget {
			inside = pathTarget(path) == widget
		}
		return inside == (direction == CrossingEnter)
	}
	if !current() {
		return
	}

	ctx := &crossingContext{
		crossingType: crossingType,
		mode:         mode,
		direction:    direction,
		hasPosition:  hasPosition,
	}
	if hasPosition {
		ctx.position = widgetLocalPoint(widget, position)
	}
	widget.base().handleCrossing(ctx)
	for _, controller := range slices.Clone(widget.EventControllers()) {
		if widget.base().destroyed || !current() {
			return
		}
		if controller == nil || !slices.Contains(widget.EventControllers(), controller) {
			continue
		}
		controller.HandleCrossing(ctx)
	}
}

func hitTest(widget Widget, point geometry.Point) Widget {
	if widget == nil {
		return nil
	}
	parent := widgetParentOrigin(widget.base())
	if widget.Parent() == nil {
		// Root input is already in native surface DIP, while its Widget tree
		// may have a separate content scale.
		return pickWidget(widget, float64(point.X), float64(point.Y), parent.child(widget.Rect().Pos))
	}
	offset := parent.point()
	return pickWidget(widget, float64(offset.X)+float64(point.X)*parent.factor(), float64(offset.Y)+float64(point.Y)*parent.factor(), parent.child(widget.Rect().Pos))
}

func (d *EventDispatcher) pick(content Widget, point geometry.Point) Widget {
	if target := hitTest(d.decoration, point); target != nil {
		return target
	}
	return hitTest(content, point)
}

func (d *EventDispatcher) treeRoot(content, target Widget) Widget {
	if target != nil && d.decoration != nil && target.base().isDescendant(target, d.decoration) {
		return d.decoration
	}
	return content
}

func widgetPath(root, target Widget) []Widget {
	if root == nil || target == nil {
		return nil
	}
	var path []Widget
	for widget := target; widget != nil; widget = widget.Parent() {
		path = append(path, widget)
		if widget == root {
			slices.Reverse(path)
			return path
		}
	}
	return nil
}

func containsPoint(rect geometry.Rectangle, point geometry.Point) bool {
	return containsPointAt(rect, float64(point.X), float64(point.Y))
}

func subtractPoint(p, q geometry.Point) geometry.Point {
	return geometry.Point{
		X: p.X - q.X,
		Y: p.Y - q.Y,
	}
}

func pathTarget(path []Widget) Widget {
	if len(path) == 0 {
		return nil
	}
	return path[len(path)-1]
}

func eventLocalPosition(widget Widget, event events.Event) (geometry.Point, bool) {
	switch event := event.(type) {
	case events.PointerEvent:
		return widgetLocalPoint(widget, event.Position), true
	case events.NativeGestureEvent:
		return widgetLocalPoint(widget, event.Position), true
	case events.WheelEvent:
		return widgetLocalPoint(widget, event.Position), true
	default:
		return geometry.Point{}, false
	}
}

func widgetLocalPoint(widget Widget, point geometry.Point) geometry.Point {
	if widget == nil {
		return point
	}
	return widgetCoordinates(widget).localPoint(point)
}
