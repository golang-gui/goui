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
	aNativeWindowFromSurface          = libandroid.NewSymbol("ANativeWindow_fromSurface")
	aNativeWindowLock                 = libandroid.NewSymbol("ANativeWindow_lock")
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

// NativeWindowFromSurface acquires a reference owned by the caller.
func NativeWindowFromSurface(env, surface uintptr) uintptr {
	return cgo.CallRet[uintptr](aNativeWindowFromSurface.Addr(), env, surface)
}

// NativeWindowLock borrows buffer pixels. dirty may be nil; otherwise Android
// reads and updates the dirty rectangle synchronously.
func NativeWindowLock(window uintptr, buffer *WindowBuffer, dirty *Rect) int32 {
	return cgo.CallRet[int32](aNativeWindowLock.Addr(), window, buffer, dirty)
}

func ChoreographerGetInstance() uintptr {
	return cgo.CallRet[uintptr](aChoreographerGetInstance.Addr())
}

// ChoreographerPostFrameCallback64 retains callback and opaque data until the
// one-shot callback on this Choreographer's owning Looper thread (API 29+).
func ChoreographerPostFrameCallback64(choreographer, callback, data uintptr) {
	cgo.Call(aChoreographerPostFrameCallback64.Addr(), choreographer, callback, data)
}
