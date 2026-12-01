package gui

import (
	"errors"
	"image/color"
	"math"
	"runtime"
	"testing"
	"time"

	"github.com/golang-gui/goui/mlang"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/common"
)

type settingsTestSource struct {
	composited     bool
	compositionErr error
	scheme         ColorScheme
	accent         color.Color
	family         string
	language       string
	size           float32
	err            error
	familyErr      error
	sizeErr        error
	reads          int
}

func TestSettingsLanguageFallbackAndApplicationIndependence(t *testing.T) {
	previous := mlang.Language()
	t.Cleanup(func() { _ = mlang.SetLanguage(previous) })
	if err := mlang.SetLanguage("fr"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ native, want string }{
		{"zh-cn", "zh-CN"}, {"ja", "ja"}, {"ko-KR", "ko-KR"},
		{"", "en"}, {"und", "en"}, {"not a language", "en"},
	} {
		source := &settingsTestSource{language: tc.native}
		s := newSettings(source)
		if got := s.Language(); got != tc.want {
			t.Fatalf("%q: got %q, want %q", tc.native, got, tc.want)
		}
		changes := 0
		s.ConnectChanged(func() { changes++ })
		source.language = "ar"
		s.checkChanged()
		if changes != 1 || s.Language() != "ar" {
			t.Fatal("language-only change was not published")
		}
		source.err = errors.New("language unavailable")
		s.checkChanged()
		if changes != 2 || s.Language() != "en" {
			t.Fatal("language query failure did not fall back")
		}
		if mlang.Language() != "fr" {
			t.Fatal("system snapshot overwrote application language")
		}
	}
}

func (s *settingsTestSource) Composited() (bool, error) {
	s.reads++
	return s.composited, s.compositionErr
}

// 合成能力遵守快照契约：getter 不查询，发布完整快照后才发出唯一变化信号。
func TestSettingsCompositedSnapshotAndFallback(t *testing.T) {
	if newSettings(nil).Composited() {
		t.Fatal("没有平台设置时应保守为 false")
	}
	source := &settingsTestSource{composited: true, family: "System", size: 14}
	s := newSettings(source)
	if !s.Composited() {
		t.Fatal("初始快照丢失合成能力")
	}
	changes := 0
	var want bool
	s.ConnectChanged(func() {
		changes++
		if s.Composited() != want || s.FontFamily() != "System" {
			t.Fatal("通知看到部分更新或合成查询失败污染其他设置")
		}
	})
	for _, tc := range []struct {
		value bool
		err   error
		want  bool
	}{
		{false, nil, false}, {false, nil, false}, {true, nil, true},
		{true, errors.New("composition unavailable"), false},
		{true, errors.New("composition still unavailable"), false}, {true, nil, true},
	} {
		before, reads, previous := changes, source.reads, s.Composited()
		source.composited, source.compositionErr, want = tc.value, tc.err, tc.want
		for range 10 {
			if s.Composited() != previous {
				t.Fatal("getter 绕过了快照")
			}
		}
		if changes != before || source.reads != reads {
			t.Fatal("getter 触发原生查询或通知")
		}
		s.checkChanged()
		if s.Composited() != want {
			t.Fatal("检查未更新快照")
		}
		if previous != want {
			before++
		}
		if changes != before {
			t.Fatalf("变化通知次数错误：%d，预期 %d", changes, before)
		}
	}
}

func (s *settingsTestSource) Language() (string, error) {
	s.reads++
	return s.language, s.err
}

func (s *settingsTestSource) ColorScheme() (ColorScheme, error) {
	s.reads++
	return s.scheme, s.err
}
func (s *settingsTestSource) AccentColor() (color.Color, error) {
	s.reads++
	return s.accent, s.err
}
func (s *settingsTestSource) FontFamily() (string, error) {
	s.reads++
	return s.family, errors.Join(s.err, s.familyErr)
}
func (s *settingsTestSource) FontSize() (float32, error) {
	s.reads++
	return s.size, errors.Join(s.err, s.sizeErr)
}

