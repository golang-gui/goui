package win32

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"strconv"
	"unicode/utf16"
	"unsafe"

	"github.com/golang-gui/goui/platform/common"
	"github.com/golang-gui/goui/platform/windows/sdk/winapi"
)

type clipboard struct{ platform *Platform }

func newClipboard(p *Platform) (common.Clipboard, error) {
	if p.destroyed || p.helperWindow == 0 {
		return nil, common.ErrUnavailable
	}
	return &clipboard{platform: p}, nil
}

func (c *clipboard) SetText(text string) error {
	var data common.ClipboardData
	data.SetText(text)
	return c.SetData(data)
}

func (c *clipboard) SetData(data common.ClipboardData) error {
	if c.platform.destroyed || c.platform.helperWindow == 0 {
		return common.ErrUnavailable
	}
	if err := data.Validate(); err != nil {
		return err
	}

	type entry struct {
		format winapi.UINT
		mem    winapi.HANDLE
	}
	entries := make([]entry, 0, common.MaxClipboardFormats)
	defer func() {
		for _, e := range entries {
			if e.mem != 0 {
				winapi.GlobalFree(e.mem)
			}
		}
	}()

	// Prepare every handle before discarding the clipboard's previous content.
	for _, format := range data.Formats() {
		native := windowsClipboardFormat(format)
		if native == 0 {
			return fmt.Errorf("clipboard: register %s failed", format)
		}
		value, _ := data.Bytes(format)
		wire := encodeClipboardData(format, value)
		mem := winapi.GlobalAlloc(winapi.GMEM_MOVEABLE, uintptr(len(wire)))
		if mem == 0 {
			return errors.New("clipboard: GlobalAlloc failed")
		}
		entries = append(entries, entry{native, mem})
		ptr := winapi.GlobalLock(mem)
		if ptr == nil {
			return errors.New("clipboard: GlobalLock failed")
		}
		copy(unsafe.Slice((*byte)(ptr), len(wire)), wire)
		winapi.GlobalUnlock(mem)
	}
	if !winapi.OpenClipboard(c.platform.helperWindow) {
		return errors.New("clipboard: OpenClipboard failed")
	}
	defer winapi.CloseClipboard()
	if !winapi.EmptyClipboard() {
		return errors.New("clipboard: EmptyClipboard failed")
	}
	for i := range entries {
		e := &entries[i]
		if winapi.SetClipboardData(e.format, e.mem) == 0 {
			return fmt.Errorf("clipboard: SetClipboardData failed for format %d", e.format)
		}
		e.mem = 0 // transferred to the system
	}
	return nil
}

func (c *clipboard) RequestText(callback func(string, error)) {
	c.RequestData([]string{common.ClipboardText}, func(data common.ClipboardData, err error) {
		text, _ := data.Text()
		callback(text, err)
	})
}

func (c *clipboard) RequestData(formats []string, callback func(common.ClipboardData, error)) {
	data, err := c.read(formats)
	callback(data, err)
}

func (c *clipboard) read(formats []string) (common.ClipboardData, error) {
	var data common.ClipboardData
	if c.platform.destroyed {
		return data, common.ErrUnavailable
	}
	formats, err := common.ClipboardFormats(formats)
	if err != nil {
		return data, err
	}
	if !winapi.OpenClipboard(0) {
		return data, errors.New("clipboard: OpenClipboard failed")
	}
	defer winapi.CloseClipboard()

	remaining := common.MaxClipboardDataBytes
	for _, format := range formats {
		native := windowsClipboardFormat(format)
		if native == 0 {
			return common.ClipboardData{}, fmt.Errorf("clipboard: register %s failed", format)
		}
		if !winapi.IsClipboardFormatAvailable(native) {
			continue
		}
		value, err := readClipboardFormat(native, format, remaining)
		if err != nil {
			return common.ClipboardData{}, err
		}
		remaining -= len(value)
		data.SetBytes(format, value)
	}
	if len(data.Formats()) > 0 {
		if err := data.Validate(); err != nil {
			return common.ClipboardData{}, err
		}
	}
	return data, nil
}

func windowsClipboardFormat(format string) winapi.UINT {
	switch format {
	case common.ClipboardText:
		return winapi.CF_UNICODETEXT
	case common.ClipboardHTML:
		return winapi.UINT(winapi.RegisterClipboardFormat("HTML Format"))
	default:
		return winapi.UINT(winapi.RegisterClipboardFormat("GOUI MIME " + format))
	}
}

