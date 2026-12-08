package android

import (
	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/android/sdk"
	"testing"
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
