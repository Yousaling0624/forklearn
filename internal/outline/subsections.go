package outline

import "strings"

// IsSubsectionNumberedTitle reports whether title starts with a numeric section number deeper
// than the canonical N.M section level, such as "3.4.1 递归下降分析" or "5.5.4 ...".
func IsSubsectionNumberedTitle(title string) bool {
	info, ok := ParseSectionNumber(strings.TrimSpace(title))
	return ok && info.Depth > 2
}

// ParentSectionNumber returns the parent N.M section number for a numbered subsection title
// such as "3.4.1 ..." -> "3.4".
func ParentSectionNumber(title string) (string, bool) {
	info, ok := ParseSectionNumber(strings.TrimSpace(title))
	if !ok || info.Depth <= 2 {
		return "", false
	}
	return info.Section, true
}

// IsBareSectionNumberTitle reports whether title consists solely of a numeric section number
// such as "3.4" or "5.3.2" with no descriptive body.
func IsBareSectionNumberTitle(title string) bool {
	trimmed := strings.TrimSpace(title)
	info, ok := ParseSectionNumber(trimmed)
	return ok && trimmed == info.Full
}

func parseATXHeadingLine(line string) (level int, title string, ok bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || trimmed[0] != '#' {
		return 0, "", false
	}
	i := 0
	for i < len(trimmed) && trimmed[i] == '#' {
		i++
	}
	if i == 0 || i > 6 {
		return 0, "", false
	}
	if i >= len(trimmed) || (trimmed[i] != ' ' && trimmed[i] != '\t') {
		return 0, "", false
	}
	title = strings.TrimSpace(trimmed[i+1:])
	if title == "" {
		return 0, "", false
	}
	return i, title, true
}

func compactHeadingKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r <= ' ' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func normalizedHeadingKey(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(s))), " ")
}

func headingMatchesTitle(headingTitle, title string) bool {
	headingTitle = strings.TrimSpace(headingTitle)
	title = strings.TrimSpace(title)
	if headingTitle == "" || title == "" {
		return false
	}
	if normalizedHeadingKey(headingTitle) == normalizedHeadingKey(title) ||
		compactHeadingKey(headingTitle) == compactHeadingKey(title) {
		return true
	}
	hi, hok := ParseSectionNumber(headingTitle)
	ti, tok := ParseSectionNumber(title)
	if hok && tok {
		return hi.Full == ti.Full
	}
	return false
}

// ContainsHeading reports whether content contains a Markdown heading matching title by
// normalized text or by the same numeric section number (e.g. "3.4.1 ...").
func ContainsHeading(content, title string) bool {
	if strings.TrimSpace(content) == "" || strings.TrimSpace(title) == "" {
		return false
	}
	inFence := false
	for _, raw := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		_, hTitle, ok := parseATXHeadingLine(raw)
		if ok && headingMatchesTitle(hTitle, title) {
			return true
		}
	}
	return false
}

// NormalizeSubsectionHeadings rewrites top-level/nested ATX headings whose titles are numbered
// subsections deeper than N.M (e.g. "## 3.4.1 ...") into "### 3.4.1 ..." so folded subsection
// content always renders one level below its parent section. Headings inside fenced code blocks
// are left untouched.
func NormalizeSubsectionHeadings(content string) string {
	if content == "" {
		return content
	}
	lines := strings.Split(content, "\n")
	inFence := false
	changed := false
	for i, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		level, title, ok := parseATXHeadingLine(raw)
		if !ok || level > 2 {
			continue
		}
		info, isNum := ParseSectionNumber(title)
		if !isNum || info.Depth <= 2 {
			continue
		}
		prefix := raw[:len(raw)-len(strings.TrimLeft(raw, " \t"))]
		lines[i] = prefix + "### " + title
		changed = true
	}
	if !changed {
		return content
	}
	return strings.Join(lines, "\n")
}

// EnsureSectionHeading prepends "## <title>" when content does not already contain a heading
// matching title. It is used after slicing/folding section content so every section node starts
// with a recognizable section heading.
func EnsureSectionHeading(content, title string) string {
	title = strings.TrimSpace(title)
	if title == "" {
		return content
	}
	if ContainsHeading(content, title) {
		return content
	}
	trimmed := strings.TrimSpace(content)
	heading := "## " + title
	if trimmed == "" {
		return heading
	}
	return heading + "\n\n" + trimmed
}

