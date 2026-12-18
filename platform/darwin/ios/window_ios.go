package ios

import (
	"fmt"
	"image"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/common"
	cf "github.com/golang-gui/goui/platform/darwin/frameworks/core_foundation"
	cg "github.com/golang-gui/goui/platform/darwin/frameworks/core_graphics"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/foundation"
	qc "github.com/golang-gui/goui/platform/darwin/frameworks/quartzcore"
	ui "github.com/golang-gui/goui/platform/darwin/frameworks/uikit"
	darwinframe "github.com/golang-gui/goui/platform/darwin/internal/frame"
	"github.com/golang-gui/goui/platform/darwin/libs/dispatch"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/internal/frame"
	"github.com/golang-gui/goui/platform/internal/mobile"
)

// Window adapts UIKit's content window without exposing a native host protocol.
type Window struct {
	panel              mobile.InputPanel
	im                 *inputMethod
	dispatchingKeyDown bool
	*mobile.Window
	editMenu         *editMenu
	state            *nativeState
	displayLink      darwinframe.DisplayLink
	displayLinkTried bool
	preferredRate    int
	paintPacer       frame.Pacer
}

// PrepareEAGLLayer makes the UIKit drawable visible on the native UI thread.
func (w *Window) PrepareEAGLLayer() error {
	if !dispatch.IsMainThread() || w.state.layer.ID == 0 {
		return common.ErrUnavailable
	}
	w.state.layer.SetHidden(false)
	return nil
}

// NativeEAGLLayer borrows the layer under an acquired native target lease.
// It performs no UIKit calls and does not extend the layer's lifetime.
func (w *Window) NativeEAGLLayer() qc.CALayer { return w.state.layer }

// LockGPU acquires the lifecycle gate and reports whether GL work is allowed.
// The caller must call UnlockGPU for either result. This also protects offscreen
// work, which has no native target lease to join when UIKit enters background.
func (w *Window) LockGPU() bool {
	w.state.gpu.Lock()
	return w.state.allowed
}

// UnlockGPU releases the lifecycle gate after all submitted GPU work is drained.
func (w *Window) UnlockGPU() { w.state.gpu.Unlock() }

// nativeState owns the current Scene's UIKit objects and drawing target. All
// native objects and geometry are main-thread-only. The logical Window can
// outlive a Scene; generation rejects submissions from its previous target.
type nativeState struct {
	scene         ui.UIWindowScene // Retained from connect until disconnect.
	window        ui.UIWindow
	view          ui.UIView
	controller    ui.UIViewController
	layer         qc.CALayer
	bound         *Window
	width, height int32
	scale         float32
	generation    uint64
	foreground    bool
	wanted        atomic.Bool

	// The GPU gate also covers offscreen work, which has no target lease.
	gpu           sync.Mutex
	allowed       bool
	image         pendingImage
	touches       mobile.Touches
	keyboard      keyboard
	inputRevision uint64
	safeArea      geometry.Rectangle // Latest completed UIView observation, in UIKit points.
	safeAreaKnown bool
}

var iosHost nativeState
var contentControllerClass ui.UIViewControllerClass
var contentViewClass ui.UIViewClass

