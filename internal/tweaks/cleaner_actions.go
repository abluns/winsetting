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
	freed   int64
	removed int
	failed  int
	note    string
}

func runCleanOption(id string) cleanOutcome {
	switch id {
	case "system.recycle_bin":
		count, size, err := winapi.RecycleBinSize()
		if err == nil && count <= 0 {
			return cleanOutcome{note: "回收站为空"}
		}
		if emptyErr := winapi.EmptyRecycleBin(); emptyErr != nil {
			if err == nil {
				return cleanOutcome{failed: int(count), note: emptyErr.Error()}
			}
			return cleanOutcome{failed: 1, note: emptyErr.Error()}
		}
		if err == nil {
			return cleanOutcome{removed: int(count), freed: size, note: "已清空"}
		}
		return cleanOutcome{note: "已清空"}
	case "system.temp_files":
		return cleanTempFiles()
	case "system.update_cache":
		return dirOutcome(filepath.Join(os.Getenv("SystemRoot"), "SoftwareDistribution", "Download"))
	case "system.clipboard":
		if err := winapi.EmptyClipboard(); err != nil {
			return cleanOutcome{failed: 1, note: err.Error()}
		}
		return cleanOutcome{note: "已清空剪贴板"}
	case "system.memory_dumps":
		return cleanRules(memoryDumpRules())
	case "system.chkdsk":
		return cleanRules(chkdskRules())
	case "system.logs":
		return cleanRules(systemLogRules())
	case "system.etl":
		return cleanRules(etlRules())
	case "system.wer":
		var out cleanOutcome
		mergeOutcome(&out, cleanRules(werFileRules()))
		mergeOutcome(&out, cleanRegValueRules(werRegValueRules()))
		return out
	case "system.dns":
		if err := winapi.FlushDNS(); err != nil {
			return cleanOutcome{failed: 1, note: err.Error()}
		}
		return cleanOutcome{note: "已刷新 DNS 缓存"}
	case "system.start_menu_shortcuts":
		return cleanBrokenShortcuts([]string{
			filepath.Join(os.Getenv("ProgramData"), "Microsoft", "Windows", "Start Menu", "Programs"),
			filepath.Join(os.Getenv("APPDATA"), "Microsoft", "Windows", "Start Menu", "Programs"),
		})
	case "system.desktop_shortcuts":
		return cleanBrokenShortcuts([]string{
			filepath.Join(os.Getenv("USERPROFILE"), "Desktop"),
			filepath.Join(os.Getenv("PUBLIC"), "Desktop"),
		})
	case "system.driver_logs":
		return cleanRules(driverLogRules())
	case "system.delivery_optimization":
		return cleanRules(deliveryOptimizationRules())
	case "system.notifications":
		return cleanRules(notificationRules())
	case "system.network_usage":
		return cleanRules(networkUsageRules())
	case "system.network_cache":
		return cleanRules(webCacheRules())
	case "adv.event_logs":
		return cleanEventLogs()
	case "adv.prefetch":
		return cleanOldFiles(prefetchOldRule())
	case "adv.menu_order":
		n, f := deleteTreeCount(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Explorer\MenuOrder`)
		return cleanOutcome{removed: n, failed: f}
	case "adv.tray_notify":
		return cleanOutcome{removed: clearTrayNotify()}
	case "adv.window_pos":
		return cleanWindowPositionCache()
	case "adv.env_path":
		return cleanEnvironmentPaths()
	case "adv.user_assist":
		var out cleanOutcome
		for _, path := range userAssistCountKeys {
			n, f := deleteTreeCount(registry.CURRENT_USER, path)
			out.removed += n
			out.failed += f
		}
		return out
	case "adv.iis_logs":
		return cleanRules(iisLogRules())
	case "downloads.apps":
		return cleanDownloads("apps")
	case "downloads.archives":
		return cleanDownloads("archives")
	case "downloads.images":
		return cleanDownloads("images")
	case "downloads.media":
		return cleanDownloads("media")
	case "downloads.documents":
		return cleanDownloads("documents")
	case "downloads.other":
		return cleanDownloads("other")
	}
	return cleanOutcome{note: "未识别的清理项"}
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
	userPath, _ := winreg.GetString(registry.CURRENT_USER, `Environment`, "Path")
	if updated, removed := filterMissingPathEntries(userPath); removed > 0 {
		if err := winreg.SetExpandString(registry.CURRENT_USER, `Environment`, "Path", updated); err != nil {
			out.failed += removed
		} else {
			out.removed += removed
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
		}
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
		expanded := os.ExpandEnv(trimmed)
		if strings.Contains(expanded, "%") || !filepath.IsAbs(expanded) {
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

// downloadExtGroups 与 CCleaner「Download Files」五个分类的扩展名列表保持一致。
var downloadExtGroups = map[string]map[string]bool{
	"apps":      extSet(".exe", ".msi", ".apk", ".jar"),
	"archives":  extSet(".zip", ".7z", ".rar", ".tar", ".pa", ".lzh", ".bh", ".cab", ".mar", ".sfx"),
	"images":    extSet(".jpg", ".jpeg", ".gif", ".png", ".svg", ".tif", ".tiff", ".raw", ".bmp", ".psd", ".wmf", ".webp", ".arw", ".cr2", ".jfif"),
	"media":     extSet(".mp4", ".avi", ".mov", ".flv", ".avchd", ".m4v", ".mkv", ".3gp", ".m4a", ".mp3", ".wav", ".wma", ".aac", ".flac"),
	"documents": extSet(".pdf", ".doc", ".docx", ".html", ".htm", ".xls", ".xlss", ".txt", ".psd", ".ai", ".indd", ".xlsx", ".csv", ".ppt", ".pptx", ".rtf"),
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

func cleanDownloads(category string) cleanOutcome {
	dir := filepath.Join(os.Getenv("USERPROFILE"), "Downloads")
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return cleanOutcome{}
	}
	var out cleanOutcome
	_ = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			out.failed++
			if entry != nil && entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		if !downloadMatches(category, entry.Name()) {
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
	return out
}

func cleanBrokenShortcuts(dirs []string) cleanOutcome {
	var out cleanOutcome
	seen := map[string]bool{}
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		clean := filepath.Clean(dir)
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
func isBrokenShortcut(path string) bool {
	target, err := winapi.ShortcutTarget(path)
	if err != nil || target == "" || strings.HasPrefix(target, "::{") {
		return false
	}
	_, err = os.Stat(target)
	return err != nil
}

func mergeOutcome(out *cleanOutcome, o cleanOutcome) {
	out.freed += o.freed
	out.removed += o.removed
	out.failed += o.failed
}

func removeFile(path string) bool {
	if err := os.Remove(path); err == nil {
		return true
	} else if errors.Is(err, os.ErrNotExist) {
		return true
	}
	return winapi.ForceRemoveFile(path) == nil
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
