package typography

import (
	"image"
	"image/color"

	"github.com/golang-gui/goui/core/signal"
)

// TextLayout represents immutable UTF-8 text shaped and arranged within a
// mutable layout box. Layout dimensions and all metric coordinates are in
// logical units.
//
// A TextLayout is thread-affine and is not safe for concurrent use. The caller
// must destroy it before the Context that created it. Except for repeated calls
// to Destroy, no method may be called after destruction.
type TextLayout interface {
	// Destroy releases the layout's native resources. It is idempotent.
	Destroy()

	// Text returns the original text supplied at layout creation.
	Text() string

	// Format returns the base format supplied at creation with the current
	// paragraph alignment and wrapping mode. It does not include range formatting
	// applied through SetTextFont, SetTextColor, SetUnderline, or SetStrikethrough.
	Format() TextFormat

	// Size returns the maximum layout width and height in logical units. These
	// constraints are distinct from the occupied size returned by MeasureSize.
	Size() (maxWidth, maxHeight float32)

	// SetSize changes the maximum layout width and height in logical units.
	SetSize(maxWidth, maxHeight float32)

	// SetTextAlignment changes the paragraph alignment within the layout width.
	SetTextAlignment(align TextAlignment)

	// SetWrapMode changes automatic line wrapping within the layout width.
	SetWrapMode(wrap WrapMode)

	// SetTabWidth changes the repeating tab interval. Zero restores the native
	// default. Negative or non-finite values panic.
	SetTabWidth(width float32)

	// SetTextFont replaces the complete font request for a non-empty range of
	// Text; zero fields use FontInfo defaults, not the previous range values.
	// start and length must describe valid UTF-8 rune boundaries. Invalid ranges
	// or font requests panic; invalid base requests fail NewTextLayout.
	SetTextFont(start, length int, font FontInfo)

	// SetTextColor applies c to a non-empty range of Text. start and length are
	// UTF-8 byte offsets and must describe valid rune boundaries.
	SetTextColor(start, length int, c color.Color)

	// SetUnderline enables or disables underlining for a non-empty range of Text.
	// start and length are UTF-8 byte offsets and must describe valid rune
	// boundaries.
	SetUnderline(start, length int, underline bool)

	// SetStrikethrough enables or disables strikethrough for a non-empty range of
	// Text. start and length are UTF-8 byte offsets and must describe valid rune
	// boundaries.
	SetStrikethrough(start, length int, strike bool)

	// SetPlaceholder assigns layout-local metrics to the U+FFFC replacement
	// character at UTF-8 byte offset start. It does not insert or replace text.
	// It copies metrics; nil clears the setting and restores the character's
	// native layout. The placeholder forms an indivisible cluster and reserves
	// space without painting content. Invalid positions or metrics panic.
	SetPlaceholder(start int, metrics *PlaceholderMetrics)

	// MeasureSize returns the occupied width and height under the current layout
	// constraints and formatting, in logical units.
	MeasureSize() (width, height float32)

	// MeasureMetrics returns line and interaction-cluster metrics for the current
	// layout. Coordinates are relative to the layout origin and use logical
	// units; Start and Length values are UTF-8 byte offsets into Text.
	MeasureMetrics() (lines []TextLine, clusters []TextCluster)

	// Rasterize renders region of the existing layout at scale physical pixels
	// per logical unit. scale must be finite and positive. region is an integer
	// rectangle in the layout's raster pixel plane: layout position (0,0) maps
	// to raster position (0,0), independently of the region. Negative coordinates
	// are allowed. This operation does not change shaping or layout constraints.
	//
	// The result has exactly region.Dx() by region.Dy() pixels. Its local pixel
	// (0,0) corresponds to region.Min; uncovered pixels are transparent. Backends
	// do not crop, pad, or rebase the requested region. Empty regions return an
	// empty bitmap and nil error. Invalid scales, oversized regions, and native
	// rendering failures return errors. Even an empty layout produces the full
	// transparent bitmap for a non-empty region.
	//
	// Dimensions and stride are in physical pixels; pixels are premultiplied RGBA.
	//
	// When buf has sufficient capacity its storage may be reused, in which case
	// bitmap.Pixels aliases buf. Neither the layout nor its Context retains the
	// returned pixel slice.
	Rasterize(scale float32, region image.Rectangle, buf []byte) (bitmap TextBitmap, err error)

	// ConnectChanged registers a listener for layout changes that affect
	// measurement or rendering. Notifications are synchronous, run on the
	// layout's thread, and occur before the mutating method returns. A no-op
	// update does not need to emit a notification.
	//
	// The caller owns the returned handle and should disconnect it when the
	// listener is no longer valid.
	ConnectChanged(func()) signal.Handle

	// ConnectDestroy registers a listener notified synchronously during the first
	// call to Destroy, before native layout resources are released. The callback
	// is intended for releasing data associated with the layout and should not
	// call back into it.
	//
	// The caller owns the returned handle and should disconnect it if the listener
	// becomes invalid before the layout is destroyed.
	ConnectDestroy(func()) signal.Handle
}

