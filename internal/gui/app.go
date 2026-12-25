// Package gui 负责窗口、界面状态和用户操作的分发。
package gui

import (
	"fmt"
	"log"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"com.aimole/winsetting/internal/browsers"
	"com.aimole/winsetting/internal/regclean"
	"com.aimole/winsetting/internal/startup"
	"com.aimole/winsetting/internal/tweaks"
	"com.aimole/winsetting/internal/uninstall"
	"com.aimole/winsetting/internal/winapi"
)

const (
	winWidth  = 1000
	winHeight = 700
	winMinW   = 900
	winMinH   = 620
)

// App 保存窗口和全部界面状态。界面读这些信号，后台任务用 win.Update 改它们。
type App struct {
	win     *mygo.Window
	ctx     *ui.Context
	log     *log.Logger
	version string
	osName  string

	tab     *ui.Signal[int]
	busy    *ui.Signal[bool]
	status  *ui.Signal[string]
	admin   *ui.Signal[bool]
	cmd     *ui.Signal[bool]
	sa      *ui.Signal[bool]
	dll     *ui.Signal[bool]
	noArrow *ui.Signal[bool]

	cleanRows  *ui.Signal[[]tweaks.CleanRow]
	cleanStage *ui.Signal[string]
	scannedIDs []string

	cleanChecks map[string]*ui.Signal[bool]

	programs     *ui.Signal[[]uninstall.Program]
	programQuery *ui.Signal[string]
	programSel   *ui.Signal[string]
	programOrder *ui.Signal[ui.SortOrder]

	regChecks     map[string]*ui.Signal[bool]
	regFindings   *ui.Signal[[]regclean.Finding]
	regSelected   *ui.Set[string]
	regScanned    *ui.Signal[bool]
	registryOrder *ui.Signal[ui.SortOrder]

	startupTab       *ui.Signal[int]
	startupQuery     *ui.Signal[string]
	startupSel       *ui.Signal[string]
	startupOrder     *ui.Signal[ui.SortOrder]
	hideBuiltinTasks *ui.Signal[bool]
	hideBuiltinSvcs  *ui.Signal[bool]
	windowsItems     *ui.Signal[[]startup.Item]
	taskItems        *ui.Signal[[]startup.Item]
	menuItems        *ui.Signal[[]startup.Item]
	serviceItems     *ui.Signal[[]startup.Item]

	browserTab      *ui.Signal[int]
	browserQuery    *ui.Signal[string]
	browserSel      *ui.Signal[string]
	browserOrder    *ui.Signal[ui.SortOrder]
	browserBrowsers *ui.Signal[[]browsers.Browser]
	browserItems    map[string]*ui.Signal[[]browsers.Item]

	confirmOpen    *ui.Signal[bool]
	confirmTitle   *ui.Signal[string]
	confirmMessage *ui.Signal[string]
	confirmAction  func()
	renameOpen     *ui.Signal[bool]
	renameName     *ui.Signal[string]
	renameTarget   uninstall.Program
}

// New 建立界面状态并读取当前系统设置。
func New(logger *log.Logger, version, osName string) *App {
	a := &App{
		log:              logger,
		version:          version,
		osName:           osName,
		tab:              ui.NewSignal(0),
		busy:             ui.NewSignal(false),
		status:           ui.NewSignal(tabHints[0]),
		admin:            ui.NewSignal(false),
		cmd:              ui.NewSignal(false),
		sa:               ui.NewSignal(false),
		dll:              ui.NewSignal(false),
		noArrow:          ui.NewSignal(false),
		cleanRows:        ui.NewSignalFunc([]tweaks.CleanRow{}, nil),
		cleanStage:       ui.NewSignal(""),
		cleanChecks:      make(map[string]*ui.Signal[bool]),
		programs:         ui.NewSignalFunc([]uninstall.Program{}, nil),
		programQuery:     ui.NewSignal(""),
		programSel:       ui.NewSignal(""),
		programOrder:     ui.NewSignal(ui.SortOrder{Column: "可删除程序"}),
		regChecks:        make(map[string]*ui.Signal[bool]),
		regFindings:      ui.NewSignalFunc([]regclean.Finding{}, nil),
		regSelected:      ui.NewSet[string](),
		regScanned:       ui.NewSignal(false),
		registryOrder:    ui.NewSignal(ui.SortOrder{Column: "类别"}),
		startupTab:       ui.NewSignal(0),
		startupQuery:     ui.NewSignal(""),
		startupSel:       ui.NewSignal(""),
		startupOrder:     ui.NewSignal(ui.SortOrder{Column: "键值"}),
		hideBuiltinTasks: ui.NewSignal(true),
		hideBuiltinSvcs:  ui.NewSignal(true),
		windowsItems:     ui.NewSignalFunc([]startup.Item{}, nil),
		taskItems:        ui.NewSignalFunc([]startup.Item{}, nil),
		menuItems:        ui.NewSignalFunc([]startup.Item{}, nil),
		serviceItems:     ui.NewSignalFunc([]startup.Item{}, nil),
		browserTab:       ui.NewSignal(0),
		browserQuery:     ui.NewSignal(""),
		browserSel:       ui.NewSignal(""),
		browserOrder:     ui.NewSignal(ui.SortOrder{Column: "程序"}),
		browserBrowsers:  ui.NewSignalFunc([]browsers.Browser{}, nil),
		browserItems:     make(map[string]*ui.Signal[[]browsers.Item]),
		confirmOpen:      ui.NewSignal(false),
		confirmTitle:     ui.NewSignal(""),
		confirmMessage:   ui.NewSignal(""),
		renameOpen:       ui.NewSignal(false),
		renameName:       ui.NewSignal(""),
	}
	for _, group := range tweaks.CleanGroups() {
		for _, opt := range group.Options {
			a.cleanChecks[opt.ID] = ui.NewSignal(opt.Default)
		}
	}
	for _, cat := range regclean.Categories() {
		a.regChecks[cat.ID] = ui.NewSignal(cat.Default)
	}
	a.loadListsSync()
	a.syncStates()
	return a
}

