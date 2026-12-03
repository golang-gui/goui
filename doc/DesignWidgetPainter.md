# Widget Painter 设计

> 状态：已实现（2026-09）。本文是 `gui.Painter`、Widget 自绘和 GUI
> 子树遍历的权威说明。Surface 帧与平台图元见 `platform/graphics.Painter`；
> Transform 的矩阵约定见 `DesignTransform.md`。

## 1. 定位

GOUI 将绘图上下文和 Widget 树遍历严格分开：

- `platform/graphics.Painter` 绑定 Window/Popup surface，负责
  `Begin(width, height, scale)`、`End`、提交帧和平台资源。
- `gui.Painter` 是一次 `Widget.Paint` 中已经准备好的局部绘图上下文。
- GUI 内核负责遍历 Widget 树、建立局部原点、限制结构裁剪并恢复状态。

这与 Qt 的职责划分一致：`QPainter` 管理绘图状态和图元，QWidget 绘制体系
管理子控件，而不是让 Painter 认识 Widget。GOUI 不复制 QPainter 的全部可变
pen/brush 状态；Brush 和 stroke width 仍显式随绘制调用传入。

<a id="immediate-rendering-direction"></a>

### 即时绘制与后续优化（2026-11-25）

当前继续采用传统即时绘制：Widget 在同步 Paint 中通过 gui.Painter 提供本次绘制
指令，GUI 管理遍历和作用域，platform 绘制实现负责设备坐标、栅格化和呈现。
这里的“即时”描述绘制接口，不改变 Widget 树和声明式 UI 的既有职责，也不要求
后端每次图元调用都立即提交 GPU；后端仍可在现有帧内组织和批量执行命令。

当前优先满足应用开发需要，完善控件、绘制正确性和实际使用中的性能问题。
场景图、跨帧保留渲染节点及独立合成体系不属于当前目标，不作为功能交付的前置。
后续允许根据真实应用需求和测量结果调整，不预先建立另一套渲染树或公共接口。

像素网格换算与对齐算法继续由底层统一实现。样式 helper 处理普通背景和边框的
共同几何；需要保持共同外框的复合图形可使用现有 SnapRect 查询，再计算内部几何。
这不改变布局、命中和语义边界，也不将后端覆盖率、抗锯齿或坐标转换错误交给
控件补偿。连续动画和任意曲线继续遵守各图元的小数坐标契约。

后续渲染优化保留以下评估方向，尚未确定实现或排期：

- 将共同外框、圆角、边框及图形组合关系保留到统一的渲染位置，在已知最终变换、
  缩放和裁剪后执行适当的对齐，减少控件分别处理像素网格的需要。
- 按需求评估绘制指令记录、节点或子树复用、合批及缓存，明确所有权、失效和释放。
  即时 Painter 接口可以与内部命令记录共存，不预设需要重设计 Widget 或 ui 层。
- 场景图描述、矢量渲染和系统合成分别评估。合成已栅格化内容不能修复其中已有的
  模糊边缘；记录独立图元也不会自动恢复共同几何。性能和质量收益须通过相同环境、
  后端和内容规模的对照确认，不能仅因采用场景图就宣称改善。

