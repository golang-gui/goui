package winapi

import (
	"runtime"
	"syscall"
	"unsafe"

	"github.com/goexlib/cgo"
)

var (
	user32Dll   = syscall.NewLazyDLL("user32.dll")
	kernel32Dll = syscall.NewLazyDLL("kernel32.dll")
	gdi32Dll    = syscall.NewLazyDLL("gdi32.dll")
	advapi32Dll = syscall.NewLazyDLL("advapi32.dll")

	// Kernel
	procGetModuleHandleW            = kernel32Dll.NewProc("GetModuleHandleW")
	procGetUserPreferredUILanguages = kernel32Dll.NewProc("GetUserPreferredUILanguages")
	procLocalAlloc                  = kernel32Dll.NewProc("LocalAlloc")
	procLocalFree                   = kernel32Dll.NewProc("LocalFree")
	procWaitForSingleObjectEx       = kernel32Dll.NewProc("WaitForSingleObjectEx")
	procCloseHandle                 = kernel32Dll.NewProc("CloseHandle")
	procGetCurrentThreadId          = kernel32Dll.NewProc("GetCurrentThreadId")

	// Window
	procRegisterClassExW         = user32Dll.NewProc("RegisterClassExW")
	procGetClassInfoExW          = user32Dll.NewProc("GetClassInfoExW")
	procUnregisterClassW         = user32Dll.NewProc("UnregisterClassW")
	procCreateWindowExW          = user32Dll.NewProc("CreateWindowExW")
	procDestroyWindow            = user32Dll.NewProc("DestroyWindow")
	procEnableWindow             = user32Dll.NewProc("EnableWindow")
	procShowWindow               = user32Dll.NewProc("ShowWindow")
	procSetForegroundWindow      = user32Dll.NewProc("SetForegroundWindow")
	procUpdateWindow             = user32Dll.NewProc("UpdateWindow")
	procSetParent                = user32Dll.NewProc("SetParent")
	procGetWindowRect            = user32Dll.NewProc("GetWindowRect")
	procGetWindowPlacement       = user32Dll.NewProc("GetWindowPlacement")
	procSetWindowPlacement       = user32Dll.NewProc("SetWindowPlacement")
	procSetWindowPos             = user32Dll.NewProc("SetWindowPos")
	procGetWindowTextW           = user32Dll.NewProc("GetWindowTextW")
	procGetWindowTextLengthW     = user32Dll.NewProc("GetWindowTextLengthW")
	procSetWindowTextW           = user32Dll.NewProc("SetWindowTextW")
	procBringWindowToTop         = user32Dll.NewProc("BringWindowToTop")
	procGetClientRect            = user32Dll.NewProc("GetClientRect")
	procInvalidateRect           = user32Dll.NewProc("InvalidateRect")
	procFlashWindowEx            = user32Dll.NewProc("FlashWindowEx")
	procCloseWindow              = user32Dll.NewProc("CloseWindow")
	procTrackMouseEvent          = user32Dll.NewProc("TrackMouseEvent")
	procScreenToClient           = user32Dll.NewProc("ScreenToClient")
	procGetMessageTime           = user32Dll.NewProc("GetMessageTime")
	procGetMessagePos            = user32Dll.NewProc("GetMessagePos")
	procGetCursorPos             = user32Dll.NewProc("GetCursorPos")
	procWindowFromPoint          = user32Dll.NewProc("WindowFromPoint")
	procClientToScreen           = user32Dll.NewProc("ClientToScreen")
	procSetCapture               = user32Dll.NewProc("SetCapture")
	procReleaseCapture           = user32Dll.NewProc("ReleaseCapture")
	procIsIconic                 = user32Dll.NewProc("IsIconic")
	procIsZoomed                 = user32Dll.NewProc("IsZoomed")
	procIsWindowVisible          = user32Dll.NewProc("IsWindowVisible")
	procGetWindowLongW           = user32Dll.NewProc("GetWindowLongW")
	procSetWindowLongW           = user32Dll.NewProc("SetWindowLongW")
	procMonitorFromWindow        = user32Dll.NewProc("MonitorFromWindow")
	procMonitorFromPoint         = user32Dll.NewProc("MonitorFromPoint")
	procEnumDisplaySettingsW     = user32Dll.NewProc("EnumDisplaySettingsW")
	procGetMonitorInfoW          = user32Dll.NewProc("GetMonitorInfoW")
	procGetKeyState              = user32Dll.NewProc("GetKeyState")
	procGetSystemMenu            = user32Dll.NewProc("GetSystemMenu")
	procEnableMenuItem           = user32Dll.NewProc("EnableMenuItem")
	procRegisterClipboardFormatW = user32Dll.NewProc("RegisterClipboardFormatW")

	procInitializeTouchInjection = user32Dll.NewProc("InitializeTouchInjection")
	procInjectTouchInput         = user32Dll.NewProc("InjectTouchInput")
	procGetGestureInfo           = user32Dll.NewProc("GetGestureInfo")
	procCloseGestureInfoHandle   = user32Dll.NewProc("CloseGestureInfoHandle")
	procGetPointerInfo           = user32Dll.NewProc("GetPointerInfo")
	procGetPointerType           = user32Dll.NewProc("GetPointerType")
	procGetPointerFrameInfo      = user32Dll.NewProc("GetPointerFrameInfo")

	// DPI
	procGetDpiForWindow               = user32Dll.NewProc("GetDpiForWindow")
	procGetDpiForSystem               = user32Dll.NewProc("GetDpiForSystem")
	procGetSystemMetricsForDpi        = user32Dll.NewProc("GetSystemMetricsForDpi")
	procSetProcessDpiAwarenessContext = user32Dll.NewProc("SetProcessDpiAwarenessContext")
	procAdjustWindowRectExForDpi      = user32Dll.NewProc("AdjustWindowRectExForDpi")
	procSystemParametersInfoW         = user32Dll.NewProc("SystemParametersInfoW")

	// Message
	procGetMessageW                  = user32Dll.NewProc("GetMessageW")
	procWaitMessage                  = user32Dll.NewProc("WaitMessage")
	procPeekMessageW                 = user32Dll.NewProc("PeekMessageW")
	procTranslateMessage             = user32Dll.NewProc("TranslateMessage")
	procDispatchMessageW             = user32Dll.NewProc("DispatchMessageW")
	procSendMessageW                 = user32Dll.NewProc("SendMessageW")
	procPostMessageW                 = user32Dll.NewProc("PostMessageW")
	procPostQuitMessage              = user32Dll.NewProc("PostQuitMessage")
	procDefWindowProcW               = user32Dll.NewProc("DefWindowProcW")
	procSetWindowsHookExW            = user32Dll.NewProc("SetWindowsHookExW")
	procUnhookWindowsHookEx          = user32Dll.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx               = user32Dll.NewProc("CallNextHookEx")
	procGetCurrentInputMessageSource = user32Dll.NewProc("GetCurrentInputMessageSource")

	procBeginPaint = user32Dll.NewProc("BeginPaint")
	procEndPaint   = user32Dll.NewProc("EndPaint")

	procGetDC     = user32Dll.NewProc("GetDC")
	procReleaseDC = user32Dll.NewProc("ReleaseDC")

	// Resource
	procLoadCursorW = user32Dll.NewProc("LoadCursorW")
	procDestroyIcon = user32Dll.NewProc("DestroyIcon")
	procSetCursor   = user32Dll.NewProc("SetCursor")

	// GDI
	procCreateRectRgn = gdi32Dll.NewProc("CreateRectRgn")

	procCreateCompatibleDC = gdi32Dll.NewProc("CreateCompatibleDC")
	procDeleteDC           = gdi32Dll.NewProc("DeleteDC")

	procCreateCompatibleBitmap = gdi32Dll.NewProc("CreateCompatibleBitmap")
	procCreateDIBSection       = gdi32Dll.NewProc("CreateDIBSection")
	procSelectObject           = gdi32Dll.NewProc("SelectObject")
	procDeleteObject           = gdi32Dll.NewProc("DeleteObject")

	procSetDIBits         = gdi32Dll.NewProc("SetDIBits")
	procSetDIBitsToDevice = gdi32Dll.NewProc("SetDIBitsToDevice")

	procBitBlt        = gdi32Dll.NewProc("BitBlt")
	procGetPixel      = gdi32Dll.NewProc("GetPixel")
	procStretchDIBits = gdi32Dll.NewProc("StretchDIBits")

	procAddFontResourceExW = gdi32Dll.NewProc("AddFontResourceExW")
	procGetDeviceCaps      = gdi32Dll.NewProc("GetDeviceCaps")

	procSetPixelFormat      = gdi32Dll.NewProc("SetPixelFormat")
	procChoosePixelFormat   = gdi32Dll.NewProc("ChoosePixelFormat")
	procDescribePixelFormat = gdi32Dll.NewProc("DescribePixelFormat")
	procSwapBuffers         = gdi32Dll.NewProc("SwapBuffers")

	// Registry
	procRegOpenKeyExW    = advapi32Dll.NewProc("RegOpenKeyExW")
	procRegQueryValueExW = advapi32Dll.NewProc("RegQueryValueExW")
	procRegCloseKey      = advapi32Dll.NewProc("RegCloseKey")

	// Clipboard
	procOpenClipboard              = user32Dll.NewProc("OpenClipboard")
	procCloseClipboard             = user32Dll.NewProc("CloseClipboard")
	procEmptyClipboard             = user32Dll.NewProc("EmptyClipboard")
	procGetClipboardData           = user32Dll.NewProc("GetClipboardData")
	procIsClipboardFormatAvailable = user32Dll.NewProc("IsClipboardFormatAvailable")
	procSetClipboardData           = user32Dll.NewProc("SetClipboardData")

	procGlobalAlloc  = kernel32Dll.NewProc("GlobalAlloc")
	procGlobalLock   = kernel32Dll.NewProc("GlobalLock")
	procGlobalUnlock = kernel32Dll.NewProc("GlobalUnlock")
	procGlobalSize   = kernel32Dll.NewProc("GlobalSize")
	procGlobalFree   = kernel32Dll.NewProc("GlobalFree")
)

