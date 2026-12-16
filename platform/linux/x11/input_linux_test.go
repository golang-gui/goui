package x11

import (
	"github.com/golang-gui/goui/platform/linux/libs/xi"
	"math"
	"slices"
	"testing"
	"unsafe"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/linux/libs/xlib"
)

func TestX11AltGraphState(t *testing.T) {
	previous := platform
	t.Cleanup(func() { platform = previous })
	// 用户可以将 Level3 映射至其他槽位，不能假定总是 Mod5。
	platform = &Platform{altGraphMasks: [4]uint32{xlib.Mod3Mask}}
	if got := modifiersFromState(xlib.ControlMask | xlib.Mod3Mask); got != events.ModifierControl|events.ModifierAltGraph {
		t.Fatalf("Control+Level3 = %v", got)
	}
	if got := modifiersFromState(xlib.Mod5Mask); got != 0 {
		t.Fatalf("unmapped Mod5 treated as AltGraph: %v", got)
	}
	key, location := keyFromKeysym(xlib.XK_ISO_Level3_Shift, 0, 0)
	if key != events.KeyAltGraph || location != events.KeyLocationStandard {
		t.Fatalf("Level3 key = %v/%v", key, location)
	}
	w := &Window{}
	if got := w.keyModifiers(events.KeyDown, key, 92, 0); got != events.ModifierAltGraph {
		t.Fatalf("Level3 press = %v", got)
	}
	if got := w.keyModifiers(events.KeyUp, key, 92, xlib.Mod3Mask); got != 0 {
		t.Fatalf("Level3 release = %v", got)
	}
}

func TestLogicalX11Letters(t *testing.T) {
	for _, tt := range []struct {
		sym  xlib.KeySym
		want events.Key
	}{
		{'a', events.KeyA}, {'A', events.KeyA}, {'q', events.KeyQ},
		{'z', events.KeyZ}, {'y', events.KeyY}, {0x6c6, events.KeyUnknown},
	} {
		key, location := keyFromKeysym(tt.sym, 0, 0)
		if key != tt.want || location != events.KeyLocationStandard {
			t.Fatalf("keysym %x: %v/%v", tt.sym, key, location)
		}
	}
	for group := uint32(0); group < 4; group++ {
		if got := keyboardGroup(group<<13 | xlib.ShiftMask | xlib.LockMask | xlib.ControlMask | xlib.Mod5Mask); got != group {
			t.Fatalf("group = %d, want %d", got, group)
		}
	}
}

func TestX11AltGraphFollowsEventGroup(t *testing.T) {
	previous := platform
	t.Cleanup(func() { platform = previous })
	// us,cn(altgr-pinyin) 中 Alt_R 贡献 Mod1，但仅在第二组表示 Level3；
	// 独立 Level3 键仍贡献 Mod5。
	platform = &Platform{altGraphMasks: [4]uint32{xlib.Mod5Mask, xlib.Mod1Mask | xlib.Mod5Mask}}
	for _, tc := range []struct {
		state uint32
		want  events.Modifiers
	}{
		{xlib.Mod1Mask, events.ModifierAlt},
		{xlib.Mod5Mask, events.ModifierAltGraph},
		{1<<13 | xlib.Mod1Mask, events.ModifierAlt | events.ModifierAltGraph},
		{1<<13 | xlib.Mod5Mask, events.ModifierAltGraph},
	} {
		if got := modifiersFromState(tc.state); got != tc.want {
			t.Fatalf("state=%x got=%v want=%v", tc.state, got, tc.want)
		}
	}
	w := &Window{}
	platform.modifierMasks[108] = xlib.Mod1Mask
	w.trackKey(108, true, false)
	if got := w.keyModifiers(events.KeyDown, events.KeyAltGraph, 108, 1<<13); got != events.ModifierAlt|events.ModifierAltGraph {
		t.Fatalf("Level3 on Mod1 down: %v", got)
	}
	w.trackKey(108, false, false)
	if got := w.keyModifiers(events.KeyUp, events.KeyAltGraph, 108, 1<<13|xlib.Mod1Mask); got != 0 {
		t.Fatalf("Level3 on Mod1 release retained a contribution: %v", got)
	}
}

