package xlib

import (
	"unsafe"

	"github.com/goexlib/cgo"
)

type ID uintptr

type Bool int32

const (
	False Bool = iota
	True
)

type Status int32

type Display ID

// ErrorEvent is XErrorEvent; Serial identifies the failed protocol request.
type ErrorEvent struct {
	Type        int32
	Display     Display
	ResourceID  ID
	Serial      uintptr
	ErrorCode   uint8
	RequestCode uint8
	MinorCode   uint8
}

type ErrorHandler uintptr

const (
	BadValue         = 2
	BadWindow        = 3
	BadMatch         = 8
	BadDrawable      = 9
	BadAlloc         = 11
	RequestSendEvent = 25
)

// ClassHint is XClassHint. Both fields point to null-terminated strings.
type ClassHint struct {
	ResName  *byte
	ResClass *byte
}

type Atom ID

const (
	AtomNone               = 0
	AtomAny                = 0
	AtomPrimary            = 1
	AtomSecondary          = 2
	AtomArc                = 3
	AtomAtom               = 4
	AtomBitmap             = 5
	AtomCardinal           = 6
	AtomColormap           = 7
	AtomCursor             = 8
	AtomCutBuffer0         = 9
	AtomCutBuffer1         = 10
	AtomCutBuffer2         = 11
	AtomCutBuffer3         = 12
	AtomCutBuffer4         = 13
	AtomCutBuffer5         = 14
	AtomCutBuffer6         = 15
	AtomCutBuffer7         = 16
	AtomDrawable           = 17
	AtomFont               = 18
	AtomInteger            = 19
	AtomPixmap             = 20
	AtomPoint              = 21
	AtomRectangle          = 22
	AtomResourceManager    = 23
	AtomRgbColorMap        = 24
	AtomRgbBestMap         = 25
	AtomRgbBlueMap         = 26
	AtomRgbDefaultMap      = 27
	AtomRgbGrayMap         = 28
	AtomRgbGreenMap        = 29
	AtomRgbRedMap          = 30
	AtomString             = 31
	AtomVisualid           = 32
	AtomWindow             = 33
	AtomWmCommand          = 34
	AtomWmHints            = 35
	AtomWmClientMachine    = 36
	AtomWmIconName         = 37
	AtomWmIconSize         = 38
	AtomWmName             = 39
	AtomWmNormalHints      = 40
	AtomWmSizeHints        = 41
	AtomWmZoomHints        = 42
	AtomMinSpace           = 43
	AtomNormSpace          = 44
	AtomMaxSpace           = 45
	AtomEndSpace           = 46
	AtomSuperscriptX       = 47
	AtomSuperscriptY       = 48
	AtomSubscriptX         = 49
	AtomSubscriptY         = 50
	AtomUnderlinePosition  = 51
	AtomUnderlineThickness = 52
	AtomStrikeoutAscent    = 53
	AtomStrikeoutDescent   = 54
	AtomItalicAngle        = 55
	AtomXHeight            = 56
	AtomQuadWidth          = 57
	AtomWeight             = 58
	AtomPointSize          = 59
	AtomResolution         = 60
	AtomCopyright          = 61
	AtomNotice             = 62
	AtomFontName           = 63
	AtomFamilyName         = 64
	AtomFullName           = 65
	AtomCapHeight          = 66
	AtomWmClass            = 67
	AtomWmTransientFor     = 68
)

type Screen struct {
	ExtData       uintptr
	Display       Display
	Root          Window
	Width         int32
	Height        int32
	MWidth        int32
	MHeight       int32
	NDepths       int32
	Depths        *Depth
	RootDepth     int32
	RootVisual    *Visual
	DefaultGC     GC
	CMap          Colormap
	WhitePixel    uint64
	BlackPixel    uint64
	MaxMaps       int32
	MinMaps       int32
	BackingStore  int32
	SaveUnders    Bool
	RootInputMask uint64
}

type Window ID

type KeyCode byte

