package uikit

import (
	"fmt"
	"unsafe"

	"github.com/ebitengine/purego/objc"
	"github.com/goexlib/cgo"
	cg "github.com/golang-gui/goui/platform/darwin/frameworks/core_graphics"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/foundation"
	"github.com/golang-gui/goui/platform/darwin/frameworks/utils"
)

var framework utils.Framework
var message uintptr
var fnUIApplicationMain func(int32, uintptr, ID, ID) int32

func InitUIKit() (err error) {
	framework, err = utils.LoadSystemFramework("UIKit")
	if err != nil {
		return
	}
	message, err = cgo.Dlsym(cgo.RTLD_DEFAULT, "objc_msgSend")
	if err != nil {
		return
	}
	if err = framework.LoadFunctions([]utils.Function{{Name: "UIApplicationMain", PFunc: &fnUIApplicationMain}}); err != nil {
		return
	}
	if err = framework.LoadConstants([]utils.Constant{
		utils.Const[NSString]{Name: "UIKeyboardDidShowNotification", PVar: &UIKeyboardDidShowNotification},
		utils.Const[NSString]{Name: "UIKeyboardDidHideNotification", PVar: &UIKeyboardDidHideNotification},
		utils.Const[NSString]{Name: "UIKeyboardDidChangeFrameNotification", PVar: &UIKeyboardDidChangeFrameNotification},
		utils.Const[NSString]{Name: "UIFontTextStyleBody", PVar: &UIFontTextStyleBody},
	}); err != nil {
		return
	}
	initUIResponder()
	initUIPasteboard()
	initUIEditMenu()
	initUIApplication()
	initUIApplicationDelegate()
	initUIWindowSceneDelegate()
	initUIView()
	initUILayoutGuide()
	initUITouch()
	initUIWindow()
	initUIViewController()
	initUIKey()
	initUIScreen()
	initUITraitCollection()
	initUIColor()
	initUIFont()
	return
}

func UIApplicationMain(argc int32, argv uintptr, principal, delegate NSString) int32 {
	return fnUIApplicationMain(argc, argv, principal.ID, delegate.ID)
}

var (
	UIKeyboardDidShowNotification        NSString
	UIKeyboardDidHideNotification        NSString
	UIKeyboardDidChangeFrameNotification NSString
)

// UIResponder

var UIResponderClassId UIResponderClass

type UIResponderClass struct{ NSObjectClass }
type UIResponder struct{ NSObject }

func initUIResponder() { UIResponderClassId.Class = objc.GetClass("UIResponder") }

// UIApplication

var UIApplicationClassId UIApplicationClass
var UIApplicationSel struct{ SharedApplication objc.SEL }

type UIApplicationClass struct{ UIResponderClass }
type UIApplication struct{ UIResponder }

func initUIApplication() {
	UIApplicationClassId.Class = objc.GetClass("UIApplication")
	UIApplicationSel.SharedApplication = objc.RegisterName("sharedApplication")
}

func (c UIApplicationClass) SharedApplication() UIApplication {
	return Cast[UIApplication](c.Send(UIApplicationSel.SharedApplication))
}

// UIApplicationDelegate

var UIApplicationDelegateSel struct{ ApplicationDidFinishLaunchingWithOptions objc.SEL }

type UIApplicationDelegateClass struct{ UIResponderClass }
type UIApplicationDelegate struct{ UIResponder }

// UIApplicationDelegateOverride implements optional UIApplicationDelegate methods.
// Callback arguments are borrowed. Callbacks run synchronously on the native
// calling thread; the caller owns application policy and thread affinity.
type UIApplicationDelegateOverride struct {
	ApplicationDidFinishLaunchingWithOptions func(self UIApplicationDelegate, application UIApplication, options NSDictionary) bool
}

func initUIApplicationDelegate() {
	UIApplicationDelegateSel.ApplicationDidFinishLaunchingWithOptions = objc.RegisterName("application:didFinishLaunchingWithOptions:")
}

// ImplementUIApplicationDelegate registers a UIResponder subclass conforming to
// UIApplicationDelegate. Nil overrides leave optional methods unimplemented.
func ImplementUIApplicationDelegate(className string, override UIApplicationDelegateOverride) (class UIApplicationDelegateClass, err error) {
	protocol := objc.GetProtocol("UIApplicationDelegate")
	if protocol == nil {
		return class, fmt.Errorf("uikit: missing protocol UIApplicationDelegate")
	}
	methods := make([]objc.MethodDef, 0, 1)
	if override.ApplicationDidFinishLaunchingWithOptions != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: UIApplicationDelegateSel.ApplicationDidFinishLaunchingWithOptions,
			Fn: func(self objc.ID, _ objc.SEL, application, options objc.ID) bool {
				return override.ApplicationDidFinishLaunchingWithOptions(Cast[UIApplicationDelegate](self), Cast[UIApplication](application), Cast[NSDictionary](options))
			},
		})
	}
	class.Class, err = objc.RegisterClass(className, UIResponderClassId.Class, []*objc.Protocol{protocol}, nil, methods)
	return
}

func (c UIApplicationDelegateClass) Alloc() UIApplicationDelegate {
	return Cast[UIApplicationDelegate](c.Send(NSObjectSel.Alloc))
}

// UIScene

// Scene callback arguments are borrowed; storing one beyond its callback needs
// an owned reference. These wrappers do not add window-management policy.
type UIScene struct{ NSObject }
type UIWindowScene struct{ UIScene }
type UISceneSession struct{ NSObject }
type UISceneConnectionOptions struct{ NSObject }

// UIWindowSceneDelegate

var UIWindowSceneDelegateSel struct {
	SceneWillConnectToSessionOptions objc.SEL
	SceneWillEnterForeground         objc.SEL
	SceneDidEnterBackground          objc.SEL
	SceneDidBecomeActive             objc.SEL
	SceneWillResignActive            objc.SEL
	SceneDidDisconnect               objc.SEL
}

type UIWindowSceneDelegateClass struct{ UIResponderClass }
type UIWindowSceneDelegate struct{ UIResponder }

