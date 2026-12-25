//go:build windows

// Package winapi 封装本程序用到的 Windows 系统能力。
package winapi

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	// MinWindows10Build 是 Windows 10 首个正式版的构建号。
	MinWindows10Build = 10240
	// windows11Build 是 Windows 11 首个正式版的构建号。
	windows11Build = 22000
)

// Version 描述当前 Windows 版本。
type Version struct {
	Major         uint32
	Minor         uint32
	Build         uint32
	BuildRevision uint32 // 更新修订号（UBR），如 19045.6390 中的 6390
}

// String 返回适合界面展示的版本名。
func (v Version) String() string {
	name := "Windows 10"
	if v.Build >= windows11Build {
		name = "Windows 11"
	}
	if v.BuildRevision > 0 {
		return fmt.Sprintf("%s（Build %d.%d）", name, v.Build, v.BuildRevision)
	}
	return fmt.Sprintf("%s（Build %d）", name, v.Build)
}

// CurrentVersion 用 x/sys 的 RtlGetVersion 获取真实版本号，不受兼容性清单影响；
// 更新修订号 UBR 不在 RtlGetVersion 中，从注册表读取，读不到时按 0 处理。
func CurrentVersion() Version {
	info := windows.RtlGetVersion()
	return Version{
		Major:         info.MajorVersion,
		Minor:         info.MinorVersion,
		Build:         info.BuildNumber,
		BuildRevision: readUBR(),
	}
}

func readUBR() uint32 {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE,
		`SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE)
	if err != nil {
		return 0
	}
	defer key.Close()
	value, _, err := key.GetIntegerValue("UBR")
	if err != nil || value > 1<<32-1 {
		return 0
	}
	return uint32(value)
}

// CheckSupported 检查系统是否为 Windows 10 或 Windows 11。
func CheckSupported() error {
	v := CurrentVersion()
	if v.Major < 10 || (v.Major == 10 && v.Build < MinWindows10Build) {
		return fmt.Errorf("本程序仅支持 Windows 10 和 Windows 11，当前系统版本为 %d.%d.%d", v.Major, v.Minor, v.Build)
	}
	return nil
}

// IsElevated 报告当前进程是否以管理员权限运行，取自 x/sys 的标准实现。
func IsElevated() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

// MessageBox 显示系统原生的提示框，主要用于启动阶段无法使用界面时。
func MessageBox(title, text string, isError bool) {
	titlePtr, _ := windows.UTF16PtrFromString(title)
	textPtr, _ := windows.UTF16PtrFromString(text)
	flags := uintptr(0x00000040) // MB_ICONINFORMATION
	if isError {
		flags = 0x00000010 // MB_ICONERROR
	}
	proc := windows.NewLazySystemDLL("user32.dll").NewProc("MessageBoxW")
	_, _, _ = proc.Call(0, uintptr(unsafe.Pointer(textPtr)), uintptr(unsafe.Pointer(titlePtr)), flags)
}
