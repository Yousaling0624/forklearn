package ai

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"forklearn/internal/i18n"
	"forklearn/internal/store"
)

// OfflineEngine provides pure-local textbook Q&A fallback by searching the active course's
// SQLite FTS5 index (nodes_fts) and materials/source.md paragraphs when no AI engine is available
// or when an online engine fails.
type OfflineEngine struct {
	Store *store.Store
}

// NewOfflineEngine constructs an OfflineEngine backed by st.
func NewOfflineEngine(st *store.Store) *OfflineEngine {
	return &OfflineEngine{Store: st}
}

func (e *OfflineEngine) ID() string          { return "offline" }
func (e *OfflineEngine) DisplayName() string { return i18n.T("离线教材检索") }

// StreamChat retrieves the most relevant textbook excerpts and streams a formatted Markdown answer.
func (e *OfflineEngine) StreamChat(ctx context.Context, req ChatRequest, onChunk func(Chunk)) error {
	query := EffectiveUserPrompt(req)
	answer := e.buildOfflineAnswer(ctx, req.CourseID, req.MaterialsDir, query)
	if onChunk != nil {
		onChunk(Chunk{
			Delta:             answer,
			EngineUsed:        e.ID(),
			IsOfflineFallback: true,
			Done:              true,
		})
	}
	return nil
}

// GenerateStructured returns a clear error since offline retrieval cannot synthesize arbitrary JSON schemas.
func (e *OfflineEngine) GenerateStructured(_ context.Context, _ StructuredRequest) (string, error) {
	return "", errors.New(i18n.T("当前处于离线检索模式，无法执行结构化 AI 生成，请先在设置中配置本地 CLI 或自定义模型源"))
}

type scoredExcerpt struct {
	SourceTitle string
	Body        string
	Score       int
}

func (e *OfflineEngine) buildOfflineAnswer(ctx context.Context, courseID, materialsDir, query string) string {
	keywords := extractSearchKeywords(query)
	var excerpts []scoredExcerpt
	seenBody := make(map[string]struct{})

	addExcerpt := func(title, body string, score int) {
		body = strings.TrimSpace(body)
		if body == "" {
			return
		}
		key := title + "|" + truncateRunes(body, 80)
		if _, dup := seenBody[key]; dup {
			return
		}
		seenBody[key] = struct{}{}
		excerpts = append(excerpts, scoredExcerpt{
			SourceTitle: title,
			Body:        truncateRunes(body, 420),
			Score:       score,
		})
	}

	// 1. Search SQLite nodes_fts / LIKE for each extracted keyword (and the full query).
	if e != nil && e.Store != nil && strings.TrimSpace(query) != "" {
		searchTerms := append([]string{strings.TrimSpace(query)}, keywords...)
		seenTerm := make(map[string]struct{})
		for idx, term := range searchTerms {
			if term == "" {
				continue
			}
			if _, ok := seenTerm[term]; ok {
				continue
			}
			seenTerm[term] = struct{}{}
			hits, err := e.Store.SearchNodes(ctx, courseID, term, 5)
			if err != nil {
				continue
			}
			bonus := 6
			if idx > 0 {
				bonus = 3
			}
			for _, h := range hits {
				body := strings.TrimSpace(h.Snippet)
				if body == "" {
					body = strings.TrimSpace(h.Summary)
				}
				addExcerpt(h.Title, body, bonus+countKeywordHits(h.Title+"\n"+body, keywords))
			}
		}
	}

	// 2. Scan materials/source.md paragraphs for direct keyword matches.
	if materialsDir == "" && e != nil && e.Store != nil && courseID != "" {
		if c, err := e.Store.GetCourse(ctx, courseID); err == nil {
			materialsDir = e.Store.CourseMaterialsDir(c.DirName)
		}
	}
	if materialsDir != "" {
		sourcePath := filepath.Join(materialsDir, "source.md")
		if raw, err := os.ReadFile(sourcePath); err == nil {
			for _, para := range matchSourceParagraphs(string(raw), keywords, 4) {
				addExcerpt(para.SourceTitle, para.Body, para.Score)
			}
		}
	}

	sort.SliceStable(excerpts, func(i, j int) bool {
		return excerpts[i].Score > excerpts[j].Score
	})
	if len(excerpts) > 4 {
		excerpts = excerpts[:4]
	}

	var b strings.Builder
	b.WriteString(i18n.T("> **离线教材检索模式**：当前未检测到可用的在线 AI 引擎，已从本课程教材与讲义中为您检索最相关的原文片段。\n\n"))

	if len(excerpts) == 0 {
		b.WriteString(i18n.T("未在当前课程教材中找到与「"))
		b.WriteString(strings.TrimSpace(query))
		b.WriteString(i18n.T("」直接匹配的段落。您可以尝试更换关键词，或在右上角**设置 → AI 引擎与模型源**中配置本地 CLI 或自定义模型源。"))
		return b.String()
	}

	for i, ex := range excerpts {
		b.WriteString(i18n.Tf("### %d. 出处：%s\n\n", i+1, ex.SourceTitle))
		b.WriteString(ex.Body)
		b.WriteString("\n\n")
	}
	return strings.TrimSpace(b.String())
}

