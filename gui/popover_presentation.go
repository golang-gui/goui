package gui

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/style"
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
	applyCursor()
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
	if owner := surfaceCore(p.owner); owner != nil && owner.defaultPopoverPresentation != PopoverPresentationAuto {
		return owner.defaultPopoverPresentation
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
	epoch := p.lifecycle
	current := func() bool {
		owner, mounted := anchorSurface(p.anchor)
		core := surfaceCore(win)
		return !p.destroyed && p.lifecycle == epoch && mounted && owner == win &&
			(core == nil || !core.destroyed) && (p.app == nil || !p.app.quitting.Load())
	}
	n, err := newNativePopoverPresentation(p, win)
	transparent := p.transparent
	if err != nil && p.preferOpaqueNative && transparent && nativeCreationUnavailable(err) && current() {
		p.transparent = false
		if err = p.updateNaturalSize(); err != nil {
			return nil, nil, nil, err
		}
		if !current() {
			return nil, nil, nil, ErrPopoverSuperseded
		}
		n, err = newNativePopoverPresentation(p, win)
	}
	if err == nil {
		return n, n.popup, n.painter, nil
	}
	nested := false
	if p.anchor != nil {
		_, nested = p.anchor.Root().(*popover)
	}
	if !nested && nativeCreationUnavailable(err) && current() {
		nativeErr := err
		p.transparent = transparent
		p.presentationMode = PopoverPresentationOverlay
		if err := p.updateNaturalSize(); err != nil {
			return nil, nil, nil, errors.Join(nativeErr, err)
		}
		if !current() {
			return nil, nil, nil, errors.Join(nativeErr, ErrPopoverSuperseded)
		}
		presentation, surface, painter, err := newOverlayPopoverPresentation(p, win)
		if err != nil {
			return nil, nil, nil, errors.Join(nativeErr, fmt.Errorf("create overlay popover: %w", err))
		}
		return presentation, surface, painter, nil
	}
	return nil, nil, nil, err
}

func nativeCreationUnavailable(err error) bool {
	var creation *popoverCreationError
	return errors.As(err, &creation) &&
		(errors.Is(err, platform.ErrUnsupported) || errors.Is(err, platform.ErrUnavailable))
}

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
func (o *overlayPopoverPresentation) applyCursor()           { o.owner.applyCursor() }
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
		if p.paintDirty && !p.frameSuspended && p.frameEpoch == p.surfaceEpoch {
			// An overlay updates after its owner. Forward animation demand
			// while the shared drawing target has not begun rendering yet.
			if p.submitFrame() == nil && b.frameEpoch == b.surfaceEpoch {
				_ = b.submitFrame()
			}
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
	local.deviceScale = owner.deviceScale
	local.applyState()
	defer func() {
		owner.clipApplied, owner.xformApplied, owner.snapApplied = false, false, false
		owner.applyState()
	}()
	frame := p.frameGeometry()
	p.drawRootContents(local, p.widget, frame.background, frame.border, frame.body, frame.safe, frame.shadow, nil)
}

type nativePopoverPresentation struct {
	host       *popover
	popup      platform.Popup
	painter    graphics.Painter
	cursor     platform.Cursor
	lastCursor platform.CursorShape
	clearing   bool
}

func (n *nativePopoverPresentation) SetPosition(x, y float32) { n.popup.SetPosition(x, y) }
func (n *nativePopoverPresentation) SetSize(w, h float32)     { n.popup.SetSize(w, h) }
func (n *nativePopoverPresentation) ClientSize() (geometry.Size, geometry.Size, error) {
	return n.popup.ClientSize()
}
func (n *nativePopoverPresentation) Hide() error {
	if n.cursor != nil {
		// Balance hidden cursors before releasing a visible native surface.
		n.cursor.SetShape(platform.CursorDefault)
		n.lastCursor = platform.CursorDefault
	}
	return n.popup.Hide()
}
func (n *nativePopoverPresentation) RequestPaint() error { return n.popup.RequestPaint() }
func (n *nativePopoverPresentation) Destroy() {
	if n.cursor != nil {
		n.cursor.Destroy()
	}
	if n.painter != nil {
		n.painter.Destroy()
	}
	n.popup.Destroy()
}

