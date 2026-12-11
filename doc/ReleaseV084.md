# GOUI v0.8.4 发布说明

状态：**已发布（2026-12-11）**。比较基线为 v0.8.3；同步发布
Demo **0.8.4 / build 1**，下载见 [GOUI v0.8.4](https://github.com/golang-gui/goui/releases/tag/v0.8.4)。
发布源码固定为提交
[72d4a3766b8f02a2b411bb31c5db83a8a92196a8](https://github.com/golang-gui/goui/commit/72d4a3766b8f02a2b411bb31c5db83a8a92196a8)。

当前仍处于 v0.x，升级前请检查下面的 API 与行为迁移，特别是 DrawingArea、
自定义 Painter 实现和像素对齐策略。

## 主要变化

- **像素对齐：** Painter 提供 PixelSnapAuto、PixelSnapNone 和 PixelSnapPrefer，
  图元对齐统一在绘制后端处理。GOUI_PIXEL_SNAP 支持 auto、custom、none；
  Icon 和 Image 支持独立选择像素对齐策略。布局、滚动和动画仍保留连续 DIP。
- **绘制与滚动：** 修正视口位置、嵌套裁剪和绘图状态隔离，文字整体原点参与
  像素对齐；修正负坐标半像素处的文字取整和 Direct2D 曲线参考精度。
- **DrawingArea：** 绘图回调直接使用当前控件的 Painter，不再固定使用软件目标
  和内置整区域位图缓存。应用可以自行决定数据、图片或离屏结果的复用方式。
- **子树缩放：** 新增 gui.Zoom 和 ui.Zoom，在布局、绘制、命中、输入坐标、
  语义边界和滚动范围之间统一应用正向等比缩放，保留可滚动内容的虚拟化。
- **移动安全区域：** Android/iOS 提供可选的 WindowSafeArea 观察，新增
  gui.ContentBox 和 ui.ContentBox，按实际分配位置及选边处理安全区域退让。
  修正应用缩放覆盖下的移动触摸坐标。
- **列表与布局：** 修正虚拟列表的自然宽度、布局失效和高度累计，减少 SplitView
  的重复测量，优化样式规则查询。Label 的文本期望宽高按整块文本向上取整到 DIP，
  减少分数期望尺寸造成的空间不足，实际分配仍服从连续布局约束。
- **诊断与演示：** Diagnostic HUD 使用 FPS 标题、左右对齐的名称和值，简化帧说明；
  Demo 的尺寸动画使用连续绘制，自定义绘图示例使用新的 DrawingArea 行为。

## 从 v0.8.3 升级

### DrawingArea 直接绘制

构造函数和绘图回调签名保持：

```go
type DrawFunc func(p Painter, size geometry.Size)

func NewDrawingArea(draw DrawFunc) *DrawingArea
func DrawingArea(draw DrawFunc) *DrawingAreaView // ui
```

- 删除 gui.DrawingArea.ConnectShouldDraw 和 ui.DrawingAreaView.OnShouldDraw。
  绘图函数在每次实际 Paint 中执行，不再通过这两个入口决定是否重新生成位图。
- SetDrawFunc 更换回调并请求重绘；业务数据更新后调用 RequestPaint。
  绘图函数本身不会自动启动持续帧。
- 回调使用当前目标的控件局部 DIP 坐标，继承真实绘制位置、裁剪和缩放。
  nil 回调不绘制，也不清除下方已有内容。
- Painter 仅在回调期间借用，不得保留。通过它创建的图片可以跨帧使用，但绑定
  创建它的实际 Painter；迁移宿主或销毁时，由资源所有者负责释放或重建。
- 原先依赖独立软件目标的 ClearPath 会改为擦除当前目标已有像素，包含控件下方
  内容，仍受结构裁剪和 Transform 约束。需要隔离擦除时，先在独立目标中绘制再合成。
- 依赖复杂静态内容缓存的应用，需要自行保留并管理缓存；本次不承诺频繁重绘时
  绘图回调无需重新执行。详见 [DrawingArea](DesignDrawingArea.md)。

### Painter 与 PixelSnap

自定义 gui.Painter 实现和测试替身需要补齐：

```go
IntersectClipRect(rect geometry.Rectangle)
SetPixelSnap(mode gui.PixelSnapMode)
```

自定义 graphics.Painter 实现需要补齐 SetPixelSnap 和 PixelScale。
Save/Restore 包含像素对齐状态，每个 Widget.Paint、DrawingArea 和 AfterPaint 回调
从局部 Auto 开始；父控件绘图回调的设置不会隐式传给子控件。

GOUI_PIXEL_SNAP 在创建实际 Painter 时读取并保存，后续环境变化只影响新 Painter：

| 环境值 | Auto | None | Prefer | 显式 SnapRect |
| --- | --- | --- | --- | --- |
| auto 或未设置 | 图元默认对齐策略 | 保留几何 | 请求支持的对齐 | 对齐 |
| custom | 保留几何 | 保留几何 | 请求支持的对齐 | 对齐 |
| none | 保留几何 | 保留几何 | 保留几何 | 返回原值 |

值区分大小写。其他值，包括 true 和 false，回退到 auto。需整体关闭时使用 none。
这些选项不控制抗锯齿、字体 Hinting、图片采样或裁剪取整。

SnapRect 输入与输出均为局部 DIP，支持零尺寸矩形查询对齐点；仅用于绘制阶段，
不能将结果反馈到布局、事件或动画。PixelScale 只用于位图、SVG 和离屏资源的
分辨率选择。自定义容器不再通过 ChildPaintOffset 参与隐式子树像素位移修正。

### 图片、文字与连续动画

- DrawImage 的 Auto 默认只在纯平移且源像素与目标物理像素 1:1 映射时对齐原点。
  Prefer 还会在支持的正向等比变换下请求原点对齐；尺寸、宽高比和正常采样保持不变。
- gui.Icon/gui.Image 使用 SetPixelSnap；ui.Icon/ui.Image 使用 PixelSnap 修饰符。
  它们的 Auto 不覆盖当前 Painter 状态，None 请求连续几何，Prefer 请求支持的对齐；
  GOUI_PIXEL_SNAP=none 始终优先。
- 要求整个缩放动画连续时，显式选择 PixelSnapNone，避免经过恰好 1:1 尺寸时切换
  到对齐原点。Painter 不感知动画、静止或滚动状态。
- 文字整体布局原点参与 PixelSnap，字形内部位置、字体度量和 Hinting 保持独立。
- Label 对整块文本的期望宽高向上取整到 DIP，不逐字或逐行取整；baseline、实际
  Arrange 尺寸和父级硬约束仍保留原有精度。依赖精确自然宽高的布局应复核间距。

### Zoom 与 ContentBox

```go
ui.Zoom(content).Scale(1.25)
ui.ContentBox(content).InsetEdges(ui.InsetAll)
```

Zoom 默认倍率为 1；无效倍率恢复为 1。放在 ScrollView 外会同时缩放滚动条与内容，
放在其内部则只缩放内容。Zoom 不安装快捷键、不识别缩放手势，也不修改系统 DPI。
已有 Painter.SetTransform 仍是当前绘图回调的局部变换，不替代布局缩放。

ContentBox 默认处理四边，可通过 InsetEdges 选择物理边。普通容器和 Surface 不自动
退让，缺少有效安全区域观察时不额外退让；安全区域不表示键盘遮挡，也不改变完整
客户区。详见 [SafeArea 与 ContentBox](DesignContentBox.md)。

## Demo 与分发范围

Demo 0.8.4 / build 1 从上述同一冻结提交构建，正式目标继续为
Windows amd64、Linux amd64/X11 和 macOS arm64。基础页、打包配置及发布附件的
版本一致；macOS ZIP 中的 app 已完成 Developer ID 签名、Apple 公证和票据装订。
Windows EXE 未做 Authenticode 签名。三平台附件、构建来源及 SHA256 见
[Release](https://github.com/golang-gui/goui/releases/tag/v0.8.4) 的 BUILD-INFO.md 和 SHA256SUMS。
源码操作说明见 [Demo](../example/demo/README.md#v084-展示与发布准备)。

Android/iOS 继续属于实验性支持。安全区域和触摸修正不代表完整移动产品支持，
移动 Popover、Back 输入和完整原生 IME 尚不在本版支持范围内。本次不扩大正式
Demo 的分发架构或窗口系统。

0.8.x 仍为当前维护系列，重点维护最新迭代；本版 DIP 类型仍为 float32。
兼容性与发布流程见 [Release](Release.md)。

计划在 **v0.9.0** 将逻辑 DIP 与共享几何计算从 float32 直接迁移为 **float64**，
改善长文档、大列表和大坐标下的数值精度。这将涉及公共 API 的数值类型；与 DIP
相关的 float32 变量、回调签名和自定义实现需要按届时的迁移说明调整。本项尚未
实施，不属于 v0.8.4 的类型变更，详见 [float64 DIP 迁移计划](HiDPI.md#float64-dip-v090)。

## English summary

GOUI v0.8.4 introduces explicit pixel snapping modes, direct DrawingArea painting,
layout-aware Zoom containers, and optional mobile safe-area placement through
ContentBox. Rendering fixes cover fractional scrolling, nested clipping, text
origins and Direct2D curve precision. Virtual-list sizing and layout invalidation,
SplitView measurement and stylesheet lookup are improved. Label rounds the desired
text width and height up to whole DIP while preserving continuous allocations.

DrawingArea no longer provides ConnectShouldDraw/OnShouldDraw or an internal pixel
cache. Its callback uses the current target's borrowed Painter on every actual
paint; applications own any caching and image lifecycle. ClearPath now affects
that current target rather than an isolated DrawingArea software surface.

Custom GUI Painter implementations must add IntersectClipRect and SetPixelSnap;
graphics Painter implementations must add SetPixelSnap and PixelScale.
GOUI_PIXEL_SNAP accepts auto, custom and none. The policy is captured when a
Painter is created; none suppresses all geometry snapping, including SnapRect.
Icon/Image expose local policies, and animations requiring continuous geometry
should explicitly select PixelSnapNone.

Demo 0.8.4 / build 1 is available for Windows amd64, Linux amd64/X11 and macOS arm64
from the [Release](https://github.com/golang-gui/goui/releases/tag/v0.8.4). All three
artifacts use the frozen source commit listed above. The macOS app is Developer ID
signed, Apple-notarized and stapled; Windows has no Authenticode signature. See the
attached BUILD-INFO.md and SHA256SUMS for provenance and checksums. Mobile support
remains experimental and does not include mobile Popover, Back input or a complete
native IME implementation.

For v0.9.0, logical DIP and shared geometry are planned to migrate directly from
float32 to float64 to improve precision for large documents, lists and coordinates.
This will change public numeric API types and require migration of DIP-related
typed values, callbacks and custom implementations. v0.8.4 continues to use float32;
see the [migration plan](HiDPI.md#float64-dip-v090).
