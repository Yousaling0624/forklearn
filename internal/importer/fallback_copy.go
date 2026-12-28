package importer

import (
	"path/filepath"
	"strings"

	"forklearn/internal/i18n"
)

// HumanizeParseError translates raw importer / engine errors into plain-language
// hints that can be shown directly to the user (fallback nodes, error banners,
// import summaries).
func HumanizeParseError(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return i18n.T("解析工具未能处理该文件，原文件已保留，可稍后重试。")
	}
	r := strings.ToLower(trimmed)
	switch {
	case IsMinerUServiceNotRunning(trimmed):
		return i18n.T("本地 MinerU 服务未运行。可点击「启动 MinerU 服务」自动启动，或在终端运行 mineru server start 后重试。")
	case containsAnyText(r, "扫描", "未能提取可读文本", "乱码", "字体编码", "pdfnotreadable"):
		return i18n.T("PDF 可能是扫描件或字体无法识别，可安装 MinerU / MarkItDown 或配置 AI Agent 后重试。")
	case containsAnyText(r, "未检测到可用的已登录 ai agent", "未配置可用 ai agent", "未登录", "no agent"):
		return i18n.T("没有可用的 AI 引擎，请先在设置中登录本地 CLI 或配置模型源。")
	case containsAnyText(r, "mineru 本地服务启动失败", "服务启动后未就绪"):
		return i18n.T("本地 MinerU 服务未能启动。可点击「启动 MinerU 服务」重试，或展开「原始日志」查看原因。")
	case containsAnyText(r, "执行失败", "未输出 markdown"):
		return i18n.T("本地解析工具执行失败，请展开「原始日志」查看具体原因，或切换其他解析引擎重试。")
	case containsAnyText(r, "未检测到 mineru", "未检测到 markitdown", "需要 ai agent", "binary format requires", "安装 mineru", "安装 markitdown"):
		return i18n.T("该格式需要额外的解析工具，可在设置中一键安装 MinerU / MarkItDown。")
	case containsAnyText(r, "返回空内容", "无效元回复"):
		return i18n.T("AI 引擎没有返回有效内容，请稍后重试或切换引擎。")
	case containsAnyText(r, "解析错误", "parse error"):
		return i18n.T("AI 引擎返回的内容无法解析，请重试或切换引擎。")
	case containsAnyText(r, "不支持", "无法解析", "unsupported"):
		return i18n.T("暂不支持该文件格式，可转换为 PDF / DOCX / Markdown 后重试。")
	case containsAnyText(r, "context deadline exceeded", "timeout", "timed out", "超时"):
		return i18n.T("解析耗时过长，可稍后重试或切换解析引擎。")
	case containsAnyText(r, "permission denied", "access is denied", "权限"):
		return i18n.T("没有读取或写入该文件的权限，请检查文件位置与访问权限。")
	case containsAnyText(r, "no such file", "cannot find", "找不到", "不存在"):
		return i18n.T("找不到原始文件，可能已被移动或删除。")
	case containsAnyText(r, "encrypted", "password", "加密", "密码"):
		return i18n.T("文件已加密，请先解除密码保护后重试。")
	case containsAnyText(r, "归档失败"):
		return i18n.T("原文件归档失败，请检查数据目录的写入权限。")
	case containsAnyText(r, "401", "403", "api key", "unauthorized", "quota", "rate limit", "network", "dial tcp", "connection refused", "tls"):
		return i18n.T("网络或模型服务暂时不可用，请检查网络、API Key 或稍后重试。")
	default:
		return i18n.T("解析工具未能处理该文件，原文件已保留，可展开原始日志查看技术细节后重试。")
	}
}

// IsMinerUServiceNotRunning reports whether raw describes a stopped local MinerU
// doclib server, which the app can start on the user's behalf.
func IsMinerUServiceNotRunning(raw string) bool {
	r := strings.ToLower(strings.TrimSpace(raw))
	if r == "" {
		return false
	}
	return containsAnyText(r,
		"本地 mineru 服务未运行", "mineru 服务未运行", "服务未运行", "服务未在运行", "未在运行",
		"mineru server start", "本地服务启动失败", "服务启动后未就绪", "mineru server is not running",
		"mineru server not running",
	)
}

// RootSummary builds the course root node summary from parsed chapters and failed files.
func RootSummary(parsedChapters, fallbackCount int) string {
	switch {
	case parsedChapters > 0 && fallbackCount > 0:
		return i18n.Tf("已导入 %d 个章节，另有 %d 个文件未能解析，点击节点查看详情。", parsedChapters, fallbackCount)
	case parsedChapters > 0:
		return i18n.Tf("已导入 %d 个章节，点击任意节点开始研读。", parsedChapters)
	case fallbackCount > 0:
		return i18n.Tf("已导入 %d 个文件，均未能自动解析，点击节点查看原因。", fallbackCount)
	default:
		return i18n.T("尚未导入章节，可在「导入资料」中添加课程内容。")
	}
}

// FallbackNodeTitle returns the display title for a file that could not be parsed.
func FallbackNodeTitle(fileName string) string {
	stem := strings.TrimSpace(strings.TrimSuffix(filepath.Base(fileName), filepath.Ext(fileName)))
	stem = strings.TrimSpace(strings.TrimPrefix(stem, "[待整理]"))
	if stem == "" {
		stem = fileName
	}
	return stem
}

// FallbackNodeSummary returns the one-line summary stored on fallback nodes.
func FallbackNodeSummary(rawErr string) string {
	return i18n.T("该文件未能自动解析：") + HumanizeParseError(rawErr)
}

// FallbackNodeContent builds the Markdown body shown when a file could not be parsed.
func FallbackNodeContent(fileName, rawErr string) string {
	return i18n.Tf(
		"> 该文件未能自动解析，原始文件已保留在课程资料目录的 raw 文件夹中（`%s`）。\n\n**失败原因**：%s\n\n可点击上方的「重新解析」重试，或在「设置 → 文档解析与存储」中检查解析工具与 AI 引擎；也可以直接在此节点粘贴补充讲义内容。\n",
		fileName,
		HumanizeParseError(rawErr),
	)
}

// NormalizeFallbackContent rewrites legacy fallback node bodies (which exposed raw
// errors and called the raw/ file path a "目录") into the current plain-language copy.
func NormalizeFallbackContent(fileName, rawErr, content string) string {
	c := strings.TrimSpace(content)
	if c == "" {
		return FallbackNodeContent(fileName, rawErr)
	}
	legacy := strings.Contains(c, "解析失败待整理兜底节点") ||
		strings.Contains(c, "原始文件已保留在课程 `raw/") ||
		strings.Contains(c, "重新解析此文件")
	if !legacy {
		return c
	}
	return FallbackNodeContent(fileName, rawErr)
}

// CleanFallbackSummary returns a display summary for a node, humanizing legacy
// fallback summaries that embedded the raw engine error.
func CleanFallbackSummary(isFallback bool, summary string) string {
	s := strings.TrimSpace(summary)
	if !isFallback {
		return s
	}
	if strings.HasPrefix(s, "解析失败待整理兜底节点") {
		raw := strings.TrimSpace(strings.TrimPrefix(s, "解析失败待整理兜底节点："))
		raw = strings.TrimSpace(strings.TrimPrefix(raw, "解析失败待整理兜底节点:"))
		return FallbackNodeSummary(raw)
	}
	return s
}

func containsAnyText(s string, needles ...string) bool {
	for _, n := range needles {
		if strings.Contains(s, n) {
			return true
		}
	}
	return false
}
