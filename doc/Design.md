# GOUI Design Principles

This document records the core design principles of GOUI. It is not an API
reference and should not be treated as an implementation checklist. Its purpose
is to help human contributors and AI agents make consistent design decisions as
the project evolves.

## Core Thesis

GOUI aims to keep the kernel small, give applications room to choose their
own behavior, and remain maintainable by one person over the long term.

GOUI is built around a clear three-layer architecture:

- platform: low-level platform facts and native integration.
- gui: an imperative widget kernel.
- ui: a declarative view layer built on top of gui.

The layers are intentionally separate. This increases short-term implementation
work, but it keeps responsibilities explicit and makes the system easier to
reason about, test, and extend.

The design favors clarity over cleverness. GOUI should not force Go to imitate
GTK, Qt, SwiftUI, Flutter, or the web. It may learn from them, but the final
shape must fit Go's language model: explicit data flow, simple interfaces,
ordinary values, and minimal hidden behavior.

## Small Kernel and Orthogonal Composition

As the component library grows, the concepts needed to understand the kernel
should stay roughly stable. Prefer adding a feature by composing existing
capabilities. Extend the kernel when a real use case exposes a gap in a shared
contract. Weigh the benefit against the dependencies, platform work, and
regression tests that a maintainer will have to carry forward.

### Mechanisms, policies, and components

A **mechanism** provides a general operation, such as propagating an event or
changing focus. A **policy** decides when and how to use it, such as choosing
where Tab moves focus. A **component** combines mechanisms and policies to
deliver a complete interaction. These responsibilities can live in the same
package or type.

Keep decisions with the object that has the information to make them. For
example, an editor knows which caret rectangle matters. A policy can decide
when to bring it into view and when to respect a user's intervening scroll.
The scrolling container knows which offsets it can reach. Sharing the intent
to reveal a rectangle lets each part keep its own state and rules.

### Defaults and independent use

Standard components should work with sensible defaults. Give applications a
way to replace or disable a policy when a concrete workflow requires it.
Keep reusable capabilities available to custom controls through the same
public contracts that built-in controls use.

For example, a `ScrollView` supplies standard scroll bars. An application can
also bind a document overview to one axis through `ScrollClient`. The overview
requests positions and receives the actual scroll metrics. The view retains
authority over the offset and the application owns the overview. Disconnecting
the binding leaves ordinary scrolling intact.

### Choosing an abstraction

Use functions for calculations and plain structs for state with a clear
owner. Compose them directly. Use a signal for a change that others need to
observe and a small interface when a consumer needs interchangeable behavior.
An `EventController` can add an interaction without adding a method to every
`Widget`. Introduce a coordinator only when several objects need shared
ordering or lifecycle management and its ownership is clear.

An independent responsibility can fit in a private function. Giving each
policy a public switch or each responsibility a service adds concepts that
callers and maintainers have to learn.

### Evaluating complexity

Consider how a feature will change over its lifetime. **Independence** means
removing it leaves unrelated behavior intact. **Locality** means changing
its rules touches the objects that own them. **Substitutability** lets a
custom implementation participate through the documented contract.
**Composability** lets independently designed features work together without
special cases for each pairing. For example, a widget can draw with `Painter`
in local coordinates whether it appears in a scrolling view or a fixed layout.

Finally, consider **cognitive cost**. A developer writing a simple custom
control should be able to understand its input, painting, and lifetime
without first learning the protocols of advanced components. File counts,
line counts, and API counts alone cannot measure that cost.

## Cross-platform Scope

GOUI shares a GUI kernel and composable components across platforms. It does not
promise that one application entry point, lifecycle, navigation model, or complete
view tree will fit both desktop and mobile. Applications may provide separate
desktop and mobile views while sharing business logic, state, and suitable
components. Platform and window-size conditions are legitimate application design
choices, not evidence that the framework has failed.

Design from concrete native workflows in each environment before extracting a
common contract. Mobile must not be an accumulation of exceptions to desktop
interfaces. Desktop must not acquire unnecessary lifecycle or startup machinery
solely to resemble mobile. Different entry points and presentation hosts may use
the same widget tree, layout, painting, event interpretation, signals, and
declarative reconciliation mechanisms.

GUI adaptation should provide coherent shared semantics where they exist. It
does not need to erase every platform difference. Window management, navigation,
and application lifetime may have distinct APIs. Do not preserve a universal
interface through empty implementations, fabricated success, or changed meaning;
do not restrict all platforms to their lowest common denominator either.

Reporting platform facts does not require exposing every native detail publicly.
Keep implementation details inside native bindings and backends unless GUI or
application code has a demonstrated need for them. Concentrate necessary
adaptation at platform integration and interaction boundaries rather than making
ordinary widgets repeatedly query platform names or capabilities.

