package gui

import (
	"math"
	"slices"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui/textedit"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/style"
)

// A touch session belongs to one focused editor. Only the editor stores the
// selection. The two modeless roots keep the grab targets outside its clip.
type touchTextSelection struct {
	editor              *textEditor
	toolbar             Popover
	nativeMenu          platform.WindowEditMenu
	menuID              uint64
	offered             platform.EditCommand
	scroll              geometry.Point
	available           geometry.Rectangle
	anchor, caret, drag *textSelectionHandle
	fixed               int
	insertion           bool
	origin              widgetOrigin
}

func (t *textEditor) endTouchSelection() {
	s := t.touch
	if s == nil {
		return
	}
	t.touch = nil
	s.hideToolbar()
	if s.drag != nil {
		s.drag = nil
		t.input.touchDrag = nil
		t.input.dragging = false
		t.syncAutoScroll()
		t.syncBlink(true)
	}
	for _, h := range []*textSelectionHandle{s.anchor, s.caret} {
		if h != nil {
			h.popup.Destroy()
		}
	}
}

func (t *textEditor) showTouchSelection(menu bool) {
	if !t.interactive() || t.preedit != nil {
		return
	}
	if t.touch == nil {
		t.touch = &touchTextSelection{editor: t}
	}
	s := t.touch
	s.refresh()
	if menu {
		s.showToolbar(0)
	}
}

// ownerOrigin includes the parent popup's displacement for nested editors.
func (t *textEditor) ownerOrigin() widgetOrigin {
	o := widgetCoordinates(t.owner)
	if parent, ok := t.owner.Root().(*popover); ok {
		o.x += float64(parent.requestedPosition.X)
		o.y += float64(parent.requestedPosition.Y)
	}
	return o
}

func (t *textEditor) selectionEndpoint(offset int, upstream bool) (geometry.Rectangle, bool) {
	index := t.displayLineAt(offset)
	c, ok := t.documentPosition(index, t.paragraphs[index], textedit.Position{Offset: offset, Upstream: upstream})
	if !ok {
		return geometry.Rectangle{}, false
	}
	r := c.rect(float64(t.offset.X), float64(t.offset.Y))
	bounds := geometry.Rect(t.padding.Left, t.padding.Top, t.viewport.Width-t.horizontalPadding(), t.viewport.Height-t.verticalPadding())
	return r, !emptyRect(bounds.Intersect(r))
}

func (s *touchTextSelection) refresh() {
	t := s.editor
	if t.touch != s || !t.interactive() {
		return
	}
	origin := t.ownerOrigin()
	area := s.area()
	if s.origin != origin || s.scroll != t.offset || area != s.available {
		s.hideToolbar()
	}
	s.available = area
	s.scroll = t.offset
	s.origin = origin
	selection := t.selection
	collapsed := selection.Anchor == selection.Caret
	a, va := t.selectionEndpoint(selection.Anchor, selection.Anchor > selection.Caret)
	b, vb := t.selectionEndpoint(selection.Caret, selection.Caret > selection.Anchor || collapsed && t.caretUpstream)
	left := selection.Anchor < selection.Caret
	if va && vb && a.Y == b.Y {
		left = a.X < b.X
	}
	side := float32(1)
	if left {
		side = -1
	}
	s.place(&s.anchor, a, va && !collapsed, side)
	if collapsed {
		side = 0
	}
	s.place(&s.caret, b, vb, -side)
}

const (
	handleSize float32 = 44
	handleDrop float32 = 22
)

// The drop may extend past the document viewport. Only the host's usable
// bottom limits its tip. Return that limit in the editor's local DIP.
func (s *touchTextSelection) tipLimit() float32 {
	bottom := s.area().RightBottom()
	bottom.Y -= handleDrop * anchorPopoverScale(s.editor.owner)
	return s.editor.ownerOrigin().localPoint(bottom).Y
}

// On tap or release, scroll only the part of the drop that would be clipped
// by the host. A handle can overlap adjacent controls outside a ScrollView.
func (s *touchTextSelection) makeRoom() {
	t := s.editor
	root, ok := t.owner.Root().(interface {
		EventTarget
		rootState() *rootBase
	})
	if !ok || t.singleLine || t.touch != s {
		return
	}
	state := root.rootState()
	revision := state.panelReveal.revision
	visitFocusScrolls(root, t.owner, func(sv *ScrollView) bool {
		if t.touch != s || state.panelReveal.revision != revision || !sv.canRevealNow() {
			return false
		}
		r, ok := t.selectionEndpoint(t.selection.Caret, t.caretUpstream)
		area := t.visibleTextRect(state)
		if !ok || emptyRect(area) || emptyRect(area.Intersect(r)) {
			return false
		}
		extra := r.Y + r.Height - s.tipLimit()
		if extra <= 0 || r.Y-extra < area.Y {
			return false
		}
		factor := widgetCoordinates(t.owner).factor() / widgetCoordinates(sv.viewport).factor()
		sv.revealNow(geometry.Rect(sv.scrollX, sv.scrollY+float32(float64(extra)*factor), sv.contentAreaSize().Width, sv.contentAreaSize().Height))
		return true
	})
}

