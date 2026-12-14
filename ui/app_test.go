package ui

import (
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/typography"
	"github.com/golang-gui/goui/style"
	"github.com/xuges/gothread"
)

func TestAppMountsAndUpdatesWindow(t *testing.T) {
	app := newWindowTestApplication()
	text := "first"
	builds := 0
	rt := newApp(app, func() RootView {
		builds++
		return Window("main").
			Title("Main").
			Content(Label(text))
	})

	if err := rt.rebuild(); err != nil {
		t.Fatal(err)
	}

	if len(app.windows) != 1 {
		t.Fatalf("expected one created window, got %d", len(app.windows))
	}
	win := app.windows[0]
	if win.id != "main" || win.title != "Main" || win.shows != 1 {
		t.Fatalf("unexpected window state: id=%q title=%q shows=%d", win.id, win.title, win.shows)
	}
	label := win.widget.(*gui.Label)
	if label.Text() != "first" || builds != 1 {
		t.Fatalf("unexpected initial content: text=%q builds=%d", label.Text(), builds)
	}

	text = "second"
	rt.RequestUpdate()
	rt.RequestUpdate()

	if len(app.posts) != 1 {
		t.Fatalf("expected one coalesced post, got %d", len(app.posts))
	}
	if label.Text() != "first" {
		t.Fatalf("update should be deferred, got %q", label.Text())
	}

	app.runPosted()
	if label.Text() != "second" || builds != 2 {
		t.Fatalf("unexpected updated content: text=%q builds=%d", label.Text(), builds)
	}
	if len(app.windows) != 1 || app.windows[0] != win {
		t.Fatal("same window id should reuse the existing gui.Window")
	}
}

