// Package android binds public libandroid APIs. Handles and callback arguments
// are borrowed native values unless a native acquire operation says otherwise.
package android

// Rect mirrors ARect in native pixels.
type Rect struct{ Left, Top, Right, Bottom int32 }

// WindowBuffer mirrors ANativeWindow_Buffer. Stride is in pixels; Bits is
// borrowed only while the corresponding native buffer remains locked.
type WindowBuffer struct {
	Width, Height, Stride, Format int32
	Bits                          uintptr
	Reserved                      [6]uint32
}
