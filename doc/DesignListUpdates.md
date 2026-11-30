# 列表增量更新与表格编辑

## 目标

在表格末行输入时追加空行，保留原单元格的 Widget、焦点、选区、撤销和正在进行的
预编辑。结构通知不再无条件卸载全部可见行；不增加输入框焦点补偿或另一套 UI 协调。

## 模型与通知

保留 ListModel 的 ItemsCount / ConnectItems。可选 ListModelChanges 增加
ConnectItemsChanged(func(ListChange))，ListChange 包含 Position、Removed、Added、
Reset。通知在修改完成后同步发送；范围使用修改前的位置，之后的索引平移。
Reset 表示没有可靠的增量描述，原有模型仍使用完整重载。零删除/增加只刷新展示。

SliceListModel 的旧、新订阅共享同一个底层信号，每次修改只发布一次。Append、
Insert、Remove、Set 提供准确范围；Set 是单项替换，Modify/SetItems 不猜测泛型值
的身份，使用 Reset。模型的私有代次检查将过期的重入通知转换为 Reset。
存储并发安全不等于 GUI 可以跨线程使用；界面模型仍在 GUI 线程发布变更。

嵌入 SliceListModel 而自定义 ConnectItems 的模型，也会通过 Go 方法提升具备精确
通知能力；若包装的是订阅/通知语义，应一并包装 ConnectItemsChanged。只公开旧
ListModel 接口的适配器仍使用旧路径。测试计数模型同时统计实际使用的通知入口，
保留对连接次数/泄漏的断言，不将新入口绕过计数当成“没有重复安装”。

ListView 只订阅一种通知，优先使用精确能力。校验范围和前后数量；通知过期或无法
应用时完整重载。保留范围外的已挂载 Widget，平移索引和测量缓存；只解绑被删除或
替换的行。后续 Bind 更新数据/索引，但不通过 Unbind 清空保留行的声明子树。
滚动仍按视口回收，不固定无限数量的编辑器。请求中的 Reveal 跟随保留项平移，
目标被删除则取消。回调重入、销毁或重装模型后停止旧批次，收敛到当前模型。

## 按需加载

列表和表格支持连续追加的分页模型，ItemsCount 表示当前可访问的已加载条数。
模型可选实现 gui.ListItemsRequester：

```go
type ListItemsRequester interface {
    CanRequestItems() bool
    RequestItems()
}
```

CanRequestItems 是同步只读查询，加载中、结束、暂停和等待用户重试时返回 false。
RequestItems 及时返回，在 GUI 线程检查就绪并同步登记请求，再启动异步任务。
多个视图共享模型时，由模型合并在途请求。游标、超时、取消、错误、空批次扫描上限
和过期结果校验归模型管理。

数据和可加载状态提交后，模型发送已有通知。仅可加载状态变化也需要通知，
ListModelChanges 使用零长度 ListChange；TableView 将相同 RowID 的通知转为
内部零长度更新，保留行、编辑器和选择。异步空批次可以推进游标并通知下一次需求，
模型负责限制连续空扫描，避免无限取数。

ListView、TableView 提供 AutoLoad/SetAutoLoad，默认 true，
PrefetchDistance/SetPrefetchDistance 默认 0 DIP。负数和非有限距离归零。
声明式提供 .AutoLoad(bool)、.PrefetchDistance(float32)，省略恢复默认。
关闭自动加载只暂停当前视图的新请求，在途任务仍属于模型。
声明式会话卸载时关闭该视图的自动请求，新的声明协调恢复其 AutoLoad 配置。

有效视口的已加载末尾进入预取距离后形成需求，空模型可请求首批。滚轮、滚动条、
键盘、Reveal、程序定位、视口变化和模型通知使用相同判断。短列表逐批补满视口和
预取区。恢复位置期间可关闭 AutoLoad，恢复后重新启用。

需求合并后投递到 GUI 队列，Measure、Paint 和行 Bind 不直接启动取数。
执行前复查挂载、可见性、模型和请求代次，再查询 CanRequestItems。
相同需求只尝试一次。模型通知、视口变化、重新启用、预取配置变化或离开后重新进入
预取区形成新的判断机会，普通 Refresh 和声明式重建保持当前请求状态。
模型更换、卸载、销毁及需求过期会使尚未执行的请求失效。

ListView.ItemBounds 提供默认行的内容坐标估算，复用 Reveal 的行高计算。
查询不会实现行、绑定内容或发起加载；未测量行随估值变化而更新。
TreeView 用于按父节点确定分页边界，行布局委托可另行调整横向外观。

