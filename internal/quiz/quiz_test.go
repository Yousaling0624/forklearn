package quiz

import (
	"context"
	"strings"
	"testing"

	"forklearn/internal/ai"
	"forklearn/internal/model"
	"forklearn/internal/store"
)

type stubQuizEngine struct {
	id       string
	response string
	err      error
	lastReq  ai.StructuredRequest
}

func (s *stubQuizEngine) ID() string          { return s.id }
func (s *stubQuizEngine) DisplayName() string { return "StubQuizEngine" }
func (s *stubQuizEngine) StreamChat(ctx context.Context, req ai.ChatRequest, onChunk func(ai.Chunk)) error {
	if onChunk != nil {
		onChunk(ai.Chunk{Delta: s.response, EngineUsed: s.id, Done: true})
	}
	return s.err
}
func (s *stubQuizEngine) GenerateStructured(ctx context.Context, req ai.StructuredRequest) (string, error) {
	s.lastReq = req
	if s.err != nil {
		return "", s.err
	}
	return s.response, nil
}

func setupQuizTestStore(t *testing.T) (*store.Store, string) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	if _, err := st.EnsureBuiltinSeed(ctx); err != nil {
		t.Fatalf("seed store: %v", err)
	}
	courses, err := st.ListCourses(ctx)
	if err != nil || len(courses) == 0 {
		t.Fatalf("list courses: %v", err)
	}
	return st, courses[0].ID
}

func TestExtractTextbookRegexAndDedup(t *testing.T) {
	text := `
## 2.1 注意力机制示例

例题 1：计算向量 $q=[1, 0]$ 与 $k=[2, 3]$ 的点积结果。
A. 1
B. 2
C. 3
D. 5
答案：B
解析：点积 $q \cdot k = 1 \times 2 + 0 \times 3 = 2$。

习题 1：若多头注意力有 $h=4$ 个头且 $d_{\text{model}}=256$，则每头维度为 ______。
参考答案：64
解答：$256 / 4 = 64$。

习题 2：证明 Softmax 函数的平移不变性：$\mathrm{softmax}(z + c) = \mathrm{softmax}(z)$。
解：分子分母同乘 $e^c$ 后约去即可得证。
`
	items := ExtractTextbookRegex(text, "course-1", "node-1")
	if len(items) != 3 {
		t.Fatalf("expected 3 extracted exercises, got %d: %+v", len(items), items)
	}
	if items[0].Origin != "textbook_example" || items[0].QType != "single_choice" || items[0].AnswerMD != "B" {
		t.Fatalf("unexpected example 1: %+v", items[0])
	}
	if len(ParseOptions(items[0].OptionsJSON)) != 4 {
		t.Fatalf("expected 4 options for example 1, got %s", items[0].OptionsJSON)
	}
	if items[1].Origin != "textbook_exercise" || items[1].QType != "fill_blank" || items[1].AnswerMD != "64" {
		t.Fatalf("unexpected exercise 1: %+v", items[1])
	}
	if items[2].Origin != "textbook_exercise" || items[2].QType != "derivation" || items[2].AnalysisMD == "" {
		t.Fatalf("unexpected exercise 2: %+v", items[2])
	}

	// Verify dedup hash ignores whitespace/punctuation/full-width differences.
	h1 := ComputeDedupHash("计算向量 q=[1,0] 与 k=[2,3] 的点积结果。")
	h2 := ComputeDedupHash("  计算向量  Q＝[1, 0] 与 K=[2,3] 的点积结果! ")
	if h1 == "" || h1 != h2 {
		t.Fatalf("expected identical dedup hash, got %q vs %q", h1, h2)
	}

	// Verify ExtractFromNode offline dedup skips duplicates on second run.
	ctx := context.Background()
	st, courseID := setupQuizTestStore(t)
	node := model.Node{
		ID:              "node-regex-test",
		CourseID:        courseID,
		ParentID:        "node-root",
		TrunkAncestorID: "node-regex-test",
		Kind:            model.NodeKindSection,
		OrderIndex:      99,
		Title:           "正则摘题测试节",
		ContentMD:       text,
		GenStatus:       model.GenStatusDone,
		LearnStatus:     model.LearnStatusTodo,
	}
	if err := st.CreateNode(ctx, node); err != nil {
		t.Fatalf("create node: %v", err)
	}

	res1, err := ExtractFromNode(ctx, st, nil, courseID, node.ID, false)
	if err != nil {
		t.Fatalf("first ExtractFromNode: %v", err)
	}
	if res1.UsedAI || len(res1.Created) != 3 || res1.Skipped != 0 {
		t.Fatalf("expected offline created=3 skipped=0, got %+v", res1)
	}

	res2, err := ExtractFromNode(ctx, st, nil, courseID, node.ID, false)
	if err != nil {
		t.Fatalf("second ExtractFromNode: %v", err)
	}
	if len(res2.Created) != 0 || res2.Skipped != 3 {
		t.Fatalf("expected second run created=0 skipped=3, got %+v", res2)
	}
}

