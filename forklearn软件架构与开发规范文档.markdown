# 「学习树」AI 学习软件：架构设计、开发要点与 UI 规范

> **文档定位**：本文件为「forklearn」桌面端 AI 学习软件的总体技术规格与规范指南，涵盖技术选型、系统架构、核心业务流、工程开发规范、去 AI 味的极简阅读器 UI 规范，以及可直接落地的完整原生 CSS 基础文件。可直接作为团队/个人开发基准，或作为 AI 编程助手的上下文约束文档。

---

## 1. 项目概述与核心理念

**产品形态**：一款本地优先（Local-First）的桌面端深度学习软件。用户导入课程描述或学习资料（PDF / PPTX / DOCX / Markdown）后，系统自动解析并生成结构化的**学习主干（课程大纲）**；在分章节学习过程中，用户可随时在任意节点 **Fork 提问**，展开独立分支答疑，搞懂后再**一键回溯至主干**继续学习，最终沉淀出一棵可反复查阅、互不污染的**学习树**。

**架构哲学**：
* **不重复造 Agent 轮子**：直接挂载开源的 **Pi (`--mode rpc`)** 作为底层推理与树状会话引擎，原生复用其 Session Tree、Branch Summary 与只读工具集。
* **服务端驱动 UI（Hypermedia）**：放弃重型前端框架与状态同步，采用 **Go + templ + HTMX + Alpine.js**，实现零 `node_modules`、单二进制交付。
* **去 AI 味的出版级审美**：拒绝廉价 SaaS 模板感（无阴影、无渐变、无花哨卡片），对标纸质书籍、Readwise Reader 与 Bear 笔记的克制阅读体验。

---

## 2. 技术选型与整体架构

### 2.1 四层架构总览

| 层级 | 技术选型 | 核心职责 |
| :--- | :--- | :--- |
| **1. 桌面壳与视图层** | **MyGo (WebView)** + **HTMX** + **Alpine.js** + **原生 CSS** | 承载桌面窗口；HTMX 负责局部刷新与 SSE 流式接收；Alpine.js 仅负责纯本地微交互（折叠、弹窗、主题切换）。 |
| **2. Go 应用与模板层** | **Go `net/http`** + **`templ`** + **`goldmark`** | 启动本机 `127.0.0.1:0`（随机空闲端口）嵌入式 HTTP 服务；管理路由、业务状态，将树节点与 Markdown 渲染为 HTML 片段返回。 |
| **3. Agent 与文档层** | **Pi (`--mode rpc`)** + **`MarkItDown` / `MinerU`** | 文档工具将导入资料转为干净 Markdown；Go 通过 `stdin/stdout` JSONL 驱动 Pi，锁定只读权限让其翻阅教材并维护会话树。 |
| **4. 本地持久化层** | **SQLite (`modernc.org/sqlite`)** + **Pi 原生 JSONL** + 本地目录 | SQLite 存储课程元数据、学习树大纲结构与节点映射；Pi 原生 JSONL 存储完整对话历史与树分支指针。 |

### 2.2 推荐项目目录结构

```text
learning-tree/
├── main.go                     # 入口：初始化 SQLite、启动本地 HTTP 服务、拉起 MyGo WebView
├── internal/
│   ├── server/                 # HTTP 路由、HTMX Handler、SSE 流式广播中心
│   ├── pi/                     # Pi 子进程生命周期管理、JSONL RPC 编解码、树指针控制
│   ├── ingest/                 # 调用 MarkItDown / MinerU 解析外部资料到课程工作区
│   ├── store/                  # 纯 Go SQLite 数据库操作（无 cgo）
│   └── ui/                     # templ 强类型 HTML 组件（布局、学习树、阅读器、Fork 面板）
├── static/                     # 通过 Go embed 打包进二进制
│   ├── css/
│   │   ├── katex.min.css       # 数学公式样式（必须早于 app.css 加载）
│   │   └── app.css             # 手写原生 CSS（设计令牌、学习树连接线、阅读排版）
│   └── js/
│       ├── htmx.min.js
│       ├── htmx-ext-sse.js
│       ├── alpine.min.js
│       └── katex.min.js
└── workspaces/                 # 本地数据目录（按课程隔离）
    └── course_{id}/
        ├── docs/               # 转换后的 Markdown 教材（Pi 只读工作区）
        └── session.jsonl       # Pi 原生会话树文件
```

---

## 3. 核心开发要点

### 3.1 本地嵌入式 HTTP 桥接模式
* HTMX 原生依赖标准 HTTP 与 SSE，**不要**手写复杂的 JS-Go IPC 桥接。
* 应用启动时，Go 在 `127.0.0.1:0` 监听随机端口，随后将 `http://127.0.0.1:{port}` 交给 MyGo WebView 打开。
* 静态资源（JS / CSS / 字体）使用 Go `embed.FS` 打包进主程序，确保离线可用与毫秒级加载。

### 3.2 资料导入与学习主干生成
1. **资料清洗**：用户导入 PDF / PPTX / DOCX 后，Go 在 `workspaces/course_{id}/docs/` 下调用 `MarkItDown`（通用文档）或 `MinerU`（重度公式/学术论文）将其转为 Markdown。
2. **只读沙箱**：启动 Pi 时将工作目录指向该课程的 `docs/`，并通过 `--tools read,grep,find,ls` **严格锁定为只读模式**，禁止 `bash`、`write`、`edit` 工具，防止修改本地文件。
3. **结构化大纲**：向 Pi 发送课程规划指令，要求其通读目录资料并输出严格 JSON 格式的章节树（包含 `title`、`summary`、`order_index`），Go 解析后写入 SQLite 作为主干节点（`trunk`）。

