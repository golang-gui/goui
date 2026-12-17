package gui

import (
	"errors"
	"fmt"
	"log"
	"math"
	"slices"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/style"
)

// PopoverPlacement specifies the preferred position of a popover's body.
// Work area constraints may adjust the actual position without changing it.
type PopoverPlacement uint8

const (
	// Manual positions the body at the anchor origin plus Offset.
	PopoverPlacementManual PopoverPlacement = iota
	// Top and Bottom align the left edges. Left and Right align the top edges.
	PopoverPlacementTop
	PopoverPlacementBottom
	PopoverPlacementLeft
	PopoverPlacementRight
)

// Popover is an independent, no-native-focus floating Root anchored to a Widget, used
// for menus, detached toolbars and tooltips. Modal controls owner input
// exclusivity. The caller decides when to hide the surface.
// Content and shell follow the anchor's associated Zoom scales. A Zoom with
// ScalePopovers disabled contributes to positioning but not to popover size.
//
// A Popover belongs to its anchor's Surface. Show resolves its presentation;
// Hide retains reusable resources. Owner destruction or migration releases
// the old binding. NewSharedPopover provides presentation-host caching.
type Popover interface {
	Root

	Visible() bool
	// Transparent reports the shell transparency configuration.
	Transparent() bool
	// StyleName selects an optional shell. An empty name leaves the entire
	// surface to the content, without background, border, shadow or insets.
	StyleName() string
	SetStyleName(string)

	SetWidget(Widget)

	Anchor() Widget
	// SetAnchor ends the current occurrence and configures the next Show.
	// It retains native resources until Show resolves the next owner.
	SetAnchor(Widget)

	// Placement reports the requested strategy, not the actual placement.
	Placement() PopoverPlacement
	// Unknown values select Manual. Changing placement preserves Offset.
	SetPlacement(PopoverPlacement)
	// Offset translates every placement in anchor-local DIP, even after a flip.
	Offset() geometry.Point
	SetOffset(geometry.Point)
	// AutoAdjust allows flipping, sliding and limiting the body to the available
	// area. It defaults to false and never changes the requested placement.
	AutoAdjust() bool
	SetAutoAdjust(bool)
	// FollowAnchor tracks the anchor's origin in owner DIP by default.
	// Disabling it freezes that origin until re-enabled or shown again.
	// Anchor lifetime, zoom and work area constraints remain effective.
	FollowAnchor() bool
	SetFollowAnchor(bool)

	// Modal reports whether this popover is modal relative to its owner window:
	// the window forwards keyboard input here and blocks owner pointer input.
	// A modeless surface receives keys only through explicit forwarding.
	Modal() bool
	SetModal(bool)
	// DispatchEvent uses this surface's normal input path and local DIP.
	// Native keyboard input reaches modal popovers through their owner window.
	// Call on the GUI thread. Visible modeless popovers accept explicit key
	// forwarding; modal popovers must own their window's modal input.
	DispatchEvent(events.Event) error
	// CommitText submits confirmed UTF-8 text to this popover's editable logical
	// focus. It requires a visible popover holding its owner's modal input.
	// Like Window.CommitText, it does not change focus or simulate native IME;
	// native preedit/candidate support remains a separate capability.
	CommitText(text string) error

	// Show resolves current anchor geometry and work area using the configured
	// Placement and Offset. It does not change either request, even on failure.
	// Geometry is prepared while hidden and stale presentation is invalidated
	// before showing, for both independent and Surface-cached popovers.
	Show() error
	Hide()
	Destroy()

	// ConnectOutsidePress observes owner-local pointer downs outside the surface.
	// The anchor is not exempt. Modal presses cannot activate the underlying UI.
	ConnectOutsidePress(func(events.PointerEvent)) signal.Handle
	// ConnectOwnerFocus observes native owner focus changes while visible.
	ConnectOwnerFocus(func(bool)) signal.Handle
	// ConnectOwnerMove observes actual moves of the owner's content origin
	// on screen while visible, including moves requested by the application.
	ConnectOwnerMove(func()) signal.Handle
	// ConnectClosed reports the end of each occurrence exactly once.
	ConnectClosed(func()) signal.Handle
}

// PopoverPresentation selects a presentation preference for a floating Root.
type PopoverPresentation uint8

const (
	// PopoverPresentationAuto uses the parent popover backing or the owner host default.
	PopoverPresentationAuto PopoverPresentation = iota
	// PopoverPresentationNative prefers an independent native popup surface.
	// Unsupported or unavailable native resource creation falls back to Overlay
	// for independent popovers. Nested popovers keep their parent's backing.
	PopoverPresentationNative
	// PopoverPresentationOverlay draws in the owner's surface and stays within its client bounds.
	PopoverPresentationOverlay
)

// PopoverOptions configures an immutable presentation preference.
type PopoverOptions struct {
	// Presentation overrides the owner default. The zero value selects Auto.
	Presentation PopoverPresentation
	// Transparent enables rounded shells and shadows. Native requires alpha support.
	Transparent bool
}

func validatePopoverPresentation(mode PopoverPresentation) error {
	if mode > PopoverPresentationOverlay {
		return fmt.Errorf("invalid popover presentation: %d", mode)
	}
	return nil
}

// NewPopover copies options (nil means opaque). It holds no native resources
// until Show; the anchor need not be mounted yet.
func NewPopover(anchor Widget, options *PopoverOptions) Popover {
	p := &popover{anchor: anchor, rootBase: rootBase{frameSuspended: true}}
	if options != nil {
		p.transparent = options.Transparent
		p.requestedPresentation = options.Presentation
	}
	return p
}

// PopoverTarget is a borrowed input and inspection target for one visible
// popover occurrence. It expires when that occurrence closes, including when
// the same Popover or SharedPopover is shown again. It exposes no host ownership
// or configuration. Surface.Popovers returns only current targets.
type PopoverTarget interface {
	Anchor() Widget
	Widget() Widget
	Visible() bool
	Modal() bool
	StyleName() string
	Placement() PopoverPlacement
	Transparent() bool
	DispatchEvent(events.Event) error
	CommitText(string) error
	ConnectClosed(func()) signal.Handle
}

type popoverTarget struct {
	host   *popover
	anchor Widget
	closed signal.Signal0
}

func (p *popoverTarget) Visible() bool {
	return p != nil && p.host != nil && p.host.target == p && p.host.visible && !p.host.destroyed
}
func (p *popoverTarget) Anchor() Widget { return p.anchor }
func (p *popoverTarget) Widget() Widget {
	if p.Visible() {
		return p.host.Widget()
	}
	return nil
}
func (p *popoverTarget) Modal() bool                           { return p.Visible() && p.host.modal }
func (p *popoverTarget) ConnectClosed(fn func()) signal.Handle { return p.closed.Connect(fn) }
func (p *popoverTarget) DispatchEvent(e events.Event) error {
	if !p.Visible() {
		return fmt.Errorf("popover: input target expired")
	}
	return p.host.DispatchEvent(e)
}
func (p *popoverTarget) CommitText(s string) error {
	if !p.Visible() {
		return fmt.Errorf("popover: input target expired")
	}
	return p.host.CommitText(s)
}

