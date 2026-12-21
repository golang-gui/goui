package gui

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/golang-gui/goui/core/colors"
	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/gui/textedit"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/graphics/software"
	"github.com/golang-gui/goui/platform/typography"
	"github.com/golang-gui/goui/style"
	"github.com/rivo/uniseg"
)

// 单行控件、绘制与输入契约。

func TestTextInputSnapshotAndFocusability(t *testing.T) {
	input := NewTextInput()
	input.SetID("name")
	input.SetText("hello")
	input.Arrange(geometry.Rect(1, 2, 160, 24))

	info := input.Snapshot()
	if info.ID != "name" {
		t.Fatalf("unexpected snapshot id: %q", info.ID)
	}
	if info.Role != RoleTextInput {
		t.Fatalf("unexpected snapshot role: %q", info.Role)
	}
	if info.Text != "hello" {
		t.Fatalf("unexpected snapshot text: %q", info.Text)
	}
	if !info.Focusable {
		t.Fatal("text input should be focusable")
	}
	if info.Bounds != geometry.Rect(1, 2, 160, 24) {
		t.Fatalf("unexpected snapshot bounds: %+v", info.Bounds)
	}
}

// 用可推进 GUI 计时队列验证遮蔽，不等待真实时间、不创建原生窗口。
func obscuredInputFixture(t *testing.T) (*TextInput, *window, *timerTestQueue) {
	t.Helper()
	_, _, win, q, _ := timedEditorFixture(t)
	input := NewTextInput()
	input.SetObscured(true)
	input.SetObscureDelay(600 * time.Millisecond)
	box := NewLinearBox(layout.DirectionVertical)
	box.AddChild(input)
	win.SetWidget(box)
	input.Arrange(geometry.Rect(0, 0, 240, 36))
	win.SetFocusedWidget(input)
	return input, win, q
}

func obscuredLayoutText(input *TextInput) string { return input.paragraph(0).layout.Text() }

func advanceObscureTimer(t *testing.T, q *timerTestQueue, delay time.Duration) {
	t.Helper()
	q.advance(delay)
	for len(q.posts) > 0 {
		q.dispatch(t)
	}
}

func TestTextInputObscureDelayAndRestart(t *testing.T) {
	input, _, q := obscuredInputFixture(t)
	input.SetText("é")
	input.im.emitCommit(InputMethodCommitRequest{Text: "中"})
	if got := obscuredLayoutText(input); got != "•中" {
		t.Fatal("最后一个提交字素没有显露", got)
	}
	info := input.Snapshot()
	if !info.TextEditing.Obscured || info.Text != "" || info.TextEditing.VisibleText != "" {
		t.Fatal("短暂显露泄露语义正文", info)
	}
	revision, selection := input.model.Revision(), input.Selection()
	timer := input.obscureHint.timer
	advanceObscureTimer(t, q, 599*time.Millisecond)
	input.SetObscureDelay(600 * time.Millisecond)
	input.SetObscured(true)
	input.SetObscureChar('•')
	if got := obscuredLayoutText(input); got != "•中" {
		t.Fatal("相同配置提前隐藏提示", got)
	}
	advanceObscureTimer(t, q, time.Millisecond)
	if got := obscuredLayoutText(input); got != "••" || timer.Active() {
		t.Fatal("相同配置重新启动了倒计时，或到期未遮蔽", got)
	}
	if input.model.Revision() != revision || input.Selection() != selection || !input.model.CanUndo() {
		t.Fatal("视觉计时改变了正文、选区或历史")
	}
	input.im.emitCommit(InputMethodCommitRequest{Text: "a"})
	q.advance(600 * time.Millisecond) // 原到期通知已经排队，但尚未派发。
	input.im.emitCommit(InputMethodCommitRequest{Text: "👨‍👩‍👧‍👦"})
	for len(q.posts) > 0 {
		q.dispatch(t)
	}
	if got := obscuredLayoutText(input); got != "•••👨‍👩‍👧‍👦" || input.obscureHint.timer != timer {
		t.Fatal("旧通知遮蔽了新输入，或没有复用计时器", got)
	}
	advanceObscureTimer(t, q, 599*time.Millisecond)
	if got := obscuredLayoutText(input); got != "•••👨‍👩‍👧‍👦" {
		t.Fatal("新输入没有获得完整显示时间", got)
	}
	advanceObscureTimer(t, q, time.Millisecond)
	if got := obscuredLayoutText(input); got != "••••" {
		t.Fatal("新输入到期未遮蔽", got)
	}
}

func TestTextInputObscureDelayCancellation(t *testing.T) {
	for _, action := range []string{"selection", "arrow", "focus", "window_focus", "disable", "parent_disable", "hide", "unmount", "destroy", "read_only", "zero_delay", "changed_delay", "character", "toggle", "model", "preedit"} {
		t.Run(action, func(t *testing.T) {
			input, win, q := obscuredInputFixture(t)
			input.SetText("a")
			input.im.emitCommit(InputMethodCommitRequest{Text: "中"})
			if obscuredLayoutText(input) != "•中" {
				t.Fatal("取消前没有显露")
			}
			timer := input.obscureHint.timer
			switch action {
			case "selection":
				input.SetSelection(TextSelection{})
			case "arrow":
				editorKey(t, win, events.KeyArrowLeft, 0)
			case "focus":
				win.SetFocusedWidget(nil)
			case "window_focus":
				_ = win.DispatchEvent(events.FocusEvent{Focused: false})
			case "disable":
				input.SetEnabled(false)
			case "parent_disable":
				input.Parent().SetEnabled(false)
			case "hide":
				input.SetVisible(false)
			case "unmount":
				win.SetWidget(nil)
			case "destroy":
				input.WidgetBase.destroy(input)
			case "read_only":
				input.SetReadOnly(true)
			case "zero_delay":
				input.SetObscureDelay(-time.Second)
			case "changed_delay":
				input.SetObscureDelay(time.Second)
			case "character":
				input.SetObscureChar('*')
			case "toggle":
				input.SetObscured(false)
				input.SetObscured(true)
			case "model":
				input.SetText("other")
			case "preedit":
				input.im.emitPreedit("候选", 3)
			}
			if timer.Active() || input.obscureHint != nil && input.obscureHint.span != (TextRange{}) {
				t.Fatal("取消后仍保留计时或可见范围")
			}
			advanceObscureTimer(t, q, time.Second)
			if !input.Destroyed() && !input.suspended {
				got := obscuredLayoutText(input)
				if strings.ContainsAny(got, "a中候选other") {
					t.Fatal("取消后仍显示正文", got)
				}
			}
		})
	}
}

func TestTextInputObscureDelayEditOrigins(t *testing.T) {
	for _, action := range []string{"default", "multi", "paste", "programmatic", "history", "reject", "transform_many", "truncate_multi"} {
		t.Run(action, func(t *testing.T) {
			input, win, _ := obscuredInputFixture(t)
			switch action {
			case "default":
				input.SetObscureDelay(0)
				input.im.emitCommit(InputMethodCommitRequest{Text: "x"})
			case "multi":
				input.im.emitCommit(InputMethodCommitRequest{Text: "xy", Composed: true})
			case "paste":
				clip := &editorClipboard{}
				App.(*application).clipboard = clip
				editorKey(t, win, events.KeyV, textCommandModifier())
				clip.pending("x", nil)
			case "programmatic":
				input.SetText("x")
			case "history":
				input.im.emitCommit(InputMethodCommitRequest{Text: "x"})
				editorKey(t, win, events.KeyZ, textCommandModifier())
				editorKey(t, win, events.KeyZ, textCommandModifier()|events.ModifierShift)
			case "reject":
				input.SetInputFilter(textedit.DigitsOnly())
				input.im.emitCommit(InputMethodCommitRequest{Text: "x"})
			case "transform_many":
				input.SetInputFilter(func(textedit.Input) (string, bool) { return "xy", true })
				input.im.emitCommit(InputMethodCommitRequest{Text: "x"})
			case "truncate_multi":
				input.SetInputFilter(textedit.LimitLength(1))
				input.im.emitCommit(InputMethodCommitRequest{Text: "xy"})
			}
			if input.obscureHint != nil && input.obscureHint.span != (TextRange{}) {
				t.Fatal("非单字素用户提交触发了显露")
			}
			if action == "default" && input.obscureHint != nil {
				t.Fatal("默认关闭仍分配了反馈计时器")
			}
		})
	}
}

func TestTextInputObscureDelayCompositionReentryAndUnavailableTimer(t *testing.T) {
	input, _, q := obscuredInputFixture(t)
	input.SetText("e")
	input.im.emitCommit(InputMethodCommitRequest{Text: "́"})
	if obscuredLayoutText(input) != "é" {
		t.Fatal("连接到前一个字符的组合符没有显露完整字素")
	}
	input.im.emitPreedit("候", 3)
	if obscuredLayoutText(input) != "••" {
		t.Fatal("预编辑没有遮蔽")
	}
	input.im.emitCommit(InputMethodCommitRequest{Text: "中", Composed: true})
	if obscuredLayoutText(input) != "•中" {
		t.Fatal("单字素 IME 最终提交没有显露")
	}
	input.ConnectText(func(string) { input.SetSelection(TextSelection{}) })
	input.im.emitCommit(InputMethodCommitRequest{Text: "x"})
	if input.obscureHint.span != (TextRange{}) {
		t.Fatal("选区回调取消后又显露了过期输入")
	}
	// 新控件使用已停止的应用计时器，尽力反馈失败应保持立即遮蔽。
	q.s.close()
	other := NewTextInput()
	input.Parent().(*LinearBox).AddChild(other)
	other.SetObscured(true)
	other.SetObscureDelay(time.Second)
	other.Arrange(geometry.Rect(0, 40, 240, 36))
	input.Window().SetFocusedWidget(other)
	other.im.emitCommit(InputMethodCommitRequest{Text: "x"})
	if other.obscureHint.timer.Active() || obscuredLayoutText(other) != "•" {
		t.Fatal("计时器失败后仍显露输入")
	}
}

func TestTextInputObscureTimeoutKeepsPendingPasteAndHandlesDestruction(t *testing.T) {
	t.Run("pending_paste", func(t *testing.T) {
		input, win, q := obscuredInputFixture(t)
		input.im.emitCommit(InputMethodCommitRequest{Text: "x"})
		clip := &editorClipboard{}
		App.(*application).clipboard = clip
		editorKey(t, win, events.KeyV, textCommandModifier())
		if clip.pending == nil {
			t.Fatal("未发起剪贴板读取")
		}
		advanceObscureTimer(t, q, 600*time.Millisecond)
		clip.pending("y", nil)
		if input.Text() != "xy" || obscuredLayoutText(input) != "••" {
			t.Fatal("遮蔽计时使正常粘贴失效，或粘贴显露正文")
		}
	})
	t.Run("destroy_callback", func(t *testing.T) {
		input, _, q := obscuredInputFixture(t)
		input.im.emitCommit(InputMethodCommitRequest{Text: "x"})
		timer := input.obscureHint.timer
		input.paragraph(0).layout.ConnectDestroy(func() { input.WidgetBase.destroy(input) })
		advanceObscureTimer(t, q, 600*time.Millisecond)
		if !input.Destroyed() || timer.Active() || input.obscureHint != nil {
			t.Fatal("超时释放排版的回调销毁控件后仍保留计时或显露状态")
		}
	})
}

func TestTextInputObscureCancelPreeditStopsAfterLayoutCallback(t *testing.T) {
	for _, readOnly := range []bool{false, true} {
		t.Run(fmt.Sprint(readOnly), func(t *testing.T) {
			input, _, _ := obscuredInputFixture(t)
			input.im.emitCommit(InputMethodCommitRequest{Text: "x"})
			input.paragraph(0).layout.ConnectDestroy(func() {
				if readOnly {
					input.SetReadOnly(true)
				} else {
					input.SetEnabled(false)
				}
			})
			input.im.emitPreedit("候选", 3)
			if input.preedit != nil || input.obscureHint.timer.Active() {
				t.Fatal("停止显露的销毁回调改变可编辑状态后，继续了过期预编辑")
			}
		})
	}
}

func TestTextInputSetTextRequestsLayoutAndEmitsSignal(t *testing.T) {
	win := testWindowWithSurface(&window{})
	input := NewTextInput()
	win.SetWidget(input)

	var texts []string
	input.ConnectText(func(text string) {
		texts = append(texts, text)
	})

	win.layoutDirty = false
	win.paintDirty = false
	input.SetText("")
	if win.layoutDirty || win.paintDirty || len(texts) != 0 {
		t.Fatal("setting unchanged text should not request layout or emit")
	}

	input.SetText("abc")
	if input.Text() != "abc" || input.Selection().Caret != len("abc") {
		t.Fatalf("unexpected text state: text=%q caret=%d", input.Text(), input.Selection().Caret)
	}
	if !win.layoutDirty || !win.paintDirty {
		t.Fatal("setting text did not request layout and paint")
	}
	if len(texts) != 1 || texts[0] != "abc" {
		t.Fatalf("unexpected text signal calls: %v", texts)
	}
}

func TestTextInputMeasureReportsStableBaseline(t *testing.T) {
	typo := &testTypography{
		measureSize: geometry.Size{Width: 30, Height: 18},
		lines: []typography.TextLine{
			{Start: 0, Length: len(textInputHeightSample), Width: 30, Height: 18, Baseline: 14},
		},
	}
	setTestApplication(t, typo)
	input := NewTextInput()
	if got := input.Padding(); got != (geometry.Insets{Left: 8, Top: 4, Right: 8, Bottom: 4}) {
		t.Fatalf("default text input padding = %+v", got)
	}

	measured := input.Measure(layout.Loose(geometry.Size{Width: 300, Height: 100}))
	if measured.Size != (geometry.Size{Width: defaultTextInputWidth, Height: 26}) {
		t.Fatalf("unexpected text input size: %+v", measured.Size)
	}
	if !measured.HasBaseline || measured.Baseline != 18 {
		t.Fatalf("text input baseline should include padding: %+v", measured)
	}
}

func TestTextInputPaintDrawsChromeTextAndCaret(t *testing.T) {
	typo := &testTypography{
		lines: []typography.TextLine{
			{Start: 0, Length: 3, X: 0, Y: 1, Width: 30, Height: 18, Baseline: 14},
		},
		clusters: []typography.TextCluster{
			{Start: 0, Length: 1, X: 0, Y: 1, Width: 10, Height: 18, LineIndex: 0},
			{Start: 1, Length: 1, X: 10, Y: 1, Width: 10, Height: 18, LineIndex: 0},
			{Start: 2, Length: 1, X: 20, Y: 1, Width: 10, Height: 18, LineIndex: 0},
		},
	}
	setTestApplication(t, typo)

	win := testWindowWithSurface(&window{})
	input := NewTextInput()
	input.SetText("abc")
	input.SetSelection(TextSelection{Anchor: len("ab"), Caret: len("ab")})
	input.Arrange(geometry.Rect(0, 0, 100, 24))
	win.SetWidget(input)
	if !win.SetFocusedWidget(input) {
		t.Fatal("text input should accept focus")
	}

	painter := new(testTextInputPainter)
	input.Paint(painter)

	// 先绘完整不透明边框底色，再用内轮廓覆盖白色背景；文字/光标断言保留。
	if painter.fillRect != geometry.Rect(0, 0, 100, 24) || painter.fillBrush != graphics.RGB(70, 130, 220) {
		t.Fatalf("unexpected fill: rect=%+v brush=%+v", painter.fillRect, painter.fillBrush)
	}
	if painter.fillPathBrush != graphics.RGB(255, 255, 255) {
		t.Fatalf("unexpected inner background: %+v", painter.fillPathBrush)
	}
	assertInnerBoxContour(t, painter.fillPath, geometry.Rect(1, 1, 98, 22), 0)
	if len(typo.calls) != 2 || typo.calls[0].text != textInputHeightSample {
		t.Fatalf("expected a font metrics sample and one display layout, got %+v", typo.calls)
	}
	call := typo.calls[1]
	// 去掉左右内边距并为光标留出 1 DIP，裁剪仍覆盖完整内容区。
	if call.text != "abc" || typo.layouts[1].width != 83 || call.height != textInputMeasureExtent || painter.clipRect != geometry.Rect(8, 4, 84, 16) {
		t.Fatalf("文字排版参数错误：%+v，最终宽度 %g", call, typo.layouts[1].width)
	}
	if painter.textOrigin != (geometry.Point{X: 8, Y: 4}) {
		t.Fatalf("unexpected text origin: %+v", painter.textOrigin)
	}
	if painter.textLayout != typo.layouts[1] {
		t.Fatal("painter did not receive text input layout")
	}
	// With caching, the layout is NOT destroyed after Paint — it lives until unmount/setter.
	if typo.layouts[1].destroyed {
		t.Fatal("paint should cache text layout for reuse")
	}
	if len(painter.fills) != 1 || painter.drawLines != 1 || painter.lineP0 != (geometry.Point{X: 28.5, Y: 5}) || painter.lineP1 != (geometry.Point{X: 28.5, Y: 23}) || painter.lineStrokeWidth != 1 {
		t.Fatalf("光标描边位置或宽度错误：%+v", painter)
	}
}

