# 触摸输入与 GUI 手势

状态（2026-12-02）：实现基础直接触摸、逐触点路由和单接触手势。Android/iOS
接入原生输入；桌面继续原有鼠标路径，可通过正常 DispatchEvent 验证合成触摸。
桌面原生触屏、笔、长按、惯性和联合多指识别不属于本切片。

关联：[手势竞争](DesignGesture.md)、[输入回调](DesignInputCallbacks.md)、
[呈现宿主](DesignPresentationHosts.md)、[移动平台复核](PlanMobileAPI.md)、
[IME](DesignIME.md)。进度与实际验收范围见 [Plan](Plan.md)。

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

旧草案的 Timestamp 后移到速度/惯性专题。基础轻点和阈值拖动不需要它；届时
必须明确原生采样时间、时钟域、单位和缺失行为，不能混用墙上时间及 GUI 到达时间。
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

每个现有 GestureController 实例同时只处理一条接触：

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
立即提供可撤销的 Pressed，只有有效 Up 与竞争成功才产生 Clicked。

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
既有边界；长按选词、选择手柄、放大镜与原生软件键盘另行设计。

## 5. 滚动与控件

ScrollView 内部触摸控制器复用已有范围、偏移、布局和 BindScroll，不公开平行
Pan 容器。超过 8 DIP 后按允许轴和位移方向申请；接受时立即处理当前位移，
不能漏掉阈值跨越的一段。双轴范围可二维跟手，单轴范围按相应方向识别。

嵌套同向内层存在范围时优先；内层无该方向范围则父层可识别。即使内层到边界
也保持既有范围归属，获胜后不接力、不反复转移；与当前 Wheel 归属一致。
首轮不增加惯性、回弹、刷新或平台滚动物理模型。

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

Android AInputQueue 和 UIKit 回调都归属原生 UI 主线程。先提取原生消息中的
普通 Go 值，再同步进入现有调度；不额外建立 GUI goroutine、事件总线或同步桥。
同一消息可逐点交付，不承诺联合手势所需的多点原子采样快照。

### Android

- 使用原生 device ID 与 pointer ID 联合建映射，action index 只定位本次变化项。Down/PointerDown
  建立新接触，Move 交付活动条目，Up/PointerUp 只结束对应接触；Cancel 撤销对应原生流的全部条目。
- 识别 API33 的个别接触取消标记，不将被取消的 PointerUp 当作正常 Up；终止
  事件允许清理先前手指接触，即使原生 tool 分类已经变化。
- 取内容坐标并按已有 density 换算 DIP，不添加经验状态栏偏移。
- 遵守 preDispatch/finish：复制事实后结束原生借用，再进入可能销毁队列的外部
  回调。handled 表示适配层支持该原生流，不取决于 Widget StopPropagation。
- 队列撤销、失活/停止、逻辑宿主关闭或隐藏取消活动接触。逐条交付核对 Activity、
  队列、宿主及输入代次；旧消息不进入新输入流。

### iOS

- 内容 UIView 子类接入四种 touches 回调，开启 multipleTouchEnabled。
- UITouch 身份映射不透明 ID，仅提取变化集合；不从 NSSet 顺序推导手势优先级。
- locationInView 为内容局部 points，按当前移动 DIP 契约使用，不再次乘屏幕倍率。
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

后续独立推进：原生 IME、长按/文字选择、惯性/采样时间、Pen、联合缩放/旋转、
桌面触屏。当前 Claim 只在输入交付期生效；长按不能仅添加 Timer，须先明确
超时认领与回调值的生命周期，不能保存借用的 EventContext。联合手势也需要
另行明确多个接触的认领和合作，不能覆盖单接触控制器的当前 ID。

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
