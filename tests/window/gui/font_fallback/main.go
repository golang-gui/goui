// 字体回退验收。桌面在 X11、Windows 或 macOS 上从仓库根目录执行
// go run ./tests/window/gui/font_fallback，移动端用 goui build 指向本包，
// 应用 ID 为 org.golanggui.FontFallback。启动后保持一个窗口，使用临时私有 Go 字体。
// 首两行分别为旧、新 Context 配置，第三行用局部列表恢复第一行的字体。
// 第四行仅中间一组使用另一字体。按按钮交换中间组与外侧的局部回退，再按复位。
// 最后一行比较私有比例与等宽字体。各系统的 CJK 字体与 Emoji 由设备提供。
// 缩放或调整窗口后应保留顺序。关闭窗口或终止移动应用退出，重启复位。
// 无系统字体注册。桌面正常退出时删除临时字体，移动端由应用缓存目录持有。
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/typography"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	app, err := gui.NewApplication("org.golanggui.FontFallback")
	must(err)
	dir, err := os.MkdirTemp("", "goui-fonts-")
	must(err)
	defer os.RemoveAll(dir)
	app.ConnectActivate(func() {
		var host gui.Surface
		mobile := runtime.GOOS == "android" || runtime.GOOS == "ios"
		if mobile {
			host, err = app.NewSurface(nil)
		} else {
			var win gui.Window
			win, err = app.NewWindow(&gui.WindowOptions{Size: geometry.Size{Width: 408, Height: 522}})
			must(err)
			must(win.SetTitle("GOUI · 字体回退"))
			host = win
		}
		must(err)
		ctx := app.Typography()
		addFont := func(name string, data []byte) {
			path := filepath.Join(dir, name)
			must(os.WriteFile(path, data, 0600))
			must(ctx.AddFont(path))
		}
		addFont("regular.ttf", goregular.TTF)
		var layouts []typography.TextLayout
		host.ConnectDestroy(func() {
			for _, l := range layouts {
				l.Destroy()
			}
		})
		makeText := func(s string, font typography.FontInfo) typography.TextLayout {
			l, err := ctx.NewTextLayout(s, typography.TextFormat{Font: font, TextColor: graphics.RGB(28, 44, 67)}, 640, 80)
			must(err)
			layouts = append(layouts, l)
			return l
		}
		// 旧布局的范围重排必须沿用注册前的字体集合。
		const latin = "iiii WWWW"
		requested := typography.FontInfo{Family: "Go Mono", Fallback: "Go", Size: 16}
		before := makeText(latin, requested)
		previous, _ := before.MeasureSize()
		addFont("mono.ttf", gomono.TTF)
		before.SetTextFont(0, len(latin), requested)
		if got, _ := before.MeasureSize(); got != previous {
			panic("新字体注册改变了旧布局")
		}
		a, b := "Noto Sans CJK SC", "Noto Serif CJK SC"
		switch runtime.GOOS {
		case "windows":
			a, b = "Microsoft YaHei", "SimSun"
		case "darwin":
			a, b = "Hiragino Sans GB", "Heiti SC"
		case "ios":
			a, b = "PingFang SC", "Hiragino Mincho ProN"
		}
		const group = "春晓"
		sample := "Go  " + group + "  " + group + "  " + group + "  😀"
		font := typography.FontInfo{Family: "Go", Size: 20}
		local, reverse := font, font
		local.Fallback = typography.FontFallbacks(a, b)
		reverse.Fallback = typography.FontFallbacks(b, a)
		defaultFont := typography.FontInfo{Size: 16}
		base, _ := makeText(latin, defaultFont).MeasureSize()
		must(ctx.SetFontFallback(a, b))
		if got, _ := makeText(latin, defaultFont).MeasureSize(); got != base {
			panic(fmt.Sprintf("回退改变默认主字体宽度 %g -> %g", base, got))
		}
		old := makeText(sample, font)
		must(ctx.SetFontFallback(b, a))
		fresh := makeText(sample, font)
		special := makeText(sample, local)
		mixed := makeText(sample, local)
		toggle := func(swap bool) {
			outside, inside := local, reverse
			if swap {
				outside, inside = reverse, local
			}
			mixed.SetTextFont(0, len(sample), outside)
			mixed.SetTextFont(len("Go  "+group+"  "), len(group), inside)
		}
		toggle(false)
		must(ctx.SetFontFallback())
		// 缺失主族必须跳过，局部列表中的私有字体应按顺序命中。

		first := makeText(latin, typography.FontInfo{Family: "GOUI absent", Fallback: typography.FontFallbacks("Go", "Go Mono"), Size: 16})
		second := makeText(latin, typography.FontInfo{Family: "GOUI absent", Fallback: typography.FontFallbacks("Go Mono", "Go"), Size: 16})
		for i, family := range []string{"Go", "Go Mono"} {
			ref := makeText(latin, typography.FontInfo{Family: family, Size: 16})
			want, _ := ref.MeasureSize()
			got, _ := []typography.TextLayout{first, second}[i].MeasureSize()
			if want != got {
				panic(fmt.Sprintf("私有字体 %s 宽度 %g，预期 %g", family, got, want))
			}
		}
		w1, _ := first.MeasureSize()
		w2, _ := second.MeasureSize()
		if w1 == w2 {
			panic("比例字体与等宽字体无法区分")
		}
		root := gui.NewLinearBox(layout.DirectionVertical)
		padding := geometry.UniformInsets(18)
		if mobile {
			padding.Top = 64
		}
		root.SetPadding(padding)
		root.SetSpacing(12)
		root.SetCrossAlign(layout.CrossStretch)
		var captions []typography.TextLayout
		for _, s := range []string{
			"01   全局 · " + a,
			"02   更新全局 · " + b,
			"03   局部优先 · " + a,
			"04   同一布局 · 仅中间一组采用另一字体",
			"05   私有字体 · Go / Go Mono",
		} {
			captions = append(captions, makeText(s, typography.FontInfo{Size: 11}))
		}
		ready := false
		area := gui.NewDrawingArea(func(p gui.Painter, size geometry.Size) {
			p.FillRect(geometry.Rectangle{Size: size}, graphics.RGB(245, 248, 252))
			for i, l := range []typography.TextLayout{old, fresh, special, mixed, first} {
				y := float32(i)*86 + 8
				p.DrawTextLayout(geometry.Point{X: 14, Y: y}, captions[i])
				p.DrawTextLayout(geometry.Point{X: 14, Y: y + 26}, l)
			}
			p.DrawTextLayout(geometry.Point{X: 160, Y: 378}, second)
			if !ready {
				ready = true
				fmt.Printf("FontFallback ready %s %s %g %g\n", runtime.GOOS, ctx.Name(), w1, w2)
			}
		})
		area.SetMinSize(geometry.Size{Width: 300, Height: 430})
		root.AddChild(area)
		button := gui.NewButton()
		button.SetChild(gui.NewLabel("交换第 4 行的字体顺序"))
		swapped := false
		button.ConnectClicked(func() { swapped = !swapped; toggle(swapped); area.RequestPaint() })
		root.AddChild(button)
		host.SetWidget(root)
		if win, ok := host.(gui.Window); ok {
			must(win.Show())
		}
	})
	must(app.Run())
}
