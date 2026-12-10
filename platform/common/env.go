package common

import (
	"math"
	"os"
	"strconv"
)

// PixelSnapMode selects the process-wide policy for geometric pixel alignment.
// It includes text layout placement, independently of antialiasing, font hinting,
// image filtering and clip rounding.
type PixelSnapMode uint8

const (
	// PixelSnapAuto enables default primitive alignment and allows local overrides
	// and explicit SnapRect queries.
	PixelSnapAuto PixelSnapMode = iota
	// PixelSnapCustom disables default alignment. Local PixelSnapPrefer requests
	// and explicit SnapRect queries still use the graphics alignment algorithms.
	PixelSnapCustom
	// PixelSnapNone suppresses all geometric snapping. Local requests cannot
	// override it, and SnapRect returns its input unchanged.
	PixelSnapNone
)

var pixelSnapMode = func() PixelSnapMode {
	switch os.Getenv("GOUI_PIXEL_SNAP") {
	case "none":
		return PixelSnapNone
	case "custom":
		return PixelSnapCustom
	default:
		return PixelSnapAuto
	}
}()

// GetPixelSnapMode returns the policy read once during package initialization.
// GOUI_PIXEL_SNAP accepts the case-sensitive values auto, custom and none.
// Empty, unset and invalid values select auto; runtime changes have no effect.
func GetPixelSnapMode() PixelSnapMode { return pixelSnapMode }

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
