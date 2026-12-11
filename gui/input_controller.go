package gui

import (
	"math"
	"slices"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/platform/events"
)

// MotionInfo carries a pointer move in widget-local DIP.
type MotionInfo struct {
	// Timestamp preserves PointerEvent.Timestamp; zero means unknown.
	Timestamp   time.Duration
	PointerType PointerType
	ID          PointerID
	Buttons     events.PointerButtons
	Position    geometry.Point
	Modifiers   events.Modifiers
}

type MotionEventController struct {
	phase                PropagationPhase
	hover                bool
	containsHover        bool
	motion               signal.Signal2[inputNotification, MotionInfo]
	generation           uint64
	hoverChanged         signal.Signal1[bool]
	containsHoverChanged signal.Signal1[bool]
}

func NewMotionEventController() *MotionEventController {
	return &MotionEventController{
		phase: PhaseTarget,
	}
}

func (c *MotionEventController) Phase() PropagationPhase {
	return c.phase
}

func (c *MotionEventController) SetPhase(phase PropagationPhase) {
	c.phase = phase
}

func (c *MotionEventController) Reset() {
	c.generation++
	c.setHover(false)
	c.setContainsHover(false)
}

func (c *MotionEventController) Hover() bool {
	return c.hover
}

func (c *MotionEventController) ContainsHover() bool {
	return c.containsHover
}

func (c *MotionEventController) ConnectMotion(fn func(EventContext, MotionInfo)) signal.Handle {
	return c.motion.Connect(func(n inputNotification, info MotionInfo) {
		if n.valid() {
			fn(n.ctx, info)
		}
	})
}

func (c *MotionEventController) ConnectHover(fn func(hovered bool)) signal.Handle {
	return c.hoverChanged.Connect(fn)
}

func (c *MotionEventController) ConnectContainsHover(fn func(hovered bool)) signal.Handle {
	return c.containsHoverChanged.Connect(fn)
}

func (c *MotionEventController) HandleEvent(ctx EventContext) {
	pointerEvent, ok := ctx.Event().(events.PointerEvent)
	if !ok || pointerEvent.EventType != events.PointerMove {
		return
	}

	position, ok := ctx.Position()
	if !ok {
		return
	}
	epoch := c.generation
	c.motion.Emit(newInputNotification(ctx, func() bool { return c.generation == epoch }), MotionInfo{Timestamp: pointerEvent.Timestamp, PointerType: pointerEvent.PointerType, ID: pointerEvent.ID,
		Buttons:   pointerEvent.Buttons,
		Position:  position,
		Modifiers: pointerEvent.Modifiers,
	})
}

func (c *MotionEventController) HandleCrossing(ctx CrossingContext) {
	if ctx.Type() != CrossingPointer {
		return
	}
	switch ctx.Mode() {
	case CrossingTarget:
		c.setHover(ctx.Direction() == CrossingEnter)
	case CrossingContains:
		c.setContainsHover(ctx.Direction() == CrossingEnter)
	}
}

func (c *MotionEventController) setHover(hover bool) {
	if c.hover == hover {
		return
	}
	c.hover = hover
	c.hoverChanged.Emit(hover)
}

func (c *MotionEventController) setContainsHover(containsHover bool) {
	if c.containsHover == containsHover {
		return
	}
	c.containsHover = containsHover
	c.containsHoverChanged.Emit(containsHover)
}

// ClickEventController reports immediate presses and completed clicks through
// separate signals. Consecutive presses do not delay an earlier click or claim
// gesture ownership. Input callbacks run synchronously during dispatch on the
// GUI thread. Visual touch feedback may follow from a GUI-thread timer.
type ClickEventController struct {
	phase       PropagationPhase
	button      events.PointerButton
	pressed     bool
	active      bool
	released    bool
	gesture     *GestureParticipation
	feedback    *clickFeedback
	pressedAt   time.Time
	now         func() time.Time
	sequence    clickSequence
	pressInfo   ClickInfo
	startWindow geometry.Point
	releaseInfo ClickInfo
	generation  uint64
	press       signal.Signal2[inputNotification, ClickInfo]
	release     signal.Signal2[inputNotification, ClickInfo]
	clicked     signal.Signal2[inputNotification, ClickInfo]
	state       signal.Signal2[uint64, bool]
	canceled    signal.Signal2[uint64, GestureCancelReason]
}

func NewClickEventController() *ClickEventController {
	return &ClickEventController{phase: PhaseBubble, button: events.PointerButtonLeft, now: time.Now}
}

