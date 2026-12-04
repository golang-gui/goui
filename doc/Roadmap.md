# GOUI 实用化与未来路线

## Windows 11 集成窗口边框绘制（2026-12-04）

Integrated 保留 WS_CAPTION 以防默认非客户区重绘覆盖客户区顶部，标题栏高度仍由
WM_NCCALCSIZE 移除；系统边框、阴影和 GUI 自绘按钮沿用现有职责。原生像素回归、
本机三后端与 Direct2D 动画越界拖动、Snap／窗口控制通过；全量测试的既有失败
及未验收平台见
[Plan](Plan.md#windows-11-integrated-顶部边框覆盖2026-12-04)。

## 滚动输入与运动行为（2026-12-03）

A／B 已实现：原生步进／DIP 与可选阶段分开表达，X11 接入连续滚动轴，
逻辑偏移、Reveal、虚拟化和滚动绑定保留小数。物理连续设备仍待验收。
C／D已实现：SmoothWheel默认关闭，TouchInertia默认开启，TableView同步暴露；
ui薄封装恢复各自默认值。原生采样时间支持直接触摸释放估速，运动复用按需帧调度，
不伪造输入、不叠加系统惯性。Windows精确触控板新增DirectManipulation原生阶段，
GUI保持接收对象；共同设备像素位移保留静态清晰度和小数逻辑几何。Software性能与
物理连续设备手感仍单独验收。
设计与阶段边界见 [DesignScrolling](DesignScrolling.md)，进度见 [Plan](Plan.md#滚动输入与位置精度2026-12-03)。

## 触摸友好控件预设设想（2026-12-03）

记录候选 touch 构造入口：复用 gui／widgets 实现，显式提供适合触摸的默认几何
与能力组合，同时保持键鼠可用、主题独立。当前仅为待评估设想，包路径、控件范围、
默认值及移动可用性验收标准未定；未创建包或修改 API，不作为滚动运动的前置条件。
讨论记录见 [DesignTouchWidgets](DesignTouchWidgets.md)。

## 平台按需帧调度（2026-12-02）

RequestPaint 保留为唯一绘制请求入口，GUI 不再固定限频到 60 Hz。
macOS 14+／iOS 采用按需 DisplayLink，Android API29+ 采用 Choreographer；
Windows／X11 依据窗口所在显示模式兼容调度，不承诺已具备合成器同步或 VRR。
拖拽自动滚动跟随 Root 帧，普通 Timer 和声明式更新机制保持原有职责。
支持边界、原生偏好与真实高刷待验收项见 [设计](DesignAnimation.md#平台帧机会与刷新率2026-12-02)
及 [Plan](Plan.md#平台按需帧调度2026-12-02)。

## 下一版本：WindowHandle 与 HeaderBar 分工（2026-11-26）

计划新增轻量 WindowHandle，供任意内容区域复用窗口拖动；HeaderBar 保留标题行
与窗口按钮协作，默认透明、零 Padding，保留居中和可覆盖的 40 DIP 最小高度，
补充显式内容对齐。两者复用 Chrome 命中与交互，不建立第二套移动机制。
本项尚未实现，整体安排在 v0.8.2 之后。契约及验证要求见
[设计](DesignGUIWindowChrome.md#planned-windowhandle-and-headerbar-separation)，
任务进度见 [Plan](Plan.md#windowhandle-headerbar-next)。

## v0.8.2 已发布（2026-11-28）

Demo 更新为 0.8.2 / build 1，在现有九页中展示自适应菜单栏、级联菜单、命令勾选、
外部滚动条关联及扩展名过滤。双语 README 与 [ReleaseV082](ReleaseV082.md) 更新
能力和迁移说明，现有截图保留，公开下载更新至 v0.8.2。三平台正式附件来自同一
冻结 main 提交，macOS 已签名、公证与装订；最终程序交互、Draft／公开下载校验及
Go 1.24.13 独立消费验证已完成。发布来源、既有命令例外与未验收组合见
[Plan](Plan.md#v082-release) 和 Release 的 BUILD-INFO.md；不扩大正式支持范围。

原尺寸图片的起点对齐已统一放在三后端绘制实现中，Icon／Image 的 API 保持；
原尺寸平移按物理像素步进，缩放和其他用户变换继续使用原坐标及线性采样。
契约见 [图片绘制](DesignGraphicsColor.md#原尺寸图片的设备像素对齐2026-11-26)。

## v0.8.1 已发布（2026-11-20）

以修复版本交付共享弹层与全屏、滚动顺序、分隔条输入、键盘焦点及绘制质量修正。
Demo更新为0.8.1 / build 1，补充必要的修复相关布局入口；双语README和
[ReleaseV081](ReleaseV081.md)说明公共接口迁移。三平台正式附件来自同一冻结提交，
全仓、相关race／vet、最终程序交互、macOS签名公证、Draft及公开下载校验、
Go1.24.13独立消费验证已完成，README下载入口同步。既有构建例外与未验收组合见
[Plan](Plan.md#v081-正式发布2026-11-20)及Release的BUILD-INFO.md，不扩大发布目标。

## 窗口保活参与（2026-11-22）

WindowOptions.NoKeepRunning 与 ui.Window.NoKeepRunning(bool) 允许窗口不阻止应用
自动退出，默认行为不变。窗口仍归应用管理，退出时由 GUI 兜底清理；UI 复用创建期选项
和窗口身份校验。
设计见 [DesignApp](DesignApp.md#35-窗口保活与退出清理2026-11-22)，
验证范围见 Plan。

## 内外滚动条与布局配置（2026-11-22，Target 与外部控制完成）

ScrollView 内置条已逐轴提供 HScrollBarOptions / VScrollBarOptions，区分条厚、
滑块厚度、额外间距及 Auto/Always/Hidden。默认轨道和滑块都为8 DIP、间距0，延续既有外观；
首批覆盖 TableView 与两层 UI 入口。表格按 ScrollGeometry 的真实槽位适配紧包围、
表头接缝与交汇角，保留手动列宽和基础宽度，不再猜测固定厚度。
交汇角通过独立corner Part装饰：普通滚动容器默认透明，TableView主题显式保留轨道底色。
ScrollClient／BindScroll 支持非 Widget 控制端；PageSize 与轨道长度独立，
TableView 薄转发绑定。声明式 ScrollBar(axis, id) 使用协调层持久引用，覆盖目标
缺失／局部替换、Root 隔离及移交；宿主不登记组成员，不引入独立滚动模型。
外部对象不归宿主布局／销毁，不进入表格包络。TabBar(id) 复用同一机制；
Group 保留显式声明及成员默认来源，CommandScope 表达默认与局部命令范围。
完整设计见 [DesignScrollBars](DesignScrollBars.md)，进度与验证范围见
[Plan](Plan.md#targetgroup-与-scope2026-11-22)。

## Popover 与 SharedPopover 收敛（2026-11-17）

以普通 Popover 作为唯一实际弹层 Root，Surface 共享槽缓存普通实例，SharedPopover 只
协调抢占和客户端隔离。SetAnchor 结束旧显示；普通实例同 Surface 复用、跨 Surface 重建，
共享客户端跨窗改用目标缓存。锚点卸载只关闭，Surface 最终清理隐藏资源。普通与缓存
实例共用显示几何和首帧流程，原生后端不承载共享策略。当前设计与验收见
[DesignSharedPopover](DesignSharedPopover.md)／[Plan](Plan.md)。


## SharedPopover 与实际共享 GUI 宿主（2026-11-16）

NewSharedPopover 返回可复用的独立客户端，Surface 唯一宿主统一布局、事件、焦点、帧及
原生资源。Hide 保留一份挂载内容，换内容才卸载；旧客户端和当次显示目标均不能操作
后来的内容。GLX 帧外资源使用固定 pbuffer，避免提前绑定待缩放窗口；DirectComposition
在显示前使旧呈现失效，新帧完成后重新挂接，避免慢绘制暴露上次内容。
设计见 [DesignSharedPopover](DesignSharedPopover.md)，14 组原生验证与环境缺口见 [Plan](Plan.md)。


## 共享浮层的几何与首帧修正（2026-11-16）

共享 Popover 在显示前以原生实际尺寸完成布局和定位，移动改变 backing scale 时重新
定尺；提交可见性与输入归属后同步派发本次首帧。平台 Popup 增加 ClientSize／Repaint，
X11 隔离旧 ConfigureNotify，Windows 使用 WM_PAINT 上下文，macOS 完成 window／
view／backing layer 的原生显示流程。普通输入、快照和窗口级共享资源归属保持同一路径。
Windows Popup 同时统一 owner-DIP 尺寸／输入，避免 WM_DPICHANGED 建议矩形覆盖显式几何。
当前设计见 [SharedPopover](DesignSharedPopover.md)，各平台验证及缺口见
[Plan](Plan.md#共享浮层的几何与首帧修正2026-11-16)。

## v0.8.0 已发布（2026-11-15）

Demo 0.8.0 / build 1 的 Windows amd64、Linux amd64/X11 与公证后的 macOS arm64
附件已从同一冻结 main 提交发布，双语 README 下载入口更新。全仓、race／vet、
最终程序原生操作、Draft／公开下载与 Go1.24.13 独立消费验证完成，已知构建例外和
未验收组合见 [ReleaseV080](ReleaseV080.md)／[Plan](Plan.md)。移动端完整交付与
Linux ARM64 原生桌面仍按专项计划推进，不扩大本版本分发承诺。

## v0.8.0 发布准备（2026-11-15）

Demo 更新为 0.8.0 / build 1，展示表格五种边框与列收缩、树行局部外观和连续选区、
三击选行与整行拖选；基础页 ListRow 保留原位置。双语 README、体积数据和迁移
说明同步更新。准备分支的隔离全仓、相关 race／vet、三平台构建与原生场景结果见
[Plan](Plan.md)，后续步骤见 [ReleaseV080](ReleaseV080.md)。维护者合入 main 后
再冻结候选、重建正式附件、签名公证和发布；公开下载仍为 v0.7.0。

## 控制器类型化输入与即时连续按下（2026-11-14）

Click 的真实按下、抬起和完成回调统一携带 ClickInfo，按下立即报告连续次数；
取消原因与按压外观状态独立。Motion／Drag／Wheel／ContextMenu 及 UI 菜单回调
同步使用类型化信息，控件内位置均为局部 DIP。现有控件与例程完成迁移，Button
和 UI OnClick 业务信号不变；文本编辑保留独立选择控制器与三击整行拖选。
全仓隔离副本、相关 race／vet 及 Linux／Windows／macOS 原生输入流程通过，
原工作区既有未跟踪旧测试仍阻塞全仓。具体结果与限制见 [Plan](Plan.md)，
契约与迁移见 [DesignInputCallbacks](DesignInputCallbacks.md)。
平台事件时间戳、通用手势扩展与移动触摸继续独立设计，不由本轮接口调整承诺。

## 窗口内置浮层共享宿主（2026-11-14）

菜单、DropDown 与 Tooltip 最初通过 NewTransientPopover 共用同窗的一套原生 Popup 和
Painter，关闭、控件切换及卸载均归还资源，窗口销毁统一释放。普通用户 Popover 继续
独立；Tooltip 不抢占菜单／列表。四组 Linux Software／OpenGL、Windows Direct2D、
macOS OpenGL 原生真实输入均完成 40 次身份与创建次数验证。完整契约见
[Popup](DesignSharedPopover.md)，验证与范围见 [Plan](Plan.md)。
级联现已按每个呈现宿主一级共享子槽扩展，不把窗口共享宿主扩成应用级池或模态栈。

## 原生拖拽预览失败降级（2026-11-14）

X11、Windows及macOS将有效预览的原生创建失败作为视觉降级，继续同一次拖放；
非法参数及数据／原生会话错误仍上报。Windows隔离helper的部分写入，macOS支持
全无图像源项；不新增公开重试API。三平台已执行故障注入与真实输入验证，具体范围见
[拖放设计](DesignDragAndDrop.md#41-预览失败与操作结果2026-11-14)和[Plan](Plan.md#原生拖拽预览失败降级2026-11-14)。

## 树行连续选区与独立边框（2026-11-13）

TreeRow提供PreviousSelected／NextSelected，按展开后的完整逻辑顺序计算，包含
离屏邻居。连续选中背景保留外缘圆角，接合边界对齐设备像素；完整单行边框、
current与content继续独立绘制，复用RowStyle组合拖放反馈。声明式构建器及样式
回调沿既有绑定获得最新事实，语义仍按行表达。设计与实际验证范围见
[TreeView§7.1.2](DesignTreeView.md#712-连续选区与独立单行边框2026-11-13)及
[Plan](Plan.md#树行连续选区与独立边框2026-11-13)。

## 虚拟化树行的视口区域与横向内容（2026-11-13）

TreeView的背景、焦点、命中和语义行区域按视口分配，内部内容横向滚动；新增
RowInsets声明式／命令式入口，RowStyle的content装饰按内容坐标滚动并裁剪。
ListView提供可选行分配委托，普通列表仍保留每行自然宽度；自然测量缓存与
视口撑宽分开，调整视口时保留离屏宽度估计。TreeExpander保留无界约束，避免
深层撑满型子项产生虚假横向范围。设计与验证见
[TreeView§5.2.1](DesignTreeView.md#521-横向内容视口行区域与内缩2026-11-13)及
[Plan](Plan.md#虚拟化树行宽度与横向滚动2026-11-13)。

## X11运行期系统主题（2026-11-13）

Settings与光标共用平台原生XSETTINGS客户端，主题／字体不再依赖GtkSettings
启动缓存；强调色使用当前主题的局部GTK CSS Provider，不运行GTK/GLib事件循环。
GUI沿用两秒检查、单一Changed及声明式自动重建。启动DPI读取同一原生来源，
动态窗口缩放仍待评估。明暗互切、字体、颜色、源失效／重启及完整回归范围见
[Plan](Plan.md#x11运行期系统主题读取2026-11-13)。

## 虚拟化树拖拽源归属（2026-11-13）

正式明确稳定TreeView持有DragSource、Prepare解析节点ID的既有用法。回收行后会话
继续，真正卸载树时请求取消并等待原生收尾；声明式解绑不回调旧OnEnd。新增生命周期
回归与独立窗口用例，验证自动滚动复用、重建、取消和再次拖拽。实际范围与结果见
[Plan](Plan.md#虚拟化树拖拽源生命周期2026-11-13)。

## 树行声明式外观（2026-11-13）

TreeView支持RowStyle及content Part，装饰从展开槽之后、包含业务图标的位置开始；
RowContentDepth可覆盖排序目标深度，实际内容布局、整行选中和焦点范围保持原契约。
复用现有样式、虚拟化绑定及声明协调，不增加框架拖放状态。Linux／Windows窗口、
三平台包测试及全仓验证范围见[Plan](Plan.md#树行声明式外观与content装饰2026-11-13)。

## 文本编辑器三击选行（2026-11-13）

TextInput三击全选，TextView三击选逻辑行及现有LF；自动折行保持同一逻辑行。
支持整行双向拖选和越界自动滚动，复用共享编辑内核及Selection／Snapshot，
无新增公共API。40项新增回归、Linux／Windows窗口及原生包验证见
[Plan](Plan.md#textinputtextview三击选行2026-11-13)。

## 表头分隔线端点与样式切换（2026-11-13）

修正框外滚动槽处的表头线突出，以及OpenGL关闭分隔线后留下的局部细线。
有包围框时补齐窄列表头空白，无条时止于较近的紧包围边界；不新增API或主题色。
单元负对照、整线像素扫描及原生滚动／切换验证见
[Plan](Plan.md#表头分隔线端点与样式切换2026-11-13)。

## 表格边框与滚动槽组合（2026-11-13）

整体外框、内部网格、数据四边及包含滚动槽的紧包围轮廓独立使用Style Part。
保留当前Grid框外滚动条，也支持只画轮廓及框内滚动槽；条固定在视口末端，
斑马色只覆盖实际单元格。实现与验收范围见[Plan](Plan.md)。

## 表格滚动槽整合（2026-11-12）

TableView复用内部ScrollView／ScrollBar及已有frame/trough/thumb，统一所属
样式与表头空位衔接；整体外框、实际单元格边线保持独立，不引入新滚动控件或
主题机制。两种主题保留少量中性色，验证范围与结果见
[Plan](Plan.md#表格内部滚动槽与样式归属2026-11-12)。

## 表格手动调整与自动列宽（2026-11-12）

手动调整以实际边缘为起点，固定左侧、向右借还空间；松手和普通声明式重建保留
分配。自动收缩仍以基础Width／MinWidth为准，真正改变外部分配面积或列几何
配置后重新分配；无需Shrink或列宽模式枚举。Linux三组后端／缩放、Windows
原生窗口与隔离全仓已通过；macOS原生包测试通过，窗口按用户要求本轮跳过。
完整验收范围见
[Plan](Plan.md#表格手动列宽与自动分配2026-11-12)，交互契约及框架参考见
[TableView§7.2](DesignTableView.md#72-列宽拖动)。

## 合成能力 Settings 接入（2026-11-10）

Composited 已迁入三层 Settings，与不可变 Transparent 配置分开。平台实时查询，
GUI/UI 复用现有快照、检查、变化信号与自动更新，不增加独立通知或轮询设施。
透明创建仍检查原生即时事实；已有表面不自动重建。本机与 macOS 验收通过，
Windows 原生验收受远端安全策略阻塞。进度见
[Plan](Plan.md#合成能力-settings-接入2026-11-10)与[设计](DesignTransparency.md#合成能力同步查询2026-11-10)。

## 编辑光标空闲常亮（2026-11-10）

TextInput/TextView共用10秒空闲截止，停止500 ms闪烁计时器后保持常亮，减少静止
界面的周期重绘；窗口失焦仍保留常亮光标。编辑交互和重新激活恢复，布局/样式
维护不重启；无新增公开API、计时器或goroutine。桌面三个后端的指定1x/2x原生
自动检查及全仓隔离测试通过；实际范围和未验收项见
[文本编辑](DesignTextEditing.md#空闲光标常亮2026-11-10)。

## 表格连续编辑与列表增量更新（2026-11-10）

ListModel 保留原接口，可选精确范围通知让 ListView 保持未受影响行的挂载、索引和
尺寸缓存。TableView 利用已有 RowID 发布局部结构变化，末行输入追加空行不再卸载
原 TextInput；UI 沿用原有协调，不增加焦点补偿或新身份概念。真实删除与视口回收
仍正常结束编辑，复杂排序不承诺完整移动保留。设计与验证见
[DesignListUpdates](DesignListUpdates.md)和 [TableView 第19节](DesignTableView.md#19-增量行更新与连续编辑2026-11-10)。

## 桌面触摸与组合变换（2026-12-02）

Windows/X11 直接触摸、AppKit 直接触摸识别器和桌面原生手势入口已接入；
TransformEventController 与 ui.TransformGesture 统一平移、缩放和旋转。原生
采样集合、可选采样完成通知、显式多接触参与及整组认领复用既有分发和竞争。
实际平台边界和未验收硬件见 [Plan](Plan.md#桌面触摸与组合变换2026-12-02)，
公共契约见 [DesignTouchInput](DesignTouchInput.md#9-桌面触摸与组合变换2026-12-02)。

## 基础触摸与单接触手势（2026-12-02）

已接入 Android/iOS 原生触摸、逐 ID 路由、控制器接触隔离和取消；Click/Drag/Motion
回调暴露来源与 ID。ScrollView 内容滑动复用已有范围，按钮/文字与滚动竞争；
虚拟行回收保留获胜祖先，Switch 分方向，TabBar 手指滚动不启动原生重排。
鼠标即时输入及现有阈值语义保持。设计见 [DesignTouchInput](DesignTouchInput.md)，
实际验证与未验收项见 [Plan](Plan.md#基础触摸与单接触手势2026-12-02)。
原生 IME、安全区域、移动弹窗、长按、惯性和笔仍按独立专题推进；联合多指
变换由上述桌面触摸扩展补齐。
以下 2026-11-09 项目保留为历史阶段记录，不再表示需要等待触摸设计开始。

## 当前优先：稳固移动平台（2026-11-09）

先复核 Android/iOS 已有绑定、原生线程、系统宿主、绘制目标和资源生命周期，
再用 platform-only 例程接入、验证原生触摸。以上验收后继续 GUI 手势和控件适配；
暂不继续扩展上层行为。已完成的 GUI/UI Surface 保留，已有合成输入结果仍按原范围
记录，不能代替原生输入可用性的证明。

Android 首批已整理 NDK/EGL/Bitmap/JNI 绑定与 eventfd 唤醒，完成独立 X11、
Android JNI/EGL 常用参数及 Software/GLES 生命周期回归。API30 模拟器的全 NULL
EGL 数量查询仍挂起，保留失败验收，不把本批视为 P0 全部完成；详见
[首批结果](PlanMobileAPI.md#8-android-绑定稳固首批2026-11-09)。

iOS 已整理 UIKit 类型化协议桥接、应用入口、Scene 窗口与图像提交职责；
保留原生主线程、后台 GPU 屏障及目标代次。Simulator 的 Software/GLES 绑定、
可重入销毁与前后台验收通过，真机及 Scene 实际断开重连仍待验证；范围见
[iOS 整理计划](PlanMobileAPI.md#9-ios-uikit-绑定与实现整理2026-11-09)。

Android 已按现有平台规范整理绑定、应用/事件/输入/窗口和像素呈现，完成 SDK
异常恢复、重入销毁、Layout 隔离及 EGL 创建失败回滚验收；当前验收为 API30
ARM64 模拟器，仍保留全 NULL 查询和解绑失败等缺口，见
[Android 整理结果](PlanMobileAPI.md#10-android-组织与生命周期整理2026-11-09)。

Android Typography 已完成 SDK/JNI、字体与批量布局、Go 栅格资源/Dex 三批整理，
Context 释放后已有 Layout 的字体设施仍有效，Java 保留原生批量工作。API30 ARM64
模拟器的独立参考、CheckJNI、Software/GLES 生命周期与组件混版错误验收通过；
真机、更多版本和 WrapChar 不在本次完成范围，见
[Typography 整理](PlanMobileAPI.md#11-android-typography-三批整理2026-11-09已完成)。

触摸沿用既有 PointerEvent 扩展和 GTK4 Gesture 风格，统一 PointerType 命名，
复用现有竞争协议；实施顺序和进入上层条件见
[平台稳固计划](PlanMobileAPI.md#7-平台实现稳固优先2026-11-09)与
[触摸设计](DesignTouchInput.md)。IME、Popup、SafeArea 等按独立专题推进，
不把所有尚未支持的系统能力变成平台稳固的前置。

通用 EGL/OpenGL ES 接入保留为[独立设计](DesignEGLGLES.md)，暂缓实现。
以系统与可选外部实现共用的绘制边界为目标，ANGLE 仅是可选用途；不改变现有默认
后端，不将桌面 GLES、绑定迁移或外部库分发扩为当前移动平台稳固的前置。

## Widget 焦点准入与指针聚焦（2026-11-09）

CanContainFocus 控制自身与实际 Widget 子树，FocusOnPointer 只控制自身的指针
默认聚焦；都默认 true。关闭指针聚焦仍允许 Tab 与显式聚焦，关闭子树准入才
排除整组。鼠标操作保持可用，不引入禁用样式或平台焦点 API。GUI/UI、弹层锚点和 Snapshot 已接入；查找栏例程覆盖焦点、
选区、局部更新及重建。独立 X11 两后端 1x/2x 与远端 Windows/macOS 已验收，
真实 IME/移动端等缺口见 [Plan](Plan.md#widget-焦点准入与指针聚焦2026-11-09)，
契约及完整验证范围见 [焦点设计](DesignKeyboardNavigation.md#9-焦点准入与指针聚焦2026-11-09已实现)。
本项不改变上方移动平台稳固的优先级。

## Root 布局后绘制准备（2026-11-09）

Root 增加 ConnectBeforePaint，在本帧布局及窗口装饰分配后、Painter.Begin 前
准备派生绘制数据，Window/Surface/Popover 共用入口。保持显式 RequestPaint、
后续帧失效和正常信号生命周期，不增加 Widget 钩子或另一套调度。
隔离全仓测试、独立 X11 两后端 1x/2x、受影响桌面目标与移动正式构建已通过；
原生运行与构建的边界见 [Plan](Plan.md#root-布局后绘制准备2026-11-09)，
契约见 [Widget Painter](DesignWidgetPainter.md#布局后绘制准备2026-11-09)。
移动平台稳固仍按上方优先级推进，通用 EGL/GLES 继续暂缓。

## DropDown 弹窗内容宽度（2026-11-09）

默认弹窗至少为控件宽度，并按首次有限视口的实测内容扩宽；widgets/UI 增加
PopupMinWidth / PopupMaxWidth。控件自身测量保持独立，普通滚动和悬停不持续
改变宽度，工作区与用户上限不足时仍允许水平滚动。不新增通用 Popover 选项或
ListView API，不扫描全部模型；大字号、短列表和滚动条占位的契约与验收边界见
[DesignDropDown](DesignDropDown.md)，分项进度见
[Plan](Plan.md#dropdown-弹窗内容宽度2026-11-09)。

## UI Surface 已接入（2026-11-08）

声明层用 ui.Surface 领取系统宿主，ui.Window 保留主动管理。共享内容协调、命令、
快捷键与局部 State 更新，FindSurface/FindWidget/FindCommand 支持公共宿主。
Android/iOS ARM64 的 Software/GLES 已验证应用构建一次、计数局部构建两次，
后台恢复与最终释放，Android 另覆盖旋转；桌面八组及全仓 4544 通过、11 既有
跳过、0 失败。验证范围与首轮例程异步断言修正见
[DesignPresentationHosts 第 12 节](DesignPresentationHosts.md#12-ui-surface-声明2026-11-08已实现)。
2026-11-09 更新：先完成上方平台稳固与原生触摸验收，再进入 GUI 手势。IME、
Popup、SafeArea、真机和多 Scene 独立推进；合成输入不等于原生触摸或系统键盘可用。

## GUI Surface 已接入（2026-11-08）

系统管理的 Surface 与可管理的 Window 共用同一 rootBase 内核。Widget/IME、
Popover owner、Modal、快照/dev 和 diagnostics 已迁移公共宿主；Window 保留
主动管理与装饰，Surface 没有 Show 或请求尺寸。逻辑内容不随绘制目标暂失销毁。
Android/iOS ARM64 的 Software/GLES 已验证控件树、合成输入、后台恢复及最终释放，
Android 另验证旋转；桌面独立 X11 八组通过，全仓 4534 通过、11 既有跳过、0 失败。
范围、协议 surfaces 字段迁移与证据见
[DesignPresentationHosts 第 11 节](DesignPresentationHosts.md#11-gui-surface-共享内核2026-11-08已实现)。
ui.Surface 已完成后续切片；原生触摸/IME、Popup、安全区域、多 Scene、
真正 GPU 上下文丢失与物理设备分别推进，不把合成输入验证等同于完整移动可用。

## GUI 启动生命周期已接入（2026-11-08）

Application 提供 ConnectActivate/ConnectShutdown 与 Run() error；移动原生服务
在系统 UI 线程初始化，UI 首次构建及协调清理跟随生命周期。桌面保留 Run 前创建
的迁移兼容路径。独立 X11 八组 GUI/UI 配置与 Android/iOS ARM64 两绘制后端的
启动、GC、后台恢复和退出已验证，详见
[DesignPresentationHosts 第 10 节](DesignPresentationHosts.md#10-gui-启动与退出切片2026-11-08)。
GUI Surface 与共享依赖已完成后续切片；ui.Surface 已完成后续切片。原生触摸、IME、
Popup、安全区域和物理设备仍分别推进。

## 移动系统宿主交付已验收（2026-11-08）

Platform 的可选 WindowSource 已接入 Android/iOS；系统 UI 主线程交付基础 Window，
绘制目标重建与前后台恢复不重复交付。平台验收例程去掉 NewWindow/Show 依赖，
两后端的单次交付、初始焦点、GC、后台恢复和释放已完成 ARM64 模拟器验证。
本机全仓 4516 通过、11 原条件跳过；范围和未验收项见
[DesignPresentationHosts 第 9 节](DesignPresentationHosts.md#9-系统宿主交付切片2026-11-08)。
ConnectActivate/Shutdown 与 GUI Surface 已完成后续切片；ui.Surface 已完成后续切片。

## 移动主线程调度已验收（2026-11-08）

平台 Post、观察与绘制统一到系统 UI 主线程；Go Run 仅等待，Android 进程级
Looper 唤醒与 iOS 主队列复用一份任务队列。Android/iOS ARM64 模拟器的
Software/GLES、GC、后台停绘/恢复及清理完成边界已验证，Android 另验证旋转。
源码与验证范围见 [DesignPresentationHosts](DesignPresentationHosts.md#8-原生-ui-主线程调度切片2026-11-08)。
系统宿主交付、Activate 与 GUI Surface 已完成后续切片；ui.Surface 已完成后续切片。触摸、IME、Popup、
安全区域和物理设备仍分别推进，不将平台线程切片视为完整移动 GUI 支持。

## 呈现宿主与可选窗口管理（2026-11-08）

按 [DesignPresentationHosts](DesignPresentationHosts.md) 先拆分平台 Window 与
WindowManagement，保留原生 Popup 及基础 Window owner，不重写原生实现。
GUI 使用 Surface 和 Window 分别表达系统宿主与可管理窗口，采用
NewApplication → ConnectActivate → Run；原生 UI 主线程、宿主恢复和 GUI Surface
已分别完成上述验收，ui.Surface 已完成后续切片。旧移动 GUI Window 原型不作为支持承诺。
原生 Popup 不按操作系统名称降级为 Overlay；Android/iOS 尚未实现的能力继续
明确返回不支持。触摸、IME、安全区域和完整移动应用适配仍按独立切片推进。

## 桌面与移动的共享边界：接口复核（2026-11-07）

桌面保持当前产品重点，移动端通过实验性接入逐步验证。共享 Widget、布局、绘制、
事件与声明式协调，不承诺统一的应用入口、生命周期或完整 View 树；允许分别设计
桌面与移动视图。接口可根据真实移动需求重新设计，不预先牺牲桌面语义。

下一步按 [PlanMobileAPI](PlanMobileAPI.md) 从移动原生流程联合复核启动、线程、
宿主、窗口与退出，再分主题审视输入、绘制、布局和服务。既有基座与平台验收记录
保留，双线程原型不作为新设计的硬约束；平台线程、宿主与 GUI 启动已完成后续
切片，其余主题继续按上述边界推进。

## v0.7.0 已发布（2026-11-06）

本版本增加共享 Command 与菜单快捷键列、四角圆角、可选择边框及匹配盒形阴影、
裁剪外绘制跳过与动画续帧控制、FPS HUD 和标准 Go 执行追踪，并修正表格边界与
滚动稳定性、优化本地化缓存。Demo 源码为0.7.0 / build 1，本机独立 X11 验证及
提交见 [Plan](Plan.md)。中英文 README 区分桌面可用能力与移动端阶段成果；
Android/iOS 的完整交付仍按下文推进。v0.7.0 标签、三平台 Demo、校验文件与
构建说明已正式发布；README 下载已更新，截图继续明确标注 v0.6.0。发布来源与
验收边界见 [ReleaseV070](ReleaseV070.md)。

## 移动构建与真机闭环：当前下一阶段（2026-11-05）

2026-11-06 按 [DesignMobileBase](DesignMobileBase.md) 完成对象级基座：普通 Go/
汇编现场编译，Go1.24.13／1.25.8／1.26.10／1.27.3 使用独立描述和去重原生对象；显式
-cgo=native 保留用户目标编译器。各版本Android/iOS模拟器及实际用户C宏用例
已通过，四版本三目标产物与Windows/macOS默认构建通过；内置gzip合计约1.84MiB。
以下包级组件记录作为前阶段结果保留。物理设备、正式签名和再分发仍继续跟踪。

2026-11-06 收敛：命令默认内置少量目标数据和精确版本 Go 基座，不再要求使用者
手动准备组件目录；不引入组件下载系统。Android 的 Manifest/图标表、APK 签名
与 iOS 签名采用 Go 实现，宿主 Go 驱动现场生成。开发者自行提供正式签名材料。
Linux/Windows/macOS 默认构建、Android/iOS 模拟器 GLES 与标准库检查已通过；
前阶段预置数据约2.93MiB，不含宿主原生工具。真实签名身份的设备验收和 SDK
派生输入再分发审核分别跟踪，见 Plan。

[DesignMobileBuild](DesignMobileBuild.md) 已细化公开构建工具：本地组件与依赖选择
→ 正式 Android APK/16 KiB → iOS profile/签名/IPA → 一步构建与可分发组件。
保持 build 编译与 package 组包的边界，显式 build -package 提供一条命令产出 App。
以公开 platform API 的例程在物理 Android/iPhone 验证安装、绘制、前后台和更新；
不以模拟器或签名器成功代替。GUI 触摸/IME/SafeArea 后置；完整检查点见 Plan，
当前首个实现范围及未完成部分见下文。

2026-11-05 后续：正式 CLI 已接入本地组件移动编译、生产 APK 开发签名及待云平台
重签的 iOS app/IPA，显式 build -package 提供一步构建。公开 platform 的标准库
App 在 Android API30 ARM64/1x 与 iOS26.3 ARM64 Simulator/3x 的 Software 上
均通过134项官方选择用例+4项额外检查（137通过/1原skip/0失败）。组件分发、
自有证书签名、物理设备与16 KiB仍待验收，不把此进展算作完整移动端交付。

### 移动链接工具体积与独立链接器（2026-11-06）

Linux amd64 的静态 LLVM/C++ LLD 已完成体积与三目标构建验证：工具组件46.2 MiB、
gzip包18.0 MiB，保留官方 Go 工具链；其他宿主构建、最低宿主环境及新链接产物的
模拟器/真机运行仍待验收，详见 [PlanMobileConvergence](PlanMobileConvergence.md#lld-静态组件体积验证2026-11-06)。
后续保留独立纯 Go 最小原生链接器：参考/复用 Go 链接器代码，消费其原生目标文件
及受控基座，先 Android ARM64 ELF、再 iOS ARM64 Mach-O；不维护 Go 工具链补丁，
不作为当前移动端交付前置。Android ELF受控输入原型后续已验证，三个宿主生成
相同输出，正式GLES App在Android模拟器运行通过；runtime/cgo的Go部分现场
编译与小型原生对象组合也已通过加载/GC验证。Android 后续已接入正式构建驱动：
直接引用独立 golink Go 功能包、组件 format 2 仅记录库版本、无独立链接器
二进制下载或隐式 LLD 回退，空缓存 APK
构建及模拟器运行通过。保留小型按 Go 版本匹配的预编译基座：当前 Android
约1 MiB、iOS各约133 KiB（gzip6，不含宿主工具和SDK输入）。公开分发、更多
Go版本、完整按需生成、跨版本支持ABI仍待推进。iOS Mach-O 后端随后通过了
设备/模拟器构建、三宿主相同输出及模拟器GLES/标准库验收；真机与正式签名未验。
当前使用内置 golink v0.2.1，只做本地提交/标签，不发布组件。边界见
[DesignMobileBuild](DesignMobileBuild.md#45-链接工具体积与后续替代2026-11-06)。

## 安全区域与条件布局：后续设计（2026-11-05）

[DesignSafeArea](DesignSafeArea.md) 记录了平台安全 Insets、屏幕缺口/圆角、
Chrome 局部占位和应用条件布局的职责。GOUI 接受按窗口尺寸、平台和公开屏幕
特征单独组织 UI，不承诺同一份声明自动适配全部设备。当前仅保存设计，不实现
查询、容器或 UI 绑定；先关注移动平台基本可用性。

## 移动平台当前优先级（2026-11-04）

[触摸设计](DesignTouchInput.md) 已记录，尚未实施。Android/iOS Typography、
Software 与 GLES 的平台层最小实现和模拟器验证现已
完成：Android API 30/1x 两条路径 264/266 项、iOS 26.3 Simulator/3x 265/267 项，
旋转、后台停绘及资源恢复通过。具体范围和字体/真机缺口见
[平台设计第 10 节](DesignMobilePlatform.md#10-两端-typography--graphics-最小实现2026-11-04)。
截至 2026-11-05，iOS 工厂、绘图组件归属与 Go 平台收敛已完成；当前优先正式构建
闭环，以 platform-only 例程完成 Android/iOS 真机安装、绘制与生命周期验收。
GUI 触摸/滚动/编辑、IME 和 SafeArea 暂缓；已有 Android GUI 启动切片保留。

## 移动端构建基座与平台接入（2026-11-04）

应用开发者纯 Go、无需安装原生编译工具链；维护者预编译支持包与链接组件，
UI/生命周期仍归 platform。本轮隔离在 goui2 的 feature/mobile-base 分支，第一阶段
实现了精确 Go 版本的基座制作/校验与冷缓存包 action 接入，普通 Go 包照常编译。
Android ARM64 c-shared 和 iOS ARM64 c-archive 的跨宿主消费通过；模拟器实测、
FFI 修复、真机及分发缺口见 [Plan](Plan.md) 与 [PlanMobileBuild](PlanMobileBuild.md)。
第二阶段已实现独立链接组件与 Go 链接驱动，原生归档复用 Go pack；普通 Go
冷构建及两端模拟器交互通过。第三阶段已实现独立 purego/cgo 分支的 ARM64
结构体、栈布局和回调修复。第四阶段已实现消费构建编排，Windows/Linux 的三目标
冷构建及两宿主产物的 Android/iOS 模拟器执行通过；具体范围见 PlanMobileBuild
第 15、16 节。平台接入第一切片已实现固定 ABI、main 自动注册和独立 GOUI
事件线程，Windows/Linux 消费与 Android/iOS 模拟器真实输入/生命周期通过，
见 [DesignMobileLifecycle](DesignMobileLifecycle.md)。第二切片已实现独立于原生
目标的逻辑窗口、可同步撤销的绘制许可、尺寸/可见性事实和 Software 呈现；
Android 旋转/后台/同进程 Activity 重建、iOS Simulator 旋转/后台及两宿主消费
通过，iOS Scene 断开重连仍待原生验收。最新
[移动平台计划](DesignMobilePlatform.md) 确定 darwin/ios 与 android 后端分离、
首版两端共用 GLES、Metal 后续实现。
Cluster 已明确为最小文本交互单元，不强制等同于 shaping cluster。Android 11/
Software 的公开 ICU + Layout 已通过 18 组样本及现有 Geometry 的 3814 项检查；
原生命中策略差异与早期 shaping 对照均保留，见上述计划第 9.5 节。Android
文字基础包装随后完成，170 项 API 30 ARM64/Software
检查及 Activity 重建/恢复通过，见 [DesignAndroidTypography](DesignAndroidTypography.md)。
Android 工厂与普通 GUI 窗口随后接通：API 30 ARM64/Software 1x 下文字、布局、
普通输入派发、旋转、后台暂停帧及同控件状态恢复通过，见 DesignMobileLifecycle
第三切片。同步修正 GUI Label 的无界轴测量转换；全仓隔离源码 3515 通过/10
既有跳过，本机独立 X11 的桌面帧/Popover 回归通过。
CoreText 共享初始化与 GLES 最小上下文随后完成，消费使用独立 NanoVGo 分支，
尚未发布 tag。iOS 工厂与原型目录迁移随后完成；WrapChar、完整共同原生 Go
测试、触摸/IME、UI 标题与服务适配继续分阶段推进。原生 uintptr 诊断按用户要求不阻塞
基础功能接入。可分发依赖和组件、正式 APK/IPA、真机/16 KiB
及公开工具附件仍待验收；此项不改变现有桌面构建命令，也不是已发布的移动端承诺。

## 当前能力基线：v0.6.0（2026-11-03）

完整简要清单见[中文 README](README_CN.md#当前源码支持的能力)，此处按已落地机制维护路线：

- 三层内核、Widget 状态／生命周期／信号、语义快照、可扩展 Widget／View；
  声明式 State、属性绑定、同步构建内依赖追踪、局部更新、通用 View 修饰。
- Button／ButtonGroup、菜单按钮分组、复选／单选／切换及分组、Switch、DropDown、
  Image／Icon、线性／圆形进度；约束布局、四边 Padding、Wrap、baseline、Scroll、Split。
- 格式化／可选择 Label，TextInput／TextView 的 Unicode 编辑、窗口 IME、历史、选区、
  占位提示；共享输入策略、用户名／数字／长度策略、可配置遮蔽与末字素短暂显露。
- 虚拟化列表、TreeView／TreeExpander、带自定义编辑单元格／列显隐／伸展／网格的表格，
  TabBar／TabView 排序、压缩／滚动、关闭／菜单、跨窗移交及拖出窗口。
- Overlay、ModalScope、Dialog／Toast、Tooltip、Popover、菜单／右键菜单，
  快捷键、Tab／FocusVisible、事件控制器、手势竞争、应用内及跨应用拖放。
- 三绘制后端、变换／clip／ClearPath、HiDPI、透明／阴影、SVG／样式化图标、
  DrawingArea 缓存、RenderWidget；Basic／Modern、主题色／语义色、样式作用域与八语言。
- 原生／Integrated／None 窗口装饰、HeaderBar／Controls、定位／初始 Center／SkipTaskbar、
  文件对话框与访问凭据、剪贴板、OpenURL／OpenPath、GUI Timer／帧动画、系统设置。
- dev 语义引用与输入自动化、显式 CPU 帧／资源 diagnostics、cmd/goui 构建打包和应用开发 Skill。

v0.6.0 已正式发布，三平台 Demo 为0.6.0 / build 1，增加输入策略分栏和跨页诊断采集，
文案保持八语言。发布及逐平台验收见 [ReleaseV060](ReleaseV060.md) 与 [Plan](Plan.md)。
实现范围与实际平台验收分开记录；
Linux arm64、原生 Wayland、触摸和系统通知／托盘仍按后文规划推进。

## 共享操作与菜单快捷键列（2026-11-04）

已实现 GUI Command、Shortcut 对象关联、按平台生成的快捷键文字、菜单双列布局与
打开期间的实时更新；UI 使用窗口默认 CommandScope 与可选局部作用域按 ID 协调命令、菜单和快捷键，
沿用 ObjectView 及既有更新／移交机制。2026-11-05 调整为 MenuItem／Shortcut 的
DefineCommand 入口声明，Command 为普通描述值；支持批次发布、BindEnabled 局部
属性更新及 MenuItem／Shortcut.CommandRef 外部借用；
同轮移动定义保持对象，跨窗移交重新归属。新增 Window.Commands、窗口 ID 快捷键和 App.FindCommand(windowID, commandID) 外部
查询；原上下文解析收为私有，命令式层仍直接关联 Command 对象。
Button 保持普通回调，平台层不增加策略。
本机独立 X11 Software/OpenGL 1x/2x 及原生输入通过，Windows/macOS 本轮仅编译。
详见 [DesignCommand](DesignCommand.md) 与 [Plan](Plan.md)。

## 四角圆角与盒形阴影（2026-11-04）

已实现 `geometry.CornerRadius`、四角样式、背景／统一宽色环带边框和三后端
BoxShadow。保留 `Rule.Radius` 简写，样式 getter 及阴影绘制参数迁移为完整四角；
ButtonGroup、Popover、BorderBox 等消费者同步，窗口原生装饰归属不变。
轮廓生成／曲线换算工具位于 `graphics/utils`；nanovgo 使用正式 `v0.0.11`，
含四角高斯阴影与半透明曲线 AA 修正。
本机独立 X11 Software／OpenGL、远端 Windows Direct2D／macOS OpenGL 验收通过；
Windows RDP OpenGL 缺口和实际测试范围见 [Plan](Plan.md)。详细契约及迁移见
[DesignCornerRadius](DesignCornerRadius.md)。PathShadow、四边宽色及圆角子树裁剪
不属于当前能力，按具体需求另行设计。

ButtonGroup 的 C 形边框端点改为垂直封口，像素对齐的共享接缝已补回归。
2026-11-10：同色不透明的完整边框与背景合并一次外轮廓填充，修正Modern选中／
三态CheckButton角内漏像素；Software/OpenGL/Direct2D的指定宿主验证通过，
没有修改主题或Painter接口。验证范围及未验收项见[圆角设计](DesignCornerRadius.md#同色不透明填充的圆角接缝2026-11-10)。
待评估：独立 Path 在分数物理坐标相接时，AA 覆盖按 Over 合成可能产生细线；
1.25x 下两个普通相邻矩形 Path 也能复现。像素对齐或联合覆盖需要单独设计，
不能以按钮几何偏移、扩大绘制范围或降低断言掩盖；本轮不扩展 Painter。


## Demo 当前能力与局部更新（2026-10-31）

`example/demo` 以稳定功能对象管理各页状态，宿主管理导航、资源和窗口；采用
BindText／BindSelection 与局部 Build，仅主题、语言及跨窗口协调保留应用更新。
补齐格式化／可选择 Label、四边 Padding、Tree 激活、Table 列显隐与扩展、正式
Dialog／Toast／Modal、DrawingArea 缓存和帧驱动，以及已有窗口 Show 激活示范。
普通 Box 直接绘制背景，不增加框架抽象；新文案覆盖八语言，现有交互和原色 Logo 保留。

本机独立 X11 的 Software 1x、OpenGL 1x／2x 指定交互通过，隔离源码全仓、Demo
race／vet 与 Windows／macOS 目标编译通过；未执行远端桌面。工作区旧未跟踪用例的
失败单独保留，实际范围见 [Plan](Plan.md)，组织与使用见 [DesignDemo](DesignDemo.md)。

## DrawingArea（2026-10-30）

已实现显式软件绘图区域及 UI 绑定，本机独立 X11 验证通过。绘制函数与重绘查询
分开，缓存由控件持有；同物理尺寸重绘通过 Image.Update 复用 native 资源。
2026-10-31 已完成本机及 Windows／macOS 验证，Windows RDP OpenGL 限制见 Plan。
不扩展样式系统的复杂边框／软件回退，不引入异步渲染。设计与验收见
[DesignDrawingArea](DesignDrawingArea.md)／[Plan](Plan.md)。

## 按钮分组职责收敛（2026-10-30）

ButtonGroup 负责连排外观，MenuButtonGroup 负责局部菜单联动容器，CheckButtonGroup
保留独立互斥关系并简化默认作用域。代码及本机独立 X11 验证已完成；旧组名声明契约由
[DesignButtonGroup](DesignButtonGroup.md) 覆盖，实际进度与验收缺口见 [Plan](Plan.md)。

## 任意 View 修饰（2026-10-30）

已实现 [ui.Modify](DesignViewModifiers.md)，复用现有 Widget 与信号归属；本机包内、race/vet、
独立 X11 Software/OpenGL 1x/2x 及 Windows/macOS 编译通过。Linux arm64 的既有 libc
编译缺口与原生平台未验收范围见 Plan。

## 历史文档复核基线（2026-10-14）

当时按 pre-release/v0.1 的实现复核设计文档，不修改代码、不重新扩大首版范围。
未来事项分为“待实现（已有确认设计）”“待重新设计／评估”和“需求或测量触发”。
这不是发布承诺或自动实施授权；具体切片仍按设计、确认、实现、验证推进。

当前能力以本文开头及 README 为准。**实现不等于每种平台／后端／DPI 都已验收**；
各设计中的带日期记录与 [Plan](Plan.md) 分开维护验证范围。

## Window.Show 唤起已有窗口（2026-10-30）

统一桌面 Show 为显示、取消最小化并请求前台激活，重复调用同样有效；保留已有
最大化／全屏模式与逻辑焦点，不额外增加 Present。Popup 仍不激活，RequestState
继续负责显式展示状态。系统可拒绝激活，实际焦点／状态仍由原生事件报告。
设计、逐平台行为及验收范围见 [窗口契约](DesignWindowManagement.md#show-and-foreground-activation)
与 [Plan](Plan.md)。

旧 P0～P4 排序和阶段日志保留在文末历史区，不再据其中“下一步”或未勾选项判断
当前缺失能力。上一次审查与本轮分类见 [文档复核](DesignDocumentAudit.md)。

## 声明式显式局部更新（2026-10-28）

已实现 `ui.Build(fn)`、自定义 ComposeView 的 Observe、
`BuildContext.RequestUpdate`、通用 `BindValue` 和 Label／文本编辑属性订阅。
State.Set／Update 通知订阅使用方；App.RequestUpdate 仍负责全应用声明。
2026-10-30 已增补明确组合构建范围内的 State.Get 自动依赖、Peek 和自定义来源 Read；
Observe 保留为补充入口。本机包内、race／vet、独立 X11 及目标编译通过，基准明确记录自动追踪开销。
不依赖用户 ID，不增加 GUI 状态机。节点移交后订阅与请求跟随
目标 Root，退出断开声明式连接；验证范围和平台编译缺口见 [Plan](Plan.md)。
详细 API／迁移见 [DesignUIUpdates](DesignUIUpdates.md)。其他 BindXxx 按需求增补，
派生状态、任意路径的隐式追踪及完整响应式系统不属于本切片。

## Label 展示文本切片（2026-10-29）

详细契约见 [DesignLabel](DesignLabel.md)，验证记录见 [Plan](Plan.md)。已实现格式字符串、命名样式范围、主题切换、
本地化和纯文本语义；解析包位于 gui/textformat，普通文案仍使用原有 Label/Text/BindText 入口。
可选的单 Label 选择、复制与 UI 选区绑定已接入，验证进度见 Plan；跨控件选择、触摸手柄、
边缘自动滚动与富文本剪贴板待后续需求。TextInput/TextView 的正文与 Placeholder 不解析格式。

## 通用 Modal 与 Dialog／Toast（2026-10-30）

通用 `gui.ModalScope` 已实现，约束 Window／Popover 的内容输入、焦点、Tab、
快捷键、IME 和拖放，并通过 Anchor 判断附着浮层的上下文；窗口自身装饰操作保留。
使用普通 Overlay 和自定义 Widget 即可组合模态内容，不增加 HostOverlay 或
专用 Window 图层。语义采用通用 Attributes，外观、布局与关闭仍由组件负责。
UI 已接入 `OverlayItem(...).Modal(true)`，关联由覆盖项状态持有，支持普通重建、
局部组合替换输出和重排；不向所有 View 添加 Modal，也不改 Root／BuildContext。

`widgets.Dialog`、`widgets.Toast`、Basic／Modern 外观与声明式绑定已实现。
ToastHandle 通过已有局部更新调度提交单条可替换请求，计时由 GUI Timer 承担；
Dialog 模态由组合方关联，不在内部重复创建 Scope。不增加专用宿主或原生窗口。
通知队列、进出场动画与系统级通知不包含在本切片。
设计见 [DesignModal](DesignModal.md)，平台与倍率的实际验证范围见 [Plan](Plan.md)。

## TextLayout 富文本基础：本轮已实现，应用层按需求推进

字体样式与有效注册、run 级删除线、U+FFFC 纯度量行内占位已按
[Typography 设计](DesignTypography.md) 接入三端；具体实施／验证记录见
[PlanTextLayout](PlanTextLayout.md)，原生离屏验证不等于所有桌面组合验收。
排版占位公开入口为 `TextLayout.SetPlaceholder`／`PlaceholderMetrics`，不创建或
绘制行内内容；实际图片、Widget 及事件仍由上层负责。
后续 RichTextView／Markdown 文档模型、Widget 排布、链接交互和编辑行为留在
上层单独设计。字形外伸边界、不同桌面 DPI／GPU 继续专项验证；不预先扩展
InkBounds、文本布局图片或 Widget 回调接口。Linux arm64 全仓的既有 libc syscall
编译缺口需要独立切片，不能写成排版后端已经原生运行通过。

待复核／评估：Begin／End 与原生段落基方向、自动方向处理的组合，确认 RTL 对齐
是否满足公共语义；仅发现左右枚举映射差异不等于已复现缺陷。其他范围 setter 的
非法输入防护尚未统一，需另行收敛，不能从合法输入回归推定全部错误分支一致。
行距、上／下标、OpenType features、竖排和复杂文字背景仍为需求触发的候选，
不因本轮基础能力完成而自动进入实施；设计与已知差异见 DesignTypography。

## 使用方开发支持

- 应用开发 [Skill](../skills/goui-app/SKILL.md) 与统一 [INSTALL.md](../skills/INSTALL.md)
  随仓库提供；AI 按自身工具的原生机制安装完整技能，GOUI 不维护各 Agent 适配器。
- Skill 不替代应用依赖版本的源码，不自动升级模块；中英文 README 提供安装提示。
  后续根据真实使用反馈改进内容，不因为 Agent 品种增加多套应用开发规则。
- [自定义 Widget／View 指南](CustomWidgetView.md) 覆盖两层的组合、扩展和实现，
  Skill 随附独立参考；纯 Build 修饰器自动传播不属于已实现能力，不借教程扩展框架。
- 技能格式、引用与示例验证记录见 Plan；发布后的远端文件可用性、不同工具的
  实际安装与发现仍需分别验证，不承诺工具通用兼容或本会话自动加载。

## 有确认设计的待实现功能

<a id="future-linux-arm64"></a>

### Linux arm64：基础适配与 QEMU 桌面验收待实施

- 设计：[PlanLinuxArm64](PlanLinuxArm64.md)。沿用 Linux X11／Pango／Cairo／
  Software／OpenGL，保持 no-cgo 和现有上层 API，不另建平台后端。
- 已确认全仓编译的首个阻塞是 libc `SYS_PIPE`／`SYS_POLL`；采用已有 x/sys 的
  Pipe2／Poll，随后验证原生 ABI、回调、排版和绘图，不以局部交叉编译代替运行。
- 本轮主要环境为本机 QEMU TCG 完整系统模拟的 Ubuntu 24.04 arm64／X11／VNC。
  实体 ARM 设备不是前置；实际 Painter／GL renderer、缩放及模拟环境结果单独记录。
- GLX／桌面 GLSL 与 CPU 架构支持分开确认，不将 Software 回落算成 OpenGL 通过。
  EGL／GLES、Wayland、musl 和实体 GPU／真实性能留在范围之外或后续专项验证。
- 当前只完成设计；环境、代码、窗口验收、CI 和新 Demo 产物均未据此完成或发布。

### MenuButton 分组切换：已实现

- [DesignMenuButtonGroup](DesignMenuButtonGroup.md)：命令式 MenuButtonGroup 与
  显式 ObjectView 声明、悬停／左右键切换、普通按钮混排、展开样式和语义状态。
- 使用非模态菜单，复用通用 Popover.AutoDismiss 与明确的按键转发；Window
  不识别 MenuButton 类型，不增加菜单专用指针协作。验收与平台缺口见 Plan。
- 子菜单、原生菜单栏及助记符仍不属于本轮能力。

<a id="future-submenu"></a>

### 子菜单与跨层键盘导航：已实现（2026-11-23）

- MenuItem.Submenu／Menu.AppendSubmenu、ui.MenuItem.Submenu 支持递归模型和显式空分支。
  Action／Command／Submenu 来源互斥，递归命令沿用宿主范围，保留最新声明回调。
- Window 与普通 Popover 各自持有一个共享子槽，父子同时呈现，同层切换复用资源；
  Hide 保留缓存，实际宿主销毁递归释放。模型和虚拟行不持有原生缓存。
- 唯一模态根或 MenuButton 显式转发，子层经过普通分发／控制器处理。支持逐级 Esc、
  逻辑左右键、悬停延迟、有限斜移保护、侧向退避和整链关闭后执行一次。
  正常清空临时模型不丢失已选动作；模型替换、重开和来源失效仍阻止旧动作。
- Basic／Modern 提供矢量箭头及 expanded 反馈，语义包含 HasSubmenu／Expanded。
  父子主体重叠 4 DIP；活动项即时反馈、展开项使用独立弱提示，分支变化宽限 250 ms，
  向子层斜移最多保护 500 ms；离开整链保留展开路径，明确操作结束菜单。
  设计见 [DesignMenuSubmenu](DesignMenuSubmenu.md)，实际验证和平台缺口见 Plan。

<a id="future-menu-bar"></a>

### MenuBar 与 macOS 原生菜单栏：首版已实现

- GUI MenuBar 和 ui.MenuBar 接收递归模型，Auto 在 macOS 使用系统菜单，其他桌面窗口内呈现；
  InWindow 显式保留窗口内业务菜单。MenuButtonGroup 继续负责自由组合按钮。
- 原生 Window 通过可选 WindowMenuBar.SetMenu 接收值描述，Cocoa 内部管理主窗口选择与跟踪安全；
  选择按动作 ID 经 Window.DispatchEvent 校验，不公开来源或投影代次，也不在布局中扫描应用。
- macOS 原生退出在 Cocoa 内停止事件循环，GUI 复用 Run 返回后的统一清理，与显式 Quit
  均在 Shutdown 前停止定时器；NewEventLoop 无参数，不增加可取消退出请求或生命周期服务。
- 原生呈现保留 UI／Command 生命周期并退出窗口布局、绘制、命中与 Tab 导航；提供实际呈现快照。
- 菜单复用 common 按键事实；原生等价键交回正常按键路径，声明式显示更新保留条目身份，
  基本系统菜单保留 AppKit 自动校验，标准原生绑定集中在 frameworks/appkit。
- 契约见 [DesignMenuBar](DesignMenuBar.md)，验证结果与窗口／后端缺口见 [Plan](Plan.md#menu-bar)。
  应用角色 API、Linux 全局菜单协议、Windows HMENU 和移动导航菜单不在首版范围。

<a id="future-popover-ime"></a>

### 原生 Popover IME：待实现，实施方案需复核

- 基线：普通窗口三平台 IME、TextInput／TextView、模态按键转发和 CommitText 已实现。
  原生模态打开时暂停 owner IME；CommitText 只提交已确认文本，不模拟预编辑。
- 缺口：Popover 编辑控件的原生预编辑、候选定位、提交与取消、隐藏／销毁后安全恢复。
- [DesignIME §5.1](DesignIME.md#51-跨宿主原生-popover-ime未实现) 记录边界。
  旧“p.position 加偏移”配方不沿用：Position 是锚点局部请求，实际退避位置、阴影
  占位、内容原点、DIP／原生尺度须分别核对。先确定原生上下文是否借用／如何路由，
  不提前修改公开 IMContext 签名或承诺固定工作量。
- 保持普通窗口布局／编辑隔离；先逻辑回归，再真实三平台 IME 与候选窗验证。

<a id="future-clipboard"></a>

### 多格式 Clipboard

- 桌面已支持纯文本、HTML 和私有 MIME 的同一内容读写，X11 支持双向 INCR。
  保留纯文本读写及结果契约。参见 [Clipboard](Clipboard.md)。
- 待扩展原生图片和文件列表互通。PRIMARY、clipboard manager 退出交接、
  变更通知和延迟渲染按具体应用需求推进。

## 需要重新设计或评估的方向

<a id="future-ui-popover"></a>

### 通用附着浮层：待重新设计

普通文字 Tooltip 已实现，使用 Widget.SetTooltip / ViewBase.Tooltip，见 [Tooltip](DesignTooltip.md)。

已有 MenuButton、OnContextMenu、DropDown 和普通 Overlay，不再建设一套窗口内
popup-manager。若应用确有通用附着 Popover 声明需要，应确定状态驱动显隐、
anchor 归属、独立子树协调、dismiss 回写、原生资源释放及 Snapshot 枚举。
复用 ui.Bin／Container、局部 ID 与 Root 生命周期，不引入第二套 Key、
BuildContext.UpdateOverlays 或 WidgetBase 具体浮层特例。旧草案不算已确认 API；
相关边界见 [DesignUI](DesignUI.md#4-附着浮层声明)。

<a id="future-scroll"></a>

### 共享滚动模型与虚拟化扩展：待评估

当前 ScrollView 拥有偏移，Scrollable 提供范围／可见布局，ScrollIntoViewRequester
请求目标可见；变高行、Refresh／Reveal、拖放自动滚动和单轴有限交叉约束已实现。
若增加同步滚动、更复杂视口锚定或位置控制，优先评估类似 GTK4 Adjustment 的独立
共享模型；不是已经确定要替换现有接口。须区分目标可见性、主动位置控制、范围
更新与锚点修正，说明所有权、双向通知／重入、布局时序及嵌套边界。
固定行高选项、增量模型通知／diff 与 delegate 简化也按测量／真实需求决定。
参考和取舍见 [DesignScroll](DesignScroll.md#独立滚动模型的历史评估)。

<a id="future-clipping"></a>

### 通用抗锯齿裁剪：需求触发

ClearPath 局部擦除已实现并完成本轮验收，Linux GUI Integrated 改为完整内容绘制后
清理四角；设计及当前验收进度见 [路径擦除](DesignGraphicsClipping.md) / Plan。
后续若需要保留下层内容的圆角容器或任意路径裁剪，再设计结构裁剪的组合、
替换、恢复和分组抗锯齿语义。ClearPath 是破坏性擦除，不替代这种能力；
不同时预建 SetClipRoundRect / SetClipPath，不添加窗口专用 Painter 遮罩。
已发现旧 Direct2D FillPath 的偶奇填充与其他后端的非零绕数不同；
本轮仅新 ClearPath 显式统一非零绕数，旧 FillPath 的规则统一留待独立设计和回归。

<a id="future-layout"></a>

### 视觉度量与二维布局：待评估

Constraint、baseline、Linear 默认值、测量缓存、WrapBox 与单轴 ScrollView 均已实现。
2026-11-01 窗口最小尺寸改为仅由显式 Window.MinSize 声明，未声明时保留平台默认；
移除根测量自动生成原生限制的行为，不引入第二套最小尺寸／自然尺寸查询。
TextInput 的建议宽度仍为 160 DIP；若按文字容量／字体度量调整，保留 min/max 和父
硬约束优先，不把 Padding 擅自搬入样式系统。Grid／FormLayout 按跨行列对齐需求评估，
不把 LinearBox 重新定义成 FlexBox。见 [DesignLayout](DesignLayout.md)／[WrapBox](DesignWrapBox.md)。

<a id="future-style"></a>

### 样式动画与进一步主题扩展：需求触发

Basic 与 Modern、明确 Part／State、FocusVisible、Settings 自动更新及常用预设已实现。
现有 animation 是纯数值计算，样式表仍为普通值；隐式样式过渡未实现。
若需要状态间颜色／尺寸动画，先明确目标值、失效、快照与生命周期，不每帧替换全局
StyleSheet、不破坏独立 Widget 样式和原生装饰隔离。
多 StyleName、Class／ID selector 仅保留评估方向，不恢复 CSS／隐式级联或局部样式树。
见 [DesignStyle](DesignStyle.md#deferred-evaluation-not-a-committed-api)／[Modern](DesignModernStyle.md)。

<a id="future-scene-graph"></a>

### 即时绘制与场景图：后续评估（2026-11-25）

当前保留传统即时 Painter 绘制模式，优先满足应用开发，完善功能、绘制正确性和
有实际证据的性能问题。场景图及独立合成体系不属于当前目标，不安排实现切片。
底层统一像素对齐计算，样式和复合图形继续使用已有绘制 helper／SnapRect 契约。

后续可按需求评估保留共同几何语义、统一对齐时机、绘制指令记录和跨帧复用。
届时须明确资源失效与释放，并对照验证性能和质量；场景图本身不保证收益，
也不预设需要改变 Widget 或声明式 UI。讨论依据与边界见
[Widget Painter](DesignWidgetPainter.md#immediate-rendering-direction)。

<a id="future-performance"></a>

### 进一步高频更新与渲染优化：测量触发

Root.ConnectFrame、Switch／ProgressBar／Tab 帧驱动和 TextLayout→Image 缓存已实现。
原生 vsync／帧时钟尚未接入，不把 compositor 或 Present 的同步等同于动画时间戳同步。

非显示区域优化见 [DesignDrawable](DesignDrawable.md)：统一 IsDrawable、空结构裁剪
子树剔除、稳定离屏重绘请求过滤，ProgressBar／Demo 无限视觉动画按绘制后几何续帧。
普通数值动画和业务计时不受裁剪影响；鼠标移动额外重绘与节拍调整保留为后续切片。

可选 CPU 帧／资源 diagnostics 已落地，支持显式启停、只读快照及 dev 端点；
增加 Capture 显式开启的窗口 HUD，复用帧后绘制，静止一秒后仅重绘一次清零 FPS，
随后不持续刷新，保留最近一帧耗时；
当前帧率仍是 CPU 完成间隔，原生帧调度及高刷接入列为后续切片。
Label 已修正等价样式及测量查询导致的资源失效，TextView／TableView 的测量与
已分配几何已隔离。诊断不是 GPU 计时、显示刷新率或实时内存统计，见
[DesignDiagnostics](DesignDiagnostics.md)。

后续继续按同环境、同后端、同规模的延迟／资源预算评估：

- 文本编辑的失效范围、排版预算与缓存淘汰；
- layout 私有 textPainter 工作区的按需创建／收缩／释放，不重新共享可变 Pango 状态；
- 高频 UI 回调更新／数据绑定，明确稳定资源与声明闭包的身份；
- 局部重绘、子树缓存、合批或后端 glyph atlas，仅在测量证明收益后进入切片。

不引用没有基准的“GPU 非瓶颈／微秒级”等估计作为结论。见
[DesignPaint](DesignPaint.md)、[文本编辑预算](DesignTextEditing.md)、
[DemoFrameworkNotes](DemoFrameworkNotes.md)、[DesignAnimation](DesignAnimation.md)。

### 移动 Settings（2026-12-01，模拟器阶段完成）

Android/iOS 已支持系统语言、明暗和原生普通文本字体/字号，GUI/UI 复用完整快照和
自动更新；OS 应用语言、原生宿主默认字体与 GOUI 应用 mlang/样式选择分开。
强调色和运行环境扩展继续按具体需求推进。
API29 夜间模式锁定、最低 iOS/真机及原生输入等缺口保留，不扩大移动支持承诺。
见[设计](DesignMobileSettings.md)与[验收](Plan.md#mobile-settings)。

<a id="future-settings-environment"></a>

### 系统版本与运行环境查询：需求触发（2026-12-01）

Settings 是系统配置与运行环境信息的只读入口，既可容纳稳定事实，也可容纳动态
状态；不以是否变化或是否属于用户偏好划界。当前暂不增加公开系统版本、桌面环境、
设备方向或网络状态查询，不另建 SystemInfo 服务。

Windows 构建号与 Linux 对话框辅助程序的桌面识别继续留在后端内部。后续按诊断、
产品界面、离线提示或移动交互的具体需求逐项确定语义、宿主范围、错误、更新及验证，
不因已经有内部查询而提前公开；不重复 runtime.GOOS、不扩大统一轮询或 UI 协调。
当前用途与取舍见 [Settings](Settings.md#runtime-environment)。

<a id="future-settings-hidpi"></a>

### 设置通知与动态 HiDPI：待评估

当前 GUI Settings 在 Run 期间用 Application.NewTimer 每两秒轮询；UI 已自动请求更新。
X11 scale 按 GOUI_PLAT_SCALE／GDK_SCALE／XSETTINGS Xft/DPI／X Resources
Xft.dpi 查询一次并缓存；没有动态monitor-scale监听。XSETTINGS读取层由Settings
与光标共用，已有原生事件订阅不能当作窗口动态DPI能力。

原生设置变化通知、X11 动态 scale／混合 DPI 和通用像素布局取整分别评估；若实现，
必须一起更新 SizeEvent、surface、输入和坐标转换。不能先引入显示器管理模型再寻找
消费者。当前契约见 [Settings](Settings.md)／[HiDPI](HiDPI.md)。

<a id="future-input"></a>

### 输入、可访问性与辅助工具：需求触发

鼠标、侧别修饰键／平台事实转换、快捷键、Tab、手势竞争和 dev 语义 ref 已实现。
尚未实现或未承诺的方向包括 Touch／Pen 原生映射、多指手势、相对位移／指针锁定、
自定义图片光标、输入用途／preedit 子句／reconversion、原生无障碍桥接、Inspector、
dev 截图及虚拟光标。dev 的独立性与正常输入路径必须保留，不为自动化侵入 GUI 内核。

Touch／Pen 须一起设计标识、捕获／取消、手势与多平台输入事实，不提前塞入占位字段。
原生输入限制（如 XIM 同步调用时服务退出）与未实现的新功能分别记录，不以任意超时
或后台访问线程亲和句柄兜底。见 [InputTODO](InputTODO.md)／[DesignIME](DesignIME.md)。

<a id="future-system-integration"></a>

### 平台、系统集成、更多控件与打包：需求触发

- 托盘图标／运行期本地通知尚未实现。保持小接口、Application 生命周期和原生结果；
  Windows 不强制引入额外 SDK runtime，也不以旧托盘气泡冒充现代通知。
- Wayland、移动端及更多目标待具体平台设计。Linux arm64 基础适配按
  [专项计划](PlanLinuxArm64.md) 推进，不与新增窗口系统／图形后端捆绑。
- cmd/goui 已支持原生资源、二进制／macOS .app／Linux 安装目录树；DEB／RPM、
  更完整分发签名或安装集成按需求补齐，不做 AppImage 和系统库复制。
- Linux FileDialog 已实现 godbus + Portal，并完成本机独立 X11 会话验收，保留 helper 降级；
  见 [D-Bus 设计](DesignDBus.md)。Settings、输入法及其他服务按后续问题或需求接入，
  不把文件选择切片等同于完整沙箱支持。
- GUI owner／transient 窗口、更丰富浮窗焦点策略、Docking／高级控件按具体应用需求
  扩展；platform.Window 已有 Parent／SetParent，不等于 GUI 已提供业务 owner 策略。
  不为一般对话框绕开已有 Overlay，也不把 SkipTaskbar 改成 Popup 类型。
- 通用提权、PTY／helper 控制不在 GOUI 当前范围；由应用或独立库处理，不重新排期。

## 验证与已知限制

功能存在、逻辑通过、跨平台编译、原生运行与桌面场景验收分别记录。
未来实施项必须提供回归与 tests/window 入口说明；本轮只同步文档，不复验历史硬件。
当前验收缺口与原生限制见 [Plan](Plan.md)，不要把它们当成未实现功能。

<a id="withdrawn-proposals"></a>

## 已撤销／不恢复的提案

ClientSize／PrepareLayout、独立 ClientPosition／SetClientPosition、HasListeners 作为
输入查询门槛、WindowBehavior／通用 Restore／FrameMetrics、自由布局 WindowControls、
菜单／DropDown 默认迁移 Overlay、指定窗口输入区域／鼠标穿透、PopupCornerRadius
系统查询、Window 专用 Painter 遮罩和旧 PointerCaptureController 都不进入未来路线。
未采用的附着浮层 Key／UpdateOverlays 也不是已确认 API。

相关历史文件保留显式说明；未来若需求变化须重新讨论，不因旧代码草案尚在文档中
而直接实施。

## 历史路线与验证记录

<details>
<summary>展开原 P0～P4 路线快照与阶段日志（不作为当前任务清单）</summary>

以下原文保留当时的切片顺序、版本与验收证据，部分未带日期的“当前／下一步”
只对应早期阶段。已撤销接口、旧主题归属和阶段限制以本篇前述基线及专题当前契约
为准；这里的未勾选／待实施项不自动进入未来路线。

2026-10-13 macOS 普通窗口默认位置切片：在隐藏的原生尺寸初始化后调用已有
NSWindow.Center 一次，补齐固定 (0,0) 的默认摆放遗漏；不扩公共接口，不改
Show 或 Popup。旧代码真机复现，macOS 三种 Chrome/应用 1x/2x 几何及指定
Software/OpenGL 1x 实际交互、既有 GUI 定位验收通过；本机最终全仓 2481 通过、
15 既有跳过，目标编译通过。范围见 DesignWindowManagement；代码与回归用例
已提交 90bdb83，未推送，原有未跟踪设计/路线文档及测试索引保留工作区。

2026-10-13 Demo 增加 SkipTaskbar 与 BorderBox 辅助窗口示例，沿用 GUI 公共能力与
现有语言/主题更新；只改例程，不扩展平台或框架接口。本机逻辑/race/目标编译与
X11 Software/OpenGL 1x 指定窗口交互通过，全仓 2481 通过、15 既有跳过；
任务栏仅核验 X11 请求属性，范围见 DesignDemo。按用户要求未执行远端桌面，
demo 代码、测试及设计说明已提交 33e8a84，未推送。

2026-10-13 BorderBox 切片按 [DesignBorderBox](DesignBorderBox.md) 实现：
默认无外观，单子安全布局与 None root 自动缩放；不改 Painter/原生能力，不扩展 Popover。
验收修正 macOS None 既有 zoom 状态误报，本机及 Windows/macOS 指定桌面场景、
相关逻辑/race/目标编译通过，最终全仓 2474 通过 / 15 既有跳过 / 0 失败；
中途 Pango 偶发失败及未覆盖项如实记录；提交已拆分为 bc181aa（macOS 状态修复）
与 971ecb9（BorderBox），最终文件树保持不变，go test ./... 再次通过，未推送。

2026-10-13 普通窗口任务栏呈现切片：创建期 SkipTaskbar 与 Chrome/透明/定位独立，
UI 薄协调；保持输入焦点与普通窗口生命周期，不引入 Popup 类别或位置创建字段。
Windows TOOLWINDOW、X11 WM 初始提示、macOS 应用 Dock 边界与差异写入
[DesignWindowTaskbar](DesignWindowTaskbar.md)。本机全仓/race/目标编译与指定桌面场景、
远端 Windows 10 Direct2D/macOS OpenGL 1x 的任务呈现、输入与定位及原生测试通过；
完整 vet 的既有告警、Windows 11/真实混合 DPI/其他 WM 等未验收项明确保留；
代码/用例/对应设计已提交为 1bac615，未推送。
BorderBox 与默认摆放调整不包含在本轮。

2026-10-13 完整兜底迁入 theme/basic，GUI 缓存接入且保留旧入口兼容；未设／恢复
nil 样式表自动覆盖基本及 widgets 控件，自定义样式表仍整体替换。Modern 增加
FromSettings 快照便利入口，GUI/UI 不依赖具体 Modern，不隐藏监听或安装。
迁移保留现行颜色与几何；另修正完整表头暴露的 TableView 无界哨兵扣减错误，
不扩接口或放宽虚拟化约束。本机全仓 2387 通过／15 既有跳过／0 失败、相关 race、
Windows/macOS 编译及 Software/OpenGL 各应用 1x/2x 主题与输入场景通过；普通 vet
的既有 composites 告警与未运行远端桌面明确保留，见 [DesignThemeFallback](DesignThemeFallback.md)。
Basic 边缘优化按确认方案完成：选中方框／开启开关取消同色重复描边，Radio
采用同状态实色底与白点，Switch 固定蓝色柔化；只改 Basic 两个生产文件，
不改 Modern／Widget／Painter。旧样式回归失败已复现；本机全仓 2464 通过／
15 既有跳过、相关 race／限定 vet、Windows/macOS 编译及 Software/OpenGL
各应用 1x/2x 的外观与指定交互通过；远端与 Direct2D 未复验，未提交。

2026-10-12 桌面启动线程统一由公共 platform.go 的 init 保留；GUI/UI 共用，
不重复加后端入口或生产文件。用户从 main 创建并运行应用，后台用 Post／Sync；
Run 返回后保留线程用于清理，init 不创建原生对象。回归在真实 main goroutine
中验证，旧实现已复现迁移；本机全仓／race、Windows/macOS 构建和两平台各
20 次原生无窗口线程回归通过。macOS demo OpenGL 桌面启动、页面切换、
正常关闭通过，用户另行完成验证并确认提交；具体范围见 Plan／DesignApp。

2026-10-12 Windows Integrated 兼容切片：Windows 10 采用 ModernWindow 的
Popup/ThickFrame/MaximizeBox 与顶部 1 物理像素；Windows 11 保留 OverlappedWindow，
顶部不保留非客户区像素，两条路径均安装 DWM 扩展及自定义非客户区计算。
创建与最小尺寸统一客户区 DIP，原生边框换算不泄漏到 GUI/UI，不修改 Painter。
实现及回归用例已完成；本机全仓/race、Windows/macOS 全仓编译、Windows 10
三模式 1x/1.25x/2x 原生客户区/最小尺寸/最大化恢复、Software/Direct2D 1x
绘制通过。Windows 11 圆角像素、真实系统 HiDPI 和可用 OpenGL 桌面仍待验收。
RDP 的 OpenGL 像素格式初始化失败与 Session 0 无 DWM 如实记录，不计通过；
编译、原生运行与圆角像素验收分别记录于 Plan，不能互相替代。

2026-10-12 README 更新为首版发布介绍：使用新 Logo，突出 Go 开发体验、no-cgo、
无需 GCC 与单二进制交付，区分原生系统集成与统一 Modern 控件外观。同步中英文、
替换旧 API 示例和已完成路线项，预留版本化下载及真实截图／动图位置。占用数据
必须注明构建、后端与场景，架构对比不代替等价应用实测。后续聚焦功能完善、
触摸、更多平台、配套工具、用途控件与性能／资源优化；验证结果记录在 Plan。
本轮 no-cgo 且无可用 C 编译器的六项构建、README 示例／链接／数值校验及本机
非缓存全仓通过（2343 通过／15 既有跳过）。体积约 4.5～4.7 MiB / 8.3～8.6 MiB，
Software 1x 的本机空闲 RSS/PSS 经三轮采样并明确环境后写入首页；不将交叉编译
计为 Windows/macOS 原生运行，不伪造等价应用对比，下载和展示仍待发布时补齐。

2026-10-12 Demo 窗口框架紧凑化：标题使用系统正文字号，Logo 24 DIP / 留白
6 DIP；侧栏不再常驻详细快捷键说明；状态栏最小 28 DIP / 留白 6 DIP，长消息
自然换行增高。不重排页面或修改 Modern/框架 API。旧声明回归失败，调整后
全仓非缓存 2343 通过/15 既有跳过，例程 race/vet、三目标构建和本机指定亮暗、
窄窗、大字号、长消息及标题栏交互通过；远端原生桌面未执行，见 DesignDemo。

2026-10-12 Demo 接入用户设计的 `doc/logo`：方形标志用于标题栏及构建图标，
横版用于图形页；嵌入资源且保留原色，删除旧手绘标志。新增例程 `goui.toml`，
使用现有 `cmd/goui` 构建 Linux amd64、Windows amd64、macOS arm64 二进制与
平台资源，不扩框架接口。全仓非缓存 2341 通过/15 跳过、相关 race/vet 与本机
Software 1x/OpenGL 配置 2x 指定外观操作通过；远端原生窗口和桌面图标部署
未执行，见 [DesignDemo](DesignDemo.md)。提权/PTY 不在本轮实现范围内。
随后修正动画区域误用单色 logo 的绑定；新回归在旧声明下失败，修正后全仓
2342 通过/15 既有跳过，三目标重构建及本机初态/中间帧/终态、亮暗/主题色
操作通过。不修改动画、SVG、样式或绘制后端的公共契约。

2026-10-11 文件访问进入完整切片：FileDialog 返回具有明确归属的 FileAccess，
Credential/RestoreAccess 管理可持久化访问资料，GUI/UI 上报错误；macOS 配套
安全作用域、签名沙箱与构建配置。目录/读写复用 Go，不扩充 StorageProvider
或隐式提权。基础切片已实现，本机/远端 macOS 非缓存全仓、相关 race 和 Windows
受影响包通过；三平台实际选择/保存/关闭和跨启动恢复、macOS 显式 ad-hoc
read-write/read-only 沙箱通过。既有 Windows 全仓失败、Linux arm64/vet 阻挡
及稳定证书验证缺口不隐去，实施与验收见 [DesignFileAccess](DesignFileAccess.md) / Plan。

2026-10-10 嵌套滚轮消费修正：ScrollView 按请求轴范围消费，首尾边界不传给外层，
无对应范围则继续冒泡；TabBar 实际条目/箭头在有溢出时消费，空白保持被动。
不扩展公共 API、修改分发器或平台。旧实现复现后，包内回归、全仓 2245 通过/
14 既有跳过、相关 race、Windows/macOS 编译及本机 Software/OpenGL 各应用 1x/2x
的嵌套滚轮输入通过。普通 vet 既有警告和未验收项见 [DesignScrollLayout](DesignScrollLayout.md)。
原生拖放被外部目标消费以及窗口位置的系统约束按用户确认保留，不新增模拟拖放或主动退避。

2026-10-10 Demo 本地化补齐：默认编辑样例、拖放说明、计时和树/列表/表格展示
进入八语言 resource，编辑后用显式归属/模型 Revision 保留用户内容与历史，
不扩大框架 API。旧版复现五处遗漏；全仓非缓存 2218 通过/14 既有跳过、相关
race/vet、Windows/macOS demo 编译、本机 Software 1x 八语言指定场景与 OpenGL
配置 2x 编辑场景通过。远端原生桌面及母语校对未执行；demo 按用户确认独立提交，见
[DesignDemo](DesignDemo.md) 和 [DesignLocalization](DesignLocalization.md)。

2026-10-10 短菜单布局收敛：PopoverMenu 主体最小宽度 160 DIP，包含内部留白、
不含阴影；长文案自然撑宽，窄工作区仍为硬约束。复用 Widget 的既有尺寸机制，
不扩大样式/平台/UI API，不影响通用 Popover 或 DropDown。确定性回归复现旧问题
后通过；非缓存全仓最后复跑 2202 通过/14 既有跳过、相关 race、Windows/macOS
目标编译及本机 Software/OpenGL 配置 1x/2x 指定菜单场景通过。普通 vet 既有
警告及额外隔离复跑中一次 Pango 偶发失败（独立五次和全仓复测通过）已保留记录；
原生远端/Direct2D/真实 HiDPI 未执行，见 Plan / [菜单外观设计](DesignPopoverMenuAppearance.md)。

2026-10-09 Modern 通用预设推进：Card、Sidebar、Flat、Warning、Error、Success；
保持独立样式与消费者绘制职责，不扩展 Widget 或平台接口。demo 采用既有 surface
展示卡片与侧栏，基础页展示 Flat 和语义前景。全仓 2138 通过/14 既有跳过、
相关 race/vet、Windows/macOS 示例编译、本机 Software 1x/OpenGL 请求配置 2x
指定窗口场景通过；原生远端及真实 HiDPI 未执行，见
[DesignModernPresets](DesignModernPresets.md)。

Sidebar 随体验反馈单独调整为更有层次的亮暗中性背景；Flat、普通按钮和当前
分类的 Primary 不变。此前保留工作区供用户体验，本轮已获明确提交指令。
全仓、相关 race/vet、Modern 目标编译及本机 Software 1x 指定交互/截图对照
已通过。另补齐 demo 八处 Card 样式引用遗漏，恢复面板/Dialog/Toast 及其他表面
背景；保留同名拖放数据格式，不修改核心样式解析或绘制契约。
全仓 2140 通过/14 既有跳过、相关 race/vet 与 Windows/macOS demo 编译通过；
本机 Software 1x 亮暗窗口交互及内部背景/透明外围的独立采样通过。

明确 Modern 的中性桌面视觉理念与类别描边契约：Flat 仅在常态收起表面，
悬停/按下恢复普通按钮的背景和 1 DIP 描边；保留独立焦点、应用覆盖和布局。
全仓 2141 通过/14 既有跳过、相关 race/vet、受影响目标编译及本机 Software 1x
亮暗交互/像素验证通过，完整范围见 DesignModernPresets；未验收其他后端或远端。

2026-10-09 多语言资源首版完成：独立 mlang 与应用 resource 集中管理，命令层
显式 translateUI、声明层自动协调；首批框架文案提供简中、英、日、韩、德、法、
俄、阿拉伯语。全仓 2129 通过/14 既有跳过、相关 race、Windows/macOS 编译及
本机 Software/OpenGL 配置 1x/2x 八语言切换通过；真实打字、实时菜单和翻译后
复制已在本机指定配置验证。远端原生桌面/母语校对未执行，完整 vet 的既有
警告、后端回退和缩放覆盖边界见 [DesignLocalization](DesignLocalization.md)。
后续补齐八语言便利入口与 Settings.Language，Windows/macOS 原生无头查询通过；
demo 八语言菜单及一次性使用系统语言保留模型、编辑状态和固定 ID，四组本机
配置验收通过。全仓 2135 通过/14 既有跳过；额外 Linux arm64 全仓编译因既有
libc SYS_PIPE/SYS_POLL 不可用而失败，本轮未修改，详见
[DesignSystemLanguage](DesignSystemLanguage.md)。不扩大为完整格式器或 RTL 镜像。

2026-10-07 综合演示：`example/demo` 以九类交互场景展示已有控件、Modern 主题、
编辑、虚拟化、标签移交、覆盖层、绘图/动画、系统操作与拖放、窗口/语义检查。
保持资源和业务模型在重建之外，默认空闲，初始实现采用已有公开扩展。
设计和验证范围见 [DesignDemo](DesignDemo.md) / Plan；开发发现单独归入
[DemoFrameworkNotes](DemoFrameworkNotes.md)，不把未验证现象扩成平台缺陷。
体验反馈的滚动条边缘裁剪和 Integrated 辅助窗误触透明背景已在例程修复；
后续显式透明 None 的背景串改通过最小的 Window.StyleName / SetStyleName 修复，
沿用 Popover 的独立背景选择，不修改平台、Painter 或布局。全仓及本机指定场景
通过，Windows/macOS 仅编译。2026-10-07 曾实现 Linux GUI 自绘 Integrated
自动布局避让；2026-10-28 已替代为完整客户区布局／绘制和最终四角 ClearPath，
四边缩放仅影响输入。HeaderBar/按钮使用完整根起点，不引入公共 SafeArea；验证记录
见 [DesignGUIWindowChrome](DesignGUIWindowChrome.md)。demo 随后移除主体重复的
8 DIP 外侧留白，页面内部间距和透明 None 外围设计保留；包内回归、全仓及本机
Software 1x/OpenGL 配置 2x 指定场景通过，Windows/macOS 仅交叉编译，验证见 DesignDemo。
常见滚动随后推进为独立切片：ScrollView 方向配置、双条占位与嵌套 Stretch
自然尺寸一致性；demo 移除局部适配。见 [DesignScrollLayout](DesignScrollLayout.md)，
全仓非缓存 2087 通过/14 既有跳过、相关 race、本机实际 Software/OpenGL 各
应用 1x/2x 指定输入场景及 Windows/macOS 编译通过；完整 vet 既有报警、
Linux arm64 既有 libc 编译问题与原生验证缺口见设计执行记录。

2026-10-07 用户深度体验后，当前优先修功能正确性：demo 的列宽受控值与关闭
确认归属、按钮键盘激活、Transferable TabBar 的空白 Caption；随后处理 Linux
跨应用拖放清理、macOS 脱离定位及明确后的光标跳变，再调整 TreeView 与页面
留白。九项修改已实施，全仓/race/目标编译、远端相关包内测试及三平台指定
窗口场景通过；GoLand 指定应用视觉复验及完整 HiDPI/后端矩阵仍未执行。
源码依据见 [DemoFrameworkNotes §11](DemoFrameworkNotes.md#11-深度体验反馈功能优先的待修复清单)，
修正、实测与边界见 [§12](DemoFrameworkNotes.md#12-深度体验反馈修复与验证记录)。
2026-10-09 追加 TableView Modern 外观收敛：浅中性选中、低对比表头／分隔线与
FocusVisible current 细框，不改 Cell 分配或公共 API。本机 Software/OpenGL
1x/2x 指定场景及自动回归通过；远端桌面未复验，见
[§13](DemoFrameworkNotes.md#13-tableview-modern-外观收敛)。
高频 UI 优化按用户要求暂缓，仅保留标题、稳定子树与样式构建的候选及验证
边界；尚无性能对照，不先扩充协调器或局部响应式更新。样式动画也不随本轮
修复扩大范围。候选记录见 [DemoFrameworkNotes §10](DemoFrameworkNotes.md#10-高频-ui-绑定优化记录暂缓实施)，实施清单见 Plan。

2026-10-07 帧更新与数值动画首版完成：Root.ConnectFrame 是布局/绘制前的被动
信号，唯一唤醒入口仍为 RequestPaint；主动请求合并、60Hz 单次唤醒节流与隐藏/
释放/销毁清理共享现有 Application 到期堆。独立 animation 包只依赖 core，
支持显式缓存值过渡与自定义插值/曲线；Switch / ProgressBar / TabBar 迁移共享帧，
UI 复用 State 和既有异步协调，不引入隐式属性动画。全仓、相关 race、目标编译、
远端包内与本机/Windows/macOS 指定窗口验收通过；Windows 同步 Popup.Show
时序回归已修复。原生 vsync、严格同帧协调、混合 DPI 及额外后端待后续设计，
验证配置及缺口见 [DesignAnimation](DesignAnimation.md) 与 Plan。

2026-10-06 Widget 统一禁用切片：Enabled 保存自身设置，gui.IsEnabled 查询祖先
限制后的结果；移除 EffectiveEnabled 与实际状态信号，保持显示、
内容和 Focusable 配置；输入、焦点、手势、拖放及文本编辑清理共用内核机制。
CheckButton / Switch / DropDown 迁移公共实现，UI 通过 ViewBase.Enabled 协调。
Label / Icon 解析自身 Disabled 样式，不引入父颜色继承、属性系统或平台接口。
实际资格变化复用延迟 StyleChanged，输入立即取消；Window/Popover 共用静止
指针恢复，DropDown 弹层在输入入口阻止失效操作与自定义选项回调。
实现、针对性回归及中文窗口例程完成；验证范围和待验收项见
[DesignWidgetEnabled](DesignWidgetEnabled.md) 与 Plan，不以编译替代原生运行。
接口收敛后全仓、相关 race、无 DISPLAY 指定回归与 Windows/macOS 目标编译
通过；本机 Linux/Xfwm4 Software／OpenGL 配置各应用 1x／2x 指定场景复验
通过；macOS 15.7.7 arm64 原生 GUI/widgets/UI 指定回归及 OpenGL 配置应用
1x／2x 桌面交互也已复验。Windows 最新程序仍被 Defender Exploit Guard
阻止启动（事件 1121），未修改防护设置，原生验收待完成。应用缩放覆盖值与
后端 fallback 限制单独记录，不扩大为真实 IME、Retina 或混合 DPI 验收。

2026-10-06 DropDown 留白调整：主体外围至少 6 DIP；垂直滚动条独立占列，
选项与滚动条的间隔等于左侧留白，选项背景、命中和快照共用实际边界。
宽内容和长短切换回归、全仓、相关 race/vet 与 Windows/macOS 目标编译通过；
本机 Xfwm4 Software 1x/OpenGL 2x 长短列表外观及间隔输入通过；Windows 10
Direct2D 配置/macOS 15.7.7 OpenGL 配置的应用 1x/2x 远端长短列表、间隔输入、
滚动及尺寸切换也已复验，缩放覆盖与后端 fallback 的验证边界单独记录。
验证结果见 [DesignDropDown](DesignDropDown.md)。

2026-10-06 Popover 定位接口整理：公开 Point / Bottom 策略，SetPosition 与
SetPlacement 独立，统一由 Show 显示；MenuButton、PopoverMenu 和 DropDown
共用公开能力，可见期间通过既有布局请求更新。全仓、相关 race、Windows/macOS
目标编译及 Linux X11/Xfwm4 Software 1x 定位场景通过；远端 DropDown Bottom
已随留白调整复验，其余菜单定位与其他后端/缩放未复验，结果见
[DesignPopupPlacement](DesignPopupPlacement.md#54-2026-10-06-定位接口整理验证记录)。

2026-10-06 DropDown 切片完成：widgets 非编辑式单选，复用 ListView / ScrollView /
Popover，UI 使用 Selected / OnSelected 和实际内容 View；不加入编辑、搜索、
多选或新的列表接口。显式兜底 / Modern、快照、逻辑 / 像素 / UI 测试及中文窗口
例程完成；全仓、相关 race / vet、Windows/macOS 编译与本机 Software / OpenGL
1x/2x 指定场景通过。Windows Direct2D / macOS OpenGL 两端原生桌面 1x/2x 已验收；
macOS 短列表 Popup 像素对齐回归已修复并复验，硬件 OpenGL 专项、真实 Retina
与混合 DPI 待验收，GUI 默认
vet 的既有警告单独记录，详见 [DesignDropDown](DesignDropDown.md)。

2026-10-06 Switch 切片完成：独立两态开关、可选内容、点击／水平拖动竞争、
120ms 滑动过渡、键盘焦点、widgets/ui 薄绑定、显式兜底／Modern 与语义快照。
GUI／平台／Painter 无新增接口。全仓、相关 race／vet、Windows/macOS 编译，
本机 Software/OpenGL 1x/2x、兜底、动画采样及回调销毁清理验证通过；
Windows Direct2D／macOS OpenGL 远端桌面各 1x/2x 已完成 108 项状态断言、
外观及关闭清理验收；硬件 OpenGL 专项、Windows OpenGL 与混合 DPI 待单独验收，
详细范围见 [DesignSwitch](DesignSwitch.md)。
外观精简已同步 Modern／兜底：无描边白色滑块、弱轮廓关闭轨道、开启边框与填充
同步及弱化禁用配色；保持尺寸与交互，全仓和本机 Software/OpenGL 1x/2x 复验通过。

2026-10-09 随体验反馈仅修正 Modern 开启轨道：取消同色描边的重复抗锯齿合成，
保留关闭态弱轮廓、独立焦点、尺寸与配色，显式兜底和 Painter 不变。48 组独立
圆弧覆盖率回归在旧实现失败、修正后通过；全仓 2190 通过/14 既有跳过、相关
race/vet、受影响目标编译及本机 Software/OpenGL 1x/2x 指定场景与 1x 前后
像素对照通过。Direct2D/原生远端等未复验项单列于 DesignSwitch 与 Plan。

2026-10-06 CheckButton 切片完成：widgets 三态、显式非拥有互斥组及指示器／
按钮式外观，widgets/ui 薄绑定、独立子样式、兜底／Modern 和具名语义快照。
GUI 核心／平台／Painter 无新增接口；Switch 留作独立控件。全仓／相关 race／
vet、无 DISPLAY 回归、Windows/macOS 编译通过。本机 Software/OpenGL 1x/2x
正常输入、分组与重建、主题、键盘及回调销毁验证通过；隔离桌面装饰回退 Native，
未验收两端原生桌面或硬件 GPU，详见 [DesignCheckButton](DesignCheckButton.md)。
外观统一调整：未选中按钮式与普通 Button 对齐，选中改为柔和填充；checkbox／
radio 使用彩色标记，默认 Padding 6 DIP。全仓／race／vet、Windows/macOS 编译、
本机 Software/OpenGL 1x/2x 像素与交互复验通过；额外发现的 Linux arm64 既有
libc 编译阻塞及两端原生验收缺口见 Plan 和设计文档。
第二轮按体验反馈调整视觉结构：18 DIP 勾选框采用实色底／白色标记，单选框
采用独立圆环／圆点样式；加强按钮选中底色，例程接入系统字体与字号。
第二轮全仓、相关 vet、Windows/macOS 编译、本机 Software/OpenGL 1x/2x 与
显式兜底复验通过；实机平台范围仍以设计文档的验证记录为准。
按钮式选中底色进一步改为中性灰阶，亮色加深、暗色提亮，不随主题色染色；
勾选／单选及键盘焦点保持原样。全仓、本机 Software 1x／OpenGL 2x 的
选中／悬停／按下与主题切换复验通过；本次未重复远端原生桌面验收。
2026-10-13 Modern 单选外观按最终反馈与勾选框统一：选中采用主题色实心圆底与
白色圆点，零描边；实底共用 CheckBox 三态选中配色，禁用为中性实底。
未选中仍为中性空心圆，控件几何及 GUI／Painter 接口不变。恢复圆点／实底的
4.5:1 对比回归；验证记录见 [DesignCheckButton](DesignCheckButton.md#modern-实底单选指示器2026-10-13)。

ProgressBar 切片：widgets 控件支持长条／圆形、确定／忙等待模式，圆形活动
可替代 Spinner，复用现有 GUI Timer／Painter／样式／UI 协调及 Snapshot 扩展。
长条改为单段从左向右循环，不往返；声明绑定和兜底样式分别属于 widgets/ui
与 widgets/style。迁移后包内及全仓／race／相关 vet／本机窗口／交叉编译通过。
圆形忙等待改为固定 90° 弧段、1.4 秒一圈的顺时针匀速旋转；包内回归及本机
Software／OpenGL 1x/2x 连续帧、生命周期复验通过，全仓／race／相关 vet 通过。
远端原生桌面、硬件 OpenGL 与混合 DPI 待验收。不引入公共动画或平台进度 API。
详细契约与验证缺口见 [DesignProgressBar](DesignProgressBar.md) 及 Plan。

> 定位：记录项目从可行性验证进入真实桌面应用开发的主线。扁平工作清单见
> `doc/Plan.md`，具体技术契约见对应 `Design*.md`。若旧笔记与本文或
> `AGENTS.md` 冲突，以后两者为准。

## 1. 当前阶段

2026-10-05 FocusVisible 完成 GUI 提示状态与样式接入：与逻辑 Focused 分离，
默认 Tab 开启、鼠标按下关闭、程序聚焦保留模式；Window/Popover 隔离。
按后续确认方案，Modern 普通/Primary 按钮与 GUI 兜底使用透明背景及 2 DIP
柔化主题色边框。FocusVisible 明确覆盖键盘样式，TextInput 既有边框保留；
UI/平台无新增机制。2 DIP 版全仓 1910 个测试/子测试、相关 race、无桌面回归与
Windows amd64/macOS arm64 目标编译通过。本机 X11/Xfwm4 Software/OpenGL
的 1x/2x 指定真实键鼠、亮暗/主题色/Primary 与 Popover 场景通过；独立像素
预期确认边框 2/4 物理像素、内部底色及布局不变，TextInput 不叠加。
Windows/macOS 桌面、Direct2D 等未验收；当前证据见 DesignKeyboardNavigation
§7.3，§7.1/7.2 分别保留旧底色与 1 DIP 版历史，不代替本轮验收。

2026-10-05 默认 Tab 导航采用最小 GUI 切片：复用 Focusable、当前树顺序和
宿主焦点入口，在控件／快捷键消费后兜底，支持反向循环、Popover 隔离及滚入
视口；不引入 TabIndex/TabStop 或修改控件内部键盘行为。UI 无新增机制。
全仓／相关 race／无桌面新回归、Windows/macOS GUI 测试目标及窗口程序编译通过；
本机 Software 1x、OpenGL 1x、Software 2x 指定真实输入场景通过。两端原生桌面、
Direct2D、中文 IME 与混合 DPI 未验收，详见 [DesignKeyboardNavigation](DesignKeyboardNavigation.md)。

2026-10-05 TableView 正文填满切片：取消固定 Cell Padding，内容填满扣除网格后的
区域；UI 内部容器不再收缩内容。例程增加按 RowID 保存的 Notes 编辑器、独立
直角主题色焦点边框及 F6 检查。未增加样式 Padding、编辑事务或 GUI 核心接口。
两条旧行为回归已复现并修正；全仓／相关 race／无桌面逻辑、Windows/macOS 编译及
本机 Software 1x GUI/UI、OpenGL 1x UI、Software 2x UI 指定操作通过。
Windows/macOS 原生桌面、Direct2D 及其它缺口记录在 DesignTableView §15／Plan。

2026-10-05 快照扩展边界调整：公共 WidgetInfo 保持结构体，Attributes／SetAttribute
允许控件包提供具名语义数据。TableInfo／HierarchyInfo 归 widgets，不再随复杂
控件增加核心专用字段；快照数据隔离与 JSON 失败响应契约见
[DesignWidgetSnapshot](DesignWidgetSnapshot.md)。全仓／相关 race／无桌面快照与两端
编译通过；本机 Software 1x Table UI／Tree GUI 的 Snapshot 集成验证通过。没有
重跑两端原生桌面或其它绘制后端，具体范围见其第 9 节及 Plan。

2026-10-04 完成通用交互扩展：菜单触发集中到 GUI 控制器；公开 TreeExpander
并允许整行组合，RowAt 提供已布局行命中；ScrollView 通过共享 rootBase 的拖放
观察与 Timer 完成静止指针自动滚动及目标更新。UI 仅做绑定，ListView 不扩展接口。
全仓/race、两端原生逻辑测试及三平台 Integrated 1x 核心窗口流程通过。
外部文件拖入、Popover 根、2x/混合 DPI 等仍待补验，见
[DesignInteractionExtensions](DesignInteractionExtensions.md)。

2026-10-02 拖出窗口按实际内容区收敛：TabDetachRequest 携带 ContentSize（DIP），
应用加上自己的装饰开销，在显示前定位、移交原页面。撤销 ClientSize/PrepareLayout、
隐藏目标占位页和像素比例探测；保留客户区定位、pending 占位和整批 AfterUpdate，
DragFeedback 分离光标与回弹动画。Linux Software 1x 的命令式拖出（含源窗口放大）、
Integrated UI 重建/编辑/源关闭及取消/准备失败通过；本轮远端桌面未重验。
当前契约见 DesignTabTransfer 第 31 节，下述隐藏布局/精确热点方案为历史记录。

2026-10-02 远端复验发现并修复 UI 完成钩子早于其它窗口树更新、macOS 隐藏窗口
未报告原生按钮占位、Windows OLE 滚动提示位阻断中性光标的问题。
Windows 10/Direct2D 与 macOS 15.7.7/OpenGL、Integrated 1x 的声明式拖出、重建、
继续编辑和关闭源通过，原 Widget/State 保留；Windows 原生箭头采样、Esc 和
OLE 无头测试通过。定位例程修正小于内容最小高度的初始尺寸后，Windows Integrated
逻辑 2x 全部断言通过，不增加生产位置补偿。此前 ASR 阻止的记录仍保留，但最终
构建已实际运行，未修改安全策略。其它后端及混合 DPI 仍未验收，见 DesignTabTransfer 30.5。

2026-10-02 Tab 拖出反馈/初始定位修复：目标在隐藏状态完成真实布局、客户区定位和
原页面移交后再 Show，源标签在 pending 请求期间保持隐藏占位；单次原生反馈请求
关闭 AppKit 未接受回弹、在允许源端后续操作的区域使用中性光标，原生结果契约不变。
Position/SetPosition 统一为客户区原点（含 Native）；移除单独客户区 setter，
拖出信号用默认 false 的 handled 查询，不扩展信号连接计数。上一版
Linux/Xfwm4 和 macOS 的 Native/Integrated 1x 拖出定位已通过，Linux UI 重建/编辑和
macOS 分步 Esc 取消通过；Windows EXE 被 Defender ASR 阻止，本轮桌面验收有缺口。
全仓/race/跨平台编译与剩余验证见 Plan、DesignTabTransfer 第 30 节。
客户区/handled 调整后已重跑全仓、相关 race、两端目标编译；Linux/Xfwm4、Software
三种 Chrome 的 1x/逻辑 2x 定位（含隐藏查询）、Native/Integrated 1x 拖出和
Integrated UI 重建/编辑/关闭源通过。Windows/macOS 原生桌面本次未重跑，
其它后端/WM、多屏与混合 DPI 不作已验收承诺，详见 DesignTabTransfer 30.4。

2026-10-01 标签上下文菜单由 TabBar 按页面同步查询 MenuModel，并在内部复用 PopoverMenu，
UI 通过 TabBar.ContextMenu builder 提供菜单项；共享 TabView 的多个标签栏菜单独立，
不保留 TabView 菜单入口；关闭继续统一走 TabView 的请求信号。
不扩大平台能力或增加全局菜单／命令体系。包内／全仓／相关 race 与 Windows/macOS
目标编译通过；Linux 隔离 X11／Xfwm4、Integrated、Software 1x/逻辑 2x 已验证
右键目标、菜单关闭和 Shift+F10，1x 另验空白拖窗及移动后定位。Windows/macOS
真实桌面和其它后端本轮未验收；详见 Plan，契约见 DesignTabs。
菜单查询从 TabView 收敛到 TabBar 后，已重跑全仓／相关 race／跨平台编译，并在
Linux 隔离 X11／Xfwm4、Integrated、Software 1x 验证目标页菜单、关闭、Esc 和
Shift+F10；2x 和其它平台桌面未在本次 API 归属调整后重验。

2026-10-01 UI 身份模型收敛：ID 继续按 Root 分域，同一挂载目标内参与类型／身份匹配；
无 ID 仍按位置匹配，不引入 Key、全局 ID 或隐式跨树认领。TabPage 是普通节点，
通用协调负责重排与显式节点移交，不再维护页面 key 映射或公开任意 State 查询。
Linux Software 1x 两条真实编辑／移交／重建／源移除流程及全仓/race/跨平台编译通过；
本轮 Windows/macOS 桌面及其它后端、缩放组合未重跑。见 DesignTabTransfer 第 29 节。

TabView 拖出主要功能已完成：跨容器/跨窗口保留原页面及 UI 状态、拖出新窗口、
取消和准备失败保留源页面，三平台主要路径已验证。按用户确认，参考成熟框架实现，
不再反复穷举边缘条件；混合 DPI 等保留为后续补充，不作为本轮交付门槛，也不声称
已经通过。最新收尾见 DesignTabTransfer 第 26 节，以下保留各实施阶段依据。

Tab 转移的原生结果切片已按框架实践调整：完成动作优先于取消请求；零动作表示
未接受，不承诺区分所有外部拒绝与无目标。已补齐三平台结束位置、修复 AppKit
成功被取消覆盖和 GUI 提交重入问题。历史探针证据保留，不把原先失败改写为通过。
不再以完美原因分类阻塞后续手势接管、页面/UI 子树移交。临时平台 trace 与诊断专用
OLE Notify 已移除，用例改为公开事件断言；Windows/macOS 1x 的正常放下和按住时
Esc 已实测。精确回弹、外部目标和混合 DPI 等缺口继续跟踪，见 DesignTabTransfer
第 10–12 节及 Plan。

TabView 跨窗口拖出的前置能力已接入：DesktopWindow / gui.Window 的一次性
SetPosition，nil 表示相对调用时自身工作区左上角，有参考时使用参考客户区
DIP，目标为客户区左上角；原生装饰换算留在后端，不引入显示器或公共桌面坐标体系。详见
[窗口定位契约](DesignWindowManagement.md#one-shot-relative-positioning)。
窗口定位与标签转移分别记录实施和验收，不以定位通过代替页面转移验收；详见 Plan。
跨窗口标签转移的最终方向已整理到 [DesignTabTransfer](DesignTabTransfer.md)：
保留原 TabPage/Widget 子树，以普通 GUI 生命周期更换宿主；UI 同步移交挂载目标
及协调状态，应用负责新窗口与空源窗口策略。手势接管、命令式 TransferPage、
TabBar 显式跨栏转移与插入标记已实现；三平台 Native 1x 跨窗口移交、Esc、
成功后源窗口销毁通过。命令式拖出请求及应用准备新窗口/定位流程已接入（第 14 节）；
UI 通用 Bin 协调记录与页面 key 映射移交也已接入，三平台 Native 1x 的既有窗口
转移、重建、继续编辑和源窗口删除通过（第 15 节）。UI 新窗口准备、定位与失败清理
也已整合，三平台 Native/Integrated 1x 拖出、Native 同 key 拒绝/准备取消与
Integrated Esc 通过，Linux Integrated 另验逻辑 2x（第 16 节）。本地协商拒绝已补充
最终注册窗口命中事实，三平台拒绝及离开后仍可拖出通过（第 17 节）。命令式卸载中
目标销毁后的恢复、提交通知中源销毁后继续编辑，三平台 Native 1x 通过（第 18 节）。
UI 协调的卸载中目标销毁回滚、挂载中源销毁提交也已完成三平台 Native 1x 重建/编辑
验收（第 18.2 节）。同窗口双 View 向空栏转移、跨窗口静止悬停滚动后尾插与滚动后
Esc 已完成三平台 Native 1x 验收（第 19 节）。同一 View 多栏的原生插入错位已修复，
三平台中间插入与 Esc 通过（第 20 节）；UI 同 Root 的两种协调顺序、重建/编辑/
源容器卸载与 Esc 也已通过（第 21 节）。Integrated 多栏重排、同 Root target-first
转移/重建/编辑/源移除与取消已通过 Windows/macOS 1x、Linux Software 逻辑 2x
验收（第 22 节）。其他组合与真实混合 DPI 继续跟踪；不以零动作推测无目标，
不引入全局页面所有者。
最后一个多行编辑页的命令式移交已通过三平台 Integrated 1x、Linux Software 逻辑 2x
验收：原文档、选区、滚动及撤销记录保留，关闭源窗口后真实键盘仍可撤销、重做和输入
（第 23 节）。不将此结果扩展为 UI 多行编辑页重建或真实混合 DPI 已完成。
拖动中目标重新布局后的投递和 Esc 已通过三平台 Integrated 1x（第 24 节）。同时
发现 X11 整段源拖放会话的超时限制会终止长时间按住的操作；已改为仅限制释放后的
协议等待，三平台 Native 1x 长时间投递/Esc、Linux 未注册目标及 Integrated 长悬停
投递通过（第 25 节）。无应答目标恢复时向已销毁源发送迟到应答的 BadWindow 已按
请求范围处理；目标恢复后存活并接受下一次拖放，通过回归（第 26 节）。不扩大为
所有外部对象生命周期均已覆盖。
已补充同参考系的 `Position(relativeTo)` 原生位置观察；不缓存设置值或承诺
请求后立即完成，不增加位置通知、UI 绑定或显示器身份。X11 观察缺失时显式返回错误。

当前主线进入 Drag and Drop：RenderWidget 已实现并由用户确认验证，
[DnD 详细设计](DesignDragAndDrop.md) 已落到三平台原生服务、GUI 控制器、UI 描述符与快照。
GUI 输入现已接入 [手势竞争机制](DesignGesture.md)：`rootBase` 保留原名并集中宿主公共状态，
Click、Drag、文本选择、源拖放与非原生 Chrome 共享同事件裁决和取消规则。
跨平台原生接管及组合场景仍须按 Plan 中的待验收项复测。
Linux/X11 1x 的 Thunar 文件双向 Copy、INCR、应用内同窗口/跨窗口/Popover 拖放、
预览和 UI 重建已验收；2x 的 Popover、预览及 Esc 取消也已验收。Windows/macOS
远端按约定只做无头验证；真实 Explorer/Finder 互操作、更多跨进程场景及销毁竞态
仍是发布前验收项。首版不扩展虚拟文件、自动滚动或文件任务系统。
验收入口已按平台、GUI、UI 分工整理，提供独立格式接收区和可见失败计数；
本轮 Linux 两个进程间 URL/MIME/双向大文本及 Local 隔离已验证，记录见 Plan。

2026-09-24 [Widget ID/Name 分离与查询](DesignWidgetIdentity.md) 已完成代码与包内回归，
Window / Popover 公开接口统一嵌入 Root，查询不依赖内部类型断言。
按 ID 获取现有 Widget 生成 Preview 的窗口用例待真实桌面验收。
[UI 拖放声明](DesignDragAndDrop.md#10-ui-与语义快照) 已在现有描述符上增加 Data；
按需使用 GUI 事件契约，不引入 WidgetRef、平行拖放状态机或协调 Key。

前一切片 WrapBox：纯算法、GUI/UI 容器、语义快照和测试例程已实现；
Linux 全仓/race 检查、Windows amd64/macOS arm64 交叉编译通过。
示例显式设置窗口最小尺寸后，Linux/Xfwm4、1x（含显式 Software）的缩窗换行、
点击及滚动已验证；其他平台和 2x 桌面验收待进行。窗口最小尺寸现按显式声明转发，
不再规划内容自动推导。详见 [DesignLayout §5](DesignLayout.md#5-窗口最小尺寸只来自显式声明)、
[WrapBox 设计](DesignWrapBox.md) 与 Plan。
保留现有 gui 包结构，不继续迁移既有控件；新增的复杂 TabBar/TabView
放在同仓库 `widgets`，声明式适配位于 `widgets/ui`。见 [Tabs 设计](DesignTabs.md)。
标签跟手排序、相邻让位过渡、字体自适应高度与 HeaderBar 空白 Caption 已接入；
Modern 中性选中底面、紧凑留白及真实标签间距已接入，不改变窗口装饰或 Painter。
未选中标签保持正常文字/图标色，关闭按钮按选中、悬停或关闭按钮自身焦点显示，
标签主体焦点不强制显示关闭按钮，显隐不改变布局。
TabWidthRange 已接入：默认 112..240 DIP 全部标签等宽压缩，到最小宽度后滚动；
相等上下限可保持固定宽度。标题只做视觉裁剪，相邻未选中标签提供中性装饰分隔线，
悬停、选中及拖动期间按状态隐藏；不扩展 Painter 或 Snapshot 节点。
WidgetBase 的同父节点重排现明确为 MoveChildBefore/After 相对接口，保持绘制、命中
和默认快照兄弟顺序一致；Tab Role 常量归属 widgets，兜底外观归属 widgets/style，
由应用显式组合，GUI 不再收录复杂控件的专属样式规则。
Linux/X11 的本机 1x/2x 窗口验证与包内回归见 Plan，其他平台桌面验收仍单列。

GOUI 已经验证三层架构、三平台窗口与输入、基础绘制、文字排版、约束布局、
常用基础控件、声明式协调和语义自动化链路。现阶段目标不再是证明框架可行，
而是使它能够稳定、高效地构建具有现代外观的常用桌面应用。

现有基础包括：

- `ui -> gui -> platform` 分层，以及独立的 `core` / `layout`。
- Windows Direct2D、Windows/macOS/Linux OpenGL 和 Software 绘制路径。
- Path、Transform、clip、线性渐变、BoxShadow、持久 Image、TextLayout 图片缓存
  和 HiDPI。
- 原生 Window、Popup、事件循环、IME、Clipboard、Settings 和 FileDialog。
- Button、Label、Image、TextInput、ScrollView、ScrollBar、ListView 和 Menu。
- `ui` 声明式协调、语义快照和 `gui/dev` 输入自动化。

仍需持续处理三平台真机差异和性能回归；可见缺陷始终高于路线中的新增功能。

## 2. 排期原则

1. **先消除基础歧义**：绘制、布局、输入和资源归属不清时，先重构基础设施。
2. **平台事实自下而上**：平台能力先在 `platform` 验证，再进入 `gui`，最后按需
   提供 `ui` 薄适配。
3. **外观能力先于成套控件**：主题、图标、Popup 边缘等基础表现力先稳定，避免
   每个高级控件自带一套临时视觉方案。
4. **命令式内核先稳定**：控件行为、信号、焦点、生命周期和语义先在 `gui`
   完成，`ui` 不实现第二套状态机。
5. **不静默降级**：平台不支持时返回明确事实；默认与 fallback 由上层决定。
6. **每个切片独立验收**：单元测试、平台测试和可重复真机场景随功能一起完成。

## 3. P0 · Widget Painter 重构

状态：**已完成（2026-09）**。

目标是把 Widget 树遍历和绘图上下文解耦，并消除嵌套 `SubPainter` 包装链。

- `gui.Painter` 只提供局部绘图、`Save/Restore`、clip、transform 和资源创建。
- `Widget.Paint` 只画自身；GUI 内核在返回后自动按树顺序绘制子节点。
- 每个 Widget 获得独立的局部原点、结构 clip 和 Identity 局部 transform。
- ScrollView 用真实内部 viewport 表达内容裁剪，绘制、命中测试和结构一致。
- `platform/graphics.Painter` 的 Surface 帧接口和三个后端均不改变。

详细契约见 `doc/DesignWidgetPainter.md`。

退出条件：不存在 `SubPainter`、`PaintChildren` 或 GUI 无参数 `Begin/End`；状态
失衡与 panic 可恢复；Window/Popup 共用遍历入口；完整测试通过。

## 4. P1 · 现代外观基础

### P1.1 三平台透明表面与 Linux GUI Integrated

常规窗口推荐 Native/Integrated；None 仅面向特殊自绘需求。None 的 Chrome
区域协作和 macOS 显式 BeginResize 适配已实现，光标由调用方负责；macOS
真机缩放验收仍待执行。Linux GUI 自绘 Integrated 和 Caption 双击交互已实现：
透明圆角主体、实线边框、GTK4 风格圆形控制按钮，不绘制 GOUI 阴影。

透明绘制已扩大为三平台 Window/Popup 共用并实现，见 [透明绘制](DesignTransparency.md)；
三平台底层呈现已由用户验证，GUI Window/Popover 透明选项与背景样式已接入，GUI 示例待体验。
指定输入区域/鼠标穿透已按用户决定取消，旧草案仅作历史记录。透明角落仍属于矩形输入表面。
GUI Integrated 使用 None + Transparent；平台仍报告实际能力和 Unknown 装饰观察，不模拟 HitTest。
实现、能力失败策略及两种 Painter 的验证见 [GUI Window Chrome](DesignGUIWindowChrome.md)。

### P1.2 当前主线：Modern 样式与 PopoverMenu

按 [Modern 样式设计](DesignModernStyle.md) 顺序独立交付：

1. BoxShadow 样式值及三后端阴影颜色约定。
2. Widget.StyleChanged 与派生资源、测量和列表缓存失效。
3. 窗口装饰隔离：GUI／平台管理装饰，应用样式只改变窗口背景。
4. UI 内部响应 Settings 变化并合并 RequestUpdate。
5. 独立、显式启用的 `theme/modern`：亮暗、主题色、系统字体及完整菜单阴影规则。
6. [PopoverMenu 外观](DesignPopoverMenuAppearance.md)：消费样式，接入透明外壳与统一菜单内容。

不增加另一套 Theme 系统；nil custom StyleSheet 保留最小 GUI 兜底，不默认启用
Modern。文本编辑重设计不在本轮范围。六步之后再推进 Overlay。

第 1 步代码已完成：Software／GLX 彩色阴影像素测试及全仓库测试通过，Windows
Direct2D／OpenGL 与 macOS 平台测试目标编译通过；Windows／macOS 运行验收待执行。
第 2 步代码已完成：Widget.StyleChanged 延迟合并派发，Label／TextInput、ListView
和菜单自然尺寸缓存已接入；包括 Scrollable 绕过 Measure 的入口、Popover 资源重建
及局部样式名变更。稳定帧继续复用 TextLayout 和 Painter 图像缓存。
第 3 步代码已完成：自绘边框和窗口按钮不再读取应用装饰规则或 Button 样式，
私有亮暗配色跟随窗口背景；多倍缩放 Software 像素／几何测试、全仓库测试及
Windows／macOS GUI 交叉编译通过，三平台装饰和窗口交互真机验收待执行。
第 4 步代码已完成：GUI Settings 初始化快照，轮询随 Run 开始／结束；UI 内部唯一
监听自动合并重建，退出／失败断开并阻止过期更新，相同样式表继续去重。
全仓库测试、Settings 专项竞态检查及 Windows／macOS GUI／UI 交叉编译通过，
系统设置切换真机验收待执行。
第 5 步代码已完成：独立 theme/modern 提供亮暗、主题色、字体及完整菜单阴影规则，
Primary 已按后续反馈改为主题色实底与显式 PrimaryContent，默认无普通描边；
仅 Primary 的键盘焦点按最新请求使用亮色深灰 #414147／暗色浅灰 #D8D8DE，
不按主题实底或内容前景选择，鼠标焦点不变，沿用既有 2 DIP 贴边绘制；
回归验证模式对应的固定颜色，不承诺与任意 Primary 实底的对比目标；
不扩展样式字段或公共绘制，其他按钮不变，demo 导航选中保持中性；
配色、焦点及内容归属契约见 [Modern 预设](DesignModernPresets.md)，本轮桌面验收独立记录。
Button／MenuButton 按体验反馈默认关闭焦点边框，保留样式启用能力；HeaderBar 最小高度收紧至 40 DIP，
Linux 控制图标缩至 8 DIP、点击区域不变。全仓库测试、250 组配色对比度回归、
Windows／macOS GUI 和 Modern 交叉编译通过；`example/modern` 供三平台外观验收。
第 6 步代码已完成：PopoverMenu 消费菜单样式；透明圆角外壳、阴影占位、稳定锚点、
菜单行 TextLayout、输入关闭和透明创建失败降级均已接入。模型／文字资源生命周期、
Software 多倍缩放像素和 Pango 状态换色测试通过；全仓库测试与 Windows／macOS
GUI、macOS 平台测试目标编译通过。`example/modern` 已增加普通与长菜单入口。
三平台菜单外观验收独立推进；P1.3 已按后续确认的普通容器方案实现 GUI Overlay。

### P1.3 普通 Overlay 容器与窗口内覆盖内容

从原 P3 提前，后续设计收敛为普通 Widget 容器，详见 [Overlay 设计](DesignOverlay.md)。
Window 不管理特殊图层；Overlay 可放在窗口根部、局部内容区，也可以嵌套。

- GUI 基础已实现：SetChild、AddOverlay／RemoveOverlay、逐节点 Fill 开关和位置查询信号。
- 主 Child 决定期望尺寸；覆盖节点默认按内容测量，Fill 使用父级 Tight 约束；对齐由使用者计算。
- 复用普通控件树的绘制、裁剪、命中、焦点及语义快照，不增加通用穿透属性。
- 查找栏按内容尺寸浮动；确认层铺满，内部面板居中。Dialog 行为和 Toast 管理由独立组件负责。
- Menu 和 ComboBox 下拉继续使用原生 Popover，不自动切换承载方式。
- UI 薄适配已实现：OverlayItem 链式 Fill／OnPosition，主节点与覆盖列表独立协调；复用 GUI 信号与语义树，不添加包装 Widget。
- UI 协调扩展统一为 Bin／Container 挂载目标；Overlay 使用普通适配器，ListView 行复用同一生命周期机制，Root 不按具体控件类型分支。
- 不包含窗口边缘退避或焦点模态，后续独立推进。不依赖窗口透明或 Linux 完整 CSD。
- 已补齐布局、事件分发、嵌套确认层、信号、生命周期和绘制裁剪测试；应用场景真机体验待完成。

原生 Popup 圆角、阴影集成仍为按需后续能力；三端透明表面已单独实现。旧
[Popup 外观方案](DesignPopupAppearance.md) 已归档，不再作为当前实施要求。

### P1.4 样式驱动 Icon 与后续静态 SVG

当前接入改为 oksvg v0.1.0 的解析/Rasterize，删除 GOUI 自有 SVG 补偿；
缓存、着色和资源限制仍由 icon/svg 管理，见 [DesignSVG](DesignSVG.md)。
后续独立切片已将 Software Painter 迁移到同版 rasterx/scanFT，并移除 srwiley 依赖；
绘制 API、资源归属及预乘契约不变，验证结果见 Plan。
本机窗口验收进度见 Plan，不将底层库验收等同于 GOUI 后端验收。

首个绘制型 Icon 切片已实现，详见 [Icon 设计](DesignIcon.md)：

- `gui.Icon` 接受公开 IconSource.Image 接口，传入所需物理像素尺寸与自身样式前景，等比居中显示最终图片；默认 16 DIP。固定多尺寸图片、SVG、自定义 Software 离屏绘制统一接入。
- `ui.Icon` 为薄适配，支持 Size、Source 和普通 Style；不改 Image，不增加资源注册系统。
- UI 每次协调直接设置 Source，不推断相等性；GUI 重新取图后复用相同不可变图片的原生资源，普通重绘保留请求缓存。
- Tint 已移除 RGBA/NRGBA 逐像素分配；真实 SVG 示例与基准已补齐。连续弧线解析已在自有 oksvg fork 修复并提交上游 PR，GOUI 固定直接依赖 fork；Brain/People 离屏独立对照通过，三平台窗口验收仍单独跟踪，见 [SVG 设计](DesignSVG.md)。
- 创建时验证：icon.NewImage 固定图片集合，svg.Parse 完成格式检查；Image 只提供最终图片，不返回 error。缺失结果显示占位符，不发送渲染错误信号。
- 具体资源属于 icon.Image、icon/svg、icon/draw；资源着色共用 icon/internal/pixels，gui/ui 不依赖具体实现，graphics 不承载资源工具。
- GUI 兜底与 Modern 正文色、AccentIcon 主题色规则；不向子控件继承父级颜色。
- 包内布局、样式、UI 协调、语义与 Software 像素测试；窗口验证入口为
  `tests/window/ui/icon`，三平台视觉验收待执行。
- 普通画刷重复预乘已按 [绘制颜色契约](DesignGraphicsColor.md) 统一修复三后端及文字颜色入口，不由 Icon 补偿；Windows/macOS 运行验收待执行。

受限 SVG 切片已实现，见 [SVG 设计](DesignSVG.md)：可选 icon/svg 包，默认前景着色、
WithRawColors 保留原色；SVG Source 缓存原始像素与着色结果，Icon 持有最终图片/原生缓存，替换资源在
End 后释放。全仓/race/像素测试和 Windows/macOS 交叉编译通过；窗口验收待执行
（`tests/window/ui/svgicon`）。

以下原始目标是后续按需求扩展的范围，不是首版已经支持的完整列表：

- 支持 path、基本图形、group、transform、viewBox、fill/stroke、dash、线性与
  径向渐变、opacity、clip、mask、use 和可替换颜色槽。
- 排除 text、script、animation、filter、外部资源和浏览器 CSS。
- 解析留在可选资源适配包，`gui` 负责主题颜色解析和资源生命周期，`ui` 只提供声明式值适配。

SVG 后续退出条件：内置图标能随亮暗与主题色切换，三个绘制后端在规定 profile 内结果
一致，unsupported 内容返回明确错误。

## 5. P2 · Window 与 Popup 现代样式

### 浮层样式

- 窗口内查找栏、确认面板、Toast 等普通 Widget 使用 GUI 样式；Overlay 容器本身不定义背景或遮罩。
- Menu 和 ComboBox 下拉保留原生 Popover 承载及其样式驱动外观，不迁移到 Overlay。
- 确认组件自行处理遮罩点击和结果信号；完整键盘模态、焦点恢复等另行设计。
  不把原生 Popup 的“owner 收到的鼠标必在浮层外”机制用于窗口内组件。

### Window

GUI 接入已按 [主动 Chrome 信号服务](DesignGUIWindowChrome.md) 实现：Window.Chrome()
返回非 nil 服务，所有标题栏协作使用通知/查询信号。Window 唯一拥有 Controls，内容保持完整客户区；
HeaderBar 为单 child 容器，可有多个，自动避让 Chrome 报告的按钮区域。
ChromeControls 只查询已布局顶部区域的 Height，ChromeInfo 的几何信息只保留 ControlsBounds；没有窗口级 TitleBarHeight 配置。自绘 Controls 是窗口独立的内部控件树，
不插入应用根节点，仍使用统一 EventDispatcher。Linux Integrated 在原生不支持时采用 GUI 自绘，
所需透明能力缺失时才尝试 Native；显式透明请求不降级。默认仍为 Native。
GUI 不再公开 HitTest/BeginMove/BeginResize 转发。以下平台能力说明不代表 GUI 公共接口；
HeaderBar 已提供 UI 单 child 绑定及 Captions 按 ID 扩展；GUI 根据实际命中路径的焦点能力和控制器类型作保守自动拖动判定，特殊区域通过 ConnectDragRegion 覆盖，不增加 Widget/EventController 元信息。
上一版 WindowChrome 已通过用户三平台验证；本轮 Controls 归属/避让及 HeaderBar 自动拖动变更需重新真机回归。

- 系统窗口装饰继续作为默认，保证兼容性和平台一致性。
- 一体化标题栏是 opt-in，而不是强制伪造统一窗口按钮。
- `WindowChrome` 协调窗口拥有的 Controls 并报告原生/自绘占用区域；HeaderBar 自动留位，不建立通用障碍避让系统或隐藏根控件。
- 原生按钮归平台窗口，GUI 仅通过专用适配器协调客户区内的局部占用；普通 Widget 不读取 FrameMetrics。
- `Window` 保留跨平台宿主共同特征，`DesktopWindow` 增加最小尺寸、互斥 `State/RequestState` 与 `SetHitTest`；不把桌面能力强加给未来移动端，不提供通用 Restore 或按钮权限掩码。
- `ControlsRect()` 查询客户区 DIP 下的原生按钮占位，不增加专用通知；GUI 在布局及已有尺寸/状态变化时重查。
- platform 已增加 `SetControlsPosition(*geometry.Point)`：macOS Integrated 按客户区 DIP 放置原生按钮组，nil 恢复默认，不改变按钮所有权、大小或间距；Windows/X11 明确不支持。macOS 内容视图关闭隐式拖窗，客户区拖动仅由 `BeginMove` 发起；新输入/定位行为的真机验证以及 GUI 原生按钮布局适配仍待完成。
- 新合同迁移与 Windows/macOS Integrated 平台实现已完成，详见 [Window Chrome](DesignWindowChrome.md)、[Desktop Window](DesignWindowManagement.md) 和 [Hit Test](DesignWindowHitTest.md)。HeaderBar/WindowControls 的 GUI 信号接入已实现并由用户确认三平台验证。Linux 平台仍不报告 Integrated；GUI 现已通过透明 None 表面实现无阴影的圆角窗口装饰。
- 原生交互按能力拆分：Windows 保留 `SetHitTest`，`BeginMove/BeginResize` 返回不支持；Linux/macOS 的 `SetHitTest` 返回不支持，Linux 提供 EWMH 移动/缩放，macOS 提供原生移动、不模拟客户区缩放。GUI Chrome 内部先尝试 `SetHitTest`，仅在不支持时从正常输入控制器调用交互请求，应用只使用 Chrome 信号。
- Windows/macOS `Integrated` 半自绘保留原生平台机制，Linux 不伪装支持 Integrated。
  Linux 透明表面及无阴影的 GUI Chrome 已完成；完整客户区背景／布局、最终四角擦除、
  实线边框、圆形按钮和仅输入的 resize 热区
  由 GUI 协作；八方向边缘光标已接入最终区域查询，X11 按系统主题加载并监听配置变化。
  GUI 自绘按钮仍走正常输入、控制器与信号链路，
  原生按钮保留系统所有权；Snap 和各平台交互需真机验收。
- Windows 实现已按 ModernWindow 修订为 `WS_POPUP | WS_THICKFRAME | WS_MAXIMIZEBOX` 与 DWM 顶部 1 物理像素扩展；普通态保留 1px 顶边，最大化直接使用当前显示器工作区。`None/Integrated` 不再补偿创建/最小尺寸，实际客户区以 `SizeEvent` 为准；Windows 10/11 的激活边框、任务栏与多屏最大化仍待 GOUI 真机验收。

退出条件：默认窗口行为不回归；支持一体化的平台保留原生交互，不支持的平台明确报告能力；窗口与
Popup 在亮暗、主题色和缩放下形成一致视觉体系。

## 6. P3 · 高级 GUI 能力

**TableView 首版代码及本机主要场景已实现／验证（2026-10-05）**，见 [设计与验证](DesignTableView.md)。
2026-10-30 补充列 Visible 与 Expand：保留隐藏列配置，按实际视口分配剩余空间，
基础宽度与分配宽度分离。全仓／race、独立 X11 六组窗口操作与 Windows／macOS
交叉编译通过；原生验收缺口及详细契约见 DesignTableView §16 与 Plan。
面向多列记录展示，组合现有 ScrollView／ListView，支持固定表头、稳定行身份、
行虚拟化、列宽拖动、选择、排序请求、菜单及 UI 声明。先以独立回归稳定 ListView
的 RequestLayout／Refresh 与历史尺寸估计契约，不新增 InvalidateMeasurements，
不向核心加入表格特例；widgets／widgets/ui、独立样式和 TableInfo 快照已完成。
全仓、相关 race、无 DISPLAY 表格测试通过；Linux/Xfwm4 Software 1x UI、
OpenGL 1x GUI 与 Software 2x UI 的已操作场景通过。Windows amd64／macOS arm64
交叉编译通过，原生桌面和完整 2x 验收待完成。额外 Linux arm64 编译被既有 libc
SYS_PIPE／SYS_POLL 绑定阻塞，未扩展本切片的平台修改范围。
首版不扩展成电子表格，不引入完整二维模型、编辑事务或横向列虚拟化。
边框／背景补充已完成：内外水平／垂直线、斑马色、自绘内容安全区域均由样式与
表格内部布局处理，不增加 Style 公共字段、Painter 或 UI 协调接口。1x/2x 像素
回归及本机指定 Software/OpenGL 场景通过，目标系统原生验收仍待完成，见设计 §14。

按依赖和实现风险排序：

Overlay 已在 P1.3 实现为普通容器；确认框、Toast 等组合组件及 UI 薄适配后续单独交付。

**TreeView 首版已实现**，详细方案和验收记录见 [设计](DesignTreeView.md)。
复杂控件位于 widgets／widgets/ui，采用通用树模型、稳定节点 ID、展开平铺
及虚拟化，首版包括单／多选、键盘导航、按需加载、自定义行、上下文菜单、样式和 Snapshot。
ListView 补 Refresh／Reveal，实际滚动复用既有 ScrollView；延迟行构建仍以 BuildContext
为唯一入口，借用节点并动态获取当前 Root，完成回调延后到行挂载后，Coordinator 仅负责
移交。本机 Linux/X11/Xfwm4 Software 1x UI、OpenGL 2x GUI 核心交互已验证；
Windows amd64／macOS arm64 仅交叉编译，原生桌面验收待完成。
后续质量调整已区分状态、内容和结构刷新，复用行壳、保留离屏宽度估计；修正信号
重入与子控件右键传播，补齐选中行／展开器交互样式，统一 Reveal 完成通知。
Modern 树选中背景及当前项边框已改为随亮暗模式切换的中性色，不受主题色影响。
ListView／TreeView 命令式模型／Delegate 设置现为显式重新安装；重复声明的模型
引用由 UI 适配器判断并跳过，不在 GUI 用通用相等函数推断。需要跨重建保留树状态
时复用稳定模型指针；非指针模型每次声明按替换处理。
不以树拖放重排、行内重命名或多列树扩大本轮边界；后续继续既定高级控件路线。

历史应用验证使用 `example/filemanager`（2026-11-03已移除，当前入口为 Demo 和专项窗口例程）：
不新增控件 API，使用现有树／列表、公开 Pick、
自定义行及 DragDrop，实现内存同级排序、子树移动和多选校验。本机 Software 1x
主要交互及 OpenGL 1x 排序／亮暗通过；Windows／macOS 仅交叉编译。内容区域方案
不能覆盖私有缩进／展开器，后续可组合行外壳及拖动滚动能力仍待设计，见 TreeView
设计第 10 节；不以此例程宣称完整树拖放或文件管理器已经完成。
例程两侧右键菜单已补齐：复用树菜单接口，列表适配留在例程内；提供信息、目录展开和
选择集合移动，不新增核心 API。菜单逻辑、全仓／race 和本机 Software 1x 交互通过，
Windows／macOS 仍仅交叉编译，见 TreeView 10.5。
例程分割宽度已按 SplitView 受控契约绑定应用状态，选择及重建等操作保留拖动值；
回归、race、全仓及本机 Software／OpenGL 1x 验证通过，见 TreeView 10.6。
例程标题栏已移出正文留白，按既有高度协作恢复 Linux 控制按钮居中；正文保留留白
并充满剩余空间，本机 Software／OpenGL 1x 及回归验证通过，见 TreeView 10.7。

1. **SplitView**：基础实现已完成，见 [设计](DesignSplitView.md)。代码位于 `widgets`／
   `widgets/ui`：两区嵌套、默认按内容建立比例、固定一侧／显式比例、约束及尺寸恢复、
   9 DIP 命中区／1 DIP 中性色线、独立可覆盖的悬停／拖动样式、既有拖动竞争、
   焦点后的键盘调整与 Snapshot 范围；焦点不保持指针高亮。
   本机 Software 1x UI 和 OpenGL 2x GUI 核心交互通过；Windows/macOS 仅交叉编译，
   桌面验收待完成；不扩展平台能力、Docking 或全局键盘导航。
2. **TextView**：纯文本多行编辑，包含选择、Clipboard、IME、滚动、undo/redo；
   按 [文本编辑设计](DesignTextEditing.md) 先实现 TextModel 和 TextView，再将经过验证的
   编辑逻辑复用到 TextInput。共享模型、独立视图，以 Cluster 为交互最小单元，
   ScrollView 外包；目标为 1～10 MB 常规多段落文档，首版不做富文本和超长单段落优化。
   首版开发已完成：排版/输入契约、模型、TextView 视口排版、Cluster
   选择/导航、共享模型、剪贴板、撤销、IME 预编辑投影与计时器交互已接入；
   TextInput 已复用私有编辑核心，UI 与 modern 样式已接入；窗口验证以本机为主，
   Windows/macOS 原生离屏由 remote-shell 验证，其他平台窗口用例由用户验收，
   不再因远端桌面访问条件阻塞后续开发。RTL 选区视觉收起和 Pango 离屏编辑
   回归已补齐，CoreText 度量及接入单行/多行编辑器的 RTL/组合字符离屏回归已在
   macOS 15.7.7 实际运行通过；Windows 10 22H2 的 DirectWrite 度量、编辑回归、
   1x/2x 文字预乘透明度及 win32 字符组装/提交来源测试也已实际通过。
   resize 锚点已统一到正文 clip 顶部，消除小数行高偏移振荡；三平台真实排版的
   连续重排回归通过，窗口用例增加可辨识的编号段落。
   连续宽度往返现保留原逻辑字符；已修正 Pango 栅格化时意外重新换行，以及
   1.50.6 复制游标导致的跨字体 run 度量漂移；包内像素和度量回归覆盖，
   本地 Software 2x 编号窗口已复验宽度往返。Pango 范围样式覆盖已改用原生
   AttrList.Change，补齐嵌套/交叉覆盖、透明清除和字体/装饰线恢复回归。
   OpenGL（llvmpipe）2x 编号窗口宽度往返已复验；修正远距离导航与浏览锚点
   的优先级及小数范围请求收敛，三平台原生离屏、Linux 两后端末尾导航通过。
   UI OpenGL 2x 已补重建/主题状态保持、10 MiB 全文 Clipboard 及 Cluster/RTL
   选择删除撤销验证；普通文字未提交已定位为隔离桌面继承了缺失服务的
   @im=fcitx，@im=none 本地输入法的真实键入/Submit 对照通过，生产逻辑未变。
   UI Software 1x 已补法语 AZERTY、死键、AltGr 及运行中切换 US international
   的字符提交核对；单行与 1 MiB 共享多行均经原生输入验证。
   两平台窗口提交/组合/Clipboard/交互及后端矩阵仍待用户验收。验证细节见设计文档，不能把
   Linux Software 1x 阶段验证视为三平台整体验收。Linux OpenGL（llvmpipe）2x
   已补真实大文本剪贴板及 Fcitx 内联组合/撤销验证；root-style 撤销/重做与
   Software 2x 提交/撤销已验证。callback 候选定位要求原生库支持该扩展：
   libX11 1.7.5 拒绝，临时加载 1.8.4 验证跟随，不以 GUI 补偿掩盖限制。
   Software 末页全选空交集裁剪、XIM 失联后失效句柄及预编辑残留已修复；
   UI Software 2x / 10 MiB 的 Clipboard 精确核对、重建/主题/只读、IME 以及
   原生组合字符/emoji/RTL 选择删除撤销已验证；组合期间关闭窗口正常退出。
   libX11 同步调用期间服务退出导致的 Reset 阻塞仍是已知限制，
   后端和三平台完整矩阵仍待用户验收，不计作已通过。

每个控件必须同时完成 Measure/Arrange、输入、焦点、信号、生命周期、样式和语义
快照，再增加对应 `ui` View。

## 7. P4 · 桌面系统集成

窗口初始居中采用 GUI `WindowOptions.Center` 与 UI `Center(bool)`；仅按初始 Size
在隐藏创建阶段定位一次，不增加 owner、显示器模型或预布局机制。实现与包内、独立
窗口用例已补齐，本机及远端 Win10/macOS 的三种 Chrome、指定应用 1x/2x 与定位保持
验收通过；Xfwm4 未指定初始位置的 Hide/Show 既有重新定位已记录，不扩大修复范围。
真实系统 DPI／多屏等缺口见 [窗口契约](DesignWindowManagement.md#explicit-initial-centering)。

构建打包辅助工具独立于运行时，首个切片为 `cmd/goui` 的 TOML、原生资源生成、
二进制构建和 macOS app / Linux 安装目录树，见 [构建打包](DesignBuildPackaging.md)。
DEB/RPM、签名和权限不阻塞本切片，不包含 AppImage 或系统库复制。
命令代码、资源／构建／打包逻辑测试及本机 Linux 启动切片已完成；Windows/macOS
原生构建、图标、窗口操作已验收。macOS 路径别名的测试误判改为实际目录身份判断，
原生旧失败复现与修正后命令包测试／race／vet 通过，不修改生产实现。
Linux 桌面安装集成仍待验收，Linux arm64 的既有 libc 编译问题待单独修复。

### 托盘图标

- 每个 Application 最多一个托盘项。
- 首版只有图标、可访问名称和点击信号，不包含原生上下文菜单。
- 图标生命周期属于 Application；退出时确定性释放。

### 通知

- 只支持应用进程运行期间发出的本地通知。
- 不包含冷启动激活、计划通知、推送或跨进程持久队列。
- 平台层只报告能力和发送结果；GUI 决定 unsupported fallback。
- Windows 仅在系统自带 API 能够按项目现有风格动态探测、动态加载时实现；否则
  明确不支持，不强制依赖 Windows App SDK，也不降级为旧托盘气泡。

系统集成与核心 Widget 不互相阻塞，但在 SVG 图标和 Application 生命周期稳定后
实施可减少重复资源方案。

## 8. 依赖与推荐顺序

DevServer 的独立补全切片见 [DevAutomation](DesignDevAutomation.md)：dev 管理短期 ref，
通过公开 Window / Popover 输入入口提交事件及已确认文本；不重定义 Snapshot，
不增加内核自动化注册表、截图或无障碍系统。实现、全仓及 race、本机 Software/OpenGL
1x/2x 的协议窗口验收已完成；Windows/macOS 仅编译通过，原生运行及真实 IME 组合验收待执行。

```text
BoxShadow 样式 → 样式钩子 → 窗口装饰隔离 → UI Settings → Modern → PopoverMenu
Widget Painter + 上述样式基础 ─── 普通 Overlay ─── 查找栏 / Dialog / Toast 组合
Linux 透明 + 圆角背景 / 内部 ClipRect ─── Linux GUI Integrated（无阴影，已实现）
Modern StyleSheet + 静态 SVG ──────── 现代控件
DragEventController ──────────── SplitView
TextModel ───── TextView ──────── TextInput 复用
SVG + Application 生命周期 ───── Tray / Notification
```

当前 Linux GUI Integrated 无阴影切片已实现；下一主线按 P1.2 的六步顺序实施。
GUI Overlay 基础已实现；随后按需增加 UI 薄适配和窗口内组合组件。
Menu 与 ComboBox 下拉继续使用原生 Popover。
Overlay 不以透明呈现作为运行前提；指定窗口输入区域不再列入当前路线。
SVG 按控件需要安排；SplitView、TextView 分别独立交付，P4 按真实应用
需求安排。原生 Popup 圆角/阴影集成不阻塞当前主线。

局部重绘、场景图、完整响应式系统、富文本和通用手势仍是候选方向，
只有真实需求或性能数据证明收益后再进入正式切片。

</details>


### 移动正式平台入口收敛（2026-11-05）

- [x] 迁移共享窗口/队列至 platform/internal/mobile，保持固定启动 ABI。
- [x] 补齐 platform/darwin/ios 与正常平台工厂，复用既有排版和绘图。
- [x] 通过正式工厂重新验证两端 Software/GLES 与目标生命周期。
- [x] 将原生制作、无原生编译器消费、测试组包路径固化到仓库脚本。
- SafeArea、原生触摸/IME、正式组件发布及真机验收继续独立推进。

验收：独立 X11 受控副本全仓 3516 通过、10 既有跳过，mobile/mobilebase race 通过；
远端 Mac 的 Android API30 1x 与 iOS26.3 Simulator 3x，Software/GLES 四条正式工厂
路径及旋转/后台恢复通过，18 处原生截图采样通过。Windows/macOS 桌面仅编译，
iOS device 仅链接。首次 Scene 前 GPU、触摸/IME、安全区和真机仍未完成。
具体边界与材料见 DesignMobilePlatform 第 11 节；尚未提交。


### 移动固定入口与 .syso 对照（2026-11-05）

- [x] 在仓库外验证 Go 汇编入口及 .syso，区分原版/临时修改的 Go 链接器。
- [x] 原版 Go 链接器 + 最小 .syso/Go 回调注册，在 Android/iOS Simulator 原生
  ABI harness 验证初始化、线程、GC、栈增长和回调；iOS device 只链接。
- [ ] 保持原版 Go 链接器，比较现有最小 cgo 导出归档与 .syso 的复杂度后确定入口。
- [ ] 移除统一 C/Objective-C 窗口宿主模型依赖，平台适配回归 Android/iOS Go 包。

本轮未改生产代码或依赖；实验结果不等同于真实移动窗口/生命周期验收。
具体证据、失败与边界见 PlanMobileBuild 第 17 节。

### 移动端基座收敛

- Android/iOS 的窗口、系统主线程接入与软件呈现由平台 Go 包负责；EGL/EAGL
  上下文实现归 graphics/opengl，通过小接口借用平台原生目标及生命周期许可。
- 最小标准 cgo 入口归档、UIKit 协议元数据、Java Typography helper 分别归属，
  原生源由 Go 生成器输出仓库外；消费端不安装原生编译链。
- 验证进度见 [PlanMobileConvergence](PlanMobileConvergence.md)。后续仍需正式移动
  组件分发、真机、触摸/IME、SafeArea、GUI/UI 集成及商店发布支持。

## 应用反馈缺口修复（2026-11-19）

四项独立修复分支及暂缓的 macOS 文件过滤见 [PlanFrameworkGapFixes](PlanFrameworkGapFixes.md)。
实施与验收结果在该文档统一维护。

### 小数位置裁剪

Software／OpenGL／Direct2D 统一保守像素包络，NanoVG v0.0.14 修正 AA 模板清理；
Linux 两后端及 Windows Direct2D／Software 原生回归通过。Windows OpenGL 原生
像素格式不可用、macOS 无登录桌面的窗口验收仍有缺口；契约和验证见
[PlanFractionalClipping](PlanFractionalClipping.md)。

### 旋转圆弧质量

NanoVG v0.0.15 降低了误差，但history仍反馈锯齿。后续修复由v0.0.16提供，在通用
填充边界按轮廓面积合成，使用Context复用的行表纹理，保留凸轮廓快路；细分容差经实际
视觉与成本对照选为1/32，与覆盖率修复独立提交。Linux覆盖率及连续角度回归、
history帧率对照通过，GOUI已固定正式依赖v0.0.16，无本地replace。
成本、Software严格直边差异和完整范围见上述文档。Direct2D独立质量问题、
Windows OpenGL／macOS及移动端原生窗口验收缺口仍保留。
