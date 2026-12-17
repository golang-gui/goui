package widgets

import (
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/internal/resource"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/style"
)

// TabBar presents a TabView without owning its pages. Its viewport and scroll
// position are independent, so several bars may present the same view.
type TabBar struct {
	gui.WidgetBase
	view                                *TabView
	connections                         signal.Handles
	items                               map[*TabPage]*tabItem
	viewport                            *tabViewport
	previous, next                      *tabArrowSlot
	touchPan                            *tabTouchPan
	reorderable                         bool
	minTabWidth, maxTabWidth            float32
	tabWidth                            float32
	overflow                            bool
	scroll, contentWidth, viewportWidth float32
	reveal                              bool
	lastCurrent                         *TabPage
	dragPage                            *TabPage
	lifted                              *TabPage // drawn last through drag and settling
	dragOrder                           []*TabPage
	insertAt                            int
	pointer                             geometry.Point // bar-local, independent of moving children
	grabX                               float32
	grabY                               float32
	frameHandle                         signal.Handle
	lastTick                            time.Time
	transferable                        bool
	dropTarget                          *gui.DropTarget
	nativeDrag, incoming                *tabTransferDrag
	transferError                       signal.Signal1[error]
	detachRequest                       signal.Signal2[*TabDetachRequest, *bool]
	pendingDetach                       *TabDetachRequest
	incomingAt                          int
	previewMotion                       bool // retain animation while a vacated gap closes
	contextMenu                         *gui.PopoverMenu
	contextMenuQuery                    signal.Signal3[*TabPage, *gui.MenuModel, uint64]
	menuPage                            *TabPage
	menuGeneration                      uint64
	contextMenuError                    signal.Signal1[error]
}

func NewTabBar() *TabBar {
	b := &TabBar{items: make(map[*TabPage]*tabItem), minTabWidth: defaultMinTabWidth, maxTabWidth: defaultMaxTabWidth}
	b.viewport = &tabViewport{bar: b}
	b.viewport.SetLayoutManager(&tabStripLayout{bar: b})
	b.previous = tabArrow(-1, b)
	b.next = tabArrow(1, b)
	b.WidgetBase.AddChild(b, b.previous)
	b.WidgetBase.AddChild(b, b.viewport)
	b.WidgetBase.AddChild(b, b.next)
	b.SetLayoutManager(&tabBarLayout{bar: b})
	b.ConnectUnmount(func() {
		b.closeContextMenu()
		b.cancelDetach()
		if b.nativeDrag != nil {
			b.nativeDrag.source.Cancel()
		}
		b.clearIncoming()
		b.stopDrag()
		b.disconnect()
		if b.frameHandle != nil {
			b.frameHandle.Disconnect()
			b.frameHandle = nil
		}
	})
	b.ConnectMount(func() { b.connect() })
	key := gui.NewKeyEventController()
	key.SetPhase(gui.PhaseBubble)
	key.ConnectKeyDown(b.onKey)
	b.AddEventController(key)
	return b
}

// Only actual tabs and buttons consume wheel input. The bar and viewport stay
// passive so HeaderBar can classify their unoccupied area as Caption.
func (b *TabBar) addWheel(widget gui.Widget) {
	wheel := gui.NewWheelEventController()
	wheel.ConnectScroll(func(ctx gui.EventContext, e gui.WheelInfo) {
		delta := e.DeltaX
		if delta == 0 {
			delta = e.DeltaY
		}
		if delta == 0 || b.contentWidth <= b.viewportWidth {
			return
		}
		ctx.StopPropagation()
		if e.Mode == events.WheelDeltaLine {
			delta *= 32
		}
		b.setScroll(b.scroll + delta)
	})
	widget.AddEventController(wheel)
}

// Each arrow has its own viewport when the strip is narrower than two
// buttons. The actual Button keeps its input, focus and semantics.
type tabArrowSlot struct {
	gui.WidgetBase
	button *gui.Button
}

func (*tabArrowSlot) ClipMode() gui.ClipMode { return gui.ClipChildren }

func tabArrow(direction int, bar *TabBar) *tabArrowSlot {
	button := gui.NewButton()
	button.SetPadding(geometry.Insets{})
	button.SetMinSize(geometry.Size{Width: tabButtonWidth, Height: tabButtonWidth})
	button.SetMaxSize(geometry.Size{Width: tabButtonWidth})
	button.SetStyleName("tab-scroll-button")
	glyph := &tabGlyph{direction: direction}
	glyph.SetMinSize(geometry.Size{Width: 16, Height: 16})
	glyph.SetStyleName("tab-scroll-button-text")
	button.SetChild(glyph)
	button.ConnectClicked(func() { bar.scrollByTab(direction) })
	bar.addWheel(button)
	slot := &tabArrowSlot{button: button}
	slot.SetLayoutManager(layout.NewFillLayout())
	slot.SetVisible(false)
	slot.AddChild(slot, button)
	return slot
}

func (b *TabBar) View() *TabView { return b.view }
func (b *TabBar) SetView(view *TabView) {
	if b.view == view {
		return
	}
	if view != nil && b.Root() != nil && view.Root() != nil && b.Root() != view.Root() {
		return
	}
	b.closeContextMenu()
	b.cancelDetach()
	if b.nativeDrag != nil {
		b.nativeDrag.source.Cancel()
	}
	b.clearIncoming()
	b.stopDrag()
	b.disconnect()
	b.view = view
	b.lastCurrent = nil
	b.reveal = true
	b.connect()
	b.syncItems()
}
func (b *TabBar) Reorderable() bool { return b.reorderable }

// TabWidthRange returns the configured equal-tab width limits in DIP.
// The effective limits also reserve room for icons, close buttons and padding.
func (b *TabBar) TabWidthRange() (minWidth, maxWidth float32) {
	return b.minTabWidth, b.maxTabWidth
}

// SetTabWidthRange sets equal-tab width limits in DIP (defaults: 112, 240).
// Tabs shrink together from maxWidth to minWidth, then scroll. Equal limits
// disable shrinking. Non-positive or non-finite values restore that limit's
// default; a maximum below the minimum is raised to the minimum.
func (b *TabBar) SetTabWidthRange(minWidth, maxWidth float32) {
	if minWidth <= 0 || math.IsNaN(float64(minWidth)) || math.IsInf(float64(minWidth), 0) {
		minWidth = defaultMinTabWidth
	}
	if maxWidth <= 0 || math.IsNaN(float64(maxWidth)) || math.IsInf(float64(maxWidth), 0) {
		maxWidth = defaultMaxTabWidth
	}
	maxWidth = max(minWidth, maxWidth)
	if b.minTabWidth == minWidth && b.maxTabWidth == maxWidth {
		return
	}
	b.stopDrag()
	b.minTabWidth, b.maxTabWidth = minWidth, maxWidth
	b.reveal = true
	b.viewport.RequestLayout()
}

