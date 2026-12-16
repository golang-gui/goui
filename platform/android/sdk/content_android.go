package sdk

import "github.com/golang-gui/goui/platform/android/libs/jni"

type Context jni.Object
type Resources jni.Object
type Configuration jni.Object
type TypedArray jni.Object

const (
	UIModeNightMask int32 = 0x30
	UIModeNightNo   int32 = 0x10
	UIModeNightYes  int32 = 0x20
)

// Public android.R.attr resource IDs, in ascending resource order.
const (
	AttrTextAppearance int32 = 0x01010034
	AttrTextViewStyle  int32 = 0x01010084
	AttrTextSize       int32 = 0x01010095
	AttrTypeface       int32 = 0x01010096
	AttrFontFamily     int32 = 0x010103ac
)

var contextMethods struct{ getPackageName, getContentResolver, checkUriPermission, getApplicationContext, getSystemService, getResources, obtainStyledAttributes, obtainResourceAttributes jni.Method }
var resourcesClass jni.Object
var resourcesMethods struct{ getSystem, getConfiguration, getDisplayMetrics, getResourceTypeName jni.Method }
var configurationMethods struct{ getLocales jni.Method }
var configurationFields struct{ uiMode jni.Field }
var typedArrayMethods struct{ getResourceID, getString, getInt, getDimensionPixelSize, recycle jni.Method }

