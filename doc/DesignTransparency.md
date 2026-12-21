# Window / Popup 透明绘制

> 状态：platform 三平台透明绘制已由用户验证通过；GUI 接入已实现，GUI 示例待真机体验。
> 本文替代 DesignLinuxTransparency.md 中仅 Linux、仅 Window 的透明绘制方案。
> 输入区域、Overlay 和完整 CSD 不在本切片内。

## 公共契约

```go
type WindowOptions struct {
    Transparent bool
    Chrome WindowChrome
}
type PopupOptions struct {
    Transparent bool
}
type Surface interface {
    Transparent() bool
    NativeHandle() uintptr
    Draw(image.Image) error
    RequestPaint() error
}

NewWindow(size geometry.Size, handler EventHandler, options WindowOptions)
NewPopup(owner Window, size geometry.Size, handler EventHandler, options PopupOptions)
```

- 默认不透明。透明是显式创建请求，不是透明失败后悄悄降级的偏好。
- Window 和 Popup 使用相同的底层透明表面；Popup 不继承 owner 的透明选项。
- Transparent 报告创建的 alpha 表面配置，创建后不可切换；不是窗口可见性、
  当前合成器状态、最终像素 opacity 或鼠标命中的查询。
- 创建窗口检查系统前提，NewPainter 检查实际绘制资源。失败返回错误。
  Linux 无合成器返回 ErrUnavailable，无适合的 ARGB visual 返回 ErrUnsupported。
  Windows 透明路径要求 Windows 8+ 与 DWM；普通不透明路径保持原兼容性。
- 原生边框、按钮不由此变成透明，也不自动增加圆角、阴影或背景模糊。
- Surface.Draw 同步消费图像，不保留调用方的像素引用。透明目标按 image.Image 的
  预乘 alpha 约定消费 RGBA/BGRA。每帧用 Clear(Color{}) 清空，再绘制所需形状。
- 视觉透明不承诺输入穿透：本次没有设置 ShapeInput、WS_EX_TRANSPARENT 或
  ignoresMouseEvents。系统对透明区域的原生输入行为仍可能不同。

## 呈现路径

| 平台 | OpenGL | Software | Direct2D |
| --- | --- | --- | --- |
| Linux/X11 | XRender ARGB visual 匹配 GLX FBConfig/GLXWindow | 同一 visual/depth 的 XImage，预乘 BGRA | 不适用 |
| macOS | NSWindow 非 opaque、clearColor，NSOpenGL surface opacity=0 | CGContext 清空旧内容，CGImage premultiplied alpha | 不适用 |
| Windows | 带 8 位 alpha 的 WGL framebuffer，DWM alpha redirection | CPU 光栅化后复用 Direct2D 的 composition 上传资源 | DXGI composition swap chain + DirectComposition visual |

graphics.Color 始终使用预乘颜色；后续已按 [绘制颜色契约](DesignGraphicsColor.md)
统一构造、三后端原生颜色边界及文字颜色转换，不在透明呈现路径重复预乘。
Software 内部同样使用预乘 alpha，透明目标直接提交当前帧缓冲，不执行旧的不透明
呈现路径所需的 unpremultiply，也不增加整帧输出拷贝。

### Linux

不能仅看 GLX_ALPHA_SIZE：必须由 XRender 确认 visual 的 alpha mask。当前接受
32 位、R/G/B/A 位于 16/8/0/24 的标准 BGRA 排列。GLX 不可用时，从 Xlib screen
visual 列表选择同样的格式，Software 不依赖 GLX。

窗口保存自身 visual/depth；不再错误地对非 root visual 的窗口使用 root depth
构造 XImage。透明背景像素为 0。仍使用现有 GLXWindow 与 resize 协调路径。

### macOS

窗口和 Popup 的创建入口共同配置 NSWindow 的 opaque/backgroundColor。
普通 NSView 默认是非 opaque，无需增加特殊内容视图类型。
Software 透明帧必须先清除 CGContext，否则透明像素无法擦掉上一帧。
Retina 仍按现有物理像素到 view points 的转换绘制。

### Windows

