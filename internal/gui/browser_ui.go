package gui

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"com.aimole/winsetting/internal/browsers"
)

func (a *App) browserPanel() {
	ui.Column().Style(tablePageStyle).Children(func() {
		labels := a.browserTabLabels()
		if len(labels) == 0 {
			ui.Column().Style(s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8))).Children(func() {
				ui.Text("未检测到已安装的浏览器").Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold)))
				ui.Text("本页面管理 IE 加载项与 Chromium 内核浏览器的扩展；检测到浏览器后会在这里显示。").Style(cardDescStyle)
			})
			return
		}
		ui.Tabs(a.browserTab, labels...)
		ui.Row().Style(toolbarStyle).Children(func() {
			ui.SearchField(a.browserQuery).
				Placeholder("搜索插件、扩展、发行商或文件").
				Label("搜索浏览器插件").
				Style(s.Of(s.Width(250), s.NoShrink(true)))
			ui.Button("启用").
				Label("启用所选插件").
				Disabled(func() bool { return a.busy.Get() || !a.canEnableBrowser() }).
				OnClick(func() { a.setBrowserEnabled(true) })
			ui.Button("禁用").
				Label("禁用所选插件").
				Disabled(func() bool { return a.busy.Get() || !a.canDisableBrowser() }).
				OnClick(func() { a.setBrowserEnabled(false) })
			ui.Button("删除").
				Label("删除所选插件").
				Disabled(func() bool { return a.busy.Get() || !a.hasBrowserSelection() }).
				OnClick(a.askDeleteBrowserSelected)
			ui.Button("刷新").
				Label("刷新当前页插件").
				Disabled(func() bool { return a.busy.Get() }).
				OnClick(a.reloadBrowserCurrent)
			ui.Text(func() string {
				return fmt.Sprintf("共 %d 项", len(a.filteredBrowserItems()))
			}).Style(tableNoteStyle)
			ui.Show(func() bool { return a.busy.Get() }, func() {
				ui.Spinner().Style(s.Of(s.Width(14), s.Height(14), s.NoShrink(true))).Label("正在处理")
			})
		})
		ui.Column().Style(tableWrapStyle).Children(func() {
			ui.Table(func() []browsers.Item { return a.filteredBrowserItems() },
				func(item browsers.Item) string { return item.ID },
				startupColumns,
				func(item browsers.Item, col int) {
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
				Select(a.browserSel).
				Sort(a.browserOrder).
				RowLabel(func(item browsers.Item) string { return item.Name }).
				Style(s.Of(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)))
		})
		ui.Text("提示：Chromium 内核浏览器的启用/禁用通过系统策略生效，修改后需要完全退出并重新打开浏览器；删除扩展前请先关闭浏览器。").
			Style(hintStyle)
	})
}

func (a *App) browserTabLabels() []string {
	// 浏览器列表在启动时探测一次并固定；用 Peek 读取，避免在渲染中订阅信号。
	var labels []string
	for _, b := range a.browserBrowsers.Peek() {
		labels = append(labels, b.Name)
	}
	return labels
}

func (a *App) currentBrowser() (browsers.Browser, bool) {
	list := a.browserBrowsers.Get()
	tab := a.browserTab.Get()
	if tab < 0 || tab >= len(list) {
		return browsers.Browser{}, false
	}
	return list[tab], true
}

func (a *App) browserKindForTab(tab int) string {
	list := a.browserBrowsers.Peek()
	if tab < 0 || tab >= len(list) {
		return ""
	}
	return list[tab].Kind
}

func (a *App) browserItemsFor(kind string) []browsers.Item {
	if sig, ok := a.browserItems[kind]; ok {
		return sig.Get()
	}
	return nil
}

func (a *App) setBrowserItems(kind string, list []browsers.Item) {
	sig, ok := a.browserItems[kind]
	if !ok {
		sig = ui.NewSignalFunc([]browsers.Item{}, nil)
		a.browserItems[kind] = sig
	}
	sig.Set(list)
}

func (a *App) listBrowserFor(b browsers.Browser) []browsers.Item {
	switch b.Engine {
	case browsers.EngineIE:
		return browsers.ListIE()
	case browsers.EngineFirefox:
		return browsers.ListFirefoxExtensions(b.UserData)
	case browsers.EngineNone:
		return nil
	}
	return browsers.ListExtensionsFor(b)
}

