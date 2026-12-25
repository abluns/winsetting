//go:build windows

package tests

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"com.aimole/winsetting/internal/browsers"
	"com.aimole/winsetting/internal/gui"
	"com.aimole/winsetting/internal/regclean"
	"com.aimole/winsetting/internal/tweaks"
)

const (
	testOSName    = "Windows 10 (Build 20348)"
	testWinWidth  = 1000
	testWinHeight = 700
)

// testVersion 直接读取 mygo.json，版本号只需在 mygo.json 维护一处。
var testVersion = loadTestVersion()

func loadTestVersion() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "0.0.0"
	}
	data, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "mygo.json"))
	if err != nil {
		return "0.0.0"
	}
	var cfg struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil || cfg.Version == "" {
		return "0.0.0"
	}
	return cfg.Version
}

// newTestUI 用 MyGo 自带的 ui.NewTester 在无窗口环境挂载完整界面。
func newTestUI(t *testing.T) *ui.Tester {
	t.Helper()
	a := gui.New(nil, testVersion, testOSName)
	tt := ui.NewTester(a.View, testWinWidth, testWinHeight)
	t.Cleanup(tt.Close)
	return tt
}

func mustClick(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if err := tt.Click(name); err != nil {
		t.Fatalf("点击 %q 失败：%v", name, err)
	}
}

// TestHeaderFooter 校验标题、作者链接、版本号与检查更新入口。
func TestHeaderFooter(t *testing.T) {
	tt := newTestUI(t)
	for _, want := range []string{"WinSetting", "作者：", "abluns", "v" + testVersion, "检查更新"} {
		if !tt.HasText(want) {
			t.Errorf("界面缺少文本 %q", want)
		}
	}
	mustClick(t, tt, "abluns")
	urls := tt.OpenedURLs()
	if len(urls) != 1 || urls[0] != "https://www.aimole.cn" {
		t.Errorf("点击 abluns 打开的链接 = %v，期望 https://www.aimole.cn", urls)
	}
}

// TestAllTabsOpen 依次打开全部页签，确保每个面板都能正常构建（回归排序信号为 nil 的闪退）。
func TestAllTabsOpen(t *testing.T) {
	tt := newTestUI(t)
	pages := []struct {
		tab  string
		want string
	}{
		{"系统优化", "命令行快速通道"},
		{"系统清理", "自定义清理"},
		{"卸载程序", "可删除程序"},
		{"注册表清理", "缺失的共享 DLL 文件"},
		{"启动项", "计划任务"},
		{"浏览器插件", "刷新"},
		{"软件设置", "更新源"},
	}
	for _, p := range pages {
		mustClick(t, tt, p.tab)
		if !tt.HasText(p.want) {
			t.Errorf("页签 %q 应有文本 %q", p.tab, p.want)
		}
	}
	// 系统优化页合并了右键菜单与资源管理器优化。
	mustClick(t, tt, "系统优化")
	for _, want := range []string{"获取超级管理员权限", "修复“新建”右键菜单", "资源管理器与图标", "去除快捷方式箭头"} {
		if !tt.HasText(want) {
			t.Errorf("系统优化页缺少 %q", want)
		}
	}
}

// TestTabStatusHint 校验切换页签时页脚状态栏同步展示当前页说明。
func TestTabStatusHint(t *testing.T) {
	tt := newTestUI(t)
	tabs := []struct{ name, hint string }{
		{"系统优化", "系统优化 ·"},
		{"系统清理", "系统清理 ·"},
		{"卸载程序", "卸载程序 ·"},
		{"注册表清理", "注册表清理 ·"},
		{"启动项", "启动项 ·"},
		{"浏览器插件", "浏览器插件 ·"},
		{"软件设置", "软件设置 ·"},
	}
	for i, tab := range tabs {
		if i > 0 {
			mustClick(t, tt, tab.name)
		}
		tt.Frame()
		found := false
		for _, text := range tt.Texts() {
			if strings.HasPrefix(text, tab.hint) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("切换到 %q 后，页脚状态栏缺少以 %q 开头的说明", tab.name, tab.hint)
		}
	}
}

