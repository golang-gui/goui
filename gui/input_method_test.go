package gui

import (
	"strings"
	"testing"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui/textedit"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/events"
)

// InputMethodContext 与窗口输入路由。

// TextInput must satisfy InputMethodClient so the window can find its context on focus.
var _ InputMethodClient = (*TextInput)(nil)

func TestInputMethodContextEmitsCommitAndPreedit(t *testing.T) {
	c := NewInputMethodContext()

	var commits []string
	var preeditText string
	var preeditCaret int
	c.ConnectCommit(func(commit InputMethodCommitRequest, accepted *bool) {
		*accepted = true
		commits = append(commits, commit.Text)
	})
	c.ConnectPreedit(func(p InputMethodPreeditRequest, accepted *bool) {
		*accepted = true
		s, caret := p.Text, p.Selection.Caret
		preeditText = s
		preeditCaret = caret
	})

	c.emitCommit(InputMethodCommitRequest{Text: "你好"})
	c.emitPreedit("shi", 2)

	if len(commits) != 1 || commits[0] != "你好" {
		t.Fatalf("unexpected commits: %v", commits)
	}
	if preeditText != "shi" || preeditCaret != 2 {
		t.Fatalf("unexpected preedit: %q caret=%d", preeditText, preeditCaret)
	}
}

func TestInputMethodContextUnboundCaretAndResetAreSafe(t *testing.T) {
	// Before the owning widget is focused the context has no window bound, so
	// SetCaretRect/Reset must be safe no-ops rather than panic.
	c := NewInputMethodContext()
	c.SetCaretRect(geometry.Rect(1, 2, 1, 10))
	c.Reset()
}

func TestInputMethodContextCommitMetadataSurvivesReentry(t *testing.T) {
	c := NewInputMethodContext()
	var got []InputMethodCommitRequest
	c.ConnectCommit(func(commit InputMethodCommitRequest, accepted *bool) {
		*accepted = true
		if commit.Composed {
			c.emitCommit(InputMethodCommitRequest{Text: "nested"})
		}
	})
	c.ConnectCommit(func(commit InputMethodCommitRequest, accepted *bool) {
		if !*accepted {
			t.Error("重入后丢失了本次接受结果")
		}
		got = append(got, commit)
	})
	c.emitCommit(InputMethodCommitRequest{Text: "outer", Composed: true})
	if len(got) != 2 || got[0] != (InputMethodCommitRequest{Text: "nested"}) || got[1] != (InputMethodCommitRequest{Text: "outer", Composed: true}) {
		t.Fatalf("reentrant commit changed outer metadata: %+v", got)
	}
}

func TestWindowBindsAndRoutesIMEToFocusedTextInput(t *testing.T) {
	win := testWindowWithSurface(&window{})
	input := NewTextInput()
	win.SetWidget(input)
	if !win.SetFocusedWidget(input) {
		t.Fatal("text input should accept focus")
	}
	if win.activeIM != input.im {
		t.Fatal("window should bind the focused text input's InputMethodContext")
	}

	// 原生提交和预编辑通过窗口绑定转发给当前编辑器。

	// Commit inserts real text.
	win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "你好"})
	if input.Text() != "你好" {
		t.Fatalf("commit not inserted: %q", input.Text())
	}

	// Preedit shows inline but never leaks into Text().
	win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodPreedit, Text: "shi", Caret: 3})
	if input.Text() != "你好" {
		t.Fatalf("preedit leaked into committed text: %q", input.Text())
	}
	if input.preedit == nil || input.preedit.Text() != "shi" {
		t.Fatalf("preedit not set: %q", input.preedit)
	}
	if got := input.displayParagraph(0); got != "你好shi" {
		t.Fatalf("unexpected display text: %q", got)
	}

	// A commit clears the preedit and inserts the converted text.
	win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "是"})
	if input.preedit != nil {
		t.Fatal("commit should clear preedit")
	}
	if input.Text() != "你好是" {
		t.Fatalf("unexpected text after commit: %q", input.Text())
	}
}

func TestWindowUnbindsIMEWhenFocusLeaves(t *testing.T) {
	win := testWindowWithSurface(&window{})
	input := NewTextInput()
	win.SetWidget(input)
	win.SetFocusedWidget(input)
	input.SetText("hi")

	win.SetFocusedWidget(nil)
	if win.activeIM != nil {
		t.Fatal("clearing focus should unbind the IME")
	}

	// A stray commit after unbinding must go nowhere, not panic or insert.
	win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "x"})
	if input.Text() != "hi" {
		t.Fatalf("commit after unbind should not insert: %q", input.Text())
	}
}

func TestWindowCommitTextUsesEditingPath(t *testing.T) {
	editor, win, _ := newEditorFixture(t, "abc")
	editor.SetSelection(TextSelection{Anchor: 1, Caret: 2})
	changes := 0
	editor.ConnectChange(func(TextChange) { changes++ })
	var received InputMethodCommitRequest
	editor.InputMethodContext().ConnectCommit(func(r InputMethodCommitRequest, accepted *bool) {
		if !*accepted {
			t.Error("观察者未收到编辑器的提交结果")
		}
		received = r
	})
	text := "你👋e\u0301"
	if err := win.CommitText(text); err != nil {
		t.Fatal(err)
	}
	if editor.Model().Text() != "a"+text+"c" || changes != 1 || received != (InputMethodCommitRequest{Text: text}) {
		t.Fatalf("commit bypassed edit path: text=%q changes=%d metadata=%+v", editor.Model().Text(), changes, received)
	}
	editorKey(t, win, events.KeyZ, textCommandModifier())
	if editor.Model().Text() != "abc" || editor.Selection() != (TextSelection{Anchor: 1, Caret: 2}) {
		t.Fatal("commit did not preserve normal undo and selection")
	}
	if err := win.CommitText(""); err != nil || editor.Model().Text() != "abc" || editor.Selection() != (TextSelection{Anchor: 1, Caret: 2}) {
		t.Fatal("empty commit deleted selection")
	}
}

