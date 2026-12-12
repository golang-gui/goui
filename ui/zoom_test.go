package ui

import (
	"testing"

	"github.com/golang-gui/goui/gui"
)

func TestZoomReconciliation(t *testing.T) {
	root := newRoot()
	t.Cleanup(root.unmountHost)
	z := root.update(Zoom(Label("first")).Scale(1.25).ScalePopovers(false)).(*gui.Zoom)
	child := z.Child().(*gui.Label)
	if z.Scale() != 1.25 || z.ScalePopovers() {
		t.Fatal("声明倍率没有应用")
	}
	got := root.update(Zoom(nil).Child(Label("second")).Scale(2).Name("zoom"))
	if got != z || z.Child() != child || child.Text() != "second" || z.Scale() != 2 || z.Name() != "zoom" {
		t.Fatal("子控件或通用属性协调失败")
	}
	root.update(Zoom(Label("third")))
	if z.Scale() != 1 || !z.ScalePopovers() || z.Child() != child {
		t.Fatal("省略倍率没有恢复1或重建了子控件")
	}
	root.update(Zoom(Button("replacement")))
	if _, ok := z.Child().(*gui.Button); !ok || child.Parent() != nil {
		t.Fatal("替换子控件失败")
	}
	root.update(Zoom(nil))
	if z.Child() != nil || len(z.Children()) != 0 {
		t.Fatal("清空子控件失败")
	}
}
