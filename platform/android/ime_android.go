package android

import (
	"errors"
	"math"
	"unicode/utf8"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/android/libs/jni"
	"github.com/golang-gui/goui/platform/common"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/internal/androidruntime"
	"github.com/golang-gui/goui/platform/internal/mobile"
)

// Commands sent to GOUIView.input.
const (
	inputBind int32 = iota
	inputShow
	inputHide
	inputSelection
	inputCursor
)

// Non-text operations received from the Java input connection.
const (
	inputDelete int32 = 102 + iota
	inputDeletePoints
	inputMenu
)

type inputMethod struct {
	window *Window
	input  mobile.Input
	serial int64
	caret  geometry.Rectangle
}

func (*Platform) NewInputMethod(window common.Window) (common.InputMethod, error) {
	w, ok := window.(*Window)
	if !ok || w == nil || w.Destroyed() || w.im != nil {
		return nil, common.ErrUnavailable
	}
	im := &inputMethod{window: w}
	w.im = im
	return im, nil
}

// GOUIView owns the InputConnection. The Activity token rejects callbacks
// after host replacement, the serial rejects those from a previous editor.
func (im *inputMethod) command(action int32) error {
	if im.window == nil {
		return common.ErrUnavailable
	}
	id := im.serial
	if im.input.Client == nil {
		id = 0
	}
	return im.window.inputCommand(id, action, im.caret)
}

func (w *Window) inputCommand(id int64, action int32, c geometry.Rectangle) error {
	a := w.application.activity
	if a == nil {
		return common.ErrUnavailable
	}
	env, err := androidruntime.Environment()
	if err != nil {
		return err
	}
	if a.input == 0 {
		cls := env.GetObjectClass(jni.Object(a.view))
		if err := env.Exception(); err != nil {
			return err
		}
		if cls == 0 {
			return common.ErrUnavailable
		}
		defer env.DeleteLocalRef(cls)
		a.input = env.GetMethodID(cls, "input", "(JIIIII)Z")
		if err := env.Exception(); err != nil {
			return err
		}
		if a.input == 0 {
			return errors.New("android: missing view input method")
		}
	}
	scale := a.density
	if v := common.GetPreferScale(); v > 0 {
		scale = v
	}
	px := func(v float32) jni.Value { return jni.Int(int32(math.Round(float64(v * scale)))) }
	ok := env.CallBooleanMethodA(jni.Object(a.view), a.input, jni.Long(id), jni.Int(action), px(c.X), px(c.Y), px(c.Width), px(c.Height))
	if err := env.Exception(); err != nil {
		return err
	}
	if !ok {
		return common.ErrUnavailable
	}
	return nil
}

func (im *inputMethod) SetClient(c *common.InputMethodClient) {
	if im.window == nil || im.input.Client == c {
		return
	}
	im.input.Bind(c)
	im.caret = geometry.Rectangle{}
	im.restart()
}
func (im *inputMethod) restart() {
	im.serial++
	_ = im.command(inputBind)
}
func (im *inputMethod) SetCaretRect(r geometry.Rectangle) {
	if im.caret != r {
		im.caret = r
		_ = im.command(inputCursor)
	}
}
func (im *inputMethod) Update(changes common.InputMethodChanges) {
	im.input.Changed(changes)
	if im.input.Client == nil || im.input.Editing {
		return
	}
	if changes&(common.InputMethodConfigChanged|common.InputMethodTextChanged) != 0 {
		im.restart()
	} else {
		_ = im.command(inputSelection)
	}
}
func (im *inputMethod) Reset() {
	if im.input.Client != nil && !im.input.Editing {
		im.restart()
	}
}
func (w *Window) ShowInputPanel() error {
	if w.Destroyed() || w.application.bound != w || w.im == nil || w.im.input.Client == nil {
		return common.ErrUnavailable
	}
	return w.im.command(inputShow)
}
func (w *Window) HideInputPanel() error {
	if w.Destroyed() || w.application.bound != w {
		return common.ErrUnavailable
	}
	return w.inputCommand(0, inputHide, geometry.Rectangle{})
}
func (im *inputMethod) Destroy() {
	if w := im.window; w != nil {
		w.im = nil
		im.SetClient(nil)
		im.window = nil
	}
}
func (h *nativeApplication) currentInput(token, id int64) *inputMethod {
	a, w := h.activityFor(token), h.bound
	if a == nil || w == nil || !a.started || w.Destroyed() || w.im == nil || w.im.serial != id || w.im.input.Client == nil {
		return nil
	}
	return w.im
}
func (h *nativeApplication) imState(env jni.Env, _ jni.Object, token, id int64) (result jni.Object) {
	withNativeThread(func() {
		im := h.currentInput(token, id)
		if im == nil {
			return
		}
		s, ok := im.input.State()
		if !ok || h.currentInput(token, id) != im {
			return
		}
		v := []int32{int32(s.Length), int32(s.Anchor), int32(s.Caret), int32(s.ComposingStart), int32(s.ComposingEnd), 0, 0}
		if s.Multiline {
			v[5] = 1
		}
		if s.Obscured {
			v[6] = 1
		}
		result = env.NewIntArray(int32(len(v)))
		if result != 0 {
			env.SetIntArrayRegion(result, 0, v)
		}
	})
	return
}
func (h *nativeApplication) imText(env jni.Env, _ jni.Object, token, id int64, a, b int32) (result jni.Object) {
	withNativeThread(func() {
		im := h.currentInput(token, id)
		if im == nil {
			return
		}
		if text, ok := im.input.Text(int(a), int(b)); ok && h.currentInput(token, id) == im {
			result = env.NewString(text)
		}
	})
	return
}
func (h *nativeApplication) imEdit(env jni.Env, _ jni.Object, token, id int64, op, a, b int32, value jni.Object) (result uint8) {
	withNativeThread(func() {
		im := h.currentInput(token, id)
		if im == nil || !h.activity.focused {
			return
		}
		var ok bool
		switch op {
		case inputMenu:
			cmd := common.EditCommand(a)
			switch cmd {
			case common.EditSelectAll, common.EditCut, common.EditCopy, common.EditPaste:
				im.window.Source().EditMenu(events.EditMenuEvent{Command: cmd})
				ok = true
			}
		case inputDelete, inputDeletePoints:
			ok = im.input.DeleteSurrounding(int(a), int(b), op == inputDeletePoints)
		default:
			text := ""
			if value != 0 {
				text = env.String(value)
				if env.Exception() != nil || !utf8.ValidString(text) {
					return
				}
			}
			// The published Java bridge uses PREEDIT (1) for setComposingText.
			// Keep its wire value independent of the Go operation.
			kind := common.InputMethodKind(op)
			if kind == common.InputMethodPreedit {
				kind = common.InputMethodSetComposingText
			}
			ok = im.input.Edit(kind, int(a), int(b), text)
		}
		if ok {
			result = 1
		}
	})
	return
}
