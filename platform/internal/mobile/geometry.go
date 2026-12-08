package mobile

import (
	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/common"
)

// ClientPoint converts native logical coordinates to the client's DIP when an
// application scale override is active. nativeScale is backing pixels per
// native logical unit; adapters apply this before tracking native contacts.
func ClientPoint(point geometry.Point, nativeScale float32) geometry.Point {
	if scale := common.GetPreferScale(); scale > 0 {
		return geometry.Point{X: point.X * nativeScale / scale, Y: point.Y * nativeScale / scale}
	}
	return point
}
