# GOUI 路线

本页维护长期方向、阶段目标、优先级和支持边界，不按每个 PR 累积完成记录。
当前待办与未完成验收见 [Plan](Plan.md)，具体契约和长期任务阶段安排见既有专题文档。
维护者在规划、合入批次或阶段收尾时集中更新；历史变更与验证通过 PR 和 Git 历史查询。
公开能力与发布信息见 [README](../README.md) 和 [发布规范](Release.md)。

## 当前重点

1. **稳固输入与滚动体验。** 已接入桌面／移动触摸、组合变换、步进／精确滚动、
   平滑呈现及直接触摸惯性；下一步以实体设备验证手感、系统惯性、手势竞争和文字清晰度。
   系统提供惯性时直接使用，GOUI 仅对自己处理的原始拖动补充惯性。
2. **补齐移动应用闭环。** Surface、系统宿主、构建基座、默认 GPU 和基础 Settings
   已接入；继续原生 IME、安全区域、失败恢复及真实签名设备验证，按实际结果形成支持承诺。
   不承诺同一入口与 View 树自动适用于桌面和移动端。
3. **保持桌面正确性。** 优先修复真实应用中的输入、生命周期与绘制问题，完善
   多屏／DPI／窗口状态和外部应用互操作，不用扩大上层抽象代替原生契约核对。
4. **按确认设计做小步扩展。** WindowHandle／HeaderBar 分工、确定的分组生命周期、
   Linux arm64 适配按各自计划推进；每个切片可独立审查，不捆绑候选功能。

## v0.9.0 已确认目标

共享逻辑 DIP 与几何计算迁移为直接 `float64`，改善长文档、大列表及大坐标下的
小数输入、累计和相对定位精度。同步迁移相关公共 API，不引入 DIP／Scalar 数值
别名，不捆绑场景图、像素对齐策略或布局取整；原生 ABI 与 GPU 类型维持真实契约。

