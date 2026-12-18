package coretext

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unsafe"

	"github.com/goexlib/cgo"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/internal/diagnostic"
	"github.com/golang-gui/goui/platform/darwin/frameworks"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/core_foundation"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/core_graphics"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/core_text"
	"github.com/golang-gui/goui/platform/typography"
	"github.com/golang-gui/goui/platform/typography/internal/fontlist"
	"github.com/golang-gui/goui/platform/typography/internal/lifecycle"
	"github.com/golang-gui/goui/platform/typography/utils"
)

type Context struct {
	fontFiles map[string]CFArrayRef
	fonts     fontPreferences
}

func NewContext() (typography.Context, error) {
	err := frameworks.InitTypography()
	if err != nil {
		return nil, err
	}
	return &Context{}, nil
}

func (c *Context) Name() string {
	return "CoreText"
}

func (c *Context) Destroy() {
	for _, descriptors := range c.fontFiles {
		CFRelease(descriptors)
	}
	c.fontFiles = nil
	c.fonts = fontPreferences{}
}

func (c *Context) NewTextLayout(text string, format typography.TextFormat, width, height float32) (typography.TextLayout, error) {
	if err := utils.ValidateTabWidth(format.TabWidth); err != nil {
		return nil, err
	}
	layout, err := newTextLayout(c, text, format, width, height)
	if err == nil {
		diagnostic.Record(diagnostic.LayoutCreate, 1)
	}
	return layout, err
}

// TextLayout implements typography.TextLayout using Core Text.
type TextLayout struct {
	fonts    fontPreferences
	text     string
	format   typography.TextFormat
	width    float32
	height   float32
	position utils.StringPosition

	attrString CFMutableAttributedStringRef
	textLength int // UTF-16 length

	colorSpace CGColorSpaceRef

	dirty           bool // whether attrString has been modified and CTFrame need rebuild
	frame           CTFrameRef
	layoutSize      CGSize
	lines           []lineInfo
	adjustedOrigins bool
	painter         textPainter
	life            lifecycle.Layout
	placeholders    map[int]typography.PlaceholderMetrics
}

type inlineMetrics struct{ ascent, descent, width float64 }

var inlineCallbacks = CTRunDelegateCallbacks{
	Version:    1,
	Deallocate: cgo.NewCallback(func(refCon unsafe.Pointer) { cgo.Free(refCon) }),
	GetAscent:  cgo.NewCallback(func(refCon unsafe.Pointer) float64 { return (*inlineMetrics)(refCon).ascent }),
	GetDescent: cgo.NewCallback(func(refCon unsafe.Pointer) float64 { return (*inlineMetrics)(refCon).descent }),
	GetWidth:   cgo.NewCallback(func(refCon unsafe.Pointer) float64 { return (*inlineMetrics)(refCon).width }),
}

func (t *TextLayout) SetPlaceholder(start int, metrics *typography.PlaceholderMetrics) {
	utils.CheckPlaceholder(t.text, start, metrics)
	r := CFRangeMake(t.position.ToUtf16(start), 1)
	if metrics == nil {
		CFAttributedStringRemoveAttribute(t.attrString, r, KCTRunDelegateAttributeName)
		delete(t.placeholders, start)
	} else {
		// C-owned numeric refCon avoids retaining a pointer into Go's moving stack
		// or tying native callbacks to a GUI object. The delegate frees it.
		data := cgo.Malloc(cgo.Sizet(unsafe.Sizeof(inlineMetrics{})))
		if data == nil {
			panic("coretext: allocate inline metrics failed")
		}
		*(*inlineMetrics)(data) = inlineMetrics{float64(metrics.Baseline), float64(metrics.Height - metrics.Baseline), float64(metrics.Width)}
		delegate := CTRunDelegateCreate(&inlineCallbacks, data)
		if delegate == 0 {
			cgo.Free(data)
			panic("coretext: create run delegate failed")
		}
		CFAttributedStringSetAttribute(t.attrString, r, KCTRunDelegateAttributeName, delegate)
		CFRelease(delegate) // attributed string owns the native reference
		if t.placeholders == nil {
			t.placeholders = make(map[int]typography.PlaceholderMetrics)
		}
		t.placeholders[start] = *metrics
	}
	t.dirty = true
	t.life.Changed()
}

