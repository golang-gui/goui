package android

import (
	"testing"
	"unsafe"
)

func TestNativeWindowARM64Layout(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("当前只验收 64 位 Android ABI")
	}
	var b WindowBuffer
	if unsafe.Sizeof(b) != 48 || unsafe.Offsetof(b.Bits) != 16 || unsafe.Sizeof(Rect{}) != 16 {
		t.Fatalf("NDK 公共布局不匹配：buffer=%d", unsafe.Sizeof(b))
	}
}
