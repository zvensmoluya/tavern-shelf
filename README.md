<p align="center">
  <img src="brand/app-icon.png" width="96" height="96" alt="Tavern Shelf">
</p>

<h1 align="center">Tavern Shelf</h1>

<p align="center">把散落的 SillyTavern 角色卡收进一座安全、安静的私人媒体库。</p>

<p align="center">
  <a href="https://github.com/zvensmoluya/tavern-shelf/actions/workflows/ci.yml"><img src="https://github.com/zvensmoluya/tavern-shelf/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/zvensmoluya/tavern-shelf/releases/latest"><img src="https://img.shields.io/github/v/release/zvensmoluya/tavern-shelf?display_name=tag&sort=semver" alt="Latest release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/zvensmoluya/tavern-shelf" alt="MIT License"></a>
</p>

<p align="center">
  <a href="https://github.com/zvensmoluya/tavern-shelf/releases/latest">下载 Windows 版</a>
  · <a href="docs/connector-protocol-v1.md">Connector 协议</a>
  · <a href="docs/transfer-protocol-v1.md">二维码传输协议</a>
  · <a href="LICENSE">MIT License</a>
</p>

Tavern Shelf 是本地优先的角色卡资源库。把 PNG / JSON 角色卡、世界书或预设放进 Inbox，Shelf 会等待写入稳定、解析内容、按 SHA-256 去重，并把原始 Source 安全收录到 Managed Library。你也可以监视外部目录、只扫描一次，或直接拖入窗口；复制来源不会被 Shelf 修改。