func TestTextInputPaintSkipsCaretWhenNotFocused(t *testing.T) {
	typo := &testTypography{}
	setTestApplication(t, typo)

	input := NewTextInput()
	input.SetText("abc")
	input.Arrange(geometry.Rect(0, 0, 100, 24))

	painter := new(testTextInputPainter)
	input.Paint(painter)

	if painter.fillBrush != graphics.RGB(180, 180, 180) || painter.fillPathBrush != graphics.RGB(255, 255, 255) {
		t.Fatalf("unexpected unfocused border/background: %+v / %+v", painter.fillBrush, painter.fillPathBrush)
	}
	if len(painter.fills) != 1 || painter.drawLines != 0 {
		t.Fatalf("unfocused text input should draw only the background: %+v", painter.fills)
	}
}

func TestTextInputPaintEmptyFocusedSkipsTextLayoutAndDrawsCaret(t *testing.T) {
	typo := &testTypography{}
	setTestApplication(t, typo)

	win := testWindowWithSurface(&window{})
	input := NewTextInput()
	input.Arrange(geometry.Rect(0, 0, 100, 24))
	win.SetWidget(input)
	if !win.SetFocusedWidget(input) {
		t.Fatal("text input should accept focus")
	}

	painter := new(testTextInputPainter)
	input.Paint(painter)

	if len(typo.calls) != 1 || typo.calls[0].text != textInputHeightSample {
		t.Fatalf("empty text should only measure stable font metrics, got %+v", typo.calls)
	}
	if painter.textLayout != nil {
		t.Fatal("empty text should not draw a text layout")
	}
	// Empty-line geometry uses the stable font height. A short allocation
	// clips it to the content box rather than changing the font's metrics.
	if len(painter.fills) != 1 || painter.drawLines != 1 || painter.lineP0 != (geometry.Point{X: 8.5, Y: 4}) || painter.lineP1 != (geometry.Point{X: 8.5, Y: 4 + input.lineHeight}) || painter.lineStrokeWidth != 1 || painter.clipRect != geometry.Rect(8, 4, 84, 16) {
		t.Fatalf("空文本光标描边或裁剪错误：%+v", painter)
	}
}

func TestTextInputUsesStyleSheetForChromeAndText(t *testing.T) {
	typo := &testTypography{}
	background := color.RGBA{R: 10, G: 20, B: 30, A: 255}
	border := color.RGBA{R: 40, G: 50, B: 60, A: 255}
	foreground := color.RGBA{R: 70, G: 80, B: 90, A: 255}
	useTestApplication(t, &application{
		typo: typo,
		style: style.Sheet(
			style.Name(styleNameTextInput).
				BackgroundColor(background).
				BorderColor(border).
				BorderWidth(2).
				Radius(3).
				ForegroundColor(foreground).
				FontFamily("Mono").
				FontSize(18),
		),
	})

	input := NewTextInput()
	input.SetPadding(geometry.UniformInsets(6)) // padding is a layout field, not style
	input.SetText("abc")
	input.Arrange(geometry.Rect(0, 0, 100, 24))

	painter := new(testTextInputPainter)
	input.Paint(painter)

	if painter.fillRect != geometry.Rect(0, 0, 100, 24) || painter.fillRadius != 3 || painter.fillBrush != graphics.ColorOf(border) {
		t.Fatalf("unexpected styled fill: rect=%+v radius=%v brush=%+v", painter.fillRect, painter.fillRadius, painter.fillBrush)
	}
	if painter.fillPathBrush != graphics.ColorOf(background) {
		t.Fatalf("unexpected styled inner background: %+v", painter.fillPathBrush)
	}
	assertInnerBoxContour(t, painter.fillPath, geometry.Rect(2, 2, 96, 20), 1)
	if len(typo.calls) != 2 || typo.calls[0].text != textInputHeightSample {
		t.Fatalf("expected font sample and display layout, got %+v", typo.calls)
	}
	call := typo.calls[1]
	if typo.layouts[1].width != 87 || call.height != textInputMeasureExtent || painter.clipRect != geometry.Rect(6, 6, 88, 12) {
		t.Fatalf("文字排版尺寸错误：%gx%g", typo.layouts[1].width, call.height)
	}
	if painter.textOrigin != (geometry.Point{X: 6, Y: 6}) {
		t.Fatalf("unexpected styled text origin: %+v", painter.textOrigin)
	}
	if call.format.Font.Family != "Mono" || call.format.Font.Size != 18 {
		t.Fatalf("unexpected styled text font: %+v", call.format.Font)
	}
	if !colors.Equal(call.format.TextColor, foreground) {
		t.Fatalf("unexpected styled text color: %v", call.format.TextColor)
	}
}

func TestTextInputNativeCommitDoesNotDuplicateKeyEvents(t *testing.T) {
	win := testWindowWithSurface(&window{})
	root := newTestWidget()
	input := NewTextInput()
	root.AddChild(input)
	win.SetWidget(root)
	if !win.SetFocusedWidget(input) {
		t.Fatal("text input should accept focus")
	}

	dispatchKey(t, win, events.KeyH, 0)
	dispatchKey(t, win, events.KeyI, events.ModifierShift)
	dispatchKey(t, win, events.KeySpace, 0)
	dispatchKey(t, win, events.KeyNumpad1, 0)
	if input.Text() != "" {
		t.Fatalf("physical keys must not guess characters: %q", input.Text())
	}
	// Keep the original ASCII insertion assertion, now through the same
	// InputMethodClient used by native windows instead of a US key map.
	for _, text := range []string{"h", "I", " ", "1"} {
		win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: text})
	}

	if input.Text() != "hI 1" {
		t.Fatalf("unexpected text: %q", input.Text())
	}
	if input.Selection().Caret != len(input.Text()) {
		t.Fatalf("unexpected caret: %d", input.Selection().Caret)
	}
}

func TestTextInputEditingKeysMoveAndDeleteByCluster(t *testing.T) {
	// These three runes are also three complete native Clusters. Navigation
	// now requires typography, rather than assuming every rune is a Cluster.
	setTestApplication(t, &editorTypography{})
	win := testWindowWithSurface(&window{})
	input := NewTextInput()
	input.SetText("a世b")
	win.SetWidget(input)
	if !win.SetFocusedWidget(input) {
		t.Fatal("text input should accept focus")
	}

	dispatchKey(t, win, events.KeyArrowLeft, 0)
	if input.Selection().Caret != len("a世") {
		t.Fatalf("arrow left did not move by rune: %d", input.Selection().Caret)
	}

	dispatchKey(t, win, events.KeyBackspace, 0)
	if input.Text() != "ab" || input.Selection().Caret != len("a") {
		t.Fatalf("backspace did not delete previous rune: text=%q caret=%d", input.Text(), input.Selection().Caret)
	}

	dispatchKey(t, win, events.KeyDelete, 0)
	if input.Text() != "a" || input.Selection().Caret != len("a") {
		t.Fatalf("delete did not delete next rune: text=%q caret=%d", input.Text(), input.Selection().Caret)
	}

	dispatchKey(t, win, events.KeyHome, 0)
	if input.Selection().Caret != 0 {
		t.Fatalf("home did not move caret to start: %d", input.Selection().Caret)
	}

	dispatchKey(t, win, events.KeyEnd, 0)
	if input.Selection().Caret != len(input.Text()) {
		t.Fatalf("end did not move caret to end: %d", input.Selection().Caret)
	}
}

func TestTextInputIgnoresShortcutModifiers(t *testing.T) {
	win := testWindowWithSurface(&window{})
	input := NewTextInput()
	win.SetWidget(input)
	if !win.SetFocusedWidget(input) {
		t.Fatal("text input should accept focus")
	}

	if err := win.DispatchEvent(events.KeyEvent{
		EventType: events.KeyDown,
		Key:       events.KeyA,
		Modifiers: events.ModifierControl,
	}); err != nil {
		t.Fatal(err)
	}

	if input.Text() != "" {
		t.Fatalf("shortcut key should not insert text: %q", input.Text())
	}
}

func TestTextInputStopsPropagationWhenEditing(t *testing.T) {
	setTestApplication(t, &editorTypography{})
	win := testWindowWithSurface(&window{})
	root := newTestWidget()
	input := NewTextInput()
	root.AddChild(input)
	win.SetWidget(root)
	if !win.SetFocusedWidget(input) {
		t.Fatal("text input should accept focus")
	}

	var calls []string
	root.AddEventController(newRecordingController("root-bubble", PhaseBubble, &calls, nil))

	input.SetText("a")
	dispatchKey(t, win, events.KeyBackspace, 0)
	assertStrings(t, calls, nil)
	if input.Text() != "" {
		t.Fatal("editing key should delete text")
	}

	if err := win.DispatchEvent(events.KeyEvent{
		EventType: events.KeyDown,
		Key:       events.KeyA,
		Modifiers: textCommandModifier(),
	}); err != nil {
		t.Fatal(err)
	}
	// Ctrl+A is now an implemented selection command and is consumed.
	assertStrings(t, calls, nil)
	dispatchKey(t, win, events.KeyF1, 0)
	assertStrings(t, calls, []string{"root-bubble phase=2 type=9"})
}

func TestTextInputNativeCharactersAndCommandKeys(t *testing.T) {
	tests := []struct {
		name  string
		event events.KeyEvent
		want  string
	}{
		{name: "letter", event: events.KeyEvent{Key: events.KeyA}, want: "a"},
		{name: "shift letter", event: events.KeyEvent{Key: events.KeyA, Modifiers: events.ModifierShift}, want: "A"},
		{name: "digit", event: events.KeyEvent{Key: events.Key1}, want: "1"},
		{name: "shift digit", event: events.KeyEvent{Key: events.Key1, Modifiers: events.ModifierShift}, want: "!"},
		{name: "punctuation", event: events.KeyEvent{Key: events.KeySlash, Modifiers: events.ModifierShift}, want: "?"},
		{name: "numpad", event: events.KeyEvent{Key: events.KeyNumpadDecimal}, want: "."},
		{name: "layout", event: events.KeyEvent{Key: events.KeyA}, want: "q"},
		{name: "AltGr", event: events.KeyEvent{Key: events.KeyQ, Modifiers: events.ModifierControl | events.ModifierAlt}, want: "@"},
		{name: "dead key", event: events.KeyEvent{Key: events.KeyE}, want: "é"},
		{name: "emoji", want: "😀"},
		{name: "shortcut", event: events.KeyEvent{Key: events.KeyA, Modifiers: events.ModifierControl}},
		{name: "function", event: events.KeyEvent{Key: events.KeyF1}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			win := testWindowWithSurface(&window{})
			input := NewTextInput()
			win.SetWidget(input)
			win.SetFocusedWidget(input)
			dispatchKey(t, win, tt.event.Key, tt.event.Modifiers)
			if input.Text() != "" {
				t.Fatal("key event inserted guessed text")
			}
			if tt.want != "" {
				win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: tt.want})
			}
			if input.Text() != tt.want {
				t.Fatalf("native text = %q, want %q", input.Text(), tt.want)
			}
		})
	}
}

func TestTextInputCommitInsertsAtCaret(t *testing.T) {
	input := NewTextInput()
	input.SetText("ac")
	input.SetSelection(TextSelection{Anchor: len("a"), Caret: len("a")})

	input.onCommit(InputMethodCommitRequest{Text: "b"})

	if input.Text() != "abc" {
		t.Fatalf("unexpected text: %q", input.Text())
	}
	if input.Selection().Caret != len("ab") {
		t.Fatalf("unexpected caret: %d", input.Selection().Caret)
	}
}

func TestTextInputSingleLineModelAndEqualReload(t *testing.T) {
	input, win, _ := newInputFixture(t, "a\r\nb\rc\nd")
	if input.Text() != "a b c d" || input.model.LineCount() != 1 {
		t.Fatal("line breaks were not normalized to spaces")
	}
	if _, exposesModel := any(input).(interface{ SetModel(*TextModel) }); exposesModel {
		t.Fatal("TextInput must not expose the multiline model setter")
	}
	if _, scrollable := any(input).(Scrollable); scrollable || len(input.Children()) != 0 {
		t.Fatal("TextInput became a nested/scrollable TextView")
	}
	input.SetSelection(TextSelection{Anchor: 1, Caret: 3})
	win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodPreedit, Text: "中\n文", Caret: 4})
	composition, rev := input.preedit, input.model.Revision()
	input.SetText("a\r\nb\rc\nd")
	if input.preedit != composition || input.Selection() != (TextSelection{Anchor: 1, Caret: 3}) || input.model.Revision() != rev {
		t.Fatal("equal normalized SetText disturbed selection/composition")
	}
	if composition.Text() != "中 文" || composition.Caret() != 4 || input.displayLineCount() != 1 {
		t.Fatalf("multiline composition escaped the single-line projection: %+v", composition)
	}
	win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "X\r\nY"})
	if input.Text() != "aX Y c d" {
		t.Fatalf("composition replacement = %q", input.Text())
	}
	dispatchKey(t, win, events.KeyZ, textCommandModifier())
	if input.Text() != "a b c d" || input.Selection() != (TextSelection{Anchor: 1, Caret: 3}) {
		t.Fatal("single undo did not restore replacement and selection")
	}
	input.SetText("new")
	if input.model.CanUndo() || input.model.CanRedo() || input.Selection() != (TextSelection{Anchor: 3, Caret: 3}) {
		t.Fatal("changed SetText did not reset history/caret")
	}
}

func TestTextInputHorizontalRevealAndStableGeometry(t *testing.T) {
	input, win, typo := newInputFixture(t, strings.Repeat("x", 100))
	before := input.Measure(layout.Unbounded())
	caret, _ := input.caretRect()
	if input.offset.X <= 0 || caret.X-input.offset.X < input.padding.Left || caret.X+caret.Width-input.offset.X > input.Rect().Width-input.padding.Right {
		t.Fatalf("end caret not horizontally visible: caret=%v offset=%v", caret, input.offset)
	}
	count := len(typo.calls)
	for range 5 {
		input.Paint(&testTextInputPainter{})
		input.Measure(layout.Unbounded())
	}
	if len(typo.calls) != count {
		t.Fatal("stable frames reallocated single-line layouts")
	}
	dispatchKey(t, win, events.KeyHome, 0)
	input.Arrange(input.Rect())
	if input.offset.X != 0 {
		t.Fatal("Home did not restore the start")
	}
	input.SetText("中")
	input.Arrange(input.Rect())
	after := input.Measure(layout.Unbounded())
	if input.offset.X != 0 || before != after {
		t.Fatalf("content changed line geometry: before=%+v after=%+v offset=%v", before, after, input.offset)
	}
}

func TestTextInputSubmitReadOnlyAndSnapshot(t *testing.T) {
	input, win, _ := newInputFixture(t, "abc")
	submits := 0
	input.ConnectSubmit(func() { submits++ })
	dispatchKey(t, win, events.KeyEnter, 0)
	if submits != 1 || input.Text() != "abc" {
		t.Fatal("Enter inserted text instead of submitting")
	}
	input.SetReadOnly(true)
	if win.activeIM != nil {
		t.Fatal("readonly field retained native input binding")
	}
	dispatchKey(t, win, events.KeyBackspace, 0)
	dispatchKey(t, win, events.KeyA, textCommandModifier())
	info := input.Snapshot()
	if info.Role != RoleTextInput || info.Text != "abc" || info.TextEditing == nil || !info.TextEditing.ReadOnly || info.TextEditing.Selection != (TextSelection{Anchor: 0, Caret: 3}) {
		t.Fatalf("readonly editing state not exposed: %+v", info)
	}
	input.SetReadOnly(false)
	input.ConnectSubmit(func() { win.SetWidget(nil) })
	dispatchKey(t, win, events.KeyEnter, 0)
	if !input.suspended || input.blinkTimer != nil {
		t.Fatal("submit continued after unmount")
	}
}

