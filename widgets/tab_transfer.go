package widgets

import (
	"fmt"
	"slices"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
)

// TabTransferRequest lets an adapter coordinate ownership before a page move.
// Inputs are read-only. Set Handled and Err to reject or provide coordinated
// handling; Commit performs the ordinary move once without emitting another
// request. The request is valid only during this synchronous notification.
type TabTransferRequest struct {
	Source, Target *TabView
	Page           *TabPage
	Index          int
	Handled        bool
	Err            error
	commit         func() error
	called         bool
}

func (r *TabTransferRequest) Commit() error {
	if r == nil || r.commit == nil || r.called {
		return fmt.Errorf("widgets: inactive tab transfer request")
	}
	r.called, r.Handled = true, true
	r.Err = r.commit()
	return r.Err
}

// ConnectTransferRequest is queried on the source, then on an unhandled
// destination. A declarative adapter can reject mixed ownership or wrap Commit
// in its own coordination transaction. Ordinary imperative views need no handler.
func (v *TabView) ConnectTransferRequest(fn func(*TabTransferRequest)) signal.Handle {
	return v.transferRequest.Connect(func(r *TabTransferRequest) {
		if !v.Destroyed() && !r.Handled {
			fn(r)
		}
	})
}

// TransferPage moves the retained page and its child to target, selecting it
// there. index is an insertion position in [0, len(target.Pages())]. Moving
// within this view instead uses MovePage's final-index and selection rules.
//
// Cross-view transfer unmounts and mounts the page normally, preserving its
// widget objects, not host-bound focus, gestures or rendering resources. It
// never sends CloseRequest or closes an empty source window. Page/selection
// notifications run after both views are consistent. Reentrant page mutations
// during lifecycle callbacks are ignored; destroying a host still takes effect.
// On ordinary failure the live source retains the original page and selection.
// A page explicitly destroyed by a callback is never restored.
//
// Declarative pages also require their UI ownership records to be transferred;
// callers must not use this method to bypass the declaration coordinator.
func (v *TabView) TransferPage(page *TabPage, target *TabView, index int) error {
	if v == nil || target == nil || page == nil || v.Destroyed() || target.Destroyed() || page.Destroyed() ||
		v.transferring || target.transferring || v.requestingTransfer || target.requestingTransfer || page.transferring || page.view != v || page.Parent() != v {
		return fmt.Errorf("widgets: tab transfer source or target is unavailable")
	}
	v.requestingTransfer, target.requestingTransfer = true, true
	defer func() { v.requestingTransfer, target.requestingTransfer = false, false }()
	request := &TabTransferRequest{Source: v, Target: target, Page: page, Index: index,
		commit: func() error { return v.transferPage(page, target, index) }}
	defer func() { request.commit = nil }()
	v.transferRequest.Emit(request)
	if !request.Handled && target != v {
		target.transferRequest.Emit(request)
	}
	if !request.Handled {
		return request.Commit()
	}
	if request.Err == nil && !request.called {
		return fmt.Errorf("widgets: handled tab transfer was not committed")
	}
	return request.Err
}

