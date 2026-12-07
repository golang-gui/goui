# GOUI Settings 设计

> 状态：已实现外观、字体、首选 UI 语言与透明合成能力的三层暴露；其他设置按实际需求评估，不是当前接口承诺。
> 适用范围：`platform/`(只读事实)、`gui/`、`ui/`
> 相关文档：`doc/DesignPlatformSettings.md`(平台边界)、`doc/PlatformDev.md`

Settings 面向 GOUI 使用者提供只读的系统配置与运行环境信息，不限于用户偏好或
外观。信息可以在一次运行期间保持稳定，也可以随系统变化；是否变化不决定其
是否适合由 Settings 暴露。当前轮询机制是已接入字段的实现，不是新增字段的准入条件。
系统版本、桌面环境等候选查询的范围与暂缓决定见[运行环境扩展](#runtime-environment)。

---

## 1. 三层职责

| 层 | 职责 | 访问方式 | 形态 |
|---|---|---|---|
| **platform** | 返回系统事实；不支持用 `ErrSettingUnsupported`，查询失败保留实际 `error`；不发明默认值 | 只读 | `(value, error)` |
| **gui** | 集中适配有共同语义的事实；现有字段按明确契约使用 **gui 自有默认值**兜底 | 只读 | 当前 getter 返回具体值 + 单一变化信号 |
| **ui** | **线程安全**地读取(自动上 UI 线程),值同 gui；内部监听变化、合并声明式更新 | 只读 | 具体值 |

**核心原则**：GUI 集中有明确共同语义的适配与 fallback，平台层不擅自发明默认值。
当前主题、字体等查询已有可用默认值，上层不必重复处理其原生差异。未来字段应
分别确定未知、不可用和失败的语义；不能从当前 getter 的具体值形态推导出所有
系统信息都必须伪造一个默认值。错误反馈遵循[跨层约定](DesignConventions.md#错误反馈规则)。

## 2. 为什么只读(不可 set)

只读表示应用通过 Settings 观察事实，不通过它修改系统配置或覆写查询结果；不表示
系统值不会变化。应用自己的主题选择与业务配置由应用及样式表持有，不写回 Settings，
避免混淆系统观察、应用策略和系统配置修改三种职责。

## 3. 为什么删掉 `UnsupportedSettings`

它是 `common` 里一个"全项不可用"的空对象,但**全仓库零引用**,且三后端 `newSettings` 从不失败、从不返回它。它本质是"用空对象吞掉失败",与平台层"报告事实、失败返回 error"相悖。gui 层的 fallback 已经承担了"拿不到给默认值"的角色(即便 `platform.Settings` 为 nil,gui getter 也全程回退)。故删除。

## 4. API

```go
// platform
type Settings interface {
    Composited() (bool, error)                        // 当前系统合成环境；不保证具体透明创建成功
    Language() (string, error)                        // 首选 UI 语言，BCP 47
    ColorScheme() (ColorScheme, error)
    AccentColor() (color.Color, error)
    FontFamily() (string, error)
    FontSize()   (float32, error)
}

// gui：Settings 是 gui 自有接口 + settings 具体（包装 platform、隐藏 error、补 gui fallback）；App.Settings() Settings（永不为 nil）
type Settings interface {
    Composited() bool                                // 快照；不可用时 false
    Language() string                                // 有效系统语言，否则 "en"
    ColorScheme() gui.ColorScheme                     // 系统值，否则 Light
    AccentColor() color.Color                         // 系统值，否则 defaultAccentColor(RGB 70,130,220)
    FontFamily() string                               // 系统值，否则 ""(渲染层平台默认字体)
    FontSize()   float32                              // 系统值，否则 14
    ConnectChanged(fn func()) signal.Handle           // 系统变化，UI 线程上触发
}

// ui：ui.App.Settings() ui.Settings（永不为 nil，线程安全）
func (Settings) Composited() bool                     // 线程安全读取 GUI 快照
func (Settings) Language() string
func (Settings) ColorScheme() ui.ColorScheme          // 内部 Sync 上 UI 线程
func (Settings) AccentColor() color.Color
func (Settings) FontFamily() string
func (Settings) FontSize()   float32
// 无 ConnectChanged / OnSettingsChanged —— ui.Run 内部自动监听并 RequestUpdate
```

**类型不外泄下层**：`ColorScheme` 在 gui、ui 各用**类型别名 re-export**（`gui.ColorScheme = platform.ColorScheme`、`ui.ColorScheme = gui.ColorScheme`），签名里只出现本层类型。而 `Clipboard`/`Settings` 要在本层**适配行为**(gui 对不可用服务与 Settings 有效默认值作适配、保留 Clipboard 的 error；ui 负责线程调度),故各层用**本层自有类型**——gui 出接口包装 platform、ui 出结构包装 gui,**不是别名**(只有零适配的纯值/枚举才用别名)。这样用 gui API 不必 import platform、用 ui API 不必 import gui。例外是**有意暴露**的低层逃生口 `App.Platform()` / `App.Typography()`。

fallback 默认值是 **gui 自有常量**(`gui/settings.go`),不依赖 Label,后续可调/由样式系统主导。

## 5. 线程与变化

- **快照初始化**：创建 GUI Settings 时就在 GUI 线程读取首份解析快照，getter 只读快照、不直接查询平台；无效值和查询失败逐字段使用 GUI fallback。颜色复制为自有 RGBA64 值，不保留平台可变对象。变化时先替换完整快照再通知，首次轮询即可与初始快照比较。
- **变化检测由 gui 在 UI 线程上驱动**。`Application.Run` 启动 `Settings.watch`，通过 `Application.NewTimer()` 每两秒在 GUI 线程读取、比较并通知；共用应用计时器调度器，不额外为 Settings 创建 ticker goroutine。Run 返回时停止计时器，过期回调不再查询或通知。创建应用但尚未 Run 时不轮询。
- **platform 层不含 `NewSettings(onChanged)` 或后台 watcher**。当前为同步查询；X11内部复用原生事件处理光标设置，并不向GUI增加变化回调。原生设置变化通知替代GUI轮询属于 [待评估方向](Roadmap.md#future-settings-hidpi)，不能把轮询写成即时通知。
- **单一信号**(`Settings.ConnectChanged`,挂在 Settings 上而非外层 App):设置项增多时,一个 `func()` "变了,重读"即可,无需按项 diff;真出现具体的 per-setting 消费者再拆。
- ui 层 getter 走 `App.Sync`(在 UI 线程直跑、否则投递并等待),读取始终线程安全。
- ui 在首轮 build 前建立一条 Settings 变化连接，内部调用 RequestUpdate，与显式更新共用合并机制。初始化失败、更新失败及运行退出时断开；停止后的排队更新失效。用户在 build 中读取 Settings 即可，不必编写 OnSettingsChanged。固定主题参数仍可忽略系统值，相同样式表不重复下发到 GUI；普通应用状态仍须显式更新。

## 合成环境

`Composited` 是系统表面 alpha 能否被合成的事实，不是 GPU 加速状态、窗口的
`Transparent()` 配置或创建透明资源必然成功的承诺。平台层实时查询，GUI/UI 的
getter 只读快照，变化复用既有两秒检查、单一 ConnectChanged 与 UI 自动重建。
不新增独立的合成轮询/信号，不在 getter 中引入实时查询特例；运行期变化可能
要等到下一次检查才反映在 GUI/UI。失败使用 false，其他字段仍独立解析。

X11 的 Settings 借用平台 display/atom；原生透明创建复用私有实时查询，不能依赖
GUI 快照通过创建前检查。Android/iOS 已接入 Composited、Language 与 ColorScheme；
字体与字号查询当前原生环境的普通文本默认值，强调色仍返回 ErrSettingUnsupported，
由 GUI 兜底。Android 字体来源包含当前宿主原生主题，区别于 GOUI 应用样式；Language 包含
OS 管理的应用语言偏好，不改写 mlang；ColorScheme 独立于应用样式表。来源、原生
资源归属及验收边界见[移动 Settings](DesignMobileSettings.md)。
服务在 Activate 初始化前使用 false；UI 停止后 getter 返回零值，GUI 已取得的 Settings 仍是最后快照，停止后不再访问原生资源。
变化通知不承诺重建已经创建的 Window/Popup，详见[透明绘制设计](DesignTransparency.md)。

## 6. 验证

- 三 GOOS 交叉编译;`gui`/`ui` 单测;`platform/test` 的 `TestSettings` 仍覆盖平台层事实读取。
- Modern 路线第 4 步已通过 `go test ./...`、`go test -race ./gui ./ui -run TestSettings -count=1`，以及 Windows amd64／macOS arm64 的 GUI／UI 测试目标交叉编译；原生系统设置切换仍需真机验收，轮询不是即时通知。

## X11运行期主题与字体（2026-11-13）

X11直接读取当前XSETTINGS的`Net/ThemeName`及`Gtk/FontName`，不再查询启动时
缓存的GtkSettings，不接入或推进GTK/GLib事件循环。强调色按当前主题名加载GTK
局部CSS Provider，查询`theme_selected_bg_color`，不修改全局主题。GUI仍按原有
两秒周期读取完整快照、比较、发送Changed；UI监听该信号自动重建，应用在build
中使用`modern.FromSettings(app.Settings())`即可随系统值更新。

明暗沿用主题名包含`dark`的既有约定，不承诺所有Linux桌面的独立明暗偏好或
portal语义。无manager、主题项缺失或数据错误时明暗／强调色使用GUI fallback，
不保留上一次主题；字体仍可查询原生Pango默认值。绝对像素字体不冒充pt，只有
family可用时FontSize独立兜底。GTK settings.ini及GTK_THEME不属于新的动态查询
来源；同名CSS文件原地编辑的缓存失效也不在本次支持范围。

光标与Settings共用平台XSETTINGS读取层；最后一个光标销毁不影响Settings。
启动缩放也从XSETTINGS／X Resources读取，保持既有进程环境覆盖优先级，运行期
DPI变化不调整窗口几何。平台来源、资源归属和参考证据见
[平台设置设计](DesignPlatformSettings.md#x11-desktop-settings-without-a-gtk-event-loop)，
历史验收范围随对应修复保留在 Git 历史中；动态设置方向见[路线](Roadmap.md#future-settings-hidpi)。

<a id="runtime-environment"></a>

## 7. 系统版本与运行环境扩展：暂缓（2026-12-01）

当前不新增公开查询或固定其签名。后续若应用确有需要，沿用三层 Settings 入口，
不另建 SystemInfo 服务，也不重复 Go 已提供的 Windows／macOS／Linux／Android／iOS
系统分类。公开字段由实际消费流程决定；后端内部已经读取某项事实，不构成必须
公开该事实的理由。

源码复核与当前取舍：

| 候选信息 | 当前用途与边界 | 公开决定 |
| --- | --- | --- |
| Windows 版本 | Win32 的私有 windowsBuild 读取并缓存 CurrentBuildNumber；Integrated 窗口样式与顶部非客户区、原生明暗支持判断、合成能力兼容查询复用它。它只是构建号查询，不是完整系统版本模型。 | 内部需求已满足，暂不增加公共版本 getter。 |
| Linux 桌面环境 | X11 的 detectDialogHelper 读取 XDG_CURRENT_DESKTOP／DESKTOP_SESSION，选择可用的 kdialog／zenity 等辅助程序。 | 保留在文件对话框适配内部，尚无必须公开的应用需求。 |
| macOS 版本 | 已检查的外观与光标实现直接探测原生方法是否存在，不要求应用判断版本。 | 等出现明确的版本展示或版本相关行为需求。 |
| Android／iOS 版本 | Android 语言接入在后端使用 NativeActivity.SDKVersion 选择 API33+ 来源；尚无必须公开版本查询的应用消费流程。 | 随具体移动能力与应用流程再评估。 |
| 设备方向 | 横竖布局可响应当前宿主尺寸；尚未提供设备物理方向查询。 | 需要物理方向或界面方向时再确定契约与归属。 |
| 网络状态 | 当前未确认控件或应用流程必须依赖框架提供的系统网络状态。 | 暂不增加连接监视或网络状态 getter。 |

重新启动设计时，先明确消费流程、适用平台和更新需求，再定义 getter、值类型、
失败与未知语义及验证场景。候选流程包括系统诊断展示、确有版本差异的产品界面、
离线状态提示或移动方向交互；这些是评估入口，不是已排期功能。

- 系统展示版本与原生可比较版本分开，保留需要的构建号或 Android API level；
  不把 Windows 11 的原生版本伪造成 11.0，也不把 Linux 内核版本当作发行版版本。
- Linux 桌面标识允许多个值和未知结果，分别看待桌面环境、窗口管理器与实际
  窗口后端；不能由 GNOME／KDE 名称推断某项原生能力一定可用。
- 设备物理方向与窗口界面方向分别定义。与特定窗口／Surface 相关的方向、可用
  空间及安全区域保留宿主上下文，不压成全应用唯一值。
- 网络连接状态与互联网可达性分别定义，未知不冒充断网，也不以网络状态取代
  实际请求结果；不因本次讨论预建互联网探测服务。
- 稳定字段可在合适的生命周期阶段读取并缓存，动态字段再按需求选择原生通知
  或现有检查机制；统一 Settings 入口不要求所有字段都每两秒查询。
  变化继续优先复用 ConnectChanged 与既有 UI 更新，不提前增加逐字段信号或新的协调设施。

布局按当前可用空间决定，功能是否可用按对应原生能力或操作结果判断；确需遵循
平台惯例时，应用仍可显式选择不同界面。参考公开契约：
[Qt 6.12 QOperatingSystemVersion](https://doc.qt.io/qt-6.12/qoperatingsystemversion.html)
区分版本与系统类别，[Desktop Entry 1.5](https://specifications.freedesktop.org/desktop-entry/latest/recognized-keys.html)
规定 XDG_CURRENT_DESKTOP 为标识列表，
[Flutter 自适应方法](https://docs.flutter.dev/ui/adaptive-responsive/general)
先测量再选择布局。以上文档核对于 2026-12-01，用于界定语义，不据此预建 GOUI 接口。
后续进度见[路线图](Roadmap.md#future-settings-environment)。