// UIWindowSceneDelegateOverride includes the lifecycle methods inherited from
// UISceneDelegate. Arguments are borrowed and delivered synchronously; the
// caller decides which Scene it owns and how its lifecycle affects resources.
type UIWindowSceneDelegateOverride struct {
	SceneWillConnectToSessionOptions func(self UIWindowSceneDelegate, scene UIScene, session UISceneSession, options UISceneConnectionOptions)
	SceneWillEnterForeground         func(self UIWindowSceneDelegate, scene UIScene)
	SceneDidEnterBackground          func(self UIWindowSceneDelegate, scene UIScene)
	SceneDidBecomeActive             func(self UIWindowSceneDelegate, scene UIScene)
	SceneWillResignActive            func(self UIWindowSceneDelegate, scene UIScene)
	SceneDidDisconnect               func(self UIWindowSceneDelegate, scene UIScene)
}

func initUIWindowSceneDelegate() {
	UIWindowSceneDelegateSel.SceneWillConnectToSessionOptions = objc.RegisterName("scene:willConnectToSession:options:")
	UIWindowSceneDelegateSel.SceneWillEnterForeground = objc.RegisterName("sceneWillEnterForeground:")
	UIWindowSceneDelegateSel.SceneDidEnterBackground = objc.RegisterName("sceneDidEnterBackground:")
	UIWindowSceneDelegateSel.SceneDidBecomeActive = objc.RegisterName("sceneDidBecomeActive:")
	UIWindowSceneDelegateSel.SceneWillResignActive = objc.RegisterName("sceneWillResignActive:")
	UIWindowSceneDelegateSel.SceneDidDisconnect = objc.RegisterName("sceneDidDisconnect:")
}

// ImplementUIWindowSceneDelegate registers a UIResponder subclass conforming to
// UIWindowSceneDelegate. It does not create Scenes or retain callback arguments.
func ImplementUIWindowSceneDelegate(className string, override UIWindowSceneDelegateOverride) (class UIWindowSceneDelegateClass, err error) {
	protocol := objc.GetProtocol("UIWindowSceneDelegate")
	if protocol == nil {
		return class, fmt.Errorf("uikit: missing protocol UIWindowSceneDelegate")
	}
	methods := make([]objc.MethodDef, 0, 6)
	if override.SceneWillConnectToSessionOptions != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: UIWindowSceneDelegateSel.SceneWillConnectToSessionOptions,
			Fn: func(self objc.ID, _ objc.SEL, scene, session, options objc.ID) {
				override.SceneWillConnectToSessionOptions(Cast[UIWindowSceneDelegate](self), Cast[UIScene](scene), Cast[UISceneSession](session), Cast[UISceneConnectionOptions](options))
			},
		})
	}
	if override.SceneWillEnterForeground != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: UIWindowSceneDelegateSel.SceneWillEnterForeground,
			Fn: func(self objc.ID, _ objc.SEL, scene objc.ID) {
				override.SceneWillEnterForeground(Cast[UIWindowSceneDelegate](self), Cast[UIScene](scene))
			},
		})
	}
	if override.SceneDidEnterBackground != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: UIWindowSceneDelegateSel.SceneDidEnterBackground,
			Fn: func(self objc.ID, _ objc.SEL, scene objc.ID) {
				override.SceneDidEnterBackground(Cast[UIWindowSceneDelegate](self), Cast[UIScene](scene))
			},
		})
	}
	if override.SceneDidBecomeActive != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: UIWindowSceneDelegateSel.SceneDidBecomeActive,
			Fn: func(self objc.ID, _ objc.SEL, scene objc.ID) {
				override.SceneDidBecomeActive(Cast[UIWindowSceneDelegate](self), Cast[UIScene](scene))
			},
		})
	}
	if override.SceneWillResignActive != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: UIWindowSceneDelegateSel.SceneWillResignActive,
			Fn: func(self objc.ID, _ objc.SEL, scene objc.ID) {
				override.SceneWillResignActive(Cast[UIWindowSceneDelegate](self), Cast[UIScene](scene))
			},
		})
	}
	if override.SceneDidDisconnect != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: UIWindowSceneDelegateSel.SceneDidDisconnect,
			Fn: func(self objc.ID, _ objc.SEL, scene objc.ID) {
				override.SceneDidDisconnect(Cast[UIWindowSceneDelegate](self), Cast[UIScene](scene))
			},
		})
	}
	class.Class, err = objc.RegisterClass(className, UIResponderClassId.Class, []*objc.Protocol{protocol}, nil, methods)
	return
}

func (c UIWindowSceneDelegateClass) Alloc() UIWindowSceneDelegate {
	return Cast[UIWindowSceneDelegate](c.Send(NSObjectSel.Alloc))
}

// UIView

var UIViewClassId UIViewClass
var UIViewSel struct{ InitWithFrame, Bounds, Layer, Window, SafeAreaLayoutGuide, KeyboardLayoutGuide, SafeAreaInsetsDidChange, SetHidden, Hidden, SetContentScaleFactor, SetBackgroundColor, SetMultipleTouchEnabled, TouchesBegan, TouchesMoved, TouchesEnded, TouchesCancelled objc.SEL }

type UIViewClass struct{ UIResponderClass }
type UIView struct{ UIResponder }

func initUIView() {
	UIViewClassId.Class = objc.GetClass("UIView")
	UIViewSel.InitWithFrame = objc.RegisterName("initWithFrame:")
	UIViewSel.SetMultipleTouchEnabled = objc.RegisterName("setMultipleTouchEnabled:")
	UIViewSel.TouchesBegan = objc.RegisterName("touchesBegan:withEvent:")
	UIViewSel.TouchesMoved = objc.RegisterName("touchesMoved:withEvent:")
	UIViewSel.TouchesEnded = objc.RegisterName("touchesEnded:withEvent:")
	UIViewSel.TouchesCancelled = objc.RegisterName("touchesCancelled:withEvent:")
	UIViewSel.Bounds = objc.RegisterName("bounds")
	UIViewSel.Window = objc.RegisterName("window")
	UIViewSel.SafeAreaLayoutGuide = objc.RegisterName("safeAreaLayoutGuide")
	UIViewSel.KeyboardLayoutGuide = objc.RegisterName("keyboardLayoutGuide")
	UIViewSel.SafeAreaInsetsDidChange = objc.RegisterName("safeAreaInsetsDidChange")
	UIViewSel.Layer = objc.RegisterName("layer")
	UIViewSel.SetHidden = objc.RegisterName("setHidden:")
	UIViewSel.Hidden = objc.RegisterName("isHidden")
	UIViewSel.SetContentScaleFactor = objc.RegisterName("setContentScaleFactor:")
	UIViewSel.SetBackgroundColor = objc.RegisterName("setBackgroundColor:")
}