func (v *TabView) transferPage(page *TabPage, target *TabView, index int) error {
	if v == nil || target == nil || page == nil || v.Destroyed() || target.Destroyed() || page.Destroyed() ||
		v.transferring || target.transferring || page.transferring || page.view != v || page.Parent() != v {
		return fmt.Errorf("widgets: tab transfer source or target is unavailable")
	}
	if target == v {
		if index < 0 || index >= len(v.Pages()) {
			return fmt.Errorf("widgets: invalid tab reorder index %d", index)
		}
		v.MovePage(page, index)
		return nil
	}
	if index < 0 || index > len(target.Pages()) {
		return fmt.Errorf("widgets: invalid tab insertion index %d", index)
	}
	for ancestor := gui.Widget(target); ancestor != nil; ancestor = ancestor.Parent() {
		if ancestor == page {
			return fmt.Errorf("widgets: cannot transfer a tab into its own subtree")
		}
	}
	pages := v.Pages()
	from := slices.Index(pages, page)
	if from < 0 {
		return fmt.Errorf("widgets: tab is no longer in source")
	}
	previousSource, previousTarget := v.current, target.current
	next := previousSource
	if next == page {
		next = nil
		if from+1 < len(pages) {
			next = pages[from+1]
		} else if from > 0 {
			next = pages[from-1]
		}
	}
	v.transferring, target.transferring, page.transferring = true, true, true
	defer func() { v.transferring, target.transferring, page.transferring = false, false, false }()
	page.view = nil
	v.WidgetBase.RemoveChild(page)
	if !page.Destroyed() && page.Parent() == nil && !v.Destroyed() && !target.Destroyed() {
		page.view = target
		target.WidgetBase.AddChild(target, page)
		if page.Parent() == target && !page.Destroyed() && !target.Destroyed() {
			if index < len(target.Pages())-1 {
				target.WidgetBase.MoveChildBefore(page, target.Pages()[index])
			}
			v.selectAfterTransfer(next)
			target.selectAfterTransfer(page)
		}
	}
	committed := !page.Destroyed() && !target.Destroyed() && page.Parent() == target && page.view == target
	if !committed {
		// Do not resurrect objects destroyed by application callbacks, or take
		// a page back from an unrelated parent installed by application code.
		page.view = nil
		if !page.Destroyed() && !v.Destroyed() && page.Parent() == nil {
			page.view = v
			v.WidgetBase.AddChild(v, page)
			if page.Parent() == v && !page.Destroyed() {
				remaining := v.Pages()
				if from < len(remaining)-1 {
					v.WidgetBase.MoveChildBefore(page, remaining[from])
				}
			} else {
				page.view = nil
			}
		}
		v.selectAfterTransfer(previousSource)
		target.selectAfterTransfer(previousTarget)
	}
	// Notifications may now mutate either view, but not re-transfer this page
	// until this call returns. Recheck selection/lifetime after every emission.
	v.transferring, target.transferring = false, false
	v.notifyTransfer(previousSource)
	target.notifyTransfer(previousTarget)
	if !committed {
		return fmt.Errorf("widgets: tab transfer invalidated by lifecycle callback")
	}
	return nil
}

func (v *TabView) selectAfterTransfer(preferred *TabPage) {
	if v.Destroyed() {
		v.current = nil
		return
	}
	pages := v.Pages()
	if !slices.Contains(pages, preferred) {
		preferred = nil
		if len(pages) > 0 {
			preferred = pages[0]
		}
	}
	v.current = preferred
	for _, page := range pages {
		if v.Destroyed() {
			v.current = nil
			return
		}
		page.SetVisible(page == preferred)
	}
}

func (v *TabView) notifyTransfer(previous *TabPage) {
	if v.Destroyed() {
		return
	}
	current := v.current
	v.changed.Emit()
	if !v.Destroyed() && current != previous && v.current == current {
		v.selected.Emit(current)
	}
}

const tabTransferFormat = "goui.widgets.tab-page"

// tabTransferDrag belongs to one native session, not to an application-wide
// page registry. The source view retains its page until a successful Drop.
type tabTransferDrag struct {
	page                      *TabPage
	view                      *TabView
	source                    *gui.DragSource
	target                    *TabBar
	started, ended, committed bool
	window                    gui.Window
	hotspot                   geometry.Point
}

