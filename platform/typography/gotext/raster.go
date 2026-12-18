package gotext

import (
	"bytes"
	"container/list"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"strconv"

	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/font/opentype/tables"
	"github.com/golang-gui/oksvg"
	"github.com/golang-gui/rasterx"
	"github.com/golang-gui/scanFT"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
	"golang.org/x/image/math/fixed"

	"github.com/golang-gui/goui/internal/diagnostic"
	"github.com/golang-gui/goui/platform/typography"
	"github.com/golang-gui/goui/platform/typography/utils"
)

func (l *layout) Rasterize(scale float32, region image.Rectangle, buf []byte) (typography.TextBitmap, error) {
	if l.life.IsDestroyed() {
		return typography.TextBitmap{}, errors.New("gotext: destroyed layout")
	}
	if !(scale > 0) || math.IsInf(float64(scale), 0) {
		return typography.TextBitmap{}, errors.New("gotext: invalid raster scale")
	}
	w, h, err := utils.RasterDimensions(region)
	if err != nil || w == 0 || h == 0 {
		return typography.TextBitmap{}, err
	}
	l.ensureLayout()
	n := 4 * w * h
	if cap(buf) < n {
		buf = make([]byte, n)
	} else {
		buf = buf[:n]
		clear(buf)
	}
	img := &image.RGBA{Pix: buf, Stride: w * 4, Rect: region}
	r := glyphRaster{dst: img, masks: l.masks, fonts: l.fonts}
	for _, it := range l.items {
		c := it.cluster
		if _, ok := l.placeholders[c.Start]; ok {
			continue
		}
		// Snap the line once, before applying individual glyph offsets.
		base := math.Round(float64(l.lines[c.LineIndex].Baseline) * float64(scale))
		left := float64(c.X) * float64(scale)
		right := float64(c.X+c.Width) * float64(scale)
		unit := float64(it.unit) * float64(scale)
		s := l.styleAt(c.Start)
		x := left
		for _, g := range it.glyphs {
			if g.GlyphID == font.EmptyGlyph {
				x += float64(g.Advance) * unit / 64
				continue
			}
			gx, gy := x+float64(g.XOffset)*unit/64, base-float64(g.YOffset)*unit/64
			if err := r.drawGlyph(it.face, g.GlyphID, gx, gy, unit, s.color); err != nil {
				return typography.TextBitmap{}, err
			}
			x += float64(g.Advance) * unit / 64
		}
		if s.underline {
			decoration(img, left, right, base, unit, it.face, font.UnderlinePosition, font.UnderlineThickness, s.color)
		}
		if s.strike {
			decoration(img, left, right, base, unit, it.face, font.StrikethroughPosition, font.StrikethroughThickness, s.color)
		}
	}
	diagnostic.Record(diagnostic.TextRasterize, 1)
	return typography.TextBitmap{Width: w, Height: h, Stride: img.Stride, Pixels: buf}, nil
}

func decoration(dst *image.RGBA, left, right, base, unit float64, f *font.Face, pos, thick font.LineMetric, ink color.Color) {
	height := max(1, math.Round(float64(f.LineMetric(thick))*unit))
	top := math.Round(base - float64(f.LineMetric(pos))*unit - height/2)
	r := image.Rect(int(math.Round(left)), int(top), int(math.Round(right)), int(top+height))
	draw.Draw(dst, r, image.NewUniform(ink), image.Point{}, draw.Over)
}

// A raster request lazily allocates scan conversion scratch on its first miss.
type glyphRaster struct {
	dst     *image.RGBA
	masks   *maskCache
	fonts   *collection
	scanner *scanFT.ScannerFT
	fill    *rasterx.Filler
	scratch image.RGBA
	source  image.Uniform
}