func (n *nativePopoverPresentation) applyCursor() {
	if n.cursor == nil {
		return
	}
	shape := platform.CursorShape(resolveCursor(n.host.Widget(), &n.host.dispatcher))
	if shape != n.lastCursor {
		n.lastCursor = shape
		n.cursor.SetShape(shape)
	}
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
	invalidate := func() {
		if p.surfaceEpoch == surfaceEpoch {
			p.surfaceEpoch++
		}
	}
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
		invalidate()
		return nil, &popoverCreationError{error: fmt.Errorf("create platform popup: %w", err)}
	}
	currentOwner, mounted := anchorSurface(p.anchor)
	if p.lifecycle != epoch || p.destroyed || !mounted || currentOwner != win || surfaceCore(win) != nil && surfaceCore(win).destroyed {
		invalidate()
		pp.Destroy()
		return nil, fmt.Errorf("popover: released during creation")
	}
	painter, err := App.Platform().NewPainter(pp)
	if err != nil {
		invalidate()
		pp.Destroy()
		return nil, &popoverCreationError{error: fmt.Errorf("create popover painter: %w", err)}
	}
	currentOwner, mounted = anchorSurface(p.anchor)
	if p.lifecycle != epoch || p.destroyed || !mounted || currentOwner != win || surfaceCore(win) != nil && surfaceCore(win).destroyed {
		invalidate()
		painter.Destroy()
		pp.Destroy()
		return nil, fmt.Errorf("popover: released during painter creation")
	}
	cursor, _ := App.Platform().NewCursor(pp)
	currentOwner, mounted = anchorSurface(p.anchor)
	if p.lifecycle != epoch || p.destroyed || !mounted || currentOwner != win || surfaceCore(win) != nil && surfaceCore(win).destroyed {
		invalidate()
		if cursor != nil {
			cursor.Destroy()
		}
		painter.Destroy()
		pp.Destroy()
		return nil, fmt.Errorf("popover: released during cursor creation")
	}
	n.popup, n.painter, n.cursor = pp, painter, cursor
	return n, nil
}

func (n *nativePopoverPresentation) drawingHost() *rootBase { return &n.host.rootBase }

// Frame geometry is shared by all presentations. Content consumes numeric
// insets and hit results without inspecting shell colors or rounded geometry.
func frameContentInset(widget Widget, name string) float32 {
	s := ResolveWidgetStyle(widget, name, style.PartDefault, style.Normal)
	radius, _ := s.CornerRadius()
	border, _ := s.BorderWidth()
	return popoverSafeInset(radius.Max(), border)
}

func popoverSafeInset(radius, border float32) float32 {
	inset := normalizeLayoutValue(border)
	if radius > 0 {
		inset = max(inset, radius*(1-1/math.Sqrt2)+1)
	}
	return inset
}

func (p *popover) resolvedStyle() style.Style {
	name := p.styleName
	if name == "" {
		return style.Style{}
	}
	return ResolveWidgetStyle(p.Widget(), name, style.PartDefault, style.Normal)
}

// surfaceStyle changes effective geometry, never the application's style sheet.
func (p *popover) surfaceStyle() (style.Style, style.Style, graphics.BoxShadow) {
	s := p.resolvedStyle()
	scale := p.widgetScale()
	radius, _ := s.CornerRadius()
	radius = geometry.CornerRadius{TopLeft: radius.TopLeft * scale, TopRight: radius.TopRight * scale,
		BottomRight: radius.BottomRight * scale, BottomLeft: radius.BottomLeft * scale}
	radius = radius.Normalize(p.bodyRect().Size)
	if !p.transparent {
		radius = geometry.CornerRadius{}
	}
	width, _ := s.BorderWidth()
	color, _ := s.BorderColor()
	border := style.Name("").CornerRadius(radius).BorderWidth(normalizeLayoutValue(width) * scale).BorderColor(color).BorderSides(styledBorderSides(s)).Style
	var shadow graphics.BoxShadow
	if p.transparent && p.insets != (popoverInsets{}) {
		v, _ := s.Shadow()
		v = scaledPopoverShadow(v, scale)
		shadow = graphics.BoxShadow{Color: graphics.ColorOf(v.Color), Offset: v.Offset, BlurRadius: v.BlurRadius, SpreadRadius: v.SpreadRadius}
	}
	return s, border, shadow
}

func scaledPopoverShadow(shadow style.Shadow, scale float32) style.Shadow {
	shadow.Offset.X *= scale
	shadow.Offset.Y *= scale
	shadow.BlurRadius *= scale
	shadow.SpreadRadius *= scale
	return shadow
}

func (p *popover) bodyRect() geometry.Rectangle {
	i := p.insets
	return geometry.Rect(i.left, i.top, max(0, p.width-i.left-i.right), max(0, p.height-i.top-i.bottom))
}

func roundedBodyContains(rect geometry.Rectangle, radius geometry.CornerRadius, point geometry.Point) bool {
	return radius.Contains(rect, point)
}

