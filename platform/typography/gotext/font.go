package gotext

import (
	"fmt"
	"io"
	"log"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/fontscan"
	"github.com/go-text/typesetting/harfbuzz"
	"github.com/go-text/typesetting/language"
	"github.com/go-text/typesetting/shaping"
	"github.com/rivo/uniseg"
	"golang.org/x/text/width"

	"github.com/golang-gui/goui/platform/typography"
	"github.com/golang-gui/goui/platform/typography/internal/fontlist"
)

type registeredFace struct {
	face     *font.Face
	location fontscan.Location
}

// A collection is immutable except for the thread-affine font query and caches.
type collection struct {
	*fontscan.FontMap
	aliases map[string]string
	builtin *font.Face
	support map[*font.Face]faceSupport
	primary string
}

// Bitmap strike selection changes a Face's ppem and extents cache.
// Isolate it from the face used by the shaper and by other layouts.
type faceSupport struct {
	outline bool
	bitmap  *font.Face
}

func (f *collection) ResolveFace(r rune) *font.Face {
	face := f.FontMap.ResolveFace(r)
	supported, checked := f.support[face]
	if !checked {
		_, supported.outline = face.GlyphDataOutline(0)
		if len(face.BitmapSizes()) != 0 {
			supported.bitmap = font.NewFace(face.Font)
			supported.bitmap.SetCoords(face.Coords())
		}
		f.support[face] = supported
	}
	if !supported.outline && supported.bitmap == nil {
		return f.builtin
	}
	return face
}

func (c *context) register(faces []*font.Face, path string) {
	// Existing layouts keep their collection, even if first measured after AddFont.
	for i, f := range faces {
		c.faces = append(c.faces, registeredFace{f, fontscan.Location{File: path, Index: uint16(i)}})
	}
	// Fontscan logs individual missing characters by default. Keep user text private.
	fm := &collection{
		FontMap: fontscan.NewFontMap(log.New(io.Discard, "", 0)),
		aliases: make(map[string]string),
		builtin: c.faces[0].face,
		support: make(map[*font.Face]faceSupport),
		primary: "Go",
	}
	for _, f := range c.faces[1:] {
		// Private fonts must win even when a system face matches the weight better.
		md := f.face.Describe()
		key := font.NormalizeFamily(md.Family)
		alias := fm.aliases[key]
		if alias == "" {
			alias = fmt.Sprintf("goui-private-%d", len(fm.aliases))
			fm.aliases[key] = alias
		}
		md.Family = alias
		fm.AddFace(f.face, f.location, md)
	}
	if c.cacheDir != "" {
		if err := fm.UseSystemFonts(c.cacheDir); err != nil {
			c.cacheDir = ""
		} else {
			fm.primary = "sans-serif"
		}
	}
	fm.AddFace(fm.builtin, c.faces[0].location, fm.builtin.Describe())
	c.fonts = fm
}

// Script-specific fallbacks come after all requested families. Adding a CJK
// face to a generic sans-serif query for every script would also replace
// Latin letters, since exact family matches precede generic substitutions.
type localizedFonts struct {
	*collection
	base      fontscan.Query
	han       fontscan.Query
	regional  []string
	hanScript bool
}

func (f *localizedFonts) SetScript(script language.Script) {
	f.FontMap.SetScript(script)
	f.hanScript = script == language.Han
	if f.hanScript {
		f.SetQuery(f.hanQuery())
	} else {
		f.SetQuery(f.base)
	}
}

// East Asian punctuation can inherit a Latin script from its neighbors.
// Use the regional query for that character without changing the run script.
func (f *localizedFonts) ResolveFace(r rune) *font.Face {
	if !f.hanScript && r >= utf8.RuneSelf && unicode.IsPunct(r) && unicode.Is(unicode.Common, r) {
		switch width.LookupRune(r).Kind() {
		case width.EastAsianWide, width.EastAsianFullwidth:
			f.SetQuery(f.hanQuery())
			defer f.SetQuery(f.base)
		}
	}
	return f.collection.ResolveFace(r)
}

