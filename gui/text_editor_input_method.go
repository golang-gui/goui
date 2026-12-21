package gui

import (
	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/optional"
	"github.com/golang-gui/goui/gui/textedit"
)

func (t *textEditor) imState() InputMethodState {
	s := InputMethodState{Length: t.model.Len(), Selection: t.selection, Multiline: !t.singleLine, Obscured: t.obscured}
	if p := t.preedit; p != nil {
		r := p.Replacement()
		end := r.Start + len(p.Text())
		s.Composing.SetValue(TextRange{Start: r.Start, End: end})
		s.Length += end - r.End
		s.Selection = t.compositionSelection
	}
	return s
}

func (t *textEditor) imText(start, end int) string {
	if start < 0 || end < start || end > t.imState().Length {
		return ""
	}
	// The native adapter asks in bounded blocks, which can end within a rune.
	for n := 0; n < 4 && end > start; n++ {
		var value string
		var err error
		if p := t.preedit; p != nil {
			value, err = p.Slice(t.model, TextRange{Start: start, End: end})
		} else {
			value, err = t.model.Slice(TextRange{Start: start, End: end})
		}
		if err == nil {
			return value
		}
		end--
	}
	return ""
}

func (t *textEditor) notifyIMText() {
	t.im.Update(InputMethodTextChanged | InputMethodSelectionChanged)
}
func (t *textEditor) notifyIMSelection() { t.im.Update(InputMethodSelectionChanged) }
func (t *textEditor) notifyIMConfig()    { t.im.Update(InputMethodConfigChanged) }

func (t *textEditor) documentComposition() bool {
	return t.preedit != nil && (t.compositionKind == InputMethodPreeditCompose || t.compositionKind == InputMethodPreeditMark)
}

// Keep document text on normal focus or caret changes, unless explicitly canceled.
func (t *textEditor) finishProvisional() bool {
	if !t.documentComposition() || t.readOnly || t.suspended || t.owner.base().destroyed || !IsEnabled(t.owner) {
		return false
	}
	return t.finishIM(t.imGuard())
}

func (t *textEditor) finishIM(current func() bool) bool {
	p := t.preedit
	if p == nil {
		return true
	}
	selection := t.compositionSelection
	if original, _ := t.model.Slice(p.Replacement()); original == p.Text() {
		t.cancelPreedit(false)
		t.nextCommitAtomic = false
		t.setSelection(selection, false, true)
		return current()
	}
	model, rev := t.model, t.model.Revision()
	if !t.onCommit(InputMethodCommitRequest{Text: p.Text(), Composed: true}) {
		return false
	}
	// Even after acceptance, an observer may have changed the model.
	if !current() || t.model != model || model.Revision() != rev+1 || t.preedit != nil {
		return false
	}
	if t.selection.Caret == p.Replacement().Start+len(p.Text()) && t.selection.Anchor == t.selection.Caret {
		if value, err := model.Slice(TextRange{Start: p.Replacement().Start, End: t.selection.Caret}); err == nil && value == p.Text() {
			t.setSelection(selection, false, true)
		}
	}
	return current()
}

// Surrounding deletion may have two disjoint parts. Validate both before
// changing the model and publish one undo item, preserving the marked span.
func (t *textEditor) deleteIMSurrounding(req InputMethodDeleteRequest, current func() bool) bool {
	start, lo, hi, end := req.Before.Start, req.Before.End, req.After.Start, req.After.End
	p := t.preedit
	if p != nil {
		end = p.ModelOffset(end, true)
		hi = p.ModelOffset(hi, true)
	}
	intent := t.panelEdit()
	edits := make([]TextEdit, 0, 2)
	for _, rng := range []TextRange{{Start: start, End: lo}, {Start: hi, End: end}} {
		if rng.Start == rng.End {
			continue
		}
		edit, ok := t.filterUserEdit(TextEdit{Range: rng})
		if !ok || edit.Text != "" || !current() {
			return false
		}
		edits = append(edits, edit)
	}
	if len(edits) == 0 {
		return true
	}
	old, kind := t.compositionSelection, t.compositionKind
	before := t.selection
	if p != nil {
		before = t.compositionOriginal
		t.cancelPreedit(false)
	}
	after := before
	for i := len(edits) - 1; i >= 0; i-- {
		after.Anchor = textedit.MapOffset(after.Anchor, edits[i])
		after.Caret = textedit.MapOffset(after.Caret, edits[i])
	}
	if !t.applyIMBatch(edits, before, after, current) {
		return false
	}
	intent()
	if p != nil {
		delta := lo - start
		r := p.Replacement()
		replacement := TextSelection{Anchor: r.Start - delta, Caret: r.End - delta}
		selection := TextSelection{Anchor: old.Anchor - delta, Caret: old.Caret - delta}
		return t.projectRange(kind, p.Text(), p.Caret(), replacement, selection) && current()
	}
	return true
}

