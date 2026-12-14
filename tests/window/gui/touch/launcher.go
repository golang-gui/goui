package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/gui/diagnostics"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/theme/modern"
	"github.com/golang-gui/goui/ui"
)

// 默认功能首页。GUI 场景通过普通 WidgetView 接入同一宿主；UI 场景使用原有声明，
// 所有场景共用一份应用级诊断。返回前先停止本次计时器和观察者，再协调掉旧子树。
// -launcher -auto 通过正常 DispatchEvent 验证选择、返回、复位和重复挂载。
type touchFeature struct {
	id, title                           string
	auto, motion, fractional, transform bool
}

var touchFeatures = []touchFeature{
	{id: "touch", title: "基础触摸与滑动"},
	{id: "fractional", title: "小数行高连续滚动", fractional: true},
	{id: "transform", title: "双指平移、缩放和旋转", transform: true},
	{id: "check-touch", title: "自动校验：点击与滑动", auto: true},
	{id: "check-motion", title: "自动校验：滚动惯性", auto: true, motion: true},
	{id: "check-fractional", title: "自动校验：小数滚动", auto: true, fractional: true},
	{id: "check-transform", title: "自动校验：双指变换", auto: true, transform: true},
}

type touchLauncher struct {
	app                     ui.App
	host                    gui.Surface
	capture                 *diagnostics.Capture
	hud                     *diagnostics.HUD
	hudTarget               gui.Widget
	hudLayout               widgetLayoutStamp
	hudViewport             geometry.Rectangle
	hudPosition             geometry.Point
	timer                   *gui.Timer
	dir                     string
	settings                launcherSettings
	pixelSnap               *pixelSnapPreference
	active                  *touchFeature
	scenario                *scenario
	tuner                   *inertiaTuner
	transform               *transformScenario
	backend, notice, result string
	scale                   float32
	liveText                ui.State[string]
	auto                    bool
	verified                bool
	step, phase, frames     int
	deadline                time.Time
}

func runLauncher(dir string, settings launcherSettings, auto bool, settingsErr error, preference *pixelSnapPreference) {
	l := &touchLauncher{dir: dir, settings: settings, pixelSnap: preference, auto: auto, deadline: time.Now().Add(90 * time.Second), liveText: ui.MakeState("正在读取绘制状态…")}
	l.tuner = newInertiaTuner(dir, func() {
		if l.scenario != nil && l.scenario.tuner != nil && l.host != nil {
			if scroll, ok := gui.FindWidget(l.host, "scroll").(*gui.ScrollView); ok {
				scroll.SetInertiaParams(l.tuner.current())
			}
		}
		l.app.RequestUpdate()
	})
	if settingsErr != nil {
		l.notice = "读取启动设置失败，使用本次默认值：" + settingsErr.Error()
	}
	must(ui.Run("org.golanggui.Touch", func(app ui.App) ui.RootView {
		l.app = app
		root := ui.Root().StyleSheet(modern.Sheet(modern.Options{Dark: l.settings.Dark}))
		if mobile() {
			return root.Surface(ui.Surface("main").Content(l.content()).OnAfterPaint(l.afterPaint))
		}
		return root.Windows(ui.Window("main").Title("GOUI Touch").Size(420, 760).Content(l.content()).OnAfterPaint(l.afterPaint))
	}))
}

