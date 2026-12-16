//go:build ios

// Package entry provides the precompiled standard-cgo ABI entry support.
package entry

import "C"
import "github.com/golang-gui/goui/platform/internal/mobileentry"

//export goui_run
func goui_run() C.int { return C.int(mobileentry.Run()) }