// Prefixes of XkbDescRec and XkbNamesRec through the fields read by XkbKeyNames.
type xkbDesc struct {
	display                              Display
	flags, device                        uint16
	minKeyCode, maxKeyCode               KeyCode
	controls, server, client, indicators uintptr
	names                                *xkbNames
}

type xkbNames struct {
	keycodes, geometry, symbols, types, compat Atom
	virtualMods                                [16]Atom
	indicators                                 [32]Atom
	groups                                     [4]Atom
	keys                                       *[4]byte
}

type VisualID ID

type Visual struct {
	ExtData    uintptr
	VisualId   VisualID
	Class      int32
	RedMask    uint64
	GreenMask  uint64
	BlueMask   uint64
	BitsPerRgb int32
	MapEntries int32
}

type VisualInfo struct {
	Visual       *Visual
	VisualId     VisualID
	Screen       int32
	Depth        int32
	Class        int32
	RedMask      uint64
	GreenMask    uint64
	BlueMask     uint64
	ColormapSize int32
	BitsPerRgb   int32
}

type Depth struct {
	Depth    int32
	NVisuals int32
	Visuals  *Visual
}

// WindowAttributes matches XWindowAttributes (native LP64 Xlib layout).
type WindowAttributes struct {
	X, Y, Width, Height, BorderWidth, Depth          int32
	Visual                                           *Visual
	Root                                             Window
	Class, BitGravity, WinGravity, BackingStore      int32
	BackingPlanes, BackingPixel                      uint64
	SaveUnder                                        Bool
	Colormap                                         Colormap
	MapInstalled                                     Bool
	MapState                                         int32
	AllEventMasks, YourEventMask, DoNotPropagateMask int64
	OverrideRedirect                                 Bool
	Screen                                           *Screen
}

const (
	IsUnmapped   = 0
	IsUnviewable = 1
	IsViewable   = 2
)

type SetWindowAttributes struct {
	BackgroundPixmap   Pixmap
	BackgroundPixel    uint64
	BorderPixmap       Pixmap
	BorderPixel        uint64
	BitGravity         int32
	WinGravity         int32
	BackingStore       int32
	BackingPlanes      uint64
	BackingPixel       uint64
	SaveUnder          Bool
	EventMask          uint64
	DoNotPropagateMask uint64
	OverrideRedirect   Bool
	Colormap           Colormap
	Cursor             Cursor
}

const (
	WindowClassCopyFromParent = 0
	WindowClassInputOutput    = 1
	WindowClassInputOnly      = 2
)

type PropertyChangeMode byte

const (
	PropModeReplace PropertyChangeMode = 0
	PropModePrepend PropertyChangeMode = 1
	PropModeAppend  PropertyChangeMode = 2
)

type GC ID

type Drawable ID

type GCValues struct {
	Function          int32
	PlaneMask         uint64
	Foreground        uint64
	Background        uint64
	LineWidth         int32
	lineStyle         int32
	CapStyle          int32
	JoinStyle         int32
	FillStyle         int32
	FillRule          int32
	ArcMode           int32
	Tile              Pixmap
	Stipple           Pixmap
	TsXOrigin         int32
	TsYOrigin         int32
	Font              Font
	SubWindowMode     int32
	GraphicsExposures Bool
	ClipXOrigin       int32
	ClipYOrigin       int32
	ClipMask          Pixmap
	DashOffset        int32
	dashes            uint8
}

type Font ID

type Pixmap ID

type Image struct {
	Width          int32
	Height         int32
	XOffset        int32
	Format         int32
	Data           cgo.Pointer
	ByteOrder      int32
	BitmapUnit     int32
	BitmapBitOrder int32
	BitmapPad      int32
	Depth          int32
	BytesPerLine   int32
	BitsPerPixel   int32
	RedMask        uint64
	GreenMask      uint64
	BlueMask       uint64
	Obdata         uintptr
	Funcs          struct {
		CreateImage  uintptr // Image* (Display, Visual*, uint depth, int format, int offset, char* data, uint width, uint height, int bitmapPad, int bytesPerLine)
		DestroyImage uintptr // int(Image*)
		GetPixel     uintptr // uint64(Image*, int x, int y)
		PutPixel     uintptr // int(Image*, int x, int y, uint64 pixel)
		SubImage     uintptr // Image* (Image*, int x, int y, uint width, uint height)
		AddPixel     uintptr // int(Image*, long)
	}
}

