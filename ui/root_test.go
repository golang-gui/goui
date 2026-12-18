package ui

import (
	"image"
	"slices"
	"testing"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/typography"
	"github.com/golang-gui/goui/style"
)

func TestRootCreatesAndUpdatesLabel(t *testing.T) {
	root := newRoot()

	widget := root.update(Label("hello").ID("title"))
	label, ok := widget.(*gui.Label)
	if !ok {
		t.Fatalf("updated %T, want *gui.Label", widget)
	}
	if label.ID() != "title" || label.Text() != "hello" {
		t.Fatalf("unexpected label state: id=%q text=%q", label.ID(), label.Text())
	}

	updated := root.update(Label("world").ID("title"))
	if updated != label {
		t.Fatal("label at the same root slot and type should be reused")
	}
	if label.ID() != "title" || label.Text() != "world" {
		t.Fatalf("label was not updated: id=%q text=%q", label.ID(), label.Text())
	}
}

func TestRootReplacesDifferentViewType(t *testing.T) {
	root := newRoot()

	label := root.update(Label("name").ID("field"))
	input := root.update(TextInput().ID("field").Text("name"))

	if input == label {
		t.Fatal("different view types should not reuse the same widget")
	}
	textInput, ok := input.(*gui.TextInput)
	if !ok {
		t.Fatalf("updated %T, want *gui.TextInput", input)
	}
	if textInput.Text() != "name" {
		t.Fatalf("unexpected text input text: %q", textInput.Text())
	}
}

func TestRootExpandsCompositionViewBeforeDiff(t *testing.T) {
	root := newRoot()
	builds := 0

	widget := root.update(&testCompositionView{
		view:   Label("first"),
		builds: &builds,
	})
	label := widget.(*gui.Label)
	if label.Text() != "first" || builds != 1 {
		t.Fatalf("unexpected initial composition state: text=%q builds=%d", label.Text(), builds)
	}

	updated := root.update(&testCompositionView{
		view:   Label("second"),
		builds: &builds,
	})
	if updated != label {
		t.Fatal("composition view should reuse the same expanded widget type")
	}
	if label.Text() != "second" || builds != 2 {
		t.Fatalf("unexpected updated composition state: text=%q builds=%d", label.Text(), builds)
	}

	replaced := root.update(&testCompositionView{
		view:   TextInput().Text("third"),
		builds: &builds,
	})
	if replaced == label {
		t.Fatal("composition view should replace widget when the expanded type changes")
	}
	input := replaced.(*gui.TextInput)
	if input.Text() != "third" || builds != 3 {
		t.Fatalf("unexpected replaced composition state: text=%q builds=%d", input.Text(), builds)
	}
}

func TestRootUpdatesBoxChildrenByPositionAndType(t *testing.T) {
	root := newRoot()

	widget := root.update(VBox().
		ID("root").
		Spacing(6).
		Children(
			Label("one").ID("first"),
			Label("two").ID("second"),
		))
	box := widget.(*gui.LinearBox)
	if box.ID() != "root" || box.Direction() != layout.DirectionVertical || box.Spacing() != 6 {
		t.Fatalf("unexpected box state: id=%q direction=%v spacing=%v", box.ID(), box.Direction(), box.Spacing())
	}
	children := box.Children()
	if len(children) != 2 {
		t.Fatalf("expected two children, got %d", len(children))
	}
	first := children[0].(*gui.Label)
	second := children[1].(*gui.Label)

	root.update(VBox().
		ID("root").
		Spacing(8).
		Children(
			Label("ONE").ID("first"),
			Label("TWO").ID("second"),
			Label("THREE").ID("third"),
		))

	children = box.Children()
	if len(children) != 3 {
		t.Fatalf("expected three children, got %d", len(children))
	}
	if children[0] != first || children[1] != second {
		t.Fatal("children at the same slot and type should be reused")
	}
	if first.Text() != "ONE" || second.Text() != "TWO" {
		t.Fatalf("children were not updated: %q %q", first.Text(), second.Text())
	}
	if children[2].(*gui.Label).Text() != "THREE" {
		t.Fatalf("tail child was not appended: %q", children[2].(*gui.Label).Text())
	}
	if box.Spacing() != 8 {
		t.Fatalf("box spacing was not updated: %v", box.Spacing())
	}
}

