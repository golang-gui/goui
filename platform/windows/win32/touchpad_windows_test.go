package win32

import (
	"math"
	"runtime"
	"testing"
	"unsafe"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/windows/sdk/com"
	dm "github.com/golang-gui/goui/platform/windows/sdk/directmanipulation"
)

// 只使用 COM 回调对象和原生线程键态查询，不创建窗口或依赖桌面。
func TestTouchpadPhasesAndFractionalDeltas(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var got []events.WheelEvent
	w := &Window{onEvent: func(event events.Event) { got = append(got, event.(events.WheelEvent)) }}
	s := &touchpadInput{window: w, scale: 1.25, zoom: 1, position: geometry.Point{X: 12.5, Y: 30.25}}
	s.content([6]float32{1, 0, 0, 1, 0, 0})
	if len(got) != 0 {
		t.Fatal("空变换启动了滚动")
	}
	s.content([6]float32{1, 0, 0, 1, -.125, -.25})
	s.content([6]float32{1, 0, 0, 1, -.25, -.5})
	s.status(dm.DIRECTMANIPULATION_INERTIA, dm.DIRECTMANIPULATION_RUNNING)
	s.content([6]float32{1, 0, 0, 1, -.5, -.75})
	s.status(dm.DIRECTMANIPULATION_READY, dm.DIRECTMANIPULATION_INERTIA)
	if len(got) != 5 {
		t.Fatalf("阶段事件数=%d，期望5", len(got))
	}
	for i, e := range got {
		if e.Mode != events.WheelDeltaPixel || e.Continuity != events.WheelContinuityContinuous || e.Position != s.position {
			t.Fatalf("事件%d单位或锚点错误：%+v", i, e)
		}
	}
	if got[0].Phase != events.ScrollBegin || got[1].Phase != events.ScrollUpdate || got[2].Phase != events.ScrollEnd || got[2].MomentumPhase != events.ScrollBegin || got[3].MomentumPhase != events.ScrollUpdate || got[4].MomentumPhase != events.ScrollEnd {
		t.Fatal("原生阶段丢失", got)
	}
	if math.Abs(float64(got[0].DeltaX-.1)) > 1e-6 || math.Abs(float64(got[0].DeltaY-.2)) > 1e-6 || math.Abs(float64(got[3].DeltaY-.2)) > 1e-6 {
		t.Fatal("小数、方向或DPI换算错误", got)
	}
	if s.scrolling || s.momentum || s.animating {
		t.Fatal("自然结束未清理状态")
	}
}

func TestTouchpadResetCancelAndReentry(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for _, mode := range []string{"reset", "cancel", "invalid", "destroy", "new-contact"} {
		var got []events.WheelEvent
		w := &Window{}
		s := &touchpadInput{window: w, scale: 1, zoom: 1}
		w.onEvent = func(event events.Event) { got = append(got, event.(events.WheelEvent)) }
		s.content([6]float32{1, 0, 0, 1, 0, -.25})
		switch mode {
		case "reset":
			s.resetting = true
			s.content([6]float32{1, 0, 0, 1, 0, 0})
			s.status(dm.DIRECTMANIPULATION_READY, dm.DIRECTMANIPULATION_RUNNING)
			if len(got) != 1 || s.resetting {
				t.Fatal("内部复位泄漏为用户输入", got)
			}
		case "cancel":
			s.cancel()
			s.cancel()
			if len(got) != 2 || got[1].Phase != events.ScrollCancel {
				t.Fatal("取消重复或缺失", got)
			}
		case "invalid":
			s.content([6]float32{1, 0, 0, 1, 0, float32(math.NaN())})
			if len(got) != 2 || got[1].Phase != events.ScrollCancel || math.IsNaN(float64(s.y)) {
				t.Fatal("无效原生数据污染输入", got)
			}
		case "destroy":
			w.onEvent = func(event events.Event) { got = append(got, event.(events.WheelEvent)); s.destroy() }
			s.status(dm.DIRECTMANIPULATION_INERTIA, dm.DIRECTMANIPULATION_RUNNING)
			s.status(dm.DIRECTMANIPULATION_READY, dm.DIRECTMANIPULATION_INERTIA)
			s.content([6]float32{1, 0, 0, 1, 0, -1})
			if len(got) != 2 || s.window != nil {
				t.Fatal("销毁后继续发事件", got)
			}
		case "new-contact":
			s.status(dm.DIRECTMANIPULATION_INERTIA, dm.DIRECTMANIPULATION_RUNNING)
			s.status(dm.DIRECTMANIPULATION_RUNNING, dm.DIRECTMANIPULATION_INERTIA)
			s.content([6]float32{1, 0, 0, 1, 0, -.5})
			if len(got) != 4 || got[2].MomentumPhase != events.ScrollEnd || got[3].Phase != events.ScrollBegin {
				t.Fatal("新接触没有结束旧惯性", got)
			}
		}
	}
}

