package main

import (
	"testing"

	"github.com/golang-gui/goui/platform/events"
)

func TestPlatformKeyNames(t *testing.T) {
	for _, tt := range []struct {
		key      events.Key
		modifier events.Modifiers
		name     string
	}{
		{events.KeyWin, events.ModifierWin, "Win"},
		{events.KeySuper, events.ModifierSuper, "Super"},
		{events.KeyCommand, events.ModifierCommand, "Command"},
		{events.KeyOption, events.ModifierOption, "Option"},
		{events.KeyAltGraph, events.ModifierAltGraph, "AltGraph"},
		{events.KeyAlt, events.ModifierAlt, "Alt"},
	} {
		if keyName(tt.key) != tt.name || modifiersName(tt.modifier) != tt.name {
			t.Fatalf("%s: key=%s modifier=%s", tt.name, keyName(tt.key), modifiersName(tt.modifier))
		}
	}
}

func TestMouseCheckRejectsCrossingOnly(t *testing.T) {
	var check mouseCheck
	for range 20 {
		if err := check.pointer(events.PointerEvent{EventType: events.PointerEnter}); err != nil {
			t.Fatal(err)
		}
		if err := check.pointer(events.PointerEvent{EventType: events.PointerLeave}); err != nil {
			t.Fatal(err)
		}
	}
	if check.complete {
		t.Fatal("进入/离开凑够事件数量，却没有验证任何点击或拖动")
	}
	for _, button := range []struct {
		button events.PointerButton
		flag   events.PointerButtons
	}{
		{events.PointerButtonLeft, events.PointerButtonLeftDown},
		{events.PointerButtonRight, events.PointerButtonRightDown},
		{events.PointerButtonMiddle, events.PointerButtonMiddleDown},
	} {
		if err := check.pointer(events.PointerEvent{EventType: events.PointerDown, Button: button.button, Buttons: button.flag}); err != nil {
			t.Fatal(err)
		}
		if button.button == events.PointerButtonLeft {
			if err := check.pointer(events.PointerEvent{EventType: events.PointerMove, Buttons: button.flag}); err != nil {
				t.Fatal(err)
			}
		}
		if err := check.pointer(events.PointerEvent{EventType: events.PointerUp, Button: button.button}); err != nil {
			t.Fatal(err)
		}
	}
	_ = check.pointer(events.PointerEvent{EventType: events.PointerLeave})
	if check.complete {
		t.Fatal("没有滚轮，不能证明与鼠标指针共存")
	}
	check.wheel = true
	_ = check.pointer(events.PointerEvent{EventType: events.PointerLeave})
	if !check.complete {
		t.Fatal("完整输入序列未被识别")
	}
}

func TestMouseCheckRejectsUnpairedOrStaleButtons(t *testing.T) {
	for _, event := range []events.PointerEvent{
		{EventType: events.PointerDown, Button: events.PointerButtonLeft},
		{EventType: events.PointerUp, Button: events.PointerButtonLeft},
		{EventType: events.PointerUp, Button: events.PointerButtonLeft, Buttons: events.PointerButtonLeftDown},
	} {
		var check mouseCheck
		if err := check.pointer(event); err == nil {
			t.Fatal("错误的按钮配对或快照被接受", event)
		}
	}
}

func TestTouchpadCheckRequiresMomentumAndRestart(t *testing.T) {
	var check touchpadCheck
	event := func(delta float32, phase, momentum events.ScrollPhase) events.WheelEvent {
		return events.WheelEvent{DeltaY: delta, Mode: events.WheelDeltaPixel, Continuity: events.WheelContinuityContinuous, Phase: phase, MomentumPhase: momentum}
	}
	for _, e := range []events.WheelEvent{event(.25, events.ScrollBegin, 0), event(.5, events.ScrollUpdate, 0), event(0, events.ScrollEnd, events.ScrollBegin), event(.25, 0, events.ScrollUpdate), event(0, 0, events.ScrollEnd)} {
		if err := check.wheel(e); err != nil {
			t.Fatal(err)
		}
		if check.complete {
			t.Fatal("尚未重新开始就误报通过")
		}
	}
	if !check.ended {
		t.Fatal("缺少完整的首段原生惯性")
	}
	if err := check.wheel(event(.25, events.ScrollBegin, 0)); err != nil || !check.complete {
		t.Fatal("未识别第二次交互", err)
	}
	for _, bad := range []events.WheelEvent{{Mode: events.WheelDeltaStep, DeltaY: 1}, event(0, events.ScrollCancel, 0)} {
		var c touchpadCheck
		if c.wheel(bad) == nil {
			t.Fatal("兼容轮或取消被当作原生验收")
		}
	}
}
