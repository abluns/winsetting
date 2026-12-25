package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// 软件设置（更新源、镜像等）的落盘重试参数。杀毒软件实时扫描、其他进程短暂
// 持有句柄都会让 open/rename 报 Access is denied，几十毫秒后即恢复。
const (
	settingWriteAttempts = 3
	settingWriteBackoff  = 50 * time.Millisecond
)

// SettingPath 返回软件配置路径：%AppData%\com.aimole.winsetting\config.toml。
func SettingPath() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.toml"), nil
}

// ReadSettings 读取 TOML 配置为字符串键值对。文件不存在或解析失败按缺键处理，
// 返回空 map 也合法。
func ReadSettings(path string) map[string]string {
	kv := map[string]string{}
	var raw map[string]any
	if _, err := toml.DecodeFile(path, &raw); err != nil {
		return kv
	}
	for k, v := range raw {
		kv[k] = tomlText(v)
	}
	return kv
}

// WriteSettings 把配置全量落盘为 TOML；BurntSushi/toml 对 map 按键排序，重复
// 生成的文件字节稳定。
func WriteSettings(path string, kv map[string]string) error {
	doc := make(map[string]any, len(kv))
	for k, v := range kv {
		doc[k] = v
	}
	var b strings.Builder
	b.WriteString("# WinSetting 配置文件（TOML，程序自动生成，可手工编辑；缺失或非法的项回退默认值）\n")
	if err := toml.NewEncoder(&b).Encode(doc); err != nil {
		return err
	}
	return writeSettingFile(path, b.String())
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
