package gotext

import (
	"bytes"
	"os"
	"testing"

	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/fontscan"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/golang-gui/goui/platform/typography"
	"github.com/golang-gui/goui/platform/typography/internal/fontlist"
	"github.com/golang-gui/goui/platform/typography/internal/typographytest"
)

func TestMain(m *testing.M) { os.Exit(typographytest.Main(m)) }

func newContext(t *testing.T) typography.Context {
	t.Helper()
	c, err := NewIsolatedContext()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Destroy)
	return c
}

func TestContracts(t *testing.T) {
	t.Run("FontStyles", func(t *testing.T) { typographytest.FontStyles(t, newContext(t)) })
	t.Run("RasterRegions", func(t *testing.T) { typographytest.RasterRegions(t, newContext(t)) })
	t.Run("Strikethrough", func(t *testing.T) { typographytest.Strikethrough(t, newContext(t), pointsToDIP, 0, nil) })
	t.Run("Tabs", func(t *testing.T) { typographytest.Tabs(t, newContext(t)) })
	t.Run("Placeholders", func(t *testing.T) { typographytest.Placeholders(t, newContext(t)) })
	t.Run("Diagnostics", func(t *testing.T) { typographytest.Diagnostics(t, NewIsolatedContext) })
}

func newLayout(t *testing.T, c typography.Context, text string, f typography.TextFormat, w float32) typography.TextLayout {
	t.Helper()
	l, err := c.NewTextLayout(text, f, w, 200)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.Destroy)
	return l
}

func TestFontRegistration(t *testing.T) {
	c := newContext(t)
	format := typography.TextFormat{Font: typography.FontInfo{Family: "Go", Weight: typography.FontWeightBold}}
	const text = "Width mW"
	old := newLayout(t, c, text, format, 300)
	file := typographytest.FontCollectionFile(t)
	for range 2 {
		if err := c.AddFont(file); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.AddFont(typographytest.InvalidFontFile(t)); err == nil {
		t.Fatal("注册损坏字体应失败")
	}
	// 注册前创建的布局在注册后才第一次测量，仍应使用原来的字体集合。
	width := func(l typography.TextLayout) float32 { w, _ := l.MeasureSize(); return w }
	before := width(old)
	if w := width(newLayout(t, c, text, format, 300)); w == before {
		t.Fatal("未使用新增的粗体")
	}
	if w := width(newLayout(t, newContext(t), text, format, 300)); w != before {
		t.Fatal("字体集合跨上下文污染")
	}
}

// 不依赖系统字体。将 Go Regular 的一个现有字形映射到“骨”，
// 让同一汉字同时被多个模拟区域字面覆盖。
type hanCmap struct{ font.Cmap }

func (m hanCmap) Lookup(r rune) (font.GID, bool) {
	if r == '骨' || r == '。' || r == '、' || r == '，' {
		r = 'A'
	}
	return m.Cmap.Lookup(r)
}
func (m hanCmap) RuneRanges(dst [][2]rune) [][2]rune {
	return append(dst, [2]rune{'A', 'Z'}, [2]rune{'、', '。'}, [2]rune{'骨', '骨'}, [2]rune{'，', '，'})
}

func newHanContext(t *testing.T, lang string) *context {
	t.Helper()
	// 使用无系统字体的集合，确保测试中的所有地区候选都来自固定字面。
	ctx, err := newCollectionContext("", fontlist.NormalizeLanguage(lang))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ctx.Destroy)
	c := ctx.(*context)
	for _, suffix := range []string{"JP", "SC", "TC", "HK", "KR"} {
		face, err := font.ParseTTF(bytes.NewReader(goregular.TTF))
		if err != nil {
			t.Fatal(err)
		}
		face.Cmap = hanCmap{face.Cmap}
		md := face.Describe()
		md.Family = "Noto Sans CJK " + suffix
		c.fonts.AddFace(face, fontscan.Location{File: suffix}, md)
	}
	return c
}