参考边界：[GTK4 绘制模型](https://docs.gtk.org/gtk4/drawing-model.html)区分节点构建、
缓存与渲染；[GTK 4.18.6 边框处理](https://github.com/GNOME/gtk/blob/4.18.6/gsk/gpu/gskgpunodeprocessor.c#L1898)
保留外轮廓、宽度和颜色交给边框绘制操作；Windows App SDK 1.8 的
[IsPixelSnappingEnabled](https://learn.microsoft.com/en-us/windows/windows-app-sdk/api/winrt/microsoft.ui.composition.visual.ispixelsnappingenabled?view=windows-app-sdk-1.8)
是明确的 Visual 对齐选择；Apple 的
[Core Animation Basics](https://developer.apple.com/library/archive/documentation/Cocoa/Conceptual/CoreAnimation_guide/CoreAnimationBasics/CoreAnimationBasics.html)
说明内容缓存和合成动画。以上用于理解职责与取舍，不构成 GOUI 的实现或性能承诺。
路线状态见 [Roadmap](Roadmap.md#future-scene-graph)。

## 2. 公共接口

```go
type Painter interface {
    Save()
    Restore()

    NewImage(src image.Image) (graphics.Image, error)
    PixelScale() float32
    SetClipRect(rect geometry.Rectangle)
    ClearPath(path graphics.Path)
    SetTransform(matrix geometry.Transform)
    SnapRect(rect geometry.Rectangle) geometry.Rectangle

    FillRect(rect geometry.Rectangle, brush graphics.Brush)
    FillRoundRect(rect geometry.Rectangle, radius float32, brush graphics.Brush)
    FillEllipse(center geometry.Point, xRadius, yRadius float32, brush graphics.Brush)
    FillPath(path graphics.Path, brush graphics.Brush)
    DrawLine(p0, p1 geometry.Point, strokeWidth float32, brush graphics.Brush)
    DrawRect(rect geometry.Rectangle, strokeWidth float32, brush graphics.Brush)
    DrawRoundRect(rect geometry.Rectangle, radius, strokeWidth float32, brush graphics.Brush)
    DrawEllipse(center geometry.Point, xRadius, yRadius, strokeWidth float32, brush graphics.Brush)
    DrawPath(path graphics.Path, strokeWidth float32, brush graphics.Brush)
    DrawTextLayout(origin geometry.Point, layout typography.TextLayout)
    DrawImage(rect geometry.Rectangle, img graphics.Image)
}
```

`gui.Painter` 不提供以下能力：

- 无参数 `Begin/End`：Widget 不拥有帧或绘制作用域的生命周期。
- `PaintChild` / `PaintChildren`：Painter 不知道 Widget 树。
- `Clear`：清理 surface 是 host 的帧操作，不是局部 Widget 操作。
- 单独的 `DeviceScale`：栅格内容使用包含当前变换的 PixelScale，避免只处理 DPI。

Painter 只能在同步执行的 `Widget.Paint` 内使用，不能保存到字段、异步调用或
并发调用。`NewImage` 返回的 `graphics.Image` 除外：Image 是独立的后端资源，
可以按其生命周期契约跨帧持有，但创建它时使用的 Painter 仍不能被持有。

PixelScale 返回物理像素/DIP 比例：surface HiDPI 乘当前变换的最大伸长，包含
非均匀缩放与剪切；退化/非有限比例为零。平移不影响它。Icon 等资源使用实际
分配尺寸与该比例决定栅格尺寸，而不是使用声明 Size 或仅屏幕 DPI。

内部 `newPainter(base, bounds, scale)` 显式接收本帧的基础缩放比例，与平台
Painter.Begin 使用同一个值；构造后不再修改。普通测试显式传 `1`。

`SnapRect` 查询与 FillRect/FillRoundRect 相同的外框对齐结果，输入/输出均为
Widget 局部 DIP，包含控件在窗口内的平移、当前用户平移和帧缩放。四边分别取
最近物理像素，复用各后端的 pixelsnap.Rect；用户旋转、缩放、错切时原样返回。
查询不绘制、不修改状态，也不受 clip 是否为空影响。复合图形可以先求共同外框，
再从中计算内部圆心等几何；不能仅按 PixelScale 取整局部位置，因为它不包含平移。
平台 graphics.Painter 提供同名契约，gui.Painter 在已有绘制作用域内转发，不公开
原生变换或 backend 对象。第三方 Painter 实现须补齐此方法。查询本身不会使
Path、椭圆或动画位置自动取整，各图元遵循自己的绘制契约。

普通图片的原尺寸对齐直接归 `graphics.Painter.DrawImage`：总变换只有平移且
目标物理宽高分别等于源像素宽高时，只对齐最终起点，保留尺寸与结构裁剪。
其他图片缩放和用户旋转、缩放、错切、镜像仍使用原坐标；原尺寸平移按物理像素步进。
GUI 的 Icon／Image 无须调用 SnapRect 或声明专用选项。具体规则见
[原尺寸图片的设备像素对齐](DesignGraphicsColor.md#原尺寸图片的设备像素对齐2026-11-26)。

图片的帧内释放属于 platform Painter 的资源生命周期：Image.Destroy 立即逻辑失效，
底层资源延迟到 End 消费或丢弃命令后释放。gui.Painter 不提供 AfterFrame，控件
替换资源时直接 Destroy。Icon 从已准备资源获取图像，不通过 Painter 或 App.Post
发送渲染错误通知；Post 不表示 GPU 已完成，也不用来释放绘制资源。

### 滚动内容的共同绘制位移（2026-12-03）

容器可实现ChildPaintOffset() (offset, anchor geometry.Point)，请求把已有子项位移
作为一个整体对齐。GUI遍历通过底层SnapRect计算Snap(anchor+offset)-Snap(anchor)，
只对后续子树绘制追加与原位移的差值。自身绘制及视口clip不移动，不改Widget.Rect、
命中或Snapshot；离开子树恢复父状态。零位移与原有画面相同。

ScrollView及TableView独立表头使用这项能力，保留字体hinting和图片采样。
Direct2D只通过NO_SNAP关闭重复的布局基线吸附，不改变原生字形抗锯齿模式。可见移动以物理像素为粒度，逻辑位置保留小数；不将物理像素对齐等同于
整数DIP滚动或任意子像素呈现。末端参考、超长列表及验证边界见
[滚动设计](DesignScrolling.md#134-连续内容的绘制)。

## 3. Widget 的使用方式

### 兄弟顺序与相对重排

Widget 是有序树。`Children()` 返回直接子节点的兄弟顺序：正序绘制、逆序命中；
默认 Snapshot 保持同序。使用顺序的布局（如 LinearBox）按此排列；具体控件也可
以自身的页面列表等数据决定布局，兄弟顺序不是通用内容索引，更不是键盘焦点顺序。
WidgetBase 的挂载列表是共同来源，不能只覆盖 Children 的返回顺序而不改变该列表。

控件实现者通过下列 helper 重排，不向 Widget 或 Container 接口增加自由排序要求：

```go
func (w *WidgetBase) MoveChildBefore(child, sibling Widget)
func (w *WidgetBase) MoveChildAfter(child, sibling Widget)
```

- Before 放到 sibling 紧前方；sibling 为 nil 时放到末尾（默认绘制最上层）。
- After 放到 sibling 紧后方；sibling 为 nil 时放到开头（默认绘制最下层）。
- child 与非 nil sibling 必须是同一接收者的直接子节点。child 为 nil、参数相同、
  位置已满足、节点已销毁或归属不符均无操作，不返回错误。
- 不接收未挂载节点，不跨父节点移动。AddChild/RemoveChild 继续负责挂载与卸载。
- 不改变归属、Root、可见性、焦点、控制器，不触发 mount/unmount；实际变化请求
  布局、绘制和语义更新。现有语义更新 hook 尚为保留入口，Snapshot 查询直接读取新顺序。
- 此操作可能影响布局，不是 paint-only 的 ZIndex。应用应使用具体控件的内容 API，
  如 TabView.MovePage；不再保留按绝对索引操作挂载列表的 MoveChild。

参考 GTK4 的 [insert_before](https://docs.gtk.org/gtk4/method.Widget.insert_before.html)
和 [insert_after](https://docs.gtk.org/gtk4/method.Widget.insert_after.html) 文档（查阅版本
4.23.4）：相对兄弟定位、nil 首尾语义及“用于控件实现者”的分层。GOUI 不复制其
插入与重排合并行为，只允许已有同父节点重排。GTK 4.18.6 的
[默认 snapshot 源码](https://github.com/GNOME/gtk/blob/4.18.6/gtk/gtkwidget.c#L735-L744)
正序遍历兄弟，但 GTK snapshot 是绘制过程，不等同于 GOUI 语义快照。
Flutter [move](https://api.flutter.dev/flutter/rendering/ContainerRenderObjectMixin/move.html)
同样提供同父节点相对移动，默认 [paint](https://api.flutter.dev/flutter/rendering/RenderBoxContainerDefaultsMixin/defaultPaint.html)
与 [hit test](https://api.flutter.dev/flutter/rendering/RenderBoxContainerDefaultsMixin/defaultHitTestChildren.html)
分别正序、逆序；GOUI 采用这一默认配对，不引入独立叠放属性或新的渲染树。

### 局部绘制

`Widget.Paint` 只绘制当前 Widget 自身。普通控件不需要保存状态：

```go
func (b *Badge) Paint(p gui.Painter) {
    bounds := geometry.Rect(0, 0, b.Rect().Width, b.Rect().Height)
    p.FillRoundRect(bounds, 6, b.background)
    p.DrawTextLayout(geometry.Point{X: 8, Y: 4}, b.textLayout)
}
```

需要在同一次 Paint 内临时修改状态时，使用成对的 `Save/Restore`：

```go
func (c *Chart) Paint(p gui.Painter) {
    bounds := geometry.Rect(0, 0, c.Rect().Width, c.Rect().Height)
    p.FillRect(bounds, c.background)

    p.Save()
    p.SetClipRect(geometry.Rect(8, 8, bounds.Width-16, bounds.Height-16))
    p.SetTransform(c.dataTransform)
    c.drawSeries(p)
    p.Restore()

    p.DrawTextLayout(geometry.Point{X: 8, Y: 8}, c.caption)
}
```

容器也只画自身背景或装饰；子节点在返回后由框架绘制：

```go
func (p *Panel) Paint(painter gui.Painter) {
    bounds := geometry.Rect(0, 0, p.Rect().Width, p.Rect().Height)
    painter.FillRoundRect(bounds, 8, p.background)
}
```

子节点按照添加顺序绘制，最后一个子节点位于最上方；命中测试反向遍历同一
顺序。需要覆盖其他子节点的装饰应表示为最后一个装饰/Overlay Widget，不能在
父 Widget 中手工调用子节点的 `Paint`。

## 4. 自动遍历

每个 Window 和原生 Popup 在一帧中只创建一个 GUI `painter`。内部遍历等价于：

```text
paintWidget(widget):
    忽略 nil 或不可见 Widget
    保存父结构状态
    建立 Widget 窗口原点和结构 clip
    调用 widget.Paint
    恢复 Widget 入口绘图状态
    按顺序 paintWidget(visible child)
    恢复父结构状态
```

遍历直接读取 `WidgetBase` 的规范 children slice，不调用会复制 slice 的公开
`Children()`。因此 `Paint` 必须只读 Widget 状态，不能在绘制过程中修改树。

父 Widget 的显式 clip 和 transform 在进入第一个子节点前已经恢复。子 Widget
只继承由 Widget 层级形成的窗口原点和结构 clip，不继承父 Widget 的绘图状态。

2026-11-04：进入 Widget 时若结构 clip 为空，跳过自身 Paint 与整个子树。
部分可见照常调用 Paint；布局、状态和 Snapshot 不因剔除改变。Paint 不是时钟或
生命周期回调。屏幕查询、请求过滤及 RenderWidget 的独立目标规则见
[DesignDrawable](DesignDrawable.md)。

### 布局后绘制准备（2026-11-09）

Root 提供 `ConnectBeforePaint(func()) signal.Handle`，在 GUI 线程读取本帧布局结果，
准备跨控件的几何关系或派生绘制缓存。Window、系统 Surface 与 Popover 共用入口；
不扩充 Widget 接口，不增加准备队列，也不改变已有 Painter 的资源使用方式。

```text
ConnectFrame -> 样式更新 -> 本帧布局及窗口装饰分配
             -> ConnectBeforePaint -> Painter.Begin
             -> Widget/装饰绘制 -> ConnectAfterPaint -> Painter.End
```

- 每次有效的宿主绘制尝试通知一次，没有重新布局的帧也通知。连接本身不安排帧，
  空闲时不会因存在连接而持续绘制；隐藏、销毁或原生目标不可用时不通知。
- 这是本帧既定布局步骤之后的准备，不保证所有待处理失效都已消除；虚拟列表等
  在布局中提出的后续请求仍保留，不引入反复布局直到收敛的循环。
- 不传 Painter，不直接绘制，不同步重建声明式 UI 或修改控件树。准备只更新自身
  的派生数据；测量与分配继续由 Measure/Arrange 负责。
- 回调提出的 RequestLayout/RequestPaint 由现有机制合并到后续帧，不重入当前
  布局或清掉请求。一个回调销毁宿主、隐藏或撤销目标后，后续回调和 Begin 停止。
- 连接按既有信号顺序执行，支持 Block/Unblock/Disconnect。控件所有者在卸载时
  断开自己的连接；销毁后的通知通过生命周期检查防护，不清空所有信号兜底。
- RenderWidget 只执行离屏绘制，不触发宿主的 Frame/BeforePaint/AfterPaint。
  依赖离屏尺寸的自身资源继续在控件现有的布局/绘制路径准备。
- 准备回调被调用不表示 Painter.Begin、GPU 提交或最终呈现成功。准备 panic 继续
  向上传播，正常完成帧清理，不在 Begin 前调用 End。

ConnectFrame 位于布局之前，适合更新动画值；ui.BuildContext.AfterUpdate 仅表示
声明式协调结束，不能替代此入口。资源的 NewImage/Update 和延迟释放契约不变。

参考 Qt Quick 6.8 的 [updatePolish](https://doc.qt.io/qt-6.8/qquickitem.html#updatePolish)
理解准备与绘制分离，但不照搬其可执行布局的阶段。GTK4 的
[before-paint](https://docs.gtk.org/gdk4/signal.FrameClock.before-paint.html) 是帧开始，
Flutter 的 [addPostFrameCallback](https://api.flutter.dev/flutter/scheduler/SchedulerBinding/addPostFrameCallback.html)
位于流水线完成后，都不是 GOUI 本接口的时序。以上公开契约核对于 2026-11-09；
GOUI 的实际阶段按上图与回归测试确定。

## 5. 坐标、Transform 与 Clip

Painter 内部状态为：

```go
type painterState struct {
    scopeClip geometry.Rectangle // Widget 树确定的窗口坐标裁剪
    clip      geometry.Rectangle // 当前有效窗口坐标裁剪
    offset    geometry.Point     // Widget local -> window 的原点
    userXform geometry.Transform // 当前 Widget 的局部绝对变换
}
```

进入 Widget 时：

```text
offset    = parent.offset + widget.Rect().Pos
scopeClip = parent.scopeClip ∩ Translate(widget local bounds, offset)
clip      = scopeClip
userXform = Identity
```

绘制图元仍接收 Widget-local 坐标，有效矩阵为：

```go
geometry.Translate(offset.X, offset.Y).Multiply(userXform)
```

`SetTransform` 是替换操作，只影响当前 Widget。本设计不把 paint transform 传播
给子树，因为布局、命中测试和语义边界目前都没有相应变换。未来若需要整体缩放
或旋转控件树，应增加统一影响绘制、输入和语义的 Widget/scene 能力。

`SetClipRect` 也接收 Widget-local 矩形，但它属于布局空间：先平移到窗口坐标，
再与不可扩大的 `scopeClip` 求交。它不随 `userXform` 旋转或缩放。当前底层只提供
轴对齐矩形裁剪；精确的变换路径裁剪留给单独的 ClipPath 设计。

连续调用 `SetClipRect` 会在 `scopeClip` 内替换前一次显式 clip，而不是持续求交。
要临时缩小后恢复，应使用 `Save/Restore`。空有效 clip 会在 GUI 层抑制所有绘制，
底层仅以全零 `Rectangle{}` 表达“取消平台裁剪”，其他零面积矩形保持为空裁剪。

GUI 保留 DIP 交集，Software、OpenGL 和 Direct2D 只对最终交集换算一次物理像素
包络：左上向下取整、右下向上取整。边界相交的像素完整保留，包络外不得写入；
空逻辑交集不能因取整而重新参与绘制。裁剪不重复叠加抗锯齿覆盖率，任意路径仍
保留自身的抗锯齿和小数坐标。普通轴对齐图元继续按 `SnapRect` 的就近取整契约绘制。

这是硬矩形裁剪，邻接的小数逻辑区域可以共用一个边界像素，不承诺精确子像素蒙版
或圆角子树裁剪。不要分别扩大祖先后再求交，也不靠修改控件位置或增加固定留白
补偿后端。文字位图区域与图元使用相同包络；完整设计及验证见
[小数位置裁剪](PlanFractionalClipping.md)。

## 6. 状态平衡与诊断

- `Save` 保存当前 clip 和 transform。
- `Restore` 只能弹出当前 Widget 自己保存的状态；越过 Widget 入口立即 panic。
- Paint 正常返回但遗漏 Restore 时，框架先恢复入口状态，再用包含 Widget 类型和
  ID 的信息 panic。
- Paint 自身 panic 时，框架恢复 clip、transform、保存栈和父状态，然后继续传播
  原始 panic，不用附带诊断覆盖它。

状态恢复既是调试检查，也是隔离保证：一个错误 Widget 不会把绘图状态留给后续
兄弟节点或下一次子树绘制。

## 7. ScrollView viewport

ScrollView 使用真实的内部结构节点表达裁剪，而不是特殊 Painter 调用：

```text
ScrollView
├── scrollViewport
│   └── content
├── vertical ScrollBar
└── horizontal ScrollBar
```

- viewport 的矩形等于扣除可见滚动条后的 content area。
- 普通内容以负 scroll offset 排列在 viewport 内；虚拟内容仍通过
  `Scrollable.LayoutVisible` 接收 offset。
- viewport 的 Widget 边界自然成为内容及后代的结构 clip。
- 滚动条是后置兄弟节点，因而绘制和命中顺序都位于内容之上。
- `ScrollView.Child()` 仍返回 content，但 content 的真实 `Parent()` 是 viewport。
- 语义快照过滤 viewport 和滚动条，只暴露应用内容。

## 8. 验证要点

- Widget-local 坐标、嵌套窗口原点和祖先结构裁剪。
- 父 Paint 状态不影响子节点，兄弟节点相互隔离。
- 可见性、树顺序、空 clip 和连续替换 clip。
- Save/Restore 嵌套、越界、遗漏以及 Paint panic 后恢复。
- ScrollView viewport 的绘制裁剪、滚动条命中顺序和语义过滤。
- Window 与 Popup host 使用同一个自动遍历入口。

## 路径擦除与宿主 AfterPaint（2026-10-28）

ClearPath 是当前局部坐标中的一次性擦除，遵循 Transform、HiDPI、显式 Clip 与
不可扩大的结构 Clip。覆盖率同时衰减预乘 RGBA，不改变随后绘制的状态。
它会擦除下层像素，不是子树裁剪；父 Widget.Paint 仍先于孩子，不增加 PaintChildren。

Root.ConnectAfterPaint 在树和宿主装饰完成后、提交前提供完整表面 Painter 与
局部 bounds。每个回调均独立恢复状态、检查 Save/Restore 平衡；Paint 的同步借用、
不改树/销毁/嵌套绘制规则同样适用。RenderWidget 不触发此宿主信号。
Linux Integrated 的最终四角擦除在该信号之后。完整契约见
[DesignGraphicsClipping](DesignGraphicsClipping.md)。

## 四角圆角（2026-11-04）

DrawBoxShadow 接收 geometry.CornerRadius；统一值通过 UniformCornerRadius 构造。
四角背景和边框复用 graphics/utils 的路径生成工具，统一背景／边框保留快捷路径。
graphics.Path 保留 MoveTo／Hole 等指令记录及遍历能力，几何轮廓与曲线换算不放在
graphics 类型包。PathHole 标记几何构造器生成的反向孔洞轮廓，遍历不在第一处Close
提前结束；不引入窗口或样式专用Painter接口。
样式辅助函数不建立子树圆角裁剪。详见 [DesignCornerRadius](DesignCornerRadius.md)。

Path.MoveTo 追加新轮廓，Path.Hole 标记当前反向轮廓为孔洞；二者只记录指令，
不生成形状或反转控制点。Path.Grow 预留额外 float32 指令槽位，返回值须接回；
不改变路径内容或暴露内部切片。CurrentPos 返回记录中的实际位置，Close 回到
当前轮廓起点，Hole 不移动当前位置。
