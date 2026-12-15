# Fixed 固定位置容器

Fixed 管理直接子 Widget 的位置与叠放顺序，子项通过既有 Measure 和尺寸偏好
决定大小。容器自身尺寸由父布局分配与自身 MinSize／MaxSize 决定，子项的数量、
位置、尺寸和显隐不参与容器期望尺寸计算。

适用于坐标本身有含义的面板、固定终端及布局子树组合。坐标单位始终为 DIP，
物理分辨率不等于逻辑尺寸；本设计不提供按设计分辨率整体缩放的画布。

## GUI 接口

```go
func NewFixed() *Fixed
func (*Fixed) AddChild(child Widget)
func (*Fixed) RemoveChild(child Widget)
func (*Fixed) ChildPosition(child Widget) (geometry.Point, bool)
func (*Fixed) SetChildPosition(child Widget, position geometry.Point)
```

通过标准 AddChild 加入，在原点开始；之后配置位置：

```go
fixed := gui.NewFixed()
fixed.AddChild(button)
fixed.SetChildPosition(button, geometry.Point{X: 100, Y: 80})
```

位置属于父容器，不增加通用 Widget.X／Y 或附加属性。SetChildPosition 只接受
当前存活的直接子项；nil、外部或已销毁子项不产生变化。坐标允许负数和小数，
NaN／正负无穷分量归零；规范化后同值不重复请求布局。

重复 AddChild 保留位置和顺序。RemoveChild 只卸载，不销毁，并移除位置配置；
重新加入或从其他容器移回时从原点开始。隐藏保留配置。外部重挂载不依赖调用
旧父的 RemoveChild：成员查询检查实际父关系，布局时清理失效记录；重新加入
先丢弃旧记录。普通 Widget 树仍是所有权与顺序的唯一来源。

## 尺寸与布局

- Measure 只应用自身尺寸偏好及父级硬约束，默认自然大小为零，不报告子项基线。
  空容器与拥有自由子项的容器使用相同规则，不根据内容外接范围扩大。
- 作为窗口根时取得窗口分配的空间；放入 HBox／VBox 时，通过现有尺寸偏好、
  权重或对齐规则取得空间。Fixed 的名称不代表锁定原生窗口大小。
- Arrange 对可见子项按 `layout.Unbounded()` 测量，使用返回尺寸及配置坐标
  分配。子项 MinSize／MaxSize 和内容仍生效，MainWeight 在 Fixed 内不起作用。
  不因容器变窄、剩余空间不足或其他子项而缩小、拉伸、移动子项。
- 子项可以是普通控件，也可以是 HBox／VBox 等完整布局子树。文字默认按其
  自然尺寸测量；需要换行时可使用设置 MaxWidth 的 VBox 包裹文字，通过布局
  向文字传递有限宽度约束。Fixed 不根据自身剩余宽度额外重测文字。
- 内容、样式、显隐或尺寸偏好改变后，经既有失效流程在下一次排列中重测；
  移动只改变位置，不回写尺寸属性、不改基线与子项内部布局规则。
- 默认透明，无隐式 padding、间距、背景、边框或最小高度；背景和边框可通过
  组合已有装饰控件实现。父级限制 Fixed 自身大小，子项保持自由尺寸。

越界不扩大容器、不移动原点。NewFixed 默认启用 ClipChildren，子项绘制限于容器内。
命中仍受祖先分配矩形约束；负坐标不会产生可以向左／向上滚动的隐式内容区域。

ScrollView 只使用 Fixed 自身的测量尺寸确定内容范围。需要滚动一个固定画面时，
显式给 Fixed 指定内容尺寸；自由子项即使远在视口外，也不会增加滚动范围。

## 顺序、输入与语义

后加入的子项后绘制，位于上层；命中按相反顺序寻找上层子树。透明像素仍遵守
现有矩形命中规则，不自动穿透；隐藏子项不绘制、不命中。修改坐标保持树顺序，
使用已有 MoveChildBefore／After 显式调整顺序；重排不卸载子项。

焦点、键盘遍历、输入传播和生命周期使用现有 Widget 树。位置更新本身不改变
焦点，Tab 顺序不会根据坐标自动排序。Snapshot 使用通用 RoleBox，保留子项的
实际角色、窗口局部完整分配边界与树顺序，不为容器添加点击动作，也不把裁剪
或遮挡当成业务禁用。

## 声明式接口

```go
ui.Fixed(
    ui.FixedItem(ui.Button("A").ID("a")).Position(20, 20),
    ui.FixedItem(ui.Button("B").ID("b")).Position(40, 30),
).MinSize(320, 240).MaxSize(320, 240)
```

FixedItem 是布局描述，不是 View，不创建中间 Widget；尺寸、可见性、ID 和样式
属于子 View。省略 Position 使用原点。FixedView.Items 整体替换项目，构造器与
setter 复制参数切片；nil 项、nil 内容及构建为空的组合均沿既有规则处理。

UpdateChildren 复用当前子项后，通过 SetChildPosition 应用坐标。稳定 ID／类型
保留 Widget 身份和编辑状态，重排后以声明顺序决定叠放；无 ID 时沿用声明位置
匹配。UI 不增加自有布局状态机，也不扩展 Root 或 BuildContext。

实现集中在 gui.Fixed 的位置元数据与布局，以及 ui 的薄封装。位置查找和子项
映射依赖 Widget 树，不为这一个容器扩展通用 layout.Child 或平台接口。

## 参考与验证

- [GTK4 Fixed.put](https://docs.gtk.org/gtk4/method.Fixed.put.html) 提供加入时定位；
  [GTK 4.18.6 FixedLayout](https://github.com/GNOME/gtk/blob/4.18.6/gtk/gtkfixedlayout.c#L208)
  的源码将子项变换范围计入测量。GOUI 保留父容器保存位置的思路，尺寸按本文独立。
- [Avalonia 11.3.0 Canvas](https://github.com/AvaloniaUI/Avalonia/blob/11.3.0/src/Avalonia.Controls/Canvas.cs#L131)
  无界测量子项，按 DesiredSize 分配，自身返回零期望尺寸。采用这一尺寸分离方向，
  复用 Widget 的 ClipMode 和普通 Go setter，不引入附加属性或 ZIndex。

包内回归覆盖容器独立测量、子项自然尺寸、动态变化、位置归一化、移除／重挂载、
绘制顺序及裁剪、正常窗口输入、焦点、语义边界、ScrollView 范围和声明式协调。
GUI／UI 独立窗口分别位于 `tests/window/gui/fixed`、`tests/window/ui/fixed`，提供
可编辑内容、重叠点击计数、Move／Order／Hide／Text／Resize 与绘制后 Check 断言。
实际验证范围随对应实现的 PR 记录；历史结果通过 Git 历史查询。
