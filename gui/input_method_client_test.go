package gui_test

import (
	"testing"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/optional"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/platform"
)

// 包外控件只依赖 WidgetBase、自己的文本投影和公开信号。
type customEditor struct {
	gui.WidgetBase
	im       gui.InputMethodContext
	readOnly bool
}

func (v *customEditor) InputMethodContext() gui.InputMethodContext {
	if v.readOnly {
		return nil
	}
	return v.im
}

type inputProbe struct {
	client  *platform.InputMethodClient
	updates platform.InputMethodChanges
	caret   geometry.Rectangle
	resets  int
}

func (p *inputProbe) SetClient(c *platform.InputMethodClient)    { p.client = c }
func (p *inputProbe) SetCaretRect(r geometry.Rectangle)          { p.caret = r }
func (p *inputProbe) Update(changes platform.InputMethodChanges) { p.updates |= changes }
func (p *inputProbe) Reset()                                     { p.resets++ }
func (p *inputProbe) Destroy()                                   {}

func TestInputMethodExternalClient(t *testing.T) {
	p := new(inputProbe)
	w := gui.NewInputMethodTestWindow(t, p)
	im := gui.NewInputMethodContext()
	v := &customEditor{im: im}
	v.SetFocusable(true)
	z := gui.NewZoom()
	z.SetScale(2)
	z.SetChild(v)
	w.SetWidget(z)
	z.Arrange(geometry.Rect(10, 20, 160, 80))
	if !w.SetFocusedWidget(v) || p.client == nil {
		t.Fatal("未安装包外控件的输入绑定")
	}
	c := p.client
	if _, ok := c.State(); ok {
		t.Fatal("未提供状态时伪造了空文档")
	}
	if _, ok := c.Text(0, 0); ok {
		t.Fatal("未提供文字时伪造了空串")
	}
	if _, ok := c.PositionAt(geometry.Point{}); ok {
		t.Fatal("未命中时伪造了位置零")
	}
	if _, ok := c.CaretRect(0); ok {
		t.Fatal("无光标时伪造几何")
	}
	if c.Apply(platform.InputMethodResult{Kind: platform.InputMethodSubmit}) {
		t.Fatal("未处理的提交动作返回成功")
	}

	text := "A中B"
	s := gui.InputMethodState{Length: len(text), Selection: gui.TextSelection{Anchor: 4, Caret: 1}, Multiline: true}
	im.ConnectQueryState(func(out *optional.Optional[gui.InputMethodState]) { out.SetValue(s) })
	im.ConnectQueryText(func(r gui.TextRange, out *optional.Optional[string]) {
		if r.Start >= 0 && r.End >= r.Start && r.End <= len(text) {
			out.SetValue(text[r.Start:r.End])
		}
	})
	var edits int
	im.ConnectCommit(func(r gui.InputMethodCommitRequest, accepted *bool) {
		edits++
		if !r.Replacement.HasValue() || r.Replacement.Value() != (gui.TextRange{}) {
			t.Fatal("缺失范围与零范围混淆", r)
		}
		text = r.Text + text
		s.Length = len(text)
		s.Selection = gui.TextSelection{Anchor: 1, Caret: 1}
		*accepted = true
	})
	im.ConnectPreedit(func(r gui.InputMethodPreeditRequest, accepted *bool) {
		switch r.Kind {
		case gui.InputMethodPreeditMark:
			s.Composing.SetValue(r.Range)
		case gui.InputMethodPreeditCancel:
			s.Composing = optional.Empty[gui.TextRange]()
		default:
			return
		}
		*accepted = true
	})
	if !c.Apply(platform.InputMethodResult{Kind: platform.InputMethodMark, Start: 1, End: 4}) {
		t.Fatal("未收到标记")
	}
	if state, ok := c.State(); !ok || state.Anchor != 4 || state.Caret != 1 || state.ComposingStart != 1 || state.ComposingEnd != 4 || !state.Multiline {
		t.Fatal("反向选区或组合区错误", state)
	}
	im.ConnectDelete(func(r gui.InputMethodDeleteRequest, ok *bool) {
		if r.Kind != gui.InputMethodDeleteSurrounding || r.Before != (gui.TextRange{Start: 0, End: 1}) || r.After != (gui.TextRange{Start: 4, End: 5}) {
			t.Fatal("删除区域错误", r)
		}
	})
	if c.Apply(platform.InputMethodResult{Kind: platform.InputMethodDeleteSurrounding, Start: 0, End: 5}) {
		t.Fatal("拒绝删除后仍报告成功")
	}
	im.Reset()
	if p.resets != 1 || s.Composing.HasValue() || c != p.client {
		t.Fatal("取消未保留绑定")
	}
	if !c.Apply(platform.InputMethodResult{Kind: platform.InputMethodReplace, Text: "x"}) || edits != 1 {
		t.Fatal("未同步执行替换")
	}
	if state, ok := c.State(); !ok || state.Length != 6 || state.Anchor != 1 || state.Caret != 1 || state.ComposingStart != -1 {
		t.Fatal("无法立即读回编辑结果", state)
	}
	if v, ok := c.Text(2, 5); !ok || v != "中" {
		t.Fatal("按范围读取错误", v)
	}
	if v, ok := c.Text(0, 0); !ok || v != "" {
		t.Fatal("合法空串丢失", v)
	}
	im.Update(gui.InputMethodTextChanged | gui.InputMethodSelectionChanged | gui.InputMethodConfigChanged)
	if p.updates != platform.InputMethodTextChanged|platform.InputMethodSelectionChanged|platform.InputMethodConfigChanged {
		t.Fatal("状态同步缺失")
	}

	local := geometry.Rect(3, 4, 0, 9)
	im.ConnectQueryCaret(func(pos int, out *optional.Optional[geometry.Rectangle]) {
		if pos == 0 {
			out.SetValue(local)
		}
	})
	im.ConnectQueryPosition(func(point geometry.Point, out *optional.Optional[int]) {
		if point != local.Pos {
			t.Fatal("命中坐标未还原", point)
		}
		out.SetValue(0)
	})
	rects := []geometry.Rectangle{geometry.Rect(3, 4, 5, 9)}
	im.ConnectQuerySelection(func(r gui.TextRange, out *[]geometry.Rectangle) { *out = rects })
	im.SetCaretRect(local)
	want := geometry.Rect(16, 28, 0, 18)
	if got, ok := c.CaretRect(0); !ok || got != want || p.caret != want {
		t.Fatal("光标转换错误", got, p.caret)
	}
	if at, ok := c.PositionAt(want.Pos); !ok || at != 0 {
		t.Fatal("位置零未保留", at)
	}
	if out := c.SelectionRects(0, 1); len(out) != 1 || out[0] != geometry.Rect(16, 28, 10, 18) || rects[0].X != 3 {
		t.Fatal("几何换算错误或修改了控件的切片", out)
	}
	v.readOnly = true
	gui.RefreshInputMethod(v)
	if p.client != nil {
		t.Fatal("只读未解绑")
	}
	if _, ok := c.State(); ok {
		t.Fatal("旧绑定泄露状态")
	}
	v.readOnly = false
	gui.RefreshInputMethod(v)
	next := p.client
	if next == nil || next == c {
		t.Fatal("恢复编辑未重绑")
	}
	im.ConnectQueryState(func(*optional.Optional[gui.InputMethodState]) { w.Destroy() })
	if _, ok := next.State(); ok {
		t.Fatal("销毁后仍交付状态")
	}
}

