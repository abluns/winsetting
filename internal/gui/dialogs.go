package gui

import (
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

	// 更新确认框：按钮文案与 winmtr-go 一致。
	ui.Dialog(a.updateAskOpen, func(panel ui.Element) {
		panel.Label(titleOfUpdate(a.latestRelease)).Style(s.Of(s.Width(380), s.Gap(12)))
		ui.Text(titleOfUpdate(a.latestRelease)).Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold)))
		ui.Text("将从 " + update.SourceName(a.latestSource) + " 下载新版，校验 SHA256 通过后关闭并重启软件。\n\n更新前请保存正在编辑的内容。").Style(cardDescStyle)
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Justify(s.End), s.Width(s.Fill))).Children(func() {
			ui.Button("取消").OnClick(func() { a.updateAskOpen.Set(false) })
			ui.PrimaryButton("下载并安装").OnClick(func() {
				a.updateAskOpen.Set(false)
				a.beginUpdateDownload()
			})
		})
	})

	// 下载进度框：被遮罩/Esc 关掉时立刻恢复，进行中只能通过「取消下载」结束。
	ui.Dialog(a.updateDlgOpen, func(panel ui.Element) {
		panel.Label(titleOfUpdate(a.latestRelease)).Style(s.Of(s.Width(380), s.Gap(10)))
		ui.Text(titleOfUpdate(a.latestRelease)).Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold)))
		ui.ProgressBar(a.updateProgressValue).Style(s.Of(s.Width(s.Fill)))
		ui.Text(a.updateProgressText).Style(cardDescStyle)
		ui.Show(func() bool {
			_ = a.updateRev.Get()
			return a.updatePhase == "download"
		}, func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Justify(s.End), s.Width(s.Fill))).Children(func() {
				ui.Button(func() string {
					_ = a.updateRev.Get()
					if a.updateCancelling {
						return "正在取消…"
					}
					return "取消下载"
				}).OnClick(a.cancelUpdate)
			})
		})
	})
	// 下载进行中拒绝 Esc/点遮罩关闭：信号被写回 false 时立刻恢复为 true。
	ui.Watch(a.updateDlgOpen.Get, func(on, _ bool) {
		if !on && a.updatePhase != "" {
			a.updateDlgOpen.Set(true)
		}
	})
}