func TestTextInputPasteAndDetachedSetText(t *testing.T) {
	input, win, _ := newInputFixture(t, "abc")
	clip := &editorClipboard{}
	App.(*application).clipboard = clip
	input.SetSelection(TextSelection{Anchor: 1, Caret: 2})
	dispatchKey(t, win, events.KeyV, textCommandModifier())
	clip.pending("1\r\n2\n3", nil)
	if input.Text() != "a1 2 3c" {
		t.Fatalf("paste = %q", input.Text())
	}
	dispatchKey(t, win, events.KeyZ, textCommandModifier())
	if input.Text() != "abc" || input.Selection() != (TextSelection{Anchor: 1, Caret: 2}) {
		t.Fatal("paste undo split or lost selection")
	}
	dispatchKey(t, win, events.KeyV, textCommandModifier())
	win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodPreedit, Text: "x", Caret: 1})
	clip.pending("stale", nil)
	if input.Text() != "abc" || input.preedit == nil {
		t.Fatal("stale paste changed composition")
	}
	win.SetWidget(nil)
	changes := 0
	input.ConnectText(func(string) { changes++ })
	input.SetText("detached\ntext")
	if changes != 1 || input.Text() != "detached text" {
		t.Fatal("detached setter did not notify")
	}
	win.SetWidget(input)
	input.Arrange(input.Rect())
	if input.Selection().Caret != len(input.Text()) || input.displayParagraph(0) != input.Text() {
		t.Fatal("reattachment did not restore current private model")
	}
}

// The initial e + combining mark form one supplied Cluster, not two runes.
type combinedInputTypography struct{ editorTypography }

func (c *combinedInputTypography) NewTextLayout(text string, f typography.TextFormat, width, height float32) (typography.TextLayout, error) {
	l, err := c.editorTypography.NewTextLayout(text, f, width, height)
	if text == "e\u0301x" {
		p := l.(*testTextLayout)
		p.clusters = []typography.TextCluster{
			{Start: 0, Length: 3, X: 0, Width: 10, Height: 20},
			{Start: 3, Length: 1, X: 10, Width: 10, Height: 20},
		}
		p.lines[0].Width, p.measureSize.Width = 20, 20
	}
	return l, err
}

func TestTextInputNeverSplitsSuppliedCluster(t *testing.T) {
	setTestApplication(t, &combinedInputTypography{})
	input := NewTextInput()
	input.SetText("e\u0301x")
	win := testWindowWithSurface(&window{})
	win.SetWidget(input)
	t.Cleanup(func() { win.SetWidget(nil) })
	win.SetFocusedWidget(input)
	input.Arrange(geometry.Rect(0, 0, 100, 40))
	input.SetSelection(TextSelection{Anchor: 1, Caret: 1})
	if input.Selection() != (TextSelection{}) {
		t.Fatal("setter split the combining Cluster")
	}
	dispatchKey(t, win, events.KeyArrowRight, 0)
	if input.Selection().Caret != 3 {
		t.Fatal("arrow split the combining Cluster")
	}
	dispatchKey(t, win, events.KeyBackspace, 0)
	if input.Text() != "x" {
		t.Fatalf("delete split the Cluster: %q", input.Text())
	}
	dispatchKey(t, win, events.KeyZ, textCommandModifier())
	if input.Text() != "e\u0301x" || input.Selection().Caret != 3 {
		t.Fatal("undo lost the Cluster selection")
	}
}

type baselineInputTypography struct{ editorTypography }

func (c *baselineInputTypography) NewTextLayout(text string, f typography.TextFormat, width, height float32) (typography.TextLayout, error) {
	l, err := c.editorTypography.NewTextLayout(text, f, width, height)
	p := l.(*testTextLayout)
	p.lines[0].Baseline = 14
	if text == textInputHeightSample {
		p.lines[0].Height, p.lines[0].Baseline, p.measureSize.Height = 28, 22, 28
	}
	return l, err
}

func TestTextInputPaintMatchesStableMeasuredBaseline(t *testing.T) {
	setTestApplication(t, &baselineInputTypography{})
	input := NewTextInput()
	input.SetText("abc")
	m := input.Measure(layout.Unbounded())
	if !m.HasBaseline || m.Baseline != 26 {
		t.Fatalf("stable sample baseline = %+v", m)
	}
	for _, extra := range []float32{0, 20} {
		input.Arrange(geometry.Rect(0, 0, m.Width, m.Height+extra))
		p := &testTextInputPainter{}
		input.Paint(p)
		lines, _ := p.textLayout.MeasureMetrics()
		if got := p.textOrigin.Y + lines[0].Baseline; got != m.Baseline+extra/2 {
			t.Fatalf("glyph baseline %g != measured baseline %g + centering %g", got, m.Baseline, extra/2)
		}
	}
}

type changingInputTypography struct {
	editorTypography
	joined bool
}

func (c *changingInputTypography) NewTextLayout(text string, f typography.TextFormat, width, height float32) (typography.TextLayout, error) {
	l, err := c.editorTypography.NewTextLayout(text, f, width, height)
	if c.joined && text == "fi" {
		p := l.(*testTextLayout)
		p.clusters = []typography.TextCluster{{Start: 0, Length: 2, Width: 10, Height: 20}}
		p.lines[0].Width, p.measureSize.Width = 10, 10
	}
	return l, err
}

func TestTextInputCommandRespectsChangedFontClusters(t *testing.T) {
	for _, unmount := range []bool{false, true} {
		t.Run(fmt.Sprintf("unmount=%t", unmount), func(t *testing.T) {
			typo := &changingInputTypography{}
			setTestApplication(t, typo)
			input := NewTextInput()
			input.SetText("fi")
			win := testWindowWithSurface(&window{})
			win.SetWidget(input)
			t.Cleanup(func() { win.SetWidget(nil) })
			win.SetFocusedWidget(input)
			input.SetSelection(TextSelection{Anchor: 1, Caret: 1})
			typo.joined = true
			App.(*application).SetStyleSheet(textStyleSheet(20, color.Black))
			input.SetStyleName("text-input")
			if unmount {
				input.ConnectSelection(func(TextSelection) { win.SetWidget(nil) })
				win.onInputMethod(platform.InputMethodResult{Kind: platform.InputMethodCommit, Text: "x"})
			} else {
				dispatchKey(t, win, events.KeyBackspace, 0)
			}
			if input.Text() != "fi" || input.Selection() != (TextSelection{}) || input.suspended != unmount {
				t.Fatalf("command split a new Cluster or continued after unmount: text=%q selection=%+v suspended=%t", input.Text(), input.Selection(), input.suspended)
			}
		})
	}
}

// Input focus chrome.

func TestTextInputFocusVisibleKeepsOwnBorder(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		t.Run(fmt.Sprintf("%gx", scale), func(t *testing.T) {
			_, win, _ := newEditorFixture(t, "")
			backend, err := software.NewPainter(&widgetRenderSurface{})
			if err != nil {
				t.Fatal(err)
			}
			defer backend.Destroy()
			win.painter = backend
			input := NewTextInput()
			win.SetWidget(input)
			defer win.SetWidget(nil)
			input.Arrange(geometry.Rect(0, 0, 80, 30))
			border := color.RGBA{R: 70, G: 130, B: 220, A: 255}
			App.SetStyleSheet(style.Sheet(append(DefaultStyleRules(),
				style.Name("text-input").State(style.Focused).BorderColor(border).BorderWidth(2),
				// Deliberately conflicting rules must not add a second focus pass
				// or replace the editor's existing Focused border.
				style.Name("text-input").State(style.FocusVisible).BorderColor(color.Black).BorderWidth(6),
				style.Name("text-input").Part("focus").State(style.FocusVisible).BorderColor(color.Black).BorderWidth(6),
			)...))
			win.SetFocusedWidget(input)
			for _, keyboard := range []bool{false, true} {
				if keyboard {
					editorKey(t, win, events.KeyTab, 0)
				}
				if input.FocusVisible() != keyboard {
					t.Fatalf("unexpected input mode: keyboard=%v hint=%v", keyboard, input.FocusVisible())
				}
				img, err := RenderWidget(input, scale)
				if err != nil {
					t.Fatal(err)
				}
				// Straight top edge at 0/1 DIP must be exactly the opaque 2 DIP
				// editor border; 2 DIP and the center must stay white. No glyphs,
				// corners or caret are sampled; premultiplied sRGB bytes, no tolerance.
				for _, y := range []int{0, 1, 2, 15} {
					want := border
					if y >= 2 {
						want = color.RGBA{R: 255, G: 255, B: 255, A: 255}
					}
					got := color.RGBAModel.Convert(img.At(40*int(scale), y*int(scale))).(color.RGBA)
					if got != want {
						t.Fatalf("keyboard=%v y=%d DIP pixel=%v want=%v", keyboard, y, got, want)
					}
				}
			}
		})
	}
}

// Horizontal caret reveal.

func TestTextInputCaretRevealReusesMetrics(t *testing.T) {
	_, _, win, typo := longWrappedEditor(t)
	input := NewTextInput()
	input.SetText(strings.Repeat("abcdefghij", 100))
	win.SetWidget(input)
	win.SetFocusedWidget(input)
	settleEditorLayout(t, win)
	p := input.paragraphs[0].layout.(*testTextLayout)
	calls, layouts := p.metricsCalls, len(typo.calls)
	for _, key := range []events.Key{events.KeyHome, events.KeyEnd, events.KeyArrowLeft} {
		editorKey(t, win, key, 0)
		if win.layoutDirty || p.metricsCalls != calls || len(typo.calls) != layouts {
			t.Fatal("single-line navigation remeasured text")
		}
		rect, ok := input.caretRect()
		if !ok || rect.X < input.offset.X || rect.X+rect.Width > input.offset.X+input.viewport.Width {
			t.Fatal("single-line caret reveal lost horizontal scrolling")
		}
	}
}

func TestTextInputAsymmetricPadding(t *testing.T) {
	typo := &testTypography{
		measureSize: geometry.Size{Width: 30, Height: 18},
		lines: []typography.TextLine{
			{Start: 0, Length: len(textInputHeightSample), Width: 30, Height: 18, Baseline: 14},
		},
	}
	setTestApplication(t, typo)
	input := NewTextInput()
	input.SetPadding(geometry.Insets{Left: 10, Top: 2, Right: 6, Bottom: 5})
	input.SetText("ab")

	measured := input.Measure(layout.Loose(geometry.Size{Width: 300, Height: 100}))
	if measured.Size.Height != 25 || !measured.HasBaseline || measured.Baseline != 16 {
		t.Fatalf("asymmetric text input measure = %+v", measured)
	}
	input.Arrange(geometry.Rect(0, 0, 100, 25))

	painter := new(testTextInputPainter)
	input.Paint(painter)
	if painter.textOrigin != (geometry.Point{X: 10, Y: 2}) {
		t.Fatalf("asymmetric text origin = %+v", painter.textOrigin)
	}
	if painter.clipRect != geometry.Rect(10, 2, 84, 18) {
		t.Fatalf("asymmetric text clip = %+v", painter.clipRect)
	}
}

// 掩码排版只包含替代字符，几何使用原文 UTF-8 坐标而非掩码字节坐标。
func TestTextInputObscuredGeometryHistoryAndSnapshot(t *testing.T) {
	typo := &editorTypography{}
	setTestApplication(t, typo)
	input := NewTextInput()
	input.SetObscureChar('*')
	input.SetObscured(true)
	secret := "é中👨‍👩‍👧‍👦"
	input.SetText(secret)
	win := testWindowWithSurface(&window{})
	win.SetWidget(input)
	t.Cleanup(func() { win.SetWidget(nil) })
	input.Arrange(geometry.Rect(0, 0, 160, 32))
	win.SetFocusedWidget(input)
	input.SetSelection(TextSelection{})
	input.Paint(&testTextInputPainter{})
	p := input.paragraph(0)
	if p.layout.Text() != "***" || input.Text() != secret {
		t.Fatal("原文送入了排版，或模型被替换")
	}
	for _, end := range []int{3, 6, len(secret)} {
		editorKey(t, win, events.KeyArrowRight, 0)
		if input.Selection().Caret != end {
			t.Fatal("掩码命中未映射回原文边界", input.Selection(), end)
		}
	}
	editorKey(t, win, events.KeyBackspace, 0)
	if input.Text() != "é中" {
		t.Fatal("删除拆开了 Emoji 字素", input.Text())
	}
	editorKey(t, win, events.KeyZ, textCommandModifier())
	if input.Text() != secret {
		t.Fatal("掩码编辑历史没有保存原文")
	}
	input.SetSelection(TextSelection{Anchor: 3, Caret: 6})
	snapshot := input.Snapshot()
	if snapshot.Text != "" || snapshot.TextEditing.VisibleText != "" || !snapshot.TextEditing.Obscured || snapshot.TextEditing.Length != len(secret) || snapshot.TextEditing.Selection != input.Selection() {
		t.Fatal("掩码快照泄露正文或破坏源坐标", snapshot)
	}
	selection := input.Selection()
	revision := input.model.Revision()
	native := input.paragraph(0).layout.(*testTextLayout)
	input.SetObscured(false)
	if !native.destroyed || input.model.Revision() != revision || input.Selection() != selection || !input.model.CanRedo() {
		t.Fatal("切换模式未释放排版，或改变模型／历史／选区")
	}
	input.Paint(&testTextInputPainter{})
	if input.paragraph(0).layout.Text() != secret || input.Snapshot().Text != secret {
		t.Fatal("退出遮蔽未恢复普通语义")
	}
}

// 密码模式禁止复制和剪切；预编辑同样遮蔽且候选位置来自映射几何。
func TestTextInputObscuredClipboardAndPreedit(t *testing.T) {
	setTestApplication(t, &editorTypography{})
	clip := &editorClipboard{text: "keep"}
	App.(*application).clipboard = clip
	input := NewTextInput()
	input.SetObscured(true)
	input.SetText("é中")
	win := testWindowWithSurface(&window{})
	win.SetWidget(input)
	t.Cleanup(func() { win.SetWidget(nil) })
	input.Arrange(geometry.Rect(0, 0, 160, 32))
	win.SetFocusedWidget(input)
	input.SetSelection(TextSelection{Anchor: 0, Caret: len(input.Text())})
	for _, key := range []events.Key{events.KeyC, events.KeyX} {
		editorKey(t, win, key, textCommandModifier())
		if clip.text != "keep" || input.Text() != "é中" {
			t.Fatal("遮蔽控件执行了复制／剪切")
		}
	}
	input.SetSelection(TextSelection{Anchor: 6, Caret: 6})
	input.im.emitPreedit("候选", len("候"))
	input.Paint(&testTextInputPainter{})
	if input.paragraph(0).layout.Text() != "••••" {
		t.Fatal("预编辑没有遮蔽")
	}
	caret, ok := input.caretRect()
	if !ok || caret.X != input.Padding().Left+30 {
		t.Fatal("原生候选位置不在掩码预编辑光标处", caret)
	}
	info := input.Snapshot().TextEditing
	if info.Preedit == nil || info.Preedit.Text != "" || info.Preedit.Caret != 3 || info.VisibleText != "" {
		t.Fatal("快照暴露预编辑文本或偏移错误", info)
	}
	input.im.emitCommit(InputMethodCommitRequest{Text: "文", Composed: true})
	if input.Text() != "é中文" {
		t.Fatal("组合提交未保留真实文本")
	}
	input.SetInputFilter(textedit.DigitsOnly())
	editorKey(t, win, events.KeyV, textCommandModifier())
	clip.pending("12", nil)
	if input.Text() != "é中文12" {
		t.Fatal("遮蔽控件不能粘贴")
	}
}

func textSelectionClick(t *testing.T, win *window, point geometry.Point) {
	t.Helper()
	editorPointer(t, win, events.PointerDown, point, 0)
	editorPointer(t, win, events.PointerUp, point, 0)
}

// 固定时钟只控制连续点击判定；所有输入仍经过Window.DispatchEvent。
func multiclickFixture(t *testing.T, single bool) (*textEditor, *window, *time.Time) {
	t.Helper()
	var editor *textEditor
	var win *window
	if single {
		v, w, _ := newInputFixture(t, "one two")
		v.Arrange(geometry.Rect(0, 0, 240, 40))
		v.SetSelection(TextSelection{})
		editor, win = v.textEditor, w
	} else {
		v, w, _ := newEditorFixture(t, "one two\nend")
		editor, win = v.textEditor, w
	}
	now := time.Unix(100, 0)
	editor.input.now = func() time.Time { return now }
	return editor, win, &now
}

