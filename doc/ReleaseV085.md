# GOUI v0.8.5 发布说明

**已发布（2026-12-19，北京时间）。** 比较基线为 [v0.8.4](ReleaseV084.md)，同步发布
[Demo 0.8.5 / build 1](https://github.com/golang-gui/goui/releases/tag/v0.8.5)。
[发布源码](https://github.com/golang-gui/goui/commit/d6ba84b86e552e5ce4b1143f6fa5f4213ca42726)固定为
`d6ba84b86e552e5ce4b1143f6fa5f4213ca42726`。
0.8.x 仍为当前维护系列，重点维护最新迭代。
本版包含公共接口和行为变化，升级前请检查下方迁移表。

## 主要变化

- **滑块**　新增 [Slider](DesignSlider.md)。标准模式支持连续值、离散步长以及可调的轨道和手柄尺寸。
  填充模式可在整条轨道上相对拖动，轻点保持原值，可在低值端放置固定图标。
  两种模式都支持水平、垂直方向、键盘操作及触摸手势仲裁。
- **浮层与对话框**　[Popover](DesignPopup.md) 可使用原生浮窗或在宿主内绘制。
  菜单和下拉框复用同一套浮层，支持随 Zoom 缩放。应用可分别控制浮层的定位、
  边缘避让和滚动跟随。Dialog 支持可逆的遮罩淡入淡出。
- **文字排版**　[Typography](DesignTypography.md) 支持上下文私有字体和有序字体回退。
  中英文、阿拉伯文等不同书写方向的段落按同一布局框对齐。修正部分中日韩字体选择、
  短行对齐及不换行编辑的定位问题。新增可选的 [GoText](DesignGoText.md) 纯 Go 排版器，
  可配合 Software 离屏绘制。现有窗口继续使用各自的原生排版器。
- **触摸编辑**　TextInput、TextView 支持长按选词、拖动光标与选区手柄、编辑菜单，
  以及在部分可见和嵌套滚动区域内按拖动距离调节滚动速度。
  [移动输入法](DesignIME.md) 支持组合输入、选区同步和实体键盘。
  改进 X11 和 macOS 在非拉丁键盘布局下的快捷键匹配。
- **移动窗口**　Android 改用 Activity 和 SurfaceView，支持分屏时延伸绘制至系统栏下方。
  Android 和 iOS 提供输入面板可见性与遮挡查询。[ContentBox](DesignContentBox.md)
  合并安全区与面板的边缘遮挡，ScrollView 在必要时滚动以显示当前编辑位置。
- **剪贴板**　Android 和 iOS 接入系统[剪贴板](Clipboard.md)。Android 支持通过只读内容
  URI 与其他应用交换图片和自定义 MIME 数据。接收方需支持对应类型和流读取。
- **绘制与滚动**　控件可独立声明自身和子树裁剪，并为阴影等越界内容提供绘制边界。
  纯滚动可复用已有子项排布，触摸惯性参数可配置。动画共享帧时间，优化 OpenGL
  上下文切换和诊断浮窗刷新。

## 从 v0.8.4 升级

### 窗口、浮层与控件

| 原有用法 | 升级方式 |
| --- | --- |
| `app.NewSurface()` | 改为 `app.NewSurface(nil)`，或传入 `*gui.SurfaceOptions`。系统提供的 Surface 默认使用 Overlay，桌面 Window 默认优先 Native。 |
| `PopoverPlacementPoint`、`Position`、`SetPosition` | 改用 `PopoverPlacementManual`、`Offset`、`SetOffset`。偏移以锚点局部 DIP 表示，适用于所有方向。需要原有边缘退避时显式调用 `SetAutoAdjust(true)`，包括 Bottom 定位。 |
| 空样式名自动绘制 Popover 外壳 | 需要原有外观时调用 `SetStyleName("popover")`。空样式名留给内容绘制，SharedPopover 同样适用。 |
| `AutoDismiss`、`SetAutoDismiss`、`ConnectDismissRequest` | 按用途监听 `ConnectOutsidePress`、`ConnectOwnerFocus`、`ConnectOwnerMove` 并主动关闭。外部按下包括锚点，Escape 由内容或按键处理逻辑决定。 |
| 让 Dialog 随布尔条件直接卸载 | 要播放关闭动画，保留声明并切换 `Opened`。命令式调用 `Open()`、`Close()`。需要立即切换时设置 `Animated(false)` 或 `SetAnimated(false)`。 |

例如，在滚动时跟随按钮、优先显示在下方并允许退避的窗口内浮层可以这样创建：

```go
p := gui.NewPopover(anchor, &gui.PopoverOptions{
    Presentation: gui.PopoverPresentationOverlay,
    Transparent:  true,
})
p.SetStyleName("popover")
p.SetWidget(content)
p.SetPlacement(gui.PopoverPlacementBottom)
p.SetAutoAdjust(true)
p.ConnectOutsidePress(func(events.PointerEvent) { p.Hide() })
if err := p.Show(); err != nil {
    p.Destroy()
    return err
}
```

保留实例以便再次显示，结束使用时调用 `Destroy()`。跟随默认开启。
`SetFollowAnchor(false)` 固定本次显示时锚点在宿主中的原点，窗口移动和工作区限制仍然有效。
`Native` 是偏好，创建原生资源不受支持或不可用时独立浮层可以回退到 Overlay。
同一嵌套链使用相同承载。声明式宿主的呈现偏好应在创建时指定。

### 绘制、输入与后端

- **旋转**　`events.NativeGestureEvent.Rotation` 的增量和 `gui.TransformInfo.Rotation`
  的累计值均由弧度改为度。去掉原有的 `* 180 / math.Pi`。在 Y 轴向下的坐标系中，
  `geometry.Rotate(90)` 将向右的向量转向下方。曾为旧方向取反的代码也应检查。
- **自定义控件**　`WidgetBase` 默认返回局部分配矩形和 `ClipNone`。
  阴影、变换等超出控件的绘制需要覆盖 `PaintBounds()`，主动裁剪可覆盖 `ClipMode()`，
  返回 `ClipSelf`、`ClipChildren` 或 `ClipAll`。详见[绘制边界](DesignWidgetPainter.md)。
  需要感知进入或离开呈现树时使用 `ConnectMap`、`ConnectUnmap` 或声明式
  `OnAppear`、`OnDisappear`。映射状态不保证控件在视口内。
- **字体**　自定义 `typography.Context` 需要实现 `SetFontFallback(...string) error`。
  局部回退可用 `FontInfo.Fallback` 配合 `typography.FontFallbacks(...)`。
  在创建布局前配置私有字体和回退列表，旧布局保留创建时的字体集合。
- **输入面板**　通过 `surface.InputPanel()` 调用 `Show`、`Hide`、`State`
  和 `ConnectChanged`。显示请求成功不保证实际可见。已使用 ContentBox 的页面
  应检查是否又自行扣除了键盘高度。面板能力由可选的 `platform.WindowInputPanel` 提供。
- **平台适配**　`NewInputMethod(window, handler)` 改为 `NewInputMethod(window)`，
  用 `SetClient` 绑定带有 `Apply` 回调的 `InputMethodClient`，传 nil 解绑，
  代替原来的 `SetEnabled`。应用侧编辑后通过 `Update` 通知原生端。文字偏移使用
  UTF-8 字节。光标工厂 `NewCursor` 现在接收 `platform.Surface`。
  自行集成 Android 宿主的项目请核对 [Activity 和打包资源](DesignMobileBuild.md)。
- **扩展接口与结构体**　检查自定义实现和测试替身，尤其是 Widget、Surface、
  InputMethod 和 Typography。为扩展过的选项和数据结构使用具名字段，避免依赖
  `PopoverOptions`、`FontInfo`、`InputMethodResult` 等结构体的字段顺序。

DIP 仍使用 float32。计划中的 [float64 迁移](HiDPI.md#float64-dip-v090) 留待 v0.9.0。

## Demo 与支持范围

在本版源码根目录运行 `go run ./example/demo`。建议从基础控件页的音量滑块开始，
在文本编辑页选择“多语混排”，再到布局与滚动页比较缩放范围，到菜单与覆盖层页切换
滚动跟随、Overlay 呈现和遮罩动画。详见 [Demo 操作说明](../example/demo/README.md#v085-展示与发布准备)。

[正式附件](https://github.com/golang-gui/goui/releases/tag/v0.8.5)覆盖 Windows amd64、
Linux amd64/X11 和 macOS arm64。Windows 直接运行未签名的 EXE，Linux 为单文件添加执行权限，
macOS 解压 ZIP 后打开应用。macOS 版本已完成 Developer ID 签名、Apple 公证和票据装订。
三端均已检查文字输入、滚动、菜单、窗口调整和滑块交互。构建来源与校验值见
BUILD-INFO.md 和 SHA256SUMS。

Android 和 iOS 仍属实验性支持，未列入桌面 Demo 附件。浮动键盘遮挡取决于系统提供的范围，
输入面板关闭与系统 Back 导航是独立操作。Android 写入 HTML 时还需提供纯文本。
混排字形和 Emoji 取决于可用字体。GoText 的独立字体环境不会自动扫描系统字体。

## English summary

GOUI v0.8.5 adds standard and filled sliders, native and in-window popovers, animated
dialog backdrops, touch selection handles, ordered font fallback and an opt-in GoText
backend. Android and iOS gain clipboard exchange, text input and keyboard occlusion
tracking. ContentBox and ScrollView cooperate to keep the active editor visible.

When upgrading from v0.8.4, pass options or nil to `NewSurface`. Replace popover
Position with Offset, use Manual for point placement, enable AutoAdjust when needed
and select the shell style explicitly. Handle dismissal through outside-press and
owner signals. Gesture rotation now uses clockwise degrees. Check custom paint bounds,
clip modes and font contexts. Platform adapters bind input methods with `SetClient`
and use `Surface.InputPanel()` for keyboard requests. DIP remains float32.

Run `go run ./example/demo` for the updated gallery, including mixed-script editing,
zoom controls and popover tracking. [Demo 0.8.5 / build 1](https://github.com/golang-gui/goui/releases/tag/v0.8.5)
is available for Windows amd64 (run the unsigned EXE), Linux amd64/X11 (make the file
executable) and macOS arm64 (unzip and open the signed and notarized app). All three
desktop builds were checked for text entry, scrolling, menus, resizing and slider interaction.
Mobile support remains experimental.
Available fonts determine script and emoji coverage. The 0.8.x series remains under
active maintenance, with priority given to its latest iteration.
