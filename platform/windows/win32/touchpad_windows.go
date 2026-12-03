package win32

import (
	"fmt"
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"github.com/goexlib/cgo"
	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/common"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/windows/sdk/com"
	dm "github.com/golang-gui/goui/platform/windows/sdk/directmanipulation"
	"github.com/golang-gui/goui/platform/windows/sdk/winapi"
)

// A manual-update viewport recognizes precision-touchpad input only. Windows
// owns its inertia; no GUI velocity estimator sees these as pointer contacts.
// The window and every COM call belong to the window's STA thread. HWND-based
// AddEventHandler marshals notifications back to that thread.
type touchpadInput struct {
	window                         *Window
	manager                        *dm.Manager
	updates                        *dm.UpdateManager
	viewport                       *dm.Viewport
	handler                        *touchpadHandler
	cookie                         uint32
	registered, activated          bool
	updating, animating, resetting bool
	blocked                        bool // discard the canceled/finished native tail until a new contact
	width, height                  float32
	position                       geometry.Point
	scale                          float32
	x, y, zoom                     float32
	scrolling, momentum, pinching  bool
	gestureID                      uint64
	revision                       uint64
}

type touchpadHandler struct {
	viewport    com.Unknown
	interaction com.Unknown
	refs        atomic.Int32
	pin         runtime.Pinner
	owner       *touchpadInput
}

var touchpadHandlerRoots sync.Map // each interface address -> pinned controlling object
var touchpadViewportClass = dm.ViewportEventHandlerClass{
	UnknownClass: com.UnknownClass{
		QueryInterface: cgo.Symbol(syscall.NewCallback(touchpadQueryInterface)),
		AddRef:         cgo.Symbol(syscall.NewCallback(touchpadAddRef)),
		Release:        cgo.Symbol(syscall.NewCallback(touchpadRelease)),
	},
	OnViewportStatusChanged: cgo.Symbol(syscall.NewCallback(touchpadStatusChanged)),
	OnViewportUpdated:       cgo.Symbol(syscall.NewCallback(func(uintptr, uintptr) uintptr { return 0 })),
	OnContentUpdated:        cgo.Symbol(syscall.NewCallback(touchpadContentUpdated)),
}
var touchpadInteractionClass = dm.InteractionEventHandlerClass{
	UnknownClass:  touchpadViewportClass.UnknownClass,
	OnInteraction: cgo.Symbol(syscall.NewCallback(touchpadInteraction)),
}

func newTouchpadHandler(owner *touchpadInput) *touchpadHandler {
	h := &touchpadHandler{owner: owner}
	h.viewport.Class = cgo.Pointer(&touchpadViewportClass)
	h.interaction.Class = cgo.Pointer(&touchpadInteractionClass)
	h.refs.Store(1)
	h.pin.Pin(h)
	touchpadHandlerRoots.Store(uintptr(unsafe.Pointer(&h.viewport)), h)
	touchpadHandlerRoots.Store(uintptr(unsafe.Pointer(&h.interaction)), h)
	return h
}

func touchpadHandlerAt(this uintptr) *touchpadHandler {
	h, _ := touchpadHandlerRoots.Load(this)
	if h == nil {
		return nil
	}
	return h.(*touchpadHandler)
}
func touchpadQueryInterface(this uintptr, iid *com.IID, out *unsafe.Pointer) uintptr {
	if iid == nil || out == nil {
		return oleResult(com.E_POINTER)
	}
	*out = nil
	h := touchpadHandlerAt(this)
	if h == nil {
		return oleResult(com.E_NOINTERFACE)
	}
	switch *iid {
	case com.IID_IUnknown, dm.IID_IDirectManipulationViewportEventHandler:
		*out = unsafe.Pointer(&h.viewport)
	case dm.IID_IDirectManipulationInteractionEventHandler:
		*out = unsafe.Pointer(&h.interaction)
	default:
		return oleResult(com.E_NOINTERFACE)
	}
	h.refs.Add(1)
	return 0
}
func touchpadAddRef(this uintptr) uintptr {
	if h := touchpadHandlerAt(this); h != nil {
		return uintptr(h.refs.Add(1))
	}
	return 0
}
func touchpadRelease(this uintptr) uintptr {
	h := touchpadHandlerAt(this)
	if h == nil {
		return 0
	}
	n := h.refs.Add(-1)
	if n == 0 {
		touchpadHandlerRoots.Delete(uintptr(unsafe.Pointer(&h.viewport)))
		touchpadHandlerRoots.Delete(uintptr(unsafe.Pointer(&h.interaction)))
		h.pin.Unpin()
	}
	return uintptr(n)
}
func touchpadStatusChanged(this, viewport, current, previous uintptr) uintptr {
	if h := touchpadHandlerAt(this); h != nil && h.owner != nil {
		h.owner.status(dm.Status(current), dm.Status(previous))
	}
	return 0
}
func touchpadContentUpdated(this, viewport uintptr, content *dm.Content) uintptr {
	if h := touchpadHandlerAt(this); h != nil && h.owner != nil {
		s := h.owner
		var matrix [6]float32
		hr := content.GetContentTransform(&matrix)
		if hr.Failed() {
			s.cancel()
			return oleResult(hr)
		}
		s.content(matrix)
	}
	return 0
}
func touchpadInteraction(this, viewport, interaction uintptr) uintptr {
	if h := touchpadHandlerAt(this); h != nil && h.owner != nil {
		s := h.owner
		switch dm.InteractionType(interaction) {
		case dm.DIRECTMANIPULATION_INTERACTION_BEGIN:
			s.animating = true
			s.requestFrame()
		case dm.DIRECTMANIPULATION_INTERACTION_END:
			s.animating = false
		}
	}
	return 0
}