func initWindow() (err error) {
	h := &iosHost
	contentViewClass, err = ui.ImplementUIView("GoUITouchView", ui.UIViewOverride{
		EditMenu: h.editMenuOverrides(),
		SafeAreaInsetsDidChange: func(v ui.UIView) {
			onSystemThread(func() {
				objc.SendSuper[uintptr](v.ID, ui.UIViewSel.SafeAreaInsetsDidChange)
				if h.view.ID == v.ID {
					h.refreshGeometry()
				}
			})
		},
		TouchesBegan: func(v ui.UIView, t NSSet, _ ui.UIEvent) { onSystemThread(func() { h.touch(v, t, events.PointerDown) }) },
		TouchesMoved: func(v ui.UIView, t NSSet, _ ui.UIEvent) { onSystemThread(func() { h.touch(v, t, events.PointerMove) }) },
		TouchesEnded: func(v ui.UIView, t NSSet, _ ui.UIEvent) { onSystemThread(func() { h.touch(v, t, events.PointerUp) }) },
		TouchesCancelled: func(v ui.UIView, t NSSet, _ ui.UIEvent) {
			onSystemThread(func() { h.touch(v, t, events.PointerCancel) })
		},
	})
	if err != nil {
		return
	}
	contentControllerClass, err = ui.ImplementUIViewController("GoUIContent", ui.UIViewControllerOverride{
		KeyPress: h.keyPress,
		KeyboardChanged: func(self ui.UIViewController) {
			// Notifications can arrive inside a responder change. Read only the
			// current view's guide after returning to the main event loop.
			if loop := iosApplication.loop.Load(); loop != nil {
				loop.Post(func() {
					if h.controller.ID == self.ID {
						h.refreshInputPanel()
					}
				})
			}
		},
		ViewDidLayoutSubviews: func(self ui.UIViewController) {
			onSystemThread(func() {
				objc.SendSuper[uintptr](self.ID, ui.UIViewControllerSel.ViewDidLayoutSubviews)
				if h.controller.ID == self.ID {
					h.target(false)
				}
			})
		},
	})
	if err != nil {
		return
	}
	_, err = ui.ImplementUIWindowSceneDelegate("GoUIScene", ui.UIWindowSceneDelegateOverride{
		SceneWillConnectToSessionOptions: func(_ ui.UIWindowSceneDelegate, scene ui.UIScene, _ ui.UISceneSession, _ ui.UISceneConnectionOptions) {
			onSystemThread(func() { h.connect(scene) })
		},
		SceneWillEnterForeground: func(_ ui.UIWindowSceneDelegate, scene ui.UIScene) {
			onSystemThread(func() { h.enterForeground(scene) })
		},
		SceneDidEnterBackground: func(_ ui.UIWindowSceneDelegate, scene ui.UIScene) {
			onSystemThread(func() { h.enterBackground(scene) })
		},
		SceneDidBecomeActive: func(_ ui.UIWindowSceneDelegate, scene ui.UIScene) {
			onSystemThread(func() { h.focus(scene, true) })
		},
		SceneWillResignActive: func(_ ui.UIWindowSceneDelegate, scene ui.UIScene) {
			onSystemThread(func() { h.focus(scene, false) })
		},
		SceneDidDisconnect: func(_ ui.UIWindowSceneDelegate, scene ui.UIScene) {
			onSystemThread(func() {
				if h.ownsScene(scene) {
					h.disconnect()
				}
			})
		},
	})
	return
}

func (h *nativeState) ownsScene(scene ui.UIScene) bool {
	return scene.ID != 0 && scene.ID == h.scene.ID
}

func (h *nativeState) enterForeground(scene ui.UIScene) {
	if !h.ownsScene(scene) {
		return
	}
	h.foreground = true
	h.gpu.Lock()
	h.allowed = true
	h.gpu.Unlock()
	h.target(true)
	// Target delivery may disconnect or replace this Scene synchronously.
	if h.ownsScene(scene) {
		h.visibility()
	}
}

func (h *nativeState) enterBackground(scene ui.UIScene) {
	if !h.ownsScene(scene) {
		return
	}
	h.foreground = false
	h.keyboard = keyboard{}
	h.cancelTouches()
	if !h.ownsScene(scene) {
		return
	}
	h.suspend()
	if h.ownsScene(scene) {
		h.visibility()
	}
}

func (h *nativeState) focus(scene ui.UIScene, active bool) {
	if h.ownsScene(scene) && !active {
		h.keyboard = keyboard{}
		h.cancelTouches()
	}
	if h.ownsScene(scene) && h.bound != nil {
		h.bound.Source().Focused(active && h.window.ID != 0 && h.window.IsKeyWindow())
		if active && h.bound != nil && h.bound.im != nil && h.bound.im.requested && !h.bound.im.view.Valid() {
			_ = h.bound.im.activate()
		}
	}
}

func keyboardNotifications() [3]NSString {
	return [3]NSString{ui.UIKeyboardDidShowNotification, ui.UIKeyboardDidHideNotification, ui.UIKeyboardDidChangeFrameNotification}
}

