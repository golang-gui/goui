package diagnostics

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/internal/diagnostic"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/typography"
)

// 只替换 HUD 真正使用的能力，不创建原生窗口或字体资源。
type hudApplication struct {
	gui.Application
	windows []gui.Window
	typo    hudTypography
}

func (a *hudApplication) Windows() []gui.Window          { return a.windows }
func (a *hudApplication) Typography() typography.Context { return &a.typo }

// 无 Application 的 Timer 仅用于连接与停止；真实期限投递在独立窗口程序验证。
func (a *hudApplication) NewTimer() *gui.Timer { return new(gui.Timer) }

type hudTypography struct {
	typography.Context
	created, destroyed, resizes int
	fail                        bool
	failAt                      int
}

func (c *hudTypography) NewTextLayout(text string, format typography.TextFormat, width, height float32) (typography.TextLayout, error) {
	if c.fail || c.failAt == c.created+1 {
		return nil, errors.New("font unavailable")
	}
	c.created++
	return &hudLayout{owner: c, text: text, format: format, width: width, height: height}, nil
}

type hudLayout struct {
	typography.TextLayout
	owner         *hudTypography
	text          string
	format        typography.TextFormat
	width, height float32
}

func (l *hudLayout) Text() string                  { return l.text }
func (l *hudLayout) Format() typography.TextFormat { return l.format }
func (l *hudLayout) Size() (float32, float32)      { return l.width, l.height }
func (l *hudLayout) SetSize(width, height float32) {
	if l.width != width || l.height != height {
		l.owner.resizes++
	}
	l.width, l.height = width, height
}
func (l *hudLayout) Destroy() { l.owner.destroyed++ }

func (l *hudLayout) MeasureSize() (width, height float32) {
	lines := strings.Split(l.text, "\n")
	rows := len(lines)
	for _, line := range lines {
		var w float32
		for _, r := range line {
			// 使用不等宽字符，避免用空格补齐的实现误通过。
			switch r {
			case 'i', 'l', '1':
				w += 3
			case 'M', 'W':
				w += 9
			default:
				w += 6
			}
		}
		// 模拟受限宽度下的自动换行，不能通过直接读取折行后的宽度扩列。
		if w > l.width && l.format.WrapMode == typography.WrapWordChar {
			rows++
			w = l.width
		}
		width = max(width, w)
	}
	return width, float32(rows) * 15
}

type hudWindow struct {
	gui.Window
	paints     int
	requestErr error
	after      signal.Signal2[gui.Painter, geometry.Rectangle]
	destroy    signal.Signal0
}

func (w *hudWindow) RequestPaint() error {
	w.paints++
	return w.requestErr
}
func (w *hudWindow) ConnectAfterPaint(fn func(gui.Painter, geometry.Rectangle)) signal.Handle {
	return w.after.Connect(fn)
}
func (w *hudWindow) ConnectDestroy(fn func()) signal.Handle { return w.destroy.Connect(fn) }

type hudSource struct {
	diagnostic.Source
	queries int
	sample  diagnostic.RootSample
}

func (s *hudSource) Snapshot(time.Time) diagnostic.GUIData { return diagnostic.GUIData{} }
func (s *hudSource) ReadRoot(any, time.Time) (diagnostic.RootSample, bool) {
	s.queries++
	return s.sample, true
}

type hudPainter struct {
	gui.Painter
	draws, saves int
	background   geometry.Rectangle
	text         []hudTextDraw
}

type hudTextDraw struct {
	origin geometry.Point
	layout typography.TextLayout
}

func (p *hudPainter) Save()    { p.saves++ }
func (p *hudPainter) Restore() { p.saves-- }
func (p *hudPainter) FillRoundRect(rect geometry.Rectangle, _ float32, _ graphics.Brush) {
	p.background = rect
}
func (p *hudPainter) DrawTextLayout(origin geometry.Point, layout typography.TextLayout) {
	p.draws++
	p.text = append(p.text, hudTextDraw{origin, layout})
}

