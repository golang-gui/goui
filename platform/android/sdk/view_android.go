package sdk

import (
	"fmt"
	"github.com/golang-gui/goui/platform/android/libs/jni"
)

type Window jni.Object
type View jni.Object

const (
	ViewVisible   int32 = 0
	ViewInvisible int32 = 4
	ViewGone      int32 = 8
)

var windowMethods struct{ getDecorView jni.Method }
var viewMethods struct{ setVisibility, getVisibility, getRootWindowInsets, getWidth, getHeight, getLocationInWindow, getSystemUiVisibility jni.Method }

func initWindow(env jni.Env) (jni.Object, error) {
	return bindClass(env, "android/view/Window", []methodBinding{
		{"getDecorView", "()Landroid/view/View;", &windowMethods.getDecorView},
	})
}
func initView(env jni.Env) (jni.Object, error) {
	return bindClass(env, "android/view/View", []methodBinding{
		{"setVisibility", "(I)V", &viewMethods.setVisibility},
		{"getVisibility", "()I", &viewMethods.getVisibility},
		{"getRootWindowInsets", "()Landroid/view/WindowInsets;", &viewMethods.getRootWindowInsets},
		{"getWidth", "()I", &viewMethods.getWidth},
		{"getHeight", "()I", &viewMethods.getHeight},
		{"getLocationInWindow", "([I)V", &viewMethods.getLocationInWindow},
		{"getSystemUiVisibility", "()I", &viewMethods.getSystemUiVisibility},
	})
}

func (w Window) GetDecorView(env jni.Env) (View, error) {
	value := env.CallObjectMethodA(jni.Object(w), windowMethods.getDecorView)
	return View(value), env.Exception()
}
func (v View) SetVisibility(env jni.Env, visibility int32) error {
	env.CallVoidMethodA(jni.Object(v), viewMethods.setVisibility, jni.Int(visibility))
	return env.Exception()
}
func (v View) GetVisibility(env jni.Env) (int32, error) {
	value := env.CallIntMethodA(jni.Object(v), viewMethods.getVisibility)
	return value, env.Exception()
}

func (v View) GetRootWindowInsets(env jni.Env) (WindowInsets, error) {
	value := env.CallObjectMethodA(jni.Object(v), viewMethods.getRootWindowInsets)
	return WindowInsets(value), env.Exception()
}
func (v View) GetWidth(env jni.Env) (int32, error) {
	value := env.CallIntMethodA(jni.Object(v), viewMethods.getWidth)
	return value, env.Exception()
}
func (v View) GetHeight(env jni.Env) (int32, error) {
	value := env.CallIntMethodA(jni.Object(v), viewMethods.getHeight)
	return value, env.Exception()
}
func (v View) GetSystemUiVisibility(env jni.Env) (int32, error) {
	value := env.CallIntMethodA(jni.Object(v), viewMethods.getSystemUiVisibility)
	return value, env.Exception()
}
func (v View) GetLocationInWindow(env jni.Env) ([2]int32, error) {
	var result [2]int32
	array := env.NewIntArray(2)
	if err := env.Exception(); err != nil {
		return result, err
	}
	if array == 0 {
		return result, fmt.Errorf("android sdk: allocate location array")
	}
	defer env.DeleteLocalRef(array)
	env.CallVoidMethodA(jni.Object(v), viewMethods.getLocationInWindow, jni.Ref(array))
	if err := env.Exception(); err != nil {
		return result, err
	}
	env.GetIntArrayRegion(array, 0, result[:])
	return result, env.Exception()
}
