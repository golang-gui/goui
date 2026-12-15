package android

import (
	"errors"

	"github.com/golang-gui/goui/platform/common"
)

// ClipData.Item requires an explicit plain representation for HTML. Reject
// unsupported combinations before contacting the service or copying payloads.
func validateClip(data common.ClipboardData) error {
	if err := data.Validate(); err != nil {
		return err
	}
	formats := data.Formats()
	// Formats lists text/plain last.
	if formats[len(formats)-1] != common.ClipboardText ||
		len(formats) > 2 || len(formats) == 2 && formats[0] != common.ClipboardHTML {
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
