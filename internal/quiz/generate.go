package quiz

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"forklearn/internal/ai"
	"forklearn/internal/i18n"
	"forklearn/internal/model"
	"forklearn/internal/store"
	"forklearn/internal/tree"
)

// BatchGenerateRequest configures AI batch exercise generation for a node or subtree.
type BatchGenerateRequest struct {
	CourseID       string
	NodeID         string
	IncludeSubtree bool
	Count          int    // clamped to [1, 6]
	QTypePref      string // mixed | single_choice | fill_blank | derivation
	Difficulty     string // basic | medium | advanced
	FocusPrompt    string
}

// GenerateResult summarizes AI batch generation outcome.
type GenerateResult struct {
	Created []model.Exercise
	Skipped int
}

func batchGenerateSystemPromptText() string {
	return i18n.T(`你是 ForkLearn 资深课程出题专家。
请结合提供的讲义内容与已有课本例题/习题（母题），为学生设计高质量、贴合知识点且具有区分度的新习题。
要求：
1. 严格遵循请求的题数、题型偏好与难度梯度；不要简单照抄母题，应变换参数、场景或设问角度。
2. 数学公式统一使用规范 LaTeX（行内 $...$，块级 $$...$$）；单选题必须提供 4 个清晰选项（A. / B. / C. / D.），answer_md 填正确选项字母（如 C）。
3. 每道题必须包含完整的 answer_md 与分步推导 analysis_md。
4. 仅输出合法 JSON，严禁输出任何 JSON 之外的文字。`)
}

func variantSystemPromptText() string {
	return i18n.T(`你是 ForkLearn 变式出题专家。
请针对给定的一道「母题」及所属讲义背景，生成 1 道同知识点、变换参数或设问角度的相似变式新题。
要求：
1. 保持与母题相同或相近的考察核心，但数值、条件或结论方向需有实质变化，确保答案不能直接照搬原题。
2. 严格按 JSON 格式返回包含 1 道新题的数组或对象，附带完整标准答案与分步解析。`)
}

