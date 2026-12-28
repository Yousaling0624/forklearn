package quiz

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"

	"forklearn/internal/ai"
	"forklearn/internal/i18n"
	"forklearn/internal/model"
	"forklearn/internal/store"
)

// GradeResult represents the deterministic or AI-assisted evaluation of an exercise attempt.
type GradeResult struct {
	Correct    bool
	Status     string // correct | review
	FeedbackMD string
	UsedAI     bool
}

var choiceLetterRe = regexp.MustCompile(`(?i)\b([A-F])\b`)

// NormalizeChoiceAnswer extracts the canonical uppercase option letter (A-F) from user or standard answers,
// supporting full-width letters, "选 C", "C. 64", or matching an option's text body.
func NormalizeChoiceAnswer(raw string, options []string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	// Convert full-width A-F / a-f to ASCII.
	var normRunes []rune
	for _, r := range s {
		if r >= 'Ａ' && r <= 'Ｆ' {
			r = 'A' + (r - 'Ａ')
		} else if r >= 'ａ' && r <= 'ｆ' {
			r = 'A' + (r - 'ａ')
		}
		normRunes = append(normRunes, r)
	}
	norm := strings.TrimSpace(string(normRunes))
	upper := strings.ToUpper(norm)

	// Direct single letter or leading "C." / "C、" / "C)".
	if len(upper) == 1 && upper[0] >= 'A' && upper[0] <= 'F' {
		return upper
	}
	if len(upper) >= 2 && upper[0] >= 'A' && upper[0] <= 'F' {
		next := upper[1]
		if next == '.' || next == ')' || next == ' ' || next == ':' || strings.HasPrefix(upper[1:], "、") || strings.HasPrefix(upper[1:], "．") {
			return upper[:1]
		}
	}

	// Match exact option text (after stripping "X. " prefix).
	normCompact := NormalizeStemForDedup(norm)
	for i, opt := range options {
		letter := optionLetterAt(opt, i)
		body := stripOptionPrefix(opt)
		if normCompact != "" && (normCompact == NormalizeStemForDedup(opt) || normCompact == NormalizeStemForDedup(body)) {
			return letter
		}
	}

	// Fallback: extract standalone letter A-F (e.g. "选 C" or "答案是B").
	if m := choiceLetterRe.FindStringSubmatch(upper); len(m) == 2 {
		return m[1]
	}
	for _, r := range upper {
		if r >= 'A' && r <= 'F' {
			return string(r)
		}
	}
	return upper
}

func optionLetterAt(opt string, idx int) string {
	trimmed := strings.TrimSpace(opt)
	if len(trimmed) >= 1 {
		c := strings.ToUpper(trimmed[:1])
		if c[0] >= 'A' && c[0] <= 'F' {
			return c
		}
	}
	if idx >= 0 && idx < 6 {
		return string(rune('A' + idx))
	}
	return ""
}

func stripOptionPrefix(opt string) string {
	trimmed := strings.TrimSpace(opt)
	if m := optionLineRe.FindStringSubmatch(trimmed); len(m) == 3 {
		return strings.TrimSpace(m[2])
	}
	return trimmed
}

// GradeSingleChoice performs instant normalized comparison for single-choice questions.
func GradeSingleChoice(optionsJSON, standardAnswer, userAnswer, analysisMD string) GradeResult {
	opts := ParseOptions(optionsJSON)
	std := NormalizeChoiceAnswer(standardAnswer, opts)
	usr := NormalizeChoiceAnswer(userAnswer, opts)

	if std != "" && usr == std {
		fb := i18n.Tf("**回答正确！** 你的选择 `%s` 与标准答案一致。", usr)
		if a := strings.TrimSpace(analysisMD); a != "" {
			fb += i18n.T("\n\n**参考解析：**\n") + a
		}
		return GradeResult{
			Correct:    true,
			Status:     "correct",
			FeedbackMD: fb,
			UsedAI:     false,
		}
	}

	fb := i18n.Tf("**回答有误。** 你的选择：`%s`，标准答案：`%s`。", usr, std)
	if a := strings.TrimSpace(analysisMD); a != "" {
		fb += i18n.T("\n\n**参考解析：**\n") + a
	}
	return GradeResult{
		Correct:    false,
		Status:     "review",
		FeedbackMD: fb,
		UsedAI:     false,
	}
}

type aiGradeDTO struct {
	Verdict    string `json:"verdict"` // correct | partial | incorrect
	FeedbackMD string `json:"feedback_md"`
}

func gradeSystemPromptText() string {
	return i18n.T(`你是 ForkLearn 智能批改导师。
请对照标准答案与参考解析，客观诊断学生的填空题或推导简答题作答，指出正确之处、遗漏或错误步骤，并给出简洁清晰的改进建议。
仅输出合法 JSON：{"verdict":"correct|partial|incorrect","feedback_md":"诊断评语（支持 Markdown 与 LaTeX）"}`)
}

