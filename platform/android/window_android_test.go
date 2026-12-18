package android

import (
	"reflect"
	"testing"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/android/sdk"
	"github.com/golang-gui/goui/platform/common"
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

func TestInputPanelClientGeometry(t *testing.T) {
	// 窗口 800×1600 px，客户区从 (20,100) 开始，宽 760 px，2 px/DIP。
	for _, tc := range []struct {
		name   string
		height int32
		edges  sdk.Insets
		rects  []sdk.Rect
		insets geometry.Insets
		want   []geometry.Rectangle
	}{
		{"全宽底部", 1500, sdk.Insets{Bottom: 600}, nil, geometry.Insets{Bottom: 300}, []geometry.Rectangle{geometry.Rect(0, 450, 380, 300)}},
		{"部分缩小", 1100, sdk.Insets{Bottom: 600}, nil, geometry.Insets{Bottom: 100}, []geometry.Rectangle{geometry.Rect(0, 450, 380, 100)}},
		{"已完全避让", 900, sdk.Insets{Bottom: 600}, nil, geometry.Insets{}, []geometry.Rectangle{}},
		{"浮动和裁剪", 1500, sdk.Insets{}, []sdk.Rect{{Left: 0, Top: 80, Right: 220, Bottom: 300}, {Left: 620, Top: 700, Right: 800, Bottom: 800}}, geometry.Insets{}, []geometry.Rectangle{geometry.Rect(0, 0, 100, 100), geometry.Rect(300, 300, 80, 50)}},
		{"左右侧", 1500, sdk.Insets{Left: 40, Right: 60}, nil, geometry.Insets{Left: 10, Right: 20}, []geometry.Rectangle{geometry.Rect(0, 0, 10, 750), geometry.Rect(360, 0, 20, 750)}},
		{"显式区域优先", 1500, sdk.Insets{Bottom: 100}, []sdk.Rect{{Top: 1500, Right: 220, Bottom: 1600}}, geometry.Insets{Bottom: 50}, []geometry.Rectangle{geometry.Rect(0, 700, 100, 50)}},
		{"可见但范围未知", 1500, sdk.Insets{}, nil, geometry.Insets{}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := clientInputPanel(800, 1600, [2]int32{20, 100}, 760, tc.height, 2, common.InputPanelVisible, tc.edges, tc.rects)
			if s.Visibility != common.InputPanelVisible || s.Insets != tc.insets || !reflect.DeepEqual(s.OccludedRects, tc.want) {
				t.Fatalf("客户区遮挡错误：%+v", s)
			}
		})
	}
}

func TestLegacyInputPanel(t *testing.T) {
	stable := sdk.Insets{Bottom: 80}
	for _, bottom := range []int32{0, 80} {
		visibility, edges := legacyInputPanel(sdk.Insets{Top: 24, Bottom: bottom}, stable)
		if visibility != common.InputPanelUnknown || edges != (sdk.Insets{}) {
			t.Fatal("仅有系统栏时无法判断键盘是否隐藏")
		}
	}
	visibility, edges := legacyInputPanel(sdk.Insets{Top: 24, Bottom: 600}, stable)
	if visibility != common.InputPanelVisible || edges != (sdk.Insets{Bottom: 600}) {
		t.Fatal("停靠键盘与系统栏重叠，不应减去系统栏")
	}
}
