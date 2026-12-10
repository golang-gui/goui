package common

import (
	"os"
	"os/exec"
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
}

func TestPixelSnapMode(t *testing.T) {
	const child = "GOUI_TEST_PIXEL_SNAP_DEFAULT"
	if expected := os.Getenv(child); expected != "" {
		wantMode := PixelSnapAuto
		if expected == "custom" {
			wantMode = PixelSnapCustom
		} else if expected == "none" {
			wantMode = PixelSnapNone
		}
		if GetPixelSnapMode() != wantMode {
			t.Fatalf("进程模式=%v，预期 %v", GetPixelSnapMode(), wantMode)
		}
		changed := "none"
		if wantMode != PixelSnapAuto {
			changed = "auto"
		}
		t.Setenv("GOUI_PIXEL_SNAP", changed)
		if GetPixelSnapMode() != wantMode {
			t.Fatal("运行中修改环境变量改变了启动策略")
		}
		return
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"", "auto", "custom", "none", "invalid", "false", "NONE", " none "} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("GOUI_PIXEL_SNAP", mode)
			expected := "auto"
			if mode == "none" || mode == "custom" {
				expected = mode
			}
			t.Setenv(child, expected)
			command := exec.Command(executable, "-test.run=^TestPixelSnapMode$")
			if output, err := command.CombinedOutput(); err != nil {
				t.Fatalf("配置 %q 子进程失败：%v\n%s", mode, err, output)
			}
		})
	}
}
