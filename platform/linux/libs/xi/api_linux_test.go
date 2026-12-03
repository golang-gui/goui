package xi

import (
	"github.com/golang-gui/goui/platform/linux/libs/xlib"
	"testing"
	"unsafe"
)

func TestXIEventABI(t *testing.T) {
	// XInput2.h 的 LP64 ABI，支持 Linux amd64/arm64。
	checks := []struct {
		name      string
		got, want uintptr
	}{
		{"XIDeviceEvent", unsafe.Sizeof(DeviceEvent{}), 200}, {"flags", unsafe.Offsetof(DeviceEvent{}.Flags), 120}, {"mods", unsafe.Offsetof(DeviceEvent{}.Mods), 168},
		{"XIGesturePinchEvent", unsafe.Sizeof(PinchEvent{}), 208}, {"scale", unsafe.Offsetof(PinchEvent{}.Scale), 152},
		{"XIScrollClassInfo", unsafe.Sizeof(ScrollClass{}), 32}, {"scroll.increment", unsafe.Offsetof(ScrollClass{}.Increment), 16},
		{"XIValuatorClassInfo", unsafe.Sizeof(ValuatorClass{}), 56}, {"valuator.value", unsafe.Offsetof(ValuatorClass{}.Value), 40},
		{"XIEventMask", unsafe.Sizeof(EventMask{}), 16}, {"XGenericEventCookie", unsafe.Sizeof(xlib.GenericEventCookie{}), 56},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s=%d，期望%d", c.name, c.got, c.want)
		}
	}
}
