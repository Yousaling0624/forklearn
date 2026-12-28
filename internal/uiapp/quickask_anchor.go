package uiapp

import (
	"regexp"
	"strings"

	"github.com/egoist/mygo/ui"
)

// AnchorContextRunes is the number of surrounding runes captured before and after a quote
// for dual (occurrence + fuzzy context) localization.
const AnchorContextRunes = 40

// QuoteAnchor uniquely identifies a selected excerpt inside rendered plain text.
type QuoteAnchor struct {
	QuoteText  string `json:"quote_text"`
	PrefixText string `json:"prefix_text"`
	SuffixText string `json:"suffix_text"`
	Occurrence int    `json:"occurrence"`
}

// ComputeQuoteAnchor computes the 40-rune prefix/suffix context and 1-based occurrence index
// of quoteText at startRune inside renderedPlainText.
// If startRune is negative or does not align with quoteText, the first exact match is used.
func ComputeQuoteAnchor(renderedPlainText, quoteText string, startRune int) QuoteAnchor {
	quote := strings.TrimSpace(quoteText)
	if quote == "" {
		return QuoteAnchor{Occurrence: 1}
	}
	plainRunes := []rune(renderedPlainText)
	quoteRunes := []rune(quote)
	allStarts := findAllRuneOccurrences(plainRunes, quoteRunes)

	chosenIdx := -1
	if len(allStarts) > 0 {
		if startRune >= 0 {
			bestDist := len(plainRunes) + 1
			for i, pos := range allStarts {
				dist := pos - startRune
				if dist < 0 {
					dist = -dist
				}
				if dist < bestDist {
					bestDist = dist
					chosenIdx = i
				}
			}
		} else {
			chosenIdx = 0
		}
	}

	if chosenIdx < 0 {
		return QuoteAnchor{
			QuoteText:  quote,
			Occurrence: 1,
		}
	}

	pos := allStarts[chosenIdx]
	end := pos + len(quoteRunes)

	prefStart := pos - AnchorContextRunes
	if prefStart < 0 {
		prefStart = 0
	}
	suffEnd := end + AnchorContextRunes
	if suffEnd > len(plainRunes) {
		suffEnd = len(plainRunes)
	}

	return QuoteAnchor{
		QuoteText:  quote,
		PrefixText: string(plainRunes[prefStart:pos]),
		SuffixText: string(plainRunes[end:suffEnd]),
		Occurrence: chosenIdx + 1,
	}
}

// LocateQuoteAnchor locates anchor inside renderedPlainText using dual matching:
// exact occurrence index + prefix/suffix context fuzzy similarity.
// Returns (startRune, endRune, found).
func LocateQuoteAnchor(renderedPlainText string, anchor QuoteAnchor) (int, int, bool) {
	quote := strings.TrimSpace(anchor.QuoteText)
	if quote == "" {
		return 0, 0, false
	}
	plainRunes := []rune(renderedPlainText)
	quoteRunes := []rune(quote)
	allStarts := findAllRuneOccurrences(plainRunes, quoteRunes)
	if len(allStarts) == 0 {
		// Case-insensitive fallback if capitalization changed slightly.
		allStarts = findAllRuneOccurrencesFold(plainRunes, quoteRunes)
		if len(allStarts) == 0 {
			return 0, 0, false
		}
	}

	if len(allStarts) == 1 {
		pos := allStarts[0]
		return pos, pos + len(quoteRunes), true
	}

	prefRunes := []rune(anchor.PrefixText)
	suffRunes := []rune(anchor.SuffixText)
	targetOcc := anchor.Occurrence
	if targetOcc <= 0 {
		targetOcc = 1
	}

	bestIdx := 0
	bestScore := -1
	bestOccDist := len(allStarts) + 1

	for i, pos := range allStarts {
		end := pos + len(quoteRunes)
		prefScore := commonSuffixLen(plainRunes[:pos], prefRunes)
		suffScore := commonPrefixLen(plainRunes[end:], suffRunes)
		score := prefScore + suffScore

		occDist := (i + 1) - targetOcc
		if occDist < 0 {
			occDist = -occDist
		}
		// Give a modest bonus for matching the recorded occurrence when context is sparse or equal.
		if occDist == 0 {
			score += 4
		}

		if score > bestScore || (score == bestScore && occDist < bestOccDist) {
			bestScore = score
			bestOccDist = occDist
			bestIdx = i
		}
	}

	pos := allStarts[bestIdx]
	return pos, pos + len(quoteRunes), true
}

