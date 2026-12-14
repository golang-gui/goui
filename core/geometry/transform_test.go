package geometry

import (
	"math"
	"testing"
)

func TestIdentity(t *testing.T) {
	id := Identity()
	p := Point{X: 3, Y: 4}
	got := id.TransformPoint(p)
	if got.X != p.X || got.Y != p.Y {
		t.Errorf("Identity.TransformPoint(%v) = %v, want %v", p, got, p)
	}
}

func TestTranslate(t *testing.T) {
	tr := Translate(10, 20)
	p := Point{X: 3, Y: 4}
	got := tr.TransformPoint(p)
	want := Point{X: 13, Y: 24}
	if got.X != want.X || got.Y != want.Y {
		t.Errorf("Translate(10,20).TransformPoint(%v) = %v, want %v", p, got, want)
	}
}

func TestScale(t *testing.T) {
	sc := Scale(2, 3)
	p := Point{X: 3, Y: 4}
	got := sc.TransformPoint(p)
	want := Point{X: 6, Y: 12}
	if got.X != want.X || got.Y != want.Y {
		t.Errorf("Scale(2,3).TransformPoint(%v) = %v, want %v", p, got, want)
	}
}

// 屏幕坐标X向右、Y向下；预期坐标独立给出，不能由旋转构造函数生成。
func TestRotateDirection(t *testing.T) {
	for _, tc := range []struct {
		name        string
		degrees     float32
		point, want Point
	}{
		{"顺时针右到下", 90, Point{X: 1}, Point{Y: 1}},
		{"顺时针下到左", 90, Point{Y: 1}, Point{X: -1}},
		{"逆时针右到上", -90, Point{X: 1}, Point{Y: -1}},
		{"逆时针下到右", -90, Point{Y: 1}, Point{X: 1}},
		{"顺时针非直角", 30, Point{X: 1}, Point{X: .8660254, Y: .5}},
		{"逆时针非直角", -30, Point{X: 1}, Point{X: .8660254, Y: -.5}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := Rotate(tc.degrees).TransformPoint(tc.point)
			if math.Abs(float64(got.X-tc.want.X)) > 1e-6 || math.Abs(float64(got.Y-tc.want.Y)) > 1e-6 {
				t.Fatalf("Rotate(%v)变换%v得到%v，期望%v", tc.degrees, tc.point, got, tc.want)
			}
		})
	}
}

func TestRotateAroundCenterAndScaledTranslation(t *testing.T) {
	for _, tc := range []struct {
		name        string
		transform   Transform
		point, want Point
	}{
		{"绕指定中心顺时针", Translate(5, 7).Rotate(90).Translate(-5, -7), Point{X: 8, Y: 7}, Point{X: 5, Y: 10}},
		{"先缩放再旋转最后平移", Translate(10, 20).Rotate(90).Scale(2, 3), Point{X: 2, Y: -1}, Point{X: 13, Y: 24}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.transform.TransformPoint(tc.point)
			if math.Abs(float64(got.X-tc.want.X)) > 1e-5 || math.Abs(float64(got.Y-tc.want.Y)) > 1e-5 {
				t.Fatalf("得到%v，期望%v", got, tc.want)
			}
		})
	}
}

func TestRotate180(t *testing.T) {
	rot := Rotate(180)
	p := Point{X: 3, Y: 4}
	got := rot.TransformPoint(p)
	want := Point{X: -3, Y: -4}
	eps := float32(1e-6)
	if math.Abs(float64(got.X-want.X)) > math.Abs(float64(eps)) || math.Abs(float64(got.Y-want.Y)) > math.Abs(float64(eps)) {
		t.Errorf("Rotate(180).TransformPoint(%v) = %v, want %v", p, got, want)
	}
}

func TestMultiply(t *testing.T) {
	// Multiply is standard matrix multiplication: a.Multiply(b) = a * b,
	// i.e. apply b first, then a.
	// Translate(10,0).Multiply(Rotate(90)) = rotate 90 clockwise first, then translate (10,0)
	// (1,0) -> rotate 90 -> (0,1) -> translate -> (10,1)
	tr := Translate(10, 0).Multiply(Rotate(90))
	p := Point{X: 1, Y: 0}
	got := tr.TransformPoint(p)
	want := Point{X: 10, Y: 1}
	eps := float32(1e-6)
	if math.Abs(float64(got.X-want.X)) > math.Abs(float64(eps)) || math.Abs(float64(got.Y-want.Y)) > math.Abs(float64(eps)) {
		t.Errorf("Translate(10,0).Multiply(Rotate(90)).TransformPoint(%v) = %v, want %v", p, got, want)
	}
}

func TestChainMethods(t *testing.T) {
	// Chain methods apply in local space: Translate(10,0).Rotate(90) means
	// rotate first, then translate.
	// (1,0) -> rotate 90 clockwise -> (0,1) -> translate (10,0) -> (10,1)
	tr := Translate(10, 0).Rotate(90)
	p := Point{X: 1, Y: 0}
	got := tr.TransformPoint(p)
	want := Point{X: 10, Y: 1}
	eps := float32(1e-6)
	if math.Abs(float64(got.X-want.X)) > math.Abs(float64(eps)) || math.Abs(float64(got.Y-want.Y)) > math.Abs(float64(eps)) {
		t.Errorf("chain TransformPoint(%v) = %v, want %v", p, got, want)
	}
}

func TestTransformMaxScale(t *testing.T) {
	for _, tc := range []struct {
		transform Transform
		want      float32
	}{
		{Identity(), 1}, {Translate(100, 200), 1}, {Rotate(37), 1},
		{Rotate(37).Scale(-2, 3), 3}, {Transform{A11: 1, A12: 1, A22: 1}, 1.618034},
		{Transform{}, 0}, {Transform{A11: float32(math.Inf(1))}, 0},
		{Transform{A11: float32(math.NaN())}, 0},
	} {
		if got := tc.transform.MaxScale(); math.Abs(float64(got-tc.want)) > 1e-6 {
			t.Fatalf("%+v: %v != %v", tc.transform, got, tc.want)
		}
	}
}
