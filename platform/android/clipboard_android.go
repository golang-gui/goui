package android

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/golang-gui/goui/platform/android/libs/jni"
	"github.com/golang-gui/goui/platform/android/sdk"
	"github.com/golang-gui/goui/platform/common"
	"github.com/golang-gui/goui/platform/internal/androidruntime"

	"golang.org/x/sys/unix"
)

type clipboard struct{ platform *Platform }

func (p *Platform) NewClipboard() (common.Clipboard, error) {
	if p.destroyed {
		return nil, common.ErrUnavailable
	}
	return clipboard{p}, nil
}

// Resolve the current Activity for each operation. Neither JNI references nor
// a JNIEnv escape into the callback, which may tear down the application.
func (c clipboard) withManager(fn func(jni.Env, sdk.ClipboardManager) error) error {
	if c.platform.destroyed || androidApplication.activity == nil {
		return common.ErrUnavailable
	}
	env, err := androidruntime.Environment()
	if err != nil {
		return err
	}
	if err = sdk.InitClipboard(env); err != nil {
		return err
	}
	if env.PushLocalFrame(48) != jni.OK {
		if err = env.Exception(); err != nil {
			return err
		}
		return common.ErrUnavailable
	}
	defer env.PopLocalFrame(0)
	service, err := sdk.Context(androidApplication.activity.object).GetSystemService(env, "clipboard")
	if err != nil {
		return err
	}
	if service == 0 {
		return common.ErrUnavailable
	}
	return fn(env, sdk.ClipboardManager(service))
}

func (c clipboard) SetText(text string) error {
	var data common.ClipboardData
	data.SetText(text)
	return c.SetData(data)
}

func (c clipboard) SetData(data common.ClipboardData) error {
	if err := validateClip(data); err != nil {
		return err
	}
	text, hasText := data.Text()
	html, rich := data.Bytes(common.ClipboardHTML)
	if err := validateClipboardHTML(html); err != nil {
		return err
	}
	return c.withManager(func(env jni.Env, m sdk.ClipboardManager) error {
		var clip sdk.ClipData
		var err error
		names := data.Formats()
		if streams := streamFormats(names); len(streams) > 0 {
			if err = sdk.InitContentResolver(env); err != nil {
				return err
			}
			activity := androidApplication.activity.object
			pkg, err := sdk.Context(activity).GetPackageName(env)
			if err != nil {
				return err
			}
			if pkg == "" {
				return common.ErrUnavailable
			}
			cache, err := activityCacheDirectory(env, activity)
			if err != nil {
				return err
			}
			token, err := publishClip(cache, data, streams)
			if err != nil {
				return err
			}
			// Until submission, no consumer can have acquired this URI.
			submitted := false
			defer func() {
				if !submitted {
					_ = os.RemoveAll(filepath.Join(cache, clipDirectory, token))
				}
			}()
			uri, err := sdk.ParseURI(env, "content://"+pkg+".goui.clipboard/v1/"+token)
			if err != nil {
				return err
			}
			if uri == 0 {
				return common.ErrUnavailable
			}
			var plain, markup *string
			if hasText {
				plain = &text
			}
			if rich {
				s := string(html)
				markup = &s
			}
			clip, err = sdk.NewURIClip(env, names, plain, markup, uri)
			if err != nil {
				return err
			}
			if clip == 0 {
				return common.ErrUnavailable
			}
			submitted = true
		} else if rich {
			clip, err = sdk.NewHTMLText(env, text, string(html))
		} else {
			clip, err = sdk.NewPlainText(env, text)
		}
		if err != nil {
			return err
		}
		if clip == 0 {
			return common.ErrUnavailable
		}
		return m.SetPrimaryClip(env, clip)
	})
}

func (c clipboard) RequestText(callback func(string, error)) {
	c.RequestData([]string{common.ClipboardText}, func(data common.ClipboardData, err error) {
		text, _ := data.Text()
		callback(text, err)
	})
}

func (c clipboard) RequestData(formats []string, callback func(common.ClipboardData, error)) {
	var data common.ClipboardData
	names, err := common.ClipboardFormats(formats)
	async := false
	if err == nil {
		err = c.withManager(func(env jni.Env, m sdk.ClipboardManager) error {
			clip, err := m.GetPrimaryClip(env)
			if err != nil || clip == 0 {
				return err
			}
			item, err := clip.FirstItem(env)
			if err != nil || item == 0 {
				return err
			}
			// newHtmlText advertises only text/html even though its item
			// also carries plain text. Inspect the item, not the description.
			remaining := common.MaxClipboardDataBytes
			for _, name := range names {
				var value jni.Object
				switch name {
				case common.ClipboardText:
					value, err = item.Text(env)
				case common.ClipboardHTML:
					value, err = item.HTMLText(env)
				default:
					continue
				}
				if err != nil {
					return err
				}
				if value == 0 {
					continue
				}
				if int(env.GetStringLength(value)) > remaining {
					return errors.New("clipboard: data exceeds size limit")
				}
				text := env.String(value)
				if err = env.Exception(); err != nil {
					return err
				}
				remaining -= len(text)
				if remaining < 0 {
					return errors.New("clipboard: data exceeds size limit")
				}
				data.SetBytes(name, []byte(text))
			}
			if err := validateClipRead(data); err != nil {
				return err
			}
			streams := streamFormats(names)
			if len(streams) == 0 {
				return nil
			}
			uri, err := item.URI(env)
			if err != nil || uri == 0 {
				return err
			}
			if err = sdk.InitContentResolver(env); err != nil {
				return err
			}
			scheme, err := uri.Scheme(env)
			if err != nil || scheme != "content" {
				return err
			}
			stamp, err := clip.Timestamp(env)
			if err != nil {
				return err
			}
			err = c.readStreams(env, uri, stamp, streams, data, remaining, callback)
			async = err == nil
			return err
		})
	}
	if err != nil {
		data = common.ClipboardData{}
	}
	if !async {
		callback(data, err)
	}
}

