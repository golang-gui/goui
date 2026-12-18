package pango

import (
	"errors"
	"fmt"
	"html"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/goexlib/cgo"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/internal/diagnostic"
	"github.com/golang-gui/goui/platform/linux/libs/cairo"
	"github.com/golang-gui/goui/platform/linux/libs/fontconfig"
	"github.com/golang-gui/goui/platform/linux/libs/pango"
	"github.com/golang-gui/goui/platform/linux/libs/pango_cairo"
	"github.com/golang-gui/goui/platform/typography"
	"github.com/golang-gui/goui/platform/typography/internal/fontlist"
	"github.com/golang-gui/goui/platform/typography/internal/lifecycle"
	"github.com/golang-gui/goui/platform/typography/utils"
)

type Context struct {
	fontMap     pango.FontMap
	lang        string
	fontFiles   []string
	preferences fontPreferences
}

func NewContext() (_ typography.Context, err error) {
	m, err := newFontMap(nil, nil)
	if err != nil {
		return nil, err
	}
	return &Context{fontMap: m, lang: fontlist.ProcessLanguage()}, nil
}

func newFontMap(files []string, aliases map[string]string) (pango.FontMap, error) {

	config := fontconfig.InitLoadConfigAndFonts()
	if config == 0 {
		return pango.FontMap{}, errors.New("create fontconfig configuration failed")
	}
	defer config.Destroy()
	for _, file := range files {
		if err := registerFile(config, file, aliases); err != nil {
			return pango.FontMap{}, err
		}
	}
	m := pango_cairo.FontMapNew()
	if m.IsNull() {
		return m, errors.New("create pango cairo font map failed")
	}
	m.SetConfig(config)
	return m, nil
}

func (c *Context) Name() string {
	return "Pango"
}

func (c *Context) Destroy() {
	if c.fontMap.Valid() {
		c.fontMap.Unref()
		c.fontMap.GObject = 0
	}
}

func (c *Context) AddFont(fontFile string) error {
	path, err := filepath.Abs(fontFile)
	if err != nil {
		return err
	}
	if slices.Contains(c.fontFiles, path) {
		return nil
	}
	// Layout contexts retain their map. Never invalidate their font matches.
	files := append(slices.Clone(c.fontFiles), path)
	aliases := make(map[string]string)
	fresh, err := newFontMap(files, aliases)
	if err != nil {
		return err
	}
	c.fontMap.Unref()
	c.fontMap = fresh
	c.fontFiles = files
	c.preferences.aliases = aliases
	return nil
}

// Add a strong, private name at scan time. A same-named system family must
// not supply a different face, even if it provides a closer weight.
func registerFile(config fontconfig.Config, path string, aliases map[string]string) error {
	var rules strings.Builder
	rules.WriteString("<fontconfig>")
	for i := 0; ; i++ {
		pattern := fontconfig.FreeTypeQuery(path, i)
		if pattern == 0 {
			break
		}
		name, _ := pattern.GetString(fontconfig.Family, 0)
		pattern.Destroy()
		if name == "" {
			return fmt.Errorf("font has no family: %s", path)
		}
		key := strings.ToLower(name)
		if aliases[key] != "" {
			continue
		}
		alias := fmt.Sprintf("GOUI-private-%d", len(aliases))
		aliases[key] = alias
		fmt.Fprintf(&rules, `<match target="scan"><test name="family"><string>%s</string></test><edit name="family" mode="append_last" binding="strong"><string>%s</string></edit></match>`, html.EscapeString(name), alias)
	}
	rules.WriteString("</fontconfig>")
	if !config.ParseAndLoadFromMemory(rules.String()) || !config.AppFontAddFile(path) {
		return fmt.Errorf("cannot load font %s", path)
	}
	return nil
}

type fontPreferences struct {
	aliases   map[string]string
	global    string
	koreanHan bool
}

