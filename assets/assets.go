// Package assets 嵌入界面使用的图片资源。
package assets

import _ "embed"

// IconPNG 是程序与界面标题共用的蓝色齿轮图标。
//
//go:embed icon.png
var IconPNG []byte
