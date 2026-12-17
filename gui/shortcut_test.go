package gui

import (
	"fmt"
	"runtime"
	"testing"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/events"
)

func TestShortcutModalSuspendsOwnerText(t *testing.T) {
	editor, win, _ := newEditorFixture(t, "")
	probe := &shortcutIMEProbe{enabled: true}
	win.inputMethod = probe
	win.SetModalTarget(&shortcutModal{})
	if probe.enabled || probe.resets != 1 {
		t.Fatal("owner IME not suspended")
	}
	handled := false
	e := shortcutPress(events.KeyQ, 0)
	e.Handled = &handled
	_ = win.DispatchEvent(e)
	if !handled {
		t.Fatal("modal input allowed owner default")
	}
	win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "leak"})
	if editor.Model().Text() != "" {
		t.Fatal("modal input edited owner")
	}
	win.SetModalTarget(nil)
	if !probe.enabled {
		t.Fatal("IME not restored after modal closes")
	}
	win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "ok"})
	if editor.Model().Text() != "ok" {
		t.Fatal("owner text not restored")
	}
}

type shortcutIMEProbe struct {
	enabled bool
	resets  int
}

func (p *shortcutIMEProbe) SetClient(v *platform.InputMethodClient) { p.enabled = v != nil }
func (*shortcutIMEProbe) Show() error                               { return nil }
func (*shortcutIMEProbe) Hide() error                               { return nil }
func (*shortcutIMEProbe) Update(platform.InputMethodChanges)        {}
func (p *shortcutIMEProbe) SetCaretRect(geometry.Rectangle)         {}
func (p *shortcutIMEProbe) Reset()                                  { p.resets++ }
func (p *shortcutIMEProbe) Destroy()                                {}

func TestShortcutNativeDefaultAndTextPriority(t *testing.T) {
	for _, mods := range []events.Modifiers{0, events.ModifierOption, events.ModifierAltGraph, events.ModifierAltGraph | events.ModifierAlt, events.ModifierAltGraph | events.ModifierControl, events.ModifierControl | events.ModifierAlt} {
		editor, win, _ := newEditorFixture(t, "")
		gestureMods := KeyModifiers(0)
		if mods == events.ModifierOption {
			gestureMods = ModOption
		}
		if mods == events.ModifierAltGraph {
			gestureMods = ModAltGraph
		}
		if mods == events.ModifierAltGraph|events.ModifierAlt {
			gestureMods = ModAltGraph | ModAlt
		}
		if mods == events.ModifierAltGraph|events.ModifierControl {
			gestureMods = ModAltGraph | ModControl
		}
		if mods == events.ModifierControl|events.ModifierAlt {
			gestureMods = ModControl | ModAlt
		}
		s := NewShortcut(KeyGesture{Key: KeyQ, Modifiers: gestureMods})
		count := 0
		s.ConnectActivate(func() { count++ })
		win.Shortcuts().AddShortcut(s)
		handled := false
		e := shortcutPress(events.KeyQ, mods)
		e.Handled = &handled
		_ = win.DispatchEvent(e)
		if count != 0 || handled {
			t.Fatal("text input was consumed by a window shortcut")
		}
		win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "@"})
		if editor.Model().Text() != "@" {
			t.Fatal("native text was not committed")
		}
	}
	_, win, _ := newEditorFixture(t, "")
	count := 0
	s := NewShortcut(KeyGesture{Key: KeyQ})
	handled := false
	s.ConnectActivate(func() {
		if !handled {
			t.Error("native default not canceled before callback")
		}
		count++
	})
	win.Shortcuts().AddShortcut(s)
	win.Shortcuts().SetPhase(PhaseCapture)
	e := shortcutPress(events.KeyQ, 0)
	e.Handled = &handled
	_ = win.DispatchEvent(e)
	if !handled || count != 1 {
		t.Fatal("capture did not cancel native text default")
	}
	e.Repeat = true
	handled = false
	_ = win.DispatchEvent(e)
	if !handled || count != 1 {
		t.Fatal("suppressed repeat leaked to native text default")
	}
}

