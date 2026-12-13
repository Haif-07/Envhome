# Envora

macOS 桌面环境管家，使用 **Go + MyGo 原生 UI**。将已有开发环境、系统启动项和环境变量放在同一个窗口里管理。

当前版本：0.1.0 本地预览版。MyGo 固定为 `v1.0.0-beta.12`。

## 已实现

- 开发环境：发现 Go、Node.js、Python、Java/JDK、Rust、Cargo、Git、Homebrew、Bun、Deno 的已有安装；显示版本、命令位置和发现来源；识别标准目录和部分版本管理器目录。没有安装、卸载或版本切换功能。
- 启动项：扫描用户和全局 LaunchAgents、LaunchDaemons；区分启用、加载、运行状态；用户级 LaunchAgent 支持启停、移除备份和恢复；按需查看开发者签名。
- 登录应用：点击“读取登录应用”后通过 System Events 读取，首次可能需要允许自动化权限。当前通过系统设置添加或移除登录应用。
- 环境变量：查看当前应用进程及 Shell 文件中的赋值来源；敏感值默认遮蔽；用户可添加和修改 Envora 管理的变量与 PATH 目录。
- 变更管理：保存前预览；保留快照；回读验证；撤销时检查后续修改，避免覆盖其他程序的新配置。
- 界面：六个页面、搜索、工具表格排序、详情、可调整分栏、浅深色主题、中文输入与键盘交互。

启动与刷新仅扫描。系统配置修改只在用户确认保存或操作后执行。

## 开发与构建

需要 macOS、Go 1.27.3 或更新版本。

```sh
go tool mygo dev
go test ./...
go vet ./...
go test -race ./internal/core ./internal/desktop
go tool mygo build -skip-dmg
open build/darwin-arm64/Envora.app
```

`go run . --scan-summary` 只输出计数和时间，不输出环境变量值。

导出使用测试数据的原生界面截图：

```sh
ENVORA_SCREENSHOTS="$PWD/docs/screenshots" go test ./internal/desktop -run TestRenderNativePages -count=1
```

## 配置与生效范围

Envora 的变量与 PATH 设置保存于 `~/.config/envora/config.json`，生成 `env.zsh`，在用户的 `.zshrc` 内维护一个明确标记的 source 区块。设置了 `ZDOTDIR` 时使用该目录。原有文件内容保持不变；符号链接配置会解析到实际文件，预览显示实际修改位置。

这是交互式 zsh 终端的配置。已有终端或图形应用不会自动获取新环境，保存后需要新开终端。应用进程的 PATH 并不等于所有终端的 PATH，页面明确显示读取来源。动态 Shell 表达式只展示源码，不执行。

PATH 管理目前增加、排序或移除 Envora 自己管理的目录；已有终端路径不会被整表重写。若新目录已存在于终端 PATH 中，不重复插入。

快照位于 `~/Library/Application Support/Envora/changes`，包含配置原文，以当前用户权限保存。移除用户启动项可以从变更记录撤销；它不卸载所属应用。

## 首版边界

- 全局启动项和部分系统登录项通过系统设置管理，尚未实现管理员辅助程序。
- 登录应用读取和代码签名检查需要在真实应用中按需执行；自动化测试不触发权限弹窗。
- 系统守护进程的实时状态当前标记为待确认，不以猜测结果显示为运行中或已停止。
- 当前安装包为本机临时签名预览版，尚未进行 Developer ID 签名、公证或正式发布。
- 持久图形应用环境、复杂 Shell 脚本改写、其他系统支持留给后续版本。

## 工程结构

```text
main.go                   应用入口和只读扫描诊断
internal/core/            模型、扫描、配置、变更和启动项操作
internal/desktop/         MyGo 原生 UI
docs/                     实施方案与截图
resources/                图标与打包资源
```

测试使用临时 HOME、模拟启动项和模拟系统命令，不修改当前用户的真实 Shell 配置或第三方启动项。

参考：MyGo 官方文档；Birth 的启动项功能范围；Apple launchd 和 zsh 的作用域机制。当前启动项实现为独立 Go 实现，不依赖 Birth 应用。
