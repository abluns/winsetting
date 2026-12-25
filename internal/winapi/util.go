//go:build windows

package winapi

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ErrNeedAdmin 表示当前操作需要管理员权限；各业务包用它统一判别并提示。
var ErrNeedAdmin = errors.New("此操作需要管理员权限，请右键程序选择「以管理员身份运行」")

const swShowNormal = 1

// LaunchCommand 按 Windows 命令行规则启动外部程序，命令可以带引号路径和参数。
// wait 为真时等待被启动进程退出再返回（用于卸载程序结束后刷新列表）。
func LaunchCommand(command string) error {
	exe, args := SplitCommand(command)
	if exe == "" {
		return fmt.Errorf("命令为空")
	}
	return ShellExecuteOpen(exe, args, "")
}

// LaunchCommandWait 启动外部程序并等待其主进程退出。
// 卸载器常会再拉起子进程后退出主进程，这里只等待最初启动的这一个进程。
func LaunchCommandWait(command string) error {
	exe, args := SplitCommand(command)
	if exe == "" {
		return fmt.Errorf("命令为空")
	}
	return ShellExecuteWait(exe, args, "")
}

// ShellExecuteOpen 用系统默认方式打开文件或启动程序。
func ShellExecuteOpen(file, args, dir string) error {
	return shellExecute(file, args, dir, false)
}

// ShellExecuteWait 用系统默认方式启动程序并等待其退出。
func ShellExecuteWait(file, args, dir string) error {
	return shellExecute(file, args, dir, true)
}

func shellExecute(file, args, dir string, wait bool) error {
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	filePtr, err := windows.UTF16PtrFromString(file)
	if err != nil {
		return err
	}
	var argsPtr *uint16
	if args != "" {
		argsPtr, err = windows.UTF16PtrFromString(args)
		if err != nil {
			return err
		}
	}
	var dirPtr *uint16
	if dir != "" {
		dirPtr, err = windows.UTF16PtrFromString(dir)
		if err != nil {
			return err
		}
	}
	flags := uint32(swShowNormal)
	if wait {
		// SEE_MASK_NOCLOSEPROCESS 让 ShellExecuteEx 返回进程句柄以便等待退出。
		flags |= 0x00000040
	}
	var execInfo shellExecuteInfo
	execInfo.cbSize = uint32(unsafe.Sizeof(execInfo))
	execInfo.fMask = flags
	execInfo.lpVerb = verb
	execInfo.lpFile = filePtr
	execInfo.lpParameters = argsPtr
	execInfo.lpDirectory = dirPtr
	execInfo.nShow = swShowNormal
	if r1, _, _ := procShellExecuteEx.Call(uintptr(unsafe.Pointer(&execInfo))); r1 == 0 {
		return fmt.Errorf("无法启动 %s（错误码 %d）", file, execInfo.hInstApp)
	}
	if wait && execInfo.hProcess != 0 {
		// 卸载器退出即认为卸载动作结束；它自己拉起的子进程（如确认页）不阻塞。
		_, _ = windows.WaitForSingleObject(execInfo.hProcess, windows.INFINITE)
		windows.CloseHandle(execInfo.hProcess)
	}
	return nil
}

// shellExecuteInfo 对应 Win32 SHELLEXECUTEINFOW 结构（仅用到字段按序声明）。
type shellExecuteInfo struct {
	cbSize       uint32
	fMask        uint32
	lpVerb       *uint16
	lpFile       *uint16
	lpParameters *uint16
	lpDirectory  *uint16
	nShow        int32
	hInstApp     uintptr
	lpIDList     uintptr
	lpClass      *uint16
	hkeyClass    uintptr
	dwHotKey     uint32
	hIconOrMon   uintptr
	hProcess     windows.Handle
}

// ExpandEnv 展开命令行里的环境变量：支持 Windows 风格的 %NAME%（注册表路径常用，
// 如 %SystemRoot%），也支持 Go 风格的 $NAME 与 ${NAME}。
func ExpandEnv(value string) string {
	return os.ExpandEnv(expandPercentEnv(value))
}

// expandPercentEnv 只展开 %NAME% 形式的环境变量，未定义的保持原文。
func expandPercentEnv(value string) string {
	var b strings.Builder
	for i := 0; i < len(value); {
		start := strings.IndexByte(value[i:], '%')
		if start < 0 {
			b.WriteString(value[i:])
			break
		}
		start += i
		end := strings.IndexByte(value[start+1:], '%')
		if end < 0 {
			b.WriteString(value[i:])
			break
		}
		end += start + 1
		name := value[start+1 : end]
		repl, ok := os.LookupEnv(name)
		if name == "" || !ok {
			b.WriteString(value[i : end+1])
			i = end + 1
			continue
		}
		b.WriteString(value[i:start])
		b.WriteString(repl)
		i = end + 1
	}
	return b.String()
}