func (f *localizedFonts) hanQuery() fontscan.Query {
	if len(f.han.Families) == 0 {
		f.han = f.base
		f.han.Families = append([]string(nil), f.base.Families...)
		for _, name := range f.regional {
			if alias := f.aliases[font.NormalizeFamily(name)]; alias != "" {
				name = alias
			}
			f.han.Families = append(f.han.Families, name)
		}
	}
	return f.han
}

func (l *layout) selectFont(info typography.FontInfo) shaping.FontmapScript {
	q := l.fontQuery(info)
	l.fonts.SetQuery(q)
	families := fontlist.HanFamilies(string(l.lang), info.Family)
	if len(families) == 0 {
		return l.fonts
	}
	return &localizedFonts{collection: l.fonts, base: q, regional: families}
}

func (l *layout) fontQuery(info typography.FontInfo) fontscan.Query {
	widths := [...]font.Stretch{
		0, font.StretchUltraCondensed, font.StretchExtraCondensed,
		font.StretchCondensed, font.StretchSemiCondensed, font.StretchNormal,
		font.StretchSemiExpanded, font.StretchExpanded, font.StretchExtraExpanded, font.StretchUltraExpanded,
	}
	style := font.StyleNormal
	if info.Style != typography.FontStyleNormal {
		style = font.StyleItalic
	}
	family := info.Family
	if family == "" {
		family = l.fonts.primary
	}
	families := append([]string{family}, fontlist.Merge(family, info.Fallback, l.fallback)...)
	for i, name := range families {
		if alias := l.fonts.aliases[font.NormalizeFamily(name)]; alias != "" {
			families[i] = alias
		}
	}
	return fontscan.Query{
		Families: families,
		Aspect:   font.Aspect{Weight: font.Weight(info.Weight), Stretch: widths[info.Width], Style: style},
	}
}

type emojiSequence struct {
	start, end int // rune indices within a paragraph
	face       *font.Face
}

func emojiModifier(r rune) bool {
	return r == 0xfe0e || r == 0xfe0f || r == 0x20e3 || r == 0x200d || (r >= 0x1f3fb && r <= 0x1f3ff)
}

// Rune-by-rune selection can put the digit and enclosing mark of a keycap
// in different faces. Only override it if one face covers the sequence.
func (l *layout) emojiSequences(text string, runes []rune, offsets []int) []emojiSequence {
	if strings.IndexFunc(text, emojiModifier) < 0 {
		return nil
	}
	var seqs []emojiSequence
	g := uniseg.NewGraphemes(text)
	end := 0
	for g.Next() {
		start := end
		part := g.Str()
		end += utf8.RuneCountInString(part)
		if end-start < 2 || strings.IndexFunc(part, emojiModifier) < 0 {
			continue
		}
		info := l.styleAt(offsets[start]).font
		sameFont := true
		for i := start + 1; i < end; i++ {
			if l.styleAt(offsets[i]).font != info {
				sameFont = false
				break
			}
		}
		if !sameFont {
			continue
		}
		if face := l.sequenceFace(l.fontQuery(info), runes[start:end]); face != nil {
			seqs = append(seqs, emojiSequence{start, end, face})
		}
	}
	return seqs
}

func (l *layout) sequenceFace(q fontscan.Query, rs []rune) *font.Face {
	selector := rs[1]
	if selector != 0xfe0e && selector != 0xfe0f && rs[len(rs)-1] != 0x20e3 && rs[0] < 0x1f000 {
		return nil
	}
	l.fonts.SetScript(language.Common)
	// Try explicit preferences in order before the generic emoji family.
	families := q.Families
	if selector != 0xfe0e {
		families = append(families, fontscan.Emoji)
	}
	for _, family := range families {
		q.Families = []string{family}
		l.fonts.SetQuery(q)
		f := l.fonts.ResolveFace(rs[0])
		if selector == 0xfe0e || selector == 0xfe0f {
			if _, ok := f.VariationGlyph(rs[0], selector); !ok {
				if selector == 0xfe0e || f.COLR == nil && l.fonts.support[f].bitmap == nil {
					continue
				}
			}
		}
		covered := true
		for _, r := range rs {
			if harfbuzz.IsDefaultIgnorable(r) {
				continue
			}
			if _, ok := f.NominalGlyph(r); !ok {
				covered = false
				break
			}
		}
		if covered {
			return f
		}
	}
	return nil
}