type textSelectionHandle struct {
	WidgetBase
	popup    *popover
	session  *touchTextSelection
	endpoint geometry.Rectangle
	side     float32
}

// Touch controls use a transparent, undecorated surface. Nested popovers
// must use their parent's backing, including on desktop touch screens.
func (s *touchTextSelection) newSurface() *popover {
	owner := s.editor.owner
	mode := PopoverPresentationOverlay
	if _, nested := owner.Root().(*popover); nested {
		mode = PopoverPresentationAuto
	}
	p := NewPopover(owner, &PopoverOptions{Presentation: mode, Transparent: true}).(*popover)
	p.ConnectOwnerFocus(func(focused bool) {
		if !focused && s.editor.touch == s {
			s.editor.endTouchSelection()
		}
	})
	return p
}

func (s *touchTextSelection) area() geometry.Rectangle {
	state := surfaceCore(s.editor.owner.Surface())
	if state == nil || state.destroyed {
		return geometry.Rectangle{}
	}
	if state.safeAreaValid {
		return state.safeArea
	}
	return geometry.Rect(0, 0, state.width, state.height)
}

// Slide the hit area independently of its visual tip at the screen edges.
func (s *touchTextSelection) offsetFor(point geometry.Point, size geometry.Size) geometry.Point {
	area := s.available
	point.X = max(area.X, min(point.X, area.X+area.Width-size.Width))
	point.Y = max(area.Y, min(point.Y, area.Y+area.Height-size.Height))
	return s.origin.localPoint(point)
}

func (s *touchTextSelection) place(slot **textSelectionHandle, r geometry.Rectangle, visible bool, side float32) {
	t := s.editor
	if t.touch != s {
		return
	}
	root, ok := t.owner.Root().(interface{ rootState() *rootBase })
	if !ok {
		return
	}
	if !visible || emptyRect(r.Intersect(t.visibleTextRect(root.rootState()))) || emptyRect(s.origin.rect(r).Intersect(s.available)) {
		if h := *slot; h != nil && h != s.drag && h.popup.Visible() {
			h.popup.Hide()
		}
		return
	}
	if *slot == nil {
		h := &textSelectionHandle{session: s}
		*slot = h
		h.SetName("text-selection-handle")
		h.SetMinSize(geometry.Size{Width: handleSize, Height: handleSize})
		h.popup = s.newSurface()
		h.popup.SetWidget(h)
		drag := NewDragEventController()
		drag.SetThreshold(0)
		drag.ConnectBegin(h.begin)
		drag.ConnectUpdate(h.update)
		drag.ConnectEnd(func(EventContext, DragInfo) { h.finish(true) })
		drag.ConnectCanceled(func(GestureCancelReason) { h.finish(false) })
		h.AddEventController(drag)
	}
	h := *slot
	if h.endpoint != r || h.side != side {
		h.endpoint, h.side = r, side
		h.RequestPaint()
	}
	scale := anchorPopoverScale(t.owner)
	tip := geometry.Point{X: handleSize/2 - side*11, Y: 3}
	point := s.origin.child(h.anchorPoint()).point().Add(tip.Scale(-scale))
	h.popup.SetOffset(s.offsetFor(point, geometry.Size{Width: handleSize * scale, Height: handleSize * scale}))
	if !h.popup.Visible() {
		if err := h.popup.Show(); err != nil {
			return
		}
	}
}

// The insertion handle meets the painted stroke. Range handles point
// to the two boundaries of the highlighted text.
func (h *textSelectionHandle) anchorPoint() geometry.Point {
	tip := h.endpoint.LeftBottom()
	if h.side == 0 {
		tip.X, _ = h.session.editor.caretStroke(h.endpoint)
	}
	return tip
}

