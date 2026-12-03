package directmanipulation

import (
	"runtime"
	"testing"
	"unsafe"

	"github.com/golang-gui/goui/platform/windows/sdk/com"
)

// directmanipulation.h 的 Win64 槽位，包含没有封装的中间方法。
func TestCOMLayout(t *testing.T) {
	for _, c := range []struct {
		name string
		got  uintptr
		slot uintptr
	}{
		{"Manager.GetUpdateManager", unsafe.Offsetof(ManagerClass{}.GetUpdateManager), 7},
		{"Manager.CreateViewport", unsafe.Offsetof(ManagerClass{}.CreateViewport), 8},
		{"Viewport.SetViewportRect", unsafe.Offsetof(ViewportClass{}.SetViewportRect), 12},
		{"Viewport.ZoomToRect", unsafe.Offsetof(ViewportClass{}.ZoomToRect), 13},
		{"Viewport.AddEventHandler", unsafe.Offsetof(ViewportClass{}.AddEventHandler), 25},
		{"Viewport.Stop", unsafe.Offsetof(ViewportClass{}.Stop), 29},
		{"Viewport.Abandon", unsafe.Offsetof(ViewportClass{}.Abandon), 30},
		{"Content.GetContentTransform", unsafe.Offsetof(ContentClass{}.GetContentTransform), 9},
		{"UpdateManager.Update", unsafe.Offsetof(UpdateManagerClass{}.Update), 5},
		{"ViewportEventHandler.OnContentUpdated", unsafe.Offsetof(ViewportEventHandlerClass{}.OnContentUpdated), 5},
		{"InteractionEventHandler.OnInteraction", unsafe.Offsetof(InteractionEventHandlerClass{}.OnInteraction), 3},
	} {
		if c.got != c.slot*unsafe.Sizeof(uintptr(0)) {
			t.Fatalf("%s slot=%d，期望%d", c.name, c.got/8, c.slot)
		}
	}
}

// 原生COM激活与Update不创建窗口、不依赖交互桌面。
func TestManagerUpdate(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if hr := com.Initialize(com.COINIT_APARTMENTTHREADED); hr.Failed() {
		t.Fatal(hr)
	}
	defer com.Uninitialize()
	manager, hr := com.CreateInstance[Manager](CLSID_DirectManipulationManager, nil, com.CLSCTX_INPROC_SERVER, IID_IDirectManipulationManager)
	if hr.Failed() {
		t.Fatal("创建原生Manager", hr)
	}
	defer manager.Release()
	updates, hr := manager.GetUpdateManager()
	if hr.Failed() {
		t.Fatal("查询UpdateManager", hr)
	}
	defer updates.Release()
	if hr := updates.Update(); hr.Failed() {
		t.Fatal("更新空Manager", hr)
	}
}
