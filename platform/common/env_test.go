package common

import (
	"os"
	"testing"
)

func TestGetPreferScale(t *testing.T) {
	for _, s := range []string{"", "invalid", "0", "-1", "NaN", "Inf", "+Inf", "1e1000"} {
		t.Run(s, func(t *testing.T) {
			t.Setenv("GOUI_PLAT_SCALE", s)
			if got := GetPreferScale(); got != 0 {
				t.Fatalf("无效比例 %q 得到 %v", s, got)
			}
		})
	}
	t.Setenv("GOUI_PLAT_SCALE", "1.5")
	if got := GetPreferScale(); got != 1.5 {
		t.Fatal(got)
	}
	t.Setenv("GOUI_PLAT_SCALE", "2")
	if got := GetPreferScale(); got != 2 {
		t.Fatalf("getter 未实时读取更新后的环境：%g", got)
	}
}

var preferScaleBenchmarkResult float32

func BenchmarkGetPreferScale(b *testing.B) {
	for _, value := range []string{"", "1.5", "invalid"} {
		b.Run(value, func(b *testing.B) {
			b.Setenv("GOUI_PLAT_SCALE", value)
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				preferScaleBenchmarkResult = GetPreferScale()
			}
		})
	}
}

func TestPixelSnapMode(t *testing.T) {
	for _, mode := range []string{"", "auto", "custom", "none", "invalid", "false", "NONE", " none "} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("GOUI_PIXEL_SNAP", mode)
			expected := PixelSnapAuto
			if mode == "none" {
				expected = PixelSnapNone
			} else if mode == "custom" {
				expected = PixelSnapCustom
			}
			if got := GetPixelSnapMode(); got != expected {
				t.Fatalf("当前环境 %q 解析为 %v，预期 %v", mode, got, expected)
			}
		})
	}
	t.Setenv("GOUI_PIXEL_SNAP", "none")
	if err := os.Unsetenv("GOUI_PIXEL_SNAP"); err != nil {
		t.Fatal(err)
	}
	if got := GetPixelSnapMode(); got != PixelSnapAuto {
		t.Fatalf("取消环境配置后模式=%v，预期 auto", got)
	}
}
