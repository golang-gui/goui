package gui

import (
	"errors"

	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/common"
)

// ErrClipboardTimeout means the system clipboard owner did not answer in time.
var ErrClipboardTimeout = common.ErrClipboardTimeout

// ErrClipboardChanged means the clipboard contents changed during a read.
var ErrClipboardChanged = common.ErrClipboardChanged

type ClipboardData = platform.ClipboardData

const (
	ClipboardText = common.ClipboardText
	ClipboardHTML = common.ClipboardHTML
)

type Clipboard interface {
	// SetText replaces the clipboard contents with UTF-8 text.
	SetText(text string) error

	// RequestText requests the clipboard's text. The callback is invoked exactly
	// once on the platform thread, callers must not assume it is deferred.
	// Empty or absent text is ("", nil); errors describe read failures.
	RequestText(callback func(text string, err error))

	// SetData publishes all representations of one clipboard item.
	SetData(data ClipboardData) error

	// RequestData reads the requested MIME formats from the same clipboard
	// offer. Missing formats are omitted. Legacy owners may supply only the
	// first available format. The callback runs once on the UI thread, possibly
	// synchronously. If the content changes during reading, it receives an error.
	RequestData(formats []string, callback func(ClipboardData, error))
}

type clipboard struct {
	clipboard platform.Clipboard
}

func newClipboard(platClip platform.Clipboard) clipboard {
	return clipboard{clipboard: platClip}
}

func (c clipboard) SetText(text string) error {
	if c.clipboard != nil {
		return c.clipboard.SetText(text)
	}
	return errors.New("clipboard: unavailable")
}

func (c clipboard) RequestText(callback func(text string, err error)) {
	if c.clipboard != nil {
		c.clipboard.RequestText(callback)
	} else {
		callback("", errors.New("clipboard: unavailable"))
	}
}

func (c clipboard) SetData(data ClipboardData) error {
	if c.clipboard == nil {
		return errors.New("clipboard: unavailable")
	}
	return c.clipboard.SetData(data)
}

func (c clipboard) RequestData(formats []string, callback func(ClipboardData, error)) {
	if c.clipboard == nil {
		callback(ClipboardData{}, errors.New("clipboard: unavailable"))
		return
	}
	c.clipboard.RequestData(formats, callback)
}

// The application keeps a reporting wrapper even for an unsupported backend.
// Check the service without reading any clipboard contents.
func clipboardAvailable() bool {
	if App == nil {
		return false
	}
	service := App.Clipboard()
	if c, ok := service.(clipboard); ok {
		return c.clipboard != nil
	}
	return service != nil
}
