# 编译与打包

[English](DEVELOPMENT.en.md) | 简体中文

## 编译

需要 Go 1.27 或更高版本。Windows 下请在 Git Bash 中运行以下构建命令;打包入口会先核对实际 Core 检出与生成的版本戳记,拒绝有未提交改动的检出或过期戳记。

```sh
scripts/fetch-core.sh      # 把 Core 的上游 main 拉到 build/core
go build -o build/Nekophage.exe .  # Windows,产物放 build/ 中
./build/Nekophage.exe -version     # 版本、Core 提交、源 API 级别、自身提交与 Go 运行时,不开窗
go test ./...                     # 单元与端到端测试
python scripts/package-windows.py # Windows + Python 3.11+:生成并验证绿色便携 7z 包
```

macOS 可用 `go build -o build/Nekophage .` 构建本机程序。Windows 只发绿色便携版,不提供安装包:打包脚本一条命令把 7z 写到 `build/releases/`,内含可执行文件、许可证、双语使用说明、构建信息与 SHA-256;会实际解压、检查所有文件哈希与文件清单,并运行解压后程序的 `-version`。产物只有 `.7z` 与 `.7z.sha256`,不产 zip,也不产 setup.exe;它不安装应用、不写注册表、不修改用户数据,也不发布到远端。归档用 7z,解压即用,`data`、`cache`、`logs`、`webview` 四个目录就在程序旁边。

`go.mod` 用 `replace` 指向 `build/core`;Core 有了发布标签后改成普通依赖即可。Linux 上需要 GTK 3(`libgtk-3-0`),WebView 页面还需要 WebKitGTK 4.1(`libwebkit2gtk-4.1-0`);Windows 需要 WebView2 运行时(Windows 11 自带)。

### macOS 实跑证据

`.github/workflows/ci.yml` 的 `macos-run` 作业在 `macos-26` 上执行 `sh scripts/macos-run.sh`。它用 `scripts/package-macos.sh` 从当前检出构建并临时签名 `Nekophage.app`，启动真实进程并等它打印 `nekophage: Core ... ready`，在真实 WKWebView 里用回环页面打开阅读器（要求 `decoded>0`），再用 `scripts/reader-timing.sh` 量冷开与预建阅读器的等待时间，最后用 `go run ./cmd/runcheck` 跑无窗口的 Core 图片管道（含源的 `modifyImage` 旋转）、续读的本地部分与 `settings.json`/`shelf.json` 的写入、重启回读。

这里的「真实」只指本机进程实测：不是单测，也不证明签名身份、显示器、声音或真机桌面会话。`go test ./...` 仍只说明测试通过。产物在 `build/macos-run`，`SUMMARY.txt` 与各 `*.log` 标明每一项来自哪一层。

需要自己量一遍时：

```sh
sh scripts/reader-timing.sh   # 冷开与预建阅读器，同机可比
sh scripts/macos-run.sh       # 整条 macOS 证据链，只在 macOS 上跑
```

## 发布后回读

替换同名资产后,「我下载了」不等于「已生效」:`https://github.com/<owner>/<repo>/releases/download/<tag>/<文件名>` 可能在一段时间内仍返回替换前的缓存(实测 API 报的资产 digest 已是新的,同一个不带参数的 URL 拿到的还是旧包,加一个随机 query 才是新的)。操作要求:先按原 URL 下一次,拿**实际下载到的 sha256** 与 API 的 `assets[].digest` 比;不一致就是服务端缓存还没刷新,用带随机 query 的 URL 重取一次再比;两者一致后再与发布的 `.sha256` 比。用 API 的 digest 做权威值,而不是「我下载了」:

```sh
set -eu
tag=v0.3.1
asset=Nekophage-0.3.1-windows-amd64-3d359ae.7z
endpoint="repos/laincat/Nekophage/releases/tags/$tag"
url="https://github.com/laincat/Nekophage/releases/download/$tag"
work=$(mktemp -d)
cd "$work"
expected=$(gh api "$endpoint" --jq ".assets[] | select(.name == \"$asset\") | .digest")
case "$expected" in sha256:*) ;; *) exit 1 ;; esac
curl -fL "$url/$asset" -o "$asset"
if ! printf '%s  %s\n' "${expected#sha256:}" "$asset" | sha256sum -c -; then
  curl -fL "$url/$asset?v=$(date +%s)" -o "$asset"
  printf '%s  %s\n' "${expected#sha256:}" "$asset" | sha256sum -c -
fi
curl -fL "$url/$asset.sha256" -o "$asset.sha256"
sha256sum -c "$asset.sha256"
```

判据:下载到的 sha256 必须先等于 API 的 `assets[].digest`(不一致就带随机 query 重取),再等于发布的 `.sha256`;三者一致才算回读通过。只对其中两个一致时,先弄清是不是拿到了旧包,不要把它当成「已生效」。

## 目录

| 目录 | 内容 |
|---|---|
| `internal/core` | 配置桌面使用的 Core 共享 Go 宿主 `gohost`（含 Wave 4B 静漫改编桥接） |
| `internal/adapt` | 小说改编静态漫画状态机、多段断点与分镜/角色表/本地格图持久化 |
| `internal/cookies` | 按源隔离的 Cookie 罐 |
| `internal/store` | 源数据、设置与插件记录的持久化 |
| `internal/library` | 安装、更新、删除源,读取订阅索引 |
| `internal/reader` | 阅读器网页与取图服务 |
| `internal/player` | 播放页、本机媒体代理与会话生命周期 |
| `internal/browser` | 人机验证窗口 |
| `internal/archive` | 读官方 `.venera` 备份,整理成本地可应用的导入计划 |
| `internal/ui` | 主窗口:源、搜索、详情、备份导入、阅读器窗口 |
| `cmd/*` | 验证工具:界面截图(`uicheck`)、阅读器(`readercheck`)、源与人机验证(`verifycheck`)、备份导入(`importcheck`)、无窗口实跑(`runcheck`) |
| `scripts/live-sources.sh` | 一条命令对目录里每个源脚本跑一遍真实端到端用例 |

真实源与人工验证怎么做,见 [docs/STATUS.md](STATUS.md);`go run ./cmd/verifycheck --help` 会列出可用参数。