func (p *popoverTarget) StyleName() string {
	if p.Visible() {
		return p.host.styleName
	}
	return ""
}

func (p *popoverTarget) Placement() PopoverPlacement {
	if p.Visible() {
		return p.host.placement
	}
	return PopoverPlacementManual
}
func (p *popoverTarget) Transparent() bool { return p.Visible() && p.host.transparent }

// popover is the GUI root and resource owner for one floating surface.
type popover struct {
	mutationDepth uint32
	paintDepth    uint32
	target        *popoverTarget
	hiding        bool
	rootBase
	anchor                    Widget
	widget                    Widget // content
	offset                    geometry.Point
	placement                 PopoverPlacement
	anchorArea                *geometry.Rectangle // optional anchor-local area for internal presentations
	owner                     Surface             // resolved from the anchor; native creation uses its platform Window
	presentation              popoverPresentation
	requestedPresentation     PopoverPresentation
	presentationMode          PopoverPresentation
	preferOpaqueNative        bool
	styleName                 string
	insets                    popoverInsets
	requestedSize             geometry.Size
	requestedPosition         geometry.Point
	positionValid             bool
	placementSnapshot         popoverPlacementSnapshot
	placementSnapshotValid    bool
	anchorGeometry            popoverAnchorGeometry
	fixedAnchor               bool
	bodySize                  geometry.Size
	shadowInsets              popoverInsets
	workAreaUnsupportedLogged bool
	lifecycle                 uint64 // invalidates in-flight native/measurement callbacks
	releasing                 bool
	releasePending            bool // native termination may reenter a frame
	showing                   bool
	preparing                 bool // defer native paint and event-driven positioning during preparation
	destroyed                 bool
	visible                   bool
	modal                     bool
	filterEvent               func(events.Event) bool
	blockedPress              map[popoverContact]bool
	ownerPointer              func(events.PointerEvent) // optional owner-local pointer observation
	autoAdjust                bool

	popoverInputSignals
	closed   signal.Signal0
	hUnmount signal.Handle // anchor unmount -> Hide
	hStyle   signal.Handle // application style update -> layout/repaint
}

// --- Root + EventTarget (widget host) ---

func (p *popover) Widget() Widget {
	p.widget = liveRoot(p.widget)
	// A released presentation may retain detached content for reuse. Once
	// another tree takes it, a later Show must not reclaim that tree.
	if w := p.widget; w != nil && (w.Parent() != nil || w.Root() != nil && w.Root() != p) {
		p.widget = nil
	}
	return p.widget
}

func (p *popover) RequestPaint() error {
	return p.requestPaint()
}

func (p *popover) SetFocusedWidget(widget Widget) bool {
	ensureModal(p)
	if widget != nil && ((!p.visible && p.lifecycle != 0) || p.destroyed || widget.Root() != p || !focusEligible(widget)) {
		return false
	}
	p.focusedWidget = widget
	p.dispatcher.updateFocus(p.Widget(), widget)
	p.requestPaint()
	return true
}

func (p *popover) CommitText(text string) error {
	return commitText(p, text)
}

func (p *popover) ownsModalInput() bool {
	owner := surfaceCore(p.owner)
	ok := owner != nil
	return ok && !owner.destroyed && !owner.frameSuspended && p.modal && owner.modalTarget == p
}

// --- Popover API ---

func (p *popover) Visible() bool               { return !p.destroyed && p.visible }
func (p *popover) Anchor() Widget              { return p.anchor }
func (p *popover) Offset() geometry.Point      { return p.offset }
func (p *popover) Placement() PopoverPlacement { return p.placement }
func (p *popover) Modal() bool                 { return p.modal }
func (p *popover) FollowAnchor() bool          { return !p.fixedAnchor }
func (p *popover) AutoAdjust() bool            { return p.autoAdjust }
func (p *popover) StyleName() string           { return p.styleName }

func (p *popover) SetStyleName(name string) {
	if p.styleName == name {
		return
	}
	p.styleName = name
	invalidateStyleSubtree(p.Widget())
	if p.visible {
		p.measureAndSize()
	}
	p.requestLayout()
}

func (p *popover) SetModal(v bool) {
	if p.modal == v {
		return
	}
	p.modal = v
	if p.visible {
		if v {
			p.becomeModalTarget()
		} else {
			p.resignModalTarget()
		}
	}
}

func (p *popover) SetWidget(widget Widget) {
	if p.destroyed || p.contentEdit == nil && p.Widget() == widget || widget != nil && widget.base().destroyed {
		return
	}
	owner := surfaceCore(p.owner)
	p.mutationDepth++
	defer func() {
		p.mutationDepth--
		p.finishRelease()
		if owner != nil {
			owner.finishDestroy()
		}
	}()
	previous := p.widget
	if p.shared != nil {
		p.shared.closeClient(p.shared.current)
	}
	if p.destroyed || p.widget != previous || owner != nil && owner.destroyed {
		return
	}
	p.replaceContent(p, &p.widget, widget)
	if rootClosing(p) || p.contentEdit != nil {
		return
	}
	modalChanged(p)
	ensureModal(p)
	p.dragControllersChanged()
	p.layoutDirty = true
	if p.visible {
		p.measureAndSize()
		p.requestPaint()
	}
}

func (p *popover) SetPlacement(placement PopoverPlacement) {
	if placement > PopoverPlacementRight {
		placement = PopoverPlacementManual
	}
	if p.destroyed || p.placement == placement {
		return
	}
	p.placement = placement
	p.invalidatePlacement()
}

func (p *popover) SetOffset(pos geometry.Point) {
	if p.destroyed || p.offset == pos {
		return
	}
	p.offset = pos
	p.invalidatePlacement()
}

func (p *popover) SetFollowAnchor(v bool) {
	if p.destroyed || p.FollowAnchor() == v {
		return
	}
	p.fixedAnchor = !v
	if v && p.visible {
		p.invalidatePlacement()
	}
}

func (p *popover) SetAutoAdjust(v bool) {
	if p.destroyed || p.autoAdjust == v {
		return
	}
	p.autoAdjust = v
	p.invalidatePlacement()
}

func (p *popover) invalidatePlacement() {
	p.layoutDirty = true
	if p.visible {
		p.requestLayout()
	}
}

// A listener may close and reopen a surface or transfer the shared slot.
// Check the original occurrence before invoking each remaining listener.
type popoverInputSignals struct {
	outsidePress signal.Signal2[*popoverTarget, events.PointerEvent]
	ownerFocus   signal.Signal2[*popoverTarget, bool]
	ownerMove    signal.Signal1[*popoverTarget]
}

func (s *popoverInputSignals) ConnectOutsidePress(fn func(events.PointerEvent)) signal.Handle {
	return s.outsidePress.Connect(func(t *popoverTarget, e events.PointerEvent) {
		if t.Visible() {
			fn(e)
		}
	})
}