// TestCleanHasNoSoftwareGroups 确认自定义清理不再出现软件清理项。
func TestCleanHasNoSoftwareGroups(t *testing.T) {
	tt := newTestUI(t)
	mustClick(t, tt, "系统清理")
	for _, banned := range []string{"Edge Chromium", "临时 Internet 文件", "近期文档", "网络历史"} {
		if tt.HasText(banned) {
			t.Errorf("系统清理不应再出现软件清理项 %q", banned)
		}
	}
	for _, want := range []string{"清空回收站", "Windows 事件日志", "下载文件"} {
		if !tt.HasText(want) {
			t.Errorf("系统清理缺少 %q", want)
		}
	}
}

// TestCleanDefaultChecks 校验清理项默认勾选与全选联动，防止全选框挂载时抹掉部分默认勾选。
func TestCleanDefaultChecks(t *testing.T) {
	tt := newTestUI(t)
	mustClick(t, tt, "系统清理")
	tt.Frame()
	defaults := 0
	for _, group := range tweaks.CleanGroups() {
		for _, opt := range group.Options {
			if tt.Checked(opt.Label) != opt.Default {
				t.Errorf("清理项 %q 勾选 = %v，期望默认值 %v", opt.Label, tt.Checked(opt.Label), opt.Default)
			}
			if opt.Default {
				defaults++
			}
		}
	}
	if defaults == 0 {
		t.Fatal("没有默认勾选的清理项")
	}
	if tt.Checked("全选清理项") {
		t.Error("仅部分默认勾选时，“全选”复选框应未勾选")
	}
	mustClick(t, tt, "全选清理项")
	tt.Frame()
	for _, group := range tweaks.CleanGroups() {
		for _, opt := range group.Options {
			if !tt.Checked(opt.Label) {
				t.Errorf("全选后清理项 %q 应勾选", opt.Label)
			}
		}
	}
	// 全选后取消单个子项，其余子项应保持勾选，全选框应取消。
	mustClick(t, tt, "清空回收站")
	tt.Frame()
	if tt.Checked("清空回收站") {
		t.Error("取消后“清空回收站”应未勾选")
	}
	for _, group := range tweaks.CleanGroups() {
		for _, opt := range group.Options {
			if opt.ID == "system.recycle_bin" {
				continue
			}
			if !tt.Checked(opt.Label) {
				t.Errorf("取消单个子项后，%q 应保持勾选", opt.Label)
			}
		}
	}
	if tt.Checked("全选清理项") {
		t.Error("存在未勾选子项时，“全选”复选框应取消勾选")
	}
	// 重新勾选该项后全部选中，全选框应恢复勾选。
	mustClick(t, tt, "清空回收站")
	tt.Frame()
	if !tt.Checked("全选清理项") {
		t.Error("全部子项勾选后，“全选”复选框应恢复勾选")
	}
	mustClick(t, tt, "全选清理项")
	tt.Frame()
	for _, group := range tweaks.CleanGroups() {
		for _, opt := range group.Options {
			if tt.Checked(opt.Label) {
				t.Errorf("取消全选后清理项 %q 应未勾选", opt.Label)
			}
		}
	}
}

// TestCleanScanFlow 校验「先扫描、后清理」流程与勾选变化后的结果失效。
func TestCleanScanFlow(t *testing.T) {
	tt := newTestUI(t)
	mustClick(t, tt, "系统清理")
	tt.Frame()
	const cleanBtn = "清理扫描结果中的内容"
	if btn, ok := tt.AccessByRole(ui.RoleButton, cleanBtn); !ok || !btn.Disabled {
		t.Fatal("扫描前「开始清理」按钮应禁用")
	}
	if err := tt.Click("扫描所选清理项的预计可清理内容"); err != nil {
		t.Fatalf("点击「扫描」失败：%v", err)
	}
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if tt.HasText("扫描结果：") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !tt.HasText("扫描结果：") || !tt.HasText("项目数") || !tt.HasText("大小") {
		t.Fatal("扫描后未显示结果表格与汇总")
	}
	if btn, ok := tt.AccessByRole(ui.RoleButton, cleanBtn); !ok || btn.Disabled {
		t.Error("扫描后「开始清理」按钮应可用")
	}
	mustClick(t, tt, "清空回收站")
	tt.Frame()
	if btn, ok := tt.AccessByRole(ui.RoleButton, cleanBtn); !ok || !btn.Disabled {
		t.Error("勾选变化后「开始清理」按钮应重新禁用")
	}
	if tt.HasText("扫描结果：") {
		t.Error("勾选变化后应清除过期扫描结果")
	}
}

var registrySummaryPattern = regexp.MustCompile(`发现 (\d+) 项无效引用，已选 (\d+) 项`)

