package android

import (
	"fmt"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/android/libs/jni"
	"github.com/golang-gui/goui/platform/android/sdk"
	"github.com/golang-gui/goui/platform/common"
	"github.com/golang-gui/goui/platform/internal/androidruntime"
)

func (h *nativeApplication) queueSafeArea(a *activityState) {
	loop := h.dispatcher.loop.Load()
	if h.activity != a || loop == nil || a.safeAreaQueued || a.view == 0 {
		return
	}
	a.safeAreaQueued = true
	loop.Post(func() {
		a.safeAreaQueued = false
		if h.activity == a && a.view != 0 {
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
	if h.activity != a || a.view == 0 || h.target.width <= 0 || h.target.height <= 0 {
		return geometry.Rectangle{}, common.ErrUnavailable
	}
	env, err := androidruntime.Environment()
	if err != nil {
		return geometry.Rectangle{}, err
	}
	if err := sdk.InitWindowInsets(env, a.sdkVersion); err != nil {
		return geometry.Rectangle{}, err
	}
	window, err := a.object.GetWindow(env)
	if err != nil {
		return geometry.Rectangle{}, err
	}
	if window == 0 {
		return geometry.Rectangle{}, common.ErrUnavailable
	}
	defer env.DeleteLocalRef(jni.Object(window))
	view, err := window.GetDecorView(env)
	if err != nil {
		return geometry.Rectangle{}, err
	}
	if view == 0 {
		return geometry.Rectangle{}, common.ErrUnavailable
	}
	defer env.DeleteLocalRef(jni.Object(view))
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
	location, err := a.view.GetLocationInWindow(env)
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
	if a.sdkVersion >= 30 {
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
	return contentSafeArea(width, height, location, h.target.width, h.target.height, edges), nil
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
