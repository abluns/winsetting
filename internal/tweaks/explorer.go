package tweaks

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows/registry"

	"com.aimole/winsetting/internal/config"
	"com.aimole/winsetting/internal/winapi"
	"com.aimole/winsetting/internal/winreg"
)

const (
	shellIconsUserPath    = `Software\Microsoft\Windows\CurrentVersion\Explorer\Shell Icons`
	shellIconsMachinePath = `SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer\Shell Icons`
	shortcutValue         = "29"
	// 旧版把 29 写成 imageres.dll,196，对 Windows 10 / 11 的桌面快捷方式无效。
	legacyShortcutBlank = `imageres.dll,196`
)

// shellIconSources 是 Shell Icons 的两个登记位置；本机实测 explorer 只认 HKLM。
var shellIconSources = []struct {
	root   registry.Key
	path   string
	isHKLM bool
}{
	{registry.CURRENT_USER, shellIconsUserPath, false},
	{registry.LOCAL_MACHINE, shellIconsMachinePath, true},
}

// shellMu 串行化会重启资源管理器的操作，避免两个动作互相打断。
var shellMu sync.Mutex

// IconCacheResult 是重建图标缓存的结果。
type IconCacheResult struct {
	Deleted     int // 删除的缓存文件数
	Failed      int // 删除失败的缓存文件数
	TrayCleared int // 清理的通知区域图标值数量
}

// ShortcutArrowRemoved 报告是否已通过 Shell Icons 隐藏快捷方式箭头。
// 旧版写入的 imageres.dll,196 在 Windows 10 / 11 上不生效，视为未开启。
func ShortcutArrowRemoved() bool {
	for _, src := range shellIconSources {
		value, ok := winreg.GetString(src.root, src.path, shortcutValue)
		if !ok {
			continue
		}
		value = strings.TrimSpace(strings.ToLower(value))
		if value != "" && !strings.HasSuffix(value, legacyShortcutBlank) {
			return true
		}
	}
	return false
}

// SetShortcutArrowRemoved 开启或关闭“去除快捷方式箭头”，并重建图标缓存使其立即生效。
// 实测 Windows 10 / 11 的 explorer 只读取 HKLM 下的 Shell Icons，因此开启需要管理员权限。
func SetShortcutArrowRemoved(remove bool) (IconCacheResult, error) {
	if remove {
		if !winapi.IsElevated() {
			return IconCacheResult{}, ErrNeedAdmin
		}
		ico, err := ensureBlankIcon()
		if err != nil {
			return IconCacheResult{}, fmt.Errorf("生成透明图标失败：%w", err)
		}
		if err := winreg.SetString(registry.LOCAL_MACHINE, shellIconsMachinePath, shortcutValue, ico+",0"); err != nil {
			return IconCacheResult{}, fmt.Errorf("写入快捷方式箭头设置失败：%w", err)
		}
	} else {
		for _, src := range shellIconSources {
			if src.isHKLM && !winapi.IsElevated() {
				continue
			}
			if err := winreg.DeleteValue(src.root, src.path, shortcutValue); err != nil {
				return IconCacheResult{}, fmt.Errorf("移除快捷方式箭头设置失败：%w", err)
			}
		}
	}
	return RebuildIconCache()
}

