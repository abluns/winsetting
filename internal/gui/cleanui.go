package gui

import (
	"fmt"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"com.aimole/winsetting/internal/tweaks"
	"com.aimole/winsetting/internal/update"
)

var cleanResultColumns = []ui.TableColumn{
	{Title: "清理项", Sortable: true, MinWidth: 180},
	{Title: "项目数", Sortable: true, Width: 90, Align: s.End},
	{Title: "大小", Sortable: true, Width: 110, Align: s.End},
	{Title: "说明", MinWidth: 220},
}

func (a *App) cleanPanel() {
	ui.ScrollView().Style(panelScrollStyle).Children(func() {
		ui.Column().Style(panelBodyStyle).Children(func() {
			card("自定义清理", "勾选需要清理的子项后先扫描，确认扫描结果再执行清理；每一项的结果都会汇总到下方表格。", func() {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12), s.Width(s.Fill))).Children(func() {
					ui.Text(func() string { return a.cleanupSelectionSummary() }).
						Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MinWidth(0), s.SingleLine(true)))
					selectAllCheckbox(a.allCleanSelected, a.setAllCleanChecks, "全选", "全选清理项", func() bool { return a.busy.Get() })
					ui.Button("扫描").
						Label("扫描所选清理项的预计可清理内容").
						Disabled(func() bool { return a.busy.Get() }).
						OnClick(a.scanClean)
					ui.PrimaryButton("开始清理").
						Label("清理扫描结果中的内容").
						Disabled(func() bool { return a.busy.Get() || a.cleanStage.Get() != "scanned" }).
						OnClick(a.cleanSelected)
				})
				ui.Show(func() bool { return a.busy.Get() }, func() {
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
						ui.Spinner().Style(s.Of(s.Width(14), s.Height(14))).Label("正在处理")
						ui.Text("正在扫描或清理所选项目，请稍候…").Style(cardDescStyle)
					})
				})
				ui.Show(func() bool { return len(a.cleanRows.Get()) > 0 }, func() {
					ui.Column().Style(s.Of(s.Gap(8), s.Width(s.Fill))).Children(func() {
						ui.Text(func() string { return a.cleanSummary() }).Style(resultTitleStyle)
						ui.Column().Style(s.Of(s.Height(220), s.Width(s.Fill), s.Background(s.Palette.Background),
							s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(10))).Children(func() {
							ui.Table(func() []tweaks.CleanRow { return a.cleanRows.Get() },
								func(r tweaks.CleanRow) string { return r.ID },
								cleanResultColumns,
								func(r tweaks.CleanRow, col int) {
									switch col {
									case 0:
										ui.Text(r.Name).Style(tableCellTextStyle)
									case 1:
										if r.Count > 0 {
											ui.Text(fmt.Sprintf("%d", r.Count)).Style(tableCellTextStyle)
										} else {
											ui.Text("-").Style(tableCellTextStyle)
										}
									case 2:
										if r.Bytes > 0 {
											ui.Text(update.FormatBytes(r.Bytes)).Style(tableCellTextStyle)
										} else {
											ui.Text("-").Style(tableCellTextStyle)
										}
									case 3:
										ui.Text(a.cleanRowNote(r)).Style(tableCellTextStyle)
									}
								}).Style(s.Of(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)))
						})
					})
				})
				ui.Divider()
				a.cleanTabGroups()
			})
			ui.Text("提示：部分系统目录、事件日志和 Windows 更新缓存需要管理员权限；被占用或权限不足的项目会跳过并计入结果。").
				Style(hintStyle)
		})
	})
}

func (a *App) cleanTabGroups() {
	first := true
	for _, group := range tweaks.CleanGroups() {
		if !first {
			ui.Divider()
		}
		first = false
		a.cleanGroupView(group)
	}
}

func (a *App) cleanGroupView(group tweaks.CleanGroup) {
	ui.Column().Style(s.Of(s.Gap(6), s.Width(s.Fill))).Children(func() {
		ui.Text(group.Title).Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold)))
		options := group.Options
		for i := 0; i < len(options); i += 2 {
			row := options[i:min(i+2, len(options))]
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(14), s.Width(s.Fill))).Children(func() {
				for _, opt := range row {
					option := opt
					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
						ui.Checkbox(a.cleanChecks[option.ID], option.Label).
							Disabled(func() bool { return a.busy.Get() }).
							Tooltip(option.Desc)
						if option.Desc != "" {
							ui.Text(option.Desc).
								Style(s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))).
								Tooltip(option.Desc)
						}
					})
				}
				if len(row) == 1 {
					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0)))
				}
			})
		}
	})
}

// allCleanSelected 报告是否全部清理项都被勾选。
// 用 Get 读取子项信号以建立响应依赖，子项变化时全选框才会跟随刷新。
func (a *App) allCleanSelected() bool {
	total, selected := 0, 0
	for _, sig := range a.cleanChecks {
		total++
		if sig.Get() {
			selected++
		}
	}
	return total > 0 && total == selected
}

func (a *App) setAllCleanChecks(checked bool) {
	for _, sig := range a.cleanChecks {
		sig.Set(checked)
	}
}

