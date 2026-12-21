package gui

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"math"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/golang-gui/goui/core/colors"
	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui/textedit"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/mlang"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/graphics/software"
	"github.com/golang-gui/goui/platform/typography"
	"github.com/golang-gui/goui/style"
)

// Shared editing, selection, menu, history and input behavior.

func TestTextEditorDisabledPreservesContentAndRejectsLateInput(t *testing.T) {
	editor, win, _ := newEditorFixture(t, "abc")
	editor.SetSelection(TextSelection{Anchor: 1, Caret: 2})
	selection := editor.Selection()
	clip := &editorClipboard{}
	App.(*application).clipboard = clip
	editor.paste()
	if clip.pending == nil {
		t.Fatal("paste did not request clipboard")
	}
	editor.onPreedit("候选", 1)
	if editor.preedit == nil {
		t.Fatal("preedit setup failed")
	}
	editor.SetEnabled(false)
	if editor.Model().Text() != "abc" || editor.Selection() != selection || editor.preedit != nil || win.FocusedWidget() != nil || editor.inputMethodContext() != nil {
		t.Fatal("disable changed content or retained active editing")
	}
	editor.onCommit(InputMethodCommitRequest{Text: "late"})
	editor.onPreedit("late", 0)
	if editor.Model().Text() != "abc" || editor.preedit != nil || editor.canEditCommand(textSelectAll) {
		t.Fatal("disabled editor accepted native input or menu command")
	}
	editor.SetEnabled(true)
	clip.pending("stale", nil)
	if editor.Model().Text() != "abc" || win.FocusedWidget() != nil {
		t.Fatal("reenable accepted old paste or stole focus")
	}
	editor.SetReadOnly(true)
	if !win.SetFocusedWidget(editor) || !editor.canEditCommand(textSelectAll) {
		t.Fatal("read-only was confused with disabled")
	}
	editor.SetEnabled(false)
	editor.Model().SetText("programmatic")
	if editor.Model().Text() != "programmatic" || editor.Snapshot().Enabled {
		t.Fatal("disabled editor rejected programmatic synchronization")
	}
}

func TestTextEditorDisableDuringSelectionNormalizationStopsCommit(t *testing.T) {
	for _, reenable := range []bool{false, true} {
		t.Run(fmt.Sprintf("reenable=%t", reenable), func(t *testing.T) {
			editor, _, _ := newEditorFixture(t, "e\u0301x")
			// A changed shaping boundary can leave a rune-aligned selection
			// inside a cluster until the next editing command normalizes it.
			paragraph := editor.paragraph(0)
			metrics := paragraph.layout.(*testTextLayout)
			metrics.clusters = []typography.TextCluster{
				{Start: 0, Length: 3, Width: 10, Height: 20},
				{Start: 3, Length: 1, X: 10, Width: 10, Height: 20},
			}
			paragraph.geometryValid = false
			paragraph.measured = false // invalidate cached native metrics too
			editor.selection = TextSelection{Anchor: 1, Caret: 1}
			normalizations := 0
			editor.ConnectSelection(func(TextSelection) {
				normalizations++
				editor.SetEnabled(false)
				if reenable {
					editor.SetEnabled(true)
				}
			})
			editor.onCommit(InputMethodCommitRequest{Text: "late"})
			if normalizations != 1 || editor.Model().Text() != "e\u0301x" {
				t.Fatal("commit continued after selection callback disabled the editor")
			}
		})
	}
}

type editorResetIM struct {
	InputMethodContext
	onReset func()
}

func (c *editorResetIM) Reset() { c.onReset() }

func TestTextEditorDisabledResetStopsAfterIMEReentry(t *testing.T) {
	editor, win, _ := newEditorFixture(t, "abc")
	win.SetFocusedWidget(nil) // Exercise the controller cleanup, not focus exit.
	editor.onPreedit("候选", 1)
	resets := 0
	editor.im = &editorResetIM{InputMethodContext: editor.im, onReset: func() {
		resets++
		editor.SetEnabled(true)
		// A synchronous callback owns the new state. Stale cleanup must not
		// restart its caret or break the new editing session's undo group.
		editor.caretVisible = false
	}}
	editor.SetEnabled(false)
	if resets != 1 || !IsEnabled(editor) || editor.preedit != nil || editor.caretVisible {
		t.Fatal("disabled-input cleanup continued after IME callback reenabling")
	}
}

func textCommandModifier() events.Modifiers {
	if runtime.GOOS == "darwin" || runtime.GOOS == "ios" {
		return events.ModifierCommand
	}
	return events.ModifierControl
}

func TestTextEditorCommandModifierIsNotSuper(t *testing.T) {
	for _, modifier := range []events.Modifiers{events.ModifierControl, events.ModifierCommand, events.ModifierSuper, events.ModifierWin, events.ModifierOption, textCommandModifier() | events.ModifierOption, textCommandModifier() | events.ModifierAlt} {
		editor, win, _ := newEditorFixture(t, "abc")
		editorKey(t, win, events.KeyA, modifier)
		want := TextSelection{}
		if modifier == textCommandModifier() {
			want = TextSelection{Anchor: 0, Caret: 3}
		}
		if editor.Selection() != want {
			t.Fatalf("modifier %v: selection %+v, want %+v", modifier, editor.Selection(), want)
		}
	}
}

func TestTextEditorCommandRejectsExtraModifiers(t *testing.T) {
	for _, extra := range []events.Modifiers{events.ModifierAltGraph, events.ModifierWin, events.ModifierSuper, 1 << 15} {
		event := events.KeyEvent{EventType: events.KeyDown, Key: events.KeyA, Modifiers: textCommandModifier() | extra}
		if textCommand(event.Modifiers) || cancelsTextPreedit(event) {
			t.Fatalf("extra modifier %v interpreted as editing command", extra)
		}
		editor, win, _ := newEditorFixture(t, "abc")
		editorKey(t, win, event.Key, event.Modifiers)
		if editor.Selection() != (TextSelection{}) {
			t.Fatal("extra modifier unexpectedly selected all text")
		}
		if (KeyGesture{Key: KeyA, Modifiers: ModPrimary}).Matches(event) {
			t.Fatal("extra modifier unexpectedly matched shortcut")
		}
	}
}

// Context menus use the real dispatcher, PopoverMenu and menu row controllers;
// only the native surface, typography and clipboard are replaced (no desktop).
func newEditorMenuFixture(t *testing.T, singleLine bool) (*textEditor, *window, *placementPlatform, *editorClipboard) {
	t.Helper()
	view, win, _ := newEditorFixture(t, "abcdef")
	editor := view.textEditor
	if singleLine {
		input := NewTextInput()
		input.SetText("abcdef")
		win.SetWidget(input)
		input.Arrange(geometry.Rect(0, 0, 209, 32))
		win.SetFocusedWidget(input)
		editor = input.textEditor
	}
	clip := &editorClipboard{}
	plat := &placementPlatform{syncSize: true}
	App.(*application).platform = plat
	App.(*application).clipboard = clip
	win.platformWindow = &placementWindow{area: geometry.Rect(0, 0, 800, 600)}
	return editor, win, plat, clip
}

func editorMenuOpen(t *testing.T, editor *textEditor, win *window) *PopoverMenu {
	t.Helper()
	editorKey(t, win, events.KeyF10, events.ModifierShift)
	if editor.contextMenu == nil || !editor.contextMenu.popup.Visible() {
		t.Fatal("Shift+F10 did not open the context menu")
	}
	pm := editor.contextMenu.popup
	settlePlacement(t, testSharedCore(pm.popover))
	return pm
}

func editorMenuClick(t *testing.T, pm *PopoverMenu, label string) {
	t.Helper()
	p := testSharedCore(pm.popover)
	settlePlacement(t, p)
	for _, widget := range pm.content.list.items {
		row := widget.(*menuItemRow)
		if row.mi.Label() != label {
			continue
		}
		pos := absOrigin(row)
		pos.X += row.Rect().Width / 2
		pos.Y += row.Rect().Height / 2
		for _, kind := range []events.EventType{events.PointerDown, events.PointerUp} {
			if err := p.DispatchEvent(events.PointerEvent{EventType: kind, Position: pos, Button: events.PointerButtonLeft}); err != nil {
				t.Fatal(err)
			}
		}
		return
	}
	t.Fatalf("menu item %q is not visible", label)
}

func TestTextEditorContextMenuCommands(t *testing.T) {
	for _, host := range []string{"window", "native-popover", "overlay-popover"} {
		for _, singleLine := range []bool{false, true} {
			for _, command := range []string{"Undo", "Redo", "Cut", "Copy", "Paste", "Delete", "Select All"} {
				t.Run(fmt.Sprintf("%s/single=%t/%s", host, singleLine, command), func(t *testing.T) {
					editor, win, _, clip := newEditorMenuFixture(t, singleLine)
					var parent *popover
					var expectedModal ModalTarget
					var focusHost EventTarget = win
					if host != "window" {
						win.width, win.height, win.pixelWidth, win.pixelHeight = 800, 600, 800, 600
						win.surface, win.painter = win.platformWindow, &recordingPainterBackend{}
						anchor := NewButton()
						win.SetWidget(anchor)
						anchor.Arrange(geometry.Rect(20, 20, 40, 30))
						mode := PopoverPresentationNative
						if host == "overlay-popover" {
							mode = PopoverPresentationOverlay
						}
						parent = NewPopover(anchor, &PopoverOptions{Presentation: mode}).(*popover)
						t.Cleanup(parent.Destroy)
						parent.SetModal(true)
						parent.SetWidget(editor.owner)
						if err := parent.Show(); err != nil {
							t.Fatal(err)
						}
						if !parent.SetFocusedWidget(editor.owner) {
							t.Fatal("父 Popover 无法聚焦编辑器")
						}
						focusHost, expectedModal = parent, parent
					}
					editor.setSelectionValue(TextSelection{Anchor: 1, Caret: 4})
					if command == "Undo" || command == "Redo" {
						editor.im.emitCommit(InputMethodCommitRequest{Text: "XY"})
						if command == "Redo" {
							editorKey(t, win, events.KeyZ, textCommandModifier())
						}
					}
					pm := editorMenuOpen(t, editor, win)
					if clip.pending != nil {
						t.Fatal("opening a context menu read clipboard text")
					}
					editorMenuClick(t, pm, command)
					if pm.Visible() || win.modalTarget != expectedModal || focusHost.FocusedWidget() != editor.owner || parent != nil && !parent.Visible() {
						t.Fatal("activation did not dismiss modal menu and retain editor focus")
					}
					want := "abcdef"
					switch command {
					case "Cut", "Delete":
						want = "aef"
					case "Redo":
						want = "aXYef"
					case "Paste":
						if clip.pending == nil {
							t.Fatal("paste did not request clipboard")
						}
						clip.pending("X\nY", nil)
						want = "aX\nYef"
						if singleLine {
							want = "aX Yef"
						}
					}
					if got := editor.model.Text(); got != want {
						t.Fatalf("text=%q, want %q", got, want)
					}
					if (command == "Cut" || command == "Copy") && clip.text != "bcd" {
						t.Fatalf("clipboard=%q, want bcd", clip.text)
					}
					if command == "Select All" && editor.selection != (TextSelection{Anchor: 0, Caret: 6}) {
						t.Fatal("menu did not select all")
					}
					if command == "Cut" || command == "Delete" || command == "Paste" {
						editorKey(t, win, events.KeyZ, textCommandModifier())
						if editor.model.Text() != "abcdef" || editor.selection != (TextSelection{Anchor: 1, Caret: 4}) {
							t.Fatal("menu operation was not one undoable edit with selection restore")
						}
					}
				})
			}
		}
	}
}

