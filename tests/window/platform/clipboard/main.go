// 原生剪贴板结果回归，必须显式运行，不由 go test 启动。
//
// 环境：Linux/X11、Windows、macOS。main 在平台要求的启动线程执行。
// 本程序没有可见窗口，使用真实平台与事件循环；排版和渲染缩放不适用。
// 启动：go run ./tests/window/platform/clipboard -write
// 初始：-write 明确允许用可丢弃文本覆盖剪贴板。仅在隔离 X server、Windows
// Session 0 或专用测试桌面执行；macOS 使用外部快照/恢复全部格式的包装程序。
// 操作：无需输入。-write 自动核对空文本、Unicode、多行连续覆盖和恰好一次回调。
// 跨进程读取示例：
//
//	go run ./tests/window/platform/clipboard -expect '预先复制的文本'
//	go run ./tests/window/platform/clipboard -expect=""
//
// 第二条命令显式指定空字符串，核对正常无文本的结果。
// -error timeout/unavailable/failure
// 分别核对五秒期限、退出取消、其他转换失败。-quit-after 100ms 测退出取消。
// 预期：仅全部断言满足才打印 PASS 并以 0 退出；8 秒外部看门狗不能算读取期限通过。
// Linux 的 owner 子程序用于构造外部 selection，包括无应答、格式错误和 Latin-1。
// 多格式场景：-formats=write 发布文本、HTML、私有字节及空格式，随后另启
// -formats=read 核对这些格式、缺失格式及纯文本入口。两端传入相同 -size，
// 例如 1048576 可触发 X11 的双向 INCR。X11 写入端输出 READY 后保持事件循环，
// 读端通过后可中断写入端；其他平台写入端自行退出，数据仍可读取。
// X11 外部 owner 的 multi 与 changed 模式分别用 -formats=external 与
// -formats=changed 读取，核对同份数据和同一所有者重新复制后的错误。
// 副作用：-write 改写真实剪贴板；X11 退出失去所有权，不能靠退出前写回原文本恢复。
// Windows/macOS 系统保留最后一条文本。请使用上述隔离或完整恢复措施。
// 复位：重启程序/隔离会话。正常自动退出；Ctrl-C 中断不算通过。
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/common"
)

func main() {
	write := flag.Bool("write", false, "overwrite clipboard with disposable text and verify round trips")
	expect := flag.String("expect", "", "exact expected external text")
	expectError := flag.String("error", "", "timeout, unavailable or failure")
	quitAfter := flag.Duration("quit-after", 0, "quit while a read is pending")
	formats := flag.String("formats", "", "write, read, external or changed")
	size := flag.Int("size", 0, "extra bytes in each rich/opaque test representation")
	flag.Parse()
	if err := run(*write, *expect, *expectError, *quitAfter, *formats, *size); err != nil {
		fmt.Fprintln(os.Stderr, "FAIL:", err)
		os.Exit(1)
	}
	fmt.Println("PASS clipboard")
}

func run(write bool, expect, expectError string, quitAfter time.Duration, formats string, size int) error {
	p, err := platform.NewPlatform(platform.DefaultName(), "org.golang-gui.ClipboardRegression")
	if err != nil {
		return err
	}
	defer p.Destroy()
	loop, err := p.NewEventLoop()
	if err != nil {
		return err
	}
	defer loop.Destroy()
	c, err := p.NewClipboard()
	if err != nil {
		return err
	}
	fmt.Printf("platform=%s scale=N/A renderer=N/A\n", p.Name())
	if formats != "" {
		return runFormats(p.Name(), loop, c, formats, size)
	}
	if write {
		for _, text := range []string{"", "Hello, clipboard!", "你好，剪贴板 🧧 çà", "line one\nline two\ttabbed", "first value", "second value"} {
			if err := c.SetText(text); err != nil {
				return fmt.Errorf("write: %w", err)
			}
			calls := 0
			var readError error
			c.RequestText(func(got string, err error) {
				calls++
				if err != nil || got != text {
					readError = fmt.Errorf("round trip %q: got %q, %v", text, got, err)
				}
			})
			if calls != 1 {
				return fmt.Errorf("round trip callbacks: %d", calls)
			}
			if readError != nil {
				return readError
			}
		}
		return nil
	}
	calls := 0
	var got string
	var result error
	start := time.Now()
	loop.Post(func() {
		c.RequestText(func(text string, err error) { calls++; got, result = text, err; loop.Quit() })
	})
	watchdog := time.AfterFunc(8*time.Second, loop.Quit)
	defer watchdog.Stop()
	if quitAfter > 0 {
		timer := time.AfterFunc(quitAfter, loop.Quit)
		defer timer.Stop()
	}
	loop.Run()
	if calls != 1 {
		return fmt.Errorf("read callbacks: %d", calls)
	}
	switch expectError {
	case "":
		if result != nil || got != expect {
			return fmt.Errorf("read got %q, %v; want %q", got, result, expect)
		}
	case "timeout":
		if !errors.Is(result, common.ErrClipboardTimeout) || time.Since(start) < 5*time.Second || time.Since(start) >= 7*time.Second {
			return fmt.Errorf("want five-second read timeout: %v, elapsed %v", result, time.Since(start))
		}
	case "unavailable":
		if !errors.Is(result, common.ErrUnavailable) {
			return fmt.Errorf("want loop-exit cancellation: %v", result)
		}
	case "failure":
		if result == nil || errors.Is(result, common.ErrClipboardTimeout) || errors.Is(result, common.ErrUnavailable) {
			return fmt.Errorf("want conversion failure: %v", result)
		}
	default:
		return fmt.Errorf("unknown error expectation: %s", expectError)
	}
	return nil
}

