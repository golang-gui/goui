package cocoa

import (
	. "github.com/golang-gui/goui/platform/darwin/frameworks/appkit"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/core_graphics"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/foundation"
)

// pointsPerLogicalUnit maps GOUI coordinates to AppKit points. A scale override
// changes logical units per backing pixel; it cannot resize the native backing
// store independently of the view. Without an override, one logical unit is
// one AppKit point, including on Retina displays.
func pointsPerLogicalUnit(window NSWindow) CGFloat {
	if owner := windowMap[window]; owner != nil {
		return owner.pointsPerLogicalUnit()
	}
	return 1
}

func (w *Window) pointsPerLogicalUnit() CGFloat {
	if w.scaleOverride > 0 {
		return CGFloat(w.scaleOverride) / w.window.BackingScaleFactor()
	}
	return 1
}

func (w *Window) logicalContentSize(width, height float32) NSSize {
	scale := w.pointsPerLogicalUnit()
	return NSSize{Width: CGFloat(width) * scale, Height: CGFloat(height) * scale}
}