func TestWindowCommitTextRejectsUnavailableInput(t *testing.T) {
	for _, condition := range []string{"no-focus", "read-only", "disabled", "hidden-widget", "hidden-window", "detached", "destroyed", "modal", "preedit", "invalid-utf8"} {
		t.Run(condition, func(t *testing.T) {
			editor, win, _ := newEditorFixture(t, "abc")
			text := "unexpected"
			switch condition {
			case "no-focus":
				win.SetFocusedWidget(nil)
			case "read-only":
				editor.SetReadOnly(true)
			case "disabled":
				editor.SetEnabled(false)
			case "hidden-widget":
				editor.SetVisible(false)
			case "hidden-window":
				_ = win.DispatchEvent(events.StateEvent{State: WindowStateHidden})
			case "detached":
				win.SetWidget(nil)
			case "destroyed":
				win.Destroy()
			case "modal":
				win.SetModalTarget(&popover{})
			case "preedit":
				win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodPreedit, Text: "ni", Caret: 2})
			case "invalid-utf8":
				text = string([]byte{0xff})
			}
			if err := win.CommitText(text); err == nil || editor.Model().Text() != "abc" {
				t.Fatalf("%s accepted input: %q err=%v", condition, editor.Model().Text(), err)
			}
			if condition == "preedit" {
				if editor.preedit == nil || editor.preedit.Text() != "ni" {
					t.Fatal("synthetic commit changed native preedit")
				}
				win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "你", Composed: true})
				if err := win.CommitText("x"); err != nil || editor.Model().Text() != "你xabc" {
					t.Fatalf("native commit left stale composition state: %q %v", editor.Model().Text(), err)
				}
			}
		})
	}
}

func TestCommitTextAllowsDestructionDuringNotification(t *testing.T) {
	editor, win, _ := newEditorFixture(t, "abc")
	editor.ConnectChange(func(TextChange) { win.Destroy() })
	if err := win.CommitText("你"); err != nil || !win.destroyed {
		t.Fatalf("commit reentry failed: %v", err)
	}
	if err := win.CommitText("late"); err == nil {
		t.Fatal("destroyed window accepted another commit")
	}
}

func TestPopoverCommitTextUsesModalLogicalFocus(t *testing.T) {
	_, win, _ := newEditorFixture(t, "owner")
	App.(*application).timers = newTimerTestQueue(t).s
	p := &popover{owner: win, modal: true, visible: true}
	input := NewTextInput()
	input.SetText("abc")
	p.SetWidget(input)
	p.SetFocusedWidget(input)
	win.SetModalTarget(p)
	input.SetSelection(TextSelection{Anchor: 1, Caret: 2})
	if err := p.CommitText("你👋"); err != nil || input.Text() != "a你👋c" {
		t.Fatalf("popover text commit: %q %v", input.Text(), err)
	}
	if err := win.CommitText("background"); err == nil {
		t.Fatal("owner accepted text while a popup owns keyboard input")
	}
	input.im.emitPreedit("ni", 2)
	if err := p.CommitText("late"); err == nil || input.preedit == nil || input.Text() != "a你👋c" {
		t.Fatal("popover commit overwrote preedit")
	}
	input.im.emitPreedit("", 0)
	win.SetModalTarget(nil)
	if err := p.CommitText("late"); err == nil {
		t.Fatal("popover without modal ownership accepted text")
	}
	win.SetModalTarget(p)
	p.Hide()
	if err := p.CommitText("late"); err == nil || input.Text() != "a你👋c" {
		t.Fatal("hidden popover accepted text")
	}
	p.Destroy()
}

type reentrantInputMethodClient struct {
	WidgetBase
	im    InputMethodContext
	query func()
}

// 用可观察的原生能力替身检查绑定，而非用 CommitText 绕过绑定结果。
type refreshIMProbe struct {
	shortcutIMEProbe
	client    *platform.InputMethodClient
	installed func(*platform.InputMethodClient)
	reset     func()
}

func (p *refreshIMProbe) SetClient(c *platform.InputMethodClient) {
	p.shortcutIMEProbe.SetClient(c)
	p.client = c
	if c != nil && p.installed != nil {
		p.installed(c)
	}
}

func (p *refreshIMProbe) Reset() {
	p.resets++
	if p.reset != nil {
		p.reset()
	}
}

// 应用可以嵌入封印接口；动态值含 slice 时不能直接比较 interface。
type wrappedInputMethodContext struct {
	InputMethodContext
	extra []string
}

func refreshIMFixture(t *testing.T) (*window, *reentrantInputMethodClient, *refreshIMProbe) {
	t.Helper()
	win := testWindowWithSurface(&window{})
	probe := new(refreshIMProbe)
	win.inputMethod = probe
	input := &reentrantInputMethodClient{im: NewInputMethodContext()}
	input.SetFocusable(true)
	win.SetWidget(input)
	win.SetFocusedWidget(input)
	t.Cleanup(win.Destroy)
	return win, input, probe
}

func TestRefreshInputMethodBindingAndIdentity(t *testing.T) {
	win, input, probe := refreshIMFixture(t)
	im := input.im
	im.ConnectPreedit(func(_ InputMethodPreeditRequest, accepted *bool) { *accepted = true })
	im.emitPreedit("shi", 3)
	input.im = wrappedInputMethodContext{im, []string{"wrapper"}}
	RefreshInputMethod(input)
	RefreshInputMethod(input)
	if probe.resets != 0 || !probe.enabled || !im.hasPreedit() || !sameInputMethodContext(win.activeIM, im) {
		t.Fatal("相同底层上下文被重置")
	}
	win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodPreedit, Text: "ni", Caret: 2})
	input.im = nil
	RefreshInputMethod(input)
	if probe.resets != 1 || probe.enabled || win.activeIM != nil || im.hasPreedit() {
		t.Fatal("禁用未释放输入绑定")
	}
	input.im = im
	RefreshInputMethod(input)
	if !probe.enabled || !sameInputMethodContext(win.activeIM, im) {
		t.Fatal("保持焦点恢复编辑未绑定")
	}
	input.im = NewInputMethodContext()
	RefreshInputMethod(input)
	if probe.resets != 2 || win.activeIM != input.im {
		t.Fatal("新上下文没有替换旧绑定")
	}
}

func TestRefreshInputMethodIgnoresOtherRootsAndFocus(t *testing.T) {
	win, input, probe := refreshIMFixture(t)
	RefreshInputMethod(nil)
	other := &reentrantInputMethodClient{im: NewInputMethodContext()}
	RefreshInputMethod(other)
	other.SetFocusable(true)
	popup := &popover{owner: win, visible: true}
	popup.SetWidget(other)
	popup.SetFocusedWidget(other)
	RefreshInputMethod(other)
	popup.Destroy()
	if win.activeIM != input.im || probe.resets != 0 || win.FocusedWidget() != input {
		t.Fatal("其他宿主刷新污染了当前输入绑定")
	}
	win.SetFocusedWidget(nil)
	RefreshInputMethod(input)
	if win.activeIM != nil || probe.enabled {
		t.Fatal("未聚焦控件重新启用了输入法")
	}
	win.SetWidget(nil)
	RefreshInputMethod(input)
	win.Destroy()
	RefreshInputMethod(input)
}

