package gui

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/events"
)

func TestMotionEventControllerTracksHoverStates(t *testing.T) {
	controller := NewMotionEventController()
	var hover []bool
	var containsHover []bool
	controller.ConnectHover(func(value bool) {
		hover = append(hover, value)
	})
	controller.ConnectContainsHover(func(value bool) {
		containsHover = append(containsHover, value)
	})

	controller.HandleCrossing(&crossingContext{crossingType: CrossingPointer, mode: CrossingContains, direction: CrossingEnter})
	controller.HandleCrossing(&crossingContext{crossingType: CrossingPointer, mode: CrossingTarget, direction: CrossingEnter})
	controller.HandleCrossing(&crossingContext{crossingType: CrossingPointer, mode: CrossingTarget, direction: CrossingEnter})
	if !controller.Hover() || !controller.ContainsHover() {
		t.Fatalf("unexpected hover state: is=%v contains=%v", controller.Hover(), controller.ContainsHover())
	}

	controller.Reset()
	if controller.Hover() || controller.ContainsHover() {
		t.Fatalf("reset did not clear hover state: is=%v contains=%v", controller.Hover(), controller.ContainsHover())
	}
	if len(hover) != 2 || !hover[0] || hover[1] {
		t.Fatalf("unexpected hover calls: %v", hover)
	}
	if len(containsHover) != 2 || !containsHover[0] || containsHover[1] {
		t.Fatalf("unexpected contains hover calls: %v", containsHover)
	}
}

func TestMotionEventControllerEmitsMotionInfo(t *testing.T) {
	controller := NewMotionEventController()
	widget := newTestWidget()
	widget.Arrange(geometry.Rect(10, 20, 30, 40))
	var motions []MotionInfo
	controller.ConnectMotion(func(_ EventContext, info MotionInfo) {
		motions = append(motions, info)
	})

	controller.HandleEvent(&eventContext{current: widget, event: events.PointerEvent{
		EventType: events.PointerMove,
		Position:  geometry.Point{X: 15, Y: 27},
		Modifiers: events.ModifierShift,
	}})

	if len(motions) != 1 {
		t.Fatalf("expected one motion, got %d", len(motions))
	}
	if motions[0].Position != (geometry.Point{X: 5, Y: 7}) {
		t.Fatalf("unexpected local position: %+v", motions[0].Position)
	}
	if motions[0].Modifiers != events.ModifierShift {
		t.Fatalf("unexpected modifiers: %v", motions[0].Modifiers)
	}
}

func TestMotionEventControllerDefaultsToTargetPhaseAndCanSetPhase(t *testing.T) {
	controller := NewMotionEventController()
	if controller.Phase() != PhaseTarget {
		t.Fatalf("unexpected default phase: %v", controller.Phase())
	}

	controller.SetPhase(PhaseBubble)
	if controller.Phase() != PhaseBubble {
		t.Fatalf("unexpected phase: %v", controller.Phase())
	}
}

func TestClickEventControllerTracksPressAndClick(t *testing.T) {
	controller := NewClickEventController()
	var pressed []bool
	clicks := 0
	controller.ConnectPressedChanged(func(value bool) {
		pressed = append(pressed, value)
	})
	controller.ConnectClicked(func(ctx EventContext, _ ClickInfo) {
		clicks++
	})

	down := &eventContext{event: events.PointerEvent{
		EventType: events.PointerDown,
		Button:    events.PointerButtonLeft,
	}}
	controller.HandleEvent(down)
	if !controller.Pressed() || down.PropagationStopped() {
		t.Fatalf("pointer down did not press controller: pressed=%v stopped=%v", controller.Pressed(), down.PropagationStopped())
	}

	up := &eventContext{event: events.PointerEvent{
		EventType: events.PointerUp,
		Button:    events.PointerButtonLeft,
	}}
	controller.HandleEvent(up)
	if controller.Pressed() || up.PropagationStopped() || clicks != 1 {
		t.Fatalf("pointer up did not click: pressed=%v stopped=%v clicks=%d", controller.Pressed(), up.PropagationStopped(), clicks)
	}
	if len(pressed) != 2 || !pressed[0] || pressed[1] {
		t.Fatalf("unexpected pressed calls: %v", pressed)
	}
}

func TestClickEventControllerSignalsCanStopPropagation(t *testing.T) {
	controller := NewClickEventController()
	controller.ConnectPressed(func(ctx EventContext, _ ClickInfo) { ctx.StopPropagation() })
	controller.ConnectClicked(func(ctx EventContext, _ ClickInfo) {
		ctx.StopPropagation()
	})

	down := &eventContext{event: events.PointerEvent{
		EventType: events.PointerDown,
		Button:    events.PointerButtonLeft,
	}}
	controller.HandleEvent(down)
	if !down.PropagationStopped() {
		t.Fatal("pressed signal did not stop propagation")
	}

	up := &eventContext{event: events.PointerEvent{
		EventType: events.PointerUp,
		Button:    events.PointerButtonLeft,
	}}
	controller.HandleEvent(up)
	if !up.PropagationStopped() {
		t.Fatal("clicked signal did not stop propagation")
	}
}

func TestClickEventControllerIgnoresOtherButtons(t *testing.T) {
	controller := NewClickEventController()
	clicks := 0
	controller.ConnectClicked(func(ctx EventContext, _ ClickInfo) {
		clicks++
	})

	ctx := &eventContext{event: events.PointerEvent{
		EventType: events.PointerDown,
		Button:    events.PointerButtonRight,
	}}
	controller.HandleEvent(ctx)
	if controller.Pressed() || ctx.PropagationStopped() {
		t.Fatal("right button should not press default click controller")
	}

	controller.HandleEvent(&eventContext{event: events.PointerEvent{
		EventType: events.PointerUp,
		Button:    events.PointerButtonRight,
	}})
	if clicks != 0 {
		t.Fatalf("unexpected right button clicks: %d", clicks)
	}
}

func TestClickEventControllerDefaultsToBubblePhaseAndCanSetPhase(t *testing.T) {
	controller := NewClickEventController()
	if controller.Phase() != PhaseBubble {
		t.Fatalf("unexpected default phase: %v", controller.Phase())
	}

	controller.SetPhase(PhaseTarget)
	if controller.Phase() != PhaseTarget {
		t.Fatalf("unexpected phase: %v", controller.Phase())
	}
}

func TestClickEventControllerResetClearsPress(t *testing.T) {
	controller := NewClickEventController()
	var pressed []bool
	controller.ConnectPressedChanged(func(value bool) {
		pressed = append(pressed, value)
	})

	controller.HandleEvent(&eventContext{event: events.PointerEvent{
		EventType: events.PointerDown,
		Button:    events.PointerButtonLeft,
	}})
	controller.Reset()

	if controller.Pressed() {
		t.Fatal("reset did not clear pressed state")
	}
	if !slices.Equal(pressed, []bool{true, false}) {
		t.Fatalf("unexpected pressed calls: %v", pressed)
	}
}

func TestClickEventControllerCancelPointerReleasesWithoutClick(t *testing.T) {
	controller := NewClickEventController()
	var pressed []bool
	clicks := 0
	controller.ConnectPressedChanged(func(value bool) { pressed = append(pressed, value) })
	controller.ConnectClicked(func(_ EventContext, _ ClickInfo) {
		clicks++
	})
	controller.HandleEvent(&eventContext{event: events.PointerEvent{
		EventType: events.PointerDown, Button: events.PointerButtonLeft,
	}})
	controller.CancelPointer()
	controller.HandleEvent(&eventContext{event: events.PointerEvent{
		EventType: events.PointerUp, Button: events.PointerButtonLeft,
	}})
	if controller.Pressed() || clicks != 0 || !slices.Equal(pressed, []bool{true, false}) {
		t.Fatalf("cancel: pressed=%t clicks=%d notifications=%v", controller.Pressed(), clicks, pressed)
	}
}

func TestClickEventControllerResetsPressOnPointerContainsLeave(t *testing.T) {
	controller := NewClickEventController()
	var pressed []bool
	controller.ConnectPressedChanged(func(value bool) {
		pressed = append(pressed, value)
	})

	controller.HandleEvent(&eventContext{event: events.PointerEvent{
		EventType: events.PointerDown,
		Button:    events.PointerButtonLeft,
	}})
	controller.HandleCrossing(&crossingContext{crossingType: CrossingPointer, mode: CrossingContains, direction: CrossingLeave})

	if controller.Pressed() {
		t.Fatal("pointer contains leave did not clear pressed state")
	}
	if len(pressed) != 2 || !pressed[0] || pressed[1] {
		t.Fatalf("unexpected pressed calls: %v", pressed)
	}
}

func TestKeyEventControllerEmitsKeyDownAndKeyUp(t *testing.T) {
	controller := NewKeyEventController()
	var downs []events.KeyEvent
	var ups []events.KeyEvent
	controller.ConnectKeyDown(func(ctx EventContext, event events.KeyEvent) {
		downs = append(downs, event)
	})
	controller.ConnectKeyUp(func(ctx EventContext, event events.KeyEvent) {
		ups = append(ups, event)
	})

	down := events.KeyEvent{EventType: events.KeyDown, Key: events.KeyA, Modifiers: events.ModifierShift}
	up := events.KeyEvent{EventType: events.KeyUp, Key: events.KeyA}
	controller.HandleEvent(&eventContext{event: down})
	controller.HandleEvent(&eventContext{event: up})

	if len(downs) != 1 || downs[0] != down {
		t.Fatalf("unexpected key down calls: %v", downs)
	}
	if len(ups) != 1 || ups[0] != up {
		t.Fatalf("unexpected key up calls: %v", ups)
	}
}

func TestKeyEventControllerSignalsCanStopPropagation(t *testing.T) {
	controller := NewKeyEventController()
	controller.ConnectKeyDown(func(ctx EventContext, event events.KeyEvent) {
		ctx.StopPropagation()
	})

	ctx := &eventContext{event: events.KeyEvent{EventType: events.KeyDown, Key: events.KeyA}}
	controller.HandleEvent(ctx)

	if !ctx.PropagationStopped() {
		t.Fatal("key down signal did not stop propagation")
	}
}

func TestKeyEventControllerDefaultsToTargetPhaseAndCanSetPhase(t *testing.T) {
	controller := NewKeyEventController()
	if controller.Phase() != PhaseTarget {
		t.Fatalf("unexpected default phase: %v", controller.Phase())
	}

	controller.SetPhase(PhaseBubble)
	if controller.Phase() != PhaseBubble {
		t.Fatalf("unexpected phase: %v", controller.Phase())
	}
}

func TestKeyEventControllerIgnoresNonKeyEvents(t *testing.T) {
	controller := NewKeyEventController()
	calls := 0
	controller.ConnectKeyDown(func(ctx EventContext, event events.KeyEvent) {
		calls++
	})
	controller.ConnectKeyUp(func(ctx EventContext, event events.KeyEvent) {
		calls++
	})

	controller.HandleEvent(&eventContext{event: events.PointerEvent{EventType: events.PointerDown}})

	if calls != 0 {
		t.Fatalf("unexpected key calls: %d", calls)
	}
}

func TestDragEventControllerLifecycle(t *testing.T) {
	controller := NewDragEventController()
	var begins, updates, ends []geometry.Point
	var beginMods, updateMods, endMods []events.Modifiers
	controller.ConnectBegin(func(_ EventContext, inputInfo DragInfo) {
		p := inputInfo.Position
		m := inputInfo.Modifiers
		begins = append(begins, p)
		beginMods = append(beginMods, m)
	})
	controller.ConnectUpdate(func(_ EventContext, inputInfo DragInfo) {
		p := inputInfo.Position
		m := inputInfo.Modifiers
		updates = append(updates, p)
		updateMods = append(updateMods, m)
	})
	controller.ConnectEnd(func(_ EventContext, inputInfo DragInfo) {
		p := inputInfo.Position
		m := inputInfo.Modifiers
		ends = append(ends, p)
		endMods = append(endMods, m)
	})

	widget := newTestWidget()
	widget.Arrange(geometry.Rect(0, 0, 100, 100))

	// PointerDown starts the drag.
	down := &eventContext{
		current: widget,
		event: events.PointerEvent{
			EventType: events.PointerDown,
			Button:    events.PointerButtonLeft,
			Position:  geometry.Point{X: 20, Y: 30},
			Modifiers: events.ModifierShift,
		},
	}
	controller.HandleEvent(down)

	if !controller.Dragging() {
		t.Fatal("drag should be active after pointer down")
	}
	if !controller.CapturingPointer() {
		t.Fatal("controller should report capturing pointer after pointer down")
	}
	if len(begins) != 1 {
		t.Fatalf("expected 1 begin, got %d", len(begins))
	}
	if begins[0] != (geometry.Point{X: 20, Y: 30}) {
		t.Fatalf("unexpected begin point: %+v", begins[0])
	}
	if beginMods[0] != events.ModifierShift {
		t.Fatalf("unexpected begin modifiers: %v", beginMods[0])
	}

	// PointerMove emits update.
	move := &eventContext{
		current: widget,
		event: events.PointerEvent{
			EventType: events.PointerMove,
			Button:    events.PointerButtonLeft,
			Position:  geometry.Point{X: 50, Y: 60},
			Modifiers: events.ModifierControl,
		},
	}
	controller.HandleEvent(move)

	if len(updates) != 1 {
		t.Fatalf("expected 1 update, got %d", len(updates))
	}
	if updates[0] != (geometry.Point{X: 50, Y: 60}) {
		t.Fatalf("unexpected update point: %+v", updates[0])
	}
	if updateMods[0] != events.ModifierControl {
		t.Fatalf("unexpected update modifiers: %v", updateMods[0])
	}

	// PointerUp ends the drag.
	up := &eventContext{
		current: widget,
		event: events.PointerEvent{
			EventType: events.PointerUp,
			Button:    events.PointerButtonLeft,
			Position:  geometry.Point{X: 80, Y: 90},
			Modifiers: events.ModifierAlt,
		},
	}
	controller.HandleEvent(up)

	if controller.Dragging() {
		t.Fatal("drag should be inactive after pointer up")
	}
	if len(ends) != 1 {
		t.Fatalf("expected 1 end, got %d", len(ends))
	}
	if ends[0] != (geometry.Point{X: 80, Y: 90}) {
		t.Fatalf("unexpected end point: %+v", ends[0])
	}
	if endMods[0] != events.ModifierAlt {
		t.Fatalf("unexpected end modifiers: %v", endMods[0])
	}
}