func (p *popover) toOwner(point geometry.Point) geometry.Point {
	return geometry.Point{X: point.X + p.requestedPosition.X, Y: point.Y + p.requestedPosition.Y}
}
func (p *popover) fromOwner(point geometry.Point) geometry.Point {
	return geometry.Point{X: point.X - p.requestedPosition.X, Y: point.Y - p.requestedPosition.Y}
}
func (p *popover) bodyInOwner() geometry.Rectangle {
	r := p.bodyRect()
	r.Pos = p.toOwner(r.Pos)
	return r
}
func (p *popover) containsBody(point geometry.Point) bool {
	_, border, _ := p.surfaceStyle()
	radius, _ := border.CornerRadius()
	return roundedBodyContains(p.bodyRect(), radius, p.fromOwner(point))
}
func (p *popover) adjacentAnchor(row Widget, overlap, topInset float32) geometry.Rectangle {
	body := p.bodyRect()
	origin := widgetCoordinates(row)
	scale := float32(origin.factor())
	overlap = min(overlap*p.widgetScale(), body.Width/2)
	left := origin.localPoint(body.Pos).X
	return geometry.Rect(left+overlap/scale, -topInset, max(0, body.Width-2*overlap)/scale, row.Rect().Height)
}

type popoverFrame struct {
	background, border style.Style
	shadow             graphics.BoxShadow
	body, safe         geometry.Rectangle
}

func (p *popover) frameGeometry() popoverFrame {
	background, border, shadow := p.surfaceStyle()
	radius, _ := border.CornerRadius()
	width, _ := border.BorderWidth()
	body := p.bodyRect()
	scale := p.widgetScale()
	inset := popoverSafeInset(radius.Max()/scale, width/scale) * scale
	return popoverFrame{background: background, border: border, shadow: shadow, body: body,
		safe: geometry.Rect(body.X+inset, body.Y+inset, max(0, body.Width-2*inset), max(0, body.Height-2*inset))}
}

type popoverContact struct {
	kind events.PointerType
	id   events.PointerID
}
type overlayStream struct {
	target  *popoverTarget
	blocked bool
}
type overlayInputState struct {
	contacts      map[popoverContact]overlayStream
	hover         *popoverTarget
	gesture       overlayStream
	gestureActive bool
	frame         []*popover
	drag          *popoverTarget
}

func (w *surfaceBase) overlayAllowed(p *popover) bool {
	if p == nil || !p.visible || p.destroyed || p.presentation == nil || p.presentation.drawingHost() != &w.rootBase || !modalWidgetAllowed(p.anchor) {
		return false
	}
	return popoverModalContext(p, w.modalTarget)
}

func (w *surfaceBase) overlayAt(point geometry.Point) *popoverTarget {
	list := w.overlays
	if w.overlayInput.frame != nil {
		list = w.overlayInput.frame
	}
	for i := len(list) - 1; i >= 0; i-- {
		p := list[i]
		if w.overlayAllowed(p) && containsPoint(geometry.Rectangle{Pos: p.requestedPosition, Size: geometry.Size{Width: p.width, Height: p.height}}, point) {
			return p.target
		}
	}
	return nil
}

func (w *surfaceBase) dispatchOverlayFrame(frame events.PointerFrameEvent) error {
	previous := w.overlayInput.frame
	list := append([]*popover{}, w.overlays...)
	w.overlayInput.frame = list
	defer func() { w.overlayInput.frame = previous }()
	shown, modal := w.popoversShown, w.modalTarget
	deliver := func() error {
		for _, point := range frame.Points {
			if point.EventType == events.PointerDown && (w.popoversShown != shown || w.modalTarget != modal) {
				if w.overlayInput.contacts == nil {
					w.overlayInput.contacts = make(map[popoverContact]overlayStream)
				}
				w.overlayInput.contacts[popoverContact{point.PointerType, point.ID}] = overlayStream{blocked: true}
				continue
			}
			if err := w.DispatchEvent(point); err != nil {
				return err
			}
		}
		return nil
	}

	for _, p := range list {
		next, root := deliver, p
		deliver = func() error { return root.dispatcher.withPointerFrame(next) }
	}
	return w.dispatcher.withPointerFrame(deliver)
}

func (w *surfaceBase) blockOverlayStreams() {
	for key, stream := range w.overlayInput.contacts {
		if stream.target == nil || !w.overlayAllowed(stream.target.host) {
			stream.blocked = true
			w.overlayInput.contacts[key] = stream
		}
	}
}