func stripLeadingDuplicateHeading(content, title string) string {
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return ""
	}
	lines := strings.Split(trimmed, "\n")
	for len(lines) > 0 {
		firstRaw := lines[0]
		first := strings.TrimSpace(firstRaw)
		if first == "" {
			lines = lines[1:]
			continue
		}
		if _, hTitle, ok := parseATXHeadingLine(firstRaw); ok && headingMatchesTitle(hTitle, title) {
			lines = lines[1:]
			continue
		}
		if strings.TrimSpace(title) != "" && compactHeadingKey(first) == compactHeadingKey(title) {
			lines = lines[1:]
			continue
		}
		break
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func bodyAlreadyPresent(sectionText, body string) bool {
	if strings.TrimSpace(body) == "" {
		return true
	}
	if strings.Contains(sectionText, body) {
		return true
	}
	compactSection := normalizedHeadingKey(sectionText)
	compactBody := normalizedHeadingKey(body)
	return compactBody != "" && strings.Contains(compactSection, compactBody)
}

// isSiblingSubsectionHeading reports whether nextTitle is a numbered heading at the same depth
// as the current subsection but for a different section number, e.g. "3.4.2 ..." while scanning
// inside "3.4.1 ...". Unnumbered equal-level headings are treated as inner headings of the
// normalized subsection.
func isSiblingSubsectionHeading(nextTitle string, current SectionNumberInfo) bool {
	nextInfo, ok := ParseSectionNumber(strings.TrimSpace(nextTitle))
	if !ok {
		return false
	}
	return nextInfo.Depth == current.Depth && nextInfo.Full != current.Full
}

// foldIntoExistingHeading inserts body under an existing heading matching title, avoiding
// duplicate headings and duplicate content. It returns the updated content and whether a
// matching heading was found.
func foldIntoExistingHeading(parent, title, body string) (string, bool) {
	if strings.TrimSpace(parent) == "" {
		return parent, false
	}
	lines := strings.Split(parent, "\n")
	inFence := false
	headingIdx := -1
	headingLevel := 0
	headingTitle := ""
	for i, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		level, hTitle, ok := parseATXHeadingLine(raw)
		if !ok {
			continue
		}
		if headingIdx >= 0 {
			if level <= headingLevel {
				break
			}
			continue
		}
		if headingMatchesTitle(hTitle, title) {
			headingIdx = i
			headingLevel = level
			headingTitle = hTitle
		}
	}
	if headingIdx < 0 {
		return parent, false
	}
	// Normalized N.M.K subsection headings are promoted to "###", the same level as their own
	// inner headings (e.g. "### LL(1)分析器的逻辑结构及工作过程"). In that case only a sibling
	// numbered subsection heading may terminate the section, otherwise the body range would be
	// cut at the first inner heading and the already-present body would be appended again.
	headingInfo, headingNumbered := ParseSectionNumber(strings.TrimSpace(headingTitle))
	subsectionHeading := headingNumbered && headingInfo.Depth > 2 && headingLevel >= 3
	endIdx := len(lines)
	inFence = false
	for i := headingIdx + 1; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		level, nextTitle, ok := parseATXHeadingLine(lines[i])
		if !ok || level > headingLevel {
			continue
		}
		if level < headingLevel {
			endIdx = i
			break
		}
		if subsectionHeading && !isSiblingSubsectionHeading(nextTitle, headingInfo) {
			continue
		}
		endIdx = i
		break
	}
	sectionText := strings.Join(lines[headingIdx+1:endIdx], "\n")
	if strings.TrimSpace(body) == "" || bodyAlreadyPresent(sectionText, body) {
		return parent, true
	}
	insertAt := endIdx
	for insertAt > headingIdx+1 && strings.TrimSpace(lines[insertAt-1]) == "" {
		insertAt--
	}
	bodyLines := strings.Split(strings.TrimSpace(body), "\n")
	insert := make([]string, 0, len(bodyLines)+2)
	insert = append(insert, "")
	insert = append(insert, bodyLines...)
	if endIdx == insertAt && endIdx < len(lines) {
		insert = append(insert, "")
	}
	newLines := make([]string, 0, len(lines)+len(insert))
	newLines = append(newLines, lines[:insertAt]...)
	newLines = append(newLines, insert...)
	newLines = append(newLines, lines[insertAt:]...)
	return strings.Join(newLines, "\n"), true
}

// FoldSubsectionContent merges a folded N.M.K subsection into its parent N.M section's Markdown
// under a "### <subsectionTitle>" heading. Existing headings/content are preserved without
// duplicating the subsection heading or body. Leading duplicate headings in subsectionContent
// are stripped so both "# 3.4.1 ..." and already-headed "### 3.4.1 ..." inputs fold cleanly.
func FoldSubsectionContent(parentContent, subsectionTitle, subsectionContent string) string {
	title := strings.TrimSpace(subsectionTitle)
	parent := strings.TrimSpace(NormalizeSubsectionHeadings(parentContent))
	body := stripLeadingDuplicateHeading(subsectionContent, title)
	body = strings.TrimSpace(NormalizeSubsectionHeadings(body))

	if title == "" {
		if body == "" || bodyAlreadyPresent(parent, body) {
			return parent
		}
		if parent == "" {
			return body
		}
		return parent + "\n\n" + body
	}
	if updated, found := foldIntoExistingHeading(parent, title, body); found {
		return updated
	}
	block := "### " + title
	if body != "" {
		block += "\n\n" + body
	}
	if parent == "" {
		return block
	}
	return parent + "\n\n" + block
}
