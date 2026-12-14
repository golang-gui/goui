package gui

import (
	"math"
	"slices"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/platform/events"
)

// TransformOperations selects which changes can recognize and update a gesture.
type TransformOperations uint8

const (
	TransformPan TransformOperations = 1 << iota
	TransformScale
	TransformRotate
	TransformAll = TransformPan | TransformScale | TransformRotate
)

type TransformSource = events.GestureSource

const (
	TransformSystem   = events.GestureSourceSystem
	TransformTouch    = events.GestureSourceTouch
	TransformTouchpad = events.GestureSourceTouchpad
)

// TransformInfo reports a similarity transform from this gesture's beginning.
// Position is the current widget-local focal point; Translation is accumulated
// host-local DIP, Scale starts at 1, and Rotation is continuous clockwise degrees.
// Rotation accumulates through complete turns without wrapping.
// Touches is zero for an indirect gesture with an unknown native contact count.
type TransformInfo struct {
	Position        geometry.Point
	Translation     geometry.Point
	Scale, Rotation float32
	Touches         int
	Source          TransformSource
	Modifiers       events.Modifiers
}
type transformContact struct {
	participation       *GestureParticipation
	reference, position geometry.Point
	ending              bool
}

// TransformEventController recognizes simultaneous pan, pinch and rotation.
// It transforms no widget itself. Direct touch defaults to at least two fingers;
// use SetMinTouches(1) for a canvas that also owns one-finger panning.
type TransformEventController struct {
	EventControllerBase
	operations                     TransformOperations
	minTouches                     int
	contacts                       map[PointerID]*transformContact
	native                         *GestureParticipation
	nativeID                       uint64
	context                        *eventContext
	active, stopping               bool
	generation                     uint64
	base, info, pending            TransformInfo
	angleRadians, unwrappedRadians float64
	begin, update, end             signal.Signal2[inputNotification, TransformInfo]
	canceled                       signal.Signal1[GestureCancelReason]
}