func (a *App) listBrowserKind(kind string) []browsers.Item {
	for _, b := range a.browserBrowsers.Peek() {
		if b.Kind == kind {
			return a.listBrowserFor(b)
		}
	}
	return nil
}

func (a *App) filteredBrowserItems() []browsers.Item {
	browser, ok := a.currentBrowser()
	if !ok {
		return nil
	}
	list := a.browserItemsFor(browser.Kind)
	order := a.browserOrder.Get()
	query := strings.ToLower(strings.TrimSpace(a.browserQuery.Get()))
	if query != "" {
		filtered := make([]browsers.Item, 0, len(list))
		for _, item := range list {
			haystack := strings.ToLower(strings.Join([]string{item.Key, item.Name, item.Publisher, item.User, item.File, item.Detail}, " "))
			if strings.Contains(haystack, query) {
				filtered = append(filtered, item)
			}
		}
		list = filtered
	}
	return applyOrder(list, order, func(item browsers.Item, column string) any {
		switch column {
		case "已启用":
			return item.Enabled
		case "键值":
			return item.Key
		case "发行商":
			return item.Publisher
		case "用户":
			return item.User
		case "文件":
			return item.File
		}
		return item.Name
	})
}

func (a *App) selectedBrowserItem() (browsers.Item, bool) {
	id := a.browserSel.Get()
	if id == "" {
		return browsers.Item{}, false
	}
	for _, item := range a.filteredBrowserItems() {
		if item.ID == id {
			return item, true
		}
	}
	return browsers.Item{}, false
}

func (a *App) hasBrowserSelection() bool {
	_, ok := a.selectedBrowserItem()
	return ok
}

func (a *App) canEnableBrowser() bool {
	item, ok := a.selectedBrowserItem()
	return ok && !item.Enabled
}

func (a *App) canDisableBrowser() bool {
	item, ok := a.selectedBrowserItem()
	return ok && item.Enabled
}

func (a *App) setBrowserEnabled(enabled bool) {
	if a.busy.Peek() {
		return
	}
	item, ok := a.selectedBrowserItem()
	if !ok {
		a.toast("未选择插件", "请先在列表中选择一个插件", true)
		return
	}
	doing, done := "正在禁用插件…", "已禁用「"+item.Name+"」"
	if enabled {
		doing, done = "正在启用插件…", "已启用「"+item.Name+"」"
	}
	if item.Kind != browsers.KindIE {
		done += "，重新打开浏览器后生效"
	}
	kind := item.Kind
	var refreshed []browsers.Item
	loaded := false
	a.runAfter(doing, func() {
		if loaded {
			a.setBrowserItems(kind, refreshed)
		}
	}, func() (string, error) {
		if err := browsers.SetEnabled(item, enabled); err != nil {
			return "", err
		}
		refreshed = a.listBrowserKind(kind)
		loaded = true
		return done, nil
	})
}

func (a *App) askDeleteBrowserSelected() {
	item, ok := a.selectedBrowserItem()
	if !ok {
		a.toast("未选择插件", "请先在列表中选择要删除的插件", true)
		return
	}
	message := "将从 Internet Explorer 加载项注册表中删除该插件，操作不可撤销。"
	if item.Kind != browsers.KindIE {
		message = "将删除该扩展的本地文件并移除相关策略，操作不可撤销；请先完全退出浏览器。"
	}
	a.ask("删除「"+item.Name+"」？", message, func() {
		kind := item.Kind
		var refreshed []browsers.Item
		loaded := false
		a.runAfter("正在删除插件…", func() {
			if loaded {
				a.setBrowserItems(kind, refreshed)
				a.browserSel.Set("")
			}
		}, func() (string, error) {
			if err := browsers.Delete(item); err != nil {
				return "", err
			}
			refreshed = a.listBrowserKind(kind)
			loaded = true
			return "已删除插件「" + item.Name + "」", nil
		})
	})
}

func (a *App) reloadBrowserCurrent() {
	if a.busy.Peek() {
		return
	}
	kind := a.browserKindForTab(a.browserTab.Peek())
	if kind == "" {
		return
	}
	var refreshed []browsers.Item
	a.runAfter("正在刷新浏览器插件…", func() {
		a.setBrowserItems(kind, refreshed)
	}, func() (string, error) {
		refreshed = a.listBrowserKind(kind)
		return fmt.Sprintf("已读取 %d 个插件", len(refreshed)), nil
	})
}
