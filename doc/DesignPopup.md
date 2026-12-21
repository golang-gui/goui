# Popup 与 Popover

`platform.Popup` 是真实的原生浮动绘制表面；`gui.Popover` 是独立的逻辑 Root，
可以使用原生 Popup，也可以在 owner 的绘制目标中呈现。菜单、下拉和 Tooltip
使用同一个 Popover 内核，不根据平台分别实现控件行为。

普通 `gui.Overlay` 仍是布局容器，其子控件属于普通 Widget 树；Popover 的 Overlay
呈现是 GUI 内核的浮层承载，不要求应用更换或包装自己的根 Widget。

## 默认表面与显式外观

Popover 与 SharedPopover 的空样式名表示无装饰。内容决定自然尺寸，使用完整表面。
即使主题定义了 `popover` 规则，也不会自动填充背景、画边框或阴影、预留圆角安全区。
内容树内部遵守 [PaintBounds 和 ClipMode](DesignWidgetPainter.md#bounded-widget-paint)。允许外扩的子项也不能
画出浮层表面。Overlay 未绘制的区域保留 Owner；Native 的透明目标清空为透明黑。
视觉透明不会扩大输入穿透范围。

需要原有外观时显式调用 `SetStyleName("popover")`。PopoverMenu、Tooltip 和 DropDown
分别选择 `menu`、`tooltip` 和 `drop-down-popup`，继续使用已有装饰几何。
`SetStyleName("")` 移除外壳并重新测量。显示中的样式变化不替换已创建的呈现资源。

[Qt Quick Controls Popup](https://doc.qt.io/qt-6/qml-qtquick-controls-popup.html#popupType-prop)
从 Qt 6.8 提供独立的 popupType 选择。GOUI 同样将呈现选择和外观分开，保留现有
Widget 内容和显式样式，不为浮层增加另一棵背景控件树。

## 职责

| 部分 | 职责 |
| --- | --- |
| PopoverMenu | 菜单模型、行布局、选择、激活、键盘导航、子菜单关系 |
| Popover | Root、锚点、定位、外壳、逻辑焦点、模态、输入通知和生命周期 |
| 私有外壳几何 | 主体、安全内容区、阴影占位和圆角主体命中 |
| 私有呈现实现 | 实际目标、资源所有权、尺寸与位置提交、显示和绘制调度 |
| SharedPopover | 客户端仲裁、最近呈现宿主的缓存、替换及句柄失效 |
| platform | 原生事实、事件及绘制能力，不解释菜单或关闭策略 |

PopoverMenu 选择 `menu` 样式，但不解析外壳半径、边框或透明能力。内容留白和
外壳安全要求通过共同几何 helper 衔接，保持两者取较大值的规则，不重复叠加。
级联菜单通过 Popover 的坐标转换与主体命中结果工作。

## 承载选择

```go
type PopoverPresentation uint8

const (
    PopoverPresentationAuto PopoverPresentation = iota
    PopoverPresentationNative
    PopoverPresentationOverlay
)

type PopoverOptions struct {
    Presentation PopoverPresentation
    Transparent  bool
}
```

`NewPopover(anchor, options)` 复制配置，nil 和零值使用 Auto 和不透明表面；构造不创建
呈现资源。承载没有运行时 setter，非法枚举由 Show 返回错误。

宿主在创建时指定默认偏好：

```go
host, err := app.NewSurface(&gui.SurfaceOptions{
    PopoverPresentation: gui.PopoverPresentationOverlay,
})
window, err := app.NewWindow(&gui.WindowOptions{
    PopoverPresentation: gui.PopoverPresentationNative,
})
```

两种 Options 的零值和 nil 均为 Auto。NewWindow 的 Auto 优先 Native；NewSurface
的 Auto 使用 Overlay，对应当前桌面管理窗口与 Android/iOS 系统宿主的默认体验。
菜单与下拉遵循宿主的呈现选择，不统一改为 Overlay。
默认偏好属于 GUI 创建策略，不作为 platform 的 Popup 能力声明。配置复制后固定，
系统绘制目标重建不改变它；不提供运行时 setter，也不预创建 Popup 探测能力。
NewSurface 的配置在公开领取逻辑宿主时写入，非法配置不消耗领取机会。

- 独立 Popover 的 Auto 使用 owner 的默认偏好；显式 Native/Overlay 覆盖该默认值。
- Native 表达优先原生，不表示强制原生。原生 Popup 或其专用 Painter 创建返回
  ErrUnsupported / ErrUnavailable 时，独立浮层可采用 Overlay。
- Overlay 在 owner 的绘制目标中呈现，不创建原生 Popup 或额外 Painter。
- 普通原生创建错误、布局、定位、安全区查询、Show 和首帧错误仍返回，不触发降级。
  已取消、销毁或迁移的操作不能借降级恢复。Overlay 也失败时保留两次失败原因。
- 嵌套 Auto 沿用父 Popover 的实际承载；显式冲突返回不支持。同一嵌套链不混用承载。
  已显示 Native 父层的子层创建失败时返回错误，不降级到会被父窗口遮挡的 owner
  Overlay，也不迁移已展开的整条链。
- 独立 Native 和 Overlay Popover 可以共存；原生窗口位于 owner 表面之上，不承诺
  跨原生目标按打开顺序交错排序。

实际承载仍在首次 Show 时创建。Hide 后复用现有资源，已降级的资源不在每次 Show
重新探测 Native；释放后重建时重新按偏好选择。跨 Surface 迁移会重建资源，Auto
使用新 owner 的默认值，不额外维护能力缓存或按模式区分共享槽。

UI 提供 WindowView.PopoverPresentation 与 SurfaceView.PopoverPresentation，类型和
常量复用 GUI。相同 ID 的重建必须保持创建配置；修改时在更新内容前返回错误，
使用新的宿主 ID 才采用新配置，不隐式关闭浮层或重建宿主。

SharedPopover 保持 `NewSharedPopover(anchor)`，不增加每个菜单／下拉的承载开关。
位于 Overlay Popover 内的菜单和下拉自然复用 Overlay 路径。普通 Popover 不占用共享槽。

Transparent 独立于承载选择和外观。默认不透明；需要透明表面时显式设置
`PopoverOptions{Transparent: true}`。不透明的原生表面应指定背景样式或由内容完整覆盖。
Native 要求原生 Alpha 能力，Overlay 使用正常 Alpha 合成，不要求 owner 自身透明。
带样式的共享浮层保留 Native 创建阶段的透明／不透明协商，空样式的客户端需要支持透明的承载。

## 定位与避让

Popover 和 SharedPopover 使用相同的定位接口。Placement 指定首选方向，
Offset 表达 Anchor 局部 DIP 偏移，AutoAdjust 独立控制是否允许自动避让。

```go
type PopoverPlacement uint8

const (
    PopoverPlacementManual PopoverPlacement = iota
    PopoverPlacementTop
    PopoverPlacementBottom
    PopoverPlacementLeft
    PopoverPlacementRight
)
```

两个接口均提供以下方法。

```go
Placement() PopoverPlacement
SetPlacement(PopoverPlacement)
Offset() geometry.Point
SetOffset(geometry.Point)
AutoAdjust() bool
SetAutoAdjust(bool)
FollowAnchor() bool
SetFollowAnchor(bool)
```

| Placement | 零偏移时的首选位置 |
| --- | --- |
| Manual（默认） | 以 Anchor 左上角为坐标原点，直接指定主体左上角 |
| Top | Anchor 上方，左边缘对齐 |
| Bottom | Anchor 下方，左边缘对齐 |
| Left | Anchor 左侧，上边缘对齐 |
| Right | Anchor 右侧，上边缘对齐 |

Offset 默认为零，X 向右、Y 向下。翻转只改变首选方向，偏移仍按原坐标轴应用。重新测量、切换方向和
避让均从当前配置重新计算，不把实际位置、原生取整结果或受限尺寸回写为下一次的首选值。
SharedPopover 每次切换客户端时完整应用各项属性，包括默认值。

FollowAnchor 默认开启，与 Modal、AutoAdjust 独立。Native 和 Overlay 都在宿主绘制帧
检查锚点位置，包括滚动只改变内容位置、没有触发宿主布局的帧。仅位置变化时复用已测量的
主体尺寸；约束、倍率或阴影占位改变时重新布局。嵌套弹层的位置包含父弹层在宿主内的位移。

关闭跟随时，弹层保留本次 Show 使用的宿主局部 DIP 锚点原点；显示期间关闭则保留最近一次
定位的原点。尺寸、缩放、偏移、避让和锚点卸载关闭规则仍有效。重新开启跟随时按当前锚点
定位；隐藏后再次 Show 总是读取新原点。PopoverMenu.ShowAt 将右键菜单固定在打开位置。

- AutoAdjust 默认关闭。按指定方向和偏移定位，不查询工作区进行退避，也不主动依据
  SafeArea 缩小内容。Overlay 仍受宿主绘制边界限制，Native 仍受原生表面限制。
- 开启后，Native 使用目标显示器工作区，Overlay 使用 Owner 客户区内的有效安全区域。
  Manual 允许平移和限制尺寸，方向定位还允许翻转。空间不足时优先保留主体内容，
  仅对可裁减的装饰收缩占位。受限内容由控件决定是否滚动。
- Position 和 SetPosition 迁移为 Offset 和 SetOffset。原 PopoverPlacementPoint
  需要保留边缘退避时使用 Manual 并开启 AutoAdjust。原 Bottom 调用方也需显式开启避让。

| 场景 | Placement | AutoAdjust |
| --- | --- | --- |
| 右键菜单 | Manual，偏移为触发点 | 开启 |
| MenuButton、Tooltip、DropDown | Bottom | 开启 |
| 子菜单 | Right 或 Left | 开启 |
| 需精确定位的文本操作工具栏、选择手柄 | Manual，由编辑器计算位置 | 关闭 |

## 几何与布局

所有公共几何都是 DIP。定位以主体为准，不包含阴影。
内部转换到 owner-local，Widget 绘制和 Snapshot 保持各自 Root-local 坐标。

Show 解析当前 owner，按需查询可用区域，测量内容、计算阴影、提交尺寸、完成排列和定位。
Native 的布局尺寸来自 SizeEvent／ClientSize 的实际观察；Overlay 使用 GUI 分配，
不伪造原生 SizeEvent 或独立 backing 的观测。

开启 AutoAdjust 时，Native 使用已有 WorkAreaAt 查询和桌面边缘退避。Overlay 限制在 owner 客户区；
宿主提供 WindowSafeArea 时使用其有效区域。不支持该能力时使用客户区，暂不可用
或没有可用区域时返回错误；不把 SafeArea 解释为 IME 遮挡。

翻转、滑移、受限测量、阴影裁减和主体命中共用同一套算法。Overlay 不继承 anchor
所在 ScrollView 或容器的裁剪。owner 布局、尺寸、缩放及安全区变化后重新定位。
像素对齐仍由 Painter 执行，不将绘制结果反馈到布局或滚动。

Popover 的内容与外壳遵循锚点的关联 Zoom 策略，默认跟随；Native 和 Overlay
使用同一缩放规则。`Zoom.SetScalePopovers(false)` 只排除该 Zoom 对浮层尺寸的
贡献，定位仍按完整几何转换。浮层保持独立 Root，表面 DIP、设备 DPI 和
AfterPaint 坐标不变；内容测量、绘制及输入在 GUI Root 边界统一换算。
详见[关联浮层缩放](DesignTransform.md#62-关联浮层的缩放)。

定位算法与原生查询细节见 [Popup 定位](DesignPopupPlacement.md)。

## 绘制

Native 呈现拥有 Popup、Painter 和可选 Cursor，保持隐藏准备、旧呈现失效和首帧处理。
Cursor 复用 GUI 的悬停／捕获解析，关闭复位，随实际呈现资源释放。
Overlay 逻辑 Root 借用 owner 的目标和 Painter，不能销毁它们。

一个实际目标的一帧按以下顺序完成：

1. owner 和浮层的帧更新、布局；
2. 所有 Root 的 BeforePaint；
3. 一次 Painter.Begin 和目标清空；
4. owner 内容、装饰和 AfterPaint；
5. 按浮层顺序绘制 Overlay Popover，分别隔离坐标、裁剪和 Painter 状态；
6. owner 最终外形处理与一次 Painter.End。

新增失效保留到下一帧。各逻辑 Root 共享实际帧的时间，Overlay 不重复计算原生提交。
Show 成功表示本次呈现已激活、初始布局可用，不承诺合成器已经显示像素。
Overlay Show 请求 owner 帧，不嵌套同步绘制；替换客户端不会把旧图像搬到新几何。
不增加强制离屏缓存或新的图层能力；ClearPath 的现有目标擦除契约不变。

## 输入与焦点

Popover 不抢原生焦点。Modal 控制 owner 输入独占，默认关闭。
使用方通过信号决定何时调用 Hide 或 Destroy。

两个接口提供相同的信号方法：

```go
ConnectOutsidePress(func(events.PointerEvent)) signal.Handle
ConnectOwnerFocus(func(bool)) signal.Handle
ConnectOwnerMove(func()) signal.Handle
ConnectClosed(func()) signal.Handle
```

| 信号 | 语义 |
| --- | --- |
| OutsidePress | 显示期间，Owner 输入路由观察到表面外的 PointerDown。事件位置为 Owner 局部 DIP，涵盖鼠标、触摸和笔。Anchor 不自动豁免。 |
| OwnerFocus | 显示期间，Owner 窗口获得或失去焦点，参数为新的焦点状态。编辑器等 Widget 间的焦点转移不触发此信号。 |
| OwnerMove | 桌面宿主的客户区原点在屏幕上实际移动时，按当前显示实例通知。包括系统拖动和程序定位。 |
| Closed | 一次显示实际结束后通知一次。重复隐藏已隐藏的表面不发出通知。 |

OutsidePress 只覆盖 Owner 能观察的输入，不承诺跨窗口全局监听。已由其他浮动表面
独立处理且未进入该 Owner 路由的按下不重复通知。表面内部的阴影和透明角由内容自行判断。

Windows 非客户区和 macOS 内容视图上方可观察的原生标题栏按下也会通知 OutsidePress。
位置按客户区原点换算，可为负值。系统继续处理原生手势，控件树不接收重复按下。
自绘区域使用已有客户区输入路径。X11 窗口管理器独占标题栏时，应用可能只收到移动通知。

宿主窗口移动与 FollowAnchor 独立。即使固定了锚点原点，仍然可见的 Native 弹层也会按
宿主局部 DIP 重新提交屏幕位置。启用 AutoAdjust 时重新查询工作区，必要时更新布局。
Overlay 随宿主表面移动。OwnerMove 从上层到下层通知，随后按父层到子层更新位置。
回调关闭、销毁、切换共享客户端或重开时，失效的显示实例不再收到原通知。
通用 Popover 默认保持显示。菜单、下拉框和提示在移动时关闭，菜单根负责关闭整个子菜单链。

模态与非模态均可观察外部按下。模态阻断底层交互，即使回调同步关闭表面，该次按下
及其后续序列也不能激活底层控件。非模态允许原交互正常继续，回调改变控件树后须检查
原目标是否仍有效，不能将同一次按下重新投递给新目标。信号没有消费或否决返回值。

外部按下、Owner 失焦和 Escape 均不自动关闭。Escape 走已有键盘事件分发，遵守焦点、
模态范围和已处理状态。非模态表面不因此接管 Owner 的键盘输入。

Owner 销毁、Anchor 脱离有效树、呈现宿主消失或模态范围失效时，框架负责结束失效的
显示并清理资源。回调可能隐藏、销毁、重新显示或替换客户端，后续处理须核对显示实例。
SharedPopover 的输入和焦点通知仅交付对应显示实例，Closed 归属实际结束显示的客户端。

Native 内容由自身表面接收指针事件。Overlay 输入先在真实 Surface 入口确定逻辑 Root，
转换局部坐标后进入原有 EventDispatcher／EventController。不存在语义动作旁路。

- 按下确定接触点所属 Root，后续移动／抬起不因越界迁移。
- PointerFrame 保留原生采样边界；关闭或模态切换取消旧序列，剩余事件不穿透背景。
- modal 外部按下消费事件；modeless 外部按下可继续到原目标，回调改变上下文后停止。
- 键盘由 owner 转发给当前模态目标。非模态菜单由获得焦点的 anchor 明确转发。
- 模态父 Popover 内的 modeless 菜单只能在父层当前按键分发范围内由焦点 anchor 转发；
  直接调用子层公开输入入口不能绕过模态所有权。
- Native 和 Overlay 都只允许当前模态层及其子层接收指针、滚轮和原生手势。
  按下父面板只向当前模态子层发出 OutsidePress，这次按下及后续抬起不会激活父控件。
- owner 焦点事件从上到下依次通知当时可见的浮层。回调中新建或重开的浮层不接收旧事件。
- 嵌套模态子层关闭后恢复最近仍可用的模态父层，不建立独立弹层的全局模态栈。

CommitText 保持向有效逻辑焦点提交确认文本的能力，不表示原生 Popup IME 或移动
软键盘已经接入。Back 是独立输入功能，不属于本次呈现适配。

## 生命周期、复用与原生资源

Hide 结束本次可见身份和输入，保留可复用资源。锚点卸载也结束显示；更换 owner 时
先卸载依赖旧 Painter 的内容，再切换资源。Destroy 永久结束对象。
Surface 对所有已归属 Popover 最终兜底，包括隐藏实例。Overlay 随 owner 隐藏关闭；
临时 drawable 丢失只暂停绘制，恢复时使用当前目标。关闭回调中的重新打开受既有
生命周期与请求代次保护，旧清理不得覆盖新呈现。

实际表面绑定的资源由真实宿主持有。Overlay 借用绘制与原生拖放接入，不因多个
逻辑 Root 重复注册或销毁同一表面的能力。共享槽与客户端隔离详见
[SharedPopover](DesignSharedPopover.md)。

## 语义与 UI

Widget.Root 返回实际 Popover，SharedPopover 不实现 Root。Surface.Popovers 返回
每次可见 occurrence 的借用 PopoverTarget，关闭／重开使旧目标失效。Overlay 内容
不重复加入 owner 的 Widget 快照树，所有边界保持 Root-local DIP。

MenuButton、MenuItem、DropDown、Tooltip 复用既有声明式适配；通用 ui.Popover
仍需真实需求后单独设计。普通 Overlay 的 API 见 [Overlay](DesignOverlay.md)。

## 参考

- [Qt Quick Controls 6.9 Popup type](https://doc.qt.io/qt-6.9/qml-qtquick-controls-popup.html#popup-type)：
  Item 与 Window 可以承载相同内容。GOUI 不引入 Qt 属性系统或场景图。
- [Avalonia 11.3 OverlayPopupHost.CreatePopupHost](https://github.com/AvaloniaUI/Avalonia/blob/11.3.0/src/Avalonia.Controls/Primitives/OverlayPopupHost.cs#L198)：
  在呈现入口集中选择承载；GOUI 的错误和资源契约仍独立定义。
