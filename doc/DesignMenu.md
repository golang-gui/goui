# GOUI 菜单(Menu)设计

> 状态：**已实现**（切片：`PopoverMenu`（右键/任意点）+ `MenuButton`）。定位：记
> "菜单的模型/渲染分离、为何复用 `ListData`、为何内部用 `ScrollView(ListView)`"。
> 参考 GTK4 的 `GMenuModel`/`GtkPopoverMenu`/`GtkMenuButton` 模型与渲染分离，
> 吸取其架构价值，用 GOUI 的 Go 惯例简化。

---

## 0. 一句话

菜单 = **模型**（`Menu`/`MenuItem`，纯数据，复用 `ListData`）+ **渲染宿主**
（`PopoverMenu` = `Popover` + `ScrollView(ListView)`，命令式控件）。模型与渲染
分离，同一模型可喂多个宿主；渲染器是内部细节，不进公共 API。

## 1. 对照 GTK4，取什么、简化什么

| GTK4 | GOUI | 取舍 |
|---|---|---|
| `GMenu`（GMenuModel 实现） | `Menu`（内嵌 `SliceListModel[*MenuItem]`） | `MenuModel` 嵌入 `ListData[*MenuItem]`，不另建列表通知协议，见 §2 |
| `GActionMap`/`SimpleAction` | `MenuItem.Action() func()` | GUI 动作使用 Go 闭包或可选 Command，不引入 GUI 字符串动作注册表 |
| `GtkPopoverMenu`（渲染器控件） | `PopoverMenu`（命令式控件） | 渲染器内部化：内部 `menuContent` 未导出 |
| `GtkMenuButton` | `MenuButton` | 对齐 `Button` 惯例（单 child + 点击弹出） |
| `GtkPopover::closed` | `gui.Popover.ConnectClosed` | 信号放宿主（Popover），控件转发 |

**已实现**：递归子菜单、跨层键盘导航及侧向定位，见
[子菜单设计](DesignMenuSubmenu.md)；[MenuBar／macOS 原生菜单栏](DesignMenuBar.md)
使用同一模型分别呈现。图标、模型级关闭信号和富控件菜单项不属于当前 Menu 契约；富内容可组合普通 Popover。
工作区约束、UI 菜单声明、通用 OnContextMenu 和 TabBar 上下文菜单沿用现有支持。

**ui 层**：MenuButton／MenuItem／MenuSeparator 只协调 GUI 模型。通过
`ui.MenuItem("Recent").Submenu(ui.MenuItem("Open", onOpen))` 声明分支。
结构不变时递归保留模型和最新回调，输入错误通过 OnOpenError 反馈，同步 Open 返回错误。

MenuButton 分组切换另见 [MenuButton 分组设计](DesignMenuButtonGroup.md)，
通过局部 MenuButtonGroup 容器自动关联后代菜单按钮，
允许普通按钮混排，不以子菜单实现为前置。MenuBar 接收菜单数据，独立管理
窗口内／系统菜单栏呈现；不将任意 MenuButton.Child 投影为原生菜单内容。

## 2. MenuModel 复用 ListData

`gui/list_model.go` 已把列表拆成两层：`ListModel`（计数 + `ConnectItems` 变更
通知）与 `ListData[T]`（再加 `ItemAt(i) T`）。菜单的模型需求逐字一致——条目数 +
按索引取值 + 变更通知 + 内建具体实现（`SliceListModel`）。

公开 `MenuModel` 接口嵌入 `ListData[*MenuItem]`，明确菜单用途但不重复列表协议。`Menu` 内嵌
`*SliceListModel[*MenuItem]`，复用 `ItemsCount/ItemAt/ConnectItems/
Insert/Remove/Set/Modify` 及变更通知；菜单修改在 GUI 线程进行：

```go
type Menu struct{ *SliceListModel[*MenuItem] }
type MenuModel interface { ListData[*MenuItem] }
func NewMenu() *Menu
func (m *Menu) Append(label string, action func()) *MenuItem
func (m *Menu) AppendSeparator() *MenuItem
func (m *Menu) AppendSubmenu(label string, submenu MenuModel) *MenuItem
```

