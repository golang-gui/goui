package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/platform/common"
	"github.com/golang-gui/goui/ui"
)

// 选择只持久化，不改变当前环境或已有 Painter；下次启动在创建应用前读取。
type pixelSnapPreference struct {
	path       string
	current    string
	next       ui.State[string]
	overridden bool
}

func validPixelSnap(value string) bool {
	return value == "auto" || value == "custom" || value == "none"
}

func loadPixelSnapPreference(dir, requested string) (*pixelSnapPreference, error) {
	if requested != "" && !validPixelSnap(requested) {
		return nil, fmt.Errorf("无效 PixelSnap 启动参数：%q", requested)
	}
	preference := &pixelSnapPreference{path: filepath.Join(dir, "pixel-snap")}
	data, err := os.ReadFile(preference.path)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	saved := strings.TrimSpace(string(data))
	if err == nil && !validPixelSnap(saved) {
		return nil, fmt.Errorf("无效 PixelSnap 保存配置 %s：%q", preference.path, saved)
	}
	selected := saved
	if selected == "" {
		selected = "auto"
	}
	if environment, present := os.LookupEnv("GOUI_PIXEL_SNAP"); present {
		selected, preference.overridden = environment, true
	}
	if requested != "" {
		selected, preference.overridden = requested, true
	}
	if err := os.Setenv("GOUI_PIXEL_SNAP", selected); err != nil {
		return nil, err
	}
	preference.current = "auto"
	switch common.GetPixelSnapMode() {
	case common.PixelSnapCustom:
		preference.current = "custom"
	case common.PixelSnapNone:
		preference.current = "none"
	}
	if saved == "" {
		saved = preference.current
	}
	preference.next = ui.MakeState(saved)
	return preference, nil
}

func (p *pixelSnapPreference) cycle() error {
	selected := "auto"
	switch p.next.Get() {
	case "auto":
		selected = "custom"
	case "custom":
		selected = "none"
	}
	if err := os.WriteFile(p.path+".tmp", []byte(selected+"\n"), 0600); err != nil {
		return err
	}
	if err := os.Rename(p.path+".tmp", p.path); err != nil {
		return err
	}
	p.next.Set(selected)
	return nil
}

func (p *pixelSnapPreference) caption() string {
	if p.overridden {
		return "PixelSnap: " + p.current + " (override)"
	}
	return "Next start: " + p.next.Get() + " (restart)"
}

func (p *pixelSnapPreference) guiControl() gui.Widget {
	label := gui.NewLabel(p.caption())
	button := gui.NewButton()
	button.SetID("pixel-snap")
	button.SetChild(label)
	button.SetMinSize(geometry.Size{Height: 36})
	button.SetEnabled(!p.overridden)
	button.ConnectClicked(func() {
		must(p.cycle())
		label.SetText(p.caption())
	})
	return button
}

func (p *pixelSnapPreference) uiControl() ui.View {
	return ui.Build(func() ui.View {
		return ui.Button(p.caption()).ID("pixel-snap").MinSize(0, 36).Enabled(!p.overridden).OnClick(func() { must(p.cycle()) })
	})
}
