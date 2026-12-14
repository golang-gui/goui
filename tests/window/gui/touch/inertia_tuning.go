package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/ui"
)

// 两组配置只属于手工基础触摸场景；自动回归始终使用默认值。
// 面板完整覆盖测试区，使用普通 Overlay；收起不卸载或重建下层列表。
type inertiaTuningSettings struct {
	Selected int                        `json:"selected"`
	Slots    [2]gui.ScrollInertiaParams `json:"slots"`
}

type inertiaTuner struct {
	settings                       inertiaTuningSettings
	path                           string
	expanded                       bool
	changed                        func()
	velocityText, decelerationText ui.State[string]
	notice, summary                ui.State[string]
	motion                         observedInertia
	diagnostic                     scrollDiagnostics
	pad                            int
	padReplace                     bool
	padText                        ui.State[string]
}

type observedInertia struct {
	tracking, active       bool
	pointer                events.PointerID
	down                   geometry.Point
	started, previous      time.Time
	lastMoved              time.Time
	from, last, firstSpeed float32
	points                 []geometry.Point
	duration               time.Duration
	distance               float32
}

func defaultInertiaTuning() inertiaTuningSettings {
	return inertiaTuningSettings{Slots: [2]gui.ScrollInertiaParams{{VelocityScale: 1, DecelerationScale: 1}, {VelocityScale: .85, DecelerationScale: .35}}}
}

func (s inertiaTuningSettings) validate() error {
	if s.Selected < 0 || s.Selected > 1 {
		return fmt.Errorf("请选择 A 或 B")
	}
	for _, o := range s.Slots {
		if !(o.VelocityScale >= .25 && o.VelocityScale <= 1.5) || !(o.DecelerationScale >= .05 && o.DecelerationScale <= 2) {
			return fmt.Errorf("初速范围 0.25–1.50，阻力范围 0.05–2.00")
		}
	}
	return nil
}

func loadInertiaTuning(path string) (inertiaTuningSettings, error) {
	defaults := defaultInertiaTuning()
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return defaults, nil
	}
	if err != nil {
		return defaults, err
	}
	var settings inertiaTuningSettings
	if err = json.Unmarshal(data, &settings); err == nil {
		err = settings.validate()
	}
	if err != nil {
		return defaults, err
	}
	return settings, nil
}

