package main

import (
	"fmt"
	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/windows/sdk/winapi"
)

func init() { nativeTransformInput = injectTransformTouch; nativeScrollInput = injectScrollTouch }
func injectTransformTouch(host gui.Surface, bounds geometry.Rectangle, stage int) error {
	hwnd := winapi.HWND(host.PlatformWindow().NativeHandle())
	if stage == 0 {
		if !winapi.InitializeTouchInjection(10, 3) {
			return fmt.Errorf("InitializeTouchInjection失败")
		}
		winapi.SetForegroundWindow(hwnd)
	}
	center := bounds.Center()
	points := []geometry.Point{{X: center.X - 40, Y: center.Y}, {X: center.X + 40, Y: center.Y}}
	flags := uint32(winapi.POINTER_FLAG_DOWN | winapi.POINTER_FLAG_INCONTACT | 2)
	if stage > 0 {
		flags = winapi.POINTER_FLAG_UPDATE | winapi.POINTER_FLAG_INCONTACT | 2
		points = []geometry.Point{{X: center.X, Y: center.Y - 80}, {X: center.X, Y: center.Y + 80}}
	}
	if stage == 2 {
		flags = winapi.POINTER_FLAG_UP
	}
	var rect winapi.RECT
	if err := winapi.GetClientRect(hwnd, &rect); err != nil {
		return err
	}
	scale := float32(rect.Right-rect.Left) / host.Snapshot().Bounds.Width
	var contacts []winapi.POINTER_TOUCH_INFO
	for i, p := range points {
		point := winapi.POINT{X: int32(p.X * scale), Y: int32(p.Y * scale)}
		if winapi.ClientToScreen(hwnd, &point) == winapi.FALSE {
			return fmt.Errorf("ClientToScreen失败")
		}
		contacts = append(contacts, winapi.POINTER_TOUCH_INFO{PointerInfo: winapi.POINTER_INFO{PointerType: winapi.PT_TOUCH, PointerID: uint32(i + 1), PointerFlags: flags, PtPixelLocation: point}})
	}
	if !winapi.InjectTouchInput(contacts) {
		return fmt.Errorf("InjectTouchInput阶段%d失败", stage)
	}
	return nil
}

var scrollInjectionReady bool

func injectScrollTouch(host gui.Surface, position geometry.Point, kind events.EventType) error {
	hwnd := winapi.HWND(host.PlatformWindow().NativeHandle())
	if !scrollInjectionReady {
		if !winapi.InitializeTouchInjection(10, 3) {
			return fmt.Errorf("InitializeTouchInjection失败")
		}
		winapi.SetForegroundWindow(hwnd)
		scrollInjectionReady = true
	}
	var rect winapi.RECT
	if err := winapi.GetClientRect(hwnd, &rect); err != nil {
		return err
	}
	scale := float32(rect.Right-rect.Left) / host.Snapshot().Bounds.Width
	point := winapi.POINT{X: int32(position.X * scale), Y: int32(position.Y * scale)}
	if winapi.ClientToScreen(hwnd, &point) == winapi.FALSE {
		return fmt.Errorf("ClientToScreen失败")
	}
	flags := uint32(winapi.POINTER_FLAG_UPDATE | winapi.POINTER_FLAG_INCONTACT | 2)
	if kind == events.PointerDown {
		flags = winapi.POINTER_FLAG_DOWN | winapi.POINTER_FLAG_INCONTACT | 2
	}
	if kind == events.PointerUp {
		flags = winapi.POINTER_FLAG_UP
	}
	// 时间交由系统产生，适配层必须读取采样事实，不能用处理时刻代替。
	if !winapi.InjectTouchInput([]winapi.POINTER_TOUCH_INFO{{PointerInfo: winapi.POINTER_INFO{PointerType: winapi.PT_TOUCH, PointerID: 1, PointerFlags: flags, PtPixelLocation: point}}}) {
		return fmt.Errorf("InjectTouchInput失败，阶段%v", kind)
	}
	return nil
}
