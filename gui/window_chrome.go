package gui

import (
	"errors"
	"fmt"
	"log"
	"math"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/events"
)

// WindowChromeMode is GUI creation policy, not a native decoration observation.
type WindowChromeMode uint8

const (
	WindowChromeNative WindowChromeMode = iota
	WindowChromeIntegrated
	// WindowChromeNone is for special-purpose windows. Prefer Native or
	// Integrated; callers define drag/resize regions and their cursor feedback.
	WindowChromeNone
)

// WindowOptions contains initial preferences, not enforced window geometry.
// Zero size components use the GUI default. On X11, Integrated uses GUI-drawn
// decorations over a transparent None surface. If that capability is absent,
// it falls back to Native. No Widget root is inserted.
// Size requests client-area DIP; layout always uses the actual client size,
// not the requested extent.
type WindowOptions struct {
	// PopoverPresentation selects the default for independent Auto popovers.
	// Auto and Native prefer a native popup, with an Overlay fallback when
	// native resource creation is unsupported or unavailable. This is creation-only.
	PopoverPresentation PopoverPresentation
	Size                geometry.Size
	Chrome              WindowChromeMode
	// Center requests initial client-area centering in this window's work area,
	// using the normalized initial Size. It is applied while creating the hidden
	// window, not on Show. A later SetPosition overrides it; native window-manager
	// constraints may adjust the result. Unsupported or unavailable positioning
	// preserves the default placement; other failures are returned by NewWindow.
	// False preserves the platform's default placement without querying it.
	Center bool
	// Transparent requires a native alpha surface; failure is returned, never
	// downgraded to opaque. The window style independently controls its background.
	Transparent bool
	// SkipTaskbar requests no separate taskbar entry, independently of Chrome
	// and positioning. Windows also excludes Alt+Tab; X11 may ignore the hint.
	// macOS keeps the application Dock icon and native minimization behavior.
	// The window remains an ordinary, activatable window. Its participation in
	// automatic application exit is configured separately by NoKeepRunning.
	// This is creation-only.
	SkipTaskbar bool
	// NoKeepRunning excludes this window from keeping the application running.
	// With QuitOnLastWindowClosed enabled, destroying the last participating
	// window requests application exit even if excluded windows remain.
	// Destroying an excluded window does not request automatic exit. Hidden and
	// minimized participating windows still keep the application running.
	// The application still owns and destroys this window during shutdown.
	// False preserves ordinary window behavior. This is creation-only.
	NoKeepRunning bool
}

var defaultWindowOptions = WindowOptions{
	Size:   geometry.Size{Width: 800, Height: 600},
	Chrome: WindowChromeNative,
}

func (o WindowOptions) Validate() error {
	if err := validatePopoverPresentation(o.PopoverPresentation); err != nil {
		return err
	}
	for _, v := range []float32{o.Size.Width, o.Size.Height} {
		if v < 0 || math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return fmt.Errorf("invalid initial window size: %v", o.Size)
		}
	}
	if o.Chrome > WindowChromeNone {
		return fmt.Errorf("invalid window chrome mode: %d", o.Chrome)
	}
	return nil
}

func (o WindowOptions) normalized() WindowOptions {
	if o.PopoverPresentation == PopoverPresentationAuto {
		o.PopoverPresentation = PopoverPresentationNative
	}
	defaults := defaultWindowOptions
	if o.Size.Width == 0 {
		o.Size.Width = defaults.Size.Width
	}
	if o.Size.Height == 0 {
		o.Size.Height = defaults.Size.Height
	}
	return o
}

// ChromeRegion is a GUI role, independent of native hit-test constants.
type ChromeRegion uint8

const (
	// Default leaves existing window behavior (including native edges) intact.
	ChromeRegionDefault ChromeRegion = iota
	// Client explicitly keeps this region in ordinary GUI input.
	ChromeRegionClient
	ChromeRegionCaption
	ChromeRegionMinimize
	ChromeRegionMaximize
	ChromeRegionClose
	// Resize roles start an interactive resize. None callers own cursor feedback.
	ChromeRegionTop
	ChromeRegionBottom
	ChromeRegionLeft
	ChromeRegionRight
	ChromeRegionTopLeft
	ChromeRegionTopRight
	ChromeRegionBottomLeft
	ChromeRegionBottomRight
)

type ChromeControlsMode uint8

const (
	ChromeControlsNone ChromeControlsMode = iota
	ChromeControlsCustom
	ChromeControlsNative
)

