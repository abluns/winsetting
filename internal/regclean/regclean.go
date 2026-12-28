// Package regclean 对注册表中可安全判定的残留引用进行保守扫描与修复。
package regclean

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"com.aimole/winsetting/internal/winapi"
	"com.aimole/winsetting/internal/winreg"
)

// Category 描述一个注册表清理类别。
type Category struct {
	ID      string
	Label   string
	Default bool
}

// 扫描类别标识。
const (
	CatSharedDLL   = "missing_shared_dll"
	CatFonts       = "font_residue"
	CatStartup     = "startup_entries"
	CatExtensions  = "unused_extension"
	CatAppPaths    = "app_paths"
	CatActiveX     = "activex"
	CatHelp        = "help_files"
	CatMuiCache    = "mui_cache"
	CatTypeLib     = "type_library"
	CatSounds      = "sound_events"
	CatInstaller   = "installer"
	CatUninstaller = "invalid_software"
)

// Categories 返回扫描窗口中显示的类别。
func Categories() []Category {
	return []Category{
		{ID: CatSharedDLL, Label: "缺失的共享 DLL 文件", Default: true},
		{ID: CatFonts, Label: "字体残留", Default: true},
		{ID: CatStartup, Label: "启动运行项目", Default: true},
		{ID: CatExtensions, Label: "未使用的文件扩展名", Default: true},
		{ID: CatAppPaths, Label: "软件路径", Default: true},
		{ID: CatActiveX, Label: "ActiveX 控件类标识", Default: true},
		{ID: CatHelp, Label: "帮助文件", Default: true},
		{ID: CatMuiCache, Label: "MUI 缓存", Default: true},
		{ID: CatTypeLib, Label: "类型库", Default: true},
		{ID: CatSounds, Label: "声音事件", Default: true},
		{ID: CatInstaller, Label: "安装程序", Default: true},
		{ID: CatUninstaller, Label: "无效的软件", Default: true},
	}
}

// Finding 是一条扫描出的无效注册表引用。
type Finding struct {
	ID            string
	Category      string
	CategoryLabel string
	Description   string
	Location      string
	RootName      string
	Path          string
	Name          string
	DeleteKey     bool
}

func rootKey(name string) registry.Key {
	if name == "HKCU" {
		return registry.CURRENT_USER
	}
	return registry.LOCAL_MACHINE
}