func RegisterClipboardFormat(name string) uint16 {
	value, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return 0
	}
	result, _, _ := procRegisterClipboardFormatW.Call(uintptr(unsafe.Pointer(value)))
	runtime.KeepAlive(value)
	return uint16(result)
}

func GlobalSize(mem HGLOBAL) uintptr {
	result, _, _ := procGlobalSize.Call(uintptr(mem))
	return result
}

func GlobalFree(mem HGLOBAL) bool {
	result, _, _ := procGlobalFree.Call(uintptr(mem))
	return result == 0
}

type WindowProcFunc func(wnd HWND, message UINT, wParam WPARAM, lParam LPARAM) LRESULT

func MakeWindowProc(wndProcFn WindowProcFunc) WNDPROC {
	return syscall.NewCallback(wndProcFn)
}

func GetDefWindowProc() uintptr {
	return procDefWindowProcW.Addr()
}

func GetCurrentThreadId() DWORD {
	ret, _, _ := syscall.SyscallN(procGetCurrentThreadId.Addr())
	return DWORD(ret)
}

func SetWindowsHookEx(kind int32, callback HOOKPROC, module HINSTANCE, thread DWORD) (HHOOK, error) {
	ret, _, err := syscall.SyscallN(procSetWindowsHookExW.Addr(), uintptr(kind), uintptr(callback), uintptr(module), uintptr(thread))
	if ret == 0 {
		return 0, err
	}
	return HHOOK(ret), nil
}