func (b *TabBar) effectiveTabWidthRange() (float32, float32) {
	minimum := b.minTabWidth
	pages := b.viewPages()
	if b.validIncoming(b.incoming) && b.incoming.view != b.view {
		pages = append(pages, b.incoming.page)
	}
	for _, page := range pages {
		floor := float32(20) // body horizontal padding
		if page.icon != nil {
			floor += 16 + 6
		}
		if page.closable {
			floor += 24 + 4
		}
		minimum = max(minimum, floor)
	}
	return minimum, max(minimum, b.maxTabWidth)
}

func (b *TabBar) SetReorderable(value bool) {
	if b.reorderable == value {
		return
	}
	b.reorderable = value
	if !value {
		b.stopDrag()
	}
}
func (b *TabBar) connect() {
	if b.view == nil {
		return
	}
	if b.Root() != nil && b.view.Root() != nil && b.view.Root() != b.Root() {
		b.SetView(nil)
		return
	}
	if len(b.connections) != 0 {
		return
	}
	b.connections = signal.Handles{
		b.view.changed.Connect(b.syncItems),
		b.view.metadata.Connect(func(page *TabPage) {
			if item := b.items[page]; item != nil {
				item.updateMetadata()
				b.RequestLayout()
			}
		}),
		b.view.ConnectUnmount(func() { b.SetView(nil) }),
		b.view.ConnectMount(func() { b.connect() }),
	}
}
func (b *TabBar) disconnect() { b.connections.Disconnect(); b.connections = nil }

func (b *TabBar) syncItems() {
	var pages []*TabPage
	if b.view != nil {
		pages = b.view.Pages()
	}
	if b.menuPage != nil && !slices.Contains(pages, b.menuPage) {
		b.closeContextMenu()
	}
	if b.dragPage != nil && !slices.Equal(pages, b.dragOrder) {
		b.stopDrag()
	}
	if b.lifted != nil && !slices.Contains(pages, b.lifted) {
		b.stopDrag()
	}
	for page, item := range b.items {
		if !slices.Contains(pages, page) {
			b.viewport.WidgetBase.RemoveChild(item)
			delete(b.items, page)
		}
	}
	var previous gui.Widget
	for _, page := range pages {
		item := b.items[page]
		if item == nil {
			item = newTabItem(b, page)
			b.items[page] = item
			b.viewport.WidgetBase.AddChild(b.viewport, item)
		}
		item.updateSelection()
		b.viewport.WidgetBase.MoveChildAfter(item, previous)
		previous = item
	}
	b.raiseLifted()
	b.syncDragVisibility()
	var current *TabPage
	if b.view != nil {
		current = b.view.Current()
	}
	if current != b.lastCurrent {
		b.reveal = true
		b.lastCurrent = current
	}
	b.RequestLayout()
}

func (b *TabBar) Paint(p gui.Painter) {
	paintStyledBox(b, p, geometry.Rect(0, 0, b.Rect().Width, b.Rect().Height), "tab-bar", "", style.Normal)
}
func (b *TabBar) Snapshot() gui.WidgetInfo {
	info := b.WidgetBase.Snapshot()
	info.Role = RoleTabBar
	info.Children = nil
	if b.overflow {
		info.Children = append(info.Children, b.previous.button.Snapshot())
	}
	// Preserve the snapshot's back-to-front contract while a tab is raised.
	// Canonical page order remains available from TabView's page subtree.
	for _, item := range b.viewport.Children() {
		info.Children = append(info.Children, item.Snapshot())
	}
	if b.overflow {
		info.Children = append(info.Children, b.next.button.Snapshot())
	}
	return info
}

func (b *TabBar) setScroll(value float32) {
	value = max(0, min(value, max(0, b.contentWidth-b.viewportWidth)))
	if !math.IsNaN(float64(value)) && b.scroll != value {
		b.scroll = value
		b.RequestLayout()
	}
}
func (b *TabBar) scrollByTab(direction int) {
	if direction < 0 {
		candidate := float32(0)
		for _, page := range b.viewPages() {
			child := b.items[page]
			if x := child.Rect().X + b.scroll; x < b.scroll-1 {
				candidate = x
			}
		}
		b.setScroll(candidate)
	} else {
		candidate := b.contentWidth
		for _, page := range b.viewPages() {
			child := b.items[page]
			if x := child.Rect().X + child.Rect().Width + b.scroll; x > b.scroll+b.viewportWidth+1 {
				candidate = x - b.viewportWidth
				break
			}
		}
		b.setScroll(candidate)
	}
}
func (b *TabBar) onKey(ctx gui.EventContext, e events.KeyEvent) {
	if e.Key == events.KeyEscape && b.dragPage != nil {
		b.cancelDrag()
		ctx.StopPropagation()
		e.PreventDefault()
		return
	}
	if b.view == nil || (!b.Focused() && !b.ContainsFocus()) {
		return
	}
	pages := b.view.Pages()
	if len(pages) == 0 {
		return
	}
	index := slices.Index(pages, b.view.Current())
	switch e.Key {
	case events.KeyArrowLeft:
		index = max(0, index-1)
	case events.KeyArrowRight:
		index = min(len(pages)-1, index+1)
	case events.KeyHome:
		index = 0
	case events.KeyEnd:
		index = len(pages) - 1
	case events.KeyEnter, events.KeySpace:
		matched := b.Focused()
		if host, ok := b.Root().(gui.EventTarget); ok {
			for _, page := range pages {
				if item := b.items[page]; item != nil && item.body == host.FocusedWidget() {
					index = slices.Index(pages, page)
					matched = true
					break
				}
			}
		}
		if !matched {
			return
		}
	default:
		return
	}
	ctx.StopPropagation()
	e.PreventDefault()
	b.view.SetCurrent(pages[index])
	if host, ok := b.Root().(gui.EventTarget); ok {
		if item := b.items[pages[index]]; item != nil {
			host.SetFocusedWidget(item.body)
		}
	}
}

type tabViewport struct {
	gui.WidgetBase
	bar *TabBar
}

func (*tabViewport) ClipMode() gui.ClipMode { return gui.ClipAll }

