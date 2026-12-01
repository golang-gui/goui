package sdk

import "github.com/golang-gui/goui/platform/android/libs/jni"

type Context jni.Object
type Resources jni.Object
type Configuration jni.Object

const (
	UIModeNightMask int32 = 0x30
	UIModeNightNo   int32 = 0x10
	UIModeNightYes  int32 = 0x20
)

var contextMethods struct{ getApplicationContext, getSystemService jni.Method }
var resourcesClass jni.Object
var resourcesMethods struct{ getSystem, getConfiguration jni.Method }
var configurationMethods struct{ getLocales jni.Method }
var configurationFields struct{ uiMode jni.Field }

func initContext(env jni.Env) (jni.Object, error) {
	return bindClass(env, "android/content/Context", []methodBinding{
		{"getApplicationContext", "()Landroid/content/Context;", &contextMethods.getApplicationContext},
		{"getSystemService", "(Ljava/lang/String;)Ljava/lang/Object;", &contextMethods.getSystemService},
	})
}
func initResources(env jni.Env) (jni.Object, error) {
	var err error
	resourcesClass, err = bindClass(env, "android/content/res/Resources", []methodBinding{
		{"getConfiguration", "()Landroid/content/res/Configuration;", &resourcesMethods.getConfiguration},
	}, []methodBinding{{"getSystem", "()Landroid/content/res/Resources;", &resourcesMethods.getSystem}})
	return resourcesClass, err
}
func initConfiguration(env jni.Env) (jni.Object, error) {
	class, err := bindClass(env, "android/content/res/Configuration", []methodBinding{
		{"getLocales", "()Landroid/os/LocaleList;", &configurationMethods.getLocales},
	})
	if err != nil {
		return 0, err
	}
	configurationFields.uiMode = env.GetFieldID(class, "uiMode", "I")
	if err = env.Exception(); err != nil {
		env.DeleteGlobalRef(class)
		return 0, err
	}
	return class, nil
}
func (c Context) GetApplicationContext(env jni.Env) (Context, error) {
	value := env.CallObjectMethodA(jni.Object(c), contextMethods.getApplicationContext)
	return Context(value), env.Exception()
}
func (c Context) GetSystemService(env jni.Env, name string) (jni.Object, error) {
	text := env.NewString(name)
	if err := env.Exception(); err != nil {
		return 0, err
	}
	defer env.DeleteLocalRef(text)
	value := env.CallObjectMethodA(jni.Object(c), contextMethods.getSystemService, jni.Ref(text))
	return value, env.Exception()
}
func ResourcesGetSystem(env jni.Env) (Resources, error) {
	value := env.CallStaticObjectMethodA(resourcesClass, resourcesMethods.getSystem)
	return Resources(value), env.Exception()
}
func (r Resources) GetConfiguration(env jni.Env) (Configuration, error) {
	value := env.CallObjectMethodA(jni.Object(r), resourcesMethods.getConfiguration)
	return Configuration(value), env.Exception()
}
func (c Configuration) GetLocales(env jni.Env) (LocaleList, error) {
	value := env.CallObjectMethodA(jni.Object(c), configurationMethods.getLocales)
	return LocaleList(value), env.Exception()
}
func (c Configuration) UIMode(env jni.Env) (int32, error) {
	value := env.GetIntField(jni.Object(c), configurationFields.uiMode)
	return value, env.Exception()
}
