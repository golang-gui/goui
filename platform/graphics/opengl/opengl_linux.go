//go:build !android

package opengl

import (
	"errors"
	"strings"

	"github.com/golang-gui/goui/platform/internal/xerrors"
	"github.com/golang-gui/goui/platform/linux/libs/glx"
	"github.com/golang-gui/goui/platform/linux/libs/xlib"
	"github.com/golang-gui/goui/platform/linux/libs/xrender"
)

func InitGLX(display xlib.Display) error {
	return platform.Init(display)
}

func ChooseGLXFBConfig(config FBConfig) (native glx.FBConfig, err error) {
	return chooseGLXFBConfig(config)
}

type glxNativeWindow interface {
	NativeWindow
	NativeFBConfig() glx.FBConfig
}

type glxContext struct {
	drawable     glx.Window
	resource     glx.Pbuffer
	handle       glx.Context
	window       NativeWindow
	native       xlib.Window // cleanup/error matching only; never an availability test
	lost         bool
	resourceLost bool
}

func (*glxContext) isGLXContext() {}

func newContext(win NativeWindow, share Context, _ Config) (_ Context, err error) {
	if platform.major < 1 || (platform.major == 1 && platform.minor < 3) {
		return nil, errors.New("GLX 1.3 or newer is required")
	}
	native, ok := win.(glxNativeWindow)
	if !ok {
		return nil, errors.New("native window does not provide a GLX FBConfig")
	}
	fbConfig := native.NativeFBConfig()
	if fbConfig == 0 {
		return nil, errors.New("native window has no GLX FBConfig")
	}
	if getGLXFBConfigAttrib(fbConfig, glx.GLX_DRAWABLE_TYPE)&glx.GLX_PBUFFER_BIT == 0 {
		return nil, errors.New("GLX FBConfig does not support a resource pbuffer")
	}

	var shareHandle glx.Context
	if share != nil {
		shareCtx, ok := share.(*glxContext)
		if !ok {
			return nil, errors.New("shared context is not a GLX context")
		}
		shareHandle = shareCtx.handle
	}

	if platform.ARB_create_context {
		// TODO: support `release` `version` or OpenGL ES
		attrs := []int32{
			glx.GLX_CONTEXT_PROFILE_MASK_ARB, glx.GLX_CONTEXT_CORE_PROFILE_BIT_ARB,
			0, 0,
		}
		ctx := glx.CreateContextAttribsARB(platform.display, fbConfig, shareHandle, true, attrs)
		if ctx == 0 {
			return nil, errors.New("create GLX context failed")
		}

		// A GLXWindow wraps the actual X11 surface. The window manager remains
		// the sole owner of its size; every frame redraws the current drawable
		// extent reported through ConfigureNotify.
		xWindow := xlib.Window(native.NativeHandle())
		if xWindow == 0 {
			glx.DestroyContext(platform.display, ctx)
			return nil, errors.New("native window is destroyed")
		}
		drawable := glx.CreateWindow(platform.display, fbConfig, xWindow)
		if drawable == 0 {
			glx.DestroyContext(platform.display, ctx)
			return nil, errors.New("create GLX window failed")
		}

		c := &glxContext{
			drawable: drawable,
			handle:   ctx,
			window:   win,
			native:   xWindow,
		}
		// Resource uploads and deletion must not bind the window before its
		// next frame: the window may be resized between those operations.
		// CreatePbuffer may report an asynchronous allocation error before the
		// first bind. Keep that request scoped as well as the later binding.
		resources := []xlib.ID{0, 0, xlib.ID(getGLXFBConfigAttrib(fbConfig, glx.GLX_FBCONFIG_ID))}
		trap := xerrors.Begin(platform.display, resources, &c.resourceLost,
			xlib.BadAlloc, xlib.BadMatch, xlib.BadValue, platform.errorBase+glx.BadFBConfig)
		c.resource = glx.CreatePbuffer(platform.display, fbConfig, []int32{
			glx.GLX_PBUFFER_WIDTH, 1, glx.GLX_PBUFFER_HEIGHT, 1, 0,
		})
		resources[1] = xlib.ID(c.resource)
		trap.End()
		if c.resource == 0 || c.resourceLost {
			c.Destroy()
			return nil, errors.New("create GLX resource pbuffer failed")
		}
		return c, nil
	}
	return nil, errors.New("can not create GLX context")
}

