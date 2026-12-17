package androidtext

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf16"

	"github.com/golang-gui/goui/platform/android/libs/android"
	"github.com/golang-gui/goui/platform/android/libs/jni"
	"github.com/golang-gui/goui/platform/android/sdk"
	"github.com/golang-gui/goui/platform/typography"
	"github.com/golang-gui/goui/platform/typography/internal/fontlist"
)

// fontCollection owns global references shared by its Context and live layouts.
// All access is thread-affine. Releasing Context does not invalidate its layouts.
type fontCollection struct {
	owners   int
	system   map[string][]systemFace
	families map[string][]registeredFace
	cache    map[fontKey]sdk.Typeface
}
type registeredFace struct {
	font                 sdk.Font
	width, weight, slant int32
}
type fontKey struct {
	family, fallback     string
	weight, width, style int32
}

func newFontCollection() *fontCollection {
	return &fontCollection{owners: 1, families: make(map[string][]registeredFace), cache: make(map[fontKey]sdk.Typeface)}
}
func (f *fontCollection) release(e jni.Env) {
	f.owners--
	if f.owners != 0 {
		return
	}
	f.clearCache(e)
	for _, faces := range f.families {
		for _, face := range faces {
			e.DeleteGlobalRef(jni.Object(face.font))
		}
	}
	f.families = nil
}
func (f *fontCollection) clearCache(e jni.Env) {
	for key, face := range f.cache {
		e.DeleteGlobalRef(jni.Object(face))
		delete(f.cache, key)
	}
}
func buildFace(e jni.Env, path string, index, width int32) (face registeredFace, err error) {
	if e.PushLocalFrame(16) < 0 {
		return face, fmt.Errorf("androidtext: font local frame: %w", e.Exception())
	}
	defer e.PopLocalFrame(0)
	file, err := sdk.NewFile(e, path)
	if err != nil {
		return face, err
	}
	builder, err := sdk.NewFontBuilder(e, file)
	if err != nil {
		return face, err
	}
	builder, err = builder.SetTtcIndex(e, index)
	if err != nil {
		return face, err
	}
	font, err := builder.Build(e)
	if err != nil {
		return face, err
	}
	style, err := font.GetStyle(e)
	if err != nil {
		return face, err
	}
	face.weight, err = style.GetWeight(e)
	if err != nil {
		return face, err
	}
	face.slant, err = style.GetSlant(e)
	if err != nil {
		return face, err
	}
	ref, err := retain(e, jni.Object(font))
	face.font = sdk.Font(ref)
	face.width = width
	return face, err
}
func (f *fontCollection) add(e jni.Env, path string, metadata []fontFace) (err error) {
	added := make([]registeredFace, 0, len(metadata))
	defer func() {
		if err != nil {
			for _, face := range added {
				e.DeleteGlobalRef(jni.Object(face.font))
			}
		}
	}()
	for _, meta := range metadata {
		face, buildErr := buildFace(e, path, meta.index, meta.width)
		if buildErr != nil {
			return buildErr
		}
		added = append(added, face)
	}
	// Commit only after every native face has been created successfully.
	f.clearCache(e)
	for i, meta := range metadata {
		name := strings.ToLower(meta.family)
		face := added[i]
		old := f.families[name]
		next := make([]registeredFace, 0, len(old)+1)
		for _, previous := range old {
			if previous.width == face.width && previous.weight == face.weight && previous.slant == face.slant {
				e.DeleteGlobalRef(jni.Object(previous.font))
			} else {
				next = append(next, previous)
			}
		}
		f.families[name] = append(next, face)
	}
	return nil
}
func abs(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

func (c *Context) SetFontFallback(names ...string) error {
	list, err := fontlist.Encode(names)
	if err != nil {
		return err
	}
	c.global = list
	return nil
}

func (f *fontCollection) clone(e jni.Env) (*fontCollection, error) {
	n := newFontCollection()
	n.system = f.system
	for family, faces := range f.families {
		for _, face := range faces {
			ref, err := retain(e, jni.Object(face.font))
			if err != nil {
				n.release(e)
				return nil, err
			}
			face.font = sdk.Font(ref)
			n.families[family] = append(n.families[family], face)
		}
	}
	return n, nil
}

type systemFace struct {
	path         string
	index, width int32
}

// The public system font iterator enumerates faces, not family names. Read
// name tables lazily and avoid loading CJK font data into Go memory.
func systemFamilies() (map[string][]systemFace, error) {
	it := android.OpenSystemFontIterator()
	if it == 0 {
		return nil, fmt.Errorf("androidtext: cannot enumerate system fonts")
	}
	defer it.Close()
	result := make(map[string][]systemFace)
	files := make(map[string][]fontFace)
	for native := it.Next(); native != 0; native = it.Next() {
		path, index := native.FilePath(), native.CollectionIndex()
		native.Close()
		faces, ok := files[path]
		if !ok {
			faces, _ = fontFaces(path)
			files[path] = faces
		}
		if index < 0 || index >= len(faces) {
			continue
		}
		face := faces[index]
		item := systemFace{path, face.index, face.width}
		family, legacy := strings.ToLower(face.family), strings.ToLower(face.legacy)
		result[family] = append(result[family], item)
		if legacy != "" && legacy != family {
			result[legacy] = append(result[legacy], item)
		}
	}
	return result, nil
}

func (f *fontCollection) systemFaces(name string, key fontKey) ([]systemFace, error) {
	switch name {
	case "sans", "sans-serif", "sans-serif-condensed", "serif", "monospace", "cursive", "fantasy", "system-ui":
		// Query a base Latin character for generic families only. Matching the
		// user's actual text here could choose a system fallback before our list.
		matcher := android.CreateFontMatcher()
		if matcher == 0 {
			return nil, fmt.Errorf("androidtext: cannot create font matcher")
		}
		defer matcher.Destroy()
		matcher.SetStyle(uint16(key.weight), key.style != 0)
		font := matcher.Match(name, []uint16{'A'})
		if font == 0 {
			return nil, fmt.Errorf("androidtext: cannot resolve %s", name)
		}
		defer font.Close()
		return []systemFace{{font.FilePath(), int32(font.CollectionIndex()), 5}}, nil
	}
	if f.system == nil {
		families, err := systemFamilies()
		if err != nil {
			return nil, err
		}
		f.system = families
	}
	return f.system[name], nil
}

// family returns a local reference, or zero when the named family is absent.
func (f *fontCollection) family(e jni.Env, name string, key fontKey) (sdk.FontFamily, error) {
	faces := f.families[name]
	if len(faces) == 0 {
		files, err := f.systemFaces(name, key)
		if err != nil {
			return 0, err
		}
		for _, file := range files {
			face, err := buildFace(e, file.path, file.index, file.width)
			if err != nil {
				return 0, err
			}
			defer e.DeleteGlobalRef(jni.Object(face.font))
			faces = append(faces, face)
		}
	}
	if len(faces) == 0 {
		return 0, nil
	}
	width := faces[0].width
	for _, face := range faces {
		if abs(face.width-key.width) < abs(width-key.width) {
			width = face.width
		}
	}
	var builder sdk.FontFamilyBuilder
	var err error
	seen := make(map[[2]int32]bool)
	for _, face := range faces {
		style := [2]int32{face.weight, face.slant}
		if face.width != width || seen[style] {
			continue
		}
		seen[style] = true
		if builder == 0 {
			builder, err = sdk.NewFontFamilyBuilder(e, face.font)
		} else {
			prev := builder
			builder, err = builder.AddFont(e, face.font)
			e.DeleteLocalRef(jni.Object(prev))
		}
		if err != nil {
			return 0, err
		}
	}
	defer e.DeleteLocalRef(jni.Object(builder))
	return builder.Build(e)
}

func (f *fontCollection) resolve(e jni.Env, font typography.FontInfo, global string) (sdk.Typeface, error) {
	name := font.Family
	if name == "" {
		name = "sans-serif"
	}
	if (name == "sans-serif" || name == "sans") && font.Width < 5 {
		name = "sans-serif-condensed"
	}
	candidates := fontlist.Merge(name, font.Fallback, global)
	key := fontKey{strings.ToLower(name), strings.Join(candidates, "\x00"), int32(font.Weight), int32(font.Width), int32(font.Style)}
	if face := f.cache[key]; face != 0 {
		return face, nil
	}
	var builder sdk.TypefaceCustomFallbackBuilder
	if len(candidates) > 0 || len(f.families[key.family]) > 0 {
		limit, err := sdk.MaxCustomFallbackCount(e)
		if err != nil {
			return 0, err
		}
		count := 0
		for _, candidate := range append([]string{name}, candidates...) {
			family, err := f.family(e, strings.ToLower(candidate), key)
			if err != nil {
				return 0, err
			}
			if family == 0 {
				continue
			}
			count++
			if count > limit {
				return 0, fmt.Errorf("androidtext: more than %d font families", limit)
			}
			if builder == 0 {
				builder, err = sdk.NewTypefaceCustomFallbackBuilder(e, family)
			} else {
				prev := builder
				builder, err = builder.AddCustomFallback(e, family)
				e.DeleteLocalRef(jni.Object(prev))
			}
			e.DeleteLocalRef(jni.Object(family))
			if err != nil {
				return 0, err
			}
		}
	}
	var face sdk.Typeface
	var err error
	if builder != 0 {
		builder, err = builder.SetSystemFallback(e, "sans-serif")
		if err != nil {
			return 0, err
		}
		slant := sdk.FontSlantUpright
		if key.style != 0 {
			slant = sdk.FontSlantItalic
		}
		style, err := sdk.NewFontStyle(e, key.weight, slant)
		if err != nil {
			return 0, err
		}
		builder, err = builder.SetStyle(e, style)
		if err != nil {
			return 0, err
		}
		face, err = builder.Build(e)
		if err != nil {
			return 0, err
		}
	} else {
		base, err := sdk.CreateTypeface(e, name, 0)
		if err != nil {
			return 0, err
		}
		face, err = sdk.CreateTypefaceWithWeight(e, base, key.weight, key.style != 0)
		if err != nil {
			return 0, err
		}
	}
	ref, err := retain(e, jni.Object(face))
	if err != nil {
		return 0, err
	}
	f.cache[key] = sdk.Typeface(ref)
	return sdk.Typeface(ref), nil
}

// Font.Builder owns outline validation. Reading just the directory, names
// and width also supports native CFF faces that Go cannot rasterize.
type fontFace struct {
	family, legacy string
	index, width   int32
}

func fontFaces(path string) ([]fontFace, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var header [12]byte
	if _, err = file.ReadAt(header[:], 0); err != nil {
		return nil, err
	}
	offsets := []uint32{0}
	if string(header[:4]) == "ttcf" {
		count := binary.BigEndian.Uint32(header[8:])
		if count == 0 || count > 4096 {
			return nil, fmt.Errorf("androidtext: invalid font collection size %d", count)
		}
		offsets = make([]uint32, count)
		if err := binary.Read(io.NewSectionReader(file, 12, int64(count)*4), binary.BigEndian, offsets); err != nil {
			return nil, err
		}
	}
	faces := make([]fontFace, len(offsets))
	for i, offset := range offsets {
		face, err := readFace(file, int64(offset))
		if err != nil {
			return nil, fmt.Errorf("androidtext: face %d: %w", i, err)
		}
		face.index = int32(i)
		faces[i] = face
	}
	return faces, nil
}

func readFace(file io.ReaderAt, offset int64) (fontFace, error) {
	face := fontFace{width: 5}
	var header [12]byte
	if _, err := file.ReadAt(header[:], offset); err != nil {
		return face, err
	}
	switch string(header[:4]) {
	case "\x00\x01\x00\x00", "OTTO", "true":
	default:
		return face, fmt.Errorf("invalid font directory")
	}
	count := int(binary.BigEndian.Uint16(header[4:]))
	tables := make([]byte, count*16)
	if _, err := file.ReadAt(tables, offset+12); err != nil {
		return face, err
	}
	for len(tables) > 0 {
		entry := tables[:16]
		tables = tables[16:]
		start := int64(binary.BigEndian.Uint32(entry[8:]))
		size := int64(binary.BigEndian.Uint32(entry[12:]))
		table := io.NewSectionReader(file, start, size)
		switch string(entry[:4]) {
		case "OS/2":
			var field [2]byte
			if _, err := table.ReadAt(field[:], 6); err != nil {
				return face, err
			}
			if width := int32(binary.BigEndian.Uint16(field[:])); width >= 1 && width <= 9 {
				face.width = width
			}
		case "name":
			// Both the storage offset and each string offset/length are uint16.
			buf, err := io.ReadAll(io.LimitReader(table, 3<<16))
			if err != nil {
				return face, err
			}
			face.family, face.legacy = familyNames(buf)
		}
	}
	if face.family == "" {
		return face, fmt.Errorf("missing font family")
	}
	return face, nil
}

// Prefer the typographic family (name ID 16), then the legacy family (1).
// Unicode and Windows records store UTF-16BE strings.
func familyNames(table []byte) (string, string) {
	if len(table) < 6 {
		return "", ""
	}
	u16 := binary.BigEndian.Uint16
	start, count := int(u16(table[4:])), int(u16(table[2:]))
	if start < 6+12*count || start > len(table) {
		return "", ""
	}
	var names [2]string
	for i := range count {
		rec := table[6+12*i:]
		platform, id := u16(rec), u16(rec[6:])
		if platform != 0 && platform != 3 || id != 1 && id != 16 {
			continue
		}
		slot := 0
		if id == 1 {
			slot = 1
		}
		if names[slot] != "" && u16(rec[4:]) != 0x409 {
			continue
		}
		n, pos := int(u16(rec[8:])), start+int(u16(rec[10:]))
		if n == 0 || n%2 != 0 || pos+n > len(table) {
			continue
		}
		units := make([]uint16, n/2)
		for j := range units {
			units[j] = u16(table[pos+2*j:])
		}
		names[slot] = string(utf16.Decode(units))
	}
	if names[0] == "" {
		names[0] = names[1]
	}
	return names[0], names[1]
}
