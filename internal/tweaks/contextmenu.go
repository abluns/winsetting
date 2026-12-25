package tweaks

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows/registry"

	"com.aimole/winsetting/internal/winapi"
	"com.aimole/winsetting/internal/winreg"
)

const (
	userClasses    = `Software\Classes`
	machineClasses = `SOFTWARE\Classes`

	cmdKey   = userClasses + `\folder\shell\cmd`
	dllShell = userClasses + `\dllfile\shell`

	superAdminLabel = "获取超级管理员权限"
	runAsIcon       = `%SystemRoot%\System32\imageres.dll,-78`
	administrators  = "*S-1-5-32-544"
)

// superAdminTarget 描述一个需要添加“获取超级管理员权限”右键项的文件类型。
type superAdminTarget struct {
	key       string // 相对于 Software\Classes 的键名
	recursive bool   // 文件夹和磁盘需要递归取得所有权
}

var superAdminTargets = []superAdminTarget{
	{key: `*`, recursive: false},
	{key: `Directory`, recursive: true},
	{key: `Drive`, recursive: true},
	{key: `dllfile`, recursive: false},
}

func superAdminKey(t superAdminTarget) string {
	return userClasses + `\` + t.key + `\shell\runas`
}

func superAdminCommand(recursive bool) string {
	if recursive {
		return `cmd.exe /c takeown /f "%1" /r /d y && icacls "%1" /grant ` + administrators + `:F /t`
	}
	return `cmd.exe /c takeown /f "%1" && icacls "%1" /grant ` + administrators + `:F`
}

// CommandPromptEnabled 报告是否已添加“在此处打开命令提示符”右键项。
func CommandPromptEnabled() bool {
	return winreg.ValueExists(registry.CURRENT_USER, cmdKey, "") && winreg.Exists(registry.CURRENT_USER, cmdKey+`\command`)
}

// SetCommandPrompt 添加或移除文件夹上的命令行快速通道。
func SetCommandPrompt(enabled bool) error {
	if !enabled {
		if err := winreg.DeleteTree(registry.CURRENT_USER, cmdKey); err != nil {
			return fmt.Errorf("移除命令行快速通道失败：%w", err)
		}
		winapi.NotifyShellChanged()
		return nil
	}
	if err := winreg.SetString(registry.CURRENT_USER, cmdKey, "", "在此处打开命令提示符"); err != nil {
		return fmt.Errorf("写入命令行菜单失败：%w", err)
	}
	if err := winreg.SetString(registry.CURRENT_USER, cmdKey, "Icon", `%SystemRoot%\System32\cmd.exe,0`); err != nil {
		return fmt.Errorf("写入命令行菜单图标失败：%w", err)
	}
	command := `cmd.exe /k cd /d "%1"`
	if err := winreg.SetString(registry.CURRENT_USER, cmdKey+`\command`, "", command); err != nil {
		return fmt.Errorf("写入命令行菜单命令失败：%w", err)
	}
	winapi.NotifyShellChanged()
	return nil
}

// SuperAdminEnabled 报告“获取超级管理员权限”菜单是否已完整启用。
func SuperAdminEnabled() bool {
	for _, target := range superAdminTargets {
		if !winreg.ValueExists(registry.CURRENT_USER, superAdminKey(target)+`\command`, "") {
			return false
		}
	}
	return true
}

// SetSuperAdmin 添加或移除文件、文件夹、磁盘和 DLL 的“获取超级管理员权限”右键项。
func SetSuperAdmin(enabled bool) error {
	var errs []error
	for _, target := range superAdminTargets {
		key := superAdminKey(target)
		if !enabled {
			if err := winreg.DeleteTree(registry.CURRENT_USER, key); err != nil {
				errs = append(errs, fmt.Errorf("移除 %s 超级管理员菜单失败：%w", target.key, err))
			}
			continue
		}
		values := []struct {
			name  string
			value string
		}{
			{"", superAdminLabel},
			{"Icon", runAsIcon},
			{"HasLUAShield", ""},
			{"NoWorkingDirectory", ""},
		}
		for _, item := range values {
			if err := winreg.SetString(registry.CURRENT_USER, key, item.name, item.value); err != nil {
				errs = append(errs, fmt.Errorf("写入 %s 超级管理员菜单失败：%w", target.key, err))
				break
			}
		}
		command := superAdminCommand(target.recursive)
		if err := winreg.SetString(registry.CURRENT_USER, key+`\command`, "", command); err != nil {
			errs = append(errs, fmt.Errorf("写入 %s 超级管理员命令失败：%w", target.key, err))
		}
		if err := winreg.SetString(registry.CURRENT_USER, key+`\command`, "IsolatedCommand", command); err != nil {
			errs = append(errs, fmt.Errorf("写入 %s 超级管理员隔离命令失败：%w", target.key, err))
		}
	}
	winapi.NotifyShellChanged()
	return errors.Join(errs...)
}

// DllRegisterEnabled 报告 DLL 注册/反注册右键项是否已启用。
func DllRegisterEnabled() bool {
	return winreg.ValueExists(registry.CURRENT_USER, dllShell+`\register\command`, "") &&
		winreg.ValueExists(registry.CURRENT_USER, dllShell+`\Unregister\command`, "")
}

// SetDllRegister 添加或移除 DLL 文件的注册/反注册右键项。
func SetDllRegister(enabled bool) error {
	if !enabled {
		var errs []error
		for _, name := range []string{"register", "Unregister"} {
			if err := winreg.DeleteTree(registry.CURRENT_USER, dllShell+`\`+name); err != nil {
				errs = append(errs, fmt.Errorf("移除 DLL %s 菜单失败：%w", name, err))
			}
		}
		winapi.NotifyShellChanged()
		return errors.Join(errs...)
	}
	verbs := []struct {
		name  string
		label string
		cmd   string
	}{
		{name: "register", label: "注册 DLL 文件", cmd: `regsvr32.exe "%1"`},
		{name: "Unregister", label: "反注册 DLL 文件", cmd: `regsvr32.exe /u "%1"`},
	}
	var errs []error
	for _, verb := range verbs {
		key := dllShell + `\` + verb.name
		if err := winreg.SetString(registry.CURRENT_USER, key, "", verb.label); err != nil {
			errs = append(errs, fmt.Errorf("写入 DLL %s 菜单失败：%w", verb.name, err))
			continue
		}
		if err := winreg.SetString(registry.CURRENT_USER, key+`\command`, "", verb.cmd); err != nil {
			errs = append(errs, fmt.Errorf("写入 DLL %s 命令失败：%w", verb.name, err))
		}
	}
	winapi.NotifyShellChanged()
	return errors.Join(errs...)
}

// RepairContextMenu 修复桌面和文件夹空白处缺失的“新建”子菜单。
// 只写入当前用户注册表，无需管理员权限。
func RepairContextMenu() error {
	path := userClasses + `\Directory\Background\shellex\ContextMenuHandlers\new`
	if err := winreg.SetString(registry.CURRENT_USER, path, "", newMenuCLSID); err != nil {
		return fmt.Errorf("修复“新建”右键菜单失败：%w", err)
	}
	winapi.NotifyShellChanged()
	return nil
}