func (c *ClickEventController) Phase() PropagationPhase         { return c.phase }
func (c *ClickEventController) SetPhase(phase PropagationPhase) { c.phase = phase }
func (c *ClickEventController) Button() events.PointerButton    { return c.button }

// Pressed reports visual feedback, not whether an active touch can become a tap.
func (c *ClickEventController) Pressed() bool { return c.pressed }

func (c *ClickEventController) SetButton(button events.PointerButton) {
	if c.button != button {
		epoch := c.generation
		c.Reset()
		if c.generation != epoch+1 {
			return
		}
		c.button = button
	}
}

func (c *ClickEventController) Reset() { c.cancel(GestureInterrupted) }

// Mounting and removal use the existing controller ownership hook. A completed
// tap's visual feedback can outlive its gesture, but never its widget binding.
func (c *ClickEventController) setWidget(Widget) { c.Reset() }

func (c *ClickEventController) cancel(reason GestureCancelReason) {
	if g := c.gesture; g != nil && g.sequence.active && g.state != gestureEnded {
		g.sequence.cancelMember(g, reason)
		return
	}
	c.GestureCanceled(reason)
}

func (c *ClickEventController) GestureCanceled(reason GestureCancelReason) {
	wasActive := c.active
	c.generation++
	epoch := c.generation
	c.gesture, c.active, c.released = nil, false, false
	c.sequence.reset()
	c.clearPressFeedback()
	if wasActive && c.generation == epoch {
		c.canceled.Emit(epoch, reason)
	}
}

func (c *ClickEventController) notification(ctx EventContext, epoch uint64, g *GestureParticipation) inputNotification {
	var serial uint64
	if g != nil {
		serial = g.sequence.serial
	}
	return newInputNotification(ctx, func() bool {
		return c.generation == epoch && (g == nil || g.sequence.valid(g) && g.sequence.serial == serial)
	})
}

func (c *ClickEventController) GestureAccepted(ctx EventContext) {
	if !c.released {
		return
	}
	g, info, epoch := c.gesture, c.releaseInfo, c.generation
	c.gesture, c.released = nil, false
	focusTouchTap(ctx)
	n := c.notification(ctx, epoch, g)
	if !n.valid() {
		return
	}
	if info.PointerType == events.PointerTypeTouch {
		c.confirmPressFeedback(g)
	}
	c.clicked.Emit(n, info)
}

// CancelPointer cancels the active press without inventing a release input.
func (c *ClickEventController) CancelPointer() { c.cancel(GestureInterrupted) }

// ConnectPressed reports a real press immediately, before gesture arbitration.
// A press does not promise a later click or gesture ownership.
func (c *ClickEventController) ConnectPressed(fn func(EventContext, ClickInfo)) signal.Handle {
	return c.press.Connect(func(n inputNotification, info ClickInfo) {
		if n.valid() {
			fn(n.ctx, info)
		}
	})
}

// ConnectReleased reports a real matching release of an active press. It may
// complete without a click, for example when released outside the control.
// Cancellation does not emit Released; each press has at most one terminal
// release or cancellation notification.
func (c *ClickEventController) ConnectReleased(fn func(EventContext, ClickInfo)) signal.Handle {
	return c.release.Connect(func(n inputNotification, info ClickInfo) {
		if n.valid() {
			fn(n.ctx, info)
		}
	})
}

// ConnectClicked reports a successful completed click. Count matches its press,
// including counts above two. Earlier clicks are delivered without waiting for
// a possible later double or triple click.
func (c *ClickEventController) ConnectClicked(fn func(EventContext, ClickInfo)) signal.Handle {
	return c.clicked.Connect(func(n inputNotification, info ClickInfo) {
		if n.valid() {
			fn(n.ctx, info)
		}
	})
}

// ConnectPressedChanged observes visual press state, including crossing and
// Reset. It carries no input context: a state change need not be a native input.
// Competing touch gestures defer feedback for up to 100ms. A successful touch
// tap keeps brief visual feedback after release without delaying Clicked.
// Cancellation clears feedback immediately; a quick drag never displays it.
func (c *ClickEventController) ConnectPressedChanged(fn func(bool)) signal.Handle {
	return c.state.Connect(func(epoch uint64, pressed bool) {
		if c.generation == epoch && c.pressed == pressed {
			fn(pressed)
		}
	})
}

