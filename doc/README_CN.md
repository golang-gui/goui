<p align="center">
  <img src="logo/goui-logo.svg" width="400" alt="GOUI">
</p>

<h1 align="center">无需 GCC，用 Go 构建轻量、现代的桌面应用</h1>

<p align="center">
  <a href="../README.md">English</a>
</p>

GOUI 是纯Go实现的原生 GUI 框架。用 Go 编写界面与业务逻辑，非套壳浏览器引擎，无需 C/C++ 构建工具链。

当前版本已具备开发小型桌面应用所需的基础机制和控件，公共 API 仍在完善。

当前处于 `v0.x`，迭代之间也可能需要适配 API 或行为变化；版本分级、兼容性和维护
范围见[发布规范](Release.md#1-版本与发布范围)。

## 相关项目

| 项目 | 用途 |
| --- | --- |
| [goui-sourceview](https://github.com/golang-gui/goui-sourceview) | 代码编辑器扩展，支持语法高亮、补全、括号匹配和查找替换。 |
| [applesdk](https://github.com/golang-gui/applesdk) | 纯 Go 的 macOS SDK 绑定，提供 StoreKit、iCloud 和 CloudKit 等服务。 |


## 使用 AI 编写应用

[GOUI 应用开发 Skill](../skills/goui-app/SKILL.md) 帮助你的 AI 正确使用 GOUI 的接口、
状态、布局、样式和资源，并完成构建与调试。只需告诉 AI：

> 请按照 https://github.com/golang-gui/goui/blob/main/skills/INSTALL.md 的说明，安装 GOUI 应用开发 Skill。

AI 会按[安装说明](../skills/INSTALL.md)使用当前工具的原生技能机制完成安装，
不支持 Skill 的工具可以直接阅读开发指南，但不等同于原生安装。

## 示例

macOS — 亮色外观，英文 · 音乐播放器

<img src="images/music.png" alt="macOS 上的 GOUI Music：亮色音乐播放器，包含转动的唱片、随专辑变色的背景、频谱和播放列表">

Linux / X11 — 暗色外观，英文 · 系统监控

<img src="images/monitor.png" alt="Linux/X11 上的 GOUI Monitor：暗色系统监控，包含 CPU 环形指标、历史曲线、网络速率和进程表格">

Windows — 亮色外观，中文 · 即时通讯

<img src="images/chat.png" alt="Windows 上的 GOUI Chat：亮色聊天客户端，包含会话列表、消息气泡和输入区">

也可以在仓库根目录直接运行当前源码：

```sh
CGO_ENABLED=0 go run ./example/music
CGO_ENABLED=0 go run ./example/monitor
CGO_ENABLED=0 go run ./example/chat
```

## 体验 Demo

Windows — Direct2D，暗色外观，英文 · 图形与动画

<img src="images/demo.png" alt="Windows 上的 GOUI Demo：英文暗色图形与动画页，包含完整窗口外观">

[Demo](../example/demo) 是控件展厅，集中展示基础控件、文本编辑、布局、数据视图、可拖出的
标签页、覆盖层、图形、动画和系统集成，支持切换亮暗模式、主题色和八种界面语言。

**Demo 0.8.4 / build 1** 已发布，更新 DrawingArea 直接绘图、连续尺寸动画和
Diagnostic HUD 展示。变化与 API 迁移见 [v0.8.4 发布说明](ReleaseV084.md)，操作见
[Demo 使用说明](../example/demo/README.md)。

| 平台 | Demo 下载 |
| --- | --- |
| Windows x64 | [下载 EXE](https://github.com/golang-gui/goui/releases/download/v0.8.4/goui-demo-v0.8.4-windows-amd64.exe) |
| macOS Apple Silicon | [下载 .app ZIP](https://github.com/golang-gui/goui/releases/download/v0.8.4/goui-demo-v0.8.4-darwin-arm64.zip) |
| Linux x64 / X11 | [下载可执行文件](https://github.com/golang-gui/goui/releases/download/v0.8.4/goui-demo-v0.8.4-linux-amd64) |

上方为已发布的 **Demo 0.8.4 / build 1**。来源、摘要和验收范围见[发布说明](https://github.com/golang-gui/goui/releases/tag/v0.8.4)及其 BUILD-INFO.md / SHA256SUMS 附件。

Linux 下载后先执行 `chmod +x goui-demo-v0.8.4-linux-amd64`，再启动程序。
macOS 解压后打开 `GOUI Demo.app`，已使用 Developer ID 签名并通过 Apple 公证。

## 为什么选择 GOUI？

- **No cgo，无需 GCC。** 桌面应用使用 `CGO_ENABLED=0` 和 Go 工具链构建，支持已适配目标的交叉编译。原生 API 在运行时绑定，构建桌面应用不需要 C/C++ 编译器。
- **单二进制交付。** 图标等资源可通过 Go 的 `embed` 一同嵌入。Windows EXE、Linux 二进制可以直接运行；macOS 可将二进制包装为 `.app`，补齐应用身份、图标和签名。
- **现代外观，原生集成。** Modern 样式提供多平台一致的亮暗外观和主题色，窗口装饰、字体、文字排版、输入法、剪贴板和文件对话框利用系统能力。
- **AI友好。** 语义快照描述控件树；`gui/dev` 提供窗口和Popover 检查、输入事件派发与文本提交，用于调试及 AI 自动化。

### 站在巨人肩膀上

GOUI 吸收成熟框架的设计经验，而不是重新发明所有机制：

参考[GTK4](https://docs.gtk.org/gtk4/) 的控件与事件控制器、[Flutter](https://docs.flutter.dev/ui/layout/constraints) 的约束布局、[Qt](https://doc.qt.io/) 和 [Avalonia](https://docs.avaloniaui.net/) 的桌面集成，以及 [SwiftUI](https://developer.apple.com/documentation/swiftui) 的声明式组合。最终服从 Go 风格和实际需求，不照搬任何一个框架。

底层利用 Direct2D/DirectWrite、Core Text、Pango/Cairo 等原生能力，以及项目维护的[NanoVG Go 分支](https://github.com/golang-gui/nanovgo)。SVG 使用项目维护的[oksvg 分支](https://github.com/golang-gui/oksvg)。这些成熟基础被收敛在清晰的平台、控件和声明式边界内。

## 程序大小与内存占用

GOUI 是原生GUI框架，资源占用较小，但具体可执行文件大小与运行内存取决于应用内容和绘制后端。

### 可执行文件大小

下表为历史参考测量：使用 Go 1.25.8、`CGO_ENABLED=0`、`-trimpath`、`-ldflags="-s -w"` 构建，Windows 另加 `-H=windowsgui`。当前构建大小可能不同。

| 目标 | 最小应用 | Demo |
| --- | ---: | ---: |
| Windows amd64 | 6.02 MiB | 11.01 MiB |
| macOS arm64 | 6.05 MiB | 10.54 MiB |
| Linux amd64 | 6.51 MiB | 11.79 MiB |

完整 Demo 包含 Logo、SVG 图标、八语言资源和九个功能页面；Windows 包含生成的图标及版本资源。不包含 `.app`元数据、安装包／压缩包开销或系统库。

### 进程内存占用

| 应用 | RSS | PSS |
| --- | ---: | ---: |
| 最小应用 | 58.8 MiB | 28.6 MiB |
| Demo | 78.5 MiB | 46.2 MiB |

Linux平台下的运行时数据参考(RSS 包含驻留的共享库页面，PSS 按进程分摊共享页面)；其他平台可能会有出入。

## 当前源码支持的能力

| 分类 | 已支持能力 |
| --- | --- |
| 声明式 UI | 状态与属性绑定、局部依赖追踪和子树更新、View 组合、通用修饰、自定义 Widget／View。 |
| 基础控件 | 按钮与连排按钮组、图片／图标、复选／单选／按钮式选择及分组、Switch、DropDown、可组合设置／操作条目 ListRow 及连接行分组、长条／圆形进度指示。 |
| 文本 | 格式化与可选择的 Label；Unicode 单行／多行编辑、窗口原生 IME、选词与三击逻辑行拖选、剪贴板、撤销／重做、占位提示、自定义遮蔽、末字素短暂显露和可组合输入过滤。 |
| 布局 | 约束式横纵线性盒、换行布局、Fixed 定位、基线对齐、四边 Padding、滚动、SplitView、Overlay、参与布局的子树缩放及可选安全区域几何退让。 |
| 数据视图 | 虚拟化列表及列表／表格／树按需分页；具备视口行区域、局部行样式和连续选区背景的树；具备可编辑单元格、独立伸展／收缩分配、稳定手动列宽、排序、自有样式部件及独立单元格／滚动槽／视口边框的表格。 |
| 多标签工作区 | 关闭请求与右键菜单、拖动排序、缩小与溢出滚动、跨窗口移交、拖出创建窗口。 |
| 菜单与覆盖内容 | 自适应菜单栏、级联子菜单、菜单按钮及分组联动、共享 Command 与实时启用和勾选状态、独立快捷键文本列、右键菜单、Popover、Tooltip、模态输入边界、窗口内 Dialog 和 Toast。 |
| 输入交互 | 快捷键、Tab 导航与键盘焦点提示、携带即时连续按下次数的类型化控制器回调、触摸和多指组合变换、手势竞争、连续滚动与触摸惯性，以及应用内和跨应用拖放。 |
| 绘图与外观 | Software／OpenGL／Direct2D、HiDPI、变换、裁剪与路径擦除、透明、独立四角圆角、统一宽度与颜色的可选择边框、盒形阴影、SVG 与样式化图标、自定义绘制、DrawingArea 直接绘图及控件离屏渲染。 |
| 主题与本地化 | Basic 兜底与 Modern 主题、亮暗模式、主题色和语义色、样式作用域、系统设置、本地化资源及八语言内置文案。 |
| 窗口与系统 | 原生／Integrated／自绘装饰、HeaderBar 与窗口控制、透明窗口、定位／初始居中、原生亮暗外观请求、任务栏偏好、文件对话框及访问凭据、多格式剪贴板、打开链接／文件。 |
| 动画与开发工具 | GUI 线程定时器、支持自定义插值／曲线的帧驱动动画、可绘制检查与裁剪外绘制跳过、语义快照与输入自动化、可选 CPU 帧／资源诊断及 FPS HUD、标准 Go 执行追踪，以及构建打包工具。 |

核心控件位于 `gui`，声明式绑定位于 `ui`；配套控件位于 `widgets`，对应绑定位于
`widgets/ui`。

### v0.8.4 更新

- **像素对齐：** 明确 Auto／None／Prefer 模式、`GOUI_PIXEL_SNAP=auto|custom|none` 和 Icon／Image 局部策略；布局、滚动和动画继续保留连续 DIP。
- **自定义绘图：** DrawingArea 直接使用当前控件 Painter，应用自行管理缓存；修正视口定位、嵌套裁剪、文字原点和 Direct2D 曲线精度。
- **布局：** Zoom 在布局、绘制、输入和语义边界中统一缩放子树；ContentBox 按选边处理移动安全区域，修正虚拟列表尺寸并减少 SplitView 的重复测量。
- **文本与诊断：** Label 的文本期望宽高向上取整到 DIP，实际分配仍保持连续；Diagnostic HUD 首行显示 FPS，名称和值分别对齐。

Demo **0.8.4 / build 1** 保留九页导航和八种语言。升级前请阅读
[v0.8.4 迁移说明](ReleaseV084.md)，特别是 DrawingArea 和自定义 Painter 实现。
移动端继续属于实验性支持；移动 Popover、Back 输入和完整原生 IME 不在本版支持范围内。

计划在 **v0.9.0** 将逻辑 DIP 与共享几何从 float32 直接迁移为 **float64**，涉及
公共数值 API 类型变更。v0.8.4 仍使用 float32，详见
[迁移计划](HiDPI.md#float64-dip-v090)。

## 快速上手

需要 **Go 1.24 或更高版本**，以及支持的桌面环境。创建模块并添加 GOUI：

```sh
mkdir hello-goui
cd hello-goui
go mod init example.com/hello-goui
go get github.com/golang-gui/goui@latest
```

保存为 `main.go`：

```go
package main

import (
    "fmt"
    "log"

    "github.com/golang-gui/goui/theme/modern"
    "github.com/golang-gui/goui/ui"
)

func counterText(count *ui.State[int]) ui.View {
    return ui.Build(func() ui.View {
        return ui.Label(fmt.Sprintf("Clicked %d times", count.Get()))
    })
}

func main() {
    count := ui.MakeState(0)
    err := ui.Run("com.example.Hello", func(app ui.App) ui.RootView {
        return ui.Root().
            StyleSheet(modern.FromSettings(app.Settings())). // 使用“现代”主题
            Windows(
                ui.Window("main").
                    Title("Hello GOUI").
                    Size(480, 240).
                    Content(
                        ui.VBox(
                            ui.Modify(counterText(&count)).MainWeight(1),
                            ui.Button("Click me").OnClick(func() {
                                // count.Set(count.Get() + 1) 的更优用法：
                                count.Update(func(old int) int {
                                    return old + 1
                                })
                            }),
                        ).Spacing(12).Padding(20),
                    ),
            )
    })
    if err != nil {
        log.Fatal(err)
    }
}
```

在当前平台构建并运行：

```sh
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o hello-goui .
./hello-goui
```

Windows PowerShell 使用 `$env:CGO_ENABLED='0'`，然后执行：

`go build -trimpath -ldflags="-s -w -H=windowsgui" -o hello-goui.exe .`。

View 是普通 Go 值。`ui.Build` 会自动追踪同步构建期间的 `State.Get()` 读取，状态变化时更新对应子树；像此例的 `count` 一样，将状态保存在反复构建的视图之外。函数返回 `ui.View` 时，通过 `ui.Modify` 设置公共修饰，不增加 Widget 或布局边界。单个属性仍可用 `BindText(&state)` 等绑定；`App.RequestUpdate` 显式重建全应用。系统设置变化也会自动重建此例并更新 Modern 样式。

## 平台与依赖

当前桌面应用目标为：

| 平台／当前发布目标 | 窗口系统 | 绘图后端 | 文字排版 |
| --- | --- | --- | --- |
| Windows / amd64 | Win32 | Direct2D、OpenGL、Software | DirectWrite |
| macOS / arm64 | AppKit | OpenGL、Software | Core Text |
| Linux / amd64 | X11 | OpenGL、Software | Pango / Cairo |

Windows、macOS 使用操作系统提供的原生框架。Linux 当前后端需要 X11 显示服务(Wayland 会话需要 XWayland)。运行库包括X11/Xext/Xrender/Xrandr/Xcursor、GL/GLX、GLib/GIO、Fontconfig 和 Pango/Cairo；
外观设置使用 XSETTINGS，GTK 提供主题强调色与原生文件对话框。Linux Integrated 窗口装饰需要合成器，否则自动回退原生装饰。

可通过 `GOUI_PLAT_PAINTER=software` 或 `opengl` 选择绘图后端，Windows 还支持`direct2d`。平台详细说明见 Demo 使用说明。

离屏排版可以直接使用 [GoText](DesignGoText.md)。`gotext.NewIsolatedContext()` 只使用内嵌的 Go Regular 和通过 `AddFont` 注册的字体。`gotext.NewSystemContext(lang)` 还会尝试加载系统字体，支持传入 BCP 47 语言偏好。两种方式都不影响窗口使用的原生排版器。

### 构建与打包

普通 `go build` 即可构建应用。可选的 [`cmd/goui`](../cmd/goui/README.md) 从`goui.toml` 生成平台资源并协助打包：Windows 图标与版本资源，macOSInfo.plist／ICNS／`.app` 与显式签名，以及 Linux desktop／图标资源。
这些步骤不需要 GCC；macOS 签名可使用独立 PKCS#12 凭据与 Notary API，也保留 macOS 钥匙串和 Apple 工具入口。

例如，构建 Demo 并生成平台资源：

```sh
CGO_ENABLED=0 go run ./cmd/goui build -config example/demo/goui.toml -ldflags="-s -w"
```

### 移动端支持

Android 与 iOS 支持正在开发。源码已包含原生宿主、绘制、排版、应用构建、基础触摸与
组合手势、滚动和系统设置；默认 OpenGL ES，Software 可显式指定或在初始化失败时降级。
原生 IME、文本选择手柄与安全区域仍在推进，不承诺完整的移动文本编辑体验。
目前以桌面应用为主要使用场景。

## 环境变量

通常无需设置。以下变量用于启动配置、调试或兼容性验证，请在启动前设置，修改后重新启动应用；它们不是运行时切换接口。

| 变量 | 用途与取值 | 默认行为 |
| --- | --- | --- |
| `GOUI_PLAT_SCALE` | 覆盖界面的逻辑单位到物理像素的缩放比例，支持分数，如 `1`、`1.5`、`2` | 按平台获取系统缩放；未设置、解析失败或非正数时不覆盖 |
| `GOUI_PLAT_PAINTER` | 选择绘图后端：`opengl`、`software`；Windows 还支持 `direct2d` | 使用平台默认后端及其初始化降级策略 |

`GOUI_PLAT_SCALE=2` 表示 1 DIP 对应 2 个物理像素，它不修改操作系统的显示设置，也不能代替真实设备上的 HiDPI 验证。

应用可在创建应用和原生资源前，通过启动代码设置 `GOUI_PLAT_SCALE`。
Windows、macOS 和移动端在创建 Window 时保存覆盖值，所属 Popup 沿用该值；
之后修改环境只影响新窗口。未指定覆盖值时，原生 DPI 和 backing scale 变化仍然生效。
Linux/X11 保持显示级的启动缩放快照。

绘图后端名称使用小写。未设置或名称不识别时使用默认选择：

- **Windows：** 默认 Direct2D，初始化失败时依次尝试 OpenGL、Software。

  指定 `direct2d` 也遵循这个顺序；显式指定 `opengl` 时不自动降级，初始化失败会返回错误。

- **Linux / macOS：** 默认 OpenGL，初始化失败时降级到 Software；指定 `opengl` 也遵循此策略。

- 指定 `software` 时直接使用软件绘制。这些降级发生在后端初始化时，不是运行期间自动切换。

Linux / X11 还识别以下兼容变量：

| 变量 | 用途 |
| --- | --- |
| `GDK_SCALE` | 指定缩放比例，如 `1`、`2`；优先级为 `GOUI_PLAT_SCALE` > `GDK_SCALE` > 桌面 DPI 设置 |
| `XCURSOR_THEME` | 指定已安装的鼠标光标主题名称，覆盖桌面光标主题设置 |
| `XCURSOR_SIZE` | 指定鼠标光标大小，使用正整数像素值，如 `24`、`32`，覆盖桌面光标大小设置 |

例如，在仓库根目录用 Bash 启动 2x 缩放的软件绘制 Demo：

```sh
CGO_ENABLED=0 GOUI_PLAT_PAINTER=software GOUI_PLAT_SCALE=2 go run ./example/demo
```

Windows PowerShell 示例：

```powershell
$env:CGO_ENABLED = '0'
$env:GOUI_PLAT_PAINTER = 'direct2d'
$env:GOUI_PLAT_SCALE = '1.5'
go run ./example/demo
```

Bash 示例中的变量仅对该命令生效；PowerShell 示例会保留在当前终端会话中。
恢复自动选择时，删除相应变量并重启应用，例如在 PowerShell 中执行：
`Remove-Item Env:GOUI_PLAT_PAINTER, Env:GOUI_PLAT_SCALE -ErrorAction SilentlyContinue`。

### 可选开发工具

`GOUI_DEV_ADDR` 是 [`gui/dev`](../gui/dev) 开发适配层的监听地址，不属于平台绘制配置。
应用需先添加 `import _ "github.com/golang-gui/goui/gui/dev"`，再设置此变量才会启用；
未导入该包或未设置变量时不会启动服务。例如运行已导入该包的应用：

```sh
GOUI_DEV_ADDR=127.0.0.1:8888 ./your-app
```

服务提供语义快照、输入事件派发和文本提交。请仅用于本地开发，不建议在正式交付中启用。

独立的 [`gui/diagnostics`](../gui/diagnostics) 包支持显式启停 CPU 帧与资源采集，无需开发服务器。
开发适配器另提供 `/goui/dev/diagnostics` 端点用于开始、读取和停止；单纯读取不会开启采集。

采集期间还可显示不拦截点击的 FPS HUD。未开启 Capture 时，显式启用 Go
`runtime/trace` 仍可记录 `goui.frame` 任务及布局、绘制阶段。Demo 提供
`-trace <文件>` 参数，正常关闭后用 `go tool trace <文件>` 读取；CPU 与分配分析
可使用 Go 标准 `pprof` 工具。框架不会自动启动分析器、HTTP 服务或持续重绘循环。

## 小而清晰的分层

```text
ui        声明式 View 与显式更新协调
gui       控件、布局、绘制、事件、焦点、信号与语义快照
platform  原生窗口、事件循环、输入、绘图与文字排版
```

按需选择使用的层次。`animation`、`layout`、`style`、`icon`、`mlang` 提供专注的能力，`gui/dev` 是可选的调试适配层。GOUI 希望成为实用的 GUI 工具包，而不是浏览器或无所不包的平台 SDK。

## 后续路线

- 移动端文本输入、屏幕安全区域，并优化触摸使用体验。
- 适配更多架构、窗口系统与绘制后端。
- 增加更多用途控件与可复用应用组件。
- 持续优化性能和内存占用。

## 许可证与致谢

GOUI 使用 [MIT 许可证](../LICENSE)，依赖保留各自许可证。

[Logo](logo/goui-mark.svg) 保留 Go gopher / Renee French / CC BY 4.0 的归属说明。

## Star 历史记录

[![Star History Chart](https://api.star-history.com/chart?repos=golang-gui/goui&type=date&legend=bottom-right)](https://www.star-history.com/?repos=golang-gui%2Fgoui&type=date&legend=bottom-right)