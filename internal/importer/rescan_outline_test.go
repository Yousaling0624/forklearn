package importer

import (
	"context"
	"os"
	"path/filepath"
	"sort"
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

func TestImportAndRescanMergeNumberedSectionFilesIntoChapters(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()

	srcDir := t.TempDir()
	files := map[string]string{
		"第2章 词法分析.md": "# 第2章 词法分析\n\n## 2.1 词法分析器的任务\n\n词法分析任务正文。\n",
		"第3章 语法分析.md": strings.Join([]string{
			"# 第3章 语法分析",
			"",
			"## 3.1 文法与形式语言",
			"",
			"文法与推导正文。",
			"",
			"## 3.2 语法分析方法概述",
			"",
			"语法分析方法概述正文。",
			"",
			"## 3.3 自上而下分析",
			"",
			"自上而下分析概述正文。",
			"",
		}, "\n"),
		"3.4 自上而下分析方法.md": strings.Join([]string{
			"# 3.4 自上而下分析方法",
			"",
			"3.4 导言正文。",
			"",
			"## 3.4.1 自上而下分析的一般方法",
			"",
			"3.4.1 细节正文。",
			"",
			"## 3.4.2 递归下降分析",
			"",
			"3.4.2 细节正文。",
			"",
		}, "\n"),
		"3.5 自下而上分析方法.md": strings.Join([]string{
			"3.5 自下而上分析方法",
			"",
			"3.5 导言正文。",
			"",
			"3.5.1 移进-归约分析",
			"",
			"3.5.1 细节正文。",
			"",
		}, "\n"),
		"第4章 中间语言.md": "# 第4章 中间语言\n\n## 4.1 中间语言种类\n\n中间语言正文。\n",
		"第5章 语义分析（1）：属性文法和语法制导翻译.md": strings.Join([]string{
			"# 第5章 语义分析（1）：属性文法和语法制导翻译",
			"",
			"## 5.1 属性文法",
			"",
			"属性文法正文。",
			"",
			"## 5.2 语法制导翻译",
			"",
			"语法制导翻译正文。",
			"",
		}, "\n"),
		"5.3 赋值语句的翻译.md":  "# 5.3 赋值语句的翻译\n\n## 5.3.1 简单赋值语句的翻译\n\n5.3.1 赋值语句正文。\n",
		"5.4 布尔表达式的翻译.md": "# 5.4 布尔表达式的翻译\n\n5.4 正文。\n",
		"5.5 控制语句的翻译.md":  "# 5.5 控制语句的翻译\n\n5.5 正文。\n",
	}
	var paths []string
	for name, content := range files {
		p := filepath.Join(srcDir, name)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
		paths = append(paths, p)
	}

	pipe := NewPipeline(st, runtimeenv.NewManager(st.RuntimeDir()), nil)
	res, err := pipe.ImportFiles(ctx, ImportRequest{
		CourseTitle:     "编译原理",
		FilePaths:       paths,
		PreferredEngine: EngineBuiltin,
	}, nil)
	if err != nil {
		t.Fatalf("ImportFiles: %v", err)
	}

	assertCompilerOutline := func(stage string) {
		t.Helper()
		nodes, listErr := st.ListNodes(ctx, res.Course.ID)
		if listErr != nil {
			t.Fatalf("%s: ListNodes: %v", stage, listErr)
		}
		chaptersByTitle := map[string]model.Node{}
		var chapterOrder []string
		for _, n := range nodes {
			if n.Kind == model.NodeKindChapter {
				chaptersByTitle[n.Title] = n
				chapterOrder = append(chapterOrder, n.Title)
			}
		}
		for _, bad := range []string{"3.4 自上而下分析方法", "3.5 自下而上分析方法", "5.3 赋值语句的翻译", "5.4 布尔表达式的翻译", "5.5 控制语句的翻译", "第5章 语义分析（1）：属性文法和语法制导翻译"} {
			if _, exists := chaptersByTitle[bad]; exists {
				t.Fatalf("%s: unexpected top-level chapter %q (chapterOrder=%v)", stage, bad, chapterOrder)
			}
		}
		for _, wantCh := range []string{"第2章 词法分析", "第3章 语法分析", "第4章 中间语言", "第5章 语义分析"} {
			if _, exists := chaptersByTitle[wantCh]; !exists {
				t.Fatalf("%s: missing chapter %q (got %v)", stage, wantCh, chapterOrder)
			}
		}

		sectionsUnder := func(chTitle string) []model.Node {
			ch, exists := chaptersByTitle[chTitle]
			if !exists {
				t.Fatalf("%s: missing chapter %q", stage, chTitle)
			}
			var out []model.Node
			for _, n := range nodes {
				if n.Kind == model.NodeKindSection && n.ParentID == ch.ID {
					out = append(out, n)
				}
			}
			sort.SliceStable(out, func(i, j int) bool { return out[i].OrderIndex < out[j].OrderIndex })
			return out
		}
		titlesOf := func(secs []model.Node) []string {
			out := make([]string, 0, len(secs))
			for _, sec := range secs {
				out = append(out, sec.Title)
			}
			return out
		}

		sec3 := sectionsUnder("第3章 语法分析")
		want3 := []string{"3.1 文法与形式语言", "3.2 语法分析方法概述", "3.3 自上而下分析", "3.4 自上而下分析方法", "3.5 自下而上分析方法"}
		if got := titlesOf(sec3); strings.Join(got, "|") != strings.Join(want3, "|") {
			t.Fatalf("%s: chapter 3 sections = %v, want %v", stage, got, want3)
		}
		var sec34, sec35 model.Node
		for _, sec := range sec3 {
			if sec.Title == "3.4 自上而下分析方法" {
				sec34 = sec
			}
			if sec.Title == "3.5 自下而上分析方法" {
				sec35 = sec
			}
		}
		for _, needle := range []string{"3.4 导言正文。", "### 3.4.1 自上而下分析的一般方法", "3.4.1 细节正文。", "### 3.4.2 递归下降分析", "3.4.2 细节正文。"} {
			if !strings.Contains(sec34.ContentMD, needle) {
				t.Fatalf("%s: 3.4 section content missing %q:\n%s", stage, needle, sec34.ContentMD)
			}
		}
		if strings.Count(sec34.ContentMD, "## 3.4 自上而下分析方法") != 1 {
			t.Fatalf("%s: expected exactly one 3.4 section heading in section content, got:\n%s", stage, sec34.ContentMD)
		}
		for _, needle := range []string{"3.5 导言正文。", "### 3.5.1 移进-归约分析", "3.5.1 细节正文。"} {
			if !strings.Contains(sec35.ContentMD, needle) {
				t.Fatalf("%s: 3.5 section content missing %q:\n%s", stage, needle, sec35.ContentMD)
			}
		}

		sec5 := sectionsUnder("第5章 语义分析")
		want5 := []string{"5.1 属性文法", "5.2 语法制导翻译", "5.3 赋值语句的翻译", "5.4 布尔表达式的翻译", "5.5 控制语句的翻译"}
		if got := titlesOf(sec5); strings.Join(got, "|") != strings.Join(want5, "|") {
			t.Fatalf("%s: chapter 5 sections = %v, want %v", stage, got, want5)
		}
		for _, sec := range sec5 {
			if sec.Title == "5.3 赋值语句的翻译" {
				if !strings.Contains(sec.ContentMD, "5.3.1 赋值语句正文。") || !strings.Contains(sec.ContentMD, "### 5.3.1 简单赋值语句的翻译") {
					t.Fatalf("%s: 5.3 subsection content lost:\n%s", stage, sec.ContentMD)
				}
			}
		}
	}
	assertCompilerOutline("import")

	sourcePath := filepath.Join(st.CourseMaterialsDir(res.Course.DirName), "source.md")
	sourceBytes, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatalf("read source.md: %v", err)
	}
	sourceMD := string(sourceBytes)
	if !strings.Contains(sourceMD, "# 第5章 语义分析\n") {
		t.Fatalf("source.md should contain normalized chapter heading 第5章 语义分析:\n%s", sourceMD)
	}
	for _, line := range strings.Split(sourceMD, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "# 3.4 ") || strings.HasPrefix(trimmed, "# 3.5 ") || strings.HasPrefix(trimmed, "# 5.3 ") || strings.HasPrefix(trimmed, "# 5.4 ") || strings.HasPrefix(trimmed, "# 5.5 ") {
			t.Fatalf("source.md must not contain top-level numbered section headings, found %q:\n%s", trimmed, sourceMD)
		}
	}

	beforeNodes, err := st.ListNodes(ctx, res.Course.ID)
	if err != nil {
		t.Fatalf("ListNodes before rescan: %v", err)
	}
	if _, err := pipe.RescanCourseFiles(ctx, RescanRequest{
		CourseID:        res.Course.ID,
		OnlyFallback:    false,
		PreferredEngine: EngineBuiltin,
	}, nil); err != nil {
		t.Fatalf("RescanCourseFiles: %v", err)
	}
	afterNodes, err := st.ListNodes(ctx, res.Course.ID)
	if err != nil {
		t.Fatalf("ListNodes after rescan: %v", err)
	}
	if len(afterNodes) != len(beforeNodes) {
		t.Fatalf("rescan changed node count: before=%d after=%d", len(beforeNodes), len(afterNodes))
	}
	assertCompilerOutline("rescan")
}
