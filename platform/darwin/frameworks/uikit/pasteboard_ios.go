package uikit

import (
	"github.com/ebitengine/purego/objc"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/foundation"
)

type UIPasteboardClass struct{ NSObjectClass }
type UIPasteboard struct{ NSObject }

var UIPasteboardClassId UIPasteboardClass
var UIPasteboardSel struct {
	GeneralPasteboard, ChangeCount, String, SetString, HasStrings, DataForType, SetItems objc.SEL
}

func initUIPasteboard() {
	UIPasteboardClassId.Class = objc.GetClass("UIPasteboard")
	UIPasteboardSel.GeneralPasteboard = objc.RegisterName("generalPasteboard")
	UIPasteboardSel.ChangeCount = objc.RegisterName("changeCount")
	UIPasteboardSel.String = objc.RegisterName("string")
	UIPasteboardSel.SetString = objc.RegisterName("setString:")
	UIPasteboardSel.HasStrings = objc.RegisterName("hasStrings")
	UIPasteboardSel.DataForType = objc.RegisterName("dataForPasteboardType:")
	UIPasteboardSel.SetItems = objc.RegisterName("setItems:options:")
}

func (c UIPasteboardClass) GeneralPasteboard() UIPasteboard {
	return Cast[UIPasteboard](c.Send(UIPasteboardSel.GeneralPasteboard))
}

func (p UIPasteboard) ChangeCount() NSInteger {
	return objc.Send[NSInteger](p.ID, UIPasteboardSel.ChangeCount)
}

func (p UIPasteboard) String() NSString { return Cast[NSString](p.Send(UIPasteboardSel.String)) }

func (p UIPasteboard) HasStrings() bool { return objc.Send[bool](p.ID, UIPasteboardSel.HasStrings) }

func (p UIPasteboard) SetString(s NSString) { p.Send(UIPasteboardSel.SetString, s.ID) }

func (p UIPasteboard) DataForType(typ NSString) NativeData {
	return Cast[NativeData](p.Send(UIPasteboardSel.DataForType, typ.ID))
}

func (p UIPasteboard) SetItems(items NSArray, options NSDictionary) {
	p.Send(UIPasteboardSel.SetItems, items.ID, options.ID)
}
