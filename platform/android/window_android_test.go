package android

import (
	"testing"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/android/sdk"
)

func TestLegacySystemBarInsetsExcludeKeyboard(t *testing.T) {
	stable := sdk.Insets{Top: 24, Bottom: 48}
	for _, tc := range []struct {
		name               string
		system             sdk.Insets
		status, navigation bool
		want               sdk.Insets
	}{
		{"系统栏", sdk.Insets{Top: 24, Bottom: 48}, false, false, sdk.Insets{Top: 24, Bottom: 48}},
		{"键盘不扩大底部建议间距", sdk.Insets{Top: 24, Bottom: 320}, false, false, sdk.Insets{Top: 24, Bottom: 48}},
		{"隐藏状态栏", sdk.Insets{Top: 24, Bottom: 48}, true, false, sdk.Insets{Bottom: 48}},
		{"隐藏底部与侧边导航", sdk.Insets{Left: 48, Top: 24, Right: 48, Bottom: 48}, false, true, sdk.Insets{Top: 24}},
		{"全部隐藏", sdk.Insets{Top: 24, Bottom: 320}, true, true, sdk.Insets{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := legacySystemBarInsets(tc.system, stable, tc.status, tc.navigation); got != tc.want {
				t.Fatalf("得到 %+v，期望 %+v", got, tc.want)
			}
		})
	}
}

func TestSafeAreaUsesSizeEventScaleDivision(t *testing.T) {
	for _, scale := range []float32{1, 1.5, 2.75} {
		client := geometry.Size{Width: float32(480) / scale, Height: float32(800) / scale}
		// 顶部24像素、底部0像素；尾端必须与 SizeEvent 的客户区完全相同。
		area := scaledSafeArea(geometry.Rect(0, 24, 480, 776), scale)
		if area.X != 0 || area.Y != float32(24)/scale || area.Width != client.Width || area.Height != client.Height-area.Y {
			t.Fatalf("scale=%v：区域 %v 与客户区 %v 的端点不一致", scale, area, client)
		}
		if area.Height > client.Height-area.Y {
			t.Fatal("浮点倒数误差使有效区域越过客户边界")
		}
	}
}

func TestContentSafeAreaInSurfaceCoordinates(t *testing.T) {
	edges := sdk.Insets{Left: 24, Top: 72, Bottom: 96}
	for _, tc := range []struct {
		name   string
		origin [2]int32
		w, h   int32
		want   geometry.Rectangle
	}{
		{"边到边", [2]int32{}, 1080, 1920, geometry.Rect(24, 72, 1056, 1752)},
		{"系统已避让", [2]int32{24, 72}, 1056, 1752, geometry.Rect(0, 0, 1056, 1752)},
		{"部分避让", [2]int32{0, 40}, 1080, 1800, geometry.Rect(24, 32, 1056, 1752)},
		{"裁到子表面", [2]int32{50, 100}, 620, 940, geometry.Rect(0, 0, 620, 940)},
	} {
		if got := contentSafeArea(1080, 1920, tc.origin, tc.w, tc.h, edges); got != tc.want {
			t.Errorf("%s 安全区=%v，期望 %v", tc.name, got, tc.want)
		}
	}
}
