package ingest

import "testing"

func TestExtractOutline(t *testing.T) {
	md := "# 第一章 词法分析\n\n介绍正则与 DFA。\n\n```bash\n# 代码块里的注释不应切分章节\n```\n\n## 1.1 有限自动机\n\nNFA 到 DFA 的子集构造法。\n"
	sections := ExtractOutline(md, "默认标题")
	if len(sections) != 2 {
		t.Fatalf("expected 2 sections, got %d", len(sections))
	}
	if sections[0].Title != "第一章 词法分析" || sections[0].OrderIndex != 1 {
		t.Fatalf("unexpected first section: %+v", sections[0])
	}
	if sections[1].Title != "1.1 有限自动机" || sections[1].OrderIndex != 2 {
		t.Fatalf("unexpected second section: %+v", sections[1])
	}
}
