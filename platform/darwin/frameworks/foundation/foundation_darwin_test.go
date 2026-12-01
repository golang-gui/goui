package foundation

import (
	"runtime"
	"testing"

	"github.com/ebitengine/purego/objc"
)

// NSArray 归 Foundation 后，空数组、顺序及首选语言查询无需加载 AppKit。
func TestArrayAndPreferredLanguages(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := InitFoundation(); err != nil {
		t.Fatal(err)
	}
	AutoReleasePool(func() {
		empty := NSArrayClassId.ArrayWithObjects(nil)
		if empty.IsNil() || empty.Count() != 0 {
			t.Fatal("空数组应为有效 NSArray")
		}
		first := ToNSString("fr-CA")
		second := ToNSString("日本語")
		array := NSArrayClassId.ArrayWithObjects([]objc.ID{first.ID, second.ID})
		if array.IsNil() || array.Count() != 2 {
			t.Fatal("数组元素丢失")
		}
		if Cast[NSString](array.ObjectAtIndex(0)).UTF8String() != "fr-CA" || Cast[NSString](array.ObjectAtIndex(1)).UTF8String() != "日本語" {
			t.Fatal("数组顺序或字符串发生变化")
		}
		languages := NSLocaleClassId.PreferredLanguages()
		if languages.IsNil() || languages.Count() == 0 || Cast[NSString](languages.ObjectAtIndex(0)).UTF8String() == "" {
			t.Fatal("首选语言不可读")
		}
	})
}