func NewTransformEventController() *TransformEventController {
	return &TransformEventController{EventControllerBase: NewEventControllerBase(PhaseBubble), operations: TransformAll, minTouches: 2}
}
func (c *TransformEventController) Operations() TransformOperations { return c.operations }
func (c *TransformEventController) SetOperations(value TransformOperations) {
	value &= TransformAll
	if c.operations != value {
		generation := c.generation
		c.Reset()
		if c.generation == generation+1 {
			c.operations = value
		}
	}
}
func (c *TransformEventController) MinTouches() int { return c.minTouches }
func (c *TransformEventController) SetMinTouches(value int) {
	value = max(1, value)
	if c.minTouches != value {
		generation := c.generation
		c.Reset()
		if c.generation == generation+1 {
			c.minTouches = value
		}
	}
}
func (c *TransformEventController) Active() bool     { return c.active }
func (c *TransformEventController) MultiTouch() bool { return true }
func (c *TransformEventController) ConnectBegin(fn func(EventContext, TransformInfo)) signal.Handle {
	return c.begin.Connect(func(n inputNotification, i TransformInfo) {
		if n.valid() {
			fn(n.ctx, i)
		}
	})
}
func (c *TransformEventController) ConnectUpdate(fn func(EventContext, TransformInfo)) signal.Handle {
	return c.update.Connect(func(n inputNotification, i TransformInfo) {
		if n.valid() {
			fn(n.ctx, i)
		}
	})
}
func (c *TransformEventController) ConnectEnd(fn func(EventContext, TransformInfo)) signal.Handle {
	return c.end.Connect(func(n inputNotification, i TransformInfo) {
		if n.valid() {
			fn(n.ctx, i)
		}
	})
}
func (c *TransformEventController) ConnectCanceled(fn func(GestureCancelReason)) signal.Handle {
	return c.canceled.Connect(fn)
}
func (c *TransformEventController) notification(ctx EventContext) inputNotification {
	generation := c.generation
	return newInputNotification(ctx, func() bool { return c.generation == generation })
}
func (c *TransformEventController) setWidget(Widget) { c.Reset() }
func (c *TransformEventController) Reset()           { c.stop(GestureInterrupted, false, nil) }
func (c *TransformEventController) GestureCanceled(reason GestureCancelReason) {
	c.stop(reason, false, nil)
}
func (c *TransformEventController) stop(reason GestureCancelReason, normal bool, ctx EventContext) {
	if c.stopping {
		return
	}
	c.stopping = true
	active, info := c.active, c.info
	contacts, native := c.contacts, c.native
	c.contacts, c.native, c.context = nil, nil, nil
	c.active = false
	c.generation++
	for _, contact := range contacts {
		contact.participation.Reject()
	}
	native.Reject()
	c.stopping = false
	if active {
		if normal {
			c.end.Emit(c.notification(ctx), info)
		} else {
			c.canceled.Emit(reason)
		}
	}
}
func (c *TransformEventController) GestureAccepted(ctx EventContext) {
	if c.stopping {
		return
	}
	generation := c.generation
	c.info = c.pending
	if !c.active {
		c.active = true
		start := c.info
		start.Translation = geometry.Point{}
		start.Scale = 1
		start.Rotation = 0
		c.begin.Emit(c.notification(ctx), start)
	}
	if c.active && c.generation == generation {
		c.update.Emit(c.notification(ctx), c.info)
	}
}
func (c *TransformEventController) HandleEvent(ctx EventContext) {
	if e, ok := ctx.Event().(events.NativeGestureEvent); ok {
		c.handleNative(ctx, e)
		return
	}
	e, ok := ctx.Event().(events.PointerEvent)
	if !ok || e.PointerType != events.PointerTypeTouch || c.native != nil || c.operations == 0 {
		return
	}
	concrete, ok := ctx.(*eventContext)
	if !ok {
		return
	}
	switch e.EventType {
	case events.PointerDown:
		p := JoinGesture(ctx)
		if p == nil {
			return
		}
		if c.contacts == nil {
			c.generation++
			c.contacts = make(map[PointerID]*transformContact)
			c.info = TransformInfo{Scale: 1}
			c.base = c.info
		}
		// Commit the previous geometry before changing its membership.
		if c.active {
			c.info = c.calculate(ctx)
		}
		c.contacts[e.ID] = &transformContact{participation: p, position: e.Position, reference: e.Position}
		c.rebase()
	case events.PointerMove, events.PointerUp:
		contact := c.contacts[e.ID]
		if contact == nil {
			return
		}
		contact.position = e.Position
		contact.ending = e.EventType == events.PointerUp
	case events.PointerCancel:
		c.Reset()
		return
	default:
		return
	}
	copyContext := *concrete
	c.context = &copyContext
	if concrete.dispatcher.frame == nil {
		c.flush()
	}

}
func (c *TransformEventController) PointerFrameFinished(ctx EventContext) {
	if concrete, ok := ctx.(*eventContext); ok {
		copyContext := *concrete
		c.context = &copyContext
	}
	c.flush()
}
func (c *TransformEventController) rebase() {
	c.base = c.info
	c.angleRadians, c.unwrappedRadians = 0, 0
	for _, p := range c.contacts {
		p.reference = p.position
	}
}
func (c *TransformEventController) calculate(ctx EventContext) TransformInfo {
	count := len(c.contacts)
	info := c.base
	info.Touches = count
	info.Source = TransformTouch
	if count == 0 {
		return info
	}
	var ref, now geometry.Point
	for _, p := range c.contacts {
		ref = ref.Add(p.reference)
		now = now.Add(p.position)
	}
	ref.X /= float32(count)
	ref.Y /= float32(count)
	now.X /= float32(count)
	now.Y /= float32(count)
	if ctx != nil {
		info.Position = widgetLocalPoint(ctx.(*eventContext).current, now)
		if e, ok := ctx.Event().(events.PointerEvent); ok {
			info.Modifiers = e.Modifiers
		}
	}
	if c.operations&TransformPan != 0 {
		info.Translation = c.base.Translation.Add(geometry.Point{X: now.X - ref.X, Y: now.Y - ref.Y})
	}
	var dot, cross, denominator float64
	for _, p := range c.contacts {
		rx, ry := float64(p.reference.X-ref.X), float64(p.reference.Y-ref.Y)
		nx, ny := float64(p.position.X-now.X), float64(p.position.Y-now.Y)
		dot += rx*nx + ry*ny
		cross += rx*ny - ry*nx
		denominator += rx*rx + ry*ry
	}
	if denominator > 1e-8 && math.Hypot(dot, cross) > 1e-8 {
		if c.operations&TransformScale != 0 {
			info.Scale = c.base.Scale * float32(math.Hypot(dot, cross)/denominator)
		}
		angleRadians := math.Atan2(cross, dot)
		deltaRadians := math.Remainder(angleRadians-c.angleRadians, 2*math.Pi)
		c.unwrappedRadians += deltaRadians
		c.angleRadians = angleRadians
		if c.operations&TransformRotate != 0 {
			info.Rotation = c.base.Rotation + float32(c.unwrappedRadians*180/math.Pi)
		}
	} else {
		info.Scale, info.Rotation = c.info.Scale, c.info.Rotation

	}
	return info
}
func (c *TransformEventController) recognized(info TransformInfo) bool {
	if len(c.contacts) < c.minTouches {
		return false
	}
	if c.operations&TransformPan != 0 && gestureMoved(info.Translation, c.base.Translation, gestureTouchDistance) {
		return true
	}
	var radius float64
	for _, p := range c.contacts {
		for _, q := range c.contacts {
			radius = max(radius, math.Hypot(float64(p.reference.X-q.reference.X), float64(p.reference.Y-q.reference.Y))/2)
		}
	}
	if c.operations&TransformScale != 0 && math.Abs(float64(info.Scale/c.base.Scale-1))*radius > float64(gestureTouchDistance) {
		return true
	}
	rotationRadians := float64(info.Rotation-c.base.Rotation) * math.Pi / 180
	return c.operations&TransformRotate != 0 && math.Abs(rotationRadians)*radius > float64(gestureTouchDistance)
}
func (c *TransformEventController) flush() {
	ctx := c.context
	c.context = nil
	if ctx == nil || len(c.contacts) == 0 || c.stopping {
		return
	}
	info := c.calculate(ctx)
	if len(c.contacts) > 1 {
		var first *transformContact
		degenerate := true
		spread := false
		for _, p := range c.contacts {
			if first == nil {
				first = p
				continue
			}
			if p.reference != first.reference {
				degenerate = false
			}
			if p.position != first.position {
				spread = true
			}
		}
		if degenerate && spread {
			c.info = info
			c.rebase()
		}
	}
	c.pending = info
	ending := 0
	var members []*GestureParticipation
	for _, p := range c.contacts {
		if p.ending {
			ending++
		}
		members = append(members, p.participation)
	}
	// Stable ordering prevents map iteration from choosing a different start event.
	slices.SortFunc(members, func(a, b *GestureParticipation) int {
		if a.sequence.event.ID < b.sequence.event.ID {
			return -1
		}
		if a.sequence.event.ID > b.sequence.event.ID {
			return 1
		}
		return 0
	})
	if c.active {
		allWon := true
		for _, p := range members {
			if p.state != gestureWon {
				allWon = false
			}
		}
		if allWon {
			c.info = info
			c.update.Emit(c.notification(ctx), info)
		} else {
			members[0].ClaimTogether(members[1:]...)
		}
	} else if c.recognized(info) {
		members[0].ClaimTogether(members[1:]...)
	}
	if ending > 0 {
		if len(c.contacts)-ending < c.minTouches {
			c.info = info
			c.stop(GestureRejected, true, ctx)
			return
		}
		for id, p := range c.contacts {
			if p.ending {
				p.participation.state = gestureEnded
				delete(c.contacts, id)
			}
		}
		c.info = info
		c.rebase()
	}
}
func (c *TransformEventController) handleNative(ctx EventContext, e events.NativeGestureEvent) {
	switch e.Phase {
	case events.GestureBegin:
		if len(c.contacts) > 0 || c.native != nil || c.operations == 0 {
			return
		}
		c.generation++
		c.native = JoinGesture(ctx)
		if c.native == nil {
			return
		}
		c.nativeID = e.ID
		c.info = TransformInfo{Scale: 1, Source: e.Source, Touches: e.Fingers}
	case events.GestureUpdate:
		if c.native == nil || c.nativeID != e.ID {
			return
		}
		before := c.info
		c.applyNative(ctx, e)
		if c.info.Translation == before.Translation && c.info.Scale == before.Scale && c.info.Rotation == before.Rotation {
			return
		}
		c.pending = c.info
		if c.active {
			c.update.Emit(c.notification(ctx), c.info)
		} else {
			c.native.Claim()
		}

	case events.GestureEnd:
		if c.native != nil && c.nativeID == e.ID {
			generation := c.generation
			before := c.info
			c.applyNative(ctx, e)
			if c.active && (c.info.Translation != before.Translation || c.info.Scale != before.Scale || c.info.Rotation != before.Rotation) {
				c.update.Emit(c.notification(ctx), c.info)
			}
			if c.generation != generation {
				return
			}
			c.stop(GestureRejected, true, ctx)
		}
	case events.GestureCancel:
		if c.native != nil && c.nativeID == e.ID {
			c.Reset()
		}
	}
}

func (c *TransformEventController) applyNative(ctx EventContext, e events.NativeGestureEvent) {
	if c.operations&TransformPan != 0 {
		c.info.Translation = c.info.Translation.Add(e.Delta)
	}
	if c.operations&TransformScale != 0 && e.Scale > 0 && !math.IsInf(float64(e.Scale), 0) && !math.IsNaN(float64(e.Scale)) {
		c.info.Scale *= e.Scale
	}
	if c.operations&TransformRotate != 0 && !math.IsInf(float64(e.Rotation), 0) && !math.IsNaN(float64(e.Rotation)) {
		c.info.Rotation += e.Rotation
	}
	if point, ok := ctx.Position(); ok {
		c.info.Position = point
	}
	c.info.Modifiers = e.Modifiers
	c.info.Touches = e.Fingers
}
