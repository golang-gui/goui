package android

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/golang-gui/goui/platform/common"
)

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