func TestRefreshInputMethodReentrantQuery(t *testing.T) {
	for _, action := range []string{"focus", "unmount", "destroy", "refresh"} {
		t.Run(action, func(t *testing.T) {
			win, input, probe := refreshIMFixture(t)
			input.query = func() {
				input.query = nil
				switch action {
				case "focus":
					win.SetFocusedWidget(nil)
				case "unmount":
					win.SetWidget(nil)
				case "destroy":
					win.Destroy()
				case "refresh":
					input.im = NewInputMethodContext()
					RefreshInputMethod(input)
				}
			}
			RefreshInputMethod(input)
			if action == "refresh" {
				if win.activeIM != input.im || !probe.enabled {
					t.Fatal("新绑定被外层查询覆盖")
				}
			} else if !win.destroyed && (win.activeIM != nil || probe.enabled) {
				t.Fatal("失去焦点或挂载后仍保留绑定")
			}
		})
	}
}

func TestRefreshInputMethodReentrantReset(t *testing.T) {
	for _, action := range []string{"refresh", "focus", "destroy"} {
		t.Run(action, func(t *testing.T) {
			win, input, probe := refreshIMFixture(t)
			old, prior := input.im, probe.client
			oldCommits := 0
			old.ConnectCommit(func(_ InputMethodCommitRequest, accepted *bool) { *accepted = true; oldCommits++ })
			input.im = NewInputMethodContext()
			probe.reset = func() {
				if prior.Apply(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "tail"}) ||
					prior.Apply(platform.InputMethodResult{Kind: platform.InputMethodPreedit}) {
					t.Error("重置中的旧客户端接受了尾随操作")
				}
				switch action {
				case "refresh":
					RefreshInputMethod(input)
				case "focus":
					win.SetFocusedWidget(nil)
				case "destroy":
					win.Destroy()
				}
			}
			RefreshInputMethod(input)
			if probe.resets != 1 || oldCommits != 0 {
				t.Fatalf("Reset 递归或尾随提交路由错误：%d/%d", probe.resets, oldCommits)
			}
			if action == "refresh" {
				if win.activeIM != input.im || !probe.enabled {
					t.Fatal("重入的新绑定被覆盖")
				}
			} else if !win.destroyed && (win.activeIM != nil || probe.enabled) {
				t.Fatal("过期请求恢复了绑定")
			}
		})
	}
}

// 新客户端安装时可以同步接收输入，旧客户端的 Reset 不得阻塞它。
func TestRefreshInputMethodInputDuringRebind(t *testing.T) {
	win, input, probe := refreshIMFixture(t)
	old := probe.client
	input.im = NewInputMethodContext()
	var received []string
	input.im.ConnectCommit(func(commit InputMethodCommitRequest, accepted *bool) {
		*accepted = true
		received = append(received, commit.Text)
	})
	probe.installed = func(c *platform.InputMethodClient) {
		if !c.Apply(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "new"}) {
			t.Error("新绑定拒绝了合法输入")
		}
	}
	probe.reset = func() { RefreshInputMethod(input) }
	RefreshInputMethod(input)
	probe.reset, probe.installed = nil, nil
	if probe.resets != 1 || probe.client == old || win.FocusedWidget() != input ||
		old.Apply(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "late"}) ||
		len(received) != 1 || received[0] != "new" {
		t.Fatal("重入时的绑定或提交归属错误", probe.resets, received)
	}
}

func TestRefreshInputMethodDuringFocusNotification(t *testing.T) {
	win, input, probe := refreshIMFixture(t)
	win.SetFocusedWidget(nil)
	input.ConnectFocused(func(focused bool) {
		if focused {
			input.im = nil
			RefreshInputMethod(input)
		}
	})
	win.SetFocusedWidget(input)
	if win.activeIM != nil || probe.enabled || win.FocusedWidget() != input {
		t.Fatal("焦点通知后的只读策略未生效")
	}
}

func (w *reentrantInputMethodClient) InputMethodContext() InputMethodContext {
	if w.query != nil {
		w.query()
	}
	return w.im
}

func TestCommitTextRechecksHostAfterIMClientQuery(t *testing.T) {
	for _, action := range []string{"destroy", "modal", "change-focus"} {
		t.Run(action, func(t *testing.T) {
			win := testWindowWithSurface(&window{})
			input := &reentrantInputMethodClient{im: NewInputMethodContext()}
			input.SetFocusable(true)
			win.SetWidget(input)
			win.SetFocusedWidget(input)
			commits := 0
			input.im.ConnectCommit(func(_ InputMethodCommitRequest, accepted *bool) { *accepted = true; commits++ })
			input.query = func() {
				input.query = nil
				switch action {
				case "destroy":
					win.Destroy()
				case "modal":
					win.SetModalTarget(&popover{})
				case "change-focus":
					win.SetFocusedWidget(nil)
				}
			}
			if err := win.CommitText("stale"); err == nil || commits != 0 {
				t.Fatal("input survived reentrant loss of lifetime, ownership or focus")
			}
		})
	}
}

func TestPopoverKeyboardRejectsLostModalOwnership(t *testing.T) {
	win := testWindowWithSurface(&window{})
	first := &popover{owner: win, visible: true, modal: true}
	second := &popover{owner: win, visible: true, modal: true}
	win.SetModalTarget(second)
	if err := first.DispatchEvent(events.KeyEvent{EventType: events.KeyDown, Key: events.KeyArrowDown}); err == nil {
		t.Fatal("old modal popup accepted keyboard input belonging to another popup")
	}
	if err := second.DispatchEvent(events.KeyEvent{EventType: events.KeyDown, Key: events.KeyArrowDown}); err != nil {
		t.Fatal(err)
	}
}

