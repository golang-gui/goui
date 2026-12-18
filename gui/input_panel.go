package gui

import (
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/platform"
)

type InputPanelState = platform.InputPanelState
type InputPanelVisibility = platform.InputPanelVisibility

const (
	InputPanelUnknown = platform.InputPanelUnknown
	InputPanelHidden  = platform.InputPanelHidden
	InputPanelVisible = platform.InputPanelVisible
)

// InputPanel is a borrowed, UI-thread service of a Surface. Unsupported
// hosts return platform.ErrUnsupported. A destroyed host is unavailable.
type InputPanel interface {
	// Show requests the system panel for the focused editable client.
	// Success does not guarantee that a panel will appear.
	Show() error
	// Hide requests dismissal without clearing GUI focus.
	Hide() error
	// State reports the last native observation, independent of editor focus.
	State() (InputPanelState, error)
	// ConnectChanged reports changes in state or availability. Query State
	// for the current snapshot. Requests alone do not emit this signal.
	ConnectChanged(func()) signal.Handle
}

type inputPanel struct {
	host    *surfaceBase
	changed signal.Signal0
}

func (w *surfaceBase) InputPanel() InputPanel {
	if w.panel == nil {
		w.panel = &inputPanel{host: w}
	}
	return w.panel
}

func (p *inputPanel) native() (platform.WindowInputPanel, error) {
	if p.host.destroyed || p.host.platformWindow == nil {
		return nil, platform.ErrUnavailable
	}
	native, ok := p.host.platformWindow.(platform.WindowInputPanel)
	if !ok {
		return nil, platform.ErrUnsupported
	}
	return native, nil
}

func (p *inputPanel) Show() error {
	native, err := p.native()
	if err != nil {
		return err
	}
	if p.host.imMethod() == nil || p.host.inputBlocked || p.host.modalTarget != nil || modalRootBlocked(p.host.owner()) {
		return platform.ErrUnavailable
	}
	return native.ShowInputPanel()
}

func (p *inputPanel) Hide() error {
	native, err := p.native()
	if err != nil {
		return err
	}
	return native.HideInputPanel()
}

func (p *inputPanel) State() (InputPanelState, error) {
	native, err := p.native()
	if err != nil {
		return InputPanelState{}, err
	}
	return native.InputPanelState()
}

func (p *inputPanel) ConnectChanged(fn func()) signal.Handle {
	return p.changed.Connect(func() {
		if !p.host.destroyed {
			fn()
		}
	})
}
