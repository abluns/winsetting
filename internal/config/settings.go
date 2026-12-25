package config

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// 软件设置（更新源、镜像等）的落盘重试参数。杀毒软件实时扫描、其他进程短暂
// 持有句柄都会让 open/rename 报 Access is denied，几十毫秒后即恢复。
const (
	settingWriteAttempts = 3
	settingWriteBackoff  = 50 * time.Millisecond
)

// SettingPath 返回软件设置文件路径：%AppData%\com.aimole.winsetting\settings.ini。
func SettingPath() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "settings.ini"), nil
}

// ReadSettings 读取 key=value 形式的设置文件；# 或 ; 开头的行是注释。
// 文件不存在或解析失败按缺键处理，返回空 map 也合法。
func ReadSettings(path string) map[string]string {
	kv := map[string]string{}
	data, err := os.ReadFile(path)
	if err != nil {
		return kv
	}
	for _, line := range strings.Split(string(data), "\n") {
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

// WriteSettings 把设置全量落盘为 key=value，按键排序保证重复生成字节稳定。
func WriteSettings(path string, kv map[string]string) error {
	keys := make([]string, 0, len(kv))
	for k := range kv {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString("# WinSetting 软件设置（程序自动生成，可手工编辑；缺失或非法的项回退默认值）\n")
	for _, k := range keys {
		b.WriteString(k)
		b.WriteString("=")
		b.WriteString(kv[k])
		b.WriteString("\n")
	}
	return writeSettingFile(path, b.String())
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
	f, err := os.CreateTemp(filepath.Dir(path), ".settings-*.tmp")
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
