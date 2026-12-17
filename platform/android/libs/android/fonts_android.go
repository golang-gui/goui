package android

import "github.com/goexlib/cgo"

// Font APIs in libandroid are available from API 29.
var (
	aSystemFontIteratorOpen  = libandroid.NewSymbol("ASystemFontIterator_open")
	aSystemFontIteratorNext  = libandroid.NewSymbol("ASystemFontIterator_next")
	aSystemFontIteratorClose = libandroid.NewSymbol("ASystemFontIterator_close")
	aFontGetFontFilePath     = libandroid.NewSymbol("AFont_getFontFilePath")
	aFontGetCollectionIndex  = libandroid.NewSymbol("AFont_getCollectionIndex")
	aFontClose               = libandroid.NewSymbol("AFont_close")
	aFontMatcherCreate       = libandroid.NewSymbol("AFontMatcher_create")
	aFontMatcherDestroy      = libandroid.NewSymbol("AFontMatcher_destroy")
	aFontMatcherSetStyle     = libandroid.NewSymbol("AFontMatcher_setStyle")
	aFontMatcherMatch        = libandroid.NewSymbol("AFontMatcher_match")
)

type SystemFontIterator uintptr
type Font uintptr
type FontMatcher uintptr

func OpenSystemFontIterator() SystemFontIterator {
	return cgo.CallRet[SystemFontIterator](aSystemFontIteratorOpen.Addr())
}
func (i SystemFontIterator) Next() Font { return cgo.CallRet[Font](aSystemFontIteratorNext.Addr(), i) }
func (i SystemFontIterator) Close()     { cgo.Call(aSystemFontIteratorClose.Addr(), i) }
func (f Font) FilePath() string {
	return cgo.GoString(cgo.CallRet[cgo.Pointer](aFontGetFontFilePath.Addr(), f))
}
func (f Font) CollectionIndex() int {
	return int(cgo.CallRet[uintptr](aFontGetCollectionIndex.Addr(), f))
}
func (f Font) Close()                { cgo.Call(aFontClose.Addr(), f) }
func CreateFontMatcher() FontMatcher { return cgo.CallRet[FontMatcher](aFontMatcherCreate.Addr()) }
func (m FontMatcher) Destroy()       { cgo.Call(aFontMatcherDestroy.Addr(), m) }
func (m FontMatcher) SetStyle(weight uint16, italic bool) {
	cgo.Call(aFontMatcherSetStyle.Addr(), m, weight, cgo.CBool(italic))
}
func (m FontMatcher) Match(family string, text []uint16) Font {
	return cgo.CallRet[Font](aFontMatcherMatch.Addr(), m, cgo.CStringTemp(family), cgo.CSlice(text), uint32(len(text)), uintptr(0))
}
