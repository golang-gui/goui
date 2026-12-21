# 移动端系统设置

状态：Android/iOS 的 Language、ColorScheme、FontFamily、FontSize 已实现。沿用 Settings 三层入口，
不增加 Settings 公共接口；移动 GUI 仍为实验性接入，不将此功能视为完整移动支持。

## 范围与来源

| 字段 | Android API29–32 | Android API33+ | iOS15+ |
| --- | --- | --- | --- |
| Language | Resources.getSystem().configuration.locales 首项 | LocaleManager.applicationLocales 非空时取首项，否则 systemLocales 首项 | NSLocale.preferredLanguages 首项 |
| ColorScheme | 系统 Resources.configuration.uiMode 的 NIGHT 位 | 同左 | 当前宿主 UIWindow 所关联 UIScreen 的 traitCollection.userInterfaceStyle；Scene 尚未创建时使用启动主屏幕 |
| Composited | 保留 true | 保留 true | 保留 true |
| FontFamily | 当前 Activity Context 的 textViewStyle/textAppearance 普通文本默认字体族 | 同左 | UIFont.preferredFontForTextStyle:UIFontTextStyleBody 的 familyName |
| FontSize | 同一普通文本样式解析后的实际字号，换算为 GOUI Typography 使用的 pt | 同左 | 同一推荐正文字体的 pointSize |
| AccentColor | 未接入，报告不支持 | 同左 | 同左 |

Language 返回 BCP 47，不按 GOUI 支持语言过滤。操作系统管理的应用语言偏好属于
系统设置；应用通过 mlang 选择的语言属于应用状态。查询不调用 mlang.SetLanguage，
也不替应用决定是否跟随。语言设置可能使系统重启应用，只保证新进程按当前偏好初始化。
不在本批增加应用语言列表、系统语言选择器的打包配置或 AppCompat 语言兼容层。

ColorScheme 表示系统外观偏好，不从 GOUI 样式表反推，不从 Android manifest 的
固定亮色主题、主题颜色或 UiModeManager 的 AUTO 设置推断。iOS 不使用应用控制的
Window/View 有效 traits，防止应用强制亮色后把系统暗色读成亮色。系统无法提供明确
Light/Dark 时返回查询错误，不擅自补 Light；GUI 使用已有逐字段 fallback。

## 普通文本字体与字号

Settings 报告原生运行环境的普通文本默认值。原生 Context/主题参与默认值解析属于
平台事实；GOUI Basic/Modern 和应用样式如何采用或覆盖这些值仍属于上层策略。
不要求所有原生控件字号一致，不新增 Body/Headline 等公开角色或逐控件查询。

- Android 使用当前 Activity 的 Context，不自行创建 DeviceDefault 主题，也不借用
  Application Context 替换实际 UI 宿主。按 TextView 规则先解析 textAppearance，再用
  textViewStyle 的直接属性覆盖。fontFamily 为原生逻辑族名；typeface 枚举映射为
  sans-serif/serif/monospace。两者未指定时，采用原生 TextView 的默认 sans-serif，
  不声称该名字是实际每个字形的字体文件名。字体资源文件不能用族名表达时，仅
  FontFamily 返回 ErrSettingUnsupported，FontSize 仍独立可用。
- 字号使用 TypedArray.getDimensionPixelSize，与原生 TextView 的解析和像素取整
  一致；SP 转换及支持系统上的非线性文字缩放交给 Android。随后以当前 Context 的
  DisplayMetrics.density 将 px 转回 DIP，再乘 72/96 转成 Android Typography 使用的
  pt；不再次乘 fontScale，不使用固定 14sp/16sp 作为平台兜底。例：density=1、
  原生普通文本 14px 对应 10.5pt；这不是把系统默认字号改为 10.5sp。
- iOS 每次查询 UIFont 的推荐普通正文字体，复制 familyName/pointSize。它反映当前
  preferred content size category；不把 17 写成固定默认值，不使用屏幕 scale 放大
  字号。CoreText 接收原生 point 字号，沿用现有排版单位契约。
- 首次服务初始化、Activity/宿主更换及恢复后均查询当前对象，不保留上次字体结果。
  原生设置改变后复用既有两秒快照检查、单一 Changed 和 UI 自动重建。应用显式字号
  不自动额外缩放；采用 Settings 字号的样式自然跟随系统，固定样式保持其明确值。
- 查询失败返回错误，GUI 逐字段兜底。字体查询不可用不影响语言/明暗/合成等其他字段。

## 绑定、所有权与生命周期

- Foundation 拥有 NSArray 绑定，由 AppKit/UIKit 共用；偏好数组和字符串都是借用
  对象，在当前 autorelease pool 内复制到 Go 字符串，不跨查询持有。
- Android SDK 按原生包组织 Resources/Configuration、LocaleList/Locale、Context 与
  LocaleManager，字体资源查询复用 Context/Resources 并增加 TypedArray/DisplayMetrics。
  JNI 字段按原生 jint/jfloat 读取。可选 Settings
  绑定独立初始化；API33 的类只在对应版本加载，不影响基础启动、文字服务或 Composited。
- JNI 查询建立 local frame，异常先消费后继续；不保存 JNIEnv 或 Activity。API33+
  需要的 Application Context 以 global ref 由 Platform 的 Settings 实例持有，Platform
  最终销毁时释放；Activity 重建不延长旧 Activity 的寿命。SDK 类引用仍归进程持有。
  字体查询的 TypedArray 在每次查询后 recycle，DisplayMetrics/资源/字符串留在当前
  local frame；字体资源绑定独立于排版器初始化。UIFont 与导出文本样式常量为借用引用，
  字体不跨查询持有，Go 字符串为复制值。
