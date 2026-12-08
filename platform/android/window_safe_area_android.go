package android

import (
	"fmt"
	"sync"

	"github.com/goexlib/cgo"
	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/android/libs/jni"
	"github.com/golang-gui/goui/platform/android/sdk"
	"github.com/golang-gui/goui/platform/common"
	"github.com/golang-gui/goui/platform/internal/androidruntime"
)

var safeAreaBridge struct {
	sync.Once
	err                       error
	class                     jni.Object
	constructor, start, close jni.Method
}

// Java retains only a process-unique integer, never a Go or Activity pointer.
var safeAreaCallback = cgo.NewCallback(func(_ jni.Env, _ jni.Object, token int64) {
	withNativeThread(func() {
		h := &androidApplication
		if a := h.activity; a != nil && token != 0 && a.safeAreaToken == token {
			h.queueSafeArea(a)
		}
	})
})

func initSafeAreaBridge(env jni.Env) error {
	safeAreaBridge.Do(func() {
		class, err := androidruntime.LoadClass(env, "org.golanggui.platform.SafeAreaObserver")
		if err != nil {
			safeAreaBridge.err = err
			return
		}
		defer env.DeleteLocalRef(class)
		version := env.GetStaticMethodID(class, "abiVersion", "()I")
		if err := env.Exception(); err != nil {
			safeAreaBridge.err = err
			return
		}
		if version == 0 {
			safeAreaBridge.err = fmt.Errorf("android: safe-area component ABI unavailable")
			return
		}
		actual := env.CallStaticIntMethodA(class, version)
		if err := env.Exception(); err != nil {
			safeAreaBridge.err = err
			return
		}
		if actual != 1 {
			safeAreaBridge.err = fmt.Errorf("android: safe-area component ABI: need 1, got %d", actual)
			return
		}
		constructor := env.GetMethodID(class, "<init>", "(Landroid/view/View;J)V")
		if err := env.Exception(); err != nil {
			safeAreaBridge.err = err
			return
		}
		closeMethod := env.GetMethodID(class, "close", "()V")
		if err := env.Exception(); err != nil {
			safeAreaBridge.err = err
			return
		}
		start := env.GetMethodID(class, "start", "()V")
		if err := env.Exception(); err != nil {
			safeAreaBridge.err = err
			return
		}
		methods := []jni.NativeMethod{{Name: cgo.CStringTemp("changed"), Signature: cgo.CStringTemp("(J)V"), Function: safeAreaCallback}}
		status := env.RegisterNatives(class, methods)
		if err := env.Exception(); err != nil {
			safeAreaBridge.err = err
			return
		}
		if status != jni.OK {
			safeAreaBridge.err = fmt.Errorf("android: register safe-area observer: %d", status)
			return
		}
		global := env.NewGlobalRef(class)
		if err := env.Exception(); err != nil {
			safeAreaBridge.err = err
			return
		}
		if global == 0 {
			safeAreaBridge.err = fmt.Errorf("android: retain safe-area observer class")
			return
		}
		safeAreaBridge.class, safeAreaBridge.constructor, safeAreaBridge.start, safeAreaBridge.close = global, constructor, start, closeMethod
	})
	return safeAreaBridge.err
}

func (h *nativeApplication) startSafeArea(a *activityState) {
	env := jni.Env(a.native.Env)
	a.safeAreaErr = common.ErrUnavailable
	if err := sdk.InitWindowInsets(env, a.native.SDKVersion); err != nil {
		a.safeAreaErr = err
		return
	}
	if err := initSafeAreaBridge(env); err != nil {
		a.safeAreaErr = err
		return
	}
	window, err := sdk.Activity(a.native.Object).GetWindow(env)
	if err != nil {
		a.safeAreaErr = err
		return
	}
	if window == 0 {
		return
	}
	defer env.DeleteLocalRef(jni.Object(window))
	view, err := window.GetDecorView(env)
	if err != nil {
		a.safeAreaErr = err
		return
	}
	if view == 0 {
		return
	}
	defer env.DeleteLocalRef(jni.Object(view))
	global := env.NewGlobalRef(jni.Object(view))
	if err := env.Exception(); err != nil {
		a.safeAreaErr = err
		return
	}
	if global == 0 {
		a.safeAreaErr = fmt.Errorf("android: retain safe-area view")
		return
	}
	a.safeAreaView = sdk.View(global)
	h.safeAreaNext++
	a.safeAreaToken = h.safeAreaNext
	peer := env.NewObjectA(safeAreaBridge.class, safeAreaBridge.constructor, jni.Ref(jni.Object(view)), jni.Long(a.safeAreaToken))
	if err := env.Exception(); err != nil {
		a.safeAreaErr = err
		a.closeSafeArea()
		return
	}
	if peer == 0 {
		a.safeAreaErr = fmt.Errorf("android: create safe-area observer")
		a.closeSafeArea()
		return
	}
	defer env.DeleteLocalRef(peer)
	a.safeAreaPeer = env.NewGlobalRef(peer)
	if err := env.Exception(); err != nil {
		a.safeAreaErr = err
		a.closeSafeArea()
		return
	}
	if a.safeAreaPeer == 0 {
		a.safeAreaErr = fmt.Errorf("android: retain safe-area observer")
		a.closeSafeArea()
		return
	}
	env.CallVoidMethodA(a.safeAreaPeer, safeAreaBridge.start)
	if err := env.Exception(); err != nil {
		a.safeAreaErr = err
		a.closeSafeArea()
		return
	}
	h.queueSafeArea(a)
}