func encodeClipboardData(format string, value []byte) []byte {
	switch format {
	case common.ClipboardText:
		units := utf16.Encode([]rune(string(value)))
		wire := make([]byte, 2*(len(units)+1))
		for i, unit := range units {
			binary.LittleEndian.PutUint16(wire[2*i:], unit)
		}
		return wire
	case common.ClipboardHTML:
		return encodeClipboardHTML(value)
	default:
		// GlobalSize can include padding. The private format name identifies a
		// length-prefixed payload, preserving empty bytes and trailing NULs.
		return append(binary.LittleEndian.AppendUint32(nil, uint32(len(value))), value...)
	}
}

func readClipboardFormat(native winapi.UINT, format string, remaining int) ([]byte, error) {
	mem := winapi.GetClipboardData(native)
	if mem == 0 {
		return nil, errors.New("clipboard: GetClipboardData failed")
	}
	size := winapi.GlobalSize(mem)
	// The allocation can include native encoding, a header and allocator padding.
	limit := uintptr(remaining + (64 << 10))
	if format == common.ClipboardText {
		limit += uintptr(remaining)
	}
	if size == 0 || size > limit {
		return nil, errors.New("clipboard: invalid or oversized native block")
	}
	ptr := winapi.GlobalLock(mem)
	if ptr == nil {
		return nil, errors.New("clipboard: GlobalLock failed")
	}
	defer winapi.GlobalUnlock(mem)

	raw := unsafe.Slice((*byte)(ptr), size)
	var value []byte
	switch format {
	case common.ClipboardText:
		units := unsafe.Slice((*uint16)(ptr), size/2)
		end := 0
		for end < len(units) && units[end] != 0 {
			end++
		}
		if end == len(units) {
			return nil, errors.New("clipboard: unterminated UTF-16 data")
		}
		value = []byte(string(utf16.Decode(units[:end])))
	case common.ClipboardHTML:
		html, err := decodeClipboardHTML(raw)
		if err != nil {
			return nil, err
		}
		value = bytes.Clone(html)
	default:
		if len(raw) < 4 {
			return nil, errors.New("clipboard: missing private data length")
		}
		n := uint64(binary.LittleEndian.Uint32(raw))
		if n > uint64(remaining) || n > uint64(len(raw)-4) {
			return nil, errors.New("clipboard: invalid private data length")
		}
		value = bytes.Clone(raw[4 : 4+n])
	}
	if len(value) > remaining {
		return nil, errors.New("clipboard: data exceeds size limit")
	}
	return value, nil
}

func encodeClipboardHTML(fragment []byte) []byte {
	const header = "Version:1.0\r\nStartHTML:%010d\r\nEndHTML:%010d\r\nStartFragment:%010d\r\nEndFragment:%010d\r\n"
	const before = "<html><body><!--StartFragment-->"
	const after = "<!--EndFragment--></body></html>"
	startHTML := len(fmt.Sprintf(header, 0, 0, 0, 0))
	startFragment := startHTML + len(before)
	endFragment := startFragment + len(fragment)
	endHTML := endFragment + len(after)
	wire := fmt.Appendf(nil, header, startHTML, endHTML, startFragment, endFragment)
	wire = append(wire, before...)
	wire = append(wire, fragment...)
	wire = append(wire, after...)
	return append(wire, 0)
}

func decodeClipboardHTML(raw []byte) ([]byte, error) {
	startHTML, endHTML, startFragment, endFragment := -1, -1, -1, -1
	headerEnd := 0
	for headerEnd < min(len(raw), 64<<10) && (startHTML < 0 || headerEnd < startHTML) {
		line, _, ok := bytes.Cut(raw[headerEnd:min(len(raw), 64<<10)], []byte{'\n'})
		key, value, field := bytes.Cut(line, []byte{':'})
		if !ok || !field || len(key) == 0 || key[0] == '<' {
			break
		}
		offset := (*int)(nil)
		switch string(key) {
		case "StartHTML":
			offset = &startHTML
		case "EndHTML":
			offset = &endHTML
		case "StartFragment":
			offset = &startFragment
		case "EndFragment":
			offset = &endFragment
		}
		if offset != nil {
			n, err := strconv.Atoi(string(bytes.TrimSpace(value)))
			if err != nil {
				return nil, errors.New("clipboard: invalid HTML offset")
			}
			*offset = n
		}
		headerEnd += len(line) + 1
		if startHTML == -1 && startFragment >= 0 && headerEnd >= startFragment {
			break
		}
	}
	if startFragment < headerEnd || endFragment < startFragment || endFragment > len(raw) ||
		startHTML < -1 || endHTML < -1 || (startHTML >= 0 && (startHTML < headerEnd || startHTML > startFragment)) ||
		(endHTML >= 0 && (endHTML < endFragment || endHTML > len(raw))) {
		return nil, errors.New("clipboard: invalid HTML fragment bounds")
	}
	return raw[startFragment:endFragment], nil
}