func TestDragEventControllerIgnoresOtherButtons(t *testing.T) {
	controller := NewDragEventController()
	begins := 0
	controller.ConnectBegin(func(_ EventContext, _ DragInfo) {
		begins++
	})

	controller.HandleEvent(&eventContext{
		event: events.PointerEvent{
			EventType: events.PointerDown,
			Button:    events.PointerButtonRight,
		},
	})

	if controller.Dragging() || begins != 0 {
		t.Fatal("right button should not start a left-button drag")
	}
}

func TestDragEventControllerIgnoresCrossing(t *testing.T) {
	controller := NewDragEventController()

	controller.HandleEvent(&eventContext{
		event: events.PointerEvent{
			EventType: events.PointerDown,
			Button:    events.PointerButtonLeft,
		},
	})
	if !controller.Dragging() {
		t.Fatal("pointer down should start drag")
	}

	// CrossingLeave should not cancel the drag.
	controller.HandleCrossing(&crossingContext{
		crossingType: CrossingPointer,
		mode:         CrossingContains,
		direction:    CrossingLeave,
	})

	if !controller.Dragging() {
		t.Fatal("crossing leave should not cancel drag")
	}
}

func TestDragEventControllerReset(t *testing.T) {
	controller := NewDragEventController()

	controller.HandleEvent(&eventContext{
		event: events.PointerEvent{
			EventType: events.PointerDown,
			Button:    events.PointerButtonLeft,
		},
	})
	if !controller.Dragging() {
		t.Fatal("pointer down should start drag")
	}

	controller.Reset()

	if controller.Dragging() {
		t.Fatal("reset should clear dragging state")
	}
}

func TestDragEventControllerDefaultsToBubblePhase(t *testing.T) {
	controller := NewDragEventController()
	if controller.Phase() != PhaseBubble {
		t.Fatalf("unexpected default phase: %v", controller.Phase())
	}

	controller.SetPhase(PhaseTarget)
	if controller.Phase() != PhaseTarget {
		t.Fatalf("unexpected phase: %v", controller.Phase())
	}
}

func TestDragEventControllerSetButtonResets(t *testing.T) {
	controller := NewDragEventController()

	controller.HandleEvent(&eventContext{
		event: events.PointerEvent{
			EventType: events.PointerDown,
			Button:    events.PointerButtonLeft,
		},
	})
	if !controller.Dragging() {
		t.Fatal("pointer down should start drag")
	}

	controller.SetButton(events.PointerButtonRight)

	if controller.Dragging() {
		t.Fatal("SetButton should reset dragging state")
	}
	if controller.Button() != events.PointerButtonRight {
		t.Fatalf("unexpected button: %v", controller.Button())
	}
}

// --- 输入信息与连续点击 ---

// 真实和模拟输入均经过窗口分发；子控件有两级偏移，不能以原始宿主坐标冒充局部坐标。
func inputInfoFixture(t *testing.T) (*window, *testWidget, func(events.PointerEvent)) {
	t.Helper()
	root, parent, child := newTestWidget(), newTestWidget(), newTestWidget()
	root.AddChild(parent)
	parent.AddChild(child)
	w := testWindowWithSurface(&window{})
	w.SetWidget(root)
	root.Arrange(geometry.Rect(0, 0, 400, 300))
	parent.Arrange(geometry.Rect(20, 30, 300, 240))
	child.Arrange(geometry.Rect(10, 15, 200, 120))
	t.Cleanup(w.Destroy)
	return w, child, func(e events.PointerEvent) {
		t.Helper()
		if err := w.DispatchEvent(e); err != nil {
			t.Fatal(err)
		}
	}
}

func TestClickInfoImmediateCountAndTerminalPhases(t *testing.T) {
	_, child, dispatch := inputInfoFixture(t)
	click := NewClickEventController()
	child.AddEventController(click)
	now := time.Unix(100, 0)
	click.now = func() time.Time { return now }
	var phases []string
	var presses, releases, completions []ClickInfo
	click.ConnectPressedChanged(func(pressed bool) {
		if pressed {
			phases = append(phases, "state-on")
		} else {
			phases = append(phases, "state-off")
		}
	})
	click.ConnectPressed(func(ctx EventContext, info ClickInfo) {
		phases = append(phases, "press")
		presses = append(presses, info)
		if p, ok := ctx.Position(); !ok || p != info.Position {
			t.Fatal("按下信息不在当前控件坐标中")
		}
	})
	click.ConnectReleased(func(_ EventContext, info ClickInfo) {
		phases = append(phases, "release")
		releases = append(releases, info)
	})
	click.ConnectClicked(func(_ EventContext, info ClickInfo) {
		phases = append(phases, "click")
		completions = append(completions, info)
	})
	for count := 1; count <= 4; count++ {
		dispatch(events.PointerEvent{EventType: events.PointerDown, Position: geometry.Point{X: 35, Y: 51}, Button: events.PointerButtonLeft, Buttons: events.PointerButtonLeftDown, Modifiers: events.ModifierShift})
		want := ClickInfo{Position: geometry.Point{X: 5, Y: 6}, Button: events.PointerButtonLeft, Buttons: events.PointerButtonLeftDown, Modifiers: events.ModifierShift, Count: count}
		if len(presses) != count || presses[count-1] != want || len(completions) != count-1 {
			t.Fatalf("按下阶段次数/时机不正确：%+v %+v", presses, completions)
		}
		dispatch(events.PointerEvent{EventType: events.PointerUp, Position: geometry.Point{X: 37, Y: 53}, Button: events.PointerButtonLeft, Modifiers: events.ModifierControl})
		want.Position, want.Buttons, want.Modifiers = geometry.Point{X: 7, Y: 8}, 0, events.ModifierControl
		if len(releases) != count || len(completions) != count || releases[count-1] != want || completions[count-1] != want {
			t.Fatalf("释放/完成没有沿用次数或没有使用当前输入：%+v %+v", releases, completions)
		}
		now = now.Add(100 * time.Millisecond)
	}
	want := []string{"state-on", "press", "state-off", "release", "click"}
	for i := 0; i < 4; i++ {
		if !reflect.DeepEqual(phases[i*5:i*5+5], want) {
			t.Fatal(phases)
		}
	}
}

func TestClickReleasedOutsideIsNotCanceledOrClicked(t *testing.T) {
	_, child, dispatch := inputInfoFixture(t)
	c := NewClickEventController()
	child.AddEventController(c)
	released, canceled, clicked := 0, 0, 0
	c.ConnectReleased(func(_ EventContext, info ClickInfo) {
		released++
		if info.Position.X != 270 {
			t.Fatal(info)
		}
	})
	c.ConnectCanceled(func(GestureCancelReason) { canceled++ })
	c.ConnectClicked(func(EventContext, ClickInfo) { clicked++ })
	dispatch(events.PointerEvent{EventType: events.PointerDown, Button: events.PointerButtonLeft, Position: geometry.Point{X: 35, Y: 51}})
	dispatch(events.PointerEvent{EventType: events.PointerMove, Position: geometry.Point{X: 300, Y: 51}, Buttons: events.PointerButtonLeftDown})
	dispatch(events.PointerEvent{EventType: events.PointerUp, Button: events.PointerButtonLeft, Position: geometry.Point{X: 300, Y: 51}})
	if released != 1 || canceled != 0 || clicked != 0 || c.Pressed() {
		t.Fatalf("移出释放混淆了完成与取消：%d/%d/%d", released, canceled, clicked)
	}
}

func TestClickResetDuringPressStopsOldCallbacks(t *testing.T) {
	_, child, dispatch := inputInfoFixture(t)
	c := NewClickEventController()
	child.AddEventController(c)
	later, released, clicked, canceled := 0, 0, 0, 0
	c.ConnectPressed(func(EventContext, ClickInfo) { c.Reset() })
	c.ConnectPressed(func(EventContext, ClickInfo) { later++ })
	c.ConnectReleased(func(EventContext, ClickInfo) { released++ })
	c.ConnectClicked(func(EventContext, ClickInfo) { clicked++ })
	c.ConnectCanceled(func(reason GestureCancelReason) {
		canceled++
		if reason != GestureInterrupted {
			t.Fatal(reason)
		}
	})
	for _, kind := range []events.EventType{events.PointerDown, events.PointerUp} {
		dispatch(events.PointerEvent{EventType: kind, Button: events.PointerButtonLeft, Position: geometry.Point{X: 35, Y: 51}})
	}
	if later != 0 || released != 0 || clicked != 0 || canceled != 1 || c.Pressed() {
		t.Fatalf("Reset 后继续旧输入通知：%d/%d/%d/%d", later, released, clicked, canceled)
	}
}

func TestClickResetDuringReleaseDoesNotInventCancel(t *testing.T) {
	_, child, dispatch := inputInfoFixture(t)
	c := NewClickEventController()
	child.AddEventController(c)
	later, clicked, canceled := 0, 0, 0
	c.ConnectReleased(func(EventContext, ClickInfo) { c.Reset() })
	c.ConnectReleased(func(EventContext, ClickInfo) { later++ })
	c.ConnectClicked(func(EventContext, ClickInfo) { clicked++ })
	c.ConnectCanceled(func(GestureCancelReason) { canceled++ })
	for _, kind := range []events.EventType{events.PointerDown, events.PointerUp} {
		dispatch(events.PointerEvent{EventType: kind, Button: events.PointerButtonLeft, Position: geometry.Point{X: 35, Y: 51}})
	}
	if later != 0 || clicked != 0 || canceled != 0 {
		t.Fatalf("已释放的输入重复终止或继续激活：%d/%d/%d", later, clicked, canceled)
	}
}

func TestThirdPressCanContinueAsDrag(t *testing.T) {
	_, child, dispatch := inputInfoFixture(t)
	click, drag := NewClickEventController(), NewDragEventController()
	drag.SetThreshold(4)
	child.AddEventController(click)
	child.AddEventController(drag)
	now := time.Unix(100, 0)
	click.now = func() time.Time { return now }
	unit, completed, canceled, updates, ends := 0, 0, 0, 0, 0
	click.ConnectPressed(func(_ EventContext, info ClickInfo) { unit = info.Count })
	click.ConnectClicked(func(EventContext, ClickInfo) { completed++ })
	click.ConnectCanceled(func(reason GestureCancelReason) {
		canceled++
		if reason != GestureLost {
			t.Fatal(reason)
		}
	})
	drag.ConnectBegin(func(_ EventContext, info DragInfo) {
		if unit != 3 || info.Position != (geometry.Point{X: 5, Y: 6}) || info.Modifiers != events.ModifierShift {
			t.Fatal(unit, info)
		}
	})
	drag.ConnectUpdate(func(_ EventContext, info DragInfo) {
		updates++
		if unit != 3 || info.Position != (geometry.Point{X: 25, Y: 6}) || info.Modifiers != events.ModifierAlt {
			t.Fatal(unit, info)
		}
	})
	drag.ConnectEnd(func(_ EventContext, info DragInfo) {
		ends++
		if info.Modifiers != events.ModifierControl {
			t.Fatal(info)
		}
	})
	for i := 0; i < 3; i++ {
		dispatch(events.PointerEvent{EventType: events.PointerDown, Position: geometry.Point{X: 35, Y: 51}, Button: events.PointerButtonLeft, Buttons: events.PointerButtonLeftDown, Modifiers: events.ModifierShift})
		if unit != i+1 || completed != i {
			t.Fatal("必须在释放之前取得本次按下次数", unit, completed)
		}
		if i < 2 {
			dispatch(events.PointerEvent{EventType: events.PointerUp, Position: geometry.Point{X: 35, Y: 51}, Button: events.PointerButtonLeft})
			now = now.Add(100 * time.Millisecond)
		}
	}
	dispatch(events.PointerEvent{EventType: events.PointerMove, Position: geometry.Point{X: 55, Y: 51}, Buttons: events.PointerButtonLeftDown, Modifiers: events.ModifierAlt})
	dispatch(events.PointerEvent{EventType: events.PointerUp, Position: geometry.Point{X: 55, Y: 51}, Button: events.PointerButtonLeft, Modifiers: events.ModifierControl})
	if completed != 2 || canceled != 1 || updates != 1 || ends != 1 || drag.Dragging() {
		t.Fatalf("三击拖选丢失阶段或生成了点击：%d/%d/%d/%d", completed, canceled, updates, ends)
	}
}

func TestTypedMotionWheelAndContextMenu(t *testing.T) {
	w, child, dispatch := inputInfoFixture(t)
	motion, wheel, menu := NewMotionEventController(), NewWheelEventController(), NewContextMenuEventController()
	menu.goos = "linux"
	child.SetFocusable(true)
	child.AddEventController(motion)
	child.AddEventController(wheel)
	child.AddEventController(menu)
	var m MotionInfo
	var scroll WheelInfo
	var requests []ContextMenuInfo
	motion.ConnectMotion(func(_ EventContext, info MotionInfo) { m = info })
	wheel.ConnectScroll(func(_ EventContext, info WheelInfo) { scroll = info })
	menu.ConnectRequest(func(ctx EventContext, info ContextMenuInfo) { requests = append(requests, info); ctx.StopPropagation() })
	point := geometry.Point{X: 35, Y: 51}
	local := geometry.Point{X: 5, Y: 6}
	dispatch(events.PointerEvent{EventType: events.PointerMove, Position: point, Buttons: events.PointerButtonLeftDown, Modifiers: events.ModifierAlt})
	if m.Position != local || m.Buttons != events.PointerButtonLeftDown || m.Modifiers != events.ModifierAlt {
		t.Fatal(m)
	}
	if err := w.DispatchEvent(events.WheelEvent{Position: point, DeltaX: 2, DeltaY: 3, Mode: events.WheelDeltaLine, Buttons: events.PointerButtonRightDown, Modifiers: events.ModifierControl}); err != nil {
		t.Fatal(err)
	}
	if scroll != (WheelInfo{Position: local, DeltaX: 2, DeltaY: 3, Mode: events.WheelDeltaLine, Buttons: events.PointerButtonRightDown, Modifiers: events.ModifierControl}) {
		t.Fatal(scroll)
	}
	dispatch(events.PointerEvent{EventType: events.PointerDown, Position: point, Button: events.PointerButtonRight, Modifiers: events.ModifierShift})
	w.SetFocusedWidget(child)
	if err := w.DispatchEvent(events.KeyEvent{EventType: events.KeyDown, Key: events.KeyF10, Modifiers: events.ModifierShift}); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 2 || requests[0] != (ContextMenuInfo{Position: local, HasPosition: true, Modifiers: events.ModifierShift}) || requests[1] != (ContextMenuInfo{Modifiers: events.ModifierShift}) {
		t.Fatal(requests)
	}
}

