package main

import (
	"fmt"
	"math"
	"runtime"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/gui/diagnostics"
	"github.com/golang-gui/goui/platform/events"
)

func require(ok bool, format string, args ...any) {
	if !ok {
		panic(fmt.Sprintf(format, args...))
	}
}

func runAuto(d *demo) {
	win := d.app.FindWindow("zoom")
	require(win != nil, "window missing")
	capture, err := diagnostics.Start(gui.App, diagnostics.Options{})
	if err != nil {
		panic(err)
	}
	if err = win.RequestPaint(); err != nil {
		panic(err)
	}
	find := func(id string) gui.Widget {
		w := d.app.FindWidget("zoom", id)
		require(w != nil, "missing %s", id)
		return w
	}
	type scaleKey struct{ editor, pane, nested, list float32 }
	var painted uint64
	var expected scaleKey
	var firstBounds [4]geometry.Rectangle
	matching := 0
	watching := false
	// 在实际绘制帧中同时读取倍率和几何，避免把定时器的当前状态与上一帧诊断配对。
	paintHandle := win.ConnectAfterPaint(func(gui.Painter, geometry.Rectangle) {
		painted++
		key := scaleKey{
			find("editor-zoom").(*gui.Zoom).Scale(), find("pane-zoom").(*gui.Zoom).Scale(),
			find("nested-zoom").(*gui.Zoom).Scale(), find("list-zoom").(*gui.Zoom).Scale(),
		}
		if !watching || key != expected {
			return
		}
		bounds := [4]geometry.Rectangle{
			find("nested-zoom").Parent().Snapshot().Bounds,
			find("list-scroll").Parent().Snapshot().Bounds,
			find("editor-zoom").Snapshot().Bounds,
			find("list-scroll").Snapshot().Bounds,
		}
		if matching == 0 {
			firstBounds = bounds
		} else {
			for i, r := range bounds {
				first := firstBounds[i]
				delta := max(math.Abs(float64(r.X-first.X)), math.Abs(float64(r.Y-first.Y)), math.Abs(float64(r.Width-first.Width)), math.Abs(float64(r.Height-first.Height)))
				// 0.02 DIP仅容纳float32变换的舍入，不容许可见的像素级收敛。
				require(delta < .02, "layout changed after first scaled frame: scale=%v part=%d first=%v frame=%v", key, i, first, r)
			}
		}
		matching++
	})
	watch := func(key scaleKey) { expected, matching, watching = key, 0, true }
	click := func(w gui.Widget) {
		point := w.Snapshot().Bounds.Center()
		for _, kind := range []events.EventType{events.PointerMove, events.PointerDown, events.PointerUp} {
			e := events.PointerEvent{EventType: kind, Position: point, Button: events.PointerButtonLeft}
			if kind == events.PointerDown {
				e.Buttons = events.PointerButtonLeftDown
			}
			if err := win.DispatchEvent(e); err != nil {
				panic(err)
			}
		}
	}
	deadline := time.Now().Add(25 * time.Second)
	phase, stable := 0, 0
	scales := []float32{.75, 1, 1.25, 1.5, 2, 1.5}
	scaleStep := 0
	var handled uint64
	var editor *gui.TextView
	var toolbar geometry.Size
	var selection gui.TextSelection
	timer := gui.App.NewTimer()
	timer.ConnectTimeout(func() {
		require(time.Now().Before(deadline), "zoom timeout phase=%d", phase)
		if painted <= handled || watching && matching < 3 {
			if err := win.RequestPaint(); err != nil {
				panic(err)
			}
			return
		}
		lv := find("list").(*gui.ListView)
		scroll := find("list-scroll").(*gui.ScrollView)
		if len(lv.VisibleIndexes()) == 0 {
			return
		}
		require(len(lv.VisibleIndexes()) < 100, "lost virtualization: %d", len(lv.VisibleIndexes()))
		switch phase {
		case 0:
			editor = find("editor").(*gui.TextView)
			toolbar = find("counter").Snapshot().Bounds.Size
			click(find("scale-75"))
			watch(scaleKey{.75, 1, 1, .75})
			handled, phase = painted, 1
		case 1:
			if find("editor-zoom").(*gui.Zoom).Scale() != scales[scaleStep] {
				return
			}
			require(find("editor") == editor, "zoom recreated editor")
			require(find("counter").Snapshot().Bounds.Size == toolbar, "editor-only zoom changed toolbar")
			if scaleStep+1 < len(scales) {
				scaleStep++
				click(find(fmt.Sprintf("scale-%d", int(scales[scaleStep]*100))))
				watch(scaleKey{scales[scaleStep], 1, 1, scales[scaleStep]})
				handled = painted
				return
			}
			click(editor)
			modifier := events.ModifierControl
			if runtime.GOOS == "darwin" {
				modifier = events.ModifierCommand
			}
			if err := win.DispatchEvent(events.KeyEvent{EventType: events.KeyDown, Key: events.KeyA, Modifiers: modifier}); err != nil {
				panic(err)
			}
			selection = editor.Selection()
			require(selection.Anchor != selection.Caret, "keyboard select-all failed")
			click(find("scope"))
			watch(scaleKey{1, 1.5, 1, 1.5})
			handled, phase = painted, 2
		case 2:
			if find("pane-zoom").(*gui.Zoom).Scale() != 1.5 {
				return
			}
			require(find("editor") == editor && editor.Selection() == selection, "scope change lost editor/selection")
			click(find("nested"))
			watch(scaleKey{1, 1.5, 1.25, 1.5})
			handled, phase = painted, 3
		case 3:
			if find("nested-zoom").(*gui.Zoom).Scale() != 1.25 {
				return
			}
			counter := find("counter")
			require(math.Abs(float64(counter.Snapshot().Bounds.Height-counter.Rect().Height*1.875)) < .01, "nested scale did not compose")
			click(counter)
			require(d.state.Peek().clicks == 1, "scaled counter missed input")
			page := scroll.ScrollGeometry().Viewport
			position := scroll.Snapshot().Bounds.Pos.Add(page.Pos).Add(geometry.Point{X: 24, Y: page.Height / 2})
			if err := win.DispatchEvent(events.WheelEvent{Position: position, DeltaY: 37.5, Mode: events.WheelDeltaPixel, Continuity: events.WheelContinuityContinuous}); err != nil {
				panic(err)
			}
			require(scroll.ScrollY() == 37.5, "fractional scroll=%g", scroll.ScrollY())
			watching = false
			handled, phase = painted, 4
		case 4:
			info := lv.Snapshot()
			page := scroll.ScrollGeometry().Viewport.Translate(scroll.Snapshot().Bounds.Pos)
			var row gui.Widget
			for _, child := range lv.Children() {
				if bounds := child.Snapshot().Bounds; bounds.Y >= page.Y && bounds.Y+bounds.Height <= page.Y+page.Height {
					row = child
					break
				}
			}
			require(row != nil && info.VisibleEnd > 0, "no fully visible virtual row")
			click(row)
			require(d.state.Peek().rowClicks == 1, "scaled row missed input")
			click(find("last"))
			handled, phase = painted, 5
		case 5:
			indexes := lv.VisibleIndexes()
			if indexes[len(indexes)-1] != 9999 {
				return
			}
			row := lv.Children()[len(lv.Children())-1].Snapshot().Bounds
			page := scroll.ScrollGeometry().Viewport.Translate(scroll.Snapshot().Bounds.Pos)
			require(row.Y >= page.Y-.02 && row.Y+row.Height <= page.Y+page.Height+.02, "last row clipped: row=%v viewport=%v", row, page)
			stable++
			if stable == 1 {
				if err := win.RequestPaint(); err != nil {
					panic(err)
				}
				handled = painted
				return
			}
			click(find("menu"))
			require(find("menu").(*gui.MenuButton).Opened(), "scaled menu did not open")
			if err := win.DispatchEvent(events.KeyEvent{EventType: events.KeyDown, Key: events.KeyEscape}); err != nil {
				panic(err)
			}
			require(!find("menu").(*gui.MenuButton).Opened(), "Escape did not close menu")
			timer.Stop()
			paintHandle.Disconnect()
			root := capture.Snapshot().Roots[0]
			capture.Stop()
			fmt.Printf("ZOOM PASS backend=%s scale=75/100/125/150/200%% nested=187.5%% first-frame-stable rows=%d\n", root.Backend, len(indexes))
			d.app.Quit()
		}
	})
	if err := timer.Start(20 * time.Millisecond); err != nil {
		panic(err)
	}
}