func (c *Context) SetFontFallback(names ...string) error {
	list, err := fontlist.Encode(names)
	if err == nil {
		c.preferences.global = list
	}
	return err
}

func (p fontPreferences) description(ctx pango.Context, request typography.FontInfo) (pango.FontDescription, error) {
	desc, err := createFontDescription(request)
	if err != nil {
		return 0, err
	}
	primary := desc.GetFamily()
	candidates := fontlist.Merge(primary, request.Fallback, p.global)
	if p.koreanHan {
		candidates = append(candidates, fontlist.HanFamilies("ko", primary)...)
	}
	if len(candidates) == 0 && len(p.aliases) == 0 && !strings.Contains(primary, ",") {
		return desc, nil
	}
	names := append([]string{primary}, candidates...)
	for i, name := range names {
		key := strings.ToLower(name)
		if alias := p.aliases[key]; alias != "" {
			names[i] = alias
			continue
		}
		if strings.Contains(name, ",") {
			// Pango splits at every comma. Never reinterpret one name as two.
			names[i] = ""
			continue
		}
		switch key {
		case "sans", "sans-serif", "serif", "monospace", "system-ui":
			if len(candidates) == 0 {
				continue
			}
			desc.SetFamily(name)
			if f := ctx.LoadFont(desc); f != 0 {
				actual := f.Describe()
				names[i] = actual.GetFamily()
				actual.Free()
				f.Unref()
			}
		}
	}
	names = slices.DeleteFunc(names, func(name string) bool { return name == "" })
	if len(names) == 0 {
		names = []string{"sans"}
	}
	desc.SetFamily(strings.Join(names, ","))
	return desc, nil
}

func (c *Context) NewTextLayout(text string, format typography.TextFormat, width, height float32) (typography.TextLayout, error) {
	if err := utils.ValidateTabWidth(format.TabWidth); err != nil {
		return nil, err
	}
	layoutContext := c.fontMap.CreateContext()
	if layoutContext.IsNull() {
		return nil, errors.New("create pango context from font map failed")
	}
	prefs := c.preferences
	if lang := c.lang; lang != "" {
		layoutContext.SetLanguage(pango.LanguageFromString(lang))
		// Pango 1.50 may substitute a different language for Han in a
		// Korean context. Keep Korean candidates after explicit requests.
		prefs.koreanHan = lang == "ko" && strings.ContainsFunc(text, func(r rune) bool { return unicode.Is(unicode.Han, r) })
	}
	desc, err := prefs.description(layoutContext, format.Font)
	if err != nil {
		layoutContext.Unref()
		return nil, err
	}
	defer desc.Free()
	// Fix raster options on this layout's own shaping context. Pango installs
	// its font options when drawing, so setting only the destination Cairo
	// context would not guarantee grayscale alpha on transparent bitmaps.
	options := cairo.FontOptionsCreate()
	if options != 0 {
		options.SetAntialias(cairo.AntialiasGray)
		pango_cairo.ContextSetFontOptions(layoutContext, options)
		options.Destroy()
	}

	layout := pango.LayoutNew(layoutContext)
	if layout.IsNull() {
		layoutContext.Unref()
		return nil, errors.New("create pango layout failed")
	}
	layout.SetText(text)
	layout.SetFontDescription(desc)

	result := newTextLayout(layoutContext, layout, text, format, width, height)
	result.preferences = prefs
	diagnostic.Record(diagnostic.LayoutCreate, 1)
	return result, nil
}

type TextLayout struct {
	preferences      fontPreferences
	context          pango.Context
	layout           pango.Layout
	text             string
	format           typography.TextFormat
	width            float32
	height           float32
	attrs            pango.AttrList
	chars            int
	painter          textPainter
	life             lifecycle.Layout
	strikes          []textRange
	placeholders     map[int]typography.PlaceholderMetrics
	rasterLines      []rasterLine
	rasterLinesValid bool
	rasterSerial     uint32
}

