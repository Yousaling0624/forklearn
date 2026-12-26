package uiapp_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"forklearn/internal/ai"
	"forklearn/internal/curriculum"
	"forklearn/internal/model"
	"forklearn/internal/uiapp"

	"github.com/egoist/mygo/ui"
)

type gatedMockEngine struct {
	id       string
	streamFn func(ctx context.Context, req ai.ChatRequest, onChunk func(ai.Chunk)) error
}

func (m *gatedMockEngine) ID() string          { return m.id }
func (m *gatedMockEngine) DisplayName() string { return m.id }
func (m *gatedMockEngine) StreamChat(ctx context.Context, req ai.ChatRequest, onChunk func(ai.Chunk)) error {
	return m.streamFn(ctx, req, onChunk)
}
func (m *gatedMockEngine) GenerateStructured(ctx context.Context, req ai.StructuredRequest) (string, error) {
	return "", errors.New("unused")
}

func TestStreamingReaderRetryResetAndFinalSave(t *testing.T) {
	ctx := context.Background()

	attempt1ChunkSent := make(chan struct{})
	releaseAttempt1Fail := make(chan struct{})
	attempt2Chunk1Sent := make(chan struct{})
	releaseAttempt2Chunk2 := make(chan struct{})
	attempt2Chunk2Sent := make(chan struct{})
	releaseFinish := make(chan struct{})

	var mu sync.Mutex
	attempts := 0

	eng := &gatedMockEngine{
		id: "mock:stream-ui",
		streamFn: func(ctx context.Context, req ai.ChatRequest, onChunk func(ai.Chunk)) error {
			mu.Lock()
			attempts++
			cur := attempts
			mu.Unlock()

			if cur == 1 {
				onChunk(ai.Chunk{Delta: "失败前的残片_SHOULD_RESET", EngineUsed: "mock:stream-ui"})
				close(attempt1ChunkSent)
				<-releaseAttempt1Fail
				return errors.New("HTTP 429 Too Many Requests")
			}

			onChunk(ai.Chunk{Delta: "第一段增量精讲：自注意力机制核心推导", EngineUsed: "mock:stream-ui"})
			close(attempt2Chunk1Sent)
			<-releaseAttempt2Chunk2

			onChunk(ai.Chunk{Delta: "\n\n第二段增量精讲：多头并行子空间投影", EngineUsed: "mock:stream-ui"})
			close(attempt2Chunk2Sent)
			<-releaseFinish

			onChunk(ai.Chunk{Done: true, EngineUsed: "mock:stream-ui"})
			return nil
		},
	}

	app, _, st := newTestApp(t, &stubDialogs{}, uiapp.Options{
		LectureEngine:  func() ai.Engine { return eng },
		LectureBackoff: 5 * time.Millisecond,
	})
	defer app.Close()

	// Create a dedicated course with a single leaf chapter so only 1 target runs deterministically.
	c := model.Course{
		ID:            "course_stream",
		Title:         "流式精讲测试课",
		DirName:       "course_stream",
		OutlineStatus: "ready",
	}
	if err := st.CreateCourse(ctx, c); err != nil {
		t.Fatalf("create course: %v", err)
	}
	sourcePath := filepath.Join(st.CourseMaterialsDir(c.DirName), "source.md")
	if err := os.WriteFile(sourcePath, []byte("# 第一章 自注意力\n自注意力计算查询与键的点积。\n"), 0o644); err != nil {
		t.Fatalf("write source.md: %v", err)
	}
	root := model.Node{ID: "rs_root", CourseID: c.ID, TrunkAncestorID: "rs_root", Kind: model.NodeKindRoot, OrderIndex: 0, Title: c.Title}
	leaf := model.Node{
		ID: "rs_leaf", CourseID: c.ID, ParentID: "rs_root", TrunkAncestorID: "rs_leaf",
		Kind: model.NodeKindChapter, OrderIndex: 1, Title: "第一章 自注意力",
		SourceStartLine: 1, SourceEndLine: 2, ContentMD: "初始原文片段",
	}
	for _, n := range []model.Node{root, leaf} {
		if err := st.CreateNode(ctx, n); err != nil {
			t.Fatalf("create node: %v", err)
		}
	}

	if courses, err := st.ListCourses(ctx); err == nil {
		app.Courses.Set(courses)
	}
	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()

	// Switch to the test course, select the leaf chapter, and enter study split view.
	app.SelectCourse(c.ID, leaf.ID)
	waitUntil(t, tt, "course switched to course_stream", func() bool {
		return app.ActiveCourseID.Peek() == c.ID && app.ActiveNodeID.Peek() == leaf.ID
	})
	app.ViewMode.Set(uiapp.ViewModeStudy)
	tt.Frame()

	// Trigger 「生成精讲」 from the study view button.
	if err := tt.Click("生成精讲"); err != nil {
		t.Fatalf("click 生成精讲 in study view: %v", err)
	}

	// Wait for attempt 1 partial chunk to appear in reader.
	<-attempt1ChunkSent
	waitUntil(t, tt, "attempt 1 partial preview rendered", func() bool {
		return tt.HasText("失败前的残片_SHOULD_RESET")
	})

	// Release attempt 1 to fail with 429 and trigger exponential backoff + stream_reset.
	close(releaseAttempt1Fail)

	// Wait for attempt 2 chunk 1: old failed fragment must be cleared, chunk 1 visible.
	<-attempt2Chunk1Sent
	waitUntil(t, tt, "attempt 2 chunk 1 rendered without failed fragment", func() bool {
		return tt.HasText("第一段增量精讲") && !tt.HasText("失败前的残片_SHOULD_RESET")
	})

	// Release chunk 2 and verify incremental refresh in reader.
	close(releaseAttempt2Chunk2)
	<-attempt2Chunk2Sent
	waitUntil(t, tt, "attempt 2 chunk 2 rendered incrementally", func() bool {
		return tt.HasText("第二段增量精讲")
	})

	// Finish stream and assert final lecture persisted cleanly in SQLite and UI.
	close(releaseFinish)
	waitUntil(t, tt, "lecture completed and saved", func() bool {
		p := app.LectureProgress.Peek()
		return !p.Running && p.Total == 1 && p.Completed == 1
	})

	saved, err := st.GetNode(ctx, leaf.ID)
	if err != nil {
		t.Fatalf("get saved node: %v", err)
	}
	if saved.GenStatus != model.GenStatusDone {
		t.Fatalf("expected gen_status=done, got %s", saved.GenStatus)
	}
	if strings.Contains(saved.ContentMD, "失败前的残片_SHOULD_RESET") {
		t.Fatalf("saved content must not contain failed attempt fragment: %q", saved.ContentMD)
	}
	if !strings.Contains(saved.ContentMD, "第一段增量精讲") || !strings.Contains(saved.ContentMD, "第二段增量精讲") {
		t.Fatalf("expected full final lecture saved, got %q", saved.ContentMD)
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked signal reads: %v", u)
	}
}