func findingFor(category, label, rootName, path, name string, deleteKey bool, desc string) Finding {
	location := rootName + `\` + path
	if name != "" {
		location += `\` + name
	}
	idPart := path
	if name != "" {
		idPart += "|" + name
	}
	return Finding{
		ID:            rootName + "|" + strings.ToLower(idPart) + "|" + category,
		Category:      category,
		CategoryLabel: label,
		Description:   desc,
		Location:      location,
		RootName:      rootName,
		Path:          path,
		Name:          name,
		DeleteKey:     deleteKey,
	}
}

func fileExists(path string) bool {
	if path == "" {
		return true
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func dirExists(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// isEmptyKey 报告注册表项是否存在且既没有值也没有子项。
func isEmptyKey(root registry.Key, path string) bool {
	if !winreg.Exists(root, path) {
		return false
	}
	values, err := winreg.ValueNames(root, path)
	if err != nil || len(values) > 0 {
		return false
	}
	children, err := winreg.SubKeys(root, path)
	return err == nil && len(children) == 0
}

func expandPath(value string) string {
	value = strings.TrimSpace(value)
	value = strings.Trim(value, `"`)
	if value == "" {
		return ""
	}
	lower := strings.ToLower(value)
	if strings.HasPrefix(lower, `\systemroot\`) {
		value = os.Getenv("SystemRoot") + value[len(`\systemroot`):]
	}
	return strings.Trim(winapi.ExpandEnv(value), `"`)
}

// isSystemPath 报告路径是否位于 Windows 或 Microsoft 共享组件目录下（系统组件不按残留清理）。
func isSystemPath(path string) bool {
	root := strings.ToLower(filepath.Clean(os.Getenv("SystemRoot")))
	if root != "" && root != "." {
		p := strings.ToLower(filepath.Clean(path))
		if p == root || strings.HasPrefix(p, root+`\`) {
			return true
		}
	}
	p := strings.ToLower(filepath.Clean(path))
	for _, env := range []string{"CommonProgramFiles", "CommonProgramFiles(x86)"} {
		shared := strings.ToLower(filepath.Clean(os.Getenv(env)))
		if shared == "" || shared == "." {
			continue
		}
		for _, sub := range []string{`microsoft shared`, `system`} {
			dir := shared + `\` + sub
			if p == dir || strings.HasPrefix(p, dir+`\`) {
				return true
			}
		}
	}
	return false
}

// appExeExists 判断登记的程序路径是否有效；360 等软件会把登记写成安装根目录，
// 而真正的 exe 在下面的 Application 子目录里。
func appExeExists(path string) bool {
	if fileExists(path) {
		return true
	}
	return fileExists(filepath.Join(filepath.Dir(path), "Application", filepath.Base(path)))
}

func looksLikePath(value string) bool {
	return strings.Contains(value, `:\`) || strings.HasPrefix(value, `\\`)
}

// Scan 按选中的类别扫描注册表，返回可安全删除的无效引用。
func Scan(ids []string) []Finding {
	selected := make(map[string]bool, len(ids))
	for _, id := range ids {
		selected[id] = true
	}
	var findings []Finding
	add := func(list []Finding) {
		findings = append(findings, list...)
	}
	if selected[CatSharedDLL] {
		add(scanSharedDLL())
	}
	if selected[CatFonts] {
		add(scanFonts())
	}
	if selected[CatStartup] {
		add(scanStartup())
	}
	if selected[CatExtensions] {
		add(scanExtensions())
	}
	if selected[CatAppPaths] {
		add(scanAppPaths())
	}
	if selected[CatActiveX] {
		add(scanActiveX())
	}
	if selected[CatHelp] {
		add(scanHelp())
	}
	if selected[CatMuiCache] {
		add(scanMuiCache())
	}
	if selected[CatTypeLib] {
		add(scanTypeLib())
	}
	if selected[CatSounds] {
		add(scanSounds())
	}
	if selected[CatInstaller] {
		add(scanInstaller())
	}
	if selected[CatUninstaller] {
		add(scanUninstaller())
	}
	return findings
}

func scanSharedDLL() []Finding {
	label := "缺失的共享 DLL 文件"
	var findings []Finding
	paths := []struct {
		root     registry.Key
		rootName string
		path     string
	}{
		{registry.LOCAL_MACHINE, "HKLM", `SOFTWARE\Microsoft\Windows\CurrentVersion\SharedDLLs`},
		{registry.LOCAL_MACHINE, "HKLM", `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\SharedDLLs`},
	}
	for _, item := range paths {
		names, err := winreg.ValueNames(item.root, item.path)
		if err != nil {
			continue
		}
		for _, name := range names {
			if !looksLikePath(name) {
				continue
			}
			path := expandPath(name)
			if path != "" && !fileExists(path) {
				findings = append(findings, findingFor(CatSharedDLL, label, item.rootName, item.path, name, false, "共享 DLL 已不存在："+path))
			}
		}
	}
	return findings
}

func scanFonts() []Finding {
	label := "字体残留"
	path := `SOFTWARE\Microsoft\Windows NT\CurrentVersion\Fonts`
	names, err := winreg.ValueNames(registry.LOCAL_MACHINE, path)
	if err != nil {
		return nil
	}
	var findings []Finding
	for _, name := range names {
		value, ok := winreg.GetString(registry.LOCAL_MACHINE, path, name)
		if !ok {
			continue
		}
		raw := strings.TrimSpace(value)
		if raw == "" {
			continue
		}
		resolved := expandPath(raw)
		if resolved == "" {
			continue
		}
		if !strings.ContainsAny(resolved, `\/:`) {
			resolved = filepath.Join(os.Getenv("SystemRoot"), "Fonts", resolved)
		} else if !filepath.IsAbs(resolved) {
			resolved = filepath.Join(os.Getenv("SystemRoot"), "Fonts", resolved)
		}
		if !fileExists(resolved) {
			findings = append(findings, findingFor(CatFonts, label, "HKLM", path, name, false, "字体文件不存在："+resolved))
		}
	}
	return findings
}

func scanStartup() []Finding {
	label := "启动运行项目"
	targets := []struct {
		root     registry.Key
		rootName string
		path     string
	}{
		{registry.CURRENT_USER, "HKCU", `Software\Microsoft\Windows\CurrentVersion\Run`},
		{registry.CURRENT_USER, "HKCU", `Software\Microsoft\Windows\CurrentVersion\RunOnce`},
		{registry.LOCAL_MACHINE, "HKLM", `SOFTWARE\Microsoft\Windows\CurrentVersion\Run`},
		{registry.LOCAL_MACHINE, "HKLM", `SOFTWARE\Microsoft\Windows\CurrentVersion\RunOnce`},
		{registry.LOCAL_MACHINE, "HKLM", `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Run`},
		{registry.LOCAL_MACHINE, "HKLM", `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\RunOnce`},
	}
	var findings []Finding
	for _, item := range targets {
		names, err := winreg.ValueNames(item.root, item.path)
		if err != nil {
			continue
		}
		for _, name := range names {
			command, ok := winreg.GetString(item.root, item.path, name)
			if !ok || strings.TrimSpace(command) == "" {
				continue
			}
			exe := expandPath(winapi.ExtractExecutable(command))
			if exe == "" || !looksLikePath(exe) {
				continue
			}
			if !fileExists(exe) {
				findings = append(findings, findingFor(CatStartup, label, item.rootName, item.path, name, false, "启动程序不存在："+exe))
			}
		}
	}
	return findings
}

func scanExtensions() []Finding {
	label := "未使用的文件扩展名"
	base := `Software\Classes`
	names, err := winreg.SubKeys(registry.CURRENT_USER, base)
	if err != nil {
		return nil
	}
	var findings []Finding
	for _, name := range names {
		if !strings.HasPrefix(name, ".") || len(name) < 2 {
			continue
		}
		path := base + `\` + name
		progID, ok := winreg.GetString(registry.CURRENT_USER, path, "")
		if !ok || strings.TrimSpace(progID) == "" {
			continue
		}
		progID = strings.TrimSpace(progID)
		// MIME 类型（如 application/epub）不是 ProgID，不按文件关联判断。
		if strings.ContainsAny(progID, `/\`) {
			continue
		}
		if winreg.Exists(registry.CURRENT_USER, `Software\Classes\`+progID) ||
			winreg.Exists(registry.LOCAL_MACHINE, `SOFTWARE\Classes\`+progID) {
			continue
		}
		children, _ := winreg.SubKeys(registry.CURRENT_USER, path)
		if len(children) > 0 {
			continue
		}
		findings = append(findings, findingFor(CatExtensions, label, "HKCU", path, "", true, "扩展名指向不存在的程序标识："+progID))
	}
	// Classes 下没有任何值或子项的空项同样按未使用的文件扩展名清理。
	// 保留常见的系统类容器名称，避免把空的合并视图/系统占位项当作残留。
	reserved := map[string]bool{
		"clsid": true, "interface": true, "typelib": true, "appid": true,
		"applications": true, "local settings": true, "virtualstore": true,
		"wow6432node": true, "mime": true, "system": true, "*": true,
	}
	emptyRoots := []struct {
		root     registry.Key
		rootName string
		path     string
	}{
		{registry.CURRENT_USER, "HKCU", `Software\Classes`},
		{registry.LOCAL_MACHINE, "HKLM", `SOFTWARE\Classes`},
		{registry.LOCAL_MACHINE, "HKLM", `SOFTWARE\WOW6432Node\Classes`},
	}
	for _, item := range emptyRoots {
		names, err := winreg.SubKeys(item.root, item.path)
		if err != nil {
			continue
		}
		for _, name := range names {
			if reserved[strings.ToLower(name)] {
				continue
			}
			path := item.path + `\` + name
			if !isEmptyKey(item.root, path) {
				continue
			}
			findings = append(findings, findingFor(CatExtensions, label, item.rootName, path, "", true, "文件关联项为空："+name))
		}
	}
	return findings
}

func scanAppPaths() []Finding {
	label := "软件路径"
	targets := []struct {
		root     registry.Key
		rootName string
		path     string
	}{
		{registry.CURRENT_USER, "HKCU", `Software\Microsoft\Windows\CurrentVersion\App Paths`},
		{registry.LOCAL_MACHINE, "HKLM", `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths`},
		{registry.LOCAL_MACHINE, "HKLM", `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\App Paths`},
	}
	var findings []Finding
	for _, item := range targets {
		names, err := winreg.SubKeys(item.root, item.path)
		if err != nil {
			continue
		}
		for _, name := range names {
			path := item.path + `\` + name
			value, ok := winreg.GetString(item.root, path, "")
			if !ok || strings.TrimSpace(value) == "" {
				continue
			}
			exe := expandPath(value)
			if !looksLikePath(exe) {
				continue
			}
			if !appExeExists(exe) {
				findings = append(findings, findingFor(CatAppPaths, label, item.rootName, path, "", true, "登记的程序路径不存在："+exe))
			}
		}
	}
	// 兼容性助手 Persisted 登记：程序卸载后值名指向的 exe 已不存在，
	// 与常见清理工具的「应用程序路径问题」同类。
	findings = append(findings, scanCompatibilityAssistant()...)
	return findings
}

// scanCompatibilityAssistant 扫描兼容性助手的 Persisted 登记：
// 值名是被登记程序的完整路径，程序卸载后该值成为残留。
func scanCompatibilityAssistant() []Finding {
	label := "软件路径"
	base := `Software\Microsoft\Windows NT\CurrentVersion\AppCompatFlags\Compatibility Assistant`
	targets := []struct {
		root     registry.Key
		rootName string
		path     string
	}{
		{registry.CURRENT_USER, "HKCU", base + `\Persisted`},
		{registry.CURRENT_USER, "HKCU", base + `\Store`},
	}
	var findings []Finding
	for _, item := range targets {
		names, err := winreg.ValueNames(item.root, item.path)
		if err != nil {
			continue
		}
		for _, name := range names {
			if !looksLikePath(name) {
				continue
			}
			resolved := expandPath(name)
			if resolved != "" && !fileExists(resolved) {
				findings = append(findings, findingFor(CatAppPaths, label, item.rootName, item.path, name, false, "登记的程序已不存在："+resolved))
			}
		}
	}
	return findings
}

func scanActiveX() []Finding {
	label := "ActiveX 控件类标识"
	bases := []struct {
		root     registry.Key
		rootName string
		path     string
	}{
		{registry.LOCAL_MACHINE, "HKLM", `SOFTWARE\Classes\CLSID`},
		{registry.LOCAL_MACHINE, "HKLM", `SOFTWARE\Classes\WOW6432Node\CLSID`},
		{registry.CURRENT_USER, "HKCU", `Software\Classes\CLSID`},
	}
	var findings []Finding
	for _, item := range bases {
		names, err := winreg.SubKeys(item.root, item.path)
		if err != nil {
			continue
		}
		for _, name := range names {
			if !strings.HasPrefix(name, "{") {
				continue
			}
			base := item.path + `\` + name
			if winreg.Exists(item.root, base+`\LocalServer32`) || winreg.Exists(item.root, base+`\InprocHandler32`) || winreg.Exists(item.root, base+`\TreatAs`) {
				continue
			}
			inproc := base + `\InprocServer32`
			value, ok := winreg.GetString(item.root, inproc, "")
			if !ok || strings.TrimSpace(value) == "" {
				continue
			}
			dll := expandPath(value)
			if dll == "" || !looksLikePath(dll) {
				continue
			}
			// Windows 系统目录下的组件由系统自身管理，不按残留清理。
			if isSystemPath(dll) {
				continue
			}
			if !fileExists(dll) {
				findings = append(findings, findingFor(CatActiveX, label, item.rootName, base, "", true, "控件程序文件不存在："+dll))
			}
		}
	}
	return findings
}

func scanHelp() []Finding {
	label := "帮助文件"
	path := `Software\Microsoft\Windows\Help`
	names, err := winreg.ValueNames(registry.CURRENT_USER, path)
	if err != nil {
		return nil
	}
	var findings []Finding
	for _, name := range names {
		value, ok := winreg.GetString(registry.CURRENT_USER, path, name)
		if !ok || strings.TrimSpace(value) == "" {
			continue
		}
		resolved := expandPath(value)
		if !looksLikePath(resolved) {
			continue
		}
		if !fileExists(resolved) {
			findings = append(findings, findingFor(CatHelp, label, "HKCU", path, name, false, "帮助文件不存在："+resolved))
		}
	}
	return findings
}

func scanMuiCache() []Finding {
	label := "MUI 缓存"
	path := `Software\Classes\Local Settings\Software\Microsoft\Windows\Shell\MuiCache`
	names, err := winreg.ValueNames(registry.CURRENT_USER, path)
	if err != nil {
		return nil
	}
	suffixes := []string{".FriendlyAppName", ".ApplicationCompany", ".NoOpenWith", ".NoOpenWithExtension", ".AlwaysShowExt", ".NeverShowExt"}
	var findings []Finding
	for _, name := range names {
		base := name
		for _, suffix := range suffixes {
			if strings.HasSuffix(strings.ToLower(name), strings.ToLower(suffix)) {
				base = name[:len(name)-len(suffix)]
				break
			}
		}
		if base == name && !looksLikePath(name) {
			continue
		}
		if !looksLikePath(base) {
			continue
		}
		resolved := expandPath(base)
		if strings.HasSuffix(strings.ToLower(resolved), ".exe") && !fileExists(resolved) {
			findings = append(findings, findingFor(CatMuiCache, label, "HKCU", path, name, false, "关联的程序已不存在："+resolved))
		}
	}
	return findings
}

// typeLibFile 解析类型库登记里的文件路径：dll/exe 内嵌的类型库写成
// <文件路径>\<资源ID>（如 updater.exe\4），需要去掉末尾的数字资源 ID。
func typeLibFile(value string) string {
	resolved := expandPath(value)
	if resolved == "" {
		return ""
	}
	if i := strings.LastIndex(resolved, `\`); i > 0 {
		tail := resolved[i+1:]
		allDigits := tail != ""
		for _, r := range tail {
			if r < '0' || r > '9' {
				allDigits = false
				break
			}
		}
		if allDigits {
			resolved = resolved[:i]
		}
	}
	return resolved
}

func scanTypeLib() []Finding {
	label := "类型库"
	base := `SOFTWARE\Classes\TypeLib`
	guids, err := winreg.SubKeys(registry.LOCAL_MACHINE, base)
	if err != nil {
		return nil
	}
	var findings []Finding
	for _, guid := range guids {
		if !strings.HasPrefix(guid, "{") {
			continue
		}
		versions, err := winreg.SubKeys(registry.LOCAL_MACHINE, base+`\`+guid)
		if err != nil {
			continue
		}
		for _, version := range versions {
			verPath := base + `\` + guid + `\` + version
			languages, err := winreg.SubKeys(registry.LOCAL_MACHINE, verPath)
			if err != nil {
				continue
			}
			checked := false
			valid := false
			missing := ""
			for _, language := range languages {
				for _, platform := range []string{`win64`, `win32`, `win16`} {
					value, ok := winreg.GetString(registry.LOCAL_MACHINE, verPath+`\`+language+`\`+platform, "")
					if !ok || strings.TrimSpace(value) == "" {
						continue
					}
					checked = true
					resolved := typeLibFile(value)
					// 系统目录下的类型库或无法解析为文件路径的值由系统管理，视为有效。
					if resolved == "" || !looksLikePath(resolved) || isSystemPath(resolved) || fileExists(resolved) {
						valid = true
						break
					}
					if missing == "" {
						missing = resolved
					}
				}
				if valid {
					break
				}
			}
			if checked && !valid && missing != "" {
				findings = append(findings, findingFor(CatTypeLib, label, "HKLM", verPath, "", true, "类型库文件不存在："+missing))
			}
		}
	}
	return findings
}

func scanSounds() []Finding {
	label := "声音事件"
	base := `AppEvents\Schemes`
	var findings []Finding
	var walk func(path string, depth int)
	walk = func(path string, depth int) {
		if depth > 7 {
			return
		}
		names, err := winreg.SubKeys(registry.CURRENT_USER, path)
		if err != nil {
			return
		}
		for _, name := range names {
			child := path + `\` + name
			if strings.EqualFold(name, ".Current") {
				value, ok := winreg.GetString(registry.CURRENT_USER, child, "")
				if ok && strings.TrimSpace(value) != "" {
					resolved := expandPath(value)
					if strings.HasSuffix(strings.ToLower(resolved), ".wav") && !fileExists(resolved) {
						findings = append(findings, findingFor(CatSounds, label, "HKCU", child, "", false, "声音文件不存在："+resolved))
					}
				}
				continue
			}
			walk(child, depth+1)
		}
	}
	walk(base, 0)
	return findings
}

func scanInstaller() []Finding {
	label := "安装程序"
	path := `SOFTWARE\Microsoft\Windows\CurrentVersion\Installer\Folders`
	names, err := winreg.ValueNames(registry.LOCAL_MACHINE, path)
	if err != nil {
		return nil
	}
	var findings []Finding
	for _, name := range names {
		if !looksLikePath(name) {
			continue
		}
		folder := expandPath(name)
		if !dirExists(folder) {
			findings = append(findings, findingFor(CatInstaller, label, "HKLM", path, name, false, "安装程序记录的目录不存在："+folder))
		}
	}
	return findings
}

func scanUninstaller() []Finding {
	label := "无效的软件"
	sources := []struct {
		root     registry.Key
		rootName string
		path     string
	}{
		{registry.CURRENT_USER, "HKCU", `Software\Microsoft\Windows\CurrentVersion\Uninstall`},
		{registry.LOCAL_MACHINE, "HKLM", `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`},
		{registry.LOCAL_MACHINE, "HKLM", `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`},
	}
	var findings []Finding
	for _, item := range sources {
		names, err := winreg.SubKeys(item.root, item.path)
		if err != nil {
			continue
		}
		for _, name := range names {
			path := item.path + `\` + name
			display, _ := winreg.GetString(item.root, path, "DisplayName")
			if strings.TrimSpace(display) == "" {
				continue
			}
			if component, ok := winreg.GetDWORD(item.root, path, "SystemComponent"); ok && component == 1 {
				continue
			}
			uninstall, _ := winreg.GetString(item.root, path, "UninstallString")
			quiet, _ := winreg.GetString(item.root, path, "QuietUninstallString")
			modify, _ := winreg.GetString(item.root, path, "ModifyPath")
			if strings.TrimSpace(uninstall) == "" && strings.TrimSpace(modify) == "" {
				continue
			}
			location, _ := winreg.GetString(item.root, path, "InstallLocation")
			location = expandPath(location)
			if location != "" && dirExists(location) {
				continue
			}
			hasValidEntry := false
			missing := ""
			for _, command := range []string{uninstall, quiet, modify} {
				if strings.TrimSpace(command) == "" {
					continue
				}
				exe := expandPath(winapi.ExtractExecutable(command))
				if !looksLikePath(exe) {
					hasValidEntry = true
					break
				}
				if fileExists(exe) {
					hasValidEntry = true
					break
				}
				if missing == "" {
					missing = exe
				}
			}
			if hasValidEntry {
				continue
			}
			findings = append(findings, findingFor(CatUninstaller, label, item.rootName, path, "", true, "卸载程序不存在："+missing))
		}
	}
	// 「无效的软件」还会清理 Software 根下完全空白的软件项。
	reserved := map[string]bool{
		"classes": true, "clients": true, "microsoft": true, "policies": true,
		"registeredapplications": true, "windows": true, "wow6432node": true,
		"sync": true, "appdatalow": true, "control panel": true,
	}
	emptyRoots := []struct {
		root     registry.Key
		rootName string
		path     string
	}{
		{registry.CURRENT_USER, "HKCU", `Software`},
		{registry.LOCAL_MACHINE, "HKLM", `SOFTWARE`},
		{registry.LOCAL_MACHINE, "HKLM", `SOFTWARE\WOW6432Node`},
	}
	for _, item := range emptyRoots {
		names, err := winreg.SubKeys(item.root, item.path)
		if err != nil {
			continue
		}
		for _, name := range names {
			if reserved[strings.ToLower(name)] {
				continue
			}
			path := item.path + `\` + name
			if !isEmptyKey(item.root, path) {
				continue
			}
			findings = append(findings, findingFor(CatUninstaller, label, item.rootName, path, "", true, "软件注册表项为空："+name))
		}
	}
	return findings
}

// Fix 删除一条扫描结果对应的注册表值或项。
func Fix(f Finding) error {
	root := rootKey(f.RootName)
	var err error
	if f.DeleteKey {
		err = winreg.DeleteTree(root, f.Path)
	} else {
		err = winreg.DeleteValue(root, f.Path, f.Name)
	}
	if err == nil {
		return nil
	}
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		if winapi.IsElevated() {
			return errors.New("该项受系统保护（TrustedInstaller），无法删除，请忽略")
		}
		return errors.New("删除该注册表项需要管理员权限，请右键程序选择「以管理员身份运行」")
	}
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	return fmt.Errorf("删除注册表项失败：%w", err)
}
