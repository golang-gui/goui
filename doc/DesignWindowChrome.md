# Window Chrome and HeaderBar

Current status (2026-10-14): transparent Window/Popup rendering on all three
platforms, GUI Chrome collaboration and HeaderBar UI binding are implemented.
Menu and DropDown retain native Popover hosts; Overlay is an ordinary container,
not their planned replacement. Explicit input-region support was withdrawn.

Platform Chrome is a decoration preference/observation. GUI Window.Chrome is the
active signal service specified in [DesignGUIWindowChrome](DesignGUIWindowChrome.md).
Controls are owned by Window, not application-composed Widgets; UI is a thin
adapter. Native defaults stay Native, Integrated stays opt-in.

Windows 10 uses popup-style chrome with a one-physical-pixel non-client top;
Windows 11+ uses overlapped style without that top pixel. Both extend DWM.
macOS keeps native traffic lights, disables implicit content dragging and supports
controls positioning. Linux platform Integrated remains unsupported; GUI adapts
through a transparent None surface with a safe content allocation.
Dated verification below is evidence for its stated version/backend/scale only.

## Responsibilities

GOUI keeps three separate concerns:

| Concern | Owner | Not responsible for |
| --- | --- | --- |
| WindowChrome | platform decoration preference and observable native result | HeaderBar creation, button configuration, management state |
| HeaderBar | gui composition and layout | native handles and external frame thickness |
| WindowControls | gui button presentation or native-button layout adaptation | restricting system commands |
| Window | native host and Widget-tree boundary | becoming a Widget |
| DesktopWindow | desktop queries, requests and native hit testing | imposing desktop capabilities on mobile hosts |

The dependency direction remains ui -> gui -> platform. Native resources and
calls belong to platform, including the AppKit calls required by a native
WindowControls adapter. There is no general native-widget embedding framework.

The frameworks/libs/sdk packages contain native bindings organized by their
existing API/type conventions, not a GOUI chrome adapter. AppKit delegates only
bridge native arguments. Decoration/state interpretation, property-read policy,
button geometry and DIP conversion belong to cocoa/x11/win32. WinAPI exposes
GetWindowLong, GetKeyState and DwmGetWindowAttribute rather than purpose-specific
WindowStyle, KeyDown or CaptionButtonBounds helpers. A zero GetWindowLong result
is not by itself an error; preserve the native error distinction described in
[GetWindowLongW](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-getwindowlongw).

## Decoration modes and creation

WindowChrome has three creation-time preferences: Native, Integrated and None.
Native is the zero/default value. Auto is removed: platform does not choose a
GUI title-bar policy. Integrated remains opt-in.

- Native requests system/window-manager decoration.
- Integrated requests application content in the title-bar area.
- None requests an undecorated, still normally managed top-level window.

The native factory takes initial Size in DIP separately from WindowOptions,
which contains Chrome. GUI WindowOptions still groups Size and Chrome. There is
no WindowBehavior mask. Hiding a GUI button does not disable native shortcuts,
system-menu commands, resizing, or the window's close-request mechanism.
Separate size constraints remain separate APIs. Initial and minimum size follow
the backend conventions below; native SizeEvent always reports the actual client.

A backend that has not implemented Integrated returns ErrUnsupported before
allocating a window; it must not silently return a Native window. A window
manager may still treat decoration requests as hints. DesktopWindow.Chrome
reports an observable result, or WindowChromeUnknown when it cannot be established.
Requested preferences are not observations.

Native defaults never automatically become integrated after a backend gains
support. gui decides fallback policy; ui only reconciles gui declarations.
Creation options cannot change for an existing ui window identity.

