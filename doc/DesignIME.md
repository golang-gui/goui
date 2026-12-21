# GOUI 输入法(IME)设计

> 快捷键接入补充：IME 优先消费原生输入；未消费的键进入 GUI 传播。GUI 快捷键或编辑
> 命令通过 KeyEvent.PreventDefault 取消剩余原生默认动作，停止 GUI 传播本身不取消文字
> 提交。Windows 主循环在 TranslateMessage 前派发普通按键；macOS input context
> 拒绝且未产生命令/文字回调时只补发一次 KeyEvent。模态目标打开时暂停 owner IME，
> 防止背景编辑器接收迟到 commit。详见 [快捷键消费边界](DesignShortcuts.md#原生默认动作与文字输入)。

> 普通窗口与移动 Surface 使用同一套输入法绑定。原生 Popover 的独立 IME 仍需单独接入。
> 定位:记"文本控件如何接输入法、平台与 gui 如何配合、命名与机制为何这样定"的设计。总哲学见 `doc/Design.md`;事件/焦点见 `doc/GuiDesign.md`;跨层约定见 `doc/DesignConventions.md`。参考 GTK/Flutter/Qt/AppKit,**吸取经验而非照搬**。

---

## 0. 现状与目标

当前文本输入由平台原生组合／提交路径提供，旧 keyEventText 的 ASCII 映射已删除。
X11 使用 XIM/XIC，Windows 使用 WM_CHAR／IMM32，macOS 使用 NSTextInputClient，
Android 使用 InputConnection，iOS 使用 UITextInput。
共享编辑核心接收 IMCommit，不从逻辑 KeyCode 猜字符。

目标:给**文本类控件**一个极小、好用的输入法接口,把各平台富且异步的文本输入协议全部吸收在 `platform` 层,**不往通用 `Widget`/`WidgetBase` 增加任何公开方法**(输入法只有文本控件才需要)。

## 1. 从别人身上学什么、避什么

| 框架 | 借鉴 | 规避 |
|---|---|---|
| **GTK** | `GtkIMContext` 对象模型:控件持有 context、连 commit/preedit、报 caret 位置——最贴 goui | `filter_keypress` 同步喂键 + 手动 `focus_in/out` 是控件负担,且同步返回值在 win32 IMM(异步)上兑现不了 |
| **Flutter** | 框架集中管 IME 生命周期,控件只声明自己是 `TextInputClient` | `TextInputConnection` 那层连接对象偏重 |
| **Qt** | commit + preedit 一起给,caret 用查询 | `inputMethodQuery` 大杂烩查询接口太杂 |
| **AppKit** | `NSTextInputClient` 能力强 | 富协议方法太多,绝不摊给每个控件作者 |

**一句话教训:平台的富/异步文本输入协议全部吸收在 `platform` 层,只给控件作者留一个极小的 commit/preedit/caret 面。** 这决定了下面的分层。

## 2. 命名

| 名字 | 层 | 含义 |
|---|---|---|
| `gui.IMContext` | gui | 控件持有的输入法上下文(GTK 血统)。**封印接口**(带未导出方法),实现是未导出的 `gui.imContext`;由 `NewIMContext()` 获取。见 §2.1 |
| `gui.IMClient` | gui | `interface{ IMContext() IMContext }`,文本控件实现它,window 靠它在聚焦时找到上下文 |
| `IMContext.SetCaretRect(geometry.Rectangle)` | gui | 报光标矩形(控件**本地坐标**)。用 `caret` 不用 GTK 的 `cursor`——goui 里 caret=文本插入点、cursor=鼠标 |
| `platform.InputMethod` | platform | 每个窗口的原生输入法。通过 `Platform.NewInputMethod(window)` 创建，随窗口销毁。 |
| `gui.InputPanel` | gui | 由 `Surface.InputPanel()` 取得的窗口级服务，管理系统输入面板的显示请求和遮挡查询。 |
| `platform.WindowInputPanel` | platform | 原生窗口的可选能力，提供显示与隐藏请求、面板状态快照。 |
| `platform.InputMethodClient` | platform | 每次焦点绑定的编辑回调和查询。编辑通过 `Apply(InputMethodResult)` 同步交付。 |

**为什么砍 `FilterKey`**:GTK 的同步 `filter_keypress` 在 x11(`Xutf8LookupString` 同步)、cocoa(`interpretKeyEvents:` 同步)上成立,但 **win32 IMM 是异步的**——`WM_IME_COMPOSITION` 在 `WM_KEYDOWN` 之后才到,控件在 keyDown 里同步问"IME 吃了这键吗"答不出来。三后端有一个撑不住,统一的同步 `FilterKey(e) bool` 就是假的。所以**不给控件喂键**,改由平台后端自判(见 §4)。

**为什么砍 `FocusIn/FocusOut`**:goui 焦点集中在 window,原生 IME 又是每窗口一个,所以由 window 按焦点自动接线(§5),控件不调任何 focus 方法。比 GTK 手动 focus_in/out 更省,也不会漏掉 blur 导致 preedit 卡死。

### 2.1 `IMContext` 是封印接口

`IMContext` 是**接口**,实现是未导出的 `imContext`,只由 `NewIMContext()` 产出。它和 `gui.Settings`/`gui.Clipboard` 那种"纯外部访问、无替换点"的公开接口不同:`IMContext` 由 `IMClient.IMContext()` **交回给 window**,有被替换的机会。所以接口带一组未导出方法(`emitCommit`/`emitPreedit`/`setSurface`)把它**封印**——和本仓库 `events.Event.isEvent()`、`ui.RootView.rootView()` 同一手法。由此得到三条边界:

| 场景 | 结果 |
|---|---|
| 凭空从零实现一个 `IMContext` | ❌ 编译期挡掉(写不出跨包的未导出 `emitCommit`)→ 强制走 `NewIMContext` |
| 嵌入真货装饰 `ConnectCommit`/`SetCaretRect` 等监听信号 | ✅ 允许(Go 嵌入接口会提升全部方法,含未导出的,故 wrapper 仍满足接口) |
| 篡改内部 `emitCommit`/`setSurface` 管线 | ❌ 挡掉(跨包同名未导出方法不覆盖提升来的 `gui.emitCommit`,框架管线不可劫持) |

应用可以包装 `ConnectCommit`、`ConnectPreedit`、`SetCaretRect` 和 `Reset`。
框架内部使用 `contextIdentity`、`emitCommit`、`emitPreedit`、`hasPreedit` 和
`setSurface(inputMethodHost)`（传入 nil 解绑）。`SetCaretRect` 在绑定时向平台转发光标矩形。
控件获得焦点后在下一帧绘制时报告位置，窗口无需从上下文读回缓存。

### 2.2 平台接口与迁移

```go
im, err := p.NewInputMethod(window)
if err != nil {
    return err
}
defer im.Destroy()
im.SetClient(&platform.InputMethodClient{Apply: apply})
```

原先传给工厂的单向 handler 改为每次焦点绑定传入的 Client，`SetClient(nil)` 解除绑定。
原先的 `SetEnabled(true)` 调用点应绑定新的 Client。每个 Client 只代表一次绑定，包含
必需的 `Apply` 回调。需要提供上下文的编辑器还实现 `State`、`Text`、`CaretRect`、
`SelectionRects` 和 `PositionAt`。窗口坐标使用客户区 DIP，所有文字位置使用 UTF-8 字节偏移。
`Apply` 的结果表示当前编辑器是否接受了操作，原生端根据编辑后的实际状态更新选区。

`Update` 表示应用侧的文本、选区或配置改变。原生输入操作可以同步触发过滤、文本变更、
焦点切换或销毁，适配层在返回后重新确认原来的绑定，避免把一次操作投递给两个编辑器。
普通桌面输入继续按各自的原生协议提交文字和预编辑，无需读取全文。
`Reset` 取消组合，`Destroy` 在销毁原生窗口前释放输入上下文。

**从 v0.8.5 迁移自定义平台后端**。移除 `InputMethodResult.RetainOnBlur`。
保留原有操作编号，新增 `platform.InputMethodSetComposingText` 表达文档内组合。
原先通过 Preedit 加 RetainOnBlur 传递文档内组合的后端，改用新操作并照常传递
Text、Anchor、Caret 和 HasSelection。普通预编辑仍用 `platform.InputMethodPreedit`。
平台客户端的 State 和 Text 回调分别返回
`(platform.InputMethodState, bool)` 和 `(string, bool)`，false 表示结果不可用。

Android 的 Java 宿主仍通过编号 1 报告非空 setComposingText，由 Go 侧 Android 适配器转换。
空串替换保持原有空 Commit 路径。iOS 的 setMarkedText 交付文档内组合，unmarkText 交付 Finish。
平台只报告操作，控件决定用户打断组合时如何处理。

## 3. 绑定、编辑与原生协议

### 3.1 焦点与操作归属

`gui.Surface` 管理焦点、模态阻塞和输入目标寿命。`TextInput` 与 `TextView` 复用
`textEditor`，只读或禁用时不提供可编辑上下文。触摸手势确认轻点后才请求键盘，
滚动经过输入框不会主动弹出键盘。再次点击已聚焦的编辑框可重新请求显示。
显示和隐藏请求统一由 `Surface.InputPanel()` 处理。编辑绑定、面板可见性和客户区
遮挡是三个独立的状态，详见 §3.4。

外接键盘的按键通过窗口分发，窗口快捷键和 Tab 导航无需编辑器绑定。iOS 在按键
引起编辑器绑定时激活原生文本响应者。Android 的输入连接转交按键时仍须验证连接有效。
布局与快捷键转换见[移动端外接键盘](DesignShortcuts.md#移动端外接键盘)。

文字服务通过绑定的 Client 编辑。Android 输入连接的
标准菜单动作使用 ID 为零的 `EditMenuEvent`，由当前编辑器处理。已有原生编辑菜单
继续使用非零会话 ID。普通自定义控件可以继续通过 `NewIMContext` 的 Commit、Preedit
信号接收文字。完整的周边文本和选区适配由内置编辑器提供。

### 3.2 组合、文本范围与撤销

输入法读取的逻辑文本包含当前视图的预编辑投影。共享 Model、声明式文本值和其他视图
只看到已提交内容。选区保留方向，组合区间有独立起止点；无组合时两个端点均为 -1。
预编辑内部的选区相对于本次文本。原生 UTF-16 与编辑器 UTF-8 的换算由移动后端完成，
按块缓存长度，普通尾部输入复用前缀计数，外部修改使索引失效。密码编辑器不向原生
周边文本查询返回明文。

- `Preedit` 提供普通预编辑，空串取消投影。`SetComposingText` 更新文档内组合文字，
  `Mark` 标记已经存在的范围并保留原来的选区。两类组合均先写入当前视图的投影。
- `Commit` 用最终文字替换当前组合或选区。`Finish` 结束组合并保留当前文字。
  内容未变时只解除标记。实际替换时保留组合前的选区方向用于撤销，即使标记范围与原选区不同。
  `Cancel` 和显式 Reset 恢复原内容与选区，不写入历史。
- `Select` 与 `Replace` 使用投影文本的绝对范围。`DeleteSurrounding` 删除选区及
  组合区域外的文字，两侧删除合为同一个撤销项。编辑仍通过文本过滤和历史机制。
- 单行编辑器的完成操作在组合成功结束后触发 Submit，多行编辑器允许换行。
  内置编辑器直接报告本次提交结果。Commit 信号可以触发独立的应用修改，模型版本变化
  无法单独证明本次编辑成功。拒绝输入时不能继续恢复旧选区或发出依赖本次操作的 Submit。
  若过滤器改变了文字，保留实际编辑结果的光标，不能套用原组合的字节位置。

[Android InputConnection](https://developer.android.com/reference/android/view/inputmethod/InputConnection)
和 [UIKit UITextInput](https://developer.apple.com/documentation/uikit/uitextinput) 均可标记文档内组合。
[Flutter 3.32.0 对组合范围的说明](https://github.com/flutter/flutter/blob/3.32.0/packages/flutter/lib/src/services/text_input.dart#L976-L996)
同时列举英文预测及多阶段拼音输入。GOUI 不根据语言或字符内容猜测二者。
若输入法在正常换焦前未提交候选或取消组合，内置编辑器可能保留尚未转换的拉丁文字。

### 3.3 移动后端

Android 的 GOUIView 在已有 SurfaceView 上创建
[InputConnection](https://developer.android.com/reference/android/view/inputmethod/InputConnection)。
同一编辑绑定允许多个连接。系统可能放弃新建的连接并继续使用先前的连接，因此创建
连接不会撤销其他连接。关闭只影响该连接，重置、切换编辑器或更换宿主会使旧绑定
的全部连接失效。视图弱引用连接，避免系统未回调关闭时长期保留连接。
连接按需查询状态、周边文字和选区，各自管理批量编辑和订阅。选区与光标通知按视图
合并，提取文本按订阅令牌更新。UTF-16 和码点删除使用不同的计数单位。
提取文本只提供不超过 16384 个 UTF-16 单元的非密码文档，不支持全屏提取编辑模式。

iOS 使用窗口内独立的透明 [UITextInput](https://developer.apple.com/documentation/uikit/uitextinput)
响应者承接 marked text、文本范围、选区、光标几何及命中查询。文本绘制、手柄和历史
归 GOUI 管理。原生位置附有绑定代次；编辑菜单只在需要时临时取得响应者资格。
明文输入和密码输入采用不同的原生输入属性。当前编辑器提供可见文本的选区矩形，
不提供富文本属性和段落书写方向编辑。

### 3.4 输入面板

应用在 GUI 线程通过 `Surface.InputPanel()` 获取同一宿主的面板服务。原先对
`IMContext.Show()` 和 `IMContext.Hide()` 的调用迁移到这个服务。平台实现从
`InputMethod` 迁移到可选的 `WindowInputPanel`，不支持的窗口无需实现。

```go
panel := surface.InputPanel()
refresh := func() {
    state, err := panel.State()
    if err != nil {
        return
    }
    report(state.Visibility, state.Insets, state.OccludedRects)
}
handle := panel.ConnectChanged(refresh)
refresh()
return handle.Disconnect
```

- `Show()` 为当前有效的编辑绑定请求显示系统面板。没有编辑目标时返回
  `platform.ErrUnavailable`。`Hide()` 请求收起面板，保持 GUI 焦点和编辑绑定。
  iOS 收起时需要原生文本响应者放弃第一响应者资格。
- 请求成功只表示系统接收了请求。外接键盘、系统设置等都可能影响实际显示。
  `State()` 返回最近一次完成的原生观察。窗口收到 `events.InputPanelEvent` 后
  通过 `ConnectChanged` 通知观察者重新查询，包括可用性变化。通知不承诺逐帧交付。
- 当前桌面后端返回 `platform.ErrUnsupported`。宿主销毁、移动宿主暂时断开或
  尚未取得有效观察时返回 `platform.ErrUnavailable`。观察失败时不能沿用旧窗口的几何。

`InputPanelState` 的几何使用窗口客户区局部 DIP。原生系统已调整客户区的部分
不重复计入。面板事件请求下一帧布局。GUI 将面板边缘遮挡与系统安全区域合并，
统一由 [ContentBox](DesignContentBox.md) 的 `InsetEdges` 选择退让的边。
显示和隐藏面板不会主动切换编辑焦点。

| 字段 | 读取方式 |
|---|---|
| `Visibility` | `InputPanelUnknown`、`InputPanelHidden` 或 `InputPanelVisible`。未知表示有观察结果，但不能判定是否显示。 |
| `Insets` | 面板在客户区各边造成的剩余遮挡。浮动面板或已完全避让的窗口可为零。 |
| `OccludedRects` | 裁到客户区内的遮挡矩形。调用者拥有返回的切片。`nil` 表示范围未知，非 nil 的空切片表示观察到客户区无遮挡。 |

Android 11 起使用 [WindowInsets](https://developer.android.com/reference/android/view/WindowInsets)
的 `isVisible(Type.ime())` 和 `getInsets(Type.ime())`。Android 15 起优先读取
`getBoundingRects`。没有矩形时可由已知边缘构造遮挡带。Android 10 只能从超过
稳定系统栏的底部 inset 推断停靠键盘，否则报告未知。窗口像素先根据 SurfaceView
的位置和尺寸裁剪，再换算为 DIP。旋转和切换键盘期间可能观察到系统的中间状态。

iOS 15 起读取当前内容视图的
[UIKeyboardLayoutGuide](https://developer.apple.com/documentation/uikit/uikeyboardlayoutguide)，
跟踪浮动键盘。窗口布局及键盘显示、隐藏、位置变化通知触发重新观察。仅全宽触底的
遮挡计入底边。iOS 17 起关闭参考线的底部安全区占位，早期版本排除收起时的安全区。
参考线只提供与当前视图相关的范围，无法恢复分离键盘中间的空隙。

### 3.5 编辑位置显露和焦点切换

推荐将表单放入 `ContentBox(ScrollView(form))`。可用区域变化时，ContentBox 仍按
`InsetEdges` 调整正文。是否滚动到编辑目标由这次变化的原因和原有可见性决定。

| 场景 | 祖先 ScrollView 的行为 |
|---|---|
| 面板出现、移动或改变大小，或客户区缩小 | 对比布局前后的光标可见性。仅当原本可见的光标被遮挡且面板可见时，尝试恢复可见性。 |
| 面板可见时聚焦另一个可编辑控件、再次轻点当前控件 | 检查新的编辑目标，必要时显露。Tab 导航沿用原有焦点策略。 |
| 用户输入、删除、粘贴、撤销、重做、移动光标或修改预编辑内容 | 对有效变化请求显露，允许用户从浏览位置返回编辑位置。 |
| 程序更新文本、替换或共享模型、设置选区 | 不发起面板显露。编辑器自身的文档定位和滚动锚定仍按原有规则执行。 |
| 输入法重复报告选区或标记现有文本范围 | 不因状态同步发起显露。Android `setComposingRegion` 可能在恢复输入连接时标记已有文字。 |
| 长按扩选或拖动光标、选区手柄 | 编辑器跟随被拖动的端点。面板仍参与可用区域计算，暂停常规面板显露。拖动期间拒绝输入法对已有文字发起的非空范围标记，避免中断手势。松手后恢复接受标记。 |
| 面板收起 | 恢复正文空间，仅按新的滚动范围约束已有偏移。 |

GUI 在面板或尺寸通知时使用上次布局的可见区域、祖先裁剪和浮动遮挡判断光标
是否可见。在布局完成、绘制开始前合并处理本帧请求。主动编辑优先于被动保持可见性。
显露请求只属于当前输入绑定。窗口失焦、隐藏、绑定替换或用户主动滚动会使旧请求失效。
应用在输入过滤器或编辑回调里指定的新滚动位置优先，详见
[滚动请求顺序](DesignScrollLayout.md#显式偏移与延后定位的顺序)。

从内向外逐层使用最新的控件坐标。单行输入框能放下时显示完整控件，多行或超大
输入框优先显示当前光标及可容纳的触摸手柄。已知局部遮挡时尝试向上、下、左或右
移动最短的可达距离。没有足够的滚动范围时无法保证显露，GUI 不移动整个窗口或
扩展文档。未取得有效的旧光标几何时，面板变化本身不会强行定位。

同一宿主内切换可编辑控件时，直接替换输入绑定。旧客户端失效后不能再提交到
新控件。Android 在同一 SurfaceView 上更新连接。iOS 让新的文本响应者先接管
输入，再移除旧视图。密码和普通编辑器各自保留独立的输入配置，系统可能更换
键盘或调整高度。只读控件不提供编辑绑定，单行提交和多行换行沿用原有语义。

### 3.6 自定义控件的面板显露

`gui.InputPanelTarget` 是独立的可选控件能力。未实现时使用整个控件的分配矩形。
`InputPanelAnchor()` 只读上次布局的局部插入区域，不能为了面板通知强制排版。
`InputPanelRevealRect(viewport)` 接收当前祖先视口在控件局部 DIP 下的可用尺寸，
并返回应该显露的矩形。几何不可用或正在拖动手柄时返回 false。宿主逐层重新查询，
编辑器无需操作祖先 ScrollView。

用户编辑开始前调用 `reveal := gui.PrepareInputPanelReveal(widget)`，同步编辑成功后调用
`reveal()`。应用回调中的主动滚动、新的显露意图、换绑或面板消失都会使先前请求失效。
程序赋值与后台重排不应主动请求面板显露。

## 4. 键盘流:平台自判"透传 vs 消费"

没有 `FilterKey`,方向键/Ctrl+A 这类怎么走?**由原生 IME 自己判定,后端按结果分流**——这比 goui 自写启发式更对,因为拼音/五笔/日文/韩文各自消费的键都不同,只有原生 IME 知道自己的键位。

x11 上具体两步(接在现有处理 `KeyPress` 的地方):

```
XFilterEvent(event) → True  : IME 消费了(组合中、选候选、编辑 preedit)→ 不发 KeyEvent
                    → False : Xutf8LookupString(xic) → 出字符 → InputMethodClient.Apply(Commit)
                                                      → 出 keysym → KeyEvent(key+修饰)
```

- **Ctrl+A**:非组合 → 不消费 → `KeyEvent(KeyA, Ctrl)` → 控件现有 KeyEventController 处理。
- 输入法用于选择候选的方向键由原生端消费。只有放行到 GUI 且由编辑器实际处理的导航，
  才需要在移动光标前结束组合。普通预编辑取消，文档内组合先完成。原生 Select 可在组合期间调整选区。
- 导航用 Tab 和 Shift+Tab 交给快捷键与既有焦点分发。文档内组合在实际失焦时完成，
  只剩一个焦点候选时不提前提交。TextView 消费的 Tab 先完成文档内组合，再插入制表符。
- 放行到编辑器的 Escape 取消组合。程序化 SetText 和 SetSelection 保持各自的操作契约，
  不因赋值隐式提交输入。

win32(IMM 组合消息 vs 普通 `WM_KEYDOWN`)、cocoa(`interpretKeyEvents:` 消费 vs `doCommandBySelector:` 透传)是同一逻辑的不同外壳。

**IME 关闭时**(聚焦非文本控件如 Button):不走 IME,键照旧发 `KeyEvent`,Space/Enter 正常激活按钮。

## 5. 焦点转移(窗口内控件间)

Surface 管理原生输入法。每次焦点绑定有自己的客户端，普通换焦不重建窗口级输入法。
同一控件刷新相同底层上下文时保留绑定和组合。切换目标时重置旧绑定，再为可编辑的新目标设置客户端。
清空焦点、切换为只读或进入模态阻塞时撤销原生绑定。恢复输入时只接受有效客户端的请求。

TextInput 和 TextView 在正常逻辑失焦、窗口暂时失活或点击重新定位时，取消普通预编辑，
完成文档内组合。控件在旧目标上完成文字，不依赖原生 Reset 回送提交。
窗口失活本身保留逻辑焦点及绑定，避免将系统授权等短暂失活当成编辑目标移交。
禁用、进入模态阻塞或显式取消时不提交临时文字。基础 IMClient 仍自行管理预编辑显示及失焦策略。

### 5.1 跨宿主：原生 Popover IME（未实现）

当前模态 Popover 经 owner 转发按键，但打开时暂停 owner 原生 IME，避免背景
编辑器接收迟到 commit。Popover 的逻辑焦点和 CommitText 已实现，后者提交
已确认文本，不等于原生 preedit、候选窗和 caret 定位支持。

原生 IME 委托是后续规划，集中记录于 [未来路线](Roadmap.md#future-popover-ime)。
旧草案按 p.position 加偏移、估计只需几十行修改的实现配方不再作为开发依据：
当前 Position 是 anchor-local 的请求值，实际工作区退避、主体／阴影偏移和嵌套锚点
必须使用实际表面几何；还须复核 owner/modal 路由、迟到提交与销毁重入。
不为这项缺口恢复 GUI 模拟字符或给所有 Widget 增加 IME 方法。

## 6. 第三方控件开发者的使用面

**`WidgetBase` 零污染。** 文本控件通过"自己 New 一个 IMContext + 实现 `IMClient`"opt-in,普通控件作者无感。接输入法就这几步:

```go
type TextInput struct {
    gui.WidgetBase
    im      gui.IMContext
    text    string
    preedit string
}

func NewTextInput() *TextInput {
    t := &TextInput{im: gui.NewIMContext()}
    t.im.ConnectCommit(t.onCommit)     // IMCommit 携带文字及原生提交来源
    t.im.ConnectPreedit(t.onPreedit)   // 内联组合串,不进 Text()
    // key controller 只处理"残余键":方向/退格/回车……
    ...
    return t
}

// 框架侧唯一约定:实现 IMClient,让 window 在聚焦时找到上下文。仅文本控件实现。
func (t *TextInput) IMContext() gui.IMContext { return t.im }

func (t *TextInput) onCommit(c gui.IMCommit)       { t.insertAtCaret(c.Text); t.clearPreedit() }
func (t *TextInput) onPreedit(s string, caret int) { t.setPreedit(s, caret); t.im.SetCaretRect(t.caretRect()) }
```

面就这么大:`NewIMContext` / `ConnectCommit` / `ConnectPreedit` / `SetCaretRect` / `Reset` + 实现 `IMClient`。**没有 FilterKey、没有 FocusIn/Out。**

`ConnectCommit(func(IMCommit))` 的值参数包含 `Text string` 和 `Composed bool`。
`Composed` 仅表示原生 API 已确认这是组合/文字服务的提交，即使此前没有 preedit；
false 表示普通字符或来源不可辨别，不承诺排除组合。Windows 的 `GCS_RESULTSTR`
和 `WM_IME_CHAR`、XIM 的 `XLookupChars` 或服务端 `keycode=0` 的提交、macOS
已有 marked text 时的 `insertText` 会携带该事实。普通文字不能根据 ASCII/CJK
内容分类。信号使用值参数，不借用可被重入覆盖的上下文状态，也不另设提交信号。
IMContext 不管理撤销；TextInput/TextView 将组合提交作为独立撤销步骤，并继续
识别 preedit-end 后才收到 commit 的原生顺序。上述最小示例未展示历史管理。

X11 的普通字符查询结果在提交前报告一次可消费的 KeyDown；只有该次默认动作未被
取消，且查询所属上下文仍有效时，才发送 Commit。XIM 明确的组合提交继续直接发送，
不按字符串是否可打印、是否包含 ASCII 或中文决定它是否属于快捷键。Reset、
启用状态变化或原生上下文失效会作废本次待提交结果，避免回调切换焦点后的文字泄漏。
具体边界及验证入口见 [快捷键默认动作](DesignShortcuts.md#原生默认动作与文字输入)。

## 7. caret 单位与坐标

- **单位:字节。** 与排版层同一索引空间(x11 走 Pango,用 UTF-8 字节索引)。已提交文本 caret 与 preedit 内 caret 都是字节偏移;渲染 `display = text[:caret] + preedit + text[caret:]`,可见光标落 `caret + preeditCaret` 字节处,提交/组合/命中测试共用一套索引。
- **坐标:控件本地。** 控件把本地 caret rect 交 `IMContext.SetCaretRect`;window 转发时加聚焦控件的窗口偏移(window 已知 focusedWidget 及其 `windowRect()`),得窗口坐标再给 `platform.InputMethod.SetCaretRect`。控件不碰坐标换算。

## 8. 平台后端与落地路径

x11 先行(dev 平台);其余后端同契约后补。

1. 平台通过 `Platform.NewInputMethod(window)` 创建输入法，用 `SetClient` 绑定编辑目标。无此能力的后端返回 `ErrUnsupported`。
2. **x11(XIM/XIC)**:`platform` 层 `setlocale(LC_CTYPE,"")` + `XSetLocaleModifiers("")` + `XOpenIM`(每 display 一个);`window` 建 `XCreateIC`;事件循环先 `XFilterEvent`;`KeyPress` 用 `Xutf8LookupString` → Commit/Key 分流;`SetClient`→`XSetICFocus`/`XUnsetICFocus`;`Reset`→`Xutf8ResetIC`;`SetCaretRect`→`XNSpotLocation`(经 `XVaCreateNestedList`+`XSetICValues`)。非 `XIMPreeditPosition` 样式的 spot 是 Xlib/输入法扩展，不是 XIM 通用保证；绑定返回属性是否被接受，平台不补偿被拒绝的坐标，具体限制见 §9。
3. **gui**:`IMContext` + `IMClient` + `gui.Window` 路由(焦点绑定、事件转投、caret 换算)。
 4. **gui.TextInput**:接 IMContext、渲染 preedit。~~`keyEventText` 暂留作过渡回退~~——**已全局移除**(三平台 commit 路径齐备后,见 §9):文字只经 `InputMethodCommit` 进入,物理按键不再猜测字符(键盘布局、死键、AltGr、IME 均无法从键码推导)。
 5. **win32(IMM32)——已实现**(交叉编译验证,未在真机 runtime 测):`WM_IME_COMPOSITION` 的 `GCS_RESULTSTR`→Commit、`GCS_COMPSTR`+`GCS_CURSORPOS`→Composition(内联 preedit);`WM_IME_STARTCOMPOSITION` 返回 0 抑制默认组合窗;`ImmSetCompositionWindow`/`ImmSetCandidateWindow`→caret;`ImmAssociateContext`→enable/disable;`ImmNotifyIME(CPS_CANCEL)`→reset。**解耦**:组合键靠 `WM_KEYDOWN==VK_PROCESSKEY` 抑制;直接 ASCII 走 `WM_CHAR`/`WM_IME_CHAR`→Commit(UTF-16 代理对组装、重复计数、控制字符交还按键路径),`WM_IME_COMPOSITION` 已消费的 `GCS_RESULTSTR` 不再交给 `DefWindowProc` 合成第二条字符路径。
6. **cocoa(NSTextInputClient)——已实现**(交叉编译验证,待 Mac runtime 测):靠 `cgo.NewCallback`(goexlib/cgo 新增,支持 struct/float 入参返回)把协议方法写成普通 Go 函数;`class.AddMethod` + `AddProtocol` 注册到内容视图;`keyDown`→`interpretKeyEvents:`,文本→Commit、组合→内联 Preedit、命令键→`doCommandBySelector:` 重发 KeyEvent。候选定位坐标转换待现场调(§9)。

### Linux IME 传输的取舍(为何 XIM 先行、不接 GTK)

- **不接 GTK**:`GtkIMContext` 不是可复用的输入法库,离不开 GTK 的类型系统与事件循环;"用 GTK 实现"实质=嵌入 GTK,与 goui 是独立工具包冲突。
- **XIM 先行**:goui 的 xlib 绑定已是 `goexlib/cgo` dlopen 真 libX11,加 `XOpenIM`/`XCreateIC`/`Xutf8LookupString`/`XFilterEvent` 只是同套绑定再多几个函数,不引新依赖、不破 `CGO_ENABLED=0`。而"兼容多种输入法框架"XIM 天然解决:`XMODIFIERS=@im=fcitx/ibus` + `XSetLocaleModifiers("")`,XIM 自动连用户配的 IME(fcitx5/ibus 都出 XIM 桥),goui 不用知道是哪家。
- **D-Bus(ibus/fcitx 原生协议)= 后续升级,非现在**:保真度更高、无 XIM callback 别扭;代价是 ibus 和 fcitx 协议不同要各写一遍 + 引 `godbus`(纯 Go)+ 仍需 XIM 兜底其他 IME。它藏在**同一个 `platform.InputMethod` 契约**后面,以后换/加是 platform 内部的事,gui/ui 一行不动——这正是这层抽象的意义。

## 程序化已确认文本提交（2026-10-10）

Window / Popover 提供 `CommitText(text string) error`，面向当前有效逻辑焦点的
IMClient，通过现有 IMContext Commit 信号进入编辑行为；不调用编辑器 SetText，
不模拟原生按键，不假造 Composed 来源。UTF-8 校验、无输入目标、禁用/只读、
模态输入归属及已知非空 preedit 的拒绝规则见 [DevAutomation](DesignDevAutomation.md)。
IMContext 仅记录已知 preedit 状态，先更新状态再通知；不替代平台 IME 的组合算法。
此能力不等于下面仍未实现的原生 Popover IME 委托；候选窗与原生 caret 定位仍待实现。

## 9. 未做 / 首版限制(明确记账,勿当已覆盖)

- **Popover 原生 IME 未实现**：普通按键转发和 CommitText 不代替预编辑／候选窗。后续范围及实施前复核项见 [未来路线](Roadmap.md#future-popover-ime)，不沿用旧签名和工作量估算。
- **x11 已接入样式协商和内联预编辑**：查询 XIM 支持列表，优先
  `XIMPreeditCallbacks` + StatusNothing/None，再回退 root-style/none。
  start/done/draw/caret 回调按字符索引维护每个 XIC 的预编辑缓冲，输出时转换成
  UTF-8 字节 caret；不把组合写入共享文本模型。原生回调只复制数据，离开原生
  filter/lookup 调用后才发给 GUI，Reset/Destroy 清理尚未发送的数据。
  Fcitx 4 默认不公布 callback 样式，不能替用户打开输入法配置。root-style 的
  相邻普通输入/组合撤销与重做已通过真实 Fcitx 验证，依赖提交来源事实而非预编辑。
  Ubuntu libX11 1.7.5 拒绝 callback 样式的 `XNSpotLocation`，候选窗落到窗口底部；
  上游 1.8.2 才允许 OnTheSpot 的 spot。相同程序临时加载 1.8.4 后候选跟随光标，
  不据此承诺所有 XIM 服务端均支持，也不替用户升级系统库。具体环境与结果见 TextEditing。
- **win32 直接文本已切到 `WM_CHAR`→Commit、`keyEventText` 已全局删除**(x11 `Xutf8LookupString`、win32 WM_CHAR/IMM32、cocoa `interpretKeyEvents:` 三条 commit 路径齐备):CJK 走 IMM32(内联 preedit + 候选跟随 caret),直接拉丁走 `WM_CHAR`/`WM_IME_CHAR`(UTF-16 代理对组装、重复计数、控制字符交还按键路径)。**待真机验证**:非美式布局、AltGr、死键、代理对与重复提交,以及 `WM_IME_COMPOSITION` 消费 `GCS_RESULTSTR` 后 `DefWindowProc` 不再合成重复字符。
- **cocoa(NSTextInputClient)已实现**,靠 `goexlib/cgo` 新增的 `cgo.NewCallback`(支持 struct/float 入参和返回,ABI 已在 Mac 上单测验证过),不再需要手写 asm trampoline。内容视图注册 NSTextInputClient 协议 + 全部方法(`cgo.NewCallback` 造 IMP + `class.AddMethod`);`keyDown`→`interpretKeyEvents:`,文本→`insertText`→Commit、组合→`setMarkedText`→Preedit(内联),命令键→`doCommandBySelector:` 里把暂存的原始 event 重发成 KeyEvent。**待 Mac 上 runtime 验证**:组合提交、撤销分组与候选窗定位(`SetCaretRect` 的窗口逻辑→屏幕坐标转换,含视图未 flipped 的 Y 翻转)。
- preedit 分段样式、输入用途提示、reconversion／高级 substring 查询尚未实现；作为需求触发的评估方向记录于 [未来路线](Roadmap.md#future-input)。
- x11 callback 样式不暴露 XIM feedback 子句样式；多输入法、布局和候选定位仍需验证。

### X11 组合取消与焦点

[Xutf8ResetIC](https://github.com/mirror/libX11/blob/libX11-1.7.5/man/XmbResetIC.man)
返回的预编辑串由绑定层释放。[Fcitx 4.2.9.8](https://github.com/fcitx/fcitx/blob/4.2.9.8/src/frontend/xim/ximhandler.c#L85-L107)
还会在重置当前 XIC 时调用 FcitxUICommitPreedit，独立提交可能在 Reset 返回后才送达。
因此 X11 后端对启用中的 XIC 先通知输入法失焦，再重置并在上下文仍有效时恢复输入法焦点。
该版本的失焦处理会清空组合，避免旧候选进入新编辑目标。此操作复用原 XIC，
不改变窗口焦点和 Widget 焦点。[XUnsetICFocus](https://github.com/mirror/libX11/blob/libX11-1.7.5/man/XSetICFocus.man)
本身不保证所有输入法服务停止发送事件。GUI 仍检查客户端身份，不按文字或到达时间丢弃输入。

### XIM 服务生命周期

`XOpenIM` 成功后必须注册 `XNDestroyCallback`；如果原生拒绝注册，关闭新建 XIM，
按输入法不可用报告。通知到来时 Xlib 自己销毁 XIM/XIC，GOUI 只清零句柄、移除
回调注册表中的对象并丢弃待发预编辑，不能再次调用 `XCloseIM`/`XDestroyIC`。
窗口仍拥有原来的 Go InputMethod，随后 Reset/Destroy 安全且幂等。
平台在原生调用返回后向此前启用的上下文发送空 preedit；GUI 保留原选区和已提交
内容。原生回调期间不进入 GUI，以免通知重入触发对正在销毁的原生对象的操作。

这沿用 [Xlib Destroy Callback 契约](https://xorg.freedesktop.org/releases/current/doc/libX11/libX11/libX11.html#Input_Method_Values)
及 [GTK 3.24.43 的 XIM 生命周期处理](https://github.com/GNOME/gtk/blob/3.24.43/modules/input/gtkimcontextxim.c)。
当前不自动重连服务；失联后仍有物理按键/选择/复制能力，但不从按键伪造字符提交。
原生输入法无法打开的启动场景与此一致。自动重新建立上下文需另行验证，不以旧句柄重试。

“没有外部输入法服务”不等于“没有原生输入法”：libX11 的
[`_XimCheckIfLocalProcessing`](https://github.com/mirror/libX11/blob/libX11-1.8.4/modules/im/ximcp/imLcIm.c)
将 `@im=none` / `@im=local` 交给本地输入法实现。隔离桌面的普通键入验证可显式
使用 `XMODIFIERS=@im=none`，仍经 XIC / Xutf8LookupString 提交，不需要 GUI
合成字符。若配置 `@im=fcitx` 但该桌面没有服务，XOpenIM 可能失败；不能把此环境
误记为普通键入通过，也不在生产代码中静默替换用户配置。真实 IME/候选窗验收
仍须使用对应服务。系统 libX11 1.7.5 的对照结果见 TextEditing 验证记录。

需区分尚存的原生限制：libX11 1.8.4 的
[`_XimXRead` / `_CheckCMEvent`](https://github.com/mirror/libX11/blob/libX11-1.8.4/modules/im/ximcp/imTrX.c)
同步等候协议回复时不匹配服务窗口的 DestroyNotify；如果服务恰在 Reset/Destroy
等同步调用内部退出，销毁回调无法让这次等待返回。本地 1.7.5 已观察到 Reset 阻塞。
不能靠销毁通知宣称这个竞态已修复；不在另一 goroutine 操作线程亲和的 XIC、
不使用任意超时后的继续访问、不伪造协议回复。采用其他输入法传输或上游改进属于
后续方案，当前作为已知限制记录。

## 聚焦期间的输入策略刷新

第三方控件的只读／可编辑状态改变后，在 GUI 线程调用 `gui.RefreshInputMethod(widget)`。
框架重新查询当前焦点的 IMContext，不重新聚焦或激活窗口。nil、未挂载、销毁、
非当前焦点或没有原生绑定能力的宿主不做操作；Popover 原生 IME 仍未实现。
内部文本编辑器和第三方控件使用同一路径，不给 WidgetBase 或 ui 增加特例。

相同底层上下文重复刷新不调用 Reset，保留组合输入。封印上下文允许应用嵌入包装，
身份使用内部上下文指针，不比较可能含 slice 的应用 interface 值。实际切换或禁用时
先 Reset 旧上下文，再解绑并绑定新上下文。Reset 调用期间拒绝被重置客户端回送的编辑，
避免已取消的组合再次提交。显式 Reset 返回后，仍有效的同一客户端可继续输入。
已解绑客户端的迟到请求不能送往新目标。重入时不递归调用原生 Reset，
但新安装的客户端可以在 SetClient 期间同步接收输入。
重入的查询、焦点切换或销毁会使外层请求过期。请求代次与实际绑定代次分开，
幂等刷新不会丢弃合法的原生输出。

Qt 6.8.3 的 [QInputMethod::update](https://github.com/qt/qtbase/blob/v6.8.3/src/gui/kernel/qinputmethod.cpp#L279)
同样提供重新查询焦点输入能力的入口。GOUI 采用单一函数，不引入多标志查询协议。
