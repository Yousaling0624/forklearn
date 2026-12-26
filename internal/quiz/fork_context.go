package quiz

import (
	"fmt"
	"strings"

	"forklearn/internal/model"
)

// ExerciseForkSpec contains the pre-populated metadata for launching a Fork Q&A branch from an exercise.
type ExerciseForkSpec struct {
	ParentNodeID    string
	Title           string
	OriginType      string
	OriginRefID     string
	QuoteText       string
	InitialQuestion string
}

// BuildExerciseForkSpec builds the Fork title, bound quote excerpt, and initial tutor prompt
// for one-click Exercise-to-Fork deep explanation.
func BuildExerciseForkSpec(ex model.Exercise) ExerciseForkSpec {
	stemExcerpt := truncateQuizRunes(strings.ReplaceAll(ex.StemMD, "\n", " "), 36)
	title := "习题精讲：" + stemExcerpt

	var quote strings.Builder
	quote.WriteString(truncateQuizRunes(ex.StemMD, 180))
	if ua := strings.TrimSpace(ex.UserAnswer); ua != "" {
		quote.WriteString("\n当前作答：")
		quote.WriteString(truncateQuizRunes(ua, 80))
	}

	var question strings.Builder
	question.WriteString("请结合本节讲义背景，为我分步启发式精讲这道习题：\n\n")
	question.WriteString("**题干：**\n")
	question.WriteString(strings.TrimSpace(ex.StemMD))
	if opts := ParseOptions(ex.OptionsJSON); len(opts) > 0 {
		question.WriteString("\n\n**选项：**\n")
		for _, o := range opts {
			question.WriteString("- " + o + "\n")
		}
	}
	if ua := strings.TrimSpace(ex.UserAnswer); ua != "" {
		fmt.Fprintf(&question, "\n\n**我当前的作答：** %s\n请先帮我诊断思路卡点或错误原因，再引导我一步步推导出正确结论。", ua)
	} else {
		question.WriteString("\n\n请先给出核心切入点与考察知识点，再分步引导我完成推导。")
	}

	return ExerciseForkSpec{
		ParentNodeID:    ex.NodeID,
		Title:           title,
		OriginType:      "exercise",
		OriginRefID:     ex.ID,
		QuoteText:       strings.TrimSpace(quote.String()),
		InitialQuestion: strings.TrimSpace(question.String()),
	}
}
