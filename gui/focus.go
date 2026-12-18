package gui

import (
	"slices"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/events"
)

// focusContainmentAllowed reads the live parent chain. Permissions are local
// settings; reparenting never publishes a cached or transient inherited value.
func focusContainmentAllowed(widget Widget) bool {
	if widget == nil {
		return false
	}
	for current := widget; current != nil; current = current.Parent() {
		if current.base().destroyed || !current.CanContainFocus() {
			return false
		}
	}
	return true
}

// focusEligible is shared by host requests and modal selection/restoration.
// The requesting host separately checks ownership and its own lifetime.
func focusEligible(widget Widget) bool {
	return widget != nil && !widget.base().destroyed && widget.Root() != nil && widget.Focusable() &&
		IsEnabled(widget) && visibleInTree(widget) && focusContainmentAllowed(widget) &&
		modalWidgetAllowed(widget)
}

// setFocusVisible changes the host's input mode, not its logical focus. The
// current widget needs repainting even when focus stays on the same target.
func setFocusVisible(host EventTarget, visible bool) {
	owner, ok := host.(interface{ rootState() *rootBase })
	if !ok {
		return
	}
	state := owner.rootState()
	if state.focusVisible == visible {
		return
	}
	state.focusVisible = visible
	if focused := host.FocusedWidget(); focused != nil && !focused.base().destroyed {
		focused.base().invalidateState()
		focused.base().requestSemanticUpdate()
	}
}

// navigateTab is the default key fallback, after controllers and shortcuts.
// Rebuild the order from the live tree on each key: tree changes need no
// separate focus chain or invalidation protocol.
func (d *EventDispatcher) navigateTab(host EventTarget, event events.Event) {
	key, ok := event.(events.KeyEvent)
	if !ok || key.EventType != events.KeyDown || key.Key != events.KeyTab ||
		(key.Modifiers != 0 && key.Modifiers != events.ModifierShift) ||
		(key.Handled != nil && *key.Handled) {
		return
	}

	var candidates []Widget
	var visit func(Widget)
	visit = func(widget Widget) {
		if widget == nil || widget.base().destroyed || !windowVisible(widget) || !IsEnabled(widget) || widget.Root() == nil || !widget.CanContainFocus() {
			return
		}
		if widget.Focusable() {
			candidates = append(candidates, widget)
		}
		for _, child := range widget.Children() {
			visit(child)
		}
	}
	if scope := modalScopeOf(host); scope != nil {
		if focusContainmentAllowed(scope.widget) {
			visit(scope.widget)
		}
	} else {
		visit(host.Widget())
		visit(d.decoration)
	}
	if len(candidates) == 0 {
		if modalScopeOf(host) != nil {
			key.PreventDefault()
		}
		return
	}

	current := host.FocusedWidget()
	index := slices.Index(candidates, current)
	if key.Modifiers == events.ModifierShift {
		if index < 0 {
			index = 0
		}
		index = (index + len(candidates) - 1) % len(candidates)
	} else {
		index = (index + 1) % len(candidates)
	}
	next := candidates[index]
	// Focus callbacks must observe the new mode. A single candidate also turns
	// on the hint without emitting another focus notification.
	setFocusVisible(host, true)
	if next != current && !host.SetFocusedWidget(next) {
		return
	}
	key.PreventDefault()
	// Focus notifications may remove the target or deliberately redirect focus.
	if host.FocusedWidget() == next && !next.base().destroyed && next.Root() != nil {
		revealFocusedWidget(host, next)
		if tips := tooltipsFor(host); tips != nil {
			tips.afterTab(host)
		}
	}
}

func revealFocusedWidget(host EventTarget, target Widget) {
	visitFocusScrolls(host, target, func(scroll *ScrollView) bool {
		scroll.ScrollIntoView(scroll.focusContentRect(target.base().windowRect()))
		return true
	})
}

// Visit inner viewports first so each outer one sees the updated geometry.
// Only visit the current tree. Virtual records are not materialized.
func visitFocusScrolls(host EventTarget, target Widget, visit func(*ScrollView) bool) {
	root := target.Root()
	for parent := target.Parent(); parent != nil; parent = parent.Parent() {
		if host.FocusedWidget() != target || target.base().destroyed || root == nil || target.Root() != root {
			return
		}
		scroll, ok := parent.(*ScrollView)
		if !ok || scroll.content == nil || !target.base().isDescendant(target, scroll.content) {
			continue
		}
		if !visit(scroll) {
			return
		}
	}
}

// Map a window-local target to the unscrolled coordinates of ScrollIntoView.
func (sv *ScrollView) focusContentRect(bounds geometry.Rectangle) geometry.Rectangle {
	origin := widgetCoordinates(sv.content)
	rect := geometry.Rectangle{Pos: origin.localPoint(bounds.Pos), Size: unscaleSize(bounds.Size, float32(origin.factor()))}
	if scrollingWidget(sv.content) != nil {
		// Scrollable places visible children inside a fixed viewport-sized
		// content widget. Its origin does not include the scrolling offset.
		rect.X += sv.ScrollX()
		rect.Y += sv.ScrollY()
	}
	return rect
}
