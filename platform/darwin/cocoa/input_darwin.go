package cocoa

import (
	"time"

	"github.com/ebitengine/purego/objc"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/darwin/frameworks/iokit"
	"github.com/golang-gui/goui/platform/events"

	. "github.com/golang-gui/goui/platform/darwin/frameworks/appkit"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/core_graphics"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/foundation"
)

// This borrowed NSEvent is usable only during its synchronous down/drag
// dispatch. Nested event/task dispatch expires it, even for another window.
type nativePress struct {
	window *Window
	event  NSEvent
	motion bool
}

var movePress nativePress

func (w *Window) emitEvent(event events.Event) {
	if w.closed {
		return
	}
	movePress = nativePress{}
	if w.window.Valid() {
		w.onEvent(event)
	}
}

func updateTrackingAreas(self NSView) {
	if window := windowForView(self); window != nil {
		window.updateTrackingArea()
	}
}

func mouseEntered(self NSView, event NSEvent) {
	if window := windowForView(self); window != nil {
		window.emitPointer(events.PointerEnter, events.PointerButtonNone, event)
		window.reapplyCursor()
	}
}

func mouseExited(self NSView, event NSEvent) {
	if window := windowForView(self); window != nil {
		window.emitPointer(events.PointerLeave, events.PointerButtonNone, event)
	}
}

func mouseMoved(self NSView, event NSEvent) {
	if window := windowForView(self); window != nil {
		window.emitPointer(events.PointerMove, events.PointerButtonNone, event)
		window.reapplyCursor()
	}
}

func mouseDragged(self NSView, event NSEvent) {
	if window := windowForView(self); window != nil && window.resizeRelease {
		window.trackResize()
		return
	}
	if window := windowForView(self); window != nil {
		window.emitPointerWithDrag(events.PointerMove, events.PointerButtonNone, event, true)
		window.reapplyCursor()
	}
}

func rightMouseDragged(self NSView, event NSEvent) {
	mouseMoved(self, event)
}

func otherMouseDragged(self NSView, event NSEvent) {
	mouseMoved(self, event)
}

// Native titlebar presses can enter AppKit's drag loop without reaching
// the content view. Observe only events outside that view; full-size content
// continues to use the ordinary view input and chrome hit testing.
func windowSendEvent(self NSWindow, event NSEvent) {
	var button events.PointerButton
	switch event.Type() {
	case NSEventTypeLeftMouseDown:
		button = events.PointerButtonLeft
	case NSEventTypeRightMouseDown:
		button = events.PointerButtonRight
	case NSEventTypeOtherMouseDown:
		button = pointerButton(event.ButtonNumber())
	}
	if w := windowMap[self]; w != nil && button != events.PointerButtonNone && !w.closed {
		if pos := positionInView(w.view, event); pos.Y < 0 {
			self.Retain()
			defer self.Release()
			event.Retain()
			defer event.Release()
			w.emitEvent(events.WindowFramePressEvent{Press: events.PointerEvent{
				Timestamp: time.Duration(float64(event.Timestamp()) * float64(time.Second)),
				EventType: events.PointerDown, Position: pos, Button: button,
				Buttons: w.buttons | pointerButtonFlag(button), Modifiers: modifiersFromFlags(event.ModifierFlags()),
			}})
			if w.closed || !w.window.Valid() {
				return
			}
		}
	}
	objc.SendSuper[uintptr](self.ID, NSWindowSel.SendEvent, event.ID)
}

func mouseDown(self NSView, event NSEvent) {
	self.Retain()
	defer self.Release()
	if window := windowForView(self); window != nil {
		window.clearDragDown()
		event.Retain()
		window.dragDown = event
		window.resize = nil
		window.resizeRelease = false
		window.emitPointer(events.PointerDown, events.PointerButtonLeft, event)
	}
}

func mouseUp(self NSView, event NSEvent) {
	if window := windowForView(self); window != nil {
		defer window.clearDragDown()
		if window.resizeRelease {
			window.trackResize()
			window.resize = nil
			window.resizeRelease = false
			return
		}
		window.emitPointer(events.PointerUp, events.PointerButtonLeft, event)
	}
}

func rightMouseDown(self NSView, event NSEvent) {
	if window := windowForView(self); window != nil {
		window.emitPointer(events.PointerDown, events.PointerButtonRight, event)
	}
}

