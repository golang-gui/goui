package gui

import (
	"errors"
	"fmt"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/style"
)

// MenuButtonInfoKey identifies MenuButtonInfo in semantic snapshots.
const MenuButtonInfoKey = "goui.menuButton"

// MenuButtonInfo describes menu availability and presentation without exposing
// the borrowed presenter, model or group object in semantic snapshots.
type MenuButtonInfo struct {
	HasMenu bool `json:"hasMenu"`
	Opened  bool `json:"opened"`
	Grouped bool `json:"grouped"`
}

// MenuButton opens a modeless, automatically dismissed menu. When its anchor
// holds focus, it forwards menu keys through the popover's event path. Pointer
// opening respects FocusOnPointer; opening without anchor focus remains usable
// by pointer and does not redirect the owner's keyboard input.
// The nearest MenuButtonGroup ancestor provides local menu switching.
type MenuButton struct {
	WidgetBase
	content        Widget
	padding        geometry.Insets
	menu           MenuModel
	pm             *PopoverMenu
	click          *ClickEventController
	motion         *menuButtonMotionController
	motionPosition geometry.Point
	motionValid    bool
	linkedGroup    *MenuButtonGroup
	revision       uint64
	closed         signal.Signal1[uint64]
	openError      signal.Signal2[error, uint64]
}

type menuOpenSource uint8

const (
	menuOpenExplicit menuOpenSource = iota
	menuOpenKeyboard
	menuOpenPointer
)

func NewMenuButton() *MenuButton {
	b := &MenuButton{padding: geometry.UniformInsets(defaultButtonPadding)}
	b.SetFocusable(true)
	b.ConnectFocused(func(focused bool) {
		if !focused {
			b.Close()
		}
		b.RequestPaint()
	})
	b.SetLayoutManager(buttonContentLayout{})
	b.motion = &menuButtonMotionController{MotionEventController: NewMotionEventController(), button: b}
	b.motion.SetPhase(PhaseBubble)
	b.motion.ConnectMotion(func(_ EventContext, info MotionInfo) {
		if b.Destroyed() {
			return
		}
		// Native systems can resend motion after a popup changes without moving
		// the pointer. Keep keyboard navigation until its owner position changes.
		position := absOrigin(b)
		position.X += info.Position.X
		position.Y += info.Position.Y
		if b.motionValid && b.motionPosition == position {
			return
		}
		b.motionPosition, b.motionValid = position, true
		if b.Opened() || b.Group() == nil || b.Destroyed() || !IsEnabled(b) {
			return
		}
		if active := b.activeGroupMenu(); active != nil && active != b {
			active.switchMenu(b, menuOpenPointer)
		}
	})
	b.AddEventController(b.motion)
	b.click = NewClickEventController()
	b.click.ConnectPressedChanged(b.setPressed)
	b.click.ConnectPressed(func(ctx EventContext, _ ClickInfo) { ctx.StopPropagation() })
	b.click.ConnectClicked(func(ctx EventContext, _ ClickInfo) {
		b.toggleMenu(menuOpenPointer)
		ctx.StopPropagation()
	})
	b.AddEventController(b.click)
	keys := NewKeyEventController()
	keys.SetPhase(PhaseCapture)
	keys.ConnectKeyDown(b.menuKey)
	b.AddEventController(keys)
	addButtonKeys(b, b.openMenu)
	return b
}

// Padding returns the per-edge content inset in DIP.
func (b *MenuButton) Padding() geometry.Insets { return b.padding }

// SetPadding sets the per-edge content inset in DIP. Negative and non-finite
// edges become zero, matching Button.SetPadding.
func (b *MenuButton) SetPadding(padding geometry.Insets) {
	padding = normalizeInsets(padding)
	if b.padding == padding {
		return
	}
	b.padding = padding
	b.RequestLayout()
}

func (b *MenuButton) SetChild(child Widget) {
	if b.content == child {
		return
	}
	if b.content != nil {
		b.WidgetBase.RemoveChild(b.content)
	}
	b.content = child
	if child != nil {
		b.WidgetBase.AddChild(b, child)
	}
	b.requestChildLayout(b, nil)
}
func (b *MenuButton) Child() Widget { return b.content }

// SetMenu installs the model, even when it is the current instance. Declarative
// callers should skip installation when only action callbacks have changed.
func (b *MenuButton) SetMenu(m MenuModel) {
	if b.Destroyed() {
		return
	}
	b.revision++
	b.menu = m
	if b.pm != nil {
		b.pm.SetMenu(m)
		if !b.hasMenu() {
			b.Close()
		}
	}
	b.RequestPaint()
}
func (b *MenuButton) Menu() MenuModel { return b.menu }

// Group returns the nearest menu group ancestor, or nil for an independent button.
func (b *MenuButton) Group() *MenuButtonGroup {
	if b.Destroyed() {
		return nil
	}
	for parent := b.Parent(); parent != nil; parent = parent.Parent() {
		if group, ok := parent.(*MenuButtonGroup); ok {
			return group
		}
	}
	return nil
}
func (b *MenuButton) Opened() bool { return b.pm != nil && b.pm.Visible() }

