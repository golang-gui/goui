package android

import "github.com/goexlib/cgo"

var (
	libandroid                        = cgo.NewLazyLibrary("libandroid.so")
	aChoreographerGetInstance         = libandroid.NewSymbol("AChoreographer_getInstance")
	aChoreographerPostFrameCallback64 = libandroid.NewSymbol("AChoreographer_postFrameCallback64")
	aNativeWindowGetWidth             = libandroid.NewSymbol("ANativeWindow_getWidth")
	aNativeWindowGetHeight            = libandroid.NewSymbol("ANativeWindow_getHeight")
	aNativeWindowSetBuffersGeometry   = libandroid.NewSymbol("ANativeWindow_setBuffersGeometry")
	aNativeWindowUnlockAndPost        = libandroid.NewSymbol("ANativeWindow_unlockAndPost")
	aNativeWindowAcquire              = libandroid.NewSymbol("ANativeWindow_acquire")
	aNativeWindowRelease              = libandroid.NewSymbol("ANativeWindow_release")
	aLooperForThread                  = libandroid.NewSymbol("ALooper_forThread")
	aLooperAddFd                      = libandroid.NewSymbol("ALooper_addFd")
	aLooperRemoveFd                   = libandroid.NewSymbol("ALooper_removeFd")
	aConfigurationNew                 = libandroid.NewSymbol("AConfiguration_new")
	aConfigurationFromAssetManager    = libandroid.NewSymbol("AConfiguration_fromAssetManager")
	aConfigurationGetDensity          = libandroid.NewSymbol("AConfiguration_getDensity")
	aConfigurationDelete              = libandroid.NewSymbol("AConfiguration_delete")
	aInputQueuePreDispatchEvent       = libandroid.NewSymbol("AInputQueue_preDispatchEvent")
	aInputQueueFinishEvent            = libandroid.NewSymbol("AInputQueue_finishEvent")
	aInputQueueAttachLooper           = libandroid.NewSymbol("AInputQueue_attachLooper")
	aInputQueueDetachLooper           = libandroid.NewSymbol("AInputQueue_detachLooper")
	aNativeWindowLock                 = libandroid.NewSymbol("ANativeWindow_lock")
	aInputQueueGetEvent               = libandroid.NewSymbol("AInputQueue_getEvent")
	aInputEventGetType                = libandroid.NewSymbol("AInputEvent_getType")
	aInputEventGetSource              = libandroid.NewSymbol("AInputEvent_getSource")
	aMotionEventGetEventTime          = libandroid.NewSymbol("AMotionEvent_getEventTime")
	aMotionEventGetAction             = libandroid.NewSymbol("AMotionEvent_getAction")
	aMotionEventGetFlags              = libandroid.NewSymbol("AMotionEvent_getFlags")
	aMotionEventGetPointerCount       = libandroid.NewSymbol("AMotionEvent_getPointerCount")
	aMotionEventGetPointerId          = libandroid.NewSymbol("AMotionEvent_getPointerId")
	aMotionEventGetToolType           = libandroid.NewSymbol("AMotionEvent_getToolType")
	aMotionEventGetMetaState          = libandroid.NewSymbol("AMotionEvent_getMetaState")
	aMotionEventGetX                  = libandroid.NewSymbol("AMotionEvent_getX")
	aMotionEventGetY                  = libandroid.NewSymbol("AMotionEvent_getY")
	aInputEventGetDeviceID            = libandroid.NewSymbol("AInputEvent_getDeviceId")
)

func NativeWindowGetWidth(window uintptr) int32 {
	return cgo.CallRet[int32](aNativeWindowGetWidth.Addr(), window)
}

func NativeWindowGetHeight(window uintptr) int32 {
	return cgo.CallRet[int32](aNativeWindowGetHeight.Addr(), window)
}

func NativeWindowSetBuffersGeometry(window uintptr, width, height, format int32) int32 {
	return cgo.CallRet[int32](aNativeWindowSetBuffersGeometry.Addr(), window, width, height, format)
}

func NativeWindowUnlockAndPost(window uintptr) int32 {
	return cgo.CallRet[int32](aNativeWindowUnlockAndPost.Addr(), window)
}

func NativeWindowAcquire(window uintptr) { cgo.Call(aNativeWindowAcquire.Addr(), window) }

func NativeWindowRelease(window uintptr) { cgo.Call(aNativeWindowRelease.Addr(), window) }

func LooperForThread() uintptr { return cgo.CallRet[uintptr](aLooperForThread.Addr()) }