func UnhookWindowsHookEx(hook HHOOK) error {
	ret, _, err := syscall.SyscallN(procUnhookWindowsHookEx.Addr(), uintptr(hook))
	if ret == 0 {
		return err
	}
	return nil
}

func CallNextHookEx(hook HHOOK, code int32, wParam WPARAM, lParam LPARAM) LRESULT {
	ret, _, _ := syscall.SyscallN(procCallNextHookEx.Addr(), uintptr(hook), uintptr(code), uintptr(wParam), uintptr(lParam))
	return LRESULT(ret)
}

func GetCurrentInputMessageSource(source *INPUT_MESSAGE_SOURCE) BOOL {
	ret, _, _ := procGetCurrentInputMessageSource.Call(uintptr(unsafe.Pointer(source)))
	runtime.KeepAlive(source)
	return BOOL(ret)
}

func GetModuleHandle(name LPCWSTR) (HMODULE, error) {
	ret, _, err := syscall.SyscallN(procGetModuleHandleW.Addr(), uintptr(unsafe.Pointer(name)))
	if ret == 0 {
		return 0, err
	}
	return HMODULE(ret), nil
}

// GetUserPreferredUILanguages preserves the native size-query/MULTI_SZ contract.
// size is measured in UTF-16 code units, not bytes; count is the number of languages.
func GetUserPreferredUILanguages(flags DWORD, count *DWORD, buffer *uint16, size *DWORD) error {
	var pin runtime.Pinner
	if count != nil {
		pin.Pin(count)
	}
	if buffer != nil {
		pin.Pin(buffer)
	}
	if size != nil {
		pin.Pin(size)
	}
	defer pin.Unpin()
	ret, _, err := procGetUserPreferredUILanguages.Call(uintptr(flags), uintptr(unsafe.Pointer(count)), uintptr(unsafe.Pointer(buffer)), uintptr(unsafe.Pointer(size)))
	if ret == 0 {
		if err == syscall.Errno(0) {
			return syscall.EINVAL
		}
		return err
	}
	return nil
}

func WaitForSingleObjectEx(handle HANDLE, milliseconds DWORD, alertable BOOL) DWORD {
	ret, _, _ := syscall.SyscallN(procWaitForSingleObjectEx.Addr(), uintptr(handle), uintptr(milliseconds), uintptr(alertable))
	return DWORD(ret)
}

func CloseHandle(handle HANDLE) bool {
	ret, _, _ := syscall.SyscallN(procCloseHandle.Addr(), uintptr(handle))
	return ret != 0
}

func LocalAlloc(flags UINT, byteSize uint) unsafe.Pointer {
	ret, _, _ := syscall.SyscallN(procLocalAlloc.Addr(), uintptr(flags), uintptr(byteSize))
	return unsafe.Pointer(ret)
}

func LocalFree(ptr unsafe.Pointer) {
	procLocalFree.Call(uintptr(ptr))
}

func RegisterClassEx(cls *WNDCLASSEX) (ATOM, error) {
	ret, _, err := syscall.SyscallN(procRegisterClassExW.Addr(), uintptr(unsafe.Pointer(cls)))
	if ret == 0 {
		return 0, err
	}
	return ATOM(ret), nil
}

func GetClassInfoEx(instance HINSTANCE, name LPCWSTR, cls *WNDCLASSEX) error {
	ret, _, err := syscall.SyscallN(procGetClassInfoExW.Addr(), uintptr(instance), uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(cls)))
	if ret == 0 {
		return err
	}
	return nil
}

func CreateWindowEx(exStyle DWORD, clsName, wndName LPCWSTR, style DWORD, x, y, w, h int, parent HWND, menu HMENU, inst HINSTANCE, param LPVOID) (HWND, error) {
	// Window creation synchronously invokes the window procedure.
	ret, _, err := procCreateWindowExW.Call(
		uintptr(exStyle),
		uintptr(unsafe.Pointer(clsName)),
		uintptr(unsafe.Pointer(wndName)),
		uintptr(style),
		uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		uintptr(parent), uintptr(menu), uintptr(inst), uintptr(param))
	if ret == 0 || HWND(ret) == syscall.InvalidHandle {
		return 0, err
	}

	return HWND(ret), nil
}

func UnregisterClass(name LPCWSTR, instance HINSTANCE) error {
	ret, _, err := syscall.SyscallN(procUnregisterClassW.Addr(), uintptr(unsafe.Pointer(name)), uintptr(instance))
	if ret == 0 {
		return err
	}
	return nil
}

func DestroyIcon(icon HICON) BOOL {
	ret, _, _ := syscall.SyscallN(procDestroyIcon.Addr(), uintptr(icon))
	return BOOL(ret)
}

func DestroyWindow(wnd HWND) BOOL {
	ret, _, _ := syscall.SyscallN(procDestroyWindow.Addr(), uintptr(wnd))
	return BOOL(ret)
}

func CloseWindow(wnd HWND) BOOL {
	ret, _, _ := syscall.SyscallN(procCloseWindow.Addr(), uintptr(wnd))
	return BOOL(ret)
}

func IsWindowVisible(wnd HWND) BOOL {
	ret, _, _ := syscall.SyscallN(procIsWindowVisible.Addr(), uintptr(wnd))
	return BOOL(ret)
}

func IsIconic(wnd HWND) BOOL {
	ret, _, _ := syscall.SyscallN(procIsIconic.Addr(), uintptr(wnd))
	return BOOL(ret)
}

func IsZoomed(wnd HWND) BOOL {
	ret, _, _ := syscall.SyscallN(procIsZoomed.Addr(), uintptr(wnd))
	return BOOL(ret)
}

