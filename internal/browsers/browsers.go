// Package browsers 枚举并管理 Internet Explorer 的浏览器帮助对象，
// 以及 Chrome / Edge 中已安装的扩展程序。
package browsers

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"com.aimole/winsetting/internal/winapi"
	"com.aimole/winsetting/internal/winreg"
)

// 项目类别。
const (
	KindIE      = "ie"
	KindChrome  = "chrome"
	KindEdge    = "edge"
	KindBrave   = "brave"
	KindVivaldi = "vivaldi"
	KindOpera   = "opera"
)

var errNeedAdmin = errors.New("此操作需要管理员权限，请右键程序选择「以管理员身份运行」")

// Item 是浏览器插件列表的一行。
type Item struct {
	ID        string
	Kind      string
	Enabled   bool
	Key       string
	Name      string
	Publisher string
	User      string
	File      string
	Detail    string

	RootName    string
	Path        string
	CLSID       string
	ProfileDir  string
	ProfileName string
	ExtensionID string
	ExtDir      string
	Unpacked    bool
}

type bhoRoot struct {
	root     registry.Key
	rootName string
	path     string
	user     string
}

var bhoRoots = []bhoRoot{
	{
		root:     registry.CURRENT_USER,
		rootName: "HKCU",
		path:     `Software\Microsoft\Windows\CurrentVersion\Explorer\Browser Helper Objects`,
		user:     "当前用户",
	},
	{
		root:     registry.LOCAL_MACHINE,
		rootName: "HKLM",
		path:     `SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer\Browser Helper Objects`,
		user:     "所有用户",
	},
	{
		root:     registry.LOCAL_MACHINE,
		rootName: "HKLM",
		path:     `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Explorer\Browser Helper Objects`,
		user:     "所有用户（32 位）",
	},
}

// ListIE 返回注册在系统中的 Internet Explorer 浏览器帮助对象（BHO）。
func ListIE() []Item {
	var items []Item
	for _, src := range bhoRoots {
		names, err := winreg.SubKeys(src.root, src.path)
		if err != nil {
			continue
		}
		for _, name := range names {
			clsid := canonicalCLSID(name)
			if clsid == "" {
				continue
			}
			path := src.path + `\` + name
			// 跳过未注册 COM 服务器或明确标记不由 IE 加载的残留项，
			// 避免把软件卸载后的空壳 BHO 显示为已启用插件。
			if winreg.ValueExists(src.root, path, "NoInternetExplorer") {
				continue
			}
			display, dll := resolveIECom(clsid)
			if dll == "" {
				continue
			}
			if display == "" {
				display = clsid
			}
			version := winapi.ReadFileVersion(dll)
			enabled, detail := ieEnabled(clsid)
			items = append(items, Item{
				ID:        "ie|" + src.rootName + "|" + strings.ToLower(path),
				Kind:      KindIE,
				Enabled:   enabled,
				Key:       clsid,
				Name:      display,
				Publisher: version.CompanyName,
				User:      src.user,
				File:      dll,
				Detail:    detail,
				RootName:  src.rootName,
				Path:      path,
				CLSID:     clsid,
			})
		}
	}
	return items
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

func resolveIECom(clsid string) (display, dll string) {
	candidates := []struct {
		root registry.Key
		base string
	}{
		{registry.LOCAL_MACHINE, `SOFTWARE\Classes\CLSID\` + clsid},
		{registry.LOCAL_MACHINE, `SOFTWARE\Classes\WOW6432Node\CLSID\` + clsid},
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Classes\CLSID\` + clsid},
		{registry.CURRENT_USER, `Software\Classes\CLSID\` + clsid},
	}
	for _, c := range candidates {
		if !winreg.Exists(c.root, c.base) {
			continue
		}
		if display == "" {
			if value, ok := winreg.GetString(c.root, c.base, ""); ok {
				display = strings.TrimSpace(value)
			}
		}
		if dll == "" {
			inproc := c.base + `\InprocServer32`
			if value, ok := winreg.GetString(c.root, inproc, ""); ok {
				dll = strings.Trim(strings.TrimSpace(os.ExpandEnv(value)), `"`)
			}
		}
	}
	return display, dll
}

