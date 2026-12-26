package importer

import (
	"bytes"
	"compress/zlib"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func compressFlate(t *testing.T, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zlib.NewWriter(&buf)
	if _, err := zw.Write(data); err != nil {
		t.Fatalf("zlib write: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zlib close: %v", err)
	}
	return buf.Bytes()
}

func TestParsePDFBuiltinDecodesToUnicodeCMapChinese(t *testing.T) {
	// CMap mapping CIDs to Chinese characters:
	// <0001> -> 词 (U+8BCD)
	// <0002> -> 法 (U+6CD5)
	// <0003> -> 分 (U+5206)
	// <0004> -> 析 (U+6790)
	// Range <0010>-<0011> -> 编 (U+7F16), 译 (U+8BD1) via array form
	cmapSrc := `/CIDInit /ProcSet findresource begin
12 dict begin
begincmap
1 begincodespacerange
<0000> <FFFF>
endcodespacerange
4 beginbfchar
<0001> <8BCD>
<0002> <6CD5>
<0003> <5206>
<0004> <6790>
endbfchar
1 beginbfrange
<0010> <0011> [<7F16> <8BD1>]
endbfrange
endcmap`

	contentSrc := `BT
/F1 12 Tf
<00100011> Tj
<0001000200030004> Tj
ET`

	cmapZ := compressFlate(t, []byte(cmapSrc))
	contentZ := compressFlate(t, []byte(contentSrc))

	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.4\n")
	pdf.WriteString("1 0 obj\n<< /Filter /FlateDecode >>\nstream\n")
	pdf.Write(cmapZ)
	pdf.WriteString("\nendstream\nendobj\n")
	pdf.WriteString("2 0 obj\n<< /Filter /FlateDecode >>\nstream\n")
	pdf.Write(contentZ)
	pdf.WriteString("\nendstream\nendobj\n%%EOF\n")

	pdfPath := filepath.Join(t.TempDir(), "chapter2.pdf")
	if err := os.WriteFile(pdfPath, pdf.Bytes(), 0o644); err != nil {
		t.Fatalf("write pdf: %v", err)
	}

	got, err := ParsePDFBuiltin(pdfPath)
	if err != nil {
		t.Fatalf("ParsePDFBuiltin failed: %v", err)
	}
	if !strings.Contains(got, "编译") || !strings.Contains(got, "词法分析") {
		t.Fatalf("expected decoded Chinese text containing 编译 and 词法分析, got %q", got)
	}
	if !IsReadableText(got) {
		t.Fatalf("expected decoded Chinese text to pass IsReadableText, got %q", got)
	}
}

func TestCheckAgentRefusalDetectsTruncatedMetaReplies(t *testing.T) {
	refusals := []string{
		"你的消息里只有标题「## 当前问题」，没有具体内容（可能是粘贴时被截断了）。",
		"我已准备好承担 ForkLearn 资深课程讲义精编专家的角色。请告诉我具体任务。",
		"source.md 8 个章节目前都只有「没有收到具体问题」的占位回复。",
	}
	for _, r := range refusals {
		if !CheckAgentRefusal(r) {
			t.Fatalf("expected CheckAgentRefusal=true for %q", r)
		}
	}

	validLecture := "# 第2章 词法分析\n\n词法分析器的主要任务是从左到右逐字符扫描源程序，识别出合法的词法单元（Token），如关键字、标识符、常量、运算符与界符，并过滤空白与注释。有限自动机（DFA / NFA）是构造词法分析器的核心形式化工具。"
	if CheckAgentRefusal(validLecture) {
		t.Fatalf("expected CheckAgentRefusal=false for valid lecture content")
	}
}

func TestParsePDFBuiltinHandlesWinAnsiLiteralBytes(t *testing.T) {
	// Include CP1252 smart quotes (0x93, 0x94) and NBSP (0xA0) inside a PDF literal string.
	content := []byte("BT\n/F1 12 Tf\n(\x93Hello\xA0World\x94 Compiler Design Principles) Tj\nET")
	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.4\n1 0 obj\n<< /Filter /FlateDecode >>\nstream\n")
	pdf.Write(compressFlate(t, content))
	pdf.WriteString("\nendstream\nendobj\n%%EOF\n")

	pdfPath := filepath.Join(t.TempDir(), "winansi.pdf")
	if err := os.WriteFile(pdfPath, pdf.Bytes(), 0o644); err != nil {
		t.Fatalf("write pdf: %v", err)
	}

	got, err := ParsePDFBuiltin(pdfPath)
	if err != nil {
		t.Fatalf("ParsePDFBuiltin failed on WinAnsi bytes: %v", err)
	}
	if !strings.Contains(got, "Hello") || !strings.Contains(got, "Compiler Design Principles") {
		t.Fatalf("expected decoded text containing Hello and Compiler Design Principles, got %q", got)
	}
	if !strings.Contains(got, "\u201c") || !strings.Contains(got, "\u201d") {
		t.Fatalf("expected smart quotes decoded from 0x93/0x94, got %q", got)
	}
}