const (
	ImageFormatXYBitmap = 0
	ImageFormatXYPixmap = 1
	ImageFormatZPixmap  = 2
)

const (
	ImageOrderLSBFirst = 0
	ImageOrderMSBFirst = 1
)

type Colormap ID

type ColormapAlloc int

const (
	ColormapAllocNone ColormapAlloc = iota
	ColormapAllocAll
)

type Cursor ID

type Time int

type KeySym ID

type ModifierKeymap struct {
	MaxKeypermod int32
	Modifiermap  *KeyCode
}

func (m *ModifierKeymap) Keycodes() []KeyCode {
	if m == nil || m.Modifiermap == nil || m.MaxKeypermod <= 0 {
		return nil
	}
	return cgo.GoSliceN[KeyCode](cgo.Pointer(m.Modifiermap), int(m.MaxKeypermod)*8)
}

// WireToEvent is an Xlib wire-to-host event conversion callback.
type WireToEvent uintptr

type Event struct {
	Type    EventType
	padding [32]uintptr
}

func (e *Event) AnyEvent() *AnyEvent {
	return (*AnyEvent)(cgo.Pointer(e))
}

func (e *Event) MappingEvent() *MappingEvent {
	return (*MappingEvent)(cgo.Pointer(e))
}

func (e *Event) KeymapEvent() *KeymapEvent {
	return (*KeymapEvent)(cgo.Pointer(e))
}

// XKeymapEvent. Window is unused by Xlib; KeyVector is a server snapshot.
type KeymapEvent struct {
	Type      EventType
	Serial    uint64
	SendEvent Bool
	Display   Display
	Window    Window
	KeyVector [32]byte
}

type MappingEvent struct {
	Type         EventType
	Serial       uint64
	SendEvent    Bool
	Display      Display
	Window       Window
	Request      int32
	FirstKeycode int32
	Count        int32
}

func (e *Event) ExposeEvent() *ExposeEvent {
	return (*ExposeEvent)(cgo.Pointer(e))
}

func (e *Event) ConfigureEvent() *ConfigureEvent {
	return (*ConfigureEvent)(cgo.Pointer(e))
}

func (e *Event) MapEvent() *MapEvent     { return (*MapEvent)(cgo.Pointer(e)) }
func (e *Event) UnmapEvent() *UnmapEvent { return (*UnmapEvent)(cgo.Pointer(e)) }
func (e *Event) DestroyWindowEvent() *DestroyWindowEvent {
	return (*DestroyWindowEvent)(cgo.Pointer(e))
}

func (e *Event) PropertyEvent() *PropertyEvent {
	return (*PropertyEvent)(cgo.Pointer(e))
}

func (e *Event) ClientMessageEvent() *ClientMessageEvent {
	return (*ClientMessageEvent)(cgo.Pointer(e))
}

func (e *Event) KeyEvent() *KeyEvent {
	return (*KeyEvent)(cgo.Pointer(e))
}

func (e *Event) ButtonEvent() *ButtonEvent {
	return (*ButtonEvent)(cgo.Pointer(e))
}

func (e *Event) MotionEvent() *MotionEvent {
	return (*MotionEvent)(cgo.Pointer(e))
}

func (e *Event) CrossingEvent() *CrossingEvent {
	return (*CrossingEvent)(cgo.Pointer(e))
}

func (e *Event) FocusChangeEvent() *FocusChangeEvent {
	return (*FocusChangeEvent)(cgo.Pointer(e))
}

func (e *Event) SelectionClearEvent() *SelectionClearEvent {
	return (*SelectionClearEvent)(cgo.Pointer(e))
}

func (e *Event) SelectionRequestEvent() *SelectionRequestEvent {
	return (*SelectionRequestEvent)(cgo.Pointer(e))
}

func (e *Event) SelectionEvent() *SelectionEvent {
	return (*SelectionEvent)(cgo.Pointer(e))
}

