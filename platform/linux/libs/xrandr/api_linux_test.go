package xrandr

import (
	"testing"
	"unsafe"
)

// 对照 Xrandr.h 的 LP64 布局，不依赖桌面连接。
func TestResourceABI(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("本断言核对 LP64 ABI")
	}
	var mode ModeInfo
	var resource ScreenResources
	var crtc CrtcInfo
	if unsafe.Sizeof(mode) != 80 || unsafe.Offsetof(mode.Name) != 56 || unsafe.Offsetof(mode.ModeFlags) != 72 || unsafe.Sizeof(resource) != 64 || unsafe.Offsetof(resource.Crtcs) != 24 || unsafe.Offsetof(resource.Modes) != 56 || unsafe.Sizeof(crtc) != 64 || unsafe.Offsetof(crtc.Mode) != 24 || unsafe.Offsetof(crtc.Outputs) != 40 {
		t.Fatalf("RandR 资源 ABI 不符：mode=%d resources=%d crtc=%d", unsafe.Sizeof(mode), unsafe.Sizeof(resource), unsafe.Sizeof(crtc))
	}
}
