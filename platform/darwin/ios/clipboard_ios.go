package ios

import (
	"errors"

	"github.com/ebitengine/purego/objc"
	"github.com/golang-gui/goui/platform/common"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/foundation"
	ui "github.com/golang-gui/goui/platform/darwin/frameworks/uikit"
	"github.com/golang-gui/goui/platform/darwin/internal/pasteboard"
)

type clipboard struct{ platform *Platform }

func (p *Platform) NewClipboard() (common.Clipboard, error) {
	if p.destroyed {
		return nil, common.ErrUnavailable
	}
	return clipboard{p}, nil
}

// No Scene or pasteboard contents are retained between calls.
func (c clipboard) withPasteboard(fn func(ui.UIPasteboard) error) error {
	if c.platform.destroyed {
		return common.ErrUnavailable
	}
	err := common.ErrUnavailable
	AutoReleasePool(func() {
		if pb := ui.UIPasteboardClassId.GeneralPasteboard(); pb.Valid() {
			err = fn(pb)
		}
	})
	return err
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
	return c.withPasteboard(func(pb ui.UIPasteboard) error {
		names := data.Formats()
		var keys, values []objc.ID
		for _, name := range names {
			if name == common.ClipboardText {
				text, _ := data.Text()
				value := ToNSString(text)
				if !value.Valid() {
					return common.ErrUnavailable
				}
				value.AutoRelease()
				if len(names) == 1 {
					pb.SetString(value)
					return nil
				}
				values = append(values, value.ID)
			} else {
				bytes, _ := data.Bytes(name)
				value := NewNativeData(bytes)
				if !value.Valid() {
					return common.ErrUnavailable
				}
				values = append(values, value.ID)
			}
			key := ToNSString(pasteboard.Type(name))
			if !key.Valid() {
				return common.ErrUnavailable
			}
			key.AutoRelease()
			keys = append(keys, key.ID)
		}
		item := NSDictionaryClassId.DictionaryWithObjects(values, keys)
		if !item.Valid() {
			return common.ErrUnavailable
		}
		items := NSArrayClassId.ArrayWithObjects([]objc.ID{item.ID})
		options := NSDictionaryClassId.DictionaryWithObjects(nil, nil)
		if !items.Valid() || !options.Valid() {
			return common.ErrUnavailable
		}
		pb.SetItems(items, options)
		return nil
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
	if err == nil {
		err = c.withPasteboard(func(pb ui.UIPasteboard) error {
			generation := pb.ChangeCount()
			err := readFirstItem(pb, names, &data)
			if generation != pb.ChangeCount() {
				return common.ErrClipboardChanged
			}
			return err
		})
	}
	if err != nil {
		data = common.ClipboardData{}
	}
	callback(data, err)
}

// Both string and dataForPasteboardType: address the first item. Avoid
// materializing unrelated items or interpreting arbitrary Objective-C objects.
func readFirstItem(pb ui.UIPasteboard, names []string, data *common.ClipboardData) error {
	remaining := uintptr(common.MaxClipboardDataBytes)
	for _, name := range names {
		var value NativeData
		if name == common.ClipboardText {
			text := pb.String()
			if !text.Valid() {
				continue
			}
			if text.Length() > remaining {
				return errors.New("clipboard: text exceeds size limit")
			}
			// A NUL inside NSString must reach Validate, not truncate a C string.
			value = text.DataUsingEncoding(NSUTF8StringEncoding)
			if !value.Valid() {
				return errors.New("clipboard: cannot encode text")
			}
		} else {
			key := ToNSString(pasteboard.Type(name))
			if !key.Valid() {
				return common.ErrUnavailable
			}
			value = pb.DataForType(key)
			key.Release()
			if !value.Valid() {
				continue
			}
		}
		if value.Length() > remaining {
			return errors.New("clipboard: data exceeds size limit")
		}
		bytes := value.Bytes()
		if bytes == nil {
			return errors.New("clipboard: unreadable representation")
		}
		remaining -= uintptr(len(bytes))
		data.SetBytes(name, bytes)
	}
	if len(data.Formats()) == 0 {
		return nil
	}
	return data.Validate()
}
