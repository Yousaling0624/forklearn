package importer

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	// Chapter-level plain-text patterns (converted to "# ...").
	cnChapterLineRe = regexp.MustCompile(`^第([0-9一二三四五六七八九十百零两]+)[章篇部单元讲回](?:[\s:：、.\-].*|$)`)
	enChapterLineRe = regexp.MustCompile(`(?i)^(?:chapter|unit|part|lecture|lesson)\s+([0-9]+|[ivxlcdm]+)(?:[\s:：.\-].*|$)`)

	// Section-level plain-text patterns (converted to "## ...").
	cnSectionLineRe  = regexp.MustCompile(`^第[0-9一二三四五六七八九十百零两]+节(?:[\s:：、.\-].*|$)`)
	numSectionLineRe = regexp.MustCompile(`^[0-9]{1,2}\.[0-9]{1,2}(?:\.[0-9]{1,2})?[\s、:：]+\S.*`)
	cnEnumSectionRe  = regexp.MustCompile(`^[一二三四五六七八九十]+、\s*\S.*`)

	// Trailing part/split markers stripped when computing chapter merge keys.
	partSuffixRe = regexp.MustCompile(`(?i)(?:[\s_\-]*[\(（](?:上|下|中|续|完|[0-9]+|[一二三四五六七八九十]+|part\s*[0-9]+)[\)）]|[\s_\-]+(?:上|下|中|part\s*[0-9]+|p[0-9]+|[0-9]+))+$`)

	// Leading section numbering such as "3.2.2" or "2.4.1" used to collapse repeated headings.
	sectionNumberRe = regexp.MustCompile(`^([0-9]{1,2}(?:\.[0-9]{1,2})+)`)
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

func stripPartSuffix(title string) string {
	cleaned := strings.TrimSpace(partSuffixRe.ReplaceAllString(strings.TrimSpace(title), ""))
	if cleaned == "" {
		return strings.TrimSpace(title)
	}
	return cleaned
}

// ChapterMergeKey returns the canonical grouping key for a chapter title so split files
// or repeated chapter headings merge under a single chapter node.
func ChapterMergeKey(title string) string { return chapterMergeKey(title) }

// SectionMergeKey returns a canonical grouping key for a section heading. Headings that
// share the same leading section number (e.g. "2.2.2 确定的有限自动机" and
// "2.2.2  确定的有限自动机") or the same normalized title are treated as the same section,
// which collapses page-header repeats in PDF-extracted Markdown.
func SectionMergeKey(title string) string {
	trimmed := strings.TrimSpace(title)
	if trimmed == "" {
		return ""
	}
	if m := sectionNumberRe.FindStringSubmatch(trimmed); len(m) >= 2 {
		return "num:" + m[1]
	}
	return "title:" + normalizeHeadingKey(trimmed)
}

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
func CanonicalChapterTitle(titles []string) string { return canonicalChapterTitle(titles) }

// canonicalChapterTitle derives the shared chapter title for a group of split files,
// e.g. ["第3章 语法分析1-文法", "第3章 语法分析2-概论与常用集合"] -> "第3章 语法分析".
func canonicalChapterTitle(titles []string) string {
	var cleaned []string
	for _, t := range titles {
		if s := strings.TrimSpace(t); s != "" {
			cleaned = append(cleaned, s)
		}
	}
	if len(cleaned) == 0 {
		return ""
	}
	if len(cleaned) == 1 {
		return stripPartSuffix(cleaned[0])
	}
	prefix := strings.TrimSpace(commonPrefixRunes(cleaned))
	prefix = strings.TrimSpace(strings.TrimRight(prefix, " \t-_—–:：、.·,，/\\|([（【{0123456789０１２３４５６７８９"))
	if len([]rune(prefix)) >= 4 {
		return prefix
	}
	return stripPartSuffix(cleaned[0])
}

func commonPrefixRunes(values []string) string {
	if len(values) == 0 {
		return ""
	}
	base := []rune(values[0])
	n := len(base)
	for _, v := range values[1:] {
		r := []rune(v)
		if len(r) < n {
			n = len(r)
		}
		for i := 0; i < n; i++ {
			if r[i] != base[i] {
				n = i
				break
			}
		}
	}
	return string(base[:n])
}

// chapterMergeKey returns a canonical grouping key for a chapter title so split files
// belonging to the same chapter (e.g. "第1章 词法分析(上)" and "第一章 词法分析(下)",
// or "Chapter 2 Part 1" and "Chapter 2 Part 2") merge under a single chapter node.
func chapterMergeKey(title string) string {
	base := stripPartSuffix(title)
	if base == "" {
		return ""
	}
	if m := cnChapterLineRe.FindStringSubmatch(base); len(m) >= 2 {
		if n, ok := parseSimpleNumeral(m[1]); ok && n > 0 {
			return fmt.Sprintf("ch:%d", n)
		}
	}
	if m := enChapterLineRe.FindStringSubmatch(base); len(m) >= 2 {
		if n, ok := parseSimpleNumeral(m[1]); ok && n > 0 {
			return fmt.Sprintf("ch:%d", n)
		}
	}
	return "title:" + strings.ToLower(strings.Join(strings.Fields(base), " "))
}

func parseSimpleNumeral(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	if n, err := strconv.Atoi(s); err == nil {
		return n, true
	}
	// Try Chinese numerals (一..九百九十九).
	cnDigits := map[rune]int{
		'零': 0, '一': 1, '二': 2, '两': 2, '三': 3, '四': 4,
		'五': 5, '六': 6, '七': 7, '八': 8, '九': 9,
	}
	total := 0
	cur := 0
	matchedAny := false
	for _, r := range s {
		if d, ok := cnDigits[r]; ok {
			cur = d
			matchedAny = true
			continue
		}
		switch r {
		case '十':
			if cur == 0 {
				cur = 1
			}
			total += cur * 10
			cur = 0
			matchedAny = true
		case '百':
			if cur == 0 {
				cur = 1
			}
			total += cur * 100
			cur = 0
			matchedAny = true
		default:
			matchedAny = false
			total = 0
			cur = 0
			goto tryRoman
		}
	}
	if matchedAny {
		return total + cur, true
	}

tryRoman:
	romanVals := map[rune]int{'I': 1, 'V': 5, 'X': 10, 'L': 50, 'C': 100, 'D': 500, 'M': 1000}
	upper := strings.ToUpper(s)
	rTotal := 0
	prev := 0
	runes := []rune(upper)
	for i := len(runes) - 1; i >= 0; i-- {
		v, ok := romanVals[runes[i]]
		if !ok {
			return 0, false
		}
		if v < prev {
			rTotal -= v
		} else {
			rTotal += v
		}
		prev = v
	}
	if rTotal > 0 {
		return rTotal, true
	}
	return 0, false
}
