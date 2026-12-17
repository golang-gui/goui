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
