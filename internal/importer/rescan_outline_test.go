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
			"3.5.2 SLR(1) 分析",
			"",
			"3.5.2 细节正文。",
			"",
			"3.5.3 LALR(1) 分析",
			"",
			"3.5.3 细节正文。",
			"",
			"3.5.4 LR(1) 分析",
			"",
			"3.5.4 细节正文。",
			"",
			"3.5.5 二义性文法的处理",
			"",
			"3.5.5 细节正文。",
			"",
			"3.5.6 自下而上分析的错误处理",
			"",
			"3.5.6 细节正文。",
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
		"5.3 赋值语句的翻译.md": strings.Join([]string{
			"# 5.3 赋值语句的翻译",
			"",
			"## 5.3.1 简单赋值语句的翻译",
			"",
			"5.3.1 赋值语句正文。",
			"",
			"## 5.3.2 含数组引用的赋值语句",
			"",
			"5.3.2 数组引用正文。",
			"",
			"## 5.3.3 赋值语句的翻译（续）",
			"",
			"5.3.3 续正文。",
			"",
		}, "\n"),
		"5.4 布尔表达式的翻译.md": strings.Join([]string{
			"# 5.4 布尔表达式的翻译",
			"",
			"5.4 正文。",
			"",
			"## 5.4.1 布尔表达式的翻译方法",
			"",
			"5.4.1 布尔方法正文。",
			"",
			"## 5.4.2 短路代码的翻译",
			"",
			"5.4.2 短路代码正文。",
			"",
		}, "\n"),
		"5.5 控制语句的翻译.md": strings.Join([]string{
			"# 5.5 控制语句的翻译",
			"",
			"5.5 正文。",
			"",
			"## 5.5.1 条件语句的翻译",
			"",
			"5.5.1 条件语句正文。",
			"",
			"## 5.5.2 循环语句的翻译",
			"",
			"5.5.2 循环语句正文。",
			"",
			"## 5.5.3 跳转语句的翻译",
			"",
			"5.5.3 跳转语句正文。",
			"",
			"## 5.5.4 过程调用的翻译",
			"",
			"5.5.4 过程调用正文。",
			"",
		}, "\n"),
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
		for _, needle := range []string{
			"3.5 导言正文。",
			"### 3.5.1 移进-归约分析", "3.5.1 细节正文。",
			"### 3.5.2 SLR(1) 分析", "3.5.2 细节正文。",
			"### 3.5.3 LALR(1) 分析", "3.5.3 细节正文。",
			"### 3.5.4 LR(1) 分析", "3.5.4 细节正文。",
			"### 3.5.5 二义性文法的处理", "3.5.5 细节正文。",
			"### 3.5.6 自下而上分析的错误处理", "3.5.6 细节正文。",
		} {
			if !strings.Contains(sec35.ContentMD, needle) {
				t.Fatalf("%s: 3.5 section content missing %q:\n%s", stage, needle, sec35.ContentMD)
			}
		}
		for _, heading := range []string{
			"### 3.5.1 移进-归约分析", "### 3.5.2 SLR(1) 分析", "### 3.5.3 LALR(1) 分析",
			"### 3.5.4 LR(1) 分析", "### 3.5.5 二义性文法的处理", "### 3.5.6 自下而上分析的错误处理",
		} {
			if got := strings.Count(sec35.ContentMD, heading); got != 1 {
				t.Fatalf("%s: 3.5 heading %q count = %d, want 1:\n%s", stage, heading, got, sec35.ContentMD)
			}
		}

		sec5 := sectionsUnder("第5章 语义分析")
		want5 := []string{"5.1 属性文法", "5.2 语法制导翻译", "5.3 赋值语句的翻译", "5.4 布尔表达式的翻译", "5.5 控制语句的翻译"}
		if got := titlesOf(sec5); strings.Join(got, "|") != strings.Join(want5, "|") {
			t.Fatalf("%s: chapter 5 sections = %v, want %v", stage, got, want5)
		}
		for _, sec := range sec5 {
			switch sec.Title {
			case "5.3 赋值语句的翻译":
				for _, needle := range []string{
					"### 5.3.1 简单赋值语句的翻译", "5.3.1 赋值语句正文。",
					"### 5.3.2 含数组引用的赋值语句", "5.3.2 数组引用正文。",
					"### 5.3.3 赋值语句的翻译（续）", "5.3.3 续正文。",
				} {
					if !strings.Contains(sec.ContentMD, needle) {
						t.Fatalf("%s: 5.3 content missing %q:\n%s", stage, needle, sec.ContentMD)
					}
				}
			case "5.4 布尔表达式的翻译":
				for _, needle := range []string{
					"### 5.4.1 布尔表达式的翻译方法", "5.4.1 布尔方法正文。",
					"### 5.4.2 短路代码的翻译", "5.4.2 短路代码正文。",
				} {
					if !strings.Contains(sec.ContentMD, needle) {
						t.Fatalf("%s: 5.4 content missing %q:\n%s", stage, needle, sec.ContentMD)
					}
				}
			case "5.5 控制语句的翻译":
				for _, needle := range []string{
					"### 5.5.1 条件语句的翻译", "5.5.1 条件语句正文。",
					"### 5.5.2 循环语句的翻译", "5.5.2 循环语句正文。",
					"### 5.5.3 跳转语句的翻译", "5.5.3 跳转语句正文。",
					"### 5.5.4 过程调用的翻译", "5.5.4 过程调用正文。",
				} {
					if !strings.Contains(sec.ContentMD, needle) {
						t.Fatalf("%s: 5.5 content missing %q:\n%s", stage, needle, sec.ContentMD)
					}
				}
			}
		}
		assertNoImporterSubsectionNodes(t, stage, nodes)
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
		if strings.HasPrefix(trimmed, "# ") {
			if info, ok := ParseSectionNumber(strings.TrimSpace(strings.TrimPrefix(trimmed, "# "))); ok && info.Depth > 2 {
				t.Fatalf("source.md must not contain top-level N.M.K heading, found %q:\n%s", trimmed, sourceMD)
			}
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

func assertNoImporterSubsectionNodes(t *testing.T, stage string, nodes []model.Node) {
	t.Helper()
	for _, n := range nodes {
		if n.Kind != model.NodeKindSection && n.Kind != model.NodeKindChapter {
			continue
		}
		if info, ok := ParseSectionNumber(strings.TrimSpace(n.Title)); ok && info.Depth > 2 {
			t.Fatalf("%s: subsection %q exists as a %s node (%s)", stage, n.Title, n.Kind, n.ID)
		}
	}
}

func assertImporterContainsOnce(t *testing.T, stage, label, content, needle string) {
	t.Helper()
	if got := strings.Count(content, needle); got != 1 {
		t.Fatalf("%s: %s count(%q) = %d, want 1:\n%s", stage, label, needle, got, content)
	}
}

func TestImportStandaloneSubsectionFilesSynthesizeParentSection(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()

	srcDir := t.TempDir()
	files := map[string]string{
		"第3章 语法分析.md": strings.Join([]string{
			"# 第3章 语法分析",
			"",
			"## 3.1 文法与形式语言",
			"",
			"3.1 正文。",
			"",
			"## 3.2 语法分析方法概述",
			"",
			"3.2 正文。",
			"",
			"## 3.3 自上而下分析",
			"",
			"3.3 正文。",
			"",
		}, "\n"),
		"3.4.1 LL(1)分析法.md": "# 3.4.1 LL(1)分析法\n\n3.4.1 独立文件正文。\n",
		"3.4.2 递归下降分析.md":   "# 3.4.2 递归下降分析\n\n3.4.2 独立文件正文。\n",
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
		CourseTitle:     "编译原理-独立小节文件",
		FilePaths:       paths,
		PreferredEngine: EngineBuiltin,
	}, nil)
	if err != nil {
		t.Fatalf("ImportFiles: %v", err)
	}

	check := func(stage string) {
		t.Helper()
		nodes, listErr := st.ListNodes(ctx, res.Course.ID)
		if listErr != nil {
			t.Fatalf("%s: ListNodes: %v", stage, listErr)
		}
		assertNoImporterSubsectionNodes(t, stage, nodes)
		var chapters, sections []model.Node
		for _, n := range nodes {
			switch n.Kind {
			case model.NodeKindChapter:
				chapters = append(chapters, n)
			case model.NodeKindSection:
				sections = append(sections, n)
			}
		}
		if len(chapters) != 1 || chapters[0].Title != "第3章 语法分析" {
			t.Fatalf("%s: chapters = %+v, want single 第3章 语法分析", stage, chapters)
		}
		sort.SliceStable(sections, func(i, j int) bool { return sections[i].OrderIndex < sections[j].OrderIndex })
		wantTitles := []string{"3.1 文法与形式语言", "3.2 语法分析方法概述", "3.3 自上而下分析", "3.4"}
		if len(sections) != len(wantTitles) {
			t.Fatalf("%s: sections = %+v, want titles %v", stage, sections, wantTitles)
		}
		for i, want := range wantTitles {
			if !strings.HasPrefix(sections[i].Title, want) {
				t.Fatalf("%s: section[%d] title = %q, want prefix %q", stage, i, sections[i].Title, want)
			}
			if sections[i].ParentID != chapters[0].ID {
				t.Fatalf("%s: section %q parent = %q, want chapter %q", stage, sections[i].Title, sections[i].ParentID, chapters[0].ID)
			}
		}
		sec34 := sections[3]
		for _, needle := range []string{
			"## 3.4",
			"### 3.4.1 LL(1)分析法", "3.4.1 独立文件正文。",
			"### 3.4.2 递归下降分析", "3.4.2 独立文件正文。",
		} {
			if !strings.Contains(sec34.ContentMD, needle) {
				t.Fatalf("%s: synthesized 3.4 content missing %q:\n%s", stage, needle, sec34.ContentMD)
			}
		}
		assertImporterContainsOnce(t, stage, "3.4.1", sec34.ContentMD, "### 3.4.1 LL(1)分析法")
		assertImporterContainsOnce(t, stage, "3.4.2", sec34.ContentMD, "### 3.4.2 递归下降分析")
	}
	check("import-standalone-subsection")

	// Full rescan must rebuild to the same hierarchy and never create N.M.K sibling sections.
	if _, err := pipe.RescanCourseFiles(ctx, RescanRequest{
		CourseID:        res.Course.ID,
		OnlyFallback:    false,
		PreferredEngine: EngineBuiltin,
	}, nil); err != nil {
		t.Fatalf("RescanCourseFiles: %v", err)
	}
	check("rescan-standalone-subsection")
}

