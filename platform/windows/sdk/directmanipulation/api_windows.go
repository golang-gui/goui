package directmanipulation

import (
	"unsafe"

	"github.com/goexlib/cgo"
	"github.com/golang-gui/goui/platform/windows/sdk/com"
	"github.com/golang-gui/goui/platform/windows/sdk/winapi"
)

// Vtables follow directmanipulation.h, including unused slots in native order.
type Manager struct{ com.Unknown }
type ManagerClass struct {
	com.UnknownClass
	Activate              cgo.Symbol
	Deactivate            cgo.Symbol
	RegisterHitTestTarget cgo.Symbol
	ProcessInput          cgo.Symbol
	GetUpdateManager      cgo.Symbol
	CreateViewport        cgo.Symbol
	CreateContent         cgo.Symbol
}

type Viewport struct{ com.Unknown }
type ViewportClass struct {
	com.UnknownClass
	Enable                cgo.Symbol
	Disable               cgo.Symbol
	SetContact            cgo.Symbol
	ReleaseContact        cgo.Symbol
	ReleaseAllContacts    cgo.Symbol
	GetStatus             cgo.Symbol
	GetTag                cgo.Symbol
	SetTag                cgo.Symbol
	GetViewportRect       cgo.Symbol
	SetViewportRect       cgo.Symbol
	ZoomToRect            cgo.Symbol
	SetViewportTransform  cgo.Symbol
	SyncDisplayTransform  cgo.Symbol
	GetPrimaryContent     cgo.Symbol
	AddContent            cgo.Symbol
	RemoveContent         cgo.Symbol
	SetViewportOptions    cgo.Symbol
	AddConfiguration      cgo.Symbol
	RemoveConfiguration   cgo.Symbol
	ActivateConfiguration cgo.Symbol
	SetManualGesture      cgo.Symbol
	SetChaining           cgo.Symbol
	AddEventHandler       cgo.Symbol
	RemoveEventHandler    cgo.Symbol
	SetInputMode          cgo.Symbol
	SetUpdateMode         cgo.Symbol
	Stop                  cgo.Symbol
	Abandon               cgo.Symbol
}

type Content struct{ com.Unknown }
type ContentClass struct {
	com.UnknownClass
	GetContentRect       cgo.Symbol
	SetContentRect       cgo.Symbol
	GetViewport          cgo.Symbol
	GetTag               cgo.Symbol
	SetTag               cgo.Symbol
	GetOutputTransform   cgo.Symbol
	GetContentTransform  cgo.Symbol
	SyncContentTransform cgo.Symbol
}

type UpdateManager struct{ com.Unknown }
type UpdateManagerClass struct {
	com.UnknownClass
	RegisterWaitHandleCallback   cgo.Symbol
	UnregisterWaitHandleCallback cgo.Symbol
	Update                       cgo.Symbol
}

type ViewportEventHandlerClass struct {
	com.UnknownClass
	OnViewportStatusChanged cgo.Symbol
	OnViewportUpdated       cgo.Symbol
	OnContentUpdated        cgo.Symbol
}
type InteractionEventHandlerClass struct {
	com.UnknownClass
	OnInteraction cgo.Symbol
}

func (m *Manager) GetUpdateManager() (result *UpdateManager, hr com.HRESULT) {
	hr = cgo.CallRet[com.HRESULT]((*ManagerClass)(m.Class).GetUpdateManager, m, &IID_IDirectManipulationUpdateManager, &result)
	return
}
func (m *Manager) CreateViewport(hwnd winapi.HWND) (result *Viewport, hr com.HRESULT) {
	hr = cgo.CallRet[com.HRESULT]((*ManagerClass)(m.Class).CreateViewport, m, uintptr(0), hwnd, &IID_IDirectManipulationViewport, &result)
	return
}
func (m *Manager) Activate(hwnd winapi.HWND) com.HRESULT {
	return cgo.CallRet[com.HRESULT]((*ManagerClass)(m.Class).Activate, m, hwnd)
}
func (m *Manager) Deactivate(hwnd winapi.HWND) com.HRESULT {
	return cgo.CallRet[com.HRESULT]((*ManagerClass)(m.Class).Deactivate, m, hwnd)
}
func (v *Viewport) SetContact(id uint32) com.HRESULT {
	return cgo.CallRet[com.HRESULT]((*ViewportClass)(v.Class).SetContact, v, id)
}
func (v *Viewport) SetViewportRect(rect *winapi.RECT) com.HRESULT {
	return cgo.CallRet[com.HRESULT]((*ViewportClass)(v.Class).SetViewportRect, v, rect)
}
func (v *Viewport) ZoomToRect(left, top, right, bottom float32, animate bool) com.HRESULT {
	return cgo.CallRet[com.HRESULT]((*ViewportClass)(v.Class).ZoomToRect, v, left, top, right, bottom, cgo.CBool(animate))
}
func (v *Viewport) SetViewportOptions(options ViewportOptions) com.HRESULT {
	return cgo.CallRet[com.HRESULT]((*ViewportClass)(v.Class).SetViewportOptions, v, options)
}
func (v *Viewport) ActivateConfiguration(config Configuration) com.HRESULT {
	return cgo.CallRet[com.HRESULT]((*ViewportClass)(v.Class).ActivateConfiguration, v, config)
}
func (v *Viewport) AddEventHandler(hwnd winapi.HWND, handler unsafe.Pointer) (cookie uint32, hr com.HRESULT) {
	hr = cgo.CallRet[com.HRESULT]((*ViewportClass)(v.Class).AddEventHandler, v, hwnd, handler, &cookie)
	return
}
func (v *Viewport) RemoveEventHandler(cookie uint32) com.HRESULT {
	return cgo.CallRet[com.HRESULT]((*ViewportClass)(v.Class).RemoveEventHandler, v, cookie)
}
func (c *Content) GetContentTransform(matrix *[6]float32) com.HRESULT {
	return cgo.CallRet[com.HRESULT]((*ContentClass)(c.Class).GetContentTransform, c, &matrix[0], uint32(6))
}
func (m *UpdateManager) Update() com.HRESULT {
	return cgo.CallRet[com.HRESULT]((*UpdateManagerClass)(m.Class).Update, m, uintptr(0))
}
func (v *Viewport) Enable() com.HRESULT {
	return cgo.CallRet[com.HRESULT]((*ViewportClass)(v.Class).Enable, v)
}
func (v *Viewport) Disable() com.HRESULT {
	return cgo.CallRet[com.HRESULT]((*ViewportClass)(v.Class).Disable, v)
}
func (v *Viewport) Stop() com.HRESULT {
	return cgo.CallRet[com.HRESULT]((*ViewportClass)(v.Class).Stop, v)
}
func (v *Viewport) Abandon() com.HRESULT {
	return cgo.CallRet[com.HRESULT]((*ViewportClass)(v.Class).Abandon, v)
}
