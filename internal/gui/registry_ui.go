package gui

import (
	"errors"
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"com.aimole/winsetting/internal/regclean"
)

var registryColumns = []ui.TableColumn{
	{Title: "类别", Sortable: true, Width: 150},
	{Title: "问题", Sortable: true, MinWidth: 220},
	{Title: "注册表位置", Sortable: true, Width: 320},
}

func (a *App) registryPanel() {
	ui.Column().Style(tablePageStyle).Children(func() {
		card("注册表清理", "选择需要检查的类别，只扫描并清理可以明确判定为无效的注册表引用。", func() {
			ui.Column().Style(s.Of(s.Gap(7), s.Width(s.Fill))).Children(func() {
				cats := regclean.Categories()
				for i := 0; i < len(cats); i += 2 {
					row := cats[i:min(i+2, len(cats))]
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(18), s.Width(s.Fill))).Children(func() {
						for _, cat := range row {
							category := cat
							ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() {
								ui.Checkbox(a.regChecks[category.ID], category.Label).
									Disabled(func() bool { return a.busy.Get() })
							})
						}
						if len(row) == 1 {
							ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0)))
						}
					})
				}
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10), s.Width(s.Fill))).Children(func() {
					selectAllCheckbox(a.allRegistryChecksSelected, a.setAllRegistryChecks, "全选", "全选扫描类别", func() bool { return a.busy.Get() })
					ui.PrimaryButton("开始扫描").
						Label("扫描选中的注册表类别").
						Disabled(func() bool { return a.busy.Get() }).
						OnClick(a.scanRegistry)
					ui.Text(func() string {
						return fmt.Sprintf("已选 %d 个类别", a.selectedRegistryCategoriesCount())
					}).Style(tableNoteStyle)
					ui.Show(func() bool { return a.busy.Get() }, func() {
						ui.Spinner().Style(s.Of(s.Width(14), s.Height(14), s.NoShrink(true))).Label("正在扫描")
					})
				})
			})
		})
		ui.Row().Style(toolbarStyle).Children(func() {
			selectAllCheckbox(a.allFindingsSelected, a.setAllFindings, "全选", "全选扫描结果", func() bool {
				return a.busy.Get() || len(a.regFindings.Get()) == 0
			})
			ui.Button("修复所选").
				Label("删除所选无效注册表项").
				Disabled(func() bool { return a.busy.Get() || a.regSelected.Len() == 0 }).
				OnClick(a.askFixRegistrySelected)
			ui.Text(func() string {
				if !a.regScanned.Get() {
					return "尚未扫描"
				}
				return fmt.Sprintf("发现 %d 项无效引用，已选 %d 项", len(a.regFindings.Get()), a.regSelected.Len())
			}).Style(tableNoteStyle)
		})
		ui.Column().Style(tableWrapStyle).Children(func() {
			ui.Table(func() []regclean.Finding { return a.orderedFindings() },
				func(f regclean.Finding) string { return f.ID },
				registryColumns,
				func(f regclean.Finding, col int) {
					switch col {
					case 0:
						ui.Text(f.CategoryLabel).Style(tableCellTextStyle)
					case 1:
						ui.Text(f.Description).Style(tableCellTextStyle)
					case 2:
						ui.Text(f.Location).Style(tableCellTextStyle)
					}
				}).
				SelectMany(a.regSelected).
				Sort(a.registryOrder).
				RowLabel(func(f regclean.Finding) string { return f.CategoryLabel + "：" + f.Description }).
				Style(s.Of(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)))
		})
		ui.Text("提示：修复会删除选中的注册表值或项，删除后不可恢复；涉及系统级项目时需要管理员权限。建议只勾选你确认不再使用的软件残留。").
			Style(hintStyle)
	})
}

func (a *App) orderedFindings() []regclean.Finding {
	return applyOrder(a.regFindings.Get(), a.registryOrder.Get(), func(f regclean.Finding, column string) any {
		switch column {
		case "问题":
			return f.Description
		case "注册表位置":
			return f.Location
		}
		return f.CategoryLabel
	})
}

// allRegistryChecksSelected 报告是否全部扫描类别都被勾选。
// 用 Get 读取子项信号以建立响应依赖，子项变化时全选框才会跟随刷新。
func (a *App) allRegistryChecksSelected() bool {
	cats := regclean.Categories()
	if len(cats) == 0 {
		return false
	}
	for _, cat := range cats {
		if sig := a.regChecks[cat.ID]; sig == nil || !sig.Get() {
			return false
		}
	}
	return true
}

