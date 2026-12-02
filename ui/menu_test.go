package ui

import (
	"errors"
	"testing"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
)

func TestMenuBarApplicationItemsResolveCurrentBuild(t *testing.T) {
	r := newRoot()
	value, calls := 1, 0
	var latest *MenuItemDecl
	build := func(selectBranch bool) *MenuBarView {
		latest = MenuItem("About", func() { calls = value })
		branch := MenuItem("Help").Submenu(nil, latest)
		v := MenuBar(branch).Mode(gui.MenuBarInWindow)
		if selectBranch {
			return v.AppMenuItems(branch)
		}
		return v.AppMenuItems(nil, latest, latest)
	}
	bar := r.update(build(false)).(*gui.MenuBar)
	model := bar.Menu()
	leaf := model.ItemAt(0).Submenu().ItemAt(0)
	if len(bar.AppMenuItems()) != 1 || bar.AppMenuItems()[0] != leaf {
		t.Fatal("未解析当次声明引用")
	}
	value = 2
	r.update(build(true))
	if bar.Menu() != model || model.ItemAt(0).Submenu().ItemAt(0) != leaf || bar.AppMenuItems()[0] != model.ItemAt(0) {
		t.Fatal("仅改变迁移引用重建了菜单或保留了旧引用")
	}
	leaf.Action()() // 此处仅核对协调后的最新闭包，不作为输入验收。
	if calls != 2 {
		t.Fatal("迁移引用影响了最新动作协调")
	}
	r.update(MenuBar(MenuItem("Help").Submenu(MenuItem("About"))))
	if len(bar.AppMenuItems()) != 0 {
		t.Fatal("省略时没有恢复默认配置")
	}
}

func TestMenuBarApplicationItemsRejectAmbiguousDeclaration(t *testing.T) {
	r := newRoot()
	errors := 0
	build := func(duplicate bool) *MenuBarView {
		item := MenuItem("About")
		children := []*MenuItemDecl{item}
		if duplicate {
			children = append(children, item)
		}
		return MenuBar(MenuItem("Help").Submenu(children...)).AppMenuItems(item).OnError(func(error) { errors++ })
	}
	bar := r.update(build(true)).(*gui.MenuBar)
	r.update(build(true))
	if errors != 1 || len(bar.AppMenuItems()) != 0 {
		t.Fatal("歧义引用未拒绝或重复报告")
	}
	r.update(build(false))
	if len(bar.AppMenuItems()) != 1 {
		t.Fatal("有效引用未恢复")
	}
	r.update(build(true))
	if errors != 2 {
		t.Fatal("恢复后再次错误未报告")
	}
}

func TestMenuConvertsDeclarationsWithoutExecutingActions(t *testing.T) {
	called := 0
	item := MenuItem("Open", func() { called++ }).Enabled(false)
	menu := Menu(nil, item, MenuSeparator())
	if menu.ItemsCount() != 2 || menu.ItemAt(0).Label() != "Open" || menu.ItemAt(0).Enabled() || !menu.ItemAt(1).Separator() || called != 0 {
		t.Fatal("menu conversion lost metadata or executed an action")
	}
	item.Enabled(true)
	if menu.ItemAt(0).Enabled() || Menu(item).ItemAt(0) == menu.ItemAt(0) {
		t.Fatal("conversion did not copy declaration values into independent items")
	}
	menu.ItemAt(0).Action()()
	if called != 1 || Menu().ItemsCount() != 0 {
		t.Fatal("action was lost or empty declaration produced items")
	}
}