- iOS 每次从当前已拥有的宿主取 Screen，启动阶段才回退 mainScreen；不长期缓存
  Scene、Screen 或 traits。当前只支持既有单宿主模型，不承诺多屏幕独立的应用级偏好。
- 所有查询、原生对象访问与释放发生在真实 UI 线程。平台销毁后 Language/ColorScheme/字体
  报不可用；不增加后台 watcher、设置事件、逐字段信号或第二条 GUI 更新路径。

GUI 在 Application.activate 初始化原生服务后取得首份快照，再开始 UI 构建；
每两秒在 UI 线程检查完整快照，整体替换后仅发一次 Changed。UI 使用既有自动重建。
后台和恢复沿用当前宿主与调度契约，恢复后下一次有效检查反映新值，不承诺恢复首帧
已更新；应用固定语言/主题和已有输入状态由应用继续持有，Settings 不覆盖。

## 参考依据与取舍

核对于 2026-12-01。以下文档说明公共契约，源码用于核对来源范围；GOUI 原生实测
和交付范围随对应变更记录，不将源码类比写成已验收事实。

- Android [LocaleManager](https://developer.android.com/reference/android/app/LocaleManager)
  从 API33 提供应用语言和系统语言；
  [Resources.getSystem](https://developer.android.com/reference/android/content/res/Resources#getSystem())
  为系统资源，区别于应用主题；
  [Configuration](https://developer.android.com/reference/android/content/res/Configuration)
  定义 locales 与 uiMode/NIGHT 掩码。AOSP Android12/13 的 ResourcesManager 更新流程
  会调用 Resources.updateSystemConfiguration；运行时刷新仍须在实际 ART 流程核实。
- Apple [NSLocale.preferredLanguages](https://developer.apple.com/documentation/foundation/nslocale/preferredlanguages)
  提供有序语言偏好；
  [UITraitCollection.userInterfaceStyle](https://developer.apple.com/documentation/uikit/uitraitcollection/userinterfacestyle)
  描述外观环境。[UIScreen](https://developer.apple.com/documentation/uikit/uiscreen)
  建议从上下文获取屏幕，mainScreen 仅用于当前宿主尚未建立的兼容启动路径。
- Flutter [3.38.0 iOS](https://github.com/flutter/flutter/blob/3.38.0/engine/src/flutter/shell/platform/darwin/ios/framework/Source/FlutterViewController.mm)
  读取 controller traits；Android 同版本 FlutterView 读取 View 的 Resources 配置。
  Qt [6.8.3 iOS](https://github.com/qt/qtbase/blob/v6.8.3/src/plugins/platforms/ios/qiostheme.mm)
  优先窗口 traits，缺省回退 Screen。GOUI 采用原生类型化查询和集中适配的方向，
  未照搬其查询上下文：本契约要求系统偏好与应用外观覆盖相互独立。
- Qt [6.8.3 Android ExtractStyle](https://github.com/qt/qtbase/blob/v6.8.3/src/android/jar/src/org/qtproject/qt/android/ExtractStyle.java#L1142)
  使用 Context 原生主题提取普通文本/输入框默认属性；GOUI 只采用普通文本基准，不
  提取整套原生外观。Android [TextView 15.0.0_r1](https://github.com/aosp-mirror/platform_frameworks_base/blob/android-15.0.0_r1/core/java/android/widget/TextView.java)
  先读取 textAppearance 再覆盖直接属性，使用 getDimensionPixelSize；
  [TypedArray](https://developer.android.com/reference/android/content/res/TypedArray) 与
  [Context](https://developer.android.com/reference/android/content/Context) 定义这些公开查询。
- Qt [6.8.3 CoreText](https://github.com/qt/qtbase/blob/v6.8.3/src/gui/text/coretext/qcoretextfontdatabase.mm#L865)
  将普通字体映射至 iOS 推荐 Body。Apple 的
  [preferredFontForTextStyle](https://developer.apple.com/documentation/uikit/uifont/preferredfont(forTextStyle:))
  提供原生推荐字体。[Flutter 3.38 Cupertino](https://github.com/flutter/flutter/blob/3.38.0/packages/flutter/lib/src/cupertino/text_theme.dart#L19)
  的固定 17 基准、[Avalonia 11.3 Fluent](https://github.com/AvaloniaUI/Avalonia/blob/11.3.0/src/Avalonia.Themes.Fluent/Accents/BaseResources.xaml#L6)
  的主题字号属于框架策略，未作为 GOUI 平台取值来源。

## 验收要求

- 原生层先验证首值、明暗往返、语言顺序/BCP 47、应用语言偏好、可排版的字体及正且
  有限的字号；检查系统文字大小往返、Android density 换算与 iOS Dynamic Type；
  iOS 额外检查系统暗色+Window 强制亮色。不能只比较两份同源实现。
- Android 至少覆盖 API33 前后路径和 CheckJNI；检查配置变化、Activity 重建、后台
  恢复及平台释放后的不可用结果。iOS 覆盖当前可用系统与 Scene 前启动查询。
- GUI/UI 可见显示系统值与应用选择，检查 Changed/重建、输入/控件身份保留、固定
  应用语言/主题不被改写、退出清理及停止后不再更新。
- 全仓测试、相关 race 和正式 APK/Simulator App/device 构建分别记录；模拟器不是
  真机，合成输入不是原生触摸或 IME，未执行的最低系统/真机流程保留缺口。

## 设备设置待验收

- [ ] 验证系统语言与明暗切换、Android API 30–32、API 34+ 非线性字号缩放、自定义字体资源主题，以及 iOS 最低运行时与真机。API 29 夜间模式锁定的环境未通过暗色验收。无法用族名表达的字体资源继续报告不支持。