func TestClickSequenceTimeDistanceAndButtonBoundaries(t *testing.T) {
	t0 := time.Unix(100, 0)
	for _, tc := range []struct {
		name   string
		dt     time.Duration
		point  geometry.Point
		button events.PointerButton
		want   int
	}{
		{"边界内", 500 * time.Millisecond, geometry.Point{X: 4}, events.PointerButtonLeft, 2},
		{"超时", 501 * time.Millisecond, geometry.Point{}, events.PointerButtonLeft, 1},
		{"回退", -time.Millisecond, geometry.Point{}, events.PointerButtonLeft, 1},
		{"超距", time.Millisecond, geometry.Point{X: 5}, events.PointerButtonLeft, 1},
		{"次键", time.Millisecond, geometry.Point{}, events.PointerButtonRight, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var s clickSequence
			if s.press(t0, geometry.Point{}, events.PointerButtonLeft) != 1 {
				t.Fatal("首次不是1")
			}
			if got := s.press(t0.Add(tc.dt), tc.point, tc.button); got != tc.want {
				t.Fatal(got, tc.want)
			}
			s.reset()
			if s.press(t0, geometry.Point{}, events.PointerButtonLeft) != 1 {
				t.Fatal("复位没有清空序列")
			}
		})
	}
}

func TestInputControllerButtonChangePreservesLaterCallbackChoice(t *testing.T) {
	for _, drag := range []bool{false, true} {
		t.Run(map[bool]string{false: "Click", true: "Drag"}[drag], func(t *testing.T) {
			_, child, dispatch := inputInfoFixture(t)
			var set func(events.PointerButton)
			var get func() events.PointerButton
			if drag {
				c := NewDragEventController()
				child.AddEventController(c)
				set, get = c.SetButton, c.Button
				c.ConnectCanceled(func(GestureCancelReason) { c.SetButton(events.PointerButtonMiddle) })
			} else {
				c := NewClickEventController()
				child.AddEventController(c)
				set, get = c.SetButton, c.Button
				c.ConnectCanceled(func(GestureCancelReason) { c.SetButton(events.PointerButtonMiddle) })
			}
			dispatch(events.PointerEvent{EventType: events.PointerDown, Position: geometry.Point{X: 35, Y: 51}, Button: events.PointerButtonLeft})
			set(events.PointerButtonRight)
			if get() != events.PointerButtonMiddle {
				t.Fatal("较早的 setter 覆盖了取消回调里较晚的选择", get())
			}
		})
	}
}

// --- 上下文菜单手势 ---

// Platform classification coverage moved here from widgets/tab_bar_test.go:
// TreeView, TabBar and editors now share this interpreter.
func TestContextMenuPointer(t *testing.T) {
	for _, goos := range []string{"linux", "windows", "darwin"} {
		if !contextMenuPointer(events.PointerEvent{Button: events.PointerButtonRight}, goos) {
			t.Fatal(goos)
		}
		if got := contextMenuPointer(events.PointerEvent{Button: events.PointerButtonLeft, Modifiers: events.ModifierControl}, goos); got != (goos == "darwin") {
			t.Fatal(goos, got)
		}
		if contextMenuPointer(events.PointerEvent{Button: events.PointerButtonLeft}, goos) {
			t.Fatal(goos)
		}
	}
}

func TestContextMenuTimingAndCancellation(t *testing.T) {
	for _, goos := range []string{"linux", "windows", "darwin"} {
		t.Run(goos, func(t *testing.T) {
			c := NewContextMenuEventController()
			c.goos = goos
			calls := 0
			c.ConnectRequest(func(_ EventContext, _ ContextMenuInfo) {
				calls++
			})
			e := events.PointerEvent{EventType: events.PointerDown, Button: events.PointerButtonRight}
			c.HandleEvent(&eventContext{event: e})
			want := 1
			if goos == "windows" {
				want = 0
			}
			if calls != want {
				t.Fatalf("press calls=%d want=%d", calls, want)
			}
			e.EventType = events.PointerUp
			c.HandleEvent(&eventContext{event: e})
			if calls != 1 {
				t.Fatalf("release calls=%d", calls)
			}
			c.HandleEvent(&eventContext{event: e})
			if calls != 1 {
				t.Fatal("unmatched release requested a menu")
			}
		})
	}
	c := NewContextMenuEventController()
	c.goos = "windows"
	calls := 0
	c.ConnectRequest(func(_ EventContext, _ ContextMenuInfo) {
		calls++
	})
	for _, cancel := range []func(){c.Reset, func() { c.HandleCrossing(&crossingContext{direction: CrossingLeave}) }, func() {
		c.HandleEvent(&eventContext{event: events.PointerEvent{EventType: events.PointerMove, Position: geometry.Point{X: 100}}})
	}} {
		c.HandleEvent(&eventContext{event: events.PointerEvent{EventType: events.PointerDown, Button: events.PointerButtonRight}})
		cancel()
		c.HandleEvent(&eventContext{event: events.PointerEvent{EventType: events.PointerUp, Button: events.PointerButtonRight}})
	}
	if calls != 0 {
		t.Fatal("canceled sequence requested a menu")
	}
}

func TestContextMenuBubblesAndKeyboardHasNoPosition(t *testing.T) {
	root, child := newTestWidget(), newTestWidget()
	root.Arrange(geometry.Rect(0, 0, 100, 100))
	child.Arrange(geometry.Rect(10, 20, 40, 40))
	root.AddChild(child)
	child.SetFocusable(true)
	parent, local := NewContextMenuEventController(), NewContextMenuEventController()
	parent.goos, local.goos = "linux", "linux"
	root.AddEventController(parent)
	child.AddEventController(local)
	parentCalls, localCalls := 0, 0
	consume := false
	local.ConnectRequest(func(ctx EventContext, _ ContextMenuInfo) {
		localCalls++
		if p, ok := ctx.Position(); ok && p != (geometry.Point{X: 5, Y: 7}) {
			t.Fatal(p)
		}
		if consume {
			ctx.StopPropagation()
		}
	})
	parent.ConnectRequest(func(_ EventContext, _ ContextMenuInfo) {
		parentCalls++
	})
	w := testWindowWithSurface(&window{})
	w.SetWidget(root)
	e := events.PointerEvent{EventType: events.PointerDown, Button: events.PointerButtonRight, Position: geometry.Point{X: 15, Y: 27}}
	_ = w.DispatchEvent(e)
	consume = true
	_ = w.DispatchEvent(e)
	if localCalls != 2 || parentCalls != 1 {
		t.Fatal(localCalls, parentCalls)
	}
	w.SetFocusedWidget(child)
	local.ConnectRequest(func(ctx EventContext, _ ContextMenuInfo) {
		if _, ok := ctx.Position(); ok {
			t.Fatal("keyboard request has a position")
		}
	})
	k := events.KeyEvent{EventType: events.KeyDown, Key: events.KeyF10, Modifiers: events.ModifierShift}
	_ = w.DispatchEvent(k)
	k.Repeat = true
	_ = w.DispatchEvent(k)
	if localCalls != 3 || parentCalls != 1 {
		t.Fatal(localCalls, parentCalls)
	}
}

// --- 点击与拖动的手势竞争 ---

func TestGestureThresholdMoveDeliveredAfterBegin(t *testing.T) {
	root := newTestWidget()
	root.Arrange(geometry.Rect(0, 0, 100, 100))
	win := testWindowWithSurface(&window{})
	win.SetWidget(root)
	drag := NewDragEventController()
	drag.SetThreshold(4)
	root.AddEventController(drag)
	var points []geometry.Point
	drag.ConnectBegin(func(_ EventContext, inputInfo DragInfo) {
		p := inputInfo.Position
		points = append(points, p)
	})
	drag.ConnectUpdate(func(_ EventContext, inputInfo DragInfo) {
		p := inputInfo.Position
		points = append(points, p)
	})
	start, far := geometry.Point{X: 10, Y: 10}, geometry.Point{X: 200, Y: 150}
	_ = win.DispatchEvent(events.PointerEvent{EventType: events.PointerDown, Button: events.PointerButtonLeft,
		Buttons: events.PointerButtonLeftDown, Position: start})
	_ = win.DispatchEvent(events.PointerEvent{EventType: events.PointerMove, Buttons: events.PointerButtonLeftDown, Position: far})
	if len(points) != 2 || points[0] != start || points[1] != far {
		t.Fatalf("threshold crossing lost its position: %v", points)
	}
}

func TestGestureClickAndParentDrag(t *testing.T) {
	for _, drag := range []bool{false, true} {
		root, child := newTestWidget(), newTestWidget()
		root.Arrange(geometry.Rect(0, 0, 100, 100))
		child.Arrange(geometry.Rect(10, 10, 40, 40))
		root.AddChild(child)
		click := NewClickEventController()
		child.AddEventController(click)
		parentDrag := NewDragEventController()
		parentDrag.SetThreshold(4)
		root.AddEventController(parentDrag)
		clicks, begins, ends := 0, 0, 0
		click.ConnectClicked(func(_ EventContext, _ ClickInfo) {
			clicks++
		})
		parentDrag.ConnectBegin(func(_ EventContext, _ DragInfo) {
			begins++
		})
		parentDrag.ConnectEnd(func(_ EventContext, _ DragInfo) {
			ends++
		})
		win := testWindowWithSurface(&window{surfaceBase: surfaceBase{root: root}})
		point := geometry.Point{X: 20, Y: 20}
		_ = win.DispatchEvent(events.PointerEvent{EventType: events.PointerDown, Button: events.PointerButtonLeft, Position: point})
		if !click.Pressed() || begins != 0 {
			t.Fatal("press should remain undecided")
		}
		if drag {
			point.X += 8
			_ = win.DispatchEvent(events.PointerEvent{EventType: events.PointerMove, Buttons: events.PointerButtonLeftDown, Position: point})
			if click.Pressed() || begins != 1 {
				t.Fatal("drag did not cancel click and begin")
			}
		}
		_ = win.DispatchEvent(events.PointerEvent{EventType: events.PointerUp, Button: events.PointerButtonLeft, Position: point})
		if drag && (clicks != 0 || begins != 1 || ends != 1) {
			t.Fatalf("drag result: clicks=%d begin=%d end=%d", clicks, begins, ends)
		}
		if !drag && (clicks != 1 || begins != 0 || ends != 0) {
			t.Fatalf("click result: clicks=%d begin=%d end=%d", clicks, begins, ends)
		}
	}
}

func TestGestureSecondClickCanBecomeDrag(t *testing.T) {
	root := newTestWidget()
	root.Arrange(geometry.Rect(0, 0, 100, 100))
	click, drag := NewClickEventController(), NewDragEventController()
	drag.SetThreshold(4)
	root.AddEventController(click)
	root.AddEventController(drag)
	now := time.Unix(100, 0)
	click.now = func() time.Time { return now }
	var counts []int
	click.ConnectClicked(func(_ EventContext, inputInfo ClickInfo) {
		count := inputInfo.Count
		counts = append(counts, count)
	})
	win := testWindowWithSurface(&window{surfaceBase: surfaceBase{root: root}})
	press := func(x float32) {
		_ = win.DispatchEvent(events.PointerEvent{EventType: events.PointerDown, Button: events.PointerButtonLeft, Position: geometry.Point{X: x, Y: 20}})
	}
	release := func(x float32) {
		_ = win.DispatchEvent(events.PointerEvent{EventType: events.PointerUp, Button: events.PointerButtonLeft, Position: geometry.Point{X: x, Y: 20}})
	}
	press(20)
	release(20)
	now = now.Add(100 * time.Millisecond)
	press(20)
	release(20)
	if len(counts) != 2 || counts[0] != 1 || counts[1] != 2 {
		t.Fatalf("click counts = %v", counts)
	}
	now = now.Add(100 * time.Millisecond)
	press(20)
	_ = win.DispatchEvent(events.PointerEvent{EventType: events.PointerMove, Position: geometry.Point{X: 30, Y: 20}, Buttons: events.PointerButtonLeftDown})
	release(30)
	if len(counts) != 2 || drag.Dragging() {
		t.Fatalf("second press did not become a finished drag: %v", counts)
	}
	now = now.Add(100 * time.Millisecond)
	press(20)
	release(20)
	if len(counts) != 3 || counts[2] != 1 {
		t.Fatalf("drag left a stale double-click candidate: %v", counts)
	}
}

func TestGestureClickStopsAfterResultCallbackInvalidatesWidget(t *testing.T) {
	root := newTestWidget()
	root.Arrange(geometry.Rect(0, 0, 40, 40))
	click := NewClickEventController()
	root.AddEventController(click)
	results, compatibility := 0, 0
	click.ConnectClicked(func(_ EventContext, _ ClickInfo) {
		results++
		root.SetVisible(false)
	})
	click.ConnectClicked(func(_ EventContext, _ ClickInfo) {
		compatibility++
	})
	win := testWindowWithSurface(&window{surfaceBase: surfaceBase{root: root}})
	point := geometry.Point{X: 10, Y: 10}
	_ = win.DispatchEvent(events.PointerEvent{EventType: events.PointerDown, Button: events.PointerButtonLeft, Position: point})
	_ = win.DispatchEvent(events.PointerEvent{EventType: events.PointerUp, Button: events.PointerButtonLeft, Position: point})
	if results != 1 || compatibility != 0 {
		t.Fatalf("invalidated widget received stale callback: result=%d compatibility=%d", results, compatibility)
	}
}