func newTouchpadInput(w *Window) (s *touchpadInput, err error) {
	s = &touchpadInput{window: w, scale: w.scale, zoom: 1}
	success := false
	defer func() {
		if !success {
			s.destroy()
			s = nil
		}
	}()
	var hr com.HRESULT
	s.manager, hr = com.CreateInstance[dm.Manager](dm.CLSID_DirectManipulationManager, nil, com.CLSCTX_INPROC_SERVER, dm.IID_IDirectManipulationManager)
	if hr.Failed() {
		err = fmt.Errorf("touchpad create manager: %w", hr)
		return
	}
	s.updates, hr = s.manager.GetUpdateManager()
	if hr.Failed() {
		err = fmt.Errorf("touchpad get update manager: %w", hr)
		return
	}
	s.viewport, hr = s.manager.CreateViewport(w.hwnd)
	if hr.Failed() {
		err = fmt.Errorf("touchpad create viewport: %w", hr)
		return
	}
	config := dm.DIRECTMANIPULATION_CONFIGURATION_INTERACTION | dm.DIRECTMANIPULATION_CONFIGURATION_TRANSLATION_X | dm.DIRECTMANIPULATION_CONFIGURATION_TRANSLATION_Y | dm.DIRECTMANIPULATION_CONFIGURATION_TRANSLATION_INERTIA | dm.DIRECTMANIPULATION_CONFIGURATION_RAILS_X | dm.DIRECTMANIPULATION_CONFIGURATION_RAILS_Y | dm.DIRECTMANIPULATION_CONFIGURATION_SCALING
	if result := s.viewport.ActivateConfiguration(config); result.Failed() {
		err = fmt.Errorf("touchpad activate configuration: %w", result)
		return
	}
	if result := s.viewport.SetViewportOptions(dm.DIRECTMANIPULATION_VIEWPORT_OPTIONS_MANUALUPDATE); result.Failed() {
		err = fmt.Errorf("touchpad set viewport options: %w", result)
		return
	}
	var rect winapi.RECT
	if err = winapi.GetClientRect(w.hwnd, &rect); err != nil {
		err = fmt.Errorf("touchpad read client rect: %w", err)
		return
	}
	if rect.Right <= 0 || rect.Bottom <= 0 {
		err = fmt.Errorf("touchpad read client rect: empty client geometry")
		return
	}
	s.width, s.height = float32(rect.Right), float32(rect.Bottom)
	if result := s.viewport.SetViewportRect(&rect); result.Failed() {
		err = fmt.Errorf("touchpad set viewport rect: %w", result)
		return
	}
	s.handler = newTouchpadHandler(s)
	s.cookie, hr = s.viewport.AddEventHandler(w.hwnd, unsafe.Pointer(&s.handler.viewport))
	if hr.Failed() {
		err = fmt.Errorf("touchpad add event handler: %w", hr)
		return
	}
	s.registered = true
	if result := s.manager.Activate(w.hwnd); result.Failed() {
		err = fmt.Errorf("touchpad activate manager: %w", result)
		return
	}
	s.activated = true
	if w.closed || w.hwnd == 0 {
		err = common.ErrUnavailable
		return
	}
	if result := s.viewport.Enable(); result.Failed() {
		err = fmt.Errorf("touchpad enable viewport: %w", result)
		return
	}
	if w.closed || w.hwnd == 0 {
		err = common.ErrUnavailable
		return
	}
	if result := s.updates.Update(); result.Failed() {
		err = fmt.Errorf("touchpad initial update: %w", result)
		return
	}
	if w.closed || w.hwnd == 0 {
		err = common.ErrUnavailable
		return
	}
	success = true
	return
}

