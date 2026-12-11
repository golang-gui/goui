// Package pixelsnap aligns axis-aligned UI primitives to the device pixel grid.
// It leaves arbitrary paths and transforms that distort stroke geometry untouched.
package pixelsnap

import (
	"image"
	"math"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/common"
	"github.com/golang-gui/goui/platform/graphics"
)

// Enabled resolves a local request against the Painter's captured policy.
func Enabled(policy common.PixelSnapMode, mode graphics.PixelSnapMode) bool {
	switch policy {
	case common.PixelSnapNone:
		return false
	case common.PixelSnapCustom:
		return mode == graphics.PixelSnapPrefer
	default:
		return mode != graphics.PixelSnapNone
	}
}

// QueryRect is independent of local mode, except for captured policy none.
func QueryRect(policy common.PixelSnapMode, rect geometry.Rectangle, t geometry.Transform, scale float32) geometry.Rectangle {
	if policy == common.PixelSnapNone {
		return rect
	}
	return Rect(rect, t, scale)
}

// TextOrigin aligns the complete layout once, using the explicit point query's
// grid and transform eligibility. Glyph positions and rasterization are unchanged.
func TextOrigin(policy common.PixelSnapMode, mode graphics.PixelSnapMode, origin geometry.Point, t geometry.Transform, scale float32) geometry.Point {
	if !Enabled(policy, mode) {
		return origin
	}
	return Rect(geometry.Rectangle{Pos: origin}, t, scale).Pos
}

// ImageForMode resolves the local policy and aligns only the image origin.
// Auto requires a one-to-one translation; Prefer accepts supported uniform scales.
func ImageForMode(policy common.PixelSnapMode, mode graphics.PixelSnapMode, rect geometry.Rectangle, width, height int, t geometry.Transform, scale float32) geometry.Rectangle {
	if !Enabled(policy, mode) {
		return rect
	}
	if mode == graphics.PixelSnapPrefer {
		rect.Pos = Rect(geometry.Rectangle{Pos: rect.Pos}, t, scale).Pos
		return rect
	}
	return Image(rect, width, height, t, scale)
}

// Clip returns the conservative device-pixel envelope of a window-local DIP
// rectangle. It is independent of the drawing transform. Callers distinguish
// an active empty clip from the all-zero rectangle used to reset clipping.
// Round the final logical intersection only, never its ancestors separately.
func Clip(rect geometry.Rectangle, scale float32) image.Rectangle {
	if rect.Width <= 0 || rect.Height <= 0 || scale <= 0 {
		return image.Rectangle{}
	}
	for _, v := range []float32{rect.X, rect.Y, rect.Width, rect.Height, scale} {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return image.Rectangle{}
		}
	}
	// Keep the same float32 edge arithmetic as the public geometry model.
	// Saturation avoids integer overflow for unbounded but finite coordinates.
	edge := func(v float32, upper bool) int {
		x := min(float64(math.MaxInt32), max(-float64(math.MaxInt32), float64(v)))
		if upper {
			return int(math.Ceil(x))
		}
		return int(math.Floor(x))
	}
	left, top := edge(rect.X*scale, false), edge(rect.Y*scale, false)
	right, bottom := edge((rect.X+rect.Width)*scale, true), edge((rect.Y+rect.Height)*scale, true)
	// Positive subpixel extents can collapse during float32 addition, but
	// still intersect the pixel beginning at an exactly integral lower edge.
	if right == left && left < math.MaxInt32 {
		right++
	}
	if bottom == top && top < math.MaxInt32 {
		bottom++
	}
	return image.Rectangle{Min: image.Pt(left, top), Max: image.Pt(right, bottom)}
}

// RasterScale returns the device resolution needed for content drawn under t.
func RasterScale(deviceScale float32, t geometry.Transform) float32 {
	scale := float64(deviceScale) * float64(t.MaxScale())
	if scale <= 0 || scale > math.MaxFloat32 || math.IsNaN(scale) {
		return 0
	}
	return float32(scale)
}

