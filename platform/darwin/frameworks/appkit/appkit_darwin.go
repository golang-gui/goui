package appkit

import (
	"fmt"

	. "github.com/golang-gui/goui/platform/darwin/frameworks/core_graphics"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/foundation"
	"github.com/golang-gui/goui/platform/darwin/frameworks/quartzcore"
	"github.com/golang-gui/goui/platform/darwin/frameworks/utils"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/goexlib/cgo"
)

var framework utils.Framework

func InitAppKit() (err error) {
	framework, err = utils.LoadSystemFramework("AppKit")
	if err != nil {
		return
	}

	initNSEvent()
	initNSTouch()
	initNSGestureRecognizer()
	initNSApplication()
	initNSApplicationDelegate()
	initNSMenu()
	initNSAppearance()
	initNSWindow()
	initNSWindowDelegate()
	initNSResponder()
	initNSView()
	initNSControl()
	initNSButton()
	initNSTextInputContext()
	initNSTextInputClient()
	initNSTrackingArea()
	initNSColorSpace()
	initNSColor()
	initNSFont()
	initNSGraphicsContext()
	initNSPasteboard()
	initNSPasteboardItem()
	initNSDraggingInfo()
	initNSDraggingItem()
	initNSDraggingSession()
	initNSImage()
	initNSCursor()
	initNSSavePanel()
	initNSOpenPanel()
	initNSURL()
	initNSWorkspace()
	initNSScreen()
	return
}

// NSApplication

func initNSApplication() {
	NSApplicationClassId.Class = objc.GetClass("NSApplication")
	NSApplicationSel.SharedApplication = objc.RegisterName("sharedApplication")
	NSApplicationSel.SetActivationPolicy = objc.RegisterName("setActivationPolicy:")
	NSApplicationSel.FinishLaunching = objc.RegisterName("finishLaunching")
	NSApplicationSel.ActivateIgnoringOtherApps = objc.RegisterName("activateIgnoringOtherApps:")
	NSApplicationSel.EffectiveAppearance = objc.RegisterName("effectiveAppearance")
	NSApplicationSel.SendEvent = objc.RegisterName("sendEvent:")
	NSApplicationSel.CurrentEvent = objc.RegisterName("currentEvent")
	NSApplicationSel.PostEvent = objc.RegisterName("postEvent:atStart:")
	NSApplicationSel.NextEvent = objc.RegisterName("nextEventMatchingMask:untilDate:inMode:dequeue:")
	NSApplicationSel.Run = objc.RegisterName("run")
	NSApplicationSel.Stop = objc.RegisterName("stop:")
	NSApplicationSel.SetMainMenu = objc.RegisterName("setMainMenu:")
	NSApplicationSel.MainMenu = objc.RegisterName("mainMenu")
	NSApplicationSel.SetDelegate = objc.RegisterName("setDelegate:")
	NSApplicationSel.MainWindow = objc.RegisterName("mainWindow")
	NSApplicationSel.Hide = objc.RegisterName("hide:")
	NSApplicationSel.HideOtherApplications = objc.RegisterName("hideOtherApplications:")
	NSApplicationSel.UnhideAllApplications = objc.RegisterName("unhideAllApplications:")
	NSApplicationSel.Terminate = objc.RegisterName("terminate:")
}

var (
	NSApplicationClassId NSApplicationClass
	NSApplicationSel     struct {
		SharedApplication         objc.SEL
		SetActivationPolicy       objc.SEL
		FinishLaunching           objc.SEL
		ActivateIgnoringOtherApps objc.SEL
		EffectiveAppearance       objc.SEL
		SendEvent                 objc.SEL
		CurrentEvent              objc.SEL
		PostEvent                 objc.SEL
		NextEvent                 objc.SEL
		Run                       objc.SEL
		Stop                      objc.SEL
		SetMainMenu               objc.SEL
		MainMenu                  objc.SEL
		SetDelegate               objc.SEL
		MainWindow                objc.SEL
		Hide                      objc.SEL
		HideOtherApplications     objc.SEL
		UnhideAllApplications     objc.SEL
		Terminate                 objc.SEL
	}
)

type (
	NSApplication      struct{ NSObject }
	NSApplicationClass struct{ NSObjectClass }
)

type NSApplicationActivationPolicy NSInteger

const (
	NSApplicationActivationPolicyRegular    NSApplicationActivationPolicy = 0
	NSApplicationActivationPolicyAccessory  NSApplicationActivationPolicy = 1
	NSApplicationActivationPolicyProhibited NSApplicationActivationPolicy = 2
)

var NSApp NSApplication

func (c NSApplicationClass) SharedApplication() (res NSApplication) {
	NSApp.ID = c.Send(NSApplicationSel.SharedApplication)
	return NSApp
}

func (a NSApplication) SetActivationPolicy(policy NSApplicationActivationPolicy) bool {
	return objc.Send[bool](a.ID, NSApplicationSel.SetActivationPolicy, policy)
}

func (a NSApplication) FinishLaunching() {
	a.Send(NSApplicationSel.FinishLaunching)
}

func (a NSApplication) ActivateIgnoringOtherApps(flag bool) {
	a.Send(NSApplicationSel.ActivateIgnoringOtherApps, flag)
}

func (a NSApplication) EffectiveAppearance() (appearance NSAppearance) {
	appearance.ID = a.Send(NSApplicationSel.EffectiveAppearance)
	return
}

func (a NSApplication) SendEvent(event NSEvent) {
	a.Send(NSApplicationSel.SendEvent, event)
}

// CurrentEvent returns the borrowed event currently being handled by AppKit.
// It does not promise to be the event which ended a dragging session.
func (a NSApplication) CurrentEvent() NSEvent {
	return Cast[NSEvent](a.Send(NSApplicationSel.CurrentEvent))
}

func (a NSApplication) PostEvent(event NSEvent, atStart bool) {
	a.Send(NSApplicationSel.PostEvent, event, atStart)
}

func (a NSApplication) NextEvent(mask NSEventMask, untilDate NSDate, inMode NSRunLoopMode, dequeue bool) (res NSEvent) {
	res.ID = a.Send(NSApplicationSel.NextEvent, mask, untilDate, inMode, dequeue)
	return
}

func (a NSApplication) Run() {
	a.Send(NSApplicationSel.Run)
}

func (a NSApplication) Stop() {
	a.Send(NSApplicationSel.Stop, 0)
}

func (a NSApplication) SetMainMenu(menu NSMenu) { a.Send(NSApplicationSel.SetMainMenu, menu) }
func (a NSApplication) MainMenu() NSMenu        { return Cast[NSMenu](a.Send(NSApplicationSel.MainMenu)) }

func (a NSApplication) SetDelegate(delegate NSApplicationDelegate) {
	a.Send(NSApplicationSel.SetDelegate, delegate)
}

func (a NSApplication) MainWindow() NSWindow {
	return Cast[NSWindow](a.Send(NSApplicationSel.MainWindow))
}

// NSApplicationDelegate

type NSApplicationDelegate struct{ NSObject }
type NSApplicationDelegateClass struct{ NSObjectClass }
type NSApplicationTerminateReply NSUInteger

const (
	NSTerminateCancel NSApplicationTerminateReply = 0
	NSTerminateNow    NSApplicationTerminateReply = 1
	NSTerminateLater  NSApplicationTerminateReply = 2
)

var NSApplicationDelegateClassId NSApplicationDelegateClass
var NSApplicationDelegateSel struct{ ApplicationShouldTerminate objc.SEL }

func initNSApplicationDelegate() {
	NSApplicationDelegateClassId.Class = NSObjectClassId.Class
	NSApplicationDelegateSel.ApplicationShouldTerminate = objc.RegisterName("applicationShouldTerminate:")
}

type NSApplicationDelegateOverride struct {
	ApplicationShouldTerminate func(NSApplicationDelegate, NSApplication) NSApplicationTerminateReply
}

func (c NSApplicationDelegateClass) Override(name string, override NSApplicationDelegateOverride) (NSApplicationDelegateClass, error) {
	var methods []objc.MethodDef
	if override.ApplicationShouldTerminate != nil {
		methods = append(methods, objc.MethodDef{Cmd: NSApplicationDelegateSel.ApplicationShouldTerminate,
			Fn: func(self objc.ID, _ objc.SEL, app objc.ID) NSApplicationTerminateReply {
				return override.ApplicationShouldTerminate(Cast[NSApplicationDelegate](self), Cast[NSApplication](app))
			}})
	}
	class, err := objc.RegisterClass(name, c.Class, nil, nil, methods)
	return NSApplicationDelegateClass{NSObjectClass{Class: class}}, err
}

func (c NSApplicationDelegateClass) New() NSApplicationDelegate {
	return Cast[NSApplicationDelegate](c.Send(NSObjectSel.New))
}

// NSMenu and NSMenuItem

type NSMenu struct{ NSObject }
type NSMenuClass struct{ NSObjectClass }
type NSMenuItem struct{ NSObject }
type NSMenuItemClass struct{ NSObjectClass }

var NSMenuClassId NSMenuClass
var NSMenuItemClassId NSMenuItemClass
var NSMenuSel struct{ InitWithTitle, AddItem, ItemArray, SetAutoenablesItems, SetDelegate, CancelTracking objc.SEL }
var NSMenuDelegateSel struct{ MenuWillOpen, MenuDidClose, MenuHasKeyEquivalent objc.SEL }
var NSMenuItemValidationSel struct{ ValidateMenuItem objc.SEL }
var NSMenuItemSel struct{ InitWithTitle, SeparatorItem, Submenu, SetSubmenu, SetTarget, SetEnabled, SetState, Title, SetTitle, SetKeyEquivalent, SetKeyEquivalentModifierMask objc.SEL }

func initNSMenu() {
	NSMenuItemValidationSel.ValidateMenuItem = objc.RegisterName("validateMenuItem:")
	NSMenuDelegateSel.MenuWillOpen = objc.RegisterName("menuWillOpen:")
	NSMenuDelegateSel.MenuDidClose = objc.RegisterName("menuDidClose:")
	NSMenuDelegateSel.MenuHasKeyEquivalent = objc.RegisterName("menuHasKeyEquivalent:forEvent:target:action:")
	NSMenuClassId.Class = objc.GetClass("NSMenu")
	NSMenuItemClassId.Class = objc.GetClass("NSMenuItem")
	NSMenuSel.InitWithTitle = objc.RegisterName("initWithTitle:")
	NSMenuSel.AddItem = objc.RegisterName("addItem:")
	NSMenuSel.ItemArray = objc.RegisterName("itemArray")
	NSMenuSel.SetAutoenablesItems = objc.RegisterName("setAutoenablesItems:")
	NSMenuSel.SetDelegate = objc.RegisterName("setDelegate:")
	NSMenuSel.CancelTracking = objc.RegisterName("cancelTracking")
	NSMenuItemSel.InitWithTitle = objc.RegisterName("initWithTitle:action:keyEquivalent:")
	NSMenuItemSel.SeparatorItem = objc.RegisterName("separatorItem")
	NSMenuItemSel.SetSubmenu = objc.RegisterName("setSubmenu:")
	NSMenuItemSel.Submenu = objc.RegisterName("submenu")
	NSMenuItemSel.SetTarget = objc.RegisterName("setTarget:")
	NSMenuItemSel.SetEnabled = objc.RegisterName("setEnabled:")
	NSMenuItemSel.SetState = objc.RegisterName("setState:")
	NSMenuItemSel.SetTitle = objc.RegisterName("setTitle:")
	NSMenuItemSel.Title = objc.RegisterName("title")
	NSMenuItemSel.SetKeyEquivalent = objc.RegisterName("setKeyEquivalent:")
	NSMenuItemSel.SetKeyEquivalentModifierMask = objc.RegisterName("setKeyEquivalentModifierMask:")
}

func (c NSMenuClass) Alloc() NSMenu { return Cast[NSMenu](c.Send(NSObjectSel.Alloc)) }
func (m NSMenu) InitWithTitle(title NSString) NSMenu {
	return Cast[NSMenu](m.Send(NSMenuSel.InitWithTitle, title))
}
func (m NSMenu) AddItem(item NSMenuItem)        { m.Send(NSMenuSel.AddItem, item) }
func (m NSMenu) ItemArray() NSArray             { return Cast[NSArray](m.Send(NSMenuSel.ItemArray)) }
func (m NSMenu) SetAutoenablesItems(value bool) { m.Send(NSMenuSel.SetAutoenablesItems, value) }
func (m NSMenu) SetDelegate(value NSObject)     { m.Send(NSMenuSel.SetDelegate, value) }
func (m NSMenu) CancelTracking()                { m.Send(NSMenuSel.CancelTracking) }
func (c NSMenuItemClass) Alloc() NSMenuItem     { return Cast[NSMenuItem](c.Send(NSObjectSel.Alloc)) }
func (c NSMenuItemClass) SeparatorItem() NSMenuItem {
	return Cast[NSMenuItem](c.Send(NSMenuItemSel.SeparatorItem))
}
func (i NSMenuItem) InitWithTitle(title NSString, action objc.SEL, key NSString) NSMenuItem {
	return Cast[NSMenuItem](i.Send(NSMenuItemSel.InitWithTitle, title, action, key))
}
func (i NSMenuItem) SetSubmenu(menu NSMenu)          { i.Send(NSMenuItemSel.SetSubmenu, menu) }
func (i NSMenuItem) Submenu() NSMenu                 { return Cast[NSMenu](i.Send(NSMenuItemSel.Submenu)) }
func (i NSMenuItem) SetTarget(target NSObject)       { i.Send(NSMenuItemSel.SetTarget, target) }
func (i NSMenuItem) SetEnabled(value bool)           { i.Send(NSMenuItemSel.SetEnabled, value) }
func (i NSMenuItem) SetState(value NSInteger)        { i.Send(NSMenuItemSel.SetState, value) }
func (i NSMenuItem) SetTitle(value NSString)         { i.Send(NSMenuItemSel.SetTitle, value) }
func (i NSMenuItem) Title() string                   { return StringFromObject(i.Send(NSMenuItemSel.Title)) }
func (i NSMenuItem) SetKeyEquivalent(value NSString) { i.Send(NSMenuItemSel.SetKeyEquivalent, value) }
func (i NSMenuItem) SetKeyEquivalentModifierMask(value NSEventModifierFlags) {
	i.Send(NSMenuItemSel.SetKeyEquivalentModifierMask, value)
}

// NSAppearance

func initNSAppearance() {
	NSAppearanceClassId.Class = objc.GetClass("NSAppearance")
	NSAppearanceSel.AppearanceNamed = objc.RegisterName("appearanceNamed:")
	NSAppearanceSel.Name = objc.RegisterName("name")
}

var (
	NSAppearanceClassId NSAppearanceClass
	NSAppearanceSel     struct {
		AppearanceNamed objc.SEL
		Name            objc.SEL
	}
)

type (
	NSAppearance      struct{ NSObject }
	NSAppearanceClass struct{ NSObjectClass }
)

const (
	NSAppearanceNameAqua     = "NSAppearanceNameAqua"
	NSAppearanceNameDarkAqua = "NSAppearanceNameDarkAqua"
)

func (a NSAppearanceClass) AppearanceNamed(name string) NSAppearance {
	return Cast[NSAppearance](a.Send(NSAppearanceSel.AppearanceNamed, ToNSString(name)))
}

func (a NSAppearance) Name() string {
	return Cast[NSString](a.Send(NSAppearanceSel.Name)).UTF8String()
}

// NSColorSpace

func initNSColorSpace() {
	NSColorSpaceClassId.Class = objc.GetClass("NSColorSpace")
	NSColorSpaceSel.SRGBColorSpace = objc.RegisterName("sRGBColorSpace")
}

var (
	NSColorSpaceClassId NSColorSpaceClass
	NSColorSpaceSel     struct {
		SRGBColorSpace objc.SEL
	}
)

type (
	NSColorSpace      struct{ NSObject }
	NSColorSpaceClass struct{ NSObjectClass }
)

