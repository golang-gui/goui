package coretext

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"

	. "github.com/golang-gui/goui/platform/darwin/frameworks/core_foundation"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/core_text"
	"github.com/golang-gui/goui/platform/typography"
	"github.com/golang-gui/goui/platform/typography/internal/fontlist"
	"github.com/golang-gui/goui/platform/typography/utils"
)

// The Context owns the arrays backing these descriptors until all layouts
// have been destroyed. Layouts keep the slice length at creation.
type fontPreferences struct {
	faces  []privateFace
	global string
}
type privateFace struct {
	desc          CTFontDescriptorRef
	family        string
	weight, width float64
	italic        bool
}

func (c *Context) AddFont(file string) error {
	path, err := filepath.Abs(file)
	if err != nil {
		return err
	}
	if c.fontFiles[path] != 0 {
		return nil
	}
	url := CFURLCreateWithFileSystemPath(path, KCFURLPOSIXPathStyle, false)
	if url == 0 {
		return fmt.Errorf("cannot create font URL: %s", path)
	}
	defer CFRelease(url)
	ds := CTFontManagerCreateFontDescriptorsFromURL(url)
	if ds == 0 {
		return fmt.Errorf("cannot load font: %s", path)
	}
	n := CFArrayGetCount(ds)
	if n == 0 {
		CFRelease(ds)
		return fmt.Errorf("no faces in %s", path)
	}
	faces := c.fonts.faces
	for i := 0; i < n; i++ {
		d := CFArrayGetValueAtIndex(ds, i)
		f := CTFontCreateWithFontDescriptor(d, 12, nil)
		if f == 0 {
			CFRelease(ds)
			return fmt.Errorf("cannot create face %d in %s", i, path)
		}
		traits := CTFontCopyTraits(f)
		read := func(key CFStringRef) float64 {
			if number := CFDictionaryGetValue(traits, key); number != 0 {
				return CFNumberFloat64(number)
			}
			return 0
		}
		face := privateFace{
			desc: d, family: CTFontCopyFamilyName(f),
			weight: read(KCTFontWeightTrait), width: read(KCTFontWidthTrait),
			italic: int(read(KCTFontSymbolicTrait))&1 != 0,
		}
		CFRelease(traits)
		CFRelease(f)
		if face.family == "" {
			CFRelease(ds)
			return fmt.Errorf("unnamed face %d in %s", i, path)
		}
		faces = append(faces, face)
	}
	if c.fontFiles == nil {
		c.fontFiles = make(map[string]CFArrayRef)
	}
	c.fontFiles[path] = ds
	c.fonts.faces = faces
	return nil
}

func (c *Context) SetFontFallback(names ...string) error {
	list, err := fontlist.Encode(names)
	if err == nil {
		c.fonts.global = list
	}
	return err
}

func traitWeight(w typography.FontWeight) float64 {
	weights := [...]float64{-0.8, -0.6, -0.4, 0, 0.23, 0.3, 0.4, 0.56, 0.62}
	i := int(w)/100 - 1
	v := weights[i]
	if rem := w % 100; rem != 0 {
		v += (weights[i+1] - v) * float64(rem) / 100
	}
	return v
}

func (p fontPreferences) match(request typography.FontInfo, strict bool) CTFontRef {
	var best CTFontDescriptorRef
	type distance struct {
		width  float64
		slant  bool
		weight float64
	}
	var closest distance
	for _, f := range p.faces {
		if !strings.EqualFold(request.Family, f.family) {
			continue
		}
		d := distance{
			width:  math.Abs(f.width - float64(int(request.Width)-5)/4),
			slant:  f.italic != (request.Style != typography.FontStyleNormal),
			weight: math.Abs(f.weight - traitWeight(request.Weight)),
		}
		// Compare width, then slant, then weight. Later files win ties.
		betterStyle := !d.slant && closest.slant || d.slant == closest.slant && d.weight <= closest.weight
		if best == 0 || d.width < closest.width || d.width == closest.width && betterStyle {
			best = f.desc
			closest = d
		}
	}
	if best != 0 {
		return CTFontCreateWithFontDescriptor(best, float64(request.Size), nil)
	}
	f := createCTFont(request)
	// CTFontCreateWithName substitutes Helvetica for unknown names. Do not
	// let that substitution shadow a later explicit candidate.
	if strict && f != 0 && request.Family != "" && request.Family != ".AppleSystemUIFont" && !strings.EqualFold(CTFontCopyFamilyName(f), request.Family) && !strings.EqualFold(CTFontCopyPostScriptName(f), request.Family) {
		CFRelease(f)
		return 0
	}
	return f
}

func (p fontPreferences) create(request typography.FontInfo) CTFontRef {
	font, err := utils.ResolveFont(request)
	if err != nil {
		return 0
	}
	names := fontlist.Merge(font.Family, font.Fallback, p.global)
	base := p.match(font, len(names) > 0)
	var descriptors []CFTypeRef
	for _, name := range names {
		font.Family = name
		f := p.match(font, true)
		if f == 0 {
			continue
		}
		if base == 0 {
			base = f
			continue
		}
		d := CTFontCopyFontDescriptor(f)
		CFRelease(f)
		if d != 0 {
			descriptors = append(descriptors, d)
			defer CFRelease(d)
		}
	}
	if base == 0 {
		return createCTFont(request)
	}
	if len(descriptors) == 0 {
		return base
	}
	defer CFRelease(base)
	// Preserve the platform's language and style preferences after explicit families.
	if defaults := CTFontCopyDefaultCascadeListForLanguages(base, 0); defaults != 0 {
		defer CFRelease(defaults)
		for i := range CFArrayGetCount(defaults) {
			descriptors = append(descriptors, CFArrayGetValueAtIndex(defaults, i))
		}
	}
	cascade := CFArrayCreate(descriptors)
	defer CFRelease(cascade)
	attrs := CFDictionaryCreate([]CFTypeRef{KCTFontCascadeListAttribute}, []CFTypeRef{cascade})
	defer CFRelease(attrs)
	desc := CTFontCopyFontDescriptor(base)
	defer CFRelease(desc)
	updated := CTFontDescriptorCreateCopyWithAttributes(desc, attrs)
	if updated == 0 {
		return 0
	}
	defer CFRelease(updated)
	return CTFontCreateWithFontDescriptor(updated, float64(font.Size), nil)
}
