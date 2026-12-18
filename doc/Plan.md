# 当前计划

本页只保留当前准备做、正在做和尚未完成验收的事项，不维护完成日志。
长期方向与优先级见 [Roadmap](Roadmap.md)，技术契约和长期阶段安排见对应专题文档。
维护者在规划、合入批次或阶段收尾时集中更新，完成后移除；任务 PR 不强制修改本页。
普通变更、验证结果及历史诊断通过对应 PR 和 Git 历史查询，不另建归档文档。
旧条目可用 `git log -S '关键字' -- doc/Plan.md doc/Roadmap.md` 定位，再查看对应版本。

以下按当前源码和最新专题记录核对；“待验收”表示实现已存在，不能理解为尚未开发，
也不能据此推断其他未列出的平台组合已经通过。候选方向不等于当前排期。

## 待实施

### v0.9.0：float64 DIP

- [ ] 将共享逻辑几何、布局、滚动、输入、几何动画及对应公共 API 迁移为直接
  `float64`，不引入 DIP／Scalar 数值别名；保留原生 ABI、物理像素及 GPU 表示边界。
- [ ] 打通大坐标输入累计、文档／视口重基、命中与 Snapshot 的精度链，覆盖后端
  像素对齐和文字／图片回归，完成同条件性能对照及 v0.9.0 API 迁移说明。

