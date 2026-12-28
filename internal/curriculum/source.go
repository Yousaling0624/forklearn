package curriculum

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"forklearn/internal/i18n"
	"forklearn/internal/importer"
	"forklearn/internal/model"
)

type localizedError string

func (e localizedError) Error() string { return i18n.T(string(e)) }

// ErrBinarySourceData is returned when a node's source slice or legacy content
// contains raw binary streams, PDF headers, NUL bytes, or unreadable mojibake.
var ErrBinarySourceData error = localizedError("检测到原始教材片段为二进制或乱码旧数据，已拦截精讲生成，请重新导入或使用 AI Agent/MinerU 重新解析原文件")

// LectureTargets returns all nodes eligible for AI lecture generation in deterministic order:
//   - All non-fallback `section` nodes
//   - All non-fallback leaf `chapter` nodes (chapters that have NO child `section` nodes)
//
// Root nodes, fork nodes, fallback nodes, and chapters that contain child sections are skipped.
func isLegacySubsectionSectionNode(n model.Node) bool {
	if n.Kind != model.NodeKindSection {
		return false
	}
	info, ok := importer.ParseSectionNumber(strings.TrimSpace(n.Title))
	return ok && info.Depth > 2
}

func LectureTargets(nodes []model.Node) []model.Node {
	chaptersWithSections := make(map[string]bool)
	for _, n := range nodes {
		if n.Kind == model.NodeKindSection && !n.IsFallbackNode && strings.TrimSpace(n.ParentID) != "" &&
			!isLegacySubsectionSectionNode(n) {
			chaptersWithSections[n.ParentID] = true
		}
	}

	var targets []model.Node
	for _, n := range nodes {
		if n.IsFallbackNode {
			continue
		}
		switch n.Kind {
		case model.NodeKindSection:
			if isLegacySubsectionSectionNode(n) {
				continue
			}
			targets = append(targets, n)
		case model.NodeKindChapter:
			if !chaptersWithSections[n.ID] {
				targets = append(targets, n)
			}
		}
	}
	return targets
}

// IsLectureTarget reports whether targetID is an eligible lecture target within nodes.
func IsLectureTarget(nodes []model.Node, targetID string) bool {
	if strings.TrimSpace(targetID) == "" {
		return false
	}
	for _, n := range LectureTargets(nodes) {
		if n.ID == targetID {
			return true
		}
	}
	return false
}

// IsBinaryOrCorruptText detects raw binary signatures, NUL bytes, PDF/ZIP headers,
// invalid UTF-8, or high-mojibake text that should never be fed to AI or saved as a lecture.
func IsBinaryOrCorruptText(text string) bool {
	if text == "" {
		return false
	}
	if strings.ContainsRune(text, '\x00') || !utf8.ValidString(text) {
		return true
	}

	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return false
	}

	// Detect raw binary file headers accidentally persisted by legacy parsers.
	head := trimmed
	if len(head) > 512 {
		head = head[:512]
	}
	if strings.HasPrefix(head, "%PDF-") ||
		strings.Contains(head, "\n%PDF-") ||
		strings.HasPrefix(head, "PK\x03\x04") ||
		(strings.Contains(head, "endobj") && strings.Contains(head, "stream") && strings.Contains(head, "endstream")) {
		return true
	}

	// Count control/replacement characters even for short snippets.
	var total, bad int
	for _, r := range trimmed {
		if unicode.IsSpace(r) {
			continue
		}
		total++
		if r == unicode.ReplacementChar || r < 0x20 || (r >= 0x7F && r <= 0x9F) {
			bad++
		}
	}
	if total > 0 && float64(bad)/float64(total) > 0.05 {
		return true
	}

	// Delegate general readability check to importer.IsReadableText for non-trivial content.
	if total >= 4 && !importer.IsReadableText(trimmed) {
		return true
	}
	return false
}

// SourceSlice holds the primary textbook excerpt for a node along with optional
// neighboring lines to prevent mid-sentence or mid-formula truncation.
type SourceSlice struct {
	PrimaryText string
	PrevContext string
	NextContext string
	StartLine   int
	EndLine     int
}

