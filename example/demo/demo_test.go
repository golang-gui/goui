package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"image"
	"image/color"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/core/signal"
	"github.com/golang-gui/goui/example/demo/resource"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/gui/diagnostics"
	"github.com/golang-gui/goui/gui/textedit"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/mlang"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/theme/modern"
	"github.com/golang-gui/goui/ui"
	"github.com/golang-gui/goui/widgets"
	wui "github.com/golang-gui/goui/widgets/ui"
)

// 核对展示实际安装的策略边界；程序赋值与页面／语言切换保持独立状态。
func TestDemoInputPolicyExamples(t *testing.T) {
	d, err := newDemo()
	if err != nil {
		t.Fatal(err)
	}
	d.app = new(demoTestApp)
	inputs := d.editor.inputs
	for _, tc := range []struct {
		filter     gui.InputFilter
		text, want string
		accept     bool
	}{
		{inputs.usernameFilter, "user.name_123456789", "user.name_123456", true},
		{inputs.usernameFilter, "user@name", "", false},
		{inputs.digitsFilter, "01234567", "012345", true},
		{inputs.digitsFilter, "123x", "", false},
		{inputs.passwordFilter, "中 👨‍👩‍👧‍👦", "中 👨‍👩‍👧‍👦", true},
		{inputs.passwordFilter, "abc\t", "", false},
		{inputs.noteFilter, strings.Repeat("é", 81), strings.Repeat("é", 80), true},
	} {
		in, err := textedit.NewInput(textedit.NewModel(""), textedit.Edit{Text: tc.text})
		if err != nil {
			t.Fatal(err)
		}
		got, accepted := tc.filter(in)
		if got != tc.want || accepted != tc.accept {
			t.Fatalf("示例策略：%q/%v，期望 %q/%v", got, accepted, tc.want, tc.accept)
		}
	}
	inputs.username.Set("owner")
	inputs.password.Set("private-value")
	inputs.note.Set("own note")
	beforeStatus := d.status.Get()
	previous := mlang.Language()
	t.Cleanup(func() { _ = mlang.SetLanguage(previous) })
	for _, language := range demoLanguages {
		_ = mlang.SetLanguage(language.tag)
		d.translateUI()
		d.navigate(1)
		d.navigate(8)
		if inputs.username.Get() != "owner" || inputs.password.Get() != "private-value" || inputs.note.Get() != "own note" {
			t.Fatal("导航或翻译覆盖了用户输入")
		}
		if strings.Contains(d.status.Get(), "private-value") {
			t.Fatal("密码进入了状态反馈")
		}
	}
	d.status.Set(beforeStatus)
	inputs.clear()
	if inputs.username.Get() != "" || inputs.password.Get() != "" || inputs.note.Get() != "" || d.status.Get() != beforeStatus {
		t.Fatal("清空输入影响了无关状态")
	}
	if d.windows.capture != nil || d.windows.capturing.Get() {
		t.Fatal("普通导航自动启动了诊断")
	}
}

// 摘要明确选主窗口，不能把其它窗口帧率相加；创建量不冒充内存或存活量。
func TestDemoCaptureSummary(t *testing.T) {
	previous := mlang.Language()
	t.Cleanup(func() { _ = mlang.SetLanguage(previous) })
	_ = mlang.SetLanguage("en")
	if captureSummary(diagnostics.Snapshot{}) != resource.CaptureInitial() {
		t.Fatal("未采样时输出了伪造的帧率")
	}
	snapshot := diagnostics.Snapshot{Started: time.Now(),
		Roots:     []diagnostics.Root{{Ref: 1, ID: "other", Completed: 999, FPS: 999}, {Ref: 2, ID: "main", Completed: 3, FPS: 12.5}},
		Frames:    []diagnostics.Frame{{RootRef: 2, Completed: true, Total: 4 * time.Millisecond}, {RootRef: 1, Completed: true, Total: 999 * time.Millisecond}},
		Resources: diagnostics.Resources{LayoutsCreated: 2, TextRasterizations: 3, ImagesCreated: 4, ImagesUpdated: 5, TextCacheHits: 6, TextCacheMisses: 7}}
	summary := captureSummary(snapshot)
	if !strings.Contains(summary, "3 CPU frames") || !strings.Contains(summary, "12.5 FPS") || !strings.Contains(summary, "4.00 ms") || !strings.Contains(summary, "4/5") || !strings.Contains(summary, "6/7") || strings.Contains(summary, "999") {
		t.Fatal("摘要混淆主窗口、最近帧或资源操作", summary)
	}
}

// 样例须为真实可编辑 JSON：单行超过长段落阈值，多行包含完整记录和明确末尾。
func TestDemoLargeTextSampleDocuments(t *testing.T) {
	for _, index := range []int{1, 2} {
		text := editorSample(index)
		if len(text) <= 1<<20 || !json.Valid([]byte(text)) {
			t.Fatal("大样例须超过 1 MiB 且为合法 JSON", index, len(text))
		}
		var value struct {
			Sample  string
			Payload string
			Entries []struct {
				ID      int
				Message string
			}
			End string
		}
		if err := json.Unmarshal([]byte(text), &value); err != nil {
			t.Fatal(err)
		}
		if value.End != "End of sample" {
			t.Fatal("样例缺少末尾标记")
		}
		if index == 1 {
			if strings.Count(text, "\n") < 10000 || len(value.Entries) != 10000 || value.Entries[0].ID != 1 || value.Entries[9999].ID != 10000 || value.Entries[0].Message != "Hello, 世界 🌍" {
				t.Fatal("多行样例丢失记录或混合文字")
			}
		} else if strings.ContainsAny(text, "\r\n") || len(value.Payload) != 1<<20 || value.Sample != "long-line" {
			t.Fatal("单行样例没有覆盖完整长逻辑行")
		}
	}
}

// 切换样例按需创建模型，分别保留编辑与历史；语言变化不重新生成 JSON 数据。
func TestDemoTextSamplesPreserveModelsAndHistory(t *testing.T) {
	previous := mlang.Language()
	t.Cleanup(func() { _ = mlang.SetLanguage(previous) })
	d, err := newDemo()
	if err != nil {
		t.Fatal(err)
	}
	d.app = new(demoTestApp)
	defer d.stopActivities()
	regular := d.editor.text
	if d.editor.editorModel() != regular || d.editor.extraText != ([3]*ui.TextModel{}) {
		t.Fatal("启动提前生成了大样例")
	}
	d.editor.selectTextSample(-1)
	d.editor.selectTextSample(4)
	if d.editor.textSample.Get() != 0 || d.editor.extraText != ([3]*ui.TextModel{}) {
		t.Fatal("非法选择改变了样例状态")
	}
	d.editor.selectTextSample(1)
	large := d.editor.editorModel()
	if d.editor.extraText[1] != nil || d.editor.extraText[2] != nil {
		t.Fatal("首次选择生成了其他大样例")
	}
	d.editor.selectTextSample(2)
	line := d.editor.editorModel()
	d.editor.selectTextSample(3)
	mixed := d.editor.editorModel()
	if !strings.Contains(mixed.Text(), "دبي") || !strings.Contains(mixed.Text(), "登机口 B12") || !strings.Contains(mixed.Text(), "Cafe\u0301") {
		t.Fatal("混排样例缺少从右向左的文字、汉字或组合字符")
	}
	models := []*ui.TextModel{regular, large, line, mixed}
	for _, model := range models {
		if model.CanUndo() || model.CanRedo() {
			t.Fatal("初始样例带有编辑历史")
		}
		if err := model.Replace(ui.TextRange{}, "user edit"); err != nil {
			t.Fatal(err)
		}
	}
	d.editor.wrap.Set(false)
	d.editor.readonly.Set(true)
	for _, index := range []int{0, 1, 2, 3, 1} {
		d.editor.selectTextSample(index)
		want := models[index]
		if d.editor.editorModel() != want || !want.CanUndo() || d.editor.wrap.Get() || !d.editor.readonly.Get() {
			t.Fatal("切换样例替换模型、丢失历史或改变选项")
		}
	}
	for _, language := range demoLanguages {
		if err := mlang.SetLanguage(language.tag); err != nil {
			t.Fatal(err)
		}
		d.translateUI()
		if d.editor.editorModel() != large || large.Revision() != 1 || line.Revision() != 1 || mixed.Revision() != 1 || regular.Revision() != 1 {
			t.Fatal("语言切换重载了用户样例")
		}
	}
	if !large.UndoWithSelection().Applied || large.CanUndo() || !large.CanRedo() || !line.CanUndo() || !mixed.CanUndo() || !regular.CanUndo() {
		t.Fatal("撤销影响了其他样例或丢失历史")
	}
	d.editor.selectTextSample(2)
	d.editor.selectTextSample(1)
	if d.editor.editorModel() != large || !large.RedoWithSelection().Applied {
		t.Fatal("切换后无法重做")
	}
	text, err := large.Slice(ui.TextRange{End: len("user edit")})
	if err != nil || text != "user edit" {
		t.Fatal("重做没有恢复用户内容", text, err)
	}
}

