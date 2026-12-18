package fontlist

import "testing"

func TestNormalizeLanguage(t *testing.T) {
	for _, tc := range []struct{ tag, want string }{
		{"", ""}, {"und", ""}, {"invalid!", ""}, {"zh", "zh-CN"}, {"zh-Hans", "zh-CN"}, {"zh-SG", "zh-CN"},
		{"zh-Hant", "zh-TW"}, {"zh-TW", "zh-TW"}, {"zh-Hant-HK", "zh-HK"}, {"zh-MO", "zh-HK"},
		{"zh-Hans-TW", "zh-CN"}, {"zh-Hant-CN", "zh-TW"}, {"ja-JP", "ja"}, {"ko-KR", "ko"}, {"ar-EG", "ar-EG"},
	} {
		if got := NormalizeLanguage(tc.tag); got != tc.want {
			t.Errorf("语言 %q 得到 %q，预期 %q", tc.tag, got, tc.want)
		}
	}
}

func TestProcessLanguage(t *testing.T) {
	for _, name := range []string{"LANGUAGE", "LC_ALL", "LC_CTYPE", "LC_MESSAGES", "LANG"} {
		t.Setenv(name, "")
	}
	for _, tc := range []struct{ key, locale, want string }{
		{"LANG", "zh_CN.UTF-8", "zh-CN"},
		{"LC_MESSAGES", "zh_HK.UTF-8", "zh-HK"},
		{"LC_CTYPE", "zh_TW.UTF-8", "zh-TW"},
		{"LC_ALL", "ja_JP.UTF-8", "ja"},
		{"LANGUAGE", "ko_KR:zh_CN", "ko"},
		{"LANGUAGE", "C.UTF-8", ""},
		{"LANGUAGE", "POSIX", ""},
	} {
		t.Setenv(tc.key, tc.locale)
		if got := ProcessLanguage(); got != tc.want {
			t.Fatalf("%s=%q 得到 %q，期望 %q", tc.key, tc.locale, got, tc.want)
		}
	}
}