// SetTransferable opts this bar into native cross-TabView Move. Starting a
// transfer additionally requires Reorderable; receiving does not. Both bars
// must opt in. A sole remaining page may move to another bar, but an unaccepted
// release never requests a new window. This does not enable automatic window
// creation; the application handles ConnectDetachRequest.
func (b *TabBar) SetTransferable(value bool) {
	if b.transferable == value {
		return
	}
	b.transferable = value
	if b.dropTarget == nil && value {
		t := gui.NewDropTarget(gui.LocalFormat(tabTransferFormat))
		t.SetActions(gui.DragMove)
		t.ConnectEnter(b.moveIncoming)
		t.ConnectMotion(b.moveIncoming)
		t.ConnectLeave(b.clearIncoming)
		t.ConnectError(func(err error) { b.transferError.Emit(err) })
		t.ConnectDrop(b.dropIncoming)
		b.dropTarget = t
		b.AddEventController(t)
	}
	if b.dropTarget != nil {
		b.dropTarget.SetEnabled(value)
	}
	if !value {
		b.cancelDetach()
		b.clearIncoming()
		if b.nativeDrag != nil {
			b.nativeDrag.source.Cancel()
		}
	}
}

// ConnectTransferError reports rendering/native startup or transfer failures.
// Cancellation and an unaccepted release are not errors.
func (b *TabBar) ConnectTransferError(fn func(error)) signal.Handle {
	return b.transferError.Connect(fn)
}

func (b *TabBar) handoff(page *TabPage, gesture *gui.DragEventController, point geometry.Point) bool {
	viewport := b.viewport.Rect()
	if !b.transferable || b.view == nil || b.dragPage != page || b.nativeDrag != nil ||
		(point.X >= viewport.X && point.X <= viewport.X+viewport.Width && point.Y >= viewport.Y && point.Y <= viewport.Y+viewport.Height) {
		return false
	}
	item := b.items[page]
	bitmap, err := gui.RenderWidget(item, 0)
	if err != nil {
		b.cancelDrag()
		b.transferError.Emit(err)
		return true
	}
	run := &tabTransferDrag{page: page, view: b.view, source: gui.NewDragSource(),
		window: b.Window(), hotspot: geometry.Point{X: b.grabX, Y: b.grabY}}
	run.source.SetActions(gui.DragMove)
	if len(b.view.Pages()) > 1 {
		run.source.SetFeedback(gui.DragFeedback{NeutralOutsideTargets: true, DisableReturnAnimation: true})
	}
	run.source.ConnectBegin(func() {
		run.started = true
		b.syncDragVisibility()
	})
	run.source.ConnectEnd(func(result gui.DragResult) {
		run.ended = true
		if run.target != nil && run.target.incoming == run {
			run.target.clearIncoming()
		}
		if b.nativeDrag == run {
			b.nativeDrag = nil
		}
		if result.Err != nil {
			b.syncDragVisibility()
			b.transferError.Emit(result.Err)
			return
		}
		b.requestDetach(run, result)
		b.syncDragVisibility()
	})
	b.nativeDrag = run
	data := new(gui.DragData)
	data.SetLocal(tabTransferFormat, run)
	// Restore the source's ordinary layout before entering a possibly nested
	// native loop. Only a successful target may alter canonical page order.
	b.stopDrag()
	if err := run.source.Begin(gesture, data, gui.DragPreview{Image: bitmap, Hotspot: run.hotspot}); err != nil {
		run.ended = true
		if b.nativeDrag == run {
			b.nativeDrag = nil
		}
		b.syncDragVisibility()
		b.transferError.Emit(err)
	}
	return true
}

func (b *TabBar) validIncoming(run *tabTransferDrag) bool {
	return run != nil && !run.ended && !run.committed && b.transferable && b.view != nil &&
		!b.Destroyed() && !b.view.Destroyed() && !run.view.Destroyed() && !run.page.Destroyed() &&
		run.page.view == run.view && run.page.Parent() == run.view && (run.view != b.view || b.reorderable)
}