func TestTextEditorMultiClickSequenceAndSignals(t *testing.T) {
	for _, single := range []bool{false, true} {
		t.Run(map[bool]string{false: "TextView", true: "TextInput"}[single], func(t *testing.T) {
			e, win, now := multiclickFixture(t, single)
			point := geometry.Point{X: 24, Y: 20}
			end := 8
			if single {
				end = 7
			}
			changes := 0
			e.connectSelection(func(TextSelection) { changes++ })
			for i, want := range []TextSelection{{Anchor: 2, Caret: 2}, {Anchor: 0, Caret: 3}, {Anchor: 0, Caret: end}, {Anchor: 2, Caret: 2}} {
				textSelectionClick(t, win, point)
				if e.selection != want || changes != i+1 || e.owner.Snapshot().TextEditing.Selection != want {
					t.Fatalf("第%d击选区/信号=%+v/%d，预期%+v/%d", i+1, e.selection, changes, want, i+1)
				}
				*now = now.Add(100 * time.Millisecond)
			}
		})
	}
}

func TestTextEditorMultiClickResetsAfterInterruption(t *testing.T) {
	for _, name := range []string{"超时", "时钟回退", "远处", "拖动返回", "键盘", "滚轮", "失焦", "禁用", "卸载", "模型替换", "正文修改", "次键"} {
		t.Run(name, func(t *testing.T) {
			e, win, now := multiclickFixture(t, false)
			point := geometry.Point{X: 24, Y: 8}
			textSelectionClick(t, win, point)
			*now = now.Add(100 * time.Millisecond)
			editorPointer(t, win, events.PointerDown, point, 0)
			if e.selection != (TextSelection{Caret: 3}) {
				t.Fatal("前置双击没有选词")
			}
			if name == "拖动返回" {
				editorPointer(t, win, events.PointerMove, geometry.Point{X: 54, Y: 8}, 0)
				editorPointer(t, win, events.PointerMove, point, 0)
			}
			editorPointer(t, win, events.PointerUp, point, 0)
			*now = now.Add(100 * time.Millisecond)
			switch name {
			case "超时":
				*now = now.Add(501 * time.Millisecond)
			case "时钟回退":
				*now = now.Add(-time.Second)
			case "远处":
				point.X = 44
			case "键盘":
				editorKey(t, win, events.KeyHome, 0)
			case "滚轮":
				_ = win.DispatchEvent(events.WheelEvent{})
			case "失焦":
				win.SetFocusedWidget(nil)
			case "禁用":
				e.owner.SetEnabled(false)
				e.owner.SetEnabled(true)
			case "卸载":
				win.SetWidget(nil)
				win.SetWidget(e.owner)
				e.owner.Arrange(geometry.Rect(0, 0, 209, 108))
			case "模型替换":
				e.setModel(NewTextModel("one two\nend"))
			case "正文修改":
				if err := e.model.Replace(TextRange{Start: 10, End: 11}, "!"); err != nil {
					t.Fatal(err)
				}
			case "次键":
				// 只派发次键按下；本fixture没有原生菜单宿主。
				_ = win.DispatchEvent(events.PointerEvent{EventType: events.PointerDown, Button: events.PointerButtonMiddle, Position: point})
				_ = win.DispatchEvent(events.PointerEvent{EventType: events.PointerUp, Button: events.PointerButtonMiddle, Position: point})
			}
			win.SetFocusedWidget(e.owner)
			textSelectionClick(t, win, point)
			want := TextSelection{Anchor: 2, Caret: 2}
			if name == "远处" {
				want = TextSelection{Anchor: 4, Caret: 4}
			}
			if e.selection != want {
				t.Fatalf("%s后沿用了多击历史：%+v，预期%+v", name, e.selection, want)
			}
		})
	}
}

// 第二次按下后，原地和词内轻微移动不能把整词退回按字符选择。
// 固定排版为10 DIP字格；输入经正常分发，预期为独立的UTF-8字节范围。
func TestTextEditorDoubleClickDragPreservesWord(t *testing.T) {
	for _, single := range []bool{false, true} {
		t.Run(map[bool]string{false: "TextView", true: "TextInput"}[single], func(t *testing.T) {
			e, win, _ := multiclickFixture(t, single)
			e.model.SetText("one two three")
			e.owner.Arrange(geometry.Rect(0, 0, 240, 108))
			point := geometry.Point{X: 64, Y: 20}
			textSelectionClick(t, win, point)
			editorPointer(t, win, events.PointerDown, point, 0)
			changes := 0
			e.connectSelection(func(TextSelection) { changes++ })
			for i, step := range []struct {
				x    float32
				want TextSelection
			}{
				{64, TextSelection{Anchor: 4, Caret: 7}},
				{65, TextSelection{Anchor: 4, Caret: 7}},
				{44, TextSelection{Anchor: 4, Caret: 7}},
				{74, TextSelection{Anchor: 4, Caret: 7}},
				{104, TextSelection{Anchor: 4, Caret: 13}},
				{14, TextSelection{Anchor: 7, Caret: 0}},
				{64, TextSelection{Anchor: 4, Caret: 7}},
			} {
				editorPointer(t, win, events.PointerMove, geometry.Point{X: step.x, Y: 20}, 0)
				if e.selection != step.want || e.owner.Snapshot().TextEditing.Selection != step.want {
					t.Fatalf("步骤%d选区=%+v，预期%+v", i, e.selection, step.want)
				}
				if i < 4 && changes != 0 {
					t.Fatal("词内重复输入发出了选区改变")
				}
			}
			editorPointer(t, win, events.PointerUp, point, 0)
			if e.input.CapturingPointer() || win.dispatcher.captureTarget != nil || e.model.Text() != "one two three" {
				t.Fatal("拖选后捕获未释放或修改了正文")
			}
		})
	}
}

func TestTextEditorDoubleClickUnicodeAndObscuredWords(t *testing.T) {
	for _, single := range []bool{false, true} {
		for _, tc := range []struct {
			name, text string
			x, next    float32
			end, total int
		}{
			{"多字节", "one café two", 64, 114, 9, 13},
			{"组合字符", "one e\u0301 two", 54, 94, 7, 11},
			{"emoji", "one 👩‍💻 two", 64, 104, 15, 19},
		} {
			t.Run(fmt.Sprintf("single=%t/%s", single, tc.name), func(t *testing.T) {
				e, win, _ := multiclickFixture(t, single)
				e.model.SetText(tc.text)
				e.owner.Arrange(geometry.Rect(0, 0, 260, 108))
				point := geometry.Point{X: tc.x, Y: 20}
				textSelectionClick(t, win, point)
				editorPointer(t, win, events.PointerDown, point, 0)
				for _, step := range []struct {
					x    float32
					want TextSelection
				}{
					{tc.x, TextSelection{Anchor: 4, Caret: tc.end}},
					{tc.next, TextSelection{Anchor: 4, Caret: tc.total}},
					{14, TextSelection{Anchor: tc.end, Caret: 0}},
					{tc.x, TextSelection{Anchor: 4, Caret: tc.end}},
				} {
					editorPointer(t, win, events.PointerMove, geometry.Point{X: step.x, Y: 20}, 0)
					if e.selection != step.want {
						t.Fatalf("x=%g选区=%+v，预期%+v", step.x, e.selection, step.want)
					}
				}
				editorPointer(t, win, events.PointerUp, point, 0)
			})
		}
	}
	for _, mode := range []string{"只读", "遮蔽"} {
		t.Run(mode, func(t *testing.T) {
			v, win, _ := newInputFixture(t, "one two")
			v.Arrange(geometry.Rect(0, 0, 240, 40))
			v.SetReadOnly(mode == "只读")
			v.SetObscured(mode == "遮蔽")
			point := geometry.Point{X: 24, Y: 20}
			textSelectionClick(t, win, point)
			editorPointer(t, win, events.PointerDown, point, 0)
			want := TextSelection{Caret: 3}
			if mode == "遮蔽" {
				want.Caret = 7
			}
			editorPointer(t, win, events.PointerMove, point, 0)
			if v.Selection() != want {
				t.Fatal("微动改变了选词/遮蔽范围", v.Selection(), want)
			}
			editorPointer(t, win, events.PointerUp, point, 0)
		})
	}
}

func TestTextEditorDoubleClickAutoScrollKeepsWholeWords(t *testing.T) {
	v, scroll, win, q, _ := timedEditorFixture(t)
	v.input.now = q.s.now
	point := geometry.Point{X: 14, Y: 28}
	textSelectionClick(t, win, point)
	editorPointer(t, win, events.PointerDown, point, 0)
	if v.Selection() != (TextSelection{Anchor: 4, Caret: 7}) {
		t.Fatal("双击没有选中第二行row", v.Selection())
	}
	editorPointer(t, win, events.PointerMove, geometry.Point{X: 14, Y: 160}, 0)
	before := v.Selection().Caret
	for range 4 {
		q.advance(textScrollInterval)
		q.dispatch(t)
	}
	if scroll.ScrollY() <= 0 || v.Selection().Anchor != 4 || v.Selection().Caret <= before || v.Selection().Caret%4 != 3 {
		t.Fatal("自动滚动未保留初始词或未按词扩选", scroll.ScrollY(), v.Selection())
	}
	editorPointer(t, win, events.PointerUp, point, 0)
	if v.input.CapturingPointer() || v.scrollTimer.Active() {
		t.Fatal("释放后按词自动滚动仍在运行")
	}
}

func TestTextEditorDoubleClickSelectionCallbackInvalidation(t *testing.T) {
	for _, action := range []string{"卸载", "禁用后恢复", "模型替换", "正文修改"} {
		t.Run(action, func(t *testing.T) {
			e, win, _ := multiclickFixture(t, false)
			point := geometry.Point{X: 24, Y: 8}
			textSelectionClick(t, win, point)
			called := false
			e.connectSelection(func(s TextSelection) {
				if called || s != (TextSelection{Caret: 3}) {
					return
				}
				called = true
				switch action {
				case "卸载":
					win.SetWidget(nil)
				case "禁用后恢复":
					e.owner.SetEnabled(false)
					e.owner.SetEnabled(true)
				case "模型替换":
					e.setModel(NewTextModel("new"))
				case "正文修改":
					e.model.SetText("changed")
				}
			})
			editorPointer(t, win, events.PointerDown, point, 0)
			selection := e.selection
			editorPointer(t, win, events.PointerMove, geometry.Point{X: 44, Y: 48}, 0)
			editorPointer(t, win, events.PointerUp, point, 0)
			if !called || e.selection != selection || e.input.CapturingPointer() || win.dispatcher.captureTarget != nil {
				t.Fatal("回调使旧词选区失效后仍继续拖选", e.selection, selection)
			}
		})
	}
}

func TestTextEditorTripleClickLineDragPreservesAnchor(t *testing.T) {
	v, win, _ := newEditorFixture(t, "aa\nbb\ncc\ndd")
	point := geometry.Point{X: 14, Y: 28}
	textSelectionClick(t, win, point)
	textSelectionClick(t, win, point)
	editorPointer(t, win, events.PointerDown, point, 0)
	for _, step := range []struct {
		point geometry.Point
		want  TextSelection
	}{
		{geometry.Point{X: 15, Y: 28}, TextSelection{Anchor: 3, Caret: 6}},
		{geometry.Point{X: 15, Y: 48}, TextSelection{Anchor: 3, Caret: 9}},
		{geometry.Point{X: 15, Y: 68}, TextSelection{Anchor: 3, Caret: 11}},
		{geometry.Point{X: 15, Y: 8}, TextSelection{Anchor: 6, Caret: 0}},
		{geometry.Point{X: 15, Y: 28}, TextSelection{Anchor: 3, Caret: 6}},
	} {
		editorPointer(t, win, events.PointerMove, step.point, 0)
		if v.Selection() != step.want {
			t.Fatalf("整行拖动到%v选区=%+v，预期%+v", step.point, v.Selection(), step.want)
		}
	}
	editorPointer(t, win, events.PointerUp, point, 0)
	if v.input.CapturingPointer() || win.dispatcher.captureTarget != nil {
		t.Fatal("整行拖动结束后仍捕获输入")
	}
}

func TestTextEditorTripleClickThresholds(t *testing.T) {
	for _, tc := range []struct {
		name     string
		interval time.Duration
		distance float32
		triple   bool
	}{
		{"时间边界", 500 * time.Millisecond, 0, true},
		{"超时一纳秒", 500*time.Millisecond + time.Nanosecond, 0, false},
		{"距离边界", 100 * time.Millisecond, 4, true},
		{"距离超限", 100 * time.Millisecond, 5, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, win, now := multiclickFixture(t, false)
			point := geometry.Point{X: 24, Y: 8}
			textSelectionClick(t, win, point)
			*now = now.Add(100 * time.Millisecond)
			textSelectionClick(t, win, point)
			*now = now.Add(tc.interval)
			point.X += tc.distance
			textSelectionClick(t, win, point)
			if tc.triple && e.selection != (TextSelection{Caret: 8}) || !tc.triple && e.selection.Anchor != e.selection.Caret {
				t.Fatalf("多击阈值结果错误：%+v", e.selection)
			}
		})
	}
}

func TestTextEditorTripleClickAutoScrollKeepsWholeLines(t *testing.T) {
	v, scroll, win, q, _ := timedEditorFixture(t)
	v.input.now = q.s.now
	point := geometry.Point{X: 14, Y: 28}
	textSelectionClick(t, win, point)
	textSelectionClick(t, win, point)
	editorPointer(t, win, events.PointerDown, point, 0)
	if v.Selection() != (TextSelection{Anchor: 4, Caret: 8}) {
		t.Fatal("三击没有选中第二行row及LF", v.Selection())
	}
	editorPointer(t, win, events.PointerMove, geometry.Point{X: 14, Y: 160}, 0)
	before := v.Selection().Caret
	for range 4 {
		q.advance(textScrollInterval)
		q.dispatch(t)
	}
	if scroll.ScrollY() <= 0 || v.Selection().Anchor != 4 || v.Selection().Caret <= before || v.Selection().Caret%4 != 0 {
		t.Fatal("自动滚动没有继续整行扩选", scroll.ScrollY(), v.Selection())
	}
	editorPointer(t, win, events.PointerUp, point, 0)
	if v.input.CapturingPointer() || v.scrollTimer.Active() {
		t.Fatal("释放后整行自动滚动仍运行")
	}
}

func TestTextEditorTripleClickSelectionCallbackInvalidation(t *testing.T) {
	for _, action := range []string{"卸载", "禁用后恢复", "模型替换"} {
		t.Run(action, func(t *testing.T) {
			e, win, now := multiclickFixture(t, false)
			point := geometry.Point{X: 24, Y: 8}
			textSelectionClick(t, win, point)
			*now = now.Add(100 * time.Millisecond)
			textSelectionClick(t, win, point)
			called := false
			e.connectSelection(func(s TextSelection) {
				if called || s != (TextSelection{Caret: 8}) {
					return
				}
				called = true
				switch action {
				case "卸载":
					win.SetWidget(nil)
				case "禁用后恢复":
					e.owner.SetEnabled(false)
					e.owner.SetEnabled(true)
				case "模型替换":
					e.setModel(NewTextModel("new"))
				}
			})
			*now = now.Add(100 * time.Millisecond)
			editorPointer(t, win, events.PointerDown, point, 0)
			selection := e.selection
			editorPointer(t, win, events.PointerMove, geometry.Point{X: 44, Y: 48}, 0)
			editorPointer(t, win, events.PointerUp, point, 0)
			if !called || e.selection != selection || e.input.CapturingPointer() || win.dispatcher.captureTarget != nil {
				t.Fatal("选择回调失效后仍沿用旧整行拖动", e.selection, selection)
			}
		})
	}
}

func TestTextEditorMultiClickCanceledPressStartsNewSequence(t *testing.T) {
	e, win, now := multiclickFixture(t, false)
	point := geometry.Point{X: 24, Y: 8}
	textSelectionClick(t, win, point)
	*now = now.Add(100 * time.Millisecond)
	textSelectionClick(t, win, point)
	*now = now.Add(100 * time.Millisecond)
	for _, event := range []events.PointerEvent{
		{EventType: events.PointerDown, Button: events.PointerButtonLeft, Buttons: events.PointerButtonLeftDown, Position: point},
		{EventType: events.PointerMove, Position: point}, // 观察到主键已释放，分发器取消当前手势。
		{EventType: events.PointerUp, Button: events.PointerButtonLeft, Position: point},
	} {
		if err := win.DispatchEvent(event); err != nil {
			t.Fatal(err)
		}
	}
	if e.input.CapturingPointer() || win.dispatcher.captureTarget != nil {
		t.Fatal("取消三击后没有释放捕获")
	}
	*now = now.Add(100 * time.Millisecond)
	textSelectionClick(t, win, point)
	if e.selection != (TextSelection{Anchor: 2, Caret: 2}) {
		t.Fatal("取消后下一击没有重新定位", e.selection)
	}
}

