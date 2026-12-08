package ui

import (
	"github.com/golang-gui/goui/gui"
	"testing"
)

func TestContentBoxReconciliation(t *testing.T) {
	root := newRoot()
	t.Cleanup(root.unmountHost)
	b := root.update(ContentBox(Label("first"))).(*gui.ContentBox)
	label := b.Child().(*gui.Label)
	if b.InsetEdges() != InsetAll {
		t.Fatal("默认选边被覆盖")
	}
	got := root.update(ContentBox(nil).Child(Label("second")).InsetEdges(InsetNone).Name("content"))
	if got != b || b.Child() != label || label.Text() != "second" || b.InsetEdges() != InsetNone || b.Name() != "content" {
		t.Fatal("子控件复用、显式零值或通用属性协调失败")
	}
	root.update(ContentBox(Label("third")).InsetEdges(InsetLeft | InsetBottom))
	if b.InsetEdges() != InsetLeft|InsetBottom {
		t.Fatal("组合选边协调失败")
	}
	root.update(ContentBox(Button("replacement")))
	if _, ok := b.Child().(*gui.Button); !ok || label.Parent() != nil || b.InsetEdges() != InsetAll {
		t.Fatal("替换子控件或恢复默认值失败")
	}
	root.update(ContentBox(nil))
	if b.Child() != nil || len(b.Children()) != 0 {
		t.Fatal("清空后仍持有子控件")
	}
}
