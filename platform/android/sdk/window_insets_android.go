package sdk

import (
	"fmt"

	"github.com/golang-gui/goui/platform/android/libs/jni"
)

type WindowInsets jni.Object
type DisplayCutout jni.Object

var insetsInitialization, typedInsetsInitialization classBindings
var windowInsetsMethods struct {
	getDisplayCutout, getInsets, visible jni.Method
	system, stable                       [4]jni.Method
}
var cutoutMethods struct {
	safe      [4]jni.Method
	waterfall jni.Method
}
var insetsFields [4]jni.Field

// InitWindowInsets loads only APIs available at the supplied runtime level.
func InitWindowInsets(env jni.Env, api int32) error {
	if err := insetsInitialization.init(env, initWindowInsets, initDisplayCutout, initInsets); err != nil {
		return err
	}
	if api >= 30 {
		return typedInsetsInitialization.init(env, initTypedWindowInsets, initWaterfallInsets)
	}
	return nil
}

func initWindowInsets(env jni.Env) (jni.Object, error) {
	methods := []methodBinding{{"getDisplayCutout", "()Landroid/view/DisplayCutout;", &windowInsetsMethods.getDisplayCutout}}
	for i, edge := range []string{"Left", "Top", "Right", "Bottom"} {
		methods = append(methods, methodBinding{"getSystemWindowInset" + edge, "()I", &windowInsetsMethods.system[i]},
			methodBinding{"getStableInset" + edge, "()I", &windowInsetsMethods.stable[i]})
	}
	return bindClass(env, "android/view/WindowInsets", methods)
}
func initTypedWindowInsets(env jni.Env) (jni.Object, error) {
	return bindClass(env, "android/view/WindowInsets", []methodBinding{
		{"isVisible", "(I)Z", &windowInsetsMethods.visible},
		{"getInsets", "(I)Landroid/graphics/Insets;", &windowInsetsMethods.getInsets},
	})
}
func initDisplayCutout(env jni.Env) (jni.Object, error) {
	var methods []methodBinding
	for i, edge := range []string{"Left", "Top", "Right", "Bottom"} {
		methods = append(methods, methodBinding{"getSafeInset" + edge, "()I", &cutoutMethods.safe[i]})
	}
	return bindClass(env, "android/view/DisplayCutout", methods)
}
func initWaterfallInsets(env jni.Env) (jni.Object, error) {
	return bindClass(env, "android/view/DisplayCutout", []methodBinding{{"getWaterfallInsets", "()Landroid/graphics/Insets;", &cutoutMethods.waterfall}})
}
func initInsets(env jni.Env) (jni.Object, error) {
	class, err := bindClass(env, "android/graphics/Insets", nil)
	if err != nil {
		return 0, err
	}
	for i, edge := range []string{"left", "top", "right", "bottom"} {
		insetsFields[i] = env.GetFieldID(class, edge, "I")
		if err := env.Exception(); err != nil {
			env.DeleteGlobalRef(class)
			return 0, err
		}
	}
	return class, nil
}

// WindowInsets type masks are fixed by android.view.WindowInsets.Type.
const (
	InsetsSystemBars           int32 = 1 | 2 | 4
	InsetsIME                  int32 = 1 << 3
	InsetsDisplayCutout        int32 = 1 << 7
	SystemUIFlagFullscreen     int32 = 4
	SystemUIFlagHideNavigation int32 = 2
)