func rightMouseUp(self NSView, event NSEvent) {
	if window := windowForView(self); window != nil {
		window.emitPointer(events.PointerUp, events.PointerButtonRight, event)
	}
}

func otherMouseDown(self NSView, event NSEvent) {
	if window := windowForView(self); window != nil {
		window.emitPointer(events.PointerDown, pointerButton(event.ButtonNumber()), event)
	}
}

func otherMouseUp(self NSView, event NSEvent) {
	if window := windowForView(self); window != nil {
		window.emitPointer(events.PointerUp, pointerButton(event.ButtonNumber()), event)
	}
}

func scrollWheel(self NSView, event NSEvent) {
	if window := windowForView(self); window != nil {
		dx, dy, mode := scrollDeltas(event.ScrollingDeltaX(), event.ScrollingDeltaY(), event.HasPreciseScrollingDeltas(), pointsPerLogicalUnit(self.Window()))
		phase, momentum := scrollPhase(event.Phase()), scrollPhase(event.MomentumPhase())
		continuity := events.WheelContinuityUnknown
		if phase != events.ScrollNone || momentum != events.ScrollNone {
			continuity = events.WheelContinuityContinuous
		}
		window.emitEvent(events.WheelEvent{
			Continuity:    continuity,
			Phase:         phase,
			MomentumPhase: momentum,
			Position:      positionInView(self, event),
			DeltaX:        dx,
			DeltaY:        dy,
			Mode:          mode,
			Buttons:       window.buttons,
			Modifiers:     modifiersFromFlags(event.ModifierFlags()),
		})
	}
}

// AppKit deltas describe content movement; wheel deltas describe viewport
// offsets. Precise deltas are in points, while relative steps are scale-free.
func scrollDeltas(dx, dy CGFloat, precise bool, pointsPerUnit CGFloat) (float32, float32, events.WheelDeltaMode) {
	mode := events.WheelDeltaStep
	if precise {
		mode = events.WheelDeltaPixel
		dx, dy = dx/pointsPerUnit, dy/pointsPerUnit
	}
	return -float32(dx), -float32(dy), mode
}

// AppKit phase bits have different values from the platform event flags.
func scrollPhase(native NSEventPhase) events.ScrollPhase {
	var phase events.ScrollPhase
	for _, flag := range []struct {
		native NSEventPhase
		phase  events.ScrollPhase
	}{
		{NSEventPhaseBegan, events.ScrollBegin},
		{NSEventPhaseStationary, events.ScrollStationary},
		{NSEventPhaseChanged, events.ScrollUpdate},
		{NSEventPhaseEnded, events.ScrollEnd},
		{NSEventPhaseCancelled, events.ScrollCancel},
		{NSEventPhaseMayBegin, events.ScrollMayBegin},
	} {
		if native&flag.native != 0 {
			phase |= flag.phase
		}
	}
	return phase
}

func keyDown(self NSView, event NSEvent) {
	window := windowForView(self)
	if window == nil {
		return
	}
	// While a text widget is focused, route through the input context: text
	// becomes insertText/setMarkedText (commit/preedit); other keys come back via
	// doCommandBySelector and are re-emitted as KeyEvents (see doc/DesignIME.md).
	if window.im != nil && window.im.client != nil {
		window.im.interpret(self, event)
		return
	}
	window.emitKey(events.KeyDown, event, event.IsARepeat())
}

func keyUp(self NSView, event NSEvent) {
	if window := windowForView(self); window != nil {
		window.emitKey(events.KeyUp, event, false)
	}
}

func flagsChanged(self NSView, event NSEvent) {
	if window := windowForView(self); window != nil {
		flags := event.ModifierFlags()
		eventType, ok := modifierEventType(event.KeyCode(), flags)
		if !ok {
			return
		}
		window.emitKeyWithModifiers(eventType, event, modifiersFromFlags(flags), false)
	}
}

