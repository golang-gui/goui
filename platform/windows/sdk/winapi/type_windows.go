package winapi

import (
	"syscall"
	"unsafe"
)

// GetUserPreferredUILanguages language-name output (rather than LANGID strings).
const MUI_LANGUAGE_NAME DWORD = 0x8

// C types
type (
	Cshort   = int16
	Cushort  = uint16
	Cint     = int32
	Cuint    = uint32
	Clong    = int32
	Culong   = uint32
	Cintptr  = int64
	Cuintptr = uint64
	Cvoidptr = unsafe.Pointer
)

// Windows API Basics
type (
	BYTE     = byte
	BOOL     = Cint
	SHORT    = Cshort
	ATOM     = Cushort
	INT      = Cint
	UINT     = Cuint
	LONG     = Clong
	LONG_PTR = Cintptr
	UINT_PTR = Cuintptr
	WORD     = Cushort
	DWORD    = Culong
	LRESULT  = LONG_PTR
	WCHAR    = uint16
	LPCWSTR  = *uint16
	LPWSTR   = *uint16
	LPVOID   = Cvoidptr
)

type (
	HANDLE  = syscall.Handle
	HGLOBAL = syscall.Handle
	HHOOK   = syscall.Handle
)

const (
	WH_GETMESSAGE  = 3
	WH_CALLWNDPROC = 4
)

type HOOKPROC uintptr

type CWPSTRUCT struct {
	LParam  LPARAM
	WParam  WPARAM
	Message UINT
	Hwnd    HWND
}

type INPUT_MESSAGE_SOURCE struct {
	DeviceType INT
	OriginId   INT
}

const (
	CF_UNICODETEXT = 13
	CF_HDROP       = 15
	GMEM_MOVEABLE  = 0x0002
)

const (
	FALSE = 0
	TRUE  = 1
)

const (
	WAIT_OBJECT_0 DWORD = 0x00000000
	WAIT_TIMEOUT  DWORD = 0x00000102
	WAIT_FAILED   DWORD = 0xFFFFFFFF
)

const (
	MK_LBUTTON  = 0x0001
	MK_RBUTTON  = 0x0002
	MK_SHIFT    = 0x0004
	MK_CONTROL  = 0x0008
	MK_MBUTTON  = 0x0010
	MK_XBUTTON1 = 0x0020
	MK_XBUTTON2 = 0x0040
)

const (
	VK_LBUTTON    = 0x01
	VK_RBUTTON    = 0x02
	VK_CANCEL     = 0x03
	VK_MBUTTON    = 0x04
	VK_XBUTTON1   = 0x05
	VK_XBUTTON2   = 0x06
	VK_BACK       = 0x08
	VK_TAB        = 0x09
	VK_RETURN     = 0x0D
	VK_SHIFT      = 0x10
	VK_CONTROL    = 0x11
	VK_MENU       = 0x12
	VK_PAUSE      = 0x13
	VK_APPS       = 0x5D
	VK_CAPITAL    = 0x14
	VK_ESCAPE     = 0x1B
	VK_SPACE      = 0x20
	VK_PRIOR      = 0x21
	VK_NEXT       = 0x22
	VK_END        = 0x23
	VK_HOME       = 0x24
	VK_LEFT       = 0x25
	VK_UP         = 0x26
	VK_RIGHT      = 0x27
	VK_DOWN       = 0x28
	VK_INSERT     = 0x2D
	VK_DELETE     = 0x2E
	VK_SNAPSHOT   = 0x2C
	VK_LWIN       = 0x5B
	VK_RWIN       = 0x5C
	VK_NUMPAD0    = 0x60
	VK_NUMPAD1    = 0x61
	VK_NUMPAD2    = 0x62
	VK_NUMPAD3    = 0x63
	VK_NUMPAD4    = 0x64
	VK_NUMPAD5    = 0x65
	VK_NUMPAD6    = 0x66
	VK_NUMPAD7    = 0x67
	VK_NUMPAD8    = 0x68
	VK_NUMPAD9    = 0x69
	VK_MULTIPLY   = 0x6A
	VK_ADD        = 0x6B
	VK_SUBTRACT   = 0x6D
	VK_DECIMAL    = 0x6E
	VK_DIVIDE     = 0x6F
	VK_F1         = 0x70
	VK_F24        = 0x87
	VK_NUMLOCK    = 0x90
	VK_SCROLL     = 0x91
	VK_LSHIFT     = 0xA0
	VK_RSHIFT     = 0xA1
	VK_LCONTROL   = 0xA2
	VK_RCONTROL   = 0xA3
	VK_LMENU      = 0xA4
	VK_RMENU      = 0xA5
	VK_OEM_1      = 0xBA
	VK_OEM_PLUS   = 0xBB
	VK_OEM_COMMA  = 0xBC
	VK_OEM_MINUS  = 0xBD
	VK_OEM_PERIOD = 0xBE
	VK_OEM_2      = 0xBF
	VK_OEM_3      = 0xC0
	VK_OEM_4      = 0xDB
	VK_OEM_5      = 0xDC
	VK_OEM_6      = 0xDD
	VK_OEM_7      = 0xDE
)

