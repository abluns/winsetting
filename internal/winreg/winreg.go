// Package winreg 封装注册表读写与递归删除，供业务层使用。
package winreg

import (
	"errors"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// Exists 报告注册表项是否存在。
func Exists(root registry.Key, path string) bool {
	key, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	_ = key.Close()
	return true
}

// ValueExists 报告注册表值是否存在，name 为空串表示默认值。
func ValueExists(root registry.Key, path, name string) bool {
	key, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	_, _, err = key.GetValue(name, nil)
	return err == nil
}

// GetString 读取字符串值，name 为空串表示默认值。
func GetString(root registry.Key, path, name string) (string, bool) {
	key, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return "", false
	}
	defer key.Close()
	value, _, err := key.GetStringValue(name)
	if err != nil {
		return "", false
	}
	return value, true
}

// SetString 写入字符串值，项不存在时自动创建，name 为空串表示默认值。
func SetString(root registry.Key, path, name, value string) error {
	key, _, err := registry.CreateKey(root, path, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	return key.SetStringValue(name, value)
}

// SetExpandString 写入可展开环境变量的字符串值（REG_EXPAND_SZ）。
func SetExpandString(root registry.Key, path, name, value string) error {
	key, _, err := registry.CreateKey(root, path, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	return key.SetExpandStringValue(name, value)
}

// DeleteValue 删除一个注册表值，值或项不存在时视为成功。
func DeleteValue(root registry.Key, path, name string) error {
	key, err := registry.OpenKey(root, path, registry.SET_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		return err
	}
	defer key.Close()
	if err := key.DeleteValue(name); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}

// DeleteTree 递归删除注册表项及其所有子项，项不存在时视为成功。
func DeleteTree(root registry.Key, path string) error {
	names, err := SubKeys(root, path)
	if err != nil {
		return err
	}
	for _, name := range names {
		if err := DeleteTree(root, joinPath(path, name)); err != nil {
			return err
		}
	}
	if err := registry.DeleteKey(root, path); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}

// SubKeys 返回指定项的子项名称；项不存在时返回 nil。
func SubKeys(root registry.Key, path string) ([]string, error) {
	key, err := registry.OpenKey(root, path, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	defer key.Close()
	names, err := key.ReadSubKeyNames(-1)
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return nil, err
	}
	return names, nil
}

// ValueNames 返回指定项下的值名称；项不存在时返回 nil。
func ValueNames(root registry.Key, path string) ([]string, error) {
	key, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	defer key.Close()
	names, err := key.ReadValueNames(-1)
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return nil, err
	}
	return names, nil
}

// GetMultiString 读取 REG_MULTI_SZ 值。
func GetMultiString(root registry.Key, path, name string) ([]string, bool) {
	key, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return nil, false
	}
	defer key.Close()
	value, _, err := key.GetStringsValue(name)
	if err != nil {
		return nil, false
	}
	return value, true
}

// GetDWORD 读取 32 位整数值。
func GetDWORD(root registry.Key, path, name string) (uint32, bool) {
	key, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return 0, false
	}
	defer key.Close()
	value, _, err := key.GetIntegerValue(name)
	if err != nil {
		return 0, false
	}
	return uint32(value), true
}

// GetBinary 读取二进制值。
func GetBinary(root registry.Key, path, name string) ([]byte, bool) {
	key, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return nil, false
	}
	defer key.Close()
	value, _, err := key.GetBinaryValue(name)
	if err != nil {
		return nil, false
	}
	return value, true
}

// SetDWORD 写入 32 位整数值，项不存在时自动创建。
func SetDWORD(root registry.Key, path, name string, value uint32) error {
	key, _, err := registry.CreateKey(root, path, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	return key.SetDWordValue(name, value)
}

// SetBinary 写入二进制值，项不存在时自动创建。
func SetBinary(root registry.Key, path, name string, value []byte) error {
	key, _, err := registry.CreateKey(root, path, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	return key.SetBinaryValue(name, value)
}

func joinPath(parent, child string) string {
	if parent == "" {
		return child
	}
	if strings.HasSuffix(parent, `\`) {
		return parent + child
	}
	return parent + `\` + child
}
