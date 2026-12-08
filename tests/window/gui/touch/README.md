# 基础触摸与 GUI/UI 操作验收

本例使用普通 Surface/Window、ContentBox、Button、TextInput、Switch、ScrollView。GUI 与声明式
UI 构建相同场景，按压、点击、选择和滚动都由正常事件分发驱动，不依赖 DevServer。
入口注释列出初始状态、操作、预期、副作用与退出；以下补充构建及报告。

整个页面由 ContentBox 按四边安全区域摆放，页面内部保留16 DIP间距，不使用固定
顶部间距代替系统建议区域。没有 SafeArea 能力的桌面仍使用完整客户区。滚动视口
位于 ContentBox 内，列表从 Row 00 到 Row 63，共64项，便于连续滑动、惯性与首尾测试。

## 功能首页

默认启动即显示首页，移动端无需传递命令行或环境变量，也无需为每种功能重新构建。
先选择 GUI/UI 和明暗主题，再进入基础滑动、小数连续滚动或双指变换。自动校验入口
分别检查点击与滑动、惯性、小数滚动和双指变换，完成后显示“校验通过”，保留页面
供检查。点击“返回首页”后可重选，重新进入会建立新的计数、滚动及手势状态。

后端和缩放属于宿主启动设置：首页选择自动、Software 或 OpenGL（Windows 另有
Direct2D），以及自动、1、1.5、2、3倍率，点击“保存启动设置”。在系统中结束应用
进程后重开生效，首页始终显示当前实际后端与 px/DIP，和待保存的选择分开。移动端
显式 OpenGL 要求设备提供 OpenGL ES3；不支持时可清除此测试应用数据恢复默认选择。
设置保存在应用报告目录的 settings.json；清除报告时可保留该文件。

首页自身使用 UI；选择 GUI 时通过普通 WidgetView 挂载原有命令式场景，选择 UI 时
使用原有声明式场景，共用一个应用与宿主。返回会停止场景计时器、断开观察和信号，
UI 协调移除旧子树；校验完成只停止该校验，不退出应用。

## 桌面

```sh
go run ./tests/window/gui/touch
go run ./tests/window/gui/touch -launcher -auto -painter software
go run ./tests/window/gui/touch -auto
go run ./tests/window/gui/touch -auto -ui -painter opengl
```

默认跟随平台选择，保留已有 `GOUI_PLAT_PAINTER` 环境配置。需要绘制对照时再使用
`-painter software/opengl/direct2d` 覆盖配置；显式指定后核对实际 Backend，降级则失败。
成功输出与报告的 `backend` 均记录实际后端，`painter` 只记录显式请求（默认空）。
`GOUI_PLAT_SCALE=1/2` 检查布局和像素倍率。
自动场景等待有效布局、绘制和宿主焦点，20 秒超时；成功输出 TOUCH PASS 并退出。
`-launcher -auto`通过正常事件分发进入全部七个入口的GUI/UI版本，检查校验结果、
手动点击和变换复位、返回后旧计时器停止，90秒上限；全部通过后退出。
场景验证有效轻点、按钮上的滑动与输入框上的滑动不误触业务动作/选区，UI 的
计数标签在后续协调后正确更新。普通按钮与滚动容器内按钮的短轻点都立即执行，
且必须观察到完成反馈实际绘制并随后消失；快速滑动不闪现按压色。按住等实际
绘制出反馈后再滑动，样式和语义按压立即取消且不误点。桌面自动输入是合成 Touch，
不是原生触屏支持。

去掉 `-auto` 后可检查原有鼠标点击、键盘激活和滚轮；触摸不应引入重复点击或
残留按压。Windows/X11 已有原生直接触摸入口，macOS 按 AppKit 能力接入直接触摸与原生手势。
普通鼠标拖动不能替代原生触摸验收。

## 移动平台

```sh
go run ./cmd/goui build -config tests/window/gui/touch/goui.toml -target android/arm64 -package apk -o /tmp/touch.apk
go run ./cmd/goui build -config tests/window/gui/touch/goui.toml -target ios/arm64 -variant simulator -package app -unsigned -o /tmp/Touch.app
```

安装后直接从功能首页选择。自动后端默认优先OpenGL ES，初始化失败时自动降级
Software；报告中的`backend`给出实际选择。显式选择后端时会核对，不把降级计为
请求的后端通过。GUI/UI、主题和功能可在应用内切换，后端和缩放按上述方式保存。
设备包另行签名后安装，模拟器结果不代表物理触屏、Pencil 或系统键盘通过。

1. 轻点滚动容器内的 Tap 或容器外的 Tap outside scroll：Count／Plain 立即增加一次，
   不等待反馈期限；两者短轻点都有短暂可见反馈。容器内按住约100ms可见 Pressed，
   容器外按下即时反馈；快速滑动不闪现按压色，按住后滑动立即取消。手指滑动
   超过容差后返回原处再抬起，不应点击；连续轻点不延迟第一次动作。
2. 从 Tap 或输入框上向上滑动：内容跟手滚动，Count、rows 和选区保持；先前
   焦点不被滑动转移。停止后再次轻点仍正常。
