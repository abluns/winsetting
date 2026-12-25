//go:build windows

package winapi

import (
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	clsidShellLink = "{00021401-0000-0000-C000-000000000046}"
	iidShellLinkW  = "{000214F9-0000-0000-C000-000000000046}"
	iidPersistFile = "{0000010b-0000-0000-C000-000000000046}"
	clsidContext   = 1 // CLSCTX_INPROC_SERVER
)

// ShortcutTarget 解析 .lnk 快捷方式的目标路径；不是有效快捷方式时返回错误。
func ShortcutTarget(path string) (string, error) {
	pathPtr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	if err := windows.CoInitializeEx(0, 0x2); err == nil {
		defer windows.CoUninitialize()
	}
	clsid, err := windows.GUIDFromString(clsidShellLink)
	if err != nil {
		return "", err
	}
	iid, err := windows.GUIDFromString(iidShellLinkW)
	if err != nil {
		return "", err
	}
	ole32 := windows.NewLazySystemDLL("ole32.dll")
	create := ole32.NewProc("CoCreateInstance")
	var link unsafe.Pointer
	hr, _, _ := create.Call(
		uintptr(unsafe.Pointer(&clsid)),
		0,
		clsidContext,
		uintptr(unsafe.Pointer(&iid)),
		uintptr(unsafe.Pointer(&link)),
	)
	if int32(uint32(hr)) < 0 || link == nil {
		return "", fmt.Errorf("创建快捷方式解析器失败（HRESULT 0x%08X）", uint32(hr))
	}
	defer comRelease(link)

	persistIID, err := windows.GUIDFromString(iidPersistFile)
	if err != nil {
		return "", err
	}
	var persist unsafe.Pointer
	hr = comCall(link, 0, uintptr(unsafe.Pointer(&persistIID)), uintptr(unsafe.Pointer(&persist)))
	if int32(uint32(hr)) < 0 || persist == nil {
		return "", fmt.Errorf("查询快捷方式文件接口失败（HRESULT 0x%08X）", uint32(hr))
	}
	defer comRelease(persist)

	hr = comCall(persist, 5, uintptr(unsafe.Pointer(pathPtr)), 0)
	if int32(uint32(hr)) < 0 {
		return "", fmt.Errorf("读取快捷方式失败（HRESULT 0x%08X）", uint32(hr))
	}
	target := make([]uint16, 1024)
	hr = comCall(link, 3, uintptr(unsafe.Pointer(&target[0])), uintptr(len(target)), 0, 0)
	if int32(uint32(hr)) < 0 {
		return "", fmt.Errorf("读取快捷方式目标失败（HRESULT 0x%08X）", uint32(hr))
	}
	return windows.UTF16ToString(target), nil
}

func comCall(obj unsafe.Pointer, index int, args ...uintptr) uintptr {
	vtbl := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(vtbl, uintptr(index)*unsafe.Sizeof(uintptr(0))))
	all := append([]uintptr{uintptr(obj)}, args...)
	r1, _, _ := syscall.SyscallN(fn, all...)
	return r1
}

func comRelease(obj unsafe.Pointer) {
	if obj != nil {
		comCall(obj, 2)
	}
}
