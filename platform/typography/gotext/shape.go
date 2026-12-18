package gotext

import (
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	ubidi "github.com/go-text/typesetting/bidi"
	"github.com/go-text/typesetting/di"
	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/harfbuzz"
	"github.com/go-text/typesetting/shaping"
	"github.com/rivo/uniseg"
	"golang.org/x/image/math/fixed"
	"golang.org/x/text/unicode/bidi"

	"github.com/golang-gui/goui/platform/typography"
	"github.com/golang-gui/goui/platform/typography/utils"
)

const pointsToDIP = 96.0 / 72

// Items stay in logical order. X positions and glyph slices are visual.
type item struct {
	cluster                   typography.TextCluster
	face                      *font.Face
	glyphs                    []shaping.Glyph
	unit                      float32 // DIP per font unit
	ascent, descent           float32
	level                     ubidi.Level
	first                     rune
	tab, breakAfter, joinNext bool
}

func (l *layout) ensureLayout() {
	if l.lines != nil {
		return
	}
	l.measuredWidth, l.measuredHeight = 0, 0
	if l.items == nil {
		l.items = make([]item, 0, utf8.RuneCountInString(l.text))
	}
	var seg shaping.Segmenter
	for start := 0; ; {
		end := len(l.text)
		if i := strings.IndexAny(l.text[start:], "\r\n\u0085\u2028\u2029"); i >= 0 {
			end = start + i
		}
		l.paragraph(&seg, start, end)
		if end == len(l.text) {
			break
		}
		_, n := utf8.DecodeRuneInString(l.text[end:])
		start = end + n
		if l.text[end] == '\r' && start < len(l.text) && l.text[start] == '\n' {
			start++
		}
	}
}

func paragraphDirection(text string) di.Direction {
	// UAX #9 P2 ignores strong characters inside isolated sequences.
	depth := 0
	for _, r := range text {
		prop, _ := bidi.LookupRune(r)
		switch prop.Class() {
		case bidi.LRI, bidi.RLI, bidi.FSI:
			depth++
			continue
		case bidi.PDI:
			if depth > 0 {
				depth--
			}
			continue
		}
		if depth > 0 {
			continue
		}
		switch prop.Class() {
		case bidi.R, bidi.AL:
			return di.DirectionRTL
		case bidi.L:
			return di.DirectionLTR
		}
	}
	return di.DirectionLTR
}

func fontMetrics(f *font.Face, size float32) (unit, asc, desc float32) {
	unit = size * pointsToDIP / float32(f.Upem())
	e, ok := f.FontHExtents()
	if !ok || e.Ascender <= e.Descender {
		return unit, size * pointsToDIP * .8, size * pointsToDIP * .2
	}
	return unit, e.Ascender * unit, -e.Descender * unit
}

func (l *layout) paragraph(seg *shaping.Segmenter, start, end int) {
	text := l.text[start:end]
	dir := paragraphDirection(text)
	fonts := l.selectFont(l.base)
	if text == "" {
		_, a, d := fontMetrics(fonts.ResolveFace(' '), l.base.Size)
		l.lines = append(l.lines, typography.TextLine{Start: start, X: utils.LineOffset(l.format.TextAlign, l.width, 0), Y: l.measuredHeight, Baseline: l.measuredHeight + a, Height: a + d})
		l.measuredHeight += a + d
		return
	}
	runes := []rune(text)
	offsets := make([]int, 0, len(runes)+1)
	for i := range text {
		offsets = append(offsets, start+i)
	}
	offsets = append(offsets, end)
	first := len(l.items)
	input := shaping.Input{Text: runes, RunEnd: len(runes), Direction: dir, Language: l.lang}
	runs := l.resolveRuns(seg.Split(input, fonts), text, runes, offsets)
	for _, run := range runs {
		l.items = l.shape(l.items, run, offsets)
	}
	l.wrap(first, runs, offsets, dir == di.DirectionRTL)
}

