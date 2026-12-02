package ui

import (
	"fmt"
	"slices"

	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/gui"
)

// CommandDecl describes an operation supplied to CommandScope.Commands or an
// entry's DefineCommand. It is a declaration value, not a View. The nearest
// scope owns the operation and its ID namespace, independently of Widget IDs.
// Construct fresh values each build.
type CommandDecl struct {
	id            string
	enabled       bool
	enabledSource ReadState[bool]
	checkable     bool
	checked       bool
	checkedSource ReadState[bool]
	onActivate    func()
}

// CommandView is an alias for CommandDecl.
//
// Deprecated: Use CommandDecl instead.
type CommandView = CommandDecl

// Command declares a scope-local operation without creating a runtime object.
func Command(id string) *CommandDecl {
	if id == "" {
		panic("ui: empty command ID")
	}
	return &CommandDecl{id: id, enabled: true}
}

// Enabled declares operation availability, independently of individual entries.
func (v *CommandDecl) Enabled(enabled bool) *CommandDecl {
	v.enabled, v.enabledSource = enabled, nil
	return v
}

// BindEnabled follows availability without rebuilding the surrounding views.
// A later Enabled replaces the binding. nil is a no-op.
func (v *CommandDecl) BindEnabled(source ReadState[bool]) *CommandDecl {
	if source != nil {
		validateObservable(source)
		v.enabledSource = source
	}
	return v
}

// Checkable declares whether this operation publishes a boolean state.
// Activation still invokes OnActivate without implicitly changing that state.
func (v *CommandDecl) Checkable(checkable bool) *CommandDecl {
	v.checkable = checkable
	return v
}

// Checked publishes actual state for a checkable operation. It replaces BindChecked.
func (v *CommandDecl) Checked(checked bool) *CommandDecl {
	v.checked, v.checkedSource = checked, nil
	return v
}

// BindChecked follows committed state without rebuilding surrounding views.
// A later Checked replaces the binding. nil is a no-op.
func (v *CommandDecl) BindChecked(source ReadState[bool]) *CommandDecl {
	if source != nil {
		validateObservable(source)
		v.checkedSource = source
	}
	return v
}

// OnActivate supplies the latest handler without invoking it during a build.
func (v *CommandDecl) OnActivate(fn func()) *CommandDecl { v.onActivate = fn; return v }

// CommandScopeView owns operations without creating a widget or layout boundary.
// Descendants resolve the nearest matching command ID, falling back to outer scopes.
type CommandScopeView struct {
	ComposeBase[CommandScopeView]
	child    View
	commands []*CommandDecl
}

// CommandScope exposes commands to its content without adding layout or paint.
func CommandScope(child View) *CommandScopeView {
	v := &CommandScopeView{child: child}
	v.Self = v
	return v
}
func (v *CommandScopeView) Child(child View) *CommandScopeView { v.child = child; return v }

// Commands replaces definitions attached directly to this scope. Nil entries
// are ignored. IDs must be unique across this list and descendant menu/shortcut
// definitions in the same scope. Nested scopes may shadow the same IDs.
func (v *CommandScopeView) Commands(commands ...*CommandDecl) *CommandScopeView {
	v.commands = slices.Clone(commands)
	return v
}

type scopedCommand struct {
	command    *gui.Command
	activate   signal.Handle
	definition *commandDefinition
}
type commandScope struct {
	ctx            BuildContext
	commands       map[string]*scopedCommand
	definitions    map[*commandDefinition]struct{}
	shorthand      commandDefinitions
	dirty          bool
	commitRevision uint64
	parent         *commandScope
	parentHandle   signal.Handle
	changed        signal.Signal0
	released       bool
}

// A definition belongs to its declaring menu, shortcut list or scope. All
// hosts use the same registration and property binding paths.
type commandDefinition struct {
	scope     *commandScope
	id        string
	enabled   bool
	checkable bool
	checked   bool
	callback  func()
}

func (d *commandDefinition) attach(scope *commandScope) {
	if d.scope != scope {
		d.detach()
		d.scope = scope
		if scope != nil {
			scope.definitions[d] = struct{}{}
		}
	}
	if scope != nil {
		scope.invalidate()
	}
}
func (d *commandDefinition) detach() {
	if s := d.scope; s != nil {
		d.scope = nil
		delete(s.definitions, d)
		s.invalidate()
	}
}
func (d *commandDefinition) update(ctx BuildContext, s *commandScope, v *CommandDecl, property string) {
	if v.id == "" {
		panic("ui: empty command ID")
	}
	d.id, d.callback = v.id, v.onActivate
	d.checkable = v.checkable
	d.attach(s)
	if v.enabledSource != nil {
		BindValue(ctx, property, v.enabledSource, d.setEnabled)
	} else {
		d.setEnabled(v.enabled)
	}
	if v.checkedSource != nil {
		BindValue(ctx, "checked:"+property, v.checkedSource, d.setChecked)
	} else {
		d.setChecked(v.checked)
	}
}
func (d *commandDefinition) setEnabled(enabled bool) {
	d.enabled = enabled
	if d.scope != nil {
		d.scope.invalidate()
	}
}

