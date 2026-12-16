package mobile

import (
	"fmt"
	"image"
	"math"
	"sync"
	"time"

	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/platform/common"
	"github.com/golang-gui/goui/platform/events"
)

// Window adopts the single content host provided by the mobile OS. Its lifetime
// is independent of Activity/Scene attachment and native drawing targets. Calls
// are confined to the native UI thread after startup. Native ingress revokes
// target leases and delivers observations on that same thread.
type Window struct {
	loop                                         *EventLoop
	handler                                      events.EventHandler
	native                                       Host
	source                                       *Source
	target                                       *surfaceTarget
	state                                        common.SurfaceState
	size                                         events.SizeEvent
	scaleOverride                                float32
	visible, destroyed, paintDirty, paintPending bool
	paintEpoch                                   uint64
	targetLost                                   signal.Signal0
}

// Host is the Go platform adapter. No native window protocol crosses this interface.
type Host interface {
	SetVisible(bool) error
	Close()
}

// PaintHost supplies native one-shot frame opportunities on the UI thread.
// CancelPaint cancels demand, retaining any reusable native scheduling resource.
type PaintHost interface {
	SchedulePaint(func(time.Time))
	CancelPaint()
}

// NewWindow creates the core adapter without requesting geometry or visibility.
// The system supplies geometry later through Source. Calls after preparation
// belong to the native UI thread.
func NewWindow(loop *EventLoop, handler events.EventHandler, host Host) (*Window, error) {
	if loop == nil {
		return nil, fmt.Errorf("mobile: event loop is nil")
	}
	if host == nil {
		return nil, fmt.Errorf("mobile: nil platform adapter")
	}
	w := &Window{loop: loop, handler: handler, native: host, paintDirty: true, scaleOverride: common.GetPreferScale()}
	w.source = &Source{window: w}
	return w, nil
}

// SetEventHandler finishes system-host delivery before native observations are
// bound. A factory that destroyed the adapter cannot install another handler.
func (w *Window) SetEventHandler(handler events.EventHandler) {
	if !w.destroyed {
		w.handler = handler
	}
}

// Destroyed lets the platform reject a delayed bind after a delivery callback.
func (w *Window) Destroyed() bool { return w.destroyed }

func (*Window) Parent() common.Window         { return nil }
func (*Window) SetParent(common.Window) error { return common.ErrUnsupported }
func (*Window) Title() string                 { return "" }
func (*Window) SetTitle(string) error         { return common.ErrUnsupported }
func (*Window) Transparent() bool             { return false }

func (w *Window) SurfaceState() common.SurfaceState {
	s := w.state
	s.Ready = !w.destroyed && w.target != nil && w.target.ready()
	return s
}
func (w *Window) NativeHandle() uintptr {
	if !w.SurfaceState().Ready {
		return 0
	}
	return w.target.handle
}

// AcquireTarget borrows the current target until Release. Native revocation
// rejects new borrowers immediately and waits for existing borrowers, without
// waiting for GOUI event dispatch. Finish painting before destroying Window.
func (w *Window) AcquireTarget() (common.NativeTarget, error) {
	if w.destroyed || w.target == nil {
		return nil, common.ErrUnavailable
	}
	target := w.target
	if !target.users.TryRLock() {
		return nil, common.ErrUnavailable
	}
	if !target.ready() {
		target.users.RUnlock()
		return nil, common.ErrUnavailable
	}
	return &targetLease{target: target}, nil
}

type targetLease struct{ target *surfaceTarget }

func (l *targetLease) NativeHandle() uintptr {
	if l.target == nil {
		return 0
	}
	return l.target.handle
}
func (l *targetLease) Generation() uint64 {
	if l.target == nil {
		return 0
	}
	return l.target.generation
}
func (l *targetLease) Release() {
	if l.target != nil {
		target := l.target
		l.target = nil
		target.users.RUnlock()
	}
}
func (w *Window) Show() error {
	if w.destroyed {
		return common.ErrUnavailable
	}
	return w.native.SetVisible(true)
}
func (w *Window) Hide() error {
	if w.destroyed {
		return common.ErrUnavailable
	}
	return w.native.SetVisible(false)
}
func (w *Window) RequestClose() error {
	if w.destroyed {
		return common.ErrUnavailable
	}
	w.loop.Post(func() { w.emit(events.CloseEvent{}) })
	return nil
}
func (w *Window) Destroy() {
	if w.destroyed {
		return
	}
	w.destroyed = true
	w.cancelPaint()
	if w.target != nil {
		w.target.revoke()
		w.target = nil
		w.targetLost.Emit()
	}
	if w.source != nil {
		w.source.Close()
	}
	w.native.Close()
	w.paintDirty, w.paintPending = false, false
	if w.handler != nil {
		w.handler(events.DestroyEvent{})
	}
	w.handler = nil
}