设计参考 Qt 6.8 的 canFetchMore/fetchMore 模型能力，Qt 6.8.3 的空模型和末项需求
检查，以及几何更新后的延后检查。GOUI 采用小型可选接口、DIP 预取距离和请求代次，
多视图并发与业务失败由模型处理。
[Qt 契约](https://doc.qt.io/qt-6.8/qabstractitemmodel.html#canFetchMore)、
[Qt 6.8.3 源码](https://github.com/qt/qtbase/blob/v6.8.3/src/widgets/itemviews/qabstractitemview.cpp#L4363-L4378)。

## 滚动范围预估与 Requester 取舍（暂缓）

本节记录两种候选设计，尚未选型，也不作为已支持的 API。当前仍采用上节的无参
ListItemsRequester；ItemsCount 对分页模型仍表示已加载、可访问的条数。暂不修改
列表、表格、树及声明式接口。

### 需求与边界

连续追加会增加 ItemsCount，滚动范围和滑块比例随之变化。ListView 对未测量行的
高度估计只能覆盖模型已声明的位置，不能据此推算尚未声明的数据总量。

已知总量且支持按目标区间取数时，可以提前声明完整逻辑位置，按需补齐其中的数据。
总量固定、行高已知且视口不变时，滚动范围不必随数据到达而变化；可变行高仍需要
估算、测量修正和视口锚点维护。未知总量不能承诺稳定的完整范围；已知总量也不等于
后端支持随机访问，只有顺序游标的模型不能仅凭总量承诺任意位置加载。

### 方案 A：追加与范围请求保持独立

保留现有 ListItemsRequester，另以可选能力表达逻辑位置的就绪状态和范围请求。
连续分页的 ItemsCount 仍只含已加载记录，接近末尾时请求下一批；范围模型则暴露
完整逻辑条数，以占位位置表达尚未加载的数据，按视口请求缺失区间。

新增能力的名称和具体方法尚未确定。若同一模型实现两种能力，范围方法必须使用
区别于无参 CanRequestItems / RequestItems 的名称，Go 不支持同名方法重载；同时
需要明确两种需求的触发边界、去重和协作规则。

优点是保持连续分页简单，不要求已有模型增加尾部占位，并明确区分“扩展列表”和
“补齐已有逻辑位置”。代价是增加可选接口及能力组合，GUI 需要分别判断两类需求。
调度、预取配置、生命周期检查和模型通知仍应复用，不能另建两套加载状态机。

### 方案 B：统一为逻辑区间请求

重新定义 ListItemsRequester，以下仅为候选签名：

```go
type ListItemsRequester interface {
    ItemReady(index int) bool
    CanRequestItems(start, end int) bool
    RequestItems(start, end int)
}
```

ItemsCount 始终表示可寻址的逻辑位置数量，包含未加载位置。请求统一使用位于
`[0, ItemsCount())` 内的非空半开区间 `[start, end)`；不通过越界请求隐式扩展列表。
ItemReady 只回答该位置是否可读取真实数据，不混入请求中、失败或重试等业务状态。
CanRequestItems 表示区间内至少有一部分缺失数据当前允许请求；RequestItems 提交
需求，模型可以按自己的批次扩大、合并请求，不承诺恰好加载该区间。

已知总量的范围模型可以声明 10,000 个位置，视口到达中部时请求 `[5000, 5020)`。
未知总量的连续分页模型则需要尾部占位：已加载 100 条且还有后续时声明 101 个位置，
第 100 个位置未就绪；请求 `[100, 101)` 后，用下一批数据替换占位，并按需要保留
新的尾部占位。初始空数据但可加载时声明一个占位，确定结束后不再保留该位置。
占位不要求在内存中分配完整数据数组。

优点是只有一种请求语义，不必增加加载模式枚举，两类模型可共用范围需求处理。
代价是所有分页模型需要适配；ItemsCount 不再等于真实记录条数，尾部占位会影响
布局、计数、选择、语义快照及结束时的结构通知。这是模型契约变更，不能只修改
Requester 的参数便视为实现完成。

### 取舍与后续条件

| 比较项 | 方案 A | 方案 B |
| --- | --- | --- |
| 连续分页 | 保留现有契约，无须尾部占位 | 通过尾部占位形成范围需求 |
| 范围加载 | 新增独立可选能力 | 与连续分页共用 Requester |
| 复杂度所在 | 能力组合与两类需求判断 | 统一位置模型及占位生命周期 |
| 迁移影响 | 连续分页模型可保持原样 | 所有 Requester 模型需要适配 |
| 滚动范围预估 | 依赖总量及行高信息 | 同样依赖总量及行高信息 |

讨论倾向是在接受逻辑位置及尾部占位契约的前提下考虑方案 B，但尚未决定采用。
若需要保留“分页 Count 只含真实记录”的用法，应选择方案 A；选择依据是应用需求
和契约成本，不只是接口数量或兼容旧代码。

两种方案均需在实施前补齐：未就绪位置的展示入口，不调用正常数据绑定、编辑或
激活动作；TableView 占位位置与真实 RowID、选择及焦点的关系；TreeView 按父节点
表达逻辑子项总量及就绪状态，而非直接给现有请求方法增加区间参数。请求中、失败、
重试、取消、共享模型去重及旧结果校验仍归模型管理，变化经已有模型通知发布。

实现还需复核 ListView 逐项累计高度和 TableView 全量 RowID 索引路径，采用适合
大逻辑总量的稀疏缓存与定位方式。后续验证应覆盖远距离定位、重叠及部分就绪区间、
尾部占位替换与移除、可变行高锚定、共享模型、重试、重置、卸载和语义边界。

### 参考依据

- [Qt 6.8 Fetch More](https://doc.qt.io/qt-6.8/qtwidgets-itemviews-fetchmore-example.html)：
  官方示例通过 canFetchMore / fetchMore 逐批增加行数，支持保留独立追加契约的取舍。
- [WinUI 数据虚拟化](https://learn.microsoft.com/en-us/windows/apps/develop/performance/listview-and-gridview-data-optimization)：
  Windows App SDK 官方文档区分增量与随机访问；前者 Count 为本地数量，后者暴露
  完整数量，可通过 IItemsRangeInfo 获取使用范围。这里参考职责划分，不直接复制其
  单视图范围跟踪和缓存协议。
- [Flutter ListView.builder](https://api.flutter.dev/flutter/widgets/ListView/ListView.builder.html)
  与 [RenderSliverList](https://api.flutter.dev/flutter/rendering/RenderSliverList-class.html)：
  官方契约分别说明 itemCount 对滚动范围估计的帮助及未实现行的高度未知限制；
  控件按需构建本身不定义异步数据加载协议。

以上是官方 API 契约及示例；统一 Requester、尾部占位和两方案取舍是 GOUI 的候选
设计，尚无实现或运行验证结论，也不宣称是这些框架共有的接口。

## TableView 与 UI

TableView 已拥有稳定模型内 RowID。比较更新前后的 ID 序列，保留相同前缀和后缀，
对中间区间发送一次替换；末尾追加只报告新增范围。ID 不变的数据变化 Refresh。
业务 TableModel 无须实现精确通知；即使用 Modify 一次写入文字并追加空行，内部
适配器仍根据 RowID 得到可靠范围，不将业务模型的 Reset 直接转发为行重载。
刷新保留行时使用最新 TableRow 和单元格声明；原列 ID 和原 Widget 类型继续通过
既有 UpdateChildren 协调。无需给每个编辑器附加新的 ID，也不添加 Root 特例。
若应用显式声明编辑器 ID，同一业务记录下应保持该声明身份；不要把会随前置插入
变化的行索引当作长期标识。

移除、替换、滚出视口或换列时继续正常 Unbind 和焦点移交。任意排序/复杂重排可能
替换整个中间区间，本轮不承诺移动中的编辑器始终保留，也不引入完整 keyed diff。
应用仍需在 Build 外保存 Model、保持 RowID 稳定，编辑值保存在业务模型/状态中。

## 参考与取舍

- [Gio ListModel items-changed](https://docs.gtk.org/gio/signal.ListModel.items-changed.html)
  （Gio 2.x，自 2.44）：公开位置、删除数量和增加数量；后续索引随数量变化。
- [Qt 6 QAbstractItemModel](https://doc.qt.io/qt-6/qabstractitemmodel.html#beginInsertRows)
  区分插入/删除与模型重置，维护对应索引。这里参考其结构更新区别，不复制 Qt
  的索引对象、编辑器框架或成对 begin/end 协议。

以上为官方 API 契约；GOUI 的可选能力、代次防护与有限行回收是本项目的实现选择。

## 验证与实施

包内集中于 gui/list_view_test.go、widgets/table_view_test.go、widgets/ui/table_view_test.go
及 ui/list_view_test.go：增删替换、前后索引、缓存、旧模型兼容、连接清理、重入、
焦点与对象保留、选区/撤销、快照和视口回收。窗口例程用正常输入分发连续输入并
追加空行，另提供真实键鼠和中文 IME 的手工步骤；不使用 DevServer。

阶段：先实现/验收通用列表，再接入表格与声明式窗口，最后运行隔离全仓、定向 race、
跨平台编译及独立 X11。原生中文 IME、远端与移动端结果按实际执行情况分别记录。

## 验证记录（2026-11-10）

- 基线316db52，Linux amd64 / Go1.25.8，已跟踪源码叠加本轮改动的仓库外副本。
  独立 Xvnc/Xfwm4 执行 `CGO_ENABLED=0 GOWORK=off go test -json -count=1 ./...`：
  **4632通过、11既有跳过、0失败**；跳过集合与上一轮一致。未删除/纳入用户的旧
  未跟踪例程和测试；旧测试的窗口及图片写入副作用只发生在副本/独立会话。
- `go test -race ./gui ./ui ./widgets ./widgets/ui -run
  'Test(ListView|SliceListModel|Table|TextValueBindings)' -count=1` 及受影响包和新窗口
  例程的 go vet 通过。普通通知兼容测试显式隐藏新能力，继续断言完整重载；增量
  模型另验证准确范围、缓存、Reveal、保留身份和唯一释放，没有削弱原兼容覆盖。
- 新窗口例程的 Software/OpenGL（Mesa llvmpipe）×应用1x/2x均通过自动断言，
  NewImage 的实际资源类型确认后端。连续输入只追加一次空行；重建、选区替换、
  撤销/重做、前置插入/删除、删除编辑行及新的末行输入全部通过，正常保留期间
  lost=0。不使用 DevServer。2x 为应用覆盖，不代替系统混合 DPI 或硬件 GPU。
- OpenGL 1x 另以独立会话原生鼠标/键盘输入 abc、选取b、F4重建、输入X、
  Control+Z与Control+Shift+Z；F6依次断言/报告abc→aXc→abc→aXc，始终2行、
  原输入框、lost=0，截图复核焦点框与两条记录。正常关闭退出码0，独立会话已清理。
- 将 widgets/table_view.go 单独恢复为基线源码 overlay，运行同一个窗口例程，
  首字符追加时 panic“原编辑器身份或焦点丢失”，负对照符合预期；新源码通过。
  普通 ListView 的首个新增回归也在基线代码下复现“追加行解绑了原有可见行”。
- `CGO_ENABLED=0` Windows amd64/macOS arm64 的 gui/...、ui、widgets/...、Demo及
  新例程交叉编译通过。本轮未执行两端原生窗口、系统中文输入法、移动表格或设备
  输入；预编辑保留只计入 GUI IME 替身的状态断言，不描述为系统候选窗验收。
- 额外尝试裸 GOOS=android/ios 的 CGO_ENABLED=0 包构建时，分别遇到 purego 的
  runtime/cgo.Dlopen/Dlsym/Dlclose 和 _PUREGO_REQUIRES_CGO_ON_IOS 限制。它们是
  已在 [移动计划](PlanMobileAPI.md)记录的非正式构建路径限制；改用正式 cmd/goui，
  以 gui/activation 的 `-X main.viewMode=ui` 构建 Android ARM64 APK 与 iOS ARM64
  Simulator unsigned app 均通过。此为 GUI/UI 消费者构建，不计作移动表格运行。
- 开发中：旧菜单属性通知必须保持 Reset；初版仅刷新数据使既有菜单自然宽度测试
  失败，改由正常 Modify 发布 Reset 后通过。一次测试重入触发器自身缺少一次性
  防护产生递归，修正辅助代码后保留重入断言；不归为生产已确认崩溃。窗口脚本曾
  将 stderr 的 PASS误作 stdout漏报，最终例程统一输出stdout；首轮原生键入沿用
  宿主fcitx设置而独立会话没有该服务，配置本地XIM并点击输入框后完成验收。这些
  失败/环境结果没有算作通过，也没有改动原生输入实现来兜底测试环境。

日志、负对照、截图、构建产物与隔离源码保存在 `/tmp/goui-table-edit-f7q943_x/`。
本轮未作性能提速结论；一般排序的中间区间替换不承诺保留进行中的编辑。
