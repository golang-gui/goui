package gui

import (
	"fmt"
	"image"
	"math"
	"slices"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/gui/textformat"
	"github.com/golang-gui/goui/internal/diagnostic"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/style"
)

// ClipMode selects which paint callbacks are clipped to a widget's allocation.
// Empty allocations always suppress painting of the entire subtree.
// ChildrenClipper can further restrict the clip shared by all descendants.
// The flags are independent and do not affect layout or hit testing.
type ClipMode uint8

const (
	ClipNone     ClipMode = 0      // Inherit only the host and ancestor clips.
	ClipSelf     ClipMode = 1 << 0 // Restrict this widget's Paint callback.
	ClipChildren ClipMode = 1 << 1 // Restrict all descendant callbacks.
	ClipAll               = ClipSelf | ClipChildren
)

// ChildrenClipper optionally narrows the painting area shared by all
// descendants when ClipMode includes ClipChildren. The widget's own Paint
// callback is unaffected.
type ChildrenClipper interface {
	// ChildrenClipRect returns a rectangle in this widget's local DIP.
	// It is intersected with the allocation and all inherited clips. Empty
	// rectangles and non-finite components suppress descendant painting.
	//
	// The GUI thread may query it repeatedly outside Paint, even before
	// StyleChanged. Keep it cheap and side-effect free. If the clip changes
	// independently of layout, request a repaint from the Root.
	ChildrenClipRect() geometry.Rectangle
}

type Widget interface {
	base() *WidgetBase

	Parent() Widget
	Root() Root
	// Surface returns the owning presentation host, including a Popover owner.
	Surface() Surface
	Window() Window

	ID() string
	SetID(string)
	Name() string
	SetName(string)
	// Tooltip returns supplementary help source, independent of Name. It uses
	// Label's format syntax; an empty display string disables the help.
	Tooltip() string
	SetTooltip(string)
	// State returns simultaneous effective states, without constructing a snapshot.
	State() style.State
	StyleName() string // explicit style override, "" when unset
	SetStyleName(string)

	Visible() bool
	SetVisible(bool)

	// Enabled is this widget's own setting, independent of its ancestors.
	Enabled() bool
	SetEnabled(bool)

	// Focusable allows this widget to receive logical focus and participate in
	// default Tab navigation. It does not change its descendants' capabilities.
	Focusable() bool
	// SetFocusable(false) also clears focus if this widget is currently focused.
	SetFocusable(bool)
	// CanContainFocus is this widget's own permission for focus to enter itself
	// or its descendants. It defaults to true; ancestors can still deny focus.
	CanContainFocus() bool
	// SetCanContainFocus(false) clears focus within this subtree. Re-enabling
	// it does not restore focus or change descendants' own settings.
	SetCanContainFocus(bool)
	// FocusOnPointer controls automatic focus on PointerDown, when this widget
	// is the nearest focusable target. It defaults to true, affects only self,
	// and does not restrict Tab navigation or explicit focus requests.
	FocusOnPointer() bool
	SetFocusOnPointer(bool)
	Focused() bool
	// FocusVisible reports logical focus with a keyboard-navigation hint. The
	// host manages it: Tab enables hints, pointer presses disable them, and
	// programmatic focus preserves the current mode. It is not a selection.
	FocusVisible() bool
	ContainsFocus() bool
	ConnectFocused(func(focused bool)) signal.Handle
	ConnectContainsFocus(func(focused bool)) signal.Handle

	Cursor() Cursor
	SetCursor(Cursor)

	Rect() geometry.Rectangle

	// PaintBounds returns a conservative bound for this widget's own Paint
	// in local DIP, including the allocation at (0,0), transformed content,
	// strokes and shadows. Exclude children, ancestor transforms and clips.
	// This is a culling hint: it never installs a clip or affects layout,
	// picking or semantics. Drawing outside it may disappear when culled.
	// The query must be cheap and side-effect free, even before StyleChanged.
	// Return a safe upper bound if the current geometry is not yet known.
	PaintBounds() geometry.Rectangle

	// ClipMode declares which callbacks the allocation clips. Implementations
	// should normally return a constant. A change can affect the entire
	// subtree, so dynamic implementations must request a Root repaint.
	ClipMode() ClipMode

	EventControllers() []EventController
	AddEventController(EventController)
	RemoveEventController(EventController)

	LayoutManager() layout.LayoutManager
	SetLayoutManager(layout.LayoutManager)

	// MinSize returns the size preference's lower bounds; zero means no minimum.
	MinSize() geometry.Size
	// MaxSize returns the size preference's upper bounds. Each zero component
	// means no upper bound, unlike a zero Max in layout.Constraint.
	MaxSize() geometry.Size
	// SetMinSize sets lower bounds. Negative and non-finite components become 0.
	SetMinSize(geometry.Size)
	// SetMaxSize sets upper bounds. Zero, negative and non-finite components
	// clear the corresponding upper bound. Parent constraints always win.
	SetMaxSize(geometry.Size)

	// MainWeight is this widget's share of leftover main-axis space in a linear
	// parent (0 = hug). It is also the layout.Child hint the parent reads.
	MainWeight() float32
	// SetMainWeight sets the weight. Negative and non-finite values become 0.
	SetMainWeight(float32)

	// Measure returns this widget's geometry for the exact parent constraint.
	// The optional baseline is relative to the top edge of the returned size.
	Measure(c layout.Constraint) layout.Measurement
	Arrange(rect geometry.Rectangle)

	// StyleChanged invalidates this widget's style-dependent resources. The
	// framework calls it before subsequent layout or paint after a style sheet,
	// style name, or widget-state change, and on first use or
	// reattachment. Invalidations may be coalesced and need not result in
	// different style values. It is not an input or business-state notification.
	//
	// Implementations should only update their own derived resources, not
	// mutate the tree or style sheet or recursively start layout. The framework
	// invalidates measurement and schedules layout/paint; calling the base
	// implementation is unnecessary. Like Measure/Paint, this is a framework
	// hook, not an application event or a method callers need to invoke.
	StyleChanged()

	// Paint draws this Widget itself in local coordinates. The GUI traversal
	// paints children after Paint returns and skips fully clipped subtrees.
	// Calls are demand-driven and may repeat for different targets. Use
	// the same visual state as PaintBounds. Paint may update drawing caches
	// but must not advance animation or business state, mutate the tree or
	// layout, invoke nested painting, or retain the Painter.
	Paint(p Painter)
	RequestLayout()
	// RequestPaint invalidates visual content. A fully clipped Paint callback
	// need not wake the host. Pending layout/style work is still processed, and
	// the next visible paint reads the widget's latest state and dirty caches.
	RequestPaint()

	// Children returns the direct children in sibling order: painting visits
	// them forwards and picking visits them backwards (frontmost first).
	// Default Tab navigation uses depth-first preorder (self, then children);
	// Shift+Tab reverses that order. Layout managers may also use sibling order
	// for placement; it is not a universal logical content index. An empty slice
	// is a leaf. Focusable=false skips only self; hidden, disabled, or
	// CanContainFocus=false subtrees are skipped during focus navigation.
	Children() []Widget

	ConnectMount(func()) signal.Handle
	ConnectUnmount(func()) signal.Handle
	ConnectMap(func()) signal.Handle
	ConnectUnmap(func()) signal.Handle

	// Snapshot describes semantic content and state, not the concrete widget
	// type or all layout details. See WidgetInfo for visibility and input limits.
	// Call on the GUI thread and return detached data, including Attributes;
	// copy mutable slices/maps from widget state rather than returning live data.
	// Consumers treat the result as read-only. Snapshot must not realize offscreen
	// content merely to describe it or defer GUI access to JSON encoding.
	Snapshot() WidgetInfo
}

type Container interface {
	Widget

	// AddChild appends a child
	AddChild(Widget)
	// RemoveChild detaches a child.
	RemoveChild(Widget)
}

