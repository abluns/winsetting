package tweaks

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows/registry"

	"com.aimole/winsetting/internal/winreg"
)

// cleanFileRule 对应 CCleaner 规则文件里的一条 FileKey：
// 扫描 Dir 下匹配 Patterns 的文件，Recurse 为真时递归子目录，
// RemoveSelf 为真时清空后连同目录本身一起删除（REMOVESELF）。
type cleanFileRule struct {
	Dir        string
	Patterns   []string
	Recurse    bool
	RemoveSelf bool
	Skip       func(path string, isDir bool) bool
}

// cleanRegValueRule 对应 CCleaner 规则里针对具体注册表值的清理项。
type cleanRegValueRule struct {
	Root     registry.Key
	RootName string
	Path     string
	Name     string
}

// ruleDir 展开规则路径里的环境变量（含 CCleaner 自有的 %SystemDirectory%、
// %commonappdata%、%LocalLowAppData% 等写法）。
func ruleDir(pattern string) string {
	windowsDir := os.Getenv("SystemRoot")
	replacer := strings.NewReplacer(
		"%windir%", windowsDir,
		"%WinDir%", windowsDir,
		"%SystemRoot%", windowsDir,
		"%SystemDirectory%", filepath.Join(windowsDir, "System32"),
		"%commonappdata%", os.Getenv("ProgramData"),
		"%ALLUSERSPROFILE%", os.Getenv("ProgramData"),
		"%LocalAppData%", os.Getenv("LOCALAPPDATA"),
		"%AppData%", os.Getenv("APPDATA"),
		"%LocalLowAppData%", filepath.Join(os.Getenv("USERPROFILE"), "AppData", "LocalLow"),
		"%USERPROFILE%", os.Getenv("USERPROFILE"),
		"%ProgramFiles%", os.Getenv("ProgramFiles"),
		"%ProgramFiles(x86)%", os.Getenv("ProgramFiles(x86)"),
	)
	expanded := os.ExpandEnv(replacer.Replace(pattern))
	if expanded == "" {
		return ""
	}
	// 只有盘符（如 %SystemDrive% = C:）时补上反斜杠，避免变成“当前目录”。
	if len(expanded) == 2 && expanded[1] == ':' {
		expanded += `\`
	}
	return filepath.Clean(expanded)
}

// fileRule 构造一条清理规则，路径中的环境变量在调用时展开。
func fileRule(dirPattern string, recurse bool, patterns ...string) cleanFileRule {
	return cleanFileRule{Dir: ruleDir(dirPattern), Patterns: patterns, Recurse: recurse}
}

func ruleMatches(name string, patterns []string) bool {
	lower := strings.ToLower(name)
	for _, pattern := range patterns {
		p := strings.ToLower(pattern)
		if p == "*" || p == "*.*" {
			return true
		}
		if ok, _ := filepath.Match(p, lower); ok {
			return true
		}
	}
	return false
}

func scanRule(rule cleanFileRule) scanStat {
	var st scanStat
	if rule.Dir == "" {
		return st
	}
	info, err := os.Stat(rule.Dir)
	if err != nil || !info.IsDir() {
		return st
	}
	statFile := func(entry fs.DirEntry) {
		st.count++
		if entry.Type()&os.ModeSymlink == 0 {
			if fi, err := entry.Info(); err == nil {
				st.bytes += fi.Size()
			}
		}
	}
	if !rule.Recurse {
		entries, err := os.ReadDir(rule.Dir)
		if err != nil {
			return st
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			path := filepath.Join(rule.Dir, entry.Name())
			if rule.Skip != nil && rule.Skip(path, false) {
				continue
			}
			if !ruleMatches(entry.Name(), rule.Patterns) {
				continue
			}
			statFile(entry)
		}
		return st
	}
	_ = filepath.WalkDir(rule.Dir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if entry != nil && entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			if rule.Skip != nil && rule.Skip(path, true) {
				return fs.SkipDir
			}
			return nil
		}
		if rule.Skip != nil && rule.Skip(path, false) {
			return nil
		}
		if !ruleMatches(entry.Name(), rule.Patterns) {
			return nil
		}
		statFile(entry)
		return nil
	})
	return st
}

func cleanRule(rule cleanFileRule) cleanOutcome {
	var out cleanOutcome
	if rule.Dir == "" {
		return out
	}
	info, err := os.Stat(rule.Dir)
	if err != nil || !info.IsDir() {
		return out
	}
	removeMatched := func(path string, entry fs.DirEntry) {
		if entry.Type()&os.ModeSymlink != 0 {
			if os.Remove(path) == nil {
				out.removed++
			} else {
				out.failed++
			}
			return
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
	}
	if !rule.Recurse {
		entries, err := os.ReadDir(rule.Dir)
		if err != nil {
			return out
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			path := filepath.Join(rule.Dir, entry.Name())
			if rule.Skip != nil && rule.Skip(path, false) {
				continue
			}
			if !ruleMatches(entry.Name(), rule.Patterns) {
				continue
			}
			removeMatched(path, entry)
		}
	} else {
		_ = filepath.WalkDir(rule.Dir, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				out.failed++
				if entry != nil && entry.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if entry.IsDir() {
				if rule.Skip != nil && rule.Skip(path, true) {
					return fs.SkipDir
				}
				return nil
			}
			if rule.Skip != nil && rule.Skip(path, false) {
				return nil
			}
			if !ruleMatches(entry.Name(), rule.Patterns) {
				return nil
			}
			removeMatched(path, entry)
			return nil
		})
	}
	if rule.RemoveSelf && out.failed == 0 {
		_ = os.Remove(rule.Dir)
	}
	return out
}

func scanRules(rules []cleanFileRule) scanStat {
	var st scanStat
	for _, rule := range rules {
		st.add(scanRule(rule))
	}
	return st
}

func cleanRules(rules []cleanFileRule) cleanOutcome {
	var out cleanOutcome
	for _, rule := range rules {
		mergeOutcome(&out, cleanRule(rule))
	}
	return out
}

func scanRegValueRules(rules []cleanRegValueRule) int {
	count := 0
	for _, rule := range rules {
		if winreg.ValueExists(rule.Root, rule.Path, rule.Name) {
			count++
		}
	}
	return count
}

func cleanRegValueRules(rules []cleanRegValueRule) cleanOutcome {
	var out cleanOutcome
	for _, rule := range rules {
		if !winreg.ValueExists(rule.Root, rule.Path, rule.Name) {
			continue
		}
		err := winreg.DeleteValue(rule.Root, rule.Path, rule.Name)
		if err == nil || errors.Is(err, registry.ErrNotExist) {
			out.removed++
		} else {
			out.failed++
		}
	}
	return out
}

// tempCleanDirs 返回「临时文件」清理的用户临时目录与系统临时目录。
func tempCleanDirs() []string {
	candidates := []string{
		os.TempDir(),
		os.Getenv("TEMP"),
		os.Getenv("TMP"),
		ruleDir(`%SystemRoot%\Temp`),
		ruleDir(`%SystemRoot%\SystemTemp`),
	}
	var dirs []string
	seen := map[string]bool{}
	for _, dir := range candidates {
		if dir == "" || dir == "." {
			continue
		}
		clean := filepath.Clean(dir)
		key := strings.ToLower(clean)
		if seen[key] {
			continue
		}
		seen[key] = true
		dirs = append(dirs, clean)
	}
	return dirs
}

// memoryDumpRules 对齐 CCleaner「Memory Dumps」的四条规则。
func memoryDumpRules() []cleanFileRule {
	return []cleanFileRule{
		fileRule(`%windir%`, false, "memory.dmp"),
		fileRule(`%windir%\MiniDump`, false, "*.dmp"),
		fileRule(`%windir%\LiveKernelReports`, true, "*.dmp"),
		fileRule(`%LocalAppData%\CrashDumps`, false, "*.dmp"),
	}
}

// chkdskRules 对齐 CCleaner「Chkdsk File Fragments」：系统盘根目录的 File*.chk。
func chkdskRules() []cleanFileRule {
	return []cleanFileRule{
		fileRule(`%SystemDrive%\`, false, "File*.chk"),
	}
}

// systemLogRules 对齐 CCleaner「Windows Log Files」的 37 条 FileKey 及 PFRO.log 排除项。
func systemLogRules() []cleanFileRule {
	rules := []cleanFileRule{
		fileRule(`%SystemDirectory%\wbem\Logs`, false, "*.log"),
		fileRule(`%SystemDirectory%\wbem\Logs`, false, "*.lo_"),
		fileRule(`%windir%`, false, "*.log"),
		fileRule(`%windir%`, false, "*.bak"),
		fileRule(`%windir%`, false, "*log.txt"),
		fileRule(`%commonappdata%\Microsoft\Dr Watson`, false, "*.log"),
		fileRule(`%commonappdata%\Microsoft\Dr Watson`, false, "*.dmp"),
		fileRule(`%windir%\Debug`, false, "*.log"),
		fileRule(`%windir%\Debug\UserMode`, false, "*.log"),
		fileRule(`%windir%\Debug\UserMode`, false, "*.bak"),
		fileRule(`%windir%`, false, "SchedLgU.txt"),
		fileRule(`%windir%\security\logs`, false, "*.log"),
		fileRule(`%windir%\security\logs`, false, "*.old"),
		fileRule(`%windir%\SoftwareDistribution`, false, "*.log"),
		fileRule(`%windir%\Logs`, true, "*.log"),
		fileRule(`%windir%\ServiceProfiles\LocalService\AppData`, true, "*.Log"),
		fileRule(`%windir%\ServiceProfiles\NetworkService\AppData`, true, "*.Log"),
		fileRule(`%LocalAppData%\Microsoft\Windows`, true, "*.log"),
		fileRule(`%AppData%\Microsoft\Windows`, true, "*.log"),
		fileRule(`%windir%\Microsoft.NET`, true, "*.log"),
		fileRule(`%LocalAppData%\MigWiz`, false, "*.log"),
		fileRule(`%LocalAppData%\MigWiz`, false, "*.xml"),
		fileRule(`%windir%\Panther\UnattendGC`, false, "setupact.log"),
		fileRule(`%windir%\Panther\UnattendGC`, false, "setuperr.log"),
		fileRule(`%windir%\Panther`, false, "setupact.log"),
		fileRule(`%windir%\Panther`, false, "setuperr.log"),
		fileRule(`%windir%\ModemLogs`, false, "*.txt"),
		fileRule(`%windir%\Performance\WinSAT`, false, "winsat.log"),
		fileRule(`%LocalAppData%\Microsoft\CLR_v4.0`, true, "*.log"),
		fileRule(`%LocalAppData%\Microsoft\CLR_v4.0_32`, true, "*.log"),
		fileRule(`%SystemDirectory%\config\systemprofile\AppData\Local\Microsoft\CLR_v4.0`, true, "*.log"),
		fileRule(`%SystemDirectory%\config\systemprofile\AppData\Local\Microsoft\CLR_v4.0_32`, true, "*.log"),
		fileRule(`%LocalAppData%\Microsoft\CLR_v2.0`, true, "*.log"),
		fileRule(`%LocalAppData%\Microsoft\CLR_v2.0_32`, true, "*.log"),
		fileRule(`%SystemDirectory%\config\systemprofile\AppData\Local\Microsoft\CLR_v2.0`, true, "*.log"),
		fileRule(`%SystemDirectory%\config\systemprofile\AppData\Local\Microsoft\CLR_v2.0_32`, true, "*.log"),
		fileRule(`%windir%\SoftwareDistribution\DataStore\Logs`, false, "*.log"),
	}
	pfro := strings.ToLower(ruleDir(`%windir%\PFRO.log`))
	for i := range rules {
		rule := &rules[i]
		prev := rule.Skip
		rule.Skip = func(path string, isDir bool) bool {
			if prev != nil && prev(path, isDir) {
				return true
			}
			return !isDir && strings.ToLower(filepath.Clean(path)) == pfro
		}
	}
	return rules
}

// etlRules 对齐 CCleaner「Windows Event Trace Logs」的两条规则。
func etlRules() []cleanFileRule {
	return []cleanFileRule{
		fileRule(`%windir%\Logs`, true, "*.etl"),
		fileRule(`%commonappdata%\USOShared\Logs\User`, false, "*.etl"),
	}
}

// werFileRules 对齐 CCleaner「Windows Error Reporting」的 7 条文件规则。
func werFileRules() []cleanFileRule {
	elevated := fileRule(`%LocalAppData%\ElevatedDiagnostics`, false, "*")
	elevated.RemoveSelf = true
	return []cleanFileRule{
		fileRule(`%ALLUSERSPROFILE%\Microsoft\Windows\WER\ReportArchive`, true, "*"),
		fileRule(`%ALLUSERSPROFILE%\Microsoft\Windows\WER\ReportQueue`, true, "*"),
		fileRule(`%ALLUSERSPROFILE%\Microsoft\Windows\WER\Temp`, true, "*"),
		fileRule(`%USERPROFILE%\AppData\Local\Microsoft\Windows\WER\ReportArchive`, true, "*"),
		fileRule(`%USERPROFILE%\AppData\Local\Microsoft\Windows\WER\ReportQueue`, true, "*"),
		elevated,
		fileRule(`%LocalAppData%\Microsoft\Windows\WER\Temp`, true, "*"),
	}
}

// werRegValueRules 对齐 CCleaner「Windows Error Reporting」的两条 RegKey 规则。
func werRegValueRules() []cleanRegValueRule {
	return []cleanRegValueRule{
		{registry.CURRENT_USER, "HKCU", `Software\Microsoft\Windows\Windows Error Reporting\Debug`, "StoreLocation"},
		{registry.LOCAL_MACHINE, "HKLM", `SOFTWARE\Microsoft\Windows\Windows Error Reporting\Debug`, "StoreLocation"},
	}
}

// driverLogRules 对齐 CCleaner「Driver Installation Log Files」。
func driverLogRules() []cleanFileRule {
	return []cleanFileRule{
		fileRule(`%windir%\inf`, false, "setupapi.app.log"),
		fileRule(`%windir%\inf`, false, "setupapi.dev.log"),
	}
}

// deliveryOptimizationRules 对齐 CCleaner「Windows Delivery Optimization Files」。
func deliveryOptimizationRules() []cleanFileRule {
	const base = `%windir%\ServiceProfiles\NetworkService\AppData\Local\Microsoft\Windows\DeliveryOptimization`
	return []cleanFileRule{
		fileRule(base+`\Cache`, false, "*"),
		fileRule(base+`\Logs`, false, "*.etl"),
		fileRule(base+`\State`, false, "*.log"),
	}
}

// notificationRules 对齐 CCleaner「Windows Notifications」：仅 wpnidm 下的 *.jpg。
func notificationRules() []cleanFileRule {
	return []cleanFileRule{
		fileRule(`%LocalAppData%\Microsoft\Windows\Notifications\wpnidm`, false, "*.jpg"),
	}
}

// networkUsageRules 对齐 CCleaner「Network Data Usage」：System32\sru 下的数据库文件。
func networkUsageRules() []cleanFileRule {
	return []cleanFileRule{
		fileRule(`%SystemDirectory%\sru`, false, "*.dat"),
		fileRule(`%SystemDirectory%\sru`, false, "*.jrs"),
		fileRule(`%SystemDirectory%\sru`, false, "*.log"),
	}
}

// webCacheRules 对齐 CCleaner「Windows Web Cache」：CryptnetUrlCache 全部内容。
func webCacheRules() []cleanFileRule {
	return []cleanFileRule{
		fileRule(`%LocalLowAppData%\Microsoft\CryptnetUrlCache`, true, "*"),
	}
}

// iisLogRules 对齐 CCleaner「IIS Log Files」：仅当注册了 w3svc 服务时清理
// System32\LogFiles（排除 SCM 开头的路径）与 inetpub\logs\LogFiles。
func iisLogRules() []cleanFileRule {
	if !winreg.Exists(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Services\w3svc`) {
		return nil
	}
	logs := ruleDir(`%SystemDirectory%\LogFiles`)
	first := fileRule(`%SystemDirectory%\LogFiles`, true, "*")
	if logs != "" {
		prefix := strings.ToLower(filepath.Join(logs, "SCM"))
		first.Skip = func(path string, _ bool) bool {
			return strings.HasPrefix(strings.ToLower(filepath.Clean(path)), prefix)
		}
	}
	return []cleanFileRule{
		first,
		fileRule(`%SystemDrive%\inetpub\logs\LogFiles`, true, "*"),
	}
}

