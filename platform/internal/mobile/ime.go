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
	revision    uint64
}

type boundary struct{ bytes, units int }

const blockSize = 4096

func (in *Input) Bind(c *common.InputMethodClient) {
	in.revision++
	in.Client = c
	in.blocks = nil
}
func (in *Input) Changed(changes common.InputMethodChanges) {
	in.revision++
	if changes&common.InputMethodTextChanged == 0 {
		return
	}
	in.textChanges++
	// A reentrant application change may affect an arbitrary earlier span.
	if !in.Editing || in.textChanges > 1 {
		in.blocks = nil
	}
}

// Capture one projection per native query. Any callback may rebind or
// invalidate the projection before the next UTF-16 offset is converted.
type projection struct {
	input    *Input
	revision uint64
	state    common.InputMethodState
}

func (in *Input) snapshot() (projection, bool) {
	c, revision := in.Client, in.revision
	if c == nil || c.State == nil {
		return projection{}, false
	}
	s, ok := c.State()
	if !ok || revision != in.revision || min(s.Anchor, s.Caret) < 0 || max(s.Anchor, s.Caret) > s.Length {
		return projection{}, false
	}
	if s.ComposingStart != -1 || s.ComposingEnd != -1 {
		if s.ComposingStart < 0 || s.ComposingStart > s.ComposingEnd || s.ComposingEnd > s.Length {
			return projection{}, false
		}
	}
	return projection{in, revision, s}, true
}

func (q projection) read(start, end int) (string, bool) {
	in := q.input
	c := in.Client
	if q.revision != in.revision || c == nil || c.Text == nil || start < 0 || end < start {
		return "", false
	}
	if start == end {
		return "", true
	}
	text, ok := c.Text(start, end)
	if !ok || q.revision != in.revision || len(text) > end-start || !utf8.ValidString(text) {
		return "", false
	}
	return text, true
}

func (q projection) convert(at int, fromBytes bool) int {
	in, length := q.input, q.state.Length
	if in.revision != q.revision {
		return -1
	}
	if at <= 0 {
		return at
	}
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
		s, ok := q.read(b.bytes, min(length, b.bytes+blockSize))
		if !ok || len(s) == 0 {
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
	if fromBytes && at == b.bytes {
		return b.units
	}
	if !fromBytes && at == b.units {
		return b.bytes
	}
	return -1
}

func (q projection) bytes(at int) int { return q.convert(at, false) }
func (q projection) units(at int) int { return q.convert(at, true) }

// Range converts a native interval without crossing an editing session.
func (in *Input) Range(a, b int) (int, int, bool) {
	q, ok := in.snapshot()
	if !ok {
		return 0, 0, false
	}
	start, end := q.bytes(a), q.bytes(b)
	return start, end, start >= 0 && end >= start
}

// State returns offsets in the native indexing convention.
func (in *Input) State() (common.InputMethodState, bool) {
	q, ok := in.snapshot()
	if !ok {
		return common.InputMethodState{}, false
	}
	return q.nativeState()
}

func (q projection) nativeState() (common.InputMethodState, bool) {
	s := q.state
	s.Length = q.units(s.Length)
	s.Caret, s.Anchor = q.units(s.Caret), q.units(s.Anchor)
	if min(s.Length, s.Caret, s.Anchor) < 0 {
		return common.InputMethodState{}, false
	}
	if s.ComposingStart >= 0 {
		s.ComposingStart, s.ComposingEnd = q.units(s.ComposingStart), q.units(s.ComposingEnd)
		if min(s.ComposingStart, s.ComposingEnd) < 0 {
			return common.InputMethodState{}, false
		}
	}
	return s, true
}

// Text never exposes secure content. A valid empty span differs from a
// failed query, including loss of the binding during conversion.
func (in *Input) Text(a, b int) (string, bool) {
	q, ok := in.snapshot()
	if !ok || q.state.Obscured || a < 0 || b < a {
		return "", false
	}
	start, end := q.bytes(a), q.bytes(b)
	if start < 0 || end < start {
		return "", false
	}
	if start == end {
		return "", true
	}
	units := q.units(start)
	if units < 0 {
		return "", false
	}
	if units < a {
		prefix, ok := q.read(start, min(start+4, q.state.Length))
		if !ok || prefix == "" {
			return "", false
		}
		_, n := utf8.DecodeRuneInString(prefix)
		start += n
	}
	return q.read(start, end)
}

func (in *Input) Caret(at int) (geometry.Rectangle, bool) {
	if c := in.Client; c != nil && c.CaretRect != nil {
		q, ok := in.snapshot()
		if !ok {
			return geometry.Rectangle{}, false
		}
		pos := q.bytes(at)
		if pos >= 0 && c == in.Client {
			r, ok := c.CaretRect(pos)
			if ok && q.revision == in.revision {
				return r, true
			}
		}
	}
	return geometry.Rectangle{}, false
}

func (in *Input) Hit(p geometry.Point) int {
	if c := in.Client; c != nil && c.PositionAt != nil {
		at, ok := c.PositionAt(p)
		if c != in.Client {
			return -1
		}
		if ok {
			q, ok := in.snapshot()
			if !ok {
				return -1
			}
			return q.units(at)
		}
	}
	if s, ok := in.State(); ok {
		return s.Caret
	}
	return -1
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
	q, ok := in.snapshot()
	s := q.state
	if !ok {
		return false
	}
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
		start, end := q.bytes(a), q.bytes(b)
		if start < 0 || end < 0 {
			return false
		}
		if kind == common.InputMethodSelect {
			r.Anchor, r.Caret = start, end
		} else {
			r.Start, r.End = min(start, end), max(start, end)
		}
		first = min(first, start, end)
	case common.InputMethodSetComposingText:
		r.HasSelection = true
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
	ok = client.Apply(r)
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
	q, ok := in.snapshot()
	if !ok {
		return false
	}
	s, ok := q.nativeState()
	if !ok {
		return false
	}
	lo, hi := min(s.Anchor, s.Caret), max(s.Anchor, s.Caret)
	if s.ComposingStart >= 0 {
		lo = min(lo, s.ComposingStart)
		hi = max(hi, s.ComposingEnd)
	}
	start, end := max(0, lo-before), min(s.Length, hi+after)
	if points {
		l, r := q.bytes(lo), q.bytes(hi)
		x, ok := q.read(q.bytes(max(0, lo-2*before)), l)
		if !ok {
			return false
		}
		for before > 0 && len(x) > 0 {
			_, n := utf8.DecodeLastRuneInString(x)
			l -= n
			x = x[:len(x)-n]
			before--
		}
		y, ok := q.read(r, q.bytes(min(s.Length, hi+2*after)))
		if !ok {
			return false
		}
		for after > 0 && len(y) > 0 {
			_, n := utf8.DecodeRuneInString(y)
			r += n
			y = y[n:]
			after--
		}
		start, end = q.units(l), q.units(r)
	}
	if min(start, end) < 0 || in.revision != q.revision {
		return false
	}
	if start == lo && end == hi {
		return true
	}
	return in.Edit(common.InputMethodDeleteSurrounding, start, end, "")
}
