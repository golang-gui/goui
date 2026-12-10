// 平直边缘与窗口关闭图标的像素对齐回归，不使用 DevServer。
//
// 环境：Windows、Linux X11 或 macOS 桌面；记录 OS/WM、实际后端与缩放。
// 启动：GOUI_PLAT_PAINTER=software GOUI_PLAT_SCALE=1 go run ./tests/window/ui/pixel_snap
// 可选 -height 41 指定初始 HeaderBar 高度，-dark 以暗色启动；-peer 增加焦点对照窗口。
// Windows PowerShell 先设置上述环境变量；另用 opengl/direct2d（仅 Windows）作对照。
// 初始：Modern 亮色 Integrated 窗口，计数 0，HeaderBar 高度 40 DIP；
// 第二排按钮高度为 35.25 DIP。终端输出实际高度请求、后端和 PixelScale。
//
// 操作与逐项预期：
//
//  1. Windows 100% 下观察标题栏最小化横线、最大化方框和平直按钮下边框。
//     1 DIP 直边应集中于一个物理像素，不应变成相邻两行/列的浅色条。
//     关闭符号的斜线及按钮圆角仍应抗锯齿，不能因修复变成锯齿。
//     点击 Height 或按 F7，依次切换 40/41/48/49/40.5 DIP：关闭 X 的大小、
//     粗细和清晰度保持一致，不因奇偶高度变化变成一片灰；图标仍居中，允许
//     最多半个物理像素的视觉定位差。悬停和点击的按钮区域仍跟随 HeaderBar。
//
//  2. 点击 Count 两次：计数变成 2。点击 Theme 切到暗色，再切回亮色；
//     计数保留，普通/Primary 及小数高度按钮的边框均完整，无浅色带或漏背景。
//
//  3. 拖动标题栏、改变窗口大小，再最大化/还原；控件保持可操作，边框不变虚。
//     Windows 还应检查还原状态的重叠方框。macOS 原生红绿灯不属于 Software 绘制。
//
//  4. 用 GOUI_PLAT_SCALE=1.25/1.5/2 重启。Windows 和 Linux 图形均为 1 DIP：非整数物理宽度
//     的内边缘存在部分覆盖是预期；外边界应与背景一致。整数像素宽度不得分摊。
//     环境变量只表示请求，终端输出实际图片后端与 PixelScale。
//
//  5. Linux Integrated 用 -peer 启动，在两个窗口间点击切换焦点。主窗口激活时三个
//     图形清晰、粗细协调，亮色为略带冷色的深色，暗色为白色；失活时只让图形变灰，
//     圆形背景颜色保持不变，重新激活恢复图形原色。悬停和按下使亮色圆形逐渐变深、
//     暗色圆形逐渐变亮；X 交叉处与其他线条同色。最大化切换后的还原图形右上直角完整，关闭有效。
//     FOCUS 日志应对应实际焦点变化；改变高度后图形不膨胀，按钮仍居中。
//     在主窗口激活时拖动标题栏或缩放边框，保持按下并观察：拖动期间三个图形
//     必须保持激活颜色，松开后不闪变；FOCUS 日志不能因原生移动/缩放新增
//     false/true。再点击对照窗口，应正常变灰，点击主窗口恢复。亮暗色各检查一次。
//
//  6. 用 -peer 在对照窗口激活时，把指针从主窗口外快速移入 HeaderBar 左侧标题区域，
//     立即按下左键并移动超过 4 DIP，保持按下后继续移动，再松开；重复至少 12 次。
//     预期首次按压即可移动主窗口，无须先点击激活或等待绘制。与主窗口已激活的快速
//     拖动，以及按下后停 180 ms 再移动作对照，均应移动。标题栏按钮和缩放边缘不作
//     此步落点；XTest 批量输入须使用客户区坐标，保持按下以免只测到松手与 WM 抓取竞态。
//     再双击标题区域，应最大化/还原；拖动右下边缘应缩放，Count 按钮仍只增加计数。
//     真实失焦、窗口尺寸/状态或原生按钮区域变化后，不得沿用失效的拖动候选；
//     普通 RequestLayout 保留已完成的标题栏几何。事件排列与真正的几何失效由
//     GUI 包内断言覆盖，不用本例假造系统聚焦事件。
//
//  7. 检查底部并排的三根品红色横线。第一根默认对齐，第二根保留半像素边缘，
//     第三根恢复默认对齐。第一根和第三根在同一物理像素行全覆盖，第二根
//     在相邻两行各覆盖一半。用实际输出的 scale 换算标记在窗口中的位置。
//
// 本例用于桌面呈现/操作；精确覆盖率、负坐标、Path/变换保真在 Software 包内断言。
// 副作用：仅创建窗口和输出日志，不改系统设置、文件或剪贴板。
// 复位：重启程序。退出：关闭主窗口；启用 -peer 时关闭两个窗口。
package main