func (a *activityState) closeSafeArea() {
	a.safeAreaToken = 0
	env := jni.Env(a.native.Env)
	if a.safeAreaPeer != 0 {
		env.CallVoidMethodA(a.safeAreaPeer, safeAreaBridge.close)
		// Detaching borrowed host listeners is best effort during native teardown.
		_ = env.Exception()
		env.DeleteGlobalRef(a.safeAreaPeer)
		a.safeAreaPeer = 0
	}
	if a.safeAreaView != 0 {
		env.DeleteGlobalRef(jni.Object(a.safeAreaView))
		a.safeAreaView = 0
	}
	a.safeAreaKnown = false
}

func (h *nativeApplication) queueSafeArea(a *activityState) {
	loop := h.dispatcher.loop.Load()
	if h.activity != a || loop == nil || a.safeAreaQueued || a.safeAreaView == 0 {
		return
	}
	a.safeAreaQueued = true
	loop.Post(func() {
		a.safeAreaQueued = false
		if h.activity == a && a.safeAreaView != 0 {
			h.refreshSafeArea(a)
		}
	})
}

func (h *nativeApplication) refreshSafeArea(a *activityState) {
	area, err := h.querySafeArea(a)
	if h.activity != a {
		return
	}
	known := err == nil
	changed := a.safeAreaKnown != known || known && a.safeArea != area
	// Preserve native errors without repeatedly notifying for the same failure.
	a.safeArea, a.safeAreaKnown, a.safeAreaErr = area, known, err
	if known {
		a.safeAreaWidth, a.safeAreaHeight = h.target.width, h.target.height
	}
	if changed {
		if w := h.bound; w != nil && !w.Destroyed() {
			w.Source().SafeAreaChanged()
		}
	}
}

func (h *nativeApplication) querySafeArea(a *activityState) (geometry.Rectangle, error) {
	if h.activity != a || a.safeAreaView == 0 || h.target.width <= 0 || h.target.height <= 0 {
		return geometry.Rectangle{}, common.ErrUnavailable
	}
	env := jni.Env(a.native.Env)
	view := a.safeAreaView
	width, err := view.GetWidth(env)
	if err != nil {
		return geometry.Rectangle{}, err
	}
	height, err := view.GetHeight(env)
	if err != nil {
		return geometry.Rectangle{}, err
	}
	if width <= 0 || height <= 0 {
		return geometry.Rectangle{}, common.ErrUnavailable
	}
	location, err := view.GetLocationInWindow(env)
	if err != nil {
		return geometry.Rectangle{}, err
	}
	insets, err := view.GetRootWindowInsets(env)
	if err != nil {
		return geometry.Rectangle{}, err
	}
	if insets == 0 {
		return geometry.Rectangle{}, common.ErrUnavailable
	}
	defer env.DeleteLocalRef(jni.Object(insets))
	var edges sdk.Insets
	if a.native.SDKVersion >= 30 {
		edges, err = insets.GetInsets(env, sdk.InsetsSystemBars|sdk.InsetsDisplayCutout)
	} else {
		// AndroidX's API29 compatibility contract separates the keyboard using
		// root stable bottom insets and honors the legacy system UI flags.
		edges, err = insets.GetSystemWindowInsets(env)
		if err != nil {
			return geometry.Rectangle{}, err
		}
		stable, e := insets.GetStableInsets(env)
		if e != nil {
			return geometry.Rectangle{}, e
		}
		flags, e := view.GetSystemUiVisibility(env)
		if e != nil {
			return geometry.Rectangle{}, e
		}
		edges = legacySystemBarInsets(edges, stable, flags&sdk.SystemUIFlagFullscreen != 0, flags&sdk.SystemUIFlagHideNavigation != 0)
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
		if a.native.SDKVersion >= 30 {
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
	// NativeActivity takes the window surface. Decor coordinates and raw input
	// use that same window origin; intersect before converting pixels to DIP.
	x0 := min(max(location[0]+edges.Left, 0), h.target.width)
	y0 := min(max(location[1]+edges.Top, 0), h.target.height)
	x1 := min(max(location[0]+width-edges.Right, x0), h.target.width)
	y1 := min(max(location[1]+height-edges.Bottom, y0), h.target.height)
	return geometry.Rect(float32(x0), float32(y0), float32(x1-x0), float32(y1-y0)), nil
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
