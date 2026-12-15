package gui

import (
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
	native platform.Clipboard
	err    error
}

func newClipboard(native platform.Clipboard) *clipboard {
	return &clipboard{native: native, err: ErrAppNotReady}
}

func (c *clipboard) bind(native platform.Clipboard, err error) {
	if err != nil {
		c.native, c.err = nil, err
		return
	}
	c.native, c.err = native, platform.ErrUnavailable
}

func (c *clipboard) SetText(text string) error {
	if c.native != nil {
		return c.native.SetText(text)
	}
	return c.err
}

func (c *clipboard) RequestText(callback func(text string, err error)) {
	if c.native != nil {
		c.native.RequestText(callback)
	} else {
		callback("", c.err)
	}
}

func (c *clipboard) SetData(data ClipboardData) error {
	if c.native == nil {
		return c.err
	}
	return c.native.SetData(data)
}

func (c *clipboard) RequestData(formats []string, callback func(ClipboardData, error)) {
	if c.native == nil {
		callback(ClipboardData{}, c.err)
		return
	}
	c.native.RequestData(formats, callback)
}

// The application keeps a reporting wrapper even for an unsupported backend.
// Check the service without reading any clipboard contents.
func clipboardAvailable() bool {
	if App == nil {
		return false
	}
	service := App.Clipboard()
	if c, ok := service.(*clipboard); ok {
		return c.native != nil
	}
	return service != nil
}