// GenerateBatch generates 1-6 new AI exercises grounded in the node's (or subtree's) lectures
// and existing textbook exercises, with JSON schema validation, repair, and deduplication.
func GenerateBatch(ctx context.Context, st *store.Store, eng ai.Engine, req BatchGenerateRequest) (*GenerateResult, error) {
	if st == nil {
		return nil, errors.New("store cannot be nil")
	}
	if eng == nil {
		return nil, errors.New(i18n.T("当前为离线模式，AI 出题需要配置至少一个可用的本地 CLI 或自定义模型源"))
	}
	if req.Count < 1 {
		req.Count = 1
	}
	if req.Count > 6 {
		req.Count = 6
	}
	if req.QTypePref == "" {
		req.QTypePref = "mixed"
	}
	if req.Difficulty == "" {
		req.Difficulty = "medium"
	}

	course, err := st.GetCourse(ctx, req.CourseID)
	if err != nil {
		return nil, fmt.Errorf("load course: %w", err)
	}
	nodes, err := st.ListNodes(ctx, req.CourseID)
	if err != nil {
		return nil, fmt.Errorf("list nodes: %w", err)
	}
	targetIDs := []string{req.NodeID}
	if req.IncludeSubtree {
		targetIDs = tree.CollectSubtreeIDs(nodes, req.NodeID)
	}
	nodeMap := make(map[string]model.Node, len(nodes))
	for _, n := range nodes {
		nodeMap[n.ID] = n
	}

	var lectureBuf strings.Builder
	for _, nid := range targetIDs {
		n, ok := nodeMap[nid]
		if !ok || n.Kind == model.NodeKindFork {
			continue
		}
		fmt.Fprintf(&lectureBuf, "### %s\n", n.Title)
		if n.Summary != "" {
			lectureBuf.WriteString(n.Summary + "\n")
		}
		if n.ContentMD != "" {
			lectureBuf.WriteString(truncateQuizRunes(n.ContentMD, 2400) + "\n\n")
		}
		if lectureBuf.Len() > 9000 {
			break
		}
	}

	existingExs, _ := st.ListExercisesByNodeIDs(ctx, req.CourseID, targetIDs)
	var seedExBuf strings.Builder
	for i, ex := range existingExs {
		if i >= 8 {
			break
		}
		fmt.Fprintf(&seedExBuf, "%d. [%s/%s] %s\n", i+1, ex.Origin, ex.QType, truncateQuizRunes(ex.StemMD, 220))
	}

	var prompt strings.Builder
	prompt.WriteString(i18n.Tf("请生成 %d 道新习题。\n", req.Count))
	prompt.WriteString(i18n.Tf("- 题型偏好：%s\n", qTypePrefLabel(req.QTypePref)))
	prompt.WriteString(i18n.Tf("- 难度梯度：%s\n", difficultyLabel(req.Difficulty)))
	if focus := strings.TrimSpace(req.FocusPrompt); focus != "" {
		prompt.WriteString(i18n.Tf("- 补充出题重点：%s\n", focus))
	}
	prompt.WriteString(i18n.T("\n## 所属讲义内容\n"))
	if lectureBuf.Len() > 0 {
		prompt.WriteString(lectureBuf.String())
	} else {
		prompt.WriteString(i18n.T("（暂无讲义正文，请结合课程标题出题：") + course.Title + i18n.T("）\n"))
	}
	if seedExBuf.Len() > 0 {
		prompt.WriteString(i18n.T("\n## 已有母题/例题参考（请勿重复）\n"))
		prompt.WriteString(seedExBuf.String())
	}

	raw, err := eng.GenerateStructured(ctx, ai.StructuredRequest{
		CourseID:     req.CourseID,
		MaterialsDir: st.CourseMaterialsDir(course.DirName),
		SystemPrompt: batchGenerateSystemPromptText(),
		Prompt:       prompt.String(),
		SchemaHint:   extractSchemaHint,
	})
	if err != nil {
		return nil, fmt.Errorf("%s%w", i18n.T("AI 批量出题失败："), err)
	}

	dtos, err := parseAIExerciseListJSON(raw)
	if err != nil {
		return nil, fmt.Errorf("%s%w", i18n.T("解析 AI 出题 JSON 失败："), err)
	}

	var candidates []model.Exercise
	for _, dto := range dtos {
		if len(candidates) >= req.Count {
			break
		}
		qType := dto.QType
		if req.QTypePref != "mixed" && qType == "" {
			qType = req.QTypePref
		}
		diff := dto.Difficulty
		if diff == "" {
			diff = req.Difficulty
		}
		ex := model.Exercise{
			CourseID:    req.CourseID,
			NodeID:      req.NodeID,
			Origin:      "ai_generated",
			QType:       qType,
			Difficulty:  diff,
			StemMD:      dto.StemMD,
			OptionsJSON: EncodeOptions(dto.Options),
			AnswerMD:    dto.AnswerMD,
			AnalysisMD:  dto.AnalysisMD,
			Status:      "unanswered",
		}
		if NormalizeExercise(&ex) {
			candidates = append(candidates, ex)
		}
	}
	if len(candidates) == 0 {
		return nil, errors.New(i18n.T("AI 未返回有效的习题内容，请重试或调整出题重点"))
	}

	created, skipped, err := st.CreateExercisesDedup(ctx, candidates)
	if err != nil {
		return nil, err
	}
	return &GenerateResult{
		Created: created,
		Skipped: skipped,
	}, nil
}