type AnyEvent struct {
	Type      EventType
	Serial    uint64
	SendEvent Bool
	Display   Display
	Window    Window
}

type MapEvent struct {
	Type             EventType
	Serial           uint64
	SendEvent        Bool
	Display          Display
	Event            Window
	Window           Window
	OverrideRedirect Bool
}

type UnmapEvent struct {
	Type          EventType
	Serial        uint64
	SendEvent     Bool
	Display       Display
	Event         Window
	Window        Window
	FromConfigure Bool
}

// DestroyWindowEvent is XDestroyWindowEvent, including the event recipient.
type DestroyWindowEvent struct {
	Type      EventType
	Serial    uint64
	SendEvent Bool
	Display   Display
	Event     Window
	Window    Window
}

type ExposeEvent struct {
	Type      EventType
	Serial    uint64
	SendEvent Bool
	Display   Display
	Window    Window
	X         int32
	Y         int32
	Width     int32
	Height    int32
	Count     int32
}

type PropertyEvent struct {
	Type      EventType
	Serial    uint64
	SendEvent Bool
	Display   Display
	Window    Window
	Atom      Atom
	Time      Time
	State     int32
}

type SelectionClearEvent struct {
	Type      EventType
	Serial    uint64
	SendEvent Bool
	Display   Display
	Window    Window
	Selection Atom
	Time      Time
}

type SelectionRequestEvent struct {
	Type      EventType
	Serial    uint64
	SendEvent Bool
	Display   Display
	Owner     Window
	Requestor Window
	Selection Atom
	Target    Atom
	Property  Atom
	Time      Time
}

type SelectionEvent struct {
	Type      EventType
	Serial    uint64
	SendEvent Bool
	Display   Display
	Requestor Window
	Selection Atom
	Target    Atom
	Property  Atom
	Time      Time
}

type ConfigureEvent struct {
	Type             EventType
	Serial           uint64
	SendEvent        Bool
	Display          Display
	Event            Window
	Window           Window
	X                int32
	Y                int32
	Width            int32
	Height           int32
	BorderWidth      int32
	Above            Window
	OverrideRedirect Bool
}

type KeyEvent struct {
	Type       EventType
	Serial     uint64
	SendEvent  Bool
	Display    Display
	Window     Window
	Root       Window
	SubWindow  Window
	Time       Time
	X          int32
	Y          int32
	XRoot      int32
	YRoot      int32
	State      uint32
	KeyCode    uint32
	SameScreen Bool
}

type ButtonEvent struct {
	Type       EventType
	Serial     uint64
	SendEvent  Bool
	Display    Display
	Window     Window
	Root       Window
	SubWindow  Window
	Time       Time
	X          int32
	Y          int32
	XRoot      int32
	YRoot      int32
	State      uint32
	Button     uint32
	SameScreen Bool
}

type MotionEvent struct {
	Type       EventType
	Serial     uint64
	SendEvent  Bool
	Display    Display
	Window     Window
	Root       Window
	SubWindow  Window
	Time       Time
	X          int32
	Y          int32
	XRoot      int32
	YRoot      int32
	State      uint32
	IsHint     byte
	SameScreen Bool
}

type CrossingEvent struct {
	Type       EventType
	Serial     uint64
	SendEvent  Bool
	Display    Display
	Window     Window
	Root       Window
	SubWindow  Window
	Time       Time
	X          int32
	Y          int32
	XRoot      int32
	YRoot      int32
	Mode       int32
	Detail     int32
	SameScreen Bool
	Focus      Bool
	State      uint32
}

// FocusChangeEvent is XFocusChangeEvent, shared by FocusIn and FocusOut.
type FocusChangeEvent struct {
	Type      EventType
	Serial    uint64
	SendEvent Bool
	Display   Display
	Window    Window
	Mode      int32
	Detail    int32
}

const (
	NotifyNormal       = 0
	NotifyGrab         = 1
	NotifyUngrab       = 2
	NotifyWhileGrabbed = 3
)