// Resolve fonts and embedding levels once for the whole paragraph. A soft
// break may change glyphs but must not restart bidi or font selection.
func (l *layout) resolveRuns(runs []shaping.Input, text string, runes []rune, offsets []int) []shaping.Input {
	sequences := l.emojiSequences(text, runes, offsets)
	if len(sequences) == 0 && len(l.styles) == 0 {
		return runs
	}
	parts := make([]shaping.Input, 0, len(runs))
	next := 0
	for _, run := range runs {
		for i := max(next, run.RunStart); i < run.RunEnd; {
			if len(sequences) > 0 && i == sequences[0].start {
				seq := sequences[0]
				sequences = sequences[1:]
				part := run
				part.RunStart, part.RunEnd, part.Face = i, seq.end, seq.face
				parts = append(parts, part)
				i, next = seq.end, seq.end
				continue
			}
			limit := run.RunEnd
			if len(sequences) > 0 {
				limit = min(limit, sequences[0].start)
			}
			info := l.styleAt(offsets[i]).font
			j := i + 1
			for j < limit && l.styleAt(offsets[j]).font == info {
				j++
			}
			part := run
			part.RunStart, part.RunEnd = i, j
			if info == l.base {
				parts = append(parts, part)
			} else {
				fonts := l.selectFont(info)
				fonts.SetScript(run.Script)
				part.Face = nil
				parts = append(parts, shaping.SplitByFace(part, fonts)...)
			}
			i = j
		}
	}
	return parts
}

func (l *layout) shape(dst []item, run shaping.Input, offsets []int) []item {
	size := l.styleAt(offsets[run.RunStart]).font.Size
	face := run.Face
	unit, asc, desc := fontMetrics(face, size)
	// Shape at units-per-em to avoid rounding fractional point sizes up
	// to integral pixels in HarfbuzzShaper. Apply the DIP scale exactly once.
	run.Size = fixed.I(int(face.Upem()))
	out := l.shaper.ShapeNoExtents(run)
	first := len(dst)
	for glyphs := out.Glyphs; len(glyphs) > 0; {
		i := glyphs[0].TextIndex()
		j := 1
		for j < len(glyphs) && glyphs[j].TextIndex() == i {
			j++
		}
		it := item{
			face: face, unit: unit, ascent: asc, descent: desc, glyphs: glyphs[:j],
			first: run.Text[i], level: run.Level, tab: run.Text[i] == '\t',
		}
		it.cluster.Start = offsets[i]
		if run.Direction == di.DirectionRTL {
			it.cluster.Direction = typography.TextRightToLeft
		}
		if ph, ok := l.placeholders[it.cluster.Start]; ok {
			it.glyphs = nil
			it.cluster.Width = ph.Width
			it.ascent = ph.Baseline
			it.descent = ph.Height - ph.Baseline
		} else if it.tab {
			it.glyphs = nil
		} else {
			for _, g := range it.glyphs {
				it.cluster.Width += float32(g.Advance) * unit / 64
			}
		}
		dst = append(dst, it)
		glyphs = glyphs[j:]
	}
	if run.Direction == di.DirectionRTL {
		slices.Reverse(dst[first:])
	}
	return dst
}

// A break is a boundary between graphemes, not necessarily between glyphs.
// pos is the paragraph rune index. next indexes the original shaped items.
type lineBreak struct {
	pos, next             int
	word, reshape, hyphen bool
}

func unsafeBreak(it item) bool {
	for _, g := range it.glyphs {
		if g.Mask&harfbuzz.GlyphUnsafeToBreak != 0 {
			return true
		}
	}
	return false
}

// A grapheme can span several fonts, and a ligature can span several
// graphemes. Keep the two kinds of boundary independent.
func (l *layout) boundaries(items []item, start, end int, wrap bool) []lineBreak {
	var points []lineBreak
	if wrap {
		points = make([]lineBreak, 1, len(items)+1)
	}
	g := uniseg.NewGraphemes(l.text[start:end])
	i, pos := 0, 0
	for g.Next() {
		_, to := g.Positions()
		stop := start + to
		word := g.LineBreak() != uniseg.LineDontBreak
		for i < len(items) && items[i].cluster.Start < stop {
			it := &items[i]
			next := end
			if i+1 < len(items) {
				next = items[i+1].cluster.Start
			}
			it.cluster.Length = next - it.cluster.Start
			it.joinNext = next < stop
			it.breakAfter = next == stop && word
			i++
		}
		if wrap {
			pos += utf8.RuneCountInString(g.Str())
			b := lineBreak{pos: pos, next: i, word: word}
			if stop < end {
				b.hyphen = g.Str() == "\u00ad"
				b.reshape = b.hyphen || i == len(items) || items[i].cluster.Start != stop || unsafeBreak(items[i])
			}
			points = append(points, b)
		}
	}
	return points
}