type lineInfo struct {
	line      CTLineRef
	origin    CGPoint
	u16Start  int
	u16Length int
	ascent    float64
	descent   float64
	leading   float64
	width     float64
}

func newTextLayout(c *Context, text string, format typography.TextFormat, width, height float32) (*TextLayout, error) {
	if _, err := utils.ResolveFont(format.Font); err != nil {
		return nil, err
	}
	textStr := CFStringCreateWithString(text)
	if textStr == 0 {
		return nil, errors.New("create text string failed")
	}
	defer CFRelease(textStr)

	ctFont := c.fonts.create(format.Font)
	if ctFont == 0 {
		return nil, errors.New("create font failed")
	}
	defer CFRelease(ctFont)

	t := &TextLayout{
		fonts:    c.fonts,
		text:     text,
		format:   format,
		width:    width,
		height:   height,
		position: utils.CalcStringPosition(text),
		dirty:    true,
	}

	t.colorSpace = CGColorSpaceCreateDeviceRGB()
	if t.colorSpace == 0 {
		return nil, errors.New("create device RGB color space failed ")
	}

	fgColor := createCGColor(t.colorSpace, toRGBAColor(format.TextColor))
	if fgColor == 0 {
		t.Destroy()
		return nil, errors.New("create text color failed")
	}
	defer CGColorRelease(fgColor)

	t.attrString = CFAttributedStringCreateMutable(0, 0)
	if t.attrString == 0 {
		t.Destroy()
		return nil, errors.New("create attributed string failed")
	}

	CFAttributedStringReplaceString(t.attrString, CFRangeMake(0, 0), textStr)
	t.textLength = CFAttributedStringGetLength(t.attrString)

	textRange := CFRangeMake(0, t.textLength)

	CFAttributedStringBeginEditing(t.attrString)
	CFAttributedStringSetAttribute(t.attrString, textRange, KCTFontAttributeName, ctFont)
	CFAttributedStringSetAttribute(t.attrString, textRange, KCTForegroundColorAttributeName, fgColor)
	CFAttributedStringEndEditing(t.attrString)

	t.updateParagraphStyle()

	return t, nil
}

func (t *TextLayout) Destroy() {
	if !t.life.BeginDestroy() {
		return
	}
	diagnostic.Record(diagnostic.LayoutDestroy, 1)
	t.painter.Destroy()
	t.releaseFrame()
	if t.attrString != 0 {
		CFRelease(t.attrString)
		t.attrString = 0
	}
	if t.colorSpace != 0 {
		CGColorSpaceRelease(t.colorSpace)
		t.colorSpace = 0
	}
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
	t.width, t.height = maxWidth, maxHeight
	t.dirty = true
	t.life.Changed()
}

func (t *TextLayout) SetTextAlignment(align typography.TextAlignment) {
	if t.format.TextAlign == align {
		return
	}
	t.format.TextAlign = align
	t.updateParagraphStyle()
	t.life.Changed()
}

func (t *TextLayout) SetWrapMode(wrap typography.WrapMode) {
	if t.format.WrapMode == wrap {
		return
	}
	t.format.WrapMode = wrap
	t.updateParagraphStyle()
	t.life.Changed()
}

func (t *TextLayout) SetTextFont(start, length int, font typography.FontInfo) {
	utils.CheckTextRange(t.text, start, length)
	if _, err := utils.ResolveFont(font); err != nil {
		panic(err)
	}
	u16Start, u16End := t.position.ToUtf16(start), t.position.ToUtf16(start+length)
	ctFont := t.fonts.create(font)
	if ctFont == 0 {
		panic("coretext: create font failed")
	}
	defer CFRelease(ctFont)
	CFAttributedStringSetAttribute(t.attrString, CFRangeMake(u16Start, u16End-u16Start), KCTFontAttributeName, ctFont)
	t.dirty = true
	t.life.Changed()
}

