package directwrite

import (
	"fmt"
	"strconv"
	"syscall"

	"github.com/golang-gui/goui/platform/typography"
	"github.com/golang-gui/goui/platform/typography/internal/fontlist"
	"github.com/golang-gui/goui/platform/windows/sdk/dwrite"
)

func (c *Context) prepareFonts() error {
	if c.fontFactory == nil {
		factory, err := dwrite.CreateFactory[dwrite.Factory3](dwrite.DWRITE_FACTORY_TYPE_SHARED, dwrite.IID_IDWriteFactory3)
		if err != nil {
			return err
		}
		c.fontFactory = factory
	}
	if c.system == nil {
		system, hr := c.dwFactory.GetSystemFontCollection()
		if hr.Failed() {
			return hr
		}
		c.system = system
	}
	return nil
}

func (c *Context) SetFontFallback(names ...string) error {
	list, err := fontlist.Encode(names)
	if err != nil {
		return err
	}
	if list != "" {
		if err := c.prepareFonts(); err != nil {
			return err
		}
	}
	if list != c.global {
		c.releaseFallback()
	}
	c.global = list
	return nil
}

func (c *Context) releaseFallback() {
	if c.defaultFallback != nil {
		c.defaultFallback.Release()
		c.defaultFallback = nil
	}
}

type fontChoice struct {
	family     string
	collection *dwrite.FontCollection
}
type fontAlias struct {
	fontChoice
	primary, local string
}
type layoutFonts struct {
	private *dwrite.FontCollection
	global  string
	aliases []fontAlias
}

func (p *layoutFonts) releaseAliases() {
	for _, alias := range p.aliases {
		alias.collection.Release()
	}
	p.aliases = nil
}

func (p *layoutFonts) lookup(c *Context, name string) (*dwrite.FontCollection, uint32, error) {
	for _, collection := range []*dwrite.FontCollection{p.private, c.system} {
		if collection == nil {
			continue
		}
		index, found, hr := collection.FindFamilyName(name)
		if hr.Failed() {
			return nil, 0, hr
		}
		if found {
			return collection, index, nil
		}
	}
	return nil, 0, nil
}

// DirectWrite filters mappings by base family, not text position. Use a
// layout-private family backed by the real faces for each local preference.
// A fabricated missing family would change blank-line and tab metrics.
func (p *layoutFonts) resolve(c *Context, font typography.FontInfo) (fontChoice, error) {
	name := font.Family
	if name == "" {
		name = "Segoe UI"
	}
	if p.private == nil && p.global == "" && font.Fallback == "" {
		return fontChoice{family: name}, nil
	}
	if err := c.prepareFonts(); err != nil {
		return fontChoice{}, err
	}
	collection, index, err := p.lookup(c, name)
	if err != nil {
		return fontChoice{}, err
	}
	if collection == nil {
		for _, candidate := range fontlist.Merge(name, font.Fallback, p.global) {
			collection, index, err = p.lookup(c, candidate)
			if err != nil {
				return fontChoice{}, err
			}
			if collection != nil {
				name = candidate
				break
			}
		}
	}
	if font.Fallback == "" || collection == nil {
		return fontChoice{name, collection}, nil
	}
	for _, a := range p.aliases {
		if a.primary == name && a.local == font.Fallback {
			return a.fontChoice, nil
		}
	}
	family, hr := collection.GetFontFamily(int(index))
	if hr.Failed() {
		return fontChoice{}, hr
	}
	defer family.Release()
	alias := fmt.Sprintf("GOUI-%d", len(p.aliases))
	private, err := aliasCollection(c.fontFactory, family, alias)
	if err != nil {
		return fontChoice{}, err
	}
	choice := fontChoice{alias, &private.FontCollection}
	p.aliases = append(p.aliases, fontAlias{choice, name, font.Fallback})
	return choice, nil
}

