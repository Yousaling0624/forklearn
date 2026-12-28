package curriculum_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"forklearn/internal/ai"
	"forklearn/internal/curriculum"
	"forklearn/internal/model"
	"forklearn/internal/outline"
	"forklearn/internal/store"
)

type mockEngine struct {
	id       string
	streamFn func(ctx context.Context, req ai.ChatRequest, onChunk func(ai.Chunk)) error
	structFn func(ctx context.Context, req ai.StructuredRequest) (string, error)
}

func (m *mockEngine) ID() string          { return m.id }
func (m *mockEngine) DisplayName() string { return m.id }
func (m *mockEngine) StreamChat(ctx context.Context, req ai.ChatRequest, onChunk func(ai.Chunk)) error {
	if m.streamFn != nil {
		return m.streamFn(ctx, req, onChunk)
	}
	return nil
}
func (m *mockEngine) GenerateStructured(ctx context.Context, req ai.StructuredRequest) (string, error) {
	if m.structFn != nil {
		return m.structFn(ctx, req)
	}
	return "", errors.New("not implemented")
}

func setupTestCourse(t *testing.T, sourceMD string) (*store.Store, model.Course) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	c := model.Course{
		ID:            "course_test",
		Title:         "测试课程",
		Description:   "M4 自动化测试课程",
		DirName:       "course_test",
		OutlineStatus: "ready",
	}
	if err := st.CreateCourse(ctx, c); err != nil {
		t.Fatalf("create course: %v", err)
	}
	if sourceMD != "" {
		p := filepath.Join(st.CourseMaterialsDir(c.DirName), "source.md")
		if err := os.WriteFile(p, []byte(sourceMD), 0o644); err != nil {
			t.Fatalf("write source.md: %v", err)
		}
	}
	return st, c
}