// ExtractNodeSourceSlice extracts the source text for node from materials/source.md (or node.ContentMD fallback)
// and intercepts binary/corrupt legacy data before it reaches the AI engine.
func ExtractNodeSourceSlice(sourceMD string, node model.Node, contextLines int) (SourceSlice, error) {
	if contextLines < 0 {
		contextLines = 0
	}

	// Intercept legacy binary/corrupt content already stored on the node itself when source.md is absent
	// or when the node has no line mapping.
	normalizedSource := normalizeLineEndings(sourceMD)
	var lines []string
	if strings.TrimSpace(normalizedSource) != "" {
		lines = strings.Split(normalizedSource, "\n")
	}

	// 1. Primary path: exact 1-based line range from source.md.
	if len(lines) > 0 && node.SourceStartLine > 0 && node.SourceEndLine >= node.SourceStartLine {
		startIdx := clampInt(node.SourceStartLine-1, 0, len(lines)-1)
		endIdx := clampInt(node.SourceEndLine-1, startIdx, len(lines)-1)

		primary := strings.TrimSpace(strings.Join(lines[startIdx:endIdx+1], "\n"))
		if IsBinaryOrCorruptText(primary) {
			return SourceSlice{}, ErrBinarySourceData
		}
		if primary != "" {
			var prevCtx, nextCtx string
			if contextLines > 0 && startIdx > 0 {
				pStart := maxInt(0, startIdx-contextLines)
				cand := strings.TrimSpace(strings.Join(lines[pStart:startIdx], "\n"))
				if !IsBinaryOrCorruptText(cand) {
					prevCtx = cand
				}
			}
			if contextLines > 0 && endIdx+1 < len(lines) {
				nEnd := minInt(len(lines), endIdx+1+contextLines)
				cand := strings.TrimSpace(strings.Join(lines[endIdx+1:nEnd], "\n"))
				if !IsBinaryOrCorruptText(cand) {
					nextCtx = cand
				}
			}
			return SourceSlice{
				PrimaryText: primary,
				PrevContext: prevCtx,
				NextContext: nextCtx,
				StartLine:   startIdx + 1,
				EndLine:     endIdx + 1,
			}, nil
		}
	}

	// 2. Secondary path: locate matching heading in source.md by node.Title (useful for leaf chapters
	// or imported nodes without explicit line bounds).
	if len(lines) > 0 && strings.TrimSpace(node.Title) != "" {
		if startIdx, endIdx, ok := findHeadingRange(lines, node.Title, node.Kind); ok {
			primary := strings.TrimSpace(strings.Join(lines[startIdx:endIdx+1], "\n"))
			if IsBinaryOrCorruptText(primary) {
				return SourceSlice{}, ErrBinarySourceData
			}
			if primary != "" {
				var prevCtx, nextCtx string
				if contextLines > 0 && startIdx > 0 {
					pStart := maxInt(0, startIdx-contextLines)
					cand := strings.TrimSpace(strings.Join(lines[pStart:startIdx], "\n"))
					if !IsBinaryOrCorruptText(cand) {
						prevCtx = cand
					}
				}
				if contextLines > 0 && endIdx+1 < len(lines) {
					nEnd := minInt(len(lines), endIdx+1+contextLines)
					cand := strings.TrimSpace(strings.Join(lines[endIdx+1:nEnd], "\n"))
					if !IsBinaryOrCorruptText(cand) {
						nextCtx = cand
					}
				}
				return SourceSlice{
					PrimaryText: primary,
					PrevContext: prevCtx,
					NextContext: nextCtx,
					StartLine:   startIdx + 1,
					EndLine:     endIdx + 1,
				}, nil
			}
		}
	}

	// 3. Fallback to node's existing ContentMD (checking for binary/corrupt old data first).
	if strings.TrimSpace(node.ContentMD) != "" {
		if IsBinaryOrCorruptText(node.ContentMD) {
			return SourceSlice{}, ErrBinarySourceData
		}
		return SourceSlice{
			PrimaryText: strings.TrimSpace(node.ContentMD),
			StartLine:   node.SourceStartLine,
			EndLine:     node.SourceEndLine,
		}, nil
	}

	// 4. Last resort: entire source.md if readable (capped to avoid context overflow).
	if len(lines) > 0 {
		if IsBinaryOrCorruptText(normalizedSource) {
			return SourceSlice{}, ErrBinarySourceData
		}
		endIdx := minInt(len(lines)-1, 399)
		primary := strings.TrimSpace(strings.Join(lines[:endIdx+1], "\n"))
		if primary != "" {
			return SourceSlice{
				PrimaryText: primary,
				StartLine:   1,
				EndLine:     endIdx + 1,
			}, nil
		}
	}

	return SourceSlice{}, errors.New(i18n.Tf("节点「%s」缺少可用的教材原文片段", node.Title))
}