func TestRootRebuildsTailOnChildTypeMismatch(t *testing.T) {
	root := newRoot()

	box := root.update(VBox(
		Label("first"),
		TextInput().Text("second"),
	)).(*gui.LinearBox)
	oldChildren := box.Children()

	root.update(VBox(
		Label("FIRST"),
		Label("inserted"),
		TextInput().Text("second"),
	))

	children := box.Children()
	if len(children) != 3 {
		t.Fatalf("expected three children, got %d", len(children))
	}
	if children[0] != oldChildren[0] {
		t.Fatal("same type prefix child should be reused")
	}
	if children[1] == oldChildren[1] {
		t.Fatal("tail should be rebuilt after the first child type mismatch")
	}
	if children[0].(*gui.Label).Text() != "FIRST" || children[1].(*gui.Label).Text() != "inserted" {
		t.Fatalf("unexpected rebuilt children: %v", children)
	}
}

func TestRootUpdatesButtonChild(t *testing.T) {
	root := newRoot()

	button := root.update(Button().Content(Label("OK"))).(*gui.Button)
	children := button.Children()
	if len(children) != 1 || children[0].(*gui.Label).Text() != "OK" {
		t.Fatalf("unexpected button child: %v", children)
	}
	child := children[0]

	root.update(Button("Cancel"))
	children = button.Children()
	if len(children) != 1 || children[0] != child || children[0].(*gui.Label).Text() != "Cancel" {
		t.Fatalf("button child was not updated in place: %v", children)
	}

	root.update(Button())
	if children := button.Children(); len(children) != 0 {
		t.Fatalf("button child was not removed: %v", children)
	}
}

func TestButtonViewUpdatesClickHandlerThroughState(t *testing.T) {
	root := newRoot()
	firstCalls := 0
	secondCalls := 0

	button := root.update(Button().OnClick(func() {
		firstCalls++
	})).(*gui.Button)
	triggerButtonClick(button)
	if firstCalls != 1 || secondCalls != 0 {
		t.Fatalf("unexpected first click calls: first=%d second=%d", firstCalls, secondCalls)
	}

	root.update(Button().OnClick(func() {
		secondCalls++
	}))
	triggerButtonClick(button)
	if firstCalls != 1 || secondCalls != 1 {
		t.Fatalf("handler was not updated through state: first=%d second=%d", firstCalls, secondCalls)
	}

	root.unmountHost()
	triggerButtonClick(button)
	if firstCalls != 1 || secondCalls != 1 {
		t.Fatalf("unmounted click handler should be disconnected: first=%d second=%d", firstCalls, secondCalls)
	}
}

func TestRootUpdatesTextInputHandlerThroughState(t *testing.T) {
	root := newRoot()
	firstCalls := 0
	secondCalls := 0

	widget := root.update(TextInput().
		Text("a").
		OnText(func(string) {
			firstCalls++
		}))
	input := widget.(*gui.TextInput)

	input.SetText("b")
	if firstCalls != 1 || secondCalls != 0 {
		t.Fatalf("unexpected first handler calls: first=%d second=%d", firstCalls, secondCalls)
	}

	root.update(TextInput().
		Text("c").
		OnText(func(string) {
			secondCalls++
		}))
	if firstCalls != 1 || secondCalls != 0 {
		t.Fatalf("declarative text update should not emit handlers: first=%d second=%d", firstCalls, secondCalls)
	}

	input.SetText("d")
	if firstCalls != 1 || secondCalls != 1 {
		t.Fatalf("handler was not replaced: first=%d second=%d", firstCalls, secondCalls)
	}
}

func TestRootClearsConnectionWhenHandlerRemoved(t *testing.T) {
	root := newRoot()
	calls := 0

	input := root.update(TextInput().
		OnText(func(string) {
			calls++
		})).(*gui.TextInput)
	input.SetText("a")
	if calls != 1 {
		t.Fatalf("expected first handler call, got %d", calls)
	}

	root.update(TextInput())
	input.SetText("b")
	if calls != 1 {
		t.Fatalf("removed handler should not be called, got %d", calls)
	}
}

func TestRootUpdatesImageAndCommonFields(t *testing.T) {
	root := newRoot()
	first := image.NewRGBA(image.Rect(0, 0, 10, 10))
	second := image.NewRGBA(image.Rect(0, 0, 20, 20))

	widget := root.update(Image(first).ID("logo"))
	imageWidget := widget.(*gui.Image)
	if imageWidget.ID() != "logo" || imageWidget.Image() != first || !imageWidget.Visible() {
		t.Fatalf("unexpected image state: id=%q visible=%v", imageWidget.ID(), imageWidget.Visible())
	}

	updated := root.update(Image(second).ID("logo").Hidden(true))
	if updated != imageWidget {
		t.Fatal("image at the same root slot and type should be reused")
	}
	if imageWidget.ID() != "logo" || imageWidget.Image() != second || imageWidget.Visible() {
		t.Fatalf("image fields were not updated: id=%q visible=%v", imageWidget.ID(), imageWidget.Visible())
	}
}