func initContext(env jni.Env) (jni.Object, error) {
	return bindClass(env, "android/content/Context", []methodBinding{
		{"getPackageName", "()Ljava/lang/String;", &contextMethods.getPackageName},
		{"getContentResolver", "()Landroid/content/ContentResolver;", &contextMethods.getContentResolver},
		{"checkUriPermission", "(Landroid/net/Uri;III)I", &contextMethods.checkUriPermission},
		{"getApplicationContext", "()Landroid/content/Context;", &contextMethods.getApplicationContext},
		{"getSystemService", "(Ljava/lang/String;)Ljava/lang/Object;", &contextMethods.getSystemService},
		{"getResources", "()Landroid/content/res/Resources;", &contextMethods.getResources},
		{"obtainStyledAttributes", "(Landroid/util/AttributeSet;[III)Landroid/content/res/TypedArray;", &contextMethods.obtainStyledAttributes},
		{"obtainStyledAttributes", "(I[I)Landroid/content/res/TypedArray;", &contextMethods.obtainResourceAttributes},
	})
}
func initResources(env jni.Env) (jni.Object, error) {
	var err error
	resourcesClass, err = bindClass(env, "android/content/res/Resources", []methodBinding{
		{"getConfiguration", "()Landroid/content/res/Configuration;", &resourcesMethods.getConfiguration},
		{"getDisplayMetrics", "()Landroid/util/DisplayMetrics;", &resourcesMethods.getDisplayMetrics},
		{"getResourceTypeName", "(I)Ljava/lang/String;", &resourcesMethods.getResourceTypeName},
	}, []methodBinding{{"getSystem", "()Landroid/content/res/Resources;", &resourcesMethods.getSystem}})
	return resourcesClass, err
}
func initTypedArray(env jni.Env) (jni.Object, error) {
	return bindClass(env, "android/content/res/TypedArray", []methodBinding{
		{"getResourceId", "(II)I", &typedArrayMethods.getResourceID},
		{"getString", "(I)Ljava/lang/String;", &typedArrayMethods.getString},
		{"getInt", "(II)I", &typedArrayMethods.getInt},
		{"getDimensionPixelSize", "(II)I", &typedArrayMethods.getDimensionPixelSize},
		{"recycle", "()V", &typedArrayMethods.recycle},
	})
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
func (c Context) GetResources(env jni.Env) (Resources, error) {
	value := env.CallObjectMethodA(jni.Object(c), contextMethods.getResources)
	return Resources(value), env.Exception()
}

func attributeArray(env jni.Env, attrs []int32) (jni.Object, error) {
	array := env.NewIntArray(int32(len(attrs)))
	if err := env.Exception(); err != nil {
		return 0, err
	}
	env.SetIntArrayRegion(array, 0, attrs)
	return array, env.Exception()
}

func (c Context) ObtainStyledAttributes(env jni.Env, attrs []int32, defStyleAttr, defStyleRes int32) (TypedArray, error) {
	array, err := attributeArray(env, attrs)
	if err != nil {
		return 0, err
	}
	defer env.DeleteLocalRef(array)
	value := env.CallObjectMethodA(jni.Object(c), contextMethods.obtainStyledAttributes, jni.Ref(0), jni.Ref(array), jni.Int(defStyleAttr), jni.Int(defStyleRes))
	return TypedArray(value), env.Exception()
}

func (c Context) ObtainResourceAttributes(env jni.Env, resource int32, attrs []int32) (TypedArray, error) {
	array, err := attributeArray(env, attrs)
	if err != nil {
		return 0, err
	}
	defer env.DeleteLocalRef(array)
	value := env.CallObjectMethodA(jni.Object(c), contextMethods.obtainResourceAttributes, jni.Int(resource), jni.Ref(array))
	return TypedArray(value), env.Exception()
}
func ResourcesGetSystem(env jni.Env) (Resources, error) {
	value := env.CallStaticObjectMethodA(resourcesClass, resourcesMethods.getSystem)
	return Resources(value), env.Exception()
}
func (r Resources) GetConfiguration(env jni.Env) (Configuration, error) {
	value := env.CallObjectMethodA(jni.Object(r), resourcesMethods.getConfiguration)
	return Configuration(value), env.Exception()
}
func (r Resources) GetDisplayMetrics(env jni.Env) (DisplayMetrics, error) {
	value := env.CallObjectMethodA(jni.Object(r), resourcesMethods.getDisplayMetrics)
	return DisplayMetrics(value), env.Exception()
}
func (r Resources) GetResourceTypeName(env jni.Env, resource int32) (string, error) {
	value := env.CallObjectMethodA(jni.Object(r), resourcesMethods.getResourceTypeName, jni.Int(resource))
	if err := env.Exception(); err != nil {
		return "", err
	}
	text := env.String(value)
	return text, env.Exception()
}
func (c Configuration) GetLocales(env jni.Env) (LocaleList, error) {
	value := env.CallObjectMethodA(jni.Object(c), configurationMethods.getLocales)
	return LocaleList(value), env.Exception()
}
func (c Configuration) UIMode(env jni.Env) (int32, error) {
	value := env.GetIntField(jni.Object(c), configurationFields.uiMode)
	return value, env.Exception()
}

func (a TypedArray) GetResourceID(env jni.Env, index, fallback int32) (int32, error) {
	value := env.CallIntMethodA(jni.Object(a), typedArrayMethods.getResourceID, jni.Int(index), jni.Int(fallback))
	return value, env.Exception()
}
func (a TypedArray) GetString(env jni.Env, index int32) (string, error) {
	value := env.CallObjectMethodA(jni.Object(a), typedArrayMethods.getString, jni.Int(index))
	if err := env.Exception(); err != nil {
		return "", err
	}
	if value == 0 {
		return "", nil
	}
	text := env.String(value)
	return text, env.Exception()
}
func (a TypedArray) GetInt(env jni.Env, index, fallback int32) (int32, error) {
	value := env.CallIntMethodA(jni.Object(a), typedArrayMethods.getInt, jni.Int(index), jni.Int(fallback))
	return value, env.Exception()
}
func (a TypedArray) GetDimensionPixelSize(env jni.Env, index, fallback int32) (int32, error) {
	value := env.CallIntMethodA(jni.Object(a), typedArrayMethods.getDimensionPixelSize, jni.Int(index), jni.Int(fallback))
	return value, env.Exception()
}
func (a TypedArray) Recycle(env jni.Env) error {
	env.CallVoidMethodA(jni.Object(a), typedArrayMethods.recycle)
	return env.Exception()
}

func (c Context) GetPackageName(env jni.Env) (string, error) {
	value := env.CallObjectMethodA(jni.Object(c), contextMethods.getPackageName)
	if err := env.Exception(); err != nil || value == 0 {
		return "", err
	}
	defer env.DeleteLocalRef(value)
	return env.String(value), env.Exception()
}

func (c Context) GetContentResolver(env jni.Env) (ContentResolver, error) {
	value := env.CallObjectMethodA(jni.Object(c), contextMethods.getContentResolver)
	return ContentResolver(value), env.Exception()
}

func (c Context) CheckURIPermission(env jni.Env, uri URI, pid, uid, flags int32) (int32, error) {
	v := env.CallIntMethodA(jni.Object(c), contextMethods.checkUriPermission, jni.Ref(jni.Object(uri)), jni.Int(pid), jni.Int(uid), jni.Int(flags))
	return v, env.Exception()
}
