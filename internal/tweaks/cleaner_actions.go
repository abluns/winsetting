package tweaks

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows/registry"

	"com.aimole/winsetting/internal/winapi"
	"com.aimole/winsetting/internal/winreg"
)

type cleanOutcome struct {
	freed     int64
	removed   int
	failed    int
	scheduled int
	note      string
}

func runCleanOption(id string) cleanOutcome {
	h, ok := cleanHandlers[id]
	if !ok || h.run == nil {
		return cleanOutcome{note: "未识别的清理项"}
	}
	return h.run()
}

// dirOutcome 删除目录下全部内容并汇总为清理结果。
func dirOutcome(dir string) cleanOutcome {
	freed, removed, failed := cleanDirectory(dir)
	return cleanOutcome{freed: freed, removed: removed, failed: failed}
}

func cleanTempFiles() cleanOutcome {
	var out cleanOutcome
	for _, dir := range tempCleanDirs() {
		mergeOutcome(&out, dirOutcome(dir))
	}
	return out
}

func cleanEventLogs() cleanOutcome {
	var out cleanOutcome
	for _, name := range []string{"Application", "System", "Security"} {
		if err := winapi.ClearEventLog(name); err != nil {
			out.failed++
			if out.note == "" {
				out.note = err.Error()
			}
			continue
		}
		out.removed++
	}
	return out
}

func cleanOldFiles(rule oldFileRule) cleanOutcome {
	entries, err := os.ReadDir(rule.Dir)
	if err != nil {
		return cleanOutcome{}
	}
	cutoff := time.Now().Add(-rule.Age)
	var out cleanOutcome
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), rule.Ext) {
			continue
		}
		info, err := entry.Info()
		if err != nil || info.ModTime().After(cutoff) {
			continue
		}
		path := filepath.Join(rule.Dir, entry.Name())
		if removeFile(path) {
			out.freed += info.Size()
			out.removed++
		} else {
			out.failed++
		}
	}
	return out
}

func cleanWindowPositionCache() cleanOutcome {
	var out cleanOutcome
	for _, path := range windowCacheKeys {
		n, f := deleteTreeCount(registry.CURRENT_USER, path)
		out.removed += n
		out.failed += f
	}
	return out
}

func cleanEnvironmentPaths() cleanOutcome {
	var out cleanOutcome
	changed := false
	userPath, _ := winreg.GetString(registry.CURRENT_USER, `Environment`, "Path")
	if updated, removed := filterMissingPathEntries(userPath); removed > 0 {
		if err := winreg.SetExpandString(registry.CURRENT_USER, `Environment`, "Path", updated); err != nil {
			out.failed += removed
		} else {
			out.removed += removed
			changed = true
		}
	}
	machinePath, _ := winreg.GetString(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`, "Path")
	if updated, removed := filterMissingPathEntries(machinePath); removed > 0 {
		if !winapi.IsElevated() {
			out.note = fmt.Sprintf("系统 PATH 中有 %d 个无效项需要管理员权限才能移除", removed)
		} else if err := winreg.SetExpandString(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`, "Path", updated); err != nil {
			out.failed += removed
		} else {
			out.removed += removed
			changed = true
		}
	}
	if changed {
		winapi.NotifyEnvironmentChanged()
	}
	return out
}

func filterMissingPathEntries(value string) (string, int) {
	if strings.TrimSpace(value) == "" {
		return value, 0
	}
	parts := strings.Split(value, ";")
	kept := make([]string, 0, len(parts))
	removed := 0
	for _, part := range parts {
		trimmed := strings.Trim(strings.TrimSpace(part), `"`)
		if trimmed == "" {
			continue
		}
		expanded := winapi.ExpandEnvVars(trimmed)
		// 未解析的环境变量、相对路径、UNC 与可移动盘暂时不可达时不清理。
		if strings.Contains(expanded, "%") || !winapi.IsLocalFixedPath(expanded) {
			kept = append(kept, part)
			continue
		}
		if _, err := os.Stat(expanded); err != nil {
			removed++
			continue
		}
		kept = append(kept, part)
	}
	return strings.Join(kept, ";"), removed
}

// downloadExtGroups 是下载文件清理的五个分类扩展名列表。
var downloadExtGroups = map[string]map[string]bool{
	"apps": extSet(".exe", ".msi", ".msix", ".msixbundle", ".appx", ".appxbundle", ".apk", ".jar", ".bat", ".cmd", ".com"),
	"archives": extSet(".zip", ".zipx", ".7z", ".rar", ".tar", ".gz", ".tgz", ".bz2", ".tbz2", ".xz", ".txz", ".zst", ".lz", ".lzma",
		".iso", ".img", ".dmg", ".vhd", ".vhdx", ".wim", ".swm", ".esd", ".cab", ".pa", ".lzh", ".bh", ".mar", ".sfx"),
	"images": extSet(".jpg", ".jpeg", ".jfif", ".gif", ".png", ".svg", ".ico", ".tif", ".tiff", ".raw", ".bmp", ".psd", ".wmf", ".webp",
		".heic", ".heif", ".avif", ".arw", ".cr2", ".nef", ".orf", ".rw2"),
	"media": extSet(".mp4", ".m4v", ".avi", ".mov", ".flv", ".webm", ".mkv", ".mpeg", ".mpg", ".ts", ".mts", ".m2ts", ".avchd", ".3gp",
		".m4a", ".mp3", ".wav", ".wma", ".aac", ".flac", ".ogg", ".opus", ".aiff"),
	"documents": extSet(".pdf", ".doc", ".docx", ".docm", ".xls", ".xlsm", ".xlsb", ".xlsx", ".csv", ".ppt", ".pptx", ".pptm",
		".rtf", ".txt", ".md", ".html", ".htm", ".odt", ".ods", ".odp", ".wps", ".et", ".dps", ".ofd", ".epub", ".ai", ".indd"),
}

