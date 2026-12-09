# Nekophage 当前状态

[English](STATUS.en.md) | 简体中文

## 架构

Nekophage 用 MyGo 绘制桌面主窗口，在单独的 WebView 中显示阅读器、网页登录和人机验证。应用把源运行、插件注册、索引解析和备份格式交给 VeneraCat Core。Go 宿主由 Core 的可选包 gohost 提供，桌面端为它配置资料目录、平台、源 API 级别、WebView 和日志。

| 组件 | 职责 |
|---|---|
| internal/core 与 internal/sourceapi | 装配共享 Go 宿主。源 API 级别为 `1.17.0`，由应用与命令行共用。`1.17.0` 没有给源新增任何接口：源运行时 Venera-Next 的 `assets/init.js` 在 v1.16.0 与 v1.17.0 逐字节相同，其中最新接口标注 `@since 1.5.0`；差别是源读到的应用版本，以及同版文档写明的阅读顺序、稳定章节 ID 与无分章作品传空章节 ID，这三条 Core 本就照做并有 `internal/sourceapi` 的用例守着（依据与复核命令见 [源 API 级别页](https://github.com/laincat/VeneraCat-Core/blob/main/docs/SOURCE-API-LEVELS.md)）。已验证范围只有三条：`photo_deck_geinou_nude` 0.1.4、`photo_deck_gravia` 0.1.4 与 `photo_deck_idol_area` 0.1.3 在 1.17.0 下匿名跑通安装、搜索、详情、章节与首图解码；其余能力未逐一验证，因此这不是完整兼容 1.17.0 的声明。源需要的接口若宿主没有，仍在实际调用处失败并给出自身错误。 |
| Core 的 gohost | HTTP、源分区 Cookie、JSON 数据与设置、漫画调用、源安装和记录持久化。 |
| internal/browser | 桌面 WebView 的串行会话、Cookie 读取与验证交接。 |
| internal/collections | 同一资料会话共用一个合集管理器。缓存、订阅刷新和兼容性判断保留于桌面端。 |
| internal/archive、internal/shelf 与 internal/searches | 备份的无界面应用与导出、书架和搜索历史。 |
| internal/player 与 internal/reader | 通过宿主取图片和内容，提供阅读器桥、媒体代理、逐会话取消、Range 和本地播放状态。 |
| internal/services 与 internal/magpie | 桌面服务凭据和 Magpie 本机接入。服务普通值由 Core 的包外存储管理。 |
| internal/portable 与 scripts | 便携资料位置、旧资料迁移、Core 检出、检查和发行打包。 |

## 已接入的功能

- 漫画源支持 URL、文本与文件安装和漫画索引更新。搜索、分类、浏览、详情、章节、图片回调、标签、评论与收藏按源声明开放。
- 阅读器与原生图片入口共用宿主取图，兼容协议相对地址和签名 URL，限制可访问的协议。阅读进度沿用资料会话的书架文件，重复进度跳过写入。
- 登录与验证先从当前 WebView 取得 Cookie，再提交到源分区。HTTP 按每一跳重新匹配 Cookie。持久 Cookie 发生变化才写盘，会话 Cookie 留在内存。
- 合集支持漫画源和服务包，安装前验证摘要及声明身份。退订只移除订阅，保留已安装条目。见 [统一源合集](SOURCE-COLLECTIONS.md)。
- 备份导入预览后可恢复源、源数据、历史、书架、图片收藏、搜索历史和明确选择的 Cookie。导出携带漫画源、源数据、设置与搜索历史。Cookie 恢复只写入对应已安装源的分区。导出不含 Cookie。
- 本地媒体代理为视频提供逐请求头与分区 Cookie、HLS 清单处理和关闭取消。字幕与播放的范围见 [视频播放](VIDEO-PLAYBACK.md)。
- Windows 便携版在程序目录存放资料，打包和更新保留可独立运行的发行入口。见 [项目说明](../README.md)。

## 验证入口

| 命令 | 覆盖场景 |
|---|---|
| `sh scripts/check.sh` | 代码格式、实际链接的 Core 检出、vet、race 与双语文档；`.github/workflows/ci.yml` 在每次 push 与 PR 时于 Windows 和 macOS 上运行同一套检查。 |
| `sh scripts/macos-run.sh` | macOS 实跑:从源码构建并启动 app、真实 WebView 阅读器解码、冷/预建续读计时、无窗口 Core 图片管道与资料写入回读;CI 的 `macos-run` 作业执行它。 |
| `go test github.com/laincat/veneracat-core/gohost/...` | Cookie 分区与写盘、传输与转义、源安装识别及失败恢复、漫画契约。 |
| `sh scripts/desktop-probes.sh` | WebView 登录、验证与关闭、真实解码、读写书架、播放器与字幕；章节列表两端的上/下一话边界（首章无上一话、末章无下一话且不离开本章）。需真实窗口。 |
| `sh scripts/reader-probe.sh` 与 `--layout` | 默认使用回环章节。通过解码页数和双页位置验收。 |
| `sh scripts/login-probe.sh` | 正常、超时、回调失败、迟到 Cookie 和关窗。 |
| `go run ./cmd/verifycheck browser -mode clear` 或 `-mode dismiss` | 验证窗口的 Cookie、User-Agent 和关闭行为。 |
| `go run ./cmd/videocheck subtitles` | 活动字幕及关闭选择的保存和重开。 |
| `go run ./cmd/importcheck -file ARCHIVE -dir PROFILE -apply` | 在指定资料目录运行与 UI 相同的备份应用；恢复 Cookie 另加 `-cookies`。 |
| `sh scripts/live-contracts.sh` | 使用 `NK_OFFICIAL_SRC` 提供外部源，覆盖版本门槛、Cookie 交接、登出、回调与标签。 |
| `sh scripts/live-sources.sh` 或 `sh scripts/live-sources.sh browse` | 使用 `NK_LIVE_DIR` 跑实站阅读或浏览。用 `NK_LIVE_REPEAT` 增加采样。 |
| `powershell -File scripts/windows-caption-check.ps1` | 用注入的真实鼠标键盘驱动自绘标题栏：拖拽、双击最大化与还原、三个系统键、右下缩放、键入落到内容；需真实桌面与真实输入。 |
| `powershell -File scripts/retry-click.ps1` | 详情页首读失败后，用真实鼠标点「重试」，看页面是否回来；坐标随布局变，需真实桌面。 |

`desktop-probes.sh`、`windows-caption-check.ps1` 与 `retry-click.ps1` 都要真实桌面和真实输入，不进无头 CI；无显示器跑的仍是 `sh scripts/check.sh`（以及 macOS 作业里的 `scripts/macos-run.sh`）。

发行入口为 `scripts/package-windows.py` 和 `scripts/package-macos.sh`。用 `scripts/fetch-core.sh` 同步 Core，或传本地检出路径。Windows 只发绿色便携版：一条命令出一个 7z（加对应 `.sha256`），解压即用，不提供安装包，不产 zip。生成的版本戳可通过 `Nekophage -version` 回读。

## 桌面行为与截图证据

桌面窗口用 MyGo `v1.0.0-beta.8`（PR #15）。同一夹具（`cmd/uicheck` 与仓库回环源）在两版各拍一遍：浏览、搜索结果、详情、阅读窗页面、设置页与阅读窗整窗逐字节相同；书架只有 44 像素不同，是相对时间「3 分钟前」与「4 分钟前」的数字。排版、字体与滚动偏移没有变化。

- **获焦与失焦要分开拍。** 窗口失焦时 MyGo 把主按钮从强调色填充改成 `primaryFadedStyle` 的描边样式，标题栏字形同时变暗，这是 Windows 应有的样子。beta.6 失焦后不重绘，同一屏在 beta.6 里仍亮着；beta.8 会重绘。比较两个版本时，获焦一张、失焦一张，不能拿一张比另一张。
- **中文输入法端到端已验证**（2026-12-09，Windows 微软拼音）：`nihao` 组合成 `nǐhǎo`（带下划线）→ 空格选词得 `你好` → 回车搜索，标题变「搜索: 你好」、最近搜索出现「你好」。候选窗（`Microsoft.IME.UIManager.CandidateWindow.Host`，625×70）在屏幕 `1746,396`，正好在输入框（约 `1681..1870 × 366..401`）下方。C8 的「IME 端到端待确认」据此关闭；候选窗位置与 beta.6 相同，beta.8 新增的是组合文本进入 `ObserveInput` 事件流。
- **滚轮不倒退**（beta.8 回归）：60 条书架长列表，12 次快速滚轮（每次 2 格、间隔 60ms）加惯性尾巴，25 帧逐帧位移 `156 192 215 181 199 198 179 216 199 189 188 216 | 0 0 0 0 0 0 0 0`（像素，正为向上），没有一次回退。
- **标题栏**在 beta.8 上仍可被真实输入驱动：`scripts/windows-caption-check.ps1` 七项全 PASS。

截图、逐帧图、md5 表与测量脚本在 `E:/Code/local-reports/nekophage-ui-port/mygo-beta8/`（先看 `measurements.md`）。

## 待办和历史基线

- UI 重写要继续验证关闭和切源取消、后台 I/O、WebView 隔离、真实解码、源分区名与媒体关闭。
- 失焦/获焦两态目前只逐屏拍过浏览页与标题栏；其余屏按上面的规范补齐后再写进这一节。
- 平台与媒体的待验证项见 [视频播放](VIDEO-PLAYBACK.md)。签名和各平台真实窗口的结论以对应发行验证为准。
- MyGo 升级的对照截图与三项专项结论见 [MyGo 与桌面证据](#桌面行为与截图证据)；输入法与滚轮已验，输入法的组合事件流仍只能看代码与截图，不进自动化断言。
- 历史能力盘点见 [代码审核](CODE-AUDIT.md) 与 [架构审核](analysis/architecture-audit.html)。旧状态流水账可从 `git show 341cb9c:docs/STATUS.md` 找到。
