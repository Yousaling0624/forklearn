package importer

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"forklearn/internal/model"
	"forklearn/internal/runtimeenv"
	"forklearn/internal/store"
)

func TestOrderAgentCandidatesIncludesExplicitlySelectedInstalledCLI(t *testing.T) {
	cands := []AgentCandidate{
		{Name: "Pi", Kind: "pi", Available: true, LoggedIn: true, IsActive: false},
		{Name: "Claude Code", Kind: "claude", Available: true, LoggedIn: false, IsActive: true},
		{Name: "Codex", Kind: "codex", Available: true, LoggedIn: false, IsActive: false},
	}
	ordered := orderAgentCandidates(cands)
	if len(ordered) != 2 {
		t.Fatalf("expected 2 candidates (active Claude + logged-in Pi), got %d: %+v", len(ordered), ordered)
	}
	if ordered[0].Kind != "claude" || ordered[1].Kind != "pi" {
		t.Fatalf("expected [claude, pi], got [%s, %s]", ordered[0].Kind, ordered[1].Kind)
	}
}

func TestRescanCourseFilesUpdatesFallbackNodeInPlace(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	st, err := store.Open(ctx, dataDir)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()

	rt := runtimeenv.NewManager(st.RuntimeDir())

	// 1. First import a markdown/text-like file via failing agent -> force fallback by importing an unreadable .pdf with no agent.
	srcPDF := filepath.Join(t.TempDir(), "第2章 词法分析.pdf")
	if err := os.WriteFile(srcPDF, []byte("%PDF-1.4\n1 0 obj\n<< /Length 4 >>\nstream\n\x00\x01\x02\x03\nendstream\nendobj\n%%EOF\n"), 0o644); err != nil {
		t.Fatalf("write src pdf: %v", err)
	}

	pipe1 := NewPipeline(st, rt, nil)
	impRes, err := pipe1.ImportFiles(ctx, ImportRequest{
		CourseTitle:     "编译原理",
		FilePaths:       []string{srcPDF},
		PreferredEngine: EngineAgent,
	}, nil)
	if err != nil {
		t.Fatalf("ImportFiles: %v", err)
	}
	if impRes.FallbackCount != 1 {
		t.Fatalf("expected 1 fallback node, got %d", impRes.FallbackCount)
	}

	// 2. Now rescan the course with a working active CLI agent -> fallback node must be upgraded in place.
	agentParser := &AgentFileParser{
		Candidates: []AgentCandidate{{Name: "Claude Code", Kind: "claude", Available: true, LoggedIn: false, IsActive: true}},
		Runner: stubAgentRunner{fn: func(ctx context.Context, matDir, relPath string, cand AgentCandidate) (string, error) {
			return "# 第2章 词法分析\n\n词法分析器将源程序字符流转换为词法单元（Token）序列。", nil
		}},
	}
	pipe2 := NewPipeline(st, rt, agentParser)
	rescanRes, err := pipe2.RescanCourseFiles(ctx, RescanRequest{
		CourseID:        impRes.Course.ID,
		OnlyFallback:    true,
		PreferredEngine: EngineAgent,
	}, nil)
	if err != nil {
		t.Fatalf("RescanCourseFiles: %v", err)
	}
	if rescanRes.SuccessCount != 1 || rescanRes.FallbackCount != 0 {
		t.Fatalf("expected SuccessCount=1 FallbackCount=0, got %+v", rescanRes)
	}

	nodes, err := st.ListNodes(ctx, impRes.Course.ID)
	if err != nil {
		t.Fatalf("ListNodes: %v", err)
	}
	var found bool
	for _, n := range nodes {
		if n.Kind == model.NodeKindChapter {
			found = true
			if n.IsFallbackNode {
				t.Fatalf("expected node to no longer be fallback")
			}
			if strings.HasPrefix(n.Title, "[待整理]") {
				t.Fatalf("expected [待整理] prefix stripped, got %q", n.Title)
			}
			if !strings.Contains(n.ContentMD, "词法单元") {
				t.Fatalf("expected rescanned content in node, got %q", n.ContentMD)
			}
		}
	}
	if !found {
		t.Fatalf("expected chapter node to exist after rescan")
	}
}

func TestOrderAgentCandidatesFallsBackToAvailableWhenNoneLoggedIn(t *testing.T) {
	cands := []AgentCandidate{
		{Name: "Pi", Kind: "pi", Available: true, LoggedIn: false, IsActive: false},
		{Name: "Claude Code", Kind: "claude", Available: false, LoggedIn: false, IsActive: false},
		{Name: "Codex", Kind: "codex", Available: true, LoggedIn: false, IsActive: false},
	}
	ordered := orderAgentCandidates(cands)
	if len(ordered) != 2 {
		t.Fatalf("expected 2 available fallback candidates, got %d: %+v", len(ordered), ordered)
	}
	if ordered[0].Kind != "pi" || ordered[1].Kind != "codex" {
		t.Fatalf("expected [pi, codex], got [%s, %s]", ordered[0].Kind, ordered[1].Kind)
	}
}