// ConnectCanceled observes interruption before release. Reason comes from the
// existing gesture/lifecycle path; no synthetic pointer input is reported.
func (c *ClickEventController) ConnectCanceled(fn func(GestureCancelReason)) signal.Handle {
	return c.canceled.Connect(func(epoch uint64, reason GestureCancelReason) {
		if c.generation == epoch {
			fn(reason)
		}
	})
}

func (c *ClickEventController) HandleEvent(ctx EventContext) {
	e, ok := ctx.Event().(events.PointerEvent)
	if !ok {
		return
	}
	switch e.EventType {
	case events.PointerDown:
		if !pointerMatchesButton(e, c.button) {
			c.sequence.reset()
			return
		}
		position, ok := ctx.Position()
		if !ok {
			return
		}
		if c.active || c.released {
			c.Reset()
		}
		c.generation++
		epoch := c.generation
		c.clearPressFeedback()
		if c.generation != epoch {
			return
		}
		now := time.Now()
		if c.now != nil {
			now = c.now()
		}
		c.startWindow = e.Position
		c.pressInfo = ClickInfo{Timestamp: e.Timestamp, PointerType: e.PointerType, ID: e.ID, Position: position, Button: e.Button, Buttons: e.Buttons,
			Modifiers: e.Modifiers, Count: c.sequence.pressPointer(now, e.Position, e)}
		c.active, c.released = true, false
		c.gesture = JoinGesture(ctx)
		n := c.notification(ctx, epoch, c.gesture)
		if e.PointerType != events.PointerTypeTouch || c.gesture == nil {
			c.setPressed(true)
		}
		if n.valid() {
			c.press.Emit(n, c.pressInfo)
		}
	case events.PointerMove:
		if c.active && c.pressInfo.PointerType == events.PointerTypeTouch && gestureMoved(e.Position, c.startWindow, gestureTouchDistance) {
			c.cancel(GestureRejected)
		}
	case events.PointerCancel:
		c.cancel(GestureInterrupted)
	case events.PointerUp:
		if !pointerMatchesButton(e, c.button) || !c.active {
			return
		}
		position, ok := ctx.Position()
		if !ok {
			c.cancel(GestureInterrupted)
			return
		}
		g, epoch := c.gesture, c.generation
		n := c.notification(ctx, epoch, g)
		eligible := c.pressed
		if e.PointerType == events.PointerTypeTouch {
			// A tap can finish before its visual feedback deadline.
			eligible = touchTapEligible(ctx, c.startWindow)
		}
		if ec, ok := ctx.(*eventContext); ok && ec.current != nil {
			eligible = eligible && containsPoint(geometry.Rect(0, 0, ec.current.Rect().Width, ec.current.Rect().Height), position)
		}
		info := ClickInfo{Timestamp: e.Timestamp, PointerType: e.PointerType, ID: e.ID, Position: position, Button: e.Button, Buttons: e.Buttons,
			Modifiers: e.Modifiers, Count: c.pressInfo.Count}
		c.active = false
		if g != nil {
			g.sequence.stopIdlePressTimer()
		}
		if e.PointerType != events.PointerTypeTouch || !eligible || g == nil {
			c.clearPressFeedback()
		}
		if !n.valid() {
			return
		}
		c.release.Emit(n, info)
		if !n.valid() {
			return
		}
		if !eligible {
			c.sequence.reset()
			c.gesture = nil
			g.Reject()
			return
		}
		if g != nil {
			c.releaseInfo, c.released = info, true
			g.Claim()
		} else {
			c.clicked.Emit(n, info)
		}
	case events.PointerLeave:
		if c.pressInfo.PointerType == events.PointerTypeMouse {
			c.setPressed(false)
		}
	}
}

func (c *ClickEventController) pressFeedbackPending(g *GestureParticipation) bool {
	return c.gesture == g && c.active && !c.pressed && c.pressInfo.PointerType == events.PointerTypeTouch
}

func (c *ClickEventController) showPressFeedback(g *GestureParticipation) {
	if c.pressFeedbackPending(g) {
		if scheduler := g.sequence.pressScheduler; scheduler != nil {
			c.pressedAt = scheduler.now()
		}
		c.setPressed(true)
	}
}

const touchFeedbackDuration = 64 * time.Millisecond

// clickFeedback belongs to the visual response, not the completed gesture.
// It retains no EventContext or GestureParticipation. Only a successful tap
// can create it; the next press and all existing cancellation paths remove it.
type clickFeedback struct {
	owner      *ClickEventController
	dispatcher *EventDispatcher
	scheduler  *timerScheduler
	run        *timerRun
	context    signal.Handle
}

