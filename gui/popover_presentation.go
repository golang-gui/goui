package gui

import (
	"github.com/golang-gui/goui/core/geometry"
)

// popoverPresentation owns the real presentation resources. The logical Root
// borrows its drawing context and owns content, input and dismissal policy.
type popoverPresentation interface {
	SetPosition(float32, float32)
	SetSize(float32, float32)
	ClientSize() (geometry.Size, geometry.Size, error)
	Show(activate func() error) error
	Hide() error
	RequestPaint() error
	Destroy()
}
