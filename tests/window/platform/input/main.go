// 原生按键、指针、滚轮和焦点输入验证。
//
// 环境：Linux/X11、Windows 或 macOS 可交互桌面；不使用 Painter，缩放由窗口事件记录。
// 启动：go run ./tests/window/platform/input -kind=pointer -count=6 -timeout=15s
// 初始：显示一个空白窗口，控制台显示目标事件类型、数量和超时。
// 操作与预期：
//  1. -kind=pointer：移入客户区，按下/移动/释放，再移出；日志逐事件包含坐标、
//     当前按钮、按住按钮集合和 modifiers，累计至少六个事件后自动退出。
//  2. -kind=key -count=4：窗口激活后按下并释放两枚按键；日志包含 KeyDown/Up、
//     key、原生 code、左右位置、重复状态和 modifiers。完成四个事件后自动退出。
//  3. -kind=wheel -count=1：在客户区滚动；日志包含坐标、双轴增量、单位、按钮、
//     modifiers、continuity、phase 和 momentum。普通滚轮按格检查仅交付一份增量；
//     连续设备缓慢往返检查小数 Step／Pixel；macOS 检查零位移结束、系统惯性阶段。
//     Windows普通WM_MOUSEWHEEL保留未知连续性和空阶段；精确触控板用DirectManipulation。
//     无连续设备时仅验收普通轮路径，不将模拟轮事件算作物理触控板验收。
//  4. -kind=mouse：移入客户区，左键按住移动后释放，右键／中键各单击一次，
//     滚轮滚动，再移出客户区。必须同时收到Enter、带左键的Move、三键各一对
//     Down/Up、非零Wheel及最后的Leave才通过；启动期间的Enter/Leave不能凑数通过。
//     适合具备三键的鼠标或独立原生输入注入，不替代触控板／触屏验收。
//  5. -kind=touchpad -count=1 -timeout=60s：Windows精确触控板或有原生阶段的macOS
//     触控板，两指滑动后释放并等待惯性自然结束，再做第二次滑动。必须收到Pixel、
//     Continuous、非零直接位移和惯性位移、惯性结束及下一次Begin；普通鼠标不能凑数。
//     Windows窗口必须在首次接触前完成原生激活；首次滑动也要满足上述条件。
//     不支持或无法接入时该验收会明确失败，普通轮仍可用；不修改设备或系统设置。
//  6. -kind=focus -count=3：点击本窗口/其他窗口/本窗口；获取/失去/获取各计一次，
//     原生重复通知仍记录，但相同焦点状态不重复计数。
//
// 以上是独立运行场景；达到指定数量才 PASS/0，超时或提前关闭非零退出。
// 数量断言不能替代对日志字段与实际输入的逐项核对，不预设平台的滚轮精度或重复策略。
// 副作用：创建并激活窗口、记录按键坐标；勿输入敏感内容。复位：重启。
// 退出：达到数量自动关闭，手工关闭/超时算失败；Ctrl-C 中断不算通过。
package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/events"
)

func main() {
	kind := flag.String("kind", "pointer", "pointer, mouse, touchpad, key, wheel or focus")
	count := flag.Int("count", 6, "所需事件数量")
	timeout := flag.Duration("timeout", 15*time.Second, "等待期限")
	flag.Parse()
	if err := run(*kind, *count, *timeout); err != nil {
		fmt.Fprintln(os.Stderr, "FAIL:", err)
		os.Exit(1)
	}
	fmt.Println("PASS input", *kind)
}

