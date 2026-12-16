package quartzcore

import (
	"github.com/ebitengine/purego/objc"
	"github.com/goexlib/cgo"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/foundation"
)

var CADisplayLinkClassId CADisplayLinkClass
var CADisplayLinkSel struct{ DisplayLinkWithTarget, AddToRunLoop, SetPaused, Invalidate, SetPreferredFrameRateRange, Timestamp objc.SEL }
var message, currentMediaTime uintptr

type CADisplayLinkClass struct{ NSObjectClass }
type CADisplayLink struct{ NSObject }

// CAFrameRateRange is the native range of acceptable rates, not an FPS limit.
type CAFrameRateRange struct{ Minimum, Maximum, Preferred float32 }

func initCADisplayLink() error {
	CADisplayLinkClassId.Class = objc.GetClass("CADisplayLink")
	CADisplayLinkSel.DisplayLinkWithTarget = objc.RegisterName("displayLinkWithTarget:selector:")
	CADisplayLinkSel.AddToRunLoop = objc.RegisterName("addToRunLoop:forMode:")
	CADisplayLinkSel.SetPaused = objc.RegisterName("setPaused:")
	CADisplayLinkSel.Invalidate = objc.RegisterName("invalidate")
	CADisplayLinkSel.SetPreferredFrameRateRange = objc.RegisterName("setPreferredFrameRateRange:")
	CADisplayLinkSel.Timestamp = objc.RegisterName("timestamp")
	var err error
	currentMediaTime, err = cgo.Dlsym(cgo.RTLD_DEFAULT, "CACurrentMediaTime")
	if err != nil {
		return err
	}
	message, err = cgo.Dlsym(cgo.RTLD_DEFAULT, "objc_msgSend")
	return err
}

// DisplayLinkWithTarget returns an autoreleased display link.
func (c CADisplayLinkClass) DisplayLinkWithTarget(target NSObject, selector objc.SEL) CADisplayLink {
	return Cast[CADisplayLink](c.Send(CADisplayLinkSel.DisplayLinkWithTarget, target.ID, selector))
}
func (l CADisplayLink) AddToRunLoop(loop NSRunLoop, mode NSRunLoopMode) {
	l.Send(CADisplayLinkSel.AddToRunLoop, loop.ID, mode.ID)
}
func (l CADisplayLink) SetPaused(value bool) { l.Send(CADisplayLinkSel.SetPaused, value) }
func (l CADisplayLink) Timestamp() float64 {
	return objc.Send[float64](l.ID, CADisplayLinkSel.Timestamp)
}
func CACurrentMediaTime() float64   { return cgo.CallRet[float64](currentMediaTime) }
func (l CADisplayLink) Invalidate() { l.Send(CADisplayLinkSel.Invalidate) }
func (l CADisplayLink) SetPreferredFrameRateRange(value CAFrameRateRange) {
	cgo.Call(message, l.ID, CADisplayLinkSel.SetPreferredFrameRateRange, value)
}
