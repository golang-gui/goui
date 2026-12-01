package android

import (
	"errors"
	"fmt"
	"image/color"
	"math"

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

// textAttributes follows TextView's ordinary text defaults: textAppearance is
// read first, then the current Context's textViewStyle overrides it. References
// belong to the caller's local frame. No Activity or theme is cached.
func textAttributes(env jni.Env) (attributes, appearance sdk.TypedArray, err error) {
	if androidApplication.activity == nil {
		return 0, 0, common.ErrUnavailable
	}
	context := sdk.Context(androidApplication.activity.native.Object)
	attrs := []int32{sdk.AttrTextAppearance, sdk.AttrTextSize, sdk.AttrTypeface, sdk.AttrFontFamily}
	attributes, err = context.ObtainStyledAttributes(env, attrs, sdk.AttrTextViewStyle, 0)
	if err != nil {
		return 0, 0, err
	}
	if attributes == 0 {
		return 0, 0, fmt.Errorf("android: text attributes unavailable")
	}
	resource, err := attributes.GetResourceID(env, 0, 0)
	if err == nil && resource != 0 {
		appearance, err = context.ObtainResourceAttributes(env, resource, attrs)
		if err == nil && appearance == 0 {
			err = fmt.Errorf("android: text appearance unavailable")
		}
	}
	if err != nil {
		return 0, 0, errors.Join(err, attributes.Recycle(env))
	}
	return attributes, appearance, nil
}

func recycleTextAttributes(env jni.Env, attributes, appearance sdk.TypedArray) error {
	var err error
	if appearance != 0 {
		err = appearance.Recycle(env)
	}
	return errors.Join(err, attributes.Recycle(env))
}

func (s *Settings) FontFamily() (family string, err error) {
	env, err := s.environment()
	if err != nil {
		return "", err
	}
	if err = sdk.InitFontSettings(env); err != nil {
		return "", err
	}
	if env.PushLocalFrame(16) != jni.OK {
		return "", errors.Join(fmt.Errorf("android: create font settings local frame"), env.Exception())
	}
	defer env.PopLocalFrame(0)
	attributes, appearance, err := textAttributes(env)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, recycleTextAttributes(env, attributes, appearance)) }()
	for _, values := range []sdk.TypedArray{attributes, appearance} {
		if values == 0 {
			continue
		}
		resource, e := values.GetResourceID(env, 3, 0)
		if e != nil {
			return "", e
		}
		if resource != 0 {
			resources, e := sdk.Context(androidApplication.activity.native.Object).GetResources(env)
			if e != nil {
				return "", e
			}
			if resources == 0 {
				return "", fmt.Errorf("android: context resources unavailable")
			}
			kind, e := resources.GetResourceTypeName(env, resource)
			if e != nil {
				return "", e
			}
			// A font resource is a Typeface, not a family name that GOUI's
			// typography API can resolve. Do not return its resource path.
			if kind == "font" {
				return "", common.ErrSettingUnsupported
			}
		}
		family, err = values.GetString(env, 3)
		if err != nil || family != "" {
			return family, err
		}
		face, e := values.GetInt(env, 2, -1)
		if e != nil {
			return "", e
		}
		switch face {
		case -1:
			continue
		case 0, 1:
			return "sans-serif", nil
		case 2:
			return "serif", nil
		case 3:
			return "monospace", nil
		default:
			return "", fmt.Errorf("android: invalid text typeface %d", face)
		}
	}
	// With neither fontFamily nor typeface specified, TextView uses Android's
	// default sans-serif family. This is a native logical family, not a face name.
	return "sans-serif", nil
}

func (s *Settings) FontSize() (size float32, err error) {
	env, err := s.environment()
	if err != nil {
		return 0, err
	}
	if err = sdk.InitFontSettings(env); err != nil {
		return 0, err
	}
	if env.PushLocalFrame(16) != jni.OK {
		return 0, errors.Join(fmt.Errorf("android: create font settings local frame"), env.Exception())
	}
	defer env.PopLocalFrame(0)
	attributes, appearance, err := textAttributes(env)
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, recycleTextAttributes(env, attributes, appearance)) }()
	pixels, err := attributes.GetDimensionPixelSize(env, 1, -1)
	if err != nil {
		return 0, err
	}
	if pixels == -1 && appearance != 0 {
		pixels, err = appearance.GetDimensionPixelSize(env, 1, -1)
		if err != nil {
			return 0, err
		}
	}
	if pixels <= 0 {
		return 0, fmt.Errorf("android: ordinary text size unavailable")
	}
	resources, err := sdk.Context(androidApplication.activity.native.Object).GetResources(env)
	if err != nil {
		return 0, err
	}
	if resources == 0 {
		return 0, fmt.Errorf("android: context resources unavailable")
	}
	metrics, err := resources.GetDisplayMetrics(env)
	if err != nil {
		return 0, err
	}
	if metrics == 0 {
		return 0, fmt.Errorf("android: display metrics unavailable")
	}
	density, err := metrics.Density(env)
	if err != nil {
		return 0, err
	}
	if density <= 0 || math.IsNaN(float64(density)) || math.IsInf(float64(density), 0) {
		return 0, fmt.Errorf("android: invalid font settings density %v", density)
	}
	// TypedArray already applied the native SP conversion (including nonlinear
	// font scaling). Android text renders GOUI points at 96/72 DIP per point.
	return float32(pixels) / density * 72 / 96, nil
}
