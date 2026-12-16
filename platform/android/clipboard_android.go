package android

import (
	"errors"
	"os"
	"path/filepath"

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
	if env.PushLocalFrame(48) != jni.OK {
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
	text, hasText := data.Text()
	html, rich := data.Bytes(common.ClipboardHTML)
	if err := validateClipboardHTML(html); err != nil {
		return err
	}
	return c.withManager(func(env jni.Env, m sdk.ClipboardManager) error {
		var clip sdk.ClipData
		var err error
		names := data.Formats()
		if streams := streamFormats(names); len(streams) > 0 {
			if err = sdk.InitContentResolver(env); err != nil {
				return err
			}
			activity := androidApplication.activity.object
			pkg, err := sdk.Context(activity).GetPackageName(env)
			if err != nil {
				return err
			}
			if pkg == "" {
				return common.ErrUnavailable
			}
			cache, err := activityCacheDirectory(env, activity)
			if err != nil {
				return err
			}
			token, err := publishClip(cache, data, streams)
			if err != nil {
				return err
			}
			// Until submission, no consumer can have acquired this URI.
			submitted := false
			defer func() {
				if !submitted {
					_ = os.RemoveAll(filepath.Join(cache, clipDirectory, token))
				}
			}()
			uri, err := sdk.ParseURI(env, "content://"+pkg+".goui.clipboard/v1/"+token)
			if err != nil {
				return err
			}
			if uri == 0 {
				return common.ErrUnavailable
			}
			var plain, markup *string
			if hasText {
				plain = &text
			}
			if rich {
				s := string(html)
				markup = &s
			}
			clip, err = sdk.NewURIClip(env, names, plain, markup, uri)
			if err != nil {
				return err
			}
			if clip == 0 {
				return common.ErrUnavailable
			}
			submitted = true
		} else if rich {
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
	async := false
	if err == nil {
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
			if err := validateClipRead(data); err != nil {
				return err
			}
			streams := streamFormats(names)
			if len(streams) == 0 {
				return nil
			}
			uri, err := item.URI(env)
			if err != nil || uri == 0 {
				return err
			}
			if err = sdk.InitContentResolver(env); err != nil {
				return err
			}
			scheme, err := uri.Scheme(env)
			if err != nil || scheme != "content" {
				return err
			}
			stamp, err := clip.Timestamp(env)
			if err != nil {
				return err
			}
			err = c.readStreams(env, uri, stamp, streams, data, remaining, callback)
			async = err == nil
			return err
		})
	}
	if err != nil {
		data = common.ClipboardData{}
	}
	if !async {
		callback(data, err)
	}
}
