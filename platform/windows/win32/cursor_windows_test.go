package win32

import (
	"testing"

	"github.com/golang-gui/goui/platform/common"
	"github.com/golang-gui/goui/platform/windows/sdk/winapi"
)

func TestResizeCursorIDs(t *testing.T) {
	for shape, want := range map[common.CursorShape]winapi.LPWSTR{
		common.CursorResizeHorizontal:  winapi.IDC_SIZEWE,
		common.CursorResizeVertical:    winapi.IDC_SIZENS,
		common.CursorResizeNWSE:        winapi.IDC_SIZENWSE,
		common.CursorResizeNESW:        winapi.IDC_SIZENESW,
		common.CursorResizeLeft:        winapi.IDC_SIZEWE,
		common.CursorResizeRight:       winapi.IDC_SIZEWE,
		common.CursorResizeTop:         winapi.IDC_SIZENS,
		common.CursorResizeBottom:      winapi.IDC_SIZENS,
		common.CursorResizeTopLeft:     winapi.IDC_SIZENWSE,
		common.CursorResizeTopRight:    winapi.IDC_SIZENESW,
		common.CursorResizeBottomLeft:  winapi.IDC_SIZENESW,
		common.CursorResizeBottomRight: winapi.IDC_SIZENWSE,
	} {
		if got := cursorID(shape); got != want {
			t.Fatalf("shape %v: got %v want %v", shape, got, want)
		}
	}
}

func TestPopupCursorKeepsIndependentWindowOwnership(t *testing.T) {
	// 不调用原生光标 API；用独立句柄验证 Popup 解包与能力释放的归属。
	owner, native := &Window{hwnd: 1}, &Window{hwnd: 2}
	outer, err := newCursor(owner)
	if err != nil {
		t.Fatal(err)
	}
	inner, err := newCursor(&Popup{win: native, owner: owner})
	if err != nil {
		t.Fatal(err)
	}
	if inner.window != native || native.cursor != inner || owner.cursor != outer {
		t.Fatal("Popup Cursor 被绑定到 owner")
	}
	inner.Destroy()
	if native.cursor != nil || owner.cursor != outer {
		t.Fatal("Popup Cursor 释放影响 owner")
	}
	outer.Destroy()
}