func (t *TextLayout) SetTextColor(start, length int, c color.Color) {
	if 0 <= start && 0 < length {
		u16Start := t.position.ToUtf16(start)
		u16End := t.position.ToUtf16(start + length)
		if u16End < 0 {
			u16End = t.textLength
		}

		fgColor := createCGColor(t.colorSpace, toRGBAColor(c))
		if fgColor != 0 {
			defer CFRelease(fgColor)
			CFAttributedStringBeginEditing(t.attrString)
			CFAttributedStringSetAttribute(t.attrString, CFRangeMake(u16Start, u16End-u16Start), KCTForegroundColorAttributeName, fgColor)
			CFAttributedStringEndEditing(t.attrString)
			t.dirty = true
			t.life.Changed()
		}
	}
}

func (t *TextLayout) SetUnderline(start, length int, underline bool) {
	if 0 <= start && 0 < length {
		u16Start := t.position.ToUtf16(start)
		u16End := t.position.ToUtf16(start + length)
		if u16End < 0 {
			u16End = t.textLength
		}

		style := KCTUnderlineStyleNone
		if underline {
			style = KCTUnderlineStyleSingle
		}
		cfNum := CFNumberCreateInt32(int32(style))
		if cfNum != 0 {
			defer CFRelease(cfNum)
			CFAttributedStringBeginEditing(t.attrString)
			CFAttributedStringSetAttribute(t.attrString, CFRangeMake(u16Start, u16End-u16Start), KCTUnderlineStyleAttributeName, cfNum)
			CFAttributedStringEndEditing(t.attrString)
			t.dirty = true
			t.life.Changed()
		}
	}
}

func (t *TextLayout) SetStrikethrough(start, length int, strike bool) {
	if 0 <= start && 0 < length && KCTStrikethroughStyleAttributeName != 0 {
		u16Start := t.position.ToUtf16(start)
		u16End := t.position.ToUtf16(start + length)
		if u16End < 0 {
			u16End = t.textLength
		}

		val := int32(0)
		if strike {
			val = int32(KCTUnderlineStyleSingle)
		}
		cfNum := CFNumberCreateInt32(val)
		if cfNum != 0 {
			defer CFRelease(cfNum)
			CFAttributedStringBeginEditing(t.attrString)
			CFAttributedStringSetAttribute(t.attrString, CFRangeMake(u16Start, u16End-u16Start), KCTStrikethroughStyleAttributeName, cfNum)
			CFAttributedStringEndEditing(t.attrString)
			t.dirty = true
			t.life.Changed()
		}
	}
}

func (t *TextLayout) MeasureSize() (width, height float32) {
	t.ensureFrame()
	_, _, width, height = t.getExtents()
	return
}

