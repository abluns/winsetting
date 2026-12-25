// Package uninstall 通过 Windows 注册表中的卸载登记信息枚举、
// 启动卸载程序并管理已安装程序的显示名称与登记项。
package uninstall

import (
	"errors"
	"fmt"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"com.aimole/winsetting/internal/winapi"
	"com.aimole/winsetting/internal/winreg"
)

var (
	uninstallSubKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall`
	wowUninstallKey = `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`
	machineKey      = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`
)

// Program 描述一个在 Windows 中登记的可卸载程序。
type Program struct {
	ID                   string
	Name                 string
	Publisher            string
	InstallDate          string
	Version              string
	SizeBytes            uint64
	UninstallString      string
	QuietUninstallString string
	ModifyPath           string
	InstallLocation      string
	RootName             string
	Path                 string
}

type source struct {
	root     registry.Key
	rootName string
	path     string
}

// List 枚举当前用户与所有用户（含 32 位视图）登记的可卸载程序。
func List() []Program {
	sources := []source{
		{root: registry.CURRENT_USER, rootName: "HKCU", path: uninstallSubKey},
		{root: registry.LOCAL_MACHINE, rootName: "HKLM", path: machineKey},
		{root: registry.LOCAL_MACHINE, rootName: "HKLM", path: wowUninstallKey},
	}
	seen := make(map[string]bool)
	var list []Program
	for _, src := range sources {
		names, err := winreg.SubKeys(src.root, src.path)
		if err != nil {
			continue
		}
		for _, name := range names {
			path := src.path + `\` + name
			id := src.rootName + "|" + strings.ToLower(path)
			if seen[id] {
				continue
			}
			p, ok := readProgram(src, path)
			if !ok {
				continue
			}
			p.ID = id
			seen[id] = true
			list = append(list, p)
		}
	}
	return list
}

func readProgram(src source, path string) (Program, bool) {
	p := Program{
		RootName:             src.rootName,
		Path:                 path,
		Name:                 strings.TrimSpace(mustString(src.root, path, "DisplayName")),
		Publisher:            strings.TrimSpace(mustString(src.root, path, "Publisher")),
		Version:              strings.TrimSpace(mustString(src.root, path, "DisplayVersion")),
		UninstallString:      strings.TrimSpace(mustString(src.root, path, "UninstallString")),
		QuietUninstallString: strings.TrimSpace(mustString(src.root, path, "QuietUninstallString")),
		ModifyPath:           strings.TrimSpace(mustString(src.root, path, "ModifyPath")),
		InstallLocation:      strings.TrimSpace(mustString(src.root, path, "InstallLocation")),
	}
	if p.Name == "" {
		return Program{}, false
	}
	if systemComponent, ok := winreg.GetDWORD(src.root, path, "SystemComponent"); ok && systemComponent == 1 {
		return Program{}, false
	}
	if parent, _ := winreg.GetString(src.root, path, "ParentKeyName"); parent != "" {
		return Program{}, false
	}
	release, _ := winreg.GetString(src.root, path, "ReleaseType")
	lowerRelease := strings.ToLower(release)
	if strings.Contains(lowerRelease, "update") || strings.Contains(lowerRelease, "hotfix") || strings.Contains(lowerRelease, "security") {
		return Program{}, false
	}
	if p.UninstallString == "" && p.QuietUninstallString == "" && p.ModifyPath == "" {
		return Program{}, false
	}
	if kb, ok := winreg.GetDWORD(src.root, path, "EstimatedSize"); ok && kb > 0 {
		p.SizeBytes = uint64(kb) * 1024
	}
	date := strings.TrimSpace(mustString(src.root, path, "InstallDate"))
	if len(date) == 8 {
		date = date[:4] + "-" + date[4:6] + "-" + date[6:]
	}
	p.InstallDate = date
	return p, true
}

func mustString(root registry.Key, path, name string) string {
	value, _ := winreg.GetString(root, path, name)
	return value
}

func rootKey(name string) registry.Key {
	if name == "HKCU" {
		return registry.CURRENT_USER
	}
	return registry.LOCAL_MACHINE
}

func needAdmin(err error) bool {
	return errors.Is(err, windows.ERROR_ACCESS_DENIED)
}

// Uninstall 启动程序的官方卸载入口。MSI 卸载会用 /X 直接进入卸载流程。
// Uninstall 启动程序提供的卸载命令，不等待其退出。
func Uninstall(p Program) error {
	command := p.UninstallString
	if command == "" {
		command = p.QuietUninstallString
	}
	if command == "" {
		command = p.ModifyPath
	}
	if command == "" {
		return errors.New("该程序没有提供卸载命令")
	}
	command = normalizeMSI(command)
	if err := winapi.LaunchCommand(command); err != nil {
		return fmt.Errorf("无法启动卸载程序：%w", err)
	}
	return nil
}

// UninstallAndWait 启动卸载程序并等待其退出，便于调用方在卸载结束后刷新列表。
// 部分卸载器是“引导器”：主进程立刻退出、由它拉起的子进程继续卸载，
// 这种情况只等主进程，用户在子进程窗口完成后回到本工具手动刷新即可。
func UninstallAndWait(p Program) error {
	command := p.UninstallString
	if command == "" {
		command = p.QuietUninstallString
	}
	if command == "" {
		command = p.ModifyPath
	}
	if command == "" {
		return errors.New("该程序没有提供卸载命令")
	}
	command = normalizeMSI(command)
	if err := winapi.LaunchCommandWait(command); err != nil {
		return fmt.Errorf("无法启动卸载程序：%w", err)
	}
	return nil
}

func normalizeMSI(command string) string {
	exe, args := winapi.SplitCommand(command)
	base := strings.ToLower(exe)
	if strings.HasSuffix(base, `\msiexec.exe`) || base == "msiexec.exe" || base == "msiexec" {
		upper := strings.ToUpper(args)
		if strings.HasPrefix(strings.TrimSpace(upper), "/I{") {
			trimmed := strings.TrimSpace(args)
			args = "/X" + trimmed[2:]
			return `"` + exe + `" ` + args
		}
	}
	return command
}

// Repair 启动程序提供的修复或修改入口。
func Repair(p Program) error {
	if p.ModifyPath == "" {
		return errors.New("该程序没有提供修复或修改入口")
	}
	if err := winapi.LaunchCommand(p.ModifyPath); err != nil {
		return fmt.Errorf("无法启动修复程序：%w", err)
	}
	return nil
}

// Rename 修改程序的显示名称。
func Rename(p Program, newName string) error {
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return errors.New("显示名称不能为空")
	}
	if err := winreg.SetString(rootKey(p.RootName), p.Path, "DisplayName", newName); err != nil {
		if needAdmin(err) {
			return fmt.Errorf("修改所有用户的程序名称：%w", winapi.ErrNeedAdmin)
		}
		return fmt.Errorf("重命名失败：%w", err)
	}
	return nil
}

// DeleteRegistration 删除程序的卸载登记项，不会删除程序文件本身。
func DeleteRegistration(p Program) error {
	if err := winreg.DeleteTree(rootKey(p.RootName), p.Path); err != nil {
		if needAdmin(err) {
			return fmt.Errorf("删除所有用户的程序登记：%w", winapi.ErrNeedAdmin)
		}
		return fmt.Errorf("删除登记项失败：%w", err)
	}
	return nil
}