func TestQueuePriorityPreemptionPromote(t *testing.T) {
	sourceMD := strings.Join([]string{
		"# 第一章 基础概念",
		"## 节1 向量空间",
		"向量空间的定义与基本公理。",
		"## 节2 内积与范数",
		"内积诱导范数与柯西施瓦茨不等式。",
		"## 节3 特征值分解",
		"方阵的特征值与特征向量求解方法。",
		"## 节4 奇异值分解",
		"任意矩阵的奇异值分解及其几何意义。",
	}, "\n")
	st, c := setupTestCourse(t, sourceMD)
	ctx := context.Background()

	root := model.Node{ID: "root", CourseID: c.ID, TrunkAncestorID: "root", Kind: model.NodeKindRoot, OrderIndex: 0, Title: c.Title}
	ch1 := model.Node{ID: "ch1", CourseID: c.ID, ParentID: "root", TrunkAncestorID: "ch1", Kind: model.NodeKindChapter, OrderIndex: 1, Title: "第一章 基础概念"}
	sec1 := model.Node{ID: "sec1", CourseID: c.ID, ParentID: "ch1", TrunkAncestorID: "sec1", Kind: model.NodeKindSection, OrderIndex: 2, Title: "节1 向量空间", SourceStartLine: 2, SourceEndLine: 3}
	sec2 := model.Node{ID: "sec2", CourseID: c.ID, ParentID: "ch1", TrunkAncestorID: "sec2", Kind: model.NodeKindSection, OrderIndex: 3, Title: "节2 内积与范数", SourceStartLine: 4, SourceEndLine: 5}
	sec3 := model.Node{ID: "sec3", CourseID: c.ID, ParentID: "ch1", TrunkAncestorID: "sec3", Kind: model.NodeKindSection, OrderIndex: 4, Title: "节3 特征值分解", SourceStartLine: 6, SourceEndLine: 7}
	sec4 := model.Node{ID: "sec4", CourseID: c.ID, ParentID: "ch1", TrunkAncestorID: "sec4", Kind: model.NodeKindSection, OrderIndex: 5, Title: "节4 奇异值分解", SourceStartLine: 8, SourceEndLine: 9}
	for _, n := range []model.Node{root, ch1, sec1, sec2, sec3, sec4} {
		if err := st.CreateNode(ctx, n); err != nil {
			t.Fatalf("create node %s: %v", n.ID, err)
		}
	}

	sec1Started := make(chan struct{})
	releaseSec1 := make(chan struct{})
	allDone := make(chan struct{})

	var mu sync.Mutex
	var execOrder []string

	eng := &mockEngine{
		id: "mock:channel",
		streamFn: func(ctx context.Context, req ai.ChatRequest, onChunk func(ai.Chunk)) error {
			mu.Lock()
			execOrder = append(execOrder, req.NodeID)
			mu.Unlock()

			if req.NodeID == "sec1" {
				close(sec1Started)
				select {
				case <-releaseSec1:
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			onChunk(ai.Chunk{Delta: "# 精编 " + req.NodeID + "\n\n规范内容。", EngineUsed: "mock:channel"})
			onChunk(ai.Chunk{Done: true, EngineUsed: "mock:channel"})
			return nil
		},
	}

	var completedCount int
	var evMu sync.Mutex
	q := curriculum.NewQueue(st, func() ai.Engine { return eng }, curriculum.WithOnEvent(func(ev curriculum.Event) {
		if ev.Kind == curriculum.EventCompleted {
			evMu.Lock()
			completedCount++
			if completedCount == 4 {
				close(allDone)
			}
			evMu.Unlock()
		}
	}))
	defer q.Close()

	if err := q.Enqueue(ctx, c.ID, []string{"sec1", "sec2", "sec3", "sec4"}, true); err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	select {
	case <-sec1Started:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for sec1 to start")
	}

	// While sec1 is running, promote sec4 to the front of the queue!
	if !q.Promote("sec4") {
		t.Fatal("expected Promote(sec4) to return true")
	}
	// Concurrent progress read to exercise race detector.
	_ = q.Progress(c.ID)

	close(releaseSec1)

	select {
	case <-allDone:
	case <-time.After(4 * time.Second):
		t.Fatal("timed out waiting for all 4 sections to complete")
	}

	mu.Lock()
	got := append([]string(nil), execOrder...)
	mu.Unlock()
	want := []string{"sec1", "sec4", "sec2", "sec3"}
	if !slices.Equal(got, want) {
		t.Fatalf("unexpected execution order: got %v, want %v", got, want)
	}
}

func TestQueueRateLimitRetryClearsPartialAndPreservesOldOnFailure(t *testing.T) {
	sourceMD := "# 第1章\n## 1.1 矩阵乘法\n矩阵乘法满足结合律但不满足交换律。\n"
	st, c := setupTestCourse(t, sourceMD)
	ctx := context.Background()

	root := model.Node{ID: "root", CourseID: c.ID, TrunkAncestorID: "root", Kind: model.NodeKindRoot, OrderIndex: 0, Title: c.Title}
	sec := model.Node{
		ID: "sec1", CourseID: c.ID, ParentID: "root", TrunkAncestorID: "sec1",
		Kind: model.NodeKindSection, OrderIndex: 1, Title: "1.1 矩阵乘法",
		SourceStartLine: 2, SourceEndLine: 3,
		ContentMD: "旧讲义内容（成功前必须保留）",
		GenStatus: model.GenStatusDone,
	}
	for _, n := range []model.Node{root, sec} {
		if err := st.CreateNode(ctx, n); err != nil {
			t.Fatalf("create node: %v", err)
		}
	}

	var attempts int
	var resets int
	var mu sync.Mutex
	doneCh := make(chan curriculum.Event, 4)

	eng := &mockEngine{
		id: "mock:retry",
		streamFn: func(ctx context.Context, req ai.ChatRequest, onChunk func(ai.Chunk)) error {
			mu.Lock()
			attempts++
			cur := attempts
			mu.Unlock()
			if cur == 1 {
				onChunk(ai.Chunk{Delta: "半截错误片段_不应该残留", EngineUsed: "mock:retry"})
				return errors.New("HTTP 429 Too Many Requests: rate limit exceeded")
			}
			onChunk(ai.Chunk{Delta: "## 1.1 矩阵乘法\n\n", EngineUsed: "mock:retry"})
			onChunk(ai.Chunk{Delta: "结合律：$(AB)C = A(BC)$。", EngineUsed: "mock:retry"})
			onChunk(ai.Chunk{Done: true, EngineUsed: "mock:retry"})
			return nil
		},
	}

	q := curriculum.NewQueue(st, func() ai.Engine { return eng },
		curriculum.WithBackoff(2*time.Millisecond, 2),
		curriculum.WithOnEvent(func(ev curriculum.Event) {
			if ev.Kind == curriculum.EventStreamReset {
				mu.Lock()
				resets++
				mu.Unlock()
			}
			if ev.Kind == curriculum.EventCompleted || ev.Kind == curriculum.EventFailed {
				doneCh <- ev
			}
		}),
	)
	defer q.Close()

	if err := q.RegenerateNode(ctx, c.ID, "sec1"); err != nil {
		t.Fatalf("regenerate: %v", err)
	}

	select {
	case ev := <-doneCh:
		if ev.Kind != curriculum.EventCompleted {
			t.Fatalf("expected completed after 429 retry, got %s (%s)", ev.Kind, ev.Error)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for retry completion")
	}

	mu.Lock()
	gotResets := resets
	gotAttempts := attempts
	mu.Unlock()
	if gotAttempts != 2 || gotResets < 2 {
		t.Fatalf("expected 2 attempts and >=2 stream_reset events, got attempts=%d resets=%d", gotAttempts, gotResets)
	}

	updated, err := st.GetNode(ctx, "sec1")
	if err != nil {
		t.Fatalf("get node: %v", err)
	}
	if strings.Contains(updated.ContentMD, "半截错误片段") {
		t.Fatalf("saved lecture must not retain failed partial fragment: %q", updated.ContentMD)
	}
	if !strings.Contains(updated.ContentMD, "$(AB)C = A(BC)$") {
		t.Fatalf("expected final lecture content saved, got %q", updated.ContentMD)
	}

	// Now simulate permanent failure during regeneration and confirm previous ContentMD is preserved.
	failEng := &mockEngine{
		id: "mock:fail",
		streamFn: func(ctx context.Context, req ai.ChatRequest, onChunk func(ai.Chunk)) error {
			onChunk(ai.Chunk{Delta: "不应落盘的失败文本", EngineUsed: "mock:fail"})
			return errors.New("upstream 500 internal error")
		},
	}
	q2 := curriculum.NewQueue(st, func() ai.Engine { return failEng },
		curriculum.WithOnEvent(func(ev curriculum.Event) {
			if ev.Kind == curriculum.EventFailed {
				doneCh <- ev
			}
		}),
	)
	defer q2.Close()

	if err := q2.RegenerateNode(ctx, c.ID, "sec1"); err != nil {
		t.Fatalf("regenerate fail case: %v", err)
	}
	select {
	case ev := <-doneCh:
		if ev.Kind != curriculum.EventFailed {
			t.Fatalf("expected failed event, got %s", ev.Kind)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for failed event")
	}

	afterFail, err := st.GetNode(ctx, "sec1")
	if err != nil {
		t.Fatalf("get node after fail: %v", err)
	}
	if afterFail.GenStatus != model.GenStatusFailed {
		t.Fatalf("expected gen_status=failed, got %s", afterFail.GenStatus)
	}
	if !strings.Contains(afterFail.ContentMD, "$(AB)C = A(BC)$") {
		t.Fatalf("expected old content_md preserved on failure, got %q", afterFail.ContentMD)
	}
}

func TestLeafChapterTargetingAndBinaryDataInterception(t *testing.T) {
	sourceMD := strings.Join([]string{
		"# 第一章 含小节的章",
		"## 1.1 子节 A",
		"子节 A 的原始教材内容。",
		"# 第二章 无子节的叶章节",
		"这一章直接包含正文，没有二级标题，必须作为叶章节入队精编。",
	}, "\n")
	st, c := setupTestCourse(t, sourceMD)
	ctx := context.Background()

	nodes := []model.Node{
		{ID: "root", CourseID: c.ID, TrunkAncestorID: "root", Kind: model.NodeKindRoot, OrderIndex: 0, Title: c.Title},
		{ID: "ch1", CourseID: c.ID, ParentID: "root", TrunkAncestorID: "ch1", Kind: model.NodeKindChapter, OrderIndex: 1, Title: "第一章 含小节的章", SourceStartLine: 1, SourceEndLine: 3},
		{ID: "sec1", CourseID: c.ID, ParentID: "ch1", TrunkAncestorID: "sec1", Kind: model.NodeKindSection, OrderIndex: 2, Title: "1.1 子节 A", SourceStartLine: 2, SourceEndLine: 3},
		{ID: "ch2_leaf", CourseID: c.ID, ParentID: "root", TrunkAncestorID: "ch2_leaf", Kind: model.NodeKindChapter, OrderIndex: 3, Title: "第二章 无子节的叶章节", SourceStartLine: 4, SourceEndLine: 5},
		{ID: "fb1", CourseID: c.ID, ParentID: "root", TrunkAncestorID: "fb1", Kind: model.NodeKindSection, OrderIndex: 4, Title: "损坏文件兜底", IsFallbackNode: true},
	}
	for _, n := range nodes {
		if err := st.CreateNode(ctx, n); err != nil {
			t.Fatalf("create node %s: %v", n.ID, err)
		}
	}

	targets := curriculum.LectureTargets(nodes)
	var targetIDs []string
	for _, tg := range targets {
		targetIDs = append(targetIDs, tg.ID)
	}
	if !slices.Equal(targetIDs, []string{"sec1", "ch2_leaf"}) {
		t.Fatalf("expected targets [sec1 ch2_leaf] (skipping non-leaf ch1 and fallback fb1), got %v", targetIDs)
	}

	// Verify leaf chapter source slicing.
	slice, err := curriculum.ExtractNodeSourceSlice(sourceMD, nodes[3], 2)
	if err != nil {
		t.Fatalf("extract leaf chapter slice: %v", err)
	}
	if !strings.Contains(slice.PrimaryText, "没有二级标题") {
		t.Fatalf("expected leaf chapter body in slice, got %q", slice.PrimaryText)
	}

	// Verify binary/corrupt legacy data interception.
	binaryNode := model.Node{
		ID:         "bin1",
		CourseID:   c.ID,
		ParentID:   "root",
		Kind:       model.NodeKindChapter,
		OrderIndex: 5,
		Title:      "旧版乱码章节",
		ContentMD:  "%PDF-1.7\n1 0 obj\n<< /Length 20 >>\nstream\n\x00\x01\x02binary\nendstream\nendobj",
	}
	if _, err := curriculum.ExtractNodeSourceSlice("", binaryNode, 2); !errors.Is(err, curriculum.ErrBinarySourceData) {
		t.Fatalf("expected ErrBinarySourceData for binary node, got %v", err)
	}

	// Verify queue intercepts binary source without invoking AI engine.
	if err := st.CreateNode(ctx, binaryNode); err != nil {
		t.Fatalf("create binary node: %v", err)
	}
	aiCalled := false
	failCh := make(chan curriculum.Event, 1)
	eng := &mockEngine{
		id: "mock:never",
		streamFn: func(ctx context.Context, req ai.ChatRequest, onChunk func(ai.Chunk)) error {
			aiCalled = true
			return nil
		},
	}
	q := curriculum.NewQueue(st, func() ai.Engine { return eng }, curriculum.WithOnEvent(func(ev curriculum.Event) {
		if ev.NodeID == "bin1" && ev.Kind == curriculum.EventFailed {
			failCh <- ev
		}
	}))
	defer q.Close()

	// Remove source.md so bin1 falls back to its legacy binary ContentMD.
	_ = os.Remove(filepath.Join(st.CourseMaterialsDir(c.DirName), "source.md"))
	if err := q.Enqueue(ctx, c.ID, []string{"bin1"}, true); err != nil {
		t.Fatalf("enqueue bin1: %v", err)
	}
	select {
	case ev := <-failCh:
		if !strings.Contains(ev.Error, "二进制或乱码") {
			t.Fatalf("expected binary interception message, got %q", ev.Error)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for binary interception failure")
	}
	if aiCalled {
		t.Fatal("AI engine must not be invoked for intercepted binary source data")
	}
}

func TestTwoStageOutlinePlannerAndStartupRecovery(t *testing.T) {
	sourceMD := strings.Join([]string{
		"# 第一章 词法分析",
		"词法分析器负责将字符流转换为记号流。",
		"## 1.1 正规式与有限自动机",
		"NFA 与 DFA 的等价性及子集构造法。",
		"# 第二章 语法分析",
		"自顶向下 LL(1) 与自底向上 LR(1) 分析方法。",
	}, "\n")
	st, c := setupTestCourse(t, sourceMD)
	ctx := context.Background()

	eng := &mockEngine{
		id: "mock:planner",
		structFn: func(ctx context.Context, req ai.StructuredRequest) (string, error) {
			return "```json\n" + `{
				"course_title": "编译原理精讲",
				"summary": "系统学习词法分析与语法分析核心理论。",
				"objectives": ["掌握 NFA 到 DFA 的转换", "理解 LL(1) 与 LR(1) 语法分析"],
				"chapters": [
					{
						"title": "第一章 词法分析",
						"summary": "词法规则与自动机基础",
						"objectives": ["理解记号流生成"],
						"start_line": 1,
						"end_line": 4,
						"sections": [
							{
								"title": "1.1 正规式与有限自动机",
								"summary": "子集构造法与最小化",
								"objectives": ["会手算子集构造"],
								"start_line": 3,
								"end_line": 4
							}
						]
					},
					{
						"title": "第二章 语法分析",
						"summary": "无子节的叶章节",
						"objectives": ["掌握语法树构建"],
						"start_line": 5,
						"end_line": 6,
						"sections": []
					}
				]
			}` + "\n```", nil
		},
	}

	planner := curriculum.NewPlanner(st, func() ai.Engine { return eng })
	res, err := planner.PlanCourseOutline(ctx, c.ID)
	if err != nil {
		t.Fatalf("PlanCourseOutline: %v", err)
	}
	if !res.UsedAI {
		t.Fatal("expected UsedAI=true")
	}
	// root + ch1 + sec1 + ch2(leaf) = 4 nodes; targets = [sec1, ch2] = 2 targets
	if len(res.Nodes) != 4 {
		t.Fatalf("expected 4 planned nodes, got %d", len(res.Nodes))
	}
	if len(res.TargetNodeIDs) != 2 {
		t.Fatalf("expected 2 target nodes (1 section + 1 leaf chapter), got %d", len(res.TargetNodeIDs))
	}

	// Simulate an interrupted 'generating' node and verify startup crash recovery.
	targetID := res.TargetNodeIDs[0]
	if err := st.UpdateNodeGenStatus(ctx, targetID, model.GenStatusGenerating, ""); err != nil {
		t.Fatalf("set generating: %v", err)
	}
	q := curriculum.NewQueue(st, nil)
	defer q.Close()
	recovered, err := q.RecoverOnStartup(ctx)
	if err != nil {
		t.Fatalf("RecoverOnStartup: %v", err)
	}
	if recovered != 1 {
		t.Fatalf("expected 1 recovered node, got %d", recovered)
	}
	n, err := st.GetNode(ctx, targetID)
	if err != nil {
		t.Fatalf("get recovered node: %v", err)
	}
	if n.GenStatus != model.GenStatusQueued {
		t.Fatalf("expected recovered gen_status=queued, got %s", n.GenStatus)
	}
	if _, err := os.Stat(filepath.Join(st.CourseMaterialsDir(c.DirName), "outline.json")); err != nil {
		t.Fatalf("expected materials/outline.json written: %v", err)
	}
}

func TestPlannerDeterministicMergesDuplicateChaptersAndSections(t *testing.T) {
	sourceMD := strings.Join([]string{
		"# 第3章 语法分析1-文法",
		"## 3.1 文法与形式语言",
		"内容 A。",
		"## 3.1 文法与形式语言",
		"重复页眉内容 B。",
		"# 第3章 语法分析2-概论与常用集合",
		"## 3.2 语法分析方法概述",
		"内容 C。",
		"# 第5章 语义分析1-属性文法和语法制导翻译",
		"## 5.1 属性文法",
		"内容 D。",
		"# 第5章 语义分析2-语义分析和中间代码产生",
		"## 5.2 语法制导翻译",
		"内容 E。",
	}, "\n")
	st, c := setupTestCourse(t, sourceMD)
	ctx := context.Background()

	planner := curriculum.NewPlanner(st, func() ai.Engine { return nil })
	res, err := planner.PlanCourseOutline(ctx, c.ID)
	if err != nil {
		t.Fatalf("PlanCourseOutline: %v", err)
	}
	if res.UsedAI {
		t.Fatal("expected deterministic outline")
	}
	if len(res.Outline.Chapters) != 2 {
		t.Fatalf("expected 2 merged chapters, got %d: %+v", len(res.Outline.Chapters), res.Outline.Chapters)
	}
	ch3 := res.Outline.Chapters[0]
	if ch3.Title != "第3章 语法分析" {
		t.Fatalf("expected merged chapter title %q, got %q", "第3章 语法分析", ch3.Title)
	}
	if len(ch3.Sections) != 2 || ch3.Sections[0].Title != "3.1 文法与形式语言" || ch3.Sections[1].Title != "3.2 语法分析方法概述" {
		t.Fatalf("unexpected 第3章 sections: %+v", ch3.Sections)
	}
	ch5 := res.Outline.Chapters[1]
	if ch5.Title != "第5章 语义分析" {
		t.Fatalf("expected merged chapter title %q, got %q", "第5章 语义分析", ch5.Title)
	}
	if len(ch5.Sections) != 2 {
		t.Fatalf("expected 2 sections under 第5章, got %d: %+v", len(ch5.Sections), ch5.Sections)
	}
	if len(res.TargetNodeIDs) != 4 {
		t.Fatalf("expected 4 section lecture targets, got %d", len(res.TargetNodeIDs))
	}
}

func setupQueueControlCourse(t *testing.T) (*store.Store, model.Course) {
	t.Helper()
	sourceMD := strings.Join([]string{
		"# 第一章 队列控制",
		"## 1.1 第一节",
		"第一节原始教材正文。",
		"## 1.2 第二节",
		"第二节原始教材正文。",
	}, "\n")
	st, c := setupTestCourse(t, sourceMD)
	ctx := context.Background()
	nodes := []model.Node{
		{ID: "q_root", CourseID: c.ID, TrunkAncestorID: "q_root", Kind: model.NodeKindRoot, OrderIndex: 0, Title: c.Title},
		{ID: "q_sec1", CourseID: c.ID, ParentID: "q_root", TrunkAncestorID: "q_sec1", Kind: model.NodeKindSection, OrderIndex: 1, Title: "1.1 第一节", SourceStartLine: 2, SourceEndLine: 3},
		{ID: "q_sec2", CourseID: c.ID, ParentID: "q_root", TrunkAncestorID: "q_sec2", Kind: model.NodeKindSection, OrderIndex: 2, Title: "1.2 第二节", SourceStartLine: 4, SourceEndLine: 5},
	}
	for _, n := range nodes {
		if err := st.CreateNode(ctx, n); err != nil {
			t.Fatalf("create node %s: %v", n.ID, err)
		}
	}
	return st, c
}

func waitQueueCondition(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestPauseStopsActiveStreamAndResumeContinues(t *testing.T) {
	st, c := setupQueueControlCourse(t)
	ctx := context.Background()

	firstStarted := make(chan struct{})
	var firstOnce sync.Once
	var mu sync.Mutex
	starts := map[string]int{}

	eng := &mockEngine{
		id: "mock:pause",
		streamFn: func(ctx context.Context, req ai.ChatRequest, onChunk func(ai.Chunk)) error {
			mu.Lock()
			starts[req.NodeID]++
			attempt := starts[req.NodeID]
			mu.Unlock()
			if req.NodeID == "q_sec1" && attempt == 1 {
				firstOnce.Do(func() { close(firstStarted) })
				<-ctx.Done()
				return ctx.Err()
			}
			onChunk(ai.Chunk{Delta: "# 讲义 " + req.NodeID, EngineUsed: "mock:pause"})
			onChunk(ai.Chunk{Done: true, EngineUsed: "mock:pause"})
			return nil
		},
	}

	q := curriculum.NewQueue(st, func() ai.Engine { return eng })
	defer q.Close()

	if err := q.Enqueue(ctx, c.ID, []string{"q_sec1", "q_sec2"}, false); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	select {
	case <-firstStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for first section to start")
	}

	q.Pause(c.ID)
	waitQueueCondition(t, "paused queue with interrupted node requeued", func() bool {
		p := q.Progress(c.ID)
		return p.Paused && !p.Running && p.Queued == 2
	})

	mu.Lock()
	sec2Starts := starts["q_sec2"]
	mu.Unlock()
	if sec2Starts != 0 {
		t.Fatalf("second section must not start while paused, got %d starts", sec2Starts)
	}
	firstNode, err := st.GetNode(ctx, "q_sec1")
	if err != nil {
		t.Fatalf("get paused node: %v", err)
	}
	if firstNode.GenStatus != model.GenStatusQueued {
		t.Fatalf("expected interrupted node back to queued, got %s", firstNode.GenStatus)
	}
	if firstNode.ContentMD != "" {
		t.Fatalf("paused partial stream must not be saved, got %q", firstNode.ContentMD)
	}

	q.Resume(c.ID)
	waitQueueCondition(t, "resume completes both sections", func() bool {
		p := q.Progress(c.ID)
		return !p.Paused && !p.Running && p.Queued == 0 && p.Completed == 2
	})

	mu.Lock()
	sec1Starts, sec2Starts := starts["q_sec1"], starts["q_sec2"]
	mu.Unlock()
	if sec1Starts != 2 || sec2Starts != 1 {
		t.Fatalf("expected sec1 to run twice (interrupted + resumed) and sec2 once, got sec1=%d sec2=%d", sec1Starts, sec2Starts)
	}
	for _, id := range []string{"q_sec1", "q_sec2"} {
		n, err := st.GetNode(ctx, id)
		if err != nil {
			t.Fatalf("get %s: %v", id, err)
		}
		if n.GenStatus != model.GenStatusDone || !strings.Contains(n.ContentMD, "# 讲义 "+id) {
			t.Fatalf("expected %s completed with saved lecture, got status=%s content=%q", id, n.GenStatus, n.ContentMD)
		}
	}
}

func TestCancelCurrentSkipsNodeAndContinuesQueue(t *testing.T) {
	st, c := setupQueueControlCourse(t)
	ctx := context.Background()

	firstStarted := make(chan struct{})
	var firstOnce sync.Once
	completedCh := make(chan string, 4)

	eng := &mockEngine{
		id: "mock:cancel-current",
		streamFn: func(ctx context.Context, req ai.ChatRequest, onChunk func(ai.Chunk)) error {
			if req.NodeID == "q_sec1" {
				firstOnce.Do(func() { close(firstStarted) })
				<-ctx.Done()
				return ctx.Err()
			}
			onChunk(ai.Chunk{Delta: "# 讲义 " + req.NodeID, EngineUsed: "mock:cancel-current"})
			onChunk(ai.Chunk{Done: true, EngineUsed: "mock:cancel-current"})
			return nil
		},
	}

	q := curriculum.NewQueue(st, func() ai.Engine { return eng }, curriculum.WithOnEvent(func(ev curriculum.Event) {
		if ev.Kind == curriculum.EventCompleted {
			completedCh <- ev.NodeID
		}
	}))
	defer q.Close()

	if err := q.Enqueue(ctx, c.ID, []string{"q_sec1", "q_sec2"}, false); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	select {
	case <-firstStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for first section to start")
	}

	q.CancelCurrent()
	select {
	case id := <-completedCh:
		if id != "q_sec2" {
			t.Fatalf("expected q_sec2 to complete after skipping q_sec1, got %s", id)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for q_sec2 completion after CancelCurrent")
	}

	waitQueueCondition(t, "queue idle after current canceled and next completed", func() bool {
		p := q.Progress(c.ID)
		return !p.Running && !p.Paused && p.Queued == 0 && p.Completed == 1
	})
	skipped, err := st.GetNode(ctx, "q_sec1")
	if err != nil {
		t.Fatalf("get skipped node: %v", err)
	}
	if skipped.GenStatus != model.GenStatusIdle {
		t.Fatalf("canceled node must return to idle (not stay queued/generating), got %s", skipped.GenStatus)
	}
	if skipped.ContentMD != "" {
		t.Fatalf("canceled node must not save partial content, got %q", skipped.ContentMD)
	}
	done, err := st.GetNode(ctx, "q_sec2")
	if err != nil {
		t.Fatalf("get completed node: %v", err)
	}
	if done.GenStatus != model.GenStatusDone {
		t.Fatalf("expected queued follower to finish, got %s", done.GenStatus)
	}
}

func TestCancelCourseClearsActivePendingAndPausedState(t *testing.T) {
	st, c := setupQueueControlCourse(t)
	ctx := context.Background()

	firstStarted := make(chan struct{})
	var firstOnce sync.Once
	stoppedCh := make(chan curriculum.Event, 2)
	var mu sync.Mutex
	starts := map[string]int{}

	eng := &mockEngine{
		id: "mock:cancel-all",
		streamFn: func(ctx context.Context, req ai.ChatRequest, onChunk func(ai.Chunk)) error {
			mu.Lock()
			starts[req.NodeID]++
			mu.Unlock()
			firstOnce.Do(func() { close(firstStarted) })
			<-ctx.Done()
			return ctx.Err()
		},
	}

	q := curriculum.NewQueue(st, func() ai.Engine { return eng }, curriculum.WithOnEvent(func(ev curriculum.Event) {
		if ev.Kind == curriculum.EventStopped {
			stoppedCh <- ev
		}
	}))
	defer q.Close()

	if err := q.Enqueue(ctx, c.ID, []string{"q_sec1", "q_sec2"}, false); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	select {
	case <-firstStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for first section to start")
	}

	// Pausing first must not prevent CancelCourse from draining everything.
	q.Pause(c.ID)
	waitQueueCondition(t, "paused before cancel all", func() bool {
		p := q.Progress(c.ID)
		return p.Paused && !p.Running && p.Queued == 2
	})
	q.CancelCourse(c.ID)
	select {
	case <-stoppedCh:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for EventStopped")
	}
	waitQueueCondition(t, "fully canceled progress snapshot", func() bool {
		p := q.Progress(c.ID)
		return !p.Running && !p.Paused && p.Queued == 0
	})

	mu.Lock()
	sec2Starts := starts["q_sec2"]
	mu.Unlock()
	if sec2Starts != 0 {
		t.Fatalf("pending section must never start after cancel all, got %d starts", sec2Starts)
	}
	for _, id := range []string{"q_sec1", "q_sec2"} {
		n, err := st.GetNode(ctx, id)
		if err != nil {
			t.Fatalf("get %s: %v", id, err)
		}
		if n.GenStatus != model.GenStatusIdle {
			t.Fatalf("expected %s restored to idle after cancel all, got %s", id, n.GenStatus)
		}
	}
}

func TestProgressIgnoresUnbackedQueuedRows(t *testing.T) {
	st, c := setupQueueControlCourse(t)
	ctx := context.Background()
	for _, id := range []string{"q_sec1", "q_sec2"} {
		if err := st.UpdateNodeGenStatus(ctx, id, model.GenStatusQueued, ""); err != nil {
			t.Fatalf("mark %s queued: %v", id, err)
		}
	}
	q := curriculum.NewQueue(st, nil)
	defer q.Close()

	p := q.Progress(c.ID)
	if p.Running || p.Paused || p.Queued != 0 {
		t.Fatalf("DB rows left 'queued' without a live queue must not show as running/queued, got %+v", p)
	}
}

func compilerPrinciplesSourceMD() string {
	return strings.Join([]string{
		"# 第3章 语法分析",
		"## 3.1 文法与形式语言",
		"3.1 正文。",
		"## 3.2 语法分析方法概述",
		"3.2 正文。",
		"## 3.3 自上而下分析",
		"3.3 正文。",
		"# 3.4 自上而下分析方法",
		"## 3.4.1 自上而下分析的一般方法",
		"3.4.1 正文。",
		"## 3.4.2 递归下降分析",
		"3.4.2 正文。",
		"# 3.5 自下而上分析方法",
		"## 3.5.1 移进-归约分析",
		"3.5.1 正文。",
		"# 第5章 语义分析（1）：属性文法和语法制导翻译",
		"## 5.1 属性文法",
		"5.1 正文。",
		"## 5.2 语法制导翻译",
		"5.2 正文。",
		"# 5.3 赋值语句的翻译",
		"## 5.3.1 简单赋值语句的翻译",
		"5.3.1 正文。",
		"# 5.4 布尔表达式的翻译",
		"## 5.4.1 布尔表达式的翻译",
		"5.4.1 正文。",
		"# 5.5 控制语句的翻译",
		"## 5.5.1 控制语句的翻译",
		"5.5.1 正文。",
	}, "\n")
}

func assertCompilerPrinciplesPlan(t *testing.T, plan curriculum.PlannedOutline, nodes []model.Node) {
	t.Helper()
	if len(plan.Chapters) != 2 {
		t.Fatalf("expected 2 chapters (第3章, 第5章), got %d: %+v", len(plan.Chapters), plan.Chapters)
	}
	if plan.Chapters[0].Title != "第3章 语法分析" {
		t.Fatalf("chapter 0 title = %q, want %q", plan.Chapters[0].Title, "第3章 语法分析")
	}
	if plan.Chapters[1].Title != "第5章 语义分析" {
		t.Fatalf("chapter 1 title = %q, want %q", plan.Chapters[1].Title, "第5章 语义分析")
	}
	var sec3, sec5 []string
	for _, s := range plan.Chapters[0].Sections {
		sec3 = append(sec3, s.Title)
	}
	for _, s := range plan.Chapters[1].Sections {
		sec5 = append(sec5, s.Title)
	}
	want3 := []string{"3.1 文法与形式语言", "3.2 语法分析方法概述", "3.3 自上而下分析", "3.4 自上而下分析方法", "3.5 自下而上分析方法"}
	want5 := []string{"5.1 属性文法", "5.2 语法制导翻译", "5.3 赋值语句的翻译", "5.4 布尔表达式的翻译", "5.5 控制语句的翻译"}
	if !slices.Equal(sec3, want3) {
		t.Fatalf("chapter 3 sections = %v, want %v", sec3, want3)
	}
	if !slices.Equal(sec5, want5) {
		t.Fatalf("chapter 5 sections = %v, want %v", sec5, want5)
	}
	for _, n := range nodes {
		if n.Kind == model.NodeKindChapter {
			for _, bad := range []string{"3.4 自上而下分析方法", "3.5 自下而上分析方法", "5.3 赋值语句的翻译", "5.4 布尔表达式的翻译", "5.5 控制语句的翻译"} {
				if n.Title == bad {
					t.Fatalf("misplaced chapter node %q must be folded into its parent chapter", bad)
				}
			}
		}
		if n.Kind == model.NodeKindChapter || n.Kind == model.NodeKindSection {
			if info, ok := outline.ParseSectionNumber(strings.TrimSpace(n.Title)); ok && info.Depth > 2 {
				t.Fatalf("%s node %q is a numbered subsection that must be folded into %s", n.Kind, n.Title, info.Section)
			}
		}
	}
	var sec34, sec53 string
	for _, n := range nodes {
		if n.Kind != model.NodeKindSection {
			continue
		}
		switch n.Title {
		case "3.4 自上而下分析方法":
			sec34 = n.ContentMD
		case "5.3 赋值语句的翻译":
			sec53 = n.ContentMD
		}
	}
	if strings.Count(sec34, "### 3.4.1 ") != 1 || strings.Count(sec34, "### 3.4.2 ") != 1 {
		t.Fatalf("folded section 3.4 must contain each subsection heading exactly once:\n%s", sec34)
	}
	if !strings.Contains(sec34, "3.4.1 正文。") || !strings.Contains(sec34, "3.4.2 正文。") {
		t.Fatalf("folded section 3.4 lost sub-heading content:\n%s", sec34)
	}
	if strings.Count(sec53, "### 5.3.1 ") != 1 || !strings.Contains(sec53, "5.3.1 正文。") {
		t.Fatalf("folded section 5.3 lost sub-heading content:\n%s", sec53)
	}
}

func TestPlannerFixesNumberedSectionChaptersAndSplitTitleSuffixes(t *testing.T) {
	st, c := setupTestCourse(t, compilerPrinciplesSourceMD())
	ctx := context.Background()

	planner := curriculum.NewPlanner(st, func() ai.Engine { return nil })
	res, err := planner.PlanCourseOutline(ctx, c.ID)
	if err != nil {
		t.Fatalf("PlanCourseOutline: %v", err)
	}
	if res.UsedAI {
		t.Fatal("expected deterministic outline")
	}
	assertCompilerPrinciplesPlan(t, res.Outline, res.Nodes)
	if len(res.TargetNodeIDs) != 10 {
		t.Fatalf("expected 10 section lecture targets, got %d: %v", len(res.TargetNodeIDs), res.TargetNodeIDs)
	}
}

func TestPlannerFoldsAIMisplacedSectionChapters(t *testing.T) {
	st, c := setupTestCourse(t, compilerPrinciplesSourceMD())
	ctx := context.Background()

	eng := &mockEngine{
		id: "mock:planner-compiler",
		structFn: func(ctx context.Context, req ai.StructuredRequest) (string, error) {
			return `{
				"course_title": "编译原理",
				"summary": "语法分析与语义分析。",
				"objectives": ["掌握语法分析", "理解语义分析"],
				"chapters": [
					{
						"title": "第3章 语法分析",
						"summary": "语法分析",
						"objectives": ["理解文法"],
						"start_line": 1,
						"end_line": 7,
						"sections": [
							{"title": "3.1 文法与形式语言", "summary": "文法", "objectives": ["掌握文法"], "start_line": 2, "end_line": 3},
							{"title": "3.2 语法分析方法概述", "summary": "概述", "objectives": ["了解方法"], "start_line": 4, "end_line": 5},
							{"title": "3.3 自上而下分析", "summary": "自上而下", "objectives": ["掌握自上而下"], "start_line": 6, "end_line": 7}
						]
					},
					{
						"title": "3.4 自上而下分析方法",
						"summary": "自上而下分析方法",
						"objectives": ["掌握递归下降"],
						"start_line": 8,
						"end_line": 12,
						"sections": [
							{"title": "3.4.1 自上而下分析的一般方法", "summary": "一般方法", "objectives": ["了解"], "start_line": 9, "end_line": 10},
							{"title": "3.4.2 递归下降分析", "summary": "递归下降", "objectives": ["掌握"], "start_line": 11, "end_line": 12}
						]
					},
					{
						"title": "3.5 自下而上分析方法",
						"summary": "自下而上分析方法",
						"objectives": ["掌握 LR"],
						"start_line": 13,
						"end_line": 15,
						"sections": [
							{"title": "3.5.1 移进-归约分析", "summary": "移进归约", "objectives": ["理解"], "start_line": 14, "end_line": 15}
						]
					},
					{
						"title": "第5章 语义分析（1）：属性文法和语法制导翻译",
						"summary": "语义分析",
						"objectives": ["理解属性文法"],
						"start_line": 16,
						"end_line": 20,
						"sections": [
							{"title": "5.1 属性文法", "summary": "属性文法", "objectives": ["掌握"], "start_line": 17, "end_line": 18},
							{"title": "5.2 语法制导翻译", "summary": "语法制导翻译", "objectives": ["掌握"], "start_line": 19, "end_line": 20}
						]
					},
					{
						"title": "5.3 赋值语句的翻译",
						"summary": "赋值语句",
						"objectives": ["掌握赋值翻译"],
						"start_line": 21,
						"end_line": 23,
						"sections": [
							{"title": "5.3.1 简单赋值语句的翻译", "summary": "简单赋值", "objectives": ["理解"], "start_line": 22, "end_line": 23}
						]
					},
					{
						"title": "5.4 布尔表达式的翻译",
						"summary": "布尔表达式",
						"objectives": ["掌握布尔翻译"],
						"start_line": 24,
						"end_line": 26,
						"sections": [
							{"title": "5.4.1 布尔表达式的翻译", "summary": "布尔翻译", "objectives": ["理解"], "start_line": 25, "end_line": 26}
						]
					},
					{
						"title": "5.5 控制语句的翻译",
						"summary": "控制语句",
						"objectives": ["掌握控制语句翻译"],
						"start_line": 27,
						"end_line": 29,
						"sections": [
							{"title": "5.5.1 控制语句的翻译", "summary": "控制翻译", "objectives": ["理解"], "start_line": 28, "end_line": 29}
						]
					}
				]
			}`, nil
		},
	}
	planner := curriculum.NewPlanner(st, func() ai.Engine { return eng })
	res, err := planner.PlanCourseOutline(ctx, c.ID)
	if err != nil {
		t.Fatalf("PlanCourseOutline: %v", err)
	}
	if !res.UsedAI {
		t.Fatal("expected UsedAI=true")
	}
	assertCompilerPrinciplesPlan(t, res.Outline, res.Nodes)
	if len(res.TargetNodeIDs) != 10 {
		t.Fatalf("expected 10 section lecture targets, got %d: %v", len(res.TargetNodeIDs), res.TargetNodeIDs)
	}
}

func compilerPrinciplesFullSourceMD() string {
	return strings.Join([]string{
		"# 第3章 语法分析",
		"## 3.1 文法的概念",
		"3.1 正文。",
		"## 3.2 语法分析方法概述",
		"3.2 正文。",
		"## 3.3 自上而下分析",
		"3.3 正文。",
		"# 3.4 自上而下分析方法",
		"3.4 正文。",
		"### 3.4.1 LL(1) 分析法",
		"3.4.1 正文。",
		"### 3.4.2 递归下降分析",
		"3.4.2 正文。",
		"# 3.5 自下而上分析方法",
		"3.5 正文。",
		"### 3.5.2 SLR(1) 分析",
		"3.5.2 正文。",
		"### 3.5.3 LALR(1) 分析",
		"3.5.3 正文。",
		"### 3.5.4 LR(1) 分析",
		"3.5.4 正文。",
		"### 3.5.5 二义性文法的处理",
		"3.5.5 正文。",
		"### 3.5.6 自下而上分析的错误处理",
		"3.5.6 正文。",
		"# 第5章 语义分析（1）：属性文法和语法制导翻译",
		"## 5.1 属性文法",
		"5.1 正文。",
		"## 5.2 语法制导翻译",
		"5.2 正文。",
		"# 5.3 赋值语句的翻译",
		"5.3 正文。",
		"### 5.3.1 简单赋值语句",
		"5.3.1 正文。",
		"### 5.3.2 含数组引用的赋值语句",
		"5.3.2 正文。",
		"### 5.3.3 赋值语句的翻译（续）",
		"5.3.3 正文。",
		"# 5.4 布尔表达式的翻译",
		"5.4 正文。",
		"### 5.4.1 布尔表达式的翻译方法",
		"5.4.1 正文。",
		"### 5.4.2 短路代码的翻译",
		"5.4.2 正文。",
		"# 5.5 控制语句的翻译",
		"5.5 正文。",
		"### 5.5.1 条件语句的翻译",
		"5.5.1 正文。",
		"### 5.5.2 循环语句的翻译",
		"5.5.2 正文。",
		"### 5.5.3 跳转语句的翻译",
		"5.5.3 正文。",
		"### 5.5.4 过程调用的翻译",
		"5.5.4 正文。",
	}, "\n")
}

func assertCompilerPrinciplesFullPlan(t *testing.T, plan curriculum.PlannedOutline, nodes []model.Node) {
	t.Helper()
	if len(plan.Chapters) != 2 {
		t.Fatalf("expected 2 chapters, got %d: %+v", len(plan.Chapters), plan.Chapters)
	}
	if plan.Chapters[0].Title != "第3章 语法分析" || plan.Chapters[1].Title != "第5章 语义分析" {
		t.Fatalf("chapter titles = [%q, %q], want [第3章 语法分析, 第5章 语义分析]",
			plan.Chapters[0].Title, plan.Chapters[1].Title)
	}
	var sec3, sec5 []string
	for _, s := range plan.Chapters[0].Sections {
		sec3 = append(sec3, s.Title)
	}
	for _, s := range plan.Chapters[1].Sections {
		sec5 = append(sec5, s.Title)
	}
	want3 := []string{"3.1 文法的概念", "3.2 语法分析方法概述", "3.3 自上而下分析", "3.4 自上而下分析方法", "3.5 自下而上分析方法"}
	want5 := []string{"5.1 属性文法", "5.2 语法制导翻译", "5.3 赋值语句的翻译", "5.4 布尔表达式的翻译", "5.5 控制语句的翻译"}
	if !slices.Equal(sec3, want3) {
		t.Fatalf("chapter 3 sections = %v, want %v", sec3, want3)
	}
	if !slices.Equal(sec5, want5) {
		t.Fatalf("chapter 5 sections = %v, want %v", sec5, want5)
	}

	byTitle := make(map[string]model.Node)
	for _, n := range nodes {
		if n.Kind == model.NodeKindChapter || n.Kind == model.NodeKindSection {
			if info, ok := outline.ParseSectionNumber(strings.TrimSpace(n.Title)); ok && info.Depth > 2 {
				t.Fatalf("%s node %q is a numbered subsection that must be folded into %s", n.Kind, n.Title, info.Section)
			}
		}
		if n.Kind == model.NodeKindSection {
			byTitle[n.Title] = n
		}
	}
	checks := []struct {
		section  string
		headings []string
		bodies   []string
	}{
		{
			section:  "3.4 自上而下分析方法",
			headings: []string{"### 3.4.1 LL(1) 分析法", "### 3.4.2 递归下降分析"},
			bodies:   []string{"3.4.1 正文。", "3.4.2 正文。"},
		},
		{
			section: "3.5 自下而上分析方法",
			headings: []string{
				"### 3.5.2 SLR(1) 分析",
				"### 3.5.3 LALR(1) 分析",
				"### 3.5.4 LR(1) 分析",
				"### 3.5.5 二义性文法的处理",
				"### 3.5.6 自下而上分析的错误处理",
			},
			bodies: []string{"3.5.2 正文。", "3.5.3 正文。", "3.5.4 正文。", "3.5.5 正文。", "3.5.6 正文。"},
		},
		{
			section:  "5.3 赋值语句的翻译",
			headings: []string{"### 5.3.1 简单赋值语句", "### 5.3.2 含数组引用的赋值语句", "### 5.3.3 赋值语句的翻译（续）"},
			bodies:   []string{"5.3.1 正文。", "5.3.2 正文。", "5.3.3 正文。"},
		},
		{
			section:  "5.4 布尔表达式的翻译",
			headings: []string{"### 5.4.1 布尔表达式的翻译方法", "### 5.4.2 短路代码的翻译"},
			bodies:   []string{"5.4.1 正文。", "5.4.2 正文。"},
		},
		{
			section: "5.5 控制语句的翻译",
			headings: []string{
				"### 5.5.1 条件语句的翻译",
				"### 5.5.2 循环语句的翻译",
				"### 5.5.3 跳转语句的翻译",
				"### 5.5.4 过程调用的翻译",
			},
			bodies: []string{"5.5.1 正文。", "5.5.2 正文。", "5.5.3 正文。", "5.5.4 正文。"},
		},
	}
	for _, check := range checks {
		n, ok := byTitle[check.section]
		if !ok {
			t.Fatalf("missing section node %q in %v", check.section, byTitle)
		}
		for _, heading := range check.headings {
			if count := strings.Count(n.ContentMD, heading); count != 1 {
				t.Fatalf("section %q heading %q appears %d times, want 1:\n%s", check.section, heading, count, n.ContentMD)
			}
		}
		for _, body := range check.bodies {
			if count := strings.Count(n.ContentMD, body); count != 1 {
				t.Fatalf("section %q body %q appears %d times, want 1:\n%s", check.section, body, count, n.ContentMD)
			}
		}
	}
}

func assertBaseSectionTargets(t *testing.T, res *curriculum.PlanResult) {
	t.Helper()
	if len(res.TargetNodeIDs) != 10 {
		t.Fatalf("expected 10 section lecture targets, got %d: %v", len(res.TargetNodeIDs), res.TargetNodeIDs)
	}
	targets := make(map[string]bool, len(res.TargetNodeIDs))
	for _, id := range res.TargetNodeIDs {
		targets[id] = true
	}
	sectionCount := 0
	for _, n := range res.Nodes {
		if n.Kind != model.NodeKindSection {
			continue
		}
		sectionCount++
		if !targets[n.ID] {
			t.Fatalf("section %q (%s) should be a lecture target", n.Title, n.ID)
		}
	}
	if sectionCount != 10 {
		t.Fatalf("expected 10 materialized sections, got %d", sectionCount)
	}
}

func TestPlannerDeterministicFoldsAllNumberedSubsections(t *testing.T) {
	st, c := setupTestCourse(t, compilerPrinciplesFullSourceMD())
	ctx := context.Background()

	planner := curriculum.NewPlanner(st, func() ai.Engine { return nil })
	res, err := planner.PlanCourseOutline(ctx, c.ID)
	if err != nil {
		t.Fatalf("PlanCourseOutline: %v", err)
	}
	if res.UsedAI {
		t.Fatal("expected deterministic outline")
	}
	assertCompilerPrinciplesFullPlan(t, res.Outline, res.Nodes)
	assertBaseSectionTargets(t, res)

	res2, err := planner.PlanCourseOutline(ctx, c.ID)
	if err != nil {
		t.Fatalf("second PlanCourseOutline: %v", err)
	}
	assertCompilerPrinciplesFullPlan(t, res2.Outline, res2.Nodes)
	assertBaseSectionTargets(t, res2)
	if len(res2.Nodes) != len(res.Nodes) {
		t.Fatalf("re-plan changed node count: first=%d second=%d", len(res.Nodes), len(res2.Nodes))
	}
}

func TestPlannerFoldsFlattenedSiblingSubsectionsReturnedByAI(t *testing.T) {
	sourceMD := compilerPrinciplesFullSourceMD()
	st, c := setupTestCourse(t, sourceMD)
	ctx := context.Background()

	lines := strings.Split(sourceMD, "\n")
	plainHeading := func(line string) string {
		return strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "#"))
	}
	span := func(heading string) (int, int) {
		start := -1
		for i, line := range lines {
			if plainHeading(line) == heading {
				start = i + 1
				break
			}
		}
		if start < 0 {
			t.Fatalf("fixture heading %q not found", heading)
		}
		end := len(lines)
		for i := start; i < len(lines); i++ {
			if strings.HasPrefix(strings.TrimSpace(lines[i]), "#") {
				end = i
				break
			}
		}
		return start, end
	}
	section := func(title string) curriculum.PlannedSection {
		start, end := span(title)
		return curriculum.PlannedSection{
			Title:      title,
			Summary:    title + " 摘要",
			Objectives: []string{"掌握 " + title},
			StartLine:  start,
			EndLine:    end,
		}
	}
	chapter := func(title string, sectionTitles []string) curriculum.PlannedChapter {
		start, _ := span(title)
		end := start
		sections := make([]curriculum.PlannedSection, 0, len(sectionTitles))
		for _, secTitle := range sectionTitles {
			sec := section(secTitle)
			if sec.EndLine > end {
				end = sec.EndLine
			}
			sections = append(sections, sec)
		}
		return curriculum.PlannedChapter{
			Title:      title,
			Summary:    title + " 摘要",
			Objectives: []string{"掌握 " + title},
			StartLine:  start,
			EndLine:    end,
			Sections:   sections,
		}
	}

	planned := curriculum.PlannedOutline{
		CourseTitle: "编译原理",
		Summary:     "语法分析与语义分析。",
		Objectives:  []string{"掌握语法分析", "理解语义分析"},
		Chapters: []curriculum.PlannedChapter{
			chapter("第3章 语法分析", []string{
				"3.1 文法的概念",
				"3.2 语法分析方法概述",
				"3.3 自上而下分析",
				"3.4 自上而下分析方法",
				"3.4.1 LL(1) 分析法",
				"3.4.2 递归下降分析",
				"3.5 自下而上分析方法",
				"3.5.2 SLR(1) 分析",
				"3.5.3 LALR(1) 分析",
				"3.5.4 LR(1) 分析",
				"3.5.5 二义性文法的处理",
				"3.5.6 自下而上分析的错误处理",
			}),
			chapter("第5章 语义分析（1）：属性文法和语法制导翻译", []string{
				"5.1 属性文法",
				"5.2 语法制导翻译",
				"5.3 赋值语句的翻译",
				"5.3.1 简单赋值语句",
				"5.3.2 含数组引用的赋值语句",
				"5.3.3 赋值语句的翻译（续）",
				"5.4 布尔表达式的翻译",
				"5.4.1 布尔表达式的翻译方法",
				"5.4.2 短路代码的翻译",
				"5.5 控制语句的翻译",
				"5.5.1 条件语句的翻译",
				"5.5.2 循环语句的翻译",
				"5.5.3 跳转语句的翻译",
				"5.5.4 过程调用的翻译",
			}),
		},
	}
	raw, err := json.Marshal(planned)
	if err != nil {
		t.Fatalf("marshal mock AI outline: %v", err)
	}
	eng := &mockEngine{
		id: "mock:planner-compiler-flat-subsections",
		structFn: func(ctx context.Context, req ai.StructuredRequest) (string, error) {
			return string(raw), nil
		},
	}
	planner := curriculum.NewPlanner(st, func() ai.Engine { return eng })
	res, err := planner.PlanCourseOutline(ctx, c.ID)
	if err != nil {
		t.Fatalf("PlanCourseOutline: %v", err)
	}
	if !res.UsedAI {
		t.Fatal("expected UsedAI=true")
	}
	assertCompilerPrinciplesFullPlan(t, res.Outline, res.Nodes)
	assertBaseSectionTargets(t, res)
}

func TestLectureTargetsSkipsLegacySubsectionSectionNodes(t *testing.T) {
	nodes := []model.Node{
		{ID: "ch3", Kind: model.NodeKindChapter, Title: "第3章 语法分析"},
		{ID: "s34", ParentID: "ch3", Kind: model.NodeKindSection, Title: "3.4 自上而下分析方法"},
		{ID: "s341", ParentID: "ch3", Kind: model.NodeKindSection, Title: "3.4.1 LL(1) 分析法"},
		{ID: "ch5", Kind: model.NodeKindChapter, Title: "第5章 语义分析"},
		{ID: "s531", ParentID: "ch5", Kind: model.NodeKindSection, Title: "5.3.1 简单赋值语句"},
		{ID: "fork", ParentID: "s341", Kind: model.NodeKindFork, Title: "自定义"},
	}
	targets := curriculum.LectureTargets(nodes)
	var ids []string
	for _, target := range targets {
		ids = append(ids, target.ID)
	}
	want := []string{"s34", "ch5"}
	if !slices.Equal(ids, want) {
		t.Fatalf("LectureTargets = %v, want %v", ids, want)
	}
}