// 校验按钮实际传入的创建选项；不为例程测试创建原生窗口或模拟 Application。
func TestAuxWindowExampleDeclarations(t *testing.T) {
	source, err := parser.ParseFile(token.NewFileSet(), "windows.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	expression := func(expr ast.Expr) string {
		switch value := expr.(type) {
		case *ast.Ident:
			return value.Name
		case *ast.SelectorExpr:
			if pkg, ok := value.X.(*ast.Ident); ok {
				return pkg.Name + "." + value.Sel.Name
			}
		}
		return ""
	}
	for _, test := range []struct {
		id     string
		fields map[string]string
		frame  string
	}{
		{"skip-taskbar-window", map[string]string{"Chrome": "gui.WindowChromeNative", "SkipTaskbar": "true"}, "false"},
		{"border-box-window", map[string]string{"Chrome": "gui.WindowChromeNone", "Transparent": "true"}, "true"},
	} {
		t.Run(test.id, func(t *testing.T) {
			found := false
			ast.Inspect(source, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				method, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || method.Sel.Name != "OnClick" || !demoHasCall(method.X, "ID", strconv.Quote(test.id)) {
					return true
				}
				ast.Inspect(call, func(node ast.Node) bool {
					invoke, ok := node.(*ast.CallExpr)
					if !ok {
						return true
					}
					method, ok := invoke.Fun.(*ast.SelectorExpr)
					if !ok || method.Sel.Name != "openWindow" || len(invoke.Args) != 2 {
						return true
					}
					options, ok := invoke.Args[0].(*ast.CompositeLit)
					if !ok || expression(options.Type) != "gui.WindowOptions" {
						t.Fatal("example must explicitly pass GUI window options")
					}
					got := make(map[string]string)
					for _, field := range options.Elts {
						if field, ok := field.(*ast.KeyValueExpr); ok {
							got[expression(field.Key)] = expression(field.Value)
						}
					}
					if len(got) != len(test.fields) || expression(invoke.Args[1]) != test.frame {
						t.Fatalf("options=%v BorderBox=%s", got, expression(invoke.Args[1]))
					}
					for field, want := range test.fields {
						if got[field] != want {
							t.Errorf("%s=%s, want %s", field, got[field], want)
						}
					}
					found = true
					return false
				})
				return false
			})
			if !found {
				t.Fatal("missing actionable window example")
			}
		})
	}
}

// 检查例程真实构造的根；BorderBox 不能被透明样例的外层容器包住。
// 文字排版及原生命中另在 README 的桌面操作中验证。
func TestAuxWindowContentComposition(t *testing.T) {
	for _, test := range []struct {
		name                   string
		transparent, borderBox bool
	}{
		{"native", false, false},
		{"transparent", true, false},
		{"border-box", true, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			column := gui.NewLinearBox(layout.DirectionVertical)
			column.SetCrossAlign(layout.CrossStretch)
			header := gui.NewHeaderBar()
			column.AddChild(header)
			scroll := gui.NewScrollView()
			scroll.SetDirection(gui.ScrollVertical)
			scroll.SetChild(new(layoutProbe))
			column.AddChild(scroll)
			root := auxWindowContent(column, test.transparent, test.borderBox)
			if test.borderBox {
				frame, ok := root.(*gui.BorderBox)
				if !ok || frame.Child() != column || !frame.Resizable() || frame.ResizeWidth() != 6 || frame.StyleName() != modern.Card {
					t.Fatal("BorderBox must be root with explicit Card appearance and default resize width")
				}
				frame.Measure(layout.Tight(geometry.Size{Width: 500, Height: 380}))
				frame.Arrange(geometry.Rect(0, 0, 500, 380))
				if column.Rect() != geometry.Rect(6, 6, 488, 368) || header.Rect().Y != 0 || scroll.Rect().Y != header.Rect().Height {
					t.Fatal("root safe inset was duplicated or scrolling displaced HeaderBar")
				}
				if info := root.Snapshot(); info.Role != gui.RoleBox || len(info.Children) != 1 || info.Children[0].Bounds != column.Rect() {
					t.Fatal("window example lost its content subtree")
				}
			} else {
				var panel *surfaceWidget
				if test.transparent {
					outer, ok := root.(*gui.LinearBox)
					if !ok || outer.Padding() != geometry.UniformInsets(16) || len(outer.Children()) != 1 {
						t.Fatal("legacy transparent example lost its outer margin")
					}
					panel, _ = outer.Children()[0].(*surfaceWidget)
				} else {
					panel, _ = root.(*surfaceWidget)
				}
				if panel == nil || panel.Child() != column || panel.StyleName() != modern.Card {
					t.Fatal("ordinary example changed its content surface")
				}
			}
		})
	}
	if frame := gui.NewBorderBox(); frame.StyleName() != "" {
		t.Fatal("demo must not change the BorderBox constructor's invisible default")
	}
}

// 私有 demo-card 规则已移除，遗漏的样式引用会让浮动面板和 Dialog 透明。
// 只检查样式调用，不把同名的应用内拖放数据格式当作样式。
func TestDemoCardStyleMigration(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		positions := token.NewFileSet()
		source, err := parser.ParseFile(positions, file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(source, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok || len(call.Args) != 1 {
				return true
			}
			method, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || (method.Sel.Name != "Style" && method.Sel.Name != "SetStyleName") {
				return true
			}
			if literal, ok := call.Args[0].(*ast.BasicLit); ok && literal.Kind == token.STRING {
				if name, err := strconv.Unquote(literal.Value); err == nil && name == "demo-card" {
					t.Errorf("%s: removed demo-card style; use modern.Card", positions.Position(literal.Pos()))
				}
			}
			return true
		})
	}
}

