// Package frame implements one-shot compatibility pacing for native paint
// notifications. Native display callbacks remain owned by their backends.
package frame

import "time"

// Pacer coalesces paint requests on the platform thread. post must be safe to
// call from a timer goroutine; paint and all Pacer methods run on that thread.
// Its zero value is ready to use. Do not copy a Pacer after first use.
type Pacer struct {
	pending bool
	version uint64
	period  time.Duration
	next    time.Time
	stop    func()
	now     func() time.Time
	after   func(time.Duration, func()) func()
}

// Interval converts a native reference frequency to a compatibility period.
// Unknown frequencies use 60 Hz; this is scheduling policy, not a native fact.
func Interval(hz float64) time.Duration {
	period := float64(time.Second) / hz
	if !(hz > 0) || period < 1 || period >= 1<<63 {
		return time.Second / 60
	}
	return time.Duration(period)
}

func (p *Pacer) clock() time.Time {
	if p.now != nil {
		return p.now()
	}
	return time.Now()
}

// Request schedules one notification, without drawing or blocking the caller.
func (p *Pacer) Request(period time.Duration, post func(func()), paint func()) {
	if period <= 0 {
		period = Interval(0)
	}
	if p.period != period {
		p.Reset()
		p.period = period
	}
	if p.pending {
		return
	}
	p.pending = true
	version := p.version
	deliver := func() {
		if !p.pending || p.version != version {
			return
		}
		p.pending, p.stop = false, nil
		paint()
	}
	delay := p.next.Sub(p.clock())
	if delay <= 0 {
		post(deliver)
		return
	}
	wake := func() { post(deliver) }
	if p.after != nil {
		p.stop = p.after(delay, wake)
	} else {
		timer := time.AfterFunc(delay, wake)
		p.stop = func() { timer.Stop() }
	}
}

// Painted consumes a queued request, including when an earlier native exposure
// supplies the paint. Late frames skip elapsed periods instead of catching up.
func (p *Pacer) Painted(period time.Duration) {
	p.cancel()
	if period <= 0 {
		period = Interval(0)
	}
	now := p.clock()
	if p.period != period || p.next.IsZero() {
		p.period, p.next = period, now.Add(period)
	} else if !p.next.After(now) {
		p.next = p.next.Add((now.Sub(p.next)/period + 1) * period)
	}
}

// Reset invalidates even a timer notification already posted to the event loop.
func (p *Pacer) Reset() {
	p.cancel()
	p.next = time.Time{}
}

func (p *Pacer) cancel() {
	p.version++
	p.pending = false
	if p.stop != nil {
		p.stop()
		p.stop = nil
	}
}