// Bin is the capability of widgets whose children form a single replaceable
// child slot.
type Bin interface {
	Widget

	// Child returns the current child, or nil.
	Child() Widget
	// SetChild replaces the child; pass nil to clear.
	SetChild(Widget)
}

type WidgetBase struct {
	modal               *ModalScope
	id                  string
	name                string
	tooltip             string
	tooltipPlain        string // display text cached by SetTooltip for semantic snapshots
	styleName           string // style override; "" = the control resolves with its own default name
	hidden              bool
	windowHidden        bool // presented outside the window, without changing Visible
	disabled            bool
	inheritedDisabled   bool
	enabledRevision     uint64
	focusable           bool
	focusBlocked        bool
	pointerFocusBlocked bool
	state               style.State
	rect                geometry.Rectangle
	lastScreenPaint     uint64 // Root paint revision, zero while detached or never painted.
	parentWidget        Widget
	parentRoot          Root
	children            []Widget
	controllers         []EventController
	self                Widget // set while mounted; preserves the actual Widget identity
	layoutManager       layout.LayoutManager
	minWidth, minHeight float32 // self size preference; 0 = no min
	maxWidth, maxHeight float32 // self size preference; 0 = unbounded
	mainWeight          float32 // main-axis extra-space share in a linear parent; 0 = hug
	cursor              Cursor
	mapped              bool
	mounting            bool
	mapping             *mappingSignals
	mount               signal.Signal0
	unmount             signal.Signal0
	focusedSignal       signal.Signal1[bool]
	containsFocusSignal signal.Signal1[bool]
	measureConstraint   layout.Constraint
	measureResult       layout.Measurement
	measureValid        bool
	arrangeValid        bool // A measure query cannot satisfy an outstanding layout request.
	scrollMove          bool // Scoped to the content allocation for a pure scroll.
	recyclingChildren   bool // automatic tree changes stay inside a recycled row
	styleValid          bool // zero value requests the first framework notification
	destroyed           bool
	reparenting         bool
	unmounting          bool
}

// PaintBounds covers the local allocation. A widget keeping its own Rect
// outside WidgetBase should also override PaintBounds for detached queries.
func (w *WidgetBase) PaintBounds() geometry.Rectangle {
	if w.self != nil {
		return geometry.Rectangle{Size: w.self.Rect().Size}
	}
	return geometry.Rectangle{Size: w.rect.Size}
}

// ClipMode inherits the host and ancestor clips.
func (*WidgetBase) ClipMode() ClipMode { return ClipNone }

func (w *WidgetBase) base() *WidgetBase {
	return w
}

// Destroyed reports whether final host-owned destruction has begun. Unlike
// Root() == nil, this distinguishes a reusable detached widget from one that
// must never be attached again. It is a GUI-thread lifecycle observation.
func (w *WidgetBase) Destroyed() bool { return w.destroyed }

func (w *WidgetBase) ID() string {
	return w.id
}

func (w *WidgetBase) SetID(id string) {
	if w.id != id {
		w.id = id
		w.requestSemanticUpdate()
	}
}

// Name is a repeatable natural name, independent of ID and StyleName.
func (w *WidgetBase) Name() string { return w.name }

func (w *WidgetBase) SetName(name string) {
	if w.name != name {
		w.name = name
		w.requestSemanticUpdate()
	}
}

// Tooltip returns the original supplementary help source, including format syntax.
func (w *WidgetBase) Tooltip() string { return w.tooltip }

// SetTooltip changes the help source using Label's format syntax. Empty display
// text removes the help. Setting detached widgets allocates no timer or native
// surface; callers supply translated text.
func (w *WidgetBase) SetTooltip(text string) {
	if w.destroyed || w.tooltip == text {
		return
	}
	w.tooltip = text
	w.tooltipPlain = textformat.PlainText(text)
	w.requestSemanticUpdate()
	tooltipChanged(w.root(), w.self)
}

// StyleName is the explicit style override, empty when unset.
func (w *WidgetBase) StyleName() string {
	return w.styleName
}

func (w *WidgetBase) SetStyleName(name string) {
	if w.styleName == name {
		return
	}
	w.styleName = name
	w.styleValid = false
	w.RequestLayout()
}

func (w *WidgetBase) Visible() bool {
	return !w.hidden
}

func (w *WidgetBase) SetVisible(visible bool) {
	if w.destroyed || w.Visible() == visible {
		return
	}
	w.hidden = !visible
	defer w.syncMapping()
	root := w.root()
	modalChanged(root)
	defer ensureModalRoot(root)
	if w.hidden {
		cancelTooltipSubtree(root, w.self)
		cancelGestureSubtree(root, w.self)
		if h, ok := root.(EventTarget); ok && focusWithin(h, w) {
			clearSubtreeFocus(h, w)
		}
	} else if h, ok := root.(modalHost); ok && h.FocusedWidget() == nil {
		if scope := modalScopeOf(h); scope != nil && w.isDescendant(w.self, scope.widget) {
			// Revealing the content of an active scope can restore focus without
			// changing the scope itself.
			h.rootState().modal.pending = true
		}
	}
	w.RequestLayout()
	w.requestSemanticUpdate()
}

func (w *WidgetBase) Focusable() bool {
	return w.focusable
}

func (w *WidgetBase) SetFocusable(focusable bool) {
	if w.destroyed || w.focusable == focusable {
		return
	}
	w.focusable = focusable
	if !focusable {
		if h, ok := w.root().(EventTarget); ok {
			if f := h.FocusedWidget(); f != nil && f.base() == w {
				h.SetFocusedWidget(nil)
			}
		}
	}
	w.requestSemanticUpdate()
}

func (w *WidgetBase) CanContainFocus() bool { return !w.focusBlocked }

func (w *WidgetBase) SetCanContainFocus(allow bool) {
	if w.destroyed || w.focusBlocked == !allow {
		return
	}
	w.focusBlocked = !allow
	if !allow {
		if host, ok := w.root().(EventTarget); ok {
			clearSubtreeFocus(host, w)
		}
	}
	if !w.destroyed {
		w.requestSemanticUpdate()
	}
}

func (w *WidgetBase) FocusOnPointer() bool { return !w.pointerFocusBlocked }

func (w *WidgetBase) SetFocusOnPointer(allow bool) {
	if w.destroyed || w.pointerFocusBlocked == !allow {
		return
	}
	w.pointerFocusBlocked = !allow
	w.requestSemanticUpdate()
}

func (w *WidgetBase) Focused() bool {
	return w.state.Has(style.Focused)
}

func (w *WidgetBase) FocusVisible() bool {
	if !w.Focused() || w.destroyed || !w.isEnabled() {
		return false
	}
	owner, ok := w.root().(interface{ rootState() *rootBase })
	return ok && owner.rootState().focusVisible
}

func (w *WidgetBase) Cursor() Cursor {
	return w.cursor
}

func (w *WidgetBase) SetCursor(cursor Cursor) {
	w.cursor = cursor
}

func (w *WidgetBase) ContainsFocus() bool {
	return w.state.Has(style.ContainsFocus)
}

func (w *WidgetBase) ConnectFocused(fn func(bool)) signal.Handle {
	return w.focusedSignal.Connect(fn)
}

func (w *WidgetBase) ConnectContainsFocus(fn func(bool)) signal.Handle {
	return w.containsFocusSignal.Connect(fn)
}

func (w *WidgetBase) Rect() geometry.Rectangle {
	return w.rect
}

func (w *WidgetBase) Parent() Widget {
	return w.parentWidget
}

// Children returns a copy of the canonical sibling sequence shared by layout,
// painting, picking and the default Snapshot. Container implementations should
// use the child helpers to maintain it, not override only the returned order.
func (w *WidgetBase) Children() []Widget {
	return slices.Clone(w.children)
}