// Open shows an available menu and returns opening failures directly. Empty,
// hidden or disabled buttons are a no-op. It does not emit OpenError.
func (b *MenuButton) Open() error {
	return b.open(menuOpenExplicit)
}

func (b *MenuButton) open(source menuOpenSource) error {
	if b.Destroyed() {
		return fmt.Errorf("menu-button: destroyed")
	}
	if !IsEnabled(b) || !visibleInTree(b) || !b.hasMenu() || b.Opened() {
		return nil
	}
	if previous := b.activeGroupMenu(); previous != nil && previous != b {
		return previous.switchMenu(b, source)
	}
	return b.showMenu(source)
}

func (b *MenuButton) showMenu(source menuOpenSource) error {
	b.revision++
	revision := b.revision
	if b.pm == nil {
		b.pm = NewPopoverMenu(b)
		b.pm.SetModal(false)
		b.pm.ConnectError(func(err error) { b.openError.Emit(err, b.revision) })
		b.pm.ConnectClosed(func() {
			b.revision++
			if !b.Opened() {
				b.linkedGroup = nil
			}
			b.RequestPaint()
			b.closed.Emit(b.revision)
		})
	}
	b.pm.SetMenu(b.menu)
	if host, ok := b.Root().(EventTarget); ok && focusEligible(b) && (source != menuOpenPointer || b.FocusOnPointer()) {
		if !host.SetFocusedWidget(b) {
			return fmt.Errorf("menu-button: anchor cannot receive focus")
		}
	}
	if b.Destroyed() || b.revision != revision {
		return fmt.Errorf("menu-button: opening superseded")
	}
	if err := b.pm.show(PopoverPlacementBottom, geometry.Point{}); err != nil {
		return err
	}
	if b.Destroyed() || b.revision != revision || !b.Opened() {
		return fmt.Errorf("menu-button: released while opening")
	}
	b.linkedGroup = b.Group()
	b.RequestPaint()
	return nil
}

func (b *MenuButton) Close() {
	if b.pm != nil {
		b.pm.Hide()
	}
	b.setPressed(false)
}
func (b *MenuButton) ConnectClosed(fn func()) signal.Handle {
	return b.closed.Connect(func(revision uint64) {
		if !b.Destroyed() && b.revision == revision {
			fn()
		}
	})
}

// ConnectOpenError reports failures from user input, once per failed attempt.
// Open returns its error without notifying this signal.
func (b *MenuButton) ConnectOpenError(fn func(error)) signal.Handle {
	return b.openError.Connect(func(err error, revision uint64) {
		if !b.Destroyed() && b.revision == revision {
			fn(err)
		}
	})
}
func (b *MenuButton) openFromInput(source menuOpenSource) {
	revision := b.revision
	if err := b.open(source); err != nil && !errors.Is(err, ErrPopoverSuperseded) && !b.Destroyed() && b.revision == revision+1 {
		b.openError.Emit(err, b.revision)
	}
}
func (b *MenuButton) openMenu() {
	b.toggleMenu(menuOpenKeyboard)
}

func (b *MenuButton) toggleMenu(source menuOpenSource) {
	if b.Opened() {
		b.Close()
	} else {
		b.openFromInput(source)
	}
}

func (b *MenuButton) hasMenu() bool {
	if b.menu != nil {
		for i := 0; i < b.menu.ItemsCount(); i++ {
			if item := b.menu.ItemAt(i); item != nil && item.Visible() && !item.Separator() {
				return true
			}
		}
	}
	return false
}
func (b *MenuButton) activeGroupMenu() *MenuButton {
	if b.Group() == nil || b.Root() == nil {
		return nil
	}
	owner, ok := anchorSurface(b)
	if !ok {
		return nil
	}
	for _, p := range owner.Popovers() {
		candidate, ok := p.Anchor().(*MenuButton)
		if ok && candidate != b && candidate.Root() == b.Root() && candidate.Group() == b.Group() && candidate.linkedGroup == b.Group() && candidate.Opened() {
			return candidate
		}
	}
	return nil
}

// switchMenu closes the old surface before opening the candidate. A callback
// that changes either endpoint or shows another surface cancels this switch.
func (b *MenuButton) switchMenu(next *MenuButton, source menuOpenSource) error {
	group, root := b.linkedGroup, b.Root()
	if group == nil || b.Group() != group || !b.Opened() || next == nil || next == b || next.Group() != group || next.Root() != root || !IsEnabled(next) || !visibleInTree(next) || !next.hasMenu() {
		return nil
	}
	owner, ok := anchorSurface(b)
	if !ok {
		return nil
	}
	w := surfaceCore(owner)
	shown := uint64(0)
	if w != nil {
		shown = w.popoversShown
	}
	previous, candidate := b.revision, next.revision
	b.Close()
	if b.Destroyed() || next.Destroyed() || b.revision != previous+1 || next.revision != candidate || b.Root() != root || next.Root() != root || b.Group() != group || next.Group() != group || w != nil && (w.destroyed || w.popoversShown != shown) {
		return nil
	}
	if source != menuOpenExplicit {
		next.openFromInput(source)
		return nil
	}
	return next.open(source)
}