func (c UIViewClass) Alloc() UIView { return Cast[UIView](c.Send(NSObjectSel.Alloc)) }
func (v UIView) InitWithFrame(rect cg.CGRect) UIView {
	return Cast[UIView](cgo.CallRet[ID](message, v.ID, UIViewSel.InitWithFrame, rect))
}
func (v UIView) Bounds() cg.CGRect { return cgo.CallRet[cg.CGRect](message, v.ID, UIViewSel.Bounds) }
func (v UIView) Window() UIWindow  { return Cast[UIWindow](v.Send(UIViewSel.Window)) }
func (v UIView) KeyboardLayoutGuide() UIKeyboardLayoutGuide {
	return Cast[UIKeyboardLayoutGuide](v.Send(UIViewSel.KeyboardLayoutGuide))
}
func (v UIView) SafeAreaLayoutGuide() UILayoutGuide {
	return Cast[UILayoutGuide](v.Send(UIViewSel.SafeAreaLayoutGuide))
}
func (v UIView) Layer() ID             { return v.Send(UIViewSel.Layer) }
func (v UIView) SetHidden(hidden bool) { v.Send(UIViewSel.SetHidden, hidden) }
func (v UIView) Hidden() bool          { return objc.Send[bool](v.ID, UIViewSel.Hidden) }
func (v UIView) SetContentScaleFactor(scale float64) {
	cgo.Call(message, v.ID, UIViewSel.SetContentScaleFactor, scale)
}

func (v UIView) SetBackgroundColor(color UIColor) { v.Send(UIViewSel.SetBackgroundColor, color.ID) }

// UIViewOverride receives borrowed touch sets synchronously on UIKit's thread.
// A subclass owns the decision whether to invoke superclass implementations.
type UIViewOverride struct {
	EditMenu                *UIViewEditMenuOverride
	SafeAreaInsetsDidChange func(UIView)
	TouchesBegan            func(UIView, NSSet, UIEvent)
	TouchesMoved            func(UIView, NSSet, UIEvent)
	TouchesEnded            func(UIView, NSSet, UIEvent)
	TouchesCancelled        func(UIView, NSSet, UIEvent)
}

func ImplementUIView(name string, override UIViewOverride) (class UIViewClass, err error) {
	var methods []objc.MethodDef
	if override.EditMenu != nil && UIEditMenuInteractionClassId.Class != 0 {
		methods = append(methods, override.EditMenu.methods()...)
	}
	if override.SafeAreaInsetsDidChange != nil {
		methods = append(methods, objc.MethodDef{Cmd: UIViewSel.SafeAreaInsetsDidChange, Fn: func(self objc.ID, _ objc.SEL) {
			override.SafeAreaInsetsDidChange(Cast[UIView](self))
		}})
	}
	for _, item := range []struct {
		sel objc.SEL
		fn  func(UIView, NSSet, UIEvent)
	}{
		{UIViewSel.TouchesBegan, override.TouchesBegan}, {UIViewSel.TouchesMoved, override.TouchesMoved},
		{UIViewSel.TouchesEnded, override.TouchesEnded}, {UIViewSel.TouchesCancelled, override.TouchesCancelled},
	} {
		if item.fn == nil {
			continue
		}
		fn := item.fn
		methods = append(methods, objc.MethodDef{Cmd: item.sel, Fn: func(self objc.ID, _ objc.SEL, touches, event objc.ID) {
			fn(Cast[UIView](self), Cast[NSSet](touches), Cast[UIEvent](event))
		}})
	}
	class.Class, err = objc.RegisterClass(name, UIViewClassId.Class, nil, nil, methods)
	return
}
func (v UIView) SetMultipleTouchEnabled(enabled bool) {
	v.Send(UIViewSel.SetMultipleTouchEnabled, enabled)
}

// UILayoutGuide

type UILayoutGuide struct{ NSObject }

type UIKeyboardLayoutGuide struct{ UILayoutGuide }

var UILayoutGuideSel struct{ LayoutFrame, SetFollowsUndockedKeyboard, SetUsesBottomSafeArea objc.SEL }

func (g UIKeyboardLayoutGuide) SetFollowsUndockedKeyboard(value bool) {
	g.Send(UILayoutGuideSel.SetFollowsUndockedKeyboard, value)
}

// SetUsesBottomSafeArea requires iOS 17.
func (g UIKeyboardLayoutGuide) SetUsesBottomSafeArea(value bool) {
	g.Send(UILayoutGuideSel.SetUsesBottomSafeArea, value)
}

func initUILayoutGuide() {
	UILayoutGuideSel.LayoutFrame = objc.RegisterName("layoutFrame")
	UILayoutGuideSel.SetFollowsUndockedKeyboard = objc.RegisterName("setFollowsUndockedKeyboard:")
	UILayoutGuideSel.SetUsesBottomSafeArea = objc.RegisterName("setUsesBottomSafeArea:")
}

func (g UILayoutGuide) LayoutFrame() cg.CGRect {
	return cgo.CallRet[cg.CGRect](message, g.ID, UILayoutGuideSel.LayoutFrame)
}

// UITouch and UIEvent

type UITouch struct{ NSObject }
type UIEvent struct{ NSObject }

var UITouchSel struct{ Type, LocationInView, Timestamp objc.SEL }

const UITouchTypeDirect NSInteger = 0

func initUITouch() {
	UITouchSel.Timestamp = objc.RegisterName("timestamp")
	UITouchSel.Type = objc.RegisterName("type")
	UITouchSel.LocationInView = objc.RegisterName("locationInView:")
}
func (t UITouch) Timestamp() float64 { return objc.Send[float64](t.ID, UITouchSel.Timestamp) }

func (t UITouch) Type() NSInteger { return objc.Send[NSInteger](t.ID, UITouchSel.Type) }
func (t UITouch) LocationInView(view UIView) cg.CGPoint {
	return cgo.CallRet[cg.CGPoint](message, t.ID, UITouchSel.LocationInView, view.ID)
}

// UIWindow

