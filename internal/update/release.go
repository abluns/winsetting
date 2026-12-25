// Package update 负责检查发行版（GitHub / GitCode）、下载新版程序并校验 SHA256。
// 发行版约定：附带 WinSetting.exe 与对应的 .sha256 校验文件，或附件自带 SHA256。
package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"com.aimole/winsetting/internal/params"
	"com.aimole/winsetting/internal/updatemirror"
)

var (
	// ErrNoRelease 表示仓库还没有创建发行版。
	ErrNoRelease = errors.New("仓库还没有发布版本")
	// ErrNoExecutable 表示最新发行版里没有 Windows 可执行文件。
	ErrNoExecutable = errors.New("发行版里没有 Windows 可执行文件")
	// ErrNoChecksum 表示发行版没有提供 SHA256 校验文件。
	ErrNoChecksum = errors.New("发行版缺少 SHA256 校验文件")
	// ErrSourceAuth 表示来源接口需要访问令牌。
	ErrSourceAuth = errors.New("更新源需要访问令牌")
)

// Source 是发行版托管平台。
type Source string

const (
	// SourceGitHub 是 GitHub Releases。
	SourceGitHub Source = "github"
	// SourceGitCode 是 GitCode 发行版。
	SourceGitCode Source = "gitcode"
)

// sourceSpec 描述一个来源的接口地址、查询参数与鉴权方式。
type sourceSpec struct {
	name   string
	base   string
	latest string // owner、repo 的路径模板
	query  string
	accept string
}

// sourceSpecs 按界面展示顺序排列。
var sourceSpecs = []struct {
	id   Source
	spec sourceSpec
}{
	{SourceGitHub, sourceSpec{
		name: "GitHub", base: params.GitHubAPI,
		latest: "/repos/%s/releases/latest", accept: "application/json",
	}},
	{SourceGitCode, sourceSpec{
		name: "GitCode", base: params.GitCodeAPI,
		latest: "/repos/%s/releases/latest", query: "type=latest", accept: "application/json",
	}},
}

// Sources 按界面展示顺序返回全部来源。
func Sources() []Source {
	out := make([]Source, len(sourceSpecs))
	for i, s := range sourceSpecs {
		out[i] = s.id
	}
	return out
}

// SourceName 返回来源的显示名。
func SourceName(s Source) string {
	if spec, ok := lookupSource(s); ok {
		return spec.name
	}
	return string(s)
}

// NormalizeSource 把配置里的来源名归一为已知来源，空值或未知值退回 GitHub。
func NormalizeSource(s string) Source {
	v := Source(strings.ToLower(strings.TrimSpace(s)))
	if _, ok := lookupSource(v); ok {
		return v
	}
	return SourceGitHub
}

func lookupSource(s Source) (sourceSpec, bool) {
	for _, e := range sourceSpecs {
		if e.id == s {
			return e.spec, true
		}
	}
	return sourceSpec{}, false
}

// Client 查询发行版、下载并校验更新文件。查询与下载都走同一个传输层：直连
// GitHub 无响应时依次改走镜像。
type Client struct {
	api      *http.Client
	download *http.Client
}

// NewClient 返回更新客户端；mirrors 为空则只直连。
func NewClient(mirrors []string) *Client {
	transport := updatemirror.New(mirrors)
	return &Client{
		api:      &http.Client{Timeout: params.UpdateAPITimeout, Transport: transport},
		download: &http.Client{Timeout: params.UpdateDownloadTimeout, Transport: transport},
	}
}

// ParseMirrors 解析配置里的镜像列表：逗号、换行或空白分隔，每项必须是 HTTPS
// 地址，末尾补上 "/"。返回有效列表与被忽略的项数；全部无效时列表为空（只直连）。
func ParseMirrors(s string) (mirrors []string, dropped int) {
	for _, field := range strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == '\n' || r == '\r' || r == ' ' || r == '\t'
	}) {
		u, err := url.Parse(field)
		if err != nil || u.Scheme != "https" || u.Host == "" {
			dropped++
			continue
		}
		if !strings.HasSuffix(field, "/") {
			field += "/"
		}
		mirrors = append(mirrors, field)
	}
	return mirrors, dropped
}

// Asset 是发行版里的一个附件。
// GitCode 与 GitHub 会给上传的附件带上 size 与 digest（如 sha256:...），可直接用于完整性校验。
type Asset struct {
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
	Type   string `json:"type"`
	Size   int64  `json:"size"`
	Digest string `json:"digest"`
}

// SHA256 返回附件自带的 SHA256；没有有效 digest 时返回 false。
func (a Asset) SHA256() (string, bool) {
	return parseSHA256(a.Digest)
}

// parseSHA256 解析 "sha256:..." 或裸十六进制形式的 SHA256。
func parseSHA256(v string) (string, bool) {
	d := strings.ToLower(strings.TrimSpace(v))
	d = strings.TrimSpace(strings.TrimPrefix(d, "sha256:"))
	if len(d) != 64 || !bareChecksum.MatchString(d) {
		return "", false
	}
	return d, true
}

