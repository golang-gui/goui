package ui

import (
	"testing"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/widgets"
)

// 声明式重建不能把自动收缩后的实际宽度写回基础配置或发出用户调整通知。
func TestTableViewShrinkBindingPreservesUserWidth(t *testing.T) {
	m := newTableBindingModel()
	ctx := new(treeBindingContext)
	resizes := 0
	build := func(protect bool) *TableViewView[string] {
		column := TableColumn[string]("name", "Name", nil).MinWidth(80).OnResize(func(float32) { resizes++ })
		if protect {
			column.Shrink(false)
		}
		return TableView[string](m, column)
	}
	v := build(false)
	table := v.Mount(ctx).(*widgets.TableView)
	defer table.SetModel(nil)
	defer v.Unmount(ctx, table)
	v.Update(ctx, table)
	c := table.Columns()[0]
	c.SetWidth(200)
	for _, step := range []struct {
		width   float32
		protect bool
	}{{120, false}, {40, false}, {320, false}, {120, false}, {120, true}, {120, false}, {320, false}} {
		width := step.width
		v = build(step.protect)
		v.Update(ctx, table)
		size := geometry.Size{Width: width, Height: 180}
		table.Measure(layout.Tight(size))
		table.Arrange(geometry.Rectangle{Size: size})
		allocated := table.Snapshot().Children[0].Bounds.Width
		if c.Width() != 200 || table.Columns()[0] != c || resizes != 0 || m.connections != 1 {
			t.Fatal("自动收缩/重建改变基础宽度、列身份、用户信号或订阅")
		}
		if c.Shrink() == step.protect {
			t.Fatal("显式关闭或省略 Shrink 未协调到列配置")
		}
		if step.protect {
			if allocated != 200 || table.Snapshot().MaxScrollX <= 0 {
				t.Fatal("关闭收缩后应保留基础宽度并横滚")
			}
			continue
		}
		if width == 40 && allocated != 80 || width == 120 && (allocated < 80 || allocated >= 120) || width == 320 && allocated != 200 {
			t.Fatalf("视口%g时实际列宽%g未遵守下限/恢复规则", width, allocated)
		}
	}
}
