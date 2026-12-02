package xrandr

import (
	"runtime"

	"github.com/goexlib/cgo"
	"github.com/golang-gui/goui/platform/linux/libs/xlib"
)

var (
	lib                       = cgo.NewLazyLibrary("libXrandr.so.2")
	queryVersion              = lib.NewSymbol("XRRQueryVersion")
	getMonitors               = lib.NewSymbol("XRRGetMonitors")
	freeMonitors              = lib.NewSymbol("XRRFreeMonitors")
	queryExtension            = lib.NewSymbol("XRRQueryExtension")
	selectInput               = lib.NewSymbol("XRRSelectInput")
	updateConfiguration       = lib.NewSymbol("XRRUpdateConfiguration")
	getScreenResourcesCurrent = lib.NewSymbol("XRRGetScreenResourcesCurrent")
	freeScreenResources       = lib.NewSymbol("XRRFreeScreenResources")
	getCrtcInfo               = lib.NewSymbol("XRRGetCrtcInfo")
	freeCrtcInfo              = lib.NewSymbol("XRRFreeCrtcInfo")
)

// MonitorInfo mirrors XRRMonitorInfo (RandR 1.5).
type MonitorInfo struct {
	Name                xlib.Atom
	Primary, Automatic  int32
	NOutput             int32
	X, Y, Width, Height int32
	MWidth, MHeight     int32
	Outputs             *xlib.ID
}

func QueryVersion(d xlib.Display) (major, minor int32, ok bool) {
	if queryVersion.Find() != nil || getMonitors.Find() != nil || freeMonitors.Find() != nil {
		return
	}
	var pin runtime.Pinner
	pin.Pin(&major)
	pin.Pin(&minor)
	defer pin.Unpin()
	ret, _, _ := queryVersion.CallRaw(uintptr(d), uintptr(cgo.Pointer(&major)), uintptr(cgo.Pointer(&minor)))
	ok = ret != 0
	return
}

// GetMonitors returns an Xlib allocation; the caller must call FreeMonitors.
func GetMonitors(d xlib.Display, window xlib.Window, active bool) (*MonitorInfo, int32) {
	if getMonitors.Find() != nil {
		return nil, 0
	}
	var count int32
	ret := cgo.CallRet[*MonitorInfo](getMonitors.Addr(), d, window, int32(cgo.CBool(active)), &count)
	return ret, count
}

func FreeMonitors(monitors *MonitorInfo) { freeMonitors.CallRaw(uintptr(cgo.Pointer(monitors))) }

// ModeInfo mirrors XRRModeInfo. Clocks and totals describe the native mode.
type ModeInfo struct {
	ID                                  xlib.ID
	Width, Height                       uint32
	DotClock                            uintptr
	HSyncStart, HSyncEnd, HTotal, HSkew uint32
	VSyncStart, VSyncEnd, VTotal        uint32
	Name                                *byte
	NameLength                          uint32
	ModeFlags                           uintptr
}

// ScreenResources and CrtcInfo are Xlib-owned replies.
type ScreenResources struct {
	Timestamp, ConfigTimestamp uintptr
	NCrtc                      int32
	Crtcs                      *xlib.ID
	NOutput                    int32
	Outputs                    *xlib.ID
	NMode                      int32
	Modes                      *ModeInfo
}
type CrtcInfo struct {
	Timestamp     uintptr
	X, Y          int32
	Width, Height uint32
	Mode          xlib.ID
	Rotation      uint16
	NOutput       int32
	Outputs       *xlib.ID
	Rotations     uint16
	NPossible     int32
	Possible      *xlib.ID
}

const (
	ScreenChangeNotify     = 0
	Notify                 = 1
	ScreenChangeNotifyMask = 1 << 0
	CrtcChangeNotifyMask   = 1 << 1
	OutputChangeNotifyMask = 1 << 2
	Interlace              = 0x10
	DoubleScan             = 0x20
)

// QueryExtension returns the native event base, or false when unavailable.
func QueryExtension(d xlib.Display) (eventBase int32, ok bool) {
	if queryExtension.Find() != nil || getScreenResourcesCurrent.Find() != nil || getCrtcInfo.Find() != nil || selectInput.Find() != nil {
		return
	}
	var errorBase int32
	ok = cgo.CallRet[int32](queryExtension.Addr(), d, &eventBase, &errorBase) != 0
	return
}
func SelectInput(d xlib.Display, w xlib.Window, mask int32) { cgo.Call(selectInput.Addr(), d, w, mask) }
func GetScreenResourcesCurrent(d xlib.Display, w xlib.Window) *ScreenResources {
	return cgo.CallRet[*ScreenResources](getScreenResourcesCurrent.Addr(), d, w)
}
func FreeScreenResources(r *ScreenResources) { cgo.Call(freeScreenResources.Addr(), r) }
func GetCrtcInfo(d xlib.Display, r *ScreenResources, crtc xlib.ID) *CrtcInfo {
	return cgo.CallRet[*CrtcInfo](getCrtcInfo.Addr(), d, r, crtc)
}
func FreeCrtcInfo(r *CrtcInfo) { cgo.Call(freeCrtcInfo.Addr(), r) }

// UpdateConfiguration refreshes Xlib's cached screen facts from a RandR event.
func UpdateConfiguration(event *xlib.Event) bool {
	return cgo.CallRet[int32](updateConfiguration.Addr(), event) != 0
}