func (h *textSelectionHandle) Paint(p Painter) {
	t := h.session.editor
	if t.touch != h.session {
		return
	}
	brush, ok := t.caretColor()
	if !ok {
		return
	}
	// Account for safe-area sliding and the popover's actual content origin.
	owner := h.session.origin.child(h.anchorPoint()).point()
	tip := widgetCoordinates(h).localPoint(h.popup.fromOwner(owner))
	p.FillPath(selectionHandlePath(tip, h.side, h.Rect().Size), brush)
}

// Orient a downward 18 by 22 DIP drop about its tip. The shoulders and the
// circular base share tangents. Only the attachment point has a corner.
func selectionHandlePath(tip geometry.Point, side float32, size geometry.Size) graphics.Path {
	const radius = 9
	const diagonal = math.Sqrt2 / 2
	if tip.X < radius {
		side = 1
	} else if size.Width-tip.X < radius {
		side = -1
	} else if side < 0 && tip.X < 2*radius+1 || side > 0 && size.Width-tip.X < 2*radius+1 {
		// Prefer a vertical drop to crossing the other handle on a short range.
		side = 0
	}
	dx, dy := float32(0), float32(1)
	if side != 0 {
		dx, dy = side*diagonal, diagonal
	}
	point := func(x, y float32) geometry.Point {
		return geometry.Point{X: tip.X + x*dy + y*dx, Y: tip.Y - x*dx + y*dy}
	}
	path := graphics.Path{}.Grow(34).MoveTo(tip.X, tip.Y)
	curve := func(x1, y1, x2, y2, x, y float32) {
		a, b, end := point(x1, y1), point(x2, y2), point(x, y)
		path = path.BezierTo(a.X, a.Y, b.X, b.Y, end.X, end.Y)
	}
	curve(3, 3, 9, 8, 9, 13)
	curve(9, 18, 5, handleDrop, 0, handleDrop)
	curve(-5, handleDrop, -9, 18, -9, 13)
	curve(-9, 8, -3, 3, 0, 0)
	return path.Close()
}

func (h *textSelectionHandle) ownerPoint(info DragInfo) geometry.Point {
	return h.popup.toOwner(widgetCoordinates(h).child(info.Position).point())
}

func (h *textSelectionHandle) begin(_ EventContext, info DragInfo) {
	s := h.session
	t := s.editor
	c := t.input
	if t.touch != s || s.drag != nil || c.gesture != nil || !t.interactive() {
		return
	}
	s.hideToolbar()
	s.drag = h
	t.syncBlink(true)
	s.fixed = t.selection.Anchor
	s.insertion = t.selection.Anchor == t.selection.Caret
	if h == s.anchor {
		s.fixed = t.selection.Caret
	}
	c.dragPoint = h.endpoint.Center()
	c.beginTouchDrag(h.ownerPoint(info))
	c.model, c.revision, c.dragging = t.model, t.model.Revision(), true
	c.resetClicks()
}

func (h *textSelectionHandle) update(_ EventContext, info DragInfo) {
	s := h.session
	t := s.editor
	if t.touch != s || s.drag != h {
		return
	}
	t.input.touchDrag.move(h.ownerPoint(info))
	t.input.updateSelection()
	if t.touch == s {
		t.syncAutoScroll()
	}
}

func (h *textSelectionHandle) finish(show bool) {
	s := h.session
	t := s.editor
	if t.touch != s || s.drag != h {
		return
	}
	if show {
		t.revealDragEndpoint()
		if d := t.input.touchDrag; d != nil && d.direction != (geometry.Point{}) {
			s.makeRoom()
		}
		if t.touch != s || s.drag != h {
			return
		}
	}
	s.drag = nil
	t.input.touchDrag = nil
	t.syncBlink(true)
	t.input.dragging = false
	t.syncAutoScroll()
	s.refresh()
	if show {
		s.showToolbar(0)
	}
}

func (s *touchTextSelection) move(pos textedit.Position) {
	if s.drag == s.anchor {
		s.anchor, s.caret = s.caret, s.anchor
	}
	fixed := s.fixed
	if s.insertion {
		fixed = pos.Offset
	}
	t := s.editor
	// A touch drag controls the document offset itself. Revealing the same
	// caret through ordinary keyboard navigation would scroll a second time.
	t.setSelection(TextSelection{Anchor: fixed, Caret: pos.Offset}, pos.Upstream, t.singleLine)
	if t.touch == s {
		t.revealDragEndpoint()
		s.refresh()
	}
}

func (s *touchTextSelection) hideToolbar() {
	if menu := s.nativeMenu; menu != nil {
		id := s.menuID
		s.nativeMenu, s.menuID, s.offered = nil, 0, 0
		menu.HideEditMenu(id)
	}
	if p := s.toolbar; p != nil {
		s.toolbar = nil
		p.Destroy()
	}
}