// ChromeInfo is a value snapshot. Mode is the selected GUI policy. Enabled
// means region collaboration (Integrated or desktop None), not titlebar visibility.
// ControlsBounds is the occupied button union in client DIP for either
// presentation. A temporary native query failure preserves the last reported
// bounds without an extra notification. Disabled integration has no bounds.
type ChromeInfo struct {
	Mode           WindowChromeMode
	Enabled        bool
	Controls       ChromeControlsMode
	ControlsBounds geometry.Rectangle
}

// ChromeControls asks for the height of the available top row in DIP.
// Windows custom buttons fill this height; native and Linux circular controls
// keep their intrinsic size and are centered vertically.
// Zero means no row: native positioning resets, custom controls use their own
// height. Negative/non-finite answers are ignored.
type ChromeControls struct {
	Height float32
}

// WindowChrome is a window-owned signal service, not a Widget. Window owns
// its controls; Chrome coordinates them and HeaderBars through signals.
// All methods and callbacks run on the GUI thread.
type WindowChrome interface {
	// ConnectInfo connects, then synchronously supplies current info once.
	// Later emissions occur only on changes. After destruction it is inert.
	ConnectInfo(func(info ChromeInfo)) signal.Handle
	// ConnectQueryRegion participates in a synchronous client-DIP query.
	// Result starts at Default; callbacks run in connection order and later
	// callbacks may overwrite earlier answers. A non-hit leaves it untouched.
	// Read completed layout only: do not mutate, dispatch, destroy, or retain
	// the result pointer. No early-out or hidden subscriber priority exists.
	ConnectQueryRegion(func(point geometry.Point, region *ChromeRegion)) signal.Handle
	// ConnectQueryControls runs once after content layout to query the height
	// of the top row. HeaderBars answer from their completed allocations.
	// The same synchronous, ordered, borrowed-result rules apply.
	ConnectQueryControls(func(*ChromeControls)) signal.Handle
}

type chromeSignals struct {
	changed signal.Signal1[ChromeInfo]
	region  signal.Signal2[geometry.Point, *ChromeRegion]
	layout  signal.Signal1[*ChromeControls]
}

type windowChrome struct {
	window           *window
	native           platform.WindowManagement
	info             ChromeInfo
	signals          *chromeSignals
	closed           bool
	nativeHit        bool
	querying         bool
	syncing          bool
	placementDirty   bool
	controlsHeight   float32         // last valid query answer, not a window property
	lastPosition     *geometry.Point // last native request, including failures
	nativeAvailable  bool
	positioned       bool
	geometryReady    bool
	geometryRoot     Widget
	geometryRevision uint64
}

func (w *window) Chrome() WindowChrome {
	if w.chrome == nil {
		w.chrome = &windowChrome{window: w, signals: &chromeSignals{}, closed: w.destroyed}
	}
	return w.chrome
}

func (c *windowChrome) live() bool {
	return !c.closed && c.window != nil && !c.window.destroyed
}

func (c *windowChrome) ConnectInfo(fn func(ChromeInfo)) signal.Handle {
	if !c.live() || fn == nil {
		return signal.Handles(nil)
	}
	h := c.signals.changed.Connect(func(info ChromeInfo) {
		if c.live() {
			fn(info)
		}
	})
	fn(c.info)
	return h
}

func (c *windowChrome) ConnectQueryRegion(fn func(geometry.Point, *ChromeRegion)) signal.Handle {
	if !c.live() || fn == nil {
		return signal.Handles(nil)
	}
	return c.signals.region.Connect(func(p geometry.Point, result *ChromeRegion) {
		if c.live() {
			fn(p, result)
		}
	})
}

func (c *windowChrome) ConnectQueryControls(fn func(*ChromeControls)) signal.Handle {
	if !c.live() || fn == nil {
		return signal.Handles(nil)
	}
	return c.signals.layout.Connect(func(result *ChromeControls) {
		if c.live() {
			fn(result)
		}
	})
}