func TestHUDColumnsAlignAndKeepWidth(t *testing.T) {
	c, a, w := startHUDTest(t)
	source := &hudSource{sample: diagnostic.RootSample{
		Root:  diagnostic.Root{FPS: 9.9, Backend: "OpenGL"},
		Frame: diagnostic.Frame{Completed: true, Total: 3 * time.Millisecond},
	}}
	c.session.SetSource(source)
	h, err := c.ShowHUD(w)
	if err != nil {
		t.Fatal(err)
	}
	p := &hudPainter{}
	h.draw(p, geometry.Rect(0, 0, 400, 300))
	if len(p.text) != 2 {
		t.Fatal("HUD 应分别绘制标签列与数值列", len(p.text))
	}
	labels, values := p.text[0], p.text[1]
	if labels.layout.Text() != "FPS\nFrame\nLayout\nPaint\nEnd\nBackend" ||
		values.layout.Text() != "9.9\n3.00 ms\n0.00 ms\n0.00 ms\n0.00 ms\nOpenGL" {
		t.Fatal("HUD 标签或数值错误", labels.layout.Text(), values.layout.Text())
	}
	if labels.layout.Format().TextAlign != typography.TextAlignBegin || values.layout.Format().TextAlign != typography.TextAlignEnd ||
		labels.layout.Format().Font != values.layout.Format().Font {
		t.Fatal("两列未使用相同字体和相反的段落对齐")
	}
	width, _ := values.layout.Size()
	labelWidth, _ := labels.layout.MeasureSize()
	if labels.origin != p.background.Pos.Add(geometry.Point{X: 10, Y: 8}) || values.origin.Y != labels.origin.Y ||
		values.origin.X-labels.origin.X-labelWidth < 16 || values.origin.X+width != p.background.Pos.X+p.background.Width-10 {
		t.Fatal("列间距、上下位置或右侧内边距错误", labels.origin, values.origin, p.background)
	}
	initial := h.size
	initialResizes := a.typo.resizes
	source.sample.Root.FPS = 120.0
	source.sample.Frame.Total = 123450 * time.Microsecond
	h.updated = time.Time{}
	h.draw(p, geometry.Rectangle{})
	if a.typo.resizes != initialResizes {
		t.Fatal("普通数值更新重复调整排版宽度", a.typo.resizes-initialResizes)
	}
	if h.size != initial || a.typo.created-a.typo.destroyed != 2 {
		t.Fatal("普通数值变化使浮窗变宽或重复保留文字资源", initial, h.size)
	}
	// 特别长的耗时允许扩展，随后缩短不能使右边界来回移动。
	source.sample.Frame.Total = 100000000 * time.Millisecond
	h.updated = time.Time{}
	h.draw(p, geometry.Rectangle{})
	expanded := h.size
	if expanded.Width <= initial.Width {
		t.Fatal("长数值没有扩展列宽", initial, expanded)
	}
	source.sample.Frame.Total = time.Millisecond
	h.updated = time.Time{}
	h.draw(p, geometry.Rectangle{})
	if h.size != expanded || p.text[len(p.text)-2].layout != labels.layout || w.paints != 1 {
		t.Fatal("数值缩短改变宽度、重建标签或触发额外绘制")
	}
}

func startHUDTest(t *testing.T) (*Capture, *hudApplication, *hudWindow) {
	t.Helper()
	w := &hudWindow{}
	a := &hudApplication{windows: []gui.Window{w}}
	previous := gui.App
	gui.App = a
	t.Cleanup(func() { gui.App = previous })
	c, err := Start(a, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Stop)
	return c, a, w
}

func TestHUDOwnershipAndCleanup(t *testing.T) {
	c, a, w := startHUDTest(t)
	h, err := c.ShowHUD(w)
	if err != nil {
		t.Fatal(err)
	}
	again, err := c.ShowHUD(w)
	if err != nil || again != h || w.paints != 1 || a.typo.created != 2 {
		t.Fatal("重复 ShowHUD 创建了资源或重绘", err)
	}
	h.SetPosition(geometry.Point{X: 30, Y: 50})
	h.SetPosition(geometry.Point{X: 30, Y: 50})
	if w.paints != 2 {
		t.Fatal("相同位置产生了多余重绘")
	}
	p := &hudPainter{}
	w.after.Emit(p, geometry.Rect(0, 0, 400, 300))
	if p.draws != 2 || p.saves != 0 || w.paints != 2 {
		t.Fatal("HUD 绘制自行请求帧或未恢复状态")
	}
	h.Destroy()
	h.Destroy()
	h.SetPosition(geometry.Point{})
	w.after.Emit(p, geometry.Rect(0, 0, 400, 300))
	if w.paints != 3 || p.draws != 2 || a.typo.destroyed != 2 || len(c.huds) != 0 || c.stopped != nil {
		t.Fatal("销毁未幂等释放资源和连接")
	}
	// 重新显示后，由应用归属退出清理；旧句柄不得影响新采集。
	if _, err := c.ShowHUD(w); err != nil {
		t.Fatal(err)
	}
	diagnostic.StopOwner(a)
	if len(c.huds) != 0 || a.typo.created != a.typo.destroyed {
		t.Fatal("应用退出没有释放 HUD")
	}
}

