# 通用模态与窗口内 Dialog、Toast

> 状态（2026-10-30）：通用 ModalScope、OverlayItem.Modal、Dialog、Toast 及其声明绑定已实现。
> 本机 X11 与 Windows Direct2D 验收通过；macOS 仅交叉编译，按用户要求跳过真机。
> 采用普通 Overlay 组合，不增加 HostOverlay。待补的设备交互验收见 [实体触屏](DesignTouchInput.md#实体触屏待验收)。

## 1. 分层和边界

`gui.ModalScope` 是附着于 Widget 子树、作用于所属 Root 的输入边界，不绘制、不布局、
不创建窗口、不处理关闭。Root 包括 Window 与 Popover；其它窗口不受影响。
`widgets.Dialog` 提供遮罩、内容卡片、关闭请求和可选 Caption 区域；
`widgets.Toast` 提供内容、计时和自隐藏。声明层通过 `wui.Toast(&handle)` 建立
展示位置，`ToastHandle.Show(view, duration)` 提交请求。位置与顺序继续由
`ui.OverlayItem` 控制。

首版是 Root 级模态，不根据父容器大小推断局部模态。背景 Enabled/Visible 和业务状态
保持不变；程序仍能修改后台数据。窗口拥有的装饰操作与内容输入分开。

## 2. ModalScope 契约

```go
func NewModalScope(widget Widget) *ModalScope
func (s *ModalScope) Active() bool
func (s *ModalScope) Destroy()
```

所有操作在 GUI 线程执行。构造允许尚未挂载；nil、已销毁 Widget 或重复关联属于
编程错误。挂载且自身和祖先可见时参与选择，禁用不撤销模态。多个边界按真实树的
绘制顺序选择最前方，不能按构造或连接顺序抢占。隐藏、卸载自动撤销；重新挂载
重新参与；Widget 销毁自动清理。Destroy 可重复调用，只移除关联，不销毁 Widget。

Root 内部保存候选集合、当前边界、进入前后台焦点、各边界最近焦点和修订号。
树/可见性/顺序变更更新选择，避免每次指针移动遍历整棵树。初始焦点在完整挂载后、
下一次输入前修复，已有有效内部焦点不被覆盖。Active 查询不触发外部焦点回调。

自定义全区域确认层可以直接组合；layer 的测量、背景、卡片和关闭信号由自身实现：

```go
gui.NewModalScope(layer)
overlay.AddOverlay(layer)
overlay.SetOverlayFill(layer, true)
layer.SetVisible(true)
```

隐藏 layer 撤销边界，再次显示重新参与；无需每次展示重新创建 scope。
UI 自定义 View 仍通过 Build／Update 管理同一个 GUI Widget。

### UI 覆盖项声明

```go
func (v *OverlayItemDecl) Modal(modal bool) *OverlayItemDecl

ui.Overlay(
    content,
    ui.OverlayItem(confirmationLayer.Visible(showDialog)).Fill(true).Modal(true),
)
```

Modal 默认 false，不放入 ViewBase；Root 级输入约束在覆盖项关系上显式声明，避免
普通 Label／Button 的公共修饰符带来意外的窗口级影响。Visible 属于 Child，Fill
决定布局，Modal 决定输入策略，彼此独立。非铺满覆盖项也可模态；不自动绘制遮罩、
关闭内容或赋予 Caption。false 或下一轮省略 Modal 只移除 UI 创建的边界，保留内容。

每个已输出 Widget 的覆盖项状态持有一个 Scope，普通重建复用；隐藏自动撤销参与，
重新显示保留最近焦点。子输出替换、Build 返回 nil、覆盖项移除或声明释放时清理，
新输出按原槽位声明重新关联。重排沿用 GUI 绘制顺序，窗口销毁只先释放 UI 关联，
不代替 Window 拆除或销毁控件树。沿用 UpdateChildren 的 apply 回调处理局部更新，
不增加 Root／BuildContext 特例、包装 Widget 或 UI 输入状态机。

关联由 UI 覆盖项唯一拥有，不同时对同一个 Child 手动 NewModalScope；重复关联
沿用 GUI 的编程错误契约。未声明 Modal 的覆盖项不干预控件自有的 Scope。

## 3. 输入与焦点

- 先正常命中，再验证目标是否属于活动边界；外部目标阻挡，不重新寻找下方目标。
- 捕获、目标、冒泡路径裁切到边界；所有阶段的窗口内容快捷键及空目标退避均受约束。
- Tab/Shift+Tab 只遍历内部并循环；无候选时消费 Tab，其它按键可交给边界本身。
- Window/Popover.SetFocusedWidget 验证同一 Root、存活、可见、启用、Focusable 和边界。
  nil 可以清空焦点，但后续按键不回退到后台；普通包含焦点状态仍按真实父链维护。
- 首次进入保存后台焦点，切换边界保存其内部焦点；退出顶层恢复下层，全部退出恢复
  后台。目标失效时选当前允许范围内候选或保持 nil。移除中间层不能丢失后台记录。
- 激活时取消后台手势、捕获、失效拖放、Tooltip，并按既有流程解绑 IME。输入法提交
  和 CommitText 不能落到后台编辑器。失去系统焦点/最小化不自动关闭逻辑模态。
- 回调可能隐藏、重排、销毁或替换边界，事件上下文校验修订号，旧路径立即失效；
  当前事件不重新派发给后台，失效抬起不能组成后台点击。不清空全部信号来兜底。

手势保存的控件树路径与模态传播路径是两份用途不同的数据。触摸和原生变换手势
从按下/Begin起保留宿主树根到命中目标的完整结构路径，用于校验原节点及祖先
关系。捕获、目标、冒泡仍只走从活动ModalScope开始的子路径；完整路径不使边界
外祖先参加手势或收到内容输入。

不能将裁切后的模态路径用于完整祖先关系比较，否则普通按下后的校验就会误判
节点已脱离树，取消内容轻点、滚动与变换。也不能通过放宽祖先校验来绕过问题：
隐藏、卸载、重设父级、切换模态或销毁宿主仍须取消旧接触，重新显示或挂载不能
复活它。此职责集中在GUI分发器；Dialog、声明式OverlayItem及各平台保持原有接口。

## 4. Popover 与 Chrome

Popover 依据 Anchor 判断所属上下文，并沿锚点链处理跨 Root。后台 Popup 收起，
后台 Anchor 的新请求不接管输入。保留 ModalTarget，增加可选 AnchoredModalTarget
（嵌入 ModalTarget 并提供 Anchor() Widget）；无来源的自定义目标仅在无边界时沿用
原行为。边界内菜单正常接管输入，关闭后返回原边界。

ModalScope 不安装为 Window.SetModalTarget，避免把 Widget 边界误作独立原生表面。
WindowChrome 继续负责真实窗口控制和缩放。被覆盖的后台 HeaderBar 不得命中；
但其布局几何仍参与窗口按钮高度查询，遮罩不改变按钮位置或大小。标题栏真实隐藏、
移除或尺寸改变时，按钮按新的布局更新，不能缓存旧高度掩盖变化。
活动遮罩可显式报告 Caption，沿用拖动及双击最大化/恢复语义。Caption 区域不同时
触发遮罩点击关闭。Native Chrome 的支持范围遵循现有能力，不模拟窗口移动。
自绘卡片的内边距和控件间隙也属于卡片，应明确报告 Client；不能仅用 Pick 命中
遮罩 Widget 就报告 Caption，因为同一 Widget.Paint 可能同时绘制遮罩与卡片。

## 5. 普通 Dialog

Dialog 为可放入普通 Overlay 的单子 Widget，使用 Fill(true)，自身绘制遮罩和卡片，
内容由正常遍历绘制。模态关联整个 Dialog：命令式按需 NewModalScope(dialog)，
声明式由 OverlayItem.Modal 管理；Dialog 不重复创建边界。通过 Open 和 Close 控制打开与关闭。
提供 Child、Padding（默认 24 DIP）、BackdropCaptionMode（默认 None）、
BackdropCaptionHeight（默认 40 DIP，仅 Top 模式使用）、
CloseOnOutside（默认 false）和 CloseRequest 信号。不预置标题、操作按钮或业务结果。
Escape 在内容/IME 未消费时请求关闭，遮罩完整左键点击可选请求关闭，不自动更改
应用状态。卡片内容测量决定尺寸，父硬约束优先；宽高偏好放 Child 上，大内容可组合
ScrollView。卡片默认居中，沿用结构矩形裁剪，不新增 Painter 能力。

公开入口为 NewDialog、Child／SetChild、Padding／SetPadding、BackdropCaptionMode／
SetBackdropCaptionMode、BackdropCaptionHeight／SetBackdropCaptionHeight、
CloseOnOutside／SetCloseOnOutside、Open／Close／Opened、Animated／SetAnimated、ConnectOpen 与 ConnectCloseRequest。
Padding 使用四边 Insets。卡片为 dialog 的 card Part，遮罩为 backdrop Part；
阴影在自己的结构矩形内预留支持范围，背景不隐式传给 Child。

BackdropCaptionMode 决定遮罩的窗口拖动范围。

- `BackdropCaptionNone` 下，CloseOnOutside 适用于整片遮罩。
- `BackdropCaptionAll` 将整片遮罩保留为 Caption。
- `BackdropCaptionTop` 只将 Dialog 自身局部坐标顶部默认 40 DIP 的窄带保留为
  Caption；卡片始终排除在外。窄带下边界及其下方按 CloseOnOutside 处理，即使
  仍在卡片上方也可以取消。实际区域限制在 Dialog 分配矩形内。

`BackdropCaptionHeight` 与 HeaderBar 高度、卡片顶部位置无关，不读取窗口标题栏
几何。允许零高度，此时 Top 没有 Caption 区域；负数、NaN、无穷大归零。
高度大于分配高度时仍不越界、不覆盖卡片。修改只影响后续命中，不请求布局或
重绘，也不为纯输入策略增加样式项。小窗口中卡片与窄带交叠时，卡片优先。

`SetBackdropCaption(true)` 和 `SetBackdropCaption(false)` 分别选择 All、None，
`BackdropCaption()` 报告是否启用任一种 Caption 模式。未识别的枚举值选择 None。
UI 提供同名模式常量及 `BackdropCaptionMode(mode)`，也支持布尔写法
`BackdropCaption(bool)`。两种 setter 写入同一个模式。
声明式 `BackdropCaptionHeight(height)` 支持显式零值；重建时省略该属性恢复
构造默认值 40 DIP，不遗留上一次高度。

关闭手势复用 ClickEventController，按下和松开均须在可关闭的遮罩区。移动或松开
时距按下位置超过 4 DIP 即取消这次点击，拖回起点也不会发出关闭请求。卡片本身、
内边距和控件间隙是普通客户区。窗口按钮和缩放边缘保留优先级。窗口移动使用
现有 Chrome 能力。宿主无法移动窗口时，Caption 仍是保留区。

Qt Quick 用 closePolicy 配置外部关闭条件，Flutter 用 barrierDismissible 配置
遮罩点击取消。这里沿用 GOUI 的 CloseRequest，并独立选择拖动区域。
[Qt Popup](https://doc.qt.io/qt-6/qml-qtquick-controls-popup.html#closePolicy-prop)、
[Flutter showDialog](https://api.flutter.dev/flutter/material/showDialog.html)

```go
ui.OverlayItem(
    wui.Dialog(content).Opened(showDialog).
        BackdropCaptionMode(wui.BackdropCaptionTop).
        BackdropCaptionHeight(40). // Optional; 40 DIP is the default.
        CloseOnOutside(true).
        OnCloseRequest(func() { showDialog = false; app.RequestUpdate() }),
).Fill(true).Modal(true)
```

### 遮罩过渡

`Dialog.Animated()` 默认返回 true。命令式使用 `SetAnimated(false)`，声明式使用
`Animated(false)`，可让显示和隐藏立即完成。声明中省略该选项会恢复默认值。
动画只对遮罩的预乘颜色做线性插值。卡片、阴影及内容不做透明度或几何变换。

| 操作 | 卡片和内容 | 遮罩及模态 |
| --- | --- | --- |
| 显示或挂入可见宿主 | 立即显示，允许操作 | 立即建立指定的模态边界，遮罩在 150 ms 内渐显 |
| 请求隐藏 | 立即停止绘制、命中、焦点及语义操作，保留挂载和内容状态 | 遮罩在 90 ms 内渐隐，结束时真正隐藏并解除模态、恢复背景焦点 |
| 初始隐藏、直接卸载或销毁 | 立即生效 | 不等待动画，不保留帧连接 |

`NewDialog()` 默认打开，挂入可见的 Overlay 后即可显示。提前准备时可以先调用
`Close()` 再挂载，需要展示时调用 `Open()`。这两个方法只改变打开目标，不负责挂载、
移除或创建模态边界。重复调用同一操作不会重启动画。
调用 `Close()` 后，`Opened()` 立即返回 false，私有卡片容器隐藏并使
内容退出映射，业务内容仍由 `Child()` 访问。渐隐期间 `gui.IsMapped(dialog)` 保持为
true，遮罩阻挡背景输入，不再产生关闭请求或提供 Caption。退出完成后 Dialog
退出呈现。快速重开时原模态边界继续生效，卡片可重新获得焦点。

`ConnectOpen(func(bool))` 和声明式 `OnOpen` 监听打开目标的变化，包括声明更新。
动画结束不再次通知。单纯触发 `CloseRequest` 不改变目标，由应用决定是否接受。
声明式使用 `Opened(showDialog)` 保留内容。条件构建返回 nil 立即卸载。
`Visible` 仍是独立的用户设置，`SetVisible(false)` 立即隐藏整个控件，不改变 Opened。

反向切换从当前强度出发，时长按剩余距离缩短。
中途关闭动效立即到达目标，重新启用不补播。未挂载、宿主已隐藏或帧调度报错时
直接采用目标状态。播放中退出映射会停止动画并断开帧连接。

参考 Qt Quick Controls 6.9.0 [Popup 可见性](https://github.com/qt/qtdeclarative/blob/v6.9.0/src/quicktemplates/qquickpopup.cpp#L2455-L2481)
与[退出完成处理](https://github.com/qt/qtdeclarative/blob/v6.9.0/src/quicktemplates/qquickpopup.cpp#L832-L890)。
GOUI 根据 Dialog 的呈现状态控制 ModalScope，私有卡片容器独立控制内容显隐。

### 顶部窄带验收（2026-11-11）

默认范围收窄为顶部 40 DIP，Demo 沿用默认值，八语提示改为“顶部窄带”。
`tests/window/widgets/dialog_toast` 提供 40/64 DIP 切换；自动流程检查高度更新、
跨区松开及窄带下方但卡片上方的取消。独立 Xvnc/Xfwm4 4.16.1 合成会话下，
Software/OpenGL llvmpipe 1x 的窗口自动流程、实际 Demo 亮暗四组原生输入均通过：
顶部 20 DIP 位置可拖动，40 DIP 边界及 100 DIP 位置取消，卡片与侧边拖动不误关。
单元测试在旧范围逻辑下可复现失败，修正后通过；完整结果随对应修复保留在 Git 历史中。

### 顶部遮罩策略历史验收（2026-11-11）

以下记录对应收窄前“卡片上方整片遮罩”的版本；当前范围以顶部窄带契约为准。

Demo 的“菜单与覆盖层”确认框使用 BackdropCaptionTop + CloseOnOutside(true)，
外层复用窗口级 OverlayItem.Modal(true)。八语提示说明上方拖动、两侧/下方点击
及 Esc 取消，完整操作流程见 [Demo 说明](../example/demo/README.md)。标签关闭确认
仍使用原有显式确认/取消策略；该选择由应用场景决定，不改变 Dialog 默认值。

Demo 接入验收（2026-11-11）：

- Demo 与八语资源测试、相关 vet 通过；隔离已跟踪源码的全仓测试 4862 通过、
  11 跳过。原工作区旧未跟踪例程和测试仍因已移除 API 编译失败，未改无关文件。
- 独立 Xvnc/Xfwm4 4.16.1 合成会话、Software/OpenGL llvmpipe 1x × 亮暗色四组
  实际 Demo 原生输入验收通过。上方单击不关闭，拖动窗口从 (400,200) 到 (450,232)，
  尺寸保持 1120×800；卡片空白单击/拖动与侧边拖动均不关闭、不移动窗口。两侧/
  下方遮罩、Esc 和取消按钮可关闭；点击侧栏上的遮罩仅取消，不切换页面。
- 通过遮罩像素和截图区域比较验证 F5/F6 未改变背景状态，输入框边框变化验证
  Tab/Shift+Tab 在输入框、取消、确认间循环。中文提示完整换行，亮暗卡片保持不透明。
  八语文字由资源测试覆盖，未声称八种语言均已做桌面排版验收。
- 首次驱动按 PID 未定位到窗口；窗口实际已经创建且未提供 _NET_WM_PID，改为
  专用会话内按标题定位。首次批量 Tab 后截图仍在卡片内确认按钮，未回到输入框，
  原断言失败；拆成独立按键并等待各次绘制后完成循环。两项均只修正验收驱动，
  未据此修改框架或放宽输入隔离断言。
- 四个正式验收进程退出码均为 0；额外初始观察窗口也已关闭。专用显示、WM 和会话
  总线已清理，未操作用户桌面或触发 Demo 的文件/URL/拖放功能。历史全仓测试可能
  操作独立桌面的剪贴板并在临时源码副本生成图片。未执行远端、其他 WM 或真实 HiDPI。

以下为控件实现阶段的既有验收记录：

- 包内断言覆盖左右和底部取消、卡片顶部边界、内边距、双向跨区松开和声明式模式
  切换。补充位移判断前，侧边远处松开及拖远后回到起点都会误发关闭请求。保留这
  两项回归断言，修正后通过。
- 独立 Xvnc/Xfwm4 合成会话中，Software 和 OpenGL llvmpipe 1x 的
  `tests/window/widgets/dialog_toast -auto` 均通过。两种后端用原生指针从卡片上方、
  HeaderBar 下方拖动，窗口从 (220, 120) 移到 (290, 162)，尺寸保持 840×660，
  Dialog 保持可见。卡片内边距和侧边拖动后保持原位置与可见状态。侧边、底部点击
  各发出一次关闭请求。无后台 Toast 触发，测试窗口正常退出。
- 隔离跟踪源码的 `CGO_ENABLED=0 go test -json -count=1 ./...` 通过 4852 项、
  跳过 11 项、失败 0 项。`go test -race -count=1 ./widgets ./widgets/ui` 与
  `go vet ./widgets ./widgets/ui ./tests/window/widgets/dialog_toast` 通过。
  原工作区直接运行全仓测试仍受旧未跟踪例程和测试的编译错误阻塞。
- Linux amd64、Windows amd64、macOS arm64 窗口例程构建通过。Windows 和
  macOS 的原生窗口交互待验收。

原生窗口 Destroy 通知与 UI 声明释放的先后不能凭用户 OnDestroy 回调推定；需要
检查最终清理时，在声明 Release 完成或 ui.Run 返回后验证。

## 6. 普通 Toast 与声明协调

GUI Toast 为单子 Widget，Show(content,duration) 每次是新展示，Close 结束展示。
duration<=0 为持续显示，普通内容更新不重启计时。悬停/内部聚焦暂停，隐藏/卸载停止
等待资源，生命周期校验后恢复或清理。此处隐藏指 Toast 自身显式隐藏；不承诺暂停
任意祖先隐藏／窗口最小化期间的时间流逝。新提示替换旧提示，不提供队列。阴影预留在
Widget 外框内，外围位置和顺序由普通 Overlay 决定，不自动处理另一个 Dialog 的状态。

ToastHandle 零值可用，使用后不能复制，一个句柄同时关联一个持久 Toast 声明。
Show(view,duration) error 与 Close() error 可以跨 goroutine 提交，GUI 操作在主线程完成。
未绑定/已释放返回 ErrToastUnavailable，不保存到未来挂载。nil 内容为参数错误。
每次请求使用内部序号；不比较 View，不要求业务换 ID。旧超时不得清理新请求。
无请求时声明组合不输出 Widget，Show 后协调实际 Toast；超时后请求清空并正常释放
声明子树，避免通用 Visible 属性重放导致复现。普通重建不重复展示或重置计时。
内部复用持久组合、现有局部更新及 UpdateChild，不为 Toast 增加 Root/BuildContext 特例。

GUI 入口：NewToast、Show(gui.Widget,time.Duration)、Close、ConnectClosed、
Child／SetChild、Padding／SetPadding。NewToast 默认未展示；Show 才开启一次展示。
SetChild 不重启计时；SetVisible 只隐藏／恢复当前展示，不能启动或复活已结束的请求。
隐藏保留剩余时间，卸载停止并释放 Timer 连接；重新挂载继续当前展示。默认 Padding
为 12 DIP。Clock 复用 Application.NewTimer，无额外 goroutine 或每帧轮询。

ToastHandle 在互斥保护下替换请求，并调用已有的线程安全 BuildContext.RequestUpdate。
返回 nil 表示接受请求，不保证随后一定显示：后续请求可以覆盖，声明释放可以丢弃。
持久 ToastView 使用 ObjectView 的 Release 解绑并暴露已有句柄；没有请求时 Build
返回 nil。内容 WidgetView 在 AfterUpdate 时开启新展示，确保子树已挂载；普通重建
只协调内容和属性，不再次 Show。局部 Build 暂无输出时隐藏／暂停，重新输出时继续。
旧请求的 AfterUpdate、Closed 或 timeout 不能清理当前请求。ToastView 可通过
Style、Padding／Paddings 自定义外表面，内容仍使用自己的样式；没有通用 Visible 修饰符。

```go
var toast wui.ToastHandle // 保存于应用组件状态，不在重建时重新创建

ui.OverlayItem(wui.Toast(&toast).ID("notifications")).OnPosition(
    func(available, size geometry.Size, p *geometry.Point) {
        *p = geometry.Point{X: (available.Width-size.Width)/2, Y: available.Height-size.Height-16}
    },
)

// 点击等事件中提交。关闭使用 toast.Close()。
err := toast.Show(ui.Label("Saved"), 3*time.Second)
```

## 7. 外观与语义

组件由 Basic 提供兜底，Modern 使用中性色卡片、圆角、边框和适量阴影，父控件不改写内容
StyleName。Dialog 的 backdrop/card 和 Toast 表面使用独立样式入口，Padding 是布局
属性。ModalScope 在关联节点 Attributes 提供通用模态信息；Dialog/Toast 各自报告
语义角色与内容，不伪造后台 Disabled，不为装饰添加动作。自动化仍走正常输入路径。

## 8. 验证与交付

包内覆盖完整事件路径、捕获快捷键、焦点验证、空候选、嵌套/中间层移除、重排、
可见性和跨 Root 生命周期、回调销毁、Popover Anchor、Chrome、拖放和语义。
Toast 回归覆盖重复请求、普通重建、旧超时、解绑和并发提交。窗口程序按 Testing
约定在 tests/window 中记录中文步骤，通过真实输入验证 Tab/快捷键/中文输入/菜单/
Caption 和外观。先在独立 X11 会话验证，再验证远端 Windows/macOS，运行全仓
go test ./... 及风险相关 race/跨目标编译。未验收的平台单独记录，不能视作通过。

## 9. 参考与取舍

- GTK4 4.18 起 [limit-events](https://docs.gtk.org/gtk4/property.Widget.limit-events.html)
  明确限制全局控制器进入模态内容，是传播边界的参考，不等于完整焦点隔离。
- Flutter [FocusScope](https://api.flutter.dev/flutter/widgets/FocusScope-class.html)
  提供焦点范围和最近焦点记录；不采用 Navigator/Route 体系。
- Compose Material3 [Snackbar](https://developer.android.com/develop/ui/compose/components/snackbar)
  采用声明宿主并向持久对象提交请求；GOUI 使用 ToastHandle，不引入协程或隐式追踪。
- Qt Quick 官方现行 [Popup.closePolicy](https://doc.qt.io/qt-6/qml-qtquick-controls-popup.html#closePolicy-prop)
  分别表达 Escape／外部点击等关闭条件；GOUI 采用小而独立的关闭请求，不引入 Popup 宿主。
- GTK 4.24.1 [WindowHandle](https://docs.gtk.org/gtk4/class.WindowHandle.html) 以专门 Widget
  定义窗口交互区域，Qt 6.12 [QWindow.startSystemMove](https://doc.qt.io/qt-6/qwindow.html#startSystemMove)
  请求原生移动。GOUI 沿用既有 Chrome 查询与原生移动链路，Dialog 仅计算区域；
  40 DIP 是 GOUI 的默认策略，不是这些框架的尺寸承诺。
- libadwaita 1.10 的 [Toast](https://gnome.pages.gitlab.gnome.org/libadwaita/doc/1-latest/class.Toast.html)
  提供 timeout、dismissed 和自定义内容；GOUI 选择普通 Widget 与单条替换，保留已有 Overlay，
  不采用 ToastOverlay、优先级或队列管理。

以上为公开契约参考与 GOUI 的设计选择，具体原生行为以窗口验证记录为准。
