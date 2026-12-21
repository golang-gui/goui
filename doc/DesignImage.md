# DesignImage — 持久图片绘制资源

## 背景

旧的 `DrawImage(rect, image.Image)` 把 CPU 图片直接交给即时绘制接口。OpenGL
每次调用都创建并上传 NanoVG 纹理，Direct2D 每次调用都创建 `ID2D1Bitmap`，
Software 也会重复转换像素格式。静态图片因此在每一帧重复执行与内容无关的转换、
分配和上传，图片越大，帧率下降越明显。

图片内容和一次绘制的位置、Transform、clip 是两类生命周期。前者应成为 Painter
持有的长期资源，后者仍由每帧的 `DrawImage` 描述。

## 公共 API

```go
type Image interface {
    Size() (width, height int)
    Update(src image.Image) error
    Destroy()
}

type Painter interface {
    NewImage(src image.Image) (Image, error)
    DrawImage(rect Rectangle, img Image)
}
```

- `NewImage` 立即快照 `src`；调用返回后修改源图片不会影响资源。
- 返回资源只属于创建它的 Painter，和 Painter 一样线程亲和且不可并发使用。
- `Size` 只返回资源的物理像素宽高；图片资源没有坐标原点或 SubImage 语义。
- `Update` 同步替换整张图片，只接受相同像素尺寸，返回后同样与 `src` 脱钩；
  尺寸变化由调用方执行 `Destroy + NewImage`。首版不增加局部区域更新。
- `Destroy` 幂等。资源不再使用时由持有者调用；`Painter.Destroy` 对遗留资源兜底。
  调用后立即逻辑失效，不能再 DrawImage 或 Update，但 Size 保持不变。
  帧内调用时保留底层资源到 End 消费或丢弃已记录命令后释放，之前的绘制仍然有效。
  帧外调用立即释放。不增加 DestroyOnEnd、引用计数或调用方的退休资源队列。
  `Painter.Destroy` 仍不得在有效帧内调用。
- `Update` 可在帧外或本帧首次非空 `DrawImage` 使用此图片之前调用；一经绘制，
  到 `End` 之前更新它属于编程错误并 panic。绘制 A 不影响 B 的更新，下一帧恢复
  更新资格。`RenderImage` 同样建立独立帧，恢复目标状态时不回退帧代次。
  各 Painter 递增帧代次，图片记录最后使用代次，不逐帧遍历或重置图片集合。
- `DrawImage` 只接受有效且属于当前 Painter 的资源。跨 Painter 或销毁后使用属于
  编程错误，后端确定性 panic，避免静默绘制错误纹理。
- `NewImage(nil)` 和空图片返回错误。`DrawImage` 的目标矩形为空时不绘制。
- `DrawImage` 必须位于有效帧内，目标矩形、Transform、clip 和 HiDPI 继续使用
  Painter 现有逻辑坐标语义。

`graphics.Image` 是 Painter 所属的绘制资源，不是 Widget。它与
`Platform.NewImage` 创建的 `common.Image` 并存：后者是调用方可修改的 CPU Bitmap，
可以作为 `NewImage`/`Update` 的源，但不表达 GPU 所有权，也不直接参与 `DrawImage`。

## 像素语义

创建资源时统一使用预乘 alpha：OpenGL 使用 RGBA，Direct2D 和 Software 使用
BGRA。原生创建函数会同步复制上传数据，因此 OpenGL 对紧密排列的兼容 RGBA 先用
`ToBitmap` 取得临时零拷贝视图，格式或 stride 不兼容时才调用 `CopyToBitmap`。
Software 必须用自己的像素缓冲作为底层资源；Direct2D 目前保留独立 CPU 快照用于
设备丢失恢复。转换必须正确处理非预乘的 `image.NRGBA`、Gray、非零原点和带父图
stride 的 sub-image；`NewImage` 返回后所有后端都与 `src` 脱钩。

## 后端设计

### OpenGL / NanoVG

`NewImage` 在当前 GL context 中调用一次 `CreateImageRGBA`，`DrawImage` 后续只提交
已有 image handle 的 textured quad。文字位图也通过 `NewImage` 成为 Painter 私有的
持久资源，不再创建逐帧临时纹理。普通图片与文字缓存统一调用 Destroy，帧内设置
pending 标记，在 EndFrame 消费命令后释放纹理；异常路径先 CancelFrame 再清理，
并保证解除当前 context。无需等待 GPU 完全空闲，已提交资源由原生驱动管理。
Painter 销毁时 NanoVG context 统一兜底。
帧内 Update 复用 Begin 已绑定的 context；只有帧外更新才自行绑定和解除。
NanoVG 延迟提交绘制，因此不能在已记录 DrawImage 后覆盖相同纹理。