func (s *popoverInputSignals) ConnectOwnerFocus(fn func(bool)) signal.Handle {
	return s.ownerFocus.Connect(func(t *popoverTarget, focused bool) {
		if t.Visible() {
			fn(focused)
		}
	})
}

func (s *popoverInputSignals) ConnectOwnerMove(fn func()) signal.Handle {
	return s.ownerMove.Connect(func(t *popoverTarget) {
		if t.Visible() {
			fn()
		}
	})
}

func (p *popover) ConnectClosed(fn func()) signal.Handle {
	return p.closed.Connect(fn)
}

// becomeModalTarget / resignModalTarget register this popover as its owner
// window's modal input target while it is a visible modal (menu-style). Modeless
// popovers never intercept the window. Resignation checks current ownership
// so an old surface cannot clear a replacement modal target.
func (p *popover) becomeModalTarget() {
	if p.owner != nil {
		p.owner.SetModalTarget(p)
	}
}

func (p *popover) resignModalTarget() {
	if owner := surfaceCore(p.owner); owner != nil {
		if owner.modalTarget == p {
			owner.SetModalTarget(p.parentModalTarget())
		}
	} else if p.owner != nil {
		p.owner.SetModalTarget(nil)
	}
}

func (p *popover) parentModalTarget() ModalTarget {
	for anchor := p.anchor; anchor != nil; {
		parent, ok := anchor.Root().(*popover)
		if !ok || parent == p {
			break
		}
		if parent.Visible() && parent.modal && parent.owner == p.owner {
			return parent
		}
		anchor = parent.anchor
	}
	return nil
}

func (p *popover) blockPress(key popoverContact) {
	if p.blockedPress == nil {
		p.blockedPress = make(map[popoverContact]bool)
	}
	p.blockedPress[key] = true
}

// Native popups receive pointer input directly, bypassing owner hit testing.
// A press outside the active modal subtree stays blocked through release even
// if the dismissal callback immediately restores this popover.
func (p *popover) blockModalEvent(event events.Event) bool {
	owner := surfaceCore(p.owner)
	if owner == nil {
		return false
	}
	switch e := event.(type) {
	case events.PointerEvent:
		key := popoverContact{e.PointerType, e.ID}
		if e.EventType == events.PointerDown {
			delete(p.blockedPress, key)
		} else if p.blockedPress[key] {
			if e.EventType == events.PointerCancel || e.EventType == events.PointerUp && e.Buttons == 0 {
				delete(p.blockedPress, key)
			}
			return true
		}
		if popoverModalContext(p, owner.modalTarget) {
			return false
		}
		if e.EventType == events.PointerDown {
			p.blockPress(key)
			e.Position = p.toOwner(e.Position)
			owner.notifyModalPress(e)
		}
		return true
	case events.NativeGestureEvent, events.WheelEvent:
		return !popoverModalContext(p, owner.modalTarget)
	}
	return false
}

// DispatchEvent routes an event the owner window forwards (keyboard nav, since
// the popover has no native focus) to the popover's content. Part of ModalTarget.
func (p *popover) DispatchEvent(event events.Event) error {
	if frame, ok := event.(events.PointerFrameEvent); ok {
		owner := surfaceCore(p.owner)
		if owner == nil {
			return p.dispatcher.dispatchFrame(frame, p.DispatchEvent)
		}
		modal, shown, epoch := owner.modalTarget, owner.popoversShown, p.lifecycle
		return p.dispatcher.dispatchFrame(frame, func(point events.Event) error {
			if p.lifecycle != epoch || owner.destroyed {
				return nil
			}
			// A preceding contact may have opened or dismissed a modal child.
			if e, ok := point.(events.PointerEvent); ok && e.EventType == events.PointerDown && (owner.modalTarget != modal || owner.popoversShown != shown) {
				p.blockPress(popoverContact{e.PointerType, e.ID})
				return nil
			}
			return p.DispatchEvent(point)
		})
	}
	if e, ok := event.(events.KeyEvent); ok && e.Handled == nil {
		handled := false
		e.Handled = &handled
		event = e
	}
	if _, ok := event.(events.DestroyEvent); ok {
		p.releasePresentation()
		return nil
	}
	if e, ok := event.(events.DragSourceEvent); ok {
		if app := dragAppOf(p); app != nil {
			app.dispatchDragSourceEvent(e)
		}
		return nil
	}
	if p.destroyed {
		return nil
	}
	if !p.visible && (p.anchor != nil || p.lifecycle != 0) {
		return fmt.Errorf("popover: input target is unavailable")
	}
	switch e := event.(type) {
	case events.PointerEvent:
		if e.PointerType == events.PointerTypeMouse {
			defer p.applyCursor()
		}
	case events.KeyEvent:
		defer p.applyCursor()
	}
	ensureModal(p)
	if p.destroyed {
		return nil
	}
	if p.anchor != nil && !modalWidgetAllowed(p.anchor) {
		modalPreventDefault(event)
		return nil
	}
	if p.blockModalEvent(event) {
		return nil
	}
	if _, key := event.(events.KeyEvent); key {
		// A never-presented, unanchored popover is also a valid offscreen GUI
		// host. Presented or anchored surfaces must still be visible.
		standalone := p.anchor == nil && p.owner == nil && p.lifecycle == 0
		if !p.visible && !standalone {
			return fmt.Errorf("popover: keyboard input requires a visible surface")
		}
		if p.modal && p.owner != nil && !p.ownsModalInput() {
			return fmt.Errorf("popover: does not own modal keyboard input")
		}
		if owner := surfaceCore(p.owner); owner != nil && (owner.destroyed || owner.frameSuspended || owner.modalTarget != nil && owner.modalTarget != p && !owner.allowsForwardedPopoverKey(p)) {
			return fmt.Errorf("popover: owner keyboard input is unavailable")
		}
	}
	if _, key := event.(events.KeyEvent); key {
		if owner := surfaceCore(p.owner); owner != nil {
			previous := owner.keyOrigin
			owner.keyOrigin = p
			defer func() { owner.keyOrigin = previous }()
		}
	}
	if e, ok := event.(events.DragOfferEvent); ok {
		p.dispatchDragOffer(p, e)
		return nil
	}
	if e, ok := event.(events.DragDataEvent); ok {
		p.dispatchDragData(p, e)
		return nil
	}
	if wheel, ok := event.(events.WheelEvent); ok && p.notifySharedWheel(p, wheel) {
		return nil
	}
	if p.filterEvent != nil && p.filterEvent(event) {
		return nil
	}
	return p.dispatcher.DispatchEvent(p, event)
}

// RequestDismiss implements ModalTarget for explicit modal scope invalidation.
func (p *popover) RequestDismiss() { p.Hide() }