- **`MenuItem` 是具体结构体，不是接口**（对照 `SliceListModel[int]` 的 `int`）：
  菜单项是数据记录，可以关联 Submenu，不存在第二种条目表示（分隔线是 `separator` 布尔字段），
  接口买不到任何东西。
- **变更通知的实时价值**：`PopoverMenu` 订阅 `ConnectItems` → 菜单打开期间
  `SetEnabled(false)`/`Append` 能实时重渲染（ListView 的既有机制），而不是打开
  那一刻的冻结快照。
- Menu 按实际成员维护条目变更订阅，支持条目借给多个模型，以及 Insert／SetItems／
  Modify 等入口；移出时解除对应通知。纯 Action 刷新不重建行，来源改变仍通知。

## 3. 渲染宿主：`PopoverMenu = Popover + ScrollView(ListView)`

菜单需要滚动与虚拟化（长菜单有正收益），因此渲染宿主直接复用
`ScrollView(ListView)`，而不是手写一个纵向行列表。

**为什么 ListView 可行**：菜单项数量适中，`ScrollView(ListView)` 的行高缓存与
虚拟化直接生效。但 ListView 不自带"自然高度"——`ScrollView.Measure` 对
Scrollable 返回的是约束 max，不是内容高度。所以**必须由 `PopoverMenu` 自己封顶
尺寸**，否则 popover 会把菜单量成 16384 高的巨块。

**内部结构**（`gui/menu.go`，全部未导出）：

```text
PopoverMenu（命令式控件）
└─ Popover（anchor 锚定，modal）
   └─ menuContent（内部 widget：内容尺寸，可显式限高）
      └─ ScrollView
         └─ ListView（model = ListData[*MenuItem]，delegate = menuItemDelegate）
```

**`menuContent.Measure`**（决定 popover 的自然尺寸，最终服从传入约束）：
- `naturalSize()`：O(n) 逐行测量（用 delegate 的 `Setup`/`Bind` 造一次性行
  widget，累计宽高），并缓存、模型变更时失效；
- 自然尺寸包含菜单内部留白；主体默认最小宽度 160 DIP，不设置默认最大宽度或最大高度。
- 最小宽度复用 `WidgetBase.SetMinSize`，不改写缓存的自然宽度；长文字继续撑宽，父级工作区硬约束优先。
- 显式限高或工作区限高且发生滚动时，限制高度，并额外预留滚动条和 6 DIP 间距。

**`maxHeight`**（默认 0，不限制；`SetMaxHeight` 可设置）：仅显式正值限制主体高度，
视口小于内容时 ScrollView 滚动条/滚轮/虚拟化生效。取消限制后恢复自然尺寸。
屏幕工作区约束和位置退避已按 [Popup 工作区设计](DesignPopupPlacement.md) 接入；
可用空间不足 160 DIP 时允许收缩，仅实际内容溢出时出现滚动条。最小宽度包含内部
留白，不包含宿主阴影；不影响通用 Popover、Tooltip 或 DropDown。

