package platform

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/common"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/typography"
)

func init() {
	if runtime.GOOS == "android" || runtime.GOOS == "ios" {
		// Mobile main prepares startup and waits. Native callbacks and Post tasks
		// run on the system UI thread rather than this startup goroutine.
		return
	}
	// Keep main on the startup OS thread before application initialization.
	// Locking only in Run is too late for AppKit and previously created resources.
	// Retain the lock after Run returns so native cleanup stays on this thread.
	runtime.LockOSThread()
}

type (
	Event              = events.Event
	Image              = common.Image
	Settings           = common.Settings
	ColorScheme        = common.ColorScheme
	Surface            = common.Surface
	SurfaceState       = common.SurfaceState
	Window             = common.Window
	WindowSafeArea     = common.WindowSafeArea
	WindowManagement   = common.WindowManagement
	DesktopWindow      = common.DesktopWindow
	WindowOptions      = common.WindowOptions
	PopupOptions       = common.PopupOptions
	WindowChrome       = common.WindowChrome
	WindowState        = common.WindowState
	WindowHit          = common.WindowHit
	WindowEdge         = common.WindowEdge
	Popup              = common.Popup
	EventLoop          = common.EventLoop
	Clipboard          = common.Clipboard
	ClipboardData      = common.ClipboardData
	InputMethod        = common.InputMethod
	InputMethodClient  = common.InputMethodClient
	InputMethodChanges = common.InputMethodChanges
	InputMethodState   = common.InputMethodState
	InputMethodResult  = common.InputMethodResult
	InputMethodKind    = common.InputMethodKind
	Cursor             = common.Cursor
	DragDrop           = common.DragDrop
	CursorShape        = common.CursorShape
	EventHandler       = events.EventHandler
	FileFilter         = common.FileFilter
	FileFilterFormat   = common.FileFilterFormat
	DialogOptions      = common.DialogOptions
	FileDialog         = common.FileDialog
	FileAccess         = common.FileAccess
	WindowMenuBar      = common.WindowMenuBar
	WindowEditMenu     = common.WindowEditMenu
	EditCommand        = common.EditCommand
	EditMenu           = common.EditMenu
	MenuItem           = common.MenuItem
	MenuShortcut       = common.MenuShortcut

	WindowInputPanel     = common.WindowInputPanel
	InputPanelState      = common.InputPanelState
	InputPanelVisibility = common.InputPanelVisibility
)

type (
	WindowAppearance     = common.WindowAppearance
	WindowAppearanceMode = common.WindowAppearanceMode
)