func (d *commandDefinition) setChecked(checked bool) {
	d.checked = checked
	if d.scope != nil {
		d.scope.invalidate()
	}
}

// commandDefinitions tracks declarations owned by one existing UI host. It
// creates no View nodes; bindings belong to that host's normal update cycle.
type commandDefinitions struct {
	ctx     BuildContext
	entries map[string]*commandDefinition
	version uint64
}

func (d *commandDefinitions) update(ctx BuildContext, scope *commandScope, views []*CommandDecl, property string) {
	seen := make(map[string]bool, len(views))
	for _, view := range views {
		if view == nil {
			continue
		}
		if view.id == "" || seen[view.id] {
			panic(fmt.Sprintf("ui: duplicate or empty command ID %q", view.id))
		}
		seen[view.id] = true
	}
	if len(seen) == 0 {
		d.clear()
		return
	}
	if ctx == nil {
		panic("ui: DefineCommand requires a mounted command scope")
	}
	d.version++
	version := d.version
	coordinator := ctx.Coordinator()
	if coordinator == nil || coordinator.owner == nil || coordinator.owner.released || coordinator.owner.root == nil {
		return
	}
	owner := coordinator.owner
	root, nodeVersion := owner.root, owner.version
	epoch := root.epoch
	live := func() bool {
		return d.version == version && !owner.released && owner.root == root && root.epoch == epoch && owner.version == nodeVersion
	}
	if scope == nil {
		scope, _ = FindAncestor[*commandScope](ctx)
	}
	if !live() {
		return
	}
	if scope == nil || scope.released {
		panic("ui: DefineCommand requires an ancestor CommandScope")
	}
	d.ctx = ctx
	if d.entries == nil {
		d.entries = make(map[string]*commandDefinition, len(seen))
	}
	for id, entry := range d.entries {
		if !seen[id] {
			delete(d.entries, id)
			entry.detach()
			entry.callback = nil
		}
	}
	for _, view := range views {
		if view == nil {
			continue
		}
		entry := d.entries[view.id]
		if entry == nil {
			entry = new(commandDefinition)
			d.entries[view.id] = entry
		}
		entry.update(ctx, scope, view, property+view.id)
		if !live() {
			return
		}
	}
}

func (d *commandDefinitions) clear() {
	entries := d.entries
	d.version++
	d.ctx, d.entries = nil, nil
	for _, entry := range entries {
		entry.detach()
		entry.callback = nil
	}
}

func (d *commandDefinitions) reparented() {
	if d.ctx == nil || len(d.entries) == 0 {
		return
	}
	d.version++
	version := d.version
	ctx := d.ctx
	scope, _ := FindAncestor[*commandScope](ctx)
	if d.version != version {
		return
	}
	var previous *commandScope
	for _, entry := range d.entries {
		previous = entry.scope
		entry.attach(scope)
	}
	// Transfer callbacks run after every descendant has its final ancestry.
	ctx.Coordinator().AfterTransfer(func() {
		if previous != nil {
			previous.commit()
		}
		if scope != nil {
			scope.commit()
		}
	})
}

func (v *CommandScopeView) Build(ctx BuildContext) View {
	if ctx.State() == nil {
		ctx.SetState(&commandScope{
			commands:    make(map[string]*scopedCommand),
			definitions: make(map[*commandDefinition]struct{}),
		})
	}
	s := ctx.State().(*commandScope)
	s.ctx = ctx
	s.reparent(ctx)
	if s.released {
		return nil
	}
	s.shorthand.update(ctx, s, v.commands, "scope-command:")
	if s.released {
		return nil
	}
	// Always queue against the current scope version: an earlier queued hook
	// can have been superseded while its descendants remain mounted.
	s.invalidate()
	return v.child
}
func (*CommandScopeView) Object(ctx BuildContext) any { return ctx.State() }
func (*CommandScopeView) Release(ctx BuildContext) {
	s, ok := ctx.State().(*commandScope)
	if !ok || s.released {
		return
	}
	s.released = true
	s.ctx = nil
	if s.parentHandle != nil {
		s.parentHandle.Disconnect()
		s.parentHandle = nil
	}
	s.parent = nil
	for d := range s.definitions {
		d.scope = nil
		d.callback = nil
	}
	s.definitions = nil
	s.shorthand.clear()
	for id, entry := range s.commands {
		delete(s.commands, id)
		entry.definition = nil
		entry.activate.Disconnect()
		entry.command.SetEnabled(false)
	}
	s.changed.Emit()
}
func (*CommandScopeView) Reparented(ctx BuildContext) {
	if s, ok := ctx.State().(*commandScope); ok {
		s.ctx = ctx
		s.reparent(ctx)
		s.invalidate()
		ctx.Coordinator().AfterTransfer(s.commit)
	}
}

func (s *commandScope) invalidate() {
	if !s.released && s.ctx != nil {
		s.dirty = true
		s.ctx.AfterUpdate(s.commit)
	}
}

func (s *commandScope) live() bool {
	if s.released || s.ctx == nil {
		return false
	}
	coordinator := s.ctx.Coordinator()
	return coordinator != nil && coordinator.owner != nil && !coordinator.owner.released && coordinator.owner.root != nil
}

