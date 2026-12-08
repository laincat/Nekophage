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

Windows 只发绿色便携版：下载 `Nekophage-<版本>-windows-amd64-<提交>.7z`，用 7z 解压到可写的位置（例如 `D:\Apps\Nekophage`）即可，`data`、`cache`、`logs`、`webview` 四个目录就在程序旁边；没有安装包，也没有安装或卸载步骤，不写注册表。绿色版未签名，首次运行时 Windows 会拦一次，点「更多信息 → 仍要运行」放行。文件校验见同名的 `.sha256`。

## 文档

- [桌面功能](docs/FEATURES.md)
- [编译与打包](docs/DEVELOPMENT.md)
- [验证状态](docs/STATUS.md)

## 依赖维护

Dependabot 每周检查 Go 模块与 Actions,patch/minor 各合成一个 PR、major 单独看,**不自动合并**,配置见 `.github/dependabot.yml`。

## 许可证

LGPL-3.0-or-later,附 App Store / DRM 例外,见 [LICENSE](LICENSE);LGPL 引用的 GPL-3.0 全文见 [COPYING](COPYING)。
