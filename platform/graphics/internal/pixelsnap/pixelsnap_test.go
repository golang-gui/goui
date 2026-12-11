package pixelsnap

import (
	"image"
	"math"
	"os"
	"os/exec"
	"testing"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform/common"
	"github.com/golang-gui/goui/platform/graphics"
)

func TestClipConservativePixelEnvelope(t *testing.T) {
	for _, tc := range []struct {
		name  string
		rect  geometry.Rectangle
		scale float32
		want  image.Rectangle
	}{
		{"integer", geometry.Rect(2, 3, 4, 5), 1, image.Rect(2, 3, 6, 8)},
		{"fraction", geometry.Rect(10.5, 20.25, 3.5, 1.25), 1, image.Rect(10, 20, 14, 22)},
		{"negative", geometry.Rect(-1.5, -.5, 1.5, 1.5), 1, image.Rect(-2, -1, 0, 1)},
		{"fractional-scale", geometry.Rect(.2, .4, .8, .4), 1.25, image.Rect(0, 0, 2, 1)},
		{"decimal-endpoint", geometry.Rect(.2, .2, .8, .8), 1, image.Rect(0, 0, 1, 1)},
		{"tiny", geometry.Rect(1, 1, math.SmallestNonzeroFloat32, math.SmallestNonzeroFloat32), 1, image.Rect(1, 1, 2, 2)},
		{"empty-fraction", geometry.Rect(.5, .5, 0, 2), 1, image.Rectangle{}},
		{"inverted", geometry.Rect(2, 3, -1, 2), 1, image.Rectangle{}},
		{"invalid", geometry.Rect(float32(math.NaN()), 0, 1, 2), 1, image.Rectangle{}},
		{"invalid-scale", geometry.Rect(0, 0, 1, 2), float32(math.Inf(1)), image.Rectangle{}},
		{"huge", geometry.Rect(-1e20, 0, 2e20, 1), 1, image.Rect(-math.MaxInt32, 0, math.MaxInt32, 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Clip(tc.rect, tc.scale); got != tc.want {
				t.Fatalf("像素包络=%v，预期%v", got, tc.want)
			}
		})
	}
}

func TestFillAndStrokeShareDeviceEdges(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 1.75, 2} {
		for _, offset := range []geometry.Point{{}, {X: 6.2, Y: -5.3}, {X: 1000.37, Y: 700.25}} {
			transform := geometry.Translate(offset.X, offset.Y)
			outer := geometry.Rect(0, 0, 23.4, 17.7)
			fill := Rect(outer, transform, scale)
			for _, pixels := range []float32{1, 2, 3, 1.25, 1.5, 1.75} {
				width := pixels / scale
				stroke := StrokeRect(outer.Inset(width/2), width, transform, scale).Inset(-width / 2)
				for _, pair := range [][2]float32{
					{stroke.X, fill.X}, {stroke.Y, fill.Y},
					{stroke.X + stroke.Width, fill.X + fill.Width},
					{stroke.Y + stroke.Height, fill.Y + fill.Height},
				} {
					if math.Abs(float64(pair[0]-pair[1])) > 0.001 {
						t.Fatalf("scale=%g offset=%v width=%g: stroke=%v fill=%v", scale, offset, width, stroke, fill)
					}
				}
			}
			for _, value := range []float32{
				(fill.X + offset.X) * scale, (fill.X + fill.Width + offset.X) * scale,
				(fill.Y + offset.Y) * scale, (fill.Y + fill.Height + offset.Y) * scale,
			} {
				if math.Abs(float64(value)-math.Round(float64(value))) > 0.001 {
					t.Fatalf("edge %g is not on the device grid", value)
				}
			}
		}
	}
}