func (l *touchLauncher) content() ui.View {
	if l.active == nil {
		return l.home()
	}
	var content ui.View
	if l.transform != nil {
		if l.settings.View == "ui" {
			content = l.transform.uiContent()
		} else {
			content = imperativeContent(l.transform.guiContent)
		}
	} else {
		if l.settings.View == "ui" {
			content = l.scenario.uiContent()
		} else {
			content = imperativeContent(l.scenario.guiContent)
		}
	}
	header := []ui.View{
		ui.Button("返回首页").ID("launcher-back").MinSize(0, 48).OnClick(func() { l.app.Post(l.back) }),
		ui.Label(l.active.title + " · " + l.settings.View).WrapMode(gui.WrapWordChar).MainWeight(1),
	}
	if l.scenario != nil && l.scenario.tuner != nil {
		header = append(header, ui.Button("手感 "+l.tuner.slotName()).ID("tuning-toggle").MinSize(0, 48).OnClick(func() { l.tuner.expanded = true; l.app.RequestUpdate() }))
		diagnosticText := "诊断关"
		if l.tuner.diagnostic.enabled {
			diagnosticText = "诊断开"
		}
		header = append(header, ui.Button(diagnosticText).ID("scroll-diagnostics-toggle").MinSize(0, 48).OnClick(func() {
			d := &l.tuner.diagnostic
			d.enabled = !d.enabled
			if !d.enabled {
				d.finish("关闭（冻结）")
				d.release()
			}
			l.app.RequestUpdate()
		}))
		// 被覆盖的列表保留几何和运动；配置期间Tab不进入下层内容。
		content = ui.Overlay(ui.Modify(content).CanContainFocus(!l.tuner.expanded), ui.OverlayItem(l.tuner.panel(l.hudControl("tuning-hud-toggle").MainWeight(1))).Fill(true))
	}
	children := []ui.View{ui.HBox(header...).Spacing(8)}
	if l.result != "" {
		children = append(children, ui.Label(l.result).ID("launcher-result"))
	}
	children = append(children, ui.Modify(content).MainWeight(1))
	return ui.ContentBox(ui.VBox(children...).CrossAlign(layout.CrossStretch).Spacing(4)).ID("launcher-safe")
}

func (l *touchLauncher) home() ui.View {
	view := "GUI"
	if l.settings.View == "ui" {
		view = "UI"
	}
	theme := "浅色"
	if l.settings.Dark {
		theme = "深色"
	}
	children := []ui.View{
		ui.Label("GOUI 触摸测试"),
		ui.Build(func() ui.View { return ui.Label(l.liveText.Get()) }),
		l.hudControl("launcher-hud-toggle"),
		ui.Button("实现："+view+"（切换）").ID("launcher-view").MinSize(0, 48).OnClick(func() {
			if l.settings.View == "gui" {
				l.settings.View = "ui"
			} else {
				l.settings.View = "gui"
			}
			l.app.RequestUpdate()
		}),
		ui.Button("主题："+theme+"（切换）").ID("launcher-theme").MinSize(0, 48).OnClick(func() { l.settings.Dark = !l.settings.Dark; l.app.RequestUpdate() }),
	}
	for _, feature := range touchFeatures {
		children = append(children, ui.Button(feature.title).ID("case-"+feature.id).MinSize(0, 48).OnClick(func() { l.app.Post(func() { l.begin(feature) }) }))
	}
	startup := ui.VBox(
		ui.Label("下次启动的显示设置"),
		ui.Button("后端："+choiceLabel(l.settings.Painter)).ID("launcher-painter").MinSize(0, 48).OnClick(func() {
			choices := []string{"", "software", "opengl"}
			if runtime.GOOS == "windows" {
				choices = append(choices, "direct2d")
			}
			l.settings.Painter = nextChoice(l.settings.Painter, choices)
			l.app.RequestUpdate()
		}),
		ui.Button("缩放："+choiceLabel(l.settings.Scale)).ID("launcher-scale").MinSize(0, 48).OnClick(func() {
			l.settings.Scale = nextChoice(l.settings.Scale, []string{"", "1", "1.5", "2", "3"})
			l.app.RequestUpdate()
		}),
		l.pixelSnap.uiControl(),
		ui.Button("保存启动设置").ID("launcher-save").MinSize(0, 48).OnClick(func() {
			if err := saveLauncherSettings(filepath.Join(l.dir, "settings.json"), l.settings); err != nil {
				l.notice = "保存失败：" + err.Error()
			} else {
				l.notice = "已保存。请在系统中结束应用进程后重新打开，显示设置将生效。"
			}
			l.app.RequestUpdate()
		}),
		ui.Label(l.notice).WrapMode(gui.WrapWordChar).ID("launcher-notice"),
	).Spacing(8).CrossAlign(layout.CrossStretch).ID("launcher-startup-settings")
	children = append(children, startup)
	return ui.ContentBox(ui.ScrollView(ui.VBox(children...).Spacing(8).Padding(16).CrossAlign(layout.CrossStretch)).Direction(ui.ScrollVertical).ID("launcher-scroll")).ID("launcher-safe")
}