func TestPointerFocusPolicyPreservesInputMethodAndSelection(t *testing.T) {
	input, win, _ := newInputFixture(t, "before")
	win.SetWidget(nil)
	root := newTestWidget()
	root.Arrange(geometry.Rect(0, 0, 300, 100))
	root.AddChild(input)
	button := NewButton()
	button.SetFocusOnPointer(false)
	root.AddChild(button)
	win.SetWidget(root)
	input.Arrange(geometry.Rect(0, 0, 80, 40))
	button.Arrange(geometry.Rect(100, 0, 80, 40))
	win.SetFocusedWidget(input)
	input.SetSelection(TextSelection{Anchor: 2, Caret: 4})
	win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodPreedit, Text: "候选", Caret: len("候")})
	preedit, selection, im := input.preedit, input.Selection(), win.activeIM
	if preedit == nil {
		t.Fatal("前置预编辑未建立")
	}
	lost, clicked := 0, 0
	input.ConnectFocused(func(focused bool) {
		if !focused {
			lost++
		}
	})
	button.ConnectClicked(func() { clicked++ })
	for _, kind := range []events.EventType{events.PointerDown, events.PointerUp} {
		if err := win.DispatchEvent(events.PointerEvent{EventType: kind, Button: events.PointerButtonLeft, Position: geometry.Point{X: 110, Y: 10}}); err != nil {
			t.Fatal(err)
		}
	}
	if lost != 0 || clicked != 1 || win.FocusedWidget() != input || win.activeIM != im || input.preedit != preedit || input.Selection() != selection {
		t.Fatal("点击期间切换了焦点、IME、预编辑或选区")
	}
	input.SetFocusOnPointer(false)
	if win.FocusedWidget() != input || win.activeIM != im || lost != 0 {
		t.Fatal("指针配置修改清除了已有焦点")
	}
	root.SetCanContainFocus(false)
	if win.FocusedWidget() != nil || win.activeIM != nil || input.preedit != nil || lost != 1 {
		t.Fatal("关闭准入没有正常解除IME和预编辑")
	}
	root.SetCanContainFocus(false)
	root.SetCanContainFocus(true)
	if lost != 1 || win.FocusedWidget() != nil {
		t.Fatal("重复配置发送失焦，或恢复配置自动聚焦")
	}
}

// 使用与生产窗口相同的绑定，保留旧客户端以模拟平台延迟回调。
func imeBinding(t *testing.T, text string) (*window, *TextInput, *platform.InputMethodClient) {
	t.Helper()
	win := testWindowWithSurface(&window{})
	probe := new(refreshIMProbe)
	win.inputMethod = probe
	input := NewTextInput()
	input.SetText(text)
	win.SetWidget(input)
	if !win.SetFocusedWidget(input) || probe.client == nil {
		t.Fatal("未绑定编辑器")
	}
	t.Cleanup(win.Destroy)
	return win, input, probe.client
}

func TestIMEProjectedQueriesAndFinish(t *testing.T) {
	_, field, c := imeBinding(t, "a中z")
	field.SetSelection(TextSelection{Anchor: 4, Caret: 1})
	if !c.Apply(platform.InputMethodResult{Kind: platform.InputMethodPreedit, Text: "ni", Anchor: 0, Caret: 2, HasSelection: true}) {
		t.Fatal("组合失败")
	}
	s := mustIMState(t, c)
	if s.Length != 4 || s.Anchor != 1 || s.Caret != 3 || s.ComposingStart != 1 || s.ComposingEnd != 3 || field.Text() != "a中z" || mustIMText(t, c, 0, 4) != "aniz" {
		t.Fatal("预编辑泄漏或范围错误", s, field.Text(), mustIMText(t, c, 0, 4))
	}
	if !c.Apply(platform.InputMethodResult{Kind: platform.InputMethodCancel}) || field.Text() != "a中z" || field.Selection() != (TextSelection{Anchor: 4, Caret: 1}) {
		t.Fatal("取消未还原反向选区")
	}
	c.Apply(platform.InputMethodResult{Kind: platform.InputMethodPreedit, Text: "你好", Caret: 3})
	if !c.Apply(platform.InputMethodResult{Kind: platform.InputMethodFinish}) || field.Text() != "a你好z" || field.Selection().Caret != 4 {
		t.Fatal("结束组合丢失文本或光标", field.Text(), field.Selection())
	}
	field.undo(false)
	if field.Text() != "a中z" {
		t.Fatal("组合未作为一次操作撤销")
	}
}

func TestIMEBlurAndStaleClient(t *testing.T) {
	win, field, c := imeBinding(t, "abc")
	c.Apply(platform.InputMethodResult{Kind: platform.InputMethodSetComposingText, Text: "hi", HasSelection: true, Anchor: 2, Caret: 2})
	win.SetFocusedWidget(nil)
	if field.Text() != "abchi" {
		t.Fatal("移动输入法的待确认单词在切换焦点时被丢弃", field.Text())
	}
	win.SetFocusedWidget(field)
	if c.Apply(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "stale"}) || staleIMText(c) || field.Text() != "abchi" {
		t.Fatal("失效客户端操作了新会话")
	}
	fresh := win.imClient
	fresh.Apply(platform.InputMethodResult{Kind: platform.InputMethodPreedit, Text: "x", Caret: 1})
	win.SetFocusedWidget(nil)
	if field.Text() != "abchi" {
		t.Fatal("普通桌面预编辑在失焦时被误提交")
	}
}

func TestIMESelectionReplacementAndSurroundingDelete(t *testing.T) {
	_, field, c := imeBinding(t, "a你好z")
	if c.Apply(platform.InputMethodResult{Kind: platform.InputMethodSelect, Anchor: 3, Caret: 4}) {
		t.Fatal("接受了切开 UTF-8 的位置")
	}
	if !c.Apply(platform.InputMethodResult{Kind: platform.InputMethodSelect, Anchor: 7, Caret: 1}) {
		t.Fatal("反向选择失败")
	}
	if !c.Apply(platform.InputMethodResult{Kind: platform.InputMethodDeleteSurrounding, Start: 0, End: 8}) || field.Text() != "你好" || field.Selection() != (TextSelection{Anchor: 6, Caret: 0}) {
		t.Fatal("未保留反向选区", field.Text(), field.Selection())
	}
	field.undo(false)
	if field.Text() != "a你好z" {
		t.Fatal("两侧删除未合并成一个撤销步骤")
	}
	if !c.Apply(platform.InputMethodResult{Kind: platform.InputMethodReplace, Start: 1, End: 7, Text: "😀"}) || field.Text() != "a😀z" || field.Selection().Caret != 5 {
		t.Fatal("替换错误", field.Text(), field.Selection())
	}
	field.SetReadOnly(true)
	if c.Apply(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "bad"}) {
		t.Fatal("只读编辑器接受了提交")
	}
}