func TestMenuButtonMountsAndBuildsMenu(t *testing.T) {
	root := newRoot()

	widget := root.update(MenuButton("File").Menu(
		MenuItem("Open", func() {}),
		MenuItem("Close", func() {}).Enabled(false),
		MenuSeparator(),
		MenuItem("Quit", func() {}),
	)).(*gui.MenuButton)

	model := widget.Menu()
	if model == nil {
		t.Fatal("MenuButton should have a menu model")
	}
	if got := model.ItemsCount(); got != 4 {
		t.Fatalf("menu item count = %d, want 4", got)
	}
	if it := model.ItemAt(0); it.Label() != "Open" || !it.Enabled() {
		t.Fatalf("item 0 unexpected: label=%q enabled=%v", it.Label(), it.Enabled())
	}
	if it := model.ItemAt(1); it.Label() != "Close" || it.Enabled() {
		t.Fatalf("item 1 unexpected: label=%q enabled=%v", it.Label(), it.Enabled())
	}
	if it := model.ItemAt(2); !it.Separator() {
		t.Fatal("item 2 should be a separator")
	}
}

func TestMenuButtonUpdatesChildLabel(t *testing.T) {
	root := newRoot()
	button := root.update(MenuButton("File")).(*gui.MenuButton)

	children := button.Children()
	if len(children) != 1 || children[0].(*gui.Label).Text() != "File" {
		t.Fatalf("unexpected button child: %v", children)
	}
	child := children[0]

	root.update(MenuButton("Edit"))
	children = button.Children()
	if len(children) != 1 || children[0] != child || children[0].(*gui.Label).Text() != "Edit" {
		t.Fatalf("button child was not updated in place: %v", children)
	}
}

func TestMenuButtonPaddingReconcilesAndRestoresDefault(t *testing.T) {
	root := newRoot()
	view := func() *MenuButtonView { return MenuButton("File").Menu(MenuItem("Run")) }
	button := root.update(view()).(*gui.MenuButton)
	model := button.Menu()
	padding := geometry.Insets{Left: 6, Right: 6, Top: 4, Bottom: 4}
	root.update(view().Paddings(padding))
	if button.Padding() != padding || button.Menu() != model {
		t.Fatal("菜单按钮内边距未协调或替换了菜单模型")
	}
	root.update(view().Padding(0))
	if button.Padding() != (geometry.Insets{}) {
		t.Fatal("显式零内边距未生效")
	}
	root.update(view())
	if button.Padding() != geometry.UniformInsets(6) || button.Menu() != model {
		t.Fatal("省略配置未恢复构造默认值或丢失模型")
	}
}

func TestMenuBarItemPaddingReconcilesAndRestoresDefault(t *testing.T) {
	root := newRoot()
	view := func() *MenuBarView { return MenuBar(MenuItem("File").Submenu(MenuItem("Run"))) }
	bar := root.update(view()).(*gui.MenuBar)
	model := bar.Menu()
	first := bar.Children()[0].Children()[0]
	padding := geometry.Insets{Left: 6, Right: 6, Top: 4, Bottom: 4}
	root.update(view().ItemPaddings(padding))
	if bar.ItemPadding() != padding || first.(*gui.MenuButton).Padding() != padding || bar.Menu() != model {
		t.Fatal("菜单栏内边距未协调或替换了模型")
	}
	root.update(view().ItemPadding(0))
	if bar.ItemPadding() != (geometry.Insets{}) || first.(*gui.MenuButton).Padding() != (geometry.Insets{}) {
		t.Fatal("菜单栏显式零内边距未生效")
	}
	root.update(view())
	if bar.ItemPadding() != geometry.UniformInsets(6) || first.(*gui.MenuButton).Padding() != geometry.UniformInsets(6) || bar.Menu() != model || bar.Children()[0].Children()[0] != first {
		t.Fatal("省略配置未恢复默认值或替换了已有按钮")
	}
}

func TestMenuButtonCustomChild(t *testing.T) {
	root := newRoot()
	widget := root.update(MenuButton().Child(Label("icon")).Menu(
		MenuItem("Open", func() {}),
	)).(*gui.MenuButton)

	children := widget.Children()
	if len(children) != 1 || children[0].(*gui.Label).Text() != "icon" {
		t.Fatalf("custom child not applied: %v", children)
	}
}

