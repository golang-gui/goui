package android

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"

	"github.com/goexlib/cgo"
	"github.com/golang-gui/goui/core/geometry"
	native "github.com/golang-gui/goui/platform/android/libs/android"
	"github.com/golang-gui/goui/platform/android/libs/jni"
	"github.com/golang-gui/goui/platform/android/sdk"
	"github.com/golang-gui/goui/platform/common"
	"github.com/golang-gui/goui/platform/internal/androidruntime"
	"github.com/golang-gui/goui/platform/internal/mobile"
	"github.com/golang-gui/goui/platform/internal/mobileentry"
)

// nativeApplication owns the process bridge and the currently adopted Activity.
// All fields except dispatcher atomics are confined to the native UI thread.
type nativeApplication struct {
	dispatcher    nativeDispatcher
	activity      *activityState
	nextActivity  int64
	touches       mobile.Touches
	inputRevision uint64
	initialized   bool
	bound         *Window
	target        drawingTarget
	onHostReady   func()
}

// activityState owns global references until replacement or destruction.
type activityState struct {
	keyboard                      keyboard
	input                         jni.Method
	token                         int64
	object                        sdk.Activity
	view                          sdk.View
	sdkVersion                    int32
	started, focused              bool
	density                       float32
	insetsQueued, safeAreaKnown   bool
	safeArea                      geometry.Rectangle
	safeAreaErr                   error
	safeAreaWidth, safeAreaHeight int32
}

var androidApplication nativeApplication

func init() {
	mobileentry.NativeCreate = onCreate
	mobileentry.SetThread(androidruntime.EnterThread)
}

// withNativeThread anchors a callback that Android already delivers on its main
// thread. It never posts to another thread or waits for the UI loop.
func withNativeThread(fn func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if syscall.Gettid() != syscall.Getpid() {
		panic("android: native callback outside the system main thread")
	}
	fn()
}

func onCreate(environment, object, content uintptr, version, dpi int32) (token int64) {
	withNativeThread(func() {
		h := &androidApplication
		env := jni.Env(environment)
		if !h.initialized {
			if err := h.initialize(env, sdk.Activity(object)); err != nil {
				panic(err)
			}
		}
		if previous := h.activity; previous != nil {
			h.detachActivity(env, previous)
		}
		// Both Java arguments are local to nativeCreate. The Activity and
		// its view are retained together until replacement or destruction.
		activity := env.NewGlobalRef(jni.Object(object))
		if err := env.Exception(); err != nil || activity == 0 {
			panic("android: retain Activity")
		}
		view := env.NewGlobalRef(jni.Object(content))
		if err := env.Exception(); err != nil || view == 0 {
			env.DeleteGlobalRef(activity)
			panic("android: retain SurfaceView")
		}
		h.nextActivity++
		token = h.nextActivity
		a := &activityState{token: token, object: sdk.Activity(activity), view: sdk.View(view), sdkVersion: version, density: displayDensity(dpi)}
		h.activity = a
		a.safeAreaErr = sdk.InitWindowInsets(env, version)
		if w := h.bound; w != nil && w.im != nil && w.im.input.Client != nil {
			w.im.restart()
		}
		if h.onHostReady != nil {
			h.onHostReady()
		}
		if !mobileentry.Start() {
			panic("android: application main is not registered")
		}
	})
	return
}

func (h *nativeApplication) initialize(env jni.Env, activity sdk.Activity) error {
	vm, status := env.GetJavaVM()
	if status != jni.OK || vm == 0 {
		return fmt.Errorf("android: GetJavaVM: %d", status)
	}
	if err := sdk.Init(env); err != nil {
		return err
	}
	loader, err := activity.GetClassLoader(env)
	if err != nil {
		return err
	}
	if loader == 0 {
		return fmt.Errorf("android: Activity class loader unavailable")
	}
	defer env.DeleteLocalRef(jni.Object(loader))
	global := env.NewGlobalRef(jni.Object(loader))
	if err := env.Exception(); err != nil {
		return err
	}
	if global == 0 {
		return fmt.Errorf("android: retain class loader failed")
	}
	if err := androidruntime.Initialize(vm, sdk.ClassLoader(global)); err != nil {
		env.DeleteGlobalRef(global)
		return err
	}
	if os.Getenv("TMPDIR") == "" {
		cache, err := activityCacheDirectory(env, activity)
		if err != nil {
			return err
		}
		if err := os.Setenv("TMPDIR", cache); err != nil {
			return err
		}
	}
	if err := h.dispatcher.initialize(); err != nil {
		return err
	}
	if err := h.registerCallbacks(env, activity); err != nil {
		return err
	}
	h.initialized = true
	return nil
}
func activityCacheDirectory(env jni.Env, activity sdk.Activity) (string, error) {
	file, err := activity.GetCacheDir(env)
	if err != nil {
		return "", err
	}
	if file == 0 {
		return "", fmt.Errorf("android: cache directory unavailable")
	}
	defer env.DeleteLocalRef(jni.Object(file))
	path, err := file.GetAbsolutePath(env)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("android: invalid cache directory")
	}
	return path, nil
}

