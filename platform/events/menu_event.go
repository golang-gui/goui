package events

import "github.com/golang-gui/goui/platform/common"

// MenuEvent reports a native selection after menu tracking has ended.
// Item identifies the selected action binding in the receiving window.
type MenuEvent struct{ Item uint64 }

func (MenuEvent) Type() EventType { return MenuActivate }
func (MenuEvent) isEvent()        {}

// EditMenuEvent identifies a native editing session. Command is a single
// action, or zero for a dismissal without selection. ID zero denotes a
// command issued directly by the focused native input connection.
type EditMenuEvent struct {
	ID      uint64
	Command common.EditCommand
}

func (EditMenuEvent) Type() EventType { return EditMenuAction }
func (EditMenuEvent) isEvent()        {}