func TestWindowAppearanceReconcilesBeforeShowAndOnUpdates(t *testing.T) {
	mode, declared := WindowAppearanceDark, true
	var atFirstMount []gui.WindowAppearanceMode
	app := newWindowTestApplication()
	rt := newApp(app, func() RootView {
		w := Window("main").Content(Build(func() View {
			if win := app.windows[0]; win.shows == 0 {
				atFirstMount = slices.Clone(win.appearances)
			}
			return Label("content")
		}))
		if declared {
			w = w.Appearance(mode)
		}
		return w
	})
	if err := rt.rebuild(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(atFirstMount, []gui.WindowAppearanceMode{gui.WindowAppearanceDark}) {
		t.Fatalf("首次挂载前应设置外观: %v", atFirstMount)
	}
	win := app.windows[0]
	if err := rt.rebuild(); err != nil {
		t.Fatal(err)
	}
	mode = WindowAppearanceLight
	if err := rt.rebuild(); err != nil {
		t.Fatal(err)
	}
	// 不支持外观的后端仍应更新内容，省略属性时尝试恢复 System。
	win.appearanceErr = gui.ErrWindowAppearanceUnsupported
	declared = false
	if err := rt.rebuild(); err != nil {
		t.Fatal(err)
	}
	wants := []gui.WindowAppearanceMode{gui.WindowAppearanceDark, gui.WindowAppearanceLight, gui.WindowAppearanceSystem}
	if len(app.windows) != 1 || win.shows != 1 || !slices.Equal(win.appearances, wants) {
		t.Fatalf("应更新现有窗口，仅转发变化的外观: %v, shows=%d, windows=%d", win.appearances, win.shows, len(app.windows))
	}
	if err := rt.reconcileWindows([]WindowView{Window("plain")}); err != nil {
		t.Fatal(err)
	}
	if len(app.windows[1].appearances) != 0 {
		t.Fatal("从未声明外观的窗口应使用原生默认外观")
	}
}

func TestWindowSkipTaskbarCreationOnly(t *testing.T) {
	app := newWindowTestApplication()
	skip := true
	rt := newApp(app, func() RootView {
		return Window("tool").Chrome(WindowChromeNone).SkipTaskbar(skip).Content(Label("tool"))
	})
	if err := rt.rebuild(); err != nil {
		t.Fatal(err)
	}
	if len(app.options) != 1 || !app.options[0].SkipTaskbar || app.options[0].Chrome != gui.WindowChromeNone {
		t.Fatalf("creation preferences not forwarded: %+v", app.options)
	}
	if err := rt.rebuild(); err != nil || len(app.windows) != 1 || app.windows[0].shows != 1 {
		t.Fatalf("identical declaration recreated/showed window: %v", err)
	}
	skip = false
	if err := rt.rebuild(); err == nil {
		t.Fatal("changing SkipTaskbar on a mounted window must fail")
	}
	if len(app.windows) != 1 || app.windows[0].destroyed {
		t.Fatal("rejected creation change replaced/destroyed window")
	}
	if Window("ordinary").options.SkipTaskbar || Window("ordinary").SkipTaskbar(true).SkipTaskbar(false).options.SkipTaskbar {
		t.Fatal("zero/default or explicit false did not restore ordinary preference")
	}
}

func TestWindowNoKeepRunningCreationOnly(t *testing.T) {
	app := newWindowTestApplication()
	excluded := true
	id := "inspector"
	rt := newApp(app, func() RootView {
		return Window(id).NoKeepRunning(excluded).Content(Label("inspect"))
	})
	t.Cleanup(rt.destroyAll)
	if err := rt.rebuild(); err != nil {
		t.Fatal(err)
	}
	first := app.windows[0]
	if len(app.options) != 1 || !app.options[0].NoKeepRunning || rt.FindWindow(id) != first {
		t.Fatal("NoKeepRunning 未传递或影响了窗口登记", app.options)
	}
	if err := rt.rebuild(); err != nil || len(app.windows) != 1 || first.shows != 1 {
		t.Fatal("相同声明重建了窗口", err)
	}
	excluded = false
	if err := rt.rebuild(); err == nil || !strings.Contains(err.Error(), "NoKeepRunning") || first.destroyed {
		t.Fatal("同一窗口 ID 修改创建选项未被拒绝，或破坏了旧窗口", err)
	}
	id = "ordinary"
	if err := rt.rebuild(); err != nil || len(app.options) != 2 || app.options[1].NoKeepRunning || !first.destroyed {
		t.Fatal("新窗口 ID 未采用新的退出参与选项", err, app.options)
	}
	if Window("default").options.NoKeepRunning || Window("explicit").NoKeepRunning(true).NoKeepRunning(false).options.NoKeepRunning {
		t.Fatal("默认值或最后一次设置未保留普通窗口语义")
	}
	if app.quits != 0 {
		t.Fatal("UI 协调层自行决定了应用退出")
	}
}

func TestWindowCenterCreationOnly(t *testing.T) {
	app := newWindowTestApplication()
	center := true
	rt := newApp(app, func() RootView {
		return Window("main").Size(360, 240).Center(center).Content(Label("centered"))
	})
	if err := rt.rebuild(); err != nil {
		t.Fatal(err)
	}
	if len(app.options) != 1 || !app.options[0].Center || app.options[0].Size != (geometry.Size{Width: 360, Height: 240}) {
		t.Fatalf("initial centering not forwarded: %+v", app.options)
	}
	if err := rt.rebuild(); err != nil || len(app.windows) != 1 || app.windows[0].shows != 1 {
		t.Fatalf("rebuild recreated or showed centered window: %v", err)
	}
	center = false
	if err := rt.rebuild(); err == nil {
		t.Fatal("changing Center on a mounted window must fail")
	}
	if len(app.windows) != 1 || app.windows[0].destroyed {
		t.Fatal("rejected creation change replaced or destroyed window")
	}
	if Window("main").options.Center || Window("main").Center(true).Center(false).options.Center {
		t.Fatal("default or explicit false did not restore platform placement")
	}
}

func TestNewWindowRegisteredForAfterUpdateBeforeShow(t *testing.T) {
	app := newWindowTestApplication()
	probe := &afterUpdateProbe{child: Label("ready").ID("child")}
	probe.Self = probe
	rt := newApp(app, func() RootView { return Window("prepared").Content(probe) })
	called := 0
	probe.callback = func(widget gui.Widget) {
		called++
		mount := rt.windows["prepared"]
		if mount == nil || mount.window.Widget() != widget || mount.root.widget() != widget || app.windows[0].shows != 0 {
			t.Fatal("hidden window not registered/mounted before preparation")
		}
		if gui.FindWidget(mount.window, "child") == nil {
			t.Fatal("preparation cannot find the completed child tree")
		}
	}
	if err := rt.rebuild(); err != nil {
		t.Fatal(err)
	}
	if called != 1 || app.windows[0].shows != 1 {
		t.Fatal("preparation/show order or counts changed")
	}
}

func TestAfterUpdateCanDiscardHiddenWindowWithoutShowingIt(t *testing.T) {
	app := newWindowTestApplication()
	probe := new(afterUpdateProbe)
	probe.Self = probe
	rt := newApp(app, func() RootView { return Window("discarded").Content(probe) })
	probe.callback = func(gui.Widget) { rt.windows["discarded"].window.Destroy() }
	if err := rt.rebuild(); err != nil {
		t.Fatal(err)
	}
	if !app.windows[0].destroyed || app.windows[0].shows != 0 || rt.windows["discarded"] != nil {
		t.Fatal("discarded hidden window was shown or registered again")
	}
}

func TestAfterUpdateCannotNestWindowBatch(t *testing.T) {
	application := newWindowTestApplication()
	probe := new(afterUpdateProbe)
	probe.Self = probe
	rt := newApp(application, func() RootView { return Window("prepared").Content(probe) })
	calls := 0
	probe.callback = func(gui.Widget) {
		calls++
		if err := rt.reconcileWindows(nil); err == nil {
			t.Fatal("completion callback entered a nested window batch")
		}
		if rt.windows["prepared"] == nil || application.windows[0].shows != 0 {
			t.Fatal("nested completion removed or showed the pending window")
		}
	}
	if err := rt.rebuild(); err != nil {
		t.Fatal(err)
	}
	if calls != 1 || application.windows[0].shows != 1 || rt.updatingHosts || rt.reconcilingHosts {
		t.Fatal("batch guard prevented normal completion or leaked")
	}
	// The guard applies only to synchronous nesting, not the next update.
	probe.callback = nil
	if err := rt.reconcileWindows(nil); err != nil {
		t.Fatal(err)
	}
}

func TestShowFailurePreservesCompletedWindowUntilCleanup(t *testing.T) {
	application := newWindowTestApplication()
	probe := new(afterUpdateProbe)
	probe.Self = probe
	failure := errors.New("show failed")
	rt := newApp(application, func() RootView { return Window("prepared").Content(probe) })
	probe.callback = func(gui.Widget) { application.windows[0].showErr = failure }
	if err := rt.rebuild(); !errors.Is(err, failure) {
		t.Fatalf("show error lost: %v", err)
	}
	window := application.windows[0]
	if window.destroyed || rt.windows["prepared"] == nil || window.Widget() == nil {
		t.Fatal("show failure destroyed content completed by AfterUpdate")
	}
	rt.destroyAll()
	if !window.destroyed {
		t.Fatal("normal application cleanup leaked the failed window")
	}
}

type transferCompletionView struct {
	ViewBase[transferCompletionView]
	children []View
	complete func(*gui.LinearBox)
}

func (v *transferCompletionView) Mount(BuildContext) gui.Widget {
	return gui.NewLinearBox(layout.DirectionVertical)
}
func (v *transferCompletionView) Update(ctx BuildContext, widget gui.Widget) {
	box := widget.(*gui.LinearBox)
	ctx.UpdateChildren(box, v.children)
	ctx.AfterUpdate(func() { v.complete(box) })
}
func (v *transferCompletionView) Unmount(BuildContext, gui.Widget) {}

func TestWindowCompletionTransferDoesNotReapplyStaleSourceDeclaration(t *testing.T) {
	for _, targetFirst := range []bool{false, true} {
		t.Run(fmt.Sprint("target-first=", targetFirst), func(t *testing.T) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			application := newWindowTestApplication()
			tracker := new(lifecycleTracker)
			var rt *app
			var original gui.Widget
			pending, moved := false, false
			makeView := func(target bool) *transferCompletionView {
				v := new(transferCompletionView)
				v.Self = v
				if target == moved {
					v.children = []View{transferView(tracker, "retained")}
				}
				v.complete = func(box *gui.LinearBox) {
					if !target || !pending || moved {
						return
					}
					source := rt.windows["source"].window.Widget().(*gui.LinearBox)
					if err := (&Coordinator{owner: windowContentNode(rt.windows["source"].root)}).TransferChild(original, box, func() error {
						source.RemoveChild(original)
						box.AddChild(original)
						return nil
					}, func() { moved = true; rt.RequestUpdate() }); err != nil {
						t.Fatal(err)
					}
				}
				return v
			}
			rt = newApp(application, func() RootView {
				source := Window("source").Content(makeView(false))
				if !pending {
					return source
				}
				target := Window("target").Content(makeView(true))
				if targetFirst {
					return Root().Windows(target, source)
				}
				return Root().Windows(source, target)
			})
			if err := rt.rebuild(); err != nil {
				t.Fatal(err)
			}
			original = rt.windows["source"].window.Widget().Children()[0]
			pending = true
			if err := rt.rebuild(); err != nil {
				t.Fatal(err)
			}
			application.runPosted()
			if !moved || tracker.mounts != 1 || tracker.unmounts != 0 || len(rt.windows["source"].window.Widget().Children()) != 0 || rt.windows["target"].window.Widget().Children()[0] != original {
				t.Fatalf("completion recreated or lost transferred node: moved=%v lifecycle=%+v", moved, tracker)
			}
			rt.destroyAll()
		})
	}
}

