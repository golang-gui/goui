package android

import (
	"errors"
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
	service, err := sdk.Context(androidApplication.activity.object).GetSystemService(env, "clipboard")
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
	if err := validateClip(data); err != nil {
		return err
	}
	text, _ := data.Text()
	html, rich := data.Bytes(common.ClipboardHTML)
	if err := validateClipboardHTML(html); err != nil {
		return err
	}
	return c.withManager(func(env jni.Env, m sdk.ClipboardManager) error {
		var clip sdk.ClipData
		var err error
		if rich {
			clip, err = sdk.NewHTMLText(env, text, string(html))
		} else {
			clip, err = sdk.NewPlainText(env, text)
		}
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
	if err == nil && (slices.Contains(names, common.ClipboardText) || slices.Contains(names, common.ClipboardHTML)) {
		err = c.withManager(func(env jni.Env, m sdk.ClipboardManager) error {
			clip, err := m.GetPrimaryClip(env)
			if err != nil || clip == 0 {
				return err
			}
			item, err := clip.FirstItem(env)
			if err != nil || item == 0 {
				return err
			}
			// newHtmlText advertises only text/html even though its item
			// also carries plain text. Inspect the item, not the description.
			remaining := common.MaxClipboardDataBytes
			for _, name := range names {
				var value jni.Object
				switch name {
				case common.ClipboardText:
					value, err = item.Text(env)
				case common.ClipboardHTML:
					value, err = item.HTMLText(env)
				default:
					continue
				}
				if err != nil {
					return err
				}
				if value == 0 {
					continue
				}
				if int(env.GetStringLength(value)) > remaining {
					return errors.New("clipboard: data exceeds size limit")
				}
				text := env.String(value)
				if err = env.Exception(); err != nil {
					return err
				}
				remaining -= len(text)
				if remaining < 0 {
					return errors.New("clipboard: data exceeds size limit")
				}
				data.SetBytes(name, []byte(text))
			}
			return validateClipRead(data)
		})
	}
	if err != nil {
		data = common.ClipboardData{}
	}
	callback(data, err)
}
