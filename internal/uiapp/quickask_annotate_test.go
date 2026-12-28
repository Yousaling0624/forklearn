package uiapp_test

import (
	"strings"
	"testing"

	"forklearn/internal/model"
	"forklearn/internal/uiapp"
)

func TestAnnotateQuickAsksSingleAndMultipleOccurrences(t *testing.T) {
	md := "前文介绍注意力权重。\n\n第二段：缩放点积后经 Softmax 归一化得到注意力权重，用于加权求和。\n\n第三段再谈注意力权重。"
	plain := uiapp.MarkdownToPlainText(md)
	runes := []rune(plain)
	phrase := []rune("注意力权重")
	var positions []int
	for i := 0; i+len(phrase) <= len(runes); i++ {
		if string(runes[i:i+len(phrase)]) == "注意力权重" {
			positions = append(positions, i)
		}
	}
	if len(positions) != 3 {
		t.Fatalf("expected 3 occurrences, got %d", len(positions))
	}
	anchor2 := uiapp.ComputeQuoteAnchor(plain, "注意力权重", positions[1])
	if anchor2.Occurrence != 2 {
		t.Fatalf("expected occurrence 2, got %d", anchor2.Occurrence)
	}

	out := uiapp.AnnotateQuickAsksInMarkdown(md, []model.QuickAsk{{
		ID:         "qa_second",
		QuoteText:  anchor2.QuoteText,
		PrefixText: anchor2.PrefixText,
		SuffixText: anchor2.SuffixText,
		Occurrence: anchor2.Occurrence,
	}})
	if strings.Count(out, "quickask://") != 1 {
		t.Fatalf("expected exactly one annotation, got %q", out)
	}
	if !strings.Contains(out, "[<mark>注意力权重</mark>](quickask://qa_second)") {
		t.Fatalf("expected mark link for second occurrence, got %q", out)
	}
	if strings.Count(out, "<mark>") != 1 {
		t.Fatalf("expected exactly one highlighted span, got %q", out)
	}
	// Plain text (used by selection anchor extraction) must stay identical.
	if got, want := uiapp.MarkdownToPlainText(out), uiapp.MarkdownToPlainText(md); got != want {
		t.Fatalf("annotated plain text diverged:\n got=%q\nwant=%q", got, want)
	}

	// Two QAs on different occurrences produce two distinct links.
	anchor1 := uiapp.ComputeQuoteAnchor(plain, "注意力权重", positions[0])
	anchor3 := uiapp.ComputeQuoteAnchor(plain, "注意力权重", positions[2])
	out2 := uiapp.AnnotateQuickAsksInMarkdown(md, []model.QuickAsk{
		{ID: "qa_one", QuoteText: anchor1.QuoteText, PrefixText: anchor1.PrefixText, SuffixText: anchor1.SuffixText, Occurrence: anchor1.Occurrence},
		{ID: "qa_three", QuoteText: anchor3.QuoteText, PrefixText: anchor3.PrefixText, SuffixText: anchor3.SuffixText, Occurrence: anchor3.Occurrence},
	})
	if !strings.Contains(out2, "quickask://qa_one") || !strings.Contains(out2, "quickask://qa_three") {
		t.Fatalf("expected both occurrence links, got %q", out2)
	}
	if strings.Contains(out2, "quickask://qa_second") {
		t.Fatalf("unexpected stale id in %q", out2)
	}
	if strings.Count(out2, "<mark>") != 2 {
		t.Fatalf("expected two highlighted spans, got %q", out2)
	}
}

func TestAnnotateQuickAsksGroupsSameQuoteIntoOneLink(t *testing.T) {
	md := "缩放点积注意力使用 Softmax 得到权重分布。"
	out := uiapp.AnnotateQuickAsksInMarkdown(md, []model.QuickAsk{
		{ID: "qa_first", QuoteText: "Softmax", Occurrence: 1},
		{ID: "qa_second", QuoteText: "Softmax", Occurrence: 1},
	})
	if strings.Count(out, "quickask://") != 1 {
		t.Fatalf("expected overlapping QAs grouped into one link, got %q", out)
	}
	if !strings.Contains(out, "[<mark>Softmax</mark>](quickask://qa_first)") {
		t.Fatalf("expected first QA as primary link id, got %q", out)
	}
}

