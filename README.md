# ForkLearn（学习树）

一款本地优先（Local-First）的桌面端深度学习软件。导入课程描述或学习资料（PDF / PPTX / DOCX / Markdown）后，自动解析并构建结构化的**学习主干（课程大纲）**；在分章节学习过程中，可随时在任意节点 **Fork 提问** 展开独立分支答疑，搞懂后再一键回溯至主干继续学习，沉淀出一棵互不污染的**学习树**。

## 技术架构

- **桌面壳与视图层**：MyGo (WebView) + HTMX + Alpine.js + 原生 CSS（零 `node_modules`，无前端构建链）
- **应用与模板层**：Go `net/http` + `templ` + `goldmark`（本地 `127.0.0.1:0` 嵌入式 HTTP + SSE 服务）
- **Agent 与文档层**：Pi (`--mode rpc`，严格锁定 `--tools read,grep,find,ls` 只读工作区) + `MarkItDown` / `MinerU`
- **本地持久化层**：纯 Go SQLite (`modernc.org/sqlite`) + Pi 原生 JSONL 会话树

## 目录结构

```text
forklearn/
├── main.go                     # 入口：初始化 SQLite、启动本地 HTTP 服务、拉起窗口
├── AGENTS.md                   # AI 编程助手协作规范
├── internal/
│   ├── server/                 # HTTP 路由、HTMX Handler、SSE 流式广播中心
│   ├── pi/                     # Pi 子进程生命周期管理、JSONL RPC 编解码、树指针控制
│   ├── ingest/                 # 调用 MarkItDown / MinerU 解析外部资料到课程工作区
│   ├── store/                  # 纯 Go SQLite 数据库操作（无 cgo）
│   └── ui/                     # templ 强类型 HTML 组件（布局、学习树、阅读器、Fork 面板）
├── static/                     # 通过 Go embed 打包进单二进制
│   ├── css/
│   │   ├── katex.min.css       # 数学公式样式（必须早于 app.css 加载）
│   │   └── app.css             # 手写原生 CSS（暖纸白/暖炭黑、学习树连接线、三线表）
│   └── js/
│       ├── htmx.min.js
│       ├── htmx-ext-sse.js
│       ├── alpine.min.js
│       └── katex.min.js
└── workspaces/                 # 本地课程数据目录（按 course_{id} 隔离，不纳入版本控制）
```

## 快速开始

### 环境要求

- Go 1.27.3+（MyGo 依赖要求；Windows 下需系统自带 WebView2 Runtime，Windows 11 默认内置）
- `templ` CLI（修改 `.templ` 文件时重新生成代码：`go install github.com/a-h/templ/cmd/templ@latest`）
- 可选运行依赖：`pi`（底层 RPC 推理引擎）、`markitdown` / `mineru`（外部资料转 Markdown）

### 本地运行

```bash
# 重新生成 templ 组件（仅在修改 .templ 后需要，无需全局安装 templ）
go tool templ generate

# 默认桌面模式：启动本地 127.0.0.1:0 HTTP 服务并拉起 MyGo WebView 桌面窗口
go run .

# 纯 Web / 无头模式（不拉起桌面窗口，便于浏览器调试）
go run . -headless -addr 127.0.0.1:8080

# 编译为单文件桌面程序（Windows 隐藏控制台窗口可加 -ldflags "-H=windowsgui"）
go build -ldflags "-H=windowsgui" -o forklearn.exe .

# 运行测试
go test ./...
```

## 架构文档

完整架构设计、核心业务流、数据库表结构与去 AI 味 UI 规范见 [`forklearn软件架构与开发规范文档.markdown`](./forklearn软件架构与开发规范文档.markdown)。