func (c NSColorSpaceClass) SRGBColorSpace() (space NSColorSpace) {
	space.ID = c.Send(NSColorSpaceSel.SRGBColorSpace)
	return
}

// NSPasteboard

func initNSPasteboard() {
	NSPasteboardClassId.Class = objc.GetClass("NSPasteboard")
	NSPasteboardSel.GeneralPasteboard = objc.RegisterName("generalPasteboard")
	NSPasteboardSel.UniquePasteboard = objc.RegisterName("pasteboardWithUniqueName")
	NSPasteboardSel.ClearContents = objc.RegisterName("clearContents")
	NSPasteboardSel.SetStringForType = objc.RegisterName("setString:forType:")
	NSPasteboardSel.StringForType = objc.RegisterName("stringForType:")
	NSPasteboardSel.Items = objc.RegisterName("pasteboardItems")
	NSPasteboardSel.ChangeCount = objc.RegisterName("changeCount")
	NSPasteboardSel.WriteObjects = objc.RegisterName("writeObjects:")
	NSPasteboardSel.ReleaseGlobally = objc.RegisterName("releaseGlobally")
}

var (
	NSPasteboardClassId NSPasteboardClass
	NSPasteboardSel     struct {
		GeneralPasteboard objc.SEL
		UniquePasteboard  objc.SEL
		ClearContents     objc.SEL
		SetStringForType  objc.SEL
		StringForType     objc.SEL
		Items             objc.SEL
		ChangeCount       objc.SEL
		WriteObjects      objc.SEL
		ReleaseGlobally   objc.SEL
	}
)

type (
	NSPasteboard      struct{ NSObject }
	NSPasteboardClass struct{ NSObjectClass }
)

func (c NSPasteboardClass) GeneralPasteboard() (pb NSPasteboard) {
	pb.ID = c.Send(NSPasteboardSel.GeneralPasteboard)
	return
}

func (c NSPasteboardClass) UniquePasteboard() NSPasteboard {
	return Cast[NSPasteboard](c.Send(NSPasteboardSel.UniquePasteboard))
}

func (p NSPasteboard) ClearContents() {
	p.Send(NSPasteboardSel.ClearContents)
}

func (p NSPasteboard) SetStringForType(str, dataType NSString) bool {
	return objc.Send[bool](p.ID, NSPasteboardSel.SetStringForType, str, dataType)
}

func (p NSPasteboard) StringForType(dataType NSString) NSString {
	return Cast[NSString](p.Send(NSPasteboardSel.StringForType, dataType))
}

func (p NSPasteboard) Items() NSArray {
	return Cast[NSArray](p.Send(NSPasteboardSel.Items))
}

func (p NSPasteboard) ChangeCount() int {
	return objc.Send[int](p.ID, NSPasteboardSel.ChangeCount)
}

func (p NSPasteboard) WriteObjects(items NSArray) bool {
	return objc.Send[bool](p.ID, NSPasteboardSel.WriteObjects, items)
}

func (p NSPasteboard) ReleaseGlobally() {
	p.Send(NSPasteboardSel.ReleaseGlobally)
}

// NSPasteboardItem

func initNSPasteboardItem() {
	NSPasteboardItemClassId.Class = objc.GetClass("NSPasteboardItem")
	NSPasteboardItemSel.SetStringForType = objc.RegisterName("setString:forType:")
	NSPasteboardItemSel.SetDataForType = objc.RegisterName("setData:forType:")
	NSPasteboardItemSel.StringForType = objc.RegisterName("stringForType:")
	NSPasteboardItemSel.DataForType = objc.RegisterName("dataForType:")
	NSPasteboardItemSel.Types = objc.RegisterName("types")
}

var (
	NSPasteboardItemClassId NSPasteboardItemClass
	NSPasteboardItemSel     struct {
		SetStringForType objc.SEL
		SetDataForType   objc.SEL
		StringForType    objc.SEL
		DataForType      objc.SEL
		Types            objc.SEL
	}
)

type (
	PasteboardItem        struct{ NSObject }
	NSPasteboardItemClass struct{ NSObjectClass }
)

func NewPasteboardItem() PasteboardItem {
	return Cast[PasteboardItem](NSPasteboardItemClassId.Send(NSObjectSel.New))
}

func (i PasteboardItem) SetString(value, typ NSString) bool {
	return objc.Send[bool](i.ID, NSPasteboardItemSel.SetStringForType, value, typ)
}

func (i PasteboardItem) SetData(value NativeData, typ NSString) bool {
	return objc.Send[bool](i.ID, NSPasteboardItemSel.SetDataForType, value, typ)
}

func (i PasteboardItem) String(typ NSString) NSString {
	return Cast[NSString](i.Send(NSPasteboardItemSel.StringForType, typ))
}

func (i PasteboardItem) Data(typ NSString) NativeData {
	return Cast[NativeData](i.Send(NSPasteboardItemSel.DataForType, typ))
}

func (i PasteboardItem) Types() NSArray {
	return Cast[NSArray](i.Send(NSPasteboardItemSel.Types))
}

// NSImage

func initNSImage() {
	NSImageClassId.Class = objc.GetClass("NSImage")
	NSImageSel.InitWithData = objc.RegisterName("initWithData:")
}

var (
	NSImageClassId NSImageClass
	NSImageSel     struct {
		InitWithData objc.SEL
	}
)

type (
	NativeImage  struct{ NSObject }
	NSImageClass struct{ NSObjectClass }
)

func NewNativeImage(data NativeData) NativeImage {
	return Cast[NativeImage](NSImageClassId.Send(NSObjectSel.Alloc)).Init(data)
}

func (i NativeImage) Init(data NativeData) NativeImage {
	return Cast[NativeImage](i.Send(NSImageSel.InitWithData, data))
}

// NSDraggingInfo and NSDraggingItem

const (
	NSDragOperationCopy uint = 1
	NSDragOperationLink uint = 2
	NSDragOperationMove uint = 16
)

func initNSDraggingInfo() {
	NSDraggingInfoSel.Pasteboard = objc.RegisterName("draggingPasteboard")
	NSDraggingInfoSel.Location = objc.RegisterName("draggingLocation")
	NSDraggingInfoSel.Source = objc.RegisterName("draggingSource")
	NSDraggingInfoSel.SourceMask = objc.RegisterName("draggingSourceOperationMask")
}

var NSDraggingInfoSel struct {
	Pasteboard objc.SEL
	Location   objc.SEL
	Source     objc.SEL
	SourceMask objc.SEL
}

type (
	DraggingInfo    struct{ NSObject }
	DraggingSession struct{ NSObject }
)

func initNSDraggingSession() {
	NSDraggingSessionSel.SetAnimatesToStartingPositionsOnCancelOrFail = objc.RegisterName("setAnimatesToStartingPositionsOnCancelOrFail:")
}

var NSDraggingSessionSel struct {
	SetAnimatesToStartingPositionsOnCancelOrFail objc.SEL
}

func (s DraggingSession) SetAnimatesToStartingPositionsOnCancelOrFail(value bool) {
	s.Send(NSDraggingSessionSel.SetAnimatesToStartingPositionsOnCancelOrFail, value)
}

func (i DraggingInfo) Pasteboard() NSPasteboard {
	return Cast[NSPasteboard](i.Send(NSDraggingInfoSel.Pasteboard))
}

func (i DraggingInfo) Location() NSPoint {
	return objc.Send[NSPoint](i.ID, NSDraggingInfoSel.Location)
}

func (i DraggingInfo) Source() objc.ID {
	return i.Send(NSDraggingInfoSel.Source)
}

func (i DraggingInfo) SourceMask() uint {
	return objc.Send[uint](i.ID, NSDraggingInfoSel.SourceMask)
}

func initNSDraggingItem() {
	NSDraggingItemClassId.Class = objc.GetClass("NSDraggingItem")
	NSDraggingItemSel.InitWithPasteboardWriter = objc.RegisterName("initWithPasteboardWriter:")
	NSDraggingItemSel.SetDraggingFrame = objc.RegisterName("setDraggingFrame:contents:")
	NSDraggingItemSel.SetImageComponentsProvider = objc.RegisterName("setImageComponentsProvider:")
}

var (
	NSDraggingItemClassId NSDraggingItemClass
	NSDraggingItemSel     struct {
		InitWithPasteboardWriter   objc.SEL
		SetDraggingFrame           objc.SEL
		SetImageComponentsProvider objc.SEL
	}
)

type (
	DraggingItem        struct{ NSObject }
	NSDraggingItemClass struct{ NSObjectClass }
)

func NewDraggingItem(writer PasteboardItem) DraggingItem {
	return Cast[DraggingItem](NSDraggingItemClassId.Send(NSObjectSel.Alloc)).Init(writer)
}

func (i DraggingItem) Init(writer PasteboardItem) DraggingItem {
	return Cast[DraggingItem](i.Send(NSDraggingItemSel.InitWithPasteboardWriter, writer))
}

func (i DraggingItem) SetFrame(frame NSRect, image NativeImage) {
	i.Send(NSDraggingItemSel.SetDraggingFrame, frame, image)
}

// SetImageComponentsProvider accepts a native block or zero for no image.
func (i DraggingItem) SetImageComponentsProvider(provider objc.ID) {
	i.Send(NSDraggingItemSel.SetImageComponentsProvider, provider)
}

// NSColor

func initNSColor() {
	NSColorSel.ClearColor = objc.RegisterName("clearColor")
	NSColorClassId.Class = objc.GetClass("NSColor")
	NSColorSel.ControlAccentColor = objc.RegisterName("controlAccentColor")
	NSColorSel.ColorUsingColorSpace = objc.RegisterName("colorUsingColorSpace:")
	NSColorSel.RedComponent = objc.RegisterName("redComponent")
	NSColorSel.GreenComponent = objc.RegisterName("greenComponent")
	NSColorSel.BlueComponent = objc.RegisterName("blueComponent")
	NSColorSel.AlphaComponent = objc.RegisterName("alphaComponent")
}

var (
	NSColorClassId NSColorClass
	NSColorSel     struct {
		ClearColor           objc.SEL
		ControlAccentColor   objc.SEL
		ColorUsingColorSpace objc.SEL
		RedComponent         objc.SEL
		GreenComponent       objc.SEL
		BlueComponent        objc.SEL
		AlphaComponent       objc.SEL
	}
)

type (
	NSColor      struct{ NSObject }
	NSColorClass struct{ NSObjectClass }
)

func (c NSColorClass) ClearColor() (color NSColor) {
	color.ID = c.Send(NSColorSel.ClearColor)
	return
}

func (c NSColorClass) ControlAccentColor() (color NSColor) {
	color.ID = c.Send(NSColorSel.ControlAccentColor)
	return
}

func (c NSColor) ColorUsingColorSpace(space NSColorSpace) (color NSColor) {
	color.ID = c.Send(NSColorSel.ColorUsingColorSpace, space)
	return
}

func (c NSColor) RedComponent() CGFloat {
	return objc.Send[CGFloat](c.ID, NSColorSel.RedComponent)
}

func (c NSColor) GreenComponent() CGFloat {
	return objc.Send[CGFloat](c.ID, NSColorSel.GreenComponent)
}

func (c NSColor) BlueComponent() CGFloat {
	return objc.Send[CGFloat](c.ID, NSColorSel.BlueComponent)
}

func (c NSColor) AlphaComponent() CGFloat {
	return objc.Send[CGFloat](c.ID, NSColorSel.AlphaComponent)
}

// NSFont

func initNSFont() {
	NSFontClassId.Class = objc.GetClass("NSFont")
	NSFontSel.SystemFontOfSize = objc.RegisterName("systemFontOfSize:")
	NSFontSel.FamilyName = objc.RegisterName("familyName")
	NSFontSel.PointSize = objc.RegisterName("pointSize")
}

var (
	NSFontClassId NSFontClass
	NSFontSel     struct {
		SystemFontOfSize objc.SEL
		FamilyName       objc.SEL
		PointSize        objc.SEL
	}
)

type (
	NSFont      struct{ NSObject }
	NSFontClass struct{ NSObjectClass }
)

func (c NSFontClass) SystemFontOfSize(size CGFloat) (font NSFont) {
	font.ID = c.Send(NSFontSel.SystemFontOfSize, size)
	return
}

func (f NSFont) FamilyName() string {
	return Cast[NSString](f.Send(NSFontSel.FamilyName)).UTF8String()
}

func (f NSFont) PointSize() CGFloat {
	return objc.Send[CGFloat](f.ID, NSFontSel.PointSize)
}

// NSGraphicsContext

func initNSGraphicsContext() {
	NSGraphicsContextClassId.Class = objc.GetClass("NSGraphicsContext")
	NSGraphicsContextDef.CurrentContext = objc.RegisterName("currentContext")
	NSGraphicsContextDef.CGContext = objc.RegisterName("CGContext")
}

var (
	NSGraphicsContextClassId NSGraphicsContextClass
	NSGraphicsContextDef     struct {
		CurrentContext objc.SEL
		CGContext      objc.SEL
	}
)

type (
	NSGraphicsContext      struct{ NSObject }
	NSGraphicsContextClass struct{ NSObjectClass }
)

func (c NSGraphicsContextClass) CurrentContext() (res NSGraphicsContext) {
	res.ID = c.Send(NSGraphicsContextDef.CurrentContext)
	return
}

func (c NSGraphicsContext) CGContext() CGContextRef {
	return CGContextRef(c.Send(NSGraphicsContextDef.CGContext))
}

// NSEvent

func initNSEvent() {
	NSEventClassId.Class = objc.GetClass("NSEvent")
	NSEventSel.KeyEventWithType = objc.RegisterName("keyEventWithType:location:modifierFlags:timestamp:windowNumber:context:characters:charactersIgnoringModifiers:isARepeat:keyCode:")
	// Fixed arguments preserve Darwin arm64 packing of the trailing BOOL and
	// unsigned short, which the variadic message helper cannot express.
	purego.RegisterFunc(&nsKeyEventWithType, uintptr(NSEventClassId.Send(NSObjectSel.MethodForSelector, NSEventSel.KeyEventWithType)))
	NSEventSel.OtherEventWithType = objc.RegisterName("otherEventWithType:location:modifierFlags:timestamp:windowNumber:context:subtype:data1:data2:")
	NSEventSel.Magnification = objc.RegisterName("magnification")
	NSEventSel.Rotation = objc.RegisterName("rotation")
	NSEventSel.TouchesMatchingPhase = objc.RegisterName("touchesMatchingPhase:inView:")
	NSEventSel.LocationInWindow = objc.RegisterName("locationInWindow")
	NSEventSel.Type = objc.RegisterName("type")
	NSEventSel.Timestamp = objc.RegisterName("timestamp")
	NSEventSel.ModifierFlags = objc.RegisterName("modifierFlags")
	NSEventSel.ButtonNumber = objc.RegisterName("buttonNumber")
	NSEventSel.ScrollingDeltaX = objc.RegisterName("scrollingDeltaX")
	NSEventSel.ScrollingDeltaY = objc.RegisterName("scrollingDeltaY")
	NSEventSel.HasPreciseScrollingDeltas = objc.RegisterName("hasPreciseScrollingDeltas")
	NSEventSel.KeyCode = objc.RegisterName("keyCode")
	NSEventSel.IsARepeat = objc.RegisterName("isARepeat")
	NSEventSel.Characters = objc.RegisterName("characters")
	NSEventSel.CharactersIgnoringModifiers = objc.RegisterName("charactersIgnoringModifiers")
	NSEventSel.AddLocalMonitor = objc.RegisterName("addLocalMonitorForEventsMatchingMask:handler:")
	NSEventSel.RemoveMonitor = objc.RegisterName("removeMonitor:")
	NSEventSel.Phase = objc.RegisterName("phase")
	NSEventSel.MomentumPhase = objc.RegisterName("momentumPhase")
	NSEventSel.WindowNumber = objc.RegisterName("windowNumber")
	NSEventSel.IsDirectionInvertedFromDevice = objc.RegisterName("isDirectionInvertedFromDevice")
}

