//go:build windows

package tests

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"com.aimole/winsetting/internal/regclean"
	"com.aimole/winsetting/internal/tweaks"
	"com.aimole/winsetting/internal/winapi"
	"com.aimole/winsetting/internal/winreg"
)

// TestExpandEnvVars 校验 PATH 使用的环境变量展开只处理 %NAME% 且保留未定义与字面 $。
func TestExpandEnvVars(t *testing.T) {
	systemRoot := os.Getenv("SystemRoot")
	if got := winapi.ExpandEnvVars(`%SystemRoot%\System32`); got != filepath.Join(systemRoot, "System32") {
		t.Errorf("展开 SystemRoot = %q", got)
	}
	for _, value := range []string{`%WINSETTING_UNDEFINED_VAR%\bin`, `C:\$literal\bin`} {
		if got := winapi.ExpandEnvVars(value); got != value {
			t.Errorf("ExpandEnvVars(%q) = %q，期望保持不变", value, got)
		}
	}
}

// TestIsLocalFixedPath 校验快捷方式与 PATH 只把本地固定磁盘当作可判定路径。
func TestIsLocalFixedPath(t *testing.T) {
	if !winapi.IsLocalFixedPath(filepath.Join(os.Getenv("SystemRoot"), "System32")) {
		t.Error("系统目录应位于本地固定磁盘")
	}
	for _, path := range []string{`\\server\share\file.lnk`, `relative\file.lnk`, `C:relative\file.lnk`, `\absolute-without-volume`, ``} {
		if winapi.IsLocalFixedPath(path) {
			t.Errorf("路径 %q 不应判定为本地固定磁盘路径", path)
		}
	}
}

// TestExpandEnvKeepsUndefinedPercent 校验 %NAME% 与 $NAME 可在同一个命令行路径中展开，
// 且未定义变量保持原文，避免把字面量误判为不存在。
func TestExpandEnvKeepsUndefinedPercent(t *testing.T) {
	systemRoot := os.Getenv("SystemRoot")
	got := winapi.ExpandEnv(`%SystemRoot%\System32;$SystemRoot\System32;%WINSETTING_UNDEFINED_VAR%`)
	want := filepath.Join(systemRoot, "System32") + ";" + filepath.Join(systemRoot, "System32") + ";%WINSETTING_UNDEFINED_VAR%"
	if got != want {
		t.Errorf("ExpandEnv = %q, want %q", got, want)
	}
}

// TestDownloadsCleanTopLevelOnly 校验下载分类只作用于顶层文件，保留子目录与 desktop.ini。
func TestDownloadsCleanTopLevelOnly(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, content string) {
		path := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("创建 %s 目录失败：%v", rel, err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("写入 %s 失败：%v", rel, err)
		}
	}
	write("top.jpg", "xxx")
	write("desktop.ini", "keep")
	write("sub/nested.jpg", "xxxxx")
	write("top.bin", "xxxxxx")
	write("sub/nested.bin", "xxxxxxx")

	count, size := tweaks.ScanDownloadsIn(dir, "images")
	if count != 1 || size != 3 {
		t.Fatalf("图片扫描 = (%d, %d)，期望只统计顶层 top.jpg (1, 3)", count, size)
	}
	freed, removed, failed := tweaks.CleanDownloadsIn(dir, "images")
	if freed != 3 || removed != 1 || failed != 0 {
		t.Fatalf("图片清理 = (%d, %d, %d)，期望只删除顶层 top.jpg (3, 1, 0)", freed, removed, failed)
	}
	if _, err := os.Stat(filepath.Join(dir, "top.jpg")); !os.IsNotExist(err) {
		t.Fatal("顶层 top.jpg 应被删除")
	}
	for _, rel := range []string{"desktop.ini", "sub/nested.jpg", "top.bin", "sub/nested.bin"} {
		if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
			t.Fatalf("%s 应保留：%v", rel, err)
		}
	}

	count, size = tweaks.ScanDownloadsIn(dir, "other")
	if count != 1 || size != 6 {
		t.Fatalf("其他分类扫描 = (%d, %d)，期望只统计顶层 top.bin (1, 6)", count, size)
	}
	freed, removed, failed = tweaks.CleanDownloadsIn(dir, "other")
	if freed != 6 || removed != 1 || failed != 0 {
		t.Fatalf("其他分类清理 = (%d, %d, %d)，期望只删除顶层 top.bin (6, 1, 0)", freed, removed, failed)
	}
	for _, rel := range []string{"desktop.ini", "sub/nested.jpg", "sub/nested.bin"} {
		if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
			t.Fatalf("%s 应保留：%v", rel, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "top.bin")); !os.IsNotExist(err) {
		t.Fatal("顶层 top.bin 应被删除")
	}
}

// TestKnownFolderFallback 校验已知文件夹查询返回绝对路径，失败时可退回默认路径。
func TestKnownFolderFallback(t *testing.T) {
	fallback := `C:\fallback`
	if got := winapi.KnownFolder(nil, fallback); got != fallback {
		t.Errorf("未知文件夹应返回 fallback = %q，实际 %q", fallback, got)
	}
	got := winapi.KnownFolder(windows.FOLDERID_Downloads, fallback)
	if got == "" || !filepath.IsAbs(got) {
		t.Errorf("下载目录应为绝对路径，实际 %q", got)
	}
}

// TestRegcleanFindsAndFixesUnusedExtension 校验未使用的 HKCU 文件扩展名关联可被扫描并修复。
func TestRegcleanFindsAndFixesUnusedExtension(t *testing.T) {
	name := fmt.Sprintf(".winsettingext%d", time.Now().UnixNano())
	path := `Software\Classes\` + name
	progID := fmt.Sprintf("WinSettingMissingProgID%d", time.Now().UnixNano())
	if winreg.Exists(registry.CURRENT_USER, path) {
		t.Skipf("测试扩展键已存在：%s", path)
	}
	if err := winreg.SetString(registry.CURRENT_USER, path, "", progID); err != nil {
		t.Fatalf("创建测试扩展键失败：%v", err)
	}
	defer func() { _ = winreg.DeleteTree(registry.CURRENT_USER, path) }()

	var target *regclean.Finding
	for _, f := range regclean.Scan([]string{regclean.CatExtensions}) {
		if strings.EqualFold(f.RootName, "HKCU") && f.Path == path {
			found := f
			target = &found
			break
		}
	}
	if target == nil {
		t.Fatalf("未扫描到无效扩展名 %s", path)
	}
	if !target.DeleteKey || target.Name != "" {
		t.Errorf("无效扩展名应删除整个扩展项，Finding=%+v", target)
	}
	if err := regclean.Fix(*target); err != nil {
		t.Fatalf("修复无效扩展名失败：%v", err)
	}
	if winreg.Exists(registry.CURRENT_USER, path) {
		t.Fatal("修复后无效扩展名键仍存在")
	}
}
