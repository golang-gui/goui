package gui

import (
	"math"
	"slices"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/layout"
)

// ListItemDelegate renders model items as widgets.
type ListItemDelegate interface {
	// Setup creates a fresh empty item widget. It is called once per pooled
	// widget; reuse only calls Bind again.
	Setup() Widget
	// Bind attaches the data at index to the item widget. It is called on
	// first use, scroll-back, and refresh after retained items change data or
	// index. It can repeat without Unbind for a retained item.
	Bind(index int, w Widget)
	// Unbind detaches an item when it scrolls out, is removed/replaced, or the
	// list reloads. Release per-item resources and signal connections here;
	// simple delegates may leave it empty.
	Unbind(index int, w Widget)
}

// ListItemLayoutDelegate optionally chooses an item's unscrolled bounds and
// the portion of the viewport offset applied to it. Both rectangles are in
// content DIP. The default is (bounds, viewport.Pos). ListView owns arrangement,
// measurement and recycling. Do not change the model or view from ItemLayout.
type ListItemLayoutDelegate interface {
	ItemLayout(index int, item Widget, bounds, viewport geometry.Rectangle) (contentBounds geometry.Rectangle, scrollOffset geometry.Point)
}

// ListView is a virtualized list: it implements Scrollable and keeps only the
// items visible in the viewport attached to the tree. It must be wrapped in a
// ScrollView, which owns the scroll offset, wheel input and scrollbar.
//
// Data comes from a ListModel and rendering from a ListItemDelegate; the view
// itself only measures, lays out and recycles item widgets. Item heights are
// measured (variable): each item is measured after Bind, so multi-line text
// and images size themselves.
type ListView struct {
	WidgetBase
	model    ListModel
	delegate ListItemDelegate

	items     map[int]Widget  // index -> attached widget (visible only)
	pool      []Widget        // detached shells, ready to be re-bound (reuse pool)
	heights   map[int]float32 // index -> last measured height; offscreen values are estimates
	widths    map[int]float32 // index -> last measured natural width; offscreen values are estimates
	heightSum float64         // sum of heights; count is len(heights)

	estimate   float32 // estimated height of unmeasured items
	seedHeight float32 // first measured height after Bind (estimate seed)

	naturalWidth      float32 // maximum cached natural row width, independent of allocation
	naturalWidthDirty bool    // a former maximum shrank; rebuild once after measuring the viewport
	contentWidth      float32 // horizontal scroll extent = max(naturalWidth, viewport.Width)

	modelHandle   signal.Handle // exactly one coarse or incremental subscription
	reloading     bool          // guards reentrant model notifications
	reloadPending bool
	modelCount    int

	scrollY  float32       // last LayoutVisible offset
	scrollX  float32       // last LayoutVisible horizontal offset
	viewport geometry.Size // last LayoutVisible viewport

	first           int     // first visible index (incremental locate cache)
	firstY          float64 // cumulative height before first, before viewport rebasing
	lastContentSize geometry.Size

	lastViewportWidth float32 // cache for invalidating heights on resize
	revision          uint64
	refresh           bool
	revealIndex       int
	revealPending     bool
	revealSignal      signal.Signal1[geometry.Rectangle]
	revealed          signal.Signal1[int]
	autoLoad          bool
	prefetchDistance  float32
	loadEpoch         uint64
	loadQueued        bool
	loadChecked       bool
}

// NewListView returns an empty ListView.
func NewListView() *ListView {
	lv := &ListView{
		items:    make(map[int]Widget),
		heights:  make(map[int]float32),
		autoLoad: true,
	}
	lv.ConnectUnmount(func() {
		lv.resetItemsRequest()
		lv.viewport = geometry.Size{}
	})
	return lv
}

// AutoLoad reports whether viewport demand can request more model items.
func (lv *ListView) AutoLoad() bool { return lv.autoLoad }

// SetAutoLoad enables model requests. The default is true. It does not cancel
// model-owned work. Re-enabling reevaluates demand on the next layout.
func (lv *ListView) SetAutoLoad(enabled bool) {
	if lv.Destroyed() || lv.autoLoad == enabled {
		return
	}
	lv.autoLoad = enabled
	lv.resetItemsRequest()
	lv.RequestLayout()
}

