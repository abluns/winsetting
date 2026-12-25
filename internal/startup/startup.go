// Package startup 枚举并管理 Windows 启动项、计划任务、右键菜单扩展和系统服务。
package startup

import (
	"encoding/binary"
	"encoding/csv"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"com.aimole/winsetting/internal/tweaks"
	"com.aimole/winsetting/internal/winapi"
	"com.aimole/winsetting/internal/winreg"
)

// 启动项类别。
const (
	KindRun     = "run"
	KindTask    = "task"
	KindMenu    = "menu"
	KindService = "service"
)

// Item 是启动项列表中的一行，四种类别共用同一套展示字段。
type Item struct {
	ID        string
	Kind      string
	Enabled   bool
	Key       string // 键值：注册表值名、任务名、右键处理程序名或服务名
	Name      string // 程序：命令行、显示名称或服务显示名
	Publisher string
	User      string
	File      string
	Detail    string

	RootName   string   // HKCU / HKLM
	Path       string   // Run 值所在路径、右键菜单主登记点路径
	Paths      []string // Paths 是右键菜单同一处理器的全部登记点（按处理器去重后用于批量启用/删除）
	ValueName  string
	CLSID      string // 右键菜单 COM 处理器的 CLSID；静态动词项为空
	TaskName   string
	ServiceKey string
	Builtin    bool // Builtin 标记默认隐藏的系统级项目：右键菜单的 Windows 内置处理器、Windows 自带或非当前用户运行的计划任务（可切换显示）
}

type runSource struct {
	root         registry.Key
	rootName     string
	runPath      string
	approvedPath string
	user         string
}

var runSources = []runSource{
	{
		root:         registry.CURRENT_USER,
		rootName:     "HKCU",
		runPath:      `Software\Microsoft\Windows\CurrentVersion\Run`,
		approvedPath: `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`,
		user:         "当前用户",
	},
	{
		root:         registry.LOCAL_MACHINE,
		rootName:     "HKLM",
		runPath:      `SOFTWARE\Microsoft\Windows\CurrentVersion\Run`,
		approvedPath: `SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`,
		user:         "所有用户",
	},
	{
		root:         registry.LOCAL_MACHINE,
		rootName:     "HKLM",
		runPath:      `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Run`,
		approvedPath: `SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run32`,
		user:         "所有用户（32 位）",
	},
}

// ListWindows 返回当前用户与所有用户的 Run 启动项。
func ListWindows() []Item {
	var items []Item
	for _, src := range runSources {
		names, err := winreg.ValueNames(src.root, src.runPath)
		if err != nil {
			continue
		}
		for _, name := range names {
			command, ok := winreg.GetString(src.root, src.runPath, name)
			if !ok || strings.TrimSpace(command) == "" {
				continue
			}
			exe := resolveExecutable(command)
			version := winapi.ReadFileVersion(exe)
			enabled := runEnabled(src, name)
			items = append(items, Item{
				ID:        "run|" + src.rootName + "|" + strings.ToLower(src.runPath) + "|" + strings.ToLower(name),
				Kind:      KindRun,
				Enabled:   enabled,
				Key:       name,
				Name:      programDisplayName(exe, version, command),
				Publisher: version.CompanyName,
				User:      src.user,
				File:      exe,
				Detail:    "Run：" + src.runPath,
				RootName:  src.rootName,
				Path:      src.runPath,
				ValueName: name,
			})
		}
	}
	return items
}

func runEnabled(src runSource, name string) bool {
	data, ok := winreg.GetBinary(src.root, src.approvedPath, name)
	if !ok || len(data) < 4 {
		return true
	}
	state := binary.LittleEndian.Uint32(data[:4])
	return state != 3
}

func setRunEnabled(src runSource, name string, enabled bool) error {
	data := make([]byte, 12)
	if current, ok := winreg.GetBinary(src.root, src.approvedPath, name); ok {
		copy(data, current)
	}
	state := uint32(2)
	if !enabled {
		state = 3
	}
	binary.LittleEndian.PutUint32(data[:4], state)
	if err := winreg.SetBinary(src.root, src.approvedPath, name, data); err != nil {
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return errNeedAdmin
		}
		return fmt.Errorf("写入启动项状态失败：%w", err)
	}
	return nil
}

