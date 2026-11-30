package xfixes

import (
	"github.com/goexlib/cgo"
	"github.com/golang-gui/goui/platform/linux/libs/xlib"
)

var (
	library              = cgo.NewLazyLibrary("libXfixes.so.3")
	queryExtension       = library.NewSymbol("XFixesQueryExtension")
	queryVersion         = library.NewSymbol("XFixesQueryVersion")
	selectSelectionInput = library.NewSymbol("XFixesSelectSelectionInput")
)

const (
	SelectionNotify                  = 0
	SetSelectionOwnerNotifyMask      = 1 << 0
	SelectionWindowDestroyNotifyMask = 1 << 1
	SelectionClientCloseNotifyMask   = 1 << 2
)

func QuerySelectionNotify(d xlib.Display) (xlib.EventType, bool) {
	if queryExtension.Find() != nil || queryVersion.Find() != nil || selectSelectionInput.Find() != nil {
		return 0, false
	}
	var eventBase, errorBase, major, minor int32
	if cgo.CallRet[int32](queryExtension.Addr(), d, cgo.Pointer(&eventBase), cgo.Pointer(&errorBase)) == 0 ||
		cgo.CallRet[int32](queryVersion.Addr(), d, cgo.Pointer(&major), cgo.Pointer(&minor)) == 0 || major < 1 {
		return 0, false
	}
	return xlib.EventType(eventBase + SelectionNotify), true
}

func SelectSelectionInput(d xlib.Display, window xlib.Window, selection xlib.Atom, mask uint) {
	cgo.Call(selectSelectionInput.Addr(), d, window, selection, mask)
}