func (t *textEditor) touchCommands() []textEditCommand {
	var commands []textEditCommand
	hasClipboard := clipboardAvailable()
	for _, action := range standardEdits {
		command := action.editor
		if command == textSelectAll && t.selection.Range() == (TextRange{End: t.model.Len()}) {
			continue
		}
		if command != textSelectAll && !hasClipboard {
			continue
		}
		if t.canEditCommand(command) {
			commands = append(commands, command)
		}
	}
	return commands
}

func toolbarButton(text string, activate func()) *Button {
	b := NewButton()
	b.SetFocusable(false)
	b.SetFocusOnPointer(false)
	b.SetStyleName("selection-toolbar-action")
	label := NewLabel(text)
	label.SetStyleName(styleNameMenuItemText)
	b.SetChild(label)
	b.SetPadding(geometry.Insets{Left: 10, Right: 10})
	b.SetMinSize(geometry.Size{Width: 44, Height: 44})
	b.ConnectClicked(activate)
	return b
}

func (s *touchTextSelection) execute(command textEditCommand) {
	t := s.editor
	if t.touch != s || !t.interactive() {
		return
	}
	model, epoch := t.model, t.mountEpoch
	t.endTouchSelection()
	if model != t.model || epoch != t.mountEpoch || !t.interactive() {
		return
	}
	t.runEditCommand(command)
	if command == textSelectAll && model == t.model && epoch == t.mountEpoch && t.selection == (TextSelection{Caret: model.Len()}) {
		t.showTouchSelection(true)
	}
}

// Buttons own input, accessibility and labels. The row paints the shared
// contour so the first and last pressed backgrounds meet its rounded ends.
type selectionToolbar struct {
	WidgetBase
	padding geometry.Insets
}

func (row *selectionToolbar) Snapshot() WidgetInfo {
	info := row.WidgetBase.Snapshot()
	info.Role = RoleHBox
	return info
}

func (row *selectionToolbar) Paint(p Painter) {
	pad := row.padding
	body := p.SnapRect(geometry.Rectangle{Size: row.Rect().Size}.Insets(pad.Left, pad.Top, pad.Right, pad.Bottom))
	surface := WidgetStyle(row, "selection-toolbar", style.PartDefault)
	radius, _ := surface.CornerRadius()
	radius = radius.Normalize(body.Size)
	if shadow, ok := surface.Shadow(); ok && shadow.Color != nil {
		p.DrawBoxShadow(body, radius, graphics.BoxShadow{Color: graphics.ColorOf(shadow.Color), Offset: shadow.Offset, BlurRadius: shadow.BlurRadius, SpreadRadius: shadow.SpreadRadius})
	}
	paintStyledBackground(p, body, surface, radius, geometry.Insets{})
	for _, b := range row.Children() {
		if !b.Visible() || b.State()&(style.Pressed|style.Hovered) == 0 {
			continue
		}
		r := p.SnapRect(b.Rect())
		corners := radius
		if r.X > body.X {
			corners.TopLeft, corners.BottomLeft = 0, 0
		}
		if r.X+r.Width < body.X+body.Width {
			corners.TopRight, corners.BottomRight = 0, 0
		}
		active := ResolveWidgetStyle(b, styleNameMenuItem, style.PartDefault, b.State())
		paintStyledBackground(p, r, active, corners, geometry.Insets{})
	}
}

// Keep the toolbar on one row. If the translated labels don't fit, reserve
// a trailing button that cycles through the remaining commands.
func (s *touchTextSelection) toolbarPage(commands []textEditCommand, start int, width float32) *selectionToolbar {
	row := new(selectionToolbar)
	row.SetName("text-selection-toolbar")
	linear := layout.NewLinearLayout(layout.DirectionHorizontal)
	linear.CrossAlign = layout.CrossStretch
	row.SetLayoutManager(linear)
	surface := WidgetStyle(row, "selection-toolbar", style.PartDefault)
	shadow, _ := surface.Shadow()
	radius, _ := surface.CornerRadius()
	pad := popoverShadowInsets(geometry.Size{Width: width, Height: 44}, radius.Max(), shadow)
	row.padding = geometry.Insets{Left: pad.left, Top: pad.top, Right: pad.right, Bottom: pad.bottom}
	linear.Padding = row.padding
	buttons := make([]*Button, len(commands))
	var total float32
	for i, command := range commands {
		b := toolbarButton(command.menuLabel(), func() { s.execute(command) })
		buttons[i] = b
		row.WidgetBase.AddChild(row, b)
		total += measureWidget(b, layout.Unbounded()).Size.Width
	}
	width -= row.padding.Left + row.padding.Right
	end := start
	if total > width {
		more := toolbarButton("…", func() { s.showToolbar(end % len(commands)) })
		more.SetMaxSize(geometry.Size{Width: max(1, width/2)})
		width -= measureWidget(more, layout.Unbounded()).Size.Width
		for end < len(commands) {
			w := measureWidget(buttons[end], layout.Unbounded()).Size.Width
			if w > width && end > start {
				break
			}
			if w > width {
				buttons[end].SetMaxSize(geometry.Size{Width: max(1, width)})
			}
			width -= w
			end++
		}
		// Keep measured labels mounted even on hidden pages so unmount
		// releases their native layouts.
		for i, b := range buttons {
			b.SetVisible(i >= start && i < end)
		}
		row.WidgetBase.AddChild(row, more)
	}
	return row
}

