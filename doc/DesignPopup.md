# GOUI Popup 设计

> 当前定位：原生 Popup/GUI Popover 保留为可超出 owner 客户区的独立表面。
> Menu 与 DropDown 保留原生 Popover；普通 Overlay 容器和 UI 绑定已实现，不是原生 Popup 的隐式降级。
> GUI 层已经有 Popover 与 PopoverMenu；早期代码示意以当前接口为准。
> 当前透明表面见 [DesignTransparency](DesignTransparency.md)，未实现／待评估事项见 [Roadmap](Roadmap.md)。
> 普通文字 Tooltip 已实现，见 [Tooltip](DesignTooltip.md)；复用非模态 Popover，不新增输入穿透接口。
> 相关：`doc/DesignConventions.md`（跨层约定）、`doc/HiDPI.md`（坐标/缩放）、`doc/PlatformDev.md`。

---

## 1. Popup 是什么

统一的**瞬态浮层**：菜单、上下文菜单、下拉 / combobox 列表、tooltip。共性：无边框、依附某个窗口、按锚点定位、置于其它窗口之上、瞬态关闭、有自己的内容(widget 树 → 自己的绘制)。v1 优先**菜单 + 下拉框**，Windows 式**点击菜单**（点开、点项选中），不做 macOS 式拖选。

## 2. 分层职责

- **platform**：提供**能力/事实**——无边框、可**相对 owner 窗口定位定尺**、置顶不进任务栏的原生浮层 + show/hide + 普通输入/paint 事件。**不决定何时关闭、不做指针 grab。**
- **gui**：锚点定位、样式外壳、工作区退避、模态输入与关闭策略；普通 Popover 管理独立原生资源；SharedPopover 协调使用 owner 缓存的普通 Popover，不建应用级 popup-manager。
- **ui**：菜单／DropDown 的薄声明式绑定；通用附着浮层尚未实现。

## 3. 关键决策(已定)

- **依附 owner Window**：`NewPopup(owner, handler)`。goui **没有全局/屏幕坐标概念,只有窗口内坐标**——Popup 的位置是**相对 owner 窗口内容原点**的窗口内逻辑坐标,平台内部用 owner 的屏幕位置换算成原生屏幕坐标摆放。gui 永远只碰窗口内坐标。
- **独立 `Popup` 抽象**(不复用 `Window` 接口)：popup 差异够大(无边框、相对定位、show/hide),单独抽象更清晰。
- **无 grab,gui 驱动关闭**：因为 popup 是独立原生窗口,"哪个窗口收到点击"本身就区分 inside/outside——
  - 点 popup 自身 → popup 窗口收到 → inside。
  - 点我方其它窗口 → 那个窗口收到 → outside → gui 关闭。
  - 点别的应用 / 桌面 → 失焦 `FocusEvent{false}` → gui 关闭。
  - 再加 Esc / 选择 / 程序化。
  平台只送普通事件;**外部点击是否穿透**由 gui 用 `EventController.StopPropagation` 决定。grab（拖选、指针封闭、吞掉 dismiss-click）作为后续增强,v1 不做。

## 4. 平台层抽象

```go
// platform
NewPopup(owner Window, size geometry.Size, handler EventHandler, options PopupOptions) (Popup, error)
NewPainter(surface Surface) (Painter, error) // Surface = Window | Popup

// Surface：绘制目标的公共契约。Window 与 Popup 都内嵌它,故都能建 Painter。
type Surface interface {
    Transparent() bool           // 不可变逐像素 alpha 创建配置
    RequestPaint() error
    NativeHandle() uintptr        // 绑 GPU 上下文(OpenGL / Direct2D)
    Draw(img image.Image) error   // 软件 painter 的上屏兜底路径
}

// 独立抽象;无边框、置顶、依附 owner
type Popup interface {
    Surface                         // NativeHandle + Draw:popup 是绘制目标
    Destroy()
    SetPosition(x, y float32)      // 相对 owner 窗口内容原点(窗口内逻辑坐标)
    SetSize(width, height float32)  // 逻辑尺寸
    ClientSize() (logical, pixels geometry.Size, err error) // 即时原生实际尺寸
    Show() error
    Hide() error                    // 菜单/下拉反复开关,show/hide 复用
    Repaint() error                  // 在合法原生绘制上下文内同步派发一次绘制
    RequestPaint() error
    // 事件经 NewPopup 的 handler：pointer / key / focus / paint / size(同 Window 事件模型)
}
```

