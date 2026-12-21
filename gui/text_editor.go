package gui

import (
	"errors"
	"log"
	"runtime"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/goexlib/mathx"
	"github.com/golang-gui/goui/core/colors"
	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/optional"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/gui/textedit"
	"github.com/golang-gui/goui/internal/resource"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/mlang"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/typography"
	"github.com/golang-gui/goui/style"
	"github.com/rivo/uniseg"
)

type textParagraph struct {
	index          int
	textBytes      int
	previous, next *textParagraph
	layout         typography.TextLayout
	paged          *ParagraphLayout
	measured       bool
	geometry       textedit.Geometry
	geometryValid  bool
	fragment       textedit.Fragment
	obscured       *textedit.ObscuredText
	measuredSize   geometry.Size
	width          float32
	height         float32
	textOffset     float32
	baseline       float32
	lines          []typography.TextLine
	clusters       []typography.TextCluster
}

// editGeometry is independent of size measurement: displaying a paragraph
// does not require its cluster hit tests and visual caret/selection index.
// Editing and viewport anchoring retain the same exact geometry, built once
// on demand for each measured layout.
func (p *textParagraph) editGeometry(emptyHeight float32) *textedit.Geometry {
	if p.paged != nil {
		return &p.paged.Geometry().Geometry
	}
	if !p.geometryValid {
		var lines []typography.TextLine
		var clusters []typography.TextCluster
		length := 0
		if p.layout != nil {
			lines, clusters = p.lines, p.clusters
			length = len(p.layout.Text())
			if p.obscured != nil {
				length = p.obscured.SourceLength()
			}
		}
		if p.fragment.LineCount() == 0 && len(lines) > 0 {
			// Copy ordinary values on first geometry demand. Plain display must
			// not pay for a full snapshot that it never queries.
			// Nonpartitioning metrics retain general Geometry semantics below.
			p.fragment, _ = textedit.NewFragment(textedit.Range{End: length}, p.measuredSize, lines, clusters)
		}
		if p.fragment.LineCount() > 0 {
			p.geometry = p.fragment.Geometry(emptyHeight)
		} else {
			p.geometry = textedit.NewGeometry(lines, clusters, length, emptyHeight)
		}
		p.geometryValid = true
	}
	return &p.geometry
}

func (p *textParagraph) geometryAt(emptyHeight float32, offset int) *textedit.Geometry {
	if p.paged != nil {
		if g := p.paged.GeometryAt(offset); g != nil {
			return &g.Geometry
		}
	}
	return p.editGeometry(emptyHeight)
}

// Retain recently used native layouts per editor, not per document or backend.
// The byte budget counts source text, not native memory (which is opaque).
// Both limits apply to retained resources; the active layout range is pinned
// even if a large viewport or a single long paragraph exceeds either budget.
const (
	textParagraphCacheLimit = 512
	textParagraphCacheBytes = 1 << 20
	textReplacedCacheLimit  = 4
)

type textParagraphCache struct {
	paragraphs     map[int]*textParagraph
	oldest, newest *textParagraph
	textBytes      int
}

func (c *textParagraphCache) touch(p *textParagraph) {
	if c.newest == p {
		return
	}
	c.unlink(p)
	p.previous = c.newest
	if c.newest != nil {
		c.newest.next = p
	} else {
		c.oldest = p
	}
	c.newest = p
}

func (c *textParagraphCache) unlink(p *textParagraph) {
	if p.previous != nil {
		p.previous.next = p.next
	} else if c.oldest == p {
		c.oldest = p.next
	}
	if p.next != nil {
		p.next.previous = p.previous
	} else if c.newest == p {
		c.newest = p.previous
	}
	p.previous, p.next = nil, nil
}

func (c *textParagraphCache) add(index, textBytes int, p *textParagraph) {
	if c.paragraphs == nil {
		c.paragraphs = make(map[int]*textParagraph)
	}
	p.index, p.textBytes = index, textBytes
	c.paragraphs[index] = p
	c.textBytes += textBytes
	c.touch(p)
}

func (c *textParagraphCache) remove(p *textParagraph) {
	c.unlink(p)
	delete(c.paragraphs, p.index)
	c.textBytes -= p.textBytes
	if p.layout != nil {
		p.layout.Destroy()
	}
	if p.paged != nil {
		p.paged.Destroy()
	}
}

func (c *textParagraphCache) clear() {
	old := c.oldest
	*c = textParagraphCache{}
	for old != nil {
		next := old.next
		old.previous, old.next = nil, nil
		if old.layout != nil {
			old.layout.Destroy()
		}
		if old.paged != nil {
			old.paged.Destroy()
		}
		old = next
	}
}

func (c *textParagraphCache) trim(start, end int) {
	for p := c.oldest; p != nil && (len(c.paragraphs) > textParagraphCacheLimit || c.textBytes > textParagraphCacheBytes); {
		next := p.next
		if p.index < start || p.index >= end {
			c.remove(p)
		}
		p = next
	}
}

// An edit invalidates only replaced paragraphs. Keep both native resources
// and recency order for unaffected paragraphs, remapping their logical index.
func (c *textParagraphCache) splice(start, removed, inserted int) {
	var released []*textParagraph
	for p := c.oldest; p != nil; {
		next := p.next
		if p.index >= start && p.index < start+removed {
			c.unlink(p)
			delete(c.paragraphs, p.index)
			c.textBytes -= p.textBytes
			released = append(released, p)
		}
		p = next
	}
	next := make(map[int]*textParagraph, len(c.paragraphs))
	for index, p := range c.paragraphs {
		if index >= start+removed {
			index += inserted - removed
		}
		p.index = index
		next[index] = p
	}
	c.paragraphs = next
	for _, p := range released {
		if p.layout != nil {
			p.layout.Destroy()
		}
		if p.paged != nil {
			p.paged.Destroy()
		}
	}
}

// textEditor is private state and operations, not a Widget. Its owner is the
// sole tree node and input target. Each control has independent resources.
type textEditor struct {
	scrollCorrection bool
	textParagraphCache
	replacedParagraphs []*textParagraph
	replacedBytes      int
	shortMeasure       textViewMeasureCache

	owner             Widget
	singleLine        bool
	model             *TextModel
	modelHandle       signal.Handle
	seenRevision      uint64
	suspended         bool
	selection         TextSelection
	caretUpstream     bool
	readOnly          bool
	inputFilter       InputFilter
	obscured          bool
	obscureChar       rune
	obscureDelay      time.Duration
	obscureHint       *textObscureHint
	acceptsTab        bool
	wrap              WrapMode
	padding           geometry.Insets
	viewport          geometry.Size
	offset            geometry.Point
	format            typography.TextFormat
	formatValid       bool
	lineHeight        float32
	baseline          float32
	hasBaseline       bool
	layoutWidth       float32
	observedWidth     float32
	longWidths        map[int]float32
	longWidth         float32
	heightEstimated   bool
	heights           textedit.HeightIndex
	changeSignal      signal.Signal1[TextChange]
	submitSignal      signal.Signal0
	selectSignal      signal.Signal1[TextSelection]
	revealSignal      signal.Signal2[uint64, geometry.Rectangle]
	revealRevision    uint64
	revealCaret       bool
	revealingCaret    bool
	im                InputMethodContext
	input             *textEditController
	contextMenu       *textEditMenu
	touch             *touchTextSelection
	desiredX          float32
	hasDesiredX       bool
	mountEpoch        uint64
	editOwner         *textedit.EditSource
	preedit           *textedit.Projection
	placeholder       string
	placeholderLayout *textPlaceholderLayout
	nextCommitAtomic  bool
	inputRevision     uint64
	pasteRevision     uint64
	blinkTimer        *Timer
	blinkDeadline     time.Time
	blinkNow          func() time.Time
	scrollTimer       *Timer
	scrollFrame       signal.Handle
	resizeTimer       *Timer
	resizeWidth       float32
	resizeReady       bool
	windowFocusHandle signal.Handle
	caretVisible      bool
	anchor            textViewportAnchor
	anchorPending     bool
	longFrame         signal.Handle
	longPending       bool
	longBudget        int

	// Independent of the committed selection during native composition.
	compositionSelection TextSelection
	compositionOriginal  TextSelection
	compositionKind      InputMethodPreeditKind
}

// Only scalar natural-size results are retained here. Allocated paragraphs,
// their native layouts and editing geometry remain owned by visible layout.
type textViewMeasureCache struct {
	text                           string
	width, limit, height, baseline float32
}

func newTextEditor(owner Widget, singleLine bool, padding geometry.Insets) *textEditor {
	t := &textEditor{owner: owner, singleLine: singleLine, wrap: WrapWordChar, padding: padding, lineHeight: 20, editOwner: &textedit.EditSource{}, caretVisible: true, blinkNow: time.Now, longBudget: 1}
	if singleLine {
		t.wrap = WrapNone
	}
	t.owner.SetFocusable(true)
	t.owner.SetCursor(CursorText)
	t.setModel(NewTextModel(""))
	t.im = NewInputMethodContext()
	t.connectInputMethod()
	t.input = &textEditController{EventControllerBase: NewEventControllerBase(PhaseTarget), view: t, now: time.Now}
	t.owner.AddEventController(t.input)
	menu := NewContextMenuEventController()
	menu.ConnectRequest(func(ctx EventContext, inputInfo ContextMenuInfo) {
		ctx.StopPropagation()
		if inputInfo.HasPosition {
			t.showContextMenu(&inputInfo.Position)
		} else {
			t.showContextMenu(nil)
		}
	})
	t.owner.AddEventController(menu)
	t.owner.ConnectMount(func() {
		t.mountEpoch++
		t.suspended = false
		t.connectModel()
		t.connectInteractionTimers()
		t.connectContextMenuLanguage()
	})
	t.owner.ConnectUnmount(func() {
		t.stopObscureHint()
		t.obscureHint = nil
		if t.longFrame != nil {
			t.longFrame.Disconnect()
			t.longFrame = nil
		}
		t.longPending = false
		t.longBudget = 1
		t.mountEpoch++
		t.suspended = true
		if t.contextMenu != nil && t.contextMenu.language != nil {
			t.contextMenu.language.Disconnect()
			t.contextMenu.language = nil
		}
		t.hideContextMenu()
		t.cancelPreedit(true)
		t.input.Reset()
		t.disconnectModel()
		t.releaseParagraphs()
		t.releasePlaceholder()
		t.disconnectInteractionTimers()
	})
	t.owner.ConnectFocused(func(focused bool) {
		t.model.BreakUndoGroup()
		if !focused {
			// Losing logical focus revokes a pending paste. Window activation
			// changes (including a system permission sheet) keep this target.
			t.pasteRevision++
			// A filter may synchronously return focus to this same widget.
			// The old pending edit still belongs to the previous focus grant.
			t.inputRevision++
			t.finishProvisional()
			if t.owner.base().destroyed || t.suspended || t.owner.Focused() {
				return
			}
			t.hideContextMenu()
			t.cancelPreedit(false)
			t.input.Reset()
		}
		t.syncBlink(true)
	})
	return t
}

// SetModel replaces the document, resets selection and scrolling, and leaves
// the previous model and its history intact. nil creates an empty model.
func (t *textEditor) setModel(model *TextModel) {
	if t.model == model && model != nil {
		return
	}
	if model == nil {
		model = NewTextModel("")
	}
	previous, epoch := t.model, t.mountEpoch
	t.hideContextMenu()
	if !t.cancelPreedit(true) || t.owner.base().destroyed || t.model != previous || t.mountEpoch != epoch {
		return
	}
	if t.input != nil {
		t.input.Reset()
		if t.owner.base().destroyed || t.model != previous || t.mountEpoch != epoch {
			return
		}
	}
	oldSelection := t.selection
	if t.model != nil {
		t.model.BreakUndoGroup()
	}
	t.disconnectModel()
	t.model = model
	if t.im != nil {
		defer t.notifyIMText()
	}
	t.selection = TextSelection{}
	t.caretUpstream = false
	t.nextCommitAtomic = false
	t.hasDesiredX = false
	t.revealCaret = true
	t.offset = geometry.Point{}
	t.anchor, t.anchorPending = textViewportAnchor{}, false
	t.seenRevision = model.Revision()
	t.resetParagraphs()
	t.connectModel()
	t.owner.RequestLayout()
	t.owner.base().requestSemanticUpdate()
	if oldSelection != t.selection {
		t.selectSignal.Emit(t.selection)
	}
}

func (t *textEditor) connectModel() {
	if t.owner.base().destroyed || t.suspended || t.modelHandle != nil {
		return
	}
	if t.seenRevision != t.model.Revision() {
		t.anchor, t.anchorPending = textViewportAnchor{}, false
		t.selection.Anchor = t.clampPosition(t.selection.Anchor)
		t.selection.Caret = t.clampPosition(t.selection.Caret)
		t.resetParagraphs()
		t.seenRevision = t.model.Revision()
	}
	model := t.model
	t.modelHandle = model.ConnectChange(func(change TextChange) {
		if !t.owner.base().destroyed && !t.suspended && t.model == model {
			t.modelChanged(change)
		}
	})
}

func (t *textEditor) disconnectModel() {
	if t.modelHandle != nil {
		t.modelHandle.Disconnect()
		t.modelHandle = nil
	}
}

// SetSelection clamps endpoints to the document and to whole Cluster boundaries
// when typography is available. It does not change shared model content.
func (t *textEditor) setSelectionValue(selection TextSelection) {
	if t.preedit != nil && selection == t.selection {
		return
	}
	if selection != t.selection {
		t.endTouchSelection()
	}
	if !t.cancelPreedit(true) || t.owner.base().destroyed {
		return
	}
	t.hasDesiredX = false
	selection.Anchor = t.snapPosition(selection.Anchor)
	selection.Caret = t.snapPosition(selection.Caret)
	t.setSelection(selection, false, true)
}

func (t *textEditor) setSelection(selection TextSelection, upstream, reveal bool) {
	changed := t.selection != selection
	if changed || t.caretUpstream != upstream {
		t.inputRevision++
		t.model.BreakUndoGroup()
		t.selection, t.caretUpstream = selection, upstream
		t.owner.RequestPaint()
		t.owner.base().requestSemanticUpdate()
		t.syncBlink(true)
	}
	if reveal {
		model, epoch, revision, input := t.model, t.mountEpoch, t.model.Revision(), t.inputRevision
		t.requestCaretReveal()
		// A scroll request can synchronously invoke application code. Do not
		// notify the old selection after a replacement, unmount or nested edit.
		if t.owner.base().destroyed || t.model != model ||
			t.mountEpoch != epoch || model.Revision() != revision || t.inputRevision != input {
			return
		}
	}
	if changed {
		t.notifyIMSelection()
		t.updateContextMenu()
		t.selectSignal.Emit(selection)
	}
}

func (t *textEditor) setReadOnly(value bool) {
	if t.readOnly == value {
		return
	}
	t.endTouchSelection()
	t.readOnly = value
	t.inputRevision++
	model, epoch := t.model, t.mountEpoch
	if value {
		t.hideObscureHint()
	}
	if t.owner.base().destroyed || t.model != model || t.mountEpoch != epoch || t.readOnly != value {
		return
	}
	t.cancelPreedit(true)
	if t.owner.base().destroyed || t.model != model || t.mountEpoch != epoch {
		return
	}
	RefreshInputMethod(t.owner)
	if t.owner.base().destroyed || t.model != model || t.mountEpoch != epoch {
		return
	}
	t.model.BreakUndoGroup()
	t.owner.RequestPaint()
	t.owner.base().requestSemanticUpdate()
	t.updateContextMenu()
}
func (t *textEditor) setAcceptsTab(value bool) { t.acceptsTab = value }
func (t *textEditor) setWrapMode(value WrapMode) {
	if value != WrapNone && value != WrapChar && value != WrapWordChar {
		return
	}
	if t.wrap == value {
		return
	}
	t.wrap = value
	t.retainViewportAnchor()
	t.formatValid = false
	t.resetParagraphs()
	t.owner.RequestLayout()
}
func (t *textEditor) setPadding(value geometry.Insets) {
	value = normalizeInsets(value)
	if t.padding == value {
		return
	}
	t.padding = value
	t.owner.RequestLayout()
}