func (c *windowChrome) initialize(mode WindowChromeMode) error {
	c.info.Mode = mode
	if mode == WindowChromeNative {
		return nil
	}
	native, err := c.window.windowManagement()
	if err != nil {
		if mode == WindowChromeNone {
			return nil
		}
		return err
	}
	nativeChrome := native.Chrome()
	// X11 decoration hints are a request to the WM, not an observable promise;
	// its Chrome() correctly returns Unknown. Do not turn GUI policy into a
	// fabricated native observation.
	if mode == WindowChromeIntegrated && nativeChrome != platform.WindowChromeIntegrated &&
		!(c.window.clientChrome && (nativeChrome == platform.WindowChromeNone || nativeChrome == platform.WindowChromeUnknown)) {
		return fmt.Errorf("native window did not establish Integrated chrome")
	}
	c.native = native
	c.info.Enabled = true
	if c.window.clientChrome {
		// First subscriber supplies the frame default; later user subscribers
		// may override it, including returning Client to lock resizing.
		c.ConnectQueryRegion(c.queryFrameRegion)
	}
	if mode == WindowChromeIntegrated {
		c.info.Controls = ChromeControlsCustom
		// Probe an actual capability, not GOOS. This new window has no custom
		// position to reset; native geometry may still be unavailable before Show.
		err = native.SetControlsPosition(nil)
		if err == nil || errors.Is(err, platform.ErrUnavailable) {
			c.info.Controls = ChromeControlsNative
		} else if !errors.Is(err, platform.ErrUnsupported) {
			return fmt.Errorf("native controls capability: %w", err)
		}
	}
	err = native.SetHitTest(c.nativeRegion)
	if err == nil {
		c.nativeHit = true
	} else if !errors.Is(err, platform.ErrUnsupported) {
		return fmt.Errorf("native chrome input: %w", err)
	}
	c.window.dispatcher.hostController = &chromeInteractionController{chrome: c}
	c.refresh()
	return nil
}

func (c *windowChrome) refresh() {
	if !c.live() || !c.info.Enabled {
		return
	}
	if c.info.Controls != ChromeControlsNative {
		return
	}
	next := c.info
	r, err := c.native.ControlsRect()
	available := err == nil
	if available && !c.nativeAvailable {
		c.placementDirty = true
	}
	c.nativeAvailable = available
	if err == nil {
		next.ControlsBounds = r
	}
	c.publish(next.ControlsBounds)
}

func (c *windowChrome) publish(bounds geometry.Rectangle) {
	if bounds != c.info.ControlsBounds {
		c.invalidateGeometry()
		c.info.ControlsBounds = bounds
		c.signals.changed.Emit(c.info)
	}
}

func (c *windowChrome) nativeChanged() {
	if !c.live() {
		return
	}
	c.invalidateGeometry()
	c.placementDirty = true
	c.refresh()
	if c.live() && c.window.clientChrome {
		c.window.RequestLayout()
	}
}

// Activation may precede the press that starts a native move. Preserve the
// completed hit geometry unless refreshing native controls actually changes it.
func (c *windowChrome) focusChanged() {
	if !c.live() {
		return
	}
	before := c.info.ControlsBounds
	c.placementDirty = true
	c.refresh()
	if !c.live() {
		return
	}
	if c.info.ControlsBounds != before {
		c.window.RequestLayout()
	} else {
		_ = c.window.RequestPaint()
	}
}

// A queued relayout does not revoke completed allocations. Only changes to
// the host, content root or controls invalidate this chrome geometry lease.
func (c *windowChrome) invalidateGeometry() {
	c.geometryReady = false
	c.geometryRoot = nil
	c.geometryRevision++
	if c.live() && c.window.dispatcher.hostController != nil {
		c.window.dispatcher.hostController.Reset()
	}
}

func (c *windowChrome) geometryUsable() bool {
	return c.live() && c.geometryReady && !c.syncing && !c.window.layingOut && c.geometryRoot == c.window.Widget()
}

func (c *windowChrome) completeLayout(root Widget, revision uint64) {
	if c.live() && !c.syncing && !c.window.layingOut && revision == c.geometryRevision && root == c.window.Widget() {
		c.geometryRoot = root
		c.geometryReady = true
	}
}

func (c *windowChrome) queryRegion(p geometry.Point) ChromeRegion {
	if !c.live() || !c.info.Enabled || c.querying {
		return ChromeRegionDefault
	}
	w := c.window
	if modalRootBlocked(w) || w.modalTarget != nil || w.dispatcher.captureTarget != nil || w.overlayAt(p) != nil {
		return ChromeRegionClient
	}
	c.querying = true
	defer func() { c.querying = false }()
	revision := c.geometryRevision
	result := ChromeRegionDefault
	c.signals.region.Emit(p, &result)
	if modalScopeOf(w) != nil && (result == ChromeRegionCaption || result == ChromeRegionClient) {
		target := w.dispatcher.pick(w.Widget(), p)
		if !modalInputAllowed(w, target) {
			result = ChromeRegionClient
		}
	}
	if !c.live() || revision != c.geometryRevision || result > ChromeRegionBottomRight {
		return ChromeRegionDefault
	}
	return result
}