// Color descriptions are selected by glyph ID after shaping. Unsupported
// formats keep their outline when available.
func (r *glyphRaster) drawGlyph(face *font.Face, id font.GID, x, y, unit float64, ink color.Color) error {
	if face.COLR != nil {
		if glyph, ok := face.GlyphDataColor(id); ok {
			if layers, ok := glyph.Paint.(tables.PaintColrLayersResolved); ok && len(layers) > 0 {
				if drawn, err := r.layers(face, layers, x, y, unit, ink); drawn || err != nil {
					return err
				}
			}
		}
	}
	if support := r.fonts.support[face]; support.bitmap != nil {
		if r.bitmap(support.bitmap, id, x, y, unit, ink) {
			return nil
		}
		if !support.outline {
			if space, ok := face.NominalGlyph(' '); ok && space == id {
				return nil
			}
			fallback := r.fonts.builtin
			return r.drawOutline(fallback, 0, x, y, unit*float64(face.Upem())/float64(fallback.Upem()), ink)
		}
	}
	if svg, ok := face.GlyphDataSVG(id); ok && r.svg(svg, id, x, y, float64(face.Upem())*unit, ink) {
		return nil
	}
	return r.drawOutline(face, id, x, y, unit, ink)
}

// Rasterize in a glyph-local grid. Only the emitted spans are clipped to
// the requested region, so scrolling cannot change curve subdivision.
func (r *glyphRaster) drawOutline(face *font.Face, id font.GID, x, y, unit float64, ink color.Color) error {
	ext, ok := face.GlyphExtents(id)
	if !ok {
		return errors.New("gotext: missing glyph bounds")
	}
	if ext.Width == 0 || ext.Height == 0 {
		return nil
	}
	left := math.Floor(x+float64(ext.XBearing)*unit) - 1
	top := math.Floor(y-float64(ext.YBearing)*unit) - 1
	right := math.Ceil(x+float64(ext.XBearing+ext.Width)*unit) + 1
	bottom := math.Ceil(y-float64(ext.YBearing+ext.Height)*unit) + 1
	region := r.dst.Rect
	if left >= float64(region.Max.X) || top >= float64(region.Max.Y) || right <= float64(region.Min.X) || bottom <= float64(region.Min.Y) {
		return nil
	}
	// Bound the scanner's row table and its fixed-point edge arithmetic.
	if !(right-left > 0 && right-left <= 32768 && bottom-top > 0 && bottom-top <= 32768) {
		return errors.New("gotext: glyph outside raster limits")
	}
	box := image.Rect(int(left), int(top), int(right), int(bottom))
	key := maskKey{face: face, id: id, unit: unit, x: x - left, y: y - top}
	r.source.C = ink
	if alpha := r.masks.get(key); alpha != nil {
		draw.DrawMask(r.dst, box, &r.source, image.Point{}, alpha, image.Point{}, draw.Over)
		return nil
	}
	o, ok := face.GlyphDataOutline(id)
	if !ok {
		return errors.New("gotext: glyph has no outline")
	}
	if r.scanner == nil {
		r.scanner = scanFT.NewScannerFT(0, 0, scanFT.NewRGBAPainter(&r.scratch))
		r.fill = rasterx.NewFiller(0, 0, r.scanner)
	}
	w, h := box.Dx(), box.Dy()
	if w*h > maxGlyphBytes {
		r.scanner.Pntr.Image = r.dst
		r.scanner.Dx, r.scanner.Dy = box.Min.X, box.Min.Y
		r.fill.SetBounds(w, h)
		r.fill.SetColor(ink)
		r.outline(o, key)
		return nil
	}
	// scanFT emits RGBA spans. Render white into reusable storage and
	// retain just the glyph's coverage channel, never the foreground.
	n := 4 * w * h
	if cap(r.scratch.Pix) < n {
		r.scratch.Pix = make([]byte, n)
	} else {
		r.scratch.Pix = r.scratch.Pix[:n]
		clear(r.scratch.Pix)
	}
	r.scratch.Rect = image.Rect(0, 0, w, h)
	r.scratch.Stride = 4 * w
	r.scanner.Pntr.Image = &r.scratch
	r.scanner.Dx, r.scanner.Dy = 0, 0
	r.fill.SetBounds(w, h)
	r.fill.SetColor(color.White)
	r.outline(o, key)
	alpha := image.NewAlpha(r.scratch.Rect)
	for i := range alpha.Pix {
		alpha.Pix[i] = r.scratch.Pix[4*i+3]
	}
	r.masks.add(key, alpha)
	draw.DrawMask(r.dst, box, &r.source, image.Point{}, alpha, image.Point{}, draw.Over)
	return nil
}

