package sdk

import "github.com/golang-gui/goui/platform/android/libs/jni"

type LocaleList jni.Object

var localeListMethods struct{ size, get jni.Method }

func initLocaleList(env jni.Env) (jni.Object, error) {
	return bindClass(env, "android/os/LocaleList", []methodBinding{
		{"size", "()I", &localeListMethods.size},
		{"get", "(I)Ljava/util/Locale;", &localeListMethods.get},
	})
}
func (l LocaleList) Size(env jni.Env) (int32, error) {
	value := env.CallIntMethodA(jni.Object(l), localeListMethods.size)
	return value, env.Exception()
}
func (l LocaleList) Get(env jni.Env, index int32) (Locale, error) {
	value := env.CallObjectMethodA(jni.Object(l), localeListMethods.get, jni.Int(index))
	return Locale(value), env.Exception()
}