func (a *App) cleanupSelectionSummary() string {
	total, selected := 0, 0
	for _, group := range tweaks.CleanGroups() {
		for _, opt := range group.Options {
			sig := a.cleanChecks[opt.ID]
			if sig == nil {
				continue
			}
			total++
			if sig.Get() {
				selected++
			}
		}
	}
	return fmt.Sprintf("已选 %d / %d 项", selected, total)
}

func (a *App) selectedCleanIDs() []string {
	ids := make([]string, 0, len(a.cleanChecks))
	for _, group := range tweaks.CleanGroups() {
		for _, opt := range group.Options {
			sig := a.cleanChecks[opt.ID]
			if sig != nil && sig.Peek() {
				ids = append(ids, opt.ID)
			}
		}
	}
	return ids
}

// invalidateCleanScan 在勾选变化后清除扫描/清理结果，避免用过期结果执行清理。
func (a *App) invalidateCleanScan() {
	if a.cleanStage.Peek() != "" {
		a.cleanStage.Set("")
		a.scannedIDs = nil
		a.cleanRows.Set(nil)
	}
}

func (a *App) cleanSummary() string {
	rows := a.cleanRows.Get()
	var count int
	var bytes int64
	var failed int
	for _, row := range rows {
		count += row.Count
		bytes += row.Bytes
		failed += row.Failed
	}
	switch a.cleanStage.Get() {
	case "scanned":
		return fmt.Sprintf("扫描结果：预计可清理 %d 项，约 %s；确认后点击「开始清理」", count, update.FormatBytes(bytes))
	case "cleaned":
		summary := fmt.Sprintf("清理结果：已删除 %d 项，释放 %s", count, update.FormatBytes(bytes))
		if failed > 0 {
			summary += fmt.Sprintf("，跳过 %d 项", failed)
		}
		return summary
	}
	return ""
}

func (a *App) cleanRowNote(row tweaks.CleanRow) string {
	if a.cleanStage.Get() == "cleaned" && row.Failed > 0 {
		if row.Note != "" {
			return fmt.Sprintf("跳过 %d 项；%s", row.Failed, row.Note)
		}
		return fmt.Sprintf("跳过 %d 项", row.Failed)
	}
	return row.Note
}

// scanClean 只读扫描勾选的清理项，展示预计可清理的数量与大小。
func (a *App) scanClean() {
	if a.busy.Peek() {
		return
	}
	ids := a.selectedCleanIDs()
	if len(ids) == 0 {
		a.toast("未选择清理项", "请先勾选需要扫描的子项", true)
		return
	}
	a.busy.Set(true)
	a.status.Set("正在扫描所选项目…")
	go func() {
		started := time.Now()
		rows := tweaks.ScanCleanSelected(ids)
		summary := fmt.Sprintf("扫描完成：预计可清理 %d 项，约 %s", cleanRowsCount(rows), update.FormatBytes(cleanRowsBytes(rows)))
		a.logf("自定义清理扫描：%s，耗时 %v", summary, time.Since(started).Round(time.Millisecond))
		a.update(func() {
			a.busy.Set(false)
			a.scannedIDs = ids
			a.cleanRows.Set(rows)
			a.cleanStage.Set("scanned")
			a.status.Set(summary)
		})
	}()
}

// cleanSelected 按扫描结果执行选中的清理项，并以表格展示实际结果。
func (a *App) cleanSelected() {
	if a.busy.Peek() || a.cleanStage.Peek() != "scanned" {
		return
	}
	ids := a.selectedCleanIDs()
	if !slices.Equal(ids, a.scannedIDs) {
		a.toast("请先重新扫描", "勾选已变化，请先点击「扫描」更新结果", true)
		return
	}
	a.busy.Set(true)
	a.status.Set("正在清理所选项目…")
	go func() {
		started := time.Now()
		res := tweaks.CleanSelected(ids)
		rows := cleanupRowsFromResult(res)
		summary := fmt.Sprintf("已处理 %d 个清理项，释放 %s，删除 %d 项", len(rows), update.FormatBytes(res.Freed()), res.Removed())
		if res.Failed() > 0 {
			summary += fmt.Sprintf("，跳过 %d 项", res.Failed())
		}
		a.logf("自定义清理：%s，耗时 %v", summary, time.Since(started).Round(time.Millisecond))
		a.update(func() {
			a.busy.Set(false)
			a.cleanRows.Set(rows)
			a.cleanStage.Set("cleaned")
			a.status.Set("清理完成：" + summary)
			a.toast("清理完成", summary, false)
		})
	}()
}

func cleanupRowsFromResult(res tweaks.CleanupResult) []tweaks.CleanRow {
	rows := make([]tweaks.CleanRow, 0, len(res.Categories))
	for _, cat := range res.Categories {
		rows = append(rows, tweaks.CleanRow{
			ID:     cat.ID,
			Name:   cat.Name,
			Count:  cat.Removed,
			Bytes:  cat.Freed,
			Failed: cat.Failed,
			Note:   cat.Note,
		})
	}
	return rows
}

func cleanRowsCount(rows []tweaks.CleanRow) int {
	total := 0
	for _, row := range rows {
		total += row.Count
	}
	return total
}

func cleanRowsBytes(rows []tweaks.CleanRow) int64 {
	var total int64
	for _, row := range rows {
		total += row.Bytes
	}
	return total
}
