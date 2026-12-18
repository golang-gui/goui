package common

import "github.com/golang-gui/goui/core/geometry"

// InputPanelVisibility describes an observed system input panel. Neither
// editor focus nor a successful show request establishes visibility.
type InputPanelVisibility uint8

const (
	InputPanelUnknown InputPanelVisibility = iota
	InputPanelHidden
	InputPanelVisible
)

// InputPanelState is a snapshot in window client DIP. Insets describe
// remaining edge obstruction after any native resizing. A floating panel
// can be visible with zero Insets. OccludedRects is nil if geometry is
// unknown, and non-nil but empty for a known unobstructed client. The
// caller owns the slice. Its rectangles are clipped to the client.
type InputPanelState struct {
	Visibility    InputPanelVisibility
	Insets        geometry.Insets
	OccludedRects []geometry.Rectangle
}

// WindowInputPanel is an optional window capability. Requests do not move
// GUI focus or guarantee visibility. Observations outlive editor bindings.
// Calls run on the owning thread. Changes arrive as events.InputPanelEvent.
type WindowInputPanel interface {
	Window
	// ShowInputPanel requires a current editable target.
	ShowInputPanel() error
	// HideInputPanel requests dismissal without selecting a new editor.
	HideInputPanel() error
	// InputPanelState returns ErrUnavailable before the first observation.
	InputPanelState() (InputPanelState, error)
}
