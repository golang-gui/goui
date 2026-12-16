package common

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/golang-gui/goui/platform/internal/mimetype"
)

// ErrClipboardTimeout means a read exceeded the backend's deadline
// (currently five seconds for X11 selections and Android URI streams).
var ErrClipboardTimeout = errors.New("clipboard: read timed out")

// ErrClipboardChanged means the clipboard contents changed during a read.
var ErrClipboardChanged = errors.New("clipboard: contents changed during read")

const (
	ClipboardText = "text/plain"
	ClipboardHTML = "text/html"

	// MaxClipboardDataBytes bounds the total payload of a clipboard operation.
	MaxClipboardDataBytes = 64 << 20
	// MaxClipboardFormats bounds one clipboard offer or request.
	MaxClipboardFormats = 32
)

// ClipboardData holds alternative representations of one clipboard item.
// Its zero value is empty. Byte inputs and results are copied.
type ClipboardData struct {
	formats map[string][]byte
}

func (d *ClipboardData) SetText(text string) { d.SetBytes(ClipboardText, []byte(text)) }

func (d ClipboardData) Text() (string, bool) {
	value, ok := d.formats[ClipboardText]
	return string(value), ok
}

// SetBytes adds or replaces a representation. MIME names are case insensitive.
// Invalid names or payloads are reported by Clipboard.SetData before publishing.
func (d *ClipboardData) SetBytes(format string, data []byte) {
	if canonical, ok := mimetype.Canonical(format); ok {
		format = canonical
	}
	if d.formats == nil {
		d.formats = make(map[string][]byte)
	}
	d.formats[format] = slices.Clone(data)
}

// Bytes reports whether the format is present, even if its content is empty.
func (d ClipboardData) Bytes(format string) ([]byte, bool) {
	format, ok := mimetype.Canonical(format)
	if !ok {
		return nil, false
	}
	data, ok := d.formats[format]
	return slices.Clone(data), ok
}

// Formats returns the present representations. Plain text is listed last so
// native consumers that choose the first recognized format prefer richer data.
func (d ClipboardData) Formats() []string {
	formats := make([]string, 0, len(d.formats))
	for format := range d.formats {
		if format != ClipboardText {
			formats = append(formats, format)
		}
	}
	sort.Strings(formats)
	if _, ok := d.formats[ClipboardText]; ok {
		formats = append(formats, ClipboardText)
	}
	return formats
}

// Validate checks a nonempty offer before publication.
func (d ClipboardData) Validate() error {
	if len(d.formats) == 0 || len(d.formats) > MaxClipboardFormats {
		return fmt.Errorf("clipboard: invalid number of formats: %d", len(d.formats))
	}
	total := 0
	for format, data := range d.formats {
		if _, err := clipboardFormat(format); err != nil {
			return err
		}
		if len(data) > MaxClipboardDataBytes-total {
			return errors.New("clipboard: data exceeds size limit")
		}
		total += len(data)
		if (format == ClipboardText || format == ClipboardHTML) && (!utf8.Valid(data) || slices.Contains(data, 0)) {
			return fmt.Errorf("clipboard: invalid UTF-8 or NUL in %s", format)
		}
	}
	return nil
}

// ClipboardFormats validates, normalizes and deduplicates a read request in
// caller preference order. Public format names are bare MIME media types.
func ClipboardFormats(formats []string) ([]string, error) {
	if len(formats) == 0 || len(formats) > MaxClipboardFormats {
		return nil, fmt.Errorf("clipboard: invalid number of requested formats: %d", len(formats))
	}
	result := make([]string, 0, len(formats))
	for _, format := range formats {
		name, err := clipboardFormat(format)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(result, name) {
			result = append(result, name)
		}
	}
	return result, nil
}

func clipboardFormat(format string) (string, error) {
	name, ok := mimetype.Canonical(format)
	if !ok || len(name) > 120 || strings.ContainsAny(name, "*;") {
		return "", fmt.Errorf("clipboard: invalid MIME format %q", format)
	}
	return name, nil
}

// Clipboard is the system clipboard. It is thread-affine and must be used on
// the thread that owns the platform.
type Clipboard interface {
	// SetText replaces the clipboard contents with UTF-8 text.
	SetText(text string) error

	// RequestText requests UTF-8 text. Empty or absent text is ("", nil).
	RequestText(callback func(text string, err error))

	// SetData replaces the clipboard contents with every representation in data.
	// The backend takes ownership of its own copies before returning.
	SetData(data ClipboardData) error

	// RequestData reads the requested MIME formats from one clipboard offer.
	// Missing formats are omitted. If a legacy owner cannot provide a coherent
	// multi-format read, the result contains only the first available format
	// in request order. A changed offer observed during the read is an error.
	// Read callbacks are invoked exactly once on the platform thread and may
	// run synchronously. X11 reads and Android URI reads require a live
	// event loop and fail on exit.
	RequestData(formats []string, callback func(ClipboardData, error))
}