func (b *TabBar) moveIncoming(e *gui.DragMotion) {
	value, _ := e.Local(tabTransferFormat)
	run, _ := value.(*tabTransferDrag)
	if !b.validIncoming(run) {
		e.Action = 0
		b.clearIncoming()
		return
	}
	b.incoming, run.target, b.pointer = run, b, e.Position
	b.previewMotion = true
	b.syncDragVisibility()
	// The extra slot participates in normal equal-width/overflow allocation.
	// Refresh it now so Drop uses current geometry even before the next frame.
	b.RequestLayout()
	b.Arrange(b.Rect())
	e.Action = gui.DragMove
	b.updateFrames()
	b.viewport.RequestPaint()
}

func (b *TabBar) incomingIndex(point geometry.Point) int {
	index, _ := b.incomingSlot(point)
	return index
}

// incomingSlot returns a final insertion index and its content-space boundary.
// Canonical slots are stable during the slide animation. A source-owned page
// retains its canonical hit-test slot but is counted only once in final order;
// the visual gap replaces that page rather than adding another empty slot.
func (b *TabBar) incomingSlot(point geometry.Point) (int, float32) {
	// Arrange has already allocated arrow space, but not moved the viewport.
	x := point.X - (b.Rect().Width-b.viewportWidth)/2 + b.scroll
	position := float32(0)
	index := 0
	for _, page := range b.viewPages() {
		item := b.items[page]
		if item == nil {
			continue
		}
		if x < position+item.width/2 {
			return index, float32(index) * (b.tabWidth + tabSpacing)
		}
		position += item.width + tabSpacing
		if b.incoming == nil || page != b.incoming.page {
			index++
		}
	}
	return index, float32(index) * (b.tabWidth + tabSpacing)
}

func (b *TabBar) dropIncoming(e *gui.DropRequest) {
	value, _ := e.Data.Local(tabTransferFormat)
	run, _ := value.(*tabTransferDrag)
	if !b.validIncoming(run) || e.Action != gui.DragMove {
		b.clearIncoming()
		return
	}
	b.incoming = run
	index := b.incomingIndex(e.Position) // never trust an earlier motion's slot
	if err := run.view.TransferPage(run.page, b.view, index); err != nil {
		b.clearIncoming()
		b.transferError.Emit(err)
		return
	}
	run.committed = true
	b.clearIncoming()
	e.Accepted = true
}

func (b *TabBar) clearIncoming() {
	if b.incoming == nil {
		return
	}
	if b.incoming.target == b {
		b.incoming.target = nil
	}
	b.incoming = nil
	b.previewMotion = true
	b.syncDragVisibility()
	b.RequestLayout()
	if !b.Destroyed() {
		b.Arrange(b.Rect())
	}
	b.viewport.RequestPaint()
	b.updateFrames()
}

func (b *TabBar) updateIncomingSlot() {
	if !b.validIncoming(b.incoming) {
		return
	}
	index := b.incomingIndex(b.pointer)
	if index != b.incomingAt {
		b.incomingAt = index
		b.previewMotion = true
	}
}

func (b *TabBar) slotCount() int {
	count := len(b.items)
	if b.validIncoming(b.incoming) && b.incoming.view != b.view {
		count++
	}
	return count
}

func (b *TabBar) syncDragVisibility() {
	if b.Destroyed() {
		return
	}
	for page, item := range b.items {
		hidden := b.nativeDrag != nil && b.nativeDrag.started && !b.nativeDrag.ended &&
			!b.nativeDrag.committed && b.nativeDrag.page == page
		hidden = hidden || (b.validIncoming(b.incoming) && b.incoming.page == page)
		hidden = hidden || (b.pendingDetach != nil && b.pendingDetach.valid() && b.pendingDetach.Page == page)
		if hidden && item.Visible() {
			// WidgetBase deliberately measures invisible children as zero.
			// Preserve the source's intrinsic height before hiding its subtree.
			item.reservedHeight = item.Measure(layout.Unbounded()).Height
		}
		item.SetVisible(!hidden)
		if b.Destroyed() {
			return
		}
	}
	b.RequestPaint()
}
