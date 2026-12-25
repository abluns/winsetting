//go:build windows

package winapi

import (
	"bytes"
	"errors"
	"os/exec"
	"strings"
	"syscall"
	"unicode/utf8"

	"golang.org/x/sys/windows"
)

// RunHidden 运行一个控制台程序并返回解码后的输出与错误。
func RunHidden(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	text := strings.TrimSpace(DecodeConsole(out.Bytes()))
	if err != nil {
		if text != "" {
			return text, errors.New(text)
		}
		return "", err
	}
	return text, nil
}

// DecodeConsole 把控制台输出从当前 ANSI 代码页解码为 UTF-8；已经是 UTF-8 时原样返回。
func DecodeConsole(data []byte) string {
	if len(data) == 0 {
		return ""
	}
	if utf8.Valid(data) {
		return string(data)
	}
	cp := windows.GetACP()
	count, err := windows.MultiByteToWideChar(cp, 0, &data[0], int32(len(data)), nil, 0)
	if err != nil || count <= 0 {
		return string(data)
	}
	buf := make([]uint16, count)
	n, err := windows.MultiByteToWideChar(cp, 0, &data[0], int32(len(data)), &buf[0], count)
	if err != nil || n <= 0 {
		return string(data)
	}
	return windows.UTF16ToString(buf[:n])
}