// flagsChanged reports the changed keycode and the resulting device flags.
// The aggregate Shift/Control/Option/Command flag cannot tell which side was
// released while the other is still down. No previous-window state is needed.
func modifierEventType(code uint16, flags NSEventModifierFlags) (events.EventType, bool) {
	var mask NSEventModifierFlags
	switch code {
	case 54:
		mask = iokit.NX_DEVICERCMDKEYMASK
	case 55:
		mask = iokit.NX_DEVICELCMDKEYMASK
	case 56:
		mask = iokit.NX_DEVICELSHIFTKEYMASK
	case 58:
		mask = iokit.NX_DEVICELALTKEYMASK
	case 59:
		mask = iokit.NX_DEVICELCTLKEYMASK
	case 60:
		mask = iokit.NX_DEVICERSHIFTKEYMASK
	case 61:
		mask = iokit.NX_DEVICERALTKEYMASK
	case 62:
		mask = iokit.NX_DEVICERCTLKEYMASK
	default:
		return 0, false // Preserve the existing treatment of non-momentary keys.
	}
	if flags&mask != 0 {
		return events.KeyDown, true
	}
	return events.KeyUp, true
}

func (w *Window) updateTrackingArea() {
	if !w.view.Valid() {
		return
	}
	if w.trackingArea.Valid() {
		w.view.RemoveTrackingArea(w.trackingArea)
		w.trackingArea = NSTrackingArea{}
	}
	// ActiveAlways preserves tracking in non-key popups and inactive windows;
	// InVisibleRect limits its geometry, independently of activation state.
	options := NSTrackingMouseEnteredAndExited |
		NSTrackingMouseMoved |
		NSTrackingActiveAlways |
		NSTrackingInVisibleRect
	area := NSTrackingAreaClassId.Alloc().InitWith(w.view.Bounds(), options, w.view, NSObject{})
	w.view.AddTrackingArea(area)
	area.Release()
	w.trackingArea = area
}

// reapplyCursor re-sets the window's current cursor after a pointer event, so
// it survives AppKit's own cursor resets during motion. No-op when the window
// has no cursor capability.
func (w *Window) reapplyCursor() {
	if w.cursor != nil {
		w.cursor.reapply()
	}
}

func (w *Window) emitPointer(eventType events.EventType, button events.PointerButton, event NSEvent) {
	w.emitPointerWithDrag(eventType, button, event, false)
}

func (w *Window) emitPointerWithDrag(eventType events.EventType, button events.PointerButton, event NSEvent, drag bool) {
	movePress = nativePress{}
	flag := pointerButtonFlag(button)
	if eventType == events.PointerDown {
		w.buttons |= flag
	} else if eventType == events.PointerUp {
		w.buttons &^= flag
	}
	pointer := events.PointerEvent{
		Timestamp: time.Duration(float64(event.Timestamp()) * float64(time.Second)),
		EventType: eventType,
		Position:  positionInView(w.view, event),
		Button:    button,
		Buttons:   w.buttons,
		Modifiers: modifiersFromFlags(event.ModifierFlags()),
	}
	if eventType == events.PointerDown && button == events.PointerButtonLeft {
		movePress = nativePress{window: w, event: event}
	} else if drag && w.buttons&events.PointerButtonLeftDown != 0 {
		movePress = nativePress{window: w, event: event, motion: true}
	}
	defer func() { movePress = nativePress{} }()
	w.onEvent(pointer)
}

func (w *Window) emitKey(eventType events.EventType, event NSEvent, repeat bool) {
	w.emitKeyWithModifiers(eventType, event, modifiersFromFlags(event.ModifierFlags()), repeat)
}

func (w *Window) emitKeyWithModifiers(eventType events.EventType, event NSEvent, modifiers events.Modifiers, repeat bool) {
	key, location := keyFromMacEvent(event, modifiers)
	var handled bool
	w.emitEvent(events.KeyEvent{
		EventType: eventType,
		Key:       key,
		Code:      events.KeyCodeUnknown,
		Location:  location,
		Modifiers: modifiers,
		Repeat:    repeat,
		Handled:   &handled,
	})
}

func windowForView(view NSView) *Window {
	if window, ok := windowMap[view.Window()]; ok {
		return window
	}
	return nil
}

func positionInView(view NSView, event NSEvent) geometry.Point {
	point := view.ConvertPointFromView(event.LocationInWindow(), NSView{})
	bounds := view.Bounds()
	scale := pointsPerLogicalUnit(view.Window())
	return geometry.Point{
		X: float32((point.X - bounds.Origin.X) / scale),
		Y: float32((bounds.Origin.Y + bounds.Size.Height - point.Y) / scale),
	}
}