const (
	XBUTTON1 = 0x0001
	XBUTTON2 = 0x0002
)

const (
	TME_LEAVE     = 0x00000002
	TME_NONCLIENT = 0x00000010
	TME_CANCEL    = 0x80000000
)

const (
	GWL_STYLE    = -16
	GWL_EXSTYLE  = -20
	GWL_USERDATA = -21
)

// Non-client hit-test results.
const (
	HTNOWHERE     = 0
	HTCLIENT      = 1
	HTCAPTION     = 2
	HTSYSMENU     = 3
	HTMINBUTTON   = 8
	HTMAXBUTTON   = 9
	HTLEFT        = 10
	HTRIGHT       = 11
	HTTOP         = 12
	HTTOPLEFT     = 13
	HTTOPRIGHT    = 14
	HTBOTTOM      = 15
	HTBOTTOMLEFT  = 16
	HTBOTTOMRIGHT = 17
	HTCLOSE       = 20
)

const (
	SC_SIZE     = 0xF000
	SC_MINIMIZE = 0xF020
	SC_MAXIMIZE = 0xF030
	SC_CLOSE    = 0xF060
)

const (
	MF_BYCOMMAND = 0x0000
	MF_GRAYED    = 0x0001
)

const (
	DWMWA_NCRENDERING_ENABLED   = 1
	DWMWA_CAPTION_BUTTON_BOUNDS = 5
)

const (
	SM_CXSIZEFRAME    = 32
	SM_CYSIZEFRAME    = 33
	SM_CXPADDEDBORDER = 92
)

const (
	MONITOR_DEFAULTTONULL    = 0
	MONITOR_DEFAULTTOPRIMARY = 1
	MONITOR_DEFAULTTONEAREST = 2
)

const (
	WHEEL_DELTA = 120
)

// Windows API Objects
type (
	WPARAM = UINT_PTR
	LPARAM = LONG_PTR

	WNDPROC   = uintptr
	HINSTANCE = syscall.Handle
	HMODULE   = syscall.Handle
	HWND      = syscall.Handle
	HMENU     = syscall.Handle
	HGDIOBJ   = syscall.Handle
	HDC       = syscall.Handle
	HBITMAP   = syscall.Handle
	HICON     = syscall.Handle
	HCURSOR   = syscall.Handle
	HBRUSH    = syscall.Handle
	HKEY      = syscall.Handle
	HMONITOR  = syscall.Handle
)

//Windows API Structs

type POINT struct {
	X, Y LONG
}

type RECT struct {
	Left, Top, Right, Bottom LONG
}
type LPRECT = *RECT

type WINDOWPOS struct {
	Hwnd, InsertAfter HWND
	X, Y, CX, CY      INT
	Flags             UINT
}

type NCCALCSIZE_PARAMS struct {
	Rects     [3]RECT
	WindowPos *WINDOWPOS
}

type MONITORINFO struct {
	Size    DWORD
	Monitor RECT
	Work    RECT
	Flags   DWORD
}

type WINDOWPLACEMENT struct {
	Length         UINT
	Flags          UINT
	ShowCmd        UINT
	MinPosition    POINT
	MaxPosition    POINT
	NormalPosition RECT
}

type MARGINS struct {
	CXLeftWidth, CXRightWidth   INT
	CYTopHeight, CYBottomHeight INT
}

// MINMAXINFO is sent via WM_GETMINMAXINFO so an application can override the
// default minimum/maximum window sizes. All values are in physical pixels and
// refer to the whole window (frame included), not the client area.
type MINMAXINFO struct {
	Reserved     POINT
	MaxSize      POINT
	MaxPosition  POINT
	MinTrackSize POINT
	MaxTrackSize POINT
}

type MSG struct {
	Hwnd    HWND
	Message UINT
	WParam  WPARAM
	LParam  LPARAM
	Time    DWORD
	Pt      POINT
}
type LPMSG = *MSG

type PAINTSTRUCT struct {
	Hdc       HDC
	Erase     BOOL
	Paint     RECT
	Restore   BOOL
	IncUpdate BOOL
	reserved  [32]BYTE
}
type LPPAINTSTRUCT = *PAINTSTRUCT

type TRACKMOUSEEVENT struct {
	Size      DWORD
	Flags     DWORD
	Track     HWND
	HoverTime DWORD
}

type WNDCLASSEX struct {
	Size       UINT
	Style      UINT
	WndProc    WNDPROC
	ClsExtra   Cint
	WndExtra   Cint
	Instance   HINSTANCE
	Icon       HICON
	Cursor     HCURSOR
	Background HBRUSH
	MenuName   LPCWSTR
	ClassName  LPCWSTR
	IconSm     HICON
}

const Sizeof_WNDCLASSEX = 80

type LOGFONT struct {
	Height         LONG
	Width          LONG
	Escapement     LONG
	Orientation    LONG
	Weight         LONG
	Italic         BYTE
	Underline      BYTE
	StrikeOut      BYTE
	CharSet        BYTE
	OutPrecision   BYTE
	ClipPrecision  BYTE
	Quality        BYTE
	PitchAndFamily BYTE
	FaceName       [LF_FACESIZE]WCHAR
}

const LF_FACESIZE = 32