实施阶段、兼容性和验收条件见 [float64 DIP 迁移计划](HiDPI.md#float64-dip-v090)，
当前执行项见 [Plan](Plan.md)。

## 有设计的后续能力

### 移动平台与安全区域

移动端从系统宿主、生命周期和原生输入出发，共享 Widget、布局、绘制与 UI 协调内核。
原生 IME、长按和文本选择交互分主题设计；先验证平台事实，再接 GUI/UI。
安全区域由可选 WindowSafeArea 报告，ContentBox 按实际位置和所选边显式退让，
普通宿主与容器默认使用完整客户区，嵌套退让通过几何计算避免重复。
Android/iOS 默认优先 OpenGL ES，Software 保留显式选择和初始化失败降级。
移动字体／字号反映原生普通正文设置；应用主题与触摸友好默认值由上层决定。

见 [移动接口复核](PlanMobileAPI.md)、[移动平台](DesignMobilePlatform.md)、
[移动构建](DesignMobileBuild.md)、[安全区域与 ContentBox](DesignContentBox.md)和
[移动 Settings](DesignMobileSettings.md)。专题中的带日期阶段记录不代表当前仍未实现。

### WindowHandle 与 HeaderBar

将任意区域拖动职责交给轻量 WindowHandle；HeaderBar 保留窗口按钮避让和标题行约束，
改为默认透明、零 Padding，保留可覆盖的高度与居中并提供显式对齐。
不因侧栏拖动需求将全部容器变成标题栏，也不同时引入通用障碍布局。
见 [确认设计](DesignGUIWindowChrome.md#planned-windowhandle-and-headerbar-separation)。

### 确定的分组生命周期

CheckButtonGroup 通过最终销毁通知和显式解除关联清理业务关系；普通卸载与移交不等于
销毁。不依靠 GC 决定分组状态，见 [设计](DesignCheckButton.md#待实施确定的分组生命周期2026-11-05)。

<a id="future-linux-arm64"></a>

### Linux arm64

沿用 X11、Pango／Cairo 和现有绘制后端，不新增平台体系。pipe／poll 首个编译阻塞
已修正；仍需完整系统模拟中的 ABI、资源和桌面验收，再按结果更新支持说明。
实体 GPU、真实性能、Wayland 和 EGL／GLES 不捆绑首期适配，见 [专项计划](PlanLinuxArm64.md)。

<a id="future-submenu"></a>
<a id="future-menu-bar"></a>

### 菜单与系统呈现

级联子菜单、窗口内 MenuBar 与 macOS 系统菜单已实现，继续保持递归模型、父子宿主
资源归属及正常输入路径。应用菜单定制与默认项本地化沿用已实现的模型更新机制。
Linux 全局菜单、Windows HMENU 和移动导航不因桌面模型存在而自动进入支持范围。
见 [MenuBar](DesignMenuBar.md)和 [子菜单](DesignMenuSubmenu.md)。

<a id="future-popover-ime"></a>

### 原生 Popover IME

普通窗口 IME 和 CommitText 不替代 Popover 的原生预编辑、候选定位、提交与取消。
先复核上下文归属、真实退避位置、阴影占位、坐标尺度与隐藏后的恢复，再确定实现。
不沿用简单加 Position 偏移的旧配方，见 [IME 边界](DesignIME.md#51-跨宿主原生-popover-ime未实现)。

<a id="future-clipboard"></a>

### 剪贴板互操作

桌面已有纯文本、HTML 和私有 MIME，继续补齐原生位图与文件列表以及跨应用编辑。
PRIMARY、clipboard manager 退出交接、变更通知和延迟渲染按需求推进，不为统一形式
牺牲明确的结果契约。见 [Clipboard](Clipboard.md)。

## 待评估或需求触发

以下没有承诺 API、交付日期或版本，获得具体场景与证据后再进入 Plan。

<a id="future-input"></a>

### 输入与可访问性

触摸与多指组合变换已有基础实现；后续关注长按／选择手柄、Pen、相对位移／指针锁定、
自定义图片光标、输入用途／preedit 子句／reconversion、原生无障碍桥接与辅助工具。
触摸友好构造入口仅为设想：可以共享底层实现并调整默认参数，不先建设另一套控件体系。
语义快照与 dev 自动化不能替代操作系统无障碍接入，真实与模拟输入保持同一路径。
见 [触摸](DesignTouchInput.md)、[滚动阶段与边界](DesignScrolling.md#2-阶段与边界)、
[输入边界](InputTODO.md)、[触摸友好入口设想](DesignTouchWidgets.md)和 [IME](DesignIME.md)。

<a id="future-scroll"></a>

### 滚动模型与虚拟化

外部滚动条通过 ScrollClient／BindScroll／声明式 Target 关联，内置滚动条保留布局选项；
不为此重建滚动框架。列表、表格与树已支持按需加载；预估范围、占位、稀疏区间与统一
Requester 尚未选型，保留两种方案取舍。更复杂的同步滚动、视口锚定和模型通知按需求评估，
明确目标可见性、主动滚动、范围变化及锚点修正，见 [列表更新](DesignListUpdates.md)和
[共享模型历史评估](DesignScroll.md#独立滚动模型的历史评估)。

<a id="future-ui-popover"></a>

### 通用附着浮层

Tooltip、MenuButton、DropDown、上下文菜单及普通 Overlay 已有明确入口。
通用声明式 Popover 若有需求，应复核状态驱动显隐、anchor 归属、独立子树协调、
关闭回写及资源释放，复用现有容器、局部 ID 与 Root 生命周期；不增加第二套
Key／UpdateOverlays 体系。见 [UI 设计](DesignUI.md#4-附着浮层声明)。

<a id="future-clipping"></a>

### 裁剪与覆盖

ClearPath 是破坏性擦除，不能代替保留下层内容的圆角／路径裁剪。后续按真实场景设计
结构裁剪、状态恢复与分组抗锯齿，不预建多个专用 Painter 接口。
Direct2D 旧 FillPath 的偶奇规则与其他后端的非零绕数仍需单独统一设计和回归。
见 [裁剪](DesignGraphicsClipping.md)和 [颜色契约](DesignGraphicsColor.md)。

<a id="future-layout"></a>

### 布局与文字

保持 Measure／Arrange、有限约束、自然尺寸和明确所有权。Grid／FormLayout、
文字容量建议宽度与更复杂布局按真实跨行列需求评估，不把 LinearBox 扩成 FlexBox。
富文本基础已有 TextFormat／TextLayout；RichTextView、复杂文档模型、行距、上／下标、
OpenType features 与竖排按应用需求推进，不扩大现有编辑器承诺。
见 [布局](DesignLayout.md)和 [排版边界](DesignTypography.md#12-后续能力边界)。

<a id="future-style"></a>

### 样式与主题

Basic／Modern、Part／State 和显式数值动画保持职责独立。隐式样式动画需先确定失效、
快照和生命周期，不每帧替换全局样式表。多 StyleName、selector 等仍是评估方向，
不恢复 CSS、隐式继承或局部样式树。见 [样式设计](DesignStyle.md#deferred-evaluation-not-a-committed-api)。

<a id="future-settings-environment"></a>
<a id="future-settings-hidpi"></a>

### 系统设置与动态 HiDPI

Settings 可表达稳定或动态的系统事实；版本、桌面环境、设备方向与网络状态按消费者
需求逐项定义，不重复 runtime.GOOS 或另建无消费者的 SystemInfo。
GUI 当前仍用应用 Timer 轮询；原生通知、X11 动态 scale／混合 DPI 分别评估，
实现时共同核对 SizeEvent、绘制目标、输入与坐标转换。
见 [运行环境取舍](Settings.md#runtime-environment)、[Settings](Settings.md)和 [HiDPI](HiDPI.md)。

<a id="future-performance"></a>

### 帧调度与性能

平台按需帧机会已经接入；真实高刷、VRR、跨屏和系统动态刷新率仍需设备验收。
CPU 帧诊断不等于 GPU 计时或显示刷新率，不能据此推断动画最终呈现。
后续按同环境、后端和规模对照排版预算、缓存淘汰、高频 UI 更新、局部重绘、合批与
资源复用；不共享可变排版状态，不以缺乏基准的估计驱动重构。
见 [动画](DesignAnimation.md)、[诊断](DesignDiagnostics.md)、[绘制](DesignPaint.md)和
[Demo 优化取舍](DemoFrameworkNotes.md#10-高频-ui-绑定优化记录暂缓实施)。

<a id="future-scene-graph"></a>

### 即时绘制与场景图

当前保留即时 Painter，优先应用功能与绘制正确性。场景图和独立合成体系不属于当前
目标；后续可评估共同几何语义、对齐时机、绘制记录与跨帧复用，须对照质量、性能及
资源生命周期，不预设改变 Widget／UI。见 [绘制方向](DesignWidgetPainter.md#immediate-rendering-direction)。

<a id="future-system-integration"></a>

### 平台与系统集成

托盘／运行期本地通知、Wayland、更丰富 owner／transient 策略、Docking、高级控件与
安装格式按实际需求推进。保持原生结果、小接口及应用生命周期；不把 SkipTaskbar
当成 Popup，不以旧托盘气泡代替现代通知，也不强制额外 Windows SDK runtime。
跨平台签名／公证与移动构建沿用已实现工具，真实签名材料、设备安装和再分发审核
分别验收。通用提权、PTY／helper 控制交给应用或独立库，不纳入当前框架。

<a id="withdrawn-proposals"></a>

## 已撤销的方案

不恢复 ClientSize／PrepareLayout、独立 ClientPosition、HasListeners 输入门槛、
通用 WindowBehavior／Restore／FrameMetrics、自由布局 WindowControls、菜单／DropDown
默认迁移 Overlay、指定窗口输入区域／鼠标穿透、系统 PopupCornerRadius 查询、
窗口专用 Painter 遮罩、旧 PointerCaptureController 或附着浮层 Key／UpdateOverlays。
既有文档中的历史草案不构成实现授权，需求变化时重新讨论。