func (w *WidgetBase) Root() Root {
	return w.root()
}

func (w *WidgetBase) Surface() Surface {
	host, _ := anchorSurface(w)
	return host
}

func (w *WidgetBase) Window() Window {
	win, _ := w.root().(Window)
	return win
}

func (w *WidgetBase) EventControllers() []EventController {
	return slices.Clone(w.controllers)
}

func (w *WidgetBase) AddEventController(controller EventController) {
	if controller == nil || slices.Contains(w.controllers, controller) {
		return
	}
	w.controllers = append(w.controllers, controller)
	if owned, ok := controller.(interface{ setWidget(Widget) }); ok && w.self != nil {
		owned.setWidget(w.self)
	}
	notifyDragControllersChanged(w.root())
}

func (w *WidgetBase) RemoveEventController(controller EventController) {
	index := slices.Index(w.controllers, controller)
	if index < 0 {
		return
	}
	cancelGestureController(w.root(), controller)
	index = slices.Index(w.controllers, controller)
	if index < 0 {
		return
	}
	w.controllers = slices.Delete(w.controllers, index, index+1)
	if owned, ok := controller.(interface{ setWidget(Widget) }); ok {
		owned.setWidget(nil)
	}
	notifyDragControllersChanged(w.root())
}

func (w *WidgetBase) LayoutManager() layout.LayoutManager {
	return w.layoutManager
}

func (w *WidgetBase) SetLayoutManager(l layout.LayoutManager) {
	w.layoutManager = l
	w.RequestLayout()
}

func (w *WidgetBase) Measure(c layout.Constraint) layout.Measurement {
	if w.hidden || w.windowHidden {
		return layout.Measurement{}
	}
	c = w.layoutConstraint(c)
	var measured layout.Measurement
	if w.layoutManager != nil {
		// The layout manager insets its own padding (LinearLayout.Padding etc.);
		// WidgetBase stays padding-free — not every widget has padding.
		measured = w.layoutManager.Measure(w.visibleChildren(), c)
	}
	return measured.Constrain(c)
}

// selfConstraint is the widget's own size preference (min/max). A 0 max means
// unbounded.
func (w *WidgetBase) selfConstraint() layout.Constraint {
	maxW, maxH := w.maxWidth, w.maxHeight
	if maxW <= 0 {
		maxW = layout.Inf
	}
	if maxH <= 0 {
		maxH = layout.Inf
	}
	return layout.Constraint{
		Min: geometry.Size{Width: w.minWidth, Height: w.minHeight},
		Max: geometry.Size{Width: maxW, Height: maxH},
	}
}

// constrain applies the widget's own size preference then the parent constraint
// to an intrinsic size. The parent constraint is applied last so it always wins
// (§9 DesignLayout): a child min never breaks the parent max — it overflows.
func (w *WidgetBase) constrain(c layout.Constraint, intrinsic geometry.Size) geometry.Size {
	return c.Clamp(w.selfConstraint().Clamp(intrinsic))
}

// layoutConstraint combines size preferences with the parent's hard limits
// before measuring children. This lets wrapping, alignment and baselines use
// the actual size range instead of clamping only the container's result.
func (w *WidgetBase) layoutConstraint(c layout.Constraint) layout.Constraint {
	return layout.Constraint{
		Min: w.constrain(c, c.Min),
		Max: w.constrain(c, c.Max),
	}
}

// normalizeLayoutValue is shared by GUI layout setters. Normalize before
// comparing so repeated invalid inputs do not keep invalidating layout.
func normalizeLayoutValue(v float32) float32 {
	if v < 0 || math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
		return 0
	}
	return v
}

func normalizeInsets(padding geometry.Insets) geometry.Insets {
	return geometry.Insets{
		Left:   normalizeLayoutValue(padding.Left),
		Top:    normalizeLayoutValue(padding.Top),
		Right:  normalizeLayoutValue(padding.Right),
		Bottom: normalizeLayoutValue(padding.Bottom),
	}
}

func (w *WidgetBase) MinSize() geometry.Size {
	return geometry.Size{Width: w.minWidth, Height: w.minHeight}
}

func (w *WidgetBase) MaxSize() geometry.Size {
	maxW := w.maxWidth
	maxH := w.maxHeight
	if maxW <= 0 {
		maxW = 0
	}
	if maxH <= 0 {
		maxH = 0
	}
	return geometry.Size{Width: maxW, Height: maxH}
}

func (w *WidgetBase) SetMinSize(s geometry.Size) {
	s.Width = normalizeLayoutValue(s.Width)
	s.Height = normalizeLayoutValue(s.Height)
	minChanged := w.minWidth != s.Width || w.minHeight != s.Height
	if !minChanged {
		return
	}
	w.minWidth = s.Width
	w.minHeight = s.Height
	w.RequestLayout()
}

func (w *WidgetBase) SetMaxSize(s geometry.Size) {
	s.Width = normalizeLayoutValue(s.Width)
	s.Height = normalizeLayoutValue(s.Height)
	maxChanged := w.maxWidth != s.Width || w.maxHeight != s.Height
	if !maxChanged {
		return
	}
	w.maxWidth = s.Width
	w.maxHeight = s.Height
	w.RequestLayout()
}

func (w *WidgetBase) MainWeight() float32 { return w.mainWeight }

func (w *WidgetBase) SetMainWeight(v float32) {
	v = normalizeLayoutValue(v)
	if w.mainWeight == v {
		return
	}
	w.mainWeight = v
	w.RequestLayout()
}

func (w *WidgetBase) Arrange(rect geometry.Rectangle) {
	// A manager receives a local rectangle. Translating its parent during
	// scrolling changes neither that rectangle nor the children's allocations.
	if w.scrollMove && w.arrangeValid && w.rect.Size == rect.Size && w.rect.Pos != rect.Pos {
		w.rect = rect
		return
	}
	w.rect = rect
	w.arrangeValid = true // A child can invalidate layout during Arrange.
	if w.layoutManager != nil {
		w.layoutManager.Arrange(w.visibleChildren(), geometry.Rect(0, 0, rect.Width, rect.Height))
	}
}

// Paint is the default no-op self painter. The GUI traversal paints children
// automatically after this method returns.
func (w *WidgetBase) Paint(Painter) {}

// StyleChanged is the default no-op for widgets without cached style resources.
func (w *WidgetBase) StyleChanged() {}

func (w *WidgetBase) Snapshot() WidgetInfo {
	state := w.State()
	info := WidgetInfo{
		ID:              w.ID(),
		Name:            w.Name(),
		Tooltip:         w.tooltipPlain,
		Role:            RoleWidget,
		Bounds:          w.windowRect(),
		Visible:         w.Visible(),
		Enabled:         IsEnabled(w),
		Focusable:       w.Focusable(),
		CanContainFocus: w.CanContainFocus(),
		FocusOnPointer:  w.FocusOnPointer(),
		Focused:         w.Focused(),
		FocusVisible:    w.FocusVisible(),
		ContainsFocus:   w.ContainsFocus(),
		Hovered:         state.Has(style.Hovered),
		Pressed:         state.Has(style.Pressed),
		Selected:        state.Has(style.Selected),
	}
	if w.modal != nil {
		info.SetAttribute(ModalInfoKey, ModalInfo{Active: w.modal.Active()})
	}
	for _, controller := range w.controllers {
		switch c := controller.(type) {
		case *DragSource:
			if info.Enabled && c.enabled && c.actions.ValidSet() && c.actions != 0 {
				if info.DragDrop == nil {
					info.DragDrop = new(DragDropInfo)
				}
				info.DragDrop.SourceActions |= c.actions
				info.DragDrop.Dragging = info.DragDrop.Dragging || c.dragging
			}
		case *DropTarget:
			if info.Enabled && c.enabled && c.actions.ValidSet() && c.actions != 0 && len(c.formats) != 0 {
				if info.DragDrop == nil {
					info.DragDrop = new(DragDropInfo)
				}
				info.DragDrop.TargetActions |= c.actions
				info.DragDrop.DropActive = info.DragDrop.DropActive || c.active
				for _, format := range c.formats {
					if validDragFormat(format) && !slices.Contains(info.DragDrop.TargetFormats, format) {
						info.DragDrop.TargetFormats = append(info.DragDrop.TargetFormats, format)
					}
				}
			}
		}
	}
	for _, child := range w.children {
		info.Children = append(info.Children, child.Snapshot())
	}
	return info
}