func findRunSource(rootName, path string) (runSource, bool) {
	for _, src := range runSources {
		if src.rootName == rootName && strings.EqualFold(src.runPath, path) {
			return src, true
		}
	}
	return runSource{}, false
}

// ListTasks 通过系统自带 schtasks 查询全部计划任务。
func ListTasks() []Item {
	text, err := winapi.RunHidden("schtasks.exe", "/Query", "/FO", "CSV", "/V", "/NH")
	if err != nil && text == "" {
		return nil
	}
	reader := csv.NewReader(strings.NewReader(text))
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	rows, err := reader.ReadAll()
	if err != nil {
		return nil
	}
	var items []Item
	for _, row := range rows {
		if len(row) < 15 {
			continue
		}
		name := strings.TrimSpace(row[1])
		if name == "" {
			continue
		}
		command := strings.TrimSpace(row[8])
		author := strings.TrimSpace(row[7])
		state := strings.TrimSpace(row[11])
		user := strings.TrimSpace(row[14])
		// Windows 自带任务和以 SYSTEM 等系统账户、用户组或其他账户运行的任务
		// 不属于当前用户的启动管理范围，默认隐藏。
		builtin := isBuiltinTaskName(name) || !taskRunsForCurrentUser(user)
		if author == "" || author == "N/A" {
			author = ""
		}
		exe := resolveExecutable(command)
		version := winapi.ReadFileVersion(exe)
		if author == "" {
			author = version.CompanyName
		}
		if user == "" || user == "N/A" {
			user = "—"
		}
		enabled := !isDisabledText(state)
		display := strings.TrimPrefix(name, `\`)
		items = append(items, Item{
			ID:        "task|" + strings.ToLower(name),
			Kind:      KindTask,
			Enabled:   enabled,
			Key:       display,
			Name:      programDisplayName(exe, version, command),
			Publisher: author,
			User:      user,
			File:      exe,
			Detail:    "计划任务：" + display,
			TaskName:  name,
			Builtin:   builtin,
		})
	}
	return items
}

func isDisabledText(value string) bool {
	v := strings.ToLower(strings.TrimSpace(value))
	if v == "disabled" || v == "已禁用" || v == "禁用" {
		return true
	}
	return strings.Contains(v, "disabled") || strings.Contains(v, "已禁用")
}

// isBuiltinTaskName 判断计划任务是否为 Windows 自带任务。
// 系统自带任务统一登记在 \Microsoft\ 路径下，第三方任务在根路径或厂商目录，
// 只重点展示第三方任务的口径。
func isBuiltinTaskName(name string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(name)), `\microsoft\`)
}

// taskRunsForCurrentUser 报告计划任务是否以当前用户身份运行。
// 以 SYSTEM、NETWORK SERVICE 等系统服务账户，Users、Everyone 等组账户，
// 或其他用户账户运行的任务不属于当前用户的启动管理范围，默认隐藏。
func taskRunsForCurrentUser(runAs string) bool {
	value := strings.ToLower(strings.TrimSpace(runAs))
	if value == "" || value == "n/a" || value == "—" {
		return true
	}
	account := value
	if idx := strings.LastIndex(account, `\`); idx >= 0 {
		account = account[idx+1:]
	}
	switch account {
	case "system", "network service", "local service",
		"s-1-5-18", "s-1-5-19", "s-1-5-20",
		"users", "everyone", "authenticated users", "interactive":
		return false
	}
	current := strings.ToLower(strings.TrimSpace(os.Getenv("USERNAME")))
	if current == "" || account == "" {
		return true
	}
	// 全名（含机器名/域名前缀）与本地名都要对上才算当前用户；
	// 域账户 DOM\lai 与本地 lai 是不同账户，不能只比末段。
	machine := strings.ToLower(strings.TrimSpace(os.Getenv("COMPUTERNAME")))
	return value == machine+`\`+current || account == current
}

// menuEntry 汇总一个右键菜单 COM 处理器的全部登记点。
type menuEntry struct {
	paths   []string
	clsid   string
	display string
	dll     string
	version winapi.FileVersion
	builtin bool
}

// ListContextMenus 按对象类别枚举右键菜单：
// 只扫 File(*)、Directory、Drive、Folder 四类对象，COM 处理器与静态动词
// 逐条列出不按 CLSID 合并，并排除 Windows 系统内置项。
// 一个条目一行，键值列为注册键名/动词名，程序列为 DLL 或命令。
func ListContextMenus() []Item {
	roots := []struct {
		root     registry.Key
		rootName string
		classes  string
		user     string
	}{
		{root: registry.CURRENT_USER, rootName: "HKCU", classes: `Software\Classes`, user: "当前用户"},
		{root: registry.LOCAL_MACHINE, rootName: "HKLM", classes: `SOFTWARE\Classes`, user: "所有用户"},
	}
	seen := make(map[string]bool)
	var items []Item
	for _, r := range roots {
		for _, class := range menuClassOrder {
			// COM 处理器：shellex\ContextMenuHandlers 下的第三方登记逐条列出。
			base := r.classes + `\` + class + `\shellex\ContextMenuHandlers`
			if names, err := winreg.SubKeys(r.root, base); err == nil {
				for _, name := range names {
					path := base + `\` + name
					clsid := strings.TrimSpace(mustString(r.root, path, ""))
					if clsid == "" || !strings.HasPrefix(clsid, "{") {
						// 默认值不是 CLSID（如「Taskband Pin」），改用键名。
						clsid = name
					}
					clsid = canonicalCLSID(clsid)
					if isBuiltinHandlerName(name) {
						continue
					}
					display, dll := resolveCLSID(r.root, r.classes, clsid)
					if isWindowsBuiltinDLL(dll) {
						continue
					}
					// 键值列用注册键名；GUID 键名时退回登记显示名。
					key := name
					if strings.HasPrefix(strings.TrimPrefix(name, "-"), "{") {
						regDefault := strings.TrimSpace(mustString(r.root, path, ""))
						if regDefault != "" && !strings.HasPrefix(regDefault, "{") {
							key = regDefault
						} else if display != "" {
							key = display
						}
					}
					id := "menu|" + r.rootName + "|" + strings.ToLower(path)
					if seen[id] {
						continue
					}
					seen[id] = true
					version := winapi.ReadFileVersion(dll)
					items = append(items, Item{
						ID:        id,
						Kind:      KindMenu,
						Enabled:   !isMenuBlocked(clsid),
						Key:       key,
						Name:      display,
						Publisher: version.CompanyName,
						User:      r.user,
						File:      dll,
						Detail:    menuClassLabel(class),
						RootName:  r.rootName,
						Path:      path,
						Paths:     []string{path},
						CLSID:     clsid,
						Builtin:   false,
					})
				}
			}
			// 静态动词：shell\<verb>\command，排除 Windows 自带动词。
			items = append(items, listStaticVerbs(r, class, seen)...)
		}
	}
	return items
}

// menuClassOrder 是右键菜单登记类别的固定展示顺序（四类对象）。
var menuClassOrder = []string{
	`*`,
	`Directory`,
	`Drive`,
	`Folder`,
}

// menuClassLabel 把注册表类别名映射成展示名（* 显示为 File）。
func menuClassLabel(class string) string {
	if class == `*` {
		return "File"
	}
	return class
}

// builtinStaticVerbs 是 Windows 自带的静态动词键名，不属于第三方右键菜单。
var builtinStaticVerbs = map[string]bool{
	"cmd":                          true,
	"find":                         true,
	"open":                         true,
	"opennewprocess":               true,
	"opennewwindow":                true,
	"explore":                      true,
	"wsl":                          true,
	"updateencryptionsettings":     true,
	"updateencryptionsettingswork": true,
	// Powershell（5.x）随 Windows 登记；PowerShell7x64 与 runas（获取超级管理员权限）
	// 是第三方软件登记的功能项，应显示，不在此列。
	"powershell": true,
}

// listStaticVerbs 枚举一个对象类别下的静态 shell 动词（\<class>\shell\<verb>\command）。
// 只列出第三方动词：排除 Windows 自带动词（runas/cmd/Powershell/WSL 等）、
// explorer.exe 系统 UI 动词与无 command 的纯 UI 登记。
func listStaticVerbs(r struct {
	root     registry.Key
	rootName string
	classes  string
	user     string
}, class string, seen map[string]bool) []Item {
	base := r.classes + `\` + class + `\shell`
	names, err := winreg.SubKeys(r.root, base)
	if err != nil {
		return nil
	}
	var items []Item
	for _, verb := range names {
		if builtinStaticVerbs[strings.ToLower(verb)] {
			continue
		}
		verbPath := base + `\` + verb
		command := subKeyDefault(r.root, verbPath, "command")
		subMenu := strings.TrimSpace(mustString(r.root, verbPath, "ExtendedSubCommandsKey"))
		id := "menuverb|" + r.rootName + "|" + strings.ToLower(verbPath)
		if seen[id] {
			continue
		}
		seen[id] = true
		if command == "" && subMenu == "" {
			continue
		}
		display := strings.TrimSpace(mustString(r.root, verbPath, "MUIVerb"))
		if display == "" {
			display = strings.TrimSpace(mustString(r.root, verbPath, ""))
		}
		// 显示名常见 @dll,-id 形式的资源间接字符串（如「在此处打开命令提示符」）。
		display = winapi.IndirectString(display)
		display = strings.ReplaceAll(display, "&", "")
		if display == "" {
			display = verb
		}
		file := command
		if file == "" {
			file = subMenu + "（级联子菜单）"
		}
		publisher := ""
		if exe := resolveExecutable(command); exe != "" {
			if isSystemBinary(exe) {
				continue
			}
			publisher = winapi.ReadFileVersion(exe).CompanyName
		}
		items = append(items, Item{
			ID:        id,
			Kind:      KindMenu,
			Enabled:   !winreg.ValueExists(r.root, verbPath, "ProgrammaticAccessOnly"),
			Key:       display,
			Name:      display,
			Publisher: publisher,
			User:      r.user,
			File:      file,
			Detail:    menuClassLabel(class),
			RootName:  r.rootName,
			Path:      verbPath,
			Paths:     []string{verbPath},
			Builtin:   false,
		})
	}
	return items
}

// subKeyDefault 读取子键的默认值；键或值不存在时返回空字符串。
func subKeyDefault(root registry.Key, path, sub string) string {
	value, _ := winreg.GetString(root, path+`\`+sub, "")
	return strings.TrimSpace(value)
}

// isSystemBinary 报告可执行文件是否为系统目录下的资源管理器 UI 动词（如 find/open）。
func isSystemBinary(exe string) bool {
	systemExe := strings.ToLower(filepath.Join(os.Getenv("SystemRoot"), "explorer.exe"))
	return strings.EqualFold(filepath.Clean(exe), systemExe)
}

// builtinHandlerNames 是 Windows 自带的 COM 右键处理器键名，随系统登记、不可删除。
var builtinHandlerNames = map[string]bool{
	"New":                          true,
	"Sharing":                      true,
	"SendTo":                       true,
	"Open With":                    true,
	"CopyAsPathMenu":               true,
	"WorkFolders":                  true,
	"EnhancedStorageShell":         true,
	"PintoStartScreen":             true,
	"FileSyncEx":                   true,
	"ModernSharing":                true,
	"OfflineFilesLaunchSyncCenter": true,
	"EncryptionMenu":               true,
	"Open With EncryptionMenu":     true,
	"UpdateEncryptionSettings":     true,
	"UpdateEncryptionSettingsWork": true,
	"LibraryFolder":                true,
	// ContMenu（{FCF608CF-5716-47C3-A1A8-991D873AF72B}）在本机无 InprocServer32 登记，
	// 是残留的死登记，应显示出来供用户清理，不算 Windows 内置。
	"VSSShellExt":                            true,
	"{4648F940-EFE3-4BAB-9211-3BE45CD5029D}": true,
}

// isBuiltinHandlerName 报告处理器键名是否为 Windows 内置组件：
// 内置名单内的可读名，或以 GUID 形式登记的系统组件。
// GUID 登记的处理器仍会解析 CLSID 的 DLL：落在 Windows 目录才当系统组件，
// 软件以 GUID 形式注册的（如 StartIsBack）不算内置。
func isBuiltinHandlerName(name string) bool {
	if builtinHandlerNames[name] {
		return true
	}
	if strings.HasPrefix(name, "OneDrive") {
		return true
	}
	trimmed := strings.TrimPrefix(name, "-")
	if !strings.HasPrefix(trimmed, "{") || !strings.HasSuffix(trimmed, "}") || strings.Count(trimmed, "-") != 4 {
		return false
	}
	return builtinGUIDDLLs[strings.ToLower(trimmed)]
}

// builtinGUIDDLLs 是以 GUID 键名登记、但确认属于 Windows 自带的处理器。
var builtinGUIDDLLs = map[string]bool{
	"{90aa3a4e-1cba-4233-b8bb-535773d48449}": true, // Taskband Pin（shell32.dll）
	"{a2a9545d-a0c2-42b4-9708-a0b2badd77c8}": true, // Start Menu Pin（shell32.dll）
	"{f81e9010-6ea4-11ce-a7ff-00aa003ca9f6}": true, // Sharing（rshx32.dll）
	"{7ba4c740-9e81-11cf-99d3-00aa004ae837}": true, // SendTo（sendmail.dll）
	"{09799afb-ad67-11d1-abcd-00c04fc30936}": true, // Open With（shell32.dll）
	"{d969a300-e7ff-11d0-a93b-00a0c90f2719}": true, // New（shell32.dll）
	"{f3d06e7c-1e45-4a26-847e-f9fcdee59be0}": true, // Copy As Path（shell32.dll）
	"{2854f705-3548-414c-a113-93e27c808c85}": true, // Enhanced Storage（ehstorshell.dll）
	"{470c0ebd-5d73-4d58-9ced-e91e22e23282}": true, // Pin To Start Screen（shell32.dll）
	"{a470f8cf-a1e8-4f65-8335-227475aa5c46}": true, // Encryption Menu（shell32.dll / efsui.dll）
}

// isWindowsBuiltinDLL 报告处理器 DLL 是否位于 Windows 目录——
// GUID 键名未收录时以此兜底，防止软件以 GUID 形式注册被误判为内置。
func isWindowsBuiltinDLL(dll string) bool {
	return isUnderWindowsDir(dll)
}

// isUnderWindowsDir 报告路径（展开后）是否位于 Windows 目录下。
func isUnderWindowsDir(path string) bool {
	windowsDir := strings.ToLower(os.Getenv("SystemRoot") + `\`)
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(path)), windowsDir)
}

func mustString(root registry.Key, path, name string) string {
	value, _ := winreg.GetString(root, path, name)
	return value
}

func canonicalCLSID(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if !strings.HasPrefix(value, "{") && len(value) == 36 && strings.Count(value, "-") == 4 {
		return "{" + value + "}"
	}
	return value
}

func resolveCLSID(root registry.Key, classes, clsid string) (display, dll string) {
	candidates := []struct {
		root    registry.Key
		classes string
	}{
		{root: root, classes: classes},
		{root: registry.LOCAL_MACHINE, classes: `SOFTWARE\Classes`},
		{root: registry.LOCAL_MACHINE, classes: `SOFTWARE\WOW6432Node\Classes`},
		{root: registry.CURRENT_USER, classes: `Software\Classes`},
	}
	for _, c := range candidates {
		base := c.classes + `\CLSID\` + clsid
		if !winreg.Exists(c.root, base) {
			continue
		}
		if display == "" {
			display = strings.TrimSpace(mustString(c.root, base, ""))
		}
		if dll == "" {
			inproc := base + `\InprocServer32`
			if raw := strings.TrimSpace(mustString(c.root, inproc, "")); raw != "" {
				dll = resolvePath(raw)
			}
		}
	}
	return display, dll
}

func resolvePath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	path = resolveRootPath(path)
	path = os.ExpandEnv(path)
	path = strings.Trim(path, `"`)
	return path
}

// resolveRootPath 展开 DLL/EXE 路径里常见的注册表缩写与环境变量形式。
func resolveRootPath(path string) string {
	lower := strings.ToLower(path)
	if strings.HasPrefix(lower, `\systemroot\`) {
		return os.Getenv("SystemRoot") + path[len(`\systemroot`):]
	}
	if strings.HasPrefix(lower, `%systemroot%\`) {
		return os.Getenv("SystemRoot") + path[len(`%systemroot%`):]
	}
	if strings.HasPrefix(lower, `\windows\`) {
		return os.Getenv("SystemRoot") + path[len(`\windows`):]
	}
	if strings.HasPrefix(lower, `system32\`) || strings.HasPrefix(lower, `syswow64\`) {
		return os.Getenv("SystemRoot") + `\` + path
	}
	if strings.HasPrefix(path, `\??\`) {
		return strings.TrimPrefix(path, `\??\`)
	}
	return path
}

func resolveExecutable(command string) string {
	command = strings.TrimSpace(command)
	if command == "" {
		return ""
	}
	if strings.HasPrefix(command, `\SystemRoot\`) || strings.HasPrefix(strings.ToLower(command), `\systemroot\`) {
		rest := command[len(`\SystemRoot\`):]
		command = os.Getenv("SystemRoot") + `\` + rest
	}
	exe := winapi.ExtractExecutable(command)
	if exe == "" {
		return ""
	}
	exe = strings.Trim(exe, `"`)
	if strings.Contains(exe, "%") {
		exe = os.ExpandEnv(exe)
	}
	if !strings.ContainsAny(exe, `\/:`) {
		lower := strings.ToLower(exe)
		if lower == "rundll32" || lower == "rundll32.exe" {
			exe = filepath.Join(os.Getenv("SystemRoot"), "System32", "rundll32.exe")
		}
	}
	return exe
}

// programDisplayName 给启动项一个可读的程序名：优先版本资源里的文件描述，
// 其次可执行文件基名，最后退回原始命令。
func programDisplayName(exe string, version winapi.FileVersion, fallback string) string {
	if version.Description != "" {
		return version.Description
	}
	if exe != "" {
		base := filepath.Base(exe)
		if ext := filepath.Ext(base); ext != "" {
			base = strings.TrimSuffix(base, ext)
		}
		if base != "" && base != "." && base != string(filepath.Separator) {
			return base
		}
	}
	return strings.TrimSpace(fallback)
}

func isMenuBlocked(clsid string) bool {
	if clsid == "" {
		return false
	}
	keys := []struct {
		root registry.Key
		path string
	}{
		{registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Shell Extensions\Blocked`},
		{registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Shell Extensions\Blocked`},
	}
	for _, k := range keys {
		if winreg.ValueExists(k.root, k.path, clsid) {
			return true
		}
	}
	return false
}

// ListServices 枚举 Win32 服务并读取可执行文件与启动类型。
func ListServices() []Item {
	services := winapi.ListServices()
	items := make([]Item, 0, len(services))
	for _, svc := range services {
		exe := resolveExecutable(svc.BinaryPath)
		if exe == "" {
			exe = strings.TrimSpace(svc.BinaryPath)
		}
		version := winapi.ReadFileVersion(exe)
		name := svc.DisplayName
		if name == "" {
			name = svc.Name
		}
		user := svc.LogOnAs
		if user == "" {
			user = "LocalSystem"
		}
		items = append(items, Item{
			ID:         "service|" + strings.ToLower(svc.Name),
			Kind:       KindService,
			Enabled:    svc.Enabled,
			Key:        svc.Name,
			Name:       name,
			Publisher:  version.CompanyName,
			User:       user,
			File:       exe,
			Detail:     fmt.Sprintf("%s · %s", svc.StartLabel, svc.Status),
			ServiceKey: svc.Name,
			Builtin:    isBuiltinService(exe, user),
		})
	}
	return items
}

// isBuiltinService 报告服务是否为 Windows 自带服务：
// svchost.exe 是 Windows 服务通用宿主，登记在它下面的服务一律视为自带；
// 其余服务只要可执行文件位于 Windows 目录（含 Microsoft.NET、WinSxS 等子目录）
// 即算自带——Windows 组件不都跑系统账户（如 NetworkService 下的 aspnet_state、
// MSDTC、sppsvc），账户判断兜不住，路径才是主条件。
// 登记在 Program Files 的微软组件（Office Source Engine、Windows Media Player
// 网络共享、Visual Studio Installer Elevation Service 等）以文件版本信息的
// 微软发行商兜底识别；文件无版本信息时按非内置处理，避免误杀第三方服务。
func isBuiltinService(exe, logOnAs string) bool {
	exePath := strings.ToLower(strings.TrimSpace(exe))
	if exePath == "" {
		return false
	}
	if base := strings.ToLower(filepath.Base(exePath)); base == "svchost.exe" {
		return true
	}
	if isUnderWindowsDir(exePath) {
		return true
	}
	return winapi.IsMicrosoftFile(exe)
}

var errNeedAdmin = tweaks.ErrNeedAdmin

// SetEnabled 启用或禁用启动项，具体方式取决于类别。
func SetEnabled(item Item, enabled bool) error {
	switch item.Kind {
	case KindRun:
		src, ok := findRunSource(item.RootName, item.Path)
		if !ok {
			return errors.New("未找到启动项注册表位置")
		}
		return setRunEnabled(src, item.ValueName, enabled)
	case KindTask:
		args := []string{"/Change", "/TN", item.TaskName}
		if enabled {
			args = append(args, "/ENABLE")
		} else {
			args = append(args, "/DISABLE")
		}
		return runSchtasks(args...)
	case KindMenu:
		return setMenuEnabled(item, enabled)
	case KindService:
		startType := uint32(windows.SERVICE_DEMAND_START)
		if !enabled {
			startType = windows.SERVICE_DISABLED
		}
		if err := winapi.SetServiceStartType(item.ServiceKey, startType); err != nil {
			if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
				return errNeedAdmin
			}
			return err
		}
		return nil
	}
	return errors.New("未知的启动项类别")
}

func setMenuEnabled(item Item, enabled bool) error {
	if item.CLSID == "" {
		return setStaticVerbEnabled(item, enabled)
	}
	hklmBlocked := `SOFTWARE\Microsoft\Windows\CurrentVersion\Shell Extensions\Blocked`
	hkcuBlocked := `Software\Microsoft\Windows\CurrentVersion\Shell Extensions\Blocked`
	if enabled {
		if winreg.ValueExists(registry.LOCAL_MACHINE, hklmBlocked, item.CLSID) {
			if err := winreg.DeleteValue(registry.LOCAL_MACHINE, hklmBlocked, item.CLSID); err != nil {
				if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
					return errNeedAdmin
				}
				return fmt.Errorf("恢复右键菜单失败：%w", err)
			}
		}
		if winreg.ValueExists(registry.CURRENT_USER, hkcuBlocked, item.CLSID) {
			if err := winreg.DeleteValue(registry.CURRENT_USER, hkcuBlocked, item.CLSID); err != nil {
				return fmt.Errorf("恢复右键菜单失败：%w", err)
			}
		}
		return nil
	}
	label := item.Name
	if label == "" {
		label = item.CLSID
	}
	if err := winreg.SetString(registry.CURRENT_USER, hkcuBlocked, item.CLSID, label); err != nil {
		return fmt.Errorf("禁用右键菜单失败：%w", err)
	}
	return nil
}

// setStaticVerbEnabled 用微软官方的静态动词属性切换右键菜单显示：
// 禁用时写入 ProgrammaticAccessOnly（菜单不再出现但保留编程访问），
// 启用时删除该值。不改动词键本身，完全可逆。
func setStaticVerbEnabled(item Item, enabled bool) error {
	root := rootKey(item.RootName)
	if enabled {
		if winreg.ValueExists(root, item.Path, "ProgrammaticAccessOnly") {
			if err := winreg.DeleteValue(root, item.Path, "ProgrammaticAccessOnly"); err != nil {
				if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
					return errNeedAdmin
				}
				return fmt.Errorf("恢复右键菜单失败：%w", err)
			}
		}
		return nil
	}
	if err := winreg.SetString(root, item.Path, "ProgrammaticAccessOnly", ""); err != nil {
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return errNeedAdmin
		}
		return fmt.Errorf("禁用右键菜单失败：%w", err)
	}
	return nil
}