func TestInputMethodSignalOrder(t *testing.T) {
	p := new(inputProbe)
	w := gui.NewInputMethodTestWindow(t, p)
	im := gui.NewInputMethodContext()
	v := &customEditor{im: im}
	v.SetFocusable(true)
	w.SetWidget(v)
	w.SetFocusedWidget(v)

	// 监测连接可以在处理者之前或之后，后续连接可修改同一次请求的反馈。
	var calls string
	im.ConnectSubmit(func(accepted *bool) {
		if *accepted {
			t.Error("沿用了上一轮的结果")
		}
		calls += "a"
	})
	handler := im.ConnectSubmit(func(accepted *bool) {
		calls += "b"
		*accepted = true
	})
	observer := im.ConnectSubmit(func(accepted *bool) {
		if *accepted {
			calls += "C"
		} else {
			calls += "c"
		}
	})
	check := func(order string, want bool) {
		t.Helper()
		calls = ""
		got := p.client.Apply(platform.InputMethodResult{Kind: platform.InputMethodSubmit})
		if got != want || calls != order {
			t.Fatalf("收到 %q/%v，预期 %q/%v", calls, got, order, want)
		}
	}
	check("abC", true)
	handler.Block()
	check("ac", false)
	handler.Unblock()
	observer.Disconnect()
	check("ab", true)
	im.ConnectSubmit(func(accepted *bool) {
		calls += "d"
		*accepted = false
	})
	check("abd", false)
}