func pointerButton(button NSInteger) events.PointerButton {
	switch button {
	case 2:
		return events.PointerButtonMiddle
	case 3:
		return events.PointerButtonBack
	case 4:
		return events.PointerButtonForward
	default:
		return events.PointerButtonNone
	}
}

func pointerButtonFlag(button events.PointerButton) events.PointerButtons {
	switch button {
	case events.PointerButtonLeft:
		return events.PointerButtonLeftDown
	case events.PointerButtonRight:
		return events.PointerButtonRightDown
	case events.PointerButtonMiddle:
		return events.PointerButtonMiddleDown
	case events.PointerButtonBack:
		return events.PointerButtonBackDown
	case events.PointerButtonForward:
		return events.PointerButtonForwardDown
	default:
		return 0
	}
}

func modifiersFromFlags(flags NSEventModifierFlags) events.Modifiers {
	var mods events.Modifiers
	if flags&NSEventModifierFlagShift != 0 {
		mods |= events.ModifierShift
	}
	if flags&NSEventModifierFlagControl != 0 {
		mods |= events.ModifierControl
	}
	if flags&NSEventModifierFlagOption != 0 {
		mods |= events.ModifierOption
	}
	if flags&NSEventModifierFlagCommand != 0 {
		mods |= events.ModifierCommand
	}
	return mods
}

func modifierForKey(key events.Key) events.Modifiers {
	switch key {
	case events.KeyShift:
		return events.ModifierShift
	case events.KeyControl:
		return events.ModifierControl
	case events.KeyOption:
		return events.ModifierOption
	case events.KeyCommand:
		return events.ModifierCommand
	default:
		return 0
	}
}

func keyFromMacKeyCode(code uint16) (events.Key, events.KeyLocation) {
	if key, ok := macKeyCodeMap[code]; ok {
		return key.key, key.location
	}
	return events.KeyUnknown, events.KeyLocationStandard
}

// Some layouts switch to a different alphabet or key arrangement while
// Command is held. Prefer that letter even when the base letter is also
// ASCII (Dvorak-QWERTY Command). Leave text delivery to the input context.
func logicalMacKey(physical events.Key, location events.KeyLocation, base, command string) events.Key {
	if location == events.KeyLocationNumpad || physical < events.KeyA || physical > events.KeyBackquote {
		return physical
	}
	for _, text := range [...]string{command, base} {
		if len(text) != 1 {
			continue
		}
		c := text[0]
		if c >= 'a' && c <= 'z' {
			return events.KeyA + events.Key(c-'a')
		}
		if c >= 'A' && c <= 'Z' {
			return events.KeyA + events.Key(c-'A')
		}
	}
	if physical >= events.KeyA && physical <= events.KeyZ {
		return events.KeyUnknown
	}
	return physical
}

type macKey struct {
	key      events.Key
	location events.KeyLocation
}