func (t *TextLayout) MeasureMetrics() (lines []typography.TextLine, clusters []typography.TextCluster) {
	t.ensureFrame()

	if len(t.lines) == 0 {
		return
	}

	height := t.layoutSize.Height
	lines = make([]typography.TextLine, 0, len(t.lines))
	clusters = make([]typography.TextCluster, 0, t.textLength)
	// Scratch belongs to this call, never a layout or returned result. Wrapped
	// paragraphs may contain thousands of short native runs; retain capacity
	// between runs instead of allocating three buffers and a map for each line.
	var positions []CGPoint
	var advances []CGSize
	var indices []CFIndex
	clusterByIndex := make(map[int]int)

	for lineIndex, li := range t.lines {
		baseline := float32(height - li.origin.Y)
		lineX := float32(li.origin.X)
		lineY := float32(height - (li.origin.Y + li.ascent + li.leading))
		lineWidth := float32(li.width)
		lineHeight := float32(li.ascent + li.descent + li.leading)

		u8Start := t.position.ToUtf8(li.u16Start)
		u8End := t.position.ToUtf8(li.u16Start + li.u16Length)
		if u8End < 0 {
			u8End = len(t.text)
		}
		// CoreText includes the paragraph separator in a line's string range.
		// Keep it out of visible clusters, as in Pango and DirectWrite.
		u8End = u8Start + len(strings.TrimRight(t.text[u8Start:u8End], "\r\n\u2028\u2029"))

		line := typography.TextLine{
			Start:    u8Start,
			Length:   u8End - u8Start,
			X:        lineX,
			Y:        lineY,
			Width:    lineWidth,
			Height:   lineHeight,
			Baseline: baseline,
		}

		clustersBeg := len(clusters)
		clear(clusterByIndex)

		// Get clusters from runs
		runs := CTLineGetGlyphRuns(li.line)
		runCount := CFArrayGetCount(runs)
		for ri := 0; ri < runCount; ri++ {
			run := CFArrayGetValueAtIndex(runs, ri)
			status := CTRunGetStatus(run)
			isRTL := (status & KCTRunStatusRightToLeft) != 0

			glyphCount := CTRunGetGlyphCount(run)
			if glyphCount == 0 {
				continue
			}

			positions = slices.Grow(positions[:0], glyphCount)[:glyphCount]
			CTRunGetPositions(run, CFRangeMake(0, 0), positions)
			advances = slices.Grow(advances[:0], glyphCount)[:glyphCount]
			CTRunGetAdvances(run, CFRangeMake(0, 0), advances)

			indices = slices.Grow(indices[:0], glyphCount)[:glyphCount]
			CTRunGetStringIndices(run, CFRangeMake(0, 0), indices)

			// A string index may map to several positioned glyphs. Group by
			// that index (not glyph order), preserving native advance geometry.
			for gi := 0; gi < glyphCount; gi++ {
				u16Idx := int(indices[gi])
				u8Pos := t.position.ToUtf8(u16Idx)
				if u8Pos < u8Start || u8Pos >= u8End {
					continue
				}
				x0 := lineX + float32(positions[gi].X)
				x1 := x0 + float32(advances[gi].Width)
				left, right := min(x0, x1), max(x0, x1)
				if ci, ok := clusterByIndex[u8Pos]; ok {
					cluster := &clusters[ci]
					right = max(right, cluster.X+cluster.Width)
					cluster.X = min(left, cluster.X)
					cluster.Width = right - cluster.X
					continue
				}

				cluster := typography.TextCluster{
					Start:     u8Pos,
					X:         left,
					Y:         lineY,
					Width:     right - left,
					Height:    lineHeight,
					LineIndex: lineIndex,
				}
				if placeholder, ok := t.placeholders[u8Pos]; ok {
					cluster.Y, cluster.Height = line.Baseline-placeholder.Baseline, placeholder.Height
				}
				if isRTL {
					cluster.Direction = typography.TextRightToLeft
				}
				clusterByIndex[u8Pos] = len(clusters)
				clusters = append(clusters, cluster)
			}
		}

		line.Clusters = clusters[clustersBeg:]
		slices.SortFunc(line.Clusters, func(a, b typography.TextCluster) int {
			return a.Start - b.Start
		})
		for i := range line.Clusters {
			end := u8End
			if i+1 < len(line.Clusters) {
				end = line.Clusters[i+1].Start
			}
			line.Clusters[i].Length = end - line.Clusters[i].Start
		}
		lines = append(lines, line)
	}
	return
}

func (t *TextLayout) Rasterize(scale float32, region image.Rectangle, buf []byte) (bitmap typography.TextBitmap, err error) {
	if t.life.IsDestroyed() {
		return bitmap, errors.New("coretext: rasterize destroyed text layout")
	}
	if scale <= 0 || math.IsNaN(float64(scale)) || math.IsInf(float64(scale), 0) {
		return bitmap, fmt.Errorf("coretext: invalid raster scale %v", scale)
	}
	width, height, err := utils.RasterDimensions(region)
	if err != nil || width == 0 || height == 0 {
		return bitmap, err
	}
	t.ensureFrame()
	if t.painter.bitmap.Width < width || t.painter.bitmap.Height < height {
		var next textPainter
		if err = next.Init(width, height); err != nil {
			return bitmap, err
		}
		t.painter.Destroy()
		t.painter = next
	}
	if err = t.painter.DrawTextLayout(t, region, scale); err != nil {
		t.painter.Destroy()
		return bitmap, err
	}
	diagnostic.Record(diagnostic.TextRasterize, 1)
	return t.painter.GetBitmap(width, height, buf), nil
}