func (w *surfaceBase) routeOverlayInput(event events.Event) (bool, error) {
	switch e := event.(type) {
	case events.PointerEvent:
		key := popoverContact{e.PointerType, e.ID}
		stream, active := w.overlayInput.contacts[key]
		if e.EventType == events.PointerDown && (!active || e.Buttons == 0 || e.PointerType == events.PointerTypeTouch) {
			stream = overlayStream{target: w.overlayAt(e.Position)}
			stream.blocked = stream.target == nil && w.modalTarget != nil
			if w.overlayInput.contacts == nil {
				w.overlayInput.contacts = make(map[popoverContact]overlayStream)
			}
			w.overlayInput.contacts[key] = stream
			active = true
		}
		if e.EventType == events.PointerUp && e.Buttons == 0 || e.EventType == events.PointerCancel {
			delete(w.overlayInput.contacts, key)
		}
		if active {
			if stream.blocked {
				// Only the initial outside press reaches the modal target.
				return e.EventType != events.PointerDown, nil
			}
			if stream.target == nil {
				return false, nil
			}
			if !stream.target.Visible() || !w.overlayAllowed(stream.target.host) {
				return true, nil
			}
			e.Position = stream.target.host.fromOwner(e.Position)
			return true, stream.target.DispatchEvent(e)
		}
		if e.PointerType != events.PointerTypeMouse {
			return false, nil
		}
		target := w.overlayAt(e.Position)
		if e.EventType == events.PointerLeave {
			target = nil
		}
		old := w.overlayInput.hover
		if target != old {
			w.overlayInput.hover = target
			shown := w.popoversShown
			if old != nil && old.Visible() {
				local := e
				local.Position = old.host.fromOwner(e.Position)
				old.host.dispatcher.clearHover(local)
			}
			if target != nil {
				w.dispatcher.clearHover(e)
			}
			if w.destroyed || w.popoversShown != shown || target != nil && !target.Visible() {
				return true, nil
			}
		}
		if target != nil {
			e.Position = target.host.fromOwner(e.Position)
			return true, target.DispatchEvent(e)
		}
	case events.WheelEvent:
		if target := w.overlayAt(e.Position); target != nil {
			e.Position = target.host.fromOwner(e.Position)
			return true, target.DispatchEvent(e)
		}
	case events.NativeGestureEvent:
		if e.Phase == events.GestureBegin || !w.overlayInput.gestureActive {
			w.overlayInput.gesture = overlayStream{target: w.overlayAt(e.Position)}
			w.overlayInput.gesture.blocked = w.overlayInput.gesture.target == nil && w.modalTarget != nil
			w.overlayInput.gestureActive = true
		}
		stream := w.overlayInput.gesture
		if e.Phase == events.GestureEnd || e.Phase == events.GestureCancel {
			w.overlayInput.gestureActive = false
		}
		if stream.blocked {
			return true, nil
		}
		if stream.target != nil {
			if !stream.target.Visible() || !w.overlayAllowed(stream.target.host) {
				return true, nil
			}
			e.Position = stream.target.host.fromOwner(e.Position)
			return true, stream.target.DispatchEvent(e)
		}
	}
	return false, nil
}

func (w *surfaceBase) routeOverlayDrag(event events.Event) bool {
	switch e := event.(type) {
	case events.DragOfferEvent:
		target := w.overlayAt(e.Position)
		if e.EventType == events.DragLeave {
			target = nil
		}
		old := w.overlayInput.drag
		if target != old {
			w.overlayInput.drag = target
			if old != nil && old.Visible() {
				old.host.leaveDragTarget()
			} else {
				w.leaveDragTarget()
			}
		}
		if target != nil && target.Visible() {
			e.Position = target.host.fromOwner(e.Position)
			_ = target.DispatchEvent(e)
			return true
		}
	case events.DragDataEvent:
		for _, p := range slices.Clone(w.overlays) {
			if state := p.dragTarget; state.reading && state.offer != nil && state.offer.ID() == e.OfferID {
				p.dispatchDragData(p, e)
				return true
			}
		}
	}
	return false
}

// A modal popover and its descendants share one input context across
// native and overlay presentations. Ancestors and siblings are blocked.
func popoverModalContext(p *popover, target ModalTarget) bool {
	if target == nil {
		return true
	}
	for current := p; current != nil; {
		if current == target {
			return true
		}
		if current.anchor == nil {
			break
		}
		current, _ = current.anchor.Root().(*popover)
	}
	return false
}

func (w *surfaceBase) allowsForwardedPopoverKey(p *popover) bool {
	source := w.keyOrigin
	return source != nil && source.Visible() && source == w.modalTarget &&
		source.focusedWidget != nil && source.focusedWidget == p.anchor && popoverModalContext(p, source)
}
