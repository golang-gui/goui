package gui

import (
	"math"
	"time"
)

// touchInertiaCurve describes displacement per unit of initial velocity, in
// seconds. Both axes share a clock; clipping one axis never retimes the other.
type touchInertiaCurve struct {
	duration  time.Duration
	decayRate float64 // zero selects the finite Android-style curve
}

const androidFlingDecelerationRate = 2.3582018154259448 // log(0.78) / log(0.9)

func newTouchInertiaCurve(goos string, speed float64) touchInertiaCurve {
	if speed < scrollInertiaMinSpeed || math.IsNaN(speed) || math.IsInf(speed, 0) {
		return touchInertiaCurve{}
	}
	curve := touchInertiaCurve{decayRate: 6}
	var seconds float64
	switch goos {
	case "android":
		// Flutter 3.29.0's ClampingScrollSimulation approximates OverScroller
		// with an analytical curve. These coefficients use logical pixels;
		// device density must not be applied a second time.
		// https://github.com/flutter/flutter/blob/3.29.0/packages/flutter/lib/src/widgets/scroll_simulation.dart#L134
		const friction = 0.015
		const inflexion = 0.35
		const physicalCoefficient = 9.80665 * 39.37 * 160 * 0.84
		referenceVelocity := friction * physicalCoefficient / inflexion
		seconds = androidFlingDecelerationRate * inflexion * math.Pow(speed/referenceVelocity, 1/(androidFlingDecelerationRate-1))
		curve.decayRate = 0
	case "ios":
		// UIScrollView's normal deceleration rate is 0.998 per millisecond.
		curve.decayRate = -1000 * math.Log(0.998)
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
	return c.duration.Seconds() / androidFlingDecelerationRate * -math.Expm1(androidFlingDecelerationRate*math.Log1p(-u))
}
