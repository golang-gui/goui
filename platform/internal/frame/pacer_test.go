package frame

import (
	"math"
	"testing"
	"time"
)

func TestReferenceIntervals(t *testing.T) {
	for _, hz := range []float64{0.5, 1, 59.94, 60, 90, 120, 144, 240} {
		want := time.Duration(float64(time.Second) / hz)
		if Interval(hz) != want {
			t.Fatalf("%vHz 周期错误：%v", hz, Interval(hz))
		}
	}
	for _, hz := range []float64{0, -1, math.NaN(), math.Inf(1), math.SmallestNonzeroFloat64, 1e20} {
		if Interval(hz) != time.Second/60 {
			t.Fatal("未知原生频率未使用兼容周期")
		}
	}
}

func TestPacerCadenceAndLifecycle(t *testing.T) {
	now := time.Unix(100, 0)
	var posts, wakes []func()
	var delays []time.Duration
	p := Pacer{now: func() time.Time { return now }, after: func(d time.Duration, fn func()) func() {
		delays, wakes = append(delays, d), append(wakes, fn)
		return func() {}
	}}
	post := func(fn func()) { posts = append(posts, fn) }
	paints := 0
	draw := func() { paints++ }
	period := Interval(120)
	p.Request(period, post, draw)
	p.Request(period, post, draw)
	if len(posts) != 1 || len(wakes) != 0 {
		t.Fatal("空闲首帧未立即预约或重复请求未合并")
	}
	posts[0]()
	p.Painted(period)
	anchor := now
	p.Request(period, post, draw)
	if len(wakes) != 1 || delays[0] != period {
		t.Fatal("续帧周期错误")
	}
	now = now.Add(period + time.Millisecond)
	wakes[0]()
	posts[1]()
	p.Painted(period)
	if p.next != anchor.Add(2*period) {
		t.Fatal("调度延迟累积到下一周期")
	}
	now = anchor.Add(8*period + time.Millisecond)
	p.Painted(period)
	if p.next != anchor.Add(9*period) {
		t.Fatal("慢帧未跳过过期周期")
	}
	p.Request(period, post, draw)
	wakes[1]() // 已投递但还没消费。
	p.Reset()
	posts[2]()
	if paints != 2 {
		t.Fatal("隐藏/销毁后的迟到任务仍绘制")
	}
	p.Request(Interval(240), post, draw)
	posts[3]()
	p.Painted(Interval(240))
	if paints != 3 || p.next != now.Add(Interval(240)) {
		t.Fatal("恢复或刷新率变化未重建节奏")
	}
	p.Request(Interval(240), post, draw)
	wakes[2]()
	p.Painted(Interval(240)) // 曝光提前满足请求。
	posts[4]()
	if paints != 3 {
		t.Fatal("曝光后仍消费重复预约")
	}
}