// PrefetchDistance returns the distance beyond the viewport in DIP at which
// the loaded end becomes demand for another batch.
func (lv *ListView) PrefetchDistance() float32 { return lv.prefetchDistance }

// SetPrefetchDistance configures vertical prefetching. The default is zero.
// Negative and non-finite values become zero. Wheel input, programmatic
// scrolling, Reveal, resize, and model updates use the same demand rule.
func (lv *ListView) SetPrefetchDistance(distance float32) {
	if math.IsNaN(float64(distance)) || math.IsInf(float64(distance), 0) {
		distance = 0
	}
	distance = max(0, distance)
	if lv.Destroyed() || lv.prefetchDistance == distance {
		return
	}
	lv.prefetchDistance = distance
	lv.resetItemsRequest()
	lv.RequestLayout()
}

func (lv *ListView) resetItemsRequest() {
	lv.loadEpoch++
	lv.loadQueued = false
	lv.loadChecked = false
}

func (lv *ListView) requestItems() {
	if lv.Destroyed() || !lv.autoLoad || lv.delegate == nil || lv.Root() == nil ||
		lv.viewport.Width <= 0 || lv.viewport.Height <= 0 || App == nil {
		return
	}
	requester, ok := lv.model.(ListItemsRequester)
	if !ok {
		return
	}
	if lv.lastContentSize.Height > lv.scrollY+lv.viewport.Height+lv.prefetchDistance {
		lv.resetItemsRequest()
		return
	}
	if lv.loadQueued || lv.loadChecked {
		return
	}
	epoch, root := lv.loadEpoch, lv.Root()
	ready := requester.CanRequestItems()
	if lv.Destroyed() || lv.loadEpoch != epoch || lv.Root() != root {
		return
	}
	if !ready {
		lv.loadChecked = true
		return
	}
	lv.loadQueued = true
	App.Post(func() {
		if lv.Destroyed() || lv.loadEpoch != epoch || lv.Root() != root {
			return
		}
		lv.loadQueued = false
		if host, ok := root.(interface{ Visible() bool }); ok && !host.Visible() {
			return
		}
		for widget := Widget(lv); widget != nil; widget = widget.Parent() {
			if !windowVisible(widget) {
				return
			}
		}
		lv.loadChecked = true
		ready := requester.CanRequestItems()
		if !ready || lv.Destroyed() || lv.loadEpoch != epoch || lv.Root() != root {
			return
		}
		requester.RequestItems()
	})
}

// Model returns the current data model.
func (lv *ListView) Model() ListModel {
	return lv.model
}

// SetModel installs the model, disconnecting the previous subscription and
// reloading the list even when m is the same instance. Nil clears the model.
// Data changes should use the model's Items signal; presentation-only changes
// should use Refresh. Declarative adapters decide whether installation is needed.
func (lv *ListView) SetModel(m ListModel) {
	if lv.Destroyed() {
		return
	}
	if lv.modelHandle != nil {
		lv.modelHandle.Disconnect()
		lv.modelHandle = nil
	}
	lv.model = m
	if m != nil {
		if changes, ok := m.(ListModelChanges); ok {
			lv.modelHandle = changes.ConnectItemsChanged(lv.itemsChanged)
		} else {
			lv.modelHandle = m.ConnectItems(lv.reload)
		}
	}
	lv.reload()
}

// Delegate returns the current item renderer.
func (lv *ListView) Delegate() ListItemDelegate {
	return lv.delegate
}

// SetDelegate installs the renderer, unbinding old rows and discarding its
// reuse pool even when d is the same instance. Use Refresh to keep the renderer
// and its row shells while updating their presentation.
func (lv *ListView) SetDelegate(d ListItemDelegate) {
	if lv.Destroyed() {
		return
	}
	lv.revision++
	revision := lv.revision
	lv.detachAll()
	if lv.Destroyed() || revision != lv.revision {
		return
	}
	// Shells belong to their creating delegate, never to its replacement.
	lv.pool = nil
	lv.delegate = d
	lv.reload()
}

