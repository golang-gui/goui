package ui

import (
	"errors"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/optional"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/gui"
)

// MenuModel is the imperative model consumed by GUI menu presenters.
type MenuModel = gui.MenuModel

// MenuItemDecl describes one menu entry (or a separator row). It is a plain
// declarative descriptor, not a widget: menu presenters consume the items to
// build a GUI menu model. Rebuild the descriptor each update (or each context
// menu request) to reflect current state, e.g. Enabled(state.Get()).
type MenuItemDecl struct {
	label      string
	action     func()
	commandID  string
	commandRef *gui.Command
	definition *CommandDecl
	enabled    bool
	separator  bool
	submenu    []*MenuItemDecl
	branch     bool
	hidden     bool
}

// MenuItemView is an alias for MenuItemDecl.
//
// Deprecated: Use MenuItemDecl instead.
type MenuItemView = MenuItemDecl

// MenuItem creates an enabled, single-selectable menu entry.
func MenuItem(label string, action ...func()) *MenuItemDecl {
	if len(action) > 1 {
		panic("ui: MenuItem accepts at most one action")
	}
	v := &MenuItemDecl{label: label, enabled: true}
	if len(action) > 0 {
		v.action = action[0]
	}
	return v
}

// Command selects an operation from ancestor scopes instead of a direct action.
func (m *MenuItemDecl) Command(id string) *MenuItemDecl {
	m.commandID, m.commandRef, m.definition, m.action = id, nil, nil, nil
	m.submenu, m.branch = nil, false
	return m
}

// CommandRef borrows an external operation without requiring a CommandScope.
// It replaces Command and the direct action; the caller retains ownership.
func (m *MenuItemDecl) CommandRef(command *gui.Command) *MenuItemDecl {
	m.commandRef, m.commandID, m.definition, m.action = command, "", nil, nil
	m.submenu, m.branch = nil, false
	return m
}

// DefineCommand supplies a scope-local definition and uses it for this entry.
// It requires a mounted menu presenter below a CommandScope. Temporary Menu/MenuFor
// models must use Command or CommandRef instead. nil clears the operation.
func (m *MenuItemDecl) DefineCommand(command *CommandDecl) *MenuItemDecl {
	m.definition, m.commandID, m.commandRef, m.action = command, "", nil, nil
	m.submenu, m.branch = nil, false
	if command != nil {
		m.commandID = command.id
	}
	return m
}

// Submenu replaces the leaf action or command with child declarations.
// Calling it without entries creates an explicit empty branch.
func (m *MenuItemDecl) Submenu(items ...*MenuItemDecl) *MenuItemDecl {
	m.submenu, m.branch = items, true
	m.action, m.commandID, m.commandRef, m.definition = nil, "", nil, nil
	return m
}

// Enabled marks the item's enable state; re-evaluate each rebuild to react to
// state changes (e.g. Enabled(canOpen.Get())).
func (m *MenuItemDecl) Enabled(enabled bool) *MenuItemDecl {
	m.enabled = enabled
	return m
}

// Visible controls whether the entry is presented. Hidden entries cannot
// activate through a stale presentation.
func (m *MenuItemDecl) Visible(visible bool) *MenuItemDecl { m.hidden = !visible; return m }

// MenuSeparator creates a divider row. It is never selectable and carries no
// action or label.
func MenuSeparator() *MenuItemDecl {
	return &MenuItemDecl{separator: true}
}

// MenuButtonView is the declarative wrapper of gui.MenuButton: a button that
// opens a popover menu below itself when clicked. The button's content is a
// single child (label shorthand or a custom View), and Menu holds the entries.
type MenuButtonView struct {
	ViewBase[MenuButtonView]
	child       View
	items       []*MenuItemDecl
	onClosed    func()
	onOpenError func(error)
	padding     optional.Optional[geometry.Insets]
}

type menuModelTarget interface {
	gui.Widget
	Destroyed() bool
	Menu() gui.MenuModel
	SetMenu(gui.MenuModel)
}

type menuState struct {
	lastSig      string // structural fingerprint of the last-applied menu items
	appMenuError string
	initPadding  geometry.Insets
	target       menuModelTarget
	items        []*MenuItemDecl
	onClosed     func()
	onOpenError  func(error)
	handles      signal.Handles
	commands     []commandReference
	definitions  commandDefinitions
}