func TestAppFindWidgetByScopedID(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	guiApp := newWindowTestApplication()
	rt := newApp(guiApp, func() RootView {
		return Window("main").Content(VBox().Children(
			Label("one").ID("target").Name("peer"),
			Label("two").ID("other").Name("peer"),
		))
	})
	if err := rt.rebuild(); err != nil {
		t.Fatal(err)
	}
	got := rt.FindWidget("main", "target")
	if got == nil || got.ID() != "target" || got.Name() != "peer" {
		t.Fatalf("scoped lookup: widget=%v", got)
	}
	if missing := rt.FindWidget("other", "target"); missing != nil {
		t.Fatalf("unknown window lookup: widget=%v", missing)
	}
	if missing := rt.FindWidget("main", ""); missing != nil {
		t.Fatalf("empty ID lookup: widget=%v", missing)
	}
	if missing := rt.FindWidget("main", "absent"); missing != nil {
		t.Fatalf("unknown widget lookup: widget=%v", missing)
	}
	if err := rt.reconcileWindows(nil); err != nil {
		t.Fatal(err)
	}
	if missing := rt.FindWidget("main", "target"); missing != nil {
		t.Fatalf("removed window lookup: widget=%v", missing)
	}
}

func TestAppReplacesWindowWhenIDChanges(t *testing.T) {
	app := newWindowTestApplication()
	id := "first"
	rt := newApp(app, func() RootView {
		return Window(id).Content(Label(id))
	})

	if err := rt.rebuild(); err != nil {
		t.Fatal(err)
	}
	first := app.windows[0]

	id = "second"
	if err := rt.rebuild(); err != nil {
		t.Fatal(err)
	}

	if len(app.windows) != 2 {
		t.Fatalf("expected two created windows, got %d", len(app.windows))
	}
	if !first.destroyed {
		t.Fatal("old window was not destroyed after id changed")
	}
	second := app.windows[1]
	if second.id != "second" || second.destroyed {
		t.Fatalf("unexpected replacement window: id=%q destroyed=%v", second.id, second.destroyed)
	}
	if _, exists := rt.windows["first"]; exists {
		t.Fatal("old window mount was not removed")
	}
	if rt.windows["second"].window != second {
		t.Fatal("new window mount was not recorded")
	}
}

