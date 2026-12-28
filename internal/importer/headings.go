package importer

import (
	"regexp"
	"strings"

	"forklearn/internal/outline"
)

var (
	// Chapter-level plain-text patterns (converted to "# ...").
	cnChapterLineRe = regexp.MustCompile(`^第([0-9一二三四五六七八九十百零两]+)[章篇部单元讲回](?:[\s:：、.\-].*|$)`)
	enChapterLineRe = regexp.MustCompile(`(?i)^(?:chapter|unit|part|lecture|lesson)\s+([0-9]+|[ivxlcdm]+)(?:[\s:：.\-].*|$)`)

	// Section-level plain-text patterns (converted to "## ...").
	cnSectionLineRe  = regexp.MustCompile(`^第[0-9一二三四五六七八九十百零两]+节(?:[\s:：、.\-].*|$)`)
	numSectionLineRe = regexp.MustCompile(`^[0-9]{1,2}\.[0-9]{1,2}(?:\.[0-9]{1,2})?[\s、:：]+\S.*`)
	cnEnumSectionRe  = regexp.MustCompile(`^[一二三四五六七八九十]+、\s*\S.*`)
)

// NormalizeHeadings promotes recognizable plain-text chapter and section headings
// (such as "第一章 ...", "Chapter 1 ...", "第一节 ...", "1.1 ...") into standard
// Markdown "#" and "##" headings, while preserving existing Markdown headings and
// fenced code blocks untouched.
func NormalizeHeadings(md string) string {
	if strings.TrimSpace(md) == "" {
		return md
	}
	lines := strings.Split(normalizeLineEndings(md), "\n")
	inFence := false
	changed := false

	for i, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence || trimmed == "" {
			continue
		}
		// Keep existing Markdown headings, lists, blockquotes, and tables untouched.
		if strings.HasPrefix(trimmed, "#") ||
			strings.HasPrefix(trimmed, "- ") ||
			strings.HasPrefix(trimmed, "* ") ||
			strings.HasPrefix(trimmed, "+ ") ||
			strings.HasPrefix(trimmed, "> ") ||
			strings.HasPrefix(trimmed, "|") ||
			strings.HasPrefix(trimmed, "•") ||
			strings.HasPrefix(trimmed, "![") {
			continue
		}

		if lvl := detectPlainHeadingLevel(trimmed); lvl == 1 {
			lines[i] = "# " + trimmed
			changed = true
		} else if lvl == 2 {
			lines[i] = "## " + trimmed
			changed = true
		}
	}

	if !changed {
		return md
	}
	return strings.Join(lines, "\n")
}

func detectPlainHeadingLevel(trimmed string) int {
	runes := []rune(trimmed)
	if len(runes) < 2 || len(runes) > 80 {
		return 0
	}
	last := runes[len(runes)-1]
	switch last {
	case '。', '，', ',', ';', '；', '!', '！', '?', '？':
		return 0
	}

	if cnChapterLineRe.MatchString(trimmed) || enChapterLineRe.MatchString(trimmed) {
		return 1
	}
	if cnSectionLineRe.MatchString(trimmed) || numSectionLineRe.MatchString(trimmed) {
		return 2
	}
	if len(runes) <= 45 && cnEnumSectionRe.MatchString(trimmed) {
		return 2
	}
	return 0
}

// countTopLevelHeadings returns the number of "# " headings outside fenced code blocks,
// along with the first heading text if present.
func countTopLevelHeadings(md string) (int, string) {
	inFence := false
	count := 0
	firstTitle := ""
	for _, line := range strings.Split(md, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if !inFence && strings.HasPrefix(trimmed, "# ") {
			count++
			if firstTitle == "" {
				firstTitle = strings.TrimSpace(strings.TrimPrefix(trimmed, "# "))
			}
		}
	}
	return count, firstTitle
}

func hasSecondLevelHeading(md string) bool {
	inFence := false
	for _, line := range strings.Split(md, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if !inFence && strings.HasPrefix(trimmed, "## ") {
			return true
		}
	}
	return false
}

// stripFirstTopLevelHeading removes the first "# ..." line (outside code fences) from md.
func stripFirstTopLevelHeading(md string) string {
	lines := strings.Split(md, "\n")
	inFence := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if !inFence && strings.HasPrefix(trimmed, "# ") {
			rest := append(lines[:i], lines[i+1:]...)
			return strings.TrimSpace(strings.Join(rest, "\n"))
		}
	}
	return strings.TrimSpace(md)
}

// ChapterMergeKey returns the canonical grouping key for a chapter title so split files,
// repeated chapter headings, and section-numbered files belonging to chapter N
// (e.g. "3.4 自上而下分析方法") merge under a single chapter node.
func ChapterMergeKey(title string) string { return outline.ChapterMergeKey(title) }

// SectionMergeKey returns a canonical grouping key for a section heading. Headings that
// share the same leading section number (e.g. "2.2.2 确定的有限自动机" and
// "2.2.2  确定的有限自动机") or the same normalized title are treated as the same section,
// which collapses page-header repeats in PDF-extracted Markdown.
func SectionMergeKey(title string) string { return outline.SectionMergeKey(title) }

// CleanChapterTitle returns the normalized chapter title with split-part suffixes removed.
func CleanChapterTitle(title string) string { return outline.CleanChapterTitle(title) }

// SplitChapterTitle returns the normalized chapter title and any separated part subtitle.
func SplitChapterTitle(title string) (string, string) { return outline.SplitChapterTitle(title) }

// ParseSectionNumber recognizes leading numeric section numbers such as "3.4 ...".
func ParseSectionNumber(title string) (outline.SectionNumberInfo, bool) {
	return outline.ParseSectionNumber(title)
}

// IsChapterTitle reports whether title starts with a chapter designation such as "第3章".
func IsChapterTitle(title string) bool { return outline.IsChapterTitle(title) }

// IsSectionNumberedTitle reports whether title starts with a numeric section number such as "3.4".
func IsSectionNumberedTitle(title string) bool { return outline.IsSectionNumberedTitle(title) }

// IsNoiseHeadingTitle reports whether a heading is a table-of-contents or otherwise
// non-content label that should not become a section node.
func IsNoiseHeadingTitle(title string) bool {
	switch normalizeHeadingKey(title) {
	case "", "目录", "Ŀ¼", "目 录", "本章目录", "本节目录", "本章内容", "contents", "table of contents":
		return true
	}
	return false
}

func normalizeHeadingKey(title string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(title))), " ")
}

// CanonicalChapterTitle derives the shared chapter title for a group of split files.
func CanonicalChapterTitle(titles []string) string { return outline.CanonicalChapterTitle(titles) }

func chapterMergeKey(title string) string          { return outline.ChapterMergeKey(title) }
func canonicalChapterTitle(titles []string) string { return outline.CanonicalChapterTitle(titles) }

// parseMarkdownHeadingLine parses an ATX Markdown heading line ("# Title", "## Title", ...).
// It returns the heading level and trimmed title text.
func parseMarkdownHeadingLine(trimmed string) (level int, title string, ok bool) {
	if !strings.HasPrefix(trimmed, "#") {
		return 0, "", false
	}
	for level < len(trimmed) && trimmed[level] == '#' {
		level++
	}
	if level == 0 || level > 6 || level >= len(trimmed) || trimmed[level] != ' ' {
		return 0, "", false
	}
	title = strings.TrimSpace(trimmed[level+1:])
	if title == "" {
		return 0, "", false
	}
	return level, title, true
}
