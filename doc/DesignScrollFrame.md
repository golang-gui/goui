# ScrollView 外框与编辑器组合

> 2026-11-19 已实现 [内外滚动条与 Options](DesignScrollBars.md) 的首批能力：
> 实际布局几何、逐轴 Options、ScrollView 通用交汇角，以及 TableView 表头／框线适配。
> 2026-11-21 补齐外部绑定及声明式分组；外部条不进入本控件的外框或交汇角。

## 职责

ScrollView 拥有完整滚动区域的外框，正文视口、横纵滚动条和交汇角都在外框
内。正文控件只绘制正文背景、文字与领域装饰。无样式名的 ScrollView 保持
透明，不自动读取子控件的样式名或判断子控件类型。

采用已有 StyleName / part，没有新增控件、公开接口或主题匹配系统：

```go
scroll := gui.NewScrollView()
scroll.SetStyleName("text-view")
scroll.SetChild(gui.NewTextView())
// 声明式：ui.ScrollView(ui.TextView()).Style("text-view")
```

Basic / Modern 的 `text-view` 默认 part 保留背景、字体、前景及选区等文本
样式，BorderWidth 为 0；`frame` part 提供背景、边框和圆角。`trough`、
`thumb` part 明确提供滚动条外观，`corner` part 单独绘制双条交汇角，不把 frame 边框传播给这些装饰。
TextInput 保留自身外框。直接使用 TextView 得到无框正文；需要统一外框时
显式组合带 `text-view` 样式的 ScrollView。已有自绘外框的查找框等组合保持
各自样式，不因正文使用 TextView 而自动增加外框。

## 内区、状态与失效

ScrollView 使用自身 Focused / ContainsFocus 绘制焦点外框；键盘焦点经
实际聚焦控件的 FocusVisible 选择对应状态，禁用时使用 Disabled。
ContainsFocus 的变化只请求绘制，不请求正文布局。

StyleChanged 从 Normal、Focused、FocusVisible、Disabled 四个状态计算
最大安全边距，缓存为控件私有普通值；样式名、StyleScope 或应用样式表变化
沿既有失效机制重算。边框宽度和圆角归一化为非负有限值。边距为
`border + max(0, radius-border)*(1-1/sqrt(2)) + 1`（有圆角时），
无圆角则为 border。额外 1 DIP 隔开圆角抗锯齿边缘。所有正文和滚动条使用
同一矩形内区，不需要新增圆角裁剪接口。ScrollView 用自身有效StyleName的 `corner`
Part绘制一次交汇角，支持背景、边框及圆角，状态与frame保持一致；仅双条均占位
且角区为正面积时绘制。Basic／Modern 的普通ScrollView及text-view组合默认透明、
无边框、零圆角，不读取trough颜色。Spacing保留frame／容器背景，不计入角区、轨道或正文。

焦点或禁用状态变化不会改变安全边距，因此不会重新换行、改变滚动范围或
移动正文。主题实际变化可以改变内区，正常请求重排。

Measure 对原有约束减去内边距，测量正文，给最终外部尺寸和基线加回边距；
无界约束仍保持无界。Arrange 先扣除安全边距，再在内区联立计算两条滚动条
占位。视口和条的位置是 ScrollView 局部坐标；正文仍使用视口局部坐标，
ScrollIntoView 仍接收未减滚动偏移的正文坐标。滚轮、拖动自动滚动、命中、
语义最大范围共用同一内区。极小分配将各轴边距限制到该轴一半，不生成负
尺寸或越界子控件。语义树继续隐藏结构视口及滚动条，只暴露正文。

## 参考与验证边界

TableView已内置ScrollView，负责组合固定表头、正文滚动区及整体表格外框；
它显式向内部宿主传递自己的有效StyleName，复用frame/trough/thumb/corner，不改变
ScrollView／ScrollBar的绘制分工。表格主题将内部frame明确设为透明、无边框、
零圆角，整体外框仍由TableView独占。轨道采用与普通表头相同的方形底，滑块
保留通用圆角和状态色；两主题显式给corner提供同色方形底，自定义表格可独立覆盖。
corner仍是装饰，不产生Widget、命中目标、焦点或语义动作。
纵向槽上方的表头空位由TableView按已有表头样式补画，保留纯装饰语义。
2026-11-13补充：TableView另有独立的outline-horizontal/vertical，用来包围
可见单元格与固定滚动槽的组合；整体外框、数据四边、内部网格仍分别控制。
outline线带由TableView在ScrollView外侧预留，不改变通用滚动行为。
表头分隔线仅在竖向整体框或含槽轮廓包围时延续到槽位；框外滚动槽不接入
数据分隔线。有包围框且列较窄时同时补齐表头空白，无条时优先止于较近的紧包围
轮廓；补位不覆盖真实表头。关闭分隔线不提交空矩形，避免路径抗锯齿残线。
详细契约与验证入口见[TableView](DesignTableView.md)，待补验收见[原生绘制](DesignGraphicsClipping.md#原生绘制待验收)。

- GTK **4.18.0** 的 [junction实现](https://github.com/GNOME/gtk/blob/4.18.0/gtk/gtkscrolledwindow.c#L1937)
  按独立样式节点绘制交汇角背景和边框，非overlay且双条可见时使用；Qt **6.8.3**
  的 [交汇角绘制](https://github.com/qt/qtbase/blob/v6.8.3/src/widgets/widgets/qabstractscrollarea.cpp#L916)
  交给主题的独立primitive，并公开 `QAbstractScrollArea::corner` 样式入口。
  GOUI采用独立装饰Part，默认透明是本库胶囊轨道的主题选择，不推断其他主题默认透明。
- [GTK4 GtkScrolledWindow](https://docs.gtk.org/gtk4/class.ScrolledWindow.html)
  的文档提供可选 frame，并把 viewport、scrollbar 放在同一滚动容器下。
- [Qt 6 QAbstractScrollArea](https://doc.qt.io/qt-6.10/qabstractscrollarea.html)
  继承 QFrame，在内部放置 viewport 和两条滚动条。

这些是文档中的职责参考，未对其运行时像素效果作对照测量。GOUI 使用自己的
显式 part 和普通矩形布局，不复制 CSS、QFrame 类型体系或主题继承。
回归覆盖普通 ScrollView 不变、双条与无条、极小尺寸、焦点/禁用稳定性、
内容坐标 reveal，以及 Software 1×/1.5×/2× 的圆角和边框像素。真实窗口
组合和滚动交互由 SourceView 的 `tests/window/editor/frame` 验证。
