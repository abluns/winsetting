package gui

import (
	"github.com/egoist/mygo/ui"
)

func (a *App) systemPanel() {
	ui.ScrollView().Style(panelScrollStyle).Children(func() {
		ui.Column().Style(panelBodyStyle).Children(func() {
			card("右键菜单", "菜单写入当前用户注册表（HKCU），只对当前账户生效，切换后立即刷新。", func() {
				actionRow("命令行快速通道", "在文件夹上右键，直接在当前目录打开命令提示符。", func() {
					a.toggleSwitch(a.cmd, "命令行快速通道", func() { a.changeCmd(a.cmd.Peek()) })
				})
				ui.Divider()
				actionRow("获取超级管理员权限", "为文件、文件夹、磁盘和 DLL 添加“获取超级管理员权限”右键项。", func() {
					a.toggleSwitch(a.sa, "获取超级管理员权限", func() { a.changeSuperAdmin(a.sa.Peek()) })
				})
				ui.Divider()
				actionRow("DLL 注册 / 反注册", "为 DLL 文件添加 regsvr32 注册与反注册右键菜单。", func() {
					a.toggleSwitch(a.dll, "DLL 注册/反注册", func() { a.changeDll(a.dll.Peek()) })
				})
				ui.Divider()
				actionRow("修复“新建”右键菜单", "恢复桌面和文件夹空白处被破坏的“新建”子菜单项。", func() {
					ui.Button("修复").Disabled(func() bool { return a.busy.Get() }).OnClick(a.repairMenu)
				})
			})
			card("资源管理器与图标", "这些操作会短暂重启资源管理器，正在打开的文件窗口会随之关闭后自动恢复。", func() {
				actionRow("去除快捷方式箭头", "隐藏快捷方式图标左下角的箭头；切换时会自动重建图标缓存。", func() {
					a.toggleSwitch(a.noArrow, "去除快捷方式箭头", func() { a.changeArrow(a.noArrow.Peek()) })
				})
				ui.Divider()
				actionRow("重建图标缓存", "重启资源管理器并清理 iconcache、thumbcache 缓存文件。", func() {
					ui.Button("重建").Disabled(func() bool { return a.busy.Get() }).OnClick(a.rebuildCache)
				})
				ui.Divider()
				actionRow("重启资源管理器", "不删除缓存，仅重启 explorer.exe 使右键菜单或图标改动生效。", func() {
					ui.Button("重启").Disabled(func() bool { return a.busy.Get() }).OnClick(a.restartExplorer)
				})
			})
			ui.Text("系统级操作需要管理员权限；请右键程序选择「以管理员身份运行」。").Style(hintStyle)
		})
	})
}
