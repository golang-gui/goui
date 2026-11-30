package cocoa

import (
	"errors"
	"fmt"

	"github.com/ebitengine/purego/objc"
	"github.com/golang-gui/goui/platform/common"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/appkit"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/foundation"
)

type clipboard struct{}

func newClipboard() (common.Clipboard, error) {
	return &clipboard{}, nil
}

func (c *clipboard) SetText(text string) error {
	var data common.ClipboardData
	data.SetText(text)
	return c.SetData(data)
}

func (c *clipboard) SetData(data common.ClipboardData) (err error) {
	if err := data.Validate(); err != nil {
		return err
	}
	AutoReleasePool(func() {
		item := NewPasteboardItem()
		defer item.Release()
		for _, format := range data.Formats() {
			value, _ := data.Bytes(format)
			typ := macClipboardType(format)
			var ok bool
			if format == common.ClipboardText {
				ok = macSetString(item, typ, string(value))
			} else {
				ok = macSetData(item, typ, value)
			}
			if !ok {
				err = fmt.Errorf("clipboard: pasteboard item rejected %s", format)
				return
			}
		}
		pb := NSPasteboardClassId.GeneralPasteboard()
		pb.ClearContents()
		if !pb.WriteObjects(Cast[NSArray](NSArray_arrayWithObjects([]objc.ID{item.ID}))) {
			err = errors.New("clipboard: pasteboard rejected item")
		}
	})
	return err
}

func (c *clipboard) RequestText(callback func(string, error)) {
	c.RequestData([]string{common.ClipboardText}, func(data common.ClipboardData, err error) {
		text, _ := data.Text()
		callback(text, err)
	})
}

func (c *clipboard) RequestData(formats []string, callback func(common.ClipboardData, error)) {
	var data common.ClipboardData
	formats, err := common.ClipboardFormats(formats)
	if err != nil {
		callback(data, err)
		return
	}
	AutoReleasePool(func() {
		pb := NSPasteboardClassId.GeneralPasteboard()
		generation := pb.ChangeCount()
		data, err = readMacClipboardItem(pb.Items(), formats)
		if generation != pb.ChangeCount() {
			err = common.ErrClipboardChanged
		}
	})
	if err != nil {
		data = common.ClipboardData{}
	}
	callback(data, err)
}

func readMacClipboardItem(items NSArray, formats []string) (common.ClipboardData, error) {
	var data common.ClipboardData
	for i := uintptr(0); i < items.Count(); i++ {
		item := Cast[PasteboardItem](items.ObjectAtIndex(i))
		remaining := common.MaxClipboardDataBytes
		found := false
		for _, format := range formats {
			typ := ToNSString(macClipboardType(format))
			var value []byte
			var err error
			if format == common.ClipboardText {
				if text := item.String(typ); text.Valid() {
					value = []byte(text.UTF8String())
				}
			} else if native := item.Data(typ); native.Valid() {
				if native.Length() > uintptr(remaining) {
					err = errors.New("clipboard: data exceeds size limit")
				} else if value = native.Bytes(); value == nil {
					err = errors.New("clipboard: unreadable native data")
				}
			}
			typ.Release()
			if err != nil {
				return common.ClipboardData{}, err
			}
			if value == nil {
				continue
			}
			if len(value) > remaining {
				return common.ClipboardData{}, errors.New("clipboard: data exceeds size limit")
			}
			remaining -= len(value)
			data.SetBytes(format, value)
			found = true
		}
		if found {
			return data, data.Validate()
		}
	}
	return data, nil
}

func macClipboardType(format string) string {
	switch format {
	case common.ClipboardText:
		return dragTextType
	case common.ClipboardHTML:
		return "public.html"
	default:
		return macMIMEType(format)
	}
}