// userAssistCountKeys 对齐 CCleaner「User Assist History」的 4 个 GUID Count 项。
var userAssistCountKeys = []string{
	`Software\Microsoft\Windows\CurrentVersion\Explorer\UserAssist\{5E6AB780-7743-11CF-A12B-00AA004AE837}\Count`,
	`Software\Microsoft\Windows\CurrentVersion\Explorer\UserAssist\{75048700-EF1F-11D0-9888-006097DEACF9}\Count`,
	`Software\Microsoft\Windows\CurrentVersion\Explorer\UserAssist\{CEBFF5CD-ACE2-4F4F-9178-9926F41749EA}\Count`,
	`Software\Microsoft\Windows\CurrentVersion\Explorer\UserAssist\{F4E57C4B-2036-45F0-A9AB-443BCFE33D9F}\Count`,
}

// windowCacheKeys 对齐 CCleaner「Window Size/Location Cache」的两个注册表项。
var windowCacheKeys = []string{
	`Software\Microsoft\Windows\CurrentVersion\Explorer\StreamMRU`,
	`Software\Microsoft\Windows\CurrentVersion\Explorer\Streams`,
}

// prefetchRule 扫描/清理 30 天前的 Prefetch 预读文件。
type oldFileRule struct {
	Dir string
	Ext string
	Age time.Duration
}

func prefetchOldRule() oldFileRule {
	return oldFileRule{Dir: ruleDir(`%windir%\Prefetch`), Ext: ".pf", Age: 30 * 24 * time.Hour}
}
