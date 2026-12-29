//go:build windows

package tests

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows/registry"

	"com.aimole/winsetting/internal/browsers"
	"com.aimole/winsetting/internal/startup"
	"com.aimole/winsetting/internal/tweaks"
	"com.aimole/winsetting/internal/winapi"
	"com.aimole/winsetting/internal/winreg"
)

// TestIEListSkipsInvalidBHO 校验没有 COM 注册或标记不由 IE 加载的残留 BHO 不会出现在列表中。
func TestIEListSkipsInvalidBHO(t *testing.T) {
	const bhoBase = `Software\Microsoft\Windows\CurrentVersion\Explorer\Browser Helper Objects\`
	const clsidBase = `Software\Classes\CLSID\`
	cases := []struct {
		clsid     string
		clsidPath string
		setup     func(bhoPath string) error
	}{
		{
			clsid: "{7E9F6B7A-3C1E-4B8A-9F2D-0A1B2C3D4E5F}",
			setup: func(bhoPath string) error {
				key, _, err := registry.CreateKey(registry.CURRENT_USER, bhoPath, registry.CREATE_SUB_KEY)
				if err != nil {
					return err
				}
				return key.Close()
			},
		},
		{
			clsid:     "{8F0A7C8B-4D2F-4C9B-A03E-1B2C3D4E5F60}",
			clsidPath: clsidBase + `{8F0A7C8B-4D2F-4C9B-A03E-1B2C3D4E5F60}`,
			setup: func(bhoPath string) error {
				clsidPath := clsidBase + `{8F0A7C8B-4D2F-4C9B-A03E-1B2C3D4E5F60}`
				if err := winreg.SetString(registry.CURRENT_USER, clsidPath, "", "Test BHO"); err != nil {
					return err
				}
				if err := winreg.SetString(registry.CURRENT_USER, clsidPath+`\InprocServer32`, "", `C:\Windows\System32\shell32.dll`); err != nil {
					return err
				}
				return winreg.SetString(registry.CURRENT_USER, bhoPath, "NoInternetExplorer", "1")
			},
		},
	}
	for _, tc := range cases {
		bhoPath := bhoBase + tc.clsid
		if winreg.Exists(registry.CURRENT_USER, bhoPath) || (tc.clsidPath != "" && winreg.Exists(registry.CURRENT_USER, tc.clsidPath)) {
			t.Skipf("测试用 BHO 键已存在：%s", tc.clsid)
		}
		if err := tc.setup(bhoPath); err != nil {
			t.Fatalf("创建测试 BHO 失败：%v", err)
		}
		t.Cleanup(func() {
			_ = winreg.DeleteTree(registry.CURRENT_USER, bhoPath)
			if tc.clsidPath != "" {
				_ = winreg.DeleteTree(registry.CURRENT_USER, tc.clsidPath)
			}
		})
		for _, item := range browsers.ListIE() {
			if strings.EqualFold(item.CLSID, tc.clsid) {
				t.Errorf("无效 BHO %s 不应出现在 IE 插件列表中", tc.clsid)
			}
		}
	}
}

// TestChromiumListSkipsBuiltinAndResidualExtensions 校验内置组件与卸载残留扩展不会出现在扩展列表中。
func TestChromiumListSkipsBuiltinAndResidualExtensions(t *testing.T) {
	profile := filepath.Join(t.TempDir(), "Default")
	extRoot := filepath.Join(profile, "Extensions")
	manifest := `{"manifest_version": 3, "name": "测试扩展", "version": "1.0"}`
	ids := []string{
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", // 无登记，视为已卸载残留
		"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", // 内置组件
		"cccccccccccccccccccccccccccccccc", // 禁用原因
		"dddddddddddddddddddddddddddddddd", // state=1 但有禁用原因
		"eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee", // state=2，废弃的非启用状态
		"ffffffffffffffffffffffffffffffff", // 只剩计时字段的残留登记
	}
	for _, id := range ids {
		dir := filepath.Join(extRoot, id, "1.0_0")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	prefs := `{"extensions":{"settings":{
		"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb":{"location":10},
		"cccccccccccccccccccccccccccccccc":{"location":4,"disable_reasons":[1]},
		"dddddddddddddddddddddddddddddddd":{"location":4,"state":1,"disable_reasons":[1]},
		"eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee":{"location":4,"state":2},
		"ffffffffffffffffffffffffffffffff":{"lastpingday":1700000000}
	}}}`
	if err := os.WriteFile(filepath.Join(profile, "Secure Preferences"), []byte(prefs), 0o644); err != nil {
		t.Fatal(err)
	}
	items := browsers.ListExtensionsFor(browsers.Browser{Kind: browsers.KindChrome, UserData: filepath.Dir(profile)})
	if len(items) != 3 {
		t.Fatalf("扩展列表条数 = %d，期望 3（残留与内置组件不列出，禁用扩展仍列出）：%+v", len(items), items)
	}
	states := map[string]bool{}
	for _, item := range items {
		states[item.ExtensionID] = item.Enabled
	}
	for _, id := range []string{
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		"ffffffffffffffffffffffffffffffff",
	} {
		if _, ok := states[id]; ok {
			t.Errorf("偏好文件无有效登记的残留扩展 %s 不应出现在扩展列表中", id)
		}
	}
	for _, id := range []string{
		"cccccccccccccccccccccccccccccccc",
		"dddddddddddddddddddddddddddddddd",
		"eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee",
	} {
		if enabled, ok := states[id]; !ok || enabled {
			t.Errorf("扩展 %s 应显示为未启用，states=%v", id, states)
		}
	}
	if _, ok := states["bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"]; ok {
		t.Errorf("内置组件扩展不应出现在扩展列表中")
	}
}

// TestListTasksMarksBuiltin 校验计划任务默认隐藏规则：Windows 自带任务与
// 非当前用户（SYSTEM 等）运行的任务标记为 Builtin，其余对当前用户可见。
func TestListTasksMarksBuiltin(t *testing.T) {
	items := startup.ListTasks()
	if len(items) == 0 {
		t.Skip("未读取到计划任务")
	}
	builtin, third := 0, 0
	current := strings.ToLower(os.Getenv("USERNAME"))
	for _, item := range items {
		if item.Builtin {
			builtin++
			continue
		}
		third++
		if item.User == "—" {
			continue
		}
		if !strings.HasSuffix(strings.ToLower(item.User), current) {
			t.Errorf("未隐藏的任务 %s 运行账户 = %q，应属于当前用户 %q", item.Key, item.User, current)
		}
	}
	if builtin == 0 {
		t.Fatalf("应存在系统自带任务，builtin=%d third=%d", builtin, third)
	}
	if third == 0 {
		t.Skip("本机没有第三方计划任务，跳过可见项校验")
	}
}

// TestChromiumReads360V8Preferences 校验 360 分支写在 360UID*_V8 目录里的扩展状态能被正确读取。
func TestChromiumReads360V8Preferences(t *testing.T) {
	profile := filepath.Join(t.TempDir(), "Default")
	extRoot := filepath.Join(profile, "Extensions")
	manifest := `{"manifest_version": 3, "name": "测试扩展", "version": "1.0"}`
	for _, id := range []string{
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		"cccccccccccccccccccccccccccccccc",
	} {
		dir := filepath.Join(extRoot, id, "1.0_0")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// 外层 Preferences 只留空壳或旧副本，真实状态在 360UID*_V8/Preferences 中。
	outerPrefs := `{"extensions":{"settings":{
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa":{},
		"cccccccccccccccccccccccccccccccc":{"location":4,"path":"cccccccccccccccccccccccccccccccc\\1.0_0","state":1}
	}}}`
	if err := os.WriteFile(filepath.Join(profile, "Preferences"), []byte(outerPrefs), 0o644); err != nil {
		t.Fatal(err)
	}
	v8Prefs := `{"extensions":{"settings":{
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa":{"location":4,"state":0,"disable_reasons":1},
		"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb":{"location":4,"state":1},
		"cccccccccccccccccccccccccccccccc":{}
	}}}`
	if err := os.MkdirAll(filepath.Join(profile, "360UID123456_V8"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profile, "360UID123456_V8", "Preferences"), []byte(v8Prefs), 0o644); err != nil {
		t.Fatal(err)
	}
	items := browsers.ListExtensionsFor(browsers.Browser{Kind: browsers.KindChrome, UserData: filepath.Dir(profile)})
	states := map[string]bool{}
	for _, item := range items {
		states[item.ExtensionID] = item.Enabled
	}
	if enabled, ok := states["aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"]; !ok || enabled {
		t.Errorf("V8 目录登记禁用的扩展应显示为未启用，states=%v", states)
	}
	if enabled, ok := states["bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"]; !ok || !enabled {
		t.Errorf("V8 目录登记启用的扩展应显示为已启用，states=%v", states)
	}
	if _, ok := states["cccccccccccccccccccccccccccccccc"]; ok {
		t.Errorf("空壳 {} 登记的残留扩展不应出现在扩展列表中")
	}
}

// TestChromiumListIncludesUnpackedExtensions 校验开发者模式加载的已解压扩展（location=4）也能列出。
func TestChromiumListIncludesUnpackedExtensions(t *testing.T) {
	userData := t.TempDir()
	profile := filepath.Join(userData, "Default")
	const unpackedID = "oogbclbbninliongijffeeggalppliok"
	unpackedDir := filepath.Join(t.TempDir(), "extension", "chromium")
	if err := os.MkdirAll(unpackedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"manifest_version": 3, "name": "Mister Download Manager", "version": "0.6.1"}`
	if err := os.WriteFile(filepath.Join(unpackedDir, "manifest.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	const missingID = "pppppppppppppppppppppppppppppppp"
	prefs := fmt.Sprintf(`{"extensions":{"settings":{
		%q:{"location":4,"path":%q},
		%q:{"location":4,"path":%q}
	}}}`, unpackedID, unpackedDir, missingID, filepath.Join(t.TempDir(), "missing"))
	if err := os.MkdirAll(profile, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profile, "Preferences"), []byte(prefs), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{
		browsers.KindChrome,
		browsers.KindEdge,
		browsers.KindBrave,
		browsers.KindVivaldi,
		browsers.KindOpera,
		"qqbrowser",
		"sogoubrowser",
		"maxthon",
		"360chromex",
		"360se",
	} {
		t.Run(kind, func(t *testing.T) {
			items := browsers.ListExtensionsFor(browsers.Browser{Kind: kind, UserData: userData})
			if len(items) != 1 {
				t.Fatalf("扩展列表条数 = %d，期望 1：%+v", len(items), items)
			}
			item := items[0]
			if item.ExtensionID != unpackedID || !item.Enabled || !item.Unpacked || item.ExtDir != unpackedDir {
				t.Errorf("已解压扩展解析结果不正确：%+v", item)
			}
			if item.Name != "Mister Download Manager" {
				t.Errorf("扩展名称 = %q，期望 Mister Download Manager", item.Name)
			}
			if err := browsers.Delete(item); err == nil {
				t.Errorf("已解压扩展不应通过删除扩展文件来移除")
			}
			if _, err := os.Stat(filepath.Join(unpackedDir, "manifest.json")); err != nil {
				t.Fatalf("已解压扩展来源目录不应被删除：%v", err)
			}
		})
	}
}

// TestListServicesMarksBuiltin 校验服务的自带标记：svchost 宿主与 Windows 目录
// 下以系统账户运行的服务默认隐藏，第三方服务对当前用户可见。
func TestListServicesMarksBuiltin(t *testing.T) {
	items := startup.ListServices()
	if len(items) == 0 {
		t.Skip("未读取到服务列表")
	}
	builtin, third := 0, 0
	for _, item := range items {
		lower := strings.ToLower(item.File)
		if strings.HasSuffix(lower, "\\svchost.exe") && !item.Builtin {
			t.Errorf("svchost 宿主服务 %s 应标记为系统自带", item.Key)
		}
		if item.Builtin {
			builtin++
		} else {
			third++
		}
	}
	if builtin == 0 {
		t.Fatalf("应存在 svchost 宿主或 Windows 目录下的系统服务，builtin=%d third=%d", builtin, third)
	}
	if third == 0 {
		t.Skip("本机没有第三方服务，跳过可见项校验")
	}
}

// TestEmptyRecycleBinDoesNotFail 校验回收站为空时扫描与清理都提示回收站为空而不是失败。
func TestEmptyRecycleBinDoesNotFail(t *testing.T) {
	count, _, err := winapi.RecycleBinSize()
	if err != nil {
		t.Fatalf("查询回收站失败：%v", err)
	}
	if count > 0 {
		t.Skipf("回收站中有 %d 项，跳过空回收站验证", count)
	}
	rows := tweaks.ScanCleanSelected([]string{"system.recycle_bin"})
	if len(rows) != 1 {
		t.Fatalf("扫描结果条数 = %d，期望 1", len(rows))
	}
	if rows[0].Count != 0 || rows[0].Note != "回收站为空" {
		t.Errorf("空回收站扫描结果 = count %d, note %q，期望 count 0、note 回收站为空", rows[0].Count, rows[0].Note)
	}
	res := tweaks.CleanSelected([]string{"system.recycle_bin"})
	if res.Failed() != 0 {
		t.Errorf("空回收站清理失败数 = %d，期望 0", res.Failed())
	}
	if len(res.Categories) != 1 {
		t.Fatalf("清理结果条数 = %d，期望 1", len(res.Categories))
	}
	if res.Categories[0].Removed != 0 || res.Categories[0].Note != "回收站为空" {
		t.Errorf("空回收站清理结果 = removed %d, note %q，期望 removed 0、note 回收站为空", res.Categories[0].Removed, res.Categories[0].Note)
	}
}

// TestVersionString 校验版本名包含更新修订号，缺失修订号时只显示构建号。
func TestVersionString(t *testing.T) {
	cases := []struct {
		v    winapi.Version
		want string
	}{
		{winapi.Version{Major: 10, Build: 19045, BuildRevision: 6390}, "Windows 10（Build 19045.6390）"},
		{winapi.Version{Major: 10, Build: 19045}, "Windows 10（Build 19045）"},
		{winapi.Version{Major: 10, Build: 22631, BuildRevision: 4317}, "Windows 11（Build 22631.4317）"},
	}
	for _, tc := range cases {
		if got := tc.v.String(); got != tc.want {
			t.Errorf("Version%+v.String() = %q，期望 %q", tc.v, got, tc.want)
		}
	}
}

// TestSupportedWindows 校验本机版本号解析与最低系统要求判定。
func TestSupportedWindows(t *testing.T) {
	if err := winapi.CheckSupported(); err != nil {
		t.Fatalf("当前系统不受支持：%v", err)
	}
	v := winapi.CurrentVersion()
	if v.Major != 10 || v.Build < winapi.MinWindows10Build {
		t.Fatalf("系统版本异常：%d.%d.%d", v.Major, v.Minor, v.Build)
	}
	if !strings.HasPrefix(v.String(), "Windows 10") && !strings.HasPrefix(v.String(), "Windows 11") {
		t.Fatalf("版本名异常：%s", v.String())
	}
}

// TestTweakStateReadsDoNotPanic 校验各系统状态读取在真实环境不会崩溃。
func TestTweakStateReadsDoNotPanic(t *testing.T) {
	_ = tweaks.CommandPromptEnabled()
	_ = tweaks.SuperAdminEnabled()
	_ = tweaks.DllRegisterEnabled()
	_ = tweaks.ShortcutArrowRemoved()
	_ = winapi.IsElevated()
}

// TestListContextMenusCoversBothExtensionPoints 校验右键菜单扫描同时覆盖
// COM 处理器与静态动词两类官方扩展点，且排除系统内置项。
func TestListContextMenusCoversBothExtensionPoints(t *testing.T) {
	items := startup.ListContextMenus()
	var com, static int
	hasStaticCommand := false
	for _, item := range items {
		if item.Kind != startup.KindMenu {
			t.Fatalf("右键菜单扫描返回了非菜单项：%s", item.ID)
		}
		if item.CLSID == "" {
			static++
			if strings.Contains(strings.ToLower(item.File), ".exe") {
				hasStaticCommand = true
			}
		} else {
			com++
		}
		if item.Builtin {
			t.Errorf("系统内置项 %q 不应出现在扫描结果里", item.Key)
		}
		// Detail 应为对象类别（File/Directory/Drive/Folder）。
		switch item.Detail {
		case "File", "Directory", "Drive", "Folder":
		default:
			t.Errorf("条目 %q 的类别 = %q，应为 File/Directory/Drive/Folder 之一", item.Key, item.Detail)
		}
	}
	if com == 0 {
		t.Error("本机应有第三方 COM shellex 处理器，扫描结果为 0")
	}
	if static == 0 {
		t.Error("本机应有第三方静态 shell 动词（git 等），扫描结果为 0")
	}
	if !hasStaticCommand {
		t.Error("静态动词项应带可执行文件命令")
	}
}

// TestStaticVerbScanAndToggle 用临时 HKCU 动词键做扫描、禁用、启用、删除的完整往返。
func TestStaticVerbScanAndToggle(t *testing.T) {
	verbPath := `Software\Classes\Directory\shell\WinSettingTestVerb`
	if err := winreg.SetString(registry.CURRENT_USER, verbPath, "MUIVerb", "WinSetting 测试动词"); err != nil {
		t.Fatalf("写测试动词失败：%v", err)
	}
	if err := winreg.SetString(registry.CURRENT_USER, verbPath+`\command`, "", "cmd.exe /c echo winsetting-test"); err != nil {
		t.Fatalf("写测试 command 失败：%v", err)
	}
	defer func() { _ = winreg.DeleteTree(registry.CURRENT_USER, verbPath) }()

	items := startup.ListContextMenus()
	var found *startup.Item
	for i := range items {
		if items[i].CLSID == "" && items[i].Name == "WinSetting 测试动词" {
			found = &items[i]
			break
		}
	}
	if found == nil {
		t.Fatal("扫描结果应包含临时静态动词")
	}
	if found.Name != "WinSetting 测试动词" {
		t.Errorf("显示名 = %q，期望 MUIVerb", found.Name)
	}
	if !found.Enabled {
		t.Error("初始状态应为已启用")
	}

	if err := startup.SetEnabled(*found, false); err != nil {
		t.Fatalf("禁用静态动词失败：%v", err)
	}
	if !winreg.ValueExists(registry.CURRENT_USER, verbPath, "ProgrammaticAccessOnly") {
		t.Fatal("禁用后应写入 ProgrammaticAccessOnly")
	}
	for _, item := range startup.ListContextMenus() {
		if item.ID == found.ID && item.Enabled {
			t.Error("禁用后扫描结果应为已禁用")
		}
	}

	if err := startup.SetEnabled(*found, true); err != nil {
		t.Fatalf("启用静态动词失败：%v", err)
	}
	if winreg.ValueExists(registry.CURRENT_USER, verbPath, "ProgrammaticAccessOnly") {
		t.Fatal("启用后应删除 ProgrammaticAccessOnly")
	}

	if err := startup.Delete(*found); err != nil {
		t.Fatalf("删除静态动词失败：%v", err)
	}
	if winreg.Exists(registry.CURRENT_USER, verbPath) {
		t.Fatal("删除后动词键仍存在")
	}
}