var macKeyCodeMap = map[uint16]macKey{
	0:   {events.KeyA, events.KeyLocationStandard},
	1:   {events.KeyS, events.KeyLocationStandard},
	2:   {events.KeyD, events.KeyLocationStandard},
	3:   {events.KeyF, events.KeyLocationStandard},
	4:   {events.KeyH, events.KeyLocationStandard},
	5:   {events.KeyG, events.KeyLocationStandard},
	6:   {events.KeyZ, events.KeyLocationStandard},
	7:   {events.KeyX, events.KeyLocationStandard},
	8:   {events.KeyC, events.KeyLocationStandard},
	9:   {events.KeyV, events.KeyLocationStandard},
	11:  {events.KeyB, events.KeyLocationStandard},
	12:  {events.KeyQ, events.KeyLocationStandard},
	13:  {events.KeyW, events.KeyLocationStandard},
	14:  {events.KeyE, events.KeyLocationStandard},
	15:  {events.KeyR, events.KeyLocationStandard},
	16:  {events.KeyY, events.KeyLocationStandard},
	17:  {events.KeyT, events.KeyLocationStandard},
	18:  {events.Key1, events.KeyLocationStandard},
	19:  {events.Key2, events.KeyLocationStandard},
	20:  {events.Key3, events.KeyLocationStandard},
	21:  {events.Key4, events.KeyLocationStandard},
	22:  {events.Key6, events.KeyLocationStandard},
	23:  {events.Key5, events.KeyLocationStandard},
	24:  {events.KeyEqual, events.KeyLocationStandard},
	25:  {events.Key9, events.KeyLocationStandard},
	26:  {events.Key7, events.KeyLocationStandard},
	27:  {events.KeyMinus, events.KeyLocationStandard},
	28:  {events.Key8, events.KeyLocationStandard},
	29:  {events.Key0, events.KeyLocationStandard},
	30:  {events.KeyBracketRight, events.KeyLocationStandard},
	31:  {events.KeyO, events.KeyLocationStandard},
	32:  {events.KeyU, events.KeyLocationStandard},
	33:  {events.KeyBracketLeft, events.KeyLocationStandard},
	34:  {events.KeyI, events.KeyLocationStandard},
	35:  {events.KeyP, events.KeyLocationStandard},
	36:  {events.KeyEnter, events.KeyLocationStandard},
	37:  {events.KeyL, events.KeyLocationStandard},
	38:  {events.KeyJ, events.KeyLocationStandard},
	39:  {events.KeyQuote, events.KeyLocationStandard},
	40:  {events.KeyK, events.KeyLocationStandard},
	41:  {events.KeySemicolon, events.KeyLocationStandard},
	42:  {events.KeyBackslash, events.KeyLocationStandard},
	43:  {events.KeyComma, events.KeyLocationStandard},
	44:  {events.KeySlash, events.KeyLocationStandard},
	45:  {events.KeyN, events.KeyLocationStandard},
	46:  {events.KeyM, events.KeyLocationStandard},
	47:  {events.KeyPeriod, events.KeyLocationStandard},
	48:  {events.KeyTab, events.KeyLocationStandard},
	49:  {events.KeySpace, events.KeyLocationStandard},
	50:  {events.KeyBackquote, events.KeyLocationStandard},
	51:  {events.KeyBackspace, events.KeyLocationStandard},
	53:  {events.KeyEscape, events.KeyLocationStandard},
	54:  {events.KeyCommand, events.KeyLocationRight},
	55:  {events.KeyCommand, events.KeyLocationLeft},
	56:  {events.KeyShift, events.KeyLocationLeft},
	57:  {events.KeyCapsLock, events.KeyLocationStandard},
	58:  {events.KeyOption, events.KeyLocationLeft},
	59:  {events.KeyControl, events.KeyLocationLeft},
	60:  {events.KeyShift, events.KeyLocationRight},
	61:  {events.KeyOption, events.KeyLocationRight},
	62:  {events.KeyControl, events.KeyLocationRight},
	64:  {events.KeyF17, events.KeyLocationStandard},
	65:  {events.KeyNumpadDecimal, events.KeyLocationNumpad},
	67:  {events.KeyNumpadMultiply, events.KeyLocationNumpad},
	69:  {events.KeyNumpadAdd, events.KeyLocationNumpad},
	75:  {events.KeyNumpadDivide, events.KeyLocationNumpad},
	76:  {events.KeyNumpadEnter, events.KeyLocationNumpad},
	78:  {events.KeyNumpadSubtract, events.KeyLocationNumpad},
	79:  {events.KeyF18, events.KeyLocationStandard},
	80:  {events.KeyF19, events.KeyLocationStandard},
	82:  {events.KeyNumpad0, events.KeyLocationNumpad},
	83:  {events.KeyNumpad1, events.KeyLocationNumpad},
	84:  {events.KeyNumpad2, events.KeyLocationNumpad},
	85:  {events.KeyNumpad3, events.KeyLocationNumpad},
	86:  {events.KeyNumpad4, events.KeyLocationNumpad},
	87:  {events.KeyNumpad5, events.KeyLocationNumpad},
	88:  {events.KeyNumpad6, events.KeyLocationNumpad},
	89:  {events.KeyNumpad7, events.KeyLocationNumpad},
	91:  {events.KeyNumpad8, events.KeyLocationNumpad},
	92:  {events.KeyNumpad9, events.KeyLocationNumpad},
	96:  {events.KeyF5, events.KeyLocationStandard},
	97:  {events.KeyF6, events.KeyLocationStandard},
	98:  {events.KeyF7, events.KeyLocationStandard},
	99:  {events.KeyF3, events.KeyLocationStandard},
	100: {events.KeyF8, events.KeyLocationStandard},
	101: {events.KeyF9, events.KeyLocationStandard},
	103: {events.KeyF11, events.KeyLocationStandard},
	105: {events.KeyF13, events.KeyLocationStandard},
	106: {events.KeyF16, events.KeyLocationStandard},
	107: {events.KeyF14, events.KeyLocationStandard},
	109: {events.KeyF10, events.KeyLocationStandard},
	111: {events.KeyF12, events.KeyLocationStandard},
	113: {events.KeyF15, events.KeyLocationStandard},
	114: {events.KeyInsert, events.KeyLocationStandard},
	115: {events.KeyHome, events.KeyLocationStandard},
	116: {events.KeyPageUp, events.KeyLocationStandard},
	117: {events.KeyDelete, events.KeyLocationStandard},
	118: {events.KeyF4, events.KeyLocationStandard},
	119: {events.KeyEnd, events.KeyLocationStandard},
	120: {events.KeyF2, events.KeyLocationStandard},
	121: {events.KeyPageDown, events.KeyLocationStandard},
	122: {events.KeyF1, events.KeyLocationStandard},
	123: {events.KeyArrowLeft, events.KeyLocationStandard},
	124: {events.KeyArrowRight, events.KeyLocationStandard},
	125: {events.KeyArrowDown, events.KeyLocationStandard},
	126: {events.KeyArrowUp, events.KeyLocationStandard},
}