func (v *tabViewport) Paint(p gui.Painter) {
	b := v.bar
	if b.view == nil || b.lifted != nil || b.nativeDrag != nil || b.incoming != nil || b.previewMotion {
		return // suppress separators throughout drag and settling
	}
	s := gui.ResolveWidgetStyle(v, "tab-bar", "separator", style.Normal)
	color, ok := s.ForegroundColor()
	if !ok || color == nil {
		return
	}
	brush := graphics.ColorOf(color)
	if brush.A == 0 {
		return
	}
	height := min(float32(16), v.Rect().Height)
	if height <= 0 {
		return
	}
	pages := b.view.Pages()
	for i := 1; i < len(pages); i++ {
		left, right := b.items[pages[i-1]], b.items[pages[i]]
		if pages[i-1] == b.view.Current() || pages[i] == b.view.Current() || left.State().Has(style.Hovered) || right.State().Has(style.Hovered) {
			continue
		}
		x := left.Rect().X + left.Rect().Width + tabSpacing/2 - .5
		// The structural viewport clip is authoritative, including subpixel
		// boundaries; cull only separators completely outside it.
		if x+1 > 0 && x < v.Rect().Width {
			p.FillRect(geometry.Rect(x, (v.Rect().Height-height)/2, 1, height), brush)
		}
	}
}

type tabStripLayout struct{ bar *TabBar }

func (l *tabStripLayout) Measure(children []layout.Child, c layout.Constraint) layout.Measurement {
	var size geometry.Size
	for _, child := range children {
		m := child.Measure(layout.Unbounded())
		size.Height = max(size.Height, m.Height)
	}
	// A hidden native-drag source still reserves its measured slot, including
	// height when it is the only tab. Visibility must not collapse the strip.
	for _, item := range l.bar.items {
		if !item.Visible() {
			size.Height = max(size.Height, item.reservedHeight)
		}
	}
	_, maximum := l.bar.effectiveTabWidthRange()
	// A foreign preview affects allocation/scrolling, not the host's natural
	// size: hovering a tab must not ask the window to grow.
	count := len(l.bar.items)
	size.Width = float32(count)*maximum + float32(max(0, count-1))*tabSpacing
	return layout.Measured(c.Clamp(size))
}
func (l *tabStripLayout) Arrange(children []layout.Child, rect geometry.Rectangle) {
	l.bar.positionTabs(rect.Height)
}

type tabBarLayout struct{ bar *TabBar }

func (l *tabBarLayout) Measure(children []layout.Child, c layout.Constraint) layout.Measurement {
	if len(children) == 0 {
		return layout.Measured(c.Clamp(geometry.Size{}))
	}
	// The viewport is the middle child with arrows and the only child without.
	m := children[len(children)/2].Measure(layout.Unbounded())
	width := m.Width
	if c.Max.Width < layout.Inf {
		width = c.Max.Width
	}
	return layout.Measured(c.Clamp(geometry.Size{Width: width, Height: max(32, m.Height)}))
}
func (l *tabBarLayout) Arrange(_ []layout.Child, rect geometry.Rectangle) {
	b := l.bar
	minimum, maximum := b.effectiveTabWidthRange()
	count := b.slotCount()
	tabWidth, overflow := allocateTabWidth(count, rect.Width, minimum, maximum)
	b.tabWidth = tabWidth
	arrows := float32(0)
	if overflow {
		arrows = min(tabButtonWidth, max(0, rect.Width/2))
	}
	width := max(0, rect.Width-2*arrows)
	effective := float32(count)*tabWidth + float32(max(0, count-1))*tabSpacing
	changed := width != b.viewportWidth || effective != b.contentWidth || overflow != b.overflow
	if b.lifted != nil && (changed || rect.Height != b.viewport.Rect().Height) {
		b.stopDrag()
	}
	b.overflow = overflow
	b.viewportWidth = width
	for _, page := range b.viewPages() {
		if item := b.items[page]; item != nil {
			item.width = tabWidth
		}
	}
	b.contentWidth = effective
	b.scroll = max(0, min(b.scroll, max(0, effective-b.viewportWidth)))
	if (b.reveal || changed) && b.view != nil && b.incoming == nil {
		left := float32(0)
		for _, page := range b.viewPages() {
			item := b.items[page]
			if item == nil {
				continue
			}
			width := item.width
			if page == b.view.Current() {
				if width > b.viewportWidth || left < b.scroll {
					b.scroll = left
				} else if left+width > b.scroll+b.viewportWidth {
					b.scroll = left + width - b.viewportWidth
				}
				break
			}
			left += width + tabSpacing
		}
		b.scroll = max(0, min(b.scroll, max(0, effective-b.viewportWidth)))
		b.reveal = false
	}
	// Visibility changes the layout child slice on the next pass. Arrange
	// the owned controls directly so both transitions take effect immediately.
	b.previous.SetVisible(overflow)
	b.next.SetVisible(overflow)
	b.previous.Arrange(geometry.Rect(0, 0, arrows, rect.Height))
	// Slot decisions use final widths and the newly allocated viewport.
	b.updateIncomingSlot()
	b.viewport.Arrange(geometry.Rect(arrows, 0, b.viewportWidth, rect.Height))
	b.next.Arrange(geometry.Rect(rect.Width-arrows, 0, arrows, rect.Height))
}

func (b *TabBar) viewPages() []*TabPage {
	if b.view == nil {
		return nil
	}
	return b.view.Pages()
}

const tabButtonWidth float32 = 24
const tabDragEdge float32 = 24
const tabSpacing float32 = 4
const defaultMinTabWidth float32 = 112
const defaultMaxTabWidth float32 = 240

// TabDetachRequest asks the application to prepare a destination after an
// unaccepted native drag. It does not assert that the pointer was over empty
// desktop: native backends cannot always distinguish a foreign rejection.
//
// The application owns window creation, positioning, showing and cleanup. It
// may retain the request while constructing the target, then TransferTo or
// Cancel on the GUI thread. The page stays in the source until TransferTo; its tab stays
// hidden with a reserved slot while the request is pending. Size and position
// the target before TransferTo and its first Show; no hidden layout is required.
// These input fields are read-only; Position is the end point in Window's
// client DIP and Hotspot is the original tab-local grab point, not a window
// offset. If the reference window moves before positioning, cancel or remap
// the saved point; never reinterpret it as a fresh pointer observation.
type TabDetachRequest struct {
	Page     *TabPage
	Window   gui.Window
	Position geometry.Point
	Hotspot  geometry.Point
	// ContentSize is the source TabView's current page viewport in DIP, not
	// the dragged page's possibly stale rectangle or its intrinsic size.
	// It excludes a separate TabBar and other window content. The application
	// adds its own target chrome/layout overhead for initial window sizing;
	// this snapshot imposes no lasting constraint on the page or target.
	ContentSize geometry.Size

	bar     *TabBar
	run     *tabTransferDrag
	unmount signal.Handle
}