func newInertiaTuner(dir string, changed func()) *inertiaTuner {
	t := &inertiaTuner{pad: -1, padText: ui.MakeState(""), path: filepath.Join(dir, "inertia.json"), changed: changed, notice: ui.MakeState("参数从下一次甩动生效；点击保存后下次启动保留。"), summary: ui.MakeState("尚无观测。收起面板，在列表中间甩动后再打开。")}
	settings, err := loadInertiaTuning(t.path)
	t.settings = settings
	if err != nil {
		t.notice.Set("读取手感配置失败，已采用默认值：" + err.Error())
	}
	t.velocityText = ui.MakeState("")
	t.decelerationText = ui.MakeState("")
	t.syncText()
	return t
}
func (t *inertiaTuner) current() gui.ScrollInertiaParams {
	return t.settings.Slots[t.settings.Selected]
}
func (t *inertiaTuner) slotName() string { return string(rune('A' + t.settings.Selected)) }
func (t *inertiaTuner) syncText() {
	o := t.current()
	t.velocityText.Set(fmt.Sprintf("%.2f", o.VelocityScale))
	t.decelerationText.Set(fmt.Sprintf("%.2f", o.DecelerationScale))
}
func (t *inertiaTuner) selectSlot(index int) { t.settings.Selected = index; t.syncText(); t.changed() }
func (t *inertiaTuner) setValue(velocity bool, value float32) {
	o := t.current()
	value = float32(math.Round(float64(value)*100) / 100)
	if velocity {
		o.VelocityScale = max(.25, min(1.5, value))
	} else {
		o.DecelerationScale = max(.05, min(2, value))
	}
	t.settings.Slots[t.settings.Selected] = o
	t.syncText()
	t.notice.Set("已应用到下一次甩动；当前运动保持原参数。")
	t.changed()
}
func (t *inertiaTuner) applyText() { t.commitText() }
func (t *inertiaTuner) commitText() bool {
	v, ev := strconv.ParseFloat(t.velocityText.Peek(), 32)
	d, ed := strconv.ParseFloat(t.decelerationText.Peek(), 32)
	next := t.settings
	next.Slots[next.Selected] = gui.ScrollInertiaParams{VelocityScale: float32(v), DecelerationScale: float32(d)}
	if ev != nil || ed != nil {
		t.notice.Set("请输入有效数字。")
		return false
	}
	if err := next.validate(); err != nil {
		t.notice.Set(err.Error())
		return false
	}
	t.settings = next
	t.notice.Set("已应用到下一次甩动；当前运动保持原参数。")
	t.changed()
	return true
}
func (t *inertiaTuner) save() {
	if err := t.settings.validate(); err != nil {
		t.notice.Set(err.Error())
		return
	}
	data, err := json.MarshalIndent(t.settings, "", "  ")
	if err == nil {
		err = os.WriteFile(t.path+".tmp", data, 0600)
	}
	if err == nil {
		err = os.Rename(t.path+".tmp", t.path)
	}
	if err != nil {
		t.notice.Set("保存失败：" + err.Error())
		return
	}
	t.notice.Set("已保存 A/B 两组参数和当前选择，下次启动恢复。")
}
func (t *inertiaTuner) reset() {
	t.settings.Slots[t.settings.Selected] = gui.ScrollInertiaParams{VelocityScale: 1, DecelerationScale: 1}
	t.syncText()
	t.changed()
	t.notice.Set("当前组已恢复初速 1.00、阻力 1.00；点击保存后持久保留。")
}
func (t *inertiaTuner) panel(extra ...ui.View) ui.View {
	o := t.current()
	row := func(name, id string, velocity bool, value, low, high float32, text *ui.State[string]) ui.View {
		return ui.VBox(ui.Label(name), ui.HBox(
			newTuningSliderView(value, low, high, func(v float32) { t.setValue(velocity, v) }).ID(id+"-slider").Name(name).MainWeight(1),
			ui.Button("−").ID(id+"-minus").MinSize(40, 44).OnClick(func() { t.setValue(velocity, value-.05) }),
			t.numberInput(id+"-input", velocity, text),
			ui.Button("+").ID(id+"-plus").MinSize(40, 44).OnClick(func() { t.setValue(velocity, value+.05) }),
		).Spacing(4)).Spacing(2).CrossAlign(layout.CrossStretch)
	}
	slots := []ui.View{
		ui.Button("选择 A").ID("tuning-a").MainWeight(1).MinSize(0, 44).OnClick(func() { t.selectSlot(0) }),
		ui.Button("选择 B").ID("tuning-b").MainWeight(1).MinSize(0, 44).OnClick(func() { t.selectSlot(1) }),
	}
	slots = append(slots, extra...)
	controls := ui.VBox(
		ui.HBox(slots...).Spacing(8),
		row("初速倍率 · 降低可减弱松手时的冲劲", "tuning-velocity", true, o.VelocityScale, .25, 1.5, &t.velocityText),
		row("阻力倍率 · 降低可延长惯性尾段", "tuning-deceleration", false, o.DecelerationScale, .05, 2, &t.decelerationText),
		ui.HBox(ui.Button("应用数值").ID("tuning-apply").MainWeight(1).MinSize(0, 44).OnClick(t.applyText), ui.Button("恢复默认").ID("tuning-reset").MainWeight(1).MinSize(0, 44).OnClick(t.reset), ui.Button("保存 A/B").ID("tuning-save").MainWeight(1).MinSize(0, 44).OnClick(t.save)).Spacing(6),
		ui.Build(func() ui.View { return ui.Label(t.notice.Get()).ID("tuning-notice").WrapMode(gui.WrapWordChar) }),
		ui.Build(func() ui.View { return ui.Label(t.summary.Get()).ID("tuning-summary").WrapMode(gui.WrapWordChar) }),
		ui.Label("松手后的滚动速度（逐帧观测；仅记录本视口）"),
		ui.DrawingArea(t.drawGraph).ID("tuning-graph").MinSize(0, 88),
	).Spacing(8).Padding(10).CrossAlign(layout.CrossStretch)
	body := ui.VBox(
		ui.HBox(ui.Label("滚动手感 · 当前 "+t.slotName()).MainWeight(1), ui.Button("收起并试滑").ID("tuning-close").MinSize(0, 44).OnClick(func() { t.expanded = false; t.changed() })).Spacing(6).Padding(8),
		ui.ScrollView(controls).Direction(ui.ScrollVertical).VScrollBarOptions(ui.ScrollBarOptions{Policy: ui.ScrollBarAlways}).ID("tuning-panel-scroll"),
	).CrossAlign(layout.CrossStretch).Style("window")
	return ui.Overlay(ui.Modify(body).CanContainFocus(t.pad < 0), ui.OverlayItem(t.numberPad()).Fill(true)).ID("tuning-panel").Visible(t.expanded)
}

