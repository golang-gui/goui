package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/gui/diagnostics"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/typography"
)

// 只属于手工touch用例；帧热路径记录值，4 Hz整理显示，停止后保留最后两秒。
// 不请求连续帧，不把回调频率或Painter.End返回当作显示器呈现频率。
const scrollClockLabel = "动画时钟"

const diagnosticWindow = 2 * time.Second

type scrollFrameSample struct {
	At         time.Time `json:"at"`
	ClockMS    float32   `json:"clockMS"`
	DispatchMS float32   `json:"dispatchMS"`
	DeltaPX    float32   `json:"deltaPX"`
	Speed      float32   `json:"speedDIPPerSecond"`
}

type scrollDiagnostics struct {
	exportPending                                               bool
	enabled, active                                             bool
	reason                                                      string
	samples                                                     [1024]scrollFrameSample
	next, count                                                 int
	cpu                                                         [512]diagnostics.Frame
	cpuNext, cpuCount                                           int
	lastCPU                                                     time.Time
	started, changed, previousReal, previousClock, updated, end time.Time
	lastOffset, scale                                           float32
	bounds                                                      geometry.Rectangle
	layoutStamp                                                 widgetLayoutStamp
	labels                                                      [5]typography.TextLayout
	paths                                                       [9]graphics.Path
	referenceMS, rate, maxDispatch, maxCPU                      float32
	longIntervals, backwards                                    int
}

func (d *scrollDiagnostics) release() {
	for i, l := range d.labels {
		if l != nil {
			l.Destroy()
			d.labels[i] = nil
		}
	}
	d.updated = time.Time{}
	d.layoutStamp.depth = 0
}

// 这里只比较分配，不计算坐标；变化时仍由Widget.Snapshot给出窗口坐标。
// 用例的祖先不参与外层滚动；过深时退回Snapshot，避免截断坐标依赖。
type widgetLayoutStamp struct {
	rects [16]geometry.Rectangle
	depth int
}

func (s *widgetLayoutStamp) changed(w gui.Widget) bool {
	depth := 0
	changed := false
	for w != nil {
		r := w.Rect()
		if depth >= len(s.rects) {
			changed = true
		} else {
			if s.rects[depth] != r {
				changed = true
			}
			s.rects[depth] = r
		}
		depth++
		w = w.Parent()
	}
	if depth != s.depth {
		changed = true
	}
	s.depth = depth
	return changed
}
func (d *scrollDiagnostics) layoutChanged(w gui.Widget) bool { return d.layoutStamp.changed(w) }