### Direct2D 1.1

`NewImage` 创建并长期持有 `ID2D1Bitmap`，`DrawImage` 直接调用 `DrawBitmap`。资源还
保留一份规范化 CPU 快照：发生 `D2DERR_RECREATE_TARGET`、device removed 或 reset
时释放所有 device-dependent bitmap，但保留逻辑资源；新设备建立后在首次绘制时
惰性重建。`Update` 使用 `CopyFromMemory` 更新同尺寸 bitmap 和恢复快照。
原生允许 BeginDraw 期间复制；GOUI 额外禁止更新本帧已绘制图片，保持三后端契约一致。
复制失败不承诺旧内容不变，调用方保留源像素以便重试。
帧内 Destroy 标记逻辑失效；EndDraw 后释放 bitmap 和 CPU 快照，包括 EndDraw 失败。
设备资源被丢弃时同样清理 pending 图片，不能在新设备上重新创建已销毁图片。

### Software

资源持有一次转换后的预乘 BGRA 快照，`Update` 复用其像素缓冲。图片使用预乘
双线性采样和 source-over 合成；整数定位不隐含最近邻缩放。任意 Transform
通过四边形逆映射采样，绘制原点的对齐资格由共享 pixelsnap.Image 决定。
虽然像素绘制同步完成，仍遵守统一的帧内延迟释放契约；End 的呈现错误或 panic
也会清理 pending 图片和活动帧状态。

OpenGL 和 Software 的 `DrawTextLayout` 以 TextLayout 身份和最终 raster scale 缓存
`graphics.Image`；普通图片仍完全由调用方管理，不进入这一内部缓存。

## gui / ui 生命周期

### 内容尺寸与分辨率

`gui.Image` 默认将源图片的像素宽高作为内容的 DIP 宽高。这是缺少密度信息时的
明确默认行为，不根据窗口 DPI 自动缩小图片。`image.Image`、`graphics.Image`
仍只表示像素；`RenderWidget` 仍返回 `ceil(分配尺寸 × scale)` 的物理像素图片。

```go
func (i *Image) ContentSize() geometry.Size
func (i *Image) SetContentSize(size geometry.Size)

ui.Image(captured).ContentSize(originalSize.Width, originalSize.Height)
```

- `ContentSize` 返回配置值，零值表示使用源像素宽高，不返回推导后的有效尺寸。
- 显式尺寸的两维都必须有限且大于零，否则整体恢复零值；不推算缺失的一维。
- 测量以内容尺寸为自然尺寸，再应用既有控件 min/max 和父约束。
- 绘制以内容尺寸为目标矩形，原点为控件局部 `(0, 0)`；源像素分辨率不变。
  调用方同时指定两维，不自动保留比例；控件分配与结构裁剪继续沿用普通规则。
- min/max 仅约束布局，不隐含内容适配。不增加 Fit 模式，也不改变默认绘制行为。
- 修改内容尺寸仅请求布局与重绘，不重新创建或上传图片；替换源图片保留显式尺寸。
  相同值不重复失效。nil 图片和隐藏控件仍不绘制或提供自然尺寸。
- `ui` 每次协调应用该配置，删除 modifier 恢复默认值，复用既有源图片身份比较。
- Snapshot 仍表示实际控件分配与 RoleImage，不用像素尺寸替换语义边界，不增加动作。