func TestMenuButtonFingerprintSkipsUnchangedMenu(t *testing.T) {
	root := newRoot()
	first := root.update(MenuButton("File").Menu(
		MenuItem("Open", func() {}),
		MenuItem("Close", func() {}),
	)).(*gui.MenuButton)
	firstModel := first.Menu()
	if firstModel == nil {
		t.Fatal("expected a menu model")
	}

	// Same items (rebuilt descriptors) must not rebuild the model (fingerprint
	// unchanged), leaving the existing model pointer intact.
	root.update(MenuButton("File").Menu(
		MenuItem("Open", func() {}),
		MenuItem("Close", func() {}),
	))
	if got := first.Menu(); got != firstModel {
		t.Fatal("unchanged menu should not be rebuilt")
	}

	// 显示和可用性原位更新；禁用仍由 MenuItem 的 revision 使旧动作失效。
	root.update(MenuButton("File").Menu(
		MenuItem("Open", func() {}),
		MenuItem("Close", func() {}).Enabled(false),
	))
	if got := first.Menu(); got != firstModel || got.ItemAt(1).Enabled() {
		t.Fatal("可用性更新替换模型或未禁用条目")
	}
}

func TestMenuButtonEmptyMenuClearsModel(t *testing.T) {
	root := newRoot()
	button := root.update(MenuButton("File").Menu(MenuItem("a", func() {}))).(*gui.MenuButton)
	if button.Menu() == nil {
		t.Fatal("expected a menu model")
	}
	root.update(MenuButton("File"))
	if got := button.Menu(); got != nil && got.ItemsCount() != 0 {
		t.Fatalf("expected cleared/empty menu, got %d items", got.ItemsCount())
	}
}

func TestMenuButtonResetMenuFromEmpty(t *testing.T) {
	root := newRoot()
	button := root.update(MenuButton("File")).(*gui.MenuButton)
	if button.Menu() != nil {
		t.Fatal("empty button should have no menu")
	}
	root.update(MenuButton("File").Menu(MenuItem("Open", func() {})))
	if got := button.Menu(); got == nil || got.ItemsCount() != 1 {
		t.Fatalf("expected a rebuilt menu, got %v", got)
	}
}

// 显式组声明没有视觉包装；同名分支、重建与移除各自保持明确归属。
func TestMenuButtonGroupDeclarationsAndLatestActions(t *testing.T) {
	r := newRoot()
	t.Cleanup(r.unmountHost)
	generation, got := 1, 0
	build := func() View {
		captured := generation
		return VBox(
			MenuButtonGroup(
				MenuButton("File").ID("file").Menu(MenuItem("Open", func() { got = captured })),
				MenuButton("Edit").ID("edit").Menu(MenuItem("Undo", nil)),
				Button("Run"),
			),
			VBox(MenuButtonGroup(MenuButton("View").Menu(MenuItem("Zoom", nil)))).ID("second"),
		)
	}
	root := r.update(build()).(*gui.LinearBox)
	box := root.Children()[0].(*gui.MenuButtonGroup)
	file, edit := box.Children()[0].(*gui.MenuButton), box.Children()[1].(*gui.MenuButton)
	other := root.Children()[1].Children()[0].Children()[0].(*gui.MenuButton)
	group := file.Group()
	model := file.Menu()
	if group == nil || edit.Group() != group || other.Group() == group || box.ID() != "" || len(box.Children()) != 3 {
		t.Fatal("组声明改变了实际树或混淆同名分支")
	}
	generation = 2
	r.update(build())
	if root.Children()[0] != box || box.Children()[0] != file || file.Group() != group || file.Menu() != model {
		t.Fatal("无关重建替换了 Widget、组或菜单模型")
	}
	model.ItemAt(0).Action()()
	if got != 2 {
		t.Fatal("稳定菜单模型仍使用旧动作闭包", got)
	}
	r.update(MenuButtonGroup(MenuButton("File").Menu(MenuItem("Open", nil))))
	if file.Group() != nil || edit.Group() != nil || other.Group() != nil {
		t.Fatal("移除声明后成员仍关联旧组")
	}
	got = 0
	model.ItemAt(0).Action()()
	if got != 0 {
		t.Fatal("卸载后旧模型仍持有声明动作")
	}
}