func TestGestureLostObservedButtonCancelsPress(t *testing.T) {
	root := newTestWidget()
	root.Arrange(geometry.Rect(0, 0, 40, 40))
	click := NewClickEventController()
	root.AddEventController(click)
	clicked := 0
	click.ConnectClicked(func(_ EventContext, _ ClickInfo) {
		clicked++
	})
	win := testWindowWithSurface(&window{surfaceBase: surfaceBase{root: root}})
	point := geometry.Point{X: 10, Y: 10}
	_ = win.DispatchEvent(events.PointerEvent{EventType: events.PointerDown, Button: events.PointerButtonLeft,
		Buttons: events.PointerButtonLeftDown, Position: point})
	_ = win.DispatchEvent(events.PointerEvent{EventType: events.PointerMove, Position: point})
	_ = win.DispatchEvent(events.PointerEvent{EventType: events.PointerUp, Button: events.PointerButtonLeft, Position: point})
	if click.Pressed() || clicked != 0 {
		t.Fatalf("lost release caused a click: pressed=%v clicked=%d", click.Pressed(), clicked)
	}
}

func TestGestureUnmountCancelsPressImmediately(t *testing.T) {
	root := newTestWidget()
	root.Arrange(geometry.Rect(0, 0, 40, 40))
	click := NewClickEventController()
	root.AddEventController(click)
	win := testWindowWithSurface(&window{})
	win.SetWidget(root)
	_ = win.DispatchEvent(events.PointerEvent{EventType: events.PointerDown,
		Button: events.PointerButtonLeft, Position: geometry.Point{X: 10, Y: 10}})
	if !click.Pressed() {
		t.Fatal("press was not established")
	}
	win.SetWidget(nil)
	if click.Pressed() || win.dispatcher.gesture != nil {
		t.Fatal("unmount left a live pointer sequence")
	}
}

func TestGestureSameEventUsesDepthThenRegistrationOrder(t *testing.T) {
	root, child := newTestWidget(), newTestWidget()
	root.Arrange(geometry.Rect(0, 0, 100, 100))
	child.Arrange(geometry.Rect(10, 10, 50, 50))
	root.AddChild(child)
	parent, first, second := NewDragEventController(), NewDragEventController(), NewDragEventController()
	second.SetPhase(PhaseCapture) // Delivered first, but registered after first.
	root.AddEventController(parent)
	child.AddEventController(first)
	child.AddEventController(second)
	counts := [3]int{}
	parent.ConnectBegin(func(_ EventContext, _ DragInfo) {
		counts[0]++
	})
	first.ConnectBegin(func(_ EventContext, _ DragInfo) {
		counts[1]++
	})
	second.ConnectBegin(func(_ EventContext, _ DragInfo) {
		counts[2]++
	})
	win := testWindowWithSurface(&window{surfaceBase: surfaceBase{root: root}})
	_ = win.DispatchEvent(events.PointerEvent{EventType: events.PointerDown, Button: events.PointerButtonLeft, Position: geometry.Point{X: 20, Y: 20}})
	if counts != [3]int{0, 1, 0} {
		t.Fatalf("winner = %v", counts)
	}
}

type gestureProbe struct {
	EventControllerBase
	part     *GestureParticipation
	accepted int
	canceled int
	onCancel func()
}

func (p *gestureProbe) HandleEvent(ctx EventContext) {
	if p.part = JoinGesture(ctx); p.part != nil {
		p.part.Claim()
	}
}
func (p *gestureProbe) GestureAccepted(EventContext) { p.accepted++ }
func (p *gestureProbe) GestureCanceled(GestureCancelReason) {
	p.canceled++
	if p.onCancel != nil {
		p.onCancel()
	}
}

func TestGestureWinnerInvalidatedByLoserCancellation(t *testing.T) {
	root, child := newTestWidget(), newTestWidget()
	root.Arrange(geometry.Rect(0, 0, 100, 100))
	child.Arrange(geometry.Rect(10, 10, 40, 40))
	root.AddChild(child)
	parent := &gestureProbe{EventControllerBase: NewEventControllerBase(PhaseCapture)}
	winner := &gestureProbe{EventControllerBase: NewEventControllerBase(PhaseTarget)}
	parent.onCancel = func() { child.SetVisible(false) }
	root.AddEventController(parent)
	child.AddEventController(winner)
	win := testWindowWithSurface(&window{surfaceBase: surfaceBase{root: root}})
	_ = win.DispatchEvent(events.PointerEvent{EventType: events.PointerDown, Button: events.PointerButtonLeft, Position: geometry.Point{X: 20, Y: 20}})
	if parent.accepted != 0 || parent.canceled != 1 || winner.accepted != 0 || winner.canceled != 1 {
		t.Fatalf("parent=%+v winner=%+v", parent, winner)
	}
}

// 触摸仍走正常窗口分发；ID 只标识本次接触，不模拟左键。
func touchInput(t *testing.T, win *window, id events.PointerID, kind events.EventType, x, y float32) {
	t.Helper()
	if err := win.DispatchEvent(events.PointerEvent{PointerType: events.PointerTypeTouch, ID: id, EventType: kind, Position: geometry.Point{X: x, Y: y}}); err != nil {
		t.Fatal(err)
	}
}

// 复用计时器的可控时钟与正常窗口分发，不等待真实时间。
func touchPressFixture(t *testing.T) (*timerTestQueue, *window, *testWidget, *ClickEventController, *DragEventController) {
	t.Helper()
	q := newTimerTestQueue(t)
	win, child, _ := inputInfoFixture(t)
	win.app = q.app
	click, drag := NewClickEventController(), NewDragEventController()
	click.now = func() time.Time { return q.now }
	drag.SetThreshold(8)
	child.AddEventController(click)
	child.Parent().(*testWidget).AddEventController(drag)
	return q, win, child, click, drag
}

func TestTouchPressFeedbackDeadlineAndImmediateInput(t *testing.T) {
	for _, phase := range []PropagationPhase{PhaseCapture, PhaseBubble} {
		t.Run(fmt.Sprint(phase), func(t *testing.T) {
			q, win, _, click, drag := touchPressFixture(t)
			drag.SetPhase(phase)
			var notices []string
			click.ConnectPressed(func(EventContext, ClickInfo) {
				notices = append(notices, "down")
				if click.Pressed() {
					t.Fatal("触摸真实按下提前显示竞争反馈")
				}
			})
			click.ConnectPressedChanged(func(value bool) { notices = append(notices, fmt.Sprint(value)) })
			click.ConnectReleased(func(EventContext, ClickInfo) { notices = append(notices, "up") })
			click.ConnectClicked(func(EventContext, ClickInfo) { notices = append(notices, "click") })
			touchInput(t, win, 1, events.PointerDown, 50, 60)
			if !slices.Equal(notices, []string{"down"}) || len(q.s.queue) != 1 {
				t.Fatalf("未立即报告按下或延时任务不唯一：%v tasks=%d", notices, len(q.s.queue))
			}
			q.advance(99 * time.Millisecond)
			touchInput(t, win, 1, events.PointerMove, 53, 60)
			if click.Pressed() || len(q.posts) != 0 || len(q.s.queue) != 1 {
				t.Fatal("期限前微动显示反馈或重复创建任务")
			}
			q.advance(time.Millisecond)
			q.dispatch(t)
			if !click.Pressed() || !slices.Equal(notices, []string{"down", "true"}) || len(q.s.queue) != 0 {
				t.Fatalf("原始100ms期限未显示一次反馈：%v", notices)
			}
			touchInput(t, win, 1, events.PointerUp, 53, 60)
			if !slices.Equal(notices, []string{"down", "true", "up", "click"}) || !click.Pressed() || len(win.dispatcher.touches) != 0 {
				t.Fatalf("按住后轻点通知顺序错误：%v", notices)
			}
			q.advance(64 * time.Millisecond)
			q.dispatch(t)
			if !slices.Equal(notices, []string{"down", "true", "up", "click", "false"}) || click.Pressed() {
				t.Fatal("完成反馈没有独立结束", notices)
			}
		})
	}
}

func TestTouchPressFeedbackQuickTapAndDrag(t *testing.T) {
	for _, held := range []bool{false, true} {
		for _, moved := range []bool{false, true} {
			t.Run(fmt.Sprintf("held=%v/drag=%v", held, moved), func(t *testing.T) {
				q, win, _, click, drag := touchPressFixture(t)
				var states []bool
				var counts []int
				canceled, released := 0, 0
				click.ConnectPressedChanged(func(v bool) { states = append(states, v) })
				click.ConnectClicked(func(_ EventContext, info ClickInfo) { counts = append(counts, info.Count) })
				click.ConnectCanceled(func(GestureCancelReason) { canceled++ })
				click.ConnectReleased(func(EventContext, ClickInfo) { released++ })
				touchInput(t, win, 1, events.PointerDown, 50, 60)
				if held {
					q.advance(100 * time.Millisecond)
					q.dispatch(t)
				}
				if moved {
					touchInput(t, win, 1, events.PointerMove, 50, 80)
					if click.Pressed() || !drag.Dragging() {
						t.Fatal("滚动获胜后未立即清除按压")
					}
					// 返回起点仍然不能恢复点击资格。
					touchInput(t, win, 1, events.PointerMove, 50, 60)
				}
				touchInput(t, win, 1, events.PointerUp, 50, 60)
				if moved && (held && !slices.Equal(states, []bool{true, false}) || !held && len(states) != 0) || !moved && !slices.Equal(states, []bool{true}) {
					t.Fatal("按压反馈转换错误", states)
				}
				if moved && (canceled != 1 || released != 0 || len(counts) != 0) || !moved && (canceled != 0 || released != 1 || !slices.Equal(counts, []int{1})) {
					t.Fatalf("终止通知错误：cancel=%d release=%d counts=%v", canceled, released, counts)
				}
				if len(win.dispatcher.touches) != 0 || click.active || click.released {
					t.Fatal("视觉反馈延长了输入或手势生命周期")
				}
				if !moved {
					if !click.Pressed() || len(q.s.queue) != 1 {
						t.Fatal("成功轻点缺少独立完成反馈")
					}
					q.advance(63 * time.Millisecond)
					if !click.Pressed() || len(q.posts) != 0 {
						t.Fatal("成功轻点过早清除反馈")
					}
					q.advance(time.Millisecond)
					q.dispatch(t)
					if click.Pressed() || !slices.Equal(states, []bool{true, false}) || len(q.s.queue) != 0 || len(win.dispatcher.tapFeedback) != 0 {
						t.Fatal("成功反馈结束后遗留状态或资源", states)
					}
					touchInput(t, win, 2, events.PointerDown, 50, 60)
					touchInput(t, win, 2, events.PointerUp, 50, 60)
					if !slices.Equal(counts, []int{1, 2}) {
						t.Fatal("短轻点延时破坏连续计数", counts)
					}
				} else if len(q.s.queue) != 0 || len(win.dispatcher.tapFeedback) != 0 {
					t.Fatal("拖动取消后残留反馈计时器")
				}
			})
		}
	}
}

func TestTouchTapFeedbackDurationAndImmediateClick(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		competition             bool
		hold, displayed, remain time.Duration
	}{
		{"滚动容器内短轻点", true, 20 * time.Millisecond, 0, 64 * time.Millisecond},
		{"普通按钮短轻点", false, 20 * time.Millisecond, 20 * time.Millisecond, 44 * time.Millisecond},
		{"延迟反馈后短暂停留", true, 120 * time.Millisecond, 20 * time.Millisecond, 44 * time.Millisecond},
		{"普通按钮按住", false, 200 * time.Millisecond, 200 * time.Millisecond, 0},
		{"滚动容器内按住", true, 200 * time.Millisecond, 100 * time.Millisecond, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q, win, child, click, drag := touchPressFixture(t)
			if !tc.competition {
				child.Parent().RemoveEventController(drag)
			}
			clicks, releases, cancels := 0, 0, 0
			click.ConnectClicked(func(EventContext, ClickInfo) { clicks++ })
			click.ConnectReleased(func(EventContext, ClickInfo) { releases++ })
			click.ConnectCanceled(func(GestureCancelReason) { cancels++ })
			touchInput(t, win, 1, events.PointerDown, 50, 60)
			if tc.competition && tc.hold >= 100*time.Millisecond {
				q.advance(100 * time.Millisecond)
				q.dispatch(t)
				q.advance(tc.hold - 100*time.Millisecond)
			} else {
				q.advance(tc.hold)
			}
			touchInput(t, win, 1, events.PointerUp, 50, 60)
			if clicks != 1 || releases != 1 || cancels != 0 || len(win.dispatcher.touches) != 0 || click.active || click.released {
				t.Fatal("点击未在Up内完成或反馈保持了手势所有权", clicks, releases, cancels)
			}
			if click.Pressed() != (tc.remain > 0) {
				t.Fatalf("显示%v后的完成反馈错误：pressed=%t", tc.displayed, click.Pressed())
			}
			if tc.remain > 0 {
				q.advance(tc.remain - time.Millisecond)
				if !click.Pressed() || len(q.posts) != 0 {
					t.Fatal("完成反馈未补足最短可见时间")
				}
				q.advance(time.Millisecond)
				q.dispatch(t)
			}
			if click.Pressed() || clicks != 1 || cancels != 0 || len(q.s.queue) != 0 || len(win.dispatcher.tapFeedback) != 0 {
				t.Fatal("视觉结束产生输入通知或残留任务")
			}
		})
	}
}