func TestSettingsFontChangesAndIndependentFallback(t *testing.T) {
	source := &settingsTestSource{family: "Native Body", size: 17}
	s := newSettings(source)
	changes := 0
	s.ConnectChanged(func() { changes++ })
	for i, tc := range []struct {
		family, wantFamily string
		size, wantSize     float32
		familyErr, sizeErr error
	}{
		{"Native Body", "Native Body", 23, 23, nil, nil},
		{"Other Native Body", "Other Native Body", 23, 23, nil, nil},
		{"Other Native Body", "", 23, 23, common.ErrSettingUnsupported, nil},
		{"Native Body", "Native Body", 0, 14, nil, errors.New("size unavailable")},
		{"Native Body", "Native Body", 17, 17, nil, nil},
	} {
		source.family, source.size = tc.family, tc.size
		source.familyErr, source.sizeErr = tc.familyErr, tc.sizeErr
		reads := source.reads
		s.checkChanged()
		if s.FontFamily() != tc.wantFamily || s.FontSize() != tc.wantSize || changes != i+1 || source.reads != reads+6 {
			t.Fatalf("字体快照/独立兜底错误：%+v，通知 %d", s.current, changes)
		}
		s.checkChanged()
		if changes != i+1 {
			t.Fatal("相同字体快照重复通知")
		}
	}
}

func TestSettingsInitialSnapshotAndFirstChange(t *testing.T) {
	accent := &color.NRGBA{R: 20, G: 40, B: 60, A: 128}
	source := &settingsTestSource{scheme: ColorSchemeDark, accent: accent, family: "First", size: 16, language: "zh-CN"}
	s := newSettings(source)
	initial := s.current
	if source.reads != 6 || s.ColorScheme() != ColorSchemeDark || s.FontFamily() != "First" || s.FontSize() != 16 || s.Language() != "zh-CN" {
		t.Fatalf("initial settings missing: %+v, reads=%d", initial, source.reads)
	}
	if initial.accent != color.RGBA64Model.Convert(accent) {
		t.Fatal("accent precision or premultiplication changed")
	}
	changes := 0
	h := s.ConnectChanged(func() {
		changes++
		if s.ColorScheme() != ColorSchemeLight || s.FontFamily() != "Second" || s.FontSize() != 18 ||
			s.AccentColor() != color.RGBA64Model.Convert(accent) || s.Language() != "ja" {
			t.Fatal("listener saw a partial/stale snapshot")
		}
	})
	defer h.Disconnect()
	if changes != 0 {
		t.Fatal("connecting emitted an initial change")
	}
	source.scheme, source.family, source.size = ColorSchemeLight, "Second", 18
	source.language = "ja"
	accent.R = 200
	for range 10 {
		if s.ColorScheme() != initial.scheme || s.AccentColor() != initial.accent ||
			s.FontFamily() != initial.family || s.FontSize() != initial.size || s.Language() != initial.language {
			t.Fatal("getter queried native state or retained mutable platform color")
		}
	}
	if source.reads != 6 {
		t.Fatal("getters performed native queries")
	}
	s.checkChanged()
	if changes != 1 || source.reads != 12 {
		t.Fatalf("first poll lost the change: changes=%d reads=%d", changes, source.reads)
	}
	// Equal colors with a different concrete Go type do not cause a notification.
	source.accent = color.RGBA64Model.Convert(accent)
	s.checkChanged()
	if changes != 1 {
		t.Fatal("unchanged resolved values emitted another change")
	}
}

