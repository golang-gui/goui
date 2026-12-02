package mobile

import (
	"image"
	"slices"
	"sync"

	"github.com/golang-gui/goui/platform/events"
)

// Source delivers platform observations on the native UI thread. Target
// revocation also rejects native access before a queued observation is delivered.
// Platform adapters own native objects, callbacks, geometry and presentation.
type Source struct {
	window     *Window
	mu         sync.Mutex
	current    *surfaceTarget
	generation uint64
	closed     bool
}

// Source returns the platform's native-observation sink.
func (w *Window) Source() *Source { return w.source }

// Attach publishes a fresh drawing target. Present must not wait for native UI.
func (s *Source) Attach(handle uintptr, generation uint64, width, height int32, scale float32, present func(image.Image) error) {
	s.mu.Lock()
	if s.closed || handle == 0 || generation <= s.generation {
		s.mu.Unlock()
		return
	}
	if s.current != nil {
		s.current.revoke()
	}
	target := &surfaceTarget{handle: handle, generation: generation, alive: true, present: present}
	s.current = target
	s.generation = generation
	s.mu.Unlock()
	s.window.loop.Deliver(func() { s.window.attach(target, width, height, scale) })
}

// Revoke rejects new borrowers and drains existing work before native release.
func (s *Source) Revoke() {
	s.mu.Lock()
	target := s.current
	if target != nil {
		target.revoke()
		s.current = nil
	}
	s.mu.Unlock()
	if target != nil {
		s.window.loop.Deliver(func() { s.window.detach(target) })
	}
}

func (s *Source) Visible(value bool) { s.window.loop.Deliver(func() { s.window.setVisible(value) }) }
func (s *Source) Focused(value bool) {
	s.window.loop.Deliver(func() { s.window.emit(events.FocusEvent{Focused: value}) })
}

// Redraw completes a required native redraw inline on the UI thread. It must
// never wait for work posted to that same thread.
func (s *Source) Redraw() {
	s.window.loop.Deliver(func() {
		w := s.window
		if !w.destroyed && w.visible && w.SurfaceState().Ready {
			w.cancelPaint()
			w.paintDirty = false
			w.emit(events.PaintEvent{})
		}
	})
}

// Close permanently stops native observations before disconnecting the adapter.
func (s *Source) Close() {
	s.mu.Lock()
	s.closed = true
	if s.current != nil {
		s.current.revoke()
		s.current = nil
	}
	s.mu.Unlock()
}

// Pointer delivers a native pointer value without depending on a drawing target.
// The adapter must stop delivery when its native stream or host is replaced.
func (s *Source) Pointer(event events.PointerEvent) {
	s.window.loop.Deliver(func() { s.window.emit(event) })
}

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
func (t *Touches) Cancel() []events.PointerEvent {
	all := make([]events.PointerEvent, 0, len(t.active))
	for _, e := range t.active {
		e.EventType = events.PointerCancel
		all = append(all, e)
	}
	clear(t.active)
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