// 观测来自普通输入和绘制后偏移，不导出或读取 ScrollView 的私有运动状态。
func (t *inertiaTuner) input(e events.PointerEvent, sv *gui.ScrollView) {
	m := &t.motion
	if e.EventType == events.PointerDown {
		if m.active {
			m.active = false
			t.diagnostic.finish("触摸接管（冻结）")
			t.updateSummary()
		}
		b := sv.Snapshot().Bounds
		p := e.Position
		m.tracking = p.X >= b.X && p.X < b.X+b.Width && p.Y >= b.Y && p.Y < b.Y+b.Height
		m.pointer, m.down = e.ID, p
	} else if m.tracking && e.ID == m.pointer {
		if e.EventType == events.PointerCancel {
			m.tracking = false
		}
		if e.EventType == events.PointerUp {
			m.tracking = false
			if math.Abs(float64(e.Position.Y-m.down.Y)) < 5 {
				return
			}
			now := time.Now()
			*m = observedInertia{active: true, started: now, previous: now, lastMoved: now, from: sv.ScrollY(), last: sv.ScrollY()}
			t.diagnostic.begin(now, sv.ScrollY(), t.diagnostic.scale)
		}
	}
}
func (t *inertiaTuner) frame(position float32, now time.Time) {
	m := &t.motion
	if !m.active {
		return
	}
	if !now.After(m.previous) {
		return
	}
	dt := now.Sub(m.previous).Seconds()
	delta := position - m.last
	if delta != 0 {
		speed := float32(math.Abs(float64(delta)) / dt)
		if dt > 0 && len(m.points) < 512 {
			m.points = append(m.points, geometry.Point{X: float32(now.Sub(m.started).Seconds()), Y: speed})
			if len(m.points) == 1 {
				m.firstSpeed = speed
			}
		}
		m.lastMoved = now
		m.duration = now.Sub(m.started)
		m.distance = position - m.from
	} else {
		if len(m.points) > 0 && len(m.points) < 512 {
			m.points = append(m.points, geometry.Point{X: float32(now.Sub(m.started).Seconds())})
		}
	}
	m.last, m.previous = position, now
}
func (t *inertiaTuner) settle(now time.Time) {
	m := &t.motion
	moved := m.lastMoved
	if moved.IsZero() {
		moved = m.started
	}
	if m.active && now.Sub(moved) >= scrollReportQuietPeriod {
		m.active = false
	}
}

func (t *inertiaTuner) updateSummary() {
	m := &t.motion
	if len(m.points) == 0 {
		if !m.started.IsZero() && !m.active {
			t.setSummary("本次未观测到松手后滑行。可在列表中间尝试更快甩动。")
		}
		return
	}
	t.setSummary(fmt.Sprintf("上次观测：首段约 %.0f DIP/s\n惯性 %.0f ms · 距离 %.1f DIP", m.firstSpeed, float64(m.duration)/float64(time.Millisecond), math.Abs(float64(m.distance))))
}
func (t *inertiaTuner) drawGraph(p gui.Painter, size geometry.Size) {
	p.FillRect(geometry.Rectangle{Size: size}, graphics.RGB(228, 232, 238))
	points := t.motion.points
	var peak float32
	for _, v := range points {
		peak = max(peak, v.Y)
	}
	if len(points) < 2 || peak <= 0 {
		return
	}
	end := points[len(points)-1].X
	if end <= 0 {
		return
	}
	mapPoint := func(v geometry.Point) geometry.Point {
		return geometry.Point{X: 8 + (size.Width-16)*v.X/end, Y: size.Height - 8 - (size.Height-16)*v.Y/peak}
	}
	for i := 1; i < len(points); i++ {
		p.DrawLine(mapPoint(points[i-1]), mapPoint(points[i]), 1.5, graphics.RGB(40, 105, 205))
	}
}

