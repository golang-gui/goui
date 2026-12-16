package android

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/golang-gui/goui/platform/common"
)

func TestClipboardRepresentations(t *testing.T) {
	var d common.ClipboardData
	d.SetBytes(common.ClipboardHTML, []byte("<b>中文</b>"))
	if !errors.Is(validateClip(d), common.ErrUnsupported) {
		t.Fatal("HTML 缺少纯文本时不应发布")
	}
	d.SetText("")
	if err := validateClip(d); err != nil {
		t.Fatal("显式的空文本也属于有效表示", err)
	}
	d.SetBytes("application/vnd.example", nil)
	if err := validateClip(d); err != nil || !slices.Equal(streamFormats(d.Formats()), []string{"application/vnd.example"}) {
		t.Fatal("第三种表示应通过 URI 发布", err)
	}
	var text common.ClipboardData
	text.SetText("OK")
	if err := validateClip(text); err != nil {
		t.Fatal(err)
	}
	text.SetBytes("image/png", nil)
	if err := validateClip(text); err != nil || !slices.Equal(streamFormats(text.Formats()), []string{"image/png"}) {
		t.Fatal("图片应通过 URI 发布", err)
	}
	if validateClipboardHTML(make([]byte, (800<<10)+1)) == nil {
		t.Fatal("超出原生 HTML 上限")
	}
}

func TestClipboardReadMissingRepresentation(t *testing.T) {
	var data common.ClipboardData
	if err := validateClipRead(data); err != nil {
		t.Fatal("缺少请求格式应返回空数据", err)
	}
	data.SetBytes(common.ClipboardHTML, []byte{0})
	if validateClipRead(data) == nil {
		t.Fatal("非法表示不能当作缺失处理")
	}
}

func TestClipboardStoreImmutableItems(t *testing.T) {
	cache := t.TempDir()
	var d common.ClipboardData
	d.SetText("fallback")
	d.SetBytes(common.ClipboardHTML, []byte("<b>fallback</b>"))
	d.SetBytes("application/example", []byte{0, 255, 0})
	d.SetBytes("image/png", []byte{1, 2})
	d.SetBytes("application/zero", nil)
	names := streamFormats(d.Formats())
	if !slices.Equal(names, []string{"image/png", "application/example", "application/zero"}) {
		t.Fatal(names)
	}
	first, err := publishClip(cache, d, names)
	if err != nil {
		t.Fatal(err)
	}
	d.SetBytes("application/example", []byte{5})
	second, err := publishClip(cache, d, names)
	if err != nil || first == second {
		t.Fatal("复制没有创建独立 URI", err)
	}
	root := filepath.Join(cache, clipDirectory)
	check := func(token, name string, want []byte) {
		t.Helper()
		got, err := os.ReadFile(filepath.Join(root, token, name))
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("%s 读取为 %x，错误 %v", name, got, err)
		}
	}
	check(first, "types", []byte("image/png\napplication/example\napplication/zero"))
	check(first, "1", []byte{0, 255, 0})
	check(first, "2", nil)
	check(second, "1", []byte{5})
	if _, err := publishClip(cache, d, []string{"image/png", "application/missing"}); err == nil {
		t.Fatal("未完整写入就发布了快照")
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 2 {
		t.Fatal("失败后残留临时数据", err)
	}
	old := time.Now().Add(-clipLifetime - time.Minute)
	if err := os.Chtimes(filepath.Join(root, first), old, old); err != nil {
		t.Fatal(err)
	}
	if err := makeClipRoom(root, 0, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, first)); !os.IsNotExist(err) {
		t.Fatal("未清理过期数据")
	}
	check(second, "1", []byte{5})
}

func TestClipboardCacheLimits(t *testing.T) {
	for _, tc := range []struct {
		name     string
		count    int
		size     int64
		incoming int64
	}{
		{"entries", clipCacheEntries, 0, 0},
		{"bytes", 2, common.MaxClipboardDataBytes, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			now := time.Now()
			for i := 0; i < tc.count; i++ {
				dir := filepath.Join(root, fmt.Sprintf("%032x", tc.count-i))
				if err := os.Mkdir(dir, 0700); err != nil {
					t.Fatal(err)
				}
				path := filepath.Join(dir, "0")
				if err := os.WriteFile(path, nil, 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Truncate(path, tc.size); err != nil {
					t.Fatal(err)
				}
				stamp := now.Add(-time.Duration(tc.count-i) * time.Minute)
				if err := os.Chtimes(dir, stamp, stamp); err != nil {
					t.Fatal(err)
				}
			}
			if err := makeClipRoom(root, tc.incoming, now); err != nil {
				t.Fatal(err)
			}
			if entries, err := os.ReadDir(root); err != nil || len(entries) != tc.count-1 {
				t.Fatal("缓存清理数量错误", err)
			}
			if _, err := os.Stat(filepath.Join(root, fmt.Sprintf("%032x", tc.count))); !os.IsNotExist(err) {
				t.Fatal("应优先清理最早发布的快照")
			}
		})
	}
}

func TestClipboardStreamBounds(t *testing.T) {
	for _, tc := range []struct {
		size  int64
		limit int
		ok    bool
	}{
		{-1, 3, true}, {-1, 2, false}, {3, 3, true}, {4, 5, false}, {0, 0, true}, {-2, 3, false}, {2, 1, false},
	} {
		got, err := readRepresentation(bytes.NewReader([]byte{1, 0, 2}), tc.size, tc.limit)
		if tc.ok != (err == nil) || tc.ok && tc.size != 0 && !bytes.Equal(got, []byte{1, 0, 2}) {
			t.Fatalf("流边界 %+v：%x %v", tc, got, err)
		}
	}
}

func TestClipboardReadShutdown(t *testing.T) {
	var reads clipboardReads
	calls := 0
	q, ctx := reads.start(func(func()) {}, func(d common.ClipboardData, err error) {
		calls++
		if len(d.Formats()) != 0 || !errors.Is(err, common.ErrUnavailable) {
			t.Fatal("退出时返回了部分数据或错误不符", err)
		}
		reads.close()
	})
	reads.close()
	reads.finish(q, common.ClipboardData{}, nil)
	if calls != 1 || ctx.Err() == nil || len(reads.pending) != 0 {
		t.Fatal("退出后有重复回调或任务残留")
	}
}