func TestRootReconcilesImagePixelSnap(t *testing.T) {
	root := newRoot()
	src := image.NewRGBA(image.Rect(0, 0, 8, 8))
	w := root.update(Image(src)).(*gui.Image)
	if w.PixelSnap() != gui.PixelSnapAuto {
		t.Fatal("默认应继承")
	}
	if root.update(Image(src).PixelSnap(gui.PixelSnapNone)) != w || w.PixelSnap() != gui.PixelSnapNone {
		t.Fatal("没有原位协调 PixelSnap")
	}
	w.SetPixelSnap(gui.PixelSnapPrefer)
	root.update(Image(src).PixelSnap(gui.PixelSnapNone))
	if w.PixelSnap() != gui.PixelSnapNone {
		t.Fatal("相同源图片阻止策略更新")
	}
	root.update(Image(src).PixelSnap(gui.PixelSnapPrefer))
	if w.PixelSnap() != gui.PixelSnapPrefer {
		t.Fatal("显式开启失败")
	}
	w.SetPixelSnap(gui.PixelSnapNone)
	root.update(Image(src))
	if w.PixelSnap() != gui.PixelSnapAuto {
		t.Fatal("移除 modifier 未恢复默认值")
	}
}

func TestRootReconcilesImageContentSize(t *testing.T) {
	root := newRoot()
	img := image.NewRGBA(image.Rect(0, 0, 600, 285))
	w := root.update(Image(img).ContentSize(400, 190)).(*gui.Image)
	if w.ContentSize() != (geometry.Size{Width: 400, Height: 190}) {
		t.Fatal("initial image content size lost")
	}
	if root.update(Image(img).ContentSize(200, 95)) != w || w.ContentSize() != (geometry.Size{Width: 200, Height: 95}) {
		t.Fatal("image content size was not reconciled in place")
	}
	// 相同图片不妨碍重新应用声明，删除 modifier 则恢复默认尺寸。
	w.SetContentSize(geometry.Size{Width: 100, Height: 50})
	root.update(Image(img).ContentSize(200, 95))
	if w.ContentSize() != (geometry.Size{Width: 200, Height: 95}) {
		t.Fatal("declared content size was not reapplied")
	}
	root.update(Image(img))
	if w.ContentSize() != (geometry.Size{}) || w.Measure(layout.Unbounded()).Size != (geometry.Size{Width: 600, Height: 285}) {
		t.Fatal("removed content size did not restore pixel dimensions")
	}
}

func TestRootPreservesViewStateAcrossUpdatesAndUnmounts(t *testing.T) {
	root := newRoot()
	tracker := &lifecycleTracker{}

	widget := root.update(&lifecycleView{text: "first", tracker: tracker})
	label := widget.(*gui.Label)
	updated := root.update(&lifecycleView{text: "second", tracker: tracker})

	if updated != label {
		t.Fatal("same view type should reuse the mounted widget")
	}
	if tracker.mounts != 1 || tracker.updates != 2 || tracker.unmounts != 0 {
		t.Fatalf("unexpected lifecycle before unmount: mounts=%d updates=%d unmounts=%d", tracker.mounts, tracker.updates, tracker.unmounts)
	}
	if label.Text() != "second" {
		t.Fatalf("view update did not update widget text: %q", label.Text())
	}

	root.update(Label("replacement"))

	if tracker.unmounts != 1 {
		t.Fatalf("expected one unmount, got %d", tracker.unmounts)
	}
	if tracker.unmountedStateUpdates != 2 || tracker.unmountedText != "second" {
		t.Fatalf("unmount did not see preserved state/widget: state updates=%d text=%q", tracker.unmountedStateUpdates, tracker.unmountedText)
	}
}

func TestTextInputViewDisconnectsHandlerOnUnmount(t *testing.T) {
	root := newRoot()
	calls := 0

	input := root.update(TextInput().OnText(func(string) {
		calls++
	})).(*gui.TextInput)

	root.unmountHost()
	input.SetText("after-unmount")

	if calls != 0 {
		t.Fatalf("unmounted text handler should be disconnected, got %d calls", calls)
	}
}

func TestRootUnmountClearsWidget(t *testing.T) {
	root := newRoot()
	root.update(VBox(Label("child")))
	if root.widget() == nil {
		t.Fatal("expected rendered widget")
	}

	root.unmountHost()
	if root.widget() != nil {
		t.Fatal("unmount should clear root widget")
	}
}

type testEventContext struct {
	event   events.Event
	stopped bool
}

func (c *testEventContext) Event() events.Event {
	return c.event
}

func (c *testEventContext) Position() (geometry.Point, bool) {
	return geometry.Point{}, false
}

func (c *testEventContext) StopPropagation() {
	c.stopped = true
}