func (t *TextLayout) SetTabWidth(width float32) {
	if err := utils.ValidateTabWidth(width); err != nil {
		panic(err)
	}
	if t.format.TabWidth == width {
		return
	}
	t.format.TabWidth = width
	t.updateParagraphStyle()
	t.life.Changed()
}

func (t *TextLayout) updateParagraphStyle() {
	alignment := convertAlignment(t.format.TextAlign)
	lineBreak := convertLineBreakMode(t.format.WrapMode)
	paraStyle := CreateParagraphStyleWithTabs(alignment, lineBreak, CGFloat(t.format.TabWidth))
	if paraStyle != 0 {
		defer CFRelease(paraStyle)
		CFAttributedStringBeginEditing(t.attrString)
		CFAttributedStringSetAttribute(t.attrString, CFRangeMake(0, t.textLength), KCTParagraphStyleAttributeName, paraStyle)
		CFAttributedStringEndEditing(t.attrString)
		t.dirty = true
	}
}

func (t *TextLayout) releaseFrame() {
	if t.frame != 0 {
		CFRelease(t.frame)
		t.frame = 0
		t.lines = nil
		t.adjustedOrigins = false
		t.layoutSize = CGSize{}
	}
}

func (t *TextLayout) ensureFrame() {
	if !t.dirty {
		return
	}

	t.dirty = false
	t.releaseFrame()

	if t.textLength == 0 {
		return
	}

	// CoreText may otherwise omit Unicode analysis for a long paragraph.
	// ParagraphLayout bounds interactive work; a directly created TextLayout
	// must still preserve the requested text's shaping and writing direction.
	options := CFDictionaryCreate([]CFTypeRef{KCTTypesetterOptionAllowUnboundedLayout}, []CFTypeRef{KCFBooleanTrue})
	defer CFRelease(options)
	typesetter := CTTypesetterCreateWithAttributedStringAndOptions(t.attrString, options)
	if typesetter == 0 {
		return
	}
	defer CFRelease(typesetter)
	framesetter := CTFramesetterCreateWithTypesetter(typesetter)
	if framesetter != 0 {
		defer CFRelease(framesetter)

		textRange := CFRangeMake(0, 0)
		// Shaping must cover the text independently of the raster request. The
		// old 20000-point frame truncated tall paragraphs. Unwrapped lines also
		// need their natural width before choosing a containing frame.
		size := CGSize{Width: float64(t.width), Height: math.MaxFloat64}
		if t.format.WrapMode == typography.WrapNone {
			size.Width = math.MaxFloat64
		}
		t.layoutSize, _ = CTFramesetterSuggestFrameSizeWithConstraints(framesetter, textRange, 0, size)
		frameSize := t.layoutSize
		// The suggested footprint can have zero width for whitespace/zero-width
		// inline objects. A degenerate path produces no lines. Lay out those runs
		// in the requested width while keeping their measured advance unchanged.
		frameSize.Width = max(frameSize.Width, float64(t.width))
		if frameSize.Width > 0 && frameSize.Height > 0 {
			path := CGPathCreateWithRect(CGRect{Size: frameSize}, nil)
			if path != 0 {
				defer CFRelease(path)

				t.frame = CTFramesetterCreateFrame(framesetter, textRange, path, 0)
				if t.frame != 0 {
					lines := CTFrameGetLines(t.frame)
					lineCount := CFArrayGetCount(lines)
					t.lines = make([]lineInfo, lineCount)
					origins := make([]CGPoint, lineCount)
					CTFrameGetLineOrigins(t.frame, CFRange{}, origins)
					for i := 0; i < lineCount; i++ {
						line := CFArrayGetValueAtIndex(lines, i)
						lineRange := CTLineGetStringRange(line)
						width, ascent, descent, leading := CTLineGetTypographicBounds(line)
						// CoreText places short justified RTL lines at the right
						// edge. Keep the shaped runs and use the layout start.
						if t.format.TextAlign == typography.TextAlignFill && origins[i].X > 0 {
							origins[i].X = 0
							t.adjustedOrigins = true
						}
						t.lines[i].line = line
						t.lines[i].origin = origins[i]
						t.lines[i].u16Start = lineRange.Location
						t.lines[i].u16Length = lineRange.Length
						t.lines[i].width = width
						t.lines[i].ascent = ascent
						t.lines[i].descent = descent
						t.lines[i].leading = leading
					}
				}
			}
		}
	}
}