// SplitCommand 把命令行拆成可执行文件和参数两部分，引号内的路径保持完整。
// 没有引号但路径含空格时（如 "C:\Program Files (x86)\...\uninst.exe" 的原文），
// 从右向左在空白处尝试，取第一段真实存在的文件作为可执行文件。
func SplitCommand(command string) (exe, args string) {
	command = strings.TrimSpace(command)
	if command == "" {
		return "", ""
	}
	if strings.HasPrefix(command, `"`) {
		if end := strings.Index(command[1:], `"`); end >= 0 {
			return command[1 : 1+end], strings.TrimSpace(command[end+2:])
		}
		return strings.Trim(command, `"`), ""
	}
	// 整条命令就是一个存在的文件（没有参数）。
	if info, err := os.Stat(ExpandEnv(command)); err == nil && !info.IsDir() {
		return command, ""
	}
	// 没有引号但路径含空格：从右向左在空白处尝试，取第一段真实存在的文件前缀。
	for pos := len(command) - 1; pos > 0; pos-- {
		if command[pos] != ' ' && command[pos] != '\t' {
			continue
		}
		candidate := strings.TrimSpace(command[:pos])
		if candidate == "" || !strings.ContainsAny(candidate, `\/:`) {
			continue
		}
		if info, err := os.Stat(ExpandEnv(candidate)); err == nil && !info.IsDir() {
			return candidate, strings.TrimSpace(command[pos+1:])
		}
	}
	// 文件确实不存在时按第一个可执行后缀截取完整路径，
	// 避免把 "C:\Program Files\..." 这类路径截成 "C:\Program"。
	lower := strings.ToLower(command)
	for _, ext := range []string{".exe", ".com", ".bat", ".cmd", ".msi", ".vbs", ".dll"} {
		idx := strings.Index(lower, ext)
		if idx < 0 {
			continue
		}
		end := idx + len(ext)
		if end == len(command) || command[end] == ' ' || command[end] == '\t' || command[end] == '"' {
			return command[:end], strings.TrimSpace(command[end:])
		}
	}
	if i := strings.IndexAny(command, " \t"); i >= 0 {
		return command[:i], strings.TrimSpace(command[i+1:])
	}
	return command, ""
}

// ExtractExecutable 从命令行中取出可执行文件路径，并展开环境变量。
func ExtractExecutable(command string) string {
	exe, _ := SplitCommand(command)
	if exe == "" {
		return ""
	}
	exe = ExpandEnv(strings.TrimSpace(exe))
	if !strings.ContainsAny(exe, `\/:`) {
		if found, err := lookExecutable(exe); err == nil {
			return found
		}
	}
	return exe
}

func lookExecutable(name string) (string, error) {
	candidates := []string{name}
	if !strings.ContainsAny(name, `\/`) {
		for _, dir := range filepathList(os.Getenv("PATH")) {
			candidates = append(candidates, joinPath(dir, name))
		}
		if root := os.Getenv("SystemRoot"); root != "" {
			candidates = append(candidates,
				joinPath(root, `System32\`+name),
				joinPath(root, `SysWOW64\`+name),
				joinPath(root, name),
			)
		}
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("找不到可执行文件 %s", name)
}

func filepathList(value string) []string {
	var dirs []string
	for _, dir := range strings.Split(value, ";") {
		dir = strings.Trim(strings.TrimSpace(dir), `"`)
		if dir != "" {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

func joinPath(dir, name string) string {
	if strings.HasSuffix(dir, `\`) || strings.HasSuffix(dir, `/`) {
		return dir + name
	}
	return dir + `\` + name
}

// EmptyClipboard 清空系统剪贴板。
func EmptyClipboard() error {
	user32 := windows.NewLazySystemDLL("user32.dll")
	open := user32.NewProc("OpenClipboard")
	empty := user32.NewProc("EmptyClipboard")
	closeProc := user32.NewProc("CloseClipboard")
	for i := 0; i < 8; i++ {
		if r1, _, _ := open.Call(0); r1 != 0 {
			defer closeProc.Call()
			if r2, _, _ := empty.Call(); r2 == 0 {
				return fmt.Errorf("清空剪贴板失败")
			}
			return nil
		}
		time.Sleep(40 * time.Millisecond)
	}
	return fmt.Errorf("剪贴板正被其他程序占用")
}

// FlushDNS 刷新系统 DNS 解析缓存。
func FlushDNS() error {
	proc := windows.NewLazySystemDLL("dnsapi.dll").NewProc("DnsFlushResolverCache")
	if r1, _, _ := proc.Call(); r1 == 0 {
		return fmt.Errorf("刷新 DNS 缓存失败")
	}
	return nil
}

// ClearEventLog 清空一个经典事件日志通道（Application、System、Security）。
func ClearEventLog(name string) error {
	advapi32 := windows.NewLazySystemDLL("advapi32.dll")
	open := advapi32.NewProc("OpenEventLogW")
	clear := advapi32.NewProc("ClearEventLogW")
	closeProc := advapi32.NewProc("CloseEventLog")
	namePtr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	handle, _, callErr := open.Call(0, uintptr(unsafe.Pointer(namePtr)))
	if handle == 0 {
		return fmt.Errorf("打开事件日志 %s 失败：%v", name, callErr)
	}
	defer closeProc.Call(handle)
	if r1, _, callErr := clear.Call(handle, 0); r1 == 0 {
		return fmt.Errorf("清空事件日志 %s 失败：%v", name, callErr)
	}
	return nil
}

// IndirectString 解析 "@shell32.dll,-8506" 形式的资源间接字符串，
// 用的是 shlwapi 的官方 SHLoadIndirectString；解析失败返回原文本。
func IndirectString(text string) string {
	trimmed := strings.TrimSpace(text)
	if !strings.HasPrefix(trimmed, "@") {
		return trimmed
	}
	src, err := windows.UTF16PtrFromString(trimmed)
	if err != nil {
		return trimmed
	}
	buf := make([]uint16, 512)
	proc := windows.NewLazySystemDLL("shlwapi.dll").NewProc("SHLoadIndirectString")
	r1, _, _ := proc.Call(uintptr(unsafe.Pointer(src)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0)
	if r1 != 0 {
		return trimmed
	}
	return strings.TrimSpace(windows.UTF16ToString(buf))
}
