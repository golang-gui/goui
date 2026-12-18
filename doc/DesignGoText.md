# GoText 独立文字排版设计

[GoText](../platform/typography/gotext) 用 Go 实现 [Typography](DesignTypography.md)
和[区域光栅化](DesignTextRasterization.md) 契约，可直接用于离屏绘制。
应用按需导入，现有窗口平台继续使用各自的原生排版器。

### 当前可用范围

- `gotext.NewIsolatedContext()` 创建语言中立的私有字体集合。只使用内嵌的
  Go Regular 和通过 `Context.AddFont` 注册的 TTF、OTF 或 TTC 字体。
  不读取进程语言环境，不扫描系统字体，也不读写磁盘字体索引。
  中文等超出内嵌字体覆盖范围的文字需要应用提供字体。
- `gotext.NewSystemContext(lang)` 还会尝试索引系统字体。`lang` 接受 BCP 47
  语言标签，如 `"zh-CN"`。空字符串使用创建时的进程语言，`"und"` 表示中立。
  系统索引不可用时仍可使用内嵌字体和注册字体。
- 支持水平排版、段落、换行、对齐、制表位、占位、范围格式、交互单元度量和预乘
  RGBA 区域光栅化。用 go-text 分段和塑形，结合 uniseg 字素与断行边界按行计算
  制表位和占位宽度。双向文本按行重排，交互单元保留逻辑字节顺序。
  两端对齐可扩展词间空格和无空格的中日韩文字间距。
- scanFT 光栅化原始轮廓。另支持 PNG 位图字形、COLR v0 分层字形及部分静态
  OpenType SVG。彩色 Emoji 需要字体提供相应字形和序列。支持边界见第 3 节。

### 构建与使用

GoText 使用 rasterx 和 scanFT 生成灰度遮罩，支持 `CGO_ENABLED=0`。

塑形使用 go-text 的纯 Go HarfBuzz 实现。按行对齐基线，不启用 Hinting，
无需链接系统 HarfBuzz 或 FreeType。

创建独立布局的例子如下，返回的像素在布局销毁后仍归调用方所有。

```go
func renderLabel(text, path, family string) (typography.TextBitmap, error) {
    ctx, err := gotext.NewIsolatedContext()
    if err != nil {
        return typography.TextBitmap{}, err
    }
    defer ctx.Destroy()
    if err := ctx.AddFont(path); err != nil {
        return typography.TextBitmap{}, err
    }
    format := typography.TextFormat{Font: typography.FontInfo{Family: family, Size: 12}}
    layout, err := ctx.NewTextLayout(text, format, 320, 40)
    if err != nil {
        return typography.TextBitmap{}, err
    }
    defer layout.Destroy()
    return layout.Rasterize(1, image.Rect(0, 0, 320, 40), nil)
}
```

## 1. 目标与取舍

离屏绘制可以组合 **GoText + Software + 可读的字体数据** 完成文字测量、编辑定位
和绘制。缺少原生排版器的新平台可以在自身的 `NewTypography` 中直接选择 GoText。
现有窗口平台还有各自的宿主依赖，例如 Linux X11 的 GTK 和 GLib。单独替换排版器
无法消除这些要求，因此现有平台不引入自动回退或进程级后端注册。

按以下顺序做决定，后一项不得削弱前一项。

1. **正确性**。文字、断行、光标、选区和绘制使用同一份排版结果。缺字可见，
   不丢文本。相同布局在不同裁剪区域和缩放下保持一致的逻辑几何。
2. **质量**。先保证清晰可读、笔画完整、缩放和滚动稳定。尤其检查 1× 小字号、
   混合字体基线和半透明合成。允许与系统字体渲染存在外观差异。
3. **性能**。先限定内存使用和失败行为，再按实测成本优化首次加载、重复测量、
   大段文字滚动与编辑。不能为提速省略复杂文字塑形或改变合法光标位置。

此方案不提供窗口、事件循环、输入法或完整的无头平台。无需原生排版库也不保证
程序完全静态链接。现有 Software 经文字位图工具间接引用
[含 FFI 依赖的位图工具](../platform/typography/utils/bitmap.go)，
需要静态链接的目标应单独核查最终依赖和产物。

## 2. 上下文与平台边界

[两个构造函数](../platform/typography/gotext/context.go) 都返回 `typography.Context`。
应用按字体来源选择入口。需要固定字体的导出、离屏测试可使用隔离上下文。
需要匹配宿主字体时可使用系统上下文，宿主也可将已取得的语言偏好直接传入。
字体注册和回退列表归各自的 Context 所有。销毁前应先释放它创建的布局。

