package gui

import (
	"math"

	"github.com/golang-gui/goui/core/geometry"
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

// Editing after browsing should reveal the caret again. Scrolling alone
// must never schedule a reveal, even if it invalidates text layout.
func (t *textEditor) requestPanelReveal() {
	if w := surfaceCore(t.owner.Root()); w != nil && w.focusedWidget == t.owner && w.panelVisible && !t.input.dragging {
		w.panelReveal = true
	}
}

// Use the committed viewport sizes, before paint and anchor placement.
func (w *surfaceBase) revealPanelFocus() {
	target := w.focusedWidget
	if !w.panelVisible || target == nil || w.imMethod() == nil || w.imWidget != target || !focusEligible(target) {
		return
	}
	client := w.imClient
	visitFocusScrolls(w.owner(), target, func(sv *ScrollView) bool {
		if w.imClient != client || sv.motion.kind != scrollMotionIdle || sv.revealPending || sv.touch != nil && sv.touch.dragging {
			return false
		}
		content, intent := sv.content, sv.scrollIntent
		bounds, ok := w.editorBounds(target, sv.viewport.windowRect())
		if !ok || sv.destroyed || sv.content != content || intent != sv.scrollIntent || target.Root() != w.owner() {
			return false
		}
		rect := sv.panelRevealRect(sv.focusContentRect(bounds), w.panelOcclusion)
		area := sv.contentAreaSize()
		if rect.X < sv.scrollX || rect.Y < sv.scrollY || rect.X+rect.Width > sv.scrollX+area.Width || rect.Y+rect.Height > sv.scrollY+area.Height {
			sv.ScrollIntoView(rect)
		}
		return true
	})
}

// A short field can be exposed in full. For a document or an oversized
// field use the current projected insertion point, including marked text.
func (w *surfaceBase) editorBounds(target Widget, viewport geometry.Rectangle) (geometry.Rectangle, bool) {
	c := w.imClient
	if c == nil || w.imWidget != target || w.activeIM == nil {
		return geometry.Rectangle{}, false
	}
	bounds := target.base().windowRect()
	editor := w.activeIM.contextIdentity().editor
	if editor == nil || editor.singleLine && bounds.Height <= viewport.Height && bounds.Width <= viewport.Width {
		return bounds, true
	}
	rect, ok := c.CaretRect(editor.displayCaret().Offset)
	if !ok || w.imClient != c || w.destroyed || w.focusedWidget != target {
		return geometry.Rectangle{}, false
	}
	// Leave room for the insertion handle when the viewport can fit it.
	// A short viewport still prioritizes the insertion line itself.
	if editor.touch != nil {
		drop := handleSize / 2 * anchorPopoverScale(target)
		if rect.Height+drop <= viewport.Height {
			rect.Height += drop
		}
	}
	return rect, true
}

// A floating panel need not reserve a whole edge. Try the nearest reachable
// clear strip above, below or beside the obstruction, using the same
// unscrolled content coordinates as ScrollIntoView.
func (sv *ScrollView) panelRevealRect(target geometry.Rectangle, occluded []geometry.Rectangle) geometry.Rectangle {
	if len(occluded) == 0 {
		return target
	}
	origin := widgetCoordinates(sv.viewport)
	size := sv.contentAreaSize()
	scale := float32(origin.factor())
	limits := sv.scrollRange()
	x := min(limits.Width, max(0, revealOffset(sv.scrollX, size.Width, target.X, target.Width)))
	y := min(limits.Height, max(0, revealOffset(sv.scrollY, size.Height, target.Y, target.Height)))
	projected := origin.rect(geometry.Rect(target.X-x, target.Y-y, target.Width, target.Height))
	clear := func(r geometry.Rectangle) bool {
		for _, block := range occluded {
			if r.Intersect(block).Width > 0 {
				return false
			}
		}
		return true
	}
	if clear(projected) {
		return target
	}
	best := math.Inf(1)
	result := target
	try := func(dx, dy float32) {
		next := geometry.Point{X: x - dx/scale, Y: y - dy/scale}
		cost := math.Abs(float64(next.X-sv.scrollX)) + math.Abs(float64(next.Y-sv.scrollY))
		if cost >= best || next.X < 0 || next.Y < 0 || next.X > limits.Width || next.Y > limits.Height ||
			next.X > target.X || next.Y > target.Y || next.X+size.Width < target.X+target.Width || next.Y+size.Height < target.Y+target.Height {
			return
		}
		if clear(projected.Translate(geometry.Point{X: dx, Y: dy})) {
			best = cost
			result = geometry.Rectangle{Pos: next, Size: size}
		}
	}
	for _, block := range occluded {
		try(0, block.Y-(projected.Y+projected.Height))
		try(0, block.Y+block.Height-projected.Y)
		try(block.X-(projected.X+projected.Width), 0)
		try(block.X+block.Width-projected.X, 0)
	}
	return result
}
