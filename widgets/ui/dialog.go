package ui

import (
	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/optional"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/gui"
	baseui "github.com/golang-gui/goui/ui"
	"github.com/golang-gui/goui/widgets"
)

type BackdropCaptionMode = widgets.BackdropCaptionMode

const (
	BackdropCaptionNone = widgets.BackdropCaptionNone
	BackdropCaptionAll  = widgets.BackdropCaptionAll
	BackdropCaptionTop  = widgets.BackdropCaptionTop
)

// DialogView declares card content, backdrop appearance and close requests.
// Place it in baseui.OverlayItem(...).Fill(true).Modal(true) for modal use.
type DialogView struct {
	baseui.ViewBase[DialogView]
	child           baseui.View
	padding         optional.Optional[geometry.Insets]
	animated        optional.Optional[bool]
	opened          optional.Optional[bool]
	onOpen          func(bool)
	backdropCaption BackdropCaptionMode
	captionHeight   optional.Optional[float32]
	closeOnOutside  bool
	onCloseRequest  func()
}

// Dialog declares a dialog with optional content; it adds no native window.
func Dialog(child ...baseui.View) *DialogView {
	if len(child) > 1 {
		panic("widgets/ui: Dialog accepts at most one child")
	}
	v := new(DialogView)
	v.Self = v
	if len(child) != 0 {
		v.child = child[0]
	}
	return v
}
func (v *DialogView) Child(child baseui.View) *DialogView { v.child = child; return v }
func (v *DialogView) Padding(padding float32) *DialogView {
	return v.Paddings(geometry.UniformInsets(padding))
}
func (v *DialogView) Paddings(padding geometry.Insets) *DialogView {
	v.padding.SetValue(padding)
	return v
}

// BackdropCaption selects the entire backdrop when true and clears the caption
// region when false.
func (v *DialogView) BackdropCaption(caption bool) *DialogView {
	if caption {
		return v.BackdropCaptionMode(BackdropCaptionAll)
	}
	return v.BackdropCaptionMode(BackdropCaptionNone)
}

// BackdropCaptionMode selects the part of the backdrop reserved for window
// movement. CloseOnOutside applies to the remaining backdrop.
func (v *DialogView) BackdropCaptionMode(mode BackdropCaptionMode) *DialogView {
	v.backdropCaption = mode
	return v
}

// BackdropCaptionHeight sets the top caption strip's height in local DIP.
// Omission restores the default of 40 DIP; zero disables the strip. It only
// affects BackdropCaptionTop and never makes the card draggable.
func (v *DialogView) BackdropCaptionHeight(height float32) *DialogView {
	v.captionHeight.SetValue(height)
	return v
}

// Opened requests presentation (the default) or dismissal with a backdrop fade.
func (v *DialogView) Opened(opened bool) *DialogView { v.opened.SetValue(opened); return v }

// OnOpen observes changes to the requested open state.
func (v *DialogView) OnOpen(fn func(bool)) *DialogView { v.onOpen = fn; return v }

// Animated controls the backdrop fade (enabled by default). Keep the Dialog
// declared and use Opened for exit transitions. Removing it unmounts immediately.
func (v *DialogView) Animated(animated bool) *DialogView {
	v.animated.SetValue(animated)
	return v
}

func (v *DialogView) CloseOnOutside(close bool) *DialogView { v.closeOnOutside = close; return v }
func (v *DialogView) OnCloseRequest(fn func()) *DialogView  { v.onCloseRequest = fn; return v }

type dialogState struct {
	open           signal.Handle
	onOpen         func(bool)
	animated       bool
	padding        geometry.Insets
	captionHeight  float32
	close          signal.Handle
	onCloseRequest func()
}

func (v *DialogView) Mount(ctx baseui.BuildContext) gui.Widget {
	d := widgets.NewDialog()
	s := &dialogState{animated: d.Animated(), padding: d.Padding(), captionHeight: d.BackdropCaptionHeight()}
	s.open = d.ConnectOpen(func(open bool) {
		if s.onOpen != nil {
			s.onOpen(open)
		}
	})
	s.close = d.ConnectCloseRequest(func() {
		if s.onCloseRequest != nil {
			s.onCloseRequest()
		}
	})
	ctx.SetState(s)
	return d
}
func (v *DialogView) Update(ctx baseui.BuildContext, widget gui.Widget) {
	d, s := widget.(*widgets.Dialog), ctx.State().(*dialogState)
	s.onOpen = v.onOpen
	s.onCloseRequest = v.onCloseRequest
	d.SetAnimated(v.animated.ValueOr(s.animated))
	d.SetPadding(v.padding.ValueOr(s.padding))
	d.SetBackdropCaptionMode(v.backdropCaption)
	d.SetBackdropCaptionHeight(v.captionHeight.ValueOr(s.captionHeight))
	d.SetCloseOnOutside(v.closeOnOutside)
	ctx.UpdateChild(d, v.child)
	if v.opened.ValueOr(true) {
		d.Open()
	} else {
		d.Close()
	}
}
func (*DialogView) Unmount(ctx baseui.BuildContext, _ gui.Widget) {
	if s, ok := ctx.State().(*dialogState); ok {
		s.open.Disconnect()
		s.onOpen = nil
		s.close.Disconnect()
		s.onCloseRequest = nil
	}
}

var _ baseui.WidgetView = (*DialogView)(nil)
