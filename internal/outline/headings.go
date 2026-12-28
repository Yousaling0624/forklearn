// Package outline provides shared chapter/section title parsing and normalization helpers
// used by the importer, curriculum planner, and store repair logic.
package outline

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var (
	// Chapter-level title patterns such as "第3章 语法分析" / "Chapter 2 Syntax".
	cnChapterLineRe = regexp.MustCompile(`^第([0-9一二三四五六七八九十百零两]+)[章篇部单元讲回](?:[\s:：、.\-].*|$)`)
	enChapterLineRe = regexp.MustCompile(`(?i)^(?:chapter|unit|part|lecture|lesson)\s+([0-9]+|[ivxlcdm]+)(?:[\s:：.\-].*|$)`)

	// Prefix-only variants used to split the chapter label from its title body.
	cnChapterPrefixRe = regexp.MustCompile(`^(第[0-9一二三四五六七八九十百零两]+[章篇部单元讲回])`)
	enChapterPrefixRe = regexp.MustCompile(`(?i)^((?:chapter|unit|part|lecture|lesson)\s+(?:[0-9]+|[ivxlcdm]+))`)

	// Split-part markers such as "（1）", "(上)", "(Part 2)".
	bracketPartMarkerRe = regexp.MustCompile(`(?i)[\(（]\s*(?:上|下|中|续|完|第?\s*[0-9]{1,2}|[一二三四五六七八九十]+|part\s*[0-9]+)\s*[\)）]`)
	// Inline split markers such as "语义分析1-属性文法" or "语义分析 2：语义分析".
	inlinePartRe = regexp.MustCompile(`^(.+?[^\s0-9])[\s_]*([0-9]{1,2})\s*[-—–:：]\s*(.+)$`)
	// Trailing split markers such as " 上", "(下)", "-2", " part 1".
	trailingPartSuffixRe = regexp.MustCompile(`(?i)(?:[\s_\-]*[\(（]\s*(?:上|下|中|续|完|第?\s*[0-9]{1,2}|[一二三四五六七八九十]+|part\s*[0-9]+)\s*[\)）]|[\s_\-]+(?:上|下|中|续|完|part\s*[0-9]+|p[0-9]+|[0-9]{1,2}))+$`)
	// A body that consists solely of a part marker, e.g. "Part 1" or "上".
	barePartBodyRe = regexp.MustCompile(`(?i)^(?:part\s*[0-9]+|p[0-9]+|上|下|中|续|完|第?\s*[0-9]{1,2}|[一二三四五六七八九十]+)(?:[\s_\-:：]+(.*))?$`)
)

// SectionNumberInfo describes a leading section number like "3.4", "3.4.1" or "5.3.2".
type SectionNumberInfo struct {
	Chapter    int    // leading chapter number N
	Section    string // first two components, e.g. "3.4"
	Full       string // all leading numeric components, e.g. "3.4.1"
	Components []int
	Depth      int
}

// ParseSectionNumber recognizes titles or filenames that start with a numeric section number
// such as "3.4 自上而下分析方法", "3.4.1 递归下降分析", or "5.3.2 ...".
// It rejects decimal-like or version-like tokens that do not have at least two dot-separated
// components and ensures the number is not immediately followed by another digit.
func ParseSectionNumber(title string) (SectionNumberInfo, bool) {
	s := strings.TrimSpace(title)
	if s == "" {
		return SectionNumberInfo{}, false
	}
	runes := []rune(s)
	i := 0
	var comps []int
	for len(comps) < 6 {
		start := i
		for i < len(runes) && runes[i] >= '0' && runes[i] <= '9' && i-start < 2 {
			i++
		}
		digits := i - start
		if digits == 0 {
			break
		}
		// Reject 3+ digit components such as "2024.01" or "3.123".
		if i < len(runes) && runes[i] >= '0' && runes[i] <= '9' {
			return SectionNumberInfo{}, false
		}
		v, err := strconv.Atoi(string(runes[start:i]))
		if err != nil {
			return SectionNumberInfo{}, false
		}
		comps = append(comps, v)
		if i+1 < len(runes) && runes[i] == '.' && runes[i+1] >= '0' && runes[i+1] <= '9' {
			i++
			continue
		}
		break
	}
	if len(comps) < 2 || comps[0] <= 0 {
		return SectionNumberInfo{}, false
	}
	// If we stopped at the component cap while another numeric component follows, reject.
	if len(comps) == 6 && i+1 < len(runes) && runes[i] == '.' && runes[i+1] >= '0' && runes[i+1] <= '9' {
		return SectionNumberInfo{}, false
	}
	parts := make([]string, len(comps))
	for idx, c := range comps {
		parts[idx] = strconv.Itoa(c)
	}
	return SectionNumberInfo{
		Chapter:    comps[0],
		Section:    fmt.Sprintf("%d.%d", comps[0], comps[1]),
		Full:       strings.Join(parts, "."),
		Components: comps,
		Depth:      len(comps),
	}, true
}