type stubTextModelParser struct {
	fn func(ctx context.Context, fileName, rawText string) (string, error)
}

func (s stubTextModelParser) ParseText(ctx context.Context, fileName, rawText string) (string, error) {
	return s.fn(ctx, fileName, rawText)
}

func TestAgentFileParserNonDotStageDirAndPreferTextModel(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	matDir := filepath.Join(tmp, "materials")
	srcFile := filepath.Join(tmp, "note.txt")
	if err := os.WriteFile(srcFile, []byte("Transformer 缩放点积注意力公式介绍。"), 0o644); err != nil {
		t.Fatalf("write src: %v", err)
	}

	var gotRelPath string
	parser := &AgentFileParser{
		Candidates: []AgentCandidate{{Name: "Claude Code", Kind: "claude", Available: true, LoggedIn: true, IsActive: true}},
		Runner: stubAgentRunner{fn: func(ctx context.Context, materialsDir, relPath string, cand AgentCandidate) (string, error) {
			gotRelPath = relPath
			return "# 注意力机制\n\n已通过 Agent 整理。", nil
		}},
	}
	md, used, _, err := parser.Parse(ctx, matDir, srcFile, filepath.Join(tmp, "assets"), "a")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if strings.HasPrefix(gotRelPath, ".") {
		t.Fatalf("expected non-dot staging directory, got %q", gotRelPath)
	}
	if !strings.HasPrefix(gotRelPath, "agent_import_") || used != "agent:Claude Code" || !strings.Contains(md, "注意力机制") {
		t.Fatalf("unexpected agent parse result: rel=%q used=%q md=%q", gotRelPath, used, md)
	}

	// PreferTextModel must invoke TextModel before CLI runner when enabled.
	cliCalled := false
	parser2 := &AgentFileParser{
		PreferTextModel: true,
		Candidates:      []AgentCandidate{{Name: "Claude Code", Kind: "claude", Available: true, LoggedIn: true, IsActive: true}},
		Runner: stubAgentRunner{fn: func(ctx context.Context, materialsDir, relPath string, cand AgentCandidate) (string, error) {
			cliCalled = true
			return "should not be called", nil
		}},
		TextModel: stubTextModelParser{fn: func(ctx context.Context, fileName, rawText string) (string, error) {
			return "# 模型源整理\n\n" + rawText, nil
		}},
	}
	md2, used2, _, err := parser2.Parse(ctx, matDir, srcFile, filepath.Join(tmp, "assets"), "b")
	if err != nil {
		t.Fatalf("Parse PreferTextModel: %v", err)
	}
	if cliCalled || used2 != "agent:text_model" || !strings.Contains(md2, "模型源整理") {
		t.Fatalf("expected PreferTextModel to run TextModel first: cliCalled=%v used=%q md=%q", cliCalled, used2, md2)
	}
}