// ExtractSelectionAnchor builds a QuoteAnchor from MyGo's Selectable container SelectedTexts()
// against the node's rendered plain text.
func ExtractSelectionAnchor(parts []ui.SelectedText, fullPlainText string) QuoteAnchor {
	if len(parts) == 0 {
		return QuoteAnchor{}
	}
	var quoteParts []string
	var firstPartPrefix, lastPartSuffix string

	for i, pt := range parts {
		runes := []rune(pt.Text)
		start := pt.Start
		end := pt.End
		if start < 0 {
			start = 0
		}
		if end > len(runes) {
			end = len(runes)
		}
		if start > end {
			start, end = end, start
		}
		if start == end {
			continue
		}
		seg := string(runes[start:end])
		quoteParts = append(quoteParts, seg)
		if i == 0 {
			pStart := start - AnchorContextRunes
			if pStart < 0 {
				pStart = 0
			}
			firstPartPrefix = string(runes[pStart:start])
		}
		if i == len(parts)-1 {
			sEnd := end + AnchorContextRunes
			if sEnd > len(runes) {
				sEnd = len(runes)
			}
			lastPartSuffix = string(runes[end:sEnd])
		}
	}

	quote := strings.TrimSpace(strings.Join(quoteParts, "\n"))
	if quote == "" {
		return QuoteAnchor{}
	}

	// If fullPlainText is available, locate using paragraph prefix/suffix to determine exact occurrence.
	if strings.TrimSpace(fullPlainText) != "" {
		probe := QuoteAnchor{
			QuoteText:  quote,
			PrefixText: firstPartPrefix,
			SuffixText: lastPartSuffix,
			Occurrence: 1,
		}
		if startRune, _, found := LocateQuoteAnchor(fullPlainText, probe); found {
			return ComputeQuoteAnchor(fullPlainText, quote, startRune)
		}
	}

	return QuoteAnchor{
		QuoteText:  quote,
		PrefixText: firstPartPrefix,
		SuffixText: lastPartSuffix,
		Occurrence: 1,
	}
}

var (
	reMDImage   = regexp.MustCompile(`!\[([^\]]*)\]\([^)]*\)`)
	reMDLink    = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)
	reMDHeading = regexp.MustCompile(`(?m)^\s{0,3}#{1,6}\s+`)
	reMDQuote   = regexp.MustCompile(`(?m)^\s*>\s?`)
	reMDList    = regexp.MustCompile(`(?m)^\s*([-*+]|\d+\.)\s+`)
	reMDFence   = regexp.MustCompile("(?m)^```[^\\n]*$")
)

// MarkdownToPlainText converts Markdown content into comparable plain text
// matching the textual order of rendered paragraphs for quote anchor localization.
func MarkdownToPlainText(md string) string {
	s := strings.ReplaceAll(md, "\r\n", "\n")
	s = reMDFence.ReplaceAllString(s, "")
	s = reMDImage.ReplaceAllString(s, "$1")
	s = reMDLink.ReplaceAllString(s, "$1")
	s = reMDHeading.ReplaceAllString(s, "")
	s = reMDQuote.ReplaceAllString(s, "")
	s = reMDList.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "**", "")
	s = strings.ReplaceAll(s, "__", "")
	s = strings.ReplaceAll(s, "`", "")
	s = strings.ReplaceAll(s, "<mark>", "")
	s = strings.ReplaceAll(s, "</mark>", "")
	return strings.TrimSpace(s)
}

func findAllRuneOccurrences(haystack, needle []rune) []int {
	if len(needle) == 0 || len(haystack) < len(needle) {
		return nil
	}
	var res []int
	limit := len(haystack) - len(needle)
	for i := 0; i <= limit; i++ {
		match := true
		for j := 0; j < len(needle); j++ {
			if haystack[i+j] != needle[j] {
				match = false
				break
			}
		}
		if match {
			res = append(res, i)
		}
	}
	return res
}

func findAllRuneOccurrencesFold(haystack, needle []rune) []int {
	hLower := []rune(strings.ToLower(string(haystack)))
	nLower := []rune(strings.ToLower(string(needle)))
	return findAllRuneOccurrences(hLower, nLower)
}

func commonSuffixLen(a, b []rune) int {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	matched := 0
	for i := 1; i <= n; i++ {
		if a[len(a)-i] != b[len(b)-i] {
			break
		}
		matched++
	}
	return matched
}

func commonPrefixLen(a, b []rune) int {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	matched := 0
	for i := 0; i < n; i++ {
		if a[i] != b[i] {
			break
		}
		matched++
	}
	return matched
}
