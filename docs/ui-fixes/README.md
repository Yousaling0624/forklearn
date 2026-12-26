# UI 问题修复效果截图（22 项）

截图使用独立临时数据目录（`%TEMP%\forklearn-shot\AppData`）运行 `build/ForkLearn.exe` 实拍，窗口 1270×820，窄窗口截图缩小到 1080×820。
临时环境未安装 MinerU/MarkItDown，因此界面中显示「未安装」；「启动 MinerU 服务」按钮在已安装 MinerU 的机器上出现在错误横幅与设置页，研读页的「启动 MinerU 服务」按钮则始终在失败原因为本地服务未运行时显示。

| 截图 | 对应问题 |
| --- | --- |
| [01-tree-overview.png](01-tree-overview.png) | 18 节点标题不再省略号截断；节点卡片按标题自适应宽度；工具栏「新建分支」等统一命名；底栏提示改为「奇数章排在上方、偶数章排在下方」 |
| [02-tree-hover-card.png](02-tree-hover-card.png) | 2/8/10 悬停卡片不再出现「[待整理]」「第 N 章 · 下翼」等内部术语，摘要文案人性化；13 根节点分支计数只统计直接子分支 |
| [03-tree-collapse-all-empty-hint.png](03-tree-collapse-all-empty-hint.png) | 18 「收起章」在无可收起小节时明确提示「当前章节没有下级小节，无需收起」且不改变状态 |
| [04-replan-confirm-dialog.png](04-replan-confirm-dialog.png) | 18 「重排大纲」增加二次确认弹窗，危险操作按钮标红 |
| [05-narrow-tree-autofit.png](05-narrow-tree-autofit.png) | 4/18 窄窗口下拓扑自动重新适配（73% → 61%），整棵树完整显示在画布内 |
| [06-study-fallback-reader.png](06-study-fallback-reader.png) | 1/2/8/9/14 解析失败节点：说明改为「本地 MinerU 服务未运行」，提供「启动 MinerU 服务」按钮；修复「raw/xxx.pdf 目录」文案为 raw 文件夹；根节点不再是「已导入 0 个章节」；目录标题两行显示 |
| [07-narrow-study-split.png](07-narrow-study-split.png) | 4 窄窗口研读分屏：目录、正文、右侧面板三栏均可见，操作按钮不被裁切，输入框占位文案随窄布局缩短 |
| [08-forks-tab-empty-state.png](08-forks-tab-empty-state.png) | 7 分支标签空状态改为指向右上角「新建分支」与「转为分支」 |
| [09-quiz-tab-empty-state.png](09-quiz-tab-empty-state.png) | 22 随堂习题 0 题时不再显示 3 个筛选下拉，只保留范围切换与空状态说明；「Fork 精讲」更名为「分支精讲」 |
| [10-new-branch-dialog.png](10-new-branch-dialog.png) | 12/14/15 新建追问分支弹窗：示例占位符改为通用问法、右上角带「关闭」、按钮统一为「新建分支」 |
| [11-new-branch-empty-validation.png](11-new-branch-empty-validation.png) | 6 空表单提交时校验提示「请填写分支标题或首轮追问」，不再生成「追问：[待整理]…」 |
| [12-new-course-dialog.png](12-new-course-dialog.png) | 15 新建课程弹窗补齐右上角「关闭」按钮 |
| [13-import-dialog.png](13-import-dialog.png) | 15/19 导入资料弹窗补齐右上角「关闭」；解析引擎选项自动换行；拖拽提示独立成行不再折行错位 |
| [14-settings-parser-tab.png](14-settings-parser-tab.png) | 3/11 设置弹窗固定高度、切换标签不再漂移；解析引擎选择器复用换行芯片；补齐右上角「关闭」 |
| [15-settings-cli-tab.png](15-settings-cli-tab.png) | 3/11 本地 CLI 引擎标签；登录状态文案与顶部引擎菜单一致（已登录/未登录/未安装） |
| [16-settings-providers-tab.png](16-settings-providers-tab.png) | 3 自定义模型源标签可直接切换 |
| [17-settings-switch-back-parser-tab.png](17-settings-switch-back-parser-tab.png) | 3 从「自定义模型源」切回「文档解析与存储」正常，弹窗位置不变 |
