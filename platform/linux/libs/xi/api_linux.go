package xi

import (
	"github.com/goexlib/cgo"
	"github.com/golang-gui/goui/platform/linux/libs/xlib"
	"unsafe"
)

var (
	lib            = cgo.NewLazyLibrary("libXi.so.6")
	queryVersion   = lib.NewSymbol("XIQueryVersion")
	selectEvents   = lib.NewSymbol("XISelectEvents")
	queryDevice    = lib.NewSymbol("XIQueryDevice")
	freeDeviceInfo = lib.NewSymbol("XIFreeDeviceInfo")
)

func QueryVersion(d xlib.Display) (major, minor int32, ok bool) {
	if queryVersion.Find() != nil {
		return
	}
	major, minor = 2, 4
	ok = cgo.CallRet[int32](queryVersion.Addr(), d, &major, &minor) == 0
	return
}

type EventMask struct {
	DeviceID, MaskLen int32
	Mask              *byte
}

func SelectEvents(d xlib.Display, w xlib.Window, device int32, types ...int32) int32 {
	mask := make([]byte, 5)
	for _, t := range types {
		if t >= 0 && int(t)/8 < len(mask) {
			mask[t/8] |= 1 << (t % 8)
		}
	}
	m := EventMask{DeviceID: device, MaskLen: int32(len(mask)), Mask: &mask[0]}
	return cgo.CallRet[int32](selectEvents.Addr(), d, w, &m, int32(1))
}

type DeviceInfo struct {
	DeviceID                             int32
	Name                                 *byte
	Use, Attachment, Enabled, NumClasses int32
	Classes                              **AnyClass
}
type AnyClass struct{ Type, SourceID int32 }
type TouchClass struct{ Type, SourceID, Mode, NumTouches int32 }
type ScrollClass struct {
	Type, SourceID, Number, ScrollType int32
	Increment                          float64
	Flags                              int32
}
type ValuatorClass struct {
	Type, SourceID, Number int32
	Label                  xlib.Atom
	Min, Max, Value        float64
	Resolution, Mode       int32
}

// QueryDevice returns native storage owned by the caller until FreeDeviceInfo.
func QueryDevice(d xlib.Display, device int32) (*DeviceInfo, int32) {
	var count int32
	ptr := cgo.CallRet[*DeviceInfo](queryDevice.Addr(), d, device, &count)
	return ptr, count
}
func FreeDeviceInfo(info *DeviceInfo) { cgo.Call(freeDeviceInfo.Addr(), info) }

const (
	AllDevices        = 0
	MasterPointer     = 1
	MasterKeyboard    = 2
	ValuatorClassType = 2
	ScrollClassType   = 3
	TouchClassType    = 8
	ScrollVertical    = 1
	ScrollHorizontal  = 2
	ScrollPreferred   = 1 << 1
	ButtonPress       = 4
	ButtonRelease     = 5
	Motion            = 6
	Enter             = 7
	Leave             = 8
	PointerEmulated   = 1 << 16
)

func DirectTouchDevices(d xlib.Display) []int32 {
	ptr, count := QueryDevice(d, AllDevices)
	if ptr == nil {
		return nil
	}
	defer FreeDeviceInfo(ptr)
	var result []int32
	for _, info := range unsafe.Slice(ptr, int(count)) {
		if info.Use == MasterPointer || info.Use == MasterKeyboard || info.Enabled == 0 {
			continue
		}
		for _, class := range unsafe.Slice(info.Classes, int(info.NumClasses)) {
			if class != nil && class.Type == TouchClassType && (*TouchClass)(unsafe.Pointer(class)).Mode == 1 {
				result = append(result, info.DeviceID)
				break
			}
		}
	}
	return result
}

type ModifierState struct{ Base, Latched, Locked, Effective int32 }
type ButtonState struct {
	MaskLen int32
	Mask    *byte
}
type ValuatorState struct {
	MaskLen int32
	Mask    *byte
	Values  *float64
}
type DeviceEvent struct {
	Type                         int32
	Serial                       uintptr
	SendEvent                    int32
	Display                      xlib.Display
	Extension, Evtype            int32
	Time                         xlib.Time
	DeviceID, SourceID, Detail   int32
	Root, Event, Child           xlib.Window
	RootX, RootY, EventX, EventY float64
	Flags                        int32
	Buttons                      ButtonState
	Valuators                    ValuatorState
	Mods, Group                  ModifierState
}

type PinchEvent struct {
	Type                                                            int32
	Serial                                                          uintptr
	SendEvent                                                       int32
	Display                                                         xlib.Display
	Extension, Evtype                                               int32
	Time                                                            xlib.Time
	DeviceID, SourceID, Detail                                      int32
	Root, Event, Child                                              xlib.Window
	RootX, RootY, EventX, EventY                                    float64
	DeltaX, DeltaY, DeltaUnaccelX, DeltaUnaccelY, Scale, DeltaAngle float64
	Flags                                                           int32
	Mods, Group                                                     ModifierState
}

const (
	AllMasterDevices   = 1
	TouchBegin         = 18
	TouchUpdate        = 19
	TouchEnd           = 20
	GesturePinchBegin  = 27
	GesturePinchUpdate = 28
	GesturePinchEnd    = 29
)

type HierarchyInfo struct{ DeviceID, Attachment, Use, Enabled, Flags int32 }
type HierarchyEvent struct {
	Type              int32
	Serial            uintptr
	SendEvent         int32
	Display           xlib.Display
	Extension, Evtype int32
	Time              xlib.Time
	Flags, NumInfo    int32
	Info              *HierarchyInfo
}

const HierarchyChanged = 11

type DeviceChangedEvent struct {
	Type                                   int32
	Serial                                 uintptr
	SendEvent                              int32
	Display                                xlib.Display
	Extension, Evtype                      int32
	Time                                   xlib.Time
	DeviceID, SourceID, Reason, NumClasses int32
	Classes                                unsafe.Pointer
}

const DeviceChanged = 1
