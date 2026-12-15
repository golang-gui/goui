package sdk

import "github.com/golang-gui/goui/platform/android/libs/jni"

type ClipboardManager jni.Object
type ClipData jni.Object

var clipboardInitialization classBindings
var clipMethods struct {
	class                                           jni.Object
	set, get, plain, count, item, text, stringValue jni.Method
}

func InitClipboard(env jni.Env) error {
	if err := InitSettings(env); err != nil {
		return err
	}
	return clipboardInitialization.init(env, initClipboardManager, initClipData, initClipItem, initCharSequence)
}

func initClipboardManager(env jni.Env) (jni.Object, error) {
	return bindClass(env, "android/content/ClipboardManager", []methodBinding{
		{"getPrimaryClip", "()Landroid/content/ClipData;", &clipMethods.get},
		{"setPrimaryClip", "(Landroid/content/ClipData;)V", &clipMethods.set},
	})
}

func initClipData(env jni.Env) (jni.Object, error) {
	class, err := bindClass(env, "android/content/ClipData", []methodBinding{
		{"getItemCount", "()I", &clipMethods.count},
		{"getItemAt", "(I)Landroid/content/ClipData$Item;", &clipMethods.item},
	}, []methodBinding{{"newPlainText", "(Ljava/lang/CharSequence;Ljava/lang/CharSequence;)Landroid/content/ClipData;", &clipMethods.plain}})
	clipMethods.class = class
	return class, err
}

func initClipItem(env jni.Env) (jni.Object, error) {
	return bindClass(env, "android/content/ClipData$Item", []methodBinding{{"getText", "()Ljava/lang/CharSequence;", &clipMethods.text}})
}

func initCharSequence(env jni.Env) (jni.Object, error) {
	return bindClass(env, "java/lang/CharSequence", []methodBinding{{"toString", "()Ljava/lang/String;", &clipMethods.stringValue}})
}

func NewPlainText(env jni.Env, text string) (ClipData, error) {
	value := env.NewString(text)
	if err := env.Exception(); err != nil {
		return 0, err
	}
	clip := env.CallStaticObjectMethodA(clipMethods.class, clipMethods.plain, jni.Ref(0), jni.Ref(value))
	return ClipData(clip), env.Exception()
}

func (m ClipboardManager) SetPrimaryClip(env jni.Env, clip ClipData) error {
	env.CallVoidMethodA(jni.Object(m), clipMethods.set, jni.Ref(jni.Object(clip)))
	return env.Exception()
}

func (m ClipboardManager) GetPrimaryClip(env jni.Env) (ClipData, error) {
	clip := env.CallObjectMethodA(jni.Object(m), clipMethods.get)
	return ClipData(clip), env.Exception()
}

// FirstText reads only text already in the clip. URI coercion can perform I/O.
func (c ClipData) FirstText(env jni.Env) (string, bool, error) {
	count := env.CallIntMethodA(jni.Object(c), clipMethods.count)
	if err := env.Exception(); err != nil || count < 1 {
		return "", false, err
	}
	item := env.CallObjectMethodA(jni.Object(c), clipMethods.item, jni.Int(0))
	if err := env.Exception(); err != nil || item == 0 {
		return "", false, err
	}
	sequence := env.CallObjectMethodA(item, clipMethods.text)
	if err := env.Exception(); err != nil || sequence == 0 {
		return "", false, err
	}
	value := env.CallObjectMethodA(sequence, clipMethods.stringValue)
	if err := env.Exception(); err != nil || value == 0 {
		return "", false, err
	}
	text := env.String(value)
	return text, true, env.Exception()
}