func TestTextEditorMultiClickStopsAfterIMEResetChangesModel(t *testing.T) {
	e, win, _ := multiclickFixture(t, false)
	e.onPreedit("候选", 1)
	e.im = &editorResetIM{InputMethodContext: e.im, onReset: func() {
		e.model.SetText("replacement")
	}}
	editorPointer(t, win, events.PointerDown, geometry.Point{X: 24, Y: 8}, 0)
	if e.model.Text() != "replacement" || e.selection != (TextSelection{}) || e.input.CapturingPointer() || win.dispatcher.captureTarget != nil {
		t.Fatal("IME取消回调改文档后仍按旧命中位置建立选择", e.selection)
	}
}

// 三击必须在第三次按下就选中整条逻辑行；软换行不成为文档边界。
func TestTextEditorTripleClickSelectsLogicalLine(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		point      geometry.Point
		width      float32
		want       TextSelection
	}{
		{"中间行及LF", "aa\n中e\u0301 👩‍💻\nlast", geometry.Point{X: 6, Y: 28}, 209, TextSelection{Anchor: 3, Caret: 22}},
		{"空行及LF", "a\n\nz", geometry.Point{X: 6, Y: 28}, 209, TextSelection{Anchor: 2, Caret: 3}},
		{"末行无LF", "a\nlast", geometry.Point{X: 6, Y: 28}, 209, TextSelection{Anchor: 2, Caret: 6}},
		{"末尾空行", "a\n", geometry.Point{X: 6, Y: 28}, 209, TextSelection{Anchor: 2, Caret: 2}},
		{"软换行", "abcdefghij\nlast", geometry.Point{X: 6, Y: 28}, 58, TextSelection{Anchor: 0, Caret: 11}},
		{"空文档", "", geometry.Point{X: 6, Y: 8}, 209, TextSelection{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v, win, _ := newEditorFixture(t, tc.text)
			v.Arrange(geometry.Rect(0, 0, tc.width, 108))
			revision := v.Model().Revision()
			textSelectionClick(t, win, tc.point)
			textSelectionClick(t, win, tc.point)
			editorPointer(t, win, events.PointerDown, tc.point, 0)
			if v.Selection() != tc.want {
				t.Fatalf("第三次按下选区=%+v，预期%+v", v.Selection(), tc.want)
			}
			editorPointer(t, win, events.PointerUp, tc.point, 0)
			if v.Snapshot().TextEditing.Selection != tc.want || v.Model().Revision() != revision || v.Model().Text() != tc.text || v.input.CapturingPointer() {
				t.Fatal("三击改变正文、遗漏语义选区或未释放捕获")
			}
		})
	}
}

func TestTextInputTripleClickSelectsAll(t *testing.T) {
	for _, mode := range []string{"普通", "只读", "密码"} {
		t.Run(mode, func(t *testing.T) {
			v, win, _ := newInputFixture(t, "one two 中")
			v.Arrange(geometry.Rect(0, 0, 240, 40))
			v.SetSelection(TextSelection{})
			v.SetReadOnly(mode == "只读")
			v.SetObscured(mode == "密码")
			changes := 0
			v.ConnectText(func(string) { changes++ })
			point := geometry.Point{X: 24, Y: 20}
			textSelectionClick(t, win, point)
			textSelectionClick(t, win, point)
			editorPointer(t, win, events.PointerDown, point, 0)
			want := TextSelection{Caret: len("one two 中")}
			if v.Selection() != want {
				t.Fatalf("三击选区=%+v，预期%+v", v.Selection(), want)
			}
			editorPointer(t, win, events.PointerUp, point, 0)
			if changes != 0 || v.Snapshot().TextEditing.Selection != want {
				t.Fatal("三击发出正文变更或遗漏Snapshot选区")
			}
		})
	}
}

// Shared typography and painter doubles.

// setTestApplication 临时替换包级 App，并在测试清理时恢复。
// 调用者不能与其他修改 App 的 fixture 并行执行。
func setTestApplication(t *testing.T, typo typography.Context) {
	t.Helper()
	oldApp := App
	App = &application{typo: typo}
	t.Cleanup(func() {
		App = oldApp
	})
}

type textLayoutCall struct {
	text   string
	format typography.TextFormat
	width  float32
	height float32
}

type testTypography struct {
	measureSize geometry.Size
	lines       []typography.TextLine
	clusters    []typography.TextCluster
	calls       []textLayoutCall
	layouts     []*testTextLayout
}

func (c *testTypography) Name() string {
	return "test"
}

func (c *testTypography) Destroy() {}

func (c *testTypography) SetFontFallback(...string) error { return nil }

func (c *testTypography) AddFont(fontFile string) error {
	return nil
}

func (c *testTypography) NewTextLayout(text string, format typography.TextFormat, width, height float32) (typography.TextLayout, error) {
	c.calls = append(c.calls, textLayoutCall{
		text:   text,
		format: format,
		width:  width,
		height: height,
	})
	layout := &testTextLayout{
		text:        text,
		format:      format,
		width:       width,
		height:      height,
		measureSize: c.measureSize,
		lines:       c.lines,
		clusters:    c.clusters,
	}
	c.layouts = append(c.layouts, layout)
	return layout, nil
}

type testTextLayout struct {
	text         string
	format       typography.TextFormat
	width        float32
	height       float32
	measureSize  geometry.Size
	lines        []typography.TextLine
	clusters     []typography.TextCluster
	destroyed    bool
	resized      func()
	metricsCalls int
	changedSig   signal.Signal0
	destroySig   signal.Signal0
}

func (l *testTextLayout) Destroy() {
	if l.destroyed {
		return
	}
	l.destroyed = true
	l.destroySig.Emit()
}

func (l *testTextLayout) Rasterize(float32, image.Rectangle, []byte) (typography.TextBitmap, error) {
	return typography.TextBitmap{}, nil
}

func (l *testTextLayout) ConnectChanged(fn func()) signal.Handle {
	return l.changedSig.Connect(fn)
}

func (l *testTextLayout) ConnectDestroy(fn func()) signal.Handle {
	return l.destroySig.Connect(fn)
}

func (l *testTextLayout) Text() string {
	return l.text
}

func (l *testTextLayout) Format() typography.TextFormat {
	return l.format
}

func (l *testTextLayout) Size() (maxWidth, maxHeight float32) {
	return l.width, l.height
}

func (l *testTextLayout) SetSize(maxWidth, maxHeight float32) {
	if l.width == maxWidth && l.height == maxHeight {
		return
	}
	l.width = maxWidth
	l.height = maxHeight
	if l.resized != nil {
		l.resized()
	}
	l.changedSig.Emit()
}

func (l *testTextLayout) SetTextAlignment(align typography.TextAlignment) {
	l.format.TextAlign = align
	l.changedSig.Emit()
}

func (l *testTextLayout) SetWrapMode(wrap typography.WrapMode) {
	l.format.WrapMode = wrap
	l.changedSig.Emit()
}

func (l *testTextLayout) SetTabWidth(width float32) { l.format.TabWidth = width }

func (l *testTextLayout) SetTextFont(start, length int, font typography.FontInfo) {
	l.format.Font = font
	l.changedSig.Emit()
}

func (l *testTextLayout) SetTextColor(start, length int, c color.Color) {
	l.format.TextColor = c
	l.changedSig.Emit()
}

func (l *testTextLayout) SetUnderline(start, length int, underline bool) {
	l.changedSig.Emit()
}

func (l *testTextLayout) SetStrikethrough(start, length int, strike bool) {
	l.changedSig.Emit()
}

func (l *testTextLayout) SetPlaceholder(int, *typography.PlaceholderMetrics) {}

func (l *testTextLayout) MeasureSize() (width, height float32) {
	return l.measureSize.Width, l.measureSize.Height
}

func (l *testTextLayout) MeasureMetrics() (lines []typography.TextLine, clusters []typography.TextCluster) {
	l.metricsCalls++
	return l.lines, l.clusters
}

type testLabelPainter struct {
	textOrigin geometry.Point
	textLayout typography.TextLayout
}

func (*testLabelPainter) SetPixelSnap(PixelSnapMode)                         {}
func (p *testLabelPainter) SnapRect(r geometry.Rectangle) geometry.Rectangle { return r }

func (p *testLabelPainter) Save() {}

func (p *testLabelPainter) Restore() {}

func (p *testLabelPainter) PixelScale() float32 { return 1 }

func (p *testLabelPainter) NewImage(src image.Image) (graphics.Image, error) {
	return newTestNativeImage(src), nil
}

func (p *testLabelPainter) IntersectClipRect(rect geometry.Rectangle) {}
func (p *testLabelPainter) SetClipRect(rect geometry.Rectangle)       {}

func (p *testLabelPainter) FillRect(rect geometry.Rectangle, brush graphics.Brush) {}

func (p *testLabelPainter) FillRoundRect(rect geometry.Rectangle, radius float32, brush graphics.Brush) {
}

func (p *testLabelPainter) FillEllipse(center geometry.Point, xRadius, yRadius float32, brush graphics.Brush) {
}

func (p *testLabelPainter) FillPath(path graphics.Path, brush graphics.Brush) {}

func (p *testLabelPainter) DrawLine(p0, p1 geometry.Point, strokeWidth float32, brush graphics.Brush) {
}

func (p *testLabelPainter) DrawRect(rect geometry.Rectangle, strokeWidth float32, brush graphics.Brush) {
}

func (p *testLabelPainter) DrawRoundRect(rect geometry.Rectangle, radius, strokeWidth float32, brush graphics.Brush) {
}

func (p *testLabelPainter) DrawEllipse(center geometry.Point, xRadius, yRadius, strokeWidth float32, brush graphics.Brush) {
}

func (p *testLabelPainter) DrawPath(path graphics.Path, strokeWidth float32, brush graphics.Brush) {
}

func (p *testLabelPainter) DrawTextLayout(origin geometry.Point, layout typography.TextLayout) {
	p.textOrigin = origin
	p.textLayout = layout
}

func (p *testLabelPainter) DrawImage(rect geometry.Rectangle, img graphics.Image) {}

func (p *testLabelPainter) SetTransform(matrix geometry.Transform) {}

func (p *testLabelPainter) DrawBoxShadow(rect geometry.Rectangle, radius geometry.CornerRadius, shadow graphics.BoxShadow) {
}

// Shared input event and painting helpers.

func dispatchKey(t *testing.T, win Window, key events.Key, modifiers events.Modifiers) {
	t.Helper()
	if err := win.DispatchEvent(events.KeyEvent{
		EventType: events.KeyDown,
		Key:       key,
		Modifiers: modifiers,
	}); err != nil {
		t.Fatal(err)
	}
}

type testTextInputPainter struct {
	testLabelPainter
	fillRect            geometry.Rectangle
	fillRadius          float32
	fillBrush           graphics.Brush
	fillPath            graphics.Path
	fillPathBrush       graphics.Brush
	fills               []geometry.Rectangle
	clipRect            geometry.Rectangle
	drawRect            geometry.Rectangle
	drawRadius          float32
	drawRectStrokeWidth float32
	drawRectBrush       graphics.Brush
	drawLines           int
	lineP0              geometry.Point
	lineP1              geometry.Point
	lineStrokeWidth     float32
	lineBrush           graphics.Brush
}

func (p *testTextInputPainter) FillRect(rect geometry.Rectangle, brush graphics.Brush) {
	if len(p.fills) == 0 {
		p.fillRect, p.fillBrush = rect, brush
	}
	p.fills = append(p.fills, rect)
}

func (p *testTextInputPainter) FillPath(path graphics.Path, brush graphics.Brush) {
	p.fillPath, p.fillPathBrush = path, brush
}

func (p *testTextInputPainter) IntersectClipRect(rect geometry.Rectangle) { p.clipRect = rect }
func (p *testTextInputPainter) SetClipRect(rect geometry.Rectangle)       { p.clipRect = rect }

func (p *testTextInputPainter) FillRoundRect(rect geometry.Rectangle, radius float32, brush graphics.Brush) {
	p.fillRect = rect
	p.fillRadius = radius
	p.fillBrush = brush
	p.fills = append(p.fills, rect)
}

func (p *testTextInputPainter) DrawRect(rect geometry.Rectangle, strokeWidth float32, brush graphics.Brush) {
	p.drawRect = rect
	p.drawRectStrokeWidth = strokeWidth
	p.drawRectBrush = brush
}

func (p *testTextInputPainter) DrawRoundRect(rect geometry.Rectangle, radius, strokeWidth float32, brush graphics.Brush) {
	p.drawRect = rect
	p.drawRadius = radius
	p.drawRectStrokeWidth = strokeWidth
	p.drawRectBrush = brush
}

func (p *testTextInputPainter) DrawLine(p0, p1 geometry.Point, strokeWidth float32, brush graphics.Brush) {
	p.drawLines++
	p.lineP0 = p0
	p.lineP1 = p1
	p.lineStrokeWidth = strokeWidth
	p.lineBrush = brush
}

// newInputFixture 使用固定排版，在替身窗口中挂载并聚焦单行编辑器，测试清理时卸载。
func newInputFixture(t *testing.T, text string) (*TextInput, *window, *editorTypography) {
	t.Helper()
	typo := &editorTypography{}
	setTestApplication(t, typo)
	input := NewTextInput()
	input.SetText(text)
	win := testWindowWithSurface(&window{})
	win.SetWidget(input)
	t.Cleanup(func() { win.SetWidget(nil) })
	input.Arrange(geometry.Rect(0, 0, 80, 40))
	win.SetFocusedWidget(input)
	return input, win, typo
}

// Deterministic editor geometry, clipboard and window fixtures.

// Fixture typography has 10 DIP cells and 20 DIP lines. It is deliberately
// independent of editor geometry; shaping/bidi contracts have separate tests.
type editorTypography struct{ testTypography }

func (c *editorTypography) NewTextLayout(text string, format typography.TextFormat, width, height float32) (typography.TextLayout, error) {
	l, _ := c.testTypography.NewTextLayout(text, format, width, height)
	p := l.(*testTextLayout)
	// 固定左对齐且不换行时，宽度变化不能重置派生替身的基线、字宽或连字。
	p.resized = func() {
		if p.format.WrapMode != WrapNone {
			layoutEditorFixture(p)
		}
	}
	layoutEditorFixture(p)
	return p, nil
}

func layoutEditorFixture(p *testTextLayout) {
	text, format, width := p.text, p.format, p.width
	p.lines, p.clusters = nil, nil
	line := typography.TextLine{Height: 20, Baseline: 15}
	x, y := float32(0), float32(0)
	for offset, r := range text {
		if x+10 > width && x > 0 && format.WrapMode != WrapNone {
			line.Length = offset - line.Start
			line.Width = x
			p.lines = append(p.lines, line)
			x, y = 0, y+20
			line = typography.TextLine{Start: offset, Y: y, Height: 20, Baseline: y + 15}
		}
		cluster := typography.TextCluster{Start: offset, Length: utf8.RuneLen(r), X: x, Y: y, Width: 10, Height: 20, LineIndex: len(p.lines)}
		p.clusters = append(p.clusters, cluster)
		x += 10
	}
	line.Length = len(text) - line.Start
	line.Width = x
	p.lines = append(p.lines, line)
	p.measureSize = geometry.Size{Width: x, Height: y + 20}
}

func newEditorFixture(t *testing.T, text string) (*TextView, *window, *editorTypography) {
	t.Helper()
	typo := &editorTypography{}
	setTestApplication(t, typo)
	editor := NewTextView()
	editor.SetModel(NewTextModel(text))
	win := testWindowWithSurface(&window{})
	win.SetWidget(editor)
	editor.Arrange(geometry.Rect(0, 0, 209, 108))
	win.SetFocusedWidget(editor)
	t.Cleanup(func() { win.SetWidget(nil) })
	return editor, win, typo
}

func editorKey(t *testing.T, win *window, key events.Key, modifiers events.Modifiers) {
	t.Helper()
	if err := win.DispatchEvent(events.KeyEvent{EventType: events.KeyDown, Key: key, Modifiers: modifiers}); err != nil {
		t.Fatal(err)
	}
}

type editorClipboard struct {
	Clipboard
	text    string
	pending func(string, error)
}

func (c *editorClipboard) SetText(s string) error { c.text = s; return nil }

func (c *editorClipboard) RequestText(fn func(string, error)) { c.pending = fn }

