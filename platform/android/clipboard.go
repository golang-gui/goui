package android

import (
	"errors"
	"slices"

	"github.com/golang-gui/goui/platform/common"
)

// ClipData.Item requires an explicit plain representation for HTML.
func validateClip(data common.ClipboardData) error {
	if err := data.Validate(); err != nil {
		return err
	}
	names := data.Formats()
	if slices.Contains(names, common.ClipboardHTML) && !slices.Contains(names, common.ClipboardText) {
		return common.ErrUnsupported
	}
	return nil
}

// ClipData.Item documents an 800 KB HTML limit. Bound the UTF-8 fragment
// before JNI conversion. The shared Binder buffer can still reject a smaller
// transaction, including its plain representation.
func validateClipboardHTML(html []byte) error {
	if len(html) > 800<<10 {
		return errors.New("clipboard: HTML exceeds Android item size limit")
	}
	return nil
}

// A valid item can have none of the requested representations. In
// particular a plain text item has no HTML representation.
func validateClipRead(data common.ClipboardData) error {
	if len(data.Formats()) == 0 {
		return nil
	}
	return data.Validate()
}
