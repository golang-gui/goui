package sdk

import "github.com/golang-gui/goui/platform/android/libs/jni"

// android.util.DisplayMetrics

type DisplayMetrics jni.Object

var displayMetricsFields struct{ density jni.Field }

func initDisplayMetrics(env jni.Env) (jni.Object, error) {
	class, err := bindClass(env, "android/util/DisplayMetrics", nil)
	if err != nil {
		return 0, err
	}
	displayMetricsFields.density = env.GetFieldID(class, "density", "F")
	if err = env.Exception(); err != nil {
		env.DeleteGlobalRef(class)
		return 0, err
	}
	return class, nil
}

func (m DisplayMetrics) Density(env jni.Env) (float32, error) {
	value := env.GetFloatField(jni.Object(m), displayMetricsFields.density)
	return value, env.Exception()
}
