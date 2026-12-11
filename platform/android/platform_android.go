// Package android implements the Android content-window platform.
package android

import (
	"fmt"

	"github.com/golang-gui/goui/core/geometry"
	native "github.com/golang-gui/goui/platform/android/libs/android"
	"github.com/golang-gui/goui/platform/common"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/graphics/opengl"
	"github.com/golang-gui/goui/platform/graphics/software"
	"github.com/golang-gui/goui/platform/internal/androidruntime"
	"github.com/golang-gui/goui/platform/typography"
	"github.com/golang-gui/goui/platform/typography/androidtext"
)

// Platform adopts the process's single Android content host. Its resources are
// used on the system UI thread; only startup and Run waiting use the Go entry thread.
type Platform struct {
	appID         string
	loop          *EventLoop
	window        *Window
	settings      *Settings
	destroyed     bool
	systemHosted  bool
	windowHandler func(common.Window) events.EventHandler
}

var instance *Platform

// NewPlatform prepares Android support on the attached startup thread.
// A matching native host and typography Dex component must be packaged in the
// APK. Repeated creation returns the same live platform for the same identity.
func NewPlatform(appID string) (*Platform, error) {
	if instance != nil {
		if instance.destroyed {
			return nil, common.ErrUnavailable
		}
		if instance.appID != appID {
			return nil, fmt.Errorf("android: platform already created with application ID %q", instance.appID)
		}
		return instance, nil
	}
	if _, err := androidruntime.Environment(); err != nil {
		return nil, err
	}
	instance = &Platform{appID: appID}
	return instance, nil
}

func (*Platform) Name() string { return "android" }

func (p *Platform) Destroy() {
	if p.destroyed {
		return
	}
	if p.settings != nil {
		p.settings.destroy()
	}
	p.destroyed = true
	p.windowHandler = nil
	androidApplication.onHostReady = nil
	if p.window != nil {
		p.window.Destroy()
	}
}

func (p *Platform) NewEventLoop() (common.EventLoop, error) {
	if p.destroyed {
		return nil, common.ErrUnavailable
	}
	if p.loop != nil {
		return nil, common.ErrUnsupported
	}
	loop, err := newEventLoop(&androidApplication.dispatcher)
	if err != nil {
		return nil, err
	}
	p.loop = loop
	return loop, nil
}

func (p *Platform) NewWindow(size geometry.Size, handler events.EventHandler, options common.WindowOptions) (common.Window, error) {
	if p.destroyed || p.loop == nil {
		return nil, common.ErrUnavailable
	}
	if p.systemHosted || p.window != nil || options.Chrome == common.WindowChromeIntegrated {
		return nil, common.ErrUnsupported
	}
	if err := common.ValidateWindowSize(size); err != nil {
		return nil, err
	}
	if err := options.Validate(); err != nil {
		return nil, err
	}
	if options.Transparent {
		return nil, common.ErrUnsupported
	}
	w, err := newWindow(p.loop, handler)
	if err != nil {
		return nil, err
	}
	p.window = w
	w.bind()
	return w, nil
}

// SetWindowHandler registers future system-host deliveries. The callback runs
// on the native UI thread and returns the host's event handler. Existing hosts
// retain their handler when this callback changes. See platform.WindowSource.
func (p *Platform) SetWindowHandler(handler func(common.Window) events.EventHandler) error {
	if p.destroyed || p.loop == nil {
		return common.ErrUnavailable
	}
	if !p.systemHosted {
		if handler == nil {
			return nil
		}
		if p.window != nil {
			return common.ErrUnsupported
		}
		p.systemHosted = true
	}
	p.windowHandler = handler
	p.loop.Post(func() {
		if !p.destroyed {
			androidApplication.onHostReady = func() { p.loop.Deliver(p.offerWindow) }
			p.offerWindow()
		}
	})
	return nil
}

func (p *Platform) offerWindow() {
	if p.destroyed || p.windowHandler == nil || androidApplication.activity == nil || (p.window != nil && !p.window.Destroyed()) {
		return
	}
	w, err := newWindow(p.loop, nil)
	if err != nil {
		panic(err)
	}
	p.window = w
	w.SetEventHandler(p.windowHandler(w))
	if !w.Destroyed() {
		w.visible.Store(true)
		w.bind()
	}
}

func (*Platform) NewTypography() (typography.Context, error) { return androidtext.NewContext() }

func (p *Platform) NewPainter(surface common.Surface) (graphics.Painter, error) {
	if p.destroyed || p.window == nil || p.window.Destroyed() || surface == nil || surface != p.window {
		return nil, common.ErrUnavailable
	}
	// Prefer GPU rendering automatically; explicit choices never change backend.
	switch common.GetPreferPainter() {
	case "":
		if painter, err := opengl.NewPainter(p.window); err == nil {
			return painter, nil
		}
		// EGL may have changed the target's buffer format before failing.
		// Restore the software format after the GPU resources are released.
		if p.window.SurfaceState().Ready {
			target, err := p.window.AcquireTarget()
			if err != nil {
				return nil, err
			}
			status := native.NativeWindowSetBuffersGeometry(target.NativeHandle(), 0, 0, native.WindowFormatRGBX8888)
			target.Release()
			if status != 0 {
				return nil, fmt.Errorf("android: restore software buffer format: %d", status)
			}
		}
		return software.NewPainter(surface)
	case "software":
		return software.NewPainter(surface)
	case "opengl":
		return opengl.NewPainter(p.window)
	default:
		return nil, common.ErrUnsupported
	}
}

func (*Platform) NewImage(width, height uint) (common.Image, error) {
	limit := uint(^uint(0) >> 1)
	if width == 0 || height == 0 || width > limit/4/height {
		return nil, fmt.Errorf("android: invalid image size %dx%d", width, height)
	}
	return graphics.MakeBitmap(0, 0, int(width), int(height), graphics.PixelFormatRGBA, nil), nil
}

// These services have not been integrated. GUI owns any documented fallback;
// the platform does not fabricate native capabilities or system settings.
func (*Platform) OpenURL(string) error  { return common.ErrUnsupported }
func (*Platform) OpenPath(string) error { return common.ErrUnsupported }
func (*Platform) NewPopup(common.Window, geometry.Size, events.EventHandler, common.PopupOptions) (common.Popup, error) {
	return nil, common.ErrUnsupported
}
func (*Platform) NewClipboard() (common.Clipboard, error) { return nil, common.ErrUnsupported }
func (*Platform) NewInputMethod(common.Window, common.InputMethodHandler) (common.InputMethod, error) {
	return nil, common.ErrUnsupported
}
func (*Platform) NewCursor(common.Surface) (common.Cursor, error) { return nil, common.ErrUnsupported }
func (*Platform) NewDragDrop(common.Surface) (common.DragDrop, error) {
	return nil, common.ErrUnsupported
}
func (*Platform) NewFileDialog() (common.FileDialog, error) { return nil, common.ErrUnsupported }