`SetPosition` 与 `SetSize` **分开**(存在分开设置的需求)。

**Popup 可建 Painter**:`NewPainter` 形参是 `Surface`(不是 `Window`),`Window` 与 `Popup` 都内嵌 `Surface` 即都能建 painter——三个 painter 后端要的只是 `NativeHandle`(opengl/direct2d 绑上下文)或 `Draw`(software 兜底),两者皆有。**x11 特例**:GL 上下文还需窗口创建时的 `glx.FBConfig`,`opengl` 在 x11 内部用 `NativeFBConfig()` duck-type 拿(硬断言),故 `*x11.Popup` 也转发 `NativeFBConfig()`(与 `*x11.Window` 对齐);该方法是 x11 私有类型,不进跨平台 `Surface`。win32/cocoa 的 FBConfig/PixelFormat 另路获取,无此要求。

## 5. 三后端实现要点

| 后端 | 无边框 + 置顶 | 定位(owner 内 (x,y) → 屏幕) |
|---|---|---|
| **x11** | override-redirect 窗口(绕过 WM,天然置顶 + 不进任务栏) | `TranslateCoordinates(owner→root)` 得 owner 屏幕原点 + (x,y)×scale;`MoveWindow` |
| **win32** | `WS_POPUP` + `WS_EX_TOOLWINDOW｜WS_EX_NOACTIVATE`(无任务栏、不抢激活),owner hwnd | `ClientToScreen(owner)` + (x,y)×scale;`SetWindowPos(NOACTIVATE)` |
| **cocoa** | borderless `NSWindow` + `SetLevel(NSPopUpMenuWindowLevel)` 置顶 | `ContentRectForFrameRect(owner.Frame())` 得内容屏幕矩形;**y 轴翻转**(goui 左上/y下 → macOS 左下/y上);`SetFrameTopLeftPoint` |

- **坐标单位**：x11/win32 的 (x,y) 是逻辑值,乘 scale 得物理像素;**cocoa 的 point 本身即逻辑单位**(retina 缩放由 backing scale 处理),故不乘 scale。
- **HiDPI**：popup 报 `SizeEvent`(逻辑 + 物理),scale 随 owner,painter 走物理分辨率(同 `HiDPI.md`),paint 路径与 Window 一致。
- **复用 Window**：三后端把窗口创建收敛到一个内部构造器 `newNativeWindow(...)`（x11 带 `overrideRedirect` 开关;cocoa 带 `styleMask`/`rect` 参数),`newWindow` 与 `newPopup` 都走它,消除重复样板——`newWindow` 之后补顶层特有设置(x11 `SetWMProtocols` / cocoa collection-behavior),`newPopup` 之后补 popup 特有设置(cocoa `SetLevel` 置顶)。win32 差异小,`CreateWindowEx` 直接内联。
- **Popup 内嵌 `*Window`**：复用其事件路由(进窗口分发表)、`Draw`、`Destroy`、`RequestPaint`,以及 `Hide`(为此把 `Hide()` 补进 `common.Window` 接口,x11=`Unmap` / win32=`SW_HIDE` / cocoa=`OrderOut`,与 `Show` 对称)。**唯独 `Show` 不委托**:popup 要非激活显示(win32 `SW_SHOWNOACTIVATE` / cocoa `OrderFront`),不抢 owner 焦点,而 `Window.Show` 会激活。

## 6. 平台层范围

