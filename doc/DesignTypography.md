# Typography：原生文字排版与栅格化设计

状态：以 2026-10-15 的当前接口与实现为基线，包含 `d67e89d` 的字体、删除线和
占位能力。本文维护长期设计；诊断、实施顺序、提交及具体环境的验证结果见
[TextLayout 实施记录](PlanTextLayout.md)。实现完成不等于全部平台／后端／DPI 已验收。

## 1. 职责与边界

`platform/typography` 提供字体匹配、文字 shaping、断行、排版度量、范围格式
和离屏栅格化。现有窗口平台使用各自的原生排版器，包括 Linux X11 的 Pango／Cairo、Windows
的 DirectWrite、macOS 和 iOS 的 CoreText、Android 的 AndroidText。
[GoText](DesignGoText.md) 提供独立的排版上下文，供离屏绘制或新平台直接使用。
创建 GoText 上下文不改变窗口的排版器。现有平台遇到原生初始化错误时不自动切换。
Typography 不依赖 `gui`、`ui` 或 `platform/graphics`。

Typography 不负责文档模型、Markdown／HTML 解析、编辑历史、选区状态、IME、
Widget 排布、链接交互或主题。它可以为这些能力提供排版依据，但不实现上层行为。
文字编辑使用方的职责见 [文本编辑设计](DesignTextEditing.md)。

公共模型表达跨后端需要的概念，不直接暴露 Pango 属性、CoreText attributed
string 或 DirectWrite COM 对象。原生能力通过既有 libs／frameworks／sdk 绑定接入，
具体资源与适配留在后端，不在 GUI 或 Painter 中补偿排版后端错误。

接口定义见 [Context／字体](../platform/typography/context.go)、
[TextLayout／度量](../platform/typography/layout.go) 和
[TextBitmap](../platform/typography/bitmap.go)。源码注释中的前置条件也是契约的一部分。

### 1.1 TextLayout 的定位与接口完整性

TextLayout 对调用方提供的一段固定 UTF-8 文本进行排版，允许修改布局约束和
格式，提供度量与绘制结果，并管理自身排版资源。

当前接口已覆盖这一定位的主要能力，职责边界基本成立：

| 职责 | 已有接口能力 |
| --- | --- |
| 输入与约束 | 固定文本、基础格式、布局尺寸 |
| 排版控制 | 字体、换行、水平对齐、Tab、范围格式、占位度量 |
| 排版结果 | 实际占用尺寸、显示行与 Cluster 几何 |
| 绘制 | Rasterize，以及 Painter 对布局的使用 |
| 资源管理 | 显式销毁、变化与销毁通知、线程亲和契约 |

这是接口职责完整性的判断，不代表全部契约和平台组合均已验证。没有字距或自定义
行距，不妨碍它作为基础排版接口使用；不以补齐原生引擎的功能清单作为完善标准。

### 1.2 文本规模与上层拆分

调用方负责文本拆分、可见范围调度、段落组织和布局缓存预算。按段落维护多个
TextLayout 符合这一边界；拆分必须保留所需排版上下文，不能按任意字节数切开文本。
文档模型、选区和编辑历史继续由上层管理。

单个布局的工作量仍需单独评估。MeasureMetrics 导出整个布局的行和 Cluster 度量，
Rasterize 接受显式像素区域；Painter 仅光栅化可见区域，避免完整超长位图。
这不约束完整段落 shaping 的工作量，见 [区域光栅化](DesignTextRasterization.md)。
超长文本的范围选择、测量值缓存、可视区布局及分步调度由上层承担，见
[片段测量与布局](DesignIncrementalTextLayout.md)。TextLayout 保持同步排版契约，
不加入视口、页缓存、帧预算或重排任务接口。
应明确相关操作的成本、约束和失败行为，分别测量 shaping、度量导出、上层几何
构建与栅格化；不能仅凭可见段落布局或源文本缓存预算承诺大文本延迟和原生内存上限。

### 1.3 接口演进原则

保留当前接口骨架，优先兑现已有契约，再按明确需求评估扩展：

- 核对已有公共语义在各后端的实现，包括 Begin／End 的 RTL 对齐、范围 setter
  的输入校验和失败语义。当前限制及待复核项见第 11 节，不把它们当作已修正问题。
- 明确布局约束、实际占用与字形墨迹外伸的关系，验证斜体、重音等内容的栅格覆盖
  和绘制位置；先检查现有表示是否足够，再决定是否需要新增边界或位图定位接口。
- SetPlaceholder 继续表达参与排版的纯度量，不管理实际 Widget。已有占位能自然
  满足的需求优先复用；不因此把 TextLayout 扩展为富文本文档引擎，也不将占位
  等同于所有显示行的行高或行距控制。
- 新增字距、行高等能力前，说明真实使用场景、现有接口难以正确或低成本实现的
  原因，以及三端原生依赖和维护成本。仅因原生引擎或其他框架提供同名能力，不足以
  构成扩展依据；影响排版的能力须同时覆盖度量、绘制、缓存失效和验证契约。

## 2. 对象与所有权

### 2.1 Context

`Context` 是创建布局的原生设施，不是绘制上下文或布局集合管理器：

```go
type Context interface {
    Name() string
    AddFont(fontFile string) error
    SetFontFallback(families ...string) error
    NewTextLayout(text string, format TextFormat, width, height float32) (TextLayout, error)
    Destroy()
}
```