GUI WindowOptions.NoKeepRunning independently controls whether a window keeps
the application running. It is not a native decoration or window-type flag and
is not passed to platform. See the [application lifetime contract](DesignApp.md#35-窗口保活与退出清理2026-11-22).

## Native window appearance

`platform.WindowAppearance` is an optional capability of the native Window.
`SetAppearance` requests `System`, `Light` or `Dark` for that window. Call it on
the window thread before first show or while visible. The same window retains
its placement, state, focus and content. A successful call reports acceptance
of the native request. The platform determines the resulting appearance.

- AppKit sets `NSWindow.appearance` to Aqua, Dark Aqua or nil. Nil restores
  inheritance, which follows the system with the default application appearance.
  AppKit can lay out the title bar again during this call. The window backend
  reapplies any requested button placement before returning.
  See [AppKit appearance](https://developer.apple.com/documentation/appkit/nsappearancecustomization/appearance).
- Windows 11 build 22000 and later use `DWMWA_USE_IMMERSIVE_DARK_MODE`. Light
  disables dark decorations. System and Dark allow DWM dark decorations. The
  public contract does not guarantee that Dark overrides a light system.
  See [DWM window attributes](https://learn.microsoft.com/en-us/windows/win32/api/dwmapi/ne-dwmapi-dwmwindowattribute#constants).
- X11 and mobile hosts keep their native defaults. X11 Integrated decorations
  are already styled by GUI. Windows builds before 22000 report unsupported.

`gui.Window.SetAppearance` forwards the request and returns
`ErrWindowAppearanceUnsupported` when the facility is absent. The stylesheet
and `Settings.ColorScheme()` are independent. Applications can use one policy
to select both appearance and content colors. `ui.Window(...).Appearance(mode)`
applies before Show and updates in place when the declaration changes. An
omitted declaration on a new window leaves the native default intact. Removing
an existing declaration requests System. Unsupported hosts keep running with
their native decorations, and other errors follow window reconciliation.

## Explicit Widget composition

Chrome does not insert an application root or a HeaderBar. Applications compose
a top HeaderBar with one child and the body below it. HeaderBar has no mandatory
title Label or start/title/end slots; ordinary containers express that composition.
Multiple HeaderBars may share a window.

Window owns its custom-control decoration tree, or reserves observed native
traffic-light bounds. HeaderBar consumes those bounds and automatically avoids
controls. Its arranged height answers ChromeControls.Height; no creation-time
TitleBarHeight or freely laid-out WindowControls is exposed.

Linux GUI Integrated lays out and paints the complete client area, then uses
general ClearPath operations for its rounded silhouette. Its resize perimeter is
input only. No FrameMetrics or mobile safe-area propagation is introduced. See
[GUI chrome](DesignGUIWindowChrome.md).

## WindowControls

### GUI-painted mode

This is a private Window-owned decoration group. Glyphs, hover and pressed
states use GUI's isolated decoration policy, not application Button styles.
Buttons issue requests through the window and do not steal document focus.

Showing/hiding a button is presentation, not an OS permission. Close uses the
existing vetoable RequestClose path. Maximize-related visuals change only
after querying an authoritative native observation, not after issuing a request.
Unsupported and unknown observations must not be rendered as confirmed false.

Rectangular caption glyphs use vector primitives at a fixed logical size. Their close X keeps
its 1 DIP stroke and diagonal geometry, but its complete visual center is aligned
to the physical pixel grid using its window-local origin and the current paint
scale. Each axis may move by at most half a physical pixel. This prevents odd or
fractional HeaderBar heights from distributing the thin diagonals over different
pixel rows. The icon allocation, button hit area, Snapshot bounds and HeaderBar
layout are unchanged; minimize/maximize retain their existing drawing policy.

This is small-icon placement, not a change to arbitrary-line rasterization.
Generic diagonal lines and paths retain their coordinates and antialiasing;
native macOS controls remain owned and rendered by AppKit. Software pixel tests
check an independent 45-degree coverage formula as well as placement stability.
The desktop regression is `tests/window/ui/pixel_snap`, with Height/F7 cycling
40, 41, 48, 49 and 40.5 DIP at different paint scales.

### Linux circular controls

Linux GUI Integrated restores the original 1 DIP glyph strokes after user review
(2026-11-11). The 12 DIP icon allocation and 28 DIP hit boxes stay
unchanged. Glyph centerlines use the original 2..10 DIP coordinates: an 8 DIP
minimize bar and square, and two rear lines plus a front square for restore.
The X retains its original 8 DIP span and whole-glyph device-center alignment.
Axis-aligned lines/rectangles use the Painter's existing pixel alignment;
fractional widths and diagonals retain ordinary coverage antialiasing.
The Paint implementation is restored directly from the parent of 43010bd.
The current palette and inactive behavior below remain in place; earlier 2 DIP
validation records are retained as history.

Preview verification: original Paint text matches Git history exactly; the new
1 DIP geometry/coverage checks fail against the 2 DIP implementation. Isolated
tracked-source tests pass 4862 with 11 skips; relevant vet and Windows/macOS
window-program builds pass. Dedicated Xvnc/Xfwm4 Software/OpenGL 1x light/dark
checks pass for control interactions, inactive/reactivation, held move/resize,
five HeaderBar heights and maximize/restore. The original worktree remains
blocked by old untracked test APIs. Remote native and physical HiDPI acceptance
are not claimed. The user accepted the restored geometry and inactive-circle
follow-up described below.

The current palette follows libadwaita 1.8.0 (updated 2026-11-11). Light mode uses
straight RGB (0, 0, 6) at 80% alpha over a white reference surface; dark mode uses
white over reference #2e2e32. Button circles use 10%, 15% and 30% of that
foreground for idle, hovered and pressed. These are sRGB composites, retaining
the foreground alpha: light-mode 10% strength means 8% actual coverage. Pressed
circles darken in light mode and lighten in dark mode. The window background
continues to select the light/dark palette; application HeaderBar/Button styles
do not replace window-control colors or change the reference surface.

Glyph ink is precomposited over its state-specific circle. On focus loss, only
the completed glyph color is blended at 50% over that circle. The circle keeps
the same idle/hovered/pressed background colors regardless of window focus.
Fading the whole circle over a white reference had produced #f5f5f5, almost
indistinguishable from Modern's #f6f6f8 window background, so that earlier
group-opacity adaptation is removed (2026-11-11, accepted after user review).
The brushes stay opaque: intersecting X strokes cannot accumulate alpha and
produce a darker crossing. GOUI does not filter application HeaderBar content
or change its background on focus loss. libadwaita's group-opacity filter,
separate backdrop surface and transitions are reference behavior, not copied
as a whole. Activation restores the glyph's original color.
This is appearance rather than Disabled or Widget focus.
The existing Window.ConnectFocus repaint path handles the change; no new state,
style selector, signal or public configuration is introduced. Layout, hit regions
and semantic actions continue to describe the same enabled caption buttons.

References: Adwaita icon theme 48.0 uses approximately 2px shapes in its
[minimize/maximize icons](https://github.com/GNOME/adwaita-icon-theme/tree/48.0/Adwaita/symbolic/ui).
libadwaita 1.8.0 applies a 50% opacity filter to an inactive headerbar's content
([source](https://github.com/GNOME/libadwaita/blob/1.8.0/src/stylesheet/widgets/_header-bar.scss#L33)).
Its [foreground/surface colors](https://github.com/GNOME/libadwaita/blob/1.8.0/src/stylesheet/_colors.scss)
and [button percentages](https://github.com/GNOME/libadwaita/blob/1.8.0/src/stylesheet/widgets/_buttons.scss#L1-L3)
are the palette reference, rather than an arbitrary reduction of gray levels.
GOUI retains its compact glyph geometry and isolated window-decoration policy.

The implementation resolves each composition to rounded opaque RGB bytes.
For example, active idle circle/ink are #ebebeb/#2f2f34 in light mode and
#434347/#ffffff in dark mode; inactive idle circle/ink are #ebebeb/#8d8d90
and #434347/#a1a1a3 respectively. This also keeps partially transparent or
custom-colored application windows predictable without sampling desktop pixels.

Inactive-circle follow-up verification (2026-11-11):

- Explicit light/dark RGB expectations keep all three circle backgrounds
  identical across focus changes and verify the new inactive ink. The previous
  group-fade implementation fails those assertions. The original 1 DIP Paint
  remains byte-for-byte identical to its Git version.
- The 1 DIP X overlap performs two 8-bit source-over operations. scanFT's
  RGBAPainter truncates each result to bytes, so that sample permits 2/255 RGB
  quantization error; single-operation samples retain 1/255. The independent
  3/255 geometry coverage bound and opaque axis-aligned masks are unchanged.
- Tracked-source isolation passes 4862 tests and skips 11; relevant vet passes.
  The original worktree still fails on pre-existing untracked test APIs.
- Dedicated Xvnc/Xfwm4 Software/OpenGL 1x light/dark checks pass: the sampled
  circles retain their active RGB while the glyphs dim, and remain distinct
  from the actual Modern window background. The old executable fails the same
  inactive-circle pixel assertion. Hover, cancel, held move/resize, five title
  heights and maximize/restore remain functional. One xdotool activation during
  normal cleanup logged a transient missing _NET_ACTIVE_WINDOW property; both
  processes exited normally and all interaction assertions passed.
- The private display, WM, bus and test windows are cleaned up. No remote or
  physical HiDPI acceptance is claimed. The user accepted the final appearance.

Regression coverage includes explicit light/dark state colors, focus-event
repaint, enabled semantics, unchanged hit bounds, independent 1x glyph masks,
uniform X crossing color, and existing multi-scale placement/coverage checks.
`tests/window/ui/pixel_snap -peer` adds a native companion window for real focus
switching; Theme and Height/F7 exercise the appearance in an isolated X11 session.

Validation of the libadwaita palette update (2026-11-11, Go 1.25.8, Linux amd64):

- Explicit byte-color expectations for both modes, all three interaction states
  and active/inactive/reactivation pass. The existing independent 2 DIP glyph
  masks and opaque uniform-X pixel checks pass with the new RGB ink. These color
  and pixel assertions fail against the preceding palette. Rectangular-caption
  colors, translucent-brush behavior and existing placement tests still pass.
- Tracked-source isolation with `CGO_ENABLED=0 go test -json -count=1 ./...`
  passes 4862 tests, skips 11, and fails 0. `go test -race -count=1 ./gui` and
  `go vet ./gui ./tests/window/ui/pixel_snap` pass. The original worktree's
  `go test ./...` remains blocked by pre-existing untracked examples/tests using
  removed Window methods and old windowMount fields; they are retained.
- Independent Xvnc/Xfwm4 4.16.1 with composition enabled passes Software and
  OpenGL (Mesa llvmpipe), light/dark, at actual 1x/1.5x/2x: 12 combinations.
  Real input covers every control's hover/press/cancel, inactive idle and hover,
  reactivation, held native move/resize, all five HeaderBar heights, maximize,
  restore and normal close. Root screenshot samples of the circle interiors
  and glyphs match independent RGB expectations within 1/255 per channel.
  The old executable fails the same light-mode idle-circle pixel assertion.
- One initial 2x driver attempt inspected the first 1x frame before the native
  size/scale event; it failed its readiness assertion. Waiting for the requested
  scale reported by OnAfterPaint completed the remaining checks at actual 2x.
  No product code or color tolerance was changed for that driver correction.
- Windows amd64 and macOS arm64 GUI test targets and pixel_snap programs compile.
  No remote desktop, other WM or physical HiDPI device acceptance is claimed.
  The Windows palette keeps its exact colors; macOS retains native AppKit buttons.
- Test windows, observers, dedicated display, WM and session bus are cleaned up.
  Full-suite tests can touch the isolated clipboard and write images in the
  temporary source copy. Native operations change only that desktop's pointer
  and focus; the user desktop settings are unchanged.

The following 2026-11-10 color measurements describe the previous palette.

Validation on 2026-11-10 (Go 1.25.8, Linux amd64):

- Tracked-source isolation: `CGO_ENABLED=0 go test -json -count=1 ./...` passed
  4840 tests, skipped 11, failed 0. `CGO_ENABLED=1 go test -race -count=1 ./gui`
  and `go vet ./gui ./tests/window/ui/pixel_snap` passed. The original worktree's
  `go test ./...` still fails to compile pre-existing untracked examples/tests
  using old Window methods and windowMount fields; they were retained.
- The new circular appearance and glyph-mask tests fail against the previous
  painter, independently detecting unchanged inactive ink and the 1 DIP bar.
  Existing rectangular-caption color, placement and coverage checks still pass.
- A dedicated Xvnc/Xfwm4 composited session passed Software and OpenGL llvmpipe
  at 1x, 1.5x and 2x. Real X11 input covered light/dark active/inactive/reactivation,
  hover/press/cancel, all five example heights, maximize/restore and close. Root
  screenshot samples confirmed all three glyphs use gray 50/141 in light mode
  and 240/152 in dark mode for active/inactive idle states (1/255 tolerance).
  EWMH observations confirmed maximize/restore; each program exited normally.
- Windows amd64 and macOS arm64 GUI test targets compile. No remote native run
  was performed for this Linux-only presentation change; mobile controls and
  other window managers were not accepted by these results.
- Test windows and the dedicated display, WM and session bus were cleaned up;
  no user desktop settings were changed. The example emits a benign accessibility
  bus connection warning in this minimal X11 session; all assertions still passed.

#### Activation and immediate caption drags (2026-11-11)

FocusIn preserves a pending caption press. FocusOut still resets it, including
double-click history; size, window-state and modal transitions retain their
existing cancellation rules. Focus updates refresh native controls and repaint.
They request layout only when the observed ControlsBounds changes. Native
placement retries remain scheduled for the next paint. Application callbacks
can still request layout; chrome now distinguishes that pending work from
incomplete or invalid geometry as described below.

An isolated Xvnc/Xfwm4 4.16.1 trace of the old code showed FocusIn arriving
before PointerDown. FocusIn unconditionally requested chrome layout, so the
same-frame press was discarded while layoutDirty was true; the later motion
had no candidate to claim. A second invalidation path reset an existing press
if FocusIn arrived between down and motion. Temporary FocusOut/NotifyGrab in
the successful control run occurred after BeginMove, so native X11 grab and
press cleanup are unchanged by this repair.

The native handoff continues to use the existing platform contract. As source
evidence, Qt 6.8.3's XCB
[startSystemMoveResize](https://github.com/qt/qtbase/blob/v6.8.3/src/plugins/platforms/xcb/qxcbwindow.cpp#L2422-L2498)
checks WM support, uses pointer coordinates, ungrabs and sends the EWMH request
on its mouse path without waiting for an activation paint. GOUI keeps its own
gesture arbitration and geometry validation; this reference does not establish
equivalent focus-event ordering across backends.

GUI tests cover focus before/during a press with no intervening paint, custom
and native controls, genuine focus loss, size/state changes, native controls
geometry changes, callback requests and destruction. The pixel_snap -peer
window example documents repeated fast activation drags and the existing
double-click/resize/button checks. Windows uses native WM_NCHITTEST; macOS
also uses the GUI fallback, so its native timing remains a separate validation
item. Measured results accompany the change; see [pending native checks](#pending-native-checks).

#### Completed chrome geometry and pending content layout (2026-11-12)

Window-wide `layoutDirty` schedules the next layout; it does not by itself
invalidate the last completed chrome allocation. A body widget can keep
requesting layout from Arrange or BeforePaint while HeaderBar and TabBar blank
space remain draggable. Native hit queries, GUI gesture admission and resize
cursor queries use the same private geometry-validity state. Input never runs
layout or clears the pending request.

Geometry becomes unavailable on initial setup, root replacement, native host
size/state/show changes, or changed ControlsBounds. These changes also cancel
pending caption candidates. The paint path suspends queries while reconciling
controls and arranging content, then commits geometry after the optional single
reservation pass and custom-controls layout. It commits only if the root and
geometry revision still match the completed pass; a callback cannot publish
geometry for an obsolete root or host. Region answers are defensively discarded
if a callback invalidates geometry; queries remain read-only by contract.
Destruction clears the retained root.
Ordinary subsequent layout requests preserve caption candidates and double-click
history. Focus loss, modal input and gesture arbitration retain their rules.

HeaderBar also requires an allocation from its current mount. Removing and
reattaching a header cannot expose its retained rectangle before Arrange.
Visibility, enabled state, covering children, Client overrides and controls
reservation still participate in every hit query; this is not a cached hit map.

As a limited reference, Flutter **3.35.0**
[`RenderBox.hitTest`](https://github.com/flutter/flutter/blob/3.35.0/packages/flutter/lib/src/rendering/box.dart)
requires an established size and documents that painting need not have occurred.
This supports distinguishing completed geometry from paint scheduling; it does
not promise that every dirty RenderBox is hittable. GOUI keeps its own window
validity rules without adding a RenderObject abstraction or flushing layout
from native queries.

Package regressions exercise both native queries and GUI gestures, repeated
pending requests, activation callbacks, partial-layout reentrancy, remounts and
real invalidation. `tests/window/gui/chrome_layout` keeps the body pending on
every Arrange and asserts actual window movement, unchanged tab selection,
ordinary button delivery and semantic snapshots. Old code fails HeaderBar and
TabBar blank-space drags on X11; measured backend/platform results and remaining
coverage accompany the change; see [pending native checks](#pending-native-checks).

#### X11 focus during native move/resize (2026-11-11)

Activation and immediate caption presses are covered separately above. Temporary
Grab/Ungrab cleanup described here remains unchanged by that repair.

X11 FocusIn/FocusOut include a mode. NotifyGrab/NotifyUngrab describe temporary
keyboard redirection; they do not change the X focus window. The X11 adapter
passes these events through XIM filtering but does not translate them into
GOUI FocusEvent. NotifyNormal and NotifyWhileGrabbed still report actual focus
changes, including a focus transfer while a grab exists. FocusOut continues to
clear local key tracking and the native drag-press origin because releases can
be delivered elsewhere during the grab. This does not add GUI moving state or
change caption colors, public focus APIs, or native move/resize requests.

The distinction follows the
[Xlib focus-event modes](https://xorg.freedesktop.org/archive/current/doc/libX11/libX11/libX11.html#Input_Focus_Events).
GTK 4.18.6 separately maintains the actual focus window and grab-sensitive input
focus in
[its XI2 adapter](https://github.com/GNOME/gtk/blob/4.18.6/gdk/x11/gdkdevicemanager-xi2.c#L1262-L1356).
GOUI adopts the actual-focus distinction for its existing window FocusEvent;
it does not copy GTK's additional device-focus state.

In an isolated Xvnc/Xfwm4 OpenGL 1x reproduction, dragging produced
FocusOut/NotifyGrab followed by FocusIn/NotifyUngrab. Throughout the held drag,
XGetInputFocus, _NET_ACTIVE_WINDOW and _NET_WM_STATE_FOCUSED still identified the
main window, while the old adapter emitted Focused=false and dimmed its buttons.
The earlier appearance validation checked completed moves but missed the held
grab. Regression coverage now checks focus modes, input cleanup, native held
move/resize and real focus transfer in both light and dark mode.

Validation on 2026-11-11 (Go 1.25.8, Linux amd64):

- The eight focus-mode cases and the LP64 XFocusChangeEvent size/offset test
  pass without DISPLAY. All four grab/ungrab cases failed against the old
  event conversion. Native Xlib headers independently confirm size 48, mode
  offset 40, detail offset 44 and mode values 0/1/2/3.
- `go test -race -count=1 ./platform/linux/x11 ./platform/linux/libs/xlib` and
  `go vet ./platform/linux/x11 ./platform/linux/libs/xlib ./tests/window/ui/pixel_snap`
  pass. Tracked-source isolation with `CGO_ENABLED=0 go test -json -count=1 ./...`
  on the dedicated display passes 4862 tests, skips 11, and fails 0. The original
  worktree's `go test ./...` remains blocked by pre-existing untracked examples
  using removed Window methods and old windowMount fields; those files are retained.
- Independent Xvnc/Xfwm4 4.16.1 with composition enabled passes Software and
  OpenGL (Mesa llvmpipe) at 1x in both light and dark mode. Actual held move and
  bottom-right resize retain active glyph ink (50 light / 240 dark, per-channel
  tolerance 1/255) and emit no false/true focus pair. Xev observes Grab/Ungrab,
  while XGetInputFocus and both EWMH active/focused facts retain the main window.
  Switching to the peer dims all three glyphs (141 light / 152 dark); returning
  restores their ink. Pointer activation, a held F7 and normal close still work.
  The same held-drag pixel assertion fails against the old executable.
- The Xlib ABI test target compiles for Linux arm64. The X11 arm64 target is
  blocked by existing `libc/syscall_linux.go` references to SYS_PIPE/SYS_POLL;
  that unchanged dependency fails independently of this fix. No arm64 runtime,
  other WM, real CJK IME or remote Windows/macOS acceptance is claimed.
- Test windows, observers, display, WM and session bus are cleaned up. Native
  tests change only the isolated desktop's pointer/focus. Existing full-suite
  tests can touch its clipboard and write images in the temporary source copy;
  the user desktop settings are unchanged.

### Native mode

The native window retains ownership of its real buttons. WindowControls is a
layout adapter, not three pretend GUI Buttons and not a wrapper exposing handles.

ControlsRect() reports the native button group's actual occupied rectangle in
client DIP. Query during layout and after existing native size/state events;
there is no separate occupation-change event. Placement is a separate optional
DesktopWindow request, implemented first in platform, not yet exposed by GUI/UI:

```go
SetControlsPosition(position *geometry.Point) error
```

- Non-nil requests the button union's top-left origin in client DIP, not the
  close button's center. The value is copied; `(0, 0)` is a real position.
- Nil clears the preference and restores the native layout recorded before the
  first custom placement. No arbitrary default margin is hard-coded.
- Only macOS Integrated supports it. Other backends and modes return
  ErrUnsupported, including for nil. Destroyed windows return ErrUnavailable.
- Coordinates must be finite/non-negative. Unavailable native controls and
  positions that cannot fit the native titlebar container in the client return
  errors without replacing the previous preference; no silent clamping.
- It may be called before Show once AppKit has created the controls. Resize,
  backing-scale, show and relevant native layout changes reapply the copied DIP
  preference. Native point defaults remain separate from that scaled preference.
- Fullscreen and its transitions suspend custom placement. Non-nil requests
  return ErrUnavailable there; nil may clear the preference without moving
  fullscreen controls. Native will/did/failure callbacks restore normal placement
  when appropriate, without changing State/RequestState semantics.
- ControlsRect always reads the actual native geometry. A later small resize or
  temporary native hierarchy change can prevent placement; the query does not
  invent the requested rectangle or perform a hidden reposition.

Visibility and per-button customization remain separate future requirements.

Do not publish each button rectangle merely to reserve layout space. Do not
publish external frame thickness. Only gui.Window and the integration controls
consume this information; ordinary widgets and ui do not.

The adapter must reserve the actual native location. Measuring a width on the
right while the native buttons remain on the left is not a valid integration.

Initial restrictions:

- normal top-level windows, in a top HeaderBar;
- at most one native group per window;
- no arbitrary transform, clipping, z-order or duplication guarantees;
- no unsupported per-button customization silently ignored;
- an explicit native request fails visibly if its requirements cannot be met.

Automatic native/custom selection, if offered, is gui policy. Explicit native
selection must not silently turn into GUI-painted buttons. Native button
actions retain their platform semantics rather than being forced into a fixed
minimize/maximize/close interpretation.

### Lifetime and accessibility

Window creation establishes the group and Chrome subscriptions; destruction
releases them. HeaderBars independently connect/disconnect on mount/unmount.
The native-controls adapter never destroys AppKit's system buttons.

DPI, fullscreen and temporary native-query failures require explicit tests.
No application-facing controls Widget can be reparented or duplicated.

Native buttons retain native input and accessibility. The GUI adapter describes
the native occupied region without inventing actionable GUI Button nodes.
A future native accessibility bridge is distinct work.

## No general FrameMetrics API

WindowFrameMetrics, WindowControlRects and the metrics-change event are removed
from the public window contract.

- Resolved decoration is an independent native observation.
- A GUI HeaderBar's height is a layout result.
- No universal SafeInsets are subtracted from application content.
- Native button occupation is a narrow, optional integration fact.

Mobile system bars, cutouts and safe-area behavior require a separate design.
They must not be encoded as desktop title-bar metrics.

## Input and native hit regions

GUI-painted controls use the existing path:

    platform event -> Window.DispatchEvent -> EventDispatcher
    -> EventController -> Widget state/signal -> layout/paint

Native controls keep native input processing. Close requests and management
notifications still enter the Window event path; no duplicate Widget click is
manufactured.

DesktopWindow.SetHitTest replaces WindowFrameRegions. GUI answers a synchronous,
read-only query using completed layout and current policy. Default delegates to
native behavior; Client explicitly keeps customizable regions in client input.
The callback can change a region's role without republishing rectangle snapshots.
Native controls remain native-owned; custom resize roles must not be unconditionally
overridden by a default edge test. See [DesignWindowHitTest.md](DesignWindowHitTest.md)
for callback lifetime, native input routing, platform limitations and ControlsRect.
Locking these hit regions is not a permission system for OS commands.

SetHitTest is supported only on Windows. X11/macOS return ErrUnsupported rather
than simulating a query on pointer events. GUI may then use BeginMove/BeginResize
from ordinary synchronous native PointerDown dispatch; Windows returns
ErrUnsupported for those requests; macOS supports limited native resize.
Unsupported is a
capability result, not a reason to emulate window geometry or edge cursors in
platform. Native AppKit resize borders remain system-owned.

GouiContentView overrides mouseDownCanMoveWindow to false, including content
under the transparent Integrated titlebar. It does not opt application content
into implicit AppKit window dragging while forwarding the same down/up to GUI.
Blank-header dragging explicitly requests BeginMove during native press or
left-held motion; GUI Chrome uses a movement threshold. The
caller must not also start a click/capture for that press; a native drag may
consume PointerUp. Platform does not swallow a real release or synthesize a GUI
cancellation. Native titlebar controls, native decoration outside content and
resize borders retain their system behavior; NSWindow.isMovable is not disabled.

## Size semantics

Size preferences describe the drawable client area in DIP in every Chrome
mode, including Win32 None and Integrated. Native decoration/frame offsets
remain backend details; GOUI does not expose an outer-window size or add a
second client-size API. CreateWindowEx takes the outer extent, so Win32 must
convert the request according to the non-client calculation it installs.

Native uses AdjustWindowRectExForDpi: this is precisely the standard conversion
from requested client area to outer window. None has no frame to add. Integrated
uses DefWindowProc's actual left/right/bottom frame calculation for the HWND
and its version-specific physical top inset; it must not include a caption height,
even though its Windows 11 style contains WS_CAPTION. There is no corrective
resize after Show and no frame/pixel-scale information exposed for GUI layout.

SizeEvent always reports the complete, actual drawable client surface in DIP
and physical pixels. The integrated HeaderBar participates in that surface's
ordinary root layout. Window must not add its height again or derive the client
size from the initial preference.

Applications that require a minimum body size set it on the body Widget.
SetMinSize describes the client area too. Win32 converts the hinted axes into
native outer tracking extents using the same mode-specific frame calculation;
an unset axis does not replace the native default.
Do not change or duplicate the existing logical/physical rendering boundary.

## Desktop window presentation

See [DesignWindowManagement.md](DesignWindowManagement.md). DesktopWindow exposes
one observed State and RequestState. Normal means ordinary presentation, not
restoration of a previous mode. Native recovery bookkeeping is not exposed as
combined states. Unsupported operations return errors; unavailable observations
are Unknown. There is no public Restore.

No native-title-bar button visibility option is used to reject system commands.
No mobile lifecycle or visibility event is normalized into a desktop state.

## Platform implementation direction

- Windows: retain DWM frame/shadow/rounding and shell behavior. GUI paints
  integrated caption content/buttons following the application theme; these are
  not three native HWND wrappers. Native buttons are not required by Integrated.
  A future optional native-button mode must state its theme/layout limitations.
  Validate non-client sizing, input, mode-specific system commands and Snap on
  native desktops.
  Do not disturb the existing resize/repaint synchronization.
- macOS: retain NSWindow traffic lights and their native actions. Full-size
  content and transparent title bars are now available in platform; GUI still
  requires a narrow native-button layout adapter.
  Use supported AppKit APIs; do not copy GTK private titlebar-height APIs.
- X11: native WM decoration stays default. Opt-in CSD remains a managed window,
  never override_redirect. Motif hints are requests, not a guaranteed observed
  decoration result. Preserve existing GLX/resize-sync behavior. Native shadow
  availability is WM/compositor-dependent.
- Wayland: future work. Respect compositor decoration configuration and native
  serial requirements for interactive move/resize.
- Mobile: no desktop chrome or window-management capability is assumed.

### Windows Integrated mechanism

- Require active DWM composition before allocation; an unavailable composition
  query returns its error, while observed disabled composition is unsupported.
- Query CurrentBuildNumber from HKLM's Windows NT CurrentVersion key, following
  ModernWindow's mechanism. Cache a successful build observation on Platform;
  do not add a public version enum or guess Windows 10 on query failure. Native
  and None do not depend on this query.
- Create initially with WS_OVERLAPPEDWINDOW and CW_USEDEFAULT positioning.
  Before Windows 11 (build 22000), change GWL_STYLE to exactly
  WS_POPUP | WS_THICKFRAME | WS_MAXIMIZEBOX. On Windows 11 and newer, use
  WS_OVERLAPPED | WS_CAPTION | WS_THICKFRAME | WS_MAXIMIZEBOX. WS_OVERLAPPED is
  zero; WS_CAPTION must remain for themed non-client painting, while
  WM_NCCALCSIZE removes the native caption height. This does not restore
  WS_SYSMENU/WS_MINIMIZEBOX or native caption buttons. User32 only applies
  default positioning to overlapped windows. All frame setup completes hidden.
- Extend DWM's top margin one physical pixel into the client with
  DwmExtendFrameIntoClientArea, install the non-client calculation, and apply
  SWP_FRAMECHANGED, regardless of whether GWL_STYLE changed. Installing the
  integrated client calculation is independent of changing the final style.
  Reapply the extension on WM_DWMCOMPOSITIONCHANGED. A failed
  initial setup returns an error and destroys the window; Chrome reports Unknown
  if the installed extension or current composition can no longer be confirmed.
- WM_NCCALCSIZE with wParam == 0 delegates entirely to DefWindowProc. With
  wParam != 0 in the normal state, save the proposed outer top, call
  DefWindowProc, then set client.Top to outer.Top + 1 on Windows 10, or outer.Top
  on Windows 11 and newer. Preserve its left/right/bottom boundaries, other
  rectangles and return flags. The Windows 10 non-client pixel and the DWM
  client extension are separate parts of the frame, neither scaled by GOUI's
  logical-scale override. Windows 11 must not retain that top non-client pixel:
  the user observed bright pixels at the two rounded top corners in dark mode.
- In the maximized branch, use MonitorFromWindow/GetMonitorInfo to copy the
  current monitor's rcWork directly into rgrc[0], then return 0. Do not call
  DefWindowProc again or retain the normal top inset. The work area already uses
  native screen pixels, including negative multi-monitor coordinates. If the
  query fails, retain the proposed rectangle rather than inventing a work area.
- WM_GETMINMAXINFO uses the same work area: MaxSize is its extent, MaxPosition
  is its origin relative to rcMonitor. This preserves top/left taskbar offsets
  as well as secondary-monitor placement. Minimum tracking hints are independent;
  a zero hint leaves the native default untouched. Taskbar auto-hide behavior
  still requires native acceptance; no guessed reserved gap is introduced.
- None and Integrated do not call AdjustWindowRectExForDpi for creation or
  minimum size. None uses the requested physical client extent directly.
  Integrated obtains left/right/bottom insets with DefWindowProc's ordinary
  WM_NCCALCSIZE RECT calculation after installing the final Style, then adds
  the version-specific top inset. This is necessary: the Win10 Popup frame
  observed at 96 DPI is 7 pixels per side/bottom, while the standard overlapped
  resize metric is 8. A metric guess or hardcoded subtraction is not used.
  The HWND calculation uses native DPI independently of the rendering override.
  The same FRAMECHANGED that installs the custom calculation sets the final
  outer size before Show; no visible corrective resize is performed.
  Native mode retains AdjustWindowRectExForDpi and reports calculation failure.
- Default hit testing keeps native side/bottom edges. The top resize band uses
  GetSystemMetricsForDpi, independently of GOUI's logical scale override. Test
  the band in client pixels and correct native top corners extending too far
  down the sides, following ModernWindow's hit-test behavior.
  Explicit SetHitTest roles still take precedence; stale native caption-button
  hit regions do not cover the new client. Windows ControlsRect is empty in
  Integrated because there is no visible native caption-button group.
- Custom caption-button input retains the existing pointer route and native
  HTMAXBUTTON hover role for shell Snap support. System keys are also forwarded
  to DefWindowProc. The Windows 10 popup style does not include WS_SYSMENU or
  WS_MINIMIZEBOX, so it does not promise Native mode's default Alt+Space menu.
  Do not silently add WS_SYSMENU/WS_MINIMIZEBOX or emulate a system menu in platform.
  Explicit state/close requests and the existing close-veto path remain intact.
- Invalidate and update the client on WM_ACTIVATE and WM_NCLBUTTONDOWN as in
  ModernWindow, with a lifetime recheck after synchronous painting. Preserve
  WM_SIZE-before-paint and synchronous painting during resizing. Do not invent
  WVR flags, stretching, timer repaint loops, layered windows, window regions,
  a full glass surface or changes to the painter backends.

The baseline is the user's device-tested
[ModernWindow implementation](https://github.com/xuges/ModernWindow/blob/812139e5e227b24c6627c531d37c257654b55bc7/ModernWindow/ModernWindow.cpp),
using the public [DWM frame extension](https://learn.microsoft.com/en-us/windows/win32/api/dwmapi/nf-dwmapi-dwmextendframeintoclientarea)
and [WM_NCCALCSIZE](https://learn.microsoft.com/en-us/windows/win32/winmsg/wm-nccalcsize)
mechanisms. The version split is based on the user's Windows 10/11 device
observations: Windows 10's overlapped style with the retained top pixel exposes
a native titlebar; Windows 11's retained top pixel leaks at rounded corners.
This is a GOUI compatibility policy, not a Microsoft promise that the two
styles guarantee identical compositor output. Prior ModernWindow validation
does not substitute for testing this GOUI implementation.
Native border/shadow/corner appearance remains an OS decision, not a guaranteed
radius; see Microsoft's [rounding guidance](https://learn.microsoft.com/en-us/windows/apps/desktop/modernize/ui/apply-rounded-corners).
Windows 10 is not promised Windows 11 rounding; maximized/snapped windows and
remote/virtualized desktops may receive different native treatment.

The size contract follows [CreateWindowEx](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-createwindowexw),
[AdjustWindowRectExForDpi](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-adjustwindowrectexfordpi)
and [MINMAXINFO](https://learn.microsoft.com/en-us/windows/win32/api/winuser/ns-winuser-minmaxinfo).
The [DPI-aware resize-hit metrics](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-getsystemmetricsfordpi)
stay entirely in Win32; sizing uses the installed frame's native calculation.
Package tests cover the build boundary, frame geometry,
scale overrides and work-area math. The independent window program
`tests/window/platform/window_chrome` checks actual client/minimum geometry and
provides a flat bright/dark surface for corner inspection; desktop compositor
pixels still require native Windows 10 and Windows 11 acceptance.

#### Windows 11 non-client repaint ownership (2026-12-04)

Retaining the DWM frame and removing the visible caption are separate decisions.
On Windows 11 build 22621.1105, Direct2D at 1x and a 75 Hz display, the integrated
style without WS_CAPTION lets DefWindowProc(WM_NCPAINT) paint a classic top frame
over client content. Clockwise dragging with the left/bottom edges outside the
display triggers this path. Native pixel probes observed dark client pixels
replaced with RGB(255,255,255) and RGB(180,180,180), matching the captured strip.
Later application frames restore the background, making the overwrite transient.
The observed drag did not involve WM_SIZE, WM_NCCALCSIZE or activation changes.

This is a measured interaction, not a Microsoft guarantee about undocumented
internal rendering. The documented [WM_NCPAINT contract](https://learn.microsoft.com/en-us/windows/win32/gdi/wm-ncpaint)
assigns default frame painting to DefWindowProc. Electron v35.0.0, using Chromium
134.0.6998.44, also retains WS_CAPTION for opaque frameless windows. Its
[caption-style patch](https://github.com/electron/electron/blob/v35.0.0/patches/chromium/fix_remove_caption-removing_style_call.patch)
explicitly associates removing that bit with a Windows 7 style frame. GOUI adopts
this style requirement while retaining its own native side/bottom client insets;
it does not copy Electron's complete frame geometry or compositor architecture.

The fix changes only the existing Windows 11 Integrated style. Keep the 1px DWM
extension, normal/maximized client calculation, native shadow/border and GUI-owned
caption controls. Do not swallow every WM_NCPAINT, change the swap chain, add GPU
waits or repaint over the unwanted border. Derive side/bottom insets from the final
native style: adding WS_CAPTION can change their physical thickness. Windows 10's
existing style and top inset are unchanged and are not revalidated by this result.

`tests/window/platform/window_chrome -ncpaint` checks a visible first frame, then
sends WM_NCPAINT through the normal window procedure and asserts exact opaque RGB
at three top-client pixels. It fails on the old style. GetPixel observes the
window DC, not scanout; this deterministic regression complements actual animated
dragging, native shadow, Snap and caption-button acceptance. See [pending native checks](#pending-native-checks).

#### 本轮验证（2026-10-12）

- 本机 Linux Xvnc/Xfwm4 隔离桌面，Go 1.25.8、CGO_ENABLED=0，非缓存
  `go test -json ./... -count=1`：2357 测试/子测试通过、15 既有跳过、无失败；
  另执行 `go test ./...` 通过。保留既有测试的窗口和图片输出副作用。
- GUI/UI race 通过。Windows amd64、macOS arm64 全仓构建及全部测试目标
  交叉编译通过；`-exec=/bin/true -run='^$'` 仅用于编译，不计为原生执行。
- Windows 10 19045 x64 原生：版本/缓存、客户区换算、NCCALCSIZE 数学、
  最大化工作区和顶部命中六组逻辑测试通过。Session 0 的 Native/None 几何
  回归通过，Integrated 因 DWM 未启用跳过；这不是桌面验收。
- RDP Session 1、系统 DPI 96：Native/Integrated/None 初始 640×400 DIP 与
  最小客户区 320×200 DIP、普通/最大化/恢复及 NCCALCSIZE 两种参数分支
  在渲染缩放 1 / 1.25 / 2 下通过。Integrated 普通顶部均为 1 物理像素，
  最大化客户区等于 1600×860 工作区；原生 Native 顶部为 31 物理像素。
- 同一 Windows 10 桌面、1x，实际 Software/Direct2D 的纯暗/纯亮、最大化/
  恢复与客户区一致性通过，Software 的右边缘真实拖动缩放通过。
  OpenGL 初始化失败：`can not choose useful pixel format`，未进行该后端
  桌面验收，不据此更改 WGL 或声称绘制验证通过。
- 旧几何测试将非队列系统消息交给 DispatchMessage，在实测中产生错误的
  NCCALCSIZE / MINMAXINFO 结果；改为按 [SendMessage 的同步契约](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-sendmessagew)
  送达原生窗口，并固定 LPARAM 所指 Go 内存。隐藏 Native 的 WM_SIZE 可以
  延至 Show；测试仍检查请求客户区，且检查实际收到的 SizeEvent，不伪造事件。
- 普通 Windows vet 报告既有 native-address/unsafe.Pointer 告警；受影响包
  `go vet -unsafeptr=false` 通过，未改写这些原生回调或删除检查来修复功能。
- **待验收**：Windows 11 暗色顶部两角；系统主题切换、激活/失活、OpenGL
  可用桌面、真实系统 HiDPI 和跨 DPI 显示器。渲染缩放覆盖不等于系统 DPI 验收。

### macOS Integrated mechanism

- Keep the ordinary titled, closable, miniaturizable, resizable NSWindow and its
  native close/minimize/zoom buttons. Add FullSizeContentView, hide the title,
  and make the titlebar transparent before publishing creation events.
- Explicitly set the content size through AppKit, including logical-scale
  conversion. The full-size view, not contentLayoutRect below the titlebar,
  determines SizeEvent and the painter's physical backing extent. Content
  minimum size includes the integrated titlebar area exactly once.
- Chrome queries actual style, title visibility and titlebar transparency.
  ControlsRect converts the real visible NSButton union to top-left client DIP.
  It never mutates layout. No fixed button sizes or extra notifications.
- SetControlsPosition follows Electron's native-button placement approach:
  rediscover the three standard buttons and their shared titlebar hierarchy,
  resize the container anchored to its top edge, and translate the saved button
  frames together. Sizes, gaps, native actions and ownership are retained. Only
  public NSView frame/conversion methods are bound; no private selectors, class
  names, reparenting or replacement buttons. The hierarchy is still an AppKit
  implementation detail: invalid/unavailable structure returns an error, and
  native OS versions require testing rather than a universal layout guarantee.
- GouiContentView returns false from mouseDownCanMoveWindow, following GTK's
  content-view integration. Application header input is not an implicit drag
  region. No click policy or simulated HitTest is introduced in platform.
- AppKit owns the buttons, accessibility, visible frame/shadow and native resize
  edges. BeginMove accepts native press/left-held motion, BeginResize uses limited
  backend-managed tracking, and SetHitTest remains unsupported. Fullscreen requests are still a separate
  unimplemented state transition; native green-button actions are retained.

These are the public [full-size content view](https://developer.apple.com/documentation/appkit/nswindow/stylemask-swift.struct/fullsizecontentview)
and [content size](https://developer.apple.com/documentation/appkit/nswindow/setcontentsize(_:))
mechanisms. FullSizeContentView opts into AppKit layer backing, so both Software
and OpenGL need native visual testing with the retained traffic lights.

## Implementation slices (historical chronology, not current tasks)

### A. Desktop contract migration (implemented)

- Write this revision and the separate management design.
- Retain the removal of Auto, WindowBehavior, FrameMetrics and Restore.
- Replace WindowManagement/WindowDecoration with DesktopWindow.
- Expose one observed State and explicit RequestState, not independent booleans.
- Implement SetHitTest and the separate ControlsRect observation.
- Preserve native creation defaults and the existing close-veto path.
- Add native state events with a GUI signal adapter; ControlsRect is query-only.
- Report unsupported Integrated rather than silently falling back.
- Migrate GUI/UI creation and tests without injecting a Widget root.

At completion of slice A, all backends rejected Integrated before allocation;
slice C now implements it on Windows/macOS. X11 still rejects Integrated and
reports Unknown chrome instead of treating Motif hints as observed results,
and provides CSD through None plus GUI content. Windows fullscreen requests and
macOS fullscreen transitions remain unsupported; native AppKit fullscreen
observations and traffic-light actions are preserved. ControlsRect is a geometry
query, not a completed native-controls Widget adapter.

The previous Phase 1 implementation is historical groundwork, not completion
of this revised contract or any integrated backend.

### B. Native interaction capability split (implemented)

Keep native SetHitTest on Windows, expose EWMH move/resize on X11 and AppKit move
on macOS, and forward explicit requests in GUI. Update the platform sample to
try native hit testing before selecting client-input requests. This slice does
not enable Integrated or promise complete None visuals.

### C. Integrated platform support (implemented; native acceptance pending)

Validate each native mechanism in platform before GUI integration: window
decoration, actual native-button occupation, supported placement, native hit
regions and management behavior. Do not add successful no-op capabilities.
Prioritize half-custom chrome: Windows retains DWM borders/shadow/rounding;
macOS retains AppKit borders/shadow/traffic lights. X11 has no corresponding
portable integrated-titlebar facility and continues to report unsupported.

Implementation is limited to platform plus `example/window_chrome`; no automatic
GUI root/HeaderBar, button policy or public frame metrics were introduced.
The existing `example/plat_test` remains the None interaction prototype.

### D. GUI composition

Implement HeaderBar and GUI-painted WindowControls, then the native adapter.
Test layout, placement restrictions, lifecycle, input, style and semantic
snapshots using fake platform capabilities and real native prototypes.

### E. UI and examples

Add thin declarative adapters and explicit HeaderBar examples. Do not add
automatic window roots or an alternative input/lifetime system.

### F. Fully custom None chrome (later)

Treat transparency, compositor shadow, visible shape/input region, resize cursor
policy and full GUI controls as a separate slice. None alone does not promise
transparent corners or shadows. Do not retrofit an alpha surface or simulate
HitTest to complete the current half-custom slice.

Scheduling update: explicit Linux transparency and pointer input regions are now the
next platform foundation, specified separately in DesignLinuxTransparency.md. Full CSD
geometry, shadow margins and GUI Chrome integration remain later work. Native Integrated
continues to mean native integration, not a successful alpha-surface request.

## Verification

- go test ./...
- Platform and GUI tests distinguish unsupported/unavailable observations.
- Requests do not fabricate observed states; Normal is not historical Restore.
- Unsupported Integrated fails before native allocation.
- Native defaults, system commands and close veto do not regress.
- GUI content never needs external frame metrics; header height counts once.
- Native occupied rectangles agree with actual button placement at different
  DPI, visibility and fullscreen configurations.
- Mount/unmount and destruction leave no stale native association.
- Cross-compile Windows amd64 and macOS amd64/arm64 tests; compilation does not
  substitute for runtime, accessibility or shell verification.
- Run native acceptance on Windows 10/11 and macOS before claiming complete
  Integrated behavior. Representative X11 desktops must continue to reject it.
  Keep defaults native throughout.

Verification of this migration:

- go test ./...;
- go test -race ./core/signal ./platform/common ./gui/... ./ui/...;
- Windows amd64 and macOS amd64/arm64 full test-target cross-compilation;
- native X11 creation, minimize/normal, maximize/minimize/normal, hide/normal
  and fullscreen/maximize/normal transitions at the default scale and 2x.

Integrated regression coverage:

- Creation tests distinguish Windows/macOS success from X11 rejection, verify
  authoritative client size reporting and queries after destruction. Windows
  custom modes test the unadjusted outer size separately from the actual client.
- Windows unit tests cover custom size/minimum calculations, normal non-client
  geometry at 1x/2x, monitor work-area offsets, empty bounds, top/corner hit regions
  and native ABI. Hidden-window tests exercise style/monitor bindings, the native
  top pixel, both normal WM_NCCALCSIZE forms and clearing minimum hints.
- macOS unit tests cover native-button DIP conversion, top-anchored container
  resizing and invalid coordinates. Native tests check mouseDownCanMoveWindow
  for all chrome modes, group placement without changing sizes/gaps, repeated
  requests, copied values, reset, resize, destruction and per-window isolation.
  Opt-in visible coverage also checks show/hide and actual ControlsRect queries.
- Opt-in `TestWindowChromeIntegrated` paints normal/maximized/normal on Windows
  and normal on macOS (portable maximization requests remain unsupported there),
  queries actual button occupation and exercises close veto and cleanup.
  The log reports the actual painter (a platform preference may fall back).
- Windows-only opt-in TestWindowChromeIntegratedNativeGeometry checks that the
  maximized client equals rcWork, WM_NCCALCSIZE returns 0 for that branch, and
  normal/maximized/normal restores the original client extent.

On a Windows/macOS test desktop, run the following with each supported painter
and both 1x/2x logical scale settings (PowerShell uses `$env:NAME="value"`):

```sh
GOUI_TEST_WINDOW_CHROME=1 GOUI_PLAT_PAINTER=software GOUI_PLAT_SCALE=1 go test ./platform/test -run 'TestWindow(Chrome|ControlsPosition)' -count=1 -v
GOUI_PLAT_PAINTER=opengl GOUI_PLAT_SCALE=2 go run ./example/window_chrome
```

Windows additionally uses `GOUI_PLAT_PAINTER=direct2d` (check the reported actual
painter). `-chrome native` provides a baseline without changing the default mode
of existing applications. Click the colored tile to change client colors; check
that Windows custom controls follow them while macOS native controls stay native.
The green outline marks the actual macOS controls occupation, not GUI padding.
Manual acceptance covers native corners/shadow and inactive appearance, minimum
size, all resize edges, maximization/restoration, top/left/bottom taskbars and
auto-hide, HiDPI monitor changes, opaque rendering on every backend, Windows
Alt+F4 and Snap hover (Alt+Space remains mode-dependent), and AppKit traffic-light
actions/accessibility. Cross-compilation and geometry tests do not prove these
compositor or shell behaviors.

For the macOS input/placement regression, use the standalone sample (the user's
`example/plat_test` is unchanged):

```sh
go run ./example/window_chrome -move=false -trace-input
go run ./example/window_chrome -controls-position 16,18 -trace-input
```

With `-move=false`, drag the old titlebar area and the colored tile: application
content must not move the window. A normal tile down/up changes the theme once.
With the default explicit movement enabled, only blank header space calls
BeginMove; clicking the tile must not move the window. The green outline must
match the actual native buttons at the requested DIP origin. Press R to reset
their position. Repeat after resize, show/hide, activation, HiDPI monitor changes,
native fullscreen entry/exit and failed/cancelled transitions. Fullscreen controls
keep the native layout; the custom preference resumes after returning. Check all
three native actions, hover tracking and accessibility after repositioning.

The user has verified the basic macOS Integrated appearance. The new input and
placement changes still need that native acceptance; Linux tests and Darwin
cross-compilation cannot validate AppKit dispatch or on-screen button hit areas.

Windows/macOS native interaction and button geometry remain pending real-device
validation; cross-compilation is not runtime validation. ControlsRect has no
dedicated event. Its unit tests cover client-relative conversion at 1x/2x.

Run the opt-in native transitions on another test desktop with:

~~~sh
GOUI_TEST_WINDOW_STATE=1 go test ./platform/test -run 'TestWindowState.*Transitions' -count=1 -v
~~~

## macOS None 的放大状态（2026-10-13）

None 创建不含 NSWindowStyleMaskResizable，现行 RequestState(Maximized) 不支持
原生 zoom。该类窗口的 isZoomed 可在初始小尺寸上返回 true，不能直接映射为 Maximized。
State 仅在有 Resizable mask 时采用 isZoomed；Normal 请求也只在有该能力时调用 Zoom。
隐藏、最小化、全屏的观察顺序保持不变，不用工作区几何或 GUI 补偿伪造 zoom。
真实 macOS 15.7.7 / arm64 / OpenGL / 1x 的旧误报、修正及缩放验收证据见
[DesignBorderBox](DesignBorderBox.md#macos-状态查询修正)，独立窗口 -auto 对刚显示的
Normal 状态作回归断言。Native/Integrated zoom 的契约没有改变。

## References

- [GTK native macOS controls](https://docs.gtk.org/gtk4/osx.html#native-window-controls)
- [GTK native-controls adapter source](https://github.com/GNOME/gtk/blob/4.18.6/gtk/gtkwindowbuttonsquartz.c)
- [GTK macOS content view](https://github.com/GNOME/gtk/blob/main/gdk/macos/GdkMacosView.c)
- [AppKit mouseDownCanMoveWindow](https://developer.apple.com/documentation/appkit/nsview/mousedowncanmovewindow)
- [Flutter title-bar guidance](https://docs.flutter.dev/ui/adaptive-responsive/idioms#title-bars)
- [Electron custom title bars and controls overlay](https://www.electronjs.org/docs/latest/tutorial/custom-title-bar)
- [Electron Windows caption button source](https://github.com/electron/electron/blob/main/shell/browser/ui/views/win_caption_button.cc)
- [Electron macOS native-button positioning](https://github.com/electron/electron/blob/main/shell/browser/ui/cocoa/window_buttons_proxy.mm)

## Pending native checks

- [ ] Verify Windows 11 frame, title and buttons under combinations of system and application appearance. Check macOS dark appearance and button placement after theme changes. Observe the rendered result independently of request acceptance.
- [ ] Exercise fullscreen transitions, restoration and button avoidance across displays with different DPI settings. See [popover placement](DesignSharedPopover.md#多屏呈现待验收) for the separate popup cases.
