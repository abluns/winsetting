//go:build windows

package tests

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows/registry"

	"com.aimole/winsetting/internal/regclean"
	"com.aimole/winsetting/internal/winreg"
)

// TestRegistryRoundTrip 校验注册表封装的写、读、删值与递归删除。
func TestRegistryRoundTrip(t *testing.T) {
	base := fmt.Sprintf(`Software\WinSettingTest\%d`, time.Now().UnixNano())
	defer func() {
		_ = winreg.DeleteTree(registry.CURRENT_USER, base)
		// 同时移除空的测试父键，避免被注册表清理视为无效软件项。
		_ = winreg.DeleteTree(registry.CURRENT_USER, `Software\WinSettingTest`)
	}()

	if winreg.Exists(registry.CURRENT_USER, base) {
		t.Fatal("测试键不应预先存在")
	}
	if err := winreg.SetString(registry.CURRENT_USER, base, "", "默认值"); err != nil {
		t.Fatalf("写默认值失败：%v", err)
	}
	if err := winreg.SetString(registry.CURRENT_USER, base, "name", "value"); err != nil {
		t.Fatalf("写字符串失败：%v", err)
	}
	if !winreg.Exists(registry.CURRENT_USER, base) || !winreg.ValueExists(registry.CURRENT_USER, base, "name") {
		t.Fatal("写入后应能读到测试键和值")
	}
	if got, ok := winreg.GetString(registry.CURRENT_USER, base, ""); !ok || got != "默认值" {
		t.Fatalf("默认值 = %q, %v", got, ok)
	}
	if got, ok := winreg.GetString(registry.CURRENT_USER, base, "name"); !ok || got != "value" {
		t.Fatalf("name = %q, %v", got, ok)
	}
	if err := winreg.DeleteValue(registry.CURRENT_USER, base, "name"); err != nil {
		t.Fatalf("删值失败：%v", err)
	}
	if winreg.ValueExists(registry.CURRENT_USER, base, "name") {
		t.Fatal("删除后值仍存在")
	}

	nested := base + `\child\grand`
	if err := winreg.SetString(registry.CURRENT_USER, nested, "deep", "1"); err != nil {
		t.Fatalf("写嵌套键失败：%v", err)
	}
	if err := winreg.DeleteTree(registry.CURRENT_USER, base); err != nil {
		t.Fatalf("递归删除失败：%v", err)
	}
	if winreg.Exists(registry.CURRENT_USER, base) {
		t.Fatal("递归删除后根键仍存在")
	}
}

// TestRegcleanFindsAndFixesEmptySoftwareKey 校验软件根下的空白项会被「无效的软件」识别并可修复。
func TestRegcleanFindsAndFixesEmptySoftwareKey(t *testing.T) {
	name := fmt.Sprintf("WinSettingEmptyTest%d", time.Now().UnixNano())
	path := `Software\` + name
	key, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.ALL_ACCESS)
	if err != nil {
		t.Fatalf("创建空测试键失败：%v", err)
	}
	_ = key.Close()
	defer func() { _ = winreg.DeleteTree(registry.CURRENT_USER, path) }()

	var target *regclean.Finding
	for _, f := range regclean.Scan([]string{regclean.CatUninstaller}) {
		if f.Path == path {
			found := f
			target = &found
			break
		}
	}
	if target == nil {
		t.Fatalf("未扫描到空软件项 %s", path)
	}
	if !target.DeleteKey {
		t.Fatal("空软件项应按删除整项处理")
	}
	if err := regclean.Fix(*target); err != nil {
		t.Fatalf("修复空软件项失败：%v", err)
	}
	if winreg.Exists(registry.CURRENT_USER, path) {
		t.Fatal("修复后空软件项仍存在")
	}
}

// TestActiveXSkipsMicrosoftSharedComponents 确保 Microsoft 共享组件目录不被误报为无效 ActiveX。
func TestActiveXSkipsMicrosoftSharedComponents(t *testing.T) {
	for _, f := range regclean.Scan([]string{regclean.CatActiveX}) {
		desc := strings.ToLower(f.Description)
		if strings.Contains(desc, `common files\microsoft shared`) || strings.Contains(desc, `common files\system`) {
			t.Errorf("系统共享组件不应列为残留：%s（%s）", f.Description, f.Location)
		}
	}
}