func LooperAddFd(looper uintptr, fd, ident, events int32, callback, data uintptr) int32 {
	return cgo.CallRet[int32](aLooperAddFd.Addr(), looper, fd, ident, events, callback, data)
}

func LooperRemoveFd(looper uintptr, fd int32) int32 {
	return cgo.CallRet[int32](aLooperRemoveFd.Addr(), looper, fd)
}

func ConfigurationNew() uintptr { return cgo.CallRet[uintptr](aConfigurationNew.Addr()) }

func ConfigurationFromAssetManager(config, assets uintptr) {
	cgo.Call(aConfigurationFromAssetManager.Addr(), config, assets)
}

func ConfigurationGetDensity(config uintptr) int32 {
	return cgo.CallRet[int32](aConfigurationGetDensity.Addr(), config)
}

func ConfigurationDelete(config uintptr) { cgo.Call(aConfigurationDelete.Addr(), config) }

func InputQueuePreDispatchEvent(queue, event uintptr) int32 {
	return cgo.CallRet[int32](aInputQueuePreDispatchEvent.Addr(), queue, event)
}

func InputQueueFinishEvent(queue, event uintptr, handled int32) {
	cgo.Call(aInputQueueFinishEvent.Addr(), queue, event, handled)
}

func InputQueueAttachLooper(queue, looper uintptr, ident int32, callback, data uintptr) {
	cgo.Call(aInputQueueAttachLooper.Addr(), queue, looper, ident, callback, data)
}

func InputQueueDetachLooper(queue uintptr) { cgo.Call(aInputQueueDetachLooper.Addr(), queue) }

// NativeWindowLock borrows buffer pixels. dirty may be nil; otherwise Android
// reads and updates the dirty rectangle synchronously.
func NativeWindowLock(window uintptr, buffer *WindowBuffer, dirty *Rect) int32 {
	return cgo.CallRet[int32](aNativeWindowLock.Addr(), window, buffer, dirty)
}

func InputQueueGetEvent(queue uintptr) (event uintptr, status int32) {
	status = cgo.CallRet[int32](aInputQueueGetEvent.Addr(), queue, &event)
	return
}

func ChoreographerGetInstance() uintptr {
	return cgo.CallRet[uintptr](aChoreographerGetInstance.Addr())
}

// ChoreographerPostFrameCallback64 retains callback and opaque data until the
// one-shot callback on this Choreographer's owning Looper thread (API 29+).
func ChoreographerPostFrameCallback64(choreographer, callback, data uintptr) {
	cgo.Call(aChoreographerPostFrameCallback64.Addr(), choreographer, callback, data)
}

func InputEventGetType(event uintptr) int32 {
	return cgo.CallRet[int32](aInputEventGetType.Addr(), event)
}

func InputEventGetSource(event uintptr) int32 {
	return cgo.CallRet[int32](aInputEventGetSource.Addr(), event)
}

func MotionEventGetAction(event uintptr) int32 {
	return cgo.CallRet[int32](aMotionEventGetAction.Addr(), event)
}

func MotionEventGetFlags(event uintptr) int32 {
	return cgo.CallRet[int32](aMotionEventGetFlags.Addr(), event)
}

func MotionEventGetPointerCount(event uintptr) uintptr {
	return cgo.CallRet[uintptr](aMotionEventGetPointerCount.Addr(), event)
}

func MotionEventGetPointerId(event uintptr, index uintptr) int32 {
	return cgo.CallRet[int32](aMotionEventGetPointerId.Addr(), event, index)
}

func MotionEventGetToolType(event uintptr, index uintptr) int32 {
	return cgo.CallRet[int32](aMotionEventGetToolType.Addr(), event, index)
}

func MotionEventGetMetaState(event uintptr) int32 {
	return cgo.CallRet[int32](aMotionEventGetMetaState.Addr(), event)
}

func MotionEventGetX(event uintptr, index uintptr) float32 {
	return cgo.CallRet[float32](aMotionEventGetX.Addr(), event, index)
}

func MotionEventGetY(event uintptr, index uintptr) float32 {
	return cgo.CallRet[float32](aMotionEventGetY.Addr(), event, index)
}

func InputEventGetDeviceID(event uintptr) int32 {
	return cgo.CallRet[int32](aInputEventGetDeviceID.Addr(), event)
}

func MotionEventGetEventTime(event uintptr) int64 {
	return cgo.CallRet[int64](aMotionEventGetEventTime.Addr(), event)
}
