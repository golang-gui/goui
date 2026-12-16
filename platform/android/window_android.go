package android

import (
	"image"
	"sync/atomic"

	"github.com/goexlib/cgo"
	native "github.com/golang-gui/goui/platform/android/libs/android"
	"github.com/golang-gui/goui/platform/android/libs/jni"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/internal/frame"
	"github.com/golang-gui/goui/platform/internal/mobile"
)

// Window owns the logical adapter independently of Activity/target replacement.
type Window struct {
	*mobile.Window
	application   *nativeApplication
	loop          *EventLoop
	visible       atomic.Bool
	choreographer uintptr
	paintToken    uintptr
	paintCallback func()
	paintPacer    frame.Pacer
}

// drawingTarget owns one acquired ANativeWindow. Generation belongs to the
// logical host and must not restart when Android replaces its Activity.
type drawingTarget struct {
	handle        uintptr
	width, height int32
	generation    uint64
}

func newWindow(loop *EventLoop, handler events.EventHandler) (*Window, error) {
	w := &Window{application: &androidApplication, loop: loop}
	base, err := mobile.NewWindow(loop.EventLoop, handler, windowHost{w})
	if err != nil {
		return nil, err
	}
	w.Window = base
	return w, nil
}
func (w *Window) bind() {
	w.loop.Post(func() {
		if w.Destroyed() {
			return
		}
		h := w.application
		h.bound = w
		if a := h.activity; a != nil {
			h.queueSafeArea(a)
		}
		h.publishTarget()
		if w.Destroyed() || h.bound != w {
			return
		}
		h.applyVisibility()
		if !w.Destroyed() && h.bound == w && h.activity != nil {
			w.Source().Focused(h.activity.focused)
		}
	})
}

type windowHost struct{ window *Window }

func (a windowHost) SetVisible(value bool) error {
	w := a.window
	w.visible.Store(value)
	w.loop.Deliver(func() {
		if w.application.bound == w {
			if !value {
				w.application.cancelTouches()
			}
			w.application.applyVisibility()
		}
	})
	return nil
}
func (a windowHost) Close() {
	w := a.window
	w.loop.Deliver(func() {
		if h := w.application; h.bound == w {
			h.cancelTouches()
			h.bound = nil
			h.applyVisibility()
		}
	})
}

func (h *nativeApplication) onSurface(env jni.Env, _ jni.Object, token int64, surface jni.Object) {
	withNativeThread(func() {
		a := h.activityFor(token)
		if a == nil {
			return
		}
		if surface == 0 {
			h.releaseSurface()
			if h.activity == a {
				h.cancelTouches()
			}
			return
		}
		window := native.NativeWindowFromSurface(uintptr(env), uintptr(surface))
		if err := env.Exception(); err != nil {
			panic(err)
		}
		if window == 0 {
			h.releaseSurface()
			return
		}
		// fromSurface acquires even when a resize returns the same window.
		if old := h.target.handle; old != 0 {
			defer native.NativeWindowRelease(old)
		}
		h.updateTarget(window, false)
	})
}

func (h *nativeApplication) releaseSurface() {
	if previous := h.target.handle; previous != 0 {
		h.updateTarget(0, false)
		native.NativeWindowRelease(previous)
	}
}

func (h *nativeApplication) onRedraw(_ jni.Env, _ jni.Object, token int64) {
	withNativeThread(func() {
		if h.activityFor(token) != nil && h.target.handle != 0 && h.bound != nil {
			h.bound.Source().Redraw()
		}
	})
}

func (h *nativeApplication) updateTarget(handle uintptr, force bool) {
	var width, height int32
	if handle != 0 {
		width = native.NativeWindowGetWidth(handle)
		height = native.NativeWindowGetHeight(handle)
	}
	if !force && h.target.handle == handle && h.target.width == width && h.target.height == height {
		return
	}
	h.target = drawingTarget{handle: handle, width: width, height: height, generation: h.target.generation + 1}
	if a := h.activity; a != nil {
		if width > 0 && height > 0 && (a.safeAreaWidth != width || a.safeAreaHeight != height) {
			a.safeAreaKnown = false
		}
		h.queueSafeArea(a)
	}
	generation := h.target.generation
	if w := h.bound; w != nil {
		w.Source().Revoke()
	}
	if h.target.generation == generation {
		h.publishTarget()
	}
}
func (h *nativeApplication) publishTarget() {
	w, a, target := h.bound, h.activity, h.target
	if w == nil || a == nil || target.handle == 0 || target.width <= 0 || target.height <= 0 {
		return
	}
	w.Source().Attach(target.handle, target.generation, target.width, target.height, a.density, func(img image.Image) error { return present(target.handle, img) })
}
func (h *nativeApplication) applyVisibility() {
	a, w := h.activity, h.bound
	if a == nil {
		return
	}
	shown, err := a.setVisible(w != nil && w.visible.Load())
	if err != nil {
		panic(err)
	}
	if h.activity == a && h.bound == w && w != nil {
		w.Source().Visible(a.started && shown)
	}
}

// Choreographer has no removal API. Integer tokens carry no Go/native pointer;
// cancelling deletes ownership immediately, and the later callback is harmless.
var paintTokens = map[uintptr]*Window{}
var nextPaintToken uintptr
var choreographerCallback = cgo.NewCallback(func(_ int64, token uintptr) {
	withNativeThread(func() {
		w := paintTokens[token]
		delete(paintTokens, token)
		if w == nil || w.paintToken != token {
			return
		}
		fn := w.paintCallback
		w.paintToken, w.paintCallback = 0, nil
		if fn != nil {
			w.loop.Deliver(fn)
		}
	})
})

func (a windowHost) SchedulePaint(paint func()) {
	w := a.window
	w.paintCallback = paint
	if w.paintToken != 0 {
		return
	}
	if w.choreographer == 0 {
		w.choreographer = native.ChoreographerGetInstance()
	}
	if w.choreographer == 0 {
		w.paintPacer.Request(frame.Interval(0), w.loop.Post, func() {
			w.paintPacer.Painted(frame.Interval(0))
			fn := w.paintCallback
			w.paintCallback = nil
			if fn != nil {
				fn()
			}
		})
		return
	}
	nextPaintToken++
	w.paintToken = nextPaintToken
	paintTokens[w.paintToken] = w
	native.ChoreographerPostFrameCallback64(w.choreographer, choreographerCallback, w.paintToken)
}
func (a windowHost) CancelPaint() {
	w := a.window
	delete(paintTokens, w.paintToken)
	w.paintToken, w.paintCallback = 0, nil
	w.paintPacer.Reset()
}