// 在统一的 2x 用户缩放和 1.25x 帧缩放下验证共同边界及幂等。
func TestRectWithUniformTransform(t *testing.T) {
	transform := geometry.Translate(.4, -.4).Scale(2, 2)
	const scale = 1.25
	left := Rect(geometry.Rect(.19, .24, 1.42, 2.41), transform, scale)
	right := Rect(geometry.Rect(1.61, .24, 2.13, 2.41), transform, scale)
	if left.X+left.Width != right.X || left.Y != right.Y || left.Height != right.Height {
		t.Fatalf("相邻矩形失去共同边界：%v %v", left, right)
	}
	for _, rect := range []geometry.Rectangle{left, right} {
		if got := Rect(rect, transform, scale); got != rect {
			t.Fatalf("重复对齐改变矩形：%v -> %v", rect, got)
		}
	}
	topLeft := transform.TransformPoint(left.Pos)
	if math.Abs(float64(topLeft.X*scale)-1) > 1e-6 || math.Abs(float64(topLeft.Y*scale)) > 1e-6 {
		t.Fatalf("对齐左上角设备坐标应为 (1, 0)，得到 %v", geometry.Point{X: topLeft.X * scale, Y: topLeft.Y * scale})
	}
}

func TestUserTransformsAndDiagonalsAreNotQuantized(t *testing.T) {
	rect := geometry.Rect(0.2, 1.3, 23.4, 17.7)
	p0, p1 := geometry.Point{X: 1.2, Y: 2.3}, geometry.Point{X: 13.2, Y: 2.3}
	for _, transform := range []geometry.Transform{
		geometry.Scale(1.2, 1.3), geometry.Rotate(20),
		{A11: 1, A12: 0.2, A22: 1}, geometry.Scale(-1, 1),
	} {
		if got := Rect(rect, transform, 1.5); got != rect {
			t.Fatalf("transformed fill changed: %v", got)
		}
		if got := StrokeRect(rect, 1, transform, 1.5); got != rect {
			t.Fatalf("transformed stroke changed: %v", got)
		}
		if a, b := Line(p0, p1, 1, transform, 1.5); a != p0 || b != p1 {
			t.Fatalf("transformed line changed: %v %v", a, b)
		}
	}
	p1.Y = 13.7
	if a, b := Line(p0, p1, 1, geometry.Translate(6.2, 5.3), 1.5); a != p0 || b != p1 {
		t.Fatalf("diagonal changed: %v %v", a, b)
	}
}

func TestEdgeHalfPixelTiesAndDegenerateGeometry(t *testing.T) {
	for _, test := range []struct{ x, want float32 }{{0.5, 1}, {-0.5, 0}, {1.5, 2}, {-1.5, -1}} {
		if got := (pixelAxis{stretch: 1, scale: 1}).edge(test.x); got != test.want {
			t.Fatalf("Edge(%g) = %g, want %g", test.x, got, test.want)
		}
	}
	rect := geometry.Rect(0, 0, 0.1, 0.1)
	if got := StrokeRect(rect, 2.4, geometry.Identity(), 1); got != rect {
		t.Fatalf("too-small stroke changed: %v", got)
	}
	if got := Rect(rect, geometry.Identity(), 0); got != rect {
		t.Fatalf("zero-scale rect changed: %v", got)
	}
}