func TestHUDWindowDestructionAndShowFailure(t *testing.T) {
	c, a, w := startHUDTest(t)
	if _, err := c.ShowHUD(nil); err == nil {
		t.Fatal("接受了空窗口")
	}
	if _, err := c.ShowHUD(&hudWindow{}); err == nil {
		t.Fatal("接受了其它应用的窗口")
	}
	a.typo.fail = true
	if _, err := c.ShowHUD(w); err == nil || w.paints != 0 || len(c.huds) != 0 {
		t.Fatal("字体失败时没有报告错误或留下连接")
	}
	a.typo.fail = false
	a.typo.failAt = a.typo.created + 2
	if _, err := c.ShowHUD(w); err == nil || w.paints != 0 || len(c.huds) != 0 || a.typo.created != a.typo.destroyed {
		t.Fatal("第二列创建失败后保留了部分资源或连接", err)
	}
	a.typo.failAt = 0
	w.requestErr = errors.New("surface unavailable")
	if _, err := c.ShowHUD(w); !errors.Is(err, w.requestErr) || len(c.huds) != 0 || a.typo.created != a.typo.destroyed {
		t.Fatal("初次重绘失败未释放 HUD", err)
	}
	w.requestErr = nil
	h, err := c.ShowHUD(w)
	if err != nil {
		t.Fatal(err)
	}
	prior := w.paints
	w.destroy.Emit()
	h.Destroy()
	if h.window != nil || w.paints != prior || a.typo.created != a.typo.destroyed {
		t.Fatal("窗口销毁时仍请求绘制或保留文字资源")
	}
	c.Stop()
	if _, err := c.ShowHUD(w); err == nil {
		t.Fatal("已停止采集仍可显示 HUD")
	}
	var empty *Capture
	if _, err := empty.ShowHUD(w); err == nil {
		t.Fatal("空采集仍可显示 HUD")
	}
}

func TestHUDReusesTextAndThrottlesQueries(t *testing.T) {
	c, a, w := startHUDTest(t)
	source := &hudSource{sample: diagnostic.RootSample{
		Root:  diagnostic.Root{FPS: 60, Backend: "Software"},
		Frame: diagnostic.Frame{Completed: true, Total: 2 * time.Millisecond, Paint: time.Millisecond},
	}}
	c.session.SetSource(source)
	h, err := c.ShowHUD(w)
	if err != nil {
		t.Fatal(err)
	}
	p := &hudPainter{}
	h.draw(p, geometry.Rect(0, 0, 400, 300))
	if source.queries != 1 || a.typo.created != 3 || a.typo.destroyed != 1 {
		t.Fatal("未读取完成帧或更换文字资源")
	}
	// 将下一次更新放到未来，保证该断言不依赖测试机器的速度。
	h.updated = time.Now().Add(time.Hour)
	for range 100 {
		h.draw(p, geometry.Rect(0, 0, 400, 300))
	}
	if source.queries != 1 || a.typo.created != 3 || w.paints != 1 {
		t.Fatal("普通帧重复查询、重建文字或请求重绘")
	}
	h.updated = time.Time{}
	h.draw(p, geometry.Rect(0, 0, 400, 300))
	if source.queries != 2 || a.typo.created != 3 {
		t.Fatal("相同文本未复用排版")
	}
	a.typo.fail = true
	previous, size := h.layout, h.size
	source.sample.Root.FPS = 30
	h.updated = time.Time{}
	h.draw(p, geometry.Rect(0, 0, 400, 300))
	if h.layout != previous || h.size != size || !strings.Contains(h.layout.Text(), "60.0") || a.typo.destroyed != 1 {
		t.Fatal("暂时字体失败未保留上一份资源")
	}
}

