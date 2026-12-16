package glx

import (
	"runtime"

	"github.com/goexlib/cgo"
	"github.com/golang-gui/goui/platform/linux/libs/xlib"
)

var (
	libgl = cgo.NewLazyLibrary("libGL.so.1")

	glXGetFBConfigs = libgl.NewSymbol("glXGetFBConfigs")

	glXGetCurrentContext      = libgl.NewSymbol("glXGetCurrentContext")
	glXGetCurrentDrawable     = libgl.NewSymbol("glXGetCurrentDrawable")
	glXGetCurrentReadDrawable = libgl.NewSymbol("glXGetCurrentReadDrawable")

	glXGetCurrentDisplay     = libgl.NewSymbol("glXGetCurrentDisplay")
	glXGetFBConfigAttrib     = libgl.NewSymbol("glXGetFBConfigAttrib")
	glXGetClientString       = libgl.NewSymbol("glXGetClientString")
	glXQueryExtension        = libgl.NewSymbol("glXQueryExtension")
	glXQueryVersion          = libgl.NewSymbol("glXQueryVersion")
	glXDestroyContext        = libgl.NewSymbol("glXDestroyContext")
	glXMakeCurrent           = libgl.NewSymbol("glXMakeCurrent")
	glXMakeContextCurrent    = libgl.NewSymbol("glXMakeContextCurrent")
	glXSwapBuffers           = libgl.NewSymbol("glXSwapBuffers")
	glXQueryExtensionsString = libgl.NewSymbol("glXQueryExtensionsString")
	glXCreateNewContext      = libgl.NewSymbol("glXCreateNewContext")
	glXCreateWindow          = libgl.NewSymbol("glXCreateWindow")
	glXDestroyWindow         = libgl.NewSymbol("glXDestroyWindow")
	glXCreatePbuffer         = libgl.NewSymbol("glXCreatePbuffer")
	glXDestroyPbuffer        = libgl.NewSymbol("glXDestroyPbuffer")
	glXGetVisualFromFBConfig = libgl.NewSymbol("glXGetVisualFromFBConfig")
	glXGetProcAddress        = libgl.NewSymbol("glXGetProcAddress")
	glXGetProcAddressARB     = libgl.NewSymbol("glXGetProcAddressARB")

	glXSwapIntervalEXT         cgo.Symbol
	glXSwapIntervalSGI         cgo.Symbol
	glXSwapIntervalMESA        cgo.Symbol
	glXCreateContextAttribsARB cgo.Symbol
)

func init() {
	glXSwapIntervalEXT = getProcAddress("glXSwapIntervalEXT")
	glXSwapIntervalSGI = getProcAddress("glXSwapIntervalSGI")
	glXSwapIntervalMESA = getProcAddress("glXSwapIntervalMESA")
	glXCreateContextAttribsARB = getProcAddress("glXCreateContextAttribsARB")
}

// GetCurrentDisplay returns the display of the calling thread's current GLX context.
func GetCurrentDisplay() xlib.Display {
	return cgo.CallRet[xlib.Display](glXGetCurrentDisplay.Addr())
}

func GetCurrentContext() Context { return cgo.CallRet[Context](glXGetCurrentContext.Addr()) }
func GetCurrentDrawable() xlib.Drawable {
	return cgo.CallRet[xlib.Drawable](glXGetCurrentDrawable.Addr())
}
func GetCurrentReadDrawable() xlib.Drawable {
	return cgo.CallRet[xlib.Drawable](glXGetCurrentReadDrawable.Addr())
}

func GetFBConfigs(display xlib.Display, screen int) []FBConfig {
	//FBConfig*(Display dpy, int screen, int* count)
	var count int32
	configs := cgo.CallRet[*FBConfig](glXGetFBConfigs.Addr(), display, int32(screen), &count)
	if configs != nil {
		return cgo.GoSliceN[FBConfig](cgo.Pointer(configs), int(count))
	}
	return nil
}

func GetFBConfigAttrib(display xlib.Display, config FBConfig, attr int) (value int, ok bool) {
	//int(Display dpy, FBConfig config, int attr, int* value)
	var nativeValue int32
	ret := cgo.CallRet[int32](glXGetFBConfigAttrib.Addr(), display, config, int32(attr), &nativeValue)
	return int(nativeValue), ret == 0
}

func GetClientString(display xlib.Display, name int) string {
	//const char*(Display dpy, int name)
	ret := cgo.CallRet[cgo.Pointer](glXGetClientString.Addr(), display, int32(name))
	if ret != nil {
		return cgo.GoString(ret)
	}
	return ""
}

func QueryExtension(display xlib.Display) (support bool, errorBase, eventBase int) {
	//int(Display dpy, int* errorBase, int* eventBase)
	var nativeErrorBase, nativeEventBase int32
	ret := cgo.CallRet[int32](glXQueryExtension.Addr(), display, &nativeErrorBase, &nativeEventBase)
	return ret != 0, int(nativeErrorBase), int(nativeEventBase)
}

func QueryVersion(display xlib.Display) (ok bool, major, minor int) {
	//bool(Display dpy, int* major, int* minor)
	var nativeMajor, nativeMinor int32
	ret := cgo.CallRet[int32](glXQueryVersion.Addr(), display, &nativeMajor, &nativeMinor)
	return ret != 0, int(nativeMajor), int(nativeMinor)
}