// 本用例的轻量滑杆；输入走普通 Drag/Key controller，快照提供 slider role 和范围。
type tuningSlider struct {
	gui.WidgetBase
	value, low, high float32
	changed          func(float32)
}

func newTuningSlider(low, high float32) *tuningSlider {
	s := &tuningSlider{low: low, high: high}
	s.SetMinSize(geometry.Size{Width: 80, Height: 44})
	s.SetFocusable(true)
	drag := gui.NewDragEventController()
	update := func(_ gui.EventContext, i gui.DragInfo) {
		width := s.Rect().Width - 24
		if width > 0 {
			s.change(s.low + (s.high-s.low)*max(0, min(1, (i.Position.X-12)/width)))
		}
	}
	drag.ConnectBegin(update)
	drag.ConnectUpdate(update)
	drag.ConnectEnd(update)
	s.AddEventController(drag)
	key := gui.NewKeyEventController()
	key.ConnectKeyDown(func(ctx gui.EventContext, e events.KeyEvent) {
		v := s.value
		switch e.Key {
		case events.KeyArrowLeft:
			v -= .01
		case events.KeyArrowRight:
			v += .01
		case events.KeyHome:
			v = s.low
		case events.KeyEnd:
			v = s.high
		default:
			return
		}
		s.change(v)
		ctx.StopPropagation()
	})
	s.AddEventController(key)
	return s
}
func (s *tuningSlider) change(value float32) {
	s.value = max(s.low, min(s.high, value))
	s.RequestPaint()
	if s.changed != nil {
		s.changed(s.value)
	}
}
func (s *tuningSlider) Paint(p gui.Painter) {
	w, h := s.Rect().Width, s.Rect().Height
	if w <= 24 {
		return
	}
	p.FillRoundRect(geometry.Rect(12, h/2-3, w-24, 6), 3, graphics.RGB(145, 154, 169))
	x := 12 + (w-24)*(s.value-s.low)/(s.high-s.low)
	p.FillEllipse(geometry.Point{X: x, Y: h / 2}, 10, 10, graphics.RGB(40, 105, 205))
}
func (s *tuningSlider) Snapshot() gui.WidgetInfo {
	info := s.WidgetBase.Snapshot()
	info.Role = gui.Role("slider")
	info.Range = &gui.RangeInfo{Value: s.value, Min: s.low, Max: s.high, Direction: layout.DirectionHorizontal}
	info.Actions = []gui.Action{gui.ActionFocus}
	return info
}

type tuningSliderView struct {
	ui.ViewBase[tuningSliderView]
	value, low, high float32
	changed          func(float32)
}

func newTuningSliderView(value, low, high float32, changed func(float32)) *tuningSliderView {
	v := &tuningSliderView{value: value, low: low, high: high, changed: changed}
	v.Self = v
	return v
}
func (v *tuningSliderView) Mount(ui.BuildContext) gui.Widget { return newTuningSlider(v.low, v.high) }
func (v *tuningSliderView) Update(_ ui.BuildContext, w gui.Widget) {
	s := w.(*tuningSlider)
	s.value, s.low, s.high, s.changed = v.value, v.low, v.high, v.changed
	s.RequestPaint()
}
func (*tuningSliderView) Unmount(_ ui.BuildContext, w gui.Widget) { w.(*tuningSlider).changed = nil }

func (t *inertiaTuner) observation() map[string]any {
	m := &t.motion
	return map[string]any{"active": m.active, "durationMS": float64(m.duration) / float64(time.Millisecond), "distance": m.distance, "firstFrameSpeed": m.firstSpeed, "samples": len(m.points)}
}