func GetWindowPlacement(wnd HWND, placement *WINDOWPLACEMENT) error {
	ret, _, err := syscall.SyscallN(procGetWindowPlacement.Addr(), uintptr(wnd), uintptr(unsafe.Pointer(placement)))
	if ret == FALSE {
		return err
	}
	return nil
}

func SetWindowPlacement(wnd HWND, placement *WINDOWPLACEMENT) error {
	ret, _, err := syscall.SyscallN(procSetWindowPlacement.Addr(), uintptr(wnd), uintptr(unsafe.Pointer(placement)))
	if ret == FALSE {
		return err
	}
	return nil
}

// GetWindowLong reads a 32-bit window value, not a pointer-sized field.
// Zero is a valid result unless the native call also reports an error.
func GetWindowLong(wnd HWND, index int) (LONG, error) {
	ret, _, err := syscall.SyscallN(procGetWindowLongW.Addr(), uintptr(wnd), uintptr(index))
	value := LONG(ret)
	// SyscallN clears LastError before the call and captures it on return.
	if value == 0 && err != 0 {
		return 0, err
	}
	return value, nil
}

// SetWindowLong writes a 32-bit window value, not a pointer-sized field.
// Zero is a valid previous value unless the native call also reports an error.
func SetWindowLong(wnd HWND, index int, value LONG) (LONG, error) {
	ret, _, err := syscall.SyscallN(procSetWindowLongW.Addr(), uintptr(wnd), uintptr(index), uintptr(value))
	previous := LONG(ret)
	if previous == 0 && err != 0 {
		return 0, err
	}
	return previous, nil
}

func MonitorFromWindow(wnd HWND, flags DWORD) HMONITOR {
	ret, _, _ := syscall.SyscallN(procMonitorFromWindow.Addr(), uintptr(wnd), uintptr(flags))
	return HMONITOR(ret)
}

func MonitorFromPoint(point POINT, flags DWORD) HMONITOR {
	return cgo.CallRet[HMONITOR](procMonitorFromPoint.Addr(), point, flags)
}

func GetMonitorInfo(monitor HMONITOR, info *MONITORINFO) error {
	ret, _, err := syscall.SyscallN(procGetMonitorInfoW.Addr(), uintptr(monitor), uintptr(unsafe.Pointer(info)))
	if ret == FALSE {
		return err
	}
	return nil
}

func GetKeyState(key int) SHORT {
	ret, _, _ := syscall.SyscallN(procGetKeyState.Addr(), uintptr(key))
	return SHORT(ret)
}

func GetSystemMenu(wnd HWND, revert BOOL) HMENU {
	ret, _, _ := syscall.SyscallN(procGetSystemMenu.Addr(), uintptr(wnd), uintptr(revert))
	return HMENU(ret)
}

// EnableMenuItem returns the previous item state, or UINT(-1) on failure.
func EnableMenuItem(menu HMENU, item, flags UINT) UINT {
	ret, _, _ := syscall.SyscallN(procEnableMenuItem.Addr(), uintptr(menu), uintptr(item), uintptr(flags))
	return UINT(ret)
}

func SetParent(wnd, parent HWND) (HWND, error) {
	ret, _, err := syscall.SyscallN(procSetParent.Addr(), uintptr(wnd), uintptr(parent))
	if ret == 0 {
		return 0, err
	}
	return HWND(ret), nil
}

func ShowWindow(wnd HWND, cmd int) BOOL {
	ret, _, _ := syscall.SyscallN(procShowWindow.Addr(), uintptr(wnd), uintptr(cmd))
	return BOOL(ret)
}

// SetForegroundWindow returns zero when the system declines activation. That
// result does not use LastError and must not be reported as a syscall failure.
func SetForegroundWindow(wnd HWND) BOOL {
	ret, _, _ := syscall.SyscallN(procSetForegroundWindow.Addr(), uintptr(wnd))
	return BOOL(ret)
}

func UpdateWindow(wnd HWND) BOOL {
	ret, _, _ := syscall.SyscallN(procUpdateWindow.Addr(), uintptr(wnd))
	return BOOL(ret)
}

func EnableWindow(wnd HWND, enable BOOL) BOOL {
	ret, _, _ := syscall.SyscallN(procEnableWindow.Addr(), uintptr(wnd), uintptr(enable))
	return BOOL(ret)
}

func GetWindowRect(wnd HWND, rect LPRECT) error {
	ret, _, err := syscall.SyscallN(procGetWindowRect.Addr(), uintptr(wnd), uintptr(unsafe.Pointer(rect)))
	if ret == FALSE {
		return err
	}
	return nil
}

func SetWindowPos(wnd, insertAfter HWND, x, y, cx, cy int, flags UINT) error {
	ret, _, err := syscall.SyscallN(procSetWindowPos.Addr(),
		uintptr(wnd), uintptr(insertAfter),
		uintptr(x), uintptr(y), uintptr(cx), uintptr(cy), uintptr(flags))
	if ret == FALSE {
		return err
	}

	return nil
}

func SetWindowText(wnd HWND, text LPCWSTR) error {
	// An in-process window receives WM_SETTEXT before this call returns.
	ret, _, err := procSetWindowTextW.Call(uintptr(wnd), uintptr(unsafe.Pointer(text)))
	if ret == FALSE {
		return err
	}
	return nil
}

func GetWindowText(wnd HWND, text LPWSTR, maxLen INT) (INT, error) {
	// An in-process window receives WM_GETTEXT while retaining this buffer.
	ret, _, err := procGetWindowTextW.Call(uintptr(wnd), uintptr(unsafe.Pointer(text)), uintptr(maxLen))
	if ret == 0 {
		return 0, err
	}
	return INT(ret), nil
}