// allFindingsSelected 报告扫描结果是否已全部选中。
// 读取 regSelected.Len() 会跟随整个选择集合，行选择变化时会自动刷新。
func (a *App) allFindingsSelected() bool {
	findings := a.regFindings.Peek()
	return len(findings) > 0 && a.regSelected.Len() == len(findings)
}

// setAllFindings 全选或清空当前扫描结果。
func (a *App) setAllFindings(checked bool) {
	if checked {
		a.selectAllRegistryFindings()
		return
	}
	a.regSelected.Clear()
}

func (a *App) selectAllRegistryFindings() {
	findings := a.regFindings.Peek()
	ids := make([]string, 0, len(findings))
	for _, f := range findings {
		ids = append(ids, f.ID)
	}
	a.regSelected.Replace(ids...)
}

func (a *App) setAllRegistryChecks(checked bool) {
	for _, sig := range a.regChecks {
		sig.Set(checked)
	}
}

func (a *App) selectedRegistryCategories() []string {
	var ids []string
	for _, cat := range regclean.Categories() {
		if sig := a.regChecks[cat.ID]; sig != nil && sig.Peek() {
			ids = append(ids, cat.ID)
		}
	}
	return ids
}

func (a *App) selectedRegistryCategoriesCount() int {
	count := 0
	for _, cat := range regclean.Categories() {
		if sig := a.regChecks[cat.ID]; sig != nil && sig.Get() {
			count++
		}
	}
	return count
}

func (a *App) scanRegistry() {
	if a.busy.Peek() {
		return
	}
	ids := a.selectedRegistryCategories()
	if len(ids) == 0 {
		a.toast("未选择扫描类别", "请先勾选要检查的注册表类别", true)
		return
	}
	var findings []regclean.Finding
	a.runAfter("正在扫描注册表…", func() {
		a.regFindings.Set(findings)
		a.regSelected.Clear()
		a.regScanned.Set(true)
	}, func() (string, error) {
		findings = regclean.Scan(ids)
		if len(findings) == 0 {
			return "扫描完成，未发现无效的注册表引用", nil
		}
		return fmt.Sprintf("扫描完成，发现 %d 项无效的注册表引用", len(findings)), nil
	})
}

func (a *App) askFixRegistrySelected() {
	ids := a.regSelected.PeekKeys()
	if len(ids) == 0 {
		a.toast("未选择扫描结果", "请先在结果列表中选中要修复的项目", true)
		return
	}
	all := a.regFindings.Peek()
	wanted := make(map[string]bool, len(ids))
	for _, id := range ids {
		wanted[id] = true
	}
	var targets []regclean.Finding
	for _, f := range all {
		if wanted[f.ID] {
			targets = append(targets, f)
		}
	}
	if len(targets) == 0 {
		a.toast("未选择扫描结果", "请先在结果列表中选中要修复的项目", true)
		return
	}
	a.ask(fmt.Sprintf("修复所选的 %d 项？", len(targets)), "将删除这些无效的注册表项，操作不可撤销；系统级项目可能需要管理员权限。", func() {
		a.fixRegistryFindings(all, targets)
	})
}

func (a *App) fixRegistryFindings(all, targets []regclean.Finding) {
	targetSet := make(map[string]bool, len(targets))
	for _, f := range targets {
		targetSet[f.ID] = true
	}
	fixed, failed := 0, 0
	var firstErr error
	var remaining []regclean.Finding
	a.runAfter("正在修复注册表项…", func() {
		a.regFindings.Set(remaining)
		a.regSelected.Clear()
		a.regScanned.Set(true)
	}, func() (string, error) {
		for _, f := range all {
			if !targetSet[f.ID] {
				remaining = append(remaining, f)
				continue
			}
			if err := regclean.Fix(f); err != nil {
				failed++
				if firstErr == nil {
					firstErr = err
				}
				remaining = append(remaining, f)
				continue
			}
			fixed++
		}
		if fixed == 0 && failed > 0 {
			return "", firstErr
		}
		if failed > 0 {
			return fmt.Sprintf("已修复 %d 项，%d 项未删除", fixed, failed), firstErr
		}
		if fixed == 0 {
			return "", errors.New("没有可修复的项目")
		}
		return fmt.Sprintf("已修复 %d 项注册表项", fixed), nil
	})
}
