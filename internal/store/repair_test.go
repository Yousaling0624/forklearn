package store

import (
	"context"
	"sort"
	"strings"
	"testing"

	"forklearn/internal/model"
)

func createRepairTestNode(t *testing.T, st *Store, n model.Node) {
	t.Helper()
	if n.ObjectivesJSON == "" {
		n.ObjectivesJSON = "[]"
	}
	if n.GenStatus == "" {
		n.GenStatus = model.GenStatusDone
	}
	if n.LearnStatus == "" {
		n.LearnStatus = model.LearnStatusTodo
	}
	if n.OriginType == "" {
		n.OriginType = "node"
	}
	if err := st.CreateNode(context.Background(), n); err != nil {
		t.Fatalf("create node %s (%s): %v", n.ID, n.Title, err)
	}
}

// seedBrokenCompilerPrinciplesOutline reproduces the legacy import shape for 编译原理:
// numbered section files 3.4/3.5 and 5.3/5.4/5.5 were turned into standalone top-level
// chapter nodes, and 第5章 kept its split-part suffix.
func seedBrokenCompilerPrinciplesOutline(t *testing.T, st *Store) string {
	t.Helper()
	ctx := context.Background()
	const courseID = "compile-principles"
	if err := st.CreateCourse(ctx, model.Course{
		ID:      courseID,
		Title:   "编译原理",
		DirName: courseID,
	}); err != nil {
		t.Fatalf("create course: %v", err)
	}

	createRepairTestNode(t, st, model.Node{
		ID: "root_compile", CourseID: courseID, TrunkAncestorID: "root_compile",
		Kind: model.NodeKindRoot, OrderIndex: 0, Title: "编译原理",
		ContentMD: "# 编译原理\n", LearnStatus: model.LearnStatusTodo,
	})

	// Healthy chapters and their sections.
	createRepairTestNode(t, st, model.Node{
		ID: "ch2", CourseID: courseID, ParentID: "root_compile", TrunkAncestorID: "ch2",
		Kind: model.NodeKindChapter, OrderIndex: 1, Title: "第2章 词法分析",
		ContentMD: "# 第2章 词法分析\n", LearnStatus: model.LearnStatusMastered,
	})
	createRepairTestNode(t, st, model.Node{
		ID: "ch3", CourseID: courseID, ParentID: "root_compile", TrunkAncestorID: "ch3",
		Kind: model.NodeKindChapter, OrderIndex: 2, Title: "第3章 语法分析",
		ContentMD: "# 第3章 语法分析\n", LearnStatus: model.LearnStatusLearning,
	})
	for i, title := range []string{"3.1 文法的概念", "3.2 语法分析器设计", "3.3 文法的等价变换"} {
		id := "s3" + string(rune('1'+i))
		createRepairTestNode(t, st, model.Node{
			ID: id, CourseID: courseID, ParentID: "ch3", TrunkAncestorID: id,
			Kind: model.NodeKindSection, OrderIndex: i + 1, Title: title,
			ContentMD: "## " + title + "\n\n截至3.3的正文。", LearnStatus: model.LearnStatusLearning,
		})
	}
	createRepairTestNode(t, st, model.Node{
		ID: "ch4", CourseID: courseID, ParentID: "root_compile", TrunkAncestorID: "ch4",
		Kind: model.NodeKindChapter, OrderIndex: 3, Title: "第4章 中间语言",
		ContentMD: "# 第4章 中间语言\n", LearnStatus: model.LearnStatusTodo,
	})
	createRepairTestNode(t, st, model.Node{
		ID: "ch5", CourseID: courseID, ParentID: "root_compile", TrunkAncestorID: "ch5",
		Kind: model.NodeKindChapter, OrderIndex: 4,
		Title:     "第5章 语义分析（1）：属性文法和语法制导翻译",
		ContentMD: "# 第5章 语义分析（1）：属性文法和语法制导翻译\n", LearnStatus: model.LearnStatusLearning,
	})
	for i, title := range []string{"5.1 属性文法", "5.2 基于属性文法的处理"} {
		id := "s5" + string(rune('1'+i))
		createRepairTestNode(t, st, model.Node{
			ID: id, CourseID: courseID, ParentID: "ch5", TrunkAncestorID: id,
			Kind: model.NodeKindSection, OrderIndex: i + 1, Title: title,
			ContentMD: "## " + title + "\n\n正文。", LearnStatus: model.LearnStatusLearning,
		})
	}

	// Misplaced top-level chapters: 3.4 with two child sections.
	createRepairTestNode(t, st, model.Node{
		ID: "m34", CourseID: courseID, ParentID: "root_compile", TrunkAncestorID: "m34",
		Kind: model.NodeKindChapter, OrderIndex: 5, Title: "3.4 自上而下分析方法",
		Summary: "递归下降与 LL(1)", ContentMD: "# 3.4 自上而下分析方法\n\n自上而下正文。",
		LearnStatus: model.LearnStatusMastered, SourceFile: "3.4 自上而下分析方法.md",
	})
	createRepairTestNode(t, st, model.Node{
		ID: "s341", CourseID: courseID, ParentID: "m34", TrunkAncestorID: "s341",
		Kind: model.NodeKindSection, OrderIndex: 1, Title: "3.4.1 LL(1) 分析法",
		ContentMD: "### 3.4.1 LL(1) 分析法\n\nFIRST/FOLLOW 集。", LearnStatus: model.LearnStatusMastered,
	})
	createRepairTestNode(t, st, model.Node{
		ID: "s342", CourseID: courseID, ParentID: "m34", TrunkAncestorID: "s342",
		Kind: model.NodeKindSection, OrderIndex: 2, Title: "3.4.2 递归下降分析",
		ContentMD: "### 3.4.2 递归下降分析\n\n递归下降实现。", LearnStatus: model.LearnStatusLearning,
	})
	// 3.5 with a child section.
	createRepairTestNode(t, st, model.Node{
		ID: "m35", CourseID: courseID, ParentID: "root_compile", TrunkAncestorID: "m35",
		Kind: model.NodeKindChapter, OrderIndex: 6, Title: "3.5 自下而上分析方法",
		ContentMD: "# 3.5 自下而上分析方法\n\n自下而上正文。", LearnStatus: model.LearnStatusTodo,
	})
	createRepairTestNode(t, st, model.Node{
		ID: "s351", CourseID: courseID, ParentID: "m35", TrunkAncestorID: "s351",
		Kind: model.NodeKindSection, OrderIndex: 1, Title: "3.5.1 LR 分析法",
		ContentMD: "### 3.5.1 LR 分析法\n\nLR 分析表。", LearnStatus: model.LearnStatusTodo,
	})

	// Misplaced 5.3 with a child section that was itself wrongly imported as a chapter.
	createRepairTestNode(t, st, model.Node{
		ID: "m53", CourseID: courseID, ParentID: "root_compile", TrunkAncestorID: "m53",
		Kind: model.NodeKindChapter, OrderIndex: 7, Title: "5.3 赋值语句的翻译",
		ContentMD: "# 5.3 赋值语句的翻译\n\n赋值翻译正文。", LearnStatus: model.LearnStatusLearning,
	})
	createRepairTestNode(t, st, model.Node{
		ID: "s531", CourseID: courseID, ParentID: "m53", TrunkAncestorID: "s531",
		Kind: model.NodeKindChapter, OrderIndex: 1, Title: "5.3.1 简单赋值语句",
		ContentMD: "### 5.3.1 简单赋值语句\n\n三地址码生成。", LearnStatus: model.LearnStatusTodo,
	})
	createRepairTestNode(t, st, model.Node{
		ID: "m54", CourseID: courseID, ParentID: "root_compile", TrunkAncestorID: "m54",
		Kind: model.NodeKindChapter, OrderIndex: 8, Title: "5.4 布尔表达式的翻译",
		ContentMD: "# 5.4 布尔表达式的翻译\n\n短路代码。", LearnStatus: model.LearnStatusTodo,
	})
	createRepairTestNode(t, st, model.Node{
		ID: "m55", CourseID: courseID, ParentID: "root_compile", TrunkAncestorID: "m55",
		Kind: model.NodeKindChapter, OrderIndex: 9, Title: "5.5 控制语句的翻译",
		ContentMD: "# 5.5 控制语句的翻译\n\n控制流翻译。", LearnStatus: model.LearnStatusTodo,
	})

	// A misplaced numbered chapter with no existing 第7章 parent: repair must synthesize it.
	createRepairTestNode(t, st, model.Node{
		ID: "m71", CourseID: courseID, ParentID: "root_compile", TrunkAncestorID: "m71",
		Kind: model.NodeKindChapter, OrderIndex: 10, Title: "7.1 目标代码生成概述",
		ContentMD: "# 7.1 目标代码生成概述\n\n目标代码正文。", LearnStatus: model.LearnStatusTodo,
	})

	// User data attached to misplaced nodes: fork + message, quick ask, exercise.
	fork, err := st.CreateForkNode(ctx, CreateForkParams{
		ID: "fork_m34", CourseID: courseID, ParentID: "m34",
		Title: "追问：为什么需要消除左递归", OriginType: "lesson_quote",
		QuoteText: "自上而下分析", QuoteAnchorJSON: `{"paragraph":1}`,
	})
	if err != nil {
		t.Fatalf("create fork on m34: %v", err)
	}
	if fork.TrunkAncestorID != "m34" {
		t.Fatalf("fork trunk ancestor = %q, want m34", fork.TrunkAncestorID)
	}
	nestedFork, err := st.CreateForkNode(ctx, CreateForkParams{
		ID: "fork_m34_nested", CourseID: courseID, ParentID: fork.ID,
		Title: "追问：左公因子提取", OriginType: "message_quote",
	})
	if err != nil {
		t.Fatalf("create nested fork on m34 fork: %v", err)
	}
	if nestedFork.TrunkAncestorID != "m34" {
		t.Fatalf("nested fork trunk ancestor = %q, want m34", nestedFork.TrunkAncestorID)
	}
	if err := st.CreateMessage(ctx, model.Message{
		ID: "msg_fork_m34", NodeID: fork.ID, Role: "assistant", ContentMD: "因为要保证递归下降不回溯。",
	}); err != nil {
		t.Fatalf("create message on fork: %v", err)
	}
	if _, err := st.CreateQuickAsk(ctx, model.QuickAsk{
		ID: "qa_m34", CourseID: courseID, NodeID: "m34", TargetType: "lesson",
		QuoteText: "自上而下正文。", Question: "LL(1) 的判定条件是什么？", AnswerMD: "无左递归且无公共左因子。",
	}); err != nil {
		t.Fatalf("create quick ask on m34: %v", err)
	}
	if _, err := st.CreateQuickAsk(ctx, model.QuickAsk{
		ID: "qa_s341", CourseID: courseID, NodeID: "s341", TargetType: "lesson",
		QuoteText: "FIRST/FOLLOW 集。", Question: "FOLLOW 集如何构造？", AnswerMD: "沿产生式传播。",
	}); err != nil {
		t.Fatalf("create quick ask on s341: %v", err)
	}
	if _, err := st.CreateExercise(ctx, model.Exercise{
		ID: "ex_m34", CourseID: courseID, NodeID: "m34", Origin: "manual", QType: "derivation",
		Difficulty: "medium", StemMD: "为算术表达式文法构造 LL(1) 分析表。",
		UserAnswer: "已作答", AIFeedbackMD: "思路正确", Status: "correct",
	}); err != nil {
		t.Fatalf("create exercise on m34: %v", err)
	}
	// A fork attached to the child section must keep its own trunk after flattening.
	if _, err := st.CreateForkNode(ctx, CreateForkParams{
		ID: "fork_s341", CourseID: courseID, ParentID: "s341",
		Title: "追问：FOLLOW 集构造", OriginType: "node",
	}); err != nil {
		t.Fatalf("create fork on s341: %v", err)
	}
	if err := st.CreateMessage(ctx, model.Message{
		ID: "msg_fork_s341", NodeID: "fork_s341", Role: "user", ContentMD: "继续解释 FOLLOW。",
	}); err != nil {
		t.Fatalf("create message on s341 fork: %v", err)
	}

	return courseID
}