func (p *popover) Show() error {
	if p.destroyed {
		return fmt.Errorf("popover: destroyed")
	}
	if p.requestedPresentation > PopoverPresentationOverlay {
		return fmt.Errorf("popover: invalid presentation %d", p.requestedPresentation)
	}
	if p.visible {
		return nil
	}
	if p.anchor != nil && !modalWidgetAllowed(p.anchor) {
		return fmt.Errorf("popover: anchor is outside the active input context")
	}
	if p.releasing || p.showing || p.framePainting || p.paintDepth != 0 || p.mutationDepth != 0 {
		return fmt.Errorf("popover: resource transition in progress")
	}
	p.showing = true
	p.preparing = true
	var showOwner *surfaceBase
	defer func() {
		p.showing, p.preparing = false, false
		if showOwner != nil {
			showOwner.finishDestroy()
		}
	}()
	if p.destroyed {
		return fmt.Errorf("popover: destroyed")
	}
	win, ok := anchorSurface(p.anchor)
	if !ok {
		return fmt.Errorf("popover: anchor is not mounted in a Surface")
	}
	if parent, ok := p.anchor.Root().(*popover); ok && p.requestedPresentation != PopoverPresentationAuto && p.requestedPresentation != parent.presentationMode {
		return fmt.Errorf("popover: nested presentation differs from its parent: %w", platform.ErrUnsupported)
	}
	showOwner = surfaceCore(win)
	if owner := showOwner; owner != nil && owner.destroyed {
		return fmt.Errorf("popover: owner is destroyed")
	}
	if p.presentation != nil && p.owner != win {
		p.releasePresentation() // anchor moved to another window; rebuild for the new one
		if p.destroyed {
			return fmt.Errorf("popover: destroyed during owner change")
		}
	}
	showEpoch := p.lifecycle
	// The owner may have moved without changing any owner-local coordinates.
	// Each Show must let the platform resolve them against the current origin.
	p.positionValid = false
	if p.presentation == nil {
		if err := p.createPresentation(win); err != nil {
			return err
		}
	} else {
		p.layoutDirty = true
		if err := p.updateNaturalSize(); err != nil {
			return err
		}
	}
	if err := p.prepareShow(); err != nil {
		return err
	}

	p.preparing = false
	p.reposition()
	if p.lifecycle != showEpoch || p.destroyed {
		return fmt.Errorf("popover: released while preparing Show")
	}
	native := p.presentation
	if native == nil {
		return fmt.Errorf("popover: released before Show")
	}
	if owner := surfaceCore(p.owner); owner != nil && owner.destroyed {
		return ErrPopoverSuperseded
	}
	epoch := p.lifecycle
	if err := native.Show(func() error {
		if p.presentation != native || p.lifecycle != epoch || p.destroyed {
			return ErrPopoverSuperseded
		}
		p.target = &popoverTarget{host: p, anchor: p.anchor}
		p.visible = true
		if owner := surfaceCore(p.owner); owner != nil {
			owner.addPopover(p)
		}
		if p.modal {
			p.becomeModalTarget()
		}
		if p.destroyed || p.presentation != native || p.lifecycle != epoch || !p.visible || p.modal && !p.ownsModalInput() {
			return fmt.Errorf("popover: input ownership changed while showing")
		}
		p.frameSuspended = false
		p.layoutDirty = true
		p.frameRequester = native
		syncRootMapping(p.Widget())
		if p.destroyed || p.lifecycle != epoch || !p.visible {
			return ErrPopoverSuperseded
		}
		return nil
	}); err != nil {
		if p.lifecycle == epoch && p.presentation == native && p.visible {
			p.Hide()
		}
		return err
	}
	if p.destroyed || p.presentation != native || p.lifecycle != epoch || !p.visible {
		return fmt.Errorf("%w: released during first frame", ErrPopoverSuperseded)
	}

	return nil
}

func (p *popover) Hide() {
	if p.hiding {
		return
	}
	p.hiding = true
	if p.shared != nil {
		p.shared.closeClient(p.shared.current)
	}
	cleanupOwner := surfaceCore(p.owner)
	defer func() {
		p.hiding = false
		if cleanupOwner != nil {
			cleanupOwner.finishDestroy()
		}
	}()
	cancelTooltipHost(p)
	p.suspendFrames()
	p.lifecycle++
	wasVisible := p.visible
	native, owner := p.presentation, p.owner
	if !wasVisible && p.presentation == nil {
		return
	}
	target := p.target
	p.target = nil
	p.visible = false
	if owner := surfaceCore(p.owner); owner != nil {
		owner.removePopover(p)
	}
	syncRootMapping(p.Widget())
	p.resetInput()
	// Focus callbacks may reopen this same surface or replace its resources.
	// Complete the old notification without hiding that new presentation.
	if p.visible || p.owner != owner || p.presentation != native {
		if wasVisible {
			p.emitClosed(target)
		}
		return
	}
	if wasVisible && p.modal {
		p.resignModalTarget()
	}
	if p.presentation != nil {
		_ = p.presentation.Hide()
	}
	if wasVisible {
		p.emitClosed(target)
	}
}

func (p *popover) Destroy() {
	if p.destroyed {
		return
	}
	p.destroyed = true
	if p.shared != nil {
		p.shared.destroy()
	}
	p.destroyFrames()
	p.releasePresentation()
}

// Reset controller state as well as dispatch paths. The menu additionally
// resets its presentation state, since Controller.Reset need not emit signals.
func (p *popover) resetInput() {
	clear(p.blockedPress)
	epoch, root := p.lifecycle, p.Widget()
	// Callbacks may reopen or replace this surface during any cleanup step.
	current := func() bool {
		return p.lifecycle == epoch && !p.visible && p.Widget() == root
	}
	p.cancelInput(GestureHostClosed)
	if !current() {
		return
	}
	// Deliver leaves while the old hit path is still available. Resetting
	// controllers alone does not clear Widget's pointer-crossing state.
	p.dispatcher.clearHover(p.dispatcher.pointerEvent)
	if !current() {
		return
	}
	setFocusVisible(p, false)
	if !current() {
		return
	}
	p.SetFocusedWidget(nil)
	if !current() {
		return
	}
	p.dispatcher = EventDispatcher{}
	var reset func(Widget)
	reset = func(w Widget) {
		if w == nil || w.base().destroyed || !current() || w.Root() != p {
			return
		}
		for _, c := range w.EventControllers() {
			c.Reset()
			if w.base().destroyed || !current() || w.Root() != p {
				return
			}
		}
		for _, child := range w.Children() {
			reset(child)
		}
	}
	reset(root)
}

// Distinguishes creation/capability failures from failures of native Show.
// Framework-owned menus and tooltips may retry unsupported alpha creation
// with an opaque configuration; native Show failures are not retried.
type popoverCreationError struct {
	error
}

func (e *popoverCreationError) Unwrap() error { return e.error }

// --- native resource lifecycle (belongs to the window) ---

