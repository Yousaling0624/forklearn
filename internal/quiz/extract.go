package quiz

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"forklearn/internal/ai"
	"forklearn/internal/curriculum"
	"forklearn/internal/i18n"
	"forklearn/internal/model"
	"forklearn/internal/store"
	"forklearn/internal/tree"
)

// ExtractResult summarizes textbook example/exercise extraction for a node or subtree.
type ExtractResult struct {
	Created        []model.Exercise
	Skipped        int
	UsedAI         bool
	FallbackReason string
}

var (
	exampleHeaderRe  = regexp.MustCompile(`(?i)^(?:#{1,6}\s*)?(?:[*_【\[]\s*)?(?:例题|例|典例|范例|Example)\s*[0-9一二三四五六七八九十百.\-]*\s*(?:[\]】*_])?\s*[:：.\s]?(.*)$`)
	exerciseHeaderRe = regexp.MustCompile(`(?i)^(?:#{1,6}\s*)?(?:[*_【\[]\s*)?(?:习题|练习题?|课后练习|课后习题|随堂练习|思考题|自测题|Exercise|Problem|Question)\s*[0-9一二三四五六七八九十百.\-]*\s*(?:[\]】*_])?\s*[:：.\s]?(.*)$`)
	sectionBreakRe   = regexp.MustCompile(`^#{1,3}\s+`)
	optionLineRe     = regexp.MustCompile(`^\s*([A-Fa-f])\s*[\.、．\)]\s*(.+)$`)
	answerMarkerRe   = regexp.MustCompile(`(?i)^\s*(?:[*_【\[]\s*)?(?:参考答案|标准答案|答案|Answer)\s*(?:[\]】*_])?\s*[:：]\s*(.*)$`)
	analysisMarkerRe = regexp.MustCompile(`(?i)^\s*(?:[*_【\[]\s*)?(?:参考解析|详细解析|解题思路|解答|解析|解|证明|Solution|Analysis|Explanation)\s*(?:[\]】*_])?\s*[:：]\s*(.*)$`)
)

// ExtractTextbookRegex parses textbook examples and exercises offline using deterministic
// Chinese & English pattern rules, preserving options, answers, and step-by-step solutions.
func ExtractTextbookRegex(text string, courseID, nodeID string) []model.Exercise {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")

	type rawBlock struct {
		origin string
		lines  []string
	}

	var blocks []rawBlock
	var cur *rawBlock
	flush := func() {
		if cur != nil && len(cur.lines) > 0 {
			blocks = append(blocks, *cur)
		}
		cur = nil
	}

	for _, rawLine := range lines {
		trimmed := strings.TrimSpace(rawLine)
		if m := exampleHeaderRe.FindStringSubmatch(trimmed); len(m) > 0 {
			flush()
			cur = &rawBlock{origin: "textbook_example"}
			if rest := strings.TrimSpace(m[1]); rest != "" {
				cur.lines = append(cur.lines, rest)
			}
			continue
		}
		if m := exerciseHeaderRe.FindStringSubmatch(trimmed); len(m) > 0 {
			flush()
			cur = &rawBlock{origin: "textbook_exercise"}
			if rest := strings.TrimSpace(m[1]); rest != "" {
				cur.lines = append(cur.lines, rest)
			}
			continue
		}
		if cur != nil {
			// A top-level Markdown heading that is not an example/exercise ends the current block.
			if sectionBreakRe.MatchString(trimmed) {
				flush()
				continue
			}
			cur.lines = append(cur.lines, rawLine)
		}
	}
	flush()

	var out []model.Exercise
	for _, blk := range blocks {
		ex, ok := parseRegexExerciseBlock(blk.origin, blk.lines, courseID, nodeID)
		if ok {
			out = append(out, ex)
		}
	}
	return out
}