func TestIMEReconvertAndCancel(t *testing.T) {
	_, field, c := imeBinding(t, "abcde")
	if !c.Apply(platform.InputMethodResult{Kind: platform.InputMethodMark, Start: 1, End: 3}) || mustIMState(t, c).Caret != 5 || mustIMText(t, c, 0, 5) != "abcde" {
		t.Fatal("标记原有范围改变了选区", mustIMState(t, c))
	}
	c.Apply(platform.InputMethodResult{Kind: platform.InputMethodPreedit, Text: "中", Caret: 3})
	if mustIMText(t, c, 0, 6) != "a中de" {
		t.Fatal("重新组合没有替换指定范围")
	}
	c.Apply(platform.InputMethodResult{Kind: platform.InputMethodCancel})
	if field.Selection().Caret != 5 || field.Text() != "abcde" {
		t.Fatal("取消重新组合没有还原原始光标")
	}
}

func TestIMEFilterAndReentrantFocus(t *testing.T) {
	win, field, c := imeBinding(t, "ab")
	field.SetInputFilter(func(textedit.Input) (string, bool) { return "", false })
	if c.Apply(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "no"}) || field.Text() != "ab" {
		t.Fatal("过滤拒绝后返回成功或写入文本")
	}
	field.SetInputFilter(func(textedit.Input) (string, bool) { win.SetFocusedWidget(nil); return "stale", true })
	if c.Apply(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "old"}) || field.Text() != "ab" {
		t.Fatal("过滤回调切换焦点后旧提交仍生效")
	}
}

func TestIMEDeleteAroundProjectionAndReset(t *testing.T) {
	_, field, c := imeBinding(t, "A你好B")
	field.SetSelection(TextSelection{Anchor: 1, Caret: 7})
	c.Apply(platform.InputMethodResult{Kind: platform.InputMethodSetComposingText, Text: "t", Caret: 1})
	if !c.Apply(platform.InputMethodResult{Kind: platform.InputMethodDeleteSurrounding, Start: 0, End: 3}) || mustIMText(t, c, 0, 1) != "t" || mustIMState(t, c).ComposingStart != 0 || field.Text() != "你好" {
		t.Fatal("删除组合区两侧时丢失了投影或修改了选区", field.Text(), mustIMState(t, c))
	}
	field.InputMethodContext().Reset()
	if mustIMState(t, c).ComposingStart != -1 || mustIMText(t, c, 0, 6) != "你好" || field.Selection() != (TextSelection{Anchor: 0, Caret: 6}) {
		t.Fatal("显式重置应取消组合并恢复选区", mustIMState(t, c))
	}
}

func TestIMEClientModalIsolation(t *testing.T) {
	win, field, c := imeBinding(t, "start")
	c.Apply(platform.InputMethodResult{Kind: platform.InputMethodSetComposingText, Text: "word", Caret: 4})
	win.SetModalTarget(&shortcutModal{})
	if c.Apply(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "late"}) || win.imClient != nil {
		t.Fatal("模态窗口未中止输入")
	}
	win.SetModalTarget(nil)
	if win.imClient == nil || win.imClient == c || mustIMState(t, win.imClient).ComposingStart != -1 || field.Text() != "start" {
		t.Fatal("恢复输入后保留了已经撤销的组合", field.Text(), field.preedit)
	}
}

// 过滤器拒绝本次输入，另一个观察者恰好修改一次模型。版本号变化不能证明提交成功。
func TestIMERejectedCommitWithIndependentChange(t *testing.T) {
	for _, tc := range []struct {
		name string
		kind platform.InputMethodKind
	}{
		{"Commit", platform.InputMethodCommit},
		{"Finish", platform.InputMethodFinish},
		{"Submit", platform.InputMethodSubmit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, f, c := imeBinding(t, "abc")
			f.SetSelection(TextSelection{Anchor: 3, Caret: 0})
			f.SetInputFilter(func(textedit.Input) (string, bool) { return "", false })
			submits, commits := 0, 0
			f.ConnectSubmit(func() { submits++ })
			observe := func(accepted *bool) {
				if *accepted {
					t.Error("过滤拒绝后观察者收到成功结果")
				}
				commits++
				f.SetText("app")
			}
			im := f.InputMethodContext()
			im.ConnectCommit(func(_ InputMethodCommitRequest, accepted *bool) { observe(accepted) })
			im.ConnectPreedit(func(r InputMethodPreeditRequest, accepted *bool) {
				if r.Kind == InputMethodPreeditFinish {
					observe(accepted)
				}
			})
			im.ConnectSubmit(observe)
			if !c.Apply(platform.InputMethodResult{Kind: platform.InputMethodPreedit, Text: "xyz", Caret: 1}) {
				t.Fatal("未建立预编辑")
			}
			op := platform.InputMethodResult{Kind: tc.kind}
			if tc.kind == platform.InputMethodCommit {
				op.Text = "xyz"
				op.Composed = true
			}
			accepted := c.Apply(op)
			if accepted || commits != 1 || submits != 0 || f.Text() != "app" || f.Selection() != (TextSelection{Anchor: 3, Caret: 3}) {
				t.Fatalf("误判提交或覆盖了应用选区：accepted=%v commits=%d submits=%d text=%q selection=%+v", accepted, commits, submits, f.Text(), f.Selection())
			}
		})
	}
}

// 过滤后字节数相同也不能沿用旧的字节偏移。原光标 1 落在新字的 UTF-8 编码内部。
func TestIMEFinishFilteredSelection(t *testing.T) {
	_, f, c := imeBinding(t, "abc")
	before := TextSelection{Anchor: 3, Caret: 0}
	f.SetSelection(before)
	f.SetInputFilter(func(textedit.Input) (string, bool) { return "中", true })
	if !c.Apply(platform.InputMethodResult{Kind: platform.InputMethodPreedit, Text: "xyz", Caret: 1}) ||
		!c.Apply(platform.InputMethodResult{Kind: platform.InputMethodFinish}) || f.Text() != "中" ||
		f.Selection() != (TextSelection{Anchor: 3, Caret: 3}) {
		t.Fatal("转换后的光标位置错误", f.Text(), f.Selection())
	}
	f.undo(false)
	if f.Text() != "abc" || f.Selection() != before {
		t.Fatal("撤销未还原反向选区", f.Text(), f.Selection())
	}
}

