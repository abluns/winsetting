<p align="center">
  <img src="assets/icon.png" width="96" height="96" alt="WinSetting">
</p>

<h1 align="center">WinSetting</h1>

<p align="center">面向 Windows 的系统优化与清理工具，原生界面，开箱即用。</p>

<p align="center">
  <img alt="Go" src="https://img.shields.io/badge/Go-1.27.5-00ADD8?logo=go&logoColor=white">
  <img alt="Platform" src="https://img.shields.io/badge/Windows-10%20%2F%2011%20x64-0078D6?logo=windows&logoColor=white">
  <img alt="MyGo" src="https://img.shields.io/badge/UI-MyGo-4F46E5">
</p>

## 简介

WinSetting 使用 Go 与 [MyGo](https://mygo.run/zh) 原生自绘界面开发，只支持 64 位 Windows 10 / Windows 11，单实例运行。程序以管理员权限启动，集成常用系统优化、清理与启动项管理能力。

## 功能

| 模块 | 能力 |
|---|---|
| 系统优化 | 右键菜单快捷开关、快捷方式箭头、图标缓存重建、资源管理器重启 |
| 系统清理 | 按子项自定义清理，先扫描估算空间，再确认清理，结果表格展示 |
| 卸载程序 | 搜索、排序、卸载、修复、重命名与删除卸载登记 |
| 注册表清理 | 12 类常见残留扫描与修复，只处理可明确判定的无效引用 |
| 启动项 | 管理 Windows 启动项、计划任务、右键菜单与系统服务，默认聚焦当前用户项 |
| 浏览器插件 | 动态探测本机浏览器，管理 IE BHO、Chromium 扩展（含开发者模式已解压扩展）与 Firefox 扩展 |
| 软件设置 | 更新源与单个 CDN 加速地址配置，内置带 SHA256 校验的自动更新 |

## 快速开始

从 Releases 下载最新 `WinSetting.exe` 运行；如附带 `.sha256` 文件，可用于校验完整性。

首次启动会自动请求管理员权限。部分注册表修复与系统清理操作不可撤销，执行前请确认勾选项。

## 构建

环境要求：Go 1.27.5、Python 3、[rsrc](https://github.com/akavel/rsrc)。

```sh
python build.py                  # 完整检查并构建
python build.py 0.1.1226         # 指定版本号
python build.py --fix            # 构建前整理 gofmt / goimports
python build.py --skip-tests     # 跳过单元测试
python build.py --check          # 只跑检查与测试
```

构建脚本依次执行环境检查、依赖校验、代码格式检查、静态检查、单元测试与编译，自动生成图标资源、提权清单、版本信息、校验文件与更新清单。

产物位于 `dist/windows-amd64/`：

- `WinSetting.exe`
- `WinSetting.exe.sha256`
- `latest.json`（更新清单，发布 Release 时需与 exe、sha256 一并上传为附件）

版本号规则为 `大版本.小版本.月日`，例如 `0.1.1226`；同一天多次发布时追加第四段序号，例如 `0.1.1226.1`，更新检查按数字逐段比较，第四段更大会正常提示更新。

## 配置与数据

| 路径 | 说明 |
|---|---|
| `%AppData%\com.aimole.winsetting\config.toml` | 软件设置（TOML） |
| `%AppData%\com.aimole.winsetting\winsetting.log` | 程序日志 |
| `%LocalAppData%\com.aimole.winsetting` | 本地缓存 |

窗口位置与大小自动记忆。

## 开发

```sh
go test ./...
```

主要目录：

```text
main.go           程序入口：单实例、日志、更新辅助进程
internal/gui/     MyGo 原生界面与交互状态
internal/tweaks/  右键菜单、图标缓存、自定义清理
internal/uninstall/  已安装程序与卸载登记
internal/regclean/   注册表残留扫描与修复
internal/startup/    启动项、计划任务、右键菜单、服务
internal/browsers/   浏览器探测与插件管理
internal/update/     版本检查、下载与校验
internal/apply/      更新辅助进程与覆盖安装
tests/            自动化测试
```