var UIWindowClassId UIWindowClass
var UIWindowSel struct{ InitWithWindowScene, SetRootViewController, MakeKeyAndVisible, Screen, IsKeyWindow objc.SEL }

type UIWindowClass struct{ UIViewClass }
type UIWindow struct{ UIView }

func initUIWindow() {
	UIWindowClassId.Class = objc.GetClass("UIWindow")
	UIWindowSel.InitWithWindowScene = objc.RegisterName("initWithWindowScene:")
	UIWindowSel.SetRootViewController = objc.RegisterName("setRootViewController:")
	UIWindowSel.MakeKeyAndVisible = objc.RegisterName("makeKeyAndVisible")
	UIWindowSel.Screen = objc.RegisterName("screen")
	UIWindowSel.IsKeyWindow = objc.RegisterName("isKeyWindow")
}

func (c UIWindowClass) Alloc() UIWindow { return Cast[UIWindow](c.Send(NSObjectSel.Alloc)) }
func (w UIWindow) InitWithWindowScene(scene UIWindowScene) UIWindow {
	return Cast[UIWindow](w.Send(UIWindowSel.InitWithWindowScene, scene.ID))
}
func (w UIWindow) SetRootViewController(controller UIViewController) {
	w.Send(UIWindowSel.SetRootViewController, controller.ID)
}
func (w UIWindow) MakeKeyAndVisible() { w.Send(UIWindowSel.MakeKeyAndVisible) }
func (w UIWindow) Screen() UIScreen   { return Cast[UIScreen](w.Send(UIWindowSel.Screen)) }
func (w UIWindow) IsKeyWindow() bool  { return objc.Send[bool](w.ID, UIWindowSel.IsKeyWindow) }

// UIViewController

var UIViewControllerClassId UIViewControllerClass
var UIViewControllerSel struct{ View, SetView, ViewDidLayoutSubviews, KeyboardChanged objc.SEL }

type UIViewControllerClass struct{ UIResponderClass }
type UIViewController struct{ UIResponder }

// UIViewControllerOverride overrides native methods without automatically
// invoking their superclass implementation. The subclass owns that decision.
type UIViewControllerOverride struct {
	// KeyPress returns true to consume the press. Release and cancellation end a press.
	KeyPress              func(UIViewController, UIKey, bool) bool
	ViewDidLayoutSubviews func(self UIViewController)
	KeyboardChanged       func(self UIViewController)
}

func initUIViewController() {
	UIViewControllerClassId.Class = objc.GetClass("UIViewController")
	UIViewControllerSel.KeyboardChanged = objc.RegisterName("gouiKeyboardChanged:")
	UIViewControllerSel.View = objc.RegisterName("view")
	UIViewControllerSel.SetView = objc.RegisterName("setView:")
	UIViewControllerSel.ViewDidLayoutSubviews = objc.RegisterName("viewDidLayoutSubviews")
}

// ImplementUIViewController registers a UIViewController subclass. Callbacks
// receive borrowed objects and execute synchronously on the native caller.
func ImplementUIViewController(className string, override UIViewControllerOverride) (class UIViewControllerClass, err error) {
	methods := make([]objc.MethodDef, 0, 1)
	if override.KeyPress != nil {
		methods = append(methods, keyPressMethods(override.KeyPress)...)
	}
	if override.KeyboardChanged != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: UIViewControllerSel.KeyboardChanged,
			Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
				override.KeyboardChanged(Cast[UIViewController](self))
			},
		})
	}
	if override.ViewDidLayoutSubviews != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: UIViewControllerSel.ViewDidLayoutSubviews,
			Fn: func(self objc.ID, _ objc.SEL) {
				override.ViewDidLayoutSubviews(Cast[UIViewController](self))
			},
		})
	}
	class.Class, err = objc.RegisterClass(className, UIViewControllerClassId.Class, nil, nil, methods)
	return
}

func (c UIViewControllerClass) Alloc() UIViewController {
	return Cast[UIViewController](c.Send(NSObjectSel.Alloc))
}
func (v UIViewController) Init() UIViewController {
	return Cast[UIViewController](v.Send(NSObjectSel.Init))
}
func (v UIViewController) View() UIView        { return Cast[UIView](v.Send(UIViewControllerSel.View)) }
func (v UIViewController) SetView(view UIView) { v.Send(UIViewControllerSel.SetView, view.ID) }

// UIScreen

var UIScreenClassId UIScreenClass
var UIScreenSel struct{ MainScreen, Scale, TraitCollection, MaximumFramesPerSecond objc.SEL }

type UIScreenClass struct{ NSObjectClass }
type UIScreen struct{ NSObject }

func initUIScreen() {
	UIScreenClassId.Class = objc.GetClass("UIScreen")
	UIScreenSel.MaximumFramesPerSecond = objc.RegisterName("maximumFramesPerSecond")
	UIScreenSel.MainScreen = objc.RegisterName("mainScreen")
	UIScreenSel.Scale = objc.RegisterName("scale")
	UIScreenSel.TraitCollection = objc.RegisterName("traitCollection")
}

func (c UIScreenClass) MainScreen() UIScreen { return Cast[UIScreen](c.Send(UIScreenSel.MainScreen)) }
func (s UIScreen) Scale() float64            { return cgo.CallRet[float64](message, s.ID, UIScreenSel.Scale) }
func (s UIScreen) MaximumFramesPerSecond() int {
	return objc.Send[int](s.ID, UIScreenSel.MaximumFramesPerSecond)
}

// TraitCollection returns borrowed traits of the screen, independent of a
// window or view's overrideUserInterfaceStyle.
func (s UIScreen) TraitCollection() UITraitCollection {
	return Cast[UITraitCollection](s.Send(UIScreenSel.TraitCollection))
}

// UITraitCollection

type UIUserInterfaceStyle NSInteger

const (
	UIUserInterfaceStyleUnspecified UIUserInterfaceStyle = 0
	UIUserInterfaceStyleLight       UIUserInterfaceStyle = 1
	UIUserInterfaceStyleDark        UIUserInterfaceStyle = 2
)

type UITraitCollection struct{ NSObject }

var UITraitCollectionSel struct{ UserInterfaceStyle objc.SEL }

