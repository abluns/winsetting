//go:build windows

// WinSetting：使用 Go + MyGo 原生 UI（自绘组件，不使用 WebView），
// 仅支持 Windows 10 / Windows 11。
package main

import (
	"os"
	"path/filepath"

	"github.com/egoist/mygo"

	"com.aimole/winsetting/internal/apply"
	"com.aimole/winsetting/internal/config"
	"com.aimole/winsetting/internal/gui"
	"com.aimole/winsetting/internal/winapi"
)

func main() {
	// 更新辅助进程：等待主程序退出后覆盖 exe 并重启。必须在界面初始化前处理。
	if len(os.Args) > 1 && os.Args[1] == apply.ApplyFlag {
		os.Exit(apply.RunApplyHelper(os.Args[1:]))
	}
	mygo.App.SetName("WinSetting")
	if err := winapi.CheckSupported(); err != nil {
		winapi.MessageBox("WinSetting", err.Error(), true)
		return
	}
	redirectPaths()
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	logger, closeLog := config.OpenLog(mygo.App.Version())
	defer closeLog()

	a := gui.New(logger, mygo.App.Version(), winapi.CurrentVersion().String())
	mygo.App.OnSecondInstance(func([]string, string) { a.Focus() })
	mygo.App.WhenReady(a.Attach)
	if err := mygo.App.Run(); err != nil {
		if logger != nil {
			logger.Printf("退出：%v", err)
		}
		winapi.MessageBox("WinSetting", "程序运行失败："+err.Error(), true)
	}
}

// redirectPaths 把 MyGo 的日志、数据和缓存目录改到英文目录名下，
// 避免在 Roaming 里生成中文文件夹。
func redirectPaths() {
	if dir, err := config.Dir(); err == nil {
		mygo.App.SetPath(mygo.PathUserData, dir)
		logs := filepath.Join(dir, "logs")
		_ = os.MkdirAll(logs, 0o755)
		mygo.App.SetPath(mygo.PathLogs, logs)
	}
	if dir, err := config.CacheDir(); err == nil {
		mygo.App.SetPath(mygo.PathCache, dir)
	}
}