// 普通 Ctrl/Alt 组合继续冒泡给窗口命令；Linux 编辑目标取消其普通字符默认动作。
func TestShortcutCommandTextDefault(t *testing.T) {
	for _, tc := range []struct {
		name string
		key  events.Key
		mods events.Modifiers
		text string
	}{
		{"CtrlComma", events.KeyComma, events.ModifierControl, ","},
		{"Ctrl1", events.Key1, events.ModifierControl, "1"},
		{"Alt1", events.Key1, events.ModifierAlt, "1"},
		{"Alt2", events.Key2, events.ModifierAlt, "2"},
	} {
		for _, singleLine := range []bool{false, true} {
			for _, bound := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/singleLine=%t/bound=%t", tc.name, singleLine, bound), func(t *testing.T) {
					view, win, _ := newEditorFixture(t, "")
					editor := view.textEditor
					if singleLine {
						input := NewTextInput()
						win.SetWidget(input)
						input.Arrange(geometry.Rect(0, 0, 200, 32))
						win.SetFocusedWidget(input)
						editor = input.textEditor
					}
					calls := 0
					if bound {
						mods := ModControl
						if tc.mods == events.ModifierAlt {
							mods = ModAlt
						}
						shortcut := NewShortcut(KeyGesture{Key: Key(tc.key), Modifiers: mods})
						shortcut.ConnectActivate(func() { calls++ })
						win.Shortcuts().AddShortcut(shortcut)
					}
					handled := false
					key := events.KeyEvent{EventType: events.KeyDown, Key: tc.key, Modifiers: tc.mods, Handled: &handled}
					if err := win.DispatchEvent(key); err != nil {
						t.Fatal(err)
					}
					bindingMatches := bound && (runtime.GOOS != "darwin" && runtime.GOOS != "ios" || tc.mods == events.ModifierControl)
					wantHandled := runtime.GOOS == "linux" || bindingMatches
					if !handled {
						win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: tc.text})
					}
					wantCalls := 0
					if bindingMatches {
						wantCalls = 1
					}
					wantText := ""
					if !wantHandled {
						wantText = tc.text
					}
					if handled != wantHandled || calls != wantCalls || editor.model.Text() != wantText {
						t.Fatalf("命令与字符消费错误：handled=%t calls=%d text=%q；期望 %t/%d/%q", handled, calls, editor.model.Text(), wantHandled, wantCalls, wantText)
					}
					if bound && wantCalls == 1 {
						handled, key.Repeat = false, true
						_ = win.DispatchEvent(key)
						if !handled || calls != 1 {
							t.Fatal("被抑制的快捷键重复没有消费默认字符")
						}
					}
					// 真正的组合提交不根据此前修饰键状态过滤。
					win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "中", Composed: true})
					if editor.model.Text() != wantText+"中" {
						t.Fatal("命令默认动作取消污染了后续组合提交")
					}
				})
			}
		}
	}
}

func shortcutPress(key events.Key, mods events.Modifiers) events.KeyEvent {
	return events.KeyEvent{EventType: events.KeyDown, Key: key, Modifiers: mods}
}

