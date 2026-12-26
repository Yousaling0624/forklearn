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

func TestNormalizeHeadingsPlainTextChaptersAndSections(t *testing.T) {
	input := strings.Join([]string{
		"第一章 词法分析",
		"",
		"导言：这是一个普通句子，不应该变成标题。",
		"",
		"1.1 正则表达式",
		"正则定义说明。",
		"",
		"第一节 有穷自动机",
		"NFA 与 DFA。",
		"",
		"```",
		"第一章 代码块里的注释不应转换",
		"1.2 代码块里不应转换",
		"```",
		"",
		"Chapter 2 Syntax Analysis",
		"2.1 Context-Free Grammars",
		"一、基本概念",
	}, "\n")

	got := NormalizeHeadings(input)
	for _, want := range []string{
		"# 第一章 词法分析",
		"## 1.1 正则表达式",
		"## 第一节 有穷自动机",
		"# Chapter 2 Syntax Analysis",
		"## 2.1 Context-Free Grammars",
		"## 一、基本概念",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("expected normalized output to contain %q, got:\n%s", want, got)
		}
	}
	if strings.Contains(got, "# 第一章 代码块里的注释不应转换") || strings.Contains(got, "## 1.2 代码块里不应转换") {
		t.Errorf("headings inside code fence must not be modified, got:\n%s", got)
	}
}

func TestPipelineMergesSplitChapterFilesAndExtractsSections(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	st, err := store.Open(ctx, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	srcDir := t.TempDir()
	f1 := filepath.Join(srcDir, "第1章 词法分析(上).txt")
	f2 := filepath.Join(srcDir, "第1章 词法分析(下).txt")
	f3 := filepath.Join(srcDir, "第2章 语法分析.txt")

	if err := os.WriteFile(f1, []byte("1.1 正则表达式\n\n正则基础定义。\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f2, []byte("1.2 有穷自动机\n\nNFA 转 DFA。\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f3, []byte("2.1 上下文无关文法\n\nCFG 规则。\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	pipe := NewPipeline(st, runtimeenv.NewManager(st.RuntimeDir()), nil)
	res, err := pipe.ImportFiles(ctx, ImportRequest{
		CourseTitle: "编译原理",
		FilePaths:   []string{f3, f2, f1},
	}, nil)
	if err != nil {
		t.Fatalf("ImportFiles failed: %v", err)
	}

	nodes, err := st.ListNodes(ctx, res.Course.ID)
	if err != nil {
		t.Fatal(err)
	}

	var chapters []model.Node
	var sections []model.Node
	for _, n := range nodes {
		switch n.Kind {
		case model.NodeKindChapter:
			chapters = append(chapters, n)
		case model.NodeKindSection:
			sections = append(sections, n)
		}
	}

	if len(chapters) != 2 {
		t.Fatalf("expected 2 merged chapters, got %d: %+v", len(chapters), chapters)
	}
	if chapters[0].Title != "第1章 词法分析" {
		t.Fatalf("expected merged chapter 0 title %q, got %q", "第1章 词法分析", chapters[0].Title)
	}
	if len(sections) != 3 {
		t.Fatalf("expected 3 auto-extracted sections (1.1, 1.2, 2.1), got %d: %+v", len(sections), sections)
	}
	// Both 1.1 and 1.2 must belong to the merged Chapter 1 node.
	ch1Sections := 0
	for _, sec := range sections {
		if sec.ParentID == chapters[0].ID {
			ch1Sections++
		}
	}
	if ch1Sections != 2 {
		t.Fatalf("expected 2 sections under merged chapter 1, got %d", ch1Sections)
	}
}
