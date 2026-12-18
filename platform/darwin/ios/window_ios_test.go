package ios

import (
	"math"
	"reflect"
	"testing"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/common"
)

func TestKeyboardGuideState(t *testing.T) {
	size := geometry.Size{Width: 400, Height: 800}
	for _, tc := range []struct {
		name       string
		frame      geometry.Rectangle
		visibility common.InputPanelVisibility
		bottom     float32
		rects      []geometry.Rectangle
	}{
		{"收起", geometry.Rect(0, 800, 400, 0), common.InputPanelHidden, 0, []geometry.Rectangle{}},
		{"停靠", geometry.Rect(0, 520, 400, 280), common.InputPanelVisible, 420, []geometry.Rectangle{geometry.Rect(0, 780, 600, 420)}},
		{"浮动", geometry.Rect(30, 400, 180, 200), common.InputPanelVisible, 0, []geometry.Rectangle{geometry.Rect(45, 600, 270, 300)}},
		{"局部触底", geometry.Rect(-20, 720, 200, 120), common.InputPanelVisible, 0, []geometry.Rectangle{geometry.Rect(0, 1080, 270, 120)}},
		{"客户区外", geometry.Rect(450, 400, 200, 100), common.InputPanelUnknown, 0, []geometry.Rectangle{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := keyboardGuideState(tc.frame, size, 1.5)
			if err != nil || s.Visibility != tc.visibility || s.Insets != (geometry.Insets{Bottom: tc.bottom}) || !reflect.DeepEqual(s.OccludedRects, tc.rects) {
				t.Fatalf("参考线转换错误：%+v %v", s, err)
			}
		})
	}
	if _, err := keyboardGuideState(geometry.Rect(0, float32(math.NaN()), 400, 100), size, 1); err != common.ErrUnavailable {
		t.Fatal("无效几何不应解释为隐藏")
	}
}
