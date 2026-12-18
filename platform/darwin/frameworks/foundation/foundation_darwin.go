package foundation

import (
	"runtime"
	"unsafe"

	. "github.com/golang-gui/goui/platform/darwin/frameworks/core_graphics"
	"github.com/golang-gui/goui/platform/darwin/frameworks/utils"

	"github.com/ebitengine/purego/objc"
	"github.com/goexlib/cgo"
)

var framework utils.Framework

func InitFoundation() (err error) {
	framework, err = utils.LoadSystemFramework("Foundation")
	if err != nil {
		return
	}

	initNSObject()
	initNSDate()
	initNSString()
	initNSArray()
	initNSData()
	initNSDictionary()
	initNSSet()
	initNSNotification()
	initNSNotificationCenter()
	initNSBundle()
	initNSLocale()
	initNSError()

	err = initNSRunLoop()
	if err != nil {
		return
	}

	err = initAutoReleasePool()
	if err != nil {
		return
	}

	return
}

// Types

// NSError is a borrowed Foundation error. Copy its strings before the current
// autorelease pool ends, or retain it explicitly.
type NSError struct{ NSObject }

var NSErrorSel struct{ Domain, Code, LocalizedDescription objc.SEL }

func initNSError() {
	NSErrorSel.Domain = objc.RegisterName("domain")
	NSErrorSel.Code = objc.RegisterName("code")
	NSErrorSel.LocalizedDescription = objc.RegisterName("localizedDescription")
}

func (e NSError) Domain() string  { return Cast[NSString](e.Send(NSErrorSel.Domain)).UTF8String() }
func (e NSError) Code() NSInteger { return objc.Send[NSInteger](e.ID, NSErrorSel.Code) }
func (e NSError) LocalizedDescription() string {
	return Cast[NSString](e.Send(NSErrorSel.LocalizedDescription)).UTF8String()
}

// NSData

func initNSData() {
	NSDataClassId.Class = objc.GetClass("NSData")
	NSDataSel.DataWithBytes = objc.RegisterName("dataWithBytes:length:")
	NSDataSel.Length = objc.RegisterName("length")
	NSDataSel.Bytes = objc.RegisterName("bytes")
}

var (
	NSDataClassId NSDataClass
	NSDataSel     struct {
		DataWithBytes objc.SEL
		Length        objc.SEL
		Bytes         objc.SEL
	}
)

type (
	NativeData  struct{ NSObject }
	NSDataClass struct{ NSObjectClass }
)

func NewNativeData(value []byte) NativeData {
	var ptr unsafe.Pointer
	if len(value) != 0 {
		ptr = unsafe.Pointer(&value[0])
	}
	res := Cast[NativeData](NSDataClassId.Send(NSDataSel.DataWithBytes, ptr, uintptr(len(value))))
	runtime.KeepAlive(value)
	return res
}

func (d NativeData) Bytes() []byte {
	if d.ID == 0 {
		return nil
	}
	n := d.Length()
	if n == 0 {
		return []byte{}
	}
	if n > 64<<20 {
		return nil
	}
	p := objc.Send[unsafe.Pointer](d.ID, NSDataSel.Bytes)
	if p == nil {
		return nil
	}
	return append([]byte(nil), unsafe.Slice((*byte)(p), n)...)
}

func (d NativeData) Length() uintptr {
	if d.ID == 0 {
		return 0
	}
	return objc.Send[uintptr](d.ID, NSDataSel.Length)
}

// NSDictionary

type NSDictionaryClass struct{ NSObjectClass }

var NSDictionaryClassId NSDictionaryClass
var NSDictionarySel struct{ DictionaryWithObjects objc.SEL }

func initNSDictionary() {
	NSDictionaryClassId.Class = objc.GetClass("NSDictionary")
	NSDictionarySel.DictionaryWithObjects = objc.RegisterName("dictionaryWithObjects:forKeys:count:")
}

func (c NSDictionaryClass) DictionaryWithObjects(values, keys []objc.ID) NSDictionary {
	if len(values) != len(keys) {
		panic("NSDictionary: key/value count mismatch")
	}
	return Cast[NSDictionary](c.Send(NSDictionarySel.DictionaryWithObjects, cgo.CSlice(values), cgo.CSlice(keys), uintptr(len(keys))))
}

// NSArray

func initNSArray() {
	NSArrayClassId.Class = objc.GetClass("NSArray")
	NSArraySel.ArrayWithObjects = objc.RegisterName("arrayWithObjects:count:")
	NSArraySel.Count = objc.RegisterName("count")
	NSArraySel.ObjectAtIndex = objc.RegisterName("objectAtIndex:")
}

var (
	NSArrayClassId NSArrayClass
	NSArraySel     struct {
		ArrayWithObjects objc.SEL
		Count            objc.SEL
		ObjectAtIndex    objc.SEL
	}
)