func (t *TextLayout) getExtents() (x, y, width, height float32) {
	if t.frame == 0 {
		return
	}

	minX := float32(math.MaxFloat32)
	minY := float32(math.MaxFloat32)
	maxX := float32(0)
	maxY := float32(0)

	for _, line := range t.lines {
		ox := float32(line.origin.X)
		oy := float32(t.layoutSize.Height - (line.origin.Y + line.ascent + line.leading))
		lineRight := ox + float32(line.width)
		lineBottom := oy + float32(line.ascent+line.descent+line.leading)
		minX = min(minX, ox)
		minY = min(minY, oy)
		maxX = max(maxX, lineRight)
		maxY = max(maxY, lineBottom)
	}

	x = minX
	y = minY
	width = maxX - minX
	height = maxY - minY

	return
}

// ========== Text Painter ==========

type textPainter struct {
	bitmap    typography.TextBitmap
	cgCtx     CGContextRef
	cs        CGColorSpaceRef
	pixelsPin *runtime.Pinner // pointer survives transfer of painter ownership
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
	p.cs = CGColorSpaceCreateDeviceRGB()
	if p.cs == 0 {
		return errors.New("failed to create bitmap color space")
	}
	p.cgCtx = CGBitmapContextCreate(p.bitmap.Pixels, width, height, 8, p.bitmap.Stride, p.cs, CGImageAlphaPremultipliedLast)
	if p.cgCtx == 0 {
		return errors.New("failed to create bitmap context")
	}
	CGContextSetShouldAntialias(p.cgCtx, true)
	CGContextSetAllowsAntialiasing(p.cgCtx, true)
	return nil
}

func (p *textPainter) Destroy() {
	if p.cgCtx != 0 {
		CGContextRelease(p.cgCtx)
	}
	if p.pixelsPin != nil {
		p.pixelsPin.Unpin()
	}
	if p.cs != 0 {
		CGColorSpaceRelease(p.cs)
	}
	*p = textPainter{}
}

func (p *textPainter) DrawTextLayout(t *TextLayout, region image.Rectangle, scale float32) error {
	CGContextSaveGState(p.cgCtx)
	defer CGContextRestoreGState(p.cgCtx)
	CGContextClearRect(p.cgCtx, CGRectMake(0, 0, float64(p.bitmap.Width), float64(p.bitmap.Height)))
	if t.frame == 0 {
		return nil
	}
	// CoreText uses an upward Y axis. Put the requested layout pixel region
	// at the top-left of the retained buffer, regardless of its capacity.
	CGContextTranslateCTM(p.cgCtx, -float64(region.Min.X), float64(p.bitmap.Height)+float64(region.Min.Y)-t.layoutSize.Height*float64(scale))
	CGContextScaleCTM(p.cgCtx, float64(scale), float64(scale))
	if !t.adjustedOrigins {
		CGContextSetTextMatrix(p.cgCtx, CGAffineTransformIdentity)
		CTFrameDraw(t.frame, p.cgCtx)
		return nil
	}
	// CTFrameDraw uses the original frame positions. Draw the same CTLines
	// at the origins used by MeasureMetrics. CTLineDraw may change graphics
	// state, and the text matrix is independent of the saved graphics state.
	for _, line := range t.lines {
		CGContextSaveGState(p.cgCtx)
		CGContextSetTextMatrix(p.cgCtx, CGAffineTransformIdentity)
		CGContextSetTextPosition(p.cgCtx, line.origin.X, line.origin.Y)
		CTLineDraw(line.line, p.cgCtx)
		CGContextRestoreGState(p.cgCtx)
	}
	return nil
}