func (h *nativeState) connect(scene ui.UIScene) {
	if scene.ID == 0 || h.ownsScene(scene) {
		return
	}
	if h.scene.ID != 0 {
		h.disconnect()
		if h.scene.ID != 0 {
			return
		}
	}
	h.scene = Cast[ui.UIWindowScene](scene.ID)
	h.scene.Retain()
	h.window = ui.UIWindowClassId.Alloc().InitWithWindowScene(h.scene)
	h.controller = contentControllerClass.Alloc().Init()
	h.view = contentViewClass.Alloc().InitWithFrame(cg.CGRect{})
	h.view.SetMultipleTouchEnabled(true)
	h.view.SetBackgroundColor(ui.UIColorClassId.BlackColor())
	h.controller.SetView(h.view)
	h.window.SetRootViewController(h.controller)
	center := NSNotificationCenterClassId.DefaultCenter()
	for _, name := range keyboardNotifications() {
		center.AddObserver(h.controller.ID, ui.UIViewControllerSel.KeyboardChanged, name, 0)
	}
	guide := h.view.KeyboardLayoutGuide()
	guide.SetFollowsUndockedKeyboard(true)
	if guide.RespondsToSelector("setUsesBottomSafeArea:") {
		guide.SetUsesBottomSafeArea(false)
	}
	h.layer = Cast[qc.CALayer](qc.CAEAGLLayerClassId.Alloc().Send(NSObjectSel.Init))
	h.layer.SetOpaque(true)
	h.layer.SetHidden(true)
	Cast[qc.CALayer](h.view.Layer()).AddSublayer(h.layer)
	h.width, h.height = 0, 0
	h.window.MakeKeyAndVisible()
	if !h.ownsScene(scene) {
		return
	}
	h.target(true)
	if !h.ownsScene(scene) {
		return
	}
	h.visibility()
	if h.ownsScene(scene) && iosApplication.onHostReady != nil {
		iosApplication.onHostReady()
	}
}

func (h *nativeState) target(force bool) {
	if h.view.ID == 0 || h.layer.ID == 0 {
		return
	}
	scene, view := h.scene, h.view
	bounds := view.Bounds()
	scale := h.window.Screen().Scale()
	width, height := int32(math.Round(bounds.Size.Width*scale)), int32(math.Round(bounds.Size.Height*scale))
	if width <= 0 || height <= 0 || scale <= 0 {
		return
	}
	resized := width != h.width || height != h.height || float32(scale) != h.scale
	if !force && !resized {
		h.refreshGeometry()
		return
	}
	generation := h.generation + 1
	if w := h.bound; resized && w != nil && w.panel.Update(common.InputPanelState{}, common.ErrUnavailable) {
		w.Source().InputPanelChanged()
		if h.scene.ID != scene.ID || h.view.ID != view.ID || h.generation+1 != generation {
			return
		}
	}
	h.revoke()
	// Revoke delivers SurfaceEvent synchronously after Run. A callback may
	// detach this View or publish another target before returning here.
	if h.scene.ID != scene.ID || h.view.ID != view.ID || h.generation != generation {
		return
	}
	h.width, h.height, h.scale = width, height, float32(scale)
	view.SetContentScaleFactor(scale)
	Cast[qc.CALayer](view.Layer()).SetContentsScale(scale)
	qc.CATransactionClassId.Begin()
	qc.CATransactionClassId.SetDisableActions(true)
	h.layer.SetFrame(bounds)
	h.layer.SetContentsScale(scale)
	qc.CATransactionClassId.Commit()
	h.publishTarget()
	if h.scene.ID == scene.ID && h.view.ID == view.ID && h.generation == generation {
		h.refreshGeometry()
	}
}