func ieSettingsPath(rootName string) string {
	if rootName == "HKLM" {
		return `SOFTWARE\Microsoft\Windows\CurrentVersion\Ext\Settings`
	}
	return `Software\Microsoft\Windows\CurrentVersion\Ext\Settings`
}

func ieEnabled(clsid string) (bool, string) {
	flagsHKCU, okUser := winreg.GetDWORD(registry.CURRENT_USER, ieSettingsPath("HKCU")+`\`+clsid, "Flags")
	flagsHKLM, okMachine := winreg.GetDWORD(registry.LOCAL_MACHINE, ieSettingsPath("HKLM")+`\`+clsid, "Flags")
	if (okUser && flagsHKCU&1 != 0) || (okMachine && flagsHKLM&1 != 0) {
		return false, "已禁用"
	}
	return true, "Internet Explorer 加载项"
}

// BrowserName 返回扩展页签对应的浏览器名称。
func BrowserName(kind string) string {
	switch kind {
	case KindEdge:
		return "Microsoft Edge"
	case KindBrave:
		return "Brave"
	case KindVivaldi:
		return "Vivaldi"
	case KindOpera:
		return "Opera"
	case KindIE:
		return "Internet Explorer"
	case "qqbrowser":
		return "QQ浏览器"
	case "sogoubrowser":
		return "搜狗高速浏览器"
	case "maxthon":
		return "傲游浏览器"
	case "360chromex":
		return "360极速浏览器X"
	case "360se":
		return "360安全浏览器"
	}
	return "Google Chrome"
}

func userDataDir(kind string) string {
	local := os.Getenv("LOCALAPPDATA")
	switch kind {
	case KindEdge:
		return filepath.Join(local, "Microsoft", "Edge", "User Data")
	case KindBrave:
		return filepath.Join(local, "BraveSoftware", "Brave-Browser", "User Data")
	case KindVivaldi:
		return filepath.Join(local, "Vivaldi", "User Data")
	case KindOpera:
		return filepath.Join(local, "Opera Software", "Opera Stable")
	}
	return filepath.Join(local, "Google", "Chrome", "User Data")
}

func profileDirs(userData string) []string {
	entries, err := os.ReadDir(userData)
	if err != nil {
		return nil
	}
	var dirs []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if name == "Default" || strings.HasPrefix(name, "Profile ") {
			dirs = append(dirs, filepath.Join(userData, name))
		}
	}
	// Opera 的 Stable 目录本身就是配置目录，没有 Default 子目录。
	if len(dirs) == 0 && dirExists(filepath.Join(userData, "Extensions")) {
		return []string{userData}
	}
	sort.Strings(dirs)
	return dirs
}

func fileExists(path string) bool {
	if path == "" {
		return false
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

type extensionManifest struct {
	Name          string `json:"name"`
	Version       string `json:"version"`
	Author        string `json:"author"`
	DefaultLocale string `json:"default_locale"`
}

// ListExtensionsFor 返回指定 Chromium 内核浏览器各用户配置下已安装的扩展。
func ListExtensionsFor(b Browser) []Item {
	kind := b.Kind
	userData := b.UserData
	if userData == "" {
		userData = userDataDir(kind)
	}
	var items []Item
	for _, profile := range profileDirs(userData) {
		profileName := filepath.Base(profile)
		prefs := readExtensionPrefs(profile)
		listed := make(map[string]bool)
		extRoot := filepath.Join(profile, "Extensions")
		entries, _ := os.ReadDir(extRoot)
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			id := entry.Name()
			// 卸载扩展后浏览器可能残留 Extensions 目录与空壳 {} 登记，
			// 只列出偏好文件中仍有有效登记的扩展。
			if !extensionIsInstalled(prefs, id) {
				continue
			}
			// 浏览器内置组件（如 Chrome 网上应用店付款系统）不对应用户安装的扩展，
			// 无有效扩展登记的浏览器不列入插件列表。
			if extensionIsBuiltin(kind, prefs, id) {
				continue
			}
			extDir := latestExtensionDir(filepath.Join(extRoot, id))
			if extDir == "" {
				continue
			}
			item, ok := buildExtensionItem(kind, profile, profileName, prefs, id, extDir, false)
			if !ok {
				continue
			}
			items = append(items, item)
			listed[id] = true
		}
		// 开发者模式「加载已解压的扩展程序」不在 Extensions 目录下，
		// 只在偏好数据的 location=4 条目里登记，path 指向扩展来源目录。
		for _, id := range prefs.extensionIDs() {
			if listed[id] || !extensionIsInstalled(prefs, id) || extensionIsBuiltin(kind, prefs, id) {
				continue
			}
			entry := prefs.entry(id)
			location, ok := extensionLocation(entry)
			if !ok || location != extensionLocationUnpacked {
				continue
			}
			extDir := unpackedExtensionDir(profile, entry)
			if extDir == "" {
				continue
			}
			item, ok := buildExtensionItem(kind, profile, profileName, prefs, id, extDir, true)
			if !ok {
				continue
			}
			items = append(items, item)
			listed[id] = true
		}
	}
	return items
}

func buildExtensionItem(kind, profile, profileName string, prefs extensionPrefs, id, extDir string, unpacked bool) (Item, bool) {
	manifest, ok := readManifest(extDir)
	if !ok {
		return Item{}, false
	}
	name := localizeName(extDir, manifest.Name)
	if name == "" {
		name = id
	}
	publisher := strings.TrimSpace(manifest.Author)
	if publisher == "" {
		publisher = BrowserName(kind) + " 扩展"
	}
	policyBlocked := isExtensionBlocked(kind, id)
	manualDisabled := extensionStateDisabled(prefs, id)
	enabled := !policyBlocked && !manualDisabled
	detailParts := []string{BrowserName(kind) + " 扩展"}
	if unpacked {
		detailParts = append(detailParts, "已解压扩展")
	}
	if manifest.Version != "" {
		detailParts = append(detailParts, "v"+manifest.Version)
	}
	if policyBlocked {
		detailParts = append(detailParts, "策略禁用")
	} else if manualDisabled {
		detailParts = append(detailParts, "浏览器内已关闭")
	}
	return Item{
		ID:          kind + "|" + strings.ToLower(profile) + "|" + id,
		Kind:        kind,
		Enabled:     enabled,
		Key:         id,
		Name:        name,
		Publisher:   publisher,
		User:        profileName,
		File:        extDir,
		Detail:      strings.Join(detailParts, " · "),
		ProfileDir:  profile,
		ProfileName: profileName,
		ExtensionID: id,
		ExtDir:      extDir,
		Unpacked:    unpacked,
	}, true
}

func latestExtensionDir(idDir string) string {
	entries, err := os.ReadDir(idDir)
	if err != nil {
		return ""
	}
	var versions []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dir := filepath.Join(idDir, entry.Name())
		if _, err := os.Stat(filepath.Join(dir, "manifest.json")); err == nil {
			versions = append(versions, entry.Name())
		}
	}
	if len(versions) == 0 {
		return ""
	}
	sort.Slice(versions, func(i, j int) bool { return compareVersion(versions[i], versions[j]) < 0 })
	return filepath.Join(idDir, versions[len(versions)-1])
}

func compareVersion(a, b string) int {
	as := strings.FieldsFunc(a, func(r rune) bool { return r == '.' || r == '_' })
	bs := strings.FieldsFunc(b, func(r rune) bool { return r == '.' || r == '_' })
	for i := 0; i < len(as) || i < len(bs); i++ {
		var av, bv int
		if i < len(as) {
			av, _ = strconv.Atoi(as[i])
		}
		if i < len(bs) {
			bv, _ = strconv.Atoi(bs[i])
		}
		if av < bv {
			return -1
		}
		if av > bv {
			return 1
		}
	}
	return strings.Compare(a, b)
}

func readManifest(dir string) (extensionManifest, bool) {
	data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return extensionManifest{}, false
	}
	data = stripJSONComments(data)
	var m extensionManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return extensionManifest{}, false
	}
	if strings.TrimSpace(m.Name) == "" {
		return extensionManifest{}, false
	}
	return m, true
}

// stripJSONComments 去掉 JSON 中的 // 与 /* */ 注释，用于 Chrome manifest.json。
func stripJSONComments(data []byte) []byte {
	out := make([]byte, 0, len(data))
	inString := false
	escaped := false
	for i := 0; i < len(data); i++ {
		c := data[i]
		if inString {
			out = append(out, c)
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inString = false
			}
			continue
		}
		if c == '"' {
			inString = true
			out = append(out, c)
			continue
		}
		if c == '/' && i+1 < len(data) && data[i+1] == '/' {
			for i < len(data) && data[i] != '\n' {
				i++
			}
			if i < len(data) {
				out = append(out, '\n')
			}
			continue
		}
		if c == '/' && i+1 < len(data) && data[i+1] == '*' {
			i += 2
			for i+1 < len(data) && !(data[i] == '*' && data[i+1] == '/') {
				i++
			}
			i++
			continue
		}
		out = append(out, c)
	}
	return out
}

func localizeName(extDir, raw string) string {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, "__MSG_") || !strings.HasSuffix(raw, "__") {
		return raw
	}
	key := strings.TrimSuffix(strings.TrimPrefix(raw, "__MSG_"), "__")
	manifest, ok := readManifest(extDir)
	if !ok || manifest.DefaultLocale == "" {
		return raw
	}
	path := filepath.Join(extDir, "_locales", manifest.DefaultLocale, "messages.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return raw
	}
	var messages map[string]struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(stripJSONComments(data), &messages); err != nil {
		return raw
	}
	for name, item := range messages {
		if strings.EqualFold(name, key) && item.Message != "" {
			return item.Message
		}
	}
	return raw
}

func policyBlocklistKey(kind string, machine bool) string {
	var browser string
	switch kind {
	case KindEdge:
		browser = "Microsoft\\Edge"
	case KindBrave:
		browser = "BraveSoftware\\Brave"
	case KindVivaldi:
		browser = "Vivaldi"
	case KindOpera:
		browser = "Opera Software\\Opera"
	default:
		browser = "Google\\Chrome"
	}
	if machine {
		return `SOFTWARE\Policies\` + browser + `\ExtensionInstallBlocklist`
	}
	return `Software\Policies\` + browser + `\ExtensionInstallBlocklist`
}

func blocklistEntries(kind string, root registry.Key, machine bool) map[string]string {
	entries := make(map[string]string)
	path := policyBlocklistKey(kind, machine)
	names, err := winreg.ValueNames(root, path)
	if err != nil {
		return entries
	}
	for _, name := range names {
		value, ok := winreg.GetString(root, path, name)
		if !ok {
			continue
		}
		id := strings.TrimSpace(value)
		if id != "" {
			entries[strings.ToLower(id)] = name
		}
	}
	return entries
}

func isExtensionBlocked(kind, id string) bool {
	lower := strings.ToLower(id)
	if _, ok := blocklistEntries(kind, registry.CURRENT_USER, false)[lower]; ok {
		return true
	}
	if _, ok := blocklistEntries(kind, registry.LOCAL_MACHINE, true)[lower]; ok {
		return true
	}
	return false
}

// extensionPrefs 是一个 profile 解析后的 Chromium 偏好数据。360 极速浏览器 X
// 等分支把真实状态写在 profile 下 360UID*_V8 子目录的 Preferences 里，外层
// Preferences 只留空壳或旧副本，因此存在 V8 偏好文件时以它为准。
type extensionPrefs struct {
	roots []map[string]any
}

func readExtensionPrefs(profileDir string) extensionPrefs {
	v8Dirs, _ := filepath.Glob(filepath.Join(profileDir, "360UID*_V8"))
	v8Files := make([]string, 0, len(v8Dirs)*2)
	for _, dir := range v8Dirs {
		v8Files = append(v8Files,
			filepath.Join(dir, "Secure Preferences"),
			filepath.Join(dir, "Preferences"),
		)
	}
	if roots := readExtensionPrefRoots(v8Files); len(roots) > 0 {
		return extensionPrefs{roots: roots}
	}
	outerFiles := []string{
		filepath.Join(profileDir, "Secure Preferences"),
		filepath.Join(profileDir, "Preferences"),
	}
	return extensionPrefs{roots: readExtensionPrefRoots(outerFiles)}
}

func readExtensionPrefRoots(files []string) []map[string]any {
	var roots []map[string]any
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		var root map[string]any
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.UseNumber()
		if err := decoder.Decode(&root); err != nil {
			continue
		}
		roots = append(roots, root)
	}
	return roots
}

// entry 返回扩展在偏好数据中的非空登记；多个偏好文件都有登记时取第一份非空项。
func (p extensionPrefs) entry(id string) map[string]any {
	for _, root := range p.roots {
		if entry := extensionPrefEntry(root, id); len(entry) > 0 {
			return entry
		}
	}
	return nil
}

// extensionIDs 返回偏好数据中登记过的全部扩展 ID，去重并排序。
func (p extensionPrefs) extensionIDs() []string {
	seen := make(map[string]bool)
	var ids []string
	for _, root := range p.roots {
		ext, _ := root["extensions"].(map[string]any)
		settings, _ := ext["settings"].(map[string]any)
		for id, raw := range settings {
			if seen[id] {
				continue
			}
			if _, ok := raw.(map[string]any); !ok {
				continue
			}
			seen[id] = true
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

// Chromium 扩展安装位置：4 = UNPACKED，即开发者模式加载的已解压扩展。
const extensionLocationUnpacked = 4

func extensionLocation(entry map[string]any) (int64, bool) {
	raw, ok := entry["location"]
	if !ok {
		return 0, false
	}
	switch number := raw.(type) {
	case json.Number:
		value, err := number.Int64()
		return value, err == nil
	case float64:
		return int64(number), true
	}
	return 0, false
}

// unpackedExtensionDir 解析已解压扩展登记的 path，并校验目录下存在 manifest.json。
func unpackedExtensionDir(profile string, entry map[string]any) string {
	raw, _ := entry["path"].(string)
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	dir := raw
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(profile, dir)
	}
	if _, err := os.Stat(filepath.Join(dir, "manifest.json")); err != nil {
		return ""
	}
	return dir
}

// extensionEntryValid 判断登记是否包含真实的安装信息。卸载残留可能只剩计时
// 字段或空壳 {}，已安装的扩展登记至少包含 location / path / manifest 之一。
func extensionEntryValid(entry map[string]any) bool {
	if len(entry) == 0 {
		return false
	}
	for _, key := range []string{"location", "path", "manifest"} {
		if _, ok := entry[key]; ok {
			return true
		}
	}
	return false
}

// extensionIsInstalled 报告扩展是否在偏好文件中有有效登记。浏览器卸载扩展后
// 可能残留 Extensions 目录与空壳 {} 登记（360 分支常见），这类残留不应展示。
func extensionIsInstalled(prefs extensionPrefs, id string) bool {
	return extensionEntryValid(prefs.entry(id))
}

// isBuiltinExtensionLocation 判断 Chromium 扩展登记位置是否属于内置组件：
// 1 = INTERNAL，5 = COMPONENT，10 = EXTERNAL_COMPONENT。
// 360 等分支可能把普通扩展也写成 INTERNAL，因此官方 Chromium 内核才把 1 视为内置项。
func isBuiltinExtensionLocation(kind string, location int64) bool {
	switch location {
	case 5, 10:
		return true
	case 1:
		return policyBlocklistSupported(kind)
	}
	return false
}

// extensionIsBuiltin 报告扩展是否属于浏览器内置组件，这类扩展不做用户管理。
func extensionIsBuiltin(kind string, prefs extensionPrefs, id string) bool {
	for _, root := range prefs.roots {
		entry := extensionPrefEntry(root, id)
		if len(entry) == 0 {
			continue
		}
		if location, ok := extensionLocation(entry); ok && isBuiltinExtensionLocation(kind, location) {
			return true
		}
	}
	return false
}

func extensionStateDisabled(prefs extensionPrefs, id string) bool {
	for _, root := range prefs.roots {
		entry := extensionPrefEntry(root, id)
		if len(entry) == 0 {
			continue
		}
		disabled := false
		if raw, ok := entry["state"]; ok {
			value := int64(0)
			switch number := raw.(type) {
			case json.Number:
				parsed, err := number.Int64()
				if err != nil {
					continue
				}
				value = parsed
			case float64:
				value = int64(number)
			default:
				continue
			}
			// Chromium 的 Extension::State：DISABLED=0，ENABLED=1；
			// 2/3 是废弃的非启用状态，也不能按已启用展示。
			disabled = value != 1
		}
		// 新版 Chromium 用 disable_reasons 判定禁用；部分旧版或分支可能写成整数掩码。
		switch reasons := entry["disable_reasons"].(type) {
		case []any:
			for _, reason := range reasons {
				switch value := reason.(type) {
				case json.Number:
					if number, err := value.Int64(); err == nil && number != 0 {
						disabled = true
					}
				case float64:
					if value != 0 {
						disabled = true
					}
				}
			}
		case json.Number:
			if value, err := reasons.Int64(); err == nil && value != 0 {
				disabled = true
			}
		case float64:
			if reasons != 0 {
				disabled = true
			}
		}
		if disabled {
			return true
		}
	}
	return false
}

func extensionPrefEntry(root map[string]any, id string) map[string]any {
	ext, _ := root["extensions"].(map[string]any)
	if ext == nil {
		return nil
	}
	settings, _ := ext["settings"].(map[string]any)
	if settings == nil {
		return nil
	}
	entry, _ := settings[id].(map[string]any)
	return entry
}

// SetEnabled 启用或禁用插件。
// IE BHO 使用 Ext\Settings\CLSID 的 Flags 值；
// Chrome / Edge 扩展使用官方 ExtensionInstallBlocklist 策略。
func SetEnabled(item Item, enabled bool) error {
	switch item.Kind {
	case KindIE:
		return setIEEnabled(item, enabled)
	case "firefox":
		return errors.New("请在 Firefox 的扩展管理页中启用或禁用扩展")
	case "safari":
		return errors.New("该浏览器（Safari）不支持在此管理中修改扩展")
	}
	if policyBlocklistSupported(item.Kind) || isChromiumKind(item.Kind) {
		return setExtensionEnabled(item, enabled)
	}
	return errors.New("未知的插件类别")
}

func setIEEnabled(item Item, enabled bool) error {
	machineSettings := ieSettingsPath("HKLM") + `\` + item.CLSID
	userSettings := ieSettingsPath("HKCU") + `\` + item.CLSID
	if enabled {
		if flags, ok := winreg.GetDWORD(registry.LOCAL_MACHINE, machineSettings, "Flags"); ok && flags&1 != 0 {
			if err := winreg.SetDWORD(registry.LOCAL_MACHINE, machineSettings, "Flags", flags&^1); err != nil {
				if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
					return errNeedAdmin
				}
				return fmt.Errorf("启用加载项失败：%w", err)
			}
		}
		if _, ok := winreg.GetDWORD(registry.CURRENT_USER, userSettings, "Flags"); ok {
			if err := winreg.SetDWORD(registry.CURRENT_USER, userSettings, "Flags", 0); err != nil {
				return fmt.Errorf("启用加载项失败：%w", err)
			}
		}
		return nil
	}
	if err := winreg.SetDWORD(registry.CURRENT_USER, userSettings, "Flags", 1); err != nil {
		return fmt.Errorf("禁用加载项失败：%w", err)
	}
	return nil
}

func removeBlocklistID(kind, id string) error {
	lower := strings.ToLower(id)
	for _, machine := range []bool{false, true} {
		root := registry.CURRENT_USER
		if machine {
			root = registry.LOCAL_MACHINE
		}
		path := policyBlocklistKey(kind, machine)
		entries := blocklistEntries(kind, root, machine)
		if name, ok := entries[lower]; ok {
			if err := winreg.DeleteValue(root, path, name); err != nil {
				if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
					return errNeedAdmin
				}
				return fmt.Errorf("修改浏览器策略失败：%w", err)
			}
		}
	}
	return nil
}

func addBlocklistID(kind, id string) error {
	path := policyBlocklistKey(kind, false)
	entries := blocklistEntries(kind, registry.CURRENT_USER, false)
	if _, ok := entries[strings.ToLower(id)]; ok {
		return nil
	}
	if isExtensionBlockedByMachine(kind, id) {
		return nil
	}
	used := make(map[string]bool)
	for _, name := range entries {
		used[name] = true
	}
	names, _ := winreg.ValueNames(registry.CURRENT_USER, path)
	for _, name := range names {
		used[name] = true
	}
	index := 1
	for used[strconv.Itoa(index)] {
		index++
	}
	if err := winreg.SetString(registry.CURRENT_USER, path, strconv.Itoa(index), id); err != nil {
		return fmt.Errorf("写入浏览器策略失败：%w", err)
	}
	return nil
}

func isExtensionBlockedByMachine(kind, id string) bool {
	_, ok := blocklistEntries(kind, registry.LOCAL_MACHINE, true)[strings.ToLower(id)]
	return ok
}

// policyBlocklistSupported 报告该浏览器是否使用官方 ExtensionInstallBlocklist 策略。
func policyBlocklistSupported(kind string) bool {
	switch kind {
	case KindChrome, KindEdge, KindBrave, KindVivaldi, KindOpera:
		return true
	}
	return false
}

func setExtensionEnabled(item Item, enabled bool) error {
	if !policyBlocklistSupported(item.Kind) {
		return errors.New("该浏览器的扩展启用/禁用暂不支持在此修改，请在浏览器的扩展管理页中操作")
	}
	if enabled {
		if err := removeBlocklistID(item.Kind, item.ExtensionID); err != nil {
			return err
		}
		if extensionStateDisabled(readExtensionPrefs(item.ProfileDir), item.ExtensionID) {
			return errors.New("该扩展已在浏览器扩展页中被手动关闭，请打开浏览器重新启用")
		}
		return nil
	}
	if err := addBlocklistID(item.Kind, item.ExtensionID); err != nil {
		return err
	}
	return nil
}

// Delete 删除插件或扩展。
func Delete(item Item) error {
	switch item.Kind {
	case KindIE:
		return deleteIE(item)
	case "firefox":
		return deleteFirefoxExtension(item)
	case "safari":
		return errors.New("该浏览器（Safari）不支持在此管理中删除扩展")
	}
	if policyBlocklistSupported(item.Kind) || isChromiumKind(item.Kind) {
		return deleteExtension(item)
	}
	return errors.New("未知的插件类别")
}

func isChromiumKind(kind string) bool {
	switch kind {
	case "qqbrowser", "sogoubrowser", "maxthon", "360chromex", "360se":
		return true
	}
	return false
}

func deleteFirefoxExtension(item Item) error {
	path := item.ExtDir
	if path == "" {
		return errors.New("未找到扩展文件")
	}
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("未找到扩展文件：%w", err)
	}
	if info.IsDir() {
		err = os.RemoveAll(path)
	} else {
		err = os.Remove(path)
	}
	if err != nil {
		return fmt.Errorf("删除 Firefox 扩展失败：%w", err)
	}
	return nil
}

func deleteIE(item Item) error {
	root := registry.CURRENT_USER
	if item.RootName == "HKLM" {
		root = registry.LOCAL_MACHINE
	}
	if err := winreg.DeleteTree(root, item.Path); err != nil {
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return errNeedAdmin
		}
		return fmt.Errorf("删除加载项注册失败：%w", err)
	}
	_ = winreg.DeleteTree(registry.CURRENT_USER, ieSettingsPath("HKCU")+`\`+item.CLSID)
	_ = winreg.DeleteTree(registry.LOCAL_MACHINE, ieSettingsPath("HKLM")+`\`+item.CLSID)
	return nil
}

func deleteExtension(item Item) error {
	if item.Unpacked {
		return errors.New("已解压扩展直接从来源目录加载，请先在浏览器扩展管理页移除")
	}
	if item.ExtDir == "" {
		return errors.New("未找到扩展目录")
	}
	if policyBlocklistSupported(item.Kind) {
		if err := removeBlocklistID(item.Kind, item.ExtensionID); err != nil && !errors.Is(err, errNeedAdmin) {
			return err
		}
	}
	idDir := filepath.Dir(item.ExtDir)
	if err := os.RemoveAll(idDir); err != nil {
		if errors.Is(err, os.ErrPermission) {
			return errors.New("删除扩展失败：文件正在被浏览器占用，请先完全退出浏览器")
		}
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return errors.New("删除扩展失败：文件正在被浏览器占用，请先完全退出浏览器")
		}
		return fmt.Errorf("删除扩展失败：%w", err)
	}
	return nil
}
