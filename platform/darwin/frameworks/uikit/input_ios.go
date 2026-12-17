package uikit

import (
	"fmt"
	"unsafe"

	"github.com/ebitengine/purego/objc"
	"github.com/goexlib/cgo"
	cg "github.com/golang-gui/goui/platform/darwin/frameworks/core_graphics"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/foundation"
)

// UITextInputOverride uses UIKit's UTF-16 positions and view-local points.
// The native responder is transparent and is not a touch target.
type UITextInputOverride struct {
	State     func(ID) TextState
	Text      func(ID, int, int) string
	Insert    func(ID, string)
	Delete    func(ID)
	Select    func(ID, int, int)
	Replace   func(ID, int, int, string)
	Mark      func(ID, string, int, int)
	Finish    func(ID)
	Caret     func(ID, int) cg.CGRect
	Hit       func(ID, cg.CGPoint) int
	Selection func(ID, int, int) []cg.CGRect
}
type TextState struct {
	Length, Anchor, Caret, Start, End int
	Generation                        uintptr
}

var inputViewClass UIViewClass
var positionClass, rangeClass, selectionClass, tokenizerClass objc.Class

func inputObject(class objc.Class) NSObject {
	obj := Cast[NSObject](ID(class).Send(objc.RegisterName("new")))
	obj.AutoRelease()
	return obj
}

func position(s TextState, at int) ID {
	if at < 0 || at > s.Length || s.Generation == 0 {
		return 0
	}
	p := inputObject(positionClass)
	p.Send(objc.RegisterName("setIndex:"), at)
	p.Send(objc.RegisterName("setGeneration:"), s.Generation)
	return p.ID
}
func index(s TextState, p ID) int {
	if p == 0 || s.Generation == 0 || !objc.Send[bool](p, objc.RegisterName("isKindOfClass:"), positionClass) ||
		objc.Send[uintptr](p, objc.RegisterName("generation")) != s.Generation {
		return -1
	}
	i := objc.Send[int](p, objc.RegisterName("index"))
	if i > s.Length {
		return -1
	}
	return i
}
func textRange(s TextState, a, b int) ID {
	if min(a, b) < 0 || max(a, b) > s.Length || s.Generation == 0 {
		return 0
	}
	r := inputObject(rangeClass)
	r.Send(objc.RegisterName("setStart:"), position(s, min(a, b)))
	r.Send(objc.RegisterName("setEnd:"), position(s, max(a, b)))
	r.Send(objc.RegisterName("setEmpty:"), a == b)
	return r.ID
}
func endpoints(s TextState, r ID) (int, int) {
	if r == 0 {
		return -1, -1
	}
	return index(s, r.Send(objc.RegisterName("start"))), index(s, r.Send(objc.RegisterName("end")))
}

