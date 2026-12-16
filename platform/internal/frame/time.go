package frame

import "time"

// Sample maps a native frame stamp using the age measured on its own clock.
// Add preserves the monotonic reading in now, unlike constructing a Unix time.
func Sample(now time.Time, stamp, nativeNow int64) time.Time {
	if stamp <= 0 || stamp > nativeNow {
		return time.Time{}
	}
	return now.Add(-time.Duration(nativeNow - stamp))
}
