package android

import (
	"fmt"
	"image/color"

	"github.com/golang-gui/goui/platform/android/libs/jni"
	"github.com/golang-gui/goui/platform/android/sdk"
	"github.com/golang-gui/goui/platform/common"
	"github.com/golang-gui/goui/platform/internal/androidruntime"
)

// Settings queries system preferences on the native UI thread. Its application
// context, when needed, belongs to Platform and survives Activity replacement.
type Settings struct {
	platform   *Platform
	apiVersion int32
	context    sdk.Context
}

func (p *Platform) NewSettings() (common.Settings, error) {
	if p == nil || p.destroyed {
		return nil, common.ErrUnavailable
	}
	if p.settings == nil {
		p.settings = &Settings{platform: p}
	}
	return p.settings, nil
}

func (s Settings) Composited() (bool, error) {
	if s.platform == nil || s.platform.destroyed {
		return false, common.ErrUnavailable
	}
	// SurfaceFlinger composes Android surfaces. This does not imply that this
	// backend's system host or NewWindow supports a transparent configuration.
	return true, nil
}

func (s *Settings) environment() (jni.Env, error) {
	if s.platform == nil || s.platform.destroyed {
		return 0, common.ErrUnavailable
	}
	env, err := androidruntime.Environment()
	if err != nil {
		return 0, err
	}
	if err = sdk.InitSettings(env); err != nil {
		return 0, err
	}
	return env, nil
}

func (s *Settings) Language() (string, error) {
	env, err := s.environment()
	if err != nil {
		return "", err
	}
	if env.PushLocalFrame(16) != jni.OK {
		if err = env.Exception(); err != nil {
			return "", err
		}
		return "", fmt.Errorf("android: create settings local frame")
	}
	defer env.PopLocalFrame(0)
	if s.apiVersion == 0 {
		if androidApplication.activity == nil {
			return "", common.ErrUnavailable
		}
		s.apiVersion = androidApplication.activity.native.SDKVersion
	}
	var locales sdk.LocaleList
	if s.apiVersion >= 33 {
		if err = sdk.InitLocaleManager(env); err != nil {
			return "", err
		}
		if s.context == 0 {
			if androidApplication.activity == nil {
				return "", common.ErrUnavailable
			}
			context, err := sdk.Context(androidApplication.activity.native.Object).GetApplicationContext(env)
			if err != nil {
				return "", err
			}
			if context == 0 {
				return "", fmt.Errorf("android: application context unavailable")
			}
			global := env.NewGlobalRef(jni.Object(context))
			if err = env.Exception(); err != nil {
				return "", err
			}
			if global == 0 {
				return "", fmt.Errorf("android: retain application context failed")
			}
			s.context = sdk.Context(global)
		}
		service, err := s.context.GetSystemService(env, "locale")
		if err != nil {
			return "", err
		}
		if service == 0 {
			return "", fmt.Errorf("android: LocaleManager unavailable")
		}
		manager := sdk.LocaleManager(service)
		locales, err = manager.GetApplicationLocales(env)
		if err != nil {
			return "", err
		}
		if locales == 0 {
			return "", fmt.Errorf("android: application locales unavailable")
		}
		count, err := locales.Size(env)
		if err != nil {
			return "", err
		}
		if count == 0 {
			locales, err = manager.GetSystemLocales(env)
			if err != nil {
				return "", err
			}
		}
	} else {
		config, err := systemConfiguration(env)
		if err != nil {
			return "", err
		}
		locales, err = config.GetLocales(env)
		if err != nil {
			return "", err
		}
	}
	if locales == 0 {
		return "", fmt.Errorf("android: preferred locales unavailable")
	}
	count, err := locales.Size(env)
	if err != nil {
		return "", err
	}
	if count == 0 {
		return "", fmt.Errorf("android: preferred locales empty")
	}
	locale, err := locales.Get(env, 0)
	if err != nil {
		return "", err
	}
	if locale == 0 {
		return "", fmt.Errorf("android: preferred locale unavailable")
	}
	value, err := locale.ToLanguageTag(env)
	if err != nil {
		return "", err
	}
	if value == "" {
		return "", fmt.Errorf("android: preferred language empty")
	}
	return value, nil
}

func (s *Settings) ColorScheme() (common.ColorScheme, error) {
	env, err := s.environment()
	if err != nil {
		return 0, err
	}
	if env.PushLocalFrame(8) != jni.OK {
		if err = env.Exception(); err != nil {
			return 0, err
		}
		return 0, fmt.Errorf("android: create settings local frame")
	}
	defer env.PopLocalFrame(0)
	config, err := systemConfiguration(env)
	if err != nil {
		return 0, err
	}
	mode, err := config.UIMode(env)
	if err != nil {
		return 0, err
	}
	switch mode & sdk.UIModeNightMask {
	case sdk.UIModeNightNo:
		return common.ColorSchemeLight, nil
	case sdk.UIModeNightYes:
		return common.ColorSchemeDark, nil
	default:
		return 0, fmt.Errorf("android: system night mode undefined: %#x", mode)
	}
}

// systemConfiguration returns local references within the caller's JNI frame.
func systemConfiguration(env jni.Env) (sdk.Configuration, error) {
	resources, err := sdk.ResourcesGetSystem(env)
	if err != nil {
		return 0, err
	}
	if resources == 0 {
		return 0, fmt.Errorf("android: system resources unavailable")
	}
	config, err := resources.GetConfiguration(env)
	if err != nil {
		return 0, err
	}
	if config == 0 {
		return 0, fmt.Errorf("android: system configuration unavailable")
	}
	return config, nil
}

func (s *Settings) destroy() {
	if s.context != 0 {
		env, err := androidruntime.Environment()
		if err != nil {
			panic(err)
		}
		env.DeleteGlobalRef(jni.Object(s.context))
		s.context = 0
	}
}

func (Settings) AccentColor() (color.Color, error) { return nil, common.ErrSettingUnsupported }
func (Settings) FontFamily() (string, error)       { return "", common.ErrSettingUnsupported }
func (Settings) FontSize() (float32, error)        { return 0, common.ErrSettingUnsupported }
