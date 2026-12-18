package mobile

import (
	"slices"

	"github.com/golang-gui/goui/platform/common"
)

// InputPanel stores the last completed observation on the window thread.
// A zero value has no observation. Update takes ownership of the rectangles.
type InputPanel struct {
	state common.InputPanelState
	err   error
	known bool
}

func (p *InputPanel) Update(s common.InputPanelState, err error) bool {
	if err != nil {
		s = common.InputPanelState{}
	}
	prev := p.state
	changed := p.known != (err == nil) || prev.Visibility != s.Visibility || prev.Insets != s.Insets ||
		(prev.OccludedRects == nil) != (s.OccludedRects == nil) || !slices.Equal(prev.OccludedRects, s.OccludedRects)
	p.state, p.err, p.known = s, err, err == nil
	return changed
}

func (p *InputPanel) State() (common.InputPanelState, error) {
	if !p.known {
		if p.err != nil {
			return common.InputPanelState{}, p.err
		}
		return common.InputPanelState{}, common.ErrUnavailable
	}
	s := p.state
	s.OccludedRects = slices.Clone(s.OccludedRects)
	return s, nil
}