// MenuButton creates a menu button. Like ui.Button, pass an optional label
// string; use Child for a custom label/view. Attach entries with Menu.
func MenuButton(text ...string) *MenuButtonView {
	if len(text) > 1 {
		panic("ui: MenuButton accepts at most one text argument")
	}
	v := &MenuButtonView{}
	v.Self = v
	if len(text) == 1 {
		v.child = Label(text[0])
	}
	return v
}

// Child sets a custom child view (overrides the label shorthand).
func (v *MenuButtonView) Child(child View) *MenuButtonView {
	v.child = child
	return v
}

// Padding sets equal content insets. Omitting it restores the GUI default.
func (v *MenuButtonView) Padding(padding float32) *MenuButtonView {
	v.padding.SetValue(geometry.UniformInsets(padding))
	return v
}

// Paddings sets per-edge content insets in DIP. Negative and non-finite edges
// become zero. Omitting it restores the GUI default.
func (v *MenuButtonView) Paddings(padding geometry.Insets) *MenuButtonView {
	v.padding.SetValue(padding)
	return v
}

// Menu sets the button's menu entries.
func (v *MenuButtonView) Menu(items ...*MenuItemDecl) *MenuButtonView {
	v.items = items
	return v
}

func (v *MenuButtonView) OnClosed(fn func()) *MenuButtonView         { v.onClosed = fn; return v }
func (v *MenuButtonView) OnOpenError(fn func(error)) *MenuButtonView { v.onOpenError = fn; return v }

func (v *MenuButtonView) Mount(ctx BuildContext) gui.Widget {
	button := gui.NewMenuButton()
	s := &menuState{target: button, initPadding: button.Padding()}
	s.handles = signal.Handles{
		button.ConnectClosed(func() {
			if s.onClosed != nil {
				s.onClosed()
			}
		}),
		button.ConnectOpenError(func(err error) {
			if s.onOpenError != nil {
				s.onOpenError(err)
			}
		}),
	}
	ctx.SetState(s)
	return button
}

func (v *MenuButtonView) Update(ctx BuildContext, widget gui.Widget) {
	button, s := widget.(*gui.MenuButton), ctx.State().(*menuState)
	s.onClosed, s.onOpenError = v.onClosed, v.onOpenError
	s.items = append(s.items[:0], v.items...)
	if ctx.State() != s || button.Destroyed() {
		return
	}
	button.SetPadding(v.padding.ValueOr(s.initPadding))
	ctx.UpdateChild(button, v.child)
	if ctx.State() != s || button.Destroyed() {
		return
	}
	s.updateMenu(ctx)
}

func (s *menuState) updateMenu(ctx BuildContext) {
	var definitions []*CommandDecl
	walkMenuItems(s.items, func(item *MenuItemDecl) {
		if !item.separator && item.definition != nil {
			definitions = append(definitions, item.definition)
		}
	})
	s.definitions.update(ctx, nil, definitions, "menu-command:")
	if ctx.State() != s || s.target.Destroyed() {
		return
	}
	sig := signatureOf(s.items)
	if sig == s.lastSig {
		references := s.commands
		for i := range references {
			references[i].reparent()
		}
		// Object identity is intentionally separate from the presentation
		// signature. Swapping borrowed commands retains the open menu model.
		syncMenuRefs(s.target.Menu(), s.items, func(entry *gui.MenuItem, item *MenuItemDecl) {
			if ctx.State() != s || s.target.Destroyed() {
				return
			}
			entry.SetEnabled(item.enabled)
			if ctx.State() != s || s.target.Destroyed() {
				return
			}
			entry.SetVisible(!item.hidden)
			if ctx.State() != s || s.target.Destroyed() {
				return
			}
			entry.SetLabel(item.label)
			if ctx.State() == s && !s.target.Destroyed() && item.commandRef != nil {
				entry.SetCommand(item.commandRef)
			}
		})
		return
	}
	for i := range s.commands {
		s.commands[i].clear()
	}
	referenceCount := 0
	walkMenuItems(s.items, func(item *MenuItemDecl) {
		if !item.separator && !item.branch && item.commandID != "" {
			referenceCount++
		}
	})
	s.commands = make([]commandReference, 0, referenceCount)
	// Keep the model across unrelated rebuilds. Its action closures resolve
	// the latest declaration through this node's state, without reloading rows.
	var build func([]*MenuItemDecl, []int) *gui.Menu
	build = func(items []*MenuItemDecl, parent []int) *gui.Menu {
		model := gui.NewMenu()
		for index, item := range items {
			if item == nil {
				continue
			}
			if item.separator {
				entry := model.AppendSeparator()
				entry.SetVisible(!item.hidden)
				continue
			}
			path := append(append([]int(nil), parent...), index)
			entry := model.Append(item.label, func() {
				latest := menuItemAt(s.items, path)
				if latest != nil && !latest.separator && !latest.branch && latest.enabled && !latest.hidden && latest.action != nil {
					latest.action()
				}
			})
			entry.SetEnabled(item.enabled)
			entry.SetVisible(!item.hidden)
			if item.branch {
				entry.SetSubmenu(build(item.submenu, path))
			} else if item.commandID != "" {
				s.commands = append(s.commands, commandReference{})
				s.commands[len(s.commands)-1].update(ctx, item.commandID, entry.SetCommand)
			} else if item.commandRef != nil {
				entry.SetCommand(item.commandRef)
			}
			if ctx.State() != s || s.target.Destroyed() {
				return model
			}
		}
		return model
	}
	model := build(s.items, nil)
	if ctx.State() != s || s.target.Destroyed() {
		return
	}
	s.lastSig = sig
	s.target.SetMenu(model)
}
func (v *MenuButtonView) Unmount(ctx BuildContext, widget gui.Widget) {
	clearMenuState(ctx)
	button := widget.(*gui.MenuButton)
	button.Close()
}

