package gui

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"com.aimole/winsetting/internal/startup"
)

var startupColumns = []ui.TableColumn{
	{Title: "已启用", Width: 72},
	{Title: "键值", Width: 150},
	{Title: "程序", Width: 200},
	{Title: "发行商", Width: 130},
	{Title: "用户", Width: 110},
	{Title: "文件", MinWidth: 220},
}

func (a *App) startupPanel() {
	ui.Column().Style(tablePageStyle).Children(func() {
		ui.Tabs(a.startupTab, "Windows", "计划任务", "右键菜单", "Windows 服务")
		ui.Row().Style(toolbarStyle).Children(func() {
			ui.SearchField(a.startupQuery).
				Placeholder("搜索键值、程序、发行商或文件").
				Label("搜索启动项").
				Style(s.Of(s.Width(250), s.NoShrink(true)))
			ui.Show(func() bool { return a.startupTab.Get() == 1 }, func() {
				ui.Switch(a.hideBuiltinTasks, "隐藏系统自带任务").
					Tooltip("计划任务页隐藏 Windows 自带任务和以 SYSTEM 等系统账户运行的任务；关闭后显示全部（高级模式）").
					Disabled(func() bool { return a.busy.Get() }).
					OnChange(func() { a.reloadStartupCurrent() })
			})
			ui.Show(func() bool { return a.startupTab.Get() == 3 }, func() {
				ui.Switch(a.hideBuiltinSvcs, "隐藏系统自带服务").
					Tooltip("服务页隐藏 Windows 目录下以 LocalSystem 等系统账户运行的系统服务；关闭后显示全部（高级模式）").
					Disabled(func() bool { return a.busy.Get() }).
					OnChange(func() { a.reloadStartupCurrent() })
			})
			ui.Button("启用").
				Label("启用所选启动项").
				Disabled(func() bool { return a.busy.Get() || !a.canEnableStartup() }).
				OnClick(func() { a.setStartupEnabled(true) })
			ui.Button("禁用").
				Label("禁用所选启动项").
				Disabled(func() bool { return a.busy.Get() || !a.canDisableStartup() }).
				OnClick(func() { a.setStartupEnabled(false) })
			ui.Button("删除").
				Label("删除所选启动项").
				Disabled(func() bool { return a.busy.Get() || !a.hasStartupSelection() }).
				OnClick(a.askDeleteStartupSelected)
			ui.Button("刷新").
				Label("刷新当前页启动项").
				Disabled(func() bool { return a.busy.Get() }).
				OnClick(a.reloadStartupCurrent)
			ui.Text(func() string {
				return fmt.Sprintf("共 %d 项", len(a.filteredStartupItems()))
			}).Style(tableNoteStyle)
			ui.Show(func() bool { return a.busy.Get() }, func() {
				ui.Spinner().Style(s.Of(s.Width(14), s.Height(14), s.NoShrink(true))).Label("正在处理")
			})
		})
		ui.Column().Style(tableWrapStyle).Children(func() {
			ui.Table(func() []startup.Item { return a.filteredStartupItems() },
				func(item startup.Item) string { return item.ID },
				startupColumns,
				func(item startup.Item, col int) {
					switch col {
					case 0:
						if item.Enabled {
							ui.Text("已启用").Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.Success), s.NoWrap(true)))
						} else {
							ui.Text("已禁用").Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoWrap(true)))
						}
					case 1:
						ui.Text(orDash(item.Key)).Style(tableCellTextStyle).Tooltip(item.Key)
					case 2:
						ui.Text(orDash(item.Name)).Style(tableCellTextStyle).Tooltip(item.Name)
					case 3:
						ui.Text(orDash(item.Publisher)).Style(tableCellTextStyle).Tooltip(item.Publisher)
					case 4:
						ui.Text(orDash(item.User)).Style(tableCellTextStyle).Tooltip(item.User)
					case 5:
						ui.Text(orDash(item.File)).Style(tableCellTextStyle).Tooltip(item.File + "\n" + item.Detail)
					}
				}).
				Select(a.startupSel).
				Sort(a.startupOrder).
				RowLabel(func(item startup.Item) string { return item.Key }).
				Style(s.Of(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)))
		})
		ui.Text("提示：禁用启动项不会删除程序；计划任务和 Windows 服务通常需要管理员权限，删除操作不可恢复。").
			Style(hintStyle)
	})
}

func (a *App) startupKindForTab(tab int) string {
	switch tab {
	case 1:
		return startup.KindTask
	case 2:
		return startup.KindMenu
	case 3:
		return startup.KindService
	}
	return startup.KindRun
}

func (a *App) currentStartupItems() []startup.Item {
	switch a.startupTab.Get() {
	case 1:
		return a.taskItems.Get()
	case 2:
		return a.menuItems.Get()
	case 3:
		return a.serviceItems.Get()
	}
	return a.windowsItems.Get()
}

