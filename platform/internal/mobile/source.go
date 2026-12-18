package mobile

import (
	"image"
	"sync"

	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/internal/input"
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

// ConnectTargetLost releases cached native bindings on the owning thread
// after leases drain and before GUI callbacks can use a replacement target.
// Off-thread consumers must release their binding at the end of each frame.
func (s *Source) ConnectTargetLost(fn func()) signal.Handle {
	if !s.window.loop.current() {
		return nil
	}
	return s.window.targetLost.Connect(fn)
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

// InputPanelChanged reports an updated window observation, not an input action.
func (s *Source) InputPanelChanged() {
	s.window.loop.Deliver(func() { s.window.emit(events.InputPanelEvent{}) })
}

// SafeAreaChanged invalidates an observation owned by the platform adapter.
// It adds no safe-area capability to the shared logical Window.
func (s *Source) SafeAreaChanged() {
	s.window.loop.Deliver(func() { s.window.emit(events.SafeAreaEvent{}) })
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

// Touches is the shared native contact tracker.
type Touches = input.Touches

// PointerFrame delivers one native sample atomically to gesture recognition.
func (s *Source) PointerFrame(e events.PointerFrameEvent) {
	s.window.loop.Deliver(func() { s.window.emit(e) })
}

// EditMenu delivers the action inline on the native UI thread to preserve
// the system's user-initiated paste context.
func (s *Source) EditMenu(event events.EditMenuEvent) {
	s.window.loop.Deliver(func() { s.window.emit(event) })
}

// Key forwards a native hardware or IME-generated key through the same window.
func (s *Source) Key(event events.KeyEvent) {
	s.window.loop.Deliver(func() { s.window.emit(event) })
}
