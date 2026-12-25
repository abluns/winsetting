// Package config 管理本程序的目录与日志文件。
package config

import (
	"log"
	"os"
	"path/filepath"
)

const (
	// DirName 是 AppData 下的配置目录名，用反向域名避免歧义与冲突。
	DirName = "com.aimole.winsetting"
	// appDisplayName 用在日志内容里。
	appDisplayName = "WinSetting"
)

// Dir 返回用户数据目录：%AppData%\com.aimole.winsetting。
func Dir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, DirName), nil
}

// CacheDir 返回缓存目录：%LocalAppData%\com.aimole.winsetting。
func CacheDir() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, DirName), nil
}

// OpenLog 以追加方式打开 winsetting.log，打不开时返回空日志器。
func OpenLog(version string) (*log.Logger, func()) {
	dir, err := Dir()
	if err != nil {
		return nil, func() {}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, func() {}
	}
	file, err := os.OpenFile(filepath.Join(dir, "winsetting.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, func() {}
	}
	logger := log.New(file, "", log.LstdFlags)
	logger.Printf("%s 启动，版本 %s", appDisplayName, version)
	return logger, func() { _ = file.Close() }
}