func (c *testEventContext) PropagationStopped() bool {
	return c.stopped
}

// 类型化按下信息要求有效坐标；通过正常分发验证声明式连接，而非伪造无坐标的控制器回调。
func triggerButtonClick(button *gui.Button) {
	if button.Destroyed() {
		return
	}
	if button.Rect().Width <= 0 || button.Rect().Height <= 0 {
		button.Arrange(geometry.Rect(0, 0, 120, 40))
	}
	host := newTestWindow()
	host.SetWidget(button)
	dispatcher := new(gui.EventDispatcher)
	for _, kind := range []events.EventType{events.PointerDown, events.PointerUp} {
		if err := dispatcher.DispatchEvent(host, events.PointerEvent{EventType: kind,
			Button: events.PointerButtonLeft, Position: button.Snapshot().Bounds.Center()}); err != nil {
			panic(err)
		}
	}
}

type lifecycleTracker struct {
	mounts                int
	updates               int
	unmounts              int
	unmountedStateUpdates int
	unmountedText         string
}

type lifecycleState struct {
	updates int
}

type lifecycleView struct {
	viewBase
	text    string
	tracker *lifecycleTracker
}

type testCompositionView struct {
	viewBase
	view   View
	builds *int
}

func (v *testCompositionView) Build(BuildContext) View {
	if v.builds != nil {
		*v.builds = *v.builds + 1
	}
	return v.view
}

func (v *lifecycleView) Mount(ctx BuildContext) gui.Widget {
	v.tracker.mounts++
	ctx.SetState(&lifecycleState{})
	return gui.NewLabel("")
}

func (v *lifecycleView) Update(ctx BuildContext, widget gui.Widget) {
	v.tracker.updates++
	state := ctx.State().(*lifecycleState)
	state.updates++
	widget.(*gui.Label).SetText(v.text)
}

func (v *lifecycleView) Unmount(ctx BuildContext, widget gui.Widget) {
	v.tracker.unmounts++
	state := ctx.State().(*lifecycleState)
	v.tracker.unmountedStateUpdates = state.updates
	v.tracker.unmountedText = widget.(*gui.Label).Text()
}

func useTestApplication(t *testing.T, app gui.Application) {
	t.Helper()

	old := gui.App
	gui.App = app
	t.Cleanup(func() {
		gui.App = old
	})
}

type testApplication struct {
	activate signal.Signal0
	shutdown signal.Signal0
	posts    []func()
}

func (a *testApplication) NewTimer() *gui.Timer { panic("unexpected NewTimer") }

func newTestApplication() *testApplication {
	return new(testApplication)
}

func (a *testApplication) Platform() platform.Platform {
	return nil
}

func (a *testApplication) Typography() typography.Context {
	return nil
}

func (a *testApplication) StyleSheet() style.StyleSheet {
	return nil
}

func (a *testApplication) SetStyleSheet(style.StyleSheet) {}

func (a *testApplication) Clipboard() gui.Clipboard {
	return nil
}

func (a *testApplication) Settings() gui.Settings {
	return nil
}

func (a *testApplication) NewWindow(*gui.WindowOptions) (gui.Window, error) {
	return nil, nil
}

func (a *testApplication) ConnectActivate(fn func()) signal.Handle { return a.activate.Connect(fn) }
func (a *testApplication) ConnectShutdown(fn func()) signal.Handle { return a.shutdown.Connect(fn) }
func (a *testApplication) Run() error                              { a.activate.Emit(); a.shutdown.Emit(); return nil }

func (a *testApplication) Quit() {}

func (a *testApplication) QuitOnLastWindowClosed() bool { return true }

func (a *testApplication) SetQuitOnLastWindowClosed(bool) {}

func (a *testApplication) Post(task func()) {
	a.posts = append(a.posts, task)
}

func (a *testApplication) Windows() []gui.Window {
	return nil
}

func (a *testApplication) Snapshot() gui.ApplicationInfo {
	return gui.ApplicationInfo{}
}

func (a *testApplication) runPosted() {
	posts := a.posts
	a.posts = nil
	for _, post := range posts {
		post()
	}
}

type testWindow struct {
	afterPaint    signal.Signal2[gui.Painter, geometry.Rectangle]
	styleName     string
	shortcuts     *gui.ShortcutController
	id            string
	title         string
	widget        gui.Widget
	shows         int
	showErr       error
	destroyed     bool
	focused       bool
	focusedWidget gui.Widget
	minSizes      []geometry.Size // every SetMinSize call, in order
	appearances   []gui.WindowAppearanceMode
	appearanceErr error
	closeRequest  signal.Signal1[*bool]
	destroy       signal.Signal0
	focusChanged  signal.Signal1[bool]
}

