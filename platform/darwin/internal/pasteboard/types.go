// Package pasteboard maps GOUI representations to shared Apple type identifiers.
package pasteboard

import (
	"encoding/hex"

	"github.com/golang-gui/goui/platform/common"
)

const (
	Text          = "public.utf8-plain-text"
	PrivatePrefix = "org.golang-gui.goui.mime."
)

func PrivateType(mediaType string) string {
	return PrivatePrefix + hex.EncodeToString([]byte(mediaType))
}

func Type(format string) string {
	switch format {
	case common.ClipboardText:
		return Text
	case common.ClipboardHTML:
		return "public.html"
	default:
		return PrivateType(format)
	}
}