### 3.3 Pi RPC 集成与“Fork / 回溯”机制
这是本软件最核心的机制，采用 **SQLite 业务树 + Pi 原生 Session Tree 双层映射**：

* **进程复用**：按“当前打开的课程”维护一个常驻的 `pi --mode rpc` 子进程，切课程时平滑关闭旧进程并拉起新进程，避免每次提问冷启动。
* **随时 Fork 提问**：
  1. 用户在主干节点 `C3` 触发 Fork，Go 通过 RPC 将 Pi 会话指针定位到 `C3` 对应的 `pi_entry_id`。
  2. 发送用户的追问，Pi 原生在 JSONL 中从 `C3` 长出分支节点 `F1 -> F2`。
  3. Go 在 SQLite 中记录新节点（`parent_id = C3`，`node_type = 'fork'`），并返回更新后的左侧学习树 HTML 与右侧 Fork 面板。
* **回溯主干继续学习**：
  1. 用户点击“回到主干继续下一节”，Go 通过 RPC 将 Pi 指针切回 `C3`。
  2. 可选触发 Pi 原生的 **Branch Summary（分支摘要）**，将刚才 `F1 -> F2` 的答疑提炼成一句话摘要挂载回主干，既防止琐碎提问污染主干上下文，又让后续讲解知道用户已补齐该盲区。
  3. 主干继续生成 `C4`，旧分支永久保留在学习树中供随时回看。

### 3.4 SSE 流式吐字与公式渲染防抖
* **服务端节流**：读取 Pi `stdout` 的 `text_delta` 事件时，**不要**每收到一个 Token 就推一次 HTML。在 Go 内存中做 **50ms–100ms 节流合并**，用 `goldmark` 将累积的 Markdown 转为 HTML 片段通过 SSE 推送给 HTMX 替换当前容器。
* **工具调用静默提示**：收到 Pi 的 `tool_execution_start`（如正在 `grep` 教材）时，推送一条轻量的 `.pi-status` 状态条（例如“正在查阅《第3章.md》...”），完成后自动移除。
* **最终态落盘**：收到 `agent_end` 事件后，Go 将完整 Markdown 落盘，并向前端推送最后一次完整渲染（包含复制按钮、Fork 按钮与完整 KaTeX 公式）。
* **公式重渲染**：前端仅需一段极简监听脚本，在 `htmx:sseMessage` / `htmx:afterSwap` 后对新节点调用 KaTeX 自动渲染即可。

### 3.5 核心 SQLite 表结构参考

```sql
-- 课程表
CREATE TABLE courses (
    id          TEXT PRIMARY KEY,
    title       TEXT NOT NULL,
    description TEXT,
    work_dir    TEXT NOT NULL,       -- workspaces/course_{id}
    created_at  DATETIME DEFAULT CURRENT_TIMESTAMP
);

-- 学习树节点表（扁平邻接表）
CREATE TABLE nodes (
    id          TEXT PRIMARY KEY,
    course_id   TEXT NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    parent_id   TEXT REFERENCES nodes(id) ON DELETE CASCADE,
    pi_entry_id TEXT,                -- 绑定 Pi JSONL 中的真实 entryId
    node_type   TEXT NOT NULL CHECK (node_type IN ('trunk', 'sub', 'fork')),
    title       TEXT NOT NULL,       -- 节点短标题（用于学习树显示）
    content_md  TEXT DEFAULT '',     -- 渲染后的完整 Markdown 缓存
    branch_sum  TEXT DEFAULT '',     -- 回溯主干时生成的分支摘要
    is_done     INTEGER DEFAULT 0,   -- 学习完成标记
    order_index INTEGER DEFAULT 0,
    created_at  DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_nodes_course_parent ON nodes(course_id, parent_id);
```

---

## 4. 工程开发规范

### 4.1 Go 后端规范
* **纯 Go 优先**：数据库驱动统一使用 `modernc.org/sqlite`，尽量避免引入 cgo 依赖，保证跨平台交叉编译顺畅。
* **显式生命周期管理**：所有外部子进程（`pi`、`MarkItDown`）必须绑定 `context.Context`，主窗口关闭时必须优雅终止子进程，严禁残留僵尸进程。
* **错误处理**：业务层错误必须包装上下文（`fmt.Errorf("switch pi branch %s: %w", entryID, err)`）；HTMX 接口出错时返回语义化的轻量错误 HTML 片段，而非裸文本或 500 白屏。

### 4.2 templ 与 HTMX 规范
* **组件粒度**：每个可被 HTMX 局部替换的区域（学习树侧边栏、单篇阅读器、Fork 抽屉、单条消息气泡）必须是独立的 `templ` 组件。
* **利用 OOB（Out-of-Band）同步多区域**：例如新建一个 Fork 节点时，后端可在一次 HTTP 响应中同时返回右侧 Fork 面板内容，并通过 `hx-swap-oob="true"` 顺带更新左侧学习树和顶部面包屑，保证界面绝对一致。
* **禁止在 HTML 中拼装复杂业务逻辑**：所有条件判断、路径回溯计算、Markdown 转换均在 Go 层完成，`templ` 只负责纯粹的数据展示。

### 4.3 Alpine.js 使用边界
* **只管纯前端瞬态 UI**：仅用于侧边栏展开/收起、树节点折叠状态、深色/衬线模式切换、快捷键绑定。
* **严禁接管业务数据**：不要在 Alpine 里维护整棵学习树的 JSON 状态树，业务数据的唯一真相来源（Single Source of Truth）永远是 Go 后端与 SQLite。
* **防闪烁**：所有受 `x-show` 控制的面板必须加 `x-cloak` 属性。

---

