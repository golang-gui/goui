package gui

import (
	"errors"
	"fmt"
	"slices"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/graphics"
)

// An overlay borrows the owner's actual drawing target. It has no native
// handle, painter ownership or independent presentation queue.
type overlayPopoverPresentation struct {
	host  *popover
	owner *surfaceBase
	size  geometry.Size
}

func newOverlayPopoverPresentation(p *popover, win Surface) (popoverPresentation, platform.Surface, graphics.Painter, error) {
	owner := surfaceCore(win)
	if owner == nil || owner.destroyed {
		return nil, nil, nil, platform.ErrUnavailable
	}
	if err := owner.ensurePainter(); err != nil {
		return nil, nil, nil, err
	}
	if owner.painter == nil || !owner.surfaceReady() {
		return nil, nil, nil, platform.ErrUnavailable
	}
	o := &overlayPopoverPresentation{host: p, owner: owner, size: p.requestedSize}
	return o, owner.surface, owner.painter, nil
}

func overlayArea(p *popover) (geometry.Rectangle, error) {
	owner := surfaceCore(p.owner)
	if owner == nil || owner.destroyed {
		return geometry.Rectangle{}, platform.ErrUnavailable
	}
	bounds := geometry.Rect(0, 0, owner.width, owner.height)
	if !validPopupRect(bounds) {
		return geometry.Rectangle{}, platform.ErrUnavailable
	}
	if provider, ok := owner.platformWindow.(platform.WindowSafeArea); ok {
		area, err := provider.SafeArea()
		if err != nil {
			if errors.Is(err, platform.ErrUnsupported) {
				return bounds, nil
			}
			return geometry.Rectangle{}, err
		}
		if !validPopupRect(area) || area.X < 0 || area.Y < 0 || area.X+area.Width > bounds.Width || area.Y+area.Height > bounds.Height {
			return geometry.Rectangle{}, fmt.Errorf("popover: no usable safe area: %w", platform.ErrUnavailable)
		}
		return area, nil
	}
	return bounds, nil
}

func (o *overlayPopoverPresentation) drawingHost() *rootBase { return &o.owner.rootBase }
func (o *overlayPopoverPresentation) SetPosition(float32, float32) {
	// The logical Root retains its placement; the shared target never moves.
}
func (o *overlayPopoverPresentation) SetSize(w, h float32) {
	o.size = geometry.Size{Width: w, Height: h}
}
func (o *overlayPopoverPresentation) ClientSize() (geometry.Size, geometry.Size, error) {
	if o.owner.destroyed {
		return geometry.Size{}, geometry.Size{}, platform.ErrUnavailable
	}
	// These are effective raster extents in the shared target, not a fabricated
	// observation of a separate backing store or a native SizeEvent.
	scale := o.owner.frameScale()
	return o.size, geometry.Size{Width: o.size.Width * scale, Height: o.size.Height * scale}, nil
}
func (o *overlayPopoverPresentation) Show(activate func() error) error {
	if o.owner.destroyed || o.owner.frameSuspended || !o.owner.surfaceReady() {
		return platform.ErrUnavailable
	}
	if err := activate(); err != nil {
		return err
	}
	if !slices.Contains(o.owner.overlays, o.host) {
		o.owner.overlays = append(o.owner.overlays, o.host)
	}
	return o.RequestPaint()
}
func (o *overlayPopoverPresentation) Hide() error {
	i := slices.Index(o.owner.overlays, o.host)
	if i >= 0 {
		o.owner.overlays = slices.Delete(o.owner.overlays, i, i+1)
	}
	return o.RequestPaint()
}
func (o *overlayPopoverPresentation) RequestPaint() error {
	if o.owner.destroyed {
		return nil
	}
	return o.owner.requestPaint()
}
func (o *overlayPopoverPresentation) Destroy() { _ = o.Hide() }

// prepareOverlays runs each logical Root before the actual target's Begin.
// The list is sampled once; newly invalidated work remains pending next frame.
func (b *rootBase) prepareOverlays() []*popover {
	var ready []*popover
	for _, p := range slices.Clone(b.overlays) {
		if !p.visible || p.destroyed || p.presentation == nil || p.presentation.drawingHost() != b {
			continue
		}
		p.painter, p.surface = b.painter, b.surface
		p.framePainting, p.framePending, p.paintDirty = true, false, false
		p.lastFrame, p.frameEpoch = b.lastFrame, p.surfaceEpoch
		p.frames.Emit(p.lastFrame)
		if p.destroyed || !p.visible || p.frameSuspended || b.frameDestroyed {
			p.finishOverlayFrame()
			continue
		}
		p.updateStateStyles()
		if p.destroyed || !p.visible {
			p.finishOverlayFrame()
			continue
		}
		// The anchor may have moved in its owner's just-completed layout.
		p.layoutDirty = true
		if !p.prepareContent() {
			if p.visible && !p.destroyed {
				p.Hide()
			}
			p.finishOverlayFrame()
			continue
		}
		ready = append(ready, p)
	}
	return ready
}

func (p *popover) finishOverlayFrame() {
	p.framePainting = false
	if p.paintDirty && !p.frameDestroyed && !p.frameSuspended {
		_ = p.requestPaint()
	}
	p.finishRelease()
}

func (p *popover) drawOverlay(owner *painter) {
	if p.destroyed || !p.visible || p.frameSuspended || p.frameEpoch != p.surfaceEpoch || !p.surfaceReady() {
		return
	}
	bounds := geometry.Rect(0, 0, p.width, p.height)
	local := newPainter(p.painter, bounds)
	local.targetOrigin, local.targetClip = p.requestedPosition, owner.bounds
	local.applyState()
	defer func() {
		owner.clipApplied, owner.xformApplied, owner.snapApplied = false, false, false
		owner.applyState()
	}()
	frame := p.frameGeometry()
	p.drawRootContents(local, p.widget, frame.background, frame.border, frame.body, frame.safe, frame.shadow, nil)
}
