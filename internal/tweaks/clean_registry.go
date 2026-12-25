package tweaks

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"

	"com.aimole/winsetting/internal/winapi"
	"com.aimole/winsetting/internal/winreg"
)

// cleanHandler 汇总一个清理项的扫描与清理实现。
type cleanHandler struct {
	scan func() (int, int64, string)
	run  func() cleanOutcome
}

// scanStatOut 把扫描统计转成扫描结果；无待清理内容时给出统一提示。
func scanStatOut(st scanStat) (int, int64, string) {
	if st.count == 0 {
		return 0, 0, "未发现待清理内容"
	}
	return st.count, st.bytes, ""
}

func scanRecycleBin() (int, int64, string) {
	count, size, err := winapi.RecycleBinSize()
	if err != nil {
		return 0, 0, err.Error()
	}
	if count <= 0 {
		return 0, 0, "回收站为空"
	}
	return int(count), size, ""
}

func runRecycleBin() cleanOutcome {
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
}

// scanDownloadsOption 生成下载文件类清理项的扫描实现。
func scanDownloadsOption(category string) func() (int, int64, string) {
	return func() (int, int64, string) {
		return scanStatOut(scanDownloads(category))
	}
}

// runDownloadsOption 生成下载文件类清理项的清理实现。
func runDownloadsOption(category string) func() cleanOutcome {
	return func() cleanOutcome {
		return cleanDownloads(category)
	}
}

