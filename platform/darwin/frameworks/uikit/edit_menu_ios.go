package uikit

import (
	"github.com/ebitengine/purego/objc"
	"github.com/goexlib/cgo"
	cg "github.com/golang-gui/goui/platform/darwin/frameworks/core_graphics"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/foundation"
)

type UIEditMenuInteraction struct{ NSObject }
type UIEditMenuInteractionClass struct{ NSObjectClass }
type UIEditMenuConfiguration struct{ NSObject }
type UIEditMenuConfigurationClass struct{ NSObjectClass }
type UIMenu struct{ NSObject }
type UIMenuClass struct{ NSObjectClass }

var UIEditMenuInteractionClassId UIEditMenuInteractionClass
var UIEditMenuConfigurationClassId UIEditMenuConfigurationClass
var UIMenuClassId UIMenuClass
var UIEditMenuSel struct {
	Init, Present, Dismiss, Configuration, Suggested, WillDismiss                     objc.SEL
	AddInteraction, RemoveInteraction, CanBecome, Become, Resign, IsFirst, CanPerform objc.SEL
	Cut, Copy, Paste, SelectAll, MenuWithChildren, Children, Action                   objc.SEL
}

func initUIEditMenu() {
	UIEditMenuInteractionClassId.Class = objc.GetClass("UIEditMenuInteraction")
	UIEditMenuConfigurationClassId.Class = objc.GetClass("UIEditMenuConfiguration")
	UIMenuClassId.Class = objc.GetClass("UIMenu")
	s := &UIEditMenuSel
	s.Init = objc.RegisterName("initWithDelegate:")
	s.Present = objc.RegisterName("presentEditMenuWithConfiguration:")
	s.Dismiss = objc.RegisterName("dismissMenu")
	s.Configuration = objc.RegisterName("configurationWithIdentifier:sourcePoint:")
	s.Suggested = objc.RegisterName("editMenuInteraction:menuForConfiguration:suggestedActions:")
	s.WillDismiss = objc.RegisterName("editMenuInteraction:willDismissMenuForConfiguration:animator:")
	s.AddInteraction = objc.RegisterName("addInteraction:")
	s.RemoveInteraction = objc.RegisterName("removeInteraction:")
	s.CanBecome = objc.RegisterName("canBecomeFirstResponder")
	s.Become = objc.RegisterName("becomeFirstResponder")
	s.Resign = objc.RegisterName("resignFirstResponder")
	s.IsFirst = objc.RegisterName("isFirstResponder")
	s.CanPerform = objc.RegisterName("canPerformAction:withSender:")
	s.Cut = objc.RegisterName("cut:")
	s.Copy = objc.RegisterName("copy:")
	s.Paste = objc.RegisterName("paste:")
	s.SelectAll = objc.RegisterName("selectAll:")
	s.MenuWithChildren = objc.RegisterName("menuWithChildren:")
	s.Children = objc.RegisterName("children")
	s.Action = objc.RegisterName("action")
}

func (c UIEditMenuInteractionClass) New(delegate UIView) UIEditMenuInteraction {
	return Cast[UIEditMenuInteraction](c.Alloc().Send(UIEditMenuSel.Init, delegate.ID))
}

func (c UIEditMenuConfigurationClass) Configuration(point cg.CGPoint) UIEditMenuConfiguration {
	return Cast[UIEditMenuConfiguration](cgo.CallRet[ID](message, c.Class, UIEditMenuSel.Configuration, ID(0), point))
}

func (i UIEditMenuInteraction) Present(config UIEditMenuConfiguration) {
	i.Send(UIEditMenuSel.Present, config.ID)
}

func (i UIEditMenuInteraction) Dismiss() { i.Send(UIEditMenuSel.Dismiss) }

func (v UIView) AddInteraction(i UIEditMenuInteraction) { v.Send(UIEditMenuSel.AddInteraction, i.ID) }
func (v UIView) RemoveInteraction(i UIEditMenuInteraction) {
	v.Send(UIEditMenuSel.RemoveInteraction, i.ID)
}
func (r UIResponder) BecomeFirstResponder() bool { return objc.Send[bool](r.ID, UIEditMenuSel.Become) }
func (r UIResponder) ResignFirstResponder() bool { return objc.Send[bool](r.ID, UIEditMenuSel.Resign) }
func (r UIResponder) IsFirstResponder() bool     { return objc.Send[bool](r.ID, UIEditMenuSel.IsFirst) }

func (c UIMenuClass) MenuWithChildren(children NSArray) UIMenu {
	return Cast[UIMenu](c.Send(UIEditMenuSel.MenuWithChildren, children.ID))
}

// FindCommand preserves UIKit's standard command objects, including commands
// nested in inline submenus.
func FindCommand(elements NSArray, action SEL) ID {
	for i, n := uintptr(0), elements.Count(); i < n; i++ {
		item := Cast[NSObject](elements.ObjectAtIndex(i))
		if item.RespondsToSelector("children") {
			if cmd := FindCommand(Cast[NSArray](item.Send(UIEditMenuSel.Children)), action); cmd != 0 {
				return cmd
			}
		} else if item.RespondsToSelector("action") && objc.Send[SEL](item.ID, UIEditMenuSel.Action) == action {
			return item.ID
		}
	}
	return 0
}

type UIViewEditMenuOverride struct {
	CanBecome   func(UIView) bool
	CanPerform  func(UIView, SEL, ID) bool
	Perform     func(UIView, SEL)
	Suggested   func(UIView, UIEditMenuInteraction, NSArray) UIMenu
	WillDismiss func(UIView, UIEditMenuInteraction)
}

func (o *UIViewEditMenuOverride) methods() []objc.MethodDef {
	s := UIEditMenuSel
	methods := []objc.MethodDef{
		{Cmd: s.CanBecome, Fn: func(self ID, _ SEL) bool { return o.CanBecome(Cast[UIView](self)) }},
		{Cmd: s.CanPerform, Fn: func(self ID, _ SEL, action SEL, sender ID) bool {
			return o.CanPerform(Cast[UIView](self), action, sender)
		}},
		{Cmd: s.Suggested, Fn: func(self ID, _ SEL, interaction, config, actions ID) ID {
			return o.Suggested(Cast[UIView](self), Cast[UIEditMenuInteraction](interaction), Cast[NSArray](actions)).ID
		}},
		{Cmd: s.WillDismiss, Fn: func(self ID, _ SEL, interaction, config, animator ID) {
			o.WillDismiss(Cast[UIView](self), Cast[UIEditMenuInteraction](interaction))
		}},
	}
	for _, action := range []SEL{s.Cut, s.Copy, s.Paste, s.SelectAll} {
		methods = append(methods, objc.MethodDef{Cmd: action, Fn: func(self ID, cmd SEL, sender ID) {
			o.Perform(Cast[UIView](self), cmd)
		}})
	}
	return methods
}
