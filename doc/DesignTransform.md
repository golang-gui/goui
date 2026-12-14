# 绘制系统变换（Transform）设计

## 目标

为 GOUI 绘制系统添加 2D 变换支持，使控件能够实现旋转、缩放、平移等效果。

## 坐标变换的职责

QPainter 公开世界变换和设备映射，Direct2D 使用目标变换，NanoVG 的
`nvgTranslate` 组合当前矩阵。GOUI 也向后端提交普通仿射矩阵。滚动内容的矩阵使用连续 DIP 位移，
Painter 根据图元及设备坐标应用像素对齐。
[Qt 6 QPainter](https://doc.qt.io/qt-6/qpainter.html#coordinate-transformations) ·
[Direct2D transforms](https://learn.microsoft.com/en-us/windows/win32/direct2d/direct2d-transforms-overview) ·
[NanoVG 源码](https://github.com/memononen/nanovg/blob/ce3bf745eb2d2dbc14a50bf2446783f691ac4353/src/nanovg.c#L711)

## 后端支持情况

| 后端 | 变换支持 | 实现方式 | 性能 |
|------|---------|---------|------|
| D2D | ✅ 原生 | `ID2D1RenderTarget::SetTransform` | GPU 加速 |
| OpenGL | ✅ 原生 | NanoVG `SetTransformByValue` | GPU 加速 |
| Software | ✅ 软件实现 | `deviceTransform` 变换路径，逆映射采样位图/渐变/阴影 | CPU，较慢 |

## 设计

### 1. `geometry.Transform` 类型

```go
// core/geometry/transform.go

// Transform 是行优先 3×2 仿射矩阵：
//	| A11 A12 TX |
//	| A21 A22 TY |
type Transform struct {
	A11, A12 float32 // row 1
	A21, A22 float32 // row 2
	TX, TY   float32 // translation
}
```

`geometry.Transform` 按列向量公式解释：`x' = A11*x + A12*y + TX`、
`y' = A21*x + A22*y + TY`。Direct2D 的 `Matrix3x2F` 使用行向量公式，虽然
两者都以六个标量保存 3×2 数据，但线性部分的非对角项必须在适配时转置，不能
按同名字段直接复制。

### 2. 构造函数

```go
func Identity() Transform
func Translate(dx, dy float32) Transform
func Scale(sx, sy float32) Transform
func Rotate(degrees float32) Transform  // 角度制，用户友好
```

`Rotate` 使用角度制，正值 = 顺时针（屏幕坐标系 X 向右、Y 向下）。
例如 `Rotate(90)` 将 `(1, 0)` 变为 `(0, 1)`。公开的 `Rotate` / `Rotation`
统一使用度，`gui.TransformInfo.Rotation` 可直接传给 `Rotate`：
```
| cos -sin |
| sin  cos |
```

`events.NativeGestureEvent.Rotation` 是顺时针增量度数，
`gui.TransformInfo.Rotation` 和 `ui.TransformInfo.Rotation` 是累计顺时针度数；
累计值允许超过正负 360 度。`Path.ArcTo.xRotate` 同样使用度。
三角函数和手势角度展开在内部使用弧度，不提供公开弧度接口。

迁移原先的弧度事件值时，移除消费端的 `Rotation * 180 / math.Pi`，
绘制直接使用 `geometry.Rotate(info.Rotation)`，文字也直接显示 `Rotation` 的度数。
自行构造 `NativeGestureEvent` 时传入度数；原有 `Rotate` 和 `ArcTo` 调用保持原单位。
使用三角函数时，可自行通过 `Rotation * math.Pi / 180` 转换为弧度。

### 3. 方法与链式语义

```go
// Multiply 返回 t * o（标准矩阵乘法，先应用 o，再应用 t）。
func (t Transform) Multiply(o Transform) Transform

// 链式方法返回 t * 本次变换：先应用本次变换，再应用 t。
// 返回新值，不修改 t（Go 值语义）。
func (t Transform) Translate(dx, dy float32) Transform
func (t Transform) Scale(sx, sy float32) Transform
func (t Transform) Rotate(degrees float32) Transform

// TransformPoint 变换一个点。
func (t Transform) TransformPoint(p Point) Point

// Inverse 返回逆变换；不可逆（行列式 ≈ 0）时返回 Identity。
func (t Transform) Inverse() Transform
```

链式示例：`geometry.Translate(10, 20).Rotate(45)` 表示先旋转 45°、再平移
`(10, 20)`（局部空间语义，等价于 `Translate(10,20).Multiply(Rotate(45))`）。

旋转围绕原点 `(0, 0)`。围绕任意点 `(cx, cy)` 旋转由上层组合实现：
`Translate(cx, cy).Rotate(d).Translate(-cx, -cy)`。

### 4. `graphics.Painter` 接口扩展

```go
// graphics/painter.go

type Painter interface {
	// ... 现有方法

	// SetTransform 设置后续所有绘制操作的绝对变换矩阵（替换而非累积）。
	SetTransform(transform geometry.Transform)
}
```

### 5. 各后端实现

**D2D**（`platform/graphics/direct2d/painter_windows.go`）：

Windows 后端使用 D3D11/DXGI swap chain 上的 `ID2D1DeviceContext`；不再使用
`ID2D1HwndRenderTarget`。两种目标的矩阵约定相同，转换仍必须转置非对角项。

```go
func (p *Painter) SetTransform(t geometry.Transform) {
	p.matrix = d2d1.Matrix3x2F{
		M11: t.A11, M12: t.A21,
		M21: t.A12, M22: t.A22,
		M31: t.TX, M32: t.TY,
	}
	p.render.SetTransform(&p.matrix)
}
```

**OpenGL / NanoVG**（`platform/graphics/opengl/painter.go`）：
```go
func (p *Painter) SetTransform(t geometry.Transform) {
	// NanoVG 的 SetTransform 是预乘当前变换；先 Reset 再设置绝对变换。
	p.vg.ResetTransform()
	p.vg.SetTransformByValue(t.A11, t.A21, t.A12, t.A22, t.TX, t.TY)
}
```

**Software / rasterx**（`platform/graphics/software/painter.go`）：
```go
func (p *Painter) SetTransform(t geometry.Transform) {
	p.transform = t
}

// 点变换
func (p *Painter) deviceTransform() geometry.Transform {
	return geometry.Scale(p.scale, p.scale).Multiply(p.transform)
}
```

Software 后端的位图（`DrawImage`/`DrawTextLayout`）走 `drawBitmap`：把目标
矩形四角经 `deviceTransform().TransformPoint` 变换成四边形路径，再用逆变换 `ColorFunc` 把每个
设备像素映射回源位图采样，支持任意仿射（旋转/缩放/平移）。

### 6. 嵌套语义（gui.Painter 集成）

GUI 按 Widget 的实际分配遍历，组合绘制原点、祖先 Zoom 倍率与当前局部矩阵，
有效变换为 `Translate(绘制原点).Scale(子树倍率, 子树倍率).Multiply(userXform)`。局部图元原样传给
`graphics.Painter`。用户设置的小数平移、缩放、错切和旋转保留其数学含义。

`Save/Restore` 保存本次回调内的绘图状态，子控件和兄弟控件从各自分配开始。
滚动布局提交父局部矩形，GUI 绘制、命中和语义查询按相同规则累计这些分配。
[Widget Painter 的坐标与裁剪](DesignWidgetPainter.md#5-坐标transform-与-clip)

### 6.1 Widget 子树布局缩放

`gui.Zoom` 是单子控件容器，`NewZoom()` 默认倍率为 1，`SetScale(float32)`
接受正向等比倍率，非正或非有限值恢复为 1。`ui.Zoom(child).Scale(value)`
仅协调同一 GUI 控件；省略 Scale 恢复 1，倍率变化保留子树身份、编辑状态和连接。
普通控件不需要维护倍率，也不修改字体、间距或图标大小属性。

- Measure 将父约束除以倍率，保留无界轴；子测量尺寸和基线乘以倍率报告。
- Arrange 保留容器的父局部矩形，将除以倍率的零原点分配交给子控件。
- 容器自身的尺寸提示、样式和 MainWeight 使用父空间 DIP；对子树的倍率只在
  进入子控件时生效。嵌套倍率相乘，不改变 DIP 定义或平台 DPI。
- 树遍历统一累计平移与正向等比缩放，绘制、结构 clip、Pick、局部事件位置、
  IsDrawable 和 Snapshot 使用同一映射；Snapshot Bounds 仍是窗口局部 DIP。
- EventContext.Event 保持平台原始窗口事件；WheelInfo 的 Pixel 距离转换到
  接收控件局部 DIP，Step 数量不变。点击／拖动识别阈值仍使用宿主 DIP。
- 输入法光标和 Popup／Tooltip 锚点转换为窗口 DIP。Popup 保持独立 Root，
  其内容和外壳按关联 Zoom 策略缩放；设备 DPI 与原生表面 DIP 不变。
- RenderWidget 排除目标控件祖先的缩放，保留目标内部的 Zoom，与其独立分配
  尺寸契约一致。PixelScale 包含子树倍率，文字、SVG 和位图缓存据此选择栅格分辨率。

`Zoom(ScrollView(content))` 同时缩放滚动条和内容；
`ScrollView(Zoom(content))` 保持滚动条大小，仅转换内容。后者的 Zoom 只在直接
子控件支持虚拟滚动时转发该行为，并逐层转换范围、视口、偏移及 Reveal；普通
子树继续走 ScrollView 的 Direction 测量规则。视口尺寸只随分配和倍率变化，
不能因滚动偏移的舍入变化而触发重新换行。端点换算朝保持末端可达的可表示 DIP
方向进行，属于浮点表示处理，不是物理像素对齐。

应用负责倍率选择、快捷键、持久化和交互锚点。容器不安装 Ctrl+滚轮等全局行为，
不提供任意旋转／错切，也不以缩放整窗位图替代按有效分辨率绘制。

参考的公开契约是 [Avalonia LayoutTransformControl](https://docs.avaloniaui.net/controls/layout/layouttransformcontrol)
与 [Flutter Transform](https://api.flutter.dev/flutter/widgets/Transform-class.html) 文档
（2026-12 查阅）：前者区分参与布局的变换，后者说明绘制变换不改变布局占用。
GOUI 采用参与布局的独立容器和显式边界，只支持当前需求的正向等比缩放；这些
文档不作为 GOUI 原生输入、资源或平台行为已经通过运行验证的证据。

### 6.2 关联浮层的缩放

`Zoom.ScalePopovers()` / `SetScalePopovers(bool)` 默认开启，包括 Zoom 的零值。
声明式使用 `ui.Zoom(child).ScalePopovers(bool)`，省略后恢复 true。
关闭时只排除该 Zoom 对关联浮层的倍率贡献，保留外层 UI Zoom；锚点定位仍使用
完整的实际几何。例如外层 UI 1.25×、内层文档 2×并关闭 ScalePopovers 时，
文档内 Widget 显示为 2.5×，关联菜单和 Tooltip 显示为 1.25×。

浮层倍率为锚点所在 Root 的内容倍率，乘以锚点祖先中允许影响浮层的 Zoom 倍率。
Zoom 仅影响其子树；以 Zoom 容器自身为锚点时，不包含它自己的子树倍率。
级联菜单没有新增局部 Zoom 时保持父菜单倍率，不逐级重复乘源窗口倍率。
仅传播这一正向等比布局倍率，不传播 Widget.Paint 中的任意 Transform 或样式环境。
操作系统原生菜单仍由系统决定外观与大小。

Popover 在自己的 Root 边界维护私有内容倍率：将表面约束除以倍率后测量、分配
内容，将自然尺寸乘以倍率后提交原生 Popup；边框、圆角、阴影和安全留白使用
相同倍率。绘制、结构 clip、IsDrawable、输入位置、Pixel 滚轮与 Snapshot
共用同一 Widget 到表面的映射。原始事件、原生表面尺寸和 Root.AfterPaint
继续使用表面 DIP；AfterPaint 不继承内容倍率，RenderWidget 继续排除目标祖先倍率。
文字、SVG 与图像缓存通过 Painter.PixelScale 获取包含设备 DPI 的实际绘制分辨率。

`gui.MapSize(from, to, size)` 将尺寸从一个 Widget 的局部布局坐标系映射到另一个，
输入、输出均为 DIP。它累计祖先 Zoom 与 Root 内容倍率，不使用位置、设备 DPI、
Painter.PixelScale 或 Paint 回调中的临时 Transform；Zoom 自身的倍率只影响子控件。
适用于 DropDown 等跨 Root 等宽约束，尺寸关系仍由具体控件决定，Popover 不公开
专用锚点尺寸查询或控件宽度策略。

两个 Widget 应在同一布局树中（可以尚未挂载），或位于已关联到同一 Surface 的
Root 中。普通 Popover 首次 Show 在隐藏内容测量前建立所属 Surface 和目标内容倍率，
此时即可从内容 Measure 中调用，无需先 Arrange；共享浮层每次 Show 也先更新该上下文。
首次 Show 前不预测跨 Root 关系；隐藏但保留的 Root 使用最后设置的内容倍率。
查询只读取当前布局状态，不触发布局、不创建资源，也不计算未来 Show 的缩放策略。
nil／已销毁 Widget、无关联坐标空间或非有限／溢出结果返回零尺寸及 false。
调用方应明确处理映射失败，不回退到直接比较两个局部尺寸。调用属于 GUI 线程。

内容最大宽高、菜单 MaxHeight、Tooltip 的 360 DIP 上限均为内容局部 DIP；
真实工作区仍是表面 DIP，限制最终显示尺寸。

宿主完成布局后使几何或倍率变化的关联可见浮层失效，父浮层完成布局后再更新子浮层。
不关闭重开，不重建内容或原生资源；保留焦点、输入和选择。共享浮层每次 Show
重新解析当前锚点倍率，不沿用上一客户端的倍率。旧版本手工在浮层内组合同倍率
Zoom 的应用应移除该重复缩放，或在源 Zoom 上关闭 ScalePopovers。

参考：[Qt Quick 6.10 Popup Item](https://doc.qt.io/qt-6.10/qml-qtquick-controls-popup.html)
明确说明 Overlay 内容不继承父树缩放，应用可显式缩放 Overlay；
[Avalonia 11.3.9 Popup.InheritsTransform](https://github.com/AvaloniaUI/Avalonia/blob/11.3.9/src/Avalonia.Controls/Primitives/Popup.cs#L219)
默认关闭，而其 [Fluent ComboBox 模板](https://github.com/AvaloniaUI/Avalonia/blob/11.3.9/src/Avalonia.Themes.Fluent/Controls/ComboBox.xaml#L166)
主动开启。GOUI 采用明确的浮层缩放边界与
默认跟随 UI Zoom 的策略，允许文档 Zoom 单独排除；不引入完整 Transform 继承。
坐标映射参考 [GTK4 Widget.compute_bounds](https://docs.gtk.org/gtk4/method.Widget.compute_bounds.html)
与 [Qt Quick 6.10 Item.mapToItem](https://doc.qt.io/qt-6.10/qml-qtquick-item.html#mapToItem-method)
的显式目标坐标系设计。GOUI 当前只提供已需要的布局尺寸映射，不扩展任意绘制变换映射。

### 7. clip 与 transform 的交互（重要）

D2D `PushAxisAlignedClip` 与 NanoVG `Scissor` 都会用当前 transform 变换
clip 矩形。但 `gui.Painter` 传给 `SetClipRect` 的 clip 已是**窗口坐标**
（offset 已包含），不能再被 transform 变换一次。两端都在 Identity transform
下设置 clip，再恢复原 transform：

**D2D**：
```go
func (p *Painter) SetClipRect(rect graphics.Rectangle) {
	prev := p.render.GetTransform()
	identity := d2d1.Matrix3x2F{M11: 1, M22: 1}
	p.render.SetTransform(&identity)
	// ... PopAxisAlignedClip / PushAxisAlignedClip ...
	p.render.SetTransform(&prev)
}
```

**OpenGL / NanoVG**：
```go
func (p *Painter) SetClipRect(rect graphics.Rectangle) {
	xform := p.vg.CurrentTransform()
	p.vg.ResetTransform()
	// ... ResetScissor / Scissor ...
	p.vg.SetTransformByValue(xform[0], xform[1], xform[2], xform[3], xform[4], xform[5])
}
```

注意：不能用 NanoVG `Save`/`Restore` 包住 clip 设置 —— `Save/Restore` 会
连同 scissor 一起恢复，导致刚设置的 clip 被丢弃。

**Software**：`scanner.SetClip` 直接作用于像素缓冲，不受 transform 影响，
无需处理。

### 8. 度量与文字栅格化

`strokeWidth`、`radius` 与图元坐标一样都是局部逻辑单位（DIP），随当前
Transform 和 surface HiDPI 生效，不保证固定物理像素宽度。文字的布局度量仍
以逻辑坐标描述；栅格分辨率另行跟随有效设备缩放。

文字的布局度量保持逻辑坐标不变，但 OpenGL 和 Software 后端的文字位图分辨率
必须跟随 `窗口 scale × Transform 最大伸缩率`。目标矩形仍使用原逻辑尺寸，并将
最终原点映射到设备空间后 snap 到物理像素网格，避免放大低分辨率位图导致发虚。
Painter 的文字图片缓存只以这一最终 raster scale 区分资源；origin、平移和 clip
不会改变源位图，因而不进入缓存 key。不同缩放使用独立项并受每 layout 四项 LRU
限制。
Software 的任意仿射位图路径使用预乘 Alpha 双线性采样，保留旋转文字的灰度
抗锯齿；轴对齐的 `DrawImage` 仍走直接合成快速路径。

## 改动范围

| 文件 | 改动 |
|------|------|
| `core/geometry/transform.go` | 新增 `Transform` 结构体及方法 |
| `core/geometry/transform_test.go` | 单测（构造/乘法/链式/旋转方向/逆变换） |
| `core/geometry/rectangle.go` | 新增 `Translate(pt)` 方法 |
| `platform/graphics/painter.go` | 接口新增 `SetTransform` |
| `platform/graphics/direct2d/painter_windows.go` | 实现 `SetTransform` + clip 交互处理 |
| `platform/graphics/opengl/painter.go` | 实现 `SetTransform` + clip 交互处理 |
| `platform/graphics/software/painter.go` | 实现 `SetTransform`，`deviceTransform`/`drawBitmap` 逆变换映射 |
| `gui/painter.go` | `painterState` 保存 `userXform`；`fullTransform` 合成；自动 Widget 遍历和 `Save/Restore` 隔离状态 |
| `platform/graphics/test/main.go` | 变换视觉测试用例 |

## 验证方式

```go
// 旋转 45 度
t := geometry.Rotate(45)
p.SetTransform(t)
p.FillRect(geometry.Rect(0, 0, 100, 100), graphics.RGB(255, 0, 0))

// 链式：先旋转再平移（局部空间）
t := geometry.Translate(10, 20).Rotate(45)
p.SetTransform(t)
p.FillRect(geometry.Rect(0, 0, 100, 100), graphics.RGB(255, 0, 0))
```
