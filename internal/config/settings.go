package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/BurntSushi/toml"
)

// 软件设置（更新源、镜像等）的落盘重试参数。杀毒软件实时扫描、其他进程短暂
// 持有句柄都会让 open/rename 报 Access is denied，几十毫秒后即恢复。
const (
	settingWriteAttempts = 3
	settingWriteBackoff  = 50 * time.Millisecond
)

// Settings 是 WinSetting 的用户配置。键名只在 config 包内维护，界面与更新
// 辅助进程都通过 LoadSettings / SaveSettings / UpdateSettings 读写。
type Settings struct {
	UpdateSource       string
	UpdateMirror       string
	InstalledRelease   string
	InstalledReleaseAt string
	extra              map[string]any // 保留用户手工添加的未知键，避免保存时丢失
}

var knownSettingKeys = map[string]bool{
	"update_source":        true,
	"update_mirror":        true,
	"update_mirrors":       true, // 旧版多镜像字段，读取时兼容
	"installed_release":    true,
	"installed_release_at": true,
}

var settingsMu sync.Mutex

// SettingPath 返回软件配置路径：%AppData%\com.aimole.winsetting\config.toml。
func SettingPath() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.toml"), nil
}

// LoadSettings 读取 TOML 配置。文件不存在时尝试迁移同目录旧版 settings.ini；
// 均不存在返回零值与 nil。文件存在但解析失败返回错误，调用方不应静默用默认值
// 覆盖用户配置。
func LoadSettings(path string) (Settings, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if settings, ok := migrateLegacySettings(path); ok {
				return settings, nil
			}
			return Settings{}, nil
		}
		return Settings{}, err
	}
	var raw map[string]any
	if _, err := toml.Decode(string(data), &raw); err != nil {
		return Settings{}, fmt.Errorf("解析配置文件失败：%w", err)
	}
	mirror := settingString(raw, "update_mirrors")
	if _, ok := raw["update_mirror"]; ok {
		mirror = settingString(raw, "update_mirror")
	}
	settings := Settings{
		UpdateSource:       settingString(raw, "update_source"),
		UpdateMirror:       mirror,
		InstalledRelease:   settingString(raw, "installed_release"),
		InstalledReleaseAt: settingString(raw, "installed_release_at"),
	}
	for key, value := range raw {
		if knownSettingKeys[key] {
			continue
		}
		if settings.extra == nil {
			settings.extra = make(map[string]any)
		}
		settings.extra[key] = value
	}
	return settings, nil
}

// SaveSettings 把配置全量落盘为 TOML；未知键一并保留，重复生成字节稳定。
func SaveSettings(path string, settings Settings) error {
	doc := make(map[string]any, len(settings.extra)+4)
	for key, value := range settings.extra {
		doc[key] = value
	}
	doc["update_source"] = settings.UpdateSource
	doc["update_mirror"] = settings.UpdateMirror
	doc["installed_release"] = settings.InstalledRelease
	doc["installed_release_at"] = settings.InstalledReleaseAt

	var b strings.Builder
	b.WriteString("# WinSetting 配置文件（TOML，程序自动生成，可手工编辑；缺失或非法的项回退默认值）\n")
	if err := toml.NewEncoder(&b).Encode(doc); err != nil {
		return err
	}
	return writeSettingFile(path, b.String())
}

// UpdateSettings 读取最新配置、交给 fn 修改后原子写回；解析失败时直接返回错误，
// 不覆盖损坏或手工编辑有误的文件。
func UpdateSettings(path string, fn func(*Settings)) error {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	settings, err := LoadSettings(path)
	if err != nil {
		return err
	}
	fn(&settings)
	return SaveSettings(path, settings)
}

// migrateLegacySettings 把旧版 settings.ini 一次性迁移为 config.toml。
// 迁移成功后才删除旧文件；写入失败则保留旧文件，下次启动重试。
func migrateLegacySettings(path string) (Settings, bool) {
	legacy := filepath.Join(filepath.Dir(path), "settings.ini")
	data, err := os.ReadFile(legacy)
	if err != nil {
		return Settings{}, false
	}
	entries := parseLegacySettings(string(data))
	mirror := entries["update_mirror"]
	if mirror == "" {
		mirror = entries["update_mirrors"]
	}
	settings := Settings{
		UpdateSource:       entries["update_source"],
		UpdateMirror:       mirror,
		InstalledRelease:   entries["installed_release"],
		InstalledReleaseAt: entries["installed_release_at"],
	}
	if err := SaveSettings(path, settings); err != nil {
		return Settings{}, false
	}
	_ = os.Remove(legacy)
	return settings, true
}

// parseLegacySettings 解析旧版 key=value 格式；# 或 ; 开头的行是注释。
func parseLegacySettings(content string) map[string]string {
	kv := map[string]string{}
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		kv[strings.TrimSpace(key)] = strings.TrimSpace(value)
	}
	return kv
}

func settingString(raw map[string]any, key string) string {
	value, ok := raw[key]
	if !ok {
		return ""
	}
	return tomlText(value)
}

// tomlText 把 TOML 原生值还原成程序内部使用的文本。
func tomlText(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case int64:
		return fmt.Sprintf("%d", x)
	case float64:
		return fmt.Sprintf("%g", x)
	case bool:
		if x {
			return "1"
		}
		return "0"
	default:
		return fmt.Sprint(v)
	}
}

// writeSettingFile 先写同目录临时文件再原子替换，被短暂占用时按退避重试。
func writeSettingFile(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var err error
	for i := 0; i < settingWriteAttempts; i++ {
		if i > 0 {
			time.Sleep(time.Duration(i) * settingWriteBackoff)
		}
		if err = writeSettingAtomic(path, content); err == nil {
			return nil
		}
	}
	return err
}

// writeSettingAtomic 用同目录临时文件 + rename 原子替换目标：临时文件必须与
// 目标同卷才能 rename，因此建在目标目录内。
func writeSettingAtomic(path, content string) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".config-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	// rename 成功后目标已接管该文件，这里的删除是空操作；失败时清掉临时文件。
	defer os.Remove(tmp)
	if _, err := f.WriteString(content); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