func (p *popover) createPresentation(win Surface) error {
	if App == nil {
		return fmt.Errorf("popover: application is not created")
	}
	if host, ok := win.(interface{ rootState() *rootBase }); ok {
		p.app = host.rootState().app
	} else if app, ok := App.(*application); ok {
		p.app = app
	}
	p.owner = win
	p.presentationMode = requestedPresentation(p)
	if owner := surfaceCore(win); owner != nil {
		owner.ownPopover(p)
	}
	if widget := p.Widget(); widget != nil && widget.Root() != p {
		widget.base().attachRoot(p, widget)
	}
	// No style connection exists while native resources are absent. Content
	// may have been measured before the application changed its sheet.
	invalidateStyleSubtree(p.Widget())
	p.layoutDirty = true
	if err := p.updateNaturalSize(); err != nil {
		p.releasePresentation()
		return err
	}
	if p.destroyed {
		return fmt.Errorf("popover: destroyed during measurement")
	}

	presentation, source, backend, err := newPopoverPresentation(p, win)
	if err != nil {
		p.releasePresentation()
		return err
	}
	p.presentation = presentation
	p.surface, p.painter = source, backend
	p.dragControllersChanged()

	// Keep the anchor close policy separate from Surface resource ownership.
	p.watchAnchor()
	if app, ok := App.(*application); ok {
		p.hStyle = app.styleChanged.Connect(func() {
			invalidateStyleSubtree(p.Widget())
			p.measureAndSize()
			p.requestLayout()
		})
	}
	return nil
}

func (p *popover) releasePresentation() {
	if p.releasing {
		return
	}
	if p.framePainting || p.paintDepth != 0 || p.mutationDepth != 0 || p.lifecycleDepth != 0 {
		p.releasePending = true
		p.suspendFrames()
		return
	}
	p.releasePending = false
	p.releasing = true
	owner := surfaceCore(p.owner)
	if p.shared != nil {
		if p.destroyed || owner != nil && owner.destroyed {
			p.shared.destroy()
			p.shared = nil
		} else {
			p.shared.closeClient(p.shared.current)
		}
	}
	defer func() {
		p.releasing = false
		if owner != nil {
			owner.finishDestroy()
		}
	}()
	cancelTooltipHost(p)
	p.suspendFrames()
	p.frameRequester = nil
	p.lifecycle++
	p.surfaceEpoch++
	p.surface = nil
	wasVisible := p.visible
	target := p.target
	p.target = nil
	p.visible = false
	if owner := surfaceCore(p.owner); owner != nil {
		owner.removePopover(p)
	}
	syncRootMapping(p.Widget())
	p.resetInput()
	p.drag.destroy()
	if p.hUnmount != nil {
		p.hUnmount.Disconnect()
		p.hUnmount = nil
	}
	if p.hStyle != nil {
		p.hStyle.Disconnect()
		p.hStyle = nil
	}
	if wasVisible && p.modal {
		p.resignModalTarget()
	}
	if p.widget != nil && p.widget.Root() == p {
		p.widget.base().detachRoot(p.widget)
	}
	native := p.presentation
	p.presentation = nil
	p.painter = nil

	if owner := surfaceCore(p.owner); owner != nil {
		owner.disownPopover(p)
	}
	p.owner = nil
	p.positionValid = false
	p.placementSnapshotValid = false
	p.requestedSize = geometry.Size{}
	if native != nil {
		native.Destroy()
	}
	if p.destroyed {
		p.widget = nil
	}
	p.releasing = false
	if wasVisible {
		p.emitClosed(target)
	}
}

func (p *popover) finishRelease() {
	owner := surfaceCore(p.owner)
	defer func() {
		if owner != nil {
			owner.finishDestroy()
		}
	}()
	if p.releasePending && !p.framePainting && p.paintDepth == 0 && p.mutationDepth == 0 && p.lifecycleDepth == 0 {
		p.releasePresentation()
	}
}

// measureAndSize requests an intrinsic content size plus shadow allocation.
func (p *popover) measureAndSize() {
	p.layoutDirty = true
	// Hidden instances may retain native resources after their anchor unmounts
	// or changes Surface. Show resolves the next anchor before measuring them.
	if !p.visible || p.destroyed {
		return
	}
	if err := p.updateNaturalSize(); err != nil {
		log.Printf("goui: popup layout: %v", err)
	}
}

func (p *popover) updateNaturalSize() error {
	epoch, widget := p.lifecycle, p.Widget()
	placement, offset, adjust := p.placement, p.offset, p.autoAdjust
	anchor := p.currentAnchorGeometry()
	scale := anchor.scale
	if !(scale > 0) || !finitePopup(scale) {
		return fmt.Errorf("popover: invalid anchor zoom scale")
	}
	snapshot, err := p.queryPlacement()
	if err != nil {
		return err
	}
	previousScale, committed := p.contentScale, false
	p.contentScale = scale
	defer func() {
		if !committed {
			p.contentScale = previousScale
		}
	}()
	size := geometry.Size{Width: 1, Height: 1}
	if widget != nil {
		size = scaleSize(measureWidget(widget, layout.Unbounded()).Size, scale)
	}
	if !finitePopup(size.Width) || !finitePopup(size.Height) {
		return fmt.Errorf("popover: non-finite content size")
	}
	size.Width, size.Height = max(1, size.Width), max(1, size.Height)
	s := p.resolvedStyle()
	shadow, _ := s.Shadow()
	shadow = scaledPopoverShadow(shadow, scale)
	radius, _ := s.CornerRadius()
	shadowInsets := popoverInsets{}
	if p.transparent {
		shadowInsets = popoverShadowInsets(size, radius.Max()*scale, shadow)
	}
	if snapshot.constrained {
		limit, err := snapshot.bodyLimit()
		if err != nil {
			return err
		}
		if size.Width > limit.Width || size.Height > limit.Height {
			c := layout.Loose(limit)
			if widget != nil {
				size = scaleSize(measureWidget(widget, zoomConstraint(c, scale)).Size, scale)
			}
			if !finitePopup(size.Width) || !finitePopup(size.Height) {
				return fmt.Errorf("popover: non-finite constrained content size")
			}
			size = c.Clamp(geometry.Size{Width: max(1, size.Width), Height: max(1, size.Height)})
		}
	}
	insets := snapshot.resolveInsets(size, shadowInsets, p.modal)
	// Keep conservative natural shadow allocation during shrinking: negative
	// spread may erase the smaller mask, but must not cause a sizing oscillation.
	width, height := size.Width+insets.left+insets.right, size.Height+insets.top+insets.bottom
	if !validPopupRect(geometry.Rect(0, 0, width, height)) {
		return fmt.Errorf("popover: invalid surface size")
	}
	if p.lifecycle != epoch || p.destroyed || p.Widget() != widget {
		return fmt.Errorf("popover: released or content replaced during layout")
	}
	if p.placement != placement || p.offset != offset || p.autoAdjust != adjust {
		return fmt.Errorf("popover: placement changed during layout")
	}
	if p.currentAnchorGeometry() != anchor {
		return fmt.Errorf("popover: anchor geometry changed during layout")
	}
	if p.owner != nil {
		if win, ok := anchorSurface(p.anchor); !ok || win != p.owner {
			return fmt.Errorf("popover: anchor moved during layout")
		}
	}
	p.placementSnapshot, p.placementSnapshotValid, p.insets = snapshot, true, insets
	p.bodySize, p.shadowInsets = size, shadowInsets
	p.anchorGeometry, committed = anchor, true
	desired := geometry.Size{Width: width, Height: height}
	changed := p.requestedSize != desired
	p.requestedSize = desired // before SetSize: it may synchronously send SizeEvent
	if p.presentation != nil {
		// The platform's SizeEvent is authoritative: native surfaces have an
		// integer physical size, so their logical size can differ slightly from
		// the requested DIP size after DPI conversion. Keep the current actual
		// size until that event arrives. In particular, resizing to the same
		// physical dimensions may produce no event at all.
		if changed {
			p.presentation.SetSize(width, height)
		}
		if p.lifecycle != epoch || p.destroyed {
			return fmt.Errorf("popover: released during resize")
		}
		if p.placement != placement || p.offset != offset || p.autoAdjust != adjust {
			return fmt.Errorf("popover: placement changed during resize")
		}
		if changed && !p.preparing {
			if err := p.refreshClientSize(); err != nil {
				return err
			}
		}
		p.reposition()
	} else {
		// Before native creation these fields carry the requested size into
		// Platform.NewPopup. Creation's SizeEvent replaces them with the actual
		// client size.
		p.width, p.height = width, height
	}
	return nil
}