func (a *App) listStartupKind(kind string) []startup.Item {
	switch kind {
	case startup.KindTask:
		return startup.ListTasks()
	case startup.KindMenu:
		return startup.ListContextMenus()
	case startup.KindService:
		return startup.ListServices()
	}
	return startup.ListWindows()
}

func (a *App) applyStartupList(kind string, list []startup.Item) {
	switch kind {
	case startup.KindTask:
		a.taskItems.Set(list)
	case startup.KindMenu:
		a.menuItems.Set(list)
	case startup.KindService:
		a.serviceItems.Set(list)
	default:
		a.windowsItems.Set(list)
	}
}

func (a *App) filteredStartupItems() []startup.Item {
	list := a.currentStartupItems()
	// 计划任务页默认隐藏 Windows 自带的 Microsoft 任务，服务页默认隐藏
	// Windows 自带服务，均可用工具栏开关切换显示全部；
	// 右键菜单页按 CCleaner 口径只列第三方项，无需开关。
	hideBuiltin := false
	switch a.startupTab.Get() {
	case 1:
		hideBuiltin = a.hideBuiltinTasks.Get()
	case 3:
		hideBuiltin = a.hideBuiltinSvcs.Get()
	}
	if hideBuiltin {
		filtered := make([]startup.Item, 0, len(list))
		for _, item := range list {
			if !item.Builtin {
				filtered = append(filtered, item)
			}
		}
		list = filtered
	}
	order := a.startupOrder.Get()
	query := strings.ToLower(strings.TrimSpace(a.startupQuery.Get()))
	if query != "" {
		filtered := make([]startup.Item, 0, len(list))
		for _, item := range list {
			haystack := strings.ToLower(strings.Join([]string{item.Key, item.Name, item.Publisher, item.User, item.File, item.Detail}, " "))
			if strings.Contains(haystack, query) {
				filtered = append(filtered, item)
			}
		}
		list = filtered
	}
	return applyOrder(list, order, func(item startup.Item, column string) any {
		switch column {
		case "已启用":
			return item.Enabled
		case "程序":
			return item.Name
		case "发行商":
			return item.Publisher
		case "用户":
			return item.User
		case "文件":
			return item.File
		}
		return item.Key
	})
}

func (a *App) selectedStartupItem() (startup.Item, bool) {
	id := a.startupSel.Get()
	if id == "" {
		return startup.Item{}, false
	}
	for _, item := range a.filteredStartupItems() {
		if item.ID == id {
			return item, true
		}
	}
	return startup.Item{}, false
}

func (a *App) hasStartupSelection() bool {
	_, ok := a.selectedStartupItem()
	return ok
}

func (a *App) canEnableStartup() bool {
	item, ok := a.selectedStartupItem()
	return ok && !item.Enabled
}

func (a *App) canDisableStartup() bool {
	item, ok := a.selectedStartupItem()
	return ok && item.Enabled
}

func (a *App) setStartupEnabled(enabled bool) {
	if a.busy.Peek() {
		return
	}
	item, ok := a.selectedStartupItem()
	if !ok {
		a.toast("未选择启动项", "请先在列表中选择一个启动项", true)
		return
	}
	doing, done := "正在禁用启动项…", "已禁用「"+item.Key+"」"
	if enabled {
		doing, done = "正在启用启动项…", "已启用「"+item.Key+"」"
	}
	kind := item.Kind
	var refreshed []startup.Item
	loaded := false
	a.runAfter(doing, func() {
		if loaded {
			a.applyStartupList(kind, refreshed)
		}
	}, func() (string, error) {
		if err := startup.SetEnabled(item, enabled); err != nil {
			return "", err
		}
		refreshed = a.listStartupKind(kind)
		loaded = true
		return done, nil
	})
}

func (a *App) askDeleteStartupSelected() {
	item, ok := a.selectedStartupItem()
	if !ok {
		a.toast("未选择启动项", "请先在列表中选择要删除的启动项", true)
		return
	}
	a.ask("删除「"+item.Key+"」？", "该启动项将从系统中删除，操作不可撤销；删除计划任务、右键菜单或服务可能需要管理员权限。", func() {
		kind := item.Kind
		var refreshed []startup.Item
		loaded := false
		a.runAfter("正在删除启动项…", func() {
			if loaded {
				a.applyStartupList(kind, refreshed)
				a.startupSel.Set("")
			}
		}, func() (string, error) {
			if err := startup.Delete(item); err != nil {
				return "", err
			}
			refreshed = a.listStartupKind(kind)
			loaded = true
			return "已删除「" + item.Key + "」", nil
		})
	})
}

func (a *App) reloadStartupCurrent() {
	if a.busy.Peek() {
		return
	}
	kind := a.startupKindForTab(a.startupTab.Peek())
	var refreshed []startup.Item
	a.runAfter("正在刷新启动项列表…", func() {
		a.applyStartupList(kind, refreshed)
	}, func() (string, error) {
		refreshed = a.listStartupKind(kind)
		return fmt.Sprintf("已读取 %d 个启动项", len(refreshed)), nil
	})
}
