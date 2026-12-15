package android

import (
	"errors"
	"testing"

	"github.com/golang-gui/goui/platform/common"
)

func TestClipboardRepresentations(t *testing.T) {
	var d common.ClipboardData
	d.SetBytes(common.ClipboardHTML, []byte("<b>中文</b>"))
	if !errors.Is(validateClip(d), common.ErrUnsupported) {
		t.Fatal("HTML 缺少纯文本时不应发布")
	}
	d.SetText("")
	if err := validateClip(d); err != nil {
		t.Fatal("显式的空文本也属于有效表示", err)
	}
	d.SetBytes("application/vnd.example", nil)
	if !errors.Is(validateClip(d), common.ErrUnsupported) {
		t.Fatal("不能静默丢弃第三种表示")
	}
	var text common.ClipboardData
	text.SetText("OK")
	if err := validateClip(text); err != nil {
		t.Fatal(err)
	}
	text.SetBytes("image/png", nil)
	if !errors.Is(validateClip(text), common.ErrUnsupported) {
		t.Fatal("不能将非 HTML 的附加表示当作 HTML")
	}
	if validateClipboardHTML(make([]byte, (800<<10)+1)) == nil {
		t.Fatal("超出原生 HTML 上限")
	}
}

func TestClipboardReadMissingRepresentation(t *testing.T) {
	var data common.ClipboardData
	if err := validateClipRead(data); err != nil {
		t.Fatal("缺少请求格式应返回空数据", err)
	}
	data.SetBytes(common.ClipboardHTML, []byte{0})
	if validateClipRead(data) == nil {
		t.Fatal("非法表示不能当作缺失处理")
	}
}