// 检查例程真实声明，不为测试导出 UI 私有状态或重建协调器。
// 实际高度、原生按钮避让及字体放大后的裁剪另按 README 做桌面验证。
func TestDemoCompactChromeDeclaration(t *testing.T) {
	source, err := parser.ParseFile(token.NewFileSet(), "gallery.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	styleSource, err := parser.ParseFile(token.NewFileSet(), "styles.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	source.Decls = append(source.Decls, styleSource.Decls...)
	var content *ast.CallExpr
	var mainWindow ast.Node
	var titleStyle ast.Node
	ast.Inspect(source, func(node ast.Node) bool {
		if assignment, ok := node.(*ast.AssignStmt); ok && len(assignment.Lhs) == 1 && len(assignment.Rhs) == 1 {
			if name, ok := assignment.Lhs[0].(*ast.Ident); ok && name.Name == "content" {
				for expr := assignment.Rhs[0]; ; {
					call, ok := expr.(*ast.CallExpr)
					if !ok {
						break
					}
					method, ok := call.Fun.(*ast.SelectorExpr)
					if !ok {
						break
					}
					if method.Sel.Name == "VBox" {
						content = call
						break
					}
					expr = method.X
				}
			}
		}
		if selector, ok := node.(*ast.SelectorExpr); ok && selector.Sel.Name == "KeyboardHint" {
			t.Error("sidebar must not show the verbose keyboard instructions")
		}
		if call, ok := node.(*ast.CallExpr); ok {
			if method, ok := call.Fun.(*ast.SelectorExpr); ok && method.Sel.Name == "FontFamily" && demoHasCall(call, "Name", `"demo-title"`) {
				titleStyle = call
			}
			if method, ok := call.Fun.(*ast.SelectorExpr); ok && method.Sel.Name == "Content" && demoHasCall(call, "Window", `"main"`) {
				mainWindow = call
			}
		}
		return true
	})
	if content == nil || len(content.Args) != 4 {
		t.Fatal("missing demo header/toolbar/body/status declaration")
	}
	for _, check := range []struct {
		name, method, value string
		node                ast.Node
	}{
		{"main window initial centering", "Center", "true", mainWindow},
		{"header padding", "Padding", "6", content.Args[0]},
		{"header logo", "Size", "24", content.Args[0]},
		{"header title", "Style", `"demo-title"`, content.Args[0]},
		{"title font follows settings", "FontSize", "fontSize", titleStyle},
		{"status padding", "Padding", "6", content.Args[3]},
		{"status minimum height", "MinHeight", "28", content.Args[3]},
		{"long status wraps", "WrapMode", "gui.WrapWordChar", content.Args[3]},
	} {
		if check.node == nil || !demoHasCall(check.node, check.method, check.value) {
			t.Errorf("%s: missing %s(%s)", check.name, check.method, check.value)
		}
	}
	for _, node := range []ast.Node{content.Args[0], content.Args[3]} {
		ast.Inspect(node, func(node ast.Node) bool {
			if selector, ok := node.(*ast.SelectorExpr); ok && selector.Sel.Name == "MaxHeight" {
				t.Error("header/status must grow with large fonts and long messages")
			}
			return true
		})
	}
}

// Primary 的内容显式选择对比前景；侧栏选中只用中性色，不借用主要操作样式。
func TestDemoPrimaryContentDeclaration(t *testing.T) {
	primaryCount := 0
	for _, file := range []string{"gallery.go", "basic.go", "overlays.go"} {
		positions := token.NewFileSet()
		source, err := parser.ParseFile(positions, file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		if file == "gallery.go" && !demoHasCall(source, "Style", `"demo-nav-current"`) {
			t.Error("sidebar current item must have its own neutral style")
		}
		ast.Inspect(source, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok || len(call.Args) != 1 {
				return true
			}
			method, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || method.Sel.Name != "Style" {
				return true
			}
			name, ok := call.Args[0].(*ast.SelectorExpr)
			if !ok || name.Sel.Name != "Primary" {
				return true
			}
			primaryCount++
			if file == "gallery.go" || !demoHasCall(method.X, "Style", "modern.PrimaryContent") {
				t.Errorf("%s: primary action needs explicit contrasting content, not a navigation item", positions.Position(call.Pos()))
			}
			return true
		})
	}
	if primaryCount != 2 {
		t.Fatalf("expected basic action and dialog confirmation; found %d primary actions", primaryCount)
	}
}

func demoHasCall(node ast.Node, method, value string) bool {
	found := false
	ast.Inspect(node, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || selector.Sel.Name != method {
			return true
		}
		var output bytes.Buffer
		_ = format.Node(&output, token.NewFileSet(), call.Args[0])
		argument := output.String()
		found = found || argument == value
		return true
	})
	return found
}

func TestLanguageChangePreservesDemoModelsAndState(t *testing.T) {
	previous := mlang.Language()
	t.Cleanup(func() { _ = mlang.SetLanguage(previous) })
	d, err := newDemo()
	if err != nil {
		t.Fatal(err)
	}
	d.app = new(demoTestApp)
	defer d.stopActivities()
	choices, tree, list, table, model := d.basic.choices, d.data.tree, d.data.list, d.data.table, d.editor.text
	d.input.Set("user input")
	d.layout.username.Set("user name")
	d.editor.text.SetText("user editor text")
	d.editor.selection.Set(ui.TextSelection{Anchor: 1, Caret: 5})
	d.basic.drop.Set(3)
	d.basic.fancyDrop.Set(1)
	d.basic.uniformRows.Set(true)
	d.overlays.commandChecked.Set(true)
	d.overlays.inWindowMenu.Set(true)
	d.page.Set(1)
	d.data.tableWidths[0] = 257
	d.data.tableLook.Set(tableLookGridOutline)
	d.data.scrollBars.Set(1)
	d.data.table.setNote("file-000", "edited note")
	d.data.table.sort("size", widgets.SortDescending)
	firstRow := d.data.table.RowID(0)
	d.tabs.documents["document-1"].SetText("edited document")
	d.tabs.tabWindows[0].current = "document-2"
	canUndo := model.CanUndo()
	listener := mlang.ConnectChanged(d.translateUI)
	defer listener.Disconnect()
	for _, choice := range demoLanguages {
		if err := mlang.SetLanguage(choice.tag); err != nil {
			t.Fatal(err)
		}
		d.translateUI()
		if choices != d.basic.choices || tree != d.data.tree || list != d.data.list || table != d.data.table || model != d.editor.text {
			t.Fatal("language change replaced a persistent model")
		}
		if d.input.Get() != "user input" || d.layout.username.Get() != "user name" || model.Text() != "user editor text" || model.CanUndo() != canUndo ||
			d.editor.selection.Get() != (ui.TextSelection{Anchor: 1, Caret: 5}) || d.page.Get() != 1 || d.basic.drop.Get() != 3 || d.basic.fancyDrop.Get() != 1 ||
			!d.basic.uniformRows.Get() || !d.overlays.commandChecked.Get() || !d.overlays.inWindowMenu.Get() || d.data.scrollBars.Get() != 1 ||
			d.data.tableWidths[0] != 257 || d.data.tableLook.Get() != tableLookGridOutline || d.data.table.RowID(0) != firstRow || d.tabs.documents["document-1"].Text() != "edited document" ||
			d.tabs.tabWindows[0].current != "document-2" {
			t.Fatal("translation overwrote user state")
		}
		for i := 0; i < table.ItemsCount(); i++ {
			if row := table.ItemAt(i); row.ID == "file-000" && row.Note != "edited note" {
				t.Fatal("translation overwrote table edit")
			}
		}
		if choices.ItemAt(0).Text != resource.DefaultOption() || !choices.ItemAt(2).Disabled {
			t.Fatal("presentation not updated or disabled state lost")
		}
		for i, getter := range pageNames {
			if getter() == "" {
				t.Fatalf("page %d has no translated name", i)
			}
		}
	}
}

