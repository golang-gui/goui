package x11

import (
	"errors"
	"time"

	"github.com/golang-gui/goui/platform/common"
	"github.com/golang-gui/goui/platform/internal/eventloop"
	"github.com/golang-gui/goui/platform/linux/libs/libc"
	"github.com/golang-gui/goui/platform/linux/libs/xlib"
)

type EventLoop struct {
	state eventloop.State
	pipe  [2]int32
	event int32
	empty [4]byte
}

func newEventLoop() (l *EventLoop, err error) {
	l = new(EventLoop)
	err = libc.Pipe(&l.pipe)
	if err != nil {
		return nil, err
	}

	for _, fd := range l.pipe {
		sf := libc.Fcntl(fd, libc.F_GETFL, 0)
		df := libc.Fcntl(fd, libc.F_GETFD, 0)

		if sf != -1 && df != -1 {
			if libc.Fcntl(fd, libc.F_SETFL, uintptr(sf)|libc.O_NONBLOCK) == -1 ||
				libc.Fcntl(fd, libc.F_SETFD, uintptr(df)|libc.FD_CLOEXEC) == -1 {
				l.closePipe()
				return nil, errors.New("set flags for empty event pipe failed")
			}
		}
	}
	l.event = platform.display.ConnectionNumber()
	return
}

func (l *EventLoop) Post(task func()) {
	if l.state.Post(task) {
		l.wake()
	}
}

func (l *EventLoop) Run() {
	moveResizePress = nativePress{}
	defer func() {
		l.state.Quit()
		closeFileDialogs()
		if platform != nil && platform.eventLoop == l {
			l.abortClipboardRead()
		}
	}()
	if l.state.Destroyed() {
		return
	}

	for !l.state.Quitting() {
		if platform.clipboard != nil {
			platform.clipboard.expire(time.Now())
		}
		if l.state.Quitting() {
			break
		}
		if !l.wait() {
			break
		}
		if platform.clipboard != nil {
			platform.clipboard.expire(time.Now())
		}
		if l.state.Quitting() {
			break
		}
		l.readWake()
		// Drain native events first so deferred paint callbacks observe the
		// latest ConfigureNotify size. A WM may apply several interactive resize
		// steps while the paint task is waiting on the wake pipe.
		l.processEvents()
		l.state.RunTasks()
	}
	l.state.RunTasks()
}

func (l *EventLoop) Quit() {
	if l.state.Quit() {
		l.wake()
	}
}

func (l *EventLoop) Destroy() {
	l.state.Destroy()
	closeFileDialogs()
	l.closePipe()
	if platform != nil && platform.eventLoop == l {
		platform.eventLoop = nil
		l.abortClipboardRead()
	}
}

func (l *EventLoop) abortClipboardRead() {
	if platform != nil && platform.clipboard != nil {
		platform.clipboard.finish(common.ClipboardData{}, common.ErrUnavailable)
	}
}

func (l *EventLoop) wake() {
	if l.pipe[1] < 0 {
		return
	}
	for {
		result, errno := libc.Write(l.pipe[1], l.empty[:1])
		if result == 1 || (result == -1 && errno != libc.EINTR) {
			break
		}
	}
}

func (l *EventLoop) processEvents() {
	platform.display.Pending()
	for platform.display.QLength() != 0 {
		l.getEvent()
		if platform.clipboard != nil {
			platform.clipboard.expire(time.Now())
		}
		if l.state.Quitting() {
			return
		}
	}
	platform.display.Flush()
}

func (l *EventLoop) readWake() {
	var dummy [64]byte
	for {
		result, errno := libc.Read(l.pipe[0], dummy[:])
		if result == 0 {
			return
		}
		if result == -1 && errno != libc.EINTR {
			return
		}
	}
}

func (l *EventLoop) getEvent() {
	event := platform.display.NextEvent()
	// Core X11 auto-repeat is an adjacent release/press pair with identical
	// keycode and server timestamp. Do not treat its synthetic release as up.
	if event.Type == xlib.KeyRelease && platform.display.Pending() != 0 {
		next := platform.display.PeekEvent()
		if isRepeatPair(&event, &next) {
			return
		}
	}
	handleEvent(event)
}

func isRepeatPair(release, press *xlib.Event) bool {
	if release.Type != xlib.KeyRelease || press.Type != xlib.KeyPress {
		return false
	}
	u, d := release.KeyEvent(), press.KeyEvent()
	return u.KeyCode == d.KeyCode && u.Time == d.Time && u.Window == d.Window
}

func (l *EventLoop) wait() bool {
	fds := []libc.PollFd{
		{
			Fd:     l.event,
			Events: libc.POLLIN,
		},
		{
			Fd:     l.pipe[0],
			Events: libc.POLLIN,
		},
	}

	for platform.display.Pending() == 0 {
		timeout := -1
		if platform.clipboard != nil {
			timeout = platform.clipboard.pollTimeout(time.Now())
		}
		ret, errno := libc.Poll(fds, timeout)
		if ret == 0 {
			return true // Run expires the read on the platform thread.
		}
		if ret == -1 {
			if errno == libc.EINTR || errno == libc.EAGAIN {
				continue
			}
			return false
		}
		for _, pfd := range fds {
			if pfd.Revents&libc.POLLIN != 0 {
				return true
			}
		}
	}
	return true
}

func (l *EventLoop) closePipe() {
	if l.pipe[0] >= 0 {
		libc.Close(l.pipe[0])
		l.pipe[0] = -1
	}
	if l.pipe[1] >= 0 {
		libc.Close(l.pipe[1])
		l.pipe[1] = -1
	}
}