// SafeArea observes the current Scene's content view, independently of its GPU target.
func (w *Window) SafeArea() (geometry.Rectangle, error) {
	h := w.state
	if w.Destroyed() || h.bound != w || h.scene.ID == 0 || !h.safeAreaKnown || h.scale <= 0 {
		return geometry.Rectangle{}, common.ErrUnavailable
	}
	scale := h.scale
	if override := common.GetPreferScale(); override > 0 {
		scale = override
	}
	area := h.safeArea.Scale(h.scale / scale)
	// The drawable's rounded backing extent is the public client extent.
	width, height := float32(h.width)/scale, float32(h.height)/scale
	x0, y0 := min(max(area.X, 0), width), min(max(area.Y, 0), height)
	x1, y1 := min(max(area.X+area.Width, x0), width), min(max(area.Y+area.Height, y0), height)
	return geometry.Rect(x0, y0, x1-x0, y1-y0), nil
}

func (h *nativeState) refreshGeometry() {
	h.refreshSafeArea()
	h.refreshInputPanel()
}

func (h *nativeState) refreshSafeArea() {
	view, scene := h.view, h.scene
	var area geometry.Rectangle
	known := view.ID != 0 && scene.ID != 0 && h.window.ID != 0 && h.scale > 0
	if known {
		bounds := view.Bounds()
		known = view.Window().ID == h.window.ID && h.width > 0 && h.height > 0 &&
			int32(math.Round(bounds.Size.Width*float64(h.scale))) == h.width &&
			int32(math.Round(bounds.Size.Height*float64(h.scale))) == h.height
		if known {
			frame := view.SafeAreaLayoutGuide().LayoutFrame()
			area = geometry.Rect(float32(frame.Origin.X-bounds.Origin.X), float32(frame.Origin.Y-bounds.Origin.Y), float32(frame.Size.Width), float32(frame.Size.Height))
			for _, value := range []float32{area.X, area.Y, area.Width, area.Height} {
				known = known && !math.IsNaN(float64(value)) && !math.IsInf(float64(value), 0) && value >= 0
			}
			known = known && area.X+area.Width <= float32(bounds.Size.Width) && area.Y+area.Height <= float32(bounds.Size.Height)
		}
	}
	if h.view.ID != view.ID || h.scene.ID != scene.ID || h.safeAreaKnown == known && (!known || h.safeArea == area) {
		return
	}
	h.safeArea, h.safeAreaKnown = area, known
	if w := h.bound; w != nil && !w.Destroyed() {
		w.Source().SafeAreaChanged()
	}
}

func (h *nativeState) publishTarget() {
	if h.bound == nil || h.bound.Destroyed() || h.view.ID == 0 || h.width <= 0 || h.height <= 0 {
		return
	}
	handle, generation := uintptr(h.view.ID), h.generation
	h.bound.Source().Attach(handle, generation, h.width, h.height, h.scale, func(img image.Image) error { return h.present(handle, generation, img) })
}

func (h *nativeState) revoke() {
	h.generation++
	h.clearImage()
	if h.bound != nil {
		h.bound.Source().Revoke()
	}
}

func (h *nativeState) suspend() {
	h.gpu.Lock()
	h.allowed = false
	h.gpu.Unlock()
	h.revoke()
}

func (h *nativeState) visibility() {
	if !h.wanted.Load() || !h.foreground {
		h.keyboard = keyboard{}
		h.cancelTouches()
	}
	if h.view.ID != 0 {
		h.view.SetHidden(!h.wanted.Load())
	}
	if h.bound != nil {
		h.bound.Source().Visible(h.foreground && h.view.ID != 0 && !h.view.Hidden())
	}
	h.refreshInputPanel()
}

