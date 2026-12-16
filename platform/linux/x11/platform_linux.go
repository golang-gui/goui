package x11

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/goexlib/cgo"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/internal/desktopopen"
	"github.com/golang-gui/goui/platform/linux/libs/glib"

	"github.com/golang-gui/goui/platform/common"
	"github.com/golang-gui/goui/platform/dragdrop"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/graphics/opengl"
	"github.com/golang-gui/goui/platform/graphics/software"
	"github.com/golang-gui/goui/platform/linux/internal/portal"
	"github.com/golang-gui/goui/platform/linux/libs/libc"
	"github.com/golang-gui/goui/platform/linux/libs/xfixes"
	"github.com/golang-gui/goui/platform/linux/libs/xlib"
	"github.com/golang-gui/goui/platform/linux/libs/xrandr"
	"github.com/golang-gui/goui/platform/linux/libs/xsync"
	"github.com/golang-gui/goui/platform/typography"
	"github.com/golang-gui/goui/platform/typography/pango"
)

type Platform struct {
	xiOpcode, xiMinor, xiError int32
	touchDevices               map[int32]bool
	scrollDevices              map[int32][]scrollAxis
	appId                      string
	instanceName               string
	display                    xlib.Display
	randrEvent                 int32
	refreshMonitors            []refreshMonitor
	refreshKnown               bool
	atoms                      struct {
		UTF8_STRING                  xlib.Atom
		WM_STATE                     xlib.Atom
		WM_PROTOCOLS                 xlib.Atom
		WM_DELETE_WINDOW             xlib.Atom
		_NET_SUPPORTED               xlib.Atom
		_NET_WM_CM_Sn                xlib.Atom // compositor selection for this display's default screen
		_NET_ACTIVE_WINDOW           xlib.Atom
		_NET_WM_STATE                xlib.Atom
		_NET_WM_STATE_SKIP_TASKBAR   xlib.Atom
		_NET_WM_MOVERESIZE           xlib.Atom
		_NET_MOVERESIZE_WINDOW       xlib.Atom
		_NET_WM_STATE_MAXIMIZED_HORZ xlib.Atom
		_NET_WM_STATE_MAXIMIZED_VERT xlib.Atom
		_NET_WM_STATE_FULLSCREEN     xlib.Atom
		_MOTIF_WM_HINTS              xlib.Atom
		_NET_WM_SYNC_REQUEST         xlib.Atom
		_NET_WM_SYNC_REQUEST_COUNTER xlib.Atom
		_NET_WM_NAME                 xlib.Atom
		_NET_WM_ICON                 xlib.Atom
		_NET_WM_ICON_NAME            xlib.Atom
		CLIPBOARD                    xlib.Atom
		TARGETS                      xlib.Atom
		GOUI_CLIPBOARD               xlib.Atom
		clipboardHTML                xlib.Atom
		clipboardHTMLUTF8            xlib.Atom
		clipboardPlain               xlib.Atom
		clipboardPlainUTF8           xlib.Atom
		clipboardMultiple            xlib.Atom
		clipboardAtomPair            xlib.Atom
		XdndAware                    xlib.Atom
		XdndEnter                    xlib.Atom
		XdndPosition                 xlib.Atom
		XdndStatus                   xlib.Atom
		XdndLeave                    xlib.Atom
		XdndDrop                     xlib.Atom
		XdndFinished                 xlib.Atom
		XdndTypeList                 xlib.Atom
		XdndProxy                    xlib.Atom
		XdndActionList               xlib.Atom
		XdndSelection                xlib.Atom
		XdndActionCopy               xlib.Atom
		XdndActionMove               xlib.Atom
		XdndActionLink               xlib.Atom
		GOUI_DND                     xlib.Atom
		URI_LIST                     xlib.Atom
		TEXT_UTF8                    xlib.Atom
		INCR                         xlib.Atom
		GOUI_LOCAL                   xlib.Atom
	}
	defScreen           *xlib.Screen
	helper              xlib.Window
	clipboard           *clipboard
	selectionWatches    map[xlib.Window]selectionWatch
	numLockMask         uint32
	shortcutLetters     *shortcutLetters
	altGraphMasks       [4]uint32   // XKB effective group -> Level3 modifier mask
	modifierMasks       [256]uint32 // native modifier map indexed by keycode
	im                  xlib.XIM    // display input method; 0 when none is available
	resizeSyncAvailable bool
	eventLoop           *EventLoop
	fileChooser         *portal.FileChooser
	cursorTheme         *cursorTheme
	xsettings           *xSettings
	nextDragOfferID     uint64
	dragSource          *xdndSource
	lastUserTime        xlib.Time // latest native button/key press, including XIM-filtered input

	dragMessages          map[uintptr]xlib.Window // outstanding, externally addressed SendEvent requests
	previousXErrorHandler xlib.ErrorHandler
}

