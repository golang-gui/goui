package android

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/golang-gui/goui/platform/common"
)

// Requests are admitted and completed only on the owning loop. Worker
// results and timers can race with shutdown but never call user code.
type clipboardReads struct {
	closed  bool
	pending map[*clipboardRequest]struct{}
}
type clipboardRequest struct {
	cancel   context.CancelFunc
	timer    *time.Timer
	callback func(common.ClipboardData, error)
}

func (r *clipboardReads) start(post func(func()), callback func(common.ClipboardData, error)) (*clipboardRequest, context.Context) {
	ctx, cancel := context.WithCancel(context.Background())
	q := &clipboardRequest{cancel: cancel, callback: callback}
	if r.pending == nil {
		r.pending = make(map[*clipboardRequest]struct{})
	}
	r.pending[q] = struct{}{}
	q.timer = time.AfterFunc(5*time.Second, func() {
		cancel()
		post(func() { r.finish(q, common.ClipboardData{}, common.ErrClipboardTimeout) })
	})
	return q, ctx
}

func (r *clipboardReads) finish(q *clipboardRequest, data common.ClipboardData, err error) {
	if _, ok := r.pending[q]; !ok {
		return
	}
	delete(r.pending, q)
	q.timer.Stop()
	q.cancel()
	if err != nil {
		data = common.ClipboardData{}
	}
	fn := q.callback
	q.callback = nil
	fn(data, err)
}

func (r *clipboardReads) close() {
	r.closed = true
	for q := range r.pending {
		r.finish(q, common.ClipboardData{}, common.ErrUnavailable)
	}
}

func readRepresentation(reader io.Reader, length int64, remaining int) ([]byte, error) {
	if length < -1 || length > int64(remaining) {
		return nil, errors.New("clipboard: invalid stream length")
	}
	if length >= 0 {
		b := make([]byte, int(length))
		if _, err := io.ReadFull(reader, b); err != nil {
			return nil, err
		}
		return b, nil
	}
	b, err := io.ReadAll(io.LimitReader(reader, int64(remaining)+1))
	if err != nil {
		return nil, err
	}
	if len(b) > remaining {
		return nil, errors.New("clipboard: data exceeds size limit")
	}
	return b, nil
}