func TestTextEditorContextMenuLanguageAndLifecycle(t *testing.T) {
	previous := mlang.Language()
	t.Cleanup(func() { _ = mlang.SetLanguage(previous) })
	_ = mlang.SetLanguage("en")
	editor, win, _, clip := newEditorMenuFixture(t, false)
	editor.setSelectionValue(TextSelection{Anchor: 1, Caret: 4})
	pm := editorMenuOpen(t, editor, win)
	copyItem := editor.contextMenu.items[textCopy]
	model := pm.Menu()
	for _, tc := range []struct{ tag, copy string }{
		{"zh-CN", "复制"}, {"ja", "コピー"}, {"ko", "복사"}, {"de", "Kopieren"},
		{"fr", "Copier"}, {"ru", "Копировать"}, {"ar", "نسخ"},
	} {
		if err := mlang.SetLanguage(tc.tag); err != nil {
			t.Fatal(err)
		}
		settlePlacement(t, testSharedCore(pm.popover))
		if !pm.Visible() || pm.Menu() != model || editor.contextMenu.items[textCopy] != copyItem ||
			copyItem.Label() != tc.copy || editor.selection != (TextSelection{Anchor: 1, Caret: 4}) || editor.model.Text() != "abcdef" {
			t.Fatalf("%s: translation recreated menu or changed editor state", tc.tag)
		}
	}
	editorMenuClick(t, pm, "نسخ") // normal pointer dispatch still executes Copy
	if clip.text != "bcd" || pm.Visible() || win.FocusedWidget() != editor.owner {
		t.Fatal("translated item lost command or focus semantics")
	}
	owner := editor.owner
	win.SetWidget(nil)
	if editor.contextMenu.language != nil {
		t.Fatal("unmount retained the language connection")
	}
	_ = mlang.SetLanguage("ja")
	if copyItem.Label() != "نسخ" {
		t.Fatal("unmounted editor reacted to a language change")
	}
	win.SetWidget(owner)
	owner.Arrange(geometry.Rect(0, 0, 209, 108))
	win.SetFocusedWidget(owner)
	pm = editorMenuOpen(t, editor, win)
	if editor.contextMenu.language == nil || editor.contextMenu.items[textCopy].Label() != "コピー" {
		t.Fatal("remount did not reconnect or read the current language")
	}
	_ = mlang.SetLanguage("zh-CN")
	if !pm.Visible() || editor.contextMenu.items[textCopy].Label() != "复制" {
		t.Fatal("remounted menu did not translate live")
	}
}

func TestTextEditorContextMenuPointerAndDismiss(t *testing.T) {
	editor, win, plat, _ := newEditorMenuFixture(t, false)
	editor.setSelectionValue(TextSelection{Anchor: 4, Caret: 1})
	rightClick := func(x float32) {
		t.Helper()
		// Windows requests on release; other platforms request on press.
		// Dispatch the complete click rather than assuming either timing.
		for _, kind := range []events.EventType{events.PointerDown, events.PointerUp} {
			if err := win.DispatchEvent(events.PointerEvent{EventType: kind, Button: events.PointerButtonRight, Position: geometry.Point{X: x, Y: 12}}); err != nil {
				t.Fatal(err)
			}
		}
	}
	rightClick(24) // Fixed fixture cells: padding 4 + two cells, inside [1,4).
	if editor.contextMenu == nil || !editor.contextMenu.popup.Visible() || editor.selection != (TextSelection{Anchor: 4, Caret: 1}) {
		t.Fatal("right click lost the existing reversed selection")
	}
	pm := editor.contextMenu.popup
	if pm.popover.Offset() != (geometry.Point{X: 24, Y: 12}) || editor.input.CapturingPointer() {
		t.Fatal("wrong local popup origin or retained selection drag")
	}
	editorKey(t, win, events.KeyEscape, 0)
	if pm.Visible() || editor.selection != (TextSelection{Anchor: 4, Caret: 1}) || win.modalTarget != nil {
		t.Fatal("Escape changed selection or retained modal menu")
	}
	rightClick(42) // Last selected cell's trailing half maps to caret offset 4.
	if editor.selection != (TextSelection{Anchor: 4, Caret: 1}) {
		t.Fatal("nearest-caret rounding discarded a visually hit selection")
	}
	editorKey(t, win, events.KeyEscape, 0)
	rightClick(54)
	if editor.selection != (TextSelection{Anchor: 4, Caret: 1}) || !pm.Visible() || len(plat.natives) != 1 {
		t.Fatal("选区外右键没有保留原选区或复用菜单")
	}
	// The first outside click only dismisses; it does not move the caret.
	win.DispatchEvent(events.PointerEvent{EventType: events.PointerDown, Button: events.PointerButtonLeft, Position: geometry.Point{X: 4, Y: 12}})
	if pm.Visible() || editor.selection != (TextSelection{Anchor: 4, Caret: 1}) {
		t.Fatal("outside click leaked into editor")
	}
	// 无选区时仍在右键位置定位，保留粘贴的插入位置语义。
	editor.setSelectionValue(TextSelection{Anchor: 1, Caret: 1})
	rightClick(54)
	if editor.selection != (TextSelection{Anchor: 5, Caret: 5}) || !pm.Visible() || editor.contextMenu.items[textCopy].Enabled() {
		t.Fatal("无选区右键未定位光标，或错误启用复制")
	}
	editorKey(t, win, events.KeyEscape, 0)
	// Shift+F10 preserves the selection and anchors at the caret bottom.
	editor.setSelectionValue(TextSelection{Anchor: 1, Caret: 3})
	editorMenuOpen(t, editor, win)
	if pm.popover.Offset() != (geometry.Point{X: 34, Y: 24}) || editor.selection != (TextSelection{Anchor: 1, Caret: 3}) {
		t.Fatalf("keyboard popup moved selection or used wrong caret: %v", pm.popover.Offset())
	}
	win.DispatchEvent(events.FocusEvent{Focused: false})
	if pm.Visible() || win.modalTarget != nil {
		t.Fatal("window focus loss retained menu")
	}
}

// 使用正常拖选与完整次键序列，不等待时间窗口。覆盖末端精确命中、微移、
// 选区外文字和顶部留白；菜单复制应保留方向、快照与正文，且不产生选择通知。
func TestTextEditorContextMenuPreservesDraggedSelection(t *testing.T) {
	for _, singleLine := range []bool{false, true} {
		for _, reverse := range []bool{false, true} {
			for _, tc := range []struct {
				name  string
				point geometry.Point
			}{
				{"inside", geometry.Point{X: 24, Y: 12}},
				{"leading-edge", geometry.Point{X: 14, Y: 12}},
				{"trailing-edge", geometry.Point{X: 44, Y: 12}},
				{"trailing-drift", geometry.Point{X: 45, Y: 12}},
				{"other-text", geometry.Point{X: 54, Y: 12}},
				{"empty-area", geometry.Point{X: 180, Y: 12}},
				{"top-padding", geometry.Point{X: 24, Y: 1}},
			} {
				t.Run(fmt.Sprintf("single=%t/reverse=%t/%s", singleLine, reverse, tc.name), func(t *testing.T) {
					editor, win, _, clip := newEditorMenuFixture(t, singleLine)
					anchor, caret := editor.padding.Left+10, editor.padding.Left+40
					point := tc.point
					point.X += editor.padding.Left - 4
					want := TextSelection{Anchor: 1, Caret: 4}
					if reverse {
						anchor, caret = caret, anchor
						want = TextSelection{Anchor: 4, Caret: 1}
					}
					for _, event := range []events.PointerEvent{
						{EventType: events.PointerDown, Button: events.PointerButtonLeft, Position: geometry.Point{X: anchor, Y: 12}},
						{EventType: events.PointerMove, Buttons: events.PointerButtonLeftDown, Position: geometry.Point{X: caret, Y: 12}},
						{EventType: events.PointerUp, Button: events.PointerButtonLeft, Position: geometry.Point{X: caret, Y: 12}},
					} {
						if err := win.DispatchEvent(event); err != nil {
							t.Fatal(err)
						}
					}
					if editor.selection != want || editor.input.CapturingPointer() {
						t.Fatalf("拖选前置条件错误：%+v，预期 %+v", editor.selection, want)
					}
					changes := 0
					editor.connectSelection(func(TextSelection) { changes++ })
					for _, kind := range []events.EventType{events.PointerDown, events.PointerUp} {
						if err := win.DispatchEvent(events.PointerEvent{EventType: kind, Button: events.PointerButtonRight, Position: point}); err != nil {
							t.Fatal(err)
						}
						if editor.selection != want || changes != 0 {
							t.Fatal("次键按下或抬起改变了已拖选的范围", editor.selection, changes)
						}
					}
					menu := editor.contextMenu
					if menu == nil || !menu.popup.Visible() || !menu.items[textCopy].Enabled() || menu.popup.popover.Offset() != point {
						t.Fatal("菜单未按次键位置打开或复制被禁用")
					}
					info := editor.owner.Snapshot()
					if info.TextEditing == nil || info.TextEditing.Selection != want {
						t.Fatal("快照没有保留拖选范围")
					}
					editorMenuClick(t, menu.popup, menu.items[textCopy].Label())
					if clip.text != "bcd" || clip.pending != nil || editor.model.Text() != "abcdef" || editor.selection != want || changes != 0 || menu.popup.Visible() {
						t.Fatal("菜单复制未精确复制原选区，或产生了编辑/选择副作用", clip.text, editor.selection, changes)
					}
				})
			}
		}
	}
}

// 保留原有无选区右键定位：随后执行菜单粘贴，应插入右键位置而非旧光标。
func TestTextEditorContextMenuEmptySelectionUsesPointerPosition(t *testing.T) {
	for _, singleLine := range []bool{false, true} {
		t.Run(fmt.Sprintf("single=%t", singleLine), func(t *testing.T) {
			editor, win, _, clip := newEditorMenuFixture(t, singleLine)
			editor.setSelectionValue(TextSelection{Anchor: 1, Caret: 1})
			point := geometry.Point{X: editor.padding.Left + 50, Y: 12}
			for _, kind := range []events.EventType{events.PointerDown, events.PointerUp} {
				if err := win.DispatchEvent(events.PointerEvent{EventType: kind, Button: events.PointerButtonRight, Position: point}); err != nil {
					t.Fatal(err)
				}
			}
			menu := editor.contextMenu
			if editor.selection != (TextSelection{Anchor: 5, Caret: 5}) || menu == nil || !menu.popup.Visible() || menu.items[textCopy].Enabled() {
				t.Fatal("无选区右键没有在指定位置打开菜单或复制状态错误")
			}
			editorMenuClick(t, menu.popup, menu.items[textPaste].Label())
			if clip.pending == nil {
				t.Fatal("菜单粘贴没有请求剪贴板")
			}
			clip.pending("+", nil)
			if editor.model.Text() != "abcde+f" || editor.selection != (TextSelection{Anchor: 6, Caret: 6}) {
				t.Fatal("粘贴没有使用右键定位的插入点", editor.model.Text(), editor.selection)
			}
		})
	}
}

