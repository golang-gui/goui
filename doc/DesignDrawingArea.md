# DrawingArea 自定义绘图区域

DrawingArea 是 gui 的普通叶子 Widget：每次实际 Paint 将当前控件的 Painter 和
局部 DIP 尺寸传给绘图函数。控件声明 ClipSelf，回调不能超出分配。不持有软件绘制目标、整区域位图、图片上传重试或
缓存失效状态。ui 只协调最新回调，不扩展 Root、BuildContext 或绘制体系。

## 接口与更新

```go
type DrawFunc func(p Painter, size geometry.Size)
func NewDrawingArea(draw DrawFunc) *DrawingArea
func (*DrawingArea) DrawFunc() DrawFunc
func (*DrawingArea) SetDrawFunc(DrawFunc)
```

每次实际参与绘制都调用当前函数。nil 函数不提交绘制，不清除已有背景。
SetDrawFunc 显式替换函数并 RequestPaint，即使传入同一函数也请求更新；不比较
函数身份。回调内替换函数在下次 Paint 生效，不重新执行当前回调。

RequestPaint 沿既有宿主调度请求画面；合并、布局失效和视口剔除遵循普通 Widget
规则。绘图函数本身不申请持续帧或启动 Timer，动画使用既有输入／帧机制请求
绘制。完全裁出的区域不执行绘图函数；RenderWidget 使用自身目标裁剪。

```go
area := gui.NewDrawingArea(func(p gui.Painter, size geometry.Size) {
    p.FillRoundRect(geometry.Rectangle{Size: size}, 8, gui.Color{B: 1, A: 1})
})
area.SetMinSize(geometry.Size{Width: 240, Height: 120})

// After changing drawing data on the GUI thread:
area.RequestPaint()
```

```go
ui.Build(func() ui.View {
    value := progress.Get()
    return ui.DrawingArea(func(p ui.Painter, size geometry.Size) {
        p.FillRect(geometry.Rect(0, 0, size.Width*value, size.Height), gui.Color{B: 1, A: 1})
    }).MinSize(240, 120)
})
```

ui.DrawingArea 更新稳定代理中的最新函数，并请求重绘，不替换 Widget。卸载清空
声明闭包；显式子树移交后跟随新声明更新。绘图回调不参与 State 依赖收集；依赖值
在 ComposeView.Build 同步范围读取，或使用既有显式通知请求绘制。

## Painter、资源与合成

回调在 GUI 线程同步执行。窗口绘制和 RenderWidget 均走普通 Widget.Paint 路径，
使用当前实际目标的上下文，不固定使用 Software。Transform、PixelScale、
PixelSnap 和 SnapRect 包含控件在当前目标中的真实位置和比例。

局部原点、结构裁剪和绘图状态隔离由 GUI 树遍历提供。Save／Restore 必须配对；
不平衡和原始 panic 按普通 Paint 规则传播，退出后恢复调用者的裁剪、变换与对齐
状态。不要修改控件树、布局或主动递归 Paint；重入保护阻止同一控件嵌套绘制。

Painter 不得逃逸回调。创建的 graphics.Image 使用普通资源契约，可以跨帧保留，
但绑定创建它的原生 Painter，不能混入其他 Painter。应用在卸载／销毁和跨宿主
迁移时按资源所有权清理或重建；DrawingArea 不接管用户图片。资源 API 的错误
由调用方处理，不再有 DrawingArea 特有的上传错误日志或重试。

ClearPath 擦除当前目标已有像素，受控件结构裁剪和当前 Transform 约束。
Save／Restore 仅恢复绘制状态。需要只擦除某个组合图形、露出下方背景时，显式
使用独立位图或离屏图层。RenderWidget 是绘制回调外的截图入口，不能在回调中
截图自身作为缓存。

业务数据、Path、TextLayout、CPU 位图和原生图片仍可复用。缓存范围、生成分辨率、
失效和生命周期由使用者决定；PixelScale 仅用于分辨率相关操作，不反馈布局。
本接口不承诺复杂静态内容在频繁宿主重绘时无需重新执行绘图操作。

## 布局、样式与语义

自然尺寸为零，使用 MinSize、MaxSize、MainWeight 等既有布局属性。绘制不参与
Measure，不增加 Child、自动背景、边框、焦点或输入动作。样式变化照常请求绘制；
回调可显式查询自身样式，不隐式继承父配色。

默认 RoleWidget，无额外交互动作。事件控制器、ID、名字、可见状态及语义边界
遵循 WidgetBase；有专门语义或复杂行为的内容仍适合实现自己的 Widget。

## 迁移

- 删除 ConnectShouldDraw／ui.OnShouldDraw。每次实际 Paint 提交当前内容；原有
  脏标记可用于应用自身缓存计算，不再控制绘图回调是否执行。
- 删除内置软件位图、上传重试、原尺寸保留和软件栅格尺寸限制。原生 Painter、
  显式图片与离屏 API 自身的尺寸限制继续适用。
- 图片不再有 DrawingArea 特有的回调内使用限制；检查跨帧与跨宿主资源归属。
- 检查 ClearPath：原先只擦除缓存层的代码不能假定仍会露出窗口背景。
- 删除 Resources.DrawingGenerations／JSON drawingGenerations，不将已消失的软件
  生成次数重解释为绘图次数。控件 Paint 使用既有 Widget 诊断统计。
- Demo 展示内容更新和绘图动画；暂停保留相位，完全滚出视口停止续帧，滚回恢复。

## 验证与参考

逻辑回归覆盖 Painter 身份、每次 Paint、最新函数和 nil、显式请求、重入／异常／
销毁／卸载、声明闭包释放和移交、布局及语义。Software 离屏像素回归覆盖预乘
颜色、1x／1.5x／2x、最终设备坐标下 SnapRect、父级裁剪和状态恢复、当前目标
擦除，以及用户图片跨帧使用和显式释放。

`tests/window/ui/drawing_area -auto` 检查实际后端、声明更新、尺寸、主题、跨帧
图片、RenderWidget 像素及宿主事件隔离、续帧和停止；drawable、手势和诊断用例
继续覆盖视口剔除、正常输入路径与资源统计。

- GTK **4.24.1** 的 [DrawingArea.snapshot](https://github.com/GNOME/gtk/blob/4.24.1/gtk/gtkdrawingarea.c#L243)
  接入 GSK Cairo 节点，其 [drawing context](https://github.com/GNOME/gtk/blob/4.24.1/gsk/gskcaironode.c#L199)
  使用 recording surface。采用便捷绘图入口的职责，不照搬 Cairo／GSK 呈现路径。
- Qt **6.8.3** 的 [QWidget 绘制约定](https://github.com/qt/qtbase/blob/v6.8.3/src/widgets/kernel/qwidget.cpp#L429)
  及 Avalonia **11.3.9** 的 [Render／InvalidateVisual](https://github.com/AvaloniaUI/Avalonia/blob/11.3.9/src/Avalonia.Base/Visual.cs#L377)
  支持区分绘图入口和重绘请求；不据此推断 GOUI 的后端或性能相同。
- Flutter **3.29.0** 的 [shouldRepaint](https://github.com/flutter/flutter/blob/3.29.0/packages/flutter/lib/src/rendering/custom_paint.dart#L246)
  是 delegate 更新判断，返回 false 仍可能绘制，不作为逐 Paint 否决接口的依据。