type (
	NSArray      struct{ NSObject }
	NSArrayClass struct{ NSObjectClass }
)

// ArrayWithObjects returns an autoreleased array. The objects are retained by
// the array; the input slice is borrowed only for this call.
func (c NSArrayClass) ArrayWithObjects(objects []objc.ID) NSArray {
	return Cast[NSArray](c.Send(NSArraySel.ArrayWithObjects, cgo.CSlice(objects), uintptr(len(objects))))
}

func (a NSArray) Count() uintptr {
	return objc.Send[uintptr](a.ID, NSArraySel.Count)
}

func (a NSArray) ObjectAtIndex(index uintptr) objc.ID {
	return objc.Send[objc.ID](a.ID, NSArraySel.ObjectAtIndex, index)
}

// NSSet

type NSSet struct{ NSObject }

type NSSetClass struct{ NSObjectClass }

var NSSetClassId NSSetClass
var NSSetSel struct{ AllObjects, SetWithObject objc.SEL }

func initNSSet() {
	NSSetClassId.Class = objc.GetClass("NSSet")
	NSSetSel.AllObjects = objc.RegisterName("allObjects")
	NSSetSel.SetWithObject = objc.RegisterName("setWithObject:")
}

func (c NSSetClass) SetWithObject(object ID) NSSet {
	return Cast[NSSet](c.Send(NSSetSel.SetWithObject, object))
}

// AllObjects returns an autoreleased array, borrowed for the current pool.
func (s NSSet) AllObjects() NSArray { return Cast[NSArray](s.Send(NSSetSel.AllObjects)) }

// NSLocale

func initNSLocale() {
	NSLocaleClassId.Class = objc.GetClass("NSLocale")
	NSLocaleSel.PreferredLanguages = objc.RegisterName("preferredLanguages")
}

var (
	NSLocaleClassId NSLocaleClass
	NSLocaleSel     struct{ PreferredLanguages objc.SEL }
)

type NSLocaleClass struct{ NSObjectClass }

// PreferredLanguages returns a borrowed array in preference order. Copy its
// strings before the current autorelease pool ends.
func (c NSLocaleClass) PreferredLanguages() NSArray {
	return Cast[NSArray](c.Send(NSLocaleSel.PreferredLanguages))
}

type (
	ID  = objc.ID
	SEL = objc.SEL

	NSInteger  = int
	NSUInteger = uint
	NSPoint    = CGPoint
	NSSize     = CGSize
	NSRect     = CGRect

	NSRange struct {
		Location NSUInteger
		Length   NSUInteger
	}

	// NSDictionary wraps a Foundation dictionary without transferring ownership.
	NSDictionary struct{ NSObject }
)

// NSNotFound is Foundation's sentinel for "not found" (NSIntegerMax).
const NSNotFound = 0x7FFFFFFFFFFFFFFF

func NSMakeRect(x, y, w, h CGFloat) (r NSRect) {
	return NSRect{
		Origin: NSPoint{x, y},
		Size:   NSSize{w, h},
	}
}

func initNSObject() {
	NSObjectClassId = NSObjectClass{objc.GetClass("NSObject")}
	NSObjectSel.Alloc = objc.RegisterName("alloc")
	NSObjectSel.Init = objc.RegisterName("init")
	NSObjectSel.New = objc.RegisterName("new")
	NSObjectSel.Retain = objc.RegisterName("retain")
	NSObjectSel.Release = objc.RegisterName("release")
	NSObjectSel.Autorelease = objc.RegisterName("autorelease")
	NSObjectSel.RetainCount = objc.RegisterName("retainCount")
	NSObjectSel.RespondsToSelector = objc.RegisterName("respondsToSelector:")
	NSObjectSel.MethodForSelector = objc.RegisterName("methodForSelector:")
}

var (
	NSObjectClassId NSObjectClass
	NSObjectSel     struct {
		Alloc              objc.SEL
		Init               objc.SEL
		New                objc.SEL
		Retain             objc.SEL
		Release            objc.SEL
		Autorelease        objc.SEL
		RetainCount        objc.SEL
		RespondsToSelector objc.SEL
		MethodForSelector  objc.SEL
	}
)

type (
	NSObjectClass struct {
		objc.Class
	}
	NSObject struct {
		objc.ID
	}
	extendNSObject interface {
		isNSObject()
	}
)

func (c NSObjectClass) ID() objc.ID {
	return objc.ID(c.Class)
}

func (c NSObjectClass) Send(sel objc.SEL, args ...any) objc.ID {
	return objc.ID(c.Class).Send(sel, args...)
}

func (c NSObjectClass) Alloc() (o NSObject) {
	return Cast[NSObject](c.Send(NSObjectSel.Alloc))
}