## 5. UI 与视觉设计规范（去 AI 味准则）

### 5.1 核心审美红线（绝对禁止项）
为彻底消除“廉价 AI 模板 / 通用 SaaS 仪表盘”观感，开发与样式编写必须严格遵守以下红线：
1. **严禁 `box-shadow`**：绝不使用悬浮卡片阴影、按钮光晕或拟态投影；层级仅通过**底色微差**与 **1px 细线**表达。
2. **严禁渐变色（`linear-gradient` / `radial-gradient`）**：禁止紫蓝渐变按钮、彩色渐变标题和毛玻璃背景。
3. **严禁大圆角卡片堆砌**：圆角严格限制在 `2px–6px`（纸张与印刷品手感），禁止 `rounded-2xl` 气泡和 Bento Grid 卡片墙。
4. **严禁无意义图标装饰**：不要在每个章节标题、按钮前强行塞入五颜六色的 Emoji 或大号 SVG 图标。

### 5.2 色彩系统（暖纸白 & 暖炭黑）
* **亮色模式（暖纸白）**：主纸面 `#faf8f4`，侧边栏 `#f2efe8`，正文暖炭黑 `#1f1e1b`（避免刺眼纯白 `#fff` 与纯黑 `#000`）。
* **深色模式（暖炭黑）**：主纸面 `#181715`，侧边栏 `#131210`，正文暖灰白 `#e6e1d7`（避免偏蓝的冷黑开发者工具感）。
* **克制双语义色**：
  * **主干学习（墨青）**：亮色 `#2c5263` / 深色 `#7ca4b5`，用于主干当前节点、进度锚点、主按钮。
  * **Fork 分支（赭石）**：亮色 `#9a5232` / 深色 `#cf8c63`，用于 Fork 分支虚线、分支面板抬头与分支摘要条。

### 5.3 字体与阅读排版规范
* **中英文混排**：无衬线默认（Inter / SF Pro / PingFang SC / Noto Sans SC），提供一键切换书籍衬线模式（Newsreader / Songti SC / Noto Serif SC）；代码与数字编号使用等宽字体并开启 `font-variant-numeric: tabular-nums`。
* **舒适阅读尺度**：正文默认 `15.5px`（`0.96875rem`），行高 `1.8`（适配中文方块字满框特性），正文区最大行宽锁定 `70ch` 居中。
* **表格与公式**：表格采用学术**三线表**（仅保留顶、底、表头横线，去除竖线）；KaTeX 块级公式居中并允许窄屏横向滚动。

### 5.4 空间布局与学习树视觉规范
* **三栏克制骨架**：左侧固定 `280px` 学习树大纲（可折叠）+ 中间自适应阅读纸面 + 右侧按需展开的 `390px` Fork 答疑抽屉。
* **学习树连接线**：
  * 主干章节使用**实心贯通竖线 + 圆点锚点**（未学空心、当前墨青、已学暗绿）。
  * 章节小节使用**实线直角折线**，末项自动截断竖线，避免悬空尾巴。
  * Fork 分支使用**赭石色虚线折线 + `↳` 符号**，让用户一眼区分“课程主干”与“思考岔路”。
* **启动防闪白**：在 `<head>` 顶部通过 3 行内联脚本读取 `localStorage` 中的 `theme` 与 `font`，在 CSS 解析前写入 `document.documentElement.dataset`，彻底消除桌面端启动瞬间的白屏闪烁。

---

## 6. 附录 A：AI 编程助手协作提示词（可直接作为 `AGENTS.md`）

如果你在开发过程中使用 AI 编程助手（如 Pi、Claude Code、Codex、Crush 等），可将以下规则直接放入项目根目录的 `AGENTS.md`：

```markdown
# Project Rules for AI Assistants

1. **Tech Stack**: Go (standard `net/http`) + `templ` + `HTMX` + `Alpine.js` + Vanilla CSS + SQLite (`modernc.org/sqlite`) + Pi (`--mode rpc`).
2. **No Frontend Build Tools**: Do NOT introduce React, Vue, Tailwind CSS, npm, Vite, or any `node_modules` dependencies.
3. **Hypermedia First**: Return rendered HTML fragments from Go `templ` handlers for HTMX swaps. Use Alpine.js ONLY for local UI toggles (collapse, theme, drawer).
4. **Strict Editorial UI**: Never use `box-shadow`, gradients, glassmorphism, or large border-radius (>6px). Reuse CSS variables defined in `static/css/app.css`.
5. **Pi Safety**: Always launch Pi in `--mode rpc` with read-only tools (`--tools read,grep,find,ls`) scoped strictly to the course's `docs/` directory.
```

---

## 7. 附录 B：完整原生 CSS 基础文件（`static/css/app.css`）

以下样式文件可直接保存为 `static/css/app.css` 使用。引入时请确保 `katex.min.css` 位于 `app.css` **之前**。

