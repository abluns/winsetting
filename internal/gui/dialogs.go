package gui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) ask(title, message string, action func()) {
	a.askWithLabel(title, message, "确认执行", action)
}

func (a *App) askWithLabel(title, message, label string, action func()) {
	a.confirmTitle.Set(title)
	a.confirmMessage.Set(message)
	a.confirmLabel = label
	a.confirmAction = action
	a.confirmOpen.Set(true)
}

func (a *App) dialogs() {
	ui.AlertDialog(a.confirmOpen, a.confirmTitle, a.confirmMessage,
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{
			Label:       a.confirmLabel,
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

	// 下载进度框：被遮罩/Esc 关掉时立刻恢复，进行中只能通过「取消下载」结束。
	ui.Dialog(a.updateDlgOpen, func(panel ui.Element) {
		panel.Label(titleOfUpdate(a.latestRelease)).Style(s.Of(s.Width(380), s.Gap(10)))
		ui.Text(titleOfUpdate(a.latestRelease)).Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold)))
		ui.ProgressBar(a.updateProgressValue).Style(s.Of(s.Width(s.Fill)))
		ui.Text(a.updateProgressText).Style(cardDescStyle)
		ui.Show(func() bool { return a.updatePhase == "download" }, func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Justify(s.End), s.Width(s.Fill))).Children(func() {
				label := "取消下载"
				if a.updateCancelling {
					label = "正在取消…"
				}
				ui.Button(label).OnClick(a.cancelUpdate)
			})
		})
	})
	if a.updatePhase != "" {
		a.updateDlgOpen.Set(true)
	}
}
