package common

import "github.com/golang-gui/goui/core/geometry"

// MenuShortcut is a logical key and an exact native modifier combination.
// Equivalents deliver ordinary KeyEvents, not a second menu activation.
// KeyUnknown means no equivalent. Backends translate representable keys without
// merging platform-specific modifiers; unsupported combinations have no equivalent.
type MenuShortcut struct {
	Key       Key
	Modifiers Modifiers
}

// MenuItem is a detached native menu description. IDs are window-local and
// nonzero. Hidden entries are omitted by the caller. Native objects never own
// application model pointers. Children are exclusive with leaf activation.
type MenuItem struct {
	ID                                   uint64
	Title                                string
	Enabled, Separator, Checked, Submenu bool
	Shortcut                             MenuShortcut
	Children                             []MenuItem
	// AppMenuOrder requests native application-menu placement, ordered from one.
	// Zero retains normal placement. A selected submenu moves with its children;
	// selected subtrees must not overlap. Backends without an application menu
	// retain the original tree. This is presentation data, not an action role.
	// Positive orders must be unique and cannot select separator entries.
	AppMenuOrder int
}

// WindowMenuBar is an optional capability of the same native Window, with no
// separate lifetime or event stream. SetMenu copies the entire description;
// an empty slice withdraws this window's business menus. Native application
// menus and active-window selection remain backend-owned. Calls are UI-thread
// affine. Errors leave the previous description registered. Structural updates
// during native tracking commit at a safe boundary. Selections arrive through
// the window's existing handler as MenuEvent, after tracking has ended. Keyboard
// equivalents follow the ordinary KeyEvent path so the owner retains input policy.
// IDs identify action bindings, not list indices; callers must allocate a new
// ID when replacing a binding and validate that a selected binding is live.
type WindowMenuBar interface {
	Window
	SetMenu(items []MenuItem) error
}

// EditCommand identifies one native standard editing action. A menu offers
// the bitwise union of the actions allowed by the current editing session.
type EditCommand uint8

const (
	EditCut EditCommand = 1 << iota
	EditCopy
	EditPaste
	EditSelectAll
)

// EditMenu describes a selection in client-local DIP. ID is nonzero and must
// not be reused during the window's lifetime.
type EditMenu struct {
	ID       uint64
	Anchor   geometry.Rectangle
	Commands EditCommand
}

// WindowEditMenu optionally presents standard editing actions on a Window.
// Call on the window thread. ShowEditMenu replaces the previous menu. A host
// that cannot present a menu returns an error so the caller may present its
// own. The host can omit unavailable actions. Selection or dismissal arrives
// as an EditMenuEvent through the window handler, possibly synchronously.
// HideEditMenu only withdraws the named session and may suppress dismissal.
type WindowEditMenu interface {
	Window
	ShowEditMenu(EditMenu) error
	HideEditMenu(id uint64)
}
