package ios

import (
	"testing"

	"github.com/golang-gui/goui/platform/events"
)

func TestIOSKeyboardLayout(t *testing.T) {
	const cmd = events.ModifierCommand
	for _, tc := range []struct {
		name           string
		code           uintptr
		base, modified string
		mods           events.Modifiers
		want           events.Key
	}{
		{"法语字母", 20, "a", "a", cmd, events.KeyA},
		{"Command 专用布局", 6, "j", "c", cmd, events.KeyC},
		{"Command 大写", 6, "j", "C", cmd | events.ModifierShift, events.KeyC},
		{"普通俄文", 6, "с", "с", 0, events.KeyUnknown},
		{"俄文回退", 6, "с", "с", cmd, events.KeyC},
		{"不借用 Option", 6, "с", "c", cmd | events.ModifierOption, events.KeyUnknown},
		{"不借用 Control", 6, "с", "c", cmd | events.ModifierControl, events.KeyUnknown},
		{"多字符", 6, "аб", "аб", cmd, events.KeyUnknown},
		{"标点优先", 6, ",", ",", cmd, events.KeyComma},
		{"空字符", 6, "", "", cmd, events.KeyUnknown},
		{"方向键", 0x50, "UIKeyInputLeftArrow", "", 0, events.KeyArrowLeft},
	} {
		if got, _ := iosKey(tc.code, tc.base, tc.modified, tc.mods); got != tc.want {
			t.Errorf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
}

func TestIOSKeySequence(t *testing.T) {
	var k keyboard
	down := k.event(6, "с", "с", events.ModifierCommand, true)
	repeat := k.event(6, "j", "j", 0, true)
	up := k.event(6, "", "", 0, false)
	next := k.event(6, "j", "j", 0, true)
	if down.Key != events.KeyC || down.Repeat || repeat.Key != events.KeyC || !repeat.Repeat || repeat.Modifiers != 0 || up.Key != events.KeyC || up.EventType != events.KeyUp || next.Key != events.KeyJ || next.Repeat {
		t.Fatal("释放前不应改变字母身份，释放后应清除记录", down, repeat, up, next)
	}
	if k.event(0xe3, "", "", 0, true).Location != events.KeyLocationLeft || k.event(0xe7, "", "", 0, true).Location != events.KeyLocationRight || k.event(0x58, "", "", 0, true).Location != events.KeyLocationNumpad {
		t.Fatal("修饰键或小键盘位置错误")
	}
}