func TestRegionalHanFallback(t *testing.T) {
	check := func(l *layout, want string) {
		t.Helper()
		l.MeasureSize()
		if len(l.items) != 3 || l.items[0].face != l.fonts.builtin || l.items[2].face != l.fonts.builtin {
			t.Fatalf("汉字区域偏好污染了拉丁字母 %v", l.items)
		}
		if got := l.fonts.FontLocation(l.items[1].face.Font).File; got != want {
			t.Fatalf("%s 错误选择了 %s，期望 %s", l.lang, got, want)
		}
	}
	for _, tc := range []struct{ lang, want string }{{"zh-CN", "SC"}, {"ja", "JP"}, {"zh-Hant", "TC"}, {"zh-HK", "HK"}, {"ko", "KR"}, {"zh-Hans", "SC"}} {
		c := newHanContext(t, tc.lang)
		// Context 已建立，环境变化不能让新建布局改用另一套地区偏好。
		t.Setenv("LANGUAGE", "ja_JP")
		l := newLayout(t, c, "I骨I", typography.TextFormat{}, 240).(*layout)
		check(l, tc.want)
		// 中文标点即使被分到拉丁文字段，也要沿用本地化候选，不影响相邻字母。
		for _, text := range []string{"I。I", "I、I", "I，I"} {
			punct := newLayout(t, c, text, typography.TextFormat{}, 240).(*layout)
			check(punct, tc.want)
			punct.SetTextFont(1, 3, typography.FontInfo{Family: "Go", Fallback: "Noto Sans CJK HK"})
			check(punct, "HK")
		}
		l.SetTextFont(1, 3, typography.FontInfo{Family: "Go", Fallback: "Noto Sans CJK TC"})
		check(l, "TC")
	}
	c := newHanContext(t, "zh-CN")
	l := newLayout(t, c, "I骨I", typography.TextFormat{}, 240).(*layout)
	if err := c.SetFontFallback("Noto Sans CJK HK"); err != nil {
		t.Fatal(err)
	}
	check(l, "SC")
	check(newLayout(t, c, "I骨I", typography.TextFormat{}, 240).(*layout), "HK")
}

func isolateFontCache(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, key := range []string{"HOME", "XDG_CACHE_HOME", "LOCALAPPDATA"} {
		t.Setenv(key, dir)
	}
	return dir
}

func TestIsolatedContext(t *testing.T) {
	dir := isolateFontCache(t)
	for _, locale := range []string{"zh_CN.UTF-8", "ja_JP"} {
		t.Setenv("LANGUAGE", locale)
		c := newContext(t).(*context)
		if c.lang != "und" || c.cacheDir != "" || c.fonts.primary != "Go" {
			t.Fatalf("独立环境引入了系统设置 %q %q %q", c.lang, c.cacheDir, c.fonts.primary)
		}
		l := newLayout(t, c, "GOUI", typography.TextFormat{}, 100).(*layout)
		l.MeasureSize()
		if len(l.items) == 0 || l.items[0].face != c.fonts.builtin {
			t.Fatal("默认字面不是内嵌 Go Regular")
		}
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("独立环境产生了缓存 %v %v", entries, err)
	}
}

func TestSystemContextLanguage(t *testing.T) {
	isolateFontCache(t)
	for _, tc := range []struct{ tag, want string }{
		{"zh-Hant-HK", "zh-hk"}, {"ja-JP", "ja"}, {"und", "und"}, {"", "zh-cn"},
	} {
		t.Setenv("LANGUAGE", "zh_CN.UTF-8")
		c, err := NewSystemContext(tc.tag)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(c.Destroy)
		t.Setenv("LANGUAGE", "ko_KR")
		for range 2 {
			l := newLayout(t, c, "I骨", typography.TextFormat{}, 100).(*layout)
			if string(l.lang) != tc.want {
				t.Fatalf("语言 %q 得到 %q，期望 %q", tc.tag, l.lang, tc.want)
			}
		}
	}
}