func TestX11RepeatState(t *testing.T) {
	w := &Window{}
	if w.trackKey(38, true, false) || !w.trackKey(38, true, false) || w.trackKey(38, false, false) || w.trackKey(38, true, false) {
		t.Fatal("incorrect down/repeat/up state")
	}
	var up, down xlib.Event
	u, d := up.KeyEvent(), down.KeyEvent()
	u.Type, u.KeyCode, u.Time, u.Window = xlib.KeyRelease, 38, 100, 1
	d.Type, d.KeyCode, d.Time, d.Window = xlib.KeyPress, 38, 100, 1
	if !isRepeatPair(&up, &down) {
		t.Fatal("core repeat pair not recognized")
	}
	d.Time++
	if isRepeatPair(&up, &down) {
		t.Fatal("real up/down collapsed")
	}
	d.Time = u.Time
	d.Window++
	if isRepeatPair(&up, &down) {
		t.Fatal("cross-window pair collapsed")
	}
}

func TestX11RepeatThroughXIM(t *testing.T) {
	type step struct {
		down, filtered, repeat, pressed bool
	}
	for _, tc := range []struct {
		name  string
		steps []step
	}{
		{"forward before physical release", []step{
			{true, true, false, false}, // 原始按下发送给 IM 服务器
			{true, false, false, true}, // 首次转发按下，不是重复
			{true, true, false, true},  // 原始自动重复发送给 IM
			{true, false, true, true},  // 转发的自动重复
			{false, true, false, true}, // 原始释放不能提前清空状态
			{false, false, false, false},
			{true, false, false, true}, // 下次独立按下
		}},
		{"forward after physical release", []step{
			{true, true, false, false},
			{false, true, false, false},
			{true, false, false, true},
			{false, false, false, false},
		}},
		{"consumed without forwarding", []step{
			{true, true, false, false},
			{true, true, false, false},
			{false, true, false, false},
			{true, false, false, true},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, other := &Window{}, &Window{}
			for i, s := range tc.steps {
				got := w.trackKey(71, s.down, s.filtered) // 物理 F5
				if got != s.repeat || w.pressedKeys[71] != s.pressed {
					t.Fatalf("step %d: repeat=%v pressed=%v, want %v/%v", i, got, w.pressedKeys[71], s.repeat, s.pressed)
				}
			}
			if other.trackKey(71, true, false) {
				t.Fatal("another window inherited pressed state")
			}
			if w.trackKey(0, true, false) || w.trackKey(256, true, false) || w.pressedKeys[0] {
				t.Fatal("IME commit keycode or invalid code affected repeat tracking")
			}
		})
	}
}

func TestX11RepeatClearsOnFocusOut(t *testing.T) {
	previousPlatform, previousWindows := platform, windowMap
	t.Cleanup(func() { platform, windowMap = previousPlatform, previousWindows })
	w := &Window{} // 无原生句柄，下方焦点分发仅验证逻辑
	platform, windowMap = nil, map[xlib.Window]*Window{1: w}
	w.trackKey(71, true, false)
	w.pressedShortcuts[38] = events.KeyA
	var event xlib.Event
	event.Type = xlib.FocusOut
	event.AnyEvent().Window = 1
	handleEvent(event)
	if w.modifierKeys != [32]byte{} || w.pressedKeys[71] || w.trackKey(71, true, false) {
		t.Fatal("first press after focus loss was treated as repeat")
	}
	if w.pressedShortcuts[38] != events.KeyUnknown {
		t.Fatal("失焦后保留了快捷键回退状态")
	}
}