type textRange struct{ start, end int }

func newTextLayout(context pango.Context, layout pango.Layout, text string, format typography.TextFormat, width, height float32) (t *TextLayout) {
	t = &TextLayout{
		context: context,
		layout:  layout,
		text:    text,
		format:  format,
		width:   width,
		height:  height,
		attrs:   pango.AttrListNew(),
		chars:   utf8.RuneCountInString(text),
	}
	// Force the public setters to apply the initial native values. No listener
	// can observe these construction-time notifications.
	t.format.TextAlign = typography.TextAlignment(-1)
	t.format.WrapMode = typography.WrapMode(-1)
	t.SetSize(width, height)
	t.SetTextAlignment(format.TextAlign)
	t.SetWrapMode(format.WrapMode)
	t.format.TabWidth = -1
	t.SetTabWidth(format.TabWidth)
	t.layout.SetAttributes(t.attrs)
	return
}

func (t *TextLayout) Destroy() {
	if !t.life.BeginDestroy() {
		return
	}
	diagnostic.Record(diagnostic.LayoutDestroy, 1)
	t.rasterLines = nil
	t.painter.Destroy()
	if t.layout.Valid() {
		t.layout.Unref()
		t.layout.GObject = 0
	}
	t.attrs.Unref()
	if t.context.Valid() {
		t.context.Unref()
		t.context.GObject = 0
	}
}

func (t *TextLayout) changed() {
	// Native line pointers are borrowed only until any layout mutation.
	t.rasterLines = nil
	t.rasterLinesValid = false
	t.life.Changed()
}

type rasterLine struct {
	line  *pango.LayoutLine
	ink   pango.Rectangle
	x, y  float64
	shift float32
}

// Keep Pango's automatic paragraph direction for shaping. It also swaps
// left and right alignment on RTL lines. Place those lines in the same
// layout box as LTR text. With width -1 all lines need the requested box.
func (t *TextLayout) lineShift(logical pango.Rectangle) float32 {
	if t.format.WrapMode != typography.WrapNone && t.format.TextAlign == typography.TextAlignCenter {
		return 0
	}
	x := utils.LineOffset(t.format.TextAlign, t.width, float32(logical.Width)/pango.Scale)
	return x - float32(logical.X)/pango.Scale
}

func (t *TextLayout) prepareRasterLines() {
	serial := t.layout.GetSerial()
	if t.rasterLinesValid && t.rasterSerial == serial {
		return
	}
	t.rasterLines = nil
	iter := t.layout.GetIter()
	defer iter.Free()
	for {
		line := iter.GetLineReadonly()
		if line == nil {
			break
		}
		var ink, logical pango.Rectangle
		iter.GetLineExtents(&ink, &logical)

		shift := t.lineShift(logical)
		t.rasterLines = append(t.rasterLines, rasterLine{line: line, ink: ink, shift: shift, x: float64(logical.X)/pango.Scale + float64(shift), y: float64(iter.GetBaseline()) / pango.Scale})
		if !iter.NextLine() {
			break
		}
	}
	t.rasterLinesValid = true
	t.rasterSerial = serial
}

func (t *TextLayout) ConnectChanged(fn func()) signal.Handle {
	return t.life.ConnectChanged(fn)
}

func (t *TextLayout) ConnectDestroy(fn func()) signal.Handle {
	return t.life.ConnectDestroy(fn)
}

func (t *TextLayout) Text() string {
	return t.text
}

func (t *TextLayout) Format() typography.TextFormat {
	return t.format
}

func (t *TextLayout) Size() (maxWidth, maxHeight float32) {
	return t.width, t.height
}

func (t *TextLayout) SetSize(maxWidth, maxHeight float32) {
	if t.width == maxWidth && t.height == maxHeight {
		return
	}
	diagnostic.Record(diagnostic.LayoutResize, 1)
	t.width = maxWidth
	t.height = maxHeight
	if t.format.WrapMode != typography.WrapNone {
		t.layout.SetWidth(roundToPixel(t.width) * pango.Scale)
	}
	t.changed()
}