func TestTextEditorContextMenuScrolledPosition(t *testing.T) {
	editor, win, _, _ := newEditorMenuFixture(t, false)
	editor.setModel(NewTextModel("first\nsecond\nthird"))
	editor.setSelectionValue(TextSelection{Anchor: 7, Caret: 10})
	editor.revealCaret = false
	editor.layoutVisible(geometry.Size{Width: 209, Height: 60}, geometry.Point{Y: 20})
	for _, kind := range []events.EventType{events.PointerDown, events.PointerUp} {
		if err := win.DispatchEvent(events.PointerEvent{EventType: kind, Button: events.PointerButtonRight, Position: geometry.Point{X: 24, Y: 12}}); err != nil {
			t.Fatal(err)
		}
	}
	if editor.contextMenu == nil || !editor.contextMenu.popup.Visible() || editor.selection != (TextSelection{Anchor: 7, Caret: 10}) || editor.contextMenu.popup.popover.Offset() != (geometry.Point{X: 24, Y: 12}) {
		t.Fatal("scrolled selection or popup origin used document rather than local coordinates")
	}
}

func TestTextEditorControlClickContextMenu(t *testing.T) {
	editor, win, _, _ := newEditorMenuFixture(t, true)
	win.DispatchEvent(events.PointerEvent{EventType: events.PointerDown, Button: events.PointerButtonLeft, Modifiers: events.ModifierControl, Position: geometry.Point{X: 24, Y: 12}})
	visible := editor.contextMenu != nil && editor.contextMenu.popup.Visible()
	if visible != (runtime.GOOS == "darwin") {
		t.Fatalf("Control+click menu=%t on %s", visible, runtime.GOOS)
	}
}

func TestTextEditorCopyCommandDuringPreedit(t *testing.T) {
	editor, win, _, clip := newEditorMenuFixture(t, false)
	editor.setSelectionValue(TextSelection{Anchor: 1, Caret: 6})
	editor.im.emitPreedit("x", 1) // Projection is shorter than the model selection.
	editorKey(t, win, events.KeyC, textCommandModifier())
	if clip.text != "bcdef" || editor.preedit == nil || editor.selection != (TextSelection{Anchor: 1, Caret: 6}) {
		t.Fatalf("copy normalized model positions against preedit: %q, %+v", clip.text, editor.selection)
	}
}

func TestTextEditorContextMenuAvailability(t *testing.T) {
	editor, win, _, _ := newEditorMenuFixture(t, false)
	pm := editorMenuOpen(t, editor, win)
	check := func(enabled ...textEditCommand) {
		t.Helper()
		for command, item := range editor.contextMenu.items {
			want := false
			for _, e := range enabled {
				want = want || command == e
			}
			if item.Enabled() != want {
				t.Fatalf("%s enabled=%v, want %v", item.Label(), item.Enabled(), want)
			}
		}
	}
	check(textPaste, textSelectAll)
	editor.setSelectionValue(TextSelection{Anchor: 1, Caret: 4})
	check(textCut, textCopy, textPaste, textDeleteSelection, textSelectAll)
	editor.setReadOnly(true)
	check(textCopy, textSelectAll)
	editorMenuClick(t, pm, "Delete")
	if !pm.Visible() || editor.model.Text() != "abcdef" {
		t.Fatal("disabled menu item activated")
	}
	for _, widget := range pm.content.list.items {
		info := widget.Snapshot()
		if info.Text == "Delete" && (info.Enabled || len(info.Actions) != 0 || info.Role != RoleMenuItem) {
			t.Fatal("disabled menu item advertises interactive snapshot")
		}
	}
	editor.setReadOnly(false)
	_ = editor.model.Apply(TextEdit{Range: TextRange{Start: 0, End: 0}, Text: "!"}, textedit.EditOptions{Atomic: true})
	check(textUndo, textCut, textCopy, textPaste, textDeleteSelection, textSelectAll)
	editor.model.SetText("")
	check(textPaste)
}

func TestTextEditorContextMenuLifecycle(t *testing.T) {
	for _, kind := range []string{"unmount", "replace-model", "reopen", "preedit", "stale-paste"} {
		t.Run(kind, func(t *testing.T) {
			editor, win, plat, clip := newEditorMenuFixture(t, false)
			editor.setSelectionValue(TextSelection{Anchor: 1, Caret: 4})
			if kind == "preedit" {
				editor.im.emitPreedit("未提交", 3)
			}
			pm := editorMenuOpen(t, editor, win)
			switch kind {
			case "unmount":
				pm.ConnectClosed(func() { win.SetWidget(nil) })
				editorMenuClick(t, pm, "Delete")
				if editor.model.Text() != "abcdef" || plat.natives[0].destroyed || win.modalTarget != nil || win.shared.current != nil || pm.popover.Visible() {
					t.Fatal("卸载后执行了旧操作，或没有归还可复用浮窗")
				}
			case "replace-model":
				model := NewTextModel("replacement")
				pm.ConnectClosed(func() { editor.setModel(model) })
				editorMenuClick(t, pm, "Delete")
				if editor.model != model || model.Text() != "replacement" {
					t.Fatal("old menu action edited replacement model")
				}
			case "preedit":
				if editor.preedit != nil || editor.model.Text() != "abcdef" {
					t.Fatal("opening menu committed temporary preedit")
				}
				editorMenuClick(t, pm, "Copy")
				if clip.text != "bcd" {
					t.Fatal("copy included preedit instead of committed selection")
				}
			case "reopen":
				once := true
				pm.ConnectClosed(func() {
					if once {
						once = false
						editorMenuOpen(t, editor, win)
					}
				})
				editorMenuClick(t, pm, "Delete")
				if !pm.Visible() || editor.model.Text() != "abcdef" {
					t.Fatal("old action ran after close callback opened a new menu")
				}
			case "stale-paste":
				editorMenuClick(t, pm, "Paste")
				editor.setSelectionValue(TextSelection{})
				clip.pending("stale", nil)
				if editor.model.Text() != "abcdef" {
					t.Fatal("late menu paste changed a different selection")
				}
			}
		})
	}
}

// 导航、选择、剪贴板与历史。

func TestTextViewKeysSelectionNativeCommitAndReadonly(t *testing.T) {
	editor, win, _ := newEditorFixture(t, "ab\ncd")
	editor.SetSelection(TextSelection{Anchor: 1, Caret: 1})
	editorKey(t, win, events.KeyArrowRight, events.ModifierShift)
	if editor.Selection() != (TextSelection{Anchor: 1, Caret: 2}) {
		t.Fatalf("shift selection %+v", editor.Selection())
	}
	editor.im.emitCommit(InputMethodCommitRequest{Text: "中"})
	if editor.model.Text() != "a中\ncd" || editor.selection != (TextSelection{Anchor: 4, Caret: 4}) {
		t.Fatalf("commit result %q %+v", editor.model.Text(), editor.selection)
	}
	editorKey(t, win, events.KeyDelete, 0)
	if editor.model.Text() != "a中cd" {
		t.Fatal("delete did not join paragraphs")
	}
	editorKey(t, win, events.KeyEnter, 0)
	if editor.model.Text() != "a中\ncd" {
		t.Fatal("enter did not insert LF")
	}
	editor.SetReadOnly(true)
	if editor.InputMethodContext() != nil || win.activeIM != nil {
		t.Fatal("read-only still enables IME")
	}
	editorKey(t, win, events.KeyBackspace, 0)
	editor.im.emitCommit(InputMethodCommitRequest{Text: "NO"})
	if editor.model.Text() != "a中\ncd" {
		t.Fatal("read-only changed document")
	}
	editorKey(t, win, events.KeyHome, textCommandModifier())
	if editor.selection.Caret != 0 {
		t.Fatal("read-only navigation disabled")
	}
	editor.SetReadOnly(false)
	if win.activeIM != editor.im {
		t.Fatal("editable IME not rebound")
	}
}

func TestTextViewPointerCaptureAndVerticalColumn(t *testing.T) {
	editor, win, _ := newEditorFixture(t, "abc\nx\nabc")
	for _, e := range []events.PointerEvent{
		{EventType: events.PointerDown, Position: geometry.Point{X: 6, Y: 8}, Button: events.PointerButtonLeft},
		{EventType: events.PointerMove, Position: geometry.Point{X: 207, Y: 8}, Buttons: events.PointerButtonLeftDown},
		{EventType: events.PointerUp, Position: geometry.Point{X: 207, Y: 8}, Button: events.PointerButtonLeft},
	} {
		if err := win.DispatchEvent(e); err != nil {
			t.Fatal(err)
		}
	}
	if editor.selection != (TextSelection{Anchor: 0, Caret: 3}) || editor.input.CapturingPointer() {
		t.Fatalf("drag selection %+v", editor.selection)
	}
	editor.SetSelection(TextSelection{Anchor: 3, Caret: 3})
	editorKey(t, win, events.KeyArrowDown, 0)
	if editor.selection.Caret != 5 {
		t.Fatalf("short line caret=%d", editor.selection.Caret)
	}
	editorKey(t, win, events.KeyArrowDown, 0)
	if editor.selection.Caret != 9 {
		t.Fatalf("desired X not retained: %d", editor.selection.Caret)
	}
}

func TestTextViewPasteDropsStaleReply(t *testing.T) {
	editor, win, _ := newEditorFixture(t, "abc")
	clip := &editorClipboard{}
	App.(*application).clipboard = clip
	editor.SetSelection(TextSelection{Anchor: 1, Caret: 2})
	editorKey(t, win, events.KeyV, textCommandModifier())
	editor.SetSelection(TextSelection{Anchor: 3, Caret: 3})
	clip.pending("wrong", nil)
	if editor.model.Text() != "abc" {
		t.Fatal("stale selection received paste")
	}
	editorKey(t, win, events.KeyV, textCommandModifier())
	clip.pending("\r\nX", nil)
	if editor.model.Text() != "abc\nX" {
		t.Fatalf("paste not normalized: %q", editor.model.Text())
	}
	editorKey(t, win, events.KeyV, textCommandModifier())
	win.SetWidget(nil)
	win.SetWidget(editor)
	clip.pending("wrong", nil)
	if editor.model.Text() != "abc\nX" {
		t.Fatal("paste survived unmount/remount")
	}
}

func TestTextViewUndoRestoresInvokerSelectionAndSplitsEditors(t *testing.T) {
	a, win, _ := newEditorFixture(t, "ab")
	b := NewTextView()
	b.SetModel(a.model)
	other := testWindowWithSurface(&window{})
	other.SetWidget(b)
	b.Arrange(geometry.Rect(0, 0, 209, 108))
	t.Cleanup(func() { other.SetWidget(nil) })
	a.SetSelection(TextSelection{Anchor: 2, Caret: 2})
	b.SetSelection(TextSelection{Anchor: 2, Caret: 2})
	a.im.emitCommit(InputMethodCommitRequest{Text: "x"})
	a.im.emitCommit(InputMethodCommitRequest{Text: "y"})
	b.im.emitCommit(InputMethodCommitRequest{Text: "z"})
	editorKey(t, win, events.KeyZ, textCommandModifier())
	if a.model.Text() != "abxy" || a.selection != (TextSelection{Anchor: 4, Caret: 4}) {
		t.Fatalf("undo from other view: %q %+v", a.model.Text(), a.selection)
	}
	b.SetSelection(TextSelection{Anchor: 0, Caret: 0})
	editorKey(t, win, events.KeyZ, textCommandModifier())
	if a.model.Text() != "ab" || a.selection != (TextSelection{Anchor: 2, Caret: 2}) || b.selection != (TextSelection{}) {
		t.Fatalf("undo restored wrong view: %q %+v %+v", a.model.Text(), a.selection, b.selection)
	}
	if a.model.CanUndo() {
		t.Fatal("editing views should produce exactly two undo steps")
	}
	editorKey(t, win, events.KeyZ, textCommandModifier()|events.ModifierShift)
	if a.model.Text() != "abxy" || a.selection != (TextSelection{Anchor: 4, Caret: 4}) {
		t.Fatal("redo did not restore after-selection")
	}
}