func initUITraitCollection() {
	UITraitCollectionSel.UserInterfaceStyle = objc.RegisterName("userInterfaceStyle")
}
func (t UITraitCollection) UserInterfaceStyle() UIUserInterfaceStyle {
	return objc.Send[UIUserInterfaceStyle](t.ID, UITraitCollectionSel.UserInterfaceStyle)
}

// UIColor

var UIColorClassId UIColorClass
var UIColorSel struct{ BlackColor objc.SEL }

type UIColorClass struct{ NSObjectClass }
type UIColor struct{ NSObject }

func initUIColor() {
	UIColorClassId.Class = objc.GetClass("UIColor")
	UIColorSel.BlackColor = objc.RegisterName("blackColor")
}

func (c UIColorClass) BlackColor() UIColor { return Cast[UIColor](c.Send(UIColorSel.BlackColor)) }

// UIFont

var UIFontClassId UIFontClass
var UIFontTextStyleBody NSString
var UIFontSel struct{ PreferredFontForTextStyle, FamilyName, PointSize objc.SEL }

type UIFontClass struct{ NSObjectClass }
type UIFont struct{ NSObject }

func initUIFont() {
	UIFontClassId.Class = objc.GetClass("UIFont")
	UIFontSel.PreferredFontForTextStyle = objc.RegisterName("preferredFontForTextStyle:")
	UIFontSel.FamilyName = objc.RegisterName("familyName")
	UIFontSel.PointSize = objc.RegisterName("pointSize")
}

// PreferredFontForTextStyle returns a borrowed font reflecting the preferred
// content size category at the time of the query.
func (c UIFontClass) PreferredFontForTextStyle(style NSString) UIFont {
	return Cast[UIFont](c.Send(UIFontSel.PreferredFontForTextStyle, style.ID))
}
func (f UIFont) FamilyName() NSString { return Cast[NSString](f.Send(UIFontSel.FamilyName)) }
func (f UIFont) PointSize() cg.CGFloat {
	return cgo.CallRet[cg.CGFloat](message, f.ID, UIFontSel.PointSize)
}

type UIPasteboardClass struct{ NSObjectClass }
type UIPasteboard struct{ NSObject }

var UIPasteboardClassId UIPasteboardClass
var UIPasteboardSel struct {
	GeneralPasteboard, ChangeCount, String, SetString, HasStrings, DataForType, SetItems objc.SEL
}

func initUIPasteboard() {
	UIPasteboardClassId.Class = objc.GetClass("UIPasteboard")
	UIPasteboardSel.GeneralPasteboard = objc.RegisterName("generalPasteboard")
	UIPasteboardSel.ChangeCount = objc.RegisterName("changeCount")
	UIPasteboardSel.String = objc.RegisterName("string")
	UIPasteboardSel.SetString = objc.RegisterName("setString:")
	UIPasteboardSel.HasStrings = objc.RegisterName("hasStrings")
	UIPasteboardSel.DataForType = objc.RegisterName("dataForPasteboardType:")
	UIPasteboardSel.SetItems = objc.RegisterName("setItems:options:")
}

func (c UIPasteboardClass) GeneralPasteboard() UIPasteboard {
	return Cast[UIPasteboard](c.Send(UIPasteboardSel.GeneralPasteboard))
}

func (p UIPasteboard) ChangeCount() NSInteger {
	return objc.Send[NSInteger](p.ID, UIPasteboardSel.ChangeCount)
}

func (p UIPasteboard) String() NSString { return Cast[NSString](p.Send(UIPasteboardSel.String)) }

func (p UIPasteboard) HasStrings() bool { return objc.Send[bool](p.ID, UIPasteboardSel.HasStrings) }

func (p UIPasteboard) SetString(s NSString) { p.Send(UIPasteboardSel.SetString, s.ID) }

func (p UIPasteboard) DataForType(typ NSString) NativeData {
	return Cast[NativeData](p.Send(UIPasteboardSel.DataForType, typ.ID))
}

func (p UIPasteboard) SetItems(items NSArray, options NSDictionary) {
	p.Send(UIPasteboardSel.SetItems, items.ID, options.ID)
}

type UIEditMenuInteraction struct{ NSObject }
type UIEditMenuInteractionClass struct{ NSObjectClass }
type UIEditMenuConfiguration struct{ NSObject }
type UIEditMenuConfigurationClass struct{ NSObjectClass }
type UIMenu struct{ NSObject }
type UIMenuClass struct{ NSObjectClass }

var UIEditMenuInteractionClassId UIEditMenuInteractionClass
var UIEditMenuConfigurationClassId UIEditMenuConfigurationClass
var UIMenuClassId UIMenuClass
var UIEditMenuSel struct {
	Init, Present, Dismiss, Configuration, Suggested, WillDismiss                     objc.SEL
	AddInteraction, RemoveInteraction, CanBecome, Become, Resign, IsFirst, CanPerform objc.SEL
	Cut, Copy, Paste, SelectAll, MenuWithChildren, Children, Action                   objc.SEL
}

func initUIEditMenu() {
	UIEditMenuInteractionClassId.Class = objc.GetClass("UIEditMenuInteraction")
	UIEditMenuConfigurationClassId.Class = objc.GetClass("UIEditMenuConfiguration")
	UIMenuClassId.Class = objc.GetClass("UIMenu")
	s := &UIEditMenuSel
	s.Init = objc.RegisterName("initWithDelegate:")
	s.Present = objc.RegisterName("presentEditMenuWithConfiguration:")
	s.Dismiss = objc.RegisterName("dismissMenu")
	s.Configuration = objc.RegisterName("configurationWithIdentifier:sourcePoint:")
	s.Suggested = objc.RegisterName("editMenuInteraction:menuForConfiguration:suggestedActions:")
	s.WillDismiss = objc.RegisterName("editMenuInteraction:willDismissMenuForConfiguration:animator:")
	s.AddInteraction = objc.RegisterName("addInteraction:")
	s.RemoveInteraction = objc.RegisterName("removeInteraction:")
	s.CanBecome = objc.RegisterName("canBecomeFirstResponder")
	s.Become = objc.RegisterName("becomeFirstResponder")
	s.Resign = objc.RegisterName("resignFirstResponder")
	s.IsFirst = objc.RegisterName("isFirstResponder")
	s.CanPerform = objc.RegisterName("canPerformAction:withSender:")
	s.Cut = objc.RegisterName("cut:")
	s.Copy = objc.RegisterName("copy:")
	s.Paste = objc.RegisterName("paste:")
	s.SelectAll = objc.RegisterName("selectAll:")
	s.MenuWithChildren = objc.RegisterName("menuWithChildren:")
	s.Children = objc.RegisterName("children")
	s.Action = objc.RegisterName("action")
}

