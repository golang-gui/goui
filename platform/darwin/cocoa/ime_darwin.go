package cocoa

import (
	"errors"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/common"
	"github.com/golang-gui/goui/platform/events"

	. "github.com/golang-gui/goui/platform/darwin/frameworks/appkit"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/core_graphics"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/foundation"
)

// inputMethod is the cocoa InputMethod. The content view is an NSTextInputClient
// (registered by appkit via the NSViewOverride text-input funcs below); the
// protocol methods find this per-window state via windowForView(self).
type inputMethod struct {
	window            *Window
	client            *common.InputMethodClient
	discarding        bool
	marked            string             // current preedit
	caret             geometry.Rectangle // caret rect in window-logical coordinates
	pending           NSEvent            // key being interpreted, re-emitted from doCommandBySelector
	pendingValid      bool
	pendingDispatched bool // context already produced text or a command for pending
}

// newInputMethod creates the cocoa input method for window.
func newInputMethod(window common.Window) (*inputMethod, error) {
	win, ok := window.(*Window)
	if !ok {
		return nil, errors.New("cocoa: invalid window for input method")
	}
	im := &inputMethod{window: win}
	win.im = im
	return im, nil
}

// SetCaretRect stores logical coordinates so candidate placement can use the
// current backing scale when AppKit requests it, including after a screen move.
func (im *inputMethod) SetCaretRect(rect geometry.Rectangle) {
	if im.window == nil || im.client == nil {
		return
	}
	im.caret = rect
}

func (im *inputMethod) Reset() {
	if im.marked == "" || im.client == nil || im.discarding {
		return
	}
	client := im.client
	im.discardMarked()
	if im.window != nil && im.client == client {
		client.Apply(common.InputMethodResult{Kind: common.InputMethodPreedit})
	}
}

func (im *inputMethod) Destroy() {
	if im.window != nil {
		im.window.im = nil
		im.window = nil
		im.client = nil
		im.marked = ""
	}
}

// interpret routes a key press through the input context (called from keyDown
// while a text widget is focused). Text becomes insertText/setMarkedText; other
// keys come back via doCommandBySelector and are re-emitted as KeyEvents.
func (im *inputMethod) interpret(view NSView, event NSEvent) {
	previous, valid, dispatched := im.pending, im.pendingValid, im.pendingDispatched
	defer func() { im.pending, im.pendingValid, im.pendingDispatched = previous, valid, dispatched }()
	im.pending = event
	im.pendingValid = true
	im.pendingDispatched = false
	handled := false
	if ctx := view.InputContext(); ctx.Valid() {
		handled = ctx.HandleEvent(event)
	}
	// A command such as Cmd+S need not be an NSTextInputClient editing
	// selector. Do not lose it when the input context declines the event.
	if !handled && !im.pendingDispatched && im.client != nil && im.window != nil {
		im.pendingDispatched = true
		im.window.emitKey(events.KeyDown, event, event.IsARepeat())
	}
}

// Widget focus can change without changing the first responder. On macOS 15
// Simplified Pinyin can leave the candidate panel open if the mark is discarded
// before the input session ends. Let AppKit deactivate the active view first.
func (im *inputMethod) discardMarked() {
	w := im.window
	if w == nil || im.marked == "" || im.discarding {
		return
	}
	ctx := w.view.InputContext()
	if !ctx.Valid() {
		im.marked = ""
		return
	}
	// Resigning and discarding may synchronously call NSTextInputClient.
	// Keep the mark queryable until resignation, but reject edits throughout.
	im.discarding = true
	defer func() { im.discarding = false }()
	ctx.Retain()
	defer ctx.Release()
	resigned := ctx.ID == NSTextInputContextClassId.CurrentInputContext().ID &&
		w.window.FirstResponder().ID == w.view.ID && w.window.MakeFirstResponder(NSResponder{})
	if im.window != w {
		return
	}
	im.marked = ""
	ctx.DiscardMarkedText()
	// Never displace a responder installed by a nested callback.
	if resigned && im.window == w && w.window.FirstResponder().ID == w.window.ID {
		w.window.MakeFirstResponder(w.view.NSResponder)
	}
}