func TestInputMethodEditAndQueryObservers(t *testing.T) {
	p := new(inputProbe)
	w := gui.NewInputMethodTestWindow(t, p)
	im := gui.NewInputMethodContext()
	v := &customEditor{im: im}
	v.SetFocusable(true)
	w.SetWidget(v)
	w.SetFocusedWidget(v)

	edits, observed := 0, 0
	im.ConnectSelection(func(s gui.TextSelection, accepted *bool) {
		edits++
		*accepted = true
	})
	im.ConnectSelection(func(s gui.TextSelection, accepted *bool) {
		if !*accepted || s.Anchor != 3 || s.Caret != 1 {
			t.Fatal("选区观察结果错误", s, *accepted)
		}
		observed++
	})
	im.ConnectDelete(func(r gui.InputMethodDeleteRequest, accepted *bool) { edits++ })
	im.ConnectDelete(func(r gui.InputMethodDeleteRequest, accepted *bool) {
		if *accepted || r.Kind != gui.InputMethodDeleteBackward {
			t.Fatal("未观察到拒绝的删除请求")
		}
		observed++
	})
	if !p.client.Apply(platform.InputMethodResult{Kind: platform.InputMethodSelect, Anchor: 3, Caret: 1}) ||
		p.client.Apply(platform.InputMethodResult{Kind: platform.InputMethodDeleteBackward}) || edits != 2 || observed != 2 {
		t.Fatal("监测丢失或重复执行", edits, observed)
	}
	im.ConnectQueryPosition(func(_ geometry.Point, result *optional.Optional[int]) { result.SetValue(0) })
	im.ConnectQueryPosition(func(_ geometry.Point, result *optional.Optional[int]) {
		if !result.HasValue() || result.Value() != 0 {
			t.Fatal("查询未保留前一连接的零值")
		}
		result.SetValue(1)
	})
	if pos, ok := p.client.PositionAt(geometry.Point{}); !ok || pos != 1 {
		t.Fatal("未采用最终查询结果", pos, ok)
	}
}

func TestInputMethodQueryCannotRetargetCommit(t *testing.T) {
	p := new(inputProbe)
	w := gui.NewInputMethodTestWindow(t, p)
	v := &customEditor{im: gui.NewInputMethodContext()}
	v.SetFocusable(true)
	w.SetWidget(v)
	w.SetFocusedWidget(v)
	calls := 0
	v.im.ConnectCommit(func(gui.InputMethodCommitRequest, *bool) { calls++ })
	v.im.ConnectQueryState(func(*optional.Optional[gui.InputMethodState]) {
		v.im = gui.NewInputMethodContext()
		gui.RefreshInputMethod(v)
	})
	if err := w.CommitText("x"); err == nil || calls != 0 {
		t.Fatal("状态查询期间换绑后仍交付了文字", err, calls)
	}
}

func TestInputMethodMissingAndRejectedRequests(t *testing.T) {
	p := new(inputProbe)
	w := gui.NewInputMethodTestWindow(t, p)
	im := gui.NewInputMethodContext()
	v := &customEditor{im: im}
	v.SetFocusable(true)
	w.SetWidget(v)
	w.SetFocusedWidget(v)
	c := p.client
	if c.Apply(platform.InputMethodResult{Kind: platform.InputMethodPreedit, Text: "pending"}) {
		t.Fatal("未连接的预编辑被接受")
	}
	calls := 0
	im.ConnectCommit(func(req gui.InputMethodCommitRequest, ok *bool) {
		calls++
		if req.Text == "outer" {
			if !c.Apply(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "inner"}) {
				t.Fatal("内层提交失败")
			}
			return
		}
		*ok = true
	})
	if err := w.CommitText("x"); err != nil || calls != 1 {
		t.Fatal("未处理的预编辑阻止了已确认的提交", err, calls)
	}
	if c.Apply(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "outer"}) || calls != 3 {
		t.Fatal("内层结果覆盖了外层拒绝", calls)
	}
}

func TestInputMethodExternalDeleteRange(t *testing.T) {
	p := new(inputProbe)
	w := gui.NewInputMethodTestWindow(t, p)
	im := gui.NewInputMethodContext()
	v := &customEditor{im: im}
	v.SetFocusable(true)
	w.SetWidget(v)
	const end = len("👩‍💻")
	im.ConnectQueryState(func(out *optional.Optional[gui.InputMethodState]) {
		out.SetValue(gui.InputMethodState{Length: end, Selection: gui.TextSelection{Anchor: end, Caret: end}})
	})
	im.ConnectDelete(func(r gui.InputMethodDeleteRequest, ok *bool) {
		*ok = r.Kind == gui.InputMethodDeleteSurrounding && r.Before == (gui.TextRange{Start: len("👩‍"), End: end}) && r.After == (gui.TextRange{Start: end, End: end})
	})
	if !w.SetFocusedWidget(v) || p.client == nil || !p.client.Apply(platform.InputMethodResult{Kind: platform.InputMethodDeleteSurrounding, Start: len("👩‍"), End: end}) {
		t.Fatal("包外编辑器必须收到原始码点删除范围")
	}
}
