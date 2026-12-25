// Package gui 负责窗口、界面状态和用户操作的分发。
package gui

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"com.aimole/winsetting/internal/apply"
	"com.aimole/winsetting/internal/browsers"
	"com.aimole/winsetting/internal/config"
	"com.aimole/winsetting/internal/params"
	"com.aimole/winsetting/internal/regclean"
	"com.aimole/winsetting/internal/startup"
	"com.aimole/winsetting/internal/tweaks"
	"com.aimole/winsetting/internal/uninstall"
	"com.aimole/winsetting/internal/update"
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

	// 软件设置与更新检查（settingsTab 页与页脚共用）。
	settingsTab        *ui.Signal[int]
	updateSource       update.Source
	updateMirrors      []string
	updates            *update.Client
	optUpdateSource    *ui.Signal[int]
	optMirrors         *ui.Signal[string]
	uState             *ui.Signal[updateState]
	updateLastCheck    time.Time
	installedRelease   string // 最近一次成功安装的 tag（config.toml）
	installedReleaseAt string // 该 tag 的发布时间（RFC3339）
	updateCheckCancel  context.CancelFunc
	updateCheckGen     int
	updateCancel       context.CancelFunc
	updateDlgOpen      *ui.Signal[bool]
	updateAskOpen      *ui.Signal[bool]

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
		settingsTab:      ui.NewSignal(0),
		optUpdateSource:  ui.NewSignal(0),
		optMirrors:       ui.NewSignal(""),
		uState:           ui.NewSignal(updateState{}),
		updateDlgOpen:    ui.NewSignal(false),
		updateAskOpen:    ui.NewSignal(false),
		confirmOpen:      ui.NewSignal(false),
		confirmTitle:     ui.NewSignal(""),
		confirmMessage:   ui.NewSignal(""),
		renameOpen:       ui.NewSignal(false),
		renameName:       ui.NewSignal(""),
	}
	a.updateSource = update.NormalizeSource("")
	a.updateMirrors = params.DefaultMirrors()
	a.updates = update.NewClient(a.updateMirrors)
	a.loadSettings()
	a.uState.Set(updateState{source: a.updateSource})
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
	a.toastID("", title, desc, isError)
}