func TestTouchTapFeedbackLifecycleAfterGestureEnds(t *testing.T) {
	for _, action := range []string{"重置", "取消", "隐藏", "隐藏祖先", "禁用", "禁用祖先", "移除", "移除控制器", "替换根", "关闭", "模态", "失焦", "挂起"} {
		t.Run(action, func(t *testing.T) {
			q, win, child, click, _ := touchPressFixture(t)
			clicks, cancels := 0, 0
			click.ConnectClicked(func(EventContext, ClickInfo) { clicks++ })
			click.ConnectCanceled(func(GestureCancelReason) { cancels++ })
			touchInput(t, win, 1, events.PointerDown, 50, 60)
			touchInput(t, win, 1, events.PointerUp, 50, 60)
			if !click.Pressed() || clicks != 1 || len(win.dispatcher.touches) != 0 {
				t.Fatal("短轻点没有独立于手势的完成反馈")
			}
			q.advance(64 * time.Millisecond)
			switch action {
			case "重置":
				click.Reset()
			case "取消":
				click.CancelPointer()
			case "隐藏":
				child.SetVisible(false)
				child.SetVisible(true)
			case "隐藏祖先":
				child.Parent().SetVisible(false)
				child.Parent().SetVisible(true)
			case "禁用":
				child.SetEnabled(false)
			case "禁用祖先":
				child.Parent().SetEnabled(false)
			case "移除":
				parent := child.Parent().(*testWidget)
				parent.RemoveChild(child)
				parent.AddChild(child)
			case "移除控制器":
				child.RemoveEventController(click)
				child.AddEventController(click)
			case "替换根":
				win.SetWidget(newTestWidget())
			case "关闭":
				win.Destroy()
			case "模态":
				scope := newTestWidget()
				win.Widget().(*testWidget).AddChild(scope)
				NewModalScope(scope)
			case "失焦":
				if err := win.DispatchEvent(events.FocusEvent{Focused: false}); err != nil {
					t.Fatal(err)
				}
			case "挂起":
				win.suspendFrames()
			}
			if click.Pressed() || len(q.s.queue) != 0 || len(win.dispatcher.tapFeedback) != 0 {
				t.Fatal("手势已结束后生命周期变化没有同步清理反馈")
			}
			q.dispatch(t)
			if click.Pressed() || clicks != 1 || cancels != 0 {
				t.Fatal("已投递的旧反馈任务复活或补发输入通知", clicks, cancels)
			}
		})
	}
}

func TestTouchTapFeedbackNewPressAndReentry(t *testing.T) {
	t.Run("新按下撤销旧完成任务", func(t *testing.T) {
		q, win, _, click, _ := touchPressFixture(t)
		touchInput(t, win, 1, events.PointerDown, 50, 60)
		touchInput(t, win, 1, events.PointerUp, 50, 60)
		q.advance(64 * time.Millisecond)
		touchInput(t, win, 2, events.PointerDown, 50, 60)
		q.dispatch(t)
		if click.Pressed() || len(q.s.queue) != 1 || len(win.dispatcher.tapFeedback) != 0 {
			t.Fatal("旧完成反馈覆盖了新触摸的竞争等待")
		}
		q.advance(100 * time.Millisecond)
		q.dispatch(t)
		if !click.Pressed() {
			t.Fatal("旧任务清除了新接触的反馈")
		}
		touchInput(t, win, 2, events.PointerMove, 50, 80)
		if click.Pressed() || len(q.s.queue) != 0 {
			t.Fatal("新接触滚动后保留了最短反馈")
		}
	})
	t.Run("旧反馈结束回调内开始新轻点", func(t *testing.T) {
		q, win, _, click, _ := touchPressFixture(t)
		clicks, restarted := 0, false
		click.ConnectClicked(func(EventContext, ClickInfo) { clicks++ })
		click.ConnectPressedChanged(func(v bool) {
			if !v && !restarted {
				restarted = true
				touchInput(t, win, 2, events.PointerDown, 50, 60)
				touchInput(t, win, 2, events.PointerUp, 50, 60)
			}
		})
		touchInput(t, win, 1, events.PointerDown, 50, 60)
		touchInput(t, win, 1, events.PointerUp, 50, 60)
		q.advance(64 * time.Millisecond)
		q.dispatch(t)
		if clicks != 2 || !click.Pressed() || len(q.s.queue) != 1 || len(win.dispatcher.tapFeedback) != 1 {
			t.Fatal("旧反馈清理覆盖了回调中新建的完成反馈")
		}
		q.advance(64 * time.Millisecond)
		q.dispatch(t)
		if clicks != 2 || click.Pressed() || len(q.s.queue) != 0 || len(win.dispatcher.tapFeedback) != 0 {
			t.Fatal("重入的新反馈不能独立结束")
		}
	})
	for _, action := range []string{"反馈回调重置", "点击回调销毁", "点击回调禁用"} {
		t.Run(action, func(t *testing.T) {
			q, win, child, click, _ := touchPressFixture(t)
			clicks := 0
			if action == "反馈回调重置" {
				click.ConnectPressedChanged(func(v bool) {
					if v {
						click.Reset()
					}
				})
			} else {
				click.ConnectClicked(func(EventContext, ClickInfo) {
					if action == "点击回调销毁" {
						win.Destroy()
					} else {
						child.SetEnabled(false)
					}
				})
			}
			click.ConnectClicked(func(EventContext, ClickInfo) { clicks++ })
			touchInput(t, win, 1, events.PointerDown, 50, 60)
			touchInput(t, win, 1, events.PointerUp, 50, 60)
			if click.Pressed() || len(q.s.queue) != 0 || len(win.dispatcher.tapFeedback) != 0 || clicks != 0 {
				t.Fatal("回调失效后继续旧通知或留下反馈")
			}
		})
	}
}

func TestTouchTapFeedbackIndependentContacts(t *testing.T) {
	q, win, _, first, _ := touchPressFixture(t)
	sibling := newTestWidget()
	win.Widget().(*testWidget).AddChild(sibling)
	sibling.Arrange(geometry.Rect(280, 45, 80, 120))
	second := NewClickEventController()
	sibling.AddEventController(second)
	touchInput(t, win, 1, events.PointerDown, 50, 60)
	touchInput(t, win, 1, events.PointerUp, 50, 60)
	q.advance(30 * time.Millisecond)
	touchInput(t, win, 2, events.PointerDown, 300, 60)
	touchInput(t, win, 2, events.PointerUp, 300, 60)
	if !first.Pressed() || !second.Pressed() || len(q.s.queue) != 2 || len(win.dispatcher.tapFeedback) != 2 {
		t.Fatal("不同控件的已完成轻点反馈互相取消")
	}
	q.advance(34 * time.Millisecond)
	q.dispatch(t)
	if first.Pressed() || !second.Pressed() || len(win.dispatcher.tapFeedback) != 1 {
		t.Fatal("前一反馈到期覆盖了后一反馈")
	}
	q.advance(30 * time.Millisecond)
	q.dispatch(t)
	if second.Pressed() || len(q.s.queue) != 0 || len(win.dispatcher.tapFeedback) != 0 {
		t.Fatal("第二个反馈未清理")
	}
}

func TestTouchPressFeedbackWithoutCompetition(t *testing.T) {
	for _, action := range []string{"无竞争", "观察者", "竞争者退出", "调度不可用", "鼠标"} {
		t.Run(action, func(t *testing.T) {
			q, win, child, click, drag := touchPressFixture(t)
			if action == "无竞争" || action == "观察者" {
				child.Parent().RemoveEventController(drag)
			}
			if action == "观察者" {
				child.Parent().AddEventController(&touchObserver{EventControllerBase: NewEventControllerBase(PhaseBubble)})
			}
			if action == "调度不可用" {
				q.s.close()
			}
			if action == "鼠标" {
				mustDispatch := func(kind events.EventType) {
					t.Helper()
					if err := win.DispatchEvent(events.PointerEvent{EventType: kind, Button: events.PointerButtonLeft, Position: geometry.Point{X: 50, Y: 60}}); err != nil {
						t.Fatal(err)
					}
				}
				mustDispatch(events.PointerDown)
				if !click.Pressed() || len(q.s.queue) != 0 {
					t.Fatal("鼠标反馈被延迟")
				}
				mustDispatch(events.PointerUp)
				return
			}
			touchInput(t, win, 1, events.PointerDown, 50, 60)
			if action == "竞争者退出" {
				q.advance(30 * time.Millisecond)
				if click.Pressed() {
					t.Fatal("竞争尚在时提前反馈")
				}
				drag.Reset()
			}
			if !click.Pressed() || len(q.s.queue) != 0 {
				t.Fatalf("应立即反馈且不保留任务：pressed=%t tasks=%d", click.Pressed(), len(q.s.queue))
			}
		})
	}
}

func TestTouchPressFeedbackLifecycleAndPostedCancellation(t *testing.T) {
	for _, action := range []string{"原生取消", "重置", "隐藏", "禁用", "移除", "移除控制器", "替换根", "关闭", "模态", "关闭调度器"} {
		t.Run(action, func(t *testing.T) {
			q, win, child, click, _ := touchPressFixture(t)
			states, clicks := 0, 0
			click.ConnectPressedChanged(func(bool) { states++ })
			click.ConnectClicked(func(EventContext, ClickInfo) { clicks++ })
			touchInput(t, win, 1, events.PointerDown, 50, 60)
			q.advance(100 * time.Millisecond) // 到期已投递，但尚未执行。
			switch action {
			case "原生取消":
				touchInput(t, win, 1, events.PointerCancel, 50, 60)
			case "重置":
				click.Reset()
			case "隐藏":
				child.SetVisible(false)
			case "禁用":
				child.SetEnabled(false)
			case "移除":
				child.Parent().(*testWidget).RemoveChild(child)
			case "移除控制器":
				child.RemoveEventController(click)
			case "替换根":
				win.SetWidget(newTestWidget())
			case "关闭":
				win.Destroy()
			case "模态":
				scope := newTestWidget()
				win.Widget().(*testWidget).AddChild(scope)
				NewModalScope(scope)
			case "关闭调度器":
				q.s.close() // 验证应用退出时关闭调度器对已投递任务的撤销。
			}
			q.dispatch(t)
			touchInput(t, win, 1, events.PointerUp, 50, 60)
			wantClicks := 0
			if action == "关闭调度器" {
				wantClicks = 1 // 仅关闭调度器不应冒充手势取消。
			}
			if states != 0 || click.Pressed() || len(q.s.queue) != 0 || clicks != wantClicks {
				t.Fatalf("过期反馈或点击：states=%d clicks=%d tasks=%d", states, clicks, len(q.s.queue))
			}
		})
	}
}

func TestTouchPressFeedbackReentryAndNewContact(t *testing.T) {
	q, win, child, click, _ := touchPressFixture(t)
	var states []bool
	click.ConnectPressedChanged(func(v bool) { states = append(states, v) })
	touchInput(t, win, 1, events.PointerDown, 50, 60)
	q.advance(100 * time.Millisecond)
	touchInput(t, win, 1, events.PointerCancel, 50, 60)
	touchInput(t, win, 2, events.PointerDown, 50, 60)
	q.dispatch(t)
	if click.Pressed() || len(states) != 0 || len(q.s.queue) != 1 {
		t.Fatal("旧接触投递的任务污染新接触", states)
	}
	click.ConnectPressedChanged(func(v bool) {
		if v {
			child.SetVisible(false)
			child.SetVisible(true)
		}
	})
	q.advance(100 * time.Millisecond)
	q.dispatch(t)
	touchInput(t, win, 2, events.PointerUp, 50, 60)
	if !slices.Equal(states, []bool{true, false}) || click.Pressed() || len(q.s.queue) != 0 {
		t.Fatal("反馈回调解绑重挂后残留旧状态", states)
	}
}

func TestTouchPressFeedbackWaitsForNestedDispatchAndFrames(t *testing.T) {
	for _, frame := range []bool{false, true} {
		t.Run(fmt.Sprint(frame), func(t *testing.T) {
			q, win, child, click, drag := touchPressFixture(t)
			shown := 0
			click.ConnectPressedChanged(func(v bool) {
				if v {
					shown++
				}
			})
			touchInput(t, win, 1, events.PointerDown, 50, 60)
			q.advance(100 * time.Millisecond)
			observer := &touchObserver{EventControllerBase: NewEventControllerBase(PhaseCapture)}
			observer.onEvent = func(e events.PointerEvent) {
				if e.EventType == events.PointerMove {
					q.dispatch(t) // 模拟原生嵌套循环在当前Move中执行到期任务。
					if shown != 0 {
						t.Fatal("当前输入尚未裁决便显示反馈")
					}
				}
			}
			child.AddEventController(observer)
			move := events.PointerEvent{PointerType: events.PointerTypeTouch, ID: 1, EventType: events.PointerMove, Position: geometry.Point{X: 50, Y: 80}}
			var input events.Event = move
			if frame {
				input = events.PointerFrameEvent{Points: []events.PointerEvent{move}}
			}
			if err := win.DispatchEvent(input); err != nil {
				t.Fatal(err)
			}
			if shown != 0 || click.Pressed() || !drag.Dragging() {
				t.Fatal("延迟任务抢在滚动裁决前闪现")
			}
		})
	}
}

func TestTouchPressFeedbackIndependentContacts(t *testing.T) {
	q, win, _, first, _ := touchPressFixture(t)
	sibling := newTestWidget()
	win.Widget().(*testWidget).AddChild(sibling)
	sibling.Arrange(geometry.Rect(280, 45, 80, 120))
	second := NewClickEventController()
	sibling.AddEventController(second)
	drag := NewDragEventController()
	drag.SetThreshold(8)
	sibling.AddEventController(drag)
	touchInput(t, win, 1, events.PointerDown, 50, 60)
	q.advance(50 * time.Millisecond)
	touchInput(t, win, 2, events.PointerDown, 300, 60)
	if len(q.s.queue) != 2 || first.Pressed() || second.Pressed() {
		t.Fatal("独立接触未各自等待")
	}
	q.advance(50 * time.Millisecond)
	q.dispatch(t)
	if !first.Pressed() || second.Pressed() {
		t.Fatal("后一次接触错误沿用了前一次期限")
	}
	touchInput(t, win, 1, events.PointerMove, 50, 80)
	q.advance(50 * time.Millisecond)
	q.dispatch(t)
	if first.Pressed() || !second.Pressed() {
		t.Fatal("前一次接触取消了另一次的反馈")
	}
}

