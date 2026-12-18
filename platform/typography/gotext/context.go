// Package gotext implements a standalone text backend using go-text.
// It works without system font discovery or a desktop connection.
// Applications can use it for offscreen layouts independently of the
// native text context used by their windows.
package gotext

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"unicode/utf8"

	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/language"
	"github.com/go-text/typesetting/shaping"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/golang-gui/goui/internal/diagnostic"
	"github.com/golang-gui/goui/platform/typography"
	"github.com/golang-gui/goui/platform/typography/internal/fontlist"
	"github.com/golang-gui/goui/platform/typography/utils"
)

type context struct {
	faces    []registeredFace
	fonts    *collection
	cacheDir string
	lang     language.Language
	shaper   shaping.HarfbuzzShaper
	masks    maskCache
	fallback string
}

// NewIsolatedContext creates a language-neutral context with Go Regular and
// fonts registered through AddFont. It does not read the process locale,
// discover system fonts, or access a font index on disk.
func NewIsolatedContext() (typography.Context, error) {
	return newCollectionContext("", "")
}

// NewSystemContext discovers system fonts using a disk-backed index.
// lang is a BCP 47 preference for font matching and shaping. An empty string
// captures the process locale at creation. Use "und" for no regional preference.
// If discovery fails, Go Regular and fonts added with AddFont remain available.
func NewSystemContext(lang string) (typography.Context, error) {
	if lang == "" {
		lang = fontlist.ProcessLanguage()
	} else {
		lang = fontlist.NormalizeLanguage(lang)
	}
	var cacheDir string
	dir, err := os.UserCacheDir()
	if err != nil && runtime.GOOS == "android" {
		// The Android host supplies the Activity cache directory as TMPDIR.
		// HOME and XDG_CACHE_HOME may both be absent in an app process.
		dir = os.Getenv("TMPDIR")
	}
	if filepath.IsAbs(dir) {
		cacheDir = filepath.Join(dir, "goui", "fonts")
	}
	return newCollectionContext(cacheDir, lang)
}

func newCollectionContext(cacheDir, lang string) (typography.Context, error) {
	face, err := font.ParseTTF(bytes.NewReader(goregular.TTF))
	if err != nil {
		return nil, err
	}
	if lang == "" {
		lang = "und"
	}
	c := &context{cacheDir: cacheDir, lang: language.NewLanguage(lang)}
	c.register([]*font.Face{face}, "builtin:Go")
	return c, nil
}

func (*context) Name() string { return "GoText" }
func (c *context) Destroy() {
	*c = context{}
}

func (c *context) SetFontFallback(families ...string) error {
	list, err := fontlist.Encode(families)
	if err == nil {
		c.fallback = list
	}
	return err
}

func (c *context) AddFont(path string) error {
	path, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	for _, f := range c.faces {
		if f.location.File == path {
			return nil
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	faces, err := font.ParseTTC(ot.NewSlicedResource(data))
	if err != nil {
		return err
	}
	if len(faces) == 0 {
		return fmt.Errorf("gotext: no faces in %q", path)
	}
	c.register(faces, path)
	return nil
}

func (c *context) NewTextLayout(text string, format typography.TextFormat, width, height float32) (typography.TextLayout, error) {
	if !utf8.ValidString(text) {
		return nil, fmt.Errorf("gotext: invalid UTF-8")
	}
	if err := utils.ValidateTabWidth(format.TabWidth); err != nil {
		return nil, err
	}
	base, err := utils.ResolveFont(format.Font)
	if err != nil {
		return nil, err
	}
	l := &layout{
		lang: c.lang,
		text: text, format: format, base: base,
		width: width, height: height, fonts: c.fonts, fallback: c.fallback,
		shaper: &c.shaper, masks: &c.masks,
	}
	diagnostic.Record(diagnostic.LayoutCreate, 1)
	return l, nil
}
