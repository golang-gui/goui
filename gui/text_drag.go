package gui

import (
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui/textedit"
)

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