var platform *Platform

func NewPlatform(appId string) (_ *Platform, err error) {
	if platform != nil {
		if platform.appId != appId {
			return nil, fmt.Errorf("x11: platform already created with application ID %q, requested %q", platform.appId, appId)
		}
		return platform, nil
	}

	executable, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("x11: application executable: %w", err)
	}
	p := &Platform{appId: appId, instanceName: filepath.Base(executable)}
	p.display = xlib.OpenDisplay("")
	if p.display == 0 {
		return nil, errors.New("can not open display")
	}

	// intern atoms
	p.atoms.UTF8_STRING = p.display.InternAtom("UTF8_STRING", false)
	p.atoms.WM_STATE = p.display.InternAtom("WM_STATE", false)
	p.atoms.WM_PROTOCOLS = p.display.InternAtom("WM_PROTOCOLS", false)
	p.atoms.WM_DELETE_WINDOW = p.display.InternAtom("WM_DELETE_WINDOW", false)
	p.atoms._NET_SUPPORTED = p.display.InternAtom("_NET_SUPPORTED", false)
	p.atoms._NET_ACTIVE_WINDOW = p.display.InternAtom("_NET_ACTIVE_WINDOW", false)
	p.atoms._NET_WM_STATE = p.display.InternAtom("_NET_WM_STATE", false)
	p.atoms._NET_WM_STATE_SKIP_TASKBAR = p.display.InternAtom("_NET_WM_STATE_SKIP_TASKBAR", false)
	p.atoms._NET_WM_MOVERESIZE = p.display.InternAtom("_NET_WM_MOVERESIZE", false)
	p.atoms._NET_MOVERESIZE_WINDOW = p.display.InternAtom("_NET_MOVERESIZE_WINDOW", false)
	p.atoms._NET_WM_STATE_MAXIMIZED_HORZ = p.display.InternAtom("_NET_WM_STATE_MAXIMIZED_HORZ", false)
	p.atoms._NET_WM_STATE_MAXIMIZED_VERT = p.display.InternAtom("_NET_WM_STATE_MAXIMIZED_VERT", false)
	p.atoms._NET_WM_STATE_FULLSCREEN = p.display.InternAtom("_NET_WM_STATE_FULLSCREEN", false)
	p.atoms._MOTIF_WM_HINTS = p.display.InternAtom("_MOTIF_WM_HINTS", false)
	p.atoms._NET_WM_SYNC_REQUEST = p.display.InternAtom("_NET_WM_SYNC_REQUEST", false)
	p.atoms._NET_WM_SYNC_REQUEST_COUNTER = p.display.InternAtom("_NET_WM_SYNC_REQUEST_COUNTER", false)
	p.atoms._NET_WM_NAME = p.display.InternAtom("_NET_WM_NAME", false)
	p.atoms._NET_WM_ICON = p.display.InternAtom("_NET_WM_ICON", false)
	p.atoms._NET_WM_ICON_NAME = p.display.InternAtom("_NET_WM_ICON_NAME", false)
	p.atoms.CLIPBOARD = p.display.InternAtom("CLIPBOARD", false)
	p.atoms.TARGETS = p.display.InternAtom("TARGETS", false)
	p.atoms.GOUI_CLIPBOARD = p.display.InternAtom("GOUI_CLIPBOARD", false)
	p.atoms.clipboardHTML = p.display.InternAtom("text/html", false)
	p.atoms.clipboardHTMLUTF8 = p.display.InternAtom("text/html;charset=utf-8", false)
	p.atoms.clipboardPlain = p.display.InternAtom("text/plain", false)
	p.atoms.clipboardPlainUTF8 = p.display.InternAtom("text/plain;charset=utf-8", false)
	p.atoms.clipboardMultiple = p.display.InternAtom("MULTIPLE", false)
	p.atoms.clipboardAtomPair = p.display.InternAtom("ATOM_PAIR", false)
	p.initDragAtoms()

	p.initXInput()
	p.defScreen = p.display.DefaultScreenOfDisplay()
	if base, ok := xrandr.QueryExtension(p.display); ok {
		if major, minor, valid := xrandr.QueryVersion(p.display); valid && (major > 1 || major == 1 && minor >= 3) {
			p.randrEvent = base
			xrandr.SelectInput(p.display, p.defScreen.Root, xrandr.ScreenChangeNotifyMask|xrandr.CrtcChangeNotifyMask|xrandr.OutputChangeNotifyMask)
		}
	}
	p.atoms._NET_WM_CM_Sn = p.display.InternAtom(fmt.Sprintf("_NET_WM_CM_S%d", p.display.DefaultScreen()), false)
	p.resizeSyncAvailable = xsync.Initialize(p.display) == nil
	p.numLockMask = p.detectNumLockMask()
	p.refreshModifierMapping()

	// Input method (IME): set the C locale from the environment, wire the
	// XMODIFIERS-based input-method selection, then open the display's IM. A nil
	// IM leaves physical key events available, but does not synthesize text.
	libc.SetLocale(libc.LC_CTYPE, "")
	xlib.SetLocaleModifiers("")
	p.im = xlib.OpenIM(p.display)
	if p.im != 0 && !p.im.SetDestroyCallback(inputMethodDestroyCallback) {
		// Do not retain an IM whose lifetime we cannot observe safely.
		p.im.Close()
		p.im = 0
	}

	p.helper = p.display.CreateWindow(p.defScreen.Root, 0, 0, 1, 1, 0,
		int(p.defScreen.RootDepth), xlib.WindowClassInputOutput, p.defScreen.RootVisual, 0, nil)

	err = opengl.InitGLX(p.display)
	if err != nil {
		// TODO: add log
	}

	platform = p
	// The platform/display is process-lived. Keep the preceding handler for
	// every error outside explicitly tracked external drag messages.
	p.previousXErrorHandler = xlib.SetErrorHandler(xlib.ErrorHandler(cgo.NewCallback(p.onXError)))
	return platform, nil
}

