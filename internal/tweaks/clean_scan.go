package tweaks

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows/registry"

	"com.aimole/winsetting/internal/winreg"
)

// CleanRow 是清理扫描结果或清理结果中的一行。
type CleanRow struct {
	ID     string
	Name   string
	Count  int
	Bytes  int64
	Failed int
	Note   string
}

// ScanCleanSelected 只读统计勾选清理项预计可清理的项目数与字节数，不修改任何文件。
func ScanCleanSelected(ids []string) []CleanRow {
	selected := make(map[string]bool, len(ids))
	for _, id := range ids {
		selected[id] = true
	}
	var rows []CleanRow
	for _, group := range CleanGroups() {
		for _, opt := range group.Options {
			if !selected[opt.ID] {
				continue
			}
			row := CleanRow{ID: opt.ID, Name: group.Title + " · " + opt.Label}
			row.Count, row.Bytes, row.Note = scanCleanOption(opt.ID)
			rows = append(rows, row)
		}
	}
	return rows
}

type scanStat struct {
	count int
	bytes int64
}

func (s *scanStat) add(other scanStat) {
	s.count += other.count
	s.bytes += other.bytes
}

func scanRegistryKey(root registry.Key, path string) int {
	if winreg.Exists(root, path) {
		return 1
	}
	return 0
}

func scanDirContents(dir string) scanStat {
	return scanDirContentsSkip(dir, nil)
}

// scanDirContentsSkip 统计目录内容并跳过 skip 拒绝的文件名。
func scanDirContentsSkip(dir string, skip func(name string) bool) scanStat {
	if dir == "" || dir == "." {
		return scanStat{}
	}
	clean := filepath.Clean(dir)
	var st scanStat
	_ = filepath.WalkDir(clean, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if path == clean || entry.IsDir() {
			return nil
		}
		if skip != nil && skip(entry.Name()) {
			return nil
		}
		st.count++
		if entry.Type()&os.ModeSymlink == 0 {
			if info, err := entry.Info(); err == nil {
				st.bytes += info.Size()
			}
		}
		return nil
	})
	return st
}

func scanOldFiles(dir, ext string, age time.Duration) scanStat {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return scanStat{}
	}
	cutoff := time.Now().Add(-age)
	var st scanStat
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ext) {
			continue
		}
		info, err := entry.Info()
		if err != nil || info.ModTime().After(cutoff) {
			continue
		}
		st.count++
		st.bytes += info.Size()
	}
	return st
}

func scanBrokenShortcuts(dirs []string) scanStat {
	var st scanStat
	seen := map[string]bool{}
	for _, dir := range dirs {
		clean := absDir(dir)
		if clean == "" {
			continue
		}
		if seen[strings.ToLower(clean)] {
			continue
		}
		seen[strings.ToLower(clean)] = true
		if info, err := os.Stat(clean); err != nil || !info.IsDir() {
			continue
		}
		_ = filepath.WalkDir(clean, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".lnk") {
				return nil
			}
			if !isBrokenShortcut(path) {
				return nil
			}
			st.count++
			if info, err := entry.Info(); err == nil {
				st.bytes += info.Size()
			}
			return nil
		})
	}
	return st
}

func scanDownloads(category string) scanStat {
	return scanDownloadsIn(downloadsDir(), category)
}

// ScanDownloadsIn 扫描指定下载目录顶层的匹配文件，返回文件数与总字节数。
func ScanDownloadsIn(dir, category string) (count int, bytes int64) {
	st := scanDownloadsIn(dir, category)
	return st.count, st.bytes
}

func scanDownloadsIn(dir, category string) scanStat {
	targets, _ := downloadTargets(dir, category)
	var st scanStat
	for _, entry := range targets {
		st.count++
		if info, err := entry.Info(); err == nil {
			st.bytes += info.Size()
		}
	}
	return st
}
