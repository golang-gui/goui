package utils

import (
	"slices"
	"strings"
	"testing"

	"github.com/golang-gui/goui/platform/typography"
	"github.com/golang-gui/goui/platform/typography/internal/fontlist"
)

func TestResolveFont(t *testing.T) {
	font, err := ResolveFont(typography.FontInfo{})
	if err != nil || font.Size != 12 || font.Weight != 400 || font.Width != 5 || font.Style != 0 {
		t.Fatalf("defaults: %+v, %v", font, err)
	}
}

func TestCheckTextRange(t *testing.T) {
	CheckTextRange("a中😀", 1, 3)
	for _, pair := range [][2]int{{-1, 1}, {0, 0}, {1, 2}, {2, 2}, {4, 3}, {0, 100}} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("accepted invalid range %v", pair)
				}
			}()
			CheckTextRange("a中😀", pair[0], pair[1])
		}()
	}
}

func TestCheckPlaceholder(t *testing.T) {
	CheckPlaceholder("a\uFFFC", 1, &typography.PlaceholderMetrics{Height: 1})
	CheckPlaceholder("\uFFFC", 0, nil)
	for _, tc := range []struct {
		text    string
		start   int
		metrics typography.PlaceholderMetrics
	}{
		{"abc", 0, typography.PlaceholderMetrics{Height: 1}},
		{"\uFFFC", 1, typography.PlaceholderMetrics{Height: 1}},
		{"\uFFFC", 0, typography.PlaceholderMetrics{Height: 0}},
		{"\uFFFC", 0, typography.PlaceholderMetrics{Width: -1, Height: 1}},
		{"\uFFFC", 0, typography.PlaceholderMetrics{Height: 1, Baseline: 2}},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("invalid placeholder accepted: %+v", tc)
				}
			}()
			CheckPlaceholder(tc.text, tc.start, &tc.metrics)
		}()
	}
}

func TestFontFallbacks(t *testing.T) {
	for _, names := range [][]string{nil, {"Go"}, {"Go", "中文,abc", "a b"}} {
		f := typography.FontInfo{Fallback: typography.FontFallbacks(names...)}
		if resolved, err := ResolveFont(f); err != nil || resolved.Fallback != f.Fallback || f.Fallback != strings.Join(names, "\x00") {
			t.Fatalf("回退列表未保留 %q: %v", names, err)
		}
	}
	for _, name := range []string{"", "a\x00b", "\xff"} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("非法族名 %q 未拒绝", name)
				}
			}()
			typography.FontFallbacks(name)
		}()
	}
	for _, font := range []typography.FontInfo{{Family: "a\x00b"}, {Fallback: "\x00b"}, {Fallback: "a\x00"}, {Fallback: "a\x00\x00b"}, {Fallback: "\xff"}} {
		if _, err := ResolveFont(font); err == nil {
			t.Errorf("接受了非法字体 %+v", font)
		}
	}
	if got := fontlist.Merge("A", "B\x00A\x00D", "b\x00C"); !slices.Equal(got, []string{"B", "D", "C"}) {
		t.Fatal(got)
	}
}