type NONCLIENTMETRICS struct {
	Size               UINT
	BorderWidth        INT
	ScrollWidth        INT
	ScrollHeight       INT
	CaptionWidth       INT
	CaptionHeight      INT
	CaptionFont        LOGFONT
	SmallCaptionWidth  INT
	SmallCaptionHeight INT
	SmallCaptionFont   LOGFONT
	MenuWidth          INT
	MenuHeight         INT
	MenuFont           LOGFONT
	StatusFont         LOGFONT
	MessageFont        LOGFONT
	PaddedBorderWidth  INT
}

const Sizeof_NONCLIENTMETRICS = 504

type CREATESTRUCT struct {
	CreateParams LPVOID
	Instance     HINSTANCE
	Menu         HMENU
	HwndParent   HWND
	CY           Cint
	CX           Cint
	Style        LONG
	Name         LPCWSTR
	Class        LPWSTR
	ExStyle      DWORD
}
type LPCREATESTRUCT = *CREATESTRUCT

type FLASHWINFO struct {
	Size    UINT
	Hwnd    HWND
	Flags   DWORD
	Count   UINT
	Timeout DWORD
}
type PFLASHWINFO = *FLASHWINFO

// GDI

type BITMAPINFOHEADER struct {
	Size          DWORD
	Width         LONG
	Height        LONG
	Planes        WORD
	BitCount      WORD
	Compression   DWORD
	SizeImage     DWORD
	XPelsPerMeter LONG
	YPelsPerMeter LONG
	ClrUsed       DWORD
	ClrImportant  DWORD
}

const Sizeof_BITMAPINFOHEADER = 40

type PBITMAPINFOHEADER = *BITMAPINFOHEADER
type LPBITMAPINFOHEADER = *BITMAPINFOHEADER

type BITMAPINFO struct {
	Header BITMAPINFOHEADER
	Colors RGBQUAD
}

const (
	DIB_RGB_COLORS = 0
	SRCCOPY        = 0x00CC0020
	CLR_INVALID    = 0xFFFFFFFF
)

type RGBQUAD struct {
	Blue     BYTE
	Green    BYTE
	Red      BYTE
	Reserved BYTE
}

const (
	FR_PRIVATE  = 0x10
	FR_NOT_ENUM = 0x20
)

type PIXELFORMATDESCRIPTOR struct {
	Size           WORD
	Version        WORD
	Flags          DWORD
	PixelType      BYTE
	ColorBits      BYTE
	RedBits        BYTE
	RedShift       BYTE
	GreenBits      BYTE
	GreenShift     BYTE
	BlueBits       BYTE
	BlueShift      BYTE
	AlphaBits      BYTE
	AlphaShift     BYTE
	AccumBits      BYTE
	AccumRedBits   BYTE
	AccumGreenBits BYTE
	AccumBlueBits  BYTE
	AccumAlphaBits BYTE
	DepthBits      BYTE
	StencilBits    BYTE
	AuxBuffers     BYTE
	LayerType      BYTE
	Reserved       BYTE
	LayerMask      DWORD
	VisibleMask    DWORD
	DamageMask     DWORD
}

type LPPIXELFORMATDESCRIPTOR = *PIXELFORMATDESCRIPTOR

const Sizeof_PIXELFORMATDESCRIPTOR = 40

const (
	/* pixel types */

	PFD_TYPE_RGBA       = 0
	PFD_TYPE_COLORINDEX = 1

	/* layer types */

	PFD_MAIN_PLANE     = 0
	PFD_OVERLAY_PLANE  = 1
	PFD_UNDERLAY_PLANE = -1

	/* PIXELFORMATDESCRIPTOR flags */

	PFD_DOUBLEBUFFER         = 0x00000001
	PFD_STEREO               = 0x00000002
	PFD_DRAW_TO_WINDOW       = 0x00000004
	PFD_DRAW_TO_BITMAP       = 0x00000008
	PFD_SUPPORT_GDI          = 0x00000010
	PFD_SUPPORT_OPENGL       = 0x00000020
	PFD_GENERIC_FORMAT       = 0x00000040
	PFD_NEED_PALETTE         = 0x00000080
	PFD_NEED_SYSTEM_PALETTE  = 0x00000100
	PFD_SWAP_EXCHANGE        = 0x00000200
	PFD_SWAP_COPY            = 0x00000400
	PFD_SWAP_LAYER_BUFFERS   = 0x00000800
	PFD_GENERIC_ACCELERATED  = 0x00001000
	PFD_SUPPORT_DIRECTDRAW   = 0x00002000
	PFD_DIRECT3D_ACCELERATED = 0x00004000
	PFD_SUPPORT_COMPOSITION  = 0x00008000

	/* PIXELFORMATDESCRIPTOR flags for use in ChoosePixelFormat only */

	PFD_DEPTH_DONTCARE        = 0x20000000
	PFD_DOUBLEBUFFER_DONTCARE = 0x40000000
	PFD_STEREO_DONTCARE       = 0x80000000
)

// DPI
type DPI_AWARENESS_CONTEXT = int

