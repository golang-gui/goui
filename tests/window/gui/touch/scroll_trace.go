package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/platform/events"
)

// 普通运行不记录轨迹。启用后只在内存收集最近一次触摸，静止或离场后一次落盘。
// 实时报告仅用于对照采集开销；不改变滚动曲线、停止条件和绘图策略。
var scrollTraceDefault, liveScrollReportsDefault string
var scrollTraceEnabled, liveScrollReports bool

const scrollReportQuietPeriod = 200 * time.Millisecond

// 固定容量的值记录，输入/绘制热路径不构建map、编码JSON或写文件。
type scrollTracePoint struct {
	Kind      string  `json:"kind"`
	Event     string  `json:"event,omitempty"`
	T         int64   `json:"t"`
	Native    int64   `json:"native,omitempty"`
	Frame     int     `json:"frame,omitempty"`
	FrameTime int64   `json:"frameTime,omitempty"`
	X         float32 `json:"x"`
	Y         float32 `json:"y"`
	Width     float32 `json:"width,omitempty"`
	Height    float32 `json:"height,omitempty"`
}

type scrollTrace struct {
	points      []scrollTracePoint
	started     time.Time
	pointer     events.PointerID
	header      any
	dirty, down bool
}

func (a *scenario) deferScrollReports(now time.Time) bool {
	return a.tuner != nil && !liveScrollReports && now.Before(a.reportAfter)
}

func (a *scenario) traceInput(e events.PointerEvent) {
	now := time.Now()
	a.reportAfter = now.Add(scrollReportQuietPeriod)
	trace := a.scrollTrace
	if trace == nil {
		return
	}
	if e.EventType == events.PointerDown {
		trace.points = trace.points[:0]
		trace.started, trace.pointer, trace.down = now, e.ID, true
		if scroll, ok := gui.FindWidget(a.host, "scroll").(*gui.ScrollView); ok {
			trace.header = map[string]any{"kind": "start", "backend": a.backend, "view": viewMode, "scale": a.fractionalScale, "pixelSnap": pixelSnapPolicy(), "liveReports": liveScrollReports, "inertiaParams": scroll.InertiaParams()}
		}
	}
	if trace.started.IsZero() || trace.pointer != e.ID {
		return
	}
	name := "move"
	switch e.EventType {
	case events.PointerDown:
		name = "down"
	case events.PointerUp:
		name, trace.down = "up", false
	case events.PointerCancel:
		name, trace.down = "cancel", false
	}
	trace.add(scrollTracePoint{Kind: "input", Event: name, T: now.Sub(trace.started).Nanoseconds(), Native: int64(e.Timestamp), X: e.Position.X, Y: e.Position.Y})
}

func (a *scenario) traceScrollFrame() {
	if a.tuner == nil && a.scrollTrace == nil {
		return
	}
	scroll, ok := gui.FindWidget(a.host, "scroll").(*gui.ScrollView)
	if !ok {
		return
	}
	now := time.Now()
	offset := geometry.Point{X: scroll.ScrollX(), Y: scroll.ScrollY()}
	if offset != a.reportOffset {
		a.reportAfter, a.reportOffset = now.Add(scrollReportQuietPeriod), offset
	}
	if trace := a.scrollTrace; trace != nil && !trace.started.IsZero() {
		viewport := scroll.ScrollGeometry().Viewport
		trace.add(scrollTracePoint{Kind: "frame", T: now.Sub(trace.started).Nanoseconds(), Frame: a.frames, FrameTime: a.observationFrame.Sub(trace.started).Nanoseconds(), X: offset.X, Y: offset.Y, Width: viewport.Width, Height: viewport.Height})
	}
}

func (t *scrollTrace) add(point scrollTracePoint) {
	if len(t.points) < cap(t.points) {
		t.points = append(t.points, point)
		t.dirty = true
	}
}

func (a *scenario) flushScrollTrace() {
	if trace := a.scrollTrace; trace != nil && !trace.down && !time.Now().Before(a.reportAfter) {
		a.writeScrollTrace()
	}
}

func (a *scenario) writeScrollTrace() {
	trace := a.scrollTrace
	if trace == nil || !trace.dirty {
		return
	}
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	must(encoder.Encode(trace.header))
	for _, point := range trace.points {
		must(encoder.Encode(point))
	}
	path := filepath.Join(a.dir, "scroll-trace.jsonl")
	must(os.WriteFile(path+".tmp", buffer.Bytes(), 0600))
	must(os.Rename(path+".tmp", path))
	trace.dirty = false
}

func (a *scenario) closeScrollTrace() {
	a.writeScrollTrace()
	a.scrollTrace = nil
}
