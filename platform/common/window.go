package common

import (
	"fmt"
	"math"

	"github.com/golang-gui/goui/core/geometry"
)

// Window is a native presentation host. Geometry, focus, visibility and final
// destruction are reported through the event handler supplied by its factory.
// A drawing target may be replaced without destroying the host.
//
// Window does not imply authority to show, hide, position or close a system
// host. Use WindowManagement when the same object provides those facilities.
// All methods must be called on the thread that owns the platform.
type Window interface {
	// Surface provides NativeHandle and Draw: a Window is a paint target.
	Surface
	// Destroy releases the owned host and its resources without sending a close
	// request. The backend defines ownership of the native host; releasing an
	// adapter does not imply terminating an OS-managed application or process.
	Destroy()
}

// WindowSafeArea is an optional capability of the same native Window. It has
// the window's lifetime and uses its existing event handler for SafeAreaEvent.
// Support depends on the host, not on whether its current area needs insetting.
// All calls belong to the window's owning thread.
type WindowSafeArea interface {
	Window
	// SafeArea returns the latest observed recommended placement rectangle in
	// client-local DIP, including the application scale override. It lies within
	// the client bounds and does not restrict drawing or change the client size.
	// A full rectangle means no restricted edges; an empty rectangle is a valid
	// observation of no available space. Missing observations and destroyed hosts
	// return ErrUnavailable. Unsupported native facilities return ErrUnsupported;
	// other native failures are preserved. A query does not drive native layout.
	SafeArea() (geometry.Rectangle, error)
}

// WindowAppearanceMode is a request for the native appearance of one window.
type WindowAppearanceMode uint8

const (
	WindowAppearanceSystem WindowAppearanceMode = iota
	WindowAppearanceLight
	WindowAppearanceDark
)

// Validate rejects modes outside the native appearance request contract.
func (mode WindowAppearanceMode) Validate() error {
	switch mode {
	case WindowAppearanceSystem, WindowAppearanceLight, WindowAppearanceDark:
		return nil
	default:
		return fmt.Errorf("invalid window appearance mode %d", mode)
	}
}

// WindowAppearance is an optional capability of the same native Window.
// SetAppearance requests the appearance of its native elements, including
// its decorations. System restores system-derived appearance. The backend
// and OS determine the result: for example, Windows DWM can allow dark
// decorations while leaving the actual dark mode subject to system settings.
// The call may be used before Show and on a visible window. It is thread-affine
// and does not change the window's identity, content, or presentation state.
// ErrUnsupported means the facility is unavailable on this backend or OS.
// A destroyed window returns ErrUnavailable. Success means a native request
// was accepted, not an observation of what the system drew.
type WindowAppearance interface {
	Window
	SetAppearance(WindowAppearanceMode) error
}