func TestImageOriginAndSize(t *testing.T) {
	for _, tc := range []struct {
		name          string
		rect, want    geometry.Rectangle
		width, height int
		transform     geometry.Transform
		scale         float32
	}{
		{"demo", geometry.Rect(611, 528.21875, 80, 80), geometry.Rect(611, 528, 80, 80), 80, 80, geometry.Identity(), 1},
		{"placement", geometry.Rect(0, 0, 80, 80), geometry.Rect(-.25, -.21875, 80, 80), 80, 80, geometry.Translate(611.25, 528.21875), 1},
		{"half", geometry.Rect(.5, -.5, 4, 3), geometry.Rect(1, 0, 4, 3), 4, 3, geometry.Identity(), 1},
		{"negative", geometry.Rect(-1.6, -2.6, 4, 3), geometry.Rect(-2, -3, 4, 3), 4, 3, geometry.Identity(), 1},
		{"fractional-dpi", geometry.Rect(.2, .6, 64, 32), geometry.Rect(0, .8, 64, 32), 80, 40, geometry.Identity(), 1.25},
		{"retina", geometry.Rect(.375, .125, 40, 20), geometry.Rect(.5, 0, 40, 20), 80, 40, geometry.Identity(), 2},
		{"upscale", geometry.Rect(.2, .2, 80, 80), geometry.Rect(.2, .2, 80, 80), 32, 32, geometry.Identity(), 1},
		{"downscale", geometry.Rect(.2, .2, 80, 80), geometry.Rect(.2, .2, 80, 80), 160, 160, geometry.Identity(), 1},
		{"fractional-size", geometry.Rect(.2, .2, 79.5, 80), geometry.Rect(.2, .2, 79.5, 80), 80, 80, geometry.Identity(), 1},
		{"fractional-square", geometry.Rect(.2, .6, 16.4, 16.4), geometry.Rect(.2, .6, 16.4, 16.4), 17, 17, geometry.Identity(), 1},
		{"near-size", geometry.Rect(.2, .2, math.Nextafter32(80, 0), 80), geometry.Rect(.2, .2, math.Nextafter32(80, 0), 80), 80, 80, geometry.Identity(), 1},
		{"other-height", geometry.Rect(.2, .2, 80, 79), geometry.Rect(.2, .2, 80, 79), 80, 80, geometry.Identity(), 1},
		{"uniform-one-to-one", geometry.Rect(.19, .3, 40, 20), geometry.Rect(.19, .3, 40, 20), 100, 50, geometry.Scale(2, 2), 1.25},
		{"user-scale", geometry.Rect(.2, .2, 80, 80), geometry.Rect(.2, .2, 80, 80), 80, 80, geometry.Scale(2, 2), 1},
		{"rotation", geometry.Rect(.2, .2, 80, 80), geometry.Rect(.2, .2, 80, 80), 80, 80, geometry.Rotate(20), 1},
		{"shear", geometry.Rect(.2, .2, 80, 80), geometry.Rect(.2, .2, 80, 80), 80, 80, geometry.Transform{A11: 1, A12: .25, A22: 1}, 1},
		{"reflection", geometry.Rect(.2, .2, 80, 80), geometry.Rect(.2, .2, 80, 80), 80, 80, geometry.Scale(-1, 1), 1},
		{"nonuniform", geometry.Rect(.2, .2, 80, 80), geometry.Rect(.2, .2, 80, 80), 80, 80, geometry.Scale(2, 1), 1},
		{"zero-scale", geometry.Rect(.2, .2, 80, 80), geometry.Rect(.2, .2, 80, 80), 80, 80, geometry.Identity(), 0},
		{"zero-image", geometry.Rect(.2, .2, 80, 80), geometry.Rect(.2, .2, 80, 80), 0, 80, geometry.Identity(), 1},
		{"invalid-scale", geometry.Rect(.2, .2, 80, 80), geometry.Rect(.2, .2, 80, 80), 80, 80, geometry.Identity(), float32(math.Inf(1))},
		{"invalid-offset", geometry.Rect(.2, .2, 80, 80), geometry.Rect(.2, .2, 80, 80), 80, 80, geometry.Translate(float32(math.Inf(1)), 0), 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := Image(tc.rect, tc.width, tc.height, tc.transform, tc.scale)
			if got.Width != tc.rect.Width || got.Height != tc.rect.Height {
				t.Fatalf("图片尺寸发生变化：%v -> %v", tc.rect, got)
			}
			if !(math.Abs(float64(got.X-tc.want.X)) <= 1e-6 && math.Abs(float64(got.Y-tc.want.Y)) <= 1e-6) {
				t.Fatalf("图片矩形=%v，预期%v", got, tc.want)
			}
		})
	}
}

