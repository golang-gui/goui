package gui

import (
	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/style"
)

func (s *touchTextSelection) hideToolbar() {
	if p := s.toolbar; p != nil {
		s.toolbar = nil
		p.Destroy()
	}
}

func (t *textEditor) touchCommands() []textEditCommand {
	var commands []textEditCommand
	hasClipboard := clipboardAvailable()
	for _, command := range []textEditCommand{textCut, textCopy, textPaste, textSelectAll} {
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