3. Switch 横向拖动切换；从 Switch 上纵向滑动只滚动，checked 不改变。
4. 两指分别按不同控件：各自结束；同控件第二指不覆盖第一指，也不在第一指
   释放后接管已经按住的第二指。原生多指事实可先在 mobile_dispatch 探针验证。
5. 按住按钮时由系统切换应用：路由取消，不增加 Count；恢复后旧接触不激活，
   重新轻点正常。模拟器自身可能先结束模拟接触再执行 Home，这种情况应记录
   为正常 Up，不能据此断言 Cancel 路径已经覆盖。
6. 旋转和前后台恢复后重复以上动作，检查坐标、滚动和既有 Widget 状态。
7. 连续上滑直到 Row 63，确认尾项可完整进入视口；下滑返回 Row 00。滚动只移动
   列表内容，顶部状态和普通按钮保持原位，视口仍位于建议摆放区域内。

## 报告、复位与退出

每 50 ms 原子更新 `touch.json`，包含 count、rows、down/up/cancel、scroll、checked、
selection、控件宿主局部边界、可见性、实际后端和自动模式结果。边界可用于生成
原生操作坐标，最终效果仍须断言；不把固定等待当作布局或原生窗口已就绪。
`rowCount`为列表总项数，`rows`仍表示行点击次数；`maxScroll`为最大纵向偏移。
`bounds`包含完整 ContentBox（safe-area）、退让后的页面（page）及首尾行，方便
对照旋转后的实际布局和列表首尾位置。
`pressed`／`plainPressed`表示两类按钮当前的视觉／语义反馈；`tapFeedbackPainted`、
`plainFeedbackPainted`表示成功短轻点反馈实际绘制，`feedbackPainted`表示后续按住
反馈实际绘制。自动模式必须观察到三者后才能完成；最终两按钮均不按压，三个
绘制标记均为true，count=1、plainCount=1、scroll=40、verified=true。
首页另写`launcher.json`，包含当前功能、实际后端/倍率、下次启动设置、结果和宿主
快照；操作仍通过正常输入分发。返回会保存本次场景的最终报告，重新进入后覆盖。

- 桌面：标准输出给出临时报告目录；可设置独立 TMPDIR 分隔不同进程。
- Android：包 `org.golanggui.Touch`，自身 cache/goui-touch/touch.json。
- iOS：自身 Documents/Touch/touch.json；安装后重新查询本次应用容器。

在报告目录创建 `stop` 请求正常 Quit；完成后 stopped=true。删除 stop 并重新
启动可复位；也可卸载本测试应用。只清理本次测试自己的文件和宿主，不影响其他
应用。测试不访问用户文件、剪贴板或账户；原生 IME 和触摸长按尚未覆盖。安全区域、
惯性及联合多指缩放/旋转只按本文对应场景和实际运行环境验收。


## 多指变换画布

```sh
go run ./tests/window/gui/touch -transform
go run ./tests/window/gui/touch -transform -auto -ui -painter opengl
```

画布显示带红点的不对称蓝色图形。两指可同时平移、缩放和旋转；第三指加入、
移除后结果应连续，跨半圈的旋转不能跳变。Reset 复位。原生触控板缩放和旋转
仅在系统实际交付对应手势时生效；单指触控板移动仍由原有鼠标路径处理。
该模式同样由 ContentBox 包住整个页面，状态、画布与 Reset 共用系统建议区域。
`-ui` 与 GUI 使用同一场景、同一控制器契约；视觉效果必须与报告值相符。

`-auto` 使用 PointerFrameEvent 经正常分发：两指按下，从水平 80 DIP 间距变为
垂直 160 DIP，断言只 Begin 一次、Scale=2、Rotation=π/2、End 一次；等待最终
绘制帧后输出 TRANSFORM PASS。报告 `transform.json` 包含后端、画布边界、来源、
手指数量及生命周期计数。30 秒超时，未就绪不会无限等待。

Windows 交互桌面可追加 `-native`，改由 InitializeTouchInjection/InjectTouchInput
发送真实系统消息；它不同于物理屏幕验收。不要在无交互桌面的服务会话运行此
场景。Linux 需要提供直接触摸能力的 X server/设备；XTest 鼠标输入不能验证 XI2
触摸。macOS 的旧系统触控板与 macOS 27 的直接触摸分别记录验收，不互相替代。

## 平滑滚轮与触摸惯性

`go run ./tests/window/gui/touch -motion -painter opengl`（可加 `-ui`）通过正常
DispatchEvent输入验证滚轮中间帧、触摸释放后继续滚动、再次轻点停止而不激活行。
成功输出 `MOTION PASS` 并退出；等待有效布局／焦点／位置，20秒超时非零退出。
普通自动场景仍使用未知时间，保留“没有足够采样则不产生惯性”的原有竞争断言。

Windows追加 `-native -painter direct2d`，以系统Touch Injection取得真实采样时间，
不将处理时间写成原生时间；注入Up沿用上一Update坐标。其他平台不伪造原生注入。
此场景通过不等于物理设备手感验收。手工还应检查停住再松手、边界、惯性中继续
拖动、禁用／隐藏与内容替换。键鼠应继续可用，系统触控板momentum不受本地
TouchInertia开关影响。滚轮平滑用例明确设置40 DIP步长，避免系统字体差异改变目标。
