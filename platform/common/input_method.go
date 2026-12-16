package common

import "github.com/golang-gui/goui/core/geometry"

// InputMethod connects a window to native text services on its owning thread.
// A binding lives until the client changes or the input method is destroyed.
// A request to show or hide the keyboard does not change the binding.
type InputMethod interface {
	// SetClient replaces the editing target. Nil deactivates input.
	SetClient(client *InputMethodClient)
	// SetCaretRect reports the current insertion marker in window DIP.
	SetCaretRect(rect geometry.Rectangle)
	// Update invalidates native state after an application edit.
	Update(changes InputMethodChanges)
	// Reset discards the native composition without changing focus.
	Reset()
	// Show and Hide submit keyboard requests. They do not report visibility.
	// A backend without explicit control returns ErrUnsupported.
	Show() error
	Hide() error
	Destroy()
}

// InputMethodClient describes one focus binding. Apply is required. An editor
// that supports surrounding text provides State and Text together. Coordinates
// are window-local DIP. A callback can synchronously replace the binding.
type InputMethodClient struct {
	// Apply reports whether the bound editor accepted the operation.
	Apply func(InputMethodResult) bool
	State func() InputMethodState
	// Text returns the requested UTF-8 byte interval of the projected text.
	// An end inside a rune is rounded down. The start must be a boundary.
	Text       func(start, end int) string
	CaretRect  func(offset int) (geometry.Rectangle, bool)
	PositionAt func(geometry.Point) (int, bool)
	// SelectionRects returns visible selection fragments in window-local DIP.
	SelectionRects func(start, end int) []geometry.Rectangle
}

// InputMethodState describes text as seen by the input method, including
// uncommitted text. Offsets are UTF-8 bytes. Selection preserves direction.
// With no composition both composing endpoints are -1.
type InputMethodState struct {
	Length, Anchor, Caret        int
	ComposingStart, ComposingEnd int
	Multiline, Obscured          bool
}

// InputMethodChanges identifies which parts of the binding need refreshing.
type InputMethodChanges uint8

const (
	InputMethodTextChanged InputMethodChanges = 1 << iota
	InputMethodSelectionChanged
	InputMethodConfigChanged
)

// InputMethodKind is an operation requested by the native text service.
type InputMethodKind uint8

const (
	// InputMethodCommit: Text is committed (final) text to insert.
	InputMethodCommit InputMethodKind = iota

	// InputMethodPreedit: Text is the in-progress composition; Caret is a byte
	// offset within it; an empty Text ends the composition.
	InputMethodPreedit
	// Replace an explicit interval or change the selection in projected text.
	InputMethodReplace
	InputMethodSelect
	// Start composition over existing text, finish it in place, or discard it.
	InputMethodMark
	InputMethodFinish
	InputMethodCancel
	// Submit the current single-line field.
	InputMethodSubmit
	// Delete the portions of [Start, End) outside the selection and composition.
	InputMethodDeleteSurrounding
	// Delete the current selection or the previous character.
	InputMethodDeleteBackward
)

// InputMethodResult is a synchronous native edit, delivered only to the
// bound client. Offsets in the editor and in Text are UTF-8 byte offsets.
type InputMethodResult struct {
	Kind InputMethodKind
	Text string
	// Start and End specify a half-open range for Replace and Mark.
	Start, End int
	// Anchor and Caret are absolute for Select and relative to Text for
	// Preedit. Without HasSelection, Preedit uses a collapsed Caret.
	Anchor, Caret int
	HasSelection  bool
	// RetainOnBlur marks provisional inline text (for example a word being
	// spell-checked) that should survive a normal focus or caret change.
	RetainOnBlur bool
	// Composed identifies a text service commit even without a visible preedit.
	Composed bool
}
