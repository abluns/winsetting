package gui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"com.aimole/winsetting/assets"
)

// appIcon 是 header 与程序共用的蓝色齿轮图标，只解码一次。
var appIcon, _ = ui.DecodeBitmap(assets.IconPNG)

var (
	pageStyle = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Direction(s.Vertical),
	)
	headerStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(10),
		s.Width(s.Fill),
		s.Padding(8, 20, 8, 20),
	)
	titleStyle      = s.Of(s.FontSize(18), s.FontWeight(s.Bold))
	subtitleStyle   = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	adminBadgeStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(6),
		s.Padding(4, 10),
		s.Radius(999),
		s.Background(s.Palette.Success.Alpha(0.14)),
		s.NoShrink(true),
	)
	adminBadgeTextStyle = s.Of(
		s.FontSize(12),
		s.FontWeight(s.Medium),
		s.TextColor(s.Palette.Success),
	)
	userBadgeStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(6),
		s.Padding(4, 10),
		s.Radius(999),
		s.Background(s.Palette.Warning.Alpha(0.14)),
		s.NoShrink(true),
	)
	userBadgeTextStyle = s.Of(
		s.FontSize(12),
		s.FontWeight(s.Medium),
		s.TextColor(s.Palette.Warning),
	)
	contentStyle = s.Of(
		s.Grow(1),
		s.MinHeight(0),
		s.Width(s.Fill),
		s.Direction(s.Vertical),
		s.Gap(10),
		s.Padding(12, 20, 0, 20),
	)
	navTabStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Padding(4, 12),
		s.Radius(999),
		s.NoShrink(true),
		s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
		s.Checked(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText), s.FontWeight(s.Semibold)),
	)
	panelScrollStyle = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	panelBodyStyle   = s.Of(s.Width(s.Fill), s.Gap(14), s.Padding(0, 0, 10, 0))
	cardStyle        = s.Of(
		s.Direction(s.Vertical),
		s.Width(s.Fill),
		s.Gap(14),
		s.Padding(18),
		s.Background(s.Palette.Surface),
		s.Radius(12),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
	)
	cardHeaderStyle = s.Of(s.Direction(s.Vertical), s.Gap(4), s.Width(s.Fill))
	cardTitleStyle  = s.Of(s.FontSize(14), s.FontWeight(s.Semibold))
	cardDescStyle   = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	rowStyle        = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(16),
		s.Width(s.Fill),
	)
	rowTextStyle = s.Of(
		s.Direction(s.Vertical),
		s.Gap(3),
		s.Grow(1),
		s.MinWidth(0),
	)
	rowTitleStyle = s.Of(s.FontSize(13), s.FontWeight(s.Medium))
	rowDescStyle  = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	hintStyle     = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.5))
	footerStyle   = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(10),
		s.Padding(8, 20, 8, 20),
		s.Width(s.Fill),
	)
	statusStyle = s.Of(
		s.FontSize(12),
		s.TextColor(s.Palette.TextMuted),
		s.SingleLine(true),
		s.Grow(1),
		s.MinWidth(0),
	)
	versionStyle      = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
	updateStatusStyle = s.Of(s.FontSize(12), s.TextColor(s.Palette.Accent), s.NoShrink(true))
	bulletStyle       = s.Of(s.FontSize(12), s.TextColor(s.Palette.Accent))
	itemStyle         = s.Of(s.FontSize(12), s.TextColor(s.Palette.Text))
	resultBoxStyle    = s.Of(
		s.Direction(s.Vertical),
		s.Gap(6),
		s.Padding(12),
		s.Radius(10),
		s.Width(s.Fill),
		s.Background(s.Palette.Background),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
	)
	resultTitleStyle = s.Of(s.FontSize(12), s.FontWeight(s.Semibold))
	resultTextStyle  = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.55))
	tablePageStyle   = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical), s.Gap(10), s.Padding(0, 0, 8, 0))
	toolbarStyle     = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10), s.Width(s.Fill), s.NoShrink(true))
	tableWrapStyle   = s.Of(
		s.Grow(1),
		s.MinHeight(0),
		s.Width(s.Fill),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Radius(10),
		s.Overflow(s.Clip),
	)
	tableCellTextStyle = s.Of(s.NoWrap(true))
	tableNoteStyle     = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
)

// tabHints 是切换页签时左下角状态栏展示的当前页说明。
var tabHints = []string{
	"系统优化 · 右键菜单与资源管理器设置，部分操作需管理员权限",
	"系统清理 · 勾选后先扫描结果，确认后再执行清理",
	"卸载程序 · 仅删除卸载登记，不会删除程序文件",
	"注册表清理 · 只扫描并修复可明确判定为无效的引用",
	"启动项 · 管理开机运行、计划任务、右键菜单处理程序与服务",
	"浏览器插件 · 策略变更需完全退出并重新打开浏览器后生效",
	"软件设置 · 更新源与加速镜像，检查更新在窗口右下角",
}