func (w *WidgetBase) windowRect() geometry.Rectangle {
	return widgetParentOrigin(w).rect(w.rect)
}

func (w *WidgetBase) RequestLayout() {
	if s := diagnosticWidget(w); s != nil {
		s.LayoutRequests++
	}
	w.invalidateMeasureToRoot()
	// Reach the host through the Root interface (window or popover) — never the
	// concrete *window, which is nil for a popover-hosted widget.
	if r := w.root(); r != nil {
		r.RequestLayout()
	}
}

// invalidateMeasureToRoot clears the one-entry measurement cache for this
// widget and every ancestor whose result may include it. WidgetBase does not
// need an owner/self pointer: its own cache is local and parentWidget provides
// the upward path.
func (w *WidgetBase) invalidateMeasureToRoot() {
	w.measureValid, w.arrangeValid = false, false
	for parent := w.parentWidget; parent != nil; parent = parent.Parent() {
		base := parent.base()
		base.measureValid, base.arrangeValid = false, false
	}
}

// invalidateStyleSubtree marks existing descendants without calling user code.
// The next framework use delivers the coalesced notification through Widget.
func invalidateStyleSubtree(widget Widget) {
	if widget == nil || widget.base().destroyed {
		return
	}
	widget.base().styleValid = false
	widget.base().measureValid, widget.base().arrangeValid = false, false
	for _, child := range widget.Children() {
		invalidateStyleSubtree(child)
	}
}

// ensureWidgetStyle also guards specialized layout entry points that read a
// widget's derived geometry without calling Measure (for example Scrollable).
func ensureWidgetStyle(widget Widget) bool {
	if widget == nil || widget.base().destroyed {
		return false
	}
	base := widget.base()
	if !base.styleValid {
		if s := diagnosticWidget(base); s != nil {
			s.StyleChangedCalls++
		}
		base.styleValid = true // consume before calling out; do not lose a new invalidation
		base.measureValid = false
		widget.StyleChanged()
	}
	return !base.destroyed
}

// measureWidget is the framework's cached entry point for measuring a Widget.
// Layout algorithms reach it through widgetLayoutChild, while hosts and the
// few specialized containers call it directly. The final clamp enforces the
// layout.Child contract even for application-defined widgets.
func measureWidget(widget Widget, c layout.Constraint) layout.Measurement {
	if !windowVisible(widget) || !ensureWidgetStyle(widget) {
		return layout.Measurement{}
	}
	base := widget.base()
	if base.measureValid && base.measureConstraint == c {
		if session := diagnostic.Current(); session != nil && session.WidgetsEnabled() {
			if s := diagnosticWidgetFor(session, base); s != nil {
				s.MeasureQueries++
				s.MeasureHits++
			}
		}
		return base.measureResult
	}
	if session := diagnostic.Current(); session != nil && session.WidgetsEnabled() {
		if s := diagnosticWidgetFor(session, base); s != nil {
			s.MeasureQueries++
			s.MeasureCalls++
		}
	}
	measured := widget.Measure(c)
	measured.Size = c.Clamp(measured.Size)
	base.measureConstraint = c
	base.measureResult = measured
	base.measureValid = base.styleValid && !base.destroyed
	return measured
}

func (w *WidgetBase) RequestPaint() {
	if s := diagnosticWidget(w); s != nil {
		s.PaintRequests++
	}
	// Same as RequestLayout: reach the host through Root, never through Window().
	if r := w.root(); r != nil {
		if owner, ok := r.(interface{ rootState() *rootBase }); ok && w.self != nil {
			host := owner.rootState()
			if host.frameDestroyed || host.frameSuspended {
				return
			}
			// Old allocations cannot establish invisibility while geometry or
			// state-dependent measurements may still change.
			// A shrinking bound may leave pixels from the previous screen
			// paint even when the new content is completely outside the clip.
			painted := w.lastScreenPaint != 0 && w.lastScreenPaint == host.screenPaint
			if !painted && host.screenClipValid && !host.layoutDirty && len(host.stateStyles) == 0 && !IsDrawable(w.self) {
				return
			}
		}
		_ = r.RequestPaint()
	}
}

// IsDrawable reports whether widget has a potentially drawable screen area in
// its own Paint callback. An empty allocation on the widget or any ancestor
// excludes it. Unless clipped to its allocation, a widget can still paint
// if its PaintBounds reach the inherited clip. Ancestors' PaintBounds do
// not constrain children. The query never flushes layout or queries native
// occlusion. Pending allocations may differ from this observation.
//
// Detached, hidden, destroyed and fully clipped widgets return false. Built-in
// hosts also return false before their first prepared frame and while suspended.
// Other Root implementations use their root widget's bounds and, if supplied,
// Visible state. This does not inspect container types or drawing transforms.
// True does not imply that opaque siblings or other windows leave pixels visible.
// Call on the GUI thread. RenderWidget uses its own target clip independently.
func IsDrawable(widget Widget) bool {
	if widget == nil || widget.base().destroyed || widget.base().unmounting {
		return false
	}
	root := widget.Root()
	if root == nil {
		return false
	}
	var clip geometry.Rectangle
	var target paintTarget
	if owner, ok := root.(interface{ rootState() *rootBase }); ok {
		state := owner.rootState()
		if state.frameDestroyed || state.frameSuspended || !state.screenClipValid {
			return false
		}
		clip = state.screenClip
		target = state.screenTarget
	} else {
		if host, ok := root.(interface{ Visible() bool }); ok && !host.Visible() {
			return false
		}
		content := root.Widget()
		if content == nil {
			return false
		}
		clip = content.Rect()
	}
	_, clip, _ = allocatedWidgetClips(widget, clip, &target)
	return !emptyRect(clip)
}

func allocatedWidgetClips(widget Widget, clip geometry.Rectangle, target *paintTarget) (widgetOrigin, geometry.Rectangle, geometry.Rectangle) {
	base := widget.base()
	if base.destroyed || base.unmounting || !windowVisible(widget) {
		return widgetOrigin{}, geometry.Rectangle{}, geometry.Rectangle{}
	}
	var origin widgetOrigin
	if parent := base.parentWidget; parent != nil {
		origin, _, clip = allocatedWidgetClips(parent, clip, nil)
		origin = origin.forChildren(parent)
	} else {
		origin = rootWidgetOrigin(base.parentRoot)
	}
	if emptyRect(clip) {
		return origin, clip, clip
	}
	rect := widget.Rect()
	origin = origin.child(rect.Pos)
	selfClip, childClip := paintClips(widget, origin, rect.Size, clip, target)
	return origin, selfClip, childClip
}

// liveRoot returns root, or nil if it has been destroyed — letting a host drop
// its root pointer once the widget's lifecycle ends, without a host-specific
// callback interface.
func liveRoot(root Widget) Widget {
	if root != nil && root.base().destroyed {
		return nil
	}
	return root
}

// focusWithin reports whether the host's focused widget is base or a descendant
// of it. Works for any host (window or popover) via the EventTarget interface.
func focusWithin(host EventTarget, base *WidgetBase) bool {
	for widget := host.FocusedWidget(); widget != nil; widget = widget.Parent() {
		if widget.base() == base {
			return true
		}
	}
	return false
}