它像私人唱片库，封面浏览、收藏夹、私人备注、组合筛选、完整备份与 Trash 恢复都围绕自己的内容展开。SillyTavern 可以通过独立的 [Tavern Shelf Connector 扩展](https://github.com/zvensmoluya/tavern-shelf-st-connector) 在本机双向传输单张角色卡。

当前仓库已经包含本地资源收录的完整纵向路径：

```text
Inbox -> stable-file scanner -> PNG / JSON parser -> Managed Library
      -> SQLite metadata -> categorized Library UI -> detail / source export
```

Windows 桌面入口额外提供系统托盘、关闭窗口后后台运行、单实例、静默启动参数、登录后自动启动开关和正常退出。相同的 Core 也通过独立的 headless 入口运行，方便未来部署到 Linux、NAS 或容器。

角色卡、独立世界书和预设都可以通过详情页的二维码，在同一局域网内创建一个十分钟有效的单资源传输会话。扫码端对接说明见 [Transfer Protocol v1](docs/transfer-protocol-v1.md)。

在角色详情的「更多操作 → 编辑卡片」中，可以查找并修改开场、角色设定和内嵌世界书正文，也可以追加备用开场。正文按实际换行显示行号。打开「对照原文」可以边改边看删去的原文和新写的文字，也可以跳到下一处改动。每张收藏卡单独保存一份个人修订。详情、二维码和 Connector 使用当前修订，「下载原件」始终提供收录时的文件。编辑页支持恢复作者原版。

## 创作工作台（开发版）

从主导航「创作」新建草稿，或在角色详情打开「更多操作 → 基于此卡二创」。草稿与收藏独立，删除或修改其中一份不会影响另一份。

- **二创**。支持标准 V2 / V3 角色卡。可选作者原版或已保存的个人修订，默认完整继承，也可分别勾选作者资料、封面、角色设定、世界书、开场、正则和其他扩展。原卡名、原作者及来源版本会显示在草稿的「卡片资料」里，修改署名不会覆盖来源记录。
- **仅保留文字**。用新的 V3 卡承载角色资料、设定和开场，去掉封面、正则、脚本与扩展。基础关键词与开关仍保留，无关键词的按需条目会关闭。正文中的 HTML、标签和变量按字面保留，请按需自行调整。
- **从素材库导入**。在「设定」或「开场」目录底部选择世界书、收藏卡或另一份已保存的草稿。可搜索、展开正文、单选、多选或全选当前列表。设定默认按来源名称分组，固定字段转为普通常驻条目，开场追加为备用开场。导入角色和草稿时可把正文里的 `{{char}}` 替换为来源角色名。确认后复制当前预览内容，不跟随来源更新。
- **另存为独立世界书**。在「设定」目录底部勾选一组设定并填写书名，保存到书架的「世界书」分类。仅能保留在原始数据中的字段会在保存前列出。再次导入时，如果独立条目已被外部改写，优先使用改写后的条目。

- **设定**。按条目写人物、世界和叙事规则。新条目默认常驻，点「常驻」可以填写分组或改为关键词触发。可拖动排序、选中文字拆分、并入上一条，或用「通读」查看全部已开启的设定和开场。常驻文本用量为粗估，实际上下文以播放器为准。
- **开场**。第一条是默认开场，可以把任意备用开场移到第一位。分组与开场标题仅供写作时整理，不写入成品。
- **作品名称与角色名**。顶部填写作品名称，例如「雨夜里的便利店」，用于草稿、书架和下载文件名。设定或开场工具栏的 `{{char}}` 右侧可直接填写角色名，例如「林夏」。也可以在「卡片资料」中分别修改两项。角色名留空时沿用作品名称。已有草稿优先保留原卡昵称，否则以原名称初始化角色名。
- **正文编辑**。在设定和开场中，点击正文上方的按钮或按 `Alt+1` 插入 `{{user}}`、按 `Alt+2` 插入 `{{char}}`。有选区时会替换选中文字，可用 `Ctrl+Z` 撤销。这两个占位符以琥珀色显示，仍按原文保存。行号默认开启，自动折行不另计行号。点「行号」切换显示，偏好保存在本机。
- **美化**。设置标签名和示例文字，选择信息面板、彩色标签或折叠内容。点「把回复格式添加到设定」会新建一条独立设定，之后可自由改写。也可以手写匹配表达式和替换内容。新规则只作用于 AI 回复的显示。工作台不执行正则或卡片脚本。
- **试玩与导出**。填写作品名称，可选 PNG / JPEG 封面。点击「试玩」生成当前成品的十分钟局域网二维码，在 Player 中扫描，不会自动加入书架。点击「导出」可以下载 JSON、有封面的 PNG，或收藏到书架。每次收藏沿用文件哈希去重。
- **名称兼容**。两项不同时，标准成品使用 V3，`data.name` 存作品名称，`data.nickname` 存角色名，正文保留 `{{char}}`。此时 V2 二创也会导出为 V3，PNG 的 V2 兼容块用角色名作为 `name`。客户端若忽略昵称，可勾选「下载 ST 兼容版」，下载的卡内以角色名作为 `name`，作品名仍用于文件名。此选项不影响草稿、试玩或收藏。

草稿自动存入本机应用数据库，也可按 Ctrl+S 保存。**Library ZIP 备份不包含草稿**，删除草稿无法从书架回收站恢复。请及时导出或收藏成品。

完整二创以主卡 JSON 为准，保留其未知扩展、原有脚本及高级条目配置。原卡的固定字段仍在原位置生效。素材导入只复制选中的条目和开场，合并到目标卡的一份内嵌世界书中，为新条目分配独立 ID，保留可映射的触发与插入规则。来源整本书的全局设置不会覆盖目标卡。改名、选择性继承和修改开场占位符可能影响脚本引用。工作台导出 PNG 时使用重新编码的静态封面，不保留原有动画、额外图片元数据或独立的旧版兼容块。需要原文件请从收藏详情下载原件。

## 安装 Windows 版

当前版本为 **v0.2.0**，新增链接导入、关联卡叠放浏览，并启用 Q 版 Shelf Keeper 图标。完整变更与升级说明见 [v0.2.0 更新说明](docs/releases/v0.2.0.md)。

1. 打开 [Releases](https://github.com/zvensmoluya/tavern-shelf/releases/latest)，下载 `TavernShelf-Setup-<version>.exe`。
2. 运行安装器。它安装到当前用户目录，不需要管理员权限，也不会要求终端常驻。
3. 启动 Tavern Shelf，把角色卡拖进窗口，或从工具面板打开 Inbox。

目标环境为 64 位 Windows 10 / 11，并需要 Microsoft Edge WebView2 Runtime；现代 Windows 通常已经包含它。当前 Alpha 安装包尚未进行商业代码签名，Windows SmartScreen 可能显示“未知发布者”，请只从本仓库 Release 下载并对照同一 Release 中的 `SHA256SUMS.txt`。

卸载程序不会擅自删除用户的 Managed Library。迁移、重装或清理数据前，建议先在工具面板下载完整备份。

## 从源码运行

需要 Go 1.26 或更新版本。修改或重新构建前端时还需要 Node.js 22.12 或更新版本与 npm；最终生成的 Tavern Shelf 程序会嵌入前端产物，普通用户不需要安装 Node.js。

`internal/webui/static/` 中的内置 UI 已纳入版本控制，因此检出仓库后可直接运行下述 Go 命令。修改前端后，应在 `frontend/` 运行 `npm run build`，将生成的静态资源与源码一起提交，包括删除被新文件替换的旧 JS/CSS；该目录不属于应忽略的临时构建输出。

Headless 模式：

```powershell
go run ./cmd/tavern-shelf
```

然后打开 <http://127.0.0.1:8787>。默认数据目录位于当前用户配置目录下，也可以显式指定：

```powershell
go run ./cmd/tavern-shelf -data-dir .\data -listen 127.0.0.1:8787
```

Windows 桌面开发模式：

```powershell
.\scripts\run-windows-dev.ps1
```

如果 SillyTavern 页面由受信任的远程 HTTPS 站点提供，而 Shelf 仍运行在当前电脑，可只允许该页面的精确 Origin 访问本机 Connector：

```powershell
.\build\bin\TavernShelf.exe -connector-origin "https://chat.example.com"
```

Shelf 仍应监听默认的 `127.0.0.1:8787`，不需要也不应为此暴露到局域网或公网。Chrome / Edge 首次连接时可能请求访问本机服务的权限。

该脚本始终构建并运行 `build/dev/TavernShelf-dev.exe`，让 Windows 防火墙能够稳定识别同一个调试程序。使用 `go run ./cmd/tavern-shelf-desktop` 会在临时目录生成不同的 EXE，测试局域网二维码传输时可能反复出现防火墙确认。首次分享时只允许“专用网络”；调试程序仍在系统托盘运行时，应先从托盘退出再重新构建。

前端源码位于 `frontend/`，使用 Vue 3、Vite、TypeScript、Tailwind CSS、Reka UI primitives 和 Lucide。开发前端时可分别启动 Go headless 服务和 Vite：

```powershell
go run ./cmd/tavern-shelf
cd frontend
npm install
npm run dev
```

桌面入口使用 Wails v3 提供 WebView2 窗口、系统托盘和单实例能力。最终用户构建不带控制台窗口：

```powershell
.\scripts\build-windows.ps1
```

产物位于 `build/bin/TavernShelf.exe`。传入 `-Installer` 时，如果本机安装了 Inno Setup 6，还会生成当前用户安装包和带品牌图标的快捷方式。维护者发布流程见 [docs/releasing.md](docs/releasing.md)。

## 数据目录

Shelf 只管理自己的根目录：

```text
Tavern Shelf/
├── Inbox/                 默认用户投递目录
├── Library/               正式收录的原始 Source
├── Trash/                 UI 删除后的可恢复内容，可从工具面板恢复
└── AppData/
    ├── shelf.db           SQLite 元数据
    ├── staging/           导入暂存目录
    └── duplicates/        完全相同的重复投递
```

原始卡是角色内容的 source of truth，解析字段和派生 UI 数据都可以从 Source 重建。收藏、收藏夹和私人备注属于独立的用户整理元数据，不会写回原始卡，并会进入完整备份。导入时 Shelf 先复制到暂存目录并计算 SHA-256，再识别和读取该副本；只有托管副本和数据库记录都成功后，才会处理 Inbox 原件。Windows 会锁定原件、核对内容后删除；其他平台会核对后移入应用数据的 duplicates 归档并保留，以避免删除并发写入的数据。无法识别或处理失败的文件会留在 Inbox。

收录不代表可播放性校验通过。JSON 角色卡不需要封面；缺少名称时使用文件名。已能确定角色卡身份的文件，即使封面、可选字段或部分内容损坏，仍按原始字节保存，详情显示读取提示。普通图片和无法识别角色卡身份的 JSON 不会自动收录。单个源文件和解压后的元数据限制为 64 MiB，以限制读取资源消耗。

Shelf 提供三种明确的来源模式：

- 默认 Inbox：由 Shelf 接管，成功收录后原件进入 Managed Library；
- 长期监视目录：配置会在重启后恢复，只复制新内容，原文件保留；
- 扫描一次：只处理选择目录当时已有的顶层 PNG / JSON，不保存目录配置，原文件保留。

此外可以直接把一个或多个 PNG / JSON 拖到 Shelf 窗口完成收藏。拖拽上传先进入 Shelf 私有暂存区，校验并收录完成后清理暂存副本，不会修改拖拽来源。移除长期监视目录只会停止监视，不会删除目录或其中的文件。

顶部的「链接导入」使用同一个入口接收公开 PNG / JSON 附件地址，以及 Chub / CharacterHub、RisuRealm、AICharacterCards、Pygmalion 的角色卡详情地址。也支持 ST 的 Chub `作者/角色`、`lorebooks/作者/世界书`、`AICC/作者/角色` 和 Pygmalion UUID 输入。这里不是完整复制 ST 的所有站点适配；JanitorAI / Janny 和 Perchance 页面暂未适配。

Discord 链接必须保留 `ex`、`is`、`hm` 等签名参数；媒体预览附件地址会转换为 CDN 原附件地址，移除缩放和转码参数。过期、登录限制或网站拦截会明确报错，不会把错误网页收录成卡。下载不需要 Discord 账号凭据，也不会自动刷新过期签名。

链接下载沿用 64 MiB 上限、暂存、内容哈希去重和原始文件保留策略。Chub 优先保存网站提供的角色卡 PNG，若只是封面则获取其原始 JSON 导出；Pygmalion 保存导出响应中的完整角色卡 JSON 对象，不重新组装字段或封面。链接本身不持久化。下载支持运行环境的 `HTTP_PROXY` / `HTTPS_PROXY` / `NO_PROXY`；直连验证并固定公网 DNS 地址，显式配置的代理负责远端 DNS 与网络访问边界。本机、内网 IP 和本地名称不能作为下载目标。

## 当前支持

- SillyTavern JSON Character Card，包括常见 v1 和 v2 外层结构；
- Character Card V2 / V3 的标准结构化内容，并优先读取 PNG 中的 `ccv3` 数据；
- PNG `tEXt/chara`、`tEXt/ccv3` 元数据，以及 `zTXt`、未压缩或 zlib 压缩的 `iTXt` 元数据；
- 可重建的 Content Manifest：角色设定、开场与 alternate/group greetings、Character Book entry、Regex script 匹配信息、extension/asset 类型，以及 HTML、JavaScript 和已知交互扩展的存在性；
- 内容哈希去重，同名但内容不同的卡片不会互相覆盖；
- 可持久化配置多个 Inbox，并在运行中立即添加或移除扫描目录；
- 一次性目录扫描和窗口拖拽收藏，两者均采用复制语义并保留来源；
- 独立分发的 SillyTavern 世界书 JSON，按文件名命名并展示条目、关键词、启用状态与正文；
- SillyTavern 预设 JSON，识别 Chat Completion、Kobold、NovelAI、Text Generation、Context、Instruct、System Prompt 和 Reasoning 子类型；
- 预设详情可按编排阅读和搜索提示词，查看启停状态、内置占位项和备用条目，也可阅读模板原文、采样器顺序、模型设置与扩展字段。空字符串和纯空白分隔符有可见标记。书架只加载预设摘要，旧收藏在首次打开详情时从校验过的托管原件重建；
- 角色卡、世界书和预设 JSON 均支持 UTF-8 BOM；收录时保留原始文件字节；
- 角色、世界书和预设使用各自独立的 Library 分类；可从角色详情的「另存为独立世界书」复制当前已保存的整本世界书。副本保留来源记录、完整内嵌数据及可转换的触发和插入规则，遇到仅能保留原始数据的设置时会先列出供确认。以后修改或移除角色卡，副本仍可独立下载和传输；
- 二维码传输只公布 RFC1918 私有 IPv4，优先物理局域网接口并降低 VPN、Hyper-V、WSL、Docker 等虚拟网卡优先级；
- 媒体库卡片浏览、搜索、详情、原始卡导出和移入 Shelf Trash；支持收藏、私人备注，以及一个角色加入多个自定义收藏夹；
- 角色可按收藏夹、最近加入、未分类、格式、标签和内容特性组合筛选，并按时间、名称、创作者或收藏状态排序；
- 完整 Library ZIP 备份与合并恢复；备份包含受管原始资源、个人修订和可移植整理元数据，恢复时重新解析并校验 SHA-256；
- Shelf Trash 列表与一键恢复，恢复成功前不会清理 Trash 原文件；
- 工具面板显示当前无法收录的文件、解析错误、重试时间和一次性扫描问题；
- 轮询式稳定文件检测，坏文件使用冷却时间，避免高频错误循环。

Content Manifest 只对确定性字段做结构化投影，不执行卡片中的 HTML/JavaScript，也不尝试解释任意脚本语义。原始角色卡始终是 source of truth；旧 Library 会在升级后从 Managed Source 自动补建 Manifest。

Player 的原生适配实验由 Tavern Player 自身负责，相关架构研究已暂停。Shelf 不再包含适配编译器或适配附件传输。二维码会话提供所选资源，有个人修订的角色卡发送修订后的文件。已有实验数据不会在启动时被自动删除，也不再被读取或发送。

V0 的边界和非目标见 [tavern-shelf-seed.md](tavern-shelf-seed.md)。

## 验证

```powershell
cd frontend
npm run build
cd ..
go test ./...
go build ./...
```

核心测试覆盖 JSON/PNG 解析、稳定文件检测、安全导入、重复内容和失败时保留原文件。

## 参与开发与安全报告

贡献前请阅读 [CONTRIBUTING.md](CONTRIBUTING.md)。涉及路径越界、意外删除、源文件损坏、认证绕过或非预期网络暴露的问题，请按 [SECURITY.md](SECURITY.md) 私下报告，不要在公开 Issue 中附带真实角色库、数据库或令牌。

## License

Tavern Shelf 采用 [MIT License](LICENSE)。