func (t *textEditor) horizontalPadding() float32 { return t.padding.Horizontal() }
func (t *textEditor) verticalPadding() float32   { return t.padding.Vertical() }
func (t *textEditor) connectChange(fn func(TextChange)) signal.Handle {
	return t.changeSignal.Connect(fn)
}
func (t *textEditor) connectSelection(fn func(TextSelection)) signal.Handle {
	return t.selectSignal.Connect(fn)
}
func (t *textEditor) connectScrollIntoView(fn func(geometry.Rectangle)) signal.Handle {
	return t.revealSignal.Connect(func(revision uint64, rect geometry.Rectangle) {
		if revision == t.revealRevision && !t.owner.base().destroyed {
			fn(rect)
		}
	})
}

func (t *textEditor) modelChanged(change TextChange) {
	t.endTouchSelection()
	model, epoch, revision := t.model, t.mountEpoch, t.model.Revision()
	current := func() bool {
		return !t.owner.base().destroyed && t.model == model && t.mountEpoch == epoch && t.model.Revision() == revision
	}
	// Restore the old paragraph index before applying the model change. A
	// shared model edit invalidates the replacement range of a composition.
	hadPreedit := t.preedit != nil
	t.cancelPreedit(false)
	if !current() {
		return
	}
	t.hasDesiredX = false
	oldSelection := t.selection
	if change.Reset {
		t.anchor, t.anchorPending = textViewportAnchor{}, false
		t.selection = TextSelection{}
		t.nextCommitAtomic = false
		t.revealCaret = true
		if t.singleLine {
			t.selection = TextSelection{Anchor: t.model.Len(), Caret: t.model.Len()}
			t.revealCaret = true
		}
		t.offset = geometry.Point{}
		t.resetParagraphs()
	} else {
		for _, edit := range change.Edits {
			if t.anchor.valid {
				t.anchor.offset = textedit.MapOffset(t.anchor.offset, edit)
				t.anchorPending = !t.revealCaret
			}
			t.selection.Anchor = textedit.MapOffset(t.selection.Anchor, edit)
			t.selection.Caret = textedit.MapOffset(t.selection.Caret, edit)
		}
		if change.Revision != t.model.Revision() || t.seenRevision+1 != change.Revision || len(change.Edits) != 1 {
			t.resetParagraphs()
		} else {
			edit := change.Edits[0]
			start := t.model.LineAt(edit.Range.Start)
			added := strings.Count(edit.Text, "\n")
			removed := t.heights.Count() + added - t.model.LineCount()
			if removed < 0 || start+removed >= t.heights.Count() {
				t.resetParagraphs()
			} else if p := t.paragraphs[start]; p != nil && p.paged != nil && removed == 0 && added == 0 {
				rng := t.displayLineRange(start)
				local := edit
				local.Range.Start -= rng.Start
				local.Range.End -= rng.Start
				if rng.End-rng.Start <= 64*1024 {
					t.spliceParagraphs(start, 1, 1)
				} else {
					p.paged.Change(rng.End-rng.Start, []textedit.Edit{local})
					p.measured = false
					t.heightEstimated = true
					t.queueLongLayout()
				}
			} else {
				t.spliceParagraphs(start, removed+1, added+1)
			}
		}
	}
	if !current() {
		return
	}
	t.seenRevision = change.Revision
	defer t.notifyIMText()
	if change.Revision == t.model.Revision() {
		t.selection.Anchor = t.clampPosition(t.selection.Anchor)
		t.selection.Caret = t.clampPosition(t.selection.Caret)
	}
	t.caretUpstream = false
	t.syncBlink(true)
	t.owner.RequestLayout()
	t.owner.base().requestSemanticUpdate()
	if hadPreedit {
		t.im.Reset()
	}
	if t.owner.base().destroyed || t.model != model || t.mountEpoch != epoch {
		return
	}
	t.updateContextMenu()
	if oldSelection != t.selection {
		t.selectSignal.Emit(t.selection)
	}
	if !t.owner.base().destroyed && !t.suspended && t.model == model && t.mountEpoch == epoch {
		t.changeSignal.Emit(change)
	}
}

func (t *textEditor) clampPosition(offset int) int {
	offset = min(max(0, offset), t.model.Len())
	for offset > 0 && !t.model.IsRuneBoundary(offset) {
		offset--
	}
	return offset
}

func (t *textEditor) snapPosition(offset int) int {
	offset = t.clampPosition(offset)
	t.ensureFormat()
	i := t.model.LineAt(offset)
	rng, _ := t.model.LineRange(i)
	if p := t.paragraph(i); p != nil {
		if p.paged != nil {
			if g := p.paged.GeometryAt(offset - rng.Start); g != nil {
				return rng.Start + g.Snap(offset-rng.Start, false)
			}
			t.queueLongLayout()
			return offset
		}
		return rng.Start + p.editGeometry(t.lineHeight).Snap(offset-rng.Start, false)
	}
	return offset
}

// A font change or an edit in another view can change shaping boundaries.
// Correct endpoints before the next input command, without forcing distant
// caret paragraphs to be shaped during a viewport-only style/layout pass.
func (t *textEditor) normalizeEditingSelection() bool {
	model, epoch, revision := t.model, t.mountEpoch, t.model.Revision()
	enabledRevision := t.owner.base().enabledRevision
	s := TextSelection{Anchor: t.snapPosition(t.selection.Anchor), Caret: t.snapPosition(t.selection.Caret)}
	if s != t.selection {
		t.setSelection(s, false, false)
	}
	return !t.owner.base().destroyed && !t.suspended && IsEnabled(t.owner) &&
		t.owner.base().enabledRevision == enabledRevision && t.model == model && t.mountEpoch == epoch && model.Revision() == revision
}

func (t *textEditor) resolvedStyle(part string) style.Style {
	name := t.owner.StyleName()
	if name == "" {
		name = styleNameTextView
		if t.singleLine {
			name = styleNameTextInput
		}
	}
	return ResolveWidgetStyle(t.owner, name, part, t.owner.State()&^style.FocusVisible)
}

func (t *textEditor) styleChanged() { t.ensureFormat() }

func (t *textEditor) ensureFormat() {
	format := textFormatFromStyle(t.resolvedStyle(style.PartDefault), t.wrap, TextAlignBegin)
	if !t.formatValid || t.format.Font != format.Font || t.format.WrapMode != format.WrapMode {
		t.retainViewportAnchor()
		t.format = format
		t.formatValid = true
		t.releasePlaceholder()
		t.lineHeight = max(1, textLineHeight(format.Font.Size))
		t.baseline, t.hasBaseline = 0, false
		if App != nil && App.Typography() != nil {
			if sample, err := App.Typography().NewTextLayout(textInputHeightSample, format, textInputMeasureExtent, textInputMeasureExtent); err == nil {
				_, height := sample.MeasureSize()
				t.lineHeight = max(t.lineHeight, height)
				if height > 0 {
					t.lineHeight = height
				}
				lines, _ := sample.MeasureMetrics()
				if len(lines) > 0 && height > 0 {
					t.baseline, t.hasBaseline = lines[0].Baseline, true
				}
				sample.Destroy()
			}
		}
		t.resetParagraphs()
	} else if !colors.Equal(t.format.TextColor, format.TextColor) {
		model, epoch, revision := t.model, t.mountEpoch, t.model.Revision()
		current := func() bool {
			return !t.owner.base().destroyed && t.model == model && t.mountEpoch == epoch && t.model.Revision() == revision && t.format.Font == format.Font && t.format.WrapMode == format.WrapMode && colors.Equal(t.format.TextColor, format.TextColor)
		}
		t.format = format
		t.releaseReplacedParagraphs()
		if !current() {
			return
		}
		color := format.TextColor
		if color == nil {
			color = typography.DefaultTextColor()
		}
		for _, p := range t.paragraphs {
			if p.paged != nil {
				p.paged.SetColor(color)
				continue
			}
			if p.layout != nil && len(p.layout.Text()) > 0 {
				p.layout.SetTextColor(0, len(p.layout.Text()), color)
				if !current() {
					return
				}
			}
		}
	}
}

func (t *textEditor) releaseParagraphs() {
	t.cancelResize()
	t.shortMeasure = textViewMeasureCache{}
	old := t.textParagraphCache
	t.textParagraphCache = textParagraphCache{}
	t.longWidths, t.longWidth = nil, 0
	t.releaseReplacedParagraphs()
	old.clear()
}

func (t *textEditor) releaseReplacedParagraphs() {
	old := t.replacedParagraphs
	t.replacedParagraphs, t.replacedBytes = nil, 0
	for _, p := range old {
		p.layout.Destroy()
	}
}

func (t *textEditor) resetParagraphs() {
	t.releaseParagraphs()
	t.heights.Reset(t.displayLineCount(), t.lineHeight)
	t.observedWidth = 0
	t.heightEstimated = false
}

func (t *textEditor) spliceParagraphs(start, removed, inserted int) {
	t.cancelResize()
	model, epoch, revision := t.model, t.mountEpoch, t.model.Revision()
	// A local edit invalidates text geometry, not the best height estimate.
	// Collapsing a long wrapped paragraph to one line would temporarily hide
	// the scrollbar and measure the replacement at two different widths.
	estimate := t.lineHeight
	if removed == 1 && inserted == 1 {
		estimate = t.heights.Top(start+1) - t.heights.Top(start)
		if p := t.paragraphs[start]; !t.singleLine && p != nil && p.measured && p.layout != nil && p.textBytes > 4096 && p.textBytes <= textParagraphCacheBytes {
			// Retain a few expensive complete inputs for backspace/history.
			// Detach ownership before any native destruction can call back.
			t.retainParagraph(p)
		}
	}
	t.textParagraphCache.splice(start, removed, inserted)
	if t.owner.base().destroyed || t.model != model || t.mountEpoch != epoch || t.model.Revision() != revision {
		return
	}
	t.heights.Splice(start, removed, inserted, estimate)
	if len(t.longWidths) > 0 {
		widths := make(map[int]float32, len(t.longWidths))
		t.longWidth = 0
		for index, width := range t.longWidths {
			if index >= start && index < start+removed {
				continue
			}
			if index >= start+removed {
				index += inserted - removed
			}
			widths[index] = width
			t.longWidth = max(t.longWidth, width)
		}
		t.longWidths = widths
	}
	t.trimReplacedParagraphs()
}

// Recently used complete inputs also include expensive layouts at other
// widths. Retain native resources with their exact metrics: changing the
// native box back would otherwise discard its internal line-breaking result.
func (t *textEditor) retainParagraph(p *textParagraph) {
	t.textParagraphCache.unlink(p)
	delete(t.paragraphs, p.index)
	t.textParagraphCache.textBytes -= p.textBytes
	t.replacedParagraphs = append(t.replacedParagraphs, p)
	t.replacedBytes += p.textBytes
}

func (t *textEditor) trimReplacedParagraphs() {
	model, epoch, revision := t.model, t.mountEpoch, t.model.Revision()
	for len(t.replacedParagraphs) > textReplacedCacheLimit || t.replacedBytes > textParagraphCacheBytes {
		p := t.replacedParagraphs[0]
		t.replacedParagraphs[0] = nil
		t.replacedParagraphs = t.replacedParagraphs[1:]
		t.replacedBytes -= p.textBytes
		p.layout.Destroy()
		if t.owner.base().destroyed || t.model != model || t.mountEpoch != epoch || t.model.Revision() != revision {
			return
		}
	}
}

func (t *textEditor) displayLayoutWidth(natural float32) float32 {
	if t.wrap == WrapNone {
		return max(1, t.layoutWidth, natural)
	}
	if t.layoutWidth <= 0 {
		return textInputMeasureExtent
	}
	return t.layoutWidth
}

// Fit unwrapped text before reading positions. A leading RTL line starts
// at the right edge of its layout and overflows to the left if too narrow.
func fitUnwrappedLayout(l typography.TextLayout, available, natural float32) {
	width, height := l.Size()
	if target := max(1, available, natural); target != width {
		l.SetSize(target, height)
	}
}

func (t *textEditor) paragraph(index int) *textParagraph {
	p := t.paragraphs[index]
	if p != nil {
		t.textParagraphCache.touch(p)
	}
	if p != nil && p.measured {
		if p.paged != nil {
			return t.prepareLongParagraph(index, p)
		}
		return p
	}
	if index < 0 || index >= t.displayLineCount() || App == nil || App.Typography() == nil {
		return nil
	}
	width := t.displayLayoutWidth(0)
	if p == nil {
		rng := t.displayLineRange(index)
		if !t.singleLine && rng.End-rng.Start > 64*1024 {
			p = &textParagraph{index: index}
			p.paged = NewParagraphLayout(App.Typography(), t.format, width, rng.End-rng.Start, func(local textedit.Range) (string, error) {
				r := t.displayLineRange(p.index)
				local.Start += r.Start
				local.End += r.Start
				if t.preedit != nil {
					return t.preedit.Slice(t.model, local)
				}
				return t.model.Slice(local)
			})
			t.textParagraphCache.add(index, 0, p)
			return t.prepareLongParagraph(index, p)
		}
		text := t.displayParagraph(index)
		for i := len(t.replacedParagraphs) - 1; i >= 0; i-- {
			previous := t.replacedParagraphs[i]
			previousWidth, _ := previous.layout.Size()
			if previousWidth != t.displayLayoutWidth(previous.width) || previous.layout.Text() != text {
				continue
			}
			copy(t.replacedParagraphs[i:], t.replacedParagraphs[i+1:])
			last := len(t.replacedParagraphs) - 1
			t.replacedParagraphs[last] = nil
			t.replacedParagraphs = t.replacedParagraphs[:last]
			t.replacedBytes -= previous.textBytes
			t.textParagraphCache.add(index, len(text), previous)
			t.heights.Set(index, previous.height)
			t.observedWidth = max(t.observedWidth, previous.width)
			return previous
		}
		p = &textParagraph{}
		if t.obscured {
			reveal := TextRange{}
			if hint := t.obscureHint; hint != nil && hint.revision == t.model.Revision() && t.preedit == nil {
				reveal = hint.span
			}
			p.obscured = textedit.NewRevealedText(text, t.obscureChar, reveal)
			text = p.obscured.Text()
		}
		if text != "" || !t.singleLine {
			var err error
			p.layout, err = App.Typography().NewTextLayout(text, t.format, width, textInputMeasureExtent)
			if err != nil {
				return nil
			}
		}
		t.textParagraphCache.add(index, len(text), p)
	} else if p.paged != nil {
		return t.prepareLongParagraph(index, p)
	} else if p.layout != nil {
		p.layout.SetSize(t.displayLayoutWidth(p.width), textInputMeasureExtent)
	}
	var w, h float32
	if p.layout != nil {
		w, h = p.layout.MeasureSize()
		if t.wrap == WrapNone {
			fitUnwrappedLayout(p.layout, width, w)
		}
		p.lines, p.clusters = p.layout.MeasureMetrics()
		if p.obscured != nil {
			p.lines, p.clusters = p.obscured.Metrics(p.lines, p.clusters)
		}
	}
	p.measuredSize = geometry.Size{Width: w, Height: h}
	p.fragment = textedit.Fragment{}
	p.geometry, p.geometryValid = textedit.Geometry{}, false
	p.textOffset, p.baseline = 0, t.baseline
	if len(p.lines) > 0 {
		p.textOffset = max(0, t.baseline-p.lines[0].Baseline)
		p.baseline = p.textOffset + p.lines[0].Baseline
	}
	p.width, p.height = w, max(t.lineHeight, h+p.textOffset)
	p.measured = true
	t.heights.Set(index, p.height)
	t.observedWidth = max(t.observedWidth, w)
	return p
}