func (r *glyphRaster) outline(o font.GlyphOutline, key maskKey) {
	fill := r.fill
	point := func(p ot.SegmentPoint) fixed.Point26_6 {
		return fixed.Point26_6{X: fixed.Int26_6(math.Round((key.x + float64(p.X)*key.unit) * 64)), Y: fixed.Int26_6(math.Round((key.y - float64(p.Y)*key.unit) * 64))}
	}
	for _, s := range o.Segments {
		a := s.Args
		switch s.Op {
		case ot.SegmentOpMoveTo:
			fill.Start(point(a[0]))
		case ot.SegmentOpLineTo:
			fill.Line(point(a[0]))
		case ot.SegmentOpQuadTo:
			fill.QuadBezier(point(a[0]), point(a[1]))
		case ot.SegmentOpCubeTo:
			fill.CubeBezier(point(a[0]), point(a[1]), point(a[2]))
		}
	}
	fill.Stop(true)
	fill.Draw()
}

// Apply the text opacity once to the complete color glyph. Its intrinsic
// RGB and alpha are independent of the current text style.
func (r *glyphRaster) composite(rect image.Rectangle, src image.Image, ink color.Color) {
	_, _, _, a := ink.RGBA()
	if a == 0xffff {
		draw.Draw(r.dst, rect, src, src.Bounds().Min, draw.Over)
	} else if a != 0 {
		mask := image.NewUniform(color.Alpha16{A: uint16(a)})
		draw.DrawMask(r.dst, rect, src, src.Bounds().Min, mask, image.Point{}, draw.Over)
	}
}

func (r *glyphRaster) bitmap(face *font.Face, id font.GID, x, y, unit float64, ink color.Color) bool {
	size := uint16(min(65535, max(1, math.Round(float64(face.Upem())*unit))))
	if px, py := face.Ppem(); px != size || py != size {
		face.SetPpem(size, size)
	}
	e, ok := face.GlyphExtents(id)
	if !ok || e.Width <= 0 || e.Height >= 0 {
		return false
	}
	left, top := x+float64(e.XBearing)*unit, y-float64(e.YBearing)*unit
	w, h := float64(e.Width)*unit, -float64(e.Height)*unit
	if !(w > 0 && h > 0 && w <= 4096 && h <= 4096) {
		return false
	}
	rect := image.Rect(int(math.Floor(left)), int(math.Floor(top)), int(math.Ceil(left+w)), int(math.Ceil(top+h)))
	if !rect.Overlaps(r.dst.Rect) {
		return true
	}
	key := maskKey{face: face, id: id, unit: unit, x: left - float64(rect.Min.X), y: top - float64(rect.Min.Y), bitmap: true}
	if src := r.masks.get(key); src != nil {
		r.composite(rect, src, ink)
		return true
	}
	data, ok := face.GlyphDataBitmap(id)
	if !ok || data.Format != font.PNG {
		return false
	}
	conf, err := png.DecodeConfig(bytes.NewReader(data.Data))
	if err != nil || conf.Width != data.Width || conf.Height != data.Height || conf.Width > 4096 || conf.Height > 4096 {
		return false
	}
	src, err := png.Decode(bytes.NewReader(data.Data))
	if err != nil {
		return false
	}
	dst := image.NewRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
	m := f64.Aff3{w / float64(conf.Width), 0, key.x, 0, h / float64(conf.Height), key.y}
	xdraw.BiLinear.Transform(dst, m, src, src.Bounds(), draw.Src, nil)
	r.masks.add(key, dst)
	r.composite(rect, dst, ink)
	return true
}

