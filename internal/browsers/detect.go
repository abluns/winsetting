package browsers

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"com.aimole/winsetting/internal/winreg"
)

// 浏览器内核类别，决定扩展如何枚举与管理。
const (
	EngineChromium = "chromium"
	EngineFirefox  = "firefox"
	EngineIE       = "ie"
	EngineNone     = "none"
)

// Browser 描述一个探测到的浏览器。
type Browser struct {
	Kind     string
	Name     string
	Engine   string
	Exe      string
	UserData string
}

type chromiumCandidate struct {
	kind             string
	name             string
	exeNames         []string
	exePaths         []string
	userData         []string
	relativeExePaths []string
	relativeUserData []string
}

// fixedDriveRoots 返回本机所有固定磁盘根目录，用于查找安装在非系统盘的浏览器。
func fixedDriveRoots() []string {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil
	}
	var roots []string
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		root := string(rune('A'+i)) + `:\`
		ptr, err := windows.UTF16PtrFromString(root)
		if err != nil {
			continue
		}
		if windows.GetDriveType(ptr) == windows.DRIVE_FIXED {
			roots = append(roots, root)
		}
	}
	return roots
}

// addDriveVariants 为 Program Files / Program Files (x86) 下的路径补充其他固定磁盘上的同位置候选，
// 例如把 C:\Program Files\360SE\Application\360se.exe 扩展为 D:\Program Files\360SE\Application\360se.exe。
func addDriveVariants(paths, roots []string) []string {
	out := make([]string, 0, len(paths))
	seen := make(map[string]bool, len(paths))
	add := func(p string) {
		if p == "" {
			return
		}
		key := strings.ToLower(filepath.Clean(p))
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, p)
	}
	for _, p := range paths {
		add(p)
	}
	prefixes := []struct {
		dir  string
		name string
	}{
		{os.Getenv("ProgramFiles"), "Program Files"},
		{os.Getenv("ProgramFiles(x86)"), "Program Files (x86)"},
	}
	for _, p := range paths {
		for _, item := range prefixes {
			if item.dir == "" {
				continue
			}
			rel, err := filepath.Rel(item.dir, p)
			if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				continue
			}
			for _, root := range roots {
				add(filepath.Join(root, item.name, rel))
			}
		}
	}
	return out
}

// driveRelativePaths 把相对磁盘根目录的候选路径展开到所有固定磁盘。
func driveRelativePaths(paths, roots []string) []string {
	if len(paths) == 0 || len(roots) == 0 {
		return nil
	}
	out := make([]string, 0, len(paths)*len(roots))
	for _, root := range roots {
		for _, rel := range paths {
			out = append(out, filepath.Join(root, rel))
		}
	}
	return out
}

// Detect 通过 exe 文件（App Paths 与常见安装位置）和用户数据目录探测本机浏览器，
// 不写死页签；只有探测到的浏览器才会出现在界面上。
func Detect() []Browser {
	local := os.Getenv("LOCALAPPDATA")
	roaming := os.Getenv("APPDATA")
	pf := os.Getenv("ProgramFiles")
	pf86 := os.Getenv("ProgramFiles(x86)")
	appPaths := readAppPaths()
	roots := fixedDriveRoots()
	join := filepath.Join
	detected := make([]Browser, 0, 10)

	candidates := []chromiumCandidate{
		{
			kind: "qqbrowser", name: "QQ浏览器", exeNames: []string{"QQBrowser.exe"},
			exePaths: []string{
				join(pf86, "Tencent", "QQBrowser", "QQBrowser.exe"),
				join(pf, "Tencent", "QQBrowser", "QQBrowser.exe"),
				join(local, "Tencent", "QQBrowser", "Application", "QQBrowser.exe"),
				join(local, "Tencent", "QQBrowser", "QQBrowser.exe"),
				join(pf86, "Tencent", "QQBrowser", "Application", "QQBrowser.exe"),
			},
			userData: []string{join(local, "Tencent", "QQBrowser", "User Data")},
		},
		{
			kind: "sogoubrowser", name: "搜狗高速浏览器", exeNames: []string{"SogouExplorer.exe"},
			exePaths: []string{
				join(pf86, "SogouExplorer", "SogouExplorer.exe"),
				join(pf, "SogouExplorer", "SogouExplorer.exe"),
				join(local, "SogouExplorer", "SogouExplorer.exe"),
			},
			userData: []string{
				join(roaming, "SogouExplorer", "Webkit", "User Data"),
				join(local, "SogouExplorer", "User Data"),
				join(roaming, "SogouExplorer", "User Data"),
			},
		},
		{
			kind: "maxthon", name: "傲游浏览器", exeNames: []string{"Maxthon.exe"},
			exePaths: []string{
				join(pf86, "Maxthon", "Maxthon.exe"),
				join(pf, "Maxthon", "Maxthon.exe"),
				join(local, "Maxthon", "Application", "Maxthon.exe"),
			},
			userData: []string{
				join(roaming, "Maxthon6", "User Data"),
				join(roaming, "Maxthon5", "User Data"),
			},
		},
		{
			kind: "360chromex", name: "360极速浏览器X", exeNames: []string{"360ChromeX.exe"},
			exePaths: []string{
				join(pf, "360ChromeX", "Application", "360ChromeX.exe"),
				join(pf86, "360ChromeX", "Application", "360ChromeX.exe"),
				join(local, "360ChromeX", "Application", "360ChromeX.exe"),
				join(local, "360ChromeX", "Chrome", "Application", "360ChromeX.exe"),
			},
			userData: []string{
				join(local, "360ChromeX", "Chrome", "User Data"),
				join(local, "360ChromeX", "User Data"),
			},
		},
		{
			kind: "360se", name: "360安全浏览器", exeNames: []string{"360se.exe", "360se6.exe"},
			exePaths: []string{
				join(pf86, "360", "360se6", "Application", "360se.exe"),
				join(pf86, "360", "360se", "360se.exe"),
				join(pf86, "360", "360se", "Application", "360se.exe"),
				join(pf86, "360se6", "Application", "360se.exe"),
				join(pf86, "360SE", "Application", "360se.exe"),
				join(pf, "360SE", "Application", "360se.exe"),
				join(pf, "360se6", "Application", "360se.exe"),
				join(local, "360se6", "Application", "360se.exe"),
				join(roaming, "360se6", "Application", "360se.exe"),
				join(local, "360se", "Application", "360se.exe"),
				join(roaming, "360se", "Application", "360se.exe"),
			},
			userData: []string{
				join(roaming, "360se6", "User Data"),
				join(local, "360se6", "User Data"),
				join(roaming, "360se", "User Data"),
			},
			relativeExePaths: []string{
				`360SE\Application\360se.exe`,
				`360se6\Application\360se.exe`,
				`360\360se6\Application\360se.exe`,
			},
			relativeUserData: []string{
				`360SE\User Data`,
				`360se6\User Data`,
				`360\360se6\User Data`,
			},
		},
		{
			kind: KindChrome, name: "Google Chrome", exeNames: []string{"chrome.exe"},
			exePaths: []string{
				join(pf, "Google", "Chrome", "Application", "chrome.exe"),
				join(pf86, "Google", "Chrome", "Application", "chrome.exe"),
				join(local, "Google", "Chrome", "Application", "chrome.exe"),
			},
			userData: []string{join(local, "Google", "Chrome", "User Data")},
		},
		{
			kind: KindEdge, name: "Microsoft Edge", exeNames: []string{"msedge.exe"},
			exePaths: []string{
				join(pf86, "Microsoft", "Edge", "Application", "msedge.exe"),
				join(pf, "Microsoft", "Edge", "Application", "msedge.exe"),
			},
			userData: []string{join(local, "Microsoft", "Edge", "User Data")},
		},
		{
			kind: KindBrave, name: "Brave", exeNames: []string{"brave.exe"},
			exePaths: []string{
				join(pf, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
				join(pf86, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
				join(local, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
			},
			userData: []string{join(local, "BraveSoftware", "Brave-Browser", "User Data")},
		},
		{
			kind: KindVivaldi, name: "Vivaldi", exeNames: []string{"vivaldi.exe"},
			exePaths: []string{
				join(local, "Vivaldi", "Application", "vivaldi.exe"),
				join(pf, "Vivaldi", "Application", "vivaldi.exe"),
			},
			userData: []string{join(local, "Vivaldi", "User Data")},
		},
		{
			kind: KindOpera, name: "Opera", exeNames: []string{"opera.exe"},
			exePaths: []string{
				join(local, "Programs", "Opera", "opera.exe"),
				join(pf, "Opera", "opera.exe"),
			},
			userData: []string{join(local, "Opera Software", "Opera Stable")},
		},
	}
	for _, c := range candidates {
		exePaths := append([]string(nil), c.exePaths...)
		exePaths = append(exePaths, driveRelativePaths(c.relativeExePaths, roots)...)
		exePaths = addDriveVariants(exePaths, roots)
		userDataPaths := append([]string(nil), c.userData...)
		userDataPaths = append(userDataPaths, driveRelativePaths(c.relativeUserData, roots)...)
		userDataPaths = addDriveVariants(userDataPaths, roots)
		exe := firstExisting(exePaths...)
		if exe == "" {
			exe = firstExisting(appPathsFor(appPaths, c.exeNames)...)
		}
		userData := firstExistingDir(userDataPaths...)
		// 不少 Chromium 派生浏览器把 User Data 放在安装目录下（exe 的上两级或 Application 同级），如 360 系列。
		if userData == "" && exe != "" {
			for _, guess := range []string{
				join(filepath.Dir(filepath.Dir(exe)), "User Data"),
				join(filepath.Dir(exe), "User Data"),
			} {
				if dirExists(guess) {
					userData = guess
					break
				}
			}
		}
		// 没有浏览器 exe 时，User Data 通常只是卸载后的残留目录，不应再把该浏览器列出来。
		if exe == "" {
			continue
		}
		detected = append(detected, Browser{
			Kind:     c.kind,
			Name:     c.name,
			Engine:   EngineChromium,
			Exe:      exe,
			UserData: userData,
		})
	}

	// Firefox：exe 或配置目录存在即视为已安装。
	ffExe := firstExisting(
		join(pf, "Mozilla Firefox", "firefox.exe"),
		join(pf86, "Mozilla Firefox", "firefox.exe"),
		appPaths["firefox.exe"],
	)
	ffData := join(roaming, "Mozilla", "Firefox")
	if ffExe != "" || dirExists(join(ffData, "Profiles")) {
		detected = append(detected, Browser{Kind: "firefox", Name: "Mozilla Firefox", Engine: EngineFirefox, Exe: ffExe, UserData: ffData})
	}

	// Internet Explorer：以是否注册了浏览器帮助对象为准。
	if len(ListIE()) > 0 {
		detected = append(detected, Browser{Kind: KindIE, Name: "Internet Explorer", Engine: EngineIE})
	}

	// Safari：Windows 版早已停止更新，仅在确实安装时列出，不支持扩展管理。
	safariExe := firstExisting(
		join(pf, "Safari", "Safari.exe"),
		join(pf86, "Safari", "Safari.exe"),
		appPaths["safari.exe"],
	)
	if safariExe != "" {
		detected = append(detected, Browser{Kind: "safari", Name: "Safari", Engine: EngineNone, Exe: safariExe})
	}
	return detected
}

// appPathsFor 先按 exe 名精确匹配 App Paths，再按去掉 .exe 的词干做包含匹配
// （例如 360se.exe 能匹配到 360se6.exe 的登记），并校验 exe 文件真实存在。
func appPathsFor(appPaths map[string]string, exeNames []string) []string {
	var paths []string
	seen := make(map[string]bool)
	add := func(p string) {
		resolved := resolveAppPathExe(p)
		if resolved != "" && !seen[resolved] {
			seen[resolved] = true
			paths = append(paths, resolved)
		}
	}
	for _, name := range exeNames {
		add(appPaths[strings.ToLower(name)])
	}
	for _, name := range exeNames {
		stem := strings.TrimSuffix(strings.ToLower(name), ".exe")
		if stem == "" {
			continue
		}
		for key, p := range appPaths {
			if strings.Contains(key, stem) {
				add(p)
			}
		}
	}
	return paths
}

// resolveAppPathExe 校验 App Paths 登记的 exe 是否存在；360 安全浏览器等
// 会把登记写成安装根目录，而真正的 exe 在下面的 Application 子目录里。
func resolveAppPathExe(p string) string {
	if fileExists(p) {
		return p
	}
	if p == "" {
		return ""
	}
	dir := filepath.Dir(p)
	base := filepath.Base(p)
	candidate := filepath.Join(dir, "Application", base)
	if fileExists(candidate) {
		return candidate
	}
	return ""
}

// readAppPaths 读取 HKLM / HKCU 的 App Paths，key 为 exe 文件名的小写形式。
func readAppPaths() map[string]string {
	result := make(map[string]string)
	locations := []struct {
		root registry.Key
		path string
	}{
		{registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths`},
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\App Paths`},
		{registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\App Paths`},
	}
	for _, loc := range locations {
		names, err := winreg.SubKeys(loc.root, loc.path)
		if err != nil {
			continue
		}
		for _, name := range names {
			key := strings.ToLower(name)
			if _, ok := result[key]; ok {
				continue
			}
			value, ok := winreg.GetString(loc.root, loc.path+`\`+name, "")
			if !ok {
				continue
			}
			if exe := cleanAppPath(value); exe != "" {
				result[key] = exe
			}
		}
	}
	return result
}

// cleanAppPath 把 App Paths 的默认值整理为 exe 路径（去掉引号、环境变量和 %1 之类的参数）。
func cleanAppPath(value string) string {
	value = strings.TrimSpace(value)
	value = strings.Trim(value, `"`)
	value = os.ExpandEnv(value)
	if i := strings.Index(strings.ToLower(value), ".exe"); i >= 0 {
		value = value[:i+4]
	}
	value = strings.Trim(value, `"`)
	if !strings.ContainsAny(value, `\/:`) {
		return ""
	}
	return value
}

func firstExisting(paths ...string) string {
	for _, p := range paths {
		if fileExists(p) {
			return p
		}
	}
	return ""
}

func firstExistingDir(paths ...string) string {
	for _, p := range paths {
		if dirExists(p) {
			return p
		}
	}
	return ""
}

// firefoxAddon 是 extensions.json 里一条扩展记录的所需字段。
type firefoxAddon struct {
	ID            string `json:"id"`
	Type          string `json:"type"`
	Location      string `json:"location"`
	Version       string `json:"version"`
	Active        bool   `json:"active"`
	UserDisabled  bool   `json:"userDisabled"`
	AppDisabled   bool   `json:"appDisabled"`
	Path          string `json:"path"`
	RootURI       string `json:"rootURI"`
	DefaultLocale struct {
		Name    string `json:"name"`
		Creator string `json:"creator"`
	} `json:"defaultLocale"`
}

// ListFirefoxExtensions 从 Firefox 各配置目录的 extensions.json 读取已安装扩展。
func ListFirefoxExtensions(profileRoot string) []Item {
	profilesDir := filepath.Join(profileRoot, "Profiles")
	entries, err := os.ReadDir(profilesDir)
	if err != nil {
		return nil
	}
	var items []Item
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		profile := filepath.Join(profilesDir, entry.Name())
		data, err := os.ReadFile(filepath.Join(profile, "extensions.json"))
		if err != nil {
			continue
		}
		var doc struct {
			Addons []firefoxAddon `json:"addons"`
		}
		if err := json.Unmarshal(data, &doc); err != nil {
			continue
		}
		for _, addon := range doc.Addons {
			if addon.Type != "extension" || addon.ID == "" {
				continue
			}
			// 只列用户配置里的扩展，排除内置与系统扩展。
			if addon.Location != "app-profile" && !strings.HasPrefix(strings.ToLower(addon.Path), strings.ToLower(profile)) {
				continue
			}
			name := strings.TrimSpace(addon.DefaultLocale.Name)
			if name == "" {
				name = addon.ID
			}
			publisher := strings.TrimSpace(addon.DefaultLocale.Creator)
			if publisher == "" {
				publisher = "Firefox 扩展"
			}
			enabled := addon.Active && !addon.UserDisabled && !addon.AppDisabled
			detailParts := []string{"Firefox 扩展"}
			if addon.Version != "" {
				detailParts = append(detailParts, "v"+addon.Version)
			}
			if !enabled {
				detailParts = append(detailParts, "已禁用")
			}
			detailParts = append(detailParts, "请在浏览器扩展页中启用/禁用")
			items = append(items, Item{
				ID:          "firefox|" + strings.ToLower(profile) + "|" + strings.ToLower(addon.ID),
				Kind:        "firefox",
				Enabled:     enabled,
				Key:         addon.ID,
				Name:        name,
				Publisher:   publisher,
				User:        entry.Name(),
				File:        addon.Path,
				Detail:      strings.Join(detailParts, " · "),
				ProfileDir:  profile,
				ProfileName: entry.Name(),
				ExtensionID: addon.ID,
				ExtDir:      addon.Path,
			})
		}
	}
	return items
}
