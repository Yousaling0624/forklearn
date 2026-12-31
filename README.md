# ForkLearn（学习树）

一款本地优先（Local-First）的桌面端 AI 深度学习软件。导入课程资料（PDF / PPTX / DOCX / Markdown / TXT）后自动解析并生成**学习树**（课程总纲 → 章节 → 小节）；逐章精讲时可随时对任意节点**新建追问分支**深入提问，搞懂后跳回主干继续学习，沉淀出一棵互不污染的学习树。

界面使用 **MyGo 原生 GPU UI**（纯 Go、无 WebView、无 CGO、零 `node_modules`），数据保存在本地 SQLite 与课程资料目录中。

![拓扑视图](docs/ui-fixes/01-tree-overview.png)

## 功能

- **学习树拓扑**：课程总纲 + 章节卡片，自动适配视图，悬停查看节点摘要与状态；支持全量展开、收起章、居中当前、重排大纲（带确认）。
- **沉浸分屏研读**：左侧课程目录、中间章节讲义（Markdown 与数学公式渲染）、右侧面板；窄窗口自动切换紧凑三栏。
- **讲义与精讲**：章节正文/精讲流式生成；解析失败的文件会保留原文件并给出可读原因与修复按钮（重新解析、一键启动本地 MinerU 服务）。
- **快速提问与追问分支**：划选讲义快速提问并保存批注；把提问转为独立分支（Fork），支持子分支、删除确认、一键跳回来源节点或主干。
- **随堂习题**：按节点摘取教材题、AI 批量出题、手动录题；按范围与状态筛选。
- **多引擎解析与 AI**：文档解析支持 MinerU / MarkItDown / 智能极速 / AI Agent / 自定义命令，可在设置中一键安装与启动服务；AI 支持 Pi、Claude Code、Codex CLI、Antigravity、Gemini CLI、自定义 OpenAI 兼容模型源，或「仅用离线检索」。
- **本地搜索**：节点标题、摘要与讲义正文全文检索，摘要清理 Markdown 标记。

更多界面效果见 [docs/ui-fixes/README.md](docs/ui-fixes/README.md)。

| 研读分屏（解析失败节点） | 窄窗口研读分屏 |
| --- | --- |
| ![研读分屏](docs/ui-fixes/06-study-fallback-reader.png) | ![窄窗口](docs/ui-fixes/07-narrow-study-split.png) |

## 下载安装