func (c *glxContext) Destroy() {
	if c.handle != 0 && glx.GetCurrentContext() == c.handle {
		_ = c.ClearCurrent()
	}
	if c.resource != 0 {
		trap := c.beginResourceCall()
		glx.DestroyPbuffer(platform.display, c.resource)
		trap.End()
		c.resource = 0
	}
	if c.drawable != 0 {
		trap := c.beginSurfaceCall()
		glx.DestroyWindow(platform.display, c.drawable)
		trap.End()
	}
	if c.handle != 0 {
		glx.DestroyContext(platform.display, c.handle)
	}
	c.drawable = 0
	c.handle = 0
	c.window = nil
	c.native = 0
}

func (c *glxContext) beginResourceCall() *xerrors.Trap {
	return xerrors.Begin(platform.display, []xlib.ID{xlib.ID(c.resource)}, &c.resourceLost,
		xlib.BadDrawable, platform.errorBase+glx.BadDrawable,
		platform.errorBase+glx.BadCurrentDrawable, platform.errorBase+glx.BadPbuffer)
}

func (c *glxContext) makeResourceCurrent() error {
	if c != nil && (c.lost || c.window != nil && c.window.NativeHandle() == 0) {
		return ErrSurfaceUnavailable
	}
	if c == nil || c.handle == 0 || c.resource == 0 || c.resourceLost {
		return errors.New("GLX resource target is unavailable")
	}
	trap := c.beginResourceCall()
	drawable := xlib.Drawable(c.resource)
	ok := glx.MakeContextCurrent(platform.display, drawable, drawable, c.handle)
	trap.End()
	if !ok || c.resourceLost {
		return errors.New("make GLX resource context current failed")
	}
	return nil
}

func (c *glxContext) beginSurfaceCall() *xerrors.Trap {
	return xerrors.Begin(platform.display, []xlib.ID{xlib.ID(c.drawable), xlib.ID(c.native)}, &c.lost,
		xlib.BadWindow, xlib.BadDrawable, platform.errorBase+glx.BadDrawable,
		platform.errorBase+glx.BadCurrentDrawable, platform.errorBase+glx.BadWindow)
}

func (c *glxContext) Name() string {
	return "GLX"
}

func (c *glxContext) MakeCurrent() error {
	if c != nil && (c.lost || c.window != nil && c.window.NativeHandle() == 0) {
		return ErrSurfaceUnavailable
	}
	if c == nil || c.drawable == 0 || c.handle == 0 {
		return errors.New("GLX context is destroyed")
	}
	drawable := xlib.Drawable(c.drawable)
	if glx.GetCurrentContext() == c.handle && glx.GetCurrentDisplay() == platform.display &&
		glx.GetCurrentDrawable() == drawable && glx.GetCurrentReadDrawable() == drawable {
		return nil
	}
	trap := c.beginSurfaceCall()
	ok := glx.MakeContextCurrent(platform.display, drawable, drawable, c.handle)
	trap.End()
	if c.lost {
		return ErrSurfaceUnavailable
	}
	if !ok {
		return errors.New("make GLX context current failed")
	}
	return nil
}

func (c *glxContext) ClearCurrent() error {
	trap := c.beginSurfaceCall()
	ok := glx.MakeContextCurrent(platform.display, 0, 0, 0)
	trap.End()
	if !ok {
		return errors.New("clear current GLX context failed")
	}
	return nil
}

func (c *glxContext) SwapBuffers() error {
	if c != nil && (c.lost || c.window != nil && c.window.NativeHandle() == 0) {
		return ErrSurfaceUnavailable
	}
	if c == nil || c.drawable == 0 {
		return errors.New("GLX drawable is destroyed")
	}
	trap := c.beginSurfaceCall()
	glx.SwapBuffers(platform.display, xlib.Drawable(c.drawable))
	trap.End()
	if c.lost {
		return ErrSurfaceUnavailable
	}
	return nil
}