func (w *WidgetBase) ConnectMount(fn func()) signal.Handle {
	return w.mount.Connect(func() {
		if w.mounting && w.self != nil && !w.destroyed && !rootClosing(w.root()) {
			fn()
		}
	})
}

func (w *WidgetBase) ConnectUnmount(fn func()) signal.Handle {
	return w.unmount.Connect(fn)
}

// IsVisible reports whether the widget and all its ancestors have Visible set.
// The widget need not be attached to a host.
func IsVisible(widget Widget) bool {
	if widget == nil {
		return false
	}
	for ; widget != nil; widget = widget.Parent() {
		if !widget.Visible() {
			return false
		}
	}
	return true
}

// IsMapped reports whether the mounted widget participates in presentation.
// Allocation, scrolling, clipping and occlusion do not affect mapping.
func IsMapped(widget Widget) bool { return widget != nil && widget.base().mapped }

// ConnectMap observes entry into presentation, before layout is guaranteed.
func (w *WidgetBase) ConnectMap(fn func()) signal.Handle { return w.connectMapping(true, fn) }

// ConnectUnmap observes departure from presentation, before Unmount if detached.
func (w *WidgetBase) ConnectUnmap(fn func()) signal.Handle { return w.connectMapping(false, fn) }

// Allocate the delivery state only for widgets with mapping listeners.
// A nested transition can restore the same bool while invalidating an emission.
type mappingSignals struct {
	changed  signal.Signal1[uint64]
	revision uint64
	notified bool
}

func (w *WidgetBase) connectMapping(mapped bool, fn func()) signal.Handle {
	if w.mapping == nil {
		w.mapping = &mappingSignals{notified: w.mapped}
	}
	m := w.mapping
	return m.changed.Connect(func(revision uint64) {
		if revision == m.revision && w.mapped == mapped && (!mapped || !rootClosing(w.root())) {
			fn()
		}
	})
}

func syncRootMapping(widget Widget) {
	if widget != nil {
		widget.base().syncMapping()
	}
}

func (w *WidgetBase) canMap() bool {
	if w.self == nil || w.mounting || w.destroyed || w.unmounting || !windowVisible(w.self) {
		return false
	}
	if parent := w.parentWidget; parent != nil {
		// An unattached adapter can provide its own Root. An ordinary parent
		// awaiting Mount must never be bypassed to reach a visible host.
		if base := parent.base(); base.self != nil || base.parentWidget != nil || base.parentRoot != nil {
			return base.mapped
		}
		if !windowVisible(parent) {
			return false
		}
	}
	root := w.root()
	if host, ok := root.(interface{ Visible() bool }); ok {
		return host.Visible()
	}
	return root != nil
}

type mappingChange struct {
	base     *WidgetBase
	revision uint64
}

func (w *WidgetBase) syncMapping() {
	// Commit the whole affected subtree before calling out. Entry is preorder,
	// exit is postorder, both preserving sibling order.
	var changes []mappingChange
	var commit func(*WidgetBase)
	commit = func(b *WidgetBase) {
		mapped := b.canMap()
		if mapped == b.mapped {
			return
		}
		b.mapped = mapped
		if m := b.mapping; m != nil {
			m.revision++
			if mapped {
				changes = append(changes, mappingChange{b, m.revision})
			}
		}
		for _, child := range b.children {
			commit(child.base())
		}
		if !mapped && b.mapping != nil {
			changes = append(changes, mappingChange{b, b.mapping.revision})
		}
	}
	commit(w)
	if len(changes) == 0 {
		return
	}
	root := w.root()
	defer beginWidgetLifecycle(root).end()
	for _, change := range changes {
		if change.base.mapping.revision == change.revision && (!change.base.mapped || !rootClosing(root)) {
			change.base.notifyMapping()
		}
	}
}

// An Unmount nested inside a sibling's Unmap must deliver its own pending
// exit before releasing the old Root. The outer batch then skips it.
func (w *WidgetBase) notifyMapping() {
	if m := w.mapping; m != nil && m.notified != w.mapped {
		m.notified = w.mapped
		m.changed.Emit(m.revision)
	}
}

func (w *WidgetBase) requestSemanticUpdate() {
	// Reserved for the inspector and automation layers.
}

// AddChild mounts child under parent. It is the low-level mounting primitive
// used by Container.AddChild and Bin.SetChild implementations. External code
// should go through those semantic entry points; as a guard, mounting on a
// Bin is refused unless the child has already been registered via SetChild
// (so a direct AddChild on a Button cannot desync its child slot).
func (w *WidgetBase) AddChild(parent, child Widget) {
	if parent == nil || parent.base() != w {
		return
	}
	if child == nil {
		return
	}
	// Bin guard: a Bin's child must be registered through SetChild first
	// (SetChild updates the slot before mounting), so bypassing it is a no-op.
	if bin, ok := parent.(Bin); ok && bin.Child() != child {
		return
	}
	child.base().setParent(child, parent)
}

// AddStructuralChild mounts a widget implementation's internal child outside
// its public Bin slot, such as a disclosure button. The implementation owns
// its layout and removal. Application content should use SetChild/AddChild.
// Parent must be the Widget implemented by this WidgetBase.
func (w *WidgetBase) AddStructuralChild(parent, child Widget) {
	if parent == nil || parent.base() != w || child == nil {
		return
	}
	child.base().setParent(child, parent)
}

func (w *WidgetBase) RemoveChild(child Widget) {
	if child == nil || child.base().parentWidget == nil || child.base().parentWidget.base() != w {
		return
	}
	child.base().setParent(child, nil)
}

// MoveChildBefore moves an existing direct child immediately before sibling.
// A nil sibling moves child to the end (frontmost in default painting).
// This is a widget-implementation helper, not a container's content API.
// It changes Children and default Snapshot order and may affect layout; it is
// not a paint-only stacking operation. Ownership, focus and mount state stay
// unchanged. A change requests layout/paint and a semantic update.
// Invalid, destroyed, identical or already-positioned children are a no-op.
func (w *WidgetBase) MoveChildBefore(child, sibling Widget) {
	w.moveChild(child, sibling, false, nil)
}

// MoveChildAfter moves an existing direct child immediately after sibling.
// A nil sibling moves child to the beginning (backmost in default painting).
// The same ownership, invalid-input and invalidation rules as MoveChildBefore
// apply. Neither method attaches children or moves them between parents.
func (w *WidgetBase) MoveChildAfter(child, sibling Widget) {
	w.moveChild(child, sibling, true, nil)
}

func (w *WidgetBase) moveChild(child, sibling Widget, after bool, layoutOwner *WidgetBase) {
	if w.destroyed || child == nil || child == sibling || child.base().destroyed {
		return
	}
	from := slices.Index(w.children, child)
	if from < 0 || child.Parent() == nil || child.Parent().base() != w {
		return
	}
	index := len(w.children)
	if sibling != nil {
		if sibling.base().destroyed || sibling.Parent() != child.Parent() {
			return
		}
		index = slices.Index(w.children, sibling)
		if index < 0 {
			return
		}
		if after {
			index++
		}
	} else if after {
		index = 0
	}
	if from < index {
		index--
	}
	if from == index {
		return
	}
	w.children = slices.Delete(w.children, from, from+1)
	w.children = slices.Insert(w.children, index, child)
	modalChanged(w.root())
	w.requestChildLayout(nil, layoutOwner)
	w.requestSemanticUpdate()
}

func (w *WidgetBase) setParent(child, parent Widget) {
	w.setParentInLayout(child, parent, nil)
}

// During Unmount the old Root remains available for cleanup. New children
// can join the detached tree, but must not acquire that Root's resources.
func childMountRoot(parent Widget) Root {
	if parent == nil {
		return nil
	}
	for p := parent; p != nil; p = p.base().parentWidget {
		if b := p.base(); b.unmounting || b.destroyed {
			return nil
		}
	}
	return parent.Root()
}