func (t *textEditor) queueLongLayout() {
	t.longPending = true
	if root := t.owner.Root(); root != nil {
		if t.longFrame == nil {
			t.longFrame = root.ConnectFrame(func(time.Time) {
				t.longBudget = 1
				if t.longPending {
					t.longPending = false
					t.owner.RequestLayout()
				}
			})
		}
		_ = root.RequestPaint()
	}
}

func (t *textEditor) prepareLongParagraph(index int, p *textParagraph) *textParagraph {
	model, revision, epoch := t.model, t.model.Revision(), t.mountEpoch
	p.paged.SetWidth(t.layoutWidth)
	if t.revealCaret && t.displayLineAt(t.displayCaret().Offset) == index {
		r := t.displayLineRange(index)
		if p.paged.GeometryAt(t.displayCaret().Offset-r.Start) == nil {
			t.queueLongLayout()
		}
	} else if t.anchorPending && t.anchor.valid && t.model.LineAt(t.anchor.offset) == index {
		r := t.displayLineRange(index)
		if p.paged.GeometryAt(t.anchor.offset-r.Start) == nil {
			t.queueLongLayout()
		}
	}
	viewport := geometry.Rect(t.offset.X, max(0, t.offset.Y-t.padding.Top-t.heights.Top(index)), t.viewport.Width, max(t.lineHeight, t.viewport.Height))
	ready := p.paged.Prepare(viewport, t.longBudget > 0 || t.owner.Root() == nil)
	if t.longBudget > 0 {
		t.longBudget--
	}
	if t.owner.base().destroyed || t.model != model || t.model.Revision() != revision || t.mountEpoch != epoch || t.paragraphs[index] != p || p.paged.Err() != nil {
		return nil
	}
	size := p.paged.Size()
	p.width, p.height = size.Width, size.Height
	p.measured = ready
	p.baseline = t.baseline
	t.heights.Set(index, p.height)
	t.setLongWidth(index, p.width)
	if !ready {
		t.queueLongLayout()
	}
	if p.paged.VisibleRange().End == 0 {
		return nil
	}
	return p
}

// Long-paragraph extents include replaceable estimates. Keep scalar widths
// beyond native-cache eviction, but allow a measured correction to shrink the
// current maximum. Ordinary paragraph measurements retain their existing cache.
func (t *textEditor) setLongWidth(index int, width float32) {
	if t.longWidths == nil {
		t.longWidths = make(map[int]float32)
	}
	previous := t.longWidths[index]
	t.longWidths[index] = width
	if previous == t.longWidth && width < previous {
		t.longWidth = 0
		for _, value := range t.longWidths {
			t.longWidth = max(t.longWidth, value)
		}
	} else {
		t.longWidth = max(t.longWidth, width)
	}
}

func (t *textEditor) contentSize() geometry.Size {
	width := max(t.viewport.Width, max(t.observedWidth, t.longWidth)+t.horizontalPadding()+1)
	if t.resizeWidth != 0 {
		// A temporarily retained wider layout must not introduce a horizontal
		// scrollbar merely because its replacement width is still pending.
		width = t.viewport.Width
	}
	return geometry.Size{Width: width, Height: t.heights.Total() + t.verticalPadding()}
}

func (t *textEditor) measure(c layout.Constraint) layout.Measurement {
	if !t.owner.Visible() {
		return layout.Measurement{}
	}
	t.ensureFormat()
	b := t.owner.base()
	width := b.constrain(c, geometry.Size{Width: 320}).Width
	length := t.model.Len()
	if t.preedit != nil {
		r := t.preedit.Replacement()
		length += len(t.preedit.Text()) - (r.End - r.Start)
	}
	if t.displayLineCount() > 64 || length > 4096 {
		t.estimateWrappedHeight(max(1, width-t.horizontalPadding()-1))
		// Natural sizing may be unbounded (for example a LinearBox's first
		// pass), and its cross width may include a ScrollView's scrollbar.
		// Neither query changes the allocated text width or demands exact
		// geometry for the entire document. LayoutVisible owns that work.
		baseline := t.baseline
		if p := t.paragraphs[0]; p != nil && p.measured {
			baseline = p.baseline
		}
		return layout.Measurement{Size: b.constrain(c, geometry.Size{Width: width, Height: t.heights.Total() + t.verticalPadding()}),
			Baseline: t.padding.Top + baseline, HasBaseline: t.hasBaseline}
	}
	height, baseline, valid := t.measureShortContent(max(1, width-t.horizontalPadding()-1),
		max(0, b.layoutConstraint(c).Max.Height-t.verticalPadding()), length)
	if !valid {
		return layout.Measurement{}
	}
	return layout.Measurement{Size: b.constrain(c, geometry.Size{Width: width, Height: height + t.verticalPadding()}),
		Baseline: t.padding.Top + baseline, HasBaseline: t.hasBaseline}
}

// Querying a different width must not resize the native layouts used by Paint,
// caret hit tests or ContentSize. Short documents have a bounded sizing cost;
// the single result cache is cleared with font/wrap changes and on unmount.
func (t *textEditor) measureShortContent(width, limit float32, length int) (height, baseline float32, valid bool) {
	if t.wrap == WrapNone {
		width = textInputMeasureExtent
	}
	var text string
	if t.preedit != nil {
		text, _ = t.preedit.Slice(t.model, TextRange{End: length})
	} else {
		text = t.model.Text()
	}
	if cached := t.shortMeasure; cached.height > 0 && cached.text == text && cached.width == width && cached.limit == limit {
		return cached.height, cached.baseline, true
	}
	model, revision, epoch, input := t.model, t.model.Revision(), t.mountEpoch, t.inputRevision
	format := t.format
	current := func() bool {
		return !t.owner.base().destroyed && t.model == model && model.Revision() == revision &&
			t.mountEpoch == epoch && t.inputRevision == input && t.format.Font == format.Font && t.wrap == format.WrapMode
	}
	baseline = t.baseline
	cacheable := true
	for i, paragraph := range strings.Split(text, "\n") {
		h, b := t.lineHeight, t.baseline
		if p := t.paragraphs[i]; p != nil && p.measured && (t.layoutWidth == width || t.wrap == WrapNone) {
			h, b = p.height, p.baseline
		} else if App != nil && App.Typography() != nil {
			native, err := App.Typography().NewTextLayout(paragraph, format, width, textInputMeasureExtent)
			if err == nil {
				_, measured := native.MeasureSize()
				lines, _ := native.MeasureMetrics()
				offset := float32(0)
				if len(lines) > 0 {
					offset = max(0, t.baseline-lines[0].Baseline)
					b = offset + lines[0].Baseline
				}
				h = max(h, measured+offset)
				native.Destroy()
			} else {
				cacheable = false
			}
		} else {
			cacheable = false
		}
		if !current() {
			return 0, 0, false
		}
		height += h
		if i == 0 {
			baseline = b
		}
		if height >= limit {
			break
		}
	}
	if cacheable {
		t.shortMeasure = textViewMeasureCache{text: text, width: width, limit: limit, height: height, baseline: baseline}
	}
	return height, baseline, true
}

// A bounded sample supplies only a provisional scrolling extent. It never
// supplies editing or rendering geometry. Starting a long wrapped input at one
// line high would first lay out the whole paragraph without a scrollbar, then
// repeat it at the scrollbar-reduced width. Exact paragraph metrics replace
// this estimate during visible layout, including for atypical/zero-width text.
func (t *textEditor) estimateWrappedHeight(width float32) {
	if t.heightEstimated || t.singleLine || t.wrap == WrapNone || t.preedit != nil || t.model.LineCount() != 1 ||
		t.model.Len() <= 4096 || t.heights.Total() != t.lineHeight || App == nil || App.Typography() == nil {
		return
	}
	end := min(512, t.model.Len())
	for !t.model.IsRuneBoundary(end) {
		end--
	}
	text, err := t.model.Slice(TextRange{End: end})
	if err != nil {
		return
	}
	model, epoch, revision := t.model, t.mountEpoch, t.model.Revision()
	sample, err := App.Typography().NewTextLayout(text, t.format, width, textInputMeasureExtent)
	if err != nil {
		return
	}
	w, h := sample.MeasureSize()
	sample.Destroy()
	if t.owner.base().destroyed || t.model != model || t.mountEpoch != epoch || model.Revision() != revision {
		return
	}
	ratio := float32(t.model.Len()) / float32(end)
	height := h * ratio
	if h <= t.lineHeight {
		height = mathx.Ceil(w*ratio/width) * t.lineHeight
	}
	t.heights.Set(0, max(t.lineHeight, height))
	t.heightEstimated = true
}

// Visible layout owns width-sensitive paragraph measurements. Natural-size
// queries use measureShortContent and never replace these allocated layouts.
func (t *textEditor) prepareWidth(width float32) bool {
	model, epoch, revision := t.model, t.mountEpoch, t.model.Revision()
	if width != t.layoutWidth && t.wrap == WrapNone {
		// Width changes can move RTL lines without changing their advances,
		// heights or scroll extent. Refresh their geometry on demand.
		for _, p := range t.paragraphs {
			if p.layout != nil && max(width, p.width) != max(t.layoutWidth, p.width) {
				p.measured = false
			}
		}
	} else if width != t.layoutWidth {
		t.retainViewportAnchor()
		// Keep previous measured heights as estimates until their paragraphs
		// are prepared for the new width. Resetting a wrapped paragraph to one
		// line hides the scrollbar and then brings it back, changing the width
		// a second time during the same allocation.
		t.observedWidth = 0
		t.longWidths, t.longWidth = nil, 0
		for _, p := range t.paragraphs {
			if p.measured && p.layout != nil && p.textBytes > 4096 && p.textBytes <= textParagraphCacheBytes {
				t.retainParagraph(p)
			} else {
				p.measured = false
			}
		}
	}
	t.layoutWidth = width
	t.trimReplacedParagraphs()
	return !t.owner.base().destroyed && t.model == model && t.mountEpoch == epoch && model.Revision() == revision && t.layoutWidth == width
}

func (t *textEditor) arrange(rect geometry.Rectangle) {
	t.owner.base().Arrange(rect)
	// ScrollView calls LayoutVisible itself with its current offset. Outside a
	// ScrollView the editor still lays out the allocated area, without bars.
	if _, scrolling := t.owner.Parent().(*scrollViewport); !scrolling {
		t.layoutVisible(rect.Size, geometry.Point{})
	}
}

func (t *textEditor) layoutVisible(viewport geometry.Size, offset geometry.Point) {
	if t.owner.base().destroyed {
		return
	}
	t.syncBlink(false)
	t.ensureFormat()
	if t.touch != nil {
		defer t.touch.refresh()
	}
	t.viewport, t.offset = viewport, offset
	width := max(1, viewport.Width-t.horizontalPadding()-1)
	if t.deferResize(width) {
		width = t.layoutWidth
	}
	if !t.prepareWidth(width) {
		return
	}
	beforeSize := t.contentSize()
	defer func() {
		if !t.owner.base().destroyed && t.contentSize() != beforeSize {
			t.owner.RequestLayout()
		}
	}()
	if viewport.Height <= 0 {
		return
	}
	if t.revealCaret {
		// Explicit navigation wins over a retained browsing/reflow anchor.
		// Otherwise refinement can restore an old top line after the host
		// has already applied the caret request, leaving host and content
		// offsets different with no further scroll left for the host to do.
		t.anchorPending = false
	} else {
		t.restoreViewportAnchor()
	}
	originalOffset := offset
	offset = t.offset
	anchor := t.heights.At(max(0, offset.Y))
	anchorTop := t.heights.Top(anchor)
	start := t.heights.At(max(0, offset.Y-t.padding.Top-viewport.Height))
	end := start
	// Above-viewport measurement participates in the retained text anchor.
	// Preserve that range, but do not synchronously shape another full screen
	// below the viewport on every scrollbar jump.
	const trailingOverscanParagraphs = 4
	trailing := 0
	for end < t.displayLineCount() {
		top := t.heights.Top(end)
		if top > offset.Y-t.padding.Top+2*viewport.Height && end > anchor {
			break
		}
		if top > offset.Y-t.padding.Top+viewport.Height && end > anchor {
			if trailing == trailingOverscanParagraphs {
				break
			}
			trailing++
		}
		t.paragraph(end)
		end++
	}
	t.textParagraphCache.trim(start, end)
	// A thumb dragged to the current right edge must still reach the text's
	// end when measuring its final window corrects the estimated width.
	// Ordinary browsing retains its offset; this only follows an existing
	// far-edge position during this layout's extent refinement.
	if !t.revealCaret && offset.X > 0 && beforeSize.Width != t.contentSize().Width &&
		offset.X >= scrollExtent(beforeSize.Width, viewport.Width) {
		t.offset.X = scrollExtent(t.contentSize().Width, viewport.Width)
	}
	// Measuring the overscan above the viewport must not move its top text.
	if delta := t.heights.Top(anchor) - anchorTop; delta != 0 {
		t.offset.Y = max(0, offset.Y+delta)
	}
	if t.offset.Y != originalOffset.Y {
		// Match the host's fractional range without quantizing native metrics.
		t.offset.Y = min(scrollExtent(t.contentSize().Height, viewport.Height), max(0, t.offset.Y))
	}
	if t.offset == originalOffset {
		t.anchorPending = false
		t.saveViewportAnchor()
	} else if !t.anchorPending {
		// Overscan measurement can also revise the top paragraph's position,
		// without a model edit or reflow having retained an anchor beforehand.
		t.saveViewportAnchor()
		t.retainViewportAnchor()
	}
	if t.offset != originalOffset {
		model, epoch := t.model, t.mountEpoch
		t.emitLayoutScrollCorrection(geometry.Rect(t.offset.X, t.offset.Y, viewport.Width, viewport.Height))
		if t.owner.base().destroyed || t.suspended || t.model != model || t.mountEpoch != epoch {
			return
		}
	}
	if t.revealCaret {
		if rect, ok := t.caretRect(); ok {
			t.revealCaretRect(rect)
		}
	}
}

// Selection does not change the requested size. Reuse current paragraph
// geometry without invalidating the widget/ancestor measurement caches.
// Missing or width-invalid measurements still use the normal layout path.
func (t *textEditor) requestCaretReveal() {
	t.revealCaret = true
	t.anchorPending = false
	t.ensureFormat()
	p := t.paragraphs[t.displayLineAt(t.displayCaret().Offset)]
	if t.revealingCaret || t.viewport.Width <= 0 || t.viewport.Height <= 0 ||
		p == nil || !p.measured ||
		t.wrap != WrapNone && t.layoutWidth != max(1, t.viewport.Width-t.horizontalPadding()-1) {
		t.owner.RequestLayout()
		return
	}
	if rect, ok := t.paragraphCaret(p.index, p); ok {
		t.revealCaretRect(rect)
	} else if p.paged != nil && p.paged.Err() == nil {
		// A keyboard destination may lie outside the retained working set.
		// Preparing it belongs to later frames, not this input event or Paint.
		t.queueLongLayout()
		t.owner.RequestLayout()
	}
}

func (t *textEditor) revealCaretRect(rect geometry.Rectangle) {
	target := geometry.Rect(rect.X-t.padding.Left, rect.Y-t.padding.Top,
		rect.Width+t.horizontalPadding(), rect.Height+t.verticalPadding())
	// A nested SetSelection from a reveal listener must defer to layout rather
	// than recursively emit another request. LayoutVisible itself can refine
	// the target synchronously while ScrollView processes this request.
	previous := t.revealingCaret
	t.revealingCaret = true
	defer func() { t.revealingCaret = previous }()
	if t.singleLine {
		t.emitReveal(target)
		return
	}
	// A distant navigation initially targets estimated paragraph heights.
	// Retain it until measuring the new viewport puts the actual caret in view.
	// Match ScrollView's integral range, including fractional native metrics.
	extent, viewport := t.contentSize(), t.viewport
	x := min(max(0, revealOffset(t.offset.X, viewport.Width, target.X, target.Width)), scrollExtent(extent.Width, viewport.Width))
	y := min(max(0, revealOffset(t.offset.Y, viewport.Height, target.Y, target.Height)), scrollExtent(extent.Height, viewport.Height))
	visible := x == t.offset.X && y == t.offset.Y
	t.revealCaret = !visible
	if !visible {
		t.emitReveal(target)
	}
}

