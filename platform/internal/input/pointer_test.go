package input

import (
	"testing"
	"time"

	"github.com/golang-gui/goui/platform/events"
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

func TestMillisecondClockWrapAndOrdering(t *testing.T) {
	var clock MillisecondClock
	first := clock.Timestamp(0xfffffff0)
	next := clock.Timestamp(4)
	if next-first != 20*time.Millisecond || first == 0 {
		t.Fatal("毫秒时钟回绕丢失原生间隔", first, next)
	}
	if clock.Timestamp(2) != next-2*time.Millisecond || clock.Timestamp(5) != next+time.Millisecond || clock.Timestamp(5) != next+time.Millisecond {
		t.Fatal("乱序／重复样本改变了时间事实")
	}
}

func TestTouchesPreserveNativeTimeAndClearSyntheticCancel(t *testing.T) {
	var touches Touches
	down, _ := touches.Update(1, events.PointerEvent{EventType: events.PointerDown, Timestamp: time.Second})
	move, _ := touches.Update(1, events.PointerEvent{EventType: events.PointerMove, Timestamp: 2 * time.Second})
	canceled := touches.Cancel()
	if down.Timestamp != time.Second || move.Timestamp != 2*time.Second || len(canceled) != 1 || canceled[0].Timestamp != 0 {
		t.Fatal("原生时间未透传或生命周期取消复用了旧采样时间")
	}
}