func (w *testWindow) InputPanel() gui.InputPanel { return nil }

func (w *testWindow) Shortcuts() *gui.ShortcutController {
	if w.shortcuts == nil {
		w.shortcuts = gui.NewShortcutController()
	}
	return w.shortcuts
}

func (w *testWindow) Chrome() gui.WindowChrome {
	return testChrome{}
}
func (w *testWindow) State() gui.WindowState       { return gui.WindowStateUnknown }
func (w *testWindow) RequestState(gui.WindowState) {}

type testChrome struct{}

func (testChrome) ConnectInfo(fn func(gui.ChromeInfo)) signal.Handle {
	fn(gui.ChromeInfo{})
	return signal.Handles(nil)
}
func (testChrome) ConnectQueryRegion(func(geometry.Point, *gui.ChromeRegion)) signal.Handle {
	return signal.Handles(nil)
}
func (testChrome) ConnectQueryControls(func(*gui.ChromeControls)) signal.Handle {
	return signal.Handles(nil)
}
func (w *testWindow) ConnectState(func(gui.WindowState)) signal.Handle {
	return signal.Handles(nil)
}

func newTestWindow() *testWindow {
	return new(testWindow)
}

func (w *testWindow) Widget() gui.Widget {
	return w.widget
}

func (w *testWindow) RequestPaint() error {
	return nil
}

func (w *testWindow) RequestLayout() {}

func (w *testWindow) ConnectFrame(func(time.Time)) signal.Handle { return signal.Handles(nil) }

func (w *testWindow) ConnectBeforePaint(func()) signal.Handle { return signal.Handles(nil) }

func (w *testWindow) PlatformWindow() platform.Window {
	return nil
}

func (w *testWindow) WorkAreaAt(geometry.Point) (geometry.Rectangle, error) {
	return geometry.Rectangle{}, platform.ErrUnsupported
}

func (w *testWindow) SetPosition(gui.Window, geometry.Point) error {
	return platform.ErrUnsupported
}

func (w *testWindow) Position(gui.Window) (geometry.Point, error) {
	return geometry.Point{}, platform.ErrUnsupported
}

func (w *testWindow) SetModalTarget(gui.ModalTarget) {}

func (w *testWindow) ID() string {
	return w.id
}

func (w *testWindow) SetID(id string) {
	w.id = id
}

func (w *testWindow) SetWidget(widget gui.Widget) {
	w.widget = widget
}

func (w *testWindow) Title() string {
	return w.title
}

func (*testWindow) Transparent() bool { return false }

func (w *testWindow) StyleName() string        { return w.styleName }
func (w *testWindow) SetStyleName(name string) { w.styleName = name }

func (w *testWindow) SetTitle(title string) error {
	w.title = title
	return nil
}

func (w *testWindow) Focused() bool {
	return w.focused
}

func (w *testWindow) FocusedWidget() gui.Widget {
	return w.focusedWidget
}

func (w *testWindow) SetFocusedWidget(widget gui.Widget) bool {
	w.focusedWidget = widget
	return true
}

func (w *testWindow) Show() error {
	w.shows++
	return w.showErr
}

func (w *testWindow) SetAppearance(mode gui.WindowAppearanceMode) error {
	w.appearances = append(w.appearances, mode)
	return w.appearanceErr
}

func (w *testWindow) RequestClose() error {
	allow := true
	w.closeRequest.Emit(&allow)
	if allow {
		w.Destroy()
	}
	return nil
}

func (w *testWindow) Destroy() {
	if w.destroyed {
		return
	}
	w.destroyed = true
	w.destroy.Emit()
}

func (w *testWindow) SetMinSize(size geometry.Size) {
	w.minSizes = append(w.minSizes, size)
}

func (w *testWindow) Snapshot() gui.WindowInfo {
	return gui.WindowInfo{}
}

func (w *testWindow) DispatchEvent(events.Event) error {
	return nil
}

func (w *testWindow) CommitText(string) error       { panic("unexpected CommitText") }
func (w *testWindow) Popovers() []gui.PopoverTarget { return nil }

func (w *testWindow) ConnectCloseRequest(fn func(*bool)) signal.Handle {
	return w.closeRequest.Connect(fn)
}

func (w *testWindow) ConnectDestroy(fn func()) signal.Handle {
	return w.destroy.Connect(fn)
}

func (w *testWindow) ConnectFocus(fn func(bool)) signal.Handle {
	return w.focusChanged.Connect(fn)
}

// These targets deliberately are not Widgets: external bindings need only the
// public mounting methods, not private buildContext or reconciler nodes.
type testBinTarget struct {
	child gui.Widget
	calls int
}

func (b *testBinTarget) SetChild(w gui.Widget) { b.child = w; b.calls++ }