// 默认样例由例程持有；八语言都必须覆盖，而不是只翻译标题和按钮。
func TestEmptyDemoEditorsSurviveLanguageChanges(t *testing.T) {
	previous := mlang.Language()
	t.Cleanup(func() { _ = mlang.SetLanguage(previous) })
	if err := mlang.SetLanguage("en"); err != nil {
		t.Fatal(err)
	}
	d, err := newDemo()
	if err != nil {
		t.Fatal(err)
	}
	d.app = new(demoTestApp)
	defer d.stopActivities()
	model, original := d.editor.text, d.editor.text.Text()
	d.input.Set("")
	if err := model.ReplaceAtomic(ui.TextRange{Start: 0, End: model.Len()}, ""); err != nil {
		t.Fatal(err)
	}
	revision := model.Revision()
	for _, choice := range demoLanguages {
		if err := mlang.SetLanguage(choice.tag); err != nil {
			t.Fatal(err)
		}
		d.translateUI()
		_ = d.editor.View()
		if d.editor.text != model || model.Text() != "" || d.input.Get() != "" || model.Revision() != revision || !model.CanUndo() || model.CanRedo() {
			t.Fatalf("%s: rebuilding empty editors overwrote user content or history", choice.tag)
		}
	}
	if !model.Undo() || model.Text() != original || !model.Redo() || model.Text() != "" {
		t.Fatal("translation changed the clear operation's undo/redo transaction")
	}
}

func TestDemoSamplesUseCurrentLanguage(t *testing.T) {
	previous := mlang.Language()
	t.Cleanup(func() { _ = mlang.SetLanguage(previous) })
	for _, choice := range demoLanguages {
		t.Run(choice.tag, func(t *testing.T) {
			if err := mlang.SetLanguage(choice.tag); err != nil {
				t.Fatal(err)
			}
			d, err := newDemo()
			if err != nil {
				t.Fatal(err)
			}
			defer d.stopActivities()
			if d.input.Get() != resource.InputSample() || d.editor.text.Text() != resource.EditorSample() ||
				d.windows.inspection.Text() != resource.InspectionSample() || d.data.tree.Item("project") != resource.SampleProject() ||
				d.data.list.ItemAt(999) != fmt.Sprintf(resource.ListRow(), 1000) ||
				d.tabs.documents["document-2"].Text() != fmt.Sprintf(resource.DocumentSample(), "2") {
				t.Fatal("initial samples did not use the current language")
			}
			row := d.data.table.ItemAt(0)
			if row.Name != fmt.Sprintf(resource.RecordName(), 1) || row.Kind != resource.RecordDocument() || row.Note != resource.RecordNote() {
				t.Fatal("table sample data not localized")
			}
			if d.data.tree.Item("main") != "main.go" || row.ID != "file-000" || !strings.Contains(d.editor.text.Text(), "👨‍👩‍👧‍👦") || !strings.Contains(d.editor.text.Text(), "é") {
				t.Fatal("translation changed IDs, filenames or editing test characters")
			}
		})
	}
}

func TestLanguageChangeUpdatesUntouchedSamples(t *testing.T) {
	previous := mlang.Language()
	t.Cleanup(func() { _ = mlang.SetLanguage(previous) })
	_ = mlang.SetLanguage("en")
	d, err := newDemo()
	if err != nil {
		t.Fatal(err)
	}
	d.app = new(demoTestApp)
	defer d.stopActivities()
	model, document := d.editor.text, d.tabs.documents["document-1"]
	for _, choice := range demoLanguages {
		_ = mlang.SetLanguage(choice.tag)
		d.translateUI()
		if d.editor.text != model || d.tabs.documents["document-1"] != document || model.Text() != resource.EditorSample() ||
			document.Text() != fmt.Sprintf(resource.DocumentSample(), "1") || d.input.Get() != resource.InputSample() ||
			d.basic.baselineInput.Get() != resource.BaselineSample() || d.layout.splitInput.Get() != resource.SplitInputSample() ||
			d.windows.inspection.Text() != resource.InspectionSample() || d.system.dropDescription() != resource.DropZoneHint() ||
			d.data.tree.Item("project") != resource.SampleProject() || d.data.list.ItemAt(0) != fmt.Sprintf(resource.ListRow(), 1) {
			t.Fatalf("%s: untouched samples not refreshed in place", choice.tag)
		}
		revision := model.Revision()
		d.translateUI()
		if model.Revision() != revision || model.CanUndo() || model.CanRedo() {
			t.Fatal("translation created edit history or was not idempotent")
		}
	}
	d.tabs.addTab(d.tabs.tabWindows[0])
	id := d.tabs.tabWindows[0].current
	if d.tabs.documents[id].Text() != fmt.Sprintf(resource.DocumentSample(), "4") {
		t.Fatal("new tab ignored the current language")
	}
	d.tabs.requestTabClose(d.tabs.tabWindows[0], id)
	d.tabs.closeTab(d.tabs.tabWindows[0])
	if _, ok := d.tabs.documentRevisions[id]; ok {
		t.Fatal("closed document retained localization bookkeeping")
	}
}

// 即便撤销后内容恰好等于默认值，也不能丢失用户的重做历史。
func TestLanguageChangePreservesEditedSampleOwnership(t *testing.T) {
	previous := mlang.Language()
	t.Cleanup(func() { _ = mlang.SetLanguage(previous) })
	_ = mlang.SetLanguage("en")
	d, err := newDemo()
	if err != nil {
		t.Fatal(err)
	}
	defer d.stopActivities()
	original := d.editor.text.Text()
	if err := d.editor.text.ReplaceAtomic(ui.TextRange{Start: 0, End: 0}, "user edit\n"); err != nil {
		t.Fatal(err)
	}
	if !d.editor.text.Undo() || d.editor.text.Text() != original || !d.editor.text.CanRedo() {
		t.Fatal("invalid regression setup")
	}
	document := d.tabs.documents["document-1"]
	if err := document.ReplaceAtomic(ui.TextRange{Start: 0, End: 0}, "document edit\n"); err != nil {
		t.Fatal(err)
	}
	d.input.Set(resource.InputSample()) // 显式赋值仍交给用户持有，不靠内容猜测。
	d.basic.baselineInput.Set("user baseline")
	d.layout.splitInput.Set("user split")
	d.windows.inspection.SetText(`{"ID":"main","Text":"原始快照"}`)
	d.data.table.setNote("file-000", resource.RecordNote())
	d.data.table.sort("size", widgets.SortDescending)
	first := d.data.table.RowID(0)
	_ = mlang.SetLanguage("zh-CN")
	d.translateUI()
	if d.editor.text.Text() != original || !d.editor.text.CanRedo() || !document.CanUndo() ||
		!strings.HasPrefix(document.Text(), "document edit\n") || d.input.Get() != "Hello, GOUI" ||
		d.basic.baselineInput.Get() != "user baseline" || d.layout.splitInput.Get() != "user split" ||
		d.windows.inspection.Text() != `{"ID":"main","Text":"原始快照"}` || d.data.table.RowID(0) != first {
		t.Fatal("language change replaced user-owned state or undo history")
	}
	if !d.editor.text.Redo() || d.editor.text.Text() != "user edit\n"+original || !document.Undo() {
		t.Fatal("history no longer works after translation")
	}
	for i := 0; i < d.data.table.ItemsCount(); i++ {
		r := d.data.table.ItemAt(i)
		if r.ID == "file-000" && r.Note != "Editable note" {
			t.Fatal("explicit note edit was mistaken for an untouched default")
		}
		if r.ID == "file-001" && r.Note != resource.RecordNote() {
			t.Fatal("untouched note did not follow the language")
		}
	}
	d.data.table.resetNote("file-000")
	_ = mlang.SetLanguage("de")
	d.translateUI()
	for i := 0; i < d.data.table.ItemsCount(); i++ {
		if row := d.data.table.ItemAt(i); row.Note != resource.RecordNote() {
			t.Fatal("reset note did not return ownership to the demo")
		}
	}
}

