//go:build windows

package winapi

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	shcneAssocChanged = 0x08000000
	shcnfIDList       = 0x0000
	shcnfFlush        = 0x1000

	createNoWindow = 0x08000000

	// eUnexpected 是 SHEmptyRecycleBin 在回收站已经为空时返回的 HRESULT。
	eUnexpected = 0x8000FFFF

	hwndBroadcast   = 0xffff
	wmSettingChange = 0x001a
	smtoAbortIfHung = 0x0002

	moveFileDelayUntilReboot = 0x00000004
)

var (
	shell32 = windows.NewLazySystemDLL("shell32.dll")
	user32  = windows.NewLazySystemDLL("user32.dll")

	procShellExecuteEx     = shell32.NewProc("ShellExecuteExW")
	procSHChangeNotify     = shell32.NewProc("SHChangeNotify")
	procSHEmptyRecycleBin  = shell32.NewProc("SHEmptyRecycleBinW")
	procSHQueryRecycleBin  = shell32.NewProc("SHQueryRecycleBinW")
	procSendMessageTimeout = user32.NewProc("SendMessageTimeoutW")
)

// shQueryRBInfo 对应 Win32 SHQUERYRBINFO。
type shQueryRBInfo struct {
	cbSize      uint32
	_           uint32
	i64Size     int64
	i64NumItems int64
}

// RecycleBinSize 返回所有驱动器回收站中的项目数与总字节数。
func RecycleBinSize() (int64, int64, error) {
	info := shQueryRBInfo{cbSize: uint32(unsafe.Sizeof(shQueryRBInfo{}))}
	r1, _, _ := procSHQueryRecycleBin.Call(0, uintptr(unsafe.Pointer(&info)))
	if uint32(r1) == eUnexpected {
		return 0, 0, nil
	}
	if hr := int32(uint32(r1)); hr < 0 {
		return 0, 0, fmt.Errorf("查询回收站失败（HRESULT 0x%08X）", uint32(hr))
	}
	return info.i64NumItems, info.i64Size, nil
}

// NotifyShellChanged 通知资源管理器刷新文件关联和右键菜单。
func NotifyShellChanged() {
	_, _, _ = procSHChangeNotify.Call(shcneAssocChanged, shcnfIDList|shcnfFlush, 0, 0)
}

// EmptyRecycleBin 清空回收站，不显示确认框、进度界面和提示音。
// 回收站已经为空时系统会返回 E_UNEXPECTED，此时按成功处理。
func EmptyRecycleBin() error {
	r1, _, _ := procSHEmptyRecycleBin.Call(0, 0, 0x1|0x2|0x4)
	if uint32(r1) == eUnexpected {
		return nil
	}
	if hr := int32(uint32(r1)); hr < 0 {
		return fmt.Errorf("清空回收站失败（HRESULT 0x%08X）", uint32(hr))
	}
	return nil
}

// ProcessIDs 返回所有指定进程名（不区分大小写）的进程号。
func ProcessIDs(name string) []uint32 {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snapshot)
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	var pids []uint32
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), name) {
			pids = append(pids, entry.ProcessID)
		}
	}
	return pids
}

// StopExplorer 结束当前用户会话中的资源管理器进程，并等待它们全部退出。
func StopExplorer() error {
	pids := ProcessIDs("explorer.exe")
	if len(pids) == 0 {
		return nil
	}
	var errs []error
	for _, pid := range pids {
		handle, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, pid)
		if err != nil {
			errs = append(errs, fmt.Errorf("打开资源管理器进程 %d 失败：%w", pid, err))
			continue
		}
		if err := windows.TerminateProcess(handle, 1); err != nil {
			errs = append(errs, fmt.Errorf("结束资源管理器进程 %d 失败：%w", pid, err))
		}
		_ = windows.CloseHandle(handle)
	}
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if len(ProcessIDs("explorer.exe")) == 0 {
			return errors.Join(errs...)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if len(ProcessIDs("explorer.exe")) > 0 {
		errs = append(errs, errors.New("等待资源管理器退出超时"))
	}
	return errors.Join(errs...)
}

// StopExplorerAndRestart 结束资源管理器并立即重新启动。
// 结束后会等待 500 毫秒，让桌面宿主释放图标缓存文件句柄。
func StopExplorerAndRestart() error {
	if err := StopExplorer(); err != nil {
		_ = StartExplorerIfNeeded()
		return err
	}
	time.Sleep(500 * time.Millisecond)
	return StartExplorerIfNeeded()
}

// StartExplorerIfNeeded 在资源管理器未运行时重新启动它。
func StartExplorerIfNeeded() error {
	if len(ProcessIDs("explorer.exe")) > 0 {
		return nil
	}
	exe := filepath.Join(os.Getenv("SystemRoot"), "explorer.exe")
	cmd := exec.Command(exe)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动资源管理器失败：%w", err)
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// ForceRemoveFile 清除文件隐藏、系统、只读属性后再删除，用于图标缓存等文件。
func ForceRemoveFile(path string) error {
	if fi, err := os.Lstat(path); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		return os.Remove(path)
	}
	if ptr, err := windows.UTF16PtrFromString(path); err == nil {
		if attrs, err := windows.GetFileAttributes(ptr); err == nil {
			attrs &^= windows.FILE_ATTRIBUTE_HIDDEN | windows.FILE_ATTRIBUTE_SYSTEM | windows.FILE_ATTRIBUTE_READONLY
			_ = windows.SetFileAttributes(ptr, attrs)
		}
	}
	return os.Remove(path)
}

// NotifyEnvironmentChanged 广播环境变量变更，使资源管理器与新启动的进程读取最新 PATH。
func NotifyEnvironmentChanged() {
	env, err := windows.UTF16PtrFromString("Environment")
	if err != nil {
		return
	}
	var result uintptr
	_, _, _ = procSendMessageTimeout.Call(
		hwndBroadcast,
		wmSettingChange,
		0,
		uintptr(unsafe.Pointer(env)),
		smtoAbortIfHung,
		5000,
		uintptr(unsafe.Pointer(&result)),
	)
}

// DeleteFileOnReboot 把被占用的文件安排到下次重启时由系统删除。
func DeleteFileOnReboot(path string) error {
	ptr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(ptr, nil, moveFileDelayUntilReboot)
}

// KnownFolder 返回系统已知文件夹的真实路径；id 为 nil 或查询失败时退回 fallback。
func KnownFolder(id *windows.KNOWNFOLDERID, fallback string) string {
	if id != nil {
		if dir, err := windows.KnownFolderPath(id, windows.KF_FLAG_DEFAULT); err == nil && dir != "" {
			return dir
		}
	}
	return fallback
}

// IsLocalFixedPath 报告绝对路径是否位于本地固定磁盘（排除 UNC、相对路径、光驱和可移动盘）。
func IsLocalFixedPath(path string) bool {
	if !filepath.IsAbs(path) {
		return false
	}
	volume := filepath.VolumeName(path)
	if len(volume) != 2 || volume[1] != ':' {
		return false
	}
	ptr, err := windows.UTF16PtrFromString(volume + `\`)
	if err != nil {
		return false
	}
	return windows.GetDriveType(ptr) == windows.DRIVE_FIXED
}
