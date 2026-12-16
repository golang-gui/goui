package frame

import (
	"time"

	"github.com/ebitengine/purego/objc"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/foundation"
	"github.com/golang-gui/goui/platform/darwin/frameworks/quartzcore"
	nativeframe "github.com/golang-gui/goui/platform/internal/frame"
)

// DisplayLink owns a native target and one reusable, normally paused link.
// All operations and the supplied callback belong to the native main thread.
type DisplayLink struct {
	link   quartzcore.CADisplayLink
	target NSObject
	paint  func(time.Time)
}

var displayTargets = map[objc.ID]*DisplayLink{}
var displayTargetClass objc.Class
var displayTick objc.SEL

// Init retains the autoreleased factory result. A false result leaves the
// caller responsible for compatibility scheduling. It does not request a frame.
func (d *DisplayLink) Init(factory func(NSObject, objc.SEL) quartzcore.CADisplayLink) bool {
	ready := false
	AutoReleasePool(func() { ready = d.init(factory) })
	return ready
}

func (d *DisplayLink) init(factory func(NSObject, objc.SEL) quartzcore.CADisplayLink) bool {
	if d.link.Valid() {
		return true
	}
	if displayTargetClass == 0 {
		displayTick = objc.RegisterName("gouiDisplayTick:")
		var err error
		displayTargetClass, err = objc.RegisterClass("GouiDisplayTarget", NSObjectClassId.Class, nil, nil, []objc.MethodDef{{Cmd: displayTick, Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
			AutoReleasePool(func() {
				if d := displayTargets[self]; d != nil {
					stamp := d.link.Timestamp()
					now := quartzcore.CACurrentMediaTime()
					at := nativeframe.Sample(time.Now(), int64(stamp*1e9), int64(now*1e9))
					fn := d.paint
					d.Cancel()
					if fn != nil {
						fn(at)
					}
				}
			})
		}}})
		if err != nil {
			return false
		}
	}
	d.target = NSObjectClass{Class: displayTargetClass}.Alloc()
	d.target = Cast[NSObject](d.target.Send(NSObjectSel.Init))
	d.link = factory(d.target, displayTick)
	if !d.link.Valid() {
		d.target.Release()
		d.target = NSObject{}
		return false
	}
	d.link.Retain()
	displayTargets[d.target.ID] = d
	d.link.SetPaused(true)
	d.link.AddToRunLoop(NSRunLoopClassId.MainRunLoop(), NSRunLoopCommonModes)
	return true
}

// Request merges demand and unpauses the existing link for one native callback.
func (d *DisplayLink) Request(paint func(time.Time)) { d.paint = paint; d.link.SetPaused(false) }

// Cancel drops pending demand without destroying the reusable native objects.
func (d *DisplayLink) Cancel() {
	if d.link.Valid() {
		d.link.SetPaused(true)
	}
	d.paint = nil
}
func (d *DisplayLink) Destroy() {
	d.Cancel()
	if d.link.Valid() {
		d.link.Invalidate()
		d.link.Release()
		d.link = quartzcore.CADisplayLink{}
	}
	if d.target.Valid() {
		delete(displayTargets, d.target.ID)
		d.target.Release()
		d.target = NSObject{}
	}
}

func (d *DisplayLink) Ready() bool { return d.link.Valid() }

// SetRange is a native preference while demand exists. The OS still selects
// cadence, including display migration, power, thermal and accessibility policy.
func (d *DisplayLink) SetRange(value quartzcore.CAFrameRateRange) {
	if d.link.Valid() && d.link.RespondsToSelector("setPreferredFrameRateRange:") {
		d.link.SetPreferredFrameRateRange(value)
	}
}