// COLR v0 layers refer to ordinary outlines; palette 0xffff requests the
// current foreground. Validate the whole stack before painting any layer.
func (r *glyphRaster) layers(face *font.Face, layers []tables.Layer, x, y, unit float64, ink color.Color) (bool, error) {
	if len(face.CPAL) == 0 {
		return false, nil
	}
	palette := face.CPAL[0]
	var rect image.Rectangle
	for _, layer := range layers {
		if layer.PaletteIndex != 0xffff && int(layer.PaletteIndex) >= len(palette) {
			return false, nil
		}
		e, ok := face.GlyphExtents(font.GID(layer.GlyphID))
		if !ok {
			return false, nil
		}
		rect = rect.Union(image.Rect(int(math.Floor(x+float64(e.XBearing)*unit))-1, int(math.Floor(y-float64(e.YBearing)*unit))-1,
			int(math.Ceil(x+float64(e.XBearing+e.Width)*unit))+1, int(math.Ceil(y-float64(e.YBearing+e.Height)*unit))+1))
	}
	rect = rect.Intersect(r.dst.Rect)
	if rect.Empty() {
		return true, nil
	}
	fg := color.NRGBAModel.Convert(ink).(color.NRGBA)
	fg.A = 255
	group := &glyphRaster{masks: r.masks, dst: image.NewRGBA(rect)}
	for _, layer := range layers {
		c := fg
		if layer.PaletteIndex != 0xffff {
			p := palette[layer.PaletteIndex]
			c = color.NRGBA{R: p.Red, G: p.Green, B: p.Blue, A: p.Alpha}
		}
		if err := group.drawOutline(face, font.GID(layer.GlyphID), x, y, unit, c); err != nil {
			return false, err
		}
	}
	r.composite(rect, group.dst, ink)
	return true, nil
}

// OpenType SVG documents may describe multiple glyphs. Keep shared
// definitions, but instantiate only the requested element via a local use.
// https://learn.microsoft.com/en-us/typography/opentype/spec/svg
func svgDocument(g font.GlyphSVG, id font.GID, fg color.NRGBA) *oksvg.SvgIcon {
	if len(g.Source) > 4<<20 {
		return nil
	}
	target := "glyph" + strconv.FormatUint(uint64(id), 10)
	d := xml.NewDecoder(bytes.NewReader(g.Source))
	for {
		tok, err := d.Token()
		if err != nil {
			return nil
		}
		root, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if root.Name.Local != "svg" {
			return nil
		}
		rootGlyph, viewBox := false, false
		for _, a := range root.Attr {
			if a.Name.Space != "" {
				continue
			}
			switch a.Name.Local {
			case "id":
				rootGlyph = a.Value == target
			case "viewBox":
				viewBox = true
			case "preserveAspectRatio":
				if a.Value != "xMidYMid" && a.Value != "xMidYMid meet" {
					return nil
				}
			}
		}
		start := d.InputOffset()
		if d.Skip() != nil {
			return nil
		}
		end := bytes.LastIndex(g.Source[:d.InputOffset()], []byte("</"))
		if end < int(start) {
			return nil
		}
		var doc bytes.Buffer
		doc.Write(g.Source[:start-1])
		if !viewBox {
			v := g.ViewBox
			fmt.Fprintf(&doc, ` viewBox="%g %g %g %g"`, v.MinX, v.MinY, v.Width, v.Height)
		}
		doc.WriteByte('>')
		if !rootGlyph {
			doc.WriteString("<defs>")
		}
		doc.Write(g.Source[start:end])
		if !rootGlyph {
			fmt.Fprintf(&doc, `</defs><use href="#%s"/>`, target)
		}
		doc.Write(g.Source[end:])
		current := fmt.Sprintf("#%02x%02x%02x", fg.R, fg.G, fg.B)
		icon, err := oksvg.ReadReplacingCurrentColor(&doc, current, oksvg.StrictErrorMode)
		if err != nil || len(icon.SVGPaths) == 0 {
			return nil
		}
		return icon
	}
}

// Measure the actual transformed fill and stroke edges, including ink
// outside the em square. Clear between paths keeps the accumulated bounds.
type svgBounds struct {
	rect image.Rectangle
}