// timedEditorFixture 组合固定排版和可控计时队列，测试显式推进时间，不使用 sleep。
func timedEditorFixture(t *testing.T) (*TextView, *ScrollView, *window, *timerTestQueue, *editorTypography) {
	t.Helper()
	q := newTimerTestQueue(t)
	typo := &editorTypography{}
	q.app.typo = typo
	old := App
	App = q.app
	t.Cleanup(func() { App = old })
	editor := NewTextView()
	editor.blinkNow = q.s.now
	editor.SetModel(NewTextModel(strings.Repeat("row\n", 100)))
	scroll := NewScrollView()
	scroll.SetChild(editor)
	win := testWindowWithSurface(&window{})
	win.SetWidget(scroll)
	t.Cleanup(func() { win.SetWidget(nil) })
	box := geometry.Rect(0, 0, 220, 108)
	scroll.Measure(layout.Tight(box.Size))
	scroll.Arrange(box)
	win.SetFocusedWidget(editor)
	if err := win.DispatchEvent(events.FocusEvent{Focused: true}); err != nil {
		t.Fatal(err)
	}
	return editor, scroll, win, q, typo
}

// Wrapped editor fixtures and normal pointer dispatch.

func longWrappedEditor(t *testing.T) (*TextView, *ScrollView, *window, *editorTypography) {
	t.Helper()
	v, scroll, win, _, typo := timedEditorFixture(t)
	v.Model().SetText(strings.Repeat("abcdefghij", 1000))
	win.width, win.height = 220, 108
	settleEditorLayout(t, win)
	return v, scroll, win, typo
}

func settleEditorLayout(t *testing.T, win *window) {
	t.Helper()
	for range 8 {
		if !win.layoutDirty {
			return
		}
		win.layoutFrame(win.Widget())
	}
	t.Fatal("editor layout did not settle")
}

func editorPointer(t *testing.T, win *window, kind events.EventType, point geometry.Point, mods events.Modifiers) {
	t.Helper()
	if err := win.DispatchEvent(events.PointerEvent{
		EventType: kind, Position: point, Button: events.PointerButtonLeft, Modifiers: mods,
	}); err != nil {
		t.Fatal(err)
	}
}

func (p *testLabelPainter) ClearPath(path graphics.Path) {}

// 固定 10 DIP 字格、20 DIP 行高的输入，不承担系统字体匹配或原生 shaping。
func newContractContext() (typography.Context, error) { return &contractTypography{}, nil }

type contractTypography struct{ testTypography }

func (c *contractTypography) NewTextLayout(text string, format typography.TextFormat, width, height float32) (typography.TextLayout, error) {
	l, err := c.testTypography.NewTextLayout(text, format, width, height)
	if err != nil {
		return nil, err
	}
	p := l.(*testTextLayout)
	p.resized = func() { layoutContractText(p) }
	layoutContractText(p)
	return &contractTextLayout{p}, nil
}

func layoutContractText(p *testTextLayout) {
	p.lines, p.clusters = nil, nil
	x, y, start := float32(0), float32(0), 0
	finish := func(end int) {
		p.lines = append(p.lines, typography.TextLine{Start: start, Length: end - start, Width: x, Y: y, Height: 20, Baseline: y + 15})
		start, x, y = end, 0, y+20
	}
	rtl := strings.Contains(p.text, "\u202e")
	g := uniseg.NewGraphemes(p.text)
	for g.Next() {
		at, end := g.Positions()
		r, _ := utf8.DecodeRuneInString(g.Str())
		advance := float32(10)
		if unicode.Is(unicode.Cf, r) {
			advance = 0
		}
		if x+advance > p.width && x > 0 && p.format.WrapMode != WrapNone {
			finish(at)
		}
		cluster := typography.TextCluster{Start: at, Length: end - at, X: x, Y: y, Width: advance, Height: 20, LineIndex: len(p.lines)}
		if rtl || p.text == "אבג" || p.text == "אב" {
			cluster.Direction = typography.TextRightToLeft
		}
		p.clusters = append(p.clusters, cluster)
		x += advance
	}
	if p.text == "אבג" || p.text == "אב" {
		for i := range p.clusters {
			p.clusters[i].X = x - p.clusters[i].X - p.clusters[i].Width
		}
	}
	p.measureSize = geometry.Size{Width: x, Height: y + 20}
	finish(len(p.text))
}

type contractTextLayout struct{ *testTextLayout }

// 有色位图只用来检查视口请求和合成，不模拟系统字形；格式色和预乘契约保持一致。
func (l *contractTextLayout) Rasterize(_ float32, region image.Rectangle, buf []byte) (typography.TextBitmap, error) {
	count := region.Dx() * region.Dy() * 4
	if cap(buf) < count {
		buf = make([]byte, count)
	} else {
		buf = buf[:count]
	}
	ink := l.format.TextColor
	if ink == nil {
		ink = color.Black
	}
	r, g, b, a := ink.RGBA()
	for i := 0; i < len(buf); i += 4 {
		buf[i], buf[i+1], buf[i+2], buf[i+3] = byte(r>>8), byte(g>>8), byte(b>>8), byte(a>>8)
	}
	return typography.TextBitmap{Width: region.Dx(), Height: region.Dy(), Stride: region.Dx() * 4, Pixels: buf}, nil
}

func TestTextEditorTouchTapAndSlide(t *testing.T) {
	for _, single := range []bool{false, true} {
		t.Run(fmt.Sprint(single), func(t *testing.T) {
			e, win, _ := multiclickFixture(t, single)
			win.SetFocusedWidget(nil)
			initial := e.selection
			touchInput(t, win, 1, events.PointerDown, 24, 8)
			if win.FocusedWidget() != nil || e.selection != initial || e.input.dragging {
				t.Fatal("触摸按下提前聚焦或选字")
			}
			touchInput(t, win, 1, events.PointerMove, 50, 8)
			touchInput(t, win, 1, events.PointerUp, 50, 8)
			if win.FocusedWidget() != nil || e.selection != initial {
				t.Fatal("滑动改变焦点或选区")
			}
			touchInput(t, win, 2, events.PointerDown, 24, 8)
			touchInput(t, win, 2, events.PointerUp, 24, 8)
			if win.FocusedWidget() != e.owner || e.selection.Caret != 2 || e.selection.Anchor != 2 || e.input.dragging {
				t.Fatalf("轻点没有定位或残留选择拖动：%+v", e.selection)
			}
			initial = e.selection
			touchInput(t, win, 3, events.PointerDown, 44, 8)
			touchInput(t, win, 3, events.PointerMove, 44, 35)
			touchInput(t, win, 3, events.PointerUp, 44, 35)
			if e.selection != initial || e.input.dragging {
				t.Fatal("已聚焦文本仍然抢占滑动选择")
			}
		})
	}
}

func TestTextEditorTouchHold(t *testing.T) {
	for _, single := range []bool{false, true} {
		t.Run(fmt.Sprint(single), func(t *testing.T) {
			e, win, _ := multiclickFixture(t, single)
			// 拖动命中需要窗口裁剪范围，和用例手动分配的编辑器尺寸一致。
			win.width, win.height = e.owner.Rect().Width, e.owner.Rect().Height
			q := newTimerTestQueue(t)
			win.app = q.app
			win.SetFocusedWidget(nil)
			for id, kind := range []events.EventType{events.PointerMove, events.PointerCancel} {
				touchInput(t, win, events.PointerID(id+1), events.PointerDown, 24, 8)
				q.advance(500 * time.Millisecond)
				touchInput(t, win, events.PointerID(id+1), kind, 55, 8)
				if kind == events.PointerMove {
					touchInput(t, win, events.PointerID(id+1), events.PointerUp, 55, 8)
				}
				for len(q.posts) > 0 {
					q.dispatch(t)
				}
				if win.FocusedWidget() != nil || e.input.dragging {
					t.Fatal("滑动或取消后仍触发长按")
				}
			}
			touchInput(t, win, 3, events.PointerDown, 24, 8)
			q.advance(499 * time.Millisecond)
			if win.FocusedWidget() != nil {
				t.Fatal("提前认领长按")
			}
			q.advance(time.Millisecond)
			q.dispatch(t)
			if win.FocusedWidget() != e.owner || e.selection != (TextSelection{Caret: 3}) || !e.input.dragging {
				t.Fatalf("长按未选词 %+v", e.selection)
			}
			touchInput(t, win, 3, events.PointerMove, 55, 8)
			touchInput(t, win, 3, events.PointerUp, 55, 8)
			if e.selection != (TextSelection{Caret: 7}) || e.input.dragging || e.input.gesture != nil {
				t.Fatalf("长按扩选或释放错误 %+v", e.selection)
			}
		})
	}
}

func touchEditorFixture(t *testing.T) (*window, *TextInput, *timerTestQueue) {
	t.Helper()
	w, _, _, _ := overlayFixture(t, 1)
	q := newTimerTestQueue(t)
	w.app.timers = q.s
	w.app.typo = &editorTypography{}
	w.app.clipboard = &editorClipboard{}
	w.focused = true
	v := NewTextInput()
	v.SetText("one two three")
	w.SetWidget(v)
	w.paint()
	return w, v, q
}

func TestTextEditorTouchHandles(t *testing.T) {
	w, v, q := touchEditorFixture(t)
	touchInput(t, w, 1, events.PointerDown, 55, 70)
	q.advance(500 * time.Millisecond)
	q.dispatch(t)
	touchInput(t, w, 1, events.PointerUp, 55, 70)
	w.paint()
	if v.Selection() != (TextSelection{Anchor: 4, Caret: 7}) || v.touch == nil || len(w.Popovers()) < 2 {
		t.Fatalf("长按后选区或手柄不正确 %+v %d %+v", v.Selection(), len(w.Popovers()), v.Rect())
	}
	h := v.touch.anchor
	point := h.popup.bodyInOwner().Center()
	touchInput(t, w, 2, events.PointerDown, point.X, point.Y)
	if v.touch == nil || v.touch.drag != h {
		t.Fatal("起始手柄未捕获触点")
	}
	touchInput(t, w, 2, events.PointerMove, point.X+60, point.Y)
	w.paint()
	touchInput(t, w, 2, events.PointerMove, point.X+70, point.Y)
	touchInput(t, w, 2, events.PointerUp, point.X+70, point.Y)
	if v.Selection() != (TextSelection{Anchor: 7, Caret: 11}) || v.input.dragging || w.FocusedWidget() != v {
		t.Fatalf("跨越固定端点后未保持手指偏移 %+v", v.Selection())
	}
	w.SetFocusedWidget(nil)
	if len(w.Popovers()) != 0 || v.touch != nil {
		t.Fatal("失焦后残留手柄")
	}
	touchInput(t, w, 3, events.PointerDown, 35, 70)
	touchInput(t, w, 3, events.PointerUp, 35, 70)
	w.paint()
	if v.touch == nil || len(w.Popovers()) != 1 {
		t.Fatal("轻点没有插入手柄")
	}
	point = v.touch.caret.popup.bodyInOwner().Center()
	touchInput(t, w, 4, events.PointerDown, point.X, point.Y)
	touchInput(t, w, 4, events.PointerMove, point.X+20, point.Y)
	touchInput(t, w, 4, events.PointerCancel, point.X+20, point.Y)
	if v.Selection() != (TextSelection{Anchor: 5, Caret: 5}) || v.input.dragging {
		t.Fatalf("插入手柄拖动错误 %+v", v.Selection())
	}
	v.SetText("changed")
	if v.touch != nil || len(w.Popovers()) != 0 {
		t.Fatal("文本替换未清理手柄")
	}
}

func TestTouchCaretAndHandle(t *testing.T) {
	w, v, q := touchEditorFixture(t)
	App.SetStyleSheet(style.Sheet(style.Name("text-input").Part("selection-handle").ForegroundColor(color.RGBA{G: 255, A: 255})))
	v.SetText("A中i文W")
	v.blinkNow = q.s.now
	w.paint()
	touchInput(t, w, 1, events.PointerDown, 8, 70)
	touchInput(t, w, 1, events.PointerUp, 8, 70)
	w.paint()
	if v.touch == nil || v.touch.caret == nil {
		t.Fatal("缺少插入点手柄")
	}
	h := v.touch.caret
	caret, ok := v.caretRect()
	if !ok || caret.X != v.Padding().Left || caret.Width != 1 {
		t.Fatal("逻辑光标几何错误", caret)
	}
	im := &paintCaretRecorder{InputMethodContext: v.im}
	v.im = im
	line, drop := new(testTextInputPainter), new(testTextInputPainter)
	v.Paint(line)
	h.Paint(drop)
	if line.drawLines != 1 || line.lineStrokeWidth != 2 || line.lineP0.X != v.Padding().Left+1 || line.lineP1 != h.anchorPoint() || im.rect != caret.Translate(v.offset.Scale(-1)) {
		t.Fatalf("行首光标、手柄与 IME 几何不一致：%+v tip=%v IME=%v", line, h.anchorPoint(), im.rect)
	}
	if line.lineBrush != graphics.RGB(0, 255, 0) || drop.fillPathBrush != line.lineBrush {
		t.Fatal("触摸光标和手柄未共用主题色")
	}
	q.advance(textCaretInterval)
	q.dispatch(t)
	if v.caretVisible {
		t.Fatal("拖动前没有进入闪烁隐藏期")
	}
	point := h.popup.bodyInOwner().Center()
	touchInput(t, w, 2, events.PointerDown, point.X, point.Y)
	if !v.caretVisible || v.blinkTimer.Active() {
		t.Fatal("拖动期间仍在闪烁")
	}
	touchInput(t, w, 2, events.PointerUp, point.X, point.Y)
	if !v.caretVisible || !v.blinkTimer.Active() {
		t.Fatal("释放后未恢复闪烁")
	}
}

func TestTouchToolbarCommands(t *testing.T) {
	w, v, q := touchEditorFixture(t)
	clip := w.app.clipboard.(*editorClipboard)
	touchInput(t, w, 1, events.PointerDown, 55, 70)
	q.advance(500 * time.Millisecond)
	q.dispatch(t)
	touchInput(t, w, 1, events.PointerUp, 55, 70)
	w.paint()
	if v.touch == nil || v.touch.toolbar == nil || !v.touch.toolbar.Visible() || clip.pending != nil {
		t.Fatal("长按未显示菜单或展示菜单时读取了剪贴板")
	}
	if got := v.touchCommands(); !slices.Equal(got, []textEditCommand{textCut, textCopy, textPaste, textSelectAll}) {
		t.Fatal(got)
	}
	click := func(label string) bool {
		p := v.touch.toolbar.(*popover)
		for _, child := range p.Widget().Children() {
			b := child.(*Button)
			if b.Visible() && b.Child().(*Label).Text() == label {
				point := p.toOwner(b.Snapshot().Bounds.Center())
				touchInput(t, w, 2, events.PointerDown, point.X, point.Y)
				touchInput(t, w, 2, events.PointerUp, point.X, point.Y)
				return true
			}
		}
		return false
	}
	if !click(textCopy.menuLabel()) {
		if !click("…") {
			t.Fatal("窄窗口无法进入下一页")
		}
		w.paint()
		if !click(textCopy.menuLabel()) {
			t.Fatal("下一页缺少复制")
		}
	}
	if clip.text != "two" || v.touch != nil || w.FocusedWidget() != v || v.Text() != "one two three" {
		t.Fatalf("复制错误 %q %+v", clip.text, v.touch)
	}
	v.SetText("")
	w.paint()
	touchInput(t, w, 3, events.PointerDown, 55, 70)
	q.advance(500 * time.Millisecond)
	q.dispatch(t)
	touchInput(t, w, 3, events.PointerUp, 55, 70)
	w.paint()
	if v.touch == nil || v.touch.toolbar == nil || !click(textPaste.menuLabel()) || clip.pending == nil {
		t.Fatal("长按空文本没有提供粘贴")
	}
	clip.pending("one two three", nil)
	if v.Text() != "one two three" || v.touch != nil || w.FocusedWidget() != v {
		t.Fatal("粘贴结果或焦点错误")
	}
	w.paint()
	touchInput(t, w, 4, events.PointerDown, 55, 70)
	q.advance(500 * time.Millisecond)
	q.dispatch(t)
	touchInput(t, w, 4, events.PointerUp, 55, 70)
	w.paint()
	if v.touch == nil || v.touch.toolbar == nil || !click("…") {
		t.Fatal("窄窗口缺少溢出入口")
	}
	w.paint()
	for page := 0; page < 4; page++ {
		if click(textSelectAll.menuLabel()) {
			break
		}
		if !click("…") {
			t.Fatal("无法继续翻页")
		}
		w.paint()
	}
	if v.Selection() != (TextSelection{Caret: len(v.Text())}) || v.touch == nil || v.touch.toolbar == nil {
		t.Fatal("全选后未恢复工具栏")
	}
	w.paint()
	if !click(textCut.menuLabel()) || clip.text != "one two three" || v.Text() != "" {
		t.Fatal("剪切没有写入选区并删除文本")
	}
	v.SetText("one two three")
	v.SetSelection(TextSelection{Anchor: 4, Caret: 7})
	v.SetReadOnly(true)
	if got := v.touchCommands(); !slices.Equal(got, []textEditCommand{textCopy, textSelectAll}) {
		t.Fatal(got)
	}
	v.SetObscured(true)
	if got := v.touchCommands(); len(got) != 1 || got[0] != textSelectAll {
		t.Fatal(got)
	}
	v.SetReadOnly(false)
	v.SetSelection(TextSelection{Caret: len(v.Text())})
	if got := v.touchCommands(); len(got) != 1 || got[0] != textPaste {
		t.Fatal(got)
	}
}