func ImplementTextInput(o UITextInputOverride) error {
	base := objc.GetClass("GOUIInputBase")
	positionClass, rangeClass = objc.GetClass("GOUIPosition"), objc.GetClass("GOUIRange")
	selectionClass = objc.GetClass("GOUISelectionRect")
	tokenizerClass = objc.GetClass("UITextInputStringTokenizer")
	protocol := objc.GetProtocol("UITextInput")
	if base == 0 || positionClass == 0 || rangeClass == 0 || selectionClass == 0 || tokenizerClass == 0 || protocol == nil {
		return fmt.Errorf("UIKit text input classes unavailable")
	}
	var methods []objc.MethodDef
	add := func(name string, fn any) {
		methods = append(methods, objc.MethodDef{Cmd: objc.RegisterName(name), Fn: fn})
	}
	add("canBecomeFirstResponder", func(v ID, _ SEL) bool { return o.State(v).Generation != 0 })
	add("canPerformAction:withSender:", func(v ID, _ SEL, action SEL, sender ID) bool { return false })
	add("hasText", func(v ID, _ SEL) bool { return o.State(v).Length > 0 })
	add("deleteBackward", func(v ID, _ SEL) { o.Delete(v) })
	add("insertText:", func(v ID, _ SEL, t ID) { o.Insert(v, StringFromObject(t)) })
	add("textInRange:", func(v ID, _ SEL, r ID) ID {
		a, b := endpoints(o.State(v), r)
		if a < 0 || b < a {
			return 0
		}
		t := ToNSString(o.Text(v, a, b))
		t.AutoRelease()
		return t.ID
	})
	add("replaceRange:withText:", func(v ID, _ SEL, r, t ID) {
		a, b := endpoints(o.State(v), r)
		if a >= 0 && b >= a {
			o.Replace(v, a, b, StringFromObject(t))
		}
	})
	add("selectedTextRange", func(v ID, _ SEL) ID { s := o.State(v); return textRange(s, s.Anchor, s.Caret) })
	add("setSelectedTextRange:", func(v ID, _ SEL, r ID) {
		a, b := endpoints(o.State(v), r)
		if a >= 0 && b >= 0 {
			o.Select(v, a, b)
		}
	})
	add("markedTextRange", func(v ID, _ SEL) ID { s := o.State(v); return textRange(s, s.Start, s.End) })
	add("gouiMark:start:length:", func(v ID, _ SEL, t ID, a, n uintptr) {
		if t == 0 {
			o.Finish(v)
			return
		}
		length := Cast[NSString](t).Length()
		a = min(a, length)
		o.Mark(v, StringFromObject(t), int(a), int(a+min(n, length-a)))
	})
	add("unmarkText", func(v ID, _ SEL) { o.Finish(v) })
	add("beginningOfDocument", func(v ID, _ SEL) ID { return position(o.State(v), 0) })
	add("endOfDocument", func(v ID, _ SEL) ID { s := o.State(v); return position(s, s.Length) })
	add("textRangeFromPosition:toPosition:", func(v ID, _ SEL, p, q ID) ID {
		s := o.State(v)
		return textRange(s, index(s, p), index(s, q))
	})
	add("positionFromPosition:offset:", func(v ID, _ SEL, p ID, n int) ID {
		s := o.State(v)
		i := index(s, p)
		if i < 0 {
			return 0
		}
		return position(s, i+n)
	})
	// UIKit layout directions are right, left, up, down (2..5).
	direction := func(d int) int {
		if d == 3 || d == 4 {
			return -1
		}
		return 1
	}
	add("positionFromPosition:inDirection:offset:", func(v ID, _ SEL, p ID, d, n int) ID {
		s := o.State(v)
		i := index(s, p)
		if i < 0 {
			return 0
		}
		return position(s, i+n*direction(d))
	})
	add("comparePosition:toPosition:", func(v ID, _ SEL, p, q ID) int {
		s := o.State(v)
		return min(1, max(-1, index(s, p)-index(s, q)))
	})
	add("offsetFromPosition:toPosition:", func(v ID, _ SEL, p, q ID) int {
		s := o.State(v)
		return index(s, q) - index(s, p)
	})
	add("positionWithinRange:farthestInDirection:", func(v ID, _ SEL, r ID, d int) ID {
		s := o.State(v)
		a, b := endpoints(s, r)
		if direction(d) < 0 {
			return position(s, a)
		}
		return position(s, b)
	})
	add("characterRangeByExtendingPosition:inDirection:", func(v ID, _ SEL, p ID, d int) ID {
		s := o.State(v)
		a := index(s, p)
		return textRange(s, a, a+direction(d))
	})
	add("baseWritingDirectionForPosition:inDirection:", func(v ID, _ SEL, p ID, d int) int { return -1 })
	// Plain text has no per-paragraph writing direction override.
	add("setBaseWritingDirection:forRange:", func(v ID, _ SEL, d int, r ID) {})
	add("gouiRect:range:result:", func(v ID, _ SEL, p ID, isRange int, out unsafe.Pointer) {
		s := o.State(v)
		var a, b int
		if isRange != 0 {
			a, b = endpoints(s, p)
		} else {
			a = index(s, p)
			b = a
		}
		if a < 0 || b < 0 {
			return
		}
		rect := o.Caret(v, a)
		if a != b {
			if rects := o.Selection(v, a, b); len(rects) > 0 {
				*(*cg.CGRect)(out) = rects[0]
				return
			}
			other := o.Caret(v, b)
			if other.Origin.Y == rect.Origin.Y {
				rect.Size.Width = max(rect.Origin.X+rect.Size.Width, other.Origin.X+other.Size.Width) - min(rect.Origin.X, other.Origin.X)
				rect.Origin.X = min(rect.Origin.X, other.Origin.X)
			}
		}
		*(*cg.CGRect)(out) = rect
	})
	add("gouiHit:range:character:", func(v ID, _ SEL, point unsafe.Pointer, r ID, character int) ID {
		s := o.State(v)
		at := o.Hit(v, *(*cg.CGPoint)(point))
		if r != 0 {
			a, b := endpoints(s, r)
			at = min(b, max(a, at))
		}
		if character != 0 {
			return textRange(s, at, at+1)
		}
		return position(s, at)
	})
	add("selectionRectsForRange:", func(v ID, _ SEL, r ID) ID {
		a, b := endpoints(o.State(v), r)
		var items []ID
		if a >= 0 && b > a {
			rects := o.Selection(v, a, b)
			for i, rect := range rects {
				item := inputObject(selectionClass)
				cgo.Call(message, item.ID, objc.RegisterName("setRect:"), rect)
				item.Send(objc.RegisterName("setContainsStart:"), i == 0)
				item.Send(objc.RegisterName("setContainsEnd:"), i == len(rects)-1)
				items = append(items, item.ID)
			}
		}
		return NSArrayClassId.ArrayWithObjects(items).ID
	})
	var err error
	inputViewClass.Class, err = objc.RegisterClass("GOUITextInput", base, []*objc.Protocol{protocol}, nil, methods)
	return err
}