系统上下文通过 [fontscan](https://github.com/go-text/typesetting/blob/8e486eb17925/fontscan/fontmap.go)
使用系统字体。索引存放在 `os.UserCacheDir()` 下的 `goui/fonts`。Android 应用
若缺少 `HOME` 和 `XDG_CACHE_HOME`，则尝试使用宿主通过 `TMPDIR` 提供的
应用私有缓存目录。无法取得绝对缓存路径时跳过系统索引。fontscan 在进程内
只初始化一次系统索引，后续系统上下文复用首次初始化结果。索引初始化失败后
不会在同一进程内重试。隔离上下文始终不使用该索引。

[Platform.NewTypography](../platform/platform.go) 在 X11、Windows、macOS 和 iOS、
Android 上分别使用 Pango、DirectWrite、CoreText 和 AndroidText。
创建独立上下文不会改变平台工厂或已有布局。平台默认应用与 Demo 无需链接 GoText。

[Software](../platform/graphics/software/painter.go) 和
[OpenGL](../platform/graphics/opengl/painter.go) 通过 `TextLayout.Rasterize`
消费文字位图。[Direct2D](../platform/graphics/direct2d/painter_windows.go)
直接绘制 DirectWrite 布局，对 GoText 使用相同的区域光栅化和图片缓存策略。

## 3. 排版与光栅化分工

`platform/typography/gotext` 实现
[Context](../platform/typography/context.go) 与
[TextLayout](../platform/typography/layout.go)。包内直接处理字体、行布局、度量和
光栅化，不导入 graphics、gui 或 ui。自由选择内部数据结构，公共接口不暴露
go-text 的 run、字形 ID 或字体提示数据。

### 字体与排版

- 使用 [go-text/typesetting 8e486eb](https://github.com/go-text/typesetting/tree/8e486eb17925)
  的 `font`、`fontscan` 和 `shaping`。选择此版本是为了读取
  [分段结果的嵌套级别](https://github.com/go-text/typesetting/blob/8e486eb17925/shaping/input.go)，
  v0.3.5 仅提供方向。按请求的族名及字重、字宽、
  字形样式匹配，优先匹配应用注册的字体，再使用可访问的系统字体，最后使用内嵌
  基础字体。内嵌字体为 x/image 的 Go Regular。系统字体扫描和可写磁盘缓存均不作为
  启动前提。基础字体覆盖有限，中文等文字需配套字体。全都缺字时显示缺字符号，
  保留源字节范围和交互位置。
- `NewSystemContext("")` 依次从 `LANGUAGE`、`LC_ALL`、`LC_CTYPE`、`LC_MESSAGES`
  和 `LANG` 获取进程语言。显式传入语言时跳过此查询。语言偏好在创建时固定，
  不随应用翻译语言改变。中立语言不指定汉字地区。
- 主字体、局部和全局回退列表优先于地区候选。Han 脚本按语言偏好尝试匹配
  简中、繁中、香港繁中、日文或韩文字面。夹在拉丁字母之间的全角或宽标点
  可能属于 Common 脚本，此时只对该标点使用地区候选，保留相邻字母的查询。
  go-text 同时使用语言信息应用字体的本地化字形替换。共享汉字不能唯一确定
  原文语言。若语言偏好与内容不符，应用仍可指定字体族和回退列表。
- Context 持有字体数据、注册记录和可复用的排版工具。按文件和 TTC face 索引识别
  字体。私有字体以只读切片提供表数据。先完整解析再发布，重复注册幂等，失败不污染原有集合。已有布局持有有效
  的字体引用，不能被另一个布局的字号、可变字体轴或临时缓冲区改写。
- 字号由 pt 转为逻辑尺寸，首期采用每英寸 96 DIP。按段落解析书写方向、脚本和
  字体，保留上下文后塑形。使用 `HarfbuzzShaper` 的字形 ID、advance 和 offset，
  按逻辑尺寸累加宽度，保留分数位置。显式处理换行符、空行、末尾空白、
  Tab、对齐、范围字体和占位。宽度参与换行，高度保存在布局约束中。
  与 Linux Pango 一样，测量时保留超出高度的行，绘制范围由请求区域决定。
- 按 [Unicode 双向算法](https://www.unicode.org/reports/tr9/) 选择段落基方向时
  跳过隔离段内的强字符。用分段的嵌套级别，在软换行处重置行尾空白方向，再逐级
  反转连续区间，按视觉顺序分配 X。这样 RTL 单词之间的数字仍从左至右排列。
  行的水平偏移按[布局框的起止边](DesignTypography.md#33-文字方向与水平对齐)
  计算。段落基方向不改变 Begin 和 End。
- `TextAlignFill` 仅调整自动折行的非末行。优先扩展行内 U+0020，行首和行尾
  空白保留自然宽度。没有可扩展空格时，在同级、从左到右的中日韩文字间使用合法
  断点。占位尺寸不变。缺少合法间隙时按布局起始边对齐。尚未实现阿拉伯文
  词内延展和复杂标点压缩，行宽和断点可能与原生实现不同。
- 保持 rune 与 UTF-8 字节边界的映射。按字素边界、塑形结果和双向视觉顺序构造
  `TextLine` 与 `TextCluster`。连字、组合符、ZWJ 序列和零宽字符需单独验证。
  禁止把 Glyph 数量当作光标停靠点数量。U+FFFC 占位独立参与度量且不绘制字形。
- 测量和栅格化读取相同的行、基线和字形位置。纯颜色、下划线和删除线变化不改变
  字形位置。单个塑形单元内的绘制样式取起点值。遵守原有线程亲和、变更通知及销毁顺序，复用 typography 的参数校验、
  生命周期与测试辅助包。

### 软换行与塑形上下文

[断行实现](../platform/typography/gotext/shape.go)先按整段确定脚本、方向层级、
字体和字形，再以字素边界作为候选断点。一个字素可以横跨不同字体，一个连字也
可以包含多个字素。按字符折行时可以在后者内部拆分，组合附标和 Emoji 字素保持完整。

- 两端都是安全断点的行直接复用段落字形。断点落在连字内部、遇到
  [HarfBuzz 的 GlyphUnsafeToBreak 标记](https://github.com/go-text/typesetting/blob/8e486eb17925/harfbuzz/glyph.go#L83-L92)
  或需要显示软连字符时，重新塑形受影响的行。试排后按实际字宽调整断点，制表位
  从新行原点计算。单个字素超宽时仍完整排入一行。
- 使用完整段落提供前后文，限制各个塑形片段的起止位置。这样相邻行之间不会
  套用成对字距，阿拉伯文在词内软换行时仍按完整单词选择连接形式。显式段落分隔
  则重新确定上下文。该处理参考了
  [Pango 1.50.6 对断点的重新测量](https://github.com/GNOME/pango/blob/1.50.6/pango/pango-layout.c#L4199-L4224)
  和 [CSS Text 对词内连接形式的说明](https://www.w3.org/TR/css-text-3/#word-break-shaping)。
- U+00AD 在普通行内不可见。仅在选用该断点时尝试绘制 U+2010，字体缺少该字形
  时改用连字符 U+002D。参考 [Qt 6.9 的软连字符宽度处理](https://github.com/qt/qtbase/blob/v6.9.0/src/gui/text/qtextlayout.cpp#L2026-L2046)，
  可见连字符的宽度参与试排，原文和交互单元继续使用 U+00AD 的字节范围。
  GoText 不自动为普通单词插入连字符。

### 整数基线和轮廓光栅化

字体匹配、字符映射、塑形和轮廓提取使用同一个 go-text 字体面。
`Rasterize` 将行基线乘以目标缩放，取整到物理像素后再加字形自身的垂直偏移。
水平方向保留分数位置和字形前进量。取整结果仅用于光栅化，行高、基线度量、
换行、命中测试和选择区域仍使用连续 DIP。

所有轮廓字体统一通过 `Face.GlyphDataOutline` 获取原始几何，不做自动笔画调整
或 CFF Hinting。scanFT 在字形局部网格生成灰度覆盖遮罩，处理负边距和斜体外伸，
最后与请求区域求交并以预乘 RGBA 合成。绘制时无需按文件路径再次加载字体。

### 后续计划：可选的 CFF1 Hinting

等待 [go-text/typesetting PR #327](https://github.com/go-text/typesetting/pull/327)
的上游处理结果，优先采用上游发布的接口。届时再评估是否需要维护 fork。
当前使用官方依赖，未引入 Hinting 包，也不读取以下拟议配置。后续另行评估在同一 TTC 的多个字面之间
共享只读 CFF 解析结果，减少同时使用不同地区字面时的重复加载。

| 拟议的 `GOUI_GOTEXT_HINTING` | 轮廓选择 |
| --- | --- |
| `auto`（默认、空值或未知值） | 小字号保留原始轮廓，大字号尝试垂直 CFF1 Hinting，初始候选分界为 18 ppem |
| `off` | 所有字号保留原始轮廓 |
| `cff` | 所有适用字号尝试垂直 CFF1 Hinting |

拟在创建 GoText Context 时读取一次。物理 ppem 由字面每 em 单位数与当前字形
的光栅化比例相乘得到，覆盖范围字号和分数缩放。无提示数据、非 CFF1 轮廓或
超出支持范围时使用原始轮廓。位图与 SVG 路径保持原样。

三种模式均保留 scanFT 和整数基线。仅调整光栅化轮廓，不改变 advance、行高、
塑形、换行、交互位置和布局缓存。与 `GOUI_PIXEL_SNAP` 分开控制，不查询动画状态。
接入前应验证 16–20 ppem 的笔画完整性、动态缩放跳变、不同字重与缩放下的墨迹
裁剪、首次光栅化开销和字体缓存隔离，并复核 FreeType 授权与分发声明。

### 彩色字形与 Emoji

- [序列选字](../platform/typography/gotext/font.go)针对变体选择符、肤色、
  零宽连接符和键帽等组合，尝试按字体偏好为整个字素找到覆盖字体。
  显式范围字体边界仍然有效。字体覆盖各组成字符只表示可以尝试塑形，最终能否
  合成为一个图案取决于字体提供的替换规则。
- [位图与分层](../platform/typography/gotext/raster.go)支持 CBDT/CBLC 与 sbix 中的
  PNG。用独立字面按目标物理字号选择位图档位，按墨迹偏移和基线定位，双线性采样。
  COLR v0 复用轮廓遮罩，使用第一套 CPAL 调色板，索引 0xffff 使用当前前景色。
  所有图层合成后统一应用文字透明度，输出预乘 RGBA。位图档位和颜色不会改变布局。
- [OpenType SVG](https://learn.microsoft.com/en-us/typography/opentype/spec/svg)
  通过 [oksvg 和 scanFT](../platform/typography/gotext/raster.go) 绘制静态子集。
  共享文档仅实例化对应的 `glyphN`，支持 `currentColor` 和默认的居中等比缩放。
  纵轴从基线向下，按变换后的填充和描边范围生成图像，保留 em 方框外的墨迹。
- 不支持完整 COLR v1、非 PNG 位图或任意 SVG 文档。无法绘制彩色图案时尽量使用
  字体轮廓。纯位图字体的不可用图案以缺字符号代替，空格保留空白。仅应加载可信
  字体。SVG 文档大小在 go-text 解压后检查，不能用该限制约束解压时的内存。

### 区域、缓存与所有权

`Rasterize(scale, region, buf)` 使用整个布局的统一像素网格。只在输出时减去
`region.Min`，不从裁剪后的文本重新塑形或逐块对齐。Painter 统一处理整体原点、
PixelSnap、Transform 和 clip。不得将逐像素取整结果反馈给测量及编辑。

计算墨迹边界和临时遮罩尺寸时检查溢出及内存上限。允许负坐标、透明空白和缓冲区
复用，复用前清零。调用结束后布局不持有返回的像素。布局销毁前同步通知 Painter
清理图片，所有布局销毁后再释放 Context 的字体和光栅资源。

Painter 先查[布局区域图片缓存](../platform/graphics/internal/textbitmap/cache.go)。
只有需要重新生成区域时，GoText 才查 [Context 字形缓存](../platform/typography/gotext/raster.go)。
两者的有效期不同。布局颜色或裁剪变化可以复用字形，布局销毁不会清空其他布局可用的
遮罩。Context 销毁时释放整个缓存。

- 缓存键包含字体实例、Glyph ID、像素类型、每字体单位的
  物理像素数，以及字形原点相对整数墨迹框的精确 X、Y 偏移。整数平移可复用，
  保留基线处理后的分数相位。若将来在同一 Context 内切换变体或 Hinting 模式，须将相应状态纳入键。
- 轮廓遮罩保存 8 位覆盖率，PNG 缓存未应用文字透明度的 RGBA。SVG 和分层合成的
  最终图案不进入该缓存。缓存不持有布局指针或调用方缓冲区。轮廓首次与重复绘制都从
  同一覆盖率合成。相对直接在扫描阶段合成，8 位中间值会带来细微的颜色舍入差异。
- 每个 Context 按最近使用顺序淘汰，两类像素共用预算，最多 2 MiB，另设 4096 项上限
  约束元数据。单项超过 64 KiB 不缓存。像素预算不包含索引、字体、临时扫描内存
  或 Painter 图片。大批互不重复的文字可能只付出建缓存和淘汰的成本，须单独测量。

## 4. 可参考的实现

| 项目与源码 | GOUI 可以借鉴的部分 |
| --- | --- |
| [Fyne v2.8.5](https://github.com/fyne-io/fyne/blob/v2.8.5/internal/painter/font.go) | go-text 塑形，复用测量和绘制结果。[go-text/render v0.2.1](https://github.com/go-text/render/blob/v0.2.1/render.go) 的 run 起点为整数，避免串接其取整后的返回值 |
| [Gio v0.10.3](https://github.com/gioui/gio/blob/v0.10.3/text/gotext.go) | 从 go-text 分别提取轮廓和位图，[缓存绘制结果](https://github.com/gioui/gio/blob/v0.10.3/text/shaper.go)。GOUI 保留自己的位图契约 |
| [Ebitengine v2.10.7](https://github.com/hajimehoshi/ebiten/blob/v2.10.7/text/v2/gotext.go) | 字形图像缓存区分亚像素偏移，轮廓可交给 [x/image/vector](https://github.com/hajimehoshi/ebiten/blob/v2.10.7/text/v2/gotextseg.go) |
| [Cogent Core v0.5.64](https://github.com/cogentcore/core/blob/v0.5.64/text/shaped/shapers/shapedgt/shaper.go) | 使用自维护的 typesetting 分支，将 shaping 结果和换行区分开，适合参考重复测量策略 |
| [Qt 6.9.0 Offscreen](https://github.com/qt/qtbase/blob/v6.9.0/src/plugins/platforms/offscreen/qoffscreenintegration.cpp) | 另一个宿主选择字体设施的例子。Qt 根据构建条件选择字体数据库，GOUI 复用平台工厂，不需要引入同等规模的抽象 |

## 5. 验证依据与回归范围

Linux amd64 离屏原型使用 Go 1.25.8、go-text v0.3.5、Go Regular、DejaVu Sans 与
Noto Sans CJK SC，向 Software 提供单行布局测试替身。对比 9、12 pt 在
1×、1.25×、1.5×、2× 下的整图和子区域。直接按子区域重新扫描轮廓时，
scanFT 与 vector 均出现边缘像素差异。改为固定字形局部网格、最后按请求裁切后，
scanFT、vector、modernc 和 dh-kam 各自的 128 次比对均与**同一实现**的整图裁切
逐像素一致。不同实现的字形外观仍有差异。因此将区域一致性作为实现前提。

新增目标或调整渲染模式时，按以下顺序验收。

1. **独立后端**。先在 platform 实现 Context、字体注册、缺字策略和布局度量。
   使用固定字体验证无系统字体、无可写缓存、注册失败及重复注册。为拉丁连字、
   CJK、阿拉伯文、混合方向、组合符、emoji、Tab 和占位逐项断言字节边界与几何。
2. **Software 正确性**。实现完整范围样式和区域光栅化，复用
   [共享契约测试](../platform/typography/internal/typographytest)。
   验证负坐标、跨块重叠区、半透明预乘、图形变换、布局隔离、缓存失效和销毁。
   同一后端的区域与整图对应像素要求完全一致。跨后端以语义、位置及可读性为准。
3. **宿主隔离**。核对默认应用的依赖。分别验证隔离上下文不受语言、系统字体和磁盘
   索引影响，系统上下文尊重显式语言和进程语言快照。覆盖索引不可用、地区选字和
   应用注册字体优先级。新增窗口宿主时再验证原生输入、编辑、光标、滚动和图片缓存。
4. **质量选择**。固定字体、字号、布局与绘制目标，先用各平台原生结果作视觉参考，
   再对同一组已定位字形比较光栅器。检查 1× 小字号、非整数缩放、深浅背景、
   笔画缺损、连写、基线和连续滚动。记录字体版本及平台差异，对 CFF1 同时验证整数和分数 ppem。
5. **性能复核**。对通过前述验证的组合，分别测量冷启动、字体解析、塑形、重新换行、
   区域绘制和缓存命中。用同一资源规模重复测量列表、长文本和编辑，比较延迟分布、
   分配、峰值内存和产物体积。将实验中的临时分配与产品实现分开统计。
