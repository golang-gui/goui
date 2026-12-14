package win32

import (
	"fmt"
	"math"
	"runtime"
	"testing"

	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/windows/sdk/winapi"
)

// Shift/Ctrl 取消息位，Alt 取消息队列键态的高位；鼠标按钮与滚轮高字不贡献修饰键。
func TestPointerModifiers(t *testing.T) {
	for _, alt := range []struct {
		state winapi.SHORT
		mods  events.Modifiers
	}{{0, 0}, {1, 0}, {-32768, events.ModifierAlt}, {-32767, events.ModifierAlt}} {
		for _, keys := range []struct {
			flags winapi.WPARAM
			mods  events.Modifiers
		}{
			{0, 0},
			{winapi.MK_SHIFT, events.ModifierShift},
			{winapi.MK_CONTROL, events.ModifierControl},
			{winapi.MK_SHIFT | winapi.MK_CONTROL, events.ModifierShift | events.ModifierControl},
		} {
			for _, high := range []winapi.WPARAM{0, 120 << 16, 0xff88 << 16, winapi.XBUTTON1 << 16, winapi.XBUTTON2 << 16} {
				for _, buttons := range []winapi.WPARAM{0, winapi.MK_LBUTTON | winapi.MK_RBUTTON | winapi.MK_MBUTTON | winapi.MK_XBUTTON1 | winapi.MK_XBUTTON2} {
					flags := keys.flags | buttons | high
					t.Run(fmt.Sprintf("alt=%d/wParam=%x", alt.state, flags), func(t *testing.T) {
						state := func(vk int) winapi.SHORT {
							if vk != winapi.VK_MENU {
								t.Fatalf("只应补读 VK_MENU，实际查询 %#x", vk)
							}
							return alt.state
						}
						if got, want := pointerModifiers(flags, state), keys.mods|alt.mods; got != want {
							t.Fatalf("修饰键=%v，期望 %v", got, want)
						}
					})
				}
			}
		}
	}
}

func TestConsumedQueuedKey(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const hwnd winapi.HWND = 1
	previous := windowMap[hwnd]
	t.Cleanup(func() {
		if previous != nil {
			windowMap[hwnd] = previous
		} else {
			delete(windowMap, hwnd)
		}
	})
	calls := 0
	w := &Window{hwnd: hwnd, onEvent: func(event events.Event) {
		e := event.(events.KeyEvent)
		if e.EventType != events.KeyDown || e.Key != events.KeyS || e.Handled == nil {
			t.Fatalf("unexpected key: %+v", e)
		}
		calls++
		e.PreventDefault()
	}}
	windowMap[hwnd] = w
	// 只读取当前线程的键盘状态，不需要真实 HWND 或桌面。
	// 原生 TranslateMessage 路径由窗口例程验证。
	dispatchMessage(&winapi.MSG{Hwnd: hwnd, Message: winapi.WM_KEYDOWN, WParam: 'S'})
	if calls != 1 {
		t.Fatalf("key delivered %d times", calls)
	}
}

func TestLogicalWindowsLetters(t *testing.T) {
	// wParam 已按当前 Windows 键盘布局翻译；改变物理扫描码，确认 GOUI 不撤销布局映射。
	for _, tt := range []struct {
		vk   int
		scan uintptr
		want events.Key
	}{
		{'A', 0x10, events.KeyA}, // 法语布局的 A 位于美式 Q 的位置。
		{'Q', 0x1e, events.KeyQ},
		{'Y', 0x2c, events.KeyY}, // 德语布局的 Y 位于美式 Z 的位置。
		{'Z', 0x15, events.KeyZ},
	} {
		key, location := keyFromVirtualKey(tt.vk, winapi.LPARAM(tt.scan<<16))
		if key != tt.want || location != events.KeyLocationStandard {
			t.Fatalf("VK %d scan %x: %v/%v", tt.vk, tt.scan, key, location)
		}
	}
}

