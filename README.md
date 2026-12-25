# WinSetting

**WinSetting** 是一款面向 Windows 的系统优化与清理工具。内置系统垃圾清理、注册表清理、启动项管理（Windows 启动项 / 计划任务 / 右键菜单 / 系统服务）、浏览器插件管理与常用系统优化开关。默认只显示与当前用户相关的项目，系统自带项可通过开关切换显示（高级模式）。

用 Go 1.27.5 + [MyGo](https://mygo.run/zh) 原生 UI（自绘组件）编写，
只支持 **Windows 10 / Windows 11**（64 位），单实例运行。

## 页面与功能

| 页面 | 功能 |
|---|---|
| 系统优化 | 右键菜单：命令行快速通道、获取超级管理员权限、DLL 注册/反注册开关、修复“新建”右键菜单；资源管理器：去除快捷方式箭头（写入透明图标并重建图标缓存，需管理员权限）、重建图标缓存、重启资源管理器；页头显示系统版本与管理员状态徽章 |
| 系统清理 | 自定义清理，按子项勾选（系统 / 高级 / 下载文件）；默认只勾选回收站、临时文件、剪贴板、内存转储、CHKDSK 碎片、Windows 日志文件与 Windows 网络缓存；勾选后先「扫描」预计可清理的项目数与大小，确认后再「开始清理」，扫描与清理共用同一套规则，结果均以表格展示，勾选变化会自动作废旧结果；不再包含软件清理项 |
| 卸载程序 | 读取 HKCU / HKLM 64 位与 32 位卸载登记，显示名称、发行商、安装日期、大小、版本；支持搜索、排序、卸载、修复、重命名、删除登记；卸载等待程序自带的卸载流程结束后自动刷新列表（引导型卸载器立即返回时可用「刷新」按钮手动更新） |
| 注册表清理 | 12 个类别默认全部勾选；「软件路径」覆盖 App Paths 登记与兼容性助手 Persisted/Store 登记（程序卸载后指向不存在 exe 的残留）；扫描后结果表格支持全选复选框与修复所选；只处理可明确判定为无效的引用 |
| 启动项 | Windows（Run）、计划任务、右键菜单、Windows 服务四个页签。右键菜单只扫 File(`*`)、Directory、Drive、Folder 四类对象，COM 处理器（`shellex\ContextMenuHandlers`）与第三方静态动词（`shell\<verb>\command`、含级联子菜单）逐条列出、排除 Windows 系统内置项；支持搜索、排序、启用、禁用、删除，禁用 COM 项走系统 `Shell Extensions\Blocked` 列表，禁用静态动词写 `ProgrammaticAccessOnly` 属性，均为可逆的官方机制。计划任务默认隐藏 Windows 自带的 Microsoft 任务和以 SYSTEM 等系统账户运行的任务，只显示与当前用户相关的任务，可用「隐藏系统自带任务」开关切换显示全部（高级模式）；Windows 服务默认隐藏 svchost 宿主服务、Windows 目录下的系统服务与微软发行商的组件服务（如 Office Source Engine、Windows Media Player 网络共享），只显示用户自主安装的第三方服务，可用「隐藏系统自带服务」开关切换显示全部（高级模式） |
| 浏览器插件 | 按本机 exe 与用户数据目录**动态探测**已安装浏览器并生成页签，不写死浏览器列表；支持搜索、排序、启用、禁用、删除。Chrome / Edge / Brave / Vivaldi / Opera 与 IE 加载项支持在此启用/禁用（Chromium 系走官方 Blocklist 策略）；QQ / 搜狗 / 傲游 / 360 系分支浏览器的策略键不公开，Firefox 扩展由浏览器自身管理，这两类支持枚举与删除，启用/禁用请到浏览器扩展页操作 |
| 软件设置 | 更新源（GitHub / GitCode 分段选择）与 CDN 加速镜像（仅更新源为 GitHub 时显示，逗号分隔的 HTTPS 地址，留空用默认镜像）；配置落盘 `%AppData%\com.aimole.winsetting\config.toml`（TOML），非法值回退默认。检查更新在窗口右下角，手动触发（30 秒冷却）：查询最新发行版，发现新版本时点击确认下载，SHA256 校验通过后由更新辅助进程覆盖 exe 并重启；请求先直连 GitHub，超时自动改走镜像，镜像不代理 API 时自动跳过 |

所有“全选”均为 MyGo 原生复选框：勾选即全选，再次点击即全不选；子项变化时自动同步勾选状态。

### 界面交互

- 顶部 7 个页签为胶囊选中式（MyGo `ui.Tabs` 自绘样式），保留页签语义与切换。
- 切换页签时页脚状态栏同步显示当前页说明；操作进行中显示进度，完成后恢复当前页说明（结果同时以 toast 呈现），错误信息会保留在状态栏。

### 浏览器探测与管理

探测依据为 App Paths 与常见安装路径下的 exe 文件名，以及对应的用户数据目录；常见安装路径会按本机所有固定磁盘展开（如 `D:\Program Files\360SE\Application\360se.exe`），只有探测到的浏览器才会出现页签。

| 浏览器 | 探测到的 exe | 说明 |
|---|---|---|
| QQ浏览器 | `QQBrowser.exe` | 枚举、删除；启用/禁用请到浏览器扩展页操作 |
| 搜狗高速浏览器 | `SogouExplorer.exe` | 枚举、删除；启用/禁用请到浏览器扩展页操作 |
| 傲游浏览器 | `Maxthon.exe` | 枚举、删除；启用/禁用请到浏览器扩展页操作 |
| 360极速浏览器X | `360ChromeX.exe` | 枚举、删除；启用/禁用请到浏览器扩展页操作 |
| 360安全浏览器 | `360se.exe`（App Paths 登记名可能是 `360se6.exe`） | 枚举、删除；启用/禁用请到浏览器扩展页操作 |
| Google Chrome | `chrome.exe` | 枚举、删除；启用/禁用通过官方 `ExtensionInstallBlocklist` 策略生效 |
| Microsoft Edge | `msedge.exe` | 同上 |
| Brave / Vivaldi / Opera | `brave.exe` / `vivaldi.exe` / `opera.exe` | 同上 |
| Mozilla Firefox | `firefox.exe` | 读取各配置目录的 `extensions.json` 枚举与删除；启用/禁用请到浏览器扩展页操作 |
| Internet Explorer | 以是否注册有效 BHO 为准（过滤无 COM 注册或标记不由 IE 加载的残留项） | BHO 加载项支持启用、禁用、删除 |
| Safari | `Safari.exe` | 仅探测列出（Windows 版已停止更新，不支持扩展管理） |

Chromium 内核浏览器的插件列表只显示已安装浏览器的用户扩展：浏览器内置组件扩展（如 Chrome 网上应用店付款系统）不会列出，仅有残留 User Data 的未安装浏览器也不会列出；启用状态会同时识别浏览器登记的禁用原因，并兼容 360 极速浏览器 X 等分支写在 `360UID*_V8/Preferences` 中的状态。扩展启用/禁用通过写 `HKCU\Software\Policies\<厂商>\ExtensionInstallBlocklist` 策略实现，修改后需要完全退出并重新打开浏览器；删除扩展会删除扩展目录，请先关闭浏览器。

### 注册表清理判定规则

12 个类别：缺失的共享 DLL 文件、字体残留、启动运行项目、未使用的文件扩展名、软件路径、ActiveX 控件类标识、帮助文件、MUI 缓存、类型库、声音事件、安装程序、无效的软件。修复会删除选中的注册表值或项，不可撤销，系统级项需要管理员权限。

- 路径先展开 `%SystemRoot%` 等 `%VAR%` 与 `$VAR` 环境变量再检查文件是否存在。
- 类型库支持 `<文件路径>\<资源ID>` 的内嵌格式；位于 `%SystemRoot%` 或 `%CommonProgramFiles%` / `%CommonProgramFiles(x86)%` 下 `Microsoft Shared`、`System` 中的 Windows 内置组件（ActiveX / 类型库）不按残留清理。
- 修复遇到 `ACCESS_DENIED` 时区分提示：非管理员时提示右键以管理员身份运行，已提权时提示该项受 TrustedInstaller 保护、请忽略。
- 无引号但带空格的命令行按真实存在的完整路径解析，不会截断成 `C:\Program`。
- 扩展名默认值为 MIME 类型（如 `application/epub`）时不当作 ProgID；`App Paths` 指向安装根目录时兼容 `Application\` 子目录（360 等软件）。
- 「无效的软件」同时清理 `HKCU\Software`、`HKLM\SOFTWARE`、`HKLM\SOFTWARE\WOW6432Node` 下没有任何值或子项的空软件项；「未使用的文件扩展名」同时清理 Classes 下空白的文件关联项（保留系统类容器名称）。

## 一键构建

```sh
python build.py                  # 版本号取自 mygo.json，执行完整检查与构建
python build.py 0.1.1225         # 指定版本号（写入 exe 与校验文件）
python build.py --fix            # 先自动 gofmt/goimports 再构建
python build.py --skip-tests     # 跳过单元测试
python build.py --skip-check     # 跳过格式、静态检查与单元测试
python build.py --check          # 只跑检查与测试，不产出二进制
```

流程分 6 步：环境检查（Go 工具链、源文件、rsrc；结束正在运行的旧程序并确认产物可写）→
依赖完整性（`go mod download` / `go mod verify`）→ 代码格式（gofmt，装了 goimports 在 `--fix`
时一并整理）→ 静态检查（go vet，装了 staticcheck 也一并跑）→ 单元测试 → 构建与校验。
脚本开头执行 `os.chdir(ROOT)`，所有路径均从 `build.py` 所在目录派生，从任意工作目录调用
都不会在其他位置生成产物；交互式终端在结束前等待回车。

产物：`dist\windows-amd64\WinSetting.exe` 与 `dist\windows-amd64\WinSetting.exe.sha256`。

构建使用 `-tags=mygo_nowebview` 去掉 exe 里的 WebView2 加载代码；`build.py` 用纯标准库把
`assets/icon.png` 缩放成 16/24/32/48/64/128/256 七种尺寸的 PNG 载荷 ICO，用 `rsrc`
（自动查找 PATH、`GOPATH/bin` 与 `~/go/bin/rsrc.exe`，可用
`go install github.com/akavel/rsrc@latest` 安装）把图标与
`embed.manifest`（`requireAdministrator`、Common Controls 6、PerMonitorV2 DPI、UTF-8 代码页）
注入 exe 资源段，并将 `RT_GROUP_ICON` 的资源 ID 设为 1 以匹配 MyGo 标题栏图标加载；链接时
通过 `-X` 注入 `mygo.json` 的名称、版本与标识。中间文件 `rsrc_windows_amd64.syso` 会自动清理。

版本号规则：`大版本.小版本.月日`（例如 `0.1.1225` 表示 0.1 版、12 月 24 日构建）。

只想要裸 exe（不含图标、提权清单与版本信息）：

```sh
go build -tags=mygo_nowebview -trimpath -ldflags "-s -w -H=windowsgui" -o dist/windows-amd64/WinSetting.exe .
```

## 运行与日志

- 单实例运行：再次打开会激活已有窗口；exe 清单声明 `requireAdministrator`，双击启动即触发 UAC 提权；若程序未能获得管理员权限启动，右上角显示「权限不足」徽章，此时请关闭程序后右键选择「以管理员身份运行」。
- 用户数据：`%AppData%\com.aimole.winsetting`
- 日志：`%AppData%\com.aimole.winsetting\winsetting.log`
- MyGo 日志 / 缓存：`%AppData%\com.aimole.winsetting\logs`、`%LocalAppData%\com.aimole.winsetting`
- 窗口位置和大小由 MyGo 的 `StateKey` 记住。
- 界面页脚右侧依次显示「作者：abluns」链接（https://www.aimole.cn）、当前版本号与检查更新状态文字；点击检查更新后在页脚原地切换状态（检查中 / 已是最新版本 / 发现新版本 / 检查更新失败），已是最新时弹 toast 提示，有新版本时确认后显示下载进度弹框并可取消。

## 目录结构

```
main.go                  进程入口：版本检查、单实例、日志
assets/icon.png          程序与界面标题共用的图标（assets 包通过 go:embed 嵌入）
build.py                 一键构建
embed.manifest           提权与 DPI / UTF-8 清单
mygo.json                应用名、标识（com.aimole.winsetting）、版本、图标
internal/
  config/                AppData 目录、日志文件与软件设置读写
  params/                更新源、镜像与超时等可调参数
  winreg/                注册表原生读写、值删除、递归删除
  winapi/                Windows API：版本、权限检测、进程、服务、文件版本、快捷方式、命令执行
  tweaks/                右键菜单、图标缓存、快捷方式箭头、自定义清理与只读扫描
  uninstall/             已安装程序枚举、卸载、修复、重命名、删除登记
  regclean/              注册表残留扫描与修复
  startup/               启动项、计划任务、右键菜单处理程序、服务
  browsers/              浏览器探测与 IE BHO、Chromium 扩展、Firefox 扩展管理
  update/                GitHub / GitCode 发行版检查、下载校验（SHA256）
  updatemirror/          更新请求的镜像回退：直连 GitHub 无响应时依次改走镜像
  apply/                 覆盖安装：更新辅助进程替换 exe 并重启
  gui/                   MyGo 原生界面
tests/                   全部自动化测试（注册表、系统状态、ui.NewTester 界面交互）
```

## 测试

```sh
go test ./...
```

所有 `*_test.go` 统一放在根目录 `tests/` 下：

- `tests/registry_test.go`：注册表封装读写、删值、递归删除，空软件项的扫描与修复，以及 ActiveX 扫描跳过 Windows 内置组件测试。
- `tests/windows_test.go`：Windows 版本检查、系统状态读取不崩溃、提权检测与系统 API 对照测试。
- `tests/splitcommand_test.go`：命令行拆分（带引号、无引号含空格路径）测试。
- `tests/update_test.go`：版本号解析与比较（大版本.小版本.MMDD 口径）、更新提示判定、镜像列表解析、发行版接口解析与设置文件读写测试。
- `tests/gui_test.go`：用 `ui.NewTester` 在无窗口环境挂载完整界面，验证页脚作者链接与版本号、
  逐个打开全部页签、系统清理默认勾选与「先扫描后清理」流程、页签状态栏联动、注册表 12 类默认全选与结果区全选复选框、卸载/重命名/删除确认框、浏览器动态页签。