func TestExtractWithAIJSONRepair(t *testing.T) {
	ctx := context.Background()
	st, courseID := setupQuizTestStore(t)

	// Return fenced JSON with a trailing comma to verify auto-repair.
	eng := &stubQuizEngine{
		id: "mock:ai",
		response: "```json\n" + `{
  "exercises": [
    {
      "origin": "textbook_example",
      "q_type": "single_choice",
      "difficulty": "basic",
      "stem_md": "AI 精修例题：缩放因子的作用是什么？",
      "options": ["A. 加速矩阵乘法", "B. 防止点积方差过大导致 Softmax 饱和", "C. 减少参数量", "D. 替代位置编码"],
      "answer_md": "B",
      "analysis_md": "除以 $\\sqrt{d_k}$ 使点积方差保持在 1 附近。",
    },
  ]
}` + "\n```",
	}

	res, err := ExtractFromNode(ctx, st, eng, courseID, "node-ch2-s1", false)
	if err != nil {
		t.Fatalf("ExtractFromNode AI: %v", err)
	}
	if !res.UsedAI || len(res.Created) != 1 {
		t.Fatalf("expected UsedAI=true created=1, got %+v", res)
	}
	if res.Created[0].Origin != "textbook_example" || res.Created[0].QType != "single_choice" {
		t.Fatalf("unexpected AI extracted item: %+v", res.Created[0])
	}
}

func TestGradeSingleChoiceAndSubjective(t *testing.T) {
	ctx := context.Background()
	st, courseID := setupQuizTestStore(t)

	// 1. Single-choice normalization tests.
	opts := `["A. 1","B. 8","C. 64","D. 4096"]`
	for _, ans := range []string{"C", "c", "Ｃ", "C. 64", "选 c", "64"} {
		res := GradeSingleChoice(opts, "C", ans, "方差为 64。")
		if !res.Correct || res.Status != "correct" {
			t.Fatalf("expected answer %q to be graded correct, got %+v", ans, res)
		}
	}
	wrong := GradeSingleChoice(opts, "C", "B", "方差为 64。")
	if wrong.Correct || wrong.Status != "review" {
		t.Fatalf("expected wrong answer B -> review, got %+v", wrong)
	}

	// 2. Persist single-choice grade via GradeExercise on seed ex-seed-1.
	updated, res, err := GradeExercise(ctx, st, nil, "ex-seed-1", "c")
	if err != nil {
		t.Fatalf("GradeExercise single_choice: %v", err)
	}
	if !res.Correct || updated.Status != "correct" || updated.UserAnswer != "c" {
		t.Fatalf("unexpected single_choice grade result: ex=%+v res=%+v", updated, res)
	}

	// 3. Offline subjective grading fallback on ex-seed-3.
	updatedSub, resSub, err := GradeExercise(ctx, st, nil, "ex-seed-3", "残差连接提供恒等映射。")
	if err != nil {
		t.Fatalf("GradeExercise offline derivation: %v", err)
	}
	if resSub.UsedAI || updatedSub.Status != "review" || !strings.Contains(updatedSub.AIFeedbackMD, "离线自评") {
		t.Fatalf("expected offline self-eval fallback, got ex=%+v res=%+v", updatedSub, resSub)
	}

	// 4. Online AI diagnostic grading on ex-seed-3.
	eng := &stubQuizEngine{
		id:       "mock:grader",
		response: `{"verdict":"correct","feedback_md":"准确指出了残差恒等通路与 Pre-LN 梯度稳定机制。"}`,
	}
	updatedAI, resAI, err := GradeExercise(ctx, st, eng, "ex-seed-3", "残差连接提供恒等梯度通路，Pre-LN 保持主干范数稳定。")
	if err != nil {
		t.Fatalf("GradeExercise AI derivation: %v", err)
	}
	if !resAI.UsedAI || !resAI.Correct || updatedAI.Status != "correct" {
		t.Fatalf("expected AI correct grade, got ex=%+v res=%+v", updatedAI, resAI)
	}
	_ = courseID
}