func GetWindowTextLength(wnd HWND) (INT, error) {
	ret, _, err := syscall.SyscallN(procGetWindowTextLengthW.Addr(), uintptr(wnd))
	if err != 0 {
		return 0, err
	}
	return INT(ret), nil
}

func BringWindowToTop(wnd HWND) (BOOL, error) {
	ret, _, err := syscall.SyscallN(procBringWindowToTop.Addr(), uintptr(wnd))
	if ret == FALSE {
		return FALSE, err
	}
	return BOOL(ret), nil
}

func GetClientRect(wnd HWND, rect LPRECT) error {
	ret, _, err := syscall.SyscallN(procGetClientRect.Addr(), uintptr(wnd), uintptr(unsafe.Pointer(rect)))
	if ret == FALSE {
		return err
	}
	return nil
}

func InvalidateRect(wnd HWND, rect LPRECT, erase BOOL) error {
	ret, _, err := syscall.SyscallN(procInvalidateRect.Addr(), uintptr(wnd), uintptr(unsafe.Pointer(rect)), uintptr(erase))
	if ret == FALSE {
		return err
	}
	return nil
}

func FlashWindowEx(pfwi PFLASHWINFO) BOOL {
	ret, _, _ := syscall.SyscallN(procFlashWindowEx.Addr(), uintptr(unsafe.Pointer(pfwi)))
	return BOOL(ret)
}

func TrackMouseEvent(event *TRACKMOUSEEVENT) BOOL {
	ret, _, _ := syscall.SyscallN(procTrackMouseEvent.Addr(), uintptr(unsafe.Pointer(event)))
	return BOOL(ret)
}

func GetMessageTime() LONG {
	ret, _, _ := syscall.SyscallN(procGetMessageTime.Addr())
	return LONG(ret)
}

func GetMessagePos() DWORD {
	ret, _, _ := syscall.SyscallN(procGetMessagePos.Addr())
	return DWORD(ret)
}

func GetCursorPos(point *POINT) BOOL {
	ret, _, _ := syscall.SyscallN(procGetCursorPos.Addr(), uintptr(unsafe.Pointer(point)))
	return BOOL(ret)
}

func WindowFromPoint(point POINT) HWND {
	return cgo.CallRet[HWND](procWindowFromPoint.Addr(), point)
}

func ScreenToClient(wnd HWND, point *POINT) BOOL {
	ret, _, _ := syscall.SyscallN(procScreenToClient.Addr(), uintptr(wnd), uintptr(unsafe.Pointer(point)))
	return BOOL(ret)
}

func ClientToScreen(wnd HWND, point *POINT) BOOL {
	ret, _, _ := syscall.SyscallN(procClientToScreen.Addr(), uintptr(wnd), uintptr(unsafe.Pointer(point)))
	return BOOL(ret)
}

// SetCapture causes the specified window to capture all subsequent mouse input,
// ensuring WM_MOUSEMOVE and WM_*BUTTONUP messages continue to arrive even when
// the pointer leaves the window's client area. Call ReleaseCapture to end.
func SetCapture(hwnd HWND) HWND {
	ret, _, _ := syscall.SyscallN(procSetCapture.Addr(), uintptr(hwnd))
	return HWND(ret)
}

// ReleaseCapture releases the mouse capture established by SetCapture and
// restores normal mouse input routing.
func ReleaseCapture() BOOL {
	ret, _, _ := syscall.SyscallN(procReleaseCapture.Addr())
	return BOOL(ret)
}

func GetDpiForWindow(wnd HWND) (UINT, error) {
	if err := procGetDpiForWindow.Find(); err != nil {
		return 96, nil
	}
	ret, _, err := syscall.SyscallN(procGetDpiForWindow.Addr(), uintptr(wnd))
	if ret == 0 {
		return 0, err
	}
	return UINT(ret), nil
}

// GetSystemMetricsForDpi returns the native metric at the supplied DPI. Zero
// can be a valid metric; the error reports an unavailable native entry point.
func GetSystemMetricsForDpi(index int, dpi UINT) (int, error) {
	if err := procGetSystemMetricsForDpi.Find(); err != nil {
		return 0, err
	}
	ret, _, _ := syscall.SyscallN(procGetSystemMetricsForDpi.Addr(), uintptr(index), uintptr(dpi))
	return int(int32(ret)), nil
}

// GetDpiForSystem returns the system DPI, falling back to 96 (1x) when the API
// is unavailable. Used to estimate scale before a window exists.
func GetDpiForSystem() UINT {
	if err := procGetDpiForSystem.Find(); err != nil {
		return 96
	}
	ret, _, _ := syscall.SyscallN(procGetDpiForSystem.Addr())
	if ret == 0 {
		return 96
	}
	return UINT(ret)
}

func SetProcessDpiAwarenessContext(value DPI_AWARENESS_CONTEXT) error {
	if err := procSetProcessDpiAwarenessContext.Find(); err != nil {
		return nil
	}
	ret, _, err := syscall.SyscallN(procSetProcessDpiAwarenessContext.Addr(), uintptr(value))
	if ret == FALSE {
		return err
	}
	return nil
}

// AdjustWindowRectExForDpi computes the outer window size (frame included)
// needed to obtain the desired client-area rect, for the given styles and DPI.
// Requires Windows 10 1607+. Native lookup and calculation failures are returned.
func AdjustWindowRectExForDpi(rect *RECT, style, menu, exStyle, dpi DWORD) error {
	if err := procAdjustWindowRectExForDpi.Find(); err != nil {
		return err
	}
	ret, _, err := syscall.SyscallN(procAdjustWindowRectExForDpi.Addr(),
		uintptr(unsafe.Pointer(rect)),
		uintptr(style), uintptr(menu), uintptr(exStyle), uintptr(dpi))
	if ret == FALSE {
		return err
	}
	return nil
}

