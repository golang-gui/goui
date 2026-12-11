package gui

import (
	"errors"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/graphics"
)

// popoverPresentation encapsulates the target and its resource ownership. The
// logical Root borrows its drawing context and owns content, input and dismissal.
type popoverPresentation interface {
	SetPosition(float32, float32)
	SetSize(float32, float32)
	ClientSize() (geometry.Size, geometry.Size, error)
	Show(activate func() error) error
	Hide() error
	RequestPaint() error
	drawingHost() *rootBase
	Destroy()
}

func requestedPresentation(p *popover) PopoverPresentation {
	if p.requestedPresentation != PopoverPresentationAuto {
		return p.requestedPresentation
	}
	if p.anchor != nil {
		if parent, ok := p.anchor.Root().(*popover); ok && parent.presentation != nil {
			return parent.presentationMode
		}
	}
	return PopoverPresentationNative
}

func presentationArea(p *popover, point geometry.Point) (geometry.Rectangle, error) {
	if p.presentationMode == PopoverPresentationOverlay {
		return overlayArea(p)
	}
	if p.owner != nil {
		if desktop, ok := p.owner.PlatformWindow().(platform.WindowManagement); ok {
			return desktop.WorkAreaAt(point)
		}
	}
	return geometry.Rectangle{}, platform.ErrUnsupported
}

func newPopoverPresentation(p *popover, win Surface) (popoverPresentation, platform.Surface, graphics.Painter, error) {
	if p.presentationMode == PopoverPresentationOverlay {
		return newOverlayPopoverPresentation(p, win)
	}
	n, err := newNativePopoverPresentation(p, win)
	transparent := p.transparent
	if err != nil && p.preferOpaqueNative && transparent && (errors.Is(err, platform.ErrUnsupported) || errors.Is(err, platform.ErrUnavailable)) {
		var creation *popoverCreationError
		if errors.As(err, &creation) {
			p.transparent = false
			if err = p.updateNaturalSize(); err != nil {
				return nil, nil, nil, err
			}
			n, err = newNativePopoverPresentation(p, win)
		}
	}
	if err == nil {
		return n, n.popup, n.painter, nil
	}
	var creation *popoverCreationError
	nested := false
	if p.anchor != nil {
		_, nested = p.anchor.Root().(*popover)
	}
	if !nested && p.requestedPresentation == PopoverPresentationAuto && errors.Is(err, platform.ErrUnsupported) && errors.As(err, &creation) && creation.popup {
		p.transparent = transparent
		p.presentationMode = PopoverPresentationOverlay
		if err := p.updateNaturalSize(); err != nil {
			return nil, nil, nil, err
		}
		return newOverlayPopoverPresentation(p, win)
	}
	return nil, nil, nil, err
}