// ConnectDetachRequest provides a handled result, initially false. A handler
// that retains or processes the request must set it to true. If it remains
// false after emission, the request is cancelled and its source tab restored.
// Connections run in order; later handlers may change the result while the
// request remains valid. The result pointer is only valid during the callback;
// never retain it. This cannot undo an already committed transfer.
// A new local drag, source unload, SetView or disabling Transferable
// invalidates a pending request. It is independent of Closable. This signal
// never creates or closes a window and does not change the native DnD result.
func (b *TabBar) ConnectDetachRequest(fn func(*TabDetachRequest, *bool)) signal.Handle {
	return b.detachRequest.Connect(func(request *TabDetachRequest, handled *bool) {
		if request.valid() {
			fn(request, handled)
		}
	})
}

// Cancel releases the pending request, not its still source-owned page. It is
// idempotent. The application must also close any unused window it created.
func (r *TabDetachRequest) Cancel() {
	r.release(true)
}

func (r *TabDetachRequest) release(restore bool) {
	if r == nil {
		return
	}
	if r.unmount != nil {
		r.unmount.Disconnect()
		r.unmount = nil
	}
	bar := r.bar
	if bar != nil && bar.pendingDetach == r {
		bar.pendingDetach = nil
	}
	r.bar, r.run = nil, nil
	if restore && bar != nil && !bar.Destroyed() {
		bar.syncDragVisibility()
	}
}

// TransferTo consumes this request and moves its original page after the
// application's required window preparation has succeeded. Like TransferPage,
// it returns errors to the caller (not ConnectTransferError). One request can
// be attempted only once, including failure. It never opens/closes a window.
// Declarative pages require UI coordination and must not bypass it here.
func (r *TabDetachRequest) TransferTo(target *TabView, index int) error {
	if !r.valid() {
		r.Cancel()
		return fmt.Errorf("widgets: tab detach request is no longer valid")
	}
	run := r.run
	bar := r.bar
	r.release(false) // ordinary Unmount during commit must not cancel the move
	err := run.view.TransferPage(run.page, target, index)
	if !bar.Destroyed() {
		bar.syncDragVisibility()
	}
	return err
}

func (r *TabDetachRequest) valid() bool {
	return r != nil && r.bar != nil && r.run != nil && r.bar.pendingDetach == r &&
		!r.bar.Destroyed() && r.bar.transferable && r.bar.view == r.run.view &&
		!r.run.view.Destroyed() && len(r.run.view.Pages()) > 1 && !r.run.page.Destroyed() &&
		r.run.page.view == r.run.view && r.run.page.Parent() == r.run.view &&
		r.bar.Root() == r.run.window && r.run.page.Root() == r.run.window
}

func (b *TabBar) cancelDetach() {
	if b.pendingDetach != nil {
		b.pendingDetach.Cancel()
	}
}

func (b *TabBar) requestDetach(run *tabTransferDrag, result gui.DragResult) {
	if run == nil || !run.ended || run.committed || run.window == nil ||
		result.Action != 0 || result.Canceled || result.Err != nil ||
		!result.PositionValid || result.LocalDrop || result.LocalTarget || result.Validate() != nil {
		return
	}
	b.cancelDetach()
	r := &TabDetachRequest{Page: run.page, Window: run.window, Position: result.Position,
		Hotspot: run.hotspot, ContentSize: run.view.Rect().Size, bar: b, run: run}
	b.pendingDetach = r
	if !r.valid() {
		r.Cancel()
		return
	}
	r.unmount = run.page.ConnectUnmount(r.Cancel)
	b.syncDragVisibility()
	handled := false
	b.detachRequest.Emit(r, &handled)
	if !handled {
		r.Cancel()
	}
}

func (b *TabBar) beginDrag(page *TabPage, point geometry.Point) {
	if !b.reorderable || b.view == nil || page.view != b.view || b.items[page] == nil {
		return
	}
	b.closeContextMenu()
	b.cancelDetach()
	b.dragPage, b.lifted = page, page
	b.dragOrder = b.view.Pages()
	b.insertAt = slices.Index(b.dragOrder, page)
	b.grabX = point.X - b.viewport.Rect().X - b.items[page].Rect().X
	b.grabY = point.Y - b.viewport.Rect().Y
	b.raiseLifted()
	b.updateDrag(page, point)
}

func (b *TabBar) updateDrag(page *TabPage, point geometry.Point) {
	if b.dragPage != page {
		return
	}
	b.pointer = point
	b.recalculateInsert()
	b.positionTabs(b.viewport.Rect().Height)
	b.RequestPaint()
}

func (b *TabBar) draggedX() float32 {
	item := b.items[b.dragPage]
	return b.scroll + max(0, min(b.pointer.X-b.viewport.Rect().X-b.grabX, b.viewportWidth-item.width))
}

// Test against target slots, never against animated rectangles. The leading
// edge crosses a neighbor's midpoint before the placeholder changes position;
// the resulting hysteresis avoids oscillation when the pointer stays still.
func (b *TabBar) recalculateInsert() {
	if b.dragPage == nil {
		return
	}
	others := make([]*tabItem, 0, len(b.items)-1)
	for _, page := range b.dragOrder {
		if page != b.dragPage {
			others = append(others, b.items[page])
		}
	}
	left := b.draggedX()
	width := b.items[b.dragPage].width
	gap := float32(0)
	for _, item := range others[:b.insertAt] {
		gap += item.width + tabSpacing
	}
	for b.insertAt > 0 && left < gap-tabSpacing-others[b.insertAt-1].width/2 {
		b.insertAt--
		gap -= others[b.insertAt].width + tabSpacing
	}
	for b.insertAt < len(others) && left+width > gap+width+tabSpacing+others[b.insertAt].width/2 {
		gap += others[b.insertAt].width + tabSpacing
		b.insertAt++
	}
}

// positionTabs is the viewport's normal Arrange path and is also used by its
// timer. The actual widget rectangles carry visual positions, so painting,
// picking and Snapshot share coordinates without a second rendering tree.
func (b *TabBar) positionTabs(height float32) {
	pages := b.viewPages()
	if b.dragPage != nil {
		from := slices.Index(pages, b.dragPage)
		pages = slices.Delete(pages, from, from+1)
		pages = slices.Insert(pages, b.insertAt, b.dragPage)
	}
	x := float32(0)
	preview := b.validIncoming(b.incoming)
	index := 0
	for _, page := range pages {
		item := b.items[page]
		if preview && page == b.incoming.page {
			// Re-entering this view moves its existing slot instead of adding
			// a second one. The original page and content remain source-owned.
			item.motion.place(float32(b.incomingAt)*(b.tabWidth+tabSpacing), b.previewMotion)
		} else {
			if preview && index == b.incomingAt {
				x += b.tabWidth + tabSpacing
			}
			if page == b.dragPage {
				item.motion.place(b.draggedX(), false)
			} else {
				item.motion.place(x, b.lifted != nil || b.previewMotion)
			}
			x += item.width + tabSpacing
			index++
		}
		item.widthMotion.place(item.width, b.previewMotion)
		item.Arrange(geometry.Rect(item.motion.x-b.scroll, 0, item.widthMotion.x, height))
	}
	b.updateFrames()
}

