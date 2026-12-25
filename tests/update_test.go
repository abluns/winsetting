//go:build windows

package tests

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"com.aimole/winsetting/internal/config"
	"com.aimole/winsetting/internal/update"
)

func TestParseVersionAndCompare(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"v0.1.1225", "0.1.1225"},
		{"0.1.1226", "0.1.1226"},
		{"release-0.2.101", "0.2.101"},
	}
	for _, c := range cases {
		v, ok := update.ParseVersion(c.in)
		if !ok || v.String() != c.want {
			t.Fatalf("ParseVersion(%q) = %q, %v", c.in, v.String(), ok)
		}
	}
	if _, ok := update.ParseVersion("dev"); ok {
		t.Fatal("dev 不应解析出版本号")
	}

	// MMDD 口径：同年内月日段直接按数字比较，1225 > 1224。
	v1224, _ := update.ParseVersion("0.1.1224")
	v1225, _ := update.ParseVersion("0.1.1225")
	v0201, _ := update.ParseVersion("0.2.101")
	if v1224.Compare(v1225) != -1 || v1225.Compare(v1224) != 1 {
		t.Fatal("月日段应按数字比较：0.1.1225 应大于 0.1.1224")
	}
	if v1225.Compare(v0201) != -1 {
		t.Fatal("小版本更大的 0.2.101 应大于 0.1.1225")
	}
	// MMDD 与三段式 X.Y.Z 混比时按位比较，前两位相同才落到月日段。
	vSemver, _ := update.ParseVersion("0.1.999")
	if v1225.Compare(vSemver) != 1 {
		t.Fatal("0.1.1225 应大于 0.1.999（第三段 1225 > 999）")
	}
}

func TestIsNewer(t *testing.T) {
	created := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	rel := func(tag string, at time.Time) *update.Release {
		return &update.Release{TagName: tag, CreatedAt: at}
	}

	if !update.IsNewer(rel("v0.1.1226", created), "0.1.1225", "", time.Time{}) {
		t.Fatal("更高版本号应提示更新")
	}
	if update.IsNewer(rel("v0.1.1224", created), "0.1.1225", "", time.Time{}) {
		t.Fatal("更低版本号不应提示更新")
	}
	// 本地构建与远程同版本时不应误报，即使远程创建时间更晚。
	if update.IsNewer(rel("v0.1.1225", created), "0.1.1225", "", time.Time{}) {
		t.Fatal("同版本本地构建不应提示更新")
	}
	// 同版本但确认从该 tag 安装过，且发行版重发（时间更晚）→ 提示。
	installedAt := created.Add(-time.Hour)
	if !update.IsNewer(rel("v0.1.1225", created), "0.1.1225", "v0.1.1225", installedAt) {
		t.Fatal("同版本重发应提示更新")
	}
	if update.IsNewer(rel("v0.1.1225", created), "0.1.1225", "v0.1.1225", created.Add(time.Hour)) {
		t.Fatal("已安装的版本不早于发行时间不应提示")
	}
}

func TestParseMirror(t *testing.T) {
	mirror, ok := update.ParseMirror(" https://a.example.com ")
	if !ok || mirror != "https://a.example.com/" {
		t.Fatalf("ParseMirror = %q, %v", mirror, ok)
	}
	if mirror, ok := update.ParseMirror("https://a.example.com/"); !ok || mirror != "https://a.example.com/" {
		t.Fatalf("带斜杠地址应保持原样：%q, %v", mirror, ok)
	}
	// 只能填一个地址：逗号或空白分隔的多个地址、非 HTTPS 地址均无效。
	for _, bad := range []string{
		"https://a.example.com/,https://b.example.com/",
		"https://a.example.com/ https://b.example.com/",
		"http://a.example.com/",
		"not a url",
		"",
		"   ",
	} {
		if mirror, ok := update.ParseMirror(bad); ok || mirror != "" {
			t.Errorf("ParseMirror(%q) = %q, %v，期望无效", bad, mirror, ok)
		}
	}
}

func TestLatestFromGitHubRedirect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/abluns/winsetting/releases/latest" {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, "/abluns/winsetting/releases/tag/v0.1.1226", http.StatusFound)
	}))
	t.Cleanup(srv.Close)

	c := update.NewClient("")
	rel, err := c.LatestFromSourceBase(t.Context(), update.SourceGitHub, srv.URL)
	if err != nil {
		t.Fatalf("LatestFromSourceBase: %v", err)
	}
	if rel.TagName != "v0.1.1226" {
		t.Fatalf("TagName = %q", rel.TagName)
	}
	asset, err := rel.WindowsAsset()
	if err != nil || asset.Name != "WinSetting.exe" {
		t.Fatalf("WindowsAsset = %v, %v", asset, err)
	}
	wantAssetURL := srv.URL + "/abluns/winsetting/releases/download/v0.1.1226/WinSetting.exe"
	if asset.URL != wantAssetURL {
		t.Fatalf("exe URL = %q，期望 %q", asset.URL, wantAssetURL)
	}
	sum, err := rel.ChecksumAsset(asset.Name)
	if err != nil || sum.URL != wantAssetURL+".sha256" {
		t.Fatalf("ChecksumAsset = %v, %v", sum, err)
	}
}

