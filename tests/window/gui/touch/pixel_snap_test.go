package main

import (
	"os"
	"path/filepath"
	"testing"
)

// 保存选择不会改变当前环境；模拟重新启动后才应用，循环可回到 auto。
func TestPixelSnapPreferenceRestart(t *testing.T) {
	t.Setenv("GOUI_PIXEL_SNAP", "")
	if err := os.Unsetenv("GOUI_PIXEL_SNAP"); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	preference, err := loadPixelSnapPreference(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if preference.current != "auto" || preference.overridden {
		t.Fatalf("初始选择错误：%+v", preference)
	}
	for _, next := range []string{"custom", "none", "auto"} {
		current := preference.current
		if err := preference.cycle(); err != nil {
			t.Fatal(err)
		}
		if preference.current != current || os.Getenv("GOUI_PIXEL_SNAP") != current || preference.next.Get() != next {
			t.Fatal("保存选择改变了当前策略或没有更新下次启动选择")
		}
		if err := os.Unsetenv("GOUI_PIXEL_SNAP"); err != nil {
			t.Fatal(err)
		}
		preference, err = loadPixelSnapPreference(dir, "")
		if err != nil {
			t.Fatal(err)
		}
		if preference.current != next || preference.overridden {
			t.Fatalf("重新启动没有应用 %s：%+v", next, preference)
		}
	}
}

func TestPixelSnapPreferenceOverrides(t *testing.T) {
	for _, tc := range []struct{ environment, argument, want string }{
		{"custom", "", "custom"}, {"none", "auto", "auto"}, {"auto", "none", "none"},
		{"invalid", "", "auto"}, {"", "", "auto"},
	} {
		t.Run(tc.environment+"/"+tc.argument, func(t *testing.T) {
			t.Setenv("GOUI_PIXEL_SNAP", tc.environment)
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "pixel-snap"), []byte("none\n"), 0600); err != nil {
				t.Fatal(err)
			}
			preference, err := loadPixelSnapPreference(dir, tc.argument)
			if err != nil {
				t.Fatal(err)
			}
			if preference.current != tc.want || preference.next.Get() != "none" || !preference.overridden {
				t.Fatalf("启动覆盖错误：当前=%s 保存=%s 覆盖=%t", preference.current, preference.next.Get(), preference.overridden)
			}
		})
	}
}

func TestPixelSnapPreferenceInvalidInput(t *testing.T) {
	t.Setenv("GOUI_PIXEL_SNAP", "auto")
	dir := t.TempDir()
	if _, err := loadPixelSnapPreference(dir, "false"); err == nil {
		t.Fatal("接受了无效启动参数")
	}
	if err := os.WriteFile(filepath.Join(dir, "pixel-snap"), []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadPixelSnapPreference(dir, ""); err == nil {
		t.Fatal("接受了无效的持久化配置")
	}
}
