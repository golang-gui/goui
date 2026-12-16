package sdk

import (
	"fmt"

	"github.com/golang-gui/goui/platform/android/libs/jni"
)

type URI jni.Object
type ContentResolver jni.Object
type CancellationSignal jni.Object
type AssetFileDescriptor jni.Object

const GrantReadURIPermission int32 = 1

var resolverBindings classBindings
var uriMethods struct {
	class                    jni.Object
	parse, scheme, authority jni.Method
}
var resolverMethods struct{ getType, getStreamTypes, openTyped jni.Method }
var assetMethods struct{ start, length, descriptor, close, detach jni.Method }
var signalMethods struct {
	class          jni.Object
	create, cancel jni.Method
}

func InitContentResolver(env jni.Env) error {
	return resolverBindings.init(env, initURI, initResolver, initAssetDescriptor, initParcelDescriptor, initSignal)
}

func initURI(env jni.Env) (jni.Object, error) {
	class, err := bindClass(env, "android/net/Uri", []methodBinding{
		{"getScheme", "()Ljava/lang/String;", &uriMethods.scheme},
		{"getAuthority", "()Ljava/lang/String;", &uriMethods.authority},
	}, []methodBinding{{"parse", "(Ljava/lang/String;)Landroid/net/Uri;", &uriMethods.parse}})
	uriMethods.class = class
	return class, err
}

func initResolver(env jni.Env) (jni.Object, error) {
	return bindClass(env, "android/content/ContentResolver", []methodBinding{
		{"getType", "(Landroid/net/Uri;)Ljava/lang/String;", &resolverMethods.getType},
		{"getStreamTypes", "(Landroid/net/Uri;Ljava/lang/String;)[Ljava/lang/String;", &resolverMethods.getStreamTypes},
		{"openTypedAssetFileDescriptor", "(Landroid/net/Uri;Ljava/lang/String;Landroid/os/Bundle;Landroid/os/CancellationSignal;)Landroid/content/res/AssetFileDescriptor;", &resolverMethods.openTyped},
	})
}

func initAssetDescriptor(env jni.Env) (jni.Object, error) {
	return bindClass(env, "android/content/res/AssetFileDescriptor", []methodBinding{
		{"getStartOffset", "()J", &assetMethods.start},
		{"getDeclaredLength", "()J", &assetMethods.length},
		{"getParcelFileDescriptor", "()Landroid/os/ParcelFileDescriptor;", &assetMethods.descriptor},
		{"close", "()V", &assetMethods.close},
	})
}

func initParcelDescriptor(env jni.Env) (jni.Object, error) {
	return bindClass(env, "android/os/ParcelFileDescriptor", []methodBinding{{"detachFd", "()I", &assetMethods.detach}})
}

func initSignal(env jni.Env) (jni.Object, error) {
	class, err := bindClass(env, "android/os/CancellationSignal", []methodBinding{
		{"<init>", "()V", &signalMethods.create}, {"cancel", "()V", &signalMethods.cancel},
	})
	signalMethods.class = class
	return class, err
}

func NewCancellationSignal(env jni.Env) (CancellationSignal, error) {
	v := env.NewObjectA(signalMethods.class, signalMethods.create)
	return CancellationSignal(v), env.Exception()
}

func (s CancellationSignal) Cancel(env jni.Env) error {
	env.CallVoidMethodA(jni.Object(s), signalMethods.cancel)
	return env.Exception()
}

func ParseURI(env jni.Env, raw string) (URI, error) {
	s := env.NewString(raw)
	if err := env.Exception(); err != nil {
		return 0, err
	}
	defer env.DeleteLocalRef(s)
	v := env.CallStaticObjectMethodA(uriMethods.class, uriMethods.parse, jni.Ref(s))
	return URI(v), env.Exception()
}

func (u URI) Scheme(env jni.Env) (string, error) {
	return stringMethod(env, jni.Object(u), uriMethods.scheme)
}
func (u URI) Authority(env jni.Env) (string, error) {
	return stringMethod(env, jni.Object(u), uriMethods.authority)
}
func (r ContentResolver) GetType(env jni.Env, u URI) (string, error) {
	return stringMethod(env, jni.Object(r), resolverMethods.getType, jni.Ref(jni.Object(u)))
}

func stringMethod(env jni.Env, obj jni.Object, method jni.Method, args ...jni.Value) (string, error) {
	v := env.CallObjectMethodA(obj, method, args...)
	if err := env.Exception(); err != nil || v == 0 {
		return "", err
	}
	defer env.DeleteLocalRef(v)
	return env.String(v), env.Exception()
}

// HasStreamType negotiates one exact format without materializing all
// advertised types in Go. The provider is external, so verify its response.
func (r ContentResolver) HasStreamType(env jni.Env, u URI, name string) (bool, error) {
	key := env.NewString(name)
	if err := env.Exception(); err != nil {
		return false, err
	}
	defer env.DeleteLocalRef(key)
	array := env.CallObjectMethodA(jni.Object(r), resolverMethods.getStreamTypes, jni.Ref(jni.Object(u)), jni.Ref(key))
	if err := env.Exception(); err != nil || array == 0 {
		return false, err
	}
	defer env.DeleteLocalRef(array)
	for i, n := int32(0), env.GetArrayLength(array); i < n; i++ {
		v := env.GetObjectArrayElement(array, i)
		if err := env.Exception(); err != nil {
			return false, err
		}
		if v == 0 {
			continue
		}
		match := int(env.GetStringLength(v)) <= len(name) && env.String(v) == name
		env.DeleteLocalRef(v)
		if err := env.Exception(); err != nil || match {
			return match, err
		}
	}
	return false, nil
}

func (r ContentResolver) OpenTypedAsset(env jni.Env, u URI, name string, signal CancellationSignal) (AssetFileDescriptor, error) {
	key := env.NewString(name)
	if err := env.Exception(); err != nil {
		return 0, err
	}
	defer env.DeleteLocalRef(key)
	v := env.CallObjectMethodA(jni.Object(r), resolverMethods.openTyped, jni.Ref(jni.Object(u)), jni.Ref(key), jni.Ref(0), jni.Ref(jni.Object(signal)))
	return AssetFileDescriptor(v), env.Exception()
}

func (a AssetFileDescriptor) Close(env jni.Env) error {
	env.CallVoidMethodA(jni.Object(a), assetMethods.close)
	return env.Exception()
}

// Detach transfers ownership of the raw descriptor to the caller, preserving
// the asset's subrange. A negative length means EOF delimits the data.
func (a AssetFileDescriptor) Detach(env jni.Env) (fd int32, start, length int64, err error) {
	start = env.CallLongMethodA(jni.Object(a), assetMethods.start)
	if err = env.Exception(); err != nil {
		return
	}
	length = env.CallLongMethodA(jni.Object(a), assetMethods.length)
	if err = env.Exception(); err != nil {
		return
	}
	p := env.CallObjectMethodA(jni.Object(a), assetMethods.descriptor)
	if err = env.Exception(); err != nil {
		return
	}
	if p == 0 {
		return -1, 0, 0, fmt.Errorf("android: missing asset descriptor")
	}
	defer env.DeleteLocalRef(p)
	fd = env.CallIntMethodA(p, assetMethods.detach)
	err = env.Exception()
	return
}
