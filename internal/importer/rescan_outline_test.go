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

func TestRescanFallbackFilesGroupsChaptersAndExtractsSections(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()
	rt := runtimeenv.NewManager(st.RuntimeDir())

	srcDir := t.TempDir()
	files := map[string]string{
		"第3章 语法分析1-文法.pdf":          "# 第3章 语法分析1-文法\n\n导言。\n\n## 3.1 文法与形式语言\n\n内容 A。\n\n## 3.1 文法与形式语言\n\n重复页眉内容 B。\n",
		"第3章 语法分析2-概论与常用集合.pdf":     "# 第3章 语法分析2-概论与常用集合\n\n## 3.2 语法分析方法概述\n\n内容 C。\n\n## 3.2 语法分析方法概述\n\n重复页眉内容 D。\n",
		"第3章 语法分析3-自上而下的分析.pdf":     "# 第3章 语法分析3-自上而下的分析\n\n## 3.3 自上而下分析\n\n内容 E。\n",
		"第5章 语义分析1-属性文法和语法制导翻译.pdf": "# 第5章 语义分析1-属性文法和语法制导翻译\n\n## 目录\n\n- 5.1 属性文法\n- 5.2 语法制导翻译\n\n## 5.1 属性文法\n\n内容 F。\n",
		"第5章 语义分析2-语义分析和中间代码产生.pdf": "# 第5章 语义分析2-语义分析和中间代码产生\n\n## 5.2 语法制导翻译\n\n内容 G。\n",
	}
	var paths []string
	for name := range files {
		p := filepath.Join(srcDir, name)
		if err := os.WriteFile(p, []byte("%PDF-1.4\n1 0 obj\n<< /Length 4 >>\nstream\n\x00\x01\x02\x03\nendstream\nendobj\n%%EOF\n"), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
		paths = append(paths, p)
	}

	// 1. Initial import fails on every file (no agent available) -> fallback chapter nodes.
	pipe1 := NewPipeline(st, rt, nil)
	impRes, err := pipe1.ImportFiles(ctx, ImportRequest{
		CourseTitle:     "编译原理",
		FilePaths:       paths,
		PreferredEngine: EngineAgent,
	}, nil)
	if err != nil {
		t.Fatalf("ImportFiles: %v", err)
	}
	if impRes.FallbackCount != len(files) {
		t.Fatalf("expected %d fallback files, got %d", len(files), impRes.FallbackCount)
	}

	// 2. Rescan with a working agent that returns split-file markdown with repeated page headers.
	agentParser := &AgentFileParser{
		Candidates: []AgentCandidate{{Name: "Claude Code", Kind: "claude", Available: true, LoggedIn: true, IsActive: true}},
		Runner: stubAgentRunner{fn: func(ctx context.Context, matDir, relPath string, cand AgentCandidate) (string, error) {
			return files[filepath.Base(relPath)], nil
		}},
	}
	pipe2 := NewPipeline(st, rt, agentParser)
	res, err := pipe2.RescanCourseFiles(ctx, RescanRequest{
		CourseID:        impRes.Course.ID,
		OnlyFallback:    true,
		PreferredEngine: EngineAgent,
	}, nil)
	if err != nil {
		t.Fatalf("RescanCourseFiles: %v", err)
	}
	if res.SuccessCount != len(files) || res.FallbackCount != 0 {
		t.Fatalf("expected all files parsed, got %+v", res)
	}

	nodes, err := st.ListNodes(ctx, impRes.Course.ID)
	if err != nil {
		t.Fatalf("ListNodes: %v", err)
	}
	chapters := map[string]model.Node{}
	sectionsByChapter := map[string][]model.Node{}
	for _, n := range nodes {
		switch n.Kind {
		case model.NodeKindChapter:
			chapters[n.Title] = n
		case model.NodeKindSection:
			sectionsByChapter[n.ParentID] = append(sectionsByChapter[n.ParentID], n)
		}
	}
	if len(chapters) != 2 {
		t.Fatalf("expected 2 merged chapters (第3章, 第5章), got %d: %+v", len(chapters), chapters)
	}
	ch3, ok := chapters["第3章 语法分析"]
	if !ok {
		t.Fatalf("expected merged chapter %q, got chapters %v", "第3章 语法分析", chapters)
	}
	ch5, ok := chapters["第5章 语义分析"]
	if !ok {
		t.Fatalf("expected merged chapter %q, got chapters %v", "第5章 语义分析", chapters)
	}
	sec3 := sectionsByChapter[ch3.ID]
	if len(sec3) != 3 {
		t.Fatalf("expected 3 deduped sections under 第3章, got %d: %+v", len(sec3), sec3)
	}
	wantSec3 := []string{"3.1 文法与形式语言", "3.2 语法分析方法概述", "3.3 自上而下分析"}
	for i, want := range wantSec3 {
		if sec3[i].Title != want {
			t.Fatalf("section %d = %q, want %q", i, sec3[i].Title, want)
		}
	}
	sec5 := sectionsByChapter[ch5.ID]
	if len(sec5) != 2 {
		t.Fatalf("expected 2 sections under 第5章 (目录 dropped), got %d: %+v", len(sec5), sec5)
	}
	if sec5[0].Title != "5.1 属性文法" || sec5[1].Title != "5.2 语法制导翻译" {
		t.Fatalf("unexpected 第5章 sections: %+v", sec5)
	}

	sourcePath := filepath.Join(st.CourseMaterialsDir(impRes.Course.DirName), "source.md")
	sourceBytes, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatalf("read source.md: %v", err)
	}
	sourceMD := string(sourceBytes)
	if got := strings.Count(sourceMD, "# 第3章 语法分析\n"); got != 1 {
		t.Fatalf("expected one merged 第3章 heading in source.md, got %d:\n%s", got, sourceMD)
	}
	if strings.Contains(sourceMD, "# 第3章 语法分析1-文法") {
		t.Fatalf("split-file heading should be stripped when merging:\n%s", sourceMD)
	}

	// 3. A full rescan must rebuild in place without duplicating source.md or nodes.
	beforeCount := len(nodes)
	if _, err := pipe2.RescanCourseFiles(ctx, RescanRequest{
		CourseID:        impRes.Course.ID,
		OnlyFallback:    false,
		PreferredEngine: EngineAgent,
	}, nil); err != nil {
		t.Fatalf("second RescanCourseFiles: %v", err)
	}
	afterNodes, err := st.ListNodes(ctx, impRes.Course.ID)
	if err != nil {
		t.Fatalf("ListNodes after full rescan: %v", err)
	}
	if len(afterNodes) != beforeCount {
		t.Fatalf("expected node count unchanged after full rescan: before=%d after=%d", beforeCount, len(afterNodes))
	}
	sourceBytes2, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatalf("read source.md after full rescan: %v", err)
	}
	if got := strings.Count(string(sourceBytes2), "# 第3章 语法分析\n"); got != 1 {
		t.Fatalf("expected source.md not duplicated after full rescan, got %d occurrences", got)
	}
}