func TestIMEDocumentCompositionTabFocus(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mods   events.Modifiers
		second bool
	}{
		{"Tab", 0, true}, {"ShiftTab", events.ModifierShift, true}, {"Single", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			win := testWindowWithSurface(&window{})
			t.Cleanup(win.Destroy)
			probe := new(refreshIMProbe)
			win.inputMethod = probe
			root := newTestWidget()
			first, second := NewTextInput(), NewTextInput()
			root.AddChild(first)
			if tc.second {
				root.AddChild(second)
			}
			win.SetWidget(root)
			if !win.SetFocusedWidget(first) || probe.client == nil {
				t.Fatal("未绑定")
			}
			c := probe.client
			if !c.Apply(platform.InputMethodResult{Kind: platform.InputMethodSetComposingText, Text: "hello", Caret: 5}) {
				t.Fatal("未建立组合")
			}
			editorKey(t, win, events.KeyTab, tc.mods)
			if !tc.second {
				if win.FocusedWidget() != first || probe.client != c || mustIMState(t, c).ComposingStart != 0 || first.Text() != "" {
					t.Fatal("未换焦时提前结束组合")
				}
				return
			}
			if win.FocusedWidget() != second || probe.client == c || first.Text() != "hello" || second.Text() != "" {
				t.Fatal("Tab 换焦时文字丢失或误投", first.Text(), second.Text())
			}
		})
	}
}

// 只有编辑器自己处理的导航才能结束文档内组合，原生选区调整仍属于组合的一部分。
func TestIMEComposingNavigation(t *testing.T) {
	for _, tc := range []struct {
		name  string
		key   events.Key
		caret int
	}{
		{"Left", events.KeyArrowLeft, 1},
		{"Right", events.KeyArrowRight, 3},
		{"Home", events.KeyHome, 0},
		{"End", events.KeyEnd, 3},
		{"Enter", events.KeyEnter, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setTestApplication(t, &editorTypography{})
			win, f, c := imeBinding(t, "abc")
			f.Arrange(geometry.Rect(0, 0, 100, 40))
			before := TextSelection{Anchor: 3, Caret: 0}
			f.SetSelection(before)
			changes, submits := 0, 0
			f.ConnectText(func(string) { changes++ })
			f.ConnectSubmit(func() { submits++ })
			if !c.Apply(platform.InputMethodResult{Kind: platform.InputMethodSetComposingText, Text: "xyz", Caret: 3}) ||
				!c.Apply(platform.InputMethodResult{Kind: platform.InputMethodSelect, Anchor: 2, Caret: 2}) {
				t.Fatal("建立组合或调整组合选区失败")
			}
			editorKey(t, win, events.KeyArrowUp, 0)
			if mustIMState(t, c).ComposingStart != 0 || changes != 0 || f.Text() != "abc" {
				t.Fatal("未消费的按键提前结束了组合")
			}
			editorKey(t, win, tc.key, 0)
			if f.Text() != "xyz" || f.Selection() != (TextSelection{Anchor: tc.caret, Caret: tc.caret}) ||
				mustIMState(t, c).ComposingStart != -1 || changes != 1 || (tc.key == events.KeyEnter) != (submits == 1) {
				t.Fatal("导航结果错误", f.Text(), f.Selection(), changes, submits)
			}
			editorKey(t, win, events.KeyZ, textCommandModifier())
			if f.Text() != "abc" || f.Selection() != before {
				t.Fatal("撤销没有恢复反向选区", f.Text(), f.Selection())
			}
		})
	}
}

func TestIMEComposingTabInsertion(t *testing.T) {
	f, w, _ := newEditorFixture(t, "")
	w.SetFocusedWidget(nil)
	probe := new(refreshIMProbe)
	w.inputMethod = probe
	w.SetFocusedWidget(f)
	f.SetAcceptsTab(true)
	if !probe.client.Apply(platform.InputMethodResult{Kind: platform.InputMethodSetComposingText, Text: "word", Caret: 4}) {
		t.Fatal("未建立组合")
	}
	editorKey(t, w, events.KeyTab, 0)
	if f.Model().Text() != "word\t" || w.FocusedWidget() != f {
		t.Fatal("未在组合后插入制表符", f.Model().Text())
	}
}

func TestIMEComposingRangeUndo(t *testing.T) {
	for _, before := range []TextSelection{{Anchor: 5, Caret: 5}, {Anchor: 3, Caret: 1}} {
		win, f, c := imeBinding(t, "abcde")
		f.SetSelection(before)
		if !c.Apply(platform.InputMethodResult{Kind: platform.InputMethodMark, Start: 1, End: 3}) ||
			!c.Apply(platform.InputMethodResult{Kind: platform.InputMethodReplace, Start: 1, End: 3, Text: "新"}) ||
			mustIMText(t, c, 0, 6) != "a新de" || f.Text() != "abcde" {
			t.Fatal("标记区替换未保留投影")
		}
		win.SetFocusedWidget(nil)
		if f.Text() != "a新de" {
			t.Fatal("换焦丢失标记区替换", f.Text())
		}
		f.undo(false)
		if f.Text() != "abcde" || f.Selection() != before {
			t.Fatal("撤销错误使用标记范围替代原选区", f.Text(), f.Selection(), before)
		}
	}
}

func TestIMEComposingWindowActivation(t *testing.T) {
	for _, kind := range []platform.InputMethodKind{platform.InputMethodPreedit, platform.InputMethodSetComposingText} {
		w, f, c := imeBinding(t, "a")
		if err := w.DispatchEvent(events.FocusEvent{Focused: true}); err != nil {
			t.Fatal(err)
		}
		if !c.Apply(platform.InputMethodResult{Kind: kind, Text: "word", Caret: 4}) {
			t.Fatal("未建立组合")
		}
		if err := w.DispatchEvent(events.FocusEvent{Focused: false}); err != nil {
			t.Fatal(err)
		}
		want := "a"
		if kind == platform.InputMethodSetComposingText {
			want = "aword"
		}
		if f.Text() != want || w.FocusedWidget() != f || mustIMState(t, c).ComposingStart != -1 {
			t.Fatal("失活改变绑定或错误处理组合", kind, f.Text())
		}
		if err := w.DispatchEvent(events.FocusEvent{Focused: true}); err != nil {
			t.Fatal(err)
		}
		if !c.Apply(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "!"}) || f.Text() != want+"!" {
			t.Fatal("重新激活未恢复正常输入", f.Text())
		}
	}
}