// SectionTitleBody strips a leading numeric section number from title, returning the descriptive text.
// For example "3.4.1 递归下降分析" -> "递归下降分析".
func SectionTitleBody(title string) string {
	trimmed := strings.TrimSpace(title)
	info, ok := ParseSectionNumber(trimmed)
	if !ok {
		return trimmed
	}
	runes := []rune(trimmed)
	full := []rune(info.Full)
	if len(runes) < len(full) {
		return ""
	}
	rest := string(runes[len(full):])
	rest = strings.TrimLeft(rest, " \t.、:：-—–")
	return strings.TrimSpace(rest)
}

// IsSectionNumberedTitle reports whether title starts with a numeric section number such as "3.4".
func IsSectionNumberedTitle(title string) bool {
	_, ok := ParseSectionNumber(title)
	return ok
}

// IsChapterTitle reports whether title starts with a chapter designation such as "第3章" or "Chapter 3".
func IsChapterTitle(title string) bool {
	trimmed := strings.TrimSpace(title)
	if trimmed == "" {
		return false
	}
	return cnChapterLineRe.MatchString(trimmed) || enChapterLineRe.MatchString(trimmed) ||
		cnChapterPrefixRe.MatchString(trimmed) || enChapterPrefixRe.MatchString(trimmed)
}

// ChapterNumber extracts the numeric chapter number from a chapter-style title or a
// section-numbered title, returning (0, false) when no chapter number is present.
func ChapterNumber(title string) (int, bool) {
	cleaned := CleanChapterTitle(title)
	if info, ok := ParseSectionNumber(cleaned); ok {
		return info.Chapter, true
	}
	if m := cnChapterPrefixRe.FindStringSubmatch(cleaned); len(m) >= 2 {
		inner := []rune(strings.TrimPrefix(m[1], "第"))
		if len(inner) > 1 {
			if n, ok := parseSimpleNumeral(string(inner[:len(inner)-1])); ok && n > 0 {
				return n, true
			}
		}
	}
	if m := enChapterPrefixRe.FindStringSubmatch(cleaned); len(m) >= 2 {
		fields := strings.Fields(m[1])
		if len(fields) >= 2 {
			if n, ok := parseSimpleNumeral(fields[len(fields)-1]); ok && n > 0 {
				return n, true
			}
		}
	}
	return 0, false
}

// ChapterTitleForNumber returns the canonical default chapter title for chapter n, e.g. "第3章".
func ChapterTitleForNumber(n int) string {
	return fmt.Sprintf("第%d章", n)
}

// IsBareChapterTitle reports whether title contains only a chapter designation with no chapter name,
// e.g. "第3章" or "Chapter 3".
func IsBareChapterTitle(title string) bool {
	trimmed := strings.TrimSpace(title)
	if trimmed == "" {
		return false
	}
	if loc := cnChapterPrefixRe.FindStringIndex(trimmed); loc != nil {
		return strings.TrimSpace(strings.Trim(trimmed[loc[1]:], " \t:：、.-_—–")) == ""
	}
	if loc := enChapterPrefixRe.FindStringIndex(trimmed); loc != nil {
		return strings.TrimSpace(strings.Trim(trimmed[loc[1]:], " \t:：、.-_—–")) == ""
	}
	return false
}

// SplitChapterTitle normalizes a chapter title by removing split-part suffixes and returns
// the clean chapter title along with any extracted part subtitle.
// Examples:
//
//	"第5章 语义分析（1）：属性文法和语法制导翻译" -> ("第5章 语义分析", "属性文法和语法制导翻译")
//	"第5章 语义分析(1): 属性文法和语法制导翻译"  -> ("第5章 语义分析", "属性文法和语法制导翻译")
//	"第5章 语义分析1-属性文法和语法制导翻译"     -> ("第5章 语义分析", "属性文法和语法制导翻译")
//	"第1章 词法分析(上)"                         -> ("第1章 词法分析", "")
func SplitChapterTitle(title string) (clean, subtitle string) {
	trimmed := strings.TrimSpace(title)
	if trimmed == "" {
		return "", ""
	}
	prefix, rest, ok := splitChapterPrefix(trimmed)
	if !ok {
		return trimmed, ""
	}
	body := strings.TrimSpace(rest)
	body = strings.TrimLeft(body, " \t:：、.-_—–")
	if body == "" {
		return prefix, ""
	}

	if m := barePartBodyRe.FindStringSubmatch(body); len(m) >= 2 {
		sub := strings.TrimSpace(m[1])
		sub = strings.TrimSpace(strings.TrimLeft(sub, " \t:：、.-_—–"))
		return prefix, sub
	}
	if m := barePartBodyRe.FindStringSubmatch(body); len(m) == 1 {
		return prefix, ""
	}

	if loc := bracketPartMarkerRe.FindStringSubmatchIndex(body); loc != nil {
		before := trimTitleTail(body[:loc[0]])
		after := extractPartSubtitle(body[loc[1]:])
		if before == "" {
			return prefix, after
		}
		return prefix + " " + before, after
	}

	if m := inlinePartRe.FindStringSubmatch(body); len(m) >= 4 {
		before := trimTitleTail(m[1])
		if before != "" {
			return prefix + " " + before, strings.TrimSpace(m[3])
		}
	}

	cleaned := body
	for {
		next := strings.TrimSpace(trailingPartSuffixRe.ReplaceAllString(cleaned, ""))
		if next == cleaned {
			break
		}
		cleaned = next
	}
	cleaned = trimTitleTail(cleaned)
	if cleaned == "" {
		return prefix, ""
	}
	return prefix + " " + cleaned, ""
}