func TestHUDTextReportsCompletedCPUFrames(t *testing.T) {
	text := hudValues(diagnostic.RootSample{}, false)
	if text != "--\n--\n--\n--\n--\n--" {
		t.Fatal("缺少样本时虚构帧率或耗时", text)
	}
	sample := diagnostic.RootSample{
		Root:  diagnostic.Root{FPS: 120, Backend: "OpenGL"},
		Frame: diagnostic.Frame{Completed: true, Total: 3 * time.Millisecond, End: time.Millisecond},
	}
	text = hudValues(sample, true)
	for _, part := range []string{"120.0", "3.00 ms", "1.00 ms", "OpenGL"} {
		if !strings.Contains(text, part) {
			t.Fatal("HUD 统计口径或单位错误", text)
		}
	}
	if last := text[strings.LastIndex(text, "\n")+1:]; last != "OpenGL" {
		t.Fatal("HUD 末行应只显示绘制后端", text)
	}
	sample.Root.Idle = true
	if text := hudValues(sample, true); !strings.HasPrefix(text, "0\n") || !strings.Contains(text, "3.00 ms") {
		t.Fatal("闲置未清零 FPS 或丢失最近耗时", text)
	}
}

func TestHUDIdleRepaintsOnceAndResumes(t *testing.T) {
	c, _, w := startHUDTest(t)
	source := &hudSource{sample: diagnostic.RootSample{
		Root:  diagnostic.Root{FPS: 60, Backend: "Software"},
		Frame: diagnostic.Frame{Completed: true, Total: 2 * time.Millisecond},
	}}
	c.session.SetSource(source)
	h, err := c.ShowHUD(w)
	if err != nil {
		t.Fatal(err)
	}
	p := &hudPainter{}
	bounds := geometry.Rect(0, 0, 400, 300)
	h.draw(p, bounds)
	// 明确处于静止阈值之后，不以 sleep 或几毫秒误差作为预期。
	h.lastPaint = time.Now().Add(-2 * hudIdleInterval)
	h.onIdle()
	if !h.idle || !h.idlePaint || w.paints != 2 {
		t.Fatal("静止未安排一次清零重绘")
	}
	h.draw(p, bounds)
	if !h.idle || h.idlePaint || !strings.HasPrefix(h.layout.Text(), "0\n") || !strings.Contains(h.layout.Text(), "2.00 ms") {
		t.Fatal("清零重绘恢复了活动状态或丢失耗时", h.layout.Text())
	}
	for range 10 {
		h.onIdle()
	}
	if w.paints != 2 || h.timer.Active() {
		t.Fatal("清零形成了持续刷新循环")
	}
	// 恢复时最近完成的帧是清零帧；必须等普通帧完成后再显示其读数。
	prior, queries := h.layout, source.queries
	source.sample.Frame.Total = 39 * time.Millisecond
	h.draw(p, bounds)
	if h.idle || h.layout != prior || source.queries != queries || w.paints != 2 {
		t.Fatal("恢复首帧读取或显示了清零帧，或自行请求了绘制")
	}
	source.sample.Root.FPS = 30
	source.sample.Frame.Total = 4 * time.Millisecond
	h.draw(p, bounds)
	if h.idle || !strings.HasPrefix(h.layout.Text(), "30.0\n4.00 ms\n") {
		t.Fatal("普通绘制后未恢复统计", h.layout.Text())
	}
	h.lastPaint = time.Now().Add(-2 * hudIdleInterval)
	h.onIdle()
	if w.paints != 3 {
		t.Fatal("恢复后无法再次进入静止")
	}
	h.Destroy()
	h.onIdle()
	if h.timer != nil || h.timeout != nil || w.paints != 4 {
		t.Fatal("销毁后仍持有定时器或响应超时")
	}
}

func TestHUDIdleWaitsForRecentPaintAndCompletion(t *testing.T) {
	c, _, w := startHUDTest(t)
	source := &hudSource{}
	c.session.SetSource(source)
	h, err := c.ShowHUD(w)
	if err != nil {
		t.Fatal(err)
	}
	h.lastPaint = time.Now().Add(time.Hour)
	h.onIdle()
	if h.idle || w.paints != 1 {
		t.Fatal("普通绘制后旧的超时过早清零")
	}
	h.lastPaint = time.Now().Add(-2 * hudIdleInterval)
	source.sample.Frame = diagnostic.Frame{Started: time.Now().Add(time.Hour), Completed: true}
	h.onIdle()
	if h.idle || w.paints != 1 {
		t.Fatal("忽略了 AfterPaint 之后的帧完成时刻")
	}
}

func (a *hudApplication) Surfaces() []gui.Surface {
	var hosts []gui.Surface
	for _, w := range a.windows {
		hosts = append(hosts, w)
	}
	return hosts
}