// 同一个控件在 Reset 回调中失焦又重新获得焦点，新绑定与正在撤销的旧绑定不同。
func TestIMERebindSameEditorDuringReset(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  func(*TextInput)
	}{
		{"Selection", func(f *TextInput) { f.SetSelection(TextSelection{}) }},
		{"Text", func(f *TextInput) { f.SetText("stale") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, f, old := imeBinding(t, "a")
			probe := w.inputMethod.(*refreshIMProbe)
			if !old.Apply(platform.InputMethodResult{Kind: platform.InputMethodPreedit, Text: "old", Caret: 3}) {
				t.Fatal("建立预编辑失败")
			}
			probe.reset = func() {
				w.SetFocusedWidget(nil)
				w.SetFocusedWidget(f)
			}
			probe.installed = func(client *platform.InputMethodClient) {
				if !client.Apply(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "b"}) {
					t.Error("同一控件的新绑定未接收输入")
				}
			}
			tc.set(f)
			probe.reset, probe.installed = nil, nil
			if probe.resets != 1 || probe.client == old || f.Text() != "ab" || f.Selection() != (TextSelection{Anchor: 2, Caret: 2}) {
				t.Fatal("旧重置覆盖了新绑定的输入或选区", probe.resets, f.Text(), f.Selection())
			}
		})
	}
}

func TestIMESignalClientComposition(t *testing.T) {
	_, input, probe := refreshIMFixture(t)
	preedits, commits := 0, 0
	input.im.ConnectPreedit(func(p InputMethodPreeditRequest, accepted *bool) {
		*accepted = true
		text, caret := p.Text, p.Selection.Caret
		preedits++
		if text != "ab" || caret != 1 || !input.im.hasPreedit() {
			t.Error("基础客户端的预编辑内容或状态错误", text, caret)
		}
	})
	input.im.ConnectCommit(func(commit InputMethodCommitRequest, accepted *bool) {
		*accepted = true
		commits++
		if commit.Text != "中" || !commit.Composed || input.im.hasPreedit() {
			t.Error("基础客户端的提交内容或状态错误", commit)
		}
	})
	if !probe.client.Apply(platform.InputMethodResult{Kind: platform.InputMethodSetComposingText, Text: "ab", Caret: 1}) ||
		!probe.client.Apply(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "中", Composed: true}) ||
		preedits != 1 || commits != 1 {
		t.Fatal("基础客户端未按次接收操作", preedits, commits)
	}
}

func TestIMEExplicitResetKeepsBinding(t *testing.T) {
	w, f, c := imeBinding(t, "a")
	probe := w.inputMethod.(*refreshIMProbe)
	if !c.Apply(platform.InputMethodResult{Kind: platform.InputMethodSetComposingText, Text: "word", Caret: 4}) {
		t.Fatal("未建立组合")
	}
	probe.reset = func() {
		if c.Apply(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "tail"}) ||
			c.Apply(platform.InputMethodResult{Kind: platform.InputMethodPreedit}) {
			t.Error("显式重置期间接受了尾随编辑")
		}
	}
	f.InputMethodContext().Reset()
	probe.reset = nil
	if probe.resets != 1 || c != probe.client || mustIMState(t, c).ComposingStart != -1 || f.Text() != "a" ||
		!c.Apply(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "b"}) || f.Text() != "ab" {
		t.Fatal("显式重置未取消组合或破坏了原绑定", probe.resets, f.Text())
	}
}

func TestIMEMarkSelectionDuringNotification(t *testing.T) {
	_, f, c := imeBinding(t, "abcde")
	f.InputMethodContext().ConnectPreedit(func(r InputMethodPreeditRequest, accepted *bool) {
		if r.Kind != InputMethodPreeditMark {
			return
		}
		if state := mustIMState(t, c); state.Anchor != 5 || state.Caret != 5 || state.ComposingStart != 1 || state.ComposingEnd != 3 {
			t.Error("标记通知暴露了临时选区", state)
		}
		if !c.Apply(platform.InputMethodResult{Kind: platform.InputMethodSelect, Anchor: 3, Caret: 2}) {
			t.Error("通知中调整选区失败")
		}
	})
	if !c.Apply(platform.InputMethodResult{Kind: platform.InputMethodMark, Start: 1, End: 3}) ||
		!c.Apply(platform.InputMethodResult{Kind: platform.InputMethodFinish}) ||
		f.Selection() != (TextSelection{Anchor: 3, Caret: 2}) || f.Text() != "abcde" {
		t.Fatal("标记操作覆盖了回调设置的选区", f.Selection())
	}
}

func TestIMEEnterRejectedComposition(t *testing.T) {
	w, f, c := imeBinding(t, "a")
	f.SetInputFilter(func(textedit.Input) (string, bool) { return "", false })
	submits := 0
	f.ConnectSubmit(func() { submits++ })
	if !c.Apply(platform.InputMethodResult{Kind: platform.InputMethodSetComposingText, Text: "word", Caret: 4}) {
		t.Fatal("未建立组合")
	}
	editorKey(t, w, events.KeyEnter, 0)
	if submits != 0 || f.Text() != "a" || mustIMState(t, c).ComposingStart != -1 {
		t.Fatal("拒绝后错误提交了表单或保留了组合", submits, f.Text())
	}
}

func mustIMState(t *testing.T, c *platform.InputMethodClient) platform.InputMethodState {
	t.Helper()
	s, ok := c.State()
	if !ok {
		t.Fatal("缺少编辑状态")
	}
	return s
}
func mustIMText(t *testing.T, c *platform.InputMethodClient, a, b int) string {
	t.Helper()
	s, ok := c.Text(a, b)
	if !ok {
		t.Fatal("缺少投影文字", a, b)
	}
	return s
}
func staleIMText(c *platform.InputMethodClient) bool {
	s, ok := c.Text(0, 1)
	return ok || s != ""
}

// NewInputMethodTestWindow 只为包外控件测试提供带原生输入法替身的公开窗口。
func NewInputMethodTestWindow(t *testing.T, im platform.InputMethod) Window {
	t.Helper()
	win := testWindowWithSurface(&window{})
	win.inputMethod = im
	t.Cleanup(win.Destroy)
	return win
}