func (b *svgBounds) Start(p fixed.Point26_6) { b.Line(p) }
func (b *svgBounds) Line(p fixed.Point26_6) {
	x, y := p.X.Floor(), p.Y.Floor()
	b.rect = b.rect.Union(image.Rect(x, y, x+1, y+1))
}
func (b *svgBounds) GetPathExtent() fixed.Rectangle26_6 {
	return fixed.R(b.rect.Min.X, b.rect.Min.Y, b.rect.Max.X, b.rect.Max.Y)
}
func (*svgBounds) SetBounds(int, int)      {}
func (*svgBounds) SetClip(image.Rectangle) {}
func (*svgBounds) SetColor(any)            {}
func (*svgBounds) SetWinding(bool)         {}
func (*svgBounds) Draw()                   {}
func (*svgBounds) Clear()                  {}

// SVG Y increases downwards from the baseline. Its initial viewport is
// one em square, but it is not a clip: ascenders often have negative Y.
func (r *glyphRaster) svg(g font.GlyphSVG, id font.GID, x, y, em float64, ink color.Color) bool {
	icon := svgDocument(g, id, color.NRGBAModel.Convert(ink).(color.NRGBA))
	if icon == nil {
		return false
	}
	v := icon.ViewBox
	if !(v.W > 0 && v.H > 0 && em > 0 && em <= 4096) {
		return false
	}
	scale := em / max(v.W, v.H)
	origin := image.Pt(int(math.Floor(x)), int(math.Floor(y)))
	dx := x - float64(origin.X) + (em-v.W*scale)/2
	dy := y - float64(origin.Y) + (em-v.H*scale)/2
	icon.Transform = rasterx.Identity.Translate(dx, dy).Scale(scale, scale).Translate(-v.X, -v.Y)
	var bounds svgBounds
	icon.Draw(rasterx.NewDasher(0, 0, &bounds), 1)
	box := bounds.rect.Inset(-1)
	w, h := box.Dx(), box.Dy()
	if bounds.rect.Empty() || w > 4096 || h > 4096 {
		return false
	}
	area := box.Add(origin)
	if !area.Overlaps(r.dst.Rect) {
		return true
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	icon.Transform = rasterx.Identity.Translate(-float64(box.Min.X), -float64(box.Min.Y)).Mult(icon.Transform)
	scanner := scanFT.NewScannerFT(w, h, scanFT.NewRGBAPainter(dst))
	icon.Draw(rasterx.NewDasher(w, h, scanner), 1)
	r.composite(area, dst, ink)
	return true
}

// Limit pixel storage and metadata separately. Large glyphs are drawn
// directly, so a zoomed label cannot displace the entire UI working set.
const (
	maxMaskBytes  = 2 << 20
	maxMasks      = 4096
	maxGlyphBytes = 64 << 10
)

// Cache outline coverage and untinted bitmap pixels separately.
// x and y are relative to the integer glyph box, preserving the exact phase.
type maskKey struct {
	face       *font.Face
	id         font.GID
	unit, x, y float64
	bitmap     bool
}

type maskEntry struct {
	key    maskKey
	pixels image.Image
	size   int
}

// Owned by one thread-affine context. Entries never reference a layout,
// its color, the requested clip or a caller-owned pixel buffer.
type maskCache struct {
	entries map[maskKey]*list.Element
	recent  list.List
	bytes   int
}

func (c *maskCache) get(key maskKey) image.Image {
	e := c.entries[key]
	if e == nil {
		return nil
	}
	c.recent.MoveToFront(e)
	return e.Value.(maskEntry).pixels
}

func (c *maskCache) add(key maskKey, pixels image.Image) {
	size := pixels.Bounds().Dx() * pixels.Bounds().Dy()
	if key.bitmap {
		size *= 4
	}
	if size > maxGlyphBytes {
		return
	}
	if c.entries == nil {
		c.entries = make(map[maskKey]*list.Element)
	}
	for len(c.entries) >= maxMasks || c.bytes+size > maxMaskBytes {
		last := c.recent.Back()
		entry := c.recent.Remove(last).(maskEntry)
		c.bytes -= entry.size
		delete(c.entries, entry.key)
	}
	c.entries[key] = c.recent.PushFront(maskEntry{key, pixels, size})
	c.bytes += size
}