func (t *textEditor) applyIMBatch(edits []TextEdit, before, after TextSelection, current func() bool) bool {
	model, rev, input := t.model, t.model.Revision(), t.inputRevision
	if err := model.ApplyBatch(edits, textedit.BatchOptions{BeforeSelection: &before, AfterSelection: &after, Source: t.editOwner}); err != nil {
		return false
	}
	if !current() || t.model != model || model.Revision() != rev+1 || t.inputRevision != input {
		return false
	}
	t.setSelection(after, false, true)
	return current()
}

// The editor uses the same request and query surface as application widgets.
func (t *textEditor) connectInputMethod() {
	t.im.ConnectCommit(func(req InputMethodCommitRequest, accepted *bool) {
		if req.Replacement.HasValue() {
			*accepted = t.replaceIM(req.Replacement.Value(), req.Text, t.imGuard())
		} else {
			*accepted = t.onCommit(req)
		}
	})
	t.im.ConnectPreedit(func(req InputMethodPreeditRequest, accepted *bool) {
		switch req.Kind {
		case InputMethodPreeditCancel:
			t.cancelPreedit(false)
			*accepted = true
		case InputMethodPreeditMark:
			*accepted = t.markIM(req.Range, t.imGuard())
		case InputMethodPreeditFinish:
			*accepted = t.finishIM(t.imGuard())
		case InputMethodPreeditUpdate, InputMethodPreeditCompose:
			*accepted = t.applyPreedit(req)
		}
	})
	t.im.ConnectSelection(func(selection TextSelection, accepted *bool) {
		*accepted = t.selectIM(selection, t.imGuard())
	})
	t.im.ConnectDelete(func(req InputMethodDeleteRequest, accepted *bool) {
		*accepted = t.deleteIM(req, t.imGuard())
	})
	t.im.ConnectSubmit(func(accepted *bool) {
		current := t.imGuard()
		if t.singleLine && t.finishIM(current) && current() {
			t.submitSignal.Emit()
			*accepted = true
		}
	})
	t.im.ConnectQueryState(func(out *optional.Optional[InputMethodState]) {
		out.SetValue(t.imState())
	})
	t.im.ConnectQueryText(func(r TextRange, out *optional.Optional[string]) {
		if r.Start >= 0 && r.End >= r.Start && r.End <= t.imState().Length && t.validIMOffset(r.Start) {
			out.SetValue(t.imText(r.Start, r.End))
		}
	})
	t.im.ConnectQueryCaret(t.queryIMCaret)
	t.im.ConnectQuerySelection(t.queryIMSelection)
	t.im.ConnectQueryPosition(func(p geometry.Point, out *optional.Optional[int]) {
		current := t.imGuard()
		pos := t.hitText(p)
		if current() {
			out.SetValue(pos.Offset)
		}
	})
}

// The host separately checks binding identity. A view may also be remounted
// or assigned a different model without changing the native focus target.
func (t *textEditor) imGuard() func() bool {
	model, epoch, focus := t.model, t.mountEpoch, t.owner.Focused()
	return func() bool {
		return !t.owner.base().destroyed && !t.suspended && t.model == model && t.mountEpoch == epoch &&
			t.owner.Focused() == focus && IsEnabled(t.owner) && !t.readOnly
	}
}

func (t *textEditor) validIMOffset(at int) bool {
	n := t.imState().Length
	return at >= 0 && at <= n && (at == n || t.imText(at, min(n, at+4)) != "")
}
func (t *textEditor) validIMRange(r TextRange) bool {
	return r.Start <= r.End && t.validIMOffset(r.Start) && t.validIMOffset(r.End)
}

func (t *textEditor) queryIMCaret(pos int, out *optional.Optional[geometry.Rectangle]) {
	if !t.validIMOffset(pos) {
		return
	}
	current := t.imGuard()
	index := t.displayLineAt(pos)
	p := t.paragraph(index)
	if !current() {
		return
	}
	caret, ok := t.documentPosition(index, p, textedit.Position{Offset: pos, Upstream: pos == t.displayCaret().Offset && t.caretUpstream})
	if ok && current() {
		out.SetValue(caret.rect(float64(t.offset.X), float64(t.offset.Y)))
	}
}
func (t *textEditor) queryIMSelection(span TextRange, out *[]geometry.Rectangle) {
	if !t.validIMRange(span) || span.Start == span.End {
		return
	}
	for i := max(t.displayLineAt(span.Start), t.heights.At(max(0, t.offset.Y-t.padding.Top))); i < t.displayLineCount(); i++ {
		if t.heights.Top64(i)+float64(t.padding.Top-t.offset.Y) >= float64(t.viewport.Height) {
			break
		}
		rng := t.displayLineRange(i)
		if rng.Start >= span.End {
			break
		}
		if p := t.paragraphs[i]; p != nil && rng.End > span.Start {
			point := t.paragraphOrigin(i, p)
			for _, rect := range t.visibleSelection(p, TextRange{Start: span.Start - rng.Start, End: span.End - rng.Start}, point) {
				*out = append(*out, rect.Translate(point))
			}
		}
	}
}

