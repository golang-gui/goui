package common

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

func TestClipboardDataFormatsAndCopies(t *testing.T) {
	const custom = "application/vnd.goui.test"
	var data ClipboardData
	input := []byte{0xff, 0, 0}
	data.SetBytes("Application/Vnd.Goui.Test", input)
	input[0] = 1
	data.SetText("")
	data.SetBytes(ClipboardHTML, nil)
	if got := data.Formats(); !slices.Equal(got, []string{custom, ClipboardHTML, ClipboardText}) {
		t.Fatalf("原生发布顺序或媒体类型归一化错误：%v", got)
	}
	if err := data.Validate(); err != nil {
		t.Fatal(err)
	}
	if text, ok := data.Text(); !ok || text != "" {
		t.Fatal("空文本表示丢失")
	}
	if html, ok := data.Bytes(ClipboardHTML); !ok || len(html) != 0 {
		t.Fatal("空 HTML 表示丢失")
	}
	if _, ok := data.Bytes("image/png"); ok {
		t.Fatal("返回了未提供的格式")
	}
	read, ok := data.Bytes(custom)
	if !ok || !bytes.Equal(read, []byte{0xff, 0, 0}) {
		t.Fatal("输入切片引用或尾部零字节处理错误")
	}
	read[0] = 2
	if got, _ := data.Bytes(custom); got[0] != 0xff {
		t.Fatal("读取结果仍引用剪贴板数据")
	}
}

func TestClipboardRejectsInvalidOffersAndRequests(t *testing.T) {
	if err := (ClipboardData{}).Validate(); err == nil {
		t.Fatal("空集合通过了写入校验")
	}
	if got, err := ClipboardFormats([]string{"TEXT/HTML", ClipboardText, ClipboardHTML}); err != nil ||
		!slices.Equal(got, []string{ClipboardHTML, ClipboardText}) {
		t.Fatalf("请求顺序或去重错误：%v, %v", got, err)
	}
	for _, bad := range []string{"", "CLIPBOARD", "text/*", "text/plain;charset=latin1", "application/" + strings.Repeat("x", 120)} {
		if _, err := ClipboardFormats([]string{bad}); err == nil {
			t.Fatalf("接受了无效请求 %q", bad)
		}
		var data ClipboardData
		data.SetBytes(bad, []byte("data"))
		if err := data.Validate(); err == nil {
			t.Fatalf("接受了无效写入 %q", bad)
		}
	}
	for _, bad := range [][]byte{{0xff}, {'a', 0, 'b'}} {
		for _, format := range []string{ClipboardHTML, ClipboardText} {
			var data ClipboardData
			data.SetBytes(format, bad)
			if err := data.Validate(); err == nil {
				t.Fatalf("%s 接受了无效文本 %q", format, bad)
			}
		}
	}
}
