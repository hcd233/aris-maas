package agent

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/hcd233/aris-maas/internal/client/agent/native"
	"github.com/hcd233/aris-maas/internal/common/constant"
)

func (c *Catalog) watchTool(ctx context.Context, name string, tool *toolCatalog, ready chan struct{}) error {
	provider, ok := harnesses[name](constant.EmptyString).(interface{ SessionRoot() string })
	if !ok {
		close(ready)
		return nil
	}
	signal := func(path string) {
		if ready != nil {
			close(ready)
			ready = nil
			return
		}
		c.mu.Lock()
		for id, wake := range tool.observers {
			if file := tool.targets[id].File; path != constant.EmptyString && file != constant.EmptyString && path != file {
				continue
			}
			select {
			case wake <- struct{}{}:
			default:
			}
		}
		c.mu.Unlock()
		select {
		case tool.changes <- struct{}{}:
		default:
		}
	}
	for {
		if err := WatchSessions(ctx, provider.SessionRoot(), signal); ctx.Err() != nil {
			return ctx.Err()
		} else if err == nil {
			return nil
		}
		signal(constant.EmptyString)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Minute):
		}
	}
}

func trustedDir(path string) bool {
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() {
		return false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Geteuid()
}

// WatchSessions 只将文件事件作为重读提示；空路径表示已挂好目录监听，需要校准索引。
func WatchSessions(ctx context.Context, root string, changed func(string)) error {
	parent := filepath.Dir(root)
	if !filepath.IsAbs(root) || parent == constant.AgentWatchRoot {
		return native.ErrTargetChanged
	}
	// 初次安装时连会话根的父目录都可能不存在。只探测该路径，不监听用户主目录。
	if _, err := os.Lstat(parent); errors.Is(err, fs.ErrNotExist) {
		changed(constant.EmptyString)
		for errors.Is(err, fs.ErrNotExist) {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(constant.AgentWatchRetry):
			}
			_, err = os.Lstat(parent)
		}
	}
	physical, err := filepath.EvalSymlinks(parent)
	if err != nil || physical != parent || !trustedDir(parent) {
		return native.ErrTargetChanged
	}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := watchTree(ctx, root, changed); err != nil {
			return err
		}
	}
}

func watchTree(ctx context.Context, root string, changed func(string)) error {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer watcher.Close() //nolint:errcheck // 只读监听已退出，不重用描述符。
	// 只在父目录留一个哨兵，覆盖会话根晚创建和被整体替换。
	if err := watcher.Add(filepath.Dir(root)); err != nil {
		return err
	}
	dirs := map[string]bool{}
	add := watchDirectory(ctx, watcher, dirs)
	if err := filepath.WalkDir(root, add); err != nil {
		return err
	}
	changed(constant.EmptyString)
	return watchChanges(ctx, watcher, root, dirs, changed)
}

func watchDirectory(ctx context.Context, watcher *fsnotify.Watcher, dirs map[string]bool) fs.WalkDirFunc {
	return func(path string, d fs.DirEntry, walkErr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(walkErr, fs.ErrNotExist) {
			return nil
		}
		if walkErr != nil {
			return walkErr
		}
		if !d.IsDir() {
			return nil
		}
		if !trustedDir(path) {
			return filepath.SkipDir
		}
		if len(dirs) >= constant.AgentWatchLimit {
			return native.ErrOutputLimit
		}
		if err := watcher.Add(path); err != nil {
			return err
		}
		dirs[path] = true
		return nil
	}
}
func watchChanges(ctx context.Context, watcher *fsnotify.Watcher, root string, dirs map[string]bool, changed func(string)) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err, ok := <-watcher.Errors:
			if !ok {
				return native.ErrNative
			}
			if errors.Is(err, fsnotify.ErrEventOverflow) {
				return nil
			}
			return err
		case ev, ok := <-watcher.Events:
			if !ok {
				return native.ErrNative
			}
			rootChanged := (ev.Name == root || ev.Name == filepath.Dir(root)) && ev.Has(fsnotify.Create|fsnotify.Rename|fsnotify.Remove)
			removed := dirs[ev.Name] && ev.Has(fsnotify.Remove|fsnotify.Rename)
			if rootChanged || removed {
				return nil
			}
			if !dirs[filepath.Dir(ev.Name)] {
				continue
			}
			if err := handleChange(ev, watchDirectory(ctx, watcher, dirs), changed); err != nil {
				return err
			}
		}
	}
}

func handleChange(ev fsnotify.Event, add fs.WalkDirFunc, changed func(string)) error {
	if ev.Has(fsnotify.Create) && trustedDir(ev.Name) {
		if err := filepath.WalkDir(ev.Name, add); err != nil {
			return err
		}
		changed(constant.EmptyString)
	} else if filepath.Base(ev.Name) == constant.DSHSocket || filepath.Ext(ev.Name) == constant.AgentWatchJSONL && ev.Has(fsnotify.Create|fsnotify.Write|fsnotify.Remove|fsnotify.Rename|fsnotify.Chmod) {
		changed(ev.Name)
	}
	return nil
}
