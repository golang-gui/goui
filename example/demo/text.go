package main

import (
	"fmt"
	"strings"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/example/demo/resource"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/mlang"
	"github.com/golang-gui/goui/ui"
	wui "github.com/golang-gui/goui/widgets/ui"
)

// textDemo owns this feature for the lifetime of the gallery.
// host is borrowed for shared assets and application operations.
type textDemo struct {
	events       map[*ui.TextModel]*textEvents
	host         *demo
	text         *ui.TextModel
	textSample   ui.State[int]
	extraText    [3]*ui.TextModel
	textRevision uint64
	selection    ui.State[ui.TextSelection]
	readonly     ui.State[bool]
	wrap         ui.State[bool]
	inputs       *textInputs
	inputWidth   float32
}

func (d *textDemo) View() ui.View { return ui.Build(d.view) }

func (d *textDemo) view() ui.View {
	model := d.editorModel()
	labels := []mlang.Getter{resource.RegularText, resource.LargeDocument, resource.LongJSON, resource.MixedScripts}
	items := make([]*ui.MenuItemDecl, len(labels))
	for i, label := range labels {
		items[i] = ui.MenuItem(label(), func() { d.selectTextSample(i) })
	}
	wrap := ui.WrapNone
	if d.wrap.Get() {
		wrap = ui.WrapWordChar
	}
	return fullPage("text", resource.Text(), resource.TextHint()+" "+resource.TextMultiClickHint()+" "+resource.PlaceholderHint(),
		wui.HSplit(
			// Keep the scrollbar clear of the split handle's 2 DIP overlap.
			ui.VBox(ui.ScrollView(d.inputs.View()).Direction(ui.ScrollVertical).ID("input-examples-scroll")).
				CrossAlign(layout.CrossStretch).Paddings(geometry.Insets{Right: 2}).MinWidth(220),
			d.editorView(model, labels, items, wrap),
		).ID("text-panes").StartSize(d.inputWidth).OnResize(func(start, _ float32) { d.inputWidth = start }).MainWeight(1),
	)
}

func (d *textDemo) editorView(model *ui.TextModel, labels []mlang.Getter, items []*ui.MenuItemDecl, wrap ui.WrapMode) ui.View {
	return ui.VBox(
		ui.TextInput().ID("single-input").BindText(&d.host.input).Placeholder(resource.InputPlaceholder()).OnSubmit(func() { d.host.report(fmt.Sprintf(resource.Submitted(), d.host.input.Get())) }),
		ui.HWrap(
			ui.MenuButton(fmt.Sprintf(resource.TextSampleFormat(), labels[d.textSample.Get()]())).ID("text-samples").Tooltip(resource.TextSamplesHint()).Menu(items...),
			wui.Switch(resource.Wrap()).ID("text-wrap").Checked(d.wrap.Get()).OnChange(func(v bool) { d.wrap.Set(v) }),
			wui.Switch(resource.ReadOnly()).ID("text-readonly").Checked(d.readonly.Get()).OnChange(func(v bool) { d.readonly.Set(v) }),
			ui.Build(func() ui.View {
				return ui.HBox(
					ui.Button(resource.Undo()).ID("text-undo").Enabled(!d.readonly.Get() && model.CanUndo()).OnClick(func() { d.editorHistory(false) }),
					ui.Button(resource.Redo()).ID("text-redo").Enabled(!d.readonly.Get() && model.CanRedo()).OnClick(func() { d.editorHistory(true) }),
				).Spacing(12)
			}).Observe(d.events[model]),
		).Spacing(12).LineSpacing(8),
		ui.ScrollView(ui.TextView().ID("editor").Model(model).Placeholder(resource.EditorPlaceholder()).WrapMode(wrap).ReadOnly(d.readonly.Get()).Padding(12).
			BindSelection(&d.selection)).Style("text-view").MainWeight(1),
		ui.Build(func() ui.View {
			return ui.Label(fmt.Sprintf(resource.TextSampleStats(), model.Len(), model.LineCount(), d.selection.Get())).ID("text-stats").WrapMode(gui.WrapWordChar)
		}).Observe(d.events[model]),
	).Spacing(12).CrossAlign(layout.CrossStretch).Paddings(geometry.Insets{Left: 12})
}

func (d *textDemo) editorModel() *ui.TextModel {
	if d.textSample.Get() == 0 {
		return d.text
	}
	return d.extraText[d.textSample.Get()-1]
}

func (d *textDemo) selectTextSample(index int) {
	if index < 0 || index > len(d.extraText) || index == d.textSample.Get() {
		return
	}
	// Build only declares the current model. Generate each extra sample once,
	// on explicit selection, and retain its independent editing history.
	if index > 0 && d.extraText[index-1] == nil {
		d.extraText[index-1] = ui.NewTextModel(editorSample(index))
		d.events[d.extraText[index-1]] = &textEvents{model: d.extraText[index-1]}
	}
	d.textSample.Set(index)
	d.selection.Set(ui.TextSelection{})
}

func editorSample(index int) string {
	// Keep the same itinerary across languages for comparing paragraph direction,
	// fallback fonts and caret movement at script boundaries.
	if index == 3 {
		return "東京 → 서울 → 上海     08:30\n" +
			"القاهرة إلى دبي   •   الرحلة GO 285   •   ١٤:٣٠\n" +
			"دبي\n" +
			"Paris → Montréal     Café / Cafe\u0301 ☕\n" +
			"Москва → Αθήνα     19:45\n" +
			"✈️  GO 285   ·   البوابة B12   ·   登机口 B12   ·   Gate B12"
	}
	if index == 2 {
		return `{"sample":"long-line","payload":"` + strings.Repeat("AbCdEf0123456789", 65536) + `","end":"End of sample"}`
	}
	var text strings.Builder
	text.Grow(2 << 20)
	text.WriteString("{\n  \"entries\": [\n")
	for i := range 10000 {
		if i > 0 {
			text.WriteString(",\n")
		}
		fmt.Fprintf(&text, `    {"id":%d,"name":"Document %05d","message":"Hello, 世界 🌍","text":"Select, edit, undo and resize this document."}`, i+1, i+1)
	}
	text.WriteString("\n  ],\n  \"end\": \"End of sample\"\n}")
	return text.String()
}

func (d *textDemo) editorHistory(redo bool) {
	w := d.host.app.FindWidget("main", "editor")
	if w == nil {
		return
	}
	// Invoke the model's public history API and restore the history selection
	// to the active editor view.
	if editor, ok := w.(*gui.TextView); ok {
		r := editor.Model().UndoWithSelection
		if redo {
			r = editor.Model().RedoWithSelection
		}
		result := r()
		if result.Applied && result.Selection != nil {
			editor.SetSelection(*result.Selection)
		}
	}
}

func newTextDemo(host *demo) *textDemo {
	model := ui.NewTextModel(resource.EditorSample())
	return &textDemo{host: host, text: model, wrap: ui.MakeState(true), inputs: newTextInputs(), inputWidth: 280,
		events: map[*ui.TextModel]*textEvents{model: {model: model}}}
}

// textEvents borrows a document; View reconciliation owns the subscriptions.
type textEvents struct{ model *ui.TextModel }

func (s *textEvents) Connect(fn func()) signal.Handle {
	return s.model.ConnectChange(func(ui.TextChange) { fn() })
}