// 移动端用例自带数字面板，不依赖尚未提供的Android键盘/IME接入。
// 桌面继续使用普通TextInput；两种入口共用校验、应用与持久化路径。
func (t *inertiaTuner) numberInput(id string, velocity bool, text *ui.State[string]) ui.View {
	if !mobile() {
		return ui.TextInput().ID(id).BindText(text).MinSize(72, 44).MaxSize(84, 0).OnSubmit(t.applyText)
	}
	return ui.Button(text.Peek()).ID(id).MinSize(84, 44).MaxSize(84, 0).OnClick(func() { t.openPad(velocity) })
}
func (t *inertiaTuner) openPad(velocity bool) {
	t.pad = 1
	value := t.decelerationText.Peek()
	if velocity {
		t.pad = 0
		value = t.velocityText.Peek()
	}
	t.padText.Set(value)
	t.padReplace = true
	t.changed()
}
func (t *inertiaTuner) pressPad(key string) {
	text := t.padText.Peek()
	switch key {
	case "clear":
		text = ""
	case "backspace":
		if t.padReplace {
			text = ""
		} else if len(text) > 0 {
			text = text[:len(text)-1]
		}
	default:
		if t.padReplace {
			text = ""
		}
		if key == "." && strings.Contains(text, ".") {
			return
		}
		if dot := strings.IndexByte(text, '.'); key != "." && dot >= 0 && len(text)-dot > 2 {
			return
		}
		if len(text) >= 6 {
			return
		}
		if key == "." && text == "" {
			text = "0"
		}
		text += key
	}
	t.padReplace = false
	t.padText.Set(text)
}
func (t *inertiaTuner) cancelPad() { t.pad = -1; t.syncText(); t.changed() }
func (t *inertiaTuner) confirmPad() {
	if t.pad == 0 {
		t.velocityText.Set(t.padText.Peek())
	} else {
		t.decelerationText.Set(t.padText.Peek())
	}
	if t.commitText() {
		t.pad = -1
		t.changed()
	}
}
func (t *inertiaTuner) numberPad() ui.View {
	title, hint := "输入阻力倍率", "范围 0.05–2.00 · 最多两位小数"
	if t.pad == 0 {
		title, hint = "输入初速倍率", "范围 0.25–1.50 · 最多两位小数"
	}
	var rows []ui.View
	rows = append(rows, ui.Build(func() ui.View { return ui.Label(t.padText.Get()).ID("tuning-keypad-value").MinSize(0, 44) }), ui.Label(hint))
	for _, keys := range [][]string{{"7", "8", "9"}, {"4", "5", "6"}, {"1", "2", "3"}, {"0", ".", "backspace"}} {
		var buttons []ui.View
		for _, key := range keys {
			caption := key
			if key == "backspace" {
				caption = "退格"
			}
			buttons = append(buttons, ui.Button(caption).ID("tuning-key-"+key).MinSize(0, 44).MainWeight(1).OnClick(func() { t.pressPad(key) }))
		}
		rows = append(rows, ui.HBox(buttons...).Spacing(6))
	}
	rows = append(rows, ui.HBox(ui.Button("清空").ID("tuning-key-clear").MinSize(72, 44).OnClick(func() { t.pressPad("clear") }), ui.Button("确认并应用").ID("tuning-key-confirm").MainWeight(1).MinSize(0, 44).OnClick(t.confirmPad)).Spacing(6), ui.Build(func() ui.View { return ui.Label(t.notice.Get()).WrapMode(gui.WrapWordChar) }))
	return ui.VBox(ui.HBox(ui.Label(title).MainWeight(1), ui.Button("取消").ID("tuning-key-cancel").MinSize(0, 44).OnClick(t.cancelPad)).Spacing(6).Padding(8), ui.ScrollView(ui.VBox(rows...).Spacing(6).Padding(10).CrossAlign(layout.CrossStretch)).Direction(ui.ScrollVertical).VScrollBarOptions(ui.ScrollBarOptions{Policy: ui.ScrollBarAlways}).ID("tuning-keypad-scroll")).CrossAlign(layout.CrossStretch).Style("window").ID("tuning-keypad").Visible(t.pad >= 0)
}

func (t *inertiaTuner) setSummary(text string) {
	if text != t.summary.Peek() {
		t.summary.Set(text)
	}
}