func TestDropDescriptionTranslatesWithoutChangingPayload(t *testing.T) {
	previous := mlang.Language()
	t.Cleanup(func() { _ = mlang.SetLanguage(previous) })
	d, err := newDemo()
	if err != nil {
		t.Fatal(err)
	}
	d.app = new(demoTestApp)
	defer d.stopActivities()
	for _, test := range []struct {
		name string
		data func(*gui.DragData)
		raw  string
		kind demoDropKind
	}{
		{"text", func(data *gui.DragData) { data.SetText("用户 text 日本語\nملف") }, "用户 text 日本語\nملف", demoDropText},
		{"empty text", func(data *gui.DragData) { data.SetText("") }, "", demoDropText},
		{"files", func(data *gui.DragData) { data.SetFiles([]string{"/tmp/文件.txt", "/tmp/test.go"}) }, "/tmp/文件.txt\n/tmp/test.go", demoDropFiles},
		{"card", func(data *gui.DragData) { data.SetLocal("demo-card", "goui-demo-card") }, "goui-demo-card", demoDropCard},
	} {
		t.Run(test.name, func(t *testing.T) {
			data := new(gui.DragData)
			test.data(data)
			r := &ui.DropRequest{Data: data}
			d.system.receiveDrop(r)
			if !r.Accepted {
				t.Fatal("demo rejected a supported drop")
			}
			for _, choice := range demoLanguages {
				_ = mlang.SetLanguage(choice.tag)
				d.translateUI()
				if d.system.dropped.Get() != test.raw || d.system.droppedKind.Get() != test.kind {
					t.Fatal("translation changed the raw payload or format")
				}
				want := resource.LocalCardReceived()
				if test.kind == demoDropFiles {
					want = fmt.Sprintf(resource.FilesReceived(), test.raw)
				} else if test.kind == demoDropText {
					want = fmt.Sprintf(resource.TextReceived(), test.raw)
				}
				if d.system.dropDescription() != want {
					t.Fatal("drop description did not follow the language")
				}
			}
		})
	}
	unsupported := &ui.DropRequest{Data: new(gui.DragData)}
	d.system.receiveDrop(unsupported)
	if unsupported.Accepted || d.system.dropped.Get() != "goui-demo-card" {
		t.Fatal("unsupported data overwrote the accepted drop")
	}
}

// 这些测试只覆盖例程自己的内存数据和布局适配，不创建窗口/事件循环。
func TestInitialModelsAndAssets(t *testing.T) {
	d, err := newDemo()
	if err != nil {
		t.Fatal(err)
	}
	defer d.graphics.motion.Stop()
	if d.data.list.ItemsCount() != 1000 || d.data.table.ItemsCount() != 120 || len(d.tabs.tabWindows) != 1 {
		t.Fatal("unexpected initial model sizes")
	}
	if !slices.Equal(d.data.tree.Children("src"), []string{"main", "view"}) {
		t.Fatal("missing tree children")
	}
	first := d.tabs.documents["document-1"]
	second := d.tabs.documents["document-2"]
	first.SetText("edited")
	if first == second || second.Text() == "edited" {
		t.Fatal("documents share mutable state")
	}
	if d.graphics.motion.Running() || d.graphics.busy.Get() || d.system.tickTimer != nil {
		t.Fatal("demo must start idle")
	}
	for i, source := range d.icons {
		img := source.Image(32, 32, graphics.RGB(100, 150, 200))
		if img == nil || img.Bounds().Dx() != 32 || img.Bounds().Dy() != 32 {
			t.Fatalf("icon %d: invalid image", i)
		}
		visible := false
		for y := 0; y < 32; y++ {
			for x := 0; x < 32; x++ {
				_, _, _, a := img.At(x, y).RGBA()
				visible = visible || a > 0
			}
		}
		if !visible {
			t.Fatalf("icon %d: blank image", i)
		}
	}
}

// 只在内存中栅格化。采样均远离抗锯齿边缘，按预乘 RGBA8 精确比较：
// 512 画布的透明外角、蓝色窗框、白眼和鼻子；横版还检查灰色字母。
func TestDemoLogoPixels(t *testing.T) {
	d, err := newDemo()
	if err != nil {
		t.Fatal(err)
	}
	defer d.stopActivities()
	if d.logo == nil {
		t.Fatal("missing logo source")
	}
	for _, foreground := range []graphics.Color{graphics.RGB(180, 30, 90), graphics.RGB(30, 180, 90)} {
		img := d.logo.Image(512, 512, foreground)
		if img == nil || img.Bounds() != image.Rect(0, 0, 512, 512) {
			t.Fatal("invalid square logo dimensions")
		}
		for _, sample := range []struct {
			x, y int
			want color.RGBA
		}{
			{0, 0, color.RGBA{}},
			{256, 100, color.RGBA{G: 173, B: 216, A: 255}},
			{122, 103, color.RGBA{R: 255, G: 255, B: 255, A: 255}},
			{184, 304, color.RGBA{R: 255, G: 255, B: 255, A: 255}},
			{256, 358, color.RGBA{R: 23, G: 50, B: 74, A: 255}},
		} {
			if got := color.RGBAModel.Convert(img.At(sample.x, sample.y)).(color.RGBA); got != sample.want {
				t.Errorf("logo (%d,%d), foreground %v: %v, want %v", sample.x, sample.y, foreground, got, sample.want)
			}
		}
	}
	if d.wordmark == nil {
		t.Fatal("missing horizontal SVG source")
	}
	wordmark := d.wordmark.Image(305, 128, graphics.Color{})
	if wordmark == nil || wordmark.Bounds() != image.Rect(0, 0, 305, 128) {
		t.Fatal("wordmark must preserve its 1220:512 aspect ratio")
	}
	for _, sample := range []struct {
		x, y int
		want color.RGBA
	}{
		{0, 0, color.RGBA{}},
		{61, 32, color.RGBA{G: 173, B: 216, A: 255}},
		{285, 64, color.RGBA{R: 91, G: 122, B: 143, A: 255}},
	} {
		if got := color.RGBAModel.Convert(wordmark.At(sample.x, sample.y)).(color.RGBA); got != sample.want {
			t.Errorf("wordmark (%d,%d): %v, want %v", sample.x, sample.y, got, sample.want)
		}
	}
}