func (p *Platform) refreshModifierMapping() {
	p.modifierMasks = [256]uint32{}
	p.altGraphMasks = [4]uint32{}
	mapping := p.display.GetModifierMapping()
	if mapping == nil {
		return
	}
	defer xlib.FreeModifiermap(mapping)
	for i, code := range mapping.Keycodes() {
		if code != 0 {
			p.modifierMasks[code] |= 1 << (i / int(mapping.MaxKeypermod))
		}
	}
	// XkbKeysymToModifiers merges all groups. With us,cn(altgr-pinyin),
	// right Alt is Alt_R in group 0 but Level3 in group 1; merging would
	// incorrectly label ordinary US Alt as AltGraph. Lookup respects each
	// key's native group wrap/redirect policy, just like keyFromNativeEvent.
	for code, mask := range p.modifierMasks {
		if mask == 0 {
			continue
		}
		for group := range p.altGraphMasks {
			sym, _, ok := p.display.XkbLookupKeySym(uint8(code), uint32(group)<<13)
			if ok && sym == xlib.XK_ISO_Level3_Shift {
				p.altGraphMasks[group] |= mask
			}
		}
	}
}

func (p *Platform) detectNumLockMask() uint32 {
	keycode := p.display.KeysymToKeycode(xlib.XK_Num_Lock)
	if keycode == 0 {
		return xlib.Mod2Mask
	}

	mapping := p.display.GetModifierMapping()
	if mapping == nil {
		return xlib.Mod2Mask
	}
	defer xlib.FreeModifiermap(mapping)

	keycodes := mapping.Keycodes()
	if len(keycodes) == 0 {
		return xlib.Mod2Mask
	}

	masks := [...]uint32{
		xlib.ShiftMask,
		xlib.LockMask,
		xlib.ControlMask,
		xlib.Mod1Mask,
		xlib.Mod2Mask,
		xlib.Mod3Mask,
		xlib.Mod4Mask,
		xlib.Mod5Mask,
	}
	maxKeypermod := int(mapping.MaxKeypermod)
	for modifier, mask := range masks {
		for index := 0; index < maxKeypermod; index++ {
			if keycodes[modifier*maxKeypermod+index] == keycode {
				return mask
			}
		}
	}

	return xlib.Mod2Mask
}