func (c *glxContext) SwapInterval(v int) error {
	if platform.EXT_swap_control {
		glx.SwapIntervalEXT(platform.display, xlib.Drawable(c.drawable), v)
	} else if platform.MESA_swap_control {
		glx.SwapIntervalMESA(v)
	} else if platform.SGI_swap_control && v > 0 {
		glx.SwapIntervalSGI(v)
	}
	return nil
}

func (c *glxContext) GetProcAddress(name string) (proc uintptr, err error) {
	return glx.GetProcAddress(name)
}

func (c *glxContext) GetExtensions() string {
	return platform.Extensions
}

func chooseGLXFBConfig(desired FBConfig) (glx.FBConfig, error) {
	if !platform.init || platform.major < 1 || (platform.major == 1 && platform.minor < 3) {
		return 0, errors.New("GLX 1.3 or newer is required")
	}
	vendor := glx.GetClientString(platform.display, glx.GLX_VENDOR)
	trustWindowBit := vendor != "Chromium"

	nativeConfigs := glx.GetFBConfigs(platform.display, platform.display.DefaultScreen())
	if len(nativeConfigs) == 0 {
		return 0, errors.New("get GLXFBConfigs failed")
	}

	usableConfigs := make([]FBConfig, 0, len(nativeConfigs))
	for _, n := range nativeConfigs {

		if getGLXFBConfigAttrib(n, glx.GLX_RENDER_TYPE)&glx.GLX_RGBA_BIT == 0 {
			continue
		}
		if getGLXFBConfigAttrib(n, glx.GLX_DRAWABLE_TYPE)&glx.GLX_PBUFFER_BIT == 0 {
			continue
		}

		if getGLXFBConfigAttrib(n, glx.GLX_DRAWABLE_TYPE)&glx.GLX_WINDOW_BIT == 0 {
			if trustWindowBit {
				continue
			}
		}

		if doubleBuffer := getGLXFBConfigAttrib(n, glx.GLX_DOUBLEBUFFER) != 0; doubleBuffer != desired.DoubleBuffer {
			continue
		}

		if desired.Transparent {
			vi := glx.GetVisualFromFBConfig(platform.display, n)
			if vi == nil {
				continue
			}
			f := xrender.FindVisualFormat(platform.display, vi.Visual)
			argb := f != nil && f.Type == 1 && f.Depth == 32 &&
				f.Direct.Alpha == 24 && f.Direct.AlphaMask == 255 &&
				vi.Depth == 32 && vi.RedMask == 0xff0000 && vi.GreenMask == 0xff00 && vi.BlueMask == 0xff
			xlib.Free(vi)
			if !argb {
				continue
			}
		}

		var u FBConfig
		u.Handle = uintptr(n)

		u.RedBits = getGLXFBConfigAttrib(n, glx.GLX_RED_SIZE)
		u.GreenBits = getGLXFBConfigAttrib(n, glx.GLX_GREEN_SIZE)
		u.BlueBits = getGLXFBConfigAttrib(n, glx.GLX_BLUE_SIZE)
		u.AlphaBits = getGLXFBConfigAttrib(n, glx.GLX_ALPHA_SIZE)
		if desired.Transparent && u.AlphaBits < 8 {
			continue
		}
		u.Transparent = desired.Transparent

		u.DepthBits = getGLXFBConfigAttrib(n, glx.GLX_DEPTH_SIZE)
		u.StencilBits = getGLXFBConfigAttrib(n, glx.GLX_STENCIL_SIZE)

		u.AccumRedBits = getGLXFBConfigAttrib(n, glx.GLX_ACCUM_RED_SIZE)
		u.AccumGreenBits = getGLXFBConfigAttrib(n, glx.GLX_ACCUM_GREEN_SIZE)
		u.AccumBlueBits = getGLXFBConfigAttrib(n, glx.GLX_ACCUM_BLUE_SIZE)
		u.AccumAlphaBits = getGLXFBConfigAttrib(n, glx.GLX_ACCUM_ALPHA_SIZE)

		u.AuxBuffers = getGLXFBConfigAttrib(n, glx.GLX_AUX_BUFFERS)

		u.Stereo = getGLXFBConfigAttrib(n, glx.GLX_STEREO) != 0

		if platform.ARB_multisample {
			u.Samples = getGLXFBConfigAttrib(n, glx.GLX_SAMPLES)
		}

		if platform.ARB_framebuffer_sRGB || platform.EXT_framebuffer_sRGB {
			u.SRGB = getGLXFBConfigAttrib(n, glx.GLX_FRAMEBUFFER_SRGB_CAPABLE_ARB) != 0
		}

		usableConfigs = append(usableConfigs, u)
	}

	closest := ChooseFBConfig(desired.PixelFormat, usableConfigs)
	if closest != nil {
		return glx.FBConfig(closest.Handle), nil
	}

	return 0, errors.New("can not choose GLXFBConfig")
}