// --- NSTextInputClient method implementations (wired via the NSViewOverride) ---

func imForView(self NSView) *inputMethod {
	if w := windowForView(self); w != nil {
		return w.im
	}
	return nil
}

func imInsertText(self NSView, text string, replace NSRange) {
	im := imForView(self)
	if im == nil || im.client == nil || im.discarding {
		return
	}
	im.pendingDispatched = true
	composed := im.marked != ""
	im.marked = ""
	im.client.Apply(common.InputMethodResult{Kind: common.InputMethodCommit, Text: text, Composed: composed})
}

func imSetMarkedText(self NSView, text string, selected, replace NSRange) {
	im := imForView(self)
	if im == nil || im.client == nil || im.discarding {
		return
	}
	im.pendingDispatched = true
	im.marked = text
	im.client.Apply(common.InputMethodResult{
		Kind:  common.InputMethodPreedit,
		Text:  text,
		Caret: byteOffsetForUTF16(text, int(selected.Location)),
	})
}

func imUnmarkText(self NSView) {
	im := imForView(self)
	if im == nil || im.client == nil || im.discarding {
		return
	}
	im.marked = ""
	im.client.Apply(common.InputMethodResult{Kind: common.InputMethodPreedit})
}

func imHasMarkedText(self NSView) bool {
	im := imForView(self)
	return im != nil && im.marked != ""
}

func imMarkedRange(self NSView) NSRange {
	im := imForView(self)
	if im == nil || im.marked == "" {
		return NSRange{Location: NSNotFound}
	}
	return NSRange{Location: 0, Length: NSUInteger(utf16Len(im.marked))}
}

func imSelectedRange(self NSView) NSRange {
	// No document model is exposed to the IME; report "no selection".
	return NSRange{Location: NSNotFound}
}

func imFirstRect(self NSView, r NSRange, actual uintptr) NSRect {
	im := imForView(self)
	if im == nil || im.window == nil {
		return NSRect{}
	}
	// Recompute screen coordinates on demand so the position stays correct
	// after the window is dragged.
	view := im.window.view
	scale := im.window.pointsPerLogicalUnit()
	rect := im.caret
	local := NSMakeRect(
		CGFloat(rect.X)*scale,
		view.Bounds().Size.Height-CGFloat(rect.Y+rect.Height)*scale,
		CGFloat(rect.Width)*scale,
		CGFloat(rect.Height)*scale,
	)
	return im.window.window.ConvertRectToScreen(view.ConvertRectToWindow(local))
}

func imAttributedSubstring(self NSView, r NSRange, actual uintptr) ID { return 0 }

func imValidAttributes(self NSView) ID { return 0 }

func imCharacterIndexForPoint(self NSView, point NSPoint) uint { return NSNotFound }

func imDoCommandBySelector(self NSView, selector SEL) {
	im := imForView(self)
	if im == nil || im.window == nil || im.discarding || !im.pendingValid {
		return
	}
	if im.pendingDispatched {
		return
	}
	im.pendingDispatched = true
	// interpretKeyEvents turned this key into an editing/navigation command; the
	// widget handles it via the ordinary key path.
	im.window.emitKey(events.KeyDown, im.pending, im.pending.IsARepeat())
}

// --- helpers ---

func utf16Len(s string) (n int) {
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return
}

// byteOffsetForUTF16 converts a UTF-16 code-unit offset within s to a byte offset.
func byteOffsetForUTF16(s string, utf16Pos int) int {
	if utf16Pos <= 0 {
		return 0
	}
	offset := 0
	u16 := 0
	for offset < len(s) && u16 < utf16Pos {
		r, size := utf8.DecodeRuneInString(s[offset:])
		rlen := utf16.RuneLen(r)
		if u16+rlen > utf16Pos {
			break
		}
		u16 += rlen
		offset += size
	}
	return offset
}

func (im *inputMethod) SetClient(client *common.InputMethodClient) {
	if im.client == client {
		return
	}
	// AppKit manages input context activation through the first responder.
	im.client = client
	im.discardMarked()
}

// This backend consumes key events and the caret directly, without a document mirror.
func (*inputMethod) Update(common.InputMethodChanges) {}
