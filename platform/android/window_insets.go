package android

import (
	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/android/sdk"
)

// legacySystemBarInsets follows AndroidX's pre-30 decomposition with known
// root stable insets. DisplayCutout is combined separately after this step.
func legacySystemBarInsets(system, stable sdk.Insets, hideStatus, hideNavigation bool) sdk.Insets {
	system.Bottom = min(system.Bottom, stable.Bottom)
	if hideStatus {
		system.Top = 0
	}
	if hideNavigation {
		system.Left, system.Right, system.Bottom = 0, 0, 0
	}
	return system
}

func scaledSafeArea(area geometry.Rectangle, scale float32) geometry.Rectangle {
	// SizeEvent divides backing extents by scale. Convert matching endpoints
	// the same way; a rounded reciprocal can move a full edge by one ULP.
	x0, y0 := area.X/scale, area.Y/scale
	x1, y1 := (area.X+area.Width)/scale, (area.Y+area.Height)/scale
	return geometry.Rect(x0, y0, x1-x0, y1-y0)
}

func contentSafeArea(width, height int32, origin [2]int32, surfaceWidth, surfaceHeight int32, edges sdk.Insets) geometry.Rectangle {
	x0 := min(max(edges.Left-origin[0], 0), surfaceWidth)
	y0 := min(max(edges.Top-origin[1], 0), surfaceHeight)
	x1 := min(max(width-edges.Right-origin[0], x0), surfaceWidth)
	y1 := min(max(height-edges.Bottom-origin[1], y0), surfaceHeight)
	return geometry.Rect(float32(x0), float32(y0), float32(x1-x0), float32(y1-y0))
}