// grid accepts transforms that preserve the pixel axes and scale stroke widths
// equally in both directions. Native backends handle other transforms as-is.
func grid(t geometry.Transform, scale float32) (x, y pixelAxis) {
	if t.A11 <= 0 || t.A11 != t.A22 || t.A12 != 0 || t.A21 != 0 ||
		scale <= 0 || !finiteFloat32(scale) || !finiteFloat32(t.A11) ||
		!finiteFloat32(t.TX) || !finiteFloat32(t.TY) {
		return x, y
	}
	return pixelAxis{t.A11, t.TX, scale}, pixelAxis{t.A22, t.TY, scale}
}

func finiteFloat32(x float32) bool {
	return x >= -math.MaxFloat32 && x <= math.MaxFloat32
}

type pixelAxis struct {
	stretch, offset, scale float32
}

func (a pixelAxis) deviceEdge(x float32) float64 {
	return math.Floor(float64((x*a.stretch+a.offset)*a.scale) + .5)
}

func (a pixelAxis) localEdge(pixel float64) float32 {
	return float32((pixel/float64(a.scale) - float64(a.offset)) / float64(a.stretch))
}

func (a pixelAxis) edge(x float32) float32 {
	snapped := a.localEdge(a.deviceEdge(x))
	if !finiteFloat32(snapped) {
		return x
	}
	return snapped
}

func (a pixelAxis) extent(min, size float32) (float32, float32) {
	first, last := a.deviceEdge(min), a.deviceEdge(min+size)
	start := a.localEdge(first)
	extent := a.localEdge(last) - start
	// Keep the original axis if its snapped edges cannot be represented by
	// the public float32 origin-and-size pair. A repeated query stays stable.
	if !finiteFloat32(start) || !finiteFloat32(extent) ||
		a.deviceEdge(start) != first || a.deviceEdge(start+extent) != last {
		return min, size
	}
	return start, extent
}

func Rect(rect geometry.Rectangle, t geometry.Transform, scale float32) geometry.Rectangle {
	x, y := grid(t, scale)
	if x.scale == 0 {
		return rect
	}
	rect.X, rect.Width = x.extent(rect.X, rect.Width)
	rect.Y, rect.Height = y.extent(rect.Y, rect.Height)
	return rect
}

// Image aligns only one-to-one bitmaps under a pure translation. Device scale
// is independent of the user transform. Extents and sampling remain unchanged.
func Image(rect geometry.Rectangle, width, height int, t geometry.Transform, scale float32) geometry.Rectangle {
	if t.A11 != 1 || t.A22 != 1 || t.A12 != 0 || t.A21 != 0 ||
		width <= 0 || height <= 0 ||
		rect.Width*scale != float32(width) || rect.Height*scale != float32(height) {
		return rect
	}
	// Share the explicit point query's rounding and representability guards.
	rect.Pos = Rect(geometry.Rectangle{Pos: rect.Pos}, t, scale).Pos
	return rect
}

func StrokeRect(rect geometry.Rectangle, width float32, t geometry.Transform, scale float32) geometry.Rectangle {
	x, y := grid(t, scale)
	if x.scale == 0 || width <= 0 || !finiteFloat32(width) {
		return rect
	}
	// Centered strokes share their outer silhouette with fills. Retaining the
	// requested width gives integer widths two sharp edges and fractional
	// widths the same partial inner coverage at every position.
	outer := rect.Inset(-width / 2)
	outer.X, outer.Width = x.extent(outer.X, outer.Width)
	outer.Y, outer.Height = y.extent(outer.Y, outer.Height)
	if outer.Width < width || outer.Height < width {
		return rect
	}
	return outer.Inset(width / 2)
}

func Line(p0, p1 geometry.Point, width float32, t geometry.Transform, scale float32) (geometry.Point, geometry.Point) {
	if p0 == p1 || p0.X != p1.X && p0.Y != p1.Y || width <= 0 || !finiteFloat32(width) {
		return p0, p1
	}
	x, y := grid(t, scale)
	if x.scale == 0 {
		return p0, p1
	}
	half := width / 2
	if p0.X == p1.X {
		p0.X = x.edge(p0.X-half) + half
		p1.X = p0.X
	} else {
		p0.Y = y.edge(p0.Y-half) + half
		p1.Y = p0.Y
	}
	return p0, p1
}
