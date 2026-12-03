# 移动平台原生 UI 主线程验收

本例仅依赖 platform，不使用 gui/ui、DevServer、测试 probe 或自行编译的原生宿主。
由 Go 启动 goroutine 准备 Platform/EventLoop，登记 WindowSource；系统 UI 主线程
交付宿主后才创建资源。
窗口、排版、绘制、后台观察与最终清理均独立检查原生线程身份。

## 环境与构建

Android API29+ ARM64，或 iOS ARM64 Simulator/device。使用 cmd/goui 支持的 Go
版本及内置基座。运行前记录系统版本、设备/模拟器、实际后端和 scale。

在仓库根运行，输出目录应为新的仓库外目录：

```sh
go run ./cmd/goui build -config tests/window/platform/mobile_dispatch/goui.toml -target android/arm64 -package apk -o /tmp/mobile-dispatch.apk
go run ./cmd/goui build -config tests/window/platform/mobile_dispatch/goui.toml -target ios/arm64 -variant simulator -package app -unsigned -o /tmp/MobileDispatch.app
```

默认不指定绘制后端，检查平台是否优先选择OpenGL ES；报告的`painter`为空，
`backend`为实际名称。显式Software版本传入`-ldflags '-X main.painterName=software'`，
显式GLES版本传入`-ldflags '-X main.painterName=opengl'`，分别使用新的输出路径。
本例保留已有GOUI_PLAT_PAINTER环境选择；默认选择验收须保证它为空。
目标须实际提供 GLES3。模拟器若只开放 ES2，应在其支持的前提下用启动参数
`-feature GLESDynamicVersion` 启用更高版本；不能把创建失败当成验收通过。
iPhone device 使用 `-variant device -package ipa -unsigned` 输出可重签 IPA；
未签名包不能直接安装到物理设备，不把 Simulator 通过当成真机通过。

Android APK 使用工具的开发签名，本例配置启用 debuggable 以便 run-as 读取自己的
沙箱报告；不要将此测试设置照搬到发布配置。安装后启动 `org.golanggui.MobileDispatch`。
iOS Simulator 使用 `simctl install/launch` 安装、启动。设备安装按开发者自己的
证书与 profile 签名；例程不读取签名凭据，不改变系统安全设置。

## 初始状态与操作

1. 启动显示多语言文字、绿色块、蓝色图片。默认在支持GLES3的目标上报告OpenGL；
   显式Software/GLES必须符合请求。所有模式验证未知名称返回不支持，iOS默认在目标
   未就绪时报告暂不可用。初始化、每次事件和计时投递都检查原生主线程，错误即panic。
2. 检查 `dispatch.json`：`mainThread=true`，uiThread 不等于 startupThread，
   deliveries=1，focused=true，frames 与 posts 继续增长；首帧后的显式 GC 完成后
   gc=true，nonce 在同一次进程内不变。
3. 横竖屏往返至少四次：尺寸、绘制目标代次更新，图形继续显示，排版宽度适应新尺寸。
   不得死锁、崩溃、黑屏；Android 的 native redraw 必须在原生回调返回前完成。
4. 进入后台，等 visible=false 后相隔至少一秒读取两次报告：posts 可以增长，frames
   不应增长。恢复时 visible=true、frames 恢复，nonce 不变。重复两次。
5. Android 另覆盖 Activity 重建：旋转/系统重建后同一进程的主循环投递继续，不能因
   描述符随旧 Activity 销毁而丢失唤醒，deliveries 始终为 1。进程被系统杀死后的
   新 nonce 属于冷启动。
6. 在报告目录创建空文件 `stop`：本例在 UI 回调释放图像、Painter、排版和窗口后
   请求 Quit。`completed.json` 必须出现，callbackReturned=true，nonce 与最后报告
   相同；dispatch.json 的 stopped=true。销毁窗口后创建 Painter 必须返回暂不可用。
   Run 不得在停止回调返回前结束。

Android 报告在应用 cache 目录，可通过以下方式读取或请求停止：

```sh
adb shell run-as org.golanggui.MobileDispatch cat cache/dispatch.json
adb shell run-as org.golanggui.MobileDispatch touch cache/stop
adb shell run-as org.golanggui.MobileDispatch cat cache/completed.json
```

