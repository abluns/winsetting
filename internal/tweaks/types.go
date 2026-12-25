// Package tweaks 提供面向 Windows 10 / 11 的系统设置操作：
// 右键菜单管理、资源管理器刷新、图标缓存与磁盘清理。
package tweaks

import "com.aimole/winsetting/internal/winapi"

// ErrNeedAdmin 表示当前操作需要管理员权限；统一转发到 winapi.ErrNeedAdmin。
var ErrNeedAdmin = winapi.ErrNeedAdmin

// newMenuCLSID 是“新建”子菜单在资源管理器中的 COM 类标识。
const newMenuCLSID = "{D969A300-E7FF-11d0-A93B-00A0C90F2719}"
