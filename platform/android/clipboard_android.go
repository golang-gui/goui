package android

import (
	"slices"

	"github.com/golang-gui/goui/platform/android/libs/jni"
	"github.com/golang-gui/goui/platform/android/sdk"
	"github.com/golang-gui/goui/platform/common"
	"github.com/golang-gui/goui/platform/internal/androidruntime"
)

type clipboard struct{ platform *Platform }

func (p *Platform) NewClipboard() (common.Clipboard, error) {
	if p.destroyed {
		return nil, common.ErrUnavailable
	}
	return clipboard{p}, nil
}

// Resolve the current Activity for each operation. Neither JNI references nor
// a JNIEnv escape into the callback, which may tear down the application.
func (c clipboard) withManager(fn func(jni.Env, sdk.ClipboardManager) error) error {
	if c.platform.destroyed || androidApplication.activity == nil {
		return common.ErrUnavailable
	}
	env, err := androidruntime.Environment()
	if err != nil {
		return err
	}
	if err = sdk.InitClipboard(env); err != nil {
		return err
	}
	if env.PushLocalFrame(16) != jni.OK {
		if err = env.Exception(); err != nil {
			return err
		}
		return common.ErrUnavailable
	}
	defer env.PopLocalFrame(0)
	service, err := sdk.Context(androidApplication.activity.native.Object).GetSystemService(env, "clipboard")
	if err != nil {
		return err
	}
	if service == 0 {
		return common.ErrUnavailable
	}
	return fn(env, sdk.ClipboardManager(service))
}

func (c clipboard) SetText(text string) error {
	var data common.ClipboardData
	data.SetText(text)
	return c.SetData(data)
}

func (c clipboard) SetData(data common.ClipboardData) error {
	if err := data.Validate(); err != nil {
		return err
	}
	text, ok := data.Text()
	if !ok || len(data.Formats()) != 1 {
		return common.ErrUnsupported
	}
	return c.withManager(func(env jni.Env, m sdk.ClipboardManager) error {
		clip, err := sdk.NewPlainText(env, text)
		if err != nil {
			return err
		}
		if clip == 0 {
			return common.ErrUnavailable
		}
		return m.SetPrimaryClip(env, clip)
	})
}

func (c clipboard) RequestText(callback func(string, error)) {
	c.RequestData([]string{common.ClipboardText}, func(data common.ClipboardData, err error) {
		text, _ := data.Text()
		callback(text, err)
	})
}

func (c clipboard) RequestData(formats []string, callback func(common.ClipboardData, error)) {
	var data common.ClipboardData
	names, err := common.ClipboardFormats(formats)
	if err == nil && slices.Contains(names, common.ClipboardText) {
		err = c.withManager(func(env jni.Env, m sdk.ClipboardManager) error {
			clip, err := m.GetPrimaryClip(env)
			if err != nil || clip == 0 {
				return err
			}
			text, ok, err := clip.FirstText(env)
			if err != nil || !ok {
				return err
			}
			data.SetText(text)
			return data.Validate()
		})
	}
	if err != nil {
		data = common.ClipboardData{}
	}
	callback(data, err)
}