func TestRepairMisplacedSectionChaptersPreservesUserData(t *testing.T) {
	ctx := context.Background()
	st, err := Open(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	courseID := seedBrokenCompilerPrinciplesOutline(t, st)

	modified, err := st.RepairMisplacedSectionChapters(ctx)
	if err != nil {
		t.Fatalf("repair: %v", err)
	}
	if modified == 0 {
		t.Fatal("expected repair to modify existing nodes")
	}

	nodes, err := st.ListNodes(ctx, courseID)
	if err != nil {
		t.Fatalf("list nodes: %v", err)
	}
	byID := make(map[string]model.Node, len(nodes))
	for _, n := range nodes {
		byID[n.ID] = n
	}

	// Top-level chapters should now be 2, 3, 4, normalized 5, and synthesized 7.
	var topChapters []model.Node
	for _, n := range nodes {
		if n.Kind == model.NodeKindChapter && (n.ParentID == "" || n.ParentID == "root_compile") {
			topChapters = append(topChapters, n)
		}
	}
	sort.Slice(topChapters, func(i, j int) bool { return topChapters[i].OrderIndex < topChapters[j].OrderIndex })
	var chapterTitles []string
	for _, n := range topChapters {
		chapterTitles = append(chapterTitles, n.Title)
	}
	wantChapters := []string{"第2章 词法分析", "第3章 语法分析", "第4章 中间语言", "第5章 语义分析", "第7章"}
	if len(chapterTitles) != len(wantChapters) {
		t.Fatalf("top chapters = %v, want %v", chapterTitles, wantChapters)
	}
	for i := range wantChapters {
		if chapterTitles[i] != wantChapters[i] {
			t.Fatalf("top chapters = %v, want %v", chapterTitles, wantChapters)
		}
	}
	if byID["ch5"].Title != "第5章 语义分析" {
		t.Fatalf("ch5 title = %q, want normalized 第5章 语义分析", byID["ch5"].Title)
	}

	// Every misplaced node keeps its ID, content, status, and becomes a section under its chapter.
	type placement struct {
		id       string
		parentID string
		chapter  string
	}
	placements := []placement{
		{"m34", "ch3", "第3章 语法分析"},
		{"m35", "ch3", "第3章 语法分析"},
		{"s341", "ch3", "第3章 语法分析"},
		{"s342", "ch3", "第3章 语法分析"},
		{"s351", "ch3", "第3章 语法分析"},
		{"m53", "ch5", "第5章 语义分析"},
		{"s531", "ch5", "第5章 语义分析"},
		{"m54", "ch5", "第5章 语义分析"},
		{"m55", "ch5", "第5章 语义分析"},
	}
	for _, p := range placements {
		n, ok := byID[p.id]
		if !ok {
			t.Fatalf("node %s missing after repair", p.id)
		}
		if n.Kind != model.NodeKindSection {
			t.Errorf("node %s kind = %q, want section", p.id, n.Kind)
		}
		if n.ParentID != p.parentID {
			t.Errorf("node %s parent = %q, want %s", p.id, n.ParentID, p.parentID)
		}
		if n.TrunkAncestorID != n.ID {
			t.Errorf("node %s trunk_ancestor_id = %q, want self %s", p.id, n.TrunkAncestorID, n.ID)
		}
		if byID[p.parentID].Title != p.chapter {
			t.Errorf("parent %s title = %q, want %s", p.parentID, byID[p.parentID].Title, p.chapter)
		}
	}

	// Missing parent chapter 第7章 was created and owns 7.1.
	var ch7ID string
	for _, n := range topChapters {
		if n.Title == "第7章" {
			ch7ID = n.ID
		}
	}
	if ch7ID == "" {
		t.Fatal("expected synthesized 第7章 chapter")
	}
	if byID["m71"].ParentID != ch7ID || byID["m71"].Kind != model.NodeKindSection {
		t.Errorf("m71 placement = (kind=%q parent=%q), want section under %s", byID["m71"].Kind, byID["m71"].ParentID, ch7ID)
	}

	// Content and learning progress preserved on misplaced chapters and flattened children.
	checks := []struct {
		id          string
		content     string
		learnStatus model.LearnStatus
	}{
		{"m34", "自上而下正文。", model.LearnStatusMastered},
		{"s341", "FIRST/FOLLOW 集。", model.LearnStatusMastered},
		{"s342", "递归下降实现。", model.LearnStatusLearning},
		{"m35", "自下而上正文。", model.LearnStatusTodo},
		{"s351", "LR 分析表。", model.LearnStatusTodo},
		{"m53", "赋值翻译正文。", model.LearnStatusLearning},
		{"s531", "三地址码生成。", model.LearnStatusTodo},
		{"m54", "短路代码。", model.LearnStatusTodo},
		{"m55", "控制流翻译。", model.LearnStatusTodo},
		{"m71", "目标代码正文。", model.LearnStatusTodo},
	}
	for _, c := range checks {
		n := byID[c.id]
		if n.ContentMD == "" || !strings.Contains(n.ContentMD, c.content) {
			t.Errorf("node %s content_md = %q, want it to contain %q", c.id, n.ContentMD, c.content)
		}
		if n.LearnStatus != c.learnStatus {
			t.Errorf("node %s learn_status = %q, want %q", c.id, n.LearnStatus, c.learnStatus)
		}
	}
	if byID["m34"].Summary != "递归下降与 LL(1)" {
		t.Errorf("m34 summary = %q, want preserved", byID["m34"].Summary)
	}
	if byID["m34"].SourceFile != "3.4 自上而下分析方法.md" {
		t.Errorf("m34 source_file = %q, want preserved", byID["m34"].SourceFile)
	}

	// Direct section order under chapter 3 is numeric (3.1, 3.2, 3.3, 3.4, 3.4.1, 3.4.2, 3.5, 3.5.1).
	var ch3Sections []model.Node
	for _, n := range nodes {
		if n.Kind == model.NodeKindSection && n.ParentID == "ch3" {
			ch3Sections = append(ch3Sections, n)
		}
	}
	sort.Slice(ch3Sections, func(i, j int) bool { return ch3Sections[i].OrderIndex < ch3Sections[j].OrderIndex })
	wantCh3Order := []string{"3.1", "3.2", "3.3", "3.4", "3.4.1", "3.4.2", "3.5", "3.5.1"}
	if len(ch3Sections) != len(wantCh3Order) {
		t.Fatalf("chapter 3 sections = %d, want %d", len(ch3Sections), len(wantCh3Order))
	}
	for i, want := range wantCh3Order {
		if !strings.HasPrefix(byID[ch3Sections[i].ID].Title, want+" ") {
			t.Errorf("chapter 3 section order[%d] = %q, want prefix %q", i, ch3Sections[i].Title, want)
		}
		if i > 0 && ch3Sections[i].OrderIndex <= ch3Sections[i-1].OrderIndex {
			t.Errorf("chapter 3 section orders not strictly increasing: %d then %d", ch3Sections[i-1].OrderIndex, ch3Sections[i].OrderIndex)
		}
	}

	// Chapter 5 sections ordered 5.1, 5.2, 5.3, 5.3.1, 5.4, 5.5.
	var ch5Sections []model.Node
	for _, n := range nodes {
		if n.Kind == model.NodeKindSection && n.ParentID == "ch5" {
			ch5Sections = append(ch5Sections, n)
		}
	}
	sort.Slice(ch5Sections, func(i, j int) bool { return ch5Sections[i].OrderIndex < ch5Sections[j].OrderIndex })
	wantCh5Order := []string{"5.1", "5.2", "5.3", "5.3.1", "5.4", "5.5"}
	if len(ch5Sections) != len(wantCh5Order) {
		t.Fatalf("chapter 5 sections = %d, want %d", len(ch5Sections), len(wantCh5Order))
	}
	for i, want := range wantCh5Order {
		if !strings.HasPrefix(ch5Sections[i].Title, want+" ") {
			t.Errorf("chapter 5 section order[%d] = %q, want prefix %q", i, ch5Sections[i].Title, want)
		}
	}

	// Fork tree and messages preserved.
	mainFork, err := st.GetNode(ctx, "fork_m34")
	if err != nil {
		t.Fatalf("get fork_m34: %v", err)
	}
	if mainFork.ParentID != "m34" || mainFork.Kind != model.NodeKindFork || mainFork.TrunkAncestorID != "m34" {
		t.Errorf("fork_m34 = (parent=%q kind=%q trunk=%q), want parent m34 trunk m34", mainFork.ParentID, mainFork.Kind, mainFork.TrunkAncestorID)
	}
	nestedFork, err := st.GetNode(ctx, "fork_m34_nested")
	if err != nil {
		t.Fatalf("get nested fork: %v", err)
	}
	if nestedFork.ParentID != "fork_m34" || nestedFork.TrunkAncestorID != "m34" {
		t.Errorf("nested fork = (parent=%q trunk=%q), want parent fork_m34 trunk m34", nestedFork.ParentID, nestedFork.TrunkAncestorID)
	}
	msgs, err := st.ListMessages(ctx, "fork_m34")
	if err != nil {
		t.Fatalf("list messages: %v", err)
	}
	if len(msgs) != 1 || msgs[0].ID != "msg_fork_m34" || msgs[0].ContentMD != "因为要保证递归下降不回溯。" {
		t.Errorf("messages on fork_m34 = %+v, want preserved", msgs)
	}
	childFork, err := st.GetNode(ctx, "fork_s341")
	if err != nil {
		t.Fatalf("get fork_s341: %v", err)
	}
	if childFork.ParentID != "s341" || childFork.TrunkAncestorID != "s341" {
		t.Errorf("fork_s341 = (parent=%q trunk=%q), want parent/trunk s341", childFork.ParentID, childFork.TrunkAncestorID)
	}
	childMsgs, err := st.ListMessages(ctx, "fork_s341")
	if err != nil || len(childMsgs) != 1 || childMsgs[0].ID != "msg_fork_s341" {
		t.Errorf("messages on fork_s341 = %+v (err=%v), want preserved", childMsgs, err)
	}

	// Quick asks preserved on both the repaired section and its flattened child.
	asksM34, err := st.ListQuickAsks(ctx, "m34")
	if err != nil {
		t.Fatalf("list quick asks m34: %v", err)
	}
	if len(asksM34) != 1 || asksM34[0].ID != "qa_m34" || asksM34[0].Question != "LL(1) 的判定条件是什么？" {
		t.Errorf("quick asks on m34 = %+v, want preserved", asksM34)
	}
	asksS341, err := st.ListQuickAsks(ctx, "s341")
	if err != nil {
		t.Fatalf("list quick asks s341: %v", err)
	}
	if len(asksS341) != 1 || asksS341[0].ID != "qa_s341" {
		t.Errorf("quick asks on s341 = %+v, want preserved", asksS341)
	}

	// Exercises preserved (answer/feedback/status intact).
	exercises, err := st.ListExercises(ctx, courseID, "m34")
	if err != nil {
		t.Fatalf("list exercises m34: %v", err)
	}
	if len(exercises) != 1 || exercises[0].ID != "ex_m34" || exercises[0].Status != "correct" ||
		exercises[0].UserAnswer != "已作答" || exercises[0].AIFeedbackMD != "思路正确" {
		t.Errorf("exercises on m34 = %+v, want preserved", exercises)
	}

	// Idempotent: a second pass must be a no-op.
	beforeSecond, err := st.ListNodes(ctx, courseID)
	if err != nil {
		t.Fatalf("list nodes before second repair: %v", err)
	}
	secondModified, err := st.RepairMisplacedSectionChapters(ctx)
	if err != nil {
		t.Fatalf("second repair: %v", err)
	}
	if secondModified != 0 {
		t.Errorf("second repair modified %d nodes, want 0", secondModified)
	}
	afterSecond, err := st.ListNodes(ctx, courseID)
	if err != nil {
		t.Fatalf("list nodes after second repair: %v", err)
	}
	if len(beforeSecond) != len(afterSecond) {
		t.Fatalf("node count changed on idempotent pass: %d -> %d", len(beforeSecond), len(afterSecond))
	}
	beforeByID := make(map[string]model.Node, len(beforeSecond))
	for _, n := range beforeSecond {
		beforeByID[n.ID] = n
	}
	for _, after := range afterSecond {
		before, ok := beforeByID[after.ID]
		if !ok {
			t.Fatalf("second pass created unexpected node %s", after.ID)
		}
		if after.Kind != before.Kind || after.ParentID != before.ParentID ||
			after.TrunkAncestorID != before.TrunkAncestorID || after.OrderIndex != before.OrderIndex ||
			after.Title != before.Title || after.ContentMD != before.ContentMD ||
			after.LearnStatus != before.LearnStatus {
			t.Errorf("second pass changed node %s: before=%+v after=%+v", after.ID, before, after)
		}
	}
}

func TestOpenAutoRepairsMisplacedSectionChapters(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()

	st, err := Open(ctx, dataDir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	courseID := seedBrokenCompilerPrinciplesOutline(t, st)
	if err := st.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}

	reopened, err := Open(ctx, dataDir)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	defer reopened.Close()

	nodes, err := reopened.ListNodes(ctx, courseID)
	if err != nil {
		t.Fatalf("list nodes after reopen: %v", err)
	}
	for _, n := range nodes {
		if n.Kind == model.NodeKindChapter && (n.ParentID == "" || n.ParentID == "root_compile") {
			if n.Title == "3.4 自上而下分析方法" || n.Title == "3.5 自下而上分析方法" ||
				n.Title == "5.3 赋值语句的翻译" || n.Title == "5.4 布尔表达式的翻译" ||
				n.Title == "5.5 控制语句的翻译" || n.Title == "7.1 目标代码生成概述" {
				t.Errorf("misplaced chapter %q survived store.Open auto-repair", n.Title)
			}
		}
	}
	byID := make(map[string]model.Node, len(nodes))
	for _, n := range nodes {
		byID[n.ID] = n
	}
	if byID["ch5"].Title != "第5章 语义分析" {
		t.Errorf("ch5 title on reopen = %q, want 第5章 语义分析", byID["ch5"].Title)
	}
	if got := byID["m34"]; got.Kind != model.NodeKindSection || got.ParentID != "ch3" || got.LearnStatus != model.LearnStatusMastered {
		t.Errorf("m34 after reopen = (kind=%q parent=%q learn=%q), want section under ch3 mastered", got.Kind, got.ParentID, got.LearnStatus)
	}
	exercises, err := reopened.ListExercises(ctx, courseID, "m34")
	if err != nil || len(exercises) != 1 || exercises[0].ID != "ex_m34" {
		t.Errorf("exercises after reopen = %+v (err=%v), want ex_m34 preserved", exercises, err)
	}

	modified, err := reopened.RepairMisplacedSectionChapters(ctx)
	if err != nil {
		t.Fatalf("repair after auto-repair: %v", err)
	}
	if modified != 0 {
		t.Errorf("repair after auto-repair modified %d nodes, want 0", modified)
	}
}