func (p *Platform) Name() string {
	return "x11"
}

func (p *Platform) Destroy() {
	if p.xsettings != nil {
		p.xsettings.destroy()
		p.xsettings = nil
	}
	if p.clipboard != nil {
		p.clipboard.close()
	}
	// TODO
}

func (p *Platform) NewEventLoop() (common.EventLoop, error) {
	loop, err := newEventLoop()
	if err != nil {
		return nil, err
	}
	p.eventLoop = loop
	return loop, nil
}

func (p *Platform) NewWindow(size geometry.Size, handler events.EventHandler, options common.WindowOptions) (common.Window, error) {
	return newWindow(size, handler, options)
}

func (p *Platform) NewPopup(owner common.Window, size geometry.Size, handler events.EventHandler, options common.PopupOptions) (common.Popup, error) {
	return newPopup(owner, size, handler, options)
}

func (p *Platform) NewImage(width, height uint) (common.Image, error) {
	return graphics.MakeBitmap(0, 0, int(width), int(height), graphics.PixelFormatBGRA, nil), nil
}

func (p *Platform) NewTypography() (typography.Context, error) {
	return pango.NewContext()
}

func (p *Platform) NewPainter(surface common.Surface) (painter graphics.Painter, err error) {
	switch common.GetPreferPainter() {
	case "software":
		return software.NewPainter(surface)
	default:
		if painter, err = opengl.NewPainter(surface); err != nil {
			return software.NewPainter(surface)
		}
		return
	}
}

func (p *Platform) NewInputMethod(window common.Window, handler common.InputMethodHandler) (common.InputMethod, error) {
	im, err := p.newInputMethod(window, handler)
	if err != nil {
		return nil, err
	}
	return im, nil
}

// NewCursor creates an x11 cursor capability for a Window or Popup.
func (p *Platform) NewCursor(surface common.Surface) (common.Cursor, error) {
	return p.newCursor(surface)
}

func (p *Platform) NewDragDrop(surface common.Surface) (common.DragDrop, error) {
	var w *Window
	switch v := surface.(type) {
	case *Window:
		w = v
	case *Popup:
		w = v.win
	}
	if w == nil || w.wid == 0 || w.dnd != nil {
		return nil, common.ErrUnavailable
	}
	d := &dragService{window: w, platform: p, formatAtoms: make(map[dragdrop.Format]xlib.Atom)}
	w.dnd = d
	return d, nil
}

func (p *Platform) NewSettings() (common.Settings, error) {
	return newSettings(p)
}

func (p *Platform) NewClipboard() (common.Clipboard, error) {
	if p.clipboard == nil {
		p.clipboard = newClipboard()
		p.clipboard.ownerEvent, _ = xfixes.QuerySelectionNotify(p.display)
	}
	return p.clipboard, nil
}

func (p *Platform) NewFileDialog() (common.FileDialog, error) {
	return newFileDialog()
}

func (p *Platform) OpenURL(rawURL string) error {
	if err := desktopopen.ValidateURL(rawURL); err != nil {
		return err
	}
	if err := glib.AppInfoLaunchDefaultForURI(rawURL, 0); err != nil {
		return fmt.Errorf("open URL: %w", err)
	}
	return nil
}

func (p *Platform) OpenPath(path string) error {
	abs, err := desktopopen.AbsolutePath(path)
	if err != nil {
		return err
	}
	uri, err := glib.FilenameToURI(abs)
	if err != nil {
		return fmt.Errorf("open path: %w", err)
	}
	if err := glib.AppInfoLaunchDefaultForURI(uri, 0); err != nil {
		return fmt.Errorf("open path: %w", err)
	}
	return nil
}
