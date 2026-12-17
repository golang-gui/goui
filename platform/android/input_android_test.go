package android

import (
	"testing"

	native "github.com/golang-gui/goui/platform/android/libs/android"
	"github.com/golang-gui/goui/platform/events"
)

func TestAndroidKeyboardLayout(t *testing.T) {
	const ctrl = events.ModifierControl
	for _, tc := range []struct {
		name string
		code int32
		base rune
		mods events.Modifiers
		want events.Key
	}{
		{"法语 A 在 Q 键", 45, 'a', ctrl, events.KeyA},
		{"德语 Z 在 Y 键", 53, 'z', ctrl, events.KeyZ},
		{"普通俄文", 31, 'с', 0, events.KeyUnknown},
		{"俄文复制", 31, 'с', ctrl, events.KeyC},
		{"俄文重做", 54, 'я', ctrl | events.ModifierShift, events.KeyZ},
		{"不借用 Ctrl+Alt", 31, 'с', ctrl | events.ModifierAlt, events.KeyUnknown},
		{"不借用死键", 31, -2147483647, ctrl, events.KeyUnknown},
		{"标点优先", 31, ',', ctrl, events.KeyComma},
		{"不根据未知字符猜测", 31, 0, ctrl, events.KeyUnknown},
		{"系统返回键", 4, 0, 0, events.KeyUnknown},
		{"跳转", 61, 0, 0, events.KeyTab},
	} {
		if got, _ := androidKey(tc.code, tc.base, tc.mods); got != tc.want {
			t.Errorf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
}

func TestAndroidKeySequence(t *testing.T) {
	var k keyboard
	down := k.event(1, 31, native.MetaCtrlOn, 'с', 0, true)
	other := k.event(2, 31, 0, 'j', 0, true)
	repeat := k.event(1, 31, native.MetaShiftOn, 'j', 2, true)
	up := k.event(1, 31, 0, 'с', 0, false)
	if down.Key != events.KeyC || down.Repeat || down.Modifiers != events.ModifierControl || other.Key != events.KeyJ ||
		repeat.Key != events.KeyC || !repeat.Repeat || repeat.Modifiers != events.ModifierShift || up.Key != events.KeyC || up.EventType != events.KeyUp || up.Modifiers != 0 {
		t.Fatal("按下、重复和释放未保持同一设备的字母身份", down, other, repeat, up)
	}
	if k.event(1, 31, 0, 'с', 0, true).Key != events.KeyUnknown {
		t.Fatal("释放后保留了快捷键字母")
	}
	if k.event(1, 113, 0, 0, 0, true).Location != events.KeyLocationLeft || k.event(1, 114, 0, 0, 0, true).Location != events.KeyLocationRight || k.event(1, 160, 0, 0, 0, true).Location != events.KeyLocationNumpad {
		t.Fatal("修饰键或小键盘位置错误")
	}
}