func (c *windowChrome) nativeRegion(p geometry.Point) platform.WindowHit {
	if !c.geometryUsable() {
		return platform.WindowHitDefault
	}
	switch c.queryRegion(p) {
	case ChromeRegionClient:
		return platform.WindowHitClient
	case ChromeRegionCaption:
		return platform.WindowHitCaption
	case ChromeRegionMinimize:
		return platform.WindowHitMinimize
	case ChromeRegionMaximize:
		return platform.WindowHitMaximize
	case ChromeRegionClose:
		return platform.WindowHitClose
	case ChromeRegionTop:
		return platform.WindowHitTop
	case ChromeRegionBottom:
		return platform.WindowHitBottom
	case ChromeRegionLeft:
		return platform.WindowHitLeft
	case ChromeRegionRight:
		return platform.WindowHitRight
	case ChromeRegionTopLeft:
		return platform.WindowHitTopLeft
	case ChromeRegionTopRight:
		return platform.WindowHitTopRight
	case ChromeRegionBottomLeft:
		return platform.WindowHitBottomLeft
	case ChromeRegionBottomRight:
		return platform.WindowHitBottomRight
	default:
		return platform.WindowHitDefault
	}
}

// beforeLayout seeds the horizontal reservation before HeaderBars are
// arranged. The height query itself must wait for their actual allocations.
func (c *windowChrome) beforeLayout() {
	if !c.live() || !c.info.Enabled || c.syncing {
		return
	}
	if c.geometryRoot != c.window.Widget() {
		c.invalidateGeometry()
	}
	c.geometryReady = false
	c.syncing = true
	defer func() { c.syncing = false }()
	c.refresh()
	if c.live() && c.info.Controls == ChromeControlsCustom {
		c.placeCustom()
	}
}

// afterLayout returns whether the newly resolved region changed. Window may
// then perform one bounded reservation pass, never a recursive height query.
func (c *windowChrome) afterLayout() bool {
	if !c.live() || !c.info.Enabled || c.syncing {
		return false
	}
	c.syncing = true
	defer func() { c.syncing = false }()
	before := c.info.ControlsBounds
	var result ChromeControls
	c.signals.layout.Emit(&result)
	if !c.live() || result.Height < 0 || math.IsNaN(float64(result.Height)) || math.IsInf(float64(result.Height), 0) {
		return false
	}
	c.controlsHeight = result.Height
	if c.info.Controls == ChromeControlsCustom {
		c.placeCustom()
	} else if c.nativeAvailable {
		var position *geometry.Point
		size := c.info.ControlsBounds.Size
		if result.Height > 0 && size.Width > 0 && size.Height > 0 {
			// Header height controls vertical centering only. Preserve the
			// observed native horizontal anchor, including before first Show,
			// so the initial content reservation remains valid after layout.
			position = &geometry.Point{X: c.info.ControlsBounds.X, Y: max(0, (result.Height-size.Height)/2)}
		}
		same := position == nil && c.lastPosition == nil ||
			position != nil && c.lastPosition != nil && *position == *c.lastPosition
		if c.placementDirty || !same {
			c.placementDirty = false
			c.lastPosition = position
			if position != nil || c.positioned {
				err := c.native.SetControlsPosition(position)
				if err == nil {
					c.positioned = position != nil
				} else if !errors.Is(err, platform.ErrUnavailable) && !errors.Is(err, platform.ErrUnsupported) {
					log.Printf("goui: native controls placement: %v", err)
				}
				if !c.live() {
					return false
				}
				c.refresh()
			}
		}
	}
	return c.live() && c.info.ControlsBounds != before
}

func (c *windowChrome) placeCustom() {
	bounds := geometry.Rectangle{}
	if c.window.State() != WindowStateFullscreen {
		width := captionButtonWidth * 3
		height := c.controlsHeight
		if height <= 0 {
			height = captionButtonHeight
		}
		if c.window.clientChrome {
			width = circularControlSize*3 + circularControlGap*2
			if c.controlsHeight <= 0 {
				height = 40
			}
			top := c.window.contentBounds().Y
			bounds = geometry.Rect(max(0, c.window.width-width-circularControlInset), top+max(0, (height-circularControlSize)/2), width, circularControlSize).
				Intersect(geometry.Rect(0, 0, c.window.width, c.window.height))
		} else {
			bounds = geometry.Rect(max(0, c.window.width-width), 0, width, height).
				Intersect(geometry.Rect(0, 0, c.window.width, c.window.height))
		}
	}
	c.publish(bounds)
}

func (c *windowChrome) destroy() {
	if c.closed {
		return
	}
	c.closed = true
	c.geometryReady = false
	c.geometryRoot = nil
	if c.nativeHit {
		_ = c.native.SetHitTest(nil)
	}
	c.window.dispatcher.hostController = nil
	c.native = nil
	c.signals = nil // in-flight emissions retain their own snapshots; guards skip them
	c.window = nil
}