var (
	NSEventClassId NSEventClass
	NSEventSel     struct {
		OtherEventWithType            objc.SEL
		KeyEventWithType              objc.SEL
		Magnification                 objc.SEL
		Rotation                      objc.SEL
		TouchesMatchingPhase          objc.SEL
		LocationInWindow              objc.SEL
		Type                          objc.SEL
		Timestamp                     objc.SEL
		ModifierFlags                 objc.SEL
		ButtonNumber                  objc.SEL
		ScrollingDeltaX               objc.SEL
		ScrollingDeltaY               objc.SEL
		HasPreciseScrollingDeltas     objc.SEL
		KeyCode                       objc.SEL
		IsARepeat                     objc.SEL
		Characters                    objc.SEL
		CharactersIgnoringModifiers   objc.SEL
		AddLocalMonitor               objc.SEL
		RemoveMonitor                 objc.SEL
		Phase                         objc.SEL
		MomentumPhase                 objc.SEL
		WindowNumber                  objc.SEL
		IsDirectionInvertedFromDevice objc.SEL
	}
)

type (
	NSEvent      struct{ NSObject }
	NSEventClass struct{ NSObjectClass }
)

type NSEventType NSUInteger

type NSEventPhase NSUInteger

const (
	NSEventPhaseNone       NSEventPhase = 0
	NSEventPhaseBegan      NSEventPhase = 1
	NSEventPhaseStationary NSEventPhase = 2
	NSEventPhaseChanged    NSEventPhase = 4
	NSEventPhaseEnded      NSEventPhase = 8
	NSEventPhaseCancelled  NSEventPhase = 16
	NSEventPhaseMayBegin   NSEventPhase = 32
)

// AddLocalMonitor installs a monitor for this process's NSApplication events.
// The handler returns the event to dispatch, or zero to discard the event.
// RemoveMonitor must be called on the main thread before releasing the handler.
func (c NSEventClass) AddLocalMonitor(mask NSEventMask, handler objc.Block) (monitor NSObject) {
	monitor.ID = c.Send(NSEventSel.AddLocalMonitor, mask, handler)
	return
}

func (c NSEventClass) RemoveMonitor(monitor NSObject) {
	c.Send(NSEventSel.RemoveMonitor, monitor)
}

func (e NSEvent) Phase() NSEventPhase {
	return objc.Send[NSEventPhase](e.ID, NSEventSel.Phase)
}

func (e NSEvent) MomentumPhase() NSEventPhase {
	return objc.Send[NSEventPhase](e.ID, NSEventSel.MomentumPhase)
}

func (e NSEvent) WindowNumber() NSInteger {
	return objc.Send[NSInteger](e.ID, NSEventSel.WindowNumber)
}

func (e NSEvent) IsDirectionInvertedFromDevice() bool {
	return objc.Send[bool](e.ID, NSEventSel.IsDirectionInvertedFromDevice)
}

const (
	NSEventTypeLeftMouseDown      NSEventType = 1
	NSEventTypeLeftMouseUp        NSEventType = 2
	NSEventTypeRightMouseDown     NSEventType = 3
	NSEventTypeOtherMouseDown     NSEventType = 25
	NSEventTypeLeftMouseDragged   NSEventType = 6
	NSEventTypeKeyDown            NSEventType = 10
	NSEventTypeKeyUp              NSEventType = 11
	NSEventTypeApplicationDefined NSEventType = 15
)

// AppKit character equivalents differ from key-down text for deletion keys.
const (
	NSBackspaceCharacter    rune = 0x0008
	NSDeleteCharacter       rune = 0x007f
	NSUpArrowFunctionKey    rune = 0xf700
	NSDownArrowFunctionKey  rune = 0xf701
	NSLeftArrowFunctionKey  rune = 0xf702
	NSRightArrowFunctionKey rune = 0xf703
	NSF1FunctionKey         rune = 0xf704
	NSInsertFunctionKey     rune = 0xf727
	NSHomeFunctionKey       rune = 0xf729
	NSEndFunctionKey        rune = 0xf72b
	NSPageUpFunctionKey     rune = 0xf72c
	NSPageDownFunctionKey   rune = 0xf72d
)

type NSEventModifierFlags int

var nsKeyEventWithType func(objc.ID, objc.SEL, NSEventType, NSPoint, NSEventModifierFlags, NSTimeInterval, NSInteger, objc.ID, objc.ID, objc.ID, bool, uint16) objc.ID

func (c NSEventClass) KeyEventWithType(eventType NSEventType, location NSPoint, flags NSEventModifierFlags, timestamp NSTimeInterval, windowNumber NSInteger, context NSGraphicsContext, characters, unmodified NSString, repeat bool, keyCode uint16) NSEvent {
	return Cast[NSEvent](nsKeyEventWithType(objc.ID(c.Class), NSEventSel.KeyEventWithType, eventType, location, flags, timestamp, windowNumber, context.ID, characters.ID, unmodified.ID, repeat, keyCode))
}

func (c NSEventClass) OtherEventWithType(eventType NSEventType, location NSPoint, modifierFlags NSEventModifierFlags, timestamp NSTimeInterval, windowNumber NSInteger, context NSGraphicsContext, subtype cgo.Short, data1, data2 NSInteger) (res NSEvent) {
	res.ID = c.Send(NSEventSel.OtherEventWithType, eventType, location, modifierFlags, timestamp, windowNumber, context, subtype, data1, data2)
	return
}

func (e NSEvent) LocationInWindow() NSPoint {
	return objc.Send[NSPoint](e.ID, NSEventSel.LocationInWindow)
}

func (e NSEvent) Type() NSEventType {
	return objc.Send[NSEventType](e.ID, NSEventSel.Type)
}

func (e NSEvent) Timestamp() NSTimeInterval {
	return objc.Send[NSTimeInterval](e.ID, NSEventSel.Timestamp)
}

func (e NSEvent) ModifierFlags() NSEventModifierFlags {
	return objc.Send[NSEventModifierFlags](e.ID, NSEventSel.ModifierFlags)
}

func (e NSEvent) ButtonNumber() NSInteger {
	return objc.Send[NSInteger](e.ID, NSEventSel.ButtonNumber)
}

func (e NSEvent) ScrollingDeltaX() CGFloat {
	return objc.Send[CGFloat](e.ID, NSEventSel.ScrollingDeltaX)
}

func (e NSEvent) ScrollingDeltaY() CGFloat {
	return objc.Send[CGFloat](e.ID, NSEventSel.ScrollingDeltaY)
}

func (e NSEvent) HasPreciseScrollingDeltas() bool {
	return objc.Send[bool](e.ID, NSEventSel.HasPreciseScrollingDeltas)
}

func (e NSEvent) KeyCode() uint16 {
	return objc.Send[uint16](e.ID, NSEventSel.KeyCode)
}

func (e NSEvent) IsARepeat() bool {
	return objc.Send[bool](e.ID, NSEventSel.IsARepeat)
}

func (e NSEvent) Characters() (s NSString) {
	s.ID = e.Send(NSEventSel.Characters)
	return
}

func (e NSEvent) CharactersIgnoringModifiers() (s NSString) {
	s.ID = e.Send(NSEventSel.CharactersIgnoringModifiers)
	return
}

const (
	NSEventModifierFlagCapsLock   NSEventModifierFlags = 1 << 16
	NSEventModifierFlagShift      NSEventModifierFlags = 1 << 17
	NSEventModifierFlagControl    NSEventModifierFlags = 1 << 18
	NSEventModifierFlagOption     NSEventModifierFlags = 1 << 19
	NSEventModifierFlagCommand    NSEventModifierFlags = 1 << 20
	NSEventModifierFlagNumericPad NSEventModifierFlags = 1 << 21
)

type NSEventMask uint

// TODO: other event mask
const NSEventMaskAny NSEventMask = (9223372036854775807*2 + 1)

// NSResponder

func initNSResponder() {
	NSResponderClassId.Class = objc.GetClass("NSResponder")
}

type (
	NSResponder      struct{ NSObject }
	NSResponderClass struct{ NSObjectClass }
)

var NSResponderClassId NSObjectClass

// NSView

func initNSView() {
	NSViewClassId.Class = objc.GetClass("NSView")
	NSViewSel.Window = objc.RegisterName("window")
	NSViewSel.Frame = objc.RegisterName("frame")
	NSViewSel.SetFrame = objc.RegisterName("setFrame:")
	NSViewSel.Superview = objc.RegisterName("superview")
	NSViewSel.Bounds = objc.RegisterName("bounds")
	NSViewSel.ConvertRectToBacking = objc.RegisterName("convertRectToBacking:")
	NSViewSel.ConvertPointToView = objc.RegisterName("convertPoint:toView:")
	NSViewSel.ConvertPointFromView = objc.RegisterName("convertPoint:fromView:")
	NSViewSel.SetNeedsDisplay = objc.RegisterName("setNeedsDisplay:")
	NSViewSel.DisplayRectIgnoringOpacity = objc.RegisterName("displayRectIgnoringOpacity:")
	NSViewSel.Layer = objc.RegisterName("layer")
	NSViewSel.SetWantsBestResolutionOpenGLSurface = objc.RegisterName("setWantsBestResolutionOpenGLSurface:")
	NSViewSel.AddTrackingArea = objc.RegisterName("addTrackingArea:")
	NSViewSel.RemoveTrackingArea = objc.RegisterName("removeTrackingArea:")
	NSViewSel.CanBecomeKeyView = objc.RegisterName("canBecomeKeyView")
	NSViewSel.AcceptsFirstResponder = objc.RegisterName("acceptsFirstResponder")
	NSViewSel.MouseDownCanMoveWindow = objc.RegisterName("mouseDownCanMoveWindow")
	NSViewSel.WantsUpdateLayer = objc.RegisterName("wantsUpdateLayer")
	NSViewSel.UpdateLayer = objc.RegisterName("updateLayer")
	NSViewSel.DrawRect = objc.RegisterName("drawRect:")
	NSViewSel.ViewDidChangeBackingProperties = objc.RegisterName("viewDidChangeBackingProperties")
	NSViewSel.UpdateTrackingAreas = objc.RegisterName("updateTrackingAreas")
	NSViewSel.MouseEntered = objc.RegisterName("mouseEntered:")
	NSViewSel.MouseExited = objc.RegisterName("mouseExited:")
	NSViewSel.MouseMoved = objc.RegisterName("mouseMoved:")
	NSViewSel.MouseDragged = objc.RegisterName("mouseDragged:")
	NSViewSel.MouseDown = objc.RegisterName("mouseDown:")
	NSViewSel.MouseUp = objc.RegisterName("mouseUp:")
	NSViewSel.RightMouseDown = objc.RegisterName("rightMouseDown:")
	NSViewSel.RightMouseUp = objc.RegisterName("rightMouseUp:")
	NSViewSel.RightMouseDragged = objc.RegisterName("rightMouseDragged:")
	NSViewSel.OtherMouseDown = objc.RegisterName("otherMouseDown:")
	NSViewSel.OtherMouseUp = objc.RegisterName("otherMouseUp:")
	NSViewSel.OtherMouseDragged = objc.RegisterName("otherMouseDragged:")
	NSViewSel.Magnify = objc.RegisterName("magnifyWithEvent:")
	NSViewSel.Rotate = objc.RegisterName("rotateWithEvent:")
	NSViewSel.BeginGesture = objc.RegisterName("beginGestureWithEvent:")
	NSViewSel.EndGesture = objc.RegisterName("endGestureWithEvent:")
	NSViewSel.ScrollWheel = objc.RegisterName("scrollWheel:")
	NSViewSel.KeyDown = objc.RegisterName("keyDown:")
	NSViewSel.KeyUp = objc.RegisterName("keyUp:")
	NSViewSel.FlagsChanged = objc.RegisterName("flagsChanged:")
	NSViewSel.InputContext = objc.RegisterName("inputContext")
	NSViewSel.ConvertRectToView = objc.RegisterName("convertRect:toView:")
	NSViewSel.IsHiddenOrHasHiddenAncestor = objc.RegisterName("isHiddenOrHasHiddenAncestor")
	NSViewSel.RegisterDraggedTypes = objc.RegisterName("registerForDraggedTypes:")
	NSViewSel.UnregisterDraggedTypes = objc.RegisterName("unregisterDraggedTypes")
	NSViewSel.BeginDraggingSession = objc.RegisterName("beginDraggingSessionWithItems:event:source:")
	NSViewSel.DraggingEntered = objc.RegisterName("draggingEntered:")
	NSViewSel.DraggingUpdated = objc.RegisterName("draggingUpdated:")
	NSViewSel.DraggingExited = objc.RegisterName("draggingExited:")
	NSViewSel.PerformDragOperation = objc.RegisterName("performDragOperation:")
	NSViewSel.ConcludeDragOperation = objc.RegisterName("concludeDragOperation:")
	NSViewSel.DraggingSourceMask = objc.RegisterName("draggingSession:sourceOperationMaskForDraggingContext:")
	NSViewSel.DraggingSessionEnded = objc.RegisterName("draggingSession:endedAtPoint:operation:")
}

var (
	NSViewClassId NSViewClass
	NSViewSel     struct {
		Window                              objc.SEL
		Frame                               objc.SEL
		SetFrame                            objc.SEL
		Superview                           objc.SEL
		Bounds                              objc.SEL
		ConvertRectToBacking                objc.SEL
		ConvertPointToView                  objc.SEL
		ConvertPointFromView                objc.SEL
		SetNeedsDisplay                     objc.SEL
		DisplayRectIgnoringOpacity          objc.SEL
		Layer                               objc.SEL
		SetWantsBestResolutionOpenGLSurface objc.SEL
		AddTrackingArea                     objc.SEL
		RemoveTrackingArea                  objc.SEL
		CanBecomeKeyView                    objc.SEL
		AcceptsFirstResponder               objc.SEL
		MouseDownCanMoveWindow              objc.SEL
		WantsUpdateLayer                    objc.SEL
		UpdateLayer                         objc.SEL
		DrawRect                            objc.SEL
		ViewDidChangeBackingProperties      objc.SEL
		UpdateTrackingAreas                 objc.SEL
		MouseEntered                        objc.SEL
		MouseExited                         objc.SEL
		MouseMoved                          objc.SEL
		MouseDragged                        objc.SEL
		MouseDown                           objc.SEL
		MouseUp                             objc.SEL
		RightMouseDown                      objc.SEL
		RightMouseUp                        objc.SEL
		RightMouseDragged                   objc.SEL
		OtherMouseDown                      objc.SEL
		OtherMouseUp                        objc.SEL
		OtherMouseDragged                   objc.SEL
		Magnify                             objc.SEL
		Rotate                              objc.SEL
		BeginGesture                        objc.SEL
		EndGesture                          objc.SEL
		ScrollWheel                         objc.SEL
		KeyDown                             objc.SEL
		KeyUp                               objc.SEL
		FlagsChanged                        objc.SEL
		InputContext                        objc.SEL
		ConvertRectToView                   objc.SEL
		IsHiddenOrHasHiddenAncestor         objc.SEL
		RegisterDraggedTypes                objc.SEL
		UnregisterDraggedTypes              objc.SEL
		BeginDraggingSession                objc.SEL
		DraggingEntered                     objc.SEL
		DraggingUpdated                     objc.SEL
		DraggingExited                      objc.SEL
		PerformDragOperation                objc.SEL
		ConcludeDragOperation               objc.SEL
		DraggingSourceMask                  objc.SEL
		DraggingSessionEnded                objc.SEL
	}
)