func Cast[T extendNSObject](id objc.ID) (obj T) {
	(*NSObject)(cgo.Pointer(&obj)).ID = id
	return
}

func (o NSObject) isNSObject() {}

func (o NSObject) IsNil() bool {
	return o.ID == 0
}

func (o NSObject) Valid() bool {
	return o.ID != 0
}

func (o NSObject) Retain() {
	o.Send(NSObjectSel.Retain)
}

func (o NSObject) Release() {
	o.Send(NSObjectSel.Release)
}

func (o NSObject) AutoRelease() {
	o.Send(NSObjectSel.Autorelease)
}

func (o NSObject) RetainCount() uint {
	ret := o.Send(NSObjectSel.RetainCount)
	return uint(ret)
}

func (o NSObject) RespondsToSelector(sel string) bool {
	return objc.Send[bool](o.ID, NSObjectSel.RespondsToSelector, objc.RegisterName(sel))
}

// NSDate

func initNSDate() {
	NSDateClassId.Class = objc.GetClass("NSDate")
	NSDateSel.DistantFuture = objc.RegisterName("distantFuture")
	NSDateSel.DistantPast = objc.RegisterName("distantPast")
}

var (
	NSDateClassId NSDateClass
	NSDateSel     struct {
		DistantFuture objc.SEL
		DistantPast   objc.SEL
	}
)

type (
	NSDate      struct{ NSObject }
	NSDateClass struct{ NSObjectClass }
)

func (c NSDateClass) DistantFuture() (date NSDate) {
	date.ID = c.Send(NSDateSel.DistantFuture)
	return
}

func (c NSDateClass) DistantPast() (date NSDate) {
	date.ID = objc.ID(c.Class).Send(NSDateSel.DistantPast)
	return
}

type NSTimeInterval = float64

// NSString

func initNSString() {
	NSStringClassId.Class = objc.GetClass("NSString")
	NSStringSel.InitWithBytes = objc.RegisterName("initWithBytes:length:encoding:")
	NSStringSel.DataUsingEncoding = objc.RegisterName("dataUsingEncoding:")
	NSStringSel.Length = objc.RegisterName("length")
	NSStringSel.Utf8String = objc.RegisterName("UTF8String")
}

var (
	NSStringClassId NSStringClass
	NSStringSel     struct {
		InitWithBytes                         objc.SEL
		Utf8String, DataUsingEncoding, Length objc.SEL
	}
)

type (
	NSString      struct{ NSObject }
	NSStringClass struct{ NSObjectClass }
)

func (c NSStringClass) Alloc() NSString {
	return Cast[NSString](c.NSObjectClass.Alloc().ID)
}

func (s NSString) InitWithBytes(bytes []byte, encoding NSStringEncoding) NSString {
	return Cast[NSString](s.Send(NSStringSel.InitWithBytes, cgo.CSlice(bytes), len(bytes), encoding))
}

func (s NSString) DataUsingEncoding(encoding NSStringEncoding) NativeData {
	return Cast[NativeData](s.Send(NSStringSel.DataUsingEncoding, encoding))
}

func (s NSString) Length() uintptr { return objc.Send[uintptr](s.ID, NSStringSel.Length) }

func (s NSString) UTF8String() string {
	cStr := s.Send(NSStringSel.Utf8String)
	if cStr != 0 {
		return cgo.GoString(cgo.Pointer(cStr))
	}
	return ""
}

func ToNSString(s string) NSString {
	ns := NSStringClassId.Alloc().Send(NSStringSel.InitWithBytes, unsafe.StringData(s), len(s), NSUTF8StringEncoding)
	return Cast[NSString](ns)
}

// StringFromObject reads a Go string from an NSString or NSAttributedString (an
// NSAttributedString responds to -string, an NSString does not).
func StringFromObject(obj ID) string {
	if obj == 0 {
		return ""
	}
	o := NSObject{ID: obj}
	if o.RespondsToSelector("string") {
		return Cast[NSString](o.Send(objc.RegisterName("string"))).UTF8String()
	}
	return Cast[NSString](obj).UTF8String()
}

type NSStringEncoding NSUInteger

const NSUTF8StringEncoding NSStringEncoding = 4

// NSBundle

func initNSBundle() {
	NSBundleClassId.Class = objc.GetClass("NSBundle")
	NSBundleSel.MainBundle = objc.RegisterName("mainBundle")
	NSBundleSel.BundleIdentifier = objc.RegisterName("bundleIdentifier")
	NSBundleSel.ObjectForInfoDictionaryKey = objc.RegisterName("objectForInfoDictionaryKey:")
}

var (
	NSBundleClassId NSBundleClass
	NSBundleSel     struct {
		MainBundle                 objc.SEL
		BundleIdentifier           objc.SEL
		ObjectForInfoDictionaryKey objc.SEL
	}
)