func (t *TextLayout) SetTextAlignment(align typography.TextAlignment) {
	if t.format.TextAlign == align {
		return
	}
	t.format.TextAlign = align
	switch align {
	case typography.TextAlignBegin, typography.TextAlignFill:
		t.layout.SetAlignment(pango.AlignLeft)
	case typography.TextAlignEnd:
		t.layout.SetAlignment(pango.AlignRight)
	case typography.TextAlignCenter:
		t.layout.SetAlignment(pango.AlignCenter)
	}
	t.layout.SetJustify(align == typography.TextAlignFill)
	t.changed()
}

func (t *TextLayout) SetWrapMode(wrap typography.WrapMode) {
	if t.format.WrapMode == wrap {
		return
	}
	t.format.WrapMode = wrap
	switch wrap {
	case typography.WrapChar:
		t.layout.SetWrap(pango.WrapChar)
	case typography.WrapWordChar:
		t.layout.SetWrap(pango.WrapWordChar)
	}
	if wrap != typography.WrapNone {
		t.layout.SetWidth(roundToPixel(t.width) * pango.Scale)
	} else {
		t.layout.SetWidth(-1)
	}
	t.changed()
}

func (t *TextLayout) SetTabWidth(width float32) {
	if err := utils.ValidateTabWidth(width); err != nil {
		panic(err)
	}
	if t.format.TabWidth == width {
		return
	}
	t.format.TabWidth = width
	native := int32(math.Round(float64(width * pango.Scale)))
	if width > 0 && native == 0 {
		native = 1
	}
	if native == 0 {
		t.layout.SetTabs(0)
	} else {
		// Pango extrapolates using the last two stops. Keep tab policy and
		// temporary native ownership in the typography adapter.
		tabs := pango.TabArrayNew(2, false)
		tabs.SetTab(0, pango.TabLeft, native)
		tabs.SetTab(1, pango.TabLeft, native*2)
		t.layout.SetTabs(tabs)
		tabs.Free()
	}
	t.changed()
}

func (t *TextLayout) SetTextFont(start, length int, font typography.FontInfo) {
	utils.CheckTextRange(t.text, start, length)
	desc, err := t.preferences.description(t.context, font)
	if err != nil {
		panic(err)
	}
	defer desc.Free()
	attr := pango.AttrFontDescNew(desc)
	attr.StartIndex, attr.EndIndex = uint32(start), uint32(start+length)
	t.attrs.Change(attr)
	t.layout.ContextChanged()
	t.changed()
}

func (t *TextLayout) SetPlaceholder(start int, metrics *typography.PlaceholderMetrics) {
	utils.CheckPlaceholder(t.text, start, metrics)
	if metrics == nil {
		delete(t.placeholders, start)
	} else {
		if t.placeholders == nil {
			t.placeholders = make(map[int]typography.PlaceholderMetrics)
		}
		t.placeholders[start] = *metrics
	}
	// Keep equal adjacent placeholders distinct. Remove only the shape type.
	t.attrs.RemoveType(pango.AttrShape)
	for start, metrics := range t.placeholders {
		attr := pango.AttrShapeNew(pango.Rectangle{}, pango.Rectangle{Y: -int32(metrics.Baseline * pango.Scale), Width: int32(metrics.Width * pango.Scale), Height: int32(metrics.Height * pango.Scale)})
		attr.StartIndex, attr.EndIndex = uint32(start), uint32(start+3)
		t.attrs.Insert(attr)
	}
	t.layout.ContextChanged()
	t.changed()
}