// 200×140 的窗口内，表单裁剪高度为 180 的独立滚动文档。
func clippedTextDrag(t *testing.T, top, offset, scale float32) (*window, *timerTestQueue, *TextView, *ScrollView, *ScrollView, geometry.Point) {
	t.Helper()
	w, _, q := touchEditorFixture(t)
	w.inputMethod = &shortcutIMEProbe{}
	v := NewTextView()
	v.SetModel(NewTextModel(strings.Repeat("row\n", 100)))
	outer, inner := NewScrollView(), NewScrollView()
	outer.SetDirection(ScrollVertical)
	inner.SetDirection(ScrollVertical)
	size := geometry.Size{Width: 180, Height: 180}
	inner.SetMinSize(size)
	inner.SetMaxSize(size)
	page := NewFixed()
	page.SetMinSize(geometry.Size{Width: 190, Height: 500})
	page.AddChild(inner)
	page.SetChildPosition(inner, geometry.Point{Y: 100})
	if scale == 1 {
		inner.SetChild(v)
	} else {
		zoom := NewZoom()
		zoom.SetScale(scale)
		zoom.SetChild(v)
		inner.SetChild(zoom)
	}
	outer.SetChild(page)
	w.SetWidget(outer)
	w.paint()
	outer.SetScrollY(100 - top)
	inner.SetScrollY(offset)
	w.paint()
	y := max(top, 0) + 30
	touchInput(t, w, 1, events.PointerDown, 15, y)
	touchInput(t, w, 1, events.PointerUp, 15, y)
	w.paint()
	if v.touch == nil || v.touch.caret == nil {
		t.Fatalf("手柄缺失，%v, %v", v.Snapshot().Bounds, v.Selection())
	}
	p := v.touch.caret.popup.bodyInOwner().Center()
	touchInput(t, w, 2, events.PointerDown, p.X, p.Y)
	if v.touch == nil || v.touch.drag == nil {
		t.Fatalf("拖动未开始，%v", p)
	}
	return w, q, v, inner, outer, p
}

func TestTextEditorTouchDragComposingRegion(t *testing.T) {
	w, q, v, inner, _, p := clippedTextDrag(t, 50, 200, 1)
	touchInput(t, w, 2, events.PointerMove, p.X, 139)
	mark := func() bool {
		start := v.Selection().Caret / 4 * 4
		return w.imClient.Apply(platform.InputMethodResult{Kind: platform.InputMethodMark, Start: start, End: start + 3})
	}
	// Android 键盘在光标跨行后尝试标记光标处的已有单词。
	before := v.Selection()
	if mark() || v.Selection() != before || v.touch == nil || v.touch.drag == nil || v.scrollFrame == nil {
		t.Fatal("标记已有单词打断了手柄拖动")
	}
	q.advance(40 * time.Millisecond)
	w.paint()
	if inner.ScrollY() <= 200 {
		t.Fatal("键盘标记后未继续滚动")
	}
	touchInput(t, w, 2, events.PointerUp, p.X, 139)
	if !mark() || mustIMState(t, w.imClient).ComposingStart < 0 {
		t.Fatal("释放后键盘不能重新标记单词")
	}
}

func TestTextEditorTouchDragSpeed(t *testing.T) {
	w, q, v, inner, outer, p := clippedTextDrag(t, 50, 200, 1)
	// 扩大窗口，保留表单偏移。文本区域下缘为 50 + 180 - 4 = 226 DIP。
	w.height = 340
	w.RequestLayout()
	w.paint()
	if b := v.Snapshot().Bounds; b.Y != 50 || b.Height != 180 {
		t.Fatalf("文档位置错误 %v", b)
	}
	// 同一手势拉远、停留、拉回。每个样本推进 25 ms，行高为 20 DIP。
	for _, tc := range []struct{ distance, lines float32 }{
		{-24, 0}, {-16, 1}, {-8, 2}, {0, 3}, {16, 5}, {32, 8}, {64, 14}, {96, 20}, {104, 20},
		{64, 14}, {32, 8}, {16, 5}, {0, 3}, {-8, 2}, {-16, 1}, {-24, 0},
	} {
		touchInput(t, w, 2, events.PointerMove, p.X, 226+tc.distance)
		for range 2 {
			before := inner.ScrollY()
			q.advance(25 * time.Millisecond)
			w.paint()
			if got := inner.ScrollY() - before; got != tc.lines/2 || outer.ScrollY() != 50 {
				t.Fatalf("距边缘 %g DIP，单帧位移 %g，预期 %g，表单 %g", tc.distance, got, tc.lines/2, outer.ScrollY())
			}
		}
	}
	touchInput(t, w, 2, events.PointerCancel, p.X, 202)
}

func TestTextEditorTouchDragChildrenClip(t *testing.T) {
	w, _, q := touchEditorFixture(t)
	v := NewTextView()
	v.SetModel(NewTextModel(strings.Repeat("row\n", 100)))
	sv := NewScrollView()
	sv.SetChild(v)
	panel := new(testClipPanel)
	panel.mode = ClipChildren
	panel.clip = geometry.Rect(0, 0, 200, 140)
	panel.SetLayoutManager(layout.NewFillLayout())
	panel.AddChild(sv)
	w.SetWidget(panel)
	w.paint()
	touchInput(t, w, 1, events.PointerDown, 15, 30)
	touchInput(t, w, 1, events.PointerUp, 15, 30)
	w.paint()
	if v.touch == nil || v.touch.caret == nil {
		t.Fatal("未显示光标手柄")
	}
	p := v.touch.caret.popup.bodyInOwner().Center()
	touchInput(t, w, 2, events.PointerDown, p.X, p.Y)
	defer touchInput(t, w, 2, events.PointerCancel, p.X, 100)
	// 同一触点只在收窄祖先裁剪后接近可见下缘，布局和视口没有改变。
	for _, bottom := range []float32{140, 100} {
		panel.clip.Height = bottom
		if err := w.RequestPaint(); err != nil {
			t.Fatal(err)
		}
		touchInput(t, w, 2, events.PointerMove, p.X, 100)
		q.advance(50 * time.Millisecond)
		w.paint()
		if (sv.ScrollY() > 0) != (bottom == 100) {
			t.Fatalf("祖先裁剪下缘 %g，实际滚动 %g", bottom, sv.ScrollY())
		}
	}
}

func TestTextEditorTouchDragAvailableSpace(t *testing.T) {
	w, q, _, inner, outer, p := clippedTextDrag(t, 50, 200, 1)
	w.height = 400
	w.RequestLayout()
	w.paint()
	for _, tc := range []struct{ bottom, y, lines float32 }{
		// 文本下缘为 226，停靠键盘改变可继续向外拖动的距离。
		{400, 226, 3}, {274, 242, 8}, {238, 226, 11}, {238, 238, 20},
		// 键盘截到 180，无需触及键盘也能从慢速逐渐加速。
		{180, 156, 0}, {180, 168, 3}, {180, 180, 20},
	} {
		w.safeAreaValid = true
		w.safeArea = geometry.Rect(0, 0, 200, tc.bottom)
		touchInput(t, w, 2, events.PointerMove, p.X, tc.y)
		before := inner.ScrollY()
		q.advance(50 * time.Millisecond)
		w.paint()
		// 每行 20 DIP，50 ms 内移动的 DIP 数与每秒行数相等。
		if got := inner.ScrollY() - before; got != tc.lines || outer.ScrollY() != 50 {
			t.Fatalf("可用下缘 %g，触点 %g，位移 %v，预期 %g", tc.bottom, tc.y, got, tc.lines)
		}
	}
	touchInput(t, w, 2, events.PointerCancel, p.X, 180)
}

func TestTextEditorClippedHandleFrameRate(t *testing.T) {
	for _, hz := range []int{60, 90, 120} {
		t.Run(fmt.Sprint(hz), func(t *testing.T) {
			w, q, v, inner, outer, p := clippedTextDrag(t, 50, 200, 1)
			touchInput(t, w, 2, events.PointerMove, p.X, 140)
			if v.scrollTimer != nil {
				t.Fatal("多行触摸拖动仍使用固定周期计时器")
			}
			start := q.now
			for i := 1; i <= hz/2; i++ {
				q.now = start.Add(time.Second * time.Duration(i) / time.Duration(hz))
				w.paint()
				// 贴窗边缘每秒 20 行，每行 20 DIP。容差覆盖 60 次 float32 累加。
				want := 200 + 400*float32(i)/float32(hz)
				if abs32(inner.ScrollY()-want) > 0.003 || outer.ScrollY() != 50 {
					t.Fatalf("第 %d 帧，内层 %g 预期 %g，外层 %g", i, inner.ScrollY(), want, outer.ScrollY())
				}
			}
			touchInput(t, w, 2, events.PointerUp, p.X, 140)
			stop := inner.ScrollY()
			q.advance(time.Second / 60)
			w.paint()
			if v.scrollFrame != nil || inner.ScrollY() != stop {
				t.Fatal("结束手势后仍在更新")
			}
		})
	}
}

func TestTextEditorClippedHandleJitter(t *testing.T) {
	w, q, v, inner, _, p := clippedTextDrag(t, 50, 200, 1)
	for _, y := range []float32{139, 138.75, 139.25, 138.5, 132} {
		before := inner.ScrollY()
		touchInput(t, w, 2, events.PointerMove, p.X, y)
		q.advance(time.Second / 120)
		w.paint()
		if inner.ScrollY() <= before {
			t.Fatalf("边缘轻微回抖中止了滚动，触点 %g", y)
		}
	}
	touchInput(t, w, 2, events.PointerMove, p.X, 95)
	if v.scrollFrame != nil {
		t.Fatal("离开边缘后未停止")
	}
	touchInput(t, w, 2, events.PointerCancel, p.X, 95)
}

func TestTextEditorClippedHandleTap(t *testing.T) {
	for _, override := range []bool{false, true} {
		t.Run(fmt.Sprint(override), func(t *testing.T) {
			w, _, v, inner, outer, p := clippedTextDrag(t, 50, 200, 1)
			touchInput(t, w, 2, events.PointerCancel, p.X, p.Y)
			if override {
				v.ConnectSelection(func(TextSelection) { outer.SetScrollY(50) })
			}
			touchInput(t, w, 3, events.PointerDown, 75, 130)
			touchInput(t, w, 3, events.PointerUp, 75, 130)
			w.paint()
			// 行底在窗口 134 DIP，水滴需要另 22 DIP。窗口底为 140 DIP。
			want := float32(216)
			if override {
				want = 200
			}
			if inner.ScrollY() != want || outer.ScrollY() != 50 {
				t.Fatalf("点击后的水滴留白或显式定位错误：%g/%g，预期 %g/50", inner.ScrollY(), outer.ScrollY(), want)
			}
		})
	}
}

func TestTextEditorClippedHandleScroll(t *testing.T) {
	for _, tc := range []struct {
		name            string
		top, end, scale float32
	}{
		{"下方裁剪", 50, 139, 1}, {"上方裁剪", -90, 1, 1}, {"两端裁剪", -20, 139, 1},
		{"缩放文档", 50, 139, 1.25}, {"放大上缘", -90, 1, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// 2 倍缩放下也保留足够的上行滚动范围，避免触发首尾接力。
			const start = 400
			w, q, v, inner, outer, p := clippedTextDrag(t, tc.top, start, tc.scale)
			active := func() bool { return v.scrollFrame != nil }
			if active() {
				t.Fatal("仅按下就开始滚动")
			}
			touchInput(t, w, 2, events.PointerMove, p.X, tc.end)
			before := v.Selection()
			for range 8 {
				w.paint()
				r, ok := v.selectionEndpoint(v.Selection().Caret, v.caretUpstream)
				b := widgetCoordinates(v).rect(r)
				if !ok || b.Y < max(0, tc.top) || b.Y+b.Height > min(140, tc.top+180) {
					t.Fatalf("活动端点被裁剪：%v", b)
				}
				if !active() {
					t.Fatal("停在可见边缘未持续滚动")
				}
				q.advance(40 * time.Millisecond)
				w.paint()
			}
			direction := float32(1)
			if tc.end < 70 {
				direction = -1
			}
			if (inner.ScrollY()-start)*direction <= 0 || float32(v.Selection().Caret-before.Caret)*direction <= 0 || outer.ScrollY() != 100-tc.top || v.Selection().Anchor != v.Selection().Caret {
				t.Fatalf("拖动方向或滚动层次错误：%v→%v，内层 %g 外层 %g", before, v.Selection(), inner.ScrollY(), outer.ScrollY())
			}
			middle := (max(0, tc.top) + min(140, tc.top+180)) / 2
			touchInput(t, w, 2, events.PointerMove, p.X, middle)
			if active() {
				t.Fatal("离开边缘后未停止")
			}
			touchInput(t, w, 2, events.PointerUp, p.X, middle)
		})
	}
}

func TestTextEditorClippedHandleDocumentEnd(t *testing.T) {
	for _, bottom := range []bool{false, true} {
		t.Run(fmt.Sprintf("bottom=%t", bottom), func(t *testing.T) {
			top, offset, y, want := float32(-90), float32(0), float32(1), float32(100)
			if bottom {
				// 文档下缘在 140 DIP 时，底部内边距只能容纳水滴的 4 DIP。
				// 外层最多再向上移动 18 DIP，完整露出 22 DIP 水滴。
				top, offset, y, want = 50, 10000, 139, 158
			}
			w, q, v, inner, outer, p := clippedTextDrag(t, top, offset, 1)
			start := inner.ScrollY()
			touchInput(t, w, 2, events.PointerMove, p.X, y)
			for i := 0; i < 30 && v.scrollFrame != nil; i++ {
				q.advance(40 * time.Millisecond)
				w.paint()
			}
			if inner.ScrollY() != start || outer.ScrollY() != want || v.scrollFrame != nil {
				t.Fatalf("到达文档边缘后应仅露出被裁剪区域：内层 %g→%g，外层 %g 预期 %g", start, inner.ScrollY(), outer.ScrollY(), want)
			}
			if row := v.Model().LineAt(v.Selection().Caret); bottom && row != 100 || !bottom && row != 0 {
				t.Fatalf("无法选到首尾行，当前行 %d", row)
			}
			if bottom {
				tip := widgetCoordinates(v).child(v.touch.caret.anchorPoint()).point()
				if tip.Y+22 != 140 {
					t.Fatalf("末行水滴未贴齐窗口底部，尖端 %v", tip)
				}
			}
			touchInput(t, w, 2, events.PointerUp, p.X, y)
		})
	}
}

func TestTextEditorClippedHandleCancel(t *testing.T) {
	for _, tc := range []string{"显式定位", "同值定位", "卸载", "取消", "切换方向", "选区回调定位", "零视口"} {
		t.Run(tc, func(t *testing.T) {
			w, q, v, inner, outer, p := clippedTextDrag(t, -20, 200, 1)
			touchInput(t, w, 2, events.PointerMove, p.X, 139)
			if v.scrollFrame == nil {
				t.Fatal("没有开始滚动")
			}
			switch tc {
			case "显式定位":
				outer.SetScrollY(90)
			case "同值定位":
				inner.SetScrollY(200)
			case "取消":
				touchInput(t, w, 2, events.PointerCancel, p.X, 139)
			case "卸载":
				w.SetWidget(nil)
			case "切换方向":
				touchInput(t, w, 2, events.PointerMove, p.X, 1)
				q.advance(40 * time.Millisecond)
				w.paint()
				if inner.ScrollY() >= 200 {
					t.Fatal("反向拖动未向上滚动")
				}
				touchInput(t, w, 2, events.PointerUp, p.X, 1)
			case "选区回调定位":
				v.ConnectSelection(func(TextSelection) { outer.SetScrollY(80) })
				for range 4 {
					if v.scrollFrame == nil {
						break
					}
					q.advance(40 * time.Millisecond)
					w.paint()
				}
				if outer.ScrollY() != 80 {
					t.Fatal("选区回调的显式滚动被覆盖")
				}
			case "零视口":
				w.height = 0
				q.advance(40 * time.Millisecond)
				w.paint()
				if inner.ScrollY() != 200 {
					t.Fatal("空视口仍滚动")
				}
			}
			if v.scrollFrame != nil {
				t.Fatal("未停止滚动")
			}
		})
	}
}

