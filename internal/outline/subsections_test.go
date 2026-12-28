package outline

import (
	"strings"
	"testing"
)

func TestFoldSubsectionContentDoesNotDuplicateNormalizedParentBody(t *testing.T) {
	parent := strings.Join([]string{
		"# 3.4 自上而下分析方法",
		"",
		"引言。",
		"",
		"### 3.4.1 LL(1)分析法",
		"",
		"正文开头。",
		"",
		"### LL(1)分析器的逻辑结构",
		"",
		"结构正文。",
		"",
		"### LL(1)分析表的构造",
		"",
		"分析表正文。",
		"",
		"### 3.4.2 递归下降分析法",
		"",
		"递归正文。",
	}, "\n")
	child := strings.Join([]string{
		"## 3.4.1 LL(1)分析法",
		"",
		"正文开头。",
		"",
		"### LL(1)分析器的逻辑结构",
		"",
		"结构正文。",
		"",
		"### LL(1)分析表的构造",
		"",
		"分析表正文。",
	}, "\n")

	got := FoldSubsectionContent(parent, "3.4.1 LL(1)分析法", child)
	if got != parent {
		t.Fatalf("fold changed parent with already-present body:\n--- got ---\n%s\n--- want ---\n%s", got, parent)
	}
}

func TestFoldSubsectionContentDoesNotDuplicateRawParentBody(t *testing.T) {
	rawParent := strings.Join([]string{
		"# 3.4 自上而下分析方法",
		"",
		"引言。",
		"",
		"## 3.4.1 LL(1)分析法",
		"",
		"正文开头。",
		"",
		"### LL(1)分析器的逻辑结构",
		"",
		"结构正文。",
		"",
		"## 3.4.2 递归下降分析法",
		"",
		"递归正文。",
	}, "\n")
	child := strings.Join([]string{
		"## 3.4.1 LL(1)分析法",
		"",
		"正文开头。",
		"",
		"### LL(1)分析器的逻辑结构",
		"",
		"结构正文。",
	}, "\n")

	got := FoldSubsectionContent(rawParent, "3.4.1 LL(1)分析法", child)
	want := NormalizeSubsectionHeadings(rawParent)
	if got != want {
		t.Fatalf("fold changed raw parent with already-present body:\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
	if strings.Count(got, "正文开头。") != 1 || strings.Count(got, "结构正文。") != 1 {
		t.Fatalf("body duplicated after fold:\n%s", got)
	}
}

func TestFoldSubsectionContentAppendsMissingSubsectionOnce(t *testing.T) {
	parent := "# 4.1 后缀式\n\n简介。"
	child := "## 4.1.1 后缀式定义\n\n正文 A。\n\n### 例子\n\n例子正文 B。"

	first := FoldSubsectionContent(parent, "4.1.1 后缀式定义", child)
	for _, needle := range []string{"### 4.1.1 后缀式定义", "正文 A。", "例子正文 B。"} {
		if got := strings.Count(first, needle); got != 1 {
			t.Fatalf("count(%q) = %d, want 1\n%s", needle, got, first)
		}
	}
	second := FoldSubsectionContent(first, "4.1.1 后缀式定义", child)
	if second != first {
		t.Fatalf("fold is not idempotent:\n--- first ---\n%s\n--- second ---\n%s", first, second)
	}
}

func TestFoldSubsectionContentFillsEmptyNormalizedHeading(t *testing.T) {
	parent := strings.Join([]string{
		"# 4.2 三地址代码",
		"",
		"### 4.2.1 三地址指令",
		"",
		"### 4.2.2 三地址代码表示",
		"",
		"表示正文。",
	}, "\n")
	child := strings.Join([]string{
		"## 4.2.1 三地址指令",
		"",
		"指令正文。",
		"",
		"### 指令类型",
		"",
		"类型正文。",
	}, "\n")

	got := FoldSubsectionContent(parent, "4.2.1 三地址指令", child)
	for _, needle := range []string{"### 4.2.1 三地址指令", "指令正文。", "类型正文。", "### 4.2.2 三地址代码表示", "表示正文。"} {
		if count := strings.Count(got, needle); count != 1 {
			t.Fatalf("count(%q) = %d, want 1\n%s", needle, count, got)
		}
	}
	if strings.Index(got, "类型正文。") > strings.Index(got, "### 4.2.2 三地址代码表示") {
		t.Fatalf("folded body inserted after sibling heading:\n%s", got)
	}
	if second := FoldSubsectionContent(got, "4.2.1 三地址指令", child); second != got {
		t.Fatalf("fold is not idempotent:\n--- first ---\n%s\n--- second ---\n%s", got, second)
	}
}

func TestFoldSubsectionContentStopsAtLowerLevelHeading(t *testing.T) {
	parent := strings.Join([]string{
		"# 5.5 控制语句的翻译",
		"",
		"### 5.5.3 while-do 语句",
		"",
		"循环正文。",
		"",
		"## 例 5.19",
		"",
		"例题正文。",
		"",
		"### 5.5.4 使用回填技术一遍扫描翻译控制流语句",
		"",
		"回填正文。",
	}, "\n")
	child := "## 5.5.3 while-do 语句\n\n循环正文。"

	got := FoldSubsectionContent(parent, "5.5.3 while-do 语句", child)
	if got != parent {
		t.Fatalf("fold changed parent with already-present body:\n--- got ---\n%s\n--- want ---\n%s", got, parent)
	}

	missing := "## 5.5.3 while-do 语句\n\n新的循环正文。"
	got2 := FoldSubsectionContent(parent, "5.5.3 while-do 语句", missing)
	if count := strings.Count(got2, "新的循环正文。"); count != 1 {
		t.Fatalf("count(new body) = %d, want 1\n%s", count, got2)
	}
	if strings.Index(got2, "新的循环正文。") > strings.Index(got2, "## 例 5.19") {
		t.Fatalf("folded body inserted after lower-level heading:\n%s", got2)
	}
}