func aliasCollection(factory *dwrite.Factory3, family *dwrite.FontFamily, alias string) (*dwrite.FontCollection1, error) {
	f, hr := family.AsFontFamily1()
	if hr.Failed() {
		return nil, hr
	}
	defer f.Release()
	builder, hr := factory.CreateFontSetBuilder()
	if hr.Failed() {
		return nil, hr
	}
	defer builder.Release()
	for i := range f.GetFontCount() {
		font, hr := f.GetFont(i)
		if hr.Failed() {
			return nil, hr
		}
		props := []dwrite.FontProperty{
			{ID: dwrite.FontPropertyFamilyName, Value: utf16Value(alias), Locale: utf16Value("en-us")},
			{ID: dwrite.FontPropertyTypographicFamilyName, Value: utf16Value(alias), Locale: utf16Value("en-us")},
			{ID: dwrite.FontPropertyWin32FamilyName, Value: utf16Value(alias), Locale: utf16Value("en-us")},
			{ID: dwrite.FontPropertyWeight, Value: utf16Value(strconv.Itoa(int(font.GetWeight())))},
			{ID: dwrite.FontPropertyStretch, Value: utf16Value(strconv.Itoa(int(font.GetStretch())))},
			{ID: dwrite.FontPropertyStyle, Value: utf16Value(strconv.Itoa(int(font.GetStyle())))},
		}
		font.Release()
		ref, hr := f.GetFontFaceReference(i)
		if hr.Failed() {
			return nil, hr
		}
		hr = builder.AddFontFaceReferenceWithProperties(ref, props)
		ref.Release()
		if hr.Failed() {
			return nil, hr
		}
	}
	set, hr := builder.CreateFontSet()
	if hr.Failed() {
		return nil, hr
	}
	defer set.Release()
	collection, hr := factory.CreateFontCollectionFromFontSet(set)
	if hr.Failed() {
		return nil, hr
	}
	return collection, nil
}

func utf16Value(value string) *uint16 {
	ptr, err := syscall.UTF16PtrFromString(value)
	if err != nil {
		panic(err)
	}
	return ptr
}

func (p *layoutFonts) apply(c *Context, layout *dwrite.TextLayout) error {
	// The Context's cached mapping is only used by new layouts. Existing
	// layouts hold their own native references and snapshot of the names.
	l, hr := layout.AsTextLayout2()
	if hr.Failed() {
		return hr
	}
	defer l.Release()
	if len(p.aliases) == 0 && c.defaultFallback != nil {
		if hr = l.SetFontFallback(c.defaultFallback); hr.Failed() {
			return hr
		}
		return nil
	}
	b, hr := c.fontFactory.CreateFontFallbackBuilder()
	if hr.Failed() {
		return hr
	}
	defer b.Release()
	add := func(base string, names []string) error {
		for _, name := range names {
			collection, _, err := p.lookup(c, name)
			if err != nil {
				return err
			}
			if collection == nil {
				continue
			}
			hr := b.AddMapping([]dwrite.UnicodeRange{{First: 0, Last: 0x10ffff}}, []string{name}, collection, "", base, 1)
			if hr.Failed() {
				return hr
			}
		}
		return nil
	}
	for _, alias := range p.aliases {
		if err := add(alias.family, fontlist.Merge(alias.primary, alias.local, p.global)); err != nil {
			return err
		}
	}
	if err := add("", fontlist.Merge("", "", p.global)); err != nil {
		return err
	}
	system, hr := c.fontFactory.GetSystemFontFallback()
	if hr.Failed() {
		return hr
	}
	defer system.Release()
	if hr = b.AddMappings(system); hr.Failed() {
		return hr
	}
	fb, hr := b.CreateFontFallback()
	if hr.Failed() {
		return hr
	}
	defer fb.Release()
	if hr = l.SetFontFallback(fb); hr.Failed() {
		return hr
	}
	if len(p.aliases) == 0 {
		fb.AddRef()
		c.defaultFallback = fb
	}
	return nil
}
