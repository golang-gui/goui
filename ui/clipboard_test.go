package ui

import (
	"errors"
	"runtime"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

type clipboardTestApplication struct {
	*windowTestApplication
	tasks chan func()
}

func (a *clipboardTestApplication) Post(fn func()) { a.tasks <- fn }

type clipboardTestNative struct {
	err      error
	data     ClipboardData
	readData func([]string, func(ClipboardData, error))
}

func (c *clipboardTestNative) SetData(data ClipboardData) error {
	if c.err == nil {
		c.data = data
	}
	return c.err
}
func (c *clipboardTestNative) RequestData(formats []string, fn func(ClipboardData, error)) {
	if c.readData != nil {
		c.readData(formats, fn)
		return
	}
	fn(c.data, c.err)
}

func (c *clipboardTestNative) SetText(string) error { return c.err }
func (c *clipboardTestNative) RequestText(fn func(string, error)) {
	fn("", c.err)
}

func TestClipboardReportsDispatchAndReadResults(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	a := newApp(newWindowTestApplication(), nil)
	defer a.stop()
	native := &clipboardTestNative{}
	c := Clipboard{current: a, clipboard: native}
	calls := 0
	for _, result := range []error{nil, ErrClipboardTimeout, errors.New("native failure")} {
		native.err = result
		if err := c.RequestText(func(text string, err error) {
			calls++
			if text != "" || !errors.Is(err, result) {
				t.Fatal("lost read result", err)
			}
		}); err != nil {
			t.Fatal("accepted read returned dispatch failure", err)
		}
		if err := c.SetText(""); !errors.Is(err, result) {
			t.Fatal("lost write result", err)
		}
	}
	if calls != 3 {
		t.Fatal("callback count", calls)
	}
	// Synchronous completion can quit before RequestText returns; this read was
	// still accepted and must not also report ErrAppStopped.
	if err := c.RequestText(func(string, error) { a.Quit(); calls++ }); err != nil {
		t.Fatal(err)
	}
	if err := c.RequestText(func(string, error) { calls++ }); !errors.Is(err, ErrAppStopped) {
		t.Fatal(err)
	}
	if calls != 4 || !errors.Is(c.SetText(""), ErrAppStopped) {
		t.Fatal("shutdown dispatched clipboard work")
	}
}

func TestClipboardReadRejectedWhenExitDiscardsDispatch(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	nativeApp := &clipboardTestApplication{newWindowTestApplication(), make(chan func(), 1)}
	a := newApp(nativeApp, nil)
	defer a.stop()
	c := Clipboard{current: a, clipboard: &clipboardTestNative{}}
	result := make(chan error, 1)
	go func() { result <- c.RequestText(func(string, error) { t.Error("rejected request called back") }) }()
	var task func()
	select {
	case task = <-nativeApp.tasks:
	case <-time.After(time.Second):
		t.Fatal("read was not dispatched")
	}
	a.stop()
	select {
	case err := <-result:
		if !errors.Is(err, ErrAppStopped) {
			t.Fatal("lost dispatch rejection", err)
		}
	case <-time.After(time.Second):
		t.Fatal("read dispatch blocked after exit")
	}
	task() // A queued task surviving exit must not invoke the callback later.
}

func TestClipboardDataKeepsDispatchAndCompletionResults(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	a := newApp(newWindowTestApplication(), nil)
	defer a.stop()
	native := &clipboardTestNative{}
	c := Clipboard{current: a, clipboard: native}
	var data ClipboardData
	data.SetText("中文")
	data.SetBytes(ClipboardHTML, []byte("<b>中文</b>"))
	if err := c.SetData(data); err != nil {
		t.Fatal(err)
	}
	calls := 0
	formats := []string{ClipboardHTML, ClipboardText}
	if err := c.RequestData(formats, func(got ClipboardData, err error) {
		calls++
		html, present := got.Bytes(ClipboardHTML)
		if err != nil || !present || string(html) != "<b>中文</b>" {
			t.Fatal(got.Formats(), err)
		}
	}); err != nil {
		t.Fatal(err)
	}
	native.err = ErrClipboardChanged
	if err := c.RequestData(formats, func(_ ClipboardData, err error) {
		calls++
		if !errors.Is(err, ErrClipboardChanged) {
			t.Fatal(err)
		}
		a.Quit()
	}); err != nil {
		t.Fatal(err)
	}
	if err := c.RequestData(formats, func(ClipboardData, error) { calls++ }); !errors.Is(err, ErrAppStopped) ||
		!errors.Is(c.SetData(data), ErrAppStopped) || calls != 2 {
		t.Fatal("退出后的调度或回调结果错误", err, calls)
	}
}

func TestClipboardDataDispatchesDeferredReadOnUIThread(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	nativeApp := &clipboardTestApplication{newWindowTestApplication(), make(chan func(), 1)}
	a := newApp(nativeApp, nil)
	defer a.stop()
	formats := []string{ClipboardHTML, ClipboardText}
	pending := make(chan func(ClipboardData, error), 1)
	native := &clipboardTestNative{
		readData: func(requested []string, callback func(ClipboardData, error)) {
			if !a.onUI() || !slices.Equal(requested, formats) {
				t.Errorf("多格式读取的线程或请求格式错误：%v", requested)
			}
			pending <- callback
		},
	}
	clip := Clipboard{current: a, clipboard: native}

	var calls atomic.Int32
	dispatched := make(chan error, 1)
	go func() {
		dispatched <- clip.RequestData(formats, func(data ClipboardData, err error) {
			calls.Add(1)
			value, present := data.Bytes(ClipboardHTML)
			if !a.onUI() || err != nil || !present || string(value) != "<b>中文</b>" {
				t.Errorf("延迟回调的线程或结果错误：%q, %v", value, err)
			}
		})
	}()

	select {
	case task := <-nativeApp.tasks:
		task()
	case <-time.After(time.Second):
		t.Fatal("多格式读取未调度")
	}
	select {
	case err := <-dispatched:
		if err != nil {
			t.Fatalf("调度错误：%v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("读取受理应在延迟回调前返回")
	}
	if calls.Load() != 0 {
		t.Fatal("模拟结果送达前不应调用回调")
	}
	var complete func(ClipboardData, error)
	select {
	case complete = <-pending:
	default:
		t.Fatal("GUI 剪贴板未收到读取请求")
	}

	var data ClipboardData
	data.SetBytes(ClipboardHTML, []byte("<b>中文</b>"))
	complete(data, nil)
	if got := calls.Load(); got != 1 {
		t.Fatalf("回调次数：%d", got)
	}
}