// WindowManagement is the optional window-management capability of a Window.
// It is implemented by the same object, obtained with a type assertion, and
// has no separate lifetime or event stream. Support depends on the host, not
// on an operating-system classification. Individual native requests may return
// ErrUnsupported. All calls are thread-affine.
type WindowManagement interface {
	Window

	Parent() Window
	SetParent(parent Window) error
	Title() string
	SetTitle(title string) error
	// Show makes the window visible. On desktops it requests foreground
	// activation and restores a minimized window using native behavior.
	// Maximized and fullscreen modes are preserved. Success means submitted,
	// not that the system granted focus. Only native events report the result.
	// A destroyed window returns ErrUnavailable. Popup has a separate,
	// non-activating Show contract.
	Show() error
	// Hide unmaps the native window without destroying it, so it can be shown
	// again later. Hiding only a child content view is not window management.
	Hide() error
	// RequestClose sends a close request notification. It does not destroy the
	// window; the event handler decides whether to call Destroy.
	RequestClose() error
	// WorkAreaAt returns the area available to this window on the display
	// containing point, or the nearest display if point is outside all displays.
	// Ordinary windows use the desktop work area. Actual fullscreen presentation
	// uses the fullscreen area on displays occupied by this window, retaining
	// native content/safe-area constraints. Requested states are not observations.
	// Both the point and result are relative to the client origin, in DIP (including
	// the application scale override). Negative result coordinates are valid.
	// This is an immediate, thread-affine query, not a placement policy.
	// Unsupported facilities return ErrUnsupported; destroyed windows or missing
	// observations return ErrUnavailable. Non-finite points are invalid.
	WorkAreaAt(point geometry.Point) (geometry.Rectangle, error)

	// Position observes the client-area top-left using the same reference and
	// DIP convention as SetPosition. nil uses this window's current WorkAreaAt
	// (Point{}) origin. Self-reference returns (0, 0). This queries native
	// geometry, never the last request or restored placement. It does not wait
	// for pending moves or dispatch events.
	// May be used before Show once native client geometry exists. Missing
	// geometry returns ErrUnavailable; unsupported facilities/references return
	// ErrUnsupported.
	Position(relativeTo Window) (geometry.Point, error)

	// SetPosition requests the client-area top-left position. With relativeTo,
	// position is relative to that window's client origin, in its DIP. With nil,
	// it is relative to this window's WorkAreaAt(Point{}) origin, in this window's
	// DIP. Origins are sampled once; this does not establish a parent or tracking
	// relationship. Referencing this window itself is valid.
	// Negative/outside-area positions are allowed; no clamping or resizing is
	// performed. Native window-manager policy may adjust or ignore requests.
	// Native decoration/frame offsets are handled by the backend, irrespective
	// of Chrome. GUI-drawn decoration is inside the client area.
	// May be used before Show if the native origin/work area is observable.
	// Non-finite/unrepresentable positions are invalid. Unsupported facilities
	// return ErrUnsupported; destroyed windows/missing observations return
	// ErrUnavailable. Success means submitted, not an observed final position.
	SetPosition(relativeTo Window, position geometry.Point) error

	// SetMinSize sets the window-manager minimum size hint in logical (DIP)
	// units. A value of (0, 0) clears the hint (no minimum). The hint is
	// advisory: the window manager may ignore it. Like the creation size, it
	// describes the client area, irrespective of Chrome. Native frame offsets
	// are handled by the backend; GUI-drawn decoration is inside the client area.
	SetMinSize(width, height float32)

	// Chrome reports observable native decoration, or WindowChromeUnknown when
	// it cannot be established. It does not echo the creation preference.
	Chrome() WindowChrome
	// ControlsRect reports the union of visible native caption buttons in
	// window-client DIP, not screen or outer-frame coordinates. It may lie
	// outside the client area with Native chrome. Empty means an observed absence
	// of visible buttons; ErrUnsupported means no such facility, ErrUnavailable
	// means it cannot be observed now. It never positions or owns GUI controls.
	// Query during layout and after existing size/state events; there is no
	// dedicated controls-geometry notification.
	ControlsRect() (geometry.Rectangle, error)
	// SetControlsPosition places the native caption-button group in top-left
	// window-client DIP. position is the group's bounding-box origin, not a
	// button center; native button sizes, spacing and actions remain unchanged.
	// The value is copied. nil restores the native layout saved before the first
	// custom position; a non-nil zero point explicitly requests (0, 0).
	//
	// Currently only macOS Integrated supports this request. Other backends and
	// chrome modes return ErrUnsupported, including for nil. A destroyed window
	// or temporarily unavailable native layout returns ErrUnavailable. Positions
	// must be finite and non-negative; a position that cannot fit in the native
	// client layout returns ErrUnavailable without replacing the preference.
	// ControlsRect remains the actual observation,
	// not a copy of this preference, and has no dedicated change notification.
	//
	// May be set before Show once the native controls exist. Accepted positions
	// are reapplied after native size/scale changes. During native fullscreen and
	// its transitions, custom placement is suspended: non-nil requests return
	// ErrUnavailable, while nil can clear the preference. Native layout owns the
	// fullscreen controls; the saved preference resumes on return to normal.
	SetControlsPosition(position *geometry.Point) error

	// State reports one observed presentation state, not a combination of native
	// flags or the last requested state. Unavailable observations are Unknown.
	State() WindowState
	// RequestState requests a presentation change. Normal means an ordinary
	// window, not restoration of a previous mode. Success means submitted, not
	// completed; the native window manager can reject or delay the request.
	RequestState(state WindowState) error

	// SetHitTest replaces a real synchronous native-region query (currently
	// Windows only). Unsupported backends return ErrUnsupported, including for
	// nil; they do not retain or simulate the callback using pointer events.
	// On supported backends nil restores defaults. p is in client DIP, possibly outside
	// the client bounds. Default defers to native handling; Client explicitly
	// keeps a customizable region in the client input path.
	//
	// The callback runs on the window thread and may be called frequently or
	// reentrantly by native code. It must only read completed layout/state: no
	// layout, drawing, event dispatch, window mutation or destruction. The window
	// releases it on Destroy. Native controls remain native-owned. Supported
	// custom frame roles differ by backend; this is not an operation-permission
	// API and does not block system-menu, keyboard or window-manager commands.
	SetHitTest(f func(p geometry.Point) WindowHit) error

	// BeginMove asks the window manager to start an interactive move. Call it
	// synchronously while handling this window's original native left PointerDown
	// or a native PointerMove while that press remains held (for drag thresholds),
	// not from a posted task or a synthesized GUI event. The backend
	// uses the original native input; no coordinate or timestamp is supplied.
	// Only one successful move/resize request is allowed per press. The caller
	// must consume that press without starting a click or pointer capture: native
	// interaction may take over input and consume the matching PointerUp.
	//
	// Nil means submitted, not accepted or completed. ErrUnsupported means no
	// implementation (including Windows, which uses SetHitTest); ErrUnavailable
	// means no usable current press or a destroyed window. Other native errors
	// are preserved. Use this path only after SetHitTest returns ErrUnsupported.
	BeginMove() error
	// BeginResize requires the original native left PointerDown (not motion), but
	// otherwise has the same input and lifetime contract as BeginMove. It
	// requests resizing from one edge or corner. X11 asks the window manager;
	// macOS tracks native drag input and adjusts the frame in the backend.
	// Neither path changes the cursor or promises native edge double-click actions.
	// Windows uses SetHitTest instead. Native/Integrated decoration is recommended;
	// None callers must supply their own interaction regions and cursor feedback.
	BeginResize(edge WindowEdge) error
}