func readInsetMethods(env jni.Env, object jni.Object, methods [4]jni.Method) (Insets, error) {
	var values [4]int32
	for i, method := range methods {
		values[i] = env.CallIntMethodA(object, method)
		if err := env.Exception(); err != nil {
			return Insets{}, err
		}
	}
	return Insets{values[0], values[1], values[2], values[3]}, nil
}
func readInsets(env jni.Env, object jni.Object) (Insets, error) {
	var values [4]int32
	for i, field := range insetsFields {
		values[i] = env.GetIntField(object, field)
		if err := env.Exception(); err != nil {
			return Insets{}, err
		}
	}
	return Insets{values[0], values[1], values[2], values[3]}, nil
}
func (w WindowInsets) GetSystemWindowInsets(env jni.Env) (Insets, error) {
	return readInsetMethods(env, jni.Object(w), windowInsetsMethods.system)
}
func (w WindowInsets) GetStableInsets(env jni.Env) (Insets, error) {
	return readInsetMethods(env, jni.Object(w), windowInsetsMethods.stable)
}
func (w WindowInsets) GetDisplayCutout(env jni.Env) (DisplayCutout, error) {
	value := env.CallObjectMethodA(jni.Object(w), windowInsetsMethods.getDisplayCutout)
	return DisplayCutout(value), env.Exception()
}
func (w WindowInsets) GetInsets(env jni.Env, mask int32) (Insets, error) {
	value := env.CallObjectMethodA(jni.Object(w), windowInsetsMethods.getInsets, jni.Int(mask))
	if err := env.Exception(); err != nil {
		return Insets{}, err
	}
	if value == 0 {
		return Insets{}, fmt.Errorf("android sdk: WindowInsets.getInsets returned null")
	}
	defer env.DeleteLocalRef(value)
	return readInsets(env, value)
}
func (c DisplayCutout) GetSafeInsets(env jni.Env) (Insets, error) {
	return readInsetMethods(env, jni.Object(c), cutoutMethods.safe)
}
func (c DisplayCutout) GetWaterfallInsets(env jni.Env) (Insets, error) {
	value := env.CallObjectMethodA(jni.Object(c), cutoutMethods.waterfall)
	if err := env.Exception(); err != nil {
		return Insets{}, err
	}
	if value == 0 {
		return Insets{}, fmt.Errorf("android sdk: DisplayCutout.getWaterfallInsets returned null")
	}
	defer env.DeleteLocalRef(value)
	return readInsets(env, value)
}

// The bounding rectangle API was added in Android 15. Keep its lookup
// independent of the insets needed on older releases.
var panelRectsInitialization classBindings
var panelMethods struct{ boundingRects, listSize, listGet jni.Method }
var rectFields [4]jni.Field

func initPanelRects(env jni.Env) (jni.Object, error) {
	return bindClass(env, "android/view/WindowInsets", []methodBinding{
		{"getBoundingRects", "(I)Ljava/util/List;", &panelMethods.boundingRects},
	})
}
func initRectList(env jni.Env) (jni.Object, error) {
	return bindClass(env, "java/util/List", []methodBinding{
		{"size", "()I", &panelMethods.listSize}, {"get", "(I)Ljava/lang/Object;", &panelMethods.listGet},
	})
}
func initRect(env jni.Env) (jni.Object, error) {
	c, err := bindClass(env, "android/graphics/Rect", nil)
	if err != nil {
		return 0, err
	}
	for i, field := range []string{"left", "top", "right", "bottom"} {
		rectFields[i] = env.GetFieldID(c, field, "I")
		if err := env.Exception(); err != nil {
			env.DeleteGlobalRef(c)
			return 0, err
		}
	}
	return c, nil
}

// GetBoundingRects copies window-relative rectangles on API 35 and later.
func (w WindowInsets) GetBoundingRects(env jni.Env, mask int32) ([]Rect, error) {
	if err := panelRectsInitialization.init(env, initPanelRects, initRectList, initRect); err != nil {
		return nil, err
	}
	list := env.CallObjectMethodA(jni.Object(w), panelMethods.boundingRects, jni.Int(mask))
	if err := env.Exception(); err != nil {
		return nil, err
	}
	if list == 0 {
		return nil, fmt.Errorf("android sdk: null bounding rectangle list")
	}
	defer env.DeleteLocalRef(list)
	n := env.CallIntMethodA(list, panelMethods.listSize)
	if err := env.Exception(); err != nil {
		return nil, err
	}
	out := make([]Rect, n)
	for i := range out {
		obj := env.CallObjectMethodA(list, panelMethods.listGet, jni.Int(int32(i)))
		if err := env.Exception(); err != nil {
			return nil, err
		}
		if obj == 0 {
			return nil, fmt.Errorf("android sdk: null bounding rectangle")
		}
		var edges [4]int32
		for j, field := range rectFields {
			edges[j] = env.GetIntField(obj, field)
			if err := env.Exception(); err != nil {
				env.DeleteLocalRef(obj)
				return nil, err
			}
		}
		env.DeleteLocalRef(obj)
		out[i] = Rect{edges[0], edges[1], edges[2], edges[3]}
	}
	return out, nil
}

func (w WindowInsets) IsVisible(env jni.Env, mask int32) (bool, error) {
	v := env.CallBooleanMethodA(jni.Object(w), windowInsetsMethods.visible, jni.Int(mask))
	return v, env.Exception()
}