// Refresh rebinds realized items on the next layout, preserving the model and
// scroll position. Use it when a delegate's presentation changes.
func (lv *ListView) Refresh() {
	if lv.Destroyed() {
		return
	}
	lv.refresh = true
	lv.RequestLayout()
}

// Reveal requests that index become vertically visible. ScrollView owns the
// actual offset; unmeasured rows use estimates until the target is realized.
func (lv *ListView) Reveal(index int) {
	if lv.Destroyed() || index < 0 || index >= lv.ItemsCount() {
		return
	}
	lv.revealIndex, lv.revealPending = index, true
	lv.RequestLayout()
}

func (lv *ListView) ConnectScrollIntoView(fn func(geometry.Rectangle)) signal.Handle {
	return lv.revealSignal.Connect(func(rect geometry.Rectangle) {
		if !lv.Destroyed() {
			fn(rect)
		}
	})
}

// ConnectRevealed reports completion of a Reveal request after the target was
// measured and reached the viewport. Replacing the model cancels the request
// without emitting completion. It does not report ordinary scrolling.
func (lv *ListView) ConnectRevealed(fn func(int)) signal.Handle {
	return lv.revealed.Connect(func(index int) {
		if !lv.Destroyed() {
			fn(index)
		}
	})
}

func (lv *ListView) revealItem() {
	if !lv.revealPending || lv.Destroyed() || lv.viewport.Height <= 0 || lv.estimate <= 0 {
		return
	}
	index := lv.revealIndex
	if index >= lv.ItemsCount() {
		lv.revealPending = false
		return
	}
	y, h := lv.itemY(index), lv.heightAt(index)
	row, realized := lv.items[index]
	exact := realized && row.base().measureValid
	visible := y >= float64(lv.scrollY) && y+float64(h) <= float64(lv.scrollY)+float64(lv.viewport.Height)
	if h >= lv.viewport.Height {
		// Exact-fit rows also need a representable leading offset when their
		// accumulated document origin is between two float32 DIP values.
		visible = floorScrollCoordinate(y) == lv.scrollY
	}
	if exact && visible {
		lv.revealPending = false
		lv.revealed.Emit(index)
		return
	}
	start := floorScrollCoordinate(y)
	height := ceilScrollCoordinate(y + float64(h) - float64(start))
	lv.revealSignal.Emit(geometry.Rect(lv.scrollX, start, lv.viewport.Width, height))
}

// ItemBounds returns the estimated default allocation in content-local DIP,
// before subtracting the scroll offset. Unmeasured heights use the same
// estimates as Reveal. It does not realize items or change layout. A layout
// delegate may customize the final allocation. Invalid indices return false.
func (lv *ListView) ItemBounds(index int) (geometry.Rectangle, bool) {
	if lv.Destroyed() || index < 0 || index >= lv.ItemsCount() {
		return geometry.Rectangle{}, false
	}
	return geometry.Rect(0, float32(lv.itemY(index)), max(lv.viewport.Width, lv.widths[index]), lv.heightAt(index)), true
}

func (lv *ListView) itemY(index int) float64 {
	y := float64(0)
	for i := 0; i < index; i++ {
		y += float64(lv.heightAt(i))
	}
	return y
}

// reload unbinds items and drops index-based measurements. Shells remain
// reusable with the same delegate even when the model's order changes.
func (lv *ListView) reload() {
	if lv.Destroyed() {
		return
	}
	lv.resetItemsRequest()
	if lv.reloading {
		lv.revision++
		lv.reloadPending = true
		return
	}
	lv.reloading = true
	defer lv.finishModelChange()

	lv.revision++
	lv.revealPending = false
	lv.detachAll()
	if lv.Destroyed() {
		return
	}
	lv.modelCount = lv.ItemsCount()
	lv.heights = make(map[int]float32)
	lv.heightSum = 0
	lv.widths = make(map[int]float32)
	lv.first, lv.firstY = 0, 0
	lv.estimate = lv.seedHeight
	lv.naturalWidth = 0
	lv.naturalWidthDirty = false
	lv.contentWidth = 0
	lv.lastContentSize = geometry.Size{}
	lv.RequestLayout()
}

func (lv *ListView) finishModelChange() {
	lv.reloading = false
	if lv.reloadPending {
		lv.reloadPending = false
		lv.reload()
	}
}

