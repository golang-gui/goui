package ios

import (
	"sync"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/common"
	cg "github.com/golang-gui/goui/platform/darwin/frameworks/core_graphics"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/foundation"
	ui "github.com/golang-gui/goui/platform/darwin/frameworks/uikit"
	"github.com/golang-gui/goui/platform/internal/mobile"
)

type inputMethod struct {
	window     *Window
	input      mobile.Input
	view       ui.UIView
	generation uintptr
	caret      geometry.Rectangle
	requested  bool
}

var initInput = sync.OnceValue(func() error { return ui.ImplementTextInput(inputOverrides()) })

func (*Platform) NewInputMethod(window common.Window) (common.InputMethod, error) {
	w, ok := window.(*Window)
	if !ok || w == nil || w.Destroyed() || w.im != nil {
		return nil, common.ErrUnavailable
	}
	if err := initInput(); err != nil {
		return nil, err
	}
	im := &inputMethod{window: w}
	w.im = im
	return im, nil
}

func (im *inputMethod) detach() {
	v := im.view
	im.view = ui.UIView{}
	releaseInputView(v)
}

func releaseInputView(v ui.UIView) {
	if v.Valid() {
		if v.IsFirstResponder() {
			v.ResignFirstResponder()
		}
		v.RemoveInputView()
	}
}
func (im *inputMethod) SetClient(client *common.InputMethodClient) {
	if im.window == nil || client == im.input.Client {
		return
	}
	im.input.Bind(client)
	im.generation++
	im.caret = geometry.Rectangle{}
	if client == nil {
		im.requested = false
	}
	// Navigation by hardware keyboard needs a responder before the next key.
	im.replaceView(client != nil && (im.requested || im.window.dispatchingKeyDown))
}

// Invalidate callbacks from the old editor first. Let UIKit transfer first
// responder directly to the new view before taking the old one off screen.
// Each binding keeps its own text ranges, tokenizer and secure input traits.
func (im *inputMethod) replaceView(activate bool) {
	previous := im.view
	im.view = ui.UIView{}
	if activate {
		_ = im.activate()
	}
	releaseInputView(previous)
}

func (w *Window) ShowInputPanel() error {
	if w.Destroyed() || w.state.bound != w || w.im == nil {
		return common.ErrUnavailable
	}
	return w.im.activate()
}

func (w *Window) HideInputPanel() error {
	if w.Destroyed() || w.state.bound != w || !w.state.foreground || w.im == nil {
		return common.ErrUnavailable
	}
	return w.im.deactivate()
}

// The editing responder also serves hardware input. Its activation is not
// an observation of software keyboard visibility.
func (im *inputMethod) activate() error {
	w := im.window
	if w == nil || w.Destroyed() || im.input.Client == nil {
		return common.ErrUnavailable
	}
	h := w.state
	if h.bound != w || !h.view.Valid() || !h.foreground || !h.window.IsKeyWindow() {
		return common.ErrUnavailable
	}
	im.requested = true
	if !im.view.Valid() {
		generation, parent := im.generation, h.view
		state, ok := im.input.State()
		if !ok || im.window != w || im.generation != generation || h.view.ID != parent.ID || !im.requested {
			return common.ErrUnavailable
		}
		im.view = parent.NewInputView(state.Obscured, state.Multiline)
	}
	if !im.view.Valid() || !im.view.BecomeFirstResponder() {
		return common.ErrUnavailable
	}
	return nil
}
func (im *inputMethod) deactivate() error {
	view := im.view
	if view.Valid() && view.IsFirstResponder() && !view.ResignFirstResponder() {
		return common.ErrUnavailable
	}
	if im.view.ID == view.ID {
		im.requested = false
	}
	return nil
}
func (im *inputMethod) Reset() {
	if im.input.Editing {
		return
	}
	im.generation++
	im.input.Changed(common.InputMethodTextChanged)
	if im.view.Valid() {
		im.view.NotifyInput(true, true)
	}
}
func (im *inputMethod) SetCaretRect(rect geometry.Rectangle) { im.caret = rect }
func (im *inputMethod) Update(changes common.InputMethodChanges) {
	im.input.Changed(changes)
	if im.input.Editing || !im.view.Valid() {
		return
	}
	if changes&common.InputMethodConfigChanged != 0 {
		im.generation++
		im.replaceView(im.requested)
		return
	}
	im.view.NotifyInput(changes&common.InputMethodTextChanged != 0, changes&common.InputMethodSelectionChanged != 0)
}
func (im *inputMethod) Destroy() {
	if w := im.window; w != nil {
		w.im = nil
		im.window = nil
	}
	im.input.Bind(nil)
	im.requested = false
	im.detach()
}