func TestX11FocusModes(t *testing.T) {
	previousPlatform, previousWindows := platform, windowMap
	t.Cleanup(func() { platform, windowMap = previousPlatform, previousWindows })
	platform = nil
	for _, mode := range []struct {
		name   string
		value  int32
		notify bool
	}{
		{"Normal", xlib.NotifyNormal, true},
		{"Grab", xlib.NotifyGrab, false},
		{"Ungrab", xlib.NotifyUngrab, false},
		{"WhileGrabbed", xlib.NotifyWhileGrabbed, true},
	} {
		for _, focused := range []bool{false, true} {
			name := "Out/"
			if focused {
				name = "In/"
			}
			t.Run(name+mode.name, func(t *testing.T) {
				var got []events.FocusEvent
				w := &Window{wid: 1, dragPress: true, onEvent: func(event events.Event) {
					focus, ok := event.(events.FocusEvent)
					if !ok {
						t.Fatalf("非焦点事件：%T", event)
					}
					got = append(got, focus)
				}}
				windowMap = map[xlib.Window]*Window{1: w}
				w.trackKey(71, true, false)
				w.modifierKeys[37/8] |= 1 << (37 % 8)
				var event xlib.Event
				event.Type = xlib.FocusOut
				if focused {
					event.Type = xlib.FocusIn
				}
				event.FocusChangeEvent().Window = w.wid
				event.FocusChangeEvent().Mode = mode.value
				handleEvent(event)
				if mode.notify {
					if len(got) != 1 || got[0].Focused != focused {
						t.Fatalf("真实焦点变化上报为 %v，期望 Focused=%t", got, focused)
					}
				} else if len(got) != 0 {
					t.Fatalf("临时抓取被误报为窗口焦点变化：%v", got)
				}
				// 抓取期间可能收不到释放，仍需清理按键和原生拖拽起点。
				if !focused && (w.pressedKeys != [256]bool{} || w.modifierKeys != [32]byte{} || w.dragPress) {
					t.Fatal("FocusOut 保留了可能遗漏释放的输入状态")
				}
				if focused && (!w.pressedKeys[71] || w.modifierKeys[37/8] == 0 || !w.dragPress) {
					t.Fatal("FocusIn 意外清除了已有输入状态")
				}
			})
		}
	}
}

func TestX11SidedModifiers(t *testing.T) {
	previous := platform
	t.Cleanup(func() { platform = previous })
	for _, tc := range []struct {
		name     string
		key      events.Key
		mask     uint32
		modifier events.Modifiers
	}{
		{"Shift", events.KeyShift, xlib.ShiftMask, events.ModifierShift},
		{"Control", events.KeyControl, xlib.ControlMask, events.ModifierControl},
		{"Alt", events.KeyAlt, xlib.Mod1Mask, events.ModifierAlt},
		{"Super", events.KeySuper, xlib.Mod4Mask, events.ModifierSuper},
		{"AltGraph", events.KeyAltGraph, xlib.Mod3Mask, events.ModifierAltGraph},
	} {
		t.Run(tc.name, func(t *testing.T) {
			platform = &Platform{altGraphMasks: [4]uint32{xlib.Mod3Mask}}
			// 使用任意 keycode，验证状态来自原生映射，不依赖美式位置或固定左右键。
			platform.modifierMasks[42] = tc.mask
			platform.modifierMasks[109] = tc.mask
			for _, first := range []uint32{42, 109} {
				other := uint32(151) - first
				w := &Window{}
				for i, s := range []struct {
					code   uint32
					down   bool
					before uint32
					want   events.Modifiers
				}{
					{first, true, 0, tc.modifier},
					{other, true, tc.mask, tc.modifier},
					{first, false, tc.mask, tc.modifier},
					{other, false, tc.mask, 0},
				} {
					w.trackKey(s.code, s.down, false)
					typ := events.KeyUp
					if s.down {
						typ = events.KeyDown
					}
					if got := w.keyModifiers(typ, tc.key, s.code, s.before); got != s.want {
						t.Fatalf("first=%d step=%d: modifiers=%v want=%v", first, i, got, s.want)
					}
				}
			}
		})
	}
}

