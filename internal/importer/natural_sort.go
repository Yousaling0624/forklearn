package importer

import (
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// CompareNatural compares two strings in natural human order:
// e.g. "第1章" < "第2章" < "第10章", "第一章" < "第二章" < "第十章", "Lecture 2" < "Lecture 10".
func CompareNatural(a, b string) int {
	ta := tokenizeNatural(a)
	tb := tokenizeNatural(b)
	n := len(ta)
	if len(tb) < n {
		n = len(tb)
	}
	for i := 0; i < n; i++ {
		if ta[i].isNum && tb[i].isNum {
			if ta[i].num != tb[i].num {
				if ta[i].num < tb[i].num {
					return -1
				}
				return 1
			}
			continue
		}
		if ta[i].isNum != tb[i].isNum {
			if ta[i].isNum {
				return -1
			}
			return 1
		}
		if ta[i].text != tb[i].text {
			if ta[i].text < tb[i].text {
				return -1
			}
			return 1
		}
	}
	if len(ta) != len(tb) {
		if len(ta) < len(tb) {
			return -1
		}
		return 1
	}
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

type naturalToken struct {
	isNum bool
	num   int64
	text  string
}

func tokenizeNatural(s string) []naturalToken {
	runes := []rune(s)
	var out []naturalToken
	for i := 0; i < len(runes); {
		if unicode.IsDigit(runes[i]) {
			j := i
			for j < len(runes) && unicode.IsDigit(runes[j]) {
				j++
			}
			v, err := strconv.ParseInt(string(runes[i:j]), 10, 64)
			if err == nil {
				out = append(out, naturalToken{isNum: true, num: v})
			} else {
				out = append(out, naturalToken{text: string(runes[i:j])})
			}
			i = j
			continue
		}
		if isChineseNumRune(runes[i]) {
			j := i
			for j < len(runes) && isChineseNumRune(runes[j]) {
				j++
			}
			if v, ok := parseChineseNumber(runes[i:j]); ok {
				out = append(out, naturalToken{isNum: true, num: v})
				i = j
				continue
			}
		}
		j := i + 1
		for j < len(runes) && !unicode.IsDigit(runes[j]) && !isChineseNumRune(runes[j]) {
			j++
		}
		out = append(out, naturalToken{text: strings.ToLower(string(runes[i:j]))})
		i = j
	}
	return out
}

func isChineseNumRune(r rune) bool {
	switch r {
	case '零', '〇', '一', '二', '两', '三', '四', '五', '六', '七', '八', '九', '十', '百', '千':
		return true
	default:
		return false
	}
}

func parseChineseNumber(runes []rune) (int64, bool) {
	if len(runes) == 0 {
		return 0, false
	}
	digit := func(r rune) (int64, bool) {
		switch r {
		case '零', '〇':
			return 0, true
		case '一':
			return 1, true
		case '二', '两':
			return 2, true
		case '三':
			return 3, true
		case '四':
			return 4, true
		case '五':
			return 5, true
		case '六':
			return 6, true
		case '七':
			return 7, true
		case '八':
			return 8, true
		case '九':
			return 9, true
		default:
			return 0, false
		}
	}
	var total, current int64
	for _, r := range runes {
		if d, ok := digit(r); ok {
			current = d
			continue
		}
		var mult int64
		switch r {
		case '十':
			mult = 10
		case '百':
			mult = 100
		case '千':
			mult = 1000
		default:
			return 0, false
		}
		if current == 0 && mult == 10 && total == 0 {
			current = 1
		}
		total += current * mult
		current = 0
	}
	total += current
	return total, true
}

// SortAndDedupFiles naturally sorts input file paths by their base filename and deduplicates
// identical paths and duplicate filenames (case-insensitively on base name), preserving the first match.
func SortAndDedupFiles(paths []string) []string {
	cleaned := make([]string, 0, len(paths))
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		cleaned = append(cleaned, filepath.Clean(p))
	}

	sort.SliceStable(cleaned, func(i, j int) bool {
		bi := filepath.Base(cleaned[i])
		bj := filepath.Base(cleaned[j])
		if cmp := CompareNatural(bi, bj); cmp != 0 {
			return cmp < 0
		}
		return CompareNatural(cleaned[i], cleaned[j]) < 0
	})

	seenBase := make(map[string]struct{}, len(cleaned))
	out := make([]string, 0, len(cleaned))
	for _, p := range cleaned {
		key := strings.ToLower(filepath.Base(p))
		if _, dup := seenBase[key]; dup {
			continue
		}
		seenBase[key] = struct{}{}
		out = append(out, p)
	}
	return out
}
