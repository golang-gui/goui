package ui

import (
	"slices"

	"github.com/golang-gui/goui/core/bits"
	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/optional"
	"github.com/golang-gui/goui/gui"
)

// WindowView describes one top-level window.
type WindowView struct {
	shortcuts      []*ShortcutDecl
	commands       []*CommandDecl
	options        gui.WindowOptions
	appearance     optional.Optional[WindowAppearanceMode]
	id             string
	title          string
	content        View
	onCloseRequest func(*bool)
	onDestroy      func()
	onAfterPaint   func(gui.Painter, geometry.Rectangle)
	minWidth       float32
	minHeight      float32 // explicit window minimum hint in DIP; absent axes resolve to zero
	fields         bits.Bitmap[uint64]
}

type (
	WindowChromeMode     = gui.WindowChromeMode
	WindowAppearanceMode = gui.WindowAppearanceMode
)

const (
	WindowChromeNative     = gui.WindowChromeNative
	WindowChromeIntegrated = gui.WindowChromeIntegrated
	WindowChromeNone       = gui.WindowChromeNone

	WindowAppearanceSystem = gui.WindowAppearanceSystem
	WindowAppearanceLight  = gui.WindowAppearanceLight
	WindowAppearanceDark   = gui.WindowAppearanceDark
)

// Window creates a top-level window view with a stable identity.
func Window(id string) WindowView {
	return WindowView{
		id:    id,
		title: id,
	}
}

func (w WindowView) rootView() {}

// Title sets the native window title.
func (w WindowView) Title(title string) WindowView {
	w.title = title
	return w
}

// Size sets the preferred initial client-area size in DIP for every Chrome. Layout
// uses the actual client size reported by the window. Size and Chrome are
// creation-only; changing them for a mounted window ID returns an error. They
// do not force the window size on ordinary declarative rebuilds.
func (w WindowView) Size(width, height float32) WindowView {
	w.options.Size = geometry.Size{Width: width, Height: height}
	return w
}

// Chrome sets a creation-time GUI decoration preference. It does not insert
// a HeaderBar. Integrated owns its controls independently of application content;
// unsupported Integrated falls back to Native.
func (w WindowView) Chrome(chrome WindowChromeMode) WindowView {
	w.options.Chrome = chrome
	return w
}

// PopoverPresentation sets the creation-only default for Auto popovers.
// Auto and Native prefer a native popup, with an Overlay fallback when native
// resource creation is unsupported or unavailable.
func (w WindowView) PopoverPresentation(mode PopoverPresentation) WindowView {
	w.options.PopoverPresentation = mode
	return w
}

// Appearance requests a native window appearance before first Show and on
// updates of this window ID. Removing the declaration restores System. An
// undeclared window keeps its native default. Unsupported hosts keep their
// native appearance. Use StyleSheet separately to style the GOUI content.
func (w WindowView) Appearance(mode WindowAppearanceMode) WindowView {
	w.appearance = optional.Value(mode)
	return w
}

// SkipTaskbar sets a creation-only preference to omit this window's taskbar
// entry. It does not change Chrome, activation, ownership or placement. Windows
// also excludes Alt+Tab; X11 depends on the WM. macOS keeps the app's Dock icon.
func (w WindowView) SkipTaskbar(skip bool) WindowView {
	w.options.SkipTaskbar = skip
	return w
}

// NoKeepRunning excludes this window from keeping the application running.
// The default is false. Excluded windows remain application-owned and are
// destroyed during shutdown. This is creation-only; use a new window ID to
// change it. The GUI application owns the automatic-exit policy.
func (w WindowView) NoKeepRunning(exclude bool) WindowView {
	w.options.NoKeepRunning = exclude
	return w
}

// Center requests initial client-area centering in the window's work area.
// It is creation-only, using the initial Size, and never reapplied on rebuild
// or Show. False preserves platform defaults; a later SetPosition overrides it.
func (w WindowView) Center(center bool) WindowView {
	w.options.Center = center
	return w
}

// Transparent requests an alpha-enabled native surface at creation. It does
// not select a background style or infer an input region from transparent pixels.
func (w WindowView) Transparent(transparent bool) WindowView {
	w.options.Transparent = transparent
	return w
}

// OnAfterPaint draws after the window content and decorations, before presentation.
// Painter is borrowed synchronously; see gui.Root.ConnectAfterPaint. Rebuilds
// replace the callback without reconnecting it or retaining previous captures.
// No new callback starts after Quit or window destruction begins. A callback
// already running may finish; destruction callbacks and resource cleanup still run.
func (w WindowView) OnAfterPaint(fn func(gui.Painter, geometry.Rectangle)) WindowView {
	w.onAfterPaint = fn
	return w
}

// Content sets the root widget view for the window.
func (w WindowView) Content(content View) WindowView {
	w.content = content
	return w
}

// Commands declares operations in this window's default command scope. The
// content and Window.Shortcuts share that scope. Descendant CommandScopes can
// shadow these IDs locally; window bindings never search descendant scopes.
func (w WindowView) Commands(commands ...*CommandDecl) WindowView {
	w.commands = slices.Clone(commands)
	return w
}

// OnCloseRequest sets the handler called before a close request is accepted.
func (w WindowView) OnCloseRequest(fn func(allow *bool)) WindowView {
	w.onCloseRequest = fn
	return w
}

// OnDestroy sets the handler called when the underlying window is destroyed.
func (w WindowView) OnDestroy(fn func()) WindowView {
	w.onDestroy = fn
	return w
}

// MinWidth declares the desktop window's minimum width hint in DIP, using the
// same client-area convention as Size. This does not replace Widget layout
// constraints or add space for a HeaderBar. Like the widget-level viewBase,
// declared axes are merged on each rebuild; an axis without a declaration
// has no application constraint. Content measurement does not supply a hint;
// zero clears a previous declaration while preserving native system limits.
func (w WindowView) MinWidth(v float32) WindowView {
	w.minWidth = v
	w.fields.Set(viewMinWidth, true)
	return w
}

// MinHeight declares the desktop window's minimum height hint in DIP. See
// MinWidth for the merge semantics.
func (w WindowView) MinHeight(v float32) WindowView {
	w.minHeight = v
	w.fields.Set(viewMinHeight, true)
	return w
}

// MinSize declares both axes of the desktop window's minimum size hint in DIP,
// setting the same bits MinWidth and MinHeight would set individually.
func (w WindowView) MinSize(width, height float32) WindowView {
	w.minWidth = width
	w.minHeight = height
	w.fields.Set(viewMinWidth, true)
	w.fields.Set(viewMinHeight, true)
	return w
}

// mergedMinSize resolves the per-axis declarations into one size. Absent axes
// fall back to zero (unbounded): a window has no private minimum to snapshot,
// so "undeclared" simply means unconstrained on that axis.
func (w WindowView) mergedMinSize() geometry.Size {
	var s geometry.Size
	if w.fields.Check(viewMinWidth) {
		s.Width = w.minWidth
	}
	if w.fields.Check(viewMinHeight) {
		s.Height = w.minHeight
	}
	return s
}
