// GOUI_PLAT_SCALE 覆盖值的窗口生命周期验证。
// 环境：Linux/X11、Windows 或 macOS 桌面；窗口保持隐藏，不操作桌面输入。
// 启动：go run ./tests/window/platform/scale_override
// 初始：创建 1.25x owner，修改环境为 2x 创建另一窗口，再改为 3x 创建 owner 的 Popup。
// 自动步骤及预期：owner 的 WorkArea 换算保持不变；两个窗口的 Popup 创建及调整尺寸
// 分别沿用 1.25x 和 2x。X11 保留已有显示级快照，因此新窗口及其 Popup 仍为 1.25x。
// 通过 Popup 的真实 SizeEvent 物理/逻辑尺寸比例断言，不以请求成功作为通过。
// 最多等待五秒，成功输出 SCALE OVERRIDE PASS。未覆盖真实跨屏 DPI 或绘制质量。
// 副作用：创建自己的隐藏原生窗口，临时修改本进程环境并在退出时恢复。
// 复位：重新启动。退出：检查完成自动销毁 Popup/窗口及事件循环；失败非零退出。
package main

import (
	"fmt"
	"log"
	"math"
	"os"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/events"
)

type observation struct {
	size events.SizeEvent
}

func (o *observation) handle(event platform.Event) {
	if size, ok := event.(events.SizeEvent); ok {
		o.size = size
	}
}

// 只提供基础 Window 契约，确保 Popup 通过原生句柄关联 owner。
type popupOwner struct{ platform.Window }

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	original, present := os.LookupEnv("GOUI_PLAT_SCALE")
	defer func() {
		if present {
			_ = os.Setenv("GOUI_PLAT_SCALE", original)
		} else {
			_ = os.Unsetenv("GOUI_PLAT_SCALE")
		}
	}()
	if err := os.Setenv("GOUI_PLAT_SCALE", "1.25"); err != nil {
		return err
	}
	plat, err := platform.NewPlatform(platform.DefaultName(), "org.golanggui.ScaleOverride")
	if err != nil {
		return err
	}
	defer plat.Destroy()
	loop, err := plat.NewEventLoop()
	if err != nil {
		return err
	}
	defer loop.Destroy()
	var first, second observation
	owner, err := plat.NewWindow(geometry.Size{Width: 240, Height: 160}, func(platform.Event) {}, platform.WindowOptions{})
	if err != nil {
		return err
	}
	defer owner.Destroy()
	managed := owner.(platform.WindowManagement)
	before, err := managed.WorkAreaAt(geometry.Point{})
	if err != nil {
		return fmt.Errorf("查询初始窗口工作区：%w", err)
	}
	if err := os.Setenv("GOUI_PLAT_SCALE", "2"); err != nil {
		return err
	}
	newer, err := plat.NewWindow(geometry.Size{Width: 240, Height: 160}, func(platform.Event) {}, platform.WindowOptions{})
	if err != nil {
		return err
	}
	defer newer.Destroy()
	if err := os.Setenv("GOUI_PLAT_SCALE", "3"); err != nil {
		return err
	}
	after, err := managed.WorkAreaAt(geometry.Point{})
	if err != nil {
		return fmt.Errorf("查询环境变化后的工作区：%w", err)
	}
	if before.Width != after.Width || before.Height != after.Height {
		return fmt.Errorf("环境变化改变了已有窗口的工作区单位：之前=%+v，之后=%+v", before, after)
	}
	popup, err := plat.NewPopup(popupOwner{owner}, geometry.Size{Width: 96, Height: 64}, first.handle, platform.PopupOptions{})
	if err != nil {
		return err
	}
	defer popup.Destroy()
	popup.SetPosition(10, 10)
	popup.SetSize(128, 72)
	newerPopup, err := plat.NewPopup(popupOwner{newer}, geometry.Size{Width: 96, Height: 64}, second.handle, platform.PopupOptions{})
	if err != nil {
		return err
	}
	defer newerPopup.Destroy()
	newerPopup.SetPosition(10, 10)
	newerPopup.SetSize(128, 72)
	deadline := time.Now().Add(5 * time.Second)
	var failure error
	var check func()
	check = func() {
		if math.Abs(float64(first.size.Width-128)) > .001 || math.Abs(float64(second.size.Width-128)) > .001 {
			if time.Now().After(deadline) {
				failure = fmt.Errorf("等待 Popup SizeEvent 超时：owner=%+v newer=%+v", first.size, second.size)
				loop.Quit()
			} else {
				time.AfterFunc(10*time.Millisecond, func() { loop.Post(check) })
			}
			return
		}
		newScale := float32(2)
		if plat.Name() == "x11" {
			newScale = 1.25
		}
		for _, item := range []struct {
			name  string
			size  events.SizeEvent
			scale float32
		}{{"owner popup", first.size, 1.25}, {"newer popup", second.size, newScale}} {
			s := item.size
			if math.Abs(float64(s.PixelWidth-s.Width*item.scale)) > .001 || math.Abs(float64(s.PixelHeight-s.Height*item.scale)) > .001 {
				failure = fmt.Errorf("%s 未保留创建时的 %gx 单位：%+v", item.name, item.scale, s)
				break
			}
		}
		loop.Quit()
	}
	loop.Post(check)
	loop.Run()
	if failure != nil {
		return failure
	}
	fmt.Printf("SCALE OVERRIDE PASS %s owner-popup=%+v newer-popup=%+v\n", plat.Name(), first.size, second.size)
	return nil
}
