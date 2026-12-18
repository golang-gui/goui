package android

import (
	"fmt"
	"image"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/goexlib/cgo"
	"github.com/golang-gui/goui/core/geometry"
	native "github.com/golang-gui/goui/platform/android/libs/android"
	"github.com/golang-gui/goui/platform/android/libs/jni"
	"github.com/golang-gui/goui/platform/android/sdk"
	"github.com/golang-gui/goui/platform/common"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/internal/androidruntime"
	"github.com/golang-gui/goui/platform/internal/frame"
	"github.com/golang-gui/goui/platform/internal/mobile"
	"golang.org/x/sys/unix"
)

// Window owns the logical adapter independently of Activity/target replacement.
type Window struct {
	panel mobile.InputPanel
	im    *inputMethod
	*mobile.Window
	application   *nativeApplication
	loop          *EventLoop
	visible       atomic.Bool
	choreographer uintptr
	paintToken    uintptr
	paintCallback func(time.Time)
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
			h.queueInsets(a)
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
	resized := h.target.width != width || h.target.height != height
	h.target = drawingTarget{handle: handle, width: width, height: height, generation: h.target.generation + 1}
	if a := h.activity; a != nil {
		if width > 0 && height > 0 && (a.safeAreaWidth != width || a.safeAreaHeight != height) {
			a.safeAreaKnown = false
		}
		h.queueInsets(a)
	}
	generation := h.target.generation
	if w := h.bound; w != nil {
		// A snapshot in the old client coordinates cannot be used by a
		// synchronous resize handler. The queued insets pass will repopulate it.
		invalidated := (resized || force) && w.panel.Update(common.InputPanelState{}, common.ErrUnavailable)
		w.Source().Revoke()
		if invalidated && h.bound == w && !w.Destroyed() && h.target.generation == generation {
			w.Source().InputPanelChanged()
		}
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
var choreographerCallback = cgo.NewCallback(func(stamp int64, token uintptr) {
	withNativeThread(func() {
		w := paintTokens[token]
		delete(paintTokens, token)
		if w == nil || w.paintToken != token {
			return
		}
		fn := w.paintCallback
		w.paintToken, w.paintCallback = 0, nil
		if fn != nil {
			var ts unix.Timespec
			var at time.Time
			if unix.ClockGettime(unix.CLOCK_MONOTONIC, &ts) == nil {
				at = frame.Sample(time.Now(), stamp, ts.Nano())
			}
			w.loop.Deliver(func() { fn(at) })
		}
	})
})

func (a windowHost) SchedulePaint(paint func(time.Time)) {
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
				fn(time.Time{})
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

func present(window uintptr, img image.Image) (result error) {
	pixels, ok := graphics.ToBitmap(img, graphics.PixelFormatRGBA)
	if !ok {
		pixels = graphics.CopyToBitmap(img, graphics.PixelFormatRGBA, nil)
	}
	var buffer native.WindowBuffer
	if native.NativeWindowLock(window, &buffer, nil) != 0 {
		return common.ErrUnavailable
	}
	defer func() {
		if native.NativeWindowUnlockAndPost(window) != 0 && result == nil {
			result = common.ErrUnavailable
		}
	}()
	if buffer.Bits == 0 || buffer.Width <= 0 || buffer.Height <= 0 || int64(buffer.Stride)*int64(buffer.Height) > int64(^uint(0)>>1)/4 || buffer.Stride < buffer.Width || (buffer.Format != 1 && buffer.Format != 2) {
		return fmt.Errorf("android: invalid native window buffer")
	}
	dst := unsafe.Slice((*byte)(cgo.Pointer(buffer.Bits)), int(buffer.Stride)*int(buffer.Height)*4)
	columns, rows := min(pixels.Width, int(buffer.Width)), min(pixels.Height, int(buffer.Height))
	for y := 0; y < int(buffer.Height); y++ {
		row := dst[y*int(buffer.Stride)*4:][:int(buffer.Width)*4]
		clear(row)
		if y < rows {
			copy(row[:columns*4], pixels.Pixels[y*pixels.Stride:][:columns*4])
		}
		for x := 0; x < int(buffer.Width); x++ {
			row[x*4+3] = 255
		}
	}
	return nil
}

func (h *nativeApplication) queueInsets(a *activityState) {
	loop := h.dispatcher.loop.Load()
	if h.activity != a || loop == nil || a.insetsQueued || a.view == 0 {
		return
	}
	a.insetsQueued = true
	loop.Post(func() {
		a.insetsQueued = false
		if h.activity == a && a.view != 0 {
			h.refreshInsets(a)
		}
	})
}

func (h *nativeApplication) refreshInsets(a *activityState) {
	observation, err := h.queryInsets(a)
	if err != nil {
		observation.areaErr, observation.panelErr = err, err
	}
	if h.activity != a {
		return
	}
	area, err := observation.area, observation.areaErr
	known := err == nil
	changed := a.safeAreaKnown != known || known && a.safeArea != area
	// Preserve native errors without repeatedly notifying for the same failure.
	a.safeArea, a.safeAreaKnown, a.safeAreaErr = area, known, err
	if known {
		a.safeAreaWidth, a.safeAreaHeight = h.target.width, h.target.height
	}
	w := h.bound
	if w == nil || w.Destroyed() {
		return
	}
	panelChanged := w.panel.Update(observation.panel, observation.panelErr)
	if changed {
		w.Source().SafeAreaChanged()
	}
	if panelChanged && h.bound == w && h.activity == a && !w.Destroyed() {
		w.Source().InputPanelChanged()
	}
}

type insetObservation struct {
	area              geometry.Rectangle
	panel             common.InputPanelState
	areaErr, panelErr error
}

type windowInsetsSample struct {
	sdk.WindowInsets
	width, height  int32
	origin         [2]int32
	system, stable sdk.Insets // Legacy API 29 values shared by both observations.
}

// Sample the decor, client origin and root insets once for both observations.
func (h *nativeApplication) queryInsets(a *activityState) (insetObservation, error) {
	if h.activity != a || a.view == 0 || h.target.width <= 0 || h.target.height <= 0 {
		return insetObservation{}, common.ErrUnavailable
	}
	env, err := androidruntime.Environment()
	if err != nil {
		return insetObservation{}, err
	}
	if err := sdk.InitWindowInsets(env, a.sdkVersion); err != nil {
		return insetObservation{}, err
	}
	window, err := a.object.GetWindow(env)
	if err != nil {
		return insetObservation{}, err
	}
	if window == 0 {
		return insetObservation{}, common.ErrUnavailable
	}
	defer env.DeleteLocalRef(jni.Object(window))
	view, err := window.GetDecorView(env)
	if err != nil {
		return insetObservation{}, err
	}
	if view == 0 {
		return insetObservation{}, common.ErrUnavailable
	}
	defer env.DeleteLocalRef(jni.Object(view))
	width, err := view.GetWidth(env)
	if err != nil {
		return insetObservation{}, err
	}
	height, err := view.GetHeight(env)
	if err != nil {
		return insetObservation{}, err
	}
	if width <= 0 || height <= 0 {
		return insetObservation{}, common.ErrUnavailable
	}
	location, err := a.view.GetLocationInWindow(env)
	if err != nil {
		return insetObservation{}, err
	}
	insets, err := view.GetRootWindowInsets(env)
	if err != nil {
		return insetObservation{}, err
	}
	if insets == 0 {
		return insetObservation{}, common.ErrUnavailable
	}
	defer env.DeleteLocalRef(jni.Object(insets))
	sample := windowInsetsSample{WindowInsets: insets, width: width, height: height, origin: location}
	if a.sdkVersion < 30 {
		sample.system, err = insets.GetSystemWindowInsets(env)
		if err != nil {
			return insetObservation{}, err
		}
		sample.stable, err = insets.GetStableInsets(env)
		if err != nil {
			return insetObservation{}, err
		}
	}
	var result insetObservation
	result.area, result.areaErr = h.readSafeArea(env, a, view, sample)
	if !a.started {
		result.panelErr = common.ErrUnavailable
	} else {
		result.panel, result.panelErr = h.readInputPanel(env, a, sample)
	}
	return result, nil
}

func (h *nativeApplication) readSafeArea(env jni.Env, a *activityState, view sdk.View, insets windowInsetsSample) (geometry.Rectangle, error) {
	var err error
	var edges sdk.Insets
	if a.sdkVersion >= 30 {
		edges, err = insets.GetInsets(env, sdk.InsetsSystemBars|sdk.InsetsDisplayCutout)
	} else {
		// AndroidX's API29 compatibility contract separates the keyboard using
		// root stable bottom insets and honors the legacy system UI flags.
		flags, e := view.GetSystemUiVisibility(env)
		if e != nil {
			return geometry.Rectangle{}, e
		}
		edges = legacySystemBarInsets(insets.system, insets.stable, flags&sdk.SystemUIFlagFullscreen != 0, flags&sdk.SystemUIFlagHideNavigation != 0)
	}
	if err != nil {
		return geometry.Rectangle{}, err
	}
	cutout, err := insets.GetDisplayCutout(env)
	if err != nil {
		return geometry.Rectangle{}, err
	}
	if cutout != 0 {
		defer env.DeleteLocalRef(jni.Object(cutout))
		var extra sdk.Insets
		if a.sdkVersion >= 30 {
			extra, err = cutout.GetWaterfallInsets(env)
		} else {
			extra, err = cutout.GetSafeInsets(env)
		}
		if err != nil {
			return geometry.Rectangle{}, err
		}
		edges = sdk.Insets{Left: max(edges.Left, extra.Left), Top: max(edges.Top, extra.Top), Right: max(edges.Right, extra.Right), Bottom: max(edges.Bottom, extra.Bottom)}
	}
	if edges.Left < 0 || edges.Top < 0 || edges.Right < 0 || edges.Bottom < 0 {
		return geometry.Rectangle{}, fmt.Errorf("android: invalid native window insets")
	}
	// Root insets describe the window. The SurfaceView may already have
	// been inset by the window decor, especially before API 35.
	return contentSafeArea(insets.width, insets.height, insets.origin, h.target.width, h.target.height, edges), nil
}

// SafeArea returns a completed native observation in the current client DIP.
func (w *Window) SafeArea() (geometry.Rectangle, error) {
	h := w.application
	a := h.activity
	if w.Destroyed() || h.bound != w || a == nil {
		return geometry.Rectangle{}, common.ErrUnavailable
	}
	if !a.safeAreaKnown {
		if a.safeAreaErr != nil {
			return geometry.Rectangle{}, a.safeAreaErr
		}
		return geometry.Rectangle{}, common.ErrUnavailable
	}
	scale := a.density
	if override := common.GetPreferScale(); override > 0 {
		scale = override
	}
	if scale <= 0 {
		return geometry.Rectangle{}, common.ErrUnavailable
	}
	return scaledSafeArea(a.safeArea, scale), nil
}

var _ common.WindowSafeArea = (*Window)(nil)

// legacySystemBarInsets follows AndroidX's pre-30 decomposition with known
// root stable insets. DisplayCutout is combined separately after this step.
func legacySystemBarInsets(system, stable sdk.Insets, hideStatus, hideNavigation bool) sdk.Insets {
	system.Bottom = min(system.Bottom, stable.Bottom)
	if hideStatus {
		system.Top = 0
	}
	if hideNavigation {
		system.Left, system.Right, system.Bottom = 0, 0, 0
	}
	return system
}

func scaledSafeArea(area geometry.Rectangle, scale float32) geometry.Rectangle {
	// SizeEvent divides backing extents by scale. Convert matching endpoints
	// the same way; a rounded reciprocal can move a full edge by one ULP.
	x0, y0 := area.X/scale, area.Y/scale
	x1, y1 := (area.X+area.Width)/scale, (area.Y+area.Height)/scale
	return geometry.Rect(x0, y0, x1-x0, y1-y0)
}

func contentSafeArea(width, height int32, origin [2]int32, surfaceWidth, surfaceHeight int32, edges sdk.Insets) geometry.Rectangle {
	x0 := min(max(edges.Left-origin[0], 0), surfaceWidth)
	y0 := min(max(edges.Top-origin[1], 0), surfaceHeight)
	x1 := min(max(width-edges.Right-origin[0], x0), surfaceWidth)
	y1 := min(max(height-edges.Bottom-origin[1], y0), surfaceHeight)
	return geometry.Rect(float32(x0), float32(y0), float32(x1-x0), float32(y1-y0))
}

var _ common.WindowInputPanel = (*Window)(nil)

func (w *Window) InputPanelState() (common.InputPanelState, error) {
	if w.Destroyed() || w.application.bound != w || w.application.activity == nil || !w.application.activity.started {
		return common.InputPanelState{}, common.ErrUnavailable
	}
	return w.panel.State()
}

func (h *nativeApplication) readInputPanel(env jni.Env, a *activityState, insets windowInsetsSample) (common.InputPanelState, error) {
	visibility := common.InputPanelUnknown
	var edges sdk.Insets
	var rects []sdk.Rect
	if a.sdkVersion >= 30 {
		visible, err := insets.IsVisible(env, sdk.InsetsIME)
		if err != nil {
			return common.InputPanelState{}, err
		}
		if !visible {
			return common.InputPanelState{Visibility: common.InputPanelHidden, OccludedRects: []geometry.Rectangle{}}, nil
		}
		visibility = common.InputPanelVisible
		edges, err = insets.GetInsets(env, sdk.InsetsIME)
		if err != nil {
			return common.InputPanelState{}, err
		}
		if a.sdkVersion >= 35 {
			rects, err = insets.GetBoundingRects(env, sdk.InsetsIME)
			if err != nil {
				return common.InputPanelState{}, err
			}
		}
	} else {
		visibility, edges = legacyInputPanel(insets.system, insets.stable)
	}
	scale := a.density
	if v := common.GetPreferScale(); v > 0 {
		scale = v
	}
	if scale <= 0 {
		return common.InputPanelState{}, common.ErrUnavailable
	}
	return clientInputPanel(insets.width, insets.height, insets.origin, h.target.width, h.target.height, scale, visibility, edges, rects), nil
}

// Android reports window-relative pixels. Only the part overlapping the
// current SurfaceView survives system resizing and decor offsets.
func clientInputPanel(width, height int32, origin [2]int32, w, h int32, scale float32, visibility common.InputPanelVisibility, edges sdk.Insets, rects []sdk.Rect) common.InputPanelState {
	state := common.InputPanelState{Visibility: visibility}
	if edges == (sdk.Insets{}) && len(rects) == 0 {
		return state
	}
	state.OccludedRects = []geometry.Rectangle{}
	x, y := origin[0], origin[1]
	dip := func(px int32) float32 { return float32(px) / scale }
	if edges.Left > 0 {
		state.Insets.Left = dip(min(w, max(0, edges.Left-x)))
	}
	if edges.Top > 0 {
		state.Insets.Top = dip(min(h, max(0, edges.Top-y)))
	}
	if edges.Right > 0 {
		state.Insets.Right = dip(w) - dip(min(w, max(0, width-edges.Right-x)))
	}
	if edges.Bottom > 0 {
		state.Insets.Bottom = dip(h) - dip(min(h, max(0, height-edges.Bottom-y)))
	}
	add := func(left, top, right, bottom int32) {
		x0, y0 := max(0, left-x), max(0, top-y)
		x1, y1 := min(w, right-x), min(h, bottom-y)
		if x1 > x0 && y1 > y0 {
			state.OccludedRects = append(state.OccludedRects, geometry.Rect(dip(x0), dip(y0), dip(x1)-dip(x0), dip(y1)-dip(y0)))
		}
	}
	if len(rects) > 0 {
		for _, r := range rects {
			add(r.Left, r.Top, r.Right, r.Bottom)
		}
	} else {
		if edges.Left > 0 {
			add(0, 0, edges.Left, height)
		}
		if edges.Top > 0 {
			add(0, 0, width, edges.Top)
		}
		if edges.Right > 0 {
			add(width-edges.Right, 0, width, height)
		}
		if edges.Bottom > 0 {
			add(0, height-edges.Bottom, width, height)
		}
	}
	return state
}

// Android 10 reports one combined bottom edge. Only an excess over stable
// system bars is evidence of a docked IME.
func legacyInputPanel(system, stable sdk.Insets) (common.InputPanelVisibility, sdk.Insets) {
	if system.Bottom > stable.Bottom {
		return common.InputPanelVisible, sdk.Insets{Bottom: system.Bottom}
	}
	return common.InputPanelUnknown, sdk.Insets{}
}