func TestAnnotateQuickAsksSkipsNonProseContexts(t *testing.T) {
	cases := []struct {
		name string
		md   string
	}{
		{"inline code", "说明 `目标词` 结束。"},
		{"fenced code", "```go\n目标词 := 1\n```\n"},
		{"inline math", "公式 $目标词$ 结束。"},
		{"display math", "$$\n目标词\n$$\n"},
		{"link text", "参见 [目标词](https://example.com/page)。"},
		{"image alt", "图示 ![目标词](assets/fig.png)。"},
		{"html tag", "文本 <span title=\"目标词\">标签</span> 结束。"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := uiapp.AnnotateQuickAsksInMarkdown(tc.md, []model.QuickAsk{{
				ID:         "qa_skip",
				QuoteText:  "目标词",
				Occurrence: 1,
			}})
			if strings.Contains(out, "quickask://") || strings.Contains(out, "<mark>") {
				t.Fatalf("expected %s to stay unannotated, got %q", tc.name, out)
			}
		})
	}

	// Prose before a code block still gets annotated.
	mixed := "正文的目标词说明。\n\n`目标词` 是行内代码。\n"
	out := uiapp.AnnotateQuickAsksInMarkdown(mixed, []model.QuickAsk{{
		ID:         "qa_prose",
		QuoteText:  "目标词",
		Occurrence: 1,
	}})
	if strings.Count(out, "quickask://") != 1 || !strings.Contains(out, "[<mark>目标词</mark>](quickask://qa_prose)") {
		t.Fatalf("expected only prose occurrence annotated, got %q", out)
	}
	if !strings.Contains(out, "`目标词`") {
		t.Fatalf("inline code must remain intact, got %q", out)
	}
}

func TestAnnotateQuickAsksRejectsLinkBreakingQuotes(t *testing.T) {
	if out := uiapp.AnnotateQuickAsksInMarkdown("正文 a[b]c 结束。", []model.QuickAsk{{
		ID:         "qa_bracket",
		QuoteText:  "a[b]c",
		Occurrence: 1,
	}}); strings.Contains(out, "quickask://") {
		t.Fatalf("quote with brackets must be skipped, got %q", out)
	}
	if out := uiapp.AnnotateQuickAsksInMarkdown("第一行\n第二行", []model.QuickAsk{{
		ID:         "qa_newline",
		QuoteText:  "第一行\n第二行",
		Occurrence: 1,
	}}); strings.Contains(out, "quickask://") {
		t.Fatalf("quote with newline must be skipped, got %q", out)
	}
	if out := uiapp.AnnotateQuickAsksInMarkdown("正文内容", []model.QuickAsk{{
		ID:         "bad id!",
		QuoteText:  "内容",
		Occurrence: 1,
	}}); strings.Contains(out, "quickask://") {
		t.Fatalf("unsafe QA id must be skipped, got %q", out)
	}
}

func TestAnnotateQuickAsksPreservesHeadingsAndFormatting(t *testing.T) {
	md := "### 缩放点积注意力\n\n- **Softmax** 将分数归一化。\n"
	out := uiapp.AnnotateQuickAsksInMarkdown(md, []model.QuickAsk{{
		ID:         "qa_bold",
		QuoteText:  "Softmax",
		Occurrence: 1,
	}})
	if !strings.Contains(out, "### 缩放点积注意力") {
		t.Fatalf("heading must be preserved, got %q", out)
	}
	if !strings.Contains(out, "**[<mark>Softmax</mark>](quickask://qa_bold)**") {
		t.Fatalf("expected bold text annotated inside emphasis, got %q", out)
	}
	if got, want := uiapp.MarkdownToPlainText(out), uiapp.MarkdownToPlainText(md); got != want {
		t.Fatalf("plain text mismatch:\n got=%q\nwant=%q", got, want)
	}
}