type (
	NSView         struct{ NSResponder }
	NSViewClass    struct{ NSResponderClass }
	NSViewOverride struct {
		CanBecomeKeyView               func(self NSView) bool
		AcceptsFirstResponder          func(self NSView) bool
		MouseDownCanMoveWindow         func(self NSView) bool
		WantsUpdateLayer               func(self NSView) bool
		UpdateLayer                    func(self NSView)
		DrawRect                       func(self NSView, rect NSRect)
		ViewDidChangeBackingProperties func(self NSView)
		UpdateTrackingAreas            func(self NSView)
		MouseEntered                   func(self NSView, event NSEvent)
		MouseExited                    func(self NSView, event NSEvent)
		MouseMoved                     func(self NSView, event NSEvent)
		MouseDragged                   func(self NSView, event NSEvent)
		MouseDown                      func(self NSView, event NSEvent)
		MouseUp                        func(self NSView, event NSEvent)
		RightMouseDown                 func(self NSView, event NSEvent)
		RightMouseUp                   func(self NSView, event NSEvent)
		RightMouseDragged              func(self NSView, event NSEvent)
		OtherMouseDown                 func(self NSView, event NSEvent)
		OtherMouseUp                   func(self NSView, event NSEvent)
		OtherMouseDragged              func(self NSView, event NSEvent)
		Magnify                        func(self NSView, event NSEvent)
		Rotate                         func(self NSView, event NSEvent)
		BeginGesture                   func(self NSView, event NSEvent)
		EndGesture                     func(self NSView, event NSEvent)
		ScrollWheel                    func(self NSView, event NSEvent)
		KeyDown                        func(self NSView, event NSEvent)
		KeyUp                          func(self NSView, event NSEvent)
		FlagsChanged                   func(self NSView, event NSEvent)
	}
)

func ImplementNSView(className string, override NSViewOverride) (class NSViewClass, err error) {
	methods := make([]objc.MethodDef, 0, 24)
	if override.CanBecomeKeyView != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: NSViewSel.CanBecomeKeyView,
			Fn: func(self objc.ID, cmd objc.SEL) bool {
				return override.CanBecomeKeyView(Cast[NSView](self))
			},
		})
	}
	if override.AcceptsFirstResponder != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: NSViewSel.AcceptsFirstResponder,
			Fn: func(self objc.ID, cmd objc.SEL) bool {
				return override.AcceptsFirstResponder(Cast[NSView](self))
			},
		})
	}
	if override.WantsUpdateLayer != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: NSViewSel.WantsUpdateLayer,
			Fn: func(self objc.ID, cmd objc.SEL) bool {
				return override.WantsUpdateLayer(Cast[NSView](self))
			},
		})
	}
	if override.MouseDownCanMoveWindow != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: NSViewSel.MouseDownCanMoveWindow,
			Fn: func(self objc.ID, cmd objc.SEL) bool {
				return override.MouseDownCanMoveWindow(Cast[NSView](self))
			},
		})
	}
	if override.UpdateLayer != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: NSViewSel.UpdateLayer,
			Fn: func(self objc.ID, cmd objc.SEL) {
				override.UpdateLayer(Cast[NSView](self))
			},
		})
	}
	if override.ViewDidChangeBackingProperties != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: NSViewSel.ViewDidChangeBackingProperties,
			Fn: func(self objc.ID, cmd objc.SEL) {
				override.ViewDidChangeBackingProperties(Cast[NSView](self))
			},
		})
	}
	if override.UpdateTrackingAreas != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: NSViewSel.UpdateTrackingAreas,
			Fn: func(self objc.ID, cmd objc.SEL) {
				override.UpdateTrackingAreas(Cast[NSView](self))
			},
		})
	}
	addEventMethod := func(sel objc.SEL, fn func(NSView, NSEvent)) {
		if fn != nil {
			methods = append(methods, objc.MethodDef{
				Cmd: sel,
				Fn: func(self objc.ID, cmd objc.SEL, event objc.ID) {
					fn(Cast[NSView](self), Cast[NSEvent](event))
				},
			})
		}
	}
	addEventMethod(NSViewSel.MouseEntered, override.MouseEntered)
	addEventMethod(NSViewSel.MouseExited, override.MouseExited)
	addEventMethod(NSViewSel.MouseMoved, override.MouseMoved)
	addEventMethod(NSViewSel.MouseDragged, override.MouseDragged)
	addEventMethod(NSViewSel.MouseDown, override.MouseDown)
	addEventMethod(NSViewSel.MouseUp, override.MouseUp)
	addEventMethod(NSViewSel.RightMouseDown, override.RightMouseDown)
	addEventMethod(NSViewSel.RightMouseUp, override.RightMouseUp)
	addEventMethod(NSViewSel.RightMouseDragged, override.RightMouseDragged)
	addEventMethod(NSViewSel.OtherMouseDown, override.OtherMouseDown)
	addEventMethod(NSViewSel.OtherMouseUp, override.OtherMouseUp)
	addEventMethod(NSViewSel.OtherMouseDragged, override.OtherMouseDragged)
	addEventMethod(NSViewSel.Magnify, override.Magnify)
	addEventMethod(NSViewSel.Rotate, override.Rotate)
	addEventMethod(NSViewSel.BeginGesture, override.BeginGesture)
	addEventMethod(NSViewSel.EndGesture, override.EndGesture)
	addEventMethod(NSViewSel.ScrollWheel, override.ScrollWheel)
	addEventMethod(NSViewSel.KeyDown, override.KeyDown)
	addEventMethod(NSViewSel.KeyUp, override.KeyUp)
	addEventMethod(NSViewSel.FlagsChanged, override.FlagsChanged)

	class.Class, err = objc.RegisterClass(className, NSViewClassId.Class, nil, nil, methods)
	if err != nil {
		return
	}
	if override.DrawRect != nil {
		class.Class.AddMethod(NSViewSel.DrawRect, objc.IMP(
			cgo.NewCallback(func(self objc.ID, cmd objc.SEL, rect NSRect) {
				override.DrawRect(Cast[NSView](self), rect)
			})),
			"v@:{CGRect={CGPoint=dd}{CGSize=dd}}",
		)
	}
	return
}

func (v NSView) RegisterDraggedTypes(types NSArray) {
	v.Send(NSViewSel.RegisterDraggedTypes, types)
}

func (v NSView) UnregisterDraggedTypes() {
	v.Send(NSViewSel.UnregisterDraggedTypes)
}

func (v NSView) BeginDraggingSession(items NSArray, event NSEvent) DraggingSession {
	return Cast[DraggingSession](v.Send(NSViewSel.BeginDraggingSession, items, event, v))
}

// NSDraggingDestination and NSDraggingSource are protocols implemented by an NSView subclass.

type DraggingOverride struct {
	Entered    func(NSView, DraggingInfo) uint
	Updated    func(NSView, DraggingInfo) uint
	Exited     func(NSView, DraggingInfo)
	Perform    func(NSView, DraggingInfo) bool
	Conclude   func(NSView, DraggingInfo)
	SourceMask func(NSView, DraggingSession, uint) uint
	Ended      func(NSView, DraggingSession, NSPoint, uint)
}

func ImplementNSDragging(cls NSViewClass, override DraggingOverride) error {
	// NSView already adopts NSDraggingDestination and supplies default methods.
	// Only NSDraggingSource is new to this subclass.
	protocol := objc.GetProtocol("NSDraggingSource")
	if protocol == nil {
		return fmt.Errorf("AppKit NSDraggingSource protocol not found")
	}
	if !cls.Class.AddProtocol(protocol) {
		return fmt.Errorf("cannot add NSDraggingSource protocol")
	}
	add := func(sel objc.SEL, types string, callback any) {
		cls.Class.AddMethod(sel, objc.IMP(cgo.NewCallback(callback)), types)
	}
	add(NSViewSel.DraggingEntered, "Q@:@", func(self objc.ID, _ objc.SEL, info objc.ID) uint {
		return override.Entered(Cast[NSView](self), Cast[DraggingInfo](info))
	})
	add(NSViewSel.DraggingUpdated, "Q@:@", func(self objc.ID, _ objc.SEL, info objc.ID) uint {
		return override.Updated(Cast[NSView](self), Cast[DraggingInfo](info))
	})
	add(NSViewSel.DraggingExited, "v@:@", func(self objc.ID, _ objc.SEL, info objc.ID) {
		override.Exited(Cast[NSView](self), Cast[DraggingInfo](info))
	})
	add(NSViewSel.PerformDragOperation, "B@:@", func(self objc.ID, _ objc.SEL, info objc.ID) bool {
		return override.Perform(Cast[NSView](self), Cast[DraggingInfo](info))
	})
	add(NSViewSel.ConcludeDragOperation, "v@:@", func(self objc.ID, _ objc.SEL, info objc.ID) {
		override.Conclude(Cast[NSView](self), Cast[DraggingInfo](info))
	})
	add(NSViewSel.DraggingSourceMask, "Q@:@Q", func(self objc.ID, _ objc.SEL, session objc.ID, context uint) uint {
		return override.SourceMask(Cast[NSView](self), Cast[DraggingSession](session), context)
	})
	add(NSViewSel.DraggingSessionEnded, "v@:@{CGPoint=dd}Q", func(self objc.ID, _ objc.SEL, session objc.ID, point NSPoint, operation uint) {
		override.Ended(Cast[NSView](self), Cast[DraggingSession](session), point, operation)
	})
	return nil
}

// NSTextInputClient — protocol binding for IME.
//
// NSTextInputClient is a protocol, not an NSView method. ImplementNSTextInputClient
// adds it to an already-registered NSView subclass via AddProtocol + AddMethod,
// keeping NSView and NSTextInputClient independently composable.

func initNSTextInputClient() {
	NSTextInputClientSel.InsertText = objc.RegisterName("insertText:replacementRange:")
	NSTextInputClientSel.SetMarkedText = objc.RegisterName("setMarkedText:selectedRange:replacementRange:")
	NSTextInputClientSel.UnmarkText = objc.RegisterName("unmarkText")
	NSTextInputClientSel.HasMarkedText = objc.RegisterName("hasMarkedText")
	NSTextInputClientSel.MarkedRange = objc.RegisterName("markedRange")
	NSTextInputClientSel.SelectedRange = objc.RegisterName("selectedRange")
	NSTextInputClientSel.FirstRectForCharacterRange = objc.RegisterName("firstRectForCharacterRange:actualRange:")
	NSTextInputClientSel.AttributedSubstringForProposedRange = objc.RegisterName("attributedSubstringForProposedRange:actualRange:")
	NSTextInputClientSel.ValidAttributesForMarkedText = objc.RegisterName("validAttributesForMarkedText")
	NSTextInputClientSel.CharacterIndexForPoint = objc.RegisterName("characterIndexForPoint:")
	NSTextInputClientSel.DoCommandBySelector = objc.RegisterName("doCommandBySelector:")
}

var NSTextInputClientSel struct {
	InsertText                          objc.SEL
	SetMarkedText                       objc.SEL
	UnmarkText                          objc.SEL
	HasMarkedText                       objc.SEL
	MarkedRange                         objc.SEL
	SelectedRange                       objc.SEL
	FirstRectForCharacterRange          objc.SEL
	AttributedSubstringForProposedRange objc.SEL
	ValidAttributesForMarkedText        objc.SEL
	CharacterIndexForPoint              objc.SEL
	DoCommandBySelector                 objc.SEL
}

type NSTextInputClientOverride struct {
	InsertText                   func(self NSView, text string, replacementRange NSRange)
	SetMarkedText                func(self NSView, text string, selectedRange, replacementRange NSRange)
	UnmarkText                   func(self NSView)
	HasMarkedText                func(self NSView) bool
	MarkedRange                  func(self NSView) NSRange
	SelectedRange                func(self NSView) NSRange
	FirstRectForCharacterRange   func(self NSView, characterRange NSRange, actualRange uintptr) NSRect
	AttributedSubstring          func(self NSView, characterRange NSRange, actualRange uintptr) objc.ID
	ValidAttributesForMarkedText func(self NSView) objc.ID
	CharacterIndexForPoint       func(self NSView, point NSPoint) uint
	DoCommandBySelector          func(self NSView, selector objc.SEL)
}

// ImplementNSTextInputClient adds the NSTextInputClient protocol and its methods
// to an already-registered NSView subclass. If no methods are set, it's a no-op.
func ImplementNSTextInputClient(cls NSViewClass, override NSTextInputClientOverride) error {
	if !hasNSTextInputClient(override) {
		return nil
	}
	protocol := objc.GetProtocol("NSTextInputClient")
	if protocol == nil {
		return fmt.Errorf("NSTextInputClient protocol not found")
	}
	if !cls.Class.AddProtocol(protocol) {
		return fmt.Errorf("couldn't add NSTextInputClient protocol to %s", "NSView subclass")
	}

	add := func(sel objc.SEL, types string, imp uintptr) {
		cls.Class.AddMethod(sel, objc.IMP(imp), types)
	}

	if fn := override.InsertText; fn != nil {
		add(NSTextInputClientSel.InsertText, "v@:@{_NSRange=QQ}",
			cgo.NewCallback(func(self objc.ID, cmd objc.SEL, str objc.ID, replace NSRange) {
				fn(Cast[NSView](self), StringFromObject(str), replace)
			}))
	}
	if fn := override.SetMarkedText; fn != nil {
		add(NSTextInputClientSel.SetMarkedText, "v@:@{_NSRange=QQ}{_NSRange=QQ}",
			cgo.NewCallback(func(self objc.ID, cmd objc.SEL, str objc.ID, selected, replace NSRange) {
				fn(Cast[NSView](self), StringFromObject(str), selected, replace)
			}))
	}
	if fn := override.UnmarkText; fn != nil {
		add(NSTextInputClientSel.UnmarkText, "v@:",
			cgo.NewCallback(func(self objc.ID, cmd objc.SEL) { fn(Cast[NSView](self)) }))
	}
	if fn := override.HasMarkedText; fn != nil {
		add(NSTextInputClientSel.HasMarkedText, "B@:",
			cgo.NewCallback(func(self objc.ID, cmd objc.SEL) bool { return fn(Cast[NSView](self)) }))
	}
	if fn := override.MarkedRange; fn != nil {
		add(NSTextInputClientSel.MarkedRange, "{_NSRange=QQ}@:",
			cgo.NewCallback(func(self objc.ID, cmd objc.SEL) NSRange { return fn(Cast[NSView](self)) }))
	}
	if fn := override.SelectedRange; fn != nil {
		add(NSTextInputClientSel.SelectedRange, "{_NSRange=QQ}@:",
			cgo.NewCallback(func(self objc.ID, cmd objc.SEL) NSRange { return fn(Cast[NSView](self)) }))
	}
	if fn := override.FirstRectForCharacterRange; fn != nil {
		add(NSTextInputClientSel.FirstRectForCharacterRange, "{CGRect={CGPoint=dd}{CGSize=dd}}@:{_NSRange=QQ}^{_NSRange=QQ}",
			cgo.NewCallback(func(self objc.ID, cmd objc.SEL, r NSRange, actual uintptr) NSRect {
				return fn(Cast[NSView](self), r, actual)
			}))
	}
	if fn := override.AttributedSubstring; fn != nil {
		add(NSTextInputClientSel.AttributedSubstringForProposedRange, "@@:{_NSRange=QQ}^{_NSRange=QQ}",
			cgo.NewCallback(func(self objc.ID, cmd objc.SEL, r NSRange, actual uintptr) objc.ID {
				return fn(Cast[NSView](self), r, actual)
			}))
	}
	if fn := override.ValidAttributesForMarkedText; fn != nil {
		add(NSTextInputClientSel.ValidAttributesForMarkedText, "@@:",
			cgo.NewCallback(func(self objc.ID, cmd objc.SEL) objc.ID { return fn(Cast[NSView](self)) }))
	}
	if fn := override.CharacterIndexForPoint; fn != nil {
		add(NSTextInputClientSel.CharacterIndexForPoint, "Q@:{CGPoint=dd}",
			cgo.NewCallback(func(self objc.ID, cmd objc.SEL, p NSPoint) uint { return fn(Cast[NSView](self), p) }))
	}
	if fn := override.DoCommandBySelector; fn != nil {
		add(NSTextInputClientSel.DoCommandBySelector, "v@::",
			cgo.NewCallback(func(self objc.ID, cmd objc.SEL, aSelector objc.SEL) { fn(Cast[NSView](self), aSelector) }))
	}
	return nil
}