// 过滤器内部短暂换焦或切换只读后，旧请求不能在同一个控件的新绑定中写入。
func TestIMEFilterRebindsSameEditor(t *testing.T) {
	for _, action := range []string{"focus", "readOnly"} {
		t.Run(action, func(t *testing.T) {
			win, field, old := imeBinding(t, "abc")
			field.SetInputFilter(func(textedit.Input) (string, bool) {
				if action == "focus" {
					win.SetFocusedWidget(nil)
					win.SetFocusedWidget(field)
				} else {
					field.SetReadOnly(true)
					field.SetReadOnly(false)
				}
				return "stale", true
			})
			if old.Apply(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "x"}) || win.imClient == old || field.Text() != "abc" {
				t.Fatal("旧请求覆盖了重新绑定的编辑目标", field.Text())
			}
			field.SetInputFilter(nil)
			if !win.imClient.Apply(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "!"}) || field.Text() != "abc!" {
				t.Fatal("新绑定无法输入", field.Text())
			}
		})
	}
}

// LatinIME 的普通退格会只请求删除光标前的一个码点。范围已换算成 UTF-8。
func TestIMEDeleteTrailingGrapheme(t *testing.T) {
	for _, tc := range []struct{ text, last string }{
		{"a", "a"}, {"中", "中"}, {"😀", "😀"}, {"e\u0301", "\u0301"},
		{"👩‍💻", "💻"}, {"👨‍👩‍👧‍👦", "👦"}, {"👍🏽", "🏽"}, {"🇨🇳", "🇳"}, {"1️⃣", "\u20e3"},
	} {
		t.Run(tc.text, func(t *testing.T) {
			text := "A" + tc.text + "B"
			_, field, c := imeBinding(t, text)
			end := len(text) - 1
			field.SetSelection(TextSelection{Anchor: end, Caret: end})
			var filtered TextRange
			field.SetInputFilter(func(in textedit.Input) (string, bool) {
				filtered = in.Range
				return in.Text, true
			})
			if !c.Apply(platform.InputMethodResult{Kind: platform.InputMethodDeleteSurrounding, Start: end - len(tc.last), End: end}) {
				t.Fatal("拒绝退格")
			}
			if field.Text() != "AB" || filtered != (TextRange{Start: 1, End: end}) || field.Selection() != (TextSelection{Anchor: 1, Caret: 1}) {
				t.Fatalf("退格未删除完整字素：文本 %q，过滤范围 %v，选区 %v", field.Text(), filtered, field.Selection())
			}
			field.undo(false)
			if field.Text() != text || field.Selection() != (TextSelection{Anchor: end, Caret: end}) {
				t.Fatal("一次撤销未恢复字素和选区", field.Text(), field.Selection())
			}
		})
	}
}

func TestIMEDeleteKeepsExactRanges(t *testing.T) {
	const text = "e\u0301x"
	for _, tc := range []struct {
		name       string
		selection  TextSelection
		start, end int
		want       string
	}{
		{"反向选区", TextSelection{Anchor: 4, Caret: 3}, 1, 4, "ex"},
		{"多个码点", TextSelection{Anchor: 4, Caret: 4}, 1, 4, "e"},
		{"两侧", TextSelection{Anchor: 3, Caret: 3}, 1, 4, "e"},
		{"仅后方", TextSelection{Anchor: 1, Caret: 1}, 1, 3, "ex"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, field, c := imeBinding(t, text)
			field.SetSelection(tc.selection)
			if !c.Apply(platform.InputMethodResult{Kind: platform.InputMethodDeleteSurrounding, Start: tc.start, End: tc.end}) || field.Text() != tc.want {
				t.Fatalf("意外扩大删除范围，得到 %q，预期 %q", field.Text(), tc.want)
			}
		})
	}

	_, field, c := imeBinding(t, text)
	if !c.Apply(platform.InputMethodResult{Kind: platform.InputMethodMark, Start: 3, End: 4}) ||
		!c.Apply(platform.InputMethodResult{Kind: platform.InputMethodDeleteSurrounding, Start: 1, End: 4}) ||
		mustIMText(t, c, 0, 2) != "ex" || mustIMState(t, c).ComposingStart != 1 {
		t.Fatal("组合期间改变了请求范围或丢失组合")
	}
	if field.Text() != "ex" {
		t.Fatal("原文与投影不同步", field.Text())
	}
}

func TestIMEDeleteObscuredGrapheme(t *testing.T) {
	const text = "A👩‍💻"
	_, field, c := imeBinding(t, text)
	field.SetObscured(true)
	field.SetInputFilter(func(in textedit.Input) (string, bool) {
		if in.Range != (TextRange{Start: 1, End: len(text)}) {
			t.Fatal("过滤器收到的源范围错误", in.Range)
		}
		return "", false
	})
	del := platform.InputMethodResult{Kind: platform.InputMethodDeleteSurrounding, Start: len("A👩‍"), End: len(text)}
	if c.Apply(del) || field.Text() != text {
		t.Fatal("拒绝删除后仍修改了密码")
	}
	field.SetInputFilter(nil)
	if !c.Apply(del) || field.Text() != "A" || field.Selection().Caret != 1 {
		t.Fatal("遮蔽改变了字素删除边界")
	}
}

func TestIMEDeleteTextViewLongGrapheme(t *testing.T) {
	// 字素跨越初始回看区。前面的连续旗帜还要求从正确的区域指示符奇偶位置开始分组。
	for _, tc := range []struct{ prefix, cluster, last string }{
		{"a\n" + strings.Repeat("x", 4096), "e" + strings.Repeat("\u0301", 80), "\u0301"},
		{"a\n" + strings.Repeat("🇨🇳", 20), "🇨🇳", "🇳"},
		{"a\n" + strings.Repeat("🇨🇳", 20), "🇨", "🇨"},
		{"a\n", strings.Repeat("👩‍", 12) + "💻", "💻"},
	} {
		w, _, _ := imeBinding(t, "")
		v := NewTextView()
		end := len(tc.prefix) + len(tc.cluster)
		v.SetModel(NewTextModel(tc.prefix + tc.cluster + "z"))
		w.SetWidget(v)
		if !w.SetFocusedWidget(v) || w.imClient == nil {
			t.Fatal("未绑定多行编辑器")
		}
		v.SetSelection(TextSelection{Anchor: end, Caret: end})
		if !w.imClient.Apply(platform.InputMethodResult{Kind: platform.InputMethodDeleteSurrounding, Start: end - len(tc.last), End: end}) ||
			v.Model().Text() != tc.prefix+"z" || v.Selection().Caret != len(tc.prefix) {
			t.Fatal("跨越回看区的删除边界错误", v.Selection(), len(tc.prefix))
		}
	}
}
