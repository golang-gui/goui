package input

import (
	"slices"
	"time"

	"github.com/golang-gui/goui/platform/events"
)

// Touches maps native contact identities to host-local IDs. It is confined to
// the native UI thread. IDs are never reused during this tracker's lifetime.
type Touches struct {
	next   events.PointerID
	active map[uint64]events.PointerEvent
}

// Update records a native contact before callbacks can reenter the adapter.
// Unknown continuation events and duplicate presses are ignored.
func (t *Touches) Update(key uint64, e events.PointerEvent) (events.PointerEvent, bool) {
	old, exists := t.active[key]
	if e.EventType == events.PointerDown {
		if exists {
			return e, false
		}
		if t.active == nil {
			t.active = make(map[uint64]events.PointerEvent)
		}
		t.next++
		e.ID = t.next
	} else {
		if !exists {
			return e, false
		}
		e.ID = old.ID
	}
	e.PointerType, e.Button, e.Buttons = events.PointerTypeTouch, events.PointerButtonNone, 0
	if e.EventType == events.PointerUp || e.EventType == events.PointerCancel {
		delete(t.active, key)
	} else {
		t.active[key] = e
	}
	return e, true
}

// Cancel forgets all contacts before returning terminal values for delivery.
func (t *Touches) Cancel() []events.PointerEvent { return t.CancelMatching(nil) }

// CancelMatching revokes native contacts selected by their private backend key.
func (t *Touches) CancelMatching(match func(uint64) bool) []events.PointerEvent {
	all := make([]events.PointerEvent, 0, len(t.active))
	for key, e := range t.active {
		if match != nil && !match(key) {
			continue
		}
		delete(t.active, key)
		e.EventType = events.PointerCancel
		e.Timestamp = 0
		all = append(all, e)
	}
	slices.SortFunc(all, func(a, b events.PointerEvent) int {
		if a.ID < b.ID {
			return -1
		}
		if a.ID > b.ID {
			return 1
		}
		return 0
	})
	return all
}

// CancelOne ends a native contact whose stream was revoked without an Up.
func (t *Touches) CancelOne(key uint64) (events.PointerEvent, bool) {
	e, ok := t.active[key]
	if !ok {
		return e, false
	}
	e.EventType = events.PointerCancel
	e.Timestamp = 0
	delete(t.active, key)
	return e, true
}

// Len reports the number of active native contacts.
func (t *Touches) Len() int { return len(t.active) }

// MillisecondClock unwraps a native 32-bit millisecond clock. The caller owns
// one instance per native clock stream on the UI thread. Out-of-order samples
// keep their original relative time rather than becoming processing-time data.
type MillisecondClock struct {
	initialized bool
	last        uint32
	elapsed     time.Duration
}

func (c *MillisecondClock) Timestamp(value uint32) time.Duration {
	if !c.initialized {
		c.initialized, c.last = true, value
		c.elapsed = (time.Duration(value) + 1<<32) * time.Millisecond
		return c.elapsed
	}
	delta := time.Duration(int32(value-c.last)) * time.Millisecond
	c.last, c.elapsed = value, c.elapsed+delta
	return c.elapsed
}
