package gui

import (
	"math"
	"time"
)

// ScrollInertiaParams adjusts locally simulated scroll inertia. Zero,
// negative and non-finite fields restore 1. Changes apply to the next release;
// they do not affect direct dragging, wheel target transitions or OS-delivered momentum.
type ScrollInertiaParams struct {
	// VelocityScale multiplies the estimated release velocity. The result is
	// checked against the start threshold and limited again to the maximum speed.
	VelocityScale float32
	// DecelerationScale multiplies the platform preset's friction (Android)
	// or exponential decay rate (iOS and desktop). Smaller values coast longer.
	DecelerationScale float32
}

func (o ScrollInertiaParams) normalized() ScrollInertiaParams {
	for _, value := range []*float32{&o.VelocityScale, &o.DecelerationScale} {
		if *value <= 0 || math.IsNaN(float64(*value)) || math.IsInf(float64(*value), 0) {
			*value = 1
		}
	}
	return o
}

// touchInertiaCurve describes displacement per unit of initial velocity, in
// seconds. Both axes share a clock; clipping one axis never retimes the other.
type touchInertiaCurve struct {
	duration  time.Duration
	decayRate float64 // zero selects the Android spline
}

const androidFlingDecelerationRate = 2.3582018154259448 // log(0.78) / log(0.9)

func newTouchInertiaCurve(goos string, speed, decelerationScale float64) touchInertiaCurve {
	if speed < scrollInertiaMinSpeed || math.IsNaN(speed) || math.IsInf(speed, 0) {
		return touchInertiaCurve{}
	}
	curve := touchInertiaCurve{decayRate: 6 * decelerationScale}
	var seconds float64
	switch goos {
	case "android":
		// Android 15's OverScroller uses a cubic spline with velocity-dependent
		// duration and distance. Express its coefficients in DIP so device
		// density is not applied a second time.
		// https://android.googlesource.com/platform/frameworks/base/+/android-15.0.0_r1/core/java/android/widget/OverScroller.java#583
		const friction = 0.015
		const inflexion = 0.35
		const physicalCoefficient = 9.80665 * 39.37 * 160 * 0.84
		referenceVelocity := friction * decelerationScale * physicalCoefficient / inflexion
		seconds = math.Pow(speed/referenceVelocity, 1/(androidFlingDecelerationRate-1))
		curve.decayRate = 0
	case "ios":
		// UIScrollView's normal deceleration rate is 0.998 per millisecond.
		curve.decayRate = -1000 * math.Log(0.998) * decelerationScale
	}
	if curve.decayRate != 0 {
		seconds = math.Log(speed/scrollInertiaStopSpeed) / curve.decayRate
	}
	if seconds <= 0 || math.IsInf(seconds, 0) || seconds >= float64(math.MaxInt64)/float64(time.Second) {
		return touchInertiaCurve{}
	}
	curve.duration = time.Duration(seconds * float64(time.Second))
	return curve
}

func (c touchInertiaCurve) distance(elapsed time.Duration) float64 {
	if c.duration <= 0 {
		return 0
	}
	seconds := min(max(elapsed, 0), c.duration).Seconds()
	if c.decayRate != 0 {
		return -math.Expm1(-c.decayRate*seconds) / c.decayRate
	}
	u := seconds / c.duration.Seconds()
	if u <= 0 {
		return 0
	}
	if u >= 1 {
		return 0.35 * c.duration.Seconds()
	}
	// OverScroller's control points are (0.175, 0.5) and (0.35, 1).
	// Their time coordinate is x(q) = 0.525q + 0.475q^3, with a strictly
	// positive derivative. Starting at 1, Newton's method converges from
	// above; eight iterations resolve the entire [0,1] interval. Evaluate
	// the continuous spline instead of quantizing time into a lookup table.
	q := 1.0
	for range 8 {
		q -= (q*(0.525+0.475*q*q) - u) / (0.525 + 1.425*q*q)
	}
	position := q * (1.5 - 0.5*q*q)
	return 0.35 * c.duration.Seconds() * position
}