var standardEdits = [...]struct {
	native platform.EditCommand
	editor textEditCommand
}{
	{platform.EditCut, textCut},
	{platform.EditCopy, textCopy},
	{platform.EditPaste, textPaste},
	{platform.EditSelectAll, textSelectAll},
}

// Native commands arrive on the focused window's normal event path. A nested
// popover has its own focus root and keeps its local toolbar.
func (s *touchTextSelection) showEditMenu(commands []textEditCommand, first, last geometry.Rectangle) bool {
	w := surfaceCore(s.editor.owner.Root())
	if w == nil || w.destroyed || w.modalTarget != nil {
		return false
	}
	menu, ok := w.platformWindow.(platform.WindowEditMenu)
	if !ok {
		return false
	}
	var offered platform.EditCommand
	for _, action := range standardEdits {
		if slices.Contains(commands, action.editor) {
			offered |= action.native
		}
	}
	x, y := min(first.X, last.X), min(first.Y, last.Y)
	anchor := geometry.Rect(x, y, max(first.X+first.Width, last.X+last.Width)-x, max(first.Y+first.Height, last.Y+last.Height)-y)
	w.editMenuID++
	id := w.editMenuID
	s.nativeMenu, s.menuID, s.offered = menu, id, offered
	err := menu.ShowEditMenu(platform.EditMenu{ID: id, Commands: offered, Anchor: anchor})
	if err == nil || s.menuID != id || s.editor.touch != s {
		return true
	}
	s.nativeMenu, s.menuID, s.offered = nil, 0, 0
	return false
}

func (s *touchTextSelection) handleEditMenu(e events.EditMenuEvent) bool {
	if s.nativeMenu == nil || e.ID != s.menuID {
		return false
	}
	offered := s.offered
	s.nativeMenu, s.menuID, s.offered = nil, 0, 0
	for _, action := range standardEdits {
		if e.Command == action.native && offered&action.native != 0 {
			s.execute(action.editor)
			break
		}
	}
	return true
}

func (s *touchTextSelection) showToolbar(start int) {
	t := s.editor
	if t.touch != s || !t.interactive() || s.drag != nil {
		return
	}
	commands := t.touchCommands()
	if start >= len(commands) {
		return
	}
	area := s.available
	if emptyRect(area) {
		return
	}
	var first, last geometry.Rectangle
	for _, h := range []*textSelectionHandle{s.anchor, s.caret} {
		if h == nil || !h.popup.Visible() {
			continue
		}
		rect := s.origin.rect(h.endpoint)
		if emptyRect(first) {
			first = rect
		}
		last = rect
	}
	if emptyRect(first) {
		return
	}
	if start == 0 && s.toolbar == nil && s.showEditMenu(commands, first, last) {
		return
	}
	scale := anchorPopoverScale(t.owner)
	if scale <= 0 || !finitePopup(scale) {
		return
	}
	row := s.toolbarPage(commands, start, area.Width/scale)
	size := measureWidget(row, layout.Unbounded()).Size.Scale(scale)
	x := (first.X + last.X - size.Width) / 2
	y := min(first.Y, last.Y) - size.Height - 8*scale
	if y < area.Y {
		y = max(first.Y+first.Height, last.Y+last.Height) + (handleSize+4)*scale
	}
	if s.toolbar == nil {
		p := s.newSurface()
		s.toolbar = p
		p.ConnectOutsidePress(func(events.PointerEvent) { s.hideToolbar() })
	}
	p := s.toolbar
	p.SetWidget(row)
	p.SetOffset(s.offsetFor(geometry.Point{X: x, Y: y}, size))
	if err := p.Show(); err != nil && s.toolbar == p {
		s.hideToolbar()
	}
}