Direct2D 保持已有 D3D11/DXGI/D2D 1.1 资源链，增加 DirectComposition Device、
Target 和 Visual。透明目标使用 WS_EX_NOREDIRECTIONBITMAP、PREMULTIPLIED swap
chain 和 D2D bitmap；资源失败清理和 device-lost 重建包含 composition 对象。

CreateSwapChainForComposition 要求 FLIP_SEQUENTIAL、SCALING_STRETCH 和非零初始
尺寸。这里的 STRETCH 是 API 要求，并不把 visual 拉到窗口大小：visual 始终 1:1，
buffer 仍按实际物理尺寸 ResizeBuffers，保留原有同步 resize 重绘机制。

Window/Popup 只保存透明配置，创建时不设置绘制后端专用的扩展样式。
Direct2D Painter 和 wglContext 各自通过 NativeHandle 取得 HWND，在初始化时
完成呈现配置；不通过 Window 的 NativePrepare 接口反向调用，也不在 Window 中
保存当前绘制后端状态。成功绑定后不解除或切换；初始化失败清理资源并回滚扩展样式，
以便创建流程尝试其他后端。

WGL 需要 DWM redirection，创建 OpenGL context 时配置对应 HWND；
启用空 blur region 以保留 framebuffer alpha，采用 GLFW 的集成路径，不做 GPU
读回，也不使用 WS_EX_LAYERED。DWM alpha 在 context 创建成功后最后启用，
避免此前失败的步骤改变 DWM 配置。同一表面不允许同时使用多个呈现后端或绑定后更换后端。

Software 仅借用 composition 做像素上传与呈现，光栅化仍由 Software 完成。
上传 Painter/Image 由原生 Window 持有，尺寸不变时 Update，销毁窗口前释放。
因此 Windows 的透明 Software 呈现也依赖 D3D/DXGI（硬件设备或 WARP），不是
纯 GDI 的透明兜底；不透明 Software 仍使用原有 GDI 路径。

透明 Direct2D 目标默认灰度文字抗锯齿。不透明目标保留原来的文字效果。
这不是 DirectWrite 不支持透明：ClearType 需要文字背景已知且不透明，不能对
整张含透明内容的表面无条件启用。本次不引入不透明区域追踪或修改文字公共 API。

## GUI 接入

```go
// WindowOptions 保留原来的 Size / Chrome 字段。
type WindowOptions struct {
    Size        geometry.Size
    Chrome      WindowChromeMode
    Transparent bool
}
type PopoverOptions struct {
    Presentation PopoverPresentation
    Transparent  bool
}

func NewPopover(anchor Widget, options *PopoverOptions) Popover
// Window / Popover 均提供 Transparent() bool，无 setter。
```