func TestX11ModifierSnapshotAndFiltering(t *testing.T) {
	previousPlatform, previousWindows := platform, windowMap
	t.Cleanup(func() { platform, windowMap = previousPlatform, previousWindows })
	platform = &Platform{}
	platform.modifierMasks[37], platform.modifierMasks[105] = xlib.ControlMask, xlib.ControlMask
	w, other := &Window{}, &Window{}
	windowMap = map[xlib.Window]*Window{1: w, 2: other}
	// Xlib KeymapNotify 不含窗口 ID；焦点／进入快照表示获得焦点前已按住两侧 Control。
	var snapshot xlib.Event
	snapshot.Type = xlib.KeymapNotify
	snapshot.KeymapEvent().KeyVector[37/8] |= 1 << (37 % 8)
	snapshot.KeymapEvent().KeyVector[105/8] |= 1 << (105 % 8)
	snapshot.KeymapEvent().KeyVector[71/8] |= 1 << (71 % 8) // 等待转发的 XIM F5
	handleEvent(snapshot)
	if w.modifierKeys != other.modifierKeys || w.modifierKeys != snapshot.KeymapEvent().KeyVector {
		t.Fatal("keyboard-wide native snapshot not restored")
	}
	if w.trackKey(71, true, false) {
		t.Fatal("snapshot turned first forwarded F5 into repeat")
	}
	w.trackKey(37, false, true) // 被过滤的原始释放不能改变状态。
	if got := w.keyModifiers(events.KeyDown, events.KeyA, 38, xlib.ControlMask); got != events.ModifierControl {
		t.Fatalf("filtered event changed modifier state: %v", got)
	}
	w.trackKey(37, false, false)
	if got := w.keyModifiers(events.KeyUp, events.KeyControl, 37, xlib.ControlMask); got != events.ModifierControl {
		t.Fatalf("released left Control lost held right Control: %v", got)
	}
	w.trackKey(105, false, false)
	if got := w.keyModifiers(events.KeyUp, events.KeyControl, 105, xlib.ControlMask); got != 0 {
		t.Fatalf("last release left stale Control: %v", got)
	}
	var focus xlib.Event
	focus.Type, focus.AnyEvent().Window = xlib.FocusOut, 2
	handleEvent(focus)
	if other.modifierKeys != [32]byte{} {
		t.Fatal("lost focus retained modifier keys")
	}
	// 后续快照替换旧状态，避免保留在其他应用中已经释放的按键。
	snapshot.KeymapEvent().KeyVector = [32]byte{}
	handleEvent(snapshot)
	if w.modifierKeys != [32]byte{} || other.modifierKeys != [32]byte{} {
		t.Fatal("empty snapshot did not replace modifier state")
	}
}

func TestXIScrollClassesAndBaselines(t *testing.T) {
	v := xi.ValuatorClass{Type: xi.ValuatorClassType, SourceID: 12, Number: 11, Value: 40}
	first := xi.ScrollClass{Type: xi.ScrollClassType, SourceID: 12, Number: 3, ScrollType: xi.ScrollVertical, Increment: 1}
	preferred := xi.ScrollClass{Type: xi.ScrollClassType, SourceID: 12, Number: 11, ScrollType: xi.ScrollVertical, Increment: 8, Flags: xi.ScrollPreferred}
	invalid := xi.ScrollClass{Type: xi.ScrollClassType, Number: 4, ScrollType: xi.ScrollHorizontal}
	classes := []*xi.AnyClass{(*xi.AnyClass)(unsafe.Pointer(&first)), nil, (*xi.AnyClass)(unsafe.Pointer(&v)), (*xi.AnyClass)(unsafe.Pointer(&preferred)), (*xi.AnyClass)(unsafe.Pointer(&invalid))}
	axes := scrollAxes(classes)
	if len(axes) != 1 || axes[0].number != 11 || !axes[0].valid || axes[0].delta(42) != .25 || axes[0].delta(41) != -.125 {
		t.Fatal("Preferred轴或原生increment丢失", axes)
	}
	if axes[0].delta(math.NaN()) != 0 || axes[0].valid || axes[0].delta(900) != 0 || axes[0].delta(902) != .25 {
		t.Fatal("无效／重新建立基准发生跳动")
	}
	// 没有 Valuator 首值时不能把零当基准；复制结果不受原生 class 后续改变影响。
	axes = scrollAxes(classes[:1])
	first.Increment = 200
	if len(axes) != 1 || axes[0].valid || axes[0].delta(200) != 0 || axes[0].delta(201) != 1 {
		t.Fatal("首样本或原生内存所有权错误")
	}
}