func (t *textEditor) caretRect() (geometry.Rectangle, bool) {
	index := t.displayLineAt(t.displayCaret().Offset)
	p := t.paragraph(index)
	return t.paragraphCaret(index, p)
}

// paragraphOrigin maps the active local metrics directly into the viewport.
func (t *textEditor) paragraphOrigin(index int, p *textParagraph) geometry.Point {
	return t.paragraphOriginAt(index, p, float64(t.offset.X), float64(t.offset.Y))
}
func (t *textEditor) paragraphOriginAt(index int, p *textParagraph, scrollX, scrollY float64) geometry.Point {
	var x, y float64
	if p.paged != nil {
		frame := p.paged.Geometry()
		x, y = frame.X, frame.Y
	}
	return geometry.Point{X: float32(float64(t.padding.Left) + x - scrollX), Y: float32(float64(t.padding.Top) + t.heights.Top64(index) + float64(p.textOffset) + y - scrollY)}
}

// Native caret metrics are page-local. Keep the document position in float64
// until projecting to the requested layout or drawing viewport.
type documentCaret struct {
	x, y float64
	size geometry.Size
}

func (c documentCaret) rect(scrollX, scrollY float64) geometry.Rectangle {
	return geometry.Rectangle{Pos: geometry.Point{X: float32(c.x - scrollX), Y: float32(c.y - scrollY)}, Size: c.size}
}

func (t *textEditor) paragraphCaret(index int, p *textParagraph) (geometry.Rectangle, bool) {
	c, ok := t.documentCaret(index, p)
	return c.rect(0, 0), ok
}
func (t *textEditor) viewportCaret(index int, p *textParagraph) (geometry.Rectangle, bool) {
	c, ok := t.documentCaret(index, p)
	if !ok {
		return geometry.Rectangle{}, false
	}
	return c.rect(float64(t.offset.X), float64(t.offset.Y)), true
}
func (t *textEditor) documentCaret(index int, p *textParagraph) (documentCaret, bool) {
	return t.documentPosition(index, p, t.displayCaret())
}
func (t *textEditor) documentPosition(index int, p *textParagraph, pos textedit.Position) (documentCaret, bool) {
	if p == nil {
		return documentCaret{}, false
	}
	rng := t.displayLineRange(index)
	pos.Offset -= rng.Start
	g := p.editGeometry(t.lineHeight)
	var x, y float64
	if p.paged != nil {
		frame := p.paged.CachedGeometryAt(pos.Offset)
		if frame == nil {
			return documentCaret{}, false
		}
		g, x, y = &frame.Geometry, frame.X, frame.Y
	}
	r := g.Caret(pos)
	x += float64(t.padding.Left)
	y += float64(t.padding.Top) + t.heights.Top64(index) + float64(p.textOffset)
	return documentCaret{x: x + float64(r.X), y: y + float64(r.Y), size: r.Size}, true
}

// Keep the one-DIP layout and IME rectangle independent of the visible
// stroke. At either content edge a wider stroke grows towards the text.
func (t *textEditor) caretStroke(r geometry.Rectangle) (x, width float32) {
	x, width = r.Center().X, r.Width
	if t.touch != nil {
		width = 2
		left, right := t.padding.Left, t.viewport.Width-t.padding.Right
		if x >= left && x <= right && right-left >= width {
			x = min(max(x, left+width/2), right-width/2)
		}
	}
	return x, width
}

func (t *textEditor) caretColor() (graphics.Color, bool) {
	if t.touch != nil {
		if c, ok := t.resolvedStyle("selection-handle").ForegroundColor(); ok {
			return graphics.ColorOf(c), true
		}
	}
	c, ok := t.resolvedStyle("caret").ForegroundColor()
	if !ok {
		return graphics.Color{}, false
	}
	return graphics.ColorOf(c), true
}

func (t *textEditor) paintCaret(p Painter, r geometry.Rectangle) {
	if !t.caretVisible {
		return
	}
	if c, ok := t.caretColor(); ok {
		x, width := t.caretStroke(r)
		p.DrawLine(geometry.Point{X: x, Y: r.Y}, geometry.Point{X: x, Y: r.Y + r.Height}, width, c)
	}
}

func (t *textEditor) paint(p Painter) {
	if !t.owner.Visible() || t.owner.base().destroyed {
		return
	}
	PaintStyledBox(p, geometry.Rect(0, 0, t.owner.Rect().Width, t.owner.Rect().Height), t.resolvedStyle(style.PartDefault))
	p.Save()
	defer p.Restore()
	p.IntersectClipRect(geometry.Rect(t.padding.Left, t.padding.Top,
		max(0, t.owner.Rect().Width-t.horizontalPadding()), max(0, t.owner.Rect().Height-t.verticalPadding())))
	scrollX, scrollY := float64(t.offset.X), float64(t.offset.Y)
	selected := t.selection.Range()
	if t.preedit != nil {
		selected = t.compositionSelection.Range()
	}
	selectionColor, hasSelection := t.resolvedStyle("selection").BackgroundColor()
	start := t.heights.At(max(0, t.offset.Y-t.padding.Top))
	for i := start; i < t.displayLineCount(); i++ {
		y := float64(t.padding.Top) + t.heights.Top64(i) - float64(t.offset.Y)
		if y >= float64(t.viewport.Height) {
			break
		}
		paragraph := t.paragraphs[i]
		if paragraph == nil {
			continue
		}
		origin := t.paragraphOriginAt(i, paragraph, scrollX, scrollY)
		rng := t.displayLineRange(i)
		if hasSelection && selected.Start < selected.End && selected.Start <= rng.End && selected.End > rng.Start {
			for _, rect := range t.visibleSelection(paragraph, TextRange{Start: selected.Start - rng.Start, End: selected.End - rng.Start}, origin) {
				p.FillRect(rect.Translate(origin), graphics.ColorOf(selectionColor))
			}
			if selected.Start <= rng.End && selected.End > rng.End && i+1 < t.displayLineCount() && (paragraph.paged == nil || paragraph.paged.CachedOffset(rng.End-rng.Start)) {
				rect := paragraph.editGeometry(t.lineHeight).Caret(textedit.Position{Offset: rng.End - rng.Start, Upstream: true})
				rect.Width = max(1, t.lineHeight/3)
				p.FillRect(rect.Translate(origin), graphics.ColorOf(selectionColor))
			}
		}
		if paragraph.paged != nil {
			paragraph.paged.Paint(p, origin)
		} else if paragraph.layout != nil && paragraph.layout.Text() != "" {
			p.DrawTextLayout(origin, paragraph.layout)
		}
		if composition := t.preedit; composition != nil {
			if color, ok := t.resolvedStyle("caret").ForegroundColor(); ok {
				rangeInLine := TextRange{Start: composition.Replacement().Start - rng.Start, End: composition.Replacement().Start + len(composition.Text()) - rng.Start}
				for _, rect := range t.visibleSelection(paragraph, rangeInLine, origin) {
					rect.Y += rect.Height - 1
					rect.Height = 1
					p.FillRect(rect.Translate(origin), graphics.ColorOf(color))
				}
			}
		}
	}
	t.paintPlaceholder(p, scrollX, scrollY)
	if t.owner.base().destroyed || t.suspended {
		return
	}
	if t.owner.Focused() {
		index := t.displayLineAt(t.displayCaret().Offset)
		if caret, ok := t.documentCaret(index, t.paragraphs[index]); ok {
			t.im.SetCaretRect(caret.rect(float64(t.offset.X), float64(t.offset.Y)))
			if t.owner.base().destroyed || t.suspended {
				return
			}
			t.paintCaret(p, caret.rect(scrollX, scrollY))
		}
	}
}

func (t *textEditor) visibleSelection(p *textParagraph, rng TextRange, origin geometry.Point) []geometry.Rectangle {
	if t.viewport.Height <= t.verticalPadding() {
		return nil
	}
	g := p.editGeometry(t.lineHeight)
	first := g.LineAtY(t.padding.Top - origin.Y)
	end := g.LineAtY(t.viewport.Height-t.padding.Bottom-origin.Y) + 1
	return g.SelectionLines(rng, first, end)
}

func (t *textEditor) snapshot() WidgetInfo {
	info := t.owner.base().Snapshot()
	info.Role = RoleTextView
	state := &TextEditingInfo{ReadOnly: t.readOnly, Selection: t.selection, Length: t.model.Len(), Placeholder: t.placeholder}
	if t.obscured {
		state.Obscured = true
		if p := t.preedit; p != nil {
			state.Preedit = &TextPreeditInfo{Replacement: p.Replacement(), Caret: p.Caret(), Length: len(p.Text())}
		}
		info.TextEditing = state
		return info
	}
	// Text is translated by padding-offset and clipped to the padded viewport.
	// Return bounded paragraph text intersecting that clip, without shaping it.
	content := t.viewport.Insets(t.padding.Left, t.padding.Top, t.padding.Right, t.padding.Bottom)
	start := t.heights.At(max(0, t.offset.Y))
	bottom := t.offset.Y + content.Height
	end := t.heights.At(max(0, bottom))
	if end > start && t.heights.Top64(end) >= float64(bottom) {
		// A paragraph starting exactly at the lower clip edge is not visible.
		end--
	}
	first := t.displayLineRange(start)
	last := t.displayLineRange(end)
	if p := t.paragraphs[start]; p != nil && p.paged != nil {
		r := p.paged.VisibleRange()
		first.Start += r.Start
		last.End = min(last.End, t.displayLineRange(start).Start+r.End)
	}
	if p := t.preedit; p != nil {
		first.Start = p.ModelOffset(first.Start, false)
		last.End = p.ModelOffset(last.End, true)
		limit := textedit.ClampOffset(p.Text(), min(len(p.Text()), 4096))
		state.Preedit = &TextPreeditInfo{Replacement: p.Replacement(), Text: strings.Clone(p.Text()[:limit]), Caret: p.Caret(), Length: len(p.Text())}
	}
	limit := min(last.End, first.Start+4096)
	if content.Width <= 0 || content.Height <= 0 {
		limit = first.Start
	}
	for limit > first.Start && !t.model.IsRuneBoundary(limit) {
		limit--
	}
	state.VisibleRange = TextRange{Start: first.Start, End: limit}
	state.VisibleText, _ = t.model.Slice(state.VisibleRange)
	info.TextEditing = state
	if t.resizeWidth != 0 {
		info.SetAttribute("goui.text", map[string]any{"layoutPending": true, "layoutWidth": t.layoutWidth})
	}
	return info
}

// A viewport anchor records model text, not an absolute Y or a native layout
// object. Its intra-line offset preserves partial clipping of the top line.
// Reflow measures just this paragraph and the new viewport/overscan.
type textViewportAnchor struct {
	offset int
	within float32
	valid  bool
}

func (t *textEditor) retainViewportAnchor() {
	if t.anchor.valid && t.preedit == nil {
		t.anchorPending = true
	}
}

func (t *textEditor) restoreViewportAnchor() {
	if !t.anchorPending || !t.anchor.valid || t.preedit != nil {
		return
	}
	offset := t.clampPosition(t.anchor.offset)
	index := t.model.LineAt(offset)
	p := t.paragraph(index)
	if p == nil {
		return
	}
	rng, _ := t.model.LineRange(index)
	g := p.editGeometry(t.lineHeight)
	var baseY float64
	if p.paged != nil {
		frame := p.paged.CachedGeometryAt(offset - rng.Start)
		if frame == nil {
			t.queueLongLayout()
			return
		}
		g, baseY = &frame.Geometry, frame.Y
	}
	rect := g.Caret(textedit.Position{Offset: offset - rng.Start})
	t.offset.Y = max(0, float32(t.heights.Top64(index)+float64(p.textOffset)+baseY+float64(rect.Y)+float64(t.anchor.within)))
	// ScrollView may lay out twice before applying its queued scroll request.
	// Keep the text anchor until LayoutVisible receives the requested offset.
}

func (t *textEditor) saveViewportAnchor() {
	if t.preedit != nil || t.anchorPending {
		return
	}
	if t.anchor.valid {
		index := t.model.LineAt(t.anchor.offset)
		if p := t.paragraphs[index]; p != nil && p.measured {
			rng, _ := t.model.LineRange(index)
			g := p.editGeometry(t.lineHeight)
			var baseY float64
			if p.paged != nil {
				frame := p.paged.CachedGeometryAt(t.anchor.offset - rng.Start)
				if frame == nil {
					return
				}
				g, baseY = &frame.Geometry, frame.Y
			}
			rect := g.Caret(textedit.Position{Offset: t.anchor.offset - rng.Start})
			// Keep the original character while it explains the representable
			// viewport; resampling a preceding paragraph would drift on reflow.
			if float32(t.heights.Top64(index)+float64(p.textOffset)+baseY+float64(rect.Y)+float64(t.anchor.within)) == t.offset.Y {
				return
			}
		}
	}
	// Text is translated by padding-offset and clipped at padding, so the
	// first visible content coordinate is offset. Sampling offset-padding
	// can retain a preceding line hidden entirely by the content clip.
	index := t.heights.At(max(0, t.offset.Y))
	p := t.paragraphs[index]
	if p == nil || p.paged != nil && p.paged.VisibleRange().End == 0 {
		return
	}
	y := t.padding.Top - t.paragraphOrigin(index, p).Y
	g := p.editGeometry(t.lineHeight)
	line := g.LineAtY(y)
	metrics := g.LineMetrics(line)
	rng, _ := t.model.LineRange(index)
	t.anchor = textViewportAnchor{offset: rng.Start + metrics.Start, within: y - metrics.Y, valid: true}
}

func (t *textEditor) normalizeInput(text string) string {
	if t.singleLine {
		return textedit.NormalizeSingleLine(text)
	}
	return textedit.Normalize(text)
}

func (t *textEditor) layoutSingleLine(size geometry.Size) {
	if t.owner.base().destroyed || t.suspended {
		return
	}
	t.ensureFormat()
	width := max(1, size.Width-t.horizontalPadding()-1)
	if width < t.layoutWidth && t.owner.Focused() {
		t.revealCaret = true
	}
	t.viewport = size
	if !t.prepareWidth(width) {
		return
	}
	p := t.paragraph(0)
	if p != nil {
		t.observedWidth = p.width
	}
	height := t.lineHeight
	if p != nil {
		height = p.height
	}
	center := max(0, (size.Height-t.verticalPadding()-height)/2)
	t.offset.Y = -center
	t.offset.X = min(t.offset.X, scrollExtent(t.contentSize().Width, size.Width))
	if t.revealCaret && size.Width > 0 {
		if rect, ok := t.caretRect(); ok {
			t.emitReveal(geometry.Rect(rect.X-t.padding.Left, rect.Y-t.padding.Top,
				rect.Width+t.horizontalPadding(), rect.Height+t.verticalPadding()))
		}
	}
	t.syncBlink(false)
}

// layoutScrollCorrection identifies a synchronous refinement of the browsing
// anchor, without changing the public explicit-reveal notification signature.
func (t *textEditor) layoutScrollCorrection() bool { return t.scrollCorrection }

func (t *textEditor) emitLayoutScrollCorrection(rect geometry.Rectangle) {
	t.emitScrollReveal(rect, true)
}

