# GOUI HiDPI 设计

> 状态：跨平台 HiDPI（高分屏 / 缩放）支持的坐标契约与落地方案
> 适用范围：`platform/`（三后端 + 三 painter）与 `gui/`
> 相关文档：`doc/PlatformDev.md`（平台层结构与约定）
> v0.9.0 目标：逻辑 DIP 与共享几何计算迁移为原生 `float64`，不引入数值别名。
> [迁移计划](#float64-dip-v090)尚未实施，不将前文现有接口提前解释为双精度接口。

---

## 1. 目标与非目标

**目标**：在 Retina / HiDPI / 分数缩放屏幕上，让 GUI 以逻辑坐标（DIP）布局、以物理像素分辨率渲染，文字与图形都清晰，输入命中与布局在同一坐标空间。

**非目标（本轮不做，留 TODO）**：
- 边框 / 细线的布局取整（仿 WPF `UseLayoutRounding`）；文字已用像素 snap 解决（见 `platform/graphics/{opengl,software}/painter.go` 的 `DrawTextLayout`）。
- x11 的 RandR 物理尺寸推导、动态 scale 变化监听；x11 `Platform.Destroy()` 收尾。

> `Window.ScaleFactor()` 已随本轮删除：scale 折进 `SizeEvent`（`PixelWidth/Width`）后成为单一事实源，公开的 per-window 查询不再需要。win32 保留内部小写 `scaleFactor()` 用于把物理坐标归一化为逻辑。

---

## 2. 一个统一规律：渲染目标的原生单位

| | 渲染目标默认单位 | 含义 |
|---|---|---|
| **win32 / x11** | **物理像素**（HDC / X drawable / GL drawable / client rect 都是像素） | 原生即物理，无需额外操作 |
| **cocoa** | **逻辑点**（NSView 的 CGContext、默认 NSOpenGL 表面按 backing 自动缩放） | 必须**显式切到物理**才能拿到 Retina 分辨率 |

因此各平台的工作量天然不同：win32/x11 主要是"坐标单位归一化"，cocoa 额外需要"把表面切到物理分辨率"。

---

## 3. 坐标契约（核心）

三个 painter 的 `Begin` 契约一致且已正确：

```
Begin(物理宽, 物理高, scale)   // 绘制坐标是逻辑的
```

- software / opengl：逐图元手动 ×scale（opengl 经 nanovg `BeginFrame(逻辑, scale)`）。
- direct2d：`Resize(物理)` + `SetDpi(96*scale)`，由 D2D 内部 ×scale。

HiDPI 的本质不是改 painter，而是**统一喂进来的坐标单位**。约定：

- **gui 世界统一用逻辑（DIP）**：布局（Measure/Arrange）、命中测试、widget 矩形全部逻辑坐标。gui 保持平台无关、基本 scale 无关。
- **平台边界负责归一化**：把原生 size / pointer 转成逻辑再上报；物理像素只在需要精确表面时提供。
- **scale 折进 SizeEvent**，不再有独立的 `ScaleEvent`：

```go
// platform/events/window_event.go
type SizeEvent struct {
    Width, Height           float32  // 逻辑 DIP —— 布局/命中测试
    PixelWidth, PixelHeight float32  // 物理像素 —— painter.Begin 表面（精确）
}
```

- gui.paint：`Begin(PixelWidth, PixelHeight, PixelWidth/Width)`。物理尺寸由平台**直接精确给出**，scale 由 `Pixel/Logical` 派生 —— 无二次取整，表面与坐标完全对齐（分数 scale 也精确）。
- Pointer / Wheel：平台内部 ÷自己的 scale 后上报**逻辑坐标**（与 widget 矩形同空间，gui 直接命中测试）。
- **不变量**：每条 scale 变化路径都必须发一个 `SizeEvent`（scale 变则物理尺寸必变），所以把 scale 折进 SizeEvent 不丢事件语义。

各平台如何填 SizeEvent 的四个字段：

| 平台 | 物理（Pixel*）来源 | 逻辑（Width/Height）来源 |
|---|---|---|
| cocoa | `view.ConvertRectToBacking(frame)` | `view.Frame()`（点，现成） |
| win32 | client rect（`WM_SIZE` lParam / `GetClientRect`） | 物理 × 96 / `GetDpiForWindow` |
| x11 | `ConfigureNotify` 的 width/height | 物理 / 缓存的全局 scale（见 §5） |

物理值总是取原生精确值；逻辑值在 win32/x11 上由物理派生（可为分数，用 float32 保精度）。

---

## 4. 已落地阶段与当前限制

### Phase 0 —— 共享原子改动（三 GOOS 必须一起改到能编译）

改 `SizeEvent` 结构 + 删 `ScaleEvent` 会同时打断 events / gui / 三后端，因此这是不可分割的一步。

- `platform/events/event.go`：删 `Scale` 枚举常量（iota 重排；dispatch 按具体类型 switch，不依赖枚举值，安全）。
- `platform/events/window_event.go`：`SizeEvent` 改 4×`float32`；删 `ScaleEvent` 类型与 `_ Event = ScaleEvent{}` 断言。
- `gui/window.go`：
  - `width/height` 由 `uint` 改 `float32`，新增 `pixelWidth/pixelHeight float32`；删 `scale` 字段（改 paint 时派生）。
  - `DispatchEvent` 的 `SizeEvent` 分支存逻辑+物理；删 `ScaleEvent` 分支。
  - `paint`：`Begin(pixelWidth, pixelHeight, pixelWidth/width)`（`width==0` 时 scale 取 1 兜底）。
- 三后端 SizeEvent 发射点适配（详见 §3 表）：cocoa 合并 Scale/Size 为一个 SizeEvent 并删两处 ScaleEvent；win32 `WM_SIZE` 补逻辑、`WM_DPICHANGED` 删 ScaleEvent 保留 resize；x11 `ConfigureNotify` 按当前全局 scale 换算逻辑尺寸（见 Phase 3）。

### Phase 1 —— win32 正确性

- `input_windows.go`：pointer / wheel 坐标 ÷scale 归一化为逻辑。
- 核对创建时首个 `WM_SIZE` 已带正确 dpi（自然覆盖初始 scale）。
- direct2d / GL drawable / `PER_MONITOR_AWARE_V2`：已就绪，仅核对。

### Phase 2 —— cocoa 正确性

- appkit 绑定 `setWantsBestResolutionOpenGLSurface:`，建 GL context 时对 NSView 调用 → GL drawable 变 backing 物理像素。
- `window_darwin.go` `drawImage`：dest rect 改逻辑点尺寸（`view.Frame()`），物理位图经 CGContext ×backing 落到 1:1。

### Phase 3 —— x11 缩放（当前实现）

X11 使用进程内缓存的全局 scale：首次查询后固定，窗口创建、ConfigureNotify、
pointer／wheel 和 painter 共享该值，不再提供已删除的 Window.ScaleFactor。

## 5. x11 scale 检测策略

当前优先级以 [scale_linux.go](../platform/linux/x11/scale_linux.go) 为准：

1. 有效 GOUI_PLAT_SCALE 显式覆盖；
2. 有效 GDK_SCALE；
3. GTK Settings 的 gtk-xft-dpi（DPI × 1024），换算为 DPI／96；
4. 缺失时使用 X11 96 DPI 对应的 1x 基线。

当前没有 gdk_monitor_get_scale_factor 查询或动态缩放监听；Cursor 的主题订阅
也不能当作窗口 scale 已动态更新。动态缩放／跨显示器与更细的像素布局策略
属于 [未来路线](Roadmap.md#future-settings-hidpi)，实施时必须同步尺寸和输入事实。

## 6. 验证方式

- 三 GOOS 交叉编译：`GOOS={windows,darwin,linux} go build ./...`。
- 运行期用临时 `[goui-dbg]` 日志核对 `scale / 物理尺寸 / drawable` 三者对齐（定位后清除）。
- 重点在 2× 屏上验证文字清晰度（1× 屏因像素密度低本就偏软，不足以判断）。

<a id="float64-dip-v090"></a>

## 7. v0.9.0：float64 DIP 迁移计划

状态：已确认版本目标，待实施。当前待办见 [Plan](Plan.md)，版本方向见
[Roadmap](Roadmap.md)。本节定义迁移范围、实施顺序与验收条件，不代表当前源码
已经完成类型切换。

### 7.1 目标与边界

v0.9.0 将共享逻辑几何、布局、滚动和输入中的 DIP 数值直接改为 `float64`。
不引入 `DIP`、`Scalar`、`Coord` 等数值别名或新定义类型，也不维护两套公开几何 API。
局部坐标、窗口坐标与文档坐标的含义继续由接口契约说明。

主要收益是长文档、大列表和大画布的小数位置精度，以及累计、相减、矩阵组合和
逆变换的数值稳定性。例如 float32 在 1000 万 DIP 附近的相邻值间距为 1 DIP，
在 2400 万 DIP 附近为 2 DIP；反复将细小增量写回该范围的 float32 状态会丢失输入。
迁移需要消除这类完整数据链中的窄化，不只把某次加法临时转为 float64。

这项迁移不改变 DIP 与物理像素的单位关系，不自动改善字体 Hinting、抗锯齿或
图片采样，也不改变已确认的像素对齐策略。不捆绑布局取整、Widget 像素对齐继承、
滚动呈现策略、场景图或新的缓存体系，不扩大原生纹理、位图及文字后端的尺寸限制。

### 7.2 迁移范围

| 范围 | v0.9.0 目标 |
| --- | --- |
| `core/geometry` | Point、Size、Rectangle、Insets、CornerRadius 的空间值及相关参数、返回值使用 float64；Transform 的六个元素及构造、组合、逆变换统一使用 float64 |
| `layout` | 约束、测量结果、基线、间距、位置和尺寸计算使用 float64；直接参与布局分配的权重和比例计算一并核对，避免 float32 中间结果成为瓶颈 |
| `gui`、`ui`、控件与样式 | 布局分配、长度属性、滚动位置与范围、Reveal、虚拟化、信号、声明式值和对应公共接口贯通 float64 |
| 输入、坐标查询与语义 | 平台归一化后的逻辑位置、按 DIP 计量的位移、局部坐标转换、命中测试和 Snapshot.Bounds 使用同一双精度逻辑几何；Wheel 的混合单位仍由 DeltaMode 明确区分 |
| 动画与手势 | 几何端点、位移、速度及直接影响几何插值的比例计算使用 float64；保留原有时间单位、状态机和输入分发路径 |
| 绘制与文字接口 | Painter 的 DIP 参数、Path 中的逻辑几何、PixelScale 及相关几何缩放计算、文字布局约束与测量结果使用 float64；审视 Path 中坐标、角度和操作码的存储，避免机械替换混合数据 |
| 平台适配 | 原生事实先按原生类型读取，再在平台边界转换为 float64 逻辑几何；绘制后端集中承担原生类型转换 |

Transform 的线性系数、缩放和角度不是 DIP，但属于同一几何计算链，不能只提升
平移字段而保留低精度的组合计算。已有 float64 文档位置、累计和相对坐标路径保持
精度，结合新接口消除重复投影，不重新增加更低精度的中间状态。

不按 `float32` 关键字全仓替换。颜色、透明度、物理像素、时间、原生协议与 ABI
字段分别按实际语义保留类型；`FontInfo.Size` 当前使用 typographic points，不能
因本次迁移改变字号单位。pt 到 DIP 的计算在相应边界核对精度，不顺带重设计字体 API。
现有物理表面尺寸接口也不因 DIP 类型切换而隐式改变单位或增加另一套尺寸来源。

### 7.3 坐标与后端转换规则

1. 布局、事件、动画、滚动和语义快照保留连续 float64 DIP。像素对齐结果仍只用于
   绘制，不反馈到逻辑状态；继续由 graphics.Painter 实现统一对齐计算。
2. 大文档位置先在 float64 中减去滚动位置或绘制基准，再形成视口附近的局部几何。
   不能先把大位置和反向位移各自转为 float32，寄希望于后端相减恢复已经丢失的精度。
3. Software、OpenGL／OpenGL ES、Direct2D 分别明确最后的表示转换边界。原生
   FLOAT、GPU 顶点及既有依赖要求的 float32 可以保留；需要说明转换顺序、可表达
   范围及失败处理，不以额外偏移或强制取整补偿边界错误。
4. Direct2D／DirectWrite、Android 原生浮点接口、CoreText／CGFloat、Pango／Cairo
   各自沿用真实 ABI 和单位。固定点文字单位及原生尺寸上限仍须显式换算和校验；
   不将共享 float64 字段直接替换进原生结构体。
5. SnapRect 的输入输出和自动对齐共享双精度几何规则。复核幂等性、半像素取舍、
   描边宽度、图片 1:1 映射、文字整体原点、clip 包络及逆变换判定，保留绘制状态
   语义，不把运算精度变化造成的行为差异默认为可接受。

原生像素参考必须比较相同的最终原生参数。参考仍独立计算预期；数据表示变化时
同步复核原点／尺寸到边界的重建，不能通过增加容差、删除断言或跳过场景掩盖差异。

### 7.4 兼容性与迁移说明

这是 v0.9.0 的公共 API 类型变更。无类型数值常量通常无需调整，已声明的 float32
变量、自定义 Widget／布局／Painter 接口实现、回调、signal 和 ui.State 泛型参数
可能需要修改。说明应提供 float32 到 float64 的典型调用迁移，并区分逻辑空间值
与需要保留 float32 的颜色、原生参数和 GPU 数据。

不添加 `SetWidth32` 等并行接口或隐式数值转换层。检查 JSON 开发协议、Snapshot、
缓存键和序列化：数值字段的单位与含义保持，不能假定增加精度后字符串表示、精确
比较或缓存命中完全不变。真实和模拟输入继续经过 Window.DispatchEvent。

### 7.5 实施阶段

| 阶段 | 工作与完成条件 |
| --- | --- |
| 1. 清点与基线 | 按单位清点公开数值和内部窄化点；列出各原生后端转换边界、受影响消费者、现有失败及性能基线；先确定大坐标回归的独立预期 |
| 2. 原生边界准备 | 在既有适配包中明确转换及范围校验，保持原生绑定 ABI；复核图像、文字、Path 和事件桥接，不另建重复绑定或新绘制层 |
| 3. 共享接口切换 | 将 core／layout、平台共享接口及 gui／ui／控件调用方按可编译的依赖切片切换为 float64；强耦合签名与调用方同批修改，不为机械分层留下无法编译的提交 |
| 4. 完整精度链 | 核对滚动输入、惯性、滚动条绑定、虚拟内容、文档重基、命中与 Snapshot；清除共享逻辑中的过早 float32 写回，复核布局容差、NaN／Inf、约束哨兵和可逆性判断 |
| 5. 回归与性能 | 完成下面的逻辑、原生、窗口和前后基准对照；保留已修复问题的覆盖，定位精度变化造成的差异，不把所有旧断言批量改成近似比较 |
| 6. 交付与发布 | 同步 HiDPI、布局、Transform、绘制、滚动、文字、输入及 API 注释和示例；准备 v0.9.0 迁移说明；按实际验证结果更新支持范围并遵循既有发布流程 |

开发使用独立任务分支，按可独立审查的功能或层次提交。实施前同步最新 main 并
核对同期公共接口变更；不携带其他任务的未完成修改切换或合入。本计划不要求现在
重写所有现有专题中的 float32 接口示例，实际切换时统一更新，避免文档提前声称完成。

### 7.6 验收标准

**数值与逻辑：**

- 在普通坐标、负坐标、100 万／1000 万／2400 万 DIP 级位置验证布局和滚动。
  在 1000 万 DIP 起点连续增加八次 0.125 DIP，结果必须增加 1 DIP，反向输入须
  恢复起点；该二进制可精确表示的用例采用明确的独立预期，不靠宽松误差通过。
- 大文档位置减去滚动位置后保留 0.125／0.25 DIP 等局部差值，虚拟行、文字选区、
  Reveal、范围端点、滚动条及外部绑定不得重新量化。验证 Measure／Arrange、
  baseline、尺寸动画和坐标树累计，绘制、输入命中和语义边界使用同一逻辑几何。
- 检查几何相交／包含、矩阵组合与逆变换、有限值及边界条件；替身和独立数学预期
  留在所属包，原生与窗口验证遵循 [测试约定](Testing.md)。

**原生与窗口：**

- 在支持的后端覆盖 1×、1.25×、1.5×、2×、平移／等比及非均匀变换、旋转、裁剪、
  半透明颜色、文字与图片。保留像素对齐、连续绘制、跨零点及整数物理像素平移回归；
  不将不同原生字体的抗锯齿结果无条件作为跨平台金图。
- Windows、Linux 和 macOS 分别验证原生输入到绘制闭环；覆盖 Software、OpenGL
  及适用的 Direct2D。Android／iOS 核对原生事件、几何桥接、布局、滚动及绘制，
  执行现有设备或模拟器上的代表性流程。跨平台编译不代替原生运行，模拟器不替代
  真机手感、真实 HiDPI 或硬件 GPU 验收；环境阻塞和未执行项分别记录。
- 重点复核长列表、长文档、固定表头、混合按钮／图标／文字滚动、命中与选区、
  输入法候选定位、浮层锚点和拖放坐标，避免只验证简单矩形或不透明无变换画面。

**性能与交付：**

- 在相同 OS、后端、编译配置、窗口尺寸、缩放、资源规模和操作路径下做迁移前后
  对照，记录布局／绘制 CPU 时间、帧耗时分布、分配和稳定内存；虚拟内容保持相同
  活跃行数。不能把几何结构变大推断为应用总内存翻倍，也不预设 float64 算术必然更慢。
- 预先记录既有预算和测量范围；出现回归时定位数据布局、转换或缓存原因并说明取舍，
  不为通过验收直接放宽预算。不同平台的字体与 GPU 差异单独说明。
- 完成 `go test ./...`、受影响目标编译及上述专项验证。逐项记录通过、失败、跳过、
  未执行和不适用，核对自定义控件／布局／Painter、声明式状态和示例的迁移。
  对外版本说明列出 API 变化及支持能力，原始诊断和验证过程留在 PR 或仓库外产物。

### 7.7 参考与采用边界

- Qt **6.8.3** 的 [qreal](https://github.com/qt/qtbase/blob/v6.8.3/src/corelib/global/qtypes.h#L202)
  在未定义 QT_COORD_TYPE 时为 double，QPointF 使用 qreal。这是该版本默认配置的
  源码行为，不推断所有定制构建。
- Flutter **3.29.0** 的 [Rect](https://github.com/flutter/flutter/blob/3.29.0/engine/src/flutter/lib/ui/geometry.dart#L627)
  使用 double；Avalonia **11.3.9** 的 [Point](https://github.com/AvaloniaUI/Avalonia/blob/11.3.9/src/Avalonia.Base/Point.cs#L22)
  和 [Matrix](https://github.com/AvaloniaUI/Avalonia/blob/11.3.9/src/Avalonia.Base/Matrix.cs#L25)
  使用 double。这些共享几何表示说明框架层双精度具有实际先例，不代表后端原生值
  或 GPU 数据必须双精度，也不提供 GOUI 性能或画质改善的实测结论。
- GOUI 采用直接 float64 的共享几何和明确后端转换边界；保留现有三层架构、普通
  Go 数值、即时绘制及测试组织，不复制新的属性、单位类型或并行几何体系。