// layoutOwner accounts for its own content extent after realizing children.
// Only this operation's automatic structural notification is localized; user
// callbacks still call ordinary setters and RequestLayout.
func (w *WidgetBase) setParentInLayout(child, parent Widget, layoutOwner *WidgetBase) {
	if child == nil || child.base() != w || w.reparenting || w.unmounting {
		return
	}
	if child == parent {
		return
	}
	if parent != nil && parent.base().isDescendant(parent, child) {
		return
	}

	childBase := child.base()
	if childBase.destroyed {
		return
	}
	if childBase.parentWidget == parent && childBase.parentRoot == nil {
		return
	}
	if parent != nil && parent.base().destroyed {
		return
	}
	if w.parentRoot != nil && !releaseWidget(child) {
		return
	}
	w.reparenting = true
	defer func() { w.reparenting = false }()

	oldRoot := child.Root()
	newRoot := childMountRoot(parent)
	rootChanged := oldRoot != newRoot || w.self == nil

	if rootChanged && oldRoot != nil {
		w.emitUnmountSubtree(child)
		if h, ok := oldRoot.(EventTarget); ok && focusWithin(h, child.base()) {
			clearSubtreeFocus(h, child.base())
		}
	}
	// Lifecycle/focus callbacks may destroy either endpoint. Destruction wins;
	// never attach a dead subtree or revive a parent destroyed by Unmount.
	if w.destroyed || rootClosing(oldRoot) {
		return
	}
	w.detachInLayout(child, layoutOwner)

	if parent != nil && !parent.base().destroyed && !rootClosing(newRoot) {
		w.attachChild(parent, child, layoutOwner)
	}
	w.updateEnabled()
	// The structural change is complete. A Mount or Map handler may now
	// remove this child or move it again.
	w.reparenting = false
	if !rootChanged && oldRoot != nil {
		w.syncMapping()
		if h, ok := oldRoot.(EventTarget); ok && focusWithin(h, child.base()) {
			focused := h.FocusedWidget()
			if !h.SetFocusedWidget(focused) && h.FocusedWidget() == focused {
				h.SetFocusedWidget(nil)
			}
		}
	}
	if rootChanged && newRoot != nil && child.Parent() == parent && childMountRoot(parent) == newRoot {
		w.emitMountSubtree(child)
	}
	modalChanged(oldRoot)
	modalChanged(newRoot)
	ensureModalRoot(oldRoot)
	ensureModalRoot(newRoot)
}

func (w *WidgetBase) root() Root {
	if w == nil {
		return nil
	}
	if w.parentRoot != nil {
		return w.parentRoot
	}
	if w.parentWidget != nil {
		return w.parentWidget.Root()
	}
	return nil
}

func (w *WidgetBase) attachRoot(root Root, child Widget) {
	if child == nil || child.base() != w {
		return
	}
	w.parentWidget = nil
	w.parentRoot = root
	w.updateEnabled()
	invalidateStyleSubtree(child)
	w.emitMountSubtree(child)
}

func (w *WidgetBase) detachRoot(child Widget) {
	if child == nil || child.base() != w {
		return
	}
	oldRoot := child.Root()
	if oldRoot != nil {
		w.emitUnmountSubtree(child)
		if h, ok := oldRoot.(EventTarget); ok && focusWithin(h, child.base()) {
			clearSubtreeFocus(h, child.base())
		}
	}
	w.detach(child)
	w.updateEnabled()
}

func (w *WidgetBase) attachChild(parent, child Widget, layoutOwner *WidgetBase) {
	if child == nil || child.base() != w {
		return
	}
	parentBase := parent.base()
	w.parentWidget = parent
	w.parentRoot = nil
	parentBase.children = append(parentBase.children, child)
	modalChanged(parent.Root())
	invalidateStyleSubtree(child)
	parentBase.requestChildLayout(parent, layoutOwner)
	parentBase.requestSemanticUpdate()
}

func (w *WidgetBase) detach(child Widget) {
	w.detachInLayout(child, nil)
}

func (w *WidgetBase) detachInLayout(child Widget, layoutOwner *WidgetBase) {
	if child == nil || child.base() != w {
		return
	}
	if w.parentWidget != nil {
		parent := w.parentWidget
		parentBase := parent.base()
		index := slices.Index(parentBase.children, child)
		if index >= 0 {
			parentBase.children = slices.Delete(parentBase.children, index, index+1)
		}
		modalChanged(parent.Root())
		w.parentWidget = nil
		parentBase.requestChildLayout(parent, layoutOwner)
		parentBase.requestSemanticUpdate()
		return
	}
	if w.parentRoot != nil {
		// A host's root widget is owned by the host and managed through its
		// SetWidget; detaching it any other way just severs the back-link here.
		w.parentRoot = nil
	}
}

// Structural edits within a row being unbound invalidate its local caches,
// but cannot affect its former owner's desired size. Explicit RequestLayout
// calls are never intercepted, including calls made by lifecycle callbacks.
func (w *WidgetBase) requestChildLayout(widget Widget, layoutOwner *WidgetBase) {
	for current := w; current != nil; {
		if current == layoutOwner || current.recyclingChildren {
			for local := w; ; local = local.parentWidget.base() {
				local.measureValid, local.arrangeValid = false, false
				if local == current {
					break
				}
			}
			w.RequestPaint()
			return
		}
		if current.parentWidget == nil {
			break
		}
		current = current.parentWidget.base()
	}
	if widget != nil {
		widget.RequestLayout()
	} else {
		w.RequestLayout()
	}
}

func (w *WidgetBase) destroy(widget Widget) {
	if widget == nil || widget.base() != w || w.destroyed {
		return
	}
	// Publish final destruction before callbacks so recursive destruction and
	// reattachment from Unmount cannot resurrect this object.
	w.destroyed = true
	if w.unmounting {
		// The active traversal owns the old links until Unmount returns.
		return
	}
	w.finishWidgetDestroy(widget)
}

func (w *WidgetBase) finishWidgetDestroy(widget Widget) {
	oldRoot := widget.Root()
	if oldRoot != nil {
		w.emitUnmountSubtree(widget)
		if h, ok := oldRoot.(EventTarget); ok && focusWithin(h, widget.base()) {
			clearSubtreeFocus(h, widget.base())
		}
	}
	w.detach(widget)
	if w.modal != nil {
		w.modal.Destroy()
	}

	for _, child := range slices.Clone(w.children) {
		if child.Parent() == widget {
			child.base().destroy(child)
		}
	}

	w.children = nil
	w.controllers = nil
	w.layoutManager = nil
	w.measureValid = false
}

func (w *WidgetBase) emitMountSubtree(widget Widget) {
	root := w.root()
	defer beginWidgetLifecycle(root).end()
	w.mountTree(widget, root)
}

func (w *WidgetBase) mountTree(widget Widget, root Root) {
	if widget == nil || widget.base() != w || w.destroyed || w.self != nil {
		return
	}
	w.mounting = true
	w.self = widget
	if w.modal != nil {
		w.modal.mount()
	}
	for _, controller := range w.controllers {
		if owned, ok := controller.(interface{ setWidget(Widget) }); ok {
			owned.setWidget(widget)
		}
	}
	w.mount.Emit()
	if !w.destroyed && w.self == widget && widget.Root() == root {
		for _, child := range slices.Clone(w.children) {
			if rootClosing(root) || w.self != widget || w.destroyed {
				break
			}
			if child.Parent() == widget {
				child.base().mountTree(child, root)
			}
		}
	}
	w.mounting = false
	if !rootClosing(root) {
		w.syncMapping()
	}
}

func (w *WidgetBase) emitUnmountSubtree(widget Widget) {
	defer beginWidgetLifecycle(w.root()).end()
	w.unmountTree(widget)
}