// ClipData.Item requires an explicit plain representation for HTML.
func validateClip(data common.ClipboardData) error {
	if err := data.Validate(); err != nil {
		return err
	}
	names := data.Formats()
	if slices.Contains(names, common.ClipboardHTML) && !slices.Contains(names, common.ClipboardText) {
		return common.ErrUnsupported
	}
	return nil
}

// ClipData.Item documents an 800 KB HTML limit. Bound the UTF-8 fragment
// before JNI conversion. The shared Binder buffer can still reject a smaller
// transaction, including its plain representation.
func validateClipboardHTML(html []byte) error {
	if len(html) > 800<<10 {
		return errors.New("clipboard: HTML exceeds Android item size limit")
	}
	return nil
}

// A valid item can have none of the requested representations. In
// particular a plain text item has no HTML representation.
func validateClipRead(data common.ClipboardData) error {
	if len(data.Formats()) == 0 {
		return nil
	}
	return data.Validate()
}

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

// The provider can be started without an Activity or a Go runtime. Each URI
// names a private immutable directory, published only after the last write.
const (
	clipDirectory    = "goui-clipboard-v1"
	clipLifetime     = 24 * time.Hour
	clipCacheBytes   = 2 * common.MaxClipboardDataBytes
	clipCacheEntries = 64
)

func streamFormats(names []string) []string {
	var streams []string
	for _, name := range names {
		if name != common.ClipboardText && name != common.ClipboardHTML {
			streams = append(streams, name)
		}
	}
	// An untyped open should yield a usable image when available.
	sort.SliceStable(streams, func(i, j int) bool {
		return strings.HasPrefix(streams[i], "image/") && !strings.HasPrefix(streams[j], "image/")
	})
	return streams
}

func publishClip(cache string, data common.ClipboardData, names []string) (string, error) {
	root := filepath.Join(cache, clipDirectory)
	if err := os.MkdirAll(root, 0700); err != nil {
		return "", err
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", err
	}
	token := hex.EncodeToString(id[:])
	stage := filepath.Join(root, "."+token)
	if err := os.Mkdir(stage, 0700); err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	var total int64
	for i, name := range names {
		value, ok := data.Bytes(name)
		if !ok {
			return "", errors.New("clipboard: missing stream representation")
		}
		total += int64(len(value))
		if err := os.WriteFile(filepath.Join(stage, strconv.Itoa(i)), value, 0600); err != nil {
			return "", err
		}
	}
	if err := os.WriteFile(filepath.Join(stage, "types"), []byte(strings.Join(names, "\n")), 0600); err != nil {
		return "", err
	}
	if err := makeClipRoom(root, total, time.Now()); err != nil {
		return "", err
	}
	if err := os.Rename(stage, filepath.Join(root, token)); err != nil {
		return "", err
	}
	return token, nil
}

// Writers are serialized on the UI thread. Keep the latest offer during
// replacement, including when submitting its successor fails.
func makeClipRoom(root string, incoming int64, now time.Time) error {
	type entry struct {
		path     string
		modified time.Time
		size     int64
	}
	dirs, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	var entries []entry
	total := incoming
	for _, dir := range dirs {
		name := dir.Name()
		if !dir.IsDir() || len(strings.TrimPrefix(name, ".")) != 32 {
			continue
		}
		info, err := dir.Info()
		if err != nil {
			return err
		}
		path := filepath.Join(root, name)
		if now.Sub(info.ModTime()) >= clipLifetime {
			if err := os.RemoveAll(path); err != nil {
				return err
			}
			continue
		}
		if strings.HasPrefix(name, ".") {
			continue
		}
		files, err := os.ReadDir(path)
		if err != nil {
			return err
		}
		var size int64
		for _, f := range files {
			if f.Name() == "types" {
				continue
			}
			fi, err := f.Info()
			if err != nil {
				return err
			}
			size += fi.Size()
		}
		entries = append(entries, entry{path, info.ModTime(), size})
		total += size
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].modified.Before(entries[j].modified) })
	for len(entries) >= clipCacheEntries || total > clipCacheBytes {
		if len(entries) < 2 {
			return errors.New("clipboard: cache full")
		}
		if err := os.RemoveAll(entries[0].path); err != nil {
			return err
		}
		total -= entries[0].size
		entries = entries[1:]
	}
	return nil
}