func matchSourceParagraphs(sourceMD string, keywords []string, maxCount int) []scoredExcerpt {
	if len(keywords) == 0 {
		return nil
	}
	lines := strings.Split(strings.ReplaceAll(sourceMD, "\r\n", "\n"), "\n")
	currentHeading := i18n.T("教材原文 (source.md)")
	var paraBuf []string
	var results []scoredExcerpt

	flush := func() {
		if len(paraBuf) == 0 {
			return
		}
		text := strings.TrimSpace(strings.Join(paraBuf, "\n"))
		paraBuf = nil
		if text == "" {
			return
		}
		score := countKeywordHits(currentHeading+"\n"+text, keywords)
		if score > 0 {
			results = append(results, scoredExcerpt{
				SourceTitle: currentHeading,
				Body:        text,
				Score:       score,
			})
		}
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") {
			flush()
			heading := strings.TrimSpace(strings.TrimLeft(trimmed, "#"))
			if heading != "" {
				currentHeading = heading
			}
			continue
		}
		if trimmed == "" {
			flush()
			continue
		}
		paraBuf = append(paraBuf, line)
	}
	flush()

	sort.SliceStable(results, func(i, j int) bool {
		return results[i].Score > results[j].Score
	})
	if len(results) > maxCount {
		results = results[:maxCount]
	}
	return results
}

var offlineStopWords = map[string]struct{}{
	"什么": {}, "怎么": {}, "为什么": {}, "如何": {}, "请问": {}, "一下": {}, "解释": {}, "介绍": {},
	"关于": {}, "这个": {}, "那个": {}, "可以": {}, "帮我": {}, "能否": {}, "是否": {}, "以及": {},
	"the": {}, "and": {}, "for": {}, "with": {}, "what": {}, "how": {}, "why": {}, "explain": {}, "about": {}, "this": {}, "that": {},
}

func extractSearchKeywords(query string) []string {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil
	}
	var tokens []string
	seen := make(map[string]struct{})
	add := func(tok string) {
		tok = strings.TrimSpace(tok)
		if tok == "" {
			return
		}
		low := strings.ToLower(tok)
		if _, stop := offlineStopWords[low]; stop {
			return
		}
		if _, dup := seen[low]; dup {
			return
		}
		seen[low] = struct{}{}
		tokens = append(tokens, tok)
	}

	// Split into Latin/digit runs and CJK runs.
	var latinBuf []rune
	var cjkBuf []rune
	flushLatin := func() {
		if len(latinBuf) >= 2 {
			add(string(latinBuf))
		}
		latinBuf = nil
	}
	flushCJK := func() {
		if len(cjkBuf) >= 2 {
			full := string(cjkBuf)
			add(full)
			// Also emit 2-rune and 3-rune sliding windows for longer CJK queries.
			if len(cjkBuf) > 3 {
				for i := 0; i+2 <= len(cjkBuf) && len(tokens) < 12; i++ {
					add(string(cjkBuf[i : i+2]))
				}
			}
		}
		cjkBuf = nil
	}

	for _, r := range q {
		switch {
		case unicode.Is(unicode.Han, r):
			flushLatin()
			cjkBuf = append(cjkBuf, r)
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-':
			flushCJK()
			latinBuf = append(latinBuf, r)
		default:
			flushLatin()
			flushCJK()
		}
	}
	flushLatin()
	flushCJK()

	if len(tokens) == 0 && q != "" {
		tokens = append(tokens, q)
	}
	if len(tokens) > 10 {
		tokens = tokens[:10]
	}
	return tokens
}

func countKeywordHits(text string, keywords []string) int {
	lower := strings.ToLower(text)
	score := 0
	for _, kw := range keywords {
		if kw == "" {
			continue
		}
		if strings.Contains(lower, strings.ToLower(kw)) {
			score += 2
		}
	}
	return score
}
