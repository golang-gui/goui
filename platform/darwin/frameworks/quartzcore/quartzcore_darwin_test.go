package quartzcore

import (
	"testing"
	"unsafe"
)

func TestFrameRateRangeABI(t *testing.T) {
	var r CAFrameRateRange
	// QuartzCore 原生三个 float，ARM64 以 HFA 按值传入 objc_msgSend。
	if unsafe.Sizeof(r) != 12 || unsafe.Alignof(r) != 4 || unsafe.Offsetof(r.Maximum) != 4 || unsafe.Offsetof(r.Preferred) != 8 {
		t.Fatalf("CAFrameRateRange ABI 不符：size=%d align=%d maximum=%d preferred=%d", unsafe.Sizeof(r), unsafe.Alignof(r), unsafe.Offsetof(r.Maximum), unsafe.Offsetof(r.Preferred))
	}
}
