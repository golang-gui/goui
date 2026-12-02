//go:build darwin && !ios

package main

import (
	"github.com/golang-gui/goui/platform/darwin/frameworks/appkit"
	"github.com/golang-gui/goui/platform/darwin/frameworks/foundation"
)

// 在真实 AppKit 主线程验证自定义识别器 NSPoint 返回 ABI；这不是触控板输入验收。
func init() { verifyNativeTransform = verifyTouchLocationCallback }
func verifyTouchLocationCallback() {
	cls, err := appkit.ImplementNSGestureRecognizer("GouiTransformLocationProbe", appkit.NSGestureRecognizerOverride{
		LocationInView: func(appkit.NSGestureRecognizer, appkit.NSView) foundation.NSPoint {
			return foundation.NSPoint{X: 3.25, Y: 7.5}
		},
	})
	must(err)
	recognizer := cls.Alloc().InitWithTarget(foundation.NSObject{}, 0)
	defer recognizer.Release()
	got := recognizer.LocationInView(appkit.NSView{})
	require(got.X == 3.25 && got.Y == 7.5, "NSGestureRecognizer.locationInView结构体返回ABI错误")
}