// Release 是发行版接口返回的信息，GitHub 与 GitCode 的字段基本一致。
type Release struct {
	TagName    string    `json:"tag_name"`
	Name       string    `json:"name"`
	Body       string    `json:"body"`
	CreatedAt  time.Time `json:"created_at"`
	Prerelease bool      `json:"prerelease"`
	Assets     []Asset   `json:"assets"`
}

// LatestFromSource 从指定来源查询本仓库的最新正式发行版。仓库没有发行版时返回 ErrNoRelease。
func (c *Client) LatestFromSource(ctx context.Context, s Source) (*Release, error) {
	spec, ok := lookupSource(s)
	if !ok {
		return nil, fmt.Errorf("未知的更新源 %q", s)
	}
	return c.latestFrom(ctx, spec, spec.base)
}

// LatestFromSourceBase 与 LatestFromSource 相同，但把来源的接口地址换成 base：
// 测试用它指向本地服务器，生产代码不需要。
func (c *Client) LatestFromSourceBase(ctx context.Context, s Source, base string) (*Release, error) {
	spec, ok := lookupSource(s)
	if !ok {
		return nil, fmt.Errorf("未知的更新源 %q", s)
	}
	return c.latestFrom(ctx, spec, base)
}

func (c *Client) latestFrom(ctx context.Context, spec sourceSpec, base string) (*Release, error) {
	u := strings.TrimRight(base, "/") + fmt.Sprintf(spec.latest, params.Repo)
	if spec.query != "" {
		u += "?" + spec.query
	}
	return c.fetchLatest(ctx, u, spec)
}

// fetchLatest 请求发行版接口并解析结果。
func (c *Client) fetchLatest(ctx context.Context, u string, spec sourceSpec) (*Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	accept := spec.accept
	if accept == "" {
		accept = "application/json"
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", params.UserAgent)

	resp, err := c.api.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求发行版信息失败：%w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		msg := strings.TrimSpace(string(body))
		if resp.StatusCode == http.StatusUnauthorized {
			return nil, ErrSourceAuth
		}
		if resp.StatusCode == http.StatusNotFound ||
			(resp.StatusCode == http.StatusBadRequest && strings.Contains(strings.ToLower(msg), "release not found")) {
			return nil, ErrNoRelease
		}
		if msg != "" {
			return nil, fmt.Errorf("请求发行版信息失败：HTTP %s（%s）", resp.Status, msg)
		}
		return nil, fmt.Errorf("请求发行版信息失败：HTTP %s", resp.Status)
	}

	var rel Release
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&rel); err != nil {
		return nil, fmt.Errorf("解析发行版信息失败：%w", err)
	}
	if rel.Prerelease || strings.TrimSpace(rel.TagName) == "" {
		return nil, ErrNoRelease
	}
	return &rel, nil
}

// WindowsAsset 返回发行版里的 Windows 程序，优先选择名字含 winsetting 的 exe。
func (r *Release) WindowsAsset() (Asset, error) {
	fallback := -1
	for i, a := range r.Assets {
		if strings.EqualFold(a.Type, "source") {
			continue
		}
		name := strings.ToLower(a.Name)
		if !strings.HasSuffix(name, ".exe") {
			continue
		}
		if strings.Contains(name, "winsetting") {
			return a, nil
		}
		if fallback < 0 {
			fallback = i
		}
	}
	if fallback >= 0 {
		return r.Assets[fallback], nil
	}
	return Asset{}, ErrNoExecutable
}

// ChecksumAsset 返回与 exe 配套的 SHA256 文件，支持常见的校验文件命名。
func (r *Release) ChecksumAsset(exeName string) (Asset, error) {
	candidates := []string{
		exeName + ".sha256",
		exeName + ".sha256.txt",
		"SHA256SUMS",
		"SHA256SUMS.txt",
		"sha256sums.txt",
		"checksums.txt",
		"checksums.sha256",
	}
	for _, want := range candidates {
		for _, a := range r.Assets {
			if strings.EqualFold(a.Name, want) {
				return a, nil
			}
		}
	}
	for _, a := range r.Assets {
		if strings.HasSuffix(strings.ToLower(a.Name), ".sha256") {
			return a, nil
		}
	}
	return Asset{}, ErrNoChecksum
}

// Checksum 返回用于校验 asset 的 SHA256。优先使用附件自带的 digest，
// 没有 digest 时再下载发行版里的校验文件。
func (c *Client) Checksum(ctx context.Context, r *Release, asset Asset) (string, error) {
	if h, ok := asset.SHA256(); ok {
		return h, nil
	}
	sumAsset, err := r.ChecksumAsset(asset.Name)
	if err != nil {
		return "", err
	}
	text, err := c.FetchText(ctx, sumAsset.URL, 1<<20)
	if err != nil {
		return "", err
	}
	return ParseChecksum(text, asset.Name)
}