func (c UIEditMenuInteractionClass) New(delegate UIView) UIEditMenuInteraction {
	return Cast[UIEditMenuInteraction](c.Alloc().Send(UIEditMenuSel.Init, delegate.ID))
}

func (c UIEditMenuConfigurationClass) Configuration(point cg.CGPoint) UIEditMenuConfiguration {
	return Cast[UIEditMenuConfiguration](cgo.CallRet[ID](message, c.Class, UIEditMenuSel.Configuration, ID(0), point))
}

func (i UIEditMenuInteraction) Present(config UIEditMenuConfiguration) {
	i.Send(UIEditMenuSel.Present, config.ID)
}

func (i UIEditMenuInteraction) Dismiss() { i.Send(UIEditMenuSel.Dismiss) }

func (v UIView) AddInteraction(i UIEditMenuInteraction) { v.Send(UIEditMenuSel.AddInteraction, i.ID) }
func (v UIView) RemoveInteraction(i UIEditMenuInteraction) {
	v.Send(UIEditMenuSel.RemoveInteraction, i.ID)
}
func (r UIResponder) BecomeFirstResponder() bool { return objc.Send[bool](r.ID, UIEditMenuSel.Become) }
func (r UIResponder) ResignFirstResponder() bool { return objc.Send[bool](r.ID, UIEditMenuSel.Resign) }
func (r UIResponder) IsFirstResponder() bool     { return objc.Send[bool](r.ID, UIEditMenuSel.IsFirst) }

func (c UIMenuClass) MenuWithChildren(children NSArray) UIMenu {
	return Cast[UIMenu](c.Send(UIEditMenuSel.MenuWithChildren, children.ID))
}

// FindCommand preserves UIKit's standard command objects, including commands
// nested in inline submenus.
func FindCommand(elements NSArray, action SEL) ID {
	for i, n := uintptr(0), elements.Count(); i < n; i++ {
		item := Cast[NSObject](elements.ObjectAtIndex(i))
		if item.RespondsToSelector("children") {
			if cmd := FindCommand(Cast[NSArray](item.Send(UIEditMenuSel.Children)), action); cmd != 0 {
				return cmd
			}
		} else if item.RespondsToSelector("action") && objc.Send[SEL](item.ID, UIEditMenuSel.Action) == action {
			return item.ID
		}
	}
	return 0
}

type UIViewEditMenuOverride struct {
	CanBecome   func(UIView) bool
	CanPerform  func(UIView, SEL, ID) bool
	Perform     func(UIView, SEL)
	Suggested   func(UIView, UIEditMenuInteraction, NSArray) UIMenu
	WillDismiss func(UIView, UIEditMenuInteraction)
}

func (o *UIViewEditMenuOverride) methods() []objc.MethodDef {
	s := UIEditMenuSel
	methods := []objc.MethodDef{
		{Cmd: s.CanBecome, Fn: func(self ID, _ SEL) bool { return o.CanBecome(Cast[UIView](self)) }},
		{Cmd: s.CanPerform, Fn: func(self ID, _ SEL, action SEL, sender ID) bool {
			return o.CanPerform(Cast[UIView](self), action, sender)
		}},
		{Cmd: s.Suggested, Fn: func(self ID, _ SEL, interaction, config, actions ID) ID {
			return o.Suggested(Cast[UIView](self), Cast[UIEditMenuInteraction](interaction), Cast[NSArray](actions)).ID
		}},
		{Cmd: s.WillDismiss, Fn: func(self ID, _ SEL, interaction, config, animator ID) {
			o.WillDismiss(Cast[UIView](self), Cast[UIEditMenuInteraction](interaction))
		}},
	}
	for _, action := range []SEL{s.Cut, s.Copy, s.Paste, s.SelectAll} {
		methods = append(methods, objc.MethodDef{Cmd: action, Fn: func(self ID, cmd SEL, sender ID) {
			o.Perform(Cast[UIView](self), cmd)
		}})
	}
	return methods
}

// UITextInputOverride uses UIKit's UTF-16 positions and view-local points.
// The native responder is transparent and is not a touch target.
type UITextInputOverride struct {
	State     func(ID) TextState
	Text      func(ID, int, int) (string, bool)
	Insert    func(ID, string)
	Delete    func(ID)
	Select    func(ID, int, int)
	Replace   func(ID, int, int, string)
	Mark      func(ID, string, int, int)
	Finish    func(ID)
	Caret     func(ID, int) cg.CGRect
	Hit       func(ID, cg.CGPoint) int
	Selection func(ID, int, int) []cg.CGRect
}
type TextState struct {
	Length, Anchor, Caret, Start, End int
	Generation                        uintptr
}

var inputViewClass UIViewClass
var positionClass, rangeClass, selectionClass, tokenizerClass objc.Class

func inputObject(class objc.Class) NSObject {
	obj := Cast[NSObject](ID(class).Send(objc.RegisterName("new")))
	obj.AutoRelease()
	return obj
}

func position(s TextState, at int) ID {
	if at < 0 || at > s.Length || s.Generation == 0 {
		return 0
	}
	p := inputObject(positionClass)
	p.Send(objc.RegisterName("setIndex:"), at)
	p.Send(objc.RegisterName("setGeneration:"), s.Generation)
	return p.ID
}
func index(s TextState, p ID) int {
	if p == 0 || s.Generation == 0 || !objc.Send[bool](p, objc.RegisterName("isKindOfClass:"), positionClass) ||
		objc.Send[uintptr](p, objc.RegisterName("generation")) != s.Generation {
		return -1
	}
	i := objc.Send[int](p, objc.RegisterName("index"))
	if i > s.Length {
		return -1
	}
	return i
}
func textRange(s TextState, a, b int) ID {
	if min(a, b) < 0 || max(a, b) > s.Length || s.Generation == 0 {
		return 0
	}
	r := inputObject(rangeClass)
	r.Send(objc.RegisterName("setStart:"), position(s, min(a, b)))
	r.Send(objc.RegisterName("setEnd:"), position(s, max(a, b)))
	r.Send(objc.RegisterName("setEmpty:"), a == b)
	return r.ID
}
func endpoints(s TextState, r ID) (int, int) {
	if r == 0 {
		return -1, -1
	}
	return index(s, r.Send(objc.RegisterName("start"))), index(s, r.Send(objc.RegisterName("end")))
}

