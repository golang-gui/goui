package input

import (
	"github.com/golang-gui/goui/platform/events"
	"testing"
)

func TestContactRemovalKeepsOtherDevices(t *testing.T) {
	var contacts Touches
	first, _ := contacts.Update(1<<32|1, events.PointerEvent{EventType: events.PointerDown})
	second, _ := contacts.Update(2<<32|1, events.PointerEvent{EventType: events.PointerDown})
	all := contacts.CancelMatching(func(key uint64) bool { return key>>32 == 1 })
	if len(all) != 1 || all[0].ID != first.ID || all[0].EventType != events.PointerCancel || contacts.Len() != 1 {
		t.Fatal("取消设备影响其他触点")
	}
	up, ok := contacts.Update(2<<32|1, events.PointerEvent{EventType: events.PointerUp})
	if !ok || up.ID != second.ID || contacts.Len() != 0 {
		t.Fatal("另一设备丢失身份")
	}
	next, _ := contacts.Update(1<<32|1, events.PointerEvent{EventType: events.PointerDown})
	if next.ID == first.ID {
		t.Fatal("重新出现的原生身份复用了接触ID")
	}
	e, ok := contacts.CancelOne(1<<32 | 1)
	if !ok || e.ID != next.ID || e.PointerType != events.PointerTypeTouch || e.Button != events.PointerButtonNone {
		t.Fatal("捕获撤销终止事实不完整")
	}
	if _, ok := contacts.CancelOne(1<<32 | 1); ok {
		t.Fatal("重复终止")
	}
}
