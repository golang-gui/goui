package mobile

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/golang-gui/goui/platform/common"
)

// 在块边界放一个代理对。原生查询按 UTF-16，编辑器和回调按 UTF-8。
func TestInputOffsetsAndSurroundingText(t *testing.T) {
	prefix := strings.Repeat("a", blockSize-1)
	text := prefix + "😀中e\u0301"
	s := common.InputMethodState{Length: len(text), Anchor: len(text), Caret: len(prefix) + 4, ComposingStart: len(prefix), ComposingEnd: len(prefix) + 4}
	var got common.InputMethodResult
	var in Input
	in.Bind(&common.InputMethodClient{
		State: func() common.InputMethodState { return s },
		Text: func(start, end int) string {
			if start < 0 || end > len(text) || start > end {
				t.Fatal("读取越界", start, end)
			}
			for end < len(text) && !utf8.RuneStart(text[end]) {
				end--
			}
			return text[start:end]
		},
		Apply: func(r common.InputMethodResult) bool { got = r; return true },
	})
	want := len(prefix)
	state := in.State()
	if state.Length != want+5 || state.Caret != want+2 || state.Anchor != want+5 || state.ComposingStart != want || state.ComposingEnd != want+2 {
		t.Fatal("原生偏移错误", state)
	}
	if in.Text(want, want+3) != "😀中" || in.Text(want+1, want+3) != "中" || in.Text(want, want+1) != "" {
		t.Fatal("查询切开了代理对")
	}
	if !in.Edit(common.InputMethodSelect, want+3, want+2, "") || got.Anchor != want+7 || got.Caret != want+4 {
		t.Fatal("反向选区错误", got)
	}
	if !in.Edit(common.InputMethodSetComposingText, 2, 3, "😀你") || got.Anchor != 4 || got.Caret != 7 || got.Kind != common.InputMethodSetComposingText || !got.HasSelection {
		t.Fatal("组合内选区错误", got)
	}
	s.Anchor, s.Caret, s.ComposingStart, s.ComposingEnd = want+4, want+4, -1, -1
	if !in.DeleteSurrounding(1, 1, true) || got.Kind != common.InputMethodDeleteSurrounding || got.Start != want || got.End != want+7 {
		t.Fatal("按码点删除错误", got)
	}
	if !in.DeleteSurrounding(2, 1, false) || got.Start != want || got.End != want+7 {
		t.Fatal("按 UTF-16 删除错误", got)
	}
	s.Obscured = true
	if in.Text(0, 10) != "" {
		t.Fatal("密码明文进入原生查询")
	}
	in.Bind(nil)
	if in.Edit(common.InputMethodCommit, 0, 0, "late") || in.Text(0, 1) != "" {
		t.Fatal("已解除绑定的输入仍可访问编辑器")
	}
}

func TestInputIndexAfterEditAndRebind(t *testing.T) {
	text := strings.Repeat("x", blockSize*25)
	read := 0
	var in Input
	c := &common.InputMethodClient{
		State: func() common.InputMethodState {
			return common.InputMethodState{Length: len(text), Anchor: len(text), Caret: len(text), ComposingStart: -1, ComposingEnd: -1}
		},
		Text: func(a, b int) string { read += b - a; return text[a:b] },
		Apply: func(r common.InputMethodResult) bool {
			text += r.Text
			in.Changed(common.InputMethodTextChanged)
			return true
		},
	}
	in.Bind(c)
	if in.State().Length != len(text) {
		t.Fatal("长度错误")
	}
	read = 0
	in.Edit(common.InputMethodCommit, 0, 0, "😀")
	if in.State().Length != blockSize*25+2 || read > blockSize {
		t.Fatal("尾部输入重新扫描了未修改的前缀", read)
	}
	text = "新"
	in.Changed(common.InputMethodTextChanged)
	if in.State().Length != 1 {
		t.Fatal("外部文本修改未清理索引")
	}
	c.Apply = func(common.InputMethodResult) bool { in.Bind(nil); return true }
	if in.Edit(common.InputMethodCommit, 0, 0, "x") {
		t.Fatal("重入切换后旧连接仍然有效")
	}
}
