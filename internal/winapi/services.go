//go:build windows

package winapi

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	serviceDeleteAccess = 0x00010000
	serviceQueryConfig  = 0x0001
)

// ServiceInfo 描述一个 Windows 服务。
type ServiceInfo struct {
	Name        string
	DisplayName string
	Status      string
	StartType   uint32
	StartLabel  string
	LogOnAs     string
	BinaryPath  string
	Enabled     bool
}

// ListServices 枚举所有 Win32 服务及其启动类型、登录身份和可执行文件。
func ListServices() []ServiceInfo {
	scm, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT|windows.SC_MANAGER_ENUMERATE_SERVICE)
	if err != nil {
		return nil
	}
	defer windows.CloseServiceHandle(scm)

	var infos []ServiceInfo
	buf := make([]byte, 256*1024)
	var resume uint32
	for {
		var needed, returned uint32
		err := windows.EnumServicesStatusEx(
			scm,
			windows.SC_ENUM_PROCESS_INFO,
			windows.SERVICE_WIN32,
			windows.SERVICE_STATE_ALL,
			&buf[0],
			uint32(len(buf)),
			&needed,
			&returned,
			&resume,
			nil,
		)
		if err != nil {
			if errors.Is(err, windows.ERROR_MORE_DATA) && int(needed) > len(buf) {
				buf = make([]byte, needed)
				continue
			}
			break
		}
		entries := unsafe.Slice((*windows.ENUM_SERVICE_STATUS_PROCESS)(unsafe.Pointer(&buf[0])), int(returned))
		for _, entry := range entries {
			info := ServiceInfo{
				Name:        windows.UTF16PtrToString(entry.ServiceName),
				DisplayName: windows.UTF16PtrToString(entry.DisplayName),
				Status:      serviceStateLabel(entry.ServiceStatusProcess.CurrentState),
			}
			readServiceConfig(scm, &info)
			infos = append(infos, info)
		}
		if resume == 0 || returned == 0 {
			break
		}
	}
	return infos
}

// queryServiceConfig 是 Windows QUERY_SERVICE_CONFIGW 的完整布局。
// 不能用 x/sys 的 QUERY_SERVICE_CONFIG：它缺少末尾的 Password 字段，
// 缓冲区比 SCM 期望的小，QueryServiceConfig 会报 RPC_X_BAD_STUB_DATA。
type queryServiceConfig struct {
	serviceType      uint32
	startType        uint32
	errorControl     uint32
	binaryPathName   *uint16
	loadOrderGroup   *uint16
	tagID            uint32
	dependencies     *uint16
	serviceStartName *uint16
	displayName      *uint16
	password         *uint16
}

var advapi32 = windows.NewLazySystemDLL("advapi32.dll")
var procQueryServiceConfigW = advapi32.NewProc("QueryServiceConfigW")

func readServiceConfig(scm windows.Handle, info *ServiceInfo) {
	namePtr, err := windows.UTF16PtrFromString(info.Name)
	if err != nil {
		return
	}
	handle, err := windows.OpenService(scm, namePtr, serviceQueryConfig)
	if err != nil {
		return
	}
	defer windows.CloseServiceHandle(handle)
	// 起步用小缓冲区：实测 Windows 11 上一次传入 16KB 会得到
	// RPC_X_BAD_STUB_DATA；先小后按 pcbBytesNeeded 精确重试则正常。
	buf := make([]byte, 4096)
	var needed uint32
	for attempt := 0; ; attempt++ {
		r1, _, callErr := procQueryServiceConfigW.Call(
			uintptr(handle),
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(len(buf)),
			uintptr(unsafe.Pointer(&needed)),
		)
		if r1 != 0 {
			break
		}
		if attempt < 2 && callErr == windows.ERROR_INSUFFICIENT_BUFFER && int(needed) > len(buf) && needed <= 16*1024 {
			buf = make([]byte, needed)
			continue
		}
		return
	}
	config := (*queryServiceConfig)(unsafe.Pointer(&buf[0]))
	info.StartType = config.startType
	info.StartLabel = serviceStartLabel(config.startType)
	info.Enabled = config.startType != windows.SERVICE_DISABLED
	info.BinaryPath = windows.UTF16PtrToString(config.binaryPathName)
	info.LogOnAs = windows.UTF16PtrToString(config.serviceStartName)
	if info.LogOnAs == "" {
		info.LogOnAs = "LocalSystem"
	}
}

func serviceStateLabel(state uint32) string {
	switch state {
	case windows.SERVICE_STOPPED:
		return "已停止"
	case windows.SERVICE_START_PENDING:
		return "正在启动"
	case windows.SERVICE_STOP_PENDING:
		return "正在停止"
	case windows.SERVICE_RUNNING:
		return "正在运行"
	case windows.SERVICE_CONTINUE_PENDING:
		return "正在恢复"
	case windows.SERVICE_PAUSE_PENDING:
		return "正在暂停"
	case windows.SERVICE_PAUSED:
		return "已暂停"
	}
	return fmt.Sprintf("状态 %d", state)
}

func serviceStartLabel(start uint32) string {
	switch start {
	case windows.SERVICE_BOOT_START:
		return "引导启动"
	case windows.SERVICE_SYSTEM_START:
		return "系统启动"
	case windows.SERVICE_AUTO_START:
		return "自动"
	case windows.SERVICE_DEMAND_START:
		return "手动"
	case windows.SERVICE_DISABLED:
		return "已禁用"
	}
	return fmt.Sprintf("类型 %d", start)
}

// SetServiceStartType 修改服务的启动类型。
func SetServiceStartType(name string, startType uint32) error {
	scm, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return fmt.Errorf("打开服务管理器失败：%w", err)
	}
	defer windows.CloseServiceHandle(scm)
	namePtr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	handle, err := windows.OpenService(scm, namePtr, windows.SERVICE_CHANGE_CONFIG)
	if err != nil {
		return fmt.Errorf("打开服务 %s 失败：%w", name, err)
	}
	defer windows.CloseServiceHandle(handle)
	if err := windows.ChangeServiceConfig(handle, windows.SERVICE_NO_CHANGE, startType, windows.SERVICE_NO_CHANGE, nil, nil, nil, nil, nil, nil, nil); err != nil {
		return fmt.Errorf("修改服务 %s 启动类型失败：%w", name, err)
	}
	return nil
}

// DeleteService 标记删除一个 Windows 服务。
func DeleteService(name string) error {
	scm, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return fmt.Errorf("打开服务管理器失败：%w", err)
	}
	defer windows.CloseServiceHandle(scm)
	namePtr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	handle, err := windows.OpenService(scm, namePtr, serviceDeleteAccess)
	if err != nil {
		return fmt.Errorf("打开服务 %s 失败：%w", name, err)
	}
	defer windows.CloseServiceHandle(handle)
	if err := windows.DeleteService(handle); err != nil {
		return fmt.Errorf("删除服务 %s 失败：%w", name, err)
	}
	return nil
}