// 实际展示尺寸包含按钮、标题栏、图形样例、动画及配置 2x 缩放。
// 只比较同一尺寸下的完整预乘 RGBA 像素，变化的前景不能染色 Logo。
func TestDemoLogoSizesPreserveColors(t *testing.T) {
	d, err := newDemo()
	if err != nil {
		t.Fatal(err)
	}
	defer d.stopActivities()
	for _, size := range []int{16, 18, 24, 32, 36, 48, 64, 80, 160} {
		t.Run(fmt.Sprintf("%dpx", size), func(t *testing.T) {
			original := d.logo.Image(size, size, graphics.Color{})
			if original == nil || original.Bounds() != image.Rect(0, 0, size, size) {
				t.Fatal("invalid original logo image")
			}
			for _, foreground := range []graphics.Color{
				graphics.RGB(32, 32, 36), graphics.RGB(236, 236, 238),
				graphics.RGB(180, 30, 90), graphics.RGB(151, 151, 159),
				{R: .25, G: .25, B: .25, A: .5},
			} {
				img := d.logo.Image(size, size, foreground)
				if img == nil || img.Bounds() != image.Rect(0, 0, size, size) {
					t.Fatal("invalid logo image")
				}
				for y := 0; y < size; y++ {
					for x := 0; x < size; x++ {
						got := color.RGBAModel.Convert(img.At(x, y))
						want := color.RGBAModel.Convert(original.At(x, y))
						if got != want {
							t.Fatalf("foreground %v recolored logo (%d,%d): %v, want %v", foreground, x, y, got, want)
						}
					}
				}
			}
		})
	}
}

// 可着色图标集合不能包含 Logo 的单色副本；alpha 掩码比较不依赖前景色。
func TestDemoTintedIconsExcludeLogo(t *testing.T) {
	d, err := newDemo()
	if err != nil {
		t.Fatal(err)
	}
	defer d.stopActivities()
	logo := d.logo.Image(32, 32, graphics.Color{})
	for index, source := range d.icons {
		img := source.Image(32, 32, graphics.RGB(100, 150, 200))
		if img == nil || img.Bounds() != logo.Bounds() {
			t.Fatalf("icon %d: invalid image", index)
		}
		matches := true
		for y := 0; y < 32 && matches; y++ {
			for x := 0; x < 32; x++ {
				_, _, _, a := img.At(x, y).RGBA()
				_, _, _, logoAlpha := logo.At(x, y).RGBA()
				if a != logoAlpha {
					matches = false
					break
				}
			}
		}
		if matches {
			t.Errorf("icon %d reuses the logo mask; use an ordinary icon for tinting", index)
		}
	}
}

// 像素正确不能证明声明使用了正确资源；检查按钮和标签页真实绑定。
func TestDemoBrandIconBindings(t *testing.T) {
	for _, test := range []struct{ name, file, method string }{
		{"button", "basic.go", "Content"},
		{"tab", "tabs.go", "Icon"},
	} {
		t.Run(test.name, func(t *testing.T) {
			source, err := parser.ParseFile(token.NewFileSet(), test.file, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			found := false
			ast.Inspect(source, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok || len(call.Args) != 1 {
					return true
				}
				method, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || method.Sel.Name != test.method {
					return true
				}
				if test.name == "button" {
					caption := false
					ast.Inspect(call.Args[0], func(node ast.Node) bool {
						if getter, ok := node.(*ast.SelectorExpr); ok && getter.Sel.Name == "IconButton" {
							caption = true
						}
						return true
					})
					if !caption {
						return true
					}
				}
				found = true
				if !demoHasCall(call, "Icon", "d.host.logo") {
					t.Error("brand icon must use the original-color d.logo, not a tintable sample")
				}
				return false
			})
			if !found {
				t.Fatal("missing brand icon declaration")
			}
		})
	}
}

// 原色资源的像素正确不代表动画声明使用了它；直接检查该声明的绑定，
// 避免为了这一例程测试导出 UI 私有状态或实现第二套协调器。
func TestAnimatedIconUsesRawLogo(t *testing.T) {
	source, err := parser.ParseFile(token.NewFileSet(), "graphics.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	ast.Inspect(source, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 {
			return true
		}
		method, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || method.Sel.Name != "ID" {
			return true
		}
		literal, ok := call.Args[0].(*ast.BasicLit)
		if !ok || literal.Kind != token.STRING || literal.Value != `"animated-icon"` {
			return true
		}
		found = true
		icon, ok := method.X.(*ast.CallExpr)
		if !ok || len(icon.Args) != 1 {
			t.Fatal("animated-icon must be declared with ui.Icon(d.logo)")
		}
		constructor, ok := icon.Fun.(*ast.SelectorExpr)
		if !ok || constructor.Sel.Name != "Icon" {
			t.Fatal("animated-icon must be declared with ui.Icon(d.logo)")
		}
		binding, ok := icon.Args[0].(*ast.SelectorExpr)
		if !ok || binding.Sel.Name != "logo" {
			t.Fatal("animated-icon uses a monochrome sample instead of the original-color logo")
		}
		return false
	})
	if !found {
		t.Fatal("missing animated-icon declaration")
	}
}

func TestTabOrderAndTreeExpansion(t *testing.T) {
	ids := []string{"a", "b", "c"}
	for _, test := range []struct {
		id    string
		index int
		want  []string
	}{{"a", 2, []string{"b", "c", "a"}}, {"c", 0, []string{"c", "a", "b"}}, {"d", 99, []string{"a", "b", "c", "d"}}, {"b", -1, []string{"b", "a", "c"}}} {
		if got := moveID(ids, test.id, test.index); !slices.Equal(got, test.want) {
			t.Fatalf("move %s: %v, want %v", test.id, got, test.want)
		}
	}
	if !slices.Equal(ids, []string{"a", "b", "c"}) {
		t.Fatal("move changed caller-owned slice")
	}
	if got := setMember(ids, "b", false); !slices.Equal(got, []string{"a", "c"}) {
		t.Fatal(got)
	}
	if got := setMember(ids, "a", true); len(got) != 3 {
		t.Fatal("duplicate expansion ID")
	}
	if got := setMember(ids, "d", true); !slices.Equal(got, []string{"a", "b", "c", "d"}) {
		t.Fatal(got)
	}
}

type demoTestApp struct {
	ui.App
	updates int
}

func (a *demoTestApp) RequestUpdate() { a.updates++ }

func TestTabCloseConfirmationBelongsToCurrentWindow(t *testing.T) {
	d, err := newDemo()
	if err != nil {
		t.Fatal(err)
	}
	d.app = new(demoTestApp)
	main := d.tabs.tabWindows[0]
	target := &tabWindow{id: "target", pages: []string{"document-2"}, current: "document-2"}
	main.pages = []string{"document-1", "document-3"}
	d.tabs.tabWindows = append(d.tabs.tabWindows, target)
	d.page.Set(1)
	d.tabs.requestTabClose(target, "document-2")
	if target.closing != "document-2" || main.closing != "" || d.page.Get() != 1 {
		t.Fatal("close request escaped its workspace")
	}
	d.tabs.closeTab(target)
	if target.closing != "" || len(target.pages) != 0 || d.tabs.documents["document-2"] != nil || len(main.pages) != 2 {
		t.Fatal("confirmation closed the wrong page")
	}
	d.tabs.requestTabClose(target, "document-1")
	if target.closing != "" {
		t.Fatal("accepted a page owned by another window")
	}
}

func TestTabTransferCancelsSourceConfirmation(t *testing.T) {
	d, err := newDemo()
	if err != nil {
		t.Fatal(err)
	}
	d.app = new(demoTestApp)
	source := d.tabs.tabWindows[0]
	target := &tabWindow{id: "target"}
	d.tabs.tabWindows = append(d.tabs.tabWindows, target)
	d.tabs.requestTabClose(source, "document-2")
	d.tabs.transferTab(wui.TabTransfer{SourceWindow: source.id, TargetWindow: target.id, PageID: "document-2", Index: 0})
	d.tabs.closeTab(source) // A stale confirmation must not remove the moved model.
	if source.closing != "" || target.current != "document-2" || d.tabs.documents["document-2"] == nil {
		t.Fatal("transfer left a stale confirmation")
	}
}