func (b *TabBar) endDrag(page *TabPage, point geometry.Point) {
	if b.dragPage != page {
		return
	}
	b.updateDrag(page, point)
	index, view := b.insertAt, b.view
	viewport := b.viewport.Rect()
	inside := point.X >= viewport.X && point.X <= viewport.X+viewport.Width &&
		point.Y >= viewport.Y && point.Y <= viewport.Y+viewport.Height
	b.dragPage, b.dragOrder = nil, nil
	if inside && view != nil {
		// Clear active drag state before callbacks; they may remove this page,
		// replace the view or unmount the bar. syncItems handles each case.
		view.MovePage(page, index)
	}
	b.positionTabs(b.viewport.Rect().Height)
	b.RequestPaint()
}

func (b *TabBar) cancelDrag() {
	if b.dragPage == nil {
		return
	}
	b.dragPage, b.dragOrder = nil, nil
	b.positionTabs(b.viewport.Rect().Height)
	b.RequestPaint()
}

// Unmount, structural changes and resize end motion immediately. User cancel
// instead settles the tabs back into their original positions.
func (b *TabBar) stopDrag() {
	b.dragPage, b.dragOrder, b.lifted = nil, nil, nil
	b.previewMotion = false
	if b.frameHandle != nil {
		b.frameHandle.Disconnect()
		b.frameHandle = nil
	}
	b.lastTick = time.Time{}
	for _, item := range b.items {
		item.motion.place(item.motion.target, false)
		item.widthMotion.place(item.width, false)
	}
	b.restoreOrder()
	b.RequestLayout()
}

func (b *TabBar) raiseLifted() {
	if item := b.items[b.lifted]; item != nil {
		b.viewport.WidgetBase.MoveChildBefore(item, nil)
	}
}

func (b *TabBar) restoreOrder() {
	var previous gui.Widget
	for _, page := range b.viewPages() {
		if item := b.items[page]; item != nil {
			b.viewport.WidgetBase.MoveChildAfter(item, previous)
			previous = item
		}
	}
}

func (b *TabBar) scrollVelocity() float32 {
	viewport := b.viewport.Rect()
	if (b.dragPage == nil && b.incoming == nil) || b.viewportWidth <= 0 || b.pointer.Y < viewport.Y || b.pointer.Y > viewport.Y+viewport.Height {
		return 0
	}
	x, edge := b.pointer.X-viewport.X, min(tabDragEdge, b.viewportWidth/2)
	depth := float32(0)
	if x < edge && b.scroll > 0 {
		depth = -(edge - x) / edge
	} else if x > b.viewportWidth-edge && b.scroll < b.contentWidth-b.viewportWidth {
		depth = (x - (b.viewportWidth - edge)) / edge
	}
	return max(-1, min(1, depth)) * 240
}

func (b *TabBar) moving() bool {
	for _, item := range b.items {
		if item.motion.x != item.motion.target || item.widthMotion.x != item.widthMotion.target {
			return true
		}
	}
	return false
}

func (b *TabBar) updateFrames() {
	if !b.moving() && b.scrollVelocity() == 0 {
		b.previewMotion = false
		if b.frameHandle != nil {
			b.frameHandle.Disconnect()
			b.frameHandle = nil
		}
		if b.dragPage == nil && b.lifted != nil {
			b.lifted = nil
			b.restoreOrder()
		}
		return
	}
	if b.frameHandle == nil && b.Root() != nil {
		root := b.Root()
		b.lastTick = time.Now()
		b.frameHandle = root.ConnectFrame(func(now time.Time) {
			if b.Destroyed() || b.Root() != root {
				b.frameHandle.Disconnect()
				b.frameHandle = nil
				return
			}
			elapsed := now.Sub(b.lastTick)
			b.lastTick = now
			b.advanceMotion(elapsed)
			b.updateFrames()
		})
		_ = root.RequestPaint()
	}
}

func (b *TabBar) advanceMotion(elapsed time.Duration) {
	elapsed = max(0, min(elapsed, 100*time.Millisecond))
	velocity := b.scrollVelocity()
	if velocity != 0 {
		b.scroll = max(0, min(b.scroll+velocity*float32(elapsed.Seconds()), max(0, b.contentWidth-b.viewportWidth)))
		b.recalculateInsert()
		if b.incoming != nil {
			b.updateIncomingSlot()
		}
	}
	// Apply any new placeholder targets before advancing the same tick.
	b.positionTabs(b.viewport.Rect().Height)
	for page, item := range b.items {
		if page != b.dragPage {
			item.motion.advance(elapsed)
		}
		item.widthMotion.advance(elapsed)
	}
	b.positionTabs(b.viewport.Rect().Height)
	b.RequestPaint()
}

type tabItem struct {
	gui.WidgetBase
	bar            *TabBar
	page           *TabPage
	body           *tabBody
	close          *gui.Button
	end            *gui.Overlay
	indicator      *gui.Icon
	closeGlyph     *tabGlyph
	width          float32
	reservedHeight float32 // measured before hiding the native source
	motion         tabMotion
	widthMotion    tabMotion
}

type tabBody struct {
	gui.WidgetBase
	icon  *gui.Icon
	label *gui.Label
}