type testContainerTarget struct {
	children []gui.Widget
	removes  int
}

func (c *testContainerTarget) AddChild(w gui.Widget) { c.children = append(c.children, w) }
func (c *testContainerTarget) RemoveChild(w gui.Widget) {
	if i := slices.Index(c.children, w); i >= 0 {
		c.children = slices.Delete(c.children, i, i+1)
		c.removes++
	}
}

func (c *testContainerTarget) MoveChildBefore(child, sibling gui.Widget) {
	i := slices.Index(c.children, child)
	if i < 0 || child == sibling {
		return
	}
	c.children = slices.Delete(c.children, i, i+1)
	i = slices.Index(c.children, sibling)
	if i < 0 {
		i = len(c.children)
	}
	c.children = slices.Insert(c.children, i, child)
}

func TestRootIDReorderRetainsNodeStateAndLifecycle(t *testing.T) {
	r := newRoot()
	t.Cleanup(r.unmountHost)
	a, b := new(lifecycleTracker), new(lifecycleTracker)
	box := r.update(VBox(transferView(a, "a"), Label("other").ID("other"))).(*gui.LinearBox)
	old := slices.Clone(r.root.children[0].nodes)
	state, base := old[0].state, old[0].baseCtx
	// Reorder, insert and update in one pass.
	inserted := transferView(b, "new")
	inserted.id = "inserted"
	r.update(VBox(Label("OTHER").ID("other"), inserted, transferView(a, "A")))
	nodes := r.root.children[0].nodes
	if nodes[0] != old[1] || nodes[2] != old[0] || nodes[2].state != state || nodes[2].baseCtx != base ||
		a.mounts != 1 || a.unmounts != 0 || b.mounts != 1 || b.unmounts != 0 ||
		!slices.Equal(box.Children(), []gui.Widget{old[1].widget, nodes[1].widget, old[0].widget}) {
		t.Fatal("ID reorder/insert replaced state or changed lifecycle")
	}
	removed := nodes[1].widget
	r.update(VBox(transferView(a, "last")))
	if box.Children()[0] != old[0].widget || b.unmounts != 1 || removed.Parent() != nil || a.unmounts != 0 {
		t.Fatal("removing siblings replaced or released the retained node")
	}
}

func TestRootIdentityChangeAndGUIRenameAreDistinct(t *testing.T) {
	r := newRoot()
	t.Cleanup(r.unmountHost)
	tracker := new(lifecycleTracker)
	original := r.update(transferView(tracker, "first"))
	original.SetID("renamed-imperatively")
	if got := r.update(transferView(tracker, "second")); got != original || got.ID() != "page" || tracker.mounts != 1 {
		t.Fatal("GUI rename changed declaration identity")
	}
	changed := transferView(tracker, "replacement")
	changed.id = "new-id"
	if got := r.update(changed); got == original || tracker.mounts != 2 || tracker.unmounts != 1 {
		t.Fatal("new declaration ID did not replace and release the old node")
	}
}

func TestRootIDsMatchOnlyWithinTheirMountingTarget(t *testing.T) {
	r := newRoot()
	t.Cleanup(r.unmountHost)
	tracker := new(lifecycleTracker)
	r.update(HBox(VBox(transferView(tracker, "before")), VBox()))
	old := r.root.children[0].nodes[0].children[0].nodes[0].widget
	r.update(HBox(VBox(), VBox(transferView(tracker, "after"))))
	current := r.root.children[0].nodes[1].children[0].nodes[0].widget
	if current == old || tracker.mounts != 2 || tracker.unmounts != 1 {
		t.Fatal("same ID implicitly claimed a node from a different parent")
	}
}

func TestRootIDAndTypeMustBothMatch(t *testing.T) {
	r := newRoot()
	t.Cleanup(r.unmountHost)
	box := r.update(VBox(Label("a").ID("a"), Label("b").ID("b"))).(*gui.LinearBox)
	old := slices.Clone(box.Children())
	r.update(VBox(Button("new a").ID("a"), Label("B").ID("b")))
	if box.Children()[0] == old[0] || old[0].Parent() != nil || box.Children()[1] != old[1] {
		t.Fatal("changed concrete type retained its node or rebuilt its sibling")
	}
}

func TestRootRejectsDuplicateDeclarationIDsBeforeMutation(t *testing.T) {
	r := newRoot()
	t.Cleanup(r.unmountHost)
	box := r.update(VBox(Label("original").ID("same"))).(*gui.LinearBox)
	old := box.Children()[0].(*gui.Label)
	defer func() {
		if recover() == nil {
			t.Fatal("duplicate declaration IDs accepted")
		}
		if len(box.Children()) != 1 || box.Children()[0] != old || old.Text() != "original" {
			t.Fatal("invalid declaration modified existing children")
		}
	}()
	// 身份属于组合声明本身，不再把内部输出 ID 当作父列表中的组合 ID。
	r.update(VBox(Label("changed").ID("same"), &testCompositionView{viewBase: viewBase{id: "same"}, view: Label("duplicate")}))
}

