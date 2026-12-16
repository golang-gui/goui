//go:build android || ios

package opengl

import (
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/platform/common"
	"github.com/golang-gui/goui/platform/internal/mobile"
)

// Only keep bindings when the host can revoke them on this context's thread.
func watchTarget(win mobileNativeWindow, release func()) signal.Handle {
	if host, ok := win.(interface{ Source() *mobile.Source }); ok {
		return host.Source().ConnectTargetLost(release)
	}
	return nil
}

// mobileNativeWindow borrows drawing targets without depending on a concrete
// platform window. Context owns its EGL/EAGL resources; Window owns the target.
type mobileNativeWindow interface {
	NativeWindow
	AcquireTarget() (common.NativeTarget, error)
}

func mobileContextSupported(share Context, config Config) bool {
	return share == nil && config.PixelFormat.Samples <= 0 && !config.PixelFormat.Stereo && !config.PixelFormat.SRGB
}
