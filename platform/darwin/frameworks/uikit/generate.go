//go:build ignore

package main

import "github.com/golang-gui/goui/internal/nativegen"

func main() {
	nativegen.Main("platform/darwin/frameworks/uikit", map[string]string{
		"protocols.m": `#import <UIKit/UIKit.h>
// A Go-created class does not cause Clang to emit SDK protocol definitions.

__attribute__((constructor)) static void referenceProtocols(void) {
    Protocol * volatile protocols[] = {
        @protocol(UIApplicationDelegate),
        @protocol(UIWindowSceneDelegate),
    };
    (void)protocols;
}
// UIKit's native ABI passes points and ranges by value and returns CGRect
// in FP registers. Keep the structure ABI in the SDK translation unit.
#import <objc/message.h>
#import <objc/runtime.h>

__attribute__((constructor)) static void referenceTextInput(void) {
    Protocol * volatile protocols[] = { @protocol(UITextInput), @protocol(UIKeyInput) };
    (void)protocols;
}

@interface GOUIPosition : UITextPosition
@property(nonatomic) NSInteger index;
@property(nonatomic) NSUInteger generation;
@end
@implementation GOUIPosition
@end

@interface GOUIRange : UITextRange
@property(nonatomic, strong) UITextPosition *start;
@property(nonatomic, strong) UITextPosition *end;
@property(nonatomic, getter=isEmpty) BOOL empty;
@end
@implementation GOUIRange
@synthesize start = _start, end = _end, empty = _empty;
@end

@interface GOUIInputBase : UIView
@property(nonatomic, weak) id<UITextInputDelegate> inputDelegate;
@property(nonatomic, copy) NSDictionary *markedTextStyle;
@property(nonatomic, strong) UITextInputStringTokenizer *tokenizer;
@property(nonatomic, getter=isSecureTextEntry) BOOL secureTextEntry;
@property(nonatomic) UIReturnKeyType returnKeyType;
@property(nonatomic) UITextAutocorrectionType autocorrectionType;
@property(nonatomic) UITextSpellCheckingType spellCheckingType;
@property(nonatomic) UITextAutocapitalizationType autocapitalizationType;
@end

static CGRect queryRect(id view, id position, int range) {
    CGRect result = {0};
    ((void (*)(id, SEL, id, NSInteger, CGRect *))objc_msgSend)(view,
        sel_registerName("gouiRect:range:result:"), position, range, &result);
    return result;
}
static id hit(id view, CGPoint point, id range, NSInteger character) {
    return ((id (*)(id, SEL, CGPoint *, id, NSInteger))objc_msgSend)(view,
        sel_registerName("gouiHit:range:character:"), &point, range, character);
}

@implementation GOUIInputBase
- (void)setMarkedText:(NSString *)text selectedRange:(NSRange)sel {
    ((void (*)(id, SEL, id, NSUInteger, NSUInteger))objc_msgSend)(self,
        sel_registerName("gouiMark:start:length:"), text, sel.location, sel.length);
}
- (CGRect)caretRectForPosition:(UITextPosition *)p { return queryRect(self, p, 0); }
- (CGRect)firstRectForRange:(UITextRange *)r { return queryRect(self, r, 1); }
- (UITextPosition *)closestPositionToPoint:(CGPoint)p { return hit(self, p, nil, 0); }
- (UITextPosition *)closestPositionToPoint:(CGPoint)p withinRange:(UITextRange *)r { return hit(self, p, r, 0); }
- (UITextRange *)characterRangeAtPoint:(CGPoint)p { return hit(self, p, nil, 1); }
@end

@interface GOUISelectionRect : UITextSelectionRect
@property(nonatomic) CGRect rect;
@property(nonatomic) BOOL containsStart;
@property(nonatomic) BOOL containsEnd;
@end
@implementation GOUISelectionRect
@synthesize rect = _rect, containsStart = _containsStart, containsEnd = _containsEnd;
- (NSWritingDirection)writingDirection { return NSWritingDirectionNatural; }
- (BOOL)isVertical { return NO; }
@end
`,
	})
}