func (w *WidgetBase) unmountTree(widget Widget) {
	if widget == nil || widget.base() != w || w.self == nil || w.unmounting {
		return
	}
	alreadyDestroying := w.destroyed
	w.unmounting = true
	w.syncMapping()
	modalChanged(w.root())
	if w.modal != nil {
		w.modal.unmount()
	}
	if owner, ok := w.root().(interface{ rootState() *rootBase }); ok {
		delete(owner.rootState().stateStyles, widget)
	}
	w.updateState(style.Hovered|style.Pressed|style.DropActive, false)
	defer func() { w.unmounting = false }()
	cancelTooltipSubtree(w.root(), widget)
	cancelGestureSubtree(w.root(), widget)
	for _, child := range slices.Clone(w.children) {
		if child.Parent() == widget {
			child.base().unmountTree(child)
		}
	}
	w.notifyMapping()
	w.unmount.Emit()
	for _, controller := range w.controllers {
		if owned, ok := controller.(interface{ setWidget(Widget) }); ok {
			owned.setWidget(nil)
		}
	}
	w.self = nil
	w.lastScreenPaint = 0
	if w.destroyed && !alreadyDestroying {
		w.finishWidgetDestroy(widget)
	}
}

func (w *WidgetBase) isDescendant(widget, ancestor Widget) bool {
	for widget != nil {
		if widget == ancestor {
			return true
		}
		widget = widget.Parent()
	}
	return false
}

func (w *WidgetBase) setFocused(focused bool) {
	if w.Focused() == focused {
		return
	}
	w.updateState(style.Focused, focused)
	w.focusedSignal.Emit(focused)
	w.requestSemanticUpdate()
}

func (w *WidgetBase) setContainsFocus(containsFocus bool) {
	if w.ContainsFocus() == containsFocus {
		return
	}
	w.updateState(style.ContainsFocus, containsFocus)
	w.containsFocusSignal.Emit(containsFocus)
	w.requestSemanticUpdate()
}

func (w *WidgetBase) handleCrossing(ctx CrossingContext) {
	if ctx.Type() == CrossingPointer {
		if ctx.Mode() == CrossingContains {
			w.updateState(style.Hovered, ctx.Direction() == CrossingEnter)
		}
		return
	}
	if ctx.Type() != CrossingFocus {
		return
	}
	switch ctx.Mode() {
	case CrossingTarget:
		w.setFocused(ctx.Direction() == CrossingEnter)
	case CrossingContains:
		w.setContainsFocus(ctx.Direction() == CrossingEnter)
	}
}

func (w *WidgetBase) visibleChildren() []layout.Child {
	children := make([]layout.Child, 0, len(w.children))
	for _, child := range w.children {
		if windowVisible(child) {
			children = append(children, widgetLayoutChild{widget: child})
		}
	}
	return children
}

const widgetOwnedStates = style.Pressed | style.Selected | style.Checked | style.Mixed | style.DropActive

// State returns the widget's simultaneous effective states. Hovered includes
// descendants. Disabled and FocusVisible are derived from the existing enabled
// and host-focus facts, rather than separately writable copies of them.
func (w *WidgetBase) State() style.State {
	state := w.state
	if !w.isEnabled() {
		return (state | style.Disabled) &^ (style.Hovered | style.Pressed | style.Focused | style.ContainsFocus | style.FocusVisible | style.DropActive)
	}
	if w.FocusVisible() {
		state |= style.FocusVisible
	}
	return state
}

// SetState updates implementation-owned display flags. It does not activate,
// select or check a business model. Use a control's dedicated setter for that.
// Only Pressed, Selected, Checked, Mixed and DropActive are writable here;
// passing host-owned or unknown flags panics. Normal is a no-op. Like Paint,
// this helper is for widget implementations, on the GUI thread.
func (w *WidgetBase) SetState(flags style.State, enabled bool) {
	if flags&^widgetOwnedStates != 0 {
		panic("gui: widget state contains reserved or unknown flags")
	}
	if w.destroyed {
		return
	}
	if !w.isEnabled() {
		flags &^= style.Pressed | style.DropActive
	}
	w.updateState(flags, enabled)
}

func (w *WidgetBase) updateState(flags style.State, enabled bool) {
	next := w.state &^ flags
	if enabled {
		next |= flags
	}
	if next == w.state {
		return
	}
	w.state = next
	w.invalidateState()
}

// Retain the last measurement until the next frame can compare the new style.
// Pointer crossing must not mark otherwise valid chrome geometry dirty mid-event.
func (w *WidgetBase) invalidateState() {
	w.styleValid = false
	if w.unmounting {
		w.measureValid = false
		return
	}
	if owner, ok := w.root().(interface{ rootState() *rootBase }); ok && w.self != nil {
		host := owner.rootState()
		if host.stateStyles == nil {
			host.stateStyles = make(map[Widget]stateMeasurement)
		}
		if _, pending := host.stateStyles[w.self]; !pending {
			host.stateStyles[w.self] = stateMeasurement{w.measureConstraint, w.measureResult, w.measureValid}
		}
		w.RequestPaint()
	} else {
		w.RequestLayout()
	}
	w.requestSemanticUpdate()
}

// widgetLayoutChild adapts a GUI Widget to the pure layout.Child contract and
// funnels framework-owned child measurement through WidgetBase's cache.
type widgetLayoutChild struct {
	widget Widget
}

func (c widgetLayoutChild) Measure(constraint layout.Constraint) layout.Measurement {
	return measureWidget(c.widget, constraint)
}

func (c widgetLayoutChild) Arrange(rect geometry.Rectangle) {
	c.widget.Arrange(rect)
}

func (c widgetLayoutChild) MainWeight() float32 {
	return c.widget.MainWeight()
}

// Pick returns the deepest visible Widget at point in widget-local DIP, or
// nil. It uses the same bounds clipping and child order as event delivery.
// It searches only this subtree, not covering siblings or window decorations,
// and causes no input, hover or focus changes.
func Pick(widget Widget, point geometry.Point) Widget {
	if widget == nil {
		return nil
	}
	origin := widgetCoordinates(widget)
	offset := origin.point()
	return pickWidget(widget, float64(offset.X)+float64(point.X)*origin.factor(), float64(offset.Y)+float64(point.Y)*origin.factor(), origin)
}

// pickWidget uses the same projected origin as painting and snapshots. The
// input position stays in the initial coordinate space throughout traversal.
func pickWidget(widget Widget, x, y float64, origin widgetOrigin) Widget {
	if widget == nil || widget.base().destroyed || !windowVisible(widget) ||
		!containsPointAt(geometry.Rectangle{Pos: origin.point(), Size: scaleSize(widget.Rect().Size, float32(origin.factor()))}, x, y) {
		return nil
	}
	children := widget.Children()
	for i := len(children) - 1; i >= 0; i-- {
		child := children[i]
		if child == nil {
			continue
		}
		if target := pickWidget(child, x, y, origin.forChildren(widget).child(child.Rect().Pos)); target != nil {
			return target
		}
	}
	return widget
}

// RenderWidget repaints widget and its visible descendants into an independent
// transparent image. It uses the current allocation, not the previous displayed
// frame, and excludes ancestors, siblings and native window decorations.
// The image origin is (0, 0); dimensions are ceil(allocation * scale).
// A zero scale uses the host's current physical-pixels-per-DIP scale.
//
// Call on the GUI thread, outside Paint, after the widget has an allocation.
// A pending layout is not flushed: this renders its currently allocated size.
// This does not mount, arrange or move widgets. Paint must obey its
// normal contract, including not mutating the tree. Drawing/resource failures
// are returned; panics in Paint propagate after drawing state is restored.
func RenderWidget(widget Widget, scale float32) (image.Image, error) {
	if widget == nil || widget.base().destroyed || !windowVisible(widget) {
		return nil, fmt.Errorf("gui: render unavailable widget")
	}
	host, ok := widget.Root().(interface {
		renderWidgetImage(Widget, float32) (image.Image, error)
	})
	if !ok {
		return nil, fmt.Errorf("gui: render widget without a rendering host")
	}
	return host.renderWidgetImage(widget, scale)
}