type ClientMessageEvent struct {
	Type        EventType
	Serial      uint64
	SendEvent   Bool
	Display     Display
	Window      Window
	MessageType Atom
	Format      int32
	L           [5]int64
}

type EventType int32

const (
	KeyPress         EventType = 2
	KeyRelease       EventType = 3
	ButtonPress      EventType = 4
	ButtonRelease    EventType = 5
	MotionNotify     EventType = 6
	EnterNotify      EventType = 7
	LeaveNotify      EventType = 8
	FocusIn          EventType = 9
	FocusOut         EventType = 10
	KeymapNotify     EventType = 11
	Expose           EventType = 12
	GraphicsExpose   EventType = 13
	NoExpose         EventType = 14
	VisibilityNotify EventType = 15
	CreateNotify     EventType = 16
	DestroyNotify    EventType = 17
	UnmapNotify      EventType = 18
	MapNotify        EventType = 19
	MapRequest       EventType = 20
	ReparentNotify   EventType = 21
	ConfigureNotify  EventType = 22
	ConfigureRequest EventType = 23
	GravityNotify    EventType = 24
	ResizeRequest    EventType = 25
	CirculateNotify  EventType = 26
	CirculateRequest EventType = 27
	PropertyNotify   EventType = 28
	SelectionClear   EventType = 29
	SelectionRequest EventType = 30
	SelectionNotify  EventType = 31
	ColormapNotify   EventType = 32
	ClientMessage    EventType = 33
	MappingNotify    EventType = 34
	GenericEvent     EventType = 35
)

const (
	ShiftMask   = 1 << 0
	LockMask    = 1 << 1
	ControlMask = 1 << 2
	Mod1Mask    = 1 << 3
	Mod2Mask    = 1 << 4
	Mod3Mask    = 1 << 5
	Mod4Mask    = 1 << 6
	Mod5Mask    = 1 << 7
	Button1Mask = 1 << 8
	Button2Mask = 1 << 9
	Button3Mask = 1 << 10
)

const (
	XK_Scroll_Lock  KeySym = 0xff14
	XK_Pause        KeySym = 0xff13
	XK_Menu         KeySym = 0xff67
	XK_BackSpace    KeySym = 0xff08
	XK_Tab          KeySym = 0xff09
	XK_Return       KeySym = 0xff0d
	XK_Escape       KeySym = 0xff1b
	XK_Print        KeySym = 0xff61
	XK_Break        KeySym = 0xff6b
	XK_Delete       KeySym = 0xffff
	XK_Home         KeySym = 0xff50
	XK_Left         KeySym = 0xff51
	XK_Up           KeySym = 0xff52
	XK_Right        KeySym = 0xff53
	XK_Down         KeySym = 0xff54
	XK_Page_Up      KeySym = 0xff55
	XK_Page_Down    KeySym = 0xff56
	XK_End          KeySym = 0xff57
	XK_Insert       KeySym = 0xff63
	XK_Num_Lock     KeySym = 0xff7f
	XK_KP_Enter     KeySym = 0xff8d
	XK_KP_Home      KeySym = 0xff95
	XK_KP_Left      KeySym = 0xff96
	XK_KP_Up        KeySym = 0xff97
	XK_KP_Right     KeySym = 0xff98
	XK_KP_Down      KeySym = 0xff99
	XK_KP_Page_Up   KeySym = 0xff9a
	XK_KP_Page_Down KeySym = 0xff9b
	XK_KP_End       KeySym = 0xff9c
	XK_KP_Begin     KeySym = 0xff9d
	XK_KP_Insert    KeySym = 0xff9e
	XK_KP_Delete    KeySym = 0xff9f
	XK_KP_Multiply  KeySym = 0xffaa
	XK_KP_Add       KeySym = 0xffab
	XK_KP_Subtract  KeySym = 0xffad
	XK_KP_Decimal   KeySym = 0xffae
	XK_KP_Divide    KeySym = 0xffaf
	XK_KP_0         KeySym = 0xffb0
	XK_KP_1         KeySym = 0xffb1
	XK_KP_2         KeySym = 0xffb2
	XK_KP_3         KeySym = 0xffb3
	XK_KP_4         KeySym = 0xffb4
	XK_KP_5         KeySym = 0xffb5
	XK_KP_6         KeySym = 0xffb6
	XK_KP_7         KeySym = 0xffb7
	XK_KP_8         KeySym = 0xffb8
	XK_KP_9         KeySym = 0xffb9
	XK_F1           KeySym = 0xffbe
	XK_F24          KeySym = 0xffd5
	XK_Shift_L      KeySym = 0xffe1
	XK_Shift_R      KeySym = 0xffe2
	XK_Control_L    KeySym = 0xffe3
	XK_Control_R    KeySym = 0xffe4
	XK_Caps_Lock    KeySym = 0xffe5
	XK_Alt_L        KeySym = 0xffe9
	XK_Alt_R        KeySym = 0xffea
	XK_Super_L      KeySym = 0xffeb
	XK_Super_R      KeySym = 0xffec
)