// A multiline view asks its ScrollView host; a single-line field owns only
// a horizontal offset. Both paths receive the same caret/drag requests.
func (t *textEditor) emitReveal(rect geometry.Rectangle) { t.emitScrollReveal(rect, false) }

func (t *textEditor) emitScrollReveal(rect geometry.Rectangle, correction bool) {
	if !t.singleLine {
		previous := t.scrollCorrection
		t.scrollCorrection = correction
		defer func() { t.scrollCorrection = previous }()
		t.revealRevision++
		t.revealSignal.Emit(t.revealRevision, rect)
		return
	}
	x := revealOffset(t.offset.X, t.viewport.Width, rect.X, rect.Width)
	x = min(max(0, x), scrollExtent(t.contentSize().Width, t.viewport.Width))
	if x != t.offset.X {
		t.offset.X = x
		t.owner.RequestPaint()
	}
	t.revealCaret = false
}

const (
	textCaretInterval    = 500 * time.Millisecond
	textCaretIdleTimeout = 10 * time.Second
	textScrollInterval   = 40 * time.Millisecond
)

func (t *textEditor) connectInteractionTimers() {
	if w := t.owner.Surface(); w != nil && t.windowFocusHandle == nil {
		t.windowFocusHandle = w.ConnectFocus(func(focused bool) {
			if !focused {
				t.input.Reset()
				t.finishProvisional()
				t.cancelPreedit(true)
			}
			if !t.owner.base().destroyed && !t.suspended {
				t.syncBlink(true)
			}
		})
	}
	t.syncBlink(true)
}

func (t *textEditor) disconnectInteractionTimers() {
	if t.windowFocusHandle != nil {
		t.windowFocusHandle.Disconnect()
		t.windowFocusHandle = nil
	}
	if t.blinkTimer != nil {
		t.blinkTimer.Stop()
		t.blinkTimer = nil
	}
	t.stopAutoScroll()
	t.scrollTimer = nil
	t.cancelResize()
	t.resizeTimer = nil
	t.caretVisible = true
	t.blinkDeadline = time.Time{}
}

func (t *textEditor) interactive() bool {
	if t.owner.base().destroyed || t.suspended || !IsEnabled(t.owner) || !t.owner.Focused() || t.owner.Root() == nil || !visibleInTree(t.owner) {
		return false
	}
	if w := t.owner.Surface(); w != nil {
		return w.Focused()
	}
	return true
}

func (t *textEditor) syncBlink(restart bool) {
	now := t.blinkNow()
	if restart || t.blinkDeadline.IsZero() {
		t.blinkDeadline = now.Add(textCaretIdleTimeout)
	}
	draggingHandle := t.touch != nil && t.touch.drag != nil
	stopped := !t.interactive() || t.preedit != nil || draggingHandle || App == nil || !now.Before(t.blinkDeadline)
	if (restart || stopped) && !t.caretVisible {
		t.caretVisible = true
		t.owner.RequestPaint()
	}
	if stopped {
		if t.blinkTimer != nil && t.blinkTimer.Active() {
			t.blinkTimer.Stop()
		}
		return
	}
	if t.blinkTimer == nil {
		t.blinkTimer = App.NewTimer()
		t.blinkTimer.ConnectTimeout(func() {
			if !t.interactive() || t.preedit != nil || !t.blinkNow().Before(t.blinkDeadline) {
				t.syncBlink(false)
				return
			}
			t.caretVisible = !t.caretVisible
			t.owner.RequestPaint() // No layout, metrics, model change or snapshot invalidation.
		})
	}
	// Only interaction may extend the deadline. Layout/style maintenance can
	// resume a temporarily paused timer, but cannot restart an expired caret.
	if restart || !t.blinkTimer.Active() {
		// Blink is best effort. After application shutdown a timer cannot start;
		// the editor remains readable with its steady caret.
		if t.blinkTimer.Start(textCaretInterval) != nil {
			t.caretVisible = true
		}
	}
}

func (t *textEditor) dragScrollOffset() geometry.Point {
	step := func(point, before, after, extent float32) float32 {
		var distance float32
		if point < before {
			distance = point - before
		} else if point > extent-after {
			distance = point - (extent - after)
		}
		if distance == 0 {
			return 0
		}
		amount := min(max(2, abs32(distance)/4), max(2, t.lineHeight*3))
		if distance < 0 {
			amount = -amount
		}
		return amount
	}
	point := t.input.dragPoint
	dx := step(point.X, t.padding.Left, t.padding.Right, t.viewport.Width)
	dy := step(point.Y, t.padding.Top, t.padding.Bottom, t.viewport.Height)
	return t.dragOffset(point, dx, dy)
}

func (t *textEditor) dragOffset(point geometry.Point, dx, dy float32) geometry.Point {
	extent := t.contentSize()
	if t.wrap != WrapNone {
		dx = 0
	} else if dx != 0 {
		// Use already measured visual edges: another row's width is not a reason
		// to scroll beyond this row's selectable text. This never shapes text.
		row := t.heights.At(point.Y + t.offset.Y - t.padding.Top)
		if p := t.paragraphs[row]; p != nil && p.measured && (p.paged == nil || p.paged.VisibleRange().End > 0) {
			g := p.editGeometry(t.lineHeight)
			origin := t.paragraphOrigin(row, p)
			edge := g.LineEdge(g.LineAtY(point.Y-origin.Y), dx > 0)
			rect := g.Caret(edge).Translate(origin)
			if dx < 0 && rect.X >= t.padding.Left || dx > 0 && float64(rect.X)+float64(rect.Width) <= float64(t.viewport.Width-t.padding.Right) {
				dx = 0
			}
		}
	}
	advance := func(offset, delta, content, viewport float32) float32 {
		if delta == 0 {
			return offset
		}
		value := float64(offset) + float64(delta)
		next := ceilScrollCoordinate(value)
		if delta < 0 {
			next = floorScrollCoordinate(value)
		}
		return min(max(0, next), scrollExtent(content, viewport))
	}
	next := geometry.Point{
		X: advance(t.offset.X, dx, extent.Width, t.viewport.Width),
		Y: advance(t.offset.Y, dy, extent.Height, t.viewport.Height),
	}
	if t.singleLine {
		next.Y = t.offset.Y // vertical centering is not a scroll range
	}
	return next
}

func (t *textEditor) stopAutoScroll() {
	if t.scrollFrame != nil {
		t.scrollFrame.Disconnect()
		t.scrollFrame = nil
	}
	if t.scrollTimer != nil {
		t.scrollTimer.Stop()
	}
}

func (t *textEditor) syncAutoScroll() {
	if !t.input.dragging || !t.interactive() || t.preedit != nil || App == nil {
		t.stopAutoScroll()
		return
	}
	if d := t.input.touchDrag; d != nil && !t.singleLine {
		// A frame only needs to be requested while a viewport can move.
		if !t.scrollTouchDrag(d, 0) {
			t.stopAutoScroll()
			return
		}
		if t.scrollFrame == nil {
			d.last = d.root.frameNow()
			t.scrollFrame = d.root.ConnectFrame(t.autoScroll)
		}
		t.owner.RequestPaint()
		return
	}
	if t.dragScrollOffset() == t.offset {
		t.stopAutoScroll()
		return
	}
	if t.scrollTimer == nil {
		t.scrollTimer = App.NewTimer()
		t.scrollTimer.ConnectTimeout(func() { t.autoScroll(time.Time{}) })
	}
	if !t.scrollTimer.Active() {
		_ = t.scrollTimer.Start(textScrollInterval)
	}
}

func (t *textEditor) autoScroll(now time.Time) {
	if !t.input.dragging || !t.interactive() || t.preedit != nil {
		t.stopAutoScroll()
		return
	}
	model, epoch := t.model, t.mountEpoch
	d := t.input.touchDrag
	t.revealCaret = false // Do not reveal the old selection during this scroll.
	if d != nil && !t.singleLine {
		if !now.After(d.last) {
			t.owner.RequestPaint()
			return
		}
		elapsed := min(now.Sub(d.last), 50*time.Millisecond)
		d.last = now
		if !t.scrollTouchDrag(d, elapsed) {
			if t.input.touchDrag == d {
				t.stopAutoScroll()
			}
			return
		}
	} else {
		next := t.dragScrollOffset()
		t.emitReveal(geometry.Rect(next.X, next.Y, t.viewport.Width, t.viewport.Height))
	}
	if t.owner.base().destroyed || t.suspended || t.model != model || t.mountEpoch != epoch || d != t.input.touchDrag || !t.input.dragging {
		return
	}
	t.input.updateSelection()
	if !t.owner.base().destroyed && !t.suspended && t.model == model && t.mountEpoch == epoch && d == t.input.touchDrag {
		t.syncAutoScroll()
	}
}

func (t *textEditor) dragSelectionPoint() geometry.Point {
	point := t.input.dragPoint
	point.X = min(max(t.padding.Left, point.X), max(t.padding.Left, t.viewport.Width-t.padding.Right-1))
	point.Y = min(max(t.padding.Top, point.Y), max(t.padding.Top, t.viewport.Height-t.padding.Bottom-1))
	return point
}

func (t *textEditor) displayLineCount() int {
	if t.preedit != nil {
		return t.preedit.LineCount(t.model)
	}
	return t.model.LineCount()
}
func (t *textEditor) displayLineRange(index int) TextRange {
	if t.preedit != nil {
		return t.preedit.LineRange(t.model, index)
	}
	rng, _ := t.model.LineRange(index)
	return rng
}
func (t *textEditor) displayParagraph(index int) string {
	if t.preedit != nil {
		return t.preedit.Paragraph(t.model, index)
	}
	rng, _ := t.model.LineRange(index)
	text, _ := t.model.Slice(rng)
	return text
}
func (t *textEditor) displayLineAt(offset int) int {
	if t.preedit != nil {
		return t.preedit.LineAt(t.model, offset)
	}
	return t.model.LineAt(offset)
}

func (t *textEditor) displayCaret() textedit.Position {
	if t.preedit != nil {
		return textedit.Position{Offset: t.compositionSelection.Caret}
	}
	return textedit.Position{Offset: t.selection.Caret, Upstream: t.caretUpstream}
}

func (t *textEditor) onPreedit(text string, caret int) {
	t.applyPreedit(InputMethodPreeditRequest{Kind: InputMethodPreeditUpdate, Text: text, Selection: TextSelection{Anchor: caret, Caret: caret}})
}

func (t *textEditor) preparePreedit() bool {
	t.endTouchSelection()
	if t.owner.base().destroyed || t.suspended || !IsEnabled(t.owner) || t.readOnly {
		return false
	}
	model, epoch, revision, input := t.model, t.mountEpoch, t.model.Revision(), t.inputRevision
	t.hideObscureHint()
	return !t.owner.base().destroyed && !t.suspended && IsEnabled(t.owner) && !t.readOnly &&
		t.model == model && t.mountEpoch == epoch && model.Revision() == revision && t.inputRevision == input
}

func (t *textEditor) applyPreedit(r InputMethodPreeditRequest) bool {
	text, caret := r.Text, r.Selection.Caret
	intent := t.panelEdit()
	if !t.preparePreedit() {
		return false
	}
	if text == "" {
		t.cancelPreedit(false)
		return true
	}
	if t.preedit == nil && !t.normalizeEditingSelection() {
		return false
	}
	// Native caret positions refer to the supplied text, before CRLF/invalid
	// UTF-8 normalization. Convert the prefix along with the text itself.
	caret = len(t.normalizeInput(text[:textedit.ClampOffset(text, caret)]))
	anchor := len(t.normalizeInput(text[:textedit.ClampOffset(text, r.Selection.Anchor)]))
	text = t.normalizeInput(text)
	start := t.selection.Range().Start
	if t.preedit != nil {
		start = t.preedit.Replacement().Start
	}
	selection := TextSelection{Anchor: start + anchor, Caret: start + caret}
	t.compositionKind = r.Kind
	if p := t.preedit; p != nil && p.Text() == text && t.compositionSelection == selection {
		return true
	}
	t.updateProjection(text, caret, t.selection, selection)
	t.revealCaret = true
	intent()
	return true
}

// A marked range can be independent of both the committed selection and
// the projected selection. Publish all three before notifying observers.
func (t *textEditor) projectRange(kind InputMethodPreeditKind, text string, caret int, replacement, selection TextSelection) bool {
	if text == "" || t.preedit != nil || !t.preparePreedit() {
		return false
	}
	t.compositionKind = kind
	t.updateProjection(text, caret, replacement, selection)
	return t.preedit != nil
}

func (t *textEditor) updateProjection(text string, caret int, replacement, selection TextSelection) {
	if p := t.preedit; p != nil && p.Text() == text {
		p.SetCaret(caret)
	} else {
		p := t.preedit
		removed := 0
		if p == nil {
			t.compositionOriginal = t.selection
			p = textedit.NewProjection(t.model, replacement)
			removed = p.LastLine() - p.FirstLine() + 1
			t.model.BreakUndoGroup()
		} else {
			removed = p.ParagraphCount()
		}
		p.Update(text, caret)
		t.preedit = p
		t.spliceParagraphs(p.FirstLine(), removed, p.ParagraphCount())
	}
	t.compositionSelection = selection
	t.inputRevision++
	t.nextCommitAtomic = true
	t.syncBlink(true)
	t.hasDesiredX = false
	t.owner.RequestLayout()
	t.owner.base().requestSemanticUpdate()
}

func (t *textEditor) onCommit(commit InputMethodCommitRequest) bool {
	if t.owner.base().destroyed || t.suspended || !IsEnabled(t.owner) || t.readOnly {
		return false
	}
	atomic := commit.Composed || t.nextCommitAtomic
	t.nextCommitAtomic = false
	var edit TextEdit
	var applied bool
	if p := t.preedit; p != nil {
		t.cancelPreedit(false)
		edit, applied = t.applyUserEdit(TextEdit{Range: p.Replacement(), Text: commit.Text}, true, p.Selection())
	} else {
		edit, applied = t.replaceSelection(commit.Text, atomic)
	}
	if applied {
		t.showObscureHint(edit, commit.Text)
	}
	return applied
}

// cancelPreedit restores committed content without modifying model/history.
// A false result means a native reset invalidated the pending operation.
// In particular, a new binding can edit the same view before Reset returns.
func (t *textEditor) cancelPreedit(resetNative bool) bool {
	p := t.preedit
	if p == nil {
		return true
	}
	t.preedit = nil
	t.selection = t.compositionOriginal
	t.compositionSelection = TextSelection{}
	t.compositionKind = InputMethodPreeditUpdate
	t.inputRevision++
	t.spliceParagraphs(p.FirstLine(), p.ParagraphCount(), p.LastLine()-p.FirstLine()+1)
	t.syncBlink(true)
	t.owner.RequestLayout()
	t.owner.base().requestSemanticUpdate()
	if !resetNative {
		return true
	}
	model, epoch, revision, input := t.model, t.mountEpoch, t.model.Revision(), t.inputRevision
	t.im.Reset()
	return !t.owner.base().destroyed && t.model == model && t.mountEpoch == epoch &&
		model.Revision() == revision && t.inputRevision == input
}

// Keyboard bindings and menu items share operations, not synthetic key events.
// This stays private to the editor; it is not an application command registry.
type textEditCommand uint8

const (
	textUndo textEditCommand = iota
	textRedo
	textCut
	textCopy
	textPaste
	textDeleteSelection
	textSelectAll
)

type textEditMenu struct {
	popup    *PopoverMenu
	items    map[textEditCommand]*MenuItem
	language signal.Handle
}

func (command textEditCommand) menuLabel() string {
	switch command {
	case textUndo:
		return resource.Undo()
	case textRedo:
		return resource.Redo()
	case textCut:
		return resource.Cut()
	case textCopy:
		return resource.Copy()
	case textPaste:
		return resource.Paste()
	case textDeleteSelection:
		return resource.Delete()
	case textSelectAll:
		return resource.SelectAll()
	}
	return ""
}