func TestTextViewReentrantModelAndSelectionCallbacks(t *testing.T) {
	typo := &editorTypography{}
	setTestApplication(t, typo)
	m := NewTextModel("a")
	m.ConnectChange(func(change TextChange) {
		if change.Revision == 1 {
			_ = m.Replace(TextRange{Start: 0, End: 0}, "Y")
		}
	})
	editor := NewTextView()
	editor.SetModel(m)
	win := testWindowWithSurface(&window{})
	win.SetWidget(editor)
	t.Cleanup(func() { win.SetWidget(nil) })
	editor.Arrange(geometry.Rect(0, 0, 209, 108))
	editor.SetSelection(TextSelection{Anchor: 1, Caret: 1})
	editor.im.emitCommit(InputMethodCommitRequest{Text: "X"})
	if m.Text() != "YaX" || editor.selection != (TextSelection{Anchor: 3, Caret: 3}) {
		t.Fatalf("reentrant model: %q %+v", m.Text(), editor.selection)
	}
	editor.ConnectSelection(func(TextSelection) { win.SetWidget(nil) })
	editor.im.emitCommit(InputMethodCommitRequest{Text: "Z"})
	if editor.modelHandle != nil || !editor.suspended {
		t.Fatal("selection callback unmount was ignored")
	}
}

// 双向文本与视觉导航。

// Explicit geometry, not editor-derived expectations: Hebrew occupies x=10..30
// in reverse byte order. Ordinary text uses the existing 10 DIP fixture.
type bidiEditorTypography struct{ editorTypography }

func (c *bidiEditorTypography) NewTextLayout(text string, format typography.TextFormat, width, height float32) (typography.TextLayout, error) {
	l, err := c.editorTypography.NewTextLayout(text, format, width, height)
	if text != "aאבc" && text != "אב" {
		return l, err
	}
	p := l.(*testTextLayout)
	start, x := 0, float32(0)
	p.clusters = nil
	if text == "aאבc" {
		start, x = 1, 10
		p.clusters = append(p.clusters, typography.TextCluster{Length: 1, Width: 10, Height: 20})
	}
	p.clusters = append(p.clusters,
		typography.TextCluster{Start: start, Length: 2, X: x + 10, Width: 10, Height: 20, Direction: typography.TextRightToLeft},
		typography.TextCluster{Start: start + 2, Length: 2, X: x, Width: 10, Height: 20, Direction: typography.TextRightToLeft})
	if text == "aאבc" {
		p.clusters = append(p.clusters, typography.TextCluster{Start: 5, Length: 1, X: 30, Width: 10, Height: 20})
	}
	return p, err
}

func TestTextEditorCollapseSelectionVisually(t *testing.T) {
	for _, single := range []bool{false, true} {
		name := "multiline"
		if single {
			name = "singleline"
		}
		t.Run(name, func(t *testing.T) {
			for _, tc := range []struct {
				name, text  string
				selection   TextSelection
				left, right int
			}{
				{"rtl", "אב", TextSelection{Anchor: 0, Caret: 4}, 4, 0},
				{"rtl-reverse-selection", "אב", TextSelection{Anchor: 4, Caret: 0}, 4, 0},
				{"embedded-rtl", "aאבc", TextSelection{Anchor: 1, Caret: 5}, 5, 1},
				{"disjoint-selection", "aאבc", TextSelection{Anchor: 0, Caret: 3}, 0, 3},
				{"ltr", "abcd", TextSelection{Anchor: 1, Caret: 3}, 1, 3},
			} {
				t.Run(tc.name, func(t *testing.T) {
					setTestApplication(t, &bidiEditorTypography{})
					var widget Widget
					var editor *textEditor
					if single {
						input := NewTextInput()
						input.SetText(tc.text)
						widget, editor = input, input.textEditor
					} else {
						view := NewTextView()
						view.SetModel(NewTextModel(tc.text))
						widget, editor = view, view.textEditor
					}
					win := testWindowWithSurface(&window{})
					win.SetWidget(widget)
					t.Cleanup(func() { win.SetWidget(nil) })
					widget.Arrange(geometry.Rect(0, 0, 200, 80))
					win.SetFocusedWidget(widget)
					for _, direction := range []struct {
						key  events.Key
						want int
					}{{events.KeyArrowLeft, tc.left}, {events.KeyArrowRight, tc.right}} {
						editor.setSelectionValue(tc.selection)
						editorKey(t, win, direction.key, 0)
						if editor.selection != (TextSelection{Anchor: direction.want, Caret: direction.want}) {
							t.Fatalf("key %v collapsed to %+v, want %d", direction.key, editor.selection, direction.want)
						}
					}
				})
			}
		})
	}
}

func TestTextEditorCollapseSelectionAcrossLines(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		selection  TextSelection
	}{
		{"paragraphs", "abcd\ne", TextSelection{Anchor: 3, Caret: 6}},
		{"soft-wrap", "abcdef", TextSelection{Anchor: 3, Caret: 5}},
		{"soft-wrap-boundary", "abcdefgh", TextSelection{Anchor: 4, Caret: 8}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			editor, win, _ := newEditorFixture(t, tc.text)
			editor.Arrange(geometry.Rect(0, 0, 48, 100)) // four 10 DIP cells plus padding
			for _, key := range []events.Key{events.KeyArrowLeft, events.KeyArrowRight} {
				editor.SetSelection(tc.selection)
				editorKey(t, win, key, 0)
				want := tc.selection.Anchor
				if key == events.KeyArrowRight {
					want = tc.selection.Caret
				}
				if editor.Selection() != (TextSelection{Anchor: want, Caret: want}) {
					t.Fatalf("key %v = %+v, want %d", key, editor.Selection(), want)
				}
			}
		})
	}
}

// 预编辑提交与撤销分组。

// XIM can clear/end preedit before delivering its commit in a later key event.
// Keep that commit separate from ordinary typing on both sides, while still
// merging adjacent ordinary keystrokes. Exercise the window's actual IM route.
func TestTextEditorPreeditDoneBeforeCommitUndoGroups(t *testing.T) {
	for _, single := range []bool{false, true} {
		name := "multiline"
		if single {
			name = "singleline"
		}
		t.Run(name, func(t *testing.T) {
			var editor *textEditor
			var win *window
			if single {
				input, w, _ := newInputFixture(t, "")
				editor, win = input.textEditor, w
			} else {
				view, w, _ := newEditorFixture(t, "")
				editor, win = view.textEditor, w
			}
			commit := func(text string) {
				win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: text})
			}
			commit("a")
			commit("b")
			win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodPreedit, Text: "你", Caret: 3})
			win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodPreedit})
			if editor.model.Text() != "ab" {
				t.Fatal("preedit changed committed text")
			}
			commit("你")
			commit("x")
			commit("y")
			if editor.model.Text() != "ab你xy" {
				t.Fatal("commit was lost")
			}
			for _, want := range []string{"ab你", "ab", ""} {
				editorKey(t, win, events.KeyZ, textCommandModifier())
				if got := editor.model.Text(); got != want {
					t.Fatalf("undo: %q want %q", got, want)
				}
			}
		})
	}
}

func TestTextEditorCommitWithoutPreeditUndoGroups(t *testing.T) {
	for _, single := range []bool{false, true} {
		name := "multiline"
		if single {
			name = "singleline"
		}
		t.Run(name, func(t *testing.T) {
			var editor *textEditor
			var win *window
			if single {
				input, w, _ := newInputFixture(t, "")
				editor, win = input.textEditor, w
			} else {
				view, w, _ := newEditorFixture(t, "")
				editor, win = view.textEditor, w
			}
			commit := func(text string, composed bool) {
				win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: text, Composed: composed})
			}
			commit("a", false)
			commit("中", false)   // Unicode itself does not imply composition
			commit("word", true) // ASCII can be a native composition/service result
			commit("你", true)
			commit("x", false)
			commit("y", false)
			if editor.model.Text() != "a中word你xy" {
				t.Fatal("native text lost")
			}
			for _, want := range []string{"a中word你", "a中word", "a中", ""} {
				editorKey(t, win, events.KeyZ, textCommandModifier())
				if got := editor.model.Text(); got != want {
					t.Fatalf("undo = %q want %q", got, want)
				}
			}
			for _, want := range []string{"a中", "a中word", "a中word你", "a中word你xy"} {
				editorKey(t, win, events.KeyZ, textCommandModifier()|events.ModifierShift)
				if got := editor.model.Text(); got != want {
					t.Fatalf("redo = %q want %q", got, want)
				}
			}
		})
	}
}

func TestTextViewBlinkOnlyPaintsAndStopsWithFocus(t *testing.T) {
	editor, _, win, q, typo := timedEditorFixture(t)
	if editor.blinkTimer == nil || !editor.blinkTimer.Active() {
		t.Fatal("focused view did not start blink")
	}
	count := len(typo.calls)
	win.layoutDirty, win.paintDirty = false, false
	q.advance(textCaretInterval)
	q.dispatch(t)
	if editor.caretVisible || !win.paintDirty || win.layoutDirty || len(typo.calls) != count {
		t.Fatal("blink changed layout or failed to request paint")
	}
	editorKey(t, win, events.KeyArrowRight, 0)
	if !editor.caretVisible {
		t.Fatal("navigation did not show caret immediately")
	}
	q.advance(textCaretInterval)
	q.dispatch(t)
	if editor.caretVisible {
		t.Fatal("restarted blink did not fire")
	}
	_ = win.DispatchEvent(events.FocusEvent{Focused: false})
	if editor.blinkTimer.Active() {
		t.Fatal("background window kept blinking")
	}
	_ = win.DispatchEvent(events.FocusEvent{Focused: true})
	if !editor.blinkTimer.Active() || !editor.caretVisible {
		t.Fatal("returning window focus did not resume steady-to-blink cycle")
	}
	win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodPreedit, Text: "compose", Caret: 7})
	if editor.blinkTimer.Active() || !editor.caretVisible {
		t.Fatal("IME caret must remain steady")
	}
	win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodPreedit})
	if !editor.blinkTimer.Active() {
		t.Fatal("cancel did not resume blinking")
	}
	win.SetWidget(nil)
	if editor.blinkTimer != nil || editor.scrollTimer != nil || editor.windowFocusHandle != nil || len(q.s.queue) != 0 {
		t.Fatal("unmount retained timers/connections")
	}
}

// 两种控件使用相同的可推进单调时钟，不等待真实时间或导出生产内部状态。
func timedCaretEditor(t *testing.T, single bool) (*textEditor, *window, *timerTestQueue, *editorTypography) {
	t.Helper()
	view, _, win, q, typo := timedEditorFixture(t)
	if !single {
		return view.textEditor, win, q, typo
	}
	input := NewTextInput()
	input.blinkNow = q.s.now
	win.SetWidget(input)
	input.Arrange(geometry.Rect(0, 0, 220, 36))
	win.SetFocusedWidget(input)
	return input.textEditor, win, q, typo
}