func TestShortcutMatchingAndRepeat(t *testing.T) {
	w := testWindowWithSurface(&window{surfaceBase: surfaceBase{root: newTestWidget()}})
	s := NewShortcut(KeyGesture{Key: KeyS, Modifiers: ModPrimary})
	n := 0
	s.ConnectActivate(func() { n++ })
	w.Shortcuts().AddShortcut(s)
	w.Shortcuts().AddShortcut(s) // idempotent registration
	mods, _ := ModPrimary.Resolve()
	e := shortcutPress(events.KeyS, mods)
	_ = w.DispatchEvent(e)
	e.Repeat = true
	_ = w.DispatchEvent(e)
	if n != 1 {
		t.Fatalf("default repeats: %d", n)
	}
	s.SetAutoRepeat(true)
	_ = w.DispatchEvent(e)
	if n != 2 {
		t.Fatalf("enabled repeats: %d", n)
	}
	e.Modifiers |= events.ModifierShift
	_ = w.DispatchEvent(e)
	if n != 2 {
		t.Fatal("extra modifiers matched")
	}
	e.Modifiers = mods
	e.EventType = events.KeyUp
	_ = w.DispatchEvent(e)
	s.SetEnabled(false)
	e.EventType = events.KeyDown
	_ = w.DispatchEvent(e)
	if n != 2 {
		t.Fatal("disabled or key-up fired")
	}
	s.SetEnabled(true)
	w.Shortcuts().RemoveShortcut(s)
	_ = w.DispatchEvent(e)
	if n != 2 {
		t.Fatal("removed shortcut fired")
	}
	if (KeyGesture{Key: KeyUnknown}).Matches(shortcutPress(events.KeyUnknown, 0)) {
		t.Fatal("unknown key matched")
	}
	primary, _ := KeyPrimary.Resolve()
	if !(KeyGesture{Key: KeyPrimary}).Matches(shortcutPress(primary, mods)) {
		t.Fatal("modifier key could not match its own press")
	}
}

func TestShortcutModifierSidesRemainEquivalent(t *testing.T) {
	w := testWindowWithSurface(&window{surfaceBase: surfaceBase{root: newTestWidget()}})
	count := 0
	s := NewShortcut(KeyGesture{Key: KeyControl})
	s.ConnectActivate(func() { count++ })
	w.Shortcuts().AddShortcut(s)
	for _, location := range []events.KeyLocation{events.KeyLocationLeft, events.KeyLocationRight} {
		e := shortcutPress(events.KeyControl, events.ModifierControl)
		e.Location = location
		_ = w.DispatchEvent(e)
		e.EventType = events.KeyUp
		_ = w.DispatchEvent(e)
	}
	if count != 2 {
		t.Fatalf("side-neutral Control binding activated %d times, want 2", count)
	}
	// S has its own standard location; the held modifier's side must not be
	// inferred from it. The native aggregate bit survives the first release.
	w.Shortcuts().Clear()
	s = NewShortcut(KeyGesture{Key: KeyS, Modifiers: ModControl})
	s.ConnectActivate(func() { count++ })
	w.Shortcuts().AddShortcut(s)
	_ = w.DispatchEvent(shortcutPress(events.KeyS, events.ModifierControl))
	_ = w.DispatchEvent(shortcutPress(events.KeyS, 0))
	if count != 3 {
		t.Fatalf("aggregate Control+S matched incorrectly: count=%d", count)
	}
}

func TestShortcutPropagationPriority(t *testing.T) {
	root, child := newTestWidget(), newTestWidget()
	root.AddChild(child)
	w := testWindowWithSurface(&window{surfaceBase: surfaceBase{root: root, rootBase: rootBase{focusedWidget: child}}})
	local, parent := NewShortcutController(), NewShortcutController()
	child.AddEventController(local)
	root.AddEventController(parent)
	var got string
	add := func(c *ShortcutController, name string) *Shortcut {
		s := NewShortcut(KeyGesture{Key: KeyF5})
		s.ConnectActivate(func() { got = name })
		c.AddShortcut(s)
		return s
	}
	first := add(local, "local")
	second := add(local, "second")
	add(parent, "parent")
	add(w.Shortcuts(), "window")
	press := func(want string) {
		t.Helper()
		got = ""
		_ = w.DispatchEvent(shortcutPress(events.KeyF5, 0))
		if got != want {
			t.Fatalf("got %q want %q", got, want)
		}
	}
	press("local")
	first.SetEnabled(false)
	press("second")
	second.SetEnabled(false)
	press("parent")
	parent.SetPhase(PhaseTarget)
	press("window")
	w.Shortcuts().SetPhase(PhaseCapture)
	first.SetEnabled(true)
	press("window")
}

