package quiz

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"strings"
	"unicode"

	"forklearn/internal/model"
)

var (
	mdFenceStripRe = regexp.MustCompile("(?s)```[a-zA-Z0-9_-]*\\s*(.*?)```")
	trailingComRe  = regexp.MustCompile(`,\s*([}\]])`)
)

// NormalizeStemForDedup canonicalizes a question stem for deduplication:
// strips Markdown symbols, collapses whitespace/punctuation, normalizes full-width
// alphanumerics to half-width, and lowercases.
func NormalizeStemForDedup(stem string) string {
	var b strings.Builder
	b.Grow(len(stem))
	for _, r := range stem {
		// Full-width ASCII variants (！..～) -> half-width.
		if r >= 0xFF01 && r <= 0xFF5E {
			r -= 0xFEE0
		}
		r = unicode.ToLower(r)
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Han, r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ComputeDedupHash returns a deterministic SHA-256 hex digest for a normalized stem.
func ComputeDedupHash(stem string) string {
	norm := NormalizeStemForDedup(stem)
	if norm == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(norm))
	return hex.EncodeToString(sum[:16])
}

// ParseOptions decodes an exercise's options_json array cleanly.
func ParseOptions(optionsJSON string) []string {
	raw := strings.TrimSpace(optionsJSON)
	if raw == "" || raw == "[]" {
		return nil
	}
	var opts []string
	if err := json.Unmarshal([]byte(raw), &opts); err != nil {
		return nil
	}
	out := make([]string, 0, len(opts))
	for _, o := range opts {
		if t := strings.TrimSpace(o); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// EncodeOptions encodes a slice of choice options into canonical JSON.
func EncodeOptions(opts []string) string {
	cleaned := make([]string, 0, len(opts))
	for _, o := range opts {
		if t := strings.TrimSpace(o); t != "" {
			cleaned = append(cleaned, t)
		}
	}
	if len(cleaned) == 0 {
		return "[]"
	}
	raw, err := json.Marshal(cleaned)
	if err != nil {
		return "[]"
	}
	return string(raw)
}

// NormalizeExercise validates and repairs an exercise struct in place (types, options, dedup hash).
func NormalizeExercise(ex *model.Exercise) bool {
	if ex == nil {
		return false
	}
	ex.StemMD = strings.TrimSpace(ex.StemMD)
	if ex.StemMD == "" {
		return false
	}
	ex.AnswerMD = strings.TrimSpace(ex.AnswerMD)
	ex.AnalysisMD = strings.TrimSpace(ex.AnalysisMD)

	switch strings.ToLower(strings.TrimSpace(ex.Origin)) {
	case "textbook_example", "example":
		ex.Origin = "textbook_example"
	case "textbook_exercise", "exercise":
		ex.Origin = "textbook_exercise"
	case "ai_generated", "ai", "variant":
		ex.Origin = "ai_generated"
	case "manual":
		ex.Origin = "manual"
	default:
		ex.Origin = "ai_generated"
	}

	opts := ParseOptions(ex.OptionsJSON)
	switch strings.ToLower(strings.TrimSpace(ex.QType)) {
	case "single_choice", "choice", "mcq":
		ex.QType = "single_choice"
	case "fill_blank", "blank", "fill":
		ex.QType = "fill_blank"
	case "derivation", "short_answer", "essay", "proof":
		ex.QType = "derivation"
	default:
		if len(opts) >= 2 {
			ex.QType = "single_choice"
		} else if strings.Contains(ex.StemMD, "____") || strings.Contains(ex.StemMD, "______") {
			ex.QType = "fill_blank"
		} else {
			ex.QType = "derivation"
		}
	}

	// Repair single_choice with insufficient options by downgrading to fill_blank or derivation.
	if ex.QType == "single_choice" && len(opts) < 2 {
		if strings.Contains(ex.StemMD, "____") {
			ex.QType = "fill_blank"
		} else {
			ex.QType = "derivation"
		}
		opts = nil
	}
	if ex.QType == "single_choice" {
		ex.OptionsJSON = EncodeOptions(opts)
	} else {
		ex.OptionsJSON = "[]"
	}

	switch strings.ToLower(strings.TrimSpace(ex.Difficulty)) {
	case "basic", "easy":
		ex.Difficulty = "basic"
	case "advanced", "hard":
		ex.Difficulty = "advanced"
	default:
		ex.Difficulty = "medium"
	}

	switch strings.ToLower(strings.TrimSpace(ex.Status)) {
	case "unanswered", "correct", "review", "mastered":
		ex.Status = strings.ToLower(strings.TrimSpace(ex.Status))
	default:
		ex.Status = "unanswered"
	}

	if strings.TrimSpace(ex.DedupHash) == "" {
		ex.DedupHash = ComputeDedupHash(ex.StemMD)
	}
	return true
}

// extractJSONPayload strips markdown fences, locates the outermost JSON object or array,
// and repairs trailing commas so slightly noisy AI structured outputs still parse cleanly.
func extractJSONPayload(raw string) string {
	s := strings.TrimSpace(raw)
	if m := mdFenceStripRe.FindStringSubmatch(s); len(m) >= 2 {
		s = strings.TrimSpace(m[1])
	}
	// Find first '{' or '[' and matching closing delimiter.
	objIdx := strings.IndexByte(s, '{')
	arrIdx := strings.IndexByte(s, '[')
	start := -1
	var endChar byte
	if objIdx >= 0 && (arrIdx < 0 || objIdx < arrIdx) {
		start = objIdx
		endChar = '}'
	} else if arrIdx >= 0 {
		start = arrIdx
		endChar = ']'
	}
	if start >= 0 {
		if end := strings.LastIndexByte(s, endChar); end > start {
			s = s[start : end+1]
		}
	}
	s = trailingComRe.ReplaceAllString(s, "$1")
	return strings.TrimSpace(s)
}

type aiExerciseDTO struct {
	Origin     string   `json:"origin"`
	QType      string   `json:"q_type"`
	Difficulty string   `json:"difficulty"`
	StemMD     string   `json:"stem_md"`
	Options    []string `json:"options"`
	AnswerMD   string   `json:"answer_md"`
	AnalysisMD string   `json:"analysis_md"`
}

type aiExerciseListEnvelope struct {
	Exercises []aiExerciseDTO `json:"exercises"`
	Items     []aiExerciseDTO `json:"items"`
}

func parseAIExerciseListJSON(raw string) ([]aiExerciseDTO, error) {
	cleaned := extractJSONPayload(raw)
	if cleaned == "" {
		return nil, nil
	}
	// 1. Try envelope object {"exercises": [...]} or {"items": [...]}.
	if strings.HasPrefix(cleaned, "{") {
		var env aiExerciseListEnvelope
		if err := json.Unmarshal([]byte(cleaned), &env); err == nil {
			if len(env.Exercises) > 0 {
				return env.Exercises, nil
			}
			if len(env.Items) > 0 {
				return env.Items, nil
			}
		}
		// 2. Try single exercise object directly.
		var single aiExerciseDTO
		if err := json.Unmarshal([]byte(cleaned), &single); err == nil && strings.TrimSpace(single.StemMD) != "" {
			return []aiExerciseDTO{single}, nil
		}
	}
	// 3. Try bare JSON array [...].
	var list []aiExerciseDTO
	if err := json.Unmarshal([]byte(cleaned), &list); err != nil {
		return nil, err
	}
	return list, nil
}