func findHeadingRange(lines []string, title string, kind model.NodeKind) (int, int, bool) {
	want := normalizeHeadingTitle(title)
	if want == "" {
		return 0, 0, false
	}
	wantChapterClean := importer.CleanChapterTitle(title)
	inCode := false
	matchIdx := -1
	matchLevel := 0

	for i, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "```") {
			inCode = !inCode
			continue
		}
		if inCode {
			continue
		}
		lvl, hTitle, ok := parseHeadingLine(trimmed)
		if !ok {
			continue
		}
		if matchIdx >= 0 {
			// Stop when encountering a heading of same or higher level.
			if lvl <= matchLevel {
				return matchIdx, i - 1, true
			}
			continue
		}
		matched := normalizeHeadingTitle(hTitle) == want
		if !matched && kind == model.NodeKindChapter {
			matched = importer.CleanChapterTitle(hTitle) == wantChapterClean
		}
		if matched {
			// Prefer chapter-level match for chapters and section-level match for sections,
			// but accept exact title match regardless of heading depth.
			if kind == model.NodeKindChapter && lvl > 2 {
				continue
			}
			matchIdx = i
			matchLevel = lvl
		}
	}
	if matchIdx >= 0 {
		return matchIdx, len(lines) - 1, true
	}
	return 0, 0, false
}