参考 [Qt 6.10 High DPI](https://doc.qt.io/qt-6.10/highdpi.html) 对图片像素尺寸和
逻辑显示尺寸的区分。Qt 用图片的 device pixel ratio 表达两者关系；GOUI 保持标准
`image.Image`，由控件显式表达逻辑尺寸，避免增加带 DPI 的图片类型或从当前屏幕
反推图片密度。此处是上层测量与绘制参数调整，不改变三种后端的 DrawImage 契约。

### 像素对齐策略

```go
func (i *Image) PixelSnap() gui.PixelSnapMode
func (i *Image) SetPixelSnap(mode gui.PixelSnapMode)

ui.Image(bitmap).PixelSnap(ui.PixelSnapNone)
```

默认 `PixelSnapAuto` 继承 Painter 的进程策略；`PixelSnapNone` 在自身绘制期间临时关闭
对齐，`PixelSnapPrefer` 主动请求支持的图元对齐，返回时恢复 Painter 状态。不修改内容
尺寸、布局、命中和 Snapshot，也不重新上传图片；仅在值变化时请求重绘。声明式 modifier
删除后恢复 `PixelSnapAuto`。

UI 图标、工具栏、原尺寸截图和 ScrollView 内 1:1 图片默认以清晰度优先，接受位移
量化；非 1:1 缩放和旋转保留连续几何。连续缩放动画应全程使用 `PixelSnapNone`，避免
经过恰好 1:1 时切换定位；特殊平移动画或与文字精确同步的组合也可主动关闭。
控件不检测动画、滚动或静止，不实现动画中心锚定。共享锚点可由自定义 Paint 使用
零尺寸 SnapRect 查询；几何换算始终留在 graphics Painter。

### 生命周期

`gui.Image` 继续接收普通 `image.Image` 作为应用数据，在第一次 `Paint` 时惰性创建
`graphics.Image`，后续帧复用。`SetImage` 先销毁旧资源，Widget unmount 时释放当前
资源；创建失败时本帧跳过，后续 Paint 可重试。

`ui.ImageView.Update` 对可比较且相同的源图片不重复调用 `SetImage`，避免声明式重建
把未变化的原生资源失效。自定义绘制控件若直接创建 `graphics.Image`，同样必须在
源变化和 unmount 时显式销毁。

## 验证

- Bitmap 测试覆盖 RGBA/BGRA 通道、NRGBA 预乘、非零原点和 sub-image stride。
- Software 像素测试覆盖快照、透明合成、clip、缩放、跨 Painter 和销毁后使用。
- Update 测试覆盖同尺寸存储复用、返回后与源脱钩、尺寸变化拒绝和活动帧约束。
- GUI 测试覆盖多帧复用、替换/unmount 释放和创建失败重试。
- 显式内容尺寸覆盖测量/绘制一致、非法值/重置、父约束、资源复用和声明式协调；
  Software 在 1x/1.25x/1.5x/2x 下将控件截图按原 DIP 尺寸预览，独立采样色块位置。
- 三后端测试覆盖帧内逻辑失效、End 后释放、重复销毁与 Painter 兜底生命周期。
- Software 覆盖呈现失败和 1x / 2x 旧图片像素；Direct2D 增加 WARP 离屏检查。
- 桌面回归入口：`tests/window/graphics/image_lifetime`，比较销毁前记录的图片与画刷参考。
- `BenchmarkDrawImageStatic1024` 用固定 1024×1024 资源观察静态图片热路径的分配与吞吐。
- 完成前运行 Linux `go test ./...`，并交叉编译 Windows 与 macOS 全部测试包。

### 2026-09-17 帧内销毁验证记录

- Linux：`go test ./...` 通过；gui、ui、icon/...、Software、OpenGL 的 race 检查通过。
- Linux/X11：`GOUI_TEST_OPENGL=1 go test ./platform/graphics/opengl -count=1` 通过，
  显式启用了依赖桌面的既有 GLX 像素测试。
- 新窗口例程（X11 / Xfwm4）：OpenGL 1x / 2x 均验证了图片帧内销毁；窗口截图的内部采样
  与画刷参考精确一致（白底红色 RGB 255/127/127、蓝色 127/127/255）。
  2x 下通过原生输入事件切换颜色、调整窗口大小后仍一致，Esc 正常退出。
- Windows amd64 / macOS arm64：`CGO_ENABLED=0 go test -exec=true ./...` 交叉编译通过。
  此命令不执行目标测试；Windows WARP、新窗口例程的 Direct2D 与 macOS 原生运行未验证。
- 既有全仓测试会产生排版图片产物；本次窗口截图和输入验证辅助文件仅放在仓库外临时目录。

### 2026-10-31 首次绘制前更新

使用逐图片帧代次允许更新尚未提交的图片，普通与离屏帧使用同一递增代次，
目标恢复不回退它。保留提交后的 panic，避免 NanoVG 记录的纹理引用读到新内容。
原生依据：[Direct2D CopyFromMemory](https://learn.microsoft.com/en-us/windows/win32/api/d2d1/nf-d2d1-id2d1bitmap-copyfrommemory)
允许更新 bitmap，也说明活动批次可能被刷新；GOUI 不依赖此行为实现帧中途换图。
NanoVG 依据为当前 nanovgo v0.0.10 的 `Context.UpdateImage`／`renderUpdateTexture`
及 EndFrame 批提交：帧内沿用当前 context，只有帧外更新自行绑定与解除。

新增独立窗口入口 `tests/window/graphics/image_update`；本机、Windows、macOS 的
实际后端、缩放与原生运行结果随对应修复记录；当前绘制验收缺口见 [原生绘制](DesignGraphicsClipping.md#原生绘制待验收)。