// ensureBlankIcon 生成一张 32x32 全透明图标，用于覆盖快捷方式的小箭头。
// 图标放在本程序的数据目录里，注册表的 Shell Icons 29 值指向它。
// AND 掩码必须全 1（透明）：overlay 以小尺寸绘制时会走掩码路径，
// 掩码全 0 会把透明像素画成黑色方块。
func ensureBlankIcon() (string, error) {
	dir, err := config.Dir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "blank.ico")
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	const size = 32
	andMask := ((size + 31) / 32) * 4 // 每行 4 字节，共 32 行
	image := make([]byte, 40+size*size*4+andMask*size)
	binary.LittleEndian.PutUint32(image[0:4], 40)      // biSize
	binary.LittleEndian.PutUint32(image[4:8], size)    // biWidth
	binary.LittleEndian.PutUint32(image[8:12], size*2) // biHeight（XOR + AND 两倍高）
	binary.LittleEndian.PutUint16(image[12:14], 1)     // biPlanes
	binary.LittleEndian.PutUint16(image[14:16], 32)    // biBitCount
	for i := 40 + size*size*4; i < len(image); i++ {
		image[i] = 0xff // AND 掩码全 1 = 全透明
	}
	data := make([]byte, 6+16)                    // ICONDIR + ICONDIRENTRY
	binary.LittleEndian.PutUint16(data[2:4], 1)   // 类型：图标
	binary.LittleEndian.PutUint16(data[4:6], 1)   // 图像数量
	entry := data[6:]                             // 16 字节目录项
	entry[0], entry[1] = size, size               // 宽高
	binary.LittleEndian.PutUint16(entry[4:6], 1)  // 色平面
	binary.LittleEndian.PutUint16(entry[6:8], 32) // 位深
	binary.LittleEndian.PutUint32(entry[8:12], uint32(len(image)))
	binary.LittleEndian.PutUint32(entry[12:16], 22) // 图像数据偏移
	if err := os.WriteFile(path, append(data, image...), 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// RebuildIconCache 结束资源管理器、删除图标与缩略图缓存、清空通知区域图标记录，然后重新启动资源管理器。
// 无论是否提权都必须主动拉起 explorer：部分系统关闭了 AutoRestartShell，
// 只结束进程会让桌面一直不恢复。
func RebuildIconCache() (IconCacheResult, error) {
	shellMu.Lock()
	defer shellMu.Unlock()

	var res IconCacheResult
	if err := winapi.StopExplorer(); err != nil {
		_ = winapi.StartExplorerIfNeeded()
		return res, fmt.Errorf("停止资源管理器失败：%w", err)
	}
	// 给资源管理器一点时间释放缓存文件句柄。
	time.Sleep(500 * time.Millisecond)

	res = clearIconCacheFiles()
	res.TrayCleared = clearTrayNotify()

	if err := winapi.StartExplorerIfNeeded(); err != nil {
		return res, err
	}
	return res, nil
}

// RestartExplorer 重新启动资源管理器，使右键菜单和图标更改生效。
func RestartExplorer() error {
	shellMu.Lock()
	defer shellMu.Unlock()

	return winapi.StopExplorerAndRestart()
}

func clearIconCacheFiles() IconCacheResult {
	var res IconCacheResult
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		return res
	}
	var files []string
	rootIcon := filepath.Join(local, "IconCache.db")
	if _, err := os.Stat(rootIcon); err == nil {
		files = append(files, rootIcon)
	}
	explorerDir := filepath.Join(local, "Microsoft", "Windows", "Explorer")
	entries, err := os.ReadDir(explorerDir)
	if err == nil {
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			name := strings.ToLower(entry.Name())
			if strings.HasPrefix(name, "iconcache_") || strings.HasPrefix(name, "thumbcache_") || name == "iconcache.db" {
				files = append(files, filepath.Join(explorerDir, entry.Name()))
			}
		}
	}
	for _, file := range files {
		if err := winapi.ForceRemoveFile(file); err != nil {
			time.Sleep(80 * time.Millisecond)
			if err := winapi.ForceRemoveFile(file); err != nil {
				res.Failed++
				continue
			}
		}
		res.Deleted++
	}
	return res
}

func clearTrayNotify() int {
	cleared := 0
	paths := []string{
		`Software\Microsoft\Windows\CurrentVersion\Explorer\TrayNotify`,
		`Software\Classes\Local Settings\Software\Microsoft\Windows\CurrentVersion\TrayNotify`,
	}
	for _, path := range paths {
		for _, name := range []string{"IconStreams", "PastIconsStream"} {
			if !winreg.ValueExists(registry.CURRENT_USER, path, name) {
				continue
			}
			if err := winreg.DeleteValue(registry.CURRENT_USER, path, name); err == nil {
				cleared++
			}
		}
	}
	return cleared
}