An unstable API may be redesigned when real workflows and native contracts show
that its boundary is wrong. Existing code is not proof that a contract should
remain, and hypothetical portability is not sufficient reason for a rewrite.
Review changes from both desktop and mobile perspectives. Build, ABI, and runtime
validation establish technical feasibility, not a complete mobile GUI product.
Use a small real application to prove interaction and lifecycle behavior before
making broader support commitments. See [Mobile API Review](PlanMobileAPI.md).

## Layer Responsibilities

The platform layer exposes platform facts. It creates windows, event loops,
graphics backends, typography contexts, and native input events. It should avoid
GUI policy. For example, platform should report pointer, wheel, key, focus,
paint, size, and scale events, but it should not decide widget hover state,
button behavior, layout, or declarative updates.

The gui layer is the imperative widget kernel. It owns windows, widgets, layout,
painting, event dispatch, event controllers, focus state, lifecycle, signals,
and semantic snapshots. It is the stable middle layer that proves the platform
layer is usable and gives the declarative layer a reliable target.

The ui layer is declarative. It describes what the interface should look like and
updates the gui widget tree accordingly. It should remain thin. It should reuse
gui widgets, setters, layout, painting, event dispatch, and signals instead of
creating a parallel GUI framework.

## Platform Principles

Platform APIs should be minimal and factual. They should expose what the
operating system provides, normalize only what is necessary, and avoid guessing
high-level GUI meaning too early.

Platform objects are thread-affine unless explicitly documented otherwise.
Cross-thread interaction should go through the event loop posting mechanism.
This keeps platform integration predictable and avoids implicit queued behavior
in higher layers.

Platform changes should be verified before higher layers depend on them. A new
input event, rendering primitive, or window capability should first be validated
at the platform level, then integrated into gui, and only then exposed through
ui when needed.

## GUI Principles

The gui layer is not merely an implementation detail, but it is not the primary
application authoring surface either. Most application code should use ui.
Complex custom controls may use gui directly.

Window is not a Widget. A window is a host for a widget tree and a boundary to
the native platform window. It owns painting, event dispatch, lifecycle, and
resources that are scoped to the native window.

Widget and Container are separate concepts. A widget is a node in the visual and
semantic tree. A container is a widget that can own child widgets. Not every
widget should carry container semantics.

WidgetBase is a helper for implementing widgets. It may centralize common tree,
state, layout, painting, event-controller, focus, and lifecycle behavior, but it
should not become an inheritance system. GOUI should use Go embedding and small
interfaces pragmatically, without pretending Go has virtual classes.

GUI state should be ordinary Go state unless a stronger abstraction is proven
necessary. MVP does not need a property system. Setters are enough when they
perform the required layout, paint, semantic, or signal notifications.

## Signals

Signals are the unified notification mechanism of the gui layer.

GOUI should not provide both signal-style connections and SetOnXXX-style single
callback APIs for the same GUI event. Two parallel mechanisms create ambiguity:
which one should users choose, which one wins, and how do internal controls,
debuggers, automation tools, and external listeners coexist?

Signals are more general and therefore the preferred GUI mechanism. They support
multiple listeners, independent disconnection, temporary blocking, and lifecycle
management through handles.

The declarative ui layer may expose OnXXX chain methods, but those methods are
declarative syntax, not a separate event model. Internally they may connect to
gui signals and manage handles through the ui reconciliation mechanism.

Signals should be used where meaningful semantic notifications exist. GOUI
should avoid turning every field into a property-changed signal. A small number
of important notifications is better than a large reactive surface that is hard
to reason about.

## Event Dispatch Principles

Real input and simulated input must use the same path. Automation and AI-driven
interaction should dispatch platform events into windows, not bypass behavior
through helper methods such as direct click-by-id actions.

The event path is platform event, Window.DispatchEvent, EventDispatcher,
EventController, widget state or signal, layout or paint, semantic snapshot.
This path is central to correctness.

EventDispatcher owns hit testing, propagation paths, and propagation phases.
EventController interprets input into widget-specific behavior and semantic
signals. Widgets and applications should normally care about semantic signals,
not raw platform events.

Propagation should stay explicit. Hidden queued event handling, implicit async
delivery, and action side channels should be avoided unless there is a strong
reason to add them.

## Declarative UI Principles

The declarative layer should be a small adapter over gui, not a second widget
system.

View values describe UI structure. Root reconciles those values into a gui
widget tree. Within each mounting target, a non-empty ID plus concrete view type
provides stable identity; views without an ID use the existing positional/type
fallback. IDs are not global ownership keys. Cross-root transfer is explicit,
not inferred from matching IDs. See [Widget Identity](DesignWidgetIdentity.md).

