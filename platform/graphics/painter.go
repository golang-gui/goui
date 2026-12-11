package graphics

import (
	"image"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/typography"
)

// PresentationInvalidator is implemented by painters that retain an external
// compositor presentation. InvalidatePresentation detaches the previous frame
// until a newly completed frame can be presented, retaining drawing resources.
// It must run outside a frame on the painter's owning thread. Other backends
// clear their drawable through its normal paint context before reuse.
type PresentationInvalidator interface {
	InvalidatePresentation() error
}

// PixelSnapMode selects a local geometry alignment policy. A captured none policy
// suppresses every mode. Antialiasing, filtering and font hinting are independent.
type PixelSnapMode uint8

const (
	// PixelSnapAuto uses the primitive's default under captured auto and preserves
	// geometry under captured custom or none.
	PixelSnapAuto PixelSnapMode = iota
	// PixelSnapNone disables automatic snapping. SnapRect remains available
	// unless the captured policy is none.
	PixelSnapNone
	// PixelSnapPrefer requests supported alignment under captured auto and custom,
	// including scaled image origins. Captured none still preserves geometry.
	PixelSnapPrefer
)

// Painter is thread-affine and not safe for concurrent use.
type Painter interface {
	Name() string
	// Destroy releases the painter and all of its images. It must not be
	// called between Begin and End.
	Destroy()
	// NewImage snapshots src and creates a painter-native image resource. The
	// returned image is bound to this Painter and must be destroyed when it is
	// no longer needed. It may be created inside or outside an active frame.
	// Destroy immediately invalidates it, deferring native release until End
	// when called during a frame. All calls obey Painter's thread affinity.
	NewImage(src image.Image) (Image, error)
	// RenderImage calls draw synchronously on this Painter with a transparent
	// offscreen target. width/height are physical pixels; drawing uses DIP at
	// scale pixels per DIP. It returns an independent premultiplied RGBA image.
	// It must be called outside Begin/End. draw must not call Begin, End,
	// Destroy or RenderImage; existing images remain usable, and images created
	// by draw retain their ordinary Painter ownership. No surface is presented.
	// Target state is restored even if draw panics (the panic propagates).
	// Dimensions must be positive, at most 16384 each and 64 million pixels
	// total; scale must be finite and positive. Native limits may be smaller.
	RenderImage(width, height int, scale float32, draw func()) (image.Image, error)
	// Begin starts a frame with a surface size in physical pixels. scale is the
	// number of physical pixels per DIP; subsequent drawing coordinates are DIP.
	// Each frame starts in PixelSnapAuto, which follows the captured policy.
	Begin(width, height, scale float32)
	End()
	// SetClipRect replaces clipping in window-local DIP, independently of the
	// current drawing transform. The final logical intersection retains every
	// intersecting physical pixel (floor minima, ceil maxima), without clip AA.
	// Boundary pixels may be shared by adjacent logical clips; this is not a
	// subpixel mask. Exactly Rectangle{} resets clipping; other empty rectangles
	// disable drawing until a nonempty clip or reset is installed. ClearPath
	// and drawing primitives respect clipping.
	SetClipRect(rect Rectangle)
	SetTransform(transform geometry.Transform)
	// SetPixelSnap selects automatic device-grid alignment for rectangular
	// primitives, axis-aligned lines, bitmap draws and text layout origins.
	// Auto follows the captured policy, None preserves geometry, and Prefer
	// requests supported alignment.
	// GOUI_PIXEL_SNAP is captured when this Painter is created. Later environment
	// changes affect only new Painters. auto enables primitive defaults, custom
	// requires Prefer for automatic primitive alignment, and none suppresses
	// every local request. SnapRect is independent of this local mode and still
	// aligns under captured auto or custom; captured none returns its input.
	// Clip rounding, antialiasing, image filtering and font hinting are independent.
	SetPixelSnap(mode PixelSnapMode)
	// SnapRect returns the rectangle in local DIP using the same device-grid
	// boundaries as automatic FillRect and FillRoundRect alignment. It is
	// idempotent and independent of SetPixelSnap. Translation and positive
	// uniform scale are supported, including the frame's device scale.
	// Rectangle{Pos: point} aligns a point and retains zero width and height.
	// Captured none and unsupported transforms return the original rectangle.
	SnapRect(rect Rectangle) Rectangle
	// PixelScale returns physical pixels per DIP for raster content. It
	// includes the maximum stretch of the current transform and device scale.
	// A zero result means the effective scale is zero or non-finite.
	PixelScale() float32
	Clear(color Color)
	// ClearPath erases the filled path to transparent black under the current
	// transform and clip. Antialias coverage attenuates all premultiplied RGBA
	// channels equally. Filling uses the nonzero winding rule; an open contour
	// is implicitly closed. Drawing state is unchanged. Transparent presentation
	// requires an alpha-enabled surface.
	ClearPath(path Path)
	DrawBoxShadow(rect Rectangle, radius geometry.CornerRadius, shadow BoxShadow)
	FillRect(rect Rectangle, brush Brush)
	FillRoundRect(rect Rectangle, radius float32, brush Brush)
	FillEllipse(center Point, xRadius, yRadius float32, brush Brush)
	FillPath(path Path, brush Brush)
	DrawLine(p0, p1 Point, strokeWidth float32, brush Brush)
	DrawRect(rect Rectangle, strokeWidth float32, brush Brush)
	DrawRoundRect(rect Rectangle, radius, strokeWidth float32, brush Brush)
	DrawEllipse(center Point, xRadius, yRadius, strokeWidth float32, brush Brush)
	DrawPath(path Path, strokeWidth float32, brush Brush)
	// DrawTextLayout places the complete layout using the current PixelSnap mode.
	// Supported transforms share SnapRect's point alignment. Internal glyph
	// positions, layout metrics, font hinting and antialiasing are unchanged.
	DrawTextLayout(origin Point, layout typography.TextLayout)
	// DrawImage draws img into rect using premultiplied linear sampling. Auto
	// aligns only a pure translation with destination physical extents equal to
	// the source pixel dimensions; Prefer also aligns the origin for supported
	// positive uniform transforms. Alignment is the same as
	// SnapRect(Rectangle{Pos: rect.Pos}).Pos. Device scale does not count as a
	// user transform. Size, aspect ratio, transform, clip and linear sampling
	// are preserved; animation state does not affect alignment.
	DrawImage(rect Rectangle, img Image)
}