func TestRootUnidentifiedNodesRemainPositional(t *testing.T) {
	r := newRoot()
	t.Cleanup(r.unmountHost)
	box := r.update(VBox(Label("a"), Label("b"))).(*gui.LinearBox)
	old := slices.Clone(box.Children())
	r.update(VBox(Label("b"), Label("a")))
	if !slices.Equal(box.Children(), old) || old[0].(*gui.Label).Text() != "b" {
		t.Fatal("unidentified nodes stopped matching by position")
	}
}

type mountingView struct {
	viewBase
	update func(BuildContext)
}

func (v *mountingView) Mount(BuildContext) gui.Widget         { return gui.NewLabel("") }
func (v *mountingView) Unmount(BuildContext, gui.Widget)      {}
func (v *mountingView) Update(ctx BuildContext, _ gui.Widget) { v.update(ctx) }

func TestChildTargetsAreIndependentAndOmittedCallsPreserveContent(t *testing.T) {
	r := newRoot()
	t.Cleanup(r.unmountHost)
	a, b := new(testBinTarget), new(testBinTarget)
	list := new(testContainerTarget)
	update := func(fn func(BuildContext)) { r.update(&mountingView{update: fn}) }
	var previous []gui.Widget
	update(func(ctx BuildContext) {
		ctx.UpdateChild(a, Label("a"))
		ctx.UpdateChild(b, Label("b"))
		previous = ctx.UpdateChildren(list, []View{Label("one"), TextInput()})
	})
	aChild, bChild := a.child, b.child
	update(func(ctx BuildContext) {
		// Call order is not the identity of a target.
		got := ctx.UpdateChildren(list, []View{Label("ONE"), TextInput()})
		ctx.UpdateChild(a, Label("A"))
		if !slices.Equal(got, previous) || a.child != aChild {
			t.Fatal("rebuild replaced same-type children")
		}
	})
	if b.child != bChild || a.calls != 1 || b.calls != 1 {
		t.Fatal("omitted target was cleared or unchanged child was reattached")
	}
	update(func(ctx BuildContext) {
		ctx.UpdateChild(a, nil)
		got := ctx.UpdateChildren(list, []View{Label("prefix"), Button()})
		if got[0] != previous[0] || got[1] == previous[1] {
			t.Fatal("list prefix reuse/tail replacement failed")
		}
	})
	if a.child != nil || b.child != bChild || len(r.root.children) != 2 {
		t.Fatal("clearing one target affected another or retained empty records")
	}
	update(func(ctx BuildContext) {
		ctx.UpdateChildren(list, nil)
		ctx.UpdateChild(b, nil)
	})
	if len(r.root.children) != 0 || len(list.children) != 0 || b.child != nil {
		t.Fatal("explicit clear did not release all targets")
	}
}

type nilMountView struct{ viewBase }

func (*nilMountView) Mount(BuildContext) gui.Widget    { return nil }
func (*nilMountView) Update(BuildContext, gui.Widget)  {}
func (*nilMountView) Unmount(BuildContext, gui.Widget) {}

func TestChildTargetResultsPreserveDeclarationIndices(t *testing.T) {
	r := newRoot()
	t.Cleanup(r.unmountHost)
	list := new(testContainerTarget)
	bin := new(testBinTarget)
	builds := 0
	r.update(&mountingView{update: func(ctx BuildContext) {
		got := ctx.UpdateChildren(list, []View{
			nil, Label("a"), &testCompositionView{builds: &builds}, &nilMountView{}, Label("b"),
		})
		if len(got) != 5 || got[0] != nil || got[2] != nil || got[3] != nil || builds != 1 {
			t.Fatalf("nil results lost input correspondence: %+v", got)
		}
		if !slices.Equal(list.children, []gui.Widget{got[1], got[4]}) {
			t.Fatal("nil results occupied actual child positions")
		}
		ctx.UpdateChild(bin, Label("old"))
		if got := ctx.UpdateChild(bin, &nilMountView{}); got != nil || bin.child != nil {
			t.Fatal("nil Mount left stale single-slot content")
		}
		if got := ctx.UpdateChild(bin, &testCompositionView{}); got != nil {
			t.Fatal("nil Build produced a widget")
		}
	}})
}

