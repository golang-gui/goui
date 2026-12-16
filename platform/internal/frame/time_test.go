package frame

import (
	"testing"
	"time"
)

func TestSample(t *testing.T) {
	now := time.Now()
	if got := Sample(now, 991000000, 1000000000); got != now.Add(-9*time.Millisecond) {
		t.Fatalf("帧时间映射错误: %v", got)
	}
	for _, v := range []int64{-1, 0, 1000000001} {
		if !Sample(now, v, 1000000000).IsZero() {
			t.Fatalf("使用了无效帧时间 %d", v)
		}
	}
}
