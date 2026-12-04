# Plan

## Windows 11 Integrated 顶部边框覆盖（2026-12-04）

- [x] 保留 WS_CAPTION，继续由 WM_NCCALCSIZE 移除标题栏高度；保留原生边框、
  阴影、DWM 1px 扩展和 GUI 控制按钮，不改 Direct2D 或 Windows 10 路径。
- [x] 原生窗口回归扩展既有 window_chrome：首帧完成后触发 WM_NCPAINT，按
  独立纯色预期检查顶部客户区。旧样式实际失败于白色覆盖，修正后通过。
- [x] Windows 11 build 22621.1105、75Hz、系统 DPI 96：Direct2D／Software／
  OpenGL 的 1x 原生像素回归通过，Direct2D 另验 1.5x 渲染覆盖及亮背景；
  三种 Chrome 在 1x/1.5x 的初始客户区与最小尺寸通过。1.5x 为 GOUI 缩放覆盖，
  不等于真实系统 DPI 验收。三个后端的透明 Integrated 色块／背景透出检查通过。
- [x] 无诊断 overlay 的正式 Demo 开启两种动画，顺时针拖动且左／底边越界：
  普通快速轨迹 30 秒／2247 帧，更快轨迹 20 秒／1487 帧，未检出原白灰条带。
  原生 Snap 菜单出现，鼠标最大化／还原／最小化／关闭通过；最小化后的恢复
  使用原生 SC_RESTORE。窗口 DC 断言与屏幕观察分开，不把探针计数当作可见闪烁次数。
- [x] winapi／win32 包测试及窗口入口 vet 通过。完整 SDK／win32 vet 的 62 条
  unsafe.Pointer 告警在原版本同样存在；去除行号偏移后的告警集合相同。
- 全量 `go test -json ./...` 未全绿：当前工作区另有未跟踪的旧
  example/gui_test、example/plat_test、gui/text_editor_layout_windows_test.go、
  platform/test 编译失败。保留这些文件，在原 HEAD 14ba5dbf 的干净工作树加上
  本补丁复核：6909 项测试/子测试通过、3 项按原条件跳过，两项既有用例失败。
  `tests/integration/typography` 的 TestTabLabelRetainsRealLineHeight/14 报
  `removing close retained stale reserved width`；`platform/mobile/base` 的
  TestDriverToolchainInsideModuleCache 报移动 driver 无法确定 GOROOT。
  两项均由未修改原版本的定向命令复现：
  `go test ./tests/integration/typography ./platform/mobile/base -run '^(TestTabLabelRetainsRealLineHeight|TestDriverToolchainInsideModuleCache)$' -count=1`。
  本轮未改动断言或扩大跳过；测试日志和详细诊断保留在仓库外。
- Windows 10、其它 Windows 11 构建、真实高 DPI／混合 DPI 桌面未执行本轮验收；
  Windows 10 路径和其它平台代码保持现状，不将交叉编译或历史结果计作新实测。
- 原生契约、Electron 源码依据和适用条件见
  [窗口装饰设计](DesignWindowChrome.md#windows-11-non-client-repaint-ownership-2026-12-04)。

## 触摸竞争期间的按压反馈（2026-12-04）

- [x] 点击候选资格与 Pressed 外观分离；真实按下同步通知，完整输入分发／组合帧
  裁决后决定反馈，有竞争时从 Down 起最多等待 100ms，短轻点仍立即完成。
- [x] 接触序列复用应用计时器，取消／Up／卸载清理任务；嵌套循环、重入和新接触
  检查有效性，不修改平台输入、公开手势接口或声明式 API。
- [x] 成功短轻点补足总计64ms的可见反馈，点击仍在当前Up内执行。完成反馈独立于
  手势，复用绑定/解绑、上下文及宿主清理；取消立即清除，新输入不受旧任务影响。
- [x] Linux amd64／Go1.25.8：`go test ./...`、GUI/Widgets/UI/Widgets UI
  全包 race 和相关包 vet 通过；Windows amd64、macOS arm64 的 touch 入口与GUI测试编译通过。
- [x] Linux／X11／Xfwm4／OpenGL、Software 1x 的 GUI/UI 反馈窗口通过，覆盖
  明暗外观、普通按钮及滚动容器内按钮的短轻点完成反馈实际绘制、按住绘制及取消；
  GUI/UI 惯性接管窗口通过。Software 原生鼠标按压／释放、键盘激活和滚轮通过。
  完成反馈新增63/64ms边界、已投递任务、解绑重挂、失焦/模态及回调重入回归；
  缺少短轻点完成反馈的旧实现被相同逻辑回归和窗口断言检出。
- [ ] 原生触屏设备的时序手感留待真机验收，不将模拟触摸当作物理设备通过。
- 契约与参考见[手势反馈设计](DesignGesture.md#9-触摸竞争期间的按压反馈)。

## 移动端默认优先 GPU 绘制（2026-12-03）

- [x] Android/iOS 未指定后端时优先 OpenGL ES 3，初始化失败后降级 Software；
  显式 Software/OpenGL 和未知名称保留各自语义。iOS 目标未就绪返回暂不可用，
  沿用 GUI 延后创建机制；无效/已销毁宿主拒绝创建。不改 GUI/UI 或滚动接口。
- [x] 降级恢复原生呈现：Android 在 EGL 清理后恢复 Software 缓冲格式；iOS 在
  主线程隐藏 GPU 子层，保留普通 CALayer 呈现。失败注入发现 Android 曾残留
  RGB565，首帧报 `android: invalid native window buffer`；恢复 RGBX8888 后通过。
- [x] Android 13/API33 ARM64 ATD、SwiftShader GLES3、1x 与 iOS18.3 ARM64
  Simulator、EAGL GLES3、3x：默认 GPU、显式 Software、GPU 创建后失败降级、
  显式 GPU 同故障报错均通过。旧工厂负对照被当前默认选择/就绪断言检出。
  三条正常路径的主线程、单次交付、后台停绘、恢复及回调结束通过；Android 三条
  路径各两次旋转，iOS 默认 GPU 另验旋转。默认/显式 Software/降级共六组截图，
  已知方向及系统过渡归一后，每组色块/图片内部两处 RGBA 采样与常量完全一致。
- [x] GUI touch 在两端未指定后端时报告 OpenGL，原生入口轻点计数一次、拖动
  滚动不误点及正常 Quit 通过。模拟器鼠标/系统输入注入不等同于物理触屏验收。
- [x] Linux amd64 / Go1.25.8：`go test -json -count=1 ./...`及最终
  `go test ./...`通过，6878项测试/子测试、88个测试包，0失败/0测试跳过，另
  170个无测试包。移动共享逻辑/Software定向race及受影响公共包/窗口入口vet通过；
  Android ARM64 APK、iOS ARM64 Simulator App通过既有goui基座流程构建并运行。
- [ ] Android/iOS真机、硬件GPU性能和滑动手感未验收；运行中context loss自动换
  后端不属于本轮承诺。测试专用模拟器及进程已清理，没有改动用户设备或共享SDK。
- 契约、原生恢复及参考见[移动平台设计 §14](DesignMobilePlatform.md#14-默认优先-gpu-绘制2026-12-03)。

## 模态内容的触摸与手势路径（2026-12-03）

- [x] EventDispatcher分别保留完整结构路径与模态传播路径：手势按宿主树根到
  目标的祖先关系校验，捕获/目标/冒泡仍受ModalScope限制。修复Dialog内轻点、
  滚动及变换被误判为脱离树的问题，不放宽生命周期校验，不新增公共API。
- [x] GUI回归覆盖内容点击与焦点、后台传播隔离、触摸滚动、双指/原生间接变换，
  以及隐藏、重挂载、重设父级、新模态和销毁时取消。Dialog覆盖卡片、内边距和
  遮罩轻点；UI覆盖普通重建后的模态触摸。恢复旧分发器后三层回归均复现失败。
- [x] 既有dialog_toast窗口增加可见的Touch action计数与滚动内容。Linux amd64／
  X11／Xfwm4／Software 1x独立会话通过输入框聚焦、点击/声明重建、32 DIP拖动、
  遮罩关闭、重新打开和内容关闭；旧分发器在触摸聚焦断言失败。输入经正常
  Window.DispatchEvent注入，不将合成Touch当作原生触屏验收。
- [x] Go1.25.8：`go test -json -count=1 ./...`通过，6878项测试/子测试、88个
  测试包，0失败/0测试跳过，另170个无测试包；相关GUI/UI/Widget定向race和vet
  通过。Windows amd64/macOS arm64窗口入口编译、Android arm64与iOS arm64
  Simulator的移动构建通过；移动构建使用既有goui预编译基座流程。
- [ ] 本轮未追加Windows/macOS原生操作或移动真机运行；原生触屏与触控板仍需
  设备验收。共享事件路径已验证，不把目标编译或移动构建等同于设备交互通过。
- 路径与模态边界契约见[通用模态设计](DesignModal.md#3-输入与焦点)。

## 原生滚动方向与惯性修饰键（2026-12-03）

- [x] AppKit横纵增量统一换为视口偏移方向；精确point距离按逻辑倍率换算，
  Step保留相对单位。macOS15.7.7 arm64无窗口方向/单位/阶段映射回归通过。
- [x] GUI沿用最后实际消费的普通滚动样本解释惯性Shift转向；零位移结束不覆盖
  方向，公共WheelEvent/WheelInfo保留实时修饰键。新序列、取消、按键及无阶段
  滚轮保留原有职责，无新增公共API。恢复旧GUI实现后对应回归失败，修正后通过。
- [x] Linux amd64／Go1.25.8：`go test -json -count=1 ./...`通过，6866项测试/
  子测试、88个测试包，0失败/0测试跳过，另170个无测试包。原生滚动、平滑运动和
  触摸惯性的定向GUI race通过；Windows amd64与macOS arm64受影响目标编译通过。
- [ ] Linux/macOS实体触控板与修正后的Shift惯性行为由用户继续真机验收；本轮
  未追加原生窗口操作，不将无窗口映射测试或交叉编译算作设备验收。
- 契约、参考和边界见[滚动设计 §13.7](DesignScrolling.md#137-appkit方向与惯性期间的轴向解释2026-12-03)。

## 双击整词拖选（2026-12-03）

- [x] TextInput/TextView保存本次字符/词/逻辑行选择单位和初始范围。双击后的
  同坐标Move与词内微动保留整词；跨词双向扩展，返回原词恢复完整范围，自动滚动
  使用相同入口。取消、模型/正文变化和外部回调失效清理旧状态，无新增公共API。
- [x] 现有text_input_test.go补充两类编辑器、Unicode/组合字符/emoji、只读/密码、
  自动滚动和回调卸载/禁用/改模型回归。旧实现同坐标Move负对照失败，修正后通过。
  Linux共享包回归、定向race及Windows共享文本回归通过。
- [x] Windows10 amd64／Direct2D 1x GUI/UI窗口：原生鼠标第二次按下后微动保持
  整词，GUI双向拖选及返回原词的状态栏范围分别为5..9、5..14、9..0、5..9；
  UI绑定单行Search为0..6、Notes多行为7..11，正文不变。操作说明同步至既有入口。
- [x] `go test ./...`和`go test -json -count=1 ./...`通过：6853项测试/子测试，
  88个测试包，0失败/0测试跳过，另170个无测试包。相关vet通过，Windows amd64及
  macOS arm64窗口入口交叉编译通过；macOS及移动端未追加原生运行。
- 契约与Qt参考见[文本编辑设计](DesignTextEditing.md#双击后的整词拖选2026-12-03)。

## Windows精确触控板初始化顺序（2026-12-03）

- [x] 窗口创建后准备并激活Manager/Viewport；首次命中仅过滤PT_TOUCHPAD并
  SetContact，消除等待首次命中才激活的循环依赖。空闲不申请帧，初始化失败仍保留
  普通滚轮；同步原生回调关闭窗口时清理创建中资源。
- [x] Windows10 amd64原生窗口探针确认首次命中前已激活，Update、复位、尺寸变化、
  隐藏/恢复和销毁释放通过；旧实现同一探针负对照失败。Win32全包测试通过。
  普通鼠标三键、按住移动、滚轮及Leave通过；Direct2D 1x的GUI/UI原生Touch Injection
  运动/轻点停止、双指变换及小数滚动像素/命中共6组通过，不把触屏注入算作触控板。
- [x] 核对VS Code 1.149.0/1.106.3默认编辑区不启用自定义inertialScroll，仍有滚轮
  距离/小增量处理；Windows原生参考和边界见[滚动设计 §13.6](DesignScrolling.md#136-windows接入时序与vs-code默认编辑区参考2026-12-03)。
- [x] 相关共享包/窗口入口vet通过；Windows win32 vet的44条unsafe.Pointer诊断
  与修改前来源一致，无新增，仍记录为未通过。
- [ ] 用户实体触控板曾收到Step/Unknown/无阶段的兼容事件；修正版仍需在该设备
  复核Pixel/Continuous、系统惯性和下一次Begin，并复测实际手感，不能仅凭探针宣称解决。

## 原生触控板惯性与滚动清晰度（2026-12-03）

- [x] Windows精确触控板在窗口创建后提前启用DirectManipulation，报告DIP连续位移、普通/
  系统惯性阶段和缩放；保留普通滚轮。窗口STA持有COM资源，覆盖失败回退、
  取消、复位、重入和销毁；不把未知兼容滚轮误判成系统惯性。
- [x] GUI按首次实际消费滚动的控件保留阶段序列，虚拟行回收或指针移出后继续交付；
  隐藏、禁用、卸载、显式位置请求及输入中断取消旧序列，新Begin才重新命中。
- [x] 撤回关闭子树像素吸附及NATURAL_SYMMETRIC的模糊方案。绘制改用共同设备
  像素位移，保留实际小数几何和原有字形hinting；Direct2D仅用NO_SNAP去掉重复
  基线吸附。1x静止用例整幅图与修改前逐像素相同，固定表头与正文共享横向参考。
- [x] Software离屏回归覆盖1/1.25/2x、半透明圆角、细线、1:1图片、超长列表、
  小数视口和末端底线；GUI/Widgets定向race通过。Direct2D WARP回归覆盖10/12/16pt、
  1/1.25/1.5/2x及小数相位，整数物理像素位移后字形逐像素一致；后端全包通过。
- [x] Linux amd64／X11／Xfwm4：Software、OpenGL的GUI/UI窗口在1x亮色与
  1.25/2x暗色下通过文字/边框共同位移及正常鼠标命中断言，共12组。
  Windows10 amd64／Direct2D同样6组通过，原生Touch Injection的GUI/UI释放后
  运动与轻点停止通过，普通鼠标点击和滚轮复查通过。macOS15.7.7 arm64／
  Software、OpenGL 1x的GUI亮色/UI暗色共4组通过；未测组合不视为已验收。
- [x] Windows原生COM布局、Manager/Update、回调身份与保活、阶段/缩放和取消
  测试通过；交互窗口验证注册、Update、变换复位、resize、隐藏/恢复及最终清理。
- [x] `go test ./...`及全仓非缓存JSON回归通过，相关共享包与SDK/Direct2D的vet
  通过。Windows win32的vet仍报告既有unsafe.Pointer绑定诊断；本次新增回调改为
  类型化指针，未新增此类诊断，不把该命令算作通过。
- [x] touch用例默认不覆盖平台/环境后端，仅显式`-painter`或构建时`-X`才覆盖并
  核对，成功输出记录实际后端。Linux／X11／Xfwm4 1x独立窗口12组通过，覆盖
  默认GUI/UI、环境保留、CLI/构建覆盖、滚动/变换及不匹配负对照；全仓测试与
  用例vet通过，Windows amd64/macOS arm64入口交叉编译通过，未追加远端运行。
- [ ] 实体精确触控板的系统惯性与手感由用户实际设备验收；原生Touch Injection、
  COM探针与离屏图像均不等同于实体触控板验收。移动真机本轮未重新运行。
- 契约和取舍见[DesignScrolling §13](DesignScrolling.md#13-原生触控板惯性与连续绘制2026-12-03)。

## 滚动平滑呈现与触摸惯性（2026-12-03）

- [x] ScrollView增加SmoothWheel（默认false）、TouchInertia（默认true）；TableView
  转发内部宿主配置，ui／widgets-ui薄封装在省略声明时恢复默认，保持Widget与模型身份。
- [x] 步进目标按120 ms EaseOutCubic呈现，同向累加／反向清债；Pixel、Continuous
  与系统阶段直接交付。实际几何、命中、语义及内外滚动条只使用实际位置。
- [x] PointerEvent与GUI按压／拖动／移动信息保留原生采样时间。X11／Windows消费
  毫秒事实，Apple消费原生秒值，Android消费NDK纳秒值；不查询处理时刻补齐未知数据。
  未改变XI2订阅、事件过滤、原生抓取和已有鼠标／窗口拖动／拖放交付。
- [x] 近期多样本估速、停住后释放、无效时间／坐标、速度上限、逐轴边界与按时间
  指数减速；Up结束原手势，不保留捕获或伪造Move。惯性中轻点只停止，继续拖动可接管。
- [x] setter／Reveal／外部ScrollClient、生命周期和回调重入清理旧运动；文本重排
  校正平移基准，不取消动画或变成速度。范围缩小到起点以内后恢复也不重放已丢弃距离。
  虚拟行Reveal、实际文本重排、语义位置、60／120／144 Hz与帧申请失败已有回归。
- [x] Linux amd64／Go 1.25.8，独立X11／Xfwm4：
  `go test -json ./... -count=1`全仓通过（88个测试包，6,812项测试／子测试，
  零失败、零测试跳过；170个无测试包）。`go test -race ./gui ./ui ./widgets ./widgets/ui ./platform/internal/input ./platform/linux/x11`及相关vet通过。
- [x] Linux 1×：Software／OpenGL的GUI、UI运动场景与原有触摸竞争窗口通过；
  OpenGL的GUI／UI再连续重复10次通过。原生鼠标1×／1.25×／2×、GUI回调、
  标题栏／标签栏空白拖动、原生跨窗口拖放连续成功／Esc取消／重试通过。
  新窗口用例曾在首帧后根控件仍为零宽时发输入；已改为等待实际根／视口／目标
  边界有效，不以绘制次数或固定等待代替可命中布局。
- [x] Windows 10 amd64／Direct2D 1×：普通鼠标三键／带键移动／滚轮及原生时间
  通过；GUI／UI以系统Touch Injection验证真实采样时间、释放后运动和轻点停止。
  注入用例遵守Up沿用上一Update坐标，按实际输入及位置条件推进。
- [x] macOS 15.7.7 arm64／OpenGL 1×：GUI／UI运动场景通过；AppKit普通鼠标
  三键／移动／滚轮及原生时间通过。合成Touch不代表物理触控板或直接触屏。
- [x] Windows amd64／macOS arm64受影响包及窗口入口交叉构建通过。
  `cmd/goui build`规定流程生成Android ARM64开发签名APK与iOS ARM64模拟器App
  （未签名），未将构建当作移动交互验收。直接CGO_ENABLED=0的移动构建被purego
  的目标要求拒绝；改用预置移动基座的标准流程后通过。
- [ ] 物理触屏／触控板、Android／iOS本轮真实设备交互与实际手感仍待验收。
  Windows系统Touch Injection及GUI DispatchEvent模拟均不视为物理设备验收。

设计、原生契约及参考框架版本见[DesignScrolling](DesignScrolling.md#11-c步进滚轮的平滑呈现)。

## X11 鼠标接管回归与验收补齐（2026-12-03）

- [x] 确认首轮 XI2 Motion／Button 订阅会取代对应核心交付，原实现仅解析滚轮，
  导致 Linux GOUI 窗口的普通鼠标失效；不影响其他应用自身窗口的正常输入。
- [x] XI2 与核心回退共用鼠标状态和原生按压上下文；保留核心 Enter／Leave，
  不重复订阅 crossing。原生数据先复制／释放后回调，纯滚动与混合样本分别处理。
- [x] XGrabPointer 不能直接替换不同协议类别的 XI2 隐式抓取；按原生时间先释放
  本客户端隐式抓取再进入原有核心 XDND 路径，不增加重试或延迟。
- [x] 在既有 X11 测试增加按压／移动／释放、按钮状态、小数坐标、原生授权及重入
  覆盖；既有平台 input 增加 `-kind=mouse`，要求完整操作并拒绝 crossing 凑数通过。
- [x] Linux amd64／Go 1.25.8，独立 X11 会话执行
  `go test -json -count=1 ./...`：88 个测试包、6,738 项测试及子测试通过，
  零失败、零测试跳过；另有 170 个无测试文件的包完成编译。
  X11／XI／平台 input 的 `go test -race` 与 `go vet` 通过。
- [x] X11／Xfwm4、启用 compositor：1×／1.25×／2× 的进入、按住移动、
  左／右／中键配对、滚轮及离开通过；Software／OpenGL 1× 的两个独立控件
  点击、拖动取消点击、右键、滚轮及释放状态通过。
- [x] OpenGL 1×：持续待布局时的标题栏及标签栏空白处原生移动通过，普通按钮
  只触发点击；跨窗口原生拖放连续四轮（成功、成功、Esc 取消、再次成功）通过，
  三次接收均校验文本数据，Begin／End 各四次，无抓取错误或残留会话。

复盘及明确的原生交付契约见 [DesignScrolling 第 10 节](DesignScrolling.md#10-普通鼠标回归复盘2026-12-03)。

## 滚动输入与位置精度（2026-12-03）

- [x] 阶段设计及 A／B 契约见 [DesignScrolling](DesignScrolling.md)：输入、位置精度、
  平滑呈现、惯性分别推进；本轮实现前两项，Software 性能暂缓。
- [x] WheelDeltaStep 保留旧 Line 别名及数值；WheelEvent／WheelInfo 透传连续性、
  普通和系统惯性阶段，零位移阶段仍交付，取消样本不移动 ScrollView。
- [x] X11 按 XI2.1／2.2／2.4 独立选择能力，解析连续轴与 increment、逐源基准，
  合并 master mask、逐轴按钮回退、过滤重复核心轮事件；设备变化／Enter 重建基准。
  AppKit 显式映射阶段，Windows 保留 /120 小数 Step，不猜设备或会话。
- [x] 偏移、真实最大范围、Reveal、文本锚点、虚拟化、内外 ScrollClient、表头和
  自动滚动共享小数位置；验证 0.25 DIP 尾段、命中、Snapshot、取消、重建及收敛。
- [x] 旧实现对照：三项回归分别复现小数布局／触摸丢失及不足 1 DIP 范围被扩为 1 DIP；
  修复后通过。真实排版参考按段落测量范围、行矩形与裁剪的交集寻找首行；
  保留原整数样本并增加小数样本，未放宽原字符锚点断言。
- [x] Linux amd64／Go 1.25.8，独立 X11 会话执行
  `go test -json -count=1 ./...`：88 个测试包、6,734 项测试及子测试通过，
  零失败、零测试跳过；GUI／UI／widgets／事件／X11／gui-dev 的 race 及相关 vet 通过。
  此为首轮已有覆盖的结果，未验证普通鼠标和原生拖放，不能作为整体输入验收。
- [x] XInput LP64 新增结构 size／offset 与原生头文件一致；X11／Xfwm4 的轮按钮
  正反向、双轴各交付一次。OpenGL 1×／2×、Software 1.25× 的窗口几何、
  小数位置与末端检查通过，检查亮暗与内容裁剪；未修改绘制后端。
- [x] macOS 15.7.7 arm64：Cocoa、事件及 GUI／UI／widgets 相关测试通过，
  原生排版的小数锚点回归通过；OpenGL 1× 窗口小数偏移、末端与布局检查通过。
  普通模拟轮输入经 AppKit 交付，未把无阶段的模拟输入算作物理触控板验收。
- [x] Windows 10 amd64：Win32、事件及 GUI／UI／widgets 相关测试通过，
  原生排版的小数锚点回归通过；±15 的纵横原生轮消息得到 ±0.125 Step，
  保持 Unknown／None；Direct2D 1× 的窗口小数偏移与几何检查通过。
- [x] Windows amd64／macOS arm64 的受影响平台、GUI／UI／widgets 测试目标编译通过。
- [ ] Windows 的完整 `go test ./tests/integration/typography -count=1` 仍有
  `TestTabLabelRetainsRealLineHeight/14: removing close retained stale reserved width`；
  实施前运行时代码对照同样失败，属于已确认既有、与本轮滚动无关的标签排版断言。
  未修改控件、删除断言或添加跳过；相关滚动／文本回归独立通过。
- [ ] XI 连续滚动轴的物理设备、macOS 触控板阶段／系统惯性与不同驱动仍待实测；
  Android／iOS 本轮未重跑真机交互，合成触摸不代替设备验收。
- [x] C：可选步进平滑呈现已实现，连续和系统阶段输入保持直接；见本页运动行为进度。
- [x] D：直接触摸惯性已实现，原生时间估速、释放后独立活动，不重复叠加系统惯性；见本页运动行为进度。

## UI 附属声明类型命名（2026-12-02）

- [x] 包 ui 的 Command、Shortcut、DragSource、DropTarget、TransformGesture、
  MenuItem、FixedItem、OverlayItem 描述类型统一使用 Decl 后缀；构造函数及链式
  调用保持，WindowView、SurfaceView 与真正的 View 组件保留原名。
- [x] 同步 widgets/ui 菜单回调、Demo／例程、窗口入口、既有回归和设计文档；
  保留旧类型名的兼容别名及标准 Deprecated 注释，不改变协调、输入、布局、
  资源或语义行为；旧签名可继续使用，新代码逐步采用 Decl 名称。
- [x] Linux amd64／Go 1.25.8，独立 X11 会话执行 `go test -json -count=1 ./...`：
  88 个有测试包、6,726 项测试与子测试通过，零失败、零测试跳过；相关 vet 通过。
- [x] 首轮 Windows amd64／macOS arm64 的 15 个示例及窗口入口、ui 与 widgets/ui
  测试目标编译通过。本轮仅调整类型名称，未追加原生窗口操作验收。
- [x] 首轮重命名逐文件核对 39 个 Go 文件，反向替换类型名后与原源码完全一致；包说明另补充
  View／Decl 职责，未增加测试文件、替身或运行时设施。
- [x] 在既有 View 测试中检查全部旧类型名与构造函数／菜单切片签名的编译兼容，
  TabBar 的既有更新／解绑测试使用旧菜单回调返回类型，原行为断言保持。
- [x] 别名补齐前上述回归因旧名未定义而编译失败；补齐后定向及全仓复跑通过，
  仍为 6,726 项测试与子测试、零失败和零测试跳过，相关 vet 通过。
- [x] go doc 显示全部旧名的弃用说明；Windows amd64／macOS arm64 的 ui 与
  widgets/ui 测试目标重新编译通过。仅补充源码兼容入口，未追加原生操作验收。

迁移对应关系和契约见 [DesignUI](DesignUI.md#24-声明类型命名2026-12-02)。

## 菜单按钮内边距（2026-12-02）

- [x] MenuButton.Padding／SetPadding 与 UI 的 Padding／Paddings，默认 6 DIP，
  保留按边归一化及省略声明恢复默认值的契约。
- [x] MenuBar.ItemPadding／SetItemPadding 与 UI 的 ItemPadding／ItemPaddings，
  同步已有及新建的窗口内按钮，保留模型、命令、按钮身份和原生菜单绑定。
- [x] GUI/UI 定向回归、全仓 `go test ./...` 与相关 vet 通过；MarkDoc 两端
  交叉编译（Windows amd64、macOS arm64）通过。
- [x] Linux/X11/Xfwm4、Software / 100% 与 150%：亮暗、中英文菜单导航、
  焦点切换时的文字居中、36 DIP 标题行、20 DIP 图标、窗口按钮居中、
  720 DIP 窄窗和原生窗口拖动通过。Windows/macOS 本轮未做实机复测。

## 桌面触摸与组合变换（2026-12-02）

- [x] PointerFrameEvent 保留原生采样集合；NativeGestureEvent 表达系统已识别的
  操作、来源、锚点和阶段。移动输入同步保留其已有采样集合，复用共享接触追踪器。
- [x] Windows WM_POINTER 多点输入、FrameID 去重、捕获丢失、取消与隐藏/销毁
  清理；WM_GESTURE 平移/缩放/旋转按实际交付接入，不猜测 Ctrl+Wheel 来源。
- [x] X11 XI 2.2 直接触摸设备选择与身份，XI 2.4 Pinch 事实、Cookie 释放、
  设备热插拔与 attachment 撤销。间接设备保留指针路径，未新增 Wayland 后端。
- [x] AppKit 直接触摸识别器、原生 magnify/rotate 会话与取消；打包声明
  NSIsTouchNative。绑定归入既有 AppKit 文件，平台适配归 Cocoa 输入与窗口。
- [x] 显式多接触参与、整组认领、同步 PointerFrameFinished 通知与重入隔离；
  原有 Click/Drag 保持单接触，组合控制器不抢夺其他控制器已获胜的序列。
- [x] TransformEventController 支持平移/倍率/连续角度、操作分量、最少手指数、
  增减手指基准、退化几何和正常/取消终止；声明式 TransformGesture 保留同一
  控制器，回调更新不取消，移除/卸载正确释放；类型化结果不自动改变控件布局。
- [x] 既有 GUI/UI 输入测试扩展采样包、联合认领、回调重入和选项变更；
  touch 窗口程序增加可见变换画布、GUI/UI 模式及 Windows 系统触摸注入。
- [x] Linux amd64 / Go 1.25.8：`go test -json -count=1 ./...` 通过，
  88 个有测试包、6,721 项测试与子测试，零失败、零测试跳过；GUI/UI/共享接触
  追踪与移动内核 race、相关 vet 通过；Windows amd64 受影响包目标编译通过。
- [x] Linux/X11/Xfwm4、Software/OpenGL / 1×：GUI/UI 合成双指组合变换、
  最终绘制帧与生命周期断言通过。XInput2 LP64 ABI 对照本机原生头文件通过。
- [x] Windows 10 amd64 / Direct2D / 1×：交互桌面的系统触摸注入通过，
  GUI/UI 两种入口的两指按下/抬起独立配对，Scale=2、Rotation=π/2、
  Begin/End 各一次；Win32 新增三个输入结构的原生 ABI 测试通过。
- [x] macOS 15 arm64：AppKit/Cocoa/GUI/UI 相关测试通过；Software GUI 与
  OpenGL UI 的窗口采样包操作通过；自定义识别器的位置回调结构体返回 ABI
  在真实主线程验证通过。此项不表示物理触控板或直接触屏已验收。
- [x] Android ARM64 APK 与 iOS ARM64 Simulator App 构建通过；本轮未重跑
  移动端原生交互，不将构建结果算作新的移动端操作验收。
- [ ] 一次 `go test ./...` 的 gui/dev 进程在 Go 运行时启动阶段 SIGSEGV，
  转储停在 runtime.schedinit → internal/cpu.Initialize，尚未进入项目初始化。
  单包复跑、原/新程序各 500 次独立启动及最终全仓复跑均通过，未稳定复现，
  原因未确认，不归类为已确认的既有失败；未修改测试或添加规避代码。
- [ ] Linux 虚拟 evdev 接入返回 Permission denied，未取得原生多点触摸实测
  结果；X11 直接触屏、XI 2.4 物理触控板仍待验收。不能将 XTest 鼠标算作通过。
- [ ] macOS 物理触控板、macOS 27 直接触摸/Sidecar、Windows 物理触屏与
  不同驱动触控板仍待验收。Windows 11 预览触控板专用输入 API 未接入。

完整契约、参考来源及平台边界见 [触摸输入第 9 节](DesignTouchInput.md#9-桌面触摸与组合变换2026-12-02)。

## 基础触摸与单接触手势（2026-12-02）

- [x] PointerEvent 增加 PointerType/ID 和 PointerCancel；移动端映射不透明接触 ID，
  保留零值鼠标兼容。ClickInfo/DragInfo/MotionInfo 同步来源与 ID，未增加时间戳。
- [x] Android 原生队列解码、device/pointer 身份、action index、取消标记与 DIP；
  UIKit 内容 View 多点回调、变化集合与 points。原生借用先复制，逐条核对输入
  代次，停止/隐藏/失活/队列或 Scene 撤销正确结束，不依赖 drawable 代次。
- [x] GUI 初始路径逐触点保留、控制器忙碌隔离、原始观察者的正常/取消终止；
  回调中取消阻断旧 Down，旧取消不删除新路由。虚拟行回收永久剪除旧后代分支，
  获胜 ScrollView 继续；回收外壳和新观察者不继承旧触点。
- [x] 触摸点击容差、确认后聚焦、文本轻点与滑动竞争，ScrollView 单/双轴和嵌套
  归属；通用 Drag 阈值 0 保持。Switch 分方向、Dialog 遮罩轻点、TabBar 手指
  滚动与鼠标重排分开，空白区域保持被动；树/表格行轻点回归通过。
- [x] 补齐取消/解绑/重入/多触点/独立视口、声明式回调替换与控件替换、真实虚拟
  回收的逻辑回归。逻辑 Widget 焦点更新不再冒充原生宿主 FocusEvent。
- [x] 扩展平台 mobile_dispatch 原生事实探针，增加 GUI/UI touch 窗口程序、可见
  反馈与可断言报告。使用布局、焦点和绘制条件等待，合成输入与原生输入分开记录。
- [x] Linux amd64 / Go 1.25.8：独立 X11 会话执行 `go test -json -count=1 ./...`，
  86 个有测试包、6,705 项测试与子测试通过，零测试失败、零测试跳过。GUI/widgets/
  UI/mobile 内核 race 与相关 vet 通过；Windows amd64 受影响包目标编译通过。
- [x] Linux/X11/Xfwm4，Software/OpenGL / 1×：GUI 与 UI 自动触摸场景通过；
  原生鼠标点击、Enter 激活和滚轮回归通过。合成 Touch 不代表桌面触屏已接入。
- [x] macOS 15 arm64：GUI/widgets/UI/Foundation 测试通过。原生复核发现释放时
  modifier 改变被误用于重新分类按钮，已修正为只在 Down 选择操作，原断言保留。
- [x] Android API33 ARM64 模拟器 / 1×：Software GUI、GLES UI 原生轻点、按钮
  滑动、Switch 方向竞争、两指不同控件独立操作、同控件第二指不接管通过；
  原生事实探针的稳定 ID、条目变化、交替抬起与取消路径通过。
- [x] iOS 18.3 ARM64 模拟器 / 2×：Software GUI 与 GLES UI 原生轻点/滑动通过，
  Switch 水平拖动、轻点定位光标、按住时系统切换应用产生 Cancel 且不执行动作通过。
- [ ] 真机、iOS 多指、更多系统版本、移动端旋转中持续触摸及真实 Scene 断开/重连
  仍待验收；不以构建或单指模拟器操作代替。桌面原生接入与组合变换进度见上节。
- [ ] 长按、原生 IME、惯性/采样时间和笔按独立专题推进。

契约与参考来源见 [触摸输入](DesignTouchInput.md)。

## 平台按需帧调度（2026-12-02）

- [x] 保留 RequestPaint／ConnectFrame／animation 接口与时间采样契约，移除 GUI
  固定 60 Hz 和帧 Timer；失效合并、帧阶段、重入、表面代次及生命周期仍归 GUI。
- [x] macOS 14+ 使用窗口关联 DisplayLink，iOS 使用按需 DisplayLink 与高刷新声明，
  Android API29+ 使用 Choreographer；空闲暂停或不续约，隐藏/后台/销毁取消需求。
  Windows、X11 使用每窗口显示模式感知的兼容单次任务，未知周期才用 60 Hz。
- [x] DisplayLink 管理迁入 `platform/darwin/internal/frame`，Cocoa/iOS 调整引用，
  通用 Pacer 不再依赖 Apple 绑定；迁移保持实现内容不变。全仓测试、Pacer race/vet、
  macOS arm64/amd64 编译及 iOS 正式构建入口通过；macOS Software/OpenGL / 1× 和
  iOS 18.3 模拟器 Software 的连续帧、空闲、恢复与销毁检查通过。
- [x] 拖拽自动滚动改用 Root 帧，保留实际经过时间、小数累积、100ms 上限和原有
  目标重估；修正 Popover 可见首帧未重新 Arrange 导致动画未连接的问题。
- [x] 增加兼容节奏、ABI、移动目标/可见周期过期通知、240/144/120/90/60Hz 滚动
  和变量帧间隔回归；扩展既有测试主题，并增加独立原生 frame 窗口用例。
- [x] Linux amd64 / Go 1.25.8：`go test -json -count=1 ./...` 通过，86 个测试包、
  6,665 项测试与子测试通过，零测试失败、零测试跳过；相关 race 与 vet 通过。
  全仓测试包含已有桌面依赖入口，均在独立 X11 会话中执行。
- [x] Linux/X11 / xfwm4，Software、OpenGL 各 1×/2×：连续帧、慢帧、空闲和
  恢复、销毁、GUI/UI 动画终值、Popover 动画及共享弹窗 60 次切换通过；
  原生显示模式往返时，RandR 通知刷新缓存且持续绘制通过。
- [x] Windows 10 amd64，Software、Direct2D 各 1×/2×；macOS 15 arm64，
  Software、OpenGL 各 1×/2×：原生帧、GUI/UI 动画、空闲和弹窗复用通过。
  两目标编译及原生相关包测试通过；测试进程先清除窗口用例的缩放覆盖。
- [x] Android ARM64 模拟器 API29/33，Software、OpenGL ES 3 / 1×：连续帧、
  显式空闲、后台停绘、恢复、旋转目标更新、同进程恢复和销毁通过。
- [x] iOS 18.3 ARM64 模拟器：Software、OpenGL ES 3 的连续帧、空闲、后台停绘、
  恢复、旋转目标代次与销毁通过；DisplayLink 创建的 autorelease pool 补查通过。
  移动输入解码仍不属于本切片，不把测试控制文件或系统旋转算作触摸输入验收。
- [ ] Windows 11、较早 macOS 的兼容路径及较早 iOS 版本本轮未运行；不将当前
  原生结果或目标编译外推为这些环境已通过。
- [ ] 真实高刷、混合刷新率跨屏、VRR、ProMotion 和 Android ARR 硬件验收；
  Windows 合成器时钟及 X11 Present MSC 暂未接入。兼容调度及模拟器通过不代表这些能力通过。

契约、参考来源与适用边界见 [帧更新与数值动画](DesignAnimation.md#平台帧机会与刷新率2026-12-02)。

## X11 普通字符与快捷键消费

- [x] XIM 普通查询结果在 KeyDown 的默认动作响应后提交，真正的组合提交仍保持
  原生优先；Reset／启用变化及上下文失效阻止旧文字提交，不增加公共事件字段。
- [x] Linux 文本编辑器取消未绑定 Ctrl／Alt 命令组合的普通字符，仍允许命令冒泡；
  AltGraph 同时贡献的 Alt／Control 保留文本优先。契约见 [快捷键](DesignShortcuts.md#原生默认动作与文字输入)。
- [x] 扩展既有平台、GUI 及窗口主题：平台 keydefault 提供 X11 入口，UI shortcuts
  同时显示单／多行内容和四个命令计数，支持开关、重建、焦点切换与独立 Check。
- [x] Linux amd64 / Go 1.25.8 的 `go test -json -count=1 ./...` 通过：85 个测试包、
  6,650 项测试与子测试通过，零失败、零测试跳过；输入法／快捷键定向 race 与相关包 vet 通过。
- [x] Linux 独立 X11 / xfwm4 的原生平台探针及 UI Software、OpenGL / 1× 窗口回归通过：
  Ctrl+,、Ctrl+1、Alt+1、Alt+2 的消费、未绑定与禁用、重建、焦点切换、重复抑制、
  普通／Shift 字符、German AltGr、US International 死键与 Compose、Reset 和启用周期。
  相同原生场景在旧实现上确认插入 `,112` 且命令计数不增加，修正后文字及计数符合独立预期。
- [x] Fcitx 4.2.9.8 / Software / 1× 通过英文命令、TextInput 的“你好”、TextView 的“你”
  和恢复英文后的命令；实际画面与提交文本均核对，正常退出。两种输入法场景均使用独立会话。
- [x] UI 快捷键入口及 GUI 测试目标的 Windows amd64、macOS arm64 编译通过；平台
  keydefault 入口的两目标编译通过，Android 构建确认为不适用入口。本轮未执行
  Windows／macOS 原生输入，也不将其编译结果算作 IME 操作验收。

## UI 宿主绘制回调退出边界

- [x] Window／Surface 共用的绘制回调入口检查应用停止及宿主销毁状态，
  保留已经进入的回调与原有清理顺序；契约见 [应用生命周期](DesignApp.md#36-ui-宿主绘制回调的退出边界)。
- [x] 扩展既有宿主测试，覆盖绘制前 Quit、回调内 Quit、原生退出和内容释放期间
  到达的绘制通知，核对正常绘制、查询失效边界、回调完成及清理恰好一次。
- [x] 新增 8 个子场景在旧实现上均失败，修正后全部通过；相关宿主／查询／Sync
  定向 race 和 UI、Fixed 窗口入口的 vet 通过。
- [x] Linux amd64 / Go 1.25.8 的 `go test -json -count=1 ./...` 通过：
  85 个测试包、6,626 项测试与子测试通过，零失败、零测试跳过。
- [x] Linux 独立 X11 / xfwm4 下，Fixed 的 Software / 1×、OpenGL / 1× 各完成
  16 次真实窗口退出操作，覆盖直接 Quit、更新后 Quit、Check 后立即 Quit 与原生
  关闭按钮，32 次全部退出码为 0；保持原有严格子树断言。OpenGL / 1× 的
  `tests/window/ui/window_lifetime -auto` 通过四窗口归属及退出清理检查。
- [x] UI Fixed 入口的 Windows amd64、macOS arm64 交叉编译通过；两平台本轮
  未执行原生窗口操作，系统 Surface 的退出边界由共享层包内回归覆盖。

## Fixed 固定位置容器

- [x] gui.Fixed 使用 AddChild 与按子项配置的位置，容器尺寸不依赖子项；
  子项无界测量、保持自然尺寸，叠放、命中、裁剪、焦点及语义使用普通 Widget 树。
- [x] ui.Fixed／FixedItem／Position／Items 通过既有协调更新位置，保持有 ID 子项
  的身份，省略位置恢复原点；不增加平台或 Root 特例。契约见 [Fixed](DesignFixed.md)。
- [x] 包内回归及 GUI／UI 窗口例程覆盖独立测量、越界、叠放、隐藏、动态文字、
  尺寸恢复、输入内容、滚动范围和坐标／语义边界。
- [x] Linux amd64 / Go 1.25.8 的 `go test ./... -count=1`、GUI/UI 的 Fixed
  定向 race 及相关包 vet 通过；GUI/UI 窗口入口的 Windows amd64、macOS arm64
  编译通过，两平台本轮仅编译，未执行原生窗口操作。
- [x] Linux 独立 X11 / xfwm4 的 GUI Software / 1×、UI OpenGL / 1× 与 2×
  窗口输入通过：重叠命中、顺序、隐藏恢复、移动、文本编辑及重建保持、换行、
  容器变窄与恢复、裁剪内外点击、相邻控件独立响应和正常退出均通过；
  绘制后断言核对尺寸、坐标、身份、层次和计数，并检查实际画面。

## 默认应用菜单本地化

- [x] Hide／Hide Others／Show All／Quit 纳入框架八语言资源，按完整句子格式化
  应用名；语言选择与回退沿用 mlang，不增加平台、GUI 或 UI 能力接口。
- [x] Cocoa 菜单适配器统一监听语言变化并在销毁前断开；默认兜底、窗口与待提交
  快照原位更新标题，保持原生跟踪、动作身份和快捷键。
- [x] 扩展既有资源与菜单主题测试，平台窗口例程提供原生标题及对象身份断言，
  GUI/UI 窗口例程提供初始语言与跟踪期间切换入口。
- [x] Linux amd64 / Go 1.25.8 的 `go test ./... -count=1` 通过，资源／mlang
  和 GUI/UI MenuBar 定向 race、相关包 vet 通过。平台与 GUI/UI 窗口入口的
  Windows amd64、macOS arm64 编译及平台入口的 macOS amd64 编译通过。
- [x] Linux 独立 X11 / xfwm4 / OpenGL / 1× 的中文 `-auto -app-menu` 场景通过。
- [x] macOS 15.7.7 arm64 的原生菜单测试通过；裸程序与 `.app` 的
  `-localization` 均通过初始日文、无窗口刷新、后台窗口、新建菜单、撤下兜底和
  对象身份断言；同一回归检查旧实现因初始日文仍为英文而失败。
- [x] macOS `.app` / OpenGL / 1× 实际操作通过中英互切、菜单跟踪期间保留高亮
  并在切换后执行一次动作，以及 InWindow、无菜单窗口和一次 Shutdown 清理。
- [x] macOS 无窗口日文默认菜单显示正确，真实 Command+Q 完成一次 Shutdown
  和宿主清理。Windows 本轮仅编译；系统应用菜单本地化适用于 Cocoa。
  契约见 [MenuBar](DesignMenuBar.md#62-默认应用菜单项的本地化)。

## MenuBar 应用菜单项目

- [x] MenuBar.AppMenuItems／SetAppMenuItems 与声明式引用，支持叶子及完整子菜单；
  原菜单保持跨平台默认位置，无通用 MenuItem Role 或 Root／Application 菜单配置。
- [x] 保持 WindowMenuBar.SetMenu 签名，平台 MenuItem.AppMenuOrder 表达顺序；
  Cocoa 拆分投影、混合原生可用性校验、等价键实际位置及默认菜单兜底。
- [x] macOS 15.7.7 arm64 原生平台菜单逻辑测试通过；GUI/UI 定向回归通过。
- [x] Linux amd64 / Go 1.25.8 的 `go test ./...`、MenuBar 的 GUI/UI 定向 race
  与相关包 vet 通过；菜单窗口入口的 Windows amd64、macOS arm64 编译通过。
  Windows 本轮仅编译，未执行原生窗口操作。
- [x] Linux 独立 X11 / xfwm4 / OpenGL / 1× 的 `-auto -app-menu` 场景通过，
  覆盖原位置回退、动作计数、最新回调、语义边界及退出清理。
- [x] macOS 15.7.7 arm64 的 `.app` 原生平台菜单操作通过；GUI/UI 的 OpenGL / 1×
  窗口通过叶子及完整子菜单迁移、禁用项、鼠标与 Command+1、最新回调、中英文字
  更新、跟踪期结构更新、多窗口切换、InWindow 恢复及撤下菜单后的默认项兜底。
  无窗口时 Command+Q 仍完成一次 Shutdown 和资源清理。
- [x] 默认应用菜单项目的本地化沿用 mlang，完成情况见上节。
  契约与参考见 [MenuBar 设计](DesignMenuBar.md#61-menubar-的应用菜单项目)。

## 列表、表格与树按需加载

- [x] ListItemsRequester 提供首批及连续分页，三个控件的 AutoLoad 默认 true，
  PrefetchDistance 默认 0 DIP。模型通知同时唤醒加载可用性变化，排队请求核对模型、
  挂载和可见性。ListView.ItemBounds 复用只读行位置估算。
- [x] TreeChildrenRequester 增加 CanRequestChildren，支持虚拟根、展开激活及各分支
  含展开后代的末尾分页。共享模型合并在途请求，失败、取消和空批次上限归模型管理。
  契约见 [列表](DesignListUpdates.md#按需加载)和[树](DesignTreeView.md#23-按需加载)。
- [x] 声明式薄封装省略时恢复默认配置，重建保留模型和行身份。GUI/UI 窗口例程提供
  已加载数量、请求数、等待、失败、空批次，以及暂停、重试、重建、复位和语义断言。
- [x] Linux amd64 / Go 1.25.8 独立 X11 会话运行
  `go test -p 6 -json -count=1 ./...`，85 个测试包、6,602 项测试与子测试通过，
  零失败、零测试跳过。gui、ui、widgets、widgets/ui 的完整 race 通过，
  最终生命周期回归的 race 与受影响包、两个窗口入口的 vet 通过。
- [x] Linux X11 / xfwm4 / Software / 1× 的 GUI、UI 两入口通过首屏补满后停止、
  暂停期间程序定位、失败后重建保持失败、显式重试、空批次继续、嵌套分支、
  在途复位和放大视口后续读。OpenGL / 1×、2× 的 UI 重复上述操作通过。
  操作通过实际窗口输入，语义数量与模型独立计数核对，正常关闭。
- [x] 新按需加载窗口和原树窗口的 Windows amd64、macOS arm64 交叉构建通过。
  本轮对应平台的结果为编译验证，窗口操作验收在 Linux 完成。
- [ ] 暂缓滚动范围预估与范围加载：已记录独立追加／范围能力、统一逻辑区间
  Requester 两种方案的取舍，尚未选型；保留当前接口与行为。后续先补齐占位、
  表格身份、树子项总量及稀疏定位契约，见[候选设计](DesignListUpdates.md#滚动范围预估与-requester-取舍暂缓)。

## 表格列收缩开关

- [x] `TableColumn.Shrink`／`SetShrink` 和声明式 `.Shrink(bool)` 默认开启。关闭时
  保留基础宽度，仍可交回伸展所得的额外空间。直接拖动仍按最小／最大宽度约束，
  新的基础宽度随用户调整生效。见 [TableView](DesignTableView.md)。
- [x] Linux 独立 X11 会话执行 `go test -p 6 -json -count=1 ./...`，85 个测试包、
  6,569 项测试与子测试通过，零失败、零测试跳过。表格定向 race 与 vet 通过。
  表格窗口用例的 Windows amd64、macOS arm64 交叉构建通过。
- [x] 本机 Linux/X11／xfwm4／Software／1× 的 GUI、UI 表格窗口各验证关闭收缩、
  相邻列拖宽、窄窗横滚、直接拖窄及恢复收缩。Description 在 400 DIP 窗口保留
  420 DIP，直接拖窄后基础宽度更新为 396 DIP；切换和缩放不发送 Resize。

## 多格式剪贴板

- [x] 桌面 Clipboard 增加 `SetData` 和 `RequestData`，支持纯文本、HTML 和私有
  MIME。GUI 与 UI 保留纯文本和调度接口。格式、错误与生命周期契约见
  [Clipboard](Clipboard.md)。
- [x] Linux X11 独立会话通过原生进程间纯文本和多格式往返，HTML 与私有表示分别
  达到 8 MiB，含双向 INCR、中文、空表示、缺失格式和尾部零字节。独立 X11 客户端
  读取 HTML 与长度匹配。外部所有者覆盖无 MULTIPLE、有／无 XFixes、同窗口更换
  剪贴板、超时及退出。X11／Xfwm4／Software／1× 的原有 XDND 例程双向核对
  256 KiB 跨进程拖放，内容和结果通过。
- [x] Windows 10 22H2 amd64 隔离会话、macOS 15.7.7 arm64 的原生剪贴板各通过
  1 MiB 多格式跨进程往返及独立原生 HTML／纯文本双向互通。Windows CF_HTML 字节
  偏移回归通过。macOS 原有项目和格式已恢复并核对。剪贴板用例无绘制后端与缩放。
- [x] Linux 独立 X11 会话执行 `go test -p 6 -json ./... -count=1`，6,565 项测试与
  子测试通过，无失败或测试跳过。专项 race 和 vet 通过。受影响包及 Demo 的
  Windows amd64、macOS arm64／amd64 编译通过。三个目标的全仓 `go build ./...`
  仍受 `tests/window/platform/mobile_surface`、`mobile_start` 缺桌面 main 阻塞，
  改动前基线同样复现。
- [x] GUI、UI 各新增独立剪贴板窗口用例。本机独立 Linux/X11／xfwm4／Software／1×
  逐一实际点击，三种格式逐字节回读及纯文本覆盖均通过，并由独立剪贴板客户端复核。
  复验两个窗口的读回区，中文、HTML 源码和尾部零字节均可见，纯文本覆盖后旧格式
  显示 Absent。
  两个入口 Windows amd64、macOS arm64／amd64 编译通过。Linux 全仓非缓存测试
  6,567 项通过。Windows、macOS 的新增窗口用例本轮仅编译。
- [ ] 后续完成原生位图和文件列表互通、MarkDoc 的富文本命令接入及应用间编辑体验验收。

## 原生窗口亮暗外观（2026-11-30）

- [x] 在原生 Window 上提供可选 `WindowAppearance`，由 GUI 和声明式窗口转发。
  首次显示前可设置，同 ID 更新保留窗口，撤下声明恢复 System。Demo 的主窗口、
  标签窗口和辅助窗口与内容共用亮暗选择。契约见
  [原生窗口外观](DesignWindowChrome.md#native-window-appearance)。
- [x] Linux amd64／Go 1.25.8 在独立 X11 会话执行
  `go test -p 6 -json ./... -count=1`，85 个测试包、6,562 项测试与子测试通过，
  无失败或测试跳过。专项 race 和 vet 通过，Linux amd64、Windows amd64、
  macOS arm64／amd64 的 Demo 构建通过。
- [x] macOS 15.7.7 arm64／应用 1× 在系统亮色下核对 AppKit 的实际外观。
  Native 与 Integrated 窗口在首显前及显示后可分别设置亮暗，同一应用的两个窗口
  可呈现不同外观，恢复 System 后回到原生继承，系统设置读取保持不变。Demo 的
  Integrated 主窗口与已打开 Native 辅助窗口同步切暗并恢复，观察到标题栏随之改变。
- [x] Linux X11／xfwm4（关闭合成）／96 DPI、Windows 10 22H2／96 DPI 的 Demo
  验证原生外观能力缺失时，内容仍可切换浅色、深色和跟随系统。三端窗口均已关闭。
- [ ] Windows 11 支持路径已编译，待核对 DWM 在系统亮／暗下的窗口外框、标题和
  装饰按钮，区分原生请求成功与实际外观。macOS 本轮未切换系统设置至暗色。
- [x] 修复 AppKit 切换窗口外观时重置按钮位置。修复前原生用例切到深色后，
  关闭按钮由预期 `(44, 26)` 偏移到 `(44, -14)` DIP。修复后 macOS 15.7.7
  arm64 在应用 1×／2× 下，三枚按钮在浅色、深色和跟随系统切换后及重绘后均保持
  指定位置。Demo 1× 实际操作完成跟随系统 → 浅色 → 深色 → 跟随系统，三枚按钮的
  像素包围盒一致，标题栏亮暗正常。macOS arm64／amd64 的 Demo 构建通过，
  Linux 独立 X11 会话全仓非缓存测试通过（6,562 项，无测试失败或跳过）。

额外的 `GOOS=android`／`GOOS=ios`（arm64，`CGO_ENABLED=0`）直接构建
`./gui ./ui` 在当前源码与改动前基线同样受 purego 限制，分别缺动态加载符号和
要求 cgo。见 [移动端复核](PlanMobileAPI.md)，本轮未运行正式移动构建链或移动端桌面验收。

<a id="v082-release"></a>

## v0.8.2 正式发布（2026-11-28）

比较基线 v0.8.1；冻结 main 提交为
`9b6ad4a84c6c6f1d4daa5a487b350e313f5aaa72`，annotated tag v0.8.2 指向该提交，
不改写标签。同步分发 Demo 0.8.2 / build 1，
[正式 Release](https://github.com/golang-gui/goui/releases/tag/v0.8.2) 已设为 Latest。

- [x] 从干净 git archive 构建本轮 CLI 和三平台正式附件，不纳入使用者未跟踪文件。
  Go 1.25.8／CGO_ENABLED=0／trimpath／-s -w；核对 ELF amd64、PE amd64 GUI、
  Mach-O arm64、图标及版本。Windows 文件／产品版本为 0.8.2.1，macOS plist 为 0.8.2／1。
- [x] `go test -json ./... -count=1`：6,560 项测试／子测试、85 个测试包通过，
  零失败、零测试跳过；159 个无测试包单列。gui／ui／widgets／pixelsnap 的 race
  及受影响包的 vet 通过；Windows Direct2D WARP 原生回归 138 项通过，无失败或跳过。
- [x] 三目标全仓 build 保留已在 v0.8.1 复现的两个移动入口缺桌面 main 的例外；
  仅排除这两个入口和无生产 Go 文件目录后，Linux／Windows／macOS 的
  240／230／229 个桌面包构建通过。额外全仓 `go vet ./...` 仍报告 mobile_build 的
  两条 unsafe.Pointer 诊断和 settings 的一条 unreachable code，同样在干净 v0.8.1
  复现；命令、位置与验证范围见 Release 的 BUILD-INFO.md，不计为通过。
- [x] Linux Ubuntu 22.04.5／X11／xfwm4 4.16.1（关闭合成）／OpenGL／1×、
  Windows 10 build 19045／Direct2D／1×、macOS 15.7.7 arm64／OpenGL／应用 1×，
  完成最终程序的按钮、单行提交、多行编辑／右键菜单、菜单操作、外部滚动、F5、
  窗口调整与正常退出。macOS 复核系统菜单、勾选、Auto／InWindow 及卸载；
  Linux 复核全屏菜单定位、亮暗和中英切换；Windows 复核亮暗圆角与 80 DIP Logo。
  三端保存选择取消后均可重开，没有写入文件；HUD 已停止，未使用 DevServer。
- [x] macOS 正式签名含 runtime 与安全时间戳；公证任务
  `9ae6e54a-0440-4c83-9474-2dbed2c33dd5` 为 Accepted。最终 ZIP 解压后的版本、
  codesign、票据、Gatekeeper 与窗口操作通过。Windows／Linux 正常退出码为 0；
  macOS Command+Q 后窗口关闭且本轮进程消失，不推断其退出码。
- [x] BUILD-INFO.md、SHA256SUMS 与双语说明随三份正式附件发布。Draft 和公开下载
  的五份附件均与本地原件逐字节一致；远端 tag 的 peeled SHA 与候选一致。
- [x] Go proxy 可解析 v0.8.2；Go 1.24.13、无 replace／关闭 workspace 的独立消费方
  运行通过，三目标编译通过；公开模块的 1,136 个 Go 文件与冻结源码逐字节一致。
  双语 README、Demo 指南、ReleaseV082 与 Roadmap 更新发布状态和下载入口，截图保留。

本轮未重复完整 IME、混合 DPI、物理 Retina、全部后端／合成器或移动端原生验收；
不扩大发布范围。任务窗口、独立桌面和配套服务已清理，原始日志与产物保留于仓库外。
0.8.x 继续重点维护最新迭代，不单独承诺旧迭代回补。

<a id="windowhandle-headerbar-next"></a>

## WindowHandle 与 HeaderBar 分工（下一版本，2026-11-26）

- [x] 确认最终职责与发布范围，见
  [设计](DesignGUIWindowChrome.md#planned-windowhandle-and-headerbar-separation)。
  本项整体安排到 v0.8.2 之后，不阻塞本轮发布，也不提前宣称 API 已实现。
- [ ] 增加轻量的 gui.WindowHandle／ui.WindowHandle：单子项透传，无默认装饰、
  留白或最小高度；复用既有 Chrome 命中与交互，不参与窗口按钮避让和高度协作。
- [ ] HeaderBar 默认透明、Padding 改为 0；保留默认垂直居中及可覆盖的 40 DIP
  最小高度，提供显式内容对齐入口，保留窗口按钮的实际占位避让和标题行高度协作。
- [ ] 抽取共享拖动查询逻辑，核对 Native 装饰模式下的能力接入、交互优先级、
  嵌套及跨窗口挂载；补齐布局、基线、命中、语义与生命周期回归和必要的原生验收。
  同步正式示例与迁移说明；不在本轮引入通用安全区或障碍布局。

## 原尺寸图片的设备像素对齐（2026-11-26）

- [x] 确认 Demo 的 80×80 结束帧因小数物理像素位置被再次采样；共享 pixelsnap 算法
  仅调整一一对应图片在纯平移下的起点，三后端接入。尺寸、长宽比、clip、图片生命周期
  和上层 API 保持；缩放与其他用户变换保留原坐标。契约及参考见
  [DesignGraphicsColor](DesignGraphicsColor.md#原尺寸图片的设备像素对齐2026-11-26)。
- [x] 在既有主题中补充共享判定、Software 与 Direct2D 原生回归，并扩展
  [image_update](../tests/window/graphics/image_update/main.go) 的跨后端离屏断言。
  Software 的新增断言在修复前复现重复滤波，修复后通过。
- [x] Go 1.25.8 的已跟踪源码快照执行 `go test -p 4 -json ./... -count=1`：
  82 个测试包、6,548 项测试及子测试通过，无失败或测试跳过；159 个包无测试。
  pixelsnap、textbitmap、Software、gui、ui 的针对性 race 检查及受影响包的 vet 通过；
  Linux amd64、Windows amd64、macOS arm64 的 Demo 与窗口用例构建通过。
- [x] Windows 10／Direct2D WARP 原生包测试 138 项通过，无失败或跳过。
  Linux X11／xfwm4（关闭桌面合成）下 Software、OpenGL，Windows 10 下 Direct2D，
  macOS 15.7.7 下 OpenGL，均以应用缩放 1×／2× 完成 `image_update -auto`：
  每次提交两个原生帧，独立断言 1×／1.25×／1.5×／2× 的源像素、透明合成、裁剪与既有采样。
- [x] Windows Direct2D／1× 实际操作 Demo，核对亮暗主题的 32→80 DIP 动画结束帧，
  正常关闭窗口。完整 Logo 原生回读在 .21875 像素偏移下与源图逐字节相同；
  三组放大、缩小、小数尺寸的 Direct2D 输出与修复前一致。测试进程与独立桌面会话已清理。
- 未执行真实跨屏 DPI 切换或物理 Retina 验收；macOS 本轮执行的是上述原生窗口程序，
  未重跑 Demo 全流程交互。离屏断言及应用缩放覆盖不替代这些验收。

<a id="v082-preparation"></a>

## v0.8.2 发布准备（2026-11-25）

比较基线为 v0.8.1；同步更新 Demo 0.8.2 / build 1。准备分支为
pre-release/v0.8.2；本节保留准备阶段记录，正式发布结果见[发布记录](#v082-release)。

- [x] 审阅比较基线以来的变更，更新 Demo 配置、设置行版本、八语言菜单栏／级联
  菜单／命令勾选、外部滚动条及扩展名过滤示例。保留九页和现有截图。
- [x] 更新双语 README、Demo 指南及 [ReleaseV082](ReleaseV082.md)，区分当前源码与
  已发布下载；迁移按 v0.8.1 正式接口核对，包含 FileFilter.Extensions、平台过滤格式
  与 CommandScope。不把分支中间接口列为发布迁移项。
- [x] 查询 origin 标签及 GitHub Release，v0.8.2 尚不存在。未创建标签、Release 或附件。
- [x] Demo 源码提交为 `9a149a5f4f2f5a7e48e521c242fa57bd54be953b`，从干净
  git archive 独立验证，不纳入工作区未跟踪文件。Linux amd64／Go 1.25.8：
  `go test -p 4 -json ./... -count=1` 共 6479 项测试／子测试通过，82 个有测试包、
  159 个无测试包单列，零失败、零条件跳过；既有 X11 测试创建私有窗口与 selection。
  Demo／资源包的非缓存测试、race、vet 和 `go mod verify` 通过；Go 1.24.13 下
  no-cgo 的 Demo 与 CLI 构建通过。
- [x] 三目标 `go build ./...` 仍因 `tests/window/platform/mobile_start`、
  `mobile_surface` 缺桌面 main 失败：`function main is undeclared in the main package`。
  两个入口在干净 v0.8.1 基线复现，沿用该版已记录的桌面构建例外；仅排除这两个
  移动入口及无生产源码的目录后，Linux amd64／Windows amd64／macOS arm64 的
  237／227／226 个桌面包构建通过，不修改源码或弱化测试。
- [x] 使用同一干净源码构建的 CLI，三目标 doctor、Demo 构建与未签名 .app 打包通过；
  Go 1.25.8／CGO_ENABLED=0／trimpath／-s -w。核对 ELF amd64、PE amd64 GUI、
  Mach-O arm64；Windows 图标、清单及文件／产品版本 0.8.2.1，macOS plist 0.8.2／1、
  图标及包内可执行文件对应检查通过。均为准备预览，不作为正式发布附件。
- [x] 独立 Linux X11／xfwm4（关闭合成）／OpenGL／1×／Modern 亮暗色：窗口内
  MenuBar、三级菜单的鼠标／键盘操作、共享命令的执行／勾选／禁用、模式切换、
  外部条拖动与滚轮同步、F5／主题重建后关联，以及文件过滤、保存取消后重新选择通过。
  大写 TXT 文件返回完整路径；中文／英文切换与正常退出通过。未通过 DevServer 验收。
  原生选择器可能记录最近目录；保存只选择目标，没有写入文件。本轮测试窗口、
  独立桌面和配套进程已清理，日志与预览产物保留于仓库外。

准备过程中曾因临时目录空间不足导致构建／测试失败，改用独立磁盘目录后完成；
窗口检查的缩放覆盖值曾误带入测试，使一个移动端缩放断言失败，清除环境覆盖后
重跑专项及全仓通过，断言未改。原始失败与重跑日志、构建来源和截图保留于仓库外。

- [x] 合入 main 后冻结候选，重新构建三平台正式附件；完成实际版本字段、窗口操作、
  macOS 正式签名／公证／最终 ZIP、BUILD-INFO 与 SHA256SUMS 的对应检查。
  准备预览未执行的 Windows／macOS 原生操作已由正式附件验收覆盖，范围见发布记录。
- [x] 正式标签、Draft 下载核对、发布与公开下载／Go 模块消费验证完成后更新下载入口。

0.8.x 为当前维护系列，重点维护最新迭代；现有平台范围保持 Windows amd64、
Linux amd64/X11 与 macOS arm64。其他窗口系统、架构和移动端不随本次准备扩展承诺。

## Portal 文件选择器结束响应（2026-11-25）

- [x] FileChooser 的 response=1／2 都按未确认选择结束处理，返回空结果／nil；
  不交付 uris、不启动 helper。未知码、损坏响应、调用失败、连接断开及服务退出
  继续报错。修正依据与 GTK／Qt 参考见 [DesignFileDialog](DesignFileDialog.md#请求响应与取消)。
- [x] 扩展既有 Portal 测试，覆盖三个操作的结束响应、丢弃未确认 uris、未知码、损坏
  响应和重新选择；新增结束状态断言在修复前失败、修复后通过。既有服务故障及
  helper 取消／错误区分的回归保持通过；未新增测试文件或公共 API。
- [x] Linux amd64／Go 1.25.8：`go test -json ./... -count=1` 共 6479 项测试／子测试
  通过，82 个有测试包、159 个无测试包单列，零失败、零条件跳过。
  `go test -race ./platform/linux/internal/portal ./platform/linux/x11 -count=1` 与
  上述包及窗口程序的 `go vet` 通过，`CGO_ENABLED=0` 窗口程序构建通过。
  既有 X11 测试会创建私有窗口和 selection。
- [x] 独立 Linux X11／xfwm4 4.16.1（关闭合成），Portal 1.14.4／GTK 后端 1.14.0
  （GTK 3.24.33），宿主按 Software／1× 启动：旧版保存 Esc 返回 2 并报错、Cancel
  返回 1；修复后三类选择器的 Esc／Cancel／关闭按钮分别返回 2／1／2，九次操作
  均为空结果／nil、各一次回调，输入恢复且没有第二个选择器。随后三类成功选择、
  FileAccess 关闭和正常退出通过；保存目标没有创建。窗口说明已同步更新。
- [ ] 本轮未重复 KDE／yad／其他 Portal 后端和 helper 原生验收；Windows／macOS
  实现未改，未追加原生验收。原始诊断与截图保留于仓库外。

## 子菜单阴影边缘悬停（2026-11-24）

- [x] 原生指针接收者与逻辑命中层分离，Enter／Move 统一按菜单主体命中；子层阴影
  仍命中父行时保持 Hover，忽略交接后迟到的旧表面 Leave。真正离开时即时清活动项，
  保留展开路径。同步 Hover 快照并防止 crossing 回调重开分支后被旧事件清理。
  配色、开关延迟和重叠距离保持原契约，见 [DesignMenuSubmenu](DesignMenuSubmenu.md)。
- [x] 扩展既有菜单单元测试与 [menu_group](../tests/window/gui/menu_group/main.go)：
  左右阴影命中、交错 Enter／Leave、当前位置同步、真实离开与回调重入均通过；
  两项新增回归在修复前实现上失败，修复后通过。窗口检查增加行 Hover／选择／展开快照。
- [x] Linux amd64：`go test -json ./... -count=1` 共 6460 项测试／子测试通过，
  82 个有测试包通过、159 个无测试包单列，零失败、零条件跳过。既有 X11 测试创建
  私有窗口与 selection。`go test -race ./gui ./ui -count=1`、`go vet ./gui ./ui` 通过；
  Windows amd64／macOS arm64 的 GUI／UI 测试目标与窗口程序交叉编译通过。
- [x] macOS 15.7.7 arm64／OpenGL、Windows 10 19045 amd64／Direct2D，均为 Modern
  亮色／1×：左右展开逐物理像素慢移通过，父行内保持 Hover，进入子层后只留展开提示；
  移出整链保留展开路径，三级键盘激活恰好一次，窗口关闭清理及 `menu_group -auto` 通过。
  Windows 修复前对照捕获了阴影边缘的两色交替，修复后两端均未观察到该交替。
- [ ] 本轮未重复验收其他主题、缩放和绘制后端；未修改平台实现或绘制契约。

<a id="menu-bar"></a>

## MenuBar 与 macOS 系统菜单（2026-11-24）

- [x] gui.MenuBar／ui.MenuBar 使用普通 Widget／WidgetView 和递归菜单模型，支持 Auto／
  InWindow。原生呈现保留挂载和命令连接，退出窗口布局、绘制、命中与 Tab，包括作为根
  控件的零占位；快照报告实际呈现。契约见 [DesignMenuBar](DesignMenuBar.md)。
- [x] WindowMenuBar.SetMenu 接收复制的值描述，Cocoa 管理主窗口来源、NSMenu 和跟踪安全；
  业务菜单随窗口释放，基本应用菜单由平台持有并保留 AppKit 自动可用性校验。
  标准原生绑定集中在 frameworks/appkit。
- [x] MenuBar 在所属 Window 协调模型、命令、快捷键及有效上下文。重复来源报告一次错误，
  保留原登记；失败时保留窗口内入口。同步不依赖普通布局或全应用扫描。
- [x] 鼠标与菜单内键盘确认按动作 ID 经 Window.DispatchEvent 校验；标题／勾选保留有效选择，
  替换、移除、禁用／隐藏往返、模式切换、卸载和销毁使旧绑定失效。动作 ID 不复用。
- [x] Key／Modifiers 的唯一定义归 common，events 提供类型 alias 和全部常量转发；各平台
  输入实现、GUI、声明式层及上层控件继续使用 events 入口，菜单描述引用 common。菜单等价键
  沿普通 keyDown／IME／Window.DispatchEvent 路径处理，保留局部优先、回调、文字输入和重复策略。
- [x] UI 原位协调显示属性，保留模型与条目身份；结构和操作种类改变才替换模型。
  macOS 的菜单 Quit、Command+Q 和 Dock Quit 结束原生循环后复用统一收尾，Shutdown
  通知前停止定时器及设置监听；有／无窗口均只清理一次。NewEventLoop 保持无参数。
- [x] Linux amd64／Go 1.25.8：`go test -json ./... -count=1` 共 6456 项测试／子测试通过，
  82 个有测试包、159 个无测试包，零失败、零条件跳过。共享层 race 和专项 go vet 通过。
  既有 X11 测试创建私有窗口及 selection，不改变通用剪贴板或业务文件。
- [x] Linux 独立 X11／xfwm4（关闭合成）／1×：Modern 亮／暗色 OpenGL、Basic Software
  的 [menu_bar -auto](../tests/window/gui/menu_bar/main.go) 通过，覆盖真实命中布局、一次执行、
  最新闭包、模式恢复与退出清理；暗色 OpenGL 连续 30 次通过。
- [x] macOS 15.7.7 arm64／AppKit、窗口 OpenGL／1×：原生入口的两窗口路由、鼠标和
  Command+1、显示更新、禁用、非法描述保留旧菜单及 Command+Q 通过，A=2／B=1。
  GUI／UI 的 Auto／InWindow、跟踪期更新、无菜单窗口切换和退出清理通过；裸程序及 .app
  的既有退出场景通过。原生菜单外观由 AppKit 绘制。
- [x] 同一 macOS 环境下 menu_bar -keys 的两种模式均通过：局部优先、Shortcut 回调和
  Command 各一次、AutoRepeat 关／开、空格输入、F6，以及展开时声明式改标题后选择。
  Repeat 由 AppKit 队列注入，核对事件字段后走原生循环；事件构造使用固定 ABI 签名。
  物理键盘按住产生重复未单独验收。
- [x] Windows amd64、macOS arm64／amd64 相关包和菜单入口交叉编译通过；Cocoa 逻辑／
  绑定测试及 Cocoa／AppKit 专项 vet 通过。Android arm64、iOS arm64 simulator 的预置组件
  消费者构建通过，仅为构建结果，不增加移动菜单支持承诺。
- [ ] Foundation 专项 `GOOS=darwin GOARCH=arm64 go vet ./platform/darwin/frameworks/foundation`
  有三条主分支既有诊断：NSMakeRect 的两个非具名初始化及 NSString.UTF8String 的
  unsafe.Pointer 转换。已用相同基线文件复查，本功能未改这些实现，不计为 vet 全量通过。
- [ ] 既有 ui.test 曾有一次启动即 SIGSEGV，后续全仓及基线／当前二进制各 1000 次空启动
  均通过，尚未稳定复现或归因；保留待查，不列为已修复。
- [ ] Windows 原生窗口操作、macOS 多屏／混合 DPI、系统亮暗互切及系统模态组合未专项
  验收。应用菜单角色 API、本地化、Linux 全局菜单、Windows HMENU 和移动导航菜单不在范围内。

## FileDialog 扩展名过滤（2026-11-22）

- [x] GUI FileFilter 改为 Name／Extensions，DialogOptions 由 GUI 定义、UI 继续薄别名；
  单段扩展名不带点或通配符，ASCII 大小写不敏感，同组取“或”，空列表允许全部文件。
  复合后缀、Unicode case folding 及专属类型条件不进入本轮基础契约。
- [x] 平台 FilterFormat 报告 glob／wildcard／extension 原生格式，Values 接收原生值；
  GUI 校验、规范化、去重并生成对应条件，不按 GOOS 猜测，不在后端决定 GUI 过滤规则。
  macOS 修复把 glob 当原生扩展名传入的问题；保留原生合并分组的呈现边界。
- [x] 扩展既有 GUI／X11／Portal 测试：三种表达、匹配边界、全部文件、非法输入、
  目录忽略过滤、未知能力、异步参数隔离及错误交付；保存建议文件名原样转交。
  设计、原生契约与 API 迁移见 [DesignFileDialog](DesignFileDialog.md#扩展名过滤2026-11-22)。
- [x] Linux amd64，Go 1.25.8，`go test -json ./... -count=1`：6340 项测试／子测试
  通过、82 个有测试包通过、156 个无测试包单列，零失败、零条件跳过。
  既有 X11 测试会创建私有窗口及 selection；未修改用户设置。
- [x] `go test -race ./gui ./ui ./platform/linux/x11 ./platform/linux/internal/portal -count=1`
  及上述包和窗口程序的 `go vet` 通过；Windows amd64、macOS arm64 的 GUI 测试目标
  与文件选择窗口程序交叉编译通过。
- [x] 扩展 [file_dialog](../tests/window/gui/file_dialog/main.go) 独立窗口程序：
  `-dir` 指定验证目录，Text only／All files／Invalid filter 分别覆盖限定、全部文件和
  参数错误；补充大小写、多选、无扩展名、分组呈现差异及输入恢复的逐项说明。
- [x] Linux amd64／独立 X11／xfwm4 4.16.1（关闭合成）／Software／1×，
  Portal 1.14.4 + GTK 后端 1.14.0：txt／TXT／Md 可选且多选返回完整，txt.bak／
  README 在限定组中不列出，全部文件组可选 README；非法输入不弹窗且输入恢复。
  保存返回完整建议文件名且目标未被创建；Cancel 按钮返回空结果／nil，正常退出。
- [x] 同一 Linux 桌面条件下令 Portal 不可用，zenity 3.42.1 降级路径：
  限定组的大小写、排除备份后缀／无扩展名、三文件多选、按钮取消与退出通过。
- [x] Windows 10 19045 amd64／Common Item Dialog／默认应用缩放，macOS 15.7.7
  arm64／AppKit／默认应用缩放（Retina）：实际面板验证限定扩展名、混合大小写多选、全部文件选择
  README、非法输入后恢复、完整建议名保存、取消后恢复及退出通过，保存目标均未创建。
  macOS 同时确认不匹配文件禁用、目录可进入；未增加跨平台分组选择承诺。
  两平台宿主绘制后端未单独探测；原生选择器可能记录最近使用的文件／目录。
- [x] 2026-11-25 已复验并修正 Escape 的结束响应解释：GTK Portal 后端 1.14.0
  的 Esc／关闭返回 2、Cancel 返回 1，两者均按未确认选择结束处理；三类选择器
  的原生回归通过，详见本页 Portal 文件选择器结束响应记录。KDE／yad 原生运行未执行。

## 窗口 NoKeepRunning（2026-11-22）

- [x] GUI WindowOptions.NoKeepRunning 默认 false；退出计数仅包含存活的普通窗口，
  隐藏／最小化仍保活，不保活窗口关闭不请求自动退出。保留全局退出策略和系统 Surface
  的原有边界；全部窗口继续参与应用登记与语义快照。
- [x] 退出通知后 GUI 通过窗口快照兜底清理剩余宿主，保留重入与帧内延迟释放顺序；
  退出期间及创建回调中退出后禁止补登记窗口，创建失败的未登记窗口不触发自动退出。
- [x] 扩展现有 Application 测试，覆盖混合窗口、关闭否决、仅不保活窗口、显式退出、
  系统宿主、销毁回调中新建窗口、重入清理与帧内 End／Destroy 顺序。
  设计及参考契约见 [DesignApp](DesignApp.md#35-窗口保活与退出清理2026-11-22)。
- [x] UI Window.NoKeepRunning(bool) 薄转发创建选项；覆盖默认／显式恢复、同 ID 保留
  与拒绝修改、新 ID 重新创建，并确认 UI 不自行决定退出策略。
- [x] 新增 [window_lifetime](../tests/window/ui/window_lifetime/main.go) 独立窗口程序，
  组合声明式与命令式普通／不保活窗口，正常派发按钮输入，按实际绘制和关闭通知推进；
  验证计数、关闭否决、重建身份、语义快照及 Run 返回后的控件／原生资源清理。
- [x] Linux amd64，独立 X11／xfwm4（关闭合成）／Software／1×，
  构建后运行 `window_lifetime -auto` 与 `-auto -only-tools` 两场景通过：
  普通场景四个窗口、仅不保活场景两个窗口，均一次退出、无剩余宿主。
  仅不保活场景确认无窗口后 Timer 仍执行，再显式 Quit；不把自动输入等同于原生焦点验收。
- [x] `go test -json ./... -count=1`：6317 项通过，82 个有测试包通过，156 个无测试包
  单列，零失败、零条件跳过。既有 X11 测试创建私有窗口与 selection，未改变用户设置。
- [x] `go test -race ./gui ./ui -count=1`、
  `go test -json -shuffle=on -count=3 ./gui ./ui`（9687 项）及相关包／窗口程序 `go vet`
  通过。Windows amd64、macOS arm64 的 GUI／UI 测试目标及窗口程序交叉编译通过。
  本轮未改平台代码，Windows／macOS 原生运行、其他后端和缩放未执行。

## GUI 测试按子系统归并（2026-11-22）

- [x] gui 根目录从 67 个测试文件减为 49 个，集中输入、拖放、样式、菜单、
  普通／共享 Popover、计时器、滚动及相关控件主题；最终归属见
  [Testing](Testing.md#2026-11-22-gui-测试文件整理)。
- [x] info_test.go 使用外部测试包，保留黑盒边界；本轮将 ButtonGroup 测试归回
  Button 主题，不把外部测试转成内部测试。独立的 Popover 定位／呈现、样式像素及
  文本主题继续保留；不修改生产代码、测试名称、断言、运行条件或资源释放顺序。
- [x] 1716 个 GUI 声明全部保留，本轮 173 个仅迁移文件；代码 token 与原有注释
  核对一致，新增 18 条中文主题分区注释，未增加测试辅助框架。
- [x] gui/textedit 从 11 个测试文件减为 9 个：批量编辑归回 Model，遮蔽与显露
  映射归回 Projection。106 个声明全部保留，其中 9 个仅迁移文件；代码 token 和
  原有注释一致，新增两条中文主题分区注释。外部包 API 测试保持原边界；
  基准仅编译，未执行性能或外部语料检查。
- [x] Linux amd64，无 DISPLAY／WAYLAND_DISPLAY，整理前后
  `go test -json ./gui/... -count=1` 均为 2979 项通过，测试／子测试名称和结果集合一致；
  `go test -json -shuffle=on -count=3 ./gui/...` 的 8937 项全部通过，无条件跳过。
- [x] `go test -race ./gui/... -count=1`、`go vet ./gui/...` 通过；
  Windows amd64、macOS arm64 的
  `CGO_ENABLED=0 go test -c -o <仓库外目录>/ ./gui/...` 目标编译通过。
- [x] Linux amd64／独立 X11／xfwm4（关闭合成），
  `go test -json ./... -count=1`：6303 项通过，82 个有测试包通过，155 个无测试包单列，
  零失败、零条件跳过。既有 X11 测试创建私有窗口与 selection，未改变用户设置。
  本轮仅整理测试，未追加窗口交互；Windows／macOS 原生运行未执行。

## GUI 测试职责归并（2026-11-22）

- [x] gui 根目录测试文件从 75 个调整为 67 个，小型回归并回对应控件／绘制主题，
  菜单输入和拖拽源各自集中；Popover 定位独立，呈现与共享生命周期文件名对应当前职责。
  归属表见 [Testing](Testing.md#2026-11-22-gui-测试文件整理)。
- [x] 1716 个 GUI 声明全部保留，其中 110 个仅迁移文件；代码 token 与全部注释一致。
  不修改生产代码、测试名称、输入、断言、容差、运行条件或资源释放顺序。
- [x] gui/textedit 的 16 个测试文件归并为 11 个，几何索引与精度回归集中，
  三个小型 benchmark 文件归回对应主题。106 个声明全部保留，其中 12 个仅迁移文件，
  代码 token 和注释一致；基准名称、计时范围及可选语料条件不变。
- [x] Linux amd64，无 DISPLAY／WAYLAND_DISPLAY 的整理前后
  `go test -json ./gui/... -count=1` 均为 2979 项通过，测试／子测试名称及结果集合一致；
  `go test -json -shuffle=on -count=3 ./gui/...` 的 8937 项全部通过，无条件跳过。
- [x] `go test -race ./gui/... -count=1`、`go vet ./gui/...` 通过；
  Windows amd64、macOS arm64 的
  `CGO_ENABLED=0 go test -c -o <仓库外目录>/ ./gui/...` 目标编译通过。
- [x] `go test ./gui/textedit -run '^$' -bench '^Benchmark(GeometryWrappedQueries|FragmentFirstScreen|ModelLineQueries)$' -benchtime=1x -count=1`
  通过，仅作为搬迁后基准入口与断言的运行检查，不作性能结论。外部语料基准未执行。
- [x] Linux amd64／独立 X11／xfwm4（关闭合成），
  `go test -json ./... -count=1`：6303 项通过，82 个有测试包通过，155 个无测试包单列，
  零失败、零条件跳过。既有 X11 测试创建私有窗口与 selection，未改变用户设置。
  本轮仅整理测试；未追加窗口交互，Windows／macOS 原生运行未执行。

## 外部滚动协议命名与归属（2026-11-22）

- [x] ScrollBarClient 改为 ScrollClient，BindScrollBar 改为 BindScroll；
  TableView 薄转发及 UI ScrollHost 同步更新，控制端仍不要求 Widget。
- [x] 接口和连接实现并入 gui/scroll_view.go，移除 gui/scroll_binding.go；
  ScrollBar 实现断言回归 gui/scroll_bar.go。保留同步、重入、销毁与手势取消契约，
  不调整布局、样式、内置 Options 或 Target 协调机制。
- [x] `go test -json ./... -count=1`：6303 项通过，82 个有测试包通过，
  155 个无测试包单列，无断言失败或条件跳过。首轮独立显示会话提前退出，
  两项 X11 测试报无法打开显示；修正验证进程生命周期后全仓重跑通过，未改测试。
  既有 X11 测试创建私有窗口与 selection，未改变用户设置。
- [x] `go test -race ./gui ./ui ./widgets ./widgets/ui -count=1` 及相关包、
  窗口程序和 Demo 的 `go vet` 通过。
- [x] Linux amd64／独立 X11／xfwm4（关闭合成）／Software／1×，
  `tests/window/ui/scroll_target -auto` 通过：多条同步、表格双轴、移除／恢复、
  拖动中替换与旧手势取消、TabView 局部替换及原 TabBar 点击切页。
- [x] Windows amd64、macOS arm64 的 scroll_target 交叉编译通过；
  本轮不涉及原生行为或后端改动，两平台原生运行未执行。

## ScrollBar 与 TabBar 构造参数（2026-11-22）

- [x] ScrollBar(orientation, targetID)、TabBar(targetID) 直接声明目标；保留 Target(id)
  覆盖入口，最后设置者生效，空字符串表示未绑定。两种入口使用同一持久关联。
- [x] 迁移 Demo、既有测试及窗口用例，同步接口设计和迁移说明；不修改协调、
  GUI、平台、布局或样式逻辑。现有多宿主回归验证构造参数、链式覆盖及空目标清除。
- [x] `go test -json ./... -count=1`：6303 项通过，无断言失败或条件跳过；
  `go test -race ./ui ./widgets/ui -count=1` 及相关包／例程 `go vet` 通过。
- [x] Linux amd64／独立 X11／xfwm4（关闭合成）／Software／1×，
  `tests/window/ui/scroll_target -auto` 通过：多条同步、表格双轴、移除／恢复、
  拖动中替换与旧手势取消、TabView 局部替换及原 TabBar 点击切页。
- [x] Windows amd64、macOS arm64 的 scroll_target 交叉编译通过；本轮不涉及
  原生行为或后端改动，两平台原生运行未执行。

## Target、Group 与 Scope（2026-11-22）

- [x] 写入 [UI 关系设计](DesignUIRelations.md)：Target 为 UI 持久引用；Group 保留
  显式声明与成员默认来源；Scope 表达默认及局部查找范围。
- [x] BindTarget 复用持久节点、生命周期和批次完成入口；输出挂载后、普通
  AfterUpdate 前提交。覆盖仅目标局部更新、缺失／重现、输出投影、延迟虚拟行、
  重名／类型校验、跨 Root 移交、声明清除及回调中销毁。
- [x] ScrollBar.Target 与 TabBar().Target 使用同一引用能力，移除 ScrollGroup／
  ScrollGroupBinding；ScrollView／TableView 不登记成员。保留 GUI BindScrollBar、
  多消费者、轴身份及拖动取消，不改内置 Options、布局、样式或所有权。
- [x] CommandGroup／CommandGroupView 改为 CommandScope／CommandScopeView；
  保留宿主默认范围、显式局部范围、命名遮蔽及定义生命周期。现有真正 Group
  不重写行为，不引入 GroupID。
- [x] 迁移 Demo、现有标签／命令用例和滚动窗口入口，增加 TabView 局部替换与
  正常指针切换的断言；同步相关设计及窗口索引。

验证：

- 变更前 `go test -json ./...`：6288 项通过，无条件跳过。
- 独立会话运行 `env -u GOUI_PLAT_SCALE -u GOUI_PLAT_PAINTER go test -json ./... -count=1`：
  6303 项通过，82 个有测试包通过，155 个无测试包，无断言失败或条件跳过。
  初次命令额外固定 GOUI_PLAT_SCALE=1，导致 mobile/TestWindowSurfaceLifecycle
  的内部 3× 输入被覆盖，断言 Width=300 得到 900；移除验证命令的覆盖后重跑通过，
  未修改该用例或扩大跳过。既有 X11 测试创建私有窗口与 selection，未改变用户设置。
- `go test -race ./ui ./widgets/ui -count=1` 及相关 UI／窗口／Demo 的 `go vet` 通过。
- Linux amd64／X11／xfwm4（关闭合成）／1×：`tests/window/ui/scroll_target -auto`
  的 Software／Modern 亮色、OpenGL／Modern 暗色和 Software／Basic 全部通过。
  场景包含长短轨道、图片和表格双轴、缺失／恢复、拖动中替换后的旧手势取消、
  内外条共存，以及 TabView 局部替换后由原 TabBar 点击切换新版正文。
  自动场景外层构建始终为 1，引用方 Widget 身份保持。
- 同环境 OpenGL 桌面鼠标／键盘检查长短条同步、拖动中替换、重新拖动、表格
  横纵末端及 TabView 替换后的点击切页；画面复核间隔、滑块、裁剪、末行和新正文。
  既有 UI 同 Root 标签拖动／Esc 取消用例通过，GUI 生命周期 1/0、原 State 保留。
- `tests/window/ui/commands -auto` 在 Software／1×通过；OpenGL／Modern 暗色
  实际菜单打开及点击命令计数通过。默认与局部范围的遮蔽／回退、实时启用和
  勾选由原逻辑及自动窗口回归覆盖。
- Windows amd64、macOS arm64 的 scroll_target 与 commands 交叉编译通过；
  两平台原生运行及其他缩放本轮未执行，不计为原生验收。

## 外部滚动控制与声明式 ScrollGroup（2026-11-21）

- [x] GUI：ScrollBarClient、BindScrollBar、PageSize；内外统一同步、请求纠正、重入与释放。
- [x] TableView：薄转发外部绑定，保持表头／正文及边框归属。
- [x] UI：ObjectView 分组、成员登记、局部宿主替换、嵌套／多条／移交与歧义检查。
- [x] 全仓测试、针对性 race、桌面目标编译与本机独立窗口验证；不修改平台契约。

验证结果：

- 最终 `go test -json ./... -count=1`：6288 项通过，零断言失败、零条件跳过；
  82 个有测试包通过，155 个无测试包单列。既有 X11 包内测试创建私有窗口和
  selection，不修改桌面主题或用户设置。
- `go test -race ./gui ./ui ./widgets ./widgets/ui -count=1` 与相关包／窗口程序
  `go vet` 通过。回归覆盖非 Widget 客户端、请求纠正、重入、同步期间销毁、
  帧内延迟销毁、局部宿主替换、嵌套隔离、同轴多条和成员／整组移交。
- `tests/window/ui/scroll_group -auto`：Linux amd64／X11／xfwm4（关闭合成）／1×，
  Software／Modern 亮色、OpenGL／Modern 暗色、Software／Basic 通过。
  自动输入覆盖不同轨道长度、图片与 TableView 双轴末端、局部移除／重建、
  拖动中替换宿主后的旧手势取消与新拖动、内外条同时控制；均正常退出。
- 同环境 OpenGL 1×真实鼠标／键盘验证短轨道拖到底、长短条同步、拖动中替换、
  重新拖动、隐藏内置条后的滚轮、两组隔离、表格双轴及末行、亮暗和内置条切换，
  截图复核间隔、滑块居中、表头／正文对齐、裁剪与收口；正常关闭窗口。
- Windows amd64、macOS arm64 的该窗口程序及其 GUI／UI／TableView 依赖编译
  通过；这两个平台的原生运行及其他缩放本轮未执行，不计为原生验收。
- [ ] 一次 `go test -json ./... -count=1` 中，gui 测试进程在开始执行用例前
  报 `signal: segmentation fault (core dumped)`（0.002s）；全仓重跑与单包／race
  通过。变更前基线与当前测试二进制各 30 次仅启动检查均未复现，原因未确认，
  不归类为已知既有失败；原始日志保留在仓库外，启动异常留待单独定位。

## macOS 独立凭据验收与 S3 路径编码（2026-11-21）

- [x] 使用独立的正式 Developer ID PKCS#12（含证书链）与 Developer 角色团队
  API 密钥，在 Linux amd64 和 macOS 15.7.7 arm64 分别执行 `package`、
  `notarize -wait`、`staple`、`archive`；全程不调用系统签名／公证工具代办。
- [x] 真实上传暴露 S3 `SignatureDoesNotMatch`：对象键含冒号，Go URL 默认路径
  编码与 S3 canonical URI 不一致。复用 AWS 字节编码并保持线上与签名路径一致；
  既有协议用例覆盖保留字符、空格、百分号和中文，独立 HMAC 验算在修复前失败、
  修复后通过。不记录临时凭据或带凭据的请求内容。
- [x] 两项 REST 公证均为 Accepted，日志 `issues: null`；相互按 ID 续查通过，
  没有重新上传。
- [x] 两份最终 ZIP 在 macOS 解压后通过严格签名、票据和 Gatekeeper
  `accepted / Notarized Developer ID`，主程序权限为 0755，传递前后 SHA256 一致。
- [x] 两来源最终 ZIP 解压产物的启动、按钮激活、文本编辑、下拉菜单与页面切换
  均通过；macOS 15.7.7 arm64／OpenGL／应用默认 1×。关闭按钮使窗口与进程退出，
  未取得进程退出码。
- [x] `go test -json ./... -count=1`：6261 项通过，无失败或条件跳过；命令包 race／vet、
  依赖校验及 macOS／Windows 工具编译通过。路径修复前，macOS 的 10 项签名与
  协议原生测试通过；修复后由上述 macOS 正式文件全流程验证上传。
- [ ] Windows 原生文件凭据与 NTFS 全流程本轮暂缓；目标编译通过，不作为原生验收。

## macOS 跨平台分发（2026-11-21）

- [x] 写入[分发设计](DesignMacOSDistribution.md)，明确共享签名、Developer ID
  策略、显式公证续查、票据装订、ZIP 权限与原生验收边界。
- [x] 抽取 iOS 共用的 PKCS#12／Mach-O／CMS／验签，实现 macOS 资源密封、
  Hardened Runtime 和 Apple 安全时间戳；保留现有钥匙串签名入口。
- [x] 实现 Notary REST JWT、S3 上传、状态／日志续查和任务收据；未知结果保留
  收据并要求先查 history，不自动重新上传。协议与失败路径使用合成服务验证。
- [x] 验证 Apple 票据签名、证书角色、链与 cdhash 后装订；ZIP 显式保存 Unix
  权限和票据，拒绝覆盖已有输出或写入输入 Bundle 内部。
- [x] Linux 生成的合成代码签名配合真实 Apple 时间戳，在 macOS 15.7.7 arm64
  通过系统严格验签；共用签名器生成的 iOS fixture 通过系统验签。合成身份不作为
  正式 Developer ID、设备安装或分发验收的证据。
- [x] 以正式 v0.8.1 Demo 作为独立参考，Linux 工具重新获取／验证／装订票据，
  生成 ZIP 后在 macOS 解压，通过严格验签、stapler validate、Gatekeeper
  `accepted / Notarized Developer ID`；此项不等同于新签名器已完成正式公证。
- [x] `go test -json ./... -count=1`：6261 项通过，无失败或条件跳过；最终修改后
  `go test ./...`、命令包 race／vet、`go mod verify` 和 Windows／macOS 工具编译通过。
- [x] 新签名器通过本机正式 Developer ID 的受控签名回调完成签名，不导出私钥或
  修改访问控制；macOS 原生严格验签、runtime、安全时间戳与指定要求通过。
  其 Linux ZIP 经既有 notarytool 路径提交后，公证任务
  `f1a0fef4-5100-43ec-89aa-dd1604a85ada` 为 Accepted；Linux 再装订、归档，
  最终 ZIP 在 macOS 解压后的严格验签、票据与 Gatekeeper 均通过。
  最终 ZIP 的窗口启动、按钮激活、文本编辑、下拉菜单与页面切换通过；
  macOS 15.7.7 arm64／OpenGL／应用默认 1×；关闭按钮使窗口与进程退出，
  未取得进程退出码。
- [x] 独立正式 PKCS#12／团队 API 密钥的 Linux 与 macOS 全流程已在后续完成，
  见上方“独立凭据验收与 S3 路径编码”；不再保留初期材料缺失的验收缺口。
- [ ] Windows 原生 NTFS 归档与签名运行待验收，本轮仅完成工具目标编译。

## Windows 全屏直接转最大化验证（2026-11-21）

- [x] 扩展既有`tests/window/gui/fullscreen`，核对直接最大化与普通窗口最大化的
  位置、尺寸一致，再还原时恢复初始普通位置；日志区分请求和实际状态及客户区几何。
- [x] Windows 10、Direct2D、1×下，Native／Integrated／None三种Chrome的自动
  场景全部通过，最终最大化及普通窗口恢复正确。
- [x] 临时调用跟踪确认：GOUI只请求一次Maximized；中间普通尺寸状态发生在一次
  `SetWindowPlacement(SW_SHOWMAXIMIZED)`内部，随后达到最大化。未发现额外的Normal
  请求，本轮保持平台实现；不将最终状态检查等同于瞬间无闪烁。
  [原生契约](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-setwindowplacement)
  定义显示状态和位置设置，未承诺原子呈现；此实测结论限于上述Windows环境。
- [x] 全仓`go test ./... -count=1`通过（6246项，无失败或条件跳过）；Linux/X11、
  Xfwm4、OpenGL、1×原有自动场景通过，Windows／macOS目标编译通过（macOS未运行）。

## Demo 设置行的矢量箭头（2026-11-21）

- [x] 将基础页可激活ListRow的尾部字符替换为16 DIP矢量Icon，资源在Demo初始化时
  创建并复用，颜色沿用MutedText；不改变ListRow控件、输入策略或框架API。
- [x] Linux/X11、Xfwm4、OpenGL下，1×亮暗主题及Sans／Serif不同字号、2×外观
  正常，鼠标与键盘激活反馈正常；`go test ./... -count=1`通过（6246项，无失败或
  条件跳过）。

## 版本分级与维护规范（2026-11-21）

- [x] Release补齐主／次／迭代版本的判定、修复依据、API增加与能力扩展的边界；
  维护范围按系列声明，单个迭代保持不可变，不默认维护全部历史分支或承诺固定年限。
- [x] 区分当前v0.x的演进规则、正式发布质量和v1以后Go模块兼容契约；双语README
  只保留简短承诺与规范链接。未改截图、程序、依赖、版本号或已有发布内容。
- [x] `go test -json ./... -count=1`：6246通过、0失败、0条件跳过；文档引用、
  规则一致性与差异检查通过。仅修改发布规范、双语README说明及本记录。

## README 三平台截图更新（2026-11-20）

- [x] 使用v0.8.1 / build 1正式程序重新截取：Windows／Direct2D为中文暗色基础
  控件页；macOS／OpenGL为英文亮色数据页、绿色强调色；Linux/X11／Xfwm4／OpenGL
  为阿拉伯文亮色图形页、紫色强调色，应用缩放均为1x。
- [x] 窗口内容使用默认1120×800尺寸，保留标题栏、窗口按钮与完整边界，只裁除
  桌面背景，不缩放或修改界面像素；Windows含原生1像素外框为1122×802，另两张为1120×800。
  关闭弹出菜单与诊断浮层、移开指针，逐张检查文字、图标和窗口边缘。
- [x] 替换三份PNG，同步双语README的版本、语言、亮暗、页面与替代文字；发布说明
  同步截图状态。不修改正式附件、标签、程序源码或历史资源测量。
- [x] `go test -json ./... -count=1`：6246通过、0失败、0条件跳过；三份PNG解码、
  原图裁切像素一致性、双语图片引用与版本标注、`git diff --check`通过。
  本轮应用与独立桌面已清理，改动保留未提交，交由维护者检查。

## v0.8.1 正式发布（2026-11-20）

- [x] main 合入后冻结 `a8c1dbde75abc6a0317e75126af0265767192e85`，构建工具和
  三平台正式 Demo 均来自该提交的干净 git archive；annotated tag v0.8.1 的远端
  peeled SHA 与候选一致。Demo 0.8.1 / build 1，NanoVG v0.0.16，无本地 replace。
- [x] Go1.25.8／no-cgo／trimpath／-s -w。冻结源码全仓非缓存测试6246通过、0失败、
  0条件跳过，82个有测试包，另154个无测试文件包；相关gui／ui／widgets／Software
  race和Demo／gui／ui／widgets／style／mlang的vet通过，`go mod verify`通过。
- [x] `GOOS=linux GOARCH=amd64 go build ./...` 仍因两个移动专用入口
  `tests/window/platform/mobile_start`、`mobile_surface` 缺桌面main失败：
  `runtime.main_main·f: function main is undeclared in the main package`。
  两目录从v0.8.0至候选未改，旧版BUILD-INFO已记录同一例外；排除它们及仅测试目录后，
  Linux／Windows／macOS的232／222／221个桌面包构建通过，未修改冻结源码或弱化测试。
- [x] 最终程序不通过DevServer验收：Linux amd64／X11／Xfwm4合成／Mesa23.2.1
  llvmpipe OpenGL、Windows10 19045 amd64／Direct2D、macOS15.7.7 arm64／OpenGL，
  均为1x。公共HUD核对实际后端；启动、按钮、单行提交／多行编辑／右键菜单、表格备注
  跨滚动条布局保持、隐藏后滚轮、全屏菜单定位与普通状态恢复、版本、UniformRows
  开关、DropDown／Switch及正常关闭通过。
- [x] Linux边缘缩放1120→1001→1121、退出码0；独立桌面使用本地XIM，未改用户设置。
  Windows原生最大化／恢复通过，Alt+F4后窗口与进程退出；未取得退出码，不宣称边缘
  拖动验证通过。macOS边缘缩放1120→1000、拖动滚动条和不同帧的圆环动画通过；关闭
  按钮使窗口与进程退出，未取得退出码。Cmd+Q未退出Demo，未列为通过的退出绑定。
- [x] Windows正式EXE的文件／产品版本0.8.1.1；未做Authenticode签名。
  macOS正式ZIP的plist为0.8.1／1，Developer ID／runtime／安全时间戳，公证
  `b42ba831-f032-4bf7-b15d-4651063d5680` Accepted；最终ZIP解压后的严格签名、
  票据、Gatekeeper Notarized Developer ID及上述交互通过。
- [x] 五份正式附件的名称、大小和服务端digest匹配；Draft下载与本地原件逐字节一致后
  发布并设为Latest，匿名公开下载再次通过SHA256SUMS和五份原件比较。
- [x] Go proxy解析v0.8.1，Origin Hash与候选一致；公开模块1128份Go源码与候选一致。
  模块归档按Go规则排除嵌套测试模块`platform/mobile/base/testdata/probe`的4份Go文件。
  独立消费项目无workspace／replace，README计数器和修复API使用Go1.24.13通过三目标编译。
- [x] 双语README、Demo说明、ReleaseV081和Roadmap同步正式入口，历史截图仍标v0.6.0；
  收尾仅改文档，不移动标签或替换附件。测试应用、本轮独立桌面及客户端会话已清理，
  用户应用、已有连接与未跟踪文件保留。

最终附件未重跑真实Retina／混合DPI、多显示器迁移、Windows OpenGL、完整三平台
后端视觉矩阵、复杂IME、原生拖放失败注入或移动设备流程；Direct2D严格旋转圆弧
像素等价仍为独立质量项。不扩大Linux ARM64桌面与移动端分发承诺。
完整构建来源、验证边界和文件摘要见Release的BUILD-INFO.md／SHA256SUMS。

发布地址：https://github.com/golang-gui/goui/releases/tag/v0.8.1 。

## v0.8.1 发布准备（2026-11-20）

版本定位：修复 v0.8.0 的弹层复用、桌面交互、滚动与绘制问题；必要的公共接口
变更集中说明迁移，不作为新一轮功能扩展发布。准备分支为 `pre-release/v0.8.1`。

- [x] Demo 更新为0.8.1 / build 1，九页导航保持；在基础／数据／窗口原页面补充
  等高行、滚动条布局、格式化Tooltip及全屏操作，八语言同步。
- [x] 双语README与[发布说明](ReleaseV081.md)列出修复和API迁移；公开下载仍指向
  已发布的v0.8.0，不提前发布新附件链接。原截图和资源测量保留其历史版本标注。
- [x] 准备分支 `go test ./... -count=1 -json`：6246项通过、0失败、0条件跳过；
  Demo／八语言资源逻辑测试与 `go vet ./example/demo/...` 通过。
- [x] Linux amd64／独立X11／Xfwm4合成开启／OpenGL／1x：等高开关及关闭后原像素
  恢复、表格留白与隐藏后滚轮、格式化Tooltip、全屏菜单定位与普通状态恢复通过；
  中文亮色及英文暗色切换通过。没有启动DevServer或修改用户桌面设置。
- [x] `CGO_ENABLED=0`／`-trimpath`／`-s -w`，通过构建工具完成Linux amd64、
  Windows amd64、macOS arm64 Demo预检；Windows文件／产品版本0.8.1.1，
  macOS预览包0.8.1／1。预览未签名，不作为冻结后的正式附件或原生三平台验收。
- [x] 维护者合入main后冻结候选，从同一源码重建正式三平台附件并完成原生操作验收。
- [x] macOS正式签名、公证及最终ZIP验收、Draft下载校验、正式tag／Release发布和
  公开下载复核已按[发布流程](Release.md)完成，结果见上方正式发布记录。

## 上层测试与原生排版集成分离（2026-11-18）

- [x] 检查 gui、ui、widgets、theme、icon 等共享层测试，将九个平台后缀文件及其
  原生排版入口迁出；具体后端统一由 `tests/integration/typography` 选择。
  正常的平台策略测试逐字节保持不变，跨平台 Software 离屏像素测试保留原位置。
- [x] gui 的分页私有状态、巨大坐标、销毁重入、完整上下文缓存、pending 状态和
  RenderWidget 视口断言保留为确定性契约测试；真实排版通过公开接口验证。
  未改生产代码、未导出私有状态、未增加 skip，断言对应关系见
  [Testing](Testing.md#原生排版跨层集成)。
- [x] 十一个原生集成测试覆盖 ListRow／ListRowGroup／TabBar、字体导航、复杂文本
  分页参考、接缝命中／选区／绘制、95,000 行末尾定位、九次宽度往返锚定、完整 RLO
  上下文宽度缓存，以及 input／nowrap／wrapped 首尾的 1x／1.25x／2x 光栅化。
  原有 1 DIP 锚定容差、0.05／0.1 DIP 几何容差及 8192 字节／1024 像素上限保留。
- [x] Go 1.25.8、Linux amd64／Pango／Software：定向、隔离已跟踪源码的全量测试、
  gui／textedit／ui／widgets／原生集成的 race，以及相关 vet（`-composites=false`）通过。
  原工作区 `go test ./...` 仍为基线相同的 23 条未跟踪旧测试／例程编译诊断。
  全量测试另有 11 项按平台／手动条件跳过，未计为验收通过；既有 platform/test
  会短暂开窗并占用 X11 剪贴板选择，测试结束后释放自身窗口和资源，本轮未改这些用例。
- [x] Windows amd64／macOS arm64 的 gui、textedit、widgets、ui 和原生集成测试
  可执行文件编译通过；原生运行未执行。本轮不修改平台实现，未额外运行独立窗口程序；
  无桌面集成的通过不代表窗口事件循环、桌面合成或 IME 验收通过。
- [x] 更新 AGENTS、Testing 及相关控件／编辑器设计中的当前测试路径；历史按日期的
  运行记录保留，原工作区未跟踪文件未修改。

## ListRowGroup 统一自然行高（2026-11-18）

- [x] 增加 `UniformRows()` / `SetUniformRows(bool)` 与声明式 `.UniformRows(true)`，
  默认 false，省略声明恢复 false；开关更新不替换行实例。
- [x] 按当次可用宽度测量可见直接 ListRow，采用最高自然高度；不改写行尺寸或权重。
  统一布局忽略行 MainWeight，不均分剩余空间，非行内容与嵌套组保留自身布局。
  关闭后恢复原自然测量与 MainWeight；内容、宽度、样式、可见性及成员变化复用既有失效。
- [x] 实现只涉及 widgets 布局与 widgets/ui 薄封装，不修改 gui／layout／platform。
  设计文档补齐最终分配、有限／无界宽度、溢出、嵌套隔离和语义边界契约，记录
  GTK4 SizeGroup／Box 与 Qt6 uniformItemSizes 的官方文档及采用范围。
- [x] 包内回归覆盖换行、隐藏最高行、动态内容、增删重排、开关恢复、尺寸属性、
  MainWeight、额外／不足高度、非行／嵌套隔离、有限最小宽度及无界宽度；
  正常事件分发验证加高区域、共享边界和尾部留白命中，快照使用实际分配与父级偏移。
  Linux Pango 另验证真实文字换行与字号变化后的缓存失效，不依赖桌面。
- [x] Go 1.25.8：已跟踪源码与本轮新增 Go 文件的隔离副本 `go test ./...` 通过；
  `go test -race ./widgets ./widgets/ui`、相关 vet（`-composites=false`）通过。
  原工作区 `go test ./...` 仍为基线相同的 23 条未跟踪旧测试／例程编译诊断，
  没有修改、迁移或跳过这些文件。Windows amd64／macOS arm64 的 widgets 包、
  测试可执行文件与 ListRowGroup 窗口程序交叉编译通过。
- [x] `tests/window/widgets/list_row_group -uniform -auto`：Linux X11、Xfwm4
  （compositor 开启）、Pango，Software／OpenGL 各 1x／1.5x／2x，共六组通过。
  各阶段使用正常鼠标事件点击行和按钮，核对动态尺寸、身份、语义及实际 Painter／缩放。
  原有默认连接／像素窗口 `-auto` 在 OpenGL／1x 通过；统一行高场景通过单独参数选择。
- [x] Linux OpenGL／1x 真实指针与截图确认：加高区域及共享边界附近点击分别命中本行，
  收窄后两行同步增高；内容及字号更新后重新计算，隐藏最高行后收缩；关闭后恢复
  48／93 DIP 自然高度，重新开启为 93／93 DIP。Basic 和 Modern 亮暗外观检查通过。
  首次长轮手工进程退出状态 143，不计正常关闭通过；重启后完成后续操作与断言。
- [ ] 本轮未执行 Windows／macOS 原生窗口及移动触摸验证；改动不涉及平台层，
  按本轮确认范围使用本地测试与交叉编译，不将交叉编译记为原生验收。

## Tooltip 格式文本（2026-11-18）

- [x] Tooltip 正文直接复用 Label 的显式格式前缀、命名样式、嵌套范围和错误回退；
  普通文案保持字面显示，格式源码可用 textformat.Literal 显式转义，没有新增公共 API。
  Widget.Tooltip 保留源字符串，SetTooltip 缓存显示文字，语义快照只读取纯文本。
- [x] 格式空文案不弹出空框；仅格式变化也使旧提示失效，重新等待 700 ms，底层 Popup
  继续复用。格式文字使用锚点样式环境，不增加 Tooltip 专属解析器或样式机制。
- [x] 新回归在旧实现上失败，修正后通过；覆盖格式／嵌套／未知样式／错误语法／转义、
  锚点与提示节点纯文本、仅格式更新、等待边界、资源复用及实际 UTF-8 排版范围。
  声明式修饰器覆盖源文、显式清空、恢复初始提示和控件身份。
- [x] Go 1.25.8：已跟踪源码的隔离副本 `go test ./...` 通过；
  `go test -race ./gui ./ui ./widgets/...` 与相关 vet（`-composites=false`）通过。
  原工作区 `go test ./...` 仍有基线相同的 23 条未跟踪旧测试／例程编译诊断，
  没有新增诊断，也没有修改这些文件。Windows amd64／macOS arm64 的 gui／ui
  及两个 Tooltip 窗口程序构建通过。
- [x] Linux X11、Xfwm4（compositor 开启）、Pango：Software／OpenGL 各
  1x／1.5x／2x，共六组原生自动通过；macOS 15 arm64、CoreText：Software／OpenGL
  各 1x／2x，共四组通过；Windows 10 amd64、DirectWrite：Software／Direct2D 各
  1x，共两组通过。逐组核对实际 Painter 和缩放，合计 12 组通过。
- [x] 真实指针与截图确认 Linux OpenGL／1x 的 Basic／Modern 亮暗提示格式、折行、
  声明式版本更新、清空与恢复默认值；example/temp 的格式 Tooltip 正确显示，未修改
  该例程。macOS OpenGL／1x、Windows Direct2D／2x 的 Modern 亮暗提示显示粗体与
  warning 颜色，点击目标正常计数，未被提示吞掉。
- [x] 单独保留失败：Windows Software／2x 自动检查报 `tooltip missing or stole focus`，
  同环境旧实现、旧窗口例程在同一检查失败；没有调整窗口尺寸、弱化断言或记为通过。
  Direct2D／2x 仅完成上述真实输入验收，没有执行该组自动用例。
- [x] 两个 Linux 长轮手工进程结束状态为 143；同一新版声明式窗口短轮关闭为 0。
  长轮的功能断言与截图已经完成，但不将其退出状态记为正常关闭通过。
- [ ] Windows OpenGL、多屏及跨屏 DPI 未执行；其余后端／缩放的真实指针外观未覆盖，
  不以自动矩阵或交叉编译代替这些验收。
- [x] 同步 Label、Tooltip 和语义快照设计文档；实现、窗口例程与验证记录独立提交。

## Popover 主体贴边与窗口实现归并（2026-11-18）

- [x] Cocoa／Win32 的全屏实现归入各自 window 文件；移动的声明逐字节一致，
  只补充 Win32 原文件需要的 errors 导入，不改变窗口状态、资源或回调行为。
- [x] Popover 以主体进行容纳、翻转、平移和尺寸约束，再按工作区剩余空间裁去
  不可见阴影占位；非模态 Bottom 仍排除锚点侧阴影。未增加平台定位偏移或公共 API。
- [x] 旧实现的四边贴合、仅阴影越界时不翻转、重开刷新裁剪回归失败；旧核心的
  独立全屏窗口回归明确在首菜单失败，主体局部 x 为 25，不能与屏幕左缘对齐。
- [x] 新增几何、正常输入命中、语义边界、负工作区、重开复用和原生取整断言。
  原有限宽测试按主体上限更新，保留滚动条和行宽断言；原向上弹出用例将锚点
  放低到主体本身越界的位置，继续保留原生阴影不得遮挡锚点的检查。
- [x] Go 1.25.8：tracked 源码与新增回归文件的隔离副本 `go test ./...` 通过；
  gui／widgets／ui 的 race、相关 vet（`-composites=false`）通过。
  原工作区完整测试仍为基线相同的 23 条未跟踪旧测试／例程编译诊断，没有新增诊断。
  Windows amd64／macOS arm64 的 platform／gui／ui／widgets 及全屏窗口程序构建通过。
- [x] Linux X11、Xfwm4 4.16.1（compositor 开启），Software／OpenGL 各
  1x／1.5x／2x、三种装饰共 18 组通过；Windows 10 amd64，Software／Direct2D
  各 1x／2x、三种装饰共 12 组通过；macOS 15 arm64 裸可执行文件，Software／OpenGL
  各 1x／2x、三种装饰共 12 组通过。逐组核对实际 Painter／缩放与首菜单主体原点；
  macOS None 的 zoom／miniaturization 按既有能力记为不适用，其余全屏流程均执行。
- [x] 真实指针及截图确认：Linux OpenGL／1x 的 example/temp 全屏 File 菜单、
  DropDown 和 Tooltip 主体可贴左边缘，选择 Item2 生效，Normal 恢复正常；
  Windows Direct2D／1x、macOS OpenGL／1x 的 Integrated 全屏首菜单均贴左边缘，
  菜单动作命中及 Normal 恢复通过。例程只运行验证，没有修改其源码。
- [ ] 多屏、跨屏 DPI、Windows OpenGL 和其余后端／缩放的真实指针外观未执行；
  原生自动矩阵不替代这些人工场景的验收。
- [x] 完成提交整理；文件归并与主体贴边修复分别提交。

## 全屏呈现与窗口可用区域（2026-11-18）

- [x] 明确 WorkAreaAt 随实际窗口呈现变化：普通／最大化使用桌面工作区，
  全屏使用该窗口占用显示器的全屏可用区域；Position(nil) 与 SetPosition(nil)
  使用相同的当次原点，不增加屏幕查询公共 API 或 GUI 坐标补偿。
- [x] 旧实现的独立窗口回归确认：Linux 全屏区域仍扣除桌面保留区域；
  Windows／macOS 的全屏请求返回不支持。保留失败预期与原生独立查询断言。
- [x] 补齐 Windows 样式／普通位置保存恢复、原生几何观察、全屏边框和 DPI 接入；
  macOS 按原生通知处理转换、重复目标、失败及全屏辅助弹层；Linux 修正全屏
  区域并在退出隐藏时重提此前观察到的全屏／最大化模式。
- [x] Go 1.25.8：tracked 源码与本轮新增 Go 文件的隔离副本 `go test ./...` 通过；
  workarea／X11／gui／ui 的 race、相关 vet（`-composites=false`）通过。
  原工作区完整测试仍为基线相同的 23 条未跟踪旧测试／例程编译诊断，无新增诊断；
  未修改、移除或迁移这些文件。
- [x] Windows amd64 与 macOS arm64 的 platform／gui／ui／widgets 及受影响窗口
  程序构建通过。额外尝试 `go build ./...`，因已有 mobile_start、mobile_surface
  桌面占位包没有 main 而失败；这两个目录本轮没有改动，不将该命令记为通过。
  WinAPI placement ABI／无效句柄、Win32 全屏样式／范围原生测试及 Cocoa 包测试通过。
- [x] Linux X11、Xfwm4 4.16.1（compositor 开启），Software／OpenGL 各
  1x／1.5x／2x、Native／Integrated／None，共 18 组窗口回归通过。
  保留桌面顶部区域时，旧实现的全屏查询仍扣除该区域，新实现使用完整显示器。
- [x] Windows 10 amd64，Software／Direct2D 各 1x／2x、三种装饰共 12 组通过；
  macOS 15 arm64 裸可执行文件，Software／OpenGL 各 1x／2x、三种装饰共 12 组通过。
  逐组核对实际 Painter 与缩放；覆盖重复全屏、普通位置恢复、最大化转全屏、
  全屏最小化后 Show、隐藏后 Show，以及快速反向目标。macOS 另验证实际全屏通知
  内请求 Normal，待原生完成后退出；允许尚未进入全屏的请求被最后目标合并。
- [x] macOS None 不具备原生 zoom／miniaturization 能力，对应分支明确记为不适用，
  其余全屏流程均执行。三平台 Integrated／1x 的真实指针验收通过：进入全屏、
  长菜单切短菜单、Esc 关闭、Normal 恢复；Linux／macOS 使用 OpenGL，Windows 使用
  Direct2D，菜单主体紧贴菜单栏，没有桌面保留区造成的额外退避。
- [ ] 多显示器、跨屏 DPI／显示器拓扑改变、带相机安全区域的显示器、原生全屏失败
  回调注入、Windows OpenGL 尚未执行；本轮结果不覆盖这些场景。
- [x] 完成审阅，按原生绑定、平台实现、窗口回归和契约文档独立提交。

## Popover 隐藏失效与迟到尺寸通知（2026-11-17）

本轮在不改变公开 API、原生资源归属和 Painter 的前提下，检查隐藏缓存及锚点迁移路径。
契约补充见 [DesignSharedPopover](DesignSharedPopover.md#隐藏期间的失效与原生通知)。

- [x] 复现 ApiBox HTTP 保存后样式更新触发空闲共享缓存定位错误；确认保存成功，
  后续下拉仍能复用资源。另复现隐藏普通 Popover 的 SizeEvent 使用旧快照提交位置。
- [x] 隐藏样式更新只标记失效，推迟工作区查询、内容测量和原生尺寸操作至 Show；
  迟到 SizeEvent 保留实际尺寸与待布局状态，不按旧快照定位。
- [x] 检查 SetAnchor、内容／样式／位置／Placement 更新、共享归还与迁移、隐藏帧、
  原生通知和关闭重入路径；同类改动集中在 measureAndSize 与 reposition 的状态判断。
  可见样式更新仍调整尺寸，真实工作区查询错误仍报告，资源归属和输入路径保持原契约。
- [x] 修正前七种隐藏状态及隐藏尺寸通知回归失败；修正后通过。新增配置失效、最新
  样式重开、同 Surface 复用／跨 Surface 重建、可见尺寸更新与查询失败断言。
  原有两项替身分别补齐 visible 状态、原生创建实际尺寸并走正常 Show，保留原尺寸
  权威性、创建前旧样式缓存和释放后重建断言，没有删除断言或扩大跳过。
- [x] 新增 -verify-invalidation：九阶段检查可见样式更新、隐藏内容、空闲共享缓存、
  锚点卸载重挂和后续复用，隐藏阶段无测量、绘制或 popup layout 日志。
  旧核心的 X11/OpenGL 1x 负对照明确在 stage=2 失败：隐藏更新仍执行测量或绘制。
- [x] Go1.25.8：tracked 源码与本轮两个新增 Go 文件的隔离副本 go test ./... 通过；
  gui/widgets/widgets-ui/ui/dev race、相关 vet（-composites=false）通过。原工作区
  go test ./... 仍为基线同样的 23 条未跟踪旧例程／旧测试编译诊断，无新增失败。
  未清理或迁移无关测试；原工作区测试未产生额外文件，已有产物原样保留。
- [x] Linux X11（OpenGL 使用软件光栅化），
  Software/OpenGL 各 1x/1.5x/2x：invalidation、reuse、anchor 各六组，共 18 轮通过。
  逐组解析 TRACE，普通／共享缓存各创建一次、最终释放一次；原有 60 次正常输入
  交替、原生首帧像素和两窗口迁移回归继续通过。
- [x] Windows amd64，Direct2D/Software 各 1x/2x，三类用例共
  12 轮通过，资源身份与创建／销毁计数正确。Windows 与 macOS arm64 的相关 GUI
  逻辑测试在各自原生主机运行通过，两个平台的窗口用例与 GUI 测试可执行文件编译通过。
- [x] macOS arm64 原生补测：裸可执行文件、CoreText，
  Software/OpenGL 各 1x/2x，invalidation、reuse、anchor 共 12 组原生自动回归通过。
  每组核对实际后端、Root/Popup/Painter 身份与创建／销毁配对，无跳过或 popup layout
  错误；复用用例每组 60 次正常鼠标／Esc 输入，透明／不透明原生表面检查均通过。
  与前面 Linux、Windows 合计 42 组矩阵验证通过，无需追加实现修改。
- [x] 同一 macOS、CoreText，Software/OpenGL 各强制 1x/2x，通过真实鼠标／Esc
  输入和桌面截图完成窗口外观验收：
  Menu 3→Menu 1、输入框右键菜单、下拉选择 Choice 2-2、Tooltip 2、独立 Popover
  宽内容→Small，以及独立 Popover 与共享菜单共存均通过。
- [x] Software/OpenGL 各 1x 注入 3 秒绘制延迟，分别观察
  大菜单→小菜单、独立宽内容→Small：等待阶段无旧内容，完成后仅显示当前内容，
  尺寸和位置正确。截图结论限于采样时刻，不覆盖所有合成帧。
- [x] macOS 七次窗口运行的资源检查通过：
  断言共享／独立 Root、Popup、Painter 各创建一次、最终释放一次；共享认领保持
  同一组资源身份，无 popup layout 错误，无需追加实现修改。
- [x] ApiBox cmd/apibox/main.go 在隔离数据、项目目录与临时 workspace 中复验：
  GET 改 POST → History Tooltip 显示并关闭 → Save Success → 下拉再次打开，
  持久化文件的 method 为 POST，控制台无 popup layout 日志。未修改应用源码；
  SourceView 依赖使用前轮仓库外的 API 适配副本。
- [x] 记录未执行：Windows OpenGL、真实混合 DPI 多屏迁移和其他驱动／合成器。
  本轮 Mac 交互入口为 transient_popup 窗口用例，未追加 ApiBox 的 Mac 应用流程；
  未把跨平台编译或无桌面逻辑测试算作这些场景的原生窗口通过。

## Popover 与 SharedPopover 收敛（2026-11-17）

本节替代下方 2026-11-16 的独立共享 Root 结构；历史原生证据仅代表当时源码。
确认的接口、资源迁移、共享槽及重入规则见 [DesignSharedPopover](DesignSharedPopover.md)。

- [x] 写入两个公开概念、SetAnchor、当前 Surface 归属和缓存/客户端隔离设计。
- [x] 实际宿主统一为普通 *popover，移除 popoverHost/sharedPopoverHost 及 Root 回指，
  IME、模态、拖放恢复识别普通 Popover。共享槽仅包含缓存和协调状态，不实现 Root。
- [x] 普通实例同 Surface 换锚点保留 Root/Popup/Painter，跨 Surface 释放重建并重新登记；
  锚点卸载只 Hide，隐藏资源由 Surface 最终清理。SharedPopover 迁窗改用目标缓存。
- [x] 普通与缓存实例共用几何准备、实际尺寸查询、呈现失效和首帧流程；本轮未改动
  platform/Painter 后端，保留已有 GLX、DirectComposition 及三平台原生几何修正。
- [x] 新增同/跨 Surface 锚点、卸载重挂、源 Surface 销毁隔离、准备失败保留资源、
  锚点循环及共享目标缓存回归。普通/共享首帧像素回归均覆盖同步/异步通知和
  1x/1.5x/2x。旧尺寸替身明确区分请求与实际观察，原绘制顺序测试按统一 Show 契约更新。
- [x] 卸载回调销毁 Surface 的增强断言在修正前失败：回调未退出已释放原生资源。
  Popover 内容变更安全退出后再清理；跨宿主释放先卸载绘制资源再 Destroy Painter。
- [x] Linux X11（OpenGL 使用软件光栅化），
  Software/OpenGL 各 1x/1.5x/2x，共六组 -verify-reuse 和六组 -verify-anchor 通过。
  每组复用检查含原生透明/不透明各 16 次尺寸/资源/首帧像素断言、六控件 60 次正常输入。
- [x] Windows amd64，Direct2D/Software 各 1x/2x，共四组
  -verify-reuse 和四组 -verify-anchor 通过。两平台合计 20 次窗口程序运行，逐组解析
  TRACE：共享切换仅一个 Root/Popup/Painter，60 次认领后销毁一次；迁移用例普通
  同一 Root 两次原生创建，两个共享 Surface 各一个缓存，最终恰好四次释放。
- [x] Windows Direct2D 1x 的 3 秒诊断绘制延迟：共享 Menu 3→Menu 1、独立不透明
  Popover 宽内容→Small，等待阶段无旧文字，之后内容正确。真实鼠标选择 Choice 2-2、
  Tooltip 2、输入框右键菜单与独立普通 Popover 共存通过。注入仅在仓库外生成的 Go overlay。
- [x] ApiBox cmd/apibox HTTP 方法列表与 URL 右键菜单原生输入交替 24 次，3394 次
  原生像素/几何采样稳定且始终一个句柄。使用隔离数据目录和临时 workspace 中的
  SourceView v0.6.0 适配副本；未修改应用文件、模块缓存或外部依赖仓库。
- [x] Go1.25.8：gui/widgets/dev 全包及 race、相关 vet（-composites=false）通过。
  tracked 源码加本轮新增文件的隔离副本 go test ./... 通过；原工作区仍为基线同样的
  23 条未跟踪旧例程/旧测试编译诊断，无新增诊断。未删除、跳过或迁移无关测试。
- [x] Windows amd64/macOS arm64 的窗口用例、Demo 及 gui/widgets 测试可执行文件
  交叉编译通过。macOS 原生窗口验证未执行，
  未把此前版本的运行记录或本轮编译算作本轮原生验收。
- [x] Windows OpenGL 本轮仍在主窗口 Painter 创建时报 can not choose useful pixel format，
  不算原生通过。真实混合 DPI 多屏迁移、其他驱动/合成器仍不由当前矩阵承诺。
- [x] 人工窗口正常退出，Windows 退出 0、两份 Root 最终各释放一次。
- [x] 完成最终审阅，按设计、核心实现、窗口回归和验收记录独立提交；核心提交的
  暂存副本相关包测试通过，最终所有 Go 源码及模块文件与全仓测试通过的隔离副本一致。

## SharedPopover 与真实共享 GUI 宿主（2026-11-16）

本节替代下面旧方案的“仅共享物理 Popup/Painter”设计；旧验证结果仅说明当时的断言范围，
不能证明真实首帧正确。当前契约见 [DesignSharedPopover](DesignSharedPopover.md)。

- [x] 写入确认的 API、唯一 Root、生命周期、重入、输入目标及首帧设计。
- [x] 实现 NewSharedPopover，普通 Popover 与共享客户端并列；唯一私有宿主复用
  popoverHost 机制。Hide 保留一份挂载树，换内容卸载；消费者与声明式现有路径迁移。
- [x] Surface.Popovers 改为当次显示的 PopoverTarget，失效目标拒绝输入；dev 同步迁移。
- [x] GLX 帧外资源初始化、创建/更新/销毁及 RenderImage 使用同 Context 的固定 pbuffer。
  FBConfig 明确要求 pbuffer 支持，不为已失效宿主另建清理目标。
- [x] 相关包回归、新客户端/目标隔离回归通过。原生旧 Painter 负对照在首帧完整坐标断言
  明确失败（81×36 的红角标出现在 y=10，独立预期 y=11），保留负对照日志。
- [x] Linux X11（OpenGL 使用软件光栅化），Software/OpenGL
  各 1x/1.5x/2x：原生两种表面各 16 次含帧外资源操作及首帧逐像素断言通过；每组
  六控件 60 次正常输入交替通过。观察 overlay 同时记录 Root/Popup/Painter 身份。
- [x] 最终原生组合共 14 组：Linux X11 Software/OpenGL 各 1x/1.5x/2x；Windows amd64
  Direct2D/Software 各 1x/2x；macOS arm64 Software/OpenGL
  各 1x/2x。每组两种原生表面各 16 次尺寸/资源/同步绘制检查、六控件 60 次交替通过。
  逐组解析日志断言仅一个 Root/Popup/Painter 身份、创建一次、最终销毁一次。Linux
  额外逐像素检查每组 32 个原生首帧，GLX 创建失败作用域复核后再跑 OpenGL 1x/2x。
- [x] Windows Direct2D 1x 的 3 秒慢绘制注入真实复现旧菜单残留；隐藏清屏的单独原型
  仍失败。由 Painter 解除旧 DirectComposition 内容、提交并等待处理，完成新帧后再
  挂接；Software 的原生上传复用同一失效能力。保留修正前/后截图和失败原型记录。
  GUI 回归断言显示前像素已清除，失效失败不 Map、不发 Closed，并原样保留错误；
  清除期间取消不得留下孤立可见窗口。Windows COM vtable 的真实 ABI 回调覆盖
  detach/commit/wait 顺序和逐项失败，原生运行通过，不依赖桌面或真实 DWM 对象。
- [x] macOS OpenGL 1x 以同一 3 秒注入检查大小菜单切换：等待期间无旧内容，随后
  正确显示当前菜单。真实鼠标选择列表第二项、Tooltip、输入框右键菜单、普通 Popover
  与共享菜单共存均通过；资源日志始终为同一共享 Root/Popup/Painter，独立 Popover
  单独创建。验证程序提供 go generate 的 GOUI_VERIFY_SLOW_MS 可复查入口。
- [x] ApiBox cmd/apibox 的 HTTP 方法列表与 URL 右键菜单经 XTest 原生输入交替 24 次，
  3438 次原生像素/几何采样未出现几何或可见内容位置跳动，始终同一原生句柄。
  数据目录用仓库外 Go overlay 隔离。其 goui-sourceview v0.6.0 使用旧 API，集成时在
  临时 workspace 的依赖副本中迁移字段和构造函数；没有修改应用文件或模块缓存。
  旧依赖需独立升级，见 DesignSharedPopover 的迁移说明。
- [x] GUI/widgets/dev、OpenGL/Software/X11 的 race 通过；相关 vet（-composites=false）
  及 Windows amd64/macOS arm64 的 Demo、受影响窗口程序编译通过。仅按已跟踪文件及
  本轮新增文件组成的隔离副本执行 go test ./... 通过；原工作区同命令仍为基线的 23 条
  未跟踪旧例程/旧测试编译诊断，无新增诊断。未删除、跳过或迁移这些无关用例。
- [x] 最终审阅修正公共宿主 Reset 遍历的 Root 身份比较；新增回归经正常 DispatchEvent
  建立父/子自定义控制器的按压状态，普通/共享两种宿主在修正前均失败、修正后通过。
  再跑完整隔离测试、相关 race、Windows/macOS 编译及 Linux Software/OpenGL 1x
  各 60 次切换通过，资源身份仍唯一、最终销毁一次。
- [x] macOS 人工窗口正常退出并记录 DESTROY PASS。
- [x] 完成最终审阅，按设计文档、GLX、原生几何/呈现、GUI/API/消费者及验收记录
  拆分独立提交。原生接口提交的暂存副本 go test ./... 通过；最终暂存的 1082 份 Go
  源码及模块文件逐一与完整测试通过的隔离副本比对一致。

Windows OpenGL 在主窗口 Painter 创建时报告 `can not choose useful pixel format`，
该后端未完成原生验收，不算通过。真实混合 DPI 多屏迁移、所有驱动和合成器扫描时刻
不由上述矩阵承诺。全仓既有排版/像素测试会生成 PNG，隔离副本承接了本轮完整重跑产物。

## 共享浮层的几何与首帧修正（2026-11-16）

- [x] 检查 X11／Win32／Cocoa 的 Popup、Software／OpenGL／Direct2D 呈现，以及
  Android／iOS 工厂（均明确不支持 Popup）。共性修正位于 GUI 共享宿主，不按平台为
  菜单或下拉框添加坐标补偿。平台新增 ClientSize 实际尺寸查询及 Repaint 同步绘制分发。
- [x] 瞬态 Show 在隐藏阶段细化布局、确认实际 DIP／像素尺寸并定位；隐藏移动改变
  backing scale 时重新定尺。显示成功、枚举和模态归属提交后同步处理首帧；原生绘制
  上下文尚在分发时禁止重入借用，帧回调取消／销毁不会返回成功。资源仍由同一窗口持有。
- [x] X11 用查询回复 serial 排除更旧的排队 ConfigureNotify；Win32 在 WM_PAINT 内
  同步绘制。macOS Software 原生用例发现首次 NSView display 未调用 drawRect：
  实测 NSWindow.display 建立 backing layer 后，同步 layer.displayIfNeeded 才进入
  正确 CGContext。按该原生流程修正，并 retain 原生对象跨越重入；保留失败记录。
- [x] Windows 复核发现 Popup 请求采用 owner scale，尺寸／指针原先采用本 HWND scale。
  统一为 owner DIP，ClientSize 同步指针缓存；Popup WM_DPICHANGED 仅报告实际尺寸，
  保留显式几何。真实 HWND 消息回归在关闭该分支的负对照中，将 80×35 改成了 153×82，
  明确失败；修正后 Direct2D／Software 各 1x／2x，两种表面全部 DPI PASS，且各自再次
  完成 60 次交替弹出。此消息注入不修改系统 DPI，不视为真实混合 DPI 多屏迁移通过。
- [x] 新回归在旧实现上明确失败（初始内容未 Arrange）；修正后同步／异步／无新通知、
  1x／1.5x／2x、右下边缘大小交替、移动改变 scale、首帧像素、语义边界、查询失败、
  不收敛、卸载／关闭／销毁及原生绘制重入断言通过。原生命周期测试计数改为保留每次
  Show 的 Begin／End，并继续断言 Hide 不销毁缓存、owner 最终恰好销毁一次。
- [x] 窗口例程增加 -verify-reuse：两类原生 Popup 各 16 次查询／重绘，六个菜单／
  列表控件经普通 DispatchEvent 交替 60 次，并在普通位置和工作区右下方移动测试窗口。
  断言当次已有布局、重开已有同步首帧、下一轮几何稳定；普通人工操作入口继续可用。
- [x] GUI／widgets 包测试及 GUI／widgets／X11 的 race 通过；Linux X11 定向回归、涉及包 vet
  （-composites=false）通过。Windows amd64／macOS arm64 受影响目标交叉编译通过；
  macOS Cocoa／AppKit／QuartzCore 及窗口用例 vet 通过。
  Windows 窗口用例单独 vet 通过；Windows 包内完整 vet 的既有诊断另列于下方。
- [x] 工作区 go test ./... 已执行，失败来自原有未跟踪旧例程／测试的 Window 管理 API
  调用和 ui/window_lookup_test.go 的旧字段；用 HEAD 覆盖本次改动、移除本轮新增文件
  的只读 Go overlay 执行全仓编译，得到相同 23 条编译诊断。未修改这些用例或删除断言。
- [x] 最终源码完成下表 12 组窗口复跑，全部通过原生两种表面各 16 次查询／绘制、六个
  控件 60 次交替及普通／右下位置移动后的重开断言。Linux 额外通过生成的观察 overlay
  核对 60 次借用始终同一 Popup／句柄／Painter，创建一次、owner 退出销毁一次。
- [x] Windows Direct2D／macOS OpenGL 的 1x 真实鼠标补验：长短菜单切换、打开十项
  列表、Esc、选择第二项及其它控件选择隔离；截图和操作日志保留。边缘移动由上述
  自动程序的 SetPosition 场景覆盖；未用静态截图冒充首帧时间或 compositor 扫描验证。
- [x] 两端人工窗口正常退出，Windows exit=0、macOS DESTROY PASS。
  全仓包含会向源码目录写图片的既有排版用例，相关产物不纳入源码。

最终窗口矩阵：Linux amd64／X11（OpenGL 使用软件光栅化），Software
1x／1.5x、OpenGL 1x／2x；Windows，Direct2D／Software 各
1x／2x；macOS arm64，Software／OpenGL 各 1x／2x。缩放为 GOUI_PLAT_SCALE
进程配置，不修改桌面系统设置。Windows amd64、macOS arm64／amd64 编译通过，
macOS amd64 未原生运行；回归在 HEAD overlay 下仍失败，修正源码下通过。

未通过／未覆盖：Windows OpenGL 在主窗口 Painter 创建阶段报
“can not choose useful pixel format”，尚未进入 Popup；Android／iOS 的 no-cgo 裸编译
分别被 purego 的 cgo 动态库符号和 iOS cgo 要求阻塞，不将其记为移动构建验证通过。
两端 Popup 运行验证不适用。Windows 交叉 vet 有既有 dragdrop／window 的 unsafe.Pointer
诊断，未按完整 vet 通过记录。真实混合 DPI 多屏迁移仍未验收，scale 改变由包内替身覆盖。

设计、官方契约和参考框架版本见 [DesignPopup](DesignSharedPopover.md)。

## v0.8.0 正式发布（2026-11-15）

- [x] PR #113 合入 main 后冻结 `bc47eb006836fce9fed3cfe695f6345995513199`，annotated tag v0.8.0 的远端
  peeled SHA 一致。Demo 0.8.0 / build 1，构建工具与三端程序均来自候选 git archive。
- [x] Go1.25.8／no-cgo／trimpath／-s -w，独立 Xvnc :180／Xfwm4 4.16.1 合成桌面，
  全仓非缓存 5816 pass／11 原 skip／0 fail；Demo 及 style／gui／ui／widgets／mlang
  相关 race、vet 通过。Go1.24.13 三目标 Demo 编译通过，不以编译代替原生验收。
- [x] 三目标全量 build 的两个既有移动目录缺桌面 main 例外保留，排除后 211／204／202
  个桌面包构建通过。原工作区 `go test ./...` 退出 1，旧未跟踪例程／测试及
  ui/window_lookup_test.go 编译诊断与准备阶段相同，无新增。干净归档全仓通过。
- [x] 最终附件真实输入、不使用 DevServer 或观察 overlay：Linux amd64／Xvnc／
  Xfwm4／Mesa llvmpipe OpenGL 1x；Windows10 19045／Direct2D 1x；macOS15.7.7
  arm64／OpenGL／默认原生缩放（无 GOUI override，逻辑单位为 AppKit point）。
  HUD 核对实际后端；启动、按钮、文本输入提交、三击第三按下即选行、上下整行
  拖选、五种表格边框、备注和连续树选区保持、末行完整、菜单／下拉、边缘缩放
  恢复、基础页底部版本／Switch／DropDown／行操作及关闭通过。Windows 原生退出 0。
- [x] Windows VersionInfo 0.8.0.1，EXE 摘要与本地相同，未做 Authenticode；
  macOS Developer ID／runtime／timestamp，公证 4147ea42-173d-4fb8-b9bf-ddca94023432
  Accepted；最终 ditto ZIP 解压后 0.8.0／1、严格签名、票据、Gatekeeper
  Notarized Developer ID 和实际窗口操作通过，ZIP 回传摘要一致。
- [x] BUILD-INFO、SHA256SUMS 与双语 Release Notes 完成；五附件服务端 digest、
  Draft 下载和原件比较通过。正式版本设为 Latest，匿名公开下载、哈希与字节比较通过。
- [x] Go proxy 解析 v0.8.0，Origin Hash 与候选一致；公开模块 1067 份 Go 源文件与
  冻结归档一致。独立 README 计数器消费项目在 Go1.24.13 下，关闭 workspace、
  无 replace，Linux／Windows／macOS 三目标编译通过。
- [x] 双语 README 下载入口与 Demo 说明同步，本记录和 Roadmap 更新；旧截图继续
  标 v0.6.0。文档收尾不改动已发布标签或附件。代码改动已在发布前冻结。

最终附件未重跑 Software／2x、Windows OpenGL、混合 DPI／Retina 像素、全量
IME／DnD、Linux ARM64 桌面或物理移动设备，不补写为通过。准备阶段更广的状态、
列宽／树横滚和多语言检查仍作为独立证据保留，不代替最终程序的本节验收。
驱动首轮的 xdotool LF、持有输入时换页、远端旧帧等问题已保留截图并串行复跑；
Go1.24 的 go list 未输出可选 Origin，另取公开代理 info 并逐文件核对模块源码。
所有发布二进制保持原字节，不为诊断修改源码或注入观察代码。

证据与产物：`/data/xuyang8/goui-release-v080-osbiq391`，含测试／构建／签名／公证日志、真实输入截图、
Draft／公开下载原件及消费项目。专用 Xvnc／WM／总线和辅助进程已停止；Windows
临时任务已删除，VNC／RDP 持有输入及本轮连接已释放；已有 SSH、用户应用和未跟踪
文件保留。原工作区既有 Typography 测试刷新未跟踪 PNG，未提交这些产物或仓库外脚本。

发布地址：https://github.com/golang-gui/goui/releases/tag/v0.8.0 。

## v0.8.0 Demo 与发布准备（2026-11-15）

本阶段在 `pre-release/v0.8` 准备版本、例程、测试和文档，基线为
`538ed4fa2d677249094eb2891dbd3b1497e53bc3`，比较版本 v0.7.0。
由维护者发起合入 main 的 PR；合并后再冻结候选 SHA、重建并验收正式分发附件。
本节的预览验证不代表已经发布，迁移和后续门槛见 [ReleaseV080](ReleaseV080.md)。

- [x] Demo 配置与基础页底部版本值更新为 0.8.0 / build 1，保留九页及原基础布局。
  数据页新增五种表格外观、明确 MinWidth、完整所属 Part 样式、树 RowStyle／
  RowInsets、长叶子与连续选区。表头说明移到 Tooltip，滚动条与分割线留出 8 DIP。
  八语言说明和文本三击／整行拖选提示同步更新，不改变用户模型及状态归属。
- [x] 独立样式回归覆盖明暗两类、五种边框组合及表头／滚动条／选区状态；已有语言
  保持用例增加外观模式。双语 README 区分当前源码与公开 v0.7.0 下载，旧截图仍
  标为 v0.6.0。按 Go1.25.8／CGO_ENABLED=0／trimpath／-s -w 重测计数器与 Demo
  体积，Windows 含 GUI／图标／版本资源；旧内存数字仅标为历史参考，本轮未重测。
- [x] 基线归档加本次明确文件的隔离源码，执行非缓存 `go test -count=1 -json ./...`：
  **5816 通过／11 既有跳过／0 失败**。`go test -race ./example/demo/...` 与
  `go vet ./example/demo/...` 通过，`go mod verify` 及同源 cmd/goui 构建通过。
  最终代码和配置逐字节核对与测试快照一致，临时观察 overlay 不进入源码和普通构建。
- [x] 原工作区执行 `go test ./...`，退出 1：既有未跟踪旧平台例程／测试和
  `ui/window_lookup_test.go` 编译失败；首尾两次诊断集合一致，无新增或删除。
  保留旧文件和有效断言，未将环境跳过、编译失败计为通过。
- [x] 同源 CLI 的 Linux amd64、Windows amd64、macOS arm64 Demo 预览构建通过。
  三目标 `go build ./...` 均被既有 `mobile_start`／`mobile_surface` 窗口程序缺少
  桌面 main 阻塞；未改动基线可独立复现。排除这两个移动专用入口及无生产源码的
  测试目录后，211／204／202 个桌面包分别构建通过，保留全量失败日志。
- [x] 正常平台输入、不使用 DevServer：Linux amd64／独立 Xvnc :180／Xfwm4／
  OpenGL 1x，Windows 10 19045／Direct2D 1x，macOS 15.7.7 arm64／OpenGL 1x。
  只读快照与实际 Painter 日志 overlay 核对五种边框、备注编辑选区、相邻列手调、
  收缩至最小后横滚、恢复视口自动分配、树横滚后短行命中、排序备注身份、末行
  完整可见、八语言／明暗／F5 状态保持。三击第三次按下即选行，继续向上／下
  整行拖选、单行全选、编辑提交、撤销重做，以及底部版本／Switch／DropDown／
  整行操作隔离、基础按钮／滚动和原生窗口缩放恢复均通过。
- [x] 三平台另用不含 overlay 的普通预览补测启动、基础按钮、文本输入提交、
  表格菜单切换及滚动。Windows 实际文件／产品版本为 0.8.0.1，Mac Info.plist
  为 0.8.0／1；Mac 预览仅 ad-hoc 签名，未使用 Developer ID 或请求公证。

验证过程的首轮失败保留在证据目录：独立 X11 误继承 fcitx、Mac 临时 Bundle ID
与应用 ID 不符、Windows 观察文件读写冲突、过期快照／不足的快照等待、单次撤销
分组假设、滚轮命令参数上限、虚拟化 overscan／末行索引和 Win32 可见内容外的
原生缩放边界。分别核对原因并修正仓库外驱动／观察层后复跑，不将这些失败当作
框架通过结果。视口变化后的列宽按现有自动分配契约检查，不承诺永远保持手调像素值。

未执行：正式 main 候选冻结、最终附件重建与完整验收、Developer ID／公证／
Gatekeeper、标签／Draft／发布／公开下载与 Go proxy 消费验证。本轮没有重新执行
Windows OpenGL、Software／2x、混合 DPI／Retina、全量 IME／DnD、移动设备或
Linux ARM64 桌面验收；不扩大发布目标。Linux ARM64 pipe／poll 首个编译阻塞
已由 PR #111 修正，专项原生验收仍未完成。

证据目录：`/data/xuyang8/goui-v080-prep-mp571lsl`，含源码文件摘要、预览摘要、
全仓／race／vet／构建日志、原生输入结果、截图及失败复跑记录。所有 Python／
PowerShell 驱动位于仓库外，不纳入提交；已有 Typography 测试刷新原未跟踪 PNG。
本轮测试窗口已关闭，专用 Xvnc／WM／总线及辅助进程已停止，Windows 四个临时
计划任务已删除；两个远端桌面连接及持有输入已释放，原有 SSH 和用户应用保留。

## 控制器类型化输入与即时连续按下（2026-11-14）

- [x] ClickInfo 在真实 Down 立即报告 Count、局部 DIP 坐标、按钮和 modifier；
  连续次数可为 1、2、3、4……，不延迟已完成单击。Released 只代表真实抬起，
  Clicked 代表完成点击，Canceled 报告取消原因，PressedChanged 只报告外观状态。
  删除重复的旧完成接口，不伪造取消时的输入坐标；Button／UI OnClick 业务信号不变。
- [x] Motion／Drag／Wheel／ContextMenu 和 UI OnContextMenu 使用类型化信息，
  EventContext 继续承担同步传播控制。Drag Begin 保留原始按下信息，阈值 Move
  在同一分发继续 Update；原生接管仍只允许获胜 Drag 的 Update 同步范围。
  控件、已有测试与窗口例程同步迁移，树／表格不再从点击 ctx 解包原始事件。
- [x] 通知逐个检查代次和对象生命周期，覆盖 Reset、销毁、卸载、禁用及回调重入。
  SetButton 保留取消回调中较晚的修改；释放回调取消后续 Clicked 不重复报告取消。
  文本编辑继续独立控制选择，仅共用私有计数算法，保留三击逻辑行／第四击重启策略。
- [x] 新增包内回归与 tests/window/gui/input_callbacks；通过正常分发核对即时次数、
  阶段顺序、局部坐标、Buttons／modifier、时间／距离／按钮边界、第三击转拖动、
  真实外部释放、Reset、状态与重入。将计数限制为两击的负对照按预期失败。
  UI 原点击夹具没有有效位置，现改为经过 EventDispatcher 的有布局输入，保留
  原声明式绑定替换与卸载断言，不放宽测试条件。
- [x] Linux amd64／Go1.25.8：gui／widgets 定向测试与 race、已跟踪 ui 测试与 race、
  涉及包与窗口用例 vet 通过。只含已跟踪源码及本次新增文件的隔离副本执行
  `go test -json ./...`：5805 项通过、11 项既有跳过、零失败。原工作区执行
  `go test ./...` 仍因既有未跟踪旧平台例程／测试及 ui/window_lookup_test.go 编译
  失败，诊断与前轮基线完全相同，无新增。相关的未跟踪 example/gui_test/main.go
  仅迁移滚轮回调签名并删除无用 import，保持未跟踪，不纳入本轮提交。
- [x] 原生真实输入：独立 Xvnc :180／Xfwm4／Linux X11，Software 1x、OpenGL 2x
  （Mesa llvmpipe）；Windows 10 19045／Direct2D 1x；macOS 15.7.7 arm64／OpenGL
  1x。四组均核对第三次 Down 尚未抬起即 Count=3、取消后继续拖动、外部释放、
  Reset、Shift 滚轮、指针／键盘菜单及三击选行后双向整行拖选；最终 Destroy／Exit
  均通过。正常 Button 无参数业务回调与语义按压状态也通过。Demo 与受影响的
  窗口目标 Windows amd64／macOS arm64 交叉编译通过，不以编译替代上述原生验收。
- [x] 当前源码补测共享浮层：Linux Software 1x、Windows Direct2D 1x、macOS OpenGL
  1x 各 40 次借用，Popup／句柄／Painter 身份不变，单次创建／销毁及菜单、列表、
  Tooltip、普通 Popover 共存通过。首次 macOS 补测混入前轮追加日志，资源次数断言
  失败；调查时中断 Windows 首轮。保留失败记录，清空本任务日志并重新启动窗口后
  两端复跑通过；该日志问题未作为框架缺陷或通过结果。

本轮不新增平台时间戳或计数字段、不合并输入、不扩展手势仲裁，也不将鼠标计数
契约作为触摸支持承诺。计数采用 GUI 处理输入的单调时间，间隔不超过 500 ms、
相邻按下距离不超过 4 DIP；未分发原生队列的时间间隔仍无法还原。Windows／macOS
2x、移动设备及触摸未执行；键盘输入仍沿用现有 KeyEvent。设计、迁移及参考版本见
[DesignInputCallbacks](DesignInputCallbacks.md)。

证据目录：`/data/xuyang8/goui-input-callbacks-bzOIUeXO`，含全仓／race／vet、负对照、
原生结果、截图、首轮失败与复跑日志。专用 Linux 桌面、WM、总线和辅助进程已清理；
两个 Windows 临时计划任务已删除，本任务远端桌面连接及持有输入已释放，原有 SSH
连接和用户应用保留。工作区已有 Typography 测试会刷新源码目录内原有未跟踪 PNG，
这些产物及所有仓库外驱动均不纳入提交。

## 窗口内置浮层持续复用（2026-11-14）

- [x] 新增显式 NewTransientPopover。每个 owner Surface 惰性持有同一原生 Popup
  与同一 Painter，菜单（含文本编辑右键菜单）、DropDown、Tooltip 轮流借用；
  Hide、逻辑 Destroy、控件卸载只归还，窗口销毁统一释放。普通用户 Popover 独立。
- [x] 逻辑内容、样式、输入和焦点隔离；当前使用者接收原生事件。继承实际 DIP／像素
  尺寸，旧对象清理不影响后来者；关闭回调重入以较晚请求为准，活动绘制帧／切换期间
  延后窗口销毁。DragSource 终态仍按应用会话投递。Tooltip 不抢占菜单或列表，排队的
  提示在打开菜单／列表时取消。首次 alpha 创建不支持或不可用时清理候选并尝试 opaque，
  成功后不重建、不重新探测；其他故障返回，原生 Show 故障不降级。
- [x] 包内回归核对 30 个 presenter 各开关三次时 Popup／Painter 的身份及创建次数，
  覆盖窗口隔离、普通 Popover 共存、卸载／迁窗、相同尺寸不再通知、旧事件、Closed
  重入、创建和焦点回调销毁、帧内销毁、Painter fallback、Tooltip 优先级和过期通知。
  禁用共享的负对照按预期失败。原测试的卸载销毁断言改为归还并保留物理资源；菜单
  失败测试改在复用的 native Show 注入故障，保留返回错误、单次通知和输入隔离断言。
- [x] 新增 tests/window/gui/transient_popup，三列 TextInput／MenuButton／DropDown／
  Tooltip 与普通 Popover。Go generator 只在仓库外生成日志 overlay，输出每次借用的
  原生句柄、Popup、Painter 身份和创建／销毁；源码树内生成请求明确拒绝。
- [x] Go1.25.8：GUI／widgets 定向测试、两包 race、新增生命周期与 Tooltip 定向 race、
  涉及包及窗口用例 vet 通过。工作区执行 go test ./... 失败，编译诊断与前轮旧例程、
  未跟踪旧测试完全相同，无新增；只含已跟踪源码与本轮新增文件的隔离副本在专用
  DISPLAY 执行完整 go test -json ./...，5790 项通过、11 项既有跳过、零失败。
- [x] 原生真实输入：Linux X11／Xvnc／Xfwm4 4.16.1，Software 1x、OpenGL 2x
  （Mesa 23.2.1 llvmpipe）；Windows 10 19045／Direct2D 1x；macOS 15.7.7 arm64／
  OpenGL 1x。每组 40 次借用仅创建一套共享 Popup／Painter，所有资源身份不变，
  关闭 owner 仅释放一次；验证菜单 Esc、列表浏览确认、Tooltip 延迟、普通 Popover
  共存和各控件语义／选择隔离。Windows／macOS 窗口目标亦交叉编译通过。

本轮没有基于 RSS 作内存结论：各控件仍可保留自己的轻量内容与排版缓存，共享资源
按窗口持续保留，明确减少的是每个已打开控件单独持有的原生面和绘图上下文。
真实不支持 alpha 环境的降级依靠包内注入覆盖；Windows／macOS 2x 未在本轮重跑。
不引入应用级池或级联子菜单。参考 Qt6.8.3 的复用职责划分和完整契约见 DesignPopup。
证据目录：`/data/xuyang8/goui-shared-popup-gOWqh9PE`，含全仓日志、负对照、资源身份、
窗口截图和原生结果。原生验证只创建本任务窗口，未修改用户应用数据或系统设置。
专用 Linux 桌面／WM／总线和辅助进程已清理，Windows 临时计划任务已删除，
本轮远端桌面连接已释放；原有 SSH 连接、用户应用和未跟踪文件保持原归属。工作区全仓中的既有 Typography
像素测试会写入源码目录内原有未跟踪 PNG，这些测试产物没有纳入提交。

## 清理独立CSS与Shell测试源码（2026-11-14）

- [x] 将XSETTINGS窗口用例的两个GTK测试主题移入themes_linux.go；测试运行时与
  go generate共用同一份Go静态数据。运行时仍写进程私有临时目录，不依赖生成步骤；
  生成器沿用internal/nativegen，只将CSS输出到仓库外GOUI_GENERATE_DIR。
- [x] 未跟踪的example/ui_test/build.sh也迁入该目录的Go生成器；原main.go仅追加
  go:generate指令，原例程内容保留。对应Go文件继续未跟踪，不将旧例程加入提交。
  三份生成内容与原CSS／Shell文件逐字节一致，Shell语法检查通过；未构建旧API例程。
- [x] 两个go generate入口成功，生成器vet通过；两处源码树内生成请求均明确拒绝。
  internal/nativegen、XSETTINGS目标、x11包定向测试及涉及包vet通过。工作区全仓
  测试已执行，退出1，关键诊断与前轮完全相同，没有新增失败或修改旧测试断言。
- [x] Linux amd64／Go1.25.8，专用Xvnc／Xfwm4 4.16.1：Software 1x及OpenGL
  2x完成完整XSETTINGS窗口流程，PASS、退出0；OpenGL为Mesa llvmpipe。两轮都
  覆盖明暗互切、字体、红绿主题往返、缺项／错误类型／截断、owner退出／重启／替换、
  光标及未映射布尔设置，保持窗口／输入／焦点／选区。固定红绿CSS的独立16位预乘
  颜色断言未改，不运行或推进GTK事件循环；Windows／macOS不适用本Linux用例。

证据目录`/data/xuyang8/goui-go-only-test-assets-mq6lyivi`保存原文件、生成结果、
比较、全仓诊断及窗口日志／截图。仅迁移测试素材，不改平台设置读取或GUI行为。
专用Xvnc／WM／总线及辅助进程已清理，两次运行的私有主题目录均由程序正常删除。
保留用户AGENTS.md改动及其他未跟踪文件，代码迁移与文档独立提交。

## 拖拽验证脚本使用Go生成器保存（2026-11-14）

- [x] 移除独立提交的inject.py，将其作为静态字符串放入带ignore构建约束的
  tests/window/gui/drag_preview/generate.go；main.go声明go:generate。沿用
  internal/nativegen及GOUI_GENERATE_DIR，脚本只生成到仓库外目录，普通窗口程序
  构建不依赖Python，也不执行生成器。未修改用户正在编辑的AGENTS.md。
- [x] 生成脚本用--repo明确源码根目录，不再按脚本所在目录推导；overlay输出也
  拒绝源码树内路径，避免迁移后定位错误或将验证产物写回仓库。八种故障注入主体
  与原脚本一致，生成的八份Go源码与此前原生验收构建逐字节相同。
- [x] go generate成功，X11 create／draw／session、Windows bitmap／helper／
  partial、macOS image／encode八个注入窗口目标分别在Linux amd64、Windows amd64、
  macOS arm64编译通过。缺少生成目录、生成到源码树、缺少--repo、overlay位于
  源码树四种错误调用都明确失败，源码树没有生成Python或JSON文件。
- [x] `go test ./internal/nativegen ./tests/window/gui/drag_preview -count=1`通过；
  生成器及涉及包vet、gofmt、diff检查通过。工作区全仓测试已执行，仍为上一轮
  相同的既有旧API用例、ui旧字段和Typography缺显示诊断，无新增诊断。
- 未重跑桌面场景：本轮不改变拖放实现或故障注入步骤；注入源码与前一轮的原生
  验收版本一致。证据目录`/data/xuyang8/goui-drag-preview-go-generator-n4wg0vgc`。

## 原生拖拽预览失败降级（2026-11-14）

- [x] 明确有效预览为尽力反馈，失败不进入DragResult.Err；非法参数及真正的数据／
  原生会话错误保留。X11继续无预览XDND；Windows隔离Shell helper部分SetData，
  释放旧对象后从原始载荷重建；macOS保留pasteboard项目、有限frame和无图像provider。
  GUI仅补充DragPreview注释，不新增手势重试或第二套会话；设计及原生依据见
  [DesignDragAndDrop§4.1](DesignDragAndDrop.md#41-预览失败与操作结果2026-11-14)。
- [x] Windows新增无窗口回归验证有效图片的本机尺寸转换失败后，原载荷、COM锚点和
  引用释放正确；原有预览、数据对象、格式及反馈测试保留。独立窗口程序与inject.py
  覆盖创建前／分配后／部分写入后的失败，不增加生产故障开关。旧X11源码在相同
  create注入下第一次手势即报告错误并退出1；当前实现完成同一次投递并退出0。
- [x] Linux amd64／Go1.25.8，专用Xvnc／Xfwm4 4.16.1：Software 1x／2x及
  OpenGL 1x／2x完成相应故障流程；OpenGL为Mesa llvmpipe，不作GPU性能结论。
  覆盖预览窗口创建、分配后绘制失败、对象／文本、显式手势交接、Esc后再拖、源窗
  销毁；draw注入确认预览窗口退出windowMap。正常预览通过；非法Scale及注入的
  XGrabPointer会话错误仍报错、无原生Begin。最终fixture另通过Software 1x文本交接。
- [x] Windows 10 19045 amd64／RDP 1600×900／Direct2D 1x：bitmap、helper及
  partial三类注入均通过对象投递、Esc取消和再次投递；partial另通过文本与显式
  手势交接，断言旧COM对象不再锚定、原wire不含辅助格式。helper失败后源窗销毁、
  非法Scale及正常预览通过。TestOLE与TestDragSourceIdentity在原机运行通过。
  窗口程序由专用Interactive任务启动，未将SSH会话0窗口启动算作桌面验收。
- [x] macOS 15.7.7 arm64／VNC 1650×1050／OpenGL 1x／ad-hoc测试.app：
  无效原生图像解码和编码后失败两类注入均完成本地对象投递、Esc后再次投递；
  encode另通过文本与显式手势交接，image另通过源窗销毁。正常预览的对象及文本
  交接、非法Scale通过；TestMacDrag在原机通过。全无图像源并未替换为透明位图。
- [x] 原工作区`env -u DISPLAY GOMAXPROCS=4 go test -p 2 ./...`已执行，退出1；
  关键诊断与上一轮完全相同，无新增诊断。仍为未跟踪旧API用例、ui旧字段和
  Typography缺显示；未改这些用例或扩大skip。定向widgets／theme／gui／x11／
  dragdrop及窗口目标通过；x11／dragdrop race、GUI拖放范围race及涉及包vet通过。
- [x] 已跟踪文件加本轮新Go用例的隔离副本，在另一专用显示执行
  `GOMAXPROCS=4 CGO_ENABLED=0 go test -p 2 -json -count=1 ./...`退出0：5773项
  测试及子用例通过、11项既有跳过，73个有测试包、140个包无测试。生产Go源码
  与通过的副本一致；最终窗口fixture补跑编译／原生操作。旧测试会改专用剪贴板
  并在副本生成PNG，不把这些产物纳入提交。
- [x] ApiBox移除previewUsed／previewOff，保留文字生成失败时省略图片和所有终态
  清理目标提示；使用仓库外Go工作区指向本次GOUI，应用全仓测试、拖放race与vet
  通过。应用原有空窗口功能改动已由其他工作提交，本轮不混入；go.mod仍为v0.7.0，
  发布应用时需实际接入含修复的GOUI。应用与框架分别提交。
- [ ] Windows／macOS 2x、其他OS版本、Wayland、无合成器及移动端本轮未执行。

证据目录`/data/xuyang8/goui-drag-preview-tq4nqzgt`保存源码清单、overlay、旧实现
负对照、日志及截图。一次GUI整包race及首次隔离全仓收到SIGTERM（退出143），
未算通过；隔离全仓重跑通过，GUI拖放范围race单独通过。早期驱动的Linux未稳定位、
macOS画面／目标未就绪均未算通过；现先确认实际窗口并等待TARGET回调再释放。
macOS误投到后方GoLand的两段测试文字已精确移除，远端测试模块go.mod与原版本
一致；未确认的撤销对话框已取消。早期.app标识不匹配已修正，裸程序诊断不作为.app
流程通过。无删除断言、放宽容差或静默跳过。
两套专用Xvnc／WM／总线及辅助进程已清理，Windows专用Interactive任务和原生测试
进程已清理；测试.app的LaunchServices注册已移除，释放输入并关闭本轮建立的VNC／
RDP连接。原有SSH连接、其他工作文件及未跟踪产物保留，按契约／平台／窗口／文档
及应用清理独立提交。

## 树行连续选区与独立边框（2026-11-13）

- [x] TreeRow增加PreviousSelected／NextSelected，按展开后的完整逻辑序列读取
  相邻选择事实，包含离屏行、跨层级，序列边界为false；与本行Selected独立。
  沿用绑定快照比较，使自身Selected未变但邻接改变的已实现行重新绑定；RowAt、
  声明式构建器、RowStyle与RowContentDepth得到同样的事实。解绑清零，回调中
  改变邻接后不提交旧结果，快照仍为独立值，不为此创建离屏行或语义分组对象。
- [x] selected背景先归一化样式圆角，再仅保留连续区的外缘角；完整单行边框、
  current和content独立叠加，现有RowStyle可组合拖放外框，不增加DropStyle、
  通用状态位或分组selector。背景／边框几何相同时保留原PaintStyledBox；
  分层时派生Style副本，不修改共享值，Basic／Modern原有颜色与外缘半径保持。
- [x] 小数行高回归在首次实现发现圆角FillPath与中间行矩形快路径的接缝alpha
  降到64（预期128）。使用已有Painter.SnapRect对齐共享设备边缘后，31.5 DIP
  行高在1x／2x的接合色带逐像素通过；边框保持原单行几何，不使用布局偏移补偿。
- [x] 新增18项测试及子用例，覆盖首／中／末／单行、分组选区、未选中行邻居事实、
  跨层级／折叠／删除、视口边界与池化、精确受影响绑定数、重入结果失效、原角色／
  Selected／动作／真实焦点、1x／2x预乘半透明背景、巨圆角归一化、半透明／不透明
  单行边框及current／content叠加、声明回调与身份保持。既有宽度／绑定回归将
  选择变化绑定数从1改为2，覆盖ID为11的行PreviousSelected变化；其余宽度、
  滚动位置和身份断言保留，没有扩大skip。
- [x] 旧tree_row.go生产文件overlay下，邻接、绑定、虚拟化、声明回调和凹口像素
  回归断言失败；同一窗口程序在旧文件构建下启动成功，真实F6检查报告首行
  NextSelected=false而期望true，退出1。负对照不是编译失败；保留before-unit
  和before-window日志及截图。初始半透明边框用例误将蓝通道四舍五入为64，核对
  标准库image/draw.Over独立结果为63后改正固定预期，保持精确断言与原容差。
- [x] `env -u DISPLAY go test ./widgets/... ./theme/... ./tests/window/widgets/tree_selection -count=1`
  通过；widgets／widgets/ui／Basic／Modern完整race通过，新增选区范围在最终
  用例下补跑race通过，涉及包go vet、gofmt及git diff --check通过。纯逻辑／像素
  用例不创建桌面窗口，焦点键盘经惰性Popover正常DispatchEvent。
- [x] Linux amd64／Go1.25.8，独占Xvnc／Xfwm4 4.16.1：Modern亮色Software
  1x／2x／1.5x、Modern暗色OpenGL 1x、Modern亮色OpenGL 2x、Basic Software
  1x六组完整窗口流程PASS、退出0。OpenGL实际为Mesa 23.2.1 llvmpipe，不作
  硬件GPU性能结论。每组检查单行／跨层连续区／分组、All后滚出首屏／返回、
  折叠／展开、真实Shift点击范围选择、重建／明暗切换、完整单行圆角框与连续
  背景并存、原生拖放一次成功且原选区保留。公开RowAt、绑定回调和Snapshot
  一致，重建保留树及行身份。fixture将Hovered／Pressed选中色固定为主题Normal
  色以隔离几何；库主题规则未修改。
- [x] 每组实际屏幕初始截图在三个行接缝、左／中／右三列、上下五个物理像素取样，
  共270点通过；不以RenderWidget替代屏幕合成检查。RenderWidget另外验证圆角
  外缘与单行框颜色。接合色带不透明sRGB只允许1级8位舍入，半透明包内覆盖使用
  独立精确预期。六组含35.5 DIP行高，1.5x同时覆盖非整数物理边界。
- [x] Windows amd64／macOS arm64的widgets、widgets/ui测试目标和新窗口程序
  交叉编译通过；本轮未原生运行，不将构建结果当成其他平台窗口验收。
- [x] 原工作区`GOMAXPROCS=4 go test -p 2 ./...`（无DISPLAY，临时构建使用数据盘）
  已执行，仍因既有未跟踪旧API例程／测试、ui/window_lookup_test.go旧字段及
  Typography缺显示失败；关键诊断去耗时后与上一轮多重集相同，无新增诊断。
  原有PNG测试输出未纳入提交，也未修改这些旧用例。
- [x] 已跟踪文件加本轮三个新Go文件的隔离副本，在另一专用显示执行
  `GOMAXPROCS=4 CGO_ENABLED=0 go test -p 2 -json -count=1 ./...`退出0：73个有
  测试包、5773项测试及子用例通过，11项既有跳过、139个包无测试；跳过为手动
  输入／窗口状态、跨应用剪贴板、macOS签名及iOS SDK条件，不算交互通过。
  1057个Go文件与最终源码逐字节一致。旧测试改专用显示剪贴板并在副本生成PNG。
- [ ] Windows／macOS原生窗口、Wayland、其他WM、混合DPI及移动端本轮未执行。

设计与Qt 6.8.3绘制分层依据见[TreeView§7.1.2](DesignTreeView.md#712-连续选区与独立单行边框2026-11-13)。
证据目录`/data/xuyang8/goui-tree-selection-vps137po`保留日志、截图、旧源码负对照、
独立SourceOver参考、两类全仓结果、源码清单及哈希。早期复用测试误把反向滚动
壳身份当成保证，已改为检查前向回收后的同壳新绑定；初次声明测试的多余import
已移除。未用放宽断言／容差或丢弃绑定覆盖掩盖失败；apibox文件与依赖未修改。
窗口退出仍有既有request frame: timer: scheduler has closed日志，六组退出码均为0，
本轮未修改应用计时器。两个专用Xvnc／WM／总线及所属辅助进程已清理，未修改
用户桌面设置或剪贴板。本批按核心实现与回归、声明式回归、窗口用例及文档分批
提交，保留原工作区未跟踪文件。

## 虚拟化树行宽度与横向滚动（2026-11-13）

- [x] TreeExpander用Constraint.Insets扣除缩进／展开槽与内边距，保留两个轴的
  无界哨兵。新增有限约束下撑满型子项回归，覆盖双轴无界、混合轴及有限不足；
  旧生产文件overlay下两个无界场景返回近1e9宽度并断言失败，非编译失败。
- [x] ListView新增可选ListItemLayoutDelegate.ArrangeItem，提供默认行矩形、
  视口与滚动偏移；不改变普通列表的每行自然宽度分配。宽度缓存改存未被视口
  撑宽的自然值，视口调整保留离屏估计；最宽行重测／删除时重新计算。行分配
  回调后检查销毁／revision，不继续处理失效批次。未改变TableView列分配策略。
- [x] TreeView内部委托启用视口行分配，外壳保有背景、current框、命中、RowAt
  与treeitem边界；内容保持自然宽度并在外壳内部滚动／裁剪。RowInsets默认零、
  非法归零，改变外壳和内容视口；声明式省略恢复零，不重装模型或行委托。
  content Part起点减去scrollX，保留已经移出左侧的边框裁剪，不钉回视口。
  无新增全量测量、树选择策略或UI状态机；apibox文件及依赖未修改。
- [x] 新增16项测试及子用例：无界约束、默认／可选分配、原始自然测量、视口
  调整／最宽项删除、分配期间重入／销毁、最右侧短行正常点击、内缩与窄视口
  裁空、RowAt／Pick／Snapshot一致、content整线1x／2x独立像素预期、声明更新
  与省略复位及行身份／选择／展开保持。旧ListView overlay下分配／缓存／树行
  回归断言失败；像素不使用跨字体金图。原有断言保留，没有扩大skip。
- [x] `env -u DISPLAY go test ./gui/... ./widgets/... ./theme/... ./tests/window/widgets/tree_horizontal -count=1`
  通过，包含现有表格、行样式、焦点和拖拽生命周期回归；gui／widgets／widgets/ui
  的race、涉及包go vet、gofmt与git diff --check通过。测试的惰性Popover宿主
  不创建桌面窗口，点击经正常DispatchEvent。
- [x] 独立窗口用例tests/window/widgets/tree_horizontal：Linux amd64／Go1.25.8，
  独占Xvnc／Xfwm4 4.16.1，Modern亮色Software 1x／2x、Modern暗色OpenGL 1x、
  Modern亮色OpenGL 2x、Basic Software 1x五组均PASS、退出0；OpenGL实际为
  Mesa 23.2.1 llvmpipe，不作硬件GPU性能结论。每组完成真实水平条拖动、最右
  短行空白选择、RowInsets启用／省略、输入全选后重建／亮暗切换、末尾长行首次
  扩范围／离屏保留／变窄后重新测量收缩、回顶部及短行空白起拖并成功原生Drop。
  五组都保持行几何与Snapshot一致，屏幕截图和RenderWidget断言分开核对。
- [x] Windows amd64／macOS arm64的gui、widgets、widgets/ui测试目标和新窗口
  交叉编译通过；未原生运行，不将构建结果当成其他桌面平台交互验收。
- [x] 原工作区go test ./...首次执行受共享/tmp满盘影响，链接器报No space left
  on device；保留workspace-full.log及isolated-full-initial.jsonl。只移动本轮
  构建产物到数据盘，未清理其他任务目录；后续子进程显式使用数据盘TMPDIR／
  GOTMPDIR。重跑`GOMAXPROCS=4 go test -p 2 ./...`（无DISPLAY）仍因既有
  未跟踪旧API例程／测试、ui/window_lookup_test.go旧字段、Typography缺显示
  失败；关键诊断去耗时后与上一轮多重集相同，无新增诊断。
- [x] 已跟踪文件加本轮四个新Go文件的隔离副本，在另一专用显示执行
  `GOMAXPROCS=4 CGO_ENABLED=0 go test -p 2 -json -count=1 ./...`退出0：73个有
  测试包、5755项测试及子用例通过，11项既有跳过、138个包无测试。跳过为手动
  输入／窗口状态、跨应用剪贴板、macOS签名及iOS SDK条件，不算交互通过。
  1054个Go文件与最终源码逐字节一致；旧测试改专用显示剪贴板并在副本生成PNG，
  原工作区既有PNG输出未纳入提交。
- [ ] Windows／macOS原生桌面、Wayland、其他WM、混合DPI与移动端本轮未执行。

设计与GTK 4.18.6／Qt 6.8.3参考见[TreeView§5.2.1](DesignTreeView.md#521-横向内容视口行区域与内缩2026-11-13)。
证据目录`/tmp/goui-tree-horizontal-ci0xu20o`，交叉编译产物移至
`/data/xuyang8/goui-tree-horizontal-artifacts-4ny229pz`，原路径保留符号链接。初次
测试fixture的有限高度预期、复用壳宽度重置及多余import已修正；首次窗口独立启动
后等待操作过久，工具终止进程，未记录为退出通过，后用同一启动器持有窗口并立即
完成输入／退出检查。退出时可见request frame: timer: scheduler has closed日志，
五组实际退出码均为0，本轮未改应用计时器。没有放宽生产约束或测试容差。
两个专用Xvnc／WM／总线及所属辅助进程已清理，未修改用户桌面设置或剪贴板；
本批按无界测量、ListView分配／缓存、树行几何、声明式入口、窗口用例及文档拆分
提交，保留原工作区未跟踪文件。

## X11运行期系统主题读取（2026-11-13）

- [x] 根因对照确认GTK 3.24.33的X11 Settings缓存依赖原生事件分发；旧构建不运行
  GTK事件循环时始终保留启动主题／字体。仅诊断构建推进GLib后可更新，最终实现
  不包含该路径，也不在getter中泵GTK事件。参考XSETTINGS v0.5、Qt 6.8.3 XCB
  与GTK官方Provider所有权，具体源码／契约见[平台设置设计](DesignPlatformSettings.md#x11-desktop-settings-without-a-gtk-event-loop)。
- [x] 从光标配置提取display所有的共享XSETTINGS客户端，支持无窗口／无光标时
  查询、服务退出／重启／替换、完整快照验证及限长原生读取。最后一个光标释放
  不关闭Settings订阅；平台销毁恢复root／当前owner原mask。保留原有光标缓存、
  X Resources／进程环境优先级及原生通知更新，旧解析／原生生命周期断言保留。
- [x] 明暗读Net/ThemeName，字体读Gtk/FontName并由Pango解析；强调色按当前
  主题名借用GTK CSS Provider，在局部context取色，不修改GtkSettings／screen。
  同时修正半透明GdkRGBA到预乘颜色的转换；绝对像素字体不冒充pt。主题源失效
  不保留旧值，GUI按字段兜底，字体保留原生Pango fallback。API与GUI两秒轮询、
  Changed及UI自动重建不变；未修改apibox文件或依赖。
- [x] 启动scale去掉GtkSettings依赖，读取XSETTINGS Xft/DPI，再X Resources
  Xft.dpi；既有GOUI_PLAT_SCALE／GDK_SCALE覆盖优先，窗口几何仍是启动快照。
  没有扩展动态DPI、portal、GTK_THEME／settings.ini或同名CSS文件热更新契约。
- [x] 包内回归包含固定大小端资源、三种类型、负整数、所有截断点、重复／非法
  名称、超长／未知类型、整份失败不发布部分值、无平台查询、半透明颜色及字体
  单位。`env -u DISPLAY go test ./platform/linux/... ./gui/... ./widgets/... ./theme/... ./tests/window/platform/xsettings -count=1`
  通过；x11／gui／widgets／widgets/ui的race、涉及包go vet、gofmt和diff检查通过。
  解析器10秒fuzz完成347928次执行，无失败；不据此作性能结论。
- [x] 新独立窗口用例先查询原生Settings，再启动正常ui.Run。按钮仅发布X属性，
  不主动RequestUpdate；F6检查GUI值、控件／窗口身份、文字／焦点／选区及GTK
  缓存仍为初始值。固定红／绿主题提供独立RGBA64预期，红色含半透明通道。
  F8要求各阶段完成并正常退出。旧settings／scale生产文件overlay在Dark后
  报native scheme disagrees with published theme并退出1，负对照没有编译失败。
- [x] Linux amd64／Go1.25.8，独占Xvnc／Xfwm4 4.16.1、GTK 3.24.33：Software
  1x／2x与OpenGL 1x／2x均完成明暗互切、Serif 15、红绿往返、缺项／错误类型／
  截断、owner销毁／重启／保留旧窗口换主、光标属性与未映射动画设置检查，
  PASS且退出0。OpenGL实际为Mesa 23.2.1 llvmpipe，非硬件GPU性能验收。
  截图复核整体主题、字体与选区；未映射Gtk/EnableAnimations变化不触发UI重建，
  不将其描述为已公开的GUI设置。独立原生光标生命周期回归再次通过。
- [x] 启动DPI另验证：GOUI_PLAT_SCALE=1覆盖GDK_SCALE=2及288 DPI；
  GDK_SCALE=1覆盖192 DPI；无环境覆盖时192 DPI得到实际2x；缺DPI项时专用
  显示的X Resources 144 DPI得到1.5x，并完成相同窗口流程后恢复资源属性。
  1.5x与最后1x用xwininfo客户区尺寸独立核对Painter倍率。
- [x] 原工作区`env -u DISPLAY go test ./...`执行失败：既有未跟踪旧API例程／
  测试、ui/window_lookup_test.go旧字段及Typography无DISPLAY。关键诊断去
  耗时后与上一轮多重集相同（workspace-comparison.json），没有修改旧测试或
  扩大skip。原有图像测试重写的PNG没有纳入本批提交。
- [x] 已跟踪文件加本轮新Go／二进制fixture／CSS资源的隔离副本，在另一专用
  显示执行`GOMAXPROCS=4 CGO_ENABLED=0 go test -p 2 -json -count=1 ./...`退出0：
  73个有测试包、5739项测试及子用例通过，11项既有跳过、137个包无测试。
  跳过为手动输入／窗口状态、跨应用剪贴板、macOS签名及iOS SDK条件，不算
  场景通过。1050个Go文件与最终源码逐字节一致；旧测试改专用显示剪贴板并在
  副本生成PNG。Linux arm64的x11测试目标、Windows amd64与macOS arm64的
  example/demo交叉编译通过；没有用交叉编译代替原生运行。
- [ ] Wayland、其他WM／GTK主题、多screen／混合DPI、移动端及Windows／macOS
  原生桌面本轮未执行；本批生产变更限定Linux/X11及Linux原生绑定。

证据目录`/tmp/goui-xsettings-1nra3i6y`保留诊断、旧源码负对照、窗口日志／截图、
两类全仓结果、源码清单及哈希。初次窗口fixture误用未公开TextInput.Model，修正
为公开Text／Selection；初次退出等待脚本超时，后由同一启动器持有窗口进程并检查
退出码，完整流程正常收尾。未放宽生产阈值／断言解决用例问题；本批按共享读取层、
设置查询、独立窗口用例和文档拆分提交，原有未跟踪文件保留。两个专用Xvnc／WM／
总线及其辅助进程已清理，本轮未改变用户桌面设置或剪贴板。

## 虚拟化树拖拽源生命周期（2026-11-13）

- [x] 正式明确既有DragSource归属：稳定TreeView持有源，OnPrepare通过RowAt取
  起始节点，载荷保存稳定ID；行回收／换绑后保持会话。树真正卸载或源移除／
  禁用时请求取消，原生终态前保留数据。当前内核已经支持该路径，本批补API
  注释、包内回归、可执行窗口用法与设计说明，没有新增Owner／KeepAlive开关、
  改变普通源卸载取消规则或修改平台实现。apibox应用文件和依赖未修改。
- [x] 新增10项测试及子用例，正常Pointer／DragOffer／DragSource事件都经Window
  DispatchEvent：稳定视图与行源负对照、移除并换绑同一行Widget、冻结Data映射／
  传输值、DragDrop快照归属、子行回收后本地Drop、所属视图卸载／源移除／禁用、
  终态前持有与终态后释放、恰好一次End、再启动及迟到旧终态隔离。同步Drop内
  卸载源的接收／拒绝两种结果均覆盖，保留已有提交保护。替身不创建桌面窗口。
- [x] `env -u DISPLAY go test ./gui/... ./widgets/... ./theme/... ./tests/window/widgets/tree_drag_lifetime -count=1`
  通过；`env -u DISPLAY go test -race ./gui ./widgets ./widgets/ui -count=1`、
  GUI／widgets／新窗口范围go vet、gofmt及git diff --check通过。
- [x] 原生负对照采用同一窗口程序的`-row-source`，将源挂到每行Label；Linux
  X11／Software 1x真实拖动触发自动滚动，在scrollY=37 DIP时取消、退出1，
  日志为negative-final.log。该结果说明旧行源用法的生命周期边界，不把默认取消
  行为当成已修改的框架缺陷，也不把失败写成通过。
- [x] Linux amd64／Go1.25.8，独占Xvnc／Xfwm4 4.16.1：Modern亮色Software
  1x／2x、OpenGL 1x、Modern暗色OpenGL 2x、Basic Software 1x，五组均PASS、
  退出0。每组由真实键鼠完成三个原生会话：①边缘自动滚动，确认原ID离屏且同一
  行壳已绑定另一个节点，自动重建后树及源控制器身份保持，Drop仍收到原ID且
  End使用最新声明回调；②拖动中应用更新真正移除树，取消一次，旧UI OnEnd不
  回调，应用级GUI探针观察终态；③恢复树后再次成功Drop，证明会话已释放。
  不用滚轮／Reveal／SetScrollY或额外计时器替代自动滚动，不使用DevServer。
- [x] Windows amd64／macOS arm64的GUI测试二进制和新窗口交叉编译通过；
  Windows10 build19045与macOS15.7.7原生分别通过134项GUI拖放定向测试及
  子用例，无失败或跳过，包含全部新增10项；不称为整包原生测试。执行二进制
  SHA-256与本地一致，Windows用cmd保留原始UTF-8日志。
- [x] Windows10／RDP／Direct2D 1x完成相同三个真实拖拽会话，源行壳在自动
  滚动scrollY=35 DIP时确认复用；重建、成功Drop、真正卸载取消及下一会话均
  PASS，退出0。计划任务Ready、LastTaskResult=0；窗口启动不单独算场景通过。
- [x] 原工作区`env -u DISPLAY go test ./...`已执行但失败：既有未跟踪旧API
  例程／测试、ui/window_lookup_test.go旧字段和Typography无DISPLAY；关键
  诊断去掉耗时后与上一轮多重集相同（workspace-comparison.json）。没有修改
  这些测试、删断言或扩大skip。旧绘图／位图测试重写原有PNG，未纳入本批提交。
- [x] 已跟踪文件加本轮两个新Go文件的隔离副本，在专用显示执行
  `GOMAXPROCS=4 CGO_ENABLED=0 go test -p 2 -json -count=1 ./...`退出0：73个
  有测试包、5722项测试及子用例通过，11项既有跳过，136个包无测试。跳过为
  手动输入／窗口状态、跨应用剪贴板、macOS签名和iOS SDK条件，不算场景通过。
  1047个Go文件与最终源码逐字节一致；旧测试会改专用显示剪贴板并在副本生成PNG。
- [ ] macOS窗口沿用用户此前选择，本轮跳过；Wayland、其他WM、Windows11、
  非RDP Windows、其他缩放／后端与移动端未执行，不以编译／包测试代替。

契约、用法及Qt／GTK依据见[拖放设计§9.3](DesignDragAndDrop.md#93-虚拟化内容的拖拽源归属2026-11-13)
及[TreeView§5.4](DesignTreeView.md#54-虚拟化行与拖拽会话2026-11-13)。证据目录为
`/tmp/goui-tree-drag-lifetime-200gr3rg`：保留定向／race／vet、两类全仓结果、哈希、
原生包日志、负对照与五组Linux／Windows窗口日志和截图。窗口fixture初次READY
读到未完成分配的零宽树，后来增加公开几何就绪条件；首个负对照驱动器从Label外
行体起拖，未命中行源而超时，后来改为文字内部起点。保留初始记录，没有修改生产
行为、阈值或通过放宽断言解决用例问题。本批按API注释与包内回归、窗口用例、文档
分开提交。独占X11／WM／总线及所属辅助进程、远端目录、Windows计划任务与本轮
RDP客户端已清理；保留本地证据及既有SSH连接，原有未跟踪文件未纳入提交。

## 树行声明式外观与content装饰（2026-11-13）

- [x] GUI新增SetRowStyle／SetRowContentDepth，widgets/ui提供typed RowStyle／
  RowContentDepth。空名／省略恢复tree-item，false使用本行深度，显式0为根、
  负值归零。content为展开槽之后、包含业务图标的整高装饰区域；与TreeExpander
  共用起点算法，超出行宽裁空。Basic／Modern默认透明、无边框、零圆角。
- [x] 样式不移动内容、改变整行选中或current轮廓，不向子控件传递；全部Part
  通过ResolveWidgetStyle。绑定执行回调、回收先清外观、失效后不提交旧结果；
  UI沿既有委托／更新协调使用最新回调并在解绑释放捕获。焦点状态只在绘制解析
  投影，真实焦点仍在树或子控件；Snapshot不增加装饰节点或动作。
- [x] 只读核对apibox的sidebar_tree_width.go、sidebar_drop_indicator.go和
  sidebar_view.go：应用原先通过内容Parent换私有行样式、独立计算目标深度及
  自绘线条；after可由下一可见行承载，但目标深度须保留。本轮不改应用文件、
  依赖或迁移策略；不新增DropStyle／DropIndicator，视口外提示、最小线段和
  平滑压缩留在应用。GTK生命周期与Qt插入几何参考见DesignTreeView §7.1.1。
- [x] 新增20项测试及子用例：1x／2x预乘半透明、独立像素预期、整线扫描、
  根／负／更深覆盖与裁空、绑定回收、Selected／Current、函数替换／省略、
  模型／委托／宿主失效、真实焦点及两主题默认值。旧生产源码overlay下三组
  回归均断言失败并退出1，非编译失败（before-widgets／ui／themes.log）。
  原完整自定义样式fixture显式补content空装饰，保留原有背景／焦点断言。
- [x] `env -u DISPLAY go test ./widgets/... ./theme/... ./tests/window/widgets/tree_row_style -count=1`
  通过；widgets、widgets/ui、Basic、Modern的race及同范围go vet通过。
  新包内用例不创建桌面窗口；焦点输入经Popover正常DispatchEvent。gofmt与
  git diff --check通过。窗口程序为独立入口，不使用DevServer。
- [x] Linux amd64／Go1.25.8，独占Xvnc／Xfwm4 4.16.1：Modern亮色Software
  1x／2x、OpenGL 1x、Modern暗色OpenGL 2x、Basic Software 1x，最终五组
  均15次F6 CHECK及拖放检查、PASS、退出0。真实输入覆盖before／after／into、
  根／本行／更深起点、
  省略恢复、行回收／返回、重建、亮暗切换、树键盘提示、子按钮焦点、原生
  拖放及结束清理；F6检查公开几何、像素和Snapshot，截图核对外观。
- [x] Windows amd64／macOS arm64的widgets、widgets/ui、两主题测试和窗口
  程序交叉编译通过。Windows10 build19045／macOS15.7.7原生各通过widgets
  整包967项、widgets/ui整包46项、Basic树定向1项、Modern树定向3项测试及
  子用例，无失败或跳过；不称为两主题整包原生测试。执行文件SHA-256相符，
  Windows用cmd保留原始UTF-8日志。
- [x] Windows10／RDP／Direct2D 1x完成完整窗口流程，PASS、退出0，计划任务
  Ready／LastTaskResult=0。使用Computer Use真实键鼠，不以窗口启动代替验收。
- [x] 原工作区`env -u DISPLAY go test ./...`执行失败：既有未跟踪旧API例程／
  测试、ui/window_lookup_test.go过时字段，以及Typography无DISPLAY。
  关键诊断去除耗时后与上轮多重集相同（workspace-comparison.json），未删除
  断言或扩大skip。旧绘图／位图测试会重写原有PNG，未纳入本轮提交。
- [x] 已跟踪文件加本轮5个新Go文件的隔离副本，在专用显示运行
  `GOMAXPROCS=4 CGO_ENABLED=0 go test -p 2 -json -count=1 ./...`退出0：
  73个有测试包、5712项测试及子用例通过，11项按既有条件跳过，135个包无测试。
  跳过包含手动输入／窗口状态、跨应用剪贴板、macOS签名和iOS SDK条件，不
  代表这些场景通过。旧全量测试会改专用显示剪贴板并在副本生成PNG。
- [ ] macOS窗口沿用用户此前选择，本轮跳过；Wayland、其他WM、Windows11、
  非RDP Windows、其他缩放／后端及移动端未执行，不以编译／包测试代替。

证据目录：`/tmp/goui-tree-row-style-f62y6p2g`，保留负对照、定向／race／vet、
原工作区与隔离全仓结果、哈希、原生包日志、窗口CHECK与截图。窗口fixture首轮
Basic在Far后以部分可见行的中心命中，中心可能在裁剪区外；改为可见交集中心。
Windows首轮after采样用整数截断行高，点落在底部2 DIP实线之外；改为采样线内，
保留原1级8位颜色容差。均保留原失败记录，未因此修改生产代码或放宽断言。

设计／用法见[DesignTreeView](DesignTreeView.md#711-按行外观与装饰深度2026-11-13)，
独立窗口入口为`tests/window/widgets/tree_row_style`。本轮按实现与包内回归、
窗口用例、文档分开提交；隔离副本1045个Go文件与最终源码逐字节一致。
独占X11／WM／总线及所属辅助进程、远端目录、Windows计划任务和本轮RDP客户端
已清理，保留本地证据及既有SSH连接；原有未跟踪文件未纳入提交。

## TextInput／TextView三击选行（2026-11-13）

- [x] 共享textEditController按下时识别单／双／三击，第四击重新定位。
  三击选LF分隔的逻辑行并包含现有LF，自动折行不分段；末行、空行、末尾空行
  和空文档按真实字节范围处理。TextInput三击全选，包含只读和遮蔽字段。
- [x] 整行拖选保留原始行和方向，指针移动／自动滚动共用扩选入口；释放、失焦、
  禁用、卸载和取消清理捕获与计时器。模型替换重置控制器，不保留旧模型；
  revision变化、IME回调改模型、选择回调失效后不继续旧选择。复用500ms／4 DIP，
  不改平台事件、通用ClickEventController、Label或公共API，ui自动获得同一行为。
- [x] 旧生产源码overlay下，普通／只读／密码及多行、LF、软换行的新回归断言
  失败（before-final.log，明确退出1）；旧源码窗口构建先通过双击检查，随后
  三击全选检查失败并退出1（before-native.log），不是编译失败或仅视觉猜测。
- [x] 新增40项测试及子用例，覆盖单／双／三／四击、信号及Snapshot、500ms／
  4 DIP边界、时钟回退、拖动返回、键盘／滚轮／次键／焦点／生命周期中断、
  模型变化、整行双向拖动、越界自动滚动、取消及重入。临时旧测试副本只用于
  负对照，不删除或弱化已有断言；固定时钟不导出生产私有状态。
- [x] `env -u DISPLAY go test ./gui/... ./theme/... ./tests/window/gui/text_multiclick -count=1`
  通过；最终源码的`env -u DISPLAY go test -race ./gui ./gui/textedit -count=1`、
  同范围go vet、gofmt检查及git diff --check通过。扩大到ui的初始检查被既有
  未跟踪window_lookup_test.go的旧runtime/id字段阻止，gui与主题部分通过。
- [x] Linux amd64 / Go1.25.8，专用Xvnc / Xfwm4 4.16.1，Modern亮色
  Software 1x／2x、OpenGL 1x、Modern暗色OpenGL 2x及Basic Software 1x
  五组最终各10次CHECK、PASS、退出0。真实输入覆盖双击选词、三击全文／逻辑
  行／只读空行／无LF末行、反向／正向整行拖选及越界自动滚动；逐项核对原生
  高亮、换行标记和裁剪。用例以ui声明，F6触发重建，各阶段检查选区与模型身份。
- [x] Windows amd64／macOS arm64的gui、ui测试及新窗口程序交叉编译通过。
  Windows10 build19045、macOS15.7.7原生各通过GUI编辑器定向350项、UI
  编辑器定向11项测试及子用例，包含全部新增40项，均无失败或跳过；不称为
  整包原生测试。执行二进制SHA-256与本地相符，Windows保留cmd原始UTF-8日志。
- [x] Windows10 / RDP / Direct2D 1x完成同样10项窗口检查，PASS、退出0，
  计划任务最终Ready、LastTaskResult=0；输入通过Computer Use，不用DevServer。
- [x] 原工作区`env -u DISPLAY go test ./...`已执行但失败：既有未跟踪旧API
  例程／测试、过时ui字段和Typography无DISPLAY；关键诊断与上一轮多重集相同。
  已跟踪文件加两个新增Go文件的隔离副本，在专用显示下执行
  `GOMAXPROCS=4 CGO_ENABLED=0 go test -p 2 -json -count=1 ./...`退出0：73个
  有测试包、5692项测试及子用例通过，11项按原有条件跳过，134个包无测试。
  跳过为既有手动输入／窗口状态、跨应用剪贴板、macOS签名和iOS SDK条件，
  不代表这些场景通过。旧全量测试修改专用显示剪贴板并在副本生成PNG。
- [ ] macOS窗口未执行，沿用此前用户选择；Wayland、其他WM、Windows11、
  非RDP Windows、其他缩放／后端及移动端未执行，不以编译或包测试代替。

设计与框架源码依据见[DesignTextEditing](DesignTextEditing.md#连续点击与整行拖选2026-11-13)。
证据目录：`/tmp/goui-text-multiclick-uwnzgzrc`，保留两类负对照、定向／race／
vet、两种全仓结果、跨平台哈希、原生包及窗口日志／截图。首次Software 1x
窗口与全量检查同时运行时，三击被识别为单击；保留linux-concurrent-full-probe
记录，确切来源尚未定位。没有修改判定阈值或添加延时补偿；全量结束后，同一
生产源码的诊断构建及最终五组独占桌面窗口流程均通过。

隔离副本1040个Go文件与最终工作区逐字节一致。专用X11、WM、总线及所属
辅助进程、远端临时目录、Windows计划任务和本轮RDP客户端均已清理，保留
原有SSH及既有未跟踪文件。原工作区旧绘图／位图测试重写了原有PNG产物，
未顺带修改旧测试或将其产物纳入提交。

## 表头分隔线端点与样式切换（2026-11-13）

- [x] 修正表头补位无条件延续分隔线，导致Data网格突出到框外纵向槽的问题。
  有竖向整体框或含槽轮廓包围时，补齐末列、表头空白与槽位接缝；仅水平框线
  不延续，无条时优先止于较近的紧包围轮廓。补位不重画真实表头或添加语义节点。
- [x] 用户补充的“切换后左侧缺一截”在Outline下实际为已关闭分隔线留下的
  局部细线。零高度矩形仍提交给NanoVG 0.0.13抗锯齿路径，OpenGL出现fringe；
  在TableView入口跳过空几何，不改平台Painter，不增加主题色或公共API。
- [x] 新单元回归在旧源码下断言失败；新窗口断言配合旧生产源码overlay，分别
  在Linux/X11 OpenGL 1x复现Data槽位突出和Outline残线，并明确退出1。
  记录为before.log、before-protrusion.log和before-disabled-line.log及截图。
- [x] 修正后覆盖零几何无绘制命令、五种边框范围×两种列宽×三种滚动偏移、
  1x／2x预乘半透明像素及较近紧包围边界。旧补位fixture显式开启包围竖框，
  保留原有几何、半透明像素和输入断言，框外范围由新增独立回归覆盖。
- [x] `env -u DISPLAY go test ./widgets/... ./theme/... ./example/demo/... ./tests/window/widgets/table ./tests/window/widgets/table_borders ./tests/window/widgets/table_contracts -count=1`
  通过；widgets／widgets-ui／Basic／Modern的race、受影响包与Demo／三个
  表格窗口程序的go vet、gofmt检查及git diff --check通过。
- [x] Linux amd64 / Go1.25.8，专用Xvnc / Xfwm4 4.16.1：Modern亮色
  Software 1x／2x、OpenGL 1x、Modern暗色OpenGL 2x及Basic Software 1x
  五组均19次CHECK、PASS、退出0。覆盖整条分隔线及两端扫描、先横滚再切
  五种样式、每种模式双条／仅纵条切换、真实双向滑块拖动、重建和亮暗切换。
  关闭分隔线时单独检查不得残留线色，原生截图同步核对，不用DevServer。
- [x] Windows amd64与macOS arm64的widgets、widgets-ui、两主题测试及
  table_borders程序交叉编译通过。Windows10 build19045、macOS15.7.7
  原生各通过widgets 953项、widgets-ui 42项、Basic 13项、Modern表格定向
  3项测试及子用例，无失败或跳过；实际执行二进制SHA-256与本地相符。
  Windows使用cmd保留原始UTF-8日志；Modern其余原生测试本轮未执行。
- [x] Windows10 / RDP / Direct2D 1x完整窗口流程通过，19次CHECK、PASS、
  退出0；任务最终Ready、LastTaskResult=0。初次包装器缺少重定向前空格，
  退出码文件为空；修正后按新截图坐标完整重跑通过，退出码按整数读取，
  保留原始失败记录。没有因验收脚本问题修改生产代码或放宽像素断言。
- [x] 原工作区`env -u DISPLAY go test ./...`仍失败：既有未跟踪旧API
  例程／测试、过时ui测试结构字段及Typography无DISPLAY；关键诊断与上一轮
  按多重集比较相同。未修改这些文件、删断言或扩大skip。
- [x] 已跟踪文件加本轮新增回归文件的隔离副本，使用专用显示执行
  `CGO_ENABLED=0 go test -json -count=1 ./...`最终退出0：73个有测试包，
  5652项测试及子用例通过，11项按既有条件跳过，133个包无测试。1038个Go
  文件与最终工作区逐字节一致，包含本轮全部33项新增测试及子用例。
  首轮TestDriverToolchainInsideModuleCache在1分钟限制内报告inspect Go
  toolchain: signal: killed；同时运行的交叉编译结束后，未改源码或测试，
  完整复跑通过。保留首轮失败，不能据此把资源争用推断写成已确认原因。
  跳过涉及手动输入／窗口状态、跨应用剪贴板、macOS签名和iOS SDK；旧测试
  仅修改专用显示的剪贴板并在副本生成PNG，不代表跳过场景通过。
- [ ] macOS窗口沿用用户此前选择跳过；Wayland、其他WM、Windows11、
  非RDP Windows、其他后端／缩放和移动端未执行，不以编译或包测试代替。

设计见[TableView](DesignTableView.md)及[滚动外框](DesignScrollFrame.md)。
证据目录：`/tmp/goui-table-line-ends-rk_doldc`，保留负对照、定向／race／vet、
两种全仓结果、首次隔离失败及复跑、跨平台哈希、原生包和窗口日志／截图。

专用X11、WM、总线及所属辅助进程已清理。远端临时测试目录、Windows计划
任务及本轮RDP客户端已清理，保留原有SSH与既有未跟踪文件，不纳入提交。
原工作区旧软件绘图／位图测试重写了原有PNG产物，未顺带修改这些测试。

## 表格边框范围与固定滚动槽（2026-11-13）

- [x] 整体外框、内部网格、数据四边及含滚动槽的紧包围轮廓分别控制。
  grid-horizontal/vertical只画内部线；新增grid-bottom/right独立控制末项，
  grid-top/left继续控制数据首边。新增outline-horizontal/vertical包围可见
  数据与固定槽位，无条时紧包数据、有条时包围内部视口。均使用既有Style／Part，
  无新增公共方法、控件模式或声明式协调状态。Basic／Modern沿用中性色。
- [x] 斑马色只覆盖实际单元格；当前Grid保留框外滚动条，也可只画数据轮廓、
  只画含槽轮廓、只画内部线或叠加整体外框。短表横滚仍固定在视口底部，框内空白
  不补网格。轮廓线带在布局中预留，交点不重复合成；交汇角沿用trough底色。
  增删末行时失效相关已实现行，空／非空切换失效表头，保留单元格身份和虚拟化。
- [x] 旧源码overlay下最终新增回归明确失败，覆盖独立末边、仅内部线、五种滚动
  /空表组合、增删末行及交汇角；并非编译失败。修正后1x／2x预乘RGBA像素、
  线带避让、极小分配、背景范围与语义计数断言通过。旧fixture显式补bottom/right，
  保留原末项、几何和像素断言；空表底边改由明确grid-bottom配置，不削弱覆盖。
- [x] `env -u DISPLAY go test ./widgets/... ./theme/... ./example/demo/... ./tests/window/widgets/table -count=1`
  及新增窗口程序编译通过；`env -u DISPLAY go test -race ./widgets ./widgets/ui ./theme/basic ./theme/modern -count=1`、
  受影响包／Demo／三个表格窗口程序的go vet及git diff --check通过。
- [x] Linux amd64 / Go1.25.8，专用Xvnc / Xfwm4 4.16.1：新table_borders程序
  完成Modern亮色Software 1x／2x、OpenGL 1x、Modern暗色OpenGL 2x及Basic
  Software 1x五组，最终源码各9次CHECK、PASS和退出0。覆盖五种边框组合、
  三张表的无条／仅横条／双条、真实双向拖动不选行、重建、配色及原生截图。
  原table程序GUI／UI入口各以3行的grid、outline-scroll启动，Software 1x
  的F6公开几何／内容像素断言、截图及正常退出0也通过。
- [x] Windows10 build19045 amd64 / RDP / Direct2D 1x用最终二进制完成同样
  新窗口流程，9次CHECK、PASS、退出0，任务最终Ready、LastTaskResult=0。
  Windows amd64／macOS arm64的widgets、widgets-ui、两主题测试和新窗口
  程序交叉编译通过；实际执行的测试／Windows窗口二进制SHA-256与本地相符。
- [x] Windows10与macOS15.7.7 arm64原生各通过widgets 920项、widgets-ui
  42项、Basic 13项、Modern表格定向3项测试及子用例，无失败或跳过。Windows
  最终使用cmd保留原始UTF-8日志，避免PowerShell重定向损坏中文用例名；
  原始记录保留。Modern其余原生测试本轮未执行，不把定向结果称为整包通过。
- [x] 原工作区最终`env -u DISPLAY go test ./...`仍失败：未跟踪旧例程／测试
  使用已移除的SetTitle／Show等API，ui旧测试结构字段过时，Typography缺少
  DISPLAY；关键诊断与上一轮一致。未修改这些文件、删断言或扩大skip。
- [x] 已跟踪源码加本轮两个新增Go文件的仓库外副本，在专用显示下执行
  `CGO_ENABLED=0 go test -json -count=1 ./...`退出0：73个有测试包，5619项测试
  及子用例通过、11项按原条件跳过，133个包无测试。最终窗口采样点修正后更新
  副本并执行`CGO_ENABLED=0 go test -json ./...`再次退出0，Go源码逐字节与
  最终工作区一致。跳过为既有手动窗口／输入、跨应用剪贴板、macOS签名及iOS
  SDK条件，不代表场景通过；旧测试仅改专用显示剪贴板并在副本生成PNG。
- [ ] macOS窗口沿用此前选择跳过；其他WM、Wayland、Windows11、非RDP
  Windows、其他缩放／后端及移动端未执行，原生包测试不代替窗口验收。

设计与样式示例见[TableView](DesignTableView.md)和[滚动外框](DesignScrollFrame.md)。
证据目录：`/tmp/goui-table-borders-_30192gy`。before-final.log为正式旧源码负对照；
保留定向／race／vet、两种全仓结果、跨平台元数据、原生包日志及原生输入截图。
窗口用例初始READY早于完整分配，现以有效窗口局部位置判定；早期记录保留。
Windows最初在小数行高边界取样读到行背景，最终取2 DIP线带内部，未放宽颜色
容差；修正后Linux和Windows窗口重新执行完整流程通过。以上属于窗口检查修正，生产代码
未因平台采样差异增加偏移、延时或分支。

远端临时测试目录、Windows计划任务和本轮RDP客户端已清理，保留既有SSH连接；
专用X11、WM、总线及辅助进程已退出，原有未跟踪文件未纳入提交。

## 表格内部滚动槽与样式归属（2026-11-12）

- [x] 内部ScrollView／ScrollBar显式使用所属TableView的StyleName；复用已有
  frame/trough/thumb，无新公共API、部件类型、专用corner Part或滚动状态。
  Basic／Modern内部frame透明无框，轨道与普通表头同色并方形收口，滑块保留
  通用状态色／圆角。整体外框归TableView，TextView和普通ScrollView未改变。
- [x] 表头滚动槽补位仅绘背景和底部分隔线，不扩展单元格网格，不加语义节点或
  动作。新增回归在旧源码下失败；修正后所属样式／状态像素、1x／2x半透明合成、
  指针事件滚动及补位点击检查通过。既有外框fixture补frame无框规则以维持其
  测试意图，原几何与滚动同步断言保留。widgets全子包／两主题／Demo定向、
  widgets／widgets-ui／两主题race、受影响包vet及`git diff --check`通过。
- [x] Linux amd64 / Go1.25.8，专用Xvnc / Xfwm4 4.16.1下，窗口程序在
  Modern亮色Software 1x／2x、OpenGL 1x，以及Modern暗色OpenGL 2x、Basic
  Software 1x五组完成断言、PASS和退出0。覆盖真实滑块拖动且不选中行、方形
  轨道／表头补位像素、两张表样式隔离、列收缩／双轴滚动／恢复、声明式重建、
  配色切换及小数视口末行完整显示；少量行的视口空白没有网格。
- [x] Windows10 build19045 amd64 / RDP / Direct2D 1x完成相同窗口场景，
  10次CHECK、PASS及退出0；计划任务最终Ready、LastTaskResult=0。Windows
  amd64／macOS arm64的widgets、widgets-ui、两主题测试及窗口程序均交叉编译
  通过；远端实际执行的测试二进制SHA-256与本地相符。
- [x] Windows原生widgets／widgets-ui／Basic共961项测试及子用例通过，macOS
  15.7.7 arm64对应964项通过，均无失败或跳过。两端Modern各65项通过，包含
  本轮TestTableScrollParts，另有1项TestThirdPartyRegistrationStartup因环境
  失败：Windows临时目录没有go.mod，macOS SSH会话PATH没有go。保留完整
  失败日志；不将Modern整包算作通过。两端单独执行本轮Modern表格回归均通过，
  未改断言、增加skip或安装工具链；该注册集成测试在本地定向及隔离全量通过。
- [x] 原工作区`env -u DISPLAY go test ./...`已执行但失败：既有未跟踪旧API
  例程／测试阻止编译、Typography无DISPLAY；21条关键诊断与上一轮按多重集
  比较相同，无新增项，不把该结果算作全仓通过。
- [x] 已跟踪源码加本轮三个新增回归文件的仓库外隔离副本，在专用显示下执行
  `CGO_ENABLED=0 go test -json ./...`退出0：73个有测试包、5608项测试及子用例
  通过，11项按原条件跳过，132个包无测试文件。跳过涉及手动输入／窗口状态、
  跨应用剪贴板、macOS签名和iOS SDK，不代表这些场景已验收。旧测试修改了
  专用显示的剪贴板并生成PNG，不影响用户桌面。10个本轮代码／测试文件与最终
  工作区逐字节相同，既有未跟踪文件保留、不纳入隔离结果或提交。
- [ ] macOS窗口沿用用户此前选择跳过；不将原生包测试或交叉编译算作窗口验收。
  Wayland、其他WM、Windows11、非RDP Windows、其他后端／缩放及移动端未执行。

设计见[TableView](DesignTableView.md)和[ScrollView外框](DesignScrollFrame.md)。
证据目录：`/tmp/goui-table-scroll-style-qcema6gc`，保留旧源码负对照、定向／race／
vet、五组Linux及Windows截图／检查日志、两种全仓结果、远端包测试与失败明细。
临时原生测试目录、Windows计划任务与本轮RDP客户端已清理；专用X11、WM、
总线及所属辅助进程无残留，保留既有SSH连接。

## 表格手动列宽与自动分配（2026-11-12）

- [x] 按已确认方案区分手调和自动分配：目标从当前实际边缘起算，左侧保持，
  右侧按MinWidth借空间，释放空间先减少溢出、再恢复基础宽度及Expand。
  只改目标基础Width／Resize；松手和普通重建保留结果。外部分配面积或列几何
  配置变化恢复自动分配；显式程序写入使旧手势失效，Esc不能覆盖新值。
  手调伸展末列允许留白或溢出，Expand不被关闭。设计见[TableView§7.2](DesignTableView.md#72-列宽拖动)。
- [x] 旧源码overlay下的新事件分发／受控重建回归失败，包含收缩列实际宽度反向
  变化、左侧列跳动和程序写入被旧手势覆盖。同一新窗口用例用旧源码构建，在
  第一次Size拖动后报左侧列actual=190.125、want=181.5并退出1。修正后包内
  回归覆盖连续拖动、右侧恢复／伸展、已有空白／溢出、上下限、原点、Esc、
  水平偏移、滚动条占位、外部配置失效及相同基础宽度的有效实际变化。
- [x] widgets全子包／Demo／原table程序定向测试通过，最终
  `env -u DISPLAY go test -race ./widgets ./widgets/ui -count=1`、
  `go vet ./gui ./widgets/... ./theme/... ./example/demo/... ./tests/window/widgets/table ./tests/window/widgets/table_resize`
  和`git diff --check`通过。无新增公共API或平台代码变更，UI沿用已有协调。
- [x] Linux amd64 / Go1.25.8，专用Xvnc / Xfwm4 4.16.1下，新窗口程序在
  Software 1x、OpenGL 1x／2x各完成八步数值检查、正常退出0：Size→Description、
  每次OnResize重建、普通Rebuild、Esc恢复上次手调、伸展末列手调及恢复自动
  分配。最终源码重建复核三组全部通过，检查实际后端／PixelScale，保留原生
  截图。原table程序GUI／UI入口的100行grid在Software 1x连续拖动Size +24、
  Description -32 DIP，F6公开几何检查及正常退出0也通过。
- [x] 原工作区`env -u DISPLAY go test ./...`已执行但失败：既有未跟踪旧API
  例程／测试阻止编译、Typography无DISPLAY；21条关键诊断与上一轮按多重集
  比较相同，无新增项，保留相关文件及原断言。不把该结果算作全仓通过。
- [x] 已跟踪源码加本轮新增文件的仓库外隔离副本，在专用显示下执行
  `CGO_ENABLED=0 go test -json -count=1 ./...`退出0：73个有测试包、5603项测试
  及子用例通过，11项按原条件跳过，132个包无测试文件。最后补齐拖动准入的
  生命周期／显隐检查后，更新隔离源码并执行`CGO_ENABLED=0 go test -json ./...`
  再次退出0。跳过涉及手动输入／窗口状态、跨应用剪贴板、macOS签名和iOS SDK；
  不代表这些场景已验收。旧测试修改了专用显示的剪贴板并生成PNG，不影响用户桌面。
- [x] Windows amd64及macOS arm64的widgets／widgets-ui测试和新窗口程序
  交叉编译通过，最终上传的五个二进制SHA-256均与远端相符。Windows10
  build19045 amd64原生widgets／widgets-ui共945项测试及子用例通过，macOS
  15.7.7 build24G720 arm64共948项通过，均无失败或跳过。Windows / RDP /
  Direct2D 1x最终二进制重新完成八步原生检查、PASS及退出0，任务状态Ready、
  LastTaskResult=0；交叉编译、原生包测试与窗口输入结果分别保留。
- [ ] macOS15.7.7 arm64 / VNC桌面锁屏，用户明确选择本轮跳过窗口验证；不将
  原生逻辑测试或交叉编译算作拖动场景通过。其他WM、Wayland、Windows11、
  非RDP Windows、其他缩放／后端和移动端未执行。

证据目录：`/tmp/goui-table-manual-o04wq978`。正式负对照为
before-overlay-final.log和linux-old.log；逻辑／race／vet、两种全仓结果及原生
检查日志分别保留。Windows包装器最初未引用测试参数而解析为-test，之后交互
启动的账号名映射失败，分别通过引用参数、使用当前用户SID修正。最终复核首次
仍用重启前窗口坐标，未命中Size手柄，phase1报告actual=81.5、want=105.5；
按新原生截图坐标重新完整执行八步通过，没有放宽断言。原始记录保留在
native-win-initial.log、native-win-account.log、windows-coordinate-miss-probe.log，
最终原生结果为native-final-test-summary.json、windows-driver-final.log和
windows-native-results.log。早期辅助代码／类型名编译诊断保留，不作为旧行为负对照。

窗口、远端临时目录及Windows临时计划任务均已清理；释放输入并断开本轮创建的
RDP/VNC客户端，保留原有SSH。专用X11、WM、总线及所属辅助服务清理后无残留。
既有未跟踪文件保留，不纳入提交。

## 表格列分配、内部Part及完整内容边线（2026-11-12）

- [x] 第一批：所有可见列在可用宽度不足时等量收缩至各自MinWidth，下限不足再
  横向滚动；Expand只决定多余空间，Resizable只决定用户拖动。实际分配不改写
  基础Width、不发Resize；空间恢复后从基础宽度重新分配。已知零视口与尚未分配
  的状态分开，不引入Shrink或兼容模式。
- [x] 第一批包内回归在旧实现失败；修正后widgets/widgets-ui/Demo/既有table
  窗口程序包测试通过，widgets/widgets-ui race通过。覆盖下限重新分配、固定列、
  零视口、7007组小数宽度、恢复/伸展、实际滚动条占用、拖动取消及声明式重建。
  既有固定宽度横向滚动场景显式设置MinWidth，保留原断言；可见列恢复场景留足
  视口以继续验证原顺序/身份，平衡宽度场景明确扣除外框/滚动条。测试期望调整
  是默认分配契约修订，不是删除覆盖。表格窗口F6按MinWidth校验实际列宽。
- [x] 第二批：表头、表头文字/分隔线/排序、网格、行/条纹/选择/当前轮廓全部
  迁移到所属StyleName的明确Part；无新局部样式系统，不保留旧全局选择器。
  Label及ui.Label增加显式StylePart，复用字体度量/颜色缓存和StyleChanged。
  Basic/Modern完整定义平级Part，默认配色/线宽/圆角不变；应用自建单元格样式
  与内容绑定不受表格改名影响。相关主题、Demo断言、窗口例程样式同步迁移。
- [x] 第二批旧表格实现不能通过独立Name/Part颜色及网格测量回归；修正后GUI、
  widgets全子包、Basic/Modern、Demo、table窗口程序包及隔离副本UI包通过。
  GUI/widgets race通过；widgets-ui组合race曾在启动时segfault，独立完整复核
  通过，暂未确认该次启动失败原因，不将组合执行记为全部通过。证据包括
  parts-before/targeted/race、parts-race-ui-final及label-part。
- [x] 第三批完整边缘：新增所属表格的grid-top/grid-left，表头上方及首个可见列
  预留独立色带，末行/末列沿用独占底/右带；横线拥有角点，半透明交点只合成一次。
  首列随显隐/顺序更新，内容不盖线，空模型只画表头；默认主题仍为视口框/细行线，
  例程grid模式改为完整单元格边缘并关闭视口框。旧实现的新布局/像素/空表回归
  失败，修正后widgets全子包/主题/Demo/table程序包通过；新增1x/2x预乘RGBA
  断言，容差1字节。既有外框专用fixture显式关闭新增首端边线，保留几何断言。
- [x] 第三批滚动修正：ScrollView在float64中向外取整数DIP范围，再向外表示为
  float32；滚动条、Snapshot、Reveal、编辑器及自动滚动统一范围，移除消费端
  的二次floor。不改应用视口高度/内容尺寸。18组普通/虚拟内容×三方向×三入口
  的旧行为回归失败；修正后GUI/widgets全子包/Demo通过，新增不足1DIP溢出及
  五种小数表格视口末行断言。旧TextView末端稳定性仅改正确整数终点，保留稳定性
  断言。证据为scroll-before-final/targeted/final日志。
- [x] 最终`go test -race ./gui ./widgets ./widgets/ui -count=1`及
  `go vet ./gui ./widgets/... ./theme/... ./example/demo/... ./tests/window/widgets/table ./tests/window/widgets/table_contracts`
  通过，`git diff --check`通过。原工作区`env -u DISPLAY go test ./...`已执行但
  失败：未跟踪旧API例程/测试、Typography无DISPLAY；关键诊断去掉耗时按多重集
  与上一轮完全一致，保留这些文件及其原断言，没有把环境失败算作通过。
- [x] 已跟踪源码及本轮新增文件组成的仓库外隔离副本，专用显示下执行
  `CGO_ENABLED=0 go test -json -count=1 ./...`退出0：73个有测试包、5579项测试
  及子用例通过；11项按原条件跳过（手工输入/窗口状态、跨应用剪贴板、macOS
  签名、iOS SDK），131个包无测试文件。源码清单与完整JSON日志保留；这不代表
  原工作区全仓通过，也不代表跳过的场景已验收。
- [x] Windows amd64/macOS arm64交叉编译GUI/widgets/widgets-ui测试及新窗口
  程序通过。Windows10 build19045 amd64 / RDP / Direct2D 1x、macOS15.7.7
  build24G720 arm64 / VNC / OpenGL 1x各完成同一声明式窗口的8次检查、正常
  退出0；各947项相关GUI及完整widgets/widgets-ui测试和子用例原生通过，无跳过。
  八个上传二进制SHA-256已核对；交叉编译与原生结果分别保留。
- [ ] 其他WM、Wayland、Windows11、非RDP Windows会话、Windows/macOS其他
  缩放/绘制后端、移动端未执行。未以RDP传输截图作逐像素色准结论；原生窗口
  外观观察与Software重绘子树的像素断言分开记录。

独立声明式窗口`tests/window/widgets/table_contracts`已在专用Xvnc/Xfwm4下完成
Software 1x、OpenGL 1x及OpenGL 2x暗色三组：收缩→最小宽度横滚→恢复伸展、
重建、切换独立表头配色/字体度量、End定位小数视口末行及正常退出，每组8次检查。
另核对实际后端/PixelScale、原生截图首端边线与空白区域sRGB RGB8像素（精确相等）。
旧table窗口程序的UI三行grid及GUI空表grid在Software配置下F6断言、外观及
正常退出也通过。Linux构建/验证环境为amd64、Go1.25.8、Xfwm4 4.16.1。

早期widgets-ui race曾在进程启动时segfault；独立完整复核和最终组合race通过，
另对修改前基线及当前源码分别启动三次widgets-ui race，六次均通过，未重现。
原因未确认，不归类为已证实的既有失败，也不将原组合执行记为全部通过；保留
`parts-race.log`、`parts-race-ui-final.log`、`final-race.log`及
`race-startup-comparison.json`。测试窗口、包装器、专用显示/WM/总线及所属辅助
服务均核对并清理；释放输入并断开本轮RDP/VNC，保留原有SSH连接。隔离全仓的
旧测试操作了专用剪贴板并输出PNG；原工作区旧测试也按原行为重写未跟踪PNG，
均未纳入提交，不影响用户桌面或系统配置。

本轮证据目录：`/tmp/goui-table-improvements-y9t7wgls`。第一批记录为
`shrink-before-final.log`、`shrink-final.log`及`shrink-race.log`；Part、滚动、完整
边线分别保留before/targeted/final日志，原生结果见linux-native-results.json、
native-tests-summary.json和两个远端contracts.log/exit。早期新测试辅助代码的
API拼写修正后才运行正式旧行为对照；窗口用例按实际非零完整分配判断READY，
不把初始零尺寸帧当就绪。保留初始诊断，未修改生产路径掩盖断言。

## 正文待布局时保留标题栏拖动（2026-11-12）

- [x] GUI 将下一帧 `layoutDirty` 与已完成的 chrome 几何分开；正文普通
  RequestLayout 不再禁用 HeaderBar、标签栏空白拖动、双击历史或缩放光标。
  根替换、窗口尺寸/状态/显示及 ControlsBounds 变化仍撤销几何和候选；正文、
  有界 reservation 重排及自绘按钮全部布局完成后才提交有效几何。布局中查询、
  回调中真正的几何失效和 HeaderBar 重新挂载仍受保护。无同步布局、新公共 API
  或平台补偿，设计见 [DesignWindowChrome](DesignWindowChrome.md#completed-chrome-geometry-and-pending-content-layout-2026-11-12)。
- [x] 新增包内回归覆盖 GUI 手势及原生命中两条入口：按下前/期间请求布局、
  Arrange/BeforePaint/聚焦回调持续请求、重复拖动和双击、真正的失效与恢复、
  布局期间重入和重新挂载。旧源码 overlay 下正向用例失败、保护用例通过；
  修正后 GUI 完整测试通过。既有聚焦回调断言按新契约允许普通 RequestLayout，
  保留 dirty 未被消费及失焦、尺寸、状态、原生按钮变化的拒绝断言。
- [x] Linux amd64 / Go1.25.8，专用 Xvnc / Xfwm4 4.16.1 合成桌面：
  `tests/window/gui/chrome_layout` 在 Software 1x、OpenGL 1x/2x 分别完成
  HeaderBar、真实 TabBar 空白处拖动及 Count 按钮，共9组通过。每次正文
  Arrange 都请求下一帧布局；断言实际窗口位移、计数、标签选择及 Snapshot，
  核对实际后端资源类型和 PixelScale。旧源码在相同桌面的两种拖动均位移0、
  退出1；修正后拖动移动窗口，按钮只计数且不移动。
- [x] Windows10 build19045 amd64 / RDP / Direct2D 1x 和 macOS15.7.7
  build24G720 arm64 / VNC / OpenGL 1x 各完成上述3组原生窗口操作，均退出0。
  两平台各123项相关 GUI 测试及子用例原生通过、无跳过；上传二进制 SHA-256
  已核对。Windows/macOS GUI 测试和新窗口程序交叉编译也通过。
- [x] GUI/widgets/widgets-ui/Demo 定向测试、
  `go test -race ./gui ./widgets ./widgets/ui`、
  `go vet ./gui ./widgets ./widgets/ui ./tests/window/gui/chrome_layout`
  及 `git diff --check` 通过。原工作区 `env -u DISPLAY go test ./...` 已执行但
  失败：未跟踪旧 API 例程/测试和 Typography 无 DISPLAY；关键诊断去除耗时、
  按多重集比较与上一轮一致，无新增诊断。保留这些文件和原有断言。
- [x] 为覆盖被上述旧文件阻断的已跟踪源码，以 `git archive HEAD` 加本轮改动
  在仓库外隔离副本、专用显示下执行 `CGO_ENABLED=0 go test -json -count=1 ./...`，
  73个有测试包通过，5538项测试及子用例通过；11项按原条件跳过（手工输入/
  窗口状态、跨应用剪贴板、macOS签名和iOS SDK），130个包无测试文件。
  这不代表原工作区全仓通过，也不代表跳过的桌面场景已验收。
- [ ] 其他 WM、Wayland、Windows11、非RDP Windows 会话、Windows/macOS
  其他缩放/绘制后端及移动平台未执行；本轮没有改变平台输入或生命周期契约。

证据在 `/tmp/goui-chrome-layout-fix-_cz5cziz`，包含旧实现失败、逻辑/race/vet、
两种全仓结果、跨平台构建/原生测试及窗口日志和截图。Windows SFTP 使用相对
home 路径；初次 PowerShell 测试参数被拆分，改为完整引用后通过，保留原始
失败记录，未修改测试断言。原全仓旧测试按原行为重写未跟踪 PNG；隔离副本的
旧测试也输出 PNG 并操作专用显示的剪贴板，不影响用户桌面。测试窗口、远端
包装器及本轮专用 X11/WM/总线清理后释放输入并断开本轮 RDP/VNC，保留既有 SSH。

## Windows 鼠标消息补读 Alt（2026-11-12）

- [x] Win32 客户区移动/进入、按下/抬起及横纵滚轮的修饰键转换，保留 wParam
  中的 Shift/Ctrl，复用已有 GetKeyState(VK_MENU) 的高位补读聚合 Alt。按下/抬起
  在捕获操作前取快照；非客户区复用同一路径并移除重复查询，leave 仍取最近
  指针快照。无新绑定、事件 API 或 GUI/UI 策略变更，设计见
  [DesignShortcuts](DesignShortcuts.md#windows-鼠标消息的-alt-状态2026-11-12)。
- [x] 新增160组无桌面回归：Alt 的高低位、四种 Shift/Ctrl 组合、按钮位、
  正负滚轮及 XBUTTON 高字。先仅调整可测入口、保留旧转换行为，在 Windows
  原生运行得到80组 Alt 按下失败；补读后完整 Win32 包218项测试及子用例通过，
  无失败或跳过。构建工具为 Linux amd64 / Go1.25.8，上传二进制 SHA-256 已核对。
- [x] 新增 tests/window/platform/pointer_modifiers，严格检查实际输入及事件覆盖。
  Windows10 / build19045 amd64、RDP Session1、Native 1x（720×420 DIP及
  物理像素一致），四组 Alt/无修饰键/Shift+Ctrl+Alt/窗口外按住Alt再切入全部
  通过，共60个 Pointer/Wheel 事件断言；每组均含左右中键、横纵滚轮、进入/
  离开和正常退出。用未修改的旧 Win32 源码构建同一窗口用例，原生移动即报
  modifiers=0、expected=4，退出1。该平台用例不创建 Painter，绘制后端不适用。
- [x] Linux 的 platform/events 及新窗口程序包测试、Linux/Windows 窗口构建、
  `git diff --check` 通过。`env -u DISPLAY go test ./...` 已执行但失败，关键错误
  与上一轮相同：未跟踪旧 API 例程/测试，以及 Typography 无 DISPLAY。
  Windows 目标 `go vet ./platform/windows/win32` 有42条既有 unsafe.Pointer
  诊断；与旧源码 overlay 对照，仅将临时文件路径还原后逐项一致。
- [ ] 物理键盘左右 Alt/AltGr 布局、XBUTTON 真机、Windows11、非客户区桌面路径、
  其他缩放与非RDP会话未执行；纯映射及当前RDP结果不代替这些覆盖。macOS/Linux
  输入实现未修改，不将其他平台编译算作 Windows 原生验收。

证据在 `/tmp/goui-win-mouse-alt-h6qyfa50`，远端临时目录为
`C:\Users\xuyang8\AppData\Local\Temp\goui-mouse-alt-h6qyfa50`。保留旧版失败、
Win32 完整测试、桌面日志/截图、SHA-256、全仓及 vet 对照。早期驱动补齐窗口
就绪等待，并改用未被控制台遮挡的标题栏切回焦点，未修改生产代码规避问题。
全仓旧测试按原行为重写未跟踪 software/output.png、typography/utils/dst.png，
不纳入提交。未修改系统配置或剪贴板；测试只创建自己的窗口、包装控制台和日志。
已确认测试进程和包装控制台均退出，释放输入并断开本轮 RDP 连接，保留原有 SSH。

## Demo 表格文本选区高亮（2026-11-12）

- [x] 定位 `demo-cell-edit` 只提供透明外框、未提供 selection 部件，导致选区
  背景也解析为透明。显式复制当前 Modern 的完整 text-input 规则，再保留原有
  单元格外框覆盖；包含 caret/placeholder，不增加样式继承或修改编辑器内核。
- [x] 新增明暗 × 四种主题色 × 六种状态共48组包内回归，检查选区不透明、
  跟随标准输入框主题并区别行选择，以及 caret/placeholder、透明外框和边宽。
  旧实现48组均失败，修正后通过；Demo 包测试与构建通过。
- [x] Linux amd64 / Go 1.25.8，专用 Xvnc / Xfwm4 4.16.1、Integrated 1x：
  Software 与默认优先 OpenGL 配置下，明暗主题的实际 Demo 拖选、Ctrl+A、
  复制文字、行选择及共存高亮、单次替换的撤销/重做、翻页保留编辑和正常退出
  共51项检查通过（含旧版无高亮对照）。sRGB RGB8 文字内区独立采样与主题填充
  预期一致；旧版选区色像素为0，修正后全选777、部分拖选453。
- [x] `env -u DISPLAY go test ./example/demo/... -count=1`、`git diff --check`
  通过；Windows amd64 / macOS arm64 的 Demo 测试目标交叉编译通过。
  `env -u DISPLAY go test ./...` 已执行但失败，关键错误与上一轮逐项相同：
  未跟踪旧例程/测试使用已移除 API，以及 Typography 无 DISPLAY；无新增失败项。
- [ ] Windows/macOS 原生、其他缩放与原生输入法未执行。交叉编译不代替原生验收，
  默认配置允许 OpenGL 初始化失败后回退 Software，本轮未额外探测实际后端类型。

日志、驱动和截图在 `/tmp/goui-demo-cell-selection-fb303loz`。早期窗口驱动修正了
样例文字、行悬停颜色及多键输入撤销分组的预期，保留原始结果，最终用单次替换
验证撤销/重做，未修改生产输入行为。鼠标/键盘及复制仅操作专用显示和剪贴板。
专用显示、窗口管理器、总线及所属辅助服务已核对并清理。全仓旧测试按原行为
重写未跟踪的 software/output.png、typography/utils/dst.png，不纳入本轮提交。

## Demo ListRow 演示位置（2026-11-12）

- [x] 将基础控件页的“设置条目”完整移到“文本布局”之后，作为页面最后一块；
  区块内容及其余演示代码逐字保留，同步 Demo README。
- [x] `env -u DISPLAY go test ./example/demo/... -count=1`、Demo 构建和
  `git diff --check` 通过。Linux X11 / 专用 Xvnc、Xfwm4 / OpenGL 1x 实际窗口
  复核首屏原有控件顺序及页面下部 ListRow 位置，正常退出通过。
- [x] `env -u DISPLAY go test ./...` 已执行但失败；关键错误与上一轮逐项相同：
  未跟踪旧例程/测试引用已移除 API，以及 Typography 无 DISPLAY。日志和截图
  保存在 `/tmp/goui-demo-row-order-vf98dovr`。未新增或弱化测试。
- [ ] Windows/macOS 原生及其他后端/缩放未执行；本轮仅调整 Demo 区块顺序。

## Switch 关闭态轨道漏底（2026-11-12）

- [x] 复现关闭态细边框的形内透明缺口：旧 PaintStyledBox 在 Software 1x 的完全
  形内像素 alpha 最低为168/255；仅取消内背景单独取整仍有242/255。实际 Switch
  的旧版窗口回归在 Software/OpenGL 分别得到189/188，预期255。
- [x] GUI 对完整四边、背景/边框均不透明且异色的组合，先绘边框色完整外形，
  再绘按完整边宽内缩的背景 Path；共用外框，不单独取整内轮廓，内部消失时保留
  完整边框底色。同色仍单次填充，透明/半透明、选边、独立背景/边框与宿主分步
  绘制保留既有语义；不改主题颜色、Switch 几何/动画/输入/语义或 Painter API。
- [x] 新 GUI 回归384组：四档缩放、四种分数平移、两类圆角、纯平移/旋转/
  非均匀缩放、.5/1/2/10 DIP 边宽及 clip，用独立物理边界/圆方程要求形内
  alpha=255。实际 Switch 新增96组 Basic/Modern 明暗、开/关、正常/悬停/按下/
  禁用及四档缩放；两组回归在旧实现失败，修正后通过，未放宽形内 alpha。
- [x] 保留半透明 Over、选边、外缘、文字、光标和焦点断言；不透明绘制指令预期
  更新为外形底色加内轮廓，增加内轮廓边界/起点/圆角检查。外缘参考在两色不透明
  情况下改为同几何的单次边框色填充，不要求原生填充与中心线描边使用同一 AA
  曲线；其余仍对照独立描边。颜色容差保持1/2字节，不修改既有圆弧容差。
- [x] Linux amd64 / Go 1.25.8，专用 Xvnc / Xfwm4 4.16.1 合成会话：
  Software/OpenGL × Native/Integrated × 1/1.25/1.5/2x 共16组新窗口回归通过。
  每组在四种离屏缩放下覆盖96种主题/状态组合，共1536组；检查完全覆盖区域
  alpha=255、外缘单次覆盖率/颜色、轨道核心颜色、Snapshot 和取消按压不发信号。
  实际后端、PixelScale 与装饰均已核对；OpenGL 为 Mesa23.2.1 llvmpipe。
- [x] CheckButton圆角、CornerRadius容器/按钮组/Popover、BorderSides 共12组既有
  窗口验收通过；另六组 Switch 真实 XTest 输入共168项状态断言、四组双向动画
  采样和 OpenGL 2x 的通知中销毁通过。ListRow 1x 截图复核开/关圆点中心保持，
  Demo 的亮暗、开关/整行动作、820×600窄窗及正常退出通过。
- [x] 隔离的已跟踪源码加本轮改动
  `CGO_ENABLED=0 go test -json -count=1 ./...`：5460通过、11既有跳过、0失败。
  最终源码复查结果相同。
  GUI/widgets/widgets-ui/两主题/Demo 的完整 race 与相关 vet 通过；Windows amd64/
  macOS arm64 的受影响测试目标与窗口例程交叉编译通过，包含 Windows Direct2D
  测试目标。没有把编译记为原生运行。
- [ ] Windows/macOS 原生、Direct2D 原生像素、硬件 OpenGL、真实混合 DPI 与移动
  设备未执行。上述逻辑缩放不等同真实 HiDPI。设计与参考见
  [DesignCornerRadius](DesignCornerRadius.md#不透明异色细边框2026-11-12)、
  [DesignGraphicsColor](DesignGraphicsColor.md) 和 [DesignSwitch](DesignSwitch.md)。

证据在 `/tmp/goui-switch-off-fix-sbskln9c`：旧版失败/候选对照、源码副本、全仓与
race/vet/cross 日志、覆盖率/消费者/交互矩阵及 ListRow/Demo 前后截图。原工作区
`env -u DISPLAY go test ./...` 仍因既有未跟踪旧 API 测试及 Typography 无 DISPLAY
失败，失败详情与前轮相同，无新增失败。旧测试按既有行为更新未跟踪的
software/output.png、typography/utils/dst.png，不纳入本轮提交；隔离测试在临时
源码副本写图片，并操作专用显示的剪贴板。没有迁移或弱化既有测试。
两套专用 Xvnc/Xfwm4、会话总线及所属辅助服务已按专用总线归属核对并清理，
显示套接字已移除。鼠标/键盘及剪贴板测试均使用专用显示，没有操作用户桌面。

## Switch 轨道与滑块共心（2026-11-12）

- [x] 1x 截图及源码确认：FillRoundRect 对齐最终像素外框，旧 Switch 的圆点仍从
  未对齐轨道计算，可能偏上约 0.5 物理像素。新增 graphics/gui Painter.SnapRect
  无副作用查询，复用 Software/OpenGL/Direct2D 的既有规则；Switch 从同一外框
  计算圆心、直径和移动端点，空外框不绘制。椭圆/动画位置不独立取整，配色、
  Measure/Arrange、输入、语义与状态机不变。第三方 Painter 须实现新增方法。
- [x] 新包内回归在旧版失败：四种缩放 × 三种高度 × 四种分数平移 × 五个移动位置，
  共 240 幅 Software 预乘 sRGB RGBA8 图像，用独立边界公式与蓝通道面积重心
  检查圆心（误差 ≤0.03 px）、圆盘二阶矩检查大小与圆形。新增 15 组 GUI 作用域
  测试覆盖父/子偏移、纯平移、旋转、非均匀缩放、错切、幂等和空 clip/Save/Restore。
  原有胶囊覆盖率、变换、裁剪、输入及语义断言保持，未扩大既有容差。
- [x] 新增 tests/window/widgets/switch_geometry：实际宿主及后端 RenderWidget，
  保留子控件分数平移；独立物理边界公式验证圆心（≤0.08 px），再与同后端公共
  FillEllipse 按独立预期几何绘制的标准圆比较蓝通道（≤2/255），防止改变大小或
  变形。旧 Software/OpenGL 均因圆心错误失败。
- [x] Linux amd64 / Go 1.25.8，专用 Xvnc/Xfwm4 4.16.1 合成会话：
  Software/OpenGL × Native/Integrated × 1/1.25/1.5/2x 共 16 组通过；每组额外以
  四种离屏缩放检查 96 幅控件图像及对应标准圆，共 1536 组图像断言。通过实际
  imageResource/PixelScale 核对后端及缩放，不接受装饰回退；OpenGL 为 Mesa
  23.2.1 llvmpipe。首次帧可能仍为初始化 1x，程序等观察到 -expect-scale 后验收，
  3s 未观察到即失败。逻辑缩放不等同真实 HiDPI。
- [x] 同环境 ListRow 1x 桌面截图前后对照：两后端、开启/关闭均从约 -0.5 px
  变为 0～-0.01 px；不是仅检查离屏图像。六组 Switch 正常 XTest 输入共 168 项
  状态断言通过，覆盖点击、拖动/中点/取消、子控件隔离、禁用、键盘、重建、
  Basic/Modern、亮暗及正常销毁；四组双向动画采样存在中间帧且单调到达端点，
  OpenGL 2x 的通知中销毁检查也通过。动画仍使用既有 ConnectFrame，不新增 Timer。
- [x] 隔离已跟踪源码加本轮改动 `CGO_ENABLED=0 go test -json -count=1 ./...`：
  4978 通过、11 既有跳过、0 失败；最终复查相同。GUI/Software/OpenGL/widgets/
  widgets-ui/Demo 的完整 race、相关 vet 通过。Windows amd64/macOS arm64 的
  受影响测试目标与三个窗口例程交叉编译通过，含 Windows Direct2D 测试目标。
- [ ] Windows/macOS 原生、Direct2D 原生像素、硬件 OpenGL、真实混合 DPI 与移动
  触摸未执行；此前远端验收不代替本轮验证。设计/API/参考见
  [DesignSwitch](DesignSwitch.md)、[DesignWidgetPainter](DesignWidgetPainter.md) 与
  [DesignGraphicsColor](DesignGraphicsColor.md)。

证据在 `/tmp/goui-switch-align-1__0wo9o`，含旧版失败、完整源码副本、full-final.jsonl、
race/vet/cross 日志、几何/交互矩阵、动画及桌面截图。原工作区
`env -u DISPLAY go test ./...` 仍因既有未跟踪旧 API 测试及 Typography 无 DISPLAY
失败，失败详情与前轮逐项相同，无新增失败。未迁移/弱化旧测试；旧测试按既有行为
更新未跟踪 software/output.png、typography/utils/dst.png，不纳入本次提交；隔离
全仓在临时源码副本写图片并操作专用显示剪贴板。
首版原生形状检查将理想圆盘方差当作 OpenGL AA 预期，整数基线也不满足；已改为
同后端标准圆逐像素对照，保留独立圆心断言与 Software 独立面积矩检查。原始失败
保留于 initial-* 日志。动画旧驱动的同批快速下/上抬起在 Software 2x 未产生移动，
同一 HEAD 的旧构建也复现；改用 20ms 正常按压后完整矩阵通过，未修改输入代码。
两套专用 Xvnc/Xfwm4、会话总线及按专用总线归属核对的辅助服务已清理，显示
套接字已移除；鼠标/键盘与剪贴板测试均使用专用显示，没有操作用户桌面。

## ListRow 主题层次调整（2026-11-11）

- [x] 参考 libadwaita 1.6.0 的表面、留白和主次排版设计，复用 GOUI 的颜色角色，
  不复制 Adwaita 色值。Basic 使用已有黑白灰、1 DIP 边界和黑色焦点框兜底；
  Modern 复用普通 Button 的中性表面及 4%/8% 状态变化，使用轻边界和既有主次
  文字色。两主题说明字号为标题的 90%，禁用保持行表面；Modern 按行的各状态
  背景检查焦点对比度。没有更改全局 palette、公共 API、行为或语义契约。
- [x] Demo 设置区移除双重 Card，直接排列独立行，8 DIP 行间距、12 DIP 标题区
  间距；同步窗口验收程序与 [DesignListRow](DesignListRow.md)。
- [x] 新回归在原 HEAD 上失败，修正后通过：Basic 清晰边界、Modern 不透明表面/
  文字层次，以及明暗主题 × 125 种 accent 的文字 ≥4.5:1、焦点 ≥3:1。新增真实
  ListRow.Paint 的 Software 1x/2x 常态、悬停、按下、禁用表面与直边像素断言，
  使用预乘 sRGB RGBA8，允许 1 字节量化误差；保留原有输入/语义/布局覆盖。
- [x] Linux amd64 / Go 1.25.8，专用 Xvnc / Xfwm4 4.16.1 合成会话：
  Software/OpenGL × Native/Integrated × 1x/逻辑 2x 八组，加两后端 Basic 1x、
  Modern 24pt 1x，共十二组、230 次 Check 通过。正常 XTest 鼠标/键盘复验整行/
  子控件隔离、Space/Enter、文本输入、下拉、禁用、重建、槽位替换、亮暗、窄窗
  换行与正常销毁。实际 imageResource 类型、PixelScale 与无装饰回退已核对。
- [x] 两后端 × 1x/逻辑 2x × Basic/Modern 亮色/暗色另十二组，桌面合成后 120 个
  背景/直边采样通过；额外检查非激活行不悬停、键盘焦点边界与子按钮焦点切换，
  原十二组也覆盖 Tab/Shift+Tab。实际
  焦点与常态背景对比最低约 3.80:1；OpenGL 为 Mesa 23.2.1 llvmpipe。
- [x] 同环境构建调整前/后 Demo，OpenGL 1x 亮暗截图对照；调整后行表面/边框
  采样、开关像素变化、整行动作状态栏更新、820×600 窄窗与正常退出通过。
- [x] 原工作区针对性命令
  `env -u DISPLAY go test ./theme/basic ./theme/modern ./widgets ./widgets/ui ./example/demo/... -count=1`
  通过。隔离的已跟踪源码加本轮改动与两个新测试文件，执行
  `CGO_ENABLED=0 go test -json -count=1 ./...`：4913 通过、11 既有跳过、0 失败。
  同一组受影响包的完整 race 与 vet 通过；Windows amd64/macOS arm64 的两主题、
  widgets/widgets-ui、Demo 测试目标及 ListRow 窗口程序交叉编译通过。
- [ ] Windows/macOS 原生、Direct2D、硬件 OpenGL、其他 WM、真实混合 DPI 与移动
  触摸未执行；交叉编译与逻辑 2x 不代替这些验证。
- [x] 2026-11-12 按用户授权分主题及回归测试、Demo 及窗口例程、设计及验证文档
  三笔提交。Demo 的开关、整行动作、下拉与只读值已使用独立行表面；提交前复查
  针对性包测试通过，源码与上述桌面验收版本一致。原工作区全仓复查失败详情
  与前轮逐项相同，无新增失败；日志为 precommit-targeted.log 和
  precommit-workspace-full.log。

本轮证据在 `/tmp/goui-list-row-theme-t4muy86m`，含源码副本、回归旧版失败、
full.jsonl、race/vet/cross 日志、窗口断言、状态采样及 Demo 调整前/后亮暗预览。
原工作区 `env -u DISPLAY go test ./...` 仍失败：既有未跟踪旧例程/测试引用
`Window.SetTitle/Show/RequestClose`、`windowMount.runtime/id` 等已移除 API，
Typography 报 `can not open display`；完整失败保存在 workspace-full.log。
未迁移或弱化旧测试；原命令按既有行为更新未跟踪 software/output.png、
typography/utils/dst.png，不作为本轮改动。隔离全仓会操作专用会话剪贴板并在
临时副本写图片。窗口定位驱动首次使用错误英文标题，后按实际 WM_CLASS 修正，
正式 Demo 验证重跑通过。两套专用 Xvnc/Xfwm4、会话总线与所属辅助服务已清理，
显示套接字已移除；辅助服务曾继承启动器 DISPLAY，清理按专用总线归属核对，
鼠标/键盘与剪贴板测试均显式使用专用显示。

## ListRow 设置与操作条目（2026-11-11）

- [x] 新增 widgets.ListRow：标题/说明、独立 Prefix/Suffix、内容驱动行高、48 DIP
  默认最小高度及可调 Padding/Spacing。有限宽度填满，无限宽度按内容；尾部优先
  测量，文字使用剩余宽度换行，极窄约束下间距/插槽不重叠。复用 Label/LinearBox，
  不增加列表模型、选择、设置存储或平台能力。
- [x] 默认不激活；显式 Activatable 接入已有 Click/Key/Motion 与 Focusable，
  Enter/Space 首次按下激活、重复键不重复。子控件赢得点击后不激活父行，键盘
  处理要求行自身焦点。信号检查 Root/准入，插槽 setter 检查重入代次/Root；
  卸载中替换或释放宿主不会被过期操作覆盖。Snapshot 提供 listitem、显示文本、
  有效 click 动作及前后真实语义子树，隐藏内部布局，不伪造 Switch 状态。
- [x] widgets/ui.ListRow 使用稳定 Bin target 和既有 UpdateChild 分别协调插槽；
  属性省略恢复默认、零值生效，闭包更新/Unmount 断开。Activatable 同时声明默认
  Focusable，支持后续显式覆盖，无 Root/BuildContext 特例。Basic/Modern 提供行、
  两个独立文字样式和 focus part。Demo 基础页增加八语言设置卡片、开关、操作行、
  下拉与只读版本值；不进行实际网络/设置写入。
- [x] 包内覆盖插槽归属/重入、约束、语义、禁用、键盘重复/移出取消、后代输入
  隔离、UI 身份/默认恢复、主题和预乘 sRGB RGBA8 的 1x/2x 内部实色像素。
  复用的测试 Painter 补齐 FillRect 转发，保留原 ProgressBar 断言。Linux Pango
  14/26pt 真实换行在执行子测试内锁定 OS 线程，不依赖 DISPLAY。
- [x] Linux amd64 / Go 1.25.8，独立 Xvnc / Xfwm4 4.16.1 合成会话，
  Software/OpenGL × Native/Integrated × 1x/逻辑 2x 八组，另加两后端 Basic 1x 与
  Modern 24pt 1x，共十二组、228 次 Check 断言通过。实际 imageResource 类型/
  PixelScale 与无装饰回退已确认；输入仍为正常 XTest 鼠标/键盘。验证整行/子按钮/
  开关各更新一次、真实输入框编辑/Enter 与下拉不激活父行、按住 Space 不重复、
  Tab 导航、禁用、重建、移除/恢复插槽、亮暗、400 DIP 窄宽换行及正常销毁退出。
  OpenGL 为 Mesa 23.2.1 llvmpipe，逻辑 2x 不等同真实 HiDPI。
- [x] Software Native 1x、OpenGL Integrated 2x 另行复验 Tab/Shift+Tab，检查整行
  键盘焦点边框与子按钮焦点切换；截图确认焦点框完整，计数/身份断言仍通过。
- [x] 专用会话继承用户 fcitx 环境时，普通 TextInput 对照与行内 TextInput 都
  收到按键但无提交；两者切换测试进程到 XMODIFIERS=@im=none 后实际键入
  hello world 均通过，未修改输入框/IME 或用户会话设置。外部定位曾假定后端
  提供 _NET_WM_PID，改为专用桌面上的精确标题并重跑；首帧快照等待有效布局。
- [x] Demo OpenGL 1x 原生鼠标确认设置开关像素变化、操作行更新状态栏，
  820×600 窄窗外观与正常退出。没有把启动成功或图片输出当成十二组行为验收。
- [x] 隔离已跟踪源码 `CGO_ENABLED=0 go test -json -count=1 ./...`：4906 通过、
  11 既有跳过、0 失败。widgets/widgets-ui/Basic/Modern/Demo 的完整 race、相关
  vet 通过；Windows amd64/macOS arm64 的 widgets/widgets-ui、两主题、Demo 测试
  目标及 ListRow 窗口程序交叉编译通过，未原生运行。
- [ ] Windows/macOS 原生、Direct2D、硬件 OpenGL、真实混合 DPI 与移动原生触摸
  未验收；文字支持不代表 RTL 整页镜像。设计/API/参考与具体用例见
  [DesignListRow](DesignListRow.md) 和 tests/window/widgets/list_row。

证据、失败命令与对照、截图/构建保留于 `/tmp/goui-list-row-5uzumlcg`。原工作区
`env -u DISPLAY go test ./...` 仍因既有未跟踪旧例程/测试引用已移除 API 及
Typography 桌面依赖失败，未手工修改这些旧源码。原工作区命令按既有测试行为
更新未跟踪的 software/output.png、typography/utils/dst.png，不纳入提交；隔离全仓
会操作专用会话剪贴板并在临时源码副本写图片，没有操作用户桌面。
十二组验收及补充焦点检查正常退出；两套专用 Xvnc/Xfwm4、会话总线和所属辅助
进程已清理，显示套接字已移除。最终源码全仓复查仍为 4906 通过、11 跳过、0 失败。

## ListRowGroup 连接分组（2026-11-17）

- [x] 新增 widgets.ListRowGroup：纵向线性容器，间距固定 0、交叉轴拉伸、无内边距，
  只连接直接相邻的可见 ListRow。连接几何在每次绘制时由实际可见子控件推导，
  不保存成员注册表：共享边归后一行，前一行省略底边并交出下圆角，首/末可见行
  保留上/下圆角，中间行四角为直角；非行内容截断链条，单行分组保持完整轮廓。
  组不增加选择、动作或焦点，行仍解析自己的样式/状态/输入/语义。
- [x] ListRow.Paint 改为经分组几何绘制：默认 part 与 focus part 都只取行自身
  解析出的样式，focus 重复共享边以保持闭合但保留相同暴露外角。未声明
  BorderSides 与 BorderAll 等价；不改 Painter、三后端、主题规则或行行为。
  无 `list-row-group` 默认规则，避免组背景画在行下面形成第二条轮廓。
- [x] widgets/ui.ListRowGroup 为普通 WidgetView：Mount 创建容器，Update 用既有
  BuildContext.UpdateChildren 协调声明列表，nil 声明省略，按 ID/位置保持行
  身份；Unmount 不改变已挂载行。不新增 Root/BuildContext 特例或对象作用域。
- [x] 包内回归：无间距堆叠/宽度拉伸/隐藏行不占位、非行内容截断、单行不连接、
  圆角与边集推导、焦点补齐共享边、独立行不受影响、组不扩散悬停与点击归属。
  像素回归在 Basic/Modern 明暗之外用显式探针样式（不透明白底、2 DIP 半透明
  红边、8 DIP 圆角）在 1x/2x 断言：外边框与两条共享接缝均为单次绘制的颜色、
  外侧四角透明、内侧接缝两端直角且边框连续、行内部为表面色；预乘 sRGB RGBA8
  允许 2 字节误差。改回不做分组几何时该用例失败，确认能复现旧问题。
- [x] 新增 tests/window/widgets/list_row_group 桌面验收（中文操作说明，正常输入
  分发，不使用 DevServer）：连接布局与语义、点击归属、悬停不扩散、禁用行、
  隐藏后重算接缝、声明重排保持实例、Tab 焦点轮廓、主题与明暗切换，逐步断言
  后输出 AUTO PASS；失败 panic。Software 后端、1x/2x、Modern 亮暗与 Basic
  六组均通过。
- [x] Demo 设置区由独立行 VBox 改为一个 ListRowGroup，共享接缝替代 8 DIP
  行间距；四行内容、ID 与回调逐字保留。同步新增
  [DesignListRowGroup](DesignListRowGroup.md)，并更新 DesignListRow、README 与
  双语能力表。
- [x] Linux amd64 / Go 1.25.8：`go test ./widgets/... ./theme/... ./ui/ ./gui/
  ./example/demo/` 与排除既有未跟踪 `example/*_test` 目录后的全仓
  `go test ./...` 通过；widgets/widgets-ui 的 `-race` 与相关 vet 通过；
  windows/amd64、darwin/arm64 的窗口例程与 widgets/widgets-ui 测试目标
  交叉编译通过。`gofmt` 无差异。
- [ ] Windows/macOS 原生、OpenGL/Direct2D 原生像素、真实混合 DPI 与移动触摸
  未执行。逻辑缩放与交叉编译不代替原生验收；分组几何与行自身 AA 一样，仍受
  独立图层分数像素拼接的限制（见 Roadmap）。

证据：本机 Software 1x/2x 桌面截图（连接行、隐藏后接缝重算、Basic/Modern）
保存在 `/tmp` 下的临时捕获文件；未写入源码目录。全仓测试中原有失败项
（未跟踪 example/*_test 旧 API、无 DISPLAY 的 Typography）与本轮无关。

## ProgressBar 动画与完整圆环（2026-11-11）

- [x] 修复 Surface 合并后桌面 Visible 未随 StateEvent 更新的问题；已知桌面状态
  在 GUI 宿主边界同步可见性与 Snapshot，Unknown 保留上次观察，请求不伪造成功。
  系统 Surface 仍使用 VisibilityEvent；恢复可见时安排布局，让已断开的动画重连。
- [x] 完整圆环改为分别闭合的外顺向/内反向 Hole 轮廓，一次填充；部分圆头弧、
  长条 1.8s、圆形固定 90°/1.4s 运动契约保持不变，不修改平台或绘图后端。
- [x] 新 GUI 状态/恢复布局回归在旧实现失败。独立 progress_regression 在旧构建
  分别报 Visible=false 和 OpenGL 右侧中线 alpha=0；去掉恢复布局的临时变体能通过
  初显，但隐藏期间重设忙等待后 Show 图像不再变化。修正后全部通过，未放宽预期。
- [x] Linux amd64 / Go 1.25.8，独立 Xvnc / Xfwm4 4.16.1 合成会话，
  Software/OpenGL × Native/Integrated × 1x/逻辑 2x 八组通过：实际后端类型/缩放
  已记录，装饰模式无回退；0%/100%/半透明近满圆环两种缩放的中线与圆心像素、
  连续活动图像变化、祖先/原生隐藏恢复、最小化恢复及模式切换均通过。观察 Timer
  不续帧，隐藏/确定进度阶段无持续帧。OpenGL 为 Mesa 23.2.1 llvmpipe。
- [x] 现有 GUI 例程 Software/OpenGL 1x、UI 例程 Software/OpenGL 各 1x/2x，
  共六组原生鼠标/键盘验收通过：屏幕活动图像变化与停止、0%/100% 圆环接缝、
  祖先隐藏恢复、亮暗/主题色、UI 身份/重建、语义与销毁检查。UI 的旧活动 Timer=2
  改为帧驱动后的 0，保留不分配控件 Timer 的有效检查。外部驱动曾误采空行，且
  mousemove --sync 在鼠标未移动时等待；修正驱动并串行重跑，未修改产品来绕过。
- [x] 隔离已跟踪源码 `CGO_ENABLED=0 go test -json -count=1 ./...`：4893 通过、
  11 既有跳过、0 失败。原工作区 `env -u DISPLAY go test ./...` 仍被旧未跟踪
  例程/测试引用已移除 API 及既有桌面依赖阻塞；未手工修改这些旧源码。
- [x] GUI/UI/widgets/widgets-ui race 完整组合重跑及相关 vet 通过。首次组合中 GUI
  段错误；GUI 单跑、同一 HEAD 基线单跑、完整组合重跑均通过，未确认原因，
  保留原始失败及重跑日志。Windows amd64/macOS arm64 的四个测试目标和三个
  ProgressBar 窗口程序交叉编译通过，未原生运行。
- [ ] Windows/macOS 原生、Direct2D、其他 WM/硬件 OpenGL、真实混合 DPI、移动
  设备生命周期未验收；逻辑 2x 不等同真实 HiDPI。设计见
  [DesignProgressBar](DesignProgressBar.md#73-桌面可见性与完整圆环回归2026-11-11)、
  [DesignAnimation](DesignAnimation.md#root-契约) 与 DesignWindowManagement。

构建、像素、截图、旧实现/临时变体、全仓及首次 race 失败日志在
`/tmp/goui-progress-fix-8zagydc5`。全仓既有测试在专用会话操作剪贴板，并在临时
源码副本写图片；原工作区无 DISPLAY 命令也按既有测试行为更新未跟踪的
`platform/graphics/software/output.png`、`platform/typography/utils/dst.png`，不纳入
提交。没有操作用户桌面。
两套专用 Xvnc/Xfwm4/会话总线及所属辅助进程已清理，显示套接字已移除。

## 失活窗口快速拖动 HeaderBar（2026-11-11）

- [x] 独立 Xvnc/Xfwm4 原生事件追踪确认：FocusIn 先于 PointerDown，旧 GUI 强制
  装饰布局失效，随后按下/移动被布局保护丢弃；原生 BeginMove 尚未调用。成功对照中
  NotifyGrab/NotifyUngrab 出现在接管之后，X11 既有按压/按键清理保持不变。
- [x] FocusIn 保留有效 Caption 候选；FocusOut、尺寸/窗口状态及模态变化继续取消。
  聚焦刷新原生按钮并请求重绘，仅实际 ControlsBounds 变化请求布局，原生摆放重试
  继续在绘制时处理。应用回调的布局失效和现有脏几何命中保护均保留，无新增公共 API。
- [x] GUI 回归覆盖无中间绘制帧的聚焦→按下→移动、按下→聚焦→移动、自绘/原生
  按钮、真失焦、尺寸/状态变化、原生按钮几何变化、聚焦回调请求布局及通知中销毁。
  旧实现的三项激活序列与一项原生按钮几何断言明确失败，修正后通过；pixel_snap
  -peer 的操作说明补充快速激活拖动及双击、缩放、按钮检查。
- [x] 修复前 Software 1x：激活快速拖动 12/12，失活快速与按下停 180 ms 后拖动
  均 0/12。修正版 Software/OpenGL × 亮暗色 × 1x/逻辑 2x 共八组，每组上述三类
  各 12/12，共 288/288。终端实际 imageResource 类型和 PixelScale 确认后端与缩放。
  独立 Xfwm4 4.16.1 合成会话，OpenGL 使用 Mesa 23.2.1 llvmpipe；只操作测试窗口。
- [x] Software 亮色 1x、OpenGL 暗色 2x 补充原生输入通过：Count 恰好增加 2，
  HeaderBar 双击最大化/还原，右下缩放，以及按住后切换到对照窗口会取消 Caption。
  更紧凑 XTest 下旧版的停顿仍失败，不把该结果等同于用户全部手动慢拖时序。
- [x] GUI/UI/widgets/widgets-ui race、相关 vet 通过。Go 1.25.8/linux amd64 下，另一
  独立 X11 会话中隔离跟踪源码运行 `CGO_ENABLED=0 go test -json -count=1 ./...`：
  4891 通过、11 既有跳过、0 失败。原工作区 `env -u DISPLAY go test ./...` 和包含
  ui 的针对性测试仍被旧未跟踪例程/测试的已移除 API 引用阻塞，未修改无关文件。
- [x] Windows amd64、macOS arm64 的 pixel_snap、GUI/UI 测试交叉编译通过。
  审查 Win32 的原生 WM_NCHITTEST 和 Cocoa 的 GUI fallback 接入；本次仅修改 GUI。
- [x] 验收窗口与两套专用 Xvnc/Xfwm4/会话总线均已清理，未操作用户桌面。日志、
  事件追踪、截图、Qt 6.8.3 XCB 参考源码和构建保留于
  `/tmp/goui-caption-activation-v6pwjikf`；既有全仓测试涉及独立剪贴板及临时源码副本
  图片生成。
- [ ] Windows/macOS 原生、其他 WM、真实混合 DPI 尚未验证；逻辑 2x 不代表真实
  HiDPI。设计与参考见
  [WindowChrome](DesignWindowChrome.md#activation-and-immediate-caption-drags-2026-11-11)。

## X11 最后一页转移后关闭源窗口的会话收尾（2026-11-11）

- [x] X11 源服务 Destroy 显式结束本服务的活动会话；终态回调由会话保存，资源清理后
  发送一次，不依赖有效窗口 ID。普通 Cancel 在 Drop 后等待结果的规则保持不变。
  GUI 继续用同步提交保护保留成功 Move，无新增公共 API 或标签专属清理捷径。
- [x] GUI 回归覆盖 Drop 内/返回后销毁源、接受/拒绝、正常事件通道的一次终态、
  数据释放、下一次指针拖拽以及迟到旧终态隔离。增加 tab_detach 的
  source-close-repeat 和 native-source-close 入口，断言五次转移、三次空源关闭、
  原页面/输入框/文本/归属及 Mount/Unmount=6/5。
- [x] 修复前二进制在普通关闭、原生先关闭两种顺序下均复现：首次转移成功，第二次
  跨窗拖拽报告 `gui: drag application is unavailable or busy`。修正版独立 Xvnc/
  Xfwm4 4.16.1 合成会话中，Software/OpenGL 各完成 Native/Integrated 1x、Integrated
  逻辑 2x；另完成 Software Native、OpenGL Integrated 的原生先销毁 1x，共八组通过。
  额外临时诊断构建在 Integrated 2x 原生先销毁场景观察到实际 OpenGL；环境为
  Mesa 23.2.1 / llvmpipe（LLVM 15.0.7）。诊断打印只存在于仓库外副本。
  初始驱动误用了外框坐标或 Integrated 窗口按钮区，修正客户区坐标/栏内落点后重跑；
  未为驱动坐标问题更改产品，也未放宽窗口内断言。
- [x] `env -u DISPLAY go test ./gui ./widgets ./widgets/ui ./platform/linux/x11 -count=1`、
  对应 race 和相关 vet 通过。Go 1.25.8/linux amd64 下隔离跟踪源码运行
  `CGO_ENABLED=0 go test -json -count=1 ./...`：4879 通过、11 既有跳过、0 失败。
  原工作区 `env -u DISPLAY go test ./...` 仍被旧未跟踪例程/测试的已移除 API 引用
  阻塞，未修改这些文件；命令和错误保留于 workspace-full.log。
- [x] Windows amd64、macOS arm64 的窗口例程和 GUI 测试交叉编译通过；审查既有
  OLE/AppKit 源终态保存/通知路径，未修改其后端实现。同步更新拖放/标签转移设计。
- [x] 验收窗口、专用 WM、显示服务和会话总线已清理，未操作用户桌面。日志、截图
  及基线/修正版构建位于 `/tmp/goui-drag-source-close-ugfnu071`；既有全仓测试操作
  独立会话剪贴板，并在临时
  源码副本生成图片。
- [ ] Windows/macOS 原生交互、Direct2D、其他 WM、真实混合 DPI、外部进程已投递
  后的源销毁仍未验收；逻辑 2x 不代表真实 HiDPI。

## TabPage 自定义尾部图标（2026-11-11）

- [x] 增加 IndicatorIcon 及声明绑定，复用固定尾部槽位；可关闭时在悬停/焦点下
  切换叉号，不可关闭时保留主体选择/拖动。nil/省略恢复默认表现。
- [x] IconSource 可共享且无须可比较；图标由页面携带，TabBar 各自缓存绘图资源。
  增加 Basic/Modern 独立样式、TabInfo 快照和静态 Dot/Diamond 窗口验收入口。
- [x] `env -u DISPLAY go test ./widgets ./widgets/ui ./theme/basic ./theme/modern -count=1`、
  widgets/UI race 和相关 vet 通过。Go 1.25.8/linux amd64 下，独立 X11 会话中隔离
  跟踪源码运行 `CGO_ENABLED=0 go test -json -count=1 ./...`：4875 通过、11 跳过、
  0 失败。11 项为既有手工交互或宿主平台/SDK 限制，未新增跳过。原工作区直接全仓测试
  仍因旧未跟踪例程/测试引用已移除 API 编译失败，见 workspace-full.log，未改无关文件。
- [x] 独立 Xvnc/Xfwm4 4.16.1 合成会话：Software/OpenGL（Mesa 23.2.1 llvmpipe）
  各完成 Modern 亮暗 1x、Basic 1x、Modern 亮色逻辑 2x，共八组原生输入验收。
  Dot/Diamond/nil 切换、标题几何、按住移入内容区/移出窗口取消与输入焦点保留、
  不可关闭图标的选择/排序，以及 Space/Enter、正常鼠标关闭均通过；拖动未移动窗口。
  Basic 初次图像断言误计悬停背景色变化，改为逐点比较纯黑前景形状，并保留与叉号
  图案不同的断言后通过；未修改产品配色或放宽图案相等条件。
- [x] Windows amd64、macOS arm64 的窗口例程和 widgets/UI 测试交叉编译通过。
  原生图片缓存隔离/悬停复用/清除释放、不可比较源、页面转移和声明式省略恢复均有
  包内断言。日志、截图及临时构建保留于 `/tmp/goui-tab-indicator-5kvwaxqu`；
  验收窗口、专用 WM、显示服务和会话总线均已清理，未操作用户桌面。既有全仓测试
  涉及独立会话剪贴板及临时源码副本图片生成。
- [ ] 未执行 Windows/macOS 原生交互、Direct2D、其他 WM、24pt 字号或真实混合 DPI
  验收；逻辑 2x 不代表真实 HiDPI。测试产物不提交。

## 标签关闭按钮取消按压后隐藏（2026-11-11）

- [x] 内部关闭按钮关闭 FocusOnPointer，鼠标按压保留原焦点，移出后正常隐藏；
  保留 Tab/显式焦点下持续显示及键盘关闭能力，不修改通用 Button 或事件分发。
- [x] 使用不创建原生资源的 GUI Root，补充正常 DispatchEvent 路径回归：移出后
  先布局、松开后才布局、移出窗口；旧实现三项均失败。检查关闭/选择/排序、焦点、
  可见性快照、命中及后续正常关闭。窗口例程补充操作说明。
- [x] 控件、UI、Modern 包测试、widgets race 及相关 vet 通过。Go 1.25.8/linux
  amd64 下，隔离跟踪源码的 `CGO_ENABLED=0 go test -json -count=1 ./...`：
  4869 通过、11 跳过、0 失败。原工作区直接全仓测试仍被旧未跟踪例程/测试的
  已移除 API 阻塞，未改无关文件；未新增跳过或放宽断言。
- [x] 独立 Xvnc/Xfwm4 4.16.1 合成会话、Software/OpenGL llvmpipe 1x × 亮暗
  四组原生输入验收通过：按住关闭按钮移入内容区/移出窗口，按钮在松手前已隐藏，
  松手后保持隐藏；未关闭、切页、排序或移动窗口。原输入框继续接收文字；Tab
  聚焦后移出仍显示，Space/Enter 及正常鼠标关闭各请求一次。旧二进制在同一会话
  明确复现残留。窗口、WM、显示服务和会话总线均已清理，未操作用户桌面。
- [x] Windows amd64、macOS arm64 窗口例程交叉编译通过；未执行远端原生交互、
  其他 WM 或真实 HiDPI。日志与截图保留于 `/tmp/goui-tab-close-cancel-moadjzf0`。
  既有全仓测试涉及独立会话剪贴板及临时源码副本图片生成。
- [ ] 独立后续项：未溢出时，宽度为 0 的 tab-scroll-button 仍占 Tab 停靠点。
  临时窗口探针通过公开 FocusedWidget 读取实际顺序后修正验收步数，未改焦点遍历
  逻辑，也未取消关闭按钮键盘可用性的断言。

## Dialog 顶部 Caption 窄带（2026-11-11）

- [x] Top 模式改为 Dialog 局部顶部默认 40 DIP 窄带，卡片优先、分配边界外不命中。
  增加 BackdropCaptionHeight；零值关闭窄带，非法值归零，只影响输入区域。
- [x] 声明式支持可选高度及重建恢复默认；补充边界、卡片交叠、跨区点击回归，
  窗口例程增加 40/64 DIP 切换。Demo 更新八语提示和操作说明，不覆盖默认高度。
- [x] `go test ./widgets ./widgets/ui ./example/demo/... -count=1`、widgets/UI race、
  相关 vet 通过。回归测试在旧命中逻辑下因窄带下边界、卡片上方空白及零高度失败，
  修正后通过，未放宽断言。
- [x] Go 1.25.8/linux amd64，独立 Xvnc/Xfwm4 4.16.1 合成会话中，隔离跟踪源码
  `CGO_ENABLED=0 go test -json -count=1 ./...`：4865 通过、11 跳过、0 失败。
  初次验收驱动误将 GOUI_PLAT_SCALE=1 用于全仓测试，导致移动端 3x 尺寸断言失败；
  取消该环境覆盖后全仓通过。原工作区直接全仓测试仍因旧未跟踪例程/测试的已移除
  API 编译失败，日志保留，未修改这些无关文件。
- [x] 独立会话 Software/OpenGL llvmpipe 1x 的 `dialog_toast -auto` 通过；实际 Demo
  两种后端 × 亮暗四组原生输入通过：20 DIP 顶部位置拖动，40 DIP 边界与 100 DIP
  上方空白取消，卡片/侧边拖动安全，Tab/Shift+Tab 循环、背景 F5/F6 隔离、Esc/
  取消按钮正常，侧栏遮罩点击不切页。窗口从 (400,200) 移至 (450,232)，大小保持
  1120×800。中文提示换行完整；八语资源测试通过，未逐语桌面验收。
- [x] Windows amd64、macOS arm64 的窗口例程、Demo 和相关包测试交叉编译通过。
  测试窗口与专用 WM、显示服务、会话总线均已清理，未操作用户桌面。既有全仓测试
  会操作独立会话的剪贴板，并在临时源码副本生成图片。
- [ ] 未执行远端原生交互、其他 WM 或真实 HiDPI 验收。日志、截图和临时构建位于
  `/tmp/goui-dialog-caption-strip-onalwegj`，不会提交测试产物。

## Demo 顶部遮罩拖动与外围取消（2026-11-11）

- [x] “菜单与覆盖层”的确认框启用 BackdropCaptionTop 与 CloseOnOutside，复用
  原有模态宿主及关闭回调；更新八语提示、操作说明，标签关闭确认策略不变。
- [x] Demo/八语资源测试与相关 vet 通过；隔离已跟踪源码全仓 4862 通过、11 跳过。
  原工作区旧未跟踪例程及测试仍阻塞直接全仓测试，未改无关文件。
- [x] 独立 Xvnc/Xfwm4、Software/OpenGL 1x 亮暗四组实际 Demo 验收通过：上方
  拖动/单击、两侧及下方取消、卡片/侧边拖动安全、背景 F5/F6 隔离、Tab/Shift+Tab
  循环及 Esc/取消按钮。点击侧栏遮罩不切页，四次窗口均从 (400,200) 移到 (450,232)，
  大小维持 1120×800；测试窗口及专用会话已清理。
- [ ] 未执行远端、其他 WM 或原生 HiDPI 验收。验收驱动的 PID 定位和批量 Tab
  假设已纠正，未修改产品；完整记录见 [Dialog 设计](DesignModal.md#顶部遮罩策略历史验收2026-11-11)。

## Linux 窗口按钮恢复 1 DIP（2026-11-11）

- [x] 修正失活圆形背景接近 Modern 窗口底色而不可见的问题：只将图形与对应圆形
  背景等量混合，保留圆形的常态/悬停/按下配色；原始 1 DIP 几何不变。
- [x] 本轮失活背景/颜色回归及隔离源码全仓 4862 通过、11 跳过，相关 vet 通过；
  原工作区仍被旧未跟踪测试阻塞。X 交点的 RGB 误差预算按两次 8 位合成计，几何断言不变。
- [x] 独立 Xvnc/Xfwm4 Software/OpenGL 1x 亮暗四组验证背景像素在失活前后不变，
  与 Modern 底色保持可见差异；失活图形、悬停、持续拖动及最大化/还原通过。
  同一原生背景断言在修正前明确失败；用户已确认最终外观。
- [x] 从 `43010bd^` 直接恢复原始 captionIcon.Paint：1 DIP 线宽、原始几何及 X
  像素居中；保留当前配色、失活变灰、命中区域和 X11 拖动期间的焦点修复。
- [x] 更新原始几何与 1 DIP AA 的独立像素预期，保留线宽、颜色、命中及分数缩放覆盖。
- [x] 隔离已跟踪源码全仓 4862 通过、11 跳过；相关 vet 及 Windows/macOS 窗口例程
  编译通过。原工作区全仓仍被旧未跟踪用例阻塞；新几何测试在 2 DIP 实现上明确失败。
- [x] 独立 Xvnc/Xfwm4、Software/OpenGL 1x 亮暗色四组：三按钮交互、失活/恢复、
  拖动缩放、五种标题高度及最大化/还原通过；测试会话已清理。
- [x] 用户确认最终外观，按代码与设计/验收记录分开提交。
- [ ] 远端原生及原生 HiDPI 未执行。

## Linux 窗口按钮的 libadwaita 配色（2026-11-11）

- [x] 采用 libadwaita 1.8 的亮暗前景与参考表面、10/15/30% 圆形背景比例；
  失活同时淡化圆形和图形，预合成不透明 RGB，避免 X 交点重复混合。
- [x] 保留 2 DIP 图形、像素对齐、命中区域、窗口焦点与按钮行为；矩形 Windows
  配色保持原值，macOS 原生按钮不变。更新独立颜色期望、几何像素及窗口例程说明。
- [x] 独立颜色/几何像素回归在旧配色失败、新配色通过；隔离已跟踪源码全仓 4862
  通过、11 跳过，GUI race/vet、Windows/macOS GUI 测试目标与窗口例程编译通过。
- [x] 独立 Xvnc/Xfwm4 合成会话、Software/OpenGL × 亮暗色 × 实际 1x/1.5x/2x
  共 12 组验收通过，含三按钮悬停/按下/取消、失活及悬停、持续拖动缩放、五种标题
  高度、最大化/还原/关闭和 RGB 像素。测试进程及专用会话已清理。
- [ ] 原工作区旧未跟踪用例仍阻塞直接全仓测试；未执行远端原生、其他 WM 或真实
  HiDPI 设备验收。一次验收驱动过早读取初始 1x 帧，等待实际 2x 后通过，未改产品时序。
  设计及原生参考见 [WindowChrome](DesignWindowChrome.md#linux-circular-controls)。

## X11 原生拖动期间的窗口焦点（2026-11-11）

- [x] 独立 Xvnc/Xfwm4、OpenGL 1x 复现：抓取期间系统焦点与活动窗口仍为主窗口，
  旧转换忽略 mode，将 NotifyGrab/NotifyUngrab 误报为失焦/聚焦，使按钮变灰。
- [x] Xlib 补齐 FocusChangeEvent 与 mode 常量；X11 临时抓取不转换成 FocusEvent，
  保留真实焦点变化、XIM 过滤及可能遗漏释放的输入状态清理。GUI 样式/API 不变。
- [x] 八组模式与 ABI 回归通过，旧转换的四组 Grab/Ungrab 明确失败；相关 race/vet
  通过。隔离已跟踪源码全仓 4862 通过、11 跳过；原工作区仍因旧未跟踪用例编译失败。
- [x] 独立 Xvnc/Xfwm4 4.16.1、合成开启、Software/OpenGL llvmpipe 1x × 亮暗色：
  持续移动/右下缩放、真实焦点切换、图形像素、点击及按住 F7 验收通过。
  旧可执行文件在同一持续拖动像素断言上失败；原生事件和系统焦点属性已交叉核对。
- [ ] Xlib ABI 测试目标 Linux arm64 编译通过；X11 arm64 被既有 libc 的
  SYS_PIPE/SYS_POLL 阻塞，已独立确认，未扩大修复。其他 WM、真实中文输入法及
  Windows/macOS 原生未验收。测试桌面及窗口已清理，原用户桌面设置不变。
  设计及参考见 [WindowChrome](DesignWindowChrome.md#x11-focus-during-native-moveresize-2026-11-11)。

## Dialog 顶部遮罩拖动（2026-11-11）

- [x] `BackdropCaptionTop` 将卡片上方的遮罩用于窗口拖动，两侧及下方按
  CloseOnOutside 处理。命令式和声明式入口已接入，原布尔入口映射到 All、None。
- [x] 按下和松开均按区域判定，超过 4 DIP 的拖动取消关闭手势。区域、手势与协调
  回归通过。隔离全仓 4852 项通过、11 项跳过，相关 race、vet 通过。
- [x] 独立 Xvnc/Xfwm4 的 Software/OpenGL 1x 自动及原生输入验收通过。
  Windows/macOS 窗口例程构建通过，原生交互待验收。详见 [Dialog 设计](DesignModal.md)。

## Linux Integrated 窗口按钮外观（2026-11-10）

- [x] 圆形按钮采用 2 DIP 图形，收紧轮廓保留图标与点击尺寸；四种图形按整体中心对齐物理像素。
- [x] 失活图形与当前圆形背景等量混合为不透明灰色；复用窗口焦点重绘，保持悬停、按下及启用语义。
- [x] 更新受影响的尺寸/覆盖率预期，新增明确配色和独立像素掩码、X 交叉色回归。
- [x] 隔离全仓 4840 通过、11 跳过；GUI race、相关 vet、Windows/macOS GUI 测试目标编译通过。
- [x] 独立 Xvnc/Xfwm4、Software/OpenGL llvmpipe × 1x/1.5x/2x 六组原生输入验收通过，
  覆盖亮暗色焦点切换、悬停/按下/取消、五种标题高度、最大化/还原/关闭及实际像素颜色。
- [ ] 其他 WM/设备未验收，本轮未执行远端原生验证。原工作区旧未跟踪用例仍阻塞直接全仓测试。
  设计、原生参考与完整记录见[WindowControls](DesignWindowChrome.md#linux-circular-controls)。


## 合成能力 Settings 接入（2026-11-10）

- [x] 合成查询迁入 platform.Settings / gui.Settings / ui.Settings，删除 Platform / Application / App 重复入口。
- [x] GUI 纳入现有快照、两秒检查和 ConnectChanged；UI 复用 Sync 与 Settings 自动更新。
- [x] X11 原生创建仍使用私有即时查询；Windows 保留 DWM manifest 兼容处理。
  Android/iOS 提供仅接入 Composited 的部分 Settings，其他字段如实返回不支持。
- [x] 隔离源码全仓 4836 通过、11 跳过；GUI/UI race、vet、独立 X11 两后端合成器
  on/off 与快照自动更新验收通过。macOS OpenGL 1x 窗口及 Settings 包内测试通过，
  Android APK / iOS Simulator app 正式构建通过，移动端原生运行未执行。
- [ ] Windows 目标编译通过；Windows 10 远端安全中心阻止 EXE，原生验收待允许后继续。
  原工作区旧未跟踪文件仍阻塞全仓测试，详细结果见[设计](DesignTransparency.md#settings-迁移执行记录)。
- [ ] X11 Visible 事实同步、Tooltip/DropDown 不透明降级和运行期表面重建另行处理。

## 编辑光标空闲常亮（2026-11-10）

- [x] 共享textEditor增加10秒单调时间截止，复用500 ms GUI Timer，空闲停止并常亮；
  仅需要由隐藏转可见时请求最后一帧，窗口失焦仍保留常亮光标。
- [x] 明确原位点击/拖选、空边界编辑/导航、文字输入和重新激活恢复；布局、样式、
  普通绘制和悬停不延长截止时间。两种控件的可控时钟回归及旧实现失败已确认。
- [x] 隔离全仓4833通过、11既有跳过、0失败；GUI/UI race、相关vet及受影响目标
  编译通过。独立X11 Software/OpenGL、Windows Direct2D、macOS OpenGL各1x/2x
  的完整10秒空闲、真实绘制请求计数、常亮光标像素和Home恢复验收通过。
- [ ] 移动设备、混合DPI、真实中文IME及Alt+Tab未验收。原工作区旧测试编译阻塞和
  一次Demo瞬时SIGSEGV已分别保留，不改无关文件；设计、范围和复跑记录见
  [文本编辑](DesignTextEditing.md#空闲光标常亮2026-11-10)。

## 同色背景与边框的圆角接缝（2026-11-10）

- [x] 复现Modern选中／三态CheckButton角内alpha仅158的漏像素；通用PaintStyledBox
  对同色、不透明的全边框与背景只填充一次外轮廓，不改控件、主题或Painter接口。
- [x] 颜色按完整16位RGBA比较；保留异色、半透明、选边和独立helper契约。新增
  独立几何／颜色指令回归与真实控件的多状态、小数位置、Transform／缩放像素回归。
- [x] 已跟踪源码隔离全仓4805通过、11既有跳过、0失败；定向race/vet及Windows／
  macOS受影响目标编译通过。原工作区旧未跟踪测试编译失败，未改无关文件。
- [x] 独立X11 Software/OpenGL与交互Windows Direct2D宿主1x/1.25x/1.5x/2x，
  macOS OpenGL宿主1x/2x的真实宿主像素断言通过；窗口程序拒绝后端回退。
- [ ] 移动设备、Windows OpenGL、硬件GPU和系统混合DPI未验收；异色细边框的
  任意分数坐标联合覆盖另行设计。范围与失败记录见
  [圆角接缝修正](DesignCornerRadius.md#同色不透明填充的圆角接缝2026-11-10)。

## 文本右键菜单保留选区（2026-11-10）

- [x] TextInput/TextView 已有非空选区时，右键仅决定菜单位置，不因端点、轻微移动
  或点击其他文字/留白收起选择；无选区仍允许右键定位后粘贴。不增加公共 API。
- [x] 双向拖选后立即右键、真实菜单 Copy、无选区 Paste 和 Snapshot 回归通过；
  删除无用的私有选区命中，原大偏移坐标断言改为绘制选区矩形，保留有效覆盖。
- [x] 隔离全仓 4664 通过、11 既有跳过、0 失败；GUI/UI race 和旧源码负对照通过。
  原工作区全仓命令受已有未跟踪旧文件阻塞，未修改这些文件。
- [x] 本机独立 X11 OpenGL 1x、Windows Direct2D 1x、macOS OpenGL 1x，原生正向
  拖选后右键 Copy/粘贴与反向选择保持通过；macOS Control+单击及远端菜单测试通过。
- [ ] 本轮未重验真实中文 IME、混合 DPI、触摸/笔和移动端；完整范围与开发中
  结果收集失败见[文本编辑设计](DesignTextEditing.md#右键选区保留调整与验收2026-11-10)。

## 列表增量更新与表格连续编辑（2026-11-10）

- [x] 保留 ListModel，新增可选 ListModelChanges/ListChange；SliceListModel 共用
  单一底层信号发布精确增删/替换及 Reset，过期重入通知转为 Reset，不比较泛型值。
- [x] ListView 平移保留行/尺寸缓存和 Reveal，范围外 Widget 不 Unbind；旧通知、
  无效范围和无法应用的重入完整重载。保留正常视口回收，不重新恢复编辑焦点。
- [x] TableView 根据已有 RowID 的共同前后缀发送范围变更，声明单元格沿用原协调。
  包内覆盖追加/插删、真实编辑器/选区/IME替身/历史、旧接口、重入、绑定和快照。
- [x] 新增 tests/window/widgets/table_editing；独立 X11 两后端×1x/2x自动流程及
  OpenGL 1x 原生点击/键入、选区/重建、撤销/重做通过。旧 TableView 源码负对照在
  首字符追加时丢失原编辑器，正式断言拒绝，不将负对照退出算作正常通过。
- [x] 最终隔离全仓4632通过、11原条件跳过、0失败；定向race、相关vet与
  Windows amd64/macOS arm64受影响包/Demo/新例程编译通过。正式移动构建链的
  GUI/UI消费者APK与Simulator app构建通过，裸go build不代表正式移动链。
  源码负对照、开发中失败及结果边界见
  [DesignListUpdates](DesignListUpdates.md#验证记录2026-11-10)。
- [ ] Windows/macOS 原生窗口、系统中文 IME、硬件 GPU/混合 DPI 和移动设备未验收；
  复杂排序的编辑器移动保留不属于本轮承诺。

## Widget 焦点准入与指针聚焦（2026-11-09）

- [x] Widget 增加 CanContainFocus / FocusOnPointer，默认 true；前者控制自身及实际
  子树，后者只限制自身的指针默认聚焦。Focusable 保持原有自身能力语义。
- [x] Window/Surface/Popover、Tab、Modal 初始及恢复、同 Root 重新挂接共用准入；
  关闭准入清除已有子树焦点，恢复不自动聚焦。保留回调重入/销毁的生命周期防护。
- [x] MenuButton/DropDown 的指针打开不重复强制聚焦；显式 Open 与键盘语义保持。
  UI 增加同名 bool 修饰，支持 Modify、局部更新与省略恢复；Snapshot 报告自身配置。
- [x] 隔离的已跟踪源码全仓 4616 通过、11 既有跳过、0 失败；定向 race 通过。
  恢复旧 event.go 的负对照明确复现焦点/IME/选区问题，最终实现通过。
- [x] 独立 X11 的 Software/OpenGL × 1x/2x、Windows 10 Direct2D 1x、macOS 15
  OpenGL 1x 自动断言通过；三平台另验证原生点击、Tab/Space/Enter、文本和重建。
- [ ] 真实中文 IME、触摸/笔、硬件 GPU/混合 DPI 和移动端原生运行未验收。原工作区
  `go test ./...` 被已有未跟踪旧文件阻塞，保留原文件；通过范围和环境问题见
  [设计及执行记录](DesignKeyboardNavigation.md#9-焦点准入与指针聚焦2026-11-09已实现)。

## DropDown 弹窗内容宽度（2026-11-09）

- [x] 默认至少为控件宽度，按首次有限视口的真实行测量扩宽，包含勾选、对称
  安全留白及需要的滚动条/间隔；收起控件独立测量，不扫描全模型。
- [x] widgets 与 widgets/ui 提供 PopupMinWidth / PopupMaxWidth，0 保留默认策略；
  上限及工作区限制优先，省略声明恢复默认值，Bottom 定位复用原有左对齐/退避。
- [x] Open/Refresh 与实际行尺寸变化使自然宽度失效；分配尺寸变化细化有限行估计，
  普通滚动/悬停不持续扩宽。受限宽度下单独预留水平条高度，避免额外垂直条。
- [x] 不修改 gui ListView/ScrollView/Popover 的公共接口；保留已分配几何的测量纯度，
  同步检查已有间隔、命中/快照和像素回归。新增 tests/window/widgets/drop_down_width
  的中文操作说明与实际 Popup/ScrollView 自动尺寸断言。
- [x] 最终已跟踪源码隔离副本、独立 Xvnc/Xfwm4 的全仓 4585 通过、11 既有跳过、
  0 失败；DropDown 定向 race、相关 vet 与 Windows amd64/macOS arm64 交叉编译通过。
- [x] 独立 X11 的 Software/OpenGL × 1x/2x，真实 Popup 自然宽度、用户约束及
  大字号无多余条的自动断言通过；OpenGL 1x 另完成原生鼠标选择/重开/悬停/移出、
  Esc 与退出，截图复核并检查选择信号仅一次。不使用 DevServer。
- [ ] 本轮 Windows/macOS 原生桌面、硬件 GPU/混合 DPI 与移动 Popup 尚未验证；
  验证副本、开发中失败及运行范围见 [DesignDropDown](DesignDropDown.md#执行记录)。

## Root 布局后绘制准备（2026-11-09）

- [x] 增加 `Root.ConnectBeforePaint(func()) signal.Handle`；Window、系统 Surface、
  Popover 在本帧布局和装饰分配后、Painter.Begin 前统一通知。没有布局失效也通知，
  连接不主动续帧，RenderWidget 不触发，不扩充 Widget 或 UI 的生产接口。
- [x] 回调中的布局/绘制请求保留到后续帧；逐回调检查销毁、暂停、目标撤销和代次，
  无效后停止通知与 Begin。保留正常信号断开语义，不引入准备队列或清空所有连接。
- [x] 包内回归覆盖三类宿主顺序、Chrome 有界追加布局、请求合并、Block/Disconnect、
  回调中销毁、目标失效和离屏排除。标准 trace 增加 before-paint 阶段，Capture 的
  Callbacks 合计两种准备回调；panic 清理与既有阶段断言保留。
- [x] 已跟踪源码隔离副本、独立 Xvnc/Xfwm4：`CGO_ENABLED=0 go test -json -count=1 ./...`
  4574 通过、11 既有跳过、0 失败；定向 `go test -race` 通过。
- [x] 新增 `tests/window/gui/before_paint`，中文说明覆盖重绘、布局变化、调整大小和
  Popup。独立 X11 的 Software/OpenGL × 1x/2x 自动验收通过；准备尺寸与 Paint
  当前尺寸一致，窗口和 Popup 的线程/顺序断言通过，不使用 DevServer。
- [x] Windows amd64、macOS arm64 的 GUI/UI/widgets 与窗口例程交叉编译通过；
  正式 `cmd/goui` 构建 Android ARM64 APK、iOS ARM64 Simulator 未签名 app 通过。
- [ ] 本轮未执行 Windows/macOS 原生窗口和 Android/iOS 新信号的真机/模拟器运行；
  构建结果不替代这些验收。原工作区定向命令受未跟踪的旧 `ui/window_lookup_test.go`
  阻塞：`windowMount` 的 `runtime`/`id` 字段已移除；未修改该文件，完整结果指上述
  已跟踪源码隔离副本。设计与契约见
  [Widget Painter](DesignWidgetPainter.md#布局后绘制准备2026-11-09)。

## Android 组织与资源整理（2026-11-09）

- [x] 固定 Android 平台规范；eventfd 基于 x/sys/unix 封装 Signal/Drain；按既有
  platform/application/event/input/window/present 组织，SDK 集中类型化 Java 绑定。
- [x] 分清进程、Activity、逻辑 Window 和绘制目标；保护回调来源和重入。排版复用
  只读具名方法表，可变状态独立；EGL 分步创建，保存原始错误并回滚自身资源。
- [x] 独立 X11 全仓 4551 通过、11 既有跳过、0 失败；定向 race/vet 与两桌面目标
  编译通过。API30 ARM64 1x / SwiftShader 的 Software/GLES 生命周期、JNI/SDK
  异常恢复、事件内销毁/重领、双 Layout 隔离和 EGL 失败后读回像素通过；旧 EGL 对照失败。
- [ ] 全 NULL EGL 查询、解绑错误传播、真机/其他系统/多 Activity 交错等分别待验；
  触摸和 IME 不混入本轮。详见 [第 10 节](PlanMobileAPI.md#10-android-组织与生命周期整理2026-11-09)。

## iOS UIKit 绑定与实现整理（2026-11-09）

- [x] UIKit 按原生类型组织初始化和类型化 Implement helper；GOUI delegate/Scene
  行为保留在 ios，入口、窗口/目标和 Software 提交按职责组织。
- [x] Scene/controller 来源、可重入通知后的身份与有效期检查；保留 GPU gate、
  target lease、代次与 CGImage 释放。GUI/UI 与公共 Window 契约不变。
- [x] 独立 X11 全仓 4551 通过、11 原条件跳过，mobile/mobileentry race 与两桌面
  目标编译通过；正式 Simulator 两后端及未签名 device IPA 构建通过。
- [x] 远端 iOS26.3 ARM64 / 3x：两后端九项绑定/生命周期断言、各两次前后台停绘/
  恢复、最终 UI 释放与 Run 边界通过；旧实现可复现来源断言失败，六个内部像素零误差。
- [ ] Software 四次连续旋转、GLES 旋转、真机、系统实际 Scene 断开重连与 context
  loss 待验；原工作区旧未跟踪例程/测试仍导致全仓命令失败。详细范围、命令和缺口见
  [PlanMobileAPI 第 9 节](PlanMobileAPI.md#9-ios-uikit-绑定与实现整理2026-11-09)。

## Android 原生绑定首批稳固（2026-11-09）

- [x] NDK/EGL/Bitmap 按 API、类型、常量组织；保留原生参数与返回类型。JNI 用具名
  槽位和 A-method 区分返回类型，Unicode/数组转换单独组织，异常消费后可恢复。
- [x] eventfd 唤醒策略移出 libc 绑定，复用 Go syscall；进程级归属不随 Activity
  更换结束，保留 EINTR/EAGAIN 语义与失败释放，补齐并发/耗尽/错误/CLOEXEC 断言。
- [x] 独立 X11 隔离源码全仓 4550 通过、11 既有跳过、0 失败；Android 包 race/vet
  通过。正式 APK 在 API30 ARM64 1x / SwiftShader 下通过 JNI/EGL 常用参数与
  Software/GLES 旋转、后台恢复、GC 和清理；两桌面目标受影响包仅编译通过。
- [ ] 同一模拟器全 NULL 的 EGL 配置数量查询原生挂起，保留完整断言和失败记录；
  未证明其他 Android 版本或真机存在相同问题，不增加生产 workaround。
- [ ] P0 其余资源/失败路径、原生触摸与 IME 仍待推进；本批不修改 GUI/UI。
  命令、失败与边界见 [PlanMobileAPI 第 8 节](PlanMobileAPI.md#8-android-绑定稳固首批2026-11-09)。

## 移动平台稳固优先（2026-11-09）

- [x] 更新 [DesignTouchInput](DesignTouchInput.md)：沿用 PointerEvent 扩展及 GTK4
  Gesture 方向，统一 PointerType 命名，补齐 Android/iOS 原生输入、主线程和取消
  契约；GUI/UI 触摸仍为待实现方案，本轮仅修改文档。
- [x] [PlanMobileAPI 第 7 节](PlanMobileAPI.md#7-平台实现稳固优先2026-11-09)
  固定平台优先顺序与进入上层的条件；保留先前 GUI/UI Surface 成果作为回归消费者。
- [x] 本轮仅文档：新增本地链接 13 项检查通过，git diff --check 通过；已跟踪源码
  的独立 Xvnc/Xfwm4 副本执行 CGO_ENABLED=0 go test -json -count=1 ./...，
  4544 通过、11 原条件跳过、0 失败。未执行新的原生触摸或远端验收。
- [ ] 先复核现有绑定、线程、宿主/目标与资源生命周期，修复确定的问题并按职责整理。
- [ ] 再接 PointerEvent 原生事实，用 platform-only 例程验收 Android/iOS 的阶段、
  ID/索引、取消、坐标、原生线程及释放/恢复；两端 Software/GLES 与未覆盖项分别记录。
- [ ] 平台验收后继续 GUI 按触点路由、单控制器单序列、点击/滚动竞争和触摸聚焦；
  当前暂不开发这些上层行为或增加 UI 声明。
- [ ] IME 另行设计，仍先验证平台事实；Popup/系统服务/SafeArea/真机等独立推进，
  不把所有缺失能力都扩为本轮稳固前置。

## UI Surface 声明（2026-11-08）

- [x] ui.Surface(id) 与 Root().Surface，保留 Window 的管理职责；共享 hostMount、
  内容 Root、默认命令组、快捷键与局部更新。无系统宿主时正常报错，不模拟窗口。
- [x] App.FindSurface 与 FindWidget/FindCommand/FileDialog 的通用宿主 ID 查询；
  Window 查询保持管理子集，跨根协调纳入 Surface。销毁/退出结束订阅，GUI 仍拥有
  Widget 最终释放。只对新管理窗口 Show，不主动显示/调整系统宿主。
- [x] 隔离已跟踪源码及新增文件，独立 Xvnc/Xfwm4 的全仓测试 4544 通过、11 原条件
  跳过、0 失败；UI/Widgets race、新增 Surface 回归连续 10 轮 race 通过。
  桌面 GUI/UI × Software/OpenGL × 1x/2x 八组通过；Windows/macOS 受影响目标
  仅编译，本轮未做两端桌面操作。
- [x] 正式构建 UI APK/Simulator App 与未签名 device IPA；远端 Android/iOS ARM64
  Software/GLES 四组通过。应用构建一次、计数局部构建两次，输入/身份/订阅与最终
  释放符合预期；Android 四次旋转、两端两次后台恢复。初轮异步断言时序失败与最终
  证据见 [DesignPresentationHosts 第 12 节](DesignPresentationHosts.md#12-ui-surface-声明2026-11-08已实现)。
- [ ] 2026-11-09 调整：先稳固平台实现和原生触摸入口，验收后再做 GUI 手势；
  随后独立推进 IME。Popup/SafeArea、多 Scene、iOS 旋转、上下文丢失、真机及
  正式签名分别验证，不以合成输入替代。

## GUI Surface 共享内核（2026-11-08）

- [x] Window 嵌入 Surface，window/surface 组合 surfaceBase，共用既有 rootBase，
  不复制事件/布局/绘制系统。NewSurface 在 Activate 后领取单一系统宿主，可早于
  目标就绪；目标暂失保留控件、文字与逻辑焦点，显式 Destroy 及 Shutdown 最终释放。
- [x] Widget.Surface、IME 绑定、Popover/FileDialog owner、菜单/DropDown/Modal
  迁移公共宿主；装饰和窗口管理继续用 Widget.Window，不为移动实现空管理方法。
- [x] Application.Surfaces、SurfaceInfo、Snapshot/dev 和 diagnostics/HUD 同步；
  WindowInfo 保留别名，Windows 保留管理子集。dev JSON 顶层 windows 改 surfaces，
  客户端需要迁移；仍自行维护 ref，输入经过正常 DispatchEvent/CommitText。
- [x] 单独修正诊断 StopOwner 的线程：在 Shutdown UI 回调清理，而非 Run 返回的
  启动线程；回归验证不同启动/UI 线程。Surface 同步/延后 Painter 创建失败均有断言。
- [x] Go1.25.8 / CGO_ENABLED=0，独立 Xvnc/Xfwm4 的已跟踪源码及本轮新增文件副本
  go test -json -count=1 ./...：4534 通过、11 原条件跳过、0 失败。工作区既有未跟踪
  测试/产物不混入。GUI/dev/diagnostics/UI/Widgets 全包 race；新增 Surface/清理定向
  race 连续 10 轮通过。既有测试只迁移私有构造字段，保留全部有效断言。
- [x] 独立 X11 GUI/UI × Software/OpenGL × 应用缩放 1x/2x 八组通过；Windows amd64 /
  macOS arm64 受影响包、demo 与例程仅编译通过，本轮未做两端桌面交互。
- [x] Android API30 ARM64 1x / SwiftShader、iOS26.3 ARM64 Simulator 3x 的 Software/
  GLES 四组通过真实控件树、实际后端、GC、合成点击和文本提交、两次后台恢复及退出；
  Android 各四次旋转。每组 mounts/unmounts/destroys 各一次，替换目标不重挂控件。
  用例、产物/证据与限制见 [DesignPresentationHosts 第 11 节](DesignPresentationHosts.md#11-gui-surface-共享内核2026-11-08已实现)。
- [x] ui.Surface 声明及协调已完成后续切片，见上方记录。
- [ ] 原生触摸/IME、移动 Popup、SafeArea、iOS 旋转、
  真正 GPU 上下文丢失、多 Scene、物理设备及正式签名安装仍待验证。

## GUI 应用激活与退出（2026-11-08）

- [x] ConnectActivate/ConnectShutdown 与 Run() error 接入。系统宿主平台延迟原生
  服务到 UI 线程，桌面暂保留 Run 前创建兼容；服务初始化失败交给 Run 调用方。
- [x] Quit 只提交一次 UI 清理；激活中的退出跳过后续激活监听者。UI 的首次构建、
  设置/语言连接与协调清理移入生命周期信号，Sync 完成通知等原生回调结束。
- [x] 新增 GUI/UI 独立线程生命周期回归和 [activation 窗口例程](../tests/window/gui/activation/README.md)。
  既有窗口工厂替身显式标明服务已就绪，不削弱原有布局、窗口或样式断言。
- [x] 独立 X11 的 GUI/UI × Software/OpenGL × 1x/2x 八组通过；全仓 4525 通过、
  11 原条件跳过、0 失败。GUI/UI 全包 race 及新生命周期连续 10 轮 race 通过；
  Windows/macOS 受影响 GUI/UI/Widgets、demo 与例程编译通过。
- [x] Android/iOS ARM64 模拟器 Software/GLES 四组通过原生线程、延迟服务、
  一次激活/退出、GC、后台停绘/恢复和释放；Android 另覆盖四次旋转。
  具体范围与证据见 [DesignPresentationHosts 第 10 节](DesignPresentationHosts.md#10-gui-启动与退出切片2026-11-08)。
- [x] GUI Surface/Window、Widget/IME/Popover 宿主查询及 Snapshot/dev 已完成后续
  切片，见本节之前记录；ui.Surface 也已完成后续切片，不将启动切片视为完整移动 GUI 支持。

## 移动系统宿主交付（2026-11-08）

- [x] 平台对象的可选 WindowSource 在原生 UI 线程交付核心 Window，消费方返回事件
  处理函数；尺寸、焦点、可见性和目标更新复用既有事件。不新增服务对象，不伪造管理能力。
- [x] 消费方返回后再绑定，防护回调销毁；目标/Activity/Scene 替换不重复交付。
  移动核心构造去掉请求尺寸/WindowOptions，旧工厂保持迁移用途并拒绝混合交付模式。
- [x] mobile_dispatch 不再使用 NewWindow/Show 创建显示窗口；检查单次交付、更换
  交付函数不重放、初始焦点及原有线程/GC/后台恢复/清理边界。
- [x] 独立 Xvnc/Xfwm4 已跟踪源码副本全仓测试 4516 通过、11 原条件跳过、0 失败；
  mobile race 10 轮通过，Windows amd64/macOS arm64 受影响包与例程仅编译通过。
- [x] Android API30 ARM64 1x / SwiftShader 的 Software/GLES 各四次旋转、两次后台
  恢复；iOS26.3 ARM64 Simulator 3x 两后端各两次后台恢复，四组均通过正式交付路径。
  本机生成 APK/Simulator App/device 未签名 IPA，验证范围与证据见
  [DesignPresentationHosts 第 9 节](DesignPresentationHosts.md#9-系统宿主交付切片2026-11-08)。
- [x] ConnectActivate 和 GUI Surface/Window 已分别完成第 10、11 节后续切片。
- [x] ui.Surface 已完成后续切片。
- [ ] 物理设备、iOS 旋转、多 Scene、触摸、IME、Popup、安全区域及桌面
  原生交互未在宿主交付切片验收。

## 移动原生 UI 主线程调度（2026-11-08）

- [x] [DesignPresentationHosts 第 8 节](DesignPresentationHosts.md#8-原生-ui-主线程调度切片2026-11-08)
  固定 Flutter 合并 UI/platform 线程的适配方向：Go 启动只登记/等待，原生 UI 主循环
  执行 Post、原生观察与绘制；不引入独立光栅线程或另一个 GUI 执行线程。
- [x] 共享 EventLoop 对接后端 wake/线程查询；单任务队列，支持批次、跨线程投递、
  原生观察同步交付、redraw 与重入 RunLoop 的 Quit 完成边界。Android 的 eventfd
  改为进程级唤醒设施，iOS 去掉第二份函数队列与 syncMain 等待桥。
- [x] 新增 platform-only [mobile_dispatch](../tests/window/platform/mobile_dispatch/README.md)，
  资源在 UI 回调创建/释放，报告线程、GC、目标代次与回调退出；同步旧例程线程预期。
- [x] Go1.25.8 / CGO_ENABLED=0，已跟踪源码及本轮新增文件的独立 Xvnc/Xfwm4 副本：
  全仓 4514 通过、11 原条件跳过、0 失败；移动宿主 race 连续 10 轮通过。
  Windows amd64 / macOS arm64 受影响包与测试目标编译通过。
- [x] 远端 Mac15.7.7 ARM64：Android API30 ARM64 1x / SwiftShader 开启
  GLESDynamicVersion，Software/GLES 各四次旋转与两次后台恢复；iOS26.3 ARM64
  Simulator 3x 两后端各两次后台恢复。四组均通过主线程、显式 GC、目标更新、
  UI 资源清理与 Quit 完成检查；包摘要和截图留证，专用模拟器/私有 ADB 已清理。
- [x] 正式 cmd/goui 生成两后端 APK/Simulator App，以及 device 未签名 IPA。
  证据与日志：`/tmp/goui-native-ui-qy_b8s2l`。iOS 旋转、多 Scene、物理设备、
  正式签名安装及本轮 Windows/macOS 桌面交互均未验收。
- [x] 系统宿主交付、ConnectActivate 与 GUI Surface/Window 已完成后续切片，见上方记录；ui.Surface 待接入。
  旧 GUI Window 移动原型仍待迁移，不把平台实验视作 GUI/UI 已可用。

## 呈现宿主与窗口管理：平台接口切片（2026-11-08）

- [x] [DesignPresentationHosts](DesignPresentationHosts.md) 记录基础 Window、同对象的
  WindowManagement，以及 GUI Surface/Window、ConnectActivate 和原生 Popup 的分工。
- [x] 基础 Window 保留绘制目标、事件契约与释放；主动管理迁入 WindowManagement。
  三个桌面后端沿用实现，GUI 调用检查能力；DesktopWindow 暂保留弃用别名供迁移。
- [x] Popup owner 仍为基础 Window；Android/iOS 不用空方法伪装窗口管理，暂保留旧
  平台绘制原型的内部显示钩子。旧 android_gui 例程需等 GUI Surface 切片迁移。
- [x] Go1.25.8 / Linux amd64 / CGO_ENABLED=0，已跟踪源码及本轮文档的临时副本，
  独立 Xvnc/Xfwm4 `go test -json -count=1 ./...`：4508 通过、11 原条件跳过、0 失败。
  新增断言覆盖基础宿主管理请求返回不支持、移动对象不伪装管理能力，以及基础接口
  owner 的真实 Popup 定位/绘制；未纳入工作区既有未跟踪测试。临时桌面已关闭。
- [x] GUI 与共享移动宿主 `go test -race` 通过；Windows amd64、macOS arm64 全仓
  `go test -exec=/bin/true ./...` 通过，仅证明编译/链接，不代表远端原生运行验收。
- [x] `cmd/goui build -package` 经内置基座生成 Android ARM64 开发签名 APK、iOS
  ARM64 未签名 IPA；最小平台例程同时导入 widgets/ui，覆盖 GUI/UI/widgets 编译。
  本轮未安装 App 或执行移动运行验收，IPA 需要开发者签名后才能安装。
- [x] 普通 CGO_ENABLED=0 移动交叉构建仍受原版 purego/cgo 入口限制，正式路径使用
  内置基座而非直接 go build。Linux ARM64 全仓编译另被既有 SYS_PIPE/SYS_POLL
  阻断；从 HEAD 提取原 libc 文件、go.mod/go.sum 独立复现，不扩大本轮修复范围。
  命令、日志、最小构建例程与产物位于 `/tmp/goui-window-management-51dvqxe5`。
- [x] 原生 UI 主线程调度已阶段验收，见上一节；系统宿主交付、GUI/UI Surface/Window
  与激活流程继续单独实现。
- [ ] Android/iOS 原生 Popup、触摸、IME 与安全区域分别原生验证后接入。

## 移动端接口复核与共享边界（2026-11-07）

- [x] 在 AGENTS、Design 与跨层约定中明确共享 GUI 内核、不强求统一应用模型，
  允许桌面/移动分别组织入口与视图；旧生命周期文档保留原型验收并标注后续复核。
- [x] [PlanMobileAPI](PlanMobileAPI.md) 记录原生流程优先的方法、框架依据、接口清单
  与真实应用验证方式；只修改文档，未冻结公共签名或改变移动线程模型。
- [x] 新增本地文档链接 15 项及 diff 空白检查通过。Go1.25.8 / CGO_ENABLED=0，
  已跟踪源码加本轮文档的临时副本，在独立 Xvnc/Xfwm4 中运行 `go test -json ./...`：
  4508 通过、11 跳过、0 失败；未纳入工作区既有未跟踪测试，也未验收新的移动行为。
  日志在 `/tmp/goui-mobile-api-docs-4r3qi56s`，临时桌面已关闭。
- [x] 联合设计启动/线程与宿主/窗口/退出；确认方案及当前切片见上一节。
- [ ] 分主题复核绘制恢复、触摸、文本输入、布局几何与原生服务，验证桌面回归，
  不将已有构建/FFI/模拟器成果作为完整移动 GUI 支持承诺。

## v0.7.0 正式发布（2026-11-06）

- [x] 候选 main `33ce8a9e02f57364f2f18aaed1b36d4ca32ef127`，annotated tag
  `v0.7.0` 已推送；Demo 0.7.0 / build 1，从干净快照及同源 cmd/goui 重建。
- [x] Go1.25.8 / CGO_ENABLED=0，独立 Xvnc :147 / Xfwm4 全仓非缓存4508通过、
  11项按原条件跳过、0失败；相关race/vet、三端桌面包构建及最终程序操作通过。
  两个移动原生验收目录缺少桌面main的既有全量build阻断保留并在发布附件明确记录。
- [x] Linux llvmpipe OpenGL／Software、Windows10 Direct2D、macOS15.7.7 默认
  OpenGL，1x最终附件完成各自输入、菜单、窗口调整和圆角／选边框范围验收。
  Windows以最大化／恢复验证窗口调整；未声称拖边缩放、Windows OpenGL、真实
  混合DPI、全量IME／DnD或物理移动设备已在本轮验收。
- [x] Mac Developer ID / runtime / timestamp，公证任务
  `9e240d1c-d212-47ab-8d6a-4129e52a2eb1` Accepted；最终ZIP解压复核签名、
  票据、Gatekeeper及启动通过。Windows版本资源0.7.0.1，未做Authenticode签名。
- [x] 三端Demo、BUILD-INFO、SHA256SUMS共五份附件经Draft下载、服务端digest、
  公开匿名下载及本地原件比较通过；Release正式发布并设为Latest。公开代理已解析标签，
  独立Go1.24.13消费项目无replace／workspace，Linux/Windows/macOS目标编译通过。
- [x] 双语README下载链接、Demo说明、Roadmap及ReleaseV070同步；截图仍标为v0.6.0。
  发布后的文档提交不移动标签。临时测试桌面与本轮VNC／RDP客户端连接已关闭，
  已有SSH及用户桌面保留。日志与产物在 `/tmp/goui-release-v070-a8zoxrl5`。
- 工具记录：proxy包装器拆分含空格参数，使用Python传递gh参数列表后上传成功；
  remote-computer-use动作返回只是投递确认，使用新画面复核几何，避免重复缩放。

发布地址：https://github.com/golang-gui/goui/releases/tag/v0.7.0 。完整范围见
[ReleaseV070](ReleaseV070.md)及Release的BUILD-INFO.md，不把跳过或编译当作原生通过。

## Go1.24 移动基座补齐（2026-11-06）

- [x] 明确 Go1.24.13 使用 format2，独立驱动摘要与三目标描述，复用对象池和目标资源。
- [x] 驱动、无原生编译器的冷构建、官方133项选择集及用户CGO回归。
- [x] Android/iOS device/simulator基座、内嵌和仅Go构建；Android API30 1x、
  iOS26.3 Simulator 3x的预置App各136pass/1原skip，native各137pass/1原skip。
- [x] 独立X11全仓：Go1.24.13为4507pass/12skip，Go1.25.8为4508pass/11skip，
  零失败；Go1.24额外skip是只支持Go1.25.8的旧format1冷构建。相关race/vet、
  Windows10 amd64与macOS15.7.7 ARM64的Go1.24宿主构建及工具逻辑测试通过。
- [x] 四版本内嵌gzip合计1,933,493字节，仅增加10,430字节；更新文档并拆分本地
  提交，不推送。物理设备、正式签名安装、16KiB设备和SDK再分发审核仍待完成。

## 移动基座对象级构建与用户 CGO（2026-11-06）

- [x] 设计写入 [DesignMobileBase](DesignMobileBase.md)，固定生成源码/原生对象、
  prebuilt/native、环境及缓存契约，不改变 GUI/UI 或原版 Go runtime。
- [x] format2 记录 cgo 生成源码、原生 ELF/Mach-O 对象、辅助头、完整源码摘要、
  生产工具与参数；Go/汇编/导出数据现场编译，保持 format1/Go1.25.8 兼容。
- [x] Go1.25.8、1.26.10、1.27.3 三目标组件与匹配的构建 action，版本描述/对象
  摘要池/共享目标数据分离，内置 gzip 合计1,923,063字节（约1.83MiB）。
- [x] CLI 显式 -cgo=prebuilt|native，未知 cgo/冲突参数不静默调用编译器；native
  保留用户CC/CXX/CGO参数、标准Go构建及目标完整链接，组包按实际构建记录选择。
- [x] 三版本仅 Go PATH 九产物构建；Android API30 ARM64 1x、iOS26.3 ARM64
  Simulator 3x，Go1.25.8 各137通过/1原skip，1.26.10与1.27.3 各133通过/1原skip，
  GLES FBO 1x/2x通过。真实用户C宏的 native App两端各138通过/1原skip。
- [x] Windows10 amd64、macOS15.7.7 ARM64 / Go1.25.8 默认APK/IPA构建及工具
  逻辑测试；macOS原生SDK选择实际测试通过。未声称物理设备/正式签名验收。
- [x] 冻结已跟踪源码及本轮新增文件，独立Xvnc/Xfwm4全仓4505通过/11skip/0失败；
  10原skip+1 Linux不适用的iOS SDK测试；相关race/vet通过。按基础设施、CLI内嵌、
  官方用例及文档拆分本地提交，不推送、不进行公开SDK输入分发。
- [ ] 物理设备、Android16KiB设备、正式签名安装、SDK派生输入再分发审核、
  附加动态库组包和更多Go补丁版本；macOS签名整合、触摸/IME/SafeArea另开切片。

## 移动构建内置最小组件与 Go 组包（2026-11-06）

- [x] 内置精确 Go 1.25.8 基座，目标链接数据与 Go 版本分开；不包含宿主
  编译器、LLD、android.jar、aapt2 或预编译应用。TBD 只保留匹配目标的文档/
  导出组，保留完整符号、重导出和库版本。
- [x] 默认无需 -components，按嵌入摘要安装只读缓存；使用 Go 自动生成宿主
  构建驱动，同一 goui 可执行文件提供链接/归档入口。未知 Go 版本明确失败。
- [x] Go 编码 Android Manifest/五密度图标表；Go APK v2/v3 签名/验签，
  支持用户 PKCS#12 和持久化开发身份。官方 aapt2/apksigner 独立检查通过。
- [x] 源码导出归档复用保留模块路径/语言、源码和依赖 ABI 检查；仅将该模块的
  调试/导出路径归一为工作区形式，并显式区分编译缓存，不修改原有 Go 工具链。
- [x] Go iOS 签名代码、离线 Apple 信任链/profile 签发角色检查、最小授权及
  程序/资源完整性校验；合成身份签名 App 的 macOS codesign --strict 通过。
- [x] Linux 仅 Go PATH、无本地组件参数构建 APK/待重签 IPA/Simulator App。
  远端 Android API30 ARM64 与 iOS26.3 ARM64 Simulator 的 OpenGL ES 上，
  官方标准库选择集与补充检查均137通过、1原skip、0失败，GLES像素通过。
- [x] Windows10 amd64、macOS15.7.7 ARM64 仅 Go PATH 默认组件构建 APK/待重签
  IPA 及逻辑测试通过；Mac 签名测试样本经系统 codesign 严格验签。
- [x] 构建工具图标栅格化不再引入桌面 GUI/FFI，Linux CGO_ENABLED=0 静态构建；
  三目标基座加共享原生数据 gzip 合计3,076,433字节（约2.93MiB）。
- [x] 冻结已跟踪源码加本轮改动，独立Xvnc/Xfwm4全仓4492通过、10原skip、
  零失败；cmd/goui、androidres、mobile/base 的 race 和相关工具包 vet 通过。
- [ ] 有效 Apple 身份的物理 iPhone 安装、Android 物理/16 KiB 设备、新 Go
  版本基座与 SDK 输入再分发审核。它们不因模拟器、交叉编译或格式验签通过而完成。

设计及复现入口见 [DesignMobileBuild](DesignMobileBuild.md#11-内置最小组件与纯-go-组包2026-11-06)。

## iOS Mach-O 独立 Go 链接后端（2026-11-06）

- [x] golink 功能包支持 iOS ARM64 device/simulator；GOUI 直接调用，不下载
  独立链接器。保留预编译基座、Go pack、平台辅助对象和打包/签名职责边界。
- [x] TBD v4 目标/重导出闭包/版本、ARM64重定位、dyld/初始化/展开信息、
  只读常量及 ad-hoc 代码页签名。复用 Go BSD 签名实现并附许可证。
- [x] 正式消费者在无原生编译器/LLD PATH、空缓存生成 Simulator App 与设备
  待重签 IPA。与 LLD 对照平台/部署/SDK、初始化项、入口与库版本。
- [x] 独立库单元/race/vet、GOUI base 针对性 race/vet 通过；Android 真实 ELF
  样本输出仍逐字一致。冻结源码独立Xvnc/Xfwm4全仓4483通过、10原skip、零失败。
- [x] 最终v0.2.1三宿主重放一致，macOS上的iOS26.3/iPhone16模拟器3x，
  OpenGL ES与显式GC/标准库检查137通过、1原skip；1x/2x FBO像素通过。
- [ ] 物理设备、证书/profile签名、更多Go/SDK版本和公开组件分发仍待验证；
  不把模拟器或 unsigned IPA 当作真机验收。
- 运行结果、跨宿主摘要与本地提交详见
  [iOS 接入记录](PlanMobileConvergence.md#ios-mach-o-独立-go-链接后端2026-11-06)。

## 可选择边的矩形边框（2026-11-06）

- [x] `style.BorderSides`：四个物理方向与BorderAll，未设置沿用四边，显式0
  关闭；统一宽度／颜色，状态和Part整体覆盖。设计见[DesignBorderSides](DesignBorderSides.md)。
- [x] graphics/utils生成选边外／内轮廓；连续启用边各自闭合，一次FillPath，
  不用重合的外轮廓／孔洞表达缺边。复用GUI盒形绘制、Popover与ButtonGroup，
  缺边背景保持原坐标；四边快捷路径与窗口装饰隔离保留。
- [x] 超粗选边侵入对面圆角时作几何求交，避免越界；常用边宽仍使用曲线。
  overlay关闭此修正后，回归在r12/w46/a128的(8,52)测得越界alpha32896；
  正式实现通过相同断言，没有弱化AA容差或跳过条件。
- [x] `go test ./...`通过。独立Xvnc :141／Xfwm4下再运行
  `DISPLAY=:141 go test -json ./...`：4691通过、15原有条件跳过、0失败；
  跳过包括原有手动输入／剪贴板／原生窗口专项及macOS签名测试。
  style、graphics/utils、gui的race与vet及新窗口例程vet通过。
  遗留包内窗口测试会短暂创建窗口；本轮独立例程及第二次全仓测试均在隔离会话。
- [x] Linux amd64／Ubuntu22.04／Xvnc+Xfwm4合成／OpenGL llvmpipe与Software，
  GOUI_PLAT_SCALE=1/2：border_sides与corner_radius全部自动断言通过。
  原生鼠标切换透明度／圆角、显示三边Popover及调整大小后目视通过。
- [x] Windows10 build19045 amd64／RDP交互会话／Direct2D与Software，1x/2x：
  两例程全部自动断言通过；Direct2D原生鼠标切换、Popover保持打开时切换圆角
  及关闭通过。macOS15.7.7 arm64／OpenGL与Software，1x/2x也全部通过。
  远端二进制均校验SHA256；缩放使用GOUI_PLAT_SCALE，不修改系统DPI。
- [ ] Windows OpenGL已交叉编译；RDP环境创建上下文报
  `can not choose useful pixel format`，未执行该后端的绘制验收。
- [ ] Linux arm64的style／graphics/utils测试目标交叉编译通过；窗口例程
  仍受既有libc绑定的`syscall.SYS_PIPE`／`SYS_POLL`缺失阻断，未运行ARM64桌面。
  `syscall_linux.go`与HEAD内容相同，本轮不扩展ARM64适配范围。

## 独立 Go 链接器正式接入（2026-11-06）

- [x] 仓库外独立 golink Go 模块，GOUI 工具直接 import 并调用 Link；CLI/JSON
  仅为独立项目的可选接口，不需要额外下载 golink 二进制。独立库无 GOUI
  依赖、无外部链接器调用、无 SDK 探测、无 Go 工具链补丁。
- [x] NativeTools format 2 明确选择内置 golink 库并核对版本；files 可为空，
  format 1 LLD 保持。禁止后端
  歧义与静默回退，执行前拒绝未支持的 iOS，不再模拟 LLD 版本。
- [x] 正式 goui build 复用精确 Go1.25.8 基座，两次独立空缓存构建相同 APK；
  C/C++/JDK/LLD 拒绝桩自检成功，实际消费调用为零，APK v2/v3 验签通过。
- [x] Linux/Windows10 amd64、macOS15.7.7 ARM64 原生工具重放输出一致。
  Android API30 ARM64 ATD / SwiftShader / 1x / CheckJNI：137通过、1原skip、
  零失败；GLES 1x/2x像素、前后台停帧/恢复通过。没有进行移动真机验收。
- [x] 原生 ELF/归档由纯 Go 测试 fixture 创建，覆盖 ABS64、CALL26、COMMON、
  强弱符号、权限/RELRO、确定性与失败保留；单元/race/vet 通过。
  GOUI 冻结源码在独立 Xvnc/Xfwm4 全仓测试3897通过、10原条件跳过、零失败。
- [x] 测量完整预编译基座 gzip6：Android1051041字节、iOS device136416字节、
  Simulator135605字节；保留精确 Go 版本归档，现场生成作为后续可选优化。
- [ ] 公开组件发行、更多Go版本、真机/16KiB内核继续推进；iOS Mach-O 后端
  已在后续切片完成。
  DWARF、通用TLS、分支跳板、符号版本、完整GNU归档语义未实现。详见
  [接入记录](PlanMobileConvergence.md#独立-go-链接器正式接入2026-11-06)。

## 独立Go链接器与原生编译边界验证（2026-11-06）

- [x] 仓库外独立Go ELF原型，无Go工具链补丁、无第三方Go依赖；处理实际
  Android例程27个对象、192699条加载段重定位/12种类型。链接APK时LLVM路径
  不存在，使用明确标注的测试版本适配器，不修改正式NativeTools身份契约。
- [x] Linux amd64、Windows10 amd64、macOS15.7.7 ARM64原生工具重放相同输入，
  输出SHA-256相同；各宿主工具约2.4 MiB、gzip约1 MiB，Linux无动态库依赖。
- [x] 专用Android API30 ARM64 ATD / SwiftShader / 1x / CheckJNI：137通过、
  1原始short跳过、零失败，GLES 1x/2x FBO、后台停帧及恢复保留状态通过。
- [x] 当前Go1.25.8现场编译runtime/cgo的Go/Go汇编，组合14个既有原生对象
  （82120字节），无原生编译器调用；Android加载、Go init和GC通过。
- [x] 原型单元、race、vet通过；真实NDK GNU hash对照、内存权限、入口与拒绝
  检查通过。原型源码和制品在仓库外，不把小体积当作完整链接能力已完成。
- [ ] 正式按需生成net/FFI/入口的Go支持代码、原生支持ABI/跨Go版本验证、
  iOS Mach-O和物理设备后续推进；Android后续正式接入见本页新切片，基座格式保持。
  详细范围见 [PlanMobileConvergence](PlanMobileConvergence.md#独立go链接器与原生编译边界验证2026-11-06)。

## 菜单统一活动项的指针生命周期（2026-11-06）

- [x] menuContent 的私有 Capture/crossing 控制器统一按局部坐标与 Pick 选择菜单项，
  清理留白、禁用项、分隔线、滚动条、行尾间距与移出主体的活动项。原生 Enter 无
  普通 Motion、抓取期间移出内容的 Motion 都走同一规则。
- [x] active 只保存在 menuContent；移除行 Motion/onHover 和 delegate 活动项副本。
  行的 Selected、绘制和 Snapshot 为同一投影，保留既有 Hovered 外观映射。
  输入重置清空；键盘 Reveal/行复用不伪造鼠标操作，不改通用 Popover、事件分发、
  公共样式接口或 DropDown 的实际选择值。设计依据见 [DesignMenu](DesignMenu.md)。
- [x] 新增 Leave 后立即检查，及非零内容起点、行尾间距/滚动条、Reveal 和虚拟行
  复用回归；旧实现的离开、留白断言先失败，修复后通过。滚动用例初轮漏执行
  Reveal 约定的下一轮布局，补齐 Arrange 阶段后保留原断言通过。
- [x] 本机 Linux amd64 / Go 1.25.8，CGO_ENABLED=0 go test ./...：
  4104项通过、15项原条件跳过、零失败（包含既有未跟踪测试，与仅跟踪冻结副本范围不同）；
  gui 菜单/Popover/Command 的 race
  重复3次及 vet 通过。跳过为 macOS 签名与历史手工窗口条件，不记作通过。
- [x] 独立 Xvnc :140（2560×1800）/ xfwm4 合成器，Software/OpenGL 各1x/2x，
  窗口例程断言快照和实际后端像素通过，覆盖快捷键文本、离开/留白/阴影区域、
  键盘接管、激活和重开。OpenGL 为 llvmpipe，不据此作 GPU 性能结论。
- [x] OpenGL/1x 另用 xdotool 原生移动和按键补验：移出后高亮像素由4317变为0，
  菜单仍显示；空白清空、键盘静止保持、指针接管、按钮重开及 Enter 激活通过。
  脚本初轮使用有歧义的宿主坐标未点中重开按钮，改读 xwininfo 绝对坐标并检查
  原生 MapState 后通过，没有修改窗口定位。例程说明为中文，按钮可反复打开。
- [x] Windows amd64 / macOS arm64 的窗口程序与 gui 测试 CGO_ENABLED=0 交叉编译
  通过；本轮未执行远端桌面、Direct2D 桌面或真实 HiDPI 验收，应用2x覆盖不替代硬件。
- 验证材料位于 /tmp/goui-menu-active-EklMYy。实现/包内回归与窗口验收按两次提交
  组织，第一份为748c265；同工作区的移动构建文档更新不属于本次菜单提交。

## LLD 静态组件体积验证（2026-11-06）

- [x] 官方 LLVM 22.1.8 源码摘要核对，仓库外 MinSizeRel 构建，静态链接 LLVM、
  C++运行库及zlib，无源码补丁；工具仅动态依赖 libc、libm和系统加载器。
- [x] 含许可证和清单的 Linux amd64 组件：201.6→46.2 MiB；同为gzip6的包：
  64.4→18.0 MiB。构建参数、来源和后端不同，不把差值全部归因于静态链接。
- [x] 只替换临时组件副本，Android APK、iOS Simulator App、device待重签IPA
  均构建通过；APK四个LOAD段16KiB对齐，Mach-O平台分别为7/2。
- [x] 已跟踪源码0cd2dc0的冻结副本，独立Xvnc/Xfwm4，CGO_ENABLED=0全仓：
  3891通过、10项既有跳过、零失败；未纳入主会话并行修改和既有未跟踪测试。
- [ ] 新链接产物的模拟器/真机运行、Windows/macOS构建宿主、最低宿主环境及
  组件公开分发仍待验收；未替换已有正式/共享组件，详见
  [PlanMobileConvergence](PlanMobileConvergence.md#lld-静态组件体积验证2026-11-06)。
- [ ] 保留独立纯Go最小原生链接器计划，参考/复用Go链接器代码，不修改Go
  工具链；先Android ARM64 ELF、再iOS ARM64 Mach-O，本轮不实施。

## 移动 FFI 依赖正式化（2026-11-05）

- [x] goexlib/cgo v0.1.2 承担 ARM64 类型化调用与回调的参数/返回布局，复用
  官方 purego v0.10.2 的公开原生栈桥；不再依赖实验 purego 分支或本地 replace。
- [x] nanovgo 移动提交修正为 xuges <xuges@qq.com>，发布 v0.0.12；GOUI
  go.mod/go.sum 直接使用已发布版本，不改写已推送的旧标签。
- [x] 独立 C ABI 基准：Linux ARM64/QEMU、macOS ARM64、Android API30 ARM64
  与 iOS26.3 ARM64 Simulator 均 28/28，8 原生线程 × 8 轮无重复失败。
  macOS 包测试56通过/1项原始 CallRaw 限制跳过，Windows10 amd64 原生无头回归通过。
- [x] Android/iOS Simulator 的正式 OpenGL ES App 均通过1x/2x FBO像素检查，
  官方标准库选择集137通过/1项原始 short 条件跳过/零失败；Android后台恢复保留状态。
- [x] 正式依赖下载后关闭 go.work/replace，独立 X11 全仓复跑4102通过、15项
  原条件跳过、零失败；只用应用/GOUI workspace 的无原生编译器消费重新构建
  Android APK、iOS Simulator App和device待重签IPA，三者通过。
- CheckButtonGroup 本轮仅写设计，不修改 weak 或 Widget 生命周期；物理移动设备、
  16 KiB 内核、正式签名和组件公开分发继续待验收。详细结果见
  [PlanMobileConvergence](PlanMobileConvergence.md#移动-ffi-依赖正式化2026-11-05)。

## v0.7.0 Demo 准备（2026-11-05）

- [x] 保留九类导航，菜单与主窗口 F6 共用 Command，Switch/F7 通过 BindEnabled
  实时切换可用性；计数局部更新，主题、语言和页面切换保持状态。
- [x] 图形页新增四角不同半径、统一描边与匹配 BoxShadow 的示例；使用当前
  Painter 直接绘制，Widget 自己预留阴影空间，Snapshot 提供装饰图像语义。
- [x] Demo 增加显式 -trace 文件输出，独立于 Capture/HUD，退出时停止并关闭；
  默认不采集、不写文件、不增加刷新循环。TOML 为 0.7.0 / build 1，说明同步。
- [x] 本机 Go 1.25.8 / Linux amd64，独立 Xvnc :139（2560×1800）/ xfwm4
  合成会话：Software/OpenGL 各1x/2x通过。临时构建 overlay 在仓库外接入验收驱动，
  通过 Window/Popover.DispatchEvent 检查菜单与快捷键各执行一次、打开菜单实时
  禁用/恢复且保留对象、禁用输入无效、Modal 隔离、主题/语言/导航后命令保持、
  四角预乘像素与真实后端/倍率。该临时驱动不进入正式 Demo。
- [x] 普通 Demo 另用 xdotool 原生输入观察菜单 F6/F7、亮暗样式、820×600窗口
  及中文/阿拉伯语内容。Go tool trace 解析四组追踪：全部 goui.frame Task 闭合，
  各有3个绘制根及6类阶段；没有自动启用 Capture。普通 Demo 正常退出的追踪
  也能解析，将 trace 输出路径指定为目录时正确报错退出。
- [x] CGO_ENABLED=0 go test ./...：4102项通过、15项按原条件跳过、零失败；
  跳过为 macOS 签名及原平台手工窗口用例。Demo/resource 的 race 与 vet 通过，
  八语言资源检查通过；Windows amd64、macOS arm64 的 CGO_ENABLED=0 交叉编译
  通过。本轮未执行远端桌面、真实HiDPI、移动模拟器或真机验收；OpenGL 为 llvmpipe，
  不据此作 GPU 性能结论。材料留在 /tmp/goui-demo-v070-NQ7b3W。
- [x] Demo 已提交为 21288fc，随后更新中英文项目 README：v0.7.0 新增能力及移动端准备边界；
  当前下载和截图仍对应 v0.6.0，正式发布时再替换，不在本轮打标签或发布附件。
  README、移动构建说明与此进度更新保留在工作区供审阅，未随 Demo 提交。
  README 只概述移动端当前进展，不列构建前置、验收明细或待办清单，也不链接
  内部设计／计划文档；具体记录继续由专题文档维护。

## CheckButtonGroup 确定生命周期（2026-11-05，仅设计）

- [x] 将普通选中指针、Widget 最终销毁通知和显式解除分组记录在
  [DesignCheckButton](DesignCheckButton.md#待实施确定的分组生命周期2026-11-05)。
- [ ] 补充 ConnectDestroy、分组清理和生命周期回归；本轮不实施，不用 GC 代替
  业务生命周期，也不把 Unmount 等同于销毁。

## 移动端分支同步主线（2026-11-05）

- [x] feature/mobile-base 变基到 origin/main `af55926`，保留主线计划、圆角 API、
  命令与诊断功能；rootBase 同时保留标准帧追踪和移动端实时绘制许可检查。
- [x] mobile_paint 阴影例程迁移到 geometry.CornerRadius，未改动绘制语义。
- [x] 独立 Xvnc :136 / X11 / xfwm4 的已跟踪源码副本：全仓 3891 项通过、
  10 项原条件跳过、零失败；相关 GUI/移动状态 race 与 vet 通过。
- [x] Linux amd64 / Go 1.25.8 无原生编译器消费：OpenGL 版标准库例程的
  Android ARM64 APK、iOS ARM64 Simulator App/device 待重签 IPA 构建通过，
  mobile_paint 两端消费编译通过。Windows amd64/macOS arm64 适用桌面目标
  CGO_ENABLED=0 编译通过；两个仅供移动端运行的验收入口不算桌面目标。
- 本轮只验证变基兼容性，未重复模拟器或真机操作。原有未跟踪文件保持不动，
  详细范围及初轮交叉构建命令失败见 [PlanMobileConvergence](PlanMobileConvergence.md#同步主线后的回归2026-11-05)。

## 安全区域与条件布局（2026-11-05，仅设计）

- [x] 将系统安全 Insets、缺口/圆角几何、窗口按钮局部占位与条件布局记录在
  [DesignSafeArea](DesignSafeArea.md)。接口均为候选，尚未实现或冻结。
- [ ] 平台查询/通知、GUI 局部计算、可选 SafeArea 与 UI 绑定留待后续独立启用；
  完整嵌套消费、精确屏幕轮廓和类似媒体查询的设施不是当前前置。
- 当前优先完成 Android/iOS 平台基本可用性，不据此推进 GUI/UI。
- NanoVGo 已迁入原仓库 `/data/xuyang8/repos/nanovgo` 的 feature/mobile-base，
  基于 main ba74253 得到 8256df5；迁移的全包测试及 Mesa GLES shader 检查通过，
  未推送，也未重新执行移动端原生验收。旧 3a93aef 保留为前轮验证基线。

## 移动平台下一切片顺序（2026-11-04）

- 触摸设计已写入 [DesignTouchInput](DesignTouchInput.md)，尚未实现。
- 按用户最新顺序：先完成 Android/iOS Typography 与 Graphics 平台层最小
  实现/验证，再动 GUI/UI。已有 Android GUI 切片保留，不继续扩展。
- [x] iOS CoreText 解除桌面 framework 初始化依赖，Software 平台例程验证。
- [x] GLES 3 NanoVGo 与 Painter、Android EGL / iOS EAGL 最小验证；保持绘制
  资源和原生目标的生命周期隔离，执行颜色/clip/Transform/文字/图片/恢复检查。
- [x] Android API 30 ARM64/1x：Software 264、GLES 266 项；iOS 26.3 ARM64
  Simulator/3x：Software 265、GLES 267 项。旋转、后台停绘、同进程恢复及实际
  图片采样通过；iOS 两后端各八次旋转/三次后台往返，Android 各横竖屏/一次往返。
- [x] 隔离源码全仓 3516 通过/10 既有跳过，相关 race、独立 X11 Software/
  OpenGL 1x/2x 八次原生回归，Windows/macOS 全仓编译；macOS CoreText 51
  个原生通过项。消费构建零原生编译器调用；真机未执行。
- [ ] iOS 工厂/正式绘图选择、原型目录迁移、组件分发；先完成平台收敛再接 GUI。
  safe area 按上方 2026-11-05 记录后置。前轮 NanoVGo 验证基线为 3a93aef，
  当前迁移分支为原仓库 8256df5，未发布依赖 tag。
- [ ] 两端平台路径通过后再实施触摸事件、GUI 竞争/滚动/编辑，随后单独接 IME。
- Android WrapChar 与完整移动能力另行排期；首轮不扩大 GUI 或 runtime 基座。
- 结果、限制及首轮失败见 [DesignMobilePlatform 第 10 节](DesignMobilePlatform.md#10-两端-typography--graphics-最小实现2026-11-04)。
  iOS 模拟器 Emoji 的 LastResort 回退与请求字体路径缺失单列，不计完整 Emoji 通过；
  截图须等待新尺寸完成帧，并按已知系统方向归一，不能只等 SizeEvent。

## Android Platform 与 GUI 内容窗口（2026-11-04）

- 设计：[DesignMobileLifecycle](DesignMobileLifecycle.md#第三切片android-工厂与-gui-内容窗口2026-11-04)。
- [x] Android 工厂、桌面 build 选择隔离、Software/androidtext 与普通 GUI 接入。
- [x] rootBase 实时绘制许可、Surface/Visibility 处理及包内回归；修正 Label
  无界布局轴直接传入原生排版的问题，补充水平/垂直/双向回归。
- [x] API 30 ARM64/Software 1x、CheckJNI：独立 APK 布局、普通事件派发、
  旋转、后台帧暂停和状态保留通过，真实截图/色块采样通过。
- [x] 隔离源码全仓 3515 通过/10 既有跳过，相关 race/vet、Windows/macOS
  GUI 目标编译通过；本机独立 Xvnc/xfwm4 的既有动画/Popover 用例通过。
- [ ] iOS 工厂、共享实现目录迁移、触摸与 IME 另行切片；CoreText 后端见本页最新切片。
- WrapChar 暂不作为工厂/GUI 首轮接入的前置；原生 uintptr 诊断按用户要求不阻塞。

## Android Typography 正式包装（2026-11-04）

- 设计：[DesignAndroidTypography](DesignAndroidTypography.md)。
- [x] JNI/启动线程支撑与 NDK Bitmap 绑定，不扩大 runtime/cgo 基座。
- [x] 独立 androidtext Context/TextLayout、批量度量与区域栅格化。
- [x] TTF/TTC、范围格式、Tab、占位、对齐与 1/64 DIP 内部单位。
- [x] API 30 ARM64/Software 1x、CheckJNI：170 项包装检查及原生像素对照、
  原有 3814 项交互检查、Activity 重建/后台恢复通过。缓存命中返回独立切片。
- [x] 隔离副本全仓 3509 通过/10 既有跳过，相关 Linux race/vet 通过。
  Android vet 的 4 项原生指针诊断保留，详见 DesignAndroidTypography，不计通过。
- [ ] WrapChar、完整共同 Go 测试运行器、更多系统版本/真机；平台工厂的基础
  接入已由上方 Android Platform/GUI 切片完成。

## Cluster 交互原则与 Android Layout 验证（2026-11-04）

- [x] 固定 Cluster 为布局中的最小文本交互单元，非必须等同于 shaping cluster；
  统一 DesignTypography、TextEditing、MobilePlatform 与公开接口注释，结构不变。
- [x] Android Layout 导出交互边界与几何，接入现有 textedit.Geometry；验证命中、
  光标、选区、RTL、组合字符、零宽与软换行。保留原 shaping 对照，不将其当作
  交互契约失败，不引入 go-text 或生产文字后端。
- [x] Android 11 ARM64/Software 1x：18 组、40 项原生边界/行检查、3814 项
  Go Geometry 检查通过。59 次原始命中策略差异保留：30 次重合点、25 次软换行
  亲和性、4 次字素吸附；首轮 37 项不一致和修正记录见 DesignMobilePlatform 9.5。
- [x] 本机隔离副本全仓 3507 通过/10 既有跳过，相关 race/vet 通过；原目录的
  未跟踪旧例程及 GOWORK 临时模块失败保留记录，不将原目录计为全仓通过。
- [ ] API 29/31+、真机、正式 TextLayout 后端和性能验证；本轮不据单版本实验
  宣称完整移动文字支持。
- [ ] 已有桌面后端的粒度一致性另行审视；本轮不重写已验证的实现。

## 移动平台结构与 Android 系统排版验证（2026-11-04）

- 设计见 [DesignMobilePlatform](DesignMobilePlatform.md)。
- [x] 更新完整路线：darwin/ios 与 cocoa 平级，android 独立；共享 Go 支持、
  固定 ABI、原生宿主和 runtime 基座保持分离。Android/iOS 首版共用 GLES，
  Metal 后续再做；iOS 复用 CoreText，Android 先验证公开系统文字接口。
- [x] JNI/StaticLayout 能力实验：Linux 无原生编译器消费、Mac 上 Android 11
  ARM64 ATD/Software 1x 运行；36 项基础检查通过。18 项严格 Cluster 候选检查
  中 9 项不匹配，确认光标边界与非零 advance 都不能直接替代 shaping Cluster。
  真实连字、零宽字符反例与小数度量配置对照见设计文档第 9 节，未修改生产后端。
- [x] 定向 race/vet、隔离源码全仓 3505 通过/10 既有跳过；实际截图核对和专用
  模拟器/ADB 清理完成。没有使用系统私有文字库或提交 SDK/字体/签名材料。
- 能力验证例程提交：3420771，位于 feature/mobile-base，未推送。
- [ ] 继续设计可靠 Cluster 提取；系统路线的完整 TextLayout 可行性尚未确认。
- [ ] 平台包迁移与 build tags、完整移动文字后端、Platform/GUI/UI 和 GLES
  均是后续切片，本轮不同时实施。

## 移动端平台：第二切片逻辑窗口与 Software 表面（2026-11-04）

- 设计和验证范围见 [DesignMobileLifecycle](DesignMobileLifecycle.md#第二切片逻辑窗口与-software-表面2026-11-04)。
- [x] common.SurfaceState、SurfaceEvent、VisibilityEvent；桌面 Window/Popup
  仅补目标状态查询，不改变原生绘制或销毁。无穷大比例配置由公共读取入口拒绝。
- [x] mobile.Window 在原生目标出现前创建；可见性、尺寸和绘制许可独立于逻辑
  生命周期。原生销毁同步撤销许可，旧消息不能复活目标，恢复后继续重绘。
- [x] 独立 platform 宿主：Android NativeActivity/ANativeWindow 与 UIKit Scene/
  CGImage Software 呈现；主线程所有权明确，不将平台 UI 并入最小 runtime 基座。
- [x] Linux/Windows 三目标无原生编译器消费通过。Android Software 1x 十次旋转、
  三次后台往返、同进程 Activity 重建；iOS Simulator Software 3x 八次旋转、
  三次后台往返通过，状态/缓存图片保留，线程错误和逻辑窗口 Destroy 均为零。
- [x] 独立生命周期断言、相关 race/vet、桌面目标编译和稳定画面纯色像素检查通过。
  隔离源码全仓 3505 通过/10 既有跳过/0 失败；原目录仍有四个未跟踪旧 example
  编译错误，不将原目录全仓记为通过。一次全仓复验的 xerrors 进程启动段错误
  未定位，对照与重跑范围见设计文档；未删除断言或放宽跳过。专用模拟器/ADB
  已清理，材料均在仓库外。
- 代码提交：e4f44df（比例校验）、ec36a78（表面状态契约）、6cd4fed（逻辑
  窗口）、66925db（原生 Software 宿主）、e70b926（验收例程）；均为
  feature/mobile-base 本地提交，未推送。
- [ ] iOS Scene 断开重连的真实系统场景、iOS 真机与 Android 16 KiB 内核运行。
- [ ] 后续按 DesignMobilePlatform 先验证排版、整理包结构，再接最小 Platform
  及 GUI/UI 单内容窗口；明确退出、输入/IME 和 GLES。当前不承诺完整移动应用。

## 移动端平台：第一切片启动与事件线程（2026-11-04）

- 设计与实测范围见 [DesignMobileLifecycle](DesignMobileLifecycle.md)。
- [x] 纯 Go main 注册、固定 goui_run ABI 和独立固定 OS 线程；启动不等待 main，
  并发/重复启动及 main 返回后均不重跑。原生支持保持最小，事件队列从源码编译。
- [x] goui-base build -entry：受限 main 注册 overlay，list -find 定位、拒绝依赖
  覆盖/既有文件/模板修改；保留基座源码、模块、导出 ABI 和 build ID 校验。
- [x] Linux/Windows、Go 1.25.8 三目标无原生编译器消费通过。Android/iOS ARM64
  模拟器真实宿主十次输入和三次前后台通过；Android 同 PID Activity 重建保留
  计数，iOS 退出 Go loop 后重复请求不重启；两端 mainCalls=1、threadFailures=0。
- [x] 包内、定向 race/vet、隔离源码全仓 3491 通过/10 既有跳过。原目录全仓
  仍有未跟踪旧例程编译失败及一次未定位 demo 启动段错误，独立 HEAD 全仓和
  demo 二十次重复未复现；完整区分见设计文档，不修改旧文件或放宽测试。
- [x] 本轮专用模拟器/ADB 清理；无 SDK、二进制或签名材料入库。
- 代码提交：9668c66（启动层）、572b3aa（自动注册）、951ec39（原生验收例程）；
  均为 feature/mobile-base 本地提交，未推送。
- [x] 逻辑窗口与 Software 表面交接已在第二切片完成，随后接入 GUI/UI 和退出契约。
  iOS Device 目前仅链接；公开 FFI/工具分发、正式 APK/IPA、GPU、输入待后续。

## 移动端基座：第四阶段消费构建（2026-11-03）

- 设计及命令见 [PlanMobileBuild 第 16 节](PlanMobileBuild.md#16-第四阶段无原生编译器的消费构建编排2026-11-03)。
  第三阶段已提交：purego 4538144；cgo 2b9d16a、047c9b3；goui2 90db66c。均未推送。
- [x] platform/mobile/base 包的 mobilebase.Build 与 goui-base build：独立组件校验/目标匹配、版本和
  flags 前置检查、受控子进程环境、Go 源码编译、原生链接、输出校验与原子发布。
  平台宿主对象/库/framework 显式提供，不引入 UI 依赖或安装包语义。
- [x] CC/CXX 仅指向 goui-link；Android 复用 Go 的 CC→setextld 和 host response
  传递，iOS 复用 Go pack + RunNativeLink。保留应用 GOWORK、GOCACHE 与模块
  网络配置；不修改用户环境。空格/中文及带单引号的工具路径真实链接通过。
- [x] 生成 Go driver 时为该子进程分配独立模块缓存，支持缓存中的自动下载 Go
  工具链；源码只读 overlay，未改写 GOROOT。包内模拟缓存位置回归及真实 Windows
  工具链验证通过。该设置不应用到应用的普通 Go 模块构建。
- [x] Linux amd64 和 Windows 10 amd64 / Go 1.25.8 三目标空缓存消费构建通过。
  Windows PATH 仅有 Go、测试工具和系统目录；Go 日志确认原生归档和普通源码
  编译，未运行 cgo 生成。iOS Device 仅编译/链接，不算真机验收。
- [x] 在 macOS 15.7.7 ARM64 上运行两宿主的 Android/iOS Simulator 产物，四组
  均为 28/28，8 原生线程 × 8 轮重复无失败；专用模拟器和 ADB 已清理。
- [x] 隔离源码全仓 go test -count=1 ./...：3481 通过/10 既有跳过；新增构建和
  driver 回归 race、mobilebase/两个工具入口 vet 通过。取消、失败/无效输出不
  覆盖已有文件，辅助文件在临时目录中清理。原工作区的未跟踪旧文件未改动。
- [ ] Windows 上传版交叉编译 goui-base.exe 的执行拒绝原因尚未确认。未改安全
  策略；用远端标准 Go 本机构建后完成所有消费。公开附件的原生执行仍待单独验收。
- [ ] 公开 FFI/组件版本与分发、APK/IPA 和签名、正式 platform 移动 UI、iOS 真机、
  Android 16 KiB 内核仍待后续。当前未改变面向用户的 cmd/goui 桌面命令。
- 代码提交：b3bbed0（缓存工具链生成修复）、c2a9d4a（消费构建编排），
  均在 feature/mobile-base，未推送。
- 本机与 Mac 产物/日志：/tmp/goui-mobile-build-stage4；Windows 使用本轮唯一的
  goui-mobile-build-* 临时目录。失败日志保留，SDK/工具及签名材料未加入仓库。

## 移动端基座：第三阶段 ARM64 FFI（2026-11-03）

- 设计见 [PlanMobileBuild 第 15 节](PlanMobileBuild.md#15-第三阶段移动-arm64-ffi-abi2026-11-03)。
  第二阶段已按功能提交：e96f30c、820d666、655cc64、2f16a37，均未推送。
- [x] purego 独立 feature/mobile-base 分支基于 upstream v0.10.2，接入 Android/iOS
  结构体支持与 Apple ABI；修复混合结构体、嵌套/数组 HFA、整组溢出、银行耗尽、
  间接参数、固定签名 ...any 展开、浮点返回与栈打包。不改变 stock Go runtime。
- [x] cgo 同名分支修复 iOS 的自然栈布局及普通聚合的八字节字组布局，大结构体
  降低为指针后正确对齐；包内 ARM64 测试覆盖具体偏移与独立预期。
- [x] cgo/testdata/mobileabi 独立模块和 C/pthread 宿主：28 项参数/返回/回调/GC/
  栈增长，8 原生线程 × 8 轮。Linux ARM64 QEMU、Android 11 ARM64 ATD 与
  iOS 26.3.1 ARM64 Simulator 均 28/28，通过退出码与零重复错误确认。
- [x] Go 1.25.8、Linux amd64 消费端对 Android/iOS Simulator/Device 各自空缓存
  从源码编译普通 Go 包；用正式基座/链接组件完成输出，C 编译器调用为零。
  Android 实际导出 3 个 cgo 包，iOS 各 2 个；不把维护者原生 fixture 编译算入
  无编译器消费流程。iOS Device 只验证编译/链接，未验证真机签名和运行。
- [x] purego 全量测试：Linux amd64 34 通过/16 既有跳过，macOS arm64 77 通过；
  cgo 全量：Linux amd64 42 通过，macOS arm64 44 通过/3 既有跳过。独立 C
  fixture 另覆盖旧回环测试跳过的栈参数。ARM64 新逻辑测试的 Linux/QEMU 与
  macOS 原生运行通过，目标 Windows amd64 测试二进制交叉编译通过，未运行。
- [x] purego 定向 race/vet 与 cgo 全包 race 通过；cgo 全包 vet 仍报告 cast.go、
  extern.go、utils.go 三项 unsafe.Pointer 用法，已在未修改 HEAD 的独立副本确认
  同样存在，不算通过，也不扩大本阶段修复。Go 1.23.12 下 cgo 现有依赖全包
  测试及 purego 修改范围的测试通过；未提高库/主项目最低 Go 版本。
- [x] GOUI 已跟踪源码的隔离副本通过临时 replace 接入本地 FFI 后，全仓
  go test -count=1 ./... 为 3466 通过/10 既有跳过。原工作区四个未跟踪旧例程
  未修改，不再把其编译失败与本阶段混合。所有测试产物保留在仓库外副本。
- 发现并保留的失败证据：旧 purego 的 Linux ARM64 十二项为 11/12；完整 Mac
  回归捕获普通结构体栈对齐错误，修正后原断言通过；回调计划单测捕获间接指针
  偏移 1/8 差异。首次 GOUI 全仓临时 GOWORK 使 cmd/goui 创建的独立模块不在
  workspace 中，8 项失败；改为仅在隔离副本使用 replace 后通过，未改测试。
  Go 1.23 首次验证继承错误的 GOROOT，明确指定匹配路径后通过；失败日志保留。
- 提交：purego 4538144；cgo 2b9d16a（回调修复）、047c9b3（原生验收例程）。
  均在 feature/mobile-base 本地分支，未推送。
- [ ] fork 尚未发布/推送，主项目依赖未切换；当前仅显式开发 workspace 使用修复。
  可分发工具/SDK 审核、Windows 消费运行、iOS 真机、Android 16 KiB 内核和
  cmd/goui 移动编排、platform UI 集成仍待后续，不承诺已支持完整移动应用。
- 源码和产物：goui2、cgo、purego 的独立 feature/mobile-base 分支；本机/远端
  /tmp/goui-mobile-ffi-stage3 保留日志、私有组件和运行结果。测试专用 iOS 设备
  已删除，Android 模拟器/专用 ADB 已停止；未触及主会话工作区或个人签名材料。

## 移动端基座：第二阶段（2026-11-03）

- 设计见 [PlanMobileBuild 第 14 节](PlanMobileBuild.md#14-第二阶段独立链接组件和-go-链接驱动2026-11-03)。
  第一阶段已在 feature/mobile-base 提交：894af9e、000a7ab、1612d14。
- [x] 独立宿主 tools.json 与目标 inputs.json：来源/版本、精确文件列表及 SHA-256，
  库目录/CRT/builtins/sysroot 角色，版本探测、路径和未声明文件检查、完整后发布。
  私有验收组件不含头文件或完整 SDK，不作为已许可公开分发的工具包。
- [x] Go 外部链接入口 cmd/goui-link：受支持参数与 response 转换，明确拒绝原生
  编译/未知选项/错误库/搜索路径覆盖，LLVM 生成后校验 ELF/Mach-O 再替换输出；
  失败保留原文件。SDK 与独立 platform host 不放进通用运行时或驱动。
- [x] iOS 原生归档复用固定 Go 版本的 pack，完整归档以 -all_load 链接，不另带
  llvm-ar；控制组也改为 Go 测试驱动。宿主工具隔离 GOENV 与持久化交叉目标，
  不改变用户设置。Go→驱动的 Windows 超长命令行探测仍未特别适配。
- [x] Linux amd64 / Go 1.25.8 的 Android ARM64、iOS Simulator/Device ARM64
  独立空缓存构建及最终链接通过，消费 C 编译器调用为零。iOS 最小 7 个 TBD
  首次发现 libobjc.A/FileProvider 重导出缺项，补齐匹配 SDK 输入后通过 LLD，
  不增加宿主 SDK 搜索或放宽错误处理。
- [x] 远端 macOS arm64 上，iOS 26.3.1 ARM64 Simulator 与 Android 11 ARM64
  ATD 安装上述 Linux 产物，启动、原生按钮、GC、前后台及状态保留通过；Go main
  只执行一次，Go/native PID 与 UI 线程检查通过。iOS 独立 XCTest 通过，Android
  Activity 重建后状态保留；专用模拟器和 ADB 服务已清理。
- [x] 新包 race/vet 通过；隔离的已跟踪源码加本轮文件全仓测试为 3466 项通过、
  10 项既有跳过。原工作区 go test ./... 仍仅有四个未跟踪旧例程编译失败，
  保留原文件；既有 PNG 在运行前备份并恢复。维护者与链接命令的 Windows amd64、
  macOS arm64、Linux arm64 交叉编译通过，未把编译写成对应宿主原生运行。
- [ ] 后续：移动复杂 FFI 的 ABI 修复、真机/16 KiB 内核运行、Windows 消费实际
  执行、可分发工具与 SDK 组件、组件选择/下载/认证及 cmd/goui 集成。
- 日志、私有组件、构建与运行产物：`/tmp/goui-mobile-link-xslbk_kb`；远端对应同名
  临时目录。组件和测试证书未加入仓库。本阶段不改 platform/gui/ui 或 cgo 源码。


## 移动端基座：第一阶段（2026-11-03）

- 设计与当前边界见 [PlanMobileBuild 第 13 节](PlanMobileBuild.md#13-正式基座第一阶段冷缓存归档接入2026-11-03)。
  开发位于独立的 goui2 / feature/mobile-base；cgo 仓库同名分支已创建，尚未修改 FFI。
- [x] 维护者工具 `cmd/goui-base` 与 `platform/mobile/base`：导出实际需要 cgo 的包、
  组件清单、SHA-256、路径边界、选中源码、模块/Go 语言版本及依赖导出身份校验。
- [x] 固定 Go 1.25.8，校验原始构建驱动源码后通过临时 overlay 构建独立 cmd/go。
  不更改用户 GOROOT 或 Go compiler/linker/runtime，不缓存分发整套标准库。
- [x] Linux amd64 两版普通 Go 应用，独立空缓存、无可用 C 编译器；同一基座各完成
  512 次 pthread 回调、GC、栈增长验证。缺失组件、源码、依赖 ABI、语言版本和
  不支持参数的失败路径通过；新包测试、race 与 vet 通过。
- [x] Android ARM64 API29 c-shared，以及 iOS ARM64 Simulator/Device 最低15.0
  c-archive 冷构建和原生链接通过。iOS 原生支持包在 macOS arm64 制作，Linux
  正常构建图中消费；普通 Go 包从源码编译，消费阶段 C 编译器调用为零。
  最终重新构建的三个产物与原生运行送验产物 SHA-256 一致。
- [x] iOS 26.3.1 ARM64 模拟器：安装 Linux 构建的 app，独立 XCTest 仅操作已安装
  应用；启动、原生按钮、GC、前后台切换、Go 主入口一次、UI 主线程检查通过。
  本次只作 ad-hoc 模拟器签名，未进行真机及正式签名验收。
- [x] Android 11 ARM64 AOSP ATD：安装、原生点击、GC、前后台切换通过；Activity
  重建后仍为同一 Go runtime/进程，Go 主入口只执行一次。初次安装因测试旧版本
  残留被拒绝，清理本次专用 AVD 内测试 app；另修正临时组包脚本误压缩资源表，
  保留 AAPT2 的 resources.arsc 存储方式并重新对齐后，安装器验收通过。
  iOS 专用模拟器已删除，Android 模拟器和专用 ADB server 已停止。
- [x] 工作区 `go test ./...` 仅被四个既有未跟踪旧例程 API 编译错误阻塞，原文件
  保留；已跟踪源码加本轮文件的独立副本全仓测试为 3431 项通过、10 项跳过、
  无失败。Windows amd64、macOS arm64、Linux arm64 维护者工具交叉构建通过。
- [ ] 目标链接输入/工具的正式组件、复杂 FFI 已知移动 ABI 修复、真机、Windows
  消费运行、组件发布及 cmd/goui 接入仍待后续，不将本阶段视为已支持 GOUI 移动应用。
- 本地验证日志/组件位于 `/tmp/goui-base-driver-zm84lx0x`；远端生产及模拟器验收
  位于 `/tmp/goui-mobile-base-formal-zm84lx0x`。没有将基座二进制、SDK 或测试密钥
  加入仓库。旧手动 importcfg 实验与本轮冷构建证据分开记录。

## Go 标准帧追踪（2026-11-05）

- [x] 在 rootBase 的现有帧、回调、样式、布局、Painter.Begin／Paint／End 边界
  接入 runtime/trace，固定类型 goui.frame 与六类阶段；goui.root 日志携带临时地址。
  不扩公共接口、平台后端或最低 Go 版本，不自动启动采集、HTTP 或帧请求。
  标准追踪与 Capture／HUD 独立，资源计数继续保留；见
  [DesignDiagnostics](DesignDiagnostics.md#go-标准诊断工具接入2026-11-05)。
- [x] 在既有 diagnostics_test.go 集中回归，通过子进程隔离全局 trace 状态，使用
  go tool trace 实际解析并按 Task 检查阶段顺序、Begin／End 配对及根关联。覆盖未启动
  Capture、组合采集、Popover、嵌套帧、回调取消／panic、布局／Begin／Paint／End panic、
  帧中途开启与停止，以及关闭前后零分配。父测试自身使用 go test -trace 也通过。
- [x] Ubuntu 22.04.5 amd64、Go 1.25.8、Xeon Gold 5318Y，count=5、200ms、
  GOMAXPROCS=1：关闭态帧生命周期中位数 83.86 → 102.8 ns/op，均为零分配；
  空后端完整帧 811.4 → 916.5 ns/op，前后均 240 B/op、3 allocs/op。
  记录新增开销，不宣称 CPU 零成本，不据此推断实际界面帧率。
- [x] 独立 Xvnc :90 1920×1200、xfwm4 合成开启：diagnostics 例程新增 -trace。
  Software／OpenGL 各 1x／2x，原像素等值、离屏计数、空闲、停止冻结和后续绘制断言
  均通过；每组标准 trace 中有两个根、六类阶段，所有帧任务闭合。探针核实实际后端与
  PixelScale，OpenGL 为 llvmpipe，2x 为应用覆盖值。
- [x] 同会话以 -auto=false -trace 运行，未启动 Capture；原生鼠标点击 Increment 后
  截图确认 Count 0 → 1，Popup 正常展开。关闭后标准工具解析出 9 个闭合帧、2 个根，
  验证追踪不依赖 Capture 或 DevServer。本轮窗口和独立会话均已停止。
- [x] `DISPLAY=:90 XMODIFIERS=@im=none GOWORK=off go test -json -count=1 ./...`：
  3984 项测试／子测试通过、15 项既有跳过、零失败，包含保留的未跟踪测试。
  相关 GUI／HUD race（count=3）、vet、父测试 trace 兼容（count=3）通过；Windows
  amd64／macOS arm64 的 GUI 测试与窗口例程 CGO_ENABLED=0 编译通过，未执行远端。
- 初轮一次 gui.test 在测试入口前 SIGSEGV（PC 0x4024e0）；原临时二进制已被 Go 清理，
  core 及后续产物地址反查日志保留。同源重建后的针对性 count=5、全仓、race、父测试
  trace 和窗口复验均未复现。未将该次失败算作通过，也未定性为既有问题或修改绑定。
- 验收产物：`/tmp/goui-runtime-trace-0osf8jui`，含基线源码、前后基准、全仓 JSON／
  跳过清单、标准追踪与解析结果、原生输入截图、race／vet 和跨平台编译产物。

## 多语言词条读取优化（2026-11-05）

- [x] 保持 mlang 公共 API、BCP 47 匹配／回退与同步通知契约。当前语言和 Getter
  的单项缓存改为原子发布的不可变快照；命中免锁、无分配，失效时才加锁复查／匹配。
  写入继续串行化，通知仍在锁外发送，不增加全局词条表、语言历史或逐词条订阅。
- [x] 新增通知内缓存读取与重入、分阶段并发冷／热读取、零分配、并发同规范化语言
  只通知一次的回归；保留所有原匹配与通知断言。设计见
  [DesignLocalization](DesignLocalization.md#读取缓存2026-11-05)。
- [x] Linux amd64、Go 1.25.8、Xeon Gold 5318Y：同一 BenchmarkString、200ms、
  count=5、GOMAXPROCS=1，八语言缓存读取中位数 45.69 → 13.04 ns/op，约 3.5 倍，
  前后均 0 B/op、0 allocs/op。8 个并发 worker 的平均每操作耗时中位数
  247.4 → 1.675 ns/op，仅表示基准吞吐，不代表单次延迟或界面帧率收益。
  Language 的规范化字符串读取中位数 37.11 → 0.5812 ns/op；资源创建、切换与通知
  均不计入这些读取基准。
- [x] `go test -race ./mlang ./internal/resource -count=10`、UI 的 TestLanguage
  race（count=5）、mlang/resource vet 通过。独立 X11 下 `go test -json -count=1 ./...`
  共 3983 项测试／子测试通过、15 项既有跳过、零失败，保留工作区原有未跟踪测试。
- [x] 独立 Xvnc :90 1920×1200／xfwm4 合成开启：既有 UI mlang -auto 以
  Software／OpenGL 配置、1x／2x 运行，四组各完成八语言及退出断言，Widget／图标
  身份、编辑文本和选区保持。2x 为应用覆盖倍率，配置不冒充实际每帧后端探测。
  全仓既有测试会创建窗口和图片，未在用户桌面运行，本轮独立会话已停止。
- [x] Windows amd64／macOS arm64／Linux arm64 的 mlang 测试目标 CGO_ENABLED=0
  交叉编译通过；未执行远端原生运行，本轮没有原生平台或绘制行为修改。
- 验收产物：`/tmp/goui-mlang-optimization-2vwptje7`，含原始实现、前后完整基准、
  race／vet、全仓 JSON、四组窗口日志与交叉编译产物。没有提交工作区原有未跟踪文件。

## 窗口默认命令分组（2026-11-05）

- [x] CommandScope／CommandScopeView 统一改名为 CommandGroup／CommandGroupView，
  不保留别名，代码、当前设计和例程同步。GUI 仍直接关联 Command 对象，不增加 ID、
  CommandGroup、命名注册、组级禁用或自动焦点路由。
- [x] ui.Window 自动提供默认组；Window.Commands、Window.Shortcuts 与默认 Content
  共享同一组，菜单和快捷键均可 DefineCommand。局部分组保留隔离和按祖先回退；
  窗口级引用不向下搜索局部同名操作，内容换类型或变空仍保持默认组身份。
- [x] 外部查询统一为 App.FindCommand(windowID, commandID) *gui.Command，缺失／空 ID、
  卸载或停止返回 nil；支持按现有 Sync 契约跨线程查询，返回对象仍只在 GUI 线程使用。
  原 FindCommand(ctx, id) 收为私有 findCommand，仅供 UI 内部解析，不导出上下文查询。
- [x] 复用普通 ObjectView 组合和节点绑定生命周期，Root／BuildContext 未增加命令字段
  或具体类型分支。原测试仅调整两层窗口适配下的内容节点定位及快捷键协调入口，保留
  原订阅、复用、移交和输入断言，没有删断言或新增 skip。
- [x] 回归覆盖三种定义宿主、首次菜单未打开时的窗口按键、启用绑定不重建、窗口／
  局部分组边界、发布时机、内容类型替换与空内容、移除与重新声明、关闭／重建窗口、
  后台查询执行／关闭／停止。独立例程新增 F3／F5、Window.Commands 和外部查询检查。
- [x] 补清理重入回归：destroy／stop 路径解除 Shortcut 的通知中调用 Command.Activate，
  初版均误执行业务回调。增加分组声明节点存活检查；窗口销毁先释放声明状态，再解除
  绑定及调用用户回调，两项通过。前后日志保留，不靠断开全部信号或移除回归兜底。
- [x] Ubuntu 22.04.5 amd64、Go 1.25.8，独立 Xvnc :90 1920×1200／xfwm4 4.16.1
  合成开启：UI commands 的 Software 1x Basic、OpenGL 1x Modern 亮、Software 2x
  Modern 暗、OpenGL 2x Modern 暗四组均通过 28 阶段及退出清理。实际 Image 类型和
  PixelScale 核验后端／倍率；2x 是应用覆盖值，OpenGL 为 Mesa 23.2.1 llvmpipe。
- [x] 同一独立会话的原生 xdotool 输入：打开菜单后 F6 灰显／恢复、F7 改键、F9 删除／
  恢复局部定义，外层／局部／外部计数为 2／1／2；F3 执行窗口命令，F5 在菜单打开时
  禁用／恢复，最终窗口计数为 2，local 始终 2、global 始终 1。截图确认 Window 行与 F3
  实时灰显，其他行保持启用及列右对齐；正常关闭，没有使用 DevServer。
- [x] `DISPLAY=:90 XMODIFIERS=@im=none GOWORK=off go test -json -count=1 ./...`：
  3980 项测试／子测试通过、15 项既有跳过、零失败，包含保留的未跟踪测试。跳过仍为
  macOS 签名及需显式开启的手工输入、剪贴板、GLX／透明、窗口状态和交互用例。
  UI／widgets-ui 相关 Command／Shortcut／Menu／Object／Transfer／Binding／Automatic
  race、相关包及窗口例程 vet 通过。
- [x] Windows amd64／macOS arm64 的 UI、widgets-ui 测试目标以及 commands、temp、
  demo 程序 CGO_ENABLED=0 编译通过；本轮没有远端原生运行，不将构建算作平台验收。
- 验收产物：`/tmp/goui-window-command-group-x1cb0x59`，含全仓 JSON／跳过清单、race、
  vet、交叉编译、四组逐阶段日志、清理重入失败对照和原生输入日志／截图。
  本轮窗口正常关闭、独立会话已停止；example/temp/main.go 同步使用默认窗口组和
  Window.Shortcuts，保留用户未跟踪状态，不纳入提交。下文是历史记录，旧名称以当时
  已验收 API 为准，当前契约见 [DesignCommand](DesignCommand.md)。

## 菜单与快捷键入口定义命令（2026-11-05）

- [x] Command 恢复为普通声明值，不实现 View；MenuItem／Shortcut.DefineCommand 同时
  提供和使用定义，保留 Command(id)、CommandRef(object)、BindEnabled 与 Scope.Commands。
  Scope 保持单 child；命令由最近作用域集中拥有，不根据遍历顺序选择实现。
- [x] 菜单／快捷键声明在既有宿主协调时登记，关闭菜单、隐藏 Widget 或局部禁用不
  注销定义；移除／换来源／卸载清理贡献、回调与绑定。原有批次发布与跨窗移交共用
  生命周期 helper，没有改动 gui、platform、Root 或 BuildContext。
- [x] 保留原有身份、前向引用、同轮跨分支移动、唯一性、局部更新、嵌套回退、移交和
  通知中销毁断言，将独立 Command View 的夹具改为实际菜单／快捷键宿主。新增双向
  定义、菜单未打开时响应、局部入口禁用独立、三种宿主的绑定换源／取消、来源互斥、
  命令不实现 View、重复／无作用域／临时模型报错、查询中卸载及快捷键绑定移交回归。
- [x] UI 窗口例程由 Shortcut.DefineCommand 提供外层 copy，MenuItem.DefineCommand
  提供内层同名定义，覆盖双方互引和全部原有交互。example/temp/main.go 也改为菜单
  附近定义操作、BindEnabled 和作用域内根控件快捷键，移除不再必要的 Build；该例程
  原为用户未跟踪文件，本轮只更新工作区，不纳入提交，不顺带修改文件业务错误处理。
- [x] Ubuntu 22.04.5 amd64／Go 1.25.8，独立 Xvnc :90 1920×1200、xfwm4 4.16.1
  合成开启：Software 1x Basic、OpenGL 1x Modern 亮、Software 2x Modern 暗、OpenGL
  2x Modern 暗四组均通过 23 阶段及退出清理。实际 Image 类型及 PixelScale 核验后端／
  倍率；2x 是应用覆盖值，OpenGL 为 Mesa 23.2.1 llvmpipe，不作硬件性能结论。
- [x] 原生 xdotool 鼠标／键盘：打开菜单后 F6 灰显／恢复，local 始终 1；F7 改键及
  Ctrl+Shift+C 激活、F9 移除／恢复内层定义时 local 始终 2，仅对应分支重建；最终外层
  2／内层 1／外部 2。截图核对右对齐、实时禁用及独立状态，正常关闭，没有使用 DevServer。
- [x] `DISPLAY=:90 XMODIFIERS=@im=none GOWORK=off go test -json -count=1 ./...`：
  3966 项测试／子测试通过、15 项既有跳过、零失败，保留原有未跟踪测试。跳过仍为
  macOS 签名和显式手工输入／剪贴板／GLX／透明／窗口状态与交互场景；跳过不算通过。
  UI／widgets-ui 的相关 Command／Shortcut／Menu／Object／Transfer race、相关包及例程 vet 通过。
- [x] Windows amd64／macOS arm64 的 UI、widgets-ui 测试目标，UI commands、temp 和
  demo 程序 CGO_ENABLED=0 编译通过。本轮未执行远端原生运行，不将构建算作平台验收。
- 验收产物：`/tmp/goui-inline-command-9tg8nml5`，含全仓 JSON／跳过清单、race／vet、
  交叉编译、逐组合日志、原生输入日志及截图；本轮窗口正常关闭，独立会话已停止。
  下方“声明式命令分布定义与绑定”为前一切片的历史验收记录，非可视 Command View
  的方案已由本节替代；对象归属、批次发布、绑定与借用契约继续保留。设计见
  [DesignCommand](DesignCommand.md)。

## 声明式命令分布定义与绑定（2026-11-05）

- [x] CommandView 以非可视 ObjectView 在任意后代挂载，由最近 CommandScope 集中
  拥有 gui.Command；Commands 简写共用定义注册及发布。定义在本轮协调结束时统一
  验证唯一性、按 ID 复用对象，支持向前引用和先添加后移除的跨分支移动；无 Widget、
  布局间距或 Snapshot 节点。嵌套回退、显式移交及移交前待发布定义均有回归。
- [x] BindEnabled 复用属性绑定队列，覆盖子树声明和 Commands 简写、换源／取消／
  卸载、移交后跟随新作用域，不重建菜单或编辑内容。结构增删仍由 Build 表达。
- [x] MenuItem／Shortcut.CommandRef 借用外部对象，菜单替换对象保留未变模型；
  ID／对象／回调来源互斥。覆盖直接／上下文／窗口快捷键入口、旧关联解除、禁用和
  通知内销毁。未修改 gui、platform、Button、Root 或 BuildContext 接口。
- [x] 窗口验收新增退出断言揭示 App.stop 只清理子树、遗漏窗口级 Shortcut 的旧路径。
  增加针对性清理与包内回归：停止后只解绑声明层 Shortcut，保留命令式注册和外部
  Command 状态，不销毁 GUI Window。修正前回归失败，修正后通过；初轮四组合的
  退出断言失败日志保留，修正后四组合完整复验通过，没有删除或放宽断言。
- [x] Ubuntu 22.04.5 amd64、Go 1.25.8、独立 Xvnc :90 1920×1200／xfwm4 4.16.1
  合成开启：UI 例程以 Software 1x Basic、OpenGL 1x Modern 亮、Software 2x Modern 暗、
  OpenGL 2x Modern 暗完成全部 23 阶段及退出检查。实际 Image 类型和 PixelScale 核验
  后端／倍率；2x 为应用覆盖值，OpenGL 为 Mesa 23.2.1 llvmpipe，不作硬件性能结论。
- [x] 同一独立桌面的 xdotool 原生鼠标／键盘验证 Modern 暗／OpenGL 1x：菜单打开时
  F6 灰显及恢复，local 始终 1；F7 改键后 Ctrl+Shift+C 激活；F9 移除／恢复定义时
  local 始终 2，仅 definitions 递增；内层及外部 F12 操作结果为外层 2／内层 1／外部 2。
  截图确认提示右齐、禁用项灰显及独立状态，正常关闭窗口。未使用 DevServer。
- [x] 最终 `DISPLAY=:90 XMODIFIERS=@im=none GOWORK=off go test -json -count=1 ./...`：
  3949 项测试／子测试通过、15 项既有跳过、零失败，保留工作区原有未跟踪测试。
  跳过为 macOS 签名及需显式开启的输入、剪贴板、GLX／透明、窗口状态／交互用例。
  UI／widgets-ui 的 Command／Shortcut／Menu／Object／Transfer race、相关包及例程 vet 通过。
- [x] Windows amd64／macOS arm64：UI、widgets-ui 测试目标和 UI commands、demo
  CGO_ENABLED=0 交叉编译通过；本轮未执行远端原生运行，不将构建算作平台验收。
- 验收产物：`/tmp/goui-command-scope-13irp1he`，含全仓 JSON、跳过清单、race／vet、
  四组逐阶段日志、交叉编译记录、App.stop 修正前后回归及原生输入日志／截图。
  本轮窗口正常关闭、独立会话已停止；没有修改用户桌面设置或提交原有未跟踪文件。
  设计见 [DesignCommand](DesignCommand.md)。

## 共享命令、菜单列与声明式作用域（2026-11-04）

- [x] 实现 `gui.Command` 的激活、Enabled 通知及 Shortcut 只读反向关联；按键仍属于
  Shortcut，输入时检查操作可用性，不增加 Button.Command、CommandButton、WidgetBase
  限制位或平台修改。`KeyGesture.DisplayText` 按本平台语义显示并合并等价修饰。
- [x] MenuItem 可选 Command，保留自身 Enabled 和直接函数；打开的 PopoverMenu 按
  Command 去重观察，隐藏后解绑。实时禁用取消旧活动／按下项，Close 回调换目标、
  禁用再恢复或销毁 owner 均不执行旧操作。标题与提示独立 Label、独立样式、共享列宽。
- [x] `ui.CommandScope(...).Commands(ui.Command("id")...)` 通过现有 ObjectView 实现，
  MenuItem／Shortcut 按祖先 ID 引用，稳定对象复用、最新闭包、内层遮蔽、移除回退及
  显式移交均已覆盖。Root 仅传递通用 BuildContext 给共享修饰符，无命令表／类型分支。
  上下文菜单使用 `MenuFor(ctx,...)`，Tree/Table/Tab 的适配同步。
- [x] 回归补齐通知中卸载导致的列表越界、ObjectView 查询中释放引用导致的空调用；
  两项在加保护前均失败，保护后通过。菜单旧的固定宽文字盒也通过 overlay 回归失败，
  自然文字框贴齐列右侧后通过；保留了失败日志，没有放宽断言。
- [x] 本机 Ubuntu 22.04.5 amd64、Go 1.25.8、独立 Xvnc :90 1920×1200／xfwm4 4.16.1
  合成开启：GUI/UI 两个例程各完成 Software 1x、OpenGL 1x、Software 2x、OpenGL 2x
  自动场景，含 Basic／Modern 与亮暗组合，均通过。以实际 Image 类型及 PixelScale 核对
  后端；2x 是应用覆盖值，不代表真实混合 DPI。OpenGL 为 Mesa 23.2.1 llvmpipe，
  不作硬件性能结论。
- [x] 真实 X11 输入（xdotool，未经 DevServer）：GUI/OpenGL 1x 打开中文菜单，
  按住保存项、F6 禁用／恢复、松开后仍为 0；F7 改键后 Ctrl+Shift+S 恰好保存 1 次。
  原生截图确认短／长提示视觉右齐、实时灰显。UI/OpenGL 1x 暗色验证 F6/F7、
  Ctrl+Shift+C、局部菜单及 F9 删除内层定义；最终外层 2／局部 1，global=1、local=5。
- [x] 最终 `DISPLAY=:90 XMODIFIERS=@im=none GOWORK=off go test -json -count=1 ./...`：
  3930 项测试／子测试通过、15 项既有跳过、零失败，含保留的未跟踪测试。跳过为
  macOS 签名及显式启用的手工输入、剪贴板、GLX／透明、窗口状态／交互用例。
  GUI/UI/widgets-ui 的 Command/Shortcut/Menu/Object race 及相关包／窗口例程 vet 通过。
- [x] Windows amd64、macOS arm64 的 GUI/UI/widgets-ui 测试目标、两个窗口例程
  CGO_ENABLED=0 交叉编译通过；demo 目标也构建通过。本轮没有远端原生运行验收。
- 验收产物：`/tmp/goui-command-1wmkdsjc`，含最终全仓 JSON、逐组合日志、交叉编译、
  overlay 失败对照、两个重入失败日志及原生截图。初版绘图探针因零尺寸未绘制，改为
  正常正尺寸后完整重验；一次与全仓窗口测试共用会话并发时菜单关闭导致场景失败，
  保留日志，最终采用独占会话顺序验收，未跳过失败步骤。既有窗口／剪贴板测试仅在
  隔离桌面执行；本轮窗口已关闭，独立会话已停止。完整设计与 API 见
  [DesignCommand](DesignCommand.md)。

## ListView末尾交互与测量缓存（2026-11-04）

- [x] 独立X11诊断确认：ListView的Hovered状态通知会进入StyleChanged，无条件
  清空行尺寸；随后点击／重布局仅重测末屏，使平均估算变化。旧表格网格例程的
  最大偏移从678896降至635771 DIP，可见行55／124 DIP不变；单纯移入就可将
  16项测量清成0。诊断副本和堆栈在 `/tmp/goui-list-reveal-2kmsglxo`。
- [x] 删除ListView无条件清测量的StyleChanged覆盖，保留历史离屏尺寸作为估计；
  可见行继续由真实样式／RequestLayout／Bind触发重测，视口宽度变化按原规则
  刷新。LayoutVisible入口先消费自身样式通知，避免首次绘制／状态通知在布局后
  丢失缓存；不改公共接口、ScrollView或TableView状态机。
- [x] 新增两项无桌面回归：万行变高列表经DispatchEvent悬停／离开、按下／抬起、
  焦点及Tab后，末行矩形、可见索引、范围和首屏离屏测量稳定，Reveal只完成一次、
  不增加Setup／Bind；直接LayoutVisible先于绘制消费通知。旧4961a2c配相同回归
  两项失败，修正后通过。原有样式用例改为断言变色保留历史尺寸与前缀，保留所有
  池、偏移及真实字体10→20重测断言，并补重新绑定离屏行更新旧尺寸的检查。
- [x] 既有表格例程补末尾操作说明，F6增加可见索引和max-scroll输出。Ubuntu
  22.04.5 amd64、独立Xvnc :90／xfwm4 4.16.1（合成开启）：UI／Software 1x、
  GUI／OpenGL 1x、GUI／Software 2x、UI／OpenGL 2x，均以实际Image资源类型和
  PixelScale核对后端。万行grid模式完成Reveal、移入／离开、实际滚动条拖到底、
  按住／点击末行、三次反复移入、亮暗切换九阶段：scrollY／maxY始终678896，
  可见索引9993～10000稳定，点击后Current为record-09999。截图确认末行与滚动条
  不回跳；F6原有几何／内容断言通过。默认plain模式Software 1x也通过全部阶段，
  scrollY／maxY稳定668896。普通真实行高变化仍允许更新估算，不声称全局精确行高。
- [x] `DISPLAY=:90 GOWORK=off go test -json -count=1 ./...`：3898项通过、
  15项既有跳过、零失败，含保留的未跟踪测试；跳过为手工桌面／剪贴板及macOS
  签名环境。gui／widgets／widgets/ui／ui的race、相关包及窗口例程vet通过；
  Windows amd64／macOS arm64的相关包和窗口例程CGO_ENABLED=0构建通过，
  未执行远端原生验收。OpenGL为Mesa llvmpipe，本轮不作硬件GPU性能结论。
- 日志、源码基线、屏幕截图和九阶段断言在 `/tmp/goui-list-state-cache-_fifxhbq`。
  默认模式的首次外部脚本因坐标误算未点击到末行，Current断言失败；按截图修正
  坐标后完整复验通过，保留失败脚本／日志，未放宽输入或状态断言。
  本轮窗口正常关闭，独立X11会话已停止；未修改用户桌面或系统设置。

## TableView 行装饰范围（2026-11-04）

- [x] 行背景、Hover／Pressed／Selected及Current轮廓统一使用行分配宽度与
  实际分配列总宽度的较小值；右侧空白由TableView背景承接。伸展列按实际宽度
  铺满，关闭伸展恢复空白。不改ListView布局、行命中、Snapshot或Painter。
- [x] 扩展已有状态优先级与焦点测试：1x／2x精确检查预乘RGBA、末列内侧颜色与
  外侧透明、键盘／显式Focused轮廓尾边，保留原状态及输入断言；另检查排序／
  回收和伸展开关后的范围。旧1398487配新增断言失败，外侧RGBA为不透明白／绿；
  修正后通过，未放宽容差或删除旧条件。例程注释同步明确装饰与视口背景边界。
- [x] Ubuntu 22.04.5 amd64，独立Xvnc :90／xfwm4 4.16.1（合成开启）：
  UI／Software 1x、GUI／OpenGL 1x、GUI／Software 2x、UI／OpenGL 2x，
  八条数据的实际后端／PixelScale、F6几何／内容和截图采样均通过。旧Software
  1x右侧空白含RGB(235,235,239)与(246,246,248)两种颜色，修正后四组均为统一
  视口RGB(246,246,248)，真实悬停、按住和选中后仍一致；网格保留8条底线和5条
  右边线。OpenGL 1x伸展／关闭伸展的屏幕采样及F6通过，2x横向滚动检查通过。
- [x] `DISPLAY=:90 GOWORK=off go test -json -count=1 ./...`：3896项通过、
  15项既有跳过、零失败，含保留的未跟踪测试；跳过为平台手工交互／剪贴板及
  macOS签名环境。widgets／widgets/ui的race、相关包／例程vet通过；Windows
  amd64／macOS arm64的相关包及例程CGO_ENABLED=0构建通过，未执行远端原生验收。
- 日志、旧源码、截图和屏幕采样结果在 `/tmp/goui-table-row-bounds-tdhegpa0`。
  OpenGL为Mesa llvmpipe，本轮不作性能结论；既有全仓窗口测试副作用限制于独立
  会话，不修改用户桌面或系统设置。本轮窗口正常关闭，独立会话已停止。

## TableView 末项网格收口（2026-11-04）

- [x] 修正省略末行底线／末列右边线的旧契约：网格跟随数据收口，外框仍独立包围
  视口。共享lineHeight／columnLineWidth同步正文测量、内容避让、表头和绘制，
  不改GUI、Painter、主题配色或公开API。设计及Qt 6.8.0源码依据见DesignTableView。
- [x] 新增96组空／单／少量数据、单／多列、横／竖开关、alpha128／255、1x／2x
  像素回归；整数线带满覆盖，预乘RGBA容差仅一级量化。内容后画且填满，仍不
  覆盖末项网格；交点alpha不加深，数据外部保持透明，空表不虚构记录。
  增补隐藏／恢复末列和增删末行后的内容分配、表头对齐检查。
- [x] 旧1c80afd上新增回归失败，末列表头右边线实际RGBA为0，预期128,0,0,128；
  修正后通过。同步三项原有测试的末项线宽／行高／像素预期，保留内容高度、
  列位置、外框和透明色几何等断言，不删除既有覆盖。widgets／widgets/ui及
  例程包测试通过。
- [x] 既有窗口例程增加-rows（默认10000），支持3／1／0条数据；Reveal last
  仍按初始稳定ID，F6编辑器断言同步末列避让，不另建测试程序或修改事件路径。
- [x] Ubuntu 22.04.5 amd64，独立Xvnc :90／xfwm4 4.16.1（合成开启）：
  UI／Software 1x、GUI／OpenGL 1x、GUI／Software 2x、UI／OpenGL 2x，
  各8条数据的F6几何／内容断言及实际屏幕网格通过。以原生Image资源类型与
  PixelScale核对实际后端／缩放；四组截图按不透明RGB(220,220,225)精确采样，
  均为8条底线、5条右边线，物理宽度各1／2像素，右下交点颜色一致。
- [x] OpenGL 1x的3条数据验证亮暗、grid／thick、Notes隐藏／恢复、末列伸展、
  TextInput焦点边框及粘贴retained，模型与F6文本一致。OpenGL 2x缩窄后真实
  横向滚轮滚至X=226 DIP，F6及屏幕表头／正文对齐通过；Software 1x补空表／
  单行窗口。未逐项重验万行菜单、排序或全部编辑组合键。
- [x] `DISPLAY=:90 GOWORK=off go test -json -count=1 ./...`：3896项通过、
  15项既有跳过、零失败，含保留的未跟踪测试；跳过为平台手工交互／剪贴板及
  macOS签名环境。widgets／widgets/ui／例程的race、vet通过，Windows amd64／
  macOS arm64的相关包及窗口程序CGO_ENABLED=0构建通过，未执行远端原生验收。
- 日志、旧代码失败、截图和屏幕像素记录在 `/tmp/goui-table-trailing-4d9joo9e`。
  OpenGL为Mesa llvmpipe，不作硬件GPU或性能结论；全仓既有窗口测试及粘贴仅
  使用独立桌面／剪贴板，不影响用户会话。本轮窗口正常关闭，独立会话已停止。
  首次外部窗口脚本将Software资源类型误写为common.Image；按源码校正为实际的
  software.imageResource后完整重验通过，没有接受后端回退或放宽类型检查。

## ButtonGroup 接缝端点（2026-11-04）

- [x] 修正省略右／下边的 C 形环带：内轮廓只收缩实际拥有的三边，使接缝端点
  垂直封口。与背景共用收缩 helper，不改布局、分隔边归属或后端 API。
- [x] 新增96组横／纵、1／1.25／1.5／2x、边宽1／2／4、统一／独立圆角、
  alpha128／255的预乘像素回归。接缝对齐物理像素，保留满覆盖与两级量化断言；
  原有中段、布局、点击及语义测试保持。旧81bb1ad配相同新增测试失败，
  例如2x端点alpha仅128，预期255；修正后相关测试通过。
- 待单独设计：最初纵向30 DIP、1.25x的非对齐接缝仍有AA合成细线；用两个普通
  相邻矩形 Path 可独立复现（不透明预期255、实际192）。新增闭合回归使用32 DIP
  区分端点几何与此通用限制，不把分数物理坐标的拼接算作本轮修复通过。
  证据及旧代码回归保留在 `/tmp/goui-button-seams-zzlyn8gu`，规划见 Roadmap。

## 圆角例程按钮交互（2026-11-04）

- [x] 为 corner-button 补全 Hover／Pressed 和 focus 部件：鼠标只变背景，
  Normal focus透明／零边宽，FocusVisible白色2 DIP。没有修改全局样式合并、
  Focused覆盖或输入分发。临时副本移除focus规则后，第一次按下即在尾边像素
  失败（预期按压背景90,130,180，实际边框60,80,110），修正配置后通过。
- [x] 窗口自动回归通过正常 DispatchEvent 检查三项悬停、按下、释放、移出取消、
  Tab／Shift+Tab及鼠标退出键盘提示；断言状态、Snapshot、接缝两端／中段和
  完整键盘焦点尾边。保留已有表面AA、圆角切换、Popover显示／隐藏／销毁断言。
- [x] Ubuntu 22.04.5 amd64，独立 Xvnc :90／xfwm4 4.16.1（合成开启），
  Software／OpenGL（Mesa llvmpipe）1x／2x 四组自动验收通过，检查实际后端。
  OpenGL 1x 实际鼠标悬停、按住、释放、移出取消及Tab／Shift+Tab、切换四角与
  Popover外观检查通过。例程自动像素仍由RenderWidget使用Software计算，
  不将其当作OpenGL读回；屏幕外观为单独观察。非对齐拼接限制见上一节。
- [x] `DISPLAY=:90 GOWORK=off go test -json -count=1 ./...`：3798项通过、
  15项既有跳过、零失败，含保留的未跟踪测试。跳过为平台手工交互／剪贴板和
  macOS签名环境；全仓既有窗口测试的桌面副作用限制在独立会话。
  gui／theme／ui的race、受影响包及窗口程序vet通过；Windows amd64／
  macOS arm64的相关包及窗口程序CGO_ENABLED=0构建通过，未执行远端原生验收。
- 日志、旧代码复现和截图在 `/tmp/goui-button-seams-zzlyn8gu`；本轮仅改变
  GUI端点几何及例程样式／验证，不修改三后端或nanovgo依赖。
  本轮窗口及Popover正常关闭，独立X11会话已停止。

## 圆角边框外侧毛边（2026-11-04）

- [x] 复现 tests/window/gui/corner_radius 首个蓝底／4 DIP浅灰边框的外侧毛边。
  独立 Software 像素回归在旧代码失败，旧599f9eb配新增 OpenGL 窗口断言也失败
  （外缘RGBA为86,97,107,135，独立边框参考73,73,73,80）；不通过放宽容差掩盖。
- [x] GUI 对不透明边框将背景退入其中线，四角同步归一与收缩；ButtonGroup 的
  共享尾边保持背景覆盖，宿主普通表面同步。独立背景／边框、半透明 Over、
  最终擦除模式及三绘制后端的 API／native 顺序不变；不修改 nanovgo。
  设计与 Flutter 3.38.0 源码依据见 [DesignCornerRadius](DesignCornerRadius.md)。
- [x] 外缘回归覆盖 Software 的1／1.25／1.5／2x、统一／独立圆角、背景alpha128／
  255、clip、90度旋转及非等比缩放；透明组合的中心／直边颜色以标准库 Over 参考
  断言，固定容差为两级8位量化。更新四项旧指令测试的背景矩形／半径预期，
  保留边框、布局、文本、插入符及颜色断言，不弱化已有条件。
- [x] Ubuntu 22.04.5 amd64，独立 Xvnc :90／xfwm4 4.16.1（合成开启），Software／
  OpenGL（Mesa llvmpipe）1x／2x 四组窗口验收通过，内部新增外缘颜色检查覆盖两种
  RasterScale。实际鼠标切换、Popover及1x截图检查通过；固定位置的外缘屏幕RGB由
  192,204,217变为238,238,239，外侧蓝色消失，圆角与分组共享边保持。
- [x] 全仓 go test：3701项通过、15项既有跳过、零失败，含保留的未跟踪测试。
  gui／widgets／theme／ui 的 race 与受影响包／窗口程序 vet 通过；Windows amd64／
  macOS arm64 的相关包和窗口程序 CGO_ENABLED=0 构建通过。本轮未执行远端原生验收，
  本机 llvmpipe 结果不作为硬件 GPU 性能结论。
- 同 Go 1.25.8／CPU／GOMAXPROCS=1、200ms×3 的 PaintStyledBox helper 对照：
  统一值迁移前150.8～163.1ns、后183.8～190.0ns，均32B／2 alloc；四角前571.6～
  582.3ns、后623.5～646.2ns，均608B／4 alloc。新增几何计算，无额外绘图资源或
  常规绘制命令；不是整帧性能测量。日志、截图及旧源码在 `/tmp/goui-border-aa-04as42e4`。
  本轮窗口和 Popover 正常关闭，独立 X11 会话已停止。

## 绘图路径工具归属（2026-11-04）

- [x] RoundRectPath／RoundRectBorderPath 及其曲线计算迁到 graphics/utils，
  三后端／GUI／例程／测试通过公开 Path 操作构造，不直接访问指令切片。
- [x] Path 增加 MoveTo／Hole／Grow 基本记录能力，保留48／96槽位预分配；
  CurrentPos 跳过孔洞标记，Close 返回当前轮廓起点。二次到三次曲线换算迁为
  utils.QuadBezierTo，原 Path 方法及两个调用点同步迁移。纯路径与曲线逻辑测试
  放所属包，不改变三后端的绘制、资源或 native 调用顺序。
- [x] `DISPLAY=:90 GOWORK=off go test -json -count=1 ./...`：3645项通过、
  15项既有跳过、零失败，含保留的未跟踪测试；跳过为平台手工交互／剪贴板及
  macOS 签名环境场景。graphics／utils／Software／gui 的 race、受影响包及两个
  圆角窗口程序的 vet 通过，Windows amd64／macOS arm64 的相关 graphics／GUI／
  窗口程序 CGO_ENABLED=0 目标构建通过，未执行本轮远端原生验收。
- [x] Ubuntu 22.04.5 amd64，独立 Xvnc :90／xfwm4 4.16.1（合成开启），
  Software／OpenGL（Mesa 23.2.1 llvmpipe）：圆角像素与 GUI 1x／2x 共八组、
  ClearPath 两后端1x两组自动验收通过。实际鼠标切换四角、打开 Popover 的外观
  检查通过，按钮共享边与阴影无变化，正常关闭无异常；不作为硬件 GPU 性能验收。
- [x] 同 Go 1.25.8／CPU／GOMAXPROCS=1、200ms×3 的 PaintStyledBox 对照：
  统一值迁移前后均为32B／2 alloc，四角均为608B／4 alloc，未增加切片扩容；
  不由 helper 耗时推导整帧性能。前置 Path 提交单独导出源码验证相关测试通过，
  按基础记录能力、工具算法迁移及适配拆分提交。
- 日志、截图与前置提交验证源码在 `/tmp/goui-graphics-utils-g7i38tws`；
  本轮窗口已正常关闭，独立 X11 会话已停止。
- 不修改 nanovgo，不发布新 tag；正式依赖仍为 v0.0.11。一个未跟踪旧 Overlay
  例程同步必要调用以保留工作区可编译，不纳入提交。

## 四角圆角与盒形阴影（2026-11-04）

- 设计见 [DesignCornerRadius](DesignCornerRadius.md)。
- [x] 共享 CornerRadius、比例归一与轮廓命中；背景／环带路径及多轮廓遍历。
  环带内轮廓反向且显式标记孔洞。Direct2D 检查 GeometrySink.Close HRESULT，
  失败时释放几何资源。原型发现的 NanoVG AA 重复合成用 stencil 覆盖处理修正，
  没有引入 CPU 读回、纹理／FBO 缓存或逐后端视觉补偿。
- [x] 三阴影后端、完整圆角样式与消费者迁移；统一值保留绘制快捷路径。
  nanovgo 分为 AA 修正 `3a6078d`、四角阴影 `ba74253`，已推送 main 与
  annotated tag `v0.0.11`。GOUI 使用该正式依赖，无 replace／仓库内 workspace。
  Style.Radius getter 迁为 CornerRadius；DrawBoxShadow 统一值显式用
  UniformCornerRadius 包装。Rule.Radius、BoxShadow 参数及统一边框宽色不变。
- [x] `DISPLAY=:89 GOWORK=off go test -json -count=1 ./...`：3642项通过、
  15项既有跳过、零失败，包含保留的未跟踪旧测试。跳过为平台手工交互／剪贴板及
  macOS 签名环境用例，不计作通过。相关 geometry／style／graphics／gui／widgets／
  theme／ui race、nanovgo 全包 race 与受影响包／专项窗口程序 vet 通过。
  首次全仓运行的8项 cmd/goui 失败来自临时 go.work 排除 fixture 模块；换正式
  tag、GOWORK=off 后全部通过，未修改断言或 skip。vet 的新增未命名字段字面量已修正。
- [x] Ubuntu 22.04.5 amd64，独立 Xvnc :89／xfwm4（合成开启）、Mesa llvmpipe：
  Software／OpenGL 的窗口与离屏像素验收通过，GUI 1x／2x 四组通过。环带及阴影
  离屏矩阵覆盖1／1.25／1.5／2x、旋转／缩放、clip、半透明、正负 Spread、小圆角
  粗边框及半径150／sigma1；实际鼠标切换四角、ButtonGroup 接缝及 Popover 外观通过。
  正式 tag 下重验 Software 像素、OpenGL 2x 像素、Software 2x GUI 和 ClearPath。
- [x] Windows 10 19045 amd64／RDP／Direct2D 与 macOS 15.7.7 M1 arm64／VNC／
  OpenGL，窗口1x／2x 自动验收通过；原生桌面实际切换与 Popover 外观检查通过，
  正常关闭无异常。Direct2D 原生核相对独立高斯中心积分最大差3.534/255，按既有
  一物理像素足迹包络验收，固定色值余量3/255；初版严格中心相等的失败及原因见设计。
  Windows RDP 的 OpenGL 创建失败（can not choose useful pixel format），属于环境
  验证缺口，未回退冒充通过。未验收硬件 GPU 性能、混合 DPI 或 Linux arm64。
- [x] Windows amd64／macOS arm64 的受影响包与专项窗口程序 CGO_ENABLED=0 构建
  通过。按几何路径、阴影后端、样式消费者、窗口验收拆分；前置提交单独导出源码
  验证编译与相关测试，避免中间提交依赖未提交实现。
- 同 Go 1.25.8／CPU、GOMAXPROCS=1、200ms×3 的 PaintStyledBox helper 对照：
  旧统一值118.1～128.7ns、32B／2 alloc；新统一值152.2～153.1ns、32B／2 alloc；
  四角564.3～575.9ns、608B／4 alloc。仅测记录型 Painter 的值处理／路径构造，
  不代表 GPU、软件栅格或整帧性能；未引入额外路径缓存。
- 验证日志、截图与对照源码位于 `/tmp/goui-corners-gzvnkvl2`；远端临时目录为
  `goui-corners-20261104`。本轮窗口、Popover 及新开的终端正常关闭，临时桌面连接
  断开，独立 X11 会话已停止；既有 SSH 与用户窗口保留。两个未跟踪旧例程仅同步
  必要 API，不纳入提交。
- PathShadow、四边分色和圆角子树裁剪留待具体需求。

## 非显示区域绘制与续帧（2026-11-04）

- 设计见 [DesignDrawable](DesignDrawable.md)。
- [x] 通用 IsDrawable、空结构裁剪子树剔除及保守的 Widget 请求过滤，不依赖
  ScrollView 类型；未显示／暂停的宿主不可绘制，布局与待状态样式仍正常处理。
- [x] ProgressBar 与 Demo 无限视觉动画改为绘制后判断续帧，保留离屏渲染契约。
  RenderWidget 使用独立目标，不发送屏幕帧信号，不改变屏幕裁剪或启动续帧。
- [x] `DISPLAY=:88 go test -json -count=1 ./...`：3638项通过、15项既有跳过、零失败；
  跳过为平台手工交互／剪贴板及 macOS 签名环境用例，不计作通过。
  `go test -race ./gui ./widgets ./example/demo/...` 和受影响包／专项窗口程序 vet 通过。
- [x] Ubuntu 22.04.5 amd64，独立 Xvnc :88／xfwm4 4.16.1（合成开启）：Software／
  OpenGL 1x／2x Native 四组及 Software 1x、OpenGL 1x／2x Integrated 三组通过。
  自动断言覆盖完全裁出后帧／资源稳定、部分可见、滚回恢复、最新内容、布局失效
  及屏幕外 RenderWidget。Demo 实际鼠标／滚轮操作与截图确认忙等待、DrawingArea
  各自可见时运行、裁出后 HUD 为 0、滚回恢复且开关保持。OpenGL 为 Mesa llvmpipe，
  2x 为应用缩放覆盖，不作为硬件性能／高刷／混合 DPI 验收。
- [x] Windows amd64／macOS arm64 的受影响包、Demo 及专项程序 `CGO_ENABLED=0`
  交叉构建通过，未执行远端原生验收。本轮 Demo 与独立会话已关闭，验证日志和截图
  在 `/tmp/goui-drawable-HxoNcd`。按通用绘制内核、视觉动画／Demo 接入拆分提交。
- 鼠标移动额外重绘、固定节拍与原生帧时钟留待后续。

## HUD 空闲 FPS 清零（2026-11-04）

- [x] 静止一秒后用单次 Timer 请求一次清零重绘，FPS 显示 0 并保留最近完成帧耗时；
  该重绘不重新启动空闲检测，普通绘制恢复统计。包含 Painter.End 的实际完成时刻。
- [x] 停止采集／销毁 HUD／关闭窗口时停止并断开 Timer；同步八语言 Demo 提示、
  设计与窗口验证步骤，替代初版“静止保留 FPS”行为。
- [x] `DISPLAY=:88 go test -json -count=1 ./...`：3633项通过、15项既有跳过、零失败；
  diagnostics／internal diagnostic 的 race、受影响包 vet 通过。
- [x] Ubuntu 22.04.5 amd64、独立 Xvnc :88／xfwm4 4.16.1，Software／OpenGL
  1x／2x 四组窗口自动验收通过：空闲仅一次清零帧和文字重建，此后帧／资源稳定，
  恢复两秒主动绘制后正常增长；停止采集和退出清理正常。实际桌面截图确认 0 FPS
  及恢复后的活动读数。OpenGL 为 Mesa llvmpipe，不作为硬件性能或高刷验收。
- [x] Windows amd64／macOS arm64 的 HUD、Demo 和窗口程序 `CGO_ENABLED=0`
  交叉构建通过；未执行远端原生验收。日志及截图在 `/tmp/goui-hud-idle-yCcCOQ`。

## 显式 diagnostics HUD（2026-11-04）

- 设计见 [DesignDiagnostics](DesignDiagnostics.md#显式性能浮层-hud2026-11-04)。
- [x] Capture.ShowHUD／HUD.SetPosition／Destroy，复用 AfterPaint 与单窗口纯值读取，
  250 ms 更新文字，窗口销毁／采集停止／应用退出释放，不启动刷新循环。
- [x] Demo 接入已有诊断采集，八语言开关与统计说明。
- [x] `DISPLAY=:88 go test -json -count=1 ./...`：3631项通过、15项跳过、零失败。
  跳过为现有平台交互／剪贴板用例与 macOS 签名环境测试，不计作桌面验收。
  `go test -race ./gui/diagnostics ./internal/diagnostic ./gui` 和受影响包 vet 通过；
  单窗口简要读取的包内检查为零堆分配。
- [x] Ubuntu 22.04.5 amd64，独立 Xvnc :88／xfwm4 4.16.1（合成开启），Software
  与 OpenGL 1x／2x HUD 四组自动验收通过。OpenGL 为 Mesa 23.2.1 llvmpipe，
  不是硬件性能／高刷验收。原 diagnostics 主窗口／Popover 用例两后端 1x 通过。
  实际桌面输入与截图确认点击穿透、位置更新、动画数字显示；Demo 的 Integrated
  主窗口验证启用／跨页保留／停止移除，所有进程与独立会话在验收后清理。
- [x] `CGO_ENABLED=0` Windows amd64／macOS arm64 的 HUD、Demo 与专项程序构建通过。
  未执行远端或 Direct2D 原生验收。额外 Linux arm64 构建失败于未改动的
  `platform/linux/libs/libc/syscall_linux.go`：`syscall.SYS_PIPE`／`SYS_POLL` 未定义；
  不扩大本次范围，保留到 [Linux arm64 计划](PlanLinuxArm64.md)。
- 验证日志与本机截图：`/tmp/goui-hud-cOzWKO`；按核心功能、Demo 接入分两次提交。
  原生帧调度和高刷新率支持留待后续，不包含本次实现。

## v0.6.0 正式发布（2026-11-03）

- [x] 以 v0.5.0 为基线，冻结 GitHub main 提交
  `691493afe4a390de52a9036b84990a35ed827ed4`；annotated tag v0.6.0 已推送并核对
  peeled SHA 一致，不改写标签。Demo 0.6.0 / build 1；正式发布且 Latest 为 v0.6.0。
- [x] 干净候选源码全仓 `CGO_ENABLED=0 go test -json -count=1 ./...` 在独立 X11
  通过3415项、跳过10项、零失败；Linux amd64／Windows amd64／macOS arm64 全仓
  构建通过，GUI／UI／diagnostics／textedit／Demo／资源包 race 通过。
  使用候选构建的 cmd/goui、Go 1.25.8、GOWORK=off、trimpath、-s -w 构建正式附件。
- [x] 最终分发程序原生键鼠验收：Ubuntu 22.04.5／独立 Xvnc／xfwm4／OpenGL
  llvmpipe、Windows 10 19045／RDP／Direct2D、macOS 15.7.7 M1／VNC／OpenGL，
  应用请求1x；基础控件、文本、输入策略／遮蔽、滚动、下拉重开、跨页诊断、窗口调整
  和正常退出通过。Windows 使用最大化／恢复验证窗口调整；实际系统 DPI 条件见附件。
  未重新覆盖全部后端／DPI、真实中文 IME、多屏、拖放或触摸，不以公证替代桌面操作。
- [x] Windows PE GUI 子系统及版本0.6.0.1核对通过，无 Authenticode 签名。
  Mac 公证 ID `a74f26f8-f35f-4bb8-8b54-d087a08130e1` 为 Accepted；Developer ID、
  runtime、时间戳及最终 ZIP 解压后的0.6.0／1、签名、staple、Gatekeeper 检查通过。
- [x] Draft 五份附件的名称／大小／GitHub digest、下载摘要及原件逐字节比较通过；
  公开后再次下载校验通过，匿名 SHA256SUMS 下载一致。Go 官方代理解析 v0.6.0 的
  Origin.Hash 为候选 SHA；仓库外独立模块以 v0.6.0 验证 State 与输入策略通过，无 replace。
- [x] 中英文 README 下载链接、Demo 说明、Roadmap 与 [ReleaseV060](ReleaseV060.md)
  已更新；三张 Demo 截图替换为本次最终产物的真实基础控件页，统一1120×800，
  裁除桌面背景并保留窗口外观，标注后端／亮暗模式，不改已发布附件。正式链接：https://github.com/golang-gui/goui/releases/tag/v0.6.0 。
- [x] 独立 X11 与本轮创建的远程桌面连接已关闭，保留远端用户窗口及既有 SSH 连接；
  Mac 输入源恢复为简体拼音。日志、产物、原生截图与工具问题记录在
  `/tmp/goui-release-v060-hi951a3x`，Mac 原件在 `/tmp/goui-release-v0.6.0.h7RjVo`。


## 清理失效例程与修正原生测试（2026-11-03）

- [x] 按确认范围移除五个未跟踪旧例程：`example/filemanager`、`gui_transparency`、
  `gui_window_chrome`、`integrated`、`overlay`；其它未跟踪文件保留。旧源码在仓库外
  `/tmp/goui-test-cleanup-t5ichj5z/removed-examples` 备份，文档中的当前入口改用 Demo
  及现有独立窗口程序，文件管理例程的设计与验收历史保留并标明已清理。
- [x] `tests/window/gui/window_position` 使用 UniformInsets 适配四边 Padding，保留
  显示前、工作区／相对／自身定位、重复请求、不跟随、非法值和销毁对象的原有断言。
- [x] 将旧 `ui/timer_native_test.go` 的两种原生循环场景迁至独立
  `tests/window/ui/timer`，不再通过包内 init 启动。保留线程、单次／周期、重用、
  Stop、非法重启及退出检查；未消费 State 更新断言不重建，另一次通知显式请求
  全应用更新并等待构建完成。初次声明失败时以公共 GUI Timer 检查共享调度器关闭，
  不读取 UI Timer 私有字段，不新增生产接口；包内状态／绑定测试继续覆盖局部更新。
- [x] 原工作区 `DISPLAY=:86 go test -json -count=1 ./...`：3626项通过、15项跳过、
  零失败，含保留的未跟踪测试。`go test -race -count=1 ./ui ./gui` 与两个命令包的
  vet 通过；未调整其它旧测试的断言或 skip。测试写入的16个既有 PNG 已恢复。
- [x] Ubuntu 22.04.5 amd64、独立 Xvnc :86／xfwm4：Timer 两场景的正常及 race
  版本通过，race 覆盖 GOMAXPROCS=1／2，保留正常异步抢占；无可见窗口、不使用
  Painter。窗口定位 Software、1x／2x、None／Native／Integrated 六组自动模式通过。
  两程序 Windows amd64／macOS arm64、CGO_ENABLED=0 交叉构建通过；未执行远端
  原生验收、多屏／混合 DPI 或手动交互。日志及备份见上述临时目录。


## v0.6.0 Demo 与完整能力清单（2026-11-03）

- 设计见 [DesignDemo](DesignDemo.md#v060-展示与文档更新2026-11-03)。
- [x] 文本输入策略／遮蔽分栏与八语言资源，保留大文档编辑与局部更新。
- [x] 显式跨页 diagnostics，默认关闭、手动读取、停止冻结及退出清理。
- [x] 中英文 README 完整能力表与 Roadmap 基线，Demo 元数据准备为0.6.0。
  下载仍指向已有的0.5.0，历史体积／内存数据单独标明；本轮不发布版本或附件。
- [x] Demo／资源包测试、race 与 vet 通过；最终已跟踪源码及本轮文件的独立副本
  `DISPLAY=:86 go test -json -count=1 ./...`：3415项通过、10项既有跳过、零失败。
  Windows amd64／macOS arm64 全仓交叉构建通过；`CGO_ENABLED=0` 经 cmd/goui
  按最终配置构建 Linux amd64／Windows amd64／macOS arm64 Demo 均通过。
- [x] Ubuntu 22.04.5 amd64、独立 Xvnc :86／xfwm4 4.16.1，Software 1x／OpenGL
  （llvmpipe）2x 原生键鼠验证输入拒绝／截断、80组合字素、遮蔽切换、跨页保留与
  诊断启停；八语言切换在 Software 1x 实测保留输入，末字素显露／超时与显式清空
  在 OpenGL 2x 检查。OpenGL 1x／Software 2x 对最终布局补验820×600窄窗口、
  1 MiB长行、跨页采集、可选控件计数、停止冻结与重启；正常关闭退出0。
  临时副本只读取公开 Snapshot／自有状态，密码脱敏，操作全部经 XTest 原生键鼠，
  未引入 DevServer；不把这些结果外推为 GPU 性能或真实输入法验收。
  cmd/goui 构建出的未加观测辅助代码的 Linux Demo 另经启动、切换文本／检查页面、
  外观复核及正常关闭检查，退出0。
- 本轮例程发现与处理：较长说明挤占窄窗口编辑区，改为样例按钮 Tooltip；检查页
  按钮换行后压缩 JSON，改为整体纵向滚动及固定320 DIP阅读区。没有改库核心。
- 原工作区全仓测试仍有六个未跟踪旧例程编译错误及未跟踪 timer 旧断言失败，
  未删除／跳过或修改这些文件，16个既有 PNG 已按备份恢复。未运行远端桌面、
  真实中文输入法候选交互或物理 GPU。日志、构建与截图保存在
  `/tmp/goui-v060-demo-lj9sd3ve`。


## TextInput 显露例程的手动／自动外观（2026-11-03）

- [x] 默认手动模式使用正常 Modern 主题和自然测量高度，保留光标／焦点／选区。
  专用样式仅用于 `-auto`，界面标记模式；像素视口检查原生行高以免同时裁剪误判。
  原生输入像素检查改用 `-auto -hold`；不改变 Widget 或样式系统实现。
- [x] Ubuntu 22.04.5 amd64、独立 Xvnc :86／xfwm4 4.16.1：Software 1x／OpenGL
  （llvmpipe）2x 手动模式经原生键鼠验证，初始焦点可直接输入；自然高度与实际高度均为
  28 DIP，截图断言确认光标闪烁、全选高亮及切换焦点边框，人工复核文字无裁剪。
  Software／OpenGL 1x／2x 自动模式均通过，64 DIP 视口通过原生行高断言；
  `-auto -hold` 的原生 F7／F6 显露／遮蔽像素检查通过，关闭退出 0。
- [x] 已跟踪源码副本 `DISPLAY=:86 go test -json -count=1 ./...`：3413 项通过、
  10 项既有跳过；最终例程编译检查及 Windows amd64／macOS arm64 交叉构建通过。
  未进行远端桌面验收。原工作区全仓测试仍有六个未跟踪旧例程编译错误；UI 进程首次
  启动段错误，单包复验未复现，复验只重现既有未跟踪 timer 断言失败。保留这些文件，
  未放宽断言；16 个既有 PNG 已恢复。日志与截图见 `/tmp/goui-obscure-example-5qx0zyx8`。

## TextInput 单字素显露反馈（2026-11-03）

- 设计见 [DesignTextInput](DesignTextInput.md#末字素短暂显露)。
- [x] 增加 ObscureDelay 与混合遮蔽映射，复用 GUI 单次 Timer；仅成功的用户单字素
  提交触发，默认关闭不分配反馈对象；Snapshot、复制／剪切限制始终保持。
- [x] 回归覆盖超时、已排队通知后的重启、相同 setter、组合符连接／Emoji、字体回退
  分裂、显露字符比掩码更短的源坐标、非输入来源，以及焦点／配置／生命周期取消。
  超时不取消异步粘贴；排版销毁回调改变可编辑状态后停止过期预编辑，补防护前该回归
  在只读场景失败，未弱化断言。销毁、计时器关闭及声明式省略恢复覆盖保留。
- [x] UI 声明协调与独立窗口用例 `tests/window/ui/textinput_obscure` 完成；两次全应用
  重建不重启倒计时，正文绑定与控件身份保留。测试统一边框、透明光标，比较同倍率
  下独立参考的非空预乘 RGBA，不把离屏比较等同于桌面合成像素验收。
- [x] Ubuntu 22.04.5 amd64、独立 Xvnc :86／xfwm4 4.16.1，Software／OpenGL
  （llvmpipe）1x／2x 自动窗口检查均通过；OpenGL 1x／Software 2x 另经 xdotool
  原生鼠标键盘输入，F7 验显露、等待后 F6 验遮蔽，正常关闭退出 0。本地 XIM 支持
  本次 ASCII 原生输入；真正中文输入法候选交互、远端窗口及物理 GPU 未验收。
- [x] 最终已跟踪源码加本轮文件的独立副本 `DISPLAY=:86 go test -json -count=1 ./...`：
  3413 项通过、10 项既有跳过、零失败。相关五包 race、最终 GUI／UI race、相关 vet、
  Windows amd64／macOS arm64 全仓交叉构建均通过，未改 platform 或绘图后端。
- 原工作区 `go test ./...` 仍被六个未跟踪旧例程编译错误及未跟踪 timer 旧断言阻塞；
  未更改或跳过这些测试，16 个既有 PNG 已按运行前副本恢复。验证副本、失败日志和
  各后端窗口日志保存在 `/tmp/goui-obscure-delay-givk4jlg`。

## TextInput 遮蔽与共享输入策略（2026-11-03）

- 设计见 [DesignTextInput](DesignTextInput.md)。
- [x] 借用的只读编辑上下文、可组合函数策略及长度／字符／数字／用户名／密码策略。
  TextInput／TextView 用户输入、提交、删除、剪切与粘贴统一在模型修改前处理；
  程序赋值、共享模型及历史不附加策略。回调重入／销毁后的过期编辑停止提交。
- [x] TextInput 遮蔽与自定义字符：原生排版仅收到每字素一个掩码，复制度量后映射回
  源 UTF-8 坐标；复制／剪切禁用，Snapshot 正文、可见正文与预编辑正文脱敏。
  模式切换释放排版，不改模型／历史／选区；UI 用 setter 协调，不比较函数身份。
- [x] 纯逻辑、GUI／UI 回归，以及长度约束的字素连接边界 fuzz：最终 13 秒执行
  63297 次，通过完整前缀、UTF-8 及候选长度断言。相关五包 race、相关 vet 通过。
- [x] 最终已跟踪源码加本轮文件的独立副本，`DISPLAY=:86 go test -json -count=1 ./...`
  为 3370 项通过、10 项既有跳过、零失败；Windows amd64／macOS arm64 全仓交叉
  构建通过。原工作区 `go test ./...` 的六个未跟踪旧例程编译错误及未跟踪
  TestTimerNativeRuntime/runtime 旧断言仍失败；未更改或跳过，16 个既有 PNG 已恢复。
- [x] Ubuntu 22.04.5 amd64、独立 Xvnc :86／xfwm4 4.16.1，Software／OpenGL
  （llvmpipe）1x／2x 的 textinput 窗口用例均通过。掩码／普通文本与独立参考的
  非空预乘 RGBA 一致，源字素导航、删除、历史、剪贴板与共享模型断言通过。
  xdotool 原生鼠标键盘另验 OpenGL 1x／Software 2x，字符过滤、限长、多行、
  复制／剪切禁用及剪贴板不变均通过。独立会话使用本地 XIM，不继承其它桌面的 Fcitx。
- [ ] 真正中文输入法的候选窗位置与组合交互、Windows／macOS 原生窗口尚未验收；
  本轮按请求只验证本机。预编辑遮蔽、源坐标候选位置和最终提交已有 GUI 逻辑回归，
  不将其或交叉编译算作上述桌面验收。
- 验证副本、原工作区失败及各后端窗口日志位于 `/tmp/goui-text-input-8ulo_74a`。

## Label 文字资源缓存修复（2026-11-03）

- [x] 第一阶段：比较基础与格式范围的最终文字属性，等价样式保留资源；颜色以值快照
  比较并复用范围 setter，基础色更新后恢复范围色；字体／装饰变化延迟重建，
  换行／对齐沿用原生 setter。选区逻辑、解析及 Painter 图片缓存契约不变。
- [x] 两项新增回归在旧实现上失败，分别验证等价通知不重建、颜色变化复用与范围恢复；
  补充可变／不可比较颜色、选区几何及段落 setter 验证，保留像素与销毁覆盖。
- [x] 第一阶段独立提交副本 `go test -count=1 ./gui ./widgets ./widgets/ui` 通过，
  含销毁通知改变正文／销毁控件的回归。
- [x] 第二阶段：测量与显示排版隔离，初次对象留给绘制，不同约束使用临时排版；
  四项固定数组保存纯值度量，显示尺寸直接读取而不占槽位；失败不缓存、卸载清理。
  原定两槽在 demo WrapBox／ScrollView 四种约束下会抖动，按实际查询调整，
  不增加长期原生资源或 map／LRU。补充四约束＋显示尺寸交替的回归。
- [x] Ubuntu 22.04.5 amd64、独立 Xvnc :86／xfwm4 4.16.1，Software／OpenGL
  （llvmpipe）1x／2x 四组 `tests/window/gui/label_cache` 通过。重复布局、四种查询和
  等价样式各 10 次均零排版／尺寸／栅格化／图片重建；颜色保留排版并正确更新图片，
  字体变化保留必要重建。每组用独立重建的参考 Label 比较非空预乘 RGBA，换行／
  对齐及格式范围一致。首次阶段切换的冷查询导致断言失败，保留原断言并按同路径预热。
- [x] 同会话／后端／1x／同源码基线，原生 xdotool 输入复验 demo（仅副本导入 dev
  以读取 diagnostics，未修改正式 demo、未使用语义动作）：两后端 10 次悬停往返
  均为 20 帧，40 次排版／栅格化／图片重建降为 0；10 次滚轮的 10 帧栅格化由
  10 降为 6。Software 60 次拖动样本前后均合并为 10 帧，SetSize 2777→6，
  栅格化 140→6、图片重建 134→6；因精确独立测量，排版创建／销毁由 7→18，
  均在调用内释放，不增加长期原生对象。OpenGL 输入合并为 12／13 帧，分别有
  162／9 次栅格化，不用这些帧数外推 GPU 性能或应用加速比例。
- [x] 最终独立源码副本 `DISPLAY=:86 go test -json -count=1 ./...`：3328 项通过、
  10 项既有跳过；GUI／diagnostics／dev／widgets／widgets/ui／textbitmap 的 race 与
  相关 vet 通过，Windows amd64／macOS arm64 全仓交叉构建通过。本轮只按请求
  验证本机，未进行远端原生运行或物理 GPU／显示器验收。
- 验证副本、基线失败、阶段日志、demo 原始快照及 comparison.json 保存在
  `/tmp/goui-label-cache-llivs9s6`。原工作区未跟踪旧例程及 timer 测试的既有阻塞保留，
  不删除／跳过；测试改写的 PNG 按运行前副本恢复。

## 可选绘制与资源诊断（2026-11-03）

- [x] 按复核后的 [DesignDiagnostics](DesignDiagnostics.md) 分离公开 `gui/diagnostics`、
  中立会话／历史记录与 GUI 私有弱引用适配器；启用后按需关联，无 init 注册或公共内核桥。
- [x] 移除控件及 WidgetBase.Arrange 中的计数，不新增分配 setter，不改变 LayoutManager
  语义；只保留明确的测量缓存、Paint、StyleChanged、请求和资源操作计数。
- [x] rootBase 封装布局阶段，Popover 独立 layoutContent 限定时段；容量满时直接跳过
  新项，清理移到 Snapshot，避免每次遗漏都扫描全表；查询只读缓存字段。
- [x] 新增公共入口／归属与懒初始化、容量清理边界、重复 Arrange、无用户 getter 查询、
  Popover 布局阶段与失败回归；旧的像素、资源、生命周期和协议覆盖继续保留。
- [x] 当前已跟踪源码及本轮文件的独立副本 `go test -json -count=1 ./...`：3317 项
  通过、10 项既有跳过；相关八个包 race、GUI／公开诊断／协议／内部会话 vet 通过。
  Windows amd64、macOS arm64 全仓交叉构建和 Windows 八个测试目标编译通过。
  原工作区 `go test ./...` 仍被未跟踪旧例程和 TestTimerNativeRuntime 旧断言阻塞；
  未改这些文件，测试改写的既有 PNG 已恢复。
- [x] Ubuntu 22.04.5 amd64，独立 Xvnc :86／xfwm4 合成会话：公开入口窗口程序的
  OpenGL／Software、1x／2x 均通过；HTTP 显式启停、正常输入、空闲轮询、冻结与
  重启通过。Software 1x 初次与 HTTP 点击场景并行时，空闲断言遇到额外帧；
  保留断言，独占桌面串行重验通过，例程补充独占要求和完整失败数据。
- [x] remote-shell 无头：Windows 10 19045 amd64 八个目标 1760 项通过，含 DirectWrite
  与 Direct2D WARP；macOS 15.7.7 arm64 原机 Go 1.25.8 七个目标 1681 项通过，
  最终 GUI 诊断目标另复验通过。本轮未操作远端桌面。Windows 初次阶段测试因极短
  时段记录为零失败；测试查询加入已知耗时，保留原断言后通过，不更改计时实现或容差。
- [x] 同核心 CPU 10、GOMAXPROCS=1、每项 5×400ms，本次调整前后缓存测量中位数：
  关闭约 9.75 → 9.82 ns/op，仅帧约 11.15 → 9.96 ns/op，逐 Widget 约 72.48 →
  68.77 ns/op；均保持零分配。逐 Widget 的调整前数据存在波动，不外推应用加速结论。
  测量入口保留可内联的关闭门禁，避免分包后额外的函数调用。

- [x] 使用公开 API 及诊断 HTTP 端点观测临时副本，Ubuntu 22.04.5 amd64、独立
  Xvnc／xfwm4 4.16.1，OpenGL（llvmpipe）／Software 1x：20 次静态重绘均只有
  20 次文字缓存命中，无排版／位图／图片重建；图片与 DrawingArea 更新复用资源，
  空闲查询不增加帧，停止后结果冻结。该观测未修改正式 demo 或控件实现。
- [x] demo 实际悬停、滚轮与 ScrollBar 拖动观测完成。两后端 10 次悬停往返均产生
  40 次 TextLayout 创建及栅格化；最小场景中文案／样式／窗口尺寸不变，仅请求
  Label 重新布局仍产生 2 次 SetSize、1 次栅格化和图片重建。原始结果保存在
  /tmp/goui-diagnostics-observe-ij_9hnz1；资源是进程操作量，阶段耗时包含等待，
  不将输入合并后的帧数或虚拟桌面数据外推为真机 GPU 性能。
- [x] 后续完成 Label 测量／显示隔离和文字属性比较，详见本页 Label 文字资源缓存修复。
  UI Build 追踪、逐 Widget 资源归因和 GPU／合成器计时继续留在后续规划。

## TableView 自然测量保留伸展列分配（2026-11-03）

- [x] 旧实现回归复现：无界查询使两列实际宽度从 195／195 变为 100／100 DIP，
  单元格仍保留旧矩形；随后的相同尺寸布局无意义重绑了可见行。
- [x] Measure 移除实际视口／列分配写入。无界表头按基础宽度求自然高度，只更新
  测量结果；有界查询不覆盖既有 allocatedWidth、columnX、手柄 Range 或快照。
  实际列分配仍由 LayoutVisible 驱动，没有新增 gui 或 ListView 接口。
- [x] 新增列几何／完整快照／绑定次数及独立换行高度回归；旧的“无界查询后重置
  实际列宽”断言改为保留分配，另外断言自然表头 100×80、有界表头 300×40，
  保留基础宽度语义。窗口例程 F6 增加查询前后快照完全相等的检查。
- [x] 完整已跟踪源码回归、race／vet、两目标窗口例程交叉编译和 Windows／macOS
  无头原生测试均通过；命令、计数和工作区既有失败见下方 TextView 同轮记录。
- [x] Ubuntu 22.04.5 amd64，独立 Xvnc :86／xfwm4 4.16.1：OpenGL 1x UI 例程，
  末列伸展至 736 DIP 后反复悬停／移出、F6、单元格输入 measure-check、重建、
  升降序、亮暗切换及窗口缩窄再放大，9 次 ASSERT PASS，输入与列配置保持。
  Software 1x GUI 例程另验伸展、悬停及两次 F6，通过且正常关闭退出 0；
  后端由实际资源类型确认。本轮未覆盖表格 2x、远端桌面或全部输入组合。

## TextView 测量与已分配排版隔离（2026-11-03）

- [x] 旧实现包内回归复现：短文档宽度查询改写正文 native 布局、HeightIndex 和
  光标命中；正常指针悬停帧中排版从 192 变为 200 DIP，却未请求重新布局。
- [x] 小文档保持精确高度／基线查询，用临时排版并立即释放，只保留有界显示文本与
  单份标量结果；按内容／投影、宽度和高度上限区分，字体／换行变化与卸载清理。
  查询不改写正文缓存或编辑几何；无新增公共 API，长文档估计路径不变。
- [x] 新增测量／绘制／命中／范围、正常悬停帧及临时资源／缓存失效回归。
  text_sizing 的查询阶段增加自身 Rect／范围／RGBA 不变断言，不再补做 Arrange。
- [x] 包含本轮 TextView／TableView 修正的已跟踪源码独立副本，在 Xvnc 会话运行
  `go test -json -count=1 ./...`：3293 项测试／子测试通过，10 项既有跳过。
  gui／widgets／widgets/ui race、相关 vet、Windows amd64／macOS arm64 窗口
  例程交叉编译通过。原工作区完整测试仍受未跟踪旧例程接口与旧 timer 断言阻塞；
  保留原文件，已恢复测试改写的三个 PNG。
- [x] Ubuntu 22.04.5 amd64，独立 Xvnc :86／xfwm4 4.16.1 合成会话：仓库外原生
  Pango 窗口诊断，Modern 亮／暗、OpenGL／Software、1x／2x，反复不同约束查询
  并通过正常 DispatchEvent 派发指针进出；自身范围、矩形与 RenderWidget RGBA
  精确不变。实际窗口后端由资源类型及倍率日志确认；RenderWidget 为离屏像素检查，
  不代替 GPU 桌面像素验收。相同诊断换回旧实现，首轮即断言失败。
- [x] remote-shell 原生无头测试：Windows 10 19045 amd64 的 TextView／Table
  相关测试 143 项通过；macOS 15.7.7 arm64 原机 Go 1.25.8 编译运行 gui／widgets／
  widgets/ui，1607 项通过。本轮未操作远端桌面，不宣称 Direct2D／CoreText 窗口验收。
- [ ] 既有 text_sizing 窗口例程在本机 Pango／Software 1x 首阶段报
  single-line pixels differ theme=0 at 56,10；同环境旧实现也在相同位置失败，
  未弱化断言，本轮新增查询阶段因此未在该完整例程中到达。
  日志、旧／新窗口诊断、构建副本及截图位于 /tmp/goui-measure-fix-ni9ppn1s。

## DropDown 重新测量后滚动条间距丢失（2026-11-02）

- [x] 复现已布局后 StyleChanged／Measure 把行宽增加 8 DIP、原 6 DIP 间距
  变成 -2 DIP；96／320／480 限高均可触发，无限高时还会改变已实现行数。
- [x] 尺寸预热限定为尚无已实现行；后续测量不改写既有几何，行高与范围细化
  留给 ScrollView.Arrange。移除 primeWidth／primeDirty，无新增公共接口。
- [x] 回归覆盖测量约束变化、滚动偏移、Rect／Snapshot、模型缩短与恢复、
  行高失效和锚点宽度变化；窗口例程增加 Long 限高参数及鼠标进出步骤。
- [x] 已跟踪源码加本轮修改的独立副本，Xvnc 会话中执行
  `go test -json -count=1 ./...`：3288 项测试／子测试通过，10 项既有跳过、
  0 失败；widgets／widgets/ui race 及相关 vet 通过。原工作区完整测试仍因
  未跟踪旧例程的接口错误及 ui/timer_native_test.go 旧断言失败，未改动这些文件；
  已恢复测试改写的既有 PNG，未新增源码目录产物。
- [x] Ubuntu 22.04.5 amd64，独立 Xvnc :86／xfwm4 4.16.1 合成会话：旧实现
  原生鼠标移入后像素间距降为 0；修正后 1x 的 OpenGL 320／480 限高、Software
  96／无限高，以及 2x 的两后端 320 限高均通过。每组重复移入／移出三次、
  滚动、关闭重开，采样间距恒为 6／12 物理像素。主窗口实际后端由资源类型确认，
  浮窗沿用同一后端偏好，未单独探测其 Painter 类型；未使用 DevServer。
- [x] Windows 10 19045 amd64，Go 1.25.8 交叉编译的 DropDown 包内测试经 SSH
  原生运行通过；macOS 15.7.7 arm64 原机分别用 Go 1.24.9／1.25.8 编译运行
  `go test -count=1 ./widgets ./widgets/ui` 均通过。两平台窗口例程交叉编译通过，
  本轮未进行远端桌面验收。
- [ ] macOS 验证差异：本机 Go 1.25.8 交叉编译的 widgets 测试产物，在进入
  测试前于 mlang.String 初始化报 concurrent map read and map write；相同工具链
  在远端原机编译测试通过，旧实现的交叉产物也通过启动。原因尚未确定，不将该
  交叉产物计为通过，也不据此修改多语言或平台实现。日志、截图、旧／新窗口对照
  与构建副本保留在 /tmp/goui-dropdown-gutter-mrmijpt4。

## Popover 复用后的悬停残留（2026-11-02）

- [x] 逻辑回归复现关闭后 Widget.Hovered 仍为 true、Motion.Hover 已为 false，
  重开并移动到另一行后两行同时 Hovered 的问题。
- [x] Popover 先取消旧输入，并在丢弃命中路径前发送 crossing leave；Widget、
  控制器和快照同步清理。保留选中状态与正常悬停，不修改 DropDown 样式或行实现。
- [x] 新增连续关闭／释放重开，以及离开回调中重开、替换、销毁的包内回归；
  保留失焦回调重开的既有覆盖，保护新表面的输入状态。
- [x] 已跟踪源码加本轮修改的独立副本，在 Xvnc 会话中运行
  `go test -json -count=1 ./...`：3282 项测试／子测试通过，10 项既有跳过。
  GUI／widgets／widgets/ui race、相关 vet 及最终 GUI／UI 包回归通过。
  首次无 DISPLAY 运行因既有 TestTypography 无法打开显示失败，恢复独立会话后
  完整重跑通过；原工作区仍有未跟踪旧例程接口错误与旧 timer 断言，未改动。
- [x] Ubuntu 22.04.5 amd64，独立 Xvnc :86／xfwm4 4.16.1 合成会话：旧源码的
  窗口对照明确复现 A 残留、C 已选；修正后实际主窗口后端分别报告 OpenGL／Software，
  1x／2x 下选择 A/C/D、重开、悬停移出、Esc 与键盘确认全部通过。1x 另验证自定义行、
  一万项长列表及滚动后重新选择；浮窗沿同一后端偏好创建，未单独探测其 Painter 类型。
- [x] Windows 10 19045 amd64 与 macOS 15.7.7 arm64：Popover 相关包内回归通过
  SSH 原生运行，窗口例程均交叉编译通过；本轮未进行远端桌面操作。
  已恢复测试改写的既有 PNG，未修改用户桌面、平台代码或绘制后端。

## v0.5.0 正式发布（2026-11-01）

- [x] 用户已合入 main；正式候选为 14b394d94227cc0a9d5a9bc9a95e8a711330b333，
  同时匹配 GitHub main。准备阶段 DrawingArea 修复合入后提交为 5001f57；
  使用候选的干净 git archive，不携带未跟踪文件、go.work 或本地 replace。
- [x] Go 1.25.8、CGO_ENABLED=0、GOWORK=off、-trimpath；go mod verify 和
  tidy -diff 通过。冻结源码三目标 go build ./... 及同源 cmd/goui Demo 构建通过。
  Demo 版本 0.5.0／build 1，Windows 原生版本资源为 0.5.0.1。
- [x] 冻结源码三端原生 go test -json ./... -count=1：Linux 3275 通过／10 跳过、
  Windows 3314 通过／12 跳过、macOS 3148 通过／9 跳过，均为 0 失败；计数含
  命名子测试，跳过不算通过。Linux gui／ui／widgets／widgets/ui／Demo 的
  race 与相关 vet 通过。原工作区旧未跟踪用例问题保留，不修改用户文件或断言。
- [x] 正式 Demo 原生桌面验收：Ubuntu 22.04.5 amd64 独立 Xvnc／xfwm4 4.16.1
  合成会话、Windows 10 22H2 amd64 RDP、macOS 15.7.7 arm64 VNC；应用缩放 1x，
  Painter 偏好依次为 OpenGL、Direct2D、OpenGL。保留平台正常回退策略，最终程序
  未自行报告实际 Painter，偏好设置不作为后端独立确认；系统 DPI 未另行测量。
- [x] 三端按钮、菜单组切换、文本输入及撤销／重做、DropDown、Dialog 模态输入／
  确认、滚动、DrawingArea 立即重画、文件选择取消及窗口调整通过。Linux、Windows
  正常关闭退出 0；macOS 无 panic／崩溃，open -W 返回 0。未使用 DevServer 验收。
- [x] macOS Developer ID／Hardened Runtime／时间戳、公证 Accepted，submission ID
  为 0ebe2f6e-113c-4c60-b5c4-4710735ed4ff；已装订票据。最终 ZIP 新目录解压后
  plist 版本、codesign 严格检查、stapler validate、Gatekeeper
  accepted／Notarized Developer ID 及真实启动通过；原 ZIP 字节回传，未重打包。
- [x] annotated tag v0.5.0 已推送，peeled SHA 为上述候选；Draft 的五份附件名称、
  大小、GitHub digest、下载校验及逐字节原件比较均通过。2026-11-01 12:51:26 UTC
  正式发布并设为 Latest，公开下载再次校验及逐字节比较通过。
- [x] Go proxy 返回 v0.5.0 与上述完整 SHA；独立无 replace 消费模块引用正式版本，
  README 完整例程以 CGO_ENABLED=0 在 Linux amd64／Windows amd64／Darwin arm64
  编译通过。双语 README 仅更新正式 Demo 下载入口和启动文件名；发布特性与迁移
  仍集中于 [ReleaseV050](ReleaseV050.md)。收尾文档作为新提交，不移动已推送标签。
- [x] 发布地址：https://github.com/golang-gui/goui/releases/tag/v0.5.0 。正式附件
  BUILD-INFO.md／SHA256SUMS 记录最终摘要；本机日志、截图、产物及下载副本位于
  /tmp/goui-release-v0.5.0-3ac238pl，远端为各自 Temp 下 goui-release-v0.5.0 目录。
  已关闭自建 X11、专用 Windows 计划任务、Mac 新建 Terminal 标签及临时 GUI 连接，
  保留原有 SSH、用户应用与工作区；测试涉及独立目录内 PNG 和测试桌面剪贴板／焦点。
- [ ] 未覆盖真实触摸板／IME、混合 DPI、全部后端与外部 DnD 组合；不据本轮冒烟
  验收宣称通过。Linux arm64、原生 Wayland 等后续范围仍按 Roadmap 推进。

## v0.5.0 发布准备（2026-11-01）

- [x] 比较基线为 v0.4.0，当前工作分支为 pre-release/v0.5；开始准备时 GitHub
  main 为 b5d8421e9a9416694fc634fff5e8deea12b8d998，尚未包含本分支全部改动。
  已查询远端引用及 Release 列表，v0.5.0 标签和 Release 均不存在。
- [x] Demo 配置更新为 0.5.0／build 1；新增功能、修复、API 迁移和范围限制集中于
  [ReleaseV050](ReleaseV050.md)，不把历史切片验收或准备构建算作正式附件验收。
- [x] 中英文 README 仅更新入门例程：ui.Build 自动追踪 State.Get，组合函数返回
  ui.View 时使用 ui.Modify 设置公共修饰。保留既有下载链接，正式附件发布后再更新。
- [x] Go 1.25.8，go mod verify／tidy -diff 通过，无本地 replace。README 中英文
  完整例程与 Release Notes 的 API 片段均在 Linux amd64／Windows amd64／macOS
  arm64、CGO_ENABLED=0 下编译通过，文档本地链接及 diff 检查通过。
- [x] Ubuntu 22.04.5 amd64，独立 Xvnc :86／xfwm4 4.16.1 合成会话，已跟踪
  源码加本轮变更的隔离副本执行 go test -json ./... -count=1：3275 项测试／
  子测试通过、10 项已有手工／条件测试跳过、0 失败；UI／widgets/ui／Demo 的
  race 与相关 vet 通过。原生副作用限于本会话窗口、剪贴板及副本内生成的 PNG。
- [x] README 例程以普通 X11 输入点击三次，再按空格和 Enter，正确显示计数 5。
  Demo 预检使用 OpenGL 偏好、应用 1x；菜单组切换、Dialog 输入／确认与 Toast、
  滚动及 960×720 调宽通过，正常关闭退出码为 0。未把该预检算作正式附件验收。
- [x] 预检发现 Demo 绘图回调捕获旧版本：重新生成后仅计数变化、调整大小才更新。
  修正为绘制时 Peek 当前版本，提交 5d1bc55；新增无桌面回归在旧实现稳定失败，
  修正后通过。独立桌面中连续两次重画均立即改变像素，不依赖缩放或下次声明更新。
- [x] 同源 cmd/goui 在 CGO_ENABLED=0、GOWORK=off、-trimpath、-s -w 下生成
  三平台预备 Demo；ELF／PE32+ GUI／Mach-O 架构及 Windows 实际版本资源
  0.5.0.1、macOS plist 0.5.0／build 1 核对通过。修正 Demo 后已重新构建，
  本轮未执行远端运行、Developer ID 签名或公证。
- [x] 原工作区 go test ./... 仍因既有未跟踪旧例程的 Padding／分组／BuildContext
  接口错误和 ui/timer_native_test.go 计时断言失败；未迁移、删除或放宽旧断言，
  测试改写的三个既有未跟踪 PNG 已恢复。日志、截图及预备产物位于
  /tmp/goui-v0.5.0-prep-vtmjhvuh，PREPARATION-INFO.json 明确标记非正式产物。
- [x] 将准备提交合入 main，冻结正式候选 SHA；结果见上方正式发布记录。
- [x] 按 [发布流程](Release.md) 构建并验收三平台正式 Demo，完成 macOS 签名／公证、
  最终压缩包检查、BUILD-INFO 与 SHA256SUMS；不得用准备构建替代正式附件。
- [x] 推送标签、核对 Draft 附件后公开发布，再复核下载及 Go module 并更新链接。

## Integrated 关闭图标的像素定位（2026-11-01）

设计见 [DesignWindowChrome](DesignWindowChrome.md#gui-painted-mode)。

- [x] 独立诊断确认 Windows Direct2D 的 352 组斜线与原生调用逐像素一致；
  1x 下半像素位移会令 1 DIP、45° 斜线的最高覆盖率从约 91% 降至 67%。
  NanoVG 的 fringe 近似存在后端差异，不通过通用斜线取整或替换 SVG 处理。
- [x] 仅对齐 GUI 自绘关闭 X 的整体物理像素中心，保留大小、线宽、斜率、布局与命中。
- [x] 回归覆盖圆形／矩形按钮、奇偶／小数标题高度、分数位置及 1x／分数／2x 缩放；
  旧实现明确失败，Software 像素与独立面积预期验证已通过。
- [x] 已跟踪源码及本轮修改的独立副本在 Linux amd64／Go 1.25.8 下运行
  `go test -json -count=1 ./...`：3274 项测试／子测试通过，10 项既有跳过
  （平台人工窗口用例及 macOS 签名）；GUI race、定向 vet、Windows amd64 与
  macOS arm64 例程编译通过。原工作区仍有未跟踪旧例程接口错误及旧 timer 断言
  失败，未改动；全仓测试生成的既有 PNG 已恢复。
- [x] 独立 Xvnc :86／xfwm4 4.16.1 合成会话中，OpenGL 1x／1.25x／2x、
  Software 1x／2x，五种标题高度与亮暗模式共 50 次对照通过；关闭图标中心区域
  像素不变，Count 点击与关闭按钮正常。仅调整该独立会话的分辨率以容纳 2x 窗口。
- [x] Windows 10 19045 amd64／Direct2D 1x：包内回归原生运行通过，RDP 桌面
  中切换五种高度及亮暗模式后关闭图标像素一致；Count 点击与关闭正常。
  Windows OpenGL 在该 RDP 会话创建上下文失败（`can not choose useful pixel format`），
  未进入绘制、不计为通过；没有改动后端或用回落替代验收。macOS 原生按钮未修改。

## 遮罩覆盖 HeaderBar 时保持窗口按钮布局（2026-11-01）

设计见 [DesignGUIWindowChrome](DesignGUIWindowChrome.md#headerbar) 与
[DesignModal](DesignModal.md#4-popover-与-chrome)。

- [x] 旧实现使用输入命中决定标题栏高度；全窗口覆盖层令高度变为 0，圆形、矩形与
  原生按钮均回退到默认位置。回归用例在旧实现复现三种模式及普通／模态覆盖层。
- [x] HeaderBar 依据布局及祖先边界回答高度查询，覆盖关系仅影响输入命中。
  保留真实高度变化、隐藏、移除、分段标题栏、父级裁剪及信号连接顺序的行为；
  不缓存旧高度，不修改 Dialog、ModalScope、平台后端或公共 API。
- [x] GUI／widgets／widgets/ui 包测试、定向 race／vet 及已跟踪源码隔离副本的
  `go test -count=1 ./...` 通过。更新 Dialog／Toast 例程为 64 DIP 标题栏，自动断言
  遮罩显示与关闭时的按钮几何；Native 降级时明确跳过专属几何检查，其余断言保留。
- [x] Ubuntu 22.04.5 amd64，独立 Xvnc :86／xfwm4 4.16.1 合成会话：
  OpenGL 1x／2x、Software 1x 自动交互通过；真实鼠标打开、关闭遮罩，窗口按钮
  保持居中，后台标题栏拖动不生效，关闭后正常退出。关闭本会话合成器后另验证
  Native 降级：明确跳过专属几何检查，Dialog／Toast 其余自动交互通过。
- [x] 远端 Windows 10 19045 amd64／Direct2D 1x 与 macOS 15.7.7 arm64／OpenGL
  1x：包内回归、窗口例程构建及自动交互通过；真实鼠标打开、重建、关闭 Dialog，
  截图对照按钮位置不变。验收使用普通输入路径，不依赖 DevServer。
- [x] 原工作区 `go test ./...` 仍受既有未跟踪旧例程的 Padding／分组／BuildContext
  接口错误及 `ui/timer_native_test.go` 计时断言阻断；未修改这些文件或放宽旧断言。
  全仓测试改写的三个既有未跟踪 PNG 已恢复。

## Linux D-Bus 与 Portal 文件选择（2026-11-01）

- [x] 选定 godbus；独立设计见 [DesignDBus](DesignDBus.md)，记录 GIO／libdbus
  比较、客户端体积与内存观测、线程／资源边界、未来用途及 Wayland 的适用范围。
- [x] 设计阶段仅写入文档；实现阶段增加 godbus v5.2.4，Settings 与 XIM 均未修改。
- [x] FileChooser 请求、响应、取消、能力与 helper 降级设计见
  [DesignFileDialog](DesignFileDialog.md#linux-portal-改造设计2026-11-01)。
- [x] 文档本地链接与 git diff --check 通过，运行时验证结果单独记录如下。
- [x] 实现 Portal 文件／目录／保存选择，按需连接、调用前响应订阅、迟到句柄取消、
  服务退出／断线、能力探测与 helper 降级；复用现有 GUI 模态与 FileAccess 契约。
- [x] 独立 session bus 假服务验证参数、原始消息中的过滤器签名、快速响应、并发
  路由、取消、关闭、服务退出、断线、恢复与拒绝／不确定超时不降级；定向 race／vet 通过。
- [x] Ubuntu 22.04.5 amd64，独立 Xvnc :88／xfwm4 4.16.1，Portal 1.14.4 +
  GTK 后端 1.14.0，Native／OpenGL 1x：真实 transient/modal 属性、点击 A 回到
  选择器且 B 可激活、输入丢弃与无补执行、文件／目录／保存、空格与百分号文件名、
  无 owner、owner 销毁及回调一次／退出通过。保存目标未被创建。
- [x] 同环境另验证真实 Text／All files 过滤器切换与 Ctrl 多选，两个返回的
  FileAccess 路径正确并关闭；Software 1x 验证 Portal 无 owner 的双窗口交互、
  打开期间退出关闭选择器；不可达总线验证 zenity 降级、取消及输入恢复。独立会话已清理。
- [x] 已跟踪源码加本轮新增文件的隔离副本全仓测试通过；原工作区仍受既有未跟踪旧
  例程接口／ui 计时断言阻断，测试改写的既有 PNG 已恢复，不弱化旧断言。
- [x] CGO_ENABLED=0 的本机例程、Windows amd64／macOS arm64 例程与 Linux arm64
  Portal 测试目标编译通过。完整 Linux arm64 构建仍因既有 libc 的 SYS_PIPE／SYS_POLL
  未定义失败，本轮不修改其绑定；未执行远端桌面或 KDE 后端验收。

## 窗口最小尺寸显式声明（2026-11-01）

设计见 [DesignLayout §5](DesignLayout.md#5-窗口最小尺寸只来自显式声明)。

- [x] 移除 GUI 首帧将根无界测量结果转为原生最小尺寸的行为及其私有状态。
  窗口 `SetMinSize` 仅转发显式声明；零值清除应用限制，Widget 约束仍只参与布局。
  UI 延用已有声明合并、去重与移除后清零的机制，不改平台后端及绘制行为。
- [x] 新回归在旧实现复现：默认内容及 Widget.MinSize 均隐式设置 1600×900；
  首帧前显式清零也会恢复该限制。调整原自动推导断言以符合新契约，保留非桌面、
  显式值、装饰／缩放／状态、换行和快照覆盖；不引入第二套测量结果。
- [x] GUI、widgets、Demo 包内回归通过；UI 定向声明回归、定向 race／vet 通过。
  已跟踪源码加新窗口例程的隔离副本 `go test -count=1 ./...` 通过。
  Windows amd64／macOS arm64 新例程交叉编译通过，本轮未执行远端。
- [x] Ubuntu 22.04.5 amd64、独立 Xvnc :86／xfwm4 4.16.1，600×1213、1x：
  OpenGL 与 Software 分别验证未声明、显式 320×240、首帧前设置 820×600 再清零
  三种模式。默认与清零可最大化到 600×1213；设置 Widget.MinSize 1400×900
  不添加原生最小尺寸；清除窗口限制后可缩至 280×220，再设置后恢复 320×240。
  F7 快照及根客户区断言、换行、恢复与正常退出通过。旧代码 overlay 同一例程
  复现测量生成超屏最小宽度、最大化被拒绝；修正后通过，独立会话已清理。
- [x] 原工作区 `go test ./...` 仍因既有未跟踪旧例程使用 Padding／BuildContext／
  分组接口及未跟踪 `ui/timer_native_test.go` 计时断言失败；未删除文件或放宽断言，
  测试改写的既有未跟踪 PNG 已恢复。隔离副本全仓通过。

Demo 自身的显式 820×600 最小尺寸本轮保持不变。

## 文件对话框窗口模态与事件循环（2026-11-01）

设计见 [DesignFileAccess](DesignFileAccess.md#文件对话框的所属窗口与模态2026-11-01)。

- [x] GUI 与 ModalScope 共享私有 modalState、输入许可及重置；整窗限制不修改 Enabled。
  GUI 投递启动，完成时先解除限制再回调；owner 销毁后清理迟到 FileAccess。
- [x] UI 三个操作显式传 windowID；空 ID 独立显示，缺失 ID 报错；返回调度受理错误。
  Demo 文件入口传主窗口 ID。
- [x] Linux helper 异步等待、attach/modal 与取消；Windows owner/原生 Close；
  macOS 异步 sheet/modeless panel 及 cancel，均沿原有绑定组织实现。
- [x] ModalScope 共存、焦点恢复、快捷键/IME/文本提交、重复请求、owner 失效、
  UI owner 解析与停止后的受理错误逻辑测试通过。退出时未交付及迟到访问资源
  会在所属 GUI 线程释放，成功交给调用方的资源不被框架提前关闭。
- [x] Ubuntu 22.04.5 amd64，独立 Xvnc :95／xfwm4，zenity 3.42.1，Native：
  OpenGL 1x 验证 file/folder/save 取消、owner 输入丢弃与无补执行、其他窗口 F5、
  持续 tick、独立选择器、owner 销毁关闭 helper；Software 1x 另验证成功选择与
  FileAccess 关闭、保存只返回目标而不创建文件、退出关闭独立 helper。
  最终构建又验证 owner 销毁、回调与其他窗口输入。helper 未设置 WM_TRANSIENT_FOR，
  不把 attach 提交等同于原生父子关系已生效。独立会话已清理。
- [x] 定向 GUI/UI/ModalScope 回归、过滤器快照、未交付资源在退出时释放、race／vet
  通过。已跟踪源码加本轮新例程的隔离副本全仓非缓存测试通过。
  Windows amd64／macOS arm64 的 GUI、UI、原生后端、SDK 及新例程编译通过。
- [x] 原工作区 go test ./... 仍因未跟踪旧例程的 Padding／分组／BuildContext
  接口及 ui/timer_native_test.go 计时断言失败；没有删除或放宽旧断言。
  本次签名变更涉及的两个未跟踪例程只补充窗口 ID；测试改写的既有 PNG 已恢复。
- [x] 远端 macOS 15.7.7 arm64、Go 1.24.9：独立源码副本的 GUI/UI 模态与
  文件对话框定向测试、Cocoa/AppKit 包检查及 go test -count=1 ./... 通过。
  校验哈希的窗口例程成功启动，但桌面停在 Apple 用户锁屏，未做交互验收；
  本次测试进程已停止，用户决定自行进行桌面验证。
- [x] 用户反馈 macOS／Windows 行为正确；Linux 不再积压输入，但仍可激活 owner。
  Linux 原生所属关系按上方 Portal 设计继续推进，不将内容输入隔离等同于完整模态体验。

## 三平台原生输入诊断例程（2026-10-31）

设计与原生记录边界见 [DesignInputTrace](DesignInputTrace.md)。

- [x] 新增 `tests/window/platform/input_trace`：同一 TreeView／TableView 场景、
  临时文件或排他指定路径、分段标记、派发后状态及原生／GOUI 时间序列。
  不修改输入转换或事件循环，所需 API 仅扩展既有 WinAPI、Xlib、GLX 和 AppKit 绑定。
- [x] 日志逻辑测试、定向 race／vet、Windows x64／macOS arm64 目标编译通过；
  已跟踪源码加本轮新增文件的隔离副本在独立 X11 会话中
  `go test -count=1 ./...` 通过。
- [x] Ubuntu 22.04.5 amd64、独立 Xvnc :86／xfwm4，OpenGL 1x／2x：
  原生键／按钮记录、GOUI 双轴滚轮、树焦点保持、左右键展开折叠、F7 状态、
  F8 复位及正常关闭通过；3／4 个滚轮步进分别得到 57／76 DIP 偏移。
  2x 验证还确认在非零绘制尺寸后安装并发布就绪状态。输入由 XTEST 产生，
  不代表物理触摸板、手势或 VNC 客户端验收。
- [x] 远端 Windows 10 19045 amd64，SSH Session 0：日志与 SDK 结构体 ABI 测试
  通过；原生 queue 滚轮／HSCROLL／未知消息、sent-window 回调、按键转换为
  GOUI KeyEvent 并展开／折叠树、卸载与进程退出码 0 通过。Windows 核对了上传
  EXE 的 SHA-256；该会话没有实际绘制，滚轮控件命中未验收。
  macOS 15.7.7 arm64 经 remote-shell 验证 NSEvent local monitor
  安装、Objective-C block 回调、原事件返回和移除／释放通过，未作桌面手势验收。
- [x] 使用方回传 Linux/X11、OpenGL 1x 的远程触控日志：纵向为 Button4／5，
  转为 WheelEvent 后命中表格；横向原生为 keycode 83／85，当前会话映射为
  KP_Left／KP_Right，分别 24／26 次按下，随后正常触发持焦点树的键盘导航。
  未出现 Button6／7 或横向 WheelEvent。使用方另反馈 Windows 其他应用也出现
  横向触控控制文本光标；现有证据支持继续排查上游输入转换，未确定具体驱动或
  远程链路责任方，未增加 GUI 输入补偿。
- [ ] 真实 Windows／macOS 桌面及三平台触摸板、鼠标、VNC／RDP 的消息差异
  待硬件日志反馈；不以无桌面的零边界状态证明滚轮命中。
- [ ] 额外 Linux arm64 编译检查受既有 `libc/syscall_linux.go` 中
  `syscall.SYS_PIPE`／`SYS_POLL` 未定义阻塞；本轮未修改 libc 或扩大 ARM 适配范围。
- [x] 原工作区 `go test ./...` 仍受既有未跟踪旧例程的 Padding／BuildContext／
  分组接口编译失败和未跟踪 `ui/timer_native_test.go` 计时断言影响；隔离副本通过。
  未修改这些文件或放宽测试，测试改写的既有未跟踪 PNG 已恢复。

## ScrollView 缩放与重测几何一致性（2026-10-31）

设计见 [DesignScrollLayout](DesignScrollLayout.md)。

- [x] 旧实现复现：独立 X11 拖动 Demo 窗口后滚动，内容宽度变化 8 DIP；包内
  竖／横向重测回归和虚拟范围回归均在旧实现失败。
- [x] 测量仅返回期望尺寸；Arrange 发布实际内容范围，保留虚拟内容延迟测量和可见请求。
  不修改 Demo Padding、Root、UI 或公共接口。
- [x] 包内滚动／外框／文本缩放回归、GUI／UI／widgets／Demo 通过，定向 race 和 vet
  通过；仅已跟踪源码加本轮修改的隔离副本在 DISPLAY=:85 下全仓非缓存测试通过。
  Windows amd64／macOS arm64 的 GUI／UI／widgets／窗口例程目标编译通过，未执行远端。
- [x] Ubuntu 22.04.5 amd64、独立 Xvnc :85／xfwm4 4.16.1，Integrated，OpenGL 1x／
  2x、Software 1x：缩放、F5 测量、F6 几何检查和滚轮通过；OpenGL 两组还检查亮暗，
  1x 另验证长短内容切换不保留多余占位。旧实现对照同一窗口例程，F5 在滚动范围
  不一致处报错，修正后通过。
  例程固定 110 DIP 面板补齐 MaxHeight，保留原有 110 DIP 断言；之前仅 MinHeight
  不能约束内容驱动测量后的高度，没有通过放宽断言掩盖失败。
- [x] Demo 实际拖动边框后滚动，内容宽度前后均为 1188 DIP（视口外框 1196，扣条 8），
  子项宽度也不变，仅 Y 偏移由 0 变为 -19；临时观察代码及截图留在仓库外。
- [x] 原工作区 `DISPLAY=:85 go test ./...` 仍因既有未跟踪例程使用旧 Padding／
  BuildContext／分组接口及未跟踪 ui/timer_native_test.go 的计时断言失败；已跟踪源码
  副本通过，未迁移这些文件或修改断言。工作区测试改写的未跟踪 PNG 已恢复。

## Demo v0.4 后能力更新（2026-10-31）

设计见 [DesignDemo](DesignDemo.md)。

- [x] 功能对象、状态归属与局部更新；保留模型、历史和跨窗口协调。
  页面持有 State／模型，宿主只管理共享资源、导航与窗口集合；独立 View 构建无业务副作用。
  Demo 包内和 race 通过，既有语言／Logo／列宽／标签归属测试按新对象路径保留。
- [x] 第一阶段 Ubuntu 22.04.5 amd64、独立 Xvnc :85／xfwm4 4.16.1，OpenGL 1x：
  导航、滚动条拖至 100、切页后保留；文本选区、粘贴、撤销／重做、F5 及切页后
  内容／历史保留，通过独立会话剪贴板回读断言。初次继承的 fcitx 环境未提交模拟
  ASCII 输入；隔离为 XMODIFIERS=@im=none、GTK_IM_MODULE=simple 后原生键入和
  回读通过。这是测试会话配置修正，不代表中文输入法验收或平台输入修复。
- [x] Label、Dialog／Toast／Modal、DrawingArea、数据视图、四边 Padding 与 Show
  激活已有窗口展示；普通 Box 直接绘制卡片，标签窗口使用 ComposeView 完成钩子。
  新文案八语言齐全，格式化句子样式有解析断言；既有语言、Logo、列宽与历史回归保留。
- [x] 独立 Xvnc :85，OpenGL 1x：Label 格式、复制为纯文字、输入绑定预览、中英／
  亮暗／主题色、Tree 激活、Table 列显隐与扩展通过；Dialog 阻挡侧栏和 F5，Tab 保持
  模态范围；标签跨窗移交保留输入，关闭确认归属目标窗；Show 激活辅助窗有原生断言。
- [x] 独立 Xvnc :86（3000×2000）、xfwm4，Software 1x／OpenGL 2x：实际 Integrated
  窗口的 Dialog 与亮暗绘制通过；Software 检查 Toast 替换后重新计时及最终消失。
  两后端像素断言：重新生成改变内容，帧模式持续变化，停止后间隔采样完全相同。
  OpenGL 2x 实际拖出标签创建新窗口并正常关闭，无 panic。:85 合成关闭时回退 Native，
  :86 具备合成能力；2x 是应用倍率覆盖，不是混合 DPI。
- [x] Demo 包内／race／vet 通过；仅已跟踪源码加本轮修改的独立副本在 DISPLAY=:85 下
  `go test ./... -count=1` 通过。Windows amd64／macOS arm64、CGO_ENABLED=0 的 Demo
  包及测试目标编译通过，未执行远端桌面。原工作区全仓命令因未跟踪旧例程的 Padding／
  BuildContext／分组旧 API 编译失败，未跟踪 ui/timer_native_test.go 也报告计时断言失败；
  均保留，既有测试改写的未跟踪 PNG 已备份恢复。减少更新范围不作为帧率提升结论。
- [x] 按功能对象与局部更新、新能力展示两阶段提交；不修改平台／GUI／UI 内核。

## Image 帧内更新与 DrawingArea 复用（2026-10-31）

设计见 [DesignImage](DesignImage.md)／[DesignDrawingArea](DesignDrawingArea.md)。

- [x] 三后端按图片与帧代次限制 Update：首次 DrawImage 前允许，之后到 End 禁止。
- [x] 第一阶段包内像素／生命周期及 Software／OpenGL race；旧实现 overlay 运行
  TestImageUpdateBeforeDraw 在合法更新处 panic，修正后通过。
- [x] 独立 Xvnc :85／xfwm4 4.16.1、Ubuntu 22.04.5 amd64：Software／OpenGL ×
  1x／2x；Windows 10 19045 amd64：Software／Direct2D × 1x／2x；macOS 15.7.7
  arm64：Software／OpenGL × 1x／2x，image_update 自动断言全部通过。
  各组含 1／1.5／2x 离屏预乘像素、clip／Transform、源快照、其他图片更新、
  连续帧与普通／离屏帧切换。Windows Direct2D WARP 全包原生测试通过。
- [x] 真实输入与截图：Linux OpenGL 1x、Windows Direct2D 1x、macOS OpenGL 2x，
  点击后左侧由蓝变红、右侧保持绿色，正常 Escape 退出。
- [ ] Windows OpenGL：RDP Session 1 创建 context 返回 can not choose useful pixel format；
  未执行绘图验收，其他平台 OpenGL 已验证，不以编译代替此项。
- [x] 第一阶段隔离源码副本 DISPLAY=:85 下 go test ./... 通过；原工作区同命令因
  未跟踪旧例程的 Padding／BuildContext 等旧接口失败，保留文件，恢复测试改写 PNG。
- [x] DrawingArea 同物理尺寸复用 Image.Update，尺寸变化才重建；失败保留软件结果重试。
  更新失败不绘制可能不完整的 native 像素，保留资源用于下一次更新；没有退休队列。
  包内验证创建／更新次数、资源身份、DIP／比例变化但物理尺寸相同的复用、失败与回调销毁。
  真实 Software RenderWidget 在 1／1.5／2x 下验证复用后的预乘像素、clip／Transform。
- [x] 第二阶段 DrawingArea 原生自动验收：本机 Software／OpenGL × 1／1.5／2x，
  Windows Software／Direct2D × 1／2x，macOS Software／OpenGL × 1／2x 全通过。
  普通重绘、声明重建、显式生成、否决／恢复尺寸、主题、逐帧生成与停止均有断言。
- [x] 真实指针检查 Linux OpenGL 2x 暗色、Windows Direct2D 1x、macOS OpenGL 1x：
  Paint／Rebuild 后 draws=1、observed=1；Regenerate 后 draws=2、observed=2，
  图片绿色竖条更新，透明圆角／挖孔、叠色和周围 UI 正确；正常关闭并删除临时计划任务。
- [x] 第二阶段隔离副本 `DISPLAY=:85 go test ./... -count=1` 与 gui／ui 全包 race 通过。
  Windows amd64／macOS arm64 `CGO_ENABLED=0 go test -exec=true ./...` 编译全部包／测试通过，
  交叉编译未执行目标测试；上述窗口程序是另外在原生会话执行的验收。
- [x] 两阶段分别提交 Image 契约和 DrawingArea 复用；不修改既有未跟踪文件。
  本轮只验证资源复用和功能，不据此宣称具体帧率或耗时提升。

## CheckButton 独立开关例程修正（2026-10-31）

- [x] 按 [ButtonGroup 设计](DesignButtonGroup.md) 给 Toggle 显式设置 `Group(nil)`，
  保持 Mode A/B 的自动互斥组；操作说明和 Check/F6 同步检查独立分组。
- [x] 独立 Xvnc :88／Xfwm4、Software 1x：Toggle 开／关、Rebuild、Mode B 和
  Reset 的六次断言通过，保留控件身份，关闭输出 DESTROY PASS。
- [x] 已跟踪源码加本轮修改的隔离副本执行 `go test ./... -count=1`：3205 项测试／
  子测试通过、10 项条件跳过、0 失败；macOS arm64、CGO_ENABLED=0 例程编译通过。
- [ ] 本轮 macOS 原生复验：SSH Connection refused、VNC CONNECT_FAILED，未执行。
  前一轮相同 `Group(nil)` 修改的临时副本已通过，不计为本轮重新验收。

## DrawingArea 软件绘图区域（2026-10-30）

设计见 [DesignDrawingArea](DesignDrawingArea.md)。样式不接入软件回退。

- [x] GUI 绘制函数、重绘查询、软件缓存、生命周期与包内测试。
  gui 全包与 DrawingArea／Painter 定向 race 通过；真实窗口验收随最后阶段完成。
- [x] UI 稳定回调代理、查询连接管理与协调回归。
  ui／gui 包内通过，ui DrawingArea race 通过；覆盖最新闭包、连接不累加、卸载与移交。
- [x] 独立窗口 tests/window/ui/drawing_area：普通 Paint、声明重建、显式内容变化、
  否决尺寸变化、恢复默认、主题、每次绘制、帧驱动及停止均有断言。
- [x] Ubuntu 22.04.5 amd64、Xvnc :85、xfwm4 4.16.1（合成关闭，Chrome 回退 Native）：
  Software／OpenGL × 1x／1.5x／2x 六组 -auto 全通过，2x 初始暗色且各组切换主题。
  绘图回调实际 Image 类型均为 software.imageResource，目标分别为 Software／OpenGL。
- [x] 真实 X11 指针／键盘：OpenGL 1x 的 Paint／Rebuild 计数不变，Veto＋Wider
  仍保留原尺寸图，Default 后补画当前尺寸并使用最新闭包；F6 输出边界和计数。
  OpenGL 2x 暗色图像检查，圆角／透明挖孔与局部绘制正确。
- [x] 已跟踪源码加本轮文件的隔离副本，在 DISPLAY=:85 下 go test ./... 通过；
  gui／ui 全包 race 通过。像素测试覆盖预乘、clip／Transform、1x／1.5x／2x、
  小数尺寸补齐以及否决后原尺寸保留；生命周期含回调销毁／替换、上传重试和重入。
- [x] Windows amd64／macOS arm64、CGO_ENABLED=0：go build ./... 与 gui／ui
  go test -c 均通过。本轮未执行远端原生桌面，不视为桌面验收通过。

原工作区 `go test ./...`（无 DISPLAY）失败：未跟踪旧例程存在 Padding、分组等
旧接口，既有 platform/typography/test.TestTypography 需要显示连接。未迁移这些
文件或弱化断言；该 Typography 测试在隔离 X11 环境通过。测试产物留在仓库外，
原工作区既有测试会改写的未跟踪 PNG 在运行前备份、运行后恢复。
设计不承诺软件绘制的帧率；每帧模式只验证用户可以显式驱动及停止。


## ButtonGroup 与局部分组简化（2026-10-30）

设计见 [DesignButtonGroup](DesignButtonGroup.md)，覆盖旧 MenuButtonGroup／CheckButton
声明设计中组名与显式重复 Group 的用法；历史验收记录保留。

- [x] CheckButtonGroup 自动作用域、显式对象／nil、通用按类型祖先查询及相关迁移。
  ui／widgets/ui／widgets 包内测试与 ui／widgets/ui race 通过；覆盖最近兼容对象、
  无布局包装、嵌套组、失效上下文、显式对象／独立、重建及移交后的默认关系。
- [x] MenuButtonGroup 改为局部容器、自动成员、组内树顺序及 UI／用例迁移。
- [x] ButtonGroup 连排几何、公共按钮绘制辅助、UI、Basic／Modern 和像素／逻辑测试。
- [x] demo 增加“撤销／重做／文件”连排；独立窗口用例 button_groups 与 menu_group
  使用实际容器，覆盖自动互斥、显式对象／nil、嵌套组、布局、隐藏与重排、键盘激活。
- [x] 本机 Ubuntu 22.04.5 amd64、Xvnc :85、xfwm4 4.16.1（关闭合成，装饰回退
  Native）验证。两个窗口用例 × Software／OpenGL × 1x／2x × Basic／Modern，
  共 16 组 -auto 全通过；菜单用例输出实际 imageResource 类型及 PixelScale。
  菜单例程去掉额外 HBox 后，又通过 Software 1x／OpenGL 2x 自动断言。
- [x] 真实 X11 指针／键盘验证：Software 1x 的点击计数、Tab 完整焦点框、Space
  激活、Check B 选择、File→Edit 悬停切换与 Esc 关闭；OpenGL 2x 暗色截图
  确认横竖连排及选中外观。Demo OpenGL 1x 的连排点击、状态反馈及菜单验证通过。
- [x] Software 1x／2x 像素回归：直线采样精确检查 1 DIP 接缝、外角透明、内角
  无洞、完整焦点边，以及按钮式 CheckButton 的预乘半透明色；布局／隐藏／重排
  与语义子树有独立断言。Basic／Modern 沿用子按钮自己的样式与部件。
- [x] 隔离源码副本（已跟踪源码加本轮新文件）在 DISPLAY=:85 下 `go test ./...`
  通过；gui／ui／widgets／widgets/ui 的 `go test -race` 通过。
- [x] Windows amd64／macOS arm64、CGO_ENABLED=0：`go build ./...`，以及 gui／ui／
  widgets／widgets/ui 的 `go test -c` 均通过。这只证明编译，不算原生桌面验收。
- [ ] Windows Direct2D／OpenGL 与 macOS 的真实按钮外观和输入待验收，本轮按要求
  仅在本机独立会话操作，未执行远端。

验证限制：直接对原工作区运行 `go test ./...` 受未跟踪旧例程的 Padding 接口
不匹配影响；未擅自迁移这些文件，临时 example/temp 也保留原始内容（包含旧分组
签名）。无 DISPLAY 时既有 platform/typography/test.TestTypography 报 can not open display，独立 X11 下通过；该测试生成图片只落在隔离副本。原工作区的既有
Software 测试会改写其未跟踪 output.png，本轮未将该产物纳入提交。
本机验证不等于所有系统与装饰模式均已验收，具体命令和日志保存在仓库外临时目录。

## 任意 View 的显式修饰（2026-10-30）

设计见 [DesignViewModifiers](DesignViewModifiers.md)。

- [x] Modify／ModifiedView、最终属性合并与基础回归。
- [x] 属性绑定、事件连接、释放与跨 Root 移交回归。
- [x] 独立窗口例程、全仓／race／vet、目标编译与独立 X11 验收；分阶段提交。
  - 干净源码副本 3173 项通过、10 项已有跳过、0 失败；相关 race/vet 通过。
  - 独立 Xvnc/Xfwm4，Software/OpenGL 1x/2x 四组 -auto 和 OpenGL 1x 外部鼠标/键盘
    操作通过；禁用修饰触发失焦回调销毁窗口时安全退出，不用 DevServer。
  - 初次窗口验收因例程误把 TextInput 内置编辑控制器算作重复而失败；按控件类型明确
    校验新增控制器及内置控制器，并区分内置编辑菜单优先消费后，所有计数断言通过。
  - Windows amd64/macOS arm64 交叉编译通过，未做原生运行验收。Linux arm64 编译仍被
    libc 的 SYS_PIPE/SYS_POLL 阻断；修改前 60e1b54 重现，未越界修改平台代码。
  - 完整命令、范围及限制见 [验收记录](DesignViewModifiers.md#验证记录2026-10-30)。

## Win32／Cocoa 测试文件整理（2026-10-30）

组织见 [Testing](Testing.md#win32-与-cocoa-包内测试组织)。本轮包含两个目录中原有的
10 个未跟踪测试文件，不修改其他目录的未跟踪文件或生产代码。

- [x] Win32：10 个文件合为 7 个，拖放 source／target 归入 dragdrop，IME factory／
  text 归入 ime，cursor_shapes 改名为 cursor。Cocoa 保留 7 个独立主题，只把
  ime_factory／popup 改名为 ime／window。统一中文说明与 import，辅助函数就近放置。
- [x] Windows 28 个 Test、macOS 15 个 Test 完整保留；包括辅助函数的 29／15 个
  函数 AST 去掉注释后完全一致，无名称归一化、断言修改或生产接口补偿。
  保留全部原生线程锁定、资源释放和已有运行条件。
- [x] 整理前后 Windows amd64／macOS arm64 测试目标 `CGO_ENABLED=0 go test -c`
  均编译通过；原始文件与未合并基线已保存在仓库外。
- [x] Windows 10 22H2 build 19045 / amd64 / SSH Session 0：上传前后核对 SHA256，
  使用远端 Go 1.23.7 的 test2json 执行本机 Go 1.25.8 构建的测试二进制。
  原始基线和整理后均为 56 项测试／子测试通过，无失败或跳过，完整路径与逐项
  结果一致；`-test.shuffle=20261030 -test.count=3` 另有 168 项通过。
  包含隐藏 HWND 的类图标生命周期原生调用，但没有窗口展示或交互拖放验收，
  不能将 Session 0 结果当成交互桌面通过；本轮不涉及 Painter／缩放视觉检查。
- [x] Cocoa 目标 `go vet` 通过。Win32 的 `go vet` 仍失败：整理前后均有 40 条
  生产代码 unsafe.Pointer 告警，路径、行号及内容完全相同；另有 2 条测试中原生
  ABI 指针转换告警，仅因合并改变了文件／行号。未新增告警，也未关闭检查或
  顺带修改已验证的生产 FFI。完整前后日志保留，不能把该 vet 结果记为通过。
- [x] 干净源码副本包含受版本管理源码及本轮全部 Win32／Cocoa 测试，独立 Linux
  amd64 / Ubuntu 22.04.5 / Xvnc :85 + Xfwm4：
  `DISPLAY=:85 XMODIFIERS=@im=none GOUI_PLAT_PAINTER=software GOWORK=off
  go test -mod=readonly -json ./...`，3164 项测试／子测试通过、10 项既有跳过。
  该 Linux 结果不包含 Windows／macOS 目标测试的原生执行。
- [x] 实际工作区全仓编译检查仍被其他目录未跟踪旧例程的 Padding／BuildContext
  旧接口阻塞，日志保留；119 个范围外未跟踪文件的内容哈希保持一致。
  所有生产代码保持不变，没有通过删除断言或扩大 skip 使验证通过。
- [ ] macOS SSH（47.97.0.76:2202）返回 Connection refused，本轮原生运行未执行，
  不把交叉编译记为原生通过。

临时源码、原始文件、AST 对比与验证日志位于 `/tmp/goui-native-tests-cl0sqqkj`。
本轮独立 Xvnc／Xfwm4 及测试进程完成后清理，保留原有远端连接及用户显示会话。

## X11 测试文件整理（2026-10-30）

组织与保留的历史桌面项见 [Testing](Testing.md#x11-包内测试组织)。
本轮包含 x11 目录原有 8 个未跟踪测试文件，不修改其他目录的未跟踪文件。

- [x] 15 个测试文件集中为 window／input／ime／cursor／clipboard／dragdrop／dialog／
  settings 8 个主题；辅助代码就近放置，统一中文说明与 import 分组。
- [x] 49 个 Test、1 个 Fuzz 的名称完整保留；53 个函数（包含辅助函数）的 AST
  去除注释后完全一致，仅允许原有三处 onDragMessageError → onXError 的更名。
  Fuzz 种子、输入、断言和 skip 条件均未改变，不修改生产代码。
- [x] 修正旧拖放测试的过时回调名。原始工作区编译失败日志保留；另建只修正该
  三处调用、未合并文件的基线，供运行结果对照。
- [x] 实际工作区无 DISPLAY 的 x11 包测试：83 项测试／子测试通过，2 项历史桌面
  测试跳过；修正后的未合并基线具有相同结果。
- [x] Linux amd64 / Ubuntu 22.04.5 / 独立 Xvnc :85 + Xfwm4：实际工作区的
  `DISPLAY=:85 XMODIFIERS=@im=none go test -mod=readonly -json
  ./platform/linux/x11 -count=1` 全部 85 项通过、无跳过；修正后的未合并基线也为
  85 项通过。两种环境的完整测试路径与逐项 pass／skip 结果前后一致，不只比较数量。
  原生窗口身份与主题生命周期两项实际执行；这些是原生属性／光标测试，不涉及 Painter。
- [x] 无桌面 `go test -mod=readonly -race ./platform/linux/x11 -count=1` 通过；
  独立 X11 下 `-race -shuffle=20261030 -count=3` 通过，检查重排后全局登记表隔离。
  相关 `go vet` 通过。仓库外副本 `-fuzz '^FuzzParseCursorSettings$'
  -fuzztime=3s -parallel=2` 通过，执行 85111 次，未产生失败语料。
- [x] 受版本管理源码 + 本轮全部 x11 测试的干净副本：
  `DISPLAY=:85 XMODIFIERS=@im=none GOUI_PLAT_PAINTER=software GOWORK=off
  go test -mod=readonly -json ./...`，3164 项测试／子测试通过、10 项既有跳过，
  无失败。原有窗口／剪贴板测试副作用限制在独立显示会话与仓库外副本。
- [x] 实际工作区全仓编译检查 `env -u DISPLAY go test -mod=readonly -run '^$'
  ./...` 仍失败：其他目录未跟踪旧例程使用旧的 Padding／BuildContext 接口，
  包括 example/integrated、example/gui_window_chrome、example/filemanager、
  tests/window/gui/window_position 等。本轮未修改这些文件；129 个范围外未跟踪
  文件的内容哈希保持一致，未通过忽略失败、改断言或修改生产接口来掩盖问题。
- [x] 所有生产代码保持不变；两项历史桌面测试仍待后续按 Testing 约定迁移。
  本轮仅 Linux 测试组织整理，Windows／macOS 验证不适用。

临时源码、基线、AST 对比及日志位于 `/tmp/goui-x11-tests-1v8jxj41`。
验证完成后停止本轮 Xvnc／Xfwm4 会话，保留用户原有显示会话。

## Window.Show 唤起已有窗口（2026-10-30）

契约见 [DesignWindowManagement](DesignWindowManagement.md#show-and-foreground-activation)。
沿用 Show，不增加 Present／Activate／Raise；显式状态变化继续使用 RequestState。

- [x] 三平台原生 Show 统一显示、取消最小化和请求前台激活；保留最大化／全屏与
  编辑状态，不伪造 Focus／State。Linux Popup／显式状态请求独立映射，不请求激活。
- [x] 原生同步回调和 GUI Show 增加销毁防护；X11 用户时间在 XIM／拖放过滤前记录。
- [x] 包内回归覆盖 EWMH 消息、原生输入时间／合成事件／回绕，以及 GUI 重复请求、
  错误传递、逻辑焦点和观察信号边界、同步激活回调销毁后的安全退出。
- [x] 干净源码副本 `DISPLAY=:85 XMODIFIERS=@im=none GOUI_PLAT_PAINTER=software
  GOWORK=off go test -mod=readonly -json ./...`：3106 项测试／子测试通过、10 项既有
  opt-in／人工／签名测试跳过，无失败。`go test -mod=readonly -race
  ./gui ./ui ./platform/linux/x11 -count=1` 与相关 `go vet` 通过。
- [x] `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -mod=readonly ./...`、
  `GOOS=darwin GOARCH=arm64` 全仓构建及两目标窗口例程编译通过。
- [x] Linux amd64 / Ubuntu 22.04.5 / 独立 Xvnc :85 + Xfwm4 合成桌面：
  Software 1x Native、Software 2x None、OpenGL 2x Integrated 自动断言通过；前后两组
  另含全屏保留。覆盖隐藏、普通／最大化最小化恢复、重复前置激活、逻辑焦点和
  选区保留、Popup 不抢焦点、销毁错误。OpenGL 1x Integrated 真实鼠标点击／键盘
  输入 NativeShow123、选择前三字节、切出后再 Show，文字／选区保留且 Target
  成为实际活动窗口；Popup 显示时活动窗口仍为 Target，截图及原生观察一致。
- [x] 对照 HEAD 040fba8 的独立源码副本，同一窗口用例稳定在 visible target
  foreground 失败：Controller 仍有焦点，Target 未获得焦点；新实现同项通过。
- [x] 独立裸 Xvnc :86 无 WM／_NET_SUPPORTED：平台 Show 返回成功，另一 X
  连接独立查询 MapState=IsViewable；不把该映射结果算作获得焦点。
- [x] Windows 10 22H2 build 19045.6466 / amd64 / RDP / Direct2D 1x：
  SHA256 核对后，Integrated 自动模式全部断言通过、退出码 0；特别验证最大化→
  最小化→Show 恢复为最大化。真实鼠标和键盘输入 WindowsShow123、选择前三字节，
  切出／Show 后文字与选区保留；Popup 保持所属窗口原生焦点，手动模式退出码 0。
  远端 GUI Show 包内回归另以无头测试方式执行。
- [ ] macOS 本轮按用户范围不做原生桌面验收，仅有交叉编译；Windows 11、其他
  Windows 后端／DPI、其他 WM、跨虚拟桌面及系统拒绝后台激活未验收。

原工作区有 137 个既有未跟踪测试／产物，直接运行定向测试时被其中旧
`dragdrop_linux_test.go` 的 `onDragMessageError` 引用阻塞。保留原文件，后续在
只包含受版本管理源码及本轮新文件的仓库外副本验证，不把该失败算作通过。
日志／截图存放 `/tmp/goui-window-show-y1em5341`。
两次独立 X11 会话与本轮原生窗口完成后清理，保留原有远端连接及用户程序。

## Dialog、Toast 与声明绑定（2026-10-30）

契约与用法见 [DesignModal](DesignModal.md)。未修改 gui、platform、Root／BuildContext。

- [x] widgets.Dialog：普通单子 Widget，卡片内容决定尺寸，四边 Padding、遮罩、
  外部点击／Escape 的关闭请求及可选 BackdropCaption。调用方控制 Visible 与模态。
  卡片空白始终为 Client；窗口控制按钮和缩放区域保留既有操作。
- [x] widgets.Toast：Show 替换当前请求、Close／Closed、自隐藏、暂停／剩余时长，
  GUI Timer 惰性创建，卸载释放。展示版本与调度版本分别拦截旧超时；普通 SetChild
  不重启计时，Visible(true) 不复活已结束的展示。Basic／Modern 独立外观与语义角色完成。
- [x] widgets/ui.Dialog 复用 Bin、现有属性与信号协调；ToastHandle 线程安全提交，
  ToastView 复用 ObjectView／ComposeView 和局部更新，空请求不输出 Widget。
  AfterUpdate 在挂载后启动新请求，普通重建不重启，局部空输出隐藏／恢复，释放解绑。
- [x] 包内回归覆盖布局／硬约束、卡片命中、内容消费 Escape、回调销毁、内容归属、
  旧超时、暂停、关闭后不复活、三种样式、默认属性恢复、并发请求、解绑与重复绑定、
  普通重建和局部输出。Windows amd64 真机对应 Widget／UI 回归通过。
- [x] 干净源码副本 `DISPLAY=:84 XMODIFIERS=@im=none GOUI_PLAT_PAINTER=software
  GOWORK=off go test -mod=readonly -json ./...`：3087 项测试／子测试通过，10 项既有
  跳过，无失败。`go test -mod=readonly -race ./widgets ./widgets/ui ./ui -count=1` 通过。
  副本未包含原有未跟踪测试／二进制；旧桌面测试副作用隔离于副本与独立显示会话。
- [x] Linux amd64 / Ubuntu 22.04.5 / 独立 Xvnc :84 + xfwm4：Software 1x／2x、
  OpenGL 1x／2x 的窗口自动断言通过，覆盖真实 Timer、悬停／内部焦点暂停、
  替换后旧超时无效、重建不重启、Dismiss 与最终句柄释放。
  OpenGL 1x 真实鼠标验证卡片内边距不拖动（位置保持 300,170）、外部遮罩拖动至
  (372,206)，Dialog 显示期间窗口宽度从 840 调整至 880；Modern 亮／暗与 Basic
  卡片、Toast 外观经截图检查，Caption 不同时触发点击外部关闭。
- [x] Windows 10 22H2 build 19045.6466 / amd64 / RDP / Direct2D 1x：上传前后核对
  SHA256，窗口自动断言通过。真实键鼠验证 Dialog 内 Unicode 中文提交、Tab／Shift+Tab、
  后台 F5 隔离、重建、Esc 关闭后的 F5 恢复，以及持久 Toast 与主题切换。
- [x] Windows amd64／macOS arm64 窗口例程交叉编译通过（CGO_ENABLED=0）。
  macOS 已关机，按用户要求继续跳过真机；其他 Windows 后端／DPI 未验收。

初轮全仓有一项既有测试依赖 Basic 规则首项为 tab-bar；新增规则改为追加并保留
原断言后通过。窗口首轮把 OnDestroy 当成 UI 清理完成而失败，已把释放断言移至
ui.Run 返回后，保留释放检查。失败日志均保留，未弱化断言或扩大 skip。

窗口入口为 `tests/window/widgets/dialog_toast`，日志与截图位于仓库外
`/tmp/goui-dialog-toast-8e81rbp9`。Unicode 提交与 XIM 禁用会话不代表系统 IME 候选窗验收。

## OverlayItem.Modal 与卡片拖窗范围（2026-10-30）

设计见 [DesignModal](DesignModal.md#ui-覆盖项声明) 与 [DesignOverlay](DesignOverlay.md)。

- [x] 修正 GUI 窗口例程的 Caption 查询：卡片完整矩形返回 Client，包含内边距及
  控件间隙；只有卡片外遮罩可 Caption。查询按窗口 DIP 转换至控件局部坐标。
  -auto 增加卡片内边距／中心与外部遮罩的明确断言，操作说明增加空白处拖动步骤。
- [x] UI 仅在 OverlayItem 增加 Modal(bool)，默认 false，与 Fill／Visible 独立。
  Scope 保存在既有覆盖项状态中，普通重建复用，取消声明、替换输出、移除及
  释放时清理；隐藏保留关联，GUI 决定是否活动。不增加包装 Widget、Root／
  BuildContext 特例或 GUI 公共接口。未声明 Modal 不改动 Widget 自有边界。
- [x] 五组包内回归覆盖：显示／隐藏与焦点恢复、显式／缺省取消、普通重建保留内部
  焦点、非 Fill 的指针／Tab／Shift+Tab／祖先传播隔离、局部组合换类型和空输出、
  重排与窗口释放、控件自有资源归属。Windows amd64 真机同组回归通过。
- [x] 干净源码副本 `DISPLAY=:83 XMODIFIERS=@im=none GOUI_PLAT_PAINTER=software
  GOWORK=off go test -mod=readonly -json ./... -count=1`：3069 项测试／子测试通过，
  10 项既有跳过，无失败；`go test -mod=readonly -race ./gui ./ui -count=1` 通过。
  副本未包含用户已有未跟踪测试与二进制，旧桌面测试副作用隔离于副本和独立会话。
- [x] Linux amd64 / Ubuntu 22.04.5 / 独立 Xvnc :83 + xfwm4：GUI 例程 OpenGL 1x
  自动断言通过。真实拖动卡片内边距和控件间隙前后窗口位置均为 (310,195)，
  拖动外部遮罩后变为 (382,231)，验证范围区分生效。
- [x] Linux 同会话的 UI 例程：Software 1x／2x、OpenGL 1x／2x 自动断言通过。
  OpenGL 1x 真实键鼠验证输入、F5 屏蔽／恢复、Tab／Shift+Tab、全应用重建及 Esc
  关闭；重建后仍显示内部输入 inside-native，后台 native-background 未变化。
  独立会话使用 XMODIFIERS=@im=none，不据此宣称系统中文预编辑已验收。
- [x] Windows 10 22H2 build 19045.6466 / amd64 / RDP / Direct2D 1x：上传 GUI、UI
  例程并核对 SHA256，两者 -auto 均通过；GUI 例程包含本轮新增的卡片 Caption 断言。
  UI 真实键鼠验证 Unicode 中文提交、Tab／Shift+Tab、重建后文字保留、Esc 关闭和
  F5 恢复，正常退出码 0。例程等待首次有效布局后才启动断言，避免原生初始化较慢
  时使用零尺寸坐标；不以固定等待时长代替布局状态。未验收 IME 候选窗。
- [x] Windows amd64／macOS arm64 的 GUI、UI 窗口例程交叉编译通过（CGO_ENABLED=0）。
  macOS 已关机，继续按用户要求跳过真机；交叉编译不计为桌面验收。

新增 UI 窗口入口 `tests/window/ui/modal`，验证声明式开关、Tab／快捷键、文本绑定、
完整重建与身份保留。其状态变化由普通 Build.Observe 和 GUI Scope 完成。
日志、截图及核对记录位于仓库外 `/tmp/goui-overlay-modal-fjssu_qj`。

## 通用 Modal 输入边界（2026-10-30）

设计见 [DesignModal](DesignModal.md)。采用普通 Overlay 组合，不增加 HostOverlay。

- [x] ModalScope、Root 内容输入边界、焦点恢复及挂载／可见性／重排生命周期。
  Active 查询不触发焦点回调；禁用内容不撤销模态；Snapshot 使用 goui.modal 属性。
- [x] Popover Anchor、Chrome、IME、快捷键、Tab、拖放接入。12 个包内测试组覆盖
  完整事件路径、空候选、前方遮挡、嵌套／移除中间层、迁移、失效焦点和回调销毁；
  额外覆盖旧按压取消、布局中销毁及后台 Popover 的原生销毁通知仍须清理资源。
- [x] 干净源码副本 `DISPLAY=:82 XMODIFIERS=@im=none GOUI_PLAT_PAINTER=software
  GOWORK=off go test -mod=readonly -json ./... -count=1`：3064 项测试／子测试通过，
  10 项既有跳过，无失败。跳过项是 macOS 签名与既有原生手动测试，不计为通过。
  `go test -mod=readonly -race ./gui ./ui -count=1` 通过。源码副本未包含用户已有的
  未跟踪测试与二进制；旧桌面测试副作用隔离于该副本和独立显示会话。
- [x] Linux amd64 / Ubuntu 22.04.5 / 独立 Xvnc :82 + xfwm4 合成会话：Software
  1x／2x、OpenGL 1x／2x 的窗口自动断言全部通过，实际资源类型与比例有日志。
  OpenGL 1x 的真实键鼠验证覆盖后台／内部输入、F5／F6 隔离、Tab／Shift+Tab、
  内部计数、Popover、Esc 逐层关闭、焦点恢复、遮罩拖窗、双击最大化／还原、
  亮暗切换和关闭。独立会话禁用外部 XIM；不据此宣称系统中文预编辑已验收。
- [x] Windows 10 22H2 build 19045.6466 / amd64 / RDP / Direct2D 1x：核对上传
  SHA256 后从交互桌面启动。窗口自动断言与真机 Modal 包内回归通过；真实鼠标、
  原生英文／Unicode 中文提交、Tab／Shift+Tab、后台快捷键隔离、内部计数、Popover、
  Esc 逐层关闭、遮罩拖窗、亮暗切换和窗口关闭通过。Unicode 提交不代替 IME 候选窗验收。
- [x] Windows amd64／macOS arm64 的 gui 测试目标与窗口例程交叉编译通过
  （CGO_ENABLED=0）。编译通过不等于 macOS 真机验收。

验证缺口：Windows OpenGL 在该 RDP 会话中创建上下文失败：`can not choose useful
pixel format`，未进行该后端窗口验收。macOS 已关机，按用户要求跳过真机验证。
首轮窗口自动断言因例程 Escape 控制器使用默认 Target 阶段失败，改为明确的 Bubble
阶段后通过；失败日志保留，没有弱化断言。

该切片之后的普通 Dialog／Toast、Basic／Modern 样式与声明绑定已在本篇顶部记录完成，
见 [Roadmap](Roadmap.md)。本切片不新增 HostOverlay。
窗口入口为 `tests/window/gui/modal`，操作说明位于 main.go 顶部；日志、截图、
交叉编译与核对记录位于仓库外 `/tmp/goui-modal-h21j2j0b`。

本篇维护实现与验收记录；未来功能统一在 [Roadmap](Roadmap.md) 分类，不从历史
未勾选项推定当前缺失能力。原生验收缺口、已知限制与未实现功能是三种不同状态。

## Software 平直边缘像素对齐（2026-10-29）

设计见 [DesignGraphicsColor](DesignGraphicsColor.md#ui-平直边缘的像素对齐)。

- [x] 五个 Software 绘制入口复用既有 pixelsnap；不修改 GUI/UI、样式或窗口实现。
  26.6 定点转换改为最近值，避免浮点尾差截退 1/64 像素。Path 保留亚像素精度。
- [x] 144 组独立直边断言在修复前失败、修复后通过，覆盖纯平移、1/2 物理像素宽度、
  1/1.25/1.5/2x、矩形/圆角及水平/垂直线；圆角仍须有抗锯齿。新增定点转换回归。
  原 144 组负坐标面积回归保留，FillRect 显式缩放以验证不对齐路径的原始覆盖率。
- [x] 既有 CheckButton/Switch 圆角面积回归按对齐后的外框更新独立几何预期；Radio
  椭圆预期不变，不删除断言或扩大容差。初跑全仓的相关失败保留日志，修正预期后重跑。
- [x] 干净源码副本 `GOWORK=off GOUI_PLAT_PAINTER=software go test -mod=readonly
  -json ./... -count=1`：3010 个测试/子测试通过，10 个既有 skip，无失败。
  skip 为 macOS 签名和原生手动项目，不算验收通过；旧测试副作用隔离在源码副本与
  独立桌面中。初轮因旧几何预期产生的 69 项失败保留日志，不以扩大容差消除。
- [x] `go test -mod=readonly -race ./platform/graphics/software
  ./platform/graphics/internal/pixelsnap ./gui ./ui -count=1` 通过。
  Windows amd64 / macOS arm64 的窗口例程交叉编译通过（CGO_ENABLED=0）；
  Windows Software 包测试目标交叉编译及真机执行通过，共 436 个测试/子测试。
- [x] Windows 10 22H2 build 19045.6466 / amd64 / RDP / Software 实际 1x：
  上传前后两版窗口例程并核对 SHA256，经 remote-computer-use 在交互桌面启动；
  后端日志确认 `*software.imageResource scale=1`。前后截图显示最小化横线从两行
  灰色像素变成一行实线，最大化方框和普通/35.25 DIP 按钮下边框对齐，圆角和斜线
  继续抗锯齿。真实鼠标点击计数至 2、亮暗往返、最大化/还原、拖动缩放及关闭完成；
  重建保留计数，stderr 无错误。系统缩放未修改，不据此宣称 Windows 其他 DPI 验收。
- [x] Linux amd64 / Ubuntu 22.04，独立 Xvnc `:81` + xfwm4 合成会话、Mesa llvmpipe：
  Software 1/1.25/1.5/2x，OpenGL 1/2x 的真实点击、亮暗、计数保留、WM 调整大小和
  关闭通过；均有实际后端/比例日志、截图与退出码 0。未执行 macOS 原生窗口验收。

日志和前后截图位于仓库外 `/tmp/goui-pixelsnap-0nl1vi77`；新入口为
[tests/window/ui/pixel_snap](../tests/window/ui/pixel_snap/main.go)。远端验证使用
remote-shell 与 remote-computer-use 技能，仅创建本轮测试目录，不改系统设置或其他应用。

## Software 栅格依赖统一（2026-10-29）

设计见 [DesignGraphicsColor](DesignGraphicsColor.md#software-栅格器依赖)。本切片独立于前一轮
SVG 接入，不修改 OpenGL、Direct2D、GUI/UI 或 Painter 公共接口。

- [x] Software Painter 与直接扫描器测试使用 golang-gui/rasterx、scanFT v0.1.0；
  删除 srwiley 模块及校验记录，不修改其他依赖版本，不增加 replace。
- [x] 补充负坐标边界覆盖率：6 个矩形、4 个缩放、纯色/恒色渐变、矩形/正反绕向
  Path，共 144 组。预期来自独立像素交集面积，不扩大原有容差。旧依赖可复现覆盖率
  翻倍，迁移后通过；原 Software 全部测试通过。
- [x] 干净源码副本 `GOWORK=off GOUI_PLAT_PAINTER=software go test -mod=readonly
  -json ./... -count=1`：2864 个测试/子测试通过，10 个既有 skip，0 失败。
  skip 为 macOS 签名和原生手动测试，不算通过。旧测试的窗口/剪贴板及文件副作用隔离
  在独立 X11 和仓库外源码副本，不混入用户原有未跟踪文件。
- [x] `go test -mod=readonly -race ./platform/graphics/software ./icon/... ./gui ./ui
  -count=1` 与 `go mod verify` 通过；依赖图不再包含 srwiley 模块。
- [x] Linux amd64 / Ubuntu 22.04，独立 Xvnc `:81` + xfwm4 合成器，Mesa 23.2.1
  llvmpipe：svgicon 的 Software/OpenGL 各 1x/2x 完成真实鼠标亮暗/主题/尺寸/替换/
  共享窗口、滚动、窗口缩放及正常退出；实际后端和稳定后的 PixelScale 有日志确认。
- [x] 独立会话执行 graphics/alpha 普通与透明窗口、graphics/clear_path，各 1x/2x。
  真实点击切换 Clear/FillRect/DrawImage，蓝色背景 `{158,199,232}` 上的半透明红均为
  `{207,99,116}`，符合 source-over，三种方式相同；填充/阴影/渐变与参考图片相符。
  ClearPath 的角部和中孔显示下层背景，点击重绘前后像素一致，1/1.25/1.5/2x
  RenderImage 自动像素断言和销毁检查通过。程序均由 Escape 正常退出。
  首次自动采样受 xdotool 3.20160805 对原生外框重复计偏移影响，改用 xwininfo 的真实
  绝对坐标后通过；未修改框架坐标或放宽原有像素断言。
- [x] Windows amd64 / macOS arm64 的 Software 测试目标、ClearPath/SVG 窗口例程
  `CGO_ENABLED=0` 交叉编译通过；本轮未执行远端原生运行。
- Linux arm64：Software 包测试目标编译通过；窗口例程编译被既有 libc 中
  `syscall.SYS_PIPE` / `SYS_POLL` 未定义阻塞，迁移前源码复跑出现相同错误；后续 SVG
  窗口目标未继续执行。此缺口属于 Linux arm64 平台适配，不以包编译代替窗口验收。

日志、源码副本和截图保存在仓库外 `/tmp/goui-software-v0.1.0-7bxh73ix`。

## SVG 原生栅格化接入（2026-10-29）

设计见 [DesignSVG](DesignSVG.md)。仅升级 SVG 链路，不迁移 Software Painter。

- [x] 固定 oksvg v0.1.0，删除 normalize / 逐图形编译 / 手工描边缩放补偿。
- [x] Source 使用 Rasterize，保留原色/前景策略、尺寸限制、缓存与共享隔离。
- [x] AspectRatio 只读查询供 cmd/svgpng 复用，移除工具内第二套 XML 解析。
- [x] 包内/工具回归、全仓测试、race/fuzz、跨目标编译。
- [x] 本机独立 X11 的 Software/OpenGL 1x/2x 与实际鼠标交互验收。
- [x] 干净源码副本 `GOWORK=off go test -mod=readonly -json ./... -count=1`：
  2719 个测试/子测试通过，10 个既有 skip，0 失败。skip 为 macOS 签名及原生窗口
  手动项目，不算验收通过。副本包含全部跟踪文件与本轮新增素材，不混入用户原有
  未跟踪测试/例程/产物；原有 137 个未跟踪文件经哈希核对未变。
  首次独立 X11 子进程随命令退出，导致 10 项 `can not open display`；保持会话存活后
  重跑通过，保留首次失败日志，不将其计为通过。
- [x] `go test -race ./icon/... ./gui ./ui ./cmd/svgpng ./cmd/goui -count=1` 通过；
  增补连续弧线回归后再跑 `go test -race ./icon/svg -count=1` 通过。
  `go test ./icon/svg -run '^$' -fuzz '^FuzzParse$' -fuzztime=15s -parallel=2`
  通过，188367 次执行，不据此承诺完整不可信 SVG 安全性。`go mod verify` 通过。
- [x] Linux amd64 / Ubuntu 22.04，独立 Xvnc + xfwm4 合成会话；OpenGL 使用 Mesa
  23.2.1 llvmpipe。Software/OpenGL 各 1x/2x，实际图片类型与稳定后 PixelScale 有日志
  确认。XTest 真实点击完成亮暗/主题/24→40→64 DIP/替换/重建/共享窗口操作；
  滚轮查看底部，窗口管理器快捷键调整大小，正常关闭，四组均退出 0。
  逐图检查 Brain/People/Dev tool、DOCTYPE、class/use、仿射描边、圆外焦点、近直线
  端部与非等比视口；原色蓝/绿像素跨亮暗模式计数不变，孔洞/透明处无背景填充。
  启动尺寸事件到达前可能先报告 1x，2x 验收等待后续实际 2x；不代表跨屏 DPI 验收。
- 首轮 OpenGL 移动窗口后抓到一次全黑截图，未将该截图计为外观通过；后续真实输入
  重绘正常，复跑四组增加画面内容断言后通过。未据此改动窗口或 Painter 实现。
  首轮直接边缘拖动的自动化未改变尺寸，改用 WM 标准 Alt+F8/方向键验收窗口缩放。
- [x] SVG 包测试目标、窗口例程与 cmd/svgpng 的 Windows amd64 / macOS arm64
  `CGO_ENABLED=0` 交叉编译通过；本轮未执行远端原生窗口验收，Direct2D/macOS
  桌面合成仍为验证缺口。Software Painter 全部原代码及 srwiley 两项版本固定未变。

本轮日志与截图保存在仓库外 `/tmp/goui-svg-v0.1.0-2h6k2d47`，不作为运行资源提交。

## Widget 组合状态与显式样式绘制（2026-10-29）

设计见 [DesignWidgetState](DesignWidgetState.md)。

- [x] `style.State` 位标志与子集匹配；按条件数/固定优先级稳定合并，Disabled 最后，
  保留 Part 隔离和重复规则声明顺序。数值不兼容旧枚举，按命名标志使用。
- [x] `Widget.State`、实现方受控 `SetState`；内核统一维护悬停/焦点/禁用事实，
  Snapshot 投影同一状态；卸载/禁用清除临时状态，模型选择保留。
- [x] State 引起的 StyleChanged 合并至帧开始，在既有约束下比较测量结果后才请求
  布局，避免指针 crossing 让 chrome 命中失效。卸载/销毁清理待通知引用。
- [x] Button/MenuButton、菜单、滚动条、CheckButton/Switch/DropDown、SplitView、
  Tab、Tree/Table 状态迁移，保留部件状态、模型与手势竞争；焦点 Part 支持组合状态。
- [x] 公共 WidgetStyle/PaintWidgetStyle 与背景/边框辅助函数；透明/空值零指令、
  内缩描边、退化内轮廓处理。LinearBox/WrapBox 支持自身背景，不影响布局和子树裁剪；
  widgets/demo 复用同一绘制入口，未增加 Painter 接口或自动装饰步骤。
- [x] 新增 [gui/widget_state](../tests/window/gui/widget_state/main.go)，中文步骤与自动
  断言；外部自定义 Widget、Box、StyleScope、状态字体尺寸、预乘透明合成均覆盖。
- [x] 本机 Ubuntu 22.04 / Linux amd64，独立 Xvnc `:74` + xfwm4 合成器、Mesa
  llvmpipe；Software/OpenGL 各 1x/2x 自动断言通过。XTest 真实鼠标点击取消选中、
  Tab+Space 切换复选状态均有业务信号确认；边缘拖动将宽度从 760 改为 842，正常存活。
- [x] 干净源码副本 `GOWORK=off go test -json ./... -count=1`：2705 个测试/子测试
  通过，10 个既有 skip，0 失败。skip 为 macOS 签名及原生窗口手动项目，不算验收通过。
  源码副本包含全部跟踪文件与本轮新增文件，不混入用户原有未跟踪测试/例程/产物。
  既有窗口/剪贴板及图片产物副作用隔离在本轮 X11 会话和仓库外目录。
- [x] `go test -race ./style ./gui ./gui/textedit ./ui ./widgets ./widgets/ui
  ./theme/basic ./theme/modern -count=1`、相关包 `go vet`、demo 构建通过；窗口例程
  Windows amd64 / macOS arm64 的 `CGO_ENABLED=0` 交叉编译通过。本轮未做远端
  原生运行，不能据交叉编译宣称 Windows Direct2D/macOS 桌面效果已验收。
- [x] 同步 DesignStyle/CustomWidgetView 与使用方技能，技能结构校验通过；按样式模型、
  GUI 内核、控件、例程与文档分组提交，不推送。

## Label 可选择文本（2026-10-29）

设计与边界见 [DesignLabel](DesignLabel.md#7-可选择文本)。

- [x] GUI 可选选择、PlainText UTF-8 / shaping Cluster 端点、手势捕获、视觉导航、
  双击分词、纯文本复制、内置菜单、错误结果及信号生命周期防护。
- [x] 复用单 TextLayout 与缓存的 textedit.Geometry；选区只重绘背景，不修改行内
  文字颜色或重新上传文字位图。普通 Label 不分配选择控制器/几何。
- [x] Basic/Modern 的活动、失焦选区与静态位置线；LabelInfo 的值语义；UI
  Selectable/Selection/BindSelection/OnSelection/OnCopyError，无公共协调器特例。
- [x] 回归集中在 gui/label_test.go、ui/view_test.go、textedit/api_test.go，覆盖
  UTF-8、组合字符、emoji、不可拆分字形、双向分离矩形、换行、缩放布局失效、
  拖出边界、Shift/双击、快捷键、复制错误及回调中禁用/销毁。
- [x] 新增 [ui/label_selection](../tests/window/ui/label_selection/main.go)，中文操作
  说明；正常启动先自动断言再保留窗口，-auto 完成后退出；不依赖 DevServer。
  使用正常 Window.DispatchEvent 和真实桌面鼠标/键盘，自动断言系统剪贴板往返，
  复制不会带入格式标记或额外软换行。窗口验收会覆盖系统剪贴板为测试文案。
- [x] 干净源码副本的 `GOWORK=off go test -json ./... -count=1`：2691 个测试/
  子测试通过，10 个既有 skip，无失败；`go test -race ./gui ./gui/textedit ./ui
  ./theme/basic ./theme/modern -count=1` 通过。源码副本含全部跟踪文件与本轮新增文件，
  不混入用户原有未跟踪的测试、例程和生成物。
  - 初步直接在工作区运行相关包全量测试时，未跟踪的 ui/timer_native_test.go 中
    TestTimerNativeRuntime/runtime 失败：`explicit state update failed or rebuilding
    restarted a completed timer`。该文件未纳入上述干净副本；未改动、删除或扩大 skip，
    也未将这一额外测试的失败算作已解决。
- [x] Linux amd64 / Ubuntu 22.04，独立 Xvnc :74 + xfwm4 合成会话（Mesa llvmpipe）：
  Software/OpenGL 1x/2x 自动验收通过；补做真实拖选、菜单复制/粘贴和截图检查。
  不触碰用户 :3、:42 会话。独立会话不连接系统输入法，不据此宣称 IME/触摸验收。
- [x] Windows amd64 / Windows 10 22H2 RDP，DirectWrite：Direct2D/Software
  1x/2x 原生自动验收通过；Direct2D 1x 补验真实拖选、右键 Copy 和粘贴。
- [x] macOS arm64 / 15.7.7 VNC，CoreText：OpenGL/Software 1x/2x 原生自动验收
  通过；OpenGL 1x 补验真实拖选和菜单。使用当前桌面 Terminal 启动，未把 SSH 启动
  等同于桌面验收；传输构建产物的 SHA-256 与本地一致。
- [ ] Windows OpenGL 桌面验收：RDP 下上下文创建报 `can not choose useful pixel
  format`，没有进入 Label 绘制；未将它算作通过，也未用 Software 回退冒充 OpenGL。

首版不支持跨 Label 选择、触摸手柄、选中文字拖出、边缘自动滚动、Linux PRIMARY
selection 或富文本剪贴板；这些留在 DesignLabel 的后续范围，不阻塞本切片。

## 声明式局部更新与属性绑定（2026-10-28）

设计见 [DesignUIUpdates](DesignUIUpdates.md)。

- [x] 明确属性级绑定和组合级观察，固定 Label/Build/Observe API 与兼容迁移。
- [x] 节点失效、批次去重、挂载槽位及移交/完成边界。
- [x] Build/Observe、通用绑定与文本控件接入。
- [x] 2026-10-30 组合构建自动读取：ui.State.Get／Peek、ui.Read、动态依赖与生命周期／线程隔离；明确替代早期 Get 不追踪约定，不扩展 GUI 或 core/state。
  - 干净源码副本全仓 3101 项通过、10 项已有跳过、0 失败；相关 race／vet 通过。
  - 独立 Xvnc／Xfwm4，Software 1x、OpenGL 1x／2x 的 binding -auto 全部通过；不使用 DevServer。
  - Windows amd64／macOS arm64 UI 测试目标与例程交叉编译通过；本轮未做两平台原生验收。
  - 旧版最小回归确认缺失自动订阅；新增实现通过。稳态构建基准表明自动追踪有额外开销，范围外 Get／Peek 均 0 分配，详见 [验收及基准记录](DesignUIUpdates.md#自动读取验收2026-10-30)。
- [x] 移除 State 全局更新，迁移应用、例程、测试和文档。
- [x] 包内、race/vet、独立 X11 会话及目标编译检查；分组提交。
  - 干净源码副本包含本轮代码和回归（包括已有文本编辑用例的绑定契约调整），
    不混入工作区其他未跟踪窗口测试／产物。`GOWORK=off go test ./...` 通过；
    `go test -race ./ui ./widgets/ui`、`go vet ./ui ./widgets/ui ./example/demo ./tests/window/ui/binding`
    通过；未删除或放宽原有有效断言。
  - 新增 [ui/binding](../tests/window/ui/binding/main.go)：双窗口共享文本、Unicode
    输入回写、属性与构建范围、通知合并、输出类型／nil 替换、Overlay Fill、Snapshot、
    显式全量更新与关闭清理；`-auto` 全部通过。浮层改用居中布局容器，底层文字留在
    左上角，避免透明 Label 原点重合造成误解；自动验收同时检查 Fill 尺寸与文字居中。
    包内另覆盖未访问的虚拟子树、跨 Root
    排队失效移交、释放并发、AfterUpdate 次序、选区与独立文档／撤销历史。
    展示修正后在独立 X11 会话补验 Software／OpenGL 1x／2x，新增文字居中断言
    与原有断言均通过；真实点击和截图确认两层文字分开，全仓测试通过。
  - 本机 Linux amd64，独立 Xvnc `:79`／xfwm4 会话，Mesa llvmpipe，Software／OpenGL
    1x／2x 均通过上述自动验收；无 DevServer。独立会话不继承用户桌面的 Fcitx
    输入服务器（`XMODIFIERS=@im=none`），真实鼠标／ASCII 键盘输入、删除／撤销、F6
    检查通过；未据此宣称中文 IME 候选窗验收通过。
  - 实际输入 13 字符，Global=1、属性探针 Update=1，仅属性应用和局部 Build 增加；
    动画窗口用例 Software／OpenGL 1x `-auto` 通过，完整 App build 保持 1 次；
    demo OpenGL 1x 补做页面切换、图形动画及编辑体验检查。不据计数推导耗时结论。
  - Windows amd64（CGO_ENABLED=0）窗口程序及 UI 测试目标交叉编译通过；未远端运行。
    macOS arm64 原始构建失败：`platform/graphics/opengl/opengl_darwin.go` 与本轮起始
    HEAD 相同，已有 framework 导入缺失，报 `undefined: NSOpenGLContext` 等。
    仅在仓库外 Go overlay 恢复三个原有 framework 导入后，窗口程序及 UI 测试目标
    编译通过；这只验证 UI 兼容性，不算未修补源码构建或 macOS 桌面验收通过。
    初始 UI 切片未修改 platform／gui；该编译缺口已在下述导入修正中处理。
  - 远端补验（2026-10-28，e88281a）：Windows 10 19045 amd64／RDP，Direct2D／
    Software × 实际 1x／2x；macOS 15.7.7 arm64／VNC，OpenGL／Software × 实际
    1x／2x，八组 `-auto` 均输出 UI BINDING PASS，退出码均为 0。验证副本通过
    一次性 OnAfterPaint 日志记录图片资源后端类型和 PixelScale，确认没有后端回退。
    macOS 仍仅在仓库外恢复上述三个导入；未把它记作未修补源码构建通过。
  - 两端另运行不含后端日志探针的用例，使用 remote-computer-use 实际点击、输入与
    F6 检查：Overlay 底层文字居左上、浮层文字居中；Windows 文本输入与 macOS
    拼音输入法提交后，Global／属性 Update 保持 1，绑定控件同步；显式 Rebuild
    后才增加到 2。原有自动断言同时覆盖镜像窗关闭后继续更新与订阅清理。
    测试窗口已关闭，保留原有远端连接和用户窗口。macOS 的 IMK 系统诊断仍有输出，
    未导致本用例失败；本次不据此扩大为全部输入法场景验收。

## macOS OpenGL framework 导入修正（2026-10-28）

- [x] 正式源码 `opengl_darwin.go` 恢复 AppKit、Foundation、OpenGL 三个已有绑定包的
  点导入，修复 NSOpenGLContext、NSWindow、AutoReleasePool 等未定义错误。
- [x] 不使用 Go overlay，清空 GOFLAGS，`CGO_ENABLED=0 GOOS=darwin GOARCH=arm64
  go build ./...` 通过；本机干净源码副本 `GOWORK=off go test ./...` 通过。
- [x] 从上述正式源码构建窗口用例，SHA-256 与远端文件一致；macOS 15.7.7 arm64
  下 OpenGL／Software 配置各 1x／2x 重跑 `ui/binding -auto`，四组均通过、退出码 0。
  验证程序不再依赖临时 framework 导入或测试代码 overlay。

## 初始居中降级与原生宿主终止（2026-10-28）

设计见 [DesignWindowLifecycle](DesignWindowLifecycle.md)。

- [x] 独立无 WM X11 复现 Center(true) 创建失败；第二 X 客户端 XDestroyWindow
  复现 OpenGL SwapBuffers 内 SIGABRT。Software 探针未崩溃，但没有原生终止通知。
- [x] Center 按能力缺失／暂不可用降级，意外错误继续上报并清理；包内覆盖包装错误、
  查询/定位两阶段、未实现 DesktopWindow、失败资源回收及已有居中行为。
- [x] 三平台 DestroyEvent、原生对象与绘制资源清理、GUI Window/Popover 接入；
  活动帧延后释放。Popover 保留内容，可重建表面，并隔离旧表面事件。
- [x] 独立窗口验证发现并修复 OpenGL 文字缓存先于 Painter 释放时仍绑定失效宿主的问题；
  包内回归在恢复旧释放逻辑的 overlay 下明确 panic，新逻辑通过。
- [x] 新增 `tests/window/gui/window_lifecycle`，入口中文说明；`-platform` 先检查原生
  Window/Popup，再检查 GUI、关闭否决、排队绘制、重复释放及最后窗口退出。
  Windows 的异步关闭请求在下一阶段断言；失败结果不会被后续成功覆盖。
- [x] 本机独立会话：Ubuntu 22.04 x64，Xvnc，Xfwm4 compositor 开启、llvmpipe；
  OpenGL/Software × 平台/GUI × 不透明/透明 × 应用配置 1x/2x，16 组通过，原生模式
  断言实际后端名称。另一独立无 WM 会话中两后端 Center=true 创建通过，显式
  WorkAreaAt 仍为 ErrUnsupported。真实鼠标验证关闭否决、终止计数为 1、控制窗口
  继续使用及最后关闭退出。测试会话独立于用户当前桌面。
- [x] 远端 Windows 10 19045 x64/RDP：Direct2D/Software 的上述 16 组通过；退出码、
  PASS 日志及原生模式后端名称联合核对。真实桌面鼠标操作验证 Native close 后控制
  窗口继续响应、目标任务栏项消失、最后关闭退出。未把早期错误计数断言的结果作为通过。
- [x] 远端 macOS 15.7.7 arm64：OpenGL/Software 的上述 16 组通过，裸可执行文件；
  真正主线程 AppKit close、透明表面、委托重入释放、GUI 控制窗口仍可操作及退出通过。
  配置 2x 不等于真实 Retina、多屏或混合 DPI 验收。
- [x] 独立源码副本执行 `GOWORK=off go test ./... -count=1` 通过；复制已跟踪源码与本次
  改动，排除用户原有未跟踪测试。既有测试产生的图片留在临时副本，不写入工作区。
  生命周期/居中/X 错误/OpenGL 缓存回归 race 通过；相关 gui/Software/OpenGL/xerrors
  和窗口程序 vet 通过。远端两系统针对性包内测试通过。Windows amd64、Darwin arm64
  全仓交叉编译通过。
- 验证缺口：Windows OpenGL 在当前 RDP 会话无法取得可用像素格式，未完成有效 WGL
  桌面动态验收；其编译和不依赖桌面的图片生命周期回归通过。Linux arm64 额外编译仍
  被已有 `libc/syscall_linux.go` 的 SYS_PIPE/SYS_POLL 阻塞，修改前副本同样失败，
  本轮不顺带改动该适配。
- 诊断记录：初次单独跑完整 gui 包时出现一次进程启动 SIGSEGV，无 Go 调用栈；随后
  未缓存全仓与完整 gui 包通过，修改前/后测试二进制各 20 次空测试启动未复现。
  原因尚未确定，不能据此认定为既有失败或已修复；与可重复复现并已修复的 X11
  SwapBuffers SIGABRT 分开记录。

## 圆角切点缺口修正（2026-10-28）

- [x] 用户反馈 Linux / OpenGL / 1x 右下角直边与圆弧连接缺口；独立 X11 离屏
  复现同一问题，普通 FillPath 也可复现。原路径在表面边缘形成零宽相切尖端，
  AA 条带侵入保留区域；不是透明合成或圆角半径错误。上轮独立圆形覆盖测试没有
  覆盖这一遮罩几何，故未发现缺口。
- [x] GUI 和两个窗口例程将闭合边外延到表面之外 2 物理像素，保持圆弧位置、
  半径、最终布局和缩放输入不变。不增加公共接口、不改绘制后端或 nanovgo 依赖。
- [x] 生产路径几何回归检查四角反射、闭合边、圆弧不变、非零起点和小窗口钳制；
  原生像素回归检查四角各两个相切方向、有无边框及 1/1.25/1.5/2x。
  改回旧路径后两类新断言均失败，旧 OpenGL 1x 切点 Alpha=0，独立几何参考下界=186。
  初版固定 16/255 Alpha 差值断言在新 OpenGL 1.25x 也失败（217 与圆面积 235）；
  最终采用圆内外各 1/4 物理像素的几何参考区间，不要求不同 AA 曲线给出同一 Alpha。
- [x] 仓库外干净源码，Linux amd64 / Go 1.25.8 / 独立 Xvnc + Xfwm4 合成会话：
  全仓非缓存 go test ./... 为 2539 PASS、10 既有 SKIP、0 FAIL；gui race、普通
  vet 及 CGO_ENABLED=0 的 Windows amd64 / macOS arm64 全仓构建通过。
  Software / OpenGL 均通过四种离屏缩放的切点断言及两种应用缩放的实际提交；
  两后端 UI 自动生命周期通过。实际 Integrated OpenGL 1x 截图确认连接连续、
  无缺口，正常事件路径的右边缩放和关闭通过，根布局仍从 (0,0) 铺满。
- [x] Windows 10 22H2 19045 amd64 / macOS 15.7.7 arm64，均使用 Go 1.25.8：
  gui 包各 1004 PASS、0 FAIL；Windows Direct2D 1x / Software 2x，macOS OpenGL 1x /
  Software 2x 的原生像素例程通过，内部覆盖 1/1.25/1.5/2x；Windows UI 同配置、
  macOS UI OpenGL 2x / Software 1x 的自动断言通过。用 remote-computer-use
  截图核对 Windows Direct2D 1x / macOS OpenGL 1x 四角及透明圆孔，真实点击重绘后
  Escape 正常退出。本轮没有再跑远端全仓；Windows RDP OpenGL 仍保留上轮环境缺口，
  Linux 为 llvmpipe；未扩大到实体 GPU、混合 DPI 或其他 WM 的验收结论。
- 日志、独立副本及截图位于 /tmp/goui-corner-fix-hkntkeds，远端复用各自临时目录
  goui-clearpath-20261028 的 goui-corner 子目录。保留无关未跟踪文件，未改系统设置。
  全仓旧测试触及剪贴板并在副本中写图片；实际输入改变了指针／焦点。专用 X11、
  计划任务和任务窗口已清理，保留用户原有 SSH/VNC/RDP 会话。

## 通用 ClearPath 与 Linux Integrated 铺满（2026-10-28）

- [x] 确认设计，更新 DesignGraphicsClipping：通用擦除、Root AfterPaint、自定义
  透明窗口与缩放输入分离。保留无关未跟踪文件，独立 X11 会话及仓库外副本验证。
- [x] nanovgo 逐命令 SourceOver / DestinationOut 状态、Save/Restore 与跨帧重置回归；
  提交 763111f，annotated v0.0.10 已使用 proxy git push 推送 main 和标签。
  GOUI 直接依赖公共 Go proxy 的 v0.0.10，保留 checksum 校验，无本机 replace。
- [x] Software 包围盒覆盖率擦除、OpenGL DestinationOut、Direct2D 透明 COPY；
  验证预乘 RGBA、解析半覆盖、内部／外部、空路径、非零绕数自交路径、Transform、
  Clip、1/1.25/1.5/2x、绘制状态恢复及连续帧。旧 Direct2D FillPath 的偶奇规则差异
  只记录到 Roadmap，不改变旧接口行为。
- [x] Root AfterPaint 每回调状态隔离、平衡检查、RenderWidget 排除、连接生命周期；
  UI Transparent / OnAfterPaint 保留最新闭包，不重复连接。新增 graphics/clear_path
  和 ui/clear_path 窗口例程，包含中文步骤、自动断言及实际桌面操作说明。
- [x] Linux Integrated 根布局／绘制／Snapshot 铺满客户区，最终圆角擦除，边框外缘
  避免重复 AA；缩放按下在 Widget 交互／焦点前消费，显式 Client 可覆盖。
  更新既有布局、最小尺寸、完整滚动条、状态转换与自定义越界绘制回归。
  将旧内缩布局和缺失 StopPropagation 分别放回独立副本后，新回归均明确失败。
- [x] 正式依赖的仓库外干净源码，全仓非缓存测试：Linux amd64 / Go 1.25.8 / 独立
  Xvnc 1.12.0 + Xfwm4 合成桌面为 2538 PASS、10 SKIP、0 FAIL；Windows 10
  22H2 19045 amd64 / Go 1.25.8 / 交互 Session 1 为 2661 PASS、12 SKIP、0 FAIL；
  macOS 15.7.7 arm64 / Go 1.25.8 为 2488 PASS、9 SKIP、0 FAIL。计数含父子测试。
  手工／条件 skip 保留；Windows 无符号链接权限，未扩大 skip 或放宽像素断言。
- [x] 相关 gui / ui / widgets / software race、GOUI 普通 vet、mod verify、干净副本
  tidy -diff，以及 CGO_ENABLED=0 的 Windows amd64 / macOS arm64 全仓构建通过。
  nanovgo 本机普通测试与 race、远端 Windows/macOS 普通测试通过；其普通 vet
  仍有旧版可独立复现的 unreachable / unkeyed composite 诊断，关闭这两类检查后通过，
  不宣称 nanovgo 普通 vet 通过。Darwin 的字体测试改用实际存在的 Helvetica.ttc，
  修正旧测试在该平台以空文件名打开字体的问题。
- [x] 独立 X11 会话分别完成 Software 1x / OpenGL 2x 的原生 XTest 输入：右／顶边
  缩放、标题拖动、HeaderBar 高度变化、滚动条拖动、最大化／恢复／全屏、亮暗及关闭。
  两后端 ClearPath 原生离屏断言覆盖全部上述缩放；实际透明提交及 GUI 自动生命周期
  验证另行通过。OpenGL 使用 llvmpipe，2x 是应用缩放，不冒称实体混合 DPI 验收。
- [x] 远端 Windows Direct2D 1x / Software 2x、macOS OpenGL 2x / Software 1x 的
  ClearPath 像素与 GUI 自动验收通过。最后补入的非零绕数路径在三平台适用后端重验通过。
  Windows Direct2D 1x / macOS OpenGL 1x 另以 remote-computer-use 实际操作圆角开关、
  重建、Popover 显示／外部关闭、标题栏拖动及退出，截图核对透明角与铺满背景。
- [x] 代码按通用绘制与 Linux Integrated 分组提交：fd3198d、7bad7b5；
  通用绘制提交的独立暂存树另行通过相关包测试及 Windows/macOS 全仓构建。
- Windows RDP OpenGL 在创建上下文时即报 can not choose useful pixel format；
  同环境旧版基线也失败，故列为环境验证缺口，不算本轮回归，也不称其已验收。
  未覆盖 Windows 11、实体 GPU／混合 DPI、其他 WM 或 Wayland；不扩大为全矩阵结论。
- 本轮使用仓库外副本排除原有未跟踪文件及侧会话文档；测试日志、截图、源码在
  /tmp/goui-clearpath-ai_zlm0q，远端各自临时目录为 goui-clearpath-20261028。
  既有全仓测试写图片并触及剪贴板，实际桌面操作改变过焦点／指针。
  未修改系统安全策略；独立 X11、专用计划任务、任务窗口及新建 Terminal 标签已清理，
  保留用户原有 SSH/VNC/RDP 会话与源码目录内未跟踪文件。

## v0.4.0 发布准备（2026-10-26）

- [x] 核对 main 与 GitHub 的 9668f60785649a0fcac12796c93f9f3af75a2241 一致，
  比较基线为 v0.3.0；开始时新标签和 Release 均不存在。保留用户未跟踪文件，
  使用仓库外干净源码与独立 X11 桌面验证。
- [x] Demo 配置升级为 0.4.0 / build 1；发布变化和 API 迁移见 ReleaseV040.md。
- [x] 原始源码在 macOS 原生复现五组 CoreText 长段落失败。启用完整 Unicode
  分析、坐标先以 float64 相减；以有限交界文本确认相邻页的原生基线差，避免
  首行留白重复和混合字体末行截断误差。新增不同首行基线及高布局精度回归，
  保留既有完整原生段落参考；同步过期的 Windows 11 样式和 macOS BeginResize
  无输入时的测试预期，不改窗口实现或扩大 skip。
- [x] 预备源码 Linux 独立 Xvnc／Xfwm4 全仓 2528 PASS、10 SKIP、0 FAIL；
  macOS 15.7.7 arm64 的相关 GUI／CoreText／platform 测试 1075 PASS、9 SKIP，
  最终接缝修正的 Paragraph 原生回归 11 PASS。此处是冻结前检查，正式候选另记。
- [x] 准备改动分三次提交后冻结 665f2946665fd5f45b2f3e419588f74b4528eea3。
  冻结源码在 Linux 独立 Xvnc 1.12.0／Xfwm4／Go 1.25.8 全仓非缓存测试
  2528 PASS、10 SKIP、0 FAIL；Windows 10 22H2 19045 amd64／Go 1.25.8
  交互桌面任务 2651 PASS、12 SKIP、0 FAIL；macOS 15.7.7 arm64／Go 1.24.9
  原生全仓 2478 PASS、9 SKIP、0 FAIL。计数包含命名父测试与子测试。
  相关 gui／ui／widgets／theme／Demo race、普通 vet、mod verify／tidy -diff，
  Linux amd64／Windows amd64／macOS arm64 全仓构建通过，未放宽 skip。
- [x] 最终 Linux Demo 验证 Software／OpenGL、应用 1.5、2400×1600 独立显示；
  Windows Direct2D／DirectWrite、应用 1、系统 DPI 96、RDP 1600×900；macOS
  最终 ZIP 独立解压的 OpenGL／CoreText app、应用 1、VNC 1650×1050。实际输入
  覆盖菜单组指针／键盘切换、Tooltip、输入，三平台均确认 1 MiB 折行 JSON 到 EOF；
  Linux／Mac 调宽和 Windows 最大化／恢复后正常关闭。Linux 两绘图后端及 Mac
  独立菜单窗口 AUTO／DESTROY 断言另行通过，不将自动派发当作原生鼠标验收。
- [x] 同源 cmd/goui、Go 1.25.8、GOWORK=off、CGO_ENABLED=0、-trimpath、-s -w
  构建三平台 Demo。Windows PE32+／GUI、四类图标／版本／清单资源和实际
  VersionInfo 0.4.0.1 核对通过；Mac 短版本 0.4.0、build 1。
  Developer ID Application 签名、公证 b14409f6-fa34-4771-b1e7-9b8b4a63cd1e
  Accepted，装订及新目录解压后的严格签名／票据／Gatekeeper 检查通过。
  Mac 最终 ZIP SHA256 为 6369f9b296079965d2888cf41d666b65002d2b4c44d00b03fd91c9bf0d13471f。
- [x] v0.4.0 annotated tag 的远端 peeled SHA 与候选一致；GitHub 正式 Release
  为 Latest。三平台 Demo、BUILD-INFO.md、SHA256SUMS 共五份正式附件的名称、
  大小和服务端 digest 核对；Draft 与公开阶段分别下载，四项校验及五份原件逐字节
  比较均通过。公共 Go proxy 返回正确源码 SHA；仓库外无 replace 的使用方完成
  新 UI API 构造运行及 Windows／macOS 目标构建。公开下载核对后更新中英文链接。
- 本轮仍保留手工／条件测试跳过；Windows 无符号链接权限，Linux 不提供原生
  Integrated，非 macOS 不运行 codesign 测试。未完成实体 GPU／混合 DPI 全矩阵、
  Windows 11 桌面和 IME／DnD 全量复验，不将应用缩放称为 Retina 验收。
  Linux arm64／Wayland 不增加附件；新版本的完整边界记录在 BUILD-INFO.md。
- 桌面操作改变过指针／焦点，既有全仓测试触及剪贴板。临时源码、生成图片、
  日志及最终附件位于 /tmp/goui-release-v0.4.0-86nk1qkr，远端各自 Temp 下的
  goui-release-v0.4.0；未纳入用户未跟踪文件。自建 X11、Windows 专用计划任务、
  Mac 临时 Terminal 标签及本轮 VNC 连接已清理，恢复 Mac 原有拼音输入源。
  三平台窗口均正常退出；Mac stderr 保留一条系统 TSM/CapsLock LED 诊断，
  无 panic 或异常退出；未改变 Defender、钥匙串访问控制或其他系统安全策略。

## MenuButtonGroup Demo 与原生验收（2026-10-26）

- [x] Demo 基础页通过显式 MenuButtonGroup 组合“文件／编辑／视图”和普通“运行”
  按钮，使用 Flat 样式、八语言文案及明确的 OnOpenError；项目只更新状态栏。
  README 补齐操作预期；Basic／Modern 回归覆盖 expanded 背景与几何、独立
  焦点描边及 Flat 静止透明背景。Linux Software 1x 原生桌面确认菜单切换和
  Run 状态反馈；编译验证三平台 Demo，未发布安装包。
- [x] 新增 tests/window/gui/menu_group，使用 Integrated 窗口和正常输入分发，
  观察控件／组／模型身份、最新动作、语义状态及释放。F6／Check 仅观察，不提供
  动作捷径。自动输入先等待首帧；重复位置回归在同一分发段建立位置基线，避免
  把 Tick 间允许发生的原生 Crossing 当成静止输入，保留断言及失败原始日志。
- [x] Linux amd64／Go 1.25.8，仓库外冻结源码与独立 Xvnc 1.12.0／Xfwm4：
  GOUI 关闭工作区全仓测试 2527 PASS、10 既有 SKIP、0 FAIL；SourceView 使用
  两仓 go.work 全仓 519 PASS、0 SKIP、0 FAIL。相关 gui／ui／widgets／Demo
  race、两仓普通 vet、Windows amd64／macOS arm64 CGO=0 全仓构建均通过。
  生成 PNG、原有窗口及剪贴板测试限定在副本／独立显示，产物不写入两仓原始
  工作区或提交。
- [x] 最终窗口程序：Software／OpenGL × 1x／1.5x／2x × Modern 亮／暗及 Basic，
  共 18 组自动断言、AUTO PASS 与 DESTROY PASS 全通过；实际资源探针核对后端
  和 PixelScale。Software 1.5x／OpenGL 2x 的真实 XTest 操作各 14 组状态断言、
  截图和正常释放通过；不将自动派发或虚拟显示视为实体 GPU／混合 DPI 验收。
- [x] macOS 15.7.7 arm64／Go 1.24.9、Windows 10 amd64／Go 1.25.8：
  相关 GUI 各 327 PASS，ui／widgets／theme／Demo 各 744 PASS，SourceView
  各 519 PASS，无失败或跳过。最终原生窗口分别实测 Software／Direct2D 150%，
  Modern 亮／暗与 Basic 各三组自动场景及正常释放通过。
- [x] Windows Computer Use 真实输入另通过 11 条状态观察：悬停切换，左右键，
  键盘切换后持续静止不回跳、移动 1 像素恢复鼠标跟随，外部 Run 一次、重建后的
  最新动作、Esc／Tab、主题切换及正常关闭。DESTROY PASS、退出码 0，专用计划
  任务结果 0 后删除。原生窗口、SSH 检查、实际鼠标与交叉构建分别记结果。
- [ ] macOS VNC 仍为 CONNECT_FAILED，先前一次恢复失败后不反复重连；SSH 正常。
  本轮菜单的真实鼠标和视觉验收未执行，不能用原生自动场景替代。所有本轮原生
  进程均已退出，保留用户原有远端连接，未改变 Defender、系统设置或其他应用。
- 远端全仓并非通过：macOS 的 TestParagraphLayoutCoreText（ASCII／Unicode／
  RTL／Isolate／Override）及 TestWindowInteractionCapabilities，Windows 的
  TestWindowStyle 与 SSH 会话中的 TestPopup／TestPopupPainter／TestWindow／
  TestWindowRequestPaint 失败。上述失败均在改名前源码副本复现；Windows 交互
  会话重跑平台包后仅 TestWindowStyle 仍失败，其余四项通过。保留日志，不修改
  无关平台／排版代码，不删断言、不加 skip，也不把相关控件通过写成全仓通过。
- SourceView 再次执行 GOWORK=off go test ./... 仍编译失败：声明的 GOUI v0.3.0
  缺少 ParagraphLayout／ParagraphGeometry、HeightIndex.Top64、Projection.Slice，
  与既有版本条件相同。新组／声明接口也需后续真实 GOUI 发布；不伪造版本或
  提交本机 replace。本轮 SourceView 仅有先前 CheckButtonGroup 使用方迁移提交。
- 本机日志、冻结副本、截图及远端日志归档在 /tmp/goui-button-groups-ddl7s1_4；
  远端原始记录位于各自 Temp/goui-button-groups-20261026-ddl7s1_4。保留中间失败
  和旧版 overlay 复现；最终库源码逐字节核对，窗口入口的最后调整单独编译运行。
  未将其他工作区文件纳入提交，未推送或发布；本轮桌面操作影响了指针和焦点。

## MenuButton 键盘与静止指针（2026-10-26）

- [x] Windows 原生桌面复现：左右键切换后，系统因弹窗显隐重发同位置移动或
  Enter／Leave，导致菜单又跳回指针下的按钮。按钮记录最近 owner 坐标，
  连续重复位置及同坐标 Crossing 不覆盖键盘选择；实际离开、再次进入、真实
  移动和控制器 Reset 仍重新判定。复用 MotionEventController，Window 无菜单特例。
- [x] 旧版 overlay 的重复移动回归失败；仅过滤移动的中间版 overlay 又在同坐标
  Crossing 回归失败。修正后正常 Window.DispatchEvent 覆盖静止、同按钮内移动、
  假 Crossing、真实离开再进入，未移除断言或改变输入路径。
- [x] Linux 完整功能副本 GOUI 2527 PASS、10 SKIP，SourceView 519 PASS；
  相关 race、普通 vet、Windows amd64／macOS arm64 全仓交叉构建通过。
  两端相关 GUI 各 327 PASS、绑定／主题／Demo 各 744 PASS，SourceView 各
  519 PASS。Windows Direct2D 150% 真实操作持续观察键盘选择保持，再移动
  1 像素才恢复跟随；实际外部按钮、最新动作、Esc／Tab、亮暗和关闭另随窗口记录。

## MenuButtonGroup 命令式与声明式接入（2026-10-26）

- [x] 新增 gui.MenuButtonGroup／NewMenuButtonGroup 和按钮 Group／SetGroup；组仅
  保存身份，不持有成员、布局、窗口或弹窗。活动查询复用 Window.Popovers，限定
  同一 Widget Root；键盘顺序来自实际树。成员对象不依赖声明构造顺序。
- [x] MenuButton 使用非模态 PopoverMenu，按钮保留 owner 逻辑焦点；开启后正常
  Motion 切换同组菜单，左右循环，上下／Home／End／Enter／Space 转发到菜单。
  Tab 关闭并继续导航，空闲悬停不打开，外部普通按钮点击关闭并执行一次。
- [x] 公开 Opened／Open／Close 和 ConnectOpenError；同步错误直接返回，输入
  错误只通知一次。切换和 Closed／OpenError 回调检查修订、生命周期、组、Root
  和显示代次，不用清空信号掩盖回调销毁，也不吞掉真实 Closed。
- [x] ui.MenuButtonGroup("id", child) 复用 ComposeBase／ObjectView；Group("id")
  查找最近同名对象祖先，缺失／类型错误为配置错误，不产生包装 Widget，不向
  Root 或 BuildContext 添加具体控件分支。覆盖同名分支、单成员及整组移交、
  失败回滚和释放；模型复用时动作读取最新声明闭包，卸载断开并清空引用。
- [x] Basic／Modern（含 Primary／Flat）提供独立 expanded 部件；语义保留正常
  Button 角色及 Click，增加 MenuButtonInfo 的 HasMenu／Opened／Grouped。
- [x] 安装 MenuModel 不比较接口值，支持切片等不可比较实现，显式 SetMenu 可
  重新安装同一模型。旧生产文件 overlay 下，切片型模型回归触发比较 panic；
  修正后安装、更新、导航和重开均通过。UI 只在结构变化时重新安装模型。
- [x] 仅从组功能暂存索引导出源码，关闭工作区执行
  `go test -json ./gui ./ui ./widgets/... ./theme/... -count=1`，1678 PASS、
  0 FAIL、0 SKIP。完整候选的本机全仓、race、vet 和两端相关测试也已通过；
  Demo／原生窗口和完整验收见后续专项记录。具体行为及参考依据已同步
  DesignMenuButtonGroup／DesignPopup、Menu／UI 设计和 AI 使用参考。

## Popover 非模态输入与自动关闭（2026-10-26）

- [x] 将 Modal 的输入独占与 AutoDismiss 的关闭请求分开；AutoDismiss 默认 false，
  菜单呈现器和 DropDown 及已有菜单式窗口用例显式启用。非模态外部点击关闭后
  继续原事件，锚点属于内部区域；回调替换根、命中目标、显示新面或销毁时停止。
- [x] 可见非模态面接受明确的 DispatchEvent(KeyEvent)，不增加自动键盘目标；
  模态输入仍检查归属，CommitText／原生 IME 契约保持。Window 只处理通用面，
  不识别 MenuButton 或具体组。旧面不能撤销新模态登记；Show／Hide／释放重入
  检查原生资源、生命周期和当前输入归属。
- [x] 真实 X11 输入发现非模态 Bottom 的透明阴影留白会挡住锚点按钮，已在通用
  定位中裁去锚点侧留白，保持主体贴边及其余阴影；上下退避和原生取整复用该侧。
  旧生产文件 overlay 下，上下两项原生尺寸回归均失败；修正后通过。
- [x] Linux amd64／Go 1.25.8：仅从本次暂存索引导出独立源码，关闭工作区执行
  `go test -json ./gui ./ui ./widgets/... -count=1`，1590 PASS、0 FAIL、0 SKIP。
  单独提交通用能力及调用者迁移，MenuButtonGroup 接入和窗口验收另项记录。

## CheckButtonGroup 命名统一（2026-10-26）

- [x] 将命令式 CheckGroup／NewCheckGroup 和声明式 CheckGroup／CheckGroupView
  统一为 CheckButtonGroup／NewCheckButtonGroup／CheckButtonGroupView，明确只服务
  于 CheckButton；按钮的 Group／SetGroup 及声明式 Group(string) 保持原名。
  互斥、状态、信号、对象声明和移交行为不变，不保留旧名别名。
- [x] 同步 Demo、现有包内与窗口测试、设计及 AI 使用参考；声明文件更名为
  widgets/ui/check_button_group.go。SourceView 命令式示例同步使用新构造器。
  未跟踪 example/temp 只迁移必要引用，不纳入提交。下方历史记录保留当时 API 名。
- [x] Linux amd64／Go 1.25.8：仓库外两仓已跟踪源码副本的全仓测试，GOUI
  2487 PASS、10 SKIP，SourceView 519 PASS、0 SKIP；相关 ui／widgets／Demo
  race 与普通 vet 通过。独立 Xvnc／Xfwm4 的 Software 100%／OpenGL 200%
  真实 XTest 各 26 项断言与最终释放通过。
- [x] macOS 15.7.7 arm64／Go 1.24.9、Windows 10 amd64／Go 1.25.8：
  ui、widgets/...、Demo 各 663 项测试及 SourceView 全仓 519 项测试均通过，
  无失败或跳过。两端 150% 请求 Software／Direct2D 的原生窗口，经远端
  Computer Use 各核对初始、互斥选择、按钮组及 Rebuild 后的四次状态／身份
  断言和截图；Windows 正常关闭、DESTROY PASS、进程退出码 0。
- [ ] macOS 在关闭测试窗口时 VNC 报 CONNECT_FAILED，恢复一次仍失败；
  SSH 正常，已终止本轮自有进程清理窗口。正常关闭与最终析构不算通过，
  前述已完成的操作断言保留。Windows 首次日志汇总使用默认 ANSI 失败，
  改为明确 UTF-8 解析原始成功日志后通过，未修改产品代码或断言。

验证副本及本机日志、截图在 `/tmp/goui-button-groups-ddl7s1_4`；远端各自的
`Temp/goui-button-groups-20261026-ddl7s1_4` 保存原始日志。改名与使用方迁移
单独提交后再实施 MenuButtonGroup，未推送或发布。独立 X11 供后续本轮验证
继续使用；Windows 专用计划任务已清理，既有远端连接保留。

## 持久组合声明、对象声明与显式 CheckGroup（2026-10-26）

- [x] 基线 GOUI `fd86a2e` 加前节未提交的分组原型，SourceView `89f045e`。
  按确认接口将 View 限定为身份，ComposeView.Build(ctx) 管理组合内容，
  ObjectView.Object／Release 管理明确的对象声明，WidgetView 保留原来的
  Mount／Update／Unmount。WidgetView 与 ComposeView 互斥，删除控件的
  return-self Build 占位方法；ComposeBase 只提供声明 ID。
- [x] 组合节点保留 State、声明父级及内容节点，无内容时也保留对象；实际挂载
  使用零／一个 Widget 输出，不新增占位控件。ID／具体声明类型参与协调，
  空组合占声明位置，GUI 列表跳过无输出节点。更新 Bin、列表和窗口输出，
  排序保留身份；初建失败及回调销毁不会泄漏已创建但尚未挂载的对象。
- [x] 移除此前 ui.BindGroup、Root.groups、node.group 和组专用移交逻辑。
  CheckGroupView 显式创建并拥有 widgets.CheckGroup，成员按 ID 查询最近
  同名对象祖先；缺失／类型错误为配置错误，普通按钮不自动入组。查询不会
  创建对象或读取别的节点私有 State，回调销毁／同 Root 移交后拒绝过期结果。
- [x] 通用 ReparentedView 在完整声明子树移交后、committed 前刷新祖先关联，
  不重新 Mount／Release，不重放旧属性覆盖实际编辑或选择；整组移动保留
  实例，成员移动切换到目标祖先，失败回滚保留原实例。对象在后代清理后释放。
- [x] 回归覆盖身份／State、空内容、恢复／替换、排序、GUI 树无包装、查询
  的上下文／类型／遮蔽、资源释放及异常、完整声明移交、同 Root／跨 Root
  关联、回滚、真实事件产生的选择不被旧声明覆盖。原隐式组原型用例按已移除
  契约改成显式对象用例；Overlay 与重复 ID 两处旧断言调整为声明身份，保留
  对排序复用、输入索引、预检无副作用的验证。未删断言或扩大 skip。
- [x] Demo、独立 CheckButton 窗口、正式自定义组件文档、AI 使用参考及
  SourceView WidgetView 使用方同步。SourceView 原有类型别名及构造器保留；
  只移除两个 WidgetView 的占位 Build，并注明后续 GOUI 版本条件。
- [x] Linux amd64／Go 1.25.8，仓库外完整副本、独立 Xvnc／Xfwm4 中执行
  `GOWORK=off go test -json ./... -count=1`：2819 PASS、15 既有 SKIP、0 FAIL。
  UI／widgets/ui／widgets／Demo 的非缓存 race 通过。原有测试的窗口、剪贴板
  及图片输出限定在独立显示与副本，原仓生成图片未改动。
- [x] 普通 vet 的 28 项诊断来自未跟踪 ui/text_editing_test.go 的 unkeyed
  composite literal，与修改前副本逐项相同；普通 vet 仍记失败。
  `go vet -composites=false` 对 ui、widgets/ui、widgets、Demo 及两个相关
  窗口程序通过。Windows amd64／macOS arm64、CGO=0 全仓编译通过；未执行
  两端原生桌面、Direct2D、硬件 GPU 或真实 IME，不将编译记作原生通过。
- [x] 新增 `tests/window/ui/composition`，以第三方普通对象的信号订阅验证
  完整公开契约。真实 XTest 在 Software 1x／1.5x、OpenGL 2x 各通过 20 项
  断言：引用及对象复用、文字输入与重建、空内容仍保留对象、恢复／替换输出、
  删除／重建对象、订阅断开及最终释放。原 CheckButton Software 1x／OpenGL
  2x 各 26 项交互断言和两组回调中销毁验证通过。
  仓库外只读 1×1 绘图探针另确认实际资源为 software.imageResource／
  opengl.imageResource，PixelScale 为 1／1.5／2；没有用探针提供操作捷径。
- [x] 隔离会话首轮继承宿主 `@im=fcitx` 时 ASCII 输入没有进入字段；改测试
  环境为 `@im=none` 后保留原输入断言通过，未修改产品输入路径或放宽条件。
  保存失败日志；此结果不代表 fcitx／真实输入法已验收。
- [x] SourceView 在同一副本的 go.work 中 `go test ./... -count=1` 通过。
  `GOWORK=off` 在修改前后均因旧 GOUI v0.3.0 缺少 ParagraphLayout／
  ParagraphGeometry、Top64、Projection.Slice 编译失败，独立验证未通过。
  新声明契约同样需要后续 GOUI 发布；未伪造版本、提交机器 replace 或修改
  go.mod。SourceView 依赖升级及独立发布验证留待真实 GOUI 版本可获取后进行。
- [x] [组合声明设计](DesignComposition.md)、UI／CheckButton／自定义组件文档
  更新为实际接口；MenuButtonGroup 文档改为显式 ObjectView 声明，菜单分组
  切换本轮没有实施。

- [x] 交付按组合／对象协调、显式 CheckGroup、WidgetView 占位方法清理、
  MenuButton 分组设计分四批提交。前三批分别导出实际暂存树，在独立 Xvnc／
  Xfwm4 中执行 `GOWORK=off go test -json ./... -count=1`，每批均为
  2487 PASS、10 SKIP、0 FAIL；每批的 Windows amd64／macOS arm64、CGO=0
  全仓编译通过。副本只包含提交内容，未依赖工作区其他未跟踪源码或测试，
  因而测试数与上述完整工作区验收不同。最终源码副本的 ui／widgets/ui／
  widgets／Demo 非缓存 race 及这四包、两个相关窗口程序的普通 vet 均通过。
  未跟踪测试的既有 vet 诊断仍保留在前述工作区验收记录中。

完整源码副本、日志和真实操作脚本位于 `/tmp/goui-compose-s2cnf2bb`，
分批提交的暂存树及测试日志位于 `/tmp/goui-batch-commits-bdmqjivc`。
GOUI 相关改动已分批提交，未推送或更改发布状态；SourceView 改动仍保留在其
工作区。测试窗口正常关闭，两次独立显示均在对应验收结束后关闭。

## CheckButton 声明式命名组与菜单分组设计（2026-10-25）

本节保留上一版隐式命名组原型的验收记录；实现已由上一节的显式对象声明替代。

- [x] 基线 `fd86a2e`，在 `pre-release/v0.4` 修改 CheckButton 的声明式
  Group(string)，命令式 SetGroup(*widgets.CheckGroup) 保持原有对象语义。
  Demo 与现有独立窗口例程同步迁移，不要求 Build 前保存组对象。
- [x] UI 通过通用 BindGroup 按 Root／组类型／名字复用组对象；只保存关联，
  不复制互斥行为。重建采用最新 setter，改名／取消／释放移除旧引用；最后
  一个成员离开时释放组记录。显式跨 Root 移交在完成回调前解析目标组；
  同 Root 移交和失败回滚保留原组身份，无全局组表或具体控件内核分支。
- [x] 新增真实协调器逻辑回归：跨容器同名关联、不同 Root／类型隔离、名字
  与 Widget.ID 独立、重建／排序保留身份、静默同步、键盘互斥、取消／卸载、
  最后成员释放、移交成功与回滚、最新闭包及过期上下文不再创建组，另覆盖
  工厂／旧关联回调销毁和移交目标销毁后停止绑定及提交。原适配器
  替身测试继续覆盖默认值和信号，原组对象输入的断言迁至真实协调与窗口验收。
- [x] 检查 ui、widgets/ui 及 SourceView.ui 的公开输入。TabBar 已通过 viewID
  关联；文本／列表／树／表模型、Document、配色／补全规则和声明描述可独立
  构造；事件后的查询与移交不属于构建前关联问题。本轮未发现第二个同类入口，
  不把全部对象参数改为 ID。详见 [UI 设计](DesignUI.md#23-显式对象声明与祖先关联2026-10-26)。
- [x] Linux amd64／Go 1.25.8，在仓库外完整副本、独立 Xvnc／Xfwm4 环境执行
  `GOWORK=off go test -json ./... -count=1`：2808 PASS、15 既有 SKIP、0 FAIL。
  保留了原有未跟踪测试和跳过条件，测试生成图片和窗口／剪贴板副作用限定在
  副本与独立显示；没有改动原仓已有生成图片。
- [x] `go test -race ./ui ./widgets/ui ./widgets ./example/demo -count=1` 通过。
  普通 `go vet ./ui ./widgets/ui ./widgets ./example/demo ./tests/window/widgets/check_button`
  因未跟踪 ui/text_editing_test.go 的 28 项 unkeyed composite 字面量诊断失败；
  HEAD 干净源码叠加相同未跟踪 UI 测试得到逐项相同诊断，确认为既有问题。
  `go vet -composites=false` 对上述范围通过，不将普通 vet 记作通过。
- [x] 最终原始窗口程序的 Software 1x／OpenGL 2x 真实 XTest 输入，各 26 项
  明确状态断言通过，覆盖组互斥、取消、三态、禁用、子控件竞争、重建、主题、
  Tab／Shift+Tab／Space／Enter 及正常关闭。两种配置另行通过旧成员 Change
  回调内销毁窗口，后续 GUI/UI 通知被正确抑制。仓库外只读绘图探针另外确认
  实际为 software.imageResource／opengl.imageResource，PixelScale 为 1／2。
- [x] `CGO_ENABLED=0` 的 Windows amd64／macOS arm64 `go build ./...` 通过。
  未执行两端原生桌面、Direct2D、硬件 GPU 或混合 DPI；编译不代表这些场景通过。
- [x] SourceView 基线 `bea900d` 在仓库外 go.work 中与本轮 GOUI 联调，
  `go test ./... -count=1` 通过；本任务未修改 SourceView 源码／模块配置。
  验收范围为该基线副本，不包含随后工作区新增的其他变更。此结果不替代
  SourceView 的独立依赖发布验证，本轮没有修改其发布版本或依赖声明。
- [x] [MenuButton 分组设计](DesignMenuButtonGroup.md) 写入命令式组对象、声明式
  组名、开启后悬停切换、混排、owner modal 输入、关闭重入、键盘、样式、快照
  和跨平台验证范围；MenuButton 的实现留在待实施状态，不以子菜单为前置。

日志、截图、完整源码副本及被动探针位于 `/tmp/goui-named-groups-vstc55hk`。
独立测试应用均正常退出，桌面验证后关闭；未修改用户显示会话或发布状态。

## Demo 的 Tooltip 与长文本展示（2026-10-25）

- [x] 基础控件页增加工具提示卡片，覆盖鼠标、Tab、Esc、点击和禁用原因；启用
  开关、亮暗及八语言变化沿现有 Tooltip 生命周期更新，不修改框架 API。
- [x] 文本页增加按需创建的 10000 条记录 JSON 和 1048633 byte 单行 JSON。
  三种样例分别保留模型和历史；Undo／Redo 使用当前编辑器模型。OnChange 更新
  按钮与字节／行／选区统计，避免 Demo 每次编辑经 OnText 提取完整正文。
- [x] 包内断言 JSON 合法性、规模、逻辑行和末尾标记，模型懒创建、独立历史、
  分类／样例切换与八语言变化后的数据归属。11 条新增展示资源均提供八语言。
- [x] Linux amd64／Pango、独立 Xvnc／Xfwm4，真实 XTest 鼠标和键盘：实际
  Software／OpenGL 图像资源 × 100%／150%／200% 六组通过。覆盖提示显示和
  关闭、禁用点击无动作、单行末端点击／输入、工具栏历史、切样例后重做、换行
  编辑／删除、只读、分页保留、多行编辑、窗口宽高及亮暗切换。
- [x] Software 1x 补充八语言的可见 Tooltip 与样例菜单，JSON 字节数保持不变；
  长行自动换行后在中部点击、输入和撤销通过。四次真实窗口尺寸变化后继续在
  单行框输入，均得到更新。操作至被动公开状态观测约 154 ms／60 ms，含 80 ms
  观测调度及轮询，不是单次排版或合成显示耗时，也没有前后基准对照。
- [x] 仓库外 Go overlay 只增加公开状态观测和 1×1 绘图后端探针，不提供输入
  捷径；菜单通过正常键盘路径选择。初次桌面脚本因界面状态早于布局、Popup
  坐标及 4096-byte 快照预览上限而失败，改为等待实际绑定／布局并保留 EOF
  点击、内容和历史断言后通过；未放宽产品断言或修改框架事件路径。
- [x] 最终未加观测代码的 Demo 另行启动，正常 End／Shift+Left／Ctrl+C 复制
  单行 JSON 的最后 12 byte，与生成样例后缀精确一致；正常关闭退出码为 0。
  剪贴板、窗口和合成器副作用限定在独立显示；不读取外部用户文件。
- [x] 最终 `go test -json ./... -count=1`：2801 PASS、15 既有 SKIP、0 FAIL。
  跳过仍为平台人工／环境场景及 macOS 签名项。Demo/resource 的非缓存测试、
  race、vet 通过；仅叠加 Tooltip 变更的基线 overlay 测试也通过。既有 PNG 未变。
- [x] CGO=0 的 Windows amd64／macOS arm64 Demo 最终源码编译通过。
- [ ] Windows／macOS 原生桌面、Direct2D、真实 IME 与混合 DPI 未在本轮执行。
  本轮只完善 Demo；版本、标签、下载链接及发布附件由后续发布流程处理。

## 超长单行的滚动条末端空白（2026-10-25）

- [x] 基线 `2e3633f`。GOUI `example/temp` 使用的 TextView 打开
  `/data/xuyang8/1.json`（157862 byte、无 LF），水平滑块拖到最右端出现整行空白；
  End 又能显示实际末尾。独立回归使用相同系统字体、Native chrome、无编辑器
  frame 的 ScrollView；旧生产文件 overlay 明确失败 `entirely blank text row`。
- [x] 末块不足 4096 byte 时按实际剩余长度估宽，Fenwick 基值与测量替换差额
  同规则。TextView 的长段落宽度使用可替换的标量记录，不再永久保留历史最大估值；
  原生淘汰仍保留尺寸，插删重映射、换行失效和卸载清理有独立断言。
- [x] LayoutVisible 同时通知宽高修正；位于既有水平末端时跟随本次范围收敛，
  普通中间浏览不被拉到末端。固定 W=20/i=10-DIP 测量验证增大／缩小和独立
  宽度总和；旧实现的末块估值及 TextView 最大宽度断言均明确失败。
- [x] 176 MiB 样本又复现 ScrollBar 的单精度乘除丢失末端：760-DIP 轨道、
  `Max=1005020544`，拖到远端仅发 `1005020480`。改为双精度比例后缩放，
  两轴、760/800-DIP 轨道及不同大范围的正常 Window.DispatchEvent 回归通过。
  滑块映射与 TextView 尺寸修正分功能提交，无公共 API 或 typography 改动。
- [x] Linux amd64、Go 1.25.8、独立 Xvnc/Xfwm4、Pango，实际 Software/OpenGL
  图像资源及 100%/150%/200% 应用缩放均有断言：`text_caret -file ... -scrollbar`
  对 155 KiB 样本、640/800-DIP 窗口共 12 组；176 MiB 样本的滚动条和原有
  End 后正向拖选共 12 组，最终 24/24 PASS。新增程序最初仅等尺寸稳定，
  在前缀上下文仍分帧确认时过早断言；改为同一 45 秒截止时间内等待末块，
  仍要求文字核心像素、EOF 点击和稳定偏移全部成立，保留初次失败日志。
- [x] 同一 temp 例程经仓库外 Go overlay 自动执行原有 Model.SetText 文件加载，
  保留控件树、系统字体和行为，仅增加公开状态日志；此项不声称验收文件对话框。
  XTest 冷启动一步拖到终点、逐步拖到终点均能点击 EOF。末尾正向拖选后正常
  Ctrl+C 得到 15 byte，精确匹配原文件后缀，拖选前后 offset=1266252 不变。
  剪贴板副作用限定在私有显示会话，原文件与未跟踪例程未写入。
- [x] 最终 `go test -json ./... -count=1`：2799 PASS、15 既有 SKIP、0 FAIL；
  跳过仍为 `platform/test` 的 14 个人工/环境场景及 macOS 签名项。
  `go test -race ./gui -count=1`、此前本轮 textedit/ui race、
  `go vet -composites=false ./...` 通过；普通 composites 告警沿用前节已确认限制。
  仅叠加 ScrollBar 修改的基线 overlay 全 gui 测试也通过。
- [x] SourceView 本地工作区全仓测试 516 PASS；两仓 Windows amd64/macOS arm64
  CGO=0 全仓编译通过。SourceView 未修改源码或依赖，不把本地未发布 GOUI 联调
  写成扩展已可独立发布；既有独立依赖缺口仍见扩展验收记录。
- [ ] Windows/macOS 原生桌面、真实 IME 和混合显示器未在本轮验收。远端前缀
  未测部分的全局宽度仍是估计，不因本修复宣称全文精确测量或延迟无上界问题已解决。
  产物及全部初次/最终日志在仓库外；既有 PNG 内容未变，SourceView 工作区未变。

## 超长行拖选的偏移与当前行边界（2026-10-25）

- [x] 在 GOUI `example/temp` 的 TextView 复现：176 MiB 单行文件 End 后正向拖选，
  水平偏移从 `1005022784` 退到 `1005022720`，文字右移 64 DIP，选区停在 EOF 前。
  扩展仓库的同名例程是 SourceView，先前只测扩展例程没有覆盖此路径。
- [x] `5efc894` 统一 textEditor 与 ScrollView 的最大范围计算：先以 float64 相减、
  再向远端转换；未越界轴保持原偏移，正负步进按方向转换避免被大坐标间隔吞掉。
  TextInput 内部偏移和 TextView 的宿主显露复用同一范围，无公开 API 或原生排版改动。
- [x] TextView 的横向自动拖选读取当前显示行已测视觉端点；短行行尾已可见时停止，
  真正长行仍推进。包内正常事件与可控时钟反例在旧实现出现 `offset=50`，修正后
  保持零；TextInput、换行与缺失度量继续遵循共享编辑器契约。
- [x] 原文件的独立 X11／Xvnc／Xfwm4、Linux amd64、Pango，Software／OpenGL ×
  100%／150%／200% × 640／800-DIP 原生窗口，共 12 个末尾拖选组合通过；保留
  原有 32 KiB 换行 caret 回归。修复前原生程序明确失败 `drag moved text`，
  相同实际 XTest 操作修正后偏移不变，复制的 18 字节完整匹配原文件后缀。
- [x] 扩展仓库 `editor/frame` 同时验证 TextView／SourceView 短行及长行拖选，
  两后端 × 三种缩放 × Basic／Modern 共 12 组通过。新增的 TextView 点位最初
  假设 20-DIP 行高导致选错行；改为由两行 ASCII 实际内容高度定位，原断言保留。
- [x] 全仓 `go test -json ./... -count=1`：2792 PASS、15 SKIP、0 FAIL；跳过项是
  `platform/test` 的 14 个人工／原生交互用例及 `cmd/goui` 的 macOS 签名项，
  不计作通过。`go test -race ./gui ./ui ./gui/textedit -count=1` 通过。
  SourceView 全仓另有 516 PASS、0 SKIP、0 FAIL。
- [x] 普通 `go vet ./...` 仍因 29 条既有的未命名字段初始化告警失败，修复前生产
  文件 overlay 得到相同告警；`go vet -composites=false ./...` 通过，不改用户测试。
  两仓 Windows amd64／macOS arm64、CGO=0 全仓编译通过，不代表原生运行。
- [ ] Windows／macOS 原生桌面、真实 IME、混合显示器 DPI 未在本轮验收。
  图片与可执行产物均放仓库外；既有 PNG 哈希未变，两仓未跟踪的 temp 例程未改动。

## Tooltip 交互简化（2026-10-24）

本节更新 10-23 记录中的触发延迟和 Modern 外观。

- [x] 每次触发统一等待 700 ms，移除快速浏览常量、最近显示时间及相关分支。
  首次、切换目标和重新进入均检查 699/700 ms 边界；调整已投递回调取消测试的时间，
  保留原有过期任务断言；GUI 窗口程序的等待时间和两种入口的操作说明同步更新。
- [x] Modern Light / Dark 的 Tooltip 移除阴影，保留圆角和边框；不改动平台、
  按钮命中或通用 Popover 定位。样式回归验证无可见阴影；按钮实际使用 Label 子控件，
  包内覆盖文字及四周留白的目标命中、完整延迟和 Hover 保持。
- [x] 新断言在未修改实现的 `c3868a1` 快照中按预期失败：旧提示在 700 ms 前显示，
  Modern 两种主题仍有阴影。独立 Xvnc :88 / Xfwm4、Pango、Software、应用 150%
  复现底部留白闪烁：旧版 2.5 秒内采样到 28 次 Hover 背景变化。
- [x] 最终组合候选从已跟踪源码冻结到仓库外，Go 1.25.8 / Linux amd64，
  `GOWORK=off go test -json ./... -count=1` 为 2440 PASS、10 既有 SKIP、0 FAIL。
  `go test -race ./gui ./ui ./theme/modern -count=1` 通过，`go vet ./...` 零诊断。
  本轮不纳入用户已有未跟踪测试；全仓既有剪贴板用例仅在独立显示会话执行。
- [x] 固定延迟的独立提交快照另执行 `GOWORK=off go test ./gui ./ui -count=1`，
  两包均通过，未以包含后续样式修改的工作区代替该提交验证。
- [x] 同一独立桌面通过原生鼠标操作／截图验证：Software 150% 的 Basic / Modern
  亮暗分别检查文字中部和四周留白，每处静止三秒；Software 100% / 200%、OpenGL
  150% 补查 Modern 亮暗底部留白。提示均可见，Hover 背景变化均为零。
  采样位于按钮左边内侧 3 DIP、垂直中部的无文字实色区域，读取桌面 RGB，比较相邻
  采样值，零容差；不采样字体、边框或阴影，不使用跨平台金图。
- [x] 更新等待时间后的 GUI 自动窗口程序在上述独立桌面、Software / OpenGL、
  Pango、应用 150% 原生通过：延迟、点击／滚轮、禁用说明、Escape、文字更新、隐藏、
  Tab 焦点及模态切换；日志确认实际使用 Software / OpenGL 后端。
- 初次外部驱动使用 `xdotool windowclose` 直接销毁 X11 窗口，场景检查完成后出现
  进程退出超时；修正驱动为窗口激活后正常 Alt+F4，再验退出码为零。该失败保留，
  不通过更改库生命周期或忽略退出码绕过。
- [x] 两个窗口入口在 Windows amd64 / macOS arm64、CGO_ENABLED=0 下交叉编译通过。
  本轮没有两端原生运行结果；此前 Tooltip 的原生验证不能替代此次修改后的验收。
- [x] 测试窗口和独立 X11 会话已清理，日志、截图、程序和冻结源码均在仓库外。

## Tooltip 提交拆分与声明式手工入口（2026-10-23）

- [x] 在 `feature/tooltip` 将原本地提交分为 GUI 能力与样式、声明式绑定、窗口测试
  三部分，分别维护设计和测试；保留 `backup/tooltip-before-split-a7e525a`，未推送。
  不改动其他分支及已有未跟踪文件，库实现与此前三平台验证的版本一致。
- [x] 增加 `tests/window/ui/tooltip` 手工程序：真实悬停、Tab / Escape、禁用说明、
  点击计数、延迟更新、显式清空、恢复构造默认值、隐藏／卸载、重挂载和三种主题。
  正常声明式协调后断言提示文字、控件身份以及未受控输入的文字和选区；入口注释写明
  操作、逐项预期、平台差异、副作用及复位方式，不以启动或状态断言替代视觉验收。
- [x] 从已跟踪文件及新增手工程序冻结源码，Go 1.25.8 / Linux amd64 / Pango，
  独立 Xvnc :87 / Xfwm4。`GOWORK=off go test -json ./... -count=1`
  为 2436 PASS、10 既有 SKIP、0 FAIL；拆分后的 GUI 提交另验 gui / ui / 两主题包，
  声明式提交另验 ui 包，均通过。不纳入用户已有的未跟踪测试或生成物。
- [x] 新程序以 Software / Pango、应用 150% 在该独立桌面实际操作／截图核对：
  普通与禁用提示、清空后不显示、省略后恢复默认值、两秒更新、隐藏／卸载／重挂载、
  Basic / Modern 亮暗、Tab 提示与 Escape、点击仅计数一次。实际输入 `tooltip editing`，
  选中 UTF-8 字节范围 0..4，更新／重建／主题切换／目标卸载重挂后文字与选区保留。
  原生窗口从 1200×840 调整至 1050×780，控件仍可见；正常关闭窗口。
- 独立桌面初次继承 `@im=fcitx` 而未运行 Fcitx，导致没有文字提交；该次输入验证不算
  通过。仅对子进程设置 `XMODIFIERS=@im=none` 后重新完成实际输入及状态检查，
  未修改平台输入实现或宿主输入法配置；用法补充在入口注释。
- [x] 新手工程序 Windows amd64 / macOS arm64、CGO_ENABLED=0 交叉编译通过。
  本轮未在两端原生运行该新入口；此前 GUI Tooltip 的原生运行结果及既有失败见下节。
  本轮没有新增库行为，未重复执行远端全仓测试。屏幕边缘、混合 DPI、其他缩放及
  HeaderBar 拖动未完成独立场景验收，保留为手工检查项。
- [x] 新手工程序 `go vet` 零诊断，窗口及独立 X11 会话已清理；产物在仓库外。
  程序不访问剪贴板，全仓既有剪贴板用例仅在本轮独立显示会话中执行。

## Tooltip（2026-10-23）

- [x] 增加 Widget / WidgetBase.Tooltip、SetTooltip 和声明式共享 `.Tooltip(text)`。
  Name 与提示独立；空值清除，声明式省略恢复挂载默认值。WidgetInfo 保存提示文字，
  可见提示使用 tooltip 角色、实际边界与文字，不声明 Click / Focus 动作。
- [x] GUI 维护每窗口一份会话及单次计时，支持悬停、禁用说明、Tab 导航、连续浏览、
  移动容差、取消、文本更新、卸载及销毁。复用非模态 Popover、Label、样式和工作区定位。
  Basic / Modern 支持独立作用域；没有增加输入穿透或平台接口，没有改动 platform 实现。
  具体契约见 [Tooltip](DesignTooltip.md)。
- [x] 修正并保留回归：Popup 自身的初始 Hidden／失焦不取消锚点会话；
  同坐标的原生 MouseMove 不抢走键盘提示；关闭回调销毁窗口或改变模态目标时停止旧操作。
  嵌套 Popup 的锚点转换只在定位路径执行，保持菜单现有的 Root 局部命中坐标。
- [x] 从已跟踪文件及本轮新增文件冻结到仓库外目录，Go 1.25.8、Linux amd64 / Pango、
  独立 Xvnc :86 / Xfwm4 合成桌面。`GOWORK=off go test -json ./... -count=1`
  为 2436 PASS、10 SKIP、0 FAIL；未修改基线 `d7280cb` 为 2421 PASS、相同 10 SKIP。
  原有测试结果保留，新增 15 个测试／子测试结果。既有跳过包含签名、手工输入及窗口状态项，
  不计为通过。冻结源码避免将已有未跟踪测试、生成图片和临时示例混入本次验证及提交。
- [x] `GOWORK=off go test -race ./gui ./ui ./theme/basic ./theme/modern -count=1` 通过，
  `GOWORK=off go vet ./...` 零诊断。相邻 SourceView 的 `go test ./...` 联调通过，
  未修改 SourceView、依赖版本或工作区配置。最终 Go/module 文件与已测快照逐项哈希一致。
- [x] macOS 15.7.7 arm64 / CoreText、Windows 10 amd64 / DirectWrite，Go 1.25.8、
  GOWORK=off、CGO_ENABLED=0：最终受影响四包 gui / ui / theme/basic / theme/modern
  原生运行各 1186 PASS、0 FAIL、0 SKIP，含上述回归；不以交叉编译替代结果。
- [x] 独立窗口程序 `tests/window/gui/tooltip` 默认保留模拟输入断言，`-inspect`
  在通过后保留窗口，`-manual` 仅提供真实操作，不输出 PASS 或假装执行自动断言。
  Linux Software / OpenGL、Pango、150% 的提交候选自动场景通过；较早候选也验证了
  Software 的 100% / 200%。Mac Software 的早期候选及最终 OpenGL / CoreText、150%
  自动场景通过，远端桌面补查提示、亮暗与点击。Windows RDP 1600×900、系统 DPI 96、
  应用 150%，Software 与 Direct2D 的真实悬停、多行折行、亮暗、禁用说明、Escape、
  按钮点击计数、实际文字输入及 Tab 提示经桌面输入／截图核对。两种后端均正常关闭。
- Windows 自动窗口脚本修复初始化状态后，仍因原生 Popup 显示重新报告真实鼠标位置、
  覆盖脚本模拟坐标而失败；此结果保留为未通过。真实输入和模拟输入共用正常分发路径，
  不丢弃有效移动来让自动脚本通过；本轮该端的实际操作使用明确的 -manual 模式验收。
  屏幕垂直边缘翻转、混合 DPI 跨屏及触摸未补做独立人工场景，不扩大已验收范围。
- 两端全仓原生测试另有已复现的基线失败：Mac 的 TestWindowInteractionCapabilities
  期望 unsupported，实际 unavailable；Windows 的 TestWindowStyle，以及 SSH 会话中的
  TestPopup / TestPopupPainter / TestWindow / TestWindowRequestPaint 未得到 Paint。
  在同版本、同运行条件的未修改源码中逐项复现，未删断言或扩大 skip，也不记作通过。
- 本轮测试窗口、专用 Terminal / console 和独立 X11 会话在完成后清理；未更改安全设置。
  Tooltip 专项不主动读写剪贴板，但远端全仓中的既有 TestClipboard 已执行并覆盖系统
  剪贴板。运行前未备份原值，无法恢复；不能把本轮全仓验证描述为无剪贴板副作用。Windows 启动时一次桌面焦点延迟使部分命令进入已有未保存文本，已用正常
  Undo 撤销并截图核对原内容，未保存用户文件。Terminal / Run 会留下常规启动历史；日志、截图和程序均在仓库外临时目录。
  发布、公证及性能结论不属于本轮验收。

## v0.3.0 正式发布（2026-10-23）

- [x] 修正后的候选 `ab6c753d51307609e4d65e314d0b50acff12fad9` 已推送 main，
  annotated tag `v0.3.0` 的远端 peeled SHA 与其一致；未移动既有标签。
  三平台 Demo 与 cmd/goui 均从该提交的干净 git archive 重建，配置为
  0.3.0 / build 1，Go 1.25.8、GOWORK=off、CGO_ENABLED=0、trimpath、`-s -w`。
- [x] 冻结源码在独立 Xvnc :84 / Xfwm4 下重新执行全仓非缓存测试：2421 项
  通过、10 项既有跳过、零失败；vet 零诊断，模块 verify / tidy -diff 通过。
  三目标全仓构建、原生 GUI / Direct2D 与 race 的结果见下节，相关 Go 源码一致。
- [x] 最终附件经正常桌面输入复验：按钮、语言菜单、文本提交、多行编辑、
  撤销/重做、右键菜单、滚动、SVG Logo、RenderWidget 预览及窗口调整。
  Linux Software/Pango 为独立 2400×1600 桌面、应用 1.5，窗口从 1680×1200
  调整为 1400×980；Windows Direct2D/DirectWrite 为 RDP 1600×900、系统 DPI 96、
  应用 1，验证正常窗口到最大化；macOS OpenGL/CoreText 为原生默认缩放、
  Retina 桌面 / VNC 1650×1050，验证角部调宽高。截图预览保留捕获时的逻辑尺寸。
- [x] macOS 最终候选使用已有 Developer ID 签名、Hardened Runtime 和安全时间戳，
  通过桌面 Terminal 公证一次：`6dfb91be-1981-4bd9-a461-c6fd9922c599`，Accepted。
  装订后由 ditto 生成 ZIP；新目录解压后核对版本、严格签名、票据与 Gatekeeper
  Notarized Developer ID，并用解压后的 app 完成桌面操作。回传哈希一致。
- [x] Windows 最终 PE 的文件/产品版本均为 0.3.0.1，未执行 Authenticode；
  Linux 为 amd64 ELF、仍需系统原生库；macOS 为 arm64 app ZIP。
  最终 ZIP SHA256 为 `53b2f5f365863116d7d18a8c0035938b2389bbc77d8fdf97475656a27c1e51c5`。
  三平台附件、BUILD-INFO.md、SHA256SUMS 共五份，发布页含双语 Release Notes。
- [x] Draft 元数据、大小、digest 与原件一致；下载五份附件逐字节比较通过。
  [正式 Release](https://github.com/golang-gui/goui/releases/tag/v0.3.0) 已公开且为
  Latest、非预发布；公开附件再次下载、四项 SHA256SUMS 及五份原件比较通过。
- [x] 仓库外 GOWORK=off / proxy.golang.org 查询解析到 v0.3.0、来源 SHA 为候选。
  无 replace 的独立消费模块下载、tidy、verify、Image.ContentSize 运行验证以及
  gui/ui/modern 三目标编译通过；未借用 SourceView 本地工作区依赖。
- [x] 中英文 README 下载链接和 Linux chmod 命令更新至实际发布的 v0.3.0。
  本节随文档收尾提交，标签仍固定在冻结候选，不为下载链接重打标签。
- 最终源码、日志、截图、附件与两轮下载保存在
  `/tmp/goui-release-v0.3.0-final-1tvo2xh8`；Mac 公证与 ZIP 在
  `/private/tmp/goui-v0.3.0-final.L6ftFI`。三端 Demo 均已关闭，Windows 退出码 0；
  本次签名 Terminal、独立 X11 / Xfwm4 和传输 HTTP 已关闭，保留原有远端连接。
  Linux 测试剪贴板/图片副作用限于独立桌面和临时源码；未修改系统缩放、钥匙串
  权限、用户未跟踪文件或 SourceView 配置。真实混合 DPI、完整 IME 和所有后端/
  缩放组合未验证；复杂超长段落首次原生排版仍可能阻塞，不宣称这些限制已解决。

## v0.3.0 发布前回归修正（2026-10-23）

- [x] 定位 Windows 调宽偏移：整数 DIP 向下取整后可能落入上一段，旧实现先按
  当前偏移查段落，再误替换原字符锚点。现在先用原字符所属的有效测量验证位置，
  保留仍匹配的锚点；主动滚动仍重新取样。未修改 Typography 或增加平台偏移补偿。
- [x] 新增确定性回归：第一段高 81 DIP，调宽后高 20.25 DIP、宿主偏移为 20；
  旧实现把第二段字节 81 换成第一段字节 0，明确失败。修正后往返宽度及主动滚动
  通过。小数行高替身也修正为 SetSize 后继续保持小数度量，未放宽原生断言。
- [x] Direct2D 改用已有 DeviceContext 的新版渐变集合绑定，显式选择预乘 sRGB
  插值，端点参数仍为 straight alpha；原先四项颜色失败全部消除。新增四分位、
  透明端点、方向及缓存切换回归，不增加 Painter API 或软件替代路径。
- [x] 167 处跨包字面量补字段名；28 条指针诊断改为 typed return/output/native
  struct 字段，原生所有权及 ABI 偏移保留，补 Pango/GLib 回归。不关闭 vet 或
  移动不安全转换来隐藏诊断；依赖仍是已发布 cgo v0.1.1。
- [x] Linux amd64 / Go 1.25.8 / Pango，在干净源码副本及独立 Xvnc :84 / Xfwm4
  下，`GOWORK=off CGO_ENABLED=0 go test -json ./... -count=1`：2421 项通过、
  10 项既有跳过、零失败。`go vet ./...` 零诊断，Linux/Windows/macOS 全仓
  构建通过；锚点、原生指针、Pango 相关 race 通过。
- [x] 同源测试程序在 Windows 10 19045 / amd64 原生运行：gui 包 928 项、
  Direct2D 包 126 项（均含子测试）通过、零跳过和失败；macOS 15.7.7 / arm64
  的 gui 包 928 项通过、零跳过和失败。两端均包括原生连续调宽和新锚点回归。
- [x] Windows / RDP 1600×900 / 系统 DPI 96 / 应用 1.5：正式 alpha 窗口日志确认
  Direct2D，渐变的三个内部位置与独立 CPU 参考图片比较，RGB 最大差为 1/255，
  未超出 2/255 的量化容差；Esc 正常退出、返回 0。不等同于真实系统 150% 或
  全部透明窗口、混合 DPI、IME 场景验收。
- [x] 原有未跟踪测试未纳入提交；新增两个 pointer_linux_test.go 只覆盖本次边界。
  副作用限于独立 Linux 桌面/源码副本及远端专用目录，保留用户会话与 SourceView
  本地配置。日志在 `/tmp/goui-v030-fixes-i2qsbg3p`；Mac 目录为
  `/private/tmp/goui-v030-fixes.wCLLI4`。代码与文档按功能分别提交。
- [x] 已从修正后的提交重新冻结、构建、公证并正式发布，结果见前节；下述首次
  候选的旧附件未用于正式发布。

## v0.3.0 首次候选验证（2026-10-23，已被修正替代）

- [x] Demo 配置为 0.3.0 / build 1，新增 [ReleaseV030](ReleaseV030.md) 升级说明。
  干净快照发现 x/sys 仅由间接依赖使用，同步 require 分类，不改依赖版本。
  候选 `0bdfdc68cd779076664d294df6a00edda8f4f8fe` 已推送 origin/main；
  构建工具与三个 Demo 均来自该提交的 git archive，不包含工作区未跟踪文件。
- [x] Ubuntu 22.04.5 / amd64 / Go 1.25.8，关闭 workspace，使用 CGO_ENABLED=0、
  GOFLAGS=-trimpath、ldflags `-s -w` 构建 Linux amd64、Windows amd64、macOS arm64。
  三目标 doctor、三目标 `go build ./...`、`go mod verify`、`go mod tidy -diff` 通过。
- [x] 独立 Xvnc `:84` / Xfwm4 合成开启，`XMODIFIERS=@im=none`，全仓非缓存
  `go test -json ./... -count=1`：2416 项通过、10 项既有跳过、零失败。
  core/layout/textedit/cmd/goui 及 GUI frame/popup 定向 race 通过。
  全仓 vet 有 195 条既有诊断；与未修改 `006d4e2` 比较，归一化行号后集合相同。
- [x] macOS 15.7.7 / M1，最终包在桌面 Terminal 中通过 Developer ID 签名，
  启用 Hardened Runtime 和安全时间戳。公证仅提交一次，ID
  `a674558e-5cea-46f6-8f5f-226a66762e73`，结果 Accepted。
  装订后由 macOS ditto 生成 ZIP；解压后版本、严格签名、票据及 Gatekeeper
  Notarized Developer ID 均通过。回传 ZIP 的 SHA256 与 Mac 一致。
- [x] 三平台最终分发程序经正常桌面输入验证按钮、文本提交、多行编辑、撤销/重做、
  菜单、滚动、SVG Logo、RenderWidget 预览、窗口调整及关闭。Linux Software/Pango
  使用独立 2400×1600 桌面、应用 1.5；Windows Direct2D/DirectWrite 使用 RDP
  1600×900、应用 1.5、系统 DPI 96；macOS OpenGL/CoreText 使用原生默认缩放、
  内建 Retina 显示器及 VNC 1650×1050。未执行真实混合 DPI 或完整 IME 验收。
- [x] macOS CoreText 原生 raster/navigation/reveal/resize-anchor 及 ScrollView frame
  回归通过。Windows 对应 raster/navigation/reveal/frame 通过，但 resize-anchor
  仍失败，scroll Y 为 1169、期望 1193.7031 DIP；Direct2D 半透明渐变及渐变描边
  在 1/2 倍的四个子项仍失败，RGBA 为 `{64 0 64 128}`、期望 `{32 0 96 128}`。
  同环境、同工具链重新构建未修改 `006d4e2`，两类失败与退出码均完全一致。
  保留断言，不将这些失败写为通过，尚未修复。
- [x] 三份附件、BUILD-INFO、SHA256SUMS 和双语 Release Notes 已生成并本地校验。
  Windows 最终 PE 的 FileVersion/ProductVersion 为 0.3.0.1，未执行 Authenticode。
  Linux ELF 仍需系统原生运行库，macOS ZIP 保留完整签名和票据。
- [x] 维护者要求先修复上述 Windows 失败与 vet 诊断，修正结果见前节；不按
  已知问题直接发布此候选。当时未创建或推送 v0.3.0 标签或 Release。
- 本轮候选未执行标签和公开发布；这些步骤已在上方修正后的最终候选完成。
- 日志、干净源码、产物、截图和 README 补丁保留在
  `/tmp/goui-release-v0.3.0.1tb7bcx1`；Mac 本轮目录为
  `/private/tmp/goui-v0.3.0.guC849`。本轮 Demo、独立 X11、传输 HTTP 和专用
  Terminal 窗口已关闭，保留原有远端连接和用户工作区。激活 Terminal 时曾额外
  打开浏览器空白窗口，未填写凭据、保存文件或修改系统设置。测试剪贴板与图片
  的副作用限于隔离桌面和临时源码；SourceView 的本地 replace 与用户文件未改。

## X11 弹窗分数缩放尺寸（2026-10-22）

- [x] X11 Popup 创建和 SetSize 共用向上取整到物理像素的私有转换，保证能容纳
  请求的 DIP 尺寸；普通 Window、Menu、ScrollView 和公共接口未改动。
  GUI 仍消费实际 SizeEvent。设计见 [DesignPopupPlacement](DesignPopupPlacement.md)。
- [x] Ubuntu 22.04.5 / amd64 / Go 1.25.8 / Pango，在已跟踪源码和本次新增文件
  的临时快照、独立 `:84` 中执行 `GOWORK=off go test -json ./... -count=1`：
  2416 项通过、10 项既有跳过、零失败。X11 尺寸换算、Popover 和菜单相关
  定向 race 通过；SourceView `d5a280a` 的双仓工作区包测试 415 项通过。
- [x] 新增 `tests/window/gui/popup_sizing`，验证创建、放大、缩小、动态标签、
  短菜单无条、显式限高仅纵条、超宽受限菜单双条与滚轮、恢复和重新打开、
  正常键盘激活。Xvnc / Xfwm4 合成开启：Software、OpenGL ×
  1/1.25/1.5/1.75/2 倍共十组通过；OpenGL 使用 Mesa llvmpipe。
- [x] 同一窗口回归加入未修改的 `1d3aebd`，1.5 倍首次创建实际为
  `(226.66667,122.666664)`，小于请求 `(227,123.25)`，断言明确失败；修正后
  实际为 `(227.33333,123.333336)`，无需容差掩盖一物理像素内的真实裁切。
- [x] SourceView 实际菜单需要 `(227,544)` DIP，旧版 1.5 倍实际宽度
  `226.66666`，滚动范围为 `(14.33334,8)`；修正后宽度 `227.33334`，范围
  `(0,0)`。正常 Shift+F10 输入打开的 SourceView 探针在 Software 五种缩放、
  OpenGL 1.5 倍通过。既有 `localization` 在 Software 1.5 倍下八种语言、
  动态标签、键盘动作、重挂载及主题切换通过。
- [x] 重建 SourceView 正式示例，在 Software 1.5 倍下用 XTest 真实鼠标右键
  打开编辑区菜单，完整条目、底部与圆角均可见，无横纵滚动条；正常关闭菜单
  和窗口。截图保存在仓库外临时目录，不以单张截图替代上述几何断言。
- [x] `CGO_ENABLED=0 GOOS=windows GOARCH=amd64` 和
  `GOOS=darwin GOARCH=arm64` 的 gui/platform 与新增窗口程序构建通过；
  Windows/macOS 原生窗口及真实系统/混合 DPI 未执行。
- SourceView `completion -case scroll -auto` 的 Software 1、2 倍通过；1.5 倍
  仍报既有 `panel width changed after paint`。两仓未修改基线已在前轮确认
  同样失败；本次取整修复未消除该失败，未放宽断言或修改补全逻辑。
- 所有全量测试及窗口验证固定到独立 `DISPLAY=:84`。既有平台剪贴板用例的
  写入只发生在该隔离会话；旧图片测试的产物位于临时快照，不纳入用户未跟踪
  文件。SourceView 工作区及本地 replace 未修改，临时二进制、日志、截图均在
  仓库外。验收结束后关闭本次窗口及 X11 会话。

## 滚动编辑区域外框（2026-10-22）

- [x] ScrollView 使用既有 `frame` part 绘制统一外框，稳定预留所有焦点/禁用
  状态的安全内区；视口、两条滚动条和交汇角都在框内。普通滚动容器仍透明。
  不增加公开接口，设计见 [DesignScrollFrame](DesignScrollFrame.md)。
- [x] Basic / Modern 将 TextView 的外框移至宿主，正文无框；同步 Demo、声明式
  文本编辑、窗口用例、接入说明与技能参考。TextInput 保留自身外框；文本尺寸
  窗口测试精确比较正文像素，单独处理外框职责差异和分数 DIP 的几何舍入。
- [x] Ubuntu 22.04.5 / amd64 / Go 1.25.8 / Pango，已跟踪源码与本次新增文件
  的临时快照：`DISPLAY=:84 XMODIFIERS=@im=none GOWORK=off go test -json ./...
  -count=1`，2405 项通过、10 项既有跳过、零失败。ScrollView / frame 定向
  race 通过。把框内布局断言加入未修改 `006d4e2` 后，视口仍为 `(0,0,92,92)`，
  明确失败；修正后视口与两条滚动条都按安全内区布局。
- [x] 独立 Xvnc `:84` / Xfwm4 合成开启，SourceView 的
  `tests/window/editor/frame`：Software 的 Basic / Modern Light / Dark ×
  1/1.5/2 倍九组通过；OpenGL 1.5 倍通过（Mesa llvmpipe）。窗口断言覆盖
  聚焦、滚轮、双轴拖动、禁用、换行、短文本与主题切换。另以 XTest 实际点击、
  滚轮、拖动、1350×780 物理窗口调整和截图检查 150% 的框、圆角与条位置。
- [x] `tests/window/gui/text_sizing` 在 Software 1/1.5/2 倍通过；
  `text_caret` 在 1.5 倍通过，既有 32768 字节光标操作未重复原生排版。
- [x] `CGO_ENABLED=0 GOOS=windows GOARCH=amd64` 和
  `GOOS=darwin GOARCH=arm64` 的 gui/ui/theme/Demo 构建通过；不是原生运行验收。
- 一轮全量测试曾误继承默认 `DISPLAY=:3.0`，既有平台用例写入了该会话的
  CLIPBOARD；未掌握运行前内容，无法恢复。随后固定到隔离 `:84` 重新全量
  验证。最终窗口测试不访问系统剪贴板；快照测试写出的旧测试图片位于临时
  快照内。未纳入用户未跟踪文件，Windows/macOS 原生及混合 DPI 未执行。

## Image 内容尺寸与 Demo HiDPI（2026-10-22）

- [x] 保留默认像素宽高作为 DIP 的行为，新增 gui/ui 显式 ContentSize；尺寸变化
  复用像素资源，声明式删除 modifier 恢复默认。设计见 [DesignImage](DesignImage.md)。
- [x] Demo 横版 Logo 保留 SVG，按实际绘制尺寸与 PixelScale 缓存原色图片；
  RenderWidget 预览显式使用捕获时的 DIP 尺寸，详见 [DesignDemo](DesignDemo.md)。
- [x] 基线 `a8eafef` 加本轮指定文件的干净快照，Linux amd64 / Go 1.25.8 / 独立
  Xvnc/Xfwm4：`GOWORK=off go test -json ./... -count=1`，2396 项通过、10 项既有
  跳过、零失败。相关 gui/ui/Demo 的定向测试及 race 通过；原有窗口/图片测试的
  副作用限于快照与隔离桌面，未纳入用户未跟踪文件。
- [x] 保留 Image 默认行为断言；新回归覆盖 1x/1.25x/1.5x/2x。临时 overlay
  恢复旧 DrawImage 参数时，截图预览回归在 1.25x 的独立蓝色色块位置失败，
  实际得到红色；恢复修正后通过。SVG 上传分辨率、原色、缓存复用、替换、隔离、
  释放、失败重试、隐藏、预算和窄分配场景通过。
- [x] Linux Xvnc/Xfwm4，Software 及 OpenGL 配置（llvmpipe），应用缩放 1.5：
  经正常输入点击图形页与 RenderWidget，Logo 清晰，预览大小和图形位置对应。
  同环境旧版/新版 Logo 截图对照确认原固定低分辨率位图的模糊已改善；OpenGL
  配置下另检查深色 Logo 原色。窗口均正常关闭，不使用 DevServer。
- [x] Windows 10 19045 amd64 / Go 1.24.0：同源快照的相关 Image、Root Image、
  Wordmark、Demo Logo 定向测试通过，ui/Demo 全包测试及 Demo 原生构建通过。
  Direct2D、RDP 1600×900 下实际点击与滚动检查 Logo 和截图预览，尺寸对应。
  会话实际 SystemDpi/WindowDpi 为 96，使用 `GOUI_PLAT_SCALE=1.5`；不修改系统
  缩放，不把这次配置缩放验证写成系统 150% 或真实混合 DPI 验收。
- Windows 扩大执行 `go test ./gui ./ui ./example/demo/... ./platform/graphics/direct2d
  -count=1` 失败：`TestTextViewDirectWriteResizeAnchor` 和
  `TestPremultipliedNativeColors` 的 gradient/stroke-gradient 四个子项失败。
  未修改基线同环境定向重跑得到完全相同的偏移和颜色值，不属于本轮新增失败；
  保留断言并记录，不改动这些无关能力。
- `go vet ./gui ./ui ./example/demo/...` 在基线及修正快照均有 139 条既有 unkeyed
  literal 诊断，归一化行号后诊断集合相同，无新增。本轮不处理既有静态检查问题。
- [x] macOS arm64 `GOWORK=off CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build ./...`
  及 `go test -exec=true ./...` 交叉构建通过，后者只编译而不执行目标测试；
  未执行 macOS 原生桌面、真实系统 150% 或跨屏切换。
- [x] SourceView 临时双仓工作区的 `go test ./...` 通过；没有修改其文件。单独关闭
  工作区时，既有本地 replace 配置提示需要更新 go.mod，未擅自 tidy；双仓联调
  不代替其独立发布依赖验证。
- 二进制、快照、截图与日志保留在仓库外临时目录。Windows 启动时运行对话框出现
  延迟，部分启动命令曾误入原编辑器，已撤销并核对文本及光标恢复；未保存文件。
  本轮不改动 RenderWidget、Icon、动画或平台绘制契约。

## 标准发布流程（2026-10-19）

- [x] 编写 [Release](Release.md)，固定版本／Demo 策略、提交后冻结、干净源码验证、
  三平台构建、macOS 正式签名／公证／最终包核对、Draft、公开下载和模块解析流程。
- [x] 明确标签不可重写、附件修正默认补丁发布、恢复与安全边界；提供命令和逐项记录模板，
  在 AGENTS 与构建打包设计加入入口。不增加生产代码、发布工具、CI 或框架 API。
- [x] 本轮 15 个 Bash 代码块语法、4 个本地文档链接、3 个入口及围栏／空白检查通过；
  从同源构建的 cmd/goui 帮助核对 build/package 参数，三目标 doctor 通过，不计为原生验收。
- [x] 基线 `798a523` 加本轮指定文件的干净快照，Linux amd64 / Go 1.25.8 / 独立
  Xvnc/Xfwm4：`GOWORK=off CGO_ENABLED=0 GOFLAGS=-trimpath go test -json ./... -count=1`
  2207 项通过、10 项既有跳过、0 失败。既有窗口／图片副作用限定在测试桌面与快照。
- 本轮只固化流程并按授权提交、推送文档及上一轮 Demo 版本修正，不创建新版本、
  重写 v0.2.0 标签、再次替换 Release 附件或重新执行远端公证／桌面验收。

## Linux arm64 适配规划（2026-10-15）

- [x] 编写 [PlanLinuxArm64](PlanLinuxArm64.md)，明确沿用 Linux X11 后端、
  no-cgo、glibc 和 Software／OpenGL 边界，不扩展 GUI／UI API。
- [x] 前置检查复现全仓 arm64 构建被 libc `SYS_PIPE`／`SYS_POLL` 阻塞；
  Xlib／GLX／Cairo／Pango／Fontconfig／GLib／GTK 绑定及两绘图包局部交叉编译通过。
  这些不是 ARM64 运行验收，也不表示修复两处调用即完成全部适配。
- [x] 本轮文档链接／围栏／空白检查通过；Linux amd64 隔离工作区快照／桌面中
  全仓非缓存测试 2501 通过、15 项既有跳过、0 失败，不计为 ARM64 验收。
- [ ] 搭建本机 QEMU 完整系统模拟的 Ubuntu 24.04 arm64／X11／VNC 环境。
- [ ] 完成 Pipe2／Poll 最小适配、ABI／离屏回归和客体 Software／OpenGL 桌面验收。
- [ ] 本机最终回归通过后同步支持说明；实体 GPU／真实显示硬件留作后续补充。
- 本轮只写设计与计划，不搭建环境、不修改代码、不提交或更新 Release。

## TextLayout 富文本基础能力补全（2026-10-14）

- [x] 按 [Typography 设计](DesignTypography.md) 完成 CF callbacks 地址与成员生命周期、
  三端字体注册、FontInfo 标准枚举／完整范围替换、Pango run 删除线和三端行内占位。
  诊断、阶段及具体环境的验证证据保留在 [PlanTextLayout](PlanTextLayout.md)。
- [x] 旧 macOS traits 原生崩溃、旧 Pango 混合字号删除线和 macOS 纯空白丢失度量
  均有复现与回归；补 DirectWrite bidiLevel UINT32、COM／delegate／Pango ABI 验证。
- [x] 本机同源隔离桌面全仓非缓存：2501 通过／15 既有跳过／0 失败；相关 race
  通过。Windows amd64／macOS arm64 全仓构建与原生离屏回归通过，具体范围见实施记录。
- [x] Linux arm64 的受影响排版／绑定包构建通过；全仓被既有 libc SYS_PIPE／SYS_POLL
  引用阻断，不计为通过，不扩大修改范围。
- [x] 2026-10-15 macOS 常量加载收敛为 `Const[T]` 的可选 `PVar`／`PAddr`，移除
  `ConstAddress`；加载器／CF 集合原生回归各 10 轮、CoreText 3 轮通过。
  本机隔离全仓 2501 通过／15 既有跳过／0 失败，macOS 全仓构建通过，详见实施记录。
- [x] 占位接口命名收敛为 `SetPlaceholder`／`PlaceholderMetrics`；原生 DirectWrite
  命名及用户调整的文件组织不变。暂存树干净快照全仓 2162 通过／10 既有跳过／
  0 失败，相关 race、Windows／macOS 构建及两端原生回归各 3 轮通过；详见实施记录。
- [x] Typography 代码按用户授权提交为 `d67e89d`；绑定由用户另行提交。本轮将长期
  设计拆分至 DesignTypography，PlanTextLayout 只保留实施／验收记录，不改代码。
- [x] 文档拆分后的链接／锚点、围栏、接口名称及空白检查通过；隔离工作区快照全仓
  2501 通过／15 既有跳过／0 失败。本轮不重跑远端或扩大桌面验收，文档按用户授权提交。
- [ ] 新增能力的真实桌面／系统 DPI／硬件 GPU 验收；本轮不推送或修改 Release。

## 使用方 AI 应用开发 Skill

- [x] 补充 [自定义 Widget／View](CustomWidgetView.md) 的六种方式、外部包示例，
  同步技能独立参考、安装清单和 README；只改文档，不改 gui／ui 生产实现。
- [x] 按 normalizeView 修正 DesignUI 中纯 Build 修饰器传播的旧评估表述，
  明确外层／内层身份、Self、同节点 State 槽、子树协调与销毁职责。
- [x] 本轮从教程直接提取 7 个 Go 代码块到临时外部模块；CGO_ENABLED=0 的
  Linux amd64、Windows amd64、macOS arm64 编译与接口断言通过。
- [x] 外部模块 3 项非缓存逻辑验证通过：组合／扩展 Widget，Surface 父链、
  min／max／父约束、局部 Arrange 和 Snapshot，以及 View Self／委托／子树请求。
- [x] 本机 X11、Software、指定 1x：短暂窗口通过 Window.DispatchEvent 验证
  Counter 最新回调、只连接一次和 Unmount 断开；实际 ui.Run 协调另验证同 ID 复用、
  换 ID 替换、纯 Build 外壳 ID 不传播、Surface 父链与 UnitLabel／Counter 更新。
- 初次临时回调替身验证 `go test -count=1 -v ./custom` 失败（old=0/new=0）：
  未挂载 Widget 的 liveRoot 校验拒绝输入，不能当作示例故障。没有修改框架或
  弱化回调断言，原诊断保留在临时目录；原断言改由真实宿主独立程序验证并通过。
- [x] 既有 UI 构造／Root 相关用例非缓存执行通过；go test ./... 通过（包含缓存），
  技能格式、91 份 Markdown 的本地链接／锚点及围栏检查通过。
- 本轮没有框架源码／测试修改，临时样例与验证程序只放仓库外；已退出两次短暂
  本机窗口。旧 ui_test 例程为原有未跟踪文件，仅作当前工作区参考；本文示例不依赖
  它发布。未执行其他绘图后端、远端桌面或真实多工具安装，不计为三端原生验收。
- [x] 已确认：skills/goui-app 为可独立安装的通用技能，skills/INSTALL.md 为 AI
  执行的统一安装入口；不增加 Agent 适配器、不改使用方 AGENTS、不自动安装依赖。
- [x] 编写入口与应用／构建调试参考，覆盖版本核对、公开 API、更新与生命周期、
  样式／DIP、打包和验证边界；Star 克制提醒、Issue／PR 证据与授权规则。
- [x] 中英文 README 增加一句话安装入口，安装来源、范围、同名保护、检查和
  加载状态明确区分；设计契约即 [安装说明](../skills/INSTALL.md) 和
  [Skill](../skills/goui-app/SKILL.md)，不另建重复设计文档。
- [x] 本机 Linux amd64／Go 1.25.8：quick_validate.py 技能格式检查通过；89 份
  Markdown 的 450 个本地链接／锚点、围栏及新增文件空白检查通过。
- [x] 临时独立模块直接提取两个完整 Go 示例，replace 指向本轮源码；CGO_ENABLED=0
  的 Linux amd64、Windows amd64、macOS arm64 六组构建通过，不计为原生运行验收。
- [x] go test ./... 通过（包含缓存），git diff --check 通过；保留既有 opt-in
  条件和 PNG 原目录输出测试，不把全仓结果称为纯无头或无桌面副作用。
- 不在本机 AI 工具目录安装、不执行真实多工具安装或远端桌面；修改阶段不自动提交。
  后续按用户明确指令提交相关文档，不推送；发布后再验证 main 上的安装入口，
  不将工作区链接存在当作线上已可安装。

## 2026-10-14 文档复核与同步

- [x] 修正登记差异中的旧 API、线程／资源归属、布局与颜色契约；只修改文档。
- [x] 现行专题文档同步 Basic、帧驱动、局部 ID 协调、文件访问、Popover 定位、
  Linux Integrated 安全布局和 Windows 10/11 版本边界。
- [x] 已确认未实现方案与待重新设计／评估方向集中到 Roadmap；已撤销提案只作历史。
- [x] 历史测试、后端／缩放、失败和未覆盖证据保留，不追认成本轮验收。
- [x] 本轮 84 份 Markdown 的本地链接／锚点与代码围栏检查、README SHA-256
  范围保护、git diff --check、go test ./... 通过（包含缓存）；结果见 [文档审查记录](DesignDocumentAudit.md#本轮验证)。
- 本轮不修改源码、测试、README、AGENTS，不执行远端桌面；修改阶段不自动提交，
  随后按用户明确指令将本轮 52 份文档归为 7 个主题提交，不推送。

## 验收缺口与限制的阅读方式

专题设计中最新的带日期结果覆盖对应的旧阶段任务，不覆盖未操作的平台／场景。
例如 Switch／ProgressBar 的 Timer 时代测试保留，但当前驱动是 ConnectFrame；
早期 Position 外框观察与隐藏布局记录已被客户区定位及 TabTransfer §31 替代。
Windows 11 圆角、真实系统／混合 DPI、其他 WM、文本编辑／IME 等遗漏组合仍按
具体设计逐项核对，不能把编译、旧截图或用户“基本通过”扩大为完整矩阵通过。

X11 Clipboard 无 INCR、Popover 无原生 IME、XIM 同步等待的服务退出限制分别见
Clipboard／DesignIME。已有 Xfwm4 未设置初始位置时 Hide/Show 重新定位与 Linux
arm64 构建限制保留在原记录中；本轮未修改实现或复验这些原生问题。

## 原切片记录

<details>
<summary>展开既有实现／验收日志（旧状态不自动成为当前待办）</summary>

以下记录按当时切片保留。以最新专题契约和日期明确的验证范围为准；无日期的
早期计划表已完成项作同步，明确撤销的提案标为历史，不删除有效失败证据。

## 窗口初始居中选项

- [x] Demo 主窗口启用 Center(true)，保留辅助窗与标签拖出定位；现有声明回归及 Demo 设计说明同步。Demo/resource 非缓存测试和全仓测试（部分缓存）通过；按用户要求不重复窗口居中验收。已提交 de44eda，未推送。

- [x] 已确认设计：GUI WindowOptions.Center bool / UI Center(bool)，归一化初始 Size + 既有工作区/定位；隐藏创建时一次执行，显式 SetPosition 可覆盖，不改 Show/平台接口，不增加 owner、启动枚举或预布局。
- [x] GUI/UI 实现、包内尺寸/缺失事件/回退/错误清理/声明式创建约束回归，以及中文独立窗口例程，见 [DesignWindowManagement](DesignWindowManagement.md#explicit-initial-centering)。SkipTaskbar 保留 bool 参数。
- [x] 最终本机全仓 2492 通过/15 既有跳过/0 失败，无 DISPLAY GUI/UI、race、限定 vet、Windows/macOS 全仓编译；Linux 两后端偏好 × 三 Chrome × 应用 1x/2x 与远端 Win10 Session 1/macOS 的对应窗口定位、显式覆盖、重建/重现及输入验证通过。实际后端 Name 未独立读取，应用缩放不代替真实系统 DPI；完整范围见设计验证记录。代码、包内测试和窗口例程已提交 650f293，未推送；原有未跟踪设计/路线文档及测试索引保留工作区。
- [ ] 本机 Xfwm4 Center=false 的 Hide/Show 重新定位已在旧 HEAD 90bdb83 复现，保留失败断言、记录为既有差异，不在本次扩展平台修改。Windows11、多屏/混合 DPI、其他 WM 和超大窗口未执行。

## macOS 普通窗口默认位置

- [x] 已确认设计：普通窗口原生尺寸初始化后、隐藏状态调用已有 Center 一次；不改 Show、Popup、显式定位、公共 API 或其他平台。
- [x] 原生回归程序在旧代码复现左下角；macOS 15.7.7 arm64 六组 Chrome/应用 1x/2x 几何、OpenGL Native/Integrated 与 Software None 1x 实际输入/拖动、既有 GUI 三模式定位验收通过。
- [x] 本机最终全仓 2481 通过/15 既有跳过/0 失败，限定 race/vet、Windows/macOS 全仓与 Cocoa 测试目标编译通过；验证范围及未覆盖项见 DesignWindowManagement。代码与回归用例已提交 90bdb83，未推送；原有未跟踪设计/路线文档及测试索引保留工作区。

## Demo 辅助窗口示例

- [x] 增加 Native + SkipTaskbar 与 None + Transparent + root BorderBox 两个入口；复用定位、关闭、主题和语言生命周期，保持其他窗口背景隔离。
- [x] BorderBox 显式使用 modern.Card，不改默认无外观；正文可滚动、标题保留，新增说明覆盖八语言，窗口输入不随语言/主题重建。
- [x] 示例配置/控件树、八语言、全仓/race/目标编译及本机 X11 Software/OpenGL 1x 窗口验证；全仓 2481 通过、15 既有跳过、0 失败，详情及验证缺口见 DesignDemo。按用户要求不执行远端桌面；已提交 33e8a84，未推送。

## BorderBox 单子边框容器

- [x] [DesignBorderBox](DesignBorderBox.md)：默认无外观，6 DIP 安全留白，None root 自动命中，其他场景仅装饰布局。
- [x] GUI/UI 薄绑定、Basic/Modern 透明默认规则、包内回归与中文窗口验收程序。
- [x] 本机相关回归/race/vet、两目标全仓编译、Software/OpenGL 指定 1x/2x 桌面与远端 Windows Direct2D/macOS OpenGL 1x 输入/缩放及三模式 -auto 验收；详见 DesignBorderBox 的范围和验证缺口。
- [x] macOS None 既有 isZoomed 状态误报复现并修正，Normal/缩放真实回归通过；不在 GUI 绕过错误状态，不新增原生能力。
- [x] 最终全仓 2474 通过 / 15 既有跳过 / 0 失败；相关 race、限定 vet 与跨平台编译通过。中途未改 Pango 删除线位图偶发失败及单独 count=10 通过的记录保留于 DesignBorderBox，未放宽断言。提交已拆分为 bc181aa（macOS 状态修复）与 971ecb9（BorderBox、相关测试与独立设计），最终文件树与原 0a9e82a 完全一致，go test ./... 再次通过；未推送。

## 普通窗口 SkipTaskbar 创建偏好

- [x] 已确认设计写入 [DesignWindowTaskbar](DesignWindowTaskbar.md)：不引入 Popup 类别、不增加 Options.Position、不改造 Popover，继续 Show 前 SetPosition。
- [x] platform/gui/UI 创建选项贯通与 Chrome 回退透传；Windows TOOLWINDOW 保留激活、Native 客户区大小；X11 初始 EWMH 提示保留 WM 管理；macOS 不改应用 Dock policy。
- [x] 包内回归与独立中文 tests/window/gui/taskbar 验收例程已编写。
- [x] 本机最终全仓 2466 通过/15 既有跳过/0 失败，相关 race、受影响目标及 Windows/macOS 全仓编译通过；完整 vet 的既有告警与限定检查结果记录于 DesignWindowTaskbar。
- [x] Xfwm4、Software/OpenGL 的指定 1x/2x 原生属性与定位通过；本机真实输入/移动/缩放、Windows 10 Direct2D 1x 任务栏/Alt+Tab/输入/定位、macOS 15.7.7 OpenGL 1x Dock/输入/定位及远端新增 GUI/UI 原生测试通过。远端三种 Chrome 的指定自动断言通过；资源已清理，代码/用例/对应设计已提交为 1bac615，未推送。
- [ ] Windows 11、其他 WM/Wayland、混合系统 DPI 及远端其他后端未验收；不把应用缩放或交叉编译当作这些场景通过。

## Basic 完整兜底与 Modern 一行应用

- [x] 已确认设计写入 [DesignThemeFallback](DesignThemeFallback.md)：UI／GUI 不依赖具体 Modern；Basic 作为默认完整外观，自定义样式表仍整体替换。
- [x] GUI／widgets 兜底值迁入 theme/basic，保留 DefaultStyleRules/Sheet 与 widgets/style.Rules 兼容包装；禁用／焦点／独立文本规则按现行值迁移，不采用旧 Basic 副本的缺项。
- [x] modern.FromSettings 使用消费方设置接口，兼容 gui.Settings／ui.Settings；不保存源对象、访问全局 App、连接信号或自动安装主题。
- [x] 默认样式／Software 1x/2x 回归在旧实现复现透明指示器和缺失字体，迁移后通过；补 Basic 独立颜色/几何、恢复 nil、Modern 设置复制/隔离与兼容测试。
- [x] 新增 tests/window/ui/themes 中文窗口验收程序；原 tests/temp 不修改，example/modern 系统默认模式使用新入口。
- [x] 完整表头默认值暴露 TableView 的 Inf 扣减缺陷，仅有限轴扣减边框／表头；高表头四种约束回归在旧实现失败、修正后通过，保留虚拟化上限及单元格完整内容断言。
- [x] Go 1.25.8 Linux amd64：非缓存全仓 2387 通过／15 既有跳过／0 失败，相关 race 通过；Windows amd64／macOS arm64 全仓与相关测试目标编译通过。普通 vet 的既有 composites 警告保留，限定新主题／widgets／例程及关闭该单项后的相关 vet 通过。
- [x] Ubuntu 22.04.5／X11／Xfwm4、Software 与 Mesa llvmpipe OpenGL、应用 1x／2x 四组主题切换、恢复 nil、联动／禁用／Tab／Space／F6 检查通过；原 tests/temp 在 Software 1x／OpenGL 2x 显示正常，未改例程。完整范围见 DesignThemeFallback；未提交，未执行远端桌面。
- [x] Basic 外观方案确认并实现：选中方框／开启开关取消同色描边，Radio 使用同状态实色底与白点，开关采用较柔和固定蓝色；仅 theme/basic 两个生产文件，不改 Modern／Widget／Painter。
- [x] 旧样式复现边缘覆盖超出单次几何预期；新增 Basic 方框／单选／开关边缘回归并沿用既有容差，保留未选中轮廓及 2 DIP 焦点；相关包内测试通过。
- [x] Basic 外观优化：非缓存全仓 2464 通过／15 既有跳过／0 失败、相关 race／限定范围 vet、Windows amd64／macOS arm64 全仓编译通过；本机 Software／OpenGL 各应用 1x／2x 的 Basic 外观、切换／禁用、单选鼠标／键盘、身份与关闭清理通过。范围与自动化重试见 DesignThemeFallback §6.1；未提交。
- [ ] Basic 外观优化的 Windows／macOS 桌面、Direct2D、真实系统 HiDPI 和硬件 GPU 未验收，不以编译替代。

## 桌面启动线程保留

- [x] 在现有 platform.go 的 init 中统一保留启动线程，移除 ui.Run 的重复锁定；不新增生产文件、不创建原生资源、不改变后台投递机制。
- [x] 同步 Platform／GUI／UI 入口注释和 DesignApp／Testing：从 main 创建并运行，Run 返回后不解锁，导入副作用与直接后端调用边界明确。
- [x] 既有 platform/application_test.go 加入真实 main goroutine 的子进程回归；旧实现复现 main 从启动线程迁移。
- [x] Go 1.25.8 Linux amd64：非缓存全仓测试、platform／gui／ui race 通过；本机启动线程回归连续 30 次通过。CGO_ENABLED=0 的 Windows amd64／macOS arm64 全仓构建及 platform 测试目标编译通过。
- [x] 经哈希校验的同源测试目标：Windows 10 19045 x64／macOS 15.7.7 arm64 无窗口线程回归各连续 20 次通过；未启动远端 GUI，不计作真实 AppKit 窗口验收。
- [x] macOS 15.7.7 arm64：OpenGL、应用缩放 1x 的真实 demo 启动、页面切换和原生关闭通过，退出码 0，无主线程异常；用户另行完成验证并确认提交。批量重复启动未执行，不计为独立通过。

## Windows Integrated 版本与客户区尺寸

- [x] 按 ModernWindow 的注册表 Build 查询区分 Windows 10/11，Platform 缓存成功观察；Windows 10 保留 Popup 组合与顶部 1 物理像素，Windows 11 保留 OverlappedWindow 并将顶部非客户区设为 0。
- [x] DWM 扩展、非客户区安装与 FRAMECHANGED 独立于 Style 是否变化；Chrome 查询接受对应实际样式，ControlsRect 仍为空。
- [x] 所有 Chrome 的创建尺寸及最小尺寸均为客户区 DIP；Native 保留标准 AdjustWindowRectExForDpi，Integrated 仅增加自身实际边框；同步公共注释和 DesignWindowChrome。
- [x] Windows 10 桌面发现 Popup 的原生边框为 7 物理像素，而标准 metric 为 8；改为按最终 Style 用 DefWindowProc 计算，随 FRAMECHANGED 设置隐藏窗口最终尺寸，不增加事后搬动或猜测偏移。
- [x] 本机非缓存全仓 2357 通过/15 既有跳过；GUI/UI race；Windows amd64/macOS arm64 全仓构建及测试目标编译通过。既有普通 Windows vet 的 unsafe.Pointer 告警保留，受影响包关闭该单项后的 vet 通过。
- [x] Windows 10 19045 x64 六组无桌面逻辑测试通过；Session 1、系统 DPI 96，Native/None/Integrated 的客户区、最小尺寸、普通/最大化/恢复在渲染 1x/1.25x/2x 通过；Software/Direct2D 1x 的亮暗背景和状态绘制、Software 边缘缩放通过。Session 0 的 Integrated 明确跳过，不计作通过。
- [ ] Windows 10 RDP 下 OpenGL 报 `can not choose useful pixel format`，未完成该后端桌面验收；真实系统 HiDPI、多显示器跨 DPI 未执行。
- [ ] Windows 11 暗色顶部两角、亮暗切换、激活/失活、最大化/恢复、三个绘制后端及真实 DPI 桌面验收。

## README 与发布介绍

- [x] 同步英文首页与中文说明，采用新 Logo 和“用 Go 构建轻量、现代的桌面应用”；突出 no-cgo、无需 GCC、单二进制交付，同时明确运行库和 macOS 包装边界。
- [x] 展示已实现能力、现代样式与原生集成、Go 风格和成熟框架参考，替换过时示例及路线；下载、截图、动图预留明确位置，不伪造发布产物。
- [x] CGO_ENABLED=0 且 CC/CXX 指向不存在路径，示例及 cmd/goui 完整 Demo 的 Windows amd64/macOS arm64/Linux amd64 六项构建通过；裁剪后示例 4.46～4.75 MiB、Demo 8.26～8.56 MiB，注明 Go 1.25.8/参数/工作区和未计入资源。
- [x] Linux Ubuntu 22.04.5 用户空间、Xvnc 1.12/Xfwm4、Mesa 23.2.1 llvmpipe、Software 1x，空目录运行单文件；每应用三轮、每轮预热 5 秒／采样五次，报告 RSS/PSS 中位数与明确范围，不冒充 Go 堆或跨平台数值。宿主 3.10 内核无 smaps_rollup，诊断脚本改为正确汇总 smaps 后获得有效样本，不修改框架。
- [x] 中英文唯一完整示例与已编译源码一致，所有可见本地链接、锚点、三个展示占位及体积／内存数据校验通过；git diff --check 通过。本机隔离桌面 CGO_ENABLED=0 的非缓存 go test -json ./... -count=1：2343 通过、15 既有跳过、0 失败；保留既有测试的原生窗口和图片输出副作用。
- [x] 保留作者的中文 README 修改，仅替换环境变量 TODO：核对缩放覆盖、各平台后端初始化降级、Linux 光标／缩放兼容变量和可选 gui/dev 开关，补 Bash／PowerShell 示例。章节外文本与英文首页未改；Markdown、本地链接和 Bash 语法检查通过，PowerShell 未原生执行。本机隔离 Xvnc/Xfwm4、CGO_ENABLED=0 全仓非缓存复跑 2343 通过／15 既有跳过／0 失败。
- [x] 中文 README 单张截图说明改为 Windows、macOS、Linux / X11 的三个 img 占位，纵向排列、统一宽度 900，图片路径为 doc/images/demo-{windows,macos,linux}.png；保留作者描述、动图占位和英文首页。标签／相对路径及变更范围检查通过；本机隔离 Xvnc/Xfwm4、CGO_ENABLED=0 全仓非缓存复跑 2343 通过／15 既有跳过／0 失败。真实截图尚未提供，不生成替代图片。
- [ ] 发布时补齐 Demo 下载、校验和与真实截图／动图；远端内存与等价应用对比没有实测前不作数值承诺。

## 文件访问凭据与 macOS 沙箱

- [x] FileAccess、Credential/RestoreAccess、三平台选择结果与明确生命周期，见 [DesignFileAccess](DesignFileAccess.md)。
- [x] GUI/UI 保存创建与操作错误，取消保持空结果/nil error；更新例程和替身。
- [x] macOS 原生书签、实际沙箱检测、cmd/goui Entitlements 和签名。
- [x] 本机/远端 macOS 非缓存全仓、相关 race、Windows 受影响包/目标编译及三平台真实桌面通过；macOS 显式 ad-hoc read-write/read-only 沙箱、容器标准目录和跨启动恢复通过。Windows 全仓既有 Direct2D 渐变断言及 Session 0 窗口超时在修改前 HEAD 复现；Linux arm64 既有 libc 编译阻挡、普通 vet 既有 composites、开发证书 SSH 签名失败如实记录，不当作通过。
- [ ] 稳定证书跨更新、真实 HiDPI 与沙箱资源移动/删除的完整桌面验收；不影响已验收基础切片提交。
- [ ] 提权执行单独后续设计，不混入文件凭据。

## 嵌套滚轮消费

- [x] ScrollView 按请求轴范围消费完整滚轮事件，首尾边界不传给外层；无对应范围继续冒泡。TabBar 实际标签/箭头溢出时消费，空白区保持被动；不修改平台输入、通用控制器或事件分发器。见 [DesignScrollLayout](DesignScrollLayout.md#嵌套滚轮消费2026-10-10)。
- [x] 正常派发路径回归先在旧实现复现，再覆盖横/竖/Shift、双轴、边界、小数/零增量、短/空内容和禁用方向；独立窗口例程补长短内层列表与操作说明。
- [x] 全仓非缓存 2245 测试/子测试通过、14 既有跳过；无 DISPLAY 两包测试和 GUI/widgets/UI race、Windows/macOS 测试及例程编译、本机 Xvnc/Xfwm4 实际 Software/OpenGL 各应用 1x/2x 共 36 次真实滚轮偏移检查通过。普通 vet 既有 composites 警告，其他检查通过，见设计验证记录。
- [ ] Windows/macOS 原生桌面、Direct2D、真实 HiDPI/触控板和其他 WM 未执行。
- [x] 本轮确认保留原生 DnD 的外部目标消费行为及系统窗口位置约束；不新增模拟拖放，不给 SetPosition 或 demo 添加主动工作区退避。平台客观差异不以光标或事后搬窗补偿。

## 短菜单最小宽度

- [x] PopoverMenu 主体默认最小 160 DIP，包含内部留白、排除阴影；长内容自然撑宽，工作区硬约束优先。复用 Widget 最小尺寸，不增加样式、UI 或平台接口，见 [DesignPopoverMenuAppearance §5.1](DesignPopoverMenuAppearance.md#51-布局)。
- [x] 包内回归已在旧实现复现过窄问题，修正后覆盖中英文、长文字、约束、阴影、伸缩、无多余滚动条和菜单输入/语义边界。
- [x] 全仓非缓存最后复跑 2202 通过/14 既有跳过，相关 race、Windows/macOS demo/GUI 测试目标编译及本机 X11/Xfwm4 Software/OpenGL 配置 1x/2x 中文短菜单亮暗/点击、2x 长菜单滚动、指定英/德语言变化通过。普通 vet 既有警告、一次 Pango 偶发失败及复测结果见设计验证记录，不将其隐去或改断言。
- [ ] Windows/macOS 原生桌面、Direct2D、真实 HiDPI 未执行。

## Modern 通用样式预设

- [x] Primary 改为主题色实底与显式 PrimaryContent 对比内容；默认无普通描边，保留 6 DIP 圆角／2 DIP 键盘焦点。键盘焦点按最新请求只随模式选灰色：亮色 #414147、暗色 #D8D8DE；鼠标焦点及普通按钮／Flat 不变，不额外内缩，不扩展样式或公共绘制。demo 当前分类改用私有中性选中表面，示例内容同步。
- [x] 最终范围确认后全仓非缓存 2358 通过／15 条件跳过，Modern/demo race 与 Windows amd64／macOS arm64 全仓编译通过；公共焦点绘制及普通按钮／Flat 的原有规则已恢复，结果见 DesignModernPresets。
- [x] Primary 深浅主题色焦点新版全仓非缓存 2358 通过／15 既有条件跳过，Modern/demo race／vet、Windows amd64／macOS arm64 全仓编译通过；style/gui/widgets 的扩展已撤回，具体记录见 DesignModernPresets。
- [x] 用户认可暗色 Primary 焦点；亮色按确认方案柔化为 25% 混合起点／2:1 三态对比，暗色原有 50%／3:1 不变。独立 RGB 断言在旧代码复现过黑，修正后通过；仅调整 Modern 配色、测试与文档。
- [x] 亮色柔化版全仓非缓存 2358 通过／15 既有条件跳过，Modern/demo race／vet 与 Windows amd64／macOS arm64 全仓编译通过；Modern Linux arm64 包编译通过，arm64 示例被既有 libc SYS_PIPE／SYS_POLL 编译问题阻塞，未扩范围，见 DesignModernPresets。
- [x] 亮色柔化方案仍被用户反馈过深，按确认方案改为固定浅灰／深灰焦点。两种模式复用 Primary 已有前景明暗选择，颜色断言在旧代码失败、修正后通过；250 组组合恢复统一 3:1 焦点目标，不修改普通按钮、Flat、TextInput 或绘制实现。
- [x] Primary 中性色焦点全仓非缓存 2358 通过／15 既有条件跳过，Modern/demo race／vet、Windows amd64／macOS arm64 全仓编译及 Modern Linux arm64 包编译通过；style/gui/widgets 无变动，详见 DesignModernPresets。
- [x] 用户未采用中性色效果，按请求恢复普通 Button 默认焦点规则；250 组组合改为验证默认配色一致，保留独立 RGB、整数混合、2 DIP、应用覆盖、实底／文字和内容隔离回归。不改 GUI、普通按钮、Flat 或 TextInput。
- [x] Primary 默认焦点恢复版全仓非缓存 2358 通过／15 既有条件跳过，Modern/demo race／vet、Windows amd64／macOS arm64 全仓编译及 Modern Linux arm64 包编译通过；style/gui/widgets 无变动，详见 DesignModernPresets。
- [x] 按确认方案仅修改 Primary FocusVisible 为模式对应的深灰／浅灰，独立 RGB 回归先在旧实现失败、修改后通过；250 组组合不依赖主题实底或前景，普通按钮、Flat、TextInput 和绘制实现不变。
- [x] Primary 按模式选择焦点灰色版全仓非缓存 2358 通过／15 既有条件跳过，Modern/demo race／vet、Windows amd64／macOS arm64 全仓编译及 Modern Linux arm64 包编译通过；style/gui/widgets 无变动，见 DesignModernPresets。
- [ ] Primary 按模式选择焦点灰色版由用户体验原生外观；本轮不提交。
- [x] 六个具名预设与 demo 集成：Card/Sidebar 表面、完整 Flat 按钮、Warning/Error/Success 前景，见 [DesignModernPresets](DesignModernPresets.md)。
- [x] 包内回归、全仓 2138 通过/14 既有跳过、相关 race/vet、Windows/macOS demo/modern 编译；本机隔离 X11/Xfwm4 Software 1x/OpenGL 请求配置 2x 的亮暗、语义色、Flat 交互/焦点及 demo 展示通过，具体范围见设计验收记录。
- [ ] Windows/macOS 原生桌面、真实 HiDPI 与额外后端/缩放组合未执行；不将编译或应用缩放覆盖算作原生验收。
- [x] Sidebar 独立亮暗背景调整：不修改 Flat/普通按钮/Primary；背景色、表面层次与正文/次要/语义文字对比度回归已编写。
- [x] 本轮全仓、Modern/demo 非缓存测试、相关 race/vet、Windows/macOS Modern 测试目标编译；本机 X11/Xfwm4 Software 1x 亮暗/切页/悬停/按下和截图对照通过。
- [x] 用户已要求提交 Sidebar 调整，按独立功能提交；未重跑远端/其他后端/真实 HiDPI。
- [x] 补齐 demo 五个文件中八处 Card 样式迁移遗漏，保留同名拖放数据格式；回归在旧实现报告八处错误，修正后通过。
- [x] 全仓 2140 通过/14 既有跳过、相关非缓存/race/vet、Windows/macOS demo 编译；本机 X11/Xfwm4 Software 1x 亮暗面板/Dialog/Toast/标签关闭确认/权重/接收区/透明辅助窗口背景与桌面合成采样通过，独立提交。其他后端/原生远端/真实 HiDPI 未执行，见 DesignModernPresets。
- [x] 明确 Modern 整体视觉原则和类别描边契约；Flat 常态/禁用透明无框，悬停/按下统一普通按钮的背景及 1 DIP 描边，独立键盘焦点与应用覆盖保持不变。
- [x] 全仓 2141 通过/14 既有跳过、相关非缓存/race/vet、Windows/macOS 示例与 Modern 测试目标和 Linux arm64 Modern 测试目标编译；本机 X11/Xfwm4 Software 1x 亮暗按钮/菜单按钮/禁用/Tab 焦点及独立背景、1 像素描边、文字位置采样通过。其他后端/原生远端/分数缩放/真实 HiDPI 未执行，见 DesignModernPresets。

## 多语言资源

- [x] 补齐 demo 默认编辑样例、拖放提示/结果、计时及树/列表/表格展示的八语言资源；编辑后按显式归属/模型 Revision 保留数据与历史，表格重置备注恢复跟随，不改框架 API。
- [x] 旧版英文模式复现五处默认文案未翻译；新增八语言、同值赋值、撤销回原文/重做、备注归属/重置、原始拖放数据和文档关闭记录回归通过，操作步骤见 demo README。
- [x] 本轮全仓非缓存 2218 通过/14 既有跳过、例程无 DISPLAY/race/vet、Windows/macOS demo 编译；本机独立 X11/Xfwm4 Software 1x 八语言指定页面/实际输入/历史/备注/列宽/文本拖放及 OpenGL 配置 2x 指定编辑场景通过，范围见 [DesignDemo](DesignDemo.md)。demo 代码、回归和对应设计说明按用户确认独立提交；本清单保留为本地文档。
- [ ] 本轮 Windows/macOS 原生桌面、Direct2D、真实 IME/混合 DPI、跨应用文件拖放和母语校对未执行。
- [x] 独立 mlang、具名 Getter、任意 BCP 47 标签与变化信号；应用 resource 统一文本/图标入口，见 [DesignLocalization](DesignLocalization.md)。
- [x] UI 自动更新与退出清理；编辑菜单实时翻译、窗口控制/标签语义文本；框架首批简中、英、日、韩、德、法、俄、阿拉伯八语言。
- [x] 包内断言、相关 race、全仓 2129 通过/14 既有跳过、Windows amd64/macOS arm64 全仓和相关测试目标编译、本机 Software/OpenGL 配置 1x/2x 八语言窗口自动检查及指定真实输入通过；完整 vet 既有 composites 警告、后端回退与缩放覆盖边界见设计执行记录。
- [x] En/ZhCN/Ja/Ko/De/Fr/Ru/Ar 便利入口及标签一致性测试。
- [x] Settings.Language 三平台首选界面语言、GUI 默认值及 UI 自动协调；Windows/macOS 原生无头查询和系统偏好对照通过，见 [DesignSystemLanguage](DesignSystemLanguage.md)。
- [x] demo 八语言菜单、一次性使用系统语言、234 条具名资源、稳定页面 ID 与原模型更新；全仓 2135 通过/14 既有跳过、相关 race/vet、Windows/macOS 编译、本机四组配置的状态保留与窗口翻译通过。
- [ ] Windows/macOS demo 原生桌面、真实 IME/混合 DPI 与母语人工校对待后续；Linux arm64 全仓编译被既有 libc SYS_PIPE/SYS_POLL 阻断，未扩展本轮范围。格式器和 RTL 布局镜像仍不在承诺内。

## 综合演示例程

- [x] Demo Logo 永远保留原色：独立解析并只暴露原色 d.logo，移除普通图标集合中的 Logo 单色副本；带图标按钮和标签页统一原色，单色示范改用普通文档 SVG。既有标题栏、动画、横版和平台应用图标保持原色，不改 Icon 或 Painter。
- [x] 新增集合隔离／按钮与标签页绑定回归在旧实现失败；修正后展示尺寸与前景色像素回归、例程无桌面/race/vet、全仓非缓存 2357 通过／15 既有跳过、三目标 CGO_ENABLED=0 构建通过。本机 Software 1x／OpenGL 配置 2x 亮暗、主题色、禁用、标签和图形样例检查通过；2x 动画初态／中间／终态通过。未执行 Windows/macOS 原生桌面及 Direct2D，详见 DesignDemo。
- [x] demo 窗口框架紧凑化：24 DIP Logo / 6 DIP 标题栏留白，标题跟随系统正文字号；侧栏移除详细快捷键说明；状态栏最小 28 DIP / 留白 6 DIP，长消息仍换行并自然增高。不改 Modern 或框架接口，设计见 DesignDemo。
- [x] 紧凑化声明回归在旧声明下失败；调整后全仓非缓存 2343 通过/15 既有跳过，例程无 DISPLAY/race/vet、三目标 cmd/goui 构建通过；本机 Software 1x 亮暗/窄窗/德文/18pt/长结果及标题拖动/双击、OpenGL 配置 2x 亮暗/窄窗/短结果通过。未执行远端原生桌面，范围见 DesignDemo。
- [x] demo 采用 `doc/logo` 的用户设计：方形标志用于标题栏，横版用于图形页；原色展示与单色样例分离，资源嵌入且校验与设计源一致，新增 `goui.toml` 复用构建工具。
- [x] logo 副本一致性/原色像素回归、例程无桌面/race/vet、全仓非缓存 2341 通过/15 跳过；`cmd/goui` 构建 Linux amd64、Windows amd64、macOS arm64 demo，本机 Software 1x/OpenGL 配置 2x 亮暗/主题色及仓库外启动观察通过。未安装桌面资源，Windows/macOS 仅交叉构建，完整范围见 DesignDemo。
- [x] 修正动画 logo 错用单色样例：改用 `d.logo`，保留上方单色主题演示；新增动画声明绑定回归，旧声明失败。
- [x] 动画绑定修正后全仓非缓存 2342 通过/15 既有跳过，例程无桌面/race/vet、三目标 `cmd/goui` 重构建；本机 Software 1x/OpenGL 配置 2x 初态/中间帧/终态及亮暗/主题色切换通过，Software 反向回到 32 DIP 通过。未执行远端原生桌面，范围见 DesignDemo。
- [x] `example/demo` 九类场景、Modern 亮暗/主题色、持久模型、操作反馈及中文操作说明；采用既有公开 API，不改框架核心。见 [DesignDemo](DesignDemo.md)。
- [x] 分类离开停止动画/计时器并销毁手工 Popover；菜单遮罩不冒充完整键盘模态，系统操作由点击触发，不自动读写文件。
- [x] 四项包内例程测试、无 DISPLAY、race/vet、全仓（2050 通过/14 个既有跳过）、Windows amd64/macOS arm64 编译及本机指定 Software 1x/2x、OpenGL 配置 1x 场景通过；具体范围见 DesignDemo。
- [ ] Windows/macOS 原生桌面、真实 IME、跨应用拖放、系统对话框/外部打开结果及混合 DPI，本轮未执行，不把编译/应用缩放覆盖当作原生验收。
- [x] 开发遇到的框架使用成本、样式/窗口背景粒度等记录于 [DemoFrameworkNotes](DemoFrameworkNotes.md)，区分事实、契约限制与例程错误，不顺带扩接口。
- [x] 第一轮反馈修复：主体 8 DIP 外侧留白避免滚动条裁剪；排除 Integrated 误触共享透明背景，显式 None 的全局副作用由下一项修复。该轮全仓 2052 通过/14 既有跳过、例程 race/vet、Windows/macOS 编译与本机指定场景通过，历史范围见 DesignDemo。
- [x] 透明 None 背景隔离：补充 Window.StyleName / SetStyleName，透明辅助窗选择独立规则，删除例程全局背景覆盖和关闭恢复逻辑；不改平台/Painter或边缘布局。Software 1x/2x 像素回归、全仓 2055 通过/14 既有跳过、相关 race/vet、Windows/macOS 全仓和测试目标编译、本机 Software 1x/OpenGL 配置 2x 指定桌面场景通过；原生远端未复验，范围见 DesignDemo。
- [x] Linux GUI 自绘 Integrated 布局/绘制安全边界统一：根内容整体进入四边缩放区内侧，HeaderBar 以根布局顶部查询高度、Chrome 计入内容起点；按钮控件和完整窗口右侧距离不变。派生最小尺寸计入边缘，显式 MinSize 保持语义；Native/None、Windows/macOS 原生 Integrated 和 Popover 不自动内缩。此为历史方案，2026-10-28 已由完整布局和最终路径擦除替代。包内、像素与独立窗口验收见 DesignGUIWindowChrome。
- [x] 内缩后的窗口边缘输入：无 Widget 命中时继续派发既有 host controller，普通/禁用/空内容的八方向及回调销毁回归通过。全仓 2072 通过/14 既有跳过、相关 race/vet、Windows/macOS 全仓及 GUI 测试目标编译；本机 Xfwm4 Software 1x/OpenGL 2x 指定场景通过，未执行项见 DesignGUIWindowChrome。
- [x] demo 边缘收敛：删除主体重复的 8 DIP 外侧留白，滚动条贴合 Window 分配的内容边界；保留页面内部和透明 None 外围间距。宽/窄、零/非零起点、完整宽度/命中/Snapshot 回归、例程 race/vet、全仓 2076 通过/14 既有跳过、Windows/macOS 例程编译、本机 Software 1x/OpenGL 配置 2x 滑块/窄窗/最大化恢复通过；原生远端未复验，见 DesignDemo。

## demo 深度体验反馈（功能优先，已实施）

- [x] 九项用户反馈及源码依据记入 [DemoFrameworkNotes §11](DemoFrameworkNotes.md#11-深度体验反馈功能优先的待修复清单)，区分已确认原因、待验证假设与视觉反馈；本轮未改实现、未验收。
- [x] demo 表格各列保存 OnResize 的受控宽度，排序/重建不恢复固定初值；Linux/Windows 实际拖列、排序和 F5 通过。
- [x] 标签关闭确认归各工作区所有，移交/脱离后只在实际所属窗口显示，窗口销毁清理确认；包内及 Linux/macOS 指定窗口验收通过。
- [x] Button/MenuButton 补键盘激活，Tab 仍只负责焦点；禁用、重复键、子控件输入及回调销毁回归通过，三平台原生 Tab + Space/Enter 计数验证通过。
- [x] HeaderBar 识别 DropTarget 的普通指针输入职责，Transferable TabBar 空白可拖窗；Linux/Windows/macOS 实际拖动通过，其他交互控制器仍保守。
- [x] Linux 仅本地对象的 offer 不进入外部客户端，未发 Drop 的结束补 Leave；gedit 上实际脱离和独立原生拒绝目标的 Enter/Motion/Leave 清理通过，正常可移植 offer 不屏蔽。
- [ ] GoLand 指定应用的视觉复验；本轮没有运行 GoLand，不把 gedit 或协议断言算作该应用验收。
- [x] macOS 脱离 Hotspot 按目标 Chrome 控制区计算，GUI 保留原生水平锚点；macOS 非工作区边缘释放定位通过，Linux/Windows 脱离复验。
- [x] 按用户确认的 SplitView/列宽拖动形状跳变修复捕获期间的光标归属；Linux XFixes 和 Windows GetCursorInfo 原生检查通过，结束/取消/隐藏/禁用/移交回归通过。
- [x] TreeView 的 Modern 行选中色与键盘焦点提示调整，子控件显式选择自己的样式；亮暗色独立断言、既有自定义 current 样式及 Linux 外观检查通过。
- [x] TableView Modern 外观与 TreeView 中性选中色阶统一；表头／边框分层，current 转交 FocusVisible，保留应用覆盖及 Cell 填满契约。全仓／相关 race、Windows/macOS 编译、本机 Software/OpenGL 1x/2x 指定场景通过；原生远端未复验，见 DemoFrameworkNotes §13。
- [x] demo 页面滚动视口提供 8 DIP 对称视觉留白；包内分配/快照及 Linux 1x 观察通过，不改变自动安全布局或 HeaderBar/Controls。
- [x] 全仓非缓存 go test ./...、相关七包 race、Windows amd64/macOS arm64 编译及远端 gui/theme/例程包内测试通过；完整配置、边界与工具问题见 DemoFrameworkNotes §12。

## 高频 UI 绑定优化（暂缓）

- [x] 用户确认功能正确优先，候选优化和契约边界记入 [DemoFrameworkNotes §10](DemoFrameworkNotes.md#10-高频-ui-绑定优化记录暂缓实施)，尚无前后性能数据。
- [ ] 功能稳定后再评估标题同值防护、稳定子树线性快速路径及 demo 样式表缓存；不跳过读取外部状态的列表刷新，不改变 State.Set 通知或引入隐式响应式机制。
- [ ] 实施前准备相同环境下的 100/1000 子控件耗时/分配对照及外部重排、模型变化、最新回调的独立正确性断言。

## 普通内容滚动布局

- [x] LinearLayout 自然主轴无界基线、嵌套 Stretch 行列回归；Button/MenuButton 私有单内容居中解耦，保留换行/baseline。
- [x] ScrollBoth/Vertical/Horizontal、UI Direction 薄绑定和默认恢复；双条占位、统一范围/输入/可见请求/嵌套拖放、极小尺寸和虚拟内容回归。
- [x] demo 删除 flowWidget/640 回退，中文窗口例程 `tests/window/gui/scroll_layout`。见 [DesignScrollLayout](DesignScrollLayout.md)。
- [x] 全仓非缓存 2087 通过/14 既有跳过、六包 race、Windows amd64/macOS arm64 全仓编译；本机实际 Software/OpenGL 各应用 1x/2x 四组共 48 次输入/几何检查和正常退出，demo 指定页面复验。完整 vet 的既有 composites 报警、Linux arm64 既有 SYS_PIPE/SYS_POLL 编译问题如实记录；其余 vet 通过。远端桌面/混合 DPI/性能未执行，详见设计执行记录。

## 帧更新与数值动画

- [x] Root.ConnectFrame 被动信号、RequestPaint 合并与单次唤醒；隐藏/释放/销毁取消任务，帧回调先于布局绘制，离屏不推进帧。见 [DesignAnimation](DesignAnimation.md)。
- [x] 独立 animation 泛型数值过渡与自定义插值/曲线；缓存读值、重定向、Stop / Finish、错误与回调重入保护，不依赖 gui。
- [x] Switch / ProgressBar / TabBar 迁移 Root 帧驱动；UI 复用 State 与既有异步更新，新增中文 GUI / UI 窗口例程。
- [x] 全仓、相关 race、Windows amd64 / macOS arm64 编译及远端包内测试；本机 Software / OpenGL 与远端 Windows / macOS 指定 1x/2x 窗口验收通过。Windows 同步 Popup.Show 初轮失败已修复并复验。
- [ ] 原生 vsync、严格同帧 UI 协调、高刷新率、混合 DPI 与额外后端组合不在首版承诺内，验收范围详见 DesignAnimation。

## Widget 统一禁用

- [x] Widget 自身 Enabled / SetEnabled，实际资格通过 gui.IsEnabled 查询；删除 EffectiveEnabled 与实际状态监听，不增加 StateChanged。先提交子树，再清理输入；重新挂接与回调重入保护。见 [DesignWidgetEnabled](DesignWidgetEnabled.md)。
- [x] 输入不穿透、滚轮可交给可用祖先、焦点与 Tab、Widget 快捷键、手势和拖放清理；保留 Focusable 和控制器注册，窗口快捷键与装饰独立。
- [x] Button / MenuButton / 文本编辑禁用、IME 和异步粘贴失效；CheckButton / Switch / DropDown 迁移公共机制，删除重复字段与控制器移除策略。
- [x] Label / Icon 按自身样式解析 Disabled，GUI 兜底、widgets/style 和 Modern 显式规则；公共 UI Enabled modifier、声明移除恢复自身初值、Snapshot 有效状态和动作检查。
- [x] 实际资格变化复用延迟、可合并的 StyleChanged；子树取消与布局调度集中处理，控制器 Reset 通知已有 press/drag 取消。Window/Popover 共用指针状态恢复静止悬停；DropDown 独立弹层先检查所属控件，拒绝失效输入及自定义选项回调。
- [x] 包内回归与中文窗口例程 `tests/window/ui/enabled`；旧控件禁用断言改为保留 Focusable，UI 公共属性覆盖移到真实协调器测试，不以直接调用控件 Update 模拟通用协调。
- [x] 接口收敛后的全仓、六包 race、无 DISPLAY 指定回归及 Windows amd64/macOS arm64 GUI/widgets 测试目标与窗口程序交叉编译通过。
- [x] 接口收敛后本机 Linux/Xfwm4 Software 配置 1x：点击／文字输入、整组拒绝、焦点清理、单项与声明恢复、按住期间禁用再恢复、定时禁用已展开 DropDown、F6 与退出断言通过；最后 IME Reset 重入保护由包内回归覆盖。
- [x] 接口收敛后复验：Linux/Xfwm4 Software／OpenGL 配置各应用 1x／2x 指定场景通过；macOS 15.7.7 arm64 原生 GUI/widgets/UI 指定回归与 OpenGL 配置应用 1x／2x 桌面交互、静止悬停恢复及弹层禁用检查通过，正常退出。具体范围、缩放覆盖值及后端 fallback 限制见 DesignWidgetEnabled。
- [x] 接口收敛前，本机 Linux 的 Software/OpenGL 配置 1x 与 macOS 15.7.7 OpenGL 配置 1x 指定场景通过；只作为历史验证，不替代本轮验收。具体范围见 DesignWidgetEnabled。
- [ ] Windows 原生回归与桌面复验：最新程序仍被 Defender Exploit Guard 拦截（事件 1121），尚未执行，未改防护设置。真实 IME、Retina／混合 DPI、原生 DnD 完整操作及其他后端组合仍需单独验收。

## DropDown

- [x] 弹出选项两侧至少 6 DIP 留白，垂直滚动条独立占列并保留等宽间隔；选项绘制/命中/快照边界一致，宽内容与行回收保持正确。
- [x] 本轮留白修改：全仓 2000 项通过（14 个既有跳过），相关 race/vet、Windows/macOS 目标编译及本机 Linux Xfwm4 Software 1x/OpenGL 2x 长短列表外观、间隔输入、F6 与退出验证通过，结果见 DesignDropDown。
- [x] 留白修改远端复验：Windows 10 19045 Direct2D 配置/macOS 15.7.7 OpenGL 配置，各应用 1x/2x 的长列表留白、勾选、间隔输入、滚动确认和短列表 4→1→4 行无多余滚动条通过；四次 F6/销毁断言通过。缩放覆盖及后端 fallback 的验证边界、退出码记录和工具问题见 DesignDropDown。
- [x] Popover 定位公开为 Placement / SetPlacement（Point / Bottom），删除 ShowBelow；配置与显示分离，菜单 / DropDown 使用公开接口，可见时通过既有布局调度更新。
- [x] 本轮定位接口整理：全仓 1997 个测试/子测试通过（14 个既有跳过）、相关 race、Windows/macOS 目标编译；Linux X11/Xfwm4 Software 1x 下方对齐、主窗口移动后重开、下缘翻转及右缘退避、F6 与正常退出通过，详见 DesignPopupPlacement §5.4。
- [ ] 本轮定位接口整理的 Windows/macOS 菜单及其余定位场景、其他后端/缩放验证；DropDown Bottom 已随留白调整复验，菜单透明降级与模式切换已有包内覆盖，不以此替代未执行的桌面场景。
- [x] widgets 非编辑式单选、索引模型、Selected 信号、浏览 / 确认分离、自定义内容与虚拟化。见 [DesignDropDown](DesignDropDown.md)。
- [x] Popover 通用锚点弹出、正常 Tab 导航；widgets/ui Selected / OnSelected、Item / SelectedItem 薄绑定。
- [x] 显式兜底 / Modern、快照、逻辑 / 样式 / 像素 / UI 测试及中文窗口例程；全仓 1987 个测试 / 子测试通过（14 个既有跳过），相关 race / vet、Windows amd64 / macOS arm64 编译、本机 Software / OpenGL 1x/2x 指定场景通过。
- [x] Windows 10 Direct2D / macOS 15.7.7 OpenGL 1x/2x 指定原生桌面场景验收；macOS 小数高度 Popup 向上对齐物理像素，短列表创建与 Shrink/Reset 尺寸更新、长列表滚动及关闭回归通过，见 DesignDropDown 执行记录。
- [ ] 混合 DPI、真实 Retina 及未覆盖的绘制后端组合后续验收，不以编译或缩放覆盖值替代。

## Switch

- [x] 独立 widgets.Switch 两态、可选 Child、静默 setter／用户 Change；复用点击与水平拖动竞争，未提交位置和状态分离，支持取消及生命周期保护。见 [DesignSwitch](DesignSwitch.md)。
- [x] 120ms 过渡、GUI Timer、快速反向续接、Animated 开关；widgets/ui 薄绑定、显式兜底／Modern、widgets 角色与具名值快照。
- [x] 逻辑／预乘像素／1x/2x／clip／平移与旋转／UI 协调测试，中文窗口例程。
- [x] 外观精简：Modern／兜底改为无描边白色滑块、弱轮廓关闭轨道、开启边框跟随填充及可辨禁用态；尺寸／行为不变。全仓、相关 vet、Windows/macOS 编译及本机 Software/OpenGL 1x/2x 复验通过。
- [x] 全仓 1973 个测试／子测试通过（14 个既有跳过）、相关 race／vet、Windows amd64/macOS arm64 编译；本机 Software/OpenGL 1x/2x、显式兜底、真实动画帧和回调销毁清理验证通过，详见设计文档。
- [x] Windows 10 Direct2D／macOS 15.7.7 OpenGL 远端桌面各 1x/2x 验收：共 108 项状态断言、亮暗／蓝红／悬停按下／禁用／键盘焦点截图及关闭清理通过，详见 DesignSwitch。
- [ ] 硬件 OpenGL 专项、Windows OpenGL 与混合 DPI 待单独验收。
- [x] Modern 开启轨道移除重复的同色描边，保留尺寸、主题色、关闭轮廓和键盘焦点；新增实际控件的独立圆弧覆盖率回归，旧实现明确失败。
- [x] 本轮全仓 2190 通过/14 既有跳过、相关 race/vet、Windows/macOS 窗口与 Modern/widgets 目标和 Linux arm64 Modern 目标编译；本机 X11/Xfwm4 OpenGL/Software 1x/2x 亮暗、按下、禁用、Tab 焦点与 1x 前后独立圆弧采样通过，见 DesignSwitch。
- [ ] 本轮 Direct2D/Windows/macOS 原生桌面、硬件 OpenGL、分数缩放窗口与真实 HiDPI 未复验；不以此前远端通过或本轮编译代替。

## CheckButton

- [x] widgets 三态、显式非拥有互斥组、指示器／按钮外观；不扩展 GUI／平台／Painter。见 [DesignCheckButton](DesignCheckButton.md)。
- [x] widgets/ui 链式声明、显式兜底与 Modern、包内事件／重入／布局／快照／像素／协调测试。
- [x] 中文窗口例程、本机 Software/OpenGL 1x/2x、全仓／race／vet 及 Windows/macOS 编译；回调销毁窗口的原始 GUI 后续连接保护已单独验证。
- [x] 外观统一：按钮式复用普通 Button／Primary 配色，指示器柔和底色与彩色标记，稳定中性轮廓、3 DIP 方框、默认 Padding 6 DIP；例程加入普通按钮对照及布局断言。
- [x] 外观调整后的全仓／race／vet、Windows/macOS 编译和本机 Software/OpenGL 1x/2x 复验；普通按钮对照、填充／边框／2 DIP 键盘提示像素断言及交互通过，详见设计文档。
- [x] 第二轮外观：18 DIP／4 DIP 圆角实色勾选框与白色标记；radio 独立部件、圆环与圆点留白；按钮选中底色加强、最小尺寸跟随字号；例程使用系统字体。
- [x] 第二轮外观：全仓 1951 个测试／子测试通过（14 个既有跳过），相关 vet、Windows/macOS 编译，本机 Software/OpenGL 1x/2x 及显式兜底交互／截图检查通过；系统 Sans 10 字号下普通按钮与 Toggle 尺寸一致。
- [x] 按钮式选中底色改为独立于主题色的中性灰阶，保留勾选／单选外观及 2 DIP 键盘焦点；Modern、显式兜底和相关断言同步。全仓通过，本机 Software 1x／OpenGL 2x 的亮暗、悬停／按下与切换主题色像素检查通过。
- [x] Modern Radio 圆环／圆点复用 CheckBox 三态选中主题色，撤回单独向正文色提亮的 4.5:1 约束；CheckBox 白色标记原约束保留，不改几何、中性底、禁用、控件或绘制接口。独立 RGB 回归先复现、后通过，见 DesignCheckButton。
- [x] 配色统一版全仓非缓存 2373 通过／15 既有条件跳过，相关 race／vet、Windows amd64／macOS arm64 全仓编译及 Modern Linux arm64 包编译通过；style/gui/widgets/platform 无变动，见 DesignCheckButton。
- [x] 用户截图确认两者实际 RGB 相同但视觉仍不协调，已按确认方案将 Modern Radio 改为主题色实心圆底／白色圆点／零描边，禁用选中使用中性实底；未选中、尺寸、焦点、控件与 Painter 不变。独立颜色回归先复现、后通过，白色标记 4.5:1 断言恢复覆盖两种指示器。
- [x] Radio 实底版样式、Software 离屏 1x／2x 像素及相关 race／vet 通过；Windows amd64／macOS arm64 受影响包和例程编译通过，Modern Linux arm64 包编译通过。不改控件实现，仅同步已有 Modern 像素测试的新预期，见 DesignCheckButton。
- [ ] 全仓测试／Windows 与 macOS 全仓编译被工作期间新增的 tests/temp 无参数 NewPopup 调用阻塞：最终 2373 测试／子测试通过、15 既有条件跳过，但临时例程编译失败；未修改该无关文件。原生外观由用户体验，本轮不提交。
- [ ] 额外发现 Linux arm64 编译受既有 libc SYS_PIPE／SYS_POLL 引用阻塞，平台绑定待单独修复。
- [ ] Windows/macOS 原生桌面、Direct2D 与混合 DPI 待单独验收；Switch 不在此切片。

## ProgressBar

- [x] widgets 长条／圆形、确定比例／忙等待；长条单段单向循环、圆形固定 90° 弧段匀速顺时针旋转，复用 gui.App 的逻辑 Timer；不扩展 GUI/Painter／平台接口。见 [DesignProgressBar](DesignProgressBar.md)。
- [x] widgets/style 显式兜底／Modern 中性轨道与主题色、widgets/ui 链式声明、widgets 角色及具名只读 Attributes；忙等待不报告假进度。
- [x] 包内参数、布局、像素、clip／Transform／1x/2x、动画生命周期及 UI 协调针对性测试通过。
- [x] 迁移后 widgets GUI／UI 中文窗口例程、本机 Software／OpenGL 1x/2x 指定场景、全仓／race／相关 vet／Windows/macOS 目标编译通过；环境及验证缺口见设计文档。
- [x] 圆形固定弧段旋转回归及本机 Software／OpenGL 1x/2x 复验通过；全仓／race／相关 vet 及 Windows/macOS 目标编译通过。
- [ ] Windows Direct2D、macOS OpenGL 原生桌面及混合 DPI 待单独验证，不以交叉编译替代。

## 默认 Tab 焦点导航

- [x] 最小设计及实现：复用 Focusable，树前序／反序、宿主内循环，控制器／快捷键消费后兜底；不扩展控件内部键盘行为或 UI API。见 [DesignKeyboardNavigation](DesignKeyboardNavigation.md)。
- [x] Popover 焦点 crossing、模态转发独立消费、隐藏清理；焦点回调移除／重定向／销毁保护及嵌套 ScrollView 滚入回归。
- [x] 旧实现回归失败已复现；针对性及 GUI/UI/widgets 逻辑测试通过，中文窗口例程已编写。
- [x] 本轮全仓：49 个有测试包、1896 个测试/子测试通过，14 个既有人工/opt-in 跳过；GUI/UI/widgets race、无 DISPLAY 新回归、Windows amd64/macOS arm64 GUI 测试目标及窗口程序编译通过。
- [x] 本机 X11/Xfwm4：Software 1x 的导航／输入／跳过／快捷键覆盖／AcceptsTab／Popover／滚动；OpenGL 1x、Software 2x 的导航／Popover／滚动及 F6 状态检查通过。完整范围及环境见 DesignKeyboardNavigation §6，不扩大为全部平台／后端验收。
- [ ] Windows/macOS 原生桌面、Direct2D、IME 与混合 DPI 等组合单独验收，不以编译替代。

## FocusVisible

- [x] Widget 只读提示与 Snapshot、Window/Popover 独立模式；默认 Tab 开启、PointerDown 关闭、程序焦点保留模式；不重复发出 Focused，不增加 UI/平台接口。
- [x] style.FocusVisible 同 Part 继承 Focused；Button/MenuButton 提示独立于 Hover/Pressed 和子样式；初版底色及 1 DIP 边框已验证，当前按可辨性反馈调整为 2 DIP 柔化主题色边框，TextInput 原样。
- [x] 状态/生命周期/消费优先/Popover 隔离、精确样式回退与可扩展边框、1x/2x Software 像素回归；中文 Tab 例程增加 F6 提示检查与 F8 亮暗切换。
- [x] 初版全仓 49 个有测试包、1907 个测试/子测试通过，14 个既有跳过；相关 race、无 DISPLAY 新回归、Windows amd64/macOS arm64 GUI 测试与窗口目标编译通过。
- [x] 初版本机 X11/Xfwm4 Software 1x/OpenGL 1x/Software 2x：键鼠切换、亮暗提示、Popover 指定输入场景与日志/截图采样通过。底色版历史证据、范围及副作用见 DesignKeyboardNavigation §7.1。
- [ ] Windows/macOS 原生桌面、Direct2D、混合 DPI 等未验收；其它键盘导航不在本切片范围。
- [x] 1 DIP 边框新版：GUI 兜底/Modern 规则、四边/内部/圆角像素回归、自定义 FocusVisible 明确覆盖、TextInput 不叠加完成；恢复旧规则的回归失败已复现，不以旧底色版结果代替验收。
- [x] 新版全仓 49 个有测试包、1910 个测试/子测试通过，14 个既有跳过，零失败；相关 race、无 DISPLAY 回归、Windows amd64/macOS arm64 GUI 测试与窗口目标编译通过。
- [x] 新版本机 X11/Xfwm4、Software/OpenGL 的 1x/2x：键鼠切换、亮暗/主题色/Primary、Popover 与布局不变通过；独立截图断言确认边框 1/2 物理像素、内部原底色，OpenGL2x TextInput 保留原 2 DIP 边框。环境、证据、副作用和未验收项见 DesignKeyboardNavigation §7.2。
- [x] 2 DIP 边框调整：两处默认样式规则已改，旧 1 DIP 规则回归失败已复现；四边逐物理像素、0/1/3 DIP 自定义宽度与 TextInput 不叠加回归通过。
- [x] 2 DIP 版全仓 49 个有测试包、1910 个测试/子测试通过、14 个既有跳过；相关 race、无 DISPLAY 回归与 Windows amd64/macOS arm64 GUI 测试及窗口目标编译通过。
- [x] 2 DIP 版本机 X11/Xfwm4、Software/OpenGL 1x/2x 的指定键鼠、亮暗/主题色/Primary、Popover 及布局检查通过；截图独立断言确认边框 2/4 物理像素、内部原底色、TextInput 不叠加。当前范围、证据、副作用和未验收项见 DesignKeyboardNavigation §7.3，不以 1 DIP 历史结果替代。

## 开发规范

- [x] 2026-10-03 收敛 Windows 崩溃修复：恢复普通绘图及 SDK 查询的原调用方式，
  仅保留 WinAPI 8 个窗口/消息入口的 Proc.Call，以及 HitTestPoint 的 BOOL* 签名修正。
  两个消息循环在循环外分配并复用 MSG，每次取消息前清零，Windows 逃逸分析确认在堆上。GetMessage /
  PeekMessage 回归各自隔离缓冲区，增加真实 DispatchMessage 重入；撤回本轮自行新增、
  模拟非真实 GetMetrics 回调的用例，不改既有排版/绘图测试。契约见 DesignConventions。
- [x] 收敛后 Linux amd64 隔离 Xvnc :98 / Xfwm4 / Software 的 `go test ./...` 通过：
  46 个有测试包、1694 个测试/子测试、14 个既有人工/opt-in 跳过，无失败。
  Windows amd64 全仓测试目标编译通过；既有图像测试仍按原规则写图片。
- [x] MSG 每轮清零后重跑同一隔离环境的全仓测试及 Windows amd64 全仓编译通过，
  两个缓冲区仍确认逃逸到堆上；本次未重复受 ASR 阻止的远端桌面验收。
- [x] 收敛并补齐 MSG 清零后的 Windows 10 x64 原生消息重入复测：按用户要求临时
  关闭 Defender 实时防护，等待状态确认关闭后执行哈希一致的新/旧对照。旧绑定以
  `MSG moved during native callback`、退出码 2 失败；修正版 GetMessage、PeekMessage、
  DispatchMessage 及错误/退出契约全部通过、退出码 0。结束恢复原配置，并确认实时
  防护重新开启；不改变 ASR 规则。此为 SSH Session 0 隐藏窗口原生验证，不等于桌面拖动。
- [ ] 收敛后 HitTestPoint 重新验收：dwrite 测试 EXE 已传输、哈希校验一致，此前启动
  被 Defender ASR 1121 拦截；本次只复测消息入口，没有重跑排版测试。产物仍在
  `/tmp/goui-win-msg.hQYVQV`，初轮原生结果保留为历史证据。
- [ ] 收敛后 Windows 桌面快速 Split 拖动复验：RDP Session 1 的最终 split-view.exe
  在 Direct2D / Software 两种启动配置下都返回拒绝访问（启动器退出码 5），未进入窗口
  场景。与前述原生测试同属安全策略阻止启动，未更改策略，也不把已有旧窗口当作验收。

- [x] 初轮修复（调用方式已由以上收敛设计替代）：Windows 快速 Split 拖动崩溃，原生消息回调导致栈上 MSG 地址迁移。
  修正 WinAPI 指针调用边界及同类 SDK 输出/缓冲区传参；保留原生指针、标量和已固定
  OLE 对象的现有路径。消息重入旧绑定对照失败、修正后通过；DirectWrite 回调输出及
  HitTestPoint 的两个 BOOL* 原生测试通过。契约见 DesignConventions 的原生同步回调节。
- [x] 初轮 Linux amd64 隔离 Xvnc :98 / Xfwm4 / Software 全仓测试：46 个有测试包、
  1694 个测试/子测试通过，14 个既有人工/opt-in 跳过；Windows amd64 全仓测试目标编译
  通过，Windows 10 19045 x64 的 6 个 SDK 包共 8 个原生测试通过。消息重入程序在
  SSH Session 0 显式创建隐藏 HWND 验证，不等同于交互桌面验收；既有图像测试仍写文件。
- [x] 初轮 Windows 10 x64、RDP Session 1、Native 1x：Direct2D / Software 持续快速 Split
  拖动及松手后几何断言通过，正常关闭退出码 0。本轮仅修改 Windows SDK，不改 Split
  或 GUI 行为；macOS/Linux 窗口行为不在本轮专项验收范围。
- [ ] 初轮 OpenGL 在当前 RDP 环境无法选择可用像素格式，旧/新程序均启动失败，尚未验收；
  额外 Direct2D / DirectWrite 整包原生测试被 Defender ASR（1121）阻止启动，未通过。
  没有更改安全策略；这不影响前述已执行的 6 个 SDK 包测试结果。详见 DesignSplitView。

- [x] 固化 platform 通用及 Linux/Windows/macOS 目录级 AGENTS.md，根指南增加阅读路由；PlatformDev 改为代码地图与设计/测试入口，移除过期接口副本、能力表和 TODO。本次仅更新文档，不迁移历史实现。
- [x] 规范文档本地链接与空白检查通过；Linux 本机 `go test ./...` 通过（多数包使用缓存，既有图像测试仍按原规则生成文件）。文档变更未重跑三平台编译或桌面场景，不代表新增平台能力验收。

## Widgets · TabBar / TabView

- [x] 2026-10-02 按 TabView 场景收敛拖出：请求携带源内容区 DIP 尺寸，应用添加自身装饰开销；真正的空目标在 Show 前定位、移交，不做隐藏布局或首帧后补定位。撤销 ClientSize/PrepareLayout，拆分 DragFeedback 的中性光标与禁用回弹选项。保留客户区 Position、最终 handled 查询、源隐藏占位和整批 AfterUpdate；补齐嵌套批次及 Show 失败归属回归。见 DesignTabTransfer 第 31 节，覆盖下列第 30 节的旧隐藏布局方案。
- [x] 新方案 Linux 隔离 Xvnc/Xfwm4、Software 1x：Native 拖出及放大源窗口后拖出、Integrated UI 移交/重建/继续编辑/关闭源、Native Esc/模拟准备失败通过。其它后端/2x/混合 DPI、本轮 Windows/macOS 桌面未重验；不沿用旧的精确热点验收。
- [x] 新方案最终全仓测试 46 个有测试包、1672 个测试/子测试通过，零失败，14 个既有人工/opt-in 跳过；gui/widgets/widgets/ui/ui race 及 Windows amd64/macOS arm64 全仓目标编译通过。证据在 /tmp/goui-tab-content.Npzahm；无新远端桌面验收承诺。

- [x] 2026-10-02 远端失败修复：App 在全部窗口树更新后执行 AfterUpdate、显示新窗口，避免旧源声明重建已移交节点；macOS 隐藏 ControlsRect 保留真实按钮占位；Windows OLE 反馈屏蔽 DROPEFFECT_SCROLL 提示位。新增源/目标两种顺序及 SCROLL 回归，旧时序 overlay 确定性复现失败，见 DesignTabTransfer 30.5。
- [x] Windows 10 19045.6466/Direct2D 与 macOS 15.7.7/OpenGL、Integrated 1x 的 UI 拖出/重建/编辑/关闭源通过，原页面/输入框/State 保留。Windows 原生箭头采样、Esc 和 6 个无头 OLE 测试通过；Integrated 逻辑 2x 的隐藏查询及 7 步定位通过。定位例程高度改为 400 DIP 以满足实际内容最小高度，原断言/容差不变；无生产定位补偿。其它后端、多屏/混合 DPI 未执行。
- [x] 本轮最终全仓测试：46 个有测试包、1671 个测试/子测试通过、零失败，14 个既有人工/opt-in 跳过；ui/widgets 相关 race 及 Windows amd64/macOS arm64 全仓测试目标编译通过。远端最终产物传输哈希一致，日志和旧行为回归失败证据在 `/tmp/goui-detach-fix.37sgsr`，见 DesignTabTransfer 30.5。
- [x] **历史、已由第 31 节取代**：2026-10-02 第 30 节尝试 ClientSize／PrepareLayout 隐藏布局；这些接口现已撤销。客户区 Position、最终 handled 查询、源隐藏占位与整批 AfterUpdate 保留；中性光标与取消回弹拆为独立 DragFeedback 配置，不修改原生 Action 或取消结果。
- [x] 客户区/handled 调整后验证：全仓 46 个有测试包、1668 个测试/子测试通过，无失败，14 个既有人工/opt-in 跳过；相关 race 和 Windows amd64/macOS arm64 全仓交叉编译通过。Linux 隔离 Xvnc :98/Xfwm4、显式 Software：None/Native/Integrated 的 1x/逻辑 2x 六组定位（含 Show 前查询）通过；Native/Integrated 1x 标签拖出定位及 Integrated UI 移交/重建/编辑/关闭源通过。Windows/macOS 原生桌面本次未重跑，其它后端、WM、多屏/混合 DPI 仍是缺口。日志与中文步骤见 DesignTabTransfer 30.4。
- [x] 上一版 Linux 隔离 Xvnc :98/Xfwm4、默认 Painter 1x 的 Native/Integrated 拖出与 UI 移交/重建/编辑/关闭源通过；macOS 15.7.7 arm64、默认 Painter 1x Native/Integrated 拖出定位与分步 Esc 取消通过，原生无头拖放测试通过。Windows amd64/macOS arm64 全仓交叉编译通过；全仓测试和相关 race 通过，14 个既有 opt-in/人工测试仍跳过。此为接口统一之前的结果，不替代当前验收。既有图片测试按原规则产生文件，新增产物在仓库外。
- [x] 前一版 Windows 测试 EXE 被 Defender ASR（1121）阻止的记录保留，未改安全策略；本轮最终构建已完成上述原生无头、光标、定位及 UI 交互验证，原缺口按实际范围关闭。工具与中间失败详情见 DesignTabTransfer 第 30 节。

- [x] 2026-10-01 包内测试按职责整理：11 个文件合并为 7 个，集中到 TabView、TabBar、Transfer、Linux 字体度量、共享 helper、UI 协调及 style；58 个测试名称和全部测试／helper 声明内容核对不变，不改生产代码、断言、输入、容差或跳过条件。无 DISPLAY 的 `go test -count=1 ./widgets/...`、race 和随机顺序重复运行通过；隔离 Xvnc :98／Xfwm4 下 `go test -count=1 -json ./...` 通过，14 个既有人工／opt-in 测试仍跳过。Windows amd64／macOS arm64 的 widgets、widgets/ui、widgets/style 测试目标交叉编译通过；本轮未重新进行真实窗口交互验收。日志及临时工具在仓库外 /tmp/goui-tests-organize.fdy0CS。
- [x] 2026-10-01 标签上下文菜单接入并收敛归属：TabBar 信号同步提供 MenuModel，同时管理定位／显示／关闭；共享 TabView 的多个 TabBar 独立提供菜单。nil 或空模型不显示，不内置业务菜单。关闭按钮和菜单统一走 TabView.RequestClose，补齐失效页面保护。
- [x] UI TabBar.ContextMenu 按页面 ID 生成已有 MenuItem 声明，复用通用 ui.Menu 转换；不保留 TabView 菜单入口或覆盖优先级。ContextMenuError 独立反馈，更新／省略／卸载复用既有连接协调。设计与中文窗口操作说明见 DesignTabs 和 tests/window/widgets/tabs。
- [x] 菜单归属调整后重新验证：无 DISPLAY 的 widgets/UI 测试及 race 通过，补齐命令式／声明式多 TabBar 菜单隔离和查询后续回调的卸载／解绑保护；`DISPLAY=:98 XMODIFIERS=@im=none go test -json ./...` 通过，14 个既有人工／opt-in 测试仍跳过。Windows amd64／macOS arm64 的 widgets、widgets/ui 测试目标和 tabs 例程交叉编译通过。Linux 隔离 Xvnc／Xfwm4、Integrated、Software 1x 实际输入验证未选中标签右键、目标页关闭、Esc 和 Shift+F10 通过；日志／截图／二进制在仓库外 /tmp/goui-tabbar-menu.PEtNso。本次归属调整未重新验收 2x、其它后端或 Windows/macOS 桌面。
- [x] 无 DISPLAY 的 widgets/UI 针对性测试及 race 通过；Linux 隔离 Xvnc :97／Xfwm4 下全仓测试通过，无失败；platform/test 中 14 个既有人工／显式 opt-in 场景保持跳过，不计为验收。既有图像测试仍按原规则生成测试输出，本轮新增日志／截图／二进制均放在仓库外。Windows amd64／macOS arm64 的 widgets、widgets/ui 测试目标和 tabs 窗口例程交叉编译通过，不代表原生运行。
- [x] Linux/X11 隔离 Xvnc／Xfwm4、Integrated、显式 Software 1x/逻辑 2x：右键未选中标签不切页，菜单关闭走同一 CloseRequest，Esc 与 Shift+F10 通过；1x 另验关闭按钮区域右键不关闭、菜单切页、空白 Caption 拖动及移动窗口后重开菜单定位。日志／截图位于仓库外 /tmp/goui-tab-menu.g5TIg0；初次快速合成拖动未移动，加入按下／移动间隔后空白 Caption 拖动完成，不改实现或弱化断言。
- [ ] Windows/macOS 原生桌面菜单交互（含 macOS Control-click）及其它后端本轮未验收。物理菜单键未进入现有按键枚举，本轮仅接入 Shift+F10，不扩展平台能力。

- [x] 2026-10-01 UI 身份收敛：ID 在挂载目标内参与匹配，无 ID 按位置；不引入 Key/全局 ID。TabPageView 成为普通节点，去掉页面双向 key 映射和 Coordinator 任意 State 查询；显式移交验证真实 GUI 归属并保留 State/连接，业务更新先于选择通知。见 DesignWidgetIdentity、DesignUI 和 DesignTabTransfer 第 29 节。
- [x] 本轮针对性测试、全仓测试、GUI/UI/widgets race、Windows amd64/macOS arm64 窗口目标编译通过。Linux/X11 隔离 Xvnc/Xfwm4、Software、1x：Native 跨窗移交/重建/编辑/源关闭与 Integrated 同 Root target-first 移交/重建/编辑/源移除通过。初次 Fcitx 环境未完成，改本地 XIM 后完整重跑；快速连续输入缺少 Rebuild 被拒绝，确认转移结束后分步重跑通过，未放宽断言。既有图片测试仍产生文件。
- [ ] 本轮身份重构的 Windows/macOS 原生桌面与其它后端、2x/混合 DPI 未重跑，按需补充；不以交叉编译或历史验收充作本轮通过。

- [x] 推开式拖入占位，复用位置/宽度动画并计入等宽收缩和溢出；源标签在原生 Begin 后隐藏但保留槽和正文；单标签允许移入已有栏，仅禁止未接受后新建窗口。测试和中文窗口例程同步，详见 DesignTabTransfer 第 28 节。
- [x] 本轮全仓测试、widgets race、Windows amd64/macOS arm64 三个标签窗口程序交叉编译通过；本机 X11/Xfwm4、Software、Native、1x 让位/隐藏/取消/单标签移交操作与严格 accepted 通过。远端桌面、其他后端和混合 DPI 本轮未执行。

主要功能已完成并交付；按用户确认，不再穷举边缘条件作为本轮门槛。下列未勾选的
混合 DPI、更多外部目标及生命周期排列为后续补充验证，不表示主要拖出功能尚未实现。

- [x] 按 Testing 整理四个 widgets 窗口例程的中文入口说明：分离主要流程和可选回归，明确初始文本、操作与逐项预期、观察/自动断言边界、平台差异及退出规则；精简 README 索引。不改变参数、运行逻辑或有效断言。
- [x] 例程说明整理验证：四个入口的 `package main` 及后续代码与修改前逐字节一致；Linux 隔离 Xvnc :97 下 `go test ./...`、格式与空白检查通过。未重跑窗口交互或远端验收；既有图片测试仍按原规则产生文件。

- [x] 原生结束证据探针 `tests/window/platform/drag_end`：曾通过 Go trace 与 Windows IDropSourceNotify 核对原生事实；临时诊断现已移除，保留五类目标与取消/销毁/无效启动场景，改用公开事件和结果断言。AppKit CurrentEvent/事件类型/时间绑定为取消判断所需，继续保留。
- [x] Linux/X11、Xfwm4、Software、Native 1x/2x 的接受/无目标/三种拒绝/Esc 共 12 组通过；两组释放后立即移动的物理坐标和 DIP 独立断言通过。全仓测试、探针 race 和 Windows amd64/macOS arm64 目标编译通过；macOS 15.7.7 arm64 无头证据校验通过。既有全仓图片测试仍按原规则运行。
- [x] 2026-09-30 远端真实桌面验证：Windows 10 19045 / Direct2D、macOS 15.7.7 / OpenGL 的同进程与跨进程接受通过；无按下上下文启动失败通过；1x/逻辑 2x 释放点与截图原点独立核对通过。本机 `go test ./...` 通过；仅恢复 macOS 三个 framework 导入，未修改行为。详见 [远端证据](DesignTabTransfer.md#103-windows--macos-远端桌面验证2026-09-30)。
- [x] 参考 GTK 4.20.0、Qt 6.8.3、libadwaita 1.7.0 与 Firefox Cocoa 实现，调整结束契约为完成动作/已识别取消/未接受，不再要求精确区分所有外部拒绝与无目标。补齐三平台 Position/PositionValid；修复 macOS 取消请求覆盖成功、GUI 同步提交期间 End 重入、X11 最终释放点协商。见 DesignTabTransfer 第 11 节。
- [x] 本轮全仓测试、GUI/结果/探针 race、Windows/macOS 目标编译通过；两端原生无头测试通过。本机隔离 Xvnc/Xfwm4、Software、Native 1x 六组正常输入通过，结束点独立核对通过；初次桌面误插测试文本已撤销，后续改为隔离显示。详见 DesignTabTransfer 第 11.1 节。
- [x] 临时诊断清理：删除三平台 trace、Windows 诊断专用 Notify/GetCursorPos 绑定及 trace 解析器；保留释放点、Esc 与成功提交保护。公开结果回归测试替代解析器测试，Windows 保留 IDropSource 的身份/引用计数/ABI 测试。
- [x] 清理后全仓测试、针对性 race、Windows/macOS 编译和原生无头测试通过；两端 Native 1x（Windows Direct2D、macOS OpenGL）真实桌面正常放下与按住时 Esc 均通过，释放点与截图独立核对通过。Linux 桌面与 2x/混合 DPI 本轮未重跑，详见 DesignTabTransfer 第 12 节。
- [ ] 新结果契约的精确回弹/热点、外部非 GOUI 目标、提交后销毁竞态及混合 DPI 桌面验收；无头测试和编译不代替这些场景。
- [x] Windows 10 19045 amd64 / SSH Session 0 无头运行 Notify ABI、IUnknown 身份、共享引用计数和实际 vtable 测试通过；未启动 HWND/OLE 拖放，不代表 Windows 结束事实验收。
- [x] Linux 1x 另验非输入回调启动失败、按住按钮时程序取消/销毁源窗口；后两者均只有一次取消终态、未观察到释放/Drop。目标已提交后的销毁交错仍未验证。

- [x] UI 定位接入：`App.FindWindow(id)` 借用已挂载 GUI 窗口，复用 Sync；不增加位置声明/窗口包装/缓存，不改原生定位和创建顺序。补充窗口身份、移除/关闭、同 ID 重建、卸载及跨线程/退出测试，新增 `tests/window/ui/window_position` 按钮/快捷键用例；首次显示前定位仍为后续协调切片。
- [x] UI 定位验证：`go test ./...`、`go test -race ./ui` 通过；Windows amd64/macOS arm64 的 UI 包和新窗口用例 `CGO_ENABLED=0 go test -exec=/bin/true` 仅编译通过。Linux/X11、Xfwm4、显式 Software、Native 装饰 1x/2x 经 XTest 键盘/标题栏拖动验证相对定位、工作区重复定位、实际位置查询、手动移动后重建保留位置、移除/同 ID 重建；1x 另验证移动参考窗口不跟随与原生关闭后重建。xwininfo 原生客户区与外框偏移独立核对 200×100 DIP 对应 1x 的 200×100 和 2x 的 400×200 物理像素。仅移动/关闭自建窗口，无系统设置修改；既有全仓图像测试仍按原规则生成文件。Windows/macOS 桌面、多屏/混合 DPI 未验收。
- [x] 跨 TabView/跨窗口与拖出新窗口的最终设计整理至 [DesignTabTransfer](DesignTabTransfer.md)：原页面与 UI childTarget/node 一起移交、应用决定新窗口、复用相对定位，不新增页面所有者/显示器模型。本项仅为设计完成
- [x] 已获胜 DragEventController 通过 DragSource.Begin 同步接管原生 DnD，修复首次跨阈值 Move 丢失；Motion.Local 限时借用应用内对象。Linux/Windows/macOS Native 1x 接受与 Esc 通过，详见 DesignTabTransfer 第 13 节（包含失败记录与时序限制）
- [x] 命令式 TabView.TransferPage、TabBar 显式 Transferable、插入标记与目标接收；保留原页面/输入框与正常 Mount 生命周期。三平台 Native 1x 跨窗口接受、取消及成功后源窗口销毁通过；全仓/race/Windows/macOS 目标编译通过
- [x] 命令式 ConnectDetachRequest + 一次性 TransferTo/Cancel：检查未接受、取消/错误、位置有效性、实际本地 Drop 与原页面归属；应用准备新窗口/正常布局/定位后才提交，失败保留源页面。三平台 Native 1x 拖出、Esc 和准备失败通过，Linux 另验逻辑 2x；全仓/race/目标编译通过，见 DesignTabTransfer 第 14 节
- [x] 本地协商拒绝保护：三平台 Result.LocalTarget 记录最终命中的本进程注册拖放窗口，与 GUI LocalDrop 分开；TabBar 不因该窗口拒绝且未发送 Drop 而误发拖出请求。三平台 Native 1x 拒绝保留源页、经过拒绝目标后离开再拖出均通过，详见 DesignTabTransfer 第 17 节
- [ ] 更多转移生命周期/通知销毁交错与失败恢复回归；Integrated 同 Root 的其他协调顺序、远端 2x 与真实混合 DPI 桌面组合验收
- [x] Integrated 多栏组合：命令式同 View 多栏中间插入与 Esc，Windows/macOS 1x、Linux Software 逻辑 2x 通过，Linux 另验 1x 插入；UI 同 Root target-first 的转移/重建/编辑/源移除及 Esc 同样通过。测试用例将 TabBar 嵌入 HeaderBar，无生产修改；全仓/race/目标编译通过，环境失败及验证范围见 DesignTabTransfer 第 22 节
- [x] 最后一个编辑页：包内成功/拒绝检查原 TextModel、选区、滚动及撤销记录；窗口 -editor 三平台 Integrated 1x、Linux 逻辑 2x 的移交/源关闭/真实键盘撤销重做及继续输入通过，取消范围、测试准备失败与修正见 DesignTabTransfer 第 23 节。全仓/widgets race/目标编译通过，不代表 UI 多行编辑页或混合 DPI 验收
- [x] 拖动期间布局变化：包内验证无新 Motion 的插入线更新/Drop 位置重算及源页移除后的拒绝；窗口 -target relayout 的真实投递和 Esc 三平台 Integrated 1x 通过，全仓/widgets race/目标编译通过，见 DesignTabTransfer 第 24 节
- [x] X11 源拖动不再按用户按住时长过期：仅在释放后的 Status/Finished 等待应用 10 秒无进展/30 秒完成上限。包内回归先复现旧错；三平台 Native 1x 的 36 秒投递/Esc、Linux 未注册目标与 Integrated 重新布局后长悬停投递通过。无响应目标的源超时结果通过，但恢复目标暴露下项缺陷；见 DesignTabTransfer 第 25 节
- [x] X11 对端销毁后的迟到协议发送：按 display/请求序号/目标/opcode 精确处理已跟踪 Xdnd SendEvent 的 BadWindow，其他错误转交原 handler。独立目标恢复后存活、新源再次投递及正常关闭通过；ABI/过滤/回收回归、race、全仓和三平台 Integrated 1x 接受/Esc 通过，见 DesignTabTransfer 第 26 节
- [x] 同一 View 多个 TabBar：修复原生接管后插入计算跳过仍可见源标签宽度、导致多移一格的问题；共享命中/标记槽位计算并移除冗余 dropIndex。七组独立坐标断言先复现旧错再通过；三平台 Native 1x 中间插入 B/A/C、一次 Moved、零卸载及 Esc 零修改通过，见 DesignTabTransfer 第 20 节
- [x] 命令式组合验收：同窗口双 TabView 向空栏移交、跨窗口溢出栏静止悬停滚动后尾插、滚动后按住鼠标 Esc 取消，三平台 Native 1x 实测通过。用例显式设置窗口最小尺寸以真正产生溢出，并检查源/目标选中项、原页面/输入框身份、完整顺序和 Mount 次数；全仓与 widgets race 通过，见 DesignTabTransfer 第 19 节
- [x] 命令式销毁交错窗口回归：页面 Unmount 中销毁目标，原页面按原顺序/选中状态恢复；提交后的源选中通知中销毁源，目标保留原输入框且继续编辑。三平台 Native 1x 真实拖放与 Verify 通过；详见 DesignTabTransfer 第 18 节，不代替 UI 协调层销毁交错验收
- [x] UI Coordinator 借用 node，同步移交 Bin 子树；widgets/ui 两侧 key 映射与 OnTransfer 声明归属协调。三平台 Native 1x 既有窗口移交、重建、继续编辑、源窗口删除及 Esc 通过，见 DesignTabTransfer 第 15 节
- [x] UI 协调全仓测试、GUI/UI/widgets race、Windows/macOS 目标编译通过；第 15 节桌面后补充的重建期拒绝检查已随第 16 节程序在远端复验
- [x] UI 拖出新窗口准备/定位/失败清理：正常布局后定位、移交原 node/State、OnTransfer 更新声明；三平台 Native/Integrated 1x 拖出/重建/编辑/源关闭通过，Native 同 key 拒绝与主动取消准备、Integrated Esc 通过；Linux Integrated 另验逻辑 2x。见 DesignTabTransfer 第 16 节
- [ ] 更多 UI 混合所有权及回调销毁集成回归；同 key 拒绝与第 17 节的原生协商拒绝分别验收
- [x] UI 生命周期交错：GUI Unmount 中目标销毁后回滚、目标 GUI Mount 中源销毁后提交，三平台 Native 1x 均经过真实拖放/声明重建/继续编辑检查，保留原 TabPage/输入框/State 和连接；全仓与 UI/widgets race 通过，见 DesignTabTransfer 第 18.2 节
- [x] UI 同 Root 双 View：窗口用例新增 -same-window / -target-first；三平台 Native 1x 的两种声明协调顺序、真实移交/重建/继续编辑/源容器卸载和 Esc 通过。未修改 UI 内核；源卸载检查 Root/父节点及 View 释放，不误用最终销毁标志；全仓与 UI/widgets race 通过，见 DesignTabTransfer 第 21 节
- [x] 三平台主要标签转移窗口验收：跨窗口/拖出新窗口、取消/拒绝/准备失败、Native/Integrated、转移后重建/继续编辑与源关闭，见 DesignTabTransfer 第 13–24 节。真实混合 DPI 仍为后续未执行项，未据此声称覆盖

- [x] 增加 DesktopWindow / gui.Window.Position(relativeTo)：实际外框位置查询，与 SetPosition 使用相同参考系/DIP；nil 当前工作区、自身参考为外框偏移。无缓存请求值、无移动等待、无位置变化信号/UI 绑定。X11 无有效外框观察或 managed unmapped 时返回 Unavailable
- [x] 仅将 Position/SetPosition 的 `_NET_FRAME_EXTENTS`、`_NET_MOVERESIZE_WINDOW` 移至 X11 Platform.atoms 初始化并复用；保留实时属性/能力查询，不动 WorkAreaAt、透明窗口或其他 atom。`go test ./...` 及 Linux/Xfwm4、Software 1x/2x 的 `window_position -auto` 通过；本轮未复验 Native 装饰、其他平台或重跑跨平台编译（仅 Linux 私有初始化/引用变化），未作性能结论。窗口用例仅移动/关闭自身窗口，既有全仓桌面测试按原规则执行
- [x] Position 验证：`go test ./...`、`go test -race ./gui ./ui ./platform/linux/x11` 通过；无 DISPLAY 下查询委派/生命周期/EWMH extents 逻辑测试通过。Windows amd64/macOS arm64 `CGO_ENABLED=0 go test -exec=/bin/true ./...` 仅编译通过，未执行原生测试。Linux/Xfwm4、Software 1x/2x 的 `window_position -auto` 对 nil/自身/双向参考位置与 WorkAreaAt 独立观察断言通过
- [x] Linux/Xfwm4、Software 1x Native：实际鼠标点击查询 B.Position(A)=(200,100)、Position(self)=(-5,-29)。原生标题栏拖动 B 后，查询变为 (300,160)，Position(nil)=(345,229)；xwininfo 客户区 (350,299)、EWMH 边距 (5,5,29,5)、工作区原点 (0,41) 独立核对一致。仅操作本次测试窗口，未改变系统设置；全仓已有桌面依赖测试按原规则运行
- [ ] Position Windows/macOS 桌面验收、混合 DPI / 多屏与最小化等状态下的原生观察验收

- [x] 窗口定位前置能力：三平台 DesktopWindow.SetPosition + gui.Window.SetPosition/WorkAreaAt；nil 相对调用时自身 WorkAreaAt(0,0)，有参考时相对参考客户区 DIP。2026-10-02 统一目标为客户区左上角，不引入显示器或桌面坐标模型。见 [窗口契约](DesignWindowManagement.md#one-shot-relative-positioning)
- [x] 定位验证：`go test ./...`、`go test -race ./gui ./ui ./platform/internal/workarea ./platform/linux/x11` 通过；新增定位逻辑在无 DISPLAY 下通过。Windows amd64 / macOS arm64 的 `go build ./...` 和 `go test -exec=/bin/true ./...` 仅交叉编译通过，不代表原生执行。编译期间发现并修正 AppKit 字段拼写错误，修正后通过
- [x] 本机 Linux/X11、XFCE/Xfwm4、显式 Software 1x/2x：`tests/window/gui/window_position -auto` 验证显示前定位、相对参考/自身、nil 重复请求不累积、参考移动不跟随、负偏移、非法点和销毁引用。1x Native 另经真实 XTest 点击按钮及 xwininfo/_NET_FRAME_EXTENTS 独立观察：A 客户区 (45,110)，B 外框 (245,210)，正确相差 (200,100)；初始外框相对工作区 (0,41) 分别为 (40,40)/(120,120)。仅创建、移动、关闭本次用例窗口；已有全仓桌面依赖测试仍按原规则执行
- [ ] Windows/macOS 的定位桌面验收；多屏、混合 DPI、原生装饰外框与系统位置约束按窗口用例分别验证
- [x] TabView 跨容器/跨窗口转移、拖出新窗口与 UI 子树协调（实施分项见本节顶部及 [转移设计](DesignTabTransfer.md)）；主要路径完成，边缘补充验证不阻塞本轮交付

- [x] 修复拖动未激活标签后关闭按钮保持显示：主体焦点不再强制显示按钮，仅选中/悬停/关闭按钮自身焦点显示；监听关闭按钮的焦点变化，不清除标签焦点。先用定向回归复现旧版提交/Esc/栏外释放均失败，再验证修正及隐藏区域命中、关闭按钮焦点保持。`go test ./...`、`go test -race ./widgets/...` 通过；本机 Linux/X11、XFCE、Software 1x 三种结束路径和 2x 提交后移出鼠标复验通过，Windows/macOS 桌面未复验
- [x] 默认宽度调整为 112..240 DIP，显式 TabWidthRange 不变；分隔线增高至 16 DIP，仍为 1 DIP 宽且垂直居中，不超过栏高。补验默认重置、344 DIP 三标签溢出临界点和短栏分隔线。`go test ./...` 通过；本机 Linux/X11、XFCE、Software 1x/2x 验证宽度、分隔线及缩放/固定宽度溢出，本轮未重复跨平台编译或桌面验收
- [x] 同仓库 `widgets` 命令式 TabPage/TabView/TabBar、`widgets/ui` 声明式绑定
- [x] GUI 同父节点重排、UI 更新后关联、标签角色与 Selected 快照、兜底与 Modern 样式
- [x] 页面归属/选择、重排/溢出、边缘滚动计算及关联时序的包内回归；独立窗口例程
- [x] Linux/X11、XFCE 本机：默认 Painter 1x 验证切页、拖动重排、关闭、溢出按钮、重建后文本保留与亮暗切换；窗口位置未变化。默认 Painter 可能在 OpenGL 创建失败时回退 Software，未单独认定为 OpenGL 验收
- [x] Linux/X11、XFCE 本机：显式 Software 2x 验证绘制、点击切页和拖动重排；窗口保持位置与 1600×960 物理像素尺寸
- [x] Linux/X11、XFCE 本机 1x：真实键盘输入验证标签主体聚焦后 Right、End、Home 顺序切换页面
- [x] Linux/X11、XFCE 本机 1x：Esc 与纵向拖出后释放均取消重排；栏内释放仍只提交一次重排。纵向释放缺陷增加包内回归
- [x] 修正体验：标签跟手、相邻标签/释放归位过渡；按实际字体行高布局；TabBar 空白路径恢复 HeaderBar Caption
- [x] 新增事件分发回归：拖动期间模型不变、一次提交、Esc 取消、反向过渡、关闭命中与快照绘制顺序；无 DISPLAY 的 Pango 14pt/24pt 行高测试通过
- [x] Linux/X11、XFCE 本机显式 Software 1x：跟手/让位、键盘导航、空白 Caption 移动窗口；9 个标签左右两端自动滚动、释放后一次重排，窗口位置保持不变
- [x] Linux/X11、XFCE 本机显式 Software 2x：跟手排序、Esc/纵向拖出取消、空白 Caption、关闭按钮、亮暗切换与 14pt/24pt 完整文字；窗口为 1600×960 物理像素
- [x] 修正后 `go test ./...`、`go test -race ./gui ./ui ./widgets/...` 通过
- [x] 标签视觉优化：Modern 中性色选中/拖动底面、弱化图标与关闭按钮、6 DIP 圆角；真实 4 DIP 标签间距、10 DIP 标题留白与关闭按钮右侧 4 DIP；示例 HeaderBar Padding 6
- [x] 回归覆盖间隙命中、精确溢出/首尾范围、当前页揭示、不等宽拖动阈值与快照；亮暗/多主题色下文字对比度及按钮状态。`go test ./...`、`go test -race ./gui ./ui ./widgets/... ./theme/modern`、无 DISPLAY 的 widgets/modern 测试通过
- [x] 本机 Linux/X11、XFCE、显式 Software 1x/2x 验证中性色外观、完整顶部边框、14pt/24pt 行高、关闭按钮反馈、间隙 Caption、拖动/取消与溢出滚动；Windows amd64/macOS arm64 窗口目标仅交叉编译通过，不代表桌面验收
- [x] 未选中标题/图标恢复正常前景色；关闭按钮仅选中/悬停/焦点在标签内时显示，固定预留空间，隐藏区域可选中或拖动，不误关。包内覆盖跨帧按下/抬起、显隐布局稳定、焦点迁移、Snapshot 和 Closable 变更；本机 Software 1x/2x 亮暗主题、悬停与关闭未选中页、键盘切页、拖动已验证
- [ ] Windows/macOS 真实窗口验收（本轮按要求仅本机验证）
- [x] TabBar / UI `TabWidthRange`：默认 96..200 DIP，全部标签等宽收缩，到共同最小宽度后才滚动；相等上下限保持固定宽度。保留图标/关闭按钮安全空间，标题仅视觉裁剪，文本与快照不截断
- [x] `tab-bar/separator` 装饰分隔线：仅相邻未选中、未悬停标签之间显示，拖动及归位期间隐藏；兜底和 Modern 亮暗中性色样式，不增加 Widget 或快照节点
- [x] 回归覆盖等宽分配、临界宽度反复布局、滚动保持、选中页揭示、布局变化取消拖动、UI 参数重置、分隔线状态/裁剪/透明样式，以及 14pt/24pt 文字行高。全仓、相关 race、无 DISPLAY 的 widgets/modern 测试通过
- [x] 本机 Linux/X11、XFCE、显式 Software 1x/2x 验证等宽压缩、最小宽度溢出/放大恢复、固定宽度切换、分隔线和拖动排序；2x 补验亮暗与大字体裁剪。例程显式设置 400×320 DIP 最小尺寸供缩窗验收；Windows amd64/macOS arm64 窗口目标仅交叉编译通过
- 设计契约见 [Tabs 设计](DesignTabs.md)。既有 gui 控件保持原位。
- [x] WidgetBase 改为同父节点 `MoveChildBefore/After` 相对重排，公开兄弟顺序、nil 首尾和生命周期契约；TabView 保留页面索引 API，TabBar 置顶不修改页面顺序。Tab Role 常量移至 widgets，Selected 留在 GUI；兜底规则移至 widgets/style，显式组合，Modern 无须追加
- [x] 相对重排的正反向/首尾/无效参数、焦点与 mount、无操作不重绘、绘制/命中/Snapshot/布局一致性及页面索引转换回归通过；样式组合、覆盖及无全局注册回归通过。`go test ./...`、`go test -race ./gui ./ui ./widgets/... ./theme/modern`、无 DISPLAY 的 gui/widgets/modern 测试通过
- [x] 本机 Linux/X11、XFCE、Software：1x 显式 fallback-style 的前后排序、Esc 取消、选择和关闭；2x Modern 的排序、Esc 取消与重建保持已复验。仅操作本轮启动的验收窗口。Windows amd64/macOS arm64 窗口目标交叉编译通过，未做远端或其他平台桌面复验

## UI 拖放简化与 Widget ID / Name

- [x] 2026-09-24：确认并写入设计
- [x] GUI Name/SetName、UI ID/Name 独立协调及 WidgetInfo.Name
- [x] Root 范围的 ID 查询返回 Widget（未找到返回 nil，重复返回首个匹配）；UI 通过 Sync 获取当前挂载 Widget，不引入 WidgetRef
- [x] Popover 公开接口嵌入 Root，查询与布局/绘制请求直接通过公开接口使用；移除测试中的内部类型断言
- [x] HeaderBar.Captions 按 ID 精确匹配 Caption 区域；按用途迁移旧 Name、内置固定标记、例程和测试
- [x] UI DragSource.Data 预置数据并由 OnPrepare 补充，DropEvent 更名为 DropRequest；复用单源/单目标描述符与信号协调
- [x] Data/Prepare 覆盖、重建及绑定移除包内回归；Linux `go test ./...`、`go test -race ./gui ./ui` 通过，Windows amd64/macOS arm64 的 GUI/UI 与拖放窗口目标交叉编译通过（不代表真实桌面验收）
- [ ] Data 声明与预览、重建、拒绝、错误反馈的窗口操作验收
- [x] ID/Name、Snapshot、HeaderBar.Captions 与查询生命周期包内回归；按 ID 查询生成 Preview 的窗口用例
- [x] 测试适配 FindWidget 单返回值与首个匹配语义，UI 查询测试锁定线程；Linux 全仓测试通过，Windows amd64/macOS arm64 的 GUI/UI 与拖放窗口用例交叉编译通过（未运行桌面验收）
- [ ] 按 ID 查询生成 Preview 的 Linux/Windows/macOS 真实窗口操作验收
- 设计见 [Widget 标识](DesignWidgetIdentity.md)、[DnD UI 设计](DesignDragAndDrop.md#10-ui-与语义快照)
  和 [UI 共享修饰器](DesignUI.md#36-idname-与-widget-查询已实现)。既有 DnD 验收记录不代表新入口已验收。

## GUI 手势竞争与宿主状态

- [x] 保留 `rootBase` 名称，集中持有分发器、原生 surface、DnD 服务和目标状态；Popover 旧 surface 回调按代次隔离
- [x] 可选 GestureController / JoinGesture 参与协议、同事件同步裁决、深度和注册顺序优先、取消及重入保护
- [x] Click、双击计数、立即/阈值 Drag、文本选择、DragSource 和非原生 Chrome 接入；移除 Dispatcher 中源候选及旧捕获扫描
- [x] GUI 包内父子竞争、同事件裁决、取消回调销毁获胜者和第二次点击转拖动回归
- [ ] Windows/macOS 原生 DnD 与 BeginMove/BeginResize 真机接管验收；Linux 桌面组合交互复测
- [x] 移除 Chrome 旧直接处理分支，双击/拖动测试使用可控时钟
- [x] Linux `go test ./...`、GUI 手势/目标取消定向 race 测试通过；Windows amd64/macOS arm64 的 GUI 测试目标与 GUI DnD 窗口例程交叉编译通过
- 语义见 [手势竞争设计](DesignGesture.md) 与 [DnD 设计](DesignDragAndDrop.md)。

## Drag and Drop / RenderWidget

- [x] `RenderWidget` 按需重画子树，三个 Painter 的离屏目标/读回实现与回归用例
- [x] 用户确认 RenderWidget 已验证（2026-09-23；未额外推断用户验证的平台范围）
- [x] DnD 详细开发设计：数据、控制器、原生事件、生命周期、UI、快照与互操作矩阵
- [ ] P0：三平台原生真实文件 Copy 双向互操作及注册/取消/销毁
  - [x] 基础契约：便携 Data、动作/格式/预览、URI 编解码、Offer/服务与原生事件类型
  - [x] GUI Click 取消按压协议、源/目标协调与无误 Click 回归
  - [x] Windows OLE、macOS AppKit、Linux XDND 的原生源/目标代码
  - [ ] Windows Explorer、macOS Finder 的双向真实桌面互操作及销毁竞态验收
- [ ] P1：文本、URL、MIME、INCR、预览、动作协商与会话身份
  - [x] 三平台代码；Linux 大文本 INCR 和预览光标、Windows OLE 预览辅助对象无头测试
  - [ ] Windows/macOS 真实桌面文本、URL、MIME、预览与动作验收；Linux 外部大文本反向 INCR
- [x] P2：GUI 源/目标、候选与指针取消、Local 数据、生命周期及快照；Linux 1x 同窗口/跨窗口/Popover 路径通过
- [x] P3：UI 链式绑定、协调与独立窗口例程；Linux 1x 点击/拖放/重建回归通过
- [x] 三平台验收用例整理：原生 Copy/取消/拒绝预期、GUI 五种独立格式源与接收区、可见计数、UI revision/禁用/移除恢复绑定；具体操作见 tests/window 入口注释
  - 本轮 Linux/X11、Xfwm4：原生用例（实报 OpenGL、1x）Copy/取消/拒绝退出检查通过；GUI/UI 使用默认 Painter（未单独断言实际后端），1x 五种格式、拒绝、UI 重建/禁用/移除恢复通过；2x 大文本、文件路径和 Popover 通过。
  - 两个 GUI 进程间 URL、二进制 MIME、双向 256 KiB 文本内容校验通过，Local 跨进程拒绝；全部正常退出且 FAIL=0。三组入口均完成 Windows amd64/macOS arm64 可执行文件构建，本轮未运行两平台的新窗口用例。
- [ ] Windows/macOS Explorer/Finder 真实桌面互操作；Linux 外部反向 INCR、销毁竞态及更多跨进程场景
- 设计见 [Drag and Drop](DesignDragAndDrop.md)、[RenderWidget](DesignRenderWidget.md)。
  Linux/X11、Xfwm4/Thunar：1x 文件双向 Copy、256 KiB INCR、Local 同窗口/跨窗口/Popover、
  UI 重建及预览已验收；2x Popover/预览/Esc 取消已验收。Windows/macOS 远端按约定只做
  无头测试，不计桌面互操作。
- 2026-09-23：P0 基础契约及 GUI 指针取消协议进入代码；平台/事件/GUI 包内测试、
  Linux 全仓测试、Windows amd64/macOS arm64 平台与 GUI 测试目标交叉编译通过。
  该记录对应早期基础契约阶段；后续实现状态见上方清单。
- 2026-09-23：Linux `go test ./...`、DnD 相关 race 测试通过；Windows amd64/macOS arm64
  全仓交叉编译通过。Windows 10 OLE 和 macOS 15 AppKit 的专项无头测试通过。

## WrapBox 自动换行容器

- [x] 纯布局 WrapLayout、GUI WrapBox、UI HWrap/VWrap；不拆分 gui 包
- [x] 行内/行间距、对齐/基线/拉伸、快照及动态更新回归测试
- [x] 独立窗口例程 `tests/window/ui/wrap`，含操作与预期
- [x] Linux amd64 `go test ./...` 与 `go test -race ./layout ./gui ./ui`
- [x] Windows amd64 / macOS arm64：窗口例程构建、gui/ui 测试目标交叉编译
- [ ] 三平台窗口缩放、点击、显隐、基线及滚动真机验收
- 设计与限制见 [WrapBox](DesignWrapBox.md)；不隐式改变 ScrollView 双轴无界语义。
- 2026-09-22：上述命令通过；现有 OpenGL 像素/手动窗口测试按环境开关跳过，
  不计为桌面验收。
- [x] 示例显式最小尺寸 400×600，避免无界单行期望宽度阻止缩窗；补充
  GUI 显式窗口最小尺寸优先及往返换行回归；缩短竖向示例和说明文字，400 DIP 可见。
- [x] Linux/X11/Xfwm4、1x 真实桌面：窗口原生 hint 为 400×600，XTest 拖动边缘
  从 780 缩到 400 后换行，放宽恢复；点击计数、末项显隐、行内居中、滚动到 Item 30。
  默认后端选择路径验证后，显式 Software/1x 再次验证缩窄及上述交互；默认路径
  未单独确认是否发生 OpenGL→Software fallback，不计为 OpenGL 专项验收。
- [ ] Windows/macOS 与 2x 桌面复测；窗口“最小尺寸与期望尺寸”的通用契约另行设计，
  本次仅修正示例，不改变窗口自动最小尺寸策略。

## P0 · Widget Painter

- [x] `gui.Painter` 改为 `Save/Restore` 局部绘图接口
- [x] 删除 `SubPainter`、`PaintChildren` 和 GUI 无参数 `Begin/End`
- [x] GUI 内核自动遍历可见 Widget 子树并隔离绘图状态
- [x] ScrollView 使用内部结构 viewport
- [x] 补齐状态、顺序、裁剪、panic 和 ScrollView 测试
- [x] 同步 Widget Painter、Transform、Paint 和 Scroll 设计文档

## P1 · 现代外观基础

- [x] 特殊 None 窗口通过 Chrome 提供拖动/八方向缩放区域，不自动生成按钮或光标
- [x] macOS BeginResize 后端有限模拟；几何单元测试与跨平台编译
- [ ] macOS 手动缩放真机验证：八方向、最小尺寸、窗口外释放、跨屏 HiDPI、透明重绘及取消
- [x] Linux GUI 自绘 Integrated：透明圆角、实线边框、GTK4 风格圆形按钮，无 GOUI 阴影；复用 Caption 双击及原生移动/缩放，不伪造平台 Integrated
- [x] Software 1x/1.5x/2x 像素测试、真实 GLX 遮罩对照及两后端 X11 外观检查
- [x] Integrated 最终区域查询驱动缩放光标；圆形控制按钮改为 24 DIP 可见背景、28 DIP 点击区域
- [x] Linux GUI Integrated 移除 graphics 专用窗口遮罩。早期仅 ClipRect 的方案曾被安全内容区域布局取代；2026-10-28 再替换为完整客户区 Measure／Arrange／绘制和最终 ClearPath，缩放边缘仅影响输入，见 DesignGUIWindowChrome。
- [x] 边框保留八方向光标语义；X11 接入 libXcursor 主题/别名加载及 XSETTINGS、X Resources 动态更新，不按发行版分支

- [x] 三平台 Window/Popup 显式透明创建与 Surface.Transparent 配置查询
- [x] Linux ARGB visual/FBConfig、macOS 非 opaque 表面与 OpenGL/Software 预乘 alpha 呈现
- [x] Windows DirectComposition + Direct2D、WGL/DWM alpha、Software composition 上传
- 指定窗口输入区域/鼠标穿透已按用户决定取消；不作为 Linux Integrated 的依赖
- [x] 三平台底层透明呈现用户验证
- [x] GUI Window/Popover 透明选项、宿主背景样式、空帧清理及生命周期测试
- [ ] GUI 透明示例真机体验；设备丢失恢复专项验证
- 当前实现：[Window / Popup 透明绘制](DesignTransparency.md)、[GUI Window Chrome](DesignGUIWindowChrome.md)。旧输入区域草案保留为历史记录，不继续推进。
- 下列六步已实现，保留原实施顺序；分平台待验收不等于代码未完成，详见 [Modern 样式](DesignModernStyle.md)：
- [x] 1. style.Shadow 值、覆盖、显式关闭和比较；三后端阴影颜色修正，Software／GLX 像素回归及 Windows／macOS 交叉编译
- [ ] 第 1 步 Windows 原生阴影像素测试及 Windows／macOS 样例运行验收
- [x] 2. Widget.StyleChanged、文字资源及布局／列表缓存失效；涵盖重新挂载、隐藏／销毁、装饰树及 Popover，稳定帧资源复用与 Software 像素测试
- [x] 3. 窗口装饰隔离，应用样式仅控制窗口背景；私有亮暗配色、装饰像素／几何回归及 Windows／macOS GUI 交叉编译
- [ ] 第 3 步三平台装饰与窗口交互真机验收
- [x] 4. GUI Settings 首份快照及 Run 轮询生命周期；UI 自动 RequestUpdate、合并、相同样式去重、监听清理与过期任务失效
- [ ] 第 4 步Windows／macOS系统设置变化自动更新真机验收；Linux/X11主题／字体
  已完成指定后端与缩放验收，见[本轮记录](#x11运行期系统主题读取2026-11-13)
- [x] 5. 显式启用 theme/modern：亮暗、主题色、字体与完整菜单阴影规则；按钮默认焦点边框为 0，保留样式扩展入口；nil sheet 保留 GUI 兜底；Modern 示例及对比度／规则回归
- [ ] 第 5 步 Modern 示例三平台外观验收
- [x] 6. PopoverMenu 样式驱动外壳、菜单行文字、定位、输入、透明降级及生命周期
- [x] GUI 普通 Overlay 容器：单主节点、多覆盖节点、内容测量、逐节点 Fill／位置查询；复用现有命中、绘制、生命周期和快照，见 [Overlay 设计](DesignOverlay.md)
- [x] Overlay 的 UI 薄适配：链式 OverlayItem、独立主槽位与覆盖列表协调、信号生命周期及输入／快照测试
- [x] UI 通用挂载目标：ui.Bin／ui.Container、UpdateChild／UpdateChildren；Overlay 与 ListView 不再访问私有协调节点，Root 无具体控件清理特例
- [ ] Overlay 三平台应用场景体验；查找栏、确认层等按普通 Widget 组合
- [ ] Dialog 键盘模态／焦点恢复、Toast／应用内通知组件单独设计；不由 Overlay 隐式接管
- Menu 和 ComboBox 下拉继续使用原生 Popover，不作为本轮 Overlay 的迁移任务
- [x] 绘制型 gui.Icon / ui.Icon、默认及 Modern 样式、布局／样式／协调／离屏测试，见 [Icon 设计](DesignIcon.md)
- [ ] Icon 三平台／三后端窗口外观验收：`tests/window/ui/icon`
- [x] 统一预乘颜色：构造、三后端画刷／Clear／渐变、三平台文字颜色及 Pango 局部 alpha，见 [绘制颜色](DesignGraphicsColor.md)
- [ ] Windows/macOS 颜色运行回归与三平台透明呈现体验：`tests/window/graphics/alpha`
- [x] 公开 IconSource.Image(物理宽高, 前景色)：移除 IconDraw 双路径；Source 负责最终像素，Icon 自持原生缓存；位图集合、SVG、Software 离屏适配与 UI 安全复用
- [x] Icon 资源创建/取图契约：icon.NewImage 构造时验证并固定图片集合；Image 不返回 error；移除渲染错误信号，缺失占位符及上传重试由控件处理
- [x] Icon UI 协调不比较 Source：每次设置使请求失效；GUI 重新取图后复用相同图片的上传资源，nil/卸载立即释放
- [x] Tint RGBA/NRGBA 快速路径、像素/分配/基准回归；svgicon 同时展示 Brain/People/Dev tool 与原有辅助场景
- [x] SVG 连续弧线解析：自有 oksvg fork 修复并提交上游 PR；直接固定 fork 依赖，Brain/People 独立几何对照与公开 Image 回归通过，见 [SVG 验证记录](DesignSVG.md#连续弧线参数解析修复2026-09-18)
- [ ] 跟踪 fyne-io/oksvg#6 及稳定版本；复杂 SVG 渐变的既有差异按具体资源需求另行处理
- [x] 资源归属收敛：固定图片移至 icon.Image，移除 gui/ui.IconImage；共享着色移至 icon/internal/pixels，不扩展 graphics 公共工具
- [x] 受限静态 SVG 适配及像素/缓存/race 回归，见 [SVG 设计](DesignSVG.md)；全仓测试和 Windows/macOS 交叉编译通过
- [ ] SVG 三平台/三后端窗口验收：`tests/window/ui/svgicon`；包含位图构造、缺失占位和空 Source；完整 SVG 能力仍按资源需求扩展

## P2 · Window 与 Popup 样式

- [x] 迁移 `Window` / `DesktopWindow`：桌面最小尺寸、互斥 `State/RequestState`、同步 `SetHitTest`；移除独立管理包装与 FrameRegions
- [x] `ControlsRect()` 查询原生按钮占位（客户区 DIP），无专用通知；macOS/Windows 实现，X11 明确不支持
- [x] macOS 内容视图 `mouseDownCanMoveWindow=false`，客户区仅显式 `BeginMove` 发起拖窗；新增 platform `SetControlsPosition(*geometry.Point)`：Integrated 红绿灯组客户区 DIP 定位、nil 恢复默认，保留原生按钮；Windows/X11 返回不支持。补充几何/生命周期测试和样例，GUI/UI 尚未接入
- [x] 拆分原生交互能力：Windows SetHitTest；Linux/macOS 显式 BeginMove，Linux BeginResize；GUI 转发与 native-first 样例，能力/输入生命周期测试及 Xfce 1x/2x 真实输入验证（Windows/macOS 交互待真机验证）
- [x] 原生 X11 状态流程与 2x 测试；Windows/macOS 测试目标交叉编译（交互和按钮占位待真机验证）
- [x] GUI WindowChrome 主动信号服务：信息通知、顺序覆盖的区域查询；移除 GUI HitTest/BeginMove 等转发，Integrated 不支持时回退 Native
- [x] Window 唯一拥有 Controls：Chrome 在内容布局后只查询顶部区域高度并报告 ControlsBounds；HeaderBar 单 child、多实例、自动避让；自定义拖动区域信号与 gui.Pick；自绘按钮复用事件分发并单独进入窗口语义快照
- [x] HeaderBar 保守自动拖动判定：命中路径上的焦点能力及控制器分类，GUI 信号覆盖；UI HeaderBar 单 child 绑定、默认值恢复及 Captions 按 ID 精确命中扩展，不修改公共 Widget/EventController 接口
- [x] GUI RequestState 改为无返回值的尽力请求，观察状态与状态信号仍来自平台；新增分段标题栏 GUI 样例及服务/控件回归测试
- [x] 上一版 WindowChrome 三平台验证通过（用户确认）
- [ ] 本轮窗口拥有 Controls 的 GUI 真机回归：Windows Snap/按钮输入；macOS 原生定位；多 HeaderBar 自动避让及 HiDPI
- 设计：[GUI Chrome 信号服务](DesignGUIWindowChrome.md)、[Window Chrome](DesignWindowChrome.md)、[Desktop Window](DesignWindowManagement.md)、[Hit Test](DesignWindowHitTest.md)；平台实现与 GUI 组合、真机验收分开推进。
- [ ] 查找栏、确认层、Toast 等窗口内覆盖内容的现代样式，不查询/猜测系统圆角半径
- [x] Popover 外观按 P1 六步实现；旧 PopupAppearance 方案已撤销，验收范围见对应设计
- [x] Windows/macOS opt-in Integrated 平台实现：Windows 按 ModernWindow 使用 POPUP/THICKFRAME/MAXIMIZEBOX、DWM 顶部 1px 扩展，最大化客户区使用显示器工作区；None/Integrated 初始与最小尺寸不做标准边框补偿。macOS FullSizeContentView 保留原生按钮；Linux 明确不支持。独立样例与几何/生命周期测试已补齐
- [ ] Windows/macOS Integrated 真机验收：全部 Painter、1x/2x、原生边缘/阴影、最大化、按钮占位、Snap、系统命令和 AppKit 交互
- [ ] macOS 输入/按钮定位真机回归：未调用 BeginMove 不隐式拖窗，标题栏按钮点击不误拖；自定义位置、nil 恢复、缩放/resize、全屏往返与原生按钮动作/可访问性
- [ ] Linux 完整 None/CSD GUI 组合：复用 P1 透明和输入区域，补阴影占位、缩放热区、光标及窗口状态适配；不伪造平台 Integrated
- [ ] 保留平台原生拖动、最大化、Snap、系统菜单和窗口按钮行为

## P3 · 高级 GUI 控件

- [x] WidgetInfo 具名语义属性（2026-10-05）：Attributes／SetAttribute、TableInfo／HierarchyInfo 归 widgets；既有公共字段和输入路径保持。迁移包内及窗口断言，DevServer 在完整编码成功后发送响应，失败返回明确 HTTP 500；契约见 [Widget Snapshot](DesignWidgetSnapshot.md)。
- [x] 本轮属性扩展的全仓／race／无桌面快照测试、Windows amd64／macOS arm64 编译和本机 Software 1x Table UI／Tree GUI 的 Snapshot 集成验证通过；结果统一记录在 DesignWidgetSnapshot §9，不扩大为原生交互全面复验。
- [x] 2026-10-04 通用交互扩展：ContextMenuEventController、UI OnContextMenu／Label.WrapMode；公开 TreeExpander、整行委托及 RowAt；DragMotionEventController、ScrollView 拖放自动滚动、嵌套每轴仲裁及静止指针再次命中。未改 ListView 公共契约或文件管理业务。全仓、相关 race、Windows/macOS 编译与原生相关逻辑测试通过；Linux Software/OpenGL、Windows Direct2D、macOS OpenGL 的 Integrated 1x 核心菜单／滚动／投递／取消通过。新窗口例程和具体缺口见 [交互扩展设计](DesignInteractionExtensions.md#7-进度与验证记录)。
- [x] TableView 详细设计（2026-10-04）：见 [TableView](DesignTableView.md)。稳定行 ID、列委托、固定表头、行虚拟化、选择／排序请求／菜单、UI 与样式；明确不新增 InvalidateMeasurements，复用 RequestLayout／Refresh。
- [x] TableView 列显隐（2026-10-30）：TableColumn.Visible／SetVisible 与声明层 Visible；隐藏保留列身份、宽度、排序及模型，移交焦点并解绑隐藏内容，快照只报告可见列。包内回归及独立 X11 GUI／UI、Software／OpenGL 1x 和指定 2x 场景通过，见 DesignTableView §16。
- [x] TableView 伸展列（2026-10-30）：TableColumn.Expand／SetExpand 与声明层 Expand；按实际表体视口分配额外空间，上限后再分配，基础宽度独立保存，窗口缩放不发 Resize。全仓 3048 项通过／10 跳过／0 失败、相关 race、独立 X11 六组窗口操作和 Windows／macOS 交叉编译通过；未做两平台原生验收，见 DesignTableView §16。
- [x] TableView 例程主题标识与网格配色（2026-10-30）：明确 Modern／Basic 与例程样式覆盖，grid 亮暗配色与斑马背景配套；只改例程，不改框架绘制或默认主题。旧问题回归已复现；全仓 3049 项通过／10 跳过／0 失败，独立 X11 的 UI／Software、GUI／OpenGL Modern 1x 亮暗及 Basic 检查通过，见 DesignTableView §17。
- [x] TableView 前置（2026-10-05）：独立回归验证局部布局失效、Refresh 与离屏估计；复现并修正 ListView 宽度失效后的定位前缀，Reveal 完成要求有效实测行。未新增衍生控件特例或公开清缓存接口。
- [x] TableView 首版代码与本机主要验收（2026-10-05）：widgets／widgets/ui、独立样式、TableInfo 快照、包内回归及 tests/window/widgets/table 已实现；全仓、相关 race、无 DISPLAY 表格测试、Windows amd64／macOS arm64 编译通过；Linux/Xfwm4 Software 1x UI、OpenGL 1x GUI、Software 2x UI 的已操作场景通过。具体范围见 [验证记录](DesignTableView.md#13-首版实现与验证记录2026-10-05)。
- [ ] TableView Windows／macOS 原生桌面及完整 2x 菜单／拖宽验收；Linux arm64 额外编译被既有 libc SYS_PIPE／SYS_POLL 绑定阻塞，未在本切片修改平台。
- [x] TableView 边框／背景补充（2026-10-05）：独立内外水平／垂直线、斑马色、自定义单元格内容安全区域；样式、布局、包内及 1x/2x 像素回归、窗口例程已完成。全仓、相关 race、无桌面表格测试、Windows/macOS 编译与本机 Software/OpenGL 指定窗口场景通过；具体范围及原生待验收见 DesignTableView §14。
- [x] TableView 正文填满（2026-10-05）：取消固定 Padding，保持独立网格空间和表头布局；UI 私有承载容器采用 FillLayout。Notes 编辑列按 RowID 保存文字，独立直角焦点样式与 F6 几何／四角检查已加入，旧问题回归已复现并通过；契约见 DesignTableView §15。
- [x] 本轮 Cell 填满与 Notes 例程的全仓／race／无桌面逻辑、Windows amd64／macOS arm64 编译通过；本机 Software 1x GUI／UI、OpenGL 1x UI、Software 2x UI 的已操作场景通过，范围见 DesignTableView §15.3。
- [ ] 本轮 Notes 编辑列 Windows／macOS 原生桌面及 Direct2D／OpenGL 2x、IME／编辑菜单验收；不以交叉编译或旧例程结果替代。
- [x] TreeView 详细设计已写入 [TreeView](DesignTreeView.md)，2026-10-03 按实际实现同步借用上下文、生命周期与验证记录。
- [x] TreeView 通用前置能力：ListView.Refresh／Reveal 复用 ScrollIntoView／ScrollView，修正旧 delegate 解绑、回收及语义顺序；BuildContext 借用所属节点、动态获取当前 Root，延迟完成经 GUI Post 执行。ui.ListView 同步修正，Coordinator 不增加构建接口，独立回归已补齐。
- [x] TreeView 模型及命令式控件：TreeModel／TreeStore、状态归一化、行复用、输入、按需加载、菜单和生命周期；复杂控件留在 widgets，不向 GUI 内核加入树特例。
- [x] TreeView UI、样式和语义：widgets/ui 链式绑定、widgets/style 兜底／Modern 外观、HierarchyInfo；包内测试与 tests/window/widgets/tree_view GUI／UI 例程已实现。本机 Linux/X11/Xfwm4 Software 1x UI、OpenGL 2x GUI 核心交互通过；Windows amd64／macOS arm64 例程交叉编译通过。
- [ ] TreeView Windows／macOS 原生桌面验收：选择／导航、平台菜单触发、窗口 resize、主题／缩放和行内控件；不以交叉编译代替真实操作。
- [x] TreeView 质量调整：区分状态／内容／结构刷新，保留同 delegate 行池和离屏宽度估计；修正状态通知重入、右键子控件优先级；补齐 selected／expander 交互样式，current 仅画边框，Reveal 完成判断统一到 ListView。验证记录见 DesignTreeView。
- [x] TreeView 激活与通知边界（2026-10-29）：双击行体与 Enter 对分支／叶子统一激活，箭头独立展开；区分行结构与模型／生命周期版本，保留重入后的有效通知及模型／卸载失效防护。3033 项全仓测试、widgets race、独立 X11 的 GUI／UI × Software／OpenGL × 1x／2x 及 4 组回调内展开通过；Windows／macOS 仅交叉编译，未做原生桌面验收，详见 DesignTreeView §9.8。
- [x] TreeView Modern 中性高亮（2026-10-04）：selected 三态背景及 current 边框不再跟随主题色，仅跟随亮暗模式；保留样式覆盖、圆角和交互状态。对应调色板及回归说明见 DesignTreeView。
- [x] ListView／TreeView 模型安装边界（2026-10-04）：命令式 SetModel／SetDelegate 显式重新设置，UI 按稳定模型指针避免重复安装并复用 Delegate；移除 sameListObject／treeSameObject，补齐订阅计数、重置／保留状态及不可比较值回归。验证见 DesignTreeView。
- [x] 内存文件管理例程（2026-10-04）：example/filemanager 用现有公开 API 组合树／列表拖放、同级排序、整棵子树移动、多选去重和自定义反馈；模型及 Snapshot 回归、全仓测试、本机 Software 1x 主要操作与 OpenGL 1x 排序／亮暗通过。Windows／macOS 仅交叉编译；整行外壳、悬停展开和拖动自动滚动限制见 DesignTreeView 第 10 节，未扩展控件 API。
- [x] 文件管理例程右键菜单：树复用 ContextMenu，右侧稳定 ListView 使用例程专属 View／控制器；打开、信息、展开／折叠及选择集合移动，边界／只读禁用和过期命令再校验。包内测试、race、全仓及本机 Software 1x 操作通过，Windows／macOS 仅交叉编译；详细验证见 DesignTreeView 10.5。
- [x] 文件管理例程宽度绑定：StartSize 使用应用状态，OnResize 保存用户调整；选择／菜单／重建／亮暗及数据重置不重置左侧宽度，不改 SplitView 契约。回归、race、全仓及本机 Software／OpenGL 1x 验证通过，Windows／macOS 仅交叉编译；见 DesignTreeView 10.6。
- [x] 文件管理例程标题栏组合：HeaderBar 位于无留白的窗口顶部，正文独立保留 Padding 并占满剩余高度，恢复 Linux 控制按钮居中；未改框架定位契约。布局声明回归、全仓／race、本机 Software／OpenGL 1x 与交叉编译通过，见 DesignTreeView 10.7。
- [x] 快捷键基础按键语义：Command、Win、Super、Option、Alt 明确区分，原生映射与文本编辑/gui-dev/日志同步；Windows/macOS 真机输入待验收，见 [Shortcuts](DesignShortcuts.md)
- [x] GUI 独立 KeyModifiers 与 Resolve 转换：Primary/Control/Alt/Shift 语义及平台专属修饰键，文本编辑复用转换。
- [x] 基础逻辑字母布局适配与 GUI Key 转换；GUI Shortcut/ShortcutController 与窗口级作用域逻辑实现，见 DesignShortcuts.md；不代表原生窗口验收完成。
- [x] 原生文字默认动作响应与快捷键消费衔接：Windows pre-Translate、macOS input context 未消费命令兜底、模态 owner IME 隔离；逻辑回归已覆盖，原生交互待验收。
- [x] 快捷键本机窗口验收：Linux X11/Xfwm4、Software 1x；优先级、重复/启停/重建、AZERTY/QWERTZ、CapsLock、AltGr/死键、中文 XIM 提交与取消通过，见 DesignShortcuts.md。
- [x] 修正上述首次验收未覆盖的正常按住时序：XIM 过滤前更新重复状态导致 local-F5 不激活；改为只跟踪过滤后的有效按键，补齐逻辑回归，并在 Fcitx 中/英文模式验证 150ms F5、长按抑制、F6 重复及局部/窗口焦点切换。
- [x] 快捷键远端无头验收收尾：macOS 按键/GUI/UI 测试通过；Windows 此前 EXE 启动失败，本轮按键/GUI/UI 逻辑复验已执行通过。按 2026-09-22 约定不要求远端桌面，Windows/macOS 窗口输入仍明确保留为未覆盖项。
- [x] 左右修饰键正确性：Windows 消息状态查询、macOS 事件内侧别标志、X11 modifier map + KeymapNotify 快照；双侧释放与焦点恢复逻辑、Linux 原生 Ctrl/Shift/Alt、XIM F5 回归通过，Windows/macOS 无头逻辑通过。另修复 X11 AltGraph 跨布局组误匹配；不扩展 KeyGesture 侧别 API，真机覆盖见 DesignShortcuts.md。
- [x] UI 通用 ViewBase/WindowView 快捷键列表协调与 tests/window/ui/shortcuts 用例；逻辑重建/移除验证，原生操作待验收。
- [x] UI Shortcut 声明统一为 `Shortcut(key).Modifiers(...).OnActivate(...)` 链式指针描述对象，移除 UI KeyGesture 别名；默认值、修饰键替换、回调更新、位置协调与移除回归及 race 通过，Linux 全仓测试通过，Windows amd64/macOS arm64 窗口用例交叉编译通过。本轮未重跑真实桌面输入验收。
- [x] TextView/TextInput 共用 PopoverMenu 编辑上下文菜单：右键/Shift+F10、命令可用状态、焦点/IME/历史与生命周期保护；全仓与相关 race 通过，Linux X11/Xfwm4 Software 1x 窗口及 Windows/macOS 无头验证通过，详情见 DesignTextEditing.md。
- [ ] 编辑上下文菜单 Windows/macOS 桌面验收，以及 Linux 合成器开启、OpenGL/2x、真实中文候选窗组合验收；操作见 tests/window/ui/textediting 第 10–11 项。
- [x] X11 Level3/AltGraph 实际修饰位与 GUI 显式声明；编辑命令精确匹配，避免额外修饰位误触发。

- Overlay 已在 P1 实现为普通容器，不作为原生 Popup 的隐式 fallback。
- [x] SplitView 基础：`widgets` 两区可嵌套容器、按 Child 测量建立初始比例、StartSize／EndSize／Ratio、约束退化与首选尺寸恢复；`widgets/ui` 双 Bin 协调、独立样式、真实拖动／键盘调整和 Snapshot Range，见 [SplitView](DesignSplitView.md)。全仓及相关 race、本机 X11/Xfwm4 Software 1x UI、OpenGL 2x GUI 与兜底样式验证通过。
- [x] SplitView 外观修正：各状态 1 DIP 中性色默认线；应用可覆盖 Hovered／Pressed 颜色，焦点不参与线色选择。保持 9 DIP 命中和键盘焦点，包内回归及本机 X11/Xfwm4 Software 1x 拖动后外观／键盘调整通过。
- [ ] SplitView Windows/macOS 桌面交互验收：两平台窗口程序与测试目标交叉编译通过，操作见 `tests/window/widgets/split_view`；不将语义快照等同于 OS 无障碍桥接或完整 Tab 导航。额外 Linux arm64 编译被既有 libc SYS_PIPE／SYS_POLL 绑定错误阻塞，本切片未修改平台代码。
- [x] 文本编辑设计确认并写入 [TextEditing](DesignTextEditing.md)：先多行、后单行复用；共享 TextModel、独立视图、现有 Cluster、外包 ScrollView
- [x] 文本编辑参考调整为 Scintilla 为主、Monaco/VSCode 为辅；保留 Piece Tree，同步现有 LRU、按需几何和原生布局复用的设计描述
- [ ] 按 TextEditing 第 4 节建立低延迟/资源预算对照，再评估失效范围和同步排版优化；不扩大首版文件规模及超长段落承诺
- [x] 三平台 Cluster 度量与原生字符输入契约修正：Linux/Pango 测试通过，Windows/macOS 交叉编译通过
- [x] macOS 15.7.7 arm64 CoreText 原生离屏度量验证；包含 emoji、连续空行、末尾换行及 CRLF
- [x] Windows 10 22H2 amd64 DirectWrite 原生离屏度量及 1x/2x 预乘透明度；win32 字符组装/提交来源/生命周期测试实际通过
- [ ] 用户验收：Windows/macOS 窗口提交、IME/Clipboard、选择及 HiDPI；按 tests/window/gui/textview、tests/window/ui/textediting 入口步骤执行，不阻塞开发。平台原生离屏由 remote-shell 验证
- [x] TextModel 基础 piece tree、逻辑行索引和共享编辑历史：随机编辑参考、合并/反向删除、重入与 1 MB 文档测试通过；TextView 私有入口记录撤销组选区，通知按 revision 排队
- [x] TextModel 独立有界块与直接引用回收；ClearHistory/放弃 redo、连续输入/删除历史合并、重复替换的可达存储测试及 1/10 MiB 编辑周期基准
- [x] DevServer ref、Popover 与文本提交：设计见 [DevAutomation](DesignDevAutomation.md)。编号和查询留在 dev；GUI 仅提供 Popovers / CommitText。全仓及相关 race 通过，本机 X11/Xfwm4 Software/OpenGL × 1x/2x 协议窗口验收通过；Windows/macOS 编译通过，原生运行和真实 IME 组合验收未执行
- [x] TextInput/TextView 共享私有 textEditor；单行独立模型、Cluster 选择、水平滚动、稳定 baseline、只读与 Submit
- [x] 与 Widget 无关的模型、存储、编辑几何、段落高度、预编辑投影及位置算法拆入 gui/textedit；GUI 保留类型别名，通过明确编辑/历史结果接口使用独立包，纯算法测试随包迁移
- [x] 文本编辑测试按 editor/input/view 集中，模型存储与通知测试并入 model；保留平台入口及原有断言，声明 token 一致性已核对。原样验证受既有缺失 time 导入阻挡，临时 overlay 与跨平台验证结果见 TextEditing 设计
- [x] TextView 多行布局、选择、Clipboard、IME、滚动和 undo/redo（开发实现及本机验证；其他平台窗口验收单列）
  - [x] 视口段落缓存、Cluster 光标/选区、增量模型绑定、只读、基础编辑/剪贴板、撤销选区恢复、范围标记 Snapshot；逻辑与 race 测试通过
  - [x] ScrollIntoView 通用信号与布局后合并；远距离导航在实际高度修正后继续保证光标可见
  - [ ] 后续扩展滚动能力时优先评估独立共享滚动模型：参考 GTK4 Adjustment，区分目标可见性、锚点修正与主动滚动；当前接口保持不变，见 [滚动设计](DesignScroll.md#独立滚动模型的历史评估)
  - [x] tests/window/gui/textview 独立用例；Linux Software 1x 的 ASCII/Enter、Shift 选区及首尾导航验证
  - [x] IME 预编辑投影/取消/原子提交、Timer 闪烁/自动滚动、模型编辑及重排锚定；包内回归与 race 通过
  - [x] TextInput/TextView modern 正文、selection/caret 样式；亮暗和极端主题色对比度测试
  - [x] 共享编辑核心按视觉端点收起 RTL 选区；独立度量及真实 Pango 离屏导航、扩选、删除/撤销、组合字符回归
  - [x] 同一原生排版编辑回归增加 CoreText/DirectWrite 入口；macOS 15.7.7 arm64、Windows 10 22H2 amd64 的单行/多行实际通过
  - [x] 正文 clip 顶部锚定及小数行高收敛修复；独立预期回归、Pango/CoreText/DirectWrite 连续 resize 原生离屏验证通过，窗口用例可选编号段落
  - [x] 连续宽度往返保留原逻辑字符；三平台原生回归通过。修正 Pango 栅格化重排与复制游标的跨 run 度量错误，补充按行着色像素及度量不变回归
  - [x] Pango 颜色/字体/下划线/删除线范围覆盖改用原生 AttrList.Change；嵌套覆盖、透明清除和范围外保留的 1x/2x 像素及字体度量回归通过
  - [x] Linux OpenGL（llvmpipe）2x / 10 MiB 编号窗口宽度往返复验；显式光标导航优先于浏览锚点，整数 DIP 边界请求收敛，三平台原生离屏回归及 Linux OpenGL/Software 2x 末尾导航通过
  - [x] Linux XIM 支持样式协商及内联预编辑回调；增量字符/UTF-8 caret、Reset/销毁回归与 race 通过
  - [x] Linux OpenGL（llvmpipe）2x：1 MiB Clipboard 精确核对，Fcitx 内联选区替换、取消、普通输入与组合提交分组验证
  - [x] 原生组合提交来源经 IMCommit 传递；XIM root-style 相邻输入 undo/redo 验证；Linux Software 2x 提交与 undo 验证
  - [x] Fcitx callback 候选定位明确 libX11 版本限制：1.7.5 拒绝，临时加载 1.8.4 验证跟随；不修改系统库或补偿坐标
  - [x] Software 形状/clip 无交集时跳过绘制；填充/描边/阴影/旋转图片 1x/2x 像素回归，原生 TextView 末页全选不污染状态栏
  - [x] XIM 服务销毁通知失效 XIM/XIC 并取消预编辑；Software 2x 原生失联后选择/复制/关闭与包内生命周期回归通过
  - [ ] XIM 原生同步调用期间服务退出：libX11 等待回复不处理销毁事件，Reset 阻塞仍为已知限制；不与失效句柄修复混为一谈
  - [ ] 用户验收：IME/Clipboard/双向导航、计时器交互及 HiDPI 的跨平台窗口场景；不作为后续开发前置条件
- [x] UI TextView/Model 与 TextInput 选择/只读/Submit 薄适配；重建状态保持、连接清理和 Snapshot 覆盖
- [x] UI TextView 文本值绑定与两类编辑器 BindSelection；直接协调已有 TextModel，保留 Model/OnChange 高级路径，不新增 GUI API
- [x] TextInputView/TextViewView 可选声明统一采用独立 bits.Bitmap；保留属性 bool，覆盖显式零值、默认值恢复和基础修饰符隔离
- [ ] 文本/选区值绑定的窗口验收：Notes 输入、IME 组合、回传重建、撤销/重做、外部替换与范围选择；保留共享模型 1/10 MiB 场景
- [x] tests/window/ui/textediting；Linux Software 1x 单行 Submit、重建保持、主题切换与共享编辑/撤销阶段验证
- [x] UI Linux Software 2x / 10 MiB：全文剪贴板参考核对、单行归一化/Submit、重建/主题/只读、IME 取消/提交/撤销、原生 Cluster/RTL 与组合期间关闭验证
- [x] UI Linux OpenGL（llvmpipe）2x / 10 MiB：重建、亮暗/主题色切换后的内容与选区保持，全文 Clipboard、组合字符/emoji、RTL 删除撤销核对
- [x] Linux 普通键入环境核查：缺失服务的 @im=fcitx 导致 XOpenIM 失败；同一独立桌面改用 @im=none 后 UI OpenGL 2x 逐键 draft/Submit/复制精确核对通过，补充 GUI/UI 用例启动条件
- [x] Linux UI Software 1x：fr AZERTY 原生字符、死键与 AltGr 输入，单行和 1 MiB 共享多行全文独立核对；运行中切换 us intl 后 Compose 字符提交通过，补充窗口用例操作步骤
- [x] 文本编辑开发交付：补齐三平台窗口运行说明及 GUI -accept-tab；本机插入/撤销/默认不消费/只读回归，Windows/macOS GUI+原生排版+输入工厂离屏复验、相关 race 和三平台窗口目标编译

## P4 · 系统集成

- [x] 可选 `cmd/goui`：TOML、doctor/generate/build/package，Windows EXE / macOS app / Linux dir；见 [构建打包](DesignBuildPackaging.md)
- [x] 命令逻辑／资源像素／文件保护／真实 Go 编译与打包测试，全仓与命令包 race；Windows amd64、macOS arm64、Linux amd64 工具／窗口目标编译；Linux X11/XFCE Software 1x 安装树二进制启动／自动关闭、WM_CLASS 与 desktop 文件校验
- [x] Windows 10 22H2 amd64 / macOS 15.7.7 arm64 原生构建、图标及启动／缩放／关闭验收；不自动安装或修改安全设置，具体范围见构建打包设计
- [x] macOS `/var` 与 `/private/var` 别名导致的命令测试误判修正：采用实际目录身份比较，旧测试原生复现失败，新测试、完整命令包、race / vet 原生通过；本机全仓及命令包 race / vet 通过，不修改生产代码
- [ ] Linux 启动器安装集成；Linux arm64 工具／窗口编译被已知 libc SYS_PIPE/SYS_POLL 阻塞。不含权限、签名、DEB/RPM 或自动安装

- [x] OpenURL/OpenPath 三平台原生实现、GUI/UI 运行时命令及错误反馈；设计见 [外部打开](DesignExternalOpen.md)
- [x] 输入、URI 转换、原生错误释放、GUI/UI 错误透传与退出测试；相关 race 测试及 Windows/macOS 交叉编译
- [ ] example/external_open 三平台真机打开验证（浏览器、文件、目录、自定义协议）
- [x] FileDialog 已迁移访问资源与操作错误结果，见 DesignFileAccess
- [ ] Clipboard 错误反馈尚未迁移，见 [未来路线](Roadmap.md#future-clipboard)；不改 Settings 的有效默认值策略
- [ ] Application 单托盘图标、可访问名称和点击信号
- [ ] 三平台运行期本地通知能力探测与发送
- [ ] Windows 只使用可动态加载的系统能力，不增加强制 SDK runtime

- [x] X11 拖放预览与动作光标分离；tab_detach/tab_transfer 默认连续体验，显式参数保留严格验收。第 27 节原单标签限制已按第 28 节改为允许移入已有窗口。无合成器窗口外观仍未验收。

## 持续要求

- [ ] 每项平台能力按 `platform -> gui -> ui` 推进
- [ ] Direct2D、OpenGL、Software 的坐标、clip、Transform 和 HiDPI 语义一致
- [ ] 新控件覆盖布局、输入、焦点、信号、生命周期和语义快照
- [ ] 每个切片提供自动测试和可重复的三平台真机验收步骤
- [ ] 完成修改前运行 `go test ./...`

## 已验证基础

- [x] Linux 绑定保持分包：XSync 按值结构体改用 cgo，Cairo/Pango/GLX/Xlib 的 C int 返回值显式按 int32 接收，GLX 四组 int* 输出修正为 int32；核心库缺失允许 panic，可选扩展支持判断保留。
- [x] 本轮 Linux x64 无桌面 ABI 验证：`TestFormatStrideForWidth`、`TestSwapIntervalSignedResult`、`TestValueABI` 及三个包 race 通过；Pango 离屏测试通过。用 Git HEAD 旧实现的 Go overlay 重跑 Cairo/GLX 回归，两者均因把 -1 解释为 4294967295 失败，现实现通过。
- [x] 本机 `go test ./...` 通过；涉及的 Cairo/Pango/GLX/Xlib/XSync 包及 Cairo/GLX/Xlib/XSync 测试目标 Linux arm64 交叉编译通过。未进行 arm64 原生运行或新增桌面交互验收；全仓运行保留既有桌面依赖和图片输出测试。
- [ ] Linux arm64 全仓编译仍被既有 `platform/linux/libs/libc/syscall_linux.go` 阻塞：29 行 `syscall.SYS_PIPE`、61 行 `syscall.SYS_POLL` 未定义。`GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build ./...` 及单独构建 libc 均失败；该文件与 HEAD 一致，本轮未改动内核 syscall 路径。

- [x] Windows POINT 按值调用和 OLE POINT 回调统一使用 goexlib/cgo，绑定层移除手工坐标打包及架构分支。
- [x] Windows x64 真机无窗口 ABI 回归（Windows 10 19045，2026-10-01）：`TestPointValueABI`、`TestDropTargetPointABI`、`TestDragSourceIdentity` 通过。独立整数调用端核对 POINT 布局/按值调用、负坐标和边界值、64-bit 句柄、OLE 回调寄存器/栈参数及 HRESULT；本轮不重复拖放交互验收，后端/缩放不适用。
- [x] 本轮本机 `go test ./...`、Windows amd64 两包测试目标交叉编译通过；远端执行前校验测试归档 SHA-256。Linux/macOS 无实现变更，未重复远端验收。

- [x] 三层架构与跨平台 Window/Popup/EventLoop
- [x] Path、Transform、clip、线性渐变、BoxShadow 和 HiDPI
- [x] 持久 Image 与 TextLayout/Painter 文字图片缓存
- [x] 约束布局、LinearBox、ScrollView、ScrollBar、ListView
- [x] Button、Label、Image、TextInput 和 Menu
- [x] IME、Clipboard、Settings、FileDialog
- [x] 声明式 `ui`、语义快照和开发自动化协议

</details>

## 通用文本扩展与 SourceView 接入复查（2026-10-16）

- [x] 保留并验证批量编辑、三端 Tab 间隔和剪贴板结果接口；迁移已有调用方。
- [x] 修正 Pango 绑定边界、Windows 写入所有者、X11 期限/退出/迟到回复及 UI 受理结果。
- [x] 无文本/空文本统一为 ("", nil)，空粘贴不删除选区，不增加历史或错误信号。
- [x] 本机全仓、相关 race、两台远端原生 Tab/剪贴板及 SourceView 联调已验证。
- [x] 分别记录 Windows/macOS 纯基线可复现的完整测试失败、既有 vet 诊断和独立发布限制；
  详见 [实施与验收记录](PlanSourceViewExtensions.md)。未将这些失败算作通过。
- [ ] GOUI 发布包含这些接口的版本后，更新 SourceView 依赖并完成关闭 workspace 的独立验证。


## DirectWrite 全范围前景覆盖（2026-10-16）

- [x] 复现完整重着色累积旧颜色范围；保持公开接口及部分覆盖语义，完整覆盖时回收旧记录。
- [x] Windows 原生回归修复前失败、修复后 1000 轮记录数有界；DirectWrite 包测试通过。
- [x] Linux GOUI 全仓测试及 SourceView 三端原生度量/位图联调通过，细节见 DesignTypography 第 14 节。
- 修正提交 `227220a`；未发布，不修改已有发行版或将尚未发布的修正写成可获取依赖。

## 单层菜单键盘导航（2026-10-16）

- [x] 通用 PopoverMenu 支持上下/Home/End、Enter/Space、可用项跳过和虚拟行活动快照。
- [x] 本机全仓、远端 Windows/macOS 菜单逻辑和 SourceView 原生排版测试通过。
- [x] SourceView 在独立 X11 桌面以 Software 1x/2x、OpenGL 1x 验证菜单键盘/指针操作。
- [ ] Windows/macOS 菜单桌面验收及跨层子菜单；细节见 [PlanMenuKeyboard](PlanMenuKeyboard.md)。

## TextInput / TextView 占位提示（2026-10-19）

- [x] `1ada17e` 增加 Placeholder / SetPlaceholder、每视图缓存与资源释放、IME 显隐、
  独立语义字段及 Basic / Modern 的 placeholder 前景；模型、选区、历史及滚动范围不变。
- [x] `c6827e9` 增加 UI 两种编辑器的 Placeholder 属性；省略时恢复为空，保留编辑状态。
  契约与 Qt / GTK 文档取舍见 DesignTextEditing 的 Placeholder 小节。
- [x] 新增 `tests/window/gui/textplaceholder`：检查提示像素及裁剪、测量/基线、真实值/历史、
  焦点、共享模型、换行、字体/主题、只读/禁用、卸载/重挂载；支持截图与保留窗口检查。
- [x] 本机 Linux amd64 / Go 1.25.8 / X11 / Xfwm4 / Pango：全仓非缓存 2545 通过、
  15 既有跳过、0 失败；GOWORK=off 全仓通过；gui/ui/两主题 race 通过。
  新窗口 Software 1x/2x、OpenGL 1x 通过，桌面键盘输入、清空及共享编辑/撤销已观察。
- [x] macOS 15.7.7 arm64 / Go 1.24.9 / CoreText：受影响包通过；新窗口 Software 1x、
  OpenGL 2x 通过。Windows 10 19045 amd64 / Go 1.24.0 / DirectWrite：受影响包通过；
  新窗口从 RDP 交互会话启动，Direct2D 1x 全部断言通过并生成截图，实际 Painter 日志已观察。
- GOUI 全仓远端仍有既有失败：macOS TestWindowInteractionCapabilities 的错误值断言；
  Windows Direct2D 渐变/描边渐变像素及 Win32 TestWindowStyle 断言，均在原 903daf8 复现。
  Windows SSH 会话的原平台窗口用例和新程序初始布局超时，按会话限制记录，不计为通过。
- GOUI vet 仍报告既有测试的跨包未具名结构字面量；新增 placeholder 文件无该诊断。
  没有弱化断言或扩大 skip，也没有顺带修改平台实现。
- SourceView FindBar 已移除模拟 Label，迁移到正式接口，八语言、浮层、键盘和声明式专项
  在 Linux 通过；其 macOS 原有计数/展开高度/菜单语言场景失败在修改前两仓复现。
- [ ] 真实中文 IME、混合显示器 DPI 与三端完整后端矩阵；包内已覆盖预编辑显隐和状态隔离。
- 新程序仅创建窗口及可选 PNG。全仓沿用既有桌面测试：Windows/macOS 的 TestClipboard
  会覆盖真实剪贴板，本次运行没有保存原内容；原有窗口与图片写入副作用保持不变。

## SourceView 项目与技能入口（2026-10-19）

- [x] 双语 README 增加可选 SourceView 项目入口及其应用开发 Skill 的安装指引。
- [x] goui-app 按需指向 SourceView 仓库维护的技能；不在 GOUI 保存副本、增加模块依赖或自动安装技能。
- [x] 技能格式、Markdown 本地链接/图片路径及差异检查通过；Linux amd64 / Go 1.25.8 / 独立 X11/Xvnc/Xfwm4 测试桌面上 `GOWORK=off go test ./...` 通过（基线 `136e775`）。首次测试桌面进程退出导致显示连接失败，重启并保持服务后重跑通过。
- 本次仅修改文档和技能指引，未做跨平台桌面或实际技能安装验收；SourceView 接入/定制样例在其仓库工作区编译及测试通过，独立依赖限制由其技能入口和实施记录说明。

## Demo 文本占位提示（2026-10-19）

- [x] 文本页的现有 TextInput / TextView 分别使用单行／两行 Placeholder；新增提示和清空操作说明覆盖八语言，不替换初始样本或持久模型。
- [x] 回归覆盖用户清空后切换八语言及重建页面：内容保持为空，模型、修订及撤销／重做历史保留。同步 DesignDemo 与示例操作说明。
- [x] 基线 `6ad3254` 加本次源码的干净快照，不含其他未跟踪源码；Linux amd64 / Go 1.25.8 / 独立 Xvnc/Xfwm4 中执行 `GOWORK=off CGO_ENABLED=0 go test -json ./... -count=1`：2207 项通过、10 项既有跳过、无失败。既有测试的窗口／图片副作用限定在快照及测试桌面。
- [x] 同源交叉构建的产物经 SHA256 校验，在 macOS 15.7.7 arm64 / CoreText 与 Windows 10 19045 amd64 / DirectWrite 原生运行：Demo 57 项、resource 4 项均通过，无跳过或失败；包含新回归及八语言资源检查。
- [x] Linux X11/Xfwm4 / Software 1x 的实际 Demo 操作：清空显示提示、输入隐藏、撤销恢复原文、重做恢复空内容、只读阻止输入、跨分类保留内容，以及中／英／德和亮暗切换通过。
- [x] Windows RDP 交互会话 / 请求 Direct2D 1x 的实际 Demo 操作：单行／多行清空、输入、撤销／重做、只读、中／英及亮暗切换通过；保留正常窗口输入路径。
- [x] 复用 `tests/window/gui/textplaceholder` 在 macOS Software 1x、Windows RDP Direct2D 1x 原生执行，实际 Painter 与排版后端日志已核对，退出码 0。三种样式的提示像素／裁剪、正文／历史、焦点、共享模型、换行、字体／主题、只读／禁用及重挂载断言通过。
- macOS Demo 已启动并观察初始画面；本轮 VNC 点击和 Tab 未引发可观察反馈，Demo 的手工输入／语言／主题操作不计为通过，以上专项窗口结果不能替代它。未修改框架规避会话问题。
- 验证工具曾遇 Windows 标准输入传输停滞、PowerShell 未加引号的 `-test.v` 参数拆分，以及 zsh 的只读 `status` 变量；分别改用校验 SHA256 的临时 HTTP 传输、字面参数和 `/bin/sh` 后完成验证，未更改控件或弱化断言。
- 未执行真实中文 IME、混合 DPI、2x 及完整后端矩阵，本次也未重跑远端全仓测试或改写既有失败。测试产物和截图在仓库外；本次操作未读写剪贴板、用户文件或系统主题设置。

## v0.2.0 Demo 发布版本修正（2026-10-19）

- [x] Demo TOML 版本同步为 `0.2.0`、build `1`；从 `v0.2.0` 的干净源码仅应用
  这一配置差异，重新构建 Linux amd64、Windows amd64、macOS arm64，无功能源码变更。
- [x] 本机 Linux amd64 / Go 1.25.8 / 独立 Xvnc/Xfwm4 执行
  `GOWORK=off CGO_ENABLED=0 GOFLAGS=-trimpath go test -json ./... -count=1`：
  2207 项通过、10 项既有跳过、0 失败；既有窗口和图片输出限定在测试桌面与快照。
- [x] Windows 最终 PE 的文件／产品版本和清单版本为 `0.2.0.1`，含图标和 GUI 子系统；
  Linux Software 1x 的实际二进制启动为可见窗口，正常 Alt+F4 退出。Linux 单文件不嵌入
  TOML 版本，本次重建与上一附件逐字节一致；不宣称窗口功能全矩阵验收。
- [x] macOS 15.7.7 arm64 在桌面会话沿用现有 Developer ID 签名并重新公证，任务
  `d2c1399f-b03e-43b7-9489-80a99fe50e8e` 为 Accepted；最终 ZIP 解压后包版本
  `0.2.0`／`1`、签名、票据和 Gatekeeper（Notarized Developer ID）均通过。
- [x] 更新 v0.2.0 Release 的 Windows／macOS 附件、SHA256SUMS、BUILD-INFO 和双语说明；
  已发布标签仍指向 `798a523a5e231ecfc163b8d375c797cd826d2f6a`，不重写历史。
- 本轮未重跑 Windows/macOS 的桌面交互或完整后端／DPI 矩阵；Linux arm64 仍有既有
  SYS_PIPE／SYS_POLL 编译阻塞，无对应附件。临时产物、公证日志及旧附件备份在仓库外。

## GUI 文本测试组织（2026-10-22）

- [x] 将 18 个文本测试文件归并为共用 helper、TextEditor／TextInput／TextView、
  原生 helper 及三个平台入口，共 8 个文件；Label 保留自己的用例，通用的
  ScrollView 测量重入用例归还 `scroll_view_test.go`。不调整生产代码、
  `gui/textedit`、IMContext、UI、主题及独立窗口程序。
- [x] 归并涉及的 298 个声明中移动 147 个；Go token 校验确认原声明全部保留且内容
  一致，包括文本文件原有的 118 个 Test 声明（含平台重复入口）和 2 个 Benchmark。
  校验保留平台后缀的适用范围，不以移动文件改变平台覆盖。
- [x] Linux amd64／Go 1.25.8，无 DISPLAY／WAYLAND_DISPLAY：整理前执行
  `go test -json ./gui`、整理后执行 `go test -json ./gui -count=1`，均为 914 项测试／子测试
  通过、无失败或跳过；活动用例名称集合一致。未创建桌面窗口。
- [x] 单独恢复已存在但未接入平台 Test 入口的三个原生验证 helper：编辑导航、
  文档末尾定位与调整宽度后的视口锚定；恢复入口与纯归并分项提交和验证。
  三个平台各增加三个入口，执行原生调用的 goroutine 仍在 helper 内锁线程。
- [x] 入口恢复后，Pango 锚定用例首次失败：`width=532 scroll=944 want=921`。
  核对发现旧预期把内容坐标直接当作原生行坐标，遗漏段落的 `textOffset` 基线投影。
  修正测试采样和预期的双向坐标换算；独立原生行参考、原断言及 1 DIP 容差不变，
  不更改生产代码或增加 skip。无显示连接执行三个 Pango 用例，含两个导航子测试
  共 5 项通过；原有 GUI 测试保留，活动测试／子测试总数由 914 增至 919。
- 无显示连接时 `go test -json ./...` 未通过：既有
  `platform/typography/test.TestTypography` 创建平台失败（`can not open display`）；
  不修改该测试或运行开关。
- [x] Linux amd64／Go 1.25.8，在独立 Xvnc 1.12.0／Xfwm4 会话运行最终
  `go test -json ./... -count=1`：2720 项测试／子测试通过、15 项既有跳过、0 失败。
  Pango 和 GUI Software 离屏用例实际运行，光栅化用例仍覆盖 1x／2x；这不是手动
  窗口交互验收。既有全仓测试在该隔离会话创建窗口／读写剪贴板，并更新原有 PNG
  产物；本轮未添加这种副作用，产物不提交，未操作用户桌面或剪贴板。
- [x] 无显示连接执行 `go test -race ./gui ./gui/textedit ./ui -count=1` 时，
  textedit／ui 通过，gui 仅遇上述旧预期失败；修正后
  `go test -race ./gui -count=1` 通过。
- [x] 最终 GUI 测试分别以 `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go test -c ./gui`
  和 `GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go test -c ./gui` 交叉编译通过，
  产物置于仓库外；本轮未在 Windows／macOS 原生执行或进行桌面验收。
- [x] 从已提交源码导出干净快照，仅叠加本轮四个原生测试文件，排除用户未提交的
  生产代码合并及未跟踪文件；`GOWORK=off go test ./gui -count=1` 通过。
  Go token 复核确认：归并后的原声明中，仅原生锚定 helper 有上述预期换算调整，
  另新增九个按平台限定的 Test 入口。
- 用户正在合并的 TextEditor 生产文件、已暂存删除及其他已有工作区改动不属于
  本轮提交；按文件核对内容与暂存差异保持原样。SourceView 仓库未修改。

## 代码注释语言与准确性（2026-10-22）

- [x] 按读者区分语言：面向使用者的库代码、公共 API 和正式示例使用英文注释，
  测试用例、测试辅助代码及 `tests/window` 的开发者操作说明保持中文。
  此约定已写入 GOUI `AGENTS.md`。
- [x] 修正上次整理范围过大的问题：恢复本轮翻译过的单元测试和窗口验证说明，
  保留正式示例中 8 个 Go 文件及一份 TOML 配置的英文注释。测试目录中的 TOML
  注释恢复中文；界面文案、翻译资源、Unicode 样本、配置值和未跟踪文件保持原样。
- [x] 修正 SubImage 沿用父图坐标的说明、已支持的 Tab 导航及过时阶段名称，
  补充共用 fixture 的全局状态／计时／清理边界、窗口入口的线程要求和基准测量范围。
  窗口入口保留环境、启动方式、初始状态、逐项操作／预期、平台差异、副作用、
  复位和退出说明；修复剪贴板空字符串参数的引号，补齐打包命令的 config／target，
  按当前实现修正可配置 macOS 签名行为，并移除指向未跟踪例程的说明。
- [x] 事实修正及补充说明在测试中使用中文保留。全部 664 个 Go 文件的非注释
  token 序列与修改前一致；正式示例的英文注释不受本次恢复影响。TOML 非注释
  内容逐字节一致，程序与测试逻辑未改变。
- 复查发现 `tests/window/widgets/ui_progress_bar` 的 Check 在 busy 且 visible 时
  仍期待两个活动 Timer，而 `widgets.ProgressBar` 已通过 Root 帧信号驱动动画。
  这是用例断言与实现的现存差异，本轮在入口标注，未调整断言或计入通过场景。
- [x] Linux amd64／Go 1.25.8，在仓库外干净快照与独立 Xvnc 1.12.0／Xfwm4
  会话执行 `GOWORK=off go test -json ./... -count=1`：2388 项测试／子测试通过、
  10 项既有跳过、0 失败。快照仅包含已跟踪源码和本轮注释修改，不包含用户的
  未跟踪源码；既有测试的窗口、剪贴板操作限定在独立 X11 会话，PNG 产物留在快照。
- [x] `gofmt -l`、`git diff --check`、编译指令比较、Go token 与 TOML 内容比较通过。
  本轮未逐项执行独立窗口例程，也未单独重跑 Windows／macOS 编译或原生测试；
  源码说明核对及测试程序的编译不能替代真实输入／外观验收。
- [x] 恢复测试中文说明后，在同样的 Linux／Go／Xvnc／Xfwm4 环境，以仓库外
  干净快照再次执行 `GOWORK=off go test -json ./... -count=1`：2388 项通过、
  10 项既有跳过、0 失败。全部 Go token／编译指令、正式示例内容及 TOML 配置
  内容核对通过；测试和断言逻辑保持不变。


## 2026-10-24 超大滚动坐标的显露与范围取整

- 基线 `69c8d99`；修正 gui/scroll_view.go，保持公共几何和滚动接口不变。目标末端和内容减视口先用 float64 运算，再按包含目标所需的方向转换为可表示 float32；超宽目标仍优先首端，两个轴同规则。
- 旧版纯逻辑回归失败：start=270000032、size=71、viewport=400 的显露结果仍隐藏远端；宽 270000064、高 1000000000 的虚拟内容在最大滚动值仍不能显示末端。新回归对高精度不等式断言，不只比较两条实现。
- Linux amd64 / Go 1.25.8：ScrollView 专项、相关 race 与 `go vet ./gui` 通过；独立 Xvnc/Xfwm4/Software/Pango/1x 下 `go test ./... -p 1 -timeout 120s` 全仓通过，既有生成 PNG 没有新增或改变。
- SourceView 使用其基线 `094d46b` 加本次显露修正进行联调；184500131 字节 JSON 在 Software/Pango 的应用缩放 1x、1.5x、2x 下，通过正常事件 End/Left/Right、光标像素和最大化/恢复断言，专项程序维护在扩展仓库。旧生产文件经 Go build overlay 同环境复现 End 光标不可见。
- SourceView 全仓工作区测试、race/vet 及 Windows amd64/macOS arm64 `CGO_ENABLED=0 go build ./...` 通过，包含本次 GOUI 改动；未执行 Windows/macOS 原生桌面、GPU 或混合 DPI 验收。不据主动截图程序的心跳日志声称性能提升。
- 未修改 typography、声明式协议、依赖版本或无关工作区文件；测试应用及桌面均为本次独立显示，结束后关闭。

## 2026-10-28 全控件 padding 四边化

- 目标：把 gui/widgets 所有公开 padding 从标量改为 `geometry.Insets{Left, Top, Right, Bottom}`，
  `layout.LinearLayout`/`WrapLayout` 与 `Constraint` 同步；ui 保留 `.Padding(n)` 统一简写，
  新增 `.Paddings(geometry.Insets)`。padding 仍是布局值，不进入 style。
- 范围：Button、MenuButton（内部）、HeaderBar、LinearBox、WrapBox、CheckButton、Switch、
  DropDown、TextInput、TextView，以及 table header/tree row/tab body 的内部非公开内容内缩；
  Menu/Popover/Tooltip/Table/Tree/Tabs 不新增公开 Padding API。圆角安全 inset、滚动条槽和
  window resize 边保持既有标量几何。
- 默认值：除 TextInput 为 `{8,4,8,4}` 外，其余控件保持原先的等值 padding（Button/CheckButton/
  Switch/DropDown/MenuButton 6、HeaderBar 8、TextView 4、容器 0），机械迁移阶段视觉不变。
- 新增回归：`geometry.Insets` helpers、`Size.Insets`、`Constraint.Insets`、Linear/Wrap 非对称
  padding、Button/HeaderBar/TextInput/TextView/CheckButton/Switch/DropDown 非对称几何与 baseline、
  ui `.Paddings` 覆盖和默认恢复、逐边非法值归一化。
- `ui` 四边修饰器命名为 `.Paddings`；`Padding(n)` 保持统一简写。TextInput 默认水平 8 DIP
  用于给 1–2 DIP 焦点边框留白，TextView 仍为 4 DIP。
- 验证：`go test` 全仓（排除工作区中既有的未跟踪、无法编译的 example 临时目录）、
  `go test -race ./core/geometry ./layout ./gui ./ui ./widgets ./widgets/ui`、
  Windows amd64/macOS arm64 `CGO_ENABLED=0 go build`、`go vet` 通过。
- 独立 X11（Xfwm4、Software、1x/2x）窗口验收：TextInput 默认/聚焦/输入，CheckButton 点击与
  计数，Switch 点击；焦点 2 DIP 边框下文字 origin 不移动。未执行 Windows/macOS 原生桌面验收。

### 2026-10-29 Review 修正

- 基线 `feature/widget-padding@bc83819`。TextView 的 Snapshot 按正文 clip 换算文档范围，
  排除被 padding 完全遮挡及恰好始于下边界的段落；内容区任一轴为空时返回空文本范围。
  保留按段落截取、至多 4096 字节和不额外排版的既有策略。
- LinearLayout / WrapLayout 的基线偏移统一使用 Arrange 的实际内矩形原点，覆盖父约束
  使高度小于、等于或大于上下 padding 总和的情况；不改变矩形内缩或子内容溢出策略。
- 修正使用方 Skill 中的 `SetPadding(20)` 示例为 `SetPadding(geometry.UniformInsets(20))`；
  同步 DesignLayout / DesignTextEditing 的基线和快照坐标约定。
- 新增 `TestTextViewSnapshotRespectsContentPadding` 和
  `TestLayoutBaselineUsesClampedPaddingOrigin`：旧实现确定性失败，修正后通过。
  前者独立断言文本和 UTF-8 范围、非对称留白、滚动、小数边界和空内容区；后者覆盖
  Linear/Wrap、横纵方向及 CrossBaseline，并独立核对测量和最终布局的基线。
- Linux amd64 / Go 1.25.8，在仅含已跟踪源码和本次修改的干净副本、独立 Xvnc/Xfwm4
  会话执行 `GOWORK=off go test -json ./... -count=1`：2645 项测试／子测试通过，
  10 项既有跳过、0 失败。既有测试的桌面副作用限定在该会话，结束后关闭本次会话。
- `go test -race ./core/geometry ./layout ./gui ./ui ./widgets ./widgets/ui`、
  Windows amd64 / macOS arm64 `CGO_ENABLED=0 go build ./...` 通过；Skill 中的命令式
  应用示例单独提取后编译通过。未执行独立窗口交互验收或远端原生运行，交叉编译不代替桌面验收。

## 2026-10-29 Label 格式化文本

- 设计见 [DesignLabel](DesignLabel.md)。当前分支 feature/label-format-text，基线 756ced1。
- 本轮仅实现格式化文本：独立 textformat 解析/转义、局部文字样式、Label 排版/缓存/纯文本
  语义、现有 UI 入口与窗口例程。不实现 Selectable、选区、复制或编辑控件的格式解析。
- [x] 解析、样式、GUI/UI 和语义实现及包内回归。
- [x] 本机独立 X11 全仓/race/Software+OpenGL 1x/2x 验证。
- [x] Windows/macOS 远端原生运行与桌面检查（Windows RDP 的 WGL 环境缺口见下）。
- [x] 按既有风格分组提交已验证实现：解析／样式、Label／语义、窗口例程／设计文档。

- 本机 Linux amd64 / Go 1.25.8，在仅含已跟踪源码与本轮新增文件的副本、独立 Xvnc :73 /
  Xfwm4 会话执行 `GOWORK=off go test -json ./... -count=1`：2673 项测试／子测试通过，
  10 项既有签名／手动桌面测试跳过、0 失败；未纳入用户已有的未跟踪测试或其他代码。
- `go test -race ./textformat ./style ./theme/basic ./theme/modern ./gui ./ui ./widgets -count=1`
  通过；`GOMAXPROCS=4 go test ./textformat -fuzz '^FuzzLiteral$' -fuzztime=10s` 通过，
  执行约 59 万次字面值往返输入。Windows amd64 / macOS arm64 `CGO_ENABLED=0 go build ./...` 通过。
- GUI 与 UI 两个例程在 Software / OpenGL、1x / 2x 的本机窗口矩阵通过。GUI 使用同一
  原生排版后端、手工给定范围的独立 TextLayout，逐像素核对预乘 RGBA 和混合字号 baseline；
  UI 核对源码与纯文本、Snapshot、BindText 无全局重建以及主题／语言重建后 Widget 身份。
  X11 正常鼠标点击切换 Light / Check 和改变窗口宽度后通过；PNG、日志均在仓库外。
- macOS 15.7.7 arm64 / CoreText：七个相关包的回归测试原生运行通过，GUI/UI 例程在
  OpenGL / Software、1x / 2x 共八次运行通过。通过桌面 Terminal 启动，并以 VNC 观察
  亮暗窗口、实际点击 Light / Check；修改后 UI 例程重新完成矩阵。二进制按 SHA-256 校验。
- 窗口检查不假定定时通知晚于首次绘制：RenderWidget 调用前等待有效分配，保留超时和
  后续独立断言，避免 Windows 2x 下首次 WM_PAINT 尚未布局就截图。不新增框架时序补偿。
- 以上不代表真实 IME、所有字体、实体 GPU 或未实现选择／复制的验收；已有桌面测试的
  窗口副作用限定在独立会话，本轮创建的原生测试窗口在验证后关闭。

- Windows 10 22H2 amd64 / DirectWrite：七个相关包的回归原生运行通过，GUI/UI 在
  Direct2D / Software、1x / 2x 共八次运行通过，二进制按 SHA-256 校验。
  RDP 中 OpenGL 的首个 GUI 1x 运行在创建 Painter 时失败：
  `create opengl context err: can not choose useful pixel format`；未进入 Label 绘制。
  该会话的其余 OpenGL UI/2x 场景未执行，不能记为通过，也未以其他后端回落代替。

- Windows RDP 中观察 Direct2D 1x 的实际亮暗窗口，并通过正常鼠标事件点击 Light / Check；
  格式化行与 reference 同步通过。保留窗口及临时 Terminal / cmd 在操作结束后关闭；
  保留原有远端连接，恢复 macOS 输入源，不修改系统主题、语言或安全设置。


## 2026-10-29 格式文本职责收敛

- 基线 e112661。设计与修订见 DesignLabel、DesignWidgetSnapshot、DesignDropDown。
- [x] textformat 移到 gui/textformat，保持纯解析包；更新库／窗口例程及资源文档的导入。
- [x] 删除 gui 与 widgets 两套同义文本重解析；已有 Label 读取其 PlainText 缓存。
  TabPage 标题没有对应的 Label，在构造／SetTitle 时使用统一 PlainText 入口保存显示标题。
- [x] 保持 Tooltip 的纯文本契约，内部 Label 使用 Literal 保护文字，Snapshot 与显示一致。
  DropDown 自定义展示优先提供自身 Snapshot.Text，未提供时原样保留模型语义名称。
- [x] 补充默认／自定义 Delegate、字面标记、语义兜底与 Tooltip 显示／快照回归。
- [x] 包内与全仓回归、相关 race、本机独立 X11 例程及 Windows/macOS 编译。
- 本轮不修改平台、排版、GUI 更新调度或选择能力，不将上一轮远端结果算作本轮重新验收。

- Linux amd64 / Go 1.25.8，已跟踪源码加本轮新增文件的独立副本中运行
  `GOWORK=off go test -json ./... -count=1`：2679 项测试／子测试通过，10 项既有跳过，
  0 失败；没有纳入用户原有未跟踪文件。新增 Tooltip／自定义 DropDown 回归在修改前
  e112661 的副本中失败，修正后通过；默认 Label 用例改为真正的默认 Delegate。
- `go test -race ./gui/textformat ./gui ./ui ./widgets -count=1` 通过；标题显示缓存最终
  调整后再次执行全仓、widgets race 及 Windows amd64／macOS arm64 编译，通过。
  `go list -deps ./gui/textformat` 确认不依赖 gui 本包或 platform。
- 独立 Xvnc/Xfwm4 会话 :73 中，GUI/UI Label 例程在 Software / OpenGL 的 1x / 2x
  共八次运行通过；没有修改排版或后端行为。
- Tooltip 例程初次在无合成器会话中报告 `tooltip missing or stole focus`，修改前版本
  也复现；已核实该会话 `_NET_WM_CM_S0` 无 owner，透明 Popup 不具备创建条件。
  替换 WM 的过渡阶段另一次运行报告 `window not activated`。没有修改断言或框架来兜底。
  在全新、稳定启用合成器的独立 :74 会话中，既有 GUI Tooltip 自动例程的 Software 1x
  与 OpenGL 2x 均 PASS，覆盖等待、点击／滚轮、禁用、Escape、更新、焦点和模态切换。
- 本轮没有远端原生运行；Windows/macOS 仅记为编译通过。测试程序、日志、配置及构建
  产物放在仓库外，验证后关闭本轮独立会话，保留用户已有桌面。


## 2026-10-29 Label 例程标题栏布局修正

- 基线 0e1e7d9。GUI/UI Label 例程原来对根 VBox 留白，使 HeaderBar 下移并失去顶部
  按钮高度查询资格。保留框架顶部 HeaderBar 契约，只将例程留白移到独立正文容器。
- [x] 调整两个例程，入口说明正确布局；增加贴顶和自绘按钮垂直居中的窗口断言。
- [x] 本机独立 X11 合成会话的 Software/OpenGL 1x/2x、全仓及目标编译验证。
- Linux amd64 / Go 1.25.8，独立 Xvnc :74 / Xfwm4 合成会话：GUI/UI 两个例程在
  Software/OpenGL、1x/2x 共八次通过；Chrome 均启用，HeaderBar 与按钮组中心均为
  Y=20 DIP。OpenGL 1x 实际窗口截图复核通过；原有排版像素和绑定／语言断言保留。
- 干净源码副本 `go test -json ./... -count=1`：2679 项测试／子测试通过、10 项既有
  跳过、0 失败。两个例程的 Windows amd64 / macOS arm64 `CGO_ENABLED=0 go build`
  通过，本轮未执行远端原生验证。产物在仓库外，验证后关闭本轮独立会话。


### 移动正式平台入口收敛（2026-11-05）

- [x] 迁移共享窗口/队列至 platform/internal/mobile，保持固定启动 ABI。
- [x] 补齐 platform/darwin/ios 与正常平台工厂，复用既有排版和绘图。
- [x] 通过正式工厂重新验证两端 Software/GLES 与目标生命周期。
- [x] 将原生制作、无原生编译器消费、测试组包路径固化到仓库脚本。
- SafeArea、原生触摸/IME、正式组件发布及真机验收继续独立推进。

验收：独立 X11 受控副本全仓 3516 通过、10 既有跳过，mobile/mobilebase race 通过；
远端 Mac 的 Android API30 1x 与 iOS26.3 Simulator 3x，Software/GLES 四条正式工厂
路径及旋转/后台恢复通过，18 处原生截图采样通过。Windows/macOS 桌面仅编译，
iOS device 仅链接。首次 Scene 前 GPU、触摸/IME、安全区和真机仍未完成。
具体边界与材料见 DesignMobilePlatform 第 11 节；后续 Go 平台收敛见下文。


### 移动固定入口与 .syso 对照（2026-11-05）

- [x] 在仓库外验证 Go 汇编入口及 .syso，区分原版/临时修改的 Go 链接器。
- [x] 原版 Go 链接器 + 最小 .syso/Go 回调注册，在 Android/iOS Simulator 原生
  ABI harness 验证初始化、线程、GC、栈增长和回调；iOS device 只链接。
- [x] 保持原版 Go 链接器，比较现有最小 cgo 导出归档与 .syso 后，继续使用最小标准 cgo 入口。
- [x] 移除统一 C/Objective-C 窗口宿主模型依赖，平台适配回归 Android/iOS Go 包。

本轮未改生产代码或依赖；实验结果不等同于真实移动窗口/生命周期验收。
具体证据、失败与边界见 PlanMobileBuild 第 17 节。

## 移动端基座职责收敛（2026-11-05）

见 [PlanMobileConvergence](PlanMobileConvergence.md) 和
[DesignMobilePlatform 第 13 节](DesignMobilePlatform.md#13-go-平台适配与最小基座收敛2026-11-05)。
Android/iOS 适配迁回各自 Go 包，共享层仅保留队列、逻辑窗口和可撤销目标；移除
统一 C 宿主窗口 ABI。原生测试与 Java helper 内嵌 Go 生成器，维护工具改为 Go。
固定入口继续使用最小标准 cgo 归档与原版 Go runtime/cmd/link；UIKit 仅补充 SDK
协议元数据，不把 UI 适配塞回 runtime 基座。验证和未验范围记录在切片计划中。

移动 GLES 的包归属已按现有 GLX 方式修正：context 实现集中在 graphics/opengl，
窗口只提供原生目标、iOS drawable 层与生命周期许可；取消 NewGLContext 反向委托。
本机及 Android/iOS 模拟器复验结果见 PlanMobileConvergence 的包归属修正记录。

移动构建工具实现已从根 internal 收拢到 platform/mobile/base，包名与目录统一为 base，调用方使用 mobilebase 导入别名；
cmd/goui-base、cmd/goui-link 及文档已更新，新包与原运行时启动包独立。迁移后的冷缓存
回归、三目标消费链接与全仓验证见 PlanMobileConvergence；本轮未改原生行为。

下一阶段优先正式构建闭环：复用基座与现有 cmd/goui，设计组件选择、应用构建、
APK/IPA 组包与签名，以仅使用 platform 的例程完成 Android/iOS 真机安装、绘制与
前后台恢复。GUI 触摸、IME 和安全区域暂不实现。当前构建与启动解释见
[PlanMobileBuild 第 19 节](PlanMobileBuild.md#19-当前纯-go-应用的构建与运行路径2026-11-05)。

## 正式移动构建与真机闭环：开发设计（2026-11-05）

见 [DesignMobileBuild](DesignMobileBuild.md)。设计与首个本地组件实现分阶段推进，
尚未宣称已有物理设备验收。保持 build/package 分工，显式 build -package 提供
组合入口；目标是消费端只需 Go + goui + 开发者签名材料，原生组件由维护者预制。

- [x] 固化构建/启动解释、组件职责、命令与配置、标准库差异和真机验收边界。
- [ ] B1：本地组件索引、依赖选择、正式移动编译和构建记录；Android net 支持。
- [ ] B2：无测试宿主的 APK、开发/自有签名、4/16 KiB、Android 真机操作验收。
- [ ] B3：iOS bundle/profile/entitlements、Mac 参考与跨宿主签名、iPhone 真机验收。
- [ ] B4：一步组合构建、组件分发/许可、依赖正式版本与干净消费环境验收。

2026-11-05 已实现 B1 的本地 profile/原生依赖检查/正式编译和构建记录，B2 的生产
APK/持久化开发签名，以及 B3 的待重签 app/IPA；build -package 的一步组合也已
接入。独立消费环境三个目标通过，拒绝编译器零调用。B1 的自动归档组合、B2 的
16 KiB/物理 Android、B3 的自有证书/物理 iPhone、B4 的公开分发尚未整体完成，
上述阶段保持未勾选，不把部分交付等同于整阶段验收。

mobile_std 以公开 platform API 执行 Go1.25.8 官方 134 项顶层用例和4项额外检查。
最终 Android API30/Software/1x 与 iOS26.3 ARM64 Simulator/Software/3x 均为
PASS137/FAIL0/SKIP1、code0；原 skip 为 short 模式的 path/TestCleanMallocs。
独立 X11 全仓3531通过/10既有跳过，相关 race/vet/Windows/macOS 交叉编译通过。
具体环境、原始失败、源码一致性、产物及未验范围见 PlanMobileConvergence。

Go 1.25.8 下 iOS net、os/user、crypto/x509 的实际 CgoFiles 为空，仍需系统链接
依赖；runtime/cgo 继续由基座提供。Android net 则需要按需标准库归档。包清单核对
不等于 DNS/HTTPS/系统证书运行通过；联网和私有目录用例随 B1–B3 补齐。

## 2026-11-06 OpenGL 选边圆角收尖覆盖率修正

- [x] 复现 Linux llvmpipe / OpenGL / 1x 默认4DIP边框的异常亮点，修正 nanovgo。
- [x] 新增独立面积参考的窗口回归，本机独立 X11 与 Windows/macOS 原生验证。
- [x] nanovgo 提交 `4e8b4be`，发布并推送 `v0.0.13`，GOUI 使用正式 tag，无本地 replace。

单上边、16DIP圆角的尖端像素：独立椭圆面积积分预期 alpha=2.069/255，
Software=2，旧OpenGL=242，修正后OpenGL=4；相邻外部像素从239变为0。
同一新增断言在旧依赖下失败、新依赖下通过。修正采用原填充／AA片元中的面积
覆盖积分，不改GUI几何、样式或Painter接口，不增加pass、FBO或纹理。
适用边界与原算法回退见 [DesignBorderSides](DesignBorderSides.md#opengl收尖覆盖率2026-11-06)。

验证环境与结果：

- Linux amd64 / Go1.25.8，独立Xvnc :143 / Xfwm4合成器 / llvmpipe：
  graphics/corner_radius与gui/border_sides的Software/OpenGL、宿主1x/2x均通过；
  尖端另覆盖1/1.25/1.5/2x、旋转、clip、透明／不透明／渐变、ClearPath及后续
  普通绘制状态恢复。clear_path窗口回归的两个后端、1x/2x也通过，并复核实际窗口外观。
- macOS15.7.7 arm64：上述两个窗口例程的Software/OpenGL、1x/2x共八次通过。
- Windows10 19045 amd64：在交互桌面运行上述例程，Direct2D/Software、1x/2x
  共八次通过。SSH Session0尝试Direct2D时实际回退Software，被例程拒绝，未算通过。
  RDP的OpenGL像素格式限制仍在，本轮Windows OpenGL仅编译，未运行；移动GLES
  与旧WebGL未执行设备验证，不以桌面OpenGL通过替代。
- 正式tag下 `go test -json ./...`：4694通过、15项跳过、0失败；
  `go test -race ./style ./platform/graphics/utils ./gui` 和相关OpenGL／窗口包vet通过。
  nanovgo全仓test及race通过；vet仍有8项既有告警（unreachable与未命名字段），
  已用修改前源码overlay核对相同告警，没有扩大skip或放宽既有断言。
- 临时modfile曾因并行移动端提交后sum副本过期产生setup失败；同步最新sum后全仓
  通过，正式tag复验也通过。graphics/alpha不支持`-auto`，该错误启动未计为验收。

成本对照：同一llvmpipe/OpenGL/1x环境，16个选边图形，预热10次后100次
RenderWidget（包含GPU读回），旧版两次总耗时455.58/458.70ms，新版718.68/760.91ms，
约4.57→7.40ms/图。此为密集尖端场景，不是窗口FPS；普通路径保留原处理，
没有据此声称整帧零成本。测试产物与日志在仓库外；发布模块已与远端验收源码核对一致。

## 2026-11-06 README 与 Demo 可选择边框展示

- [x] Demo 图形页保留独立四角圆角／BoxShadow，新增仅底边、上下平行边、L形、
  三边框四组样例。统一4DIP边宽、主题色与16DIP圆角，直接使用BorderSides与
  PaintStyledBox，不增加框架API、绘制后端分支或持续刷新。
- [x] 复用正常Widget与View，Snapshot报告本地化图像名称、边界且无交互动作；
  HWrap处理窄窗口，八语言资源、Demo操作说明与中英文README同步。
  下载链接、发布截图与Demo版本保持现状，不将源码变化当成新发布附件。
- [x] Linux amd64 / Go1.25.8，独立Xvnc :145 / Xfwm4合成会话，1600×1100：
  OpenGL（llvmpipe）与Software、1x，通过原生鼠标导航／滚轮／主题切换／调整大小
  复核四组边框、缺边收尖、亮暗与紫色主题；820×600窗口自动从三列换成两列，
  装饰尺寸保持240×136DIP，内容可滚动访问。OpenGL另验证阿拉伯语可见文本与
  Snapshot名称同步。只在临时overlay加只读快照观测，正式Demo无观测计时器；
  未加观测的Software正式二进制另行复核。没有使用DevServer或修改系统设置。
- [x] `CGO_ENABLED=0 go test -json ./...`：4694通过、15项按原条件跳过、0失败。
  Demo与resource测试（含全部八语言）、`go test -race ./example/demo/...`、
  `go vet ./example/demo/...`通过。race最初误带CGO_ENABLED=0，工具拒绝执行；
  改用测试所需的默认CGO配置后通过，正式Demo仍以CGO_ENABLED=0构建。
- [x] Windows amd64与macOS arm64的CGO_ENABLED=0 Demo交叉编译通过；本轮无远端
  原生桌面、2x或移动设备验收，不复用上轮框架测试代替本轮Demo验收。
  截图、日志、临时overlay和二进制保存在仓库外；保留已有移动端工作区改动。

## 2026-11-09 Android Typography 三批职责整理

- [x] SDK/JNI 绑定独立于 androidtext；原生 TextPaint/StaticLayout、字体、Bitmap/
  Canvas 使用显式 JNIEnv，类型和参数按 Android API。首批提交1495c7a。
- [x] Context 与存活 Layout 共同持有字体注册/匹配缓存；可变 TextPaint、Span、
  Layout 始终逐对象隔离，私有 Java 桥接与 SDK 分开。第二批提交d508908。
- [x] Go TextLayout 管理可复用 Bitmap/Canvas，Java 保留段落/Tab/ICU/指标/绘制批处理。
  维护者更新 Dex 与ABI3，消费者不增加Java/NDK依赖；旧组件明确返回ABI错误。
  第三批提交d05480a。
- [x] 远端Mac专用Android11/API30 ARM64 AOSP ATD、SwiftShader GLES3、1x、CheckJNI：
  text专项三轮、170项后端/54项基础/18组3814项交互通过；旧实现生命周期回归失败
  已保留。Software/GLES分别四次旋转、两次后台恢复与最终释放通过，EGL回滚通过。
- [x] 本机Linux/Go1.25.8、独立Xvnc/Xfwm4已跟踪源码副本：全仓4558通过、11跳过、
  0失败，相关race通过；Windows amd64/macOS arm64交叉编译通过，非桌面验收。
  原工作区go test ./...因开始时已有的未跟踪旧例程/测试编译失败；未删除这些文件。
- [x] 同环境两版各三轮耗时对照已记录，不宣称统计显著提速。修正旧测试VM符号和
  消费工具对format2的证据断言，保留所有有效检查，不恢复生产测试入口。

设计、数据与完整验证限制见 [DesignAndroidTypography](DesignAndroidTypography.md#2026-11-09三批职责整理)，
后续范围见 [PlanMobileAPI](PlanMobileAPI.md#11-android-typography-三批整理2026-11-09已完成)。
真机、API29/31+、16KiB、长期内存、WrapChar、真正context loss及既有全NULL EGL
查询缺口均未计为本批完成。原始材料在两端仓库外/tmp/goui-android-text-refactor-05rmxhoz。

## 2026-11-18 全仓测试与未跟踪用例整理

- [x] 修复原工作区 23 条编译诊断，按当前 WindowManagement 与 UI hostMount 契约
  调整测试；不修改生产接口。纯事件值、GUI/UI 生命周期、图标与主题断言归入已有主题。
- [x] 审查未跟踪用例：纳入原生 ABI/资源所有权、三后端离屏排版及有效窗口回归；
  重复原型和测试输出在仓库外备份后清除，保留 testdata 与无关设计草稿/IDE 配置。
  归并、迁移与替代覆盖表见 [Testing](Testing.md#2026-11-18-全仓测试整理)。
- [x] 原 platform/test 的桌面场景改为显式 main 程序，保留状态序列、关闭否决、首帧、
  资源释放和错误断言；输入数量/期限检查显式运行。macOS 签名与 SDK 检查使用
  darwin 文件入口；缺 iOS SDK 的原有跳过条件保留，不伪造工具链可用。
- [x] 离屏排版不再创建原生 Platform；叶子测试独立锁线程和释放 Context/Painter。
  PNG 编码写入 t.TempDir，bitmap 复制/通道交换用内存像素断言，不再污染源码目录。
- [x] Linux amd64 / Go1.25.8：原工作区 `go test -count=1 -json ./...`，
  6108 项通过（含子测试）、0 失败、0 条件跳过；随后原样 `go test ./...` 退出 0。
  `[no test files]` 的命令包不是条件跳过或窗口场景通过；两项历史 X11 私有状态测试
  在本轮显示会话实际执行。另运行 `env -u DISPLAY go test -json ./...`，退出 0，
  6106 项通过，仅这两项按原条件跳过，未计为通过。
- [x] `go test -race ./gui ./ui ./icon/... ./theme/modern ./platform/typography/utils`
  通过。Windows amd64、macOS arm64 的 `CGO_ENABLED=0 go test -exec=/bin/true ./...`
  全仓目标编译通过；该命令不执行目标二进制，不算原生运行通过。
- [x] Linux/X11、Xfwm4 合成环境、1x、OpenGL（llvmpipe）/Software：显式执行
  platform/window 的 basic/states、application、popup、settings、glx、xlib_queries、
  transparency、window_interaction 与 clipboard -write，均通过各自自动断言。
  GLX 完成 12 轮最大化/恢复、75 帧；X11 移动/缩放按实际映射、输入回调和原生几何
  推进，不把固定等待当作操作完成。透明 framebuffer 保留 8 位量化容差。
- [x] platform/input 的 pointer/key/wheel/focus 均完成指定数量断言，焦点场景实际
  观察获取/失去/获取，重复通知不重复计数；无输入的 100ms 超时以非零退出，未误报通过。
- [ ] 本轮未执行 Windows/macOS 原生窗口、codesign/iOS SDK、非本机排版后端运行，
  也未将 GUI 例程启动、2x 或人工视觉场景计为通过；按入口注释后续验收。

整理期间的失败与修正：初次独立显示会话启动不完整导致原生连接失败，恢复有效会话后
重新执行；透明用例旧输入按非预乘颜色构造，与现行契约不符，改用合法预乘 RGBA 后
原读回断言通过，未放宽容差；目标编译发现 CoreText 测试缺少原生绑定导入及迁移文件
的导入/变量问题，已修正。补充例程错误处理时曾把无返回值的 GUI RequestState 用作
error，原样全仓命令报编译失败；恢复其既有尽力而为调用后最终全仓命令退出 0。
这些是测试/例程输入与组织问题，不作为新增框架功能或生产缺陷修复记录。

## 2026-11-18 测试文件归并复核

- [x] 复核原生绑定、三种排版后端及 Win32 的包内文件归并；45 个测试文件减少为
  16 个，150 个声明的 AST 一致，63 个声明仅迁移文件。保留 common 的唯一 env 测试，
  未减少有效断言或扩大跳过条件；位置对应关系见 [Testing](Testing.md#2026-11-18-测试文件归并)。
- [x] Linux amd64 / Go1.25.8、现有 X11 会话：`go test -json ./...` 共 6108 项通过
  （含子测试）、0 失败、0 条件跳过；`go test ./...` 亦通过。
- [x] Windows amd64：`CGO_ENABLED=0 go test -exec=/bin/true ./platform/windows/sdk/... ./platform/windows/win32 ./platform/typography/directwrite`
  目标编译通过；macOS arm64 的 CoreText 测试包按同样方式编译通过。
  本轮未执行这两个平台的原生测试；文件归并不涉及生产实现或窗口行为变更。

## 2026-11-18 标签键盘焦点反馈

- [x] tabBody 按实际焦点绘制 `tab-item / focus`；Basic 与 Modern 为主体、关闭按钮及
  滚动箭头提供 2 DIP 键盘焦点框，普通鼠标焦点默认无框。保持选择背景、关闭显隐、
  布局及 Snapshot 的真实焦点归属；样式范围可覆盖颜色、宽度或关闭提示。
  设计与 Qt 6.8.0 源码参考见 [DesignTabs](DesignTabs.md#键盘焦点)。
- [x] 旧实现通过新增回归复现主体缺框；修正后正常事件分发、1x/2x 离屏像素、
  鼠标/键盘切换、未选中标签、样式覆盖、禁用及卸载清理均通过。主题测试覆盖
  明暗、主题色及 Hovered/Pressed/Disabled 组合；全仓 `go test ./...` 通过，
  `go test -json ./...` 共 6113 项通过（含子测试）、0 失败、0 条件跳过。
- [x] `go test -race ./widgets ./theme/basic ./theme/modern` 通过；Windows amd64 与
  macOS arm64 的受影响包及 tabs 窗口程序交叉编译通过，未执行这两个平台的原生窗口。
- [x] 本机 Linux amd64 / X11、Xfwm4 合成环境：OpenGL（llvmpipe）1x 验证 Modern
  亮暗、选中/未选中主体、关闭按钮、溢出箭头、悬停保留、点击清除及键盘关闭无残留；
  Software 1x 验证 Basic 主体/关闭按钮及输入模式切换，Software 2x 验证 Modern
  亮暗主体/关闭按钮。按实际焦点及桌面像素推进，截图复核轮廓、选择背景和内容位置。
  入口与操作步骤见 `tests/window/widgets/tabs`，不将其余操作或平台计为本轮通过。
- [ ] 本机验证另外观察到既有导航问题：未溢出时，零宽滚动箭头仍可进入 Tab 顺序；
  本轮只修复焦点外观，未调整箭头的布局及焦点资格。

## 2026-11-19 内外滚动条设计与首批 Options

- [x] 完整设计写入 [DesignScrollBars](DesignScrollBars.md)，统一采用
  HScrollBarOptions / VScrollBarOptions 及对应 setter、声明式方法；共用
  ScrollBarOptions，不保留长名称别名。同步更新滚动、外框、表格设计与 Roadmap 的入口。
- [x] A（优先）：ScrollView 与 ScrollBar 的尺寸、滑块、间距和 Auto/Always/Hidden，
  实际 ScrollGeometry、双轴占位和通用交汇角；不依赖后续外部协议。
- [x] A（同批必需）：TableView 的 H/V Options 转发及 widgets/ui、ui 薄封装，
  按实际槽位修正紧包围、表头补位与角区；保留基础列宽、手动调整和独立框线契约。
- [x] A 验收：扩展已有逻辑／像素／声明式回归与窗口用例，覆盖不同尺寸／间距、
  双轴策略、显隐切换、列分配、全部框线组合及默认恢复；按设计执行全仓与本机验证。
- [x] B：ScrollBarClient、PageSize、BindScrollBar 与 TableView 转发；验证内外同步、
  无回声、重入及连接释放。客户端不要求 Widget，外部对象不归宿主管理布局或销毁。
- [x] C：ui.ScrollGroup／ui.ScrollBar 及生命周期回归，采用最近显式组，
  不引入 Target ID 查找；实际验证见上方 2026-11-21 记录。

首批验证结果：

- `go test ./... -count=1 -json`：本机独立 Linux/X11 会话中，6137 项测试通过，
  零失败、零条件跳过；155 个无测试文件的包不计为测试通过或条件跳过。
  两项既有 X11 包内验证使用私有窗口／selection，不改变桌面主题。
- `env -u DISPLAY go test -race ./gui ./ui ./widgets ./widgets/ui`：全部通过。
  Software 离屏像素覆盖 1x／1.5x／2x、半透明角区单次合成、轨道／滑块／间距边界；
  保留原编辑器锚点与列调整断言，对固定几何输入显式配置原尺寸。
- `tests/window/widgets/table_borders`：Linux/X11、xfwm4 合成开启，Software 和
  OpenGL 各在 1x／2x 完成 34 组断言、真实双轴拖动、五种框线与四种 Options、
  窄列切换、重建及亮暗检查。结合实际窗口检查间距、收口、表头对齐及空白区域。
- `tests/window/gui/scroll_layout`：同会话 OpenGL 1x 完成 20 组检查，实际验证
  双轴拖动、Hidden 滚轮、Always 短内容、拖动中切配置、末端、缩窄、独立重测和暗色。
- Windows/amd64、macOS/arm64 的 GUI／UI／widgets、Demo 及两项窗口入口
  `go build` 通过。未执行这两个平台的原生窗口操作；本批未修改平台层或后端契约。

首批 A 当时未交付 B/C；外部绑定及声明式分组已在 2026-11-21 后续完成，
以本文件顶部的最新范围和验证记录为准。

### 默认外观恢复（同日补充）

- [x] 默认恢复既有8 DIP轨道、8 DIP滑块和0间距，配色、圆角及状态反馈不变。
  H/V Options、自定义轨道／滑块／间距、三种显隐策略和实际槽位几何继续保留。
- [x] 布局、焦点可见性、表格列宽和声明式默认恢复断言按8 DIP占位计算。
  编辑器锚点及下拉框像素用例恢复使用默认配置；显式留白、间距与手势取消覆盖保留。
- [x] `go test ./... -count=1 -json`：6137项测试通过，零失败、零条件跳过；
  155个无测试文件的包不计为条件跳过。相关四包的无显示会话 race 检查通过。
- [x] 以功能引入前的 `57687d95` 为参考，通过正常窗口分发设置悬停／按下，
  对 Basic、Modern亮／暗，两轴、三种状态及1x／1.5x／2x的实际控件离屏重绘比较。
  Software和OpenGL各54组RGBA像素完全一致；该结果仅覆盖滚动条自身。
- [x] 本机独立Linux/X11、xfwm4合成开启：表格窗口在Software 1x Basic、
  OpenGL 1x Modern、OpenGL 2x Basic、Software 2x Modern四组组合中各通过34组断言，
  完成实际双轴拖动、默认／自定义／隐藏／Always切换、框线、重建及主题检查。
  普通ScrollView在OpenGL 1x完成9组检查，包括隐藏条滚轮、短内容策略、重测和暗色。

本轮只调整共享层默认几何及相关用例，未修改主题规则、平台层或绘制后端。

## 应用反馈缺口修复（2026-11-19）

四项独立修复分支及暂缓的 macOS 文件过滤见 [PlanFrameworkGapFixes](PlanFrameworkGapFixes.md)。
实施与验收结果在该文档统一维护。

## 分隔区域与裁剪分析（2026-11-19）

- [x] 保存 [小数裁剪分析](PlanFractionalClipping.md)，本轮暂缓后端修改。
- [x] SplitView：默认3 DIP实际分隔区域、HandleSize 及声明式薄封装；
  handle-start／handle-end／separator 三个样式Part独立控制两侧背景和中线。
  布局、绘制、语义边界及整个区域的调整光标／拖动使用同一矩形，移除区域外的后备
  拖动；侧栏异色背景可直接衔接。Demo 删除原先避让重叠命中的8 DIP留白。
  接口、迁移和参考见 [DesignSplitView](DesignSplitView.md)。
- [x] `go test ./... -count=1 -json`：Linux amd64 / X11 独立会话中，6221项
  测试／子测试通过，0失败、0条件跳过；155个无测试文件的包另计。
  既有X11包内验证使用私有窗口／selection，不改变桌面设置。
  `env -u DISPLAY go test -race ./widgets ./widgets/ui ./theme/basic ./theme/modern -count=1`
  全部通过。Software离屏像素覆盖双向、整数／小数位置、1／1.25／1.5／2x、
  半透明两侧背景及线宽钳制；事件回归覆盖区域内外命中、焦点、取消和动态厚度。
- [x] 本机 Linux amd64 / X11、Xfwm4 合成开启：Software 1x GUI Modern／Basic、
  Software 1.25x UI Modern、OpenGL（Mesa llvmpipe）1x UI Modern／2x GUI Modern
  完成窗口操作。逐物理像素检查默认分隔区的光标，验证两轴及留白拖动、相邻滚动条、
  3／5／9／1.5 DIP切换、隐藏／恢复细线、拖动中改配置取消、Modern亮暗及Basic兜底。
  Snapshot的实际后端像素及公开几何断言通过；Demo数据页双向拖动和滚动条光标复核通过。
- [x] Windows amd64、macOS arm64 的受影响控件、主题、窗口入口与 Demo 交叉编译
  通过；未执行这两个平台的原生窗口验证。本轮仅修改共享控件／主题／声明式封装，
  不改平台、命中分发或绘制后端；小数裁剪修复仍按上方计划暂缓。

### 默认分隔区域试调（2026-11-20）

- [x] 默认 HandleSize 从3 DIP调整为5 DIP，仍使用1 DIP中线，两侧各留2 DIP。
  命令式零值恢复和声明式省略配置均采用5 DIP；显式尺寸、样式和输入契约不变。
  同步默认分配／恢复断言、窗口入口和Demo说明；当时仅在工作区试调，随后收敛为
  下方的细线与抓取范围分离契约。
- [x] 本机 Linux amd64 / X11：`go test ./... -count=1 -json`，6221项测试／
  子测试通过，0失败、0条件跳过；155个无测试文件的包另计。默认5 DIP的分配、
  零值／省略恢复及显式1／1.5／3／5／9 DIP的输入回归通过；本轮未重复窗口验收。

### 细线与抓取范围分离（2026-11-20）

- [x] 布局只保留separator的Normal线宽，HandleSize独立控制透明抓取带，默认5 DIP。
  移除两侧背景Part，明确把手优先、应用避让、外层交点优先和已有捕获保持契约。
  私有绘制节点与抓取节点分离，线宽不受抓取厚度钳制；语义只暴露抓取带。
  设计与参考见[DesignSplitView](DesignSplitView.md)。
- [x] 同步GUI／UI注释、主题规则、Demo显式内缩及窗口用例的公开几何和交点像素断言。
- [x] 独立Linux amd64 / X11会话：`go test ./... -count=1 -json`及最终
  `go test ./... -json`均通过，6224项测试／子测试通过，0失败、0条件跳过；
  155个无测试文件的包另计。两项既有X11验证使用私有窗口／selection，不改变桌面设置。
- [x] `env -u DISPLAY go test -race ./widgets ./widgets/ui ./theme/basic ./theme/modern -count=1`
  四包通过。Windows amd64与macOS arm64的控件、声明式封装、主题、窗口入口和Demo
  `CGO_ENABLED=0 go build`通过；本轮未执行这两个平台的原生窗口验证。
- [x] 本机Linux / X11、Xfwm4合成开启：OpenGL（Mesa llvmpipe）1x UI Modern、
  OpenGL 2x GUI Modern、Software 1.25x GUI Basic完成真实窗口操作并正常关闭。
  默认带宽内逐物理像素光标、两轴边缘拖动、显式避让的滚动条、交点外层优先、
  内层跨交点保持捕获、动态抓取宽度与线宽、Modern亮暗及拖动中改配置取消均通过。
  隐藏线后的真实拖动在OpenGL 2x通过；实际后端离屏及桌面截图的交点像素连续。
- [x] Demo数据页在同会话OpenGL 1x完成双向拖动、相邻表格滚动条和交点外观复核，
  正常关闭。窗口用例明确应用内缩责任；不改平台、全局命中分发或绘制后端。

### SplitView separator圆角（2026-11-20）

- [x] separator支持Radius／CornerRadius，复用GUI圆角背景填充；保持Normal线宽、
  ForegroundColor、透明矩形抓取和语义边界。默认0圆角维持连续交点，显式圆角允许收口。
  同步公共注释、设计文档、Demo说明和既有窗口入口的动态圆角／四角像素断言。
- [x] 新增回归在旧绘制实现上因圆角未生效而失败；修正后覆盖双向、状态与作用域、
  统一／独立四角、超大及非法半径、透明角拖动、布局／语义稳定及Software预乘像素。
  像素采样覆盖1／1.25／2x和整数／半物理像素位置，仅断言明确位于轮廓内外的像素。
- [x] 独立Linux amd64 / X11会话：`go test ./... -count=1 -json`共6231项
  测试／子测试通过，0失败、0条件跳过；155个无测试文件的包另计。既有X11私有窗口／
  selection测试不改变桌面设置。`env -u DISPLAY go test -race ./widgets ./widgets/ui -count=1`
  通过；Windows amd64、macOS arm64的控件、声明式封装和窗口入口交叉编译通过。
- [x] 本机X11 / Xfwm4合成开启：OpenGL（Mesa llvmpipe）1x UI Modern和Software
  2x GUI Basic验证统一／独立四角、12 DIP宽线、亮暗／兜底、两轴透明角起始拖动、
  状态切换不移动抓取区，以及恢复0圆角后的连续交点。实际后端离屏四角alpha和桌面
  角部像素检查通过，窗口正常关闭。本轮未执行Windows／macOS原生窗口验证，
  未修改绘制后端或此前暂缓的小数裁剪行为。

### 小数物理像素裁剪（2026-11-20）

- [x] Software／OpenGL／Direct2D 对最终逻辑交集统一使用保守像素包络，区分取消
  裁剪、零面积裁剪和极小正面积裁剪。GUI 保留布局空间交集与结构边界，不对控件
  位置或路径增加补偿。契约和参考见 [PlanFractionalClipping](PlanFractionalClipping.md)。
- [x] 修正 NanoVG 的 AA fringe 模板清理范围，独立提交并发布 v0.0.14 标签，GOUI
  固定引用该版本。旧裁剪、旧模板清理分别在新增回归上失败，新实现均通过。
- [x] `go test ./... -count=1 -json`：6245项测试／子测试通过，0失败、0条件跳过；
  155个无测试文件的包另计。像素换算／Software／GUI 无显示会话 race、NanoVG
  全仓及 race、Direct2D WARP 原生全包测试、`go mod verify` 通过。
- [x] 本机 Linux amd64 / X11 / Xfwm4 合成开启：Software 和 OpenGL 各24组矩阵，
  含48／64 DIP、小数位置、四倍率、亮暗、半透明和固定圆弧；覆盖嵌套、滚动视口、
  普通边框、相邻填充、空裁剪恢复与绘制变换。最终标签构建的 OpenGL 1x／2x、
  Software 1.25x 再次通过，桌面截图半像素边缘保留约半覆盖；原有动画／显隐恢复
  和 Software 1.25x 普通按钮的亮暗／高度更新复核通过。
- [x] Windows 10 x64 的 Direct2D／Software 1x 窗口各24组矩阵及桌面呈现通过。
  Windows amd64、macOS arm64／amd64 受影响绘制包、GUI 和窗口入口交叉编译通过。
- [ ] Windows OpenGL 像素格式不可用、macOS 无登录桌面，尚未完成对应原生窗口
  验收。移动后端的无cgo交叉构建未通过依赖要求，未计为图形验收；失败命令、
  关键信息和适用范围见上述独立文档，不改变移动端支持承诺。

### 旋转圆弧质量（2026-11-20）

- [x] 修正 NanoVG 填充AA接合点的非对称边带坐标，统一1/16物理像素的曲线
  细分容差，保留闭合／折返及细分上限的终点。面积覆盖预算增至192边，保持
  加密尖端的质量且满足GL3.3／ES3.0最低uniform保证。两项独立提交发布为
  v0.0.15，GOUI 固定该正式tag，无本地replace。
- [x] 新接合坐标、曲线物理误差和144边尖端回归在对应旧实现上明确失败；
  NanoVG 全仓及race通过。GOUI正式依赖下 `go test ./... -count=1 -json`：
  6245项测试／子测试通过，0失败、0条件跳过；155个无测试文件包另计。
  `go mod verify` 及无显示会话的Software／GUI／widgets race通过；Windows
  amd64、macOS arm64／amd64绘制包、GUI、widgets和两个受影响窗口入口交叉编译通过。
- [x] 复用 `progress_regression -case=arc`：七角度、四倍率、48／64 DIP、
  三种像素相位、亮暗与透明合成。Linux X11／Xfwm4合成开启，OpenGL
  （Mesa llvmpipe）与Software各56阶段通过，正式tag的原生2x窗口再次通过；
  原有动画显隐恢复、完整圆环，
  OpenGL小数裁剪和圆角／尖端／渐变／擦除回归通过，未放宽原断言。
- [x] ApiBox实际入口亮暗动画及三态尺寸复核通过。固定73度的最大RGB误差
  22.76→10.99；CPU细分成本、顶点数和整窗离屏创建／绘制／读回的受控对照
  见 [PlanFractionalClipping](PlanFractionalClipping.md)，不外推为屏幕帧性能。
- [x] Windows Direct2D 的圆弧差异已按原生契约复核，改为独立原生指令对照，
  不再将正常原生覆盖差异作为数学面积预算缺陷；见下文 Direct2D 原生曲线绘制。
  Windows OpenGL、macOS和移动端原生窗口验收缺口仍保留。

### 圆弧视觉质量复核

- [x] 重新区分细分与覆盖率误差：NanoVG通用填充对边界像素积分，按物理行筛边，
  保留凸轮廓快路及复杂绕数回退；Context复用并释放行表纹理。模板掩码缓存、
  面积修复、默认1/32容差分别独立提交；不以单项测试通过替代实际history对照。
- [x] OpenGL覆盖率专项及原生2x各344阶段通过，Software圆弧连续角度344阶段通过；
  细边框、圆角、裁剪、擦除、透明合成与动画生命周期回归保持通过。独立直边参考
  对旧依赖失败；本地GLES3程序／纹理采样检查通过，不能代替移动窗口验收。
- [x] 全仓6246项通过，0失败、0条件跳过；NanoVG及相关race、受影响Windows／macOS
  目标交叉编译通过。实际history旧→新→旧的1x／2x帧率未观察到回退；成本、
  Software严格直边差异及适用范围见 [PlanFractionalClipping](PlanFractionalClipping.md)。
- [x] 实际应用复核后发布NanoVG `v0.0.16`，远端tag指向已验证的最终提交
  `6b8f29c`；GOUI固定正式版本，无本地replace。正式依赖全仓6246项及模块校验
  通过，Linux OpenGL覆盖率344阶段与history亮暗三态尺寸检查通过。
- [ ] 跨平台原生窗口及Direct2D独立质量差异继续保留，不算本轮通过。

## ScrollView交汇角样式（2026-11-20）

- [x] 增加独立corner Part，按所属StyleName与外框状态绘制背景、边框及圆角；
  仅双条均占位且角区为正面积时绘制，不包含Spacing，不改变布局、输入和语义子树。
- [x] Basic／Modern普通ScrollView与text-view组合默认透明；TableView主题显式保留
  同轨道的方形底色，自定义表格可独立覆盖。既有完整样式名与Part回退规则不变。
  设计和Qt6.8.3／GTK4.18.0源码参考见[DesignScrollFrame](DesignScrollFrame.md)。
- [x] 旧实现默认角区在1x／1.5x／2x回归上明确失败；新实现验证独立颜色、圆角边框、
  半透明单次合成、间距留白及表格StyleName切换。原有正文裁剪、命中和轮廓断言保留。
- [x] `go test ./... -count=1 -json`：6246项测试／子测试通过，0失败、0条件跳过；
  154个无测试文件包另计。既有X11包内测试使用私有窗口／selection。
  `env -u DISPLAY go test -race ./gui ./widgets ./theme/basic ./theme/modern -count=1`通过。
- [x] Linux amd64／X11／Xfwm4合成开启／Pango：OpenGL（Mesa llvmpipe）与Software
  各1x／2x窗口通过F12角区样式、亮暗、Options间距、Hidden／Always／短内容切换和
  F6像素／几何断言；Software 1x另验真实拖动及角区点击不改变偏移。表格双轴角区连续底色与
  F6快照通过。所有窗口正常关闭；窗口入口沿用scroll_layout，不新增验证框架。
- [x] Windows amd64／macOS arm64受影响包与窗口入口交叉编译通过；本轮未执行这两个
  系统的原生窗口验收，改动不涉及平台层或绘制后端。

## 菜单勾选项与共享命令状态（2026-11-21）

- [x] Command 增加 Checkable／Checked 和状态通知；Activate 保留单一业务入口，
  由处理函数显式提交实际值。程序发布、禁用期间更新及通知重入不产生额外激活。
- [x] 菜单投影共享状态，统一指示列并用 indicator Part 绘制矢量勾号，接入 Basic／
  Modern、禁用外观和 menuitemcheckbox 语义。值更新保持尺寸及导航，能力变化重测。
- [x] UI 增加 Checkable／Checked／BindChecked，复用现有属性绑定和作用域发布；
  验证换源、卸载、跨窗口移交及外部 CommandRef 所有权。设计及参考见
  [DesignCommand](DesignCommand.md)、[DesignMenu](DesignMenu.md)。
- [x] `go test ./... -count=1 -json`：6272项测试／子测试通过，0失败、0条件跳过；
  154个无测试文件包另计。gui／ui／Basic／Modern race通过；既有X11测试使用
  独立会话中的私有窗口与selection，没有修改日常桌面或系统设置。
- [x] 扩展既有 ui/commands 窗口入口：Linux amd64／X11／Xfwm4合成开启／Pango，
  OpenGL（Mesa llvmpipe）Basic 1x、Modern亮暗1x及亮色2x、Software暗色1x自动
  场景通过；真实鼠标与键盘复核勾选、禁用、实时发布和关闭行为，外观列对齐。
- [x] Windows amd64／macOS arm64受影响包与窗口入口交叉编译通过；本轮未执行
  两者原生窗口验收，改动不涉及平台层或绘制后端。

## 样式盒形外框对齐（2026-11-22）

- [x] GUI 统一三个 PaintStyled helper 的外框对齐，包含混合圆角及选边；保留
  分数边宽和内轮廓，不改变布局／命中／Snapshot。契约见
  [DesignCornerRadius](DesignCornerRadius.md#样式外框对齐2026-11-22)。
- [x] 独立直边覆盖回归在旧实现上失败，修改后通过；补齐既有绘制替身的 SnapRect，
  保留所有原像素、状态、语义和几何断言。`go test ./... -count=1 -json`：
  6341 项通过，零失败、跳过；gui／widgets 无显示 race、gui／widgets／Software
  vet 通过，Windows amd64／macOS arm64 的 GUI 和 widgets 测试目标编译通过。
  既有 X11 包内测试会使用私有窗口和 selection，不修改系统设置。
- [x] Windows 10 x64 / Direct2D / 1x 的最终 Demo 实际操作及亮暗外观复核：
  Switch 开／关、混合圆角、选边收尖和滚动后直边均通过；GUI 圆角／Popover
  自动窗口通过。Linux X11 / Xfwm4 / Software 的 GUI 圆角自动窗口通过。
- [ ] Linux Mesa llvmpipe OpenGL 的同一 GUI 窗口在外缘 (17,0) 得到
  RGBA {27,27,27,30}，参考 {24,24,24,27}，超过原 ±2 预算；
  入口为 `GOUI_PLAT_PAINTER=opengl GOUI_PLAT_SCALE=1 go run ./tests/window/gui/corner_radius -auto`；
  未修改基线在同后端、倍率及入口得到完全相同失败。本轮不放宽断言，也不把该项记为通过。
  图形尖端／阴影、Switch 与圆弧窗口的 OpenGL 回归通过，见前节。
- [ ] macOS 原生、Windows OpenGL、硬件 GPU、真实混合 DPI 与移动端未执行。

## Direct2D 原生曲线绘制（2026-11-23）

- [x] 恢复椭圆／圆角矩形原生图元，Path 保留 Arc／Bezier；移除强制展平、8×
  遮罩、专用几何／纹理缓存及不再使用的绑定。既有像素对齐、颜色、裁剪和阴影
  资源归属保留，不用额外采样追求跨后端一致。契约及开源参考见
  [DesignGraphicsColor](DesignGraphicsColor.md#direct2d-原生曲线)。
- [x] 严格数学覆盖预算改为独立原生指令逐像素对照，保留填充／描边、变换、
  clip、透明合成和擦除覆盖；移除与实现一同取消的缓存专用断言，可变路径更新
  及旧图片隔离继续验证。未扩大像素容差或增加条件跳过。
- [x] 新原生对照在旧 8× 实现上失败；恢复后 1920 组组合逐像素一致。Windows 10
  x64 / WARP 的 Direct2D 整包 137 项测试／子测试通过，零失败、跳过；颜色、
  渐变、直边、clip、图像资源和绘图状态断言保留。
- [x] 相同 Windows WARP、256×128 RGBA8、32 图元、四轮各 1 秒完整离屏对照：
  固定椭圆 799→637 µs、圆角矩形 767→753 µs、自由路径 819→744 µs；全部几何／
  相位每轮改变时 6.19→0.76 ms，Go 分配 2823→138 次。此为离屏完整操作的中位数，
  不推算 GPU 或桌面 FPS；高分辨率临时目标和遮罩缓存已移除。
- [x] Windows 10 x64 / Direct2D / 1x：图形圆角亮暗、阴影、GUI 圆角／Popover、
  Switch 96 组通过；实际 Demo 的亮暗、混合圆角、选边、滚动及 Switch 操作复核，
  HUD 确认实际后端。普通原生边缘特征保留，不承诺额外采样后的外观。
- [x] `progress_regression -case=arc -chrome=native` 使用独立原生 WARP 参考，覆盖
  7 角度、1/1.25/1.5/2x、亮暗与 48/64 DIP、像素相位及透明度组合：56 阶段通过，
  最大通道差为 0，沿用 2 级颜色量化预算。结构 clip、视口、直边及重复合成断言
  继续检查。Software／OpenGL 分支保留原数学参考；Linux X11 / Xfwm4 / Software
  1x 代表窗口的同一 56 阶段通过。
- [x] `go test ./... -count=1 -json`：6341 项测试／子测试通过，零失败、跳过；
  在独立 X11 会话执行，既有 X11 包内测试使用私有窗口／selection。gui／Software
  无显示 race、Windows Direct2D／SDK／圆弧入口 vet 通过；Windows amd64、macOS
  arm64 的受影响 platform／gui／ui／widgets／example 目标构建及圆弧入口编译通过。
- [ ] 本轮未执行 Windows OpenGL、macOS 原生、硬件 GPU、真实混合 DPI 或移动端
  窗口验收；不以 WARP 或交叉编译代替这些结果。

### 圆角窗口验证入口

- [x] 扩展既有 `tests/window/graphics/corner_radius`，保留四个原样例，增加
  24/4/24/4 DIP 圆角；支持 `-light` 及 T 亮暗切换，Space 循环排列。
- [x] Linux X11 / Xfwm4 的 Software、Mesa llvmpipe OpenGL，以及 Windows 10
  Direct2D，各 1x 亮暗自动像素／呈现检查通过。Windows 实际操作 Space／T
  复核新增样例和背景切换，正常关闭；自动运行不代替外观检查。

## 级联子菜单（2026-11-23）

- [x] Window 与普通 Popover 各自延迟持有共享子槽，锚点的最近呈现宿主决定借用槽，
  原生所有者仍解析到窗口。父子可并存，同层复用；Hide 递归关闭并保留资源，
  实际宿主／窗口销毁递归释放，覆盖关闭回调替换父内容及转换中销毁的保护。
- [x] MenuItem.Submenu／Menu.AppendSubmenu 支持借用递归模型，来源互斥、空分支、
  非可比较模型、共享 DAG 和路径循环拒绝。成员变更维护通知，纯 Action 刷新不重建行。
- [x] PopoverMenu 管理父子展开与键盘活动层，模态根保持唯一登记；子层不夺焦，
  根授权后继续正常分发／控制器。支持逐层 Esc／Left、Right／确认、Tab、
  悬停延迟、同一行移动保留计时、有限斜移保护、主体命中与侧向翻转。
- [x] 样式失效不取消展开；Enter-only 的真正移入也参与选择／延迟，静止指针下显示
  及重复 crossing 不误展开。关闭后重验来源再执行一次，错误只由根报告，失败保留父层。
  Basic／Modern 的 submenu Part 绘制矢量箭头，MenuItemInfo 提供 HasSubmenu／Expanded。
- [x] ui.MenuItem.Submenu 递归协调 MenuButton／Menu／MenuFor，明确空分支和循环声明；
  结构不变保留模型与最新动作，CommandRef 可原位替换，深层 DefineCommand 使用现有宿主范围。
  未向 Root／BuildContext 增加菜单特例。设计见 [DesignMenuSubmenu](DesignMenuSubmenu.md)。
- [x] 回归归入既有菜单、Popover／共享／定位及 UI 菜单测试，覆盖多级显示、模态授权、
  激活、回调重入、动态可用性、计时、错误、语义与资源复用。扩展现有 menu_group 窗口程序；
  menu_pointer 重开后重新取得当次 PopoverTarget，遵循原有借用目标失效契约，像素断言保留。
- [x] Linux amd64，独立 X11／Xfwm4（关闭合成），`go test -json ./... -count=1`：
  6368 项测试／子测试通过，82 个有测试包通过，156 个无测试包单列，零失败、零条件跳过。
  既有 X11 包内测试使用私有窗口／selection，没有更改用户设置。
- [x] `go test -race ./gui ./ui`、相关 gui／ui／theme 与菜单窗口入口的 `go vet` 通过。
  Windows amd64、macOS arm64 的 GUI／UI 测试目标及级联窗口入口交叉编译通过。
- [x] Linux X11／Xfwm4：menu_group 的 Software 1× Modern、Software 2× Basic、
  Mesa OpenGL 1× Modern 与 1.5× 初始暗色场景通过，覆盖主题重建、三级键盘、整链执行、
  返回和销毁；menu_pointer 的 Software 1× 既有像素／输入回归通过。
  原生鼠标复核三级悬停、叶项只执行一次、键盘返回、屏幕右侧向左翻转及后代继续向左。
- [x] macOS 15.7.7 arm64／OpenGL／应用倍率 1×：menu_group 自动场景及初始暗色场景通过；
  原生鼠标三级悬停、叶项整链关闭与单次执行通过。自动派发不等同于全部原生输入验收。
- [ ] Windows 原生桌面当前不可用，多级窗口交互未执行；交叉编译不计作运行通过。
  原生混合 DPI、复杂多屏边缘、合成器阴影交叠和独立上下文根的多级原生操作仍需专项验收。
- [x] 保存 [MenuBar／macOS 原生菜单栏](DesignMenuBar.md) 的独立设计草案，明确数据投影、
  模式、窗口来源及资源边界。
- [x] MenuBar 平台能力与双模式已完成，后续实现、验证范围和保留缺口见 [MenuBar](#menu-bar)；
  本节保留子菜单批次的历史记录。


## 子菜单重叠与指针响应（2026-11-23）

> 下述即时关闭策略于 2026-11-24 调整为即时反馈与分支宽限，当前契约见下一节；原验证保留为历史记录。

- [x] 子菜单主体向父层覆盖 4 DIP，左右对称且保留首行对齐；极窄主体限制重叠量。
  通过菜单自己的锚点区域实现，通用 Popover 侧向定位、平台接口和样式布局边界不变。
- [x] 首次／新分支仍等待 250 ms，移到其他项目、禁用项或留白立即关闭旧子层和旧路径背景。
  仅从当前源行朝子层移动时保护轨迹，最多 500 ms；换行不延长期限，进入子层撤销旧任务。
  正常关闭不销毁缓存，父子之间移动保留展开路径，Left／Esc 返回恢复源项选择。
- [x] 根菜单私下观察宿主新的指针事实，确认进入链外后立即收起子级；Leave 的最后已知
  位置不被当作全局去向。保留重复坐标、捕获、模态和关闭回调重入的保护，不增加公共 API。
  契约见 [子菜单](DesignMenuSubmenu.md#6-指针与跨层命中)及 [Popup](DesignPopup.md)。
- [x] 扩展既有 menu_test.go，覆盖左右重叠、立即关闭与新分支独立计时、固定保护期限、
  已排队任务取消、跨表面 Leave 顺序、宿主移动、捕获、重入及键盘返回。
  重叠／立即关闭断言在改动前分别得到 0 DIP 与旧分支仍可见的失败，修复后通过。
- [x] 既有 menu_group 自动场景增加立即关闭和宿主留白移动检查；menu_pointer 的原有
  像素、选择及关闭重开断言保持。自动模式明确要求真实指针停在窗口外，避免混用两套坐标。
- [x] Linux amd64，独立 X11／Xfwm4（关闭合成），`go test -json ./... -count=1`：
  6389 项测试／子测试通过，82 个有测试包通过，156 个无测试包单列，零失败、零条件跳过。
  `go test -race ./gui ./ui` 及相关包／两个菜单窗口入口的 `go vet` 通过。
- [x] 本机菜单窗口：Software／OpenGL 1× Modern、OpenGL 1.5× 初始暗色、Software 2× Basic
  自动场景通过；既有 menu_pointer 的 Software 1× 像素／输入回归通过。
  原生鼠标复核主体重叠、移到其他父项时立即收起，以及亮暗与向左翻转后的衔接。
- [x] Windows amd64、macOS arm64 的 gui／ui 测试目标及菜单分组窗口入口交叉编译通过。
- [ ] 本轮仅改共享 GUI 行为，未执行 Windows／macOS 原生、多屏混合 DPI 或合成器专项验收；
  不以交叉编译代替这些结果。更早的级联验证结果及缺口仍见前节。

## 子菜单即时反馈与分支宽限（2026-11-24）

- [x] 设计明确活动项、展开路径和键盘活动层的独立职责；首次展开、分支切换及普通关闭
  宽限统一为 250 ms，斜移保护最多 500 ms；链外移动清除活动项和任务，保留展开路径。
  menu-item 的 expanded Part 提供独立弱提示，不将展开项映射为 Hovered／Selected。
  设计及固定版本参考见 [子菜单](DesignMenuSubmenu.md)。
- [x] 实现即时活动项、分支宽限及链外保留；进入子层、回到源行及明确操作取消旧任务，
  已排队任务也不能关闭保留路径。按下／键盘即时处理，关闭和 crossing 回调新建的分支受重入保护。
- [x] Basic／Modern 通过 menu-item 的 expanded Part 提供较弱提示，活动项使用原高亮；
  应用可独立覆盖背景、边框及圆角，不污染选中语义或改变布局。
- [x] 回归归入既有 menu_test.go 和主题测试，覆盖宽限前后即时状态、500 ms 固定期限、
  任务取消、离开再返回、点击即时执行、两类回调重入、选中／展开语义及 Part 覆盖。
  新断言在旧实现上因即时关闭、链外路径丢失及未独立使用展开 Part 而失败，当前实现通过。
- [x] Linux amd64，独立 X11／Xfwm4（关闭合成），`go test -json ./... -count=1`：
  6407 项测试／子测试通过，82 个有测试包通过，156 个无测试包单列，零失败、零条件跳过。
  `go test -race ./gui ./ui` 及相关 GUI／UI／主题和菜单窗口入口的 `go vet` 通过。
- [x] 本机 menu_group 自动场景通过：Modern 的 Software／OpenGL 1×、OpenGL 1.5× 初始暗色、
  Basic 的 Software 2×；覆盖延迟关闭、三级链外保留超过保护期限、选中清理与逐层键盘返回。
  既有 menu_pointer 的 Software 1× 自动像素／输入回归通过。
- [x] OpenGL 1× 原生鼠标及实际画面复核：普通项立即高亮、旧子菜单宽限后关闭、
  源项弱提示、三级链外保留、返回执行一次，以及暗色向左翻转后的展开与路径保留。
- [x] Windows amd64、macOS arm64 的 GUI 测试目标及 menu_group 入口交叉编译通过。
- [ ] 本轮仅调整共享 GUI／主题，未执行 Windows／macOS 原生、多屏混合 DPI 或合成器专项验收。
  交叉编译不替代原生运行；原有平台专项缺口保留。

## 菜单关闭清理与动作提交（2026-11-24）

- [x] 设计将呈现／任务 epoch 与动作有效性分开，正常 SetMenu(nil)／重复 Hide 保留
  已选动作；模型替换、重开、来源变更及销毁继续取消旧动作。同步关闭并释放模态后执行一次。
  原始模型引用仅用于本次关闭后的成员检查，契约见 [子菜单](DesignMenuSubmenu.md#8-激活错误与重入)。
- [x] GUI 实现保留原始叶项及祖先模型，独立识别来源替换、重新呈现及销毁；
  TreeView／TabBar／TableView 的关闭清理不作改动，不新增公共 API。
- [x] 既有 menu_test.go 增加 Action／Command、鼠标／Enter、单层／级联的 8 组清理回归；
  旧实现均得到执行次数 0，修复后同步执行一次且动作内确认整链关闭、模态输入已释放。
  保留原失效断言，并覆盖清理后的原模型删除、模型替换后清空、重开再隐藏、其他弹层、
  禁用后恢复、动作替换及呈现者／宿主销毁。
- [x] 独立 widgets/context_menu 窗口通过真实控件的声明式入口查询临时菜单，验证
  三类控件的六种鼠标／Enter 组合、同步执行次数、可见副本及标签副本成为当前页。
  单层／级联、Software 1×、OpenGL 1× 暗色、OpenGL 1.5× 暗色级联自动场景通过。
- [x] Linux amd64，独立 X11／Xfwm4（关闭合成）、OpenGL 1×：原生鼠标打开三类
  右键菜单，分别点击 Clone 与 Home／Enter，实际各出现两个副本；F6 模型数量断言通过。
  Esc 取消没有新增动作。自动派发与原生操作分别验证，不涉及业务数据或系统设置。
- [x] Go 1.25.8，`go test -json ./... -count=1`：6430 项测试／子测试通过，82 个有测试包通过，
  157 个无测试包单列，零失败、零条件跳过。`go test -race ./gui ./ui ./widgets ./widgets/ui`
  和相关 GUI／UI／widgets 包及窗口入口的 `go vet` 通过。
- [x] Windows amd64、macOS arm64 的 GUI／widgets 测试目标与新窗口入口交叉编译通过。
- [ ] 本轮仅修改共享 GUI 契约，Windows／macOS 原生右键菜单操作未执行；
  交叉编译不代替原生运行，多屏混合 DPI 和合成器专项缺口仍保留。


<a id="mobile-settings"></a>

## 移动系统语言与明暗设置（2026-12-01）

- [x] Android/iOS 接入既有 Language、ColorScheme；保留 Composited，字体、字号、
  强调色逐字段不支持。API33+ 优先 OS 应用语言，其他来源、错误与资源归属见
  [设计](DesignMobileSettings.md)。不增加 Settings 公共接口、设置事件或 UI 协调特例。
- [x] Foundation 统一 NSArray；macOS ARM64 原生数组/语言单测、Cocoa Settings
  单测及 platform/settings 查询通过。Android JNI/SDK 可选初始化与 Application
  Context 最终释放、iOS 当前 Screen 查询及销毁后不可用有原生回归。
- [x] Android ARM64 模拟器：API33 AOSP ATD、API29 AOSP，480×800/160dpi（1x）。
  API33 原生及 GUI/UI 的亮暗往返、应用语言 fr-CA/de-DE 顺序与清空恢复、后台
  改设置后恢复、旋转及最终释放通过。API29 原生 en-US→fr-CA 系统语言启动查询、
  GUI 竖横竖尺寸、同进程输入/控件身份保留和清理通过。ART 日志确认启用
  -Xcheck:jni，未观察到 JNI error/warning。Software 为主，固定亮色 UI 另用 GLES。
- [x] iOS ARM64 Simulator 18.3/26.3、3x：原生首值（先于 Window 交付）、亮暗
  往返与 GUI/UI 自动更新通过；语言偏好参数分别验证 fr-CA、de-DE、ja-JP、ar-SA。
  18.3 另验后台改外观后恢复、固定亮色 GLES UI；输入及应用 fr 语言均保留。
  原生探针两版本均确认系统 Dark 与 Window Light 可同时成立；ios_bindings 在
  26.3 的系统亮/暗下分别将 Window 覆盖为相反外观，Settings 保持系统值，十项
  绑定/生命周期检查与 completed 通过。没有把偏好参数当作系统语言选择器操作。
- [x] platform/settings、gui/settings、ui/settings 均有独立入口、可见反馈和停止
  清理断言；共享包补充部分来源兜底及重建保留应用选择/输入的回归。
  Linux/X11、Xfwm4、Software、1x 的 GUI/UI 独立窗口检查通过。
- [x] Go1.25.8：独立 X11 中 `go test -json -count=1 ./...`，6652 项通过、0 失败、
  0 跳过；交付前 `go test ./...` 再次通过。`go test -race ./gui ./ui -run
  TestSettings -count=1`、相关包/窗口用例 go vet 通过。Windows amd64/macOS arm64
  受影响包和窗口入口仅编译验证；正式 APK、iOS Simulator App 与未签名 device IPA
  构建通过。既有用例的测试产物处理不变，未清理无关未跟踪文件。
- [ ] API29 镜像报告 mNightModeLocked=true，拒绝改变系统夜间模式，故仅验证其真实
  Light 查询，不把请求成功当作 Dark 验收。API30–32、其他 Android/iOS 版本、iOS15
  最低运行时、真机及系统语言选择器流程未运行；OS 可能重启语言变更后的应用。
  原生触摸/IME、真实 Scene disconnect/reconnect、字体/字号/强调色仍不在本批范围。

原始日志、截图和控制脚本保留在仓库外；本次自建窗口、模拟器及应用验收后清理。
不将合成文本提交、设备构建或截图单独视为完整原生交互通过。

### 普通文本字体与字号（2026-12-01）

- [x] 沿用 FontFamily/FontSize：Android 查询当前 Activity 的原生普通文本样式，
  按 TextView 优先级解析；iOS 查询推荐 Body 字体。保持 GUI 逐字段兜底、两秒检查
  与 UI 自动更新，不新增字号角色、设置事件或协调特例。来源和单位见
  [移动 Settings 设计](DesignMobileSettings.md#普通文本字体与字号)。
- [x] Android ARM64 API29/33 模拟器原生查询及 CheckJNI 通过。API33 的
  0.85/1/1.3/2 字体缩放、旋转、后台改字号后恢复、最终释放通过；API29 在
  240/320dpi（1.5x/2x）下验证像素到 DIP/pt 的换算及 1/1.3 字体缩放。
  GetFloatField 的负 jfloat 参考断言通过，未发现 JNI error/warning。
- [x] iOS ARM64 Simulator 18.3/26.3、3x：推荐正文在系统字号变化后更新；普通
  档位与辅助功能档位的 15/17/21/23/53pt 往返按各版本实际覆盖记录，恢复和
  销毁后不可用断言通过。UIKit 字体常量、对象/CGFloat ABI 与既有宿主清理检查通过。
- [x] Android API33（1x）和 iOS18.3（3x）的 GUI/UI 独立程序验证通过：Software
  跟随系统字号、固定样式的 GLES 版本保留明确字号，均更新可见系统值，保留输入、
  Widget 身份及应用语言。验收等待字号快照之后的实际绘制/布局条件，不把快照更新
  当作当帧布局已完成。较长字体名换行，字号独立显示。
- [x] GUI 回归覆盖字体/字号单独变化、分别失败/恢复及重复快照不通知；UI 覆盖
  自动重建、固定样式、选区和编辑状态保留。Linux/X11、Xfwm4、Software、1x 的
  GUI/UI 独立窗口检查通过；同一独立会话中 Go1.25.8 的
  `go test -json -count=1 ./...` 为6653项通过、0失败、0跳过。`go test ./...`、
  `go test -race ./gui ./ui -run TestSettings -count=1` 及相关包/窗口入口 vet 通过。
  Windows amd64/macOS arm64 共享包与窗口入口仅交叉编译；正式 APK、Simulator App
  和未签名 iOS device IPA 构建通过。
- [ ] Android API34+ 非线性文字缩放、原生自定义字体资源主题的运行期注入、
  iOS15 最低运行时及真机未执行。字体资源不能用族名表达时，FontFamily 明确不支持，
  FontSize 独立可用；不将未测路径算作通过，不扩大原生触摸/IME 或完整移动支持承诺。
- 交付复查的 `go test ./...` 曾在未改动的 `tests/window/ui/overlay` 进程启动时
  报 `signal: segmentation fault`；单包复跑、修改前/当前版本各150次独立启动均通过，
  全仓复跑通过。原因未确认，不将其归为已知既有问题或声称已修复；原始失败日志
  保留在仓库外。