func ImplementTextInput(o UITextInputOverride) error {
	base := objc.GetClass("GOUIInputBase")
	positionClass, rangeClass = objc.GetClass("GOUIPosition"), objc.GetClass("GOUIRange")
	selectionClass = objc.GetClass("GOUISelectionRect")
	tokenizerClass = objc.GetClass("UITextInputStringTokenizer")
	protocol := objc.GetProtocol("UITextInput")
	if base == 0 || positionClass == 0 || rangeClass == 0 || selectionClass == 0 || tokenizerClass == 0 || protocol == nil {
		return fmt.Errorf("UIKit text input classes unavailable")
	}
	var methods []objc.MethodDef
	add := func(name string, fn any) {
		methods = append(methods, objc.MethodDef{Cmd: objc.RegisterName(name), Fn: fn})
	}
	add("canBecomeFirstResponder", func(v ID, _ SEL) bool { return o.State(v).Generation != 0 })
	add("canPerformAction:withSender:", func(v ID, _ SEL, action SEL, sender ID) bool { return false })
	add("hasText", func(v ID, _ SEL) bool { return o.State(v).Length > 0 })
	add("deleteBackward", func(v ID, _ SEL) { o.Delete(v) })
	add("insertText:", func(v ID, _ SEL, t ID) { o.Insert(v, StringFromObject(t)) })
	add("textInRange:", func(v ID, _ SEL, r ID) ID {
		a, b := endpoints(o.State(v), r)
		if a < 0 || b < a {
			return 0
		}
		text, ok := o.Text(v, a, b)
		if !ok {
			return 0
		}
		t := ToNSString(text)
		t.AutoRelease()
		return t.ID
	})
	add("replaceRange:withText:", func(v ID, _ SEL, r, t ID) {
		a, b := endpoints(o.State(v), r)
		if a >= 0 && b >= a {
			o.Replace(v, a, b, StringFromObject(t))
		}
	})
	add("selectedTextRange", func(v ID, _ SEL) ID { s := o.State(v); return textRange(s, s.Anchor, s.Caret) })
	add("setSelectedTextRange:", func(v ID, _ SEL, r ID) {
		a, b := endpoints(o.State(v), r)
		if a >= 0 && b >= 0 {
			o.Select(v, a, b)
		}
	})
	add("markedTextRange", func(v ID, _ SEL) ID { s := o.State(v); return textRange(s, s.Start, s.End) })
	add("gouiMark:start:length:", func(v ID, _ SEL, t ID, a, n uintptr) {
		if t == 0 {
			o.Finish(v)
			return
		}
		length := Cast[NSString](t).Length()
		a = min(a, length)
		o.Mark(v, StringFromObject(t), int(a), int(a+min(n, length-a)))
	})
	add("unmarkText", func(v ID, _ SEL) { o.Finish(v) })
	add("beginningOfDocument", func(v ID, _ SEL) ID { return position(o.State(v), 0) })
	add("endOfDocument", func(v ID, _ SEL) ID { s := o.State(v); return position(s, s.Length) })
	add("textRangeFromPosition:toPosition:", func(v ID, _ SEL, p, q ID) ID {
		s := o.State(v)
		return textRange(s, index(s, p), index(s, q))
	})
	add("positionFromPosition:offset:", func(v ID, _ SEL, p ID, n int) ID {
		s := o.State(v)
		i := index(s, p)
		if i < 0 {
			return 0
		}
		return position(s, i+n)
	})
	// UIKit layout directions are right, left, up, down (2..5).
	direction := func(d int) int {
		if d == 3 || d == 4 {
			return -1
		}
		return 1
	}
	add("positionFromPosition:inDirection:offset:", func(v ID, _ SEL, p ID, d, n int) ID {
		s := o.State(v)
		i := index(s, p)
		if i < 0 {
			return 0
		}
		return position(s, i+n*direction(d))
	})
	add("comparePosition:toPosition:", func(v ID, _ SEL, p, q ID) int {
		s := o.State(v)
		return min(1, max(-1, index(s, p)-index(s, q)))
	})
	add("offsetFromPosition:toPosition:", func(v ID, _ SEL, p, q ID) int {
		s := o.State(v)
		return index(s, q) - index(s, p)
	})
	add("positionWithinRange:farthestInDirection:", func(v ID, _ SEL, r ID, d int) ID {
		s := o.State(v)
		a, b := endpoints(s, r)
		if direction(d) < 0 {
			return position(s, a)
		}
		return position(s, b)
	})
	add("characterRangeByExtendingPosition:inDirection:", func(v ID, _ SEL, p ID, d int) ID {
		s := o.State(v)
		a := index(s, p)
		return textRange(s, a, a+direction(d))
	})
	add("baseWritingDirectionForPosition:inDirection:", func(v ID, _ SEL, p ID, d int) int { return -1 })
	// Plain text has no per-paragraph writing direction override.
	add("setBaseWritingDirection:forRange:", func(v ID, _ SEL, d int, r ID) {})
	add("gouiRect:range:result:", func(v ID, _ SEL, p ID, isRange int, out unsafe.Pointer) {
		s := o.State(v)
		var a, b int
		if isRange != 0 {
			a, b = endpoints(s, p)
		} else {
			a = index(s, p)
			b = a
		}
		if a < 0 || b < 0 {
			return
		}
		rect := o.Caret(v, a)
		if a != b {
			if rects := o.Selection(v, a, b); len(rects) > 0 {
				*(*cg.CGRect)(out) = rects[0]
				return
			}
			other := o.Caret(v, b)
			if other.Origin.Y == rect.Origin.Y {
				rect.Size.Width = max(rect.Origin.X+rect.Size.Width, other.Origin.X+other.Size.Width) - min(rect.Origin.X, other.Origin.X)
				rect.Origin.X = min(rect.Origin.X, other.Origin.X)
			}
		}
		*(*cg.CGRect)(out) = rect
	})
	add("gouiHit:range:character:", func(v ID, _ SEL, point unsafe.Pointer, r ID, character int) ID {
		s := o.State(v)
		at := o.Hit(v, *(*cg.CGPoint)(point))
		if r != 0 {
			a, b := endpoints(s, r)
			at = min(b, max(a, at))
		}
		if character != 0 {
			return textRange(s, at, at+1)
		}
		return position(s, at)
	})
	add("selectionRectsForRange:", func(v ID, _ SEL, r ID) ID {
		a, b := endpoints(o.State(v), r)
		var items []ID
		if a >= 0 && b > a {
			rects := o.Selection(v, a, b)
			for i, rect := range rects {
				item := inputObject(selectionClass)
				cgo.Call(message, item.ID, objc.RegisterName("setRect:"), rect)
				item.Send(objc.RegisterName("setContainsStart:"), i == 0)
				item.Send(objc.RegisterName("setContainsEnd:"), i == len(rects)-1)
				items = append(items, item.ID)
			}
		}
		return NSArrayClassId.ArrayWithObjects(items).ID
	})
	var err error
	inputViewClass.Class, err = objc.RegisterClass("GOUITextInput", base, []*objc.Protocol{protocol}, nil, methods)
	return err
}

