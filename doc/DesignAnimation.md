# 帧更新与数值动画

状态：首版实现及指定三平台验收完成；2026-12-02 调整为平台按需调度。以本文件为开发与验收契约。

## 默认控件的动效原则

GOUI 默认让操作立即得到反馈。只有在界面突然变化会打断阅读，或用户需要追踪
元素去向时，才引入过渡。先找出发生突变的部分，只让这部分变化。例如 Dialog
打开时，整窗亮度突变来自遮罩，卡片和文字可以直接以最终尺寸显示。

| 场景 | 默认选择 | 判断依据 |
| --- | --- | --- |
| 按钮悬停及按下、勾选、焦点、列表选择 | 即时反馈 | 指针快速扫过时，高亮只跟随当前目标 |
| 菜单打开、切换和关闭，普通 Tab 页面切换 | 即时呈现 | 用户可以立即定位、阅读和操作下一项 |
| Switch 滑块、Tab 拖动让位 | 保留位移过渡 | 帮助用户追踪同一对象的位置变化 |
| Dialog 遮罩等大面积明暗变化 | 优先考虑透明度过渡 | 缓和亮度突变，保持前景内容清晰稳定 |
| Drawer、折叠区等空间变化 | 按内容评估位移或布局过渡 | 若逐帧重排造成文字反复换行或阅读位置跳动，优先保持内容稳定 |

直接拖动跟随输入，不叠加追赶指针的插值。过渡不延迟业务操作、焦点变化或
输入反馈。关闭动效时，最终布局、交互结果和语义状态应保持一致。

### 节奏与成本

| 参考时长 | 用途 |
| --- | --- |
| 0 ms | 即时反馈，默认选择 |
| 120 ms | 局部短过渡或快速退出 |
| 160 ms | 大面积明暗变化 |
| 200 ms | 需要追踪位置的面板移动 |

这些时长用于设计取舍，普通控件过渡通常控制在 240 ms 以内。透明度可使用
`Linear`，滑块或面板移入可使用 `EaseOutCubic`，连续布局变化可使用
`EaseInOutCubic`。不默认使用弹跳、过冲或逐项延迟。以上约定不限制应用自定义动画。

仅有绘制变化时避免逐帧请求布局。优先复用现有帧源与数值动画，避免为局部效果
引入整棵子树的离屏绘制。验收时检查快速重复操作、中途反向、内容清晰度和结束后
是否停止主动请求帧。若动画增加明显的排版或绘制成本，应与即时切换对照评估。

### Dialog 遮罩过渡