// 点查询保留零尺寸，采用矩形边界相同的半像素规则，并在重复调用时稳定。
func TestRectPointQuery(t *testing.T) {
	for _, tc := range []struct {
		point, want geometry.Point
		transform   geometry.Transform
		scale       float32
	}{
		{geometry.Point{X: .5, Y: -.5}, geometry.Point{X: 1}, geometry.Identity(), 1},
		{geometry.Point{X: -1.5, Y: 1.5}, geometry.Point{X: -1, Y: 2}, geometry.Identity(), 1},
		{geometry.Point{X: .2, Y: .6}, geometry.Point{Y: .8}, geometry.Identity(), 1.25},
		{geometry.Point{}, geometry.Point{X: -.25, Y: -.21875}, geometry.Translate(611.25, 528.21875), 1},
		{geometry.Point{X: .19, Y: .24}, geometry.Point{X: .2, Y: .2}, geometry.Translate(.4, -.4).Scale(2, 2), 1.25},
		{geometry.Point{X: .2, Y: .6}, geometry.Point{X: .2, Y: .6}, geometry.Rotate(20), 2},
		{geometry.Point{X: .2, Y: .6}, geometry.Point{X: .2, Y: .6}, geometry.Scale(2, 1), 2},
	} {
		got := Rect(geometry.Rectangle{Pos: tc.point}, tc.transform, tc.scale)
		if got.Size != (geometry.Size{}) || math.Abs(float64(got.X-tc.want.X)) > 1e-6 || math.Abs(float64(got.Y-tc.want.Y)) > 1e-6 {
			t.Fatalf("点 %v transform=%v scale=%g：得到 %v，预期 %v", tc.point, tc.transform, tc.scale, got, tc.want)
		}
		if again := Rect(got, tc.transform, tc.scale); again != got {
			t.Fatalf("点查询不幂等：%v -> %v", got, again)
		}
	}
}

func TestImageMappingEligibilityAndPointQuery(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		transform := geometry.Translate(101.25, 73.21875)
		// 相邻浮点尺寸没有宽松容差；只有 float32 绘制计算结果为 1:1 才允许对齐。
		for _, pixels := range []float32{math.Nextafter32(80, 0), 80, math.Nextafter32(80, 81)} {
			for _, point := range []geometry.Point{{X: .2, Y: .6}, {X: -.5, Y: -1.5}, {X: 1e7, Y: -1e7}} {
				rect := geometry.Rectangle{Pos: point, Size: geometry.Size{Width: pixels / scale, Height: pixels / scale}}
				want := rect
				if rect.Width*scale == 80 {
					want.Pos = Rect(geometry.Rectangle{Pos: point}, transform, scale).Pos
				}
				got := Image(rect, 80, 80, transform, scale)
				if got != want {
					t.Fatalf("scale=%g pixels=%g：图片=%v，预期=%v", scale, pixels, got, want)
				}
				if again := Image(got, 80, 80, transform, scale); again != got {
					t.Fatalf("图片重复对齐发生偏移：%v -> %v", got, again)
				}
			}
		}
	}
}

func TestRasterScaleFollowsMaximumTransformStretch(t *testing.T) {
	tests := []struct {
		name        string
		deviceScale float32
		transform   geometry.Transform
		want        float32
	}{
		{name: "identity", deviceScale: 2, transform: geometry.Identity(), want: 2},
		{name: "translation", deviceScale: 1.25, transform: geometry.Translate(30, 40), want: 1.25},
		{name: "uniform scale", deviceScale: 2, transform: geometry.Scale(1.5, 1.5), want: 3},
		{name: "rotation", deviceScale: 1.5, transform: geometry.Rotate(37), want: 1.5},
		{name: "rotated non-uniform scale", deviceScale: 1, transform: geometry.Rotate(23).Scale(0.5, 2), want: 2},
		{name: "reflection", deviceScale: 1, transform: geometry.Scale(-3, 2), want: 3},
		{name: "shear", deviceScale: 1, transform: geometry.Transform{A11: 1, A12: 1, A22: 1}, want: float32((math.Sqrt(5) + 1) / 2)},
		{name: "collapsed", deviceScale: 1, transform: geometry.Transform{}, want: 0},
		{name: "invalid device scale", deviceScale: -1, transform: geometry.Identity(), want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := RasterScale(tt.deviceScale, tt.transform)
			if math.Abs(float64(got-tt.want)) > 1e-5 {
				t.Fatalf("RasterScale(%v, %+v) = %v, want %v", tt.deviceScale, tt.transform, got, tt.want)
			}
		})
	}
}