func TestXIScrollSparseValuesAndPerAxisFallback(t *testing.T) {
	p := &Platform{scrollDevices: map[int32][]scrollAxis{
		10: {{number: 3, direction: xi.ScrollVertical, increment: 8, value: 40, valid: true}},
		11: {{number: 3, direction: xi.ScrollVertical, increment: 2, value: 100, valid: true}, {number: 11, direction: xi.ScrollHorizontal, increment: -4, value: 12, valid: true}},
	}}
	w := &Window{}
	mask := []byte{1<<0 | 1<<3, 1 << 3}
	values := []float64{999, 42, 11}
	buttons := []byte{1 << 2, 1<<0 | 1<<1}
	w.buttons = events.PointerButtonLeftDown
	e := xi.DeviceEvent{Buttons: xi.ButtonState{MaskLen: 2, Mask: &buttons[0]}, SourceID: 10, Valuators: xi.ValuatorState{MaskLen: 2, Mask: &mask[0], Values: &values[0]}, Mods: xi.ModifierState{Effective: int32(xlib.ShiftMask)}}
	wheel, ok := p.xiWheel(w, xi.Motion, e)
	if !ok || wheel.DeltaY != .25 || wheel.DeltaX != 0 || wheel.Mode != events.WheelDeltaStep || wheel.Continuity != events.WheelContinuityContinuous || wheel.Modifiers != events.ModifierShift || wheel.Buttons != events.PointerButtonMiddleDown|events.PointerButtonBackDown|events.PointerButtonForwardDown {
		t.Fatal(wheel, ok)
	}
	// 切换来源独立计算，两个方向同时更新；稀疏mask中的非滚动轴仍须消耗值。
	e.SourceID = 11
	values[1] = 101
	wheel, ok = p.xiWheel(w, xi.Motion, e)
	if !ok || wheel.DeltaY != .5 || wheel.DeltaX != .25 {
		t.Fatal(wheel, ok)
	}
	// 仅纵轴连续时，横向XI按钮仍生效；纵向兼容按钮不能重复滚动。
	e.SourceID = 10
	e.Detail = 5
	if _, ok = p.xiWheel(w, xi.ButtonPress, e); ok {
		t.Fatal("连续纵轴重复消费兼容按钮")
	}
	e.Detail = 7
	wheel, ok = p.xiWheel(w, xi.ButtonPress, e)
	if !ok || wheel.DeltaX != 1 || wheel.Continuity != events.WheelContinuityDiscrete {
		t.Fatal("缺失横轴按钮回退", wheel)
	}
	e.SourceID = 99
	e.Detail = 4
	wheel, ok = p.xiWheel(w, xi.ButtonPress, e)
	if !ok || wheel.DeltaY != -1 {
		t.Fatal("普通轮设备缺少按钮回退", wheel)
	}
	if _, ok = p.xiWheel(w, xi.ButtonRelease, e); ok {
		t.Fatal("释放重复生成滚动")
	}
	delete(p.scrollDevices, 10)
	e.SourceID = 10
	e.Detail = 5
	if _, ok = p.xiWheel(w, xi.ButtonPress, e); !ok {
		t.Fatal("设备撤销后保留了旧轴能力")
	}
}