const (
	ClipboardText = common.ClipboardText
	ClipboardHTML = common.ClipboardHTML

	EditCut       = common.EditCut
	EditCopy      = common.EditCopy
	EditPaste     = common.EditPaste
	EditSelectAll = common.EditSelectAll

	FileFilterUnknown   = common.FileFilterUnknown
	FileFilterGlob      = common.FileFilterGlob
	FileFilterWildcard  = common.FileFilterWildcard
	FileFilterExtension = common.FileFilterExtension

	WindowChromeUnknown    = common.WindowChromeUnknown
	WindowChromeNative     = common.WindowChromeNative
	WindowChromeIntegrated = common.WindowChromeIntegrated
	WindowChromeNone       = common.WindowChromeNone

	WindowAppearanceSystem = common.WindowAppearanceSystem
	WindowAppearanceLight  = common.WindowAppearanceLight
	WindowAppearanceDark   = common.WindowAppearanceDark

	WindowStateUnknown    = common.WindowStateUnknown
	WindowStateNormal     = common.WindowStateNormal
	WindowStateHidden     = common.WindowStateHidden
	WindowStateMinimized  = common.WindowStateMinimized
	WindowStateMaximized  = common.WindowStateMaximized
	WindowStateFullscreen = common.WindowStateFullscreen

	WindowHitDefault     = common.WindowHitDefault
	WindowHitClient      = common.WindowHitClient
	WindowHitSysMenu     = common.WindowHitSysMenu
	WindowHitCaption     = common.WindowHitCaption
	WindowHitMinimize    = common.WindowHitMinimize
	WindowHitMaximize    = common.WindowHitMaximize
	WindowHitClose       = common.WindowHitClose
	WindowHitTop         = common.WindowHitTop
	WindowHitBottom      = common.WindowHitBottom
	WindowHitLeft        = common.WindowHitLeft
	WindowHitRight       = common.WindowHitRight
	WindowHitTopLeft     = common.WindowHitTopLeft
	WindowHitTopRight    = common.WindowHitTopRight
	WindowHitBottomLeft  = common.WindowHitBottomLeft
	WindowHitBottomRight = common.WindowHitBottomRight

	WindowEdgeTop         = common.WindowEdgeTop
	WindowEdgeBottom      = common.WindowEdgeBottom
	WindowEdgeLeft        = common.WindowEdgeLeft
	WindowEdgeRight       = common.WindowEdgeRight
	WindowEdgeTopLeft     = common.WindowEdgeTopLeft
	WindowEdgeTopRight    = common.WindowEdgeTopRight
	WindowEdgeBottomLeft  = common.WindowEdgeBottomLeft
	WindowEdgeBottomRight = common.WindowEdgeBottomRight

	ColorSchemeLight = common.ColorSchemeLight
	ColorSchemeDark  = common.ColorSchemeDark

	InputPanelUnknown = common.InputPanelUnknown
	InputPanelHidden  = common.InputPanelHidden
	InputPanelVisible = common.InputPanelVisible

	InputMethodCommit            = common.InputMethodCommit
	InputMethodReplace           = common.InputMethodReplace
	InputMethodSelect            = common.InputMethodSelect
	InputMethodMark              = common.InputMethodMark
	InputMethodFinish            = common.InputMethodFinish
	InputMethodCancel            = common.InputMethodCancel
	InputMethodSubmit            = common.InputMethodSubmit
	InputMethodDeleteSurrounding = common.InputMethodDeleteSurrounding
	InputMethodDeleteBackward    = common.InputMethodDeleteBackward
	InputMethodTextChanged       = common.InputMethodTextChanged
	InputMethodSelectionChanged  = common.InputMethodSelectionChanged
	InputMethodConfigChanged     = common.InputMethodConfigChanged
	InputMethodSetComposingText  = common.InputMethodSetComposingText
	InputMethodPreedit           = common.InputMethodPreedit

	CursorDefault           = common.CursorDefault
	CursorText              = common.CursorText
	CursorPointing          = common.CursorPointing
	CursorCrosshair         = common.CursorCrosshair
	CursorForbidden         = common.CursorForbidden
	CursorNone              = common.CursorNone
	CursorResizeHorizontal  = common.CursorResizeHorizontal
	CursorResizeVertical    = common.CursorResizeVertical
	CursorResizeNWSE        = common.CursorResizeNWSE
	CursorResizeNESW        = common.CursorResizeNESW
	CursorResizeLeft        = common.CursorResizeLeft
	CursorResizeRight       = common.CursorResizeRight
	CursorResizeTop         = common.CursorResizeTop
	CursorResizeBottom      = common.CursorResizeBottom
	CursorResizeTopLeft     = common.CursorResizeTopLeft
	CursorResizeTopRight    = common.CursorResizeTopRight
	CursorResizeBottomLeft  = common.CursorResizeBottomLeft
	CursorResizeBottomRight = common.CursorResizeBottomRight
)

// WindowSource delivers system-provided windows from this Platform. Discover it
// on the Platform itself; it is not a separately owned service. NewEventLoop must
// have succeeded before registration. Register before Run or on the UI thread;
// delivery occurs on the native UI thread after Run starts, once a host exists.
// The returned handler receives subsequent observations. Geometry and a drawing
// target may arrive later. Target replacement does not deliver another Window.
// Replacing or clearing the factory affects future deliveries only; it neither
// replays nor destroys an existing window. Returning nil ignores its events.
// Window.Destroy releases the adapter, not the system application. It is valid
// inside the factory. A later native host can then be delivered as a new Window.
// A backend may reject mixing this delivery mode with NewWindow.
type WindowSource interface {
	SetWindowHandler(func(Window) EventHandler) error
}