func createFontDescription(request typography.FontInfo) (pango.FontDescription, error) {
	font, err := utils.ResolveFont(request)
	if err != nil {
		return 0, err
	}
	desc := pango.FontDescriptionNew()
	if desc == 0 {
		return 0, errors.New("create pango font description failed")
	}
	if font.Family == "" {
		font.Family = "sans"
	}
	desc.SetFamily(font.Family)
	desc.SetSize(int(font.Size * pango.Scale))
	desc.SetWeight(pango.Weight(font.Weight))
	desc.SetStretch(pango.Stretch(font.Width - 1))
	desc.SetStyle([]pango.Style{pango.StyleNormal, pango.StyleItalic, pango.StyleOblique}[font.Style])
	return desc, nil
}

func (t *TextLayout) SetTextColor(start, length int, foreground color.Color) {
	if 0 <= start && start < len(t.text) {
		if length < 0 {
			length = len(t.text)
		}

		if foreground == nil {
			foreground = typography.DefaultTextColor()
		}
		c := color.NRGBA64Model.Convert(foreground).(color.NRGBA64)
		attr := pango.AttrForegroundNew(c.R, c.G, c.B)
		attr.StartIndex = uint32(start)
		attr.EndIndex = uint32(start + length)
		t.attrs.Change(attr)
		// PangoCairo treats renderer alpha 0 as "use the default", not fully
		// transparent. The smallest explicit alpha rounds to zero in our 8-bit
		// text bitmap and avoids accidentally painting an opaque black run.
		alpha := pango.AttrForegroundAlphaNew(max(c.A, 1))
		alpha.StartIndex = uint32(start)
		alpha.EndIndex = uint32(start + length)
		t.attrs.Change(alpha)

		t.layout.ContextChanged()
		t.changed()
	}
}

func (t *TextLayout) SetUnderline(start, length int, underline bool) {
	if 0 <= start && start < len(t.text) {
		if length < 0 {
			length = len(t.text)
		}

		value := pango.UnderlineNone
		if underline {
			value = pango.UnderlineSingle
		}
		attr := pango.AttrUnderlineNew(value)
		attr.StartIndex = uint32(start)
		attr.EndIndex = uint32(start + length)
		t.attrs.Change(attr)

		t.layout.ContextChanged()
		t.changed()
	}
}

func (t *TextLayout) SetStrikethrough(start, length int, strike bool) {
	if 0 <= start && start < len(t.text) {
		if length < 0 {
			length = len(t.text)
		}

		end := min(start+length, len(t.text))
		utils.CheckTextRange(t.text, start, end-start)
		ranges := make([]textRange, 0, len(t.strikes)+1)
		for _, r := range t.strikes {
			if r.end <= start || r.start >= end {
				ranges = append(ranges, r)
				continue
			}
			if r.start < start {
				ranges = append(ranges, textRange{r.start, start})
			}
			if r.end > end {
				ranges = append(ranges, textRange{end, r.end})
			}
		}
		if strike {
			ranges = append(ranges, textRange{start, end})
		}
		slices.SortFunc(ranges, func(a, b textRange) int { return a.start - b.start })
		t.strikes = ranges
		// Keep decoration out of native attributes: PangoCairo merges adjacent
		// strikes across font runs. Changing a strike must not reshape the text.
		t.changed()
	}
}

func (t *TextLayout) MeasureSize() (width, height float32) {
	_, _, width, height = t.getExtents()
	return
}