iOS 报告在应用数据容器 `Documents/MobileDispatch/`；先用
`xcrun simctl get_app_container <udid> org.golanggui.MobileDispatch data` 获得实际容器。
仅在本轮专用 Simulator/设备中操作，不修改其他应用容器。

## 差异、副作用、复位与退出

本例经 Platform 的可选 WindowSource 交付系统宿主，不通过 NewWindow/Show
创建和显示窗口。
登记后 NewWindow 必须返回不支持；交付回调中更换工厂不能重放已有 Window 或
替换现有事件处理函数。旋转及前后台恢复只更新目标，deliveries 始终为 1。
这不代表已实现 gui.Surface/Activate。Quit 停止 Go
应用调度，不能解释为命令系统退出 Activity/Scene；停止后可以仍看到原生空宿主。
触摸、IME、Popup、多 Scene、安全区域及 GPU 真正丢失后的资源重建不在通过范围。

周期请求绘制仅为观察线程和生命周期的测试负载，不作为性能或原生 vsync 指标。
仅写自身沙箱的 dispatch/completed/stop 文件，不读取用户文件、网络或剪贴板。
检查 native 日志不能有 JNI/FFI/线程违规。截图只能辅助，不能替代 JSON 中的断言。

复位：仅清理本例三个文件后重启，或卸载重装本例。退出：Android force-stop、
iOS Simulator terminate，真机按系统方式退出。验证后停止本轮创建的模拟器和私有
ADB server；保持用户已有模拟器、设备与系统配置不变。

## 原生触摸

在上述程序前台，直接触摸内容区域：按下时出现红色标记，移动时标记跟手，抬起后消失。
不产生鼠标 hover、左键或滚轮事件。触点不依赖 Software/GLES 目标是否刚重建。

1. 连续轻点并拖动：报告 touchDown/touchMove/touchUp 增长；touchActive 回到 0。
   touchTrace 中同次接触 ID 稳定，后续接触使用新 ID，坐标为内容局部 DIP。
2. 两指同时移动、交替抬起：touchPeak 至少为 2；每个 ID 独立结束，不能按数组
   index 跳换身份。平台取消以 PointerCancel 结束，不伪造 Up。
3. 按住时进入后台或原生取消：红色标记清空，恢复后不复活旧接触；再次触摸正常。
4. 旋转/后台恢复后重试轻点与拖动；target 代次变化自身不等于输入取消。
5. 平台、API、模拟器/物理设备和实际多指注入分别记录。桌面鼠标操作模拟器可验证
   单指原生入口，不能算作物理多点触控验收。检查仍由正常 UIKit/AInputQueue 交付，
   不以直接调用 GOUI 事件处理函数代替。

程序逐事件断言非零 ID、Touch 来源、Button=None/Buttons=0、Down/结束配对，
违规立即 panic。touchTrace 仅保留末尾 40 条，计数与峰值覆盖整次运行。

## 默认后端降级

在不支持GLES3的目标或GPU初始化失败注入副本中，保持`painterName`为空，额外传入
`-ldflags '-X main.expectedPainter=Software'`。将本例预期后端固定为Software，不改变平台
选择逻辑；必须检查`backend=Software`、绿色块和蓝色图片实际可见、前后台恢复和
最终清理。失败注入至少包含原生Context创建后且已准备绘制目标的阶段，以覆盖
iOS GPU层遮挡软件内容和Android缓冲格式被EGL改变的情况。
显式`painterName=opengl`在相同故障下必须报错。

截图须等系统启动/旋转过渡完成，按已知设备方向归一，再依据报告的物理尺寸与DIP
尺寸换算。绿色块位于DIP `(16,150)..(116,210)`，蓝色图片位于
`(136,150)..(196,210)`；避开系统遮挡后的内部采样应分别为不透明RGB
`(32,144,96)`和`(48,128,224)`。不能按颜色寻找坐标，或将过渡动画中的缩放位移
当作Painter坐标。纯色内部不含抗锯齿；如有颜色管理差异，须说明采样空间和依据。
