package mobile

import (
	"sort"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/common"
)

// Android and UIKit both address the projected document in UTF-16 units.
// Cache counts, never text. Read in bounded spans and retain the prefix on
// editing, so typing at the end of a long document does not scan it again.
type Input struct {
	Client      *common.InputMethodClient
	blocks      []boundary
	Editing     bool
	textChanges int
}

type boundary struct{ bytes, units int }

const blockSize = 4096

func (in *Input) Bind(c *common.InputMethodClient) {
	in.Client = c
	in.blocks = nil
}
func (in *Input) Changed(changes common.InputMethodChanges) {
	if changes&common.InputMethodTextChanged == 0 {
		return
	}
	in.textChanges++
	// A reentrant application change may affect an arbitrary earlier span.
	if !in.Editing || in.textChanges > 1 {
		in.blocks = nil
	}
}

func (in *Input) state() common.InputMethodState {
	if c := in.Client; c != nil && c.State != nil {
		return c.State()
	}
	return common.InputMethodState{ComposingStart: -1, ComposingEnd: -1}
}

func (in *Input) read(start, end int) string {
	c := in.Client
	if c == nil || c.Text == nil || end <= start {
		return ""
	}
	return c.Text(start, end)
}

func (in *Input) convert(at int, fromBytes bool) int {
	if at <= 0 {
		return at
	}
	length := in.state().Length
	i := sort.Search(len(in.blocks), func(i int) bool {
		if fromBytes {
			return in.blocks[i].bytes > at
		}
		return in.blocks[i].units > at
	})
	b := boundary{}
	if i > 0 {
		b = in.blocks[i-1]
	}
	for b.bytes < length {
		if fromBytes && b.bytes == at || !fromBytes && b.units == at {
			break
		}
		s := in.read(b.bytes, min(length, b.bytes+blockSize))
		if len(s) == 0 {
			return -1
		}
		for _, r := range s {
			width, units := utf8.RuneLen(r), utf16.RuneLen(r)
			if fromBytes && b.bytes+width > at || !fromBytes && b.units+units > at {
				if fromBytes {
					return b.units
				}
				return b.bytes
			}
			b.bytes += width
			b.units += units
		}
		if i == len(in.blocks) && len(s) >= blockSize-3 {
			in.blocks = append(in.blocks, b)
		}
		i++
	}
	if fromBytes {
		return b.units
	}
	return b.bytes
}
func (in *Input) Byte(at int) int  { return in.convert(at, false) }
func (in *Input) Units(at int) int { return in.convert(at, true) }

// State returns offsets in the native indexing convention.
func (in *Input) State() common.InputMethodState {
	s := in.state()
	s.Length = in.Units(s.Length)
	s.Anchor = in.Units(s.Anchor)
	s.Caret = in.Units(s.Caret)
	s.ComposingStart = in.Units(s.ComposingStart)
	s.ComposingEnd = in.Units(s.ComposingEnd)
	return s
}

func (in *Input) Text(a, b int) string {
	if a < 0 || b <= a || in.state().Obscured {
		return ""
	}
	start, end := in.Byte(a), in.Byte(b)
	if start < 0 || end < start {
		return ""
	}
	if in.Units(start) < a {
		r, _ := utf8.DecodeRuneInString(in.read(start, min(start+4, in.state().Length)))
		start += utf8.RuneLen(r)
	}
	return in.read(start, end)
}

func (in *Input) Caret(at int) (geometry.Rectangle, bool) {
	if c := in.Client; c != nil && c.CaretRect != nil {
		return c.CaretRect(in.Byte(at))
	}
	return geometry.Rectangle{}, false
}
func (in *Input) Hit(p geometry.Point) int {
	if c := in.Client; c != nil && c.PositionAt != nil {
		if at, ok := c.PositionAt(p); ok {
			return in.Units(at)
		}
	}
	return in.State().Caret
}

func byteIn(s string, units int) int {
	for i, r := range s {
		units -= utf16.RuneLen(r)
		if units < 0 {
			return i
		}
	}
	return len(s)
}

// Edit accepts the native offsets. For marked text a,b refer to the new
// text. For selections and replacements they refer to the current document.
func (in *Input) Edit(kind common.InputMethodKind, a, b int, text string) bool {
	client := in.Client
	if client == nil || client.Apply == nil || in.Editing {
		return false
	}
	s := in.state()
	r := common.InputMethodResult{Kind: kind, Text: text}
	first := min(s.Anchor, s.Caret)
	if s.ComposingStart >= 0 {
		first = s.ComposingStart
	}
	switch kind {
	case common.InputMethodMark, common.InputMethodReplace, common.InputMethodSelect, common.InputMethodDeleteSurrounding:
		if a < 0 || b < 0 {
			return false
		}
		start, end := in.Byte(a), in.Byte(b)
		if start < 0 || end < 0 {
			return false
		}
		if kind == common.InputMethodSelect {
			r.Anchor, r.Caret = start, end
		} else {
			r.Start, r.End = min(start, end), max(start, end)
		}
		first = min(first, start, end)
	case common.InputMethodPreedit:
		r.HasSelection = true
		r.RetainOnBlur = true
		r.Anchor, r.Caret = byteIn(text, a), byteIn(text, b)
	case common.InputMethodCommit:
		r.Composed = s.ComposingStart >= 0
	case common.InputMethodDeleteBackward:
		first = max(0, first-blockSize)
	case common.InputMethodFinish, common.InputMethodCancel, common.InputMethodSubmit:
	default:
		return false
	}
	in.textChanges = 0
	in.Editing = true
	defer func() { in.Editing = false }()
	in.blocks = in.blocks[:sort.Search(len(in.blocks), func(i int) bool { return in.blocks[i].bytes > first })]
	ok := client.Apply(r)
	if !ok || client != in.Client {
		in.blocks = nil
		return false
	}
	return true
}

// DeleteSurrounding preserves the selected/marked interval. Android supplies
// either UTF-16 lengths or Unicode scalar counts, never UTF-8 byte lengths.
func (in *Input) DeleteSurrounding(before, after int, points bool) bool {
	if before < 0 || after < 0 || in.Client == nil {
		return false
	}
	s := in.State()
	lo, hi := min(s.Anchor, s.Caret), max(s.Anchor, s.Caret)
	if s.ComposingStart >= 0 {
		lo = min(lo, s.ComposingStart)
		hi = max(hi, s.ComposingEnd)
	}
	start, end := max(0, lo-before), min(s.Length, hi+after)
	if points {
		l, r := in.Byte(lo), in.Byte(hi)
		x := in.read(in.Byte(max(0, lo-2*before)), l)
		for before > 0 && len(x) > 0 {
			_, n := utf8.DecodeLastRuneInString(x)
			l -= n
			x = x[:len(x)-n]
			before--
		}
		y := in.read(r, in.Byte(min(s.Length, hi+2*after)))
		for after > 0 && len(y) > 0 {
			_, n := utf8.DecodeRuneInString(y)
			r += n
			y = y[n:]
			after--
		}
		start, end = in.Units(l), in.Units(r)
	}
	if start == lo && end == hi {
		return true
	}
	return in.Edit(common.InputMethodDeleteSurrounding, start, end, "")
}