// GradeExercise evaluates userAnswer for exerciseID and persists user_answer, ai_feedback_md, and status.
// - single_choice: instant deterministic normalized grading;
// - fill_blank / derivation: AI diagnostic grading when eng != nil, or offline self-evaluation fallback.
func GradeExercise(ctx context.Context, st *store.Store, eng ai.Engine, exerciseID, userAnswer string) (*model.Exercise, GradeResult, error) {
	if st == nil {
		return nil, GradeResult{}, errors.New("store cannot be nil")
	}
	ex, err := st.GetExercise(ctx, exerciseID)
	if err != nil {
		return nil, GradeResult{}, err
	}
	ans := strings.TrimSpace(userAnswer)
	if ans == "" {
		return nil, GradeResult{}, errors.New(i18n.T("请先输入或选择你的作答内容"))
	}

	var res GradeResult
	if ex.QType == "single_choice" {
		res = GradeSingleChoice(ex.OptionsJSON, ex.AnswerMD, ans, ex.AnalysisMD)
	} else {
		// Exact normalized match shortcut for simple fill-blank answers when offline or exact match.
		if ex.QType == "fill_blank" && strings.TrimSpace(ex.AnswerMD) != "" &&
			NormalizeStemForDedup(ans) != "" && NormalizeStemForDedup(ans) == NormalizeStemForDedup(ex.AnswerMD) {
			fb := i18n.Tf("**回答正确！** 你的作答 `%s` 与参考答案完全一致。", ans)
			if strings.TrimSpace(ex.AnalysisMD) != "" {
				fb += i18n.T("\n\n**参考解析：**\n") + strings.TrimSpace(ex.AnalysisMD)
			}
			res = GradeResult{
				Correct:    true,
				Status:     "correct",
				FeedbackMD: fb,
				UsedAI:     false,
			}
		} else if eng != nil {
			aiRes, aiErr := gradeWithAI(ctx, st, eng, *ex, ans)
			if aiErr == nil {
				res = aiRes
			} else {
				res = buildOfflineSelfEvalFallback(*ex, ans, aiErr.Error())
			}
		} else {
			res = buildOfflineSelfEvalFallback(*ex, ans, "")
		}
	}

	if err := st.UpdateExerciseAttempt(ctx, ex.ID, ans, res.FeedbackMD, res.Status); err != nil {
		return nil, res, err
	}
	updated, err := st.GetExercise(ctx, ex.ID)
	if err != nil {
		return nil, res, err
	}
	return updated, res, nil
}

func gradeWithAI(ctx context.Context, st *store.Store, eng ai.Engine, ex model.Exercise, userAnswer string) (GradeResult, error) {
	materialsDir := ""
	if course, err := st.GetCourse(ctx, ex.CourseID); err == nil && course != nil {
		materialsDir = st.CourseMaterialsDir(course.DirName)
	}

	var prompt strings.Builder
	prompt.WriteString(i18n.Tf(
		"题型：%s\n难度：%s\n\n## 题干\n%s\n\n## 标准答案\n%s\n\n## 参考解析\n%s\n\n## 学生作答\n%s\n",
		ex.QType, ex.Difficulty, ex.StemMD, ex.AnswerMD, ex.AnalysisMD, userAnswer,
	))

	raw, err := eng.GenerateStructured(ctx, ai.StructuredRequest{
		CourseID:     ex.CourseID,
		MaterialsDir: materialsDir,
		SystemPrompt: gradeSystemPromptText(),
		Prompt:       prompt.String(),
		SchemaHint:   i18n.T(`{"verdict":"correct | partial | incorrect","feedback_md":"诊断评语"}`),
	})
	if err != nil {
		return GradeResult{}, err
	}

	cleaned := extractJSONPayload(raw)
	var dto aiGradeDTO
	if err := json.Unmarshal([]byte(cleaned), &dto); err != nil {
		// Graceful fallback: treat raw response as diagnostic feedback if non-empty.
		txt := strings.TrimSpace(raw)
		if txt == "" {
			return GradeResult{}, err
		}
		return GradeResult{
			Correct:    false,
			Status:     "review",
			FeedbackMD: txt,
			UsedAI:     true,
		}, nil
	}

	verdict := strings.ToLower(strings.TrimSpace(dto.Verdict))
	correct := verdict == "correct"
	status := "review"
	if correct {
		status = "correct"
	}
	fb := strings.TrimSpace(dto.FeedbackMD)
	if fb == "" {
		if correct {
			fb = i18n.T("**AI 批改结论：回答正确。**")
		} else {
			fb = i18n.T("**AI 批改结论：需巩固，请对照参考解析检查关键步骤。**")
		}
	}
	return GradeResult{
		Correct:    correct,
		Status:     status,
		FeedbackMD: fb,
		UsedAI:     true,
	}, nil
}

func buildOfflineSelfEvalFallback(ex model.Exercise, userAnswer, errReason string) GradeResult {
	var b strings.Builder
	b.WriteString(i18n.T("**已保存你的作答（当前为离线自评模式）**"))
	if errReason != "" {
		b.WriteString(i18n.T("（AI 批改暂不可用，已自动切换自评）"))
	}
	b.WriteString(i18n.T("。\n\n请对照下方标准答案与参考解析自行核对，并手动标记为「已答对 / 需巩固 / 已掌握」：\n"))
	if ans := strings.TrimSpace(ex.AnswerMD); ans != "" {
		b.WriteString(i18n.T("\n- **参考答案：** "))
		b.WriteString(ans)
	}
	if ana := strings.TrimSpace(ex.AnalysisMD); ana != "" {
		b.WriteString(i18n.T("\n- **参考解析：** "))
		b.WriteString(ana)
	}
	return GradeResult{
		Correct:    false,
		Status:     "review",
		FeedbackMD: b.String(),
		UsedAI:     false,
	}
}