func (t *TextLayout) MeasureMetrics() (lines []typography.TextLine, clusters []typography.TextCluster) {
	lineCount := t.layout.GetLineCount()
	if lineCount == 0 {
		return
	}
	lines = make([]typography.TextLine, 0, lineCount)
	serial := t.layout.GetSerial()
	buildRaster := !t.rasterLinesValid || t.rasterSerial != serial
	if buildRaster {
		t.rasterLines = make([]rasterLine, 0, lineCount)
	}
	clusters = make([]typography.TextCluster, 0, t.chars)
	iter := t.layout.GetIter()
	defer iter.Free()
	var previous *pango.LayoutLine
	var shift float32
	beg := 0
	finishLine := func() {
		if len(lines) == 0 {
			return
		}
		line := &lines[len(lines)-1]
		line.Clusters = clusters[beg:]
		slices.SortFunc(line.Clusters, func(a, b typography.TextCluster) int { return a.Start - b.Start })
		for i := range line.Clusters {
			end := line.Start + line.Length
			if i+1 < len(line.Clusters) {
				end = line.Clusters[i+1].Start
			}
			line.Clusters[i].Length = end - line.Clusters[i].Start
		}
	}
	for {
		nativeLine := iter.GetLineReadonly()
		if nativeLine == nil {
			break
		}
		if nativeLine != previous {
			finishLine()
			var rect, ink pango.Rectangle
			if buildRaster {
				iter.GetLineExtents(&ink, &rect)
			} else {
				iter.GetLineExtents(nil, &rect)
			}
			baseline := iter.GetBaseline()
			shift = t.lineShift(rect)
			if buildRaster {
				t.rasterLines = append(t.rasterLines, rasterLine{line: nativeLine, ink: ink, shift: shift, x: float64(rect.X)/pango.Scale + float64(shift), y: float64(baseline) / pango.Scale})
			}
			lines = append(lines, typography.TextLine{
				Start: int(nativeLine.StartIndex), Length: int(nativeLine.Length),
				X: float32(rect.X)/pango.Scale + shift, Y: float32(rect.Y) / pango.Scale,
				Width: float32(rect.Width) / pango.Scale, Height: float32(rect.Height) / pango.Scale,
				Baseline: float32(baseline) / pango.Scale,
			})
			previous, beg = nativeLine, len(clusters)
		}
		run := iter.GetRunReadonly()
		if run != nil && run.Item != nil && run.Glyphs != nil {
			line := &lines[len(lines)-1]
			_, rect := iter.GetRunExtents()
			// Pango's glyph geometry already contains shaping, justification and
			// tab advances. Sum it in native integer units, in visual order. The
			// native iterator's run origin retains line alignment and bidi order;
			// there is no per-character measurement or independent reshaping.
			x := int64(rect.X) + int64(run.StartXOffset)
			glyphs, logs := run.Glyphs.GlyphInfos(), run.Glyphs.LogClusters()
			for i := 0; i < len(glyphs); {
				start, advance := int(run.Item.Offset+logs[i]), int64(0)
				j := i
				for j < len(glyphs) && logs[j] == logs[i] {
					advance += int64(glyphs[j].Geometry.Width)
					j++
				}
				cluster := typography.TextCluster{
					Start: start, X: float32(x)/pango.Scale + shift, Y: line.Y,
					Width: float32(advance) / pango.Scale, Height: line.Height,
					LineIndex: len(lines) - 1,
					Direction: typography.TextDirection(run.Item.Analysis.Level & 1),
				}
				if placeholder, ok := t.placeholders[start]; ok {
					cluster.Y, cluster.Height = line.Baseline-placeholder.Baseline, placeholder.Height
				}
				clusters = append(clusters, cluster)
				x += advance
				i = j
			}
		}
		if !iter.NextRun() {
			break
		}
	}
	finishLine()
	if buildRaster {
		t.rasterLinesValid = true
		t.rasterSerial = serial
	}
	return
}