func TestXIWheelMaskAndCoreFallback(t *testing.T) {
	for _, minor := range []int32{1, 2, 4} {
		p := &Platform{xiMinor: minor}
		all, fallback := p.masterEvents(true), p.masterEvents(false)
		if !slices.Contains(all, int32(xi.Motion)) || !slices.Contains(all, int32(xi.ButtonPress)) || !slices.Contains(all, int32(xi.ButtonRelease)) {
			t.Fatal("XI2.1滚动被触摸版本门槛限制")
		}
		if slices.Contains(all, int32(xi.Enter)) || slices.Contains(all, int32(xi.Leave)) {
			t.Fatal("XI2重复订阅核心进入/离开通知")
		}
		if slices.Contains(all, int32(xi.GesturePinchBegin)) != (minor >= 4) || slices.Contains(fallback, int32(xi.GesturePinchBegin)) != (minor >= 4) || slices.Contains(fallback, int32(xi.Motion)) {
			t.Fatal("订阅合并／回滚覆盖其他能力", all, fallback)
		}
	}
	count := 0
	w := &Window{wid: 1, onEvent: func(event events.Event) {
		if _, ok := event.(events.WheelEvent); ok {
			count++
		}
	}}
	e := xlib.ButtonEvent{Type: xlib.ButtonPress, Button: xlib.Button5}
	w.handleButton(events.PointerDown, &e)
	w.xiScroll = true
	w.handleButton(events.PointerDown, &e)
	w.xiScroll = false
	w.handleButton(events.PointerDown, &e)
	if count != 2 {
		t.Fatal("核心回退／XI去重错误", count)
	}
}

func TestXIMouseDeliverySharesCoreStateAndNativeLifetime(t *testing.T) {
	oldPlatform, oldWindows := platform, windowMap
	t.Cleanup(func() { platform, windowMap = oldPlatform, oldWindows; moveResizePress = nativePress{} })
	p := &Platform{}
	platform = p
	mask := []byte{0, 1} // 后退键已按住；当前主按钮的变化由事件detail表达。
	scale := float64(currentScale())
	e := xi.DeviceEvent{Event: 7, Root: 1, EventX: 12.125 * scale, EventY: 20.25 * scale, RootX: 200.75, RootY: -.25, Time: 123,
		Detail: 1, Buttons: xi.ButtonState{MaskLen: 2, Mask: &mask[0]}, Mods: xi.ModifierState{Effective: int32(xlib.ControlMask)}}
	var received []events.PointerEvent
	w := &Window{wid: 7}
	windowMap = map[xlib.Window]*Window{7: w}
	w.onEvent = func(value events.Event) {
		pointer := value.(events.PointerEvent)
		received = append(received, pointer)
		if pointer.EventType == events.PointerDown || pointer.EventType == events.PointerMove {
			if moveResizePress.window != w || moveResizePress.event.Time != 123 || moveResizePress.event.XRoot != 200 || moveResizePress.event.YRoot != -1 || moveResizePress.motion != (pointer.EventType == events.PointerMove) {
				t.Fatal("XI2丢失原生移动/拖放上下文", moveResizePress)
			}
			// 重入任何原生分发后不能继续使用外层按压授权。
			handleEvent(xlib.Event{})
			if moveResizePress.window != nil {
				t.Fatal("嵌套分发后保留外层按压")
			}
		} else if moveResizePress.window != nil {
			t.Fatal("释放保留原生授权")
		}
	}
	for _, kind := range []int32{xi.ButtonPress, xi.Motion, xi.ButtonRelease} {
		if kind == xi.Motion {
			mask[0] = 1 << 1
		}
		pointer, native, ok := p.xiPointer(w, kind, e)
		if !ok {
			t.Fatal("普通鼠标输入丢失", kind)
		}
		w.dispatchMouse(pointer, native)
		if moveResizePress.window != nil {
			t.Fatal("回调结束后仍保留原生授权")
		}
	}
	if len(received) != 3 || received[0].EventType != events.PointerDown || received[1].EventType != events.PointerMove || received[2].EventType != events.PointerUp || w.dragPress {
		t.Fatal(received)
	}
	for i, event := range received {
		want := events.PointerButtonBackDown
		if i < 2 {
			want |= events.PointerButtonLeftDown
		}
		if event.Position != (geometry.Point{X: 12.125, Y: 20.25}) || event.Buttons != want || event.Modifiers != events.ModifierControl {
			t.Fatal(i, event)
		}
	}
	// SendEvent不能冒充真实按压来授权窗口移动/原生拖放。
	w.onEvent = func(events.Event) {
		if moveResizePress.window != nil {
			t.Fatal("合成按压取得原生操作授权")
		}
	}
	e.SendEvent = 1
	pointer, native, _ := p.xiPointer(w, xi.ButtonPress, e)
	w.dispatchMouse(pointer, native)
	if w.dragPress {
		t.Fatal("合成按压保留可拖动标记")
	}
}

