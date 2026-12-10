package common

import (
	"math"
	"os"
	"strconv"
)

var defaultPixelSnap = os.Getenv("GOUI_PIXEL_SNAP") != "none"

// DefaultPixelSnap returns the process's initial automatic pixel alignment
// policy. GOUI_PIXEL_SNAP=none disables it; auto, empty and invalid values
// enable it. The environment is read once during package initialization.
// Explicit Painter state can override this default.
func DefaultPixelSnap() bool { return defaultPixelSnap }

func GetPreferPainter() string {
	return os.Getenv("GOUI_PLAT_PAINTER")
}

// GetPreferScale returns the GOUI_PLAT_SCALE env override. Returns 0 if unset
// or invalid, in which case the platform's auto-detected scale is used.
func GetPreferScale() float32 {
	if v, err := strconv.ParseFloat(os.Getenv("GOUI_PLAT_SCALE"), 32); err == nil && v > 0 && !math.IsInf(v, 0) {
		return float32(v)
	}
	return 0
}