func mustCreateImporterTestNode(t *testing.T, st *store.Store, n model.Node) {
	t.Helper()
	n.TrunkAncestorID = n.ID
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
		t.Fatalf("create legacy node %s (%s): %v", n.ID, n.Title, err)
	}
}

// TestRescanMigratesLegacyFlattenedSubsections covers Case B in the importer package: a course
// whose database already contains flattened sibling N.M.K section nodes is rebuilt from raw files,
// folding the subsections into their N.M parents and migrating all attached user data before the
// obsolete node rows are deleted.
func TestRescanMigratesLegacyFlattenedSubsections(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()

	const courseID = "legacy-flat-rescan"
	course := model.Course{ID: courseID, Title: "编译原理-旧扁平大纲", DirName: courseID}
	if err := st.CreateCourse(ctx, course); err != nil {
		t.Fatalf("CreateCourse: %v", err)
	}
	rawDir := st.CourseRawDir(course.DirName)
	rawFiles := map[string]string{
		"第3章 语法分析.md": strings.Join([]string{
			"# 第3章 语法分析", "", "章导言。", "",
			"## 3.1 文法与形式语言", "", "3.1 正文。", "",
			"## 3.2 语法分析方法概述", "", "3.2 正文。", "",
			"## 3.3 自上而下分析", "", "3.3 正文。", "",
		}, "\n"),
		"3.4 自上而下分析方法.md": strings.Join([]string{
			"# 3.4 自上而下分析方法", "", "3.4 正文。", "",
			"## 3.4.1 LL(1) 分析法", "", "3.4.1 正文。", "",
			"## 3.4.2 递归下降分析", "", "3.4.2 正文。", "",
		}, "\n"),
		"3.5 自下而上分析方法.md": strings.Join([]string{
			"# 3.5 自下而上分析方法", "", "3.5 正文。", "",
			"## 3.5.2 SLR(1) 分析", "", "3.5.2 正文。", "",
			"## 3.5.3 LALR(1) 分析", "", "3.5.3 正文。", "",
			"## 3.5.4 LR(1) 分析", "", "3.5.4 正文。", "",
			"## 3.5.5 二义性文法的处理", "", "3.5.5 正文。", "",
			"## 3.5.6 自下而上分析的错误处理", "", "3.5.6 正文。", "",
		}, "\n"),
		"第5章 语义分析（1）：属性文法和语法制导翻译.md": strings.Join([]string{
			"# 第5章 语义分析（1）：属性文法和语法制导翻译", "", "章导言。", "",
			"## 5.1 属性文法", "", "5.1 正文。", "",
			"## 5.2 语法制导翻译", "", "5.2 正文。", "",
		}, "\n"),
		"5.3 赋值语句的翻译.md": strings.Join([]string{
			"# 5.3 赋值语句的翻译", "", "5.3 正文。", "",
			"## 5.3.1 简单赋值语句", "", "5.3.1 正文。", "",
			"## 5.3.2 含数组引用的赋值语句", "", "5.3.2 正文。", "",
			"## 5.3.3 赋值语句的翻译（续）", "", "5.3.3 正文。", "",
		}, "\n"),
		"5.4 布尔表达式的翻译.md": strings.Join([]string{
			"# 5.4 布尔表达式的翻译", "", "5.4 正文。", "",
			"## 5.4.1 布尔表达式的翻译方法", "", "5.4.1 正文。", "",
			"## 5.4.2 短路代码的翻译", "", "5.4.2 正文。", "",
		}, "\n"),
		"5.5 控制语句的翻译.md": strings.Join([]string{
			"# 5.5 控制语句的翻译", "", "5.5 正文。", "",
			"## 5.5.1 条件语句的翻译", "", "5.5.1 正文。", "",
			"## 5.5.2 循环语句的翻译", "", "5.5.2 正文。", "",
			"## 5.5.3 跳转语句的翻译", "", "5.5.3 正文。", "",
			"## 5.5.4 过程调用的翻译", "", "5.5.4 正文。", "",
		}, "\n"),
	}
	for name, content := range rawFiles {
		if err := os.WriteFile(filepath.Join(rawDir, name), []byte(content), 0o644); err != nil {
			t.Fatalf("write raw %s: %v", name, err)
		}
	}

	mustCreateImporterTestNode(t, st, model.Node{
		ID: "legacy_root", CourseID: courseID, Kind: model.NodeKindRoot,
		OrderIndex: 0, Title: course.Title, ContentMD: "# " + course.Title + "\n",
	})
	mustCreateImporterTestNode(t, st, model.Node{
		ID: "legacy_ch3", CourseID: courseID, ParentID: "legacy_root", Kind: model.NodeKindChapter,
		OrderIndex: 1, Title: "第3章 语法分析", SourceFile: "第3章 语法分析.md",
		ContentMD: "# 第3章 语法分析\n",
	})
	for i, title := range []string{"3.1 文法与形式语言", "3.2 语法分析方法概述", "3.3 自上而下分析"} {
		id := "legacy_3" + string(rune('1'+i))
		mustCreateImporterTestNode(t, st, model.Node{
			ID: id, CourseID: courseID, ParentID: "legacy_ch3", Kind: model.NodeKindSection,
			OrderIndex: i + 1, Title: title, SourceFile: "第3章 语法分析.md",
			ContentMD: "## " + title + "\n\n正文。",
		})
	}
	mustCreateImporterTestNode(t, st, model.Node{
		ID: "legacy_b34", CourseID: courseID, ParentID: "legacy_ch3", Kind: model.NodeKindSection,
		OrderIndex: 4, Title: "3.4 自上而下分析方法", SourceFile: "3.4 自上而下分析方法.md",
		ContentMD: "## 3.4 自上而下分析方法\n\n3.4 正文。",
	})
	mustCreateImporterTestNode(t, st, model.Node{
		ID: "legacy_b35", CourseID: courseID, ParentID: "legacy_ch3", Kind: model.NodeKindSection,
		OrderIndex: 5, Title: "3.5 自下而上分析方法", SourceFile: "3.5 自下而上分析方法.md",
		ContentMD: "## 3.5 自下而上分析方法\n\n3.5 正文。",
	})
	for i, title := range []string{"3.4.1 LL(1) 分析法", "3.4.2 递归下降分析"} {
		mustCreateImporterTestNode(t, st, model.Node{
			ID: "legacy_s34" + string(rune('1'+i)), CourseID: courseID, ParentID: "legacy_ch3",
			Kind: model.NodeKindSection, OrderIndex: 10 + i, Title: title,
			SourceFile: "3.4 自上而下分析方法.md", ContentMD: "### " + title + "\n\n旧正文。",
		})
	}
	for i, title := range []string{
		"3.5.2 SLR(1) 分析", "3.5.3 LALR(1) 分析", "3.5.4 LR(1) 分析", "3.5.5 二义性文法的处理", "3.5.6 自下而上分析的错误处理",
	} {
		mustCreateImporterTestNode(t, st, model.Node{
			ID: "legacy_s35" + string(rune('2'+i)), CourseID: courseID, ParentID: "legacy_ch3",
			Kind: model.NodeKindSection, OrderIndex: 20 + i, Title: title,
			SourceFile: "3.5 自下而上分析方法.md", ContentMD: "### " + title + "\n\n旧正文。",
		})
	}

	mustCreateImporterTestNode(t, st, model.Node{
		ID: "legacy_ch5", CourseID: courseID, ParentID: "legacy_root", Kind: model.NodeKindChapter,
		OrderIndex: 2, Title: "第5章 语义分析（1）：属性文法和语法制导翻译",
		SourceFile: "第5章 语义分析（1）：属性文法和语法制导翻译.md", ContentMD: "# 第5章\n",
	})
	for i, title := range []string{"5.1 属性文法", "5.2 语法制导翻译"} {
		mustCreateImporterTestNode(t, st, model.Node{
			ID: "legacy_5" + string(rune('1'+i)), CourseID: courseID, ParentID: "legacy_ch5",
			Kind: model.NodeKindSection, OrderIndex: i + 1, Title: title,
			SourceFile: "第5章 语义分析（1）：属性文法和语法制导翻译.md", ContentMD: "## " + title + "\n\n正文。",
		})
	}
	type flatSec struct {
		id, title, file string
	}
	ch5Specs := []flatSec{
		{"legacy_b53", "5.3 赋值语句的翻译", "5.3 赋值语句的翻译.md"},
		{"legacy_b531", "5.3.1 简单赋值语句", "5.3 赋值语句的翻译.md"},
		{"legacy_b532", "5.3.2 含数组引用的赋值语句", "5.3 赋值语句的翻译.md"},
		{"legacy_b533", "5.3.3 赋值语句的翻译（续）", "5.3 赋值语句的翻译.md"},
		{"legacy_b54", "5.4 布尔表达式的翻译", "5.4 布尔表达式的翻译.md"},
		{"legacy_b541", "5.4.1 布尔表达式的翻译方法", "5.4 布尔表达式的翻译.md"},
		{"legacy_b542", "5.4.2 短路代码的翻译", "5.4 布尔表达式的翻译.md"},
		{"legacy_b55", "5.5 控制语句的翻译", "5.5 控制语句的翻译.md"},
		{"legacy_b551", "5.5.1 条件语句的翻译", "5.5 控制语句的翻译.md"},
		{"legacy_b552", "5.5.2 循环语句的翻译", "5.5 控制语句的翻译.md"},
		{"legacy_b553", "5.5.3 跳转语句的翻译", "5.5 控制语句的翻译.md"},
		{"legacy_b554", "5.5.4 过程调用的翻译", "5.5 控制语句的翻译.md"},
	}
	for i, spec := range ch5Specs {
		mustCreateImporterTestNode(t, st, model.Node{
			ID: spec.id, CourseID: courseID, ParentID: "legacy_ch5", Kind: model.NodeKindSection,
			OrderIndex: 3 + i, Title: spec.title, SourceFile: spec.file,
			ContentMD: "### " + spec.title + "\n\n旧正文。",
		})
	}

	// User data attached to flattened sibling legacy_b532 must survive the rebuild.
	if _, err := st.CreateForkNode(ctx, store.CreateForkParams{
		ID: "fork_legacy_b532", CourseID: courseID, ParentID: "legacy_b532",
		Title: "追问：数组引用寻址", OriginType: "node",
	}); err != nil {
		t.Fatalf("CreateForkNode: %v", err)
	}
	if err := st.CreateMessage(ctx, model.Message{
		ID: "msg_legacy_b532", NodeID: "legacy_b532", Role: "assistant", ContentMD: "折叠节点上的消息。",
	}); err != nil {
		t.Fatalf("CreateMessage: %v", err)
	}
	if _, err := st.CreateQuickAsk(ctx, model.QuickAsk{
		ID: "qa_legacy_b532", CourseID: courseID, NodeID: "legacy_b532",
		TargetType: "lesson", TargetID: "legacy_b532",
		QuoteText: "3.5.2 正文。", Question: "数组引用如何翻译？", AnswerMD: "基址加偏移。",
	}); err != nil {
		t.Fatalf("CreateQuickAsk: %v", err)
	}
	if _, err := st.CreateExercise(ctx, model.Exercise{
		ID: "ex_legacy_b532", CourseID: courseID, NodeID: "legacy_b532",
		Origin: "manual", QType: "short_answer", Difficulty: "medium",
		StemMD: "翻译含数组引用的赋值语句。", Status: "pending",
	}); err != nil {
		t.Fatalf("CreateExercise: %v", err)
	}

	pipe := NewPipeline(st, runtimeenv.NewManager(st.RuntimeDir()), nil)
	if _, err := pipe.RescanCourseFiles(ctx, RescanRequest{
		CourseID:        courseID,
		OnlyFallback:    false,
		PreferredEngine: EngineBuiltin,
	}, nil); err != nil {
		t.Fatalf("RescanCourseFiles: %v", err)
	}

	check := func(stage string) {
		t.Helper()
		nodes, listErr := st.ListNodes(ctx, courseID)
		if listErr != nil {
			t.Fatalf("%s: ListNodes: %v", stage, listErr)
		}
		assertNoImporterSubsectionNodes(t, stage, nodes)
		byID := make(map[string]model.Node, len(nodes))
		byTitle := make(map[string]model.Node, len(nodes))
		for _, n := range nodes {
			byID[n.ID] = n
			if n.Kind == model.NodeKindSection {
				byTitle[n.Title] = n
			}
		}
		if got := byID["legacy_ch5"].Title; got != "第5章 语义分析" {
			t.Fatalf("%s: ch5 title = %q, want 第5章 语义分析", stage, got)
		}
		var ch3Sections, ch5Sections []model.Node
		for _, n := range nodes {
			if n.Kind != model.NodeKindSection {
				continue
			}
			if n.ParentID == "legacy_ch3" {
				ch3Sections = append(ch3Sections, n)
			}
			if n.ParentID == "legacy_ch5" {
				ch5Sections = append(ch5Sections, n)
			}
		}
		sort.SliceStable(ch3Sections, func(i, j int) bool { return ch3Sections[i].OrderIndex < ch3Sections[j].OrderIndex })
		sort.SliceStable(ch5Sections, func(i, j int) bool { return ch5Sections[i].OrderIndex < ch5Sections[j].OrderIndex })
		want3 := []string{"3.1", "3.2", "3.3", "3.4", "3.5"}
		if len(ch3Sections) != len(want3) {
			t.Fatalf("%s: chapter 3 sections = %+v, want 5", stage, ch3Sections)
		}
		for i, want := range want3 {
			if !strings.HasPrefix(ch3Sections[i].Title, want) {
				t.Fatalf("%s: chapter 3 section[%d] = %q, want prefix %q", stage, i, ch3Sections[i].Title, want)
			}
		}
		want5 := []string{"5.1", "5.2", "5.3", "5.4", "5.5"}
		if len(ch5Sections) != len(want5) {
			t.Fatalf("%s: chapter 5 sections = %+v, want 5", stage, ch5Sections)
		}
		for i, want := range want5 {
			if !strings.HasPrefix(ch5Sections[i].Title, want) {
				t.Fatalf("%s: chapter 5 section[%d] = %q, want prefix %q", stage, i, ch5Sections[i].Title, want)
			}
		}
		sec34 := byTitle["3.4 自上而下分析方法"]
		for _, needle := range []string{
			"3.4 正文。",
			"### 3.4.1 LL(1) 分析法", "3.4.1 正文。",
			"### 3.4.2 递归下降分析", "3.4.2 正文。",
		} {
			if !strings.Contains(sec34.ContentMD, needle) {
				t.Fatalf("%s: 3.4 content missing %q:\n%s", stage, needle, sec34.ContentMD)
			}
		}
		sec35 := byTitle["3.5 自下而上分析方法"]
		for _, needle := range []string{
			"### 3.5.2 SLR(1) 分析", "3.5.2 正文。",
			"### 3.5.3 LALR(1) 分析", "3.5.3 正文。",
			"### 3.5.4 LR(1) 分析", "3.5.4 正文。",
			"### 3.5.5 二义性文法的处理", "3.5.5 正文。",
			"### 3.5.6 自下而上分析的错误处理", "3.5.6 正文。",
		} {
			if !strings.Contains(sec35.ContentMD, needle) {
				t.Fatalf("%s: 3.5 content missing %q:\n%s", stage, needle, sec35.ContentMD)
			}
		}
		sec53 := byTitle["5.3 赋值语句的翻译"]
		for _, needle := range []string{
			"### 5.3.1 简单赋值语句", "5.3.1 正文。",
			"### 5.3.2 含数组引用的赋值语句", "5.3.2 正文。",
			"### 5.3.3 赋值语句的翻译（续）", "5.3.3 正文。",
		} {
			if !strings.Contains(sec53.ContentMD, needle) {
				t.Fatalf("%s: 5.3 content missing %q:\n%s", stage, needle, sec53.ContentMD)
			}
		}
		sec54 := byTitle["5.4 布尔表达式的翻译"]
		for _, needle := range []string{"### 5.4.1 布尔表达式的翻译方法", "### 5.4.2 短路代码的翻译"} {
			if !strings.Contains(sec54.ContentMD, needle) {
				t.Fatalf("%s: 5.4 content missing %q:\n%s", stage, needle, sec54.ContentMD)
			}
		}
		sec55 := byTitle["5.5 控制语句的翻译"]
		for _, needle := range []string{
			"### 5.5.1 条件语句的翻译", "### 5.5.2 循环语句的翻译",
			"### 5.5.3 跳转语句的翻译", "### 5.5.4 过程调用的翻译",
		} {
			if !strings.Contains(sec55.ContentMD, needle) {
				t.Fatalf("%s: 5.5 content missing %q:\n%s", stage, needle, sec55.ContentMD)
			}
		}
		for _, oldID := range []string{"legacy_b532", "legacy_s341", "legacy_s342", "legacy_s352"} {
			if _, exists := byID[oldID]; exists {
				t.Fatalf("%s: obsolete flattened section %s still exists", stage, oldID)
			}
		}

		// User data migrated from legacy_b532 to the surviving 5.3 section (reused legacy_b53 ID).
		fork, getErr := st.GetNode(ctx, "fork_legacy_b532")
		if getErr != nil {
			t.Fatalf("%s: get fork: %v", stage, getErr)
		}
		if fork.ParentID != sec53.ID || fork.TrunkAncestorID != sec53.ID {
			t.Fatalf("%s: fork = (parent=%q trunk=%q), want both %q", stage, fork.ParentID, fork.TrunkAncestorID, sec53.ID)
		}
		msgs, msgErr := st.ListMessages(ctx, sec53.ID)
		if msgErr != nil || len(msgs) != 1 || msgs[0].ID != "msg_legacy_b532" {
			t.Fatalf("%s: messages on 5.3 = %+v (err=%v), want migrated msg_legacy_b532", stage, msgs, msgErr)
		}
		asks, askErr := st.ListQuickAsks(ctx, sec53.ID)
		if askErr != nil || len(asks) != 1 || asks[0].ID != "qa_legacy_b532" || asks[0].NodeID != sec53.ID || asks[0].TargetID != sec53.ID {
			t.Fatalf("%s: quick asks on 5.3 = %+v (err=%v), want migrated qa_legacy_b532", stage, asks, askErr)
		}
		exercises, exErr := st.ListExercises(ctx, courseID, sec53.ID)
		if exErr != nil || len(exercises) != 1 || exercises[0].ID != "ex_legacy_b532" || exercises[0].NodeID != sec53.ID {
			t.Fatalf("%s: exercises on 5.3 = %+v (err=%v), want migrated ex_legacy_b532", stage, exercises, exErr)
		}
	}
	check("rescan-migrate-case-b")

	beforeNodes, err := st.ListNodes(ctx, courseID)
	if err != nil {
		t.Fatalf("ListNodes before second rescan: %v", err)
	}
	if _, err := pipe.RescanCourseFiles(ctx, RescanRequest{
		CourseID:        courseID,
		OnlyFallback:    false,
		PreferredEngine: EngineBuiltin,
	}, nil); err != nil {
		t.Fatalf("second RescanCourseFiles: %v", err)
	}
	afterNodes, err := st.ListNodes(ctx, courseID)
	if err != nil {
		t.Fatalf("ListNodes after second rescan: %v", err)
	}
	if len(afterNodes) != len(beforeNodes) {
		t.Fatalf("second rescan changed node count: before=%d after=%d", len(beforeNodes), len(afterNodes))
	}
	check("rescan-migrate-case-b-second")
}
