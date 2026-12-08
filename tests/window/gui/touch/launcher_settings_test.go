package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLauncherSettingsRoundTripAndInvalidFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	defaults := launcherSettings{View: "gui"}
	if got, err := loadLauncherSettings(path, defaults); err != nil || got != defaults {
		t.Fatal("首次启动未采用默认设置", got, err)
	}
	want := launcherSettings{View: "ui", Painter: "software", Scale: "1.5", Dark: true}
	if err := saveLauncherSettings(path, want); err != nil {
		t.Fatal(err)
	}
	if got, err := loadLauncherSettings(path, defaults); err != nil || got != want {
		t.Fatal("下次启动未读取保存设置", got, err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []launcherSettings{{View: "invalid"}, {View: "gui", Painter: "invalid"}, {View: "gui", Scale: "0"}, {View: "gui", Scale: "-1"}, {View: "gui", Scale: "NaN"}, {View: "gui", Scale: "+Inf"}} {
		if err := saveLauncherSettings(path, tc); err == nil {
			t.Fatal("非法设置被保存", tc)
		}
		data, err := os.ReadFile(path)
		if err != nil || string(data) != string(before) {
			t.Fatal("校验失败破坏了现有设置", err)
		}
	}
	for _, bad := range []string{`{`, `{"View":"gui","Scale":"NaN"}`} {
		if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if got, err := loadLauncherSettings(path, defaults); err == nil || got != defaults {
			t.Fatal("损坏设置未报告失败并保留默认值", got, err)
		}
		data, _ := os.ReadFile(path)
		if string(data) != bad {
			t.Fatal("读取失败擅自覆盖文件")
		}
	}
}