// Keep the finger in owner DIP across scrolling and moving handle popovers.
// The grab offset belongs to the editor and is used only for text hit testing.
type textTouchDrag struct {
	root                     *rootBase
	pointer, grab, direction geometry.Point
	edge                     geometry.Point
	visible                  geometry.Rectangle
	last                     time.Time
}

func (c *textEditController) beginTouchDrag(pointer geometry.Point) {
	t := c.view
	root := t.owner.Root().(interface{ rootState() *rootBase }).rootState()
	root.panelReveal.cancel()
	t.revealCaret = false
	c.touchDrag = &textTouchDrag{root: root, pointer: pointer, grab: c.dragPoint.Add(t.ownerOrigin().localPoint(pointer).Scale(-1))}
}

func (d *textTouchDrag) move(p geometry.Point) {
	if p.X != d.pointer.X {
		d.direction.X = p.X - d.pointer.X
	}
	if p.Y != d.pointer.Y {
		d.direction.Y = p.Y - d.pointer.Y
	}
	d.pointer = p
}

// A later application scroll wins even if it requested the current offset.
// Keep the grab alive, but require another pointer movement to start scrolling.
func (t *textEditor) cancelDragScroll() {
	if d := t.input.touchDrag; d != nil {
		d.direction = geometry.Point{}
		d.edge = geometry.Point{}
		t.stopAutoScroll()
	}
}

func (t *textEditor) refreshDragAfterLayout() {
	d := t.input.touchDrag
	if d == nil || d.direction == (geometry.Point{}) || t.singleLine || !t.interactive() {
		return
	}
	area := t.ownerOrigin().rect(t.visibleTextRect(d.root))
	if emptyRect(area) {
		t.cancelDragScroll()
		return
	}
	if area != d.visible {
		t.input.updateSelection()
		if t.input.touchDrag == d {
			t.syncAutoScroll()
		}
	}
}

func touchDragBounds(b *rootBase) geometry.Rectangle {
	area := geometry.Rect(0, 0, b.width, b.height)
	if b.safeAreaValid {
		area = area.Intersect(b.safeArea)
	}
	return area
}

// The layout viewport remains unchanged. Only hit testing and edge detection
// use the intersection of the text area and the committed ancestor clips.
func (t *textEditor) visibleTextRect(b *rootBase) geometry.Rectangle {
	o, clip, _ := allocatedWidgetClips(t.owner, touchDragBounds(b), nil)
	if emptyRect(clip) {
		return geometry.Rectangle{}
	}
	local := geometry.Rectangle{Pos: o.localPoint(clip.Pos), Size: unscaleSize(clip.Size, float32(o.factor()))}
	return local.Intersect((geometry.Rectangle{Size: t.viewport}).Insets(t.padding.Left, t.padding.Top, t.padding.Right, t.padding.Bottom))
}

// Prefer a fully visible row to a clipped first/last row. Use actual caret
// geometry so wrapped lines and variable height glyphs need no estimates.
func (t *textEditor) dragPosition() (textedit.Position, bool) {
	d := t.input.touchDrag
	if d != nil {
		t.input.dragPoint = t.ownerOrigin().localPoint(d.pointer).Add(d.grab)
	}
	if d == nil || t.singleLine {
		return t.hitText(t.dragSelectionPoint()), true
	}
	area := t.visibleTextRect(d.root)
	if emptyRect(area) {
		return textedit.Position{}, false
	}
	d.visible = t.ownerOrigin().rect(area)
	point := t.input.dragPoint
	end := area.RightBottom()
	// At a window edge there is no room to move the finger beyond the
	// handle. Let the last visible line become reachable as the finger
	// reaches the edge, even when the grab is below the insertion point.
	finger := t.ownerOrigin().localPoint(d.pointer)
	if d.direction.Y != 0 && d.grab.Y < 0 {
		point.Y -= d.grab.Y * edgeFraction(end.Y-finger.Y, area.Height)
	} else if d.direction.Y != 0 && d.grab.Y > 0 {
		point.Y -= d.grab.Y * edgeFraction(finger.Y-area.Y, area.Height)
	}
	// Keep edge detection at the finger, but aim at a complete line with
	// room for its drop. At the document end the last line stays reachable
	// even when no ancestor can make space below it.
	if s := t.touch; s != nil && t.offset.Y < scrollExtent(t.contentSize().Height, t.viewport.Height) {
		if limit := s.tipLimit(); limit >= area.Y+t.lineHeight {
			end.Y = min(end.Y, limit)
		}
	}
	point.X = max(area.X, min(point.X, end.X-1))
	point.Y = max(area.Y, min(point.Y, end.Y-1))
	pos := t.hitText(point)
	r, ok := t.selectionEndpoint(pos.Offset, pos.Upstream)
	if !ok || r.Height >= area.Height || r.Y >= area.Y && r.Y+r.Height <= end.Y {
		return pos, true
	}
	index := t.displayLineAt(pos.Offset)
	p := t.paragraphs[index]
	if p == nil {
		return pos, true
	}
	down := r.Y < area.Y
	var next textedit.Position
	if p.paged != nil {
		delta := max(t.lineHeight, r.Height)
		if !down {
			delta = -delta
		}
		next = t.hitText(geometry.Point{X: point.X, Y: r.Center().Y + delta})
	} else {
		next = t.adjacentVisualLine(pos, down, point.X+t.offset.X-t.padding.Left, index, p)
	}
	if row, ok := t.selectionEndpoint(next.Offset, next.Upstream); ok && row.Y >= area.Y && row.Y+row.Height <= end.Y {
		return next, true
	}
	return pos, true
}