func TestShortcutEditorFirstAndCaptureOverride(t *testing.T) {
	editor, w, _ := newEditorFixture(t, "abc")
	n := 0
	s := NewShortcut(KeyGesture{Key: KeyA, Modifiers: ModPrimary})
	s.ConnectActivate(func() { n++ })
	w.Shortcuts().AddShortcut(s)
	editorKey(t, w, events.KeyA, textCommandModifier())
	if n != 0 || editor.Selection() != (TextSelection{Anchor: 0, Caret: 3}) {
		t.Fatal("window shortcut stole editor selection")
	}
	w.Shortcuts().SetPhase(PhaseCapture)
	editorKey(t, w, events.KeyA, textCommandModifier())
	if n != 1 {
		t.Fatal("explicit capture did not override")
	}
}

func TestShortcutLifetimeAndModal(t *testing.T) {
	w := testWindowWithSurface(&window{surfaceBase: surfaceBase{root: newTestWidget()}})
	s := NewShortcut(KeyGesture{Key: KeyF5})
	later := 0
	s.ConnectActivate(func() { w.Destroy() })
	s.ConnectActivate(func() { later++ })
	w.Shortcuts().AddShortcut(s)
	_ = w.DispatchEvent(shortcutPress(events.KeyF5, 0))
	if later != 0 {
		t.Fatal("callback continued after window destruction")
	}
	w.Shortcuts().AddShortcut(NewShortcut(KeyGesture{Key: KeyF5}))
	if len(w.Shortcuts().shortcuts) != 0 {
		t.Fatal("destroyed window accepted binding")
	}
	w = testWindowWithSurface(&window{surfaceBase: surfaceBase{root: newTestWidget()}})
	s = NewShortcut(KeyGesture{Key: KeyF5})
	s.ConnectActivate(func() { later++ })
	w.Shortcuts().AddShortcut(s)
	modal := &shortcutModal{}
	w.SetModalTarget(modal)
	_ = w.DispatchEvent(shortcutPress(events.KeyF5, 0))
	if modal.keys != 1 || later != 0 {
		t.Fatal("modal keyboard escaped to owner")
	}
}

type shortcutModal struct{ keys int }

func (m *shortcutModal) DispatchEvent(events.Event) error { m.keys++; return nil }
func (m *shortcutModal) RequestDismiss()                  {}

// --- 跨平台按键与修饰键解析 ---

func TestKeyResolve(t *testing.T) {
	for _, os := range []string{"windows", "linux", "darwin", "android", "ios"} {
		for key := KeyEscape; key <= KeyPrimary; key++ {
			want, valid := events.Key(key), true
			switch key {
			case KeyPrimary:
				want = events.KeyControl
				if os == "darwin" || os == "ios" {
					want = events.KeyCommand
				}
			case KeyAlt:
				if os == "darwin" || os == "ios" {
					want = events.KeyOption
				}
			case KeyWin:
				valid = os == "windows"
			case KeySuper:
				valid = os == "linux" || os == "android"
			case KeyAltGraph:
				valid = os == "linux"
			case KeyOption, KeyCommand:
				valid = os == "darwin" || os == "ios"
			}
			if !valid {
				want = events.KeyUnknown
			}
			if got, ok := key.resolve(os); got != want || ok != valid {
				t.Fatalf("%s key %d: (%v,%v), want (%v,%v)", os, key, got, ok, want, valid)
			}
			if os == runtime.GOOS {
				if got, ok := key.Resolve(); got != want || ok != valid {
					t.Fatalf("public Resolve(%d): %v %v", key, got, ok)
				}
			}
		}
		for _, key := range []Key{KeyUnknown, KeyPrimary + 1, ^Key(0)} {
			if got, ok := key.resolve(os); got != events.KeyUnknown || ok {
				t.Fatalf("invalid %d accepted", key)
			}
		}
	}
	if _, ok := KeyA.resolve("unsupported"); ok {
		t.Fatal("unknown platform accepted")
	}
}