func TestXIMouseButtonsAndScrollOnlyMotion(t *testing.T) {
	p := &Platform{scrollDevices: map[int32][]scrollAxis{10: {{number: 3, direction: xi.ScrollVertical, increment: 1, value: 0, valid: true}}}}
	w := &Window{wid: 7}
	mask := []byte{1 << 3}
	e := xi.DeviceEvent{Event: 7, Root: 1, SourceID: 10, Valuators: xi.ValuatorState{MaskLen: 1, Mask: &mask[0]}}
	if _, _, ok := p.xiPointer(w, xi.Motion, e); ok {
		t.Fatal("纯滚动轴伪造鼠标移动")
	}
	mask[0] |= 1
	if pointer, _, ok := p.xiPointer(w, xi.Motion, e); !ok || pointer.EventType != events.PointerMove {
		t.Fatal("混合滚动/移动丢失指针分量")
	}
	for number, button := range map[int32]events.PointerButton{1: events.PointerButtonLeft, 2: events.PointerButtonMiddle, 3: events.PointerButtonRight, 8: events.PointerButtonBack, 9: events.PointerButtonForward} {
		e.Detail = number
		down, _, ok := p.xiPointer(w, xi.ButtonPress, e)
		if !ok || down.Button != button || down.Buttons&pointerButtonFlag(button) == 0 {
			t.Fatal("按下未更新原生按钮状态", number, down)
		}
		up, _, ok := p.xiPointer(w, xi.ButtonRelease, e)
		if !ok || up.Button != button || up.Buttons&pointerButtonFlag(button) != 0 {
			t.Fatal("释放未清理按钮状态", number, up)
		}
	}
	for _, number := range []int32{4, 5, 6, 7} {
		e.Detail = number
		if _, _, ok := p.xiPointer(w, xi.ButtonPress, e); ok {
			t.Fatal("轮按钮重复交付PointerDown", number)
		}
	}
}

func TestX11ShortcutLetters(t *testing.T) {
	const cyrillic = 0x6c6
	// 键码仅是当前测试映射的索引。列为布局组，行分别模拟不同的物理键。
	for _, tc := range []struct {
		name    string
		symbols map[uint8][4]xlib.KeySym
		group   int
		want    map[int]events.Key
	}{
		{"法语优先于美式", map[uint8][4]xlib.KeySym{
			24: {'a', cyrillic, 'q'}, 38: {'q', cyrillic, 'a'},
			47: {'m', cyrillic, ';'}, 58: {',', cyrillic, 'm'},
		}, 1, map[int]events.Key{24: events.KeyA, 38: events.KeyQ, 47: events.KeyM, 58: events.KeyUnknown}},
		{"德语布局在后", map[uint8][4]xlib.KeySym{
			29: {cyrillic, 'z'}, 52: {cyrillic, 'y'},
		}, 0, map[int]events.Key{29: events.KeyZ, 52: events.KeyY}},
		{"当前组已有土耳其语 i", map[uint8][4]xlib.KeySym{
			31: {'i', 0x2b9}, 48: {'\'', 'i'},
		}, 1, map[int]events.Key{31: events.KeyUnknown, 48: events.KeyUnknown}},
		{"不为死键、空键或已知标点补字母", map[uint8][4]xlib.KeySym{
			21: {'e', 0xfe52}, 22: {'f', 0}, 23: {'k', ','}, 24: {'z', 0x01000444},
		}, 1, map[int]events.Key{21: events.KeyUnknown, 22: events.KeyUnknown, 23: events.KeyUnknown, 24: events.KeyZ}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			keys := buildShortcutLetters(func(code uint8, state uint32) (xlib.KeySym, uint32, bool) {
				sym := tc.symbols[code][keyboardGroup(state)]
				return sym, 0, sym != 0
			}, func() [256][4]byte {
				t.Fatal("存在拉丁字母时不应查询物理键名")
				return [256][4]byte{}
			})
			for code, want := range tc.want {
				if got := keys[tc.group][code]; got != want {
					t.Errorf("键码 %d 回退为 %v，期望 %v", code, got, want)
				}
			}
		})
	}
}

