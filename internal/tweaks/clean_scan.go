package tweaks

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows/registry"

	"com.aimole/winsetting/internal/winapi"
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

func scanCleanOption(id string) (int, int64, string) {
	var st scanStat
	switch id {
	case "system.recycle_bin":
		count, size, err := winapi.RecycleBinSize()
		if err != nil {
			return 0, 0, err.Error()
		}
		if count <= 0 {
			return 0, 0, "回收站为空"
		}
		return int(count), size, ""
	case "system.temp_files":
		for _, dir := range tempCleanDirs() {
			st.add(scanDirContents(dir))
		}
	case "system.update_cache":
		st.add(scanDirContents(filepath.Join(os.Getenv("SystemRoot"), "SoftwareDistribution", "Download")))
	case "system.clipboard":
		return 0, 0, "将清空剪贴板内容"
	case "system.memory_dumps":
		st.add(scanRules(memoryDumpRules()))
	case "system.chkdsk":
		st.add(scanRules(chkdskRules()))
	case "system.logs":
		st.add(scanRules(systemLogRules()))
	case "system.etl":
		st.add(scanRules(etlRules()))
	case "system.wer":
		st.add(scanRules(werFileRules()))
		st.count += scanRegValueRules(werRegValueRules())
	case "system.dns":
		return 0, 0, "将刷新系统 DNS 解析缓存"
	case "system.start_menu_shortcuts":
		st.add(scanBrokenShortcuts([]string{
			filepath.Join(os.Getenv("ProgramData"), "Microsoft", "Windows", "Start Menu", "Programs"),
			filepath.Join(os.Getenv("APPDATA"), "Microsoft", "Windows", "Start Menu", "Programs"),
		}))
	case "system.desktop_shortcuts":
		st.add(scanBrokenShortcuts([]string{
			filepath.Join(os.Getenv("USERPROFILE"), "Desktop"),
			filepath.Join(os.Getenv("PUBLIC"), "Desktop"),
		}))
	case "system.driver_logs":
		st.add(scanRules(driverLogRules()))
	case "system.delivery_optimization":
		st.add(scanRules(deliveryOptimizationRules()))
	case "system.notifications":
		st.add(scanRules(notificationRules()))
	case "system.network_usage":
		st.add(scanRules(networkUsageRules()))
	case "system.network_cache":
		st.add(scanRules(webCacheRules()))
	case "adv.event_logs":
		return 0, 0, "将清空 Application、System、Security 事件日志"
	case "adv.prefetch":
		rule := prefetchOldRule()
		st.add(scanOldFiles(rule.Dir, rule.Ext, rule.Age))
	case "adv.menu_order":
		st.count = scanRegistryKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Explorer\MenuOrder`)
	case "adv.tray_notify":
		for _, path := range []string{
			`Software\Microsoft\Windows\CurrentVersion\Explorer\TrayNotify`,
			`Software\Classes\Local Settings\Software\Microsoft\Windows\CurrentVersion\TrayNotify`,
		} {
			for _, name := range []string{"IconStreams", "PastIconsStream"} {
				if winreg.ValueExists(registry.CURRENT_USER, path, name) {
					st.count++
				}
			}
		}
	case "adv.window_pos":
		for _, path := range windowCacheKeys {
			st.count += scanRegistryKey(registry.CURRENT_USER, path)
		}
	case "adv.env_path":
		userPath, _ := winreg.GetString(registry.CURRENT_USER, `Environment`, "Path")
		_, userRemoved := filterMissingPathEntries(userPath)
		machinePath, _ := winreg.GetString(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`, "Path")
		_, machineRemoved := filterMissingPathEntries(machinePath)
		st.count = userRemoved + machineRemoved
	case "adv.user_assist":
		for _, path := range userAssistCountKeys {
			st.count += scanRegistryKey(registry.CURRENT_USER, path)
		}
	case "adv.iis_logs":
		st.add(scanRules(iisLogRules()))
	case "downloads.apps", "downloads.archives", "downloads.images", "downloads.media", "downloads.documents", "downloads.other":
		st = scanDownloads(strings.TrimPrefix(id, "downloads."))
	}
	if st.count == 0 {
		return 0, 0, "未发现待清理内容"
	}
	return st.count, st.bytes, ""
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
	dir := filepath.Join(os.Getenv("USERPROFILE"), "Downloads")
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return scanStat{}
	}
	var st scanStat
	_ = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		if !downloadMatches(category, entry.Name()) {
			return nil
		}
		st.count++
		if info, err := entry.Info(); err == nil {
			st.bytes += info.Size()
		}
		return nil
	})
	return st
}