const (
	DPI_AWARENESS_CONTEXT_UNAWARE              = DPI_AWARENESS_CONTEXT(-1)
	DPI_AWARENESS_CONTEXT_SYSTEM_AWARE         = DPI_AWARENESS_CONTEXT(-2)
	DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE    = DPI_AWARENESS_CONTEXT(-3)
	DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = DPI_AWARENESS_CONTEXT(-4)
	DPI_AWARENESS_CONTEXT_UNAWARE_GDISCALED    = DPI_AWARENESS_CONTEXT(-5)
)

const (
	SPI_GETNONCLIENTMETRICS = 0x0029
)

const (
	LOGPIXELSY = 90
)

const (
	HKEY_CURRENT_USER  HKEY = 0x80000001
	HKEY_LOCAL_MACHINE HKEY = 0x80000002

	KEY_READ  = 0x20019
	REG_SZ    = 1
	REG_DWORD = 4
)

// Class styles
const (
	CS_VREDRAW         = 0x0001
	CS_HREDRAW         = 0x0002
	CS_DBLCLKS         = 0x0008
	CS_OWNDC           = 0x0020
	CS_CLASSDC         = 0x0040
	CS_PARENTDC        = 0x0080
	CS_NOCLOSE         = 0x0200
	CS_SAVEBITS        = 0x0800
	CS_BYTEALIGNCLIENT = 0x1000
	CS_BYTEALIGNWINDOW = 0x2000
	CS_GLOBALCLASS     = 0x4000
	CS_IME             = 0x00010000
)

// Color Types
const (
	COLOR_BACKGROUND      = 1
	COLOR_ACTIVECAPTION   = 2
	COLOR_INACTIVECAPTION = 3
	COLOR_WINDOW          = 5
	COLOR_WINDOWFRAME     = 6
)

// Window Styles
const (
	WS_OVERLAPPED   = 0x00000000
	WS_POPUP        = 0x80000000
	WS_CHILD        = 0x40000000
	WS_MINIMIZE     = 0x20000000
	WS_VISIBLE      = 0x10000000
	WS_DISABLED     = 0x08000000
	WS_CLIPSIBLINGS = 0x04000000
	WS_CLIPCHILDREN = 0x02000000
	WS_MAXIMIZE     = 0x01000000
	WS_CAPTION      = 0x00C00000 /* WS_BORDER | WS_DLGFRAME  */
	WS_BORDER       = 0x00800000
	WS_DLGFRAME     = 0x00400000
	WS_VSCROLL      = 0x00200000
	WS_HSCROLL      = 0x00100000
	WS_SYSMENU      = 0x00080000
	WS_THICKFRAME   = 0x00040000
	WS_GROUP        = 0x00020000
	WS_TABSTOP      = 0x00010000

	WS_MINIMIZEBOX = 0x00020000
	WS_MAXIMIZEBOX = 0x00010000

	WS_TILED       = WS_OVERLAPPED
	WS_ICONIC      = WS_MINIMIZE
	WS_SIZEBOX     = WS_THICKFRAME
	WS_TILEDWINDOW = WS_OVERLAPPEDWINDOW
)

/*
 * Extended Window Styles
 */
const (
	WS_EX_DLGMODALFRAME       = 0x00000001
	WS_EX_NOPARENTNOTIFY      = 0x00000004
	WS_EX_TOPMOST             = 0x00000008
	WS_EX_ACCEPTFILES         = 0x00000010
	WS_EX_TRANSPARENT         = 0x00000020
	WS_EX_MDICHILD            = 0x00000040
	WS_EX_TOOLWINDOW          = 0x00000080
	WS_EX_WINDOWEDGE          = 0x00000100
	WS_EX_CLIENTEDGE          = 0x00000200
	WS_EX_CONTEXTHELP         = 0x00000400
	WS_EX_RIGHT               = 0x00001000
	WS_EX_LEFT                = 0x00000000
	WS_EX_RTLREADING          = 0x00002000
	WS_EX_LTRREADING          = 0x00000000
	WS_EX_LEFTSCROLLBAR       = 0x00004000
	WS_EX_RIGHTSCROLLBAR      = 0x00000000
	WS_EX_CONTROLPARENT       = 0x00010000
	WS_EX_STATICEDGE          = 0x00020000
	WS_EX_APPWINDOW           = 0x00040000
	WS_EX_OVERLAPPEDWINDOW    = (WS_EX_WINDOWEDGE | WS_EX_CLIENTEDGE)
	WS_EX_PALETTEWINDOW       = (WS_EX_WINDOWEDGE | WS_EX_TOOLWINDOW | WS_EX_TOPMOST)
	WS_EX_LAYERED             = 0x00080000
	WS_EX_NOINHERITLAYOUT     = 0x00100000 // Disable inheritence of mirroring by children
	WS_EX_NOREDIRECTIONBITMAP = 0x00200000
	WS_EX_LAYOUTRTL           = 0x00400000 // Right to left mirroring
	WS_EX_COMPOSITED          = 0x02000000
	WS_EX_NOACTIVATE          = 0x08000000
)

// Common Window Styles
const (
	WS_OVERLAPPEDWINDOW = WS_OVERLAPPED | WS_CAPTION | WS_SYSMENU | WS_THICKFRAME | WS_MINIMIZEBOX | WS_MAXIMIZEBOX
	WS_POPUPWINDOW      = WS_POPUP | WS_BORDER | WS_SYSMENU
)

