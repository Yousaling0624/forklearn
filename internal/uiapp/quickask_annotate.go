package uiapp

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"forklearn/internal/model"
)

const quickAskLinkPrefix = "quickask://"

// mdMappedRune is one rune of the plain text derived from Markdown, with the
// byte range in the normalized source it came from and whether prose
// annotation is allowed on it.
type mdMappedRune struct {
	r           rune
	start, end  int
	annotatable bool
}

// AnnotateQuickAsksInMarkdown wraps saved QuickAsk quotes found in md's prose
// with clickable <mark> links whose destination is quickask://<qaID>.
// It returns display Markdown only; stored Markdown is never modified.
// Matches inside fenced code, inline code, math, existing links/images and
// HTML tags are skipped, and quotes that would break inline link syntax are
// skipped as well. Overlapping matches on the same excerpt are grouped into a
// single link whose destination is the first matching QuickAsk.
func AnnotateQuickAsksInMarkdown(md string, qas []model.QuickAsk) string {
	if strings.TrimSpace(md) == "" || len(qas) == 0 {
		return md
	}
	norm := strings.ReplaceAll(md, "\r\n", "\n")
	plain, info := buildMappedPlainText(norm)
	if len(plain) == 0 {
		return md
	}
	plainStr := string(plain)

	type rawSpan struct {
		start, end           int
		plainStart, plainEnd int
		qaID                 string
		order                int
	}
	var spans []rawSpan
	for idx, qa := range qas {
		qaID := strings.TrimSpace(qa.ID)
		if !isSafeQuickAskID(qaID) {
			continue
		}
		anchor := QuoteAnchor{
			QuoteText:  qa.QuoteText,
			PrefixText: qa.PrefixText,
			SuffixText: qa.SuffixText,
			Occurrence: qa.Occurrence,
		}
		start, end, found := LocateQuoteAnchor(plainStr, anchor)
		if !found || start < 0 || end > len(info) || start >= end {
			continue
		}
		if !spanAnnotatable(norm, info, start, end) {
			continue
		}
		spans = append(spans, rawSpan{
			start:      info[start].start,
			end:        info[end-1].end,
			plainStart: start,
			plainEnd:   end,
			qaID:       qaID,
			order:      idx,
		})
	}
	if len(spans) == 0 {
		return md
	}
	sort.SliceStable(spans, func(i, j int) bool {
		if spans[i].start != spans[j].start {
			return spans[i].start < spans[j].start
		}
		if spans[i].end != spans[j].end {
			return spans[i].end < spans[j].end
		}
		return spans[i].order < spans[j].order
	})

	type spanGroup struct {
		start, end           int
		plainStart, plainEnd int
		primaryID            string
	}
	var groups []spanGroup
	for _, sp := range spans {
		if len(groups) > 0 {
			last := &groups[len(groups)-1]
			if sp.start < last.end {
				if sp.end > last.end {
					last.end = sp.end
				}
				if sp.plainStart < last.plainStart {
					last.plainStart = sp.plainStart
				}
				if sp.plainEnd > last.plainEnd {
					last.plainEnd = sp.plainEnd
				}
				continue
			}
		}
		groups = append(groups, spanGroup{
			start:      sp.start,
			end:        sp.end,
			plainStart: sp.plainStart,
			plainEnd:   sp.plainEnd,
			primaryID:  sp.qaID,
		})
	}

	valid := groups[:0]
	for _, g := range groups {
		if !spanAnnotatable(norm, info, g.plainStart, g.plainEnd) {
			continue
		}
		rawStart := info[g.plainStart].start
		rawEnd := info[g.plainEnd-1].end
		if rawStart < 0 || rawEnd > len(norm) || rawStart >= rawEnd {
			continue
		}
		g.start, g.end = rawStart, rawEnd
		valid = append(valid, g)
	}
	if len(valid) == 0 {
		return md
	}

	var b strings.Builder
	cursor := 0
	for _, g := range valid {
		if g.start < cursor {
			continue
		}
		b.WriteString(norm[cursor:g.start])
		b.WriteString("[<mark>")
		b.WriteString(norm[g.start:g.end])
		b.WriteString("</mark>](" + quickAskLinkPrefix + g.primaryID + ")")
		cursor = g.end
	}
	b.WriteString(norm[cursor:])
	return b.String()
}

func isSafeQuickAskID(id string) bool {
	if id == "" {
		return false
	}
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			continue
		}
		return false
	}
	return true
}

func spanAnnotatable(md string, info []mdMappedRune, start, end int) bool {
	if start < 0 || end > len(info) || start >= end {
		return false
	}
	for k := start; k < end; k++ {
		if !info[k].annotatable {
			return false
		}
	}
	rawStart := info[start].start
	rawEnd := info[end-1].end
	if rawStart < 0 || rawEnd > len(md) || rawStart >= rawEnd {
		return false
	}
	return validAnnotatedRaw(md[rawStart:rawEnd])
}