func newTabItem(bar *TabBar, page *TabPage) *tabItem {
	item := &tabItem{bar: bar, page: page}
	item.SetMinSize(geometry.Size{Height: 32})
	item.SetLayoutManager(tabItemLayout{})
	item.indicator = gui.NewIcon(page.indicator)
	item.indicator.SetStyleName("tab-indicator-icon")
	item.closeGlyph = new(tabGlyph)
	item.closeGlyph.SetMinSize(geometry.Size{Width: 16, Height: 16})
	item.closeGlyph.SetStyleName("tab-close-button-text")
	item.end = gui.NewOverlay()
	item.end.SetMinSize(geometry.Size{Width: 16, Height: 16})
	item.end.SetMaxSize(geometry.Size{Width: 16, Height: 16})
	item.end.SetChild(item.closeGlyph)
	item.end.AddOverlay(item.indicator)
	item.end.SetOverlayFill(item.indicator, true)
	body := &tabBody{label: gui.NewLabel(page.title), icon: gui.NewIcon(page.icon)}
	body.SetFocusable(true)
	body.SetMainWeight(1)
	body.SetLayoutManager(tabBodyLayout{page: page, end: item.end})
	body.label.SetMainWeight(1)
	body.icon.SetSize(16)
	body.icon.SetVisible(page.icon != nil)
	body.WidgetBase.AddChild(body, body.icon)
	body.WidgetBase.AddChild(body, body.label)
	item.body = body
	item.WidgetBase.AddChild(item, body)

	closeButton := gui.NewButton()
	// Pointer presses preserve the existing focus so a canceled close can hide
	// on leave. Keyboard navigation can still focus and retain this button.
	closeButton.SetFocusOnPointer(false)
	closeButton.SetPadding(geometry.Insets{})
	closeButton.SetMinSize(geometry.Size{Width: 24, Height: 24})
	closeButton.SetMaxSize(geometry.Size{Width: 24, Height: 24})
	closeButton.SetStyleName("tab-close-button")
	closeButton.SetChild(item.end)
	closeButton.ConnectClicked(func() {
		if bar.view != nil {
			bar.view.RequestClose(page)
		}
	})
	item.close = closeButton
	closeButton.ConnectContainsFocus(func(bool) { item.RequestLayout() })
	item.WidgetBase.AddChild(item, closeButton)
	menu := gui.NewContextMenuEventController()
	menu.SetPhase(gui.PhaseCapture)
	menu.ConnectRequest(func(ctx gui.EventContext, inputInfo gui.ContextMenuInfo) {
		point, ok := inputInfo.Position, inputInfo.HasPosition
		if !ok {
			point.Y = item.Rect().Height
		}
		ctx.StopPropagation()
		item.bar.showContextMenu(item.page, item.contextMenuPosition(point))
	})
	item.AddEventController(menu)
	bar.addWheel(item)

	motion := gui.NewMotionEventController()
	motion.ConnectContainsHover(func(bool) { item.RequestLayout() })
	item.AddEventController(motion)
	click := gui.NewClickEventController()
	click.ConnectPressedChanged(func(v bool) {
		item.SetState(style.Pressed, v)
		item.RequestLayout() // close disclosure depends on an ongoing body press
	})
	click.ConnectClicked(func(_ gui.EventContext, _ gui.ClickInfo) {
		if bar.view != nil {
			bar.view.SetCurrent(page)
		}
	})
	body.AddEventController(click)
	pan := &tabTouchPan{DragEventController: gui.NewDragEventController(), bar: bar}
	pan.SetThreshold(8)
	pan.ConnectBegin(func(_ gui.EventContext, i gui.DragInfo) {
		pan.offset = bar.scroll
	})
	pan.ConnectUpdate(func(_ gui.EventContext, i gui.DragInfo) {
		// Host-local points remain comparable when the tab or its bar moves.
		bar.setScroll(pan.offset + pan.startWindow.X - pan.currentWindow.X)
	})
	body.AddEventController(pan)
	drag := &tabMouseDrag{gui.NewDragEventController()}
	drag.SetThreshold(4)
	drag.ConnectBegin(func(_ gui.EventContext, inputInfo gui.DragInfo) {
		point := inputInfo.Position
		bar.beginDrag(page, item.barPoint(point))
	})
	drag.ConnectUpdate(func(_ gui.EventContext, inputInfo gui.DragInfo) {
		point := inputInfo.Position
		point = item.barPoint(point)
		if !bar.handoff(page, drag.DragEventController, point) {
			bar.updateDrag(page, point)
		}
	})
	drag.ConnectEnd(func(_ gui.EventContext, inputInfo gui.DragInfo) {
		point := inputInfo.Position
		bar.endDrag(page, item.barPoint(point))
	})
	drag.ConnectCanceled(func(_ gui.GestureCancelReason) {
		if bar.dragPage == page {
			bar.cancelDrag()
		}
	})
	body.AddEventController(drag)
	item.updateMetadata()
	return item
}

func (item *tabItem) barPoint(point geometry.Point) geometry.Point {
	return point.Add(item.body.Rect().Pos).Add(item.Rect().Pos).Add(item.bar.viewport.Rect().Pos)
}
func (item *tabItem) updateMetadata() {
	item.body.label.SetText(item.page.title)
	item.body.icon.SetSource(item.page.icon)
	item.body.icon.SetVisible(item.page.icon != nil)
	item.indicator.SetSource(item.page.indicator)
	// Changing closability changes the slot's input owner. Hover/focus only
	// changes child visibility, preserving the Icon and its native image cache.
	if item.page.closable {
		if item.end.Parent() != item.close {
			item.body.WidgetBase.RemoveChild(item.end)
			item.close.SetChild(item.end)
		}
	} else if item.end.Parent() != item.body {
		item.close.SetChild(nil)
		item.body.WidgetBase.AddChild(item.body, item.end)
	}
	item.body.RequestLayout() // metadata changes its reserved trailing space
	item.updateSelection()
}
func (item *tabItem) updateSelection() {
	selected := item.bar.view != nil && item.bar.view.Current() == item.page
	item.SetState(style.Selected, selected)
	textStyle := "tab-item-text"
	iconStyle := "tab-item-icon"
	if selected {
		textStyle += "-selected"
		iconStyle += "-selected"
	}
	item.body.label.SetStyleName(textStyle)
	item.body.icon.SetStyleName(iconStyle)
	item.RequestLayout()
}

func (item *tabItem) Arrange(rect geometry.Rectangle) {
	selected := item.bar.view != nil && item.bar.view.Current() == item.page
	// Apply disclosure with layout, not from hover crossing: the dispatcher
	// updates hover before picking a PointerDown target. Revealing immediately
	// could turn a press on an invisible close area into an accidental close.
	// The full-width body retains this hit area and always reserves the same
	// text space, independently of the overlaid button's visibility.
	// Pointer-down focuses the body even when the following drag does not
	// select this page. Body focus alone must not keep an inactive close shown;
	// retain it only when the close button itself owns keyboard focus.
	hasIndicator := item.page.indicator != nil
	hoverOrFocus := item.State().Has(style.Hovered) || item.close.ContainsFocus()
	show := item.page.closable && (hasIndicator || selected || hoverOrFocus)
	// Do not introduce a sibling hit target underneath an ongoing body click.
	// Its release must still select the tab even if a frame runs in between.
	item.close.SetVisible(show && (!item.State().Has(style.Pressed) || item.close.Visible()))
	showGlyph := item.close.Visible() && (!hasIndicator || hoverOrFocus)
	item.closeGlyph.SetVisible(showGlyph)
	item.indicator.SetVisible(hasIndicator && !showGlyph)
	item.end.SetVisible(showGlyph || hasIndicator)
	item.WidgetBase.Arrange(rect)
}
func (item *tabItem) Paint(p gui.Painter) {
	state := item.State()
	part := ""
	if item.bar.view != nil && item.bar.view.Current() == item.page {
		part = "selected"
	}
	if item.bar.lifted == item.page {
		part = "dragging"
	}
	paintStyledBox(item, p, geometry.Rect(0, 0, item.Rect().Width, item.Rect().Height), "tab-item", part, state)
}