func TestTextEditorBlinkIdleStopsPaint(t *testing.T) {
	for _, single := range []bool{false, true} {
		t.Run(fmt.Sprintf("single=%t", single), func(t *testing.T) {
			editor, win, q, typo := timedCaretEditor(t, single)
			metrics := len(typo.calls)
			selection, revision := editor.selection, editor.model.Revision()
			for range 19 {
				q.advance(500 * time.Millisecond)
				q.dispatch(t)
			}
			if editor.caretVisible || !editor.blinkTimer.Active() {
				t.Fatal("空闲截止前应保持闪烁，本轮相位应为隐藏")
			}
			win.paintDirty, win.layoutDirty = false, false
			q.advance(500 * time.Millisecond)
			q.dispatch(t)
			if editor.blinkTimer.Active() || !editor.caretVisible || !win.paintDirty {
				t.Fatal("10秒空闲后必须停止计时并绘制常亮光标")
			}
			if win.layoutDirty || len(typo.calls) != metrics || editor.selection != selection || editor.model.Revision() != revision {
				t.Fatal("闪烁或空闲停止改变了布局/度量/选区/文本")
			}
			win.paintDirty = false
			q.advance(time.Minute)
			if len(q.posts) != 0 || len(q.s.queue) != 0 || win.paintDirty {
				t.Fatal("空闲后仍有周期唤醒或重绘")
			}
		})
	}
}

func TestTextEditorBlinkIdleMaintenance(t *testing.T) {
	for _, single := range []bool{false, true} {
		t.Run(fmt.Sprintf("single=%t", single), func(t *testing.T) {
			editor, win, q, _ := timedCaretEditor(t, single)
			deadline := editor.blinkDeadline
			maintain := func() {
				win.Widget().Arrange(win.Widget().Rect())
				editor.owner.StyleChanged()
				editor.owner.Paint(new(testTextInputPainter))
				editor.setSelection(editor.selection, editor.caretUpstream, false)
				if editor.blinkDeadline != deadline {
					t.Fatal("布局/样式/绘制/相同选区写入延长了空闲时间")
				}
			}
			q.advance(9 * time.Second)
			q.dispatch(t)
			maintain()
			q.advance(2 * time.Second) // 模拟丢失中间tick，不应按20次回调计时。
			q.dispatch(t)
			if editor.blinkTimer.Active() || !editor.caretVisible {
				t.Fatal("延迟到达的tick没有按真实截止时间停止")
			}
			maintain()
			if editor.blinkTimer.Active() || len(q.s.queue) != 0 {
				t.Fatal("维护流程重新启动了空闲计时器")
			}
			win.paintDirty = false
			q.advance(time.Minute)
			if len(q.posts) != 0 || win.paintDirty {
				t.Fatal("维护后又出现周期重绘")
			}
		})
	}
}

func TestTextEditorBlinkIdleAlreadyVisible(t *testing.T) {
	for _, single := range []bool{false, true} {
		t.Run(fmt.Sprintf("single=%t", single), func(t *testing.T) {
			editor, win, q, _ := timedCaretEditor(t, single)
			win.paintDirty = false
			q.advance(11 * time.Second)
			q.dispatch(t)
			if editor.blinkTimer.Active() || !editor.caretVisible || win.paintDirty {
				t.Fatal("已可见光标的空闲停止不应新增重绘")
			}
		})
	}
}

func TestTextEditorBlinkIdleInteraction(t *testing.T) {
	for _, single := range []bool{false, true} {
		for _, action := range []string{"原地点击", "行首Home", "文首左移", "删除空边界", "文字按键", "文本提交", "窗口重获焦点", "悬停", "其他按键"} {
			t.Run(fmt.Sprintf("single=%t/%s", single, action), func(t *testing.T) {
				editor, win, q, _ := timedCaretEditor(t, single)
				editor.setModel(NewTextModel(""))
				win.Widget().Arrange(win.Widget().Rect())
				q.advance(11 * time.Second)
				q.dispatch(t)
				point := geometry.Point{X: editor.padding.Left + 1, Y: editor.padding.Top + 1}
				switch action {
				case "原地点击":
					editorPointer(t, win, events.PointerDown, point, 0)
					editorPointer(t, win, events.PointerUp, point, 0)
				case "行首Home":
					editorKey(t, win, events.KeyHome, 0)
				case "文首左移":
					editorKey(t, win, events.KeyArrowLeft, 0)
				case "删除空边界":
					editorKey(t, win, events.KeyBackspace, 0)
				case "文字按键":
					editorKey(t, win, events.KeyA, 0)
				case "文本提交":
					win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "a"})
				case "窗口重获焦点":
					_ = win.DispatchEvent(events.FocusEvent{Focused: false})
					if editor.blinkTimer.Active() || !editor.caretVisible || !editor.owner.Focused() {
						t.Fatal("窗口失焦应停计时并常亮，保留控件逻辑焦点")
					}
					_ = win.DispatchEvent(events.FocusEvent{Focused: true})
				case "悬停":
					editorPointer(t, win, events.PointerMove, point, 0)
				case "其他按键":
					editorKey(t, win, events.KeyF5, 0)
				}
				if action == "悬停" || action == "其他按键" {
					if editor.blinkTimer.Active() || len(q.s.queue) != 0 {
						t.Fatal("非编辑交互重新启动了空闲闪烁")
					}
					return
				}
				if !editor.blinkTimer.Active() || !editor.caretVisible {
					t.Fatal("编辑交互未恢复可见到闪烁周期")
				}
				q.advance(500 * time.Millisecond)
				q.dispatch(t)
				if editor.caretVisible {
					t.Fatal("恢复后第一个周期未隐藏光标")
				}
			})
		}
	}
}

// Shared baseline and hit geometry.

type sizingBaselineTypography struct{ editorTypography }

func (c *sizingBaselineTypography) NewTextLayout(text string, f typography.TextFormat, width, height float32) (typography.TextLayout, error) {
	l, err := c.editorTypography.NewTextLayout(text, f, width, height)
	if text != textInputHeightSample {
		p := l.(*testTextLayout)
		for i := range p.lines {
			p.lines[i].Baseline -= 3
		}
	}
	return l, err
}

func TestTextFieldsShareBaselineDrawingAndHitGeometry(t *testing.T) {
	setTestApplication(t, &sizingBaselineTypography{})
	v, input := NewTextView(), NewTextInput()
	v.Model().SetText("abc")
	input.SetText("abc")
	t.Cleanup(v.releaseParagraphs)
	t.Cleanup(input.releaseParagraphs)
	c := layout.Tight(geometry.Size{Width: 209, Height: 31})
	for _, field := range []Widget{v, input} {
		m := field.Measure(c)
		if m.Height != 31 || m.Baseline != 19 || !m.HasBaseline {
			t.Fatalf("shared baseline: %+v", m)
		}
		field.Arrange(geometry.Rectangle{Size: m.Size})
		p := &testLabelPainter{}
		field.Paint(p)
		if p.textOrigin.Y != 7 {
			t.Fatalf("native baseline displacement: %+v", p.textOrigin)
		}
	}
	if got := v.hitText(geometry.Point{X: 19, Y: 12}); got.Offset != 2 {
		t.Fatalf("hit did not use painted origin: %+v", got)
	}
	if caret, ok := v.caretRect(); !ok || caret.Y != 7 {
		t.Fatalf("caret did not use painted origin: %+v", caret)
	}
}

// Placeholder state, painting and lifecycle.

type placeholderEditor interface {
	Widget
	Placeholder() string
	SetPlaceholder(string)
}

func placeholderFixture(t *testing.T, singleLine bool) (placeholderEditor, *textEditor, *window, *editorTypography) {
	t.Helper()
	if singleLine {
		w, win, typo := newInputFixture(t, "")
		return w, w.textEditor, win, typo
	}
	w, win, typo := newEditorFixture(t, "")
	return w, w.textEditor, win, typo
}

func TestPlaceholderConfigurationDoesNotEdit(t *testing.T) {
	for _, singleLine := range []bool{false, true} {
		t.Run(map[bool]string{true: "input", false: "view"}[singleLine], func(t *testing.T) {
			w, e, win, _ := placeholderFixture(t, singleLine)
			if w.Placeholder() != "" {
				t.Fatal("default hint is not empty")
			}
			if err := e.model.Replace(TextRange{}, "abc"); err != nil {
				t.Fatal(err)
			}
			e.setSelectionValue(TextSelection{Anchor: 1, Caret: 2})
			win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodPreedit, Text: "候选", Caret: 3})
			preedit, selection, revision := e.preedit, e.selection, e.model.Revision()
			changes, selections := 0, 0
			e.connectChange(func(TextChange) { changes++ })
			e.connectSelection(func(TextSelection) { selections++ })
			w.SetPlaceholder("hint\r\n中\xff")
			want := "hint\n中�"
			if singleLine {
				want = "hint 中�"
			}
			if w.Placeholder() != want || e.model.Text() != "abc" || e.model.Revision() != revision ||
				e.selection != selection || e.preedit != preedit || preedit == nil || !e.model.CanUndo() || changes != 0 || selections != 0 {
				t.Fatal("setting hint changed editing state or failed normalization")
			}
			info := w.Snapshot()
			if info.TextEditing.Placeholder != want || info.TextEditing.Length != 3 || info.TextEditing.Preedit == nil || info.TextEditing.VisibleText != "abc" {
				t.Fatalf("hint leaked into document semantics: %+v", info.TextEditing)
			}
			win.layoutDirty, win.paintDirty = false, false
			w.SetPlaceholder(want)
			if win.layoutDirty || win.paintDirty {
				t.Fatal("equal normalized hint invalidated the view")
			}
			w.SetPlaceholder("")
			if win.layoutDirty || !win.paintDirty || e.preedit != preedit || changes != 0 || selections != 0 {
				t.Fatal("clearing hint changed layout, IME or emitted edit signals")
			}
		})
	}
}

func TestPlaceholderPaintTracksRealInputAndPreedit(t *testing.T) {
	for _, singleLine := range []bool{false, true} {
		t.Run(map[bool]string{true: "input", false: "view"}[singleLine], func(t *testing.T) {
			w, e, win, _ := placeholderFixture(t, singleLine)
			w.SetPlaceholder("Hint")
			paint := func(want string) {
				t.Helper()
				w.Arrange(geometry.Rect(0, 0, 100, 60))
				p := &testTextInputPainter{}
				w.Paint(p)
				got := ""
				if p.textLayout != nil {
					got = p.textLayout.Text()
				}
				if got != want {
					t.Fatalf("painted %q, want %q", got, want)
				}
			}
			paint("Hint") // Focused, with caret on top of the hint.
			win.SetFocusedWidget(nil)
			paint("Hint")
			win.SetFocusedWidget(w)
			win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodPreedit, Text: "中", Caret: 3})
			paint("中")
			if e.model.Len() != 0 || w.Snapshot().TextEditing.VisibleText != "" {
				t.Fatal("preedit or hint entered the model")
			}
			win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodPreedit})
			paint("Hint")
			win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: " "})
			paint(" ")
			editorKey(t, win, events.KeyZ, textCommandModifier())
			paint("Hint")
			editorKey(t, win, events.KeyZ, textCommandModifier()|events.ModifierShift)
			paint(" ")
			editorKey(t, win, events.KeyBackspace, 0)
			paint("Hint")
			e.setReadOnly(true)
			paint("Hint")
			w.SetEnabled(false)
			paint("Hint")
			w.SetPlaceholder("")
			paint("")
		})
	}
}