func TestAppWindowMinSize(t *testing.T) {
	app := newWindowTestApplication()
	mode := -1 // -1：初始未声明，0：仅宽度，1：双轴，2：移除声明。
	rt := newApp(app, func() RootView {
		wv := Window("main").Content(Label("main"))
		switch mode {
		case 0:
			wv = wv.MinWidth(320)
		case 1:
			wv = wv.MinSize(320, 240)
		}
		return wv
	})

	if err := rt.rebuild(); err != nil {
		t.Fatal(err)
	}
	win := app.windows[0]
	if len(win.minSizes) != 0 {
		t.Fatalf("未声明时不应设置窗口最小尺寸：%v", win.minSizes)
	}
	mode = 0
	rt.RequestUpdate()
	app.runPosted()

	// Width-only declaration forwards exactly once.
	want := geometry.Size{Width: 320}
	if len(win.minSizes) != 1 || win.minSizes[0] != want {
		t.Fatalf("MinWidth not forwarded once: %+v", win.minSizes)
	}

	// An identical rebuild must not re-issue the native call.
	rt.RequestUpdate()
	app.runPosted()
	if len(win.minSizes) != 1 {
		t.Fatalf("unchanged rebuild re-forwarded MinWidth: %+v", win.minSizes)
	}

	// Switching to a full MinSize updates both axes.
	mode = 1
	rt.RequestUpdate()
	app.runPosted()
	want = geometry.Size{Width: 320, Height: 240}
	if len(win.minSizes) != 2 || win.minSizes[1] != want {
		t.Fatalf("MinSize update not forwarded: %+v", win.minSizes)
	}

	// Removing all declarations clears back to the unbounded default.
	mode = 2
	rt.RequestUpdate()
	app.runPosted()
	want = geometry.Size{}
	if len(win.minSizes) != 3 || win.minSizes[2] != want {
		t.Fatalf("removed declaration did not clear the hint: %+v", win.minSizes)
	}
}

func TestAppCloseRequestCanPreventDestroy(t *testing.T) {
	app := newWindowTestApplication()
	preventClose := true
	destroys := 0
	rt := newApp(app, func() RootView {
		return Window("main").
			Content(Label("main")).
			OnCloseRequest(func(allow *bool) {
				if preventClose {
					*allow = false
				}
			}).
			OnDestroy(func() {
				destroys++
			})
	})

	if err := rt.rebuild(); err != nil {
		t.Fatal(err)
	}
	win := app.windows[0]

	if err := win.RequestClose(); err != nil {
		t.Fatal(err)
	}
	if win.destroyed {
		t.Fatal("close request was not prevented")
	}
	if destroys != 0 || app.quits != 0 {
		t.Fatalf("unexpected destroy side effects: destroys=%d quits=%d", destroys, app.quits)
	}

	preventClose = false
	rt.RequestUpdate()
	app.runPosted()

	if err := win.RequestClose(); err != nil {
		t.Fatal(err)
	}
	if !win.destroyed {
		t.Fatal("window was not destroyed after close request was allowed")
	}
	// The ui runtime destroys the window but does not decide to quit — that is
	// gui.Application's QuitOnLastWindowClosed policy, so app.quits stays 0.
	if destroys != 1 || app.quits != 0 {
		t.Fatalf("unexpected destroy handling: destroys=%d quits=%d", destroys, app.quits)
	}
	if len(rt.windows) != 0 {
		t.Fatal("destroyed window mount was not removed")
	}
}

func TestAppRejectsInvalidWindowIDs(t *testing.T) {
	app := newWindowTestApplication()
	rt := newApp(app, func() RootView {
		return Window("").Content(Label("bad"))
	})

	if err := rt.rebuild(); !errors.Is(err, ErrWindowIDEmpty) {
		t.Fatalf("expected ErrWindowIDEmpty, got %v", err)
	}
}