// Platform owns low-level operating-system resources. It and every object
// created from it must be used on the UI thread, except for EventLoop.Post and
// EventLoop.Quit. Mobile startup may prepare the platform and event loop before
// Run; runtime resources are created and released inside native UI callbacks.
type Platform interface {
	Destroy()
	Name() string
	// OpenURL asks the registered handler to open an absolute URL, including
	// custom schemes. It does not infer a scheme or interpret filesystem paths.
	// Invalid input and native request failures are returned. Success only means
	// the native API accepted the request, not that the target finished opening.
	// The call may block during dispatch, but does not wait for the target to exit.
	OpenURL(rawURL string) error
	// OpenPath opens a file or directory with its default application. Relative
	// paths use the working directory; shell expressions and ~ are not expanded.
	// Like OpenURL, this reports the native request result, not final completion.
	OpenPath(path string) error
	NewImage(width, height uint) (Image, error)
	// NewWindow creates a top-level window with a requested client-area size in
	// DIP. Native decoration/frame offsets are handled by the backend in every
	// Chrome mode; GUI-drawn decoration is inside this client area.
	// The authoritative client size arrives via SizeEvent. Initial notifications
	// may arrive synchronously before NewWindow returns.
	// A Window is not necessarily independently manageable. Assert
	// WindowManagement on the result before issuing window-management requests.
	NewWindow(size geometry.Size, handler EventHandler, options WindowOptions) (Window, error)
	// NewPopup creates a borderless popup owned by owner. width/height is its
	// requested logical (DIP) size; native pixel quantization may adjust it, and
	// the authoritative logical and physical client size arrives via SizeEvent.
	// The owner need not implement WindowManagement. Native popup support is a
	// separate capability; unsupported hosts return ErrUnsupported.
	NewPopup(owner Window, size geometry.Size, handler EventHandler, options PopupOptions) (Popup, error)
	NewEventLoop() (EventLoop, error)
	NewTypography() (typography.Context, error)
	// NewPainter creates a painter for any paint target — a Window or a Popup.
	// It captures GOUI_PIXEL_SNAP; later environment changes affect only new painters.
	NewPainter(surface Surface) (graphics.Painter, error)
	NewSettings() (Settings, error)
	NewClipboard() (Clipboard, error)
	// NewInputMethod creates an unbound input method for window. Bind a
	// client for each editing focus and destroy the method before the window.
	// Unsupported platforms or windows return ErrUnsupported.
	NewInputMethod(window Window) (InputMethod, error)
	// NewCursor creates the mouse-cursor capability for a live Window or Popup.
	// Returns ErrUnsupported when the platform or surface does not support
	// cursor control. Destroy the capability before destroying its surface.
	NewCursor(surface Surface) (Cursor, error)
	// NewDragDrop creates the native drag/drop service for a live Window or
	// Popup surface. A backend without native DnD returns ErrUnsupported.
	NewDragDrop(surface Surface) (DragDrop, error)
	// NewFileDialog creates the native file dialog capability. Returns
	// ErrUnsupported when the platform does not support file dialogs.
	NewFileDialog() (FileDialog, error)
}

var ErrUnsupported = common.ErrUnsupported
var ErrUnavailable = common.ErrUnavailable

// ErrClipboardChanged means the clipboard contents changed during a read.
var ErrClipboardChanged = common.ErrClipboardChanged

// NewPlatform creates the named backend with an immutable application identity.
// appId may be empty; explicit IDs are checked here before backend creation.
// Initialize once per process. An ID does not install icon resources or turn a
// bare macOS executable into an application bundle.
// Call from main and run the event loop on that same goroutine. Importing this
// package locks desktop main to the startup OS thread. Mobile hosts invoke main
// on a startup goroutine which may prepare this platform and its event loop.
// Mobile EventLoop.Run waits there while Post executes on the native UI thread;
// create runtime GUI resources in those callbacks. Other methods do not marshal
// arbitrary callers onto the UI thread. Use EventLoop.Post for background work.
// On failure, the returned Platform interface is nil.
func NewPlatform(name, appId string) (Platform, error) {
	if err := checkAppId(appId); err != nil {
		return nil, err
	}
	return newPlatform(name, appId)
}

func DefaultName() string {
	switch runtime.GOOS {
	case "windows":
		return "win32"
	case "android":
		return "android"
	case "linux":
		return "x11"
	case "darwin":
		return "cocoa"
	case "ios":
		return "ios"
	}
	return ""
}

func checkAppId(appId string) error {
	if appId == "" {
		return nil
	}
	invalid := func() error { return fmt.Errorf("invalid application ID %q", appId) }
	if len(appId) > 128 || !strings.Contains(appId, ".") {
		return invalid()
	}
	for _, part := range strings.Split(appId, ".") {
		if part == "" || !asciiLetter(part[0]) {
			return invalid()
		}
		for i := 1; i < len(part); i++ {
			c := part[i]
			if !asciiLetter(c) && !(c >= '0' && c <= '9') && c != '-' {
				return invalid()
			}
		}
	}
	return nil
}

func asciiLetter(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