func SystemParametersInfo(action UINT, param UINT, data LPVOID, flags UINT) error {
	ret, _, err := syscall.SyscallN(
		procSystemParametersInfoW.Addr(),
		uintptr(action),
		uintptr(param),
		uintptr(data),
		uintptr(flags),
	)
	if ret == FALSE {
		return err
	}
	return nil
}

func BeginPaint(wnd HWND, paint LPPAINTSTRUCT) HDC {
	// Background erasure can synchronously invoke WM_ERASEBKGND.
	ret, _, _ := procBeginPaint.Call(uintptr(wnd), uintptr(unsafe.Pointer(paint)))
	return HDC(ret)
}

func EndPaint(wnd HWND, paint LPPAINTSTRUCT) BOOL {
	ret, _, _ := syscall.SyscallN(procEndPaint.Addr(), uintptr(wnd), uintptr(unsafe.Pointer(paint)))
	return BOOL(ret)
}

func LoadCursor(inst HINSTANCE, name LPCWSTR) (HCURSOR, error) {
	ret, _, err := syscall.SyscallN(procLoadCursorW.Addr(), uintptr(inst), uintptr(unsafe.Pointer(name)))
	if Cintptr(ret) == 0 {
		return FALSE, err
	}
	return HCURSOR(ret), nil
}

// SetCursor sets the cursor shape shown for the current thread. It must be
// re-applied on each WM_SETCURSOR over the client area, since DefWindowProc
// otherwise resets the cursor to the window class cursor.
func SetCursor(cursor HCURSOR) {
	syscall.SyscallN(procSetCursor.Addr(), uintptr(cursor))
}

func GetMessage(msg LPMSG, wnd HWND, filterMin, filterMax UINT) (BOOL, error) {
	// Sent messages can enter Go and grow its stack before GetMessage writes
	// msg. Proc.Call makes this buffer escape and keeps it alive for the call.
	ret, _, err := procGetMessageW.Call(uintptr(unsafe.Pointer(msg)),
		uintptr(wnd),
		uintptr(filterMin), uintptr(filterMax))
	if BOOL(ret) == -1 {
		return -1, err
	}

	return BOOL(ret), nil
}

func WaitMessage() (BOOL, error) {
	ret, _, err := syscall.SyscallN(procWaitMessage.Addr())
	if Cintptr(ret) == 0 {
		return FALSE, err
	}
	return BOOL(ret), nil
}

func PeekMessage(msg LPMSG, wnd HWND, filterMin, filterMax, removeMsg UINT) (BOOL, error) {
	// Like GetMessage, PeekMessage dispatches pending sent messages.
	ret, _, _ := procPeekMessageW.Call(
		uintptr(unsafe.Pointer(msg)),
		uintptr(wnd),
		uintptr(filterMin), uintptr(filterMax), uintptr(removeMsg))
	// Zero means an empty queue, not a LastError failure.
	return BOOL(ret), nil
}

func TranslateMessage(msg LPMSG) BOOL {
	ret, _, _ := procTranslateMessage.Call(uintptr(unsafe.Pointer(msg)))
	return BOOL(ret)
}

func DispatchMessage(msg LPMSG) LRESULT {
	ret, _, _ := procDispatchMessageW.Call(uintptr(unsafe.Pointer(msg)))
	return LRESULT(ret)
}

// SendMessage synchronously calls the target window procedure. If lParam or
// wParam contains a Go address, the caller must keep that memory pinned for
// the call, including reentrant callbacks.
func SendMessage(wnd HWND, msg UINT, wParam WPARAM, lParam LPARAM) LRESULT {
	ret, _, _ := procSendMessageW.Call(uintptr(wnd), uintptr(msg), uintptr(wParam), uintptr(lParam))
	return LRESULT(ret)
}

func PostMessage(wnd HWND, msg UINT, wParam WPARAM, lParam LPARAM) error {
	ret, _, err := syscall.SyscallN(procPostMessageW.Addr(), uintptr(wnd), uintptr(msg), uintptr(wParam), uintptr(lParam))
	if ret == FALSE {
		return err
	}
	return nil
}

func PostQuitMessage(code int) {
	_, _, _ = syscall.SyscallN(procPostQuitMessage.Addr(), uintptr(code))
}

func DefWindowProc(wnd HWND, message UINT, wParam WPARAM, lParam LPARAM) LRESULT {
	ret, _, _ := syscall.SyscallN(procDefWindowProcW.Addr(), uintptr(wnd), uintptr(message), uintptr(wParam), uintptr(lParam))
	return LRESULT(ret)
}

func GetDC(hwnd HWND) (HDC, error) {
	ret, _, err := syscall.SyscallN(procGetDC.Addr(), uintptr(hwnd))
	if ret == 0 {
		return 0, err
	}
	return HDC(ret), nil
}

func ReleaseDC(hwnd HWND, hdc HDC) error {
	ret, _, err := syscall.SyscallN(procReleaseDC.Addr(), uintptr(hwnd), uintptr(hdc))
	if ret == 0 {
		return err
	}
	return nil
}

func CreateCompatibleDC(hdc HDC) HDC {
	ret, _, _ := syscall.SyscallN(procCreateCompatibleDC.Addr(), uintptr(hdc))
	return HDC(ret)
}

func DeleteDC(hdc HDC) BOOL {
	ret, _, _ := syscall.SyscallN(procDeleteDC.Addr(), uintptr(hdc))
	return BOOL(ret)
}

func CreateCompatibleBitmap(hdc HDC, w, h INT) HBITMAP {
	ret, _, _ := syscall.SyscallN(procCreateCompatibleBitmap.Addr(), uintptr(hdc), uintptr(w), uintptr(h))
	return HBITMAP(ret)
}

