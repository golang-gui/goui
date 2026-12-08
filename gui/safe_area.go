package gui

import (
	"math"

	"github.com/golang-gui/goui/platform"
)

// refreshSafeArea samples at the layout boundary, once for all containers in
// this Root. A Popup never inherits its owner's differently based coordinates.
// Failure means no additional insetting; it does not manufacture a native area.
func (b *rootBase) refreshSafeArea() {
	b.safeAreaValid = false
	native := b.surface
	provider, ok := native.(platform.WindowSafeArea)
	if !ok || b.frameDestroyed {
		return
	}
	width, height := b.width, b.height
	area, err := provider.SafeArea()
	if err != nil || b.frameDestroyed || b.surface != native || b.width != width || b.height != height {
		return
	}
	for _, value := range []float32{area.X, area.Y, area.Width, area.Height} {
		if value < 0 || math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			return
		}
	}
	if area.X > width || area.Y > height || area.Width > width-area.X || area.Height > height-area.Y {
		return
	}
	b.safeArea, b.safeAreaValid = area, true
}