// FindWidget returns the currently mounted widget with id under root. A missing
// or empty id returns nil. Call on the GUI thread; the returned widget is
// borrowed from its Root and may become invalid after a tree update.
func FindWidget(root Root, id string) Widget {
	if root == nil || id == "" {
		return nil
	}
	var found Widget
	visitWidgetTree(root, func(widget Widget) bool {
		if widget.ID() != id {
			return true
		}
		found = widget
		return false
	})
	return found
}

// FindWidgetsByName returns every currently mounted widget with the given
// nonempty Name in traversal order. Names need not be unique within a Root.
func FindWidgetsByName(root Root, name string) []Widget {
	if root == nil || name == "" {
		return nil
	}
	var matches []Widget
	visitWidgetTree(root, func(widget Widget) bool {
		if widget.Name() == name {
			matches = append(matches, widget)
		}
		return true
	})
	return matches
}

// visitWidgetTree traverses the actual tree, including internal widgets that
// a semantic Snapshot may deliberately omit. Returning false stops traversal.
func visitWidgetTree(root Root, visit func(Widget) bool) {
	var walk func(Widget) bool
	walk = func(widget Widget) bool {
		if widget == nil || widget.base().destroyed {
			return true
		}
		if !visit(widget) {
			return false
		}
		for _, child := range widget.Children() {
			if !walk(child) {
				return false
			}
		}
		return true
	}
	if root != nil {
		walk(root.Widget())
	}
}

func (w *WidgetBase) Enabled() bool { return !w.disabled }

// IsEnabled reports whether widget and all its ancestors are enabled. A nil
// widget returns false. Visibility, mounting and focusability are independent;
// like other widget queries, call this on the GUI thread.
func IsEnabled(widget Widget) bool { return widget != nil && widget.base().isEnabled() }

func (w *WidgetBase) isEnabled() bool { return !w.disabled && !w.inheritedDisabled }

func (w *WidgetBase) SetEnabled(enabled bool) {
	if w.destroyed || w.disabled == !enabled {
		return
	}
	oldEnabled := w.isEnabled()
	w.disabled = !enabled
	w.propagateEnabled(oldEnabled)
}

// Reparenting publishes only the final parent's restriction, never a temporary
// enable while the widget is being detached from its old parent.
func (w *WidgetBase) updateEnabled() {
	oldEnabled := w.isEnabled()
	w.inheritedDisabled = w.parentWidget != nil && !IsEnabled(w.parentWidget)
	w.propagateEnabled(oldEnabled)
}

type enabledChange struct {
	base     *WidgetBase
	revision uint64
}

func (w *WidgetBase) propagateEnabled(oldEnabled bool) {
	var changes []enabledChange
	var commit func(*WidgetBase, bool)
	commit = func(base *WidgetBase, old bool) {
		if base.destroyed || base.isEnabled() == old {
			return
		}
		base.enabledRevision++
		if !base.isEnabled() {
			base.state &^= style.Hovered | style.Pressed | style.DropActive
		}
		base.styleValid, base.measureValid, base.arrangeValid = false, false, false
		changes = append(changes, enabledChange{base, base.enabledRevision})
		for _, child := range base.children {
			b := child.base()
			before := b.isEnabled()
			b.inheritedDisabled = !base.isEnabled()
			commit(b, before)
		}
	}
	// All state and cache invalidations are visible before cancellation invokes
	// user code. StyleChanged itself stays deferred to the framework use path.
	commit(w, oldEnabled)
	if len(changes) == 0 {
		return
	}
	root := w.root()
	notifyRootContext(root)
	w.RequestLayout()
	w.requestSemanticUpdate()
	if !w.isEnabled() {
		w.cancelDisabledInput()
	}
	for _, change := range changes {
		b := change.base
		for _, controller := range slices.Clone(b.controllers) {
			if b.destroyed || b.isEnabled() || b.enabledRevision != change.revision || b.root() != root {
				break
			}
			if controller != nil && slices.Contains(b.controllers, controller) {
				controller.Reset()
			}
		}
	}
	notifyDragControllersChanged(root)
	refreshEnabledHover(root)
}

// Host-level state is cancelled once for the affected subtree. Each changed
// node resets its own controllers separately, with reentrant lifetime checks.
func (w *WidgetBase) cancelDisabledInput() {
	root := w.root()
	revision := w.enabledRevision
	current := func() bool {
		return !w.destroyed && !w.isEnabled() && w.enabledRevision == revision && w.root() == root
	}
	if w.self != nil {
		cancelGestureSubtree(root, w.self)
	}
	if !current() {
		return
	}
	if host, ok := root.(EventTarget); ok && focusWithin(host, w) {
		host.SetFocusedWidget(nil)
	}
	if !current() {
		return
	}
	if host, ok := root.(interface{ rootState() *rootBase }); ok {
		b := host.rootState()
		path := b.dispatcher.hoverPath
		for i, widget := range path {
			if !IsEnabled(widget) {
				b.dispatcher.updatePointerHoverPath(slices.Clone(path[:i]), b.dispatcher.pointerEvent)
				break
			}
		}
		if !current() {
			return
		}
		if target := b.dragTarget.target; target != nil && target.owner != nil && !IsEnabled(target.owner) {
			state := b.dragTarget
			b.leaveDragTarget()
			if state.reading && state.offer != nil {
				_ = state.offer.Finish(0)
			}
		}
		if !current() {
			return
		}
		b.clearDisabledDragMotion()
		if !current() {
			return
		}
		// A manually handed-off source need not be registered as a controller.
		if app := b.app; app != nil && app.dragSession != nil {
			run := app.dragSession
			if run.widget != nil && run.widget.Root() == root && !IsEnabled(run.widget) {
				run.cancel()
			}
		}
	}
}

func refreshEnabledHover(root Root) {
	if host, ok := root.(interface{ rootState() *rootBase }); ok {
		d := &host.rootState().dispatcher
		if d.pointerInside {
			if target, ok := root.(EventTarget); ok {
				d.updateHover(target, root.Widget(), d.pointerEvent)
			}
		}
	}
	if host, ok := root.(interface{ applyCursor() }); ok {
		host.applyCursor()
	}
}

// Keep enabled ancestors' contains-hover state without making a disabled leaf
// an interactive target.
func enabledHoverPath(path []Widget) []Widget {
	for i, widget := range path {
		if !IsEnabled(widget) {
			return path[:i]
		}
	}
	return path
}

func enabledAncestor(widget Widget) Widget {
	for widget != nil && !IsEnabled(widget) {
		widget = widget.Parent()
	}
	return widget
}

// windowVisible is the common layout, paint, picking and focus participation
// gate. A composite may keep its public visibility preference while hiding
// its underlying WidgetBase. External presentation also keeps it mounted.
func windowVisible(widget Widget) bool {
	return widget != nil && widget.Visible() && !widget.base().windowHidden && !widget.base().hidden
}
func (w *WidgetBase) setWindowHidden(hidden bool) {
	if w.windowHidden == hidden {
		return
	}
	w.windowHidden = hidden
	defer w.syncMapping()
	if hidden {
		cancelTooltipSubtree(w.root(), w.self)
		cancelGestureSubtree(w.root(), w.self)
		if h, ok := w.root().(EventTarget); ok && focusWithin(h, w) {
			clearSubtreeFocus(h, w)
		}
	}
	w.rect = geometry.Rectangle{}
	w.RequestLayout()
	w.requestSemanticUpdate()
}