const CW_USEDEFAULT = 0x80000000

// ShowWindow Commands
const (
	SW_HIDE            = 0
	SW_SHOWNORMAL      = 1
	SW_NORMAL          = 1
	SW_SHOWMINIMIZED   = 2
	SW_SHOWMAXIMIZED   = 3
	SW_MAXIMIZE        = 3
	SW_SHOWNOACTIVATE  = 4
	SW_SHOW            = 5
	SW_MINIMIZE        = 6
	SW_SHOWMINNOACTIVE = 7
	SW_SHOWNA          = 8
	SW_RESTORE         = 9
	SW_SHOWDEFAULT     = 10
	SW_FORCEMINIMIZE   = 11
	SW_MAX             = 11
)

// SetWindowPos insertAfter values
const (
	HWND_TOP       = 0
	HWND_BOTTOM    = 1
	HWND_TOPMOST   = -1
	HWND_NOTOPMOST = -2
)

// SetWindowPos Flags
const (
	SWP_NOSIZE         = 0x0001
	SWP_NOMOVE         = 0x0002
	SWP_NOZORDER       = 0x0004
	SWP_NOREDRAW       = 0x0008
	SWP_NOACTIVATE     = 0x0010
	SWP_FRAMECHANGED   = 0x0020 /* The frame changed: send WM_NCCALCSIZE */
	SWP_SHOWWINDOW     = 0x0040
	SWP_HIDEWINDOW     = 0x0080
	SWP_NOCOPYBITS     = 0x0100
	SWP_NOOWNERZORDER  = 0x0200 /* Don't do owner Z ordering */
	SWP_NOSENDCHANGING = 0x0400 /* Don't send WM_WINDOWPOSCHANGING */
	SWP_DRAWFRAME      = SWP_FRAMECHANGED
	SWP_NOREPOSITION   = SWP_NOOWNERZORDER
	SWP_DEFERERASE     = 0x2000 // same as SWP_DEFERDRAWING
	SWP_ASYNCWINDOWPOS = 0x4000 // same as SWP_CREATESPB
)

const (
	FLASHW_STOP      = 0
	FLASHW_CAPTION   = 0x00000001
	FLASHW_TRAY      = 0x00000002
	FLASHW_ALL       = (FLASHW_CAPTION | FLASHW_TRAY)
	FLASHW_TIMER     = 0x00000004
	FLASHW_TIMERNOFG = 0x0000000C
)

// Standard Cursor IDs
var (
	IDC_ARROW       = LPWSTR(unsafe.Pointer(uintptr(32512)))
	IDC_IBEAM       = LPWSTR(unsafe.Pointer(uintptr(32513)))
	IDC_WAIT        = LPWSTR(unsafe.Pointer(uintptr(32514)))
	IDC_CROSS       = LPWSTR(unsafe.Pointer(uintptr(32515)))
	IDC_UPARROW     = LPWSTR(unsafe.Pointer(uintptr(32516)))
	IDC_SIZE        = LPWSTR(unsafe.Pointer(uintptr(32640)))
	IDC_ICON        = LPWSTR(unsafe.Pointer(uintptr(32641)))
	IDC_SIZENWSE    = LPWSTR(unsafe.Pointer(uintptr(32642)))
	IDC_SIZENESW    = LPWSTR(unsafe.Pointer(uintptr(32643)))
	IDC_SIZEWE      = LPWSTR(unsafe.Pointer(uintptr(32644)))
	IDC_SIZENS      = LPWSTR(unsafe.Pointer(uintptr(32645)))
	IDC_SIZEALL     = LPWSTR(unsafe.Pointer(uintptr(32646)))
	IDC_NO          = LPWSTR(unsafe.Pointer(uintptr(32648)))
	IDC_HAND        = LPWSTR(unsafe.Pointer(uintptr(32649)))
	IDC_APPSTARTING = LPWSTR(unsafe.Pointer(uintptr(32650)))
	IDC_HELP        = LPWSTR(unsafe.Pointer(uintptr(32651)))
)

// PeekMessage options
const (
	PM_NOREMOVE = 0x0000
	PM_REMOVE   = 0x0001
	PM_NOYIELD  = 0x0002
)