func (v UIView) NewInputView(secure, multiline bool) UIView {
	view := inputViewClass.Alloc().InitWithFrame(v.Bounds())
	if !view.Valid() {
		return view
	}
	view.Send(objc.RegisterName("setUserInteractionEnabled:"), false)
	view.Send(objc.RegisterName("setAutoresizingMask:"), uintptr(2|16))
	view.Send(objc.RegisterName("setSecureTextEntry:"), secure)
	if secure {
		view.Send(objc.RegisterName("setAutocorrectionType:"), 1)
		view.Send(objc.RegisterName("setSpellCheckingType:"), 1)
	}
	if !multiline {
		view.Send(objc.RegisterName("setReturnKeyType:"), 9)
	}
	tokenizer := Cast[NSObject](ID(tokenizerClass).Send(NSObjectSel.Alloc).Send(objc.RegisterName("initWithTextInput:"), view.ID))
	view.Send(objc.RegisterName("setTokenizer:"), tokenizer.ID)
	tokenizer.Release()
	v.Send(objc.RegisterName("addSubview:"), view.ID)
	return view
}
func (v UIView) RemoveInputView() {
	v.Send(objc.RegisterName("setTokenizer:"), ID(0))
	v.Send(objc.RegisterName("removeFromSuperview"))
	v.Release()
}
func (v UIView) NotifyInput(text, selection bool) {
	d := v.Send(objc.RegisterName("inputDelegate"))
	if d == 0 {
		return
	}
	v.Retain()
	defer v.Release()
	delegate := Cast[NSObject](d)
	delegate.Retain()
	defer delegate.Release()
	if text {
		d.Send(objc.RegisterName("textWillChange:"), v.ID)
	}
	if selection {
		d.Send(objc.RegisterName("selectionWillChange:"), v.ID)
	}
	if selection {
		d.Send(objc.RegisterName("selectionDidChange:"), v.ID)
	}
	if text {
		d.Send(objc.RegisterName("textDidChange:"), v.ID)
	}
}

type UIKey struct{ NSObject }
type UIKeyModifierFlags uintptr

const (
	UIKeyModifierShift     UIKeyModifierFlags = 1 << 17
	UIKeyModifierControl   UIKeyModifierFlags = 1 << 18
	UIKeyModifierAlternate UIKeyModifierFlags = 1 << 19
	UIKeyModifierCommand   UIKeyModifierFlags = 1 << 20
)

var UIKeySel struct {
	Key, KeyCode, ModifierFlags, Characters, CharactersIgnoringModifiers objc.SEL
	PressesBegan, PressesEnded, PressesCancelled                         objc.SEL
}

func initUIKey() {
	s := &UIKeySel
	s.Key = objc.RegisterName("key")
	s.KeyCode = objc.RegisterName("keyCode")
	s.ModifierFlags = objc.RegisterName("modifierFlags")
	s.Characters = objc.RegisterName("characters")
	s.CharactersIgnoringModifiers = objc.RegisterName("charactersIgnoringModifiers")
	s.PressesBegan = objc.RegisterName("pressesBegan:withEvent:")
	s.PressesEnded = objc.RegisterName("pressesEnded:withEvent:")
	s.PressesCancelled = objc.RegisterName("pressesCancelled:withEvent:")
}

func (k UIKey) KeyCode() uintptr { return objc.Send[uintptr](k.ID, UIKeySel.KeyCode) }
func (k UIKey) ModifierFlags() UIKeyModifierFlags {
	return objc.Send[UIKeyModifierFlags](k.ID, UIKeySel.ModifierFlags)
}
func (k UIKey) Characters() string { return StringFromObject(k.Send(UIKeySel.Characters)) }
func (k UIKey) CharactersIgnoringModifiers() string {
	return StringFromObject(k.Send(UIKeySel.CharactersIgnoringModifiers))
}

// Forward only unhandled presses. UIKit can deliver keyboard and other
// presses together. Continuous analog changes retain the superclass behavior.
func keyPressMethods(handle func(UIViewController, UIKey, bool) bool) []objc.MethodDef {
	var methods []objc.MethodDef
	for _, sel := range []objc.SEL{UIKeySel.PressesBegan, UIKeySel.PressesEnded, UIKeySel.PressesCancelled} {
		methods = append(methods, objc.MethodDef{Cmd: sel, Fn: func(self ID, cmd SEL, presses, event ID) {
			controller := Cast[UIViewController](self)
			controller.Retain()
			defer controller.Release()
			all := Cast[NSSet](presses).AllObjects()
			for i := uintptr(0); i < all.Count(); i++ {
				press := all.ObjectAtIndex(i)
				key := Cast[UIKey](press.Send(UIKeySel.Key))
				if key.Valid() && handle(controller, key, cmd == UIKeySel.PressesBegan) {
					continue
				}
				pending := presses
				if all.Count() > 1 {
					pending = NSSetClassId.SetWithObject(press).ID
				}
				objc.SendSuper[uintptr](self, cmd, pending, event)
			}
		}})
	}
	return methods
}
