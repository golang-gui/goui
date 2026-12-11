package gui

import (
	"fmt"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
)

type nativePopoverPresentation struct {
	host     *popover
	popup    platform.Popup
	painter  graphics.Painter
	clearing bool
}

func (n *nativePopoverPresentation) SetPosition(x, y float32) { n.popup.SetPosition(x, y) }
func (n *nativePopoverPresentation) SetSize(w, h float32)     { n.popup.SetSize(w, h) }
func (n *nativePopoverPresentation) ClientSize() (geometry.Size, geometry.Size, error) {
	return n.popup.ClientSize()
}
func (n *nativePopoverPresentation) Hide() error         { return n.popup.Hide() }
func (n *nativePopoverPresentation) RequestPaint() error { return n.popup.RequestPaint() }
func (n *nativePopoverPresentation) Destroy() {
	if n.painter != nil {
		n.painter.Destroy()
	}
	n.popup.Destroy()
}

func (n *nativePopoverPresentation) Show(activate func() error) error {
	p, epoch := n.host, n.host.lifecycle
	current := func() bool {
		return !p.destroyed && p.lifecycle == epoch && p.presentation == n &&
			(surfaceCore(p.owner) == nil || !surfaceCore(p.owner).destroyed)
	}
	if reset, ok := n.painter.(graphics.PresentationInvalidator); ok {
		if err := reset.InvalidatePresentation(); err != nil {
			return err
		}
	}
	if !current() {
		return ErrPopoverSuperseded
	}
	n.clearing = true
	err := n.popup.Repaint()
	n.clearing = false
	if err != nil {
		return err
	}
	if !current() {
		return ErrPopoverSuperseded
	}
	if err := n.popup.Show(); err != nil {
		return err
	}
	if !current() {
		return ErrPopoverSuperseded
	}
	if err := activate(); err != nil {
		return err
	}
	if err := n.popup.Repaint(); err != nil {
		return fmt.Errorf("popover first frame: %w", err)
	}
	return nil
}

func (n *nativePopoverPresentation) onEvent(event events.Event) {
	if _, terminal := event.(events.DestroyEvent); terminal && n.host.presentation != n {
		return
	}

	if _, paint := event.(events.PaintEvent); paint && n.clearing {
		p := n.host
		p.paintDepth++
		owner := surfaceCore(p.owner)
		defer func() {
			p.paintDepth--
			p.finishRelease()
			if owner != nil {
				owner.finishDestroy()
			}
		}()
		if p.destroyed || p.presentation != n {
			return
		}
		n.painter.Begin(p.pixelWidth, p.pixelHeight, p.frameScale())
		defer n.painter.End()
		clear := graphics.Color{}
		if !p.transparent {
			clear.A = 1
		}
		n.painter.Clear(clear)
		return
	}
	n.host.onEvent(event)
}

func newNativePopoverPresentation(p *popover, win Surface) (*nativePopoverPresentation, error) {
	n := &nativePopoverPresentation{host: p}
	epoch := p.lifecycle
	p.surfaceEpoch++
	surfaceEpoch := p.surfaceEpoch
	nativeApp := p.app
	pp, err := App.Platform().NewPopup(win.PlatformWindow(), p.requestedSize, func(event events.Event) {
		// A source result belongs to the application session even if its popup
		// has since been released. Other callbacks must match this surface.
		if e, ok := event.(events.DragSourceEvent); ok {
			if nativeApp != nil {
				nativeApp.dispatchDragSourceEvent(e)
			}
			return
		}
		if p.surfaceEpoch == surfaceEpoch && !p.destroyed {
			n.onEvent(event)
		}
	}, platform.PopupOptions{Transparent: p.transparent})
	if err != nil {
		return nil, &popoverCreationError{error: fmt.Errorf("create platform popup: %w", err), popup: true}
	}
	currentOwner, mounted := anchorSurface(p.anchor)
	if p.lifecycle != epoch || p.destroyed || !mounted || currentOwner != win || surfaceCore(win) != nil && surfaceCore(win).destroyed {
		pp.Destroy()
		return nil, fmt.Errorf("popover: released during creation")
	}
	painter, err := App.Platform().NewPainter(pp)
	if err != nil {
		pp.Destroy()
		return nil, &popoverCreationError{error: fmt.Errorf("create popover painter: %w", err)}
	}
	currentOwner, mounted = anchorSurface(p.anchor)
	if p.lifecycle != epoch || p.destroyed || !mounted || currentOwner != win || surfaceCore(win) != nil && surfaceCore(win).destroyed {
		painter.Destroy()
		pp.Destroy()
		return nil, fmt.Errorf("popover: released during painter creation")
	}
	n.popup, n.painter = pp, painter
	return n, nil
}

func (n *nativePopoverPresentation) drawingHost() *rootBase { return &n.host.rootBase }
