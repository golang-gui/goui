package gui

import (
	"fmt"
	"unicode/utf8"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/platform"
)

// IMClient is implemented by widgets that accept text input. On every focus
// change the window asks the newly focused widget for its IMContext and, when
// present, binds it to the window's native input method for the duration of
// focus. Call RefreshInputMethod after changing the context while focused.
type IMClient interface {
	IMContext() IMContext
}

// IMCommit is one native text insertion. Composed means the native input method
// identified a composition/text-service result, possibly without any preedit.
// False does not rule out composition on APIs that cannot identify the source.
// Editors can use this fact to separate undo groups; IMContext does not edit.
type IMCommit struct {
	Text     string
	Composed bool
}

// IMContext is a text widget's handle to the input method. The widget creates
// one with NewIMContext, connects Commit/Preedit, and reports its caret; the
// framework does the rest — focus binding, key routing, candidate positioning.
type IMContext interface {
	// ConnectCommit registers a handler for committed text (ordinary typed text,
	// a converted CJK phrase, an emoji, ...). This is the widget's text path.
	ConnectCommit(fn func(commit IMCommit)) signal.Handle
	// ConnectPreedit registers a handler for the in-progress composition string.
	// caret is the cursor position within text as a byte offset; empty text means
	// the composition ended.
	ConnectPreedit(fn func(text string, caret int)) signal.Handle
	// SetCaretRect reports the caret rectangle in the widget's local coordinates
	// so the native IME can position the candidate window. It is a no-op while
	// the context is not the focused one.
	SetCaretRect(rect geometry.Rectangle)
	// Reset cancels any in-progress composition. Widgets rarely need it (focus
	// changes reset automatically); it exists for cases like dropping a
	// composition on Escape.
	Reset()

	// Framework-internal
	contextIdentity() *imContext
	emitCommit(commit IMCommit) bool
	emitPreedit(text string, caret int)
	hasPreedit() bool
	setSurface(w inputMethodHost) // binds to the focused host; nil unbinds
}

// RefreshInputMethod re-queries a focused widget's IMContext after its input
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

// imContext is the sole IMContext implementation.
type imContext struct {
	editor       *textEditor
	applyCommit  func(IMCommit) bool
	applyPreedit func(platform.InputMethodResult) bool
	commit       signal.Signal1[IMCommit]
	preedit      signal.Signal2[string, int]
	host         inputMethodHost // non-nil only while the owning widget is focused
	preediting   bool            // known native preedit; maintained before signal callbacks
}

// NewIMContext creates an input-method context. A text widget owns one for its
// lifetime and returns it from IMClient.IMContext.
func NewIMContext() IMContext {
	return &imContext{}
}

func (c *imContext) ConnectCommit(fn func(commit IMCommit)) signal.Handle {
	return c.commit.Connect(fn)
}

func (c *imContext) ConnectPreedit(fn func(text string, caret int)) signal.Handle {
	return c.preedit.Connect(fn)
}

func (c *imContext) SetCaretRect(rect geometry.Rectangle) {
	if c.host != nil {
		c.host.imSetCaretRect(rect)
	}
}

func (c *imContext) Reset() {
	if c.editor != nil && c.editor.preedit != nil {
		c.editor.cancelPreedit(false)
	}
	c.preediting = false
	if c.host != nil {
		c.host.imReset()
	}
}

// The editor decides acceptance before observers run. Keep the result local:
// an observer can synchronously submit another edit or replace the text.
// Signal-only contexts acknowledge delivery as before.
func (c *imContext) emitCommit(commit IMCommit) bool {
	c.preediting = false
	accepted := c.applyCommit == nil || c.applyCommit(commit)
	c.commit.Emit(commit)
	return accepted
}

func (c *imContext) editPreedit(r platform.InputMethodResult) bool {
	if c.applyPreedit != nil && !c.applyPreedit(r) {
		return false
	}
	c.notifyPreedit(r.Text, r.Caret)
	return true
}

func (c *imContext) notifyPreedit(text string, caret int) {
	c.preediting = text != ""
	c.preedit.Emit(text, caret)
}

func (c *imContext) emitPreedit(text string, caret int) {
	c.editPreedit(platform.InputMethodResult{Kind: platform.InputMethodPreedit, Text: text, Caret: caret})
}

func (c *imContext) hasPreedit() bool { return c.preediting }

func (c *imContext) contextIdentity() *imContext { return c }

func (c *imContext) setSurface(w inputMethodHost) {
	c.host = w
	if w == nil {
		c.preediting = false
	}
}

// commitText shares the native IMContext commit path, never a concrete editor API.
func commitText(root Root, text string) error {
	if !utf8.ValidString(text) {
		return fmt.Errorf("commit text: invalid UTF-8")
	}
	focused, err := textInputFocus(root)
	if err != nil {
		return err
	}
	im := imContextOf(focused)
	// IMClient is implemented by application widgets too: querying it may
	// reenter the GUI. Recheck lifetime, focus AND modal ownership afterwards.
	current, err := textInputFocus(root)
	if err != nil {
		return err
	}
	if im == nil || current != focused {
		return fmt.Errorf("commit text: no editable focus")
	}
	if im.hasPreedit() {
		return fmt.Errorf("commit text: input method composition is active")
	}
	if text != "" {
		im.emitCommit(IMCommit{Text: text})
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

func (c *imContext) method() platform.InputMethod {
	if c.host == nil {
		return nil
	}
	return c.host.imMethod()
}