func run(kind string, count int, timeout time.Duration) error {
	switch kind {
	case "pointer", "mouse", "touchpad", "key", "wheel", "focus":
	default:
		return fmt.Errorf("unknown kind %q", kind)
	}
	if count <= 0 || timeout <= 0 {
		return fmt.Errorf("count and timeout must be positive")
	}
	plat, err := platform.NewPlatform(platform.DefaultName(), "org.golang-gui.InputRegression")
	if err != nil {
		return err
	}
	defer plat.Destroy()
	loop, err := plat.NewEventLoop()
	if err != nil {
		return err
	}
	defer loop.Destroy()
	seen := 0
	var mouse mouseCheck
	var touchpad touchpadCheck
	var mouseErr error
	haveFocus, lastFocus := false, false
	window, err := plat.NewWindow(geometry.Size{Width: 800, Height: 600}, func(event platform.Event) {
		matched := false
		switch e := event.(type) {
		case events.PointerEvent:
			if kind == "pointer" || kind == "mouse" {
				matched = true
				fmt.Printf("pointer type=%s pos=%v button=%s buttons=%s modifiers=%s timestamp=%s\n", pointerEventTypeName(e.Type()), e.Position, pointerButtonName(e.Button), pointerButtonsName(e.Buttons), modifiersName(e.Modifiers), e.Timestamp)
			}
			if kind == "mouse" && mouseErr == nil {
				if (e.EventType == events.PointerDown || e.EventType == events.PointerMove || e.EventType == events.PointerUp) && e.Timestamp <= 0 {
					mouseErr = fmt.Errorf("原生鼠标样本缺少时间: %+v", e)
				} else {
					mouseErr = mouse.pointer(e)
				}
			}
		case events.KeyEvent:
			if kind == "key" {
				matched = true
				fmt.Printf("key type=%s key=%s code=%v location=%s repeat=%t modifiers=%s\n", keyEventTypeName(e.Type()), keyName(e.Key), e.Code, keyLocationName(e.Location), e.Repeat, modifiersName(e.Modifiers))
			}
		case events.WheelEvent:
			if kind == "wheel" || kind == "mouse" || kind == "touchpad" {
				matched = true
				fmt.Printf("wheel pos=%v delta=%g,%g mode=%s buttons=%s modifiers=%s continuity=%d phase=%d momentum=%d\n", e.Position, e.DeltaX, e.DeltaY, wheelDeltaModeName(e.Mode), pointerButtonsName(e.Buttons), modifiersName(e.Modifiers), e.Continuity, e.Phase, e.MomentumPhase)
			}
			if kind == "mouse" && !math.IsNaN(float64(e.DeltaX)) && !math.IsNaN(float64(e.DeltaY)) && !math.IsInf(float64(e.DeltaX), 0) && !math.IsInf(float64(e.DeltaY), 0) && (e.DeltaX != 0 || e.DeltaY != 0) {
				mouse.wheel = true
			}
			if kind == "touchpad" && mouseErr == nil {
				mouseErr = touchpad.wheel(e)
			}
		case events.FocusEvent:
			if kind == "focus" {
				matched = !haveFocus || lastFocus != e.Focused
				haveFocus, lastFocus = true, e.Focused
				fmt.Printf("focus=%t\n", e.Focused)
			}
		case events.SizeEvent:
			fmt.Printf("size=%+v\n", e)
		case events.CloseEvent:
			loop.Quit()
		}
		if matched {
			seen++
			if mouseErr != nil || seen >= count && (kind != "mouse" || mouse.complete) && (kind != "touchpad" || touchpad.complete) {
				loop.Quit()
			}
		}
	}, platform.WindowOptions{})
	if err != nil {
		return err
	}
	defer window.Destroy()
	desktop := window.(platform.WindowManagement)
	if err := desktop.SetTitle("GOUI input: " + kind); err != nil {
		return err
	}
	fmt.Printf("READY kind=%s count=%d timeout=%s\n", kind, count, timeout)
	watchdog := time.AfterFunc(timeout, loop.Quit)
	defer watchdog.Stop()
	// Show 可能同步派发 FocusEvent；loop 首任务再次检查数量，不丢失已完成的场景。
	if err := desktop.Show(); err != nil {
		return err
	}
	loop.Post(func() {
		if mouseErr != nil || seen >= count && (kind != "mouse" || mouse.complete) && (kind != "touchpad" || touchpad.complete) {
			loop.Quit()
		}
	})
	loop.Run()
	if mouseErr != nil {
		return mouseErr
	}
	if kind == "mouse" && !mouse.complete {
		return fmt.Errorf("missing mouse interaction: %+v", mouse)
	}
	if kind == "touchpad" && !touchpad.complete {
		return fmt.Errorf("missing native touchpad interaction: %+v", touchpad)
	}
	if seen < count {
		return fmt.Errorf("window closed or timed out: received %d/%d %s events", seen, count, kind)
	}
	return nil
}

// 必须发生实际点击、带键移动和滚轮；窗口进入/离开本身不能证明鼠标可用。
type mouseCheck struct {
	pressed, paired                   events.PointerButtons
	entered, dragged, wheel, complete bool
}

func (c *mouseCheck) pointer(e events.PointerEvent) error {
	flag := events.PointerButtons(0)
	switch e.Button {
	case events.PointerButtonLeft:
		flag = events.PointerButtonLeftDown
	case events.PointerButtonMiddle:
		flag = events.PointerButtonMiddleDown
	case events.PointerButtonRight:
		flag = events.PointerButtonRightDown
	}
	switch e.EventType {
	case events.PointerEnter:
		c.entered = true
	case events.PointerDown:
		if flag != 0 {
			if e.Buttons&flag == 0 || c.pressed&flag != 0 {
				return fmt.Errorf("invalid mouse press: %+v", e)
			}
			c.pressed |= flag
		}
	case events.PointerUp:
		if flag != 0 {
			if e.Buttons&flag != 0 || c.pressed&flag == 0 {
				return fmt.Errorf("invalid mouse release: %+v", e)
			}
			c.pressed &^= flag
			c.paired |= flag
		}
	case events.PointerMove:
		if c.pressed&events.PointerButtonLeftDown != 0 && e.Buttons&events.PointerButtonLeftDown != 0 {
			c.dragged = true
		}
	case events.PointerLeave:
		want := events.PointerButtonLeftDown | events.PointerButtonRightDown | events.PointerButtonMiddleDown
		c.complete = c.entered && c.dragged && c.wheel && c.paired&want == want && c.pressed == 0
	}
	return nil
}

// 只验收明确的系统阶段，不从事件间隔或小数步长猜测惯性。
type touchpadCheck struct {
	direct, inertia, ended, complete bool
}

func (c *touchpadCheck) wheel(e events.WheelEvent) error {
	if e.Mode != events.WheelDeltaPixel || e.Continuity != events.WheelContinuityContinuous {
		return fmt.Errorf("expected native continuous pixels, got %+v", e)
	}
	if (e.Phase|e.MomentumPhase)&events.ScrollCancel != 0 {
		return fmt.Errorf("touchpad sequence canceled before acceptance: %+v", e)
	}
	if c.ended && e.Phase&events.ScrollBegin != 0 {
		c.complete = true
	}
	if e.DeltaX != 0 || e.DeltaY != 0 {
		if e.MomentumPhase != events.ScrollNone {
			c.inertia = true
		} else if e.Phase != events.ScrollNone {
			c.direct = true
		}
	}
	if e.MomentumPhase&events.ScrollEnd != 0 && c.direct && c.inertia {
		c.ended = true
	}
	return nil
}