func TestRescanCourseFilesDedupsAndHandlesUnmatchedSourceFile(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	st, err := store.Open(ctx, dataDir)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()

	rt := runtimeenv.NewManager(st.RuntimeDir())
	course := model.Course{
		ID:            "c_rescan",
		Title:         "编译原理",
		DirName:       "c_rescan",
		OutlineStatus: "ready",
	}
	if err := st.CreateCourse(ctx, course); err != nil {
		t.Fatalf("CreateCourse: %v", err)
	}
	rawDir := st.CourseRawDir(course.DirName)
	if err := os.MkdirAll(rawDir, 0o755); err != nil {
		t.Fatalf("mkdir raw: %v", err)
	}
	rawPDF := filepath.Join(rawDir, "book.pdf")
	if err := os.WriteFile(rawPDF, []byte("%PDF-1.4\n1 0 obj\n<< /Length 4 >>\nstream\n\x00\x01\x02\x03\nendstream\nendobj\n%%EOF\n"), 0o644); err != nil {
		t.Fatalf("write raw pdf: %v", err)
	}

	// Simulate two sections sharing the same SourceFile -> must be parsed only once.
	_ = st.CreateNode(ctx, model.Node{ID: "root_1", CourseID: course.ID, TrunkAncestorID: "root_1", Kind: model.NodeKindRoot, Title: "编译原理", OrderIndex: 0})
	_ = st.CreateNode(ctx, model.Node{ID: "ch_1", CourseID: course.ID, ParentID: "root_1", TrunkAncestorID: "ch_1", Kind: model.NodeKindChapter, Title: "第1章", SourceFile: "book.pdf", OrderIndex: 1})
	_ = st.CreateNode(ctx, model.Node{ID: "ch_2", CourseID: course.ID, ParentID: "root_1", TrunkAncestorID: "ch_2", Kind: model.NodeKindChapter, Title: "第2章", SourceFile: "book.pdf", OrderIndex: 2})

	calls := 0
	agentParser := &AgentFileParser{
		Candidates: []AgentCandidate{{Name: "Claude Code", Kind: "claude", Available: true, LoggedIn: true, IsActive: true}},
		Runner: stubAgentRunner{fn: func(ctx context.Context, matDir, relPath string, cand AgentCandidate) (string, error) {
			calls++
			return "# 整本教材\n\n重新解析后的正文。", nil
		}},
	}
	pipe := NewPipeline(st, rt, agentParser)
	// When OnlyFallback=true and no fallback/failed nodes exist, return a clear error without rescanning healthy nodes.
	if _, err := pipe.RescanCourseFiles(ctx, RescanRequest{
		CourseID:        course.ID,
		OnlyFallback:    true,
		PreferredEngine: EngineAgent,
	}, nil); err == nil || !strings.Contains(err.Error(), "没有未能解析的文件") {
		t.Fatalf("expected clear error when no fallback nodes exist, got %v", err)
	}
	if calls != 0 {
		t.Fatalf("expected 0 agent calls when OnlyFallback=true and no failed nodes, got %d", calls)
	}

	res, err := pipe.RescanCourseFiles(ctx, RescanRequest{
		CourseID:        course.ID,
		OnlyFallback:    false,
		PreferredEngine: EngineAgent,
	}, nil)
	if err != nil {
		t.Fatalf("RescanCourseFiles dedup: %v", err)
	}
	if calls != 1 || res.TotalFiles != 1 || res.SuccessCount != 1 {
		t.Fatalf("expected book.pdf parsed once, got calls=%d res=%+v", calls, res)
	}

	// Simulate post-outline-planning course where nodes have SourceFile="source.md" instead of raw file name.
	course2 := model.Course{ID: "c_rescan2", Title: "操作系统", DirName: "c_rescan2", OutlineStatus: "ready"}
	if err := st.CreateCourse(ctx, course2); err != nil {
		t.Fatalf("CreateCourse2: %v", err)
	}
	rawDir2 := st.CourseRawDir(course2.DirName)
	_ = os.MkdirAll(rawDir2, 0o755)
	_ = os.WriteFile(filepath.Join(rawDir2, "os_notes.md"), []byte("# 进程调度\n\n时间片轮转算法讲解。"), 0o644)
	_ = st.CreateNode(ctx, model.Node{ID: "root_2", CourseID: course2.ID, TrunkAncestorID: "root_2", Kind: model.NodeKindRoot, Title: "操作系统", OrderIndex: 0})
	_ = st.CreateNode(ctx, model.Node{ID: "sec_2", CourseID: course2.ID, ParentID: "root_2", TrunkAncestorID: "sec_2", Kind: model.NodeKindSection, Title: "调度概述", SourceFile: "source.md", OrderIndex: 1})

	res2, err := pipe.RescanCourseFiles(ctx, RescanRequest{
		CourseID:        course2.ID,
		OnlyFallback:    false,
		PreferredEngine: EngineAgent,
	}, nil)
	if err != nil {
		t.Fatalf("RescanCourseFiles unmatched raw: %v", err)
	}
	if res2.SuccessCount != 1 || res2.UpdatedNodeID == "" {
		t.Fatalf("expected unmatched raw/ file to be scanned and create node, got %+v", res2)
	}
}

func TestEngineAutoFastPathsReadablePDFWithoutAgent(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	st, err := store.Open(ctx, dataDir)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()

	rt := runtimeenv.NewManager(st.RuntimeDir())
	agentCalled := false
	agentParser := &AgentFileParser{
		Candidates: []AgentCandidate{{Name: "Claude Code", Kind: "claude", Available: true, LoggedIn: true, IsActive: true}},
		Runner: stubAgentRunner{fn: func(ctx context.Context, matDir, relPath string, cand AgentCandidate) (string, error) {
			agentCalled = true
			return "should not be invoked for readable PDF", nil
		}},
	}

	// Readable uncompressed PDF content stream.
	pdfBytes := []byte("%PDF-1.4\n1 0 obj\n<< /Length 58 >>\nstream\nBT /F1 12 Tf (Compiler Design Lexical Analysis Basics) Tj ET\nendstream\nendobj\n%%EOF\n")
	srcPDF := filepath.Join(t.TempDir(), "readable.pdf")
	if err := os.WriteFile(srcPDF, pdfBytes, 0o644); err != nil {
		t.Fatalf("write pdf: %v", err)
	}

	pipe := NewPipeline(st, rt, agentParser)
	res, err := pipe.ImportFiles(ctx, ImportRequest{
		CourseTitle:     "编译原理极速导入",
		FilePaths:       []string{srcPDF},
		PreferredEngine: EngineAuto,
	}, nil)
	if err != nil {
		t.Fatalf("ImportFiles EngineAuto: %v", err)
	}
	if agentCalled {
		t.Fatal("expected EngineAuto to fast-path readable PDF without invoking CLI agent")
	}
	if res.FallbackCount != 0 || len(res.Files) != 1 || res.Files[0].EngineUsed != "builtin:pdf" {
		t.Fatalf("expected builtin:pdf fast-path result, got %+v", res.Files)
	}
}