无边框 + 相对 owner 定位定尺 + 置顶不进任务栏 + 普通事件 + show/hide。**平台层不做输入 grab、不夺焦、不管 dismiss**(见 §7)。不做 拖选 / 多屏精确定位。平台 popup 接口最终定型为 `Surface + Destroy + SetPosition + SetSize + Show + Hide + RequestPaint`。

**验证**（`platform/test`）：`TestPopup`(建 → 定尺定位 → Show → PaintEvent → Draw → Destroy)、`TestPopupPainter`(为 popup 建 painter 跑一帧)。x11 本机跑通;win32/cocoa 交叉编译通过,真机由使用者验证(同 Clipboard 流程)。

---

## 7. 事件模型:owner 转发(无 grab、无焦点)

> 本节是多轮讨论的**最终结论**,回到 §3 的"无 grab"方向。中途试过 grab(x11 `XGrabPointer` 全屏重定向太危险、win32 `SetCapture` 脆、cocoa 无原生 grab)和 `SetFocus`(转移焦点 → owner 标题栏变暗),都被否。

**Popup = 浮动、无边框、无焦点的原生表面**,仅用于**菜单 / 分离工具栏 / tooltip**。能拿焦点、永远压在 owner 前的是 **transient window**(Window 的变体),不是 popup,另设计。

**关键:popup 永不夺焦,owner 始终持焦(所以不变暗)。** 菜单要的键盘和"点外部关闭",靠 **owner 转发**实现:

| 事件 | 谁先收到 | 处理 |
|---|---|---|
| 按键 | owner(持焦) | 转发给活跃模态 popup 的内容树 |
| popup 上的鼠标(move/hover/click) | popup 自己(最上层独立窗口) | popup 用**自己表面的事件**处理(自身坐标),owner 不介入 |
| owner 自身 `PointerDown`(必在 popup 之外) | owner | 直接请求 dismiss(**无坐标换算、不转发鼠标**) |
| owner 失焦 `FocusEvent{false}` | owner | 请求 dismiss(焦点去了别处) |

因为 popup 遮住自己那块,owner 收到的点击**必在 popup 之外**——所以 owner **无需转发鼠标、无需坐标换算**,只在自己的 `PointerDown`/`Esc`/`FocusEvent{false}` 上请求 dismiss;popup 的 hover/点击全由它**自己的表面事件**驱动。(这也是"hover 不响应"那个 bug 的教训:根因是 gui 层重绘走了 `Window()`=nil,而非 popup 没收到事件。)

**平台层为此不加任何东西**:Window 和 Popup 本就各发各自的键/鼠/焦点事件。转发 + dismiss 全是 **gui 策略**(见 §8)。

> **各平台须保证"点击 popup 不夺 owner 焦点"**(否则 owner 收到 `WM_KILLFOCUS`/`FocusOut` → gui 误判失焦 → 误关):
> - **x11**:override-redirect 窗口不被 WM 管理,点击天然不转移输入焦点。✓
> - **win32**:`WS_EX_NOACTIVATE` 只挡"激活/前台",**不挡同线程点击时的 `SetFocus`**;需在 popup 的 windowProc 处理 **`WM_MOUSEACTIVATE` 返回 `MA_NOACTIVATE`**(不激活也不夺焦,点击照常投递)。
> - **cocoa**:popup 不设为 key window 即可(`OrderFront` 而非 `MakeKey`)。

## 8. GUI 层:`gui.Popover`(精简 v1)

平台叫 `Popup`(原生面),gui 叫 **`Popover`**(沿用 GTK 名),区分"原生面 vs 控件层抽象"。