func (t *TextLayout) Rasterize(scale float32, region image.Rectangle, buf []byte) (bitmap typography.TextBitmap, err error) {
	if t.life.IsDestroyed() {
		return bitmap, errors.New("pango: rasterize destroyed text layout")
	}
	if scale <= 0 || math.IsNaN(float64(scale)) || math.IsInf(float64(scale), 0) {
		return bitmap, fmt.Errorf("pango: invalid raster scale %v", scale)
	}
	width, height, err := utils.RasterDimensions(region)
	if err != nil || width == 0 || height == 0 {
		return bitmap, err
	}
	if t.painter.bitmap.Width < width || t.painter.bitmap.Height < height {
		// Publish capacity only after every native resource has been created.
		// A failed growth leaves the previous painter usable.
		var next textPainter
		if err = next.Init(width, height); err != nil {
			return bitmap, err
		}
		t.painter.Destroy()
		t.painter = next
	}
	if err = t.painter.DrawTextLayout(t, region, scale); err != nil {
		t.painter.Destroy() // Cairo errors are sticky; retry with a fresh context.
		return bitmap, err
	}
	diagnostic.Record(diagnostic.TextRasterize, 1)
	return t.painter.GetBitmap(width, height, buf), nil
}

func (t *TextLayout) getExtents() (x, y, width, height float32) {
	var rect pango.Rectangle
	t.layout.GetExtents(nil, &rect)
	x = float32(rect.X) / pango.Scale
	y = float32(rect.Y) / pango.Scale
	width = float32(rect.Width) / pango.Scale
	height = float32(rect.Height) / pango.Scale
	return
}

type textPainter struct {
	bitmap    typography.TextBitmap
	surface   cairo.Surface
	context   cairo.Context
	pixelsPin *runtime.Pinner // shared only when ownership moves to TextLayout
}

func (p *textPainter) Init(width, height int) (err error) {
	defer func() {
		if err != nil {
			p.Destroy()
		}
	}()
	p.bitmap = typography.TextBitmap{Width: width, Height: height, Stride: width * 4}
	p.bitmap.Pixels = make([]byte, p.bitmap.Stride*height)
	p.pixelsPin = new(runtime.Pinner)
	if len(p.bitmap.Pixels) > 0 {
		p.pixelsPin.Pin(&p.bitmap.Pixels[0])
	}
	p.surface = cairo.ImageSurfaceCreateForData(p.bitmap.Pixels, cairo.FormatARGB32, width, height, p.bitmap.Stride)
	if status := p.surface.Status(); status != 0 {
		return fmt.Errorf("create cairo image surface err: %v", status)
	}
	p.context = cairo.Create(p.surface)
	if status := p.context.Status(); status != 0 {
		return fmt.Errorf("create cairo context err: %v", status)
	}
	return nil
}

func (p *textPainter) Destroy() {
	if p.context != 0 {
		p.context.Destroy()
	}
	if p.surface != 0 {
		p.surface.Destroy()
	}
	if p.pixelsPin != nil {
		p.pixelsPin.Unpin()
	}
	*p = textPainter{}
}

func (p *textPainter) DrawTextLayout(t *TextLayout, region image.Rectangle, scale float32) (err error) {
	cgo.Memset(cgo.CSlice(p.bitmap.Pixels), 0, cgo.Sizet(len(p.bitmap.Pixels)))
	p.context.Save()
	defer p.context.Restore()

	// Translate in pixels before applying the logical-unit scale. All regions
	// share the original layout origin and the same subpixel glyph phase.
	p.context.Translate(-float64(region.Min.X), -float64(region.Min.Y))
	p.context.Scale(float64(scale), float64(scale))
	r, g, b, a := toColor(t.format.TextColor)
	p.context.SetSourceRGBA(r, g, b, a)
	// Render only native lines whose ink can reach the requested pixel box.
	// The whole paragraph remains the shaping context; this changes rendering
	// traversal, never line breaks or measured glyphs. Include a physical-pixel
	// antialiasing fringe, including negative ink and italic overhang.
	t.prepareRasterLines()
	for _, line := range t.rasterLines {
		ink := line.ink
		left := math.Floor((float64(ink.X)/pango.Scale+float64(line.shift))*float64(scale)) - 1
		top := math.Floor(float64(ink.Y)/pango.Scale*float64(scale)) - 1
		right := math.Ceil((float64(int64(ink.X)+int64(ink.Width))/pango.Scale+float64(line.shift))*float64(scale)) + 1
		bottom := math.Ceil(float64(int64(ink.Y)+int64(ink.Height))/pango.Scale*float64(scale)) + 1
		if right <= float64(region.Min.X) || left >= float64(region.Max.X) || bottom <= float64(region.Min.Y) || top >= float64(region.Max.Y) {
			continue
		}
		p.context.Save()
		p.context.Translate(line.x, line.y)
		// A Cairo path current point is quantized in device space. Translating
		// the matrix with no current point preserves the original fractional
		// baseline exactly, including fractional raster scales and tile offsets.
		p.context.NewPath()
		pango_cairo.ShowLayoutLine(p.context, line.line)
		p.context.Restore()
	}
	t.drawStrikethrough(p.context, 0, 0)
	if status := p.context.Status(); status != 0 {
		return fmt.Errorf("cairo draw pango layout err: %v", status)
	}
	return nil
}