func hasNSTextInputClient(o NSTextInputClientOverride) bool {
	return o.InsertText != nil || o.SetMarkedText != nil || o.UnmarkText != nil ||
		o.HasMarkedText != nil || o.MarkedRange != nil || o.SelectedRange != nil ||
		o.FirstRectForCharacterRange != nil || o.AttributedSubstring != nil ||
		o.ValidAttributesForMarkedText != nil || o.CharacterIndexForPoint != nil ||
		o.DoCommandBySelector != nil
}

// NSTextInputContext

func initNSTextInputContext() {
	NSTextInputContextClassId.Class = objc.GetClass("NSTextInputContext")
	NSTextInputContextSel.CurrentInputContext = objc.RegisterName("currentInputContext")
	NSTextInputContextSel.HandleEvent = objc.RegisterName("handleEvent:")
	NSTextInputContextSel.Activate = objc.RegisterName("activate")
	NSTextInputContextSel.Deactivate = objc.RegisterName("deactivate")
	NSTextInputContextSel.DiscardMarkedText = objc.RegisterName("discardMarkedText")
}

var NSTextInputContextClassId NSTextInputContextClass

var NSTextInputContextSel struct {
	CurrentInputContext objc.SEL
	HandleEvent         objc.SEL
	Activate            objc.SEL
	Deactivate          objc.SEL
	DiscardMarkedText   objc.SEL
}

type NSTextInputContextClass struct{ NSObjectClass }
type NSTextInputContext struct{ NSObject }

func (c NSTextInputContextClass) CurrentInputContext() (res NSTextInputContext) {
	res.ID = c.Send(NSTextInputContextSel.CurrentInputContext)
	return
}

// InputContext returns the view's input context, or a zero context (Valid()==false)
// if the view is not an active text input client.
func (v NSView) InputContext() (res NSTextInputContext) {
	res.ID = v.Send(NSViewSel.InputContext)
	return
}

func (c NSTextInputContext) Valid() bool { return c.ID != 0 }

// HandleEvent feeds a key event to the input method, which routes it to the
// client's insertText/setMarkedText/doCommandBySelector. Returns true if handled.
func (c NSTextInputContext) HandleEvent(event NSEvent) bool {
	return objc.Send[bool](c.ID, NSTextInputContextSel.HandleEvent, event.ID)
}

func (c NSTextInputContext) Activate()          { c.Send(NSTextInputContextSel.Activate) }
func (c NSTextInputContext) Deactivate()        { c.Send(NSTextInputContextSel.Deactivate) }
func (c NSTextInputContext) DiscardMarkedText() { c.Send(NSTextInputContextSel.DiscardMarkedText) }

// ConvertRectToWindow converts rect from the view's coordinates to its window's
// coordinates (convertRect:toView:nil).
func (v NSView) ConvertRectToWindow(rect NSRect) NSRect {
	return objc.Send[NSRect](v.ID, NSViewSel.ConvertRectToView, rect, objc.ID(0))
}

func (v NSView) ConvertRectToView(rect NSRect, target NSView) NSRect {
	return objc.Send[NSRect](v.ID, NSViewSel.ConvertRectToView, rect, target.ID)
}

// ConvertRectToScreen converts rect from window coordinates to screen coordinates.
func (w NSWindow) ConvertRectToScreen(rect NSRect) NSRect {
	return objc.Send[NSRect](w.ID, NSWindowSel.ConvertRectToScreen, rect)
}

func (c NSViewClass) Alloc() (res NSView) {
	res.NSObject = c.NSResponderClass.Alloc()
	return
}

func (v NSView) Init() (res NSView) {
	res.ID = v.Send(NSObjectSel.Init)
	return
}

func (v NSView) Window() (res NSWindow) {
	res.ID = v.Send(NSViewSel.Window)
	return
}

func (v NSView) Frame() NSRect {
	return objc.Send[NSRect](v.ID, NSViewSel.Frame)
}

func (v NSView) SetFrame(frame NSRect) {
	v.Send(NSViewSel.SetFrame, frame)
}

func (v NSView) Superview() (res NSView) {
	res.ID = v.Send(NSViewSel.Superview)
	return
}

func (v NSView) Bounds() NSRect {
	return objc.Send[NSRect](v.ID, NSViewSel.Bounds)
}

func (v NSView) MouseDownCanMoveWindow() bool {
	return objc.Send[bool](v.ID, NSViewSel.MouseDownCanMoveWindow)
}

func (v NSView) IsHiddenOrHasHiddenAncestor() bool {
	return objc.Send[bool](v.ID, NSViewSel.IsHiddenOrHasHiddenAncestor)
}

func (v NSView) ConvertRectToBacking(rect NSRect) NSRect {
	return objc.Send[NSRect](v.ID, NSViewSel.ConvertRectToBacking, rect)
}

func (v NSView) ConvertPointFromView(point NSPoint, view NSView) NSPoint {
	return objc.Send[NSPoint](v.ID, NSViewSel.ConvertPointFromView, point, view)
}

func (v NSView) SetNeedsDisplay(needsDisplay bool) {
	v.Send(NSViewSel.SetNeedsDisplay, needsDisplay)
}

func (v NSView) DisplayRectIgnoringOpacity(rect NSRect) {
	v.Send(NSViewSel.DisplayRectIgnoringOpacity, rect)
}

func (v NSView) Layer() quartzcore.CALayer {
	return Cast[quartzcore.CALayer](v.Send(NSViewSel.Layer))
}

// SetWantsBestResolutionOpenGLSurface makes an OpenGL-backed view render at the
// full backing (Retina) pixel resolution instead of a point-sized surface that
// the window server would upscale.
func (v NSView) SetWantsBestResolutionOpenGLSurface(flag bool) {
	v.Send(NSViewSel.SetWantsBestResolutionOpenGLSurface, flag)
}

func (v NSView) AddTrackingArea(area NSTrackingArea) {
	v.Send(NSViewSel.AddTrackingArea, area)
}

func (v NSView) RemoveTrackingArea(area NSTrackingArea) {
	v.Send(NSViewSel.RemoveTrackingArea, area)
}

// NSTrackingArea

func initNSTrackingArea() {
	NSTrackingAreaClassId.Class = objc.GetClass("NSTrackingArea")
	NSTrackingAreaSel.InitWith = objc.RegisterName("initWithRect:options:owner:userInfo:")
}

var (
	NSTrackingAreaClassId NSTrackingAreaClass
	NSTrackingAreaSel     struct {
		InitWith objc.SEL
	}
)

type (
	NSTrackingArea        struct{ NSObject }
	NSTrackingAreaClass   struct{ NSObjectClass }
	NSTrackingAreaOptions NSUInteger
)

const (
	NSTrackingMouseEnteredAndExited NSTrackingAreaOptions = 1 << 0
	NSTrackingMouseMoved            NSTrackingAreaOptions = 1 << 1
	NSTrackingActiveAlways          NSTrackingAreaOptions = 1 << 7
	NSTrackingInVisibleRect         NSTrackingAreaOptions = 1 << 9
)

func (c NSTrackingAreaClass) Alloc() (res NSTrackingArea) {
	res.NSObject = c.NSObjectClass.Alloc()
	return
}

func (a NSTrackingArea) InitWith(rect NSRect, options NSTrackingAreaOptions, owner NSView, userInfo NSObject) NSTrackingArea {
	return Cast[NSTrackingArea](a.Send(NSTrackingAreaSel.InitWith, rect, options, owner, userInfo))
}

// NSControl

func initNSControl() {
	NSControlClassId.Class = objc.GetClass("NSControl")
	NSControlSel.SetEnabled = objc.RegisterName("setEnabled:")
}

var (
	NSControlClassId NSControlClass
	NSControlSel     struct {
		SetEnabled objc.SEL
	}
)

type (
	NSControl      struct{ NSView }
	NSControlClass struct{ NSViewClass }
)

func (c NSControl) SetEnabled(enabled bool) {
	c.Send(NSControlSel.SetEnabled, enabled)
}

// NSButton

func initNSButton() {
	NSButtonClassId.Class = objc.GetClass("NSButton")
}

var NSButtonClassId NSButtonClass

type (
	NSButton      struct{ NSControl }
	NSButtonClass struct{ NSControlClass }
)

// NSWindow

func initNSWindow() {
	NSWindowSel.DisplayLinkWithTarget = objc.RegisterName("displayLinkWithTarget:selector:")
	NSWindowSel.SetOpaque = objc.RegisterName("setOpaque:")
	NSWindowSel.SetHasShadow = objc.RegisterName("setHasShadow:")
	NSWindowSel.SetBackgroundColor = objc.RegisterName("setBackgroundColor:")
	NSWindowClassId.Class = objc.GetClass("NSWindow")
	NSWindowSel.InitWith = objc.RegisterName("initWithContentRect:styleMask:backing:defer:")
	NSWindowSel.Center = objc.RegisterName("center")
	NSWindowSel.Title = objc.RegisterName("title")
	NSWindowSel.SetTitle = objc.RegisterName("setTitle:")
	NSWindowSel.SetAppearance = objc.RegisterName("setAppearance:")
	NSWindowSel.TitleVisibility = objc.RegisterName("titleVisibility")
	NSWindowSel.SetTitleVisibility = objc.RegisterName("setTitleVisibility:")
	NSWindowSel.TitlebarAppearsTransparent = objc.RegisterName("titlebarAppearsTransparent")
	NSWindowSel.SetTitlebarAppearsTransparent = objc.RegisterName("setTitlebarAppearsTransparent:")
	NSWindowSel.SetDelegate = objc.RegisterName("setDelegate:")
	NSWindowSel.ContentView = objc.RegisterName("contentView")
	NSWindowSel.SetContentView = objc.RegisterName("setContentView:")
	NSWindowSel.SetCollectionBehavior = objc.RegisterName("setCollectionBehavior:")
	NSWindowSel.SetAcceptsMouseMovedEvents = objc.RegisterName("setAcceptsMouseMovedEvents:")
	NSWindowSel.SetRestorable = objc.RegisterName("setRestorable:")
	NSWindowSel.SetReleasedWhenClosed = objc.RegisterName("setReleasedWhenClosed:")
	NSWindowSel.BackingScaleFactor = objc.RegisterName("backingScaleFactor")
	NSWindowSel.FirstResponder = objc.RegisterName("firstResponder")
	NSWindowSel.MakeFirstResponder = objc.RegisterName("makeFirstResponder:")
	NSWindowSel.MakeKeyAndOrderFront = objc.RegisterName("makeKeyAndOrderFront:")
	NSWindowSel.OrderFront = objc.RegisterName("orderFront:")
	NSWindowSel.Display = objc.RegisterName("display")
	NSWindowSel.OrderOut = objc.RegisterName("orderOut:")
	NSWindowSel.AddChildWindow = objc.RegisterName("addChildWindow:ordered:")
	NSWindowSel.RemoveChildWindow = objc.RegisterName("removeChildWindow:")
	NSWindowSel.PerformClose = objc.RegisterName("performClose:")
	NSWindowSel.Close = objc.RegisterName("close")
	NSWindowSel.SendEvent = objc.RegisterName("sendEvent:")
	NSWindowSel.InstanceMethodForSelector = objc.RegisterName("instanceMethodForSelector:")
	NSWindowSel.CanBecomeKeyWindow = objc.RegisterName("canBecomeKeyWindow")
	NSWindowSel.CanBecomeMainWindow = objc.RegisterName("canBecomeMainWindow")
	NSWindowSel.Frame = objc.RegisterName("frame")
	NSWindowSel.WindowNumber = objc.RegisterName("windowNumber")
	NSWindowSel.WindowNumberAtPoint = objc.RegisterName("windowNumberAtPoint:belowWindowWithWindowNumber:")
	NSWindowSel.ContentRectForFrameRect = objc.RegisterName("contentRectForFrameRect:")
	NSWindowSel.SetFrameTopLeftPoint = objc.RegisterName("setFrameTopLeftPoint:")
	NSWindowSel.SetFrameDisplay = objc.RegisterName("setFrame:display:")
	NSWindowSel.MouseLocationOutsideOfEventStream = objc.RegisterName("mouseLocationOutsideOfEventStream")
	NSWindowSel.SetContentSize = objc.RegisterName("setContentSize:")
	NSWindowSel.SetContentMinSize = objc.RegisterName("setContentMinSize:")
	NSWindowSel.SetLevel = objc.RegisterName("setLevel:")
	NSWindowSel.ConvertRectToScreen = objc.RegisterName("convertRectToScreen:")
	NSWindowSel.StyleMask = objc.RegisterName("styleMask")
	NSWindowSel.SetStyleMask = objc.RegisterName("setStyleMask:")
	NSWindowSel.Screen = objc.RegisterName("screen")
	NSWindowSel.IsVisible = objc.RegisterName("isVisible")
	NSWindowSel.IsMiniaturized = objc.RegisterName("isMiniaturized")
	NSWindowSel.IsZoomed = objc.RegisterName("isZoomed")
	NSWindowSel.Miniaturize = objc.RegisterName("miniaturize:")
	NSWindowSel.Deminiaturize = objc.RegisterName("deminiaturize:")
	NSWindowSel.Zoom = objc.RegisterName("zoom:")
	NSWindowSel.ToggleFullScreen = objc.RegisterName("toggleFullScreen:")
	NSWindowSel.StandardWindowButton = objc.RegisterName("standardWindowButton:")
	NSWindowSel.PerformWindowDrag = objc.RegisterName("performWindowDragWithEvent:")
}

var (
	NSWindowClassId NSWindowClass
	NSWindowSel     struct {
		DisplayLinkWithTarget             objc.SEL
		InitWith                          objc.SEL
		Center                            objc.SEL
		Title                             objc.SEL
		SetTitle                          objc.SEL
		SetAppearance                     objc.SEL
		TitleVisibility                   objc.SEL
		SetTitleVisibility                objc.SEL
		TitlebarAppearsTransparent        objc.SEL
		SetTitlebarAppearsTransparent     objc.SEL
		SetDelegate                       objc.SEL
		ContentView                       objc.SEL
		SetContentView                    objc.SEL
		SetCollectionBehavior             objc.SEL
		SetAcceptsMouseMovedEvents        objc.SEL
		SetRestorable                     objc.SEL
		SetReleasedWhenClosed             objc.SEL
		SetOpaque                         objc.SEL
		SetHasShadow                      objc.SEL
		SetBackgroundColor                objc.SEL
		BackingScaleFactor                objc.SEL
		FirstResponder                    objc.SEL
		MakeFirstResponder                objc.SEL
		MakeKeyAndOrderFront              objc.SEL
		OrderFront                        objc.SEL
		Display                           objc.SEL
		OrderOut                          objc.SEL
		AddChildWindow                    objc.SEL
		RemoveChildWindow                 objc.SEL
		PerformClose                      objc.SEL
		Close                             objc.SEL
		SendEvent                         objc.SEL
		InstanceMethodForSelector         objc.SEL
		CanBecomeKeyWindow                objc.SEL
		CanBecomeMainWindow               objc.SEL
		Frame                             objc.SEL
		WindowNumber                      objc.SEL
		WindowNumberAtPoint               objc.SEL
		ContentRectForFrameRect           objc.SEL
		SetFrameTopLeftPoint              objc.SEL
		SetFrameDisplay                   objc.SEL
		MouseLocationOutsideOfEventStream objc.SEL
		SetContentSize                    objc.SEL
		SetContentMinSize                 objc.SEL
		SetLevel                          objc.SEL
		ConvertRectToScreen               objc.SEL
		StyleMask                         objc.SEL
		SetStyleMask                      objc.SEL
		Screen                            objc.SEL
		IsVisible                         objc.SEL
		IsMiniaturized                    objc.SEL
		IsZoomed                          objc.SEL
		Miniaturize                       objc.SEL
		Deminiaturize                     objc.SEL
		Zoom                              objc.SEL
		ToggleFullScreen                  objc.SEL
		StandardWindowButton              objc.SEL
		PerformWindowDrag                 objc.SEL
	}
)

type (
	NSWindow         struct{ NSObject }
	NSWindowClass    struct{ NSObjectClass }
	NSWindowOverride struct {
		SendEvent           func(self NSWindow, event NSEvent)
		CanBecomeKeyWindow  func(self NSWindow) bool
		CanBecomeMainWindow func(self NSWindow) bool
	}
)