func (t *textEditor) selectIM(selection TextSelection, current func() bool) bool {
	if !t.validIMRange(selection.Range()) {
		return false
	}
	if selection == t.imState().Selection {
		return true
	}
	t.requestPanelReveal()
	if p := t.preedit; p != nil {
		p.SetCaret(selection.Caret - p.Replacement().Start)
		t.compositionSelection = selection
		t.inputRevision++
		t.syncBlink(true)
		t.requestCaretReveal()
		if current() {
			t.owner.RequestPaint()
		}
	} else {
		t.setSelectionValue(selection)
	}
	return current()
}

func (t *textEditor) markIM(r TextRange, current func() bool) bool {
	// Re-marking an endpoint during handle drag would cancel the gesture.
	if t.input.touchDrag != nil && r.Start != r.End || !t.validIMRange(r) {
		return false
	}
	if !t.finishIM(current) || !current() || !t.validIMRange(r) {
		return false
	}
	if r.Start == r.End {
		return true
	}
	text := t.imText(r.Start, r.End)
	caret := max(0, min(t.selection.Caret-r.Start, len(text)))
	return t.projectRange(InputMethodPreeditMark, text, caret, TextSelection{Anchor: r.Start, Caret: r.End}, t.selection) && current()
}

func (t *textEditor) replaceIM(r TextRange, text string, current func() bool) bool {
	if !t.validIMRange(r) {
		return false
	}
	if p := t.preedit; p != nil {
		start, end := r.Start-p.Replacement().Start, r.End-p.Replacement().Start
		if start >= 0 && end <= len(p.Text()) {
			caret := start + len(text)
			update := InputMethodPreeditRequest{Kind: t.compositionKind, Text: p.Text()[:start] + text + p.Text()[end:], Selection: TextSelection{Anchor: caret, Caret: caret}}
			return t.applyPreedit(update) && current()
		}
		if !t.finishIM(current) || !t.validIMRange(r) {
			return false
		}
	}
	t.nextCommitAtomic = false
	intent := t.panelEdit()
	edit, ok := t.filterUserEdit(TextEdit{Range: r, Text: text})
	if !ok || !current() {
		return false
	}
	end := r.Start + len(edit.Text)
	applied := t.applyIMBatch([]TextEdit{edit}, t.selection, TextSelection{Anchor: end, Caret: end}, current)
	if applied {
		intent()
	}
	return applied
}

func (t *textEditor) deleteIM(req InputMethodDeleteRequest, current func() bool) bool {
	switch req.Kind {
	case InputMethodDeleteSurrounding:
		if !t.validIMRange(req.Before) || !t.validIMRange(req.After) || req.Before.End > req.After.Start {
			return false
		}
		return t.deleteIMSurrounding(req, current)
	case InputMethodDeleteBackward:
		r := t.imState().Selection.Range()
		if p := t.preedit; p != nil {
			if start := p.Replacement().Start; r.Start == r.End && r.Start > start {
				r.Start = start + textedit.ClampOffset(p.Text(), r.Start-start-1)
			}
			return t.replaceIM(r, "", current)
		}
		if r.Start == r.End {
			r.Start = t.logicalAdjacent(r.Start, false)
		}
		if r.Start == r.End {
			return true
		}
		_, ok := t.applyUserEdit(TextEdit{Range: r}, false, t.selection)
		return ok && current()
	}
	return false
}

func (t *textEditor) panelEdit() func() {
	if t.input.dragging || t.input.touchDrag != nil {
		return func() {}
	}
	return PrepareInputPanelReveal(t.owner)
}
func (t *textEditor) requestPanelReveal() { reveal := t.panelEdit(); reveal() }

// InputPanelAnchor only uses existing paragraph geometry.
func (t *textEditor) InputPanelAnchor() (geometry.Rectangle, bool) {
	if t.input.touchDrag != nil {
		return geometry.Rectangle{}, false
	}
	index := t.displayLineAt(t.displayCaret().Offset)
	return t.viewportCaret(index, t.paragraphs[index])
}

// InputPanelRevealRect prioritizes the insertion line when a field or
// handle cannot fit inside the available viewport.
func (t *textEditor) InputPanelRevealRect(viewport geometry.Size) (geometry.Rectangle, bool) {
	if t.input.touchDrag != nil {
		return geometry.Rectangle{}, false
	}
	size := t.owner.Rect().Size
	if t.singleLine && size.Height <= viewport.Height && size.Width <= viewport.Width {
		return geometry.Rectangle{Size: size}, true
	}
	current := t.imGuard()
	index := t.displayLineAt(t.displayCaret().Offset)
	p := t.paragraph(index)
	if !current() {
		return geometry.Rectangle{}, false
	}
	rect, ok := t.viewportCaret(index, p)
	if ok && t.touch != nil {
		drop := handleDrop * anchorPopoverScale(t.owner) / float32(widgetCoordinates(t.owner).factor())
		if rect.Height+drop <= viewport.Height {
			rect.Height += drop
		}
	}
	return rect, ok
}
