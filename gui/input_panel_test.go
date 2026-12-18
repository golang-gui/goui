package gui

import (
	"testing"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform"
	"github.com/golang-gui/goui/platform/events"
)

type panelTestWindow struct {
	chromeTestWindow
	shows, hides int
	state        InputPanelState
	queries      int
	errPanel     error
}

func (w *panelTestWindow) ShowInputPanel() error { w.shows++; return nil }
func (w *panelTestWindow) HideInputPanel() error { w.hides++; return nil }
func (w *panelTestWindow) InputPanelState() (InputPanelState, error) {
	w.queries++
	return w.state, w.errPanel
}

func TestInputPanelRequestsAndObservation(t *testing.T) {
	native := &panelTestWindow{state: InputPanelState{Visibility: InputPanelHidden}}
	field := NewTextInput()
	h := contentHost(t, native, field, geometry.Size{Width: 320, Height: 600})
	h.inputMethod = &shortcutIMEProbe{}
	p := h.InputPanel()
	if p != h.InputPanel() || p.Show() != platform.ErrUnavailable || native.shows != 0 {
		t.Fatal("无编辑绑定时不能请求显示面板")
	}
	var changes int
	handle := p.ConnectChanged(func() {
		changes++
		if state, err := p.State(); err != nil || state.Visibility != InputPanelVisible || state.Insets.Bottom != 220 {
			t.Fatalf("通知中的状态错误：%v %v", state, err)
		}
	})
	if !h.SetFocusedWidget(field) || p.Show() != nil || native.shows != 1 {
		t.Fatal("有编辑绑定时应转发显示请求")
	}
	if state, err := p.State(); err != nil || state.Visibility != InputPanelHidden || changes != 0 {
		t.Fatal("请求自行改变了可见性")
	}
	native.state = InputPanelState{Visibility: InputPanelVisible, Insets: geometry.Insets{Bottom: 220}}
	h.layoutDirty = false
	if err := h.DispatchEvent(events.InputPanelEvent{}); err != nil || changes != 1 || !h.layoutDirty {
		t.Fatal("面板变化应通知观察者并请求下一帧布局", err)
	}
	if err := p.Hide(); err != nil || native.hides != 1 || h.FocusedWidget() != field || h.imClient == nil || changes != 1 {
		t.Fatal("隐藏不应改变编辑焦点或合成通知", err)
	}
	handle.Disconnect()
	field.SetReadOnly(true)
	if p.Show() != platform.ErrUnavailable || p.Hide() != nil || native.hides != 2 {
		t.Fatal("只读框不能请求显示，隐藏不依赖编辑绑定")
	}
	if state, err := p.State(); err != nil || state.Visibility != InputPanelVisible {
		t.Fatal("解绑不应丢弃窗口级状态")
	}
	p.ConnectChanged(h.Destroy)
	p.ConnectChanged(func() { t.Fatal("销毁后继续通知") })
	if err := h.DispatchEvent(events.InputPanelEvent{}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.State(); err != platform.ErrUnavailable || p.Show() != platform.ErrUnavailable || p.Hide() != platform.ErrUnavailable {
		t.Fatal("销毁后面板仍可用")
	}
}

func TestInputPanelUnsupported(t *testing.T) {
	h := contentHost(t, &chromeTestWindow{}, newTestWidget(), geometry.Size{Width: 320, Height: 600})
	p := h.InputPanel()
	if _, err := p.State(); err != platform.ErrUnsupported || p.Show() != platform.ErrUnsupported || p.Hide() != platform.ErrUnsupported {
		t.Fatal("没有原生面板能力的窗口应报告不支持")
	}
}
