package gui

import (
	"fmt"
	"unicode/utf8"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/optional"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/platform"
)

// InputMethodClient supplies the focused widget's editing context. Return nil
// when editing is disabled. Call RefreshInputMethod if this changes in focus.
type InputMethodClient interface {
	InputMethodContext() InputMethodContext
}

// InputMethodCommitRequest inserts Text at the current selection or composition.
// A present Replacement instead edits that explicit projected range, including
// a possible insertion at zero. A change inside marked text preserves the mark.
type InputMethodCommitRequest struct {
	Text        string
	Replacement optional.Optional[TextRange]
	// Composed records a known text service result, even without prior preedit.
	Composed bool
}

// InputMethodPreeditKind distinguishes the native composition operations.
type InputMethodPreeditKind uint8

const (
	// Temporary preedit, canceled on ordinary focus loss.
	InputMethodPreeditUpdate InputMethodPreeditKind = iota
	// Document composition, normally finished before moving focus.
	InputMethodPreeditCompose
	// Mark existing text without changing the selection.
	InputMethodPreeditMark
	// Keep the current composition and end it.
	InputMethodPreeditFinish
	// Discard the composition without writing history.
	InputMethodPreeditCancel
)

// InputMethodPreeditRequest supplies Text and a selection relative to Text
// for Update and Compose. Mark uses only Range, in projected document bytes.
// Finish and Cancel carry no additional arguments.
type InputMethodPreeditRequest struct {
	Kind      InputMethodPreeditKind
	Text      string
	Selection TextSelection
	Range     TextRange
}

// InputMethodDeleteKind distinguishes a backspace from a two-sided deletion.
type InputMethodDeleteKind uint8

const (
	InputMethodDeleteBackward InputMethodDeleteKind = iota
	InputMethodDeleteSurrounding
)

// InputMethodDeleteRequest uses Before and After only for Surrounding.
// Both ranges refer to the same projection. Delete both or neither, preserving
// the selection and marked span. Backward uses the editor's deletion rules.
type InputMethodDeleteRequest struct {
	Kind   InputMethodDeleteKind
	Before TextRange
	After  TextRange
}

// InputMethodState describes the editor's current text projection. Length
// and all positions are UTF-8 byte offsets. A mark need not contain the caret.
type InputMethodState struct {
	Length    int
	Selection TextSelection
	Composing optional.Optional[TextRange]
	Multiline bool
	Obscured  bool
}

// InputMethodChanges identifies invalidated parts of the input state.
type InputMethodChanges uint8

const (
	InputMethodTextChanged InputMethodChanges = 1 << iota
	InputMethodSelectionChanged
	InputMethodConfigChanged
)

// InputMethodContext connects a widget to native text services. Requests run
// synchronously on the GUI thread. Output pointers are borrowed for the call.
// All active connections run in order and share the output of this call.
// An edit starts with accepted set to false. Set it to true only after the
// new projection can be read. Observers should leave the result untouched.
// Changing the result cannot undo an edit. Queries are optional.
// All geometry is widget-local DIP and text positions are UTF-8 byte offsets.
type InputMethodContext interface {
	ConnectCommit(func(request InputMethodCommitRequest, accepted *bool)) signal.Handle
	ConnectPreedit(func(request InputMethodPreeditRequest, accepted *bool)) signal.Handle
	ConnectSelection(func(selection TextSelection, accepted *bool)) signal.Handle
	ConnectDelete(func(request InputMethodDeleteRequest, accepted *bool)) signal.Handle
	ConnectSubmit(func(accepted *bool)) signal.Handle

	// Provide State and Text together for surrounding text and offset conversion.
	ConnectQueryState(func(result *optional.Optional[InputMethodState])) signal.Handle
	// Start must be a rune boundary. Round an end inside a rune down.
	ConnectQueryText(func(r TextRange, result *optional.Optional[string])) signal.Handle
	ConnectQueryCaret(func(offset int, result *optional.Optional[geometry.Rectangle])) signal.Handle
	// Return visible fragments only. The caller copies the slice before translation.
	ConnectQuerySelection(func(r TextRange, rects *[]geometry.Rectangle)) signal.Handle
	ConnectQueryPosition(func(point geometry.Point, result *optional.Optional[int])) signal.Handle

	// SetCaretRect reports the current insertion line for candidate placement.
	SetCaretRect(geometry.Rectangle)
	// Update invalidates native state after an application change.
	Update(InputMethodChanges)
	// Reset cancels composition without transferring focus.
	Reset()

	contextIdentity() *inputMethodContext
	emitCommit(InputMethodCommitRequest) bool
	emitPreedit(string, int)
	hasPreedit() bool
	setSurface(inputMethodHost)
}

