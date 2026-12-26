package gui

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"com.aimole/winsetting/internal/uninstall"
	"com.aimole/winsetting/internal/update"
)

var programColumns = []ui.TableColumn{
	{Title: "可删除程序", Sortable: true, MinWidth: 190},
	{Title: "发行商", Sortable: true, Width: 170},
	{Title: "安装日期", Sortable: true, Width: 92},
	{Title: "大小", Sortable: true, Width: 86, Align: s.End},
	{Title: "版本", Sortable: true, Width: 100},
}

func (a *App) uninstallPanel() {
	ui.Column().Style(tablePageStyle).Children(func() {
		ui.Row().Style(toolbarStyle).Children(func() {
			ui.SearchField(a.programQuery).
				Placeholder("搜索程序名称、发行商或版本").
				Label("搜索已安装程序").
				Style(s.Of(s.Width(280), s.NoShrink(true)))
			ui.Button("卸载").
				Label("卸载所选程序").
				Disabled(func() bool { return a.busy.Get() || !a.hasProgramSelection() }).
				OnClick(a.askUninstallSelected)
			ui.Button("修复").
				Label("修复所选程序").
				Disabled(func() bool { return a.busy.Get() || !a.hasProgramSelection() }).
				OnClick(a.repairSelectedProgram)
			ui.Button("重命名").
				Label("重命名所选程序").
				Disabled(func() bool { return a.busy.Get() || !a.hasProgramSelection() }).
				OnClick(a.openRenameSelected)
			ui.Button("删除").
				Label("删除所选程序的卸载登记").
				Disabled(func() bool { return a.busy.Get() || !a.hasProgramSelection() }).
				OnClick(a.askDeleteProgramSelected)
			ui.Text(func() string {
				return fmt.Sprintf("共 %d 个程序", len(a.filteredPrograms()))
			}).Style(tableNoteStyle)
			ui.Button("刷新").
				Label("刷新程序列表").
				Disabled(func() bool { return a.busy.Get() }).
				OnClick(a.reloadPrograms)
		})
		ui.Column().Style(tableWrapStyle).Children(func() {
			ui.Table(func() []uninstall.Program { return a.filteredPrograms() },
				func(p uninstall.Program) string { return p.ID },
				programColumns,
				func(p uninstall.Program, col int) {
					switch col {
					case 0:
						ui.Text(p.Name).Style(tableCellTextStyle)
					case 1:
						ui.Text(orDash(p.Publisher)).Style(tableCellTextStyle)
					case 2:
						ui.Text(orDash(p.InstallDate)).Style(tableCellTextStyle)
					case 3:
						ui.Text(update.FormatBytes(int64(p.SizeBytes))).Style(tableCellTextStyle)
					case 4:
						ui.Text(orDash(p.Version)).Style(tableCellTextStyle)
					}
				}).
				Select(a.programSel).
				Sort(a.programOrder).
				RowLabel(func(p uninstall.Program) string { return p.Name }).
				Style(s.Of(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)))
		})
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10), s.Width(s.Fill))).Children(func() {
			ui.Text("提示：卸载和修复会启动程序自带的卸载或修复程序；删除只移除卸载登记，不会删除程序文件。").Style(hintStyle)
			ui.Show(func() bool { return a.busy.Get() }, func() {
				ui.Spinner().Style(s.Of(s.Width(14), s.Height(14), s.NoShrink(true))).Label("正在处理")
			})
		})
	})
}

func (a *App) filteredPrograms() []uninstall.Program {
	list := a.programs.Get()
	order := a.programOrder.Get()
	query := strings.ToLower(strings.TrimSpace(a.programQuery.Get()))
	if query != "" {
		filtered := make([]uninstall.Program, 0, len(list))
		for _, p := range list {
			haystack := strings.ToLower(strings.Join([]string{p.Name, p.Publisher, p.Version, p.InstallDate}, " "))
			if strings.Contains(haystack, query) {
				filtered = append(filtered, p)
			}
		}
		list = filtered
	}
	return applyOrder(list, order, func(p uninstall.Program, column string) any {
		switch column {
		case "发行商":
			return p.Publisher
		case "安装日期":
			return p.InstallDate
		case "大小":
			return p.SizeBytes
		case "版本":
			return p.Version
		}
		return p.Name
	})
}

