# Slider

Slider 位于 widgets，表示有限数值范围中的单值选择；widgets/ui 只协调数值、配置和信号。
共享同一键鼠、直接触摸实现，不创建平台原生控件或另一套 RangeModel。

## 数值与 API

NewSlider 默认水平、范围 [0,1]、Value=0、Step=0、PageStep=0，允许焦点。
Mode 默认为 SliderModeStandard。SetMode 同时切换操作方式和外观，未知值回退到
SliderModeStandard。模式改变会取消当前操作、保留数值并重新布局与绘制。应用显式
选择模式，平台和输入设备不影响选择。

| 模式 | 指针操作 | 数值显示 | 水平自然尺寸 |
| --- | --- | --- | --- |
| SliderModeStandard | 轨道绝对定位，手柄拖动保留抓取偏移 | 细轨道和独立手柄 | 160×32 DIP |
| SliderModeFilled | 从任意位置按相对位移调节，轻点不调值 | 双色宽轨道，无手柄 | 160×48 DIP |

Value、Min、Max、Step、PageStep 使用 float32，属于业务数值，不具有 DIP 单位。
SetRange 原子更新两端；max 小于 min 时收拢到 min。相等范围保持值但不接受调整，
不改写 Enabled/Focusable。非有限设置忽略，负步长归零。内部比例计算使用 float64
中间值，避免有限 float32 两端之差溢出。

Step=0 表示连续指针调节；Step>0 时合法值为 Min+k*Step 及 Max。选择最近值，
距离相同取较大值，最后不足一步的区间仍允许到达 Max。SetValue 也使用相同钳制和量化。
重复设置合法值幂等。两种模式都从拖动基准计算，不累计输入增量或取整误差。

ConnectChange 在 Value 更新后报告用户造成的有效变化；setter 不报告 Change。
ConnectChangeEnd(value,canceled) 报告一次已接受的指针操作或一次键盘调整结束。
取消保留最后生效值，并报告 canceled=true；它不是事务提交通知。
程序设置实际改变配置或值时取消旧操作，再应用设置；同值设置不打断操作。
取消回调中的新状态优先于外层设置。销毁后不继续通知旧信号或结束业务操作。

## 输入

Standard 模式下，鼠标左键按下轨道立即定位并可继续拖动；按住滑块保留抓取偏移，不改变中心。
Filled 模式下，按下时保留当前值。拖动从按下位置算起，以完整主轴长度作为全量程行程。
水平向右、垂直向上为正。连续目标值为基准值加上主轴位移与行程的比值乘以数值范围。
连续目标越界时以端点值和当前指针位置重设基准，反向拖动无须先抵消越界位移。
仅对输出值应用 Step，尚未达到下一步的位移仍然有效。

捕获期间允许移出控件并钳制端点。滚轮不调节 Slider，由外层滚动处理。

触摸按下只加入既有手势仲裁，不改值。移动超过 8 DIP 后，本轴位移占优时请求
归属；另一轴占优则让出。水平 Slider 的纵向触摸可以滚动 ScrollView。与父滚动
同轴时，Slider 从自身区域起手的拖动优先；不做中途接力。Standard 模式下轻点轨道
在确认后跳转，手柄使用 48 DIP 热区，受控件实际布局/命中矩形限制。Filled 模式的
触摸轻点不开始调节，超过阈值的首次拖动包含从按下到识别时的全部位移。
同一 Slider 同时只接受一个接触；其他控件仍可由其他接触独立操作。
方向识别、Click/Drag 解释属于控件控制器；仲裁、身份、捕获与取消复用 gui。

Left/Down 减少，Right/Up 增加，Home/End 到范围端点，PageUp/Down 使用 PageStep。
连续范围的小步为范围的 1%，离散范围的小步为相邻合法值；PageStep=0 为十小步。
支持重复键；修饰键组合和 Tab 导航沿用既有输入约定。Escape 取消当前指针操作。
禁用、隐藏、焦点宿主失效或卸载通过既有取消机制终止操作，旧释放不能再次调值。

## 几何、外观及语义

Standard 默认自然尺寸水平 160×32 DIP、垂直 32×160 DIP。应用可用 MinSize 分配
48 DIP 触摸区域。SetTrackThickness 控制轨道厚度，默认 4 DIP；SetThumbSize 控制
手柄直径，默认 18 DIP。非正值和非有限值恢复各自的默认值。交叉轴期望尺寸至少为
32 DIP，并容纳两项设置。空间不足时按分配尺寸收缩。两端各保留实际手柄半径加
5 DIP，默认 14 DIP，绘制与输入使用相同的行程，零行程不除零或调值。
尺寸不会因最近一次输入设备变化而改变。Filled 保留这两项设置，但不使用它们。
水平向右增大，垂直向上增大。