func TestTouchPressFeedbackAtCompleteDispatchBoundary(t *testing.T) {
	t.Run("真实按下中取消不残留任务", func(t *testing.T) {
		q, win, _, click, _ := touchPressFixture(t)
		states := 0
		click.ConnectPressedChanged(func(bool) { states++ })
		click.ConnectPressed(func(EventContext, ClickInfo) { click.Reset() })
		touchInput(t, win, 1, events.PointerDown, 50, 60)
		if click.Pressed() || states != 0 || len(q.s.queue) != 0 {
			t.Fatal("已在Down取消仍安排或显示反馈")
		}
	})
	t.Run("无竞争时等完整Down传播", func(t *testing.T) {
		q, win, child, click, drag := touchPressFixture(t)
		child.Parent().RemoveEventController(drag)
		child.Parent().AddEventController(&touchObserver{EventControllerBase: NewEventControllerBase(PhaseBubble), onEvent: func(e events.PointerEvent) {
			if e.EventType == events.PointerDown && click.Pressed() {
				t.Fatal("冒泡传播尚未结束便显示触摸反馈")
			}
		}})
		touchInput(t, win, 1, events.PointerDown, 50, 60)
		if !click.Pressed() || len(q.s.queue) != 0 {
			t.Fatal("无竞争时未在本次DispatchEvent返回前显示反馈")
		}
	})
	t.Run("反馈期限从Down开始", func(t *testing.T) {
		q, win, _, click, _ := touchPressFixture(t)
		click.ConnectPressed(func(EventContext, ClickInfo) { q.now = q.now.Add(101 * time.Millisecond) })
		touchInput(t, win, 1, events.PointerDown, 50, 60)
		if !click.Pressed() || len(q.s.queue) != 0 {
			t.Fatal("同步回调耗时错误地重启了反馈等待期")
		}
	})
	t.Run("其他输入内到期也等待分发结束", func(t *testing.T) {
		q, win, child, click, _ := touchPressFixture(t)
		win.SetFocusedWidget(child)
		keys := NewKeyEventController()
		keys.ConnectKeyDown(func(EventContext, events.KeyEvent) {
			q.dispatch(t)
			if click.Pressed() {
				t.Fatal("嵌套循环在当前键盘输入尚未结束时显示反馈")
			}
		})
		child.AddEventController(keys)
		touchInput(t, win, 1, events.PointerDown, 50, 60)
		q.advance(100 * time.Millisecond)
		if err := win.DispatchEvent(events.KeyEvent{EventType: events.KeyDown, Key: events.KeyA}); err != nil {
			t.Fatal(err)
		}
		if !click.Pressed() {
			t.Fatal("其他输入分发完成后遗失了已到期的触摸反馈")
		}
	})
	t.Run("组合帧内Down随后拖动", func(t *testing.T) {
		q, win, _, click, drag := touchPressFixture(t)
		shown := 0
		click.ConnectPressedChanged(func(v bool) {
			if v {
				shown++
			}
		})
		if err := win.DispatchEvent(events.PointerFrameEvent{Points: []events.PointerEvent{
			{PointerType: events.PointerTypeTouch, ID: 1, EventType: events.PointerDown, Position: geometry.Point{X: 50, Y: 60}},
			{PointerType: events.PointerTypeTouch, ID: 1, EventType: events.PointerMove, Position: geometry.Point{X: 50, Y: 80}},
		}}); err != nil {
			t.Fatal(err)
		}
		if shown != 0 || click.Pressed() || !drag.Dragging() || len(q.s.queue) != 0 {
			t.Fatal("组合帧裁决前闪现反馈或产生无效计时器")
		}
	})
	t.Run("同次Down的认领优先于反馈", func(t *testing.T) {
		q, win, _, click, drag := touchPressFixture(t)
		drag.SetThreshold(0)
		shown := 0
		click.ConnectPressedChanged(func(v bool) {
			if v {
				shown++
			}
		})
		touchInput(t, win, 1, events.PointerDown, 50, 60)
		if shown != 0 || click.Pressed() || !drag.Dragging() || len(q.s.queue) != 0 {
			t.Fatal("Down已被拖动认领仍显示点击反馈")
		}
	})
	t.Run("反馈回调销毁后跳过其他候选", func(t *testing.T) {
		q, win, child, click, _ := touchPressFixture(t)
		second := NewClickEventController()
		child.AddEventController(second)
		secondShown := 0
		second.ConnectPressedChanged(func(v bool) {
			if v {
				secondShown++
			}
		})
		click.ConnectPressedChanged(func(v bool) {
			if v {
				win.Destroy()
			}
		})
		touchInput(t, win, 1, events.PointerDown, 50, 60)
		if len(q.s.queue) != 1 {
			t.Fatal("同一接触的多个点击候选重复创建任务")
		}
		q.advance(100 * time.Millisecond)
		q.dispatch(t)
		if secondShown != 0 || click.Pressed() || second.Pressed() || len(q.s.queue) != 0 {
			t.Fatal("反馈回调销毁宿主后仍访问旧候选")
		}
	})
}

func TestTouchClickRoutingCountAndMouseIsolation(t *testing.T) {
	win, child, dispatch := inputInfoFixture(t)
	child.SetFocusable(true)
	click, motion := NewClickEventController(), NewMotionEventController()
	child.AddEventController(click)
	child.AddEventController(motion)
	var presses, clicked []ClickInfo
	click.ConnectPressed(func(_ EventContext, i ClickInfo) { presses = append(presses, i) })
	click.ConnectClicked(func(_ EventContext, i ClickInfo) {
		clicked = append(clicked, i)
		if win.FocusedWidget() != child {
			t.Fatal("轻点动作执行前没有聚焦")
		}
	})
	dispatch(events.PointerEvent{EventType: events.PointerMove, Position: geometry.Point{X: 220, Y: 160}})
	touchInput(t, win, 1, events.PointerDown, 50, 60)
	if !click.Pressed() || win.FocusedWidget() != nil || len(presses) != 1 || presses[0].Position != (geometry.Point{X: 20, Y: 15}) || presses[0].Button != events.PointerButtonNone || presses[0].ID != 1 {
		t.Fatalf("触摸按下信息或聚焦时机错误：%+v", presses)
	}
	// 鼠标离开不能改变正在进行的触摸按压。
	dispatch(events.PointerEvent{EventType: events.PointerLeave})
	if !click.Pressed() {
		t.Fatal("鼠标 crossing 撤销了手指按压")
	}
	dispatch(events.PointerEvent{EventType: events.PointerMove, Position: geometry.Point{X: 220, Y: 160}})
	touchInput(t, win, 1, events.PointerMove, 53, 60)
	touchInput(t, win, 1, events.PointerUp, 53, 60)
	touchInput(t, win, 2, events.PointerDown, 53, 60)
	touchInput(t, win, 2, events.PointerUp, 53, 60)
	if len(clicked) != 2 || clicked[0].Count != 1 || clicked[1].Count != 2 || clicked[1].ID != 2 || clicked[0].PointerType != PointerTypeTouch {
		t.Fatalf("触摸连续点按或 ID 错误：%+v", clicked)
	}
	if win.dispatcher.pointerEvent.Position != (geometry.Point{X: 220, Y: 160}) || !motion.Hover() {
		t.Fatal("触摸覆盖了鼠标位置或 hover")
	}
	dispatch(events.PointerEvent{EventType: events.PointerDown, Position: geometry.Point{X: 53, Y: 60}, Button: events.PointerButtonLeft})
	dispatch(events.PointerEvent{EventType: events.PointerUp, Position: geometry.Point{X: 53, Y: 60}, Button: events.PointerButtonLeft})
	if len(clicked) != 3 || clicked[2].Count != 1 || clicked[2].PointerType != PointerTypeMouse {
		t.Fatal("鼠标和触摸混算连续点击")
	}
}

func TestTouchControllerAdmissionAndIndependentContacts(t *testing.T) {
	win, left, _ := inputInfoFixture(t)
	right := newTestWidget()
	left.Parent().(*testWidget).AddChild(right)
	right.Arrange(geometry.Rect(220, 0, 50, 50))
	a, b := NewClickEventController(), NewClickEventController()
	left.AddEventController(a)
	right.AddEventController(b)
	var ids []PointerID
	presses, cancels := 0, 0
	a.ConnectPressed(func(_ EventContext, _ ClickInfo) { presses++ })
	a.ConnectClicked(func(_ EventContext, i ClickInfo) { ids = append(ids, i.ID) })
	a.ConnectCanceled(func(GestureCancelReason) { cancels++ })
	touchInput(t, win, 1, events.PointerDown, 50, 60)
	touchInput(t, win, 2, events.PointerDown, 50, 60)
	if presses != 1 || !a.Pressed() {
		t.Fatal("第二根手指覆盖了忙碌控制器")
	}
	// 同一控制器也不允许鼠标覆盖触摸。
	_ = win.DispatchEvent(events.PointerEvent{EventType: events.PointerDown, Button: events.PointerButtonLeft, Position: geometry.Point{X: 50, Y: 60}})
	_ = win.DispatchEvent(events.PointerEvent{EventType: events.PointerUp, Button: events.PointerButtonLeft, Position: geometry.Point{X: 50, Y: 60}})
	touchInput(t, win, 1, events.PointerUp, 50, 60)
	touchInput(t, win, 2, events.PointerMove, 51, 60)
	touchInput(t, win, 2, events.PointerUp, 51, 60)
	if !slices.Equal(ids, []PointerID{1}) || presses != 1 || cancels != 0 {
		t.Fatalf("接管了已按住的第二触点或鼠标：%v %d %d", ids, presses, cancels)
	}
	touchInput(t, win, 3, events.PointerDown, 50, 60)
	touchInput(t, win, 4, events.PointerDown, 250, 40)
	if !a.Pressed() || !b.Pressed() {
		t.Fatal("独立控件不能同时按压")
	}
	touchInput(t, win, 3, events.PointerCancel, 50, 60)
	if a.Pressed() || !b.Pressed() || cancels != 1 {
		t.Fatal("取消污染了其他触点")
	}
	touchInput(t, win, 3, events.PointerCancel, 50, 60)
	touchInput(t, win, 4, events.PointerUp, 250, 40)
	if b.Pressed() || cancels != 1 || len(win.dispatcher.touches) != 0 {
		t.Fatal("重复结束或残留路由")
	}
}

func TestTouchClickSlopAndTerminalNotifications(t *testing.T) {
	for _, tc := range []struct {
		name                               string
		move, up                           float32
		cancel                             bool
		wantClick, wantRelease, wantCancel int
	}{
		{"容差边界", 8, 8, false, 1, 1, 0}, {"越界后返回", 9, 0, false, 0, 0, 1}, {"只有远处抬起", 0, 20, false, 0, 1, 0}, {"原生取消", 0, 0, true, 0, 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			win, child, _ := inputInfoFixture(t)
			click := NewClickEventController()
			child.AddEventController(click)
			clicks, releases, cancels := 0, 0, 0
			click.ConnectClicked(func(EventContext, ClickInfo) { clicks++ })
			click.ConnectReleased(func(EventContext, ClickInfo) { releases++ })
			click.ConnectCanceled(func(GestureCancelReason) { cancels++ })
			touchInput(t, win, 1, events.PointerDown, 50, 60)
			if tc.move != 0 {
				touchInput(t, win, 1, events.PointerMove, 50+tc.move, 60)
			}
			if tc.cancel {
				touchInput(t, win, 1, events.PointerCancel, 50, 60)
			}
			touchInput(t, win, 1, events.PointerUp, 50+tc.up, 60)
			if clicks != tc.wantClick || releases != tc.wantRelease || cancels != tc.wantCancel || click.Pressed() {
				t.Fatalf("终止通知：click=%d release=%d cancel=%d", clicks, releases, cancels)
			}
		})
	}
}

type touchObserver struct {
	EventControllerBase
	events  []events.PointerEvent
	onEvent func(events.PointerEvent)
}

func (o *touchObserver) HandleEvent(ctx EventContext) {
	if e, ok := ctx.Event().(events.PointerEvent); ok {
		o.events = append(o.events, e)
		if o.onEvent != nil {
			o.onEvent(e)
		}
	}
}

func TestTouchRawRouteCancellationAndReentry(t *testing.T) {
	win, child, _ := inputInfoFixture(t)
	observer := &touchObserver{EventControllerBase: NewEventControllerBase(PhaseBubble)}
	child.AddEventController(observer)
	touchInput(t, win, 1, events.PointerDown, 50, 60)
	touchInput(t, win, 1, events.PointerMove, 380, 280)
	if len(observer.events) != 2 {
		t.Fatal("没有手势参与者时丢失连续路由")
	}
	observer.onEvent = func(e events.PointerEvent) {
		if e.EventType == events.PointerCancel {
			child.RemoveEventController(observer)
			touchInput(t, win, 2, events.PointerDown, 50, 60)
		}
	}
	win.cancelInput(GestureInterrupted)
	if len(observer.events) != 3 || observer.events[2].EventType != events.PointerCancel || win.dispatcher.touches[2] == nil {
		t.Fatal("取消遗漏、重复或删除了回调中新建的路由")
	}
	touchInput(t, win, 1, events.PointerUp, 50, 60)
	if win.dispatcher.touches[2] == nil {
		t.Fatal("迟到 Up 改变新路由")
	}
	touchInput(t, win, 2, events.PointerUp, 50, 60)
}

func TestTouchDragIdentityAndCancellation(t *testing.T) {
	for _, threshold := range []float32{0, 4} {
		t.Run(fmt.Sprint(threshold), func(t *testing.T) {
			win, child, _ := inputInfoFixture(t)
			drag := NewDragEventController()
			drag.SetThreshold(threshold)
			child.AddEventController(drag)
			var begin, update, end []DragInfo
			canceled := 0
			drag.ConnectBegin(func(_ EventContext, i DragInfo) { begin = append(begin, i) })
			drag.ConnectUpdate(func(_ EventContext, i DragInfo) { update = append(update, i) })
			drag.ConnectEnd(func(_ EventContext, i DragInfo) { end = append(end, i) })
			drag.ConnectCanceled(func(GestureCancelReason) { canceled++ })
			touchInput(t, win, 1, events.PointerDown, 50, 60)
			if (len(begin) > 0) != (threshold == 0) {
				t.Fatal("触摸改变了显式拖动阈值")
			}
			touchInput(t, win, 1, events.PointerMove, 56, 60)
			touchInput(t, win, 1, events.PointerUp, 56, 60)
			if len(begin) != 1 || len(update) != 1 || len(end) != 1 || begin[0].Position != (geometry.Point{X: 20, Y: 15}) || begin[0].ID != 1 || begin[0].Button != events.PointerButtonNone || end[0].PointerType != PointerTypeTouch {
				t.Fatalf("拖动信息：%+v %+v %+v", begin, update, end)
			}
			touchInput(t, win, 2, events.PointerDown, 50, 60)
			touchInput(t, win, 2, events.PointerMove, 56, 60)
			touchInput(t, win, 2, events.PointerCancel, 56, 60)
			if canceled != 1 || len(end) != 1 || drag.Dragging() {
				t.Fatal("取消伪造正常拖动结束")
			}
		})
	}
}