func (c *ClickEventController) clearPressFeedback() {
	if feedback := c.feedback; feedback != nil {
		c.feedback = nil
		delete(feedback.dispatcher.tapFeedback, feedback)
		feedback.scheduler.cancel(feedback.run)
		if feedback.context != nil {
			feedback.context.Disconnect()
		}
	}
	c.pressedAt = time.Time{}
	c.setPressed(false)
}

func (c *ClickEventController) confirmPressFeedback(g *GestureParticipation) {
	if g == nil || g.widget == nil || g.sequence.pressScheduler == nil {
		c.clearPressFeedback()
		return
	}
	scheduler := g.sequence.pressScheduler
	delay := touchFeedbackDuration
	if c.pressed {
		delay -= scheduler.now().Sub(c.pressedAt)
	}
	if delay <= 0 {
		c.clearPressFeedback()
		return
	}
	feedback := &clickFeedback{owner: c, dispatcher: g.sequence.dispatcher, scheduler: scheduler}
	c.feedback = feedback
	run, err := scheduler.schedule(nil, delay, true, func() {
		if c.feedback == feedback {
			c.clearPressFeedback()
		}
	})
	if err != nil {
		c.clearPressFeedback()
		return // Visual feedback is best effort; the click still completes.
	}
	feedback.run = run
	if feedback.dispatcher.tapFeedback == nil {
		feedback.dispatcher.tapFeedback = make(map[*clickFeedback]struct{})
	}
	feedback.dispatcher.tapFeedback[feedback] = struct{}{}
	widget, host, controller := g.widget, g.sequence.host, g.controller
	root := widget.Root()
	if owner, ok := root.(interface{ rootState() *rootBase }); ok {
		state := owner.rootState()
		feedback.context = state.contextChanged.Connect(func() {
			if c.feedback == feedback && (state.frameDestroyed || state.frameSuspended || widget.Root() != root ||
				widget.base().destroyed || !IsEnabled(widget) || !visibleInTree(widget) || !modalInputAllowed(host, widget) ||
				!slices.Contains(widget.EventControllers(), EventController(controller))) {
				c.clearPressFeedback()
			}
		})
	}
	if !c.pressed {
		c.pressedAt = scheduler.now()
		c.setPressed(true)
	}
}

func (c *ClickEventController) HandleCrossing(ctx CrossingContext) {
	if c.pressInfo.PointerType == events.PointerTypeMouse && ctx.Type() == CrossingPointer && ctx.Mode() == CrossingContains && ctx.Direction() == CrossingLeave {
		c.setPressed(false)
	}
}

func (c *ClickEventController) setPressed(pressed bool) {
	if c.pressed == pressed {
		return
	}
	c.pressed = pressed
	c.state.Emit(c.generation, pressed)
}

type KeyEventController struct {
	phase      PropagationPhase
	keyDown    signal.Signal2[inputNotification, events.KeyEvent]
	generation uint64
	keyUp      signal.Signal2[inputNotification, events.KeyEvent]
}

func NewKeyEventController() *KeyEventController {
	return &KeyEventController{
		phase: PhaseTarget,
	}
}

func (c *KeyEventController) Phase() PropagationPhase {
	return c.phase
}

func (c *KeyEventController) SetPhase(phase PropagationPhase) {
	c.phase = phase
}

func (c *KeyEventController) Reset() { c.generation++ }

func (c *KeyEventController) ConnectKeyDown(fn func(ctx EventContext, event events.KeyEvent)) signal.Handle {
	return c.keyDown.Connect(func(n inputNotification, event events.KeyEvent) {
		if n.valid() {
			fn(n.ctx, event)
		}
	})
}

func (c *KeyEventController) ConnectKeyUp(fn func(ctx EventContext, event events.KeyEvent)) signal.Handle {
	return c.keyUp.Connect(func(n inputNotification, event events.KeyEvent) {
		if n.valid() {
			fn(n.ctx, event)
		}
	})
}

func (c *KeyEventController) HandleEvent(ctx EventContext) {
	keyEvent, ok := ctx.Event().(events.KeyEvent)
	if !ok {
		return
	}

	epoch := c.generation
	n := newInputNotification(ctx, func() bool { return c.generation == epoch })
	switch keyEvent.EventType {
	case events.KeyDown:
		c.keyDown.Emit(n, keyEvent)
	case events.KeyUp:
		c.keyUp.Emit(n, keyEvent)
	}
}

func (c *KeyEventController) HandleCrossing(ctx CrossingContext) {}