// currentTabHint 返回页签下标对应的状态栏说明；越界时返回空字符串。
func currentTabHint(index int) string {
	if index >= 0 && index < len(tabHints) {
		return tabHints[index]
	}
	return ""
}

// view 建立窗口里的元素，只在窗口打开时运行一次。
// View 把完整界面挂到当前 ui 上下文，供窗口的 Content 与 tests 里的 ui.NewTester 使用。
func (a *App) View() { a.view() }

func (a *App) view() {
	a.ctx = ui.Current()
	ui.Watch(a.tab.Get, func(i, _ int) {
		a.status.Set(currentTabHint(i))
	})
	for _, sig := range a.cleanChecks {
		ui.Watch(sig.Get, func(_, _ bool) { a.invalidateCleanScan() })
	}
	ui.Column().Style(pageStyle).Children(func() {
		a.header()
		ui.Divider()
		ui.Column().Style(contentStyle).Children(func() {
			labels := []string{"系统优化", "系统清理", "卸载程序", "注册表清理", "启动项", "浏览器插件", "软件设置"}
			tabs := ui.Tabs(a.tab, labels...)
			for i := range labels {
				tabs.Choice(i).Style(navTabStyle).Draw(nil)
			}
			ui.TabPanels(a.tab, a.systemPanel, a.cleanPanel, a.uninstallPanel, a.registryPanel, a.startupPanel, a.browserPanel, a.settingsPanel)
		})
		ui.Divider()
		a.footer()
		a.dialogs()
	})
}

func (a *App) header() {
	ui.Row().Style(headerStyle).Children(func() {
		ui.Image(appIcon).Fit(ui.Contain).Label("WinSetting").Style(s.Of(s.Width(34), s.Height(34), s.NoShrink(true)))
		ui.Column().Style(s.Of(s.Gap(2), s.Grow(1), s.MinWidth(0))).Children(func() {
			ui.Text("WinSetting").Style(titleStyle)
			ui.Text("系统版本：" + a.osName).Style(subtitleStyle)
		})
		ui.Show(func() bool { return !a.admin.Get() }, func() {
			ui.Row().Style(userBadgeStyle).Children(func() {
				ui.Text("权限不足 · 请右键以管理员身份运行").
					Tooltip("部分系统级右键项和清理目录需要管理员权限，请关闭本程序后右键选择「以管理员身份运行」").
					Style(userBadgeTextStyle)
			})
		})
		ui.Show(func() bool { return a.admin.Get() }, func() {
			ui.Row().Style(adminBadgeStyle).Children(func() {
				ui.Text("管理员模式").Style(adminBadgeTextStyle)
			})
		})
	})
}

func (a *App) footer() {
	ui.Row().Style(footerStyle).Children(func() {
		ui.Show(func() bool { return a.busy.Get() }, func() {
			ui.Spinner().Style(s.Of(s.Width(14), s.Height(14))).Label("处理中")
		})
		ui.Text(a.status).Style(statusStyle)
		// 检查更新入口：状态文字随检查结果变化，有更新时点击弹确认框。
		// 空地址的 Link 只承载点击动作；文字用信号绑定随检查结果变化。
		ui.Link(a.updateStatusText, "").OnClick(a.onUpdateStatus).Style(updateStatusStyle)
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.NoShrink(true))).Children(func() {
			ui.Text("作者：").Style(versionStyle)
			ui.Link("abluns", "https://www.aimole.cn").Style(versionStyle)
			if a.version != "" {
				ui.Text(" · v" + a.version).Style(versionStyle)
			}
		})
	})
}

func card(title, desc string, body func()) {
	ui.Column().Style(cardStyle).Children(func() {
		ui.Column().Style(cardHeaderStyle).Children(func() {
			ui.Text(title).Style(cardTitleStyle)
			if desc != "" {
				ui.Text(desc).Style(cardDescStyle)
			}
		})
		body()
	})
}

func actionRow(title, desc string, control func()) {
	ui.Row().Style(rowStyle).Children(func() {
		ui.Column().Style(rowTextStyle).Children(func() {
			ui.Text(title).Style(rowTitleStyle)
			ui.Text(desc).Style(rowDescStyle)
		})
		control()
	})
}

// toggleSwitch 建立受 busy 状态控制的开关。
func (a *App) toggleSwitch(sig *ui.Signal[bool], label string, onChange func()) {
	ui.Switch(sig, "").
		Label(label).
		Disabled(func() bool { return a.busy.Get() }).
		OnChange(onChange)
}

func bulletItem(text string) {
	ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
		ui.Text("•").Style(bulletStyle)
		ui.Text(text).Style(itemStyle)
	})
}