func TestAppAppliesRootStyleSheetOnChange(t *testing.T) {
	app := newWindowTestApplication()
	sheetA := style.Sheet(style.Name("button").Radius(4))
	sheetB := style.Sheet(style.Name("button").Radius(8))
	current := sheetA
	rt := newApp(app, func() RootView {
		return Root().
			StyleSheet(current).
			Windows(Window("main").Content(Label("x")))
	})

	if err := rt.rebuild(); err != nil {
		t.Fatal(err)
	}
	if len(app.sheets) != 1 {
		t.Fatalf("expected the root sheet applied once, got %d", len(app.sheets))
	}
	if r, ok := app.sheets[0].Resolve(style.Sel{Name: "button"}).CornerRadius(); !ok || r != geometry.UniformCornerRadius(4) {
		t.Fatalf("applied the wrong sheet: radius=%v ok=%v", r, ok)
	}

	// An identical sheet on the next rebuild must not re-apply: that would trigger a
	// redundant app-wide relayout every rebuild.
	if err := rt.rebuild(); err != nil {
		t.Fatal(err)
	}
	if len(app.sheets) != 1 {
		t.Fatalf("identical sheet should not re-apply, got %d applications", len(app.sheets))
	}

	// Swapping to a different sheet applies the new one (runtime re-skin).
	current = sheetB
	if err := rt.rebuild(); err != nil {
		t.Fatal(err)
	}
	if len(app.sheets) != 2 {
		t.Fatalf("swapped sheet should re-apply, got %d applications", len(app.sheets))
	}
	if r, ok := app.sheets[1].Resolve(style.Sel{Name: "button"}).CornerRadius(); !ok || r != geometry.UniformCornerRadius(8) {
		t.Fatalf("applied the wrong swapped sheet: radius=%v ok=%v", r, ok)
	}
}

func TestBeginRunIsOneShot(t *testing.T) {
	// activeRun sets a package-global latch that never clears; reset it so this test
	// does not consume Run for the rest of the package.
	t.Cleanup(func() {
		activeApp.Lock()
		activeApp.ran = false
		activeApp.Unlock()
	})

	if err := activeRun(); err != nil {
		t.Fatalf("first activeRun should succeed, got %v", err)
	}
	if err := activeRun(); !errors.Is(err, ErrAppRunOnce) {
		t.Fatalf("second activeRun should return ErrAppRunOnce, got %v", err)
	}
}

func TestAppHandleRunsThroughRuntime(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	app := newWindowTestApplication()
	builds := 0
	// The App handle passed into the build closure is the runtime itself.
	var handle App = newApp(app, func() RootView {
		builds++
		return Window("main").Content(Label("main"))
	})

	posted := false
	handle.Post(func() {
		posted = true
	})
	if posted {
		t.Fatal("Post should not run synchronously")
	}
	app.runPosted()
	if !posted {
		t.Fatal("Post did not run through the runtime")
	}

	synced := false
	handle.Sync(func() {
		synced = true
	})
	if !synced {
		t.Fatal("Sync should run inline on the UI goroutine")
	}

	handle.RequestUpdate()
	handle.RequestUpdate()
	if len(app.posts) != 1 {
		t.Fatalf("expected one coalesced update post, got %d", len(app.posts))
	}
	app.runPosted()
	if builds != 1 {
		t.Fatalf("expected one rebuild through RequestUpdate, got %d", builds)
	}
}

type windowTestApplication struct {
	activate signal.Signal0
	shutdown signal.Signal0
	options  []gui.WindowOptions
	posts    []func()
	windows  []*testWindow
	sheets   []style.StyleSheet
	quits    int
}

func newWindowTestApplication() *windowTestApplication {
	return new(windowTestApplication)
}

func (a *windowTestApplication) NewTimer() *gui.Timer { panic("unexpected NewTimer") }

func (a *windowTestApplication) OpenURL(string) error { panic("unexpected OpenURL") }

func (a *windowTestApplication) OpenPath(string) error { panic("unexpected OpenPath") }

func (a *windowTestApplication) Platform() platform.Platform {
	return nil
}

func (a *windowTestApplication) Typography() typography.Context {
	return nil
}

func (a *windowTestApplication) StyleSheet() style.StyleSheet {
	return nil
}

func (a *windowTestApplication) SetStyleSheet(sheet style.StyleSheet) {
	a.sheets = append(a.sheets, sheet)
}

func (a *windowTestApplication) Clipboard() gui.Clipboard {
	return nil
}

func (a *windowTestApplication) Settings() gui.Settings {
	return nil
}

func (a *windowTestApplication) FileDialog() gui.FileDialog {
	return &windowTestFileDialog{}
}

func (a *windowTestApplication) NewWindow(request *gui.WindowOptions) (gui.Window, error) {
	var options gui.WindowOptions
	if request != nil {
		options = *request
	}
	if err := options.Validate(); err != nil {
		return nil, err
	}
	a.options = append(a.options, options)
	win := newTestWindow()
	a.windows = append(a.windows, win)
	return win, nil
}

func (a *windowTestApplication) ConnectActivate(fn func()) signal.Handle {
	return a.activate.Connect(fn)
}
func (a *windowTestApplication) ConnectShutdown(fn func()) signal.Handle {
	return a.shutdown.Connect(fn)
}
func (a *windowTestApplication) Run() error { a.activate.Emit(); a.shutdown.Emit(); return nil }

func (a *windowTestApplication) Quit() {
	a.quits++
}

func (a *windowTestApplication) QuitOnLastWindowClosed() bool { return true }

func (a *windowTestApplication) SetQuitOnLastWindowClosed(bool) {}

func (a *windowTestApplication) Post(task func()) {
	a.posts = append(a.posts, task)
}