func choiceLabel(value string) string {
	if value == "" {
		return "自动"
	}
	return value
}
func nextChoice(value string, choices []string) string {
	for i, choice := range choices {
		if value == choice {
			return choices[(i+1)%len(choices)]
		}
	}
	return choices[0]
}

func (l *touchLauncher) begin(feature touchFeature) {
	if l.active != nil {
		return
	}
	l.active, l.result = &feature, ""
	viewMode = l.settings.View
	complete := func() { l.result = "校验通过"; l.app.RequestUpdate() }
	if feature.transform {
		l.transform = newTransformScenario(l.dir, feature.auto, false, l.pixelSnap)
		l.transform.capture, l.transform.onComplete = l.capture, complete
	} else {
		l.scenario = newScenario(l.dir, feature.auto, feature.motion, false, feature.fractional, l.settings.Dark, l.pixelSnap)
		l.scenario.capture, l.scenario.onComplete = l.capture, complete
		if feature.id == "touch" && !l.auto {
			l.scenario.tuner = l.tuner
			l.tuner.expanded = false
			l.tuner.pad = -1
			l.tuner.syncText()
		}
	}
	l.app.RequestUpdate()
}

func (l *touchLauncher) closeSession() {
	if l.scenario != nil {
		l.scenario.close()
		l.scenario = nil
	}
	if l.transform != nil {
		l.transform.close()
		l.transform = nil
	}
}

func (l *touchLauncher) back() {
	l.closeSession()
	l.active, l.result = nil, ""
	l.app.RequestUpdate()
}

func (l *touchLauncher) afterPaint(p gui.Painter, _ geometry.Rectangle) {
	l.frames++
	l.scale = p.PixelScale()
	if l.host == nil {
		l.host = l.app.FindSurface("main")
		require(l.host != nil, "功能首页缺少宿主")
		var err error
		l.capture, err = diagnostics.Start(gui.App, diagnostics.Options{})
		must(err)
		l.app.RequestUpdate() // 首帧后启用HUD入口。
		l.timer = gui.App.NewTimer()
		l.timer.ConnectTimeout(l.tick)
		must(l.timer.Start(50 * time.Millisecond))
		gui.App.ConnectShutdown(func() { l.closeSession(); l.hideHUD(); l.timer.Stop(); l.capture.Stop() })
	}
	l.positionHUD()
	if a := l.scenario; a != nil && gui.FindWidget(l.host, "action") != nil {
		if a.host == nil {
			a.start(gui.App, l.host)
		}
		a.afterPaint(p)
	}
	if a := l.transform; a != nil && gui.FindWidget(l.host, "canvas") != nil {
		if a.host == nil {
			a.start(gui.App, l.host)
		}
		a.frames++
	}
}

func (l *touchLauncher) tick() {
	if _, err := os.Stat(filepath.Join(l.dir, "stop")); err == nil {
		l.app.Quit()
		return
	}
	if l.scenario != nil && l.scenario.deferScrollReports(time.Now()) {
		return
	}
	for _, root := range l.capture.Snapshot().Roots {
		if root.ID == "main" {
			l.backend = root.Backend
		}
	}
	if l.backend != "" {
		checkPainter(l.backend)
	}
	text := fmt.Sprintf("当前后端：%s\n当前缩放：%g px/DIP · PixelSnap：%s", l.backend, l.scale, pixelSnapPolicy())
	if text != l.liveText.Peek() {
		l.liveText.Set(text)
	}
	if l.auto {
		l.exercise()
	}
	l.save()
}