func (p *popover) queryPlacement() (popoverPlacementSnapshot, error) {
	return p.placementFor(p.currentAnchorGeometry())
}

func (p *popover) placementFor(anchor popoverAnchorGeometry) (popoverPlacementSnapshot, error) {
	origin, scale := anchor.origin, anchor.factor
	offset := geometry.Point{X: p.offset.X * scale, Y: p.offset.Y * scale}
	snapshot := popoverPlacementSnapshot{anchor: geometry.Rect(origin.X+offset.X, origin.Y+offset.Y, 0, 0), placement: p.placement}
	point := snapshot.anchor.Pos
	if snapshot.placement != PopoverPlacementManual && p.anchor != nil {
		snapshot.anchor = geometry.Rectangle{Pos: origin, Size: anchor.size}
		if p.anchorArea != nil {
			snapshot.anchor = scaleRectangle(*p.anchorArea, scale)
			snapshot.anchor.X += origin.X
			snapshot.anchor.Y += origin.Y
		}
		snapshot.offset = offset
		point = snapshot.anchor.Center()
	}
	if !finitePopup(point.X) || !finitePopup(point.Y) || !finitePopup(snapshot.anchor.X+snapshot.offset.X) || !finitePopup(snapshot.anchor.Y+snapshot.offset.Y) {
		return snapshot, fmt.Errorf("popover: non-finite anchor position")
	}
	if !p.autoAdjust {
		return snapshot, nil
	}
	var err error
	snapshot.workArea, err = presentationArea(p, point)
	if errors.Is(err, platform.ErrUnsupported) {
		if !p.workAreaUnsupportedLogged && (p.presentation != nil || p.requestedPresentation == PopoverPresentationNative) {
			log.Printf("goui: popup work area unsupported; using unconstrained placement")
			p.workAreaUnsupportedLogged = true
		}
		return snapshot, nil
	}
	if err != nil {
		return snapshot, fmt.Errorf("popover work area: %w", err)
	}
	if !validPopupRect(snapshot.workArea) {
		return snapshot, fmt.Errorf("popover work area: invalid rectangle: %w", platform.ErrUnavailable)
	}
	snapshot.constrained = true
	return snapshot, nil
}

func (p *popover) reposition() {
	// Late size notifications still update the observed size while hidden,
	// but only an active presentation may apply its placement snapshot.
	if p.presentation == nil || p.preparing || (!p.visible && !p.showing) {
		return
	}
	p.applyPosition()
}

func (p *popover) applyPosition() {
	if !p.placementSnapshotValid {
		return
	}
	pos := p.placementSnapshot.position(geometry.Size{Width: p.width, Height: p.height}, p.insets)
	if !p.positionValid || pos != p.requestedPosition {
		p.requestedPosition, p.positionValid = pos, true
		p.presentation.SetPosition(pos.X, pos.Y)
	}
}

// --- events / paint ---

func (p *popover) onEvent(event platform.Event) {
	if _, paint := event.(events.PaintEvent); paint {
		p.paintDepth++
		owner := surfaceCore(p.owner)
		defer func() {
			p.paintDepth--
			p.finishRelease()
			if owner != nil {
				owner.finishDestroy()
			}
		}()
	}
	if p.destroyed {
		return
	}
	switch e := event.(type) {
	case events.SizeEvent:
		p.width, p.height = e.Width, e.Height
		p.pixelWidth, p.pixelHeight = e.PixelWidth, e.PixelHeight
		p.reposition() // correct native rounding against the completed snapshot
		p.requestLayout()
	case events.PaintEvent:
		p.paintAt(e.FrameTime, p.paint)
	default:
		_ = p.DispatchEvent(event)
	}
}

func (p *popover) paint() {
	defer p.finishRelease()
	if p.painter == nil || p.destroyed || p.preparing {
		return
	}
	if !p.beginFrame() {
		return
	}
	defer p.endFrame()
	if !p.prepareContent() {
		return
	}
	frame := p.frameGeometry()
	p.drawSurfaceFrame(p.widget, frame.background, frame.border, frame.body, frame.safe, frame.shadow, nil)
}

func (p *popover) prepareContent() bool {
	p.widget = liveRoot(p.widget)
	laidOut := p.layoutDirty
	if laidOut && !p.layoutContent() {
		return false
	}
	if laidOut {
		p.refreshDragMotion(p)
	}
	if p.presentationMode == PopoverPresentationNative {
		refreshAnchoredPopovers(p)
	}
	if p.destroyed {
		return false
	}
	if tips := tooltipsFor(p); tips != nil && tips.host == p {
		tips.refresh(laidOut)
		if p.destroyed {
			return false
		}
	}
	return true
}

// layoutContent preserves the last completed native frame on a failed query.
func (p *popover) layoutContent() bool {
	if err := p.layoutPopup(); err != nil {
		log.Printf("goui: popup layout: %v", err)
		return false // retain the last completed native frame on query failure
	}
	return true
}

func (p *popover) layoutPopup() error {
	observation := p.observeLayout()
	defer observation.end()
	p.layoutDirty = false
	if err := p.updateNaturalSize(); err != nil {
		return err
	}
	if p.preparing {
		if err := p.refreshClientSize(); err != nil {
			return err
		}
	}
	epoch := p.lifecycle
	if p.widget != nil {
		body := scaleRectangle(p.bodyRect(), 1/p.widgetScale())
		measureWidget(p.widget, layout.Tight(body.Size))
		p.widget.Arrange(body)
	}
	if p.lifecycle != epoch || p.painter == nil || p.destroyed {
		return fmt.Errorf("popover: released during arrangement")
	}
	return nil
}