func TestTouchLifecycleAndRawTerminalPropagation(t *testing.T) {
	for _, action := range []string{"隐藏", "禁用", "移除", "关闭", "模态"} {
		t.Run(action, func(t *testing.T) {
			win, child, _ := inputInfoFixture(t)
			click := NewClickEventController()
			child.AddEventController(click)
			calls, cancels := 0, 0
			click.ConnectClicked(func(EventContext, ClickInfo) { calls++ })
			click.ConnectCanceled(func(GestureCancelReason) { cancels++ })
			touchInput(t, win, 1, events.PointerDown, 50, 60)
			switch action {
			case "隐藏":
				child.SetVisible(false)
			case "禁用":
				child.SetEnabled(false)
			case "移除":
				child.Parent().(*testWidget).RemoveChild(child)
			case "关闭":
				win.Destroy()
			case "模态":
				scope := newTestWidget()
				win.Widget().(*testWidget).AddChild(scope)
				NewModalScope(scope)
			}
			touchInput(t, win, 1, events.PointerUp, 50, 60)
			if calls != 0 || cancels != 1 || click.Pressed() || len(win.dispatcher.touches) != 0 {
				t.Fatal("生命周期终止不完整或执行过期动作", calls, cancels)
			}
		})
	}
	win, child, _ := inputInfoFixture(t)
	raw := &touchObserver{EventControllerBase: NewEventControllerBase(PhaseBubble)}
	child.Parent().(*testWidget).AddEventController(raw)
	blocker := &touchTerminalBlocker{EventControllerBase: NewEventControllerBase(PhaseCapture)}
	child.AddEventController(blocker)
	touchInput(t, win, 1, events.PointerDown, 50, 60)
	touchInput(t, win, 1, events.PointerUp, 50, 60)
	if len(raw.events) != 2 || raw.events[1].EventType != events.PointerUp {
		t.Fatal("停止传播遗漏原始观察者的终止通知", raw.events)
	}
}

type touchTerminalBlocker struct{ EventControllerBase }

func (b *touchTerminalBlocker) HandleEvent(ctx EventContext) {
	if ctx.Event().Type() == events.PointerUp {
		ctx.StopPropagation()
	}
}

func TestTouchCancellationDuringDownStopsObsoleteDispatch(t *testing.T) {
	win, child, _ := inputInfoFixture(t)
	raw := &touchObserver{EventControllerBase: NewEventControllerBase(PhaseCapture)}
	raw.onEvent = func(e events.PointerEvent) {
		if e.EventType == events.PointerDown {
			if err := win.DispatchEvent(events.FocusEvent{Focused: false}); err != nil {
				t.Fatal(err)
			}
		}
	}
	child.AddEventController(raw)
	click := NewClickEventController()
	child.AddEventController(click)
	pressed := 0
	click.ConnectPressed(func(EventContext, ClickInfo) { pressed++ })
	touchInput(t, win, 1, events.PointerDown, 50, 60)
	touchInput(t, win, 1, events.PointerUp, 50, 60)
	if pressed != 0 || click.Pressed() || len(win.dispatcher.touches) != 0 {
		t.Fatal("取消后仍向后续控制器交付旧 Down，残留孤立按压")
	}
}

func transformInput(t *testing.T, win *window, kind events.EventType, points ...geometry.Point) {
	t.Helper()
	changes := make([]events.PointerEvent, len(points))
	for i, p := range points {
		changes[i] = events.PointerEvent{PointerType: PointerTypeTouch, ID: PointerID(i + 1), EventType: kind, Position: p}
	}
	if err := win.DispatchEvent(events.PointerFrameEvent{Points: changes}); err != nil {
		t.Fatal(err)
	}
}
func TestTransformNativeSampleAndMembership(t *testing.T) {
	win, child, _ := inputInfoFixture(t)
	c := NewTransformEventController()
	child.AddEventController(c)
	var updates []TransformInfo
	begins, ends, cancels := 0, 0, 0
	c.ConnectBegin(func(EventContext, TransformInfo) { begins++ })
	c.ConnectEnd(func(EventContext, TransformInfo) { ends++ })
	c.ConnectCanceled(func(GestureCancelReason) { cancels++ })
	c.ConnectUpdate(func(_ EventContext, i TransformInfo) { updates = append(updates, i) })
	transformInput(t, win, events.PointerDown, transformPoint(70, 80), transformPoint(150, 80))
	transformInput(t, win, events.PointerMove, transformPoint(90, 100), transformPoint(170, 100))
	if begins != 1 || len(updates) != 1 {
		t.Fatalf("同包触点没有联合识别：begin=%d updates=%v", begins, updates)
	}
	i := updates[0]
	if i.Scale != 1 || i.Rotation != 0 || i.Translation != transformPoint(20, 20) || i.Position != transformPoint(100, 55) {
		t.Fatal("两指平移产生缩放/旋转或坐标错误", i)
	}
	touchInput(t, win, 3, events.PointerDown, 130, 140)
	i = updates[len(updates)-1]
	if i.Scale != 1 || i.Translation != transformPoint(20, 20) || i.Touches != 3 {
		t.Fatal("加入第三指导致跳变", i)
	}
	touchInput(t, win, 3, events.PointerUp, 130, 140)
	transformInput(t, win, events.PointerMove, transformPoint(90, 60), transformPoint(170, 60))
	i = updates[len(updates)-1]
	if i.Scale != 1 || i.Translation != transformPoint(20, -20) {
		t.Fatal("移除第三指后基准不连续", i)
	}
	transformInput(t, win, events.PointerUp, transformPoint(90, 60), transformPoint(170, 60))
	if c.Active() || ends != 1 || cancels != 0 || len(win.dispatcher.touches) != 0 {
		t.Fatal("组合手势没有正常结束", ends, cancels)
	}
}
func TestTransformScaleRotationAndCancel(t *testing.T) {
	win, child, _ := inputInfoFixture(t)
	c := NewTransformEventController()
	child.AddEventController(c)
	var last TransformInfo
	c.ConnectUpdate(func(_ EventContext, i TransformInfo) { last = i })
	cancels := 0
	c.ConnectCanceled(func(GestureCancelReason) { cancels++ })
	transformInput(t, win, events.PointerDown, transformPoint(90, 100), transformPoint(130, 100))
	transformInput(t, win, events.PointerMove, transformPoint(110, 60), transformPoint(110, 140))
	if math.Abs(float64(last.Scale-2)) > 1e-5 || math.Abs(float64(last.Rotation)-90) > 1e-5 || last.Translation != (geometry.Point{}) {
		t.Fatal("缩放旋转计算错误", last)
	}
	touchInput(t, win, 1, events.PointerCancel, 110, 60)
	if cancels != 1 || c.Active() {
		t.Fatal("单个必要触点取消未结束组合手势", cancels)
	}
	touchInput(t, win, 2, events.PointerUp, 110, 140)
	if cancels != 1 {
		t.Fatal("取消重复通知")
	}
}

// 同时验证手势角度与绘图矩阵的衔接，终点为独立给定的屏幕坐标。
func TestTransformRotationMapsContactsToScreenPositions(t *testing.T) {
	for _, tc := range []struct {
		name    string
		angle   float64
		targets [2]geometry.Point
		marker  geometry.Point
	}{
		{"顺时针", 90, [2]geometry.Point{{X: 120, Y: 65}, {X: 120, Y: 145}}, geometry.Point{X: 130, Y: 75}},
		{"逆时针", -90, [2]geometry.Point{{X: 120, Y: 145}, {X: 120, Y: 65}}, geometry.Point{X: 110, Y: 135}},
		{"顺时针30度", 30, [2]geometry.Point{{X: 85.35898, Y: 85}, {X: 154.64102, Y: 125}}, geometry.Point{X: 99.01924, Y: 81.339745}},
		{"逆时针30度", -30, [2]geometry.Point{{X: 85.35898, Y: 125}, {X: 154.64102, Y: 85}}, geometry.Point{X: 89.01924, Y: 111.339745}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			win, child, _ := inputInfoFixture(t)
			c := NewTransformEventController()
			child.AddEventController(c)
			var info TransformInfo
			updates := 0
			c.ConnectUpdate(func(_ EventContext, i TransformInfo) { info = i; updates++ })
			starts := [2]geometry.Point{{X: 90, Y: 100}, {X: 130, Y: 100}}
			transformInput(t, win, events.PointerDown, starts[:]...)
			transformInput(t, win, events.PointerMove, tc.targets[:]...)
			if updates != 1 || math.Abs(float64(info.Rotation)-tc.angle) > 1e-5 || math.Abs(float64(info.Scale-2)) > 1e-5 || info.Translation != transformPoint(10, 5) {
				t.Fatalf("手势值错误：updates=%d info=%+v", updates, info)
			}
			transform := geometry.Translate(110+info.Translation.X, 100+info.Translation.Y).
				Rotate(info.Rotation).Scale(info.Scale, info.Scale).Translate(-110, -100)
			points := append(starts[:], geometry.Point{X: 95, Y: 95})
			wants := append(tc.targets[:], tc.marker)
			for i, point := range points {
				got, want := transform.TransformPoint(point), wants[i]
				if math.Abs(float64(got.X-want.X)) > 1e-4 || math.Abs(float64(got.Y-want.Y)) > 1e-4 {
					t.Fatalf("第%d个触点/标记跟随方向错误：得到%v，期望%v", i, got, want)
				}
			}
			transformInput(t, win, events.PointerUp, tc.targets[:]...)
			if c.Active() {
				t.Fatal("抬起后手势没有结束")
			}
		})
	}
}

// 半径40 DIP的旋转弧长在10度时小于8 DIP，在12度时大于8 DIP；只启用旋转。
// 坐标直接给出，避免阈值预期与被测角度转换共享实现。
func TestTransformRotationDegreeThreshold(t *testing.T) {
	for _, sign := range []float32{1, -1} {
		t.Run(fmt.Sprint(sign), func(t *testing.T) {
			win, child, _ := inputInfoFixture(t)
			c := NewTransformEventController()
			c.SetOperations(TransformRotate)
			child.AddEventController(c)
			var last TransformInfo
			c.ConnectUpdate(func(_ EventContext, i TransformInfo) { last = i })
			transformInput(t, win, events.PointerDown, transformPoint(70, 100), transformPoint(150, 100))
			transformInput(t, win, events.PointerMove, transformPoint(110-39.39231, 100-sign*6.945927), transformPoint(110+39.39231, 100+sign*6.945927))
			if c.Active() {
				t.Fatal("10度旋转尚未达到8 DIP阈值却已识别")
			}
			points := []geometry.Point{transformPoint(110-39.125904, 100-sign*8.316468), transformPoint(110+39.125904, 100+sign*8.316468)}
			transformInput(t, win, events.PointerMove, points...)
			if !c.Active() || math.Abs(float64(last.Rotation-sign*12)) > 1e-4 {
				t.Fatalf("12度旋转未识别或未按度报告：active=%v info=%+v", c.Active(), last)
			}
			transformInput(t, win, events.PointerUp, points...)
		})
	}
}

func TestTransformRotationDegreesSurviveMembershipChanges(t *testing.T) {
	for _, sign := range []float32{1, -1} {
		t.Run(fmt.Sprint(sign), func(t *testing.T) {
			win, child, _ := inputInfoFixture(t)
			c := NewTransformEventController()
			child.AddEventController(c)
			var last TransformInfo
			c.ConnectUpdate(func(_ EventContext, i TransformInfo) { last = i })
			check := func(want float32, touches int) {
				t.Helper()
				if math.Abs(float64(last.Rotation-want)) > 1e-4 || last.Touches != touches || last.Translation != (geometry.Point{}) || math.Abs(float64(last.Scale-1)) > 1e-5 {
					t.Fatalf("增减触点后累计角度/变换错误，期望%v度/%d指，得到%+v", want, touches, last)
				}
			}
			transformInput(t, win, events.PointerDown, transformPoint(70, 100), transformPoint(150, 100))
			transformInput(t, win, events.PointerMove, transformPoint(110, 100-sign*40), transformPoint(110, 100+sign*40))
			check(sign*90, 2)
			touchInput(t, win, 3, events.PointerDown, 110, 100)
			check(sign*90, 3)
			transformInput(t, win, events.PointerMove, transformPoint(150, 100), transformPoint(70, 100), transformPoint(110, 100))
			check(sign*180, 3)
			touchInput(t, win, 3, events.PointerUp, 110, 100)
			transformInput(t, win, events.PointerMove, transformPoint(110, 100+sign*40), transformPoint(110, 100-sign*40))
			check(sign*270, 2)
			points := []geometry.Point{transformPoint(110-39.39231, 100-sign*6.945927), transformPoint(110+39.39231, 100+sign*6.945927)}
			transformInput(t, win, events.PointerMove, points...)
			check(sign*370, 2)
			transformInput(t, win, events.PointerUp, points...)
		})
	}
}

