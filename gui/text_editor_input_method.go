package gui

import "github.com/golang-gui/goui/core/geometry"

// The host separately checks binding identity. A view may also be remounted
// or assigned a different model without changing the native focus target.
func (t *textEditor) imGuard() func() bool {
	model, epoch, focus := t.model, t.mountEpoch, t.owner.Focused()
	return func() bool {
		return !t.owner.base().destroyed && !t.suspended && t.model == model && t.mountEpoch == epoch &&
			t.owner.Focused() == focus && IsEnabled(t.owner) && !t.readOnly
	}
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
