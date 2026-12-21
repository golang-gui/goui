# 触摸输入与 GUI 手势

基础直接触摸、组合变换与文本编辑器触摸选区已实现。Android/iOS、Windows
和 X11 接入原生触点；AppKit 接入直接触摸识别器和原生缩放/旋转。桌面支持
取决于系统、服务器和设备实际能力，不将声明式重建、鼠标模拟或目标编译视作
原生触摸验收。原生采样时间与直接触摸惯性已接入，详见[滚动设计](DesignScrolling.md#12-d直接触摸惯性)；
各平台历史实测范围随对应变更记录，笔和原生 IME 仍另行推进。

关联：[手势竞争](DesignGesture.md)、[输入回调](DesignInputCallbacks.md)、
[呈现宿主](DesignPresentationHosts.md)、[移动平台复核](PlanMobileAPI.md)、
[IME](DesignIME.md)。待补的设备验收见 [实体触屏](#实体触屏待验收)，历史验证随对应变更记录。

触摸友好控件构造入口的候选方向另见 [讨论记录](DesignTouchWidgets.md)，
尚未决定新增包、预设值或移动可用性承诺；它不改变本文已实现的输入契约。

## 1. 分层与事件

platform 只解码输入事实；gui 负责路由、竞争、按压、点击、滚动和焦点；ui
协调同一组 Widget 和信号，不增加移动专属点击系统。原生及模拟事件都进入
Window/Surface.DispatchEvent，不绕过控制器执行语义动作。

```go
type PointerType uint8

const (
    PointerTypeMouse PointerType = iota
    PointerTypeTouch
)

type PointerID uint64

type PointerEvent struct {
    Timestamp   time.Duration
    PointerType PointerType
    ID          PointerID
    EventType   EventType
    Position    geometry.Point
    Button      PointerButton
    Buttons     PointerButtons
    Modifiers   Modifiers
}
```

- PointerType 零值为 Mouse，既有归并鼠标使用 ID 0。Touch ID 非零，从 Down
  到 Up/Cancel 稳定；后端映射原生身份，公开 ID 不表示数组 index、设备或某根手指。
  内部移动接触追踪器在自身生命周期不重用公开 ID。
- PointerCancel 追加到事件枚举；取消不伪造 Up。Touch 的 Button=None、Buttons=0，
  主操作由 GUI 解释。平台不伪造左键、hover、点击或 Wheel。
- Position 为宿主局部 DIP；EventContext 和类型化回调的位置为控件局部 DIP。
  ClickInfo、DragInfo、MotionInfo 带 PointerType/ID；gui 提供对应类型别名。
- 触摸板沿系统实际交付的鼠标、滚轮或手势接入，不因为手指操作就归为直接触摸。
  不把尚未接入的 Pencil、笔或未知来源伪装成手指。
- 原生输入到达后立即处理。绘制失效由既有 RequestPaint/帧调度合并，不节流输入、
  不等待绘制帧，也不为可能发生的双击延迟第一次点击。

Timestamp已由速度／惯性专题接入：原生采样时间、零表示未知，只在同一输入流内
比较差值，不能混用墙上时间、帧时间和GUI到达时间。基础轻点和阈值拖动不依赖它。
本次不改变既有 Click.Count 的即时计数目标，不引入公共 ClickSequence。

## 2. 路由与手势归属

鼠标保持既有单序列及 hover/cursor 状态。触摸按需创建逐 ID 路由，与鼠标
互不覆盖；逻辑焦点和键盘状态仍属于宿主。

Touch Down 命中一次并保留初始 Widget 路径。Move/Up/Cancel 不重新选择手指
下方的新控件。局部坐标使用当前有效布局，不冻结 Down 时的控件位置。
即使没有手势控制器加入，也保留原始 EventController 的连续路由。

初始路由与竞争成员是两种状态：原始观察者可以继续看到输入；手势控制器
只有加入并获得相应接触资格后才能修改自身状态。StopPropagation 只影响当前
事件传播，不代替认领/拒绝；既有参与者仍按协议获得后续输入。

- 未有获胜者时，初始目标失效则取消，不把按住的手指交给新目标。
- 有获胜祖先时，初始后代被移除则剪除获胜者下方的旧路由分支，祖先继续；
  相同 Widget 地址重新绑定也不能恢复被剪除的路由。
  因而 ListView/TreeView/TableView 的虚拟行回收不会结束已获胜的父级滑动。
- 获胜者自身移除、隐藏、禁用或脱离原路径则取消，不提升其他成员或转移归属。
- 回收行的新数据、新控件和重新挂载的控制器不继承旧触点。
- 结束后迟到的 Move/Up 不再命中；重复 Down 不覆盖活动触点。

## 3. 竞争、取消与重入

复用 GestureController、JoinGesture、Claim、Reject 和既有 accepted/canceled
回调，不公开 Arena、手势依赖图或新的 Group。Join 仅限当前 Down；Claim
在当前事件所有参与者处理后同步裁决：深层 Widget 优先，同 Widget 按注册顺序。

Click、Drag 等单接触控制器实例同时只处理一条接触：

- 两根手指可分别操作不同按钮；同一控制器忙时忽略第二触点。
- 鼠标与触摸同时使用同一控制器也隔离，空闲鼠标 Move/Up 不能污染触摸状态。
- 当前接触结束后不接管已经按住的另一触点，必须等待新的 Down。
- 普通 EventController 可以按 ID 观察多个触点；不因此承诺联合缩放/旋转仲裁。

区分以下终止：

| 情况 | 结果 |
| --- | --- |
| 原生取消 | PointerCancel 结束对应接触 |
| 控制器输掉竞争 | 仅 GestureCanceled，触点可继续驱动获胜者 |
| GUI 生命周期/模态终止路由 | 取消手势，向存活的原始观察者交付该 ID 的逻辑 PointerCancel |
| 原始观察者被移除 | 在重置/解绑前结束其观察，不全量 Reset 其他有效触点 |
| 正常 Up | 已观察 Down 的存活原始控制器获得终止通知，即使 Up 的普通传播被停止 |

逻辑 Cancel 是 GUI 对既有路由的撤销，不冒充正常抬起或业务动作。已销毁对象
不再回调；取消与正常结束互斥、至多一次。取消先解除所属记录，再按稳定快照
通知，每次外部回调后检查宿主、序列和代次，不清理回调中新建的接触。

## 4. 点击、焦点与文字

默认主操作接受鼠标左键及 Touch；显式右键控制器不接受 Touch。触摸 Down
立即通知真实 Pressed，视觉 PressedChanged 与点击资格分离：完整分发及裁决后，
无竞争立即显示，有其他有效候选时从 Down 起最多等待 100ms。快速滑动不出现反馈；
停顿后滑动立即取消已显示的反馈；短轻点仍在有效 Up 与竞争成功后立即产生 Clicked。
成功轻点同时开始或保留视觉反馈，补足总计 64ms 的最短显示时间；视觉反馈可在
输入和手势结束后继续存在，取消立即清除。它不延迟业务点击，不伪造输入通知。完整规则见
[手势反馈契约](DesignGesture.md#9-触摸竞争期间的按压反馈)。

GUI 触摸移动容差为 8 DIP；按宿主坐标计算，超过后返回起点也不恢复点击资格。
最终 Up 再核对移动距离和当前可见命中包含关系，包括祖先视口裁剪；只决定
原目标是否可点击，不重定向事件。Cancel 不产生 Released/Clicked，拖动取消
也不产生正常 End。

Click.Count 在 Down 时确定，同次 Released/Clicked 沿用；不同接触 ID 不阻止
连续轻点计数，鼠标与触摸则不混算。已有鼠标时间/距离规则保持，首轮不增加
平台全局点击设置查询。

鼠标保留按下聚焦。触摸确认轻点后由相应交互控制器调用通用焦点步骤，在业务
动作前聚焦；原始自定义控制器仍可自行选择焦点行为。逻辑 Widget 聚焦不再
转发为原生 FocusEvent，避免提交焦点时误触发宿主失活取消。

TextInput/TextView 和可选择 Label 的触摸 Down 不认领鼠标拖选；轻点确认后才
聚焦/定位，滑动不改变光标或选区。已聚焦编辑器同样遵守。文字连续轻点复用
既有边界。TextInput 与 TextView 另外支持[长按选词和选择手柄](DesignTextEditing.md#触摸选区与编辑工具栏)。
可选择 Label 保持原有行为。放大镜和原生软件键盘另行设计。

## 5. 滚动与控件

ScrollView 内部触摸控制器复用已有范围、偏移、布局和 BindScroll，不公开平行
Pan 容器。超过 8 DIP 后按允许轴和位移方向申请；接受时立即处理当前位移，
不能漏掉阈值跨越的一段。双轴范围可二维跟手，单轴范围按相应方向识别。

嵌套同向内层存在范围时优先；内层无该方向范围则父层可识别。即使内层到边界
也保持既有范围归属，获胜后不接力、不反复转移；与当前 Wheel 归属一致。
首轮仅处理直接跟手；后续已增加默认开启的TouchInertia，Up结束原手势后独立减速，
再次轻点只停止惯性，继续移动可拖动。回弹、刷新和通用Physics API仍不在范围内。

| 控件 | 基础策略 |
| --- | --- |
| Button/CheckButton/ListRow/树行/表格行 | 等待有效轻点，滑动可被父滚动认领 |
| TextInput/TextView/可选择 Label | 触摸轻点定位，鼠标继续立即拖选 |
| Switch | 水平手指拖动操作开关，纵向让父滚动识别 |
| ScrollBar/SplitView/表格列调整 | 明确拖动区域使用既有直接 Drag，保留阈值语义 |
| TabBar | 手指在实际标签上水平滚动溢出的标签带；空白区域保持被动 |
| TabBar 重排/原生 DnD/窗口移动 | 首轮不由普通触摸滑动自动启动，原有鼠标路径保留 |
| Dialog 遮罩 | 有效轻点关闭，滑动不误关闭 |

通用 Drag 默认及显式阈值 0 继续立即认领，不偷偷变成延迟拖动。触摸不隐式扩大
布局外命中范围，操作区尺寸由控件/应用显式配置。触摸 Pressed 不伪造 Hover；
Snapshot 继续使用现有焦点、按压、选区、边界、动作及滚动信息。

## 6. 平台入口与资源

Android SurfaceView 触摸回调和 UIKit 回调都归属原生 UI 主线程。先提取原生消息中的
普通 Go 值，再同步进入现有调度；不额外建立 GUI goroutine、事件总线或同步桥。
同一原生消息的变化集合通过 PointerFrameEvent 交付；单点原生协议仍逐事件交付。
框架不跨消息等待或合并采样。详见第 9 节。

### Android

- 使用原生 device ID 与 pointer ID 联合建映射，action index 只定位本次变化项。Down/PointerDown
  建立新接触，Move 交付活动条目，Up/PointerUp 只结束对应接触；Cancel 撤销对应原生流的全部条目。
- 识别 API33 的个别接触取消标记，不将被取消的 PointerUp 当作正常 Up；终止
  事件允许清理先前手指接触，即使原生 tool 分类已经变化。
- 取内容坐标并按 density 换算 DIP；设置 GOUI_PLAT_SCALE 时采用覆盖后的客户区
  比例，与布局和 SafeArea 一致，不添加经验状态栏偏移。
- GOUIView.onTouchEvent 只转发触摸屏的 MotionEvent。JNI 在回调期间复制当前样本，
  不保留事件对象。API 34 起使用 getEventTimeNanos，较早系统的毫秒时间转换为纳秒。
  适配层接收手指序列后返回 true，其他输入保留 View 默认处理。
- 绘制表面撤销、失活/停止、逻辑宿主关闭或隐藏取消活动接触。回调核对 Activity
  实例 token，旧消息不进入新输入流。

### iOS

- 内容 UIView 子类接入四种 touches 回调，开启 multipleTouchEnabled。
- UITouch 身份映射不透明 ID，仅提取变化集合；不从 NSSet 顺序推导手势优先级。
- locationInView 为内容局部 points，默认直接作为 DIP；设置 GOUI_PLAT_SCALE 时
  按 backing scale / 覆盖比例换算到客户区 DIP，避免布局与命中使用不同单位。
- 原生取消、Scene 失活/后台/断开、隐藏或逻辑宿主关闭结束活动接触；交付期间
  复核 View/宿主和输入代次，不保留借用的 UIKit 对象到回调之后。

平台绘制目标的 generation 变化不等于输入流取消。GUI 不因 SurfaceEvent 的
绘制目标撤销而取消触摸；真实输入取消、可见性和宿主交互状态仍各自处理。

## 7. 验证与后续切片

逻辑回归归入既有 input_controller/event、scroll_view/list_view、文字和控件
测试主题；共享层不创建具体原生文字后端。ui 回归检查按压跨回调更新保留、
控件替换后不执行旧动作。

原生事实探针扩展 `tests/window/platform/mobile_dispatch`；GUI/UI 操作入口为
`tests/window/gui/touch`，包含实际控件、可见反馈及可断言报告。桌面自动场景
注入 Touch 走正常 DispatchEvent，只验证 GUI，不冒充原生触摸验收。

公开的 Claim 只在输入交付期生效，包括同步采样完成通知。编辑器在触摸按下时通过
私有 claimAfter 预约延时认领。GUI 线程回调重新检查触点、挂载路径和竞争状态，
通过原有仲裁生成新的回调上下文。超时任务不保留借用的 EventContext，也不合成
移动事件。轻点获胜、滚动接管、取消或卸载会撤销预约，包括已投递但尚未执行的任务。

## 8. 参考依据

- [GTK4 4.24.1 GestureSingle](https://docs.gtk.org/gtk4/class.GestureSingle.html)及
  [对应源码](https://github.com/GNOME/gtk/blob/4.24.1/gtk/gtkgesturesingle.c)：
  参考单控制器坚持当前序列、兼容主鼠标与触摸；不照搬事件重放/GObject 设施。
- [Flutter 3.29.0 binding.dart](https://github.com/flutter/flutter/blob/3.29.0/packages/flutter/lib/src/gestures/binding.dart)：
  参考 Down 路径保留与 pointer 生命周期，不照搬其自动获胜规则或事件类层次。
- [Qt 6.8 QPointerEvent](https://doc.qt.io/qt-6.8/qpointerevent.html)：参考逐触点抓取边界，
  不引入完整 passive/exclusive grab 公共接口。
- [Android NDK Input](https://developer.android.com/ndk/reference/group/input)、
  [MotionEvent](https://developer.android.com/reference/android/view/MotionEvent)：
  原生动作、身份/index、取消标记、坐标和队列借用依据。
- [UIKit touches](https://developer.apple.com/documentation/uikit/handling-touches-in-your-view)：
  原生阶段、多点开启与取消依据；不以绑定编译通过替代运行结果。

## 9. 桌面触摸与组合变换（2026-12-02）

### 原生事实

- Windows：消费完整 PT_TOUCH 的 WM_POINTER 流，以 GetPointerFrameInfo 复制同一
  frame 的触点，按 FrameID 去重。取消标记和捕获丢失产生 Cancel；隐藏、失焦、
  销毁撤销所属接触。物理屏幕坐标先换到客户区，再换 DIP；修饰键查询消息关联
  GetKeyState。消费直接触摸后不再让 DefWindowProc 生成相同输入的鼠标/手势。
  另接入系统实际交付的 WM_GESTURE 平移、缩放和旋转，释放借用句柄后才回调；
  GID_BEGIN/GID_END 仍交给 DefWindowProc。这里不承诺所有 Precision Touchpad
  驱动都交付 WM_GESTURE，不把 Ctrl+Wheel 猜测成触控板捏合。新的 Windows 11
  触控板专用 API 仍在官方预览契约中，当前未接入，不将 WM_POINTER 的触屏能力
  外推为该扩展已支持。
- X11：探测 XI 2.2，多点触摸只订阅直接触摸的 slave device；不抢占间接设备的
  原有指针路径。服务器按触摸选择优先于鼠标模拟的规则交付。XI 2.4 可额外
  交付 Pinch 的位移、累计倍率及顺时针增量度数；位移在边界转换成 DIP，
  累计倍率转换为倍率增量，旋转角保留度单位。设备撤销、禁用或 attachment 变化
  取消相应流；重新选择后不复活旧 ID。
  Cookie 内存复制完成并释放后才执行应用回调。当前不包含 Wayland 后端。
- AppKit：直接触摸通过内容 View 上的自定义 NSGestureRecognizer 接入，使用
  NSTouch.identity 与直接触摸的 locationInView；不将 normalizedPosition 的
  触控板设备坐标映射为窗口位置。原生 magnify/rotate 接入独立 NativeGestureEvent，
  begin/end 期间保留同一会话；失焦、隐藏和销毁撤销。macOS 27 的直接触摸与
  Sidecar 须使用识别器，不能只覆写 NSResponder.touchesBegan。打包器声明
  NSIsTouchNative，关闭该系统的额外鼠标模拟；自行打包的应用也须设置此键。
  旧系统忽略该声明，保留原有鼠标/滚轮行为。

NativeGestureEvent 保留来源：Touch、Touchpad 或 System（系统未说明设备）。
Scale 为增量倍率，Rotation 为顺时针增量角度（度），Delta 为宿主局部 DIP；未知手指
数为 0，Position 是系统给出的窗口锚点，不是伪造的触控板接触位置。支持原生
识别不等于支持读取该设备的全部原始触点。原生输入仍由 Window/Surface.DispatchEvent
进入控制器，不直接执行业务动作。

原生依据：[WM_POINTERDOWN](https://learn.microsoft.com/en-us/windows/win32/inputmsg/wm-pointerdown)、
[GetPointerFrameInfo](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-getpointerframeinfo)、
[WM_GESTURE](https://learn.microsoft.com/en-us/windows/win32/wintouch/windows-touch-gestures-overview)、
[XInput2](https://gitlab.freedesktop.org/xorg/proto/xorgproto/-/raw/master/specs/XI2proto.txt)、
[AppKit TN3212（2026-06-08）](https://developer.apple.com/documentation/technotes/tn3212-adopting-gesture-recognizers-for-sidecar-touch-support)。
以上是文档契约，运行结果随 PR 记录。

### 采样与联合认领

PointerFrameEvent.Points 是一次原生采样的变化集合，同步借用到回调返回。
Android、UIKit 和 Windows 已有集合的输入保留这一边界；X11 不伪造原生没有
提供的多点原子采样。普通控制器仍逐点即时接收 PointerEvent，绘制调度不变。

实现 PointerFrameController 的控制器，在已观察的全部变化更新后收到一次
PointerFrameFinished(EventContext)，随后进行手势裁决。通知仍在当前同步分发内，
不允许保留 Context；回调中重入的输入属于独立分发，不追加到已处理的旧采样。
该入口适用于第三方组合控制器，Dispatcher 不依赖某个具体变换控制器类型。

MultiGestureController.MultiTouch 明确允许一个控制器加入多个直接触点。
GestureParticipation.ClaimTogether 请求整组认领：同一控制器、同一宿主、全部
参与者有效且没有其他赢家；所有相关接触均通过优先级检查才一起获胜。先公布
整组赢家，再通知输家；外部回调使任何必要成员失效时，不继续发过期 Begin。
原有 Click/Drag 继续单接触；组合控制器不抢夺其他控制器已获胜的接触。

### 公共控制器与声明式

TransformEventController 统一识别平移、缩放和旋转，避免同一次捏合的缩放与
旋转互相竞争。默认 Operations=TransformAll、MinTouches=2；MinTouches(1)
适用于画布的一指平移，并允许第二指加入同一识别器已拥有的接触。

ConnectBegin/Update/End/Canceled 沿用现有信号模式。TransformInfo 的 Position
为当前局部中心；Translation 为从手势起点累计的宿主 DIP，Scale 从 1 开始，
Rotation 为累计顺时针角度（度）。识别器不替应用修改 Widget、布局或 Painter 状态。

以全部参与触点拟合相似变换；增减手指时重新建立几何基准，保留累计结果；
内部以弧度连续展开，累计角度跨越 ±180 度和整圈时保持连续。
重合点的退化几何不产生 NaN/Inf，保留最近有效的
倍率和角度，几何恢复后重新建立基准。必要接触取消、控件失效或选项改变会
取消整个识别；正常减少到 MinTouches 以下产生一次 End，其余旧接触不变成点击。

声明式使用任意 View 的 .TransformGesture(ui.TransformGesture()...)，支持
Operations、MinTouches 和四种生命周期回调。只替换回调保留同一控制器与活动
手势；移除修饰、替换控件或卸载时释放连接并取消。状态机全部复用 GUI。

参考 Flutter **3.29.0** 的
[ScaleGestureRecognizer](https://github.com/flutter/flutter/blob/3.29.0/packages/flutter/lib/src/gestures/scale.dart)
统一报告焦点、倍率与旋转；GTK **4.24.1** 的
[GtkGesture](https://github.com/GNOME/gtk/blob/4.24.1/gtk/gtkgesture.c)
使用多接触集合与手势分组。GOUI 采用统一的变换识别器和小的联合认领协议，
不要求应用为常见的缩放+旋转额外创建公开 GestureGroup。

## 实体触屏待验收

- [ ] 用普通按钮、滚动容器和模态 Dialog 验证快速滑动不误按、按住后滑动取消、短轻点可见反馈且只点击一次。覆盖焦点变化、控件卸载和新接触接管。见[按压反馈](DesignGesture.md#9-触摸竞争期间的按压反馈)。
- [ ] 在 Android 和 iOS 真机验证多指缩放、旋转和屏幕旋转中持续触摸。桌面直接触屏与触控板分开验收；合成输入只能验证相应分发路径。滚动手感见[滚动设备验收](DesignScrolling.md#滚动设备待验收)。
