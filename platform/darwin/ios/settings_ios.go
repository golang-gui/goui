package ios

import (
	"fmt"
	"image/color"
	"math"

	"github.com/golang-gui/goui/platform/common"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/foundation"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/uikit"
)

// Settings queries system preferences on the native UI thread. Unsupported
// fields leave fallback policy to the GUI layer.
type Settings struct {
	platform *Platform
}

func (p *Platform) NewSettings() (common.Settings, error) {
	if p == nil || p.destroyed {
		return nil, common.ErrUnavailable
	}
	return &Settings{platform: p}, nil
}

func (s Settings) Composited() (bool, error) {
	if s.platform == nil || s.platform.destroyed {
		return false, common.ErrUnavailable
	}
	// UIKit uses the system layer compositor; the host's own alpha/opaque
	// configuration and transparent-window support remain separate contracts.
	return true, nil
}

func (s Settings) Language() (string, error) {
	if s.platform == nil || s.platform.destroyed {
		return "", common.ErrUnavailable
	}
	languages := NSLocaleClassId.PreferredLanguages()
	if languages.IsNil() || languages.Count() == 0 {
		return "", fmt.Errorf("ios: preferred languages unavailable")
	}
	first := Cast[NSString](languages.ObjectAtIndex(0))
	if first.IsNil() {
		return "", fmt.Errorf("ios: preferred language unavailable")
	}
	value := first.UTF8String()
	if value == "" {
		return "", fmt.Errorf("ios: preferred language is empty")
	}
	return value, nil
}

func (s Settings) ColorScheme() (common.ColorScheme, error) {
	if s.platform == nil || s.platform.destroyed {
		return 0, common.ErrUnavailable
	}
	// Before the Scene connects, use the startup screen. Do not retain a screen
	// across host replacement or read a window's application-controlled override.
	var screen UIScreen
	if !iosHost.window.IsNil() {
		screen = iosHost.window.Screen()
	} else {
		screen = UIScreenClassId.MainScreen()
	}
	if screen.IsNil() {
		return 0, fmt.Errorf("ios: system screen unavailable")
	}
	traits := screen.TraitCollection()
	if !traits.IsNil() {
		switch traits.UserInterfaceStyle() {
		case UIUserInterfaceStyleLight:
			return common.ColorSchemeLight, nil
		case UIUserInterfaceStyleDark:
			return common.ColorSchemeDark, nil
		}
	}
	return 0, fmt.Errorf("ios: system interface style unspecified")
}

func (Settings) AccentColor() (color.Color, error) { return nil, common.ErrSettingUnsupported }

func (s Settings) bodyFont() (UIFont, error) {
	if s.platform == nil || s.platform.destroyed {
		return UIFont{}, common.ErrUnavailable
	}
	font := UIFontClassId.PreferredFontForTextStyle(UIFontTextStyleBody)
	if font.IsNil() {
		return UIFont{}, fmt.Errorf("ios: preferred body font unavailable")
	}
	return font, nil
}

func (s Settings) FontFamily() (string, error) {
	font, err := s.bodyFont()
	if err != nil {
		return "", err
	}
	family := font.FamilyName()
	if family.IsNil() {
		return "", fmt.Errorf("ios: preferred body font family unavailable")
	}
	value := family.UTF8String()
	if value == "" {
		return "", fmt.Errorf("ios: preferred body font family empty")
	}
	return value, nil
}

func (s Settings) FontSize() (float32, error) {
	font, err := s.bodyFont()
	if err != nil {
		return 0, err
	}
	size := float32(font.PointSize())
	if size <= 0 || math.IsNaN(float64(size)) || math.IsInf(float64(size), 0) {
		return 0, fmt.Errorf("ios: invalid preferred body font size %v", size)
	}
	// CoreText consumes GOUI font sizes as native points, matching UIFont.
	return size, nil
}
