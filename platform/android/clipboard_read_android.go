package android

import (
	"context"
	"fmt"
	"os"
	"runtime"

	"github.com/golang-gui/goui/platform/android/libs/jni"
	"github.com/golang-gui/goui/platform/android/sdk"
	"github.com/golang-gui/goui/platform/common"
	"github.com/golang-gui/goui/platform/internal/androidruntime"
	"golang.org/x/sys/unix"
)

// A foreign provider can stall even a metadata query. Bound the number of
// attached workers independently of the number of outstanding callbacks.
var clipboardWorkers = make(chan struct{}, 4)

func (c clipboard) readStreams(env jni.Env, uri sdk.URI, stamp int64, names []string, data common.ClipboardData, remaining int, callback func(common.ClipboardData, error)) error {
	l := c.platform.loop
	if l == nil || l.reads.closed {
		return common.ErrUnavailable
	}
	app, err := sdk.Context(androidApplication.activity.object).GetApplicationContext(env)
	if err != nil {
		return err
	}
	if app == 0 {
		return common.ErrUnavailable
	}
	select {
	case clipboardWorkers <- struct{}{}:
	default:
		return common.ErrUnavailable
	}
	appRef := env.NewGlobalRef(jni.Object(app))
	if err = env.Exception(); err != nil || appRef == 0 {
		<-clipboardWorkers
		if err != nil {
			return err
		}
		return common.ErrUnavailable
	}
	uriRef := env.NewGlobalRef(jni.Object(uri))
	if err = env.Exception(); err != nil || uriRef == 0 {
		env.DeleteGlobalRef(appRef)
		<-clipboardWorkers
		if err != nil {
			return err
		}
		return common.ErrUnavailable
	}
	q, ctx := l.reads.start(l.Post, callback)
	go func() {
		err := clipboardThread(func(worker jni.Env) error {
			defer worker.DeleteGlobalRef(appRef)
			defer worker.DeleteGlobalRef(uriRef)
			if worker.PushLocalFrame(32) != jni.OK {
				if err := worker.Exception(); err != nil {
					return err
				}
				return common.ErrUnavailable
			}
			defer worker.PopLocalFrame(0)
			return fetchStreams(ctx, worker, sdk.Context(appRef), sdk.URI(uriRef), names, &data, remaining)
		})
		<-clipboardWorkers
		l.Post(func() {
			if _, active := l.reads.pending[q]; !active {
				return
			}
			if ctx.Err() != nil {
				err = common.ErrClipboardTimeout
			} else if stamp > 0 {
				check := c.withManager(func(env jni.Env, m sdk.ClipboardManager) error {
					now, e := m.PrimaryTimestamp(env)
					if e == nil && now > 0 && now != stamp {
						return common.ErrClipboardChanged
					}
					return e
				})
				if check != nil {
					err = check
				}
			}
			l.reads.finish(q, data, err)
		})
	}()
	return nil
}

func clipboardThread(fn func(jni.Env) error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer androidruntime.EnterThread()()
	env, err := androidruntime.Environment()
	if err != nil {
		return err
	}
	return fn(env)
}

func fetchStreams(ctx context.Context, env jni.Env, app sdk.Context, uri sdk.URI, names []string, data *common.ClipboardData, remaining int) error {
	authority, err := uri.Authority(env)
	if err != nil {
		return err
	}
	pkg, err := app.GetPackageName(env)
	if err != nil {
		return err
	}
	// Never use the receiving application's ambient permissions to open an
	// unrelated private resource supplied by a clipboard sender.
	if authority != pkg+".goui.clipboard" {
		status, err := app.CheckURIPermission(env, uri, int32(os.Getpid()), int32(os.Getuid()), sdk.GrantReadURIPermission)
		if err != nil {
			return err
		}
		if status != 0 {
			return fmt.Errorf("clipboard: URI has no read grant")
		}
	}
	resolver, err := app.GetContentResolver(env)
	if err != nil {
		return err
	}
	if resolver == 0 {
		return common.ErrUnavailable
	}
	primary, err := resolver.GetType(env, uri)
	if err != nil {
		return err
	}
	signal, err := sdk.NewCancellationSignal(env)
	if err != nil {
		return err
	}
	if signal == 0 {
		return common.ErrUnavailable
	}
	ref := env.NewGlobalRef(jni.Object(signal))
	if err := env.Exception(); err != nil {
		return err
	}
	if ref == 0 {
		return common.ErrUnavailable
	}
	defer env.DeleteGlobalRef(ref)
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(done)
		_ = clipboardThread(func(worker jni.Env) error { return sdk.CancellationSignal(ref).Cancel(worker) })
	})
	defer func() {
		if !stop() {
			<-done
		}
	}()
	for _, name := range names {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if name != primary {
			ok, err := resolver.HasStreamType(env, uri, name)
			if err != nil {
				return err
			}
			if !ok {
				continue
			}
		}
		asset, err := resolver.OpenTypedAsset(env, uri, name, signal)
		if err != nil {
			return err
		}
		if asset == 0 {
			return common.ErrUnavailable
		}
		value, err := readAsset(ctx, env, asset, remaining)
		if err != nil {
			return err
		}
		remaining -= len(value)
		data.SetBytes(name, value)
	}
	return validateClipRead(*data)
}

func readAsset(ctx context.Context, env jni.Env, a sdk.AssetFileDescriptor, remaining int) ([]byte, error) {
	defer env.DeleteLocalRef(jni.Object(a))
	fd, offset, length, err := a.Detach(env)
	closeErr := a.Close(env)
	if err != nil {
		return nil, err
	}
	if fd < 0 {
		return nil, common.ErrUnavailable
	}
	if err := unix.SetNonblock(int(fd), true); err != nil {
		unix.Close(int(fd))
		return nil, err
	}
	f := os.NewFile(uintptr(fd), "clipboard")
	defer f.Close()
	if closeErr != nil {
		return nil, closeErr
	}
	stop := context.AfterFunc(ctx, func() { f.Close() })
	defer stop()
	if offset != 0 {
		if _, err = f.Seek(offset, 0); err != nil {
			return nil, err
		}
	}
	return readRepresentation(f, length, remaining)
}