- `Name` 返回诊断用后端名称，不用于应用策略分支。
- 调用方拥有创建成功的 TextLayout；销毁 Context 不隐式销毁布局。
- 必须先销毁全部所属布局，再调用一次 `Context.Destroy`。
- Context 销毁后不再调用任何方法。

### 2.2 TextLayout

TextLayout 表示固定文本在可变布局盒子内的排版结果：

- `Text()` 返回创建时的 UTF-8 文本；生命周期内不修改内容。
- 编辑内容时由使用方创建新布局；上层可以按段落维护多个布局，不要求全文共用一个。
- 布局尺寸、段落对齐、换行方式、范围格式和占位度量可以修改。
- 每个布局独立持有可变原生排版状态和私有 `textPainter`。
- `Destroy` 幂等；销毁后除再次调用 Destroy 外，不再调用其他方法。

Context 与 TextLayout 均线程亲和，不支持并发调用。同一 Context 创建的布局不能
因为各自拥有 textPainter 就在不同线程同时操作；不同布局的隔离保证是：在所属
线程交错测量、改格式、栅格化时，不污染彼此状态。信号句柄的同步机制不放宽这一约束。

### 2.3 资源分层

| 所有者 | 持有的资源 | 不承担的职责 |
| --- | --- | --- |
| Context | 字体设施、原生 factory、字体集合或注册记录 | 不兜底销毁布局，不共享可变 textPainter |
| TextLayout | 原生布局、范围格式、占位度量、私有临时栅格工作区 | 不管理 Widget，不持有 Painter 图片 |
| Rasterize 调用方 | 返回的 TextBitmap 像素及复用缓冲区 | 不借用布局内部 surface |
| graphics Painter | 自身使用的文字 Image 与缓存订阅 | 不成为排版对象的所有者 |

布局销毁时先通知使用方清理关联缓存，再释放私有栅格资源和原生排版资源。
原生资源使用其规定的引用计数、释放函数与线程，不以 Go GC 代替原生生命周期。

## 3. 格式、约束与坐标

`TextFormat` 保存基础字体、基础颜色、换行方式和水平对齐。
`Format()` 返回创建时的基础格式及当前段落对齐／换行设置，不汇总后续范围格式，
也不是对当前文本每个位置有效样式的查询接口。

### 3.1 单位

| 数据 | 单位与原点 |
| --- | --- |
| FontInfo.Size | pt，1/72 英寸；不是布局宽高或物理像素 |
| NewTextLayout／SetSize／Size | 布局局部逻辑单位；GUI 使用时为 DIP |
| TextLine／TextCluster 的几何 | 布局局部逻辑单位，左上原点，Y 向下 |
| TextLine.Baseline | 相对布局顶部的基线 Y 坐标，不是相对行顶部的距离 |
| PlaceholderMetrics.Baseline | 相对占位顶部向下的基线距离 |
| Rasterize 的 scale | 每逻辑单位对应的物理像素数 |
| TextBitmap.Width／Height／Stride | 物理像素宽高及每行字节数 |

字号在后端边界转换为原生要求：Pango 使用 point 字体描述，DirectWrite 使用
pt 到 DIP 的转换，CoreText 使用其 point 字号。不能把桌面缩放乘入 FontInfo，
或用不同默认字体的截图差异判断换算错误。

### 3.2 布局盒子与实际占用

- `Size()` 返回请求的最大布局尺寸；`MeasureSize()` 返回当前文本实际占用尺寸。
- `SetSize` 可以重排已有文本，不必为每次窗口大小变化创建新布局。
- 尺寸约束不等同于墨迹边界；粗体、斜体及某些字形可能外伸。
- 不提供统一省略号、最大行数或自定义行距能力，不由上层猜测这些能力已随约束存在。

换行枚举：`WrapNone` 不自动断行，`WrapChar` 允许按字符断行，`WrapWordChar`
优先词边界，无法容纳时允许字符边界。零值为 WrapNone；实际合法断点由排版后端决定。

### 3.3 文字方向与水平对齐

段落基方向参与双向重排、塑形、光标定位与选择。`TextCluster.Direction` 表示
交互单元的文字方向。`TextAlignment` 决定行在布局框内的水平位置，起止边由
布局朝向决定。当前 GOUI 的布局朝向固定为 LTR，系统语言和段落首个强方向
字符都不会翻转布局框。将来如引入 RTL 布局，起止边由该布局显式提供。

| 对齐方式 | 当前 LTR 布局下的行位置 |
| --- | --- |
| `TextAlignBegin`（零值） | 靠左 |
| `TextAlignEnd` | 靠右 |
| `TextAlignCenter` | 居中 |
| `TextAlignFill` | 扩展可两端对齐的行，末行及无法扩展的行按 Begin 放置 |