// The body owns logical focus; the item's selected surface is a separate pass.
// Keeping this decoration on the focused widget also follows host input-mode
// changes without propagating synthetic focus state to its parent.
func (body *tabBody) Paint(p gui.Painter) {
	if body.Visible() && gui.IsEnabled(body) && body.Focused() {
		paintStyledBox(body, p, geometry.Rectangle{Size: body.Rect().Size}, "tab-item", "focus", body.State())
	}
}

// Content-space positions keep scrolling independent of the slide animation.
// Retargeting begins at the current position, including when direction reverses.
type tabMotion struct {
	x, from, target float32
	elapsed         time.Duration
	positioned      bool
}

const tabSlideDuration = 140 * time.Millisecond

func (m *tabMotion) place(x float32, animate bool) {
	if !m.positioned || !animate {
		*m = tabMotion{x: x, from: x, target: x, elapsed: tabSlideDuration, positioned: true}
	} else if m.target != x {
		m.from, m.target, m.elapsed = m.x, x, 0
	}
}

func (m *tabMotion) advance(elapsed time.Duration) {
	if m.x == m.target {
		return
	}
	m.elapsed = min(tabSlideDuration, m.elapsed+elapsed)
	if m.elapsed == tabSlideDuration {
		m.x = m.target
		return
	}
	u := 1 - float32(m.elapsed)/float32(tabSlideDuration)
	m.x = m.from + (m.target-m.from)*(1-u*u*u)
}

func (item *tabItem) Snapshot() gui.WidgetInfo {
	info := item.WidgetBase.Snapshot()
	info.Role, info.Text = RoleTab, item.body.label.PlainText()
	info.Selected = item.bar.view != nil && item.bar.view.Current() == item.page
	info.SetAttribute(TabInfoKey, TabInfo{Closable: item.page.closable, IndicatorIcon: item.page.indicator != nil})
	for i, child := range item.Children() {
		if child == item.close {
			info.Children[i].Name = resource.CloseTab()
		}
	}
	if !item.Visible() {
		info.Children = nil // the reserved slot has no clickable content
	}
	return info
}

// Control symbols have fixed geometry, independent of the title's font size.
// Their style names remain the foreground-color hooks used by the theme.
type tabGlyph struct {
	gui.WidgetBase
	direction int // zero: close, negative: left, positive: right
}

func (g *tabGlyph) Paint(p gui.Painter) {
	s := gui.ResolveWidgetStyle(g, g.StyleName(), "", style.Normal)
	color, ok := s.ForegroundColor()
	if !ok || color == nil {
		return
	}
	c := geometry.Point{X: g.Rect().Width / 2, Y: g.Rect().Height / 2}
	brush := graphics.ColorOf(color)
	if g.direction == 0 {
		p.DrawLine(c.Add(geometry.Point{X: -4, Y: -4}), c.Add(geometry.Point{X: 4, Y: 4}), 1.5, brush)
		p.DrawLine(c.Add(geometry.Point{X: 4, Y: -4}), c.Add(geometry.Point{X: -4, Y: 4}), 1.5, brush)
	} else {
		dx := float32(g.direction) * 3
		p.DrawLine(c.Add(geometry.Point{X: -dx, Y: -5}), c.Add(geometry.Point{X: dx}), 1.5, brush)
		p.DrawLine(c.Add(geometry.Point{X: dx}), c.Add(geometry.Point{X: -dx, Y: 5}), 1.5, brush)
	}
}

func (g *tabGlyph) Snapshot() gui.WidgetInfo {
	info := g.WidgetBase.Snapshot()
	info.Role, info.Text = gui.RoleImage, resource.CloseTab()
	if g.direction < 0 {
		info.Text = resource.ScrollTabsLeft()
	} else if g.direction > 0 {
		info.Text = resource.ScrollTabsRight()
	}
	return info
}

// Arrow space is reserved only after crossing the minimum-width threshold.
// It never feeds back into the threshold, so repeated layout cannot oscillate
// between scroll and shrink. In overflow, widths stay at the minimum.
func allocateTabWidth(count int, available, minimum, maximum float32) (float32, bool) {
	if count == 0 {
		return 0, false
	}
	gaps := float32(count-1) * tabSpacing
	if available < float32(count)*minimum+gaps {
		return minimum, true
	}
	return min(maximum, (available-gaps)/float32(count)), false
}

// Measure intrinsic line height before applying the parent's limits. In
// particular, the item's 32 DIP minimum is not a tight height for its text.
type tabItemLayout struct{}

func (tabItemLayout) Measure(children []layout.Child, c layout.Constraint) layout.Measurement {
	var size geometry.Size
	for _, child := range children {
		m := child.Measure(layout.Unbounded())
		size.Width = max(size.Width, m.Width)
		size.Height = max(size.Height, m.Height)
	}
	return layout.Measured(c.Clamp(size))
}

func (tabItemLayout) Arrange(children []layout.Child, rect geometry.Rectangle) {
	if len(children) == 0 {
		return
	}
	children[0].Arrange(geometry.Rect(0, 0, rect.Width, rect.Height))
	if len(children) > 1 {
		close := children[1]
		width := max(0, rect.Width-4)
		m := close.Measure(layout.Loose(geometry.Size{Width: width, Height: rect.Height}))
		width = max(0, width-m.Width)
		close.Arrange(geometry.Rect(width, (rect.Height-m.Height)/2, m.Width, m.Height))
	}
}

// Horizontal padding is 10 DIP and vertical padding is 4 DIP. A weighted label
// gives up width to the icon and close button, but keeps its natural line height.
type tabBodyLayout struct {
	page *TabPage
	end  *gui.Overlay
}

func (l tabBodyLayout) trailingSpace() float32 {
	if l.page.closable || l.page.indicator != nil {
		return tabButtonWidth + 4 // fixed slot plus trailing space, even while hidden
	}
	return 0
}