// itemsChanged preserves mounted rows outside the replaced range. Unlike a
// reload, insertion only remaps their indexes; Bind updates them on layout.
func (lv *ListView) itemsChanged(change ListChange) {
	if lv.Destroyed() {
		return
	}
	lv.resetItemsRequest()
	if change.Reset || lv.reloading {
		lv.reload()
		return
	}
	count := lv.ItemsCount()
	if change.Position < 0 || change.Position > lv.modelCount || change.Removed < 0 ||
		change.Removed > lv.modelCount-change.Position || change.Added < 0 ||
		change.Added != count-(lv.modelCount-change.Removed) {
		// A stale/coalesced range cannot safely preserve item identities.
		lv.reload()
		return
	}
	if change.Removed == 0 && change.Added == 0 {
		lv.Refresh()
		return
	}
	lv.reloading = true
	defer lv.finishModelChange()
	lv.revision++
	revision := lv.revision
	lv.modelCount = count
	end := change.Position + change.Removed
	for _, index := range lv.VisibleIndexes() {
		if index >= change.Position && index < end {
			widget := lv.items[index]
			delete(lv.items, index)
			if !lv.releaseItem(index, widget) || lv.revision != revision {
				return
			}
		}
	}
	lv.items = shiftListItems(lv.items, change)
	lv.heights = shiftListItems(lv.heights, change)
	lv.heightSum = 0
	for _, height := range lv.heights {
		lv.heightSum += float64(height)
	}
	lv.widths = shiftListItems(lv.widths, change)
	if lv.revealPending {
		if lv.revealIndex >= change.Position && lv.revealIndex < end {
			lv.revealPending = false
		} else if lv.revealIndex >= end {
			lv.revealIndex += change.Added - change.Removed
		}
	}
	lv.recomputeNaturalWidth()
	lv.contentWidth = max(lv.naturalWidth, lv.viewport.Width)
	lv.first, lv.firstY = 0, 0
	lv.Refresh()
}

func shiftListItems[T any](items map[int]T, change ListChange) map[int]T {
	next := make(map[int]T, len(items))
	end := change.Position + change.Removed
	for index, item := range items {
		if index < change.Position {
			next[index] = item
		} else if index >= end {
			next[index+change.Added-change.Removed] = item
		}
	}
	return next
}

// ContentSize implements Scrollable. Height combines the last measured sizes
// with an estimate for never-measured items. Offscreen sizes remain estimates
// across presentation changes until their rows are rebound. Width is the
// horizontal scroll extent: the widest measured row (its natural width, at
// least the viewport width). It only reflects measured rows, so it can grow as
// wider rows are revealed by scrolling; ScrollView re-lays out when it changes.
func (lv *ListView) ContentSize() geometry.Size {
	return lv.estimatedSize(lv.contentWidth)
}

func (lv *ListView) estimatedSize(width float32) geometry.Size {
	n := lv.ItemsCount()
	if n == 0 {
		return geometry.Size{}
	}
	total := lv.heightSum + float64(n-len(lv.heights))*float64(lv.estimate)
	return geometry.Size{Width: width, Height: ceilScrollCoordinate(total)}
}

func (lv *ListView) setMeasuredHeight(index int, height float32) {
	lv.heightSum += float64(height) - float64(lv.heights[index])
	lv.heights[index] = height
}

func (lv *ListView) setMeasuredWidth(index int, width float32) {
	previous := lv.widths[index]
	lv.widths[index] = width
	if width >= lv.naturalWidth {
		lv.naturalWidth = width
		lv.naturalWidthDirty = false
	} else if previous == lv.naturalWidth && width < previous {
		lv.naturalWidthDirty = true
	}
}

// ItemsCount returns the number of items from the model.
func (lv *ListView) ItemsCount() int {
	if lv.model == nil {
		return 0
	}
	return lv.model.ItemsCount()
}

