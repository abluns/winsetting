//go:build windows

package winapi

import (
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// FileVersion 描述一个可执行文件的版本资源信息。
type FileVersion struct {
	Description string
	ProductName string
	CompanyName string
	FileVersion string
}

// ReadFileVersion 读取可执行文件的版本资源；文件不存在或没有版本资源时返回空结构。
func ReadFileVersion(path string) FileVersion {
	var info FileVersion
	if path == "" {
		return info
	}
	var zero windows.Handle
	size, err := windows.GetFileVersionInfoSize(path, &zero)
	if err != nil || size == 0 {
		return info
	}
	block := make([]byte, size)
	if err := windows.GetFileVersionInfo(path, 0, size, unsafe.Pointer(&block[0])); err != nil {
		return info
	}
	lang, codepage := versionTranslation(block)
	if lang == 0 && codepage == 0 {
		lang, codepage = 0x0409, 0x04B0
	}
	query := func(name string) string {
		return queryVersionString(block, fmt.Sprintf(`\StringFileInfo\%04x%04x\%s`, lang, codepage, name))
	}
	info.Description = query("FileDescription")
	info.ProductName = query("ProductName")
	info.CompanyName = query("CompanyName")
	info.FileVersion = query("FileVersion")
	return info
}

// IsMicrosoftFile 报告文件的版本资源发行商是否为 Microsoft。
// 无版本资源或无发行商字段的文件返回 false。
func IsMicrosoftFile(path string) bool {
	company := ReadFileVersion(path).CompanyName
	if company == "" {
		return false
	}
	company = strings.ToLower(company)
	return strings.Contains(company, "microsoft") || strings.Contains(company, "微软")
}

func versionTranslation(block []byte) (uint32, uint32) {
	ptr, size, ok := queryVersionValue(block, `\VarFileInfo\Translation`)
	if !ok || size < 4 || ptr == nil {
		return 0, 0
	}
	values := unsafe.Slice((*uint16)(ptr), 2)
	return uint32(values[0]), uint32(values[1])
}

func queryVersionString(block []byte, subBlock string) string {
	ptr, size, ok := queryVersionValue(block, subBlock)
	if !ok || ptr == nil || size == 0 {
		return ""
	}
	text := windows.UTF16PtrToString((*uint16)(ptr))
	return strings.TrimSpace(text)
}

func queryVersionValue(block []byte, subBlock string) (unsafe.Pointer, uint32, bool) {
	var ptr unsafe.Pointer
	var size uint32
	if err := windows.VerQueryValue(unsafe.Pointer(&block[0]), subBlock, unsafe.Pointer(&ptr), &size); err != nil {
		return nil, 0, false
	}
	return ptr, size, true
}