func tabBodyRow() layout.LinearLayout {
	return layout.LinearLayout{Direction: layout.DirectionHorizontal, CrossAlign: layout.CrossCenter, Padding: geometry.UniformInsets(4), Spacing: 6}
}

func (l tabBodyLayout) Measure(children []layout.Child, c layout.Constraint) layout.Measurement {
	if !l.page.closable && l.end.Visible() {
		children = children[:len(children)-1] // the trailing decoration has its own fixed slot
	}
	inner := c
	extra := 12 + l.trailingSpace()
	inner.Min.Width = max(0, inner.Min.Width-extra)
	if inner.Max.Width < layout.Inf {
		inner.Max.Width = max(0, inner.Max.Width-extra)
	}
	row := tabBodyRow()
	m := row.Measure(children, inner)
	m.Width += extra
	return m.Constrain(c)
}

func (l tabBodyLayout) Arrange(children []layout.Child, rect geometry.Rectangle) {
	if !l.page.closable && l.end.Visible() {
		end := children[len(children)-1]
		children = children[:len(children)-1]
		width := min(tabButtonWidth, max(0, rect.Width-4))
		m := end.Measure(layout.Loose(geometry.Size{Width: width, Height: rect.Height}))
		end.Arrange(geometry.Rect(max(0, rect.Width-4-width)+(width-m.Width)/2, (rect.Height-m.Height)/2, m.Width, m.Height))
	}
	row := tabBodyRow()
	row.Arrange(children, geometry.Rect(min(6, rect.Width), 0, max(0, rect.Width-12-l.trailingSpace()), rect.Height))
}

// ConnectContextMenu queries this bar's menu for page synchronously on the GUI
// thread. The result starts nil; handlers run in connection order and may replace
// or clear it. A nil or empty model means no menu. Do not retain the result pointer.
// Models may be newly created or reused. Actions should capture page, not Current.
// Each bar has its own handlers and popup, even when bars share the same TabView.
func (b *TabBar) ConnectContextMenu(fn func(page *TabPage, menu *gui.MenuModel)) signal.Handle {
	return b.contextMenuQuery.Connect(func(page *TabPage, menu *gui.MenuModel, generation uint64) {
		if generation == b.menuGeneration && b.validMenuPage(page) {
			fn(page, menu)
		}
	})
}

func (b *TabBar) validMenuPage(page *TabPage) bool {
	return !b.Destroyed() && b.view != nil && b.view.validPage(page) && b.items[page] != nil
}

func (b *TabBar) menuForPage(page *TabPage) gui.MenuModel {
	if !b.validMenuPage(page) {
		return nil
	}
	generation := b.menuGeneration
	var menu gui.MenuModel
	b.contextMenuQuery.Emit(page, &menu, generation)
	if generation != b.menuGeneration || !b.validMenuPage(page) {
		return nil
	}
	return menu
}

// ConnectContextMenuError reports a failed input-triggered menu presentation.
// No menu or dismissal is not an error. Failures are not additionally logged.
func (b *TabBar) ConnectContextMenuError(fn func(error)) signal.Handle {
	return b.contextMenuError.Connect(fn)
}

func (b *TabBar) closeContextMenu() {
	b.menuGeneration++ // invalidate queries interrupted by unmount or rebinding
	b.menuPage = nil
	if b.contextMenu != nil {
		b.contextMenu.SetMenu(nil)
	}
}

func (b *TabBar) showContextMenu(page *TabPage, position geometry.Point) {
	view := b.view
	if b.Destroyed() || view == nil || !view.validPage(page) || b.items[page] == nil ||
		b.dragPage != nil || b.nativeDrag != nil || b.pendingDetach != nil {
		return
	}
	b.closeContextMenu()
	generation := b.menuGeneration
	menu := b.menuForPage(page)
	if generation != b.menuGeneration || b.Destroyed() || b.view != view ||
		!view.validPage(page) || b.items[page] == nil || menu == nil || menu.ItemsCount() == 0 {
		return
	}
	if b.contextMenu == nil {
		popup := gui.NewPopoverMenu(b)
		b.contextMenu = popup
		popup.ConnectClosed(func() {
			// Drop target-capturing actions as soon as the popup is dismissed.
			b.closeContextMenu()
		})
	}
	b.menuPage = page
	b.contextMenu.SetMenu(menu)
	if err := b.contextMenu.ShowAt(position); err != nil {
		b.closeContextMenu()
		b.contextMenuError.Emit(err)
	}
}

func (item *tabItem) contextMenuPosition(point geometry.Point) geometry.Point {
	return point.Add(item.Rect().Pos).Add(item.bar.viewport.Rect().Pos)
}

// Touch pans the tab strip. Reordering by touch requires a separate long-press
// interaction; it must not start a native drag from an ordinary finger slide.
type tabMouseDrag struct{ *gui.DragEventController }

func (d *tabMouseDrag) HandleEvent(ctx gui.EventContext) {
	if e, ok := ctx.Event().(events.PointerEvent); ok && e.PointerType == events.PointerTypeTouch {
		return
	}
	d.DragEventController.HandleEvent(ctx)
}

// Tab strips own horizontal finger panning only when they overflow.
type tabTouchPan struct {
	*gui.DragEventController
	bar                        *TabBar
	startWindow, currentWindow geometry.Point
	offset                     float32
}

func (p *tabTouchPan) HandleEvent(ctx gui.EventContext) {
	e, ok := ctx.Event().(events.PointerEvent)
	if !ok || e.PointerType != events.PointerTypeTouch {
		return
	}
	if e.EventType == events.PointerDown {
		if p.bar.touchPan != nil && p.bar.touchPan != p {
			return
		}
		if p.bar.contentWidth <= p.bar.viewportWidth {
			return
		}
		p.startWindow = e.Position
		p.bar.touchPan = p
	}
	if e.EventType == events.PointerMove && !p.Dragging() {
		dx, dy := math.Abs(float64(e.Position.X-p.startWindow.X)), math.Abs(float64(e.Position.Y-p.startWindow.Y))
		if dy > 8 && dy >= dx {
			p.Reset()
			return
		}
		if dx <= 8 {
			return
		}
	}
	p.currentWindow = e.Position
	p.DragEventController.HandleEvent(ctx)
	if e.EventType == events.PointerUp && p.bar.touchPan == p {
		p.bar.touchPan = nil
	}
}

func (p *tabTouchPan) GestureCanceled(reason gui.GestureCancelReason) {
	if p.bar.touchPan == p {
		p.bar.touchPan = nil
	}
	p.DragEventController.GestureCanceled(reason)
}
func (p *tabTouchPan) Reset() {
	if p.bar.touchPan == p {
		p.bar.touchPan = nil
	}
	p.DragEventController.Reset()
}