func TestTouchpadCOMIdentityAndLifetime(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	owner := new(touchpadInput)
	h := newTouchpadHandler(owner)
	base := &h.viewport
	var interaction *com.Unknown
	if hr := base.QueryInterface(dm.IID_IDirectManipulationInteractionEventHandler, &interaction); hr.Failed() || interaction != &h.interaction {
		t.Fatal("交互接口查询失败", hr)
	}
	var canonical *com.Unknown
	if hr := interaction.QueryInterface(com.IID_IUnknown, &canonical); hr.Failed() || canonical != base {
		t.Fatal("IUnknown身份不稳定", hr)
	}
	canonical.Release()
	var unknown *com.Unknown
	if hr := base.QueryInterface(com.IID_IDropSource, &unknown); hr != com.E_NOINTERFACE || unknown != nil {
		t.Fatal("错误地报告无关接口", hr)
	}
	runtime.GC()
	if h.refs.Load() != 2 {
		t.Fatal("查询未保留原生引用", h.refs.Load())
	}
	address := uintptr(unsafe.Pointer(base))
	h.owner = nil
	base.Release()
	if touchpadHandlerAt(address) != h {
		t.Fatal("原生仍持有交互接口时提前释放")
	}
	interaction.Release()
	if touchpadHandlerAt(address) != nil {
		t.Fatal("最终Release未解除根引用")
	}
}

func TestTouchpadPinchAndCanceledTail(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var got []events.Event
	w := &Window{onEvent: func(e events.Event) { got = append(got, e) }}
	s := &touchpadInput{window: w, scale: 1, zoom: 1}
	s.content([6]float32{1, 0, 0, 1, 0, -1})
	s.content([6]float32{1.1, 0, 0, 1.1, .5, -2})
	if len(got) != 4 || got[1].(events.WheelEvent).Phase != events.ScrollCancel || got[2].(events.NativeGestureEvent).Phase != events.GestureBegin || got[3].(events.NativeGestureEvent).Scale != 1.1 || got[3].(events.NativeGestureEvent).Source != events.GestureSourceTouchpad {
		t.Fatal("缩放没有独立交付或重复滚动", got)
	}
	s.status(dm.DIRECTMANIPULATION_INERTIA, dm.DIRECTMANIPULATION_RUNNING)
	s.content([6]float32{1.1, 0, 0, 1.1, 1, -3})
	if len(got) != 5 || got[4].(events.NativeGestureEvent).Phase != events.GestureEnd {
		t.Fatal("缩放结束后重新变成滚动", got)
	}
	s.status(dm.DIRECTMANIPULATION_RUNNING, dm.DIRECTMANIPULATION_INERTIA)
	s.zoom = 1
	s.content([6]float32{1, 0, 0, 1, 1, -4})
	s.cancel()
	before := len(got)
	s.content([6]float32{1, 0, 0, 1, 1, -5})
	if len(got) != before {
		t.Fatal("已取消的原生尾部重新开始")
	}
}