func TestKeyModifiersResolve(t *testing.T) {
	// Enumerate every declaration, including combinations with unsupported
	// modifiers. Expected masks are explicit per-platform facts, not obtained
	// from the production resolver.
	for _, platform := range []struct {
		name    string
		mapping [9]events.Modifiers
	}{
		{"windows", [9]events.Modifiers{events.ModifierShift, events.ModifierControl, events.ModifierAlt, events.ModifierControl, events.ModifierWin, 0, 0, 0, 0}},
		{"linux", [9]events.Modifiers{events.ModifierShift, events.ModifierControl, events.ModifierAlt, events.ModifierControl, 0, events.ModifierSuper, 0, 0, events.ModifierAltGraph}},
		{"android", [9]events.Modifiers{events.ModifierShift, events.ModifierControl, events.ModifierAlt, events.ModifierControl, 0, events.ModifierSuper, 0, 0, 0}},
		{"ios", [9]events.Modifiers{events.ModifierShift, events.ModifierControl, events.ModifierOption, events.ModifierCommand, 0, 0, events.ModifierCommand, events.ModifierOption, 0}},
		{"darwin", [9]events.Modifiers{events.ModifierShift, events.ModifierControl, events.ModifierOption, events.ModifierCommand, 0, 0, events.ModifierCommand, events.ModifierOption, 0}},
	} {
		t.Run(platform.name, func(t *testing.T) {
			for mask := KeyModifiers(0); mask < 512; mask++ {
				var want events.Modifiers
				valid := true
				for bit, native := range platform.mapping {
					if mask&(1<<bit) != 0 {
						valid = valid && native != 0
						want |= native
					}
				}
				if !valid {
					want = 0
				}
				got, ok := mask.resolve(platform.name)
				if got != want || ok != valid {
					t.Fatalf("mask %#x: (%#x, %v), want (%#x, %v)", mask, got, ok, want, valid)
				}
				if platform.name == runtime.GOOS {
					actual, supported := mask.Resolve()
					if actual != want || supported != valid {
						t.Fatalf("public Resolve mask %#x: (%#x, %v), want (%#x, %v)", mask, actual, supported, want, valid)
					}
				}
			}
			for bit := 9; bit < 16; bit++ {
				if got, ok := (ModPrimary | 1<<bit).resolve(platform.name); got != 0 || ok {
					t.Fatalf("unknown bit %d accepted: (%#x, %v)", bit, got, ok)
				}
			}
		})
	}
	for _, mask := range []KeyModifiers{0, ModPrimary, ModShift} {
		if got, ok := mask.resolve("unsupported"); got != 0 || ok {
			t.Fatalf("unsupported platform accepted: (%#x, %v)", got, ok)
		}
	}
}

func TestMobileTextCommands(t *testing.T) {
	for _, tc := range []struct {
		os      string
		primary events.Modifiers
		name    string
	}{{"android", events.ModifierControl, "Ctrl+C"}, {"ios", events.ModifierCommand, "⌘C"}} {
		gesture := KeyGesture{Key: KeyC, Modifiers: ModPrimary}
		if got := gesture.displayText(tc.os); got != tc.name {
			t.Errorf("%s 快捷键显示 %q，期望 %q", tc.os, got, tc.name)
		}
		for _, shift := range []events.Modifiers{0, events.ModifierShift} {
			if textCommandFor(tc.os, shift) || textCommandFor("unsupported", shift) || !textCommandFor(tc.os, tc.primary|shift) || textCommandFor(tc.os, tc.primary|events.ModifierAlt) {
				t.Errorf("%s 修饰键 %#x 错误触发或遗漏编辑命令", tc.os, shift)
			}
		}
	}
}