The declarative syntax should be Go-friendly. Chain methods are acceptable when
they produce clearer code than struct literals. The API should avoid embedded
Props structures and abstractions that exist only to mimic other languages.

Self-reference is not banned outright. A generic base whose chain methods return
the concrete `*T` (through a `Self` back-pointer) is an acceptable, deliberate
exception when it removes real duplication of shared modifiers across controls,
provided its one unsafe edge — the `Self` wiring done at construction — is fenced
by a panic-on-nil guard plus a test. The line is payoff-with-guardrails, not
self-reference for its own sake or to mimic another language. See
`doc/DesignUI.md` §3 for the concrete `viewBase` / `ViewBase[T]` design.

The declarative layer should hide signal handles from normal application code.
Application authors should write OnXXX callbacks and request updates. The ui
runtime should manage signal connection lifetimes internally.

Declarative updates should be explicit. State can be ordinary Go variables.
When state changes, code requests an update. A full reactive state system,
automatic dependency tracking, and property binding are not required for MVP and
should not be introduced prematurely.

## Layout and Painting Principles

Layout algorithms should be separate from widgets where practical. A layout
manager should operate on measurable and arrangeable children, not on full
widget objects. This keeps layout reusable and limits dependencies.

Measure and arrange are distinct phases. Measure computes desired size under
constraints. Arrange assigns final rectangles. Painting uses the assigned
rectangles.

Widget rectangles are parent-local. Semantic snapshots expose window-local
absolute bounds, because automation and AI agents should not need to reconstruct
the widget tree geometry manually.

Painting should use widget-local coordinates. Parent painting should translate
and clip child painters so custom controls can draw relative to their own origin.

## Lifecycle and Resource Ownership

Window owns the final fallback lifecycle of its widget tree and window-scoped
resources. Widgets should release resources as early as they safely can, but
window destruction must be able to clean up what remains.

Mount and unmount describe tree attachment. They should be precise about when
Parent, Root, and Window are still valid. Resource cleanup should not depend on
ambiguous ordering.

Declarative roots should clean up their own signal handles and reconciliation
state. They should not steal ownership of gui widget destruction from the
window.

## Text and Input Principles

Text input is not just key handling. Key events, text editing, IME composition,
clipboard, selection, caret geometry, focus, platform keyboard state, and
accessibility all interact. These concerns should be added incrementally and
only at the layer where they belong.

Pure key and pointer events belong in platform and gui. Text input and IME
composition require a more careful design and should not be forced into the same
event model prematurely.

Declarative text controls must eventually distinguish controlled and
uncontrolled behavior. If a view explicitly provides text, the widget is driven
by external state. If it does not, the widget may preserve internal editing
state. This should be designed deliberately rather than accidentally.

## Style and Settings Principles

Style should affect drawing, not replace widget behavior. It should be small,
value-oriented, and easy to reason about.

System settings such as dark mode, accent colors, double-click interval, cursor
behavior, and platform conventions belong below or at the gui boundary, not in
application code. Platform-specific reading and change notification should be
implemented in platform and consumed by gui.

GOUI should learn from CSS, but it should not become CSS. A widget resolves its
own StyleName; parents do not implicitly supply child styles. Application rules
override the complete Basic fallback. Browser compatibility, selector complexity,
tree-level cascading and local style-sheet inheritance are not current contracts.

## Semantic and AI Integration Principles

Semantic snapshots are part of the core architecture, not an afterthought. A
widget tree should be inspectable in terms of roles, names, text, bounds,
visibility, focus, and supported actions.

AI and automation should interact with the application through the same event
path as users. They may use semantic snapshots to decide what to do, but the
operation itself should be expressed as platform input events dispatched to a
window.

Clear architecture improves AI correctness. When each layer has a narrow role,
AI agents are less likely to modify the wrong subsystem or create shortcuts that
work in one test but violate the design.

## Evolution Principles

Prefer small, verifiable steps. Platform additions, gui integration, and ui
exposure should be implemented and tested separately when possible.

Do not add abstractions because another toolkit has them. Add them when GOUI has
a concrete need and the abstraction reduces complexity in Go.

Avoid parallel APIs for the same concept. If one mechanism is more general and
fits the architecture, prefer one clear mechanism over two partially overlapping
ones.

Keep MVP conclusions stable. The project has already validated the core
architecture: platform adaptation works, the imperative gui layer is useful, and
Go can express a simple declarative UI through chainable view values. Future
work should build on this foundation rather than reopen settled decisions
without strong evidence.

When tradeoffs appear, choose the design that makes ownership, event flow,
threading, and lifecycle easier to explain. A design that is easy to explain is
usually easier for both humans and AI agents to implement correctly.
