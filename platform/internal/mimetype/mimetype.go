// Package mimetype normalizes the portable names used by native data transfers.
package mimetype

import (
	"mime"
	"strings"
)

func Canonical(mediaType string) (string, bool) {
	name, params, err := mime.ParseMediaType(mediaType)
	if err != nil || !strings.Contains(name, "/") {
		return "", false
	}
	if len(params) != 0 {
		return mime.FormatMediaType(name, params), true
	}
	return name, true
}