// menuRootForPath 按登记路径判断右键菜单登记在 HKCU 还是 HKLM：
// HKLM 的登记路径形如 SOFTWARE\Classes\…（HKLM 根下本就无 Software 前缀的
// 只有一种形态），HKCU 的是 Software\Classes\…；两者小写化后前缀相同，
// 不能用前缀区分——HKLM 路径误判成 HKCU 后 DeleteTree 打不开键、
// ErrNotExist 被吞，Delete 会静默返回 nil 而键原封不动。
// 因此用「SOFTWARE\ 开头且非 Software\」区分：HKCU 登记路径恒以
// Software\ 开头，HKLM 登记路径恒以 SOFTWARE\ 开头。
func menuRootForPath(path string) registry.Key {
	if strings.HasPrefix(path, `Software\`) {
		return registry.CURRENT_USER
	}
	return registry.LOCAL_MACHINE
}

// sortMenuPathsUserFirst 把 HKCU 的登记点排到前面，批量删除时先删无需提权的部分。
func sortMenuPathsUserFirst(paths []string) []string {
	sorted := append([]string(nil), paths...)
	stable := func(path string) bool { return menuRootForPath(path) == registry.CURRENT_USER }
	for i, j := 0, 0; i < len(sorted); i++ {
		if stable(sorted[i]) {
			sorted[i], sorted[j] = sorted[j], sorted[i]
			j++
		}
	}
	return sorted
}

// menuRegistrationPaths 返回右键菜单处理器当前在注册表里的全部登记点。
// 优先返回列表构建时保存的路径，路径已不存在时退回重新扫描，
// 保证「按处理器删除」不会遗漏新登记的类别。
// 返回新切片，不改写 item.Paths 的底层数组（它与界面持有的 Item 共享）。
func menuRegistrationPaths(item Item) []string {
	paths := item.Paths
	if len(paths) == 0 && item.Path != "" {
		paths = []string{item.Path}
	}
	live := make([]string, 0, len(paths))
	for _, path := range paths {
		if winreg.Exists(menuRootForPath(path), path) {
			live = append(live, path)
		}
	}
	if len(live) == 0 && item.Path != "" {
		live = append(live, item.Path)
	}
	return live
}

// deleteStaticVerb 删除静态动词的整个动词键。
func deleteStaticVerb(item Item) error {
	root := rootKey(item.RootName)
	if err := winreg.DeleteTree(root, item.Path); err != nil {
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return errNeedAdmin
		}
		return fmt.Errorf("删除右键菜单注册失败：%w", err)
	}
	return nil
}

func runSchtasks(args ...string) error {
	text, err := winapi.RunHidden("schtasks.exe", args...)
	if err == nil {
		return nil
	}
	lower := strings.ToLower(text)
	if strings.Contains(lower, "access is denied") || strings.Contains(text, "拒绝访问") {
		return errNeedAdmin
	}
	if text != "" {
		return fmt.Errorf("计划任务操作失败：%s", text)
	}
	return fmt.Errorf("计划任务操作失败：%w", err)
}

func rootKey(name string) registry.Key {
	if name == "HKCU" {
		return registry.CURRENT_USER
	}
	return registry.LOCAL_MACHINE
}

// Delete 删除启动项：Run 删除注册表值，计划任务删除任务，右键菜单删除处理程序注册，服务删除服务。
func Delete(item Item) error {
	switch item.Kind {
	case KindRun:
		if err := winreg.DeleteValue(rootKey(item.RootName), item.Path, item.ValueName); err != nil && !errors.Is(err, registry.ErrNotExist) {
			if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
				return errNeedAdmin
			}
			return fmt.Errorf("删除启动项失败：%w", err)
		}
		if src, ok := findRunSource(item.RootName, item.Path); ok {
			if winreg.ValueExists(src.root, src.approvedPath, item.ValueName) {
				if err := winreg.DeleteValue(src.root, src.approvedPath, item.ValueName); err != nil && !errors.Is(err, windows.ERROR_ACCESS_DENIED) && !errors.Is(err, registry.ErrNotExist) {
					return fmt.Errorf("清理启动项状态失败：%w", err)
				}
			}
		}
		return nil
	case KindTask:
		return runSchtasks("/Delete", "/TN", item.TaskName, "/F")
	case KindMenu:
		if item.CLSID == "" {
			return deleteStaticVerb(item)
		}
		// 同一处理器的全部登记点一起删除，避免只删一处后菜单仍从其他类别出现。
		// HKCU 的登记点无需管理员权限，放在前面先删；遇到 HKLM 拒绝时
		// 已删除的 HKCU 点保持删除状态，提示用户提权后重试即可删完剩余登记点。
		paths := menuRegistrationPaths(item)
		paths = sortMenuPathsUserFirst(paths)
		for _, path := range paths {
			if err := winreg.DeleteTree(menuRootForPath(path), path); err != nil {
				if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
					return errNeedAdmin
				}
				return fmt.Errorf("删除右键菜单注册失败：%w", err)
			}
		}
		return nil
	case KindService:
		if err := winapi.DeleteService(item.ServiceKey); err != nil {
			if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
				return errNeedAdmin
			}
			return err
		}
		return nil
	}
	return errors.New("未知的启动项类别")
}