func withInput(v ID, fn func(*inputMethod)) {
	onSystemThread(func() {
		w := iosHost.bound
		if w == nil || w.Destroyed() || w.im == nil || !iosHost.foreground || !w.im.requested || w.im.view.ID != v || w.im.input.Client == nil {
			return
		}
		fn(w.im)
	})
}
func (im *inputMethod) scale() float64 {
	if s := common.GetPreferScale(); s > 0 && im.window.state.scale > 0 {
		return float64(s / im.window.state.scale)
	}
	return 1
}

func inputOverrides() ui.UITextInputOverride {
	edit := func(v ID, kind common.InputMethodKind, a, b int, text string) {
		withInput(v, func(im *inputMethod) { im.input.Edit(kind, a, b, text) })
	}
	return ui.UITextInputOverride{
		State: func(v ID) (s ui.TextState) {
			withInput(v, func(im *inputMethod) {
				value, ok := im.input.State()
				if !ok || im.view.ID != v {
					return
				}
				s = ui.TextState{Length: value.Length, Anchor: value.Anchor, Caret: value.Caret, Start: value.ComposingStart, End: value.ComposingEnd, Generation: im.generation}
			})
			return
		},
		Text: func(v ID, a, b int) (text string, ok bool) {
			withInput(v, func(im *inputMethod) { text, ok = im.input.Text(a, b); ok = ok && im.view.ID == v })
			return
		},
		Insert: func(v ID, text string) {
			withInput(v, func(im *inputMethod) {
				kind := common.InputMethodCommit
				state, ok := im.input.State()
				if !ok || im.view.ID != v {
					return
				}
				if text == "\n" && !state.Multiline {
					kind = common.InputMethodSubmit
				}
				if im.input.Edit(kind, 0, 0, text) && kind == common.InputMethodSubmit && im.view.ID == v {
					_ = im.deactivate()
				}
			})
		},
		Delete: func(v ID) { edit(v, common.InputMethodDeleteBackward, 0, 0, "") },
		Selection: func(v ID, a, b int) (rects []cg.CGRect) {
			withInput(v, func(im *inputMethod) {
				client, scale := im.input.Client, im.scale()
				if client.SelectionRects == nil {
					return
				}
				start, end, ok := im.input.Range(a, b)
				if !ok || im.input.Client != client || im.view.ID != v {
					return
				}
				for _, r := range client.SelectionRects(start, end) {
					rects = append(rects, cg.CGRectMake(float64(r.X)*scale, float64(r.Y)*scale, float64(r.Width)*scale, float64(r.Height)*scale))
				}
			})
			return
		},
		Select:  func(v ID, a, b int) { edit(v, common.InputMethodSelect, a, b, "") },
		Replace: func(v ID, a, b int, t string) { edit(v, common.InputMethodReplace, a, b, t) },
		Mark:    func(v ID, t string, a, b int) { edit(v, common.InputMethodSetComposingText, a, b, t) },
		Finish:  func(v ID) { edit(v, common.InputMethodFinish, 0, 0, "") },
		Caret: func(v ID, at int) (rect cg.CGRect) {
			withInput(v, func(im *inputMethod) {
				scale := im.scale()
				r, ok := im.input.Caret(at)
				if !ok {
					r = im.caret
				}
				rect = cg.CGRectMake(float64(r.X)*scale, float64(r.Y)*scale, float64(r.Width)*scale, float64(r.Height)*scale)
			})
			return
		},
		Hit: func(v ID, p cg.CGPoint) (at int) {
			withInput(v, func(im *inputMethod) {
				scale := im.scale()
				at = im.input.Hit(geometry.Point{X: float32(p.X / scale), Y: float32(p.Y / scale)})
			})
			return
		},
	}
}
