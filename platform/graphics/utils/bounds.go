package utils

import (
	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/graphics/internal/pixelsnap"
)

// MayAffectClip reports whether bounds can affect the final clip, both in
// surface DIP. It is a conservative rejection test, not a change to clipping.
func MayAffectClip(bounds, clip geometry.Rectangle, scale float32) bool {
	if clip.Width <= 0 || clip.Height <= 0 {
		return false
	}
	if !validRoundRect(bounds) || !validRoundRect(clip) {
		return true
	}
	if scale <= 0 {
		scale = 1
	}
	// Round the final clip exactly as the backends do. Reserve one more
	// device pixel for nearest-grid displacement and edge antialiasing.
	pixels := pixelsnap.Clip(bounds, scale)
	visible := pixelsnap.Clip(clip, scale)
	return pixels.Empty() || visible.Empty() || pixels.Inset(-1).Overlaps(visible)
}