前往 [Releases](https://github.com/Yousaling0624/forklearn/releases)：

| 文件 | 说明 |
| --- | --- |
| `forklearn-setup-<version>-amd64.exe` | Windows 安装程序（NSIS）。安装到当前用户 `%LOCALAPPDATA%\Programs\ForkLearn`，无需管理员权限，带开始菜单快捷方式、卸载项与桌面快捷方式选项；支持 `/S` 静默安装。 |
| `ForkLearn-<version>-windows-amd64-portable.zip` | Windows 免安装便携版，解压后运行 `ForkLearn.exe`。 |
| `forklearn-<version>-linux-amd64.tar.gz` | Linux 归档，内置 `install.sh` 安装到 `~/.local`。 |
| `forklearn_<version>_amd64.deb` / `forklearn-<version>-1.x86_64.rpm` | Debian / RPM 安装包。 |
| `SHA256SUMS.txt` | 以上文件的 SHA-256 校验和。 |

- **latest**：`main` 每次推送自动构建并更新的滚动预发布（最新安装包都在这里）。
- **vX.Y.Z**：推送 `v*` 标签后生成的正式版本。

> Windows 安装包为未签名构建，首次运行时 SmartScreen 可能提示「Windows 已保护你的电脑」，点「更多信息 → 仍要运行」即可。

首次使用可在「设置 → 文档解析与存储」一键安装 MinerU 或 MarkItDown；也可只使用离线检索与内置种子课程（编译原理）。

## 从源码运行与构建

环境要求：Go 1.27.5+（见 `go.mod`）。

```bash
go test ./... -count=1                      # 运行全部测试（MyGo ui.NewTester 无窗口测试）
go tool mygo vet .                          # 原生 UI 静态检查
go tool mygo build -platform windows/amd64  # 构建 Windows 安装包与可执行文件
```

`go tool mygo build` 默认输出到 `dist/`（或 `mygo.json` 的 `out`）：

```text
dist/windows-amd64/
├── ForkLearn.exe
└── forklearn-setup-0.1.1-amd64.exe
dist/linux-amd64/
├── forklearn-0.1.1-linux-amd64.tar.gz
├── forklearn_0.1.1_amd64.deb
└── forklearn-0.1.1-1.x86_64.rpm
```

应用名称、标识符、版本与图标在 [mygo.json](mygo.json) 中配置（图标见 `resources/icon.png`）。

## 目录结构

```text
forklearn/
├── main.go                 # 入口：加载配置、打开 SQLite、写入内置种子课程、启动 MyGo 窗口
├── mygo.json               # MyGo 应用配置（名称/标识/版本/图标/输出目录）
├── resources/              # 随应用打包的资源（图标、种子课程 JSON）
├── internal/
│   ├── ai/                 # AI 引擎探测与调用（Pi / Claude Code / Codex / Gemini / 自定义源）
│   ├── config/             # 配置与数据目录
│   ├── curriculum/         # 课程大纲规划、精讲生成与任务队列
│   ├── importer/           # 文档解析流水线、失败降级文案、重解析
│   ├── mathrender/         # 纯 Go 数学公式解析/缓存
│   ├── model/              # 领域模型
│   ├── quiz/               # 随堂习题
│   ├── runtimeenv/         # Node / uv / MinerU / MarkItDown 运行时管理
│   ├── store/              # SQLite 存储（modernc.org/sqlite，纯 Go）与全文检索
│   ├── tree/               # 学习树布局计算
│   └── uiapp/              # 全部原生 UI（拓扑、研读分屏、设置、导入、弹窗、主题）
├── docs/ui-fixes/          # 界面效果截图
└── .github/workflows/      # CI：格式检查、vet、测试、打包并发布 Release
```

## 持续集成与发布

`.github/workflows/ci.yml` 在推送任意分支、标签与 PR 时运行：

1. **Test**（windows-latest）：`gofmt` 检查、`go vet ./...`、`go tool mygo vet .`、`go test ./... -count=1`。
2. **Build**：`go tool mygo build -platform windows/amd64,linux/amd64` 生成 Windows 安装程序/便携版与 Linux 安装包，并上传为 Actions 工件。
3. **Release**（仅 `main` 推送与 `v*` 标签）：`main` 更新 `latest` 预发布；`v*` 标签生成正式 Release，标签版本会自动写入 `mygo.json` 与 `main.go` 后构建。

### Windows 代码签名

Build 阶段先用 `signtool`（`mygo.json` 的 `windows.certificate`）对 `ForkLearn.exe`、NSIS 安装包与卸载器做 Authenticode 签名并加 RFC 3161 时间戳，随后用 `Get-AuthenticodeSignature` 校验签名者指纹与时间戳。证书通过仓库 Secrets 注入，**私钥文件不入库**：

| Secret | 内容 |
|---|---|
| `WINDOWS_CERTIFICATE` | PFX 证书文件的 base64（单行） |
| `WINDOWS_CERTIFICATE_PASSWORD` | PFX 密码 |

未配置时跳过签名，构建仍然成功，Release 说明会标明「未签名」。

当前仓库附带的是一张**自签名**代码签名证书：公钥证书见 [`certs/ForkLearn-code-signing.cer`](certs/ForkLearn-code-signing.cer)（`CN=ForkLearn`，指纹 `8EA8A265D1F330B68FD0797C22D30BD94AE58306`，有效期至 2031-12-27）。它让产物带有可校验、不被篡改的签名，但自签名证书不会被公众电脑默认信任，所以其他用户首次运行仍可能出现 SmartScreen 提示；本机导入该证书到「受信任的根证书颁发机构」和「受信任的发布者」后即显示为受信任。

要让所有用户免提示，需要把 `WINDOWS_CERTIFICATE` / `WINDOWS_CERTIFICATE_PASSWORD` 换成受信任 CA 签发的 OV/EV 代码签名证书（或改用 Azure Trusted Signing 并配置 `windows.signCommand`），工作流无需改动。

## 许可证

[MIT](LICENSE)
