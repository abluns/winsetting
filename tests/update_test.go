//go:build windows

package tests

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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

func TestParseMirrors(t *testing.T) {
	mirrors, dropped := update.ParseMirrors("https://a.example.com/, https://b.example.com")
	if dropped != 0 || len(mirrors) != 2 || mirrors[0] != "https://a.example.com/" || mirrors[1] != "https://b.example.com/" {
		t.Fatalf("ParseMirrors = %v, dropped %d", mirrors, dropped)
	}
	// 非 HTTPS 与乱写的一律忽略；「not a url」按空白切成 3 个字段。
	mirrors, dropped = update.ParseMirrors("http://no.example.com/, not a url, ftp://x/,   ")
	if len(mirrors) != 0 || dropped != 5 {
		t.Fatalf("非法镜像应全部忽略：= %v, dropped %d", mirrors, dropped)
	}
}

func TestLatestFromSourceBase(t *testing.T) {
	relJSON := `{"tag_name":"v0.1.1226","name":"0.1.1226","created_at":"2026-12-25T00:00:00Z","assets":[{"name":"WinSetting.exe","browser_download_url":"https://github.com/x/WinSetting.exe","digest":"sha256:0000000000000000000000000000000000000000000000000000000000000000"}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/abluns/winsetting/releases/latest" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(relJSON))
	}))
	t.Cleanup(srv.Close)

	c := update.NewClient(nil)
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
	if h, ok := asset.SHA256(); !ok || h == "" {
		t.Fatal("附件 digest 应能解析出 SHA256")
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.ini")
	kv := config.ReadSettings(path)
	if len(kv) != 0 {
		t.Fatal("不存在的设置文件应返回空 map")
	}
	kv["update_source"] = "gitcode"
	kv["update_mirrors"] = "https://m1.example.com/,https://m2.example.com/"
	kv["installed_release"] = "v0.1.1225"
	if err := config.WriteSettings(path, kv); err != nil {
		t.Fatalf("WriteSettings: %v", err)
	}
	got := config.ReadSettings(path)
	for _, k := range []string{"update_source", "update_mirrors", "installed_release"} {
		if got[k] != kv[k] {
			t.Errorf("settings[%q] = %q，期望 %q", k, got[k], kv[k])
		}
	}
	// 覆盖写：删除的键不残留。
	kv["update_mirrors"] = ""
	if err := config.WriteSettings(path, kv); err != nil {
		t.Fatalf("WriteSettings: %v", err)
	}
	got = config.ReadSettings(path)
	if got["update_mirrors"] != "" {
		t.Errorf("覆盖写后 update_mirrors = %q，期望为空", got["update_mirrors"])
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("设置文件应已落盘：%v", err)
	}
}