// CleanChapterTitle returns SplitChapterTitle's normalized chapter title.
func CleanChapterTitle(title string) string {
	clean, _ := SplitChapterTitle(title)
	return clean
}

func splitChapterPrefix(title string) (prefix, rest string, ok bool) {
	if loc := cnChapterPrefixRe.FindStringIndex(title); loc != nil {
		return title[loc[0]:loc[1]], title[loc[1]:], true
	}
	if loc := enChapterPrefixRe.FindStringIndex(title); loc != nil {
		return title[loc[0]:loc[1]], title[loc[1]:], true
	}
	return "", "", false
}

func trimTitleTail(s string) string {
	return strings.TrimSpace(strings.TrimRight(s, " \t_—–-:：、,，.。·|/\\"))
}

func extractPartSubtitle(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimLeft(s, " \t:：、,，-—–_")
	return strings.TrimSpace(s)
}

// ChapterMergeKey returns the canonical grouping key for a chapter title so split files,
// repeated chapter headings, and section-numbered files belonging to chapter N
// (e.g. "3.4 自上而下分析方法") all merge under chapter key "ch:3".
func ChapterMergeKey(title string) string {
	cleaned := CleanChapterTitle(title)
	if cleaned == "" {
		return ""
	}
	if info, ok := ParseSectionNumber(cleaned); ok {
		return fmt.Sprintf("ch:%d", info.Chapter)
	}
	if n, ok := ChapterNumber(cleaned); ok {
		return fmt.Sprintf("ch:%d", n)
	}
	return "title:" + normalizeTitleKey(cleaned)
}

// SectionMergeKey returns a canonical grouping key for a section heading. Headings that
// share the same leading section number (e.g. "2.2.2 确定的有限自动机" and
// "2.2.2  确定的有限自动机") or the same normalized title are treated as the same section.
func SectionMergeKey(title string) string {
	trimmed := strings.TrimSpace(title)
	if trimmed == "" {
		return ""
	}
	if info, ok := ParseSectionNumber(trimmed); ok {
		return "num:" + info.Full
	}
	return "title:" + normalizeTitleKey(trimmed)
}

// CanonicalChapterTitle derives the shared chapter title for a group of split chapter titles.
func CanonicalChapterTitle(titles []string) string {
	var cleaned []string
	for _, t := range titles {
		if c, _ := SplitChapterTitle(t); strings.TrimSpace(c) != "" {
			cleaned = append(cleaned, strings.TrimSpace(c))
		}
	}
	if len(cleaned) == 0 {
		return ""
	}
	if len(cleaned) == 1 {
		return cleaned[0]
	}
	allSame := true
	for _, c := range cleaned[1:] {
		if c != cleaned[0] {
			allSame = false
			break
		}
	}
	if allSame {
		return cleaned[0]
	}
	// Prefer a descriptive title over bare "第N章" defaults when both are present.
	var descriptive []string
	for _, c := range cleaned {
		if !IsBareChapterTitle(c) {
			descriptive = append(descriptive, c)
		}
	}
	if len(descriptive) == 1 {
		return descriptive[0]
	}
	if len(descriptive) > 1 {
		cleaned = descriptive
	}
	prefix := strings.TrimSpace(commonPrefixRunes(cleaned))
	prefix = trimTitleTail(prefix)
	prefix = strings.TrimRight(prefix, "0123456789０１２３４５６７８９")
	prefix = trimTitleTail(prefix)
	if utf8.RuneCountInString(prefix) >= 4 {
		return prefix
	}
	return cleaned[0]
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

func normalizeTitleKey(title string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(title))), " ")
}

func parseSimpleNumeral(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	if n, err := strconv.Atoi(s); err == nil {
		return n, true
	}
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