func (h *nativeState) disconnect() {
	center := NSNotificationCenterClassId.DefaultCenter()
	for _, name := range keyboardNotifications() {
		center.RemoveObserver(h.controller.ID, name, 0)
	}
	h.keyboard = keyboard{}
	if h.bound != nil {
		h.bound.closeEditMenu()
		if h.bound != nil && h.bound.im != nil {
			h.bound.im.detach()
		}
	}
	h.gpu.Lock()
	h.allowed = false
	h.gpu.Unlock()
	// Detach identity before notifying consumers. Late native callbacks and
	// reentrant delivery cannot release a newly connected Scene's objects.
	scene, window, controller, view, layer := h.scene, h.window, h.controller, h.view, h.layer
	h.scene, h.window, h.controller, h.view, h.layer = ui.UIWindowScene{}, ui.UIWindow{}, ui.UIViewController{}, ui.UIView{}, qc.CALayer{}
	h.width, h.height, h.foreground = 0, 0, false
	generation := h.generation
	// End the old stream only after detaching its native identity. Cancellation
	// can reenter and connect another Scene, whose target must remain untouched.
	h.cancelTouches()
	if h.scene.ID == 0 && h.generation == generation {
		h.revoke()
		if h.scene.ID == 0 {
			h.visibility()
		}
	}
	if window.ID != 0 {
		window.SetHidden(true)
		window.SetRootViewController(ui.UIViewController{})
	}
	if layer.ID != 0 {
		layer.RemoveFromSuperlayer()
		layer.Release()
	}
	if view.ID != 0 {
		view.Release()
	}
	if controller.ID != 0 {
		controller.Release()
	}
	if window.ID != 0 {
		window.Release()
	}
	if scene.ID != 0 {
		scene.Release()
	}
	if h.scene.ID == 0 {
		h.refreshGeometry()
	}
}

func newWindow(loop *EventLoop, handler events.EventHandler) (*Window, error) {
	w := &Window{state: &iosHost}
	base, err := mobile.NewWindow(loop.EventLoop, handler, windowHost{w})
	if err != nil {
		return nil, err
	}
	w.Window = base
	return w, nil
}

// bind starts observations only after the consumer has returned its handler.
func (w *Window) bind(loop *EventLoop) {
	loop.Post(func() {
		if w.Destroyed() {
			return
		}
		w.state.bound = w
		w.state.publishTarget()
		// Target delivery may synchronously destroy the adapter.
		if !w.Destroyed() && w.state.bound == w {
			w.state.visibility()
			if !w.Destroyed() && w.state.bound == w {
				w.Source().Focused(w.state.window.ID != 0 && w.state.window.IsKeyWindow())
			}
		}
	})
}

type windowHost struct{ window *Window }

func (a windowHost) SetVisible(value bool) error {
	w := a.window
	w.state.wanted.Store(value)
	iosApplication.loop.Load().Deliver(w.state.visibility)
	return nil
}

func (a windowHost) Close() {
	w := a.window
	w.closeEditMenu()
	w.displayLink.Destroy()
	w.paintPacer.Reset()
	iosApplication.loop.Load().Deliver(func() {
		if w.state.bound == w {
			w.state.cancelTouches()
			w.state.bound = nil
			w.state.wanted.Store(false)
			w.state.clearImage()
			if w.state.view.ID != 0 {
				Cast[qc.CALayer](w.state.view.Layer()).SetContents(0)
			}
			w.state.visibility()
		}
	})
}

func (a windowHost) SchedulePaint(paint func(time.Time)) {
	w := a.window
	if !w.displayLinkTried {
		w.displayLinkTried = true
		w.displayLink.Init(func(target NSObject, selector objc.SEL) qc.CADisplayLink {
			return qc.CADisplayLinkClassId.DisplayLinkWithTarget(target, selector)
		})
	}
	loop := iosApplication.loop.Load()
	if w.displayLink.Ready() {
		if screen := w.state.window.Screen(); screen.Valid() {
			rate := screen.MaximumFramesPerSecond()
			if rate > 0 && rate != w.preferredRate {
				w.preferredRate = rate
				w.displayLink.SetRange(qc.CAFrameRateRange{Minimum: min(30, float32(rate)), Maximum: float32(rate), Preferred: float32(rate)})
			}
		}

		w.displayLink.Request(func(at time.Time) { onSystemThread(func() { loop.Deliver(func() { paint(at) }) }) })
	} else {
		w.paintPacer.Request(frame.Interval(0), loop.Post, func() { w.paintPacer.Painted(frame.Interval(0)); paint(time.Time{}) })
	}
}

func (a windowHost) CancelPaint() { a.window.displayLink.Cancel(); a.window.paintPacer.Reset() }