窗口内 Dialog 只过渡遮罩，打开时从透明渐变至主题颜色，关闭时反向渐隐。
卡片、阴影和内容立即出现或消失，保持最终尺寸和正常的文字、图标绘制策略。
退出期间保留模态边界，直接卸载时立即结束。时长、开关和生命周期见
[普通 Dialog](DesignModal.md#5-普通-dialog)。原生文件对话框由系统呈现。

## 设计与分层

2026-11-04：屏幕上的无限视觉动画在绘制后用 `gui.IsDrawable` 判断续帧，
保留被动 Frame 连接以便滚回后恢复。普通数值动画不自动因裁剪停止；
`RenderWidget` 不参与屏幕续帧。详见 [DesignDrawable](DesignDrawable.md)。

Root 在布局、绘制前发送 ConnectFrame(time.Time)，连接本身不启动绘制。
唯一绘制请求仍是 RequestPaint。动画在启动时请求首帧，收到帧通知后计算值、
发送 Update，尚未结束则请求下一帧；结束或 Stop 时断开 signal.Handle。
多个动画共用 Root 的时间与绘制请求合并，不引入帧租约、取消函数或活动动画表。

animation 是独立包，只依赖标准库和 core，不依赖 gui/ui/platform。
GUI 的 Root 隐式满足 animation.FrameSource。数值动画在播放时接收帧源，
便于 UI 在窗口创建前保存动画，以及 Widget 转移后显式使用新 Root。

参考 GTK4 4.24.1 的 Update → Layout → Paint 顺序：
https://docs.gtk.org/gtk4/drawing-model.html 。GTK tick 注册持续驱动时钟，
GOUI 采用显式 RequestPaint：https://docs.gtk.org/gtk4/method.Widget.add_tick_callback.html 。
隐藏期间停止通知但时间继续经过的选择参考 Flutter AnimationController：
https://api.flutter.dev/flutter/animation/AnimationController-class.html 。
这些是官方 API 契约参考，本次不移植其渲染器或 TickerProvider。

## Root 契约

```go
ConnectFrame(func(now time.Time)) signal.Handle
```

Window、Popover 分别拥有帧信号。平台可用 `events.PaintEvent.FrameTime` 提供映射到
Go 单调时间域的原生帧时间。Android 使用 Choreographer 的 frameTimeNanos，
iOS 和支持 CADisplayLink 的 macOS 使用 timestamp。以同一原生时钟的当前值
计算样本年龄，从 `time.Now()` 扣除该时长，保留 Go 单调时间读数。无原生帧时间的
通知使用零值，包括普通 WM_PAINT、X11 重绘、兼容 Pacer 和移动同步重绘。
GUI 对缺失或未来的样本回退到当前时间，防止同一 Root 时间倒退。同一帧的观察者
与 Overlay 共享采样时间，不能据此推断实际或预测呈现时刻。
普通 Timer、输入时间戳和 CPU 性能统计各自保留原时间来源。
帧回调允许更新 Widget、请求布局、
替换内容或关闭窗口；回调后重新取得内容并检查存活及 surfaceEpoch。
销毁后连接无效，当前帧剩余回调不得操作已销毁对象。复用 signal.Handle，
不增加 DisconnectAll。RenderWidget 不发送帧信号，Paint 只读动画缓存值。

请求、更新、布局、绘制都在 GUI 线程。帧内 RequestPaint 记录后续需求。
更新回调与状态样式处理完成后、进入布局前，Root 提交已知续帧请求。Overlay
更新产生的需求在共享 Painter.Begin 前转交宿主。布局或绘制中新增的需求由帧末
兜底，提前提交失败时保留 dirty 到帧末重试。dirty 只在下一帧实际开始时消费。
重入 PaintEvent 可能已消费原生预约，清除 pending 并保留需求，不递归执行帧。

GUI 合并 dirty 和待处理请求，不设固定帧率或 GUI 帧计时器。每 Root 至多一个
待处理平台请求，绘制过程中允许已有一次后续预约。平台负责选取
绘制机会，原生曝光/尺寸 PaintEvent 和 Popover 的同步首帧准备保持原路径。
慢帧按实际经过时间取值，不补播、不积压，也不将每次请求当作必达的一帧。

已知 Hidden/Minimized、Popover Hide 停止主动唤醒，保留 dirty；Show/恢复
请求一帧。Unknown 不等同隐藏，不推断完全遮挡。Popover 隐藏准备布局后，
在提交可见状态的首帧重新 Arrange，让依赖可见性的动画重新连接；不依赖额外的
尺寸事件。Root 销毁/表面释放阻止后续回调，原生调度器撤销或拒绝过期通知。
RequestPaint 返回调度受理结果，不承诺呈现。同步提交错误沿原错误路径反馈；
平台的可选帧源不可用时降级安排绘制，不能留下永远等不到通知的 dirty Root。

Surface 的可见性由 GUI 在宿主边界维护：桌面管理窗口从原生 `StateEvent` 推导，
Normal/Maximized/Fullscreen 为可见，Hidden/Minimized 为不可见，Unknown 保留
上次观察；系统 Surface 继续使用 `VisibilityEvent`。初次有效可见观察前为 false，
`Show`/`RequestState` 请求不直接更改可见观察，也不伪造状态事件。
不可见→可见时将布局标为 dirty，再恢复帧，以便已断开的控件动画在 Arrange 中
重新连接；不依赖装饰类型或尺寸变化。`Surface.Visible()` 与 Snapshot 共用此状态。

## 平台帧机会与刷新率（2026-12-02）

保持现有 RequestPaint、ConnectFrame 和 animation API，不增加 RequestFrame、
CancelFrame、RefreshRate 或应用级 FPS 限制。普通 Timer 的计时语义保持不变。

| 平台 | 当前实现 | 适用边界 |
| --- | --- | --- |
| macOS 14+ | NSWindow 创建的 CADisplayLink，跟随窗口所在显示器 | 每原生窗口/Popup 一个可复用 link；回调先暂停，再经原有 NSView 失效路径绘制 |
| 较早 macOS／link 创建失败 | 按 NSScreen.maximumFramesPerSecond 安排兼容单次任务 | 无查询能力时使用 60 Hz 兼容周期；不是实际呈现或 VRR 时钟 |
| iOS 15+ | CADisplayLink，主 RunLoop common modes | 按需启用、闲置暂停；场景/目标撤销和后台取消需求，逻辑 Window 销毁时 invalidate/release |
| Android API29+ | 当前 UI Looper 的 AChoreographer_postFrameCallback64 | 单次回调；整数 token 管理归属，不向原生保存 Go 指针；取消后迟到 token 无效 |
| Windows | MonitorFromWindow + 当前显示模式的单次兼容任务 | 每窗口选择所属屏幕；模式变化重查，原生整数频率不伪装成精确分数频率 |
| Linux/X11 | RandR 当前 CRTC/Mode 的单次兼容任务 | 按窗口与输出相交面积选择；Configure 和 RandR 通知使缓存失效；计入 interlace/doublescan |

兼容任务共用 platform/internal/frame 的小型 Pacer：空闲首帧立即投递，重复请求
合并；周期锚定在同一时间线，迟到跳过过期周期，不累计回调延迟。普通原生曝光、
同步 Repaint、尺寸重绘可提前满足需求。隐藏/销毁使已经投递的回调也失效；定时器
所在 goroutine 只负责投递，平台对象和绘制只在所属线程操作。未知频率的 60 Hz 是
内部兼容策略，不作为查询事实对外报告。

Darwin 共用的 DisplayLink 管理位于 `platform/darwin/internal/frame`，由 Cocoa 和
iOS 宿主使用；Objective-C、Foundation 和 QuartzCore 依赖留在 Darwin 范围内。
`platform/internal/frame` 只保留平台无关的 Pacer，原生类型与方法绑定仍归
`platform/darwin/frameworks/quartzcore`。target、run loop 注册及引用归原生窗口所有，
空闲不销毁重建。
移动宿主仍用原有 target generation；额外的 paint epoch 只用于拒绝已取消的通知，
旧回调不能清掉新表面的待处理需求。原生要求的同步 redraw 可以消费已有预约，
回调内的新请求继续保留。绘制资源及呈现方式归 Painter，不统一强制 SwapInterval(1)
或 Present(1)，不在 GUI 线程等待垂直消隐。

iPhone 打包声明 CADisableMinimumFrameDurationOnPhone；iOS link 依据所在屏幕的
maximumFramesPerSecond 设置允许 30 至最大速率、偏好最大速率的原生范围。
这是有绘制需求时的偏好，系统仍可因低电量、温度、辅助功能或显示模式降低速率。
Android 跟随 Choreographer 实际回调，不猜测固定最大值，也不为普通重绘统一申请
滚动类别、刷新率 boost 或固定 Surface 帧率。特定 Android ARR 的内容分类/速度提示
仍需独立需求和验证，不纳入本轮支持承诺。

### 参考与取舍

- Qt 6.8 的 [QWindow.requestUpdate](https://doc.qt.io/qt-6.8/qwindow.html#requestUpdate)
  已表达在适合时机调度更新；因此保留 GOUI 的 RequestPaint，不再增加平行请求 API。
- Flutter 3.38.0 的 [vsync_waiter_ios.mm](https://github.com/flutter/flutter/blob/3.38.0/engine/src/flutter/shell/platform/darwin/ios/framework/Source/vsync_waiter_ios.mm)
  源码复用/暂停 CADisplayLink，Avalonia 12.2.1 的
  [DisplayLinkTimer](https://github.com/AvaloniaUI/Avalonia/blob/12.2.1/src/iOS/Avalonia.iOS/DisplayLinkTimer.cs)
  也处理高刷新范围与闲置暂停。采用资源复用和按需回调，保留 GOUI 的单线程帧阶段及
  同帧共享时间的契约，不引入渲染线程或预测呈现时间。
- 原生契约：[NSWindow DisplayLink](https://developer.apple.com/documentation/appkit/nswindow/displaylink(target:selector:))、
  [ProMotion 声明](https://developer.apple.com/documentation/quartzcore/optimizing-iphone-and-ipad-apps-to-support-promotion-displays)、
  [Android Choreographer](https://developer.android.com/ndk/reference/group/choreographer)。
- Windows 11 的
  [DCompositionWaitForCompositorClock](https://learn.microsoft.com/en-us/windows/win32/api/dcomp/nf-dcomp-dcompositionwaitforcompositorclock)
  要求 Build 22000+，且会阻塞调用线程；X11 Present MSC 也需要窗口/输出归属及
  生命周期接入。本轮不直接启用，保留为后续替换兼容调度器的内部路径。

源码证据说明调度方式；API 文档不保证应用每帧都以屏幕最大刷新率呈现。
实际运行结果随对应变更保留；真实高刷、混合刷新率跨屏、VRR、ProMotion 和 Android ARR
仍需对应硬件，不能用合成帧间隔、模拟器或虚拟显示器的计数替代。

### 拖拽自动滚动

边缘自动滚动订阅所属 Root 的 ConnectFrame，仍按 DIP/秒和实际经过时间推进。
保留小数累积及单次 100ms 上限，避免高刷时速度变化或长暂停后跳跃；无可滚动轴、
取消、Drop、宿主卸载时断开，停止续帧。通过原有布局/命中重估目标，不另造指针事件。
不再使用固定 16ms Timer，不改变真正输入或应用业务计时器。

## animation API

```go
type FrameSource interface {
    ConnectFrame(func(time.Time)) signal.Handle
    RequestPaint() error
}
type Interpolator[T any] func(from, to T, progress float64) T
type Curve func(progress float64) float64

func New[T any](initial T, interpolate Interpolator[T]) *Animation[T]
func (*Animation[T]) CurrentValue() T
func (*Animation[T]) SetValue(T)
func (*Animation[T]) AnimateTo(FrameSource, T, time.Duration, Curve) error
func (*Animation[T]) Running() bool
func (*Animation[T]) Stop()
func (*Animation[T]) Finish()
func (*Animation[T]) ConnectUpdate(func(T)) signal.Handle
func (*Animation[T]) ConnectFinished(func(error)) signal.Handle
```

New 只创建状态；nil 插值函数属于编程错误。所有操作与通知在帧源线程，
GUI 使用时即 GUI 线程，跨线程经 App.Post。使用后不可复制 Animation。
插值与曲线应是纯函数。内置 Float32/Float64 及 Linear/EaseInCubic/
EaseOutCubic/EaseInOutCubic；复合值、颜色由使用方提供插值。

AnimateTo 从最后已计算的 CurrentValue 开始，以 time.Now 记录开始时间；
替换旧运行不发送旧 Finished。nil 源、负时长参数错误保留原运行；nil 曲线
表示 Linear，零时长立即到终值并请求一次绘制。同步首帧请求失败返回 error，
不重复 Finished。运行中请求失败停止并通过 Finished(error) 一次报告。
Finished(nil) 仅代表数值到达目标，不代表呈现成功；Stop/替换不是完成。

CurrentValue 仅读取缓存。SetValue 停止、保存并发送 Update，不发送 Finished。
Stop 断开连接保留缓存，不重新按当前时间采样。Finish 对运行中的动画断开、
精确到目标、Update 后请求最终绘制并发送 Finished（请求失败为 error）。
Running 表示播放意图，不表示可见。
进度 clamp(elapsed/duration,0,1)，曲线可超出范围，终点直接赋 target。
曲线非有限结果作为该次运行错误报告。泛型值不使用反射猜测相等。

每次播放有版本号。调用插值/曲线/Update 后检查版本，防止回调 Stop、
重定向或销毁导致旧帧请求、旧完成或清理新连接。最终通知前先标记停止、
断开；最终 Update 改变运行后跳过旧 Finished。

Widget 卸载显式 Stop；重挂载按自身状态启动，Window/应用状态由拥有者在
销毁中 Stop。隐藏不冻结时间，恢复按实际经过时间采样，可能直接完成。
首版不包含 Pause/Resume/Repeat、时间轴、动画组、隐式属性动画。

## UI 与控件迁移

UI 持久保存 Animation，一次性 ConnectUpdate 到 ui.State.Set 或
App.RequestUpdate；声明读取 State.Get/CurrentValue。播放时用 FindWindow
或已有 Widget.Root 获取源。禁止每次 Build 创建动画或重复连接。
现有 RequestUpdate 经 Post 异步协调，首版不承诺动画更新参与当前 UI 绘制帧。
后续严格同帧协调另设通用调度切片；本次验证最终值、合并和生命周期。

Switch 使用 Animation[float32]；ProgressBar 以单 Frame 回调缓存相位；
TabBar 以单 Frame 回调推进现有位置、宽度、占位与滚动算法。
Paint/Snapshot/RenderWidget 不推进时间。保持样式、时长、输入与业务语义，
只调整帧驱动及明确的缓存读取。Timer 继续服务普通超时。

## 开发切片与验收

1. gui/root.go、frame.go、window.go、popover.go：帧信号、合并、单次唤醒、
   生命周期；包内 fake 时钟/调度测试，不依赖 Sleep。
2. animation 包：数值、曲线、重定向、Stop/Finish、错误、重入、多动画假帧测试。
3. widgets Switch/ProgressBar/TabBar：迁移并保留原运动公式与行为覆盖。
4. tests/window/gui/animation 与 ui/animation：中文入口说明、可见状态、
   本机后再 Windows/macOS 真机验收，检查结束空闲、隐藏恢复、尺寸拖动、
   多动画和离屏读值稳定。无需 DevServer。

每阶段运行针对性测试，最终 go test ./...、相关 race 与目标编译。
记录 OS、后端、缩放、通过/失败/跳过与未测场景；窗口启动不等于操作验收。
实现和验证结果记录在对应 PR 中；本专题维护技术契约和长期阶段安排。

### 帧机会待验收

- [ ] 在真实高刷、混合刷新率跨屏、VRR、ProMotion 和 Android ARR 场景检查动画、空闲停帧、隐藏恢复及刷新率变化。按需调度已经实现。Windows 合成器时钟与 X11 Present MSC 尚未接入，兼容调度结果不覆盖这两条路径。

## 使用方式

命令式消费者在 Update 中调用已有 setter；一个 Root 可驱动任意多个动画：

```go
motion := animation.New(float32(24), animation.Float32)
motion.ConnectUpdate(icon.SetSize)
window.ConnectDestroy(motion.Stop)
err := motion.AnimateTo(window, 80, 400*time.Millisecond, animation.EaseOutCubic)
```

声明式消费者在 Build 外保存 motion / State，并仅连接一次：

```go
size := ui.MakeState(float32(24))
motion := animation.New(size.Get(), animation.Float32)
motion.ConnectUpdate(size.Set)
defer motion.Stop()
// 局部构建中读取：
ui.Build(func() ui.View { return ui.Icon(source).Size(size.Get()) }).Observe(&size)
// 事件中播放：motion.AnimateTo(app.FindWindow("main"), 80, duration, curve)
```

不引入 ui.Animation 声明节点、属性追踪或 View 的永久对象身份假设。
完整例程见 tests/window/gui/animation 和 tests/window/ui/animation。

## 2026-10-07 实现与验证记录

- Root 共享信号、被动连接、请求合并、单次唤醒、帧内重入防护与生命周期完成；
  包内可控时间测试断言零任务空闲、曝光提前取消唤醒、隐藏恢复、销毁跳过后续连接、
  Frame → Measure → Arrange → Paint 与回调替换子树。
- animation 泛型缓存值、插值/曲线、Stop / Finish / 重定向及版本保护完成；
  明确终值和独立数值预期覆盖多动画、同步/异步错误与回调改变运行。
- Switch / ProgressBar / TabBar 不再各自创建循环 Timer；TabBar 的现有运动公式不变。
  生命周期与共享帧回归通过，Snapshot 不暴露动画内部调度状态。
- Windows 初轮窗口验收复现 `popover frame source not running`：UpdateWindow
  在原生 Show 内同步绘制，早于 Popover.Visible 提交。新建 Popover 默认暂停，
  成功 Show 后恢复，首次/再次显示一致；同步 Show 回归及三平台复验通过。
  无平台改动、额外延时或在 Paint 中启动动画的补偿。

通过的命令：

```sh
go test ./...
go test -race ./animation ./gui ./ui ./widgets ./widgets/ui
go vet ./animation
go vet -composites=false ./gui ./ui ./widgets ./widgets/ui
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./animation ./gui ./widgets ./ui ./widgets/ui ./tests/window/gui/animation ./tests/window/ui/animation
GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build ./animation ./gui ./widgets ./ui ./widgets/ui ./tests/window/gui/animation ./tests/window/ui/animation
```

默认 `go vet ./animation ./gui ./ui ./widgets ./widgets/ui` 仍报告既有未命名字段
结构体字面量（如 gui/text_editor.go、ui/text_editing_test.go），本次未修改或屏蔽
这些文件；上述关闭 composites 的命令只用于核对其余检查，不代表完整 vet 通过。

窗口验证均不用 DevServer：

| 环境 | 已通过范围 |
| --- | --- |
| Linux amd64、X11 / Xfwm4、Go 1.25.8 | GUI 用例 Software / OpenGL 配置各 1x/2x；UI 用例 Software 1x / OpenGL 2x。双动画终值、结束空闲、离屏一致、Popover 隐藏/恢复自动断言；OpenGL 1x 的 Start / Stop / Switch / Popup / 缩放及 TabBar 拖拽排序桌面操作。 |
| macOS 15.7.7 arm64、Go 1.24.9 | GUI / UI/widgets 包内测试；GUI OpenGL 默认配置及 UI 用例各 1x/2x 自动断言、进程退出码 0；桌面 Stop 保留值、Finish 精确终值、Switch、Popover 忙等待与窗口缩放。 |
| Windows 10 19045 amd64、Go 1.24.0 | GUI / UI/widgets 包内测试；Direct2D 偏好配置的 GUI / UI 用例各 1x/2x 自动断言及退出码 0；桌面 Stop / Finish / Snapshot / Switch / Popover / 窗口缩放。 |

Windows 工厂存在 D2D → OpenGL → Software fallback；这里只记录选择配置，
未新增探测接口确认运行实例类型。1x/2x 是应用缩放配置，不代表真实 Retina /
混合 DPI / 多显示器验收。未执行高刷新率、硬件 GPU 专项、Windows OpenGL、
远端 TabBar 跨窗口拖放专项与真实最小化/恢复全组合；共享暂停策略有逻辑覆盖。
本机全仓测试中的既有排版/像素测试按原行为写图片，不修改或清理用户文件。

远端传输曾遇到 PowerShell stdin 读取等待及 shell 元数据与 CMD 实际行为不符；
后续复用该 SSH 连接的 SFTP 完成上传。桌面输入需等待 Run 对话框就绪并检查结果，
不能把工具输入受理当作窗口启动。验收仅使用隔离的任务目录，没有修改系统防护配置。

当前边界：帧源是 GUI 主动请求节流，不是平台原生 vsync；UI 更新仍经异步协调，
不保证修改进入同一绘制帧。后续能力须另行设计，不将计时器或属性系统扩入本切片。
