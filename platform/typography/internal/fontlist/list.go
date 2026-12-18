// Package fontlist encodes ordered font preferences as comparable values.
package fontlist

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

func validName(s string) bool {
	return s != "" && utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}

// Encode validates individual family names before inserting separators.
func Encode(names []string) (string, error) {
	for _, name := range names {
		if !validName(name) {
			return "", fmt.Errorf("typography: invalid font family %q", name)
		}
	}
	return strings.Join(names, "\x00"), nil
}

func Validate(primary, local string) error {
	if primary != "" && !validName(primary) {
		return fmt.Errorf("typography: invalid primary family %q", primary)
	}
	if local != "" && (!utf8.ValidString(local) || local[0] == 0 || local[len(local)-1] == 0 || strings.Contains(local, "\x00\x00")) {
		return fmt.Errorf("typography: invalid font fallbacks %q", local)
	}
	return nil
}

// Merge excludes the primary and preserves the first occurrence of each name.
func Merge(primary, local, global string) []string {
	if local == "" && global == "" {
		return nil
	}
	seen := map[string]bool{strings.ToLower(primary): true}
	var result []string
	for _, list := range []string{local, global} {
		if list == "" {
			continue
		}
		for name := range strings.SplitSeq(list, "\x00") {
			key := strings.ToLower(name)
			if !seen[key] {
				seen[key] = true
				result = append(result, name)
			}
		}
	}
	return result
}

// HanFamilies lists regional candidates after the application's font list.
// Keep both serif and sans faces ahead of a generic, region-blind fallback.
func HanFamilies(locale, primary string) []string {
	var families []string
	switch locale {
	case "zh-cn":
		families = []string{"Noto Sans CJK SC", "Noto Serif CJK SC", "Source Han Sans SC", "Source Han Serif SC", "PingFang SC", "Microsoft YaHei"}
	case "zh-tw":
		families = []string{"Noto Sans CJK TC", "Noto Serif CJK TC", "Source Han Sans TC", "Source Han Serif TC", "PingFang TC", "Microsoft JhengHei"}
	case "zh-hk":
		families = []string{"Noto Sans CJK HK", "Noto Serif CJK HK", "Source Han Sans HC", "Source Han Serif HC", "PingFang HK", "Noto Sans CJK TC", "Microsoft JhengHei"}
	case "ja":
		families = []string{"Noto Sans CJK JP", "Noto Serif CJK JP", "Source Han Sans", "Source Han Serif", "Hiragino Sans", "Yu Gothic"}
	case "ko":
		families = []string{"Noto Sans CJK KR", "Noto Serif CJK KR", "Source Han Sans K", "Source Han Serif K", "Apple SD Gothic Neo", "Malgun Gothic"}
	default:
		return nil
	}
	if strings.EqualFold(primary, "serif") {
		families[0], families[1] = families[1], families[0]
		families[2], families[3] = families[3], families[2]
	}
	return families
}