// 只验证映射与状态，不需要原生窗口或桌面会话。
func TestWindowsLogoKey(t *testing.T) {
	for _, tt := range []struct {
		vk       int
		location events.KeyLocation
	}{
		{winapi.VK_LWIN, events.KeyLocationLeft},
		{winapi.VK_RWIN, events.KeyLocationRight},
	} {
		key, location := keyFromVirtualKey(tt.vk, 0)
		if key != events.KeyWin || location != tt.location {
			t.Fatalf("VK %#x: key=%v location=%v; want Win location=%v", tt.vk, key, location, tt.location)
		}
		pressed := map[int]bool{winapi.VK_LCONTROL: true, tt.vk: true}
		state := func(vk int) winapi.SHORT {
			if pressed[vk] {
				return -32768
			}
			return 0
		}
		if got := keyModifiers(state); got != events.ModifierControl|events.ModifierWin {
			t.Fatalf("key down modifiers: %v", got)
		}
		delete(pressed, tt.vk)
		if got := keyModifiers(state); got != events.ModifierControl {
			t.Fatalf("key up modifiers: %v", got)
		}
	}
	if got := keyModifiers(func(int) winapi.SHORT { return -32768 }); got != events.ModifierShift|events.ModifierControl|events.ModifierAlt|events.ModifierWin {
		t.Fatalf("Windows must only report its native modifiers: %v", got)
	}
}

func TestWindowsSidedModifiers(t *testing.T) {
	for _, tc := range []struct {
		left, right int
		key         events.Key
		modifier    events.Modifiers
	}{
		{winapi.VK_LSHIFT, winapi.VK_RSHIFT, events.KeyShift, events.ModifierShift},
		{winapi.VK_LCONTROL, winapi.VK_RCONTROL, events.KeyControl, events.ModifierControl},
		{winapi.VK_LMENU, winapi.VK_RMENU, events.KeyAlt, events.ModifierAlt},
		{winapi.VK_LWIN, winapi.VK_RWIN, events.KeyWin, events.ModifierWin},
	} {
		for i, sides := range [][2]bool{{true, false}, {true, true}, {false, true}, {false, false}, {true, false}} {
			// 每次调用都是独立的原生消息快照，覆盖获得焦点前按住及在其他窗口释放的按键。
			state := func(vk int) winapi.SHORT {
				if vk == tc.left && sides[0] || vk == tc.right && sides[1] {
					return -32768
				}
				return 1 // 只有低位切换标志不表示按下。
			}
			want := events.Modifiers(0)
			if sides[0] || sides[1] {
				want = tc.modifier
			}
			if got := keyModifiers(state); got != want {
				t.Fatalf("key=%v step=%d modifiers=%v want=%v", tc.key, i, got, want)
			}
		}
		for i, vk := range []int{tc.left, tc.right} {
			key, location := keyFromVirtualKey(vk, 0)
			if key != tc.key || location != events.KeyLocation(int(events.KeyLocationLeft)+i) {
				t.Fatalf("VK=%x key/location=%v/%v", vk, key, location)
			}
		}
	}
}

// 原生编码覆盖720度、65535级；两个采样分别舍入，角度差最多误差一个量化步长。
// 编码样本独立给出，检查方向、度单位、首帧基准和跨半圈的最短增量。
func TestNativeGestureRotationDegrees(t *testing.T) {
	for _, tc := range []struct {
		name       string
		start, end uint64
		want       float32
	}{
		{"顺时针90度", 32768, 24576, 90},
		{"逆时针90度", 24576, 32768, -90},
		{"跨半圈逆时针20度", 48241, 17294, -20},
		{"跨半圈顺时针20度", 17294, 48241, 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var state legacyGesture
			if got := state.updateRotation(tc.start, true); got != 0 {
				t.Fatalf("首帧应仅建立基准，得到%v", got)
			}
			if got := state.updateRotation(tc.end, false); math.Abs(float64(got-tc.want)) > 720.0/65535 {
				t.Fatalf("原生旋转增量=%v度，期望%v度", got, tc.want)
			}
			if got := state.updateRotation(tc.end, false); got != 0 {
				t.Fatalf("重复角度采样产生增量%v", got)
			}
		})
	}
}