func (a *windowTestApplication) Windows() []gui.Window {
	windows := make([]gui.Window, 0, len(a.windows))
	for _, win := range a.windows {
		if !win.destroyed {
			windows = append(windows, win)
		}
	}
	return windows
}

func (a *windowTestApplication) Snapshot() gui.ApplicationInfo {
	return gui.ApplicationInfo{}
}

type windowTestFileDialog struct{}

func (f *windowTestFileDialog) OpenFile(owner gui.Surface, opts gui.DialogOptions, cb func([]gui.FileAccess, error)) {
	cb(nil, nil)
}

func (f *windowTestFileDialog) OpenDirectory(owner gui.Surface, opts gui.DialogOptions, cb func([]gui.FileAccess, error)) {
	cb(nil, nil)
}

func (f *windowTestFileDialog) SaveFile(owner gui.Surface, opts gui.DialogOptions, cb func([]gui.FileAccess, error)) {
	cb(nil, nil)
}

func (f *windowTestFileDialog) RestoreAccess([]byte) (gui.FileAccess, error) {
	return nil, errors.New("test: no stored access")
}

func (a *windowTestApplication) runPosted() {
	posts := a.posts
	a.posts = nil
	for _, post := range posts {
		post()
	}
}

// 窗口绘制信号只连接一次，重建使用最新闭包，省略回调后不保留旧行为。
func TestWindowAfterPaintUsesLatestDeclaration(t *testing.T) {
	app := newWindowTestApplication()
	version := 1
	var calls []int
	enabled := true
	rt := newApp(app, func() RootView {
		v := Window("custom").Chrome(WindowChromeNone).Transparent(true).Content(Label("content"))
		captured := version
		if enabled {
			v = v.OnAfterPaint(func(gui.Painter, geometry.Rectangle) { calls = append(calls, captured) })
		}
		return v
	})
	if err := rt.rebuild(); err != nil {
		t.Fatal(err)
	}
	if !app.options[0].Transparent {
		t.Fatal("透明选项未传递")
	}
	win := app.windows[0]
	bounds := geometry.Rect(0, 0, 50, 40)
	win.afterPaint.Emit(nil, bounds)
	version = 2
	if err := rt.rebuild(); err != nil {
		t.Fatal(err)
	}
	win.afterPaint.Emit(nil, bounds)
	if len(calls) != 2 || calls[0] != 1 || calls[1] != 2 {
		t.Fatalf("闭包旧值或重复连接: %v", calls)
	}
	enabled = false
	if err := rt.rebuild(); err != nil {
		t.Fatal(err)
	}
	win.afterPaint.Emit(nil, bounds)
	if len(calls) != 2 {
		t.Fatal("省略未移除回调")
	}
	enabled = true
	if err := rt.rebuild(); err != nil {
		t.Fatal(err)
	}
	rt.windows["custom"].disconnect()
	win.afterPaint.Emit(nil, bounds)
	if len(calls) != 2 {
		t.Fatal("卸载后遗留连接")
	}
	if Window("custom").Transparent(true).Transparent(false).options.Transparent {
		t.Fatal("false 未恢复默认值")
	}
}

// 默认分组与窗口绑定各占一个非可视协调节点；原有测试需要检查内容节点时，
// 越过这两层，继续对真实内容的订阅、身份和移交做原断言。
func windowContentNode(r *root) *node {
	if r.root == nil || r.root.body == nil {
		return nil
	}
	return r.root.body.body
}

// activationTestApplication 模拟启动线程等待、另一固定 UI 线程分发的原生循环。
type activationTestApplication struct {
	*windowTestApplication
	tasks chan func()
	quit  chan struct{}
	once  sync.Once
}

func (a *activationTestApplication) Post(fn func()) { a.tasks <- fn }
func (a *activationTestApplication) Quit()          { a.once.Do(func() { close(a.quit) }) }
func (a *activationTestApplication) Run() error {
	done := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(done)
		a.activate.Emit()
		for {
			select {
			case fn := <-a.tasks:
				fn()
			case <-a.quit:
				a.shutdown.Emit()
				return
			}
		}
	}()
	<-done
	return nil
}

type activationThreadView struct {
	ViewBase[activationThreadView]
	mounted, unmounted *int
	afterUpdate        func()
}

func (v *activationThreadView) Mount(BuildContext) gui.Widget {
	*v.mounted = gothread.GetId()
	return gui.NewLabel("ready")
}
func (v *activationThreadView) Update(ctx BuildContext, _ gui.Widget) { ctx.AfterUpdate(v.afterUpdate) }
func (v *activationThreadView) Unmount(BuildContext, gui.Widget)      { *v.unmounted = gothread.GetId() }