const XK_ISO_Level3_Shift KeySym = 0xfe03

const (
	Button1 = 1
	Button2 = 2
	Button3 = 3
	Button4 = 4
	Button5 = 5
	Button6 = 6
	Button7 = 7
	Button8 = 8
	Button9 = 9
)

const (
	EventMaskNoEvent              = 0
	EventMaskKeyPress             = 1
	EventMaskKeyRelease           = 2
	EventMaskButtonPress          = 4
	EventMaskButtonRelease        = 8
	EventMaskEnterWindow          = 16
	EventMaskLeaveWindow          = 32
	EventMaskPointerMotion        = 64
	EventMaskPointerMotionHint    = 128
	EventMaskButton1Motion        = 256
	EventMaskButton2Motion        = 512
	EventMaskButton3Motion        = 1024
	EventMaskButton4Motion        = 2048
	EventMaskButton5Motion        = 4096
	EventMaskButtonMotion         = 8192
	EventMaskKeymapState          = 16384
	EventMaskExposure             = 32768
	EventMaskVisibilityChange     = 65536
	EventMaskStructureNotify      = 131072
	EventMaskResizeRedirect       = 262144
	EventMaskSubstructureNotify   = 524288
	EventMaskSubstructureRedirect = 1048576
	EventMaskFocusChange          = 2097152
	EventMaskPropertyChange       = 4194304
	EventMaskColorMapChange       = 8388608
	EventMaskOwnerGrabButton      = 16777216
)

const (
	CwBackPixmap       = 1
	CwBackPixel        = 2
	CwBorderPixmap     = 4
	CwBorderPixel      = 8
	CwBitGravity       = 16
	CwWinGravity       = 32
	CwBackingStore     = 64
	CwBackingPlanes    = 128
	CwBackingPixel     = 256
	CwOverrideRedirect = 512
	CwSaveUnder        = 1024
	CwEventMask        = 2048
	CwDontPropagate    = 4096
	CwColormap         = 8192
	CwCursor           = 16384
)

const NorthWestGravity = 1

const StaticGravity = 10

const (
	ConfigWindowX           = 1
	ConfigWindowY           = 2
	ConfigWindowWidth       = 4
	ConfigWindowHeight      = 8
	ConfigWindowBorderWidth = 16
	ConfigWindowSibling     = 32
	ConfigWindowStackMode   = 64
)

// XSizeHints flag bits (Xutil.h).
const (
	PPosition   = 1 << 2
	PMinSize    = 1 << 4
	PMaxSize    = 1 << 5
	PWinGravity = 1 << 9
)

// SizeHints mirrors the C XSizeHints layout on LP64: one long followed by
// seventeen ints. Go's natural field alignment reproduces the C offsets
// exactly (Flags spans bytes 0-7, the ints start at byte 8, total size 80),
// so there is deliberately no padding. Do not insert, remove, or reorder
// fields.
type SizeHints struct {
	Flags      int64
	X          int32
	Y          int32
	Width      int32
	Height     int32
	MinWidth   int32
	MinHeight  int32
	MaxWidth   int32
	MaxHeight  int32
	WidthInc   int32
	HeightInc  int32
	MinAspectX int32
	MinAspectY int32
	MaxAspectX int32
	MaxAspectY int32
	BaseWidth  int32
	BaseHeight int32
	WinGravity int32
}