**接口**(用 `core/geometry`):
```go
type PopoverOptions struct { Transparent bool }
func NewPopover(anchor Widget, options *PopoverOptions) Popover
type Popover interface {
    Root // Widget(), RequestPaint(), RequestLayout(), ConnectFrame(); independent host
    StyleName() string; SetStyleName(string)
    Placement() PopoverPlacement; SetPlacement(PopoverPlacement)
    DispatchEvent(events.Event) error
    CommitText(string) error
    Transparent() bool // immutable creation option, independent of owner
    Visible() bool
    SetWidget(Widget)
    Anchor() Widget; SetAnchor(Widget)
    AnchorSize() geometry.Size                               // 锚点显示尺寸，以浮层内容 DIP 表示
    Position() geometry.Point; SetPosition(geometry.Point)   // 相对 anchor 原点
    Modal() bool; SetModal(bool)                             // 是否独占 owner 输入，默认 false
    AutoDismiss() bool; SetAutoDismiss(bool)                 // 标准自动关闭请求，默认 false
    Show() error; Hide(); Destroy()
    ConnectDismissRequest(func()) signal.Handle              // 对齐 ConnectCloseRequest
    ConnectClosed(func()) signal.Handle
}
```

Popover 的内容与外壳遵循锚点的关联 Zoom 策略，默认跟随。
`Zoom.SetScalePopovers(false)` 只排除该 Zoom 对浮层尺寸的贡献，定位仍按完整几何转换。
浮层保持独立 Root，原生表面 DIP、设备 DPI 和 AfterPaint 坐标不变；内容测量约束、
绘制及输入在 GUI Root 边界统一换算，详见[关联浮层缩放](DesignTransform.md#62-关联浮层的缩放)。

- **通用浮动窗口**：`Modal` 决定相对 owner 的输入独占，不阻塞别的窗口；
  `AutoDismiss` 独立决定外部按下、Esc 和 owner 失去激活时是否请求关闭。两者
  默认 false，控件显式配置并处理 DismissRequest，决定 Show／Hide／Destroy。
  非模态菜单可保留 owner 输入；Tooltip 仍使用自己的关闭策略。
- **内容驱动尺寸**：无 `SetSize`，`Show`/`SetWidget` 时
  `Widget.Measure(layout.Loose(available)).Size` 的返回即尺寸。
- **widget 宿主**:`popover` 有自己的 root + `EventDispatcher` + painter,与 `gui.window` 同构。
- **明确区分资源归属**：普通 `NewPopover` 惰性持有独立原生面；菜单、DropDown、
  Tooltip 使用 `NewSharedPopover`，共用 owner 的实际 GUI 宿主，见下节。

- **透明与背景分离**：nil options 默认不透明；透明创建失败不退回不透明。
  `"popover"` 样式控制主体背景，默认白色；透明选项不自动移除背景。
  清空、样式更新与资源重建契约见 [透明绘制 GUI 接入](DesignTransparency.md#gui-接入)。

**事件模型(§7 转发,per-window)—— `ModalTarget` 公开接口**:

window 的模态路由只持有一个抽象目标；通用自动关闭复用已有 Popover 列表，
不识别菜单按钮、分组或其他具体控件：
```go
type ModalTarget interface {
    DispatchEvent(events.Event) error  // 转发的键盘 → 目标内容
    RequestDismiss()                   // 请求关闭
}
// Window 接口新增:
SetModalTarget(ModalTarget)            // 装 / 卸(nil)当前模态目标
```
- **window 路由输入及外部关闭请求**(反正 Esc/外部点击/失焦本来就是 window 收到的):自身输入在有模态目标时——全部键（含 Esc）→`DispatchEvent()`;`PointerDown`→`RequestDismiss()`(owner 只会收到 popup 外的点击);`FocusEvent{false}`→`RequestDismiss()`(且不消费,window 照常处理自身焦点)。
- **popover 实现 `ModalTarget`**(`DispatchEvent`→自己的 dispatcher;`RequestDismiss`→在 AutoDismiss 启用时 emit `dismissRequest`);`Show` 时若 `Modal` 就经 **`anchor.Window().SetModalTarget(p)`**(纯公开 `Window` API)登记,`Hide`/`SetModal(false)`/释放时仅撤销自己仍持有的模态登记。
- **只有 `Modal==true` 的 popover 登记为模态目标**；非模态面不登记，owner
  自身 Motion／焦点照常处理，启用 AutoDismiss 时参与标准关闭请求。
- 同一 owner 仍只有一个 ModalTarget；普通 Popover 保持既有登记规则。
  共享瞬态浮层在 Show 时关闭旧使用者，Tooltip 不能抢占菜单或 DropDown。
- popover 的 hover/点击由**它自己的表面事件**(经它自己的 `EventDispatcher`)驱动,window 只转发键盘 + 触发 dismiss,**不换算坐标**。
- **`EventDispatcher` 独立化**:吃 `EventTarget{Widget();FocusedWidget();SetFocusedWidget()}`,window 和 popover 都实现,一份分发两处用。

[子菜单的按键路由](DesignMenuSubmenu.md#5-按键路由与活动层) 保持根 Popover 为唯一
ModalTarget，子层不重复登记；非模态根沿用 MenuButton 的明确转发。
Esc 先进入活动层的普通控制器，未处理且原显示仍有效时才按 AutoDismiss 默认关闭。
级联的逐层返回归 PopoverMenu，不由通用 Popover 推导菜单层级。

**分层解耦原则(本轮重构确立)**:
- 公开协议按实际替换需求设计；Widget／IMContext 等有明确约束的封印接口不被一概否定。共享 rootBase 是宿主的内部状态 helper，不是另一套公开控件体系。
- 控件只依赖 **`Root`**(`Widget()`/`RequestPaint()`/`RequestLayout()`),绝不碰具体 `*window`/`*popover`;焦点相关经 `EventTarget`。
- **依赖方向**:`Window→Popover` 经 `ModalTarget`(输入,宿主→内容的自然向);`Popover→Window` 经公开 `Window`(`SetModalTarget` 登记 + `PlatformWindow()` 逃生口建面 + Surface 资源登记与最终清理)。普通 Popover 自持原生面并向当前 Surface 登记；SharedPopover 的普通 Popover 缓存由
  最近呈现宿主唯一持有，原生所有者仍是窗口；平台层不识别菜单或 Tooltip。
- `Window` 增逃生口 **`PlatformWindow() platform.Window`**(类比 `NativeHandle`);platform/typography 从全局 `App` 取。
- 宿主的 root 被销毁后经 **`liveRoot`**(查 widget 的 `destroyed` 终态)在 `Widget()`/`paint()` 惰性丢弃——不需要宿主回调接口。

**生命周期(两条,信号桥接)**:
- **句柄**(`Popover` 对象):控件所有,`NewPopover`..`Destroy`(可选);跨 unmount 复用。
- **普通 Popover 原生资源**(`platform.Popup`+painter):**归 Window**,首次 `Show` 建(绑当前 owner)、`Hide` 保留复用、**owner Surface 销毁**/ `Destroy` 时释放；anchor 卸载只 Hide,**永不悬空**(x11 override-redirect 的 X 父是 root,不随 owner 级联销毁,必须显式收)。`Show` 若发现 anchor 换了窗口则释放旧的重建。
- **Widget 不加 Destroy 信号**(谁调用语义模糊);popover 靠 unmount 结束显示，由 Surface 兜底释放原生面,已创建原生资源的实例由 Surface 保留；不再使用时显式 `Destroy`，不能依赖 GC 提前回收原生资源。

Menu／MenuItem 和声明绑定、Point／Bottom 定位及工作区退避已实现。窗口内子菜单已实现，原生 Popover IME 的缺口见 [未来路线](Roadmap.md)；不因此承诺模态栈、自动 Modal 推导、应用级 Popup 池或新位置 getter。

> Window／Popover 已共享内部 rootBase，统一帧、分发、手势和拖放状态，但保留各自原生宿主与模态策略。普通鼠标仍由各自表面处理，不全量转换成 owner 事件。

## 每呈现宿主缓存普通 Popover（2026-11-23）

`NewSharedPopover(anchor)` 返回独立轻量客户端，通过最近 Window／普通 Popover 的共享槽使用缓存普通 Popover 的
Root、布局、输入、焦点、帧及 Popup/Painter。没有另一种共享 Root，普通 `NewPopover` 保持独立资源。Hide 保留至多一份挂载树；
切换内容时才卸载旧树。父宿主隐藏先递归关闭后代并保留缓存；实际销毁递归释放。
同层切换复用，跨层分别持槽；原生所有者解析与共享槽选择分开。它替代旧的 `NewTransientPopover` 物理资源借用方案。

完整 API、所有权、重入与失效、首帧及 GLX 资源目标契约见
[SharedPopover 设计](DesignSharedPopover.md)。平台 Popup 的 ClientSize 查询实际尺寸，
Repaint 同步进入合法原生绘制上下文；后者本身不证明合成器从未观察旧 backing。
实际首帧与各平台验证范围随对应修复记录；待补验收见 [Plan](Plan.md#窗口浮层与绘制)。

## 9. Overlay 与原生 Popover 的当前边界

[Overlay](DesignOverlay.md) 已实现为普通单主内容、多覆盖内容容器，UI 薄适配已完成。
窗口无需知道覆盖层细节；布局、裁剪、穿透和遮罩事件复用现有 Widget 机制。
Menu 与 DropDown 仍使用原生 Popover，不迁移到 Overlay，也不动态切换承载方式。

## 10. UI 接入与未来附着浮层

MenuButton／MenuItem、DropDown、Overlay 和 OnContextMenu 已有声明式入口。
普通文字 Tooltip 见 [DesignTooltip](DesignTooltip.md)。通用 Popover 附着声明仍待设计，见
[未来路线](Roadmap.md#future-ui-popover)；旧 UpdateOverlays、OverlaySpec.Key、
旧 AttachPopover 配方不作为待添加 API；SetTooltip 以 Tooltip 专题的文字契约为准。

## 11. 语义与宿主枚举

普通 Popover 是独立 Root；SharedPopover 内容挂在 Surface 缓存的普通 Popover Root，均不伪装成 anchor
的子控件。Surface.Popovers 返回绑定当次显示的 PopoverTarget，关闭/重开使旧目标失效；
dev 为这些目标及 Widget 分配 ref；Snapshot.Attributes 支持具名值扩展，
不靠为每种浮层修改 gui.Info。输入仍走 DispatchEvent／CommitText，没有动作旁路。
详见 [自动化](DesignDevAutomation.md) 与 [Widget Snapshot](DesignWidgetSnapshot.md)。

## 12. 已实现：透明表面上的圆角外壳

Popup 可显式请求透明 surface。GUI 先清空为透明，再绘制样式圆角背景、边框与阴影，
角区保持 alpha；不需要 platform 提供菜单半径。无透明能力时 PopoverMenu 按明确策略降级。

目标是让 Popup 的**原生可见区域**形成真实圆角，而不只是让内容 Widget 使用
`FillRoundRect`。

### 12.1 分层原则

- platform 负责透明呈现与合成器事实；指定输入区域已放弃，不恢复视觉 Shape 草案。
- gui 根据 Popover/Menu 样式决定圆角半径，调用通用 Painter 绘制；
  `ui` 只声明样式或内容，不接触原生窗口能力。
- 圆角不能改变既有的 owner、无焦点、事件分发、Show/Hide 和生命周期语义。
- 平台不支持完整透明合成时必须采用明确 fallback，不能静默留下未定义边角。

### 12.2 平台验证点

- Windows：比较透明合成与 window region 方案，验证 Direct2D 表面、DPI 和点击区域。
- macOS：验证 borderless NSWindow 的透明背景、content view/OpenGL surface 和圆角裁剪。
- Linux/X11：验证 ARGB visual/compositor 与 Shape region 的可用性，并覆盖无 compositor/llvmpipe 场景。

三平台共享逻辑半径与 HiDPI 语义，具体呈现机制见 [透明绘制](DesignTransparency.md)。
透明像素不会自动令鼠标穿透；本契约不保证原生输入区域跟随每个 alpha 像素。
Popup resize／重复显示／阴影占位／清空及降级验证见 [菜单外观](DesignPopoverMenuAppearance.md)。


## 非模态关闭请求与显式键盘转发（2026-10-26）

本轮扩展将输入独占和标准关闭请求分别配置。AutoDismiss 默认 false；菜单
呈现器与 DropDown 显式启用，Tooltip 保留关闭策略，Modal 不隐式更改该值。
启用时，外部按下、Esc、owner 失去激活发出已有 DismissRequest；控制器决定
Hide／Destroy，Closed 仍只报告实际关闭。锚点及其后代视为内部区域，避免
锚点按下关闭后在抬起时重开。Modal 面内透明边角也按同一属性请求关闭。

窗口复用已显示的 Popover 列表，仅处理本次输入开始前存在的非模态自动关闭
面。非模态外部按下在关闭后继续到原命中目标；回调销毁窗口、替换根／命中
目标或显示其他面时停止该次输入，不将事件重新投递到新界面。Esc 先交给
最上层可自动关闭面的内容，未处理才请求默认关闭；窗口失焦通知已有面。模态目标优先于底层非模态面。
事件始终经 Window.DispatchEvent 或 Popover.DispatchEvent 的正常分发路径，
没有 MenuButton 专用 Window 分支、跨表面的鼠标事件重放或新浮窗管理器。

可见的非模态 Popover 接受显式 DispatchEvent(KeyEvent)，由拥有键盘输入的
控件选择转发；其他模态目标拥有输入、owner 失效或面隐藏时拒绝。Modal=true
继续由窗口转发全部键，Esc 由目标的 AutoDismiss／内容控制器解释。此改动
不新增非模态编辑器的原生 IME，CommitText 仍遵守既有模态归属契约。

MenuButton 使用非模态菜单，自己保有逻辑焦点、转发菜单导航键；右键菜单和
DropDown 保留模态呈现。MenuButtonGroup 的联动建立在普通 Motion／Key 控制器
之上，见 [分组设计](DesignMenuButtonGroup.md)。所有者、资源释放、DIP 及
原生无激活表面的契约保持原有边界；旧面只撤销它仍持有的模态目标。

参考：2026-10-26 核对 GTK 4.24.1
[Popover.autohide](https://docs.gtk.org/gtk4/property.Popover.autohide.html)
的外部关闭及焦点语义；Flutter
[RawMenuAnchor.consumeOutsideTaps](https://api.flutter.dev/flutter/widgets/RawMenuAnchor/consumeOutsideTaps.html)
区分外部关闭与点击消费。采用按场景显式配置与继续原事件，不照搬 GTK 的
focus grab 或 Flutter 的 Overlay／手势对象体系。跨平台运行结果另记 Plan。

非模态 Bottom 定位若能在锚点上方或下方完整放置，则不分配靠近锚点一侧的
阴影留白，主体仍贴住锚点边缘，其他方向阴影保留。透明像素同样属于原生
输入面，不能让这块留白挡住按钮；上下方向在一次测量中确定，原生尺寸取整
复用该决定。Point、模态面及必须跨越锚点的超高内容沿用既有退避规则。

SetAnchor 先更新锚点并结束旧显示，下次 Show 决定资源归属；同 Surface 复用，跨 Surface
释放重建。普通与缓存 Popover 共用隐藏几何准备和首帧流程。锚点卸载保留有效资源，
Surface 记录隐藏实例并最终清理，详见 [两个概念的设计](DesignSharedPopover.md)。


## 宿主指针事实与弹层协作（2026-11-23）

普通 Popover 可私下观察其原生所有者新发生的 Move／Enter，坐标仍为所有者局部 DIP。
窗口只转交事实，不识别 Menu 或推导级联关系；菜单据此清除链外移动后的活动项和悬停任务，
保留展开路径，等待明确关闭操作（2026-11-24 调整）。
原有窗口输入继续正常分发。静止重复坐标不触发该观察；隐藏、被替换的客户端不再接收。
观察回调若销毁宿主、替换根／模态目标或显示新弹层，则停止旧输入上下文的后续处理。
该入口不改变捕获优先、原生所有权、公开接口或普通弹窗的定位方式。
