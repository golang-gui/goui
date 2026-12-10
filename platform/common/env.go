package common

import (
	"math"
	"os"
	"strconv"
)

// PixelSnapMode selects the process-wide policy for geometric pixel alignment.
type PixelSnapMode uint8

const (
	// PixelSnapAuto enables each primitive's default alignment strategy.
	PixelSnapAuto PixelSnapMode = iota
	// PixelSnapCustom aligns only explicitly requested geometry.
	PixelSnapCustom
	// PixelSnapNone suppresses alignment, including explicit requests.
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
// Empty, unset and invalid GOUI_PIXEL_SNAP values select auto.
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
