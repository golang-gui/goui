<p align="center">
  <img src="doc/logo/goui-logo.svg" width="400" alt="GOUI">
</p>

<h1 align="center">Build lightweight, modern desktop apps in Go—no GCC required</h1>

<p align="center">
  <a href="doc/README_CN.md">中文</a>
</p>

GOUI is a native GUI framework written entirely in Go. Build both your interface and application logic in Go, without a browser engine or a C/C++ build toolchain.

The current version provides the foundations and controls needed for small desktop applications; public APIs are still evolving.

GOUI is currently in `v0.x`; API and behavior changes may require migration even
between iteration releases. Version scope, compatibility and maintenance are defined
in the [release policy](doc/Release.md#1-版本与发布范围).

## Related projects

| Project | Purpose |
| --- | --- |
| [goui-sourceview](https://github.com/golang-gui/goui-sourceview) | Code editor extension with syntax highlighting, completion, bracket matching, and find/replace. |
| [applesdk](https://github.com/golang-gui/applesdk) | Pure Go macOS SDK bindings for services including StoreKit, iCloud, and CloudKit. |

## Build with an AI coding assistant

The [GOUI application development Skill](skills/goui-app/SKILL.md) guides your AI through
GOUI APIs, state, layout, styles, resources, building, and debugging. To install it, tell your AI:

> Install the GOUI application development skill following https://github.com/golang-gui/goui/blob/main/skills/INSTALL.md.

The AI follows the [installation instructions](skills/INSTALL.md) using its tool's native
skill mechanism. Tools without Skill support can read the guide directly, but this is not a native installation.

## Examples

macOS — light appearance, English · Music player

<img src="doc/images/music.png" alt="GOUI Music on macOS: light music player with a spinning record, an album-tinted background, a spectrum and a playlist">

Linux / X11 — dark appearance, English · System monitor

<img src="doc/images/monitor.png" alt="GOUI Monitor on Linux/X11: dark system monitor with a CPU ring, history charts, network rates and a process table">

Windows — light appearance, Chinese · Messaging client

<img src="doc/images/chat.png" alt="GOUI Chat on Windows: light messaging client with a conversation list, message bubbles and a composer">

To run the current source from the repository root:

```sh
CGO_ENABLED=0 go run ./example/music
CGO_ENABLED=0 go run ./example/monitor
CGO_ENABLED=0 go run ./example/chat
```

## Try the demo

Windows — Direct2D, dark appearance, English · Graphics and animation

<img src="doc/images/demo.png" alt="GOUI Demo on Windows: English graphics and animation page in dark appearance, including window chrome">

The [demo](example/demo) is the widget gallery. It brings together controls, text editing, layouts, data views, detachable
tabs, overlays, graphics, animations, and system integration. Switch between light/dark appearances, accent colors, and eight UI languages.

Demo **0.8.4 / build 1** is available, with direct DrawingArea painting,
continuous icon-size animation and a clearer Diagnostic HUD. See the
[v0.8.4 notes and migration guide](doc/ReleaseV084.md) and the
[demo guide](example/demo/README.md).

| Platform | Demo download |
| --- | --- |
| Windows x64 | [Download EXE](https://github.com/golang-gui/goui/releases/download/v0.8.4/goui-demo-v0.8.4-windows-amd64.exe) |
| macOS Apple Silicon | [Download .app ZIP](https://github.com/golang-gui/goui/releases/download/v0.8.4/goui-demo-v0.8.4-darwin-arm64.zip) |
| Linux x64 / X11 | [Download executable](https://github.com/golang-gui/goui/releases/download/v0.8.4/goui-demo-v0.8.4-linux-amd64) |

The downloads above are Demo **0.8.4 / build 1**. See the [release notes](https://github.com/golang-gui/goui/releases/tag/v0.8.4) and its BUILD-INFO.md / SHA256SUMS attachments for provenance and validation scope.

On Linux, run `chmod +x goui-demo-v0.8.4-linux-amd64` before launching it.
On macOS, extract and open `GOUI Demo.app`; the bundle is Developer ID signed and Apple-notarized.

## Why GOUI?

- **No cgo, no GCC.** Build desktop applications with `CGO_ENABLED=0` using the Go toolchain, including cross-compilation for supported targets. Native APIs are bound at runtime; building your desktop application does not require a C/C++ compiler.
- **One binary, one app.** Embed icons and other assets with Go's `embed` package. Windows executables and Linux binaries can run directly; macOS can wrap the executable in an `.app` for application identity, icons, and signing.
- **Modern appearance, native integration.** A consistent Modern stylesheet with light/dark modes and accent colors, paired with native window chrome, fonts, text layout, IME, clipboard, and file dialogs.
- **AI-friendly.** Semantic snapshots describe the widget tree. The `gui/dev` adapter supports inspecting windows and popovers, dispatching input, and committing text for debugging and AI automation.

### Standing on the shoulders of giants

GOUI learns from mature frameworks rather than inventing every mechanism:

[GTK4](https://docs.gtk.org/gtk4/) for widgets and event controllers, [Flutter](https://docs.flutter.dev/ui/layout/constraints) for constraint-based layout, [Qt](https://doc.qt.io/) and [Avalonia](https://docs.avaloniaui.net/) for desktop integration, and [SwiftUI](https://developer.apple.com/documentation/swiftui) for declarative composition. The result remains Go-shaped, not an imitation of any one framework.

Rendering builds on native Direct2D/DirectWrite, Core Text, and Pango/Cairo, alongside the project's [NanoVG Go fork](https://github.com/golang-gui/nanovgo). SVG support uses the project's [oksvg fork](https://github.com/golang-gui/oksvg). GOUI keeps these foundations behind clear platform, widget, and declarative layers.

## Size and memory

GOUI is a lightweight native GUI framework. Actual executable size and runtime memory usage depend on the application and rendering backend.

### Executable size

Historical reference measurements, built with Go 1.25.8, `CGO_ENABLED=0`, `-trimpath`, and `-ldflags="-s -w"`, with `-H=windowsgui` also set on Windows. Current builds may differ.

| Target | Minimal app | Demo |
| --- | ---: | ---: |
| Windows amd64 | 6.02 MiB | 11.01 MiB |
| macOS arm64 | 6.05 MiB | 10.54 MiB |
| Linux amd64 | 6.51 MiB | 11.79 MiB |

The full demo includes its logo, SVG icons, eight-language resources, and nine feature pages. Windows includes generated icon and version resources; `.app` metadata, installer/archive overhead, and system libraries are not included.

### Process memory usage

| Application | RSS | PSS |
| --- | ---: | ---: |
| Minimal app | 58.8 MiB | 28.6 MiB |
| Demo | 78.5 MiB | 46.2 MiB |

Reference runtime figures on Linux: RSS includes resident shared-library pages, while PSS apportions shared pages between processes. Results on other platforms may differ.

## What you can build with today

| Area | Supported capabilities |
| --- | --- |
| Declarative UI | State and property bindings, local dependency tracking and subtree updates, composed views, common view modifiers, and custom Widgets/Views. |
| Controls | Buttons and connected button groups, images/icons, check/radio/toggle buttons and groups, switches, dropdowns, composable settings/action ListRows with connected row groups, and linear/circular progress indicators. |
| Text | Formatted and selectable Labels; Unicode single-line/multiline editing, native window IME, word and triple-click logical-line selection with dragging, clipboard, undo/redo, placeholders, configurable obscuring, brief last-grapheme reveal, and composable input filters. |
| Layout | Constraint-based horizontal/vertical boxes, wrapping, fixed positioning, baseline alignment, per-edge padding, scrolling, split views, overlays, layout-aware subtree zoom, and optional geometric safe-area insets. |
| Data views | Virtualized lists and paged list/table/tree loading; trees with viewport-sized rows, local row styles and continuous selection backgrounds; tables with editable cells, independent stretch/shrink allocation, stable manual sizing, sorting, owned style parts, and separate cell, scrollbar-outline and viewport borders. |
| Tabbed workspaces | Close requests and context menus, drag reordering, shrinking and overflow scrolling, cross-window transfer, and detaching into new windows. |
| Menus and overlays | Adaptive menu bars (macOS system menus or in-window presentation), menu buttons, coordinated groups and cascading submenus, shared Commands with live availability and independent shortcut-text columns, context menus, popovers, tooltips, modal input boundaries, in-window Dialogs, and Toasts. |
| Input | Shortcuts, Tab navigation and keyboard focus hints, typed controller callbacks with immediate consecutive-press counts, touch and multi-touch transforms, gesture competition, continuous scrolling and touch inertia, and drag and drop within and across applications. |
| Graphics and appearance | Software/OpenGL/Direct2D backends, HiDPI, transforms, clipping and path erasure, transparency, independent corner radii, selective borders with a uniform width and color, box shadows, SVG and style-aware icons, custom painting, direct DrawingArea painting, and offscreen widget rendering. |
| Themes and localization | Basic fallback and Modern themes, light/dark modes, accent and semantic colors, style scopes, system settings, localization resources, and built-in text in eight languages. |
| Windows and system integration | Native/integrated/custom chrome, HeaderBar and window controls, transparent windows, positioning/initial centering, native appearance requests, taskbar preferences, file dialogs and access credentials, multi-format clipboard, and opening URLs/files. |
| Timing and developer tools | GUI-thread timers, frame-driven animation with custom interpolation/curves, drawable checks and clipping-based paint culling, semantic snapshots and input automation, opt-in CPU-frame/resource diagnostics and FPS HUD, standard Go execution tracing, and build/package tools. |

Core controls live in `gui`, with declarative bindings in `ui`. Additional controls live in
`widgets`, with their declarative bindings in `widgets/ui`.

### v0.8.4 highlights

- **Pixel snapping:** explicit Auto/None/Prefer modes, process-wide `GOUI_PIXEL_SNAP=auto|custom|none`, and local Icon/Image policies. Layout, scrolling and animation keep continuous DIP geometry.
- **Custom painting:** DrawingArea uses the current Widget Painter directly; applications own any caching. Rendering fixes cover viewport placement, nested clips, text origins and Direct2D curves.
- **Layout:** Zoom applies consistent subtree scaling to layout, painting, input and semantic bounds. ContentBox offers selected-edge mobile safe-area insets; virtual-list sizing is corrected and redundant SplitView measurement is reduced.
- **Text and diagnostics:** Label rounds desired text dimensions up to whole DIP while retaining continuous allocations; the Diagnostic HUD shows FPS first with aligned labels and values.

Demo **0.8.4 / build 1** retains nine pages and eight languages. Review the
[v0.8.4 migration guide](doc/ReleaseV084.md), especially for DrawingArea and custom
Painter implementations. Mobile support remains experimental; mobile Popover,
Back input and complete native IME support are outside this release's scope.

For **v0.9.0**, logical DIP and shared geometry are planned to migrate directly
from float32 to **float64**, changing public numeric API types. v0.8.4 still uses
float32; see the [migration plan](doc/HiDPI.md#float64-dip-v090).

## Quick start

Requires **Go 1.24 or newer** and a supported desktop environment. Create a module and add GOUI:

```sh
mkdir hello-goui
cd hello-goui
go mod init example.com/hello-goui
go get github.com/golang-gui/goui@latest
```

Save as `main.go`:

```go
package main

import (
    "fmt"
    "log"

    "github.com/golang-gui/goui/theme/modern"
    "github.com/golang-gui/goui/ui"
)

func counterText(count *ui.State[int]) ui.View {
    return ui.Build(func() ui.View {
        return ui.Label(fmt.Sprintf("Clicked %d times", count.Get()))
    })
}

func main() {
    count := ui.MakeState(0)
    err := ui.Run("com.example.Hello", func(app ui.App) ui.RootView {
        return ui.Root().
            StyleSheet(modern.FromSettings(app.Settings())). // Use the Modern theme
            Windows(
                ui.Window("main").
                    Title("Hello GOUI").
                    Size(480, 240).
                    Content(
                        ui.VBox(
                            ui.Modify(counterText(&count)).MainWeight(1),
                            ui.Button("Click me").OnClick(func() {
                                // Prefer Update to count.Set(count.Get() + 1):
                                count.Update(func(old int) int {
                                    return old + 1
                                })
                            }),
                        ).Spacing(12).Padding(20),
                    ),
            )
    })
    if err != nil {
        log.Fatal(err)
    }
}
```

Build and run on your current platform:

```sh
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o hello-goui .
./hello-goui
```

On Windows PowerShell, use `$env:CGO_ENABLED='0'`, then run:

`go build -trimpath -ldflags="-s -w -H=windowsgui" -o hello-goui.exe .`.

Views are ordinary Go values. `ui.Build` automatically tracks `State.Get()` reads during its synchronous build; changes rebuild that subtree. Keep state outside repeatedly built views, as `count` is here. Use `ui.Modify` to apply common modifiers to a function's `ui.View` result without adding a widget or layout boundary. Individual properties can use bindings such as `BindText(&state)`; `App.RequestUpdate` explicitly rebuilds the application. System settings changes also rebuild this example, updating its Modern stylesheet.

## Platforms and dependencies

The desktop application targets are:

| Platform / current release target | Window system | Drawing backends | Text layout |
| --- | --- | --- | --- |
| Windows / amd64 | Win32 | Direct2D, OpenGL, Software | DirectWrite |
| macOS / arm64 | AppKit | OpenGL, Software | Core Text |
| Linux / amd64 | X11 | OpenGL, Software | Pango / Cairo |

On Windows and macOS, native frameworks are supplied by the operating system. On Linux, the current backend needs an X11 display server (Wayland sessions need XWayland). Runtime libraries include X11/Xext/Xrender/Xrandr/Xcursor, GL/GLX, GLib/GIO, Fontconfig, and Pango/Cairo.
Appearance settings use XSETTINGS; GTK supplies theme accent colors and native file dialogs. Linux Integrated decoration needs a compositor; otherwise GOUI automatically falls back to native decoration.

You can select a drawing backend with `GOUI_PLAT_PAINTER=software` or `opengl`; Windows also accepts `direct2d`. See the [demo guide](example/demo/README.md) for platform details.

For offscreen text, [GoText](doc/DesignGoText.md) provides two independent contexts. `gotext.NewIsolatedContext()` uses the embedded Go Regular font and fonts you add with `AddFont`. `gotext.NewSystemContext(lang)` also looks up system fonts and accepts a BCP 47 language preference. Both leave the window’s native text backend unchanged.

### Build and package

Ordinary `go build` is sufficient to build an application. The optional [`cmd/goui`](cmd/goui/README.md) tool handles platform resources and packaging from `goui.toml`: Windows icon/version resources, macOS Info.plist/ICNS/`.app` and explicit signing, and Linux desktop/icon resources.
These steps do not require GCC. macOS signing can use portable PKCS#12 credentials and the Notary API, or the existing macOS keychain and Apple tools.

For example, build the demo and its platform resources:

```sh
CGO_ENABLED=0 go run ./cmd/goui build -config example/demo/goui.toml -ldflags="-s -w"
```

### Mobile support

Android and iOS support is in development. The source includes native hosts, rendering,
typography, application builds, basic touch and transform gestures, scrolling and system settings.
OpenGL ES is the default, with Software available explicitly or as an initialization fallback.
Native IME, selection handles and safe-area integration remain in progress; this is not a claim
of complete mobile text editing. Desktop applications remain the current focus.

## Environment variables

These are usually unnecessary. Set them before launching the application for startup configuration, debugging, or compatibility checks. Restart the application after changing them; they are not runtime switching interfaces.

| Variable | Purpose and values | Default behavior |
| --- | --- | --- |
| `GOUI_PLAT_SCALE` | Overrides the logical-unit-to-physical-pixel scale; fractional values such as `1`, `1.5`, and `2` are supported | Uses the platform's system scale; an unset, unparseable, or non-positive value does not override it |
| `GOUI_PLAT_PAINTER` | Selects a drawing backend: `opengl`, `software`; Windows also accepts `direct2d` | Uses the platform's default backend and initialization fallback policy |

`GOUI_PLAT_SCALE=2` means 1 DIP maps to 2 physical pixels. It does not change the operating system's display settings or replace HiDPI testing on real devices.

Applications may set `GOUI_PLAT_SCALE` in startup code before creating the application and native resources.
Windows, macOS and mobile hosts capture the override when their Window is created; owned popups reuse it.
Later environment changes affect new windows. Without an override, native DPI and backing-scale changes remain active.
Linux/X11 retains its display-wide startup scale snapshot.

Backend names are lowercase. An unset or unrecognized name uses the default:

- **Windows:** Direct2D by default, falling back to OpenGL and then Software if initialization fails.

  Specifying `direct2d` follows the same sequence; explicitly selecting `opengl` does not fall back and returns an error if initialization fails.

- **Linux / macOS:** OpenGL by default, falling back to Software if initialization fails. Specifying `opengl` follows the same policy.

- Specifying `software` selects software rendering directly. These fallbacks occur during backend initialization, not automatically while the app is running.

Linux / X11 also recognizes these compatibility variables:

| Variable | Purpose |
| --- | --- |
| `GDK_SCALE` | Sets a scale such as `1` or `2`; precedence is `GOUI_PLAT_SCALE` > `GDK_SCALE` > desktop DPI settings |
| `XCURSOR_THEME` | Selects an installed cursor theme, overriding the desktop cursor theme setting |
| `XCURSOR_SIZE` | Sets the cursor size in positive integer pixels, such as `24` or `32`, overriding the desktop cursor size setting |

For example, launch the software-rendered demo at 2x from the repository root using Bash:

```sh
CGO_ENABLED=0 GOUI_PLAT_PAINTER=software GOUI_PLAT_SCALE=2 go run ./example/demo
```

Windows PowerShell:

```powershell
$env:CGO_ENABLED = '0'
$env:GOUI_PLAT_PAINTER = 'direct2d'
$env:GOUI_PLAT_SCALE = '1.5'
go run ./example/demo
```

Variables in the Bash example apply only to that command; those in the PowerShell example remain set in the current terminal session.
To restore automatic selection, remove the relevant variables and restart the application. For example, in PowerShell:
`Remove-Item Env:GOUI_PLAT_PAINTER, Env:GOUI_PLAT_SCALE -ErrorAction SilentlyContinue`.

### Optional development tools

`GOUI_DEV_ADDR` is the listening address for the [`gui/dev`](gui/dev) development adapter, not a platform rendering setting.
First add `import _ "github.com/golang-gui/goui/gui/dev"` to the application, then set the variable to enable the service.
It does not start unless the package is imported and the variable is set. For an application that already imports the package:

```sh
GOUI_DEV_ADDR=127.0.0.1:8888 ./your-app
```

The service provides semantic snapshots, input event dispatch, and text submission. Use it only for local development; enabling it in production is not recommended.

The separate [`gui/diagnostics`](gui/diagnostics) package offers explicitly controlled CPU-frame
and resource captures without a development server. The dev adapter also exposes
`/goui/dev/diagnostics` for starting, reading, and stopping a capture; reading alone never enables it.

A capture can also show a click-through FPS HUD. Without a capture, standard Go
`runtime/trace` still records `goui.frame` tasks and layout/paint phases when tracing is explicitly
enabled. The demo provides `-trace <file>`; close it normally, then run `go tool trace <file>`.
For CPU and allocation profiling, use Go's standard `pprof` tools. GOUI does not automatically
start a profiler, HTTP server, or continuous redraw loop.

## A small, layered design

```text
ui        Declarative views and explicit update coordination
gui       Widgets, layout, painting, events, focus, signals, and snapshots
platform  Native windows, event loops, input, drawing, and typography
```

Use only the layers you need. `animation`, `layout`, `style`, `icon`, and `mlang` provide focused capabilities; `gui/dev` is an opt-in debugging adapter. GOUI aims to be a practical GUI toolkit, not a browser or an all-purpose platform SDK.

## Roadmap

- Add mobile text input and screen safe-area support, and improve the touch experience.
- Support more architectures, window systems, and rendering backends.
- Add more purpose-built controls and reusable application components.
- Keep optimizing performance and memory use.

## License and acknowledgements

GOUI is [MIT licensed](LICENSE). Dependencies retain their own licenses.

The [logo](doc/logo/goui-mark.svg) retains attribution to the Go gopher by Renee French (CC BY 4.0).

## Star History

[![Star History Chart](https://api.star-history.com/chart?repos=golang-gui/goui&type=date&legend=bottom-right)](https://www.star-history.com/?repos=golang-gui%2Fgoui&type=date&legend=bottom-right)