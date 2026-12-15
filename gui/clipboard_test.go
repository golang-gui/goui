package gui

import (
	"errors"
	"slices"
	"testing"

	"github.com/golang-gui/goui/platform/events"
)

type clipboardResultStub struct {
	err     error
	text    string
	data    ClipboardData
	formats []string
}

func TestClipboardFailedCutPreservesDocumentAndHistory(t *testing.T) {
	editor, win, _ := newEditorFixture(t, "abc")
	native := &clipboardResultStub{err: errors.New("native write failure")}
	App.(*application).clipboard = newClipboard(native)
	editor.SetSelection(TextSelection{Anchor: 1, Caret: 2})
	editorKey(t, win, events.KeyX, textCommandModifier())
	if editor.Model().Text() != "abc" || editor.Selection() != (TextSelection{Anchor: 1, Caret: 2}) || editor.Model().CanUndo() {
		t.Fatal("failed Cut changed document, selection or history")
	}
	native.err = nil
	editorKey(t, win, events.KeyX, textCommandModifier())
	if native.text != "b" || editor.Model().Text() != "ac" || !editor.Model().CanUndo() {
		t.Fatal("successful Cut did not copy/delete once")
	}
}

func TestClipboardEmptyPastePreservesSelectionAndHistory(t *testing.T) {
	editor, win, _ := newEditorFixture(t, "abc")
	App.(*application).clipboard = newClipboard(&clipboardResultStub{})
	editor.SetSelection(TextSelection{Anchor: 1, Caret: 2})
	editorKey(t, win, events.KeyV, textCommandModifier())
	if editor.Model().Text() != "abc" || editor.Selection() != (TextSelection{Anchor: 1, Caret: 2}) || editor.Model().CanUndo() {
		t.Fatal("normal empty clipboard paste changed document, selection or history")
	}
}

func (c *clipboardResultStub) SetText(text string) error {
	if c.err != nil {
		return c.err
	}
	c.text = text
	return nil
}
func (c *clipboardResultStub) RequestText(fn func(string, error)) { fn(c.text, c.err) }

func (c *clipboardResultStub) SetData(data ClipboardData) error {
	if c.err != nil {
		return c.err
	}
	c.data = data
	return nil
}

func (c *clipboardResultStub) RequestData(formats []string, fn func(ClipboardData, error)) {
	c.formats = slices.Clone(formats)
	if c.err != nil {
		fn(ClipboardData{}, c.err)
		return
	}
	fn(c.data, nil)
}

func TestClipboardPreservesResults(t *testing.T) {
	native := &clipboardResultStub{}
	adapter := newClipboard(native)
	if err := adapter.SetText(""); err != nil {
		t.Fatal(err)
	}
	called := 0
	adapter.RequestText(func(text string, err error) {
		called++
		if text != "" || err != nil {
			t.Fatal("empty text is a successful value", err)
		}
	})
	native.text = "value"
	adapter.RequestText(func(text string, err error) {
		called++
		if text != "value" || err != nil {
			t.Fatal("lost text result", text, err)
		}
	})
	native.err = errors.New("native write failure")
	if err := adapter.SetText("new"); !errors.Is(err, native.err) {
		t.Fatal("lost write failure")
	}
	adapter.RequestText(func(_ string, err error) {
		called++
		if !errors.Is(err, native.err) {
			t.Fatal("lost native read failure")
		}
	})
	if called != 3 {
		t.Fatal("callback count", called)
	}
	unavailable := newClipboard(nil)
	if unavailable.SetText("new") == nil {
		t.Fatal("nil clipboard write succeeded")
	}
	unavailable.RequestText(func(_ string, err error) {
		if err == nil {
			t.Fatal("nil clipboard hid unavailability")
		}
	})
}

func TestClipboardDataForwardsFormatsAndResults(t *testing.T) {
	const plain = "中文"
	const html = "<b>中文</b>"
	const private = "application/vnd.goui.test"
	const missing = "application/vnd.goui.missing"
	var offer ClipboardData
	offer.SetText(plain)
	offer.SetBytes(ClipboardHTML, []byte(html))
	offer.SetBytes(private, []byte{0xff, 0})
	formats := []string{private, ClipboardHTML, ClipboardText, missing}

	native := &clipboardResultStub{}
	clip := newClipboard(native)
	if err := clip.SetData(offer); err != nil {
		t.Fatal(err)
	}
	if got, present := native.data.Bytes(private); !present || !slices.Equal(got, []byte{0xff, 0}) {
		t.Fatalf("私有数据写入错误：%v，存在 %t", got, present)
	}

	calls := 0
	clip.RequestData(formats, func(data ClipboardData, err error) {
		calls++
		text, hasText := data.Text()
		markup, hasHTML := data.Bytes(ClipboardHTML)
		raw, hasPrivate := data.Bytes(private)
		_, hasMissing := data.Bytes(missing)
		if err != nil || !hasText || text != plain || !hasHTML || string(markup) != html ||
			!hasPrivate || !slices.Equal(raw, []byte{0xff, 0}) || hasMissing {
			t.Fatalf("多格式读取结果错误：%v, %v", data.Formats(), err)
		}
	})
	if !slices.Equal(native.formats, formats) {
		t.Fatalf("请求格式被改变：%v", native.formats)
	}

	native.err = errors.New("native write failed")
	if err := clip.SetData(offer); !errors.Is(err, native.err) {
		t.Fatalf("写入错误丢失：%v", err)
	}
	native.err = ErrClipboardChanged
	clip.RequestData(formats, func(data ClipboardData, err error) {
		calls++
		if !errors.Is(err, ErrClipboardChanged) || len(data.Formats()) != 0 {
			t.Fatalf("读取错误或数据转发错误：%v, %v", data.Formats(), err)
		}
	})

	unavailable := newClipboard(nil)
	if err := unavailable.SetData(offer); err == nil {
		t.Fatal("剪贴板不可用时写入返回成功")
	}
	unavailable.RequestData(formats, func(data ClipboardData, err error) {
		calls++
		if err == nil || len(data.Formats()) != 0 {
			t.Fatalf("剪贴板不可用时读取未返回空结果和错误：%v, %v", data.Formats(), err)
		}
	})
	if calls != 3 {
		t.Fatalf("回调次数：%d", calls)
	}
}

func TestClipboardPendingPasteTarget(t *testing.T) {
	w, editor, _ := touchEditorFixture(t)
	clip := w.app.clipboard.(*editorClipboard)
	w.SetFocusedWidget(editor)
	editor.SetText("abc")
	editor.SetSelection(TextSelection{Caret: 3})
	editorKey(t, w, events.KeyV, textCommandModifier())
	first := clip.pending
	editorKey(t, w, events.KeyV, textCommandModifier())
	second := clip.pending
	first("old", nil)
	w.SetFocusedWidget(nil)
	w.SetFocusedWidget(editor)
	second("stale", nil)
	if editor.Text() != "abc" || editor.model.CanUndo() {
		t.Fatal("失效请求修改了内容或历史")
	}
	editorKey(t, w, events.KeyV, textCommandModifier())
	for _, focused := range []bool{false, true} {
		if err := w.DispatchEvent(events.FocusEvent{Focused: focused}); err != nil {
			t.Fatal(err)
		}
	}
	clip.pending("valid", nil)
	if editor.Text() != "valid" {
		t.Fatal("临时窗口失活丢失了仍然有效的粘贴目标")
	}
}