func clearMenuState(ctx BuildContext) {
	if s, ok := ctx.State().(*menuState); ok {
		s.handles.Disconnect()
		s.definitions.clear()
		for i := range s.commands {
			s.commands[i].clear()
		}
		s.commands = nil
		s.items = nil
		s.onClosed = nil
		s.onOpenError = nil
	}
}

// MenuBarView declares a model-based menu bar. Top-level entries must use
// Submenu. Native presentation does not unmount this view or its commands.
type MenuBarView struct {
	ViewBase[MenuBarView]
	items        []*MenuItemDecl
	appMenuItems []*MenuItemDecl
	mode         gui.MenuBarMode
	onError      func(error)
	itemPadding  optional.Optional[geometry.Insets]
}

// MenuBar declares an adaptive menu bar from top-level submenu entries.
func MenuBar(items ...*MenuItemDecl) *MenuBarView {
	v := &MenuBarView{items: items}
	v.Self = v
	return v
}
func (v *MenuBarView) Mode(mode gui.MenuBarMode) *MenuBarView { v.mode = mode; return v }

// ItemPadding sets equal content insets for in-window menu buttons. Omitting
// it restores the GUI default. Native menu presentation is unaffected.
func (v *MenuBarView) ItemPadding(padding float32) *MenuBarView {
	v.itemPadding.SetValue(geometry.UniformInsets(padding))
	return v
}

// ItemPaddings sets per-edge content insets for in-window menu buttons in DIP.
// Negative and non-finite edges become zero; omitting it restores the GUI default.
func (v *MenuBarView) ItemPaddings(padding geometry.Insets) *MenuBarView {
	v.itemPadding.SetValue(padding)
	return v
}

// AppMenuItems prefers application-menu placement for references in this build.
// A selected submenu moves as a whole. Other presenters retain the source tree.
func (v *MenuBarView) AppMenuItems(items ...*MenuItemDecl) *MenuBarView {
	v.appMenuItems = items
	return v
}
func (v *MenuBarView) OnError(fn func(error)) *MenuBarView { v.onError = fn; return v }
func (v *MenuBarView) Mount(ctx BuildContext) gui.Widget {
	bar := gui.NewMenuBar()
	s := &menuState{target: bar, initPadding: bar.ItemPadding()}
	s.handles = signal.Handles{bar.ConnectError(func(err error) {
		if s.onOpenError != nil {
			s.onOpenError(err)
		}
	})}
	ctx.SetState(s)
	return bar
}
func (v *MenuBarView) Update(ctx BuildContext, widget gui.Widget) {
	s := ctx.State().(*menuState)
	s.onOpenError = v.onError
	s.items = append(s.items[:0], v.items...)
	widget.(*gui.MenuBar).SetItemPadding(v.itemPadding.ValueOr(s.initPadding))
	widget.(*gui.MenuBar).SetMode(v.mode)
	s.updateMenu(ctx)
	bar := widget.(*gui.MenuBar)
	if ctx.State() != s || bar.Destroyed() {
		return
	}
	items, err := resolveAppMenuItems(bar.Menu(), s.items, v.appMenuItems)
	bar.SetAppMenuItems(items...)
	if ctx.State() != s || bar.Destroyed() {
		return
	}
	message := ""
	if err != nil {
		message = err.Error()
	}
	previous := s.appMenuError
	s.appMenuError = message
	if message != "" && message != previous && s.onOpenError != nil {
		s.onOpenError(err)
	}
}