func (a *App) loadListsSync() {
	a.programs.Set(uninstall.List())
	a.windowsItems.Set(startup.ListWindows())
	a.menuItems.Set(startup.ListContextMenus())
	a.serviceItems.Set(startup.ListServices())
	list := browsers.Detect()
	a.browserBrowsers.Set(list)
	for _, b := range list {
		a.browserItems[b.Kind] = ui.NewSignalFunc(a.listBrowserFor(b), nil)
	}
}

// Attach 在主线程创建窗口并挂上行为。
// 窗口图标直接使用 exe 资源里由构建脚本生成的多尺寸图标组，
// 不调用 Window.SetIcon：那会用 256px PNG 现场缩成小图标，标题栏容易出现锯齿。
func (a *App) Attach() {
	a.win = mygo.NewWindow(mygo.WindowOptions{
		Title:     "WinSetting",
		Width:     winWidth,
		Height:    winHeight,
		MinWidth:  winMinW,
		MinHeight: winMinH,
		StateKey:  "main",
		Content:   ui.View(a.view),
	})
	a.win.OnFocus(func() { a.syncStates() })
	a.syncStates()
	go func() {
		items := startup.ListTasks()
		a.win.Update(func() { a.taskItems.Set(items) })
	}()
}

// Focus 把已有窗口叫到前面，供第二个实例使用。
func (a *App) Focus() {
	if a.win == nil {
		return
	}
	a.win.Show()
	a.win.Focus()
}

func (a *App) logf(format string, args ...any) {
	if a.log != nil {
		a.log.Printf(format, args...)
	}
}

// syncStates 读取真实系统状态并写回界面信号，只在主线程调用。
func (a *App) syncStates() {
	a.admin.Set(winapi.IsElevated())
	a.cmd.Set(tweaks.CommandPromptEnabled())
	a.sa.Set(tweaks.SuperAdminEnabled())
	a.dll.Set(tweaks.DllRegisterEnabled())
	a.noArrow.Set(tweaks.ShortcutArrowRemoved())
}

// update 在主线程执行界面更新；无窗口环境（如界面测试）直接执行。
func (a *App) update(fn func()) {
	if a.win == nil {
		fn()
		return
	}
	a.win.Update(fn)
}

// toast 显示窗口底部的短暂提示，只在主线程调用。
func (a *App) toast(title, desc string, isError bool) {
	if a.ctx == nil {
		return
	}
	t := ui.Toast{Title: title, Description: desc, Timeout: 5 * time.Second}
	if isError {
		t.Type = "error"
		t.Timeout = 7 * time.Second
	}
	a.ctx.AddToast(t)
}

// run 在后台执行一个系统操作，完成后统一刷新状态、状态栏和提示。
func (a *App) run(doing string, fn func() (string, error)) {
	a.runAfter(doing, nil, fn)
}

// runAfter 在后台执行系统操作，并在主线程更新界面状态后统一刷新、提示。
func (a *App) runAfter(doing string, after func(), fn func() (string, error)) {
	if a.busy.Peek() {
		return
	}
	a.busy.Set(true)
	a.status.Set(doing)
	finish := func(started time.Time, msg string, err error) {
		a.logf("%s：耗时 %v，结果 %q，错误 %v", doing, time.Since(started).Round(time.Millisecond), msg, err)
		if after != nil {
			after()
		}
		a.busy.Set(false)
		a.syncStates()
		if err != nil {
			text := err.Error()
			if msg != "" {
				text = msg + "；" + text
			}
			a.status.Set(text)
			a.toast("操作未完成", text, true)
			return
		}
		// 操作结果通过 toast 呈现，状态栏恢复当前页说明（错误信息保留显示）。
		a.status.Set(currentTabHint(a.tab.Get()))
		a.toast("操作完成", msg, false)
	}
	if a.win == nil {
		// 无窗口时（tests 里的 ui.NewTester）同步执行，直接验证结果。
		started := time.Now()
		msg, err := fn()
		finish(started, msg, err)
		return
	}
	go func() {
		started := time.Now()
		msg, err := fn()
		a.win.Update(func() { finish(started, msg, err) })
	}()
}