范围、阶段和验收条件见 [float64 DIP 迁移计划](HiDPI.md#float64-dip-v090)。

### WindowHandle 与 HeaderBar

- [ ] 增加轻量 `gui.WindowHandle`／`ui.WindowHandle`：单子项透传，无默认装饰、
  留白或最小高度，复用 Chrome 命中与拖动交互，不参与窗口按钮避让和标题行高度协作。
- [ ] HeaderBar 默认透明、Padding 为 0；保留可覆盖的 40 DIP 最小高度与默认垂直
  居中，提供显式内容对齐入口，保留窗口按钮实际占位避让。
- [ ] 共用拖动查询，回归 Native 装饰、命中优先级、嵌套、跨窗口挂载、布局、
  基线、焦点与语义，补齐示例及迁移说明。通用安全区域不作为本任务前置。

设计见 [WindowHandle 与 HeaderBar 分工](DesignGUIWindowChrome.md#planned-windowhandle-and-headerbar-separation)。

### CheckButtonGroup 生命周期

- [ ] 按既有设计补充 Widget 最终销毁通知、显式解除分组和相关生命周期回归，
  以确定的销毁边界清理关联；普通卸载、重挂和移交仍保留状态。
  当前实现仍使用 weak 引用；不把 GC 回收时机等同于业务生命周期。

设计见 [确定的分组生命周期](DesignCheckButton.md#待实施确定的分组生命周期2026-11-05)。

### 移动平台后续切片

- [ ] 继续核对 Android/iOS 的资源失败路径：Android 全 NULL EGL 数量查询的原生
  挂起、解绑失败传播及目标终止仍需独立处理，不以重试或参数改写掩盖原生问题。
  当前证据限于专题中记录的模拟器；真正 context loss、多宿主交错仍待验收。

触摸、GUI 手势、移动 Settings 和默认 GPU 选择已接入，不重复排为新功能。
长期阶段与原生证据见 [移动接口复核](PlanMobileAPI.md)、
[移动平台](DesignMobilePlatform.md)、[触摸](DesignTouchInput.md)和 [IME](DesignIME.md)。

### Linux arm64

- [ ] 完成现有 Linux 后端的架构适配及完整系统模拟桌面验收：原生 ABI、回调、
  排版、Software／OpenGL 和正常窗口输入。pipe／poll 编译阻塞已修正，不再列为待修。
  完成后按实际结果更新支持说明；实体 GPU 与真实性能不由模拟环境替代。

范围见 [Linux arm64 专项计划](PlanLinuxArm64.md)，不捆绑 Wayland 或 EGL／GLES。

### 剪贴板原生格式

- [ ] 在已有多格式接口上扩展原生位图和文件列表互通，明确原生格式、PNG／路径列表
  与文件管理器之间的映射和资源归属；已有文本／HTML／私有 MIME 不代表这些能力已实现。

范围见 [Clipboard](Clipboard.md)，不同时扩展所有候选剪贴板服务。

## 已记录问题，待复核处理

- [ ] TabBar 未溢出时，零宽 `tab-scroll-button` 仍可进入 Tab 顺序；核对焦点准入，
  不取消正常关闭按钮的键盘可用性。验证入口为 `tests/window/widgets/tabs`。
- [ ] X11 合成能力变化后的 Visible 事实、Tooltip／DropDown 不透明降级及运行期
  表面重建尚未收敛，见 [透明呈现](DesignTransparency.md)。
- [ ] Windows 既有测试失败需在当前版本复核并处理：
  `TestTabLabelRetainsRealLineHeight/14` 报 `removing close retained stale reserved width`；
  `TestDriverToolchainInsideModuleCache` 报移动 driver 无法确定 GOROOT。
  原版本已由相同定向命令复现；这不是 Linux 全仓测试失败的结论。

  ```bash
  go test ./tests/integration/typography ./platform/mobile/base -run '^(TestTabLabelRetainsRealLineHeight|TestDriverToolchainInsideModuleCache)$' -count=1
  ```

- [ ] Linux Mesa llvmpipe／OpenGL 1x 的圆角窗口像素断言：外缘 `(17,0)` 曾得到
  RGBA `{27,27,27,30}`，参考 `{24,24,24,27}`，超出原 ±2 预算；未修改基线同样失败。
  用 `GOUI_PLAT_PAINTER=opengl GOUI_PLAT_SCALE=1 go run ./tests/window/gui/corner_radius -auto`
  复核当前状态，不直接放宽容差，见 [圆角设计](DesignCornerRadius.md)。
- [ ] `tests/window/gui/text_sizing` 的 Pango／Software 1x 曾报
  `single-line pixels differ theme=0 at 56,10`，旧实现也失败；需复核像素预期与真实
  排版行为，保留有效断言，见 [文字尺寸与测量](DesignTextEditing.md)。
- [ ] Xfwm4 下 `Center=false` 窗口 Hide／Show 后重新定位的既有差异需复核，
  按 [窗口管理契约](DesignWindowManagement.md) 区分应用请求与窗口管理器约束。

无法稳定复现的历史启动异常和单次环境阻塞不持续列为当前缺陷；证据留在 Git 历史。
既有 Windows SDK／win32 与 Foundation vet 诊断尚未统一清理，不将相关定向检查
等同于全部 vet 通过，后续涉及这些实现时按原始诊断复核。

## 已实现，待补验收

### 触摸与滚动

- [ ] 实体触屏验收快速滑动不误按、按住后滑动取消、短轻点可见反馈及点击一次，
  覆盖普通按钮、滚动容器与模态 Dialog；同时核对焦点、卸载与新接触接管。
- [ ] Windows 实体精确触控板复核 Pixel／Continuous、完整系统惯性及下一次 Begin；
  Linux XI 连续轴与 macOS 原生阶段／系统惯性分别用物理设备验证，包含 Shift 轴向。
- [ ] Android/iOS 真机复核慢拖的小数位置、直接触摸惯性、滚动文字清晰度、多指
  缩放／旋转及旋转中持续触摸；桌面直接触屏与不同触控板驱动的边界分别记录。

原则保持“系统已提供惯性就直接使用，GOUI 处理原始拖动才补充惯性”。
合成触摸、系统输入注入、COM 探针和目标编译不能代替物理设备手感。
设计见 [滚动](DesignScrolling.md)、[触摸](DesignTouchInput.md)和
[按压反馈](DesignGesture.md#9-触摸竞争期间的按压反馈)。

### 移动绘制、生命周期与设置

- [ ] 在 iOS 真机和更多 Android 输入法上复核预编辑、候选定位、取消及输入框切换。
  分屏或键盘遮挡时，检查选区手柄拖动、触摸编辑菜单与焦点输入框的可见性。
- [ ] 默认 OpenGL ES、显式 Software 与 GPU 创建失败降级的真机验收，核对颜色、
  前后台、恢复、旋转与资源释放；硬件 GPU 性能单独测量，不推断自动 context loss 换后端。
- [ ] iOS 真机、实际 Scene 断开／重连、多 Scene 与最低支持版本；Android 多 Activity、
  更多系统版本及后台恢复。模拟器的成功不扩大真机支持承诺。
- [ ] 用小型真实应用验证桌面／移动分别组织视图、共享状态和组件的完整使用流程，
  再明确移动支持边界，不以构建或单个触摸用例代替应用闭环。
- [ ] 移动 Settings 的系统语言／明暗、Android API30–32、API34+ 非线性字号缩放、
  自定义字体资源主题及 iOS 最低运行时／真机。API29 夜间模式锁定的环境未通过暗色验收；
  无法用族名表达的字体资源继续如实报告不支持。
- [ ] Android Typography 的 WrapChar、更多系统版本与真机排版验证，按文字后端
  当前契约确认范围，不因基础 TextLayout 已接入宣称全部文字能力完整。

范围见 [移动接口复核](PlanMobileAPI.md)、[移动 Settings](DesignMobileSettings.md)和
[移动平台](DesignMobilePlatform.md)。

### 高刷新率与帧机会

- [ ] 真实高刷、混合刷新率跨屏、VRR、ProMotion 和 Android ARR 验收，观察动画、
  空闲停帧、隐藏恢复及刷新率变化。按需调度已实现，Windows 合成器时钟与 X11
  Present MSC 尚未接入；兼容调度结果不能视为上述能力通过。

契约与当前平台路径见 [动画与帧机会](DesignAnimation.md#平台帧机会与刷新率2026-12-02)。

### 窗口、浮层与绘制

- [ ] Windows 11 原生窗口外观跟随应用亮暗，核对系统主题组合下的外框、标题与按钮；
  macOS 系统暗色组合及主题切换后按钮定位，保留请求成功与可见外观的区别。
- [ ] 多屏／混合 DPI 下的全屏、恢复、窗口按钮避让，以及 Popover 同宿主复用、
  跨宿主切换、屏幕边缘退避和级联菜单阴影交叠；按具体场景追加，不强制全组合遍历。
- [ ] 原生硬件 GPU／真实 HiDPI 下的裁剪、圆弧、圆角、透明细边框和相邻内容覆盖，
  补足既有 Software／OpenGL／Direct2D 验收边界。Windows OpenGL 的环境创建失败
  不能以 Software 回退替代通过；逻辑缩放不能代替真实系统 DPI。

设计见 [窗口外观](DesignWindowChrome.md)、[共享浮层](DesignSharedPopover.md)、
[子菜单](DesignMenuSubmenu.md)、[绘制裁剪](DesignGraphicsClipping.md)和
[颜色契约](DesignGraphicsColor.md)。

### 文本、剪贴板与拖放

- [ ] 真实 IME 的候选定位／预编辑、遮蔽输入与上下文切换，以及双向文本、混合 DPI、
  测量与命中边界的桌面交互；`CommitText` 和离屏排版不能替代原生输入法。
- [ ] 原生文件／文本／URL／MIME 与 Explorer／Finder 的双向拖放、动作协商、
  会话取消和销毁竞态，补验 Linux 外部大文本反向 INCR。覆盖虚拟行回收、标签跨窗口
  转移及预览失败后的继续拖动；已有内部测试不等于外部应用互操作通过。
- [ ] 已有文本／HTML／私有 MIME 剪贴板的跨应用编辑及 MarkDoc 富文本接入，
  按 [Clipboard](Clipboard.md) 的结果与资源契约验收。

原生 Popover IME 是独立未实现功能，见 [Roadmap](Roadmap.md#future-popover-ime)。
XIM 同步调用期间服务退出导致 libX11 等待回复仍是已知限制，不用任意超时兜底。

### 构建、签名与分发

- [ ] Windows 原生 NTFS 上独立 `.p12`／`.p8` 的 macOS 组包、签名、公证及归档全流程；
  Linux/macOS 已有独立文件验收，Windows 目标编译不算原生验收。
- [ ] Android 物理／16 KiB 内核设备与有效证书／profile 的 iPhone 正式签名安装、
  更新和运行闭环；SDK 派生输入再分发审核、组件公开分发及新 Go 版本基座逐项确认。
- [ ] Linux 启动器安装集成及真实外部打开行为，按当前打包格式和应用入口验证，
  不扩大为 DEB／RPM、提权或自动安装设施。

范围见 [移动构建](DesignMobileBuild.md)、[移动基座](DesignMobileBase.md)和
[构建打包](DesignBuildPackaging.md)。

## 暂缓

- 滚动范围预估／范围加载与统一 Requester：保留独立追加能力和统一逻辑区间两种
  方案的取舍，尚未选型；先明确占位、表格身份、树子项总量和稀疏定位契约，见
  [列表更新设计](DesignListUpdates.md#滚动范围预估与-requester-取舍暂缓)。
- 高频 UI 绑定优化：先做相同环境、后端和规模的耗时／分配对照，覆盖外部重排、
  模型变化与最新回调；不跳过真实刷新或改变 State 通知，见
  [Demo 优化取舍](DemoFrameworkNotes.md#10-高频-ui-绑定优化记录暂缓实施)。
- macOS 文件过滤差异：继续按 [应用反馈计划](PlanFrameworkGapFixes.md) 中的暂缓
  结论处理；未确认需求前不增加专属扩展接口。

其他需求／测量触发方向见 Roadmap，不把全部候选功能重复列为本页待办。