func (t *textEditor) connectContextMenuLanguage() {
	if t.contextMenu == nil || t.contextMenu.language != nil || t.suspended || t.owner.base().destroyed {
		return
	}
	t.contextMenu.language = mlang.ConnectChanged(func() {
		menu := t.contextMenu
		if t.owner.base().destroyed || t.suspended || menu == nil || !menu.popup.Visible() {
			return
		}
		for command, item := range menu.items {
			if t.owner.base().destroyed || t.suspended || t.contextMenu != menu {
				return
			}
			item.SetLabel(command.menuLabel())
		}
	})
}

func (t *textEditor) canEditCommand(command textEditCommand) bool {
	if t.owner.base().destroyed || t.suspended || !IsEnabled(t.owner) {
		return false
	}
	selected := t.selection.Anchor != t.selection.Caret
	switch command {
	case textUndo:
		return !t.readOnly && t.model.CanUndo()
	case textRedo:
		return !t.readOnly && t.model.CanRedo()
	case textCopy:
		return !t.obscured && selected && App != nil && App.Clipboard() != nil
	case textCut:
		return !t.obscured && !t.readOnly && selected && App != nil && App.Clipboard() != nil
	case textPaste:
		// Clipboard has no format query. Do not fetch potentially sensitive text
		// merely to display a menu; an unsuccessful request is a paste no-op.
		return !t.readOnly && App != nil && App.Clipboard() != nil
	case textDeleteSelection:
		return !t.readOnly && selected
	case textSelectAll:
		return t.model.Len() != 0
	}
	return false
}

func (t *textEditor) runEditCommand(command textEditCommand) {
	if !t.canEditCommand(command) {
		return
	}
	if command != textCopy && !t.cancelPreedit(true) {
		return
	}
	// Copy during IME composition keeps the committed selection. Its offsets
	// cannot be normalized against the shorter/longer temporary projection.
	if t.preedit == nil && !t.normalizeEditingSelection() {
		return
	}
	if !t.canEditCommand(command) {
		return
	}
	switch command {
	case textUndo, textRedo:
		t.undo(command == textRedo)
	case textCut, textCopy:
		t.copySelection(command == textCut)
	case textPaste:
		t.paste()
	case textDeleteSelection:
		t.replaceSelection("", true)
	case textSelectAll:
		selection := TextSelection{Anchor: 0, Caret: t.model.Len()}
		if selection != t.selection {
			t.requestPanelReveal()
		}
		t.setSelectionValue(selection)
	}
}

// A nil point denotes keyboard invocation, positioned below the caret. Pointer
// coordinates and PopoverMenu.ShowAt both use editor-local DIP.
func (t *textEditor) showContextMenu(point *geometry.Point) {
	t.endTouchSelection()
	if t.owner.base().destroyed || t.suspended || !IsEnabled(t.owner) || t.owner.Surface() == nil {
		return
	}
	model, epoch := t.model, t.mountEpoch
	if !t.cancelPreedit(true) || !t.normalizeEditingSelection() {
		return
	}
	t.input.Reset()
	t.hasDesiredX = false
	position := geometry.Point{X: t.padding.Left, Y: t.padding.Top + t.lineHeight}
	if point != nil {
		position = *point
		// The menu operates on the existing selection, even when requested at
		// its trailing edge or elsewhere in this editor. Only an empty
		// selection allows a pointer request to reposition the insertion point.
		if t.selection.Anchor == t.selection.Caret {
			t.moveTo(t.hitText(position), false)
		}
	} else if caret, ok := t.viewportCaret(t.displayLineAt(t.displayCaret().Offset), t.paragraphs[t.displayLineAt(t.displayCaret().Offset)]); ok {
		position = geometry.Point{X: caret.X, Y: caret.Y + caret.Height}
	}
	if t.owner.base().destroyed || t.model != model || t.mountEpoch != epoch || t.suspended {
		return
	}
	t.model.BreakUndoGroup()
	if t.contextMenu == nil {
		t.contextMenu = &textEditMenu{popup: NewPopoverMenu(t.owner)}
	}
	t.connectContextMenuLanguage()
	menu := t.contextMenu
	menu.items = make(map[textEditCommand]*MenuItem)
	items := NewMenu()
	for _, command := range []textEditCommand{
		textUndo, textRedo, textCut, textCopy, textPaste, textDeleteSelection, textSelectAll,
	} {
		if command == textCut || command == textSelectAll {
			items.AppendSeparator()
		}
		item := items.Append(command.menuLabel(), func() {
			// PopoverMenu hides before activation. The hide/IME callbacks may
			// unmount us, replace the document, or open another menu.
			if t.model == model && t.mountEpoch == epoch && menu.popup.Menu() == items {
				t.runEditCommand(command)
			}
		})
		item.SetEnabled(t.canEditCommand(command))
		menu.items[command] = item
	}
	menu.popup.SetMenu(items)
	if err := menu.popup.ShowAt(position); err != nil && !errors.Is(err, ErrPopoverSuperseded) {
		log.Printf("goui: text context menu: %v", err)
	}
}

func (t *textEditor) updateContextMenu() {
	if t.contextMenu == nil || !t.contextMenu.popup.Visible() {
		return
	}
	for command, item := range t.contextMenu.items {
		item.SetEnabled(t.canEditCommand(command))
	}
}

func (t *textEditor) hideContextMenu() {
	if t.contextMenu != nil {
		t.contextMenu.popup.Hide()
	}
}

// Coalesce intermediate constraints of a long wrapped paragraph. Existing
// text and hit testing keep the same measured width until the latest width is
// ready. This does not time-slice or preempt a native paragraph measurement.
const textResizeDelay = 150 * time.Millisecond

func (t *textEditor) cancelResize() {
	if t.resizeTimer != nil {
		t.resizeTimer.Stop()
	}
	changed := t.resizeWidth != 0
	t.resizeWidth, t.resizeReady = 0, false
	if changed && !t.owner.base().destroyed {
		t.owner.base().requestSemanticUpdate()
	}
}

func (t *textEditor) deferResize(width float32) bool {
	if width == t.layoutWidth || t.singleLine || t.wrap == WrapNone || t.preedit != nil ||
		t.suspended || t.owner.Root() == nil || App == nil {
		t.cancelResize()
		return false
	}
	if t.resizeWidth == width {
		if t.resizeReady {
			t.cancelResize()
			return false
		}
		if t.resizeTimer != nil && t.resizeTimer.Active() {
			return true
		}
	}
	long := false
	first := t.heights.At(max(0, t.offset.Y-t.padding.Top))
	last := t.heights.At(max(0, t.offset.Y+t.viewport.Height))
	for _, p := range t.paragraphs {
		if p.index < first || p.index > last || !p.measured || p.layout == nil || p.textBytes < 32768 {
			continue
		}
		// Restore an exact retained width immediately. The cache's complete
		// input comparison prevents resurrection of a replaced paragraph.
		cached := false
		for _, previous := range t.replacedParagraphs {
			w, _ := previous.layout.Size()
			if w == width && previous.layout.Text() == p.layout.Text() {
				cached = true
				break
			}
		}
		long = long || !cached
	}
	if !long {
		t.cancelResize()
		return false
	}
	if t.resizeTimer == nil {
		t.resizeTimer = App.NewTimer()
		t.resizeTimer.ConnectTimeout(func() {
			if t.owner.base().destroyed || t.suspended || t.resizeWidth == 0 || !visibleInTree(t.owner) {
				t.cancelResize()
				return
			}
			// Only schedule layout. A newer allocation can still supersede
			// this width before layout actually runs.
			t.resizeReady = true
			t.owner.RequestLayout()
			t.owner.RequestPaint()
		})
	}
	t.resizeWidth, t.resizeReady = width, false
	t.owner.base().requestSemanticUpdate()
	if err := t.resizeTimer.StartOnce(textResizeDelay); err != nil {
		// No usable GUI timer: keep the existing synchronous layout path.
		t.cancelResize()
		return false
	}
	return true
}

func (t *textEditor) inputMethodContext() InputMethodContext {
	if t.readOnly || !IsEnabled(t.owner) {
		return nil
	}
	return t.im
}

type textSelectionUnit uint8

const (
	textSelectCharacter textSelectionUnit = iota
	textSelectWord
	textSelectLine
)

// textEditController only interprets events delivered by EventDispatcher; it
// does not own hit testing, focus routing or a separate input dispatch path.
type textEditController struct {
	EventControllerBase
	view      *textEditor
	dragging  bool
	gesture   *GestureParticipation
	sequence  clickSequence
	lastPoint geometry.Point
	now       func() time.Time
	model     *TextModel
	revision  uint64

	longPress       bool
	touchStart      geometry.Point
	selectionUnit   textSelectionUnit
	selectionAnchor TextRange
	dragPoint       geometry.Point
	touchDrag       *textTouchDrag
}

func (c *textEditController) CapturingPointer() bool { return c.dragging }
func (c *textEditController) Reset() {
	c.view.endTouchSelection()
	c.touchDrag = nil
	c.longPress = false
	gesture := c.gesture
	c.gesture = nil
	gesture.Reject()
	c.dragging = false
	c.resetClicks()
	c.model = nil
	c.selectionUnit, c.selectionAnchor = textSelectCharacter, TextRange{}
	c.view.stopAutoScroll()
	c.view.hideObscureHint()
	if !IsEnabled(c.view.owner) {
		t := c.view
		model, epoch, revision := t.model, t.mountEpoch, t.owner.base().enabledRevision
		current := func() bool {
			return !t.owner.base().destroyed && !IsEnabled(t.owner) && t.model == model &&
				t.mountEpoch == epoch && t.owner.base().enabledRevision == revision
		}
		t.inputRevision++
		t.hideContextMenu()
		if !current() {
			return
		}
		t.cancelPreedit(true)
		if !current() {
			return
		}
		t.model.BreakUndoGroup()
		t.syncBlink(true)
	}
}

func (c *textEditController) GestureAccepted(ctx EventContext) {
	event, ok := ctx.Event().(events.PointerEvent)
	if !ok {
		return
	}
	point, ok := ctx.Position()
	if ok {
		n := newInputNotification(ctx, nil)
		alreadyFocused := c.view.owner.Focused()
		focusTouchTap(ctx)
		if !n.valid() {
			return
		}
		touch := event.PointerType == events.PointerTypeTouch
		c.longPress = touch && event.EventType != events.PointerUp
		previous := c.view.selection
		repeat := c.view.touch != nil
		if alreadyFocused && touch && !c.longPress {
			c.view.requestPanelReveal()
		}
		c.view.endTouchSelection()
		host := surfaceCore(c.view.owner.Root())
		var scrollRevision uint64
		if host != nil {
			scrollRevision = host.panelReveal.revision
		}
		c.beginSelection(ctx, event, point)
		if touch && !c.longPress {
			c.dragging = false
			c.gesture = nil
			c.view.syncAutoScroll()
			if n.valid() {
				selection := c.view.selection
				c.view.showTouchSelection(selection.Anchor != selection.Caret || repeat && selection == previous)
				if s := c.view.touch; s != nil && host != nil && host.panelReveal.revision == scrollRevision && n.valid() {
					s.makeRoom()
				}
				if n.valid() && !c.view.readOnly && c.view.owner.Focused() {
					if host := surfaceCore(c.view.owner.Root()); host != nil && host.FocusedWidget() == c.view.owner {
						_ = host.InputPanel().Show()
					}
				}
			}
		}
	}
}

func (c *textEditController) GestureCanceled(GestureCancelReason) {
	c.touchDrag = nil
	c.longPress = false
	c.gesture = nil
	c.dragging = false
	c.resetClicks()
	c.model = nil
	c.selectionUnit, c.selectionAnchor = textSelectCharacter, TextRange{}
	c.view.stopAutoScroll()
}

func (c *textEditController) resetClicks() {
	c.sequence.reset()
}

func (c *textEditController) beginSelection(ctx EventContext, event events.PointerEvent, point geometry.Point) {
	t := c.view
	if t.documentComposition() {
		if !t.finishProvisional() {
			return
		}
		if t.owner.base().destroyed || t.suspended || !t.owner.Focused() {
			return
		}
	}
	t.hasDesiredX = false
	model, epoch, revision := t.model, t.mountEpoch, t.model.Revision()
	enabled := t.owner.base().enabledRevision
	current := func() bool {
		return !t.owner.base().destroyed && !t.suspended && IsEnabled(t.owner) &&
			t.owner.base().enabledRevision == enabled && t.model == model &&
			t.mountEpoch == epoch && model.Revision() == revision
	}
	position := t.hitText(point)
	if !current() {
		c.Reset()
		return
	}
	if !t.cancelPreedit(true) || !current() {
		c.Reset()
		return
	}
	t.syncBlink(true) // Clicking the current position is interaction too.
	if c.sequence.count >= 3 || c.model != model || c.revision != revision {
		c.sequence.reset()
	}
	count := c.sequence.pressPointer(c.now(), event.Position, event)
	if c.longPress {
		c.resetClicks()
		count = 2
	}
	c.lastPoint, c.dragging = event.Position, true
	c.model, c.revision = model, revision
	c.selectionUnit, c.selectionAnchor = textSelectCharacter, TextRange{}
	c.dragPoint = point
	if c.longPress {
		c.beginTouchDrag(t.ownerOrigin().child(point).point())
	}
	ctx.StopPropagation()
	switch count {
	case 3:
		c.selectionUnit, c.selectionAnchor = textSelectLine, t.logicalLineAt(position.Offset)
		t.setSelection(TextSelection{Anchor: c.selectionAnchor.Start, Caret: c.selectionAnchor.End}, false, true)
	case 2:
		rng := t.wordAt(position.Offset)
		if current() {
			c.selectionUnit, c.selectionAnchor = textSelectWord, rng
			t.setSelection(TextSelection{Anchor: rng.Start, Caret: rng.End}, false, true)
		}
	default:
		t.moveTo(position, event.Modifiers&events.ModifierShift != 0)
	}
}

// Logical lines include their LF, so copying or replacing a selected line
// preserves its boundary. Soft wraps never create an additional document line.
func (t *textEditor) logicalLineAt(offset int) TextRange {
	index := t.model.LineAt(offset)
	rng, _ := t.model.LineRange(index)
	if index+1 < t.model.LineCount() {
		rng.End++
	}
	return rng
}

// Pointer movement and timer-driven scrolling share the same selection unit.
// The original double-clicked word or triple-clicked line stays selected,
// including when a repeated or slightly moved pointer sample arrives.
func (c *textEditController) updateSelection() {
	t := c.view
	current := func() bool {
		return c.dragging && !t.owner.base().destroyed && !t.suspended &&
			IsEnabled(t.owner) && t.model == c.model && t.model.Revision() == c.revision
	}
	if !current() {
		c.Reset()
		return
	}
	position, ok := t.dragPosition()
	if !ok {
		return
	}
	if !current() {
		return
	}
	if t.touch != nil && t.touch.drag != nil {
		t.touch.move(position)
		return
	}
	if c.selectionUnit == textSelectCharacter {
		t.moveTo(position, true)
		return
	}
	anchor := c.selectionAnchor
	var rng TextRange
	if c.selectionUnit == textSelectLine {
		rng = t.logicalLineAt(position.Offset)
	} else if position.Offset >= anchor.Start && position.Offset <= anchor.End {
		rng = anchor
	} else {
		rng = t.wordAt(position.Offset)
	}
	if !current() {
		return
	}
	selection := TextSelection{Anchor: anchor.Start, Caret: max(anchor.End, rng.End)}
	if rng.Start < anchor.Start {
		selection = TextSelection{Anchor: anchor.End, Caret: rng.Start}
	}
	t.setSelection(selection, false, c.touchDrag == nil || t.singleLine)
	if current() && c.touchDrag != nil {
		t.revealDragEndpoint()
	}
}

