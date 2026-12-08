package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
)

// 只保存本用例的下次启动配置；运行中的窗口不改变后端或坐标基准。
type launcherSettings struct {
	View    string
	Painter string
	Scale   string
	Dark    bool
}

func (s launcherSettings) validate() error {
	if s.View != "gui" && s.View != "ui" {
		return fmt.Errorf("unknown view mode %q", s.View)
	}
	switch s.Painter {
	case "", "software", "opengl":
	case "direct2d":
		if runtime.GOOS != "windows" {
			return fmt.Errorf("Direct2D requires Windows")
		}
	default:
		return fmt.Errorf("unknown painter %q", s.Painter)
	}
	if s.Scale != "" {
		value, err := strconv.ParseFloat(s.Scale, 32)
		if err != nil || value <= 0 || math.IsNaN(value) || math.IsInf(value, 0) {
			return fmt.Errorf("invalid scale %q", s.Scale)
		}
	}
	return nil
}

func loadLauncherSettings(path string, defaults launcherSettings) (launcherSettings, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return defaults, nil
	}
	if err != nil {
		return defaults, err
	}
	var settings launcherSettings
	if err := json.Unmarshal(data, &settings); err != nil {
		return defaults, err
	}
	if err := settings.validate(); err != nil {
		return defaults, err
	}
	return settings, nil
}

func saveLauncherSettings(path string, settings launcherSettings) error {
	if err := settings.validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), "settings-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), path)
}