// RequestLayout satisfies Root: schedule a relayout of this host.
func (p *popover) RequestLayout() { p.requestLayout() }

func (p *popover) requestLayout() {
	p.rootBase.requestLayout(p.presentation)
}

func (p *popover) requestPaint() error {
	return p.rootBase.requestPaint(p.presentation)
}

// Popover dependencies follow anchor Roots, not the ownership of native
// resources. Scrolling can change origins even in a paint-only frame.
func refreshAnchoredPopovers(host Root) {
	owner := surfaceCore(host)
	if parent, ok := host.(*popover); ok {
		if !parent.Visible() {
			return
		}
		owner = surfaceCore(parent.owner)
	}
	if owner == nil || owner.destroyed {
		return
	}
	for _, popup := range slices.Clone(owner.popovers) {
		// Overlays refresh in drawing order, just before preparing their content.
		if !popup.Visible() || popup.presentationMode != PopoverPresentationNative ||
			popup.anchor == nil || popup.anchor.Root() != host || popup.layoutDirty {
			continue
		}
		if !popup.refreshAnchor() {
			popup.RequestLayout()
		}
	}
}

// refreshAnchor reuses the last measured body for position-only changes.
// A changed constraint or shadow allocation requires a normal layout.
func (p *popover) refreshAnchor() bool {
	anchor := p.currentAnchorGeometry()
	// An overlay's safe area can change without moving its anchor.
	checkArea := p.autoAdjust && p.presentationMode == PopoverPresentationOverlay
	if p.positionValid && anchor == p.anchorGeometry && !checkArea {
		return true
	}
	if anchor.scale != p.anchorGeometry.scale || anchor.factor != p.anchorGeometry.factor || anchor.size != p.anchorGeometry.size {
		return false
	}
	target := p.target
	snapshot, err := p.placementFor(anchor)
	if p.target != target {
		return true
	}
	if err != nil || snapshot.workArea.Size != p.placementSnapshot.workArea.Size ||
		snapshot.resolveInsets(p.bodySize, p.shadowInsets, p.modal) != p.insets {
		return false
	}
	p.anchorGeometry, p.placementSnapshot = anchor, snapshot
	old, wasValid := p.requestedPosition, p.positionValid
	p.reposition()
	if wasValid && p.target == target && p.Visible() && p.presentationMode == PopoverPresentationNative && old != p.requestedPosition {
		// Moving a native parent does not necessarily produce a paint event.
		refreshAnchoredPopovers(p)
	}
	return true
}

type popoverAnchorGeometry struct {
	origin        geometry.Point
	size          geometry.Size
	factor, scale float32
}

func (p *popover) currentAnchorGeometry() popoverAnchorGeometry {
	if p.anchor == nil {
		return popoverAnchorGeometry{factor: 1, scale: 1}
	}
	coords := widgetCoordinates(p.anchor)
	origin := coords.point()
	if p.fixedAnchor && p.visible {
		origin = p.anchorGeometry.origin
	} else if parent, ok := p.anchor.Root().(*popover); ok {
		origin = parent.toOwner(origin)
	}
	factor := float32(coords.factor())
	return popoverAnchorGeometry{origin, scaleSize(p.anchor.Rect().Size, factor), factor, anchorPopoverScale(p.anchor)}
}

// anchorSurface resolves the presentation host, following visible Popover owners.
func anchorSurface(anchor Widget) (Surface, bool) {
	seen := make(map[Root]bool)
	for anchor != nil {
		root := anchor.Root()
		if seen[root] {
			return nil, false
		}
		seen[root] = true
		if win, ok := anchor.Root().(Surface); ok {
			return win, true
		}
		parent, ok := anchor.Root().(*popover)
		if !ok || parent.destroyed || !parent.visible {
			return nil, false
		}
		anchor = parent.anchor
	}
	return nil, false
}

// absOrigin maps a widget's origin into its Root, including subtree scale.
// currentAnchorGeometry also accounts for the parent popover's owner position.
func absOrigin(w Widget) geometry.Point {
	if w == nil {
		return geometry.Point{}
	}
	return widgetCoordinates(w).point()
}

// Only conservative surface allocation lives here; the graphics backend owns
// the shadow mask. Keep its 3-sigma extent in sync with BoxShadow semantics.
type popoverInsets struct{ left, top, right, bottom float32 }

func popoverShadowInsets(size geometry.Size, radius float32, s style.Shadow) popoverInsets {
	if s.Color == nil || size.Width <= 0 || size.Height <= 0 {
		return popoverInsets{}
	}
	_, _, _, alpha := s.Color.RGBA()
	if alpha == 0 {
		return popoverInsets{}
	}
	for _, v := range []float32{size.Width, size.Height, radius, s.Offset.X, s.Offset.Y, s.BlurRadius, s.SpreadRadius, size.Width + 2*s.SpreadRadius, size.Height + 2*s.SpreadRadius, radius + s.SpreadRadius} {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return popoverInsets{}
		}
	}
	if size.Width+2*s.SpreadRadius <= 0 || size.Height+2*s.SpreadRadius <= 0 {
		return popoverInsets{}
	}
	blur := float32(0)
	if s.BlurRadius > 0 {
		blur = max(.5, s.BlurRadius)
	}
	extent := 1.5*blur + s.SpreadRadius
	pad := func(v float32) float32 { return float32(math.Ceil(float64(max(0, v) + 1))) }
	insets := popoverInsets{pad(extent - s.Offset.X), pad(extent - s.Offset.Y), pad(extent + s.Offset.X), pad(extent + s.Offset.Y)}
	if math.IsInf(float64(size.Width+insets.left+insets.right), 0) || math.IsInf(float64(size.Height+insets.top+insets.bottom), 0) {
		return popoverInsets{}
	}
	return insets
}

// One solve uses one owner-local snapshot. No native objects or widgets are
// retained here; rounded SizeEvents can reuse it without another display query.
type popoverPlacementSnapshot struct {
	anchor      geometry.Rectangle
	placement   PopoverPlacement
	workArea    geometry.Rectangle
	constrained bool
	offset      geometry.Point
	anchorSide  int8 // resolved side for modeless surfaces that exclude anchor shadow
}

func finitePopup(v float32) bool { return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) }

func validPopupRect(r geometry.Rectangle) bool {
	return r.Width > 0 && r.Height > 0 && finitePopup(r.X) && finitePopup(r.Y) &&
		finitePopup(r.Width) && finitePopup(r.Height) && finitePopup(r.X+r.Width) && finitePopup(r.Y+r.Height)
}

func (s popoverPlacementSnapshot) bodyLimit() (geometry.Size, error) {
	size := s.workArea.Size
	if !finitePopup(size.Width) || !finitePopup(size.Height) || size.Width < 1 || size.Height < 1 {
		return geometry.Size{}, fmt.Errorf("popover: work area leaves no usable body")
	}
	return size, nil
}

