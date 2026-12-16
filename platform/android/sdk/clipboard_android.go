package sdk

import "github.com/golang-gui/goui/platform/android/libs/jni"

type ClipboardManager jni.Object
type ClipData jni.Object

var clipboardInitialization classBindings
var clipMethods struct {
	class, itemClass                                                     jni.Object
	newClip, newItem, getURI, description, primaryDescription, timestamp jni.Method
	set, get, plain, html, count, item, text, htmlText, stringValue      jni.Method
}

func InitClipboard(env jni.Env) error {
	if err := InitSettings(env); err != nil {
		return err
	}
	return clipboardInitialization.init(env, initClipboardManager, initClipData, initClipItem, initClipDescription, initCharSequence)
}

func initClipboardManager(env jni.Env) (jni.Object, error) {
	return bindClass(env, "android/content/ClipboardManager", []methodBinding{
		{"getPrimaryClipDescription", "()Landroid/content/ClipDescription;", &clipMethods.primaryDescription},
		{"getPrimaryClip", "()Landroid/content/ClipData;", &clipMethods.get},
		{"setPrimaryClip", "(Landroid/content/ClipData;)V", &clipMethods.set},
	})
}

func initClipData(env jni.Env) (jni.Object, error) {
	class, err := bindClass(env, "android/content/ClipData", []methodBinding{
		{"<init>", "(Ljava/lang/CharSequence;[Ljava/lang/String;Landroid/content/ClipData$Item;)V", &clipMethods.newClip},
		{"getDescription", "()Landroid/content/ClipDescription;", &clipMethods.description},
		{"getItemCount", "()I", &clipMethods.count},
		{"getItemAt", "(I)Landroid/content/ClipData$Item;", &clipMethods.item},
	}, []methodBinding{
		{"newPlainText", "(Ljava/lang/CharSequence;Ljava/lang/CharSequence;)Landroid/content/ClipData;", &clipMethods.plain},
		{"newHtmlText", "(Ljava/lang/CharSequence;Ljava/lang/CharSequence;Ljava/lang/String;)Landroid/content/ClipData;", &clipMethods.html},
	})
	clipMethods.class = class
	return class, err
}

func initClipItem(env jni.Env) (jni.Object, error) {
	class, err := bindClass(env, "android/content/ClipData$Item", []methodBinding{
		{"<init>", "(Ljava/lang/CharSequence;Ljava/lang/String;Landroid/content/Intent;Landroid/net/Uri;)V", &clipMethods.newItem},
		{"getUri", "()Landroid/net/Uri;", &clipMethods.getURI},
		{"getText", "()Ljava/lang/CharSequence;", &clipMethods.text},
		{"getHtmlText", "()Ljava/lang/String;", &clipMethods.htmlText},
	})
	clipMethods.itemClass = class
	return class, err
}

func initClipDescription(env jni.Env) (jni.Object, error) {
	return bindClass(env, "android/content/ClipDescription", []methodBinding{{"getTimestamp", "()J", &clipMethods.timestamp}})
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

func NewHTMLText(env jni.Env, text, html string) (ClipData, error) {
	plain := env.NewString(text)
	if err := env.Exception(); err != nil {
		return 0, err
	}
	markup := env.NewString(html)
	if err := env.Exception(); err != nil {
		return 0, err
	}
	clip := env.CallStaticObjectMethodA(clipMethods.class, clipMethods.html, jni.Ref(0), jni.Ref(plain), jni.Ref(markup))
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

type ClipItem jni.Object

func (c ClipData) FirstItem(env jni.Env) (ClipItem, error) {
	count := env.CallIntMethodA(jni.Object(c), clipMethods.count)
	if err := env.Exception(); err != nil || count < 1 {
		return 0, err
	}
	item := env.CallObjectMethodA(jni.Object(c), clipMethods.item, jni.Int(0))
	return ClipItem(item), env.Exception()
}

// Text returns a local String reference. Do not coerce URIs into text here.
func (i ClipItem) Text(env jni.Env) (jni.Object, error) {
	sequence := env.CallObjectMethodA(jni.Object(i), clipMethods.text)
	if err := env.Exception(); err != nil || sequence == 0 {
		return 0, err
	}
	value := env.CallObjectMethodA(sequence, clipMethods.stringValue)
	return value, env.Exception()
}

func (i ClipItem) HTMLText(env jni.Env) (jni.Object, error) {
	value := env.CallObjectMethodA(jni.Object(i), clipMethods.htmlText)
	return value, env.Exception()
}

func NewURIClip(env jni.Env, formats []string, text, html *string, uri URI) (ClipData, error) {
	var plain, markup jni.Object
	if text != nil {
		plain = env.NewString(*text)
		if err := env.Exception(); err != nil {
			return 0, err
		}
	}
	if html != nil {
		markup = env.NewString(*html)
		if err := env.Exception(); err != nil {
			return 0, err
		}
	}
	item := env.NewObjectA(clipMethods.itemClass, clipMethods.newItem, jni.Ref(plain), jni.Ref(markup), jni.Ref(0), jni.Ref(jni.Object(uri)))
	if err := env.Exception(); err != nil || item == 0 {
		return 0, err
	}
	names := env.Strings(formats)
	if err := env.Exception(); err != nil || names == 0 {
		return 0, err
	}
	clip := env.NewObjectA(clipMethods.class, clipMethods.newClip, jni.Ref(0), jni.Ref(names), jni.Ref(item))
	return ClipData(clip), env.Exception()
}

func (i ClipItem) URI(env jni.Env) (URI, error) {
	v := env.CallObjectMethodA(jni.Object(i), clipMethods.getURI)
	return URI(v), env.Exception()
}

func clipTimestamp(env jni.Env, object jni.Object, method jni.Method) (int64, error) {
	d := env.CallObjectMethodA(object, method)
	if err := env.Exception(); err != nil || d == 0 {
		return 0, err
	}
	defer env.DeleteLocalRef(d)
	t := env.CallLongMethodA(d, clipMethods.timestamp)
	return t, env.Exception()
}

func (d ClipData) Timestamp(env jni.Env) (int64, error) {
	return clipTimestamp(env, jni.Object(d), clipMethods.description)
}

func (m ClipboardManager) PrimaryTimestamp(env jni.Env) (int64, error) {
	return clipTimestamp(env, jni.Object(m), clipMethods.primaryDescription)
}