func TestCompletedLectureBannerHiddenUntilLiveCompletion(t *testing.T) {
	app, _, _ := newTestApp(t, &stubDialogs{}, uiapp.Options{})
	defer app.Close()
	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()

	// Historical completion loaded at startup (no live completion banner flag) must not pin the banner.
	done := curriculum.ProgressSnapshot{
		CourseID:   app.ActiveCourseID.Peek(),
		Total:      2,
		Completed:  2,
		Percent:    1.0,
		StatusText: "精讲已完成 2/2",
	}
	app.LectureProgress.Set(done)
	tt.Frame()
	if tt.HasText("精讲已完成 2/2") {
		t.Fatalf("completed progress banner should stay hidden when loaded from history, got texts=%q", tt.Texts())
	}

	// A live completion run flips the banner on.
	app.LectureBannerDone.Set(true)
	tt.Frame()
	if !tt.HasText("精讲已完成 2/2") {
		t.Fatalf("expected completed progress banner after live completion, got texts=%q", tt.Texts())
	}

	// Dismissing the banner hides it and clears the flag.
	if err := tt.Click("关闭"); err != nil {
		t.Fatalf("click 关闭 on completed banner: %v", err)
	}
	tt.Frame()
	if tt.HasText("精讲已完成 2/2") {
		t.Fatalf("expected banner hidden after dismiss, got texts=%q", tt.Texts())
	}
	if app.LectureBannerDone.Peek() {
		t.Fatal("expected LectureBannerDone to be cleared after dismiss")
	}
}