func TestMenuButtonGroupNearestContainer(t *testing.T) {
	r := newRoot()
	t.Cleanup(r.unmountHost)
	root := r.update(MenuButtonGroup(
		MenuButton("Outer"),
		MenuButtonGroup(MenuButton("Inner")),
		HBox(MenuButton("Descendant"), Button("Ordinary")),
	)).(*gui.MenuButtonGroup)
	outer := root.Children()[0].(*gui.MenuButton)
	inner := root.Children()[1].(*gui.MenuButtonGroup)
	descendant := root.Children()[2].Children()[0].(*gui.MenuButton)
	if outer.Group() != root || descendant.Group() != root || inner.Children()[0].(*gui.MenuButton).Group() != inner {
		t.Fatal("没有采用最近的实际容器")
	}
	independent := r.update(MenuButton("Independent")).(*gui.MenuButton)
	if outer.Group() != nil || descendant.Group() != nil {
		t.Fatal("销毁后仍保留组")
	}
	if independent.Group() != nil {
		t.Fatal("独立按钮关联了旧组")
	}
}

func TestMenuButtonGroupTransferUpdatesAncestorWithoutReplacingState(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(map[bool]string{false: "成功", true: "回滚"}[fail], func(t *testing.T) {
			a, b := transferRoots()
			t.Cleanup(a.unmountHost)
			t.Cleanup(b.unmountHost)
			generation, called := 1, 0
			declaration := func() *MenuButtonView {
				captured := generation
				return MenuButton("Moving").ID("moving").Menu(
					MenuItem("Action", func() { called = captured }),
				)
			}
			source := a.update(MenuButtonGroup(declaration())).(*gui.MenuButtonGroup)
			target := b.update(MenuButtonGroup(
				MenuButton("Resident").ID("resident").Menu(MenuItem("Other", nil)),
			)).(*gui.MenuButtonGroup)
			moving := source.Children()[0].(*gui.MenuButton)
			old, destination := moving.Group(), target.Children()[0].(*gui.MenuButton).Group()
			model := moving.Menu()
			failure := errors.New("移交失败")
			err := (&Coordinator{owner: a.root}).TransferChild(moving, target, func() error {
				if fail {
					return failure
				}
				source.RemoveChild(moving)
				target.AddChild(moving)
				return nil
			}, func() {
				if moving.Group() != destination || moving.Menu() != model {
					t.Fatal("移交完成前没有刷新祖先关联，或替换了菜单模型")
				}
			})
			if fail {
				if err != failure || moving.Group() != old || moving.Menu() != model {
					t.Fatal("失败回滚改变了组或模型", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			generation = 2
			b.update(MenuButtonGroup(
				MenuButton("Resident").ID("resident").Menu(MenuItem("Other", nil)),
				declaration(),
			))
			a.unmountHost()
			if moving.Group() != destination || moving.Menu() != model || target.Children()[1] != moving {
				t.Fatal("移交后重建或源 Root 卸载改变了组、模型或 Widget")
			}
			model.ItemAt(0).Action()()
			if called != 2 {
				t.Fatal("移交后仍执行源声明闭包", called)
			}
			b.unmountHost()
			if moving.Group() != nil {
				t.Fatal("目标释放后残留组关联")
			}
		})
	}
}

func TestMenuButtonGroupDeclarationTransfersWithContent(t *testing.T) {
	a, b := transferRoots()
	t.Cleanup(a.unmountHost)
	t.Cleanup(b.unmountHost)
	source := a.update(VBox(MenuButtonGroup(
		MenuButton("File").Menu(MenuItem("Open", nil)),
		MenuButton("Edit").Menu(MenuItem("Undo", nil)),
	))).(*gui.LinearBox)
	target := b.update(VBox()).(*gui.LinearBox)
	content := source.Children()[0]
	file, edit := content.Children()[0].(*gui.MenuButton), content.Children()[1].(*gui.MenuButton)
	group := file.Group()
	if err := (&Coordinator{owner: a.root}).TransferChild(content, target, func() error {
		source.RemoveChild(content)
		target.AddChild(content)
		return nil
	}, nil); err != nil {
		t.Fatal(err)
	}
	a.unmountHost()
	if file.Group() != group || edit.Group() != group || target.Children()[0] != content {
		t.Fatal("完整容器声明移交后组实例被重新创建或释放")
	}
	b.unmountHost()
	if file.Group() != nil || edit.Group() != nil {
		t.Fatal("完整组声明未在目标 Root 释放")
	}
}

// 直接引用外部命令无需作用域，换对象时保留菜单模型且不修改外部状态。
func TestMenuCommandRefOwnershipAndReplacement(t *testing.T) {
	first, second := gui.NewCommand(), gui.NewCommand()
	first.SetCheckable(true)
	first.SetChecked(true)
	a, b := 0, 0
	first.ConnectActivate(func() { a++ })
	second.ConnectActivate(func() { b++ })
	second.SetEnabled(false)
	for _, model := range []MenuModel{
		Menu(MenuItem("Run").CommandRef(first)),
		MenuFor(nil, MenuItem("Run").CommandRef(first)),
	} {
		if model.ItemAt(0).Command() != first || model.ItemAt(0).Action() != nil {
			t.Fatal("无上下文菜单没有借用外部命令")
		}
	}
	r := newRoot()
	defer r.unmountHost()
	build := func(command *gui.Command) View {
		return MenuButton("Menu").Menu(MenuItem("Run").CommandRef(command))
	}
	button := r.update(build(first)).(*gui.MenuButton)
	model := button.Menu()
	r.update(build(second))
	if button.Menu() != model || model.ItemAt(0).Command() != second || second.Enabled() == true || a != 0 || b != 0 {
		t.Fatal("替换借用对象重建菜单、执行操作或修改了外部状态")
	}
	second.SetEnabled(true)
	model.ItemAt(0).Command().Activate()
	if a != 0 || b != 1 {
		t.Fatal("菜单引用了旧操作")
	}
	// 普通函数、ID 和对象三种来源互斥，后设置者生效。
	r.update(MenuButton("Menu").Menu(MenuItem("Run", func() { a += 10 })))
	button.Menu().ItemAt(0).Action()()
	if a != 10 || button.Menu().ItemAt(0).Command() != nil {
		t.Fatal("外部命令未被普通回调替换")
	}
	if MenuItem("Run").CommandRef(first).Command("run").commandRef != nil || MenuItem("Run").Command("run").CommandRef(first).commandID != "" {
		t.Fatal("ID 与对象模式未互斥")
	}
	r.update(build(first))
	r.unmountHost()
	first.Activate()
	second.Activate()
	if a != 11 || b != 2 || !first.Enabled() || !second.Enabled() || !first.Checkable() || !first.Checked() || second.Checkable() {
		t.Fatal("卸载修改了外部命令或其处理者")
	}
}

func TestMenuCommandRefNotificationCanUnmountOwner(t *testing.T) {
	r := newRoot()
	defer r.unmountHost()
	first, second := gui.NewCommand(), gui.NewCommand()
	view := func(c *gui.Command) View {
		return MenuButton("Menu").Menu(MenuItem("A").CommandRef(c), MenuItem("B").CommandRef(c))
	}
	button := r.update(view(first)).(*gui.MenuButton)
	button.Menu().ConnectItems(func() { r.unmountHost() })
	r.update(view(second))
	if r.root != nil || !first.Enabled() || !second.Enabled() {
		t.Fatal("换目标通知没有安全卸载或影响了外部所有权")
	}
}

func TestMenuSubmenuDeclarationsAndLatestActions(t *testing.T) {
	root := newRoot()
	called := 0
	view := func(value int) *MenuButtonView {
		return MenuButton("File").Menu(MenuItem("Recent").Submenu(nil, MenuItem("More").Submenu(MenuItem("Open", func() { called = value }))))
	}
	button := root.update(view(1)).(*gui.MenuButton)
	model := button.Menu()
	child := model.ItemAt(0).Submenu()
	grand := child.ItemAt(0).Submenu()
	if grand == nil || grand.ItemsCount() != 1 {
		t.Fatal("嵌套声明未生成子模型")
	}
	root.update(view(2))
	if button.Menu() != model || model.ItemAt(0).Submenu() != child || child.ItemAt(0).Submenu() != grand {
		t.Fatal("无结构变化时重建了递归模型")
	}
	grand.ItemAt(0).Action()()
	if called != 2 {
		t.Fatal("子项动作闭包未读取最新声明")
	}
	root.update(MenuButton("File").Menu(MenuItem("Recent").Submenu()))
	branch := button.Menu().ItemAt(0)
	if branch.Submenu() == nil || branch.Submenu().ItemsCount() != 0 || branch.Action() != nil {
		t.Fatal("空 Submenu 未保留分支身份")
	}
	if Menu(MenuItem("Leaf", func() {}).Submenu(nil)).ItemAt(0).Action() != nil {
		t.Fatal("空分支保留了旧动作")
	}
}

func TestMenuSubmenuCommandRefsAndCycles(t *testing.T) {
	root := newRoot()
	first, second := gui.NewCommand(), gui.NewCommand()
	view := func(c *gui.Command) *MenuButtonView {
		return MenuButton("Menu").Menu(MenuItem("Parent").Submenu(MenuItem("Run").CommandRef(c)))
	}
	button := root.update(view(first)).(*gui.MenuButton)
	model := button.Menu()
	root.update(view(second))
	if button.Menu() != model || model.ItemAt(0).Submenu().ItemAt(0).Command() != second {
		t.Fatal("嵌套借用命令未原位替换")
	}
	temp := MenuFor(nil, MenuItem("Parent").Submenu(MenuItem("Missing").Command("missing")))
	if temp.ItemAt(0).Submenu().ItemAt(0).Command().Enabled() {
		t.Fatal("缺失命令在子菜单中仍启用")
	}
	entry := MenuItem("Cycle")
	entry.Submenu(entry)
	defer func() {
		if recover() == nil {
			t.Fatal("循环声明未被拒绝")
		}
	}()
	Menu(entry)
}

func TestMenuSubmenuDefinesCommandsInHostScope(t *testing.T) {
	root := newRoot()
	calls := 0
	build := func(value int) View {
		return CommandScope(MenuButton("Menu").ID("menu").Menu(MenuItem("Branch").Submenu(
			MenuItem("One").DefineCommand(Command("one").OnActivate(func() { calls = value })),
			MenuItem("Two").DefineCommand(Command("two").OnActivate(func() { calls = value + 1 })),
			MenuItem("Three").DefineCommand(Command("three").OnActivate(func() { calls = value + 2 })),
		)))
	}
	button := root.update(build(10)).(*gui.MenuButton)
	model := button.Menu()
	child := model.ItemAt(0).Submenu()
	commands := []*gui.Command{child.ItemAt(0).Command(), child.ItemAt(1).Command(), child.ItemAt(2).Command()}
	for i, c := range commands {
		if c == nil || !c.Enabled() {
			t.Fatal("深层命令未加入宿主范围", i)
		}
	}
	root.update(build(20))
	if button.Menu() != model {
		t.Fatal("仅命令回调刷新重建了菜单")
	}
	for i, c := range commands {
		c.Activate()
		if calls != 20+i {
			t.Fatal("深层命令使用了旧回调", i, calls)
		}
	}
	root.unmountHost()
	for _, c := range commands {
		if c.Enabled() {
			t.Fatal("卸载后深层命令仍启用")
		}
		c.Activate()
	}
	if calls != 22 {
		t.Fatal("卸载后仍可执行命令")
	}
}

func TestMenuBarCoordinatesLatestDeclarations(t *testing.T) {
	root := newRoot()
	calls := 0
	build := func(value int) *MenuBarView {
		return MenuBar(MenuItem("File").Submenu(MenuItem("Run", func() { calls = value }))).Mode(gui.MenuBarInWindow)
	}
	bar := root.update(build(1)).(*gui.MenuBar)
	model := bar.Menu()
	leaf := model.ItemAt(0).Submenu().ItemAt(0)
	if bar.Mode() != gui.MenuBarInWindow || len(bar.Children()) != 1 {
		t.Fatal("菜单栏声明未协调到 GUI")
	}
	root.update(build(2))
	if bar.Menu() != model {
		t.Fatal("仅回调更新重建了菜单模型")
	}
	leaf.Action()()
	if calls != 2 {
		t.Fatal("菜单栏动作使用了旧声明")
	}
	root.update(MenuBar(MenuItem("文件").Submenu(MenuItem("运行", func() { calls = 3 }).Visible(false))))
	if bar.Menu() != model || bar.Menu().ItemAt(0).Submenu().ItemAt(0).Visible() || bar.Mode() != gui.MenuBarAuto {
		t.Fatal("语言、可见性或模式没有同步")
	}
}
func TestMenuBarCommandsShareScopeReconciliation(t *testing.T) {
	root := newRoot()
	calls := 0
	build := func(value int) View {
		return CommandScope(MenuBar(MenuItem("File").Submenu(
			MenuItem("Run").DefineCommand(Command("run").OnActivate(func() { calls = value })),
			MenuItem("Missing").Command("missing"),
		)))
	}
	bar := root.update(build(1)).(*gui.MenuBar)
	model := bar.Menu()
	child := model.ItemAt(0).Submenu()
	command := child.ItemAt(0).Command()
	if command == nil || !command.Enabled() || child.ItemAt(1).Command().Enabled() {
		t.Fatal("菜单栏未复用命令范围解析")
	}
	root.update(build(4))
	if bar.Menu() != model || child.ItemAt(0).Command() != command {
		t.Fatal("更新丢失了模型或命令身份")
	}
	command.Activate()
	if calls != 4 {
		t.Fatal("命令未使用最新闭包")
	}
	root.update(Label("replacement"))
	command.Activate()
	if calls != 4 {
		t.Fatal("卸载未释放菜单命令连接")
	}
}

func TestMenuBarDisplayUpdatePreservesItemIdentity(t *testing.T) {
	root := newRoot()
	calls := 0
	build := func(title string, value int) *MenuBarView {
		return MenuBar(MenuItem(title).Submenu(MenuItem(title, func() { calls = value })))
	}
	bar := root.update(build("Run", 1)).(*gui.MenuBar)
	model := bar.Menu()
	branch := model.ItemAt(0)
	children := branch.Submenu()
	leaf := children.ItemAt(0)
	root.update(build("运行", 2))
	if bar.Menu() != model || model.ItemAt(0) != branch || branch.Submenu() != children || children.ItemAt(0) != leaf || leaf.Label() != "运行" {
		t.Fatal("仅标题更新替换了模型或动作项身份")
	}
	leaf.Action()()
	if calls != 2 {
		t.Fatal("保留的动作项未读取最新声明")
	}
}
