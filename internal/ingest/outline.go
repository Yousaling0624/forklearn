package ingest

import (
	"strings"
)

// Section represents a parsed trunk chapter extracted from imported Markdown material.
type Section struct {
	Title      string
	ContentMD  string
	OrderIndex int
}

// ExtractOutline splits a Markdown document into structured trunk sections by top-level
// headings (# or ##). When no headings are present, it returns a single overview section.
func ExtractOutline(markdown, fallbackTitle string) []Section {
	markdown = strings.ReplaceAll(markdown, "\r\n", "\n")
	lines := strings.Split(markdown, "\n")

	var sections []Section
	var currentTitle string
	var buf []string
	inFence := false

	flush := func() {
		body := strings.TrimSpace(strings.Join(buf, "\n"))
		if currentTitle == "" && body == "" {
			return
		}
		title := currentTitle
		if title == "" {
			title = fallbackTitle
			if title == "" {
				title = "课程导读"
			}
		}
		sections = append(sections, Section{
			Title:      title,
			ContentMD:  body,
			OrderIndex: len(sections) + 1,
		})
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
		}
		if !inFence && (strings.HasPrefix(trimmed, "# ") || strings.HasPrefix(trimmed, "## ")) {
			if currentTitle != "" || len(buf) > 0 {
				flush()
				buf = nil
			}
			currentTitle = strings.TrimSpace(strings.TrimLeft(trimmed, "#"))
			buf = append(buf, line)
			continue
		}
		buf = append(buf, line)
	}
	flush()

	if len(sections) == 0 {
		title := fallbackTitle
		if title == "" {
			title = "课程导读"
		}
		sections = append(sections, Section{
			Title:      title,
			ContentMD:  "# " + title + "\n\n暂无正文内容，你可以在左侧导入教材或在下方发起 Fork 提问。",
			OrderIndex: 1,
		})
	}
	return sections
}