// RefreshInputMethod re-queries a focused widget's InputMethodContext after its input
// policy changes, for example when toggling read-only mode. Call it on the GUI
// thread. It does not move focus or activate a surface. Unmounted, destroyed,
// unfocused widgets and hosts without native input-method binding are ignored.
// Refreshing the same underlying context preserves any active composition.
func RefreshInputMethod(widget Widget) {
	if widget == nil || widget.base().destroyed {
		return
	}
	w := surfaceCore(widget.Root())
	if w == nil || w.destroyed || w.focusedWidget != widget {
		return
	}
	w.updateInputMethod(widget)
	if !w.destroyed {
		w.requestPaint()
	}
}

type inputMethodHost interface {
	imSetCaretRect(geometry.Rectangle)
	imReset()
	imMethod() platform.InputMethod
}

type inputMethodContext struct {
	host                inputMethodHost
	binding             uint64
	compositionRevision uint64
	preediting          bool
	resetting           bool
	commit              signal.Signal2[InputMethodCommitRequest, *bool]
	preedit             signal.Signal2[InputMethodPreeditRequest, *bool]
	selection           signal.Signal2[TextSelection, *bool]
	delete              signal.Signal2[InputMethodDeleteRequest, *bool]
	submit              signal.Signal1[*bool]
	state               signal.Signal1[*optional.Optional[InputMethodState]]
	text                signal.Signal2[TextRange, *optional.Optional[string]]
	caret               signal.Signal2[int, *optional.Optional[geometry.Rectangle]]
	rects               signal.Signal2[TextRange, *[]geometry.Rectangle]
	position            signal.Signal2[geometry.Point, *optional.Optional[int]]
}

// NewInputMethodContext creates a stable context for one editing target.
func NewInputMethodContext() InputMethodContext { return &inputMethodContext{} }

func (c *inputMethodContext) ConnectCommit(fn func(InputMethodCommitRequest, *bool)) signal.Handle {
	return c.commit.Connect(fn)
}

func (c *inputMethodContext) ConnectPreedit(fn func(InputMethodPreeditRequest, *bool)) signal.Handle {
	return c.preedit.Connect(fn)
}

func (c *inputMethodContext) ConnectDelete(fn func(InputMethodDeleteRequest, *bool)) signal.Handle {
	return c.delete.Connect(fn)
}

func (c *inputMethodContext) ConnectSelection(fn func(TextSelection, *bool)) signal.Handle {
	return c.selection.Connect(fn)
}

func (c *inputMethodContext) ConnectSubmit(fn func(*bool)) signal.Handle {
	return c.submit.Connect(fn)
}

func (c *inputMethodContext) ConnectQueryState(fn func(*optional.Optional[InputMethodState])) signal.Handle {
	return c.state.Connect(fn)
}

func (c *inputMethodContext) ConnectQueryText(fn func(TextRange, *optional.Optional[string])) signal.Handle {
	return c.text.Connect(fn)
}

func (c *inputMethodContext) ConnectQueryCaret(fn func(int, *optional.Optional[geometry.Rectangle])) signal.Handle {
	return c.caret.Connect(fn)
}

func (c *inputMethodContext) ConnectQuerySelection(fn func(TextRange, *[]geometry.Rectangle)) signal.Handle {
	return c.rects.Connect(fn)
}

func (c *inputMethodContext) ConnectQueryPosition(fn func(geometry.Point, *optional.Optional[int])) signal.Handle {
	return c.position.Connect(fn)
}