func (l *touchLauncher) save() {
	active := ""
	if l.active != nil {
		active = l.active.id
	}
	data, err := json.MarshalIndent(map[string]any{"backend": l.backend, "scale": l.scale, "settings": l.settings, "active": active, "notice": l.notice, "result": l.result, "verified": l.verified, "step": l.step, "snapshot": l.host.Snapshot(), "inertiaTuning": l.tuner.settings, "tuningExpanded": l.tuner.expanded, "hudEnabled": l.hud != nil, "hudPosition": l.hudPosition, "tuningPad": l.tuner.pad}, "", "  ")
	must(err)
	path := filepath.Join(l.dir, "launcher.json")
	must(os.WriteFile(path+".tmp", data, 0600))
	must(os.Rename(path+".tmp", path))
}

// 命令式场景作为一个普通 WidgetView 挂载；不为 GUI/声明式入口另建宿主或协调器。
type imperativeTouchView struct {
	ui.ViewBase[imperativeTouchView]
	build func() gui.Widget
}

func imperativeContent(build func() gui.Widget) *imperativeTouchView {
	v := &imperativeTouchView{build: build}
	v.Self = v
	return v
}
func (v *imperativeTouchView) Mount(ui.BuildContext) gui.Widget  { return v.build() }
func (*imperativeTouchView) Update(ui.BuildContext, gui.Widget)  {}
func (*imperativeTouchView) Unmount(ui.BuildContext, gui.Widget) {}

// 标准HUD与滚动图表分别控制，共用应用级Capture，不改变列表或惯性参数。
func (l *touchLauncher) hudControl(id string) *ui.ButtonView {
	text := "HUD：关"
	if l.hud != nil {
		text = "HUD：开"
	}
	return ui.Button(text).ID(id).MinSize(0, 44).Enabled(l.capture != nil && l.host != nil).OnClick(l.toggleHUD)
}
func (l *touchLauncher) hideHUD() {
	if l.hud != nil {
		l.hud.Destroy()
		l.hud = nil
	}
	l.hudTarget = nil
	l.hudLayout = widgetLayoutStamp{}
	l.hudViewport = geometry.Rectangle{}
	l.hudPosition = geometry.Point{}
}
func (l *touchLauncher) toggleHUD() {
	if l.capture == nil || l.host == nil {
		return
	}
	if l.hud != nil {
		l.hideHUD()
	} else {
		h, err := l.capture.ShowHUD(l.host)
		if err != nil {
			l.notice = "HUD开启失败：" + err.Error()
			l.tuner.notice.Set(l.notice)
		} else {
			l.hud = h
			l.positionHUD()
		}
	}
	l.app.RequestUpdate()
}
func (l *touchLauncher) positionHUD() {
	if l.hud == nil || l.host == nil {
		return
	}
	var target gui.Widget
	for _, id := range []string{"scroll", "canvas", "launcher-scroll"} {
		if target = gui.FindWidget(l.host, id); target != nil {
			break
		}
	}
	if target == nil {
		return
	}
	var viewport geometry.Rectangle
	if scroll, ok := target.(*gui.ScrollView); ok {
		viewport = scroll.ScrollGeometry().Viewport
	} else {
		viewport = geometry.Rectangle{Size: target.Rect().Size}
	}
	if target != l.hudTarget {
		l.hudTarget = target
		l.hudLayout = widgetLayoutStamp{}
	}
	changed := l.hudLayout.changed(target)
	if !changed && viewport == l.hudViewport {
		return
	}
	l.hudViewport = viewport
	bounds := target.Snapshot().Bounds
	l.hudPosition = geometry.Point{X: bounds.X + viewport.X + 12, Y: bounds.Y + viewport.Y + 12}
	l.hud.SetPosition(l.hudPosition)
}