func TestPlaceholderSharedModelKeepsViewStateIndependent(t *testing.T) {
	a, win, _ := newEditorFixture(t, "")
	b := NewTextView()
	b.SetModel(a.Model())
	b.SetPlaceholder("second\r\nline")
	a.SetPlaceholder("first")
	win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodPreedit, Text: "中", Caret: 3})
	if a.showsPlaceholder() || !b.showsPlaceholder() || b.Placeholder() != "second\nline" {
		t.Fatal("shared document shared hint/preedit presentation")
	}
	win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "x"})
	if a.showsPlaceholder() || b.showsPlaceholder() || b.Model().Text() != "x" {
		t.Fatal("shared commit did not hide both hints")
	}
	a.SetModel(NewTextModel(""))
	if a.Placeholder() != "first" || !a.showsPlaceholder() || b.showsPlaceholder() {
		t.Fatal("model replacement lost or shared view configuration")
	}
	b.Model().SetText("\n")
	if b.showsPlaceholder() {
		t.Fatal("a newline is real document content")
	}
}

func TestPlaceholderBaselineClipAndMeasurement(t *testing.T) {
	setTestApplication(t, &baselineInputTypography{})
	w := NewTextInput()
	before := w.Measure(layout.Unbounded())
	w.SetPlaceholder("中文 emoji 👩‍💻 " + strings.Repeat("long ", 100))
	if after := w.Measure(layout.Unbounded()); before != after {
		t.Fatalf("hint changed measurement: %+v => %+v", before, after)
	}
	for _, extra := range []float32{0, 20} {
		w.Arrange(geometry.Rect(0, 0, 100, before.Height+extra))
		size, offset := w.contentSize(), w.offset
		p := &testTextInputPainter{}
		w.Paint(p)
		lines, _ := p.textLayout.MeasureMetrics()
		if got := p.textOrigin.Y + lines[0].Baseline; got != before.Baseline+extra/2 {
			t.Fatalf("hint baseline %g, want %g", got, before.Baseline+extra/2)
		}
		if p.clipRect != geometry.Rect(8, 4, 84, before.Height+extra-8) || w.contentSize() != size || w.offset != offset {
			t.Fatal("hint changed content geometry or escaped content clipping")
		}
	}
}

func TestPlaceholderCacheStyleWidthAndUnmount(t *testing.T) {
	w, win, typo := newEditorFixture(t, "")
	w.SetStyleName("custom-editor")
	setStyle := func(size float32, fg color.Color) {
		App.SetStyleSheet(style.Sheet(append(DefaultStyleRules(),
			style.Name("custom-editor").FontSize(size),
			style.Name("custom-editor").Part("placeholder").ForegroundColor(fg),
		)...))
		w.StyleChanged()
	}
	setStyle(14, color.Black)
	w.SetPlaceholder(strings.Repeat("word ", 20))
	w.Arrange(geometry.Rect(0, 0, 100, 60))
	size := w.ContentSize()
	w.Paint(&testTextInputPainter{})
	first, calls := w.placeholderLayout, len(typo.calls)
	if first == nil || first.format.WrapMode != WrapWordChar || first.width != 91 || w.ContentSize() != size {
		t.Fatal("hint did not wrap to the view without changing document size")
	}
	w.Paint(&testTextInputPainter{})
	if w.placeholderLayout != first || len(typo.calls) != calls {
		t.Fatal("ordinary repaint reshaped hint")
	}
	setStyle(14, color.White)
	w.Paint(&testTextInputPainter{})
	if w.placeholderLayout != first || !colors.Equal(first.layout.(*testTextLayout).format.TextColor, color.White) {
		t.Fatal("color change failed or recreated layout")
	}
	w.Arrange(geometry.Rect(0, 0, 200, 60))
	w.Paint(&testTextInputPainter{})
	second := w.placeholderLayout
	if second == first || !first.layout.(*testTextLayout).destroyed || second.width != 191 {
		t.Fatal("wrapped width change retained stale hint geometry")
	}
	w.SetWrapMode(WrapNone)
	w.Arrange(geometry.Rect(0, 0, 200, 60))
	w.Paint(&testTextInputPainter{})
	if w.placeholderLayout.format.WrapMode != WrapNone || w.placeholderLayout.width != 191 {
		t.Fatal("hint ignored WrapNone")
	}
	third := w.placeholderLayout
	setStyle(20, color.White)
	w.Paint(&testTextInputPainter{})
	if w.placeholderLayout == third || !third.layout.(*testTextLayout).destroyed {
		t.Fatal("font change retained native hint layout")
	}
	last := w.placeholderLayout
	win.SetWidget(nil)
	if w.placeholderLayout != nil || !last.layout.(*testTextLayout).destroyed {
		t.Fatal("unmount retained hint layout")
	}
	win.SetWidget(w)
	w.Arrange(geometry.Rect(0, 0, 200, 60))
	w.Paint(&testTextInputPainter{})
	if w.placeholderLayout == nil || w.placeholderLayout == last {
		t.Fatal("remount did not rebuild hint")
	}
}

func TestPlaceholderColorNotificationCanUnmount(t *testing.T) {
	w, win, _ := newEditorFixture(t, "")
	w.SetPlaceholder("hint")
	w.Paint(&testTextInputPainter{})
	old := w.placeholderLayout
	old.layout.ConnectChanged(func() { win.SetWidget(nil) })
	App.SetStyleSheet(style.Sheet(append(DefaultStyleRules(),
		style.Name("text-view").Part("placeholder").ForegroundColor(color.White),
	)...))
	w.Paint(&testTextInputPainter{})
	if w.placeholderLayout != nil || !old.layout.(*testTextLayout).destroyed {
		t.Fatal("unmount inside layout notification retained resources")
	}
}

func TestPlaceholderLayoutsBelongToEachView(t *testing.T) {
	setTestApplication(t, &editorTypography{})
	a, b := NewTextView(), NewTextView()
	b.SetModel(a.Model())
	box := NewLinearBox(layout.DirectionHorizontal)
	box.AddChild(a)
	box.AddChild(b)
	win := testWindowWithSurface(&window{})
	win.SetWidget(box)
	t.Cleanup(func() { win.SetWidget(nil) })
	for _, w := range []*TextView{a, b} {
		w.SetPlaceholder("same hint")
		w.Arrange(geometry.Rect(0, 0, 100, 60))
		w.Paint(&testTextInputPainter{})
	}
	first, second := a.placeholderLayout.layout.(*testTextLayout), b.placeholderLayout.layout.(*testTextLayout)
	if first == second {
		t.Fatal("shared model/text also shared mutable native hint layouts")
	}
	a.SetPlaceholder("")
	if !first.destroyed || second.destroyed || b.placeholderLayout == nil {
		t.Fatal("clearing one view's hint affected the other")
	}
	b.Paint(&testTextInputPainter{})
}

type reentrantPlaceholderTypography struct {
	editorTypography
	created func(typography.TextLayout)
}

func (c *reentrantPlaceholderTypography) NewTextLayout(text string, format typography.TextFormat, width, height float32) (typography.TextLayout, error) {
	l, err := c.editorTypography.NewTextLayout(text, format, width, height)
	if text == "old hint" && c.created != nil {
		c.created(l)
	}
	return l, err
}

func TestPlaceholderCreationRejectsReentrantConfiguration(t *testing.T) {
	typo := &reentrantPlaceholderTypography{}
	setTestApplication(t, typo)
	w := NewTextInput()
	w.Arrange(geometry.Rect(0, 0, 100, 40))
	w.SetPlaceholder("old hint")
	var stale *testTextLayout
	typo.created = func(l typography.TextLayout) {
		stale = l.(*testTextLayout)
		w.SetPlaceholder("new hint")
	}
	w.Paint(&testTextInputPainter{})
	if stale == nil || !stale.destroyed || w.placeholderLayout != nil {
		t.Fatal("stale native layout survived reentrant hint change")
	}
	p := &testTextInputPainter{}
	w.Paint(p)
	if p.textLayout == nil || p.textLayout.Text() != "new hint" {
		t.Fatal("new hint did not render after discarding obsolete result")
	}
}

// Check rendering order independently of native glyph rasterization.
type placeholderOrderPainter struct {
	testTextInputPainter
	ops []string
}

func (p *placeholderOrderPainter) DrawTextLayout(origin geometry.Point, l typography.TextLayout) {
	p.ops = append(p.ops, "hint")
	p.testTextInputPainter.DrawTextLayout(origin, l)
}

func (p *placeholderOrderPainter) FillRect(r geometry.Rectangle, b graphics.Brush) {
	p.ops = append(p.ops, "fill")
	p.testTextInputPainter.FillRect(r, b)
}

func (p *placeholderOrderPainter) DrawLine(a, b geometry.Point, width float32, brush graphics.Brush) {
	p.ops = append(p.ops, "caret")
	p.testTextInputPainter.DrawLine(a, b, width, brush)
}

func TestPlaceholderCaretPaintedLast(t *testing.T) {
	w, _, _ := newInputFixture(t, "")
	w.SetPlaceholder("hint")
	p := &placeholderOrderPainter{}
	w.Paint(p)
	if strings.Join(p.ops, ",") != "fill,hint,caret" {
		t.Fatalf("paint order: %v", p.ops)
	}
}

// Caret reveal and reentrant layout requests.

func TestTextEditorRevealPreservesPendingLayout(t *testing.T) {
	v, _, win, _ := longWrappedEditor(t)
	v.SetPadding(geometry.UniformInsets(8))
	v.SetSelection(TextSelection{Anchor: 50, Caret: 50})
	if !win.layoutDirty {
		t.Fatal("selection consumed padding invalidation")
	}
	settleEditorLayout(t, win)
	v.onPreedit("候选", len("候选"))
	if !win.layoutDirty {
		t.Fatal("composition failed to request layout")
	}
	settleEditorLayout(t, win)
	editorKey(t, win, events.KeyArrowRight, 0)
	if v.preedit != nil || !win.layoutDirty {
		t.Fatal("navigation consumed composition cancellation layout")
	}
	settleEditorLayout(t, win)
	v.Model().SetText("replacement")
	v.SetSelection(TextSelection{Anchor: 3, Caret: 3})
	if !win.layoutDirty {
		t.Fatal("selection consumed model replacement layout")
	}
	settleEditorLayout(t, win)
	if got := v.paragraphs[0].layout.Text(); got != "replacement" {
		t.Fatal("reveal retained stale paragraph")
	}
}

func TestTextEditorUnmeasuredCaretRequestsLayout(t *testing.T) {
	v, scroll, win, _, typo := timedEditorFixture(t)
	win.width, win.height = 220, 108
	settleEditorLayout(t, win)
	last := v.Model().LineCount() - 1
	if v.paragraphs[last] != nil {
		t.Fatal("fixture already measured the distant target")
	}
	calls := len(typo.calls)
	editorKey(t, win, events.KeyEnd, textCommandModifier())
	if !win.layoutDirty || !v.revealCaret || len(typo.calls) != calls {
		t.Fatal("uncached reveal must request layout without shaping in the setter")
	}
	settleEditorLayout(t, win)
	rect, ok := v.caretRect()
	if !ok || v.Selection().Caret != v.Model().Len() || v.offset.Y != scroll.ScrollY() ||
		rect.Y < v.offset.Y || rect.Y+rect.Height > v.offset.Y+v.viewport.Height {
		t.Fatal("layout did not resolve the previously unmeasured caret")
	}
}