// cleanHandlers 是全部清理项的唯一登记处：
// CleanGroups 声明界面元数据，这里按 ID 绑定扫描与清理实现，
// 新增清理项只需在 CleanGroups 加一行、在这里加一条登记。
var cleanHandlers = map[string]cleanHandler{
	"system.recycle_bin": {scan: scanRecycleBin, run: runRecycleBin},
	"system.temp_files": {scan: func() (int, int64, string) {
		var st scanStat
		for _, dir := range tempCleanDirs() {
			st.add(scanDirContents(dir))
		}
		return scanStatOut(st)
	}, run: cleanTempFiles},
	"system.update_cache": {scan: func() (int, int64, string) {
		var st scanStat
		st.add(scanDirContents(filepath.Join(os.Getenv("SystemRoot"), "SoftwareDistribution", "Download")))
		return scanStatOut(st)
	}, run: func() cleanOutcome {
		return dirOutcome(filepath.Join(os.Getenv("SystemRoot"), "SoftwareDistribution", "Download"))
	}},
	"system.clipboard": {scan: func() (int, int64, string) {
		return 0, 0, "将清空剪贴板内容"
	}, run: func() cleanOutcome {
		if err := winapi.EmptyClipboard(); err != nil {
			return cleanOutcome{failed: 1, note: err.Error()}
		}
		return cleanOutcome{note: "已清空剪贴板"}
	}},
	"system.memory_dumps": {scan: func() (int, int64, string) {
		var st scanStat
		st.add(scanRules(memoryDumpRules()))
		return scanStatOut(st)
	}, run: func() cleanOutcome {
		return cleanRules(memoryDumpRules())
	}},
	"system.chkdsk": {scan: func() (int, int64, string) {
		var st scanStat
		st.add(scanRules(chkdskRules()))
		return scanStatOut(st)
	}, run: func() cleanOutcome {
		return cleanRules(chkdskRules())
	}},
	"system.logs": {scan: func() (int, int64, string) {
		var st scanStat
		st.add(scanRules(systemLogRules()))
		return scanStatOut(st)
	}, run: func() cleanOutcome {
		return cleanRules(systemLogRules())
	}},
	"system.etl": {scan: func() (int, int64, string) {
		var st scanStat
		st.add(scanRules(etlRules()))
		return scanStatOut(st)
	}, run: func() cleanOutcome {
		return cleanRules(etlRules())
	}},
	"system.wer": {scan: func() (int, int64, string) {
		var st scanStat
		st.add(scanRules(werFileRules()))
		st.count += scanRegValueRules(werRegValueRules())
		return scanStatOut(st)
	}, run: func() cleanOutcome {
		var out cleanOutcome
		mergeOutcome(&out, cleanRules(werFileRules()))
		mergeOutcome(&out, cleanRegValueRules(werRegValueRules()))
		return out
	}},
	"system.dns": {scan: func() (int, int64, string) {
		return 0, 0, "将刷新系统 DNS 解析缓存"
	}, run: func() cleanOutcome {
		if err := winapi.FlushDNS(); err != nil {
			return cleanOutcome{failed: 1, note: err.Error()}
		}
		return cleanOutcome{note: "已刷新 DNS 缓存"}
	}},
	"system.start_menu_shortcuts": {scan: func() (int, int64, string) {
		var st scanStat
		st.add(scanBrokenShortcuts([]string{
			filepath.Join(os.Getenv("ProgramData"), "Microsoft", "Windows", "Start Menu", "Programs"),
			filepath.Join(os.Getenv("APPDATA"), "Microsoft", "Windows", "Start Menu", "Programs"),
		}))
		return scanStatOut(st)
	}, run: func() cleanOutcome {
		return cleanBrokenShortcuts([]string{
			filepath.Join(os.Getenv("ProgramData"), "Microsoft", "Windows", "Start Menu", "Programs"),
			filepath.Join(os.Getenv("APPDATA"), "Microsoft", "Windows", "Start Menu", "Programs"),
		})
	}},
	"system.desktop_shortcuts": {scan: func() (int, int64, string) {
		var st scanStat
		st.add(scanBrokenShortcuts([]string{
			filepath.Join(os.Getenv("USERPROFILE"), "Desktop"),
			filepath.Join(os.Getenv("PUBLIC"), "Desktop"),
		}))
		return scanStatOut(st)
	}, run: func() cleanOutcome {
		return cleanBrokenShortcuts([]string{
			filepath.Join(os.Getenv("USERPROFILE"), "Desktop"),
			filepath.Join(os.Getenv("PUBLIC"), "Desktop"),
		})
	}},
	"system.driver_logs": {scan: func() (int, int64, string) {
		var st scanStat
		st.add(scanRules(driverLogRules()))
		return scanStatOut(st)
	}, run: func() cleanOutcome {
		return cleanRules(driverLogRules())
	}},
	"system.delivery_optimization": {scan: func() (int, int64, string) {
		var st scanStat
		st.add(scanRules(deliveryOptimizationRules()))
		return scanStatOut(st)
	}, run: func() cleanOutcome {
		return cleanRules(deliveryOptimizationRules())
	}},
	"system.notifications": {scan: func() (int, int64, string) {
		var st scanStat
		st.add(scanRules(notificationRules()))
		return scanStatOut(st)
	}, run: func() cleanOutcome {
		return cleanRules(notificationRules())
	}},
	"system.network_usage": {scan: func() (int, int64, string) {
		var st scanStat
		st.add(scanRules(networkUsageRules()))
		return scanStatOut(st)
	}, run: func() cleanOutcome {
		return cleanRules(networkUsageRules())
	}},
	"system.network_cache": {scan: func() (int, int64, string) {
		var st scanStat
		st.add(scanRules(webCacheRules()))
		return scanStatOut(st)
	}, run: func() cleanOutcome {
		return cleanRules(webCacheRules())
	}},
	"adv.event_logs": {scan: func() (int, int64, string) {
		return 0, 0, "将清空 Application、System、Security 事件日志"
	}, run: func() cleanOutcome {
		return cleanEventLogs()
	}},
	"adv.prefetch": {scan: func() (int, int64, string) {
		var st scanStat
		rule := prefetchOldRule()
		st.add(scanOldFiles(rule.Dir, rule.Ext, rule.Age))
		return scanStatOut(st)
	}, run: func() cleanOutcome {
		return cleanOldFiles(prefetchOldRule())
	}},
	"adv.menu_order": {scan: func() (int, int64, string) {
		var st scanStat
		st.count = scanRegistryKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Explorer\MenuOrder`)
		return scanStatOut(st)
	}, run: func() cleanOutcome {
		n, f := deleteTreeCount(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Explorer\MenuOrder`)
		return cleanOutcome{removed: n, failed: f}
	}},
	"adv.tray_notify": {scan: func() (int, int64, string) {
		var st scanStat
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
		return scanStatOut(st)
	}, run: func() cleanOutcome {
		return cleanOutcome{removed: clearTrayNotify()}
	}},
	"adv.window_pos": {scan: func() (int, int64, string) {
		var st scanStat
		for _, path := range windowCacheKeys {
			st.count += scanRegistryKey(registry.CURRENT_USER, path)
		}
		return scanStatOut(st)
	}, run: func() cleanOutcome {
		return cleanWindowPositionCache()
	}},
	"adv.env_path": {scan: func() (int, int64, string) {
		var st scanStat
		userPath, _ := winreg.GetString(registry.CURRENT_USER, `Environment`, "Path")
		_, userRemoved := filterMissingPathEntries(userPath)
		machinePath, _ := winreg.GetString(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`, "Path")
		_, machineRemoved := filterMissingPathEntries(machinePath)
		st.count = userRemoved + machineRemoved
		return scanStatOut(st)
	}, run: func() cleanOutcome {
		return cleanEnvironmentPaths()
	}},
	"adv.user_assist": {scan: func() (int, int64, string) {
		var st scanStat
		for _, path := range userAssistCountKeys {
			st.count += scanRegistryKey(registry.CURRENT_USER, path)
		}
		return scanStatOut(st)
	}, run: func() cleanOutcome {
		var out cleanOutcome
		for _, path := range userAssistCountKeys {
			n, f := deleteTreeCount(registry.CURRENT_USER, path)
			out.removed += n
			out.failed += f
		}
		return out
	}},
	"adv.iis_logs": {scan: func() (int, int64, string) {
		var st scanStat
		st.add(scanRules(iisLogRules()))
		return scanStatOut(st)
	}, run: func() cleanOutcome {
		return cleanRules(iisLogRules())
	}},
	"downloads.apps":      {scan: scanDownloadsOption("apps"), run: runDownloadsOption("apps")},
	"downloads.archives":  {scan: scanDownloadsOption("archives"), run: runDownloadsOption("archives")},
	"downloads.images":    {scan: scanDownloadsOption("images"), run: runDownloadsOption("images")},
	"downloads.media":     {scan: scanDownloadsOption("media"), run: runDownloadsOption("media")},
	"downloads.documents": {scan: scanDownloadsOption("documents"), run: runDownloadsOption("documents")},
	"downloads.other":     {scan: scanDownloadsOption("other"), run: runDownloadsOption("other")},
}

// init 在启动时校验每个清理项都同时登记了扫描与清理实现，
// 防止 CleanGroups 与实现登记漂移（漏登记的清理项第一时间暴露而非静默失效）。
func init() {
	for _, group := range CleanGroups() {
		for _, opt := range group.Options {
			h, ok := cleanHandlers[opt.ID]
			if !ok {
				panic("tweaks: 清理项缺少处理登记: " + opt.ID)
			}
			if h.scan == nil {
				panic("tweaks: 清理项缺少扫描实现: " + opt.ID)
			}
			if h.run == nil {
				panic("tweaks: 清理项缺少清理实现: " + opt.ID)
			}
		}
	}
}

func scanCleanOption(id string) (int, int64, string) {
	h, ok := cleanHandlers[id]
	if !ok || h.scan == nil {
		return 0, 0, "未识别的清理项"
	}
	return h.scan()
}

// runCleanOption 调用一个清理项的清理实现；实现统一登记在 cleanHandlers。