func (c *inputMethodContext) SetCaretRect(rect geometry.Rectangle) {
	if c.host != nil {
		c.host.imSetCaretRect(rect)
	}
}

func (c *inputMethodContext) Update(changes InputMethodChanges) {
	if c.host == nil {
		return
	}
	if im := c.host.imMethod(); im != nil {
		var mask platform.InputMethodChanges
		if changes&InputMethodTextChanged != 0 {
			mask |= platform.InputMethodTextChanged
		}
		if changes&InputMethodSelectionChanged != 0 {
			mask |= platform.InputMethodSelectionChanged
		}
		if changes&InputMethodConfigChanged != 0 {
			mask |= platform.InputMethodConfigChanged
		}
		if mask != 0 {
			im.Update(mask)
		}
	}
}

func (c *inputMethodContext) Reset() {
	if c.resetting {
		return
	}
	binding := c.binding
	c.resetting = true
	defer func() {
		if c.binding == binding {
			c.resetting = false
		}
	}()
	c.cancel()
	if c.host != nil && c.binding == binding {
		c.host.imReset()
	}
}

func (c *inputMethodContext) cancel() bool {
	return c.requestPreedit(InputMethodPreeditRequest{Kind: InputMethodPreeditCancel})
}

func (c *inputMethodContext) emitCommit(r InputMethodCommitRequest) bool {
	if !r.Replacement.HasValue() {
		c.compositionRevision++
		c.preediting = false
	}
	var accepted bool
	c.commit.Emit(r, &accepted)
	return accepted
}

func (c *inputMethodContext) emitPreedit(text string, caret int) {
	c.apply(platform.InputMethodResult{Kind: platform.InputMethodPreedit, Text: text, Caret: caret}, func() bool { return true })
}

func (c *inputMethodContext) queryState() (InputMethodState, bool) {
	var value optional.Optional[InputMethodState]
	c.state.Emit(&value)
	if !value.HasValue() {
		return InputMethodState{}, false
	}
	s := value.Value()
	valid := func(r TextRange) bool { return r.Start >= 0 && r.Start <= r.End && r.End <= s.Length }
	if !valid(s.Selection.Range()) || s.Composing.HasValue() && !valid(s.Composing.Value()) {
		return InputMethodState{}, false
	}
	return s, true
}

func (c *inputMethodContext) hasPreedit() bool {
	if s, ok := c.queryState(); ok {
		return s.Composing.HasValue()
	}
	return c.preediting
}

func (c *inputMethodContext) contextIdentity() *inputMethodContext { return c }
func (c *inputMethodContext) setSurface(w inputMethodHost) {
	c.binding++
	c.compositionRevision++
	c.resetting = false
	c.host = w
	if w == nil {
		c.preediting = false
	}
}

func (c *inputMethodContext) apply(r platform.InputMethodResult, current func() bool) bool {
	var accepted bool
	switch r.Kind {
	case platform.InputMethodCommit:
		return c.emitCommit(InputMethodCommitRequest{Text: r.Text, Composed: r.Composed})
	case platform.InputMethodReplace:
		return c.emitCommit(InputMethodCommitRequest{Text: r.Text, Replacement: optional.Value(TextRange{Start: r.Start, End: r.End})})
	case platform.InputMethodSelect:
		c.selection.Emit(TextSelection{Anchor: r.Anchor, Caret: r.Caret}, &accepted)
	case platform.InputMethodSubmit:
		c.submit.Emit(&accepted)
	case platform.InputMethodDeleteBackward:
		c.delete.Emit(InputMethodDeleteRequest{Kind: InputMethodDeleteBackward}, &accepted)
	case platform.InputMethodDeleteSurrounding:
		s, ok := c.queryState()
		if !ok || !current() {
			return false
		}
		span := s.Selection.Range()
		if s.Composing.HasValue() {
			mark := s.Composing.Value()
			span.Start = min(span.Start, mark.Start)
			span.End = max(span.End, mark.End)
		}
		if r.Start < 0 || r.Start > span.Start || r.End < span.End || r.End > s.Length {
			return false
		}
		c.delete.Emit(InputMethodDeleteRequest{
			Kind:   InputMethodDeleteSurrounding,
			Before: TextRange{Start: r.Start, End: span.Start},
			After:  TextRange{Start: span.End, End: r.End},
		}, &accepted)
	case platform.InputMethodCancel:
		return c.cancel()
	case platform.InputMethodPreedit, platform.InputMethodSetComposingText:
		if r.Text == "" {
			return c.cancel()
		}
		p := InputMethodPreeditRequest{Kind: InputMethodPreeditUpdate}
		if r.Kind == platform.InputMethodSetComposingText {
			p.Kind = InputMethodPreeditCompose
		}
		p.Text = r.Text
		p.Selection = TextSelection{Anchor: r.Caret, Caret: r.Caret}
		if r.HasSelection {
			p.Selection.Anchor = r.Anchor
		}
		return c.requestPreedit(p)
	case platform.InputMethodMark:
		return c.requestPreedit(InputMethodPreeditRequest{
			Kind:  InputMethodPreeditMark,
			Range: TextRange{Start: r.Start, End: r.End},
		})
	case platform.InputMethodFinish:
		return c.requestPreedit(InputMethodPreeditRequest{Kind: InputMethodPreeditFinish})
	default:
		return false
	}
	return accepted
}