// LayoutVisible implements Scrollable: waterfall virtualization. It locates
// the first visible index (incrementally from the previous position), binds
// and measures items until the viewport is filled, and unbinds items that
// scrolled out.
func (lv *ListView) LayoutVisible(viewport geometry.Size, offset geometry.Point) {
	if !ensureWidgetStyle(lv) {
		return
	}
	revision := lv.revision
	previousNaturalWidth := lv.naturalWidth
	if lv.viewport != viewport {
		lv.resetItemsRequest()
	}
	lv.viewport = viewport
	lv.scrollY = offset.Y
	lv.scrollX = offset.X

	n := lv.ItemsCount()
	if n == 0 || lv.delegate == nil || viewport.Height <= 0 {
		if n == 0 {
			lv.lastContentSize = geometry.Size{}
		}
		lv.detachAll()
		lv.requestItems()
		return
	}
	if lv.refresh {
		lv.refresh = false
		for _, index := range lv.VisibleIndexes() {
			w := lv.items[index]
			lv.delegate.Bind(index, w)
			if lv.Destroyed() || revision != lv.revision {
				return
			}
			w.RequestLayout()
		}
		// Offscreen measurements remain estimates until those rows bind again.
		// Clearing them here would lose the widest row and clamp horizontal
		// scrolling, even when only the visible presentation changed.
	}

	// Guard: drop children that are not registered in the item map (someone
	// bypassed the virtualization by calling AddChild directly).
	for _, c := range lv.Children() {
		registered := false
		for _, w := range lv.items {
			if w == c {
				registered = true
				break
			}
		}
		if !registered {
			lv.WidgetBase.RemoveChild(c)
		}
	}

	// A viewport width change can rewrap text, so cached heights are stale;
	// re-measure everything. During an unchanged-width scroll the heights stay
	// cached and re-scrolling the same items skips the (expensive text)
	// measurement. Natural widths remain estimates across a viewport resize;
	// forgetting an offscreen wide item would unexpectedly clamp horizontal scroll.
	if lv.lastViewportWidth != viewport.Width {
		lv.lastViewportWidth = viewport.Width
		lv.heights = make(map[int]float32)
		lv.heightSum = 0
		lv.estimate = lv.seedHeight
		lv.first, lv.firstY = 0, 0
	}

	lv.contentWidth = max(lv.naturalWidth, viewport.Width)
	first, firstY := lv.locateFirst()
	// Recycle old rows before realizing the new viewport, keeping the pool
	// bounded during large jumps. A row taller than the viewport remains valid.
	for _, index := range lv.VisibleIndexes() {
		if index < first {
			w := lv.items[index]
			delete(lv.items, index)
			lv.unbindItem(index, w)
			if lv.Destroyed() || revision != lv.revision {
				return
			}
			w.base().setParentInLayout(w, nil, &lv.WidgetBase)
			lv.pool = append(lv.pool, w)
		}
	}
	visible := geometry.Rectangle{Pos: offset, Size: viewport}
	last := first
	y := firstY
	for last < n && y < float64(lv.scrollY)+float64(viewport.Height) {
		w := lv.itemAt(last)
		if lv.Destroyed() || revision != lv.revision {
			return
		}
		if w == nil {
			break
		}
		h, known := lv.heights[last]
		// Row styles and RequestLayout invalidate live measurements; re-binding
		// does the same for a historical offscreen estimate. A state notification
		// on the list itself must not discard unrelated row measurements.
		if !known || !w.base().measureValid {
			oldHeight := lv.heightAt(last)
			h = lv.measureItem(last, w)
			lv.setMeasuredHeight(last, h)
			if oldHeight != h {
				// A later backwards scroll must not use a prefix computed before
				// these measurements changed (even if their mean is unchanged).
				lv.first, lv.firstY = 0, 0
			}
		}
		if lv.Destroyed() || revision != lv.revision {
			return
		}
		rowW := max(lv.widths[last], viewport.Width)
		if rowW > lv.contentWidth {
			lv.contentWidth = rowW
		}
		bounds := geometry.Rect(0, float32(y), rowW, h)
		documentY := y
		itemOffset := offset
		if d, ok := lv.delegate.(ListItemLayoutDelegate); ok {
			bounds, itemOffset = d.ItemLayout(last, w, bounds, visible)
			if lv.Destroyed() || revision != lv.revision || w.Parent() != lv {
				return
			}
			if bounds.Y != float32(y) {
				documentY = float64(bounds.Y)
			}
		}
		bounds.X = float32(float64(bounds.X) - float64(itemOffset.X))
		bounds.Y = float32(documentY - float64(itemOffset.Y))
		w.Arrange(bounds)
		if lv.Destroyed() || revision != lv.revision {
			return
		}
		y += float64(h)
		last++
	}
	last-- // inclusive
	var sibling Widget
	for i := last; i >= first; i-- {
		if w := lv.items[i]; w != nil {
			lv.WidgetBase.moveChild(w, sibling, false, &lv.WidgetBase)
			sibling = w
		}
	}

	// Detach items outside [first, last]; shells go to the reuse pool.
	for index, w := range lv.items {
		if index < first || index > last {
			delete(lv.items, index)
			lv.unbindItem(index, w)
			if lv.Destroyed() || revision != lv.revision {
				return
			}
			w.base().setParentInLayout(w, nil, &lv.WidgetBase)
			delete(lv.items, index)
			lv.pool = append(lv.pool, w)
		}
	}

	// Update estimate as the running mean of measured heights.
	if count := len(lv.heights); count > 0 {
		estimate := float32(lv.heightSum / float64(count))
		if estimate != lv.estimate {
			// The cached prefix may include rows still using the old estimate.
			// Otherwise retain the incremental locator for ordinary scrolling.
			lv.first, lv.firstY = 0, 0
			lv.estimate = estimate
		}
	}

	if lv.naturalWidthDirty {
		// A batch can shrink several equally wide rows. Historical offscreen
		// widths still count; scan them once, rather than once per changed row.
		lv.recomputeNaturalWidth()
	}
	lv.contentWidth = max(lv.naturalWidth, viewport.Width)
	// Natural width affects Measure even when the viewport still dominates
	// the scroll extent. Recycling unchanged metrics requests no root layout.
	if size := lv.ContentSize(); size != lv.lastContentSize || lv.naturalWidth != previousNaturalWidth {
		lv.lastContentSize = size
		lv.RequestLayout()
	}
	lv.revealItem()
	if !lv.Destroyed() && revision == lv.revision {
		lv.requestItems()
	}
}

