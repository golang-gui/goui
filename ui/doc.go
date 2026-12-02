// Package ui implements GOUI's declarative view layer.
//
// It is a thin adapter over package gui. Application code describes windows and
// widgets with ordinary Go values and chainable methods, then ui reconciles
// those values into gui windows and widgets.
//
// View types describe view-tree nodes or top-level presentation hosts. Decl
// types describe commands, bindings, behaviors, menu entries, or child placement
// consumed by an owning view; they are not independent view-tree nodes.
package ui