func (c *textEditController) HandleEvent(ctx EventContext) {
	t := c.view
	if t.owner.base().destroyed || !IsEnabled(t.owner) {
		return
	}
	switch event := ctx.Event().(type) {
	case events.EditMenuEvent:
		if event.ID == 0 {
			for _, action := range standardEdits {
				if action.native == event.Command {
					t.runEditCommand(action.editor)
					ctx.StopPropagation()
					return
				}
			}
		}
		if t.touch != nil && t.touch.handleEditMenu(event) {
			ctx.StopPropagation()
		}
	case events.WheelEvent:
		if t.touch != nil {
			t.touch.hideToolbar()
		}
		c.resetClicks()
		// User browsing supersedes a pending keyboard reveal; the parent
		// ScrollView still receives and applies the wheel event normally.
		t.revealCaret = false
		t.anchorPending = false
	case events.KeyEvent:
		if event.EventType == events.KeyDown {
			t.endTouchSelection()
			c.resetClicks()
		}
		if event.EventType == events.KeyDown && t.editingKey(event) {
			event.PreventDefault()
			ctx.StopPropagation()
		} else if event.EventType == events.KeyDown && textInputKey(event) {
			// Reserve text for the focused editor, but allow the native text/IME
			// path to commit it. Capture handlers can explicitly override this.
			ctx.StopPropagation()
		} else {
			// X11 lookup can return printable text for Ctrl/Alt commands. Cancel
			// that default without stopping propagation to ancestor shortcuts.
			// Other platforms retain their native text-service behavior.
			mods := event.Modifiers & (events.ModifierControl | events.ModifierAlt)
			if event.EventType == events.KeyDown && runtime.GOOS == "linux" &&
				mods != 0 && mods != events.ModifierControl|events.ModifierAlt && event.Modifiers&events.ModifierAltGraph == 0 {
				event.PreventDefault()
			}
			return
		}
		if !t.owner.base().destroyed && !t.suspended {
			t.syncBlink(true) // Include navigation stopped at a document boundary.
		}
	case events.PointerEvent:
		point, ok := ctx.Position()
		if !ok {
			return
		}
		switch event.EventType {
		case events.PointerDown:
			if t.touch != nil && t.touch.drag != nil {
				return
			}
			if event.PointerType != events.PointerTypeTouch {
				t.endTouchSelection()
			}
			if !primaryPointer(event) {
				c.resetClicks()
				return
			}
			if gesture := JoinGesture(ctx); gesture != nil {
				c.gesture = gesture
				if event.PointerType == events.PointerTypeTouch {
					if t.touch != nil {
						t.touch.hideToolbar()
					}
					c.touchStart = event.Position
					gesture.claimAfter(500 * time.Millisecond)
					return
				}
				gesture.Claim()
				return
			}
			c.beginSelection(ctx, event, point)
		case events.PointerMove:
			if event.PointerType == events.PointerTypeTouch && c.gesture != nil && !c.longPress && gestureMoved(event.Position, c.touchStart, gestureTouchDistance) {
				c.gesture.Reject()
				return
			}
			if c.dragging {
				if gestureMoved(event.Position, c.lastPoint, gestureDefaultDistance) {
					c.resetClicks()
				}
				t.syncBlink(true)
				c.dragPoint = point
				if d := c.touchDrag; d != nil {
					d.move(t.ownerOrigin().child(point).point())
				}
				ctx.StopPropagation()
				c.updateSelection()
				if !t.owner.base().destroyed {
					t.syncAutoScroll()
				}
			}
		case events.PointerUp:
			if event.PointerType == events.PointerTypeTouch && c.gesture != nil {
				if c.longPress {
					c.touchDrag = nil
					c.longPress, c.dragging, c.gesture = false, false, nil
					t.showTouchSelection(true)
					t.syncAutoScroll()
					ctx.StopPropagation()
					return
				}
				if !touchTapEligible(ctx, c.touchStart) {
					c.gesture.Reject()
					return
				}
				c.gesture.Claim()
				return
			}
			if event.Button == events.PointerButtonLeft && c.dragging {
				c.gesture = nil
				c.dragging = false
				t.syncAutoScroll()
				ctx.StopPropagation()
			}
		}
	}
}

func textInputKey(event events.KeyEvent) bool {
	key := event.Key
	if key != events.KeySpace && !(key >= events.KeyA && key <= events.KeyBackquote) &&
		!(key >= events.KeyNumpad0 && key <= events.KeyNumpadDecimal) {
		return false
	}
	mods := event.Modifiers &^ events.ModifierShift
	// An X11 Level3 key may also contribute Alt or Control in its layout group.
	if mods&events.ModifierAltGraph != 0 {
		return mods&^(events.ModifierAltGraph|events.ModifierAlt|events.ModifierControl) == 0
	}
	// Ctrl+Alt can be native AltGr text. Preserve it at the text target rather
	// than guessing a keyboard layout or manufacturing a platform AltGr flag.
	return mods == 0 || mods == events.ModifierOption || mods == events.ModifierAltGraph || mods == events.ModifierControl|events.ModifierAlt
}

func textCommand(modifiers events.Modifiers) bool {
	return textCommandFor(runtime.GOOS, modifiers)
}

func textCommandFor(goos string, modifiers events.Modifiers) bool {
	primary, ok := ModPrimary.resolve(goos)
	return ok && modifiers&^events.ModifierShift == primary
}

func abs32(x float32) float32 {
	if x < 0 {
		return -x
	}
	return x
}

func (t *textEditor) hitText(point geometry.Point) textedit.Position {
	index := t.heights.At(point.Y + t.offset.Y - t.padding.Top)
	if p := t.paragraph(index); p != nil {
		rng := t.displayLineRange(index)
		origin := t.paragraphOrigin(index, p)
		pos := p.editGeometry(t.lineHeight).Hit(geometry.Point{X: point.X - origin.X, Y: point.Y - origin.Y})
		pos.Offset += rng.Start
		if composition := t.preedit; composition != nil {
			pos.Offset = composition.ModelOffset(pos.Offset, pos.Upstream)
		}
		return pos
	}
	return textedit.Position{Offset: t.selection.Caret, Upstream: t.caretUpstream}
}

func (t *textEditor) moveTo(pos textedit.Position, extend bool) {
	selection := t.selection
	selection.Caret = pos.Offset
	if !extend {
		selection.Anchor = pos.Offset
	}
	if selection != t.selection || pos.Upstream != t.caretUpstream {
		t.requestPanelReveal()
	}
	t.setSelection(selection, pos.Upstream, true)
}

func (t *textEditor) replaceSelection(text string, atomic bool) (TextEdit, bool) {
	if t.owner.base().destroyed || !IsEnabled(t.owner) || t.readOnly || t.suspended {
		return TextEdit{}, false
	}
	enabledRevision := t.owner.base().enabledRevision
	if !t.cancelPreedit(true) || !IsEnabled(t.owner) || t.owner.base().enabledRevision != enabledRevision {
		return TextEdit{}, false
	}
	if !t.normalizeEditingSelection() {
		return TextEdit{}, false
	}
	rng := t.selection.Range()
	return t.applyUserEdit(TextEdit{Range: rng, Text: text}, atomic, t.selection)
}

func (t *textEditor) filterUserEdit(edit TextEdit) (TextEdit, bool) {
	edit.Text = t.normalizeInput(edit.Text)
	if t.inputFilter == nil {
		return edit, true
	}
	model, epoch, revision, selection := t.model, t.mountEpoch, t.model.Revision(), t.selection
	inputRevision, enabledRevision := t.inputRevision, t.owner.base().enabledRevision
	focused := t.owner.Focused()
	in, err := textedit.NewInput(model, edit)
	if err != nil {
		return edit, false
	}
	text, accept := t.inputFilter(in)
	if !accept || t.owner.base().destroyed || t.suspended || !IsEnabled(t.owner) || t.readOnly || focused != t.owner.Focused() ||
		t.model != model || t.mountEpoch != epoch || model.Revision() != revision || t.selection != selection ||
		t.inputRevision != inputRevision || t.owner.base().enabledRevision != enabledRevision {
		return edit, false
	}
	edit.Text = t.normalizeInput(text)
	return edit, true
}

func (t *textEditor) applyUserEdit(edit TextEdit, atomic bool, selection TextSelection) (TextEdit, bool) {
	intent := t.panelEdit()
	if edit, accept := t.filterUserEdit(edit); accept {
		if edit.Range.Start == edit.Range.End && edit.Text == "" {
			return edit, true
		}
		applied := t.commitUserEdit(edit, atomic, selection)
		if applied {
			intent()
		}
		return edit, applied
	}
	return TextEdit{}, false
}

func (t *textEditor) commitUserEdit(edit TextEdit, atomic bool, selection TextSelection) bool {
	// Recomposition can replace a marked span different from the original
	// selection. Map the span through the edit but store the original for undo.
	model, epoch, before := t.model, t.mountEpoch, t.selection
	t.selection = selection
	revision, input, enabled := model.Revision(), t.inputRevision, t.owner.base().enabledRevision
	t.revealCaret = true
	err := model.Apply(edit, textedit.EditOptions{Atomic: atomic, Source: t.editOwner, Selection: &before})
	if err != nil {
		t.selection = before
		return false
	}
	// Signals may edit again, replace the model, unmount, or destroy the view.
	// The model change handler has already mapped the selection in order.
	if t.owner.base().destroyed || t.model != model || t.mountEpoch != epoch {
		return false
	}
	t.caretUpstream = false
	t.hasDesiredX = false
	t.revealCaret = true
	t.owner.RequestLayout()
	end := edit.Range.Start + len(edit.Text)
	return model.Revision() == revision+1 && t.selection == (TextSelection{Anchor: end, Caret: end}) &&
		t.inputRevision == input && t.owner.base().enabledRevision == enabled
}

func (t *textEditor) logicalAdjacent(offset int, forward bool) int {
	index := t.model.LineAt(offset)
	rng, _ := t.model.LineRange(index)
	if forward && offset == rng.End && offset < t.model.Len() {
		return offset + 1
	}
	if !forward && offset == rng.Start && offset > 0 {
		return offset - 1
	}
	if p := t.paragraph(index); p != nil {
		return rng.Start + p.geometryAt(t.lineHeight, offset-rng.Start).Adjacent(offset-rng.Start, forward)
	}
	return offset // Never guess a cluster boundary from rune counts.
}

func (t *textEditor) horizontal(right bool) textedit.Position {
	index := t.model.LineAt(t.selection.Caret)
	rng, _ := t.model.LineRange(index)
	pos := textedit.Position{Offset: t.selection.Caret - rng.Start, Upstream: t.caretUpstream}
	if p := t.paragraph(index); p != nil {
		if next, ok := p.geometryAt(t.lineHeight, pos.Offset).Visual(pos, right); ok {
			next.Offset += rng.Start
			return next
		}
	}
	if right && index+1 < t.model.LineCount() {
		return textedit.Position{Offset: rng.End + 1, Upstream: false}
	}
	if !right && index > 0 {
		return textedit.Position{Offset: rng.Start - 1, Upstream: true}
	}
	pos.Offset += rng.Start
	return pos
}

// Collapse toward the visual endpoint, not the smaller/larger byte offset.
// Endpoint affinity faces the selected text, so an embedded RTL run collapses
// onto that run's edge rather than the coincident boundary of surrounding LTR.
// Different paragraphs are ordered vertically; only a shared endpoint paragraph
// needs layout. Never walk or shape the intervening selected document.
func (t *textEditor) selectionEdge(right, word bool) textedit.Position {
	rng := t.selection.Range()
	first, last := textedit.Position{Offset: rng.Start, Upstream: false}, textedit.Position{Offset: rng.End, Upstream: true}
	index := t.model.LineAt(rng.Start)
	if !word && index == t.model.LineAt(rng.End) {
		if p := t.paragraph(index); p != nil {
			line, _ := t.model.LineRange(index)
			var ax, ay, bx, by float64
			if p.paged != nil {
				ga := p.paged.GeometryAt(first.Offset - line.Start)
				if ga == nil {
					if right {
						return last
					}
					return first
				}
				a := ga.Caret(textedit.Position{Offset: first.Offset - line.Start, Upstream: first.Upstream})
				ax, ay = ga.X+float64(a.X), ga.Y+float64(a.Y)
				gb := p.paged.GeometryAt(last.Offset - line.Start)
				if gb == nil {
					if right {
						return last
					}
					return first
				}
				b := gb.Caret(textedit.Position{Offset: last.Offset - line.Start, Upstream: last.Upstream})
				bx, by = gb.X+float64(b.X), gb.Y+float64(b.Y)
			} else {
				g := p.editGeometry(t.lineHeight)
				a := g.Caret(textedit.Position{Offset: first.Offset - line.Start, Upstream: first.Upstream})
				b := g.Caret(textedit.Position{Offset: last.Offset - line.Start, Upstream: last.Upstream})
				ax, ay, bx, by = float64(a.X), float64(a.Y), float64(b.X), float64(b.Y)
			}
			if ay > by || ay == by && ax > bx {
				first, last = last, first
			}
		}
	}
	if right {
		return last
	}
	return first
}

func (t *textEditor) vertical(down bool, page bool) textedit.Position {
	pos := textedit.Position{Offset: t.selection.Caret, Upstream: t.caretUpstream}
	rect, ok := t.caretRect()
	if !ok {
		return pos
	}
	if !t.hasDesiredX {
		t.desiredX, t.hasDesiredX = rect.X-t.padding.Left, true
	}
	if page {
		delta := max(rect.Height, t.viewport.Height)
		if !down {
			delta = -delta
		}
		point := geometry.Point{X: t.desiredX + t.padding.Left - t.offset.X, Y: rect.Y - t.offset.Y + delta + rect.Height/2}
		index := t.model.LineAt(pos.Offset)
		if p := t.paragraphs[index]; p != nil && p.paged != nil {
			if local, ok := t.viewportCaret(index, p); ok {
				point = geometry.Point{X: local.X, Y: local.Y + delta + local.Height/2}
			}
		}
		return t.hitText(point)
	}
	index := t.model.LineAt(pos.Offset)
	p := t.paragraph(index)
	if p == nil {
		return pos
	}
	if p.paged != nil {
		current, ok := t.viewportCaret(index, p)
		if !ok {
			return pos
		}
		delta := max(t.lineHeight, current.Height)
		if !down {
			delta = -delta
		}
		return t.hitText(geometry.Point{X: current.X, Y: current.Y + delta + current.Height/2})
	}
	return t.adjacentVisualLine(pos, down, t.desiredX, index, p)
}

// Use the line index rather than sampling just beyond the caret. The leading
// of an empty or mixed-font paragraph can extend beyond its caret rectangle.
func (t *textEditor) adjacentVisualLine(pos textedit.Position, down bool, x float32, index int, p *textParagraph) textedit.Position {
	rng, _ := t.model.LineRange(index)
	line := p.editGeometry(t.lineHeight).LineIndex(textedit.Position{Offset: pos.Offset - rng.Start, Upstream: pos.Upstream})
	if down {
		line++
	} else {
		line--
	}
	if line < 0 {
		if index == 0 {
			return pos
		}
		index--
		p = t.paragraph(index)
		if p == nil {
			return pos
		}
		line = p.editGeometry(t.lineHeight).LineCount() - 1
	} else if line >= p.editGeometry(t.lineHeight).LineCount() {
		if index+1 == t.model.LineCount() {
			return pos
		}
		index++
		p = t.paragraph(index)
		if p == nil {
			return pos
		}
		line = 0
	}
	rng, _ = t.model.LineRange(index)
	pos = p.editGeometry(t.lineHeight).HitLine(line, x)
	pos.Offset += rng.Start
	return pos
}