func DestroyContext(display xlib.Display, ctx Context) {
	//void(Display dpy, Context ctx)
	glXDestroyContext.CallRaw(uintptr(display), uintptr(ctx))
}

func MakeCurrent(display xlib.Display, drawable xlib.Drawable, ctx Context) bool {
	//bool(Display dpy, Drawable d, Context ctx)
	ret, _, _ := glXMakeCurrent.CallRaw(uintptr(display), uintptr(drawable), uintptr(ctx))
	return ret != 0
}

func MakeContextCurrent(display xlib.Display, draw, read xlib.Drawable, ctx Context) bool {
	//bool(Display dpy, GLXDrawable draw, GLXDrawable read, GLXContext ctx)
	ret, _, _ := glXMakeContextCurrent.CallRaw(
		uintptr(display),
		uintptr(draw),
		uintptr(read),
		uintptr(ctx),
	)
	return ret != 0
}

func SwapBuffers(display xlib.Display, drawable xlib.Drawable) {
	//void(Display dpy, Drawable d)
	glXSwapBuffers.CallRaw(uintptr(display), uintptr(drawable))
}

func QueryExtensionsString(display xlib.Display, screen int) string {
	//const char*(Display dpy, int screen)
	ret := cgo.CallRet[cgo.Pointer](glXQueryExtensionsString.Addr(), display, int32(screen))
	if ret != nil {
		return cgo.GoString(ret)
	}
	return ""
}

func CreateNewContext(display xlib.Display, config FBConfig, renderType int, shareList Context, direct bool) Context {
	//Context*(Display dpy, FBConfig config, int renderType, Context shareList, bool direct)
	ret, _, _ := glXCreateNewContext.CallRaw(uintptr(display), uintptr(config), uintptr(renderType), uintptr(shareList), uintptr(cgo.CBool(direct)))
	return Context(ret)
}

func CreateWindow(display xlib.Display, config FBConfig, win xlib.Window) Window {
	//GLXWindow(Display dpy, FBConfig config, Window win, const int* attrs)
	ret, _, _ := glXCreateWindow.CallRaw(uintptr(display), uintptr(config), uintptr(win), 0)
	return Window(ret)
}

func DestroyWindow(display xlib.Display, win Window) {
	//void(Display dpy, GLXWindow win)
	glXDestroyWindow.CallRaw(uintptr(display), uintptr(win))
}

// CreatePbuffer creates an offscreen drawable using config. attrs is a
// zero-terminated list of GLX attribute/value pairs, copied by GLX.
func CreatePbuffer(display xlib.Display, config FBConfig, attrs []int32) Pbuffer {
	ret := cgo.CallRet[Pbuffer](glXCreatePbuffer.Addr(), display, config, cgo.CSlice(attrs))
	runtime.KeepAlive(attrs)
	return ret
}

func DestroyPbuffer(display xlib.Display, pbuffer Pbuffer) {
	glXDestroyPbuffer.CallRaw(uintptr(display), uintptr(pbuffer))
}

func GetVisualFromFBConfig(display xlib.Display, config FBConfig) *xlib.VisualInfo {
	//XVisualInfo*(Display dpy, FBConfig config)
	return cgo.CallRet[*xlib.VisualInfo](glXGetVisualFromFBConfig.Addr(), display, config)
}

func SwapIntervalEXT(display xlib.Display, drawable xlib.Drawable, interval int) {
	//void(Display dpy, Drawable d, int interval)
	if glXSwapIntervalEXT != 0 {
		glXSwapIntervalEXT.CallRaw(uintptr(display), uintptr(drawable), uintptr(interval))
	}
}

func SwapIntervalSGI(interval int) int {
	//int(int)
	if glXSwapIntervalSGI != 0 {
		return int(cgo.CallRet[int32](glXSwapIntervalSGI, int32(interval)))
	}
	return 0
}

func SwapIntervalMESA(interval int) int {
	//int(unsigned int)
	if glXSwapIntervalMESA != 0 {
		return int(cgo.CallRet[int32](glXSwapIntervalMESA, uint32(interval)))
	}
	return 0
}

func CreateContextAttribsARB(display xlib.Display, config FBConfig, shareList Context, direct bool, attrs []int32) Context {
	//Context(Display dpy, FBConfig config, Context shareList, bool direct, const int* attrs)
	ret, _, _ := glXCreateContextAttribsARB.CallRaw(uintptr(display), uintptr(config), uintptr(shareList), uintptr(cgo.CBool(direct)), uintptr(cgo.CSlice(attrs)))
	return Context(ret)
}

func GetProcAddress(name string) (proc uintptr, err error) {
	cName := cgo.CStringTemp(name)
	defer runtime.KeepAlive(cName)
	proc, _, err = glXGetProcAddress.CallRaw(uintptr(cName))
	if err != nil {
		proc, _, err = glXGetProcAddressARB.CallRaw(uintptr(cName))
		if err != nil {
			err = libgl.Load()
			if err != nil {
				return 0, err
			}
			return cgo.Dlsym(libgl.Handle(), name)
		}
	}
	return
}

func getProcAddress(name string) cgo.Symbol {
	proc, _ := GetProcAddress(name)
	return cgo.Symbol(proc)
}