type (
	NSBundle      struct{ NSObject }
	NSBundleClass struct{ NSObjectClass }
)

func (c NSBundleClass) MainBundle() NSBundle {
	return Cast[NSBundle](c.Send(NSBundleSel.MainBundle))
}

func (b NSBundle) BundleIdentifier() NSString {
	return Cast[NSString](b.Send(NSBundleSel.BundleIdentifier))
}

func (b NSBundle) ObjectForInfoDictionaryKey(key NSString) NSObject {
	return Cast[NSObject](b.Send(NSBundleSel.ObjectForInfoDictionaryKey, key.ID))
}

// NSNotificationCenter

var NSNotificationCenterClassId NSNotificationCenterClass
var NSNotificationCenterSel struct{ DefaultCenter, AddObserver, RemoveObserver objc.SEL }

type NSNotificationCenterClass struct{ NSObjectClass }
type NSNotificationCenter struct{ NSObject }

func initNSNotificationCenter() {
	NSNotificationCenterClassId.Class = objc.GetClass("NSNotificationCenter")
	NSNotificationCenterSel.DefaultCenter = objc.RegisterName("defaultCenter")
	NSNotificationCenterSel.AddObserver = objc.RegisterName("addObserver:selector:name:object:")
	NSNotificationCenterSel.RemoveObserver = objc.RegisterName("removeObserver:name:object:")
}

func (c NSNotificationCenterClass) DefaultCenter() NSNotificationCenter {
	return Cast[NSNotificationCenter](c.Send(NSNotificationCenterSel.DefaultCenter))
}

func (c NSNotificationCenter) AddObserver(observer objc.ID, selector objc.SEL, name NSString, object objc.ID) {
	c.Send(NSNotificationCenterSel.AddObserver, observer, selector, name.ID, object)
}

func (c NSNotificationCenter) RemoveObserver(observer objc.ID, name NSString, object objc.ID) {
	c.Send(NSNotificationCenterSel.RemoveObserver, observer, name.ID, object)
}

// NSNotification

func initNSNotification() {
	NSNotificationClassId.Class = objc.GetClass("NSNotification")
	NSNotificationSel.Object = objc.RegisterName("object")
}

var (
	NSNotificationSel struct {
		Object objc.SEL
	}
	NSNotificationClassId NSNotificationClass
)

type (
	NSNotification      struct{ NSObject }
	NSNotificationClass struct{ NSObjectClass }
)

func (n NSNotification) Object() objc.ID {
	return n.Send(NSNotificationSel.Object)
}

// AutoReleasePool

func initAutoReleasePool() (err error) {
	return framework.LoadFunctions([]utils.Function{
		{Name: "objc_autoreleasePoolPush", PFunc: &objc_autoreleasePoolPush},
		{Name: "objc_autoreleasePoolPop", PFunc: &objc_autoreleasePoolPop},
	})
}

var (
	objc_autoreleasePoolPush func() uintptr
	objc_autoreleasePoolPop  func(pool uintptr)
)

// @autoreleasepool
//
// The autorelease pool is thread-local: the token returned by push must be
// handed to pop on the same OS thread. A goroutine that has not locked its OS
// thread can be migrated between threads at any cgo-call boundary (including the
// calls inside block), so pin it for the pool's lifetime. Without this, pop may
// run on a different thread than push, corrupt that thread's pool stack, and
// crash inside objc_autoreleasePoolPop. LockOSThread nests safely, so callers
// already on a locked thread (e.g. the main UI thread) are unaffected.
func AutoReleasePool(block func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := objc_autoreleasePoolPush()
	defer objc_autoreleasePoolPop(pool)
	block()
}

// NSRunLoop

func initNSRunLoop() (err error) {
	NSRunLoopClassId.Class = objc.GetClass("NSRunLoop")
	NSRunLoopSel.MainRunLoop = objc.RegisterName("mainRunLoop")
	return framework.LoadConstants([]utils.Constant{
		utils.Const[NSRunLoopMode]{Name: "NSDefaultRunLoopMode", PVar: &NSDefaultRunLoopMode},
		utils.Const[NSRunLoopMode]{Name: "NSRunLoopCommonModes", PVar: &NSRunLoopCommonModes},
	})
}

type NSRunLoopMode NSString

var NSDefaultRunLoopMode NSRunLoopMode

var NSRunLoopCommonModes NSRunLoopMode
var NSRunLoopClassId NSRunLoopClass
var NSRunLoopSel struct{ MainRunLoop objc.SEL }

type NSRunLoopClass struct{ NSObjectClass }
type NSRunLoop struct{ NSObject }

func (c NSRunLoopClass) MainRunLoop() NSRunLoop {
	return Cast[NSRunLoop](c.Send(NSRunLoopSel.MainRunLoop))
}