func (p *textPainter) GetBitmap(width, height int, buf []byte) typography.TextBitmap {
	return utils.CopyBitmap(p.bitmap, width, height, buf)
}

func createCTFont(font typography.FontInfo) CTFontRef {
	font, err := utils.ResolveFont(font)
	if err != nil {
		return 0
	}
	size := float64(font.Size)
	if font.Family == "" {
		font.Family = ".AppleSystemUIFont"
	}
	if font.Weight == typography.FontWeightRegular && font.Width == typography.FontWidthNormal && font.Style == typography.FontStyleNormal {
		return CTFontCreateWithName(font.Family, size, nil)
	}
	// CoreText weight is -1..1, not the OpenType 100..900 scale. Values at
	// common weights match NSFontWeight/CTFont weight constants.
	weightValue := CFNumberCreateFloat64(traitWeight(font.Weight))
	widthValue := CFNumberCreateFloat64(float64(int(font.Width)-5) / 4)

	defer CFRelease(weightValue)
	defer CFRelease(widthValue)
	traitKeys := []CFTypeRef{KCTFontWeightTrait, KCTFontWidthTrait}
	traitValues := []CFTypeRef{weightValue, widthValue}
	if font.Style != typography.FontStyleNormal {
		italic := CFNumberCreateInt32(1) // kCTFontTraitItalic, matching a native face
		defer CFRelease(italic)
		traitKeys = append(traitKeys, KCTFontSymbolicTrait)
		traitValues = append(traitValues, italic)
		if font.Style == typography.FontStyleOblique {
			slant := CFNumberCreateFloat64(0.2)
			defer CFRelease(slant)
			traitKeys = append(traitKeys, KCTFontSlantTrait)
			traitValues = append(traitValues, slant)
		}
	}
	traits := CFDictionaryCreate(traitKeys, traitValues)
	defer CFRelease(traits)
	family := CFStringCreateWithString(font.Family)
	defer CFRelease(family)
	attributes := CFDictionaryCreate([]CFTypeRef{KCTFontFamilyNameAttribute, KCTFontTraitsAttribute}, []CFTypeRef{family, traits})
	defer CFRelease(attributes)
	desc := CTFontDescriptorCreateWithAttributes(attributes)
	if desc == 0 {
		return 0
	}
	defer CFRelease(desc)
	return CTFontCreateWithFontDescriptor(desc, size, nil)
}

func convertAlignment(align typography.TextAlignment) CTTextAlignment {
	switch align {
	case typography.TextAlignEnd:
		return KCTTextAlignmentRight
	case typography.TextAlignCenter:
		return KCTTextAlignmentCenter
	case typography.TextAlignFill:
		return KCTTextAlignmentJustified
	default:
		return KCTTextAlignmentLeft
	}
}

func convertLineBreakMode(wrap typography.WrapMode) CTLineBreakMode {
	switch wrap {
	case typography.WrapNone:
		return KCTLineBreakByClipping
	case typography.WrapChar:
		return KCTLineBreakByCharWrapping
	default:
		return KCTLineBreakByWordWrapping
	}
}

func toRGBAColor(c color.Color) color.RGBA {
	if c == nil {
		c = typography.DefaultTextColor()
	}
	return color.RGBAModel.Convert(c).(color.RGBA)
}

func createCGColor(colorSpace CGColorSpaceRef, rgba color.RGBA) CFTypeRef {
	// CGColor components are straight; the bitmap target remains premultiplied.
	c := color.NRGBA64Model.Convert(rgba).(color.NRGBA64)
	components := []CGFloat{
		float64(c.R) / 65535.0,
		float64(c.G) / 65535.0,
		float64(c.B) / 65535.0,
		float64(c.A) / 65535.0,
	}
	return CFTypeRef(CGColorCreate(colorSpace, components))
}

func roundToPixel(v float32) int {
	return int(v + 0.99)
}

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