// Late callbacks from a replaced Activity never own the current view.
func (h *nativeApplication) activityFor(token int64) *activityState {
	if a := h.activity; a != nil && a.token == token {
		return a
	}
	return nil
}

func (h *nativeApplication) registerCallbacks(env jni.Env, activity sdk.Activity) error {
	class := env.GetObjectClass(jni.Object(activity))
	if err := env.Exception(); err != nil {
		return err
	}
	defer env.DeleteLocalRef(class)
	var methods []jni.NativeMethod
	bind := func(name, signature string, fn any) {
		methods = append(methods, jni.NativeMethod{Name: cgo.CStringTemp(name), Signature: cgo.CStringTemp(signature), Function: cgo.NewCallback(fn)})
	}
	bind("nativeStarted", "(JZ)V", h.onStarted)
	bind("nativeFocus", "(JZ)V", h.onFocus)
	bind("nativeDensity", "(JI)V", h.onDensity)
	bind("nativeDestroy", "(J)V", h.onDestroy)
	bind("nativeInsets", "(J)V", h.onInsets)
	bind("nativeSurface", "(JLandroid/view/Surface;)V", h.onSurface)
	bind("nativeRedraw", "(J)V", h.onRedraw)
	bind("nativeTouch", "(JLandroid/view/MotionEvent;J)Z", h.onTouch)
	bind("nativeKey", "(JIIIIIZ)Z", h.onKey)
	bind("nativeIMState", "(JJ)[I", h.imState)
	bind("nativeIMText", "(JJII)Ljava/lang/String;", h.imText)
	bind("nativeIMEdit", "(JJIIILjava/lang/String;)Z", h.imEdit)
	status := env.RegisterNatives(class, methods)
	if err := env.Exception(); err != nil {
		return err
	}
	if status != jni.OK {
		return fmt.Errorf("android: register Activity callbacks: %d", status)
	}
	return nil
}

func (h *nativeApplication) onStarted(_ jni.Env, _ jni.Object, token int64, started uint8) {
	withNativeThread(func() {
		if a := h.activityFor(token); a != nil {
			a.started = started != 0
			h.queueInsets(a)
			if a.started {
				h.applyVisibility()
				return
			}
			a.keyboard = keyboard{}
			h.cancelTouches()
			if h.activity == a && h.bound != nil {
				h.bound.Source().Visible(false)
			}
		}
	})
}

func (h *nativeApplication) onFocus(_ jni.Env, _ jni.Object, token int64, focused uint8) {
	withNativeThread(func() {
		if a := h.activityFor(token); a != nil {
			a.focused = focused != 0
			if !a.focused {
				a.keyboard = keyboard{}
				h.cancelTouches()
			}
			if h.activity == a && h.bound != nil {
				h.bound.Source().Focused(a.focused)
			}
		}
	})
}

func displayDensity(dpi int32) float32 {
	if dpi <= 0 || dpi >= native.ConfigurationDensityAny {
		return 1
	}
	return float32(dpi) / float32(native.ConfigurationDensityDefault)
}

func (h *nativeApplication) onDensity(_ jni.Env, _ jni.Object, token int64, dpi int32) {
	withNativeThread(func() {
		if a := h.activityFor(token); a != nil && a.density != displayDensity(dpi) {
			a.density = displayDensity(dpi)
			h.updateTarget(h.target.handle, true)
		}
	})
}

func (h *nativeApplication) onInsets(_ jni.Env, _ jni.Object, token int64) {
	withNativeThread(func() {
		if a := h.activityFor(token); a != nil {
			h.queueInsets(a)
		}
	})
}

func (h *nativeApplication) onDestroy(env jni.Env, _ jni.Object, token int64) {
	withNativeThread(func() {
		if a := h.activityFor(token); a != nil {
			h.detachActivity(env, a)
		}
	})
}

func (h *nativeApplication) detachActivity(env jni.Env, a *activityState) {
	h.activity = nil
	defer env.DeleteGlobalRef(jni.Object(a.object))
	defer env.DeleteGlobalRef(jni.Object(a.view))
	h.releaseSurface()
	if h.activity != nil {
		return
	}
	h.cancelTouches()
	if w := h.bound; w != nil && h.activity == nil {
		w.Source().Visible(false)
		if h.bound == w && h.activity == nil {
			w.Source().Focused(false)
		}
		if h.bound == w && h.activity == nil {
			w.Source().SafeAreaChanged()
			if h.bound == w && h.activity == nil && w.panel.Update(common.InputPanelState{}, common.ErrUnavailable) {
				w.Source().InputPanelChanged()
			}
		}
	}
}

func (a *activityState) setVisible(visible bool) (bool, error) {
	env, err := androidruntime.Environment()
	if err != nil {
		return false, err
	}
	view := a.view
	value := sdk.ViewInvisible
	if visible {
		value = sdk.ViewVisible
	}
	if err := view.SetVisibility(env, value); err != nil {
		return false, err
	}
	actual, err := view.GetVisibility(env)
	return actual == sdk.ViewVisible, err
}