func TestBatchGenerateAndVariantLinkage(t *testing.T) {
	ctx := context.Background()
	st, courseID := setupQuizTestStore(t)

	// 1. Batch generate with schema repair (single_choice with missing options downgraded to derivation).
	batchEng := &stubQuizEngine{
		id: "mock:batch",
		response: `{
  "exercises": [
    {
      "q_type": "single_choice",
      "difficulty": "medium",
      "stem_md": "当 $d_k = 100$ 时，缩放因子 $\\sqrt{d_k}$ 等于？",
      "options": ["A. 5", "B. 10", "C. 50", "D. 100"],
      "answer_md": "B",
      "analysis_md": "$\\sqrt{100} = 10$。"
    },
    {
      "q_type": "single_choice",
      "difficulty": "advanced",
      "stem_md": "推导多头注意力的时间复杂度。",
      "options": [],
      "answer_md": "$O(n^2 d)$",
      "analysis_md": "矩阵乘法 $QK^\\top$ 为 $O(n^2 d)$。"
    }
  ]
}`,
	}
	batchRes, err := GenerateBatch(ctx, st, batchEng, BatchGenerateRequest{
		CourseID:       courseID,
		NodeID:         "node-ch2-s1",
		IncludeSubtree: true,
		Count:          10, // should clamp to 6
		QTypePref:      "mixed",
		Difficulty:     "medium",
		FocusPrompt:    "关注复杂度与缩放机制",
	})
	if err != nil {
		t.Fatalf("GenerateBatch: %v", err)
	}
	if len(batchRes.Created) != 2 {
		t.Fatalf("expected 2 created exercises, got %d", len(batchRes.Created))
	}
	if batchRes.Created[1].QType != "derivation" {
		t.Fatalf("expected optionless single_choice repaired to derivation, got %s", batchRes.Created[1].QType)
	}
	if !strings.Contains(batchEng.lastReq.Prompt, "请生成 6 道新习题") {
		t.Fatalf("expected count clamped to 6 in prompt, got: %s", batchEng.lastReq.Prompt)
	}

	// 2. Single-exercise variant generation linked via parent_exercise_id.
	varEng := &stubQuizEngine{
		id: "mock:variant",
		response: `{
  "q_type": "single_choice",
  "difficulty": "medium",
  "stem_md": "变式题：若 $d_k = 144$ 且各分量独立同分布于均值 0、方差 1，未缩放点积方差为：",
  "options": ["A. 12", "B. 72", "C. 144", "D. 288"],
  "answer_md": "C",
  "analysis_md": "144 项独立随机变量之和的方差为 144。"
}`,
	}
	variant, err := GenerateVariant(ctx, st, varEng, "ex-seed-1", "加大维度参数")
	if err != nil {
		t.Fatalf("GenerateVariant: %v", err)
	}
	if variant.ParentExerciseID != "ex-seed-1" {
		t.Fatalf("expected parent_exercise_id=ex-seed-1, got %q", variant.ParentExerciseID)
	}
	if variant.Origin != "ai_generated" || variant.NodeID != "node-ch2-s1" {
		t.Fatalf("unexpected variant metadata: %+v", variant)
	}
}

func TestExerciseToForkContextInjection(t *testing.T) {
	ctx := context.Background()
	st, courseID := setupQuizTestStore(t)

	// Record a wrong user answer on ex-seed-1 first.
	if _, _, err := GradeExercise(ctx, st, nil, "ex-seed-1", "B"); err != nil {
		t.Fatalf("grade ex-seed-1: %v", err)
	}
	ex, err := st.GetExercise(ctx, "ex-seed-1")
	if err != nil {
		t.Fatalf("get ex-seed-1: %v", err)
	}

	spec := BuildExerciseForkSpec(*ex)
	if spec.OriginType != "exercise" || spec.OriginRefID != ex.ID {
		t.Fatalf("unexpected fork spec: %+v", spec)
	}
	if !strings.Contains(spec.InitialQuestion, "B") {
		t.Fatalf("expected initial question to include user answer B, got: %s", spec.InitialQuestion)
	}

	forkNode, err := st.CreateForkNode(ctx, store.CreateForkParams{
		CourseID:    courseID,
		ParentID:    spec.ParentNodeID,
		Title:       spec.Title,
		OriginType:  spec.OriginType,
		OriginRefID: spec.OriginRefID,
		QuoteText:   spec.QuoteText,
	})
	if err != nil {
		t.Fatalf("CreateForkNode: %v", err)
	}

	convCtx, err := ai.BuildConversationContext(ctx, st, forkNode.ID, "")
	if err != nil {
		t.Fatalf("BuildConversationContext: %v", err)
	}
	for _, want := range []string{
		"所属主干节点：",
		"绑定习题精讲上下文",
		"d_k = 64",
		"标准答案：C",
		"参考解析：",
		"学生当前作答：B",
	} {
		if !strings.Contains(convCtx.ContextSummary, want) {
			t.Fatalf("expected ContextSummary to contain %q, got:\n%s", want, convCtx.ContextSummary)
		}
	}
}