// detachAll unbinds and detaches all realized rows using the current delegate.
func (lv *ListView) detachAll() {
	for _, index := range lv.VisibleIndexes() {
		widget := lv.items[index]
		delete(lv.items, index)
		if !lv.releaseItem(index, widget) {
			return
		}
	}
	lv.first, lv.firstY = 0, 0
}

// Remove the current registration before callbacks. A reentrant reload then
// sees only remaining items and cannot unbind this one twice.
func (lv *ListView) releaseItem(index int, widget Widget) bool {
	revision := lv.revision
	if lv.delegate != nil {
		lv.unbindItem(index, widget)
	}
	if lv.Destroyed() {
		return false
	}
	if widget.Parent() == lv {
		widget.base().setParentInLayout(widget, nil, &lv.WidgetBase)
	}
	if lv.Destroyed() || lv.revision != revision {
		return false
	}
	if !widget.base().destroyed {
		lv.pool = append(lv.pool, widget)
	}
	return true
}

func (lv *ListView) unbindItem(index int, widget Widget) {
	base := widget.base()
	previous := base.recyclingChildren
	base.recyclingChildren = true
	defer func() { base.recyclingChildren = previous }()
	lv.delegate.Unbind(index, widget)
}

// locateFirst finds the first visible index and its cumulative offset,
// adjusting incrementally from the previous position. Heights are exact for
// measured items and estimated for the rest, so a jump across unmeasured
// regions may be off by an estimate page on the first frame; the layout loop
// below measures everything visible, so the next frame is exact.
func (lv *ListView) locateFirst() (int, float64) {
	n := lv.ItemsCount()
	if n == 0 {
		return 0, 0
	}
	first, y := lv.first, lv.firstY
	if float64(lv.scrollY) >= y {
		for first < n-1 {
			h := lv.heightAt(first)
			if h <= 0 {
				break // no seed yet (nothing measured, estimate unknown)
			}
			if y+float64(h) > float64(lv.scrollY) {
				break
			}
			y += float64(h)
			first++
		}
	} else {
		for first > 0 && y > float64(lv.scrollY) {
			first--
			y -= float64(lv.heightAt(first))
		}
	}
	lv.first, lv.firstY = first, y
	return first, y
}