// toastID 按固定 ID 弹出或刷新一条 toast：同 ID 重复调用会原位更新文案并
// 重新计时，不叠加多条，适合冷却剩余秒数这类反复刷新的提示。
func (a *App) toastID(id, title, desc string, isError bool) {
	if a.ctx == nil {
		return
	}
	t := ui.Toast{ID: id, Title: title, Description: desc, Timeout: 5 * time.Second}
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

// updatePhase 是更新下载流程的阶段，空值表示当前没有进行中的下载。
type updatePhase string

const (
	updatePhaseIdle     updatePhase = ""
	updatePhaseDownload updatePhase = "download"
	updatePhaseVerify   updatePhase = "verify"
	updatePhaseApply    updatePhase = "apply"
)

// updateState 是一次更新检查/下载的完整状态。所有字段收在同一个可比较值里，
// 由 uState 信号承载；界面读取信号即可自动刷新。
type updateState struct {
	phase      updatePhase
	checking   bool
	checked    bool
	available  bool
	err        string
	latest     *update.Release
	source     update.Source
	cancelling bool
	progress   int64
	total      int64
}

// editUpdate 在信号当前值上原地修改并写回，写回时触发依赖它的界面刷新。
func (a *App) editUpdate(fn func(*updateState)) {
	a.uState.Update(func(state updateState) updateState {
		fn(&state)
		return state
	})
}

// loadSettings 启动时从 config.toml 回填更新设置：非法值回退默认。
func (a *App) loadSettings() {
	path, err := config.SettingPath()
	if err != nil {
		return
	}
	settings, err := config.LoadSettings(path)
	if err != nil {
		a.logf("读取配置失败，使用默认值：%v", err)
		settings = config.Settings{}
	}
	a.updateSource = update.NormalizeSource(settings.UpdateSource)
	a.installedRelease = strings.TrimSpace(settings.InstalledRelease)
	a.installedReleaseAt = strings.TrimSpace(settings.InstalledReleaseAt)
	a.updateMirrors, _ = resolveMirrors(settings.UpdateMirrors)
	a.updates = update.NewClient(a.updateMirrors)
	a.optUpdateSource.Set(updateSourceIndex(a.updateSource))
	a.optMirrors.Set(strings.Join(a.updateMirrors, ","))
}

// resolveMirrors 解析界面或配置中的镜像列表：留空或全部无效时回退默认镜像。
func resolveMirrors(raw string) ([]string, int) {
	if strings.TrimSpace(raw) == "" {
		return params.DefaultMirrors(), 0
	}
	mirrors, dropped := update.ParseMirrors(raw)
	if len(mirrors) == 0 {
		return params.DefaultMirrors(), dropped
	}
	return mirrors, dropped
}

// saveSettings 保存软件设置时保留配置文件里的未知键与其他字段。
func (a *App) saveSettings() error {
	path, err := config.SettingPath()
	if err != nil {
		return err
	}
	return config.UpdateSettings(path, func(settings *config.Settings) {
		settings.UpdateSource = string(a.updateSource)
		settings.UpdateMirrors = strings.Join(a.updateMirrors, ",")
		settings.InstalledRelease = a.installedRelease
		settings.InstalledReleaseAt = a.installedReleaseAt
	})
}

// applySettings 保存软件设置页：来源或镜像变了就重建更新客户端并清空检查结果。
func (a *App) applySettings() {
	if src := updateSourceAt(a.optUpdateSource.Get()); src != a.updateSource {
		a.updateSource = src
		a.resetUpdateCheck()
	}
	// 更新镜像：无效项（非 HTTPS）被忽略并提示；全部无效或留空回退默认镜像。
	mirrors, dropped := resolveMirrors(a.optMirrors.Get())
	if !slices.Equal(mirrors, a.updateMirrors) {
		a.updateMirrors = mirrors
		a.updates = update.NewClient(mirrors)
	}
	if err := a.saveSettings(); err != nil {
		a.toast("设置未保存", "写入设置文件失败："+err.Error(), true)
		return
	}
	if dropped > 0 {
		a.optMirrors.Set(strings.Join(a.updateMirrors, ","))
		a.toast("设置已保存", fmt.Sprintf("已忽略 %d 个无效的镜像地址（须为 HTTPS），其余设置已生效", dropped), false)
		return
	}
	a.toast("设置已保存", "更新设置已生效", false)
}

// updateSourceIndex 返回来源在分段控件里的索引，未知值退回 GitHub（0）。
func updateSourceIndex(s update.Source) int {
	for i, v := range update.Sources() {
		if v == s {
			return i
		}
	}
	return 0
}

// updateSourceAt 返回分段控件索引对应的来源，越界时退回 GitHub。
func updateSourceAt(i int) update.Source {
	sources := update.Sources()
	if i < 0 || i >= len(sources) {
		return update.SourceGitHub
	}
	return sources[i]
}

// resetUpdateCheck 取消进行中的检查并清空上一次的检查结果：来源切换后页脚
// 回到「检查更新」，旧来源晚到的响应按代数丢弃。
func (a *App) resetUpdateCheck() {
	a.updateCheckGen++
	if a.updateCheckCancel != nil {
		a.updateCheckCancel()
		a.updateCheckCancel = nil
	}
	a.updateLastCheck = time.Time{}
	a.editUpdate(func(s *updateState) {
		*s = updateState{source: a.updateSource}
	})
}

// checkUpdate 点页脚「检查更新」时查询最新发行版。冷却期内重复点击不发起请求；
// 网络请求在后台 goroutine，结果经 update 回主线程。
func (a *App) checkUpdate() {
	state := a.uState.Peek()
	if state.checking || state.phase != updatePhaseIdle || a.win == nil {
		return
	}
	if remain := params.UpdateCheckCooldown - time.Since(a.updateLastCheck); remain > 0 {
		secs := int((remain + time.Second - 1) / time.Second)
		a.toastID("update-cooldown", "请稍后再试", fmt.Sprintf("刚检查过更新，剩余 %d 秒", secs), false)
		return
	}
	a.updateLastCheck = time.Now()
	src := a.updateSource
	a.updateCheckGen++
	gen := a.updateCheckGen
	ctx, cancel := context.WithCancel(context.Background())
	a.updateCheckCancel = cancel
	a.editUpdate(func(s *updateState) {
		s.checking = true
		s.err = ""
	})
	win := a.win
	go func() {
		defer cancel()
		ctx, timeoutCancel := context.WithTimeout(ctx, params.UpdateCheckTimeout)
		defer timeoutCancel()
		rel, err := a.updates.LatestFromSource(ctx, src)
		win.Update(func() {
			// 检查期间用户切换了更新源或重新发起检查，旧结果直接丢弃。
			if gen != a.updateCheckGen || src != a.updateSource {
				return
			}
			a.updateCheckCancel = nil
			toastTitle, toastMessage := "", ""
			a.editUpdate(func(s *updateState) {
				s.checking = false
				s.checked = true
				s.latest = nil
				s.source = src
				s.available = false
				switch {
				case errors.Is(err, update.ErrNoRelease):
					// 来源暂无发行版时按已是最新处理，不展示仓库状态文案。
					toastTitle, toastMessage = "已是最新版本", "当前版本 v"+a.version+" 已是最新"
				case err != nil:
					s.err = "检查更新失败（" + update.SourceName(src) + "）：" + err.Error()
				default:
					s.latest = rel
					installedAt, _ := time.Parse(time.RFC3339, a.installedReleaseAt)
					s.available = update.IsNewer(rel, a.version, a.installedRelease, installedAt)
					if !s.available {
						toastTitle, toastMessage = "已是最新版本", "当前版本 v"+a.version+" 已是最新"
					}
				}
			})
			if err != nil && !errors.Is(err, update.ErrNoRelease) {
				a.logf("检查更新失败：%v", err)
			}
			if toastTitle != "" {
				a.toastID("update-result", toastTitle, toastMessage, false)
			}
		})
	}()
}

// updateStatusText 页脚更新状态文案：检查中 / 下载中 / 失败 / 有新版本 / 已是最新。
func updateStatusText(s updateState) string {
	switch {
	case s.checking:
		return "正在检查更新…"
	case s.phase != updatePhaseIdle:
		return "正在下载更新…"
	case s.err != "":
		return "检查更新失败"
	case s.latest != nil && s.available:
		latest, _ := update.ParseVersion(s.latest.TagName)
		return fmt.Sprintf("发现新版本 %s，点击下载更新", latest.String())
	case s.checked:
		return "已是最新版本"
	default:
		return "检查更新"
	}
}

// onUpdateStatus 点击页脚状态文字：有更新则弹确认框，否则重新检查。
func (a *App) onUpdateStatus() {
	state := a.uState.Peek()
	if state.checking || state.phase != updatePhaseIdle {
		return
	}
	if state.available && state.latest != nil {
		a.updateAskOpen.Set(true)
		return
	}
	a.checkUpdate()
}

// titleOfUpdate 更新确认框标题。
func titleOfUpdate(rel *update.Release) string {
	if rel == nil {
		return "更新软件"
	}
	if v, ok := update.ParseVersion(rel.TagName); ok {
		return "更新到 " + v.String()
	}
	return "更新软件"
}

// beginUpdateDownload 下载发行版 exe 到临时目录并校验 SHA256。
// 校验通过后关闭当前程序，由更新辅助进程覆盖 exe 并重启。
func (a *App) beginUpdateDownload() {
	state := a.uState.Peek()
	rel := state.latest
	if rel == nil || !state.available || a.win == nil {
		return
	}
	exeAsset, err := rel.WindowsAsset()
	if err != nil {
		a.toast("无法更新", err.Error(), true)
		return
	}
	if _, ok := exeAsset.SHA256(); !ok {
		if _, err := rel.ChecksumAsset(exeAsset.Name); err != nil {
			a.toast("无法更新", err.Error()+"。发行版需附带 WinSetting.exe.sha256", true)
			return
		}
	}

	dir, err := os.MkdirTemp("", "winsetting-update-")
	if err != nil {
		a.toast("更新失败", "创建临时目录失败："+err.Error(), true)
		return
	}
	dest := filepath.Join(dir, filepath.Base(exeAsset.Name))

	ctx, cancel := context.WithCancel(context.Background())
	a.updateCancel = cancel
	a.editUpdate(func(s *updateState) {
		s.phase = updatePhaseDownload
		s.cancelling = false
		s.progress, s.total = 0, 0
	})
	a.updateDlgOpen.Set(true)
	win := a.win
	go func() {
		want, err := a.updates.Checksum(ctx, rel, exeAsset)
		if err == nil && ctx.Err() != nil {
			err = ctx.Err()
		}
		if err == nil {
			err = a.updates.Download(ctx, exeAsset.URL, dest, func(done, total int64) {
				win.Update(func() {
					a.editUpdate(func(s *updateState) {
						s.progress, s.total = done, total
					})
				})
			})
		}
		if err == nil && ctx.Err() != nil {
			err = ctx.Err()
		}
		if err == nil {
			win.Update(func() { a.editUpdate(func(s *updateState) { s.phase = updatePhaseVerify }) })
			err = update.VerifySHA256(dest, want)
		}
		if err == nil && ctx.Err() != nil {
			err = ctx.Err()
		}
		if err != nil {
			win.Update(func() {
				a.resetUpdateState()
				_ = os.RemoveAll(dir)
				if errors.Is(err, context.Canceled) {
					a.toast("已取消更新", "下载已取消，未改动程序", false)
				} else {
					a.toast("更新失败", err.Error(), true)
				}
			})
			return
		}
		win.Update(func() { a.editUpdate(func(s *updateState) { s.phase = updatePhaseApply }) })
		time.Sleep(600 * time.Millisecond) // 让界面显示「校验通过，正在安装」
		win.Update(func() { a.applyDownloadedUpdate(rel, dest) })
	}()
}

// applyDownloadedUpdate 启动更新辅助进程并退出当前程序。
func (a *App) applyDownloadedUpdate(rel *update.Release, newExe string) {
	exe, err := os.Executable()
	if err != nil {
		a.resetUpdateState()
		a.toast("安装更新失败", err.Error()+"\n新版已下载到："+newExe, true)
		return
	}
	releasedAt := ""
	if !rel.CreatedAt.IsZero() {
		releasedAt = rel.CreatedAt.Format(time.RFC3339)
	}
	if err := apply.LaunchApply(newExe, exe, rel.TagName, releasedAt); err != nil {
		a.resetUpdateState()
		a.toast("安装更新失败", err.Error()+"\n新版已下载到："+newExe, true)
		return
	}
	// 辅助进程随后覆盖 exe 并重启；当前进程退出后它才能替换文件。
	mygo.App.Quit()
}

// cancelUpdate 请求取消下载，已下载部分随临时目录删除。
func (a *App) cancelUpdate() {
	if a.updateCancel == nil || a.uState.Peek().cancelling {
		return
	}
	a.editUpdate(func(s *updateState) { s.cancelling = true })
	a.updateCancel()
}

// resetUpdateState 清理下载态。先清空 phase 再关弹框，避免拒绝关闭的 Watch
// 把正在关闭的进度框重新打开。
func (a *App) resetUpdateState() {
	a.editUpdate(func(s *updateState) {
		s.phase = updatePhaseIdle
		s.cancelling = false
		s.progress, s.total = 0, 0
	})
	if a.updateCancel != nil {
		a.updateCancel()
		a.updateCancel = nil
	}
	a.updateDlgOpen.Set(false)
}

// updateProgressText 下载进度弹框状态行。
func updateProgressText(s updateState) string {
	if s.cancelling {
		return "正在取消更新…"
	}
	switch s.phase {
	case updatePhaseDownload:
		if s.total > 0 {
			return fmt.Sprintf("正在下载 %s / %s", formatBytes(s.progress), formatBytes(s.total))
		}
		return "正在下载新版安装包…"
	case updatePhaseVerify:
		return "正在校验 SHA256…"
	case updatePhaseApply:
		return "校验通过，正在关闭并安装…"
	default:
		return "准备更新…"
	}
}

// updateProgressValue 进度条取值 0~1；总量未知时用 0。
func updateProgressValue(s updateState) float64 {
	if s.total <= 0 {
		return 0
	}
	return float64(s.progress) / float64(s.total)
}