func TestDetachedTabUsesTargetControlsOccupancy(t *testing.T) {
	for _, test := range []struct {
		info        gui.ChromeInfo
		inset, want float32
	}{
		{gui.ChromeInfo{Enabled: true, Controls: gui.ChromeControlsNative, ControlsBounds: geometry.Rect(12, 8, 68, 14)}, 0, 80},
		{gui.ChromeInfo{Enabled: true, Controls: gui.ChromeControlsNative, ControlsBounds: geometry.Rect(22, 8, 78, 14)}, 5, 95},
		{gui.ChromeInfo{Enabled: true, Controls: gui.ChromeControlsCustom, ControlsBounds: geometry.Rect(500, 8, 80, 14)}, 5, 0},
		{gui.ChromeInfo{}, 0, 0},
	} {
		if got := tabControlsInset(test.info, test.inset); got != test.want {
			t.Fatalf("controls inset=%g, want %g", got, test.want)
		}
	}
}

// 只捕获单子控件声明，直接验证示例通过 Update 写入的倍率和浮层策略。
type zoomPreviewContext struct {
	ui.BuildContext
	child ui.View
}

func (c *zoomPreviewContext) UpdateChild(_ ui.Bin, child ui.View, _ ...func(gui.Widget)) gui.Widget {
	c.child = child
	return nil
}

func TestDemoZoomPreview(t *testing.T) {
	d, err := newDemo()
	if err != nil {
		t.Fatal(err)
	}
	defer d.stopActivities()
	page := d.layout
	ctx := new(zoomPreviewContext)
	outer, scroll, inner := gui.NewZoom(), gui.NewScrollView(), gui.NewZoom()
	check := func(wantOuter, wantInner float32, popovers bool) {
		t.Helper()
		page.zoomPreview().Update(ctx, outer)
		ctx.child.(*ui.ScrollViewView).Update(ctx, scroll)
		ctx.child.(*ui.ZoomView).Update(ctx, inner)
		if scroll.Direction() != gui.ScrollVertical || ctx.child == nil {
			t.Fatal("预览没有在纵向滚动区域内提供缩放内容")
		}
		if outer.Scale() != wantOuter || inner.Scale() != wantInner {
			t.Fatalf("外层和内容倍率为 %g、%g，期望 %g、%g", outer.Scale(), inner.Scale(), wantOuter, wantInner)
		}
		if outer.ScalePopovers() != popovers || inner.ScalePopovers() != popovers {
			t.Fatalf("切换缩放范围后，内外两层应同时应用浮层设置 %t", popovers)
		}
	}
	check(1, 1, true)
	page.zoomPrefix.Set("sample")
	page.zoomFormat.Set(2)
	page.zoomScale.Set(1.25)
	check(1, 1.25, true)
	page.zoomPopovers.Set(false)
	check(1, 1.25, false)
	page.zoomBars.Set(true)
	check(1.25, 1, false)
	page.zoomScale.Set(.75)
	check(.75, 1, false)
	page.resetZoom()
	check(1, 1, true)
	if page.zoomBars.Get() || page.zoomPrefix.Get() != "sample" || page.zoomFormat.Get() != 2 {
		t.Fatal("重置缩放应恢复范围并保留已编辑的前缀和扩展名")
	}
}

func TestPageGutterIsOutsideScrollViewport(t *testing.T) {
	for _, origin := range []float32{0, 5} {
		scroll := gui.NewScrollView()
		view := page("gutter", "gutter", "test").(*ui.BoxView)
		box := view.Mount(nil).(*gui.LinearBox)
		view.Update(bodyContext{children: []gui.Widget{scroll}}, box)
		box.Measure(layout.Tight(geometry.Size{Width: 500, Height: 300}))
		box.Arrange(geometry.Rect(origin, origin, 500, 300))
		if scroll.Rect() != geometry.Rect(8, 8, 484, 284) {
			t.Fatalf("viewport gutter=%v", scroll.Rect())
		}
		if scroll.Snapshot().Bounds != geometry.Rect(origin+8, origin+8, 484, 284) {
			t.Fatal("gutter lost window-local semantics")
		}
	}
}

func TestRecordSortAndEditUseStableIDs(t *testing.T) {
	m := newRecordModel()
	m.sort("size", widgets.SortDescending)
	for i := 1; i < m.ItemsCount(); i++ {
		if m.ItemAt(i-1).Size < m.ItemAt(i).Size {
			t.Fatal("sizes not descending")
		}
	}
	id := m.RowID(0)
	m.setNote(id, "kept after reorder")
	m.sort("name", widgets.SortAscending)
	found := false
	for i := 0; i < m.ItemsCount(); i++ {
		r := m.ItemAt(i)
		if r.ID == id {
			found = true
			if r.Note != "kept after reorder" {
				t.Fatal("edit applied to index rather than row ID")
			}
		} else if r.Note != resource.RecordNote() {
			t.Fatal("another row was edited")
		}
	}
	if !found {
		t.Fatal("row lost during sorting")
	}
	m.sort("name", widgets.SortNone)
	if m.RowID(0) != "file-000" {
		t.Fatal("SortNone does not restore initial order")
	}
}

type layoutProbe struct {
	gui.WidgetBase
	constraint layout.Constraint
}

func (w *layoutProbe) Measure(c layout.Constraint) layout.Measurement {
	w.constraint = c
	return layout.Measured(geometry.Size{Width: c.Max.Width, Height: 450})
}

func TestFormScrollViewConstrainsWidthAndScrollsHeight(t *testing.T) {
	w := gui.NewScrollView()
	w.SetDirection(gui.ScrollVertical)
	child := new(layoutProbe)
	w.SetChild(child)
	w.Measure(layout.Loose(geometry.Size{Width: 500, Height: 300}))
	// 500 DIP 外宽扣除默认8 DIP纵条，内容在492 DIP换行。
	if child.constraint.Max.Width != 492 || child.constraint.Max.Height != layout.Inf {
		t.Fatal("form children need finite width and unbounded height")
	}
	w.Arrange(geometry.Rect(0, 0, 480, 300))
	w.SetScrollY(70)
	if got := child.Rect(); got != geometry.Rect(0, -70, 472, 450) {
		t.Fatalf("arranged %v", got)
	}
	if info := w.Snapshot(); info.Role != gui.RoleScrollView || len(info.Children) != 1 || info.MaxScrollY != 150 || info.MaxScrollX != 0 {
		t.Fatal("form omitted semantic subtree or exposed an incorrect range")
	}
}

// 只给 BoxView 提供已构造的测试孩子；布局属性由例程真实声明的 Update 应用。
// 不重建声明式协调器，不启动 Application 或文字排版。
type bodyContext struct {
	ui.BuildContext
	children []gui.Widget
}

func (ctx bodyContext) UpdateChildren(target ui.Container, views []ui.View, apply ...func(int, gui.Widget)) []gui.Widget {
	if len(views) != len(ctx.children) {
		panic("body declaration and test children differ")
	}
	for i, child := range ctx.children {
		target.AddChild(child)
		if len(apply) != 0 && apply[0] != nil {
			apply[0](i, child)
		}
	}
	return ctx.children
}

