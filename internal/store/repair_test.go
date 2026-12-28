package store

import (
	"context"
	"sort"
	"strings"
	"testing"

	"forklearn/internal/model"
	"forklearn/internal/outline"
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

func repairNodesByID(nodes []model.Node) map[string]model.Node {
	byID := make(map[string]model.Node, len(nodes))
	for _, n := range nodes {
		byID[n.ID] = n
	}
	return byID
}

func assertNoSubsectionSectionNodes(t *testing.T, nodes []model.Node) {
	t.Helper()
	for _, n := range nodes {
		if n.Kind != model.NodeKindSection && n.Kind != model.NodeKindChapter {
			continue
		}
		if info, ok := outline.ParseSectionNumber(strings.TrimSpace(n.Title)); ok && info.Depth > 2 {
			t.Errorf("subsection node %s (%s) still exists as %s", n.ID, n.Title, n.Kind)
		}
	}
}

func assertHeadingOnce(t *testing.T, nodeID, content, heading string) {
	t.Helper()
	if count := strings.Count(content, heading); count != 1 {
		t.Errorf("node %s content_md count(%q) = %d, want 1\ncontent:\n%s", nodeID, heading, count, content)
	}
}

func assertBodyOnce(t *testing.T, nodeID, content, body string) {
	t.Helper()
	if count := strings.Count(content, body); count != 1 {
		t.Errorf("node %s content_md count(%q) = %d, want 1\ncontent:\n%s", nodeID, body, count, content)
	}
}

// seedBrokenCompilerPrinciplesOutline reproduces legacy Case A: numbered section files
// 3.4/3.5 and 5.3/5.4/5.5 became standalone top-level chapter nodes with N.M.K child sections
// (some of those children were themselves imported as chapters), and 第5章 kept its split title.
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

	// Healthy chapters and sections.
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

	// Misplaced top-level chapter 3.4 with child sections 3.4.1/3.4.2.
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

	// Misplaced 3.5 with child sections 3.5.1 - 3.5.6.
	createRepairTestNode(t, st, model.Node{
		ID: "m35", CourseID: courseID, ParentID: "root_compile", TrunkAncestorID: "m35",
		Kind: model.NodeKindChapter, OrderIndex: 6, Title: "3.5 自下而上分析方法",
		ContentMD: "# 3.5 自下而上分析方法\n\n自下而上正文。", LearnStatus: model.LearnStatusTodo,
	})
	children35 := []struct {
		id, title, body string
		status          model.LearnStatus
	}{
		{"s351", "3.5.1 LR 分析法", "LR 项目集规范族。", model.LearnStatusLearning},
		{"s352", "3.5.2 SLR(1) 分析", "SLR 分析表。", model.LearnStatusTodo},
		{"s353", "3.5.3 LALR(1) 分析", "LALR 合并同心集。", model.LearnStatusTodo},
		{"s354", "3.5.4 LR(1) 分析", "LR(1) 项目集。", model.LearnStatusTodo},
		{"s355", "3.5.5 二义性文法的处理", "二义性冲突。", model.LearnStatusTodo},
		{"s356", "3.5.6 自下而上分析的错误处理", "错误恢复。", model.LearnStatusMastered},
	}
	for i, child := range children35 {
		createRepairTestNode(t, st, model.Node{
			ID: child.id, CourseID: courseID, ParentID: "m35", TrunkAncestorID: child.id,
			Kind: model.NodeKindSection, OrderIndex: i + 1, Title: child.title,
			ContentMD: "### " + child.title + "\n\n" + child.body, LearnStatus: child.status,
		})
	}

	// Misplaced 5.3 with child sections; 5.3.1 was itself wrongly imported as a chapter.
	createRepairTestNode(t, st, model.Node{
		ID: "m53", CourseID: courseID, ParentID: "root_compile", TrunkAncestorID: "m53",
		Kind: model.NodeKindChapter, OrderIndex: 7, Title: "5.3 赋值语句的翻译",
		ContentMD: "# 5.3 赋值语句的翻译\n\n赋值翻译正文。", LearnStatus: model.LearnStatusLearning,
	})
	children53 := []struct {
		id, title, body string
		kind            model.NodeKind
		status          model.LearnStatus
	}{
		{"s531", "5.3.1 简单赋值语句", "三地址码生成。", model.NodeKindChapter, model.LearnStatusTodo},
		{"s532", "5.3.2 含数组引用的赋值语句", "数组引用翻译。", model.NodeKindSection, model.LearnStatusLearning},
		{"s533", "5.3.3 赋值语句的翻译（续）", "续正文。", model.NodeKindSection, model.LearnStatusTodo},
	}
	for i, child := range children53 {
		createRepairTestNode(t, st, model.Node{
			ID: child.id, CourseID: courseID, ParentID: "m53", TrunkAncestorID: child.id,
			Kind: child.kind, OrderIndex: i + 1, Title: child.title,
			ContentMD: "### " + child.title + "\n\n" + child.body, LearnStatus: child.status,
		})
	}

	// Misplaced 5.4 with child sections 5.4.1/5.4.2.
	createRepairTestNode(t, st, model.Node{
		ID: "m54", CourseID: courseID, ParentID: "root_compile", TrunkAncestorID: "m54",
		Kind: model.NodeKindChapter, OrderIndex: 8, Title: "5.4 布尔表达式的翻译",
		ContentMD: "# 5.4 布尔表达式的翻译\n\n短路代码。", LearnStatus: model.LearnStatusTodo,
	})
	children54 := []struct{ id, title, body string }{
		{"s541", "5.4.1 布尔表达式的翻译方法", "布尔翻译方法。"},
		{"s542", "5.4.2 短路代码的翻译", "短路跳转。"},
	}
	for i, child := range children54 {
		createRepairTestNode(t, st, model.Node{
			ID: child.id, CourseID: courseID, ParentID: "m54", TrunkAncestorID: child.id,
			Kind: model.NodeKindSection, OrderIndex: i + 1, Title: child.title,
			ContentMD: "### " + child.title + "\n\n" + child.body, LearnStatus: model.LearnStatusTodo,
		})
	}

	// Misplaced 5.5 with child sections 5.5.1 - 5.5.4.
	createRepairTestNode(t, st, model.Node{
		ID: "m55", CourseID: courseID, ParentID: "root_compile", TrunkAncestorID: "m55",
		Kind: model.NodeKindChapter, OrderIndex: 9, Title: "5.5 控制语句的翻译",
		ContentMD: "# 5.5 控制语句的翻译\n\n控制流翻译。", LearnStatus: model.LearnStatusTodo,
	})
	children55 := []struct{ id, title, body string }{
		{"s551", "5.5.1 条件语句的翻译", "条件跳转。"},
		{"s552", "5.5.2 循环语句的翻译", "循环控制。"},
		{"s553", "5.5.3 跳转语句的翻译", "跳转地址。"},
		{"s554", "5.5.4 过程调用的翻译", "调用约定。"},
	}
	for i, child := range children55 {
		createRepairTestNode(t, st, model.Node{
			ID: child.id, CourseID: courseID, ParentID: "m55", TrunkAncestorID: child.id,
			Kind: model.NodeKindSection, OrderIndex: i + 1, Title: child.title,
			ContentMD: "### " + child.title + "\n\n" + child.body, LearnStatus: model.LearnStatusTodo,
		})
	}

	// A misplaced numbered chapter with no existing 第7章 parent: repair must synthesize it.
	createRepairTestNode(t, st, model.Node{
		ID: "m71", CourseID: courseID, ParentID: "root_compile", TrunkAncestorID: "m71",
		Kind: model.NodeKindChapter, OrderIndex: 10, Title: "7.1 目标代码生成概述",
		ContentMD: "# 7.1 目标代码生成概述\n\n目标代码正文。", LearnStatus: model.LearnStatusTodo,
	})

	// User data attached to misplaced nodes: forks, messages, quick asks, exercises.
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
		ID: "qa_m34", CourseID: courseID, NodeID: "m34", TargetType: "lesson", TargetID: "m34",
		QuoteText: "自上而下正文。", Question: "LL(1) 的判定条件是什么？", AnswerMD: "无左递归且无公共左因子。",
	}); err != nil {
		t.Fatalf("create quick ask on m34: %v", err)
	}
	if _, err := st.CreateQuickAsk(ctx, model.QuickAsk{
		ID: "qa_s341", CourseID: courseID, NodeID: "s341", TargetType: "lesson", TargetID: "s341",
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
	if _, err := st.CreateExercise(ctx, model.Exercise{
		ID: "ex_s341", CourseID: courseID, NodeID: "s341", Origin: "manual", QType: "short_answer",
		Difficulty: "easy", StemMD: "简述 FIRST 集的作用。", UserAnswer: "预测候选式", Status: "correct",
	}); err != nil {
		t.Fatalf("create exercise on s341: %v", err)
	}
	if err := st.CreateMessage(ctx, model.Message{
		ID: "msg_s341", NodeID: "s341", Role: "assistant", ContentMD: "folded section message",
	}); err != nil {
		t.Fatalf("create direct message on s341: %v", err)
	}
	// Forks and nested fork attached to the child section must migrate to its parent N.M section.
	childFork, err := st.CreateForkNode(ctx, CreateForkParams{
		ID: "fork_s341", CourseID: courseID, ParentID: "s341",
		Title: "追问：FOLLOW 集构造", OriginType: "node",
	})
	if err != nil {
		t.Fatalf("create fork on s341: %v", err)
	}
	if childFork.TrunkAncestorID != "s341" {
		t.Fatalf("fork_s341 trunk ancestor = %q, want s341 before repair", childFork.TrunkAncestorID)
	}
	nestedChildFork, err := st.CreateForkNode(ctx, CreateForkParams{
		ID: "fork_s341_nested", CourseID: courseID, ParentID: "fork_s341",
		Title: "追问：FOLLOW 传播细节", OriginType: "message_quote",
	})
	if err != nil {
		t.Fatalf("create nested fork under fork_s341: %v", err)
	}
	if nestedChildFork.TrunkAncestorID != "s341" {
		t.Fatalf("fork_s341_nested trunk ancestor = %q, want s341 before repair", nestedChildFork.TrunkAncestorID)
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
	byID := repairNodesByID(nodes)
	assertNoSubsectionSectionNodes(t, nodes)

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

	// Every misplaced N.M node survives as a section under its chapter; the N.M.K children are folded.
	type placement struct {
		id       string
		parentID string
		chapter  string
	}
	placements := []placement{
		{"m34", "ch3", "第3章 语法分析"},
		{"m35", "ch3", "第3章 语法分析"},
		{"m53", "ch5", "第5章 语义分析"},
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

	foldedIDs := []string{
		"s341", "s342", "s351", "s352", "s353", "s354", "s355", "s356",
		"s531", "s532", "s533", "s541", "s542", "s551", "s552", "s553", "s554",
	}
	for _, id := range foldedIDs {
		if _, exists := byID[id]; exists {
			t.Errorf("folded subsection node %s still exists", id)
		}
		if _, err := st.GetNode(ctx, id); err == nil {
			t.Errorf("folded subsection row %s still readable", id)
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

	// Folded content lives under "### <title>" inside each parent N.M section, exactly once.
	parentFoldChecks := []struct {
		parentID string
		items    []struct{ heading, body string }
	}{
		{"m34", []struct{ heading, body string }{
			{"### 3.4.1 LL(1) 分析法", "FIRST/FOLLOW 集。"},
			{"### 3.4.2 递归下降分析", "递归下降实现。"},
		}},
		{"m35", []struct{ heading, body string }{
			{"### 3.5.1 LR 分析法", "LR 项目集规范族。"},
			{"### 3.5.2 SLR(1) 分析", "SLR 分析表。"},
			{"### 3.5.3 LALR(1) 分析", "LALR 合并同心集。"},
			{"### 3.5.4 LR(1) 分析", "LR(1) 项目集。"},
			{"### 3.5.5 二义性文法的处理", "二义性冲突。"},
			{"### 3.5.6 自下而上分析的错误处理", "错误恢复。"},
		}},
		{"m53", []struct{ heading, body string }{
			{"### 5.3.1 简单赋值语句", "三地址码生成。"},
			{"### 5.3.2 含数组引用的赋值语句", "数组引用翻译。"},
			{"### 5.3.3 赋值语句的翻译（续）", "续正文。"},
		}},
		{"m54", []struct{ heading, body string }{
			{"### 5.4.1 布尔表达式的翻译方法", "布尔翻译方法。"},
			{"### 5.4.2 短路代码的翻译", "短路跳转。"},
		}},
		{"m55", []struct{ heading, body string }{
			{"### 5.5.1 条件语句的翻译", "条件跳转。"},
			{"### 5.5.2 循环语句的翻译", "循环控制。"},
			{"### 5.5.3 跳转语句的翻译", "跳转地址。"},
			{"### 5.5.4 过程调用的翻译", "调用约定。"},
		}},
	}
	for _, check := range parentFoldChecks {
		parent := byID[check.parentID]
		for _, item := range check.items {
			assertHeadingOnce(t, check.parentID, parent.ContentMD, item.heading)
			assertBodyOnce(t, check.parentID, parent.ContentMD, item.body)
		}
	}

	// Parent content and best learning status are preserved.
	checks := []struct {
		id          string
		content     string
		learnStatus model.LearnStatus
	}{
		{"m34", "自上而下正文。", model.LearnStatusMastered},
		{"m35", "自下而上正文。", model.LearnStatusMastered},
		{"m53", "赋值翻译正文。", model.LearnStatusLearning},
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

	// Direct section order under chapter 3 is strictly 3.1, 3.2, 3.3, 3.4, 3.5.
	ch3Sections := directSectionsSorted(t, nodes, "ch3")
	wantCh3Order := []string{"3.1", "3.2", "3.3", "3.4", "3.5"}
	assertSectionOrder(t, "chapter 3", ch3Sections, wantCh3Order)

	ch5Sections := directSectionsSorted(t, nodes, "ch5")
	wantCh5Order := []string{"5.1", "5.2", "5.3", "5.4", "5.5"}
	assertSectionOrder(t, "chapter 5", ch5Sections, wantCh5Order)

	// Fork tree and messages preserved, with folded-section references migrated to m34.
	mainFork, err := st.GetNode(ctx, "fork_m34")
	if err != nil {
		t.Fatalf("get fork_m34: %v", err)
	}
	if mainFork.ParentID != "m34" || mainFork.Kind != model.NodeKindFork || mainFork.TrunkAncestorID != "m34" {
		t.Errorf("fork_m34 = (parent=%q kind=%q trunk=%q), want parent m34 trunk m34", mainFork.ParentID, mainFork.Kind, mainFork.TrunkAncestorID)
	}
	nestedForkNode, err := st.GetNode(ctx, "fork_m34_nested")
	if err != nil {
		t.Fatalf("get nested fork: %v", err)
	}
	if nestedForkNode.ParentID != "fork_m34" || nestedForkNode.TrunkAncestorID != "m34" {
		t.Errorf("nested fork = (parent=%q trunk=%q), want parent fork_m34 trunk m34", nestedForkNode.ParentID, nestedForkNode.TrunkAncestorID)
	}
	msgs, err := st.ListMessages(ctx, "fork_m34")
	if err != nil {
		t.Fatalf("list messages: %v", err)
	}
	if len(msgs) != 1 || msgs[0].ID != "msg_fork_m34" || msgs[0].ContentMD != "因为要保证递归下降不回溯。" {
		t.Errorf("messages on fork_m34 = %+v, want preserved", msgs)
	}
	childForkNode, err := st.GetNode(ctx, "fork_s341")
	if err != nil {
		t.Fatalf("get fork_s341: %v", err)
	}
	if childForkNode.ParentID != "m34" || childForkNode.TrunkAncestorID != "m34" {
		t.Errorf("fork_s341 = (parent=%q trunk=%q), want parent/trunk m34", childForkNode.ParentID, childForkNode.TrunkAncestorID)
	}
	nestedChildForkNode, err := st.GetNode(ctx, "fork_s341_nested")
	if err != nil {
		t.Fatalf("get fork_s341_nested: %v", err)
	}
	if nestedChildForkNode.ParentID != "fork_s341" || nestedChildForkNode.TrunkAncestorID != "m34" {
		t.Errorf("fork_s341_nested = (parent=%q trunk=%q), want parent fork_s341 trunk m34", nestedChildForkNode.ParentID, nestedChildForkNode.TrunkAncestorID)
	}
	childMsgs, err := st.ListMessages(ctx, "fork_s341")
	if err != nil || len(childMsgs) != 1 || childMsgs[0].ID != "msg_fork_s341" {
		t.Errorf("messages on fork_s341 = %+v (err=%v), want preserved", childMsgs, err)
	}
	directMsgs, err := st.ListMessages(ctx, "m34")
	if err != nil || len(directMsgs) != 1 || directMsgs[0].ID != "msg_s341" {
		t.Errorf("direct messages on m34 = %+v (err=%v), want msg_s341 migrated", directMsgs, err)
	}

	// Quick asks preserved and migrated (node_id and lesson target_id).
	asksM34, err := st.ListQuickAsks(ctx, "m34")
	if err != nil {
		t.Fatalf("list quick asks m34: %v", err)
	}
	if len(asksM34) != 2 {
		t.Fatalf("quick asks on m34 = %+v, want 2 migrated asks", asksM34)
	}
	asksByID := make(map[string]model.QuickAsk, len(asksM34))
	for _, ask := range asksM34 {
		asksByID[ask.ID] = ask
	}
	if ask := asksByID["qa_m34"]; ask.Question != "LL(1) 的判定条件是什么？" || ask.NodeID != "m34" || ask.TargetID != "m34" {
		t.Errorf("qa_m34 = %+v, want preserved on m34", ask)
	}
	if ask := asksByID["qa_s341"]; ask.Question != "FOLLOW 集如何构造？" || ask.NodeID != "m34" || ask.TargetID != "m34" {
		t.Errorf("qa_s341 = %+v, want migrated to m34 (node and target)", ask)
	}

	// Exercises preserved and migrated (answer/feedback/status intact).
	exercises, err := st.ListExercises(ctx, courseID, "m34")
	if err != nil {
		t.Fatalf("list exercises m34: %v", err)
	}
	if len(exercises) != 2 {
		t.Fatalf("exercises on m34 = %+v, want ex_m34 and migrated ex_s341", exercises)
	}
	exercisesByID := make(map[string]model.Exercise, len(exercises))
	for _, ex := range exercises {
		exercisesByID[ex.ID] = ex
	}
	if ex := exercisesByID["ex_m34"]; ex.Status != "correct" || ex.UserAnswer != "已作答" || ex.AIFeedbackMD != "思路正确" || ex.NodeID != "m34" {
		t.Errorf("ex_m34 = %+v, want preserved", ex)
	}
	if ex := exercisesByID["ex_s341"]; ex.NodeID != "m34" || ex.Status != "correct" {
		t.Errorf("ex_s341 = %+v, want migrated to m34", ex)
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
	assertNodeSnapshotsEqual(t, beforeSecond, afterSecond)
}

func directSectionsSorted(t *testing.T, nodes []model.Node, chapterID string) []model.Node {
	t.Helper()
	var sections []model.Node
	for _, n := range nodes {
		if n.Kind == model.NodeKindSection && n.ParentID == chapterID {
			sections = append(sections, n)
		}
	}
	sort.Slice(sections, func(i, j int) bool { return sections[i].OrderIndex < sections[j].OrderIndex })
	return sections
}

func assertSectionOrder(t *testing.T, label string, sections []model.Node, wantPrefixes []string) {
	t.Helper()
	if len(sections) != len(wantPrefixes) {
		t.Fatalf("%s sections = %d, want %d: %+v", label, len(sections), len(wantPrefixes), sections)
	}
	for i, want := range wantPrefixes {
		if !strings.HasPrefix(sections[i].Title, want+" ") && sections[i].Title != want {
			t.Errorf("%s section order[%d] = %q, want prefix %q", label, i, sections[i].Title, want)
		}
		if i > 0 && sections[i].OrderIndex <= sections[i-1].OrderIndex {
			t.Errorf("%s section orders not strictly increasing: %d then %d", label, sections[i-1].OrderIndex, sections[i].OrderIndex)
		}
	}
}

func assertNodeSnapshotsEqual(t *testing.T, before, after []model.Node) {
	t.Helper()
	if len(before) != len(after) {
		t.Fatalf("node count changed on idempotent pass: %d -> %d", len(before), len(after))
	}
	beforeByID := repairNodesByID(before)
	for _, afterNode := range after {
		beforeNode, ok := beforeByID[afterNode.ID]
		if !ok {
			t.Fatalf("second pass created unexpected node %s", afterNode.ID)
		}
		if afterNode.Kind != beforeNode.Kind || afterNode.ParentID != beforeNode.ParentID ||
			afterNode.TrunkAncestorID != beforeNode.TrunkAncestorID || afterNode.OrderIndex != beforeNode.OrderIndex ||
			afterNode.Title != beforeNode.Title || afterNode.ContentMD != beforeNode.ContentMD ||
			afterNode.LearnStatus != beforeNode.LearnStatus {
			t.Errorf("second pass changed node %s: before=%+v after=%+v", afterNode.ID, beforeNode, afterNode)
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
	assertNoSubsectionSectionNodes(t, nodes)
	for _, n := range nodes {
		if n.Kind == model.NodeKindChapter && (n.ParentID == "" || n.ParentID == "root_compile") {
			if n.Title == "3.4 自上而下分析方法" || n.Title == "3.5 自下而上分析方法" ||
				n.Title == "5.3 赋值语句的翻译" || n.Title == "5.4 布尔表达式的翻译" ||
				n.Title == "5.5 控制语句的翻译" || n.Title == "7.1 目标代码生成概述" {
				t.Errorf("misplaced chapter %q survived store.Open auto-repair", n.Title)
			}
		}
	}
	byID := repairNodesByID(nodes)
	if byID["ch5"].Title != "第5章 语义分析" {
		t.Errorf("ch5 title on reopen = %q, want 第5章 语义分析", byID["ch5"].Title)
	}
	if got := byID["m34"]; got.Kind != model.NodeKindSection || got.ParentID != "ch3" || got.LearnStatus != model.LearnStatusMastered {
		t.Errorf("m34 after reopen = (kind=%q parent=%q learn=%q), want section under ch3 mastered", got.Kind, got.ParentID, got.LearnStatus)
	}
	if _, exists := byID["s341"]; exists {
		t.Error("s341 survived store.Open auto-repair")
	}
	exercises, err := reopened.ListExercises(ctx, courseID, "m34")
	if err != nil || len(exercises) != 2 {
		t.Errorf("exercises after reopen = %+v (err=%v), want ex_m34 and migrated ex_s341", exercises, err)
	}
	fork, err := reopened.GetNode(ctx, "fork_s341")
	if err != nil || fork.ParentID != "m34" || fork.TrunkAncestorID != "m34" {
		t.Errorf("fork_s341 after reopen = %+v (err=%v), want migrated to m34", fork, err)
	}

	modified, err := reopened.RepairMisplacedSectionChapters(ctx)
	if err != nil {
		t.Fatalf("repair after auto-repair: %v", err)
	}
	if modified != 0 {
		t.Errorf("repair after auto-repair modified %d nodes, want 0", modified)
	}
}

// seedFlattenedCompilerPrinciplesOutline reproduces legacy Case B: N.M.K subsections were
// already flattened into sibling sections alongside their N.M section under 第N章.
func seedFlattenedCompilerPrinciplesOutline(t *testing.T, st *Store) string {
	t.Helper()
	ctx := context.Background()
	const courseID = "compile-principles-flat"
	if err := st.CreateCourse(ctx, model.Course{
		ID:      courseID,
		Title:   "编译原理（扁平旧版）",
		DirName: courseID,
	}); err != nil {
		t.Fatalf("create course: %v", err)
	}
	createRepairTestNode(t, st, model.Node{
		ID: "root_flat", CourseID: courseID, TrunkAncestorID: "root_flat",
		Kind: model.NodeKindRoot, OrderIndex: 0, Title: "编译原理（扁平旧版）",
		ContentMD: "# 编译原理（扁平旧版）\n",
	})
	createRepairTestNode(t, st, model.Node{
		ID: "bch3", CourseID: courseID, ParentID: "root_flat", TrunkAncestorID: "bch3",
		Kind: model.NodeKindChapter, OrderIndex: 1, Title: "第3章 语法分析",
		ContentMD: "# 第3章 语法分析\n",
	})
	createRepairTestNode(t, st, model.Node{
		ID: "bch5", CourseID: courseID, ParentID: "root_flat", TrunkAncestorID: "bch5",
		Kind: model.NodeKindChapter, OrderIndex: 2,
		Title:     "第5章 语义分析（1）：属性文法和语法制导翻译",
		ContentMD: "# 第5章 语义分析（1）：属性文法和语法制导翻译\n",
	})

	section := func(id, parentID, title, content string, order int, status model.LearnStatus) {
		createRepairTestNode(t, st, model.Node{
			ID: id, CourseID: courseID, ParentID: parentID, TrunkAncestorID: id,
			Kind: model.NodeKindSection, OrderIndex: order, Title: title,
			ContentMD: content, LearnStatus: status,
		})
	}
	for i, title := range []string{"3.1 文法的概念", "3.2 语法分析器设计", "3.3 文法的等价变换"} {
		section("b3"+string(rune('1'+i)), "bch3", title, "## "+title+"\n\n正文。", i+1, model.LearnStatusTodo)
	}
	section("b34", "bch3", "3.4 自上而下分析方法", "## 3.4 自上而下分析方法\n\n3.4 正文。", 4, model.LearnStatusLearning)
	section("b341", "bch3", "3.4.1 LL(1) 分析法", "### 3.4.1 LL(1) 分析法\n\nFIRST/FOLLOW 集。", 5, model.LearnStatusTodo)
	section("b342", "bch3", "3.4.2 递归下降分析", "### 3.4.2 递归下降分析\n\n递归下降实现。", 6, model.LearnStatusLearning)
	// Parent b35 already contains 3.5.2 inline to verify folding does not duplicate headings or bodies.
	section("b35", "bch3", "3.5 自下而上分析方法",
		"## 3.5 自下而上分析方法\n\n3.5 正文。\n\n### 3.5.2 SLR(1) 分析\n\nSLR 分析表。", 7, model.LearnStatusTodo)
	section("b352", "bch3", "3.5.2 SLR(1) 分析", "## 3.5.2 SLR(1) 分析\n\nSLR 分析表。", 8, model.LearnStatusTodo)
	section("b353", "bch3", "3.5.3 LALR(1) 分析", "### 3.5.3 LALR(1) 分析\n\nLALR 合并同心集。", 9, model.LearnStatusTodo)
	section("b354", "bch3", "3.5.4 LR(1) 分析", "### 3.5.4 LR(1) 分析\n\nLR(1) 项目集。", 10, model.LearnStatusTodo)
	section("b355", "bch3", "3.5.5 二义性文法的处理", "二义性处理正文。", 11, model.LearnStatusLearning)
	section("b356", "bch3", "3.5.6 自下而上分析的错误处理", "### 3.5.6 自下而上分析的错误处理\n\n错误恢复。", 12, model.LearnStatusMastered)

	section("b51", "bch5", "5.1 属性文法", "## 5.1 属性文法\n\n5.1 正文。", 1, model.LearnStatusTodo)
	section("b52", "bch5", "5.2 基于属性文法的处理", "## 5.2 基于属性文法的处理\n\n5.2 正文。", 2, model.LearnStatusTodo)
	section("b53", "bch5", "5.3 赋值语句的翻译", "## 5.3 赋值语句的翻译\n\n赋值翻译正文。", 3, model.LearnStatusLearning)
	section("b531", "bch5", "5.3.1 简单赋值语句", "### 5.3.1 简单赋值语句\n\n三地址码生成。", 4, model.LearnStatusTodo)
	section("b532", "bch5", "5.3.2 含数组引用的赋值语句", "### 5.3.2 含数组引用的赋值语句\n\n数组引用翻译。", 5, model.LearnStatusMastered)
	section("b533", "bch5", "5.3.3 赋值语句的翻译（续）", "续正文。", 6, model.LearnStatusTodo)
	section("b54", "bch5", "5.4 布尔表达式的翻译", "## 5.4 布尔表达式的翻译\n\n短路代码。", 7, model.LearnStatusTodo)
	section("b541", "bch5", "5.4.1 布尔表达式的翻译方法", "### 5.4.1 布尔表达式的翻译方法\n\n布尔翻译方法。", 8, model.LearnStatusTodo)
	section("b542", "bch5", "5.4.2 短路代码的翻译", "### 5.4.2 短路代码的翻译\n\n短路跳转。", 9, model.LearnStatusTodo)
	section("b55", "bch5", "5.5 控制语句的翻译", "## 5.5 控制语句的翻译\n\n控制流翻译。", 10, model.LearnStatusTodo)
	section("b551", "bch5", "5.5.1 条件语句的翻译", "### 5.5.1 条件语句的翻译\n\n条件跳转。", 11, model.LearnStatusTodo)
	section("b552", "bch5", "5.5.2 循环语句的翻译", "### 5.5.2 循环语句的翻译\n\n循环控制。", 12, model.LearnStatusTodo)
	section("b553", "bch5", "5.5.3 跳转语句的翻译", "### 5.5.3 跳转语句的翻译\n\n跳转地址。", 13, model.LearnStatusTodo)
	section("b554", "bch5", "5.5.4 过程调用的翻译", "### 5.5.4 过程调用的翻译\n\n调用约定。", 14, model.LearnStatusTodo)

	if _, err := st.CreateForkNode(ctx, CreateForkParams{
		ID: "fork_b532", CourseID: courseID, ParentID: "b532",
		Title: "追问：数组引用如何翻译", OriginType: "node",
	}); err != nil {
		t.Fatalf("create fork on b532: %v", err)
	}
	if _, err := st.CreateForkNode(ctx, CreateForkParams{
		ID: "fork_b532_nested", CourseID: courseID, ParentID: "fork_b532",
		Title: "追问：数组地址计算", OriginType: "message_quote",
	}); err != nil {
		t.Fatalf("create nested fork on b532 fork: %v", err)
	}
	if err := st.CreateMessage(ctx, model.Message{
		ID: "msg_fork_b532", NodeID: "fork_b532", Role: "assistant", ContentMD: "保留 fork 消息。",
	}); err != nil {
		t.Fatalf("create fork message: %v", err)
	}
	if err := st.CreateMessage(ctx, model.Message{
		ID: "msg_b532", NodeID: "b532", Role: "assistant", ContentMD: "direct folded message",
	}); err != nil {
		t.Fatalf("create direct message on b532: %v", err)
	}
	if _, err := st.CreateQuickAsk(ctx, model.QuickAsk{
		ID: "qa_b532", CourseID: courseID, NodeID: "b532", TargetType: "lesson", TargetID: "b532",
		QuoteText: "数组引用翻译。", Question: "数组引用如何寻址？", AnswerMD: "基址加偏移。",
	}); err != nil {
		t.Fatalf("create quick ask on b532: %v", err)
	}
	if _, err := st.CreateExercise(ctx, model.Exercise{
		ID: "ex_b532", CourseID: courseID, NodeID: "b532", Origin: "manual", QType: "short_answer",
		Difficulty: "medium", StemMD: "翻译含数组引用的赋值语句。", Status: "pending",
	}); err != nil {
		t.Fatalf("create exercise on b532: %v", err)
	}
	return courseID
}

func TestRepairFlattenedSiblingSubsectionsCaseB(t *testing.T) {
	ctx := context.Background()
	st, err := Open(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	courseID := seedFlattenedCompilerPrinciplesOutline(t, st)
	modified, err := st.RepairMisplacedSectionChapters(ctx)
	if err != nil {
		t.Fatalf("repair: %v", err)
	}
	if modified == 0 {
		t.Fatal("expected repair to modify flattened sibling subsections")
	}

	nodes, err := st.ListNodes(ctx, courseID)
	if err != nil {
		t.Fatalf("list nodes: %v", err)
	}
	byID := repairNodesByID(nodes)
	assertNoSubsectionSectionNodes(t, nodes)

	if got := byID["bch5"].Title; got != "第5章 语义分析" {
		t.Errorf("bch5 title = %q, want 第5章 语义分析", got)
	}

	ch3Sections := directSectionsSorted(t, nodes, "bch3")
	assertSectionOrder(t, "chapter 3", ch3Sections, []string{"3.1", "3.2", "3.3", "3.4", "3.5"})
	ch5Sections := directSectionsSorted(t, nodes, "bch5")
	assertSectionOrder(t, "chapter 5", ch5Sections, []string{"5.1", "5.2", "5.3", "5.4", "5.5"})

	foldedIDs := []string{
		"b341", "b342", "b352", "b353", "b354", "b355", "b356",
		"b531", "b532", "b533", "b541", "b542", "b551", "b552", "b553", "b554",
	}
	for _, id := range foldedIDs {
		if _, exists := byID[id]; exists {
			t.Errorf("folded sibling subsection %s still exists", id)
		}
	}

	parentFoldChecks := []struct {
		parentID string
		items    []struct{ heading, body string }
	}{
		{"b34", []struct{ heading, body string }{
			{"### 3.4.1 LL(1) 分析法", "FIRST/FOLLOW 集。"},
			{"### 3.4.2 递归下降分析", "递归下降实现。"},
		}},
		{"b35", []struct{ heading, body string }{
			{"### 3.5.2 SLR(1) 分析", "SLR 分析表。"},
			{"### 3.5.3 LALR(1) 分析", "LALR 合并同心集。"},
			{"### 3.5.4 LR(1) 分析", "LR(1) 项目集。"},
			{"### 3.5.5 二义性文法的处理", "二义性处理正文。"},
			{"### 3.5.6 自下而上分析的错误处理", "错误恢复。"},
		}},
		{"b53", []struct{ heading, body string }{
			{"### 5.3.1 简单赋值语句", "三地址码生成。"},
			{"### 5.3.2 含数组引用的赋值语句", "数组引用翻译。"},
			{"### 5.3.3 赋值语句的翻译（续）", "续正文。"},
		}},
		{"b54", []struct{ heading, body string }{
			{"### 5.4.1 布尔表达式的翻译方法", "布尔翻译方法。"},
			{"### 5.4.2 短路代码的翻译", "短路跳转。"},
		}},
		{"b55", []struct{ heading, body string }{
			{"### 5.5.1 条件语句的翻译", "条件跳转。"},
			{"### 5.5.2 循环语句的翻译", "循环控制。"},
			{"### 5.5.3 跳转语句的翻译", "跳转地址。"},
			{"### 5.5.4 过程调用的翻译", "调用约定。"},
		}},
	}
	for _, check := range parentFoldChecks {
		parent := byID[check.parentID]
		for _, item := range check.items {
			assertHeadingOnce(t, check.parentID, parent.ContentMD, item.heading)
			assertBodyOnce(t, check.parentID, parent.ContentMD, item.body)
		}
	}

	if byID["b34"].LearnStatus != model.LearnStatusLearning {
		t.Errorf("b34 learn_status = %q, want learning (best of parent/children)", byID["b34"].LearnStatus)
	}
	if byID["b35"].LearnStatus != model.LearnStatusMastered {
		t.Errorf("b35 learn_status = %q, want mastered from folded 3.5.6", byID["b35"].LearnStatus)
	}
	if byID["b53"].LearnStatus != model.LearnStatusMastered {
		t.Errorf("b53 learn_status = %q, want mastered from folded 5.3.2", byID["b53"].LearnStatus)
	}

	// User data attached to folded sibling b532 migrates to b53.
	fork, err := st.GetNode(ctx, "fork_b532")
	if err != nil {
		t.Fatalf("get fork_b532: %v", err)
	}
	if fork.ParentID != "b53" || fork.TrunkAncestorID != "b53" {
		t.Errorf("fork_b532 = (parent=%q trunk=%q), want parent/trunk b53", fork.ParentID, fork.TrunkAncestorID)
	}
	nested, err := st.GetNode(ctx, "fork_b532_nested")
	if err != nil {
		t.Fatalf("get fork_b532_nested: %v", err)
	}
	if nested.ParentID != "fork_b532" || nested.TrunkAncestorID != "b53" {
		t.Errorf("fork_b532_nested = (parent=%q trunk=%q), want parent fork_b532 trunk b53", nested.ParentID, nested.TrunkAncestorID)
	}
	forkMsgs, err := st.ListMessages(ctx, "fork_b532")
	if err != nil || len(forkMsgs) != 1 || forkMsgs[0].ID != "msg_fork_b532" {
		t.Errorf("fork_b532 messages = %+v (err=%v), want msg_fork_b532", forkMsgs, err)
	}
	directMsgs, err := st.ListMessages(ctx, "b53")
	if err != nil || len(directMsgs) != 1 || directMsgs[0].ID != "msg_b532" {
		t.Errorf("b53 direct messages = %+v (err=%v), want msg_b532 migrated", directMsgs, err)
	}
	asks, err := st.ListQuickAsks(ctx, "b53")
	if err != nil || len(asks) != 1 || asks[0].ID != "qa_b532" || asks[0].NodeID != "b53" || asks[0].TargetID != "b53" {
		t.Errorf("b53 quick asks = %+v (err=%v), want qa_b532 migrated (node and target)", asks, err)
	}
	exercises, err := st.ListExercises(ctx, courseID, "b53")
	if err != nil || len(exercises) != 1 || exercises[0].ID != "ex_b532" || exercises[0].NodeID != "b53" {
		t.Errorf("b53 exercises = %+v (err=%v), want ex_b532 migrated", exercises, err)
	}

	// Idempotent: second pass modifies 0 rows and leaves every node unchanged.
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
	assertNodeSnapshotsEqual(t, beforeSecond, afterSecond)
}

func TestOpenAutoRepairsFlattenedSiblingSubsectionsCaseB(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	st, err := Open(ctx, dataDir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	courseID := seedFlattenedCompilerPrinciplesOutline(t, st)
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
	assertNoSubsectionSectionNodes(t, nodes)
	byID := repairNodesByID(nodes)
	if _, exists := byID["b341"]; exists {
		t.Error("flattened sibling b341 survived store.Open auto-repair")
	}
	if got := byID["b53"]; !strings.Contains(got.ContentMD, "### 5.3.2 含数组引用的赋值语句") {
		t.Errorf("b53 content after reopen missing folded 5.3.2 heading: %q", got.ContentMD)
	}
	fork, err := reopened.GetNode(ctx, "fork_b532")
	if err != nil || fork.ParentID != "b53" || fork.TrunkAncestorID != "b53" {
		t.Errorf("fork_b532 after reopen = %+v (err=%v), want migrated to b53", fork, err)
	}
	modified, err := reopened.RepairMisplacedSectionChapters(ctx)
	if err != nil {
		t.Fatalf("repair after auto-repair: %v", err)
	}
	if modified != 0 {
		t.Errorf("repair after auto-repair modified %d nodes, want 0", modified)
	}
}

// TestRepairPreservesEmbeddedSubsectionsWithoutDuplication covers the real-world shape where a
// section's source span already contains its N.M.K subsections (including their own ### inner
// headings), while the same subsections also exist as separate legacy nodes. Folding must delete
// those nodes without appending a second copy of the body.
func TestRepairPreservesEmbeddedSubsectionsWithoutDuplication(t *testing.T) {
	ctx := context.Background()
	st, err := Open(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	const courseID = "compile-embedded"
	if err := st.CreateCourse(ctx, model.Course{
		ID:      courseID,
		Title:   "编译原理（内嵌小节）",
		DirName: courseID,
	}); err != nil {
		t.Fatalf("create course: %v", err)
	}
	createRepairTestNode(t, st, model.Node{
		ID: "root_emb", CourseID: courseID, TrunkAncestorID: "root_emb",
		Kind: model.NodeKindRoot, OrderIndex: 0, Title: "编译原理（内嵌小节）",
		ContentMD: "# 编译原理（内嵌小节）\n",
	})
	createRepairTestNode(t, st, model.Node{
		ID: "ch3_emb", CourseID: courseID, ParentID: "root_emb", TrunkAncestorID: "ch3_emb",
		Kind: model.NodeKindChapter, OrderIndex: 1, Title: "第3章 语法分析",
		ContentMD: "# 第3章 语法分析\n",
	})

	m34Content := strings.Join([]string{
		"# 3.4 自上而下分析方法",
		"",
		"3.4 引言。",
		"",
		"### 3.4.1 LL(1)分析法",
		"",
		"LL(1) 正文。",
		"",
		"### LL(1)分析器的逻辑结构",
		"",
		"结构正文。",
		"",
		"### 3.4.2 递归下降分析法",
		"",
		"递归正文。",
	}, "\n")
	createRepairTestNode(t, st, model.Node{
		ID: "m34_emb", CourseID: courseID, ParentID: "root_emb", TrunkAncestorID: "m34_emb",
		Kind: model.NodeKindChapter, OrderIndex: 2, Title: "3.4 自上而下分析方法",
		ContentMD: m34Content, LearnStatus: model.LearnStatusLearning,
	})
	createRepairTestNode(t, st, model.Node{
		ID: "s341_emb", CourseID: courseID, ParentID: "m34_emb", TrunkAncestorID: "s341_emb",
		Kind: model.NodeKindSection, OrderIndex: 1, Title: "3.4.1 LL(1)分析法",
		ContentMD:   "## 3.4.1 LL(1)分析法\n\nLL(1) 正文。\n\n### LL(1)分析器的逻辑结构\n\n结构正文。",
		LearnStatus: model.LearnStatusMastered,
	})
	createRepairTestNode(t, st, model.Node{
		ID: "s342_emb", CourseID: courseID, ParentID: "m34_emb", TrunkAncestorID: "s342_emb",
		Kind: model.NodeKindSection, OrderIndex: 2, Title: "3.4.2 递归下降分析法",
		ContentMD: "## 3.4.2 递归下降分析法\n\n递归正文。",
	})

	// Case B: flattened sibling N.M.K section next to a parent that already embeds it.
	s35Content := strings.Join([]string{
		"## 3.5 自下而上分析方法",
		"",
		"3.5 引言。",
		"",
		"### 3.5.2 SLR(1) 分析法",
		"",
		"SLR 正文。",
		"",
		"### SLR 分析表的构造",
		"",
		"分析表正文。",
	}, "\n")
	createRepairTestNode(t, st, model.Node{
		ID: "s35_emb", CourseID: courseID, ParentID: "ch3_emb", TrunkAncestorID: "s35_emb",
		Kind: model.NodeKindSection, OrderIndex: 3, Title: "3.5 自下而上分析方法",
		ContentMD: s35Content,
	})
	createRepairTestNode(t, st, model.Node{
		ID: "s352_emb", CourseID: courseID, ParentID: "ch3_emb", TrunkAncestorID: "s352_emb",
		Kind: model.NodeKindSection, OrderIndex: 4, Title: "3.5.2 SLR(1) 分析法",
		ContentMD:   "## 3.5.2 SLR(1) 分析法\n\nSLR 正文。\n\n### SLR 分析表的构造\n\n分析表正文。",
		LearnStatus: model.LearnStatusMastered,
	})

	modified, err := st.RepairMisplacedSectionChapters(ctx)
	if err != nil {
		t.Fatalf("repair: %v", err)
	}
	if modified == 0 {
		t.Fatal("expected repair to modify nodes")
	}

	nodes, err := st.ListNodes(ctx, courseID)
	if err != nil {
		t.Fatalf("list nodes: %v", err)
	}
	assertNoSubsectionSectionNodes(t, nodes)
	byID := repairNodesByID(nodes)
	for _, foldedID := range []string{"s341_emb", "s342_emb", "s352_emb"} {
		if _, exists := byID[foldedID]; exists {
			t.Errorf("folded subsection node %s still exists", foldedID)
		}
	}

	m34 := byID["m34_emb"]
	if m34.Kind != model.NodeKindSection || m34.ParentID != "ch3_emb" {
		t.Errorf("m34_emb = (kind=%q parent=%q), want section under ch3_emb", m34.Kind, m34.ParentID)
	}
	if m34.ContentMD != m34Content {
		t.Errorf("m34_emb content changed during fold (likely duplicated):\n--- got ---\n%s\n--- want ---\n%s", m34.ContentMD, m34Content)
	}
	for _, item := range []struct{ heading, body string }{
		{"### 3.4.1 LL(1)分析法", "LL(1) 正文。"},
		{"### LL(1)分析器的逻辑结构", "结构正文。"},
		{"### 3.4.2 递归下降分析法", "递归正文。"},
	} {
		assertHeadingOnce(t, "m34_emb", m34.ContentMD, item.heading)
		assertBodyOnce(t, "m34_emb", m34.ContentMD, item.body)
	}

	s35 := byID["s35_emb"]
	if s35.ContentMD != s35Content {
		t.Errorf("s35_emb content changed during fold (likely duplicated):\n--- got ---\n%s\n--- want ---\n%s", s35.ContentMD, s35Content)
	}
	assertHeadingOnce(t, "s35_emb", s35.ContentMD, "### 3.5.2 SLR(1) 分析法")
	assertBodyOnce(t, "s35_emb", s35.ContentMD, "SLR 正文。")
	assertBodyOnce(t, "s35_emb", s35.ContentMD, "分析表正文。")

	// Idempotent second pass.
	secondModified, err := st.RepairMisplacedSectionChapters(ctx)
	if err != nil {
		t.Fatalf("second repair: %v", err)
	}
	if secondModified != 0 {
		t.Errorf("second repair modified %d nodes, want 0", secondModified)
	}
}