func TestGenerateAllLecturesButtonAndProgressStates(t *testing.T) {
	ctx := context.Background()

	firstStarted := make(chan struct{})
	releaseAll := make(chan struct{})
	var startOnce sync.Once

	eng := &gatedMockEngine{
		id: "mock:progress",
		streamFn: func(ctx context.Context, req ai.ChatRequest, onChunk func(ai.Chunk)) error {
			startOnce.Do(func() { close(firstStarted) })
			<-releaseAll
			onChunk(ai.Chunk{Delta: "# 精编完成：" + req.NodeID + "\n\n规范讲义正文。", EngineUsed: "mock:progress"})
			onChunk(ai.Chunk{Done: true, EngineUsed: "mock:progress"})
			return nil
		},
	}

	app, _, st := newTestApp(t, &stubDialogs{}, uiapp.Options{
		LectureEngine: func() ai.Engine { return eng },
	})
	defer app.Close()

	// Create a course with: 1 non-leaf chapter (skipped), 1 child section (target),
	// 1 leaf chapter without child sections (target), and 1 fallback node (skipped).
	c := model.Course{
		ID:            "course_prog",
		Title:         "进度状态测试课",
		DirName:       "course_prog",
		OutlineStatus: "ready",
	}
	if err := st.CreateCourse(ctx, c); err != nil {
		t.Fatalf("create course: %v", err)
	}
	sourceMD := strings.Join([]string{
		"# 第一章 含子节",
		"## 1.1 子节内容",
		"子节原始教材正文。",
		"# 第二章 叶章节",
		"叶章节无二级标题，直接包含完整教材正文。",
	}, "\n")
	if err := os.WriteFile(filepath.Join(st.CourseMaterialsDir(c.DirName), "source.md"), []byte(sourceMD), 0o644); err != nil {
		t.Fatalf("write source.md: %v", err)
	}

	nodes := []model.Node{
		{ID: "p_root", CourseID: c.ID, TrunkAncestorID: "p_root", Kind: model.NodeKindRoot, OrderIndex: 0, Title: c.Title},
		{ID: "p_ch1", CourseID: c.ID, ParentID: "p_root", TrunkAncestorID: "p_ch1", Kind: model.NodeKindChapter, OrderIndex: 1, Title: "第一章 含子节", SourceStartLine: 1, SourceEndLine: 3},
		{ID: "p_sec1", CourseID: c.ID, ParentID: "p_ch1", TrunkAncestorID: "p_sec1", Kind: model.NodeKindSection, OrderIndex: 2, Title: "1.1 子节内容", SourceStartLine: 2, SourceEndLine: 3},
		{ID: "p_ch2", CourseID: c.ID, ParentID: "p_root", TrunkAncestorID: "p_ch2", Kind: model.NodeKindChapter, OrderIndex: 3, Title: "第二章 叶章节", SourceStartLine: 4, SourceEndLine: 5},
		{ID: "p_fb", CourseID: c.ID, ParentID: "p_root", TrunkAncestorID: "p_fb", Kind: model.NodeKindSection, OrderIndex: 4, Title: "兜底跳过节点", IsFallbackNode: true},
	}
	for _, n := range nodes {
		if err := st.CreateNode(ctx, n); err != nil {
			t.Fatalf("create node %s: %v", n.ID, err)
		}
	}

	if courses, err := st.ListCourses(ctx); err == nil {
		app.Courses.Set(courses)
	}
	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()

	app.SelectCourse(c.ID, "p_root")
	waitUntil(t, tt, "switched to course_prog", func() bool {
		return app.ActiveCourseID.Peek() == c.ID && tt.HasText("进度状态测试课")
	})

	// Click the prominent 「生成精讲」 primary button in the Learning Tree header.
	if err := tt.Click("生成精讲"); err != nil {
		t.Fatalf("click 生成精讲 in tree view: %v", err)
	}

	// Verify in-progress state: Running=true, Total=2 (p_sec1 + leaf p_ch2), progress banner visible.
	<-firstStarted
	waitUntil(t, tt, "LectureProgress in-progress state", func() bool {
		p := app.LectureProgress.Peek()
		return p.Running && p.Total == 2 && p.Completed == 0 && tt.HasText("暂停")
	})

	// Release all generations and verify completed state.
	close(releaseAll)
	waitUntil(t, tt, "LectureProgress completed state", func() bool {
		p := app.LectureProgress.Peek()
		return !p.Running && p.Total == 2 && p.Completed == 2 && p.Percent == 1.0 && tt.HasText("精讲已完成 2/2")
	})

	// Verify both p_sec1 and leaf p_ch2 were generated, while non-leaf p_ch1 and fallback p_fb were skipped.
	for _, id := range []string{"p_sec1", "p_ch2"} {
		n, err := st.GetNode(ctx, id)
		if err != nil {
			t.Fatalf("get target %s: %v", id, err)
		}
		if n.GenStatus != model.GenStatusDone {
			t.Fatalf("expected target %s gen_status=done, got %s", id, n.GenStatus)
		}
	}
	for _, id := range []string{"p_ch1", "p_fb"} {
		n, err := st.GetNode(ctx, id)
		if err != nil {
			t.Fatalf("get skipped %s: %v", id, err)
		}
		if n.GenStatus == model.GenStatusDone {
			t.Fatalf("expected skipped node %s not to be generated, got %s", id, n.GenStatus)
		}
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked signal reads: %v", u)
	}
}