// heightAt returns the exact height if measured, otherwise the estimate.
func (lv *ListView) heightAt(index int) float32 {
	if h, ok := lv.heights[index]; ok {
		return h
	}
	return lv.estimate
}

// itemAt returns the widget for index, binding a pooled or fresh widget.
func (lv *ListView) itemAt(index int) Widget {
	if w, ok := lv.items[index]; ok {
		return w
	}
	if lv.delegate == nil {
		return nil
	}
	revision := lv.revision
	delegate := lv.delegate
	var w Widget
	if n := len(lv.pool); n > 0 {
		w = lv.pool[n-1]
		lv.pool = lv.pool[:n-1]
	} else {
		w = delegate.Setup()
		if w == nil || lv.Destroyed() || revision != lv.revision {
			return nil
		}
	}
	// Bind first, then measure: the shell is empty (an empty Label measures
	// 0), so the estimate seed must come from a bound item's real height.
	delegate.Bind(index, w)
	if lv.Destroyed() || w.base().destroyed || revision != lv.revision {
		return nil
	}
	w.RequestLayout()
	if lv.seedHeight == 0 {
		lv.seedHeight = lv.measureItem(index, w)
		lv.estimate = lv.seedHeight
	}
	lv.items[index] = w
	w.base().setParentInLayout(w, lv, &lv.WidgetBase)
	return w
}

// measureItem measures the item at unbounded width and height: an item is laid
// out at its natural width (never wrapped to the viewport), so wide content
// overflows horizontally and is reachable via the horizontal scrollbar. It
// records both the height and the natural width, independently of the viewport,
// and returns the height. Allocation applies the viewport minimum separately.
func (lv *ListView) measureItem(index int, w Widget) float32 {
	if !w.Visible() {
		lv.setMeasuredWidth(index, 0)
		return 0
	}
	size := measureWidget(w, layout.Constraint{
		Min: geometry.Size{},
		Max: geometry.Size{Width: layout.Inf, Height: layout.Inf},
	}).Size
	if size.Height <= 0 {
		size.Height = lv.estimate
	}
	lv.setMeasuredWidth(index, max(0, size.Width))
	return size.Height
}

func (lv *ListView) recomputeNaturalWidth() {
	lv.naturalWidth = 0
	for _, width := range lv.widths {
		lv.naturalWidth = max(lv.naturalWidth, width)
	}
	lv.naturalWidthDirty = false
}

// VisibleIndexes returns the currently attached item indices in ascending
// order (for tests and snapshotting).
func (lv *ListView) VisibleIndexes() []int {
	idx := make([]int, 0, len(lv.items))
	for i := range lv.items {
		idx = append(idx, i)
	}
	slices.Sort(idx)
	return idx
}

// Snapshot reports the list role plus the virtualized range (total items and
// the currently visible index span) so AI / automation can understand that
// more rows exist beyond the viewport. The shell widgets hosting the visible
// rows with a generic widget role are reported as listitem. Semantic delegates
// (e.g. menu items and separators) retain their own roles.
func (lv *ListView) Snapshot() WidgetInfo {
	info := lv.WidgetBase.Snapshot()
	info.Role = RoleList
	info.ItemCount = lv.ItemsCount()
	if vis := lv.VisibleIndexes(); len(vis) > 0 {
		info.VisibleStart = vis[0]
		info.VisibleEnd = vis[len(vis)-1]
	}
	for i := range info.Children {
		if info.Children[i].Role == RoleWidget {
			info.Children[i].Role = RoleListItem
		}
	}
	return info
}

// Measure reports the widest cached natural row and estimated content height.
// The allocated viewport minimum belongs to ContentSize, not the desired size.
func (lv *ListView) Measure(c layout.Constraint) layout.Measurement {
	if !lv.Visible() {
		return layout.Measurement{}
	}
	return layout.Measured(lv.constrain(c, lv.estimatedSize(lv.naturalWidth)))
}