// Copy the changed set before any callback can release the native view or touch.
func (h *nativeState) touch(view ui.UIView, set NSSet, kind events.EventType) {
	w, revision := h.bound, h.inputRevision
	if h.view.ID != view.ID || w == nil || w.Destroyed() || !h.foreground || !h.wanted.Load() {
		return
	}
	type sample struct {
		key       uint64
		timestamp time.Duration
		position  geometry.Point
	}
	var packet []sample
	objects := set.AllObjects()
	for i := uintptr(0); i < objects.Count(); i++ {
		t := Cast[ui.UITouch](objects.ObjectAtIndex(i))
		if t.Type() != ui.UITouchTypeDirect {
			continue
		}
		p := t.LocationInView(view)
		position := mobile.ClientPoint(geometry.Point{X: float32(p.X), Y: float32(p.Y)}, h.scale)
		packet = append(packet, sample{uint64(t.ID), time.Duration(t.Timestamp() * float64(time.Second)), position})
	}
	var points []events.PointerEvent
	for _, item := range packet {
		if h.view.ID != view.ID || h.bound != w || w.Destroyed() || h.inputRevision != revision {
			break
		}
		if e, ok := h.touches.Update(item.key, events.PointerEvent{Timestamp: item.timestamp, EventType: kind, Position: item.position}); ok {
			points = append(points, e)
		}
	}
	if len(points) != 0 {
		w.Source().PointerFrame(events.PointerFrameEvent{Points: points})
	}
}

func (h *nativeState) cancelTouches() {
	h.inputRevision++
	revision, w, all := h.inputRevision, h.bound, h.touches.Cancel()
	for _, e := range all {
		if w == nil || w.Destroyed() || h.bound != w || revision != h.inputRevision {
			break
		}
		w.Source().Pointer(e)
	}
}

// pendingImage owns at most one copied CGImage between drawing and main-thread
// submission. The native host clears it before releasing or replacing its View.
type pendingImage struct {
	mu         sync.Mutex
	pending    cg.CGImageRef
	generation uint64
	handle     uintptr
	scheduled  bool
}

func (h *nativeState) clearImage() {
	h.image.mu.Lock()
	if h.image.pending != 0 {
		cg.CGImageRelease(h.image.pending)
		h.image.pending = 0
	}
	h.image.mu.Unlock()
}

func (h *nativeState) present(handle uintptr, generation uint64, img image.Image) error {
	bitmap, ok := graphics.ToBitmap(img, graphics.PixelFormatRGBA)
	if !ok {
		bitmap = graphics.CopyToBitmap(img, graphics.PixelFormatRGBA, nil)
	}
	data := cf.CFDataCreate(0, bitmap.Pixels)
	if data == 0 {
		return fmt.Errorf("ios: allocate image data")
	}
	defer cf.CFRelease(cf.CFTypeRef(data))
	provider := cg.CGDataProviderCreateWithCFData(data)
	if provider == 0 {
		return fmt.Errorf("ios: allocate image provider")
	}
	defer cg.CGDataProviderRelease(provider)
	space := cg.CGColorSpaceCreateDeviceRGB()
	if space == 0 {
		return fmt.Errorf("ios: allocate color space")
	}
	defer cg.CGColorSpaceRelease(space)
	// Premultiplied RGBA bytes, big-endian component order. CFData copied the input.
	image := cg.CGImageCreate(uint(bitmap.Width), uint(bitmap.Height), 8, 32, uint(bitmap.Stride), space, cg.CGBitmapInfo(0x4001), provider, nil, false, 0)
	if image == 0 {
		return fmt.Errorf("ios: create image")
	}
	h.image.mu.Lock()
	if h.image.pending != 0 {
		cg.CGImageRelease(h.image.pending)
	}
	h.image.pending = image
	h.image.handle = handle
	h.image.generation = generation
	schedule := !h.image.scheduled
	h.image.scheduled = true
	h.image.mu.Unlock()
	if schedule {
		iosApplication.loop.Load().Post(h.commitImage)
	}
	return nil
}

func (h *nativeState) commitImage() {
	h.image.mu.Lock()
	img, handle, generation := h.image.pending, h.image.handle, h.image.generation
	h.image.pending = 0
	h.image.scheduled = false
	h.image.mu.Unlock()
	if img == 0 {
		return
	}
	defer cg.CGImageRelease(img)
	if h.bound != nil && h.view.ID != 0 && uintptr(h.view.ID) == handle && h.generation == generation {
		qc.CATransactionClassId.Begin()
		qc.CATransactionClassId.SetDisableActions(true)
		Cast[qc.CALayer](h.view.Layer()).SetContents(ID(img))
		qc.CATransactionClassId.Commit()
	}
}

