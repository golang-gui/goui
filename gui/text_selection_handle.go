package gui

import (
	"math"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui/textedit"
	"github.com/golang-gui/goui/platform/graphics"
)

// A touch session belongs to one focused editor. Only the editor stores the
// selection. The two modeless roots keep the grab targets outside its clip.
type touchTextSelection struct {
	editor              *textEditor
	toolbar             Popover
	scroll              geometry.Point
	available           geometry.Rectangle
	anchor, caret, drag *textSelectionHandle
	fixed               int
	insertion           bool
	offset              geometry.Point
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

const handleSize float32 = 44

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
	state := root.rootState()
	origin, clip, _ := allocatedWidgetClips(t.owner, geometry.Rect(0, 0, state.width, state.height))
	if !visible || emptyRect(origin.rect(r).Intersect(clip)) || emptyRect(s.origin.rect(r).Intersect(s.available)) {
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

// Orient a single 18 by 22 DIP drop about its tip. The shoulders and the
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
	if size.Height-tip.Y < 13*dy+radius {
		dy = -dy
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
	curve(9, 18, 5, 22, 0, 22)
	curve(-5, 22, -9, 18, -9, 13)
	curve(-9, 8, -3, 3, 0, 0)
	return path.Close()
}

func (h *textSelectionHandle) point(info DragInfo) geometry.Point {
	return h.session.editor.ownerOrigin().localPoint(h.popup.toOwner(widgetCoordinates(h).child(info.Position).point()))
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
	s.offset = c.dragPoint.Add(h.point(info).Scale(-1))
	c.model, c.revision, c.dragging = t.model, t.model.Revision(), true
	c.resetClicks()
}

func (h *textSelectionHandle) update(_ EventContext, info DragInfo) {
	s := h.session
	t := s.editor
	if t.touch != s || s.drag != h {
		return
	}
	t.input.dragPoint = h.point(info).Add(s.offset)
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
	s.drag = nil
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
	t.setSelection(TextSelection{Anchor: fixed, Caret: pos.Offset}, pos.Upstream, true)
	if t.touch == s {
		s.refresh()
	}
}