func (a *App) changeCmd(on bool) {
	a.run("正在更新命令行右键菜单…", func() (string, error) {
		if err := tweaks.SetCommandPrompt(on); err != nil {
			return "", err
		}
		if on {
			return "已添加「在此处打开命令提示符」右键项", nil
		}
		return "已移除「在此处打开命令提示符」右键项", nil
	})
}

func (a *App) changeSuperAdmin(on bool) {
	a.run("正在更新超级管理员右键菜单…", func() (string, error) {
		if err := tweaks.SetSuperAdmin(on); err != nil {
			return "", err
		}
		if on {
			return "已添加「获取超级管理员权限」右键项", nil
		}
		return "已移除「获取超级管理员权限」右键项", nil
	})
}

func (a *App) changeDll(on bool) {
	a.run("正在更新 DLL 注册右键菜单…", func() (string, error) {
		if err := tweaks.SetDllRegister(on); err != nil {
			return "", err
		}
		if on {
			return "已添加 DLL 注册 / 反注册右键项", nil
		}
		return "已移除 DLL 注册 / 反注册右键项", nil
	})
}

func (a *App) repairMenu() {
	a.run("正在修复“新建”右键菜单…", func() (string, error) {
		if err := tweaks.RepairContextMenu(); err != nil {
			return "", err
		}
		return "已恢复“新建”右键菜单", nil
	})
}

func (a *App) changeArrow(remove bool) {
	doing := "正在去除快捷方式箭头…"
	if !remove {
		doing = "正在恢复快捷方式箭头…"
	}
	a.run(doing, func() (string, error) {
		res, err := tweaks.SetShortcutArrowRemoved(remove)
		if err != nil {
			return "", err
		}
		msg := "已去除快捷方式箭头"
		if !remove {
			msg = "已恢复快捷方式箭头"
		}
		msg += "，并重建了图标缓存"
		if res.Failed > 0 {
			msg += fmt.Sprintf("（%d 个缓存文件被占用）", res.Failed)
		}
		return msg, nil
	})
}

func (a *App) rebuildCache() {
	a.run("正在重建图标缓存…", func() (string, error) {
		res, err := tweaks.RebuildIconCache()
		if err != nil {
			return "", err
		}
		msg := fmt.Sprintf("图标缓存已重建，删除 %d 个缓存文件", res.Deleted)
		if res.Failed > 0 {
			msg += fmt.Sprintf("，%d 个文件被占用未删除", res.Failed)
		}
		return msg, nil
	})
}

func (a *App) restartExplorer() {
	a.run("正在重启资源管理器…", func() (string, error) {
		if err := tweaks.RestartExplorer(); err != nil {
			return "", err
		}
		return "资源管理器已重新启动", nil
	})
}

func compareAny(a, b any) int {
	switch av := a.(type) {
	case string:
		bv, _ := b.(string)
		return strings.Compare(strings.ToLower(av), strings.ToLower(bv))
	case int64:
		bv, _ := b.(int64)
		switch {
		case av < bv:
			return -1
		case av > bv:
			return 1
		}
		return 0
	case bool:
		bv, _ := b.(bool)
		switch {
		case !av && bv:
			return -1
		case av && !bv:
			return 1
		}
		return 0
	}
	return 0
}

// applyOrder 按表格排序信号排序列表；order 为空时保持原顺序。
func applyOrder[T any](items []T, order ui.SortOrder, key func(item T, column string) any) []T {
	if order.Column == "" {
		return items
	}
	sorted := slices.Clone(items)
	sort.SliceStable(sorted, func(i, j int) bool {
		c := compareAny(key(sorted[i], order.Column), key(sorted[j], order.Column))
		if order.Descending {
			return c > 0
		}
		return c < 0
	})
	return sorted
}

func orDash(value string) string {
	if strings.TrimSpace(value) == "" {
		return "—"
	}
	return value
}

func formatBytes(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	value := float64(n)
	units := []string{"KB", "MB", "GB", "TB"}
	for _, unit := range units {
		value /= 1024
		if value < 1024 || unit == "TB" {
			return fmt.Sprintf("%.1f %s", value, unit)
		}
	}
	return fmt.Sprintf("%d B", n)
}