func parseRegexExerciseBlock(origin string, lines []string, courseID, nodeID string) (model.Exercise, bool) {
	var stemLines []string
	var options []string
	var answerLines []string
	var analysisLines []string

	mode := "stem" // stem | answer | analysis
	for _, rawLine := range lines {
		trimmed := strings.TrimSpace(rawLine)
		if trimmed == "" {
			if mode == "stem" && len(stemLines) > 0 {
				stemLines = append(stemLines, "")
			} else if mode == "analysis" && len(analysisLines) > 0 {
				analysisLines = append(analysisLines, "")
			}
			continue
		}

		if m := answerMarkerRe.FindStringSubmatch(trimmed); len(m) > 0 {
			mode = "answer"
			if rest := strings.TrimSpace(m[1]); rest != "" {
				answerLines = append(answerLines, rest)
			}
			continue
		}
		if m := analysisMarkerRe.FindStringSubmatch(trimmed); len(m) > 0 {
			mode = "analysis"
			if rest := strings.TrimSpace(m[1]); rest != "" {
				analysisLines = append(analysisLines, rest)
			}
			continue
		}

		if mode == "stem" {
			if m := optionLineRe.FindStringSubmatch(trimmed); len(m) == 3 {
				letter := strings.ToUpper(m[1])
				options = append(options, fmt.Sprintf("%s. %s", letter, strings.TrimSpace(m[2])))
				continue
			}
			stemLines = append(stemLines, trimmed)
		} else if mode == "answer" {
			answerLines = append(answerLines, trimmed)
		} else {
			analysisLines = append(analysisLines, trimmed)
		}
	}

	stem := strings.TrimSpace(strings.Join(stemLines, "\n"))
	if stem == "" {
		return model.Exercise{}, false
	}

	qType := "derivation"
	if len(options) >= 2 {
		qType = "single_choice"
	} else if strings.Contains(stem, "____") || strings.Contains(stem, "（  ）") || strings.Contains(stem, "(  )") || strings.Contains(stem, "（ ）") {
		qType = "fill_blank"
	}

	answer := strings.TrimSpace(strings.Join(answerLines, "\n"))
	analysis := strings.TrimSpace(strings.Join(analysisLines, "\n"))
	if answer == "" && analysis != "" && qType == "derivation" {
		answer = analysis
	}

	ex := model.Exercise{
		CourseID:    courseID,
		NodeID:      nodeID,
		Origin:      origin,
		QType:       qType,
		Difficulty:  "medium",
		StemMD:      stem,
		OptionsJSON: EncodeOptions(options),
		AnswerMD:    answer,
		AnalysisMD:  analysis,
		Status:      "unanswered",
	}
	if !NormalizeExercise(&ex) {
		return model.Exercise{}, false
	}
	return ex, true
}

// ExtractFromNode extracts textbook examples and exercises for nodeID (or its subtree)
// using the active AI engine when available, automatically falling back to the offline
// regex extractor when offline or when AI returns no valid structured items.
func ExtractFromNode(ctx context.Context, st *store.Store, eng ai.Engine, courseID, nodeID string, includeSubtree bool) (*ExtractResult, error) {
	if st == nil {
		return nil, errors.New("store cannot be nil")
	}
	course, err := st.GetCourse(ctx, courseID)
	if err != nil {
		return nil, fmt.Errorf("load course: %w", err)
	}
	nodes, err := st.ListNodes(ctx, courseID)
	if err != nil {
		return nil, fmt.Errorf("list nodes: %w", err)
	}

	targetNodeIDs := []string{nodeID}
	if includeSubtree {
		targetNodeIDs = tree.CollectSubtreeIDs(nodes, nodeID)
	}
	nodeMap := make(map[string]model.Node, len(nodes))
	for _, n := range nodes {
		nodeMap[n.ID] = n
	}

	materialsDir := st.CourseMaterialsDir(course.DirName)
	var combinedSource strings.Builder
	for _, nid := range targetNodeIDs {
		n, ok := nodeMap[nid]
		if !ok || n.Kind == model.NodeKindFork {
			continue
		}
		slice, sErr := curriculum.ExtractNodeSourceSlice(materialsDir, n, 0)
		text := ""
		if sErr == nil && strings.TrimSpace(slice.PrimaryText) != "" {
			text = slice.PrimaryText
		} else if strings.TrimSpace(n.ContentMD) != "" {
			text = n.ContentMD
		}
		if strings.TrimSpace(text) == "" {
			continue
		}
		if combinedSource.Len() > 0 {
			combinedSource.WriteString("\n\n")
		}
		combinedSource.WriteString(i18n.Tf("### 章节：%s\n%s", n.Title, text))
		if combinedSource.Len() > 24000 {
			break
		}
	}

	sourceText := strings.TrimSpace(combinedSource.String())
	if sourceText == "" {
		return &ExtractResult{}, nil
	}

	var candidates []model.Exercise
	usedAI := false
	fallbackReason := ""

	if eng != nil {
		aiItems, aiErr := extractWithAI(ctx, eng, courseID, nodeID, materialsDir, sourceText)
		if aiErr == nil && len(aiItems) > 0 {
			candidates = aiItems
			usedAI = true
		} else if aiErr != nil {
			fallbackReason = aiErr.Error()
		}
	}

	if len(candidates) == 0 {
		candidates = ExtractTextbookRegex(sourceText, courseID, nodeID)
	}

	if len(candidates) == 0 {
		return &ExtractResult{
			UsedAI:         usedAI,
			FallbackReason: fallbackReason,
		}, nil
	}

	created, skipped, err := st.CreateExercisesDedup(ctx, candidates)
	if err != nil {
		return nil, err
	}
	return &ExtractResult{
		Created:        created,
		Skipped:        skipped,
		UsedAI:         usedAI,
		FallbackReason: fallbackReason,
	}, nil
}

