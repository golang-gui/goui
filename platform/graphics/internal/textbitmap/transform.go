package textbitmap

import (
	"math"

	"github.com/golang-gui/goui/core/geometry"
)

// SnapOrigin aligns a text bitmap's transformed origin to physical pixels.
func SnapOrigin(origin geometry.Point, transform geometry.Transform, deviceScale float32) geometry.Point {
	if deviceScale <= 0 || !finite(float64(deviceScale)) {
		return origin
	}
	deviceTransform := geometry.Scale(deviceScale, deviceScale).Multiply(transform)
	det := float64(deviceTransform.A11)*float64(deviceTransform.A22) -
		float64(deviceTransform.A12)*float64(deviceTransform.A21)
	if math.Abs(det) < 1e-12 || !finite(det) {
		return origin
	}

	deviceOrigin := deviceTransform.TransformPoint(origin)
	if !finitePoint(deviceOrigin) {
		return origin
	}
	deviceOrigin.X = float32(math.Floor(float64(deviceOrigin.X) + 0.5))
	deviceOrigin.Y = float32(math.Floor(float64(deviceOrigin.Y) + 0.5))
	snapped := deviceTransform.Inverse().TransformPoint(deviceOrigin)
	if !finitePoint(snapped) {
		return origin
	}
	return snapped
}

func finitePoint(point geometry.Point) bool {
	return finite(float64(point.X)) && finite(float64(point.Y))
}

func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}
