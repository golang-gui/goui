package cocoa

import (
	"math"
	"testing"

	"github.com/golang-gui/goui/platform/common"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/appkit"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/core_graphics"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/foundation"
)

// 无覆盖时不访问 AppKit；运行中设置环境也不能改变已创建窗口的换算。
func TestWindowScaleOverrideIsNotReadDuringConversion(t *testing.T) {
	previous := windowMap
	window := &Window{scaleOverride: 0}
	windowMap = map[NSWindow]*Window{{}: window}
	t.Cleanup(func() { windowMap = previous })
	t.Setenv("GOUI_PLAT_SCALE", "3")
	if got := window.pointsPerLogicalUnit(); got != 1 {
		t.Fatalf("无覆盖窗口的 point 单位被环境改变：%g", got)
	}
	if got := pointsPerLogicalUnit(NSWindow{}); got != 1 {
		t.Fatalf("事件换算重新读取了环境：%g", got)
	}
	if got := window.logicalContentSize(120, 80); got != (NSSize{Width: 120, Height: 80}) {
		t.Fatalf("原生尺寸换算改变了窗口单位：%+v", got)
	}
	if got := common.GetPreferScale(); got != 3 {
		t.Fatalf("common getter 应实时解析当前环境：%g", got)
	}
}

// 只验证大小换算，不调用 AppKit 或连接桌面。
func TestPopupSizeInPoints(t *testing.T) {
	for _, tt := range []struct {
		name           string
		width, height  float32
		backing, scale CGFloat
		want           NSSize
	}{
		{"fractional-1x", 290, 238.05859375, 1, 0, NSSize{Width: 290, Height: 239}},
		{"fractional-retina", 290, 238.05859375, 2, 0, NSSize{Width: 290, Height: 238.5}},
		{"override-1x-retina", 290, 238.05859375, 2, 1, NSSize{Width: 145, Height: 119.5}},
		{"override-2x", 290, 238.05859375, 1, 2, NSSize{Width: 580, Height: 477}},
		{"override-fractional", 100.1, 10.1, 2, 1.25, NSSize{Width: 63, Height: 6.5}},
		{"integral", 290, 170, 1, 1, NSSize{Width: 290, Height: 170}},
		{"half-point-retina", 123.5, 170.5, 2, 0, NSSize{Width: 123.5, Height: 170.5}},
		{"fractional-width", 123.25, 170, 1, 0, NSSize{Width: 124, Height: 170}},
		{"minimum", 0, -1, 2, 1, NSSize{Width: .5, Height: .5}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := popupSizeInPoints(tt.width, tt.height, tt.backing, tt.scale)
			if got != tt.want {
				t.Fatalf("got %+v points, want %+v", got, tt.want)
			}
			scale := tt.scale
			if scale <= 0 {
				scale = tt.backing
			}
			for _, extent := range []struct {
				logical float32
				points  CGFloat
			}{{tt.width, got.Width}, {tt.height, got.Height}} {
				pixels := float64(extent.points * tt.backing)
				requested := float64(max(1, extent.logical)) * float64(scale)
				if pixels != math.Trunc(pixels) || pixels < requested || pixels-requested >= 1 {
					t.Fatalf("%g backing pixels must minimally contain %g requested pixels", pixels, requested)
				}
			}
		})
	}
}
