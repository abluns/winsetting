package tweaks

import (
	"io/fs"
	"os"
	"path/filepath"

	"com.aimole/winsetting/internal/winapi"
)

// CleanupCategory 是一类清理内容的结果。
type CleanupCategory struct {
	ID        string
	Name      string
	Freed     int64
	Removed   int
	Failed    int
	Scheduled int
	Note      string
}

// CleanupResult 是一次系统清理的完整结果。
type CleanupResult struct {
	Categories []CleanupCategory
}

// Freed 返回本次清理释放的字节数（回收站不统计大小）。
func (r CleanupResult) Freed() int64 {
	var total int64
	for _, c := range r.Categories {
		total += c.Freed
	}
	return total
}

// Removed 返回本次清理删除的文件数量。
func (r CleanupResult) Removed() int {
	total := 0
	for _, c := range r.Categories {
		total += c.Removed
	}
	return total
}

// Failed 返回因占用或权限不足而跳过的数量。
func (r CleanupResult) Failed() int {
	total := 0
	for _, c := range r.Categories {
		total += c.Failed
	}
	return total
}

// cleanDirectory 删除目录下的全部内容，保留目录本身。
func cleanDirectory(dir string) (freed int64, removed, failed int) {
	return cleanDirectoryMatching(dir, nil)
}

// cleanDirectoryMatching 删除目录下未被 skip 拒绝的全部内容，保留目录本身。
func cleanDirectoryMatching(dir string, skip func(name string) bool) (freed int64, removed, failed int) {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return 0, 0, 0
	}
	var dirs []string
	_ = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			failed++
			if entry != nil && entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if path == dir {
			return nil
		}
		if entry.IsDir() {
			dirs = append(dirs, path)
			return nil
		}
		if skip != nil && skip(entry.Name()) {
			return nil
		}
		var size int64
		if entry.Type()&os.ModeSymlink != 0 {
			// 符号链接只删除链接本身，不跟随，也不计入释放大小。
			if err := os.Remove(path); err != nil {
				failed++
			} else {
				removed++
			}
			return nil
		}
		if info, err := entry.Info(); err == nil {
			size = info.Size()
		}
		if err := os.Remove(path); err != nil {
			if retryErr := winapi.ForceRemoveFile(path); retryErr != nil {
				failed++
				return nil
			}
		}
		freed += size
		removed++
		return nil
	})
	// 由深到浅删除空目录；仍有文件残留的目录会自然保留下来。
	for i := len(dirs) - 1; i >= 0; i-- {
		_ = os.Remove(dirs[i])
	}
	return freed, removed, failed
}