func TestRunBuildAndUnmountUseActivationThread(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	startup := gothread.GetId()
	backend := &activationTestApplication{windowTestApplication: newWindowTestApplication(), tasks: make(chan func(), 16), quit: make(chan struct{})}
	built, mounted, unmounted := 0, 0, 0
	view := &activationThreadView{mounted: &mounted, unmounted: &unmounted}
	view.Self = view
	var rt *app
	rt = newApp(backend, func() RootView { built = gothread.GetId(); return Window("main").Content(view) })
	view.afterUpdate = func() { rt.Post(rt.Quit) }
	if err := rt.run(); err != nil {
		t.Fatal(err)
	}
	if built == 0 || built == startup || mounted != built || unmounted != built {
		t.Fatalf("构建/挂载/清理未归属 UI 线程：startup=%d build=%d mount=%d unmount=%d", startup, built, mounted, unmounted)
	}
	select {
	case <-rt.finished:
	default:
		t.Fatal("Run 返回未通知等待者")
	}
}

func (a *windowTestApplication) NewSurface(*gui.SurfaceOptions) (gui.Surface, error) {
	return nil, platform.ErrUnsupported
}
func (a *windowTestApplication) Surfaces() []gui.Surface {
	var result []gui.Surface
	for _, w := range a.Windows() {
		result = append(result, w)
	}
	return result
}

func TestRunPassesApplicationIdentityBeforeBuild(t *testing.T) {
	t.Cleanup(func() {
		activeApp.Lock()
		activeApp.ran = false
		activeApp.Unlock()
	})
	// 无效 ID 不会创建原生应用；在独立 goroutine 中尝试 Run，隔离其线程锁定。
	result := make(chan error, 1)
	go func() {
		result <- Run("invalid application id", func(App) RootView {
			panic("build ran before application identity validation")
		})
	}()
	if err := <-result; err == nil || !strings.Contains(err.Error(), "invalid application id") {
		t.Fatalf("Run did not forward identity to GUI creation: %v", err)
	}
}

// 使用真实任务队列边界，不启动原生事件循环；工作线程投递，由锁定的测试线程显式执行。
type syncTestApplication struct {
	*windowTestApplication
	tasks chan func()
}

func (a *syncTestApplication) Post(fn func()) { a.tasks <- fn }

func TestAppSyncWaitsForExecutionOrExit(t *testing.T) {
	for _, mode := range []string{"execute", "quit", "native exit"} {
		t.Run(mode, func(t *testing.T) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			guiApp := &syncTestApplication{newWindowTestApplication(), make(chan func(), 1)}
			a := newApp(guiApp, nil)
			defer a.stop()
			result := make(chan bool, 1)
			go func() {
				executed := false
				a.Sync(func() { executed = true })
				result <- executed
			}()
			var task func()
			select {
			case task = <-guiApp.tasks:
			case <-time.After(time.Second):
				t.Fatal("Sync did not enqueue work")
			}
			select {
			case <-result:
				t.Fatal("Sync returned before its queued operation")
			default:
			}
			if mode == "execute" {
				task()
			} else {
				if mode == "quit" {
					a.Quit()
				}
				a.stop() // Run 退出时不排空尚未执行的任务。
			}
			select {
			case executed := <-result:
				if executed != (mode == "execute") {
					t.Fatalf("unexpected execution: %v", executed)
				}
			case <-time.After(time.Second):
				t.Fatal("Sync was not released")
			}
			if mode != "execute" {
				task() // 过期任务不能在调用返回后写结果。
			}
		})
	}
}

func TestAppSyncQuitDuringCallback(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	guiApp := &syncTestApplication{newWindowTestApplication(), make(chan func(), 1)}
	a := newApp(guiApp, nil)
	defer a.stop()
	result := make(chan int, 1)
	go func() {
		value := 0
		a.Sync(func() {
			a.Sync(func() { value = 1 }) // 同线程 Sync 必须立即执行。
			a.Quit()
			select {
			case <-a.finished:
				t.Error("Quit completed the app while a callback was still running")
			default:
			}
			value = 2 // 必须先让调用方观察到最终值，再解除等待。
		})
		result <- value
	}()
	select {
	case task := <-guiApp.tasks:
		task()
	case <-time.After(time.Second):
		t.Fatal("Sync did not enqueue work")
	}
	select {
	case value := <-result:
		if value != 2 {
			t.Fatalf("Sync returned an unfinished result: %d", value)
		}
	case <-time.After(time.Second):
		t.Fatal("Sync did not finish after its callback")
	}
}

func TestAppFindWindowLifecycle(t *testing.T) {
	for _, removal := range []string{"declaration", "native close"} {
		t.Run(removal, func(t *testing.T) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			a := newApp(newWindowTestApplication(), nil)
			defer a.stop()
			defer a.destroyAll()
			if a.FindWindow("main") != nil || a.FindWindow("") != nil {
				t.Fatal("lookup created a window before mounting")
			}
			views := []WindowView{Window("main"), Window("other")}
			if err := a.reconcileWindows(views); err != nil {
				t.Fatal(err)
			}
			first, other := a.FindWindow("main"), a.FindWindow("other")
			if first == nil || other == nil || first == other || a.FindWindow("absent") != nil {
				t.Fatal("lookup did not resolve exact window IDs")
			}
			views[0] = views[0].Title("updated")
			if err := a.reconcileWindows(views); err != nil {
				t.Fatal(err)
			}
			if a.FindWindow("main") != first || first.Title() != "updated" {
				t.Fatal("ordinary rebuild replaced the borrowed window")
			}
			if removal == "declaration" {
				if err := a.reconcileWindows(views[1:]); err != nil {
					t.Fatal(err)
				}
			} else if err := first.RequestClose(); err != nil {
				t.Fatal(err)
			}
			if a.FindWindow("main") != nil || !first.(*testWindow).destroyed {
				t.Fatal("removed window remained discoverable")
			}
			if err := a.reconcileWindows(views); err != nil {
				t.Fatal(err)
			}
			second := a.FindWindow("main")
			if second == nil || second == first || a.FindWindow("other") != other {
				t.Fatal("recreated ID did not resolve to a new object")
			}
			if !first.(*testWindow).destroyed {
				t.Fatal("old borrowed reference was retargeted")
			}
			a.Quit()
			// 清理前 mount 仍存在，但已停止的应用不能再暴露窗口。
			if a.FindWindow("main") != nil {
				t.Fatal("lookup returned a window after Quit")
			}
		})
	}
}