// 原生事件使用增量度，GUI输出累计度；结束消息中的最后增量仍须应用。
func TestTransformNativeRotationDegreesAccumulate(t *testing.T) {
	win, child, _ := inputInfoFixture(t)
	c := NewTransformEventController()
	c.SetOperations(TransformRotate)
	child.AddEventController(c)
	var rotations []float32
	var ended TransformInfo
	c.ConnectUpdate(func(_ EventContext, i TransformInfo) { rotations = append(rotations, i.Rotation) })
	c.ConnectEnd(func(_ EventContext, i TransformInfo) { ended = i })
	for _, e := range []events.NativeGestureEvent{
		{ID: 1, Phase: events.GestureBegin, Scale: 1},
		{ID: 1, Phase: events.GestureUpdate, Scale: 1, Rotation: 15},
		{ID: 1, Phase: events.GestureUpdate, Scale: 1, Rotation: 30},
		{ID: 1, Phase: events.GestureEnd, Scale: 1, Rotation: -5},
	} {
		e.Position = transformPoint(110, 100)
		if err := win.DispatchEvent(e); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(rotations, []float32{15, 45, 40}) || ended.Rotation != 40 || c.Active() {
		t.Fatalf("原生增量角度累计或结束错误：updates=%v end=%+v", rotations, ended)
	}
}

func TestTransformSinglePanAndLayout(t *testing.T) {
	win, child, _ := inputInfoFixture(t)
	c := NewTransformEventController()
	c.SetMinTouches(1)
	child.AddEventController(c)
	var last TransformInfo
	c.ConnectUpdate(func(_ EventContext, i TransformInfo) { last = i })
	touchInput(t, win, 1, events.PointerDown, 60, 80)
	child.Arrange(geometry.Rect(30, 15, 200, 120))
	touchInput(t, win, 1, events.PointerMove, 80, 80)
	if last.Translation != transformPoint(20, 0) || last.Position != transformPoint(30, 35) {
		t.Fatal("布局位移混入手指平移", last)
	}
	touchInput(t, win, 2, events.PointerDown, 140, 80)
	if last.Scale != 1 || last.Translation != transformPoint(20, 0) {
		t.Fatal("单指切双指跳变", last)
	}
	touchInput(t, win, 2, events.PointerUp, 140, 80)
	touchInput(t, win, 1, events.PointerMove, 90, 80)
	if last.Translation != transformPoint(30, 0) {
		t.Fatal("双指恢复单指跳变", last)
	}
	touchInput(t, win, 1, events.PointerUp, 90, 80)
}
func TestTransformCannotPartiallyClaim(t *testing.T) {
	win, child, _ := inputInfoFixture(t)
	c := NewTransformEventController()
	child.AddEventController(c)
	blocker := NewDragEventController()
	child.AddEventController(blocker)
	transformInput(t, win, events.PointerDown, transformPoint(70, 80), transformPoint(150, 80))
	transformInput(t, win, events.PointerMove, transformPoint(50, 80), transformPoint(170, 80))
	if c.Active() {
		t.Fatal("组合手势抢夺已有赢家")
	}
	for _, s := range win.dispatcher.touches {
		if s.winner != nil && s.winner.controller == c {
			t.Fatal("组合手势仅占用部分触点")
		}
	}
	transformInput(t, win, events.PointerUp, transformPoint(50, 80), transformPoint(170, 80))
}
func TestTransformNativeIndirectRouting(t *testing.T) {
	win, child, _ := inputInfoFixture(t)
	c := NewTransformEventController()
	child.AddEventController(c)
	var updates []TransformInfo
	ends := 0
	c.ConnectUpdate(func(_ EventContext, i TransformInfo) { updates = append(updates, i) })
	c.ConnectEnd(func(EventContext, TransformInfo) { ends++ })
	send := func(phase events.GesturePhase, x float32) {
		t.Helper()
		e := events.NativeGestureEvent{Source: events.GestureSourceTouchpad, ID: 7, Phase: phase, Position: transformPoint(x, 80), Scale: 1}
		if phase == events.GestureUpdate {
			e.Scale = 1.2
			e.Rotation = 10
			e.Delta = transformPoint(2, 3)
		}
		if err := win.DispatchEvent(e); err != nil {
			t.Fatal(err)
		}
	}
	send(events.GestureBegin, 70)
	send(events.GestureUpdate, 700)
	send(events.GestureUpdate, 700)
	send(events.GestureEnd, 700)
	if len(updates) != 2 || ends != 1 || math.Abs(float64(updates[1].Scale-1.44)) > 1e-5 || updates[1].Translation != transformPoint(4, 6) || updates[1].Source != TransformTouchpad || updates[0].Rotation != 10 || updates[1].Rotation != 20 || len(win.dispatcher.nativeGestures) != 0 {
		t.Fatal("原生间接手势路由或生命周期错误", updates, ends)
	}
}
func TestTransformRotationUnwrapAndCoincidentPoints(t *testing.T) {
	win, child, _ := inputInfoFixture(t)
	c := NewTransformEventController()
	child.AddEventController(c)
	var last TransformInfo
	c.ConnectUpdate(func(_ EventContext, i TransformInfo) { last = i })
	transformInput(t, win, events.PointerDown, transformPoint(70, 100), transformPoint(150, 100))
	for _, degrees := range []float64{90, 170, 190, 270, 350, 370} {
		a := degrees * math.Pi / 180
		dx, dy := float32(40*math.Cos(a)), float32(40*math.Sin(a))
		transformInput(t, win, events.PointerMove, transformPoint(110-dx, 100-dy), transformPoint(110+dx, 100+dy))
	}
	if math.Abs(float64(last.Rotation)-370) > 1e-4 {
		t.Fatal("角度跨越180度时跳变", last)
	}
	transformInput(t, win, events.PointerUp, transformPoint(70, 100), transformPoint(150, 100))
	transformInput(t, win, events.PointerDown, transformPoint(100, 100), transformPoint(100, 100))
	transformInput(t, win, events.PointerMove, transformPoint(80, 100), transformPoint(120, 100))
	if math.IsInf(float64(c.pending.Scale), 0) || math.IsNaN(float64(c.pending.Scale)) {
		t.Fatal("重合触点产生非有限变换")
	}
}

func transformPoint(x, y float32) geometry.Point { return geometry.Point{X: x, Y: y} }

func TestTransformCallbackResetAndDetach(t *testing.T) {
	for _, detach := range []bool{false, true} {
		t.Run(fmt.Sprint(detach), func(t *testing.T) {
			win, child, _ := inputInfoFixture(t)
			c := NewTransformEventController()
			child.AddEventController(c)
			updates, cancels := 0, 0
			c.ConnectBegin(func(EventContext, TransformInfo) {
				if detach {
					child.RemoveEventController(c)
				} else {
					c.Reset()
				}
			})
			c.ConnectUpdate(func(EventContext, TransformInfo) { updates++ })
			c.ConnectCanceled(func(GestureCancelReason) { cancels++ })
			transformInput(t, win, events.PointerDown, transformPoint(70, 80), transformPoint(150, 80))
			transformInput(t, win, events.PointerMove, transformPoint(50, 80), transformPoint(170, 80))
			if updates != 0 || cancels != 1 || c.Active() {
				t.Fatal("开始回调后继续过期更新", updates, cancels)
			}
			transformInput(t, win, events.PointerUp, transformPoint(50, 80), transformPoint(170, 80))
		})
	}
}

func TestTransformAtomicClaimChecksEveryContact(t *testing.T) {
	win, child, _ := inputInfoFixture(t)
	drag := NewDragEventController()
	drag.SetThreshold(8)
	child.AddEventController(drag)
	transform := NewTransformEventController()
	child.AddEventController(transform)
	transformInput(t, win, events.PointerDown, transformPoint(70, 80), transformPoint(150, 80))
	// 第二指先交付，先尝试整组认领；第一指仍有优先级更高的 Drag 候选。
	points := []events.PointerEvent{
		{PointerType: PointerTypeTouch, ID: 2, EventType: events.PointerMove, Position: transformPoint(180, 80)},
		{PointerType: PointerTypeTouch, ID: 1, EventType: events.PointerMove, Position: transformPoint(40, 80)},
	}
	if err := win.DispatchEvent(events.PointerFrameEvent{Points: points}); err != nil {
		t.Fatal(err)
	}
	if transform.Active() || !drag.Dragging() {
		t.Fatal("整组检查没有让更高优先级的候选获胜")
	}
	for _, s := range win.dispatcher.touches {
		if s.winner != nil && s.winner.controller == transform {
			t.Fatal("先交付的触点被部分占用")
		}
	}
	transformInput(t, win, events.PointerUp, transformPoint(40, 80), transformPoint(180, 80))
}
func TestTransformFrameCallbackReentryIsIndependent(t *testing.T) {
	win, child, _ := inputInfoFixture(t)
	c := NewTransformEventController()
	c.SetMinTouches(1)
	child.AddEventController(c)
	begins, ends := 0, 0
	var values []float32
	c.ConnectBegin(func(EventContext, TransformInfo) { begins++ })
	c.ConnectEnd(func(EventContext, TransformInfo) { ends++ })
	c.ConnectUpdate(func(_ EventContext, i TransformInfo) {
		values = append(values, i.Translation.X)
		if len(values) == 1 {
			touchInput(t, win, 1, events.PointerMove, 90, 80)
		}
	})
	transformInput(t, win, events.PointerDown, transformPoint(50, 80))
	transformInput(t, win, events.PointerMove, transformPoint(70, 80))
	if !slices.Equal(values, []float32{20, 40}) || begins != 1 {
		t.Fatal("重入输入被并入旧采样包或丢失", values, begins)
	}
	transformInput(t, win, events.PointerUp, transformPoint(90, 80))
	if ends != 1 || len(win.dispatcher.touches) != 0 {
		t.Fatal("重入后接触未结束")
	}
}

func TestNativeTransformAppliesFinalSample(t *testing.T) {
	win, child, _ := inputInfoFixture(t)
	c := NewTransformEventController()
	c.SetOperations(TransformScale)
	child.AddEventController(c)
	updates, ends := 0, 0
	var result TransformInfo
	c.ConnectUpdate(func(_ EventContext, i TransformInfo) { updates++; result = i })
	c.ConnectEnd(func(_ EventContext, i TransformInfo) { ends++; result = i })
	for _, e := range []events.NativeGestureEvent{
		{ID: 3, Phase: events.GestureBegin, Position: transformPoint(70, 80), Scale: 1},
		{ID: 3, Phase: events.GestureUpdate, Position: transformPoint(70, 80), Scale: 1, Rotation: 30},
		{ID: 3, Phase: events.GestureUpdate, Position: transformPoint(70, 80), Scale: 2},
		{ID: 3, Phase: events.GestureEnd, Position: transformPoint(70, 80), Scale: 1.5},
	} {
		if err := win.DispatchEvent(e); err != nil {
			t.Fatal(err)
		}
	}
	if updates != 2 || ends != 1 || result.Scale != 3 || result.Rotation != 0 {
		t.Fatal("无关分量触发认领或末次采样被丢弃", updates, ends, result)
	}
}

func TestTransformOptionCancellationPreservesNewerChoice(t *testing.T) {
	win, child, _ := inputInfoFixture(t)
	c := NewTransformEventController()
	child.AddEventController(c)
	transformInput(t, win, events.PointerDown, transformPoint(70, 80), transformPoint(150, 80))
	transformInput(t, win, events.PointerMove, transformPoint(40, 80), transformPoint(180, 80))
	c.ConnectCanceled(func(GestureCancelReason) { c.SetOperations(TransformRotate) })
	c.SetOperations(TransformScale)
	if c.Operations() != TransformRotate {
		t.Fatal("取消回调中更新的识别选项被较早setter覆盖")
	}
}

func TestWheelPhaseFactsIncludeZeroDelta(t *testing.T) {
	w, child, _ := inputInfoFixture(t)
	wheel := NewWheelEventController()
	child.AddEventController(wheel)
	var got []WheelInfo
	wheel.ConnectScroll(func(_ EventContext, info WheelInfo) { got = append(got, info) })
	samples := []events.WheelEvent{
		{Phase: events.ScrollMayBegin},
		{DeltaY: .125, Mode: events.WheelDeltaStep, Continuity: events.WheelContinuityContinuous, Phase: events.ScrollBegin | events.ScrollUpdate},
		{Phase: events.ScrollEnd, MomentumPhase: events.ScrollBegin},
		{MomentumPhase: events.ScrollCancel},
	}
	for _, e := range samples {
		e.Position = geometry.Point{X: 35, Y: 51}
		if err := w.DispatchEvent(e); err != nil {
			t.Fatal(err)
		}
	}
	if len(got) != len(samples) {
		t.Fatalf("零位移阶段丢失：%v", got)
	}
	for i, e := range samples {
		want := WheelInfo{Position: geometry.Point{X: 5, Y: 6}, DeltaX: e.DeltaX, DeltaY: e.DeltaY, Mode: e.Mode, Continuity: e.Continuity, Phase: e.Phase, MomentumPhase: e.MomentumPhase}
		if got[i] != want {
			t.Fatalf("样本%d: %+v，期望 %+v", i, got[i], want)
		}
	}
}

func TestPointerCallbacksPreserveNativeTimestamp(t *testing.T) {
	_, child, dispatch := inputInfoFixture(t)
	click, motion, drag := NewClickEventController(), NewMotionEventController(), NewDragEventController()
	child.AddEventController(click)
	child.AddEventController(motion)

	var pressed, released, moved, begin, update, end time.Duration
	click.ConnectPressed(func(_ EventContext, i ClickInfo) { pressed = i.Timestamp })
	click.ConnectReleased(func(_ EventContext, i ClickInfo) { released = i.Timestamp })
	motion.ConnectMotion(func(_ EventContext, i MotionInfo) { moved = i.Timestamp })
	drag.ConnectBegin(func(_ EventContext, i DragInfo) { begin = i.Timestamp })
	drag.ConnectUpdate(func(_ EventContext, i DragInfo) { update = i.Timestamp })
	drag.ConnectEnd(func(_ EventContext, i DragInfo) { end = i.Timestamp })
	send := func(kind events.EventType, at time.Duration, x float32) {
		dispatch(events.PointerEvent{Timestamp: at, EventType: kind, Position: geometry.Point{X: x, Y: 60}, Button: events.PointerButtonLeft, Buttons: events.PointerButtonLeftDown})
	}
	send(events.PointerDown, time.Second, 50)
	send(events.PointerUp, 2*time.Second, 50)
	if pressed != time.Second || released != 2*time.Second {
		t.Fatal("点击阶段丢失采样时间", pressed, released)
	}
	child.AddEventController(drag)
	send(events.PointerDown, 3*time.Second, 50)
	send(events.PointerMove, 4*time.Second, 80)
	send(events.PointerMove, 5*time.Second, 90)
	send(events.PointerUp, 6*time.Second, 100)
	if begin != 3*time.Second || moved == 0 || update != 5*time.Second || end != 6*time.Second {
		t.Fatal("拖拽／移动阶段时间错误", begin, moved, update, end)
	}
}
