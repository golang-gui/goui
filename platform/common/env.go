package common

import (
	"math"
	"os"
	"strconv"
)

// PixelSnapMode selects the environment policy captured by each new Painter.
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

// GetPixelSnapMode reads and parses the current GOUI_PIXEL_SNAP value.
// The case-sensitive values auto, custom and none are supported; empty,
// unset and invalid values select auto. Painters capture this value at creation.
func GetPixelSnapMode() PixelSnapMode {
	switch os.Getenv("GOUI_PIXEL_SNAP") {
	case "none":
		return PixelSnapNone
	case "custom":
		return PixelSnapCustom
	default:
		return PixelSnapAuto
	}
}

func GetPreferPainter() string {
	return os.Getenv("GOUI_PLAT_PAINTER")
}

// GetPreferScale parses the current GOUI_PLAT_SCALE override. It returns 0 if
// unset or invalid. Window owners capture it separately from native DPI.
func GetPreferScale() float32 {
	value := os.Getenv("GOUI_PLAT_SCALE")
	if value == "" {
		return 0
	}
	if v, err := strconv.ParseFloat(value, 32); err == nil && v > 0 && !math.IsInf(v, 0) {
		return float32(v)
	}
	return 0
}
