package main

import (
	"fmt"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/gui/diagnostics"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/theme/modern"
	"github.com/golang-gui/goui/ui"
	wui "github.com/golang-gui/goui/widgets/ui"
)

// 环境：独立桌面，Software／OpenGL，Windows另可Direct2D；1x／2x。
// 启动：go run ./tests/window/widgets/split_view -virtual-list。
// 初始：上方左右固定内容，下方1000行按钮列表，均位于嵌套分栏中。
// 自动操作及预期：
//  1. 等待已完成帧、非空可见行和稳定的帧／布局请求计数，最多15秒。
//  2. 通过Window.DispatchEvent发送小数DIP滚轮，滚下再返回顶部；列表移动，
//     可见行数量受视口约束，Snapshot范围与位置更新，固定文本的实际Measure不增加，
//     根布局请求不增加。输入轮询间隔仅控制输入频率，不视为完成绘制的保证。
//  3. 等待最后一次输入后的完成帧，再修改首行最小高度；普通属性修改应请求根布局，
//     并在完成帧中使行高至少96 DIP，验证内部优化未屏蔽外部布局失效。
//  4. 输出VIRTUAL LIST PASS并退出；任何断言失败则panic。
//
// 平台差异：字体影响行高和可见行数，不使用跨平台字体金图或帧率阈值。
// 副作用：仅本例窗口及日志，不写文件、不改系统设置，不启动DevServer。
// 复位／退出：重启复位；自动退出，亦可关闭窗口中止。
func runVirtualListCheck() error {
	model := gui.NewSliceListModel(make([]int, 1000))
	started := false
	return ui.Run("org.golang-gui.SplitVirtualList", func(app ui.App) ui.RootView {
		if !started {
			started = true
			app.Post(func() { checkVirtualListScroll(app) })
		}
		fixed := wui.HSplit(
			ui.VBox(ui.Label("Fixed left pane").ID("fixed-left"), ui.TextInput().Text("Retained editor")),
			ui.VBox(ui.Label("Fixed right pane").ID("fixed-right"), ui.Label("Only the list below scrolls.")),
		).Ratio(.4)
		rows := ui.ListView(model, func(index, _ int) ui.View {
			return ui.Button(fmt.Sprintf("Virtual row %04d", index)).OnClick(func() {})
		})
		content := wui.VSplit(fixed, ui.ScrollView(rows).ID("virtual-scroll")).Ratio(.5)
		return ui.Root().StyleSheet(modern.Sheet(modern.Options{})).Windows(
			ui.Window("main").Title("GOUI split virtual list").Size(900, 600).Content(content),
		)
	})
}

func listCheck(ok bool, format string, args ...any) {
	if !ok {
		panic(fmt.Sprintf(format, args...))
	}
}

func checkVirtualListScroll(app ui.App) {
	win := app.FindWindow("main")
	listCheck(win != nil, "main window missing")
	scroll, ok := app.FindWidget("main", "virtual-scroll").(*gui.ScrollView)
	listCheck(ok, "virtual scroll missing")
	lv, ok := scroll.Child().(*gui.ListView)
	listCheck(ok, "virtual list missing")
	capture, err := diagnostics.Start(gui.App, diagnostics.Options{Widgets: true})
	if err != nil {
		panic(err)
	}
	if err := win.RequestPaint(); err != nil {
		panic(err)
	}
	deadline := time.Now().Add(15 * time.Second)
	timer := gui.App.NewTimer()
	phase, step, stable := 0, 0, 0
	var previous, baseline diagnostics.Root
	var fixed map[string]uint64
	var completed uint64
	timer.ConnectTimeout(func() {
		listCheck(time.Now().Before(deadline), "virtual list readiness/layout timeout: phase=%d step=%d", phase, step)
		snapshot := capture.Snapshot()
		if len(snapshot.Roots) == 0 || snapshot.Roots[0].Completed == 0 {
			return
		}
		root := snapshot.Roots[0]
		readFixed := func() map[string]uint64 {
			counts := make(map[string]uint64)
			for _, widget := range snapshot.Widgets {
				if widget.ID == "fixed-left" || widget.ID == "fixed-right" {
					counts[widget.ID] = widget.MeasureCalls
				}
			}
			return counts
		}
		switch phase {
		case 0:
			if len(lv.VisibleIndexes()) == 0 || scroll.ScrollGeometry().Viewport.Height <= 0 {
				return
			}
			if previous.Completed != root.Completed || previous.LayoutRequests != root.LayoutRequests {
				previous, stable = root, 0
				return
			}
			stable++
			if stable < 2 {
				return
			}
			fixed = readFixed()
			listCheck(len(fixed) == 2, "fixed widget counters missing")
			baseline, phase = root, 1
		case 1:
			listCheck(root.LayoutRequests == baseline.LayoutRequests, "scrolling invalidated root layout: %d -> %d", baseline.LayoutRequests, root.LayoutRequests)
			for id, calls := range readFixed() {
				listCheck(calls == fixed[id], "scrolling remeasured %s: %d -> %d", id, fixed[id], calls)
			}
			if step == 80 {
				if root.Completed <= completed {
					return
				}
				listCheck(scroll.ScrollY() == 0, "scroll-back did not reach origin")
				row := lv.Children()[0]
				row.SetMinSize(geometry.Size{Height: 96})
				completed, phase = root.Completed, 2
				return
			}
			step++
			distance := min(step, 80-step)
			target := float32(distance) * 12.5
			bounds := scroll.Snapshot().Bounds
			page := scroll.ScrollGeometry().Viewport
			position := bounds.Pos.Add(page.Pos).Add(geometry.Point{X: 24, Y: page.Height / 2})
			err := win.DispatchEvent(events.WheelEvent{Position: position, DeltaY: target - scroll.ScrollY(), Mode: events.WheelDeltaPixel, Continuity: events.WheelContinuityContinuous})
			if err != nil {
				panic(err)
			}
			listCheck(scroll.ScrollY() == target, "wheel offset=%g, want %g", scroll.ScrollY(), target)
			info := lv.Snapshot()
			listCheck(info.ItemCount == 1000 && len(info.Children) > 0 && len(info.Children) < 64 && info.VisibleEnd >= info.VisibleStart, "invalid virtual semantic range")
			completed = root.Completed
		case 2:
			if root.Completed <= completed || lv.Children()[0].Rect().Height < 96 {
				return
			}
			listCheck(root.LayoutRequests > baseline.LayoutRequests, "external row size change did not invalidate layout")
			timer.Stop()
			capture.Stop()
			fmt.Printf("VIRTUAL LIST PASS backend=%s steps=%d fixed-measures=%v\n", root.Backend, step, fixed)
			app.Quit()
		}
	})
	if err := timer.Start(20 * time.Millisecond); err != nil {
		panic(err)
	}
}