func keyFromMacEvent(event NSEvent, modifiers events.Modifiers) (events.Key, events.KeyLocation) {
	key, location := keyFromMacKeyCode(event.KeyCode())
	// AppKit raises an exception on character access during flagsChanged.
	if modifierForKey(key) != 0 {
		return key, location
	}
	var command string
	if modifiers&^events.ModifierShift == events.ModifierCommand {
		command = event.Characters().UTF8String()
	}
	return logicalMacKey(key, location, event.CharactersIgnoringModifiers().UTF8String(), command), location
}

var directTouchClass NSGestureRecognizerClass
var touchWindows = make(map[NSGestureRecognizer]*Window)

func initTouchClass() (err error) {
	directTouchClass, err = ImplementNSGestureRecognizer("GouiDirectTouch", NSGestureRecognizerOverride{
		LocationInView: func(g NSGestureRecognizer, view NSView) NSPoint {
			if w := touchWindows[g]; w != nil {
				return w.view.ConvertPointToView(w.touchPosition, view)
			}
			return NSPoint{}
		},
		TouchesBegan:     func(g NSGestureRecognizer, e NSEvent) { directTouch(g, e, events.PointerDown, 1) },
		TouchesMoved:     func(g NSGestureRecognizer, e NSEvent) { directTouch(g, e, events.PointerMove, 2) },
		TouchesEnded:     func(g NSGestureRecognizer, e NSEvent) { directTouch(g, e, events.PointerUp, 8) },
		TouchesCancelled: func(g NSGestureRecognizer, e NSEvent) { directTouch(g, e, events.PointerCancel, 16) },
	})
	return
}
func (w *Window) installTouch() {
	w.touchRecognizer = directTouchClass.Alloc().InitWithTarget(NSObject{}, 0)
	w.touchRecognizer.SetAllowedTouchTypes(1) // NSTouchTypeMaskDirect
	touchWindows[w.touchRecognizer] = w
	w.view.AddGestureRecognizer(w.touchRecognizer)
}
func directTouch(g NSGestureRecognizer, e NSEvent, kind events.EventType, phase NSUInteger) {
	g.Retain()
	defer g.Release()
	w := touchWindows[g]
	if w == nil || w.closed {
		return
	}
	view, revision := w.view, w.inputRevision
	set := e.TouchesMatchingPhase(phase, view).AllObjects()
	previous := w.touches.Len()
	var points []events.PointerEvent
	for i := uintptr(0); i < set.Count(); i++ {
		t := Cast[NSTouch](set.ObjectAtIndex(i))
		if t.Type() != 0 || !t.RespondsToSelector("locationInView:") {
			continue
		}
		p := t.LocationInView(view)
		scale := float32(w.pointsPerLogicalUnit())
		value := events.PointerEvent{Timestamp: time.Duration(float64(e.Timestamp()) * float64(time.Second)), EventType: kind, Position: geometry.Point{X: float32(p.X) / scale, Y: float32(view.Bounds().Size.Height-p.Y) / scale}, Modifiers: modifiersFromFlags(e.ModifierFlags())}
		key := uint64(t.Identity().ID)
		if value, ok := w.touches.Update(key, value); ok {
			if w.nativeTouchPoints == nil {
				w.nativeTouchPoints = make(map[uint64]NSPoint)
			}
			if kind == events.PointerUp || kind == events.PointerCancel {
				delete(w.nativeTouchPoints, key)
			} else {
				w.nativeTouchPoints[key] = p
			}
			points = append(points, value)
		}
	}
	if len(points) == 0 {
		return
	}
	if len(w.nativeTouchPoints) > 0 {
		var center NSPoint
		for _, point := range w.nativeTouchPoints {
			center.X += point.X
			center.Y += point.Y
		}
		center.X /= float64(len(w.nativeTouchPoints))
		center.Y /= float64(len(w.nativeTouchPoints))
		w.touchPosition = center
	}
	state := NSInteger(2) // Changed
	if kind == events.PointerDown && previous == 0 {
		state = 1
	}
	if w.touches.Len() == 0 {
		state = 3
		if kind == events.PointerCancel {
			state = 4
		}
	}
	g.SetState(state)
	if !w.closed && w.view == view && w.inputRevision == revision {
		w.emitEvent(events.PointerFrameEvent{Points: points})
	}
}
func beginNativeGesture(v NSView, e NSEvent) { startNativeGesture(v, e, true) }
func startNativeGesture(v NSView, e NSEvent, explicit bool) {
	if w := windowForView(v); w != nil {
		if w.gestureActive {
			w.finishNativeGesture(events.GestureCancel, positionInView(v, e))
		}
		if w.closed {
			return
		}
		w.gestureID++
		w.gestureActive = true
		w.gestureExplicit = explicit
		w.emitEvent(events.NativeGestureEvent{Source: events.GestureSourceTouchpad, ID: w.gestureID, Phase: events.GestureBegin, Position: positionInView(v, e), Scale: 1, Modifiers: modifiersFromFlags(e.ModifierFlags())})
	}
}
func endNativeGesture(v NSView, e NSEvent) {
	if w := windowForView(v); w != nil {
		w.finishNativeGesture(events.GestureEnd, positionInView(v, e))
	}
}
func (w *Window) finishNativeGesture(phase events.GesturePhase, point geometry.Point) {
	if !w.gestureActive {
		return
	}
	w.gestureActive = false
	w.emitEvent(events.NativeGestureEvent{Source: events.GestureSourceTouchpad, ID: w.gestureID, Phase: phase, Position: point, Scale: 1})
}
func magnify(v NSView, e NSEvent) { emitNativeTransform(v, e, float32(1+e.Magnification()), 0) }
func rotate(v NSView, e NSEvent)  { emitNativeTransform(v, e, 1, float32(-e.Rotation())) }
func emitNativeTransform(v NSView, e NSEvent, scale, rotation float32) {
	w := windowForView(v)
	if w == nil {
		return
	}
	if !w.gestureActive {
		startNativeGesture(v, e, false)
		if w.closed || !w.gestureActive {
			return
		}
	}
	w.emitEvent(events.NativeGestureEvent{Source: events.GestureSourceTouchpad, ID: w.gestureID, Phase: events.GestureUpdate, Position: positionInView(v, e), Scale: scale, Rotation: rotation, Modifiers: modifiersFromFlags(e.ModifierFlags())})
	if !w.closed {
		if e.Phase()&16 != 0 {
			w.finishNativeGesture(events.GestureCancel, positionInView(v, e))
		} else if e.Phase()&8 != 0 && !w.gestureExplicit {
			w.finishNativeGesture(events.GestureEnd, positionInView(v, e))
		}
	}
}
func (w *Window) cancelTouches() {
	w.inputRevision++
	revision, view, all := w.inputRevision, w.view, w.touches.Cancel()
	clear(w.nativeTouchPoints)
	if len(all) > 0 && w.touchRecognizer.Valid() {
		w.touchRecognizer.SetState(4)
	}
	w.finishNativeGesture(events.GestureCancel, geometry.Point{})
	for _, e := range all {
		if w.closed || w.view != view || w.inputRevision != revision {
			break
		}
		w.emitEvent(e)
	}
}
