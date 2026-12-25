//go:build windows

package tests

import (
	"os"
	"path/filepath"
	"testing"

	"com.aimole/winsetting/internal/winapi"
)

// TestSplitCommandQuoted 验证带引号命令行。
func TestSplitCommandQuoted(t *testing.T) {
	exe, args := winapi.SplitCommand(`"C:\Program Files\App\uninst.exe" /S`)
	if exe != `C:\Program Files\App\uninst.exe` || args != "/S" {
		t.Fatalf("带引号拆分 = %q, %q", exe, args)
	}
}

// TestSplitCommandUnquotedSpaces 验证无引号但路径带空格的命令行不会被截断成 "C:\Program"。
func TestSplitCommandUnquotedSpaces(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Program Files (x86)", "Demo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	exePath := filepath.Join(dir, "uninst.exe")
	if err := os.WriteFile(exePath, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	exe, args := winapi.SplitCommand(exePath + " /S")
	if exe != exePath || args != "/S" {
		t.Errorf("带参数拆分 = %q, %q，期望 %q, %q", exe, args, exePath, "/S")
	}
	exe, args = winapi.SplitCommand(exePath)
	if exe != exePath || args != "" {
		t.Errorf("无参数拆分 = %q, %q，期望 %q, \"\"", exe, args, exePath)
	}

	// 文件确实不存在时，按 .exe 后缀截取完整路径，而不是第一个空格。
	missing := `C:\NotExists\Program Files\App\uninst.exe /quiet`
	exe, args = winapi.SplitCommand(missing)
	if exe != `C:\NotExists\Program Files\App\uninst.exe` || args != "/quiet" {
		t.Errorf("无效路径拆分 = %q, %q", exe, args)
	}
}