// CreateDIBSection returns a top-down or bottom-up DIB according to bmi's
// height sign. The returned pixel pointer remains valid until DeleteObject.
func CreateDIBSection(bmi *BITMAPINFO, bits *unsafe.Pointer) (HBITMAP, error) {
	var pin runtime.Pinner
	pin.Pin(bmi)
	pin.Pin(bits)
	defer pin.Unpin()
	ret, _, err := syscall.SyscallN(procCreateDIBSection.Addr(), 0, uintptr(unsafe.Pointer(bmi)), DIB_RGB_COLORS,
		uintptr(unsafe.Pointer(bits)), 0, 0)
	runtime.KeepAlive(bmi)
	runtime.KeepAlive(bits)
	if ret == 0 {
		return 0, err
	}
	return HBITMAP(ret), nil
}

func SetDIBits(hdc HDC, bitmap HBITMAP, start, lines UINT, bits LPVOID, bmi *BITMAPINFO, colorUse UINT) (INT, error) {
	ret, _, err := syscall.SyscallN(procSetDIBits.Addr(), uintptr(hdc), uintptr(bitmap), uintptr(start), uintptr(lines), uintptr(bits), uintptr(unsafe.Pointer(bmi)), uintptr(colorUse))
	if ret == 0 {
		return 0, err
	}
	return INT(ret), nil
}

func SelectObject(hdc HDC, obj HGDIOBJ) HGDIOBJ {
	ret, _, _ := syscall.SyscallN(procSelectObject.Addr(), uintptr(hdc), uintptr(obj))
	return HGDIOBJ(ret)
}

func DeleteObject(obj HGDIOBJ) BOOL {
	ret, _, _ := syscall.SyscallN(procDeleteObject.Addr(), uintptr(obj))
	return BOOL(ret)
}

// GetPixel returns an RGB COLORREF, or CLR_INVALID if the pixel cannot be read.
func GetPixel(hdc HDC, x, y INT) DWORD {
	ret, _, _ := syscall.SyscallN(procGetPixel.Addr(), uintptr(hdc), uintptr(x), uintptr(y))
	return DWORD(ret)
}

func BitBlt(hdc HDC, x, y, cx, cy INT, src HDC, x1, y1 INT, op DWORD) error {
	ret, _, err := syscall.SyscallN(procBitBlt.Addr(),
		uintptr(hdc),
		uintptr(x), uintptr(y), uintptr(cx), uintptr(cy),
		uintptr(src),
		uintptr(x1), uintptr(y1), uintptr(op))

	if ret == FALSE {
		return err
	}

	return nil
}

func SetDIBitsToDevice(hdc HDC, xDest, yDest, width, height, xSrc, ySrc, startScan, lines INT, bits LPVOID, bmi *BITMAPINFO, colorUse UINT) INT {
	ret, _, _ := syscall.SyscallN(procSetDIBitsToDevice.Addr(), uintptr(hdc), uintptr(xDest), uintptr(yDest), uintptr(width), uintptr(height), uintptr(xSrc), uintptr(ySrc), uintptr(startScan), uintptr(lines), uintptr(bits), uintptr(unsafe.Pointer(bmi)), uintptr(colorUse))
	return INT(ret)
}

func StretchDIBits(hdc HDC, xDest, yDest, destWidth, destHeight, xSrc, ySrc, srcWidth, srcHeight INT, bits LPVOID, bmi *BITMAPINFO, usage UINT, rop DWORD) INT {
	ret, _, _ := syscall.SyscallN(procStretchDIBits.Addr(), uintptr(hdc), uintptr(xDest), uintptr(yDest), uintptr(destWidth), uintptr(destHeight), uintptr(xSrc), uintptr(ySrc), uintptr(srcWidth), uintptr(srcHeight), uintptr(bits), uintptr(unsafe.Pointer(bmi)), uintptr(usage), uintptr(rop))
	return INT(ret)
}

func AddFontResourceEx(name string, flag DWORD) int {
	wName, _ := syscall.UTF16PtrFromString(name)
	ret, _, _ := procAddFontResourceExW.Call(uintptr(unsafe.Pointer(wName)), uintptr(flag), 0)
	runtime.KeepAlive(wName)
	return int(ret)
}

func GetDeviceCaps(hdc HDC, index INT) INT {
	ret, _, _ := syscall.SyscallN(procGetDeviceCaps.Addr(), uintptr(hdc), uintptr(index))
	return INT(ret)
}

func ChoosePixelFormat(hdc HDC, pfd LPPIXELFORMATDESCRIPTOR) (INT, error) {
	ret, _, err := syscall.SyscallN(procChoosePixelFormat.Addr(), uintptr(hdc), uintptr(unsafe.Pointer(pfd)))
	if ret == 0 {
		return 0, err
	}
	return INT(ret), nil
}

func SetPixelFormat(hdc HDC, format INT, pfd LPPIXELFORMATDESCRIPTOR) error {
	ret, _, err := syscall.SyscallN(procSetPixelFormat.Addr(), uintptr(hdc), uintptr(format), uintptr(unsafe.Pointer(pfd)))
	if ret == 0 {
		return err
	}
	return nil
}

func DescribePixelFormat(hdc HDC, format INT, bytes UINT, pfd LPPIXELFORMATDESCRIPTOR) (INT, error) {
	ret, _, err := syscall.SyscallN(procDescribePixelFormat.Addr(), uintptr(hdc), uintptr(format), uintptr(bytes), uintptr(unsafe.Pointer(pfd)))
	if ret == 0 {
		return 0, err
	}
	return INT(ret), nil
}

