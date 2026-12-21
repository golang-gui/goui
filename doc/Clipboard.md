# GOUI Clipboard 设计

剪贴板是应用级系统服务。桌面实现使用 X11 `CLIPBOARD`、Win32 clipboard 和
macOS general pasteboard。复制一次可以发布同一内容的多个表示。纯文本编辑控件
继续使用 `SetText` 和 `RequestText`。

移动端同样通过 Application 访问系统剪贴板。服务引用可以在激活前取得，准备阶段
对 GUI 服务的访问报告 `gui.ErrAppNotReady`。激活后同一引用指向原生服务，
创建失败时保留原始错误。Activity 或 Scene 重建不替换应用级服务。

| 写入内容 | Android | iOS |
|---|---|---|
| 纯文本 | 支持 | 支持 |
| 纯文本与 HTML | 支持 | 支持 |
| 仅 HTML | ErrUnsupported | 支持 |
| 私有 MIME 字节 | 支持，通过只读 content URI 共享 | 支持，映射与 macOS 相同 |

两端读取外部多项目剪贴板时都只取首项，缺失表示不会从其他项目补齐。
写入时先验证整个组合，不支持时不会只提交其中一部分。移动系统的写入方法
没有持久化回执，成功表示所有请求的表示已提交且原生调用未报告错误。
系统策略仍可能拒绝或随后清除内容。GOUI 不通过读回来确认写入。

## 数据与接口

`ClipboardData` 的零值为空。用 `SetText` 或 `SetBytes` 添加表示，用 `Text`、
`Bytes` 读取并区分格式缺失与值为空。数据类型可在 platform、gui 和 ui 各层直接使用。
数据中的切片与返回的切片均独立于调用方的输入。当前首批格式为：

- `ClipboardText`（`text/plain`）是 UTF-8 文本。
- `ClipboardHTML`（`text/html`）以 UTF-8 HTML 片段发布。框架负责原生封装和
  片段提取。片段解析、处理外部 HTML 和导入业务模型由应用负责。
- 应用私有格式使用裸 MIME 类型和有限字节，例如 `application/vnd.example.fragment`。
  自定义版本和语义由应用决定。类型名不表明数据来源，也不代表内容已校验。

```go
var data ui.ClipboardData
data.SetText(plainText)
data.SetBytes(ui.ClipboardHTML, []byte(html))
data.SetBytes(documentFormat, fragment)
err := app.Clipboard().SetData(data)
```

`SetData` 替换剪贴板，成功时发布所有表示。HTML 和私有表示先于纯文本写入，应用
提供纯文本时，接收方可主动选择它。发布前校验类型名、文本编码、格式数与总字节数。类型名使用无参数的 MIME，最长 120 字节。
空集合是无效写入，空字节或空文本可以作为已有表示写入。公共上限是 32 种格式、64 MiB
数据，各平台另受原生限制。Win32 或 AppKit 在清空后若拒绝接收数据，会返回错误。原生接口没有回滚承诺。

`RequestData(formats, callback)` 只读取指定格式。可在同一次结果中先解码私有片段，
版本不兼容时使用 HTML 或文本。格式缺失以 `ok == false` 表示。没有任何匹配时回调
空结果和 nil。读取、转换失败或检测到内容被替换时交付错误和空结果，内容变化可用
`ErrClipboardChanged` 判断。旧 X11 所有者无法证明不同转换属于同一份内容时，
只读请求顺序中首个可用格式。

platform、gui 服务是线程亲和的，受理请求在所属事件线程回调一次，允许同步完成。
ui 服务使用原有 `Sync` 调度，`RequestData` 的返回值表示调度结果，已停止时返回
`ErrAppStopped`，不回调。具体读取错误由回调交付。现有 `RequestText` 仍以
`("", nil)` 表示无文本或空文本。纯文本编辑器保持已有粘贴目标身份、选区和生命周期
检查。复制和剪切只有写入成功才可继续编辑操作。

## 原生实现

### Linux/X11