func (w *Window) RequestPaint() error {
	if w.destroyed {
		return common.ErrUnavailable
	}
	w.paintDirty = true
	if w.paintPending || !w.visible || !w.SurfaceState().Ready {
		return nil
	}
	w.paintPending = true
	generation, epoch := w.state.Generation, w.paintEpoch
	paint := func(at time.Time) {
		if epoch != w.paintEpoch {
			return
		}
		w.paintPending = false
		if w.destroyed {
			return
		}
		if generation != w.state.Generation {
			w.RequestPaint()
			return
		}
		if !w.visible || !w.SurfaceState().Ready {
			return
		}
		if w.paintDirty {
			w.paintDirty = false
			w.emit(events.PaintEvent{FrameTime: at})
		}
	}
	if host, ok := w.native.(PaintHost); ok {
		host.SchedulePaint(paint)
	} else {
		w.loop.Post(func() { paint(time.Time{}) })
	}
	return nil
}

func (w *Window) cancelPaint() {
	w.paintEpoch++
	w.paintPending = false
	if host, ok := w.native.(PaintHost); ok {
		host.CancelPaint()
	}
}

func (w *Window) Draw(img image.Image) error {
	if w.destroyed || !w.visible || w.target == nil {
		return common.ErrUnavailable
	}
	if img == nil || img.Bounds().Dx() != int(w.size.PixelWidth) || img.Bounds().Dy() != int(w.size.PixelHeight) {
		return common.ErrUnavailable
	}
	return w.target.draw(img)
}

func (w *Window) attach(target *surfaceTarget, width, height int32, scale float32) {
	if w.destroyed || !target.ready() || target.generation <= w.state.Generation {
		return
	}
	if width <= 0 || height <= 0 || scale <= 0 || math.IsNaN(float64(scale)) || math.IsInf(float64(scale), 0) {
		target.revoke()
		return
	}
	if override := w.scaleOverride; override > 0 {
		scale = override
	}
	if w.target != nil {
		w.targetLost.Emit()
	}
	w.target, w.state = target, common.SurfaceState{Ready: true, Generation: target.generation}
	w.size = events.SizeEvent{Width: float32(width) / scale, Height: float32(height) / scale, PixelWidth: float32(width), PixelHeight: float32(height)}
	w.emit(events.SurfaceEvent{State: w.SurfaceState()})
	if w.destroyed {
		return
	}
	w.emit(w.size)
	if !w.destroyed {
		w.RequestPaint()
	}
}
func (w *Window) detach(target *surfaceTarget) {
	if w.destroyed || w.target != target {
		return
	}
	w.cancelPaint()
	w.target = nil
	w.state.Ready = false
	w.targetLost.Emit()
	w.paintDirty = true
	w.emit(events.SurfaceEvent{State: w.state})
}
func (w *Window) setVisible(visible bool) {
	if w.destroyed || w.visible == visible {
		return
	}
	if !visible {
		w.cancelPaint()
	}
	w.visible = visible
	w.emit(events.VisibilityEvent{Visible: visible})
	if !w.destroyed && visible {
		w.RequestPaint()
	}
}
func (w *Window) emit(event events.Event) {
	if !w.destroyed && w.handler != nil {
		w.handler(event)
	}
}

// A lease protects native lifetime, independently of event-loop responsiveness.
// Native destruction waits only for a present already in progress. present must
// not synchronously wait for the system UI thread or retain Go image storage.
type surfaceTarget struct {
	mu         sync.Mutex
	users      sync.RWMutex
	handle     uintptr
	generation uint64
	alive      bool
	present    func(image.Image) error
}

func (t *surfaceTarget) ready() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.alive && t.handle != 0
}
func (t *surfaceTarget) revoke() {
	t.mu.Lock()
	t.alive = false
	t.mu.Unlock()
	t.users.Lock()
	t.users.Unlock()
}
func (t *surfaceTarget) draw(img image.Image) error {
	if !t.users.TryRLock() {
		return common.ErrUnavailable
	}
	defer t.users.RUnlock()
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.alive {
		return common.ErrUnavailable
	}
	return t.present(img)
}

var _ common.Window = (*Window)(nil)