func (d *scrollDiagnostics) begin(now time.Time, offset, scale float32) {
	if !d.enabled {
		return
	}
	d.active = true
	d.exportPending = true
	d.reason = "滑行中"
	d.next, d.count, d.cpuNext, d.cpuCount = 0, 0, 0, 0
	d.started, d.changed, d.lastCPU = now, now, now
	d.previousReal, d.previousClock, d.updated, d.end = time.Time{}, time.Time{}, time.Time{}, time.Time{}
	d.lastOffset, d.scale = offset, scale
}
func (d *scrollDiagnostics) finish(reason string) {
	if d.active {
		d.active = false
		d.reason = reason
		d.end = d.changed.Add(scrollReportQuietPeriod)
		d.updated = time.Time{}
	}
}
func (d *scrollDiagnostics) frame(clock, real time.Time, offset, scale float32) {
	if !d.enabled || !d.active {
		return
	}
	if d.scale != scale {
		d.finish("缩放改变")
		return
	}
	delta := offset - d.lastOffset
	if delta != 0 {
		d.changed = real
	}
	s := scrollFrameSample{At: real, DeltaPX: delta * scale}
	if !d.previousClock.IsZero() && clock.After(d.previousClock) {
		dt := clock.Sub(d.previousClock)
		s.ClockMS = float32(dt.Seconds() * 1000)
		s.Speed = float32(float64(delta) / dt.Seconds())
	}
	if !d.previousReal.IsZero() && real.After(d.previousReal) {
		s.DispatchMS = float32(real.Sub(d.previousReal).Seconds() * 1000)
	}
	d.samples[d.next] = s
	d.next = (d.next + 1) % len(d.samples)
	d.count = min(d.count+1, len(d.samples))
	d.previousReal, d.previousClock, d.lastOffset = real, clock, offset
}
func (d *scrollDiagnostics) sample(i int) scrollFrameSample {
	return d.samples[(d.next-d.count+i+len(d.samples))%len(d.samples)]
}
func (d *scrollDiagnostics) ingest(snapshot diagnostics.Snapshot) {
	var ref uint64
	for _, r := range snapshot.Roots {
		if r.ID == "main" {
			ref = r.Ref
			break
		}
	}
	for _, f := range snapshot.Frames {
		if ref == 0 || f.RootRef != ref || !f.Completed || !f.Started.After(d.lastCPU) || !d.active && f.Started.After(d.changed) {
			continue
		}
		d.cpu[d.cpuNext] = f
		d.cpuNext = (d.cpuNext + 1) % len(d.cpu)
		d.cpuCount = min(d.cpuCount+1, len(d.cpu))
		d.lastCPU = f.Started
	}
}
func (d *scrollDiagnostics) poll(now time.Time, capture *diagnostics.Capture, host gui.Surface) {
	if !d.enabled {
		return
	}
	stopped := false
	if d.active && (!host.Visible() || d.count > 0 && now.Sub(d.changed) >= scrollReportQuietPeriod) {
		reason := "已停止（冻结）"
		if !host.Visible() {
			reason = "宿主不可见（冻结）"
		}
		d.finish(reason)
		stopped = true
	}
	if !d.updated.IsZero() && now.Sub(d.updated) < 250*time.Millisecond {
		return
	}
	if !d.active && !d.updated.IsZero() {
		return
	}
	if d.count > 0 {
		d.ingest(capture.Snapshot())
	}
	firstDisplay := d.updated.IsZero()
	d.updated = now
	d.prepare()
	d.updateLabels()
	// 只在停止时补绘一次最终图，不把这次整理绘制计入滑行统计。
	if stopped || firstDisplay && !d.active {
		_ = host.RequestPaint()
	}
}
func (d *scrollDiagnostics) plotEnd() time.Time {
	if !d.end.IsZero() {
		return d.end
	}
	if d.count > 0 {
		return d.sample(d.count - 1).At
	}
	return d.started
}
func (d *scrollDiagnostics) prepare() {
	end := d.plotEnd()
	start := end.Add(-diagnosticWindow)
	var periods [1024]float32
	n := 0
	for i := 0; i < d.count; i++ {
		s := d.sample(i)
		if !s.At.Before(start) && !s.At.After(d.changed) && s.ClockMS >= 1 && s.ClockMS < 100 {
			periods[n] = s.ClockMS
			n++
		}
	}
	d.referenceMS = 0
	if n > 0 {
		slices.Sort(periods[:n])
		d.referenceMS = periods[n/2]
	}
	d.rate, d.maxDispatch, d.maxCPU = 0, 0, 0
	d.longIntervals, d.backwards = 0, 0
	var first, last time.Time
	frames := 0
	var direction float32
	for i := 0; i < d.count; i++ {
		s := d.sample(i)
		if s.At.Before(start) || s.At.After(d.changed) {
			continue
		}
		if first.IsZero() {
			first = s.At
		}
		last = s.At
		frames++
		d.maxDispatch = max(d.maxDispatch, s.DispatchMS)
		if d.referenceMS > 0 && s.DispatchMS > 1.5*d.referenceMS {
			d.longIntervals++
		}
		if s.DeltaPX != 0 {
			if direction == 0 {
				direction = s.DeltaPX
			}
			if direction*s.DeltaPX < 0 {
				d.backwards++
			}
		}
	}
	if last.After(first) {
		d.rate = float32(float64(frames-1) / last.Sub(first).Seconds())
	}
	maxDelta, maxSpeed := float32(.1), float32(1)
	for i := 0; i < d.count; i++ {
		s := d.sample(i)
		if !s.At.Before(d.changed.Add(-500*time.Millisecond)) && !s.At.After(d.changed) {
			maxDelta = max(maxDelta, float32(math.Abs(float64(s.DeltaPX))))
			maxSpeed = max(maxSpeed, float32(math.Abs(float64(s.Speed))))
		}
	}
	// 坐标归一化后缓存Path；只有4 Hz整理时分配，不在逐帧绘制时重建。
	for i := range d.paths {
		d.paths[i] = graphics.Path{}.Grow(max(d.count, d.cpuCount) * 6)
	}
	limit := max(float32(34), 2*d.referenceMS)
	minBar := max(float32(.01), float32(.05)/max(float32(.000001), 10*d.scale))
	for i := 0; i < d.count; i++ {
		s := d.sample(i)
		if s.At.Before(start) || s.At.After(end) {
			continue
		}
		x := float32(s.At.Sub(start).Seconds() / diagnosticWindow.Seconds())
		line := func(index int, v, peak float32) {
			y := 1 - min(1, max(0, v/peak))
			// 零值与小于图高1%的柱没有可辨面积，不生成退化描边；原始数据保留。
			if 1-y <= minBar {
				return
			}
			xx := x
			if index == 0 {
				xx -= .001
			}
			if index == 1 || index == 4 {
				xx += .001
			}
			d.paths[index] = d.paths[index].MoveTo(xx, 1).LineTo(xx, y)
		}
		if !s.At.After(d.changed) {
			line(0, s.ClockMS, limit)
			line(1, s.DispatchMS, limit)
		}
		if !s.At.Before(d.changed.Add(-500*time.Millisecond)) && !s.At.After(d.changed) {
			x = float32(s.At.Sub(d.changed.Add(-500*time.Millisecond)).Seconds() / .5)
			line(2, float32(math.Abs(float64(s.DeltaPX))), maxDelta)
			line(3, float32(math.Abs(float64(s.Speed))), maxSpeed)
		}
		if !s.At.After(d.changed) && d.referenceMS > 0 && s.DispatchMS > 1.5*d.referenceMS {
			x = float32(s.At.Sub(start).Seconds() / diagnosticWindow.Seconds())
			line(4, s.DispatchMS, limit)
		}
	}
	for i := 0; i < d.cpuCount; i++ {
		f := d.cpu[(d.cpuNext-d.cpuCount+i+len(d.cpu))%len(d.cpu)]
		if f.Started.Before(start) || f.Started.After(d.changed) {
			continue
		}
		x := float32(f.Started.Sub(start).Seconds() / diagnosticWindow.Seconds())
		y := float32(1)
		for j, v := range []time.Duration{f.Layout, f.Paint, f.End, max(0, f.Total-f.Layout-f.Paint-f.End)} {
			next := y - float32(v.Seconds()*1000)/limit
			if max(0, y)-max(0, next) > minBar {
				d.paths[5+j] = d.paths[5+j].MoveTo(x, max(0, y)).LineTo(x, max(0, next))
			}
			y = next
		}
		if !f.Started.After(d.changed) {
			d.maxCPU = max(d.maxCPU, float32(f.Total.Seconds()*1000))
		}
	}
}
func (d *scrollDiagnostics) updateLabels() {
	status := d.reason
	if status == "" {
		status = "等待甩动"
	}
	var latest scrollFrameSample
	if d.count > 0 {
		for i := d.count - 1; i >= 0; i-- {
			if !d.sample(i).At.After(d.changed) {
				latest = d.sample(i)
				break
			}
		}
	}
	var cpu diagnostics.Frame
	if d.cpuCount > 0 {
		for i := d.cpuCount - 1; i >= 0; i-- {
			f := d.cpu[(d.cpuNext-d.cpuCount+i+len(d.cpu))%len(d.cpu)]
			if !f.Started.After(d.changed) {
				cpu = f
				break
			}
		}
	}
	text := [5]string{
		fmt.Sprintf("%s · %s · %.0f次/s（处理）", status, scrollClockLabel, d.rate),
		fmt.Sprintf("时钟蓝/回调黄 %.1f/%.1fms · 周期≈%.1f", latest.ClockMS, latest.DispatchMS, d.referenceMS),
		fmt.Sprintf("CPU %.1fms 布局蓝/绘图绿/End紫 · 峰值%.1f", float32(cpu.Total.Seconds()*1000), d.maxCPU),
		fmt.Sprintf("位移 %.4fpx/帧 · 末0.5秒 · 长间隔%d", latest.DeltaPX, d.longIntervals),
		fmt.Sprintf("速度 %.2f DIP/s · 末0.5秒 · 非呈现FPS", latest.Speed),
	}
	for i, text := range text {
		if d.labels[i] != nil && d.labels[i].Text() == text {
			continue
		}
		l, err := gui.App.Typography().NewTextLayout(text, typography.TextFormat{Font: typography.FontInfo{Size: 10}, TextColor: graphics.RGB(241, 244, 248), WrapMode: typography.WrapNone}, 380, 20)
		if err != nil {
			continue
		}
		if d.labels[i] != nil {
			d.labels[i].Destroy()
		}
		d.labels[i] = l
	}
}
func (d *scrollDiagnostics) draw(p gui.Painter, offset float32) {
	if !d.enabled || d.bounds.Width < 80 || d.bounds.Height < 140 {
		return
	}
	p.Save()
	defer p.Restore()
	p.SetPixelSnap(gui.PixelSnapNone)
	p.IntersectClipRect(d.bounds)
	b := d.bounds
	// 连续移动的宽色块与固定红线；与文字共用同一个实际ScrollY。
	phase := float32(math.Mod(float64(offset), 32))
	for y := b.Y - phase; y < b.Y+b.Height; y += 32 {
		p.FillRect(geometry.Rect(b.X+5, y, 9, 6), graphics.RGB(80, 205, 220))
	}
	p.DrawLine(geometry.Point{X: b.X + 1, Y: b.Y + b.Height*.55}, geometry.Point{X: b.X + 24, Y: b.Y + b.Height*.55}, 1.5, graphics.RGB(255, 110, 100))
	width, height := min(float32(380), b.Width-32), min(float32(196), b.Height-8)
	box := geometry.Rect(b.X+b.Width-width-4, b.Y+b.Height-height-4, width, height)
	p.FillRoundRect(box, 5, graphics.RGBA(18, 24, 32, 239))
	if d.labels[0] != nil {
		p.DrawTextLayout(box.Pos.Add(geometry.Point{X: 6, Y: 3}), d.labels[0])
	}
	band := (height - 24) / 4
	colors := [9]graphics.Color{graphics.RGB(80, 175, 255), graphics.RGB(245, 195, 70), graphics.RGB(80, 205, 220), graphics.RGB(120, 220, 140), graphics.RGB(255, 95, 90), graphics.RGB(80, 175, 255), graphics.RGB(100, 210, 125), graphics.RGB(195, 135, 245), graphics.RGB(135, 145, 160)}
	for row := 0; row < 4; row++ {
		y := box.Y + 22 + float32(row)*band
		if d.labels[row+1] != nil {
			p.DrawTextLayout(geometry.Point{X: box.X + 6, Y: y}, d.labels[row+1])
		}
		chart := geometry.Rect(box.X+6, y+15, width-12, band-17)
		p.FillRect(chart, graphics.RGB(38, 46, 57))
		limit := max(float32(34), 2*d.referenceMS)
		if row < 2 && d.referenceMS > 0 {
			yy := chart.Y + chart.Height*(1-d.referenceMS/limit)
			p.DrawLine(geometry.Point{X: chart.X, Y: yy}, geometry.Point{X: chart.X + chart.Width, Y: yy}, .5, graphics.RGB(180, 180, 180))
		}
		p.Save()
		p.IntersectClipRect(chart)
		p.SetTransform(geometry.Translate(chart.X, chart.Y).Multiply(geometry.Scale(chart.Width, chart.Height)))
		indices := []int{row + 0}
		switch row {
		case 0:
			indices = []int{0, 1, 4}
		case 1:
			indices = []int{5, 6, 7, 8}
		case 2:
			indices = []int{2}
		case 3:
			indices = []int{3}
		}
		for _, i := range indices {
			p.DrawPath(d.paths[i], 1/chart.Width, colors[i])
		}
		p.Restore()
	}
}
func (d *scrollDiagnostics) report() map[string]any {
	var text [5]string
	for i, l := range d.labels {
		if l != nil {
			text[i] = l.Text()
		}
	}
	return map[string]any{"enabled": d.enabled, "active": d.active, "reason": d.reason, "clock": scrollClockLabel, "referenceMS": d.referenceMS, "lastMovement": d.changed, "scale": d.scale, "processRate": d.rate, "maxDispatchMS": d.maxDispatch, "maxCPUMS": d.maxCPU, "longIntervals": d.longIntervals, "backwards": d.backwards, "bounds": d.bounds, "sampleCount": d.count, "cpuFrameCount": d.cpuCount, "labels": text}
}
func (d *scrollDiagnostics) save(dir string) {
	if d.active || !d.exportPending {
		return
	}
	data := d.report()
	points := make([]scrollFrameSample, d.count)
	for i := range points {
		points[i] = d.sample(i)
	}
	cpu := make([]diagnostics.Frame, d.cpuCount)
	for i := range cpu {
		cpu[i] = d.cpu[(d.cpuNext-d.cpuCount+i+len(d.cpu))%len(d.cpu)]
	}
	data["samples"], data["cpuFrames"] = points, cpu
	encoded, err := json.MarshalIndent(data, "", "  ")
	must(err)
	path := filepath.Join(dir, "scroll-diagnostics.json")
	must(os.WriteFile(path+".tmp", encoded, 0600))
	must(os.Rename(path+".tmp", path))
	d.exportPending = false
}