// SkeletonHeading describes a heading in source.md with its 1-based line span and head/tail preview.
type SkeletonHeading struct {
	Level     int    `json:"level"`
	Title     string `json:"title"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
	HeadText  string `json:"head_text"`
	TailText  string `json:"tail_text"`
}

// ExtractHeadingSkeleton scans source.md and extracts a compact heading skeleton with 1-based
// line numbers and short head/tail excerpts of each block so long documents can be planned
// without exceeding model context limits. Repeated page-header headings and table-of-contents
// stubs are collapsed so the skeleton reflects logical chapters and sections.
func ExtractHeadingSkeleton(sourceMD string) ([]SkeletonHeading, int) {
	normalized := normalizeLineEndings(sourceMD)
	if strings.TrimSpace(normalized) == "" {
		return nil, 0
	}
	lines := strings.Split(normalized, "\n")
	totalLines := len(lines)

	type rawHeading struct {
		level int
		title string
		idx   int // 0-based line index
	}
	var raw []rawHeading
	inCode := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inCode = !inCode
			continue
		}
		if inCode {
			continue
		}
		lvl, title, ok := parseHeadingLine(trimmed)
		if !ok || lvl > 3 {
			continue
		}
		if importer.IsNoiseHeadingTitle(title) {
			continue
		}
		raw = append(raw, rawHeading{level: lvl, title: title, idx: i})
	}

	// If no headings exist, synthesize a single skeleton block covering the entire document.
	if len(raw) == 0 {
		head, tail := extractHeadTail(lines, 0, totalLines-1)
		return []SkeletonHeading{{
			Level:     1,
			Title:     i18n.T("课程主体内容"),
			StartLine: 1,
			EndLine:   totalLines,
			HeadText:  head,
			TailText:  tail,
		}}, totalLines
	}

	// Drop sub-headings with no meaningful body before the next heading (TOC stubs).
	filtered := make([]rawHeading, 0, len(raw))
	for i, h := range raw {
		if h.level >= 2 {
			nextIdx := len(lines)
			if i+1 < len(raw) {
				nextIdx = raw[i+1].idx
			}
			if !skeletonHeadingHasBody(lines, h.idx, nextIdx-1) {
				continue
			}
		}
		filtered = append(filtered, h)
	}
	if len(filtered) == 0 {
		filtered = raw
	}

	// Collapse consecutive repeated headings (e.g. PDF page headers).
	var merged []rawHeading
	for _, h := range filtered {
		if len(merged) > 0 {
			last := merged[len(merged)-1]
			if last.level == h.level && skeletonHeadingKey(last.level, last.title) == skeletonHeadingKey(h.level, h.title) {
				continue
			}
		}
		merged = append(merged, h)
	}

	out := make([]SkeletonHeading, 0, len(merged))
	for i, h := range merged {
		endLine := totalLines
		if i+1 < len(merged) {
			endLine = merged[i+1].idx
		}
		if endLine < h.idx+1 {
			endLine = h.idx + 1
		}
		head, tail := extractHeadTail(lines, h.idx, endLine-1)
		out = append(out, SkeletonHeading{
			Level:     h.level,
			Title:     h.title,
			StartLine: h.idx + 1,
			EndLine:   endLine,
			HeadText:  head,
			TailText:  tail,
		})
	}
	return out, totalLines
}

func skeletonHeadingKey(level int, title string) string {
	if level == 1 {
		// A top-level numbered section heading (e.g. "# 3.4 ...") is not a chapter heading and
		// must not be collapsed against "# 第3章 ..." just because both share chapter group ch:3.
		if importer.IsSectionNumberedTitle(title) {
			return importer.SectionMergeKey(title)
		}
		return importer.ChapterMergeKey(title)
	}
	return importer.SectionMergeKey(title)
}

func skeletonHeadingHasBody(lines []string, startIdx, endIdx int) bool {
	for i := startIdx + 1; i <= endIdx && i < len(lines); i++ {
		t := strings.TrimSpace(lines[i])
		if t == "" || t == "---" || t == "***" || t == "___" {
			continue
		}
		allDigits := true
		for _, r := range t {
			if r < '0' || r > '9' {
				allDigits = false
				break
			}
		}
		if allDigits {
			continue
		}
		return true
	}
	return false
}

func extractHeadTail(lines []string, startIdx, endIdx int) (string, string) {
	var body []string
	for i := startIdx; i <= endIdx && i < len(lines); i++ {
		t := strings.TrimSpace(lines[i])
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		body = append(body, t)
	}
	if len(body) == 0 {
		return "", ""
	}
	head := truncateRunes(strings.Join(body[:minInt(len(body), 3)], " "), 160)
	tail := ""
	if len(body) > 3 {
		tail = truncateRunes(strings.Join(body[maxInt(0, len(body)-2):], " "), 120)
	}
	return head, tail
}

func parseHeadingLine(trimmed string) (int, string, bool) {
	if !strings.HasPrefix(trimmed, "#") {
		return 0, "", false
	}
	lvl := 0
	for lvl < len(trimmed) && trimmed[lvl] == '#' {
		lvl++
	}
	if lvl == 0 || lvl > 6 || lvl >= len(trimmed) || trimmed[lvl] != ' ' {
		return 0, "", false
	}
	title := strings.TrimSpace(trimmed[lvl+1:])
	title = strings.TrimRight(title, "# ")
	if title == "" {
		return 0, "", false
	}
	return lvl, title, true
}

func normalizeHeadingTitle(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	s = strings.TrimLeft(s, "# ")
	return strings.Join(strings.Fields(s), " ")
}

func normalizeLineEndings(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

func truncateRunes(s string, max int) string {
	rs := []rune(s)
	if len(rs) <= max {
		return s
	}
	return strings.TrimSpace(string(rs[:max])) + "…"
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