// Recheck the moving endpoint after a word selection, a resize or a local
// obstruction. Do not pull the fixed end of a long selection into view.
func (t *textEditor) revealDragEndpoint() {
	d := t.input.touchDrag
	host, ok := t.owner.Root().(EventTarget)
	if d == nil || !ok || t.singleLine || d.direction == (geometry.Point{}) {
		return
	}
	area := t.visibleTextRect(d.root)
	if emptyRect(area) {
		return
	}
	visitFocusScrolls(host, t.owner, func(sv *ScrollView) bool {
		if t.input.touchDrag != d || d.direction == (geometry.Point{}) || !sv.canRevealNow() {
			return false
		}
		pos := t.displayCaret()
		i := t.displayLineAt(pos.Offset)
		r, ok := t.viewportCaret(i, t.paragraphs[i])
		if !ok || r.Height > area.Height {
			return false
		}
		if len(d.root.panelOcclusion) == 0 && r.X >= area.X && r.Y >= area.Y && r.X+r.Width <= area.X+area.Width && r.Y+r.Height <= area.Y+area.Height {
			return false
		}
		bounds := widgetCoordinates(t.owner).rect(r)
		target := sv.focusContentRect(bounds)
		sv.revealNow(sv.panelRevealRect(target, d.root.panelOcclusion))
		return true
	})
}

func edgeFraction(distance, size float32) float32 {
	zone := min(float32(24), size/4)
	if zone <= 0 {
		return 0
	}
	return 1 - min(float32(1), max(float32(0), distance/zone))
}

// Return nominal lines per second. Distances are in window DIP, positive
// inside the text area. A normal edge leaves 96 DIP for pulling farther.
func touchEdgeRate(distance, size, room float32) float32 {
	inside := edgeFraction(distance, size)
	if inside == 0 {
		return 0
	}
	// Compress the outside ramp down to 24 DIP. When even that much
	// travel is unavailable, ease the missing part into the inner zone.
	const minTravel, fullTravel = 24, 96
	room = min(fullTravel, max(0, room))
	travel := max(0, -distance) + max(0, minTravel-room)*inside*inside*inside
	pull := min(fullTravel, travel*fullTravel/max(minTravel, room))
	// 0..3 lines/s inside, then 5 at 16 DIP and 20 at 96 DIP.
	return 3*inside + min(pull, 16)/8 + max(0, pull-16)*3/16
}

// Enter an edge only when approaching it. Once active, distance alone
// controls velocity until the finger leaves, even with small reversals.
func touchEdgeSpeed(p, direction, start, size, low, high float32, edge *float32) float32 {
	previous := *edge
	*edge = 0
	if rate := touchEdgeRate(p-start, size, start-low); rate > 0 && (previous < 0 || direction < 0) {
		*edge = -1
		return -rate
	}
	if rate := touchEdgeRate(start+size-p, size, high-(start+size)); rate > 0 && (previous > 0 || direction > 0) {
		*edge = 1
		return rate
	}
	return 0
}