// Keep a fallback only for contexts without a state provider. Nested edits
// and replacement bindings own their new state even if the outer edit fails.
func (c *inputMethodContext) requestPreedit(p InputMethodPreeditRequest) bool {
	c.compositionRevision++
	revision, previous := c.compositionRevision, c.preediting
	c.preediting = p.Text != "" || p.Range.Start < p.Range.End
	var accepted bool
	c.preedit.Emit(p, &accepted)
	if !accepted && revision == c.compositionRevision {
		c.preediting = previous
	}
	return accepted
}

// commitText shares the native InputMethodContext commit path, never a concrete editor API.
func commitText(root Root, text string) error {
	if !utf8.ValidString(text) {
		return fmt.Errorf("commit text: invalid UTF-8")
	}
	focused, err := textInputFocus(root)
	if err != nil {
		return err
	}
	im := inputMethodContextOf(focused)
	// InputMethodClient is implemented by application widgets too: querying it may
	// reenter the GUI. Recheck lifetime, focus AND modal ownership afterwards.
	current, err := textInputFocus(root)
	if err != nil {
		return err
	}
	if im == nil || current != focused {
		return fmt.Errorf("commit text: no editable focus")
	}
	ctx := im.contextIdentity()
	binding := ctx.binding
	if im.hasPreedit() {
		return fmt.Errorf("commit text: input method composition is active")
	}
	// QueryState is an application callback too. Reject a stale focus grant.
	current, err = textInputFocus(root)
	if err != nil {
		return err
	}
	if current != focused || ctx.binding != binding {
		return fmt.Errorf("commit text: editing target changed")
	}
	if text != "" {
		im.emitCommit(InputMethodCommitRequest{Text: text})
	}
	return nil
}

func textInputFocus(root Root) (Widget, error) {
	ensureModalRoot(root)
	switch host := root.(type) {
	case Surface:
		core := surfaceCore(host)
		if core == nil || core.destroyed || core.frameSuspended {
			return nil, fmt.Errorf("commit text: surface is unavailable")
		}
		if modalRootBlocked(core.owner()) || core.modalTarget != nil {
			return nil, fmt.Errorf("commit text: surface input is blocked by a modal target")
		}
	case *popover:
		popup := host
		if popup.destroyed || !popup.visible {
			return nil, fmt.Errorf("commit text: popover is unavailable")
		}
		if !popup.ownsModalInput() {
			return nil, fmt.Errorf("commit text: popover does not own modal input")
		}
	}
	focused := root.(EventTarget).FocusedWidget()
	if focused == nil || focused.base().destroyed || focused.Root() != root ||
		!focused.Focused() || !visibleInTree(focused) || !IsEnabled(focused) || !modalWidgetAllowed(focused) {
		return nil, fmt.Errorf("commit text: no editable focus")
	}
	return focused, nil
}
