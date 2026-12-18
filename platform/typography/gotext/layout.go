package gotext

import (
	"image/color"
	"slices"
	"sort"

	"github.com/go-text/typesetting/language"
	"github.com/go-text/typesetting/shaping"

	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/internal/diagnostic"
	"github.com/golang-gui/goui/platform/typography"
	"github.com/golang-gui/goui/platform/typography/internal/lifecycle"
	"github.com/golang-gui/goui/platform/typography/utils"
)

type style struct {
	start             int
	font              typography.FontInfo
	color             color.Color
	underline, strike bool
}

type layout struct {
	life          lifecycle.Layout
	text          string
	format        typography.TextFormat
	lang          language.Language
	width, height float32
	base          typography.FontInfo
	fallback      string
	styles        []style
	placeholders  map[int]typography.PlaceholderMetrics
	fonts         *collection
	shaper        *shaping.HarfbuzzShaper
	masks         *maskCache

	lines                         []typography.TextLine
	items                         []item
	measuredWidth, measuredHeight float32
}

func (l *layout) Text() string { return l.text }

func (l *layout) Format() typography.TextFormat { return l.format }

func (l *layout) Size() (float32, float32) { return l.width, l.height }

func (l *layout) ConnectChanged(fn func()) signal.Handle { return l.life.ConnectChanged(fn) }

func (l *layout) ConnectDestroy(fn func()) signal.Handle { return l.life.ConnectDestroy(fn) }

func (l *layout) Destroy() {
	if !l.life.BeginDestroy() {
		return
	}
	l.lines = nil
	l.items = nil
	l.styles = nil
	l.placeholders = nil
	l.fonts = nil
	l.shaper = nil
	l.masks = nil
	diagnostic.Record(diagnostic.LayoutDestroy, 1)
}

func (l *layout) invalidate() {
	l.lines = nil
	clear(l.items)
	l.items = l.items[:0]
	l.life.Changed()
}

func (l *layout) SetSize(w, h float32) {
	if l.width == w && l.height == h {
		return
	}
	l.width, l.height = w, h
	diagnostic.Record(diagnostic.LayoutResize, 1)
	l.invalidate()
}

func (l *layout) SetWrapMode(mode typography.WrapMode) {
	if mode != l.format.WrapMode {
		l.format.WrapMode = mode
		l.invalidate()
	}
}

func (l *layout) SetTextAlignment(a typography.TextAlignment) {
	if a != l.format.TextAlign {
		l.format.TextAlign = a
		l.invalidate()
	}
}

func (l *layout) SetTabWidth(w float32) {
	if err := utils.ValidateTabWidth(w); err != nil {
		panic(err)
	}
	if w != l.format.TabWidth {
		l.format.TabWidth = w
		l.invalidate()
	}
}

func (l *layout) SetPlaceholder(start int, m *typography.PlaceholderMetrics) {
	utils.CheckPlaceholder(l.text, start, m)
	if m == nil {
		delete(l.placeholders, start)
	} else {
		if l.placeholders == nil {
			l.placeholders = make(map[int]typography.PlaceholderMetrics)
		}
		l.placeholders[start] = *m
	}
	l.invalidate()
}

func (l *layout) styleAt(offset int) style {
	i := sort.Search(len(l.styles), func(i int) bool { return l.styles[i].start > offset })
	if i > 0 {
		return l.styles[i-1]
	}
	c := l.format.TextColor
	if c == nil {
		c = typography.DefaultTextColor()
	}
	return style{font: l.base, color: c}
}

// Split only at explicit range boundaries. Paint attributes never split a
// shaping run or invalidate its measurements.
func (l *layout) split(offset int) int {
	i := sort.Search(len(l.styles), func(i int) bool { return l.styles[i].start >= offset })
	if offset != len(l.text) && (i == len(l.styles) || l.styles[i].start != offset) {
		s := l.styleAt(offset)
		s.start = offset
		l.styles = slices.Insert(l.styles, i, s)
	}
	return i
}

func (l *layout) change(start, length int, update func(*style)) {
	utils.CheckTextRange(l.text, start, length)
	a := l.split(start)
	b := l.split(start + length)
	for i := a; i < b; i++ {
		update(&l.styles[i])
	}
}

func (l *layout) SetTextFont(start, length int, f typography.FontInfo) {
	f, err := utils.ResolveFont(f)
	if err != nil {
		panic(err)
	}
	l.change(start, length, func(s *style) { s.font = f })
	l.invalidate()
}

func (l *layout) SetTextColor(start, length int, c color.Color) {
	if c == nil {
		c = typography.DefaultTextColor()
	}
	l.change(start, length, func(s *style) { s.color = c })
	l.life.Changed()
}

func (l *layout) SetUnderline(start, length int, enable bool) {
	l.change(start, length, func(s *style) { s.underline = enable })
	l.life.Changed()
}

func (l *layout) SetStrikethrough(start, length int, enable bool) {
	l.change(start, length, func(s *style) { s.strike = enable })
	l.life.Changed()
}

func (l *layout) MeasureSize() (float32, float32) {
	l.ensureLayout()
	return l.measuredWidth, l.measuredHeight
}

func (l *layout) MeasureMetrics() ([]typography.TextLine, []typography.TextCluster) {
	l.ensureLayout()
	lines := slices.Clone(l.lines)
	clusters := make([]typography.TextCluster, 0, len(l.items))
	for i, it := range l.items {
		if i > 0 && l.items[i-1].joinNext {
			c := &clusters[len(clusters)-1]
			c.X = min(c.X, it.cluster.X)
			c.Length += it.cluster.Length
			c.Width += it.cluster.Width
		} else {
			clusters = append(clusters, it.cluster)
		}
	}
	start := 0
	for i := range lines {
		end := start
		for end < len(clusters) && clusters[end].LineIndex == i {
			end++
		}
		lines[i].Clusters = clusters[start:end:end]
		start = end
	}
	return lines, clusters
}
