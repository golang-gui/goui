# GOUI Clipboard 设计

剪贴板是应用级系统服务。桌面实现使用 X11 `CLIPBOARD`、Win32 clipboard 和
macOS general pasteboard。复制一次可以发布同一内容的多个表示。纯文本编辑控件
继续使用 `SetText` 和 `RequestText`。

Android 通过 [ClipboardManager](https://developer.android.com/reference/android/content/ClipboardManager)
读写系统纯文本。写入只接受单一 text/plain 表示，多格式写入返回 ErrUnsupported。
读取时仅提取首个 ClipData.Item 已有的文本，不解析 URI、Intent 或其他表示。
读取受系统焦点与隐私策略限制，系统未提供主剪贴内容时按缺失处理。打开编辑菜单不会读取内容。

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
空集合是无效写入，空字节或空文本可以作为已有表示写入。每次最多 32 种格式、64 MiB
数据。Win32 或 AppKit 在清空后若拒绝接收数据，会返回错误。原生接口没有回滚承诺。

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

## 验证与范围

[GUI 窗口用例](../tests/window/gui/clipboard/main.go) 与
[UI 窗口用例](../tests/window/ui/clipboard/main.go) 可分别启动。各自通过本层的
公开 API 验证文本、HTML 和私有字节往返。窗口逐项展示实际读回的文本、HTML 源码、
私有字节的十六进制表示，以及纯文本覆盖后的格式缺失。

`tests/window/platform/clipboard` 支持纯文本和分进程多格式读写。X11 的独立所有者
验证旧 target、错误属性、超时、循环退出和同一所有者重新复制。真实剪贴板验证使用
可丢弃的 X11 会话、Windows 隔离会话或对全部 pasteboard 项和格式进行备份与恢复。
逻辑测试和目标编译不能替代跨进程交互。待补验收见 [Plan](Plan.md#文本剪贴板与拖放)。

原生图片和文件列表互通将在同一接口上扩展。位图与 PNG、文件管理器与路径列表需要
各自完成原生映射与交互验收。移动端、富文本控件、剪贴板变更通知和延迟渲染留待后续。