func TestChildTargetTeardownOnlyTouchesManagedChildren(t *testing.T) {
	for _, destroy := range []bool{false, true} {
		t.Run(map[bool]string{false: "detach", true: "window-destroy"}[destroy], func(t *testing.T) {
			r := newRoot()
			bin, list := new(testBinTarget), new(testContainerTarget)
			unmanaged := gui.NewLabel("internal widget")
			list.AddChild(unmanaged)
			tracker := new(lifecycleTracker)
			var saved BuildContext
			r.update(&mountingView{update: func(ctx BuildContext) {
				saved = ctx
				ctx.UpdateChild(bin, &lifecycleView{tracker: tracker})
				ctx.UpdateChildren(list, []View{Label("managed")})
			}})
			child, children := bin.child, slices.Clone(list.children)
			if destroy {
				r.unmountForHostDestroy()
				if bin.child != child || !slices.Equal(list.children, children) || list.removes != 0 {
					t.Fatal("window destruction detached the GUI tree")
				}
			} else {
				r.unmountHost()
				if bin.child != nil || !slices.Equal(list.children, []gui.Widget{unmanaged}) || list.removes != 1 {
					t.Fatal("ordinary teardown did not detach only managed nodes")
				}
			}
			if tracker.unmounts != 1 {
				t.Fatal("UI lifecycle was not released exactly once")
			}
			// Stored contexts (e.g. virtual-list delegates) cannot revive a dead owner.
			if saved.UpdateChild(bin, Label("late")) != nil || saved.UpdateChildren(list, []View{Label("late")}) != nil {
				t.Fatal("a released context mounted new children")
			}
			r.unmountHost()
			if tracker.unmounts != 1 {
				t.Fatal("duplicate teardown")
			}
		})
	}
}

type valueBinTarget struct{}

func (valueBinTarget) SetChild(gui.Widget) {}

type ambiguousTarget struct {
	testBinTarget
	testContainerTarget
}

func TestChildTargetsRejectUnstableIdentityAndMixedModes(t *testing.T) {
	for _, test := range []struct {
		name   string
		update func(BuildContext)
	}{
		{"value", func(ctx BuildContext) { ctx.UpdateChild(valueBinTarget{}, Label("x")) }},
		{"typed-nil", func(ctx BuildContext) { ctx.UpdateChild((*testBinTarget)(nil), Label("x")) }},
		{"mixed", func(ctx BuildContext) {
			target := new(ambiguousTarget)
			ctx.UpdateChild(target, Label("x"))
			ctx.UpdateChildren(target, []View{Label("y")})
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := newRoot()
			r.update(&mountingView{update: func(BuildContext) {}})
			t.Cleanup(r.unmountHost)
			defer func() {
				if recover() == nil {
					t.Fatal("invalid mounting target accepted")
				}
			}()
			r.update(&mountingView{update: test.update})
		})
	}
}

func (w *testWindow) ConnectAfterPaint(fn func(gui.Painter, geometry.Rectangle)) signal.Handle {
	return w.afterPaint.Connect(fn)
}

func (a *testApplication) NewSurface(*gui.SurfaceOptions) (gui.Surface, error) {
	return nil, platform.ErrUnsupported
}
func (a *testApplication) Surfaces() []gui.Surface { return nil }

func (w *testWindow) Visible() bool { return w.shows > 0 && !w.destroyed }

func TestRootTouchRetainsPressAcrossCallbackUpdate(t *testing.T) {
	r := newRoot()
	t.Cleanup(r.unmountHost)
	win := &overlayInputWindow{testWindow: newTestWindow()}
	oldCalls, newCalls := 0, 0
	button := r.updateHost(win, Button("Tap").ID("tap").OnClick(func() { oldCalls++ })).(*gui.Button)
	button.Arrange(geometry.Rect(0, 0, 100, 40))
	dispatch := func(id gui.PointerID, kind events.EventType) {
		t.Helper()
		if err := win.DispatchEvent(events.PointerEvent{PointerType: gui.PointerTypeTouch, ID: id, EventType: kind, Position: geometry.Point{X: 20, Y: 20}}); err != nil {
			t.Fatal(err)
		}
	}
	dispatch(1, events.PointerDown)
	if got := r.updateHost(win, Button("Updated").ID("tap").OnClick(func() { newCalls++ })); got != button {
		t.Fatal("回调更新替换了控件")
	}
	dispatch(1, events.PointerUp)
	if oldCalls != 0 || newCalls != 1 {
		t.Fatal("触摸回调未随协调更新", oldCalls, newCalls)
	}
	dispatch(2, events.PointerDown)
	r.updateHost(win, Label("Replaced"))
	dispatch(2, events.PointerUp)
	if oldCalls != 0 || newCalls != 1 {
		t.Fatal("已替换控件执行了过期动作")
	}
}