// This is a host EventController, not a native-event interception shortcut.
type chromeInteractionController struct {
	EventControllerBase
	chrome      *windowChrome
	gesture     *GestureParticipation
	region      ChromeRegion
	secondClick bool
	now         func() time.Time
	clickAt     time.Time
	clickPos    geometry.Point
	lastClick   time.Time
	lastPos     geometry.Point
}

func captionNear(a, b geometry.Point) bool {
	return !gestureMoved(a, b, gestureDefaultDistance)
}

func (controller *chromeInteractionController) Reset() {
	gesture := controller.gesture
	controller.gesture = nil
	gesture.Reject()
	controller.lastClick = time.Time{}
}

func (controller *chromeInteractionController) HandleEvent(ctx EventContext) {
	if e, ok := ctx.Event().(events.PointerEvent); ok && e.PointerType != events.PointerTypeMouse {
		return
	}
	now := time.Now()
	if controller.now != nil {
		now = controller.now()
	}
	controller.handleGesture(ctx, now)
}

func (controller *chromeInteractionController) handleGesture(ctx EventContext, now time.Time) {
	c := controller.chrome
	if !c.geometryUsable() || c.nativeHit || !c.info.Enabled || c.window.modalTarget != nil {
		controller.Reset()
		return
	}
	e, ok := ctx.Event().(events.PointerEvent)
	if !ok {
		return
	}
	switch e.EventType {
	case events.PointerDown:
		if e.Button != events.PointerButtonLeft {
			return
		}
		region := c.queryRegion(e.Position)
		if region != ChromeRegionCaption && (region < ChromeRegionTop || region > ChromeRegionBottomRight) {
			return
		}
		controller.gesture = JoinGesture(ctx)
		if controller.gesture == nil {
			return
		}
		controller.region = region
		controller.clickAt, controller.clickPos = now, e.Position
		controller.secondClick = region == ChromeRegionCaption && !controller.lastClick.IsZero() &&
			now.Sub(controller.lastClick) >= 0 && now.Sub(controller.lastClick) <= gestureClickInterval && captionNear(controller.lastPos, e.Position)
		if region != ChromeRegionCaption {
			controller.gesture.Claim()
			// Resize owns this press even when content paints underneath the border.
			ctx.StopPropagation()
		}
	case events.PointerMove:
		if controller.gesture == nil || controller.region != ChromeRegionCaption {
			return
		}
		if e.Buttons != 0 && e.Buttons&events.PointerButtonLeftDown == 0 {
			controller.gesture.Reject()
			return
		}
		if !captionNear(controller.clickPos, e.Position) {
			controller.secondClick = false
			controller.gesture.Claim()
		}
	case events.PointerUp:
		if e.Button != events.PointerButtonLeft || controller.gesture == nil {
			return
		}
		if controller.region != ChromeRegionCaption {
			return
		}
		if !captionNear(controller.clickPos, e.Position) || c.queryRegion(e.Position) != ChromeRegionCaption {
			controller.gesture.Reject()
			return
		}
		if controller.secondClick {
			controller.gesture.Claim()
		} else {
			controller.gesture.Claim()
		}
	}
}

func (controller *chromeInteractionController) GestureAccepted(ctx EventContext) {
	gesture, region, second := controller.gesture, controller.region, controller.secondClick
	controller.gesture = nil
	if gesture == nil || !controller.chrome.live() {
		return
	}
	if region == ChromeRegionCaption {
		if e, ok := ctx.Event().(events.PointerEvent); ok && e.EventType == events.PointerUp {
			if second {
				controller.lastClick = time.Time{}
				switch controller.chrome.window.State() {
				case WindowStateNormal:
					controller.chrome.window.RequestState(WindowStateMaximized)
				case WindowStateMaximized:
					controller.chrome.window.RequestState(WindowStateNormal)
				}
			} else {
				controller.lastClick, controller.lastPos = controller.clickAt, e.Position
			}
			return
		}
	}
	gesture.sequence.takeOver()
	if region == ChromeRegionCaption {
		controller.lastClick = time.Time{}
		_ = controller.chrome.native.BeginMove()
	} else {
		_ = controller.chrome.native.BeginResize(platform.WindowEdge(region - ChromeRegionTop))
	}
}

func (controller *chromeInteractionController) GestureCanceled(GestureCancelReason) {
	controller.gesture = nil
	if controller.secondClick {
		controller.lastClick = time.Time{}
	}
	controller.secondClick = false
}