type WheelEventController struct {
	phase      PropagationPhase
	scroll     signal.Signal2[inputNotification, WheelInfo]
	generation uint64
}

func NewWheelEventController() *WheelEventController {
	return &WheelEventController{
		phase: PhaseBubble,
	}
}

func (c *WheelEventController) Phase() PropagationPhase {
	return c.phase
}

func (c *WheelEventController) SetPhase(phase PropagationPhase) {
	c.phase = phase
}

func (c *WheelEventController) Reset() { c.generation++ }

func (c *WheelEventController) ConnectScroll(fn func(EventContext, WheelInfo)) signal.Handle {
	return c.scroll.Connect(func(n inputNotification, info WheelInfo) {
		if n.valid() {
			fn(n.ctx, info)
		}
	})
}

func (c *WheelEventController) HandleEvent(ctx EventContext) {
	wheelEvent, ok := ctx.Event().(events.WheelEvent)
	if !ok {
		return
	}
	position, ok := ctx.Position()
	if !ok {
		return
	}
	epoch := c.generation
	dx, dy := wheelEvent.DeltaX, wheelEvent.DeltaY
	if wheelEvent.Mode == events.WheelDeltaPixel {
		if context, ok := ctx.(*eventContext); ok && context.current != nil {
			scale := float32(widgetCoordinates(context.current).factor())
			dx, dy = dx/scale, dy/scale
		}
	}
	c.scroll.Emit(newInputNotification(ctx, func() bool { return c.generation == epoch }), WheelInfo{Position: position, DeltaX: dx, DeltaY: dy, Mode: wheelEvent.Mode, Buttons: wheelEvent.Buttons, Modifiers: wheelEvent.Modifiers, Continuity: wheelEvent.Continuity, Phase: wheelEvent.Phase, MomentumPhase: wheelEvent.MomentumPhase})
}

func (c *WheelEventController) HandleCrossing(ctx CrossingContext) {}

// DragEventController tracks a pointer drag using the existing gesture
// arbitration. Begin describes the original press; Update and End describe the
// current input. All positions are widget-local DIP. Cancellation is separate
// from End and never invents pointer coordinates.
type DragEventController struct {
	phase          PropagationPhase
	button         events.PointerButton
	dragging       bool
	updating       bool
	gesture        *GestureParticipation
	threshold      float32
	start          geometry.Point
	startWindow    geometry.Point
	startTimestamp time.Duration
	startModifiers events.Modifiers
	startButtons   events.PointerButtons
	startType      events.PointerType
	startID        events.PointerID
	startButton    events.PointerButton
	generation     uint64
	begin          signal.Signal2[inputNotification, DragInfo]
	update         signal.Signal2[inputNotification, DragInfo]
	end            signal.Signal2[inputNotification, DragInfo]
	cancel         signal.Signal2[uint64, GestureCancelReason]
}

func NewDragEventController() *DragEventController {
	return &DragEventController{phase: PhaseBubble, button: events.PointerButtonLeft}
}
func (c *DragEventController) Phase() PropagationPhase         { return c.phase }
func (c *DragEventController) SetPhase(phase PropagationPhase) { c.phase = phase }
func (c *DragEventController) Button() events.PointerButton    { return c.button }
func (c *DragEventController) SetButton(button events.PointerButton) {
	if c.button != button {
		epoch := c.generation
		c.Reset()
		if c.generation != epoch+1 {
			return
		}
		c.button = button
	}
}
func (c *DragEventController) Dragging() bool { return c.dragging }

