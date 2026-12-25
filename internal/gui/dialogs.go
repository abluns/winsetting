package gui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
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
}