func TestBodyUsesAllocatedContentEdges(t *testing.T) {
	// 由宿主决定可用区域；例程不读取 Chrome 私有的边缘宽度，也不重复留白。
	// 同时覆盖无偏移分配与非零内容起点，后者的 Snapshot 仍须使用窗口坐标。
	for _, test := range []struct {
		name   string
		bounds geometry.Rectangle
	}{
		{"narrow-full", geometry.Rect(0, 0, 820, 600)},
		{"narrow-inset", geometry.Rect(5, 5, 810, 590)},
		{"wide-full", geometry.Rect(0, 0, 1120, 800)},
		{"wide-inset", geometry.Rect(5, 5, 1110, 790)},
	} {
		t.Run(test.name, func(t *testing.T) {
			side := new(surfaceWidget)
			side.SetLayoutManager(layout.NewFillLayout())
			side.SetChild(gui.NewLinearBox(layout.DirectionVertical))
			side.SetMinSize(geometry.Size{Width: 190})
			side.SetMaxSize(geometry.Size{Width: 190})
			content := gui.NewLinearBox(layout.DirectionVertical)
			content.SetMinSize(geometry.Size{Width: 200, Height: 2000})
			scroll := gui.NewScrollView()
			scroll.SetChild(content)
			view := demoBody(ui.VBox(), ui.VBox())
			body := view.Mount(nil).(*gui.LinearBox)
			view.Update(bodyContext{children: []gui.Widget{side, scroll}}, body)
			body.Measure(layout.Tight(test.bounds.Size))
			body.Arrange(test.bounds)
			if got := side.Rect(); got != geometry.Rect(0, 0, 190, test.bounds.Height) {
				t.Fatalf("navigation allocation %v adds unexpected outer padding", got)
			}
			if got := scroll.Rect(); got != geometry.Rect(190, 0, test.bounds.Width-190, test.bounds.Height) {
				t.Fatalf("scroll allocation %v does not fill the remaining content area", got)
			}
			var bar *gui.ScrollBar
			for _, child := range scroll.Children() {
				if b, ok := child.(*gui.ScrollBar); ok && b.Orientation() == layout.DirectionVertical {
					bar = b
				}
			}
			if bar == nil || !bar.Visible() || bar.Rect().Width != 8 {
				t.Fatal("应保留完整的8 DIP纵条占位")
			}
			want := geometry.Rect(test.bounds.X+test.bounds.Width-8, test.bounds.Y, 8, test.bounds.Height)
			if got := bar.Snapshot().Bounds; got != want {
				t.Fatalf("scrollbar bounds %v, want %v at the allocated right edge", got, want)
			}
			// 检查左右两个边缘都能命中完整滚动条，而不只是中心可点。
			for _, x := range []float32{test.bounds.Width - 7.5, test.bounds.Width - .5} {
				if got := gui.Pick(body, geometry.Point{X: x, Y: test.bounds.Height / 2}); got != bar {
					t.Fatalf("scrollbar edge x=%v picked %T, want the scrollbar", x, got)
				}
			}
		})
	}
}

// 高频呈现值和导航只通知局部订阅；窗口集合变化仍请求宿主协调。
func TestDemoLocalStateDoesNotRebuildApplication(t *testing.T) {
	d, err := newDemo()
	if err != nil {
		t.Fatal(err)
	}
	app := new(demoTestApp)
	d.app = app
	defer d.stopActivities()
	status, scroll, selection, navigation := 0, 0, 0, 0
	handles := []interface{ Disconnect() }{
		d.status.Connect(func() { status++ }),
		d.layout.scrollValue.Connect(func() { scroll++ }),
		d.editor.selection.Connect(func() { selection++ }),
		d.page.Connect(func() { navigation++ }),
	}
	defer func() {
		for _, h := range handles {
			h.Disconnect()
		}
	}()
	d.report("local status")
	d.layout.scrollValue.Set(42)
	d.editor.selection.Set(ui.TextSelection{Anchor: 1, Caret: 4})
	d.navigate(2)
	if status != 2 || scroll != 1 || selection != 1 || navigation != 1 || app.updates != 0 {
		t.Fatal("局部操作触发全应用重建或丢失通知", status, scroll, selection, navigation, app.updates)
	}
	d.tabs.newTabWindow()
	if app.updates == 0 || len(d.tabs.tabWindows) != 2 {
		t.Fatal("窗口集合变化没有请求宿主协调")
	}
}

// 构建声明不创建大文档、启动任务、改变业务模型或请求重建。
func TestDemoViewConstructionHasNoBusinessSideEffects(t *testing.T) {
	d, err := newDemo()
	if err != nil {
		t.Fatal(err)
	}
	app := new(demoTestApp)
	d.app = app
	defer d.stopActivities()
	for range 3 {
		for _, view := range []func() ui.View{d.basic.View, d.editor.View, d.layout.View, d.data.View, d.overlays.View, d.graphics.View, d.system.View, d.windows.View} {
			view().(*ui.BuildView).Build(nil)
		}
		d.tabs.View()
	}
	if app.updates != 0 || d.graphics.motion.Running() || d.system.tickTimer != nil || d.editor.extraText != ([3]*ui.TextModel{}) || d.editor.text.Revision() != 0 || len(d.tabs.documents) != 3 || d.overlays.commandCount.Get() != 0 || !d.overlays.commandEnabled.Get() {
		t.Fatal("视图构建产生业务副作用")
	}
}

func TestDemoTextEventsFollowDocumentAndDisconnect(t *testing.T) {
	d, err := newDemo()
	if err != nil {
		t.Fatal(err)
	}
	defer d.stopActivities()
	calls := 0
	h := d.editor.events[d.editor.text].Connect(func() { calls++ })
	if err := d.editor.text.Replace(ui.TextRange{}, "edit"); err != nil {
		t.Fatal(err)
	}
	d.editor.selectTextSample(1)
	if err := d.editor.editorModel().Replace(ui.TextRange{}, "other"); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatal("另一个文档污染订阅", calls)
	}
	h.Disconnect()
	d.editor.text.SetText("after release")
	if calls != 1 {
		t.Fatal("断开后仍接收文档事件")
	}
}

func TestDemoDialogAndDrawingActivityOwnership(t *testing.T) {
	d, err := newDemo()
	if err != nil {
		t.Fatal(err)
	}
	d.app = new(demoTestApp)
	defer d.stopActivities()
	if _, ok := d.mainDialog().(*wui.DialogView); !ok || d.overlays.mask.Get() {
		t.Fatal("初始应保留隐藏的对话框声明")
	}
	d.overlays.mask.Set(true)
	if _, ok := d.mainDialog().(*wui.DialogView); !ok {
		t.Fatal("主窗口没有使用正式 Dialog")
	}
	d.overlays.closeDialog()
	if _, ok := d.mainDialog().(*wui.DialogView); !ok || d.overlays.mask.Get() {
		t.Fatal("关闭时应保留声明以播放遮罩渐隐")
	}
	d.graphics.changeDrawing()
	if d.graphics.drawingGeneration.Get() != 1 {
		t.Fatal("内容请求未失效")
	}
	var frames signal.Signal0
	calls := 0
	d.graphics.frameConnection = frames.Connect(func() { calls++ })
	d.graphics.drawingFrames.Set(true)
	frames.Emit()
	d.navigate(3)
	frames.Emit()
	if calls != 1 || d.graphics.frameConnection != nil || d.graphics.drawingFrames.Get() || d.graphics.motion.Running() {
		t.Fatal("离开页面没有释放绘图帧订阅")
	}
}
