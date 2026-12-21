# Widget Painter 设计

> 本文说明 `gui.Painter`、Widget 自绘和 GUI 子树遍历。
> [绘制范围与裁剪](#bounded-widget-paint) 由控件实现者声明。
> Surface 帧与平台图元见 `platform/graphics.Painter`，矩阵约定见 [Transform](DesignTransform.md)。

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

### 即时 Painter 与内部场景图

当前继续采用传统即时绘制：Widget 在同步 Paint 中通过 gui.Painter 提供本次绘制
指令，GUI 管理遍历和作用域，platform 绘制实现负责设备坐标、栅格化和呈现。
这里的“即时”描述绘制接口，不改变 Widget 树和声明式 UI 的既有职责，也不要求
后端每次图元调用都立即提交 GPU；后端仍可在现有帧内组织和批量执行命令。

长期保留 `Widget.Paint(p)` 的调用方式。近期由 Painter 在当前帧执行绘制，
以后可以在相同回调内记录不可变的绘制节点，由渲染器执行。两条路径共享绘制顺序、
局部 DIP、状态隔离和结构裁剪。Widget 树继续负责布局、事件、焦点和语义。
应用无需构建或管理渲染节点。当前继续即时执行，记录与复用只在实际需求和测量支持时评估。

`RequestPaint` 表达绘制内容失效。控件在影响外观的数据变化时请求重绘，
不能依赖每次呈现都会调用 Paint 来推进动画、变更业务状态或释放资源。
Paint 仍在 GUI 线程同步完成，Painter 只在回调作用域内有效。

像素网格换算与对齐算法继续由底层统一实现。样式 helper 处理普通背景和边框的
共同几何；需要保持共同外框的复合图形可使用现有 SnapRect 查询，再计算内部几何。
这不改变布局、命中和语义边界，也不将后端覆盖率、抗锯齿或坐标转换错误交给
控件补偿。连续动画和任意曲线继续遵守各图元的小数坐标契约。

记录时保留原始几何和 PixelSnap 策略，在已知最终变换和设备缩放时由 graphics
统一对齐。可评估 `DrawBorder` 这类语义化图元，保留外框、四角、边、宽度和颜色。
背景与边框需要共享外框或覆盖关系时，记录须保留这种组合关系。graphics 接收绘制
参数，样式选择和状态解析留在 GUI。这里的图元名称仅作示例。

显式 `SnapRect` 和 `PixelScale` 必须在回调中立即返回结果。若滚动改变了查询点
相对设备像素网格的位置，已用 `SnapRect` 构造的路径可能需要重录。若 Zoom 或设备倍率改变了
`PixelScale`，依赖该值的位图也可能需要重建。记录型 Painter 应追踪查询依赖，
复用前验证其结果，无法证明仍然有效时重新执行相应回调。自动对齐的图元保留 DIP，
避免在录制和回放时各取整一次。

若后续评估场景图，按以下顺序验证，每一步都与相同后端、缩放和内容规模的即时执行路径对照。

1. 单线程记录与回放。验证复合边框、裁剪、透明合成、`ClearPath`、文字和离屏输出等价。
2. 验证节点范围与跨帧复用。区分内容失效与位置变化，检查离屏期间的更新、滚动后
   重现、旧节点释放和分配成本。复核[旧版回放缓存的失效与生命周期问题](DesignPaint.md#2-历史决策与修正)。
3. 单独评估渲染线程。渲染侧只读取已冻结的绘制数据，不能访问活的 Widget 或可变
   TextLayout。须先解决图片和字形资源的线程亲和、在途帧引用、设备重建与销毁顺序，
   再比较帧延迟、GUI 线程占用和峰值内存。

[GTK 4.18.6 的节点复用](https://github.com/GNOME/gtk/blob/4.18.6/gtk/gtkwidget.c#L12019-L12064)
和 [GTK 的不可变对象约定](https://docs.gtk.org/gtk4/section-threading.html#immutable-objects-and-builders)
可用于评估记录和复用。[Qt Quick 6.8.2 的线程化渲染循环](https://github.com/qt/qtdeclarative/blob/v6.8.2/src/quick/scenegraph/qsgthreadedrenderloop.cpp#L522-L609)
展示了线程间的同步成本。引入场景图本身不保证并行渲染或性能改善。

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
    IntersectClipRect(rect geometry.Rectangle)
    ClearPath(path graphics.Path)
    SetTransform(matrix geometry.Transform)
    SetPixelSnap(mode PixelSnapMode)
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
    DrawBoxShadow(rect geometry.Rectangle, radius geometry.CornerRadius, shadow graphics.BoxShadow)
}
```

`gui.Painter` 不提供以下能力：

- 无参数 `Begin/End`：Widget 不拥有帧或绘制作用域的生命周期。
- `PaintChild` / `PaintChildren`：Painter 不知道 Widget 树。
- `Clear`：清理 surface 是 host 的帧操作，不是局部 Widget 操作。
- 单独的 `DeviceScale`：栅格内容使用包含当前变换的 PixelScale，避免只处理 DPI。

Painter 的有效期是当前同步回调，包括 `Widget.Paint`、`DrawingArea` 的绘图函数
和宿主的 `AfterPaint`。窗口 Painter 创建的 `graphics.Image` 按后端资源的
生命周期管理，可以跨帧持有。`DrawingArea` 使用当前控件的 Painter，
其图片遵循相同资源契约；Painter 本身不得逃逸回调。

OpenGL Painter 在成功提交窗口帧后可保留当前线程的上下文绑定。下次绘制重新检查
实际上下文和目标，窗口切换、目标替换或其他代码改变绑定时按需重新绑定。混用原生
OpenGL 的调用方应在使用前显式绑定自己的上下文。帧外资源操作、显式 ClearCurrent
和销毁继续清理相应绑定。上下文复用不会延长移动平台单帧绘制许可的寿命。

`SetPixelSnap` 使用 `PixelSnapAuto`、`PixelSnapNone` 和 `PixelSnapPrefer` 控制自动
像素对齐。每次帧、离屏绘制以及 GUI 绘制回调都从局部 `Auto` 开始，再由 Painter 保存的策略
解析。`common.GetPixelSnapMode()` 每次读取并解析当前环境变量 `GOUI_PIXEL_SNAP`；
Software、OpenGL 和 Direct2D 在创建 Painter 时读取一次并保存策略：

| 环境配置 | Painter 创建时保存的策略 |
| --- | --- |
| 未设置、空值或 `auto` | 按图元规则自动对齐，允许局部开关及显式 `SnapRect` |
| `none` | 禁用所有几何对齐，包括 `Prefer` 和 `SnapRect` |
| `custom` | 默认连续几何，允许 `Prefer` 和 `SnapRect` 显式对齐 |
| 其他值（含 `true` / `false`） | 回退到 `auto` |

值区分大小写。应用可以在创建 Painter 前设置环境变量，包括移动端读取持久化选择后
设置。已有 Painter 在普通帧、离屏绘制和显式查询中始终使用创建时的策略；之后修改
环境只影响新建 Painter，不改变已有窗口的策略，也不会让同一个 Painter 在帧间切换。
绘制 helper 显式接收 Painter 保存的策略，不自行读取环境。应用应在创建应用、窗口及
离屏绘制资源前完成启动配置，避免不同时间创建的 Painter 捕获不同策略。
`Painter.SetPixelSnap` 可在当前范围内选择模式；
`gui.Painter.Save/Restore` 保存和恢复当前值，子控件、兄弟控件及 AfterPaint 各自重新
从 `Auto` 开始。Icon/Image 的 `PixelSnap(Auto)` 继承当前 Painter，`None` 在自身绘制
期间关闭，`Prefer` 主动请求支持的图元对齐。局部模式与 Painter 保存的策略的关系为：

| Painter 保存的策略 | 局部 `Auto` | 局部 `None` | 局部 `Prefer` | 显式 `SnapRect` |
| --- | --- | --- | --- | --- |
| `auto` | 图元默认策略 | 连续几何 | 对齐支持的图元 | 对齐 |
| `custom` | 连续几何 | 连续几何 | 对齐支持的图元 | 对齐 |
| `none` | 连续几何 | 连续几何 | 连续几何 | 返回原值 |

`Prefer` 在满足变换条件时确定地执行对齐，不表示可任意忽略的提示，也不突破
Painter 保存的 `none`。局部 `None` 不禁止显式查询。文字整体原点参与该策略；字形
Hinting、抗锯齿、图像过滤和裁剪取整独立于该策略。

Painter 保存的策略是几何对齐的总约束，局部模式只控制绘制原语的自动对齐：

- `none`：底层自动对齐和上层显式请求均无效。`SnapRect` 直接返回输入的局部 DIP
  矩形或零尺寸点，不先变换再还原；`Prefer` 也不能覆盖它。
- `auto`：底层按图元规则自动对齐。上层可用 `None` 关闭、`Prefer` 主动开启，或用
  `SnapRect` 获取共同几何。`Auto` 恢复 Painter 创建时保存的策略。
- `custom`：底层默认不自动对齐。上层可用 `Prefer` 请求原语对齐，或用 `SnapRect`
  主动取得对齐几何；局部 `None` 不禁止显式查询。

上层只表达策略和组合关系，所有像素计算仍由 `graphics.Painter` 完成。GUI 样式 helper
中的 `SnapRect` 也是上层主动请求，因此在 `custom` 中仍可对齐，在 `none` 中保留原值。
`Prefer` 不会使任意 Path、曲线或不支持的变换开始自动对齐。DrawImage 在 `auto/Auto`
下只对齐纯平移且 1:1 映射的原点；在 `auto/Prefer` 和 `custom/Prefer` 下按支持的
正向等比变换对齐原点，均保留尺寸和采样。`PixelScale` 不受进程或局部模式影响。

当前没有 Widget 树的 PixelSnap 继承机制。每个 Widget.Paint、DrawingArea 和
AfterPaint 回调独立从 `Auto` 开始；父控件 Paint 内的设置不会传播给后代。
Icon/Image 的 `Auto` 只表示不覆盖当前 Painter 状态，不读取父 Widget 的配置。

默认值由 `platform/common` 统一解析，每个 Painter 的普通帧、离屏帧和 GUI 绘制回调
使用同一个已保存的策略；设备资源重建不重新读取环境。首次应用绘制状态必须实际
同步后端，不能因状态缓存的零值而跳过。
旋转、错切、反射和非均匀缩放
保留原始几何。设备缩放与用户平移、正向等比缩放共同决定像素网格。

非均匀缩放下，NanoVG v0.0.16 按矩阵平均伸长计算描边宽度，Software 按变换后两轴的
最大长度计算宽度。两条路径继续处理连续几何，像素对齐仅用于两轴描边比例一致的正向变换。
[NanoVG 描边实现](https://github.com/golang-gui/nanovgo/blob/v0.0.16/nanovgo.go#L750)

| 图元 | 自动对齐 |
| --- | --- |
| FillRect / FillRoundRect | 对齐外框，保留圆角半径 |
| DrawRect / DrawRoundRect | 对齐描边外框，保留宽度和圆角曲线 |
| DrawLine | 对齐水平或垂直线的法向描边边界，保留线长 |
| DrawImage | `Auto` 仅纯平移且 1:1 映射时对齐起点；`Prefer` 也对齐正向等比缩放下的起点，均保留宽高 |
| Ellipse / Arc / Path | 保留原始几何 |
| Text | 对齐整个 TextLayout 原点，保留内部字形位置与排版度量 |

`SnapRect` 在最终设备坐标中使用与自动矩形填充相同的边界算法。四边就近取整，
半像素向正无穷方向取整。结果是 Widget 局部 DIP，重复查询得到相同结果。
该查询独立于自动对齐开关和裁剪。组合图形可据此构造共同外框及内部几何，
并用 `Save`、`SetPixelSnap(PixelSnapNone)` 和 `Restore` 保留内部的相对位置及宽度。
零尺寸矩形也受支持：`p.SnapRect(geometry.Rectangle{Pos: point}).Pos` 返回对齐点，
宽高保持零。符合自动对齐条件的图片起点复用同一查询算法，包含 float32 可表示性
和幂等保护；不适合对齐的变换返回原值。不增加 SnapPoint 等细粒度接口。
普通图元直接使用自动对齐。布局、命中与动画仍使用原始 DIP 几何。

`DrawTextLayout` 的整体定位遵循相同的进程和局部模式：`auto/Auto` 默认对齐，
局部 `None` 或进程 `custom` 的局部 `Auto` 保留连续定位，`Prefer` 在进程
`auto/custom` 中请求对齐；进程 `none` 始终保留输入原点。对齐使用
`SnapRect(Rectangle{Pos: origin}).Pos` 的点算法，只支持平移和正向等比缩放，
旋转、错切、反射、非均匀或奇异变换保留原值。不感知滚动或动画状态。

每次 `DrawTextLayout` 只计算一次共同原点，字距、换行、行高和各行相对基线不变；
区域光栅化及文字位图块不得再次独立对齐。文字按有效分辨率光栅化，整体定位
不套用 DrawImage 的源像素 1:1 判断。Software/OpenGL 使用同一原点放置所有区域；
Direct2D 解析原点后仍使用原生 `NO_SNAP`，避免各行基线发生第二次吸附。
该选项不关闭原生字形 Hinting 或抗锯齿；原生字形采样允许平台差异。
Microsoft 的 [DrawTextOptions](https://learn.microsoft.com/en-us/windows/win32/api/d2d1/ne-d2d1-d2d1_draw_text_options)
将 `NO_SNAP` 定义为关闭垂直文字吸附，不能将它等同于关闭全部字形栅格化处理。

`PixelScale` 由平台 Painter 返回设备缩放与当前矩阵最大伸长的乘积。平移和
自动对齐开关不影响它。零比例或非有限值返回零。非均匀变换下，此值用于选择
位图、SVG 和离屏缓存的采样分辨率。像素位置、轮廓对齐和矢量几何由对应图元处理。

裁剪包络取整、抗锯齿、图像插值与文字 Hinting 均独立于绘制原语的自动对齐。
第三方 Painter 实现需提供新接口。图片定位与采样规则见
[图片起点的设备像素对齐](DesignGraphicsColor.md#图片起点的设备像素对齐)。

图片的帧内释放属于 platform Painter 的资源生命周期：Image.Destroy 立即逻辑失效，
底层资源延迟到 End 消费或丢弃命令后释放。gui.Painter 不提供 AfterFrame，控件
替换资源时直接 Destroy。Icon 从已准备资源获取图像，不通过 Painter 或 App.Post
发送渲染错误通知；Post 不表示 GPU 已完成，也不用来释放绘制资源。

### 绘制上下文的边界

给定绘制目标、倍率、局部原点和裁剪边界，`gui.painter` 就能执行一个绘制回调。
它持有数值坐标、裁剪、用户矩阵、对齐开关和保存栈。控件可见性、父子关系、分配矩形和
控件级诊断由 GUI 的树遍历处理。宿主的 AfterPaint、DrawingArea 绘图回调和
Widget.Paint 使用相同的回调隔离规则。只转发 `gui.Painter` 全部方法的包装器
必须得到相同的绘制结果，包括文字、选区和分页裁剪。

控件按照局部 DIP 提交形状。图标和位图缓存可用 `PixelScale` 选择采样分辨率，
复合边框、背景或轨道可用 `SnapRect` 取得共同外框。具体内容在视口中的位置
由布局所有者提供。[滚动布局](DesignScrolling.md#134-连续内容的绘制)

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
    p.IntersectClipRect(geometry.Rect(8, 8, bounds.Width-16, bounds.Height-16))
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

<a id="bounded-widget-paint"></a>

### 绘制范围与裁剪

| Widget 方法 | 坐标与职责 |
| --- | --- |
| `Rect() geometry.Rectangle` | 父级局部 DIP 中的布局分配，用于定位、命中与语义 |
| `PaintBounds() geometry.Rectangle` | 自身局部 DIP 中的保守绘制范围，只用于剔除自身 Paint |
| `ClipMode() ClipMode` | 声明是否按分配矩形实际裁剪自身或后代 |
| `Paint(p Painter)` | 按当前布局、状态与内容绘制自身，子项由 GUI 自动遍历 |

分配宽或高非正、控件隐藏或继承裁剪为空时，整棵子树跳过。其余情况分别判断
自身和后代。控件自行解释 StyleName、Part、State 与视觉顺序。遍历器沿用样式
生命周期，但不解析控件的样式或代画阴影。

### PaintBounds 与 Paint 的一致性

`WidgetBase.PaintBounds` 默认返回以 (0, 0) 为原点、大小与分配相同的矩形。
非空控件的声明须为有限矩形，至少覆盖这一局部矩形，以及自身 Paint 产生的所有
逻辑影响，包括外描边、阴影、焦点环、擦除和控件内变换后的图形。允许高估，
低估会导致内容在滚动边界提前消失。声明排除后代、父级平移、祖先 Zoom、设备缩放
和实际裁剪。框架负责设备覆盖余量。不得将绘制范围反馈到布局、滚动范围、命中或语义。

例如宽 80、高 32 的控件，若左右各外扩 8、上方 4、下方 12 DIP，可声明
`(-8, -4, 96, 48)`。该值不随父级滚动而改变。

```go
func (w *Card) PaintBounds() geometry.Rectangle {
    return w.WidgetBase.PaintBounds().Insets(-8, -4, -8, -12)
}
```

查询必须廉价、无副作用，可调用多次或完全不调用。`IsDrawable` 和重绘请求过滤
可能在样式更新之前查询。范围不确定时可返回覆盖所有状态的稳定上限。不能依赖
查询准备 Paint 所需的资源，不能触发布局、刷新样式通知、创建位图或请求重绘。
覆写 Rect 而自行保存分配的控件，在未挂载时也要支持查询的，应同时覆写 PaintBounds。

Paint 可以为不同目标重复执行，允许更新绘制资源缓存。使用已经采样的视觉状态，
不要在回调中推进动画、修改业务状态、控件树或布局、递归绘制或保存 Painter。
影响范围或内容的状态变化应在回调之外请求重绘。动态几何可声明完整动画周期的保守范围。

### ClipMode 声明与迁移

移除 `SetClipMode`。控件实现者覆写 `ClipMode()`，通常返回常量。需要对某个实例
增加限制时，可将它放在声明 `ClipChildren` 的容器中。动态改变裁剪模式的控件应向
Root 请求重绘，即使自身不可见，以清理原先绘制到外部的后代。未知位忽略。

| 模式 | 自身 Paint 的实际裁剪 | 后代实际裁剪 |
| --- | --- | --- |
| ClipNone（默认） | 继承 | 继承 |
| ClipSelf | 限于自身分配 | 继承 |
| ClipChildren | 继承 | 限于本层分配，可用 ChildrenClipper 收窄 |
| ClipAll（ClipSelf &#124; ClipChildren） | 限于自身分配 | 限于本层分配，可用 ChildrenClipper 收窄 |

```go
func (*Viewport) ClipMode() gui.ClipMode { return gui.ClipChildren }
```

Label、Image、Icon、DrawingArea、DropDown 和 ProgressBar 声明 ClipSelf。
Fixed 和滚动视口声明 ClipChildren。BorderBox 与 ContentBox 进一步将后代限制在
已分配的内容区，保护边框和安全区。局部内容仍可在 Paint 内用
`Save → IntersectClipRect → Restore` 收窄范围。该状态及用户变换不传给后代。

### 所有后代共用的裁剪区域

容器通过可选接口 `gui.ChildrenClipper` 声明一个对所有后代生效的矩形。
单子容器、多子容器和有内部结构子项的控件都可以实现它。

```go
type ChildrenClipper interface {
    ChildrenClipRect() geometry.Rectangle
}
```

只有 `w.ClipMode() & gui.ClipChildren != 0` 时框架才查询此接口。矩形使用容器
局部 DIP，原点相对于自身左上角。框架按容器自身的原点与倍率投影后，与继承
裁剪及本层分配求交。负坐标和超出分配的部分按相同规则处理。宽高任一非正或
任一分量非有限时跳过所有后代。需要完整区域时返回 `geometry.Rectangle{Size: w.Rect().Size}`。

每次遍历容器时在子项循环前确定公共边界。各子树只能继续收窄，后代调用
`Painter.SetClipRect` 也无法越过它。容器本身的 Paint 和 PaintBounds 不受该矩形
限制。BorderBox 与 ContentBox 都返回实际子项的分配矩形，无有效子项时返回空矩形。

在 GUI 线程读取当前几何，查询须廉价且无副作用。框架可能在 Paint 之外、
StyleChanged 之前重复查询，也可能跳过查询。不要在查询中触发布局、解析样式、
请求重绘或调用 IsDrawable。随布局变化的边界由正常布局更新，仅裁剪发生变化时
直接请求 Root 重绘，确保收窄时清除旧像素、扩大时显露新内容。

裁剪不改变布局、普通指针命中和语义边界。需要多个独立裁剪区域，或希望
视口的布局边界同时约束命中时，可将各组内容放在独立视口内。外层按完整分配
绘制装饰，在 Arrange 中将视口分配到局部 DIP 的内容矩形。视口声明
`ClipChildren`，子项的位置相对于视口左上角。需要绝对定位时可直接使用
`gui.Fixed`。例如[内缩视口用例](../tests/window/gui/clip_mode/main.go)把大于视口的
内容放在负坐标，随内缩变化重新分配视口。祖先 Zoom 和设备缩放由绘制遍历及
Painter 处理。视口是实际的控件树节点，布局、命中和语义应按该结构组织。

### 遍历与剔除

1. 检查传入裁剪、可见性和样式，复核生命周期，读取分配，累积局部原点与倍率。
2. 根据 ClipMode 分别计算自身与后代的结构裁剪。ClipSelf 下仅用分配矩形。
3. 允许外扩且分配已离开目标时，再查询 PaintBounds。将其映射到目标表面 DIP，
   在 graphics 端按最终设备像素包络判断，保留一物理像素的对齐与抗锯齿余量。
   不确定时保留绘制。该判断不改变实际裁剪，也不会将 PaintBounds 设为硬裁剪。
4. 自身可能可见时调用 Paint，恢复回调状态。只要后代裁剪非空，继续按树顺序遍历。

例如多个 ClipNone 容器已移出视口，卡片声明的外阴影仍伸入视口时，框架跳过这些
容器的 Paint，但调用卡片的 Paint。若祖先设置了 ClipChildren 且后代裁剪为空，
整棵后代子树都跳过。虚拟列表只考虑已挂载的行，PaintBounds 不改变回收策略。
`RenderWidget` 以目标节点左上角为原点，在独立目标内执行同一规则，输出尺寸仍按
分配计算。见[可绘制性与离屏目标](DesignDrawable.md)及[样式阴影](DesignShadow.md#gui-facade)。

参考 [Flutter 3.32.0 RenderBox.paintBounds](https://github.com/flutter/flutter/blob/3.32.0/packages/flutter/lib/src/rendering/box.dart#L3098-L3111)
的局部坐标约定和 [Qt 6.8.2 子树遍历](https://github.com/qt/qtbase/blob/v6.8.2/src/widgets/graphicsview/qgraphicsscene.cpp#L4678-L4724)
对自身与后代的独立判断。GOUI 要求范围至少包含分配，便于可见控件跳过查询。
[GTK 4.18.6 overflow](https://github.com/GNOME/gtk/blob/4.18.6/gtk/gtkwidget.c#L10768-L10782)
同样将裁剪策略交由控件实现者选择。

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

Widget 局部和窗口局部都使用 DIP。Widget.Rect 保存布局提交的父局部矩形。
普通滚动内容以负偏移分配，虚拟内容在 LayoutVisible 中提交可见项的位置。
绘制、命中、窗口坐标查询和可绘制判断共同消费这些矩形。

父局部位置、宿主内容倍率与祖先 Zoom 倍率按根到叶的顺序在 float64 中累计，在统一位置投影为 float32 的
窗口局部原点。绘制平移和 Snapshot 的 Bounds 使用相同投影。命中遍历保持输入
点所在的初始坐标空间，使用相同的窗口原点检查各层矩形。Pick 的输入仍是目标
控件的局部 DIP，事件的局部位置由表面位置减去该控件的投影原点后除以累计倍率得到。
Popover 的内容倍率复用该边界，不改变设备 DPI、原生事件单位或 AfterPaint 表面坐标，
见[关联浮层缩放](DesignTransform.md#62-关联浮层的缩放)。
矩形的点包含规则是左上包含、右下排除。

每层按 ClipMode 分别确定自身绘制和后代遍历的裁剪范围。
IsDrawable 复用相同的原点和求交计算，并应用宿主的实际屏幕裁剪。
Snapshot 的 Bounds 保留完整分配，Visible 表达控件可见状态，绘制裁出由
IsDrawable 单独描述。RenderWidget 以目标控件自身左上角作为输出原点，使用
离屏目标裁剪和相同的遍历算法，子树内部的分配正常参与绘制。

Painter 每个回调持有一份原点、祖先 Zoom 倍率、有效裁剪、用户矩阵和像素对齐状态。
有效矩阵为 Translate(原点).Scale(子树倍率, 子树倍率).Multiply(用户变换)。SetTransform 替换当前回调的
局部绘制矩阵。子项从自身分配和单位用户矩阵开始建立绘制上下文。

SetClipRect 在当前回调的结构边界内替换显式裁剪，IntersectClipRect 继续求交。
两者接收局部布局 DIP，独立于用户绘制矩阵。转换时先在 float64 中应用树缩放、平移并求交，
保留大局部原点附近的有效宽高，再转换为窗口局部矩形。空交集抑制绘制，
Restore 恢复保存的范围，SetClipRect 可从回调结构上限重新指定范围。
复合绘制如 ParagraphLayout 的分页用 `Save → IntersectClipRect → Draw → Restore`，
使外层编辑视口和每页裁剪同时生效。实现自定义 Painter 时须支持这两个操作。
[Qt 6 QPainter 裁剪](https://doc.qt.io/qt-6/qpainter.html#clipping)

Software、OpenGL 和 Direct2D 对最终交集各取一次物理像素包络，左上向下取整，
右下向上取整。路径保留自身抗锯齿，轴对齐图元按各自的绘制契约取整。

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

ScrollView 使用内部结构节点表达内容可见区域和裁剪。

```text
ScrollView
├── scrollViewport
│   └── content
├── vertical ScrollBar
└── horizontal ScrollBar
```

- viewport 的矩形等于扣除外框安全边距、可见滚动条及间距后的 content area。
- 普通内容以负 scroll offset 排列在 viewport 内；虚拟内容仍通过
  `Scrollable.LayoutVisible` 接收 offset。
- viewport 通过 ClipChildren 将内容及后代限制在视口内。
- 滚动条是后置兄弟节点，因而绘制和命中顺序都位于内容之上。
- 内容视口的裁剪不适用于滚动条。若将其作为 ScrollView 的统一后代裁剪，
  同级滚动条也会被裁出。外框内区由布局分配给视口及滚动条。
- `ScrollView.Child()` 仍返回 content，但 content 的真实 `Parent()` 是 viewport。
- 语义快照过滤 viewport 和滚动条，只暴露应用内容。

## 8. 验证要点

- Widget-local 坐标、嵌套窗口原点和祖先结构裁剪。
- 每个绘制回调独立管理状态，子节点和兄弟节点从自己的结构几何开始。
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
