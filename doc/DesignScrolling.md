# 滚动输入、位置精度与运动行为

状态（2026-12-03）：A 输入事实、B 小数位置、C 步进平滑呈现与 D 直接触摸惯性已实现。
物理连续设备的验收缺口见 [滚动设备](#滚动设备待验收)，历史逻辑与窗口验证随对应 PR 记录。

关联：[滚动条与外部控制](DesignScrollBars.md)、[触摸输入](DesignTouchInput.md)、
[帧调度](DesignAnimation.md)、[绘制与单位](DesignWidgetPainter.md)。

## 1. 已确认的职责划分

| 方向 | 回答的问题 | 所属层 |
| --- | --- | --- |
| 输入适配 | 收到了什么增量，单位是什么，系统提供了哪些阶段和来源事实？ | platform；gui 解释为内容滚动 |
| 位置精度 | 如何累计、钳制、布局、命中和反馈小数滚动位置？ | gui；绘制后端处理最终像素覆盖 |
| 平滑呈现 | 如何在时间上呈现从当前位置到目标位置的变化？ | gui，复用现有帧调度 |
| 惯性行为 | 用户结束操作后是否继续减速运动，速度与距离由谁计算？ | 系统原生事实或 gui 策略 |

四者分别设计与验收，不用一个笼统的“平滑滚动”开关承载全部含义。
单位、连续性、输入设备和惯性阶段是不同事实，不能从 Line／Pixel 或增量大小
推断另一个维度；高分辨率鼠标也可能提供小数步长。

普通滚轮可以每格对应固定距离，并平滑到达该距离，而不产生惯性。
连续精确输入也可以进行必要的帧同步或重采样，但不强制为每次更新附加固定
时长缓动，避免累积跟手延迟。系统已经交付的惯性增量不能再叠加一份 GUI 惯性。

逻辑滚动状态保留小数，不以整数 DIP 量化代替像素对齐。绘制后端的设备像素
对齐不能反写逻辑位置，绘制、命中、语义快照与外部滚动控制须使用一致的几何。

用户反馈 Android 15 真机的 GUI touch 用例切换 OpenGL 后拖动明显改善；本阶段
不优化 Software 性能，也不把这一体验对照视为定量性能基准。缓慢拖动的量化
跳动与缺少惯性分别按以下阶段推进。

## 2. 阶段与边界

1. **A：输入适配。** 核对桌面原生滚动单位、连续增量与可用阶段，补齐必要的
   平台事实和 GUI 透传；不在平台层插值、计算惯性或依据设备名称猜测能力。
2. **B：位置精度。** 统一小数位置、最大范围、Reveal、滚动条、外部绑定、
   虚拟化、文本锚点、表头与内容同步；不改变输入对应的总距离。
3. **C：平滑呈现。** A／B 稳定后，独立设计离散目标过渡与连续输入的帧同步。
   程序 SetScrollX/Y 保持立即生效；动画 API、默认策略和配置届时再确认。
4. **D：惯性。** 区分系统惯性与 GUI 计算，明确采样时间、释放速度、取消、
   边界及再次按下时的接管。触摸 Up 仍正常结束原手势，不伪造后续 Move。

C／D 复用 Root 的按需帧机会和真实时间，不增加固定 60 FPS 定时器；平台不为
统一形式伪造滚动会话或惯性。公开开关、运动算法、弹性越界、软件绘制性能优化
均不混入 A／B。A／B先独立落地，C／D的最终契约见第11、12节。

## 3. 实施前基线与差距

以下描述 A／B 实施前的基线；最终契约见第 4、5 节。

- WheelEvent 已有 WheelDeltaLine／WheelDeltaPixel，DeltaX/Y 为 float32。
- Windows 把 WM_MOUSEWHEEL／WM_MOUSEHWHEEL 的 delta 除以 120 后按 Line
  上报；保留小数步长，但步长、系统行数和精确距离的语义仍需区分。
- X11 普通滚动仍来自核心 Button 4～7；XI2 已接入直接触摸和 Pinch，但尚未
  接入普通连续滚动 valuator。连续 valuator 不保证是可靠的屏幕像素距离。
- AppKit 已区分非精确和精确增量；WheelEvent 尚未保留 phase／momentumPhase。
- ScrollView.SetScrollX/Y 对位置取整；scrollExtent 与 Reveal 也使用整 DIP
  边界，文本布局校正及 ListView 可见性仍有依赖这一约定的路径。
- 本文后续详细方案以保持现有事件分发、对象归属、信号连接和语义模型为前提，
  不新增滚动框架或第二份声明式滚动状态。

## 4. A：输入适配

### 4.1 继续使用 WheelEvent

不另建 ScrollEvent，不把触摸屏的 PointerEvent 改装成 WheelEvent，也不改变
Window.DispatchEvent → EventDispatcher → WheelEventController 的同步交付路径。
既有 ConnectScroll(EventContext, WheelInfo) 透传新增事实，不为同一输入并列添加
一套 Begin／End 信号。ui 不直接导入 platform，不增加 Root／BuildContext 特例。
带字段名的事件构造和既有回调签名保留；公开结构新增字段仍可能影响无字段名
的完整字面量，不能宣称无条件源码兼容。构建与迁移检查须覆盖实际消费代码。

单位名称澄清为 Step，保持常量数值和旧名称别名：

```go
type WheelDeltaMode uint8

const (
    WheelDeltaPixel WheelDeltaMode = iota
    WheelDeltaStep
)

// Deprecated: Use WheelDeltaStep instead.
const WheelDeltaLine = WheelDeltaStep
```

- Pixel 保留既有零值，表示宿主逻辑像素，即 DIP 距离，允许小数；不是物理像素。
- Step 是原生相对步进量，允许小数，不表示已测量的文字行高。Windows 的
  WHEEL_DELTA、XInput 的 increment 和 AppKit 的非精确增量各有原生基准；
  不承诺所有设备一次物理操作都恰好产生 1 Step。
- 旧 Line 常量比较与 Mode 数值继续兼容；此别名澄清当前模型的实际含义，
  不新增第三种单位，也不把旧应用的行高乘数移进平台。结构体新增字段的
  无字段名字面量例外见上，不因保留常量别名而宣称全部构造都无需迁移。
- 本阶段保留 SetLineHeight 对步进距离的既有效果，Pixel 不乘行高。系统每格
  行数／字符数、按页偏好与应用步长之间的策略单独记录，不在本轮静默改变
  默认每格距离，或为取这个值临时扩充 Settings 接口。

gui/dev 继续接受已有 mode="line"，可增加同义的 "step" 输入；不借改名新增绕过
事件分发的滚动动作，也不使用 DevServer 代替原生验收。

正 DeltaX／DeltaY 表示请求增加对应滚动偏移；原生自然滚动方向只换算一次。
Position 始终为宿主 DIP；HiDPI 只作用于原生距离／位置换算，不缩放 Step。

### 4.2 连续性与阶段独立表达

WheelEvent 及 GUI 的 WheelInfo 包含以下可选事实，原字段保持：

```go
type WheelContinuity uint8

const (
    WheelContinuityUnknown WheelContinuity = iota
    WheelContinuityDiscrete
    WheelContinuityContinuous
)

type ScrollPhase uint8

const (
    ScrollBegin ScrollPhase = 1 << iota
    ScrollUpdate
    ScrollEnd
    ScrollCancel
    ScrollMayBegin
    ScrollStationary
)

const ScrollNone ScrollPhase = 0

// Additional fields in WheelEvent and WheelInfo:
// Continuity   WheelContinuity
// Phase        ScrollPhase
// MomentumPhase ScrollPhase
```

- Continuity 描述原生交付方式，不表示设备类型或是否应该使用动画。连续的
  Step 合法，Pixel 也不自动证明正在进行连续接触。不能根据小数、频率或名称猜测。
- Phase 和 MomentumPhase 分别保留普通滚动及系统惯性阶段，使用位集合以免
  丢失原生组合标记；可以同时报告普通 End 与惯性 Begin，不压成一个互斥状态。
  各平台按标记含义显式映射，不能将 AppKit 的原生位值直接强转为新枚举。
- None 表示此事件没有报告相应阶段；不表示系统承诺“没有惯性”，也不能据此
  在普通 End 后自动启动 GUI 惯性。MayBegin／Stationary 保留为事实，不冒充位移。
- 阶段事件允许两个 delta 都为零，仍须交付；一次输入的 delta 只能累计一次，
  不因有两种阶段就交付两次。取消不能被解释为正常释放或惯性起点。
  WheelEventController 透传事实；ScrollView 不应用取消样本的位移。开始／结束
  样本如带有效位移仍按单位消费一次，阶段标志本身不额外制造位移。
- 来源或阶段不可得时保持 Unknown／None，不用超时、预测下一事件或读取设备
  名称伪造它们。A 不建立 GUI 滚动会话路由；C／D 再明确阶段对应的活动归属。
- 本阶段不新增公开设备枚举、全局设备注册表或统一采样时钟。时间字段、原生
  历史采样与速度计算在 C／D 有具体消费需求时设计；不以处理时刻冒充采样时间。

ScrollPhase 是可选原生滚动事实，与现有直接触摸手势认领、NativeGestureEvent
的缩放／旋转会话分开。平台不能为弥补帧率或驱动能力而制造这些阶段。

### 4.3 三平台映射

| 原生路径 | 单位与精度 | 连续性与阶段 |
| --- | --- | --- |
| Windows WM_MOUSEWHEEL／WM_MOUSEHWHEEL | delta / 120，Step，保留小数；沿用现有方向约定 | 消息本身不保证设备类型、滚动会话或惯性，保持 Unknown／None |
| X11 核心 Button 4～7 回退 | ±1 Step | 离散交付；不制造阶段 |
| X11 XI 2.1+ ScrollClass + Motion valuator | 按对应轴 increment 归一化为小数 Step，不能标成 Pixel | 原生连续 valuator 路径；没有阶段则保持 None |
| AppKit 非精确 scrollingDelta | 保留原生相对量为 Step，GUI 再乘步长 | 不从单位推断连续性；原生提供阶段时据事实填充 |
| AppKit 精确 scrollingDelta | 原生 points 换算宿主 DIP，一次换算，保留小数 | 保留 phase／momentumPhase；没有阶段时不猜设备或会话 |

Windows 的稳定滚轮消息可以表达小数步长，但不因此变成精确 DIP 距离。
独立的精确触控板／Direct Manipulation 路径必须先核实可用契约、资源和真实
设备行为，再另行接入；不为统一表格引入预览 API 或伪造距离。若 WM_GESTURE
等另外交付原生 Pan，也不能与兼容 Wheel 流重复消费；本轮不扩大其已有契约。

Android／iOS 本阶段继续直接 Touch → GUI 滚动，B 同样适用。现有直接触摸接入
不代表外接鼠标／触控板滚动已经支持；Android ACTION_SCROLL 与 UIKit 间接滚动
需要各自原生入口的独立核对，不用桌面 Wheel 表格代替移动端能力声明。

AppKit 保留已有 HasPreciseScrollingDeltas 判断及 pointsPerLogicalUnit 换算。
不同时交付一份距离和一份估算步长，不套用其他框架对像素／角度的经验比例。
普通结束和惯性开始之间可能存在事件间隔；不窥探后续事件队列来合并或吞掉
当前 End，交给后续 GUI 运动设计解释。阶段投影保留原生已有的组合位。

### 4.4 X11 连续滚动的接入重点

1. XI 2.1 连续滚动、2.2 触摸、2.4 Pinch 分别判断能力；不能继续用“至少 2.2”
   作为整个 XInput 接入的共同开关。扩展既有 libs/xi 绑定，不另建动态库入口。
2. 读取 ScrollClass／ValuatorClass 的轴号、increment、首值与有效性；优先级
   遵循原生 Preferred 事实，不根据轴标签字符串估算像素比例。按 source device
   和轴保留基准，不把一次 XI_Motion 当成所有轴都有更新。
3. QueryDevice、GenericEvent Cookie 的指针值先复制再释放，再进入应用回调。
   首值不可用时首个样本只建立基准；换源、class 更新、热插拔、禁用、attachment
   改变及重新启用时清理旧基准，避免重接后产生大幅跳动。
4. 每个窗口合并既有 XI 事件掩码，由同一接入所有者提交，不能让滚动订阅覆盖
   Touch／Pinch 订阅。Master 的 XI Motion／Button 被交付后，对应核心事件不会再
   交付，必须完整解释所选事件中的普通鼠标分量，不能只提取滚轮后丢弃其余内容。
   核心 Enter／Leave 与 XI crossing 可以独立交付，保留已有核心 crossing 路径，
   不额外订阅 XI Enter／Leave；在真实进入时更新滚动轴基准，避免重复 Hover。
5. 启用 XI 滚动的窗口使用 XI_Motion 与 XI_Button 的完整滚动选择：有滚动
   valuator 的源轴使用 valuator；其他源轴用 XI 的旧式轮按钮。对应核心轮按钮
   在这条路径中不再消费。只有窗口未成功启用该路径时才整体回退核心按钮。
   不能全局关闭旧式轮按钮，或用短时间／坐标相同的启发式过滤重复事件。
6. 重复过滤按 source device 和轴能力工作：一个源只有纵向 valuator 时，其
   横向旧式轮按钮仍可用。PointerEmulated 等标志只按 XI 原生契约解释，不把
   所有模拟按钮一概丢弃；单个普通滚轮操作最终只能产生一份 GUI 滚动增量。
7. 预期的设备撤销竞争沿用既有 X error 捕获范围；不新增每事件 XSync。
   选择失败不能留下同类事件“一半 XI、一半核心”的重复或丢失路径，须回滚并明确回退。
8. 普通鼠标、标题栏移动、原生拖放共享鼠标状态及按压上下文；小数位置直接
   转成宿主 DIP，原生上下文仅保存协议操作需要的时间、坐标与修饰状态，不把
   XI 输入伪造成核心 XEvent 再送入 XIM。嵌套分发立即使外层原生操作授权失效。
9. XI2 隐式抓取与核心显式抓取属于不同协议类别，XGrabPointer 不能直接替换。
   沿用现有核心 XDND 路径时，先释放本客户端的 XI2 隐式抓取，再申请核心抓取；
   使用原生样本时间并正常处理申请失败，不通过重试或延时掩盖协议不匹配。

连续 Step 先解决采样细分丢失。XInput 不能提供可靠像素距离时，就不承诺触控板
手指移动与 DIP 距离的一比一映射。Wayland 和设备专属属性映射不属于本阶段。

## 5. B：小数滚动位置

### 5.1 一个位置模型

ScrollView 继续拥有 float32 的 scrollX／scrollY，不新增第二份显示偏移或整数
偏移。SetScrollX/Y 去掉整数 DIP Round，保留有限值检查、取消旧 Reveal、钳制、
内容更新、滚动条同步和 RequestPaint；仍同步生效，不隐式启动动画。

- 整数请求保持原结果，小数请求在范围内按 float32 可表达精度保留。
- 滚轮的 Step → DIP、Pixel、直接 Touch、滚动条、外部 ScrollClient、程序
  设置和自动滚动共享同一实际位置，不能为不同来源维护不同取整规则。
- 计算中可用 float64 避免中间消减与溢出，最后在既有 float32 边界写回。
  不借此把全仓布局、几何和公共滚动 API 改为 float64。
- Snapshot、LayoutVisible、表头／内容、内外滚动条和 hit-test 使用同一值。
  本阶段不增加“目标位置”属性；C 引入过渡时再明确其与当前位置的关系。

### 5.2 最大范围与端点可达

不能只移除 setter 的 Round 而保留 scrollExtent 的整 DIP Ceil。统一计算：

```text
exact = max(0, float64(content) - float64(viewport))
maxOffset = the smallest float32 value that is >= exact
```

复用现有 ceilScrollCoordinate 的定向窄化，移除 math.Ceil(exact)。它只补偿
float32 转换误差，不制造完整 1 DIP 的滚动格点。普通范围使用真实小数差，
大坐标下最多向外到下一个可表达 float32，误差界按该处 ULP 说明。

例如内容 100.25、视口 100，最大偏移为 0.25，不能为 0 或 1。最后一行／列
须完整可见；不能通过放宽“可见”断言掩盖裁切，也不能保留固定不足 1 DIP 的
额外空白。滚动条 Max、Snapshot.MaxScroll 与实际钳制使用相同函数。

### 5.3 Reveal 与文本锚点

- Reveal 保持最小必要位移，分别对目标起点和“目标末端减视口”做必要的定向
  float32 转换，不再对逻辑坐标做整 DIP Floor／Ceil。
- 文本 LayoutVisible 校正、宽度重排、异步段落测量和 saveViewportAnchor
  不得重新 Round。锚点使用原有字符及行内位置，不能在每轮校正后用已量化的
  视口重新选择另一个锚点。只有模型、宽度或测量事实变化才请求新的校正。
- 宿主与内容必须按同一转换与钳制约定往返；相同测量结果重复布局应达到固定
  位置，不产生 offset → Reveal → layout 的无限反馈。
- 普通浏览保留当前位置；已有“位于旧末端时随估计范围增长保持末端”的规则
  保留，但比较与新位置采用真实范围，而不是旧的整数范围。
- TextInput 的文本／光标局部绘制策略与单行内部居中不机械改动，只修改依赖
  ScrollView 位置契约的路径。绘制用像素对齐不能覆盖保存的字符锚点。

### 5.4 虚拟化、表格与自动滚动

- ListView／TreeView 按真实 offset 寻找可见行并安排几何，行回收仍保留已获胜
  的祖先滚动手势。移除专门容忍“最后不足 1 DIP 裁切”的旧补偿，改为核对真实
  末端与可表达误差；超高行的起点 Reveal 不再取整。
- 按需加载、估计行高、滚动范围动态更新继续使用原模型和通知，不把这次修复
  扩大为预估总量 API 或新的虚拟化模型。
- TableView 的表头、单元格、网格与紧包围轮廓取同一水平／垂直实际偏移；不
  独立取整表头或最后一行。列宽分配中的防溢出舍入并非滚动状态，不机械删除。
- 内置和外部 ScrollBar 保留小数 Value／Max，不回写取整值；GUI 同步仍遵守
  代次、阻塞、反馈抑制和外部回调可销毁对象的契约。
- 拖放边缘自动滚动的轴可用性不能再用 Floor(maxOffset)，否则不足 1 DIP 的
  末段会被跳过。原有按真实帧间隔推进及余量机制逐项审视，不顺带重写。

### 5.5 绘制与命中

普通内容仍在 -offset 处布局，Scrollable 内容仍接收 LayoutVisible 的小数偏移，
命中与语义边界沿现有坐标链换算。Widget 不新增 SnapRect 调用或 Android 偏移
补丁；各后端继续遵守既有 Transform、Clip 和设备像素契约。

有限物理像素下，相邻采样可以得到相同光栅结果，这不等于事件丢失。验收要求
消除的是整数 DIP 在高倍率下跳过多个物理像素的量化；不承诺每个任意小数输入
都必须改变屏幕像素。若发现后端违反现有小数坐标契约，另立后端修复与回归。

不增加保留旧整数格点的兼容开关。公共参数／返回类型不变，整数调用不受影响；
依赖旧 Round 行为的应用如确需整步，应显式传入整数。新行为作为精度修正说明，
不能把改变 float32 表达精度上限或全部绘制抗锯齿作为本阶段承诺。

## 6. 实现位置与验证设计

| 范围 | 主要文件／已有主题 | 修改与验证重点 |
| --- | --- | --- |
| 共享输入事实 | platform/events/input_event.go、gui/input_info.go、gui/input_controller.go | 常量兼容、字段透传、零位移阶段、同步借用、回调重入 |
| Windows | platform/windows/win32/input_windows.go、既有 WinAPI 输入绑定 | ±120、±15 等小数步长、横纵方向、DPI 不改变 Step、不虚构阶段 |
| X11 | platform/linux/libs/xi、x11/input_linux.go、xinput_linux.go、既有平台初始化 | XI 2.1 能力、轴／基准、掩码共存、逐源逐轴去重和回退、热插拔 |
| AppKit | platform/darwin/frameworks/appkit/appkit_darwin.go、cocoa/input_darwin.go | points／DIP、小数精度、普通／惯性阶段组合与零位移事件，不重复增量 |
| ScrollView／条 | gui/scroll_view.go、scroll_bar.go、既有 scroll_view_test.go | 小数 setter、Step／Pixel 累计、边界、外部绑定、重复同步和销毁重入 |
| 文本／虚拟化 | text_editor.go、list_view.go 与已有文本／列表测试 | 锚点稳定、Reveal 收敛、可见性、回收中触摸、增量模型及末端 |
| 表格与自动滚动 | widgets/table_view.go、gui/drag_motion.go 与已有主题 | 头体网格同步、紧包围与滚动条、完整末段、同帧位移一致 |
| UI／窗口用例 | 既有 ui／widgets-ui 主题及 tests/window 的输入／滚动／touch 入口 | 薄透传和源码兼容；可见位置／增量／阶段反馈、真实事件路径 |

逻辑验证至少包括：

1. 旧 WheelDeltaLine 与新 Step 的常量数值、零值 Pixel、旧构造与回调签名兼容；
   连续 Step 不被当成 Pixel，未知连续性不被猜成离散。源字段和额外包装不混入。
2. 0.125／0.25／0.5 等位移逐次累计、正反向、双轴、Shift 转向；NaN／Inf
   不进入布局，巨大有限输入的计算避免中间溢出后反而失去滚动。
3. `content=100.25, viewport=100` 的 max／offset 为 0.25；整数范围、无范围、
   大坐标和 float32 边界有独立预期。原先“端点必须是整数”的断言改为真实
   包含关系与 ULP 界，保留末行完整、范围一致、无过量空白的有效覆盖。
4. 不同可见状态和尺寸下的 Reveal；文本多次宽度往返、行高修正、延迟布局、
   caret／选区／滚动锚点；同一测量重复布局无反馈振荡。
5. 外部 ScrollClient 小数请求及回传、解绑／Block／重入销毁；表格表头与行的
   offset 相同，虚拟行回收不取消滚动，自动滚动到达不足 1 DIP 的末段。

窗口验收覆盖 Android／iOS 的原生直接触摸、macOS 精确与普通滚动及系统惯性
阶段、Windows 普通及高分辨率滚轮、X11 XI2 连续与核心回退路径。各平台缺少的
硬件或协议能力单独记录；鼠标模拟不代替触控板或多点设备验收。

位置／绘制验证选 1×、分数倍率和 2×／3×，比较整数与小数位置的边框、文字、
裁剪、滚动末端、命中及相邻内容。共享契约同时审视 Software、OpenGL／GLES、
Direct2D；不因 Software 较慢而跳过它的正确性，也不在本阶段开展性能优化。

以上列出验收要求，不表示每个平台、设备和场景均已通过。已执行的全仓测试、
平台包测试、交叉编译与原生窗口结果随任务 PR 记录，待处理缺口见 [滚动设备](#滚动设备待验收)。

## 7. 实施划分与后续入口

1. 共享事实与 GUI 透传：保留旧常量兼容，不先加入动画和设备判定策略。
2. X11 与 AppKit 分平台接入及原生回归；Windows 核对并保留其真实步进契约。
   不把没有精确距离输入的后端伪装为已提供 Pixel。
3. 小数位置核心与 ScrollClient；关联的端点、Reveal、文本锚点和虚拟化修正
   保持可收敛，避免仅交付 setter 移除 Round 而留下内部相互取整。
4. 表格、自动滚动及已有窗口入口的回归；UI 仅在公开事实需要时补薄适配。

每批按可独立审查的功能／层次提交，相关单元回归随实现。A／B 必须有完整
正确性验收后再宣称后续“平滑”或“惯性”已解决。C 的插值算法、默认开关、
连续输入重采样及 D 的采样时间、速度／减速、系统惯性识别与接管另行设计。

## 8. 参考依据

- GTK **4.24.1** [GdkScrollUnit](https://docs.gtk.org/gdk4/enum.ScrollUnit.html)
  分开 wheel click 与 surface logical pixel；
  [EventControllerScroll](https://docs.gtk.org/gtk4/class.EventControllerScroll.html)
  分开离散／连续输入、开始／结束及 decelerate。
- Qt **6.8** [QWheelEvent](https://doc.qt.io/qt-6.8/qwheelevent.html)
  分开 angleDelta、pixelDelta 与 phase，明确 X11 的 pixelDelta 具有驱动差异。
- Flutter **3.29.0** [ScrollPosition](https://github.com/flutter/flutter/blob/3.29.0/packages/flutter/lib/src/widgets/scroll_position.dart)
  使用浮点逻辑位置；
  [ScrollPositionWithSingleContext](https://github.com/flutter/flutter/blob/3.29.0/packages/flutter/lib/src/widgets/scroll_position_with_single_context.dart)
  分开直接拖动与 ballistic 活动。

以上用于比较契约，不表示 GOUI 已实现相应能力。平台 API、源码依据与实际
验收结果须分别记录；编译、鼠标模拟或系统设置查询不代替原生连续滚动验收。

原生契约与实现证据：

- Windows [WM_MOUSEWHEEL](https://learn.microsoft.com/en-us/windows/win32/inputdev/wm-mousewheel)
  与 WM_MOUSEHWHEEL 的 WHEEL_DELTA／小数增量契约。步长不是屏幕像素。
- [XI 2.x 协议](https://www.x.org/releases/current/doc/inputproto/XI2proto.txt)
  的 2.1 ScrollClass、increment、valuator 与轮按钮兼容语义；2.2／2.4 能力独立。
- Qt **6.8.3** [XCB 接入源码](https://github.com/qt/qtbase/blob/v6.8.3/src/plugins/platforms/xcb/qxcbconnection_xi2.cpp)
  的 xi2SetupDevice／xi2HandleScrollEvent：按轴保存 increment 和基准，区分
  valuator 与旧式按钮。GOUI 采用这一职责划分，不照搬驱动相关像素估计。
- Xorg 源码快照 **fc625fe1** 的
  [事件交付与 GrabDevice](https://github.com/mirror/xserver/blob/fc625fe172d9f6a149a594b5214364bedf680239/dix/events.c)：
  core／XI crossing 分别交付；GrabDevice 在现有抓取的协议类别不同时返回
  AlreadyGrabbed，即使抓取者为同一客户端。Linux X11 原生窗口回归另行验证此交接。
- AppKit [scrollingDeltaY](https://developer.apple.com/documentation/appkit/nsevent/scrollingdeltay)、
  [hasPreciseScrollingDeltas](https://developer.apple.com/documentation/appkit/nsevent/hasprecisescrollingdeltas)、
  [phase](https://developer.apple.com/documentation/appkit/nsevent/phase) 与
  [momentumPhase](https://developer.apple.com/documentation/appkit/nsevent/momentumphase)
  的单位和阶段事实。精确单位不等于设备类型。
- Qt **6.8.3** [Cocoa 接入源码](https://github.com/qt/qtbase/blob/v6.8.3/src/plugins/platforms/cocoa/qnsview_mouse.mm)
  的 scrollWheel 实现包含普通 End 与惯性衔接的队列预看、估算像素／角度及
  设备推断。GOUI 选择分别保留原生阶段，不采用这些归一化策略。


## 9. 实现说明与验收边界（2026-12-03）

- XInput 的触摸接入文件合并命名为 `xinput_linux.go`，同一所有者合并滚轮与
  Pinch 的 master mask；直接触摸仍单独选择原生 slave，不接管间接触摸。
  XISelectEvents 的错误仅在订阅变化时用 XSync 确认，逐次滚动不增加往返。
  核心 Enter、DeviceChanged、HierarchyChanged 重新查询并替换轴基准，避免在窗口外
  滚动或切换来源后沿用旧值；Preferred 轴优先，不从名称估算像素距离。
- XI2 的 Motion／Button 与核心回退共用鼠标状态更新及同步原生操作上下文；
  Enter／Leave 保留核心交付。纯滚动轴不制造 PointerMove，混合样本保留两个
  分量；复制并释放 Cookie 后才调用应用，回调销毁／隐藏宿主则停止旧样本后续交付。
- AppKit 原生位集合显式映射；普通与惯性阶段各保存一次，不预看或合并事件。
  Windows 仅改用 Step 正名，保留既有 /120、方向及 DPI 转换位置。
- 小数偏移在实际位置、范围、Reveal、文本校正、虚拟行、ScrollClient、布局、
  命中和语义间保持一致。表头已有使用实际偏移的路径，未另加取整或补偿。
- 原生排版回归的参考按段落测量范围、行矩形与内容裁剪的交集判断首行；
  原生字体行矩形可能越过段落测量边界，不能用这部分作为浏览锚点。绘制提交的
  第一个 TextLayout 可能已完全位于裁剪区上方，不能把它当成可见字符锚点。
  保留字符位置、原断言容差和宽度往返检查，增加小数偏移覆盖。
- 回归分别证明旧实现会丢失小数布局／触摸位移，并把 0.25 DIP 的尾段扩为 1 DIP；
  新实现通过对应断言。窗口入口显示实际偏移并检查布局与范围，不以启动算验收。
- 实际验证范围、既有失败和未执行项随 PR 记录；物理 XI 连续设备、
  AppKit 原生触控板阶段／惯性、移动端真机及不同驱动仍需硬件验收。
  A／B轮次未实现插值或GUI惯性；后续C／D见第11、12节，Software性能仍暂缓。


## 10. 普通鼠标回归复盘（2026-12-03）

首轮实现误把 XI2 接入当作核心鼠标流旁的一条滚轮通路。实际订阅 master 的
Motion／Button 会接替对应核心交付；接入代码取得 Cookie 后只解析滚轮，随后
返回“已处理”，普通移动、按下、释放没有进入 GUI。仅保留旧核心 handler 并不
代表旧功能仍然可用。进一步检查发现，XI2 的隐式抓取也不能直接被既有核心
XDND 抓取替换，这属于同一协议切换的影响范围。

首轮单元测试直接验证轴差值、字段投影，GUI 测试直接构造事件，并未经过
X server 的事件选择和抓取。`go test ./...` 只编译独立窗口程序，不执行其 main。
当时 Linux 窗口验收实际执行了滚轮与键盘定位，未运行鼠标点击、带键移动、
标题栏及原生拖放，不能以其通过替代已有输入的回归。这是协议影响分析和验收
执行的遗漏，普通鼠标检查不需要等待物理触控板等额外硬件。

本轮保留普通输入共用处理，增加鼠标状态、原生按压授权／重入、纯滚动与混合
分量的单元覆盖；在既有平台 input 程序增加 `-kind=mouse`。该场景必须实际收到
进入、左键按住移动、左／右／中键配对、非零滚轮及最后离开，不能仅靠进入／
离开累计数量。既有 GUI 回调用例检查真实点击、拖动、右键、滚轮与释放状态；
chrome_layout 检查标题栏、标签栏空白处移动和普通按钮；dragdrop 检查 Prepare、
Begin、数据校验、Drop、End 与再次拖动。历史执行结果随对应变更记录，待补设备验收见 [滚动设备](#滚动设备待验收)。

## 11. C：步进滚轮的平滑呈现

`ScrollView.SmoothWheel()`／`SetSmoothWheel(bool)` 默认 false；声明式为
`.SmoothWheel(bool)`，省略时恢复 false。TableView 包装自己的内部 ScrollView，
提供同名接口；ListView、TreeView、TextView 在外层 ScrollView 上配置，不复制状态。

仅 Step 且未明确报告 Continuous、普通阶段或系统惯性阶段的样本进入目标过渡。
Pixel、连续 Step 和任何带阶段的输入直接更新实际位置，零位移阶段也能取消旧运动。
系统惯性不再插值，不根据 Unknown／None 反推设备和惯性能力。

- 目标按照既有步长和方向换算；同向输入累加尚未完成的目标，反向输入仅清除
  对应轴的未完成距离，再从实际位置计算新目标。边界钳制丢弃的距离不在范围恢复后重放。
- 初始参数为 120 ms EaseOutCubic，由已有按需帧机会按经过时间求值，不新增计时器
  或固定帧率；暂不公开曲线、时长和通用 Physics 接口。参数是 GOUI 的策略，
  不是平台事实，也不是其他框架对手感的保证。
- ScrollX／ScrollY 始终是唯一实际位置。布局、命中、Snapshot、内外 ScrollClient
  读取当前实际值，不提前发布目标位置，不增加第二份声明式位置状态。
- 有效 SetScrollX/Y、滚动条请求和显式 Reveal 立即接管旧运动；即使设置值等于
  当前值，也会取消旧目标。关闭 SmoothWheel 时立即完成当前滚轮目标。
- 文本重排产生的浏览锚点校正平移当前位置、运动基准和目标，不当成用户导航或
  速度。同步嵌套的显式请求仍是新意图，旧校正不能在回调返回后覆盖它。
- 隐藏、禁用、卸载、宿主暂停、内容替换或方向改变取消运动并断开帧连接。
  鼠标按下、键盘操作、新的连续输入也能接管；正常输入仍立即分发。
  回调可能替换内容、主动滚动或销毁窗口，旧帧在外部调用后检查活动修订号。

## 12. D：直接触摸惯性

### 12.1 采样时间

`events.PointerEvent.Timestamp time.Duration` 表示原生采样时间。零表示未知；其
时钟原点不公开，只比较同一输入流内的差值，不能与 `time.Time` 或帧时间相减。
GUI 的 ClickInfo、DragInfo、MotionInfo 透传它，Drag Begin 保留原始按下时间。
点击次数沿用原来的即时识别时钟，本轮不改变多击规则或延迟输入分发。

| 平台路径 | 原生事实及处理 |
| --- | --- |
| Android | AMotionEvent_getEventTime 的纳秒值；在归还原生事件前复制 |
| UIKit | 每个 UITouch.timestamp 的秒值；不以批次处理时间代替每指采样 |
| AppKit | NSEvent.timestamp 的秒值，转换 Duration；不伪造触控板手指 |
| X11 | 核心与 XI 事件的服务器毫秒时间；适配层展开32位回绕，保留重复／倒序事实 |
| Windows | 鼠标 GetMessageTime、触摸 POINTER_INFO.dwTime 的毫秒事实；dwTime为0时保持未知，不用查询处理时刻补齐 |

Windows 当前消费毫秒时间，不引入 QPC 校准；仅提供 PerformanceCount 而未提供
有效 dwTime 的输入仍可直接拖动，但不据此生成本地惯性。生命周期合成 Cancel
没有新采样，Timestamp 清零；真实原生 Cancel 可以保留自己的时间。

### 12.2 速度、活动与接管

`ScrollView.TouchInertia()`／`SetTouchInertia(bool)` 默认 true；声明式为
`.TouchInertia(bool)`，省略时恢复 true。TableView 同样转发。关闭它只停止或禁止
GOUI 的直接触摸惯性，不禁用系统交付的触控板 momentum。

`ScrollView.InertiaParams()`／`SetInertiaParams(gui.ScrollInertiaParams)`
配置可在运行时修改的本地惯性参数；声明式使用 `.InertiaParams(ui.ScrollInertiaParams{...})`。
`VelocityScale` 调整估算后的释放初速，结果再次受8000 DIP/s向量上限及40 DIP/s
启动门槛约束；`DecelerationScale` 乘以 Android 预设摩擦系数或 iOS／桌面预设的
指数衰减率。两项默认均为1，零值、负数与非有限值分别恢复1；声明式省略恢复默认。
降低阻力可延长尾段与距离，降低初速也会缩短运动，不是独立的持续时间开关。
参数在每次正常释放时捕获，后续配置变化不改写正在进行的运动，不影响直接跟手、
滚轮平滑、系统原生momentum、取消与边界规则。不增加独立Physics继承体系。

- 仅正常获胜的直接触摸滚动在 Up 后估算速度。Cancel、失败竞争、缺少有效时间
  或不足采样不启动惯性。Up 完成最后实际位置更新后结束原手势；后续活动不保留
  指针捕获、不伪造 Move、不向父视口交接速度。
- 最近100 ms最多保留16个运动样本，至少3个不同时间样本且跨度达到12 ms。
  对时间和原始指针位置做二阶最小二乘拟合，取最后运动时刻的导数，表达末段
  加速、减速和反向；时间归一化并正交化二次项，近退化时回退到一阶拟合。
  单调运动的拟合结果不得产生反向惯性。运动采样的未知、重复、倒序时间或
  非有限位置会重置历史；无效坐标同时终止当前滚动手势，不能污染位置。
  重新获得足够有效样本后可恢复估算。
- Up重复最后位置时不新增运动样本，允许它与最后Move具有相同时间；仍保留原生
  释放时间用于停住判定，不把停留到抬手的时间摊入运动速度。Up带新位置时继续
  更新实际位置并参与有效运动采样，不直接丢弃末次位移。
- 连续相同位置至少50 ms，或释放前已没有近期移动时不甩动。两轴最大初速低于
  40 DIP/s不启动，向量速度上限8000 DIP/s；本阶段不把原生历史批次补成虚构样本。
- 减速采用 GUI 内的私有连续曲线，t 单位为秒，位置与速度使用 DIP 和 DIP/s。
  释放时按平台预设与两轴最大初速确定曲线，后续只按真实经过时间求值：
  Android 参考 Android 15 OverScroller 的样条模型，摩擦系数为0.015，控制点为
  `(0.175, 0.5)`、`(0.35, 1)`，速度在有限时长内自然降到零，持续时间及距离随
  初速变化。直接求解连续样条，不照搬原生整数像素、毫秒及100项查表的量化；
  iOS 参考正常减速率0.998，采用
  `k=-1000*log(0.998)`、`v(t)=v0*exp(-k*t)`。其他平台的原始触摸保留 `k=6`
  的指数预设。指数曲线在两轴最大速度下降到10 DIP/s时截断，末帧到达截断目标，
  不跳到无限时间终点。参考常量直接作为 GUI 预设，不增加原生对象或运行时查询，
  不承诺与系统逐帧一致，也不承诺每种初速都比旧预设滑得更久。
- 两轴共用时间进度并保持各自初速比例；边界仅钳制对应轴，不按钳制后的终点
  重新拉伸曲线。相同经过时间与不同帧率产生相同距离。到边界独立停止对应轴，
  无弹性、吸附和回弹。
- 惯性中再次 Touch Down 立即停止本视口运动并认领此接触，轻点只停止、不触发
  子项点击；继续移动可从当前实际位置拖动。之后新的普通轻点恢复正常点击。
  触摸控制器在捕获阶段加入现有竞争，仍由深度和既有竞争规则决定胜者，不修改
  EventDispatcher 的命中、输入订阅或原生抓取规则。
- 新的鼠标按下、键盘操作、滚轮、外部位置请求、配置关闭及生命周期变化停止
  本地运动。布局校正平移基准而不形成速度；范围缩小强制钳制的轴不恢复旧债务。
  请求帧失败时滚轮完成目标，惯性停在实际位置，均断开旧活动连接。

本阶段不增加触摸专用控件包，不优化 Software，不做连续输入重采样、越界弹性
或平台手感完全一致的承诺。移动真机的实际采样频率和手感继续单独验收。

### 12.3 参考与采用范围

- GTK **4.18.0** [gtkkineticscrolling.c](https://github.com/GNOME/gtk/blob/4.18.0/gtk/gtkkineticscrolling.c)
  源码以时间解析求解普通减速，并独立处理越界。GOUI采用时间解析求值，不引入
  其越界振子或照搬参数；这是源码行为，不是本项目的性能对照结果。
- Flutter **3.29.0** 的 [VelocityTracker](https://github.com/flutter/flutter/blob/3.29.0/packages/flutter/lib/src/gestures/velocity_tracker.dart)
  使用近期带时间位置历史；[滚动活动](https://github.com/flutter/flutter/blob/3.29.0/packages/flutter/lib/src/widgets/scroll_position_with_single_context.dart)
  区分直接拖动与释放后活动。GOUI采用相同职责边界，但仅实现私有运动状态，
  不引入其活动继承体系或完整 Physics API。
- Android **15.0.0_r1** 的 [VelocityTracker](https://android.googlesource.com/platform/frameworks/native/+/android-15.0.0_r1/libs/input/VelocityTracker.cpp#68)
  默认对位置轴采用二阶最小二乘，并在Up时保留最后运动速度、单独判断是否停住。
  GOUI参考这两个职责，保留自身的3样本／12 ms门槛、50 ms停住判定和速度上限；
  不把原生Up的重复位置当成新位移，也不承诺完全复刻原生估速和历史采样。
- Android **15.0.0_r1** 的 [OverScroller](https://android.googlesource.com/platform/frameworks/base/+/android-15.0.0_r1/core/java/android/widget/OverScroller.java#583)
  提供 Android 预设的摩擦、时长、距离及样条控制点。GOUI保留该连续模型，用DIP
  表达系数，不创建原生滚动对象或运行时读取参数，不包含厂商专有调参。
  Flutter **3.29.0** 的 [ClampingScrollSimulation](https://github.com/flutter/flutter/blob/3.29.0/packages/flutter/lib/src/widgets/scroll_simulation.dart#L134)
  为支持其滚动协议改变曲线：总距离相同，但比原生更早结束。GOUI没有该协议约束，
  采用原始样条以保留较长的低速尾段。iOS 的正常减速率与指数求值还可对照 Compose Multiplatform
  [固定源码快照](https://github.com/JetBrains/compose-multiplatform-core/blob/3a6372f1d11e9493032b9fe4e0a9b8658186586a/compose/foundation/foundation/src/iosMain/kotlin/androidx/compose/foundation/cupertino/CupertinoScrollDecayAnimationSpec.ios.kt#L33)。
  这些是源码模型参考，不代表 GOUI 的真机手感已经通过验收。
- Qt **6.8** [QScroller.handleInput](https://doc.qt.io/qt-6.8/qscroller.html#handleInput)
  的输入包含时间、位置与阶段。GOUI继续走现有 PointerEvent／手势竞争，不建立
  独立滚动输入通路。以上框架均不能证明本轮具体参数在物理设备上的手感。
- 原生时间契约：[Android NDK](https://developer.android.com/ndk/reference/group/input#amotionevent_geteventtime)、
  [UITouch.timestamp](https://developer.apple.com/documentation/uikit/uitouch/timestamp)、
  [NSEvent.timestamp](https://developer.apple.com/documentation/appkit/nsevent/timestamp)、
  [POINTER_INFO](https://learn.microsoft.com/en-us/windows/win32/api/winuser/ns-winuser-pointer_info)、
  [GetMessageTime](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-getmessagetime)。
  Windows 自动用例还遵守 [InjectTouchInput](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-injecttouchinput)
  的 Up 必须沿用上一 Update 坐标、时间不可混用等约束；注入成功不等于物理屏幕验收。

## 13. 原生触控板惯性与连续绘制（2026-12-03）

### 13.1 惯性的负责方

确定原则：**系统已提供惯性，就直接使用；由 GOUI 处理原始拖动时，才由 GOUI
补充惯性。** 这是 GOUI 的取舍，不声称所有框架均采用同一策略。

- 带原生惯性阶段的连续位移直接更新实际位置，不再估速、延长减速或叠加
  SmoothWheel。TouchInertia 只控制 PointerEvent 原始触摸拖动后的本地活动。
- 精确距离、连续性和惯性是不同事实。没有阶段不代表没有惯性；不根据设备名、
  小数步长或超时给未知滚轮流追加一次甩动。普通步进输入仍按 SmoothWheel 配置处理。
- 输入同步交付，布局、命中、Snapshot 与 ScrollClient 仍共享实际小数位置。
  帧合并不改变输入事件的语义，也不新增 GUI 固定帧率限制。

### 13.2 Windows 精确触控板

Win32 在窗口创建完成后建立并激活 DirectManipulation Manager/Viewport，随后
在 DM_POINTERHITTEST 查询 GetPointerType，仅对 PT_TOUCHPAD 接触调用
viewport.SetContact。初始化或 SetContact 失败时保留 Windows 兼容滚轮交付，
不影响窗口创建。不能等到第一次命中才创建：Activate 是接收原生输入/回调的前提。
空闲时不申请帧，Update 仍按实际交互启动。
不全局过滤 WM_MOUSEWHEEL/HWHEEL，不改变普通鼠标、原始触摸、窗口移动或 OLE
拖放的订阅与捕获。成功 SetContact 后由 Windows 接管该触控板接触，避免重复消费。

- Window 拥有 Manager、UpdateManager、Viewport、事件注册和回调对象；遵守窗口
  STA 线程。AddEventHandler 指定 HWND，两个回调接口共享同一 IUnknown 身份，
  保持到最终 Release 的固定内存和 Go 根引用；失败路径同样释放资源。
- MANUALUPDATE viewport 开启双轴平移、原生平移惯性、轴向 rails 和缩放识别。
  活跃时复用 RequestPaint/Pacer，在原生绘制机会调用 Update；结束停止申请。
  Update 与 SetContact 各自持有调用期间引用，允许同步回调销毁窗口。
- 累计内容变换相减得到小数位移，再按窗口倍率换为 DIP，并反转为滚动偏移方向。
  发出 Pixel/Continuous WheelEvent；RUNNING→INERTIA 交付普通 End 与 Momentum
  Begin，惯性增量及最终 End 不丢失；零位移阶段照常交付。
- 使用接触开始时的窗口局部鼠标位置作为锚点，不伪造触控板手指。缩放改走已有
  NativeGestureEvent，Source 为 Touchpad，不把缩放噪声同时当滚动。
- READY 后将 viewport 恢复为单位变换，内部复位的状态与内容更新不泄漏为输入。
  失焦、隐藏、最小化、取消或尺寸/倍率改变终止旧交互；销毁先解除回调 owner，
  再移除注册、Abandon、Deactivate 及释放引用，禁止销毁后继续访问窗口。

### 13.3 连续滚动的接收对象

EventDispatcher 为有原生阶段的滚动保留窗口内序列。首次实际消费非零位移的
控件成为接收者，后续阶段及系统惯性沿其正常传播路径交付；不锁定可回收的命中叶子。
零位移 Begin 可先进行普通分发，第一份被消费的位移才确定接收者。

- 普通 End 保留接收路径以等待随后可能到来的 Momentum Begin；最终 Momentum
  End 或 Cancel 结束它。新 Begin/MayBegin 重建序列，不依赖超时判断手指是否离开。
- 无阶段滚轮仍逐次命中。新的按下、按键或原生变换手势中断旧序列。
- 接收者隐藏、禁用、卸载、控制器移除、宿主取消输入或模态范围改变后，旧序列
  不重新命中其他控件。恢复同一个控件也不能复活旧输入，新的 Begin 才重新建立关系。
- 有效 SetScrollX/Y、外部滚动条请求、显式 Reveal、方向或内容替换同样接管旧序列；
  文本布局锚点校正仍保留它。到边界不把同一段系统惯性交给相邻或父视口。

### 13.4 连续内容的绘制

ScrollView 维护真实的小数 DIP 偏移和可见范围。普通内容的实际分配起点为
`(-ScrollX, -ScrollY)`。虚拟内容通过 `LayoutVisible(viewport, offset)` 确定
应实现的行或段落。布局、命中、Reveal、语义快照和 IME 始终使用这份逻辑几何。

普通内容仅滚动位置改变时，ScrollView 仍向内容调用 `Arrange` 并提交新的负偏移。
`WidgetBase.Arrange` 在尺寸相同、已有有效排列且仅位置变化时，保留子控件的
局部矩形，跳过布局管理器的重复排列。自定义控件的 `Arrange` 仍能观察位置变化。
影响子树分配的变化必须通过 `RequestLayout` 通知，单独的 Measure 查询不会满足
这项需求。完整布局和 Scrollable 的可见范围更新仍执行正常路径。

固定工具栏、表头和侧栏优先放在相应滚动轴的视口之外，由父布局组合。需要独立
摆放滚动条时，用 `scroll.BindScroll(layout.DirectionHorizontal, bar)` 或纵向
绑定。将对应内置条的策略设为 `ScrollBarHidden` 仍可滚动。ScrollView 负责
范围、页长和位置，外部条通过正常输入发出位置请求，解绑由返回的 handle 管理。
表头可以与正文共享水平位置并拥有独立的纵向位置和裁剪。
[Qt Quick ScrollBar 的独立摆放](https://doc.qt.io/qt-6/qml-qtquick-controls-scrollbar.html#attaching-scrollbar-to-a-flickable)

普通内容的最终 Rect 由 ScrollView 直接安排。虚拟内容和特殊行布局在所属控件中
计算最终位置，ListItemLayoutDelegate 返回的内容矩形与偏移在 ListView 安排时
应用一次。TreeView 行的横向内容和 TableView 表头也通过自己的布局提交位置。

GUI 通用遍历累计已提交的父局部矩形并求结构裁剪，命中、Snapshot 与
IsDrawable 使用同一坐标规则。内容实现中的高精度文档位置先减去滚动偏移，
再生成视口附近的局部 DIP 几何。公开 float32 坐标按其可表达精度提交。
像素对齐由最终图元、变换和 Painter 状态决定。

该布局分工参考 Qt Widgets 6.8.3 的内容移动、GTK 4.18.6 对普通内容与
GtkScrollable 的协作、Avalonia 11.3.0 的负偏移安排，以及 Flutter 3.29.0
绘制与命中共用滚动偏移的坐标契约。GOUI 采用已经提交的 Widget.Rect 统一定位，
内部 viewport Widget 提供结构裁剪，像素对齐使用 Painter 的图元规则。
[Qt Widgets](https://github.com/qt/qtbase/blob/v6.8.3/src/widgets/widgets/qscrollarea.cpp#L135) ·
[GTK](https://github.com/GNOME/gtk/blob/4.18.6/gtk/gtkscrolledwindow.c#L4318) ·
[Avalonia](https://github.com/AvaloniaUI/Avalonia/blob/11.3.0/src/Avalonia.Controls/Presenters/ScrollContentPresenter.cs#L396) ·
[Flutter](https://github.com/flutter/flutter/blob/3.29.0/packages/flutter/lib/src/widgets/single_child_scroll_view.dart#L509)

| 组件 | 布局与绘制 |
| --- | --- |
| 普通 ScrollView | 内容整体移动，视口和内外滚动条各有自己的分配 |
| ListView | 默认行跟随双轴。可选 `ListItemLayoutDelegate.ItemLayout` 返回未滚动的行矩形及要应用的偏移，ListView 统一分配和回收 |
| TreeView | 行背景随 Y，行内容随 X，左右留白固定 |
| TableView | 表头使用正文视口的实际 X 和宽度。列与正文共用水平位移 |
| TextView / TextInput | 自绘正文使用同一个连续 DIP 起点。分页、选区、预编辑、占位和绘制光标遵循同一位置。单行垂直居中取布局值，IME 光标取逻辑位置 |

文字整体原点服从 Painter PixelSnap：默认 `auto/Auto` 在支持的变换下按最终设备位置
`floor(x+0.5)` 定位，局部 `None`、`custom/Auto` 和进程 `none` 保留连续定位。
Software/OpenGL 的所有文字区域共享该原点；Direct2D 解析同一原点后以 `NO_SNAP`
提交布局，保留原生文字呈现参数并避免二次基线吸附。原尺寸图片保持源像素，
缩放后的图片使用过滤采样。[绘制上下文与裁剪](DesignWidgetPainter.md#5-坐标transform-与-clip)

从 0.8.3 迁移的自定义控件继续使用局部 DIP 和普通 `Arrange`，可移除
`ChildPaintOffset`。自定义列表分配委托用 `ItemLayout(index, item, bounds, viewport)`
返回布局结果。默认结果是 `bounds, viewport.Pos`。使用
`var _ gui.ListItemLayoutDelegate = (*myDelegate)(nil)` 可在编译时检查这个可选接口。

### 13.5 参考及采用边界

- Chromium **140.0.7339.27** Windows [helper](https://github.com/chromium/chromium/blob/140.0.7339.27/content/browser/renderer_host/direct_manipulation_helper_win.cc)
  与 [handler](https://github.com/chromium/chromium/blob/140.0.7339.27/content/browser/renderer_host/direct_manipulation_event_handler_win.cc)
  使用手动更新的原生 viewport，并消费系统惯性位移。GOUI采用其资源边界与原生
  惯性职责；位移保留 float32 DIP，不照搬该版本部分整数偏移处理。
- Flutter **3.29.0** Windows [DirectManipulation](https://github.com/flutter/flutter/blob/3.29.0/engine/src/flutter/shell/platform/windows/direct_manipulation.cc)
  过滤原生惯性中的 PanZoom 更新，由其手势/滚动物理体系接管。这说明系统惯性可被
  框架主动替换；GOUI当前选择直接使用，避免重复驱动，不引入完整 Physics 体系。
- GTK **4.18.0** [Scroll controller](https://github.com/GNOME/gtk/blob/4.18.0/gtk/gtkeventcontrollerscroll.c)
  在连续滚动结束后可估速发出 decelerate，ScrolledWindow 据此本地减速；精确输入
  不自动等同于已含惯性。Qt Quick **6.8.0** [Flickable](https://github.com/qt/qtdeclarative/blob/v6.8.0/src/quick/items/qquickflickable.cpp)
  分别处理 ScrollMomentum 与本地 flick；这些是对应路径的源码行为，不是全平台承诺。
- Microsoft [文字选项](https://learn.microsoft.com/en-us/windows/win32/api/d2d1/ne-d2d1-d2d1_draw_text_options)
  建议动画文字使用 NO_SNAP；[渲染模式](https://learn.microsoft.com/en-us/windows/win32/api/dwrite/ne-dwrite-dwrite_rendering_mode)
  区分单向与双向抗锯齿。GOUI 按 PixelSnap 策略统一解析每次文字绘制的整体原点，
  并保留 `NO_SNAP` 避免二次基线吸附，保留原生默认渲染模式。各图元独立对齐仍可能
  在滚动时产生相对位移差异，不表示已实现滚动内容整体对齐。Qt Quick **6.8** [Text](https://doc.qt.io/qt-6.8/qml-qtquick-text.html#renderType-prop)
  也说明原生文字与变换的取舍；GOUI保持即时绘制和原生文字路径，不引入距离场引擎。

- Qt Quick **6.8** [Flickable.pixelAligned](https://doc.qt.io/qt-6.8/qml-qtquick-flickable.html#pixelAligned-prop)
  明确区分高对比文字/细线的清晰度与动画质量，默认false；不把它解释为默认选择
  与GOUI相同。Avalonia **11.3.9** [Layoutable](https://github.com/AvaloniaUI/Avalonia/blob/11.3.9/src/Avalonia.Base/Layout/Layoutable.cs)
  默认开启UseLayoutRounding，[ScrollContentPresenter](https://github.com/AvaloniaUI/Avalonia/blob/11.3.9/src/Avalonia.Controls/Presenters/ScrollContentPresenter.cs)
  通过共同内容承载滚动。GOUI仅采用共同坐标参考和设备像素粒度，不复制其布局属性体系。

### 13.6 Windows接入时序与VS Code默认编辑区参考（2026-12-03）

窗口必须先准备原生接入，再等待触控板接触。[Manager.Activate契约](https://learn.microsoft.com/en-us/windows/win32/api/directmanipulation/nf-directmanipulation-idirectmanipulationmanager-activate)
明确默认不处理输入/回调；Chromium **140.0.7339.27** 的上述helper也在创建时
Activate/Enable。旧的“首次DM_POINTERHITTEST内初始化”形成循环依赖：未激活
时接触可能已进入兼容WM_MOUSEWHEEL路径，不能用这条路径的手感判断系统惯性。
初始化遵守窗口STA，失败回退、同步回调关闭窗口及最终资源释放仍由Window兜底。

核对VS Code **1.149.0**（并对照1.106.3）：
[EditorOptions](https://github.com/microsoft/vscode/blob/1.149.0/src/vs/editor/common/config/editorOptions.ts#L6627)
的inertialScroll与smoothScrolling默认均为false；
[EditorScrollbar](https://github.com/microsoft/vscode/blob/1.149.0/src/vs/editor/browser/viewParts/editorScrollbar/editorScrollbar.ts#L42)
把前者传入ScrollableElement。
[滚轮实现](https://github.com/microsoft/vscode/blob/1.149.0/src/vs/base/browser/ui/scrollbar/scrollableElement.ts#L542)
只在显式开启inertialScroll时执行自定义速度衰减；默认触控板输入不进入该分支。
它仍会调整滚轮距离、主轴和小增量，不能把“未启用自定义惯性”解释为没有上层
处理，或承诺两框架视觉轨迹完全相同。上述是源码默认值与分支事实，未测量用户
具体VS Code版本的事件轨迹。

继续使用系统已提供的惯性，不在兼容滚轮上凭小数步长追加速度模拟。
独立platform/input的touchpad场景必须收到Pixel/Continuous、惯性阶段及下一次Begin；
本机实体触控板的此项验收与普通鼠标、COM生命周期探针分开记录。

### 13.7 AppKit方向与惯性期间的轴向解释（2026-12-03）

AppKit的scrollingDeltaX/Y表达内容移动，GOUI的WheelEvent增量表达视口偏移。
两轴均反转符号；精确输入从AppKit point按pointsPerLogicalUnit换为DIP，普通
Step保留相对单位，不受窗口倍率影响。不再次反转系统已经应用的自然滚动设置，
不修改普通/惯性阶段。此映射不依赖绘制后端。

原生阶段序列保存最后一次由接收控件实际消费的普通非零位移样本的Modifiers。
ScrollView在系统惯性阶段用该快照解释Shift转向，松开Shift不会使惯性尾段从
横向改为纵向。普通阶段仍按当前样本解释；零位移End或End/Momentum Begin
不覆盖已消费的方向。若此前没有消费普通位移，使用首个被消费的惯性样本的
Modifiers兜底，零位移Begin/MayBegin不提前固定方向。

此状态沿用EventDispatcher已有的接收者和序列生命周期，不增加公共API或另一套
滚动状态机。分发器保存样本事实，Shift转向策略仍属于ScrollView；EventContext
中的WheelEvent与WheelEventController发出的WheelInfo始终保留实时Modifiers。
新Begin/MayBegin重建序列；取消、卸载和新按键按既有规则中断旧输入。没有阶段
的像素/步进输入逐次使用实时修饰键，不凭时间或设备名称推断惯性。

参考源码：Flutter **3.29.0** 的
[macOS事件转换](https://github.com/flutter/flutter/blob/3.29.0/engine/src/flutter/shell/platform/darwin/macos/framework/Source/FlutterViewController.mm#L800)
对滚动信号两轴取反；Qt **6.8.0** 的
[Cocoa scrollWheel](https://github.com/qt/qtbase/blob/v6.8.0/src/plugins/platforms/cocoa/qnsview_mouse.mm)
在惯性阶段沿用普通阶段的修饰键。GOUI采用相同的方向和惯性意图边界，但将策略
保留在GUI层，且以最后实际消费的非零样本为准，不用零位移结束事件改变方向。

逻辑回归覆盖两轴正反向、小数、point/DIP倍率和不缩放Step；正常窗口分发覆盖
合并/分离的惯性开始、松开Shift、普通阶段换轴、零位移、首事件仅有惯性、原生
横轴、新序列、取消、按键中断与原始修饰键透传。实体Linux/macOS触控板的方向、
系统惯性及手感仍待硬件验收，不把这些逻辑断言当作设备或视觉验收。

## 滚动设备待验收

- [ ] 用 Windows 实体精确触控板核对 Pixel／Continuous、完整系统惯性及下一次 Begin。Linux XI 连续轴与 macOS 原生阶段和系统惯性分别实测，覆盖 Shift 轴向变化及不同驱动。
- [ ] 在 Android 和 iOS 真机复核慢拖的小数位置、直接触摸惯性与滚动文字清晰度。系统提供惯性时直接使用，GOUI 只对自己处理的原始拖动补充惯性。合成事件、输入注入、COM 探针和目标编译不能验证物理手感。
