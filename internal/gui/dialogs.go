package gui

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"com.aimole/winsetting/internal/update"
)

func (a *App) ask(title, message string, action func()) {
	a.confirmTitle.Set(title)
	a.confirmMessage.Set(message)
	a.confirmAction = action
	a.confirmOpen.Set(true)
}

func updateDialogHeader(panel ui.Element, rel *update.Release) {
	panel.Label(titleOfUpdate(rel)).Style(s.Of(s.Width(380), s.Gap(12)))
	ui.Text(titleOfUpdate(rel)).Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold)))
}

func (a *App) dialogs() {
	ui.AlertDialog(a.confirmOpen, a.confirmTitle, a.confirmMessage,
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{
			Label:       "确认执行",
			Destructive: true,
			OnClick: func() {
				a.confirmOpen.Set(false)
				action := a.confirmAction
				a.confirmAction = nil
				if action != nil {
					action()
				}
			},
		},
	)

	ui.Dialog(a.renameOpen, func(panel ui.Element) {
		panel.Label("重命名程序").Style(s.Of(s.Width(380), s.Gap(12)))
		ui.Text("重命名程序").Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold)))
		ui.Text("只修改卸载登记中显示的名称，不会重命名程序文件。").Style(cardDescStyle)
		ui.TextInput(a.renameName).OnSubmit(a.saveRename).Label("显示名称").Focus()
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Justify(s.End), s.Width(s.Fill))).Children(func() {
			ui.Button("取消").OnClick(func() { a.renameOpen.Set(false) })
			ui.PrimaryButton("保存").OnClick(a.saveRename)
		})
	})

	// 更新确认框：确认后进入下载与校验流程。
	ui.Dialog(a.updateAskOpen, func(panel ui.Element) {
		state := a.uState.Get()
		updateDialogHeader(panel, state.Latest)
		ui.Text(fmt.Sprintf(`将从 %s 下载新版，校验 SHA256 通过后关闭并重启软件。

更新前请保存正在编辑的内容。`, update.SourceName(state.Source))).Style(cardDescStyle)
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Justify(s.End), s.Width(s.Fill))).Children(func() {
			ui.Button("取消").OnClick(func() { a.updateAskOpen.Set(false) })
			// 确认更新会重启程序，按钮按 destructive 样式显示。
			ui.Button("下载并安装").Style(s.Of(s.TextColor(s.Palette.Danger))).OnClick(func() {
				a.updateAskOpen.Set(false)
				a.beginUpdateDownload()
			})
		})
	})

	// 下载进度框：被遮罩/Esc 关掉时立刻恢复，进行中只能通过「取消下载」结束。
	ui.Dialog(a.updateDlgOpen, func(panel ui.Element) {
		state := a.uState.Get()
		updateDialogHeader(panel, state.Latest)
		ui.ProgressBar(func() float64 { return update.ProgressValue(a.uState.Get()) }).Style(s.Of(s.Width(s.Fill)))
		ui.Text(func() string { return update.ProgressText(a.uState.Get()) }).Style(cardDescStyle)
		ui.Show(func() bool { return a.uState.Get().Phase == update.PhaseDownload }, func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Justify(s.End), s.Width(s.Fill))).Children(func() {
				ui.Button(func() string {
					if a.uState.Get().Cancelling {
						return "正在取消…"
					}
					return "取消下载"
				}).OnClick(a.cancelUpdate)
			})
		})
	})
	// 下载进行中拒绝 Esc/点遮罩关闭：信号被写回 false 时立刻恢复为 true。
	ui.Watch(a.updateDlgOpen.Get, func(on, _ bool) {
		if !on && a.uState.Peek().Phase != update.PhaseIdle {
			a.updateDlgOpen.Set(true)
		}
	})
}
