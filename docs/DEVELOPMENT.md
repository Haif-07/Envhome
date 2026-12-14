# 开发文档

Envhome 使用 Go 和 MyGo 原生 UI，macOS 平台能力通过 Swift 原生模块接入。当前支持 macOS 13+，发布包面向 Apple Silicon。

## 环境

- Go 1.27.3，版本见 `go.mod`。
- MyGo `v1.0.0-beta.12`，使用 `go tool mygo` 调用项目固定的 CLI。
- Xcode Command Line Tools，提供 Swift 编译器和 macOS SDK。

```sh
go tool mygo native check internal/systemprobe
go tool mygo dev
```

## 目录

```text
Envhome/
├── main.go                   # 原生窗口、菜单栏与应用生命周期
├── internal/
│   ├── core/                 # 扫描、统计、外部服务和本地存储
│   ├── desktop/              # 原生页面、交互及后台任务
│   └── systemprobe/          # Go 接口与 Swift 平台实现
├── resources/                # 应用与菜单栏图标
├── docs/
│   ├── GUIDE.md              # 功能、配置和数据范围
│   ├── CLASH_TRAFFIC.md      # Clash 接入及流量统计
│   ├── SCREENSHOTS.md        # 文档截图
│   ├── screenshots/          # 文档图片
│   └── development/          # 历史实施记录
└── .github/workflows/        # 持续集成
```

`build/`、`.mygo/` 和 `work/` 为本地输出，不提交。用户配置位于 `~/.config/envhome/`，不属于源码仓库。

## 验证

```sh
CGO_ENABLED=0 go test ./...
go test -race ./internal/core ./internal/desktop
go tool mygo vet .
go tool mygo native check internal/systemprobe
```

Go 测试使用临时目录和模拟服务。UI 测试通过 `ui.NewTester` 检查交互及主题；Swift 原生模块需要单独编译检查，Go 单元测试通过不代表已验证所有平台行为。

## 演示截图

```sh
ENVHOME_SCREENSHOTS="$PWD/work/previews" \
  CGO_ENABLED=0 go test ./internal/desktop -run TestRender -count=1
```

截图使用测试样例，不启动实际扫描任务。演示视图显示 `Demo Mac`；提交图片前检查所选场景与文档描述一致。文档只保留常用页面，其余预览留在 `work/`。

## 构建

```sh
go tool mygo build -skip-dmg
open build/darwin-arm64/Envhome.app
```

发布构建不包含由 `e2e` build tag 启用的自动化插件。当前包采用临时签名，未进行 Developer ID 签名或公证；更换开发构建可能触发旧钥匙串凭据的重新授权。

`internal/systemprobe/systemprobe_native.go` 和 `Systemprobe.mygo.swift` 由 MyGo 生成，修改原生接口后使用 CLI 重新生成，避免直接编辑生成文件。

## 提交修改

功能修改请说明触发场景、最终行为和验证结果。涉及界面时提供浅色或深色截图；涉及扫描、外部服务或数据存储时使用模拟输入验证。不要提交本机配置、连接密钥、工作日志或构建产物。

历史实现说明见 [development](development/README.md)，当前使用行为以[使用指南](GUIDE.md)为准。