func (l *layout) advance(x float32, items []item) float32 {
	for i := range items {
		it := &items[i]
		if it.tab {
			interval := l.format.TabWidth
			if interval == 0 {
				interval = l.base.Size * pointsToDIP * 4
			}
			it.cluster.Width = interval - float32(math.Mod(float64(x), float64(interval)))
		}
		x += it.cluster.Width
	}
	return x
}

// Keep the whole paragraph as HarfBuzz pre- and post-context for joining
// scripts, but limit substitutions and kerning to the selected line.
func (l *layout) reshape(dst []item, runs []shaping.Input, offsets []int, from, to lineBreak) []item {
	for _, r := range runs {
		if r.RunStart >= to.pos {
			break
		}
		r.RunStart = max(r.RunStart, from.pos)
		r.RunEnd = min(r.RunEnd, to.pos)
		if to.hyphen && r.RunEnd == to.pos {
			// Replace only the private shaping input, preserving the UTF-8 mapping.
			idx := to.pos - 1
			hyphen := '\u2010'
			if _, ok := r.Face.NominalGlyph(hyphen); !ok {
				hyphen = '-'
			}
			r.Text[idx] = hyphen
			dst = l.shape(dst, r, offsets)
			r.Text[idx] = '\u00ad'
		} else {
			dst = l.shape(dst, r, offsets)
		}
	}
	l.boundaries(dst, offsets[from.pos], offsets[to.pos], false)
	return dst
}

// fitLine returns either a slice of the paragraph or the reshaped line.
// The caller consumes the result before the next use of scratch.
func (l *layout) fitLine(src []item, points []lineBreak, runs []shaping.Input, offsets []int, scratch *[]item) (int, []item) {
	// Estimate using paragraph advances. Tabs always start at the new origin.
	var x float32
	n := 0
	for n+1 < len(points) {
		x = l.advance(x, src[points[n].next:points[n+1].next])
		if x > l.width {
			break
		}
		n++
	}
	minimum := 1
	for points[minimum].hyphen {
		minimum++
	}
	n = max(n, minimum)
	from := points[0]
	last := -1
	var line []item
	var width float32
	measure := func(i int) float32 {
		if i == last {
			return width
		}
		to := points[i]
		line = src[from.next:to.next]
		if from.reshape || to.reshape {
			*scratch = l.reshape((*scratch)[:0], runs, offsets, from, to)
			line = *scratch
		}
		last, width = i, l.advance(0, line)
		return width
	}
	// A candidate can grow when kerning disappears or shrink when a
	// ligature is split. Keep at least one whole non-hyphen grapheme.
	if measure(n) > l.width {
		for n > minimum && measure(n) > l.width {
			n--
		}
	} else {
		for n+1 < len(points) && (from.reshape || points[n].reshape || points[n+1].reshape) {
			if measure(n+1) > l.width {
				break
			}
			n++
		}
	}
	if l.format.WrapMode == typography.WrapWordChar && n+1 < len(points) {
		for i := n; i >= minimum; i-- {
			if points[i].word && measure(i) <= l.width {
				n = i
				break
			}
		}
	}
	// A failed probe may have reused the shaping buffer.
	measure(n)
	return n, line
}

func (l *layout) wrap(first int, runs []shaping.Input, offsets []int, rtl bool) {
	src := l.items[first:]
	end := offsets[len(offsets)-1]
	if l.advance(0, src) <= l.width || l.format.WrapMode == typography.WrapNone {
		l.boundaries(src, offsets[0], end, false)
		l.place(src, rtl, true)
		return
	}
	points := l.boundaries(src, offsets[0], end, true)
	l.items = l.items[:first]
	var scratch []item
	detached := false
	for len(points) > 1 {
		from := points[0]
		for runs[0].RunEnd <= from.pos {
			runs = runs[1:]
		}
		n, line := l.fitLine(src, points, runs, offsets, &scratch)
		// Reshaping may change the number of items. Only detach the original
		// paragraph if writing the new line would shift the unread suffix.
		if !detached && len(line) != points[n].next-from.next {
			src = slices.Clone(src)
			detached = true
		}
		l.items = append(l.items, line...)
		l.place(l.items[len(l.items)-len(line):], rtl, n+1 == len(points))
		points = points[n:]
	}
}