import (
	"flag"
	"fmt"
	"image"
	"math"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/theme/modern"
	"github.com/golang-gui/goui/ui"
)

func main() {
	heightFlag := flag.Float64("height", 40, "初始 HeaderBar 高度（DIP，至少 40）")
	darkFlag := flag.Bool("dark", false, "以暗色启动")
	peerFlag := flag.Bool("peer", false, "增加用于切换窗口焦点的对照窗口")
	flag.Parse()
	if math.IsNaN(*heightFlag) || math.IsInf(*heightFlag, 0) || *heightFlag < 40 || *heightFlag > math.MaxFloat32 {
		panic("height must be finite and at least 40 DIP")
	}
	dark, clicks := *darkFlag, 0
	height := float32(*heightFlag)
	heights := []float32{40, 41, 48, 49, 40.5}
	var reportedScale float32
	var focusReported, lastFocus bool
	if err := ui.Run("org.golang-gui.PixelSnap", func(app ui.App) ui.RootView {
		fmt.Printf("STATE dark=%t clicks=%d height=%g\n", dark, clicks, height)
		count := func() { clicks++; app.RequestUpdate() }
		cycleHeight := func() {
			next := heights[0]
			for i, candidate := range heights {
				if candidate == height {
					next = heights[(i+1)%len(heights)]
					break
				}
			}
			height = next
			app.RequestUpdate()
		}
		main := ui.Window("pixel-snap").Title("GOUI pixel alignment").Size(720, 400).
			Shortcuts(ui.Shortcut(ui.KeyF7).OnActivate(cycleHeight)).
			Chrome(ui.WindowChromeIntegrated).Content(ui.VBox(
			ui.HeaderBar(ui.Label(fmt.Sprintf("Pixel alignment | HeaderBar %g DIP", height))).
				Padding(6).MinHeight(height).MaxHeight(height),
			ui.VBox(
				ui.Label("Compare straight bottom borders and caption symbols."),
				ui.HBox(
					ui.Button("Count").MinWidth(160).OnClick(count),
					ui.Button("Primary").MinWidth(160).Style(modern.Primary).OnClick(count),
					ui.Button("Theme").MinWidth(160).OnClick(func() { dark = !dark; app.RequestUpdate() }),
					ui.Button("Height / F7").OnClick(cycleHeight),
				).Spacing(12),
				ui.HBox(
					ui.Button("35.25 DIP").MinWidth(160).MinHeight(35.25).MaxHeight(35.25).OnClick(count),
					ui.Button("35.25 DIP / Primary").MinWidth(210).MinHeight(35.25).MaxHeight(35.25).Style(modern.Primary).OnClick(count),
				).Spacing(12),
				ui.Label(fmt.Sprintf("Clicks: %d | dark: %t", clicks, dark)),
				ui.Label("Corners and diagonal strokes must remain antialiased."),
			).Padding(20).Spacing(13.25),
		)).OnAfterPaint(func(p ui.Painter, bounds geometry.Rectangle) {
			// 固定测试输入以设备像素指定，避免小数 DPI 掩盖开关效果。
			scale := p.PixelScale()
			if scale > 0 {
				row := float32(math.Round(float64(bounds.Height*scale))) - 28
				y := (row + .5) / scale
				p.FillRect(geometry.Rect(35/scale, (row-3)/scale, 150/scale, 8/scale), graphics.RGB(255, 255, 255))
				ink := graphics.RGB(255, 0, 255)
				p.FillRect(geometry.Rect(40/scale, y, 40/scale, 1/scale), ink)
				p.Save()
				p.SetPixelSnap(graphics.PixelSnapNone)
				p.FillRect(geometry.Rect(90/scale, y, 40/scale, 1/scale), ink)
				p.Restore()
				p.FillRect(geometry.Rect(140/scale, y, 40/scale, 1/scale), ink)
			}
			if win := app.FindWindow("pixel-snap"); win != nil {
				focused := win.Focused()
				if !focusReported || lastFocus != focused {
					fmt.Printf("FOCUS main=%t\n", focused)
					focusReported, lastFocus = true, focused
				}
			}
			if reportedScale == p.PixelScale() {
				return
			}
			native, err := p.NewImage(image.NewRGBA(image.Rect(0, 0, 1, 1)))
			if err != nil {
				panic(err)
			}
			fmt.Printf("BACKEND %T scale=%g\n", native, p.PixelScale())
			native.Destroy()
			reportedScale = p.PixelScale()
		})
		windows := []ui.WindowView{main}
		if *peerFlag {
			windows = append(windows, ui.Window("focus-peer").Title("GOUI focus peer").Size(320, 180).
				Content(ui.VBox(ui.Label("Click here to switch focus."),
					ui.Label("Main icons become gray."),
					ui.Label("Click main to restore colors.")).Spacing(12).Padding(16)))
		}
		return ui.Root().StyleSheet(modern.Sheet(modern.Options{Dark: dark})).Windows(windows...)
	}); err != nil {
		panic(err)
	}
}