// registrySummary 从结果区统计文本里解析发现数与已选数。
func registrySummary(t *testing.T, tt *ui.Tester) (found, selected int, ok bool) {
	t.Helper()
	for _, text := range tt.Texts() {
		m := registrySummaryPattern.FindStringSubmatch(text)
		if m == nil {
			continue
		}
		found, _ = strconv.Atoi(m[1])
		selected, _ = strconv.Atoi(m[2])
		return found, selected, true
	}
	return 0, 0, false
}

// TestRegistryScanSelect 校验 12 个类别默认全选，以及扫描后结果区的全选复选框。
func TestRegistryScanSelect(t *testing.T) {
	tt := newTestUI(t)
	mustClick(t, tt, "注册表清理")
	for _, cat := range regclean.Categories() {
		if !tt.Checked(cat.Label) {
			t.Errorf("类别 %q 应默认勾选", cat.Label)
		}
	}
	if !tt.Checked("全选扫描类别") {
		t.Error("“全选扫描类别”复选框应默认勾选")
	}
	mustClick(t, tt, "开始扫描")
	tt.Frame()
	found, selected, ok := registrySummary(t, tt)
	if !ok {
		t.Fatalf("扫描后没有找到结果统计文本")
	}
	if found == 0 {
		t.Skip("本机未扫描到无效引用，跳过全选验证")
	}
	if selected != 0 {
		t.Errorf("扫描后初始已选 = %d，期望 0", selected)
	}
	mustClick(t, tt, "全选扫描结果")
	tt.Frame()
	if _, selected, _ = registrySummary(t, tt); selected != found {
		t.Errorf("全选后已选 = %d，期望 %d", selected, found)
	}
	if !tt.Checked("全选扫描结果") {
		t.Error("全选后复选框应保持勾选")
	}
	mustClick(t, tt, "全选扫描结果")
	tt.Frame()
	if _, selected, _ = registrySummary(t, tt); selected != 0 {
		t.Errorf("取消全选后已选 = %d，期望 0", selected)
	}
	if tt.Checked("全选扫描结果") {
		t.Error("取消全选后复选框应未勾选")
	}
}

// TestUninstallDialogs 选中一个程序后打开卸载、重命名与删除对话框并取消（不执行实际操作）。
func TestUninstallDialogs(t *testing.T) {
	tt := newTestUI(t)
	mustClick(t, tt, "卸载程序")
	tt.Frame()
	selected := false
	for _, info := range tt.AccessAll() {
		if info.Role != ui.RoleRow || info.Bounds.Empty() {
			continue
		}
		tt.ClickAt(info.Bounds.Center())
		tt.Frame()
		if btn, ok := tt.AccessByRole(ui.RoleButton, "卸载所选程序"); ok && !btn.Disabled {
			selected = true
			break
		}
	}
	if !selected {
		t.Skip("本机没有可测试的已安装程序")
	}

	mustClick(t, tt, "卸载")
	if !tt.HasText("将启动该程序自带的卸载程序") {
		t.Errorf("点击卸载后应弹出确认框")
	}
	mustClick(t, tt, "取消")
	tt.Frame()
	if tt.HasText("将启动该程序自带的卸载程序") {
		t.Errorf("点击取消后确认框应关闭")
	}

	if btn, ok := tt.AccessByRole(ui.RoleButton, "重命名所选程序"); ok && !btn.Disabled {
		mustClick(t, tt, "重命名")
		if !tt.HasText("只修改卸载登记中显示的名称，不会重命名程序文件。") {
			t.Errorf("点击重命名后应弹出重命名对话框")
		}
		mustClick(t, tt, "取消")
		tt.Frame()
	}

	if btn, ok := tt.AccessByRole(ui.RoleButton, "删除所选程序"); ok && !btn.Disabled {
		mustClick(t, tt, "删除")
		if !tt.HasText("此操作只删除控制面板中的卸载登记信息，不会删除程序文件；操作不可撤销。") {
			t.Errorf("点击删除后应弹出确认框")
		}
		mustClick(t, tt, "取消")
		tt.Frame()
	}
}

// TestBrowserTabsDetected 校验浏览器插件页只显示探测到的浏览器页签。
func TestBrowserTabsDetected(t *testing.T) {
	tt := newTestUI(t)
	mustClick(t, tt, "浏览器插件")
	for _, b := range browsers.Detect() {
		if !tt.HasText(b.Name) {
			t.Errorf("浏览器插件页缺少页签 %q", b.Name)
		}
	}
}