func resolveAppMenuItems(model gui.MenuModel, declarations, references []*MenuItemDecl) ([]*gui.MenuItem, error) {
	wanted := map[*MenuItemDecl]bool{}
	for _, ref := range references {
		if ref != nil {
			wanted[ref] = true
		}
	}
	found := map[*MenuItemDecl]*gui.MenuItem{}
	var err error
	syncMenuRefs(model, declarations, func(item *gui.MenuItem, declaration *MenuItemDecl) {
		if !wanted[declaration] {
			return
		}
		if found[declaration] != nil {
			err = errors.New("menu-bar: ambiguous application-menu declaration")
		}
		found[declaration] = item
	})
	if err != nil {
		return nil, err
	}
	var items []*gui.MenuItem
	for _, ref := range references {
		if item := found[ref]; item != nil {
			items = append(items, item)
			delete(found, ref)
		}
	}
	return items, nil
}
func (v *MenuBarView) Unmount(ctx BuildContext, widget gui.Widget) { clearMenuState(ctx) }
func (v *MenuBarView) Reparented(ctx BuildContext)                 { reparentMenuState(ctx) }

var _ WidgetView = (*MenuBarView)(nil)

var _ WidgetView = (*MenuButtonView)(nil)

// Menu converts menu item declarations into a fresh imperative menu model.
// It does not mount a View or execute item actions. Command IDs remain disabled
// without a scope context; use MenuFor from a composite View. Controls can use
// it when coordinating their own menu declarations, including menus queried
// at input time. An empty declaration produces an empty model.
func Menu(items ...*MenuItemDecl) MenuModel { return makeMenu(items...) }

func makeMenu(items ...*MenuItemDecl) *gui.Menu {
	walkMenuItems(items, func(*MenuItemDecl) {})
	return makeMenuLevel(items)
}

func makeMenuLevel(items []*MenuItemDecl) *gui.Menu {
	m := gui.NewMenu()
	for _, it := range items {
		if it == nil {
			continue
		}
		if it.separator {
			entry := m.AppendSeparator()
			entry.SetVisible(!it.hidden)
			continue
		}
		if it.definition != nil {
			panic("ui: MenuItem.DefineCommand requires a mounted menu presenter; temporary menus must reference a command")
		}
		mi := m.Append(it.label, it.action)
		mi.SetVisible(!it.hidden)
		if it.branch {
			mi.SetSubmenu(makeMenuLevel(it.submenu))
		} else if it.commandRef != nil {
			mi.SetCommand(it.commandRef)
		} else if it.commandID != "" {
			missing := gui.NewCommand()
			missing.SetEnabled(false)
			mi.SetCommand(missing)
		}
		if !it.enabled {
			mi.SetEnabled(false)
		}
	}
	return m
}

// signatureOf identifies structure and operation kinds. Presentation and latest
// action closures update in place without replacing model or item identities.
func signatureOf(items []*MenuItemDecl) string {
	// Command IDs are length-delimited; branch and separator markers preserve shape.
	walkMenuItems(items, func(*MenuItemDecl) {})
	var b []byte
	var visit func([]*MenuItemDecl)
	visit = func(items []*MenuItemDecl) {
		for _, it := range items {
			if it == nil {
				b = append(b, ';')
				continue
			}
			if it.separator {
				b = append(b, '|')
				continue
			}
			b = strAppendUint(b, uint64(len(it.commandID)))
			b = append(b, ':')
			b = append(b, it.commandID...)
			if it.commandRef != nil {
				b = append(b, 'r')
			} else {
				b = append(b, 'a')
			}
			if it.branch {
				b = append(b, '{')
				visit(it.submenu)
				b = append(b, '}')
			}
			b = append(b, ';')
		}
	}
	visit(items)
	return string(b)
}