func (s *popoverPlacementSnapshot) resolveInsets(body geometry.Size, insets popoverInsets, modal bool) popoverInsets {
	if !modal && (s.placement == PopoverPlacementTop || s.placement == PopoverPlacementBottom) {
		insets = s.trimAnchorShadow(body, insets)
	}
	return s.trimWorkAreaShadow(body, insets)
}

// Keep modeless decoration out of the actual anchor, even when Offset
// leaves a gap. Freeze the chosen side across native size rounding.
func (s *popoverPlacementSnapshot) trimAnchorShadow(body geometry.Size, insets popoverInsets) popoverInsets {
	origin := s.bodyPosition(body)
	a := s.anchor
	if origin.Y >= a.Y+a.Height {
		if origin.Y == a.Y+s.offset.Y+a.Height {
			s.anchorSide = 1
		}
		insets.top = min(insets.top, origin.Y-(a.Y+a.Height))
	} else if origin.Y+body.Height <= a.Y {
		if origin.Y == a.Y+s.offset.Y-body.Height {
			s.anchorSide = -1
		}
		insets.bottom = min(insets.bottom, a.Y-(origin.Y+body.Height))
	}
	return insets
}

// trimWorkAreaShadow allocates only decoration that fits around the resolved
// body. It cannot move or shrink content, and keeps invisible shadow pixels
// from occupying native input space beyond the work area.
func (s popoverPlacementSnapshot) trimWorkAreaShadow(body geometry.Size, insets popoverInsets) popoverInsets {
	if !s.constrained {
		return insets
	}
	origin := s.bodyPosition(body)
	x, y := origin.X, origin.Y
	a := s.workArea
	insets.left = min(insets.left, max(0, x-a.X))
	insets.top = min(insets.top, max(0, y-a.Y))
	insets.right = min(insets.right, max(0, a.X+a.Width-x-body.Width))
	insets.bottom = min(insets.bottom, max(0, a.Y+a.Height-y-body.Height))
	return insets
}

// position returns the full surface origin. Alignment is against the body,
// as is containment. Oversized actual native bodies anchor at the
// workarea origin rather than generating resize feedback loops.
func (s popoverPlacementSnapshot) position(surface geometry.Size, insets popoverInsets) geometry.Point {
	body := geometry.Size{Width: max(0, surface.Width-insets.left-insets.right), Height: max(0, surface.Height-insets.top-insets.bottom)}
	origin := s.bodyPosition(body)
	return geometry.Point{X: origin.X - insets.left, Y: origin.Y - insets.top}
}

func (s popoverPlacementSnapshot) bodyPosition(body geometry.Size) geometry.Point {
	a := s.anchor.Translate(s.offset)
	preferred := a.Pos
	area := s.workArea
	choose := func(first, second, start, extent, size float32, reverse bool) float32 {
		if s.anchorSide > 0 {
			return first
		}
		if s.anchorSide < 0 {
			return second
		}
		if reverse {
			first, second = second, first
		}
		if !s.constrained {
			return first
		}
		visible := func(x float32) float32 { return max(0, min(x+size, start+extent)-max(x, start)) }
		if (first < start || first+size > start+extent) && visible(second) > visible(first) {
			return second
		}
		return first
	}
	switch s.placement {
	case PopoverPlacementRight, PopoverPlacementLeft:
		preferred.X = choose(a.X+a.Width, a.X-body.Width, area.X, area.Width, body.Width, s.placement == PopoverPlacementLeft)
	case PopoverPlacementTop, PopoverPlacementBottom:
		preferred.Y = choose(a.Y+a.Height, a.Y-body.Height, area.Y, area.Height, body.Height, s.placement == PopoverPlacementTop)
		if s.constrained && (preferred.X < area.X || preferred.X+body.Width > area.X+area.Width) {
			if other := a.X + a.Width - body.Width; other >= area.X && other+body.Width <= area.X+area.Width {
				preferred.X = other
			}
		}
	}
	if !s.constrained {
		return preferred
	}
	return geometry.Point{
		X: min(max(preferred.X, area.X), max(area.X, area.X+area.Width-body.Width)),
		Y: min(max(preferred.Y, area.Y), max(area.Y, area.Y+area.Height-body.Height)),
	}
}

func (p *popover) prepareShow() error {
	for range 8 {
		if err := p.layoutPopup(); err != nil {
			return err
		}
		if p.layoutDirty {
			continue
		}
		// Moving a reused popup to another display can change its native scale.
		// Finish that hidden move, observe the new target, and reapply the DIP
		// size at the new scale before considering the presentation prepared.
		logical := geometry.Size{Width: p.width, Height: p.height}
		pixels := geometry.Size{Width: p.pixelWidth, Height: p.pixelHeight}
		p.applyPosition()
		if err := p.refreshClientSize(); err != nil {
			return err
		}
		if logical != (geometry.Size{Width: p.width, Height: p.height}) || pixels != (geometry.Size{Width: p.pixelWidth, Height: p.pixelHeight}) {
			p.layoutDirty = true
			if pixels.Width/logical.Width != p.frameScale() {
				p.requestedSize = geometry.Size{}
			}
		}
		if !p.layoutDirty {
			return nil
		}
	}
	return fmt.Errorf("popover: layout did not settle before Show")
}

func (p *popover) refreshClientSize() error {
	native, epoch := p.presentation, p.lifecycle
	if native == nil {
		return fmt.Errorf("popover: no native surface for size query")
	}
	logical, pixels, err := native.ClientSize()
	if err != nil {
		return fmt.Errorf("popover client size: %w", err)
	}
	if p.destroyed || p.lifecycle != epoch || p.presentation != native {
		return fmt.Errorf("popover: released during size query")
	}
	if !validPopupRect(geometry.Rectangle{Size: logical}) || !validPopupRect(geometry.Rectangle{Size: pixels}) {
		return fmt.Errorf("popover: invalid native client size")
	}
	p.width, p.height = logical.Width, logical.Height
	p.pixelWidth, p.pixelHeight = pixels.Width, pixels.Height
	return nil
}

func (p *popover) emitClosed(target *popoverTarget) {
	p.hiding = false
	p.closed.Emit()
	if target != nil {
		target.closed.Emit()
	}
}

// SetAnchor configures a new occurrence without allocating native resources.
func (p *popover) SetAnchor(anchor Widget) {
	if p.destroyed || p.anchor == anchor {
		return
	}
	if p.hUnmount != nil {
		p.hUnmount.Disconnect()
		p.hUnmount = nil
	}
	p.anchor = anchor
	p.anchorArea = nil
	p.positionValid = false
	p.placementSnapshotValid = false
	p.layoutDirty = true
	p.watchAnchor()
	p.Hide()
}

func (p *popover) watchAnchor() {
	if p.hUnmount == nil && p.anchor != nil && !p.destroyed {
		p.hUnmount = p.anchor.ConnectUnmount(p.Hide)
	}
}

func (p *popover) transitioning() bool {
	return p.showing || p.hiding || p.releasing || p.framePainting || p.paintDepth != 0 || p.mutationDepth != 0 || p.lifecycleDepth != 0 || p.shared != nil && p.shared.transitioning
}
