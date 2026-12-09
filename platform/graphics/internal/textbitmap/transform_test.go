package textbitmap

import (
	"math"
	"testing"

	"github.com/golang-gui/goui/core/geometry"
)

func TestSnapOriginUsesFinalDeviceSpace(t *testing.T) {
	deviceScale := float32(2)
	transform := geometry.Translate(10.25, 20.375).Rotate(27).Scale(1.5, 0.75)
	origin := geometry.Point{X: 2.3, Y: 4.7}

	snapped := SnapOrigin(origin, transform, deviceScale)
	deviceTransform := geometry.Scale(deviceScale, deviceScale).Multiply(transform)
	before := deviceTransform.TransformPoint(origin)
	after := deviceTransform.TransformPoint(snapped)

	if math.Abs(float64(after.X)-math.Round(float64(after.X))) > 1e-4 ||
		math.Abs(float64(after.Y)-math.Round(float64(after.Y))) > 1e-4 {
		t.Fatalf("snapped device origin = %v, want integer coordinates", after)
	}
	if math.Abs(float64(after.X-before.X)) > 0.5001 || math.Abs(float64(after.Y-before.Y)) > 0.5001 {
		t.Fatalf("snap moved device origin too far: before %v, after %v", before, after)
	}
}

func TestSnapOriginLeavesNonInvertibleTransformAlone(t *testing.T) {
	origin := geometry.Point{X: 2.3, Y: 4.7}
	got := SnapOrigin(origin, geometry.Scale(0, 1), 1)
	if got != origin {
		t.Fatalf("SnapOrigin with non-invertible transform = %v, want %v", got, origin)
	}
}