func ImplementNSWindow(className string, override NSWindowOverride) (class NSWindowClass, err error) {
	methods := make([]objc.MethodDef, 0, 2)
	if override.SendEvent != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: NSWindowSel.SendEvent,
			Fn: func(self objc.ID, cmd objc.SEL, event objc.ID) {
				override.SendEvent(Cast[NSWindow](self), Cast[NSEvent](event))
			},
		})
	}
	if override.CanBecomeKeyWindow != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: NSWindowSel.CanBecomeKeyWindow,
			Fn: func(self objc.ID, cmd objc.SEL) bool {
				return override.CanBecomeKeyWindow(Cast[NSWindow](self))
			},
		})
	}
	if override.CanBecomeMainWindow != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: NSWindowSel.CanBecomeMainWindow,
			Fn: func(self objc.ID, cmd objc.SEL) bool {
				return override.CanBecomeMainWindow(Cast[NSWindow](self))
			},
		})
	}
	class.Class, err = objc.RegisterClass(className, NSWindowClassId.Class, nil, nil, methods)
	return
}

func (c NSWindowClass) Alloc() (res NSWindow) {
	res.NSObject = c.NSObjectClass.Alloc()
	return
}

func (c NSWindowClass) WindowNumberAtPoint(point NSPoint, belowWindowNumber NSInteger) NSInteger {
	return NSInteger(c.Send(NSWindowSel.WindowNumberAtPoint, point, belowWindowNumber))
}

func (w NSWindow) WindowNumber() NSInteger {
	return objc.Send[NSInteger](w.ID, NSWindowSel.WindowNumber)
}

func (w NSWindow) InitWith(contentRect NSRect, styleMask NSWindowStyleMask, backing NSBackingStoreType, defer_ bool) (res NSWindow) {
	res.ID = w.Send(NSWindowSel.InitWith, contentRect, styleMask, backing, defer_)
	return
}

// SuperSendEvent calls NSWindow's sendEvent: from a SendEvent override.
// objc.SendSuper starts from the receiver's runtime class, so it recurses
// forever once that class has been subclassed at runtime (as KVO does).
func (w NSWindow) SuperSendEvent(event NSEvent) {
	imp := objc.Send[uintptr](objc.ID(NSWindowClassId.Class), NSWindowSel.InstanceMethodForSelector, NSWindowSel.SendEvent)
	purego.SyscallN(imp, uintptr(w.ID), uintptr(NSWindowSel.SendEvent), uintptr(event.ID))
}

func (w NSWindow) Center() {
	w.Send(NSWindowSel.Center)
}

func (w NSWindow) Title() string {
	var title NSString
	title.ID = w.Send(NSWindowSel.Title)
	return title.UTF8String()
}

func (w NSWindow) SetTitle(title string) {
	w.Send(NSWindowSel.SetTitle, ToNSString(title))
}

func (w NSWindow) SetAppearance(appearance NSAppearance) {
	w.Send(NSWindowSel.SetAppearance, appearance)
}

func (w NSWindow) TitleVisibility() NSWindowTitleVisibility {
	return objc.Send[NSWindowTitleVisibility](w.ID, NSWindowSel.TitleVisibility)
}

func (w NSWindow) SetTitleVisibility(value NSWindowTitleVisibility) {
	w.Send(NSWindowSel.SetTitleVisibility, value)
}

func (w NSWindow) TitlebarAppearsTransparent() bool {
	return objc.Send[bool](w.ID, NSWindowSel.TitlebarAppearsTransparent)
}

func (w NSWindow) SetTitlebarAppearsTransparent(value bool) {
	w.Send(NSWindowSel.SetTitlebarAppearsTransparent, value)
}

func (w NSWindow) ContentView() (res NSView) {
	res.ID = w.Send(NSWindowSel.ContentView)
	return
}

func (w NSWindow) SetContentView(view NSView) {
	w.Send(NSWindowSel.SetContentView, view)
}

func (w NSWindow) SetDelegate(delegate NSWindowDelegate) {
	w.Send(NSWindowSel.SetDelegate, delegate)
}

func (w NSWindow) SetCollectionBehavior(behavior NSWindowCollectionBehavior) {
	w.Send(NSWindowSel.SetCollectionBehavior, behavior)
}

func (w NSWindow) SetAcceptsMouseMovedEvents(v bool) {
	w.Send(NSWindowSel.SetAcceptsMouseMovedEvents, v)
}

func (w NSWindow) SetRestorable(v bool) {
	w.Send(NSWindowSel.SetRestorable, v)
}

func (w NSWindow) SetReleasedWhenClosed(v bool) {
	w.Send(NSWindowSel.SetReleasedWhenClosed, v)
}

func (w NSWindow) SetOpaque(v bool)                 { w.Send(NSWindowSel.SetOpaque, v) }
func (w NSWindow) SetHasShadow(v bool)              { w.Send(NSWindowSel.SetHasShadow, v) }
func (w NSWindow) SetBackgroundColor(color NSColor) { w.Send(NSWindowSel.SetBackgroundColor, color) }

func (w NSWindow) BackingScaleFactor() CGFloat {
	return objc.Send[CGFloat](w.ID, NSWindowSel.BackingScaleFactor)
}

func (w NSWindow) FirstResponder() (res NSResponder) {
	res.ID = w.Send(NSWindowSel.FirstResponder)
	return
}

func (w NSWindow) MakeFirstResponder(responder NSResponder) bool {
	return objc.Send[bool](w.ID, NSWindowSel.MakeFirstResponder, responder)
}

func (w NSWindow) MakeKeyAndOrderFront(sender objc.ID) {
	w.Send(NSWindowSel.MakeKeyAndOrderFront, sender)
}

func (w NSWindow) OrderFront(sender objc.ID) {
	w.Send(NSWindowSel.OrderFront, sender)
}

func (w NSWindow) Display() {
	w.Send(NSWindowSel.Display)
}

func (w NSWindow) OrderOut(sender objc.ID) {
	w.Send(NSWindowSel.OrderOut, sender)
}

func (w NSWindow) AddChildWindow(childWin NSWindow, ordered NSWindowOrderingMode) {
	w.Send(NSWindowSel.AddChildWindow, childWin, ordered)
}

func (w NSWindow) RemoveChildWindow(childWin NSWindow) {
	w.Send(NSWindowSel.RemoveChildWindow, childWin)
}

func (w NSWindow) PerformClose(sender objc.ID) {
	w.Send(NSWindowSel.PerformClose, sender)
}

func (w NSWindow) Close() {
	w.Send(NSWindowSel.Close)
}

func (w NSWindow) Frame() NSRect {
	return objc.Send[NSRect](w.ID, NSWindowSel.Frame)
}

func (w NSWindow) ContentRectForFrameRect(frame NSRect) NSRect {
	return objc.Send[NSRect](w.ID, NSWindowSel.ContentRectForFrameRect, frame)
}

func (w NSWindow) SetFrameTopLeftPoint(point NSPoint) {
	w.Send(NSWindowSel.SetFrameTopLeftPoint, point)
}

func (w NSWindow) SetFrameDisplay(frame NSRect, display bool) {
	w.Send(NSWindowSel.SetFrameDisplay, frame, display)
}

func (w NSWindow) MouseLocationOutsideOfEventStream() NSPoint {
	return objc.Send[NSPoint](w.ID, NSWindowSel.MouseLocationOutsideOfEventStream)
}

func (w NSWindow) SetContentSize(size NSSize) {
	w.Send(NSWindowSel.SetContentSize, size)
}

func (w NSWindow) SetContentMinSize(size NSSize) {
	w.Send(NSWindowSel.SetContentMinSize, size)
}

func (w NSWindow) SetLevel(level NSInteger) {
	w.Send(NSWindowSel.SetLevel, level)
}

func (w NSWindow) StyleMask() NSWindowStyleMask {
	return objc.Send[NSWindowStyleMask](w.ID, NSWindowSel.StyleMask)
}

func (w NSWindow) SetStyleMask(mask NSWindowStyleMask) { w.Send(NSWindowSel.SetStyleMask, mask) }

func (w NSWindow) Screen() (screen NSScreen) {
	screen.ID = w.Send(NSWindowSel.Screen)
	return
}

// DisplayLinkWithTarget is available on macOS 14 and later and returns an
// autoreleased link associated with this window's current screen.
func (w NSWindow) DisplayLinkWithTarget(target NSObject, selector objc.SEL) quartzcore.CADisplayLink {
	return Cast[quartzcore.CADisplayLink](w.Send(NSWindowSel.DisplayLinkWithTarget, target.ID, selector))
}

func (w NSWindow) IsVisible() bool {
	return objc.Send[bool](w.ID, NSWindowSel.IsVisible)
}

func (w NSWindow) IsMiniaturized() bool {
	return objc.Send[bool](w.ID, NSWindowSel.IsMiniaturized)
}

func (w NSWindow) IsZoomed() bool {
	return objc.Send[bool](w.ID, NSWindowSel.IsZoomed)
}

func (w NSWindow) Miniaturize(sender objc.ID) {
	w.Send(NSWindowSel.Miniaturize, sender)
}

func (w NSWindow) Deminiaturize(sender objc.ID) {
	w.Send(NSWindowSel.Deminiaturize, sender)
}

func (w NSWindow) Zoom(sender objc.ID) {
	w.Send(NSWindowSel.Zoom, sender)
}

func (w NSWindow) ToggleFullScreen(sender objc.ID) {
	w.Send(NSWindowSel.ToggleFullScreen, sender)
}

func (w NSWindow) StandardWindowButton(button NSWindowButton) (res NSButton) {
	res.ID = w.Send(NSWindowSel.StandardWindowButton, button)
	return
}

func (w NSWindow) PerformWindowDrag(event NSEvent) {
	w.Send(NSWindowSel.PerformWindowDrag, event)
}

// NSWindowDelegate

func initNSWindowDelegate() {
	NSWindowDelegateClassId.Class = objc.GetClass("NSWindowDelegate")
	NSWindowDelegateSel.WindowShouldClose = objc.RegisterName("windowShouldClose:")
	NSWindowDelegateSel.WindowWillClose = objc.RegisterName("windowWillClose:")
	NSWindowDelegateSel.WindowDidMove = objc.RegisterName("windowDidMove:")
	NSWindowDelegateSel.WindowDidResize = objc.RegisterName("windowDidResize:")
	NSWindowDelegateSel.WindowDidBecomeKey = objc.RegisterName("windowDidBecomeKey:")
	NSWindowDelegateSel.WindowDidResignKey = objc.RegisterName("windowDidResignKey:")
	NSWindowDelegateSel.WindowDidBecomeMain = objc.RegisterName("windowDidBecomeMain:")
	NSWindowDelegateSel.WindowDidResignMain = objc.RegisterName("windowDidResignMain:")
	NSWindowDelegateSel.WindowDidChangeOcclusionState = objc.RegisterName("windowDidChangeOcclusionState:")
	NSWindowDelegateSel.WindowShouldZoom = objc.RegisterName("windowShouldZoom:toFrame:")
	NSWindowDelegateSel.WindowDidMiniaturize = objc.RegisterName("windowDidMiniaturize:")
	NSWindowDelegateSel.WindowDidDeminiaturize = objc.RegisterName("windowDidDeminiaturize:")
	NSWindowDelegateSel.WindowDidEnterFullScreen = objc.RegisterName("windowDidEnterFullScreen:")
	NSWindowDelegateSel.WindowDidExitFullScreen = objc.RegisterName("windowDidExitFullScreen:")
	NSWindowDelegateSel.WindowWillEnterFullScreen = objc.RegisterName("windowWillEnterFullScreen:")
	NSWindowDelegateSel.WindowWillExitFullScreen = objc.RegisterName("windowWillExitFullScreen:")
	NSWindowDelegateSel.WindowDidFailToEnterFullScreen = objc.RegisterName("windowDidFailToEnterFullScreen:")
	NSWindowDelegateSel.WindowDidFailToExitFullScreen = objc.RegisterName("windowDidFailToExitFullScreen:")
}

var (
	NSWindowDelegateClassId NSWindowDelegateClass
	NSWindowDelegateSel     struct {
		WindowShouldClose              objc.SEL
		WindowWillClose                objc.SEL
		WindowDidMove                  objc.SEL
		WindowDidResize                objc.SEL
		WindowDidBecomeKey             objc.SEL
		WindowDidResignKey             objc.SEL
		WindowDidBecomeMain            objc.SEL
		WindowDidResignMain            objc.SEL
		WindowDidChangeOcclusionState  objc.SEL
		WindowShouldZoom               objc.SEL
		WindowDidMiniaturize           objc.SEL
		WindowDidDeminiaturize         objc.SEL
		WindowDidEnterFullScreen       objc.SEL
		WindowDidExitFullScreen        objc.SEL
		WindowWillEnterFullScreen      objc.SEL
		WindowWillExitFullScreen       objc.SEL
		WindowDidFailToEnterFullScreen objc.SEL
		WindowDidFailToExitFullScreen  objc.SEL
	}
)

type (
	NSWindowDelegate         struct{ NSObject }
	NSWindowDelegateClass    struct{ NSObjectClass }
	NSWindowDelegateOverride struct {
		WindowDidChangeOcclusionState  func(self NSWindowDelegate, notification NSNotification)
		WindowShouldClose              func(self NSWindowDelegate, sender NSWindow) bool
		WindowWillClose                func(self NSWindowDelegate, notification NSNotification)
		WindowDidMove                  func(self NSWindowDelegate, notification NSNotification)
		WindowDidResize                func(self NSWindowDelegate, notification NSNotification)
		WindowDidBecomeKey             func(self NSWindowDelegate, notification NSNotification)
		WindowDidResignKey             func(self NSWindowDelegate, notification NSNotification)
		WindowDidBecomeMain            func(self NSWindowDelegate, notification NSNotification)
		WindowDidResignMain            func(self NSWindowDelegate, notification NSNotification)
		WindowShouldZoom               func(self NSWindowDelegate, sender NSWindow, frame NSRect) bool
		WindowDidMiniaturize           func(self NSWindowDelegate, notification NSNotification)
		WindowDidDeminiaturize         func(self NSWindowDelegate, notification NSNotification)
		WindowDidEnterFullScreen       func(self NSWindowDelegate, notification NSNotification)
		WindowDidExitFullScreen        func(self NSWindowDelegate, notification NSNotification)
		WindowWillEnterFullScreen      func(self NSWindowDelegate, notification NSNotification)
		WindowWillExitFullScreen       func(self NSWindowDelegate, notification NSNotification)
		WindowDidFailToEnterFullScreen func(self NSWindowDelegate, window NSWindow)
		WindowDidFailToExitFullScreen  func(self NSWindowDelegate, window NSWindow)
	}
)