func (w *Window) handleTouchpadHitTest(id uint32) bool {
	var kind uint32
	if !winapi.GetPointerType(id, &kind) || kind != winapi.PT_TOUCHPAD {
		return false
	}
	s := w.touchpad
	if s == nil {
		return false
	}
	var point winapi.POINT
	if winapi.GetCursorPos(&point) == winapi.FALSE || winapi.ScreenToClient(w.hwnd, &point) == winapi.FALSE {
		return false
	}
	// Native touchpad scrolling follows the cursor position at contact start.
	// Store it before SetContact, which may synchronously start notifications.
	if s.momentum || !s.scrolling && !s.pinching {
		s.position = w.logicalPoint(geometry.Point{X: float32(point.X), Y: float32(point.Y)})
		s.scale = w.scale
	}
	viewport := s.viewport
	s.blocked = false
	viewport.AddRef()
	defer viewport.Release()
	if viewport.SetContact(id).Failed() {
		return false
	}
	if s.window == w && !w.closed {
		s.animating = true
		s.requestFrame()
	}
	// SetContact transfers this touchpad sequence to Direct Manipulation. Keep
	// ordinary WM_MOUSEWHEEL/HWHEEL delivery intact; never suppress other devices.
	return true
}

func (s *touchpadInput) requestFrame() {
	if s.window != nil && s.animating {
		_ = s.window.RequestPaint()
	}
}
func (s *touchpadInput) update() {
	if s.window == nil || !s.animating || s.updating {
		return
	}
	s.updating = true
	defer func() { s.updating = false }()
	updates := s.updates
	updates.AddRef()
	defer updates.Release()
	if updates.Update().Failed() {
		s.cancel()
		return
	}
	s.requestFrame()
}