func extSet(exts ...string) map[string]bool {
	set := make(map[string]bool, len(exts))
	for _, ext := range exts {
		set[ext] = true
	}
	return set
}

// downloadMatches 判断文件是否属于指定下载分类；other 表示不属于前五个分类的文件。
func downloadMatches(category, name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	if category == "other" {
		for _, set := range downloadExtGroups {
			if set[ext] {
				return false
			}
		}
		return true
	}
	set, ok := downloadExtGroups[category]
	return ok && set[ext]
}

// downloadTargets 返回下载目录顶层符合分类且不受保护的文件条目。
func downloadTargets(dir, category string) ([]fs.DirEntry, error) {
	if dir == "" {
		return nil, nil
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return nil, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	targets := make([]fs.DirEntry, 0, len(entries))
	for _, entry := range entries {
		// 只处理下载文件夹顶层的文件，不进入子目录，避免破坏用户整理好的目录结构。
		if entry.IsDir() || isProtectedDownloadFile(entry.Name()) || !downloadMatches(category, entry.Name()) {
			continue
		}
		targets = append(targets, entry)
	}
	return targets, nil
}

func cleanDownloads(category string) cleanOutcome {
	return cleanDownloadsIn(downloadsDir(), category)
}

// CleanDownloadsIn 清理指定下载目录顶层的匹配文件，返回释放字节数、删除数和失败数。
func CleanDownloadsIn(dir, category string) (freed int64, removed, failed int) {
	out := cleanDownloadsIn(dir, category)
	return out.freed, out.removed, out.failed
}

// cleanDownloadsIn 清理指定下载目录顶层的文件，保留子目录和 desktop.ini。
func cleanDownloadsIn(dir, category string) cleanOutcome {
	targets, err := downloadTargets(dir, category)
	if err != nil {
		return cleanOutcome{failed: 1}
	}
	var out cleanOutcome
	for _, entry := range targets {
		path := filepath.Join(dir, entry.Name())
		var size int64
		if fi, err := entry.Info(); err == nil {
			size = fi.Size()
		}
		if removeFile(path) {
			out.freed += size
			out.removed++
		} else {
			out.failed++
		}
	}
	return out
}

// isProtectedDownloadFile 报告下载目录中不应按“其他”分类删除的文件夹配置文件。
func isProtectedDownloadFile(name string) bool {
	return strings.EqualFold(name, "desktop.ini")
}

func cleanBrokenShortcuts(dirs []string) cleanOutcome {
	var out cleanOutcome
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
		_ = filepath.WalkDir(clean, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				if entry != nil && entry.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".lnk") {
				return nil
			}
			if !isBrokenShortcut(path) {
				return nil
			}
			var size int64
			if fi, err := entry.Info(); err == nil {
				size = fi.Size()
			}
			if removeFile(path) {
				out.freed += size
				out.removed++
			} else {
				out.failed++
			}
			return nil
		})
	}
	return out
}

// isBrokenShortcut 报告快捷方式的目标是否已不存在，扫描与清理共用同一判定。
// 只判定本地固定磁盘上的目标；网络共享、可移动盘和未解析的环境变量可能暂时不可达，不能当作失效。
func isBrokenShortcut(path string) bool {
	target, err := winapi.ShortcutTarget(path)
	if err != nil {
		return false
	}
	target = strings.TrimSpace(winapi.ExpandEnvVars(target))
	// 未解析的环境变量可能只是暂时无法展开，不能当作失效；只删除确认不存在的本地固定盘目标。
	if target == "" || strings.Contains(target, "%") || strings.HasPrefix(target, "::{") || !winapi.IsLocalFixedPath(target) {
		return false
	}
	_, err = os.Stat(target)
	return errors.Is(err, os.ErrNotExist)
}

func mergeOutcome(out *cleanOutcome, o cleanOutcome) {
	out.freed += o.freed
	out.removed += o.removed
	out.failed += o.failed
	out.scheduled += o.scheduled
}

func removeFile(path string) bool {
	if err := os.Remove(path); err == nil {
		return true
	} else if errors.Is(err, os.ErrNotExist) {
		return true
	}
	return winapi.ForceRemoveFile(path) == nil
}

// cleanNetworkUsage 清理 System32\sru 数据文件；被 DPS 服务占用的文件安排到下次重启时删除。
func cleanNetworkUsage() cleanOutcome {
	out := cleanRules(networkUsageRules())
	if out.scheduled > 0 {
		out.note = fmt.Sprintf("%d 个文件正被系统占用，已安排在下次重启后删除", out.scheduled)
	}
	return out
}

func deleteTreeCount(root registry.Key, path string) (removed, failed int) {
	if !winreg.Exists(root, path) {
		return 0, 0
	}
	if err := winreg.DeleteTree(root, path); err != nil {
		return 0, 1
	}
	return 1, 0
}
