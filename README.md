# Nekophage

[English](README.en.md) | 简体中文

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/brand/nekophage-logo-dark.png">
  <img src="docs/assets/brand/nekophage-logo.png" alt="Nekophage" width="720">
</picture>

Nekularity 的桌面端，可用 Venera 兼容的源阅读漫画、小说和播放视频。使用 Go 和 MyGo 构建，许可证为 LGPL-3.0-or-later（附 App Store / DRM 例外）。[MyGo](https://github.com/egoist/mygo)

业务逻辑来自 [VeneraCat Core](https://github.com/laincat/VeneraCat-Core),直接编译进同一个可执行文件:不需要 FFI,不需要 cgo,也不需要单独的 Core 进程。

## 快速开始

安装 Go 1.27 或更高版本，在仓库根目录运行以下命令（Windows 使用 Git Bash）。

```sh
scripts/fetch-core.sh
go run .
```

## 发行

从 [GitHub Releases](https://github.com/laincat/Nekophage/releases/latest) 下载 Windows amd64 的 `.7z` 绿色包和同名 `.sha256`。先校验归档，再解压到可写目录（例如 `D:\Apps\Nekophage`）。没有安装包，不写注册表；便携目录可写时，`data`、`cache`、`logs`、`webview` 默认放在程序旁边。绿色包未签名，Windows 启动时可能提示；只在来源可信且校验通过后运行。本 Release 不提供 macOS 安装包。

## 文档

- [桌面功能](docs/FEATURES.md)
- [编译与打包](docs/DEVELOPMENT.md)
- [验证状态](docs/STATUS.md)

## 依赖维护

Dependabot 每周检查 Go 模块与 Actions,patch/minor 各合成一个 PR、major 单独看,**不自动合并**,配置见 `.github/dependabot.yml`。

## 许可证

LGPL-3.0-or-later,附 App Store / DRM 例外,见 [LICENSE](LICENSE);LGPL 引用的 GPL-3.0 全文见 [COPYING](COPYING)。