// SetThreshold sets the distance in DIP required before a drag starts.
// Zero preserves immediate dragging on PointerDown.
func (c *DragEventController) SetThreshold(distance float32) {
	if distance < 0 || math.IsNaN(float64(distance)) || math.IsInf(float64(distance), 0) {
		distance = 0
	}
	c.threshold = distance
}
func (c *DragEventController) Reset() {
	if g := c.gesture; g != nil && g.sequence.active && g.state != gestureEnded {
		g.sequence.cancelMember(g, GestureInterrupted)
		return
	}
	c.GestureCanceled(GestureInterrupted)
}
func (c *DragEventController) notification(ctx EventContext) inputNotification {
	epoch, g := c.generation, c.gesture
	var serial uint64
	if g != nil {
		serial = g.sequence.serial
	}
	return newInputNotification(ctx, func() bool {
		return c.generation == epoch && (g == nil || g.sequence.valid(g) && g.sequence.serial == serial)
	})
}
func (c *DragEventController) startInfo() DragInfo {
	return DragInfo{Timestamp: c.startTimestamp, PointerType: c.startType, ID: c.startID, Position: c.start, Button: c.startButton, Buttons: c.startButtons, Modifiers: c.startModifiers}
}
func (c *DragEventController) GestureAccepted(ctx EventContext) {
	g := c.gesture
	c.dragging = true
	n := c.notification(ctx)
	c.begin.Emit(n, c.startInfo())
	// Preserve the threshold-crossing displacement in the same dispatch.
	if n.valid() && c.gesture == g && c.dragging {
		if e, ok := ctx.Event().(events.PointerEvent); ok && e.EventType == events.PointerMove {
			if position, valid := ctx.Position(); valid {
				c.emitUpdate(ctx, position, e)
			}
		}
	}
}
func (c *DragEventController) emitUpdate(ctx EventContext, position geometry.Point, e events.PointerEvent) {
	c.updating = true
	defer func() { c.updating = false }()
	c.update.Emit(c.notification(ctx), DragInfo{Timestamp: e.Timestamp, PointerType: e.PointerType, ID: e.ID, Position: position, Button: c.startButton, Buttons: e.Buttons, Modifiers: e.Modifiers})
}
func (c *DragEventController) GestureCanceled(reason GestureCancelReason) {
	wasDragging := c.dragging
	c.generation++
	epoch := c.generation
	c.dragging, c.gesture = false, nil
	if wasDragging {
		c.cancel.Emit(epoch, reason)
	}
}
func (c *DragEventController) CapturingPointer() bool { return c.dragging }
func (c *DragEventController) ConnectBegin(fn func(EventContext, DragInfo)) signal.Handle {
	return c.begin.Connect(func(n inputNotification, info DragInfo) {
		if n.valid() {
			fn(n.ctx, info)
		}
	})
}
func (c *DragEventController) ConnectUpdate(fn func(EventContext, DragInfo)) signal.Handle {
	return c.update.Connect(func(n inputNotification, info DragInfo) {
		if n.valid() {
			fn(n.ctx, info)
		}
	})
}
func (c *DragEventController) ConnectEnd(fn func(EventContext, DragInfo)) signal.Handle {
	return c.end.Connect(func(n inputNotification, info DragInfo) {
		if n.valid() {
			fn(n.ctx, info)
		}
	})
}
func (c *DragEventController) ConnectCanceled(fn func(GestureCancelReason)) signal.Handle {
	return c.cancel.Connect(func(epoch uint64, reason GestureCancelReason) {
		if c.generation == epoch {
			fn(reason)
		}
	})
}
func (c *DragEventController) HandleEvent(ctx EventContext) {
	e, ok := ctx.Event().(events.PointerEvent)
	if !ok {
		return
	}
	switch e.EventType {
	case events.PointerDown:
		if !pointerMatchesButton(e, c.button) {
			return
		}
		position, ok := ctx.Position()
		if !ok {
			return
		}
		c.generation++
		c.startType, c.startID, c.startButton = e.PointerType, e.ID, e.Button
		c.startTimestamp = e.Timestamp
		c.start, c.startWindow, c.startModifiers, c.startButtons = position, e.Position, e.Modifiers, e.Buttons
		if g := JoinGesture(ctx); g != nil {
			c.gesture = g
			if c.threshold == 0 {
				g.Claim()
			}
			return
		}
		c.dragging = true
		c.begin.Emit(c.notification(ctx), c.startInfo())
	case events.PointerMove:
		if c.gesture != nil && !c.dragging && gestureMoved(e.Position, c.startWindow, c.threshold) {
			c.gesture.Claim()
			return
		}
		if c.dragging {
			if position, ok := ctx.Position(); ok {
				c.emitUpdate(ctx, position, e)
			}
		}
	case events.PointerCancel:
		c.Reset()
	case events.PointerUp:
		if !pointerMatchesButton(e, c.button) {
			return
		}
		if c.gesture != nil && !c.dragging {
			c.gesture.Reject()
			return
		}
		if !c.dragging {
			return
		}
		position, ok := ctx.Position()
		if !ok {
			return
		}
		n := c.notification(ctx)
		c.dragging, c.gesture = false, nil
		c.end.Emit(n, DragInfo{Timestamp: e.Timestamp, PointerType: e.PointerType, ID: e.ID, Position: position, Button: c.startButton, Buttons: e.Buttons, Modifiers: e.Modifiers})
	}
}
func (c *DragEventController) HandleCrossing(ctx CrossingContext) {}