func TestAppFindWindowDuringUnmount(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	a := newApp(newWindowTestApplication(), nil)
	defer a.stop()
	w := newTestWindow()
	// 检查 UI 自身的销毁监听器删除映射之前的解绑区间。
	w.ConnectDestroy(func() {
		if a.FindWindow("main") != nil {
			t.Error("unmounting window remained discoverable")
		}
	})
	mount := &windowMount{hostMount: newHostMount(a, w, Surface("main")), window: w}
	a.windows["main"] = mount
	mount.connect()
	mount.destroy()
}

func TestAppFindWindowFromWorker(t *testing.T) {
	for _, mode := range []string{"execute", "removed", "exit"} {
		t.Run(mode, func(t *testing.T) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			guiApp := &syncTestApplication{newWindowTestApplication(), make(chan func(), 1)}
			a := newApp(guiApp, nil)
			defer a.stop()
			defer a.destroyAll()
			if err := a.reconcileWindows([]WindowView{Window("main")}); err != nil {
				t.Fatal(err)
			}
			want := a.FindWindow("main")
			result := make(chan gui.Window, 1)
			go func() { result <- a.FindWindow("main") }()
			var task func()
			select {
			case task = <-guiApp.tasks:
			case <-time.After(time.Second):
				t.Fatal("worker lookup did not dispatch to the UI thread")
			}
			select {
			case <-result:
				t.Fatal("lookup completed before UI dispatch")
			default:
			}
			switch mode {
			case "removed":
				if err := a.reconcileWindows(nil); err != nil {
					t.Fatal(err)
				}
				want = nil
				task()
			case "exit":
				want = nil
				a.stop()
			default:
				task()
			}
			select {
			case got := <-result:
				if got != want {
					t.Fatalf("lookup did not observe execution-time mount: got %v, want %v", got, want)
				}
			case <-time.After(time.Second):
				t.Fatal("lookup did not finish")
			}
			if mode == "exit" {
				task() // 被丢弃的任务不能在退出后再写返回结果。
			}
		})
	}
}

type afterUpdateProbe struct {
	ViewBase[afterUpdateProbe]
	child    View
	callback func(gui.Widget)
}

func (v *afterUpdateProbe) Mount(BuildContext) gui.Widget { return gui.NewButton() }
func (v *afterUpdateProbe) Update(ctx BuildContext, widget gui.Widget) {
	ctx.AfterUpdate(func() { v.callback(widget) })
	ctx.UpdateChild(widget.(gui.Bin), v.child)
}
func (v *afterUpdateProbe) Unmount(BuildContext, gui.Widget) {}

func TestAfterUpdateSeesCompletedChildAndWindowMount(t *testing.T) {
	r := newRoot()
	win := newTestWindow()
	called := 0
	probe := &afterUpdateProbe{child: Label("ready").ID("child")}
	probe.Self = probe
	probe.callback = func(widget gui.Widget) {
		called++
		if win.Widget() != widget {
			t.Fatal("callback ran before SetWidget")
		}
		child := widget.(gui.Bin).Child()
		if child == nil || child.ID() != "child" {
			t.Fatalf("callback observed incomplete child: %v", child)
		}
	}
	r.updateHost(win, probe)
	if called != 1 {
		t.Fatalf("callback count = %d", called)
	}
}

type supersedingProbe struct {
	ViewBase[supersedingProbe]
	called *int
}

func (v *supersedingProbe) Mount(BuildContext) gui.Widget { return gui.NewButton() }
func (v *supersedingProbe) Update(ctx BuildContext, widget gui.Widget) {
	ctx.UpdateChild(widget.(gui.Bin), &afterUpdateProbe{callback: func(gui.Widget) { *v.called += 100 }})
	ctx.UpdateChild(widget.(gui.Bin), &afterUpdateProbe{callback: func(gui.Widget) { *v.called++ }})
}
func (v *supersedingProbe) Unmount(BuildContext, gui.Widget) {}

func TestAfterUpdateSkipsSupersededOwner(t *testing.T) {
	r := newRoot()
	count := 0
	probe := &supersedingProbe{called: &count}
	probe.Self = probe
	r.update(probe)
	if count != 1 {
		t.Fatalf("superseded callback ran: %d", count)
	}
}
