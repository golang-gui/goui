package gui

import (
	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/gui/textedit"
	"github.com/golang-gui/goui/layout"
)

// TextModel is a shareable document. Its implementation lives in textedit.
type TextModel = textedit.Model

// TextRange is a half-open range of UTF-8 byte offsets.
type TextRange = textedit.Range

// TextSelection preserves anchor and caret direction.
type TextSelection = textedit.Selection

// TextEdit describes one document replacement.
type TextEdit = textedit.Edit

// TextChange reports one committed model revision.
type TextChange = textedit.Change

// InputFilter transforms or rejects user edits. It does not filter model
// mutations, declarative assignments or history replay.
type InputFilter = textedit.InputFilter

// NewTextModel creates a document with normalized UTF-8 text and LF line breaks.
func NewTextModel(text string) *TextModel { return textedit.NewModel(text) }

// TextView is a plain multiline editor. Model and history can be shared;
// selection, input state, scrolling and native layouts belong to each view.
// Measure follows its displayed content height at the allocated width, within
// the parent's constraints and its own MinSize/MaxSize. Empty text takes one line.
// Place it in a ScrollView for scrolling and scrollbars. Set that ScrollView's
// StyleName to "text-view" to frame the viewport and its bars as one editor.
// Secondary click or Shift+F10 opens its standard editing context menu.
type TextView struct {
	WidgetBase
	*textEditor
}

func NewTextView() *TextView {
	t := &TextView{}
	t.textEditor = newTextEditor(t, false, geometry.UniformInsets(4))
	return t
}

func (t *TextView) Model() *TextModel { return t.model }

// Placeholder is the normalized hint shown while the document is empty and
// has no IME preedit, including while focused. It belongs to this view only.
func (t *TextView) Placeholder() string { return t.placeholder }

// SetPlaceholder sets a hint, preserving normalized LF breaks and following
// WrapMode. Empty disables it. It does not affect the model or content size.
func (t *TextView) SetPlaceholder(text string) { t.setPlaceholder(text) }

// SetModel resets selection and scrolling, leaving the old model/history
// intact. nil creates an empty model; passing the current model is a no-op.
func (t *TextView) SetModel(model *TextModel) { t.setModel(model) }
func (t *TextView) Selection() TextSelection  { return t.selection }

// SetSelection clamps UTF-8 byte offsets to the document and whole Cluster
// boundaries when typography is available, preserving selection direction.
func (t *TextView) SetSelection(s TextSelection) { t.setSelectionValue(s) }
func (t *TextView) ReadOnly() bool               { return t.readOnly }
func (t *TextView) InputFilter() InputFilter     { return t.inputFilter }

// SetInputFilter replaces the view-local policy for future user edits. Nil
// removes it; replacing a policy does not edit text, clear history or reset IME.
func (t *TextView) SetInputFilter(filter InputFilter) { t.inputFilter = filter }
func (t *TextView) SetReadOnly(value bool)            { t.setReadOnly(value) }
func (t *TextView) AcceptsTab() bool                  { return t.acceptsTab }
func (t *TextView) SetAcceptsTab(value bool)          { t.setAcceptsTab(value) }
func (t *TextView) WrapMode() WrapMode                { return t.wrap }
func (t *TextView) SetWrapMode(value WrapMode)        { t.setWrapMode(value) }
func (t *TextView) Padding() geometry.Insets          { return t.padding }
func (t *TextView) SetPadding(value geometry.Insets)  { t.setPadding(value) }
func (t *TextView) ConnectChange(fn func(TextChange)) signal.Handle {
	return t.connectChange(fn)
}
func (t *TextView) ConnectSelection(fn func(TextSelection)) signal.Handle {
	return t.connectSelection(fn)
}
func (t *TextView) ConnectScrollIntoView(fn func(geometry.Rectangle)) signal.Handle {
	return t.connectScrollIntoView(fn)
}
func (t *TextView) InputMethodContext() InputMethodContext         { return t.inputMethodContext() }
func (t *TextView) StyleChanged()                                  { t.styleChanged() }
func (t *TextView) ContentSize() geometry.Size                     { return t.contentSize() }
func (t *TextView) Measure(c layout.Constraint) layout.Measurement { return t.measure(c) }
func (t *TextView) Arrange(rect geometry.Rectangle)                { t.arrange(rect) }
func (t *TextView) LayoutVisible(viewport geometry.Size, offset geometry.Point) {
	t.layoutVisible(viewport, offset)
}
func (t *TextView) Paint(p Painter)      { t.paint(p) }
func (t *TextView) Snapshot() WidgetInfo { return t.snapshot() }
