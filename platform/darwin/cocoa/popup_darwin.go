package cocoa

import (
	"image"
	"math"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/common"
	"github.com/golang-gui/goui/platform/events"

	. "github.com/golang-gui/goui/platform/darwin/frameworks/appkit"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/core_graphics"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/foundation"
)

// popupWindowLevel floats the popup above ordinary windows
// (NSPopUpMenuWindowLevel), so it is not clipped by its owner.
const popupWindowLevel NSInteger = 101

// Popup is a borderless NSWindow positioned relative to its owner's content
// area. It reuses the Window machinery (event routing, draw) and only adds
// borderless creation plus owner-content-relative positioning.
type Popup struct {
	win   *Window
	owner common.Window
}

func newPopup(owner common.Window, size geometry.Size, onEvent events.EventHandler, options common.PopupOptions) (common.Popup, error) {
	var ownerWindow NSWindow
	ownerWindow.ID = ID(owner.NativeHandle())
	var scaleOverride float32
	if nativeOwner := windowMap[ownerWindow]; nativeOwner != nil {
		scaleOverride = nativeOwner.scaleOverride
	} else {
		scaleOverride = common.GetPreferScale()
	}
	// newNativeWindow converts the requested logical content size to points.
	win := newNativeWindow(onEvent, popupClass, NSWindowStyleMaskBorderless, NSMakeRect(0, 0, CGFloat(size.Width), CGFloat(size.Height)), options.Transparent, scaleOverride)
	AutoReleasePool(func() {
		win.window.SetLevel(popupWindowLevel) // float above ordinary windows
		win.window.SetCollectionBehavior(NSWindowCollectionBehaviorFullScreenAuxiliary | NSWindowCollectionBehaviorMoveToActiveSpace)
		// Popup decoration belongs to its content host; avoid a second OS shadow.
		win.window.SetHasShadow(false)
	})
	return &Popup{win: win, owner: owner}, nil
}

func (p *Popup) NativeHandle() uintptr      { return p.win.NativeHandle() }
func (p *Popup) Transparent() bool          { return p.win.Transparent() }
func (p *Popup) Destroy()                   { p.win.Destroy() }
func (p *Popup) Hide() error                { return p.win.Hide() }
func (p *Popup) RequestPaint() error        { return p.win.RequestPaint() }
func (p *Popup) Draw(img image.Image) error { return p.win.Draw(img) }

// Show orders the popup in front of its owner without activating the app, so the
// owner keeps key focus (click-menu behavior). Unlike Window.Show it does not
// make the popup key, so it cannot delegate to p.win.Show.
func (p *Popup) Show() error {
	if p.win.closed || !p.win.window.Valid() {
		return common.ErrUnavailable
	}
	AutoReleasePool(func() {
		window := p.win.window
		window.Retain()
		defer window.Release()
		window.OrderFront(0)
		if !p.win.closed {
			// AppKit lazily creates the window's backing hierarchy here. Merely
			// displaying the content view cannot initialize that hierarchy.
			window.Display()
		}
	})
	if p.win.closed || !p.win.window.Valid() {
		return common.ErrUnavailable
	}
	return nil
}

// SetPosition places the popup at an owner-content-local logical point. goui uses
// a top-left origin with y growing downward; macOS screen coordinates use a
// bottom-left origin with y growing upward, so y is flipped against the owner
// content's top edge. The owner's scale maps logical coordinates to points.
func (p *Popup) SetPosition(x, y float32) {
	if p.win.closed || !p.win.window.Valid() {
		return
	}
	AutoReleasePool(func() {
		var ownerWin NSWindow
		ownerWin.ID = ID(p.owner.NativeHandle())
		content := ownerWin.ContentRectForFrameRect(ownerWin.Frame())
		scale := CGFloat(1)
		if p.win.scaleOverride > 0 {
			scale = CGFloat(p.win.scaleOverride) / ownerWin.BackingScaleFactor()
		}
		topLeft := NSPoint{
			X: content.Origin.X + CGFloat(x)*scale,
			Y: content.Origin.Y + content.Size.Height - CGFloat(y)*scale,
		}
		p.win.window.SetFrameTopLeftPoint(topLeft)
	})
}

func (p *Popup) SetSize(width, height float32) {
	if p.win.closed || !p.win.window.Valid() {
		return
	}
	AutoReleasePool(func() {
		p.win.window.SetContentSize(p.win.popupContentSize(width, height))
	})
}

func (p *Popup) ClientSize() (logical, pixels geometry.Size, err error) {
	if p.win.closed || !p.win.window.Valid() || !p.win.view.Valid() {
		return logical, pixels, common.ErrUnavailable
	}
	var size events.SizeEvent
	AutoReleasePool(func() { size = p.win.makeSizeEvent(p.win.view) })
	return geometry.Size{Width: size.Width, Height: size.Height}, geometry.Size{Width: size.PixelWidth, Height: size.PixelHeight}, nil
}

func (p *Popup) Repaint() error {
	if p.win.closed || !p.win.window.Valid() {
		return common.ErrUnavailable
	}
	AutoReleasePool(func() {
		view := p.win.view
		view.Retain()
		defer view.Release()
		view.SetNeedsDisplay(true)
		// Enter AppKit's display traversal first: it may create a backing layer
		// on the first display without calling drawRect yet.
		view.DisplayRectIgnoringOpacity(view.Bounds())
		if p.win.closed || !p.win.window.Valid() {
			return
		}
		// AppKit may defer NSView display to a backing layer, even when the
		// view's wantsLayer is false. Display the actual backing synchronously;
		// its delegate installs the CGContext required by software painting.
		if layer := view.Layer(); layer.Valid() {
			layer.Retain()
			defer layer.Release()
			layer.SetNeedsDisplay()
			layer.DisplayIfNeeded()
		}
	})
	if p.win.closed || !p.win.window.Valid() {
		return common.ErrUnavailable
	}
	return nil
}

func (w *Window) popupContentSize(width, height float32) NSSize {
	return popupSizeInPoints(width, height, w.window.BackingScaleFactor(), CGFloat(w.scaleOverride))
}

// popupSizeInPoints rounds outward in backing pixels, not logical units or
// AppKit points. A fractional text height must fit after native pixel alignment.
// Without an override a logical unit is an AppKit point; with one it spans
// preferScale backing pixels. The actual SizeEvent remains authoritative.
func popupSizeInPoints(width, height float32, backingScale, preferScale CGFloat) NSSize {
	scale := backingScale
	if preferScale > 0 {
		scale = preferScale
	}
	return NSSize{
		Width:  CGFloat(math.Ceil(float64(max(1, width))*float64(scale))) / backingScale,
		Height: CGFloat(math.Ceil(float64(max(1, height))*float64(scale))) / backingScale,
	}
}

func (p *Popup) SurfaceState() common.SurfaceState {
	return common.SurfaceState{Ready: p.NativeHandle() != 0, Generation: 1}
}