func extractSystemPromptText() string {
	return i18n.T(`你是 ForkLearn 教材例题与习题摘取专家。
请仔细阅读提供的原始教材/讲义片段，摘取出其中的全部「课本例题（textbook_example）」和「课堂/课后习题（textbook_exercise）」。
要求：
1. 修复 PDF 断行、残缺符号与破碎公式，统一使用规范 Markdown 与 LaTeX 公式（行内 $...$，块级 $$...$$）。
2. 若原教材给出了答案或解答，完整保留并整理清晰；若未给出完整解析，请补全严谨的分步参考解析（analysis_md）。
3. 严格按 JSON 格式输出，不要包含多余的说明文字。`)
}

const extractSchemaHint = `{
  "exercises": [
    {
      "origin": "textbook_example | textbook_exercise",
      "q_type": "single_choice | fill_blank | derivation",
      "difficulty": "basic | medium | advanced",
      "stem_md": "完整题干（支持 Markdown 与 LaTeX）",
      "options": ["A. ...", "B. ...", "C. ...", "D. ..."],
      "answer_md": "标准答案（单选填选项字母如 C，填空/推导填标准答案）",
      "analysis_md": "分步参考解析"
    }
  ]
}`

func extractWithAI(ctx context.Context, eng ai.Engine, courseID, nodeID, materialsDir, sourceText string) ([]model.Exercise, error) {
	req := ai.StructuredRequest{
		CourseID:     courseID,
		MaterialsDir: materialsDir,
		SystemPrompt: extractSystemPromptText(),
		Prompt:       i18n.T("请从以下教材内容中摘取全部例题与习题，输出 JSON：\n\n") + truncateQuizRunes(sourceText, 12000),
		SchemaHint:   i18n.T(extractSchemaHint),
	}
	raw, err := eng.GenerateStructured(ctx, req)
	if err != nil {
		return nil, err
	}
	dtos, err := parseAIExerciseListJSON(raw)
	if err != nil {
		return nil, err
	}
	var out []model.Exercise
	for _, dto := range dtos {
		origin := dto.Origin
		if origin != "textbook_example" && origin != "textbook_exercise" {
			origin = "textbook_exercise"
		}
		ex := model.Exercise{
			CourseID:    courseID,
			NodeID:      nodeID,
			Origin:      origin,
			QType:       dto.QType,
			Difficulty:  dto.Difficulty,
			StemMD:      dto.StemMD,
			OptionsJSON: EncodeOptions(dto.Options),
			AnswerMD:    dto.AnswerMD,
			AnalysisMD:  dto.AnalysisMD,
			Status:      "unanswered",
		}
		if NormalizeExercise(&ex) {
			out = append(out, ex)
		}
	}
	return out, nil
}

func truncateQuizRunes(s string, maxRunes int) string {
	rs := []rune(strings.TrimSpace(s))
	if len(rs) <= maxRunes {
		return string(rs)
	}
	return string(rs[:maxRunes]) + i18n.T("\n…（已截断）")
}
