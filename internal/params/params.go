// Package params 集中存放软件设置页与更新检查的可调参数。
package params

import (
	"slices"
	"strings"
	"time"
)

// 更新检查与下载。
const (
	// Repo 是发行版仓库（GitHub 与 GitCode 同名）。
	Repo = "abluns/winsetting"
	// UserAgent 是更新检查请求的 UA。
	UserAgent = "winsetting-updater/1.0"

	GitHubAPI  = "https://api.github.com"
	GitCodeAPI = "https://api.gitcode.com/api/v5"

	// UpdateCheckCooldown 两次手动检查更新的最小间隔，防止连点触发接口限流。
	UpdateCheckCooldown = 30 * time.Second
	// UpdateCheckTimeout 单次检查发行版的总时限（含镜像回退）。
	UpdateCheckTimeout = 20 * time.Second

	UpdateAPITimeout      = 20 * time.Second // 查询发行版信息
	UpdateDownloadTimeout = 30 * time.Minute // 下载新版程序与校验文件

	// MirrorTimeout 是每个镜像地址的等待上限：连接、TLS 握手与响应头合计。
	MirrorTimeout = 5 * time.Second
)

// defaultMirrors 是配置里没有写镜像时使用的镜像前缀，按顺序尝试。
// ghfast.top 下载快但不代理 api.github.com（返回 403），查发行版要靠第二个。
var defaultMirrors = []string{"https://ghfast.top/", "https://gh-proxy.com/"}

// DefaultMirrors 返回默认镜像列表的副本：调用方可以随意改写自己那一份。
func DefaultMirrors() []string { return slices.Clone(defaultMirrors) }

// githubHostSuffixes 是属于 GitHub 的主机后缀。
var githubHostSuffixes = []string{"github.com", "githubusercontent.com"}

// IsGitHubHost 判断主机是否属于 GitHub：发行版页与附件在 github.com，附件实际由
// githubusercontent.com 的存储提供，api.github.com 用来查发行版。
func IsGitHubHost(host string) bool {
	host = strings.ToLower(host)
	for _, suffix := range githubHostSuffixes {
		if host == suffix || strings.HasSuffix(host, "."+suffix) {
			return true
		}
	}
	return false
}