func TestLatestFromGitHubNoRelease(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)

	c := update.NewClient("")
	if _, err := c.LatestFromSourceBase(t.Context(), update.SourceGitHub, srv.URL); !errors.Is(err, update.ErrNoRelease) {
		t.Fatalf("404 应返回 ErrNoRelease，得到 %v", err)
	}
}

func TestLatestFromGitCodeAPI(t *testing.T) {
	relJSON := `{"tag_name":"v0.1.1226","name":"0.1.1226","created_at":"2026-12-25T00:00:00Z","assets":[{"name":"WinSetting.exe","browser_download_url":"https://gitcode.com/x/WinSetting.exe","digest":"sha256:0000000000000000000000000000000000000000000000000000000000000000"}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/abluns/winsetting/releases/latest" || r.URL.RawQuery != "type=latest" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(relJSON))
	}))
	t.Cleanup(srv.Close)

	c := update.NewClient("")
	rel, err := c.LatestFromSourceBase(t.Context(), update.SourceGitCode, srv.URL)
	if err != nil {
		t.Fatalf("LatestFromSourceBase: %v", err)
	}
	if rel.TagName != "v0.1.1226" {
		t.Fatalf("TagName = %q", rel.TagName)
	}
	asset, err := rel.WindowsAsset()
	if err != nil || asset.Name != "WinSetting.exe" {
		t.Fatalf("WindowsAsset = %v, %v", asset, err)
	}
	if h, ok := asset.SHA256(); !ok || h == "" {
		t.Fatal("附件 digest 应能解析出 SHA256")
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	got, err := config.LoadSettings(path)
	if err != nil {
		t.Fatalf("LoadSettings 不存在文件：%v", err)
	}
	if got.UpdateSource != "" || got.UpdateMirror != "" || got.InstalledRelease != "" || got.InstalledReleaseAt != "" {
		t.Fatalf("不存在的设置文件应返回零值，得到 %+v", got)
	}
	want := config.Settings{
		UpdateSource:       "gitcode",
		UpdateMirror:       "https://m1.example.com/",
		InstalledRelease:   "v0.1.1225",
		InstalledReleaseAt: "2026-12-25T00:00:00Z",
	}
	if err := config.SaveSettings(path, want); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	got, err = config.LoadSettings(path)
	if err != nil {
		t.Fatalf("LoadSettings: %v", err)
	}
	if got.UpdateSource != want.UpdateSource || got.UpdateMirror != want.UpdateMirror ||
		got.InstalledRelease != want.InstalledRelease || got.InstalledReleaseAt != want.InstalledReleaseAt {
		t.Fatalf("LoadSettings = %+v，期望 %+v", got, want)
	}
	// UpdateSettings 只改指定字段，其余字段与未知键保留。
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(raw, []byte("custom_key = \"keep\"\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := config.UpdateSettings(path, func(settings *config.Settings) {
		settings.UpdateMirror = ""
	}); err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}
	got, err = config.LoadSettings(path)
	if err != nil {
		t.Fatalf("LoadSettings: %v", err)
	}
	if got.UpdateMirror != "" || got.UpdateSource != "gitcode" || got.InstalledRelease != want.InstalledRelease {
		t.Fatalf("UpdateSettings 后 = %+v", got)
	}
	raw, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "custom_key") {
		t.Errorf("未知键应在保存后保留，文件内容：%s", raw)
	}
}

func TestSettingsMigratesLegacyIni(t *testing.T) {
	dir := t.TempDir()
	legacy := filepath.Join(dir, "settings.ini")
	content := "# 旧版配置\nupdate_source=gitcode\nupdate_mirrors=https://m1.example.com/\ninstalled_release=v0.1.1225\n"
	if err := os.WriteFile(legacy, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.toml")
	got, err := config.LoadSettings(path)
	if err != nil {
		t.Fatalf("LoadSettings 迁移：%v", err)
	}
	if got.UpdateSource != "gitcode" || got.UpdateMirror != "https://m1.example.com/" || got.InstalledRelease != "v0.1.1225" {
		t.Fatalf("迁移结果 = %+v", got)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("应生成 config.toml：%v", err)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Errorf("旧 settings.ini 应在迁移成功后删除，err=%v", err)
	}
}

func TestSettingsMalformedKeepsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	bad := "not valid toml = ["
	if err := os.WriteFile(path, []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := config.LoadSettings(path); err == nil {
		t.Fatal("非法 TOML 应返回错误")
	}
	if err := config.UpdateSettings(path, func(settings *config.Settings) {
		settings.UpdateSource = "gitcode"
	}); err == nil {
		t.Fatal("非法 TOML 上 UpdateSettings 应返回错误")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != bad {
		t.Errorf("解析失败时不应覆盖原文件，得到 %q", data)
	}
}