func TestTextEditorClippedHandleHandoff(t *testing.T) {
	w, q, v, inner, outer, p := clippedTextDrag(t, 50, 0, 1)
	// 重定位到末端前 3 DIP，重新开始一次手势。
	touchInput(t, w, 2, events.PointerCancel, p.X, p.Y)
	limit := inner.Snapshot().MaxScrollY
	inner.SetScrollY(limit - 3)
	w.paint()
	touchInput(t, w, 3, events.PointerDown, 15, 80)
	touchInput(t, w, 3, events.PointerUp, 15, 80)
	w.paint()
	p = v.touch.caret.popup.bodyInOwner().Center()
	touchInput(t, w, 4, events.PointerDown, p.X, p.Y)
	touchInput(t, w, 4, events.PointerMove, p.X, 140)
	q.advance(40 * time.Millisecond)
	w.paint()
	// 20 DIP 行高，每秒 20 行，40ms 只能移动 16 DIP，外层消费剩余的 13 DIP。
	if inner.ScrollY() != limit || outer.ScrollY() != 63 {
		t.Fatalf("内外层重复消费同一次滚动：内层 %g/%g，外层 %g", inner.ScrollY(), limit, outer.ScrollY())
	}
	touchInput(t, w, 4, events.PointerUp, p.X, 140)
}

func TestTextEditorClippedHandleOcclusion(t *testing.T) {
	w, _, v, inner, outer, p := clippedTextDrag(t, 50, 200, 1)
	block := geometry.Rect(0, 85, 175, 35)
	w.panelOcclusion = []geometry.Rectangle{block}
	touchInput(t, w, 2, events.PointerMove, p.X, 120)
	w.paint()
	r, ok := v.selectionEndpoint(v.Selection().Caret, v.caretUpstream)
	b := widgetCoordinates(v).rect(r)
	if !ok || !emptyRect(b.Intersect(block)) || b.Y < 50 || b.Y+b.Height > 140 || inner.ScrollY() == 200 || outer.ScrollY() != 50 {
		t.Fatalf("未就近避开浮动遮挡：%v，内层 %g 外层 %g", b, inner.ScrollY(), outer.ScrollY())
	}
	touchInput(t, w, 2, events.PointerUp, p.X, 120)
}

func TestTextEditorClippedRangeDrag(t *testing.T) {
	for _, tc := range []string{"长按扩选", "首端越过固定端", "末端扩选"} {
		t.Run(tc, func(t *testing.T) {
			w, q, v, inner, outer, p := clippedTextDrag(t, 50, 200, 1)
			touchInput(t, w, 2, events.PointerCancel, p.X, p.Y)
			w.SetFocusedWidget(nil)
			w.paint()
			id := events.PointerID(3)
			touchInput(t, w, id, events.PointerDown, 15, 80)
			q.advance(500 * time.Millisecond)
			q.dispatch(t)
			original := v.Selection()
			if original.Anchor == original.Caret {
				t.Fatal("未选中单词")
			}
			fixed := original.Anchor
			x := float32(15)
			if tc != "长按扩选" {
				touchInput(t, w, id, events.PointerUp, 15, 80)
				w.paint()
				h := v.touch.caret
				if tc == "首端越过固定端" {
					h = v.touch.anchor
					fixed = original.Caret
				}
				point := h.popup.bodyInOwner().Center()
				id++
				touchInput(t, w, id, events.PointerDown, point.X, point.Y)
				if v.touch == nil || v.touch.drag != h {
					t.Fatal("选区手柄未捕获触点")
				}
				x = point.X
			}
			touchInput(t, w, id, events.PointerMove, x, 139)
			before := v.Selection()
			for range 6 {
				q.advance(40 * time.Millisecond)
				w.paint()
			}
			if v.Selection().Anchor != fixed || v.Selection().Caret <= before.Caret || inner.ScrollY() <= 200 || outer.ScrollY() != 50 {
				t.Fatalf("固定端或移动端错误：原选区 %v，拖动 %v→%v，偏移 %g/%g", original, before, v.Selection(), inner.ScrollY(), outer.ScrollY())
			}
			touchInput(t, w, id, events.PointerUp, x, 139)
			if v.input.dragging || v.scrollFrame != nil {
				t.Fatal("释放后仍在扩选")
			}
		})
	}
}

func TestTextEditorClippedHandleResize(t *testing.T) {
	w, q, v, inner, outer, p := clippedTextDrag(t, -20, 200, 1)
	touchInput(t, w, 2, events.PointerMove, p.X, 100)
	if v.scrollFrame != nil {
		t.Fatal("手指在中部时不应滚动")
	}
	// 按住不动，缩小窗口使触点位于下边缘。
	w.height = 100
	w.RequestLayout()
	w.paint()
	if v.scrollFrame == nil {
		t.Fatal("窗口缩小后未重新计算拖动边缘")
	}
	q.advance(40 * time.Millisecond)
	w.paint()
	if inner.ScrollY() <= 200 || outer.ScrollY() != 120 {
		t.Fatalf("窗口缩小后滚动层次错误 %g/%g", inner.ScrollY(), outer.ScrollY())
	}
	w.height = 140
	w.RequestLayout()
	w.paint()
	if v.scrollFrame != nil {
		t.Fatal("恢复窗口后仍在滚动")
	}
	touchInput(t, w, 2, events.PointerUp, p.X, 100)
}

func TestTextEditorTouchHandleScroll(t *testing.T) {
	w, _, q := touchEditorFixture(t)
	view := NewTextView()
	view.SetModel(NewTextModel(strings.Repeat("row\n", 100)))
	scroll := NewScrollView()
	scroll.SetChild(view)
	w.SetWidget(scroll)
	w.paint()
	touchInput(t, w, 1, events.PointerDown, 15, 30)
	q.advance(500 * time.Millisecond)
	q.dispatch(t)
	touchInput(t, w, 1, events.PointerUp, 15, 30)
	w.paint()
	if view.touch == nil || view.touch.caret == nil || view.touch.toolbar == nil || view.Selection() != (TextSelection{Anchor: 4, Caret: 7}) {
		t.Fatalf("长按没有选中第二行 %+v", view.Selection())
	}
	point := view.touch.caret.popup.bodyInOwner().Center()
	touchInput(t, w, 2, events.PointerDown, point.X, point.Y)
	if view.touch == nil || view.touch.toolbar != nil || view.touch.drag == nil {
		t.Fatal("拖动手柄未隐藏菜单或丢失触点")
	}
	touchInput(t, w, 2, events.PointerMove, point.X, 190)
	before := view.Selection()
	for range 4 {
		q.advance(40 * time.Millisecond)
		w.paint()
	}
	if scroll.ScrollY() <= 0 || view.Selection().Anchor != 4 || view.Selection().Caret <= before.Caret {
		t.Fatalf("边缘扩选失败 scroll=%v before=%+v after=%+v", scroll.ScrollY(), before, view.Selection())
	}
	touchInput(t, w, 2, events.PointerUp, point.X, 190)
	w.paint()
	if view.touch == nil || view.touch.toolbar == nil || view.input.dragging || view.scrollFrame != nil {
		t.Fatal("松开未恢复菜单或自动滚动仍在活动")
	}
	w.SetWidget(nil)
	if len(w.Popovers()) != 0 {
		t.Fatal("卸载后残留选区浮层")
	}
}

// 检查水滴在透明底上的不透明核心和外部留白。预乘 sRGB RGBA8，
// 采样点离轮廓至少 1 DIP，避开抗锯齿边界，不允许颜色误差。
func TestTouchSelectionHandleContours(t *testing.T) {
	native, err := software.NewPainter(&widgetRenderSurface{})
	if err != nil {
		t.Fatal(err)
	}
	defer native.Destroy()
	for _, tc := range []struct {
		side                 float32
		tip, inside, outside geometry.Point
	}{
		{0, geometry.Point{X: 22, Y: 3}, geometry.Point{X: 22, Y: 16}, geometry.Point{X: 29, Y: 6}},
		{-1, geometry.Point{X: 33, Y: 3}, geometry.Point{X: 24, Y: 12}, geometry.Point{X: 37, Y: 12}},
		{1, geometry.Point{X: 11, Y: 3}, geometry.Point{X: 20, Y: 12}, geometry.Point{X: 7, Y: 12}},
		// 底部仅够容纳部分水滴时，尖端仍在光标下方，光标内部保持透明。
		{0, geometry.Point{X: 22, Y: 34}, geometry.Point{X: 22, Y: 41}, geometry.Point{X: 22, Y: 21}},
	} {
		path := selectionHandlePath(tc.tip, tc.side, geometry.Size{Width: 44, Height: 44})
		img, err := native.RenderImage(132, 132, 3, func() { native.FillPath(path, graphics.RGB(0, 255, 0)) })
		if err != nil {
			t.Fatal(err)
		}
		sample := func(p geometry.Point) color.RGBA { return img.(*image.RGBA).RGBAAt(int(p.X*3), int(p.Y*3)) }
		if sample(tc.inside) != (color.RGBA{G: 255, A: 255}) || sample(tc.outside) != (color.RGBA{}) {
			t.Fatalf("水滴方向或轮廓错误 %+v", tc)
		}
	}
}

func TestTouchSelectionUsesManualSurfaces(t *testing.T) {
	w, v, q := touchEditorFixture(t)
	App.SetStyleSheet(style.Sheet(style.Name("text-input").Part("selection-handle").ForegroundColor(color.Black)))
	w.paint()
	touchInput(t, w, 1, events.PointerDown, 8, 70)
	q.advance(500 * time.Millisecond)
	q.dispatch(t)
	touchInput(t, w, 1, events.PointerUp, 8, 70)
	w.paint()
	s := v.touch
	if s == nil || s.toolbar == nil || s.anchor == nil || s.caret == nil {
		t.Fatal("行首长按缺少工具栏或手柄")
	}
	for _, p := range []Popover{s.toolbar, s.anchor.popup, s.caret.popup} {
		if !p.Visible() || p.Placement() != PopoverPlacementManual || p.AutoAdjust() || p.Modal() || !p.Transparent() || p.StyleName() != "" {
			t.Fatal("触摸浮层引入了默认外观、位置退避或输入独占")
		}
		if !geometry.Rect(0, 0, 200, 140).Contains(p.(*popover).bodyInOwner()) {
			t.Fatal("浮层越出客户区", p.(*popover).bodyInOwner())
		}
	}
	h := s.anchor
	if h.popup.bodyInOwner().X != 0 {
		t.Fatal("左端手柄未贴近屏幕边缘")
	}
	recorder := new(testTextInputPainter)
	h.Paint(recorder)
	var tip geometry.Point
	recorder.fillPath.Range(func(op graphics.PathOperation, args []float32) bool {
		if len(args) >= 2 {
			tip = geometry.Point{X: args[0], Y: args[1]}
		}
		return true
	})
	if got := h.popup.toOwner(tip); got != h.endpoint.LeftBottom() {
		t.Fatal("手柄避让使尖端偏离文字", got, h.endpoint)
	}
	if err := w.DispatchEvent(events.FocusEvent{Focused: false}); err != nil {
		t.Fatal(err)
	}
	if v.touch != nil || len(w.Popovers()) != 0 {
		t.Fatal("窗口失焦残留触摸浮层")
	}
}

// 在透明底上使用不透明预乘 RGBA8 检查按压色，采样点位于直边像素中心，
// 圆角外采样点离曲线超过 1 DIP。颜色必须精确一致。
func TestTouchToolbarPressedEdges(t *testing.T) {
	_, v, _ := touchEditorFixture(t)
	App.SetStyleSheet(style.Sheet(
		style.Name("selection-toolbar").Radius(12).BackgroundColor(color.White),
		style.Name(styleNameMenuItem).State(style.Pressed).BackgroundColor(color.RGBA{R: 255, A: 255}),
	))
	row := (&touchTextSelection{editor: v.textEditor}).toolbarPage([]textEditCommand{textCopy, textPaste}, 0, 400)
	size := measureWidget(row, layout.Unbounded()).Size
	row.Arrange(geometry.Rectangle{Size: size})
	backend, err := software.NewPainter(&widgetRenderSurface{})
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Destroy()
	width, height := int(size.Width), int(size.Height)
	for i, b := range row.Children() {
		if !b.Visible() {
			continue
		}
		b.(*Button).SetState(style.Pressed, true)
		img, err := backend.RenderImage(width, height, 1, func() { row.Paint(newPainter(backend, row.Rect())) })
		if err != nil {
			t.Fatal(err)
		}
		b.(*Button).SetState(style.Pressed, false)
		x := 0
		if i == 1 {
			x = width - 1
		}
		pixels := img.(*image.RGBA)
		if pixels.RGBAAt(x, height/2) != (color.RGBA{R: 255, A: 255}) || pixels.RGBAAt(x, 0) != (color.RGBA{}) || pixels.RGBAAt(width-1-x, height/2) != (color.RGBA{255, 255, 255, 255}) {
			t.Fatalf("按钮 %d 的按压背景未贴边或越过圆角", i)
		}
	}
}

type editorMenuWindow struct {
	platform.Window
	shown  platform.EditMenu
	hidden uint64
	err    error
}

func (w *editorMenuWindow) ShowEditMenu(menu platform.EditMenu) error {
	w.shown = menu
	return w.err
}
func (w *editorMenuWindow) HideEditMenu(id uint64) { w.hidden = id }

func TestTouchNativeEditMenu(t *testing.T) {
	w, v, q := touchEditorFixture(t)
	native := &editorMenuWindow{Window: w.platformWindow}
	w.platformWindow = native
	clip := w.app.clipboard.(*editorClipboard)
	hold := func() uint64 {
		touchInput(t, w, 1, events.PointerDown, 55, 70)
		q.advance(500 * time.Millisecond)
		q.dispatch(t)
		touchInput(t, w, 1, events.PointerUp, 55, 70)
		w.paint()
		return native.shown.ID
	}
	dispatch := func(id uint64, cmd platform.EditCommand) {
		t.Helper()
		if err := w.DispatchEvent(events.EditMenuEvent{ID: id, Command: cmd}); err != nil {
			t.Fatal(err)
		}
	}
	id := hold()
	if id == 0 || native.shown.Commands != platform.EditCut|platform.EditCopy|platform.EditSelectAll|platform.EditPaste ||
		emptyRect(native.shown.Anchor) || v.touch == nil || v.touch.toolbar != nil || clip.pending != nil {
		t.Fatalf("菜单请求错误或展示时读取了剪贴板：%+v", native.shown)
	}
	dispatch(id, platform.EditCopy)
	dispatch(id, platform.EditCut)
	if clip.text != "two" || v.Text() != "one two three" {
		t.Fatal("复制后重复到达的剪切命令不应生效")
	}
	next := hold()
	dispatch(id, 0)
	dispatch(id, platform.EditCut)
	if next == id || v.touch == nil || v.touch.menuID != next || v.Text() != "one two three" {
		t.Fatal("旧会话影响了新菜单")
	}
	dispatch(next, platform.EditPaste)
	if clip.pending == nil {
		t.Fatal("粘贴没有经过剪贴板")
	}
	clip.pending("2", nil)
	if v.Text() != "one 2 three" {
		t.Fatal(v.Text())
	}
	id = hold()
	w.SetFocusedWidget(nil)
	if native.hidden != id {
		t.Fatal("失焦没有撤销系统菜单")
	}
	dispatch(id, platform.EditCut)
	if v.Text() != "one 2 three" {
		t.Fatal("失效命令修改了文档")
	}
}

func TestTouchNativeEditMenuDismissAndFallback(t *testing.T) {
	w, v, _ := touchEditorFixture(t)
	native := &editorMenuWindow{Window: w.platformWindow}
	w.platformWindow = native
	w.SetFocusedWidget(v)
	v.SetSelection(TextSelection{Caret: 3})
	v.SetReadOnly(true)
	v.showTouchSelection(true)
	if native.shown.ID == 0 || native.shown.Commands != platform.EditCopy|platform.EditSelectAll {
		t.Fatalf("只读菜单错误：%+v", native.shown)
	}
	if err := w.DispatchEvent(events.EditMenuEvent{ID: native.shown.ID}); err != nil {
		t.Fatal(err)
	}
	if v.touch == nil || v.touch.toolbar != nil || v.touch.nativeMenu != nil || v.Selection().Caret != 3 {
		t.Fatal("关闭系统菜单时不应再次弹出或清空选区")
	}
	native.err = platform.ErrUnsupported
	v.showTouchSelection(true)
	if v.touch.toolbar == nil || !v.touch.toolbar.Visible() || v.touch.nativeMenu != nil {
		t.Fatal("不支持原生菜单时未退回控件工具栏")
	}
}