// GenerateVariant generates a single variant exercise derived from parentExerciseID,
// preserving parent_exercise_id linkage for mother-problem traceability.
func GenerateVariant(ctx context.Context, st *store.Store, eng ai.Engine, parentExerciseID string, focus string) (*model.Exercise, error) {
	if st == nil {
		return nil, errors.New("store cannot be nil")
	}
	if eng == nil {
		return nil, errors.New(i18n.T("当前为离线模式，AI 变式出题需要配置至少一个可用的本地 CLI 或自定义模型源"))
	}
	parent, err := st.GetExercise(ctx, parentExerciseID)
	if err != nil {
		return nil, fmt.Errorf("%s%w", i18n.T("加载母题失败："), err)
	}
	course, err := st.GetCourse(ctx, parent.CourseID)
	if err != nil {
		return nil, fmt.Errorf("load course: %w", err)
	}
	node, _ := st.GetNode(ctx, parent.NodeID)

	var prompt strings.Builder
	prompt.WriteString(i18n.T("## 母题信息\n"))
	prompt.WriteString(i18n.Tf("- 题型：%s\n- 难度：%s\n- 题干：%s\n", parent.QType, parent.Difficulty, parent.StemMD))
	if opts := ParseOptions(parent.OptionsJSON); len(opts) > 0 {
		prompt.WriteString(i18n.Tf("- 选项：%s\n", strings.Join(opts, " | ")))
	}
	if parent.AnswerMD != "" {
		prompt.WriteString(i18n.Tf("- 标准答案：%s\n", parent.AnswerMD))
	}
	if parent.AnalysisMD != "" {
		prompt.WriteString(i18n.Tf("- 参考解析：%s\n", parent.AnalysisMD))
	}
	if node != nil && node.ContentMD != "" {
		prompt.WriteString(i18n.T("\n## 所属章节讲义摘要\n"))
		prompt.WriteString(truncateQuizRunes(node.ContentMD, 2000))
		prompt.WriteString("\n")
	}
	if f := strings.TrimSpace(focus); f != "" {
		prompt.WriteString(i18n.Tf("\n补充变式要求：%s\n", f))
	}

	raw, err := eng.GenerateStructured(ctx, ai.StructuredRequest{
		CourseID:     parent.CourseID,
		MaterialsDir: st.CourseMaterialsDir(course.DirName),
		SystemPrompt: variantSystemPromptText(),
		Prompt:       prompt.String(),
		SchemaHint:   extractSchemaHint,
	})
	if err != nil {
		return nil, fmt.Errorf("%s%w", i18n.T("AI 变式出题失败："), err)
	}

	dtos, err := parseAIExerciseListJSON(raw)
	if err != nil || len(dtos) == 0 {
		return nil, errors.New(i18n.T("AI 变式出题返回格式无效，请重试"))
	}

	dto := dtos[0]
	qType := dto.QType
	if qType == "" {
		qType = parent.QType
	}
	diff := dto.Difficulty
	if diff == "" {
		diff = parent.Difficulty
	}

	candidate := model.Exercise{
		CourseID:         parent.CourseID,
		NodeID:           parent.NodeID,
		ParentExerciseID: parent.ID,
		Origin:           "ai_generated",
		QType:            qType,
		Difficulty:       diff,
		StemMD:           dto.StemMD,
		OptionsJSON:      EncodeOptions(dto.Options),
		AnswerMD:         dto.AnswerMD,
		AnalysisMD:       dto.AnalysisMD,
		Status:           "unanswered",
	}
	if !NormalizeExercise(&candidate) {
		return nil, errors.New(i18n.T("AI 变式题干为空，请重试"))
	}
	if candidate.DedupHash == parent.DedupHash {
		// Allow saving if AI produced slight variation, or still dedup cleanly via store.
		candidate.DedupHash = ComputeDedupHash(candidate.StemMD + "::variant::" + parent.ID)
	}

	saved, err := st.CreateExercise(ctx, candidate)
	if err != nil {
		return nil, err
	}
	return &saved, nil
}

func qTypePrefLabel(pref string) string {
	switch pref {
	case "single_choice":
		return i18n.T("仅单选题（single_choice）")
	case "fill_blank":
		return i18n.T("仅填空题（fill_blank）")
	case "derivation":
		return i18n.T("仅推导简答题（derivation）")
	default:
		return i18n.T("混合题型（单选题、填空题、推导简答题搭配）")
	}
}

func difficultyLabel(diff string) string {
	switch diff {
	case "basic":
		return i18n.T("基础（basic）")
	case "advanced":
		return i18n.T("进阶（advanced）")
	default:
		return i18n.T("中等（medium）")
	}
}