func getGLXFBConfigAttrib(config glx.FBConfig, attr int) (value int) {
	value, _ = glx.GetFBConfigAttrib(platform.display, config, attr)
	return
}

type glxPlatform struct {
	init      bool
	display   xlib.Display
	major     int
	minor     int
	errorBase uint8

	Extensions string

	SGI_swap_control               bool
	EXT_swap_control               bool
	MESA_swap_control              bool
	ARB_multisample                bool
	ARB_framebuffer_sRGB           bool
	EXT_framebuffer_sRGB           bool
	ARB_create_context             bool
	ARB_create_context_profile     bool
	ARB_create_context_robustness  bool
	EXT_create_context_es2_profile bool
	ARB_create_context_no_error    bool
	ARB_context_flush_control      bool
}

var platform glxPlatform

func (p *glxPlatform) Init(display xlib.Display) (err error) {
	if p.init {
		return nil
	}

	p.display = display

	if support, errorBase, _ := glx.QueryExtension(display); !support {
		return errors.New("GLX extension not found")
	} else {
		p.errorBase = uint8(errorBase)
	}

	if ok, major, minor := glx.QueryVersion(display); !ok {
		return errors.New("query GLX version failed")
	} else {
		p.major, p.minor = major, minor
	}

	p.Extensions = glx.QueryExtensionsString(p.display, p.display.DefaultScreen())
	p.loadExtensions()

	p.init = true
	return nil
}

func (p *glxPlatform) loadExtensions() {
	p.EXT_swap_control = strings.Contains(p.Extensions, "GLX_EXT_swap_control")
	p.SGI_swap_control = strings.Contains(p.Extensions, "GLX_SGI_swap_control")
	p.MESA_swap_control = strings.Contains(p.Extensions, "GLX_MESA_swap_control")
	p.ARB_multisample = strings.Contains(p.Extensions, "GLX_ARB_multisample")
	p.ARB_framebuffer_sRGB = strings.Contains(p.Extensions, "GLX_ARB_framebuffer_sRGB")
	p.EXT_framebuffer_sRGB = strings.Contains(p.Extensions, "GLX_EXT_framebuffer_sRGB")
	p.ARB_create_context = strings.Contains(p.Extensions, "GLX_ARB_create_context")
	p.ARB_create_context_robustness = strings.Contains(p.Extensions, "GLX_ARB_create_context_robustness")
	p.ARB_create_context_profile = strings.Contains(p.Extensions, "GLX_ARB_create_context_profile")
	p.EXT_create_context_es2_profile = strings.Contains(p.Extensions, "GLX_EXT_create_context_es2_profile")
	p.ARB_create_context_no_error = strings.Contains(p.Extensions, "GLX_ARB_create_context_no_error")
	p.ARB_context_flush_control = strings.Contains(p.Extensions, "GLX_ARB_context_flush_control")
}