// PlaceholderMetrics describes a non-painted inline placeholder, in logical
// units (not typographic points). Width is finite and nonnegative, Height is
// finite and positive, and Baseline is the top-to-baseline distance in [0,Height].
type PlaceholderMetrics struct {
	Width    float32
	Height   float32
	Baseline float32
}

// TextLine describes one laid-out line in layout-local logical coordinates.
type TextLine struct {
	// Start is the UTF-8 byte offset of the line in TextLayout.Text.
	Start int
	// Length is the line's length in UTF-8 bytes.
	Length int
	// X is the horizontal coordinate of the line bounds' top-left corner.
	X float32
	// Y is the vertical coordinate of the line bounds' top-left corner.
	Y float32
	// Width is the width of the line bounds.
	Width float32
	// Height is the height of the line bounds.
	Height float32
	// Baseline is the vertical baseline coordinate relative to the layout origin.
	Baseline float32
	// Clusters contains the interaction units belonging to this line.
	Clusters []TextCluster
}

// TextCluster describes a layout-local unit for default caret movement, hit
// testing and selection. Its interior is not an independent caret stop. It
// covers a contiguous UTF-8 range and may contain several code points or glyphs.
// Boundaries follow Unicode grapheme behavior and native layout capabilities;
// they need not match glyphs or a shaping engine's clusters across backends.
// Zero-width units still retain their text ranges. Coordinates are logical
// layout-local units, and Width is a logical interaction extent, not ink width.
type TextCluster struct {
	// Start is the UTF-8 byte offset of the cluster in TextLayout.Text.
	Start int
	// Length is the cluster's length in UTF-8 bytes.
	Length int
	// X is the horizontal coordinate of the cluster bounds' top-left corner.
	X float32
	// Y is the vertical coordinate of the cluster bounds' top-left corner.
	Y float32
	// Width is the width of the cluster bounds.
	Width float32
	// Height is the height of the cluster bounds.
	Height float32
	// LineIndex identifies the containing entry in MeasureMetrics' lines result.
	LineIndex int
	// Direction is the cluster's resolved text direction.
	Direction TextDirection
}

// TextDirection is the resolved writing direction of an interaction cluster.
type TextDirection int

const (
	// TextLeftToRight indicates left-to-right text.
	TextLeftToRight TextDirection = iota
	// TextRightToLeft indicates right-to-left text.
	TextRightToLeft
)

// TextAlignment positions lines in the layout box. Its start and end edges
// follow the layout direction (currently left to right), independently of
// the text direction within each paragraph.
type TextAlignment int

const (
	// TextAlignBegin aligns text to the start edge of the layout box.
	TextAlignBegin TextAlignment = iota
	// TextAlignEnd aligns text to the end edge of the layout box.
	TextAlignEnd
	// TextAlignCenter centers text within the layout width.
	TextAlignCenter
	// TextAlignFill expands eligible lines to both edges and otherwise uses Begin.
	TextAlignFill
)