func (t *textEditor) touchDelta(d *textTouchDrag, elapsed time.Duration) geometry.Point {
	// Keep the finger travel independent of Zoom. The resulting scroll
	// distance still belongs to the document's local coordinate system.
	area := widgetCoordinates(t.owner).rect(t.visibleTextRect(d.root))
	bounds := touchDragBounds(d.root)
	p := d.pointer
	if parent, ok := t.owner.Root().(*popover); ok {
		p = parent.fromOwner(p)
	}
	step := min(40, t.lineHeight) * float32(elapsed.Seconds())
	return geometry.Point{
		X: touchEdgeSpeed(p.X, d.direction.X, area.X, area.Width, bounds.X, bounds.X+bounds.Width, &d.edge.X) * step,
		Y: touchEdgeSpeed(p.Y, d.direction.Y, area.Y, area.Height, bounds.Y, bounds.Y+bounds.Height, &d.edge.Y) * step,
	}
}

// A viewport containing a Zoom still hosts the document itself. Other
// ancestors can only uncover the portion of the editor they clipped.
func (t *textEditor) documentHost(sv *ScrollView) bool {
	content := sv.content
	for {
		z, ok := content.(*Zoom)
		if !ok {
			return content == t.owner
		}
		content = z.liveChild()
	}
}

// A zero interval probes the scroll direction without moving a viewport.
// Carry only unconsumed distance, in window DIP, to the next viewport.
func (t *textEditor) scrollTouchDrag(d *textTouchDrag, elapsed time.Duration) bool {
	apply := elapsed > 0
	if !apply {
		elapsed = time.Second / 60
	}
	delta := t.touchDelta(d, elapsed)
	host, ok := t.owner.Root().(EventTarget)
	if !ok || delta == (geometry.Point{}) {
		return false
	}
	scale := float32(widgetCoordinates(t.owner).factor())
	remaining := delta.Scale(scale)
	bounds := t.owner.base().windowRect()
	// Only the document's trailing padding separates the final caret
	// from its bottom. A form can uncover the rest of the drop if needed.
	var dropBottom float32
	if t.touch != nil && delta.Y > 0 {
		limit := t.touch.tipLimit()
		if limit >= t.visibleTextRect(d.root).Y+t.lineHeight {
			dropBottom = bounds.Y + (limit+t.padding.Bottom)*scale
		}
	}
	moved := false
	visitFocusScrolls(host, t.owner, func(sv *ScrollView) bool {
		if !sv.canRevealNow() {
			return false
		}
		viewport := sv.viewport.windowRect()
		document := t.documentHost(sv)
		factor := float32(widgetCoordinates(sv.viewport).factor())
		old := geometry.Point{X: sv.scrollX, Y: sv.scrollY}
		var next geometry.Point
		if document {
			if !sv.canScrollX() {
				delta.X = 0
			}
			if !sv.canScrollY() {
				delta.Y = 0
			}
			old, factor = t.offset, scale
			next = t.dragOffset(t.input.dragPoint, delta.X, delta.Y)
		} else {
			limits := sv.scrollRange()
			bottom := viewport.RightBottom().Y
			if dropBottom > 0 && dropBottom < bottom && bounds.RightBottom().Y > dropBottom {
				bottom = dropBottom
			}
			advance := func(offset, limit, change, before, after float32) float32 {
				step := min(max(0, after), max(min(0, before), change))
				return min(limit, max(0, offset+step/factor))
			}
			next = geometry.Point{
				X: advance(old.X, limits.Width, remaining.X, bounds.X-viewport.X, bounds.RightBottom().X-viewport.RightBottom().X),
				Y: advance(old.Y, limits.Height, remaining.Y, bounds.Y-viewport.Y, bounds.RightBottom().Y-bottom),
			}
		}
		if next != old {
			if !apply {
				moved = true
				return false
			}
			if document {
				t.emitReveal(geometry.Rectangle{Pos: next, Size: t.viewport})
			} else {
				sv.revealNow(geometry.Rectangle{Pos: next, Size: sv.contentAreaSize()})
			}
			if t.owner.base().destroyed || t.input.touchDrag != d || d.direction == (geometry.Point{}) || sv.destroyed {
				return false
			}
			actual := geometry.Point{X: sv.scrollX, Y: sv.scrollY}
			if document {
				actual = t.offset
			}
			moved = moved || actual != old
			// A layout correction or a replacement request invalidates this
			// tick's geometry. Do not pass its displacement to another viewport.
			if actual != next {
				return false
			}
			consume := func(want, used float32) float32 {
				return want - min(max(0, want), max(min(0, want), used*factor))
			}
			remaining.X = consume(remaining.X, actual.X-old.X)
			remaining.Y = consume(remaining.Y, actual.Y-old.Y)
			if !document {
				bounds = bounds.Translate(old.Add(actual.Scale(-1)).Scale(factor))
			}
		}
		bounds = bounds.Intersect(viewport)
		return !emptyRect(bounds) && remaining != (geometry.Point{})
	})
	return moved
}