func strAppendUint(b []byte, v uint64) []byte {
	var tmp [20]byte
	i := len(tmp)
	if v == 0 {
		i--
		tmp[i] = '0'
	}
	for v > 0 {
		i--
		tmp[i] = byte('0' + v%10)
		v /= 10
	}
	return append(b, tmp[i:]...)
}

func (*MenuButtonView) Reparented(ctx BuildContext) { reparentMenuState(ctx) }
func reparentMenuState(ctx BuildContext) {
	if s, ok := ctx.State().(*menuState); ok {
		s.definitions.reparented()
		references := s.commands
		for i := range references {
			references[i].reparent()
		}
	}
}

// MenuFor resolves command IDs for a context-menu request. While a presenter
// observes the returned model, scope membership changes also refresh its IDs.
// The context is borrowed and follows explicit subtree transfers.
func MenuFor(ctx BuildContext, items ...*MenuItemDecl) MenuModel {
	return scopedMenuLevel(ctx, makeMenu(items...), items)
}

func scopedMenuLevel(ctx BuildContext, menu *gui.Menu, items []*MenuItemDecl) MenuModel {
	model := &scopedMenu{Menu: menu, ctx: ctx}
	index := 0
	for _, item := range items {
		if item == nil {
			continue
		}
		entry := menu.ItemAt(index)
		index++
		if item.separator {
			continue
		}
		if item.branch {
			entry.SetSubmenu(scopedMenuLevel(ctx, entry.Submenu().(*gui.Menu), item.submenu))
		} else if item.commandID != "" {
			model.targets = append(model.targets, scopedMenuTarget{item: entry, id: item.commandID})
		}
	}
	if len(model.targets) == 0 {
		return model.Menu
	}
	model.refresh()
	return model
}

type scopedMenuTarget struct {
	item    *gui.MenuItem
	id      string
	missing *gui.Command
}
type scopedMenu struct {
	*gui.Menu
	ctx     BuildContext
	targets []scopedMenuTarget
}

func (m *scopedMenu) refresh() {
	for i := range m.targets {
		target := &m.targets[i]
		command, ok := findCommand(m.ctx, target.id)
		if !ok {
			if target.missing == nil {
				target.missing = gui.NewCommand()
				target.missing.SetEnabled(false)
			}
			command = target.missing
		}
		target.item.SetCommand(command)
	}
}
func (m *scopedMenu) ConnectItems(fn func()) signal.Handle {
	m.refresh()
	handles := signal.Handles{m.Menu.ConnectItems(fn)}
	if m.ctx != nil {
		if scope, ok := FindAncestor[*commandScope](m.ctx); ok {
			handles = append(handles, scope.changed.Connect(m.refresh))
		}
	}
	return handles
}

// Declarations may share branches, but cycles on one ancestor path are invalid.
func walkMenuItems(items []*MenuItemDecl, visit func(*MenuItemDecl)) {
	path := make(map[*MenuItemDecl]bool)
	var walk func([]*MenuItemDecl)
	walk = func(items []*MenuItemDecl) {
		for _, item := range items {
			if item == nil {
				continue
			}
			if path[item] {
				panic("ui: cyclic submenu declaration")
			}
			visit(item)
			if item.branch && !item.separator {
				path[item] = true
				walk(item.submenu)
				delete(path, item)
			}
		}
	}
	walk(items)
}
func menuItemAt(items []*MenuItemDecl, path []int) *MenuItemDecl {
	var item *MenuItemDecl
	for _, index := range path {
		if index >= len(items) {
			return nil
		}
		item = items[index]
		if item == nil {
			return nil
		}
		items = item.submenu
	}
	return item
}
func syncMenuRefs(model gui.MenuModel, items []*MenuItemDecl, visit func(*gui.MenuItem, *MenuItemDecl)) {
	index := 0
	for _, item := range items {
		if item == nil {
			continue
		}
		if model == nil || index >= model.ItemsCount() {
			return
		}
		entry := model.ItemAt(index)
		index++
		visit(entry, item)
		if item.branch && !item.separator {
			syncMenuRefs(entry.Submenu(), item.submenu, visit)
		}
	}
}