// Window Messages
const (
	WM_NULL    = 0x0000
	WM_CREATE  = 0x0001
	WM_DESTROY = 0x0002
	WM_MOVE    = 0x0003
	WM_SIZE    = 0x0005

	WM_ACTIVATE = 0x0006

	WM_SETFOCUS      = 0x0007
	WM_KILLFOCUS     = 0x0008
	WM_ENABLE        = 0x000A
	WM_SETREDRAW     = 0x000B
	WM_SETTEXT       = 0x000C
	WM_GETTEXT       = 0x000D
	WM_GETTEXTLENGTH = 0x000E
	WM_PAINT         = 0x000F
	WM_CLOSE         = 0x0010

	WM_QUERYENDSESSION = 0x0011
	WM_QUERYOPEN       = 0x0013
	WM_ENDSESSION      = 0x0016

	WM_QUIT           = 0x0012
	WM_ERASEBKGND     = 0x0014
	WM_SYSCOLORCHANGE = 0x0015
	WM_SHOWWINDOW     = 0x0018
	WM_WININICHANGE   = 0x001A

	WM_SETTINGCHANGE = WM_WININICHANGE

	WM_DEVMODECHANGE = 0x001B
	WM_ACTIVATEAPP   = 0x001C
	WM_FONTCHANGE    = 0x001D
	WM_TIMECHANGE    = 0x001E
	WM_CANCELMODE    = 0x001F
	WM_SETCURSOR     = 0x0020
	WM_MOUSEACTIVATE = 0x0021
	WM_CHILDACTIVATE = 0x0022

	// WM_MOUSEACTIVATE return codes.
	MA_ACTIVATE         = 1
	MA_ACTIVATEANDEAT   = 2
	MA_NOACTIVATE       = 3
	MA_NOACTIVATEANDEAT = 4
	WM_QUEUESYNC        = 0x0023

	WM_GETMINMAXINFO = 0x0024

	WM_PAINTICON      = 0x0026
	WM_ICONERASEBKGND = 0x0027
	WM_NEXTDLGCTL     = 0x0028
	WM_SPOOLERSTATUS  = 0x002A
	WM_DRAWITEM       = 0x002B
	WM_MEASUREITEM    = 0x002C
	WM_DELETEITEM     = 0x002D
	WM_VKEYTOITEM     = 0x002E
	WM_CHARTOITEM     = 0x002F
	WM_SETFONT        = 0x0030
	WM_GETFONT        = 0x0031
	WM_SETHOTKEY      = 0x0032
	WM_GETHOTKEY      = 0x0033
	WM_QUERYDRAGICON  = 0x0037
	WM_COMPAREITEM    = 0x0039

	WM_GETOBJECT = 0x003D

	WM_COMPACTING        = 0x0041
	WM_COMMNOTIFY        = 0x0044 /* no longer suported */
	WM_WINDOWPOSCHANGING = 0x0046
	WM_WINDOWPOSCHANGED  = 0x0047

	WM_POWER = 0x0048

	WM_COPYDATA      = 0x004A
	WM_CANCELJOURNAL = 0x004B

	WM_NOTIFY                 = 0x004E
	WM_INPUTLANGCHANGEREQUEST = 0x0050
	WM_INPUTLANGCHANGE        = 0x0051
	WM_TCARD                  = 0x0052
	WM_HELP                   = 0x0053
	WM_USERCHANGED            = 0x0054
	WM_NOTIFYFORMAT           = 0x0055

	WM_CONTEXTMENU   = 0x007B
	WM_STYLECHANGING = 0x007C
	WM_STYLECHANGED  = 0x007D
	WM_DISPLAYCHANGE = 0x007E
	WM_GETICON       = 0x007F
	WM_SETICON       = 0x0080

	WM_NCCREATE   = 0x0081
	WM_NCDESTROY  = 0x0082
	WM_NCCALCSIZE = 0x0083
	WM_NCHITTEST  = 0x0084
	WM_NCPAINT    = 0x0085
	WM_NCACTIVATE = 0x0086
	WM_GETDLGCODE = 0x0087

	WM_SYNCPAINT = 0x0088

	WM_NCMOUSEMOVE     = 0x00A0
	WM_NCLBUTTONDOWN   = 0x00A1
	WM_NCLBUTTONUP     = 0x00A2
	WM_NCLBUTTONDBLCLK = 0x00A3
	WM_NCRBUTTONDOWN   = 0x00A4
	WM_NCRBUTTONUP     = 0x00A5
	WM_NCRBUTTONDBLCLK = 0x00A6
	WM_NCMBUTTONDOWN   = 0x00A7
	WM_NCMBUTTONUP     = 0x00A8
	WM_NCMBUTTONDBLCLK = 0x00A9

	WM_NCXBUTTONDOWN   = 0x00AB
	WM_NCXBUTTONUP     = 0x00AC
	WM_NCXBUTTONDBLCLK = 0x00AD

	WM_INPUT_DEVICE_CHANGE = 0x00FE

	WM_INPUT = 0x00FF

	WM_KEYFIRST    = 0x0100
	WM_KEYDOWN     = 0x0100
	WM_KEYUP       = 0x0101
	WM_CHAR        = 0x0102
	WM_DEADCHAR    = 0x0103
	WM_SYSKEYDOWN  = 0x0104
	WM_SYSKEYUP    = 0x0105
	WM_SYSCHAR     = 0x0106
	WM_SYSDEADCHAR = 0x0107

	WM_UNICHAR = 0x0109
	WM_KEYLAST = 0x0109

	WM_IME_STARTCOMPOSITION = 0x010D
	WM_IME_ENDCOMPOSITION   = 0x010E
	WM_IME_COMPOSITION      = 0x010F
	WM_IME_KEYLAST          = 0x010F

	WM_INITDIALOG    = 0x0110
	WM_COMMAND       = 0x0111
	WM_SYSCOMMAND    = 0x0112
	WM_TIMER         = 0x0113
	WM_HSCROLL       = 0x0114
	WM_VSCROLL       = 0x0115
	WM_INITMENU      = 0x0116
	WM_INITMENUPOPUP = 0x0117

	WM_GESTURE       = 0x0119
	WM_GESTURENOTIFY = 0x011A

	WM_MENUSELECT      = 0x011F
	WM_MENUCHAR        = 0x0120
	WM_ENTERIDLE       = 0x0121
	WM_MENURBUTTONUP   = 0x0122
	WM_MENUDRAG        = 0x0123
	WM_MENUGETOBJECT   = 0x0124
	WM_UNINITMENUPOPUP = 0x0125
	WM_MENUCOMMAND     = 0x0126

	WM_CHANGEUISTATE = 0x0127
	WM_UPDATEUISTATE = 0x0128
	WM_QUERYUISTATE  = 0x0129

	WM_CTLCOLORMSGBOX    = 0x0132
	WM_CTLCOLOREDIT      = 0x0133
	WM_CTLCOLORLISTBOX   = 0x0134
	WM_CTLCOLORBTN       = 0x0135
	WM_CTLCOLORDLG       = 0x0136
	WM_CTLCOLORSCROLLBAR = 0x0137
	WM_CTLCOLORSTATIC    = 0x0138

	WM_MOUSEFIRST    = 0x0200
	WM_MOUSEMOVE     = 0x0200
	WM_LBUTTONDOWN   = 0x0201
	WM_LBUTTONUP     = 0x0202
	WM_LBUTTONDBLCLK = 0x0203
	WM_RBUTTONDOWN   = 0x0204
	WM_RBUTTONUP     = 0x0205
	WM_RBUTTONDBLCLK = 0x0206
	WM_MBUTTONDOWN   = 0x0207
	WM_MBUTTONUP     = 0x0208
	WM_MBUTTONDBLCLK = 0x0209

	WM_MOUSEWHEEL = 0x020A

	WM_XBUTTONDOWN   = 0x020B
	WM_XBUTTONUP     = 0x020C
	WM_XBUTTONDBLCLK = 0x020D

	WM_MOUSEHWHEEL = 0x020E
	WM_MOUSELAST   = 0x020E

	WM_PARENTNOTIFY  = 0x0210
	WM_ENTERMENULOOP = 0x0211
	WM_EXITMENULOOP  = 0x0212

	WM_NEXTMENU       = 0x0213
	WM_SIZING         = 0x0214
	WM_CAPTURECHANGED = 0x0215
	WM_MOVING         = 0x0216

	WM_POWERBROADCAST = 0x0218

	WM_DEVICECHANGE = 0x0219

	WM_MDICREATE      = 0x0220
	WM_MDIDESTROY     = 0x0221
	WM_MDIACTIVATE    = 0x0222
	WM_MDIRESTORE     = 0x0223
	WM_MDINEXT        = 0x0224
	WM_MDIMAXIMIZE    = 0x0225
	WM_MDITILE        = 0x0226
	WM_MDICASCADE     = 0x0227
	WM_MDIICONARRANGE = 0x0228
	WM_MDIGETACTIVE   = 0x0229

	WM_MDISETMENU     = 0x0230
	WM_ENTERSIZEMOVE  = 0x0231
	WM_EXITSIZEMOVE   = 0x0232
	WM_DROPFILES      = 0x0233
	WM_MDIREFRESHMENU = 0x0234

	WM_POINTERDEVICECHANGE     = 0x238
	WM_POINTERDEVICEINRANGE    = 0x239
	WM_POINTERDEVICEOUTOFRANGE = 0x23A

	WM_TOUCH = 0x0240

	WM_NCPOINTERUPDATE       = 0x0241
	WM_NCPOINTERDOWN         = 0x0242
	WM_NCPOINTERUP           = 0x0243
	WM_POINTERUPDATE         = 0x0245
	WM_POINTERDOWN           = 0x0246
	WM_POINTERUP             = 0x0247
	WM_POINTERENTER          = 0x0249
	WM_POINTERLEAVE          = 0x024A
	WM_POINTERACTIVATE       = 0x024B
	WM_POINTERCAPTURECHANGED = 0x024C
	WM_TOUCHHITTESTING       = 0x024D
	WM_POINTERWHEEL          = 0x024E
	WM_POINTERHWHEEL         = 0x024F
	DM_POINTERHITTEST        = 0x0250
	WM_POINTERROUTEDTO       = 0x0251
	WM_POINTERROUTEDAWAY     = 0x0252
	WM_POINTERROUTEDRELEASED = 0x0253

	WM_IME_SETCONTEXT      = 0x0281
	WM_IME_NOTIFY          = 0x0282
	WM_IME_CONTROL         = 0x0283
	WM_IME_COMPOSITIONFULL = 0x0284
	WM_IME_SELECT          = 0x0285
	WM_IME_CHAR            = 0x0286

	WM_IME_REQUEST = 0x0288

	WM_IME_KEYDOWN = 0x0290
	WM_IME_KEYUP   = 0x0291

	WM_MOUSEHOVER = 0x02A1
	WM_MOUSELEAVE = 0x02A3

	WM_NCMOUSEHOVER = 0x02A0
	WM_NCMOUSELEAVE = 0x02A2

	WM_WTSSESSION_CHANGE = 0x02B1

	WM_TABLET_FIRST = 0x02c0
	WM_TABLET_LAST  = 0x02df

	WM_DPICHANGED              = 0x02E0
	WM_DPICHANGED_BEFOREPARENT = 0x02E2
	WM_DPICHANGED_AFTERPARENT  = 0x02E3
	WM_GETDPISCALEDSIZE        = 0x02E4

	WM_CUT               = 0x0300
	WM_COPY              = 0x0301
	WM_PASTE             = 0x0302
	WM_CLEAR             = 0x0303
	WM_UNDO              = 0x0304
	WM_RENDERFORMAT      = 0x0305
	WM_RENDERALLFORMATS  = 0x0306
	WM_DESTROYCLIPBOARD  = 0x0307
	WM_DRAWCLIPBOARD     = 0x0308
	WM_PAINTCLIPBOARD    = 0x0309
	WM_VSCROLLCLIPBOARD  = 0x030A
	WM_SIZECLIPBOARD     = 0x030B
	WM_ASKCBFORMATNAME   = 0x030C
	WM_CHANGECBCHAIN     = 0x030D
	WM_HSCROLLCLIPBOARD  = 0x030E
	WM_QUERYNEWPALETTE   = 0x030F
	WM_PALETTEISCHANGING = 0x0310
	WM_PALETTECHANGED    = 0x0311
	WM_HOTKEY            = 0x0312

	WM_PRINT       = 0x0317
	WM_PRINTCLIENT = 0x0318

	WM_APPCOMMAND = 0x0319

	WM_THEMECHANGED = 0x031A

	WM_CLIPBOARDUPDATE = 0x031D

	WM_DWMCOMPOSITIONCHANGED       = 0x031E
	WM_DWMNCRENDERINGCHANGED       = 0x031F
	WM_DWMCOLORIZATIONCOLORCHANGED = 0x0320
	WM_DWMWINDOWMAXIMIZEDCHANGE    = 0x0321

	WM_DWMSENDICONICTHUMBNAIL         = 0x0323
	WM_DWMSENDICONICLIVEPREVIEWBITMAP = 0x0326

	WM_GETTITLEBARINFOEX = 0x033F

	WM_HANDHELDFIRST = 0x0358
	WM_HANDHELDLAST  = 0x035F

	WM_AFXFIRST = 0x0360
	WM_AFXLAST  = 0x037F

	WM_PENWINFIRST = 0x0380
	WM_PENWINLAST  = 0x038F

	WM_APP  = 0x8000
	WM_USER = 0x0400
)

