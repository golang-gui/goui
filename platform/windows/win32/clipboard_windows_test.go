package win32

import (
	"bytes"
	"fmt"
	"testing"
)

func TestClipboardHTMLEncodesNativeByteOffsets(t *testing.T) {
	// 直接定位标记和已知 UTF-8 片段，独立检查编码头中的字节偏移。
	const fragment = "<b>中文 🧧</b>"
	wire := encodeClipboardHTML([]byte(fragment))
	contextStart := bytes.Index(wire, []byte("<html>"))
	start := bytes.Index(wire, []byte(fragment))
	end := start + len(fragment)
	expected := fmt.Sprintf("Version:1.0\r\nStartHTML:%010d\r\nEndHTML:%010d\r\nStartFragment:%010d\r\nEndFragment:%010d\r\n",
		contextStart, len(wire)-1, start, end)
	if start < 0 || wire[len(wire)-1] != 0 || !bytes.Equal(wire[:contextStart], []byte(expected)) {
		t.Fatalf("CF_HTML 头或尾部无效：%q", wire)
	}
}

func TestClipboardHTMLReadsExternalFragment(t *testing.T) {
	// 外部来源可省略上下文并采用 LF。保留原始片段，忽略尾部填充。
	const header = "Version:0.9\nStartHTML:-1\nEndHTML:-1\nStartFragment:%04d\nEndFragment:%04d\n"
	const fragment = "<b>外部 café</b>"
	start := len(fmt.Sprintf(header, 0, 0))
	wire := fmt.Sprintf(header, start, start+len(fragment)) + fragment + "\x00\x00"
	if got, err := decodeClipboardHTML([]byte(wire)); err != nil || string(got) != fragment {
		t.Fatalf("外部 HTML 结果 %q, %v", got, err)
	}
	for _, malformed := range []string{wire[:start+1], fmt.Sprintf(header, 4, 8) + fragment, fmt.Sprintf(header, start, start-1) + fragment} {
		if _, err := decodeClipboardHTML([]byte(malformed)); err == nil {
			t.Fatalf("接受无效片段边界：%q", malformed)
		}
	}
}
