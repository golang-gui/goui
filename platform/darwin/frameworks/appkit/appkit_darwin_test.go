//go:build !ios

package appkit

import (
	"runtime"
	"testing"

	"github.com/ebitengine/purego/objc"
	"github.com/golang-gui/goui/platform/darwin/frameworks/foundation"
)

// SuperSendEvent 通过 SyscallN 调用 IMP，依赖 void (id, SEL, NSEvent *)。
// 只查询系统方法签名，不创建 NSApplication 或窗口。
func TestNSWindowSendEventABI(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := foundation.InitFoundation(); err != nil {
		t.Fatal(err)
	}
	if err := InitAppKit(); err != nil {
		t.Fatal(err)
	}
	foundation.AutoReleasePool(func() {
		if NSWindowClassId.Send(NSWindowSel.InstanceMethodForSelector, NSWindowSel.SendEvent) == 0 {
			t.Fatal("NSWindow sendEvent: 未取得 IMP")
		}
		sig := NSWindowClassId.Send(objc.RegisterName("instanceMethodSignatureForSelector:"), NSWindowSel.SendEvent)
		if sig == 0 {
			t.Fatal("NSWindow sendEvent: 未取得方法签名")
		}
		if got := objc.Send[string](sig, objc.RegisterName("methodReturnType")); got != "v" {
			t.Errorf("sendEvent: 返回类型为 %q，预期 void", got)
		}
		if got := objc.Send[uintptr](sig, objc.RegisterName("numberOfArguments")); got != 3 {
			t.Fatalf("sendEvent: 包含 self 和 _cmd 的参数数量为 %d，预期 3", got)
		}
		argType := objc.RegisterName("getArgumentTypeAtIndex:")
		for i, want := range []string{"@", ":", "@"} {
			if got := objc.Send[string](sig, argType, uintptr(i)); got != want {
				t.Errorf("sendEvent: 参数 %d 类型为 %q，预期 %q", i, got, want)
			}
		}
	})
}