var _ common.WindowInputPanel = (*Window)(nil)

func (w *Window) InputPanelState() (common.InputPanelState, error) {
	if w.Destroyed() || w.state.bound != w || !w.state.foreground || w.state.scene.ID == 0 {
		return common.InputPanelState{}, common.ErrUnavailable
	}
	return w.panel.State()
}

func (h *nativeState) refreshInputPanel() {
	w := h.bound
	if w == nil || w.Destroyed() {
		return
	}
	view, scene := h.view, h.scene
	s, err := h.readInputPanel()
	if h.bound != w || w.Destroyed() || h.scene.ID != scene.ID || h.view.ID != view.ID {
		return
	}
	if w.panel.Update(s, err) {
		w.Source().InputPanelChanged()
	}
}

func (h *nativeState) readInputPanel() (common.InputPanelState, error) {
	if h.scene.ID == 0 || !h.foreground || !h.view.Valid() || !h.window.Valid() ||
		h.view.Window().ID != h.window.ID || h.width <= 0 || h.height <= 0 || h.scale <= 0 {
		return common.InputPanelState{}, common.ErrUnavailable
	}
	guide := h.view.KeyboardLayoutGuide()
	if !guide.Valid() {
		return common.InputPanelState{}, common.ErrUnavailable
	}
	bounds := h.view.Bounds()
	if int32(math.Round(bounds.Size.Width*float64(h.scale))) != h.width || int32(math.Round(bounds.Size.Height*float64(h.scale))) != h.height {
		return common.InputPanelState{}, common.ErrUnavailable
	}
	frame := guide.LayoutFrame()
	height := float32(frame.Size.Height)
	if !guide.RespondsToSelector("setUsesBottomSafeArea:") {
		// Before iOS 17 a hidden guide still covers the home indicator.
		safe := h.view.SafeAreaLayoutGuide().LayoutFrame()
		if frame.Origin.Y >= safe.Origin.Y+safe.Size.Height {
			height = 0
		}
	}
	scale := h.scale
	if v := common.GetPreferScale(); v > 0 {
		scale = v
	}
	return keyboardGuideState(geometry.Rect(float32(frame.Origin.X-bounds.Origin.X), float32(frame.Origin.Y-bounds.Origin.Y), float32(frame.Size.Width), height),
		geometry.Size{Width: float32(bounds.Size.Width), Height: float32(bounds.Size.Height)}, h.scale/scale)
}

// The layout guide is view-local, in points. Only a full-width bottom
// obstruction reserves an edge. Keep floating keyboards as local rectangles.
func keyboardGuideState(frame geometry.Rectangle, size geometry.Size, factor float32) (common.InputPanelState, error) {
	for _, v := range []float32{frame.X, frame.Y, frame.Width, frame.Height, size.Width, size.Height, factor} {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return common.InputPanelState{}, common.ErrUnavailable
		}
	}
	if size.Width <= 0 || size.Height <= 0 || factor <= 0 || frame.Width < 0 || frame.Height < 0 {
		return common.InputPanelState{}, common.ErrUnavailable
	}
	s := common.InputPanelState{Visibility: common.InputPanelHidden, OccludedRects: []geometry.Rectangle{}}
	if frame.Height == 0 || frame.Width == 0 {
		return s, nil
	}
	r := frame.Intersect(geometry.Rectangle{Size: size})
	if r.Width <= 0 || r.Height <= 0 {
		s.Visibility = common.InputPanelUnknown
		return s, nil
	}
	s.Visibility = common.InputPanelVisible
	s.OccludedRects = append(s.OccludedRects, r.Scale(factor))
	if r.X == 0 && r.Width == size.Width && frame.Y+frame.Height >= size.Height {
		s.Insets.Bottom = size.Height*factor - r.Y*factor
	}
	return s, nil
}