```css
/* ==========================================================================
   Learning Tree · 极简阅读器风原生 CSS 基础文件
   适用于: MyGo (WebView) + Go templ + HTMX + Alpine.js + goldmark + KaTeX
   原则: 零阴影 / 零渐变 / 1px 细线 / 暖纸白与暖炭黑 / 排版即界面
   ========================================================================== */

/* --------------------------------------------------------------------------
   1. 设计令牌（Design Tokens）
   -------------------------------------------------------------------------- */
:root {
  color-scheme: light;

  /* 表面色（暖纸白系列） */
  --bg-canvas: #faf8f4;        /* 主阅读纸面 */
  --bg-sidebar: #f2efe8;       /* 左侧学习树底色，比正文略沉半度 */
  --bg-subtle: #f1eee7;        /* 行内代码、代码块、提示块底色 */
  --bg-hover: #e9e4d9;         /* 悬停淡墨底 */
  --bg-active: #e2dcd0;        /* 当前选中节点底色 */
  --bg-fork: #f6f1eb;          /* Fork 分支对话区底色（微暖区分） */

  /* 边框与分割线 */
  --border: #e1dbd0;
  --border-strong: #cbc4b6;
  --border-soft: #ebe6dc;

  /* 文字色（暖炭黑，避免刺眼纯黑） */
  --text-primary: #1f1e1b;
  --text-secondary: #5a554c;
  --text-muted: #847e73;
  --text-inverse: #faf8f4;

  /* 克制语义色：主干用墨青，Fork 分支用赭石 */
  --accent-trunk: #2c5263;
  --accent-trunk-soft: #e6edf0;
  --accent-fork: #9a5232;
  --accent-fork-soft: #f3e8e2;
  --accent-fork-line: #c9a18e;

  /* 学习树连接线 */
  --tree-line: #cec7b9;
  --tree-line-active: #2c5263;

  /* 状态色 */
  --color-done: #4a6b54;
  --color-danger: #9e3f3a;
  --focus-ring: #2c5263;

  /* 滚动条 */
  --scrollbar-thumb: #d2ccc0;
  --scrollbar-thumb-hover: #b8b0a1;

  /* 字体栈：中英文混排 */
  --font-sans: "Inter", "SF Pro Text", -apple-system, BlinkMacSystemFont,
    "PingFang SC", "Hiragino Sans GB", "Noto Sans SC", "Source Han Sans SC",
    "Microsoft YaHei UI", "Microsoft YaHei", sans-serif;

  --font-serif: "Newsreader", "Charter", "Iowan Old Style", Georgia,
    "Songti SC", "STSong", "Noto Serif SC", "Source Han Serif SC",
    "SimSun", serif;

  --font-mono: "JetBrains Mono", "SF Mono", "Maple Mono", "Cascadia Code",
    ui-monospace, Menlo, Consolas, "PingFang SC", "Microsoft YaHei", monospace;

  /* 正文字体默认无衬线，切换 [data-font="serif"] 即刻变为书籍衬线 */
  --font-reading: var(--font-sans);

  /* 字号与阅读尺度 */
  --text-xs: 0.75rem;          /* 12px */
  --text-sm: 0.84375rem;       /* 13.5px */
  --text-base: 0.96875rem;     /* 15.5px：桌面端中文长阅读甜点字号 */
  --reading-max: 70ch;         /* 正文舒适行宽 */
  --reading-line-height: 1.8;  /* 中文方块字满框，行高需比纯英文更松 */

  /* 布局尺寸 */
  --sidebar-width: 280px;
  --fork-panel-width: 390px;
  --topbar-height: 44px;

  /* 纸面克制圆角 */
  --radius-xs: 2px;
  --radius-sm: 4px;
  --radius-md: 6px;

  /* 学习树几何参数（用于精确对齐横线刻度） */
  --tree-tick-y: 15px;         /* = padding-top(5px) + line-height(20px)/2 */
  --tree-indent: 18px;
}

/* 跟随系统深色模式（未被手动指定为 light 时生效） */
@media (prefers-color-scheme: dark) {
  :root:not([data-theme="light"]) {
    color-scheme: dark;

    /* 暖炭黑系列（避开偏蓝的冷黑 SaaS 感） */
    --bg-canvas: #181715;
    --bg-sidebar: #131210;
    --bg-subtle: #21201d;
    --bg-hover: #292723;
    --bg-active: #302d28;
    --bg-fork: #1f1b18;

    --border: #2e2b26;
    --border-strong: #403c35;
    --border-soft: #24221e;

    --text-primary: #e6e1d7;
    --text-secondary: #a49d90;
    --text-muted: #767065;
    --text-inverse: #181715;

    --accent-trunk: #7ca4b5;
    --accent-trunk-soft: #202c31;
    --accent-fork: #cf8c63;
    --accent-fork-soft: #2e231c;
    --accent-fork-line: #7a5844;

    --tree-line: #39352e;
    --tree-line-active: #7ca4b5;

    --color-done: #78a384;
    --color-danger: #cf726b;
    --focus-ring: #7ca4b5;

    --scrollbar-thumb: #3b3730;
    --scrollbar-thumb-hover: #514c43;
  }
}

/* 手动切换深色模式（Alpine.js 写入 documentElement.dataset.theme = 'dark'） */
:root[data-theme="dark"] {
  color-scheme: dark;

  --bg-canvas: #181715;
  --bg-sidebar: #131210;
  --bg-subtle: #21201d;
  --bg-hover: #292723;
  --bg-active: #302d28;
  --bg-fork: #1f1b18;

  --border: #2e2b26;
  --border-strong: #403c35;
  --border-soft: #24221e;

  --text-primary: #e6e1d7;
  --text-secondary: #a49d90;
  --text-muted: #767065;
  --text-inverse: #181715;

  --accent-trunk: #7ca4b5;
  --accent-trunk-soft: #202c31;
  --accent-fork: #cf8c63;
  --accent-fork-soft: #2e231c;
  --accent-fork-line: #7a5844;

  --tree-line: #39352e;
  --tree-line-active: #7ca4b5;

  --color-done: #78a384;
  --color-danger: #cf726b;
  --focus-ring: #7ca4b5;

  --scrollbar-thumb: #3b3730;
  --scrollbar-thumb-hover: #514c43;
}

/* 阅读衬线字体模式开关 */
:root[data-font="serif"] {
  --font-reading: var(--font-serif);
}

/* --------------------------------------------------------------------------
   2. 基础重置与全局质感
   -------------------------------------------------------------------------- */
*,
*::before,
*::after {
  box-sizing: border-box;
}

html,
body {
  height: 100%;
  margin: 0;
  padding: 0;
}

body {
  font-family: var(--font-sans);
  font-size: var(--text-base);
  line-height: 1.5;
  color: var(--text-primary);
  background-color: var(--bg-canvas);
  -webkit-font-smoothing: antialiased;
  -moz-osx-font-smoothing: grayscale;
  text-rendering: optimizeLegibility;
  font-feature-settings: "kern" 1, "liga" 1;
}

/* Alpine.js 防止初始化闪烁 */
[x-cloak] {
  display: none !important;
}

::selection {
  background-color: var(--accent-trunk-soft);
  color: var(--text-primary);
}

/* 仅键盘导航显示克制轮廓框，不滥用光晕阴影 */
:focus-visible {
  outline: 1.5px solid var(--focus-ring);
  outline-offset: 2px;
}

button,
input,
textarea,
select {
  font-family: inherit;
  font-size: inherit;
  color: inherit;
}

/* 细窄静默滚动条 */
* {
  scrollbar-width: thin;
  scrollbar-color: var(--scrollbar-thumb) transparent;
}

*::-webkit-scrollbar {
  width: 7px;
  height: 7px;
}

*::-webkit-scrollbar-track {
  background: transparent;
}

*::-webkit-scrollbar-thumb {
  background-color: var(--scrollbar-thumb);
  border-radius: 999px;
  border: 2px solid transparent;
  background-clip: content-box;
}

*::-webkit-scrollbar-thumb:hover {
  background-color: var(--scrollbar-thumb-hover);
}

/* 等宽数字，章节编号与进度对齐 */
.tabular {
  font-variant-numeric: tabular-nums;
}

/* --------------------------------------------------------------------------
   3. 桌面应用骨架（左侧大纲树 + 中间阅读纸面 + 可选右侧 Fork 面板）
   -------------------------------------------------------------------------- */
.app-shell {
  display: grid;
  grid-template-columns: var(--sidebar-width) minmax(0, 1fr);
  height: 100vh;
  overflow: hidden;
  background-color: var(--bg-canvas);
}

.app-shell.is-sidebar-collapsed {
  grid-template-columns: 0px minmax(0, 1fr);
}

.app-shell.has-fork-panel {
  grid-template-columns: var(--sidebar-width) minmax(0, 1fr) var(--fork-panel-width);
}

.app-shell.is-sidebar-collapsed.has-fork-panel {
  grid-template-columns: 0px minmax(0, 1fr) var(--fork-panel-width);
}

/* 左侧栏：学习树 */
.sidebar {
  display: flex;
  flex-direction: column;
  min-width: 0;
  overflow: hidden;
  background-color: var(--bg-sidebar);
  border-right: 1px solid var(--border);
}

.app-shell.is-sidebar-collapsed .sidebar {
  border-right: none;
}

.sidebar-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  height: var(--topbar-height);
  padding: 0 12px 0 14px;
  border-bottom: 1px solid var(--border);
  flex-shrink: 0;
}

.sidebar-title {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: 600;
  letter-spacing: -0.01em;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.sidebar-scroll {
  flex: 1;
  overflow-y: auto;
  padding: 12px 10px 28px;
}

.sidebar-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 8px 12px;
  border-top: 1px solid var(--border);
  font-size: var(--text-xs);
  color: var(--text-muted);
  flex-shrink: 0;
}

/* 中央主区 */
.workspace {
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  background-color: var(--bg-canvas);
}

.topbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  height: var(--topbar-height);
  padding: 0 18px;
  border-bottom: 1px solid var(--border-soft);
  flex-shrink: 0;
}

.topbar-group {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

/* 面包屑：展示当前所在节点回溯路径（如 第 3 章 / Fork: 为什么需要 NFA） */
.breadcrumb {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: var(--text-xs);
  color: var(--text-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.breadcrumb-sep {
  color: var(--border-strong);
  user-select: none;
}

.breadcrumb-current {
  color: var(--text-primary);
  font-weight: 500;
}

.reader-scroll {
  flex: 1;
  overflow-y: auto;
  padding: 36px 32px 96px;
}

.reader-container {
  width: 100%;
  max-width: var(--reading-max);
  margin: 0 auto;
}

/* 右侧 Fork 分支答疑面板（按需展开） */
.fork-panel {
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  background-color: var(--bg-fork);
  border-left: 1px solid var(--border);
}

.fork-panel-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  height: var(--topbar-height);
  padding: 0 14px;
  border-bottom: 1px solid var(--border);
  font-size: var(--text-xs);
  color: var(--accent-fork);
  font-weight: 600;
  flex-shrink: 0;
}

.fork-panel-scroll {
  flex: 1;
  overflow-y: auto;
  padding: 16px 16px 24px;
}

.fork-panel-composer {
  padding: 12px 14px;
  border-top: 1px solid var(--border);
  background-color: var(--bg-fork);
  flex-shrink: 0;
}

/* --------------------------------------------------------------------------
   4. 学习树大纲与连接线（核心视觉模块）
   -------------------------------------------------------------------------- */
.tree,
.tree-children {
  list-style: none;
  margin: 0;
  padding: 0;
}

/* 顶层学习主干节点：左留 20px 放主干圆点与贯通竖线 */
.tree-node--root {
  position: relative;
  padding-left: 20px;
}

/* 主干贯通竖线 */
.tree-node--root::before {
  content: "";
  position: absolute;
  left: 7px;
  top: 0;
  bottom: 0;
  width: 1px;
  background-color: var(--tree-line);
}

/* 首章竖线从圆点起，末章竖线止于圆点；单章隐藏竖线 */
.tree-node--root:first-child::before {
  top: var(--tree-tick-y);
}

.tree-node--root:last-child::before {
  bottom: auto;
  height: var(--tree-tick-y);
}

.tree-node--root:only-child::before {
  display: none;
}

/* 主干章节锚点圆点 */
.tree-node--root::after {
  content: "";
  position: absolute;
  left: 4px;
  top: calc(var(--tree-tick-y) - 3.5px);
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background-color: var(--bg-sidebar);
  border: 1.5px solid var(--border-strong);
  z-index: 1;
}

.tree-node--root.is-done::after {
  background-color: var(--color-done);
  border-color: var(--color-done);
}

.tree-node--root.is-active::after,
.tree-node--root.is-on-path::after {
  background-color: var(--accent-trunk);
  border-color: var(--accent-trunk);
}

/* 嵌套子节点（章节小节 / Fork 分支） */
.tree-children {
  position: relative;
  margin: 1px 0 6px 0;
  padding-left: var(--tree-indent);
}

.tree-children > .tree-node {
  position: relative;
}

/* 嵌套竖向引导线 */
.tree-children > .tree-node::before {
  content: "";
  position: absolute;
  left: -11px;
  top: -2px;
  bottom: 0;
  width: 0;
  border-left: 1px solid var(--tree-line);
}

/* 嵌套末项截断竖线，避免悬空尾巴 */
.tree-children > .tree-node:last-child::before {
  bottom: auto;
  height: calc(var(--tree-tick-y) + 2px);
}

/* 横向折线刻度 */
.tree-children > .tree-node::after {
  content: "";
  position: absolute;
  left: -11px;
  top: var(--tree-tick-y);
  width: 8px;
  height: 0;
  border-top: 1px solid var(--tree-line);
}

/* Fork 分支节点：采用虚线 + 赭石色线，一眼区分主干与岔路 */
.tree-children > .tree-node--fork::before,
.tree-children > .tree-node--fork::after {
  border-color: var(--accent-fork-line);
  border-style: dashed;
}

/* 节点在当前回溯路径上时高亮连接线 */
.tree-children > .tree-node.is-on-path::before,
.tree-children > .tree-node.is-on-path::after {
  border-color: var(--tree-line-active);
}

/* 单个节点行 */
.tree-row {
  display: flex;
  align-items: flex-start;
  gap: 5px;
  width: 100%;
  min-height: 30px;
  padding: 5px 8px;
  border: 1px solid transparent;
  border-radius: var(--radius-sm);
  background: transparent;
  text-align: left;
  cursor: pointer;
  color: var(--text-secondary);
  text-decoration: none;
  transition: background-color 120ms ease, color 120ms ease;
}

.tree-row:hover {
  background-color: var(--bg-hover);
  color: var(--text-primary);
}

.tree-node--root > .tree-row {
  font-weight: 500;
  color: var(--text-primary);
}

.tree-node--fork > .tree-row {
  color: var(--text-secondary);
}

.tree-node--fork > .tree-row:hover {
  color: var(--accent-fork);
  background-color: var(--accent-fork-soft);
}

/* 选中态 */
.tree-node.is-active > .tree-row {
  background-color: var(--bg-active);
  color: var(--text-primary);
  font-weight: 600;
}

.tree-node--fork.is-active > .tree-row {
  background-color: var(--accent-fork-soft);
  color: var(--accent-fork);
  border-color: var(--accent-fork-line);
}

/* 折叠箭头按钮 */
.tree-toggle {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: 0 0 16px;
  height: 20px;
  padding: 0;
  border: none;
  background: transparent;
  color: var(--text-muted);
  cursor: pointer;
  font-size: 10px;
  line-height: 1;
  transition: transform 140ms ease, color 120ms ease;
}

.tree-toggle:hover {
  color: var(--text-primary);
}

.tree-toggle[aria-expanded="true"] {
  transform: rotate(90deg);
}

.tree-index {
  flex-shrink: 0;
  font-family: var(--font-mono);
  font-size: 11px;
  line-height: 20px;
  color: var(--text-muted);
  font-variant-numeric: tabular-nums;
}

.tree-fork-glyph {
  flex-shrink: 0;
  font-size: 12px;
  line-height: 20px;
  color: var(--accent-fork);
  user-select: none;
}

/* 固定 20px 首行行高，保证连接线横刻度精确居中 */
.tree-title {
  flex: 1;
  min-width: 0;
  font-size: var(--text-sm);
  line-height: 20px;
  overflow-wrap: anywhere;
}

/* 书签 / 分支计数小标签 */
.tree-meta {
  flex-shrink: 0;
  font-family: var(--font-mono);
  font-size: 11px;
  line-height: 20px;
  color: var(--text-muted);
  font-variant-numeric: tabular-nums;
}

/* --------------------------------------------------------------------------
   5. 阅读正文排版（适配 goldmark + KaTeX，无装饰出版级克制风）
   -------------------------------------------------------------------------- */
.prose {
  font-family: var(--font-reading);
  font-size: var(--text-base);
  line-height: var(--reading-line-height);
  color: var(--text-primary);
  overflow-wrap: anywhere;
}

.prose > :first-child {
  margin-top: 0;
}

.prose > :last-child {
  margin-bottom: 0;
}

.prose h1,
.prose h2,
.prose h3,
.prose h4 {
  font-family: var(--font-sans);
  font-weight: 650;
  line-height: 1.35;
  letter-spacing: -0.015em;
  color: var(--text-primary);
}

:root[data-font="serif"] .prose h1,
:root[data-font="serif"] .prose h2 {
  font-family: var(--font-serif);
  font-weight: 700;
}

.prose h1 {
  margin: 0 0 0.7em;
  font-size: 1.75rem;
  padding-bottom: 0.45em;
  border-bottom: 1px solid var(--border);
}

.prose h2 {
  margin: 2em 0 0.65em;
  font-size: 1.3rem;
}

.prose h3 {
  margin: 1.5em 0 0.5em;
  font-size: 1.06rem;
}

.prose h4 {
  margin: 1.25em 0 0.4em;
  font-size: 0.96rem;
  color: var(--text-secondary);
}

.prose p {
  margin: 0 0 1.05em;
}

.prose strong {
  font-weight: 650;
  color: var(--text-primary);
}

.prose a {
  color: var(--accent-trunk);
  text-decoration: underline;
  text-decoration-thickness: 1px;
  text-underline-offset: 0.22em;
  text-decoration-color: var(--border-strong);
  transition: text-decoration-color 120ms ease;
}

.prose a:hover {
  text-decoration-color: var(--accent-trunk);
}

.prose ul,
.prose ol {
  margin: 0 0 1.1em;
  padding-left: 1.5em;
}

.prose li {
  margin: 0.35em 0;
}

.prose li > ul,
.prose li > ol {
  margin: 0.35em 0 0.2em;
}

.prose blockquote {
  margin: 1.2em 0;
  padding: 0.25em 0 0.25em 1.05em;
  border-left: 2px solid var(--border-strong);
  color: var(--text-secondary);
}

.prose blockquote p:last-child {
  margin-bottom: 0;
}

.prose hr {
  border: none;
  border-top: 1px solid var(--border);
  margin: 2em 0;
}

/* 学术风格三线表：仅保留横线，去掉臃肿竖边框 */
.prose table {
  width: 100%;
  margin: 1.4em 0;
  border-collapse: collapse;
  font-family: var(--font-sans);
  font-size: var(--text-sm);
  line-height: 1.55;
  font-variant-numeric: tabular-nums;
}

.prose thead th {
  text-align: left;
  font-weight: 600;
  color: var(--text-primary);
  padding: 8px 10px;
  border-top: 1.5px solid var(--border-strong);
  border-bottom: 1px solid var(--border-strong);
}

.prose tbody td {
  padding: 8px 10px;
  border-bottom: 1px solid var(--border-soft);
  vertical-align: top;
}

.prose tbody tr:last-child td {
  border-bottom: 1.5px solid var(--border-strong);
}

/* 代码块与行内代码 */
.prose :not(pre) > code {
  font-family: var(--font-mono);
  font-size: 0.86em;
  padding: 0.12em 0.36em;
  background-color: var(--bg-subtle);
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-xs);
}

.prose pre {
  margin: 1.3em 0;
  padding: 14px 16px;
  background-color: var(--bg-subtle);
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  overflow-x: auto;
  font-family: var(--font-mono);
  font-size: 0.84rem;
  line-height: 1.6;
}

.prose pre code {
  background: transparent;
  border: none;
  padding: 0;
  font-size: inherit;
}

/* KaTeX 块级公式居中与窄窗口滚动 */
.prose .katex-display {
  margin: 1.35em 0;
  padding: 6px 2px;
  overflow-x: auto;
  overflow-y: hidden;
}

.prose img {
  display: block;
  max-width: 100%;
  height: auto;
  margin: 1.4em auto;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
}

/* 章节元信息抬头 */
.lesson-meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
  margin-bottom: 14px;
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  color: var(--text-muted);
}

/* --------------------------------------------------------------------------
   6. 交互控件：按钮、Fork 卡片、回溯栏、输入框（平直克制风）
   -------------------------------------------------------------------------- */
.btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  height: 30px;
  padding: 0 11px;
  border: 1px solid var(--border-strong);
  border-radius: var(--radius-sm);
  background-color: transparent;
  color: var(--text-primary);
  font-size: var(--text-xs);
  font-weight: 500;
  line-height: 1;
  cursor: pointer;
  white-space: nowrap;
  transition: background-color 120ms ease, border-color 120ms ease, color 120ms ease;
}

.btn:hover {
  background-color: var(--bg-hover);
}

.btn:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.btn--primary {
  background-color: var(--accent-trunk);
  border-color: var(--accent-trunk);
  color: var(--text-inverse);
}

.btn--primary:hover {
  filter: brightness(1.08);
  background-color: var(--accent-trunk);
}

.btn--fork {
  border-color: var(--accent-fork-line);
  color: var(--accent-fork);
  background-color: transparent;
}

.btn--fork:hover {
  background-color: var(--accent-fork-soft);
}

.btn--ghost {
  border-color: transparent;
  color: var(--text-secondary);
  padding: 0 7px;
}

.btn--ghost:hover {
  background-color: var(--bg-hover);
  color: var(--text-primary);
}

.btn--icon {
  width: 28px;
  height: 28px;
  padding: 0;
  border-color: transparent;
  color: var(--text-secondary);
}

/* 章节底部操作条（Fork 提问 / 下一节继续主干） */
.lesson-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-top: 36px;
  padding-top: 18px;
  border-top: 1px solid var(--border);
}

/* 主干页内嵌的“分支摘要回溯条”（对应 Pi Branch Summary） */
.branch-summary {
  margin: 1.5em 0;
  padding: 10px 14px;
  background-color: var(--bg-fork);
  border: 1px solid var(--border);
  border-left: 2px solid var(--accent-fork);
  border-radius: var(--radius-xs);
  font-size: var(--text-sm);
  color: var(--text-secondary);
}

.branch-summary-label {
  display: block;
  margin-bottom: 4px;
  font-family: var(--font-mono);
  font-size: 11px;
  color: var(--accent-fork);
}

/* Fork 对话消息块 */
.fork-message {
  margin-bottom: 18px;
  padding-bottom: 16px;
  border-bottom: 1px solid var(--border-soft);
}

.fork-message:last-child {
  border-bottom: none;
  margin-bottom: 0;
}

.fork-role {
  margin-bottom: 6px;
  font-family: var(--font-mono);
  font-size: 11px;
  color: var(--text-muted);
}

.fork-message--user .fork-role {
  color: var(--accent-fork);
}

/* 提问输入区 */
.composer {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.composer-input {
  width: 100%;
  min-height: 68px;
  max-height: 220px;
  padding: 9px 11px;
  border: 1px solid var(--border-strong);
  border-radius: var(--radius-sm);
  background-color: var(--bg-canvas);
  color: var(--text-primary);
  font-size: var(--text-sm);
  line-height: 1.55;
  resize: vertical;
}

.composer-input::placeholder {
  color: var(--text-muted);
}

.composer-input:focus {
  outline: none;
  border-color: var(--accent-trunk);
}

.composer-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

/* --------------------------------------------------------------------------
   7. Pi 状态提示条与 HTMX 交互过渡
   -------------------------------------------------------------------------- */
/* Pi 调用只读工具翻教材时的静默状态行 */
.pi-status {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  margin: 8px 0 12px;
  padding: 4px 10px;
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  color: var(--text-muted);
  background-color: var(--bg-subtle);
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-xs);
}

.pi-status-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background-color: var(--accent-trunk);
  animation: pulse-quiet 1.4s ease-in-out infinite;
}

@keyframes pulse-quiet {
  0%, 100% { opacity: 0.3; }
  50% { opacity: 1; }
}

/* HTMX 加载指示器 */
.htmx-indicator {
  opacity: 0;
  transition: opacity 150ms ease;
  pointer-events: none;
}

.htmx-request .htmx-indicator,
.htmx-request.htmx-indicator {
  opacity: 1;
}

/* HTMX 局部交换后的克制淡入 */
.htmx-added {
  opacity: 0;
}

.htmx-settling {
  opacity: 1;
  transition: opacity 140ms ease;
}

/* 流式输出光标（放在正在生成的文章容器末尾） */
.is-streaming::after {
  content: "";
  display: inline-block;
  width: 0.45em;
  height: 1.05em;
  margin-left: 3px;
  vertical-align: -0.18em;
  background-color: var(--accent-trunk);
  animation: caret-blink 0.9s step-end infinite;
}

@keyframes caret-blink {
  0%, 100% { opacity: 1; }
  50% { opacity: 0; }
}

/* --------------------------------------------------------------------------
   8. 窄窗口适配（笔记本分屏 / 小桌面窗口）
   -------------------------------------------------------------------------- */
@media (max-width: 1080px) {
  :root {
    --sidebar-width: 244px;
    --fork-panel-width: 330px;
  }

  .reader-scroll {
    padding: 28px 22px 80px;
  }
}

@media (max-width: 780px) {
  .app-shell,
  .app-shell.has-fork-panel {
    grid-template-columns: minmax(0, 1fr);
  }

  .sidebar {
    position: fixed;
    inset: 0 auto 0 0;
    width: var(--sidebar-width);
    z-index: 20;
  }

  .app-shell.is-sidebar-collapsed .sidebar {
    display: none;
  }

  .fork-panel {
    position: fixed;
    inset: 0 0 0 auto;
    width: min(100vw, var(--fork-panel-width));
    z-index: 25;
  }
}
```