func (b *MenuButton) neighbor(direction int) *MenuButton {
	if b.linkedGroup == nil || b.Root() == nil {
		return nil
	}
	var members []*MenuButton
	var walk func(Widget)
	walk = func(widget Widget) {
		if widget == nil || !widget.Visible() || widget.base().destroyed {
			return
		}
		if group, ok := widget.(*MenuButtonGroup); ok && group != b.linkedGroup {
			return
		}
		if candidate, ok := widget.(*MenuButton); ok && candidate.Group() == b.linkedGroup && IsEnabled(candidate) && candidate.hasMenu() {
			members = append(members, candidate)
		}
		for _, child := range widget.Children() {
			walk(child)
		}
	}
	walk(b.linkedGroup)
	for i, member := range members {
		if member == b && len(members) > 1 {
			return members[(i+direction+len(members))%len(members)]
		}
	}
	return nil
}
func (b *MenuButton) menuKey(ctx EventContext, event events.KeyEvent) {
	if !b.Opened() || !b.Focused() {
		return
	}
	if event.Key == events.KeyTab && (event.Modifiers == 0 || event.Modifiers == events.ModifierShift) {
		b.Close()
		return
	}
	if event.Modifiers != 0 {
		return
	}
	switch event.Key {
	case events.KeyArrowDown, events.KeyArrowUp, events.KeyHome, events.KeyEnd, events.KeyEnter, events.KeySpace, events.KeyArrowLeft, events.KeyArrowRight, events.KeyEscape:
	default:
		return
	}
	handled := false
	forwarded := event
	forwarded.Handled = &handled
	if err := b.pm.popover.DispatchEvent(forwarded); err != nil {
		return
	}
	if !handled && (event.Key == events.KeyArrowLeft || event.Key == events.KeyArrowRight) {
		direction := 1
		if event.Key == events.KeyArrowLeft {
			direction = -1
		}
		if next := b.neighbor(direction); next != nil {
			b.switchMenu(next, menuOpenKeyboard)
			handled = true
		}
	}
	if handled {
		event.PreventDefault()
		ctx.StopPropagation()
	}
}

func (b *MenuButton) Measure(c layout.Constraint) layout.Measurement {
	if !b.Visible() {
		return layout.Measurement{}
	}
	return measureButtonContent(&b.WidgetBase, c, b.padding, 0)
}
func (b *MenuButton) Arrange(rect geometry.Rectangle) {
	b.rect = rect
	if manager := b.LayoutManager(); manager != nil {
		manager.Arrange(b.visibleChildren(), geometry.Rect(0, 0, rect.Width, rect.Height).
			Insets(b.padding.Left, b.padding.Top, b.padding.Right, b.padding.Bottom))
	}
}
func (b *MenuButton) Paint(p Painter) {
	if !b.Visible() {
		return
	}
	PaintButtonBox(p, b, b.resolvedStyle())
	paintButtonFocus(p, b, &b.WidgetBase)
}
func (b *MenuButton) resolvedStyle() style.Style {
	state := b.State()
	part := style.PartDefault
	if b.Opened() {
		part = "expanded"
	}
	return ResolveWidgetStyle(b, buttonStyleName(&b.WidgetBase), part, state)
}
func (b *MenuButton) Snapshot() WidgetInfo {
	info := b.WidgetBase.Snapshot()
	info.Role = RoleButton
	if info.Enabled {
		info.Actions = append(info.Actions, ActionClick)
	}
	info.SetAttribute(MenuButtonInfoKey, MenuButtonInfo{HasMenu: b.hasMenu(), Opened: b.Opened(), Grouped: b.Group() != nil})
	return info
}
func (b *MenuButton) setPressed(value bool) { b.SetState(style.Pressed, value) }

// menuButtonMotionController preserves the last pointer position across native
// crossing notifications caused by showing or hiding a no-focus surface.
// A real departure carries a different owner position and starts a new visit.
type menuButtonMotionController struct {
	*MotionEventController
	button *MenuButton
}

func (c *menuButtonMotionController) Reset() {
	c.button.motionValid = false
	c.MotionEventController.Reset()
}
func (c *menuButtonMotionController) HandleCrossing(ctx CrossingContext) {
	if ctx.Type() == CrossingPointer && ctx.Mode() == CrossingContains && ctx.Direction() == CrossingLeave {
		if point, ok := ctx.Position(); ok {
			origin := absOrigin(c.button)
			point.X += origin.X
			point.Y += origin.Y
			if point != c.button.motionPosition {
				c.button.motionValid = false
			}
		}
	}
	c.MotionEventController.HandleCrossing(ctx)
}