func (t *textEditor) lineEdge(end, document bool) textedit.Position {
	if document {
		if end {
			return textedit.Position{Offset: t.model.Len(), Upstream: true}
		}
		return textedit.Position{}
	}
	index := t.model.LineAt(t.selection.Caret)
	rng, _ := t.model.LineRange(index)
	if t.wrap == WrapNone && rng.End-rng.Start > 64*1024 {
		if end {
			return textedit.Position{Offset: rng.End, Upstream: true}
		}
		return textedit.Position{Offset: rng.Start}
	}
	p := t.paragraph(index)
	if p == nil {
		return textedit.Position{Offset: rng.Start, Upstream: false}
	}
	g := p.geometryAt(t.lineHeight, t.selection.Caret-rng.Start)
	i := g.LineIndex(textedit.Position{Offset: t.selection.Caret - rng.Start, Upstream: t.caretUpstream})
	pos := g.LineEdge(i, end)
	pos.Offset += rng.Start
	return pos
}

func (t *textEditor) editingKey(event events.KeyEvent) bool {
	if t.documentComposition() {
		switch event.Key {
		case events.KeyTab:
			// Let actual focus loss finish the composition. A shortcut or
			// a single tab stop can leave focus on this editor.
			if !t.acceptsTab || event.Modifiers&events.ModifierShift != 0 || textCommand(event.Modifiers) {
				return false
			}
			if !t.finishProvisional() {
				return true
			}
		case events.KeyArrowUp, events.KeyArrowDown, events.KeyPageUp, events.KeyPageDown:
			if t.singleLine {
				return false
			}
			fallthrough
		case events.KeyArrowLeft, events.KeyArrowRight, events.KeyHome, events.KeyEnd, events.KeyEnter, events.KeyNumpadEnter:
			if !t.finishProvisional() {
				return true
			}
		}
	}
	if t.preedit != nil && cancelsTextPreedit(event) {
		if !t.cancelPreedit(true) || event.Key == events.KeyEscape {
			return true
		}
	}
	if t.preedit == nil && (cancelsTextPreedit(event) || event.Key == events.KeyC && textCommand(event.Modifiers)) && !t.normalizeEditingSelection() {
		return true
	}
	shift := event.Modifiers&events.ModifierShift != 0
	command := textCommand(event.Modifiers)
	word := event.Modifiers&events.ModifierControl != 0
	if runtime.GOOS == "darwin" || runtime.GOOS == "ios" {
		word = event.Modifiers&events.ModifierOption != 0
	}
	if command {
		switch event.Key {
		case events.KeyA:
			t.runEditCommand(textSelectAll)
			return true
		case events.KeyC:
			t.runEditCommand(textCopy)
			return true
		case events.KeyX:
			t.runEditCommand(textCut)
			return true
		case events.KeyV:
			t.runEditCommand(textPaste)
			return true
		case events.KeyZ:
			if shift {
				t.runEditCommand(textRedo)
			} else {
				t.runEditCommand(textUndo)
			}
			return true
		case events.KeyY:
			t.runEditCommand(textRedo)
			return true
		}
	}
	if event.Key != events.KeyArrowUp && event.Key != events.KeyArrowDown && event.Key != events.KeyPageUp && event.Key != events.KeyPageDown {
		t.hasDesiredX = false
	}
	switch event.Key {
	case events.KeyEnter, events.KeyNumpadEnter:
		if t.singleLine {
			t.submitSignal.Emit()
			return true
		}
		t.replaceSelection("\n", true)
		return true
	case events.KeyTab:
		if t.acceptsTab && !shift && !command {
			t.replaceSelection("\t", false)
			return true
		}
		return false
	case events.KeyBackspace, events.KeyDelete:
		if t.readOnly {
			return true
		}
		rng := t.selection.Range()
		if rng.Start == rng.End {
			forward := event.Key == events.KeyDelete
			next := t.logicalAdjacent(rng.Start, forward)
			if word {
				next = t.wordAdjacent(rng.Start, forward)
			}
			if forward {
				rng.End = next
			} else {
				rng.Start = next
			}
		}
		if rng.Start != rng.End {
			t.applyUserEdit(TextEdit{Range: rng}, false, t.selection)
		}
		return true
	case events.KeyArrowLeft, events.KeyArrowRight:
		right := event.Key == events.KeyArrowRight
		var pos textedit.Position
		if !shift && t.selection.Anchor != t.selection.Caret {
			pos = t.selectionEdge(right, word)
		} else if word {
			pos = textedit.Position{Offset: t.wordAdjacent(t.selection.Caret, right), Upstream: false}
		} else {
			pos = t.horizontal(right)
		}
		t.moveTo(pos, shift)
		return true
	case events.KeyArrowUp, events.KeyArrowDown, events.KeyPageUp, events.KeyPageDown:
		if t.singleLine {
			return false
		}
		t.moveTo(t.vertical(event.Key == events.KeyArrowDown || event.Key == events.KeyPageDown, event.Key == events.KeyPageUp || event.Key == events.KeyPageDown), shift)
		return true
	case events.KeyHome, events.KeyEnd:
		t.moveTo(t.lineEdge(event.Key == events.KeyEnd, command), shift)
		return true
	}
	return false
}

// These are commands the platform input method did not consume, not guesses
// about which physical keys an IME should handle. Modifier-only keys preserve
// composition; an explicit editor command finishes its temporary projection.
func cancelsTextPreedit(event events.KeyEvent) bool {
	switch event.Key {
	case events.KeyEscape, events.KeyArrowLeft, events.KeyArrowRight, events.KeyArrowUp, events.KeyArrowDown,
		events.KeyHome, events.KeyEnd, events.KeyPageUp, events.KeyPageDown, events.KeyBackspace, events.KeyDelete,
		events.KeyEnter, events.KeyNumpadEnter, events.KeyTab:
		return true
	case events.KeyA, events.KeyX, events.KeyV, events.KeyZ, events.KeyY:
		return textCommand(event.Modifiers)
	}
	return false
}

func (t *textEditor) undo(redo bool) {
	model, epoch := t.model, t.mountEpoch
	if redo && !model.CanRedo() || !redo && !model.CanUndo() {
		return
	}
	intent := t.panelEdit()
	t.revealCaret = true
	var result textedit.HistoryResult
	if redo {
		result = model.RedoWithSelection()
	} else {
		result = model.UndoWithSelection()
	}
	if t.owner.base().destroyed || t.model != model || t.mountEpoch != epoch || !result.Applied || model.Revision() != result.Revision {
		return
	}
	intent()
	if result.Selection != nil {
		// Font/width may have changed since this history entry was created.
		t.setSelectionValue(*result.Selection)
	} else {
		t.revealCaret = true
		t.owner.RequestLayout()
	}
}

func (t *textEditor) copySelection(cut bool) {
	if t.obscured || App == nil || App.Clipboard() == nil {
		return
	}
	rng := t.selection.Range()
	if rng.Start == rng.End {
		return
	}
	text, err := t.model.Slice(rng)
	if err != nil {
		return
	}
	model, epoch, revision, selection := t.model, t.mountEpoch, t.model.Revision(), t.selection
	inputRevision := t.inputRevision
	intent := t.panelEdit()
	edit := TextEdit{Range: rng}
	if cut {
		var accept bool
		edit, accept = t.filterUserEdit(edit)
		if !accept {
			return
		}
	}
	if err := App.Clipboard().SetText(text); err != nil {
		return
	}
	if cut && !t.owner.base().destroyed && !t.suspended && IsEnabled(t.owner) && !t.readOnly &&
		t.model == model && t.mountEpoch == epoch && model.Revision() == revision && t.selection == selection && t.inputRevision == inputRevision {
		if t.commitUserEdit(edit, true, selection) {
			intent()
		}
	}
}

func (t *textEditor) paste() {
	if t.readOnly || !IsEnabled(t.owner) || App == nil || App.Clipboard() == nil {
		return
	}
	model, revision, selection, epoch := t.model, t.model.Revision(), t.selection, t.mountEpoch
	inputRevision := t.inputRevision
	t.pasteRevision++
	request := t.pasteRevision
	App.Clipboard().RequestText(func(text string, err error) {
		if err != nil || text == "" || t.owner.base().destroyed || t.suspended || !IsEnabled(t.owner) || t.readOnly ||
			t.model != model || model.Revision() != revision || t.selection != selection || t.mountEpoch != epoch ||
			t.inputRevision != inputRevision || request != t.pasteRevision {
			return
		}
		t.replaceSelection(text, true)
	})
}

func (t *textEditor) wordAt(offset int) TextRange {
	if t.obscured {
		return TextRange{End: t.model.Len()}
	}
	index := t.model.LineAt(offset)
	line, _ := t.model.LineRange(index)
	rng := t.model.WordAt(offset)
	if p := t.paragraph(index); p != nil {
		return TextRange{Start: line.Start + p.geometryAt(t.lineHeight, rng.Start-line.Start).Snap(rng.Start-line.Start, false), End: line.Start + p.geometryAt(t.lineHeight, rng.End-line.Start).Snap(rng.End-line.Start, true)}
	}
	return rng
}

func (t *textEditor) wordAdjacent(offset int, forward bool) int {
	if t.obscured {
		if forward {
			return t.model.Len()
		}
		return 0
	}
	if !forward {
		offset = t.logicalAdjacent(offset, false)
		return t.wordAt(offset).Start
	}
	rng := t.wordAt(offset)
	if rng.End == offset {
		return t.logicalAdjacent(offset, true)
	}
	// Skip adjacent whitespace, but not LF (paragraph navigation is separate).
	index := t.model.LineAt(offset)
	line, _ := t.model.LineRange(index)
	end := rng.End
	for end < line.End {
		last := min(line.End, end+4096)
		for !t.model.IsRuneBoundary(last) {
			last--
		}
		rest, _ := t.model.Slice(TextRange{Start: end, End: last})
		n := len(rest) - len(strings.TrimLeft(rest, " \t"))
		end += n
		if n < len(rest) {
			break
		}
	}
	if p := t.paragraph(index); p != nil {
		end = line.Start + p.geometryAt(t.lineHeight, end-line.Start).Snap(end-line.Start, true)
	}
	return end
}

// One optional layout per view, separate from document paragraphs and geometry.
// Text/font/wrap/width changes replace it; color changes reuse its geometry.
// It is created only when visible and released on configuration change/unmount.
type textPlaceholderLayout struct {
	layout      typography.TextLayout
	format      typography.TextFormat
	width       float32
	baseline    float32
	hasBaseline bool
}

func (t *textEditor) setPlaceholder(text string) {
	if t.singleLine {
		text = textedit.NormalizeSingleLine(text)
	} else {
		text = textedit.Normalize(text)
	}
	if t.owner.base().destroyed || t.placeholder == text {
		return
	}
	t.placeholder = text
	t.releasePlaceholder()
	t.owner.RequestPaint()
	t.owner.base().requestSemanticUpdate()
}

func (t *textEditor) releasePlaceholder() {
	old := t.placeholderLayout
	t.placeholderLayout = nil
	if old != nil {
		old.layout.Destroy()
	}
}

func (t *textEditor) showsPlaceholder() bool {
	return t.placeholder != "" && t.model.Len() == 0 && t.preedit == nil
}

func (t *textEditor) ensurePlaceholder() *textPlaceholderLayout {
	if !t.showsPlaceholder() || t.owner.base().destroyed || t.suspended || App == nil || App.Typography() == nil {
		return nil
	}
	format := t.format
	if c, ok := t.resolvedStyle("placeholder").ForegroundColor(); ok {
		format.TextColor = c
	}
	width := t.displayLayoutWidth(0)
	cached := t.placeholderLayout
	if cached != nil && (cached.format.Font != format.Font || cached.format.WrapMode != format.WrapMode ||
		cached.format.TextAlign != format.TextAlign || cached.format.TabWidth != format.TabWidth || cached.width != width) {
		t.releasePlaceholder()
		cached = nil
	}
	if cached == nil {
		text, epoch := t.placeholder, t.mountEpoch
		valid := func() bool {
			return !t.owner.base().destroyed && !t.suspended && t.mountEpoch == epoch &&
				t.placeholder == text && t.showsPlaceholder() && t.placeholderLayout == nil &&
				t.format.Font == format.Font && t.format.WrapMode == format.WrapMode
		}
		if !valid() {
			return nil
		}
		l, err := App.Typography().NewTextLayout(text, format, width, textInputMeasureExtent)
		if err != nil {
			return nil
		}
		if !valid() {
			l.Destroy()
			return nil
		}
		if format.WrapMode == WrapNone {
			natural, _ := l.MeasureSize()
			fitUnwrappedLayout(l, width, natural)
		}
		lines, _ := l.MeasureMetrics()
		if !valid() {
			l.Destroy()
			return nil
		}
		cached = &textPlaceholderLayout{layout: l, format: format, width: width}
		if len(lines) > 0 {
			cached.baseline, cached.hasBaseline = lines[0].Baseline, true
		}
		t.placeholderLayout = cached
	} else if !colors.Equal(cached.format.TextColor, format.TextColor) {
		cached.format.TextColor = format.TextColor
		c := format.TextColor
		if c == nil {
			c = typography.DefaultTextColor()
		}
		cached.layout.SetTextColor(0, len(t.placeholder), c)
		// Layout notifications are synchronous and may unmount/change the view.
		if t.placeholderLayout != cached || t.owner.base().destroyed || t.suspended || !t.showsPlaceholder() {
			return nil
		}
	}
	return cached
}

func (t *textEditor) paintPlaceholder(p Painter, scrollX, scrollY float64) {
	cached := t.ensurePlaceholder()
	if cached == nil {
		return
	}
	origin := geometry.Point{X: float32(float64(t.padding.Left) - scrollX), Y: float32(float64(t.padding.Top) - scrollY)}
	if cached.hasBaseline {
		if t.singleLine && t.hasBaseline {
			origin.Y += t.baseline - cached.baseline
		} else if paragraph := t.paragraphs[0]; !t.singleLine && paragraph != nil {
			origin.Y += paragraph.baseline - cached.baseline
		}
	}
	p.DrawTextLayout(origin, cached.layout)
}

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

// Some soft keyboards implement backspace by deleting only the last code
// point. Protect a whole grapheme only when the caret is at its trailing edge.
// Use source text so masking, shaping ligatures and layout availability cannot
// change the deletion range.
func (t *textEditor) imBackspaceStart(start, caret int) int {
	if start == 0 || start >= caret || caret-start > utf8.UTFMax {
		return start
	}
	last, err := t.model.Slice(TextRange{Start: start, End: caret})
	if err != nil || utf8.RuneCountInString(last) != 1 {
		return start
	}

	// One following rune is enough to check the break at the caret. Grow
	// the lookbehind only if the sampled prefix can affect segmentation.
	end := min(t.model.Len(), caret+utf8.UTFMax)
	for !t.model.IsRuneBoundary(end) {
		end--
	}
	for size := 64; ; size *= 2 {
		base := max(0, caret-size)
		for !t.model.IsRuneBoundary(base) {
			base++
		}
		text, err := t.model.Slice(TextRange{Start: base, End: end})
		if err != nil {
			return start
		}
		known := base == 0
		g := uniseg.NewGraphemes(text)
		for g.Next() {
			a, b := g.Positions()
			if base+b >= caret {
				if !known {
					break
				}
				if base+b == caret {
					return base + a
				}
				return start
			}
			// A ZWJ or a run of regional indicators may depend on text
			// preceding the window (UAX #29 GB11–GB13).
			r, _ := utf8.DecodeLastRuneInString(g.Str())
			if r != '\u200d' && !unicode.Is(unicode.Regional_Indicator, r) {
				known = true
			}
		}
	}
}

// Surrounding deletion may have two disjoint parts. Validate both before
// changing the model and publish one undo item, preserving the marked span.
func (t *textEditor) deleteIMSurrounding(req InputMethodDeleteRequest, current func() bool) bool {
	start, lo, hi, end := req.Before.Start, req.Before.End, req.After.Start, req.After.End
	p := t.preedit
	if p == nil && lo == hi && hi == end {
		start = t.imBackspaceStart(start, lo)
	}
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
