# SafeArea 与 ContentBox

ContentBox 将正文放在可用区域内。GUI 合并同一原生窗口的系统安全区域与输入面板
边缘遮挡。ContentBox 根据自己的实际分配位置和 InsetEdges 选择需要退让的边。
普通宿主和容器默认不退让，完整客户区仍用于根布局和绘制。

## 分层与范围

| 层 | 职责 |
| --- | --- |
| platform/common | 可选 WindowSafeArea 和 WindowInputPanel 查询，保留原生错误与线程亲和 |
| platform/events | SafeAreaEvent 和 InputPanelEvent 失效通知，沿用 Window 的 EventHandler |
| Android/iOS | 原生建议区域、单位换算、观察变化、宿主身份和资源有效期 |
| gui | 内部宿主观察、失败策略、ContentBox 单子容器、布局与语义 |
| ui | ContentBoxView，复用 Bin 协调和通用 View 属性 |

基础 platform.Window 和 platform.Surface 保持不变。ContentBox 无需了解屏幕打孔、
刘海、胶囊或输入面板的来源。需要独立处理面板的应用可以使用
[`Surface.InputPanel()`](DesignIME.md#34-输入面板) 查询和订阅面板状态。
Android 和 iOS 接入原生能力，普通桌面后端无需实现查询桩。

## 平台查询与事件

```go
type WindowSafeArea interface {
    Window
    SafeArea() (geometry.Rectangle, error)
}
```

接口属于同一 Window，无独立工厂、资源寿命或事件流。是否提供能力由宿主决定，
当前无需退让的支持宿主仍保留能力，以便后续原生状态变化。

返回最新有效原生观察，坐标为客户区左上角起的 DIP，包含应用缩放覆盖。数值有限、
尺寸非负、区域位于客户区内。完整区域表示当前没有受限边缘；零尺寸区域也是有效
结果。缺少观察、宿主断开和销毁返回 ErrUnavailable；不支持的设施返回 ErrUnsupported；
其他原生失败保留。查询不驱动布局、泵事件或等待请求完成，不限制绘制。

SafeArea 与 WorkAreaAt 分工独立：前者描述客户区内部建议区域，后者用于桌面窗口
摆放。平台不把失败转换为成功返回完整区域。

```go
type SafeAreaEvent struct{}
```

事件表示安全区域观察可能变化，接收者重新查询当前结果。后端先更新观察再通知，
通知可以合并，不用于回放历史值。独立变化不能依赖尺寸变化来唤醒界面；首次接入
必须主动查询。尺寸和缩放改变坐标基准时，消费者也应在既有 SizeEvent 后刷新。

通知在所属线程通过原有处理器交付，不成为用户输入，不因此清除焦点、取消手势
或重建绘制目标。SafeAreaEvent 追加到事件枚举，保留已有事件编号。

## GUI 宿主观察

每次布局遍历入口对每种可用能力各查询一次，全部 ContentBox 共享本次结果。
SafeAreaEvent 和 InputPanelEvent 请求下一帧布局。各容器无需独立订阅或轮询。

系统安全区域和输入面板的 Insets 使用同一客户区 DIP 坐标。GUI 将两个可用区域
取交集，同侧遮挡只取较大的值。系统已经缩小客户区的部分由原生后端扣除。
例如窗口高 800 DIP，系统底部安全距离 34 DIP，停靠键盘占用底部 336 DIP，
正文底边为 464 DIP。收起后底边恢复到 766 DIP。浮动面板仅遮挡局部时，正文
保持原有尺寸，滚动容器在可达范围内尝试显露编辑位置。

下面的失败处理独立应用于每个来源。一个来源失效时保留另一来源的有效约束。

| 情况 | GUI 排列策略 |
| --- | --- |
| 没有可选能力、未挂载 | 不增加退让 |
| 有有效区域 | 根据实际位置和选边计算 |
| 有效零尺寸区域 | 保留位置，按所选边计算；选四边时相应轴的可用长度为零 |
| 查询失败或非法区域 | 本次不增加退让，清除旧观察有效性 |

失败期间不保证安全退让。该策略由 GUI 承担，平台查询保留错误。源对象、客户区尺寸
或控件宿主在查询回调中改变时，不把旧结果写回或继续排列旧子树。布局期间的新
失效保留到后续布局，不清除重入产生的请求。

Activity/Scene/View 的身份与绘制目标分开。旧宿主回调不得修改新宿主；仅 GPU
目标替换不代表建议区域必然变化。恢复后根据当前宿主重新观察。

Popover 拥有独立 Root 与原生 Popup，本期 ContentBox 在其中不增加退让；不通过
Widget.Surface 借用 owner Window 的客户坐标。普通 Overlay 仍按实际 Root 布局。

## ContentBox API 与默认值

```go
type InsetEdges uint8

const InsetNone InsetEdges = 0

const (
    InsetLeft InsetEdges = 1 << iota
    InsetTop
    InsetRight
    InsetBottom
    InsetAll = InsetLeft | InsetTop | InsetRight | InsetBottom
)

func NewContentBox() *ContentBox
func (*ContentBox) Child() Widget
func (*ContentBox) SetChild(Widget)
func (*ContentBox) InsetEdges() InsetEdges
func (*ContentBox) SetInsetEdges(InsetEdges)
```

ContentBox 实现现有 Bin。构造函数将配置写为 InsetAll，零值 InsetNone 关闭额外
退让。setter 去除未知位，实际变化才请求布局；getter 返回存储值。左右为物理边，
不随文字方向变化。类型仅属于 GUI，由 UI 别名导出，不提前放入 core。

没有默认焦点、输入控制器或交互信号。采用普通 Widget 布局权重：根节点填满宿主，
线性布局中的剩余空间按需显式配置 MainWeight(1)。

## 几何规则

R=(rx,ry,w,h) 为 ContentBox 本轮实际分配矩形，S 为同一 Root 坐标中合并后的可用区域。
先取局部完整矩形 x0=0、y0=0、x1=w、y1=h，仅处理选中边：

```text
Left:   x0 = clamp(S.left   - rx, 0, w)
Top:    y0 = clamp(S.top    - ry, 0, h)
Right:  x1 = clamp(S.right  - rx, 0, w)
Bottom: y1 = clamp(S.bottom - ry, 0, h)

childRect = (x0, y0, x1-x0, y1-y0)
```

选四边时等价于非空交集 R∩S。完全不相交时，在自身边界保留位置并收缩为零长度，
避免现有 Rectangle.Intersect 返回零矩形后丢失位置。没有有效观察时使用完整局部 R。

对于同一 S，先选 A、再在实际子区域选 B，等价于原区域选择 A|B。同组选边重复
应用幂等；兄弟容器各自计算；普通 Padding 已经完成的位移也自然参与。无需祖先
消费标记、剩余 Insets、全局扣减或平台/设备判断。

例如客户区 360×800，建议区域为 (0,24,360,742)：

| 实际区域 | 选边 | 子控件局部区域 |
| --- | --- | --- |
| (0,0,360,800) | Top | (0,24,360,776) |
| (0,0,360,800) | Bottom | (0,0,360,766) |
| (0,0,360,800) | All | (0,24,360,742) |
| (20,10,300,100) | All | (0,14,300,86) |
| (20,80,300,100) | All | (0,0,300,100) |
| (0,780,360,20) | All | (0,0,360,0) |

## Measure、Arrange、绘制与语义

Measure 报告子内容自然尺寸，遵循父约束和自身尺寸配置，不读取上一帧位置，不把
猜测的退让加入期望尺寸，不透传依赖最终垂直位置的文本基线。

Arrange 先保存自己的分配矩形，累加当前祖先位置得到 Root 局部坐标，计算子区域，
按最终区域重新测量并排列子控件。回调返回后检查控件生命、父子归属和 Root。
不反向扩大父布局，不为退让启动反复布局求解。

因此 ContentBox 适用于页面或已分配的布局区域；放在按自然高度分配的行中，不会
自动把退让补进行高。通常把页面布局放进 ContentBox，再由内部布局安排自然行高。
推荐 ContentBox(ScrollView(content))，先安排视口。放入滚动内容时，滚动后的真实
位置会改变内部排列；不引入隐藏的滚动边界例外。

自身 Rect 保持完整，默认透明，通过自己的 StyleName 和 content-box 默认名绘制
通用装饰，不向子控件传递样式。声明 ClipChildren，将后代限制在实际分配的
内容区域内。自身 Paint 仍覆盖完整分配。
绘制 Transform 不参与布局退让，输入和 Snapshot 使用实际排列矩形。

Snapshot 的 Role 为 RoleBox，自身 Bounds 保持完整，子树反映真实位置，不添加
交互动作或消费状态。零面积不通过修改 Visible 伪装隐藏，也不主动改变逻辑焦点。

## 声明式封装

```go
ui.ContentBox(content).InsetEdges(ui.InsetLeft | ui.InsetRight | ui.InsetBottom)
```

ContentBoxView 复用 ViewBase 与 UpdateChild。optional.Optional 区分未设置和显式
InsetNone；省略配置恢复 InsetAll。GUI 负责全部几何、生命周期和状态，不在 Root/
BuildContext 增加控件特例，也不在 Build 期间读取原生区域。

## 原生接入与支持条件

Android 的 GOUIActivity 请求 SurfaceView 铺满系统分配给应用的窗口，包括分屏
窗口中系统栏下方的区域。Activity 保留系统栏的可见性和正常的 Insets 分发。
根背景和自绘内容可以延伸到窗口边缘，ContentBox 依据实际收到的安全区域安排正文。
系统图标、导航栏对比度遮罩和设备限定的不可绘制区域仍由系统控制。

API30 起关闭窗口装饰对内容的自动避让，同时显式请求在状态栏和导航栏下布局。
Android 15 分屏时，仅关闭自动避让仍可能让原生内容容器先扣除系统栏高度。
API35 起额外请求透明标题栏。对于屏幕开孔，API29 请求短边布局，
API30 起请求所有边缘布局。应用不应将关键操作放在开孔或系统控件下方。

Android API30+ 使用当前可见 systemBars/displayCutout Insets，并按适用条件合并
waterfall Insets。同侧取最大值，不相加。从 DecorView 尺寸和根窗口 Insets 得到安全矩形，
减去 SurfaceView 在窗口中的原点，裁到当前绘制客户区，再转换为 DIP；不使用屏幕尺寸猜测。

API29 对照 AndroidX 的兼容契约，使用当前 system-window Insets、root stable
Insets、系统 UI 标志和 DisplayCutout。底部 system-window Insets 可能混入 IME，
需要按稳定底部约束分离；这是兼容推导，不能等同于 API30 的类型化原生查询。

本机制不额外合并 IME 或系统手势保留区；原生实际调整客户区尺寸时仍反映该事实。
GOUIView 在 onApplyWindowInsets 和位置、尺寸变化时通知 Go，保留默认 Insets 处理。
GOUI 只合并当前 Activity 的观察，按实际 SurfaceView 局部坐标交付，避免重复避让。
Java 源码保存在 Go 字符串，维护者生成合并 Dex，消费者不增加 Java/NDK 要求。

iOS 使用实际内容 UIView 的 safeAreaLayoutGuide.layoutFrame，减去 bounds.origin，
接入 safeAreaInsetsDidChange 与 viewDidLayoutSubviews。按现有 backing scale 和
应用缩放覆盖换算到客户区 DIP。Scene、View 或有效布局不存在时报告不可用；仅
安全区域变化不重建 CAEAGLLayer 或 drawable。

原生触点在进入共享触点跟踪前也换算到同一客户区 DIP；应用覆盖缩放时，不继续
使用系统逻辑坐标。正常 DispatchEvent 接收的模拟输入已经是客户区 DIP，不重复换算。

## 参考与验证边界

- Qt Quick 6.9 [SafeArea](https://doc.qt.io/archives/qt-6.9/qml-qtquick-safearea.html)，
  [6.9.3 几何映射源码](https://github.com/qt/qtdeclarative/blob/v6.9.3/src/quick/items/qquicksafearea.cpp#L204)：
  采用相对当前位置的计算与背景/内容分离；不复制附加间距传播或 Flickable 特例。
- [KMP 平台差异说明](https://kotlinlang.org/docs/multiplatform/compose-platform-specifics.html)
  和 [Android Insets 布局说明](https://developer.android.com/develop/ui/compose/system/insets-ui)：
  参考平台适配和嵌套处理，GOUI 用几何幂等而非消费状态。
- [Avalonia 11.3.0 IInsetsManager](https://github.com/AvaloniaUI/Avalonia/blob/11.3.0/src/Avalonia.Controls/Platform/IInsetsManager.cs)：
  参考独立的区域观察与变化；GOUI 使用可选窗口能力和已有事件流。
- [Android 官方 edge-to-edge](https://developer.android.com/develop/ui/views/layout/edge-to-edge)，
  [AOSP Android15 NativeActivity](https://github.com/aosp-mirror/platform_frameworks_base/blob/android-15.0.0_r1/core/java/android/app/NativeActivity.java#L301)，
  [AndroidX 3ef53cd 兼容源码](https://github.com/androidx/androidx/blob/3ef53cd46760e09aa6ee2b7e94f06179ba36730f/core/core/src/main/java/androidx/core/view/WindowInsetsCompat.java#L1092)：
  区分绘制与摆放、内容 View 回调、类型化查询和旧版兼容推导。
- UIKit [布局区域](https://developer.apple.com/documentation/uikit/uiview/safearealayoutguide)、
  [变化回调](https://developer.apple.com/documentation/uikit/uiview/safeareainsetsdidchange())，
  SwiftUI [背景建议](https://developer.apple.com/documentation/swiftui/adding-a-background-to-your-view)：
  采用原生 View 几何和背景分离，默认退让策略由 GOUI 的显式容器决定。

官方文档与指定源码用于设计依据，不代表 GOUI 原生运行通过。包内测试覆盖全部
选边、混合嵌套、普通 Padding、兄弟容器、不可用/空区域、重入、输入、语义与
Software 内部像素。独立程序见 tests/window/platform/safe_area 和
tests/window/gui/content_box；以报告中的实际条件推进操作，不依赖 DevServer。
模拟器结果不扩展为真机、所有系统版本、自由窗口模式或任意原生嵌入宿主承诺。