// DesktopWindow is retained for source migration.
// Deprecated: use WindowManagement; support is a property of the host, not its OS.
type DesktopWindow = WindowManagement

// WindowEdge identifies one resize edge or corner, not a native hit-test role.
// Values cannot be combined as flags.
type WindowEdge uint8

const (
	WindowEdgeTop WindowEdge = iota
	WindowEdgeBottom
	WindowEdgeLeft
	WindowEdgeRight
	WindowEdgeTopLeft
	WindowEdgeTopRight
	WindowEdgeBottomLeft
	WindowEdgeBottomRight
)

// WindowState is the current presentation, not native restoration bookkeeping.
// Hidden is a withdrawn/hidden window, not an occluded window or an inactive
// workspace. Minimized remains distinct even when no window pixels are visible.
type WindowState int

// WindowStateUnknown is an observation only, never a request target.
const WindowStateUnknown WindowState = -1

const (
	WindowStateNormal WindowState = iota
	WindowStateHidden
	WindowStateMinimized
	// Maximized is the platform's enlarged state (AppKit zoom on macOS),
	// not a guarantee that the window fills the entire screen work area.
	WindowStateMaximized
	WindowStateFullscreen
)

// WindowChrome is a native decoration mode, not a GUI title-bar or button policy.
// In WindowOptions it is a preference; WindowManagement.Chrome reports observations.
type WindowChrome uint8

const (
	// WindowChromeNative leaves decoration and caption controls to the system.
	WindowChromeNative WindowChrome = iota
	// WindowChromeIntegrated extends the drawable client into the titlebar
	// while retaining native window edges and compositor treatment. Windows
	// leaves caption content/buttons to the caller; macOS retains its native
	// buttons, whose occupied area is reported by ControlsRect. This does not
	// create GUI controls, guarantee a corner radius or enable transparency.
	WindowChromeIntegrated
	// WindowChromeNone requests no decoration. Transparent corners, compositor
	// shadows and custom move/resize behavior are separate capabilities.
	WindowChromeNone
)

// WindowChromeUnknown is an observation only, not a creation option.
const WindowChromeUnknown WindowChrome = 255

// Validate rejects invalid creation values without allocating native resources.
func (o WindowOptions) Validate() error {
	if o.Chrome > WindowChromeNone {
		return fmt.Errorf("invalid window chrome: %d", o.Chrome)
	}
	return nil
}

// ValidateWindowSize rejects invalid initial DIP sizes before native allocation.
func ValidateWindowSize(size geometry.Size) error {
	for _, value := range []float32{size.Width, size.Height} {
		if value <= 0 || math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			return fmt.Errorf("invalid initial window size: %v", size)
		}
	}
	return nil
}

// WindowOptions must be supplied before the native window is created.
//
// Chrome, Transparent and SkipTaskbar cannot be changed on an existing window.
type WindowOptions struct {
	// Transparent requests per-pixel client-area alpha. Native decorations and
	// input regions are independent. Creation fails if alpha is unavailable.
	Transparent bool
	Chrome      WindowChrome
	// SkipTaskbar requests omission of this window's taskbar entry. It is
	// independent of Chrome, activation, ownership and positioning. On Windows
	// tool-window treatment also excludes Alt+Tab and changes Native captions;
	// on X11 the window manager decides whether to honor the hint. macOS has an
	// application-level Dock icon: this preference does not hide that icon or
	// prevent native minimized-window tiles. It is not an observed state.
	SkipTaskbar bool
}

// WindowHit identifies a native frame role, not a Widget action or pointer state.
// Its values are independent of native platform constants. Backends without a
// native hit-test facility reject SetHitTest; they never interpret client input
// or implement GUI behavior on behalf of the callback.
type WindowHit uint8

const (
	WindowHitDefault WindowHit = iota
	WindowHitClient
	WindowHitSysMenu
	WindowHitCaption
	WindowHitMinimize
	WindowHitMaximize
	WindowHitClose
	WindowHitTop
	WindowHitBottom
	WindowHitLeft
	WindowHitRight
	WindowHitTopLeft
	WindowHitTopRight
	WindowHitBottomLeft
	WindowHitBottomRight
)