创建时复制选项，nil 和零值默认不透明。Popover 不继承 owner 的透明配置，
通过 `PopoverOptions.Transparent` 显式请求透明表面。共享浮层的协商与资源复用规则见
[SharedPopover](DesignSharedPopover.md#通用显示与平台职责)。Window 的 Chrome 降级保留透明请求。
Popover.Show 失败不进入可见或模态状态，不发送伪造的关闭通知。

### 背景属于样式，清空属于帧初始化

Window 默认使用 `window`，Popover 默认不使用外壳样式。显式调用
`SetStyleName("popover")` 可使用主题外观；空名称恢复各自默认行为。
绘制顺序统一为：清空帧缓冲 → 样式主体背景 → Widget 内容 → 窗口装饰控件。

- 透明表面清空为零 RGBA；不透明表面清空为不透明黑色，确定未覆盖区域的值。
- 样式背景独立于 Clear。显式外壳按主体范围绘制，阴影占位不填充背景。
- 未设置或 nil 背景不填充；显式透明背景也不会盖住透明帧缓冲。
- 自定义样式表沿用原有替换语义，需要默认规则时扩展 `DefaultStyleRules()`，不增加隐式级联。
- 内容为空仍提交清空后的帧，避免上一帧残留。应用样式更新同步失效窗口和 Popover。
- Window.SetStyleName 仅请求自身重绘，不向 Widget 继承样式、不改变布局或
  Transparent 配置；相同名称或销毁后的 setter 是 no-op。只消费 BackgroundColor，
  原生/GUI 装饰几何不由该样式决定。GUI 装饰的亮暗选择跟随此窗口的实际背景。
- 样式表仍属于应用；独立透明窗选择自己的透明背景规则，不能改写共享 `window`
  规则来影响所有窗口。不增公开颜色 setter 或每窗口样式表。

背景的含义是“窗口主体底色”，不是“整张原生表面的清空色”。Linux GUI Integrated
后续切片已复用同一背景色，绘制圆角主体、在安全矩形内绘制内容/按钮，再绘制
边框；安全裁剪阻止子控件盖住圆角。不使用整帧圆角遮罩，不预留或绘制阴影。
Linux GUI 自绘 Integrated 的根布局与安全裁剪使用同一内侧矩形，四边保留给
窗口缩放；HeaderBar 随根布局避让，不重复添加 Padding。最大化/全屏恢复完整
区域，其他平台原生 Integrated、Native 和 None 不增加避让。细节见
DesignGUIWindowChrome.md；不扩展为公共 SafeArea，也不改变窗口坐标系。
该模式自动请求 alpha 表面，`Transparent()` 因而报告 true。Native/None/Popover 的
透明选项与样式仍彼此独立，不会自动生成圆角或阴影。指定输入区域已取消。

本轮不添加 UI 透明选项或迁移 Menu/Tooltip 到 Overlay。

## 验证

- Software 单元测试：1x/2x、半透明预乘值、连续帧透明清空。
- Linux 原生 GL framebuffer 读回：ARGB visual 与半透明 Clear 的实际 RGBA 值。
- 三端原生创建测试：默认不透明、Window/Popup 独立透明、失败不伪造成功。
- 原生呈现测试：Software/OpenGL，Windows 额外 Direct2D，两种宿主、多帧清空。
- DirectComposition vtable ABI 测试；Windows/macOS 交叉编译。
- 用户已确认三平台底层透明绘制通过；设备丢失恢复仍需专项验证。
- GUI 单元测试覆盖 1x/2x、清空与背景顺序、空内容、默认/动态样式、Chrome 降级、
  Popover 选项隔离、复用/重建和失败清理；GUI 真机外观仍待体验。

```sh
go test ./...
GOUI_TEST_TRANSPARENCY=1 go test ./platform/test -run Transparent -count=1 -v
GOUI_PLAT_PAINTER=software go run ./example/transparency
GOUI_PLAT_PAINTER=opengl go run ./example/transparency
# Windows: GOUI_PLAT_PAINTER=direct2d
```

示例点击任意表面后清空/恢复内容，Popup 部分超出 owner；用于肉眼检查边缘和残留。
只有 Window 保留原生标题栏便于移动和关闭，不把自绘标题栏策略混入示例。

GUI 的旧 `example/gui_transparency` 已于2026-11-03移除。当前可运行 `go run ./example/demo`，
在“窗口与检查”中打开透明 None／BorderBox 窗口；Window／Popup 透明表面的专项检查
仍使用上述平台例程。同样可通过 `GOUI_PLAT_PAINTER` 选择绘制后端。

## 原生依据

- [Direct2D alpha 与文本抗锯齿](https://learn.microsoft.com/en-us/windows/win32/direct2d/supported-pixel-formats-and-alpha-modes)
- [CreateSwapChainForComposition](https://learn.microsoft.com/en-us/windows/win32/api/dxgi1_2/nf-dxgi1_2-idxgifactory2-createswapchainforcomposition)
- [DirectComposition 初始化](https://learn.microsoft.com/en-us/windows/win32/directcomp/initialize-directcomposition)
- [GLFW Win32 framebuffer transparency](https://github.com/glfw/glfw/blob/master/src/win32_window.c)
- [macOS OpenGL 窗口表面](https://developer.apple.com/library/archive/documentation/GraphicsImaging/Conceptual/OpenGL-MacProgGuide/opengl_contexts/opengl_contexts.html)
- [X11 compositing manager selection](https://specifications.freedesktop.org/wm/latest/ar01s08.html)

## 合成能力同步查询（2026-11-10）

应用可以在创建自定义透明窗口前选择替代外观或提示用户。该系统环境事实统一放在
Settings，不新增能力集合、Display/显示器对象，也不在 Application/App 保留重复入口：

```go
// platform.Settings
Composited() (bool, error)

// gui.Settings / ui.Settings
Composited() bool

// Application.Settings() / App.Settings() 返回对应的 Settings。
```

Composited 表示当前窗口系统环境能够合成表面的 alpha，不是 GPU 加速、ARGB visual
存在或某个 Window 的透明配置，也不保证任意 NewWindow/NewPopup/NewPainter 能创建
透明资源。没有合成器为 false、nil；查询失败由平台返回错误，GUI 快照保守使用 false，
不记录日志或弹窗，其他字段仍独立解析。业务仍需处理实际透明创建失败。

- platform.Settings 在 UI 线程查询当前事实。X11 的 Settings 借用 Platform，使用
  已缓存的 default screen `_NET_WM_CM_Sn` atom，每次读 selection owner，不缓存状态。
  Window/Popup 透明创建前复用平台私有即时查询，不依赖 GUI 快照，不反复 InternAtom。
- Windows 复用已有 DwmIsCompositionEnabled 绑定，传播查询失败。API 返回 false
  时复用 OS build 查询：Windows 8 起 DWM 必须启用，无相应兼容 manifest 时的
  false 是历史兼容值，build >= 9200 据系统契约报告 true。只缓存不可变 OS build。
- Cocoa、UIKit 和 Android 系统环境始终合成。Android/iOS 增加只支持 Composited 的
  Settings，其他设置返回 ErrSettingUnsupported，不能为它们捏造系统值。
  Composited=true 不扩大移动端系统宿主或 Transparent 窗口的支持契约。
- GUI 的 getter 只读快照，不直接查询原生状态。初始化、每两秒更新、整份比较与
  发布后 ConnectChanged 完全复用 Settings；服务未就绪时为 false，Run 结束后停止
  轮询，已经取得的 GUI Settings 保留最后快照，不访问失效原生资源。
- UI 的 getter 通过 App.Sync 读取 GUI 快照，停止后返回 false。Settings 变化复用
  现有唯一连接和 RequestUpdate 合并调度；不新增 ConnectComposited、计时器或订阅。

运行期启停合成器后，平台查询立即反映事实，GUI/UI 最迟在下一次 Settings 检查后
更新。因此三层可能短暂不同，不能把 GUI 快照当作透明创建的前置保证。
Transparent() 仍是不可变的表面创建配置；Settings 自动重建声明式树不承诺替换
已存在的透明 Window/Popup。如需动态切换外壳，须另行设计资源重建策略。

参考与取舍：采用 GTK4 区分 alpha 表面与合成环境的语义；统一使用 GOUI 的 Settings
入口、快照与错误策略，不照搬 GdkDisplay/显示器模型，也不把 getter 改成隐式原生访问。

- [GDK is_composited](https://docs.gtk.org/gdk4/method.Display.is_composited.html)、
  [is_rgba](https://docs.gtk.org/gdk4/method.Display.is_rgba.html)：当前官方文档分别描述
  alpha 正确合成的环境与表面具有 alpha 的事实。
- [EWMH compositor selection](https://specifications.freedesktop.org/wm/latest/ar01s08.html)：
  compositor 必须持有对应 screen 的 manager selection；atom 存在不等于 owner 存在。
- [Microsoft DwmIsCompositionEnabled](https://learn.microsoft.com/en-us/windows/win32/api/dwmapi/nf-dwmapi-dwmiscompositionenabled)：
  明确 Windows 8+ 常开及 manifest 兼容返回；该例外有原生契约依据。
- [Apple Core Animation](https://developer.apple.com/library/archive/documentation/Cocoa/Conceptual/CoreAnimation_guide/CoreAnimationBasics/CoreAnimationBasics.html)、
  [Android SurfaceFlinger](https://source.android.com/docs/core/graphics/surfaceflinger-windowmanager)：
  系统图层/表面合成模型不意味着 GOUI 的具体顶层窗口支持透明。

### 验证计划

包内验证 GUI 快照初始化、getter 不查询、true/false/错误与逐字段兜底、变化去重，
以及 UI 同步线程、停止后行为和复用 Settings 自动重建。已有定时器测试保持精确
读取计数；加入第六项设置后每轮由五次改为六次，不放宽线程或取消检查。
Windows 无兼容 manifest 测试通过公开 Settings 调用并检查销毁后错误。

独立入口 `tests/window/ui/composited` 以外部预期断言三层和实际菜单配置，通过正常
PointerDown/Up 打开菜单，不把三层一致当作唯一证据。运行期切换只在独立 X11 会话
执行：不点击 Query 也应在既有检查周期后更新快照文本、触发 UI 重建；平台即时值
与 GUI 快照存在短暂差异属于契约。关闭旧菜单后再切换，不修改用户桌面配置。

### Settings 迁移执行记录

- Go 1.25.8、Linux amd64 的已跟踪源码隔离副本执行
  `CGO_ENABLED=0 go test -json -count=1 ./...`：4836 通过、11 跳过、0 失败；
  `CGO_ENABLED=1 go test -race -count=1 ./gui ./ui` 与 `go vet ./gui ./ui` 通过。
  原工作区 `CGO_ENABLED=0 go test ./...` 仍因原有未跟踪旧 Window.Show/SetTitle、
  windowMount 字段等调用编译失败；保留这些文件，全仓通过仅指隔离副本。
- Xvnc/Xfwm4、1x、Software/OpenGL llvmpipe，两后端 × 合成器 on/off 四组通过；
  外部 Xlib 查询 selection owner 作为独立预期，断言三层与实际菜单透明配置一致。
  同一进程切换合成器后，不点击 Query，Settings 快照自动从 true 到 false 再到 true，
  构建计数从 2 到 3 再到 4；原生 F6 确认更新后三层一致。截图检查快照行和旧查询
  行彼此独立，未新增生产轮询或通知设施。
- macOS 15.7.7 arm64：通过 SSH 原生运行 GUI/UI 的 TestSettings 定向测试；通过
  交互桌面运行窗口自动验收，OpenGL 1x，三层/菜单透明为 true，正常退出为 0。
  传输包 SHA-256 已核对，未把交叉编译当作窗口验收。
- Windows amd64 的窗口、GUI/UI 与 Win32 测试目标编译通过；远端 Windows 10
  19045 测试包 SHA-256 一致，但 SSH 与交互桌面均返回拒绝访问，安全中心明确提示
  管理员阻止操作，窗口启动脚本退出码 5。尚未运行原生断言，不能记为通过；
  已请求允许本轮测试程序，未关闭防护或尝试绕过策略。
- Android ARM64 APK、iOS ARM64 Simulator 未签名 app 经 cmd/goui 正式组件构建
  通过，仓库外消费者改用三层 Settings 接口；本轮未运行移动设备/模拟器。
- 开发中共享计时器测试仍按五项设置计数而失败，现按六项设置精确更新，未放宽
  派发前不查询与停止后失效检查。自动窗口首轮受状态文本引发布局变化影响未打开
  菜单，将按钮排在动态文本上方保持命中位置稳定后，四组原断言通过。
  本机截图工具缺失及窗口搜索命中隐藏辅助窗口仅影响验收脚本，分别使用现有
  PIL 截图和仅搜索可见窗口修正，未修改生产窗口行为。

迁移前独立 Application 查询的结果不替代上述验收，旧入口不作为兼容 API 保留。

后续独立处理：X11 桌面 Window.Visible 事实同步、Tooltip/DropDown 的不透明降级
缺口、运行期透明资源重建。它们不在本次 Settings 迁移内。

## 合成能力变化待复核

- [ ] 在 X11 合成能力运行中改变时，核对 Visible 观察值、Tooltip 与 DropDown 的不透明降级及表面重建。需分别确认可见性、输入和资源释放，不能只验证创建时的能力判断。