func (s *touchpadInput) wheel(dx, dy float32, phase, momentum events.ScrollPhase) {
	if w := s.window; w != nil && !w.closed {
		w.onEvent(events.WheelEvent{Position: s.position, DeltaX: dx, DeltaY: dy, Mode: events.WheelDeltaPixel, Continuity: events.WheelContinuityContinuous, Phase: phase, MomentumPhase: momentum, Modifiers: keyModifiers(winapi.GetKeyState)})
	}
}
func (s *touchpadInput) gesture(phase events.GesturePhase, scale float32) {
	if w := s.window; w != nil && !w.closed {
		w.onEvent(events.NativeGestureEvent{Source: events.GestureSourceTouchpad, ID: s.gestureID | 1<<63, Phase: phase, Position: s.position, Scale: scale, Modifiers: keyModifiers(winapi.GetKeyState)})
	}
}
func (s *touchpadInput) finish(cancel bool) {
	s.revision++
	scrolling, momentum, pinching := s.scrolling, s.momentum, s.pinching
	s.scrolling, s.momentum, s.pinching = false, false, false
	if scrolling {
		phase := events.ScrollEnd
		if cancel {
			phase = events.ScrollCancel
		}
		if momentum {
			s.wheel(0, 0, events.ScrollNone, phase)
		} else {
			s.wheel(0, 0, phase, events.ScrollNone)
		}
	}
	if pinching {
		phase := events.GestureEnd
		if cancel {
			phase = events.GestureCancel
		}
		s.gesture(phase, 1)
	}
}
func (s *touchpadInput) status(current, previous dm.Status) {
	if s.resetting {
		if current == dm.DIRECTMANIPULATION_READY {
			s.resetting = false
		}
		return
	}
	switch current {
	case dm.DIRECTMANIPULATION_RUNNING:
		s.blocked = false
		if previous == dm.DIRECTMANIPULATION_INERTIA {
			s.finish(false)
		}
	case dm.DIRECTMANIPULATION_INERTIA:
		if s.pinching {
			s.blocked = true
			s.finish(false)
			return
		}
		if s.scrolling && !s.momentum {
			s.momentum = true
			s.wheel(0, 0, events.ScrollEnd, events.ScrollBegin)
		}
	case dm.DIRECTMANIPULATION_READY:
		s.animating = false
		s.blocked = true
		revision := s.revision + 1
		s.finish(false)
		if s.window == nil || s.revision != revision {
			return
		}
		s.reset()
	case dm.DIRECTMANIPULATION_DISABLED, dm.DIRECTMANIPULATION_SUSPENDED:
		s.animating = false
		s.finish(true)
	}
}
func (s *touchpadInput) reset() {
	if s.viewport == nil {
		return
	}
	moved := s.x != 0 || s.y != 0 || s.zoom != 1
	s.x, s.y, s.zoom = 0, 0, 1
	if !moved {
		return
	}
	// Identity restoration is native housekeeping, not user displacement.
	s.resetting = true
	viewport := s.viewport
	viewport.AddRef()
	defer viewport.Release()
	if viewport.ZoomToRect(0, 0, s.width, s.height, false).Failed() {
		s.cancel()
	}
}
func (s *touchpadInput) content(matrix [6]float32) {
	if s.window == nil || s.resetting || s.blocked {
		return
	}
	for _, v := range matrix {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			s.cancel()
			return
		}
	}
	scale := s.scale
	if scale <= 0 || matrix[0] <= 0 {
		s.cancel()
		return
	}
	x, y, zoom := matrix[4]/scale, matrix[5]/scale, matrix[0]
	dx, dy, factor := x-s.x, y-s.y, zoom/s.zoom
	s.x, s.y, s.zoom = x, y, zoom
	if s.pinching || math.Abs(float64(zoom-1)) > 1e-5 {
		if s.momentum {
			return
		}
		if !s.pinching {
			revision := s.revision + 1
			s.finish(true)
			if s.window == nil || s.revision != revision {
				return
			}
			s.pinching = true
			s.gestureID++
			revision = s.revision
			s.gesture(events.GestureBegin, 1)
			if s.window == nil || s.revision != revision {
				return
			}
		}
		s.gesture(events.GestureUpdate, factor)
		return
	}
	if dx == 0 && dy == 0 {
		return
	}
	phase, momentum := events.ScrollUpdate, events.ScrollNone
	if !s.scrolling {
		s.scrolling = true
		phase = events.ScrollBegin
	}
	if s.momentum {
		phase, momentum = events.ScrollNone, events.ScrollUpdate
	}
	// Direct Manipulation transforms content in the finger direction; WheelEvent
	// expresses the corresponding viewport offset direction.
	s.wheel(-dx, -dy, phase, momentum)
}
func (s *touchpadInput) cancel() {
	s.animating = false
	s.blocked = true
	revision := s.revision + 1
	s.finish(true)
	if s.window == nil || s.viewport == nil || s.revision != revision {
		return
	}
	viewport := s.viewport
	viewport.AddRef()
	defer viewport.Release()
	s.resetting = true
	_ = viewport.Stop()
	if s.window != nil {
		s.resetting = false
		s.reset()
	}
}
func (s *touchpadInput) resize(width, height, scale float32) {
	if s.window == nil || width <= 0 || height <= 0 {
		return
	}
	if width == s.width && height == s.height && scale == s.scale {
		return
	}
	revision := s.revision + 1
	s.cancel()
	if s.window == nil || s.revision != revision {
		return
	}
	s.width, s.height, s.scale = width, height, scale
	rect := winapi.RECT{Right: int32(width), Bottom: int32(height)}
	if s.viewport.SetViewportRect(&rect).Failed() {
		s.destroy()
	}
}
func (s *touchpadInput) destroy() {
	s.animating = false
	w := s.window
	s.window = nil
	if w != nil && w.touchpad == s {
		w.touchpad = nil
	}
	if s.handler != nil {
		s.handler.owner = nil
	}
	if s.viewport != nil {
		_ = s.viewport.Disable()
		if s.registered {
			_ = s.viewport.RemoveEventHandler(s.cookie)
			s.registered = false
		}
		_ = s.viewport.Abandon()
		s.viewport.Release()
		s.viewport = nil
	}
	if s.manager != nil {
		if s.activated && w != nil {
			_ = s.manager.Deactivate(w.hwnd)
		}
		s.manager.Release()
		s.manager = nil
	}
	if s.updates != nil {
		s.updates.Release()
		s.updates = nil
	}
	if s.handler != nil {
		touchpadRelease(uintptr(unsafe.Pointer(&s.handler.viewport)))
		s.handler = nil
	}
}