// MONITORINFOEXW and DEVMODEW retain the native display-query ABI.
type MONITORINFOEXW struct {
	MONITORINFO
	Device [32]uint16
}
type DEVMODEW struct {
	DeviceName                                                                                     [32]uint16
	SpecVersion, DriverVersion, Size, DriverExtra                                                  uint16
	Fields                                                                                         uint32
	Display                                                                                        [4]int32
	Color, Duplex, YResolution, TTOption, Collate                                                  int16
	FormName                                                                                       [32]uint16
	LogPixels                                                                                      uint16
	BitsPerPel, PelsWidth, PelsHeight, DisplayFlags, DisplayFrequency                              uint32
	ICMMethod, ICMIntent, MediaType, DitherType, Reserved1, Reserved2, PanningWidth, PanningHeight uint32
}

const ENUM_CURRENT_SETTINGS = ^DWORD(0)

// POINTER_INFO mirrors winuser.h on the supported Windows x64 ABI.
type POINTER_INFO struct {
	PointerType           uint32
	PointerID             uint32
	FrameID               uint32
	PointerFlags          uint32
	SourceDevice          HANDLE
	HwndTarget            HWND
	PtPixelLocation       POINT
	PtHimetricLocation    POINT
	PtPixelLocationRaw    POINT
	PtHimetricLocationRaw POINT
	DwTime                uint32
	HistoryCount          uint32
	InputData             int32
	DwKeyStates           uint32
	PerformanceCount      uint64
	ButtonChangeType      uint32
}

const (
	PT_TOUCH               = 2
	PT_TOUCHPAD            = 5
	POINTER_FLAG_INCONTACT = 0x4
	POINTER_FLAG_CANCELED  = 0x8000
	POINTER_FLAG_DOWN      = 0x10000
	POINTER_FLAG_UPDATE    = 0x20000
	POINTER_FLAG_UP        = 0x40000
)

// POINTER_TOUCH_INFO mirrors winuser.h, including raw and adjusted contact areas.
type POINTER_TOUCH_INFO struct {
	PointerInfo             POINTER_INFO
	TouchFlags, TouchMask   uint32
	RcContact, RcContactRaw RECT
	Orientation, Pressure   uint32
}

// GESTUREINFO retains Win32's screen-coordinate POINTS and argument payload.
type GESTUREINFO struct {
	CbSize, DwFlags, DwID      uint32
	HwndTarget                 HWND
	PtsLocation                struct{ X, Y int16 }
	DwInstanceID, DwSequenceID uint32
	UllArguments               uint64
	CbExtraArgs                uint32
}