func runFormats(backend string, loop platform.EventLoop, c platform.Clipboard, mode string, size int) error {
	const text = "x11 / Windows / macOS — 中文 café 🧧"
	const custom = "application/vnd.goui.clipboard-test"
	const empty = "application/vnd.goui.empty"
	const missing = "application/vnd.goui.missing"

	if size < 0 || size > 8<<20 {
		return errors.New("invalid fixture size")
	}
	html := []byte("<p><strong>中文</strong> café" + string(bytes.Repeat([]byte("x"), size)) + "</p>")
	raw := append(bytes.Repeat([]byte{0xff}, size), 0x42, 0, 0)
	var offer platform.ClipboardData
	offer.SetText(text)
	offer.SetBytes(common.ClipboardHTML, html)
	offer.SetBytes(custom, raw)
	offer.SetBytes(empty, nil)

	if mode == "write" {
		if err := c.SetData(offer); err != nil {
			return err
		}
		fmt.Println("READY")
		if backend == "x11" {
			timer := time.AfterFunc(30*time.Second, loop.Quit)
			defer timer.Stop()
			loop.Run()
		}
		return nil
	}
	if mode != "read" && mode != "external" && mode != "changed" {
		return fmt.Errorf("unknown format scenario %q", mode)
	}
	formats := []string{custom, common.ClipboardHTML, common.ClipboardText, empty, missing}
	if mode == "external" || mode == "changed" {
		formats = []string{common.ClipboardHTML, common.ClipboardText}
	}
	calls := 0
	textCalls := 0
	var got platform.ClipboardData
	var readErr error
	var plain string
	var textErr error
	loop.Post(func() {
		c.RequestData(formats, func(data platform.ClipboardData, err error) {
			calls++
			got, readErr = data, err
			if mode == "read" && err == nil {
				c.RequestText(func(text string, err error) {
					textCalls++
					plain, textErr = text, err
					loop.Quit()
				})
			} else {
				loop.Quit()
			}
		})
	})
	timer := time.AfterFunc(12*time.Second, loop.Quit)
	defer timer.Stop()
	loop.Run()

	if calls != 1 {
		return fmt.Errorf("read callbacks: %d", calls)
	}
	if mode == "changed" {
		if !errors.Is(readErr, common.ErrClipboardChanged) || len(got.Formats()) != 0 {
			return fmt.Errorf("changed offer: got %v, %v", got.Formats(), readErr)
		}
		return nil
	}
	if readErr != nil {
		return readErr
	}
	expectedCount := 4
	expectedText := text
	expectedHTML := html
	if mode == "external" {
		expectedCount = 2
		expectedHTML = []byte("<b>外部 café</b>")
		expectedText = "外部 café"
	}
	if len(got.Formats()) != expectedCount {
		return fmt.Errorf("formats got %v", got.Formats())
	}
	if value, present := got.Text(); !present || value != expectedText {
		return fmt.Errorf("text got %q, present %t", value, present)
	}
	if value, present := got.Bytes(common.ClipboardHTML); !present || !bytes.Equal(value, expectedHTML) {
		return fmt.Errorf("HTML got %d bytes, present %t", len(value), present)
	}
	if mode == "read" {
		if value, present := got.Bytes(custom); !present || !bytes.Equal(value, raw) {
			return fmt.Errorf("private format got %d bytes, present %t", len(value), present)
		}
		if value, present := got.Bytes(empty); !present || len(value) != 0 {
			return fmt.Errorf("empty format got %d bytes, present %t", len(value), present)
		}
		if textCalls != 1 || plain != text || textErr != nil {
			return fmt.Errorf("plain request got %q, %v, callbacks %d", plain, textErr, textCalls)
		}
	}
	if _, present := got.Bytes(missing); present {
		return errors.New("returned a missing format")
	}
	return nil
}
