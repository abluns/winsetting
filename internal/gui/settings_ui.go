package gui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"com.aimole/winsetting/internal/update"
)

func (a *App) settingsPanel() {
	ui.ScrollView().Style(panelScrollStyle).Children(func() {
		ui.Column().Style(panelBodyStyle).Children(func() {
			card("更新", "检查更新手动触发，点击窗口右下角的更新状态文字；下载经 SHA256 校验后由辅助进程覆盖程序并重启。", func() {
				ui.Form(func() {
					// 更新源：页脚「检查更新」与下载都按这里选定的来源请求。
					ui.Field("更新源：", func() {
						ui.Segmented(a.optUpdateSource, "GitHub", "GitCode").Style(s.Of(s.AlignSelf(s.Start)))
					})
					// CDN 加速地址只服务 GitHub（选中 GitCode 时不显示）：直连
					// GitHub 超时后改走该地址；留空则用默认镜像。
					ui.Show(func() bool { return updateSourceAt(a.optUpdateSource.Get()) == update.SourceGitHub }, func() {
						ui.Field("CDN加速地址：", func() {
							ui.TextInput(a.optMirrors).
								Placeholder("https://gh-proxy.com/（留空使用默认镜像）").
								Label("CDN加速地址")
						})
					})
				})
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Justify(s.End), s.Width(s.Fill))).Children(func() {
					ui.Button("保存设置").Disabled(func() bool { return a.busy.Get() }).OnClick(a.applySettings)
				})
			})
		})
	})
}