func ImplementNSWindowDelegate(className string, override NSWindowDelegateOverride) (class NSWindowDelegateClass, err error) {
	methods := make([]objc.MethodDef, 0, 10)
	if override.WindowWillClose != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: NSWindowDelegateSel.WindowWillClose,
			Fn: func(self objc.ID, cmd objc.SEL, arg objc.ID) {
				override.WindowWillClose(Cast[NSWindowDelegate](self), Cast[NSNotification](arg))
			},
		})
	}
	if override.WindowShouldClose != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: NSWindowDelegateSel.WindowShouldClose,
			Fn: func(self objc.ID, cmd objc.SEL, arg objc.ID) bool {
				if override.WindowShouldClose != nil {
					return override.WindowShouldClose(Cast[NSWindowDelegate](self), Cast[NSWindow](arg))
				}
				return true
			},
		})
	}
	if override.WindowDidMove != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: NSWindowDelegateSel.WindowDidMove,
			Fn: func(self objc.ID, cmd objc.SEL, arg objc.ID) {
				override.WindowDidMove(Cast[NSWindowDelegate](self), Cast[NSNotification](arg))
			},
		})
	}
	if override.WindowDidResize != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: NSWindowDelegateSel.WindowDidResize,
			Fn: func(self objc.ID, cmd objc.SEL, arg objc.ID) {
				if override.WindowDidResize != nil {
					override.WindowDidResize(Cast[NSWindowDelegate](self), Cast[NSNotification](arg))
				}
			},
		})
	}
	if override.WindowDidBecomeKey != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: NSWindowDelegateSel.WindowDidBecomeKey,
			Fn: func(self objc.ID, cmd objc.SEL, arg objc.ID) {
				if override.WindowDidBecomeKey != nil {
					override.WindowDidBecomeKey(Cast[NSWindowDelegate](self), Cast[NSNotification](arg))
				}
			},
		})
	}
	if override.WindowDidResignKey != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: NSWindowDelegateSel.WindowDidResignKey,
			Fn: func(self objc.ID, cmd objc.SEL, arg objc.ID) {
				if override.WindowDidResignKey != nil {
					override.WindowDidResignKey(Cast[NSWindowDelegate](self), Cast[NSNotification](arg))
				}
			},
		})
	}
	if override.WindowDidBecomeMain != nil {
		methods = append(methods, objc.MethodDef{Cmd: NSWindowDelegateSel.WindowDidBecomeMain, Fn: func(self objc.ID, _ objc.SEL, arg objc.ID) {
			override.WindowDidBecomeMain(Cast[NSWindowDelegate](self), Cast[NSNotification](arg))
		}})
	}
	if override.WindowDidResignMain != nil {
		methods = append(methods, objc.MethodDef{Cmd: NSWindowDelegateSel.WindowDidResignMain, Fn: func(self objc.ID, _ objc.SEL, arg objc.ID) {
			override.WindowDidResignMain(Cast[NSWindowDelegate](self), Cast[NSNotification](arg))
		}})
	}

	if override.WindowDidChangeOcclusionState != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: NSWindowDelegateSel.WindowDidChangeOcclusionState,
			Fn: func(self objc.ID, cmd objc.SEL, notification objc.ID) {
				override.WindowDidChangeOcclusionState(Cast[NSWindowDelegate](self), Cast[NSNotification](notification))
			},
		})
	}
	if override.WindowShouldZoom != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: NSWindowDelegateSel.WindowShouldZoom,
			Fn: func(self objc.ID, cmd objc.SEL, sender objc.ID, frame NSRect) bool {
				return override.WindowShouldZoom(Cast[NSWindowDelegate](self), Cast[NSWindow](sender), frame)
			},
		})
	}
	if override.WindowDidMiniaturize != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: NSWindowDelegateSel.WindowDidMiniaturize,
			Fn: func(self objc.ID, cmd objc.SEL, notification objc.ID) {
				override.WindowDidMiniaturize(Cast[NSWindowDelegate](self), Cast[NSNotification](notification))
			},
		})
	}
	if override.WindowDidDeminiaturize != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: NSWindowDelegateSel.WindowDidDeminiaturize,
			Fn: func(self objc.ID, cmd objc.SEL, notification objc.ID) {
				override.WindowDidDeminiaturize(Cast[NSWindowDelegate](self), Cast[NSNotification](notification))
			},
		})
	}
	if override.WindowDidEnterFullScreen != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: NSWindowDelegateSel.WindowDidEnterFullScreen,
			Fn: func(self objc.ID, cmd objc.SEL, notification objc.ID) {
				override.WindowDidEnterFullScreen(Cast[NSWindowDelegate](self), Cast[NSNotification](notification))
			},
		})
	}
	if override.WindowDidExitFullScreen != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: NSWindowDelegateSel.WindowDidExitFullScreen,
			Fn: func(self objc.ID, cmd objc.SEL, notification objc.ID) {
				override.WindowDidExitFullScreen(Cast[NSWindowDelegate](self), Cast[NSNotification](notification))
			},
		})
	}
	if override.WindowWillEnterFullScreen != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: NSWindowDelegateSel.WindowWillEnterFullScreen,
			Fn: func(self objc.ID, cmd objc.SEL, notification objc.ID) {
				override.WindowWillEnterFullScreen(Cast[NSWindowDelegate](self), Cast[NSNotification](notification))
			},
		})
	}
	if override.WindowWillExitFullScreen != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: NSWindowDelegateSel.WindowWillExitFullScreen,
			Fn: func(self objc.ID, cmd objc.SEL, notification objc.ID) {
				override.WindowWillExitFullScreen(Cast[NSWindowDelegate](self), Cast[NSNotification](notification))
			},
		})
	}
	if override.WindowDidFailToEnterFullScreen != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: NSWindowDelegateSel.WindowDidFailToEnterFullScreen,
			Fn: func(self objc.ID, cmd objc.SEL, window objc.ID) {
				override.WindowDidFailToEnterFullScreen(Cast[NSWindowDelegate](self), Cast[NSWindow](window))
			},
		})
	}
	if override.WindowDidFailToExitFullScreen != nil {
		methods = append(methods, objc.MethodDef{
			Cmd: NSWindowDelegateSel.WindowDidFailToExitFullScreen,
			Fn: func(self objc.ID, cmd objc.SEL, window objc.ID) {
				override.WindowDidFailToExitFullScreen(Cast[NSWindowDelegate](self), Cast[NSWindow](window))
			},
		})
	}
	class.Class, err = objc.RegisterClass(className, NSObjectClassId.Class, nil, nil, methods)
	return
}

func (c NSWindowDelegateClass) Alloc() (res NSWindowDelegate) {
	res.NSObject = c.NSObjectClass.Alloc()
	return
}

type NSWindowButton NSUInteger

const (
	NSWindowCloseButton NSWindowButton = iota
	NSWindowMiniaturizeButton
	NSWindowZoomButton
)

type NSWindowStyleMask NSUInteger

type NSWindowTitleVisibility NSInteger

const (
	NSWindowTitleVisible NSWindowTitleVisibility = iota
	NSWindowTitleHidden
)

const (
	NSWindowStyleMaskBorderless             NSWindowStyleMask = 0
	NSWindowStyleMaskTitled                 NSWindowStyleMask = 1 << 0
	NSWindowStyleMaskClosable               NSWindowStyleMask = 1 << 1
	NSWindowStyleMaskMiniaturizable         NSWindowStyleMask = 1 << 2
	NSWindowStyleMaskResizable              NSWindowStyleMask = 1 << 3
	NSWindowStyleMaskTexturedBackground     NSWindowStyleMask = 1 << 8
	NSWindowStyleMaskUnifiedTitleAndToolbar NSWindowStyleMask = 1 << 12
	NSWindowStyleMaskFullScreen             NSWindowStyleMask = 1 << 14
	NSWindowStyleMaskFullSizeContentView    NSWindowStyleMask = 1 << 15
	NSWindowStyleMaskUtilityWindow          NSWindowStyleMask = 1 << 4
	NSWindowStyleMaskDocModalWindow         NSWindowStyleMask = 1 << 6
	NSWindowStyleMaskNonactivatingPanel     NSWindowStyleMask = 1 << 7
	NSWindowStyleMaskHUDWindow              NSWindowStyleMask = 1 << 13
)

type NSBackingStoreType NSUInteger

const (
	NSBackingStoreRetained    NSBackingStoreType = 0
	NSBackingStoreNonretained NSBackingStoreType = 1
	NSBackingStoreBuffered    NSBackingStoreType = 2
)

type NSWindowCollectionBehavior NSUInteger

const (
	NSWindowCollectionBehaviorDefault                   NSWindowCollectionBehavior = 0
	NSWindowCollectionBehaviorCanJoinAllSpaces          NSWindowCollectionBehavior = 1 << 0
	NSWindowCollectionBehaviorMoveToActiveSpace         NSWindowCollectionBehavior = 1 << 1
	NSWindowCollectionBehaviorManaged                   NSWindowCollectionBehavior = 1 << 2
	NSWindowCollectionBehaviorTransient                 NSWindowCollectionBehavior = 1 << 3
	NSWindowCollectionBehaviorStationary                NSWindowCollectionBehavior = 1 << 4
	NSWindowCollectionBehaviorParticipatesInCycle       NSWindowCollectionBehavior = 1 << 5
	NSWindowCollectionBehaviorIgnoresCycle              NSWindowCollectionBehavior = 1 << 6
	NSWindowCollectionBehaviorFullScreenPrimary         NSWindowCollectionBehavior = 1 << 7
	NSWindowCollectionBehaviorFullScreenAuxiliary       NSWindowCollectionBehavior = 1 << 8
	NSWindowCollectionBehaviorFullScreenNone            NSWindowCollectionBehavior = 1 << 9
	NSWindowCollectionBehaviorFullScreenAllowsTiling    NSWindowCollectionBehavior = 1 << 11
	NSWindowCollectionBehaviorFullScreenDisallowsTiling NSWindowCollectionBehavior = 1 << 12
	//NSWindowCollectionBehaviorPrimary  __attribute__((availability(macos,introduced=13.0))) = 1 << 16,
	//NSWindowCollectionBehaviorAuxiliary  __attribute__((availability(macos,introduced=13.0))) = 1 << 17,
	//NSWindowCollectionBehaviorCanJoinAllApplications  __attribute__((availability(macos,introduced=13.0))) = 1 << 18,
)

type NSWindowOrderingMode NSInteger

const (
	NSWindowAbove NSWindowOrderingMode = 1
	NSWindowBelow NSWindowOrderingMode = -1
	NSWindowOut   NSWindowOrderingMode = 0
)

// NSCursor

func initNSCursor() {
	NSCursorClassId.Class = objc.GetClass("NSCursor")
	NSCursorSel.ArrowCursor = objc.RegisterName("arrowCursor")
	NSCursorSel.IBeamCursor = objc.RegisterName("IBeamCursor")
	NSCursorSel.PointingHandCursor = objc.RegisterName("pointingHandCursor")
	NSCursorSel.CrosshairCursor = objc.RegisterName("crosshairCursor")
	NSCursorSel.OperationNotAllowedCursor = objc.RegisterName("operationNotAllowedCursor")
	NSCursorSel.ResizeLeftRightCursor = objc.RegisterName("resizeLeftRightCursor")
	NSCursorSel.ResizeUpDownCursor = objc.RegisterName("resizeUpDownCursor")
	NSCursorSel.FrameResizeCursorFromPositionInDirections = objc.RegisterName("frameResizeCursorFromPosition:inDirections:")
	NSCursorSel.Set = objc.RegisterName("set")
	NSCursorSel.Hide = objc.RegisterName("hide")
	NSCursorSel.Unhide = objc.RegisterName("unhide")
}

var (
	NSCursorClassId NSCursorClass
	NSCursorSel     struct {
		ArrowCursor                               objc.SEL
		IBeamCursor                               objc.SEL
		PointingHandCursor                        objc.SEL
		CrosshairCursor                           objc.SEL
		OperationNotAllowedCursor                 objc.SEL
		ResizeLeftRightCursor                     objc.SEL
		ResizeUpDownCursor                        objc.SEL
		FrameResizeCursorFromPositionInDirections objc.SEL
		Set                                       objc.SEL
		Hide                                      objc.SEL
		Unhide                                    objc.SEL
	}
)

type (
	NSCursor                      struct{ NSObject }
	NSCursorClass                 struct{ NSObjectClass }
	NSCursorFrameResizePosition   uint
	NSCursorFrameResizeDirections uint
)

const (
	NSCursorFrameResizePositionTop       NSCursorFrameResizePosition   = 1 << 0
	NSCursorFrameResizePositionLeft      NSCursorFrameResizePosition   = 1 << 1
	NSCursorFrameResizePositionBottom    NSCursorFrameResizePosition   = 1 << 2
	NSCursorFrameResizePositionRight     NSCursorFrameResizePosition   = 1 << 3
	NSCursorFrameResizePositionTopLeft                                 = NSCursorFrameResizePositionTop | NSCursorFrameResizePositionLeft
	NSCursorFrameResizePositionTopRight                                = NSCursorFrameResizePositionTop | NSCursorFrameResizePositionRight
	NSCursorFrameResizeDirectionsInward  NSCursorFrameResizeDirections = 1 << 0
	NSCursorFrameResizeDirectionsOutward NSCursorFrameResizeDirections = 1 << 1
	NSCursorFrameResizeDirectionsAll                                   = NSCursorFrameResizeDirectionsInward | NSCursorFrameResizeDirectionsOutward
)

func (c NSCursorClass) ResizeLeftRightCursor() (cursor NSCursor) {
	cursor.ID = c.Send(NSCursorSel.ResizeLeftRightCursor)
	return
}

func (c NSCursorClass) ResizeUpDownCursor() (cursor NSCursor) {
	cursor.ID = c.Send(NSCursorSel.ResizeUpDownCursor)
	return
}

// FrameResizeCursorFromPositionInDirections requires the corresponding AppKit
// selector to be available. Capability checks belong to the calling backend.
func (c NSCursorClass) FrameResizeCursorFromPositionInDirections(position NSCursorFrameResizePosition, directions NSCursorFrameResizeDirections) (cursor NSCursor) {
	cursor.ID = c.Send(NSCursorSel.FrameResizeCursorFromPositionInDirections, uint(position), uint(directions))
	return
}

func (c NSCursorClass) ArrowCursor() (cursor NSCursor) {
	cursor.ID = c.Send(NSCursorSel.ArrowCursor)
	return
}

func (c NSCursorClass) IBeamCursor() (cursor NSCursor) {
	cursor.ID = c.Send(NSCursorSel.IBeamCursor)
	return
}

func (c NSCursorClass) PointingHandCursor() (cursor NSCursor) {
	cursor.ID = c.Send(NSCursorSel.PointingHandCursor)
	return
}

func (c NSCursorClass) CrosshairCursor() (cursor NSCursor) {
	cursor.ID = c.Send(NSCursorSel.CrosshairCursor)
	return
}

func (c NSCursorClass) OperationNotAllowedCursor() (cursor NSCursor) {
	cursor.ID = c.Send(NSCursorSel.OperationNotAllowedCursor)
	return
}

// Hide hides the cursor. Calls are counted: each Hide must be balanced by an
// Unhide for the cursor to reappear.
func (c NSCursorClass) Hide() {
	c.Send(NSCursorSel.Hide)
}

// Unhide balances a prior Hide, decrementing the hidden count.
func (c NSCursorClass) Unhide() {
	c.Send(NSCursorSel.Unhide)
}

// Set makes this cursor the current cursor.
func (c NSCursor) Set() {
	c.Send(NSCursorSel.Set)
}

// NSSavePanel

func initNSSavePanel() {
	NSSavePanelClassId.Class = objc.GetClass("NSSavePanel")
	NSSavePanelSel.Init = objc.RegisterName("init")
	NSSavePanelSel.RunModal = objc.RegisterName("runModal")
	NSSavePanelSel.Begin = objc.RegisterName("beginWithCompletionHandler:")
	NSSavePanelSel.BeginSheetModal = objc.RegisterName("beginSheetModalForWindow:completionHandler:")
	NSSavePanelSel.Cancel = objc.RegisterName("cancel:")
	NSSavePanelSel.SetTitle = objc.RegisterName("setTitle:")
	NSSavePanelSel.SetAllowedFileTypes = objc.RegisterName("setAllowedFileTypes:")
	NSSavePanelSel.SetDirectoryURL = objc.RegisterName("setDirectoryURL:")
	NSSavePanelSel.SetNameFieldStringValue = objc.RegisterName("setNameFieldStringValue:")
	NSSavePanelSel.URL = objc.RegisterName("URL")
}

var (
	NSSavePanelClassId NSSavePanelClass
	NSSavePanelSel     struct {
		Init                    objc.SEL
		RunModal                objc.SEL
		Begin                   objc.SEL
		BeginSheetModal         objc.SEL
		Cancel                  objc.SEL
		SetTitle                objc.SEL
		SetAllowedFileTypes     objc.SEL
		SetDirectoryURL         objc.SEL
		SetNameFieldStringValue objc.SEL
		URL                     objc.SEL
	}
)

type (
	NSSavePanel      struct{ NSWindow }
	NSSavePanelClass struct{ NSWindowClass }
)