例如语言菜单的阿拉伯文和中文标题在同一列靠左排列，阿拉伯文字形仍从右向左
排列。切换对齐只移动行及其相关几何，保留行内的双向顺序。控件无需根据脚本
选择对齐方式。这个区分也见于 Android 的
[VIEW_START 与 TEXT_START](https://developer.android.com/reference/android/view/View#TEXT_ALIGNMENT_VIEW_START)
以及 Avalonia 11.3.0 的
[Start 与 DetectFromContent](https://github.com/AvaloniaUI/Avalonia/blob/11.3.0/src/Avalonia.Base/Media/TextFormatting/TextLineImpl.cs)。

- GoText 独立计算视觉顺序和行偏移。Pango 保留
  [自动段落方向](https://docs.gtk.org/Pango/method.Layout.set_auto_dir.html)，
  按布局框修正原生左右对齐的偏移，换行和不换行均适用。`WrapNone` 保持原生宽度
  为 -1。行、交互单元、墨迹裁剪、绘制和删除线共享同一偏移。
- DirectWrite 沿用默认 LTR 阅读方向下的 leading／trailing。CoreText 使用
  left／right，Fill 保留原生断行和字间调整，将靠右的短行放回布局起始边。
  若行原点改变，按度量中的原点绘制已有 CTLine，保留原生基线及行内顺序。
  AndroidText 按段落基方向选择 normal／opposite，详见
  [Android Typography](DesignAndroidTypography.md#当前实现)。

## 4. 字体请求与注册

### 4.1 FontInfo

```go
type FontInfo struct {
    Family   string
    Fallback string
    Size     float32
    Weight   FontWeight
    Width    FontWidth
    Style    FontStyle
}

type FontWeight uint16
type FontWidth uint8
type FontStyle uint8
```

| 字段 | 有效值 | 零值 |
| --- | --- | --- |
| Family | 平台字体族名称 | 平台默认字体 |
| Fallback | 单一字体族名或 FontFallbacks 返回值 | 无局部回退 |
| Size | 有限正数，单位 pt | 12 pt |
| Weight | FontWeight，100～900，允许中间值 | Regular（400） |
| Width | FontWidth，1～9 | Normal（5） |
| Style | FontStyleNormal／Italic／Oblique | Normal |

Weight 提供 Thin、ExtraLight、Light、Regular、Medium、Semibold、Bold、ExtraBold、
Black 常量；Width 从 UltraCondensed 到 UltraExpanded，表示字体宽度等级，不是缩放比例。

FontInfo 是匹配请求。缺少所请求 face 时允许原生最接近匹配或 fallback，不保证所有
平台都存在相同字体。属性映射集中在后端；例如 CoreText weight trait 不是直接使用
公共权重 700。不在 Painter 或 GUI 中通过加粗描边、倾斜矩阵模拟字体样式；这也不表示
禁止原生引擎自身的字体匹配策略。

### 4.2 字体集合与布局快照

`Context.AddFont(path)` 只在当前 Context 内增加文件中的字体族，包含 TTC 中的各个
face。同名私有字体族优先于系统族。文件加载顺序不定义回退顺序。重复注册同一路径
幂等，调用方在字体使用期间须保持文件可读且内容不变。注册失败保留原集合。

`NewTextLayout` 捕获当前私有字体集合和 Context 回退列表。之后的 AddFont 和
SetFontFallback 只影响新建布局。旧布局即使 SetSize、SetTextFont 或重新栅格化也沿用
原快照。Context 不追踪布局或自动触发控件重排，应用宜在首次排版前配置字体。
系统字体的安装、更新和原生缓存仍由平台管理。按原有规则先销毁布局，再销毁 Context。

### 4.3 有序字体回退

```go
if err := ctx.SetFontFallback("MiSans", "Noto Sans Symbols"); err != nil {
    return err
}
font := typography.FontInfo{
    Family: "Inter",
    Fallback: typography.FontFallbacks("Noto Sans SC", "MiSans"),
    Size: 14,
}
```

先请求主字体（空值为平台默认主字体），随后依次考虑局部列表、Context 列表、系统回退。
示例顺序为 Inter、Noto Sans SC、MiSans、Noto Sans Symbols、系统。合并时忽略重复名称
的后续出现，跳过不可用的候选。原生排版引擎仍负责复杂文字、组合序列、变体选择符、
Emoji 和缺字处理。候选顺序表示字体偏好，不拆分字素或逐码点自行绘制。

`FontInfo.Fallback` 可以直接赋单个族名。多个族名用 `FontFallbacks(...string)` 生成，
内部以 NUL 分隔，保持 FontInfo 可按值比较。单项须为非空、无 NUL 的 UTF-8 字符串。
不解析 CSS、引号或逗号。非法单项使辅助函数 panic。直接传入非法请求时，
NewTextLayout 返回错误，SetTextFont 在修改前 panic。SetTextFont 完整替换范围内的
字体请求，包括局部列表，不继承基础格式或上一次设置。空列表保留 Context 和系统回退。

`SetFontFallback` 接收独立族名，整体替换，传零个参数可清除。非法配置返回错误，
不改变当前状态。局部回退与全局回退都不递归展开。私有字体注册不禁用系统回退。

地区字形选择与应用翻译语言 `mlang.Language()` 相互独立。切换翻译语言不会
重建字体集合或改变已有布局的匹配规则。
Pango 在创建 Context 时读取进程语言环境，通过
[PangoContext](https://docs.gtk.org/Pango/method.Context.set_language.html)
向原生字体匹配和塑形传递语言。韩语环境下的汉字还会在应用回退列表之后尝试韩文字面。
其他原生排版器沿用系统默认行为。语言偏好不改变段落方向，也不负责识别文本语种。
没有明确地区或缺少相应字体时，不能保证共享汉字使用某个指定地区的字形。

### 4.4 后端映射

- GoText 通过 fontscan 解析主字体和有序列表，私有族使用集合内别名。新布局捕获创建时
  的字体集合和全局列表。`gotext.NewIsolatedContext()` 使用中立语言、内嵌与应用字体。
  `gotext.NewSystemContext(lang)` 还会尝试加载系统字体。`lang` 接受 BCP 47 标签，
  空字符串使用创建时的进程语言环境，`"und"` 表示无地区偏好。
  组合 Emoji 可按字素尝试回退。双向排版、两端对齐和彩色字体的支持范围见
  [GoText 排版与光栅化](DesignGoText.md#3-排版与光栅化分工)。
- Pango 使用独立的 Fontconfig 配置与 FontMap。字体变更后发布新映射。通用主字体
  先解析成具体族，再用原生 FontDescription 表达列表，范围使用同一构造过程。私有字体
  通过 Fontconfig 扫描规则增加内部别名。Pango 无法直接表达含逗号的系统族名，此类
  系统候选跳过，含逗号的私有族名仍可通过别名匹配。
- DirectWrite 通过 [FontSet](https://learn.microsoft.com/en-us/windows/win32/directwrite/custom-font-sets-win10)
  和 [AddMapping](https://learn.microsoft.com/en-us/windows/win32/api/dwrite_2/nf-dwrite_2-idwritefontfallbackbuilder-addmapping)
  表达回退。对局部列表使用真实字面的私有族别名，以便同一布局中的相同主字体使用
  不同列表。仅虚构不存在的族名会改变空行度量。别名不进入公共格式。
- CoreText 从文件 URL 获取私有描述符，创建字体时使用
  [Cascade List](https://developer.apple.com/documentation/coretext/kctfontcascadelistattribute)，
  不向进程注册字体。
- Android 将候选族组成原生 Typeface，保留系统兜底与 StaticLayout 范围排版。
  限制见 [Android Typography](DesignAndroidTypography.md)。

## 5. 范围格式

范围统一使用原文本的 UTF-8 字节偏移，`start` 和 `start+length` 必须是合法 rune
边界，长度为正。后端负责转换 UTF-16 索引，调用者不需要理解 surrogate pair。

支持 `SetTextFont`、`SetTextColor`、`SetUnderline`、`SetStrikethrough`。
后续设置可以覆盖已有范围，不构建公开 span 树或隐式样式继承。

### 5.1 完整字体替换

`SetTextFont` 完整替换指定范围的字体请求，零字段使用默认值，不保留该范围上一次
设置的属性。只想改一个字段时，使用方应保留完整请求：

```go
font := layout.Format().Font
font.Weight = typography.FontWeightBold
layout.SetTextFont(start, length, font)
```

这段示例以基础格式为起点；若 span 已有独立字体，上层应修改自己保存的 span 字体，
不能用 Format 反查范围样式。恢复普通字体也通过再次完整设置完成。

### 5.2 颜色与装饰线

颜色使用标准 Go `color.Color`，`TextColor == nil` 使用 `DefaultTextColor()`，当前为
黑色；Typography 不跟随系统亮暗或主题色，GUI 应传入自身解析后的颜色。
`color.Color.RGBA()` 与输出文字位图均按预乘约定处理；原生需要非预乘分量时只在
后端边界转换。详见 [绘制颜色契约](DesignGraphicsColor.md#文字颜色)。

下划线保留原生单线布尔能力。删除线的设计契约为：

- 依据实际字体 run 的度量和基线，而不是字形墨迹或整行矩形的中点。
- 混合字号／字体可以有不同位置和厚度，颜色与透明度跟随对应文字范围。
- 开关只改变像素，不改变文本、测量、换行或 Cluster。
- 保留分数逻辑坐标与抗锯齿，不强制三端逐像素一致。

Windows／macOS 保留原生绘制。Pango 文字仍由原生引擎绘制，但删除线由 Typography
根据已 shaping 的 run、字体度量、advance、范围与颜色绘制；不重复绘制原生删除线，
不重新 shape 子字符串，也不通过修改无关属性强迫分段。

该选择针对 Pango 1.50.6 的相邻删除线合并行为，参考
[pango-renderer.c](https://github.com/GNOME/pango/blob/1.50.6/pango/pango-renderer.c#L284)。
下划线不因此改成同一套自绘策略，也不扩展波浪线、双线等装饰样式。

## 6. TextLine、Cluster 与基线

`MeasureMetrics` 返回行与文本交互 Cluster，作为上层光标、命中、选区和视觉导航的
几何依据；不增加另一套文字索引，也不在 Typography 内部保存编辑器光标。

- TextLine 包含原文本范围、行矩形、布局局部基线和本行的 Clusters。
- TextCluster 包含原文本范围、矩形、LineIndex 和已解析的 Direction。
- Cluster 可能包含多个 Unicode code point、UTF-8 字节或定位字形，不等同于单 rune。
- Start／Length 使用逻辑文本顺序；视觉几何及 Direction 保留原生双向排版结果。
- 上层默认以 Cluster 为最小交互单元，内部不提供独立光标停靠点；不能按字节
  比例推算位置，也不能以字形 ink bounds 替代逻辑交互范围。
- 修改约束、字体或占位后应重新获取度量，不继续依赖旧的几何信息。

### 6.1 最小交互单元原则（2026-11-04）

Cluster 是当前布局中默认光标移动、命中与选择的最小单元，不是绝对不可修改的
存储实体，也不强制等同于某个引擎的 shaping cluster 或单个 glyph。以 Unicode
字素边界和原生排版能力为依据，允许后端在复杂文字、连字等处有少量粒度差异。
同一后端、同一份布局的文字范围、光标、选区与画面必须自洽。

- UTF-8 索引合法，不能切入编码或 UTF-16 代理对；正常组合字符、受保护的 emoji
  序列等内部不能产生独立停靠点。不能因字体连字而把普通整词强制变成一个单位。
- 默认按边界进行用户交互，不表示文本模型禁止程序按合法文字范围修改内容。
  逻辑/视觉导航、删除命令、选区状态仍由 GUI 决定，Typography 不保存编辑状态。
- 零宽内容不能从文字范围中消失；可保留零宽单元，或由明确的原生交互划分归入
  邻近单元。空行与换行分隔符沿用既有行/段落契约，不伪造有宽度的可见字符。
- Line/Run/Cluster 是可用的内部组织；Run 的字体或样式边界不必是交互边界。
  组合字符跨样式范围仍须保持交互完整，不为了层级而新增公共 Run API。
- 逻辑文字顺序与视觉顺序分开，保留 RTL 方向及边界亲和性；一个文字偏移可能
  有两个视觉位置。现有 GUI Geometry/Position 负责解释这些布局事实。

不要求逐单元复制 HarfBuzz 输出，也不以跨后端 Cluster 数量完全相同作为验收。
此前注释中的 shaping cluster 是过窄的描述；现有后端行为尚须按此原则分别审视，
不因文字注释更新就宣称三个桌面后端已完成粒度调整。

参考：[Unicode UAX #29](https://unicode.org/reports/tr29/tr29-49.html)、
[Qt 有效光标位置](https://doc.qt.io/qt-6/qtextlayout.html#isValidCursorPosition)、
[Pango 光标属性](https://docs.gtk.org/Pango/struct.LogAttr.html)。这些均区分用户交互
边界与字形形成；GOUI 保留小的值模型，先验证原生事实能否满足现有几何。

## 7. 行内占位

```go
type PlaceholderMetrics struct {
    Width    float32
    Height   float32
    Baseline float32
}

// TextLayout 的方法。
SetPlaceholder(start int, metrics *PlaceholderMetrics)
```

这里只为已有的 U+FFFC 对象替换字符设置排版空间，不插入或替换文本，不创建、接收、
持有或绘制实际对象。因此公共名称是 Placeholder，而不是 InlineObject。

- start 必须指向 U+FFFC 的 UTF-8 起始位置。
- 三个度量均为有限逻辑单位；Width 非负，Height 为正，Baseline 在 `[0, Height]` 内。
- 布局复制 metrics；调用方可以随后修改或释放自身度量存储。
- `nil` 清除占位设置，恢复该字符的原生排版，不删除字符。
- 占位形成不可拆分 Cluster，参与换行、行高、基线与双向文字排版。
- MeasureMetrics 返回其排版矩形，上层通过 Start 关联实际内容；Rasterize 不绘制
  占位内容、替代字形或调试框。

| 后端 | 排版机制 | 保存的关联数据 |
| --- | --- | --- |
| Pango | AttrShape，空 ink 矩形与指定 logical 矩形 | 原生复制的 shape 度量 |
| DirectWrite | IDWriteInlineObject，提供度量和换行条件，Draw 为空 | C 堆纯数值 COM 对象，原生引用计数释放 |
| CoreText | CTRunDelegate，提供 ascent／descent／width | C 堆纯数值 refCon，由 delegate deallocate 释放 |

原生 `dwrite.SetInlineObject`／`InlineObjectMetrics` 继续保持原名，不反向决定 GOUI
公共命名。参考 [Pango AttrShape](https://docs.gtk.org/Pango/type_func.AttrShape.new.html)、
[DirectWrite InlineObject](https://learn.microsoft.com/en-us/windows/win32/api/dwrite/nn-dwrite-idwriteinlineobject)、
[CoreText RunDelegate](https://developer.apple.com/documentation/coretext/ctrundelegatecallbacks?language=objc)。
Flutter 的 [PlaceholderDimensions](https://api.flutter.dev/flutter/painting/PlaceholderDimensions-class.html)
也区分排版占位与实际 Widget；这里只采用职责区分，不引入其 Span 模型。

未来 RichTextView 可测量子控件、写入占位度量、按结果安排子控件，再走普通控件树
绘制与事件分发；Typography 不接收 Widget、图片或 GUI 绘制回调。

## 8. 栅格化与绘制缓存

`Rasterize(scale float32, region image.Rectangle, buf []byte) (TextBitmap, error)`
将既有布局的指定像素区域输出为调用方拥有的 CPU 位图。scale 有限且大于零；
输出严格对应 region，负坐标有效，空区域返回空位图、nil。非空区域中的空白透明，
后端不收紧范围，不增加 Origin。尺寸/存储限制与完整契约见
[区域光栅化](DesignTextRasterization.md)。

- TextBitmap 保存 Width、Height、Stride、Pixels，并实现标准 `image.Image`。
- 像素为 8-bit 预乘 RGBA；按 Stride 逐行访问，不假设原生 surface 的格式或存储方向。
- 传入 buf 容量足够时，返回 Pixels 可以与之共享存储。使用方若继续复用该 buf，
  必须自行保留仍需使用的旧结果；Context／TextLayout 不保留返回 slice。
- 后端可复用布局私有 surface／bitmap，但必须将本次结果复制到调用方像素存储。
  连续使用不同倍率不得累计 transform，也不得污染其他布局的结果。
- TextLayout 不缓存某个 scale 的最终 TextBitmap，不持有 graphics.Image、公开
  revision 或通用 AssociatedData 注册表。

Painter 的位置、clip、Transform 与 HiDPI 不进入 Typography。OpenGL／Software
在绘制边界根据设备倍率及变换的最大拉伸计算有效栅格倍率，再将物理像素尺寸换回
布局逻辑尺寸绘制；先根据 Painter PixelSnap 策略解析完整布局原点，再选择区域，
不为每块重新取整。整体原点参与几何像素对齐，字形 Hinting、抗锯齿和已有排版
保持独立。Direct2D 使用同一整体原点策略，并以原生 `NO_SNAP` 避免二次基线吸附。
模式及变换范围见 [Widget Painter](DesignWidgetPainter.md)。

OpenGL／Software 的文字 Image 缓存由各 Painter 独立管理，按布局身份与有效倍率
及区域复用，并订阅布局通知。Direct2D 对 GoText 使用相同的区域缓存，直接绘制
原生 DirectWrite layout。DirectWrite 的 Rasterize 仍可供离屏输出或其他 Painter 使用。缓存容量、淘汰及绘制路径的详细设计见
[绘制缓存设计](DesignPaint.md#31-textlayout-光栅能力与-painter-图片缓存核心收益)。

## 9. 通知、失效与错误

### 9.1 信号与失效

使用方通过 `ConnectChanged(func())` 和 `ConnectDestroy(func())` 订阅通知，拥有并
管理返回的 `signal.Handle`，不为同一变化另设回调 setter。

- Changed 同步在布局所属线程触发，发生于修改方法返回前；无变化的设置不必通知。
- 字体、约束、段落行为和占位变化可能使度量与像素失效；颜色和装饰线只使像素失效。
  当前 Changed 不区分二者，不增加公开 dirty flags 或 revision。
- Destroy 通知只发送一次，在布局标记销毁后、原生资源释放前触发；用于释放外部
  关联缓存。回调不能重新调用布局方法。
- 缓存使用方必须处理布局销毁、Painter 销毁和连接解除，不以清空所有信号掩盖重入
  或访问已销毁对象的问题。

通知实现见 [layout 生命周期 helper](../platform/typography/internal/lifecycle/lifecycle.go)，
Painter 的订阅与缓存管理见 [ImageCache](../platform/graphics/internal/textbitmap/cache.go)。

### 9.2 错误契约

- 原生设施创建、AddFont 注册失败、NewTextLayout 无效基础字体请求及 Rasterize
  失败通过 error 返回，由调用方决定兜底或反馈。
- SetTextFont 的无效字体请求／范围，以及 SetPlaceholder 的无效位置／度量属于
  调用前置条件错误，panic；不以错误输入换取隐含“设置到结尾”等扩展语义。
- 其他范围 setter 同样要求有效非空 UTF-8 范围，但当前历史实现的无效输入处理
  不完全一致，不承诺这些方法都以相同方式 panic 或返回。
- 不支持的方法与参数不通过新增日志、默认错误弹窗或上层坐标补偿伪装成功。

跨层反馈原则见 [错误约定](Design.md#错误反馈规则)。

## 10. 后端实现中的资源安全

具体实现见 [Pango](../platform/typography/pango/context_linux.go)、
[DirectWrite](../platform/typography/directwrite/context_windows.go)、
[CoreText](../platform/typography/coretext/context_darwin.go)。

- Pango 每个布局持有独立 PangoContext／PangoLayout、Cairo context 和 image surface；
  共享字体映射不能变成共享可变排版／栅格状态。
- DirectWrite 的 factory 在 Context 中共享，IDWriteTextLayout 与离屏 WIC bitmap／
  D2D render target 属于布局。新增原生回调后，输出地址必须在 Go→C→Go 栈增长
  期间稳定；仅对相关查询输出固定内存，不机械替换全部整数／句柄绑定。
- CoreText 每个布局持有 attributed string、CTFrame、CGBitmapContext 与像素工作区。
  CFArray／CFDictionary 必须使用正确 callbacks 保留成员；导出结构体地址与导出
  指针变量的值不能混淆，也不能靠字体代码额外 retain 掩盖绑定错误。

CoreFoundation 集合成员管理依据
[Apple 集合创建说明](https://developer.apple.com/library/archive/documentation/CoreFoundation/Conceptual/CFCollections/Articles/creating.html)。
具体 Const 值／地址输出的修复过程留在实施记录，不作为另一套 Typography API。

## 11. 测试要求与当前差异

测试组织遵循 [Testing](Testing.md)。无需桌面的原生排版／离屏测试留在包内；真实
窗口、显示连接、桌面合成、输入法或 GPU 呈现另行验收，不为每项排版测试创建窗口。

必要覆盖包括：

- 实际字体匹配、Regular／Bold／Italic、完整范围替换、默认值、无效请求与布局隔离。
- 字体注册失败／重复、多 face 文件、旧布局引用和失败后的资源可用性。
- UTF-8／UTF-16、emoji／组合字符、空行／纯空白、末尾换行、RTL 与宽度往返。
- 混合字号删除线的实际字体度量、范围颜色／alpha、开关前后度量不变。
- 占位矩形／基线、相邻占位不合并、换行、更新／清除、零宽及资源重复释放回归。
- 预乘 RGBA、1x／2x／分数栅格倍率、连续变换、调用方缓冲复用和多布局隔离。
- CF／COM／Pango 属性 ABI、成员保留和原生回调期间的存储稳定性。

像素断言使用有依据的采样和容差；字体实际匹配不能仅比较两张可能都使用 fallback
的图片。字体夹具在原生注册使用期间保持有效，不用跨平台统一金图掩盖字体差异。

当前应明确区分的限制与待复核项：

- 对齐验收应分别检查布局边、行内视觉顺序、交互单元和绘制位置。覆盖 RTL、
  混排、空行、换行、超宽行和分数宽度。各后端的取整精度与溢出行为可能不同。
- 原生段落基方向、font fallback、hinting 和抗锯齿允许差异；尾部中性字符不强制
  服从另一后端的方向策略。
- 墨迹外伸边界、不同系统 DPI 和硬件 GPU 仍需独立验证；不由本文补出 InkBounds
  或位图 Origin API，也不把当前排版矩形当作完整墨迹边界承诺。
- 所有范围 setter 的无效输入防护尚未统一；这与合法输入下的格式语义分开记录。

具体通过／失败／跳过、平台版本、既有 Linux arm64 构建限制和未执行场景见
[实施与验收记录](PlanTextLayout.md)，不得用本文的设计要求替代测试结果。

## 12. 后续能力边界

当前不提供行距自定义、上／下标、OpenType features、竖排、复杂文字背景、富文本
文档模型或 RichTextView。它们是按真实应用需求评估的后续方向，不是本文隐含承诺。

布局私有工作区的内存优化不能恢复共享可变 textPainter；Measure／Rasterize 的
性能结论必须来自同环境、后端与规模的对照。未来方向见
[Roadmap](Roadmap.md#布局与文字)，待验收项见 [原生排版](#原生排版待验收)，不重新扩张本轮切片。

## 13. 可配置 Tab 间隔（2026-10-16）

TextFormat.TabWidth 与 TextLayout.SetTabWidth 使用 DIP；0 恢复后端默认。
正值必须有限且不超过 1048575，以保留两个 Pango-unit 站点的 int32 表示范围。
NewTextLayout 遇到非法值返回 error，setter 遇到非法值 panic；有效改变发 Changed，度量与 raster 缓存均失效。
Format 返回当前间隔；文本与 UTF-8 range 不改写，Tab 保持原生 cluster。

Pango 原生绑定只公开 TabArrayNew / SetTab / Free 与 Layout.SetTabs；创建两个左对齐站点的策略与临时资源所有权在 typography/pango。布局拷贝数组后释放临时资源；DirectWrite 在布局对象设置 repeating interval，
并保存原生默认值供 0 恢复；CoreText 同时清空显式 TabStops 并设置 DefaultTabInterval，
0 则使用未覆盖的默认段落样式。资源所有权沿用既有 native layout。

Pango / DirectWrite / CoreText 的 TestTabWidth 已分别在 Linux / Windows / macOS 实际执行，验证重复站点、连续 Tab、通知、恢复默认、颜色后的 Tab 坐标及非法创建参数。环境、全仓结果与既有失败见 [通用文本扩展验收](PlanSourceViewExtensions.md)；RTL / 折行 / 跨屏仍待专项验收。

[Pango Layout.set_tabs](https://docs.gtk.org/Pango/method.Layout.set_tabs.html) 明确数组会被复制。重复站点采用两个末尾站点的间距，依据 [Pango 1.50.6 的 get_tab_pos 源码](https://github.com/GNOME/pango/blob/1.50.6/pango/pango-layout.c) 及本机该版本实测；未引入需要更高版本的对齐类型。


## 14. 完整前景覆盖的记录回收（2026-10-16 工作副本）

长寿命 TextLayout 可反复进行范围着色。DirectWrite 后端在 SetTextColor 完整覆盖文本时，
丢弃已经被覆盖的全部旧颜色范围，再保存本次范围；部分范围仍遵循既有覆盖/绘制顺序。
这保持外部颜色语义及 UTF-8→UTF-16 转换，避免完整重着色永久累积无效记录。
不由调用方按后端定期重建布局来补偿资源增长，也不新增 API。

`TestFullColorReplacementDropsObsoleteRanges` 在 Windows 10 19045 / Go 1.24.0 原生执行：
修复前第二轮已有 4 条颜色记录而失败；修复后 1000 轮保持完整前景与局部覆盖的 2 条，
同时检查多字节源范围转换。DirectWrite 所属包全仓测试通过；本机 GOUI 全仓测试通过。
本修正不承诺任意局部更新序列都已合并为最小区间，原生内部 shaping/raster 工作仍由后端决定。


### RTL cluster 起点

Pango 的 LayoutIter 在 RTL cluster 上定位到最后一个字符，不能将 GetIndex
直接当作逻辑范围起点。范围起点从当前 GlyphString.log_clusters 的视觉次序
取得，矩形仍由原生迭代器导出。依据为 Pango 1.50.6
[update_cluster](https://github.com/GNOME/pango/blob/1.50.6/pango/pango-layout.c#L6984)。
这对带组合字／连字的 RTL 控制文本同样适用，不能仅按 UTF-8 rune 对齐修补。

### DirectWrite 逐簇查询的调用边界

簇坐标仍由 `IDWriteTextLayout.HitTestTextPosition` 给出，不自行累加宽度推算 RTL
坐标。SDK 包保留原方法签名，将热路径的通用参数封送替换为既有 `CallRaw` 调用；
两个 FLOAT 与 DWRITE_HIT_TEST_METRICS 输出放在同一个调用内工作区，并在整个原生
调用期间 Pin，防止懒排版触发 inline object 回调、增长 Go 栈后使输出地址失效。
返回时复制普通值，Unpin；不共享可变工作区或缓存来自不同布局的原生结果。

依据 [Microsoft 的原生参数契约](https://learn.microsoft.com/en-us/windows/win32/api/dwrite/nf-dwrite-idwritetextlayout-hittesttextposition)，
UTF-16 位置、BOOL leading/trailing 侧、输出结构和 HRESULT 保持原义。Windows 10
19045／amd64 上逐位置、逐 leading/trailing 与原封送路径比较，全部坐标、metrics
及 HRESULT 完全一致；覆盖折行、换行、Tab、复杂脚本、组合字、emoji 与双向控制。
后端原生 inline object 栈增长测试继续通过。

五组、每组 100000 次同布局查询，中位数约 964 ns → 521 ns，分配 135 B/4 次 →
96 B/2 次。这只是查询边界的基准；真实输入、删除、宽高变化另作桌面验收。

### DirectWrite 自有光栅目标的颜色效果

同一个 TextLayout 的相邻 Rasterize 区域共用其私有 WIC target。颜色未变时，
不为每块重新 SetDrawingEffect；原生 layout 已持有对应效果，DrawTextLayout
继续使用这些范围颜色。该状态只属于当前 TextLayout 的自有 textPainter，
不跨布局、Context 或外部 graphics target 共享，也不新增 API。

SetTextColor 使状态失效；自有 target 重建、光栅绘制失败或调用公开 Draw 使用
外部 target 后，下一次 Rasterize 重新应用全部当前范围。只记录自有目标是否
有效，不保存外部 target 指针，不延长其生命周期。范围 brush 的本次创建引用
仍在 Draw 返回时 Release，原生 layout 的效果引用在覆盖或销毁时释放。

依据 Microsoft 的 [SetDrawingEffect](https://learn.microsoft.com/en-us/windows/win32/api/dwrite/nf-dwrite-idwritetextlayout-setdrawingeffect)
及 [Direct2D / DirectWrite 绘制说明](https://learn.microsoft.com/en-us/windows/win32/direct2d/direct2d-and-directwrite)：
范围效果可使用 D2D brush，重复绘制已有 layout 可复用原生工作。重复设置相同
效果为何在该系统触发额外内部工作属于推断，实测证明的是跳过重复设置可减少
光栅耗时，而非原生具体失效算法。

Windows 10 19045、Software 光栅、1x/2x，缓存命中、区域原点变化、target 扩容、
target 销毁重建、外部 target 交替及重着色，均与独立新建原生 layout 逐像素比较
预乘 RGBA；另检查普通文字确实出现预期前景色。含 CJK、组合字、emoji、双向
文本，所属包全套及 race 通过。预热后 139264 byte、1000 DIP 宽的 1000×256
区域，五组每组 30 次，中位数 38.089 → 4.951 ms；18 次分配相对旧行为 25 次。
这只是已排版区域的重复光栅化，初次整段排版及实际编辑须另作桌面验证。

### CoreText 度量导出的临时存储

CoreText 显式使用 `kCTTypesetterOptionAllowUnboundedLayout = kCFBooleanTrue`
创建 typesetter，再创建 framesetter，避免系统默认对长输入省略 Unicode 分析。
这保证直接创建的 TextLayout 保留换行和双向文字语义，不承诺无界输入的耗时；
GUI 的 ParagraphLayout 仍负责限制交互路径中每次提交的文本窗口。
原生 Y 坐标翻转在 float64 中相减，最后才转换为局部 DIP float32，避免高文本
布局的首行位置随整段高度发生变化。参考
[Apple 的 framesetter 契约](https://developer.apple.com/documentation/coretext/ctframesettercreatewithattributedstring(_:))。

CoreText 继续一次排版完整输入，逐 run 读取原生 glyph positions、advances 和 string
indices。自动换行可能产生数千个短 run；`MeasureMetrics` 在一次调用内复用这三种
临时数组的容量，以及逐行清空的簇索引表，不再逐 run／逐行重新分配。
工作区归当前调用所有，峰值由本次最大的 run／行决定，返回时释放；不保存在 Context
或 TextLayout，不与其他对象共享，也不让返回的普通坐标切片引用临时工作区。

此优化不改变字体回退、原生换行、字形合并、双向文本或占位符坐标；不是分段排版、
事件循环调度或跨输入缓存。原生复制接口采用调用方提供的缓冲区，长度为当前 run 的
glyph count；见 Apple 的 [CTRunGetPositions](https://developer.apple.com/documentation/coretext/ctrungetpositions(_:_:_:))、
[CTRunGetAdvances](https://developer.apple.com/documentation/coretext/ctrungetadvances(_:_:_:))。
macOS 15.7.7／arm64 上与此前逐 run 分配的原生导出逐字段比较，并在同一进程中
测量耗时和分配；端到端桌面输入验收单列，不能用内部基准替代。

### Pango 度量遍历的工作量

逻辑尺寸及 TextLine/TextCluster 导出只请求 native logical extents，原生绑定保留
ink/logical 两个可空输出指针，调用方可按实际需要传 nil。光栅化仍按既有绘制契约
处理全部可见像素，不把逻辑矩形误作 glyph ink 裁剪范围。

MeasureMetrics 保持独立的行/cluster 迭代器，按 run 的 log_clusters 遍历视觉
cluster 序列；只在 run 边界重新查询所属行和 run。每个 cluster 的矩形仍调用
原生 GetClusterExtents，保留 font fallback、run offset、RTL、组合字及占位度量。
不复制 line iterator 去遍历 cluster，不按字形宽度估算坐标，不为该优化引入缓存、
视区或帧调度。依据与同环境对照见 [排版记录](PlanIncrementalTextLayout.md)。

## 原生排版待验收

- [ ] 在桌面核对双向文本、混合 DPI、测量与命中边界的真实交互。离屏排版不能替代窗口验证。输入法另见[原生输入待验收](DesignIME.md#原生输入待验收)。