func SwapBuffers(hdc HDC) error {
	ret, _, err := syscall.SyscallN(procSwapBuffers.Addr(), uintptr(hdc))
	if ret == 0 {
		return err
	}
	return nil
}

func RegOpenKeyEx(key HKEY, subKey LPCWSTR, options DWORD, access DWORD, result *HKEY) error {
	ret, _, _ := syscall.SyscallN(
		procRegOpenKeyExW.Addr(),
		uintptr(key),
		uintptr(unsafe.Pointer(subKey)),
		uintptr(options),
		uintptr(access),
		uintptr(unsafe.Pointer(result)),
	)
	if ret != 0 {
		return syscall.Errno(ret)
	}
	return nil
}

func RegQueryValueEx(key HKEY, name LPCWSTR, reserved *DWORD, typ *DWORD, data *BYTE, dataSize *DWORD) error {
	ret, _, _ := syscall.SyscallN(
		procRegQueryValueExW.Addr(),
		uintptr(key),
		uintptr(unsafe.Pointer(name)),
		uintptr(unsafe.Pointer(reserved)),
		uintptr(unsafe.Pointer(typ)),
		uintptr(unsafe.Pointer(data)),
		uintptr(unsafe.Pointer(dataSize)),
	)
	if ret != 0 {
		return syscall.Errno(ret)
	}
	return nil
}

func RegCloseKey(key HKEY) error {
	ret, _, _ := syscall.SyscallN(procRegCloseKey.Addr(), uintptr(key))
	if ret != 0 {
		return syscall.Errno(ret)
	}
	return nil
}

func CreateRectRgn(left, top, right, bottom int32) (HGDIOBJ, error) {
	ret, _, err := syscall.SyscallN(procCreateRectRgn.Addr(), uintptr(left), uintptr(top), uintptr(right), uintptr(bottom))
	if ret == 0 {
		return 0, err
	}
	return HGDIOBJ(ret), nil
}

func OpenClipboard(wnd HWND) bool {
	ret, _, _ := syscall.SyscallN(procOpenClipboard.Addr(), uintptr(wnd))
	return ret != 0
}

func CloseClipboard() bool {
	ret, _, _ := syscall.SyscallN(procCloseClipboard.Addr())
	return ret != 0
}

func EmptyClipboard() bool {
	ret, _, _ := syscall.SyscallN(procEmptyClipboard.Addr())
	return ret != 0
}

func IsClipboardFormatAvailable(format UINT) bool {
	ret, _, _ := syscall.SyscallN(procIsClipboardFormatAvailable.Addr(), uintptr(format))
	return ret != 0
}

func GetClipboardData(format UINT) HANDLE {
	ret, _, _ := syscall.SyscallN(procGetClipboardData.Addr(), uintptr(format))
	return HANDLE(ret)
}

func SetClipboardData(format UINT, mem HANDLE) HANDLE {
	ret, _, _ := syscall.SyscallN(procSetClipboardData.Addr(), uintptr(format), uintptr(mem))
	return HANDLE(ret)
}

func GlobalAlloc(flags UINT, byteSize uintptr) HGLOBAL {
	ret, _, _ := syscall.SyscallN(procGlobalAlloc.Addr(), uintptr(flags), byteSize)
	return HGLOBAL(ret)
}

func GlobalLock(mem HGLOBAL) unsafe.Pointer {
	ret, _, _ := syscall.SyscallN(procGlobalLock.Addr(), uintptr(mem))
	return unsafe.Pointer(ret)
}

func GlobalUnlock(mem HGLOBAL) bool {
	ret, _, _ := syscall.SyscallN(procGlobalUnlock.Addr(), uintptr(mem))
	return ret != 0
}

func GetMonitorInfoEx(monitor HMONITOR, info *MONITORINFOEXW) error {
	ret, _, err := syscall.SyscallN(procGetMonitorInfoW.Addr(), uintptr(monitor), uintptr(unsafe.Pointer(info)))
	if ret == FALSE {
		return err
	}
	return nil
}
func EnumDisplaySettings(device *uint16, mode DWORD, settings *DEVMODEW) bool {
	ret, _, _ := syscall.SyscallN(procEnumDisplaySettingsW.Addr(), uintptr(unsafe.Pointer(device)), uintptr(mode), uintptr(unsafe.Pointer(settings)))
	return ret != FALSE
}

// GetPointerInfo copies the current message's pointer facts.
func GetPointerInfo(id uint32, info *POINTER_INFO) bool {
	return cgo.CallRet[BOOL](procGetPointerInfo.Addr(), id, info) != FALSE
}

func GetPointerType(id uint32, kind *uint32) bool {
	return cgo.CallRet[BOOL](procGetPointerType.Addr(), id, kind) != FALSE
}

// GetPointerFrameInfo copies a native sample; nil requests its contact count.
func GetPointerFrameInfo(id uint32, count *uint32, info *POINTER_INFO) bool {
	return cgo.CallRet[BOOL](procGetPointerFrameInfo.Addr(), id, count, info) != FALSE
}

func InitializeTouchInjection(count, feedback uint32) bool {
	return cgo.CallRet[BOOL](procInitializeTouchInjection.Addr(), count, feedback) != FALSE
}
func InjectTouchInput(contacts []POINTER_TOUCH_INFO) bool {
	if len(contacts) == 0 {
		return false
	}
	return cgo.CallRet[BOOL](procInjectTouchInput.Addr(), uint32(len(contacts)), &contacts[0]) != FALSE
}

func GetGestureInfo(handle HANDLE, info *GESTUREINFO) bool {
	return cgo.CallRet[BOOL](procGetGestureInfo.Addr(), handle, info) != FALSE
}
func CloseGestureInfoHandle(handle HANDLE) bool {
	return cgo.CallRet[BOOL](procCloseGestureInfoHandle.Addr(), handle) != FALSE
}
