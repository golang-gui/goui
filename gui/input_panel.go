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

// The client identifies one edit binding. A later explicit scroll can
// supersede the request even while a nested viewport is being arranged.
type panelRevealRequest struct {
	client   *platform.InputMethodClient
	preserve bool
	revision uint64
}

func (r *panelRevealRequest) cancel() {
	r.client = nil
	r.revision++
}

func (w *surfaceBase) canRevealPanelFocus() bool {
	if w.activeIM != nil {
		if editor := w.activeIM.contextIdentity().editor; editor != nil && editor.input.touchDrag != nil {
			return false
		}
	}
	return w.Focused() && w.Visible() && !w.inputBlocked && w.imMethod() != nil &&
		w.focusedWidget != nil && w.imWidget == w.focusedWidget && focusEligible(w.focusedWidget)
}

// Inspect the previous allocation before a size or panel change. A field
// that the user has already scrolled away must not be pulled back.
func (w *surfaceBase) preservePanelFocus() {
	if _, ok := w.platformWindow.(platform.WindowInputPanel); !ok || w.panelReveal.client != nil || !w.canRevealPanelFocus() {
		return
	}
	client, revision := w.imClient, w.panelReveal.revision
	if w.panelFocusVisible() && client == w.imClient && revision == w.panelReveal.revision {
		w.panelReveal.client = client
		w.panelReveal.preserve = true
	}
}

func (w *surfaceBase) panelFocusVisible() bool {
	target := w.focusedWidget
	origin, clip, _ := allocatedWidgetClips(target, geometry.Rect(0, 0, w.width, w.height), nil)
	if emptyRect(clip) || w.destroyed || w.focusedWidget != target || w.activeIM == nil {
		return false
	}
	bounds := target.base().windowRect()
	if editor := w.activeIM.contextIdentity().editor; editor != nil {
		// Use only committed geometry. Do not shape offscreen paragraphs while
		// handling a native notification or turn a cache miss into a scroll.
		index := editor.displayLineAt(editor.displayCaret().Offset)
		caret, ok := editor.viewportCaret(index, editor.paragraphs[index])
		if !ok {
			return false
		}
		bounds = origin.rect(caret)
	}
	if emptyRect(bounds) || bounds.X < clip.X || bounds.Y < clip.Y ||
		bounds.X+bounds.Width > clip.X+clip.Width || bounds.Y+bounds.Height > clip.Y+clip.Height {
		return false
	}
	for _, block := range w.panelOcclusion {
		if !emptyRect(bounds.Intersect(block)) {
			return false
		}
	}
	return true
}

func (w *surfaceBase) revealPanelEditor() {
	if !w.canRevealPanelFocus() {
		return
	}
	w.panelReveal = panelRevealRequest{client: w.imClient, revision: w.panelReveal.revision + 1}
}

// Capture priority before a filter or model callback can explicitly scroll,
// change the binding or perform another edit. Only successful edits reveal.
type panelEditIntent struct {
	host     *surfaceBase
	revision uint64
}

func (t *textEditor) panelEdit() panelEditIntent {
	if w := surfaceCore(t.owner.Root()); w != nil && w.focusedWidget == t.owner && w.panelVisible && !t.input.dragging {
		return panelEditIntent{w, w.panelReveal.revision}
	}
	return panelEditIntent{}
}

func (i panelEditIntent) reveal() {
	if w := i.host; w != nil && w.panelReveal.revision == i.revision {
		w.revealPanelEditor()
	}
}

func (t *textEditor) requestPanelReveal() { t.panelEdit().reveal() }

// Consume one request after layout. The target is measured anew at each
// level because revealing an inner document changes its window coordinates.
func (w *surfaceBase) revealPanelFocus(request panelRevealRequest) {
	current := func() bool {
		return w.panelVisible && w.imClient == request.client && w.panelReveal.revision == request.revision && w.canRevealPanelFocus()
	}
	target := w.focusedWidget
	if !current() || request.preserve && w.panelFocusVisible() {
		return
	}
	visitFocusScrolls(w.owner(), target, func(sv *ScrollView) bool {
		if !current() || !sv.canRevealNow() {
			return false
		}
		content, intent := sv.content, sv.scrollIntent
		bounds, ok := w.editorBounds(target, sv.viewport.windowRect())
		if !ok || !current() || sv.destroyed || sv.content != content || intent != sv.scrollIntent || target.Root() != w.owner() {
			return false
		}
		sv.revealNow(sv.panelRevealRect(sv.focusContentRect(bounds), w.panelOcclusion))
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
		drop := handleDrop * anchorPopoverScale(target)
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