func (a *App) selectedProgram() (uninstall.Program, bool) {
	id := a.programSel.Get()
	if id == "" {
		return uninstall.Program{}, false
	}
	for _, p := range a.filteredPrograms() {
		if p.ID == id {
			return p, true
		}
	}
	return uninstall.Program{}, false
}

func (a *App) hasProgramSelection() bool {
	_, ok := a.selectedProgram()
	return ok
}

func (a *App) reloadPrograms() {
	var list []uninstall.Program
	a.runAfter("正在读取已安装程序…", func() {
		a.programs.Set(list)
		if _, ok := a.findProgram(a.programSel.Peek(), list); !ok {
			a.programSel.Set("")
		}
	}, func() (string, error) {
		list = uninstall.List()
		return fmt.Sprintf("已读取 %d 个已安装程序", len(list)), nil
	})
}

func (a *App) findProgram(id string, list []uninstall.Program) (uninstall.Program, bool) {
	for _, p := range list {
		if p.ID == id {
			return p, true
		}
	}
	return uninstall.Program{}, false
}

func (a *App) askUninstallSelected() {
	p, ok := a.selectedProgram()
	if !ok {
		a.toast("未选择程序", "请先在列表中选择要卸载的程序", true)
		return
	}
	a.ask("卸载「"+p.Name+"」？", "将启动该程序自带的卸载程序；完成后程序列表会自动刷新。", func() {
		// 卸载是外部进程：等它退出后重新枚举登记，列表即为卸载后的最新状态；
		// 引导型卸载器立即返回主进程时只等主进程，异常残留用刷新按钮兜底。
		var list []uninstall.Program
		loaded := false
		a.runAfter("正在卸载「"+p.Name+"」…", func() {
			if loaded {
				a.programs.Set(list)
				if _, ok := a.findProgram(a.programSel.Peek(), list); !ok {
					a.programSel.Set("")
				}
			}
		}, func() (string, error) {
			if err := uninstall.UninstallAndWait(p); err != nil {
				return "", err
			}
			list = uninstall.List()
			loaded = true
			return "已卸载「" + p.Name + "」，列表已刷新", nil
		})
	})
}

func (a *App) repairSelectedProgram() {
	p, ok := a.selectedProgram()
	if !ok {
		a.toast("未选择程序", "请先在列表中选择要修复的程序", true)
		return
	}
	a.run("正在启动修复程序…", func() (string, error) {
		if err := uninstall.Repair(p); err != nil {
			return "", err
		}
		return "已启动「" + p.Name + "」的修复程序", nil
	})
}

func (a *App) openRenameSelected() {
	p, ok := a.selectedProgram()
	if !ok {
		a.toast("未选择程序", "请先在列表中选择要重命名的程序", true)
		return
	}
	a.renameTarget = p
	a.renameName.Set(p.Name)
	a.renameOpen.Set(true)
}

func (a *App) saveRename() {
	if a.busy.Peek() {
		return
	}
	p := a.renameTarget
	if p.ID == "" {
		a.renameOpen.Set(false)
		return
	}
	name := strings.TrimSpace(a.renameName.Peek())
	if name == "" {
		a.toast("名称不能为空", "请输入程序的显示名称", true)
		return
	}
	a.renameOpen.Set(false)
	var list []uninstall.Program
	loaded := false
	a.runAfter("正在重命名程序…", func() {
		if loaded {
			a.programs.Set(list)
			a.programSel.Set(p.ID)
		}
	}, func() (string, error) {
		if err := uninstall.Rename(p, name); err != nil {
			return "", err
		}
		list = uninstall.List()
		loaded = true
		return "已将程序重命名为「" + name + "」", nil
	})
}

func (a *App) askDeleteProgramSelected() {
	p, ok := a.selectedProgram()
	if !ok {
		a.toast("未选择程序", "请先在列表中选择要删除登记的程序", true)
		return
	}
	a.ask("删除「"+p.Name+"」的卸载登记？", "此操作只删除控制面板中的卸载登记信息，不会删除程序文件；操作不可撤销。", func() {
		var list []uninstall.Program
		loaded := false
		a.runAfter("正在删除程序登记…", func() {
			if loaded {
				a.programs.Set(list)
				a.programSel.Set("")
			}
		}, func() (string, error) {
			if err := uninstall.DeleteRegistration(p); err != nil {
				return "", err
			}
			list = uninstall.List()
			loaded = true
			return "已删除「" + p.Name + "」的卸载登记", nil
		})
	})
}