func (t *TextLayout) drawStrikethrough(cr cairo.Context, originX, originY float32) {
	if len(t.strikes) == 0 {
		return
	}
	iter := t.layout.GetIter()
	defer iter.Free()
	for {
		run := iter.GetRunReadonly()
		if run != nil && run.Item != nil {
			item := run.Item
			metrics := pango.Font(item.Analysis.Font).GetMetrics(item.Analysis.Language)
			thickness := float64(metrics.GetStrikethroughThickness()) / pango.Scale
			center := float64(iter.GetBaseline()-int(run.YOffset)-metrics.GetStrikethroughPosition())/pango.Scale + float64(originY)
			metrics.Unref()
			r, g, b, a := toColor(t.format.TextColor)
			for attrs := item.Analysis.ExtraAttributes(); attrs != nil; attrs = attrs.Next {
				switch attrs.Data.Type() {
				case pango.AttrForeground:
					c := attrs.Data.ColorValue()
					r, g, b = float64(c.Red)/65535, float64(c.Green)/65535, float64(c.Blue)/65535
				case pango.AttrForegroundAlpha:
					a = float64(attrs.Data.IntValue()) / 65535
				}
			}
			_, rect := iter.GetRunExtents()
			var logical pango.Rectangle
			iter.GetLineExtents(nil, &logical)
			shift := t.lineShift(logical)
			for _, span := range t.strikes {
				start, end := max(span.start, int(item.Offset)), min(span.end, int(item.Offset+item.Length))
				if start >= end {
					continue
				}
				text := t.text[item.Offset : item.Offset+item.Length]
				x1 := run.Glyphs.IndexToX(text, &item.Analysis, start-int(item.Offset), false)
				x2 := run.Glyphs.IndexToX(text, &item.Analysis, end-int(item.Offset), false)
				cr.SetSourceRGBA(r, g, b, a)
				cr.Rectangle(float64(rect.X+int32(min(x1, x2)))/pango.Scale+float64(originX+shift), center-thickness/2, float64(absInt(x2-x1))/pango.Scale, thickness)
				cr.Fill()
			}
		}
		if !iter.NextRun() {
			break
		}
	}
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

func (p *textPainter) GetBitmap(width, height int, buf []byte) (bitmap typography.TextBitmap) {
	bitmap = utils.CopyBitmap(p.bitmap, width, height, buf)
	utils.ReverseBitmap(bitmap)
	return
}

func roundToPixel(num float32) int {
	return int(num + 0.99)
}

func toColor(c color.Color) (r, g, b, a float64) {
	if c == nil {
		c = typography.DefaultTextColor()
	}
	// cairo_set_source_rgba accepts straight components, not Go's RGBA values.
	nrgba := color.NRGBA64Model.Convert(c).(color.NRGBA64)
	r = float64(nrgba.R) / 65535.0
	g = float64(nrgba.G) / 65535.0
	b = float64(nrgba.B) / 65535.0
	a = float64(nrgba.A) / 65535.0
	return
}