func TestTextEditorRevealCallbackSupersedesSelection(t *testing.T) {
	for _, action := range []string{"selection", "model", "unmount", "destroy"} {
		t.Run(action, func(t *testing.T) {
			v, _, win, _ := longWrappedEditor(t)
			reveals, stale := 0, false
			v.ConnectSelection(func(s TextSelection) {
				if s.Caret == 10000 {
					stale = true
				}
			})
			handle := v.ConnectScrollIntoView(func(geometry.Rectangle) {
				reveals++
				if reveals != 1 {
					t.Fatal("reveal listener was called recursively")
				}
				switch action {
				case "selection":
					v.SetSelection(TextSelection{Anchor: 1, Caret: 1})
				case "model":
					v.SetModel(NewTextModel("new"))
				case "unmount":
					win.SetWidget(nil)
				case "destroy":
					win.SetWidget(nil)
					v.WidgetBase.destroy(v)
				}
			})
			editorKey(t, win, events.KeyEnd, textCommandModifier())
			handle.Disconnect()
			if reveals != 1 || stale {
				t.Fatalf("stale selection after reveal callback: calls=%d stale=%v", reveals, stale)
			}
			if action == "selection" {
				settleEditorLayout(t, win)
				if v.Selection().Caret != 1 || v.offset.Y != 0 {
					t.Fatal("nested selection reveal was lost")
				}
			}
		})
	}
}

// Visible selection geometry.

func TestTextEditorSelectionCullsWrappedLines(t *testing.T) {
	const count = 1000
	lines := make([]typography.TextLine, count)
	clusters := make([]typography.TextCluster, count)
	for i := range lines {
		lines[i] = typography.TextLine{Start: i, Length: 1, Y: float32(i * 20), Height: 20}
		clusters[i] = typography.TextCluster{Start: i, Length: 1, Width: 10, LineIndex: i}
	}
	paragraph := &textParagraph{
		geometry: textedit.NewGeometry(lines, clusters, count, 20), geometryValid: true,
	}
	editor := &textEditor{viewport: geometry.Size{Width: 200, Height: 48}, padding: geometry.UniformInsets(5)}
	rects := editor.visibleSelection(paragraph, TextRange{End: count}, geometry.Point{Y: 5 - 10001})
	if len(rects) != 2 {
		t.Fatalf("selection produced %d rectangles, want 2", len(rects))
	}
	for i, rect := range rects {
		want := geometry.Rect(0, float32(10000+i*20), 10, 20)
		if rect != want {
			t.Fatalf("rectangle %d = %v, want %v", i, rect, want)
		}
	}
}

// 通过控件的正常坐标转换验证巨大水平偏移，单独的 Geometry 测试不足以覆盖调用者。
func TestTextViewLongHorizontalHitAndCaret(t *testing.T) {
	v, win, _ := newEditorFixture(t, strings.Repeat("x", 27_000_000))
	v.SetWrapMode(WrapNone)
	v.Arrange(geometry.Rect(0, 0, 400, 120))
	v.LayoutVisible(geometry.Size{Width: 400, Height: 120}, geometry.Point{X: 1 << 28})
	var p *textParagraph
	for i := 0; i < 256; i++ {
		win.frames.Emit(time.Now())
		p = v.paragraph(0)
		if p != nil && p.paged != nil && p.paged.VisibleRange().Start > 20_000_000 {
			break
		}
	}
	if p == nil || p.paged == nil {
		t.Fatal("远处窗口尚未准备")
	}
	const first = 26843546
	// TextView 的默认 padding 是 4 DIP；该 byte 的 X 距滚动位置为 4 DIP。
	for i := 0; i < 20; i++ {
		point := geometry.Point{X: 8 + float32(i*10), Y: 14}
		if pos := v.hitText(point); pos.Offset != first+i {
			t.Fatalf("点击 %v 得到 %v want %d", point, pos, first+i)
		}
	}
	v.SetSelection(TextSelection{Anchor: first, Caret: first + 20})
	if caret, ok := v.viewportCaret(0, p); !ok || caret.X != 208 {
		t.Fatal("光标位置与局部选区不一致", caret, ok)
	}
	// 右键已不依赖选区命中；保留原来的大偏移覆盖，直接验证用于绘制的局部选区。
	origin := v.paragraphOrigin(0, p)
	rects := v.visibleSelection(p, TextRange{Start: first, End: first + 20}, origin)
	if len(rects) != 1 || rects[0].Translate(origin) != geometry.Rect(8, 4, 200, 20) {
		t.Fatal("选区绘制使用了不同坐标系", rects, origin)
	}
	v.longPending = false
	editorKey(t, win, events.KeyEnd, 0)
	if v.Selection().Caret != v.Model().Len() {
		t.Fatal("End 停在片段边界")
	}
	if !v.longPending {
		t.Fatal("End 未调度缓存之外的目标位置")
	}

	editorKey(t, win, events.KeyHome, 0)
	if v.Selection().Caret != 0 {
		t.Fatal("Home 停在片段边界")
	}
	if err := v.Model().Replace(TextRange{End: v.Model().Len()}, ""); err != nil {
		t.Fatal(err)
	}
	if empty := v.paragraph(0); empty == nil || empty.paged != nil {
		t.Fatal("删除到空文本后未返回普通排版路径")
	}
}

// 宿主可表示的合法末端偏移不能被拖选内部较低精度的范围减法拉回。
func TestTextEditorDragInsideLargeViewportPreservesOffset(t *testing.T) {
	v, _, _ := newEditorFixture(t, "x")
	v.releaseParagraphs() // 此用例单独验证范围运算，不提供虚假的短行边界。
	v.viewport = geometry.Size{Width: 400, Height: 120}
	v.observedWidth = 270000032
	// 270000032 - 400 = 269999632，在该数量级向外取可表示偏移为 269999648。
	v.offset = geometry.Point{X: 269999648}
	v.input.dragPoint = geometry.Point{X: 200, Y: 30}
	if got := v.dragScrollOffset(); got != v.offset {
		t.Fatalf("正文内部拖选改变了合法偏移：got=%v want=%v", got, v.offset)
	}
}

// 在 float32 的大坐标间隔中，向外拖动必须前进且不能反向越过合法末端。
func TestTextEditorLargeDragStepsAndBounds(t *testing.T) {
	for _, singleLine := range []bool{false, true} {
		t.Run(fmt.Sprintf("singleLine=%t", singleLine), func(t *testing.T) {
			view, win, _ := newEditorFixture(t, "x")
			editor := view.textEditor
			if singleLine {
				input := NewTextInput()
				input.SetPadding(geometry.UniformInsets(4))
				win.SetWidget(input)
				editor = input.textEditor
			}
			editor.setWrapMode(WrapNone)
			editor.releaseParagraphs()
			editor.viewport = geometry.Size{Width: 400, Height: 120}
			editor.observedWidth = 270000032
			for _, tc := range []struct {
				name                string
				offset, point, want float32
			}{
				{"right at maximum", 269999648, 450, 269999648},
				{"right before maximum", 268435456, 425, 268435488},
				{"left before maximum", 268435456, -20, 268435440},
				{"left at zero", 0, -20, 0},
			} {
				editor.offset = geometry.Point{X: tc.offset}
				editor.input.dragPoint = geometry.Point{X: tc.point, Y: 30}
				got := editor.dragScrollOffset()
				if got.X != tc.want || got.Y != 0 {
					t.Fatalf("%s: offset %.0f point %.0f got %.0f want %.0f", tc.name, tc.offset, tc.point, got.X, tc.want)
				}
			}
		})
	}
}

// 两类编辑控件经同一输入／删除／剪切入口过滤，模型与历史回放保持无策略。
func TestTextEditorInputFiltersAndHistory(t *testing.T) {
	for _, single := range []bool{false, true} {
		t.Run(fmt.Sprint(single), func(t *testing.T) {
			setTestApplication(t, &editorTypography{})
			var owner Widget
			var editor *textEditor
			if single {
				w := NewTextInput()
				owner, editor = w, w.textEditor
			} else {
				w := NewTextView()
				owner, editor = w, w.textEditor
			}
			win := testWindowWithSurface(&window{})
			win.SetWidget(owner)
			owner.Arrange(geometry.Rect(0, 0, 220, 80))
			win.SetFocusedWidget(owner)
			t.Cleanup(func() { win.SetWidget(nil) })
			editor.model.SetText("12")
			editor.setSelectionValue(TextSelection{Anchor: 2, Caret: 2})
			editor.inputFilter = textedit.Chain(textedit.DigitsOnly(), textedit.LimitLength(3))
			changes := 0
			editor.connectChange(func(TextChange) { changes++ })
			editor.im.emitCommit(InputMethodCommitRequest{Text: "x"})
			if editor.model.Text() != "12" || changes != 0 || editor.model.CanUndo() {
				t.Fatal("拒绝的输入修改了正文或历史")
			}
			editor.im.emitCommit(InputMethodCommitRequest{Text: "345"})
			if editor.model.Text() != "123" || changes != 1 || editor.selection.Caret != 3 {
				t.Fatal("提交没有限长或更新选区", editor.model.Text(), editor.selection)
			}
			editor.inputFilter = func(textedit.Input) (string, bool) { return "", false }
			selection := editor.selection
			revision := editor.model.Revision()
			editorKey(t, win, events.KeyBackspace, 0)
			if editor.model.Revision() != revision || editor.selection != selection {
				t.Fatal("删除绕过了策略")
			}
			editorKey(t, win, events.KeyZ, textCommandModifier())
			if editor.model.Text() != "12" {
				t.Fatal("撤销错误地再次过滤")
			}
			editorKey(t, win, events.KeyZ, textCommandModifier()|events.ModifierShift)
			if editor.model.Text() != "123" {
				t.Fatal("重做错误地再次过滤")
			}
			clip := &editorClipboard{text: "unchanged"}
			App.(*application).clipboard = clip
			editor.setSelectionValue(TextSelection{Anchor: 0, Caret: 2})
			editorKey(t, win, events.KeyX, textCommandModifier())
			if clip.text != "unchanged" || editor.model.Text() != "123" {
				t.Fatal("被拒剪切仍改变了剪贴板或正文")
			}
			editor.inputFilter = textedit.DigitsOnly()
			editorKey(t, win, events.KeyX, textCommandModifier())
			if clip.text != "12" || editor.model.Text() != "3" {
				t.Fatal("有效剪切失败")
			}
			editorKey(t, win, events.KeyV, textCommandModifier())
			if clip.pending == nil {
				t.Fatal("没有请求粘贴")
			}
			clip.pending("45x", nil)
			if editor.model.Text() != "3" {
				t.Fatal("粘贴绕过策略")
			}
			editor.model.SetText("programmatic")
			if editor.model.Text() != "programmatic" {
				t.Fatal("程序赋值被过滤")
			}
		})
	}
}

// 一个视图的策略不能污染另一个视图或共享模型；预编辑不提前过滤。
func TestTextEditorInputPolicyIsolationAndComposition(t *testing.T) {
	a, _, _ := newEditorFixture(t, "")
	b := NewTextView()
	b.SetModel(a.Model())
	a.SetInputFilter(textedit.DigitsOnly())
	b.SetInputFilter(textedit.ASCIIUsername(10))
	b.replaceSelection("abc", true)
	if a.Model().Text() != "abc" {
		t.Fatal("另一个视图未写入共享模型")
	}
	a.SetSelection(TextSelection{Anchor: 3, Caret: 3})
	a.im.emitPreedit("候选", len("候"))
	if a.preedit == nil || a.Model().Text() != "abc" {
		t.Fatal("预编辑被过早拒绝")
	}
	a.im.emitCommit(InputMethodCommitRequest{Text: "候选", Composed: true})
	if a.preedit != nil || a.Model().Text() != "abc" {
		t.Fatal("非法组合提交没有被拒绝")
	}
	a.im.emitCommit(InputMethodCommitRequest{Text: "12"})
	if a.Model().Text() != "abc12" {
		t.Fatal("字符策略错误地检查并拒绝了既有内容")
	}
}