func TestX11ShortcutPositionFallback(t *testing.T) {
	// 故意使用与 evdev 不同的键码，验证位置取自服务端的 XKB 键名。
	cases := []struct {
		name string
		want events.Key
	}{
		{"AC01", events.KeyA}, {"AB01", events.KeyZ}, {"AB02", events.KeyX},
		{"AB03", events.KeyC}, {"AB04", events.KeyV}, {"AD06", events.KeyY},
		{"AD10", events.KeyP}, {"AC10", events.KeyUnknown}, {"FK01", events.KeyUnknown},
	}
	keys := buildShortcutLetters(func(code uint8, state uint32) (xlib.KeySym, uint32, bool) {
		return 0x6c6, 0, true
	}, func() (names [256][4]byte) {
		for i, tc := range cases {
			copy(names[i+60][:], tc.name)
		}
		return
	})
	for i, tc := range cases {
		if got := keys[0][i+60]; got != tc.want {
			t.Errorf("键名 %s 回退为 %v，期望 %v", tc.name, got, tc.want)
		}
	}
	if keys[0][38] != events.KeyUnknown {
		t.Fatal("没有键名时猜测了美式数字键码")
	}
}

func TestX11ShortcutKeyLifetime(t *testing.T) {
	previous := platform
	t.Cleanup(func() { platform = previous })
	platform = &Platform{shortcutLetters: &shortcutLetters{}, altGraphMasks: [4]uint32{1: xlib.Mod3Mask}}
	platform.shortcutLetters[1][38] = events.KeyA
	const group = 1 << 13
	const ctrl = group | xlib.ControlMask
	w := &Window{}
	for _, state := range []uint32{group, ctrl | xlib.Mod3Mask, ctrl | xlib.Mod1Mask, ctrl | xlib.Mod4Mask} {
		if got := w.resolveShortcut(events.KeyUnknown, 38, state, events.KeyDown, false); got != events.KeyUnknown {
			t.Errorf("修饰状态 %#x 意外回退到 %v", state, got)
		}
	}
	if got := w.resolveShortcut(events.KeyQ, 38, ctrl, events.KeyDown, false); got != events.KeyQ {
		t.Fatal("覆盖了当前布局的逻辑键")
	}
	for _, state := range []uint32{ctrl, ctrl | xlib.ShiftMask | xlib.LockMask} {
		if got := w.resolveShortcut(events.KeyUnknown, 38, state, events.KeyDown, false); got != events.KeyA {
			t.Fatalf("首次按下 %v", got)
		}
		if got := w.resolveShortcut(events.KeyUnknown, 38, group, events.KeyDown, true); got != events.KeyA {
			t.Fatalf("自动重复 %v", got)
		}
		if got := w.resolveShortcut(events.KeyUnknown, 38, group, events.KeyUp, false); got != events.KeyA {
			t.Fatalf("先松开 Ctrl 后释放字母 %v", got)
		}
		if got := w.resolveShortcut(events.KeyUnknown, 38, ctrl, events.KeyUp, false); got != events.KeyUnknown {
			t.Fatal("孤立释放继承上次回退")
		}
	}
}
