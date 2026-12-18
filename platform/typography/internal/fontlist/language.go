package fontlist

import (
	"os"
	"strings"

	"golang.org/x/text/language"
)

// ProcessLanguage returns the first usable process locale for font matching.
// A neutral locale has no region.
func ProcessLanguage() string {
	for _, key := range []string{"LANGUAGE", "LC_ALL", "LC_CTYPE", "LC_MESSAGES", "LANG"} {
		for raw := range strings.SplitSeq(os.Getenv(key), ":") {
			locale, _, _ := strings.Cut(raw, ".")
			locale, _, _ = strings.Cut(locale, "@")
			if locale == "C" || locale == "POSIX" {
				return ""
			}
			if tag := NormalizeLanguage(locale); tag != "" {
				return tag
			}
		}
	}
	return ""
}

// NormalizeLanguage resolves script and region aliases to the locale used by
// font matching and OpenType localized forms. A script overrides a region.
func NormalizeLanguage(value string) string {
	switch value {
	case "", "und":
		return ""
	case "en", "zh-CN", "zh-TW", "zh-HK", "ja", "ko":
		return value
	}
	tag, err := language.Parse(value)
	if err != nil || tag == language.Und {
		return ""
	}
	base, _ := tag.Base()
	switch base.String() {
	case "zh", "yue", "cmn":
		script, _ := tag.Script()
		if script.String() == "Hant" {
			region, _ := tag.Region()
			switch region.String() {
			case "HK", "MO":
				return "zh-HK"
			}
			return "zh-TW"
		}
		return "zh-CN"
	case "ja", "ko":
		return base.String()
	}
	return tag.String()
}