func TestRasterScaleRejectsNonFiniteValues(t *testing.T) {
	nan := float32(math.NaN())
	inf := float32(math.Inf(1))
	if got := RasterScale(nan, geometry.Identity()); got != 0 {
		t.Fatalf("RasterScale(NaN, identity) = %v, want 0", got)
	}
	if got := RasterScale(1, geometry.Transform{A11: inf, A22: 1}); got != 0 {
		t.Fatalf("RasterScale(1, infinite transform) = %v, want 0", got)
	}
}

// 对照进程策略、显式请求和默认映射条件，所有计算复用矩形点查询。
func TestPolicyQueriesAndExplicitImageOrigin(t *testing.T) {
	const child = "GOUI_TEST_SNAP_POLICY"
	mode := os.Getenv(child)
	if mode == "" {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		for _, setting := range []string{"auto", "custom", "none"} {
			t.Run(setting, func(t *testing.T) {
				t.Setenv("GOUI_PIXEL_SNAP", setting)
				t.Setenv(child, setting)
				if out, err := exec.Command(exe, "-test.run=^TestPolicyQueriesAndExplicitImageOrigin$").CombinedOutput(); err != nil {
					t.Fatalf("%s: %v\n%s", setting, err, out)
				}
			})
		}
		return
	}
	// 列依次为局部 Auto、None、Prefer；进程 none 始终优先于显式请求。
	policy := common.GetPixelSnapMode()
	t.Setenv("GOUI_PIXEL_SNAP", "invalid")
	wantEnabled := map[string][3]bool{
		"auto":   {true, false, true},
		"custom": {false, false, true},
		"none":   {false, false, false},
	}[mode]
	for i, state := range []graphics.PixelSnapMode{graphics.PixelSnapAuto, graphics.PixelSnapNone, graphics.PixelSnapPrefer} {
		if got := Enabled(policy, state); got != wantEnabled[i] {
			t.Fatalf("进程=%s 局部=%v：自动对齐=%v，预期%v", mode, state, got, wantEnabled[i])
		}
	}
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, transform := range []geometry.Transform{geometry.Translate(.37, -.13), geometry.Translate(.37, -.13).Scale(2, 2), geometry.Rotate(15), geometry.Scale(2, 1)} {
			rect := geometry.Rect(.21875, .53125, 8/scale, 8/scale)
			for _, input := range []geometry.Rectangle{rect, {Pos: rect.Pos}} {
				query := Rect(input, transform, scale)
				if mode == "none" {
					query = input
				}
				if got := QueryRect(policy, input, transform, scale); got != query || QueryRect(policy, got, transform, scale) != got {
					t.Fatalf("%s 查询或幂等错误：%v 预期%v", mode, got, query)
				}
			}
			for _, state := range []graphics.PixelSnapMode{graphics.PixelSnapAuto, graphics.PixelSnapNone, graphics.PixelSnapPrefer} {
				for _, source := range []int{8, 16} {
					want := rect
					if mode != "none" && (state == graphics.PixelSnapPrefer || state == graphics.PixelSnapAuto && mode == "auto" && source == 8 && transform.A11 == 1 && transform.A22 == 1 && transform.A12 == 0 && transform.A21 == 0) {
						want.Pos = Rect(geometry.Rectangle{Pos: rect.Pos}, transform, scale).Pos
					}
					got := ImageForMode(policy, state, rect, source, source, transform, scale)
					if got != want || ImageForMode(policy, state, got, source, source, transform, scale) != got {
						t.Fatalf("mode=%s state=%d source=%d transform=%v：%v 预期%v", mode, state, source, transform, got, want)
					}
				}
			}
		}
	}
}