func (c NSSavePanelClass) Alloc() (res NSSavePanel) {
	res.NSWindow = c.NSWindowClass.Alloc()
	return
}

func (p NSSavePanel) Init() (res NSSavePanel) {
	res.ID = p.Send(NSSavePanelSel.Init)
	return
}

func (p NSSavePanel) RunModal() NSInteger {
	return objc.Send[NSInteger](p.ID, NSSavePanelSel.RunModal)
}

// Begin presents an unowned modeless panel. AppKit copies handler until completion.
func (p NSSavePanel) Begin(handler objc.Block) { p.Send(NSSavePanelSel.Begin, handler) }

// BeginSheetModal presents a sheet modal to owner, returning immediately.
func (p NSSavePanel) BeginSheetModal(owner NSWindow, handler objc.Block) {
	p.Send(NSSavePanelSel.BeginSheetModal, owner, handler)
}

func (p NSSavePanel) Cancel(sender objc.ID) { p.Send(NSSavePanelSel.Cancel, sender) }

func (p NSSavePanel) SetTitle(title string) {
	p.Send(NSSavePanelSel.SetTitle, ToNSString(title))
}

func (p NSSavePanel) SetAllowedFileTypes(types []string) {
	var nsArray objc.ID
	if len(types) > 0 {
		var arr []objc.ID
		for _, t := range types {
			arr = append(arr, ToNSString(t).ID)
		}
		nsArray = NSArrayClassId.ArrayWithObjects(arr).ID
	}
	p.Send(NSSavePanelSel.SetAllowedFileTypes, nsArray)
}

func (p NSSavePanel) SetDirectoryURL(url string) {
	nsURL := NSURLClassId.FileURLWithPath(ToNSString(url))
	p.Send(NSSavePanelSel.SetDirectoryURL, nsURL)
}

func (p NSSavePanel) SetNameFieldStringValue(name string) {
	p.Send(NSSavePanelSel.SetNameFieldStringValue, ToNSString(name))
}

func (p NSSavePanel) URL() (res NSURL) {
	res.ID = p.Send(NSSavePanelSel.URL)
	return
}

// NSOpenPanel

func initNSOpenPanel() {
	NSOpenPanelClassId.Class = objc.GetClass("NSOpenPanel")
	NSOpenPanelSel.Init = objc.RegisterName("init")
	NSOpenPanelSel.SetAllowsMultipleSelection = objc.RegisterName("setAllowsMultipleSelection:")
	NSOpenPanelSel.SetCanChooseDirectories = objc.RegisterName("setCanChooseDirectories:")
	NSOpenPanelSel.SetCanChooseFiles = objc.RegisterName("setCanChooseFiles:")
	NSOpenPanelSel.SetAllowsOtherFileTypes = objc.RegisterName("setAllowsOtherFileTypes:")
	NSOpenPanelSel.URLs = objc.RegisterName("URLs")
}

var (
	NSOpenPanelClassId NSOpenPanelClass
	NSOpenPanelSel     struct {
		Init                       objc.SEL
		SetAllowsMultipleSelection objc.SEL
		SetCanChooseDirectories    objc.SEL
		SetCanChooseFiles          objc.SEL
		SetAllowsOtherFileTypes    objc.SEL
		URLs                       objc.SEL
	}
)

type (
	NSOpenPanel      struct{ NSSavePanel }
	NSOpenPanelClass struct{ NSSavePanelClass }
)

func (c NSOpenPanelClass) Alloc() (res NSOpenPanel) {
	res.NSSavePanel = c.NSSavePanelClass.Alloc()
	return
}

func (p NSOpenPanel) Init() (res NSOpenPanel) {
	res.ID = p.Send(NSOpenPanelSel.Init)
	return
}

func (p NSOpenPanel) SetAllowsMultipleSelection(allow bool) {
	p.Send(NSOpenPanelSel.SetAllowsMultipleSelection, allow)
}

func (p NSOpenPanel) SetCanChooseDirectories(allow bool) {
	p.Send(NSOpenPanelSel.SetCanChooseDirectories, allow)
}

func (p NSOpenPanel) SetCanChooseFiles(allow bool) {
	p.Send(NSOpenPanelSel.SetCanChooseFiles, allow)
}

func (p NSOpenPanel) SetAllowsOtherFileTypes(allow bool) {
	p.Send(NSOpenPanelSel.SetAllowsOtherFileTypes, allow)
}

func (p NSOpenPanel) URLs() (res NSArray) {
	res.ID = p.Send(NSOpenPanelSel.URLs)
	return
}

// NSURL

func initNSURL() {
	NSURLClassId.Class = objc.GetClass("NSURL")
	NSURLSel.URLWithString = objc.RegisterName("URLWithString:")
	NSURLSel.FileURLWithPath = objc.RegisterName("fileURLWithPath:")
	NSURLSel.Path = objc.RegisterName("path")
	NSURLSel.AbsoluteString = objc.RegisterName("absoluteString")
	NSURLSel.BookmarkData = objc.RegisterName("bookmarkDataWithOptions:includingResourceValuesForKeys:relativeToURL:error:")
	NSURLSel.ResolveBookmark = objc.RegisterName("URLByResolvingBookmarkData:options:relativeToURL:bookmarkDataIsStale:error:")
	NSURLSel.StartAccess = objc.RegisterName("startAccessingSecurityScopedResource")
	NSURLSel.StopAccess = objc.RegisterName("stopAccessingSecurityScopedResource")
}

var (
	NSURLClassId NSURLClass
	NSURLSel     struct {
		URLWithString                                          objc.SEL
		FileURLWithPath                                        objc.SEL
		Path                                                   objc.SEL
		AbsoluteString                                         objc.SEL
		BookmarkData, ResolveBookmark, StartAccess, StopAccess objc.SEL
	}
)

type (
	NSURL      struct{ NSObject }
	NSURLClass struct{ NSObjectClass }
)

type NSURLBookmarkCreationOptions = NSUInteger
type NSURLBookmarkResolutionOptions = NSUInteger

const (
	NSURLBookmarkCreationWithSecurityScope                NSURLBookmarkCreationOptions   = 1 << 11
	NSURLBookmarkCreationSecurityScopeAllowOnlyReadAccess NSURLBookmarkCreationOptions   = 1 << 12
	NSURLBookmarkResolutionWithoutUI                      NSURLBookmarkResolutionOptions = 1 << 8
	NSURLBookmarkResolutionWithSecurityScope              NSURLBookmarkResolutionOptions = 1 << 10
)

func (u NSURL) BookmarkData(options NSURLBookmarkCreationOptions, err *NSError) NativeData {
	return Cast[NativeData](u.Send(NSURLSel.BookmarkData, options, ID(0), ID(0), err))
}

func (c NSURLClass) ResolveBookmarkData(data NativeData, options NSURLBookmarkResolutionOptions, stale *bool, err *NSError) NSURL {
	return Cast[NSURL](c.Send(NSURLSel.ResolveBookmark, data.ID, options, ID(0), stale, err))
}

func (u NSURL) StartAccessingSecurityScopedResource() bool {
	return objc.Send[bool](u.ID, NSURLSel.StartAccess)
}

func (u NSURL) StopAccessingSecurityScopedResource() { u.Send(NSURLSel.StopAccess) }

func (c NSURLClass) FileURLWithPath(path NSString) (res NSURL) {
	res.ID = c.Send(NSURLSel.FileURLWithPath, path.ID)
	return
}

func (c NSURLClass) URLWithString(value NSString) (res NSURL) {
	res.ID = c.Send(NSURLSel.URLWithString, value.ID)
	return
}

func (u NSURL) Path() string {
	return objc.Send[NSString](u.ID, NSURLSel.Path).UTF8String()
}

func (u NSURL) AbsoluteString() string {
	return Cast[NSString](u.Send(NSURLSel.AbsoluteString)).UTF8String()
}

// NSWorkspace

func initNSWorkspace() {
	NSWorkspaceClassId.Class = objc.GetClass("NSWorkspace")
	NSWorkspaceSel.SharedWorkspace = objc.RegisterName("sharedWorkspace")
	NSWorkspaceSel.OpenURL = objc.RegisterName("openURL:")
}

var (
	NSWorkspaceClassId NSWorkspaceClass
	NSWorkspaceSel     struct {
		SharedWorkspace objc.SEL
		OpenURL         objc.SEL
	}
)

type (
	NSWorkspace      struct{ NSObject }
	NSWorkspaceClass struct{ NSObjectClass }
)

func (c NSWorkspaceClass) SharedWorkspace() (res NSWorkspace) {
	res.ID = c.Send(NSWorkspaceSel.SharedWorkspace)
	return
}

func (w NSWorkspace) OpenURL(url NSURL) bool {
	return objc.Send[bool](w.ID, NSWorkspaceSel.OpenURL, url.ID)
}

// NSModalResponse

type NSModalResponse = NSInteger

const (
	NSModalResponseCancel NSModalResponse = 0
	NSModalResponseOK     NSModalResponse = 1
)

// NSScreen

type NSScreen struct{ NSObject }
type NSScreenClass struct{ NSObjectClass }

var NSScreenClassId NSScreenClass
var NSScreenSel struct{ Screens, Frame, VisibleFrame, MaximumFramesPerSecond objc.SEL }

func initNSScreen() {
	NSScreenClassId.Class = objc.GetClass("NSScreen")
	NSScreenSel.Screens = objc.RegisterName("screens")
	NSScreenSel.Frame = objc.RegisterName("frame")
	NSScreenSel.VisibleFrame = objc.RegisterName("visibleFrame")
	NSScreenSel.MaximumFramesPerSecond = objc.RegisterName("maximumFramesPerSecond")
}

func (c NSScreenClass) Screens() (screens NSArray) {
	screens.ID = objc.Send[objc.ID](objc.ID(c.Class), NSScreenSel.Screens)
	return
}

func (s NSScreen) Frame() NSRect        { return objc.Send[NSRect](s.ID, NSScreenSel.Frame) }
func (s NSScreen) VisibleFrame() NSRect { return objc.Send[NSRect](s.ID, NSScreenSel.VisibleFrame) }
func (s NSScreen) MaximumFramesPerSecond() int {
	return objc.Send[int](s.ID, NSScreenSel.MaximumFramesPerSecond)
}

func (e NSEvent) Magnification() CGFloat { return objc.Send[CGFloat](e.ID, NSEventSel.Magnification) }
func (e NSEvent) Rotation() CGFloat      { return objc.Send[CGFloat](e.ID, NSEventSel.Rotation) }
func (e NSEvent) TouchesMatchingPhase(phase NSUInteger, view NSView) NSSet {
	return Cast[NSSet](e.Send(NSEventSel.TouchesMatchingPhase, phase, view.ID))
}

// NSTouch retains its native identity and coordinate semantics. Indirect touch
// coordinates belong to the device and must not be interpreted as view points.
var NSTouchClassId NSObjectClass
var NSTouchSel struct{ Identity, Type, LocationInView objc.SEL }

type NSTouch struct{ NSObject }

func initNSTouch() {
	NSTouchClassId.Class = objc.GetClass("NSTouch")
	NSTouchSel.Identity = objc.RegisterName("identity")
	NSTouchSel.Type = objc.RegisterName("type")
	NSTouchSel.LocationInView = objc.RegisterName("locationInView:")
}
func (t NSTouch) Identity() NSObject { return Cast[NSObject](t.Send(NSTouchSel.Identity)) }
func (t NSTouch) Type() NSInteger    { return objc.Send[NSInteger](t.ID, NSTouchSel.Type) }
func (t NSTouch) LocationInView(view NSView) NSPoint {
	return objc.Send[NSPoint](t.ID, NSTouchSel.LocationInView, view.ID)
}

var NSGestureRecognizerClassId NSGestureRecognizerClass
var NSGestureRecognizerSel struct{ InitWithTarget, SetState, SetAllowedTouchTypes, TouchesBegan, TouchesMoved, TouchesEnded, TouchesCancelled, AddGestureRecognizer objc.SEL }

type NSGestureRecognizer struct{ NSObject }
type NSGestureRecognizerClass struct{ NSObjectClass }

func initNSGestureRecognizer() {
	NSGestureRecognizerClassId.Class = objc.GetClass("NSGestureRecognizer")
	NSGestureRecognizerSel.InitWithTarget = objc.RegisterName("initWithTarget:action:")
	NSGestureRecognizerSel.SetState = objc.RegisterName("setState:")
	NSGestureRecognizerSel.SetAllowedTouchTypes = objc.RegisterName("setAllowedTouchTypes:")
	NSGestureRecognizerSel.TouchesBegan = objc.RegisterName("touchesBeganWithEvent:")
	NSGestureRecognizerSel.TouchesMoved = objc.RegisterName("touchesMovedWithEvent:")
	NSGestureRecognizerSel.TouchesEnded = objc.RegisterName("touchesEndedWithEvent:")
	NSGestureRecognizerSel.TouchesCancelled = objc.RegisterName("touchesCancelledWithEvent:")
	NSGestureRecognizerSel.AddGestureRecognizer = objc.RegisterName("addGestureRecognizer:")
}
func (c NSGestureRecognizerClass) Alloc() NSGestureRecognizer {
	return Cast[NSGestureRecognizer](c.Send(NSObjectSel.Alloc))
}
func (g NSGestureRecognizer) InitWithTarget(target NSObject, action objc.SEL) NSGestureRecognizer {
	return Cast[NSGestureRecognizer](g.Send(NSGestureRecognizerSel.InitWithTarget, target.ID, action))
}
func (g NSGestureRecognizer) SetState(state NSInteger) {
	g.Send(NSGestureRecognizerSel.SetState, state)
}
func (g NSGestureRecognizer) SetAllowedTouchTypes(mask NSUInteger) {
	g.Send(NSGestureRecognizerSel.SetAllowedTouchTypes, mask)
}
func (v NSView) AddGestureRecognizer(g NSGestureRecognizer) {
	v.Send(NSGestureRecognizerSel.AddGestureRecognizer, g.ID)
}

type NSGestureRecognizerOverride struct {
	TouchesBegan, TouchesMoved, TouchesEnded, TouchesCancelled func(NSGestureRecognizer, NSEvent)
	LocationInView                                             func(NSGestureRecognizer, NSView) NSPoint
}

func ImplementNSGestureRecognizer(name string, override NSGestureRecognizerOverride) (result NSGestureRecognizerClass, err error) {
	var methods []objc.MethodDef
	for _, m := range []struct {
		sel objc.SEL
		fn  func(NSGestureRecognizer, NSEvent)
	}{
		{NSGestureRecognizerSel.TouchesBegan, override.TouchesBegan}, {NSGestureRecognizerSel.TouchesMoved, override.TouchesMoved},
		{NSGestureRecognizerSel.TouchesEnded, override.TouchesEnded}, {NSGestureRecognizerSel.TouchesCancelled, override.TouchesCancelled},
	} {
		if m.fn == nil {
			continue
		}
		fn := m.fn
		methods = append(methods, objc.MethodDef{Cmd: m.sel, Fn: func(self objc.ID, _ objc.SEL, event objc.ID) {
			fn(Cast[NSGestureRecognizer](self), Cast[NSEvent](event))
		}})
	}
	result.Class, err = objc.RegisterClass(name, NSGestureRecognizerClassId.Class, nil, nil, methods)
	if err == nil && override.LocationInView != nil {
		callback := func(self objc.ID, _ objc.SEL, view objc.ID) NSPoint {
			return override.LocationInView(Cast[NSGestureRecognizer](self), Cast[NSView](view))
		}
		// NSPoint is a structure return on the supported Darwin ABIs.
		result.Class.AddMethod(NSTouchSel.LocationInView, objc.IMP(cgo.NewCallback(callback)), "{CGPoint=dd}@:@")
	}
	return
}

func (v NSView) ConvertPointToView(point NSPoint, to NSView) NSPoint {
	return objc.Send[NSPoint](v.ID, NSViewSel.ConvertPointToView, point, to.ID)
}

func (g NSGestureRecognizer) LocationInView(view NSView) NSPoint {
	return objc.Send[NSPoint](g.ID, NSTouchSel.LocationInView, view.ID)
}
