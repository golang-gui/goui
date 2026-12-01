# UI Settings 验收

环境：桌面 Linux/X11、Windows、macOS，或实验性 Android/iOS Surface。默认 Software，
可通过 `-ldflags '-X main.painterName=opengl'` 选择 OpenGL/GLES；记录实际系统和倍率。
桌面启动：`go run ./tests/window/ui/settings`。移动构建使用本目录 goui.toml，例如：

```sh
go run ./cmd/goui build -config tests/window/ui/settings/goui.toml -target android/arm64 -package apk -o /tmp/ui-settings.apk
go run ./cmd/goui build -config tests/window/ui/settings/goui.toml -target ios/arm64 -variant simulator -package app -unsigned -o /tmp/UISettings.app
```

初始：显示系统语言/明暗/普通文本字体与字号、固定为 fr 的应用语言、输入框和 Quit。默认主题跟随系统；
以 `-ldflags '-X main.fixedTheme=true'` 构建固定亮色版本。程序在布局和焦点就绪后经
Surface.CommitText 提交一次 ` edited`，输入变为 `kept edited`；这不是原生触摸/IME。

1. 首帧值与原生环境一致。Android 字号包含原生主题与系统文字大小，iOS 为推荐正文。
   系统文字大小往返后自动重建，标签数值和跟随样式更新，输入 State/控件身份保留；
   固定亮色版本只更新标签，样式字号保持固定。系统亮暗往返后，
   等待既有两秒轮询，标签和跟随主题更新；固定亮色版本只更新标签，保持亮色外观。
2. 调整系统/OS应用语言偏好，标签反映首项；`App language: fr` 始终不变。
   系统可能重启应用，此时重新验证首值，不要求跨进程保留未保存输入。
3. 同进程配置变化、旋转、后台恢复后，输入仍为 `kept edited`，控件身份不变；
   程序对此断言，错误立即 panic。Builds 随系统变化自动增加，无用户 RequestUpdate，输入 State 和相同ID控件保留。
4. 桌面点击 Quit 或关闭窗口。移动尚未提供原生触摸，向沙箱写入 stop 请求正常退出。
   Android 报告在 cache，iOS 在 Documents，桌面在启动时输出的私有临时目录。settings.json 是当前快照；
   completed.json 应有 shutdowns=1、destroyed=true。退出后不应再更新报告。

仅测试应用窗口、样式、语言及沙箱有副作用；操作者只在专用环境修改系统设置。
移除 stop/报告或重新安装以复位；移动后台与系统重启不等同于应用正常 Quit。
UI更新是声明式重建，GUI是Changed回调；两者均复用生产Settings机制，无独立平台监听。