**菜单激活**：点击可用行先保存动作、`Hide()`，再调用 `Action()`；避免回调关闭窗口或重新开菜单后继续访问旧宿主。disabled 行
无操作、不关闭（点击无反馈，与 GTK4 一致）。
关闭回调中的 SetMenu(nil)／重复 Hide 属于正常清理，不取消已选动作；模型替换、重新显示
及动作来源失效仍取消旧动作。动作与关闭在同一次输入处理中同步完成，详见
[级联菜单激活契约](DesignMenuSubmenu.md#8-激活错误与重入)。

## 4. 单层键盘导航

PopoverMenu 在自己的内容树捕获未修改的 ↑↓、Home、End、Enter 和 Space。
↑↓ 循环选择可用项，Home/End 到首尾；跳过 nil、隐藏、禁用项与分隔线。
Enter/Space 先使用当前可用项，没有活动项时选择首项，再复用原有 activate：
先保存动作、关闭整链并释放模态输入，再核验来源并调用应用动作。
Escape 交根菜单的活动层控制器逐层返回。根菜单监听 OutsidePress 与 OwnerFocus 决定关闭。详见 [子菜单的按键路由](DesignMenuSubmenu.md#5-按键路由与活动层)。

活动项以 MenuItem 身份保存，模型更新时重新核验；关闭、卸载和模型替换清空。
选择后通过 ListView.Reveal 请求可见，滚动仍归 ScrollView。虚拟行 Bind 同步活动状态，
解绑清理高亮，Snapshot.Selected 表示活动项。鼠标与键盘共用这一份活动项，
行不另以物理 hover 驱动高亮，不手动覆盖 WidgetBase 的物理悬停状态。
2026-11-06：活动项的指针生命周期统一归 menuContent 的私有事件控制器管理。
控制器在 Capture 阶段处理 PointerMove/PointerDown，通过控件局部位置和现有 Pick
确定菜单行；命中 Label 或快捷键文本也回溯到其行。命中留白、滚动条、行尾间距、
禁用项或分隔线清空活动项。只监听内容的 pointer/contains crossing，进入时直接
按位置选择，覆盖没有普通 Motion 的原生 PointerEnter；离开时清空活动项，既处理
原生 PointerLeave，也处理菜单抓取期间坐标移出内容的 PointerMove。

物理 Hovered 仍由 EventDispatcher/WidgetBase 维护，不作为菜单第二个高亮来源。
menuContent.active 是唯一活动项，delegate 不再保存副本；行的 Selected、绘制及
Snapshot 是该活动项的投影。Selected 到 Hovered 的外观映射保留既有菜单样式兼容。
行仅负责内容、按压和点击，不再各自创建 MotionEventController 或发出 onHover。
同一活动项的重复移动不重新设置所有行；键盘导航不受指针静止、Reveal 或行复用影响，
下一次指针移动或按下才按实际位置接管。活动项为空时，键盘沿现有首尾规则重新选择。
按压样式仅用于仍为活动项的行，避免按住鼠标时键盘换行留下第二条强调。
隐藏、卸载、输入重置和模型替换清空活动项；虚拟行解绑只清理其投影，重新 Bind
从所属 menuContent 读取活动项，不将呈现资源复用解释为新的指针操作。
级联菜单另有 expanded 父项背景和有限移动保护，活动项不承担分支资源所有权；
活动项即时跟随命中，展开项使用较弱的 expanded Part，不伪造 Hovered。
移到其他项目或本层留白，宽限 250 ms 后关闭或替换旧子层，向子层斜移最多保护 500 ms；
离开菜单链清空活动项与任务并保留展开路径，等待明确关闭操作。
子层通过根授权和正常分发路径接收键盘，
不夺取主窗口原生焦点，也不添加对外导航／执行测试接口。

验证见 [菜单键盘验收](PlanMenuKeyboard.md)。

此处采用单一活动项，与 [Qt 6.8.3 QMenuPrivate::setCurrentAction](https://github.com/qt/qtbase/blob/v6.8.3/src/widgets/widgets/qmenu.cpp#L706)
集中替换 currentAction 并更新新旧行的源码行为一致；其键盘与鼠标路径均调用该入口。
此处参考状态归属，不引入 Qt 的焦点或对象体系。该参考核对于 2026-10-16，
是源码行为依据，不表示 GOUI 已通过 Qt 所支持的所有原生平台场景。

离开语义另于2026-11-06核对：
[GTK 4.18 GtkModelButton.pointer_cb](https://github.com/GNOME/gtk/blob/4.18.0/gtk/gtkmodelbutton.c#L1348)
在 contains-pointer 退出时清空所属 PopoverMenu 的活动项；
[Qt 6.8 QMenu.leaveEvent](https://github.com/qt/qtbase/blob/v6.8.0/src/widgets/widgets/qmenu.cpp#L3270)
在没有活动子菜单时清空当前操作。GOUI 采用菜单层拥有活动项及完整退出规则，
不照搬 GTK 焦点体系；子菜单时序另见当前级联设计。这些是固定版本源码行为，原生运行结果随 PR 记录。

## 共享命令与快捷键列（2026-11-04）

MenuItem 增加 Command/SetCommand 和 SetAction；后设置的操作来源替换前者。
Enabled 仍表示入口自身值，绘制、导航、点击与 Snapshot 另组合 Command.Enabled；
局部禁用不修改共享操作。PopoverMenu 在显示期间去重监听 Command，隐藏后断开。
活动／按下项实时禁用时取消未完成点击，关闭回调使来源失效后不再执行旧操作。

标题与快捷键由两个独立样式的 Label 承载，全菜单共享测量后的两列；不解析标题中的
空格或 Tab 作为布局语法。默认提示从 Command.Shortcuts 中首个有效 Gesture 获取。
保持 160 DIP 最小主体和既有工作区／滚动限制，详见 [DesignCommand](DesignCommand.md)。

## 可勾选菜单项（2026-11-21）

菜单项通过 `SetCommand` 引用 `Checkable=true` 的 Command 获得勾选外观；MenuItem
不另存 Checkable／Checked，也不提供第二套值修改或业务回调。普通 Action 项保持
原有语义。菜单点击、Enter／Space 和快捷键只激活共享操作，**不自动切换勾选**。
业务处理函数决定并提交实际值；拒绝、失败或尚未完成时不发布新值。菜单仍先隐藏、
释放模态输入并重新核验目标，再调用业务。程序发布状态不激活操作。

同一菜单内，只要存在一个可见且非分隔的可勾选项，所有普通行统一预留左侧
16 DIP 指示区和 8 DIP 间距。禁用项参与，隐藏项不参与，分隔线不受影响；没有
可勾选项时保留原来的布局。Checked 值改变只更新绘制与语义，不改变列宽、模型或
当前导航项；Checkable 能力变化重新测量。受工作区约束时继续按原规则压缩文字。

勾号由 Painter 绘制，不使用字体字符或嵌套 CheckButton。`menu-item` 的 `indicator`
Part 控制指示区背景、边框和前景色，Basic 提供明确兜底，Modern 随明暗与禁用状态
调整颜色；固定指示区尺寸属于控件布局，样式不改变其大小。行的 `style.Checked`
反映实际值，`Selected` 仍表示当前指针／键盘导航项，二者可组合。

Snapshot 使用 `RoleMenuItemCheckbox`，`MenuItemInfo` 增加 `Checkable`／`Checked`；
保留整行的边界、Enabled 和 Click 动作，不为装饰勾号增加交互节点。
菜单显示期间去重观察 Command 的能力和值；隐藏、显示失败、卸载或销毁时解除。
虚拟行 Bind／Unbind 清理旧投影，重新绑定时从 Command 读取当前值，避免复用污染。

声明式仍使用 MenuItem.Command／DefineCommand／CommandRef，状态由普通 Command
声明的 `.Checkable(true).Checked(value)` 或 `.BindChecked(source)` 提供。
同一作用域的菜单与快捷键共享对象，外部 CommandRef 只借用；详细示例与 GIO／Qt
官方契约参考见 [共享勾选状态设计](DesignCommand.md#共享勾选状态与显式提交2026-11-21)。

## 声明式命令接入

UI 的 Window 自动提供默认 CommandScope，可通过 Window.Commands 或局部 CommandScope.Commands
集中提供普通 Command 声明值，
也可在 MenuButton 的 MenuItem.DefineCommand 或后代 Shortcut.DefineCommand 中提供并
使用；MenuItem.Command("id") 与 Shortcut.Command("id") 只引用最近祖先定义。
CommandRef(object) 借用外部对象。命令 ID 独立于 Widget ID，同一作用域内只能有一份定义，
与引用顺序无关。默认内容与窗口快捷键共享窗口组，局部分组隔离同名操作。
菜单定义在宿主协调时登记，不等待弹出，关闭菜单不撤销。
上下文菜单转换使用 MenuFor(ctx,...)，按模型观察生命期维持作用域引用；临时模型没有
定义宿主，不接受 DefineCommand。Button 保持普通回调，Command 不成为 View、
Snapshot Widget 或自动化动作捷径。完整契约见 [DesignCommand](DesignCommand.md)。

## 声明式显示更新与身份（2026-11-24）

MenuButton 与 MenuBar 共用菜单协调。结构、条目种类及命令引用种类相同的更新，
保留 Menu 和 MenuItem；标题、启用和可见性通过现有 setter 原位同步，动作闭包读取
同位置的最新声明。不以显示属性变化重建整棵菜单模型。

标题更新保留动作绑定；禁用、隐藏及其往返仍通过 MenuItem 的 revision 使旧选择失效。
结构或操作种类改变仍重建模型，不把显示更新与动作身份失效混为一类。setter 和作用域
更新可能重入或销毁宿主，继续同步前核对当前声明式状态和控件生命期。