### 附录 B 配套接入示例

**1. 学习树连接线 DOM 约定（Go `templ` 渲染参考）：**

```html
<ul class="tree">
  <li class="tree-node tree-node--root is-done">
    <button class="tree-row" hx-get="/nodes/c1" hx-target="#reader">
      <span class="tree-index">01</span>
      <span class="tree-title">词法分析与正规式</span>
    </button>
  </li>

  <li class="tree-node tree-node--root is-active" x-data="{ open: true }">
    <div class="tree-row">
      <button class="tree-toggle" :aria-expanded="open" @click="open = !open">▸</button>
      <span class="tree-index">02</span>
      <span class="tree-title" hx-get="/nodes/c2" hx-target="#reader">NFA 与子集构造法</span>
    </div>

    <ul class="tree-children" x-show="open" x-cloak>
      <li class="tree-node tree-node--fork is-on-path">
        <button class="tree-row" hx-get="/nodes/f1" hx-target="#fork-panel-body">
          <span class="tree-fork-glyph">↳</span>
          <span class="tree-title">ε-闭包为什么能消除空转移</span>
          <span class="tree-meta">3</span>
        </button>
      </li>
    </ul>
  </li>
</ul>
```

**2. 主题与衬线字体切换（Alpine.js + 防闪白）：**

```html
<!-- 放在 <head> 顶部，在引入 CSS 前读取本地偏好，防止启动闪白 -->
<script>
  const t = localStorage.getItem('theme');
  const f = localStorage.getItem('font');
  if (t) document.documentElement.dataset.theme = t;
  if (f) document.documentElement.dataset.font = f;
</script>
```

```html
<button class="btn btn--ghost"
        @click="const t = document.documentElement.dataset.theme === 'dark' ? 'light' : 'dark';
                document.documentElement.dataset.theme = t;
                localStorage.setItem('theme', t);">
  纸白 / 深色
</button>

<button class="btn btn--ghost"
        @click="const f = document.documentElement.dataset.font === 'serif' ? 'sans' : 'serif';
                document.documentElement.dataset.font = f;
                localStorage.setItem('font', f);">
  衬线 / 黑体
</button>
```