func TestSettingsFallbackSnapshot(t *testing.T) {
	want := newSettings(nil).current
	for _, size := range []float32{0, -1, float32(math.NaN()), float32(math.Inf(1))} {
		source := &settingsTestSource{scheme: ColorScheme(99), size: size}
		s := newSettings(source)
		if s.current != want {
			t.Fatalf("invalid values did not fall back: %+v", s.current)
		}
		changes := 0
		s.ConnectChanged(func() { changes++ })
		s.checkChanged()
		if changes != 0 {
			t.Fatal("invalid native values caused repeated changes")
		}
	}
	source := &settingsTestSource{scheme: ColorSchemeDark, accent: color.Black, family: "System", size: 20}
	s := newSettings(source)
	changes := 0
	s.ConnectChanged(func() { changes++ })
	source.err = errors.New("native setting unavailable")
	s.checkChanged()
	if s.current != want || changes != 1 {
		t.Fatal("native errors did not publish resolved fallback values")
	}
	s.checkChanged()
	if changes != 1 {
		t.Fatal("persistent native errors emitted repeatedly")
	}
	source.err = nil
	s.checkChanged()
	if s.FontFamily() != "System" || changes != 2 {
		t.Fatal("native recovery was not reported")
	}
}

type settingsTestLoop struct {
	platform.EventLoop
	posts chan func()
	run   func()
}

func (l *settingsTestLoop) Post(fn func()) { l.posts <- fn }
func (l *settingsTestLoop) Run()           { l.run() }

func TestSettingsWatchBelongsToApplicationRun(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	source := &settingsTestSource{family: "Initial", size: 14}
	s := newSettings(source)
	loop := &settingsTestLoop{posts: make(chan func(), 4)}
	var pending func()
	loop.run = func() {
		(<-loop.posts)() // 激活在 UI 线程启动原生设置轮询。
		select {
		case pending = <-loop.posts:
		case <-time.After(5 * time.Second):
			t.Fatal("Run did not start settings polling")
		}
		if source.reads != 6 {
			t.Fatal("timer queried native settings outside the event loop")
		}
		// Return with this task still queued, as a native loop can do on quit.
	}
	a := &application{settings: s, loop: loop, timers: newTimerScheduler(loop.Post, time.Now), servicesReady: true}
	loop.Post(a.activate)
	if err := a.Run(); err != nil {
		t.Fatal(err)
	}
	source.family = "Changed after exit"
	pending()
	if source.reads != 6 || s.FontFamily() != "Initial" {
		t.Fatal("stale poll queried native resources after Run returned")
	}
	// No-platform fallback needs neither a timer nor a usable event loop.
	stop := newSettings(nil).watch(nil)
	stop()
}

// 移动来源可以只提供语言、明暗和合成，其他字段失败不得遮蔽这些值。
type partialSettingsSource struct{ settingsTestSource }

func (*partialSettingsSource) FontFamily() (string, error) { return "", errors.New("font unavailable") }
func (*partialSettingsSource) FontSize() (float32, error)  { return 0, errors.New("font unavailable") }
func (*partialSettingsSource) AccentColor() (color.Color, error) {
	return nil, errors.New("accent unavailable")
}

func TestSettingsPartialSourceKeepsLanguageAndAppearance(t *testing.T) {
	source := &partialSettingsSource{settingsTestSource: settingsTestSource{language: "fr-CA", scheme: ColorSchemeDark, composited: true}}
	s := newSettings(source)
	check := func(language string, scheme ColorScheme) {
		t.Helper()
		if s.Language() != language || s.ColorScheme() != scheme || !s.Composited() || s.FontFamily() != "" || s.FontSize() != 14 || s.AccentColor() != color.RGBA64Model.Convert(defaultAccentColor) {
			t.Fatal("部分来源失败污染了语言/外观或没有按字段兜底")
		}
	}
	check("fr-CA", ColorSchemeDark)
	notifications := 0
	s.ConnectChanged(func() { notifications++; check("de-DE", ColorSchemeLight) })
	source.language, source.scheme = "de-DE", ColorSchemeLight
	s.checkChanged()
	s.checkChanged()
	if notifications != 1 {
		t.Fatal("完整快照应只发一次变化通知")
	}
}
