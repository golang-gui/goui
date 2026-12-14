package main

import (
	"encoding/json"
	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/gui/diagnostics"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/graphics"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLauncherSettingsRoundTripAndInvalidFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	defaults := launcherSettings{View: "gui"}
	if got, err := loadLauncherSettings(path, defaults); err != nil || got != defaults {
		t.Fatal("首次启动未采用默认设置", got, err)
	}
	want := launcherSettings{View: "ui", Painter: "software", Scale: "1.5", Dark: true}
	if err := saveLauncherSettings(path, want); err != nil {
		t.Fatal(err)
	}
	if got, err := loadLauncherSettings(path, defaults); err != nil || got != want {
		t.Fatal("下次启动未读取保存设置", got, err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []launcherSettings{{View: "invalid"}, {View: "gui", Painter: "invalid"}, {View: "gui", Scale: "0"}, {View: "gui", Scale: "-1"}, {View: "gui", Scale: "NaN"}, {View: "gui", Scale: "+Inf"}} {
		if err := saveLauncherSettings(path, tc); err == nil {
			t.Fatal("非法设置被保存", tc)
		}
		data, err := os.ReadFile(path)
		if err != nil || string(data) != string(before) {
			t.Fatal("校验失败破坏了现有设置", err)
		}
	}
	for _, bad := range []string{`{`, `{"View":"gui","Scale":"NaN"}`} {
		if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if got, err := loadLauncherSettings(path, defaults); err == nil || got != defaults {
			t.Fatal("损坏设置未报告失败并保留默认值", got, err)
		}
		data, _ := os.ReadFile(path)
		if string(data) != bad {
			t.Fatal("读取失败擅自覆盖文件")
		}
	}
}

func TestInertiaTuningSettingsAndDraft(t *testing.T) {
	dir := t.TempDir()
	changes := 0
	tuner := newInertiaTuner(dir, func() { changes++ })
	if tuner.settings != defaultInertiaTuning() {
		t.Fatal("首次启动未建立默认A/B组")
	}
	tuner.selectSlot(1)
	tuner.setValue(false, .2)
	tuner.save()
	saved, err := loadInertiaTuning(filepath.Join(dir, "inertia.json"))
	if err != nil || saved != tuner.settings {
		t.Fatal("A/B配置或当前选择未保存", saved, err)
	}
	tuner.selectSlot(0)
	if tuner.current().VelocityScale != 1 || tuner.current().DecelerationScale != 1 {
		t.Fatal("修改B污染了A")
	}
	before := tuner.settings
	for _, bad := range []string{"", "NaN", "+Inf", "0", "-1", "0.01", "3"} {
		tuner.velocityText.Set(bad)
		tuner.applyText()
		if tuner.settings != before {
			t.Fatal("非法输入改变了已应用参数", bad)
		}
	}
	tuner.velocityText.Set("0.75")
	tuner.decelerationText.Set("0.15")
	tuner.applyText()
	if tuner.current().VelocityScale != .75 || tuner.current().DecelerationScale != .15 {
		t.Fatal("数值输入未应用")
	}
	tuner.reset()
	if tuner.current().VelocityScale != 1 || tuner.current().DecelerationScale != 1 || changes == 0 {
		t.Fatal("恢复默认未生效")
	}
	for _, bad := range []string{`{`, `{"selected":2}`, `{"selected":0,"slots":[{"VelocityScale":1,"DecelerationScale":0}]}`} {
		if err := os.WriteFile(tuner.path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		got, err := loadInertiaTuning(tuner.path)
		if err == nil || got != defaultInertiaTuning() {
			t.Fatal("损坏配置没有报错并回退", got, err)
		}
	}
}

func TestInertiaObservationFrameClock(t *testing.T) {
	tuner := newInertiaTuner(t.TempDir(), func() {})
	start := time.Unix(100, 0)
	tuner.motion = observedInertia{active: true, started: start, previous: start, from: 12, last: 12}
	tuner.frame(20, start.Add(20*time.Millisecond))
	tuner.frame(24, start.Add(40*time.Millisecond))
	tuner.frame(24, start.Add(60*time.Millisecond))
	m := tuner.motion
	if !m.active || m.firstSpeed != 400 || m.duration != 40*time.Millisecond || m.distance != 12 || len(m.points) != 3 || m.points[1].Y != 200 || m.points[2].Y != 0 {
		t.Fatal("逐帧观测没有使用绘制帧时钟", m)
	}
	// 单帧零位移保留观测，后续仍能记录移动；静止足够长才结束。
	tuner.frame(25, start.Add(80*time.Millisecond))
	tuner.settle(start.Add(270 * time.Millisecond))
	if !tuner.motion.active || tuner.motion.distance != 13 {
		t.Fatal("零位移后丢失后续尾段")
	}
	tuner.settle(start.Add(280 * time.Millisecond))
	if tuner.motion.active {
		t.Fatal("持续静止后仍未结束")
	}
	// 时间不前进不能产生无限速度或额外样本；无滑行明确结束观测。
	tuner.motion = observedInertia{active: true, started: start, previous: start, from: 12, last: 12}
	tuner.frame(12, start)
	if !tuner.motion.active || len(tuner.motion.points) != 0 {
		t.Fatal("相同时钟改变了观测")
	}
	tuner.frame(12, start.Add(20*time.Millisecond))
	tuner.settle(start.Add(scrollReportQuietPeriod))
	tuner.updateSummary()
	if tuner.motion.active || !strings.Contains(tuner.summary.Peek(), "未观测到") {
		t.Fatal("无惯性仍显示正在滑行", tuner.motion, tuner.summary.Peek())
	}
}

func TestInertiaTuningNumberPad(t *testing.T) {
	tuner := newInertiaTuner(t.TempDir(), func() {})
	tuner.openPad(true)
	for _, key := range []string{"0", ".", "7", "5"} {
		tuner.pressPad(key)
	}
	tuner.confirmPad()
	if tuner.current().VelocityScale != .75 || tuner.pad != -1 {
		t.Fatal("数字面板没有共用应用路径", tuner.current(), tuner.pad)
	}
	tuner.openPad(false)
	tuner.pressPad("9")
	tuner.confirmPad()
	if tuner.pad < 0 || tuner.current().DecelerationScale != 1 {
		t.Fatal("非法数值应用或关闭了面板")
	}
	tuner.pressPad("clear")
	for _, key := range []string{"0", ".", "2", "0"} {
		tuner.pressPad(key)
	}
	tuner.pressPad("5")
	if tuner.padText.Peek() != "0.20" {
		t.Fatal("允许了超过两位小数")
	}
	tuner.pressPad("backspace")
	if tuner.padText.Peek() != "0.2" {
		t.Fatal("退格没有删除最后一位")
	}
	tuner.cancelPad()
	if tuner.pad != -1 || tuner.current().DecelerationScale != 1 || tuner.decelerationText.Peek() != "1.00" {
		t.Fatal("取消修改了已应用值或保留了非法草稿")
	}
}

func TestScrollTraceDefersIOAndRetainsFrameTime(t *testing.T) {
	dir := t.TempDir()
	start := time.Unix(100, 0)
	trace := &scrollTrace{points: make([]scrollTracePoint, 0, 2), started: start, header: map[string]any{"kind": "start"}}
	a := &scenario{dir: dir, scrollTrace: trace, reportAfter: time.Now().Add(time.Hour)}
	trace.add(scrollTracePoint{Kind: "frame", T: 20_000_000, FrameTime: 16_000_000, Y: 12.5})
	trace.add(scrollTracePoint{Kind: "frame", T: 38_000_000, FrameTime: 32_000_000, Y: 12.75})
	trace.add(scrollTracePoint{Kind: "frame", Y: 100})
	a.flushScrollTrace()
	path := filepath.Join(dir, "scroll-trace.jsonl")
	if _, err := os.Stat(path); !os.IsNotExist(err) || len(trace.points) != 2 {
		t.Fatal("运动期间写文件或轨迹未限制容量", err, len(trace.points))
	}
	a.reportAfter = time.Time{}
	trace.down = true
	a.flushScrollTrace()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("指针未释放就写轨迹", err)
	}
	trace.down = false
	a.flushScrollTrace()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 3 || trace.dirty {
		t.Fatal("静止后没有完整写出轨迹", string(data))
	}
	var point scrollTracePoint
	if err := json.Unmarshal([]byte(lines[1]), &point); err != nil || point.FrameTime != 16_000_000 || point.T != 20_000_000 || point.Y != 12.5 {
		t.Fatal("帧起始与绘制后时间未独立保留", point, err)
	}
	trace.add(scrollTracePoint{Kind: "frame", Y: 200})
	a.closeScrollTrace()
	if a.scrollTrace != nil {
		t.Fatal("离场后仍持有轨迹")
	}
}

func TestScrollDiagnosticTailRingAndZeroDisplacement(t *testing.T) {
	start := time.Unix(200, 0)
	d := &scrollDiagnostics{enabled: true}
	d.begin(start, 100, 2)
	for i := 1; i <= 1200; i++ {
		at := start.Add(time.Duration(i) * 8 * time.Millisecond)
		d.frame(at, at, 100+float32(i)/100, 2)
	}
	if d.count != 1024 || !d.sample(d.count-1).At.Equal(start.Add(9600*time.Millisecond)) || !d.sample(0).At.Equal(start.Add(177*8*time.Millisecond)) {
		t.Fatal("环形记录未保留最新尾段", d.count, d.sample(0))
	}
	at := start.Add(9608 * time.Millisecond)
	d.frame(at, at, d.lastOffset, 2)
	if !d.active || d.sample(d.count-1).DeltaPX != 0 {
		t.Fatal("零位移立即结束或未被记录")
	}
	d.frame(at.Add(8*time.Millisecond), at.Add(8*time.Millisecond), d.lastOffset+.01, 2)
	if !d.active || d.sample(d.count-1).DeltaPX <= 0 {
		t.Fatal("未保留零位移后的运动")
	}
	d.finish("已停止")
	d.prepare()
	before := d.count
	d.frame(at.Add(time.Second), at.Add(time.Second), 500, 2)
	if d.count != before || math.Abs(float64(d.referenceMS-8)) > .001 || d.backwards != 0 {
		t.Fatal("停止后污染记录或周期计算错误", d.referenceMS, d.backwards)
	}
}

func TestScrollDiagnosticSeparatesClockAndDispatch(t *testing.T) {
	start := time.Unix(200, 0)
	d := &scrollDiagnostics{enabled: true}
	d.begin(start, 0, 2.5)
	clock, real := start, start
	for i := 1; i <= 10; i++ {
		clock = clock.Add(16 * time.Millisecond)
		real = real.Add(16 * time.Millisecond)
		if i == 6 {
			real = real.Add(32 * time.Millisecond)
		}
		d.frame(clock, real, float32(i), 2.5)
	}
	// 最后一个零位移后的空闲不应拉低滑行频率，或被计成长间隔。
	d.frame(clock.Add(100*time.Millisecond), real.Add(100*time.Millisecond), d.lastOffset, 2.5)
	d.finish("已停止")
	d.prepare()
	if d.referenceMS != 16 || d.longIntervals != 1 || d.maxDispatch != 48 || d.sample(5).ClockMS != 16 || d.sample(5).DispatchMS != 48 {
		t.Fatal("两种时钟混用或静止被算作长帧", d.referenceMS, d.longIntervals, d.maxDispatch)
	}
	redBars := 0
	d.paths[4].Range(func(op graphics.PathOperation, _ []float32) bool {
		if op == graphics.PathMoveTo {
			redBars++
		}
		return false
	})
	if redBars != 1 {
		t.Fatal("图表把停止后的空闲画成长间隔", redBars)
	}
	if math.Abs(float64(d.rate-9/.176)) > .001 {
		t.Fatal("处理频率混入空闲", d.rate)
	}
	if d.sample(1).DeltaPX != 2.5 || d.sample(1).Speed != 62.5 {
		t.Fatal("像素位移与DIP速度换算错误", d.sample(1))
	}
}

func TestScrollDiagnosticCompletedCPUFramesAndRootIsolation(t *testing.T) {
	start := time.Unix(300, 0)
	d := &scrollDiagnostics{enabled: true}
	d.begin(start, 0, 1)
	snapshot := diagnostics.Snapshot{Roots: []diagnostics.Root{{ID: "other", Ref: 1}, {ID: "main", Ref: 2}}, Frames: []diagnostics.Frame{
		{RootRef: 1, Started: start.Add(time.Millisecond), Completed: true},
		{RootRef: 2, Started: start.Add(2 * time.Millisecond), Completed: false},
		{RootRef: 2, Started: start.Add(3 * time.Millisecond), Total: 40 * time.Millisecond, Layout: 2 * time.Millisecond, Paint: 30 * time.Millisecond, End: 8 * time.Millisecond, Completed: true},
	}}
	d.ingest(snapshot)
	d.ingest(snapshot)
	if d.cpuCount != 1 || d.cpu[0].Total != 40*time.Millisecond {
		t.Fatal("CPU记录重复、混入其他宿主或未完成帧", d.cpuCount)
	}
	d.frame(start.Add(20*time.Millisecond), start.Add(20*time.Millisecond), 1, 1)
	d.finish("已停止")
	d.prepare()
	if d.maxCPU != 40 {
		t.Fatal("CPU长帧未显示", d.maxCPU)
	}
	d.ingest(diagnostics.Snapshot{Roots: []diagnostics.Root{{ID: "main", Ref: 2}}, Frames: []diagnostics.Frame{{RootRef: 2, Started: start.Add(time.Second), Total: 100 * time.Millisecond, Completed: true}}})
	if d.cpuCount != 1 {
		t.Fatal("冻结后混入空闲CPU帧", d.cpuCount)
	}

}

func TestScrollDiagnosticPathsOmitDegenerateBars(t *testing.T) {
	start := time.Unix(300, 0)
	d := &scrollDiagnostics{enabled: true}
	d.begin(start, 0, 1)
	d.frame(start.Add(time.Millisecond), start.Add(time.Millisecond), 0, 1)
	d.frame(start.Add(17*time.Millisecond), start.Add(17*time.Millisecond), 1, 1)
	d.ingest(diagnostics.Snapshot{Roots: []diagnostics.Root{{ID: "main", Ref: 1}}, Frames: []diagnostics.Frame{{RootRef: 1, Started: start.Add(2 * time.Millisecond), Total: 40 * time.Millisecond, Paint: 40 * time.Millisecond, Completed: true}}})
	d.finish("已停止")
	d.prepare()
	for i, path := range d.paths {
		var x, y float32
		path.Range(func(op graphics.PathOperation, args []float32) bool {
			switch op {
			case graphics.PathMoveTo:
				x, y = args[0], args[1]
			case graphics.PathLineTo:
				if math.Abs(float64(args[0]-x))+math.Abs(float64(args[1]-y)) <= .01 {
					t.Fatalf("图%d包含退化描边", i)
				}
			}
			return false
		})
	}
}

func TestScrollDiagnosticAncestorAllocationInvalidatesPosition(t *testing.T) {
	parent := gui.NewLinearBox(layout.DirectionVertical)
	leaf := gui.NewDrawingArea(nil)
	parent.AddChild(leaf)
	parent.Arrange(geometry.Rect(0, 0, 100, 100))
	leaf.Arrange(geometry.Rect(5, 6, 50, 50))
	d := &scrollDiagnostics{}
	if !d.layoutChanged(leaf) || d.layoutChanged(leaf) {
		t.Fatal("初始分配或稳定布局判断错误")
	}
	before := leaf.Rect()
	parent.Arrange(geometry.Rect(20, 0, 100, 100))
	leaf.Arrange(before)
	if !d.layoutChanged(leaf) {
		t.Fatal("仅祖先移动时保留了旧窗口坐标")
	}
	if d.layoutChanged(leaf) {
		t.Fatal("稳定后持续重建坐标")
	}
}