func (v UIView) NewInputView(secure, multiline bool) UIView {
	view := inputViewClass.Alloc().InitWithFrame(v.Bounds())
	if !view.Valid() {
		return view
	}
	view.Send(objc.RegisterName("setUserInteractionEnabled:"), false)
	view.Send(objc.RegisterName("setAutoresizingMask:"), uintptr(2|16))
	view.Send(objc.RegisterName("setSecureTextEntry:"), secure)
	if secure {
		view.Send(objc.RegisterName("setAutocorrectionType:"), 1)
		view.Send(objc.RegisterName("setSpellCheckingType:"), 1)
	}
	if !multiline {
		view.Send(objc.RegisterName("setReturnKeyType:"), 9)
	}
	tokenizer := Cast[NSObject](ID(tokenizerClass).Send(NSObjectSel.Alloc).Send(objc.RegisterName("initWithTextInput:"), view.ID))
	view.Send(objc.RegisterName("setTokenizer:"), tokenizer.ID)
	tokenizer.Release()
	v.Send(objc.RegisterName("addSubview:"), view.ID)
	return view
}
func (v UIView) RemoveInputView() {
	v.Send(objc.RegisterName("setTokenizer:"), ID(0))
	v.Send(objc.RegisterName("removeFromSuperview"))
	v.Release()
}
func (v UIView) NotifyInput(text, selection bool) {
	d := v.Send(objc.RegisterName("inputDelegate"))
	if d == 0 {
		return
	}
	v.Retain()
	defer v.Release()
	delegate := Cast[NSObject](d)
	delegate.Retain()
	defer delegate.Release()
	if text {
		d.Send(objc.RegisterName("textWillChange:"), v.ID)
	}
	if selection {
		d.Send(objc.RegisterName("selectionWillChange:"), v.ID)
	}
	if selection {
		d.Send(objc.RegisterName("selectionDidChange:"), v.ID)
	}
	if text {
		d.Send(objc.RegisterName("textDidChange:"), v.ID)
	}
}

type UIKey struct{ NSObject }
type UIKeyModifierFlags uintptr

const (
	UIKeyModifierShift     UIKeyModifierFlags = 1 << 17
	UIKeyModifierControl   UIKeyModifierFlags = 1 << 18
	UIKeyModifierAlternate UIKeyModifierFlags = 1 << 19
	UIKeyModifierCommand   UIKeyModifierFlags = 1 << 20
)

var UIKeySel struct {
	Key, KeyCode, ModifierFlags, Characters, CharactersIgnoringModifiers objc.SEL
	PressesBegan, PressesEnded, PressesCancelled                         objc.SEL
}

func initUIKey() {
	s := &UIKeySel
	s.Key = objc.RegisterName("key")
	s.KeyCode = objc.RegisterName("keyCode")
	s.ModifierFlags = objc.RegisterName("modifierFlags")
	s.Characters = objc.RegisterName("characters")
	s.CharactersIgnoringModifiers = objc.RegisterName("charactersIgnoringModifiers")
	s.PressesBegan = objc.RegisterName("pressesBegan:withEvent:")
	s.PressesEnded = objc.RegisterName("pressesEnded:withEvent:")
	s.PressesCancelled = objc.RegisterName("pressesCancelled:withEvent:")
}

func (k UIKey) KeyCode() uintptr { return objc.Send[uintptr](k.ID, UIKeySel.KeyCode) }
func (k UIKey) ModifierFlags() UIKeyModifierFlags {
	return objc.Send[UIKeyModifierFlags](k.ID, UIKeySel.ModifierFlags)
}
func (k UIKey) Characters() string { return StringFromObject(k.Send(UIKeySel.Characters)) }
func (k UIKey) CharactersIgnoringModifiers() string {
	return StringFromObject(k.Send(UIKeySel.CharactersIgnoringModifiers))
}

// Forward only unhandled presses. UIKit can deliver keyboard and other
// presses together. Continuous analog changes retain the superclass behavior.
func keyPressMethods(handle func(UIViewController, UIKey, bool) bool) []objc.MethodDef {
	var methods []objc.MethodDef
	for _, sel := range []objc.SEL{UIKeySel.PressesBegan, UIKeySel.PressesEnded, UIKeySel.PressesCancelled} {
		methods = append(methods, objc.MethodDef{Cmd: sel, Fn: func(self ID, cmd SEL, presses, event ID) {
			controller := Cast[UIViewController](self)
			controller.Retain()
			defer controller.Release()
			all := Cast[NSSet](presses).AllObjects()
			for i := uintptr(0); i < all.Count(); i++ {
				press := all.ObjectAtIndex(i)
				key := Cast[UIKey](press.Send(UIKeySel.Key))
				if key.Valid() && handle(controller, key, cmd == UIKeySel.PressesBegan) {
					continue
				}
				pending := presses
				if all.Count() > 1 {
					pending = NSSetClassId.SetWithObject(press).ID
				}
				objc.SendSuper[uintptr](self, cmd, pending, event)
			}
		}})
	}
	return methods
}