所有者复用平台隐藏窗口，响应 `TARGETS`、`MULTIPLE` 和各数据 target。文本提供
`UTF8_STRING` 与常见 MIME target，Latin-1 可表示时提供 `STRING`。HTML 和私有
字节使用 MIME target。X11 在已有事件循环中协商，无 GTK 事件循环依赖。

每次读取创建独立的请求者窗口，限制总大小并校验属性 type、format、元素数和剩余量。
优先用 `MULTIPLE` 请求同份数据的多种表示。XFixes 可用时，独立转换也能通过
所有权通知隔离数据代次，同一窗口重新取得所有权也会通知。XFixes 是可选能力。
没有 XFixes 又不能用 `MULTIPLE` 时，退回首个可用的格式。

`INCR` 双向支持大数据：发送端在收到属性删除后提交下一块，传输以零长度块结束。
已开始的发送持有本次数据，后续复制不改写它。读写状态在完成、超时、退出或对端消失
时清理。数据属性分块上限为 64 KiB，读取的整个协商和传输有五秒期限。每次发送也有
独立期限，待发送体积有界。Clipboard 与 XDND 共用请求窗口的 PropertyNotify 监听。
X11 未接入 clipboard manager 的退出交接和 `PRIMARY`，源进程退出后的内容保留取决于
外部管理器已否接管。[ICCCM](https://www.x.org/releases/current/doc/xorg-docs/icccm/icccm.html)

### Windows

文本映射 `CF_UNICODETEXT`。HTML 映射注册名称 `HTML Format`，偏移按 UTF-8
字节计算。私有格式以 `GOUI MIME <media-type>` 注册，原生块用 4 字节小端长度加原始
数据表示，排除分配器填充对零长度和尾部零字节的影响。所有原生块准备好后清空剪贴板
并逐个移交给系统。读取过程持有同一次 `OpenClipboard`，关闭后才回调。
[Windows 剪贴板格式](https://learn.microsoft.com/en-us/windows/win32/dataxchg/clipboard-formats) ·
[HTML Clipboard Format](https://learn.microsoft.com/en-us/windows/win32/dataxchg/html-clipboard-format)

### macOS

一个 `NSPasteboardItem` 发布文本、`public.html` 和私有类型。私有 MIME 映射与
拖放一致，使用 `org.golang-gui.goui.mime.` 加媒体类型 UTF-8 字节的十六进制。读取
首个含任意请求格式的项目，并在读取前后核对 pasteboard 的 `changeCount`。NativeData
复制为 Go 字节后释放原生引用。系统保留已写入的数据。
[NSPasteboard](https://developer.apple.com/documentation/appkit/nspasteboard) ·
[changeCount](https://developer.apple.com/documentation/appkit/nspasteboard/changecount)

### Android

每次操作根据当前 Activity 获取 [ClipboardManager](https://developer.android.com/reference/android/content/ClipboardManager)。
纯文本使用 `ClipData.newPlainText`，HTML 使用 `newHtmlText`，后者要求调用者提供纯文本。
GOUI 对 UTF-8 HTML 片段预检 800 KiB 上限。Binder 事务还要传输纯文本和元数据，
共享缓冲区可能使更小的写入失败。详见 [ClipData.Item](https://developer.android.com/reference/android/content/ClipData.Item)
和 [Binder 大小限制](https://developer.android.com/reference/android/os/TransactionTooLargeException)。

图片和私有数据等其他 MIME 表示以原始字节发布，可单独写入或与文本组合。
含 HTML 的组合仍须显式提供纯文本。所有表示在同一个 `ClipData.Item` 中，
文本与 HTML 直接存入字段，其他表示共用一个 `content://<应用 ID>.goui.clipboard/v1/<随机标识>`。
`ClipDescription` 列出全部格式。只读 [ContentProvider](https://developer.android.com/reference/android/content/ContentProvider)
不对外导出，由系统按 URI 授予读取权限。普通文件读取默认选择图片类中按 MIME 名称
排序的第一种，没有图片时选择其余流中按名称排序的第一种。支持按 MIME 查询和打开指定流。

`SetData` 在调用线程同步写入应用私有缓存，所有流准备好后才向系统提交。
大数据可能阻塞界面。每次发布流都使用独立的 128 位随机标识，读取无需启动 Activity 或 Go 应用。
快照满 24 小时后停止提供，后续写入流时清理过期项并按发布时间淘汰旧项，
最多保留 64 份、共 128 MiB 的已发布流数据。系统也可能提前清理缓存、撤销授权或清空剪贴板。
这些限制独立于单次操作的 64 MiB 上限。

每次读取最多调用一次 `getPrimaryClip`。即使 ClipDescription 只声明 HTML，
也检查同一 Item 中已有的文本。只请求文本或 HTML 时不打开 URI，不将 URI、Intent
转换成字符串。系统因焦点或隐私策略返回 null 时按内容缺失处理，原生异常作为错误交付。

显式请求其他格式时只处理首项的 `content` URI。除本应用的剪贴板 Provider 外，
须确认系统授予了 URI 读取权限。工作线程通过
[ContentResolver](https://developer.android.com/reference/android/content/ContentResolver)
的 `getType` 和 `getStreamTypes` 协商格式，按实际偏移和声明长度读取指定流。
进程最多同时执行四个读取任务，超出时返回 `ErrUnavailable`。流读取期限为五秒，
超时返回 `ErrClipboardTimeout` 并尝试取消。外部 Provider 未响应取消时仍占用任务名额。
事件循环退出时未完成的请求返回 `ErrUnavailable`，结果均在 UI 线程交付一次。
读取前后可观察到的 [时间戳](https://developer.android.com/reference/android/content/ClipDescription#getTimestamp())
变化会导致 `ErrClipboardChanged`。时间戳不可用或相同的并发替换可能无法检测。

Android 13 起系统通常显示复制预览，框架不重复提示。应用不应使用普通复制发布机密内容。

### iOS

在 UIKit 主线程使用 [UIPasteboard.general](https://developer.apple.com/documentation/uikit/uipasteboard)。
纯文本使用 `string`，多格式通过 `setItems:options:` 一次发布一个字典。
文本用 NSString，HTML 和私有字节用 NSData。读取只请求首项中的目标表示，
不会枚举并加载全部内容。读取前后对比 [changeCount](https://developer.apple.com/documentation/uikit/uipasteboard/changecount)，
检测到变化时丢弃结果。UIKit 可能在事件循环结束时才更新计数，因此无法保证发现所有并发替换。

iOS 16 起跨应用的程序化读取可能触发系统授权。应用应在用户主动请求时读取。
系统未提供内容且没有明确错误时按缺失处理。编辑器优先使用系统编辑菜单的标准
Paste 命令，详见[文本编辑](DesignTextEditing.md)。系统授权行为见
[Apple WWDC22](https://developer.apple.com/videos/play/wwdc2022/10096/)。

## 验证与范围

[GUI 窗口用例](../tests/window/gui/clipboard/main.go) 与
[UI 窗口用例](../tests/window/ui/clipboard/main.go) 可分别启动。各自通过本层的
公开 API 验证文本、HTML 和私有字节往返。窗口逐项展示实际读回的文本、HTML 源码、
私有字节的十六进制表示，以及纯文本覆盖后的格式缺失。

`tests/window/platform/clipboard` 支持纯文本和分进程多格式读写。X11 的独立所有者
验证旧 target、错误属性、超时、循环退出和同一所有者重新复制。真实剪贴板验证使用
可丢弃的 X11 会话、Windows 隔离会话或对全部 pasteboard 项和格式进行备份与恢复。
逻辑测试和目标编译不能替代跨进程交互。待补普通文本、HTML 与私有 MIME 的跨应用编辑和
MarkDoc 富文本接入，核对读写结果与资源归属。

原生图片和文件列表互通将在同一接口上扩展。位图与 PNG、文件管理器与路径列表需要
各自完成原生映射、资源归属与交互验收。Android 可以按 MIME 交换已编码的图片字节，不做位图转码。
富文本控件、剪贴板变更通知和延迟渲染留待后续。

[触摸文本编辑用例](../tests/window/gui/text_touch/main.go)提供移动端写入和核对按钮，
可与长按菜单、其他应用以及只读和密码输入框一起验收。
