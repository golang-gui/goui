# 原生设置验收

桌面：`go run ./tests/window/platform/settings`，不创建可见窗口；校验语言、合成、
明暗、主题色、字体和字号，单项明确不支持时列出不适用，其他错误失败。

移动：Android API29+ ARM64、iOS15+ ARM64，模拟器或设备。通过正式移动构建：

```sh
go run ./cmd/goui build -config tests/window/platform/settings/goui.toml -target android/arm64 -package apk -o /tmp/native-settings.apk
go run ./cmd/goui build -config tests/window/platform/settings/goui.toml -target ios/arm64 -variant simulator -package app -unsigned -o /tmp/NativeSettings.app
```

初始显示语言、外观、字体/字号、查询次数，并使用查询到的字体绘制。首次原生查询先于 Window 交付，后续每250ms在UI线程
查询并更新可见文本及沙箱 `settings.json`。此频率仅用于原生验证，不改变GUI两秒轮询。

1. 在专用测试设备/模拟器中切换系统亮色→暗色→亮色；每次等待显示值吻合实际设置。
   Android APK 固定使用亮色原生主题，仍应报告系统夜间模式。
2. 调整有序语言偏好，首项应为对应 BCP 47。Android API33+ 分别设置应用语言
   `fr-CA,de-DE`、`de-DE,fr-CA`，再清空应用覆盖；应依次返回 fr-CA、de-DE、系统首项。
   API29–32 只检查系统语言。iOS 检查 OS 应用语言偏好，不能拿 GOUI 的 mlang 替代。
3. 进入后台并改变外观，再回前台；值应恢复更新。旋转、配置重建后继续查询无崩溃。
   Android 启用 CheckJNI，检查日志无无效引用、未处理异常或线程调用错误。
4. 往返调整系统文字大小。Android 检查当前原生主题普通文本字号，数值为
   `原生 TextView px / density * 72/96`；不得重复乘文字缩放。iOS Dynamic Type
   默认 Large 的正文为17pt，Extra Extra Large 为21pt，恢复后回到17pt。实际支持
   范围按运行系统核实；不是把所有设备的默认值都断言为17。
5. 在本应用沙箱创建 `stop`，应释放原生服务后退出并生成 `completed`，内容 PASS。
   销毁后的语言/外观/字体/字号查询必须报告不可用。Android 文件在 cache；iOS 在 Documents。

无原生触摸/IME 验收。iOS 系统外观独立于 Window override 的探针结论见
[移动 Settings 设计](../../../../doc/DesignMobileSettings.md)，不能以应用主题切换冒充系统切换。
副作用仅测试应用沙箱及操作者主动改变的测试设备设置；结束恢复系统设置、清理沙箱或
卸载测试应用。重启前移除 stop；初值不符、字段错误或生命周期断言失败为非零退出。