// validAnnotatedRaw rejects spans whose raw Markdown would break the inline
// link syntax we wrap around them.
func validAnnotatedRaw(raw string) bool {
	if raw == "" {
		return false
	}
	for _, r := range raw {
		switch r {
		case '\n', '\r', '[', ']', '`':
			return false
		}
	}
	return true
}

// buildMappedPlainText mirrors MarkdownToPlainText's transformations while
// recording where each resulting rune came from in md, and marking code,
// math, links/images and HTML tags as non-annotatable.
func buildMappedPlainText(md string) ([]rune, []mdMappedRune) {
	var plain []rune
	var info []mdMappedRune
	emit := func(r rune, start, end int, annot bool) {
		plain = append(plain, r)
		info = append(info, mdMappedRune{r: r, start: start, end: end, annotatable: annot})
	}
	// emitRange copies md[start:end] while applying the global emphasis and
	// backtick stripping MarkdownToPlainText performs.
	emitRange := func(start, end int, annot bool) {
		for i := start; i < end; {
			if i+1 < end && ((md[i] == '*' && md[i+1] == '*') || (md[i] == '_' && md[i+1] == '_')) {
				i += 2
				continue
			}
			if md[i] == '`' {
				i++
				continue
			}
			r, size := utf8.DecodeRuneInString(md[i:end])
			if r == utf8.RuneError && size == 1 {
				size = 1
			}
			emit(r, i, i+size, annot)
			i += size
		}
	}

	n := len(md)
	i := 0
	lineStart := true
	inFence := false
	for i < n {
		if lineStart {
			lineEnd := n
			if k := strings.IndexByte(md[i:], '\n'); k >= 0 {
				lineEnd = i + k
			}
			if strings.HasPrefix(md[i:lineEnd], "```") {
				i = lineEnd
				inFence = !inFence
				lineStart = false
				continue
			}
			i = stripMarkdownBlockPrefixes(md, i, lineEnd)
			lineStart = false
			continue
		}

		c := md[i]
		switch {
		case c == '\n':
			emit('\n', i, i+1, false)
			i++
			lineStart = true
		case c == '<':
			if end := matchInlineHTMLTag(md, i); end > 0 {
				emitRange(i, end, false)
				i = end
				continue
			}
			r, size := utf8.DecodeRuneInString(md[i:])
			if r == utf8.RuneError && size == 1 {
				size = 1
			}
			emit(r, i, i+size, !inFence)
			i += size
		case c == '!' && i+1 < n && md[i+1] == '[':
			if txtStart, txtEnd, next, ok := matchMarkdownLink(md, i+1); ok {
				emitRange(txtStart, txtEnd, false)
				i = next
				continue
			}
			emit('!', i, i+1, !inFence)
			i++
		case c == '[':
			if txtStart, txtEnd, next, ok := matchMarkdownLink(md, i); ok && txtEnd > txtStart {
				emitRange(txtStart, txtEnd, false)
				i = next
				continue
			}
			emit('[', i, i+1, !inFence)
			i++
		case c == '`':
			q := 0
			for i+q < n && md[i+q] == '`' {
				q++
			}
			if closeAt := findBacktickClose(md, i+q, q); closeAt >= 0 {
				emitRange(i+q, closeAt, false)
				i = closeAt + q
				continue
			}
			// MarkdownToPlainText removes every backtick, matched or not.
			i += q
		case c == '$' && i+1 < n && md[i+1] == '$':
			if rel := strings.Index(md[i+2:], "$$"); rel >= 0 {
				end := i + 2 + rel + 2
				emitRange(i, end, false)
				i = end
				continue
			}
			emit('$', i, i+1, !inFence)
			i++
		case c == '$':
			if closeAt := findInlineMathClose(md, i); closeAt > i {
				emitRange(i, closeAt+1, false)
				i = closeAt + 1
				continue
			}
			emit('$', i, i+1, !inFence)
			i++
		case c == '\\' && i+1 < n && (md[i+1] == '[' || md[i+1] == '('):
			// TeX display/inline math opened by \[ ... \] or \( ... \): keep
			// the whole span non-annotatable so quick-ask links never split TeX.
			closeCh := byte(']')
			if md[i+1] == '(' {
				closeCh = ')'
			}
			if closeAt := findLatexMathClose(md, i+2, closeCh); closeAt >= 0 {
				emitRange(i, closeAt+2, false)
				i = closeAt + 2
				continue
			}
			emit('\\', i, i+1, !inFence)
			i++
		case c == '*' && i+1 < n && md[i+1] == '*':
			i += 2
		case c == '_' && i+1 < n && md[i+1] == '_':
			i += 2
		default:
			r, size := utf8.DecodeRuneInString(md[i:])
			if r == utf8.RuneError && size == 1 {
				size = 1
			}
			emit(r, i, i+size, !inFence)
			i += size
		}
	}

	s, e := 0, len(plain)
	for s < e && unicode.IsSpace(plain[s]) {
		s++
	}
	for e > s && unicode.IsSpace(plain[e-1]) {
		e--
	}
	return plain[s:e], info[s:e]
}