样式名 slider，Basic 和 Modern 都提供两种模式。Standard 使用 track、fill、thumb、focus。
轨道仅填充，手柄为浅色中性表面和 1 DIP 细描边，已选轨道使用主题色。Modern
深色模式使用微灰白手柄，悬停/按下调整中性表面和描边；禁用保留轨道与手柄层次。
键盘焦点使用 focus Part 的 3 DIP 描边替换手柄常态描边，沿原外缘向内绘制；
不叠加外圈或普通描边。常态和焦点态保持相同外径与圆心，端点及紧约束下包含
完整描边。focus 的描边宽度为 0 或未提供颜色时保留普通轮廓；手柄表面继续由
thumb Part 表达，鼠标聚焦不显示键盘提示。
手柄表面与描边均不透明时，先用描边色填充外圆，再用表面色填充内圆，外缘只合成一次。
半透明样式保留先填充再描边的叠色关系。
状态不改变几何。DIP 输入/布局保持连续，Painter 按既定策略处理规则图元，
圆形滑块不独立取整；填充段延伸到滑块中心，连接点被滑块覆盖。不因拖动切换
像素对齐，不增加 Slider 专属的像素策略。Widget.Paint 只绘制自身。

Filled 自然尺寸水平 160×48 DIP、垂直 48×160 DIP。轨道填满布局分配的宽高，
整个区域可拖动。filled Part 的背景色和前景色分别用于
未选段与已选段，默认圆角为 12 DIP。外框通过 SnapRect 取得共同基准，只绘制一个圆角轮廓。
直线分界以当前值的比例定位，沿主轴做 1 DIP 的颜色过渡，避免半透明填充重复合成。
最小值和最大值分别使用完整背景和完整前景。filled-focus Part 提供沿整条轨道内侧的
2 DIP 键盘焦点描边。悬停、按下、禁用时由主题分别调整两段颜色。

SetIcon 接受一个可选的 gui.IconSource，传入 nil 移除。Filled 使用内部 gui.Icon
显示图标，水平时位于左端，垂直时位于底端，中心在低值端正方形区域的中心。
图标边长为较短边的一半，最多 24 DIP。Slider 先绘制完整轨道，控件树再绘制图标。
图标通过 slider-icon 样式解析前景色，数值分界线从图标背后经过，不改变图标的位置或
着色。图标不占行程，也不增加自然尺寸。命中图标时仍由 Slider 处理手势。图标子节点
只有图像语义，没有独立焦点或操作，Standard 模式隐藏它。图标资源和缓存遵循 gui.Icon
的生命周期，重新设置同一个来源会刷新显示。

Snapshot 使用 widgets.RoleSlider，Range 保存 Value/Min/Max/Orientation 的值副本，
Attributes["goui.slider"] 保存 SliderInfo{Mode,Step,PageStep}。单位由应用解释，名称
沿用 Widget.Name；不引入绕过 Surface.DispatchEvent 的语义设值动作。

widgets/ui.Slider 提供 Mode、TrackThickness、ThumbSize、Icon、Value、Range、Step、
PageStep、Orientation、OnChange 和 OnChangeEnd。重建保留 Widget 身份和一组信号连接，
回调使用最新闭包；相同配置
及 Value 更新保留拖动。卸载断开声明式连接，不夺走窗口的最终销毁所有权。

## 参考与采用范围

- [Qt 6.8 QAbstractSlider](https://doc.qt.io/qt-6.8/qabstractslider.html) 的范围、步进和
  tracking 文档用于参考键盘及实时调节；不引入 position/value 双模型。
- [GTK4 Scale](https://docs.gtk.org/gtk4/class.Scale.html) 和
  [GTK 4.18.0 Range 源码](https://github.com/GNOME/gtk/blob/4.18.0/gtk/gtkrange.c)
  用于参考有界数值及输入控制器分工，不复制 Adjustment 或继承体系。
- [Flutter 3.29.3 Slider 源码](https://github.com/flutter/flutter/blob/3.29.3/packages/flutter/lib/src/material/slider.dart)
  用于参考连续/离散值、变化/结束通知和 slideOnly 的全轨道拖动。GOUI 的 Value 由命令式控件实时维护。
- [Android 14 SystemUI 音量条](https://github.com/aosp-mirror/platform_frameworks_base/blob/android-14.0.0_r1/packages/SystemUI/res/layout/volume_dialog_row.xml)
  使用无手柄的 SeekBar。GOUI 复用单值调节控件，Filled 将无手柄显示和相对拖动一起选择。
- [Avalonia 11.3.0 Slider 源码](https://github.com/AvaloniaUI/Avalonia/blob/11.3.0/src/Avalonia.Controls/Slider.cs)
  用于参考键盘和离散端点。具体点击、滚轮及手势归属按以上 GOUI 契约定义。

- [libadwaita 1.9.0 Scale 样式](https://github.com/GNOME/libadwaita/blob/1.9.0/src/stylesheet/widgets/_scale.scss)
  分开表达手柄表面和主题色轨道；GOUI 使用与 Modern 一致的纯色表面、细描边和
  独立焦点提示，不引入该样式的阴影或 CSS 机制。

以上为文档及源码参考，不代表对应框架或 GOUI 的原生移动端实测结论。