func (s *commandScope) commit() {
	if !s.live() || !s.dirty {
		return
	}
	s.commitRevision++
	revision := s.commitRevision
	definitions := make(map[string]*commandDefinition, len(s.definitions))
	for d := range s.definitions {
		if definitions[d.id] != nil {
			panic(fmt.Sprintf("ui: duplicate command ID %q", d.id))
		}
		definitions[d.id] = d
	}
	// Validate before mutating any operation. Replacing or moving a declaration
	// in this batch retains the scope's existing object for the same ID.
	previous := s.commands
	next := make(map[string]*scopedCommand, len(definitions))
	changed := len(previous) != len(definitions)
	for id, d := range definitions {
		entry := previous[id]
		if entry == nil {
			entry = &scopedCommand{command: gui.NewCommand()}
			entry.activate = entry.command.ConnectActivate(func() {
				if definition := entry.definition; s.live() && definition != nil && definition.scope == s && definition.callback != nil {
					definition.callback()
				}
			})
			changed = true
		}
		entry.definition = d
		next[id] = entry
	}
	s.commands, s.dirty = next, false
	for id, entry := range previous {
		if next[id] == nil {
			entry.definition = nil
			entry.activate.Disconnect()
			entry.command.SetEnabled(false)
		}
	}
	for _, entry := range next {
		definition := entry.definition
		live := func() bool {
			return s.live() && s.commitRevision == revision && entry.definition == definition && definition != nil
		}
		if !live() {
			return
		}
		entry.command.SetEnabled(definition.enabled)
		if !live() {
			return
		}
		entry.command.SetCheckable(definition.checkable)
		if !live() {
			return
		}
		entry.command.SetChecked(definition.checked)
	}
	if changed && s.live() && s.commitRevision == revision {
		s.changed.Emit()
	}
}
func (s *commandScope) reparent(ctx BuildContext) {
	parent, _ := FindAncestor[*commandScope](ctx)
	if s.released {
		return
	}
	if s.parent == parent {
		return
	}
	if s.parentHandle != nil {
		s.parentHandle.Disconnect()
		s.parentHandle = nil
	}
	s.parent = parent
	if parent != nil {
		s.parentHandle = parent.changed.Connect(func() {
			if !s.released {
				s.changed.Emit()
			}
		})
	}
	s.changed.Emit()
}
func (s *commandScope) find(id string) *gui.Command {
	for current := s; current != nil && current.live(); current = current.parent {
		if entry := current.commands[id]; entry != nil {
			return entry.command
		}
	}
	return nil
}

// findCommand borrows an ancestor scope's last published operation. Definitions
// are published after reconciliation, before layout/paint; the initial Build
// may not resolve a definition yet. Missing or expired references return
// (nil, false), never an operation from another root.
func findCommand(ctx BuildContext, id string) (*gui.Command, bool) {
	if ctx == nil || id == "" {
		return nil, false
	}
	scope, ok := FindAncestor[*commandScope](ctx)
	if !ok {
		return nil, false
	}
	command := scope.find(id)
	return command, command != nil
}

// commandReference follows membership and ancestry, not enabled-state changes.
// Its owner supplies the target setter and releases the reference on unmount.
type commandReference struct {
	ctx     BuildContext
	scope   *commandScope
	handle  signal.Handle
	id      string
	apply   func(*gui.Command)
	missing *gui.Command
	version uint64
}

func (r *commandReference) update(ctx BuildContext, id string, apply func(*gui.Command)) {
	r.version++
	r.ctx, r.id, r.apply = ctx, id, apply
	r.reparent()
}
func (r *commandReference) reparent() {
	version := r.version
	var scope *commandScope
	if r.ctx != nil && r.id != "" {
		scope, _ = FindAncestor[*commandScope](r.ctx)
	}
	if r.version != version {
		return
	}
	if scope != r.scope {
		if r.handle != nil {
			r.handle.Disconnect()
			r.handle = nil
		}
		r.scope = scope
		if scope != nil {
			r.handle = scope.changed.Connect(r.resolve)
		}
	}
	r.resolve()
}
func (r *commandReference) resolve() {
	if r.apply == nil {
		return
	}
	if r.id == "" {
		r.apply(nil)
		return
	}
	// ObjectView lookup may run user code and release or replace this reference.
	version := r.version
	command, ok := findCommand(r.ctx, r.id)
	if r.version != version || r.apply == nil {
		return
	}
	if ok {
		r.apply(command)
		return
	}
	// An unresolved operation must remain disabled even after a previous target
	// is removed. The sentinel owns no handlers, registration or scope reference.
	if r.missing == nil {
		r.missing = gui.NewCommand()
		r.missing.SetEnabled(false)
	}
	r.apply(r.missing)
}
func (r *commandReference) clear() {
	r.version++
	if r.handle != nil {
		r.handle.Disconnect()
	}
	r.ctx, r.scope, r.handle, r.apply, r.missing = nil, nil, nil, nil, nil
	r.id = ""
}