// stripMarkdownBlockPrefixes removes a leading heading, blockquote or list
// marker from the line md[start:end], in the same order as MarkdownToPlainText.
func stripMarkdownBlockPrefixes(md string, start, end int) int {
	i := start

	// Heading: ^\s{0,3}#{1,6}\s+
	j := i
	spaces := 0
	for j < end && spaces < 3 && (md[j] == ' ' || md[j] == '\t') {
		j++
		spaces++
	}
	h := 0
	for j+h < end && h < 6 && md[j+h] == '#' {
		h++
	}
	if h > 0 && j+h < end && (md[j+h] == ' ' || md[j+h] == '\t') {
		k := j + h
		for k < end && (md[k] == ' ' || md[k] == '\t') {
			k++
		}
		i = k
	}

	// Blockquote: ^\s*>\s?
	j = i
	for j < end && (md[j] == ' ' || md[j] == '\t') {
		j++
	}
	if j < end && md[j] == '>' {
		j++
		if j < end && (md[j] == ' ' || md[j] == '\t') {
			j++
		}
		i = j
	}

	// List: ^\s*([-*+]|\d+\.)\s+
	j = i
	for j < end && (md[j] == ' ' || md[j] == '\t') {
		j++
	}
	markerEnd := -1
	if j < end {
		switch {
		case md[j] == '-' || md[j] == '*' || md[j] == '+':
			markerEnd = j + 1
		case md[j] >= '0' && md[j] <= '9':
			k := j
			for k < end && md[k] >= '0' && md[k] <= '9' {
				k++
			}
			if k < end && md[k] == '.' {
				markerEnd = k + 1
			}
		}
	}
	if markerEnd > 0 && markerEnd < end && (md[markerEnd] == ' ' || md[markerEnd] == '\t') {
		k := markerEnd
		for k < end && (md[k] == ' ' || md[k] == '\t') {
			k++
		}
		i = k
	}
	return i
}

// matchMarkdownLink matches [text](url) starting at openBracket, returning the
// text range and the byte offset just after the closing ')'.
func matchMarkdownLink(md string, openBracket int) (textStart, textEnd, next int, ok bool) {
	if openBracket < 0 || openBracket >= len(md) || md[openBracket] != '[' {
		return 0, 0, 0, false
	}
	relClose := strings.IndexByte(md[openBracket+1:], ']')
	if relClose < 0 {
		return 0, 0, 0, false
	}
	closeBracket := openBracket + 1 + relClose
	if closeBracket+1 >= len(md) || md[closeBracket+1] != '(' {
		return 0, 0, 0, false
	}
	relParen := strings.IndexByte(md[closeBracket+2:], ')')
	if relParen < 0 {
		return 0, 0, 0, false
	}
	closeParen := closeBracket + 2 + relParen
	return openBracket + 1, closeBracket, closeParen + 1, true
}

func matchInlineHTMLTag(md string, start int) int {
	if start < 0 || start >= len(md) || md[start] != '<' {
		return 0
	}
	j := start + 1
	if j < len(md) && md[j] == '/' {
		j++
	}
	if j >= len(md) {
		return 0
	}
	c := md[j]
	if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '!' || c == '?') {
		return 0
	}
	for j < len(md) {
		if md[j] == '>' {
			return j + 1
		}
		if md[j] == '\n' {
			return 0
		}
		j++
	}
	return 0
}

func findBacktickClose(md string, from, q int) int {
	for i := from; i < len(md); {
		if md[i] != '`' {
			i++
			continue
		}
		k := 0
		for i+k < len(md) && md[i+k] == '`' {
			k++
		}
		if k == q {
			return i
		}
		i += k
	}
	return -1
}

// findLatexMathClose finds the position of the backslash-escaped closing
// delimiter (\] or \)) matching a \[ or \( opener.
func findLatexMathClose(md string, from int, closeCh byte) int {
	for j := from; j+1 < len(md); j++ {
		if md[j] == '\\' && md[j+1] == closeCh {
			return j
		}
	}
	return -1
}

func findInlineMathClose(md string, start int) int {
	for j := start + 1; j < len(md); j++ {
		c := md[j]
		if c == '\n' {
			return -1
		}
		if c != '$' {
			continue
		}
		if j > start+1 && md[j-1] == '\\' {
			continue
		}
		if j+1 < len(md) && md[j+1] == '$' {
			return -1
		}
		return j
	}
	return -1
}
