# 窗口验证程序

依赖真实桌面的验证显式启动，不由 `go test ./...` 执行，不依赖 DevServer 验收其它功能；
`gui/dev` 入口只验证 DevServer 自身的协议和公开输入路径。
分类和结果记录遵循 [测试约定](../../doc/Testing.md)。操作与预期以入口源码注释为准。

| 主题 | 入口 | 环境 |
| --- | --- | --- |
| 原生应用身份、事件循环、非法外部打开输入 | [platform/application](platform/application/main.go) | 三平台；显式运行真实事件循环，检查 Post/Quit/销毁；不打开外部应用 |
| 原生应用菜单、等价键与主窗口事实 | [platform/menu_bar](platform/menu_bar/main.go) | macOS；两个 Clone 与 Finish／Quit，真实 AppKit 菜单操作 |
| 自适应菜单栏、来源与动态更新 | [gui/menu_bar](gui/menu_bar/main.go) | 三平台；-auto 窗口内回归，macOS Auto 需系统菜单真实操作；两窗口、空来源、模式／语言切换 |
| 原生窗口创建、绘制、状态和装饰 | [platform/window](platform/window/main.go) | `-scenario=basic/states/integrated/native`；平台差异及自动断言见入口 |
| Windows 客户区尺寸、圆角和非客户区覆盖 | [platform/window_chrome](platform/window_chrome/main_windows.go) | Windows 10/11；`-auto` 隐藏几何，Windows 11 `-ncpaint` 可见首帧与原生像素断言；真实拖动、阴影及系统主题另行验收 |
| 基础 Window owner 与 Popup Painter | [platform/popup](platform/popup/main.go) | 三平台；直接 Draw 和原生 Painter 各一帧，五秒超时 |
| 缩放覆盖值的窗口生命周期与 Popup 单位 | [platform/scale_override](platform/scale_override/main.go) | 三平台；隐藏窗口、修改环境、新旧窗口及 owner Popup 的真实尺寸事件，五秒超时 |
| 原生设置查询 | [platform/settings](platform/settings/README.md) | 桌面及移动；语言、明暗、合成；字体等字段独立处理不支持与读取失败 |
| Settings 与应用选择 | [gui/settings](gui/settings/README.md)、[ui/settings](ui/settings/README.md) | 桌面窗口／移动 Surface；系统偏好更新、固定主题/语言、输入与身份保留 |
| 透明 Surface 创建/两帧呈现及原生断言 | [platform/transparency](platform/transparency/main.go) | Software/OpenGL；Windows 另有 Direct2D；Linux ARGB visual/framebuffer，Windows 扩展样式 |
| 透明 Window/Popup 交互清除 | [platform/transparent_window](platform/transparent_window/main.go) | 三平台合成桌面；点击切换半透明内容和清除，需人工检查残留 |
| GLX 重复绑定与最大化绘制 | [platform/glx](platform/glx/main_linux.go) | Linux/X11；16 轮上下文绑定、12 轮最大化/恢复，每状态至少三帧 |
| X11 原生移动/缩放与按下有效期 | [platform/window_interaction](platform/window_interaction/main_linux.go) | 独立 X11 桌面、XTEST、EWMH WM；按映射/输入/原生几何推进，会移动真实指针 |
| 原生输入类型、数量和超时 | [platform/input](platform/input/main.go) | `-kind=pointer/key/wheel/focus -count=N -timeout=15s`；日志字段需对照实际输入 |
| Xlib 属性查询与缓冲区契约 | [platform/xlib_queries](platform/xlib_queries/main_linux.go) | Linux/X11；私有隐藏窗口，32位 native long、偏移/类型/删除/缺失属性 |
| 无装饰 Surface 与显式原生移动/缩放 | [platform/surface](platform/surface/main.go) | 三平台 OpenGL；按源码指定区域检查真实交互与重绘 |
| 原生按钮位置与标题栏命中 | [platform/chrome_controls](platform/chrome_controls/main.go) | Windows/macOS；Integrated/Native、1x/2x；解析/命中另有无桌面测试 |
| 声明式 Overlay、遮罩与内容保留 | [ui/overlay](ui/overlay/main.go) | 三平台；浮动/填满、左右位置、模态输入、状态和主题 |
| 菜单、正文、Tooltip 与全屏组合 | [ui/menu_editor](ui/menu_editor/main.go) | 三平台；只读选中文件，不自动启动诊断服务；侧重弹出层组合验收 |
| 外部 URL/路径打开 | [ui/external_open](ui/external_open/main.go) | 三平台；仅显式点击才启动默认外部应用；提交成功不等于外部完成 |
| macOS 普通窗口默认位置与显示保持 | [platform/window_position](platform/window_position/main_darwin.go) | macOS arm64；三种 Chrome，隐藏默认原生居中、显式定位、重复 Hide/Show、Popup 不居中与锚点；`-auto` 原生几何断言，手动检查初始可见位置与闪烁 |
| 初始 Center 创建选项、显式覆盖与重建/重现保持 | [ui/window_center](ui/window_center/main.go) | 三平台；Native/Integrated/None、1x/2x；`-auto` 核对隐藏创建、实际客户区/工作区中心、显式移动、UI 身份及 Hide/Show；`-override` / `-center=false` / `-skip-taskbar=true`；真实输入与视觉操作见中文入口 |
| 任务栏跳过偏好与普通辅助窗口输入/定位 | [gui/taskbar](gui/taskbar/main.go) | 三平台；None/Native/Integrated、显示前 SetPosition、任务栏/Alt+Tab/Dock、真实输入/移动/缩放与最小化恢复；`-auto` 仅原生初始化和定位断言 |
| Widget 挂载、映射与宿主移交 | [gui/widget_lifecycle](gui/widget_lifecycle/main.go) | 桌面双窗口；手动显隐、最小化、移交与销毁，`-auto` 验证生命周期通知和归属 |
| 普通／不保活窗口与应用退出清理 | [ui/window_lifetime](ui/window_lifetime/main.go) | 三平台；GUI/UI 混合窗口、普通窗口计数、关闭否决、辅助输入与重建、仅辅助窗口模式；`-auto` 按绘制／关闭状态推进并断言全部资源清理 |
| BorderBox 单子边框与 None root 缩放 | [gui/border_box](gui/border_box/main.go) | 三平台；默认无外观/自定义圆角、8 方向光标、原生缩放、输入/移动、禁用/嵌套/重挂载；`-auto` 仅布局/Snapshot |
| 完整默认 Basic、Modern 一行应用与恢复兜底 | [ui/themes](ui/themes/main.go) | 三平台；未设置/显式 Basic、系统/深色 Modern；Software/OpenGL（Windows 另有 Direct2D）、1x/2x；联动/禁用/Tab、F6 身份/文本/边界断言，不使用 DevServer |
| Windows 版本对应边框、客户区尺寸与顶部两角 | [platform/window_chrome](platform/window_chrome/main_windows.go) | Windows 10/11 x64；Native/Integrated/None、隐藏几何 -auto 与实际亮暗/激活/缩放/最大化；Software/OpenGL/Direct2D、渲染 1x/2x 与真实系统 DPI 分别记录 |
| 二进制构建、原生图标及应用目录打包 | [tools/packaging](tools/packaging/main.go) | Windows EXE 属性／Explorer／任务栏、macOS plist／Finder／Dock、Linux desktop／WM_CLASS；生成文件副作用与手工安装步骤见中文入口；-auto-close 仅为启动探针 |
| Dev ref、已确认文本与模态 Popover 输入 | [gui/dev](gui/dev/main.go) | 三平台桌面；无应用 ID、Unicode/选区/撤销/只读/多行、旧引用失效及内置菜单；设置 GOUI_DEV_ADDR，可加 -verify；Software/OpenGL（Windows 另有 Direct2D）、1x/2x；不验收原生 Popover IME |
| 多语言资源、命令式 translateUI 与声明式自动协调 | [ui/mlang](ui/mlang/main.go) | 三平台桌面；八语言、SVG 主题色、编辑菜单实时切换、Widget/编辑状态保留；-auto 验证语言/资源/离屏像素，1x/2x |
| Integrated 四边布局、滚动条、标题及控制按钮居中 | [gui/integrated_layout](gui/integrated_layout/main.go) | Linux X11 合成桌面；无根 Padding，1x/2x、双向滚动、标题高度、最大化/全屏/恢复及 F6 公开边界断言；其他平台不自动内缩 |
| 滚动方向、布局、双条占位与嵌套滚轮消费 | [gui/scroll_layout](gui/scroll_layout/main.go) | 三平台；1x/2x、Shift 横滚、响应式表单、F10 定位内层列表／F4 切换长短，F12切换corner外观，F6几何／偏移／角区像素断言；具体操作见入口注释 |
| Widget子树布局缩放、关联浮层与虚拟滚动 | [gui/zoom](gui/zoom/main.go) | 三平台桌面；Software/OpenGL，Windows另可Direct2D；1x/2x；75%～200%、嵌套、选择保留及万行列表；`-auto`检查普通缩放，`-popovers -auto`检查菜单级联、下拉框、可编辑浮层、动态倍率、排除文档缩放与Tooltip |
| Popover 宿主默认偏好、原生/Overlay 与关联缩放 | [gui/popover](gui/popover/main.go) | 桌面／移动；`-host-presentation auto/native/overlay`、`-presentation auto/native/overlay`、`-scale`；`-auto` 验证顶层共享控件、嵌套菜单、下拉、输入与关闭 |
| 持久 Target、滚动条与标签局部替换 | [ui/scroll_target](ui/scroll_target/main.go) | 三平台；`-auto` 正常输入断言，图片／TableView、长短轨道、局部移除／替换、内外同步与 TabBar 目标替换；真实拖动、亮暗与缩放见入口注释 |
| 非编辑式下拉单选、浏览确认与实际内容协调 | [widgets/drop_down](widgets/drop_down/main.go) | 三平台；默认 UI、-gui 命令式、Modern/显式兜底；1x/2x、长列表、Tab、退避、重建、Snapshot 与回调销毁 |
| CheckButton 三态、互斥、按钮式外观与声明协调 | [widgets/check_button](widgets/check_button/main.go) | 三平台；Modern/显式兜底、Software/OpenGL（Windows 另有 Direct2D）；有效释放/取消、子按钮竞争、Tab/键盘、主题/重建/快照/销毁；1x/2x |
| 默认 Tab / Shift+Tab 焦点导航 | [gui/tab_navigation](gui/tab_navigation/main.go) | 三平台；树顺序、消费优先、滚动与模态 Popover；FocusVisible 2 DIP 边框、键鼠切换、F8 亮暗/F9 主题色/F10 Primary；1x/2x |
| 进度条／圆环、单向忙等待与动画生命周期 | [widgets/progress_bar](widgets/progress_bar/main.go) | 三平台；Software / OpenGL，Windows 另有 Direct2D；0/25/50/75/100%、祖先隐藏、主题切换、Snapshot、Timer 启停与销毁；1x/2x |
| 进度条帧驱动、小数裁剪与覆盖率回归 | [widgets/progress_regression](widgets/progress_regression/main.go) | `all`检查真实动画生命周期；`clip`／`arc`／`arc-motion`检查像素及连续角度；`coverage`专项验证OpenGL轮廓面积与相邻样本差值；具体预算与平台范围见入口注释 |
| 声明式进度显示与重建连续性 | [widgets/ui_progress_bar](widgets/ui_progress_bar/main.go) | 三平台；四种模式、单向忙等待、隐藏恢复、亮暗／主题色、ID 身份与重建不重启 Timer；1x/2x |
| 窗口工作区 / 相对定位与实际位置查询 | [gui/window_position](gui/window_position/main.go) | 三平台；`-auto` 无装饰位置断言，`-chrome=native/integrated` 人工核对外框、客户区与手动移动后 Position；1x/2x |
| UI 窗口 ID 查询 / 定位 / 重建与同 ID 重建窗口 | [ui/window_position](ui/window_position/main.go) | 三平台；Native 装饰、按钮/F1–F6 与 F8；定位后另行查询，重建不重置用户移动的位置；1x/2x |
| X11 按键、布局回退与 XIM 默认处理 | [platform/keydefault](platform/keydefault/main_linux.go) | Linux/X11；独立会话下使用 `-letters` 检查非拉丁布局快捷键 |
| 原生按键消费与 WM_CHAR 默认处理 | [platform/keydefault](platform/keydefault/main_windows.go) | Windows；自动断言，自建不可见窗口；不替代布局/IME 手动验收 |
| 原生消息同步回调与 Go 栈地址稳定性 | [platform/message_reentry](platform/message_reentry/main_windows.go) | Windows x64；隐藏窗口自动断言 GetMessage/PeekMessage 重入、回复内容和错误/退出契约；无需 Painter |
| 左右修饰键、双侧释放及焦点恢复 | [platform/modifiers](platform/modifiers/main.go) | 三平台；逐事件断言，F8 普通场景 / S 外部按住后切入；无需 Painter |
| 快捷键、布局字母、编辑优先级与重建 | [ui/shortcuts](ui/shortcuts/main.go) | 三平台；AZERTY/QWERTZ、IME、重复键；完整原生验收待完成 |
| 样式驱动 Icon、UI 协调、矢量缩放 | [ui/icon](ui/icon/main.go) | Linux / Windows / macOS；Software / OpenGL，Windows 另有 Direct2D |
| SVG 孔洞/描边/渐变、主题/原色、缓存与共享资源 | [ui/svgicon](ui/svgicon/main.go) | Linux / Windows / macOS；Software / OpenGL，Windows 另有 Direct2D；1x / 2x |
| 图片帧内销毁、替换及已记录绘制的有效期 | [graphics/image_lifetime](graphics/image_lifetime/main.go) | 三平台；Software / OpenGL，Windows 另有 Direct2D；1x / 2x |
| 控件绘制裁剪 | [gui/clip_mode](gui/clip_mode/main.go) | 三平台桌面；切换自身与后代裁剪，`-auto` 检查四种模式、空分配及恢复 |
| 滚动视口与外部滚动条 | [gui/scroll_paint](gui/scroll_paint/main.go) | 三平台桌面；`-auto` 检查普通正文、固定兄弟节点、命中与外部条双向同步，`-auto -text` 检查多段文字与选区 |
| 滚轮平滑、直接触摸惯性与连续滚动命中 | [gui/touch](gui/touch/main.go) | 桌面／移动；`-motion`运动状态、`-fractional -auto`小数行高与命中，`-ui`声明式，`-dark`暗色；物理触控板另用`platform/input -kind=touchpad` |
| 预乘颜色、渐变、文字 alpha、透明 Clear | [graphics/alpha](graphics/alpha/main.go) | Linux / Windows / macOS；Software / OpenGL / Direct2D；可选透明模式 |
| 文字整体原点对齐、连续定位与原生排版保持 | [graphics/text_pixel_snap](graphics/text_pixel_snap/main.go) | 三平台桌面；Software/OpenGL，Windows 另有 Direct2D；三种进程和局部策略、1/1.25/1.5/2x、Transform/clip；`-auto` 像素断言，F6/F9 原生位移与复位 |
| TextView 共享模型、独立视图、Cluster 选择与滚动 | [gui/textview](gui/textview/main.go) | 三平台；1/10 MiB；含 IME、闪烁、拖选自动滚动步骤，实际平台覆盖见 DesignTextEditing |
| UI 文本编辑、单行复用、重建与 modern 主题 | [ui/textediting](ui/textediting/main.go) | 三平台；TextInput/TextView、只读、Submit、主题切换、1/10 MiB |
| 命令式多格式剪贴板 | [gui/clipboard](gui/clipboard/main.go) | 三平台；逐项显示读回的文本、HTML 源码和私有字节；覆盖后显示缺失格式；Write 会覆盖系统剪贴板 |
| 声明式多格式剪贴板 | [ui/clipboard](ui/clipboard/main.go) | 三平台；通过声明层剪贴板读写，逐项显示读回结果和缺失格式；Write 会覆盖系统剪贴板 |
| 原生文件拖入/拖出、Copy/取消/拒绝及一次性终态 | [platform/dragdrop](platform/dragdrop/main.go) | 三平台桌面；源/目标独立启动，明确 -result 预期，不用 GUI 控件 |
| 原生拖放结束、取消/释放/拒绝及位置 | [platform/drag_end](platform/drag_end/main.go) | 三平台公开事件断言；受控目标、准确 payload、Begin/End 次数、结束结果及最终本地注册窗口命中；`-min-duration 35s` 验证长拖动，Linux 另验无应答目标；不依赖私有 trace，位置需结合实际输入核对 |
| 五种独立 DnD 数据源/接收区、预览、跨窗口/Popover 与文件互操作 | [gui/dragdrop](gui/dragdrop/main.go) | 三平台；默认自建临时文件，可重复 -file，支持 -large-text/-preview/-actions |
| DnD 声明式重建、回调更新、禁用及移除/恢复绑定 | [ui/dragdrop](ui/dragdrop/main.go) | 三平台；窗口显示信号计数、最后接收值及 FAIL 数，退出检查失败 |
| 标签页基础交互、栏内排序、样式与键盘焦点 | [widgets/tabs](widgets/tabs/main.go) | 三平台桌面；Integrated、Modern/兜底样式；F6 只读焦点观测；人工或 Computer Use 观察 |
| 两态开关、水平拖动、动画及声明协调 | [widgets/switch](widgets/switch/main.go) | 三平台；Modern/显式兜底，Software/OpenGL、Windows 另可 Direct2D；1x/2x；包含取消、子按钮、重建及 Timer 清理断言 |
| Slider 单值调节、键鼠和触摸竞争 | [widgets/slider](widgets/slider/main.go) | 三平台桌面；Basic/Modern、1x/2x；`-auto` 检查步进、滚动、重建和取消，真实触摸另用 touch 入口 |
| 已获胜本地拖动接管原生 DnD | [gui/drag_handoff](gui/drag_handoff/main.go) | 三平台；接受、Esc、未接受、本地拖动、短点击；对象身份及一次终态断言 |
| 命令式标签跨窗口移交与取消 | [widgets/tab_transfer](widgets/tab_transfer/main.go) | 默认连续体验推开占位、源标签隐藏、单标签转移；`-expect accepted` 等严格模式自动断言；编辑页步骤见 editor.go |
| 命令式标签拖出创建新窗口 | [widgets/tab_detach](widgets/tab_detach/main.go) | 默认连续体验；单标签仅移入已有窗口，不新建；`-expect detached` 等严格模式检查准备、定位、移交及失败保留 |
| 声明式标签转移、拖出与重建 | [widgets/ui_tab_transfer](widgets/ui_tab_transfer/main.go) | 三平台桌面；Native/Integrated；原页面与 State、声明重建及源移除 |
| 通用数据树、虚拟化、按需加载、选择与键盘导航 | [widgets/tree_view](widgets/tree_view/main.go) | 三平台桌面；默认 UI，`-gui` 命令式，`-fallback-style` 兜底样式；1x/2x、万行定位、行内按钮、上下文菜单、重建和 Snapshot 断言 |
| 树、标签、表格右键菜单关闭后的动作执行 | [widgets/context_menu](widgets/context_menu/main.go) | 三平台桌面；`-auto` 验证六种鼠标／Enter 组合；`-nested` 级联、`-dark` 暗色；断言同步执行一次及实际新增副本 |
| 列表、表格和树的首批、预取、分页与失败重试 | [widgets/lazy_loading](widgets/lazy_loading/main.go) | 三平台桌面；默认 UI、`-gui` 命令式；可见请求数、等待、空批次和失败状态，检查暂停、显式重试、重建、Reset、嵌套分支、视口变化和 Snapshot |
| 嵌套分栏中的虚拟列表布局失效 | [widgets/split_view](widgets/split_view/main.go) | `-virtual-list` 自动检查声明式行回收、往返小数滚动、固定兄弟节点的测量计数、语义范围及外部行高修改；Software/OpenGL、1x/2x |
| 数据表格、固定表头、列宽调整、排序请求与双向滚动 | [widgets/table](widgets/table/main.go) | 三平台桌面；默认 UI，`-gui` 命令式，`-fallback-style` 兜底样式；`-appearance=plain/zebra/rows/grid/thick` 或 Appearance 切换背景／网格／粗线，检查自绘单元格避让；1x/2x、万行与换行、选择和键盘导航、菜单、拖宽与 Esc 回退、重建、亮暗切换和 Snapshot 断言 |

各入口注释是操作步骤与预期的权威来源；表格仅作主题索引。`go test ./...` 编译这些命令包，
不会执行 main。命令包显示 `[no test files]` 是没有 Go 测试函数，不是条件跳过或窗口验收通过。
所有截图、日志和可执行文件输出到仓库外；运行条件、失败和未执行项遵循测试约定单独记录。
