<p align="center">
  <img src="resources/icon.png" width="100" alt="Envhome 图标">
</p>

<h1 align="center">Envhome</h1>

<p align="center">一个常驻 macOS 菜单栏的开发者工作台。</p>
<p align="center">软件耗电 · 系统状态 · 开发环境 · 本地项目 · Docker</p>

<p align="center">
  <a href="https://github.com/Haif-07/Envhome/releases">下载预览版</a> ·
  <a href="docs/GUIDE.md">使用指南</a> ·
  <a href="docs/DEVELOPMENT.md">参与开发</a> ·
  <a href="https://github.com/Haif-07/Envhome/issues">反馈问题</a>
</p>

![Envhome 浅色总览](docs/screenshots/overview-light.png)

把经常需要查看的开发与系统信息放在一起。总览支持选择模块和拖动排序；只想看 CPU，就只开启 CPU。关闭主窗口后可以继续在菜单栏查看耗电、GitHub 和 Clash 流量。

## 能做什么

| 模块 | 日常用途 |
| --- | --- |
| 自定义总览 | 自由选择卡片、拖动排序，设置显示列数 |
| 系统状态 | 独立开关 CPU、内存、磁盘、网络等指标；查看 IP、DNS、运行时间和前五进程排行 |
| 软件耗电 | 实时功率、今日与近七天的软件耗电记录，菜单栏快速查看 |
| 本地项目 | 汇总多个目录的 Git 仓库，查看分支、未提交改动和领先／落后远程提交数 |
| 开发环境 | 查看工具安装、环境变量、PATH 目录和同名命令遮盖，支持编辑确认与撤销 |
| 端口与启动项 | 区分开发端口、Docker 映射、系统代理；查看登录应用及后台服务 |
| Docker | 查看容器、端口映射和资源占用，管理镜像与构建缓存 |
| GitHub / Clash | 查看贡献、PR、Issue、Actions，以及近三天代理流量的软件／域名排行 |

开发文件磁盘统计重点关注 Go、Gradle、npm、Cargo、Xcode、Android SDK 等工具的依赖、缓存与构建产物。列表采用分组容器，支持浅色与深色模式。

## 界面预览

截图使用演示数据，设备名、项目路径及服务信息为示例。

<details>
<summary>深色总览</summary>

![深色总览](docs/screenshots/overview-dark.png)

</details>

### 本地项目

![本地项目与 Git 状态](docs/screenshots/projects.png)

### Docker

![Docker 容器与磁盘占用](docs/screenshots/docker.png)

<details>
<summary>系统状态、环境变量和菜单栏</summary>

![独立系统指标](docs/screenshots/system-light.png)

![环境变量与 PATH](docs/screenshots/environment-dark.png)

<img src="docs/screenshots/menu-energy-dark.png" width="360" alt="菜单栏耗电面板">

</details>

更多界面见[截图页](docs/SCREENSHOTS.md)。

## 安装与使用

当前版本为 **0.5.15 预览版**，支持 **macOS 13+ / Apple Silicon**。

1. 从 [Releases](https://github.com/Haif-07/Envhome/releases) 下载 macOS arm64 ZIP。
2. 解压后将 `Envhome.app` 放入「应用程序」并打开。
3. 在「设置」中选择需要的模块与系统指标，再自定义总览。

`⌥⇧Space` 可打开或隐藏主窗口。关闭窗口进入轻量模式，退出应用才停止记录。

预览包使用临时签名，尚未进行 Developer ID 签名和公证，macOS 可能要求确认打开。GitHub Token 使用钥匙串保存，旧开发构建的授权可能需要重新确认；Clash 地址与 Secret 按用户配置保存在本机配置文件中。

耗电数据是 macOS 对软件能耗的估算，部分机型可能无法提供整机功率。本地项目的领先／落后来自本机远程跟踪引用，刷新不会自动执行 `git fetch`。更多数据范围与配置说明见[使用指南](docs/GUIDE.md)。

## 从源码运行

技术栈：Go + MyGo 原生 UI，Swift 负责 macOS 系统采集、应用图标与钥匙串访问。

需要 Go **1.27.3** 和 Xcode Command Line Tools；MyGo 固定为 `v1.0.0-beta.12`。

```sh
git clone https://github.com/Haif-07/Envhome.git
cd Envhome
go tool mygo native check internal/systemprobe
go tool mygo dev
```

构建、测试和项目结构见[开发文档](docs/DEVELOPMENT.md)；版本变化见[更新记录](CHANGELOG.md)。