// Layout guards: XSizeHints must be exactly 80 bytes on LP64. A drift would
// silently corrupt the WM_NORMAL_HINTS data exchanged with the window
// manager, so fail the build instead. (Negative array length is a compile
// error, which makes these two declarations an equality assertion.)
var (
	_ [80 - int(unsafe.Sizeof(SizeHints{}))]struct{}
	_ [int(unsafe.Sizeof(SizeHints{})) - 80]struct{}
)

// XIM (input method) and XIC (input context) are opaque libX11 pointers. One XIM
// is opened per display; one XIC is created per top-level window. See
// doc/DesignIME.md for how the platform/gui layers cooperate.
type (
	XIM ID
	XIC ID
)

// XPoint mirrors the X11 XPoint (short x, y). Used for XNSpotLocation.
type XPoint struct {
	X int16
	Y int16
}

// Lookup status values returned by Xutf8LookupString.
const (
	XBufferOverflow Status = -1
	XLookupNone     Status = 1
	XLookupChars    Status = 2
	XLookupKeySym   Status = 3
	XLookupBoth     Status = 4
)

// Input-context style masks from Xlib.h.
const (
	XIMPreeditCallbacks = 0x0002
	XIMPreeditNothing   = 0x0008
	XIMPreeditNone      = 0x0010
	XIMStatusNothing    = 0x0400
	XIMStatusNone       = 0x0800
)

type XIMStyles struct {
	CountStyles     uint16
	SupportedStyles *uintptr
}

type XIMCallback struct {
	ClientData uintptr
	Callback   uintptr
}

type XIMText struct {
	Length          uint16 // characters, not bytes
	Feedback        *uintptr
	EncodingIsWchar int32
	String          *byte // union: char* or wchar_t*
}

type XIMPreeditDrawCallbackStruct struct {
	Caret, ChgFirst, ChgLength int32 // character indexes/counts
	Text                       *XIMText
}

type XIMPreeditCaretCallbackStruct struct {
	Position, Direction, Style int32
}

const (
	XIMForwardChar = iota
	XIMBackwardChar
	XIMForwardWord
	XIMBackwardWord
	XIMCaretUp
	XIMCaretDown
	XIMNextLine
	XIMPreviousLine
	XIMLineStart
	XIMLineEnd
	XIMAbsolutePosition
	XIMDontChange
)

// XColor represents a color in X11. Used when creating pixmap cursors.
type XColor struct {
	Pixel uint64
	Red   uint16
	Green uint16
	Blue  uint16
	Flags uint8
	Pad   uint8
}

// Cursor font constants from <X11/cursorfont.h>. Used with CreateFontCursor.
const (
	XC_X_cursor            = 0   // X-shaped "not allowed" cursor
	XC_arrow               = 2   // standard arrow
	XC_left_ptr            = 68  // standard arrow (preferred name)
	XC_hand2               = 60  // pointing hand (link/clickable)
	XC_xterm               = 152 // text I-beam
	XC_crosshair           = 34  // crosshair (precision)
	XC_sb_h_double_arrow   = 108
	XC_sb_v_double_arrow   = 116
	XC_top_left_corner     = 134
	XC_top_right_corner    = 136
	XC_left_side           = 70
	XC_right_side          = 96
	XC_top_side            = 138
	XC_bottom_side         = 16
	XC_bottom_left_corner  = 12
	XC_bottom_right_corner = 14
)

// GenericEventCookie is XGenericEventCookie; Data is borrowed until FreeEventData.
type GenericEventCookie struct {
	Type              int32
	Serial            uintptr
	SendEvent         int32
	Display           Display
	Extension, Evtype int32
	Cookie            uint32
	Data              unsafe.Pointer
}

func (e *Event) GenericEventCookie() *GenericEventCookie {
	return (*GenericEventCookie)(cgo.Pointer(e))
}
