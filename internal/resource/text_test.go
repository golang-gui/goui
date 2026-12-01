package resource

import (
	"fmt"
	"testing"
	"unicode/utf8"

	"github.com/golang-gui/goui/mlang"
)

func TestFrameworkTranslations(t *testing.T) {
	previous := mlang.Language()
	t.Cleanup(func() { _ = mlang.SetLanguage(previous) })
	getters := []mlang.Getter{Undo, Redo, Cut, Copy, Paste, Delete, SelectAll,
		Minimize, Maximize, Close, Restore, CloseTab, ScrollTabsLeft, ScrollTabsRight,
		HideApp, HideOthers, ShowAll, QuitApp}
	if err := mlang.SetLanguage("en"); err != nil {
		t.Fatal(err)
	}
	english := make([]string, len(getters))
	for i, getter := range getters {
		english[i] = getter()
	}
	for _, tc := range []struct{ tag, copy string }{
		{"en-US", "Copy"}, {"zh-CN", "复制"}, {"ja-JP", "コピー"}, {"ko-KR", "복사"},
		{"de-DE", "Kopieren"}, {"fr-FR", "Copier"}, {"ru-RU", "Копировать"}, {"ar-SA", "نسخ"},
	} {
		if err := mlang.SetLanguage(tc.tag); err != nil {
			t.Fatal(err)
		}
		if Copy() != tc.copy {
			t.Fatalf("%s: Copy=%q, want %q", tc.tag, Copy(), tc.copy)
		}
		for i, getter := range getters {
			got := getter()
			if got == "" || !utf8.ValidString(got) || tc.tag != "en-US" && got == english[i] {
				t.Fatalf("%s: missing/invalid translation of %q: %q", tc.tag, english[i], got)
			}
		}
	}
	_ = mlang.SetLanguage("es")
	for i, getter := range getters {
		if got := getter(); got != english[i] {
			t.Fatalf("unsupported language fallback: got %q, want %q", got, english[i])
		}
	}
}

func TestApplicationMenuNameFormatting(t *testing.T) {
	previous := mlang.Language()
	t.Cleanup(func() { _ = mlang.SetLanguage(previous) })
	const name = "ApiBox 50% %s 中文"
	for _, tc := range []struct {
		language, hide, quit string
	}{
		{"en", "Hide " + name, "Quit " + name},
		{"zh-CN", "隐藏 " + name, "退出 " + name},
		{"ja", name + "を非表示", name + "を終了"},
		{"ko", name + " 가리기", name + " 종료"},
		{"de", name + " ausblenden", name + " beenden"},
		{"fr", "Masquer " + name, "Quitter " + name},
		{"ru", "Скрыть " + name, "Завершить " + name},
		{"ar", "إخفاء " + name, "إنهاء " + name},
		{"und", "Hide " + name, "Quit " + name},
	} {
		if err := mlang.SetLanguage(tc.language); err != nil {
			t.Fatal(err)
		}
		if hide, quit := fmt.Sprintf(HideApp(), name), fmt.Sprintf(QuitApp(), name); hide != tc.hide || quit != tc.quit {
			t.Fatalf("%s: 应用名未保留或词序错误：%q / %q", tc.language, hide, quit)
		}
	}
}
