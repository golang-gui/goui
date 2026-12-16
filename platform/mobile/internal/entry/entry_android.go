// Package entry provides the precompiled standard-cgo ABI entry support.
package entry

/*
#include <stdint.h>
*/
import "C"

import "github.com/golang-gui/goui/platform/internal/mobileentry"

//export Java_org_golanggui_platform_GOUIActivity_nativeCreate
func Java_org_golanggui_platform_GOUIActivity_nativeCreate(env, activity, view C.uintptr_t, sdk, density C.int) C.int64_t {
	return C.int64_t(mobileentry.Create(uintptr(env), uintptr(activity), uintptr(view), int32(sdk), int32(density)))
}

// goui_run is also used by standalone native hosts without an Activity adapter.
//
//export goui_run
func goui_run() C.int { return C.int(mobileentry.Run()) }