// 文字整体定位覆盖旧 SnapOrigin 的设备坐标与奇异变换断言，并增加
// 进程/局部策略、半像素跨零点、幂等及不支持变换保持原值的契约。
func TestTextOriginPolicyAndTransforms(t *testing.T) {
	const child = "GOUI_TEST_TEXT_ORIGIN_POLICY"
	mode := os.Getenv(child)
	if mode == "" {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		for _, setting := range []string{"auto", "custom", "none"} {
			t.Run(setting, func(t *testing.T) {
				t.Setenv("GOUI_PIXEL_SNAP", setting)
				t.Setenv(child, setting)
				if out, err := exec.Command(exe, "-test.run=^TestTextOriginPolicyAndTransforms$").CombinedOutput(); err != nil {
					t.Fatalf("%s: %v\n%s", setting, err, out)
				}
			})
		}
		return
	}
	wantEnabled := map[string][3]bool{
		"auto": {true, false, true}, "custom": {false, false, true}, "none": {false, false, false},
	}[mode]
	policy := common.GetPixelSnapMode()
	t.Setenv("GOUI_PIXEL_SNAP", "invalid")
	for _, scale := range []float32{0, 1, 1.25, 1.5, 2, float32(math.Inf(1))} {
		for _, transform := range []geometry.Transform{
			geometry.Identity(), geometry.Translate(10.25, 20.375).Scale(1.5, 1.5),
			geometry.Translate(10.25, 20.375).Rotate(27).Scale(1.5, .75),
			geometry.Scale(2, 1), geometry.Scale(-1, 1), geometry.Scale(0, 1),
			{A11: 1, A12: .2, A22: 1}, geometry.Translate(float32(math.Inf(1)), 0),
		} {
			for i, local := range []graphics.PixelSnapMode{graphics.PixelSnapAuto, graphics.PixelSnapNone, graphics.PixelSnapPrefer} {
				for _, origin := range []geometry.Point{{X: 2.3, Y: 4.7}, {X: -.5, Y: .5}, {X: .5, Y: 1.5}} {
					got := TextOrigin(policy, local, origin, transform, scale)
					want := origin
					eligible := scale > 0 && scale <= math.MaxFloat32 && transform.A11 > 0 && transform.A11 == transform.A22 && transform.A12 == 0 && transform.A21 == 0 && transform.TX <= math.MaxFloat32
					if wantEnabled[i] && eligible {
						// 预期独立计算最终物理坐标，不以另一个对齐调用充当唯一参考。
						device := transform.TransformPoint(origin)
						x, y := math.Floor(float64(device.X*scale)+.5), math.Floor(float64(device.Y*scale)+.5)
						want.X = float32((x/float64(scale) - float64(transform.TX)) / float64(transform.A11))
						want.Y = float32((y/float64(scale) - float64(transform.TY)) / float64(transform.A22))
					}
					if got != want {
						t.Fatalf("策略=%s 局部=%d 比例=%g 变换=%v 原点=%v：%v，预期%v", mode, local, scale, transform, origin, got, want)
					}
					if again := TextOrigin(policy, local, got, transform, scale); again != got {
						t.Fatalf("重复文字对齐改变原点：%v -> %v", got, again)
					}
					if wantEnabled[i] && got != QueryRect(policy, geometry.Rectangle{Pos: origin}, transform, scale).Pos {
						t.Fatal("文字原点与显式点查询不一致")
					}
				}
			}
		}
	}
}