// 用户过滤函数虽应纯计算，仍须防护异常回调造成的过期写入。
func TestTextEditorInputFilterReentry(t *testing.T) {
	for _, action := range []string{"text", "selection", "disable", "destroy"} {
		t.Run(action, func(t *testing.T) {
			v, _, _ := newEditorFixture(t, "abc")
			v.SetInputFilter(func(in textedit.Input) (string, bool) {
				switch action {
				case "text":
					v.Model().SetText("external")
				case "selection":
					v.SetSelection(TextSelection{Anchor: 1, Caret: 1})
				case "disable":
					v.SetEnabled(false)
				case "destroy":
					v.WidgetBase.destroy(v)
				}
				return in.Text, true
			})
			v.im.emitCommit(InputMethodCommitRequest{Text: "must not insert"})
			if strings.Contains(v.Model().Text(), "must not insert") {
				t.Fatal("回调后继续提交过期编辑")
			}
		})
	}
}

// 正文段落将小数位移交给文字后端，固定外框和布局 clip 保持原位。
func TestTextViewPaintUsesContinuousBodyOriginWithFixedViewport(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		t.Run(fmt.Sprintf("scale=%g", scale), func(t *testing.T) {
			v, _, _ := newEditorFixture(t, strings.Repeat("paragraph\n", 20))
			im := &paintCaretRecorder{InputMethodContext: v.im}
			v.im = im
			App.SetStyleSheet(style.Sheet(style.Name("text-view").BackgroundColor(color.White)))
			v.Arrange(geometry.Rect(7.25, 9.5, 209, 108))
			// 模拟含不同小数高度的已分配段落。
			v.heights.Set(0, 20.25)
			v.heights.Set(1, 20.75)
			v.heights.Set(2, 20.5)
			var reference []geometry.Point
			var clip geometry.Rectangle
			for step := 0; step <= 24; step++ {
				offset := float32(step) / 8
				v.offset.Y = offset
				caret, _ := v.caretRect()
				backend := &textGridRecordingBackend{scale: scale}
				paintWidget(v, newPainter(backend, geometry.Rect(0, 0, 250, 150)))
				if len(backend.origins) < 3 || len(backend.fills) == 0 {
					t.Fatal("没有绘制完整段落或背景")
				}
				if reference == nil {
					reference = append([]geometry.Point(nil), backend.origins...)
					clip = backend.textClip
				}
				dy := -offset * scale
				for i := range 3 {
					if got, want := backend.origins[i], reference[i].Add(geometry.Point{Y: dy}); got.X != want.X || math.Abs(float64(got.Y-want.Y)) > 1e-5 {
						t.Fatalf("offset=%g paragraph=%d device=%v want=%v", offset, i, got, want)
					}
				}
				if backend.textClip != clip || backend.fills[0].transform != geometry.Translate(v.Rect().X, v.Rect().Y) {
					t.Fatal("正文校正移动了固定裁剪或背景")
				}
				if after, _ := v.caretRect(); after != caret || v.offset.Y != offset || im.calls != step+1 || im.rect != caret.Translate(geometry.Point{Y: -offset}) {
					t.Fatal("绘制校正改变了逻辑滚动或光标坐标")
				}
			}
		})
	}
}

type paintCaretRecorder struct {
	InputMethodContext
	rect  geometry.Rectangle
	calls int
}

func (c *paintCaretRecorder) SetCaretRect(rect geometry.Rectangle) {
	c.rect = rect
	c.calls++
}

type textGridRecordingBackend struct {
	recordingPainterBackend
	scale    float32
	origins  []geometry.Point
	textClip geometry.Rectangle
}

func (p *textGridRecordingBackend) PixelScale() float32 {
	return p.scale * p.transform.MaxScale()
}

func (p *textGridRecordingBackend) DrawTextLayout(origin geometry.Point, _ typography.TextLayout) {
	point := p.transform.TransformPoint(origin)
	p.origins = append(p.origins, geometry.Point{X: point.X * p.scale, Y: point.Y * p.scale})
	p.textClip = p.clip
}

type forwardingPainter struct{ Painter }

// 同一编辑器用原始 Painter 或只做接口转发的 Painter 绘制。选择第二段，
// 使选区上下边缘落在视口内部。透明背景和不透明绿色选区的 RGBA8 均逐字节比较。

func TestTextViewPaintThroughForwardingPainter(t *testing.T) {
	v, _, _ := newEditorFixture(t, "first row\nsecond row\nthird row")
	App.SetStyleSheet(style.Sheet(style.Name("text-view").Part("selection").BackgroundColor(color.RGBA{G: 255, A: 255})))
	v.SetSelection(TextSelection{Anchor: 11, Caret: 16})
	v.Arrange(geometry.Rect(7.25, 9.5, 209, 108))
	v.heights.Set(0, 20.25)
	v.caretVisible = false
	native, err := software.NewPainter(&widgetRenderSurface{})
	if err != nil {
		t.Fatal(err)
	}
	defer native.Destroy()
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for step := 0; step <= 16; step++ {
			offset := float32(step) / 8
			v.offset = geometry.Point{X: offset, Y: offset}
			var direct *image.RGBA
			for _, forward := range []bool{false, true} {
				w := newPainterTestWidget(func(p Painter) {
					if forward {
						p = forwardingPainter{p}
					}
					v.Paint(p)
				})
				w.Arrange(v.Rect())
				img, err := native.RenderImage(int(230*scale), int(130*scale), scale, func() {
					paintWidget(w, newPainter(native, geometry.Rect(0, 0, 230, 130)))
				})
				if err != nil {
					t.Fatal(err)
				}
				rgba := img.(*image.RGBA)
				if direct == nil {
					direct = rgba
					if got := rgba.RGBAAt(int((v.Rect().X+26)*scale), int((v.Rect().Y+28)*scale)); got != (color.RGBA{G: 255, A: 255}) {
						t.Fatalf("scale=%g offset=%g 预期选区内的像素为绿色，得到 %v", scale, offset, got)
					}
				} else if !bytes.Equal(rgba.Pix, direct.Pix) {
					t.Fatalf("scale=%g offset=%g 透明转发改变了编辑器像素", scale, offset)
				}
			}
		}
	}
}

// 在透明底上采样竖线中段的整行，预乘 RGBA8 的 alpha 总和就是覆盖宽度。
// 测试比例与宽度都可用 1/64 像素表示，允许两条抗锯齿边各有一个量化单位误差。
func TestTextEditorCaretCoverage(t *testing.T) {
	t.Setenv("GOUI_PIXEL_SNAP", "auto")
	v, _, _ := newEditorFixture(t, "a中b")
	App.SetStyleSheet(style.Sheet(
		style.Name("text-view").Part("caret").ForegroundColor(color.Black),
		style.Name("text-view").Part("selection-handle").ForegroundColor(color.RGBA{B: 255, A: 255})))
	native, err := software.NewPainter(&widgetRenderSurface{})
	if err != nil {
		t.Fatal(err)
	}
	defer native.Destroy()
	for _, width := range []float32{1, 2} {
		if width == 2 {
			v.touch = &touchTextSelection{editor: v.textEditor}
		}
		for _, scale := range []float32{1, 1.5, 2.625, 3} {
			for step := range 16 {
				r := geometry.Rect(10+float32(step)/16, 2, 1, 12)
				img, err := native.RenderImage(int(32*scale), int(16*scale), scale, func() {
					p := newPainter(native, geometry.Rect(0, 0, 32, 16))
					v.paintCaret(p, r)
				})
				if err != nil {
					t.Fatal(err)
				}
				total := 0
				for x := range img.Bounds().Dx() {
					c := img.(*image.RGBA).RGBAAt(x, int(8*scale))
					if c.R != 0 || c.G != 0 || width == 1 && c.B != 0 || width == 2 && c.B != c.A {
						t.Fatalf("光标颜色错误 width=%g pixel=%v", width, c)
					}
					total += int(c.A)
				}
				if math.Abs(float64(total)-float64(scale*width)*255) > 2 {
					t.Fatalf("光标覆盖宽度不稳定 scale=%g step=%d width=%g got=%g", scale, step, width, float64(total)/255)
				}
			}
		}
	}
}

// 模拟按段落方向靠右排版的后端，每个阿拉伯字母占 10 DIP。
type rtlEditorTypography struct{ editorTypography }

func (c *rtlEditorTypography) NewTextLayout(text string, format typography.TextFormat, width, height float32) (typography.TextLayout, error) {
	l, err := c.editorTypography.NewTextLayout(text, format, width, height)
	if err != nil || !strings.HasPrefix(text, "العربية") || format.WrapMode != WrapNone {
		return l, err
	}
	p := l.(*testTextLayout)
	p.resized = func() {
		layoutEditorFixture(p)
		p.lines[0].X = p.width - p.measureSize.Width
		for i := range p.clusters {
			cl := &p.clusters[i]
			cl.X = p.width - cl.X - cl.Width
			cl.Direction = typography.TextRightToLeft
		}
	}
	p.resized()
	return l, nil
}

func TestUnwrappedRTLViewport(t *testing.T) {
	const text = "العربية"
	for _, name := range []string{"TextInput", "TextView"} {
		t.Run(name, func(t *testing.T) {
			setTestApplication(t, &rtlEditorTypography{})
			var w Widget
			var e *textEditor
			if name == "TextInput" {
				v := NewTextInput()
				w, e = v, v.textEditor
			} else {
				v := NewTextView()
				v.SetWrapMode(WrapNone)
				w, e = v, v.textEditor
			}
			win := testWindowWithSurface(&window{})
			win.SetWidget(w)
			t.Cleanup(func() { win.SetWidget(nil) })
			arrange := func(width float32) { w.Arrange(geometry.Rect(0, 0, width+e.horizontalPadding()+1, 60)) }
			e.setPlaceholder(text)
			arrange(110)
			if hint := e.ensurePlaceholder(); hint == nil {
				t.Fatal("缺少占位文字")
			} else if lines, _ := hint.layout.MeasureMetrics(); lines[0].X != 40 {
				t.Errorf("占位文字 X=%g，期望 40", lines[0].X)
			}
			e.model.SetText(text)
			e.setSelectionValue(TextSelection{Anchor: len(text), Caret: len(text)})
			for _, width := range []float32{110, 50, 145} {
				arrange(width)
				p := e.paragraph(0)
				native := p.layout.(*testTextLayout)
				calls := native.metricsCalls
				arrange(width)
				if e.paragraph(0).layout != native || native.metricsCalls != calls {
					t.Fatal("重复布局重新获取了段落度量")
				}
				want := max(width-70, 0)
				if p.lines[0].X != want || p.lines[0].Width != 70 {
					t.Fatalf("可用宽度 %g，行位置=%g 宽度=%g，期望 %g/70", width, p.lines[0].X, p.lines[0].Width, want)
				}
				r, ok := e.caretRect()
				if !ok || r.X != e.padding.Left+want {
					t.Fatalf("文末光标位置错误 %v", r)
				}
				if got := e.hitText(geometry.Point{X: r.X + 1 - e.offset.X, Y: r.Y + 5 - e.offset.Y}); got.Offset != len(text) {
					t.Fatalf("文末命中错误 %v", got)
				}
			}
			if name == "TextInput" {
				win.SetFocusedWidget(w)
				e.setSelectionValue(TextSelection{})
				arrange(50)
				if r, ok := e.viewportCaret(0, e.paragraph(0)); !ok || r.X != e.padding.Left+50 || e.offset.X != 20 {
					t.Fatalf("缩窄后右侧光标不可见：%v，水平滚动 %g", r, e.offset.X)
				}
			}
		})
	}
}