// Text indices stay in logical order. Reorder only the per-line indices
// used to assign positions, including nested runs of equal direction.
func visualOrder(items []item, rtl bool) []int {
	var base ubidi.Level
	if rtl {
		base = 1
	}
	// UAX #9 L1. The paragraph resolver cannot see soft line endings.
	for i := len(items) - 1; i >= 0; i-- {
		it := &items[i]
		prop, _ := bidi.LookupRune(it.first)
		switch prop.Class() {
		case bidi.WS, bidi.S, bidi.B, bidi.BN, bidi.LRE, bidi.RLE, bidi.LRO, bidi.RLO, bidi.PDF, bidi.LRI, bidi.RLI, bidi.FSI, bidi.PDI:
			it.level = base
			it.cluster.Direction = typography.TextDirection(base)
		default:
			return reorder(items)
		}
	}
	return reorder(items)
}

// UAX #9 L2 reverses contiguous ranges from the highest level down to
// the lowest odd level. Pure left-to-right lines need no index buffer.
func reorder(items []item) []int {
	var highest ubidi.Level
	lowestOdd := ubidi.Level(127)
	for i := range items {
		level := items[i].level
		highest = max(highest, level)
		if level%2 != 0 {
			lowestOdd = min(lowestOdd, level)
		}
	}
	if highest < lowestOdd {
		return nil
	}
	order := make([]int, len(items))
	for i := range order {
		order[i] = i
	}
	for level := highest; level >= lowestOdd; level-- {
		for i := 0; i < len(order); {
			if items[order[i]].level < level {
				i++
				continue
			}
			end := i + 1
			for end < len(order) && items[order[end]].level >= level {
				end++
			}
			slices.Reverse(order[i:end])
			i = end
		}
	}
	return order
}

func cjkLetter(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
}

// Expand interior word spaces first. For unspaced CJK text distribute
// the remainder over legal breaks between complete typographic units.
func justify(items []item, spare float32) bool {
	if spare <= 0 {
		return false
	}
	start, end := 0, len(items)
	for start < end && unicode.IsSpace(items[start].first) {
		start++
	}
	for end > start && unicode.IsSpace(items[end-1].first) {
		end--
	}
	if end-start < 2 {
		return false
	}
	var gaps []int
	for i := start; i < end-1; i++ {
		if items[i].first == ' ' && !items[i].joinNext {
			gaps = append(gaps, i)
		}
	}
	if len(gaps) == 0 {
		for i := start; i < end-1; i++ {
			a, b := &items[i], &items[i+1]
			if a.breakAfter && !a.joinNext && cjkLetter(a.first) && cjkLetter(b.first) && a.level == b.level && a.level%2 == 0 {
				gaps = append(gaps, i)
			}
		}
	}
	for n, i := range gaps {
		extra := spare / float32(len(gaps)-n)
		items[i].cluster.Width += extra
		spare -= extra
	}
	return len(gaps) > 0
}

func (l *layout) place(items []item, rtl, final bool) {
	line := typography.TextLine{Start: items[0].cluster.Start, Y: l.measuredHeight}
	var asc, desc float32
	for i := range items {
		it := &items[i]
		line.Width += it.cluster.Width
		line.Length += it.cluster.Length
		asc = max(asc, it.ascent)
		desc = max(desc, it.descent)
	}
	line.Height = asc + desc
	line.Baseline = line.Y + asc
	if l.format.TextAlign == typography.TextAlignFill && !final && justify(items, l.width-line.Width) {
		line.Width = l.width
	}
	line.X = utils.LineOffset(l.format.TextAlign, l.width, line.Width)
	order := visualOrder(items, rtl)
	pen := line.X
	for i := range items {
		idx := i
		if order != nil {
			idx = order[i]
		}
		c := &items[idx].cluster
		c.X, c.Y, c.Height, c.LineIndex = pen, line.Y, line.Height, len(l.lines)
		if ph, ok := l.placeholders[c.Start]; ok {
			c.Y = line.Baseline - ph.Baseline
			c.Height = ph.Height
		}
		pen += c.Width
	}
	l.lines = append(l.lines, line)
	l.measuredWidth = max(l.measuredWidth, line.Width)
	l.measuredHeight += line.Height
}
