package importer

import (
	"archive/zip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"forklearn/internal/model"
	"forklearn/internal/runtimeenv"
	"forklearn/internal/store"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/unicode"
)

func TestNaturalSortAndDedupFiles(t *testing.T) {
	input := []string{
		filepath.Join("dirA", "第10章 结语.md"),
		filepath.Join("dirA", "第2章 进阶.md"),
		filepath.Join("dirB", "第2章 进阶.md"), // duplicate basename
		filepath.Join("dirA", "第1章 导论.md"),
		filepath.Join("dirA", "Lecture 10.md"),
		filepath.Join("dirA", "Lecture 2.md"),
	}
	got := SortAndDedupFiles(input)
	var bases []string
	for _, p := range got {
		bases = append(bases, filepath.Base(p))
	}
	want := []string{
		"Lecture 2.md",
		"Lecture 10.md",
		"第1章 导论.md",
		"第2章 进阶.md",
		"第10章 结语.md",
	}
	if !reflect.DeepEqual(bases, want) {
		t.Fatalf("SortAndDedupFiles bases = %#v, want %#v", bases, want)
	}

	// Chinese numerals ordering.
	if CompareNatural("第二章", "第十章") >= 0 {
		t.Fatal("expected 第二章 < 第十章")
	}
	if CompareNatural("第一章", "第二章") >= 0 {
		t.Fatal("expected 第一章 < 第二章")
	}
}

func TestDecodeTextBytesGB18030AndUTF16(t *testing.T) {
	original := "# 编译原理导论\n\n词法分析器将字符流转换为记号流（Token）。\n"

	// GB18030
	gbBytes, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte(original))
	if err != nil {
		t.Fatalf("encode gb18030: %v", err)
	}
	gotGB, encGB, err := DecodeTextBytes(gbBytes)
	if err != nil {
		t.Fatalf("decode gb18030: %v", err)
	}
	if encGB != "gb18030" {
		t.Fatalf("expected encoding gb18030, got %s", encGB)
	}
	if gotGB != original {
		t.Fatalf("gb18030 decoded mismatch: got %q, want %q", gotGB, original)
	}

	// UTF-16LE with BOM
	u16Bytes, err := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewEncoder().Bytes([]byte(original))
	if err != nil {
		t.Fatalf("encode utf16le: %v", err)
	}
	gotU16, encU16, err := DecodeTextBytes(u16Bytes)
	if err != nil {
		t.Fatalf("decode utf16le: %v", err)
	}
	if encU16 != "utf-16le" || gotU16 != original {
		t.Fatalf("utf16le mismatch: enc=%s got=%q", encU16, gotU16)
	}
}

func TestParseDOCXTextTableAndImage(t *testing.T) {
	tmp := t.TempDir()
	docxPath := filepath.Join(tmp, "sample.docx")
	assetsDir := filepath.Join(tmp, "assets")

	docXML := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"
            xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"
            xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">
  <w:body>
    <w:p>
      <w:pPr><w:pStyle w:val="Heading1"/></w:pPr>
      <w:r><w:t>第一章 注意力机制</w:t></w:r>
    </w:p>
    <w:p>
      <w:r><w:t>缩放点积注意力用于衡量 Query 与 Key 的相似度。</w:t></w:r>
    </w:p>
    <w:p>
      <w:r><w:drawing><a:blip r:embed="rIdImg1"/></w:drawing></w:r>
    </w:p>
    <w:tbl>
      <w:tr><w:tc><w:p><w:r><w:t>模块</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>复杂度</w:t></w:r></w:p></w:tc></w:tr>
      <w:tr><w:tc><w:p><w:r><w:t>Self-Attention</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>O(n^2 d)</w:t></w:r></w:p></w:tc></w:tr>
    </w:tbl>
  </w:body>
</w:document>`

	relsXML := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rIdImg1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/diagram.png"/>
</Relationships>`

	writeTestZip(t, docxPath, map[string][]byte{
		"word/document.xml":            []byte(docXML),
		"word/_rels/document.xml.rels": []byte(relsXML),
		"word/media/diagram.png":       {0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A},
	})

	md, assets, err := ParseDOCX(docxPath, assetsDir, "doc1")
	if err != nil {
		t.Fatalf("ParseDOCX failed: %v", err)
	}
	if !strings.Contains(md, "# 第一章 注意力机制") {
		t.Fatalf("expected Heading1 markdown, got:\n%s", md)
	}
	if !strings.Contains(md, "| Self-Attention | O(n^2 d) |") {
		t.Fatalf("expected markdown table, got:\n%s", md)
	}
	if len(assets) != 1 || !strings.Contains(md, "../assets/"+assets[0]) {
		t.Fatalf("expected extracted image asset in markdown, assets=%v md=\n%s", assets, md)
	}
	if _, err := os.Stat(filepath.Join(assetsDir, assets[0])); err != nil {
		t.Fatalf("expected extracted image file on disk: %v", err)
	}
}

func TestParsePPTXSlidesAndImage(t *testing.T) {
	tmp := t.TempDir()
	pptxPath := filepath.Join(tmp, "deck.pptx")
	assetsDir := filepath.Join(tmp, "assets")

	slide1 := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"
       xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"
       xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <p:cSld><p:spTree>
    <p:sp><p:txBody>
      <a:p><a:r><a:t>词法分析概览</a:t></a:r></a:p>
      <a:p><a:r><a:t>正则表达式等价于有穷自动机</a:t></a:r></a:p>
    </p:txBody></p:sp>
    <p:pic><p:blipFill><a:blip r:embed="rId1"/></p:blipFill></p:pic>
  </p:spTree></p:cSld>
</p:sld>`

	slide1Rels := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="../media/dfa.png"/>
</Relationships>`

	writeTestZip(t, pptxPath, map[string][]byte{
		"ppt/slides/slide1.xml":            []byte(slide1),
		"ppt/slides/_rels/slide1.xml.rels": []byte(slide1Rels),
		"ppt/media/dfa.png":                {0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A},
	})

	md, assets, err := ParsePPTX(pptxPath, assetsDir, "ppt1")
	if err != nil {
		t.Fatalf("ParsePPTX failed: %v", err)
	}
	if !strings.Contains(md, "## Slide 1: 词法分析概览") {
		t.Fatalf("expected slide heading, got:\n%s", md)
	}
	if !strings.Contains(md, "- 正则表达式等价于有穷自动机") {
		t.Fatalf("expected slide bullet, got:\n%s", md)
	}
	if len(assets) != 1 || !strings.Contains(md, "../assets/"+assets[0]) {
		t.Fatalf("expected extracted pptx asset, assets=%v md=\n%s", assets, md)
	}
}

type stubAgentRunner struct {
	fn func(ctx context.Context, materialsDir, relPath string, cand AgentCandidate) (string, error)
}

func (s stubAgentRunner) ParseFile(ctx context.Context, materialsDir, relPath string, cand AgentCandidate) (string, error) {
	return s.fn(ctx, materialsDir, relPath, cand)
}

type stubTextModel struct {
	fn func(ctx context.Context, fileName, rawText string) (string, error)
}

func (s stubTextModel) ParseText(ctx context.Context, fileName, rawText string) (string, error) {
	return s.fn(ctx, fileName, rawText)
}

func TestAgentParserStagingFencesParseErrorFailoverAndTextModel(t *testing.T) {
	tmp := t.TempDir()
	materialsDir := filepath.Join(tmp, "materials")
	srcPDF := filepath.Join(tmp, "paper.pdf")
	if err := os.WriteFile(srcPDF, []byte("%PDF-1.4\nfake-binary-pdf"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Active agent fails -> failover to secondary logged-in agent, verifies temp copy in materials/ and fence stripping.
	var stagedSeen string
	var triedAgents []string
	parser := &AgentFileParser{
		Candidates: []AgentCandidate{
			{Name: "claude", Available: true, LoggedIn: true, IsActive: true},
			{Name: "gemini", Available: true, LoggedIn: true, IsActive: false},
		},
		Runner: stubAgentRunner{fn: func(ctx context.Context, matDir, relPath string, cand AgentCandidate) (string, error) {
			triedAgents = append(triedAgents, cand.Name)
			full := filepath.Join(matDir, filepath.FromSlash(relPath))
			if _, err := os.Stat(full); err != nil {
				t.Errorf("expected staged file to exist in materials temp dir: %v", err)
			}
			stagedSeen = filepath.Dir(full)
			if cand.Name == "claude" {
				return "", errors.New("rate limited")
			}
			return "```markdown\n# Attention Paper\n\n## Scaled Dot-Product\n\nClean content.\n```", nil
		}},
	}

	md, used, _, err := parser.Parse(context.Background(), materialsDir, srcPDF, filepath.Join(tmp, "assets"), "p1")
	if err != nil {
		t.Fatalf("AgentFileParser.Parse failed: %v", err)
	}
	if !reflect.DeepEqual(triedAgents, []string{"claude", "gemini"}) {
		t.Fatalf("expected active-first failover [claude gemini], got %v", triedAgents)
	}
	if used != "agent:gemini" {
		t.Fatalf("expected engine agent:gemini, got %s", used)
	}
	if strings.Contains(md, "```") || !strings.HasPrefix(md, "# Attention Paper") {
		t.Fatalf("expected fences stripped, got:\n%s", md)
	}
	if _, err := os.Stat(stagedSeen); !os.IsNotExist(err) {
		t.Fatalf("expected temp staging dir %s to be cleaned up after Parse", stagedSeen)
	}

	// 2. PARSE_ERROR passthrough (binary PDFs without a text layer only go to CLIs that can read PDFs natively).
	errParser := &AgentFileParser{
		Candidates: []AgentCandidate{{Name: "claude", Available: true, LoggedIn: true, IsActive: true}},
		Runner: stubAgentRunner{fn: func(ctx context.Context, matDir, relPath string, cand AgentCandidate) (string, error) {
			return "PARSE_ERROR: encrypted PDF requires password", nil
		}},
	}
	_, _, _, err = errParser.Parse(context.Background(), materialsDir, srcPDF, filepath.Join(tmp, "assets"), "p2")
	if !errors.Is(err, ErrParseError) || !strings.Contains(err.Error(), "encrypted PDF") {
		t.Fatalf("expected PARSE_ERROR passthrough, got: %v", err)
	}

	// 3. Plain-text model source extraction when no CLI agents are available (using DOCX).
	docxPath := filepath.Join(tmp, "notes.docx")
	docXML := `<?xml version="1.0" encoding="UTF-8"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>Raw lecture note text</w:t></w:r></w:p></w:body></w:document>`
	writeTestZip(t, docxPath, map[string][]byte{"word/document.xml": []byte(docXML)})

	tmParser := &AgentFileParser{
		TextModel: stubTextModel{fn: func(ctx context.Context, fileName, rawText string) (string, error) {
			if !strings.Contains(rawText, "Raw lecture note text") {
				t.Errorf("expected extracted raw text passed to TextModel, got %q", rawText)
			}
			return "```md\n# Refined Notes\n\n" + rawText + "\n```", nil
		}},
	}
	md2, used2, _, err := tmParser.Parse(context.Background(), materialsDir, docxPath, filepath.Join(tmp, "assets"), "p3")
	if err != nil {
		t.Fatalf("TextModel fallback failed: %v", err)
	}
	if used2 != "agent:text_model" || !strings.HasPrefix(md2, "# Refined Notes") {
		t.Fatalf("unexpected text model output: used=%s md=%q", used2, md2)
	}
}

func TestPipelinePDFAgentFailureDoesNotEmitGarbageAndCreatesFallbackNode(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	st, err := store.Open(ctx, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// Create a PDF containing binary/unreadable garbage stream.
	badPDF := filepath.Join(t.TempDir(), "scanned_garbled.pdf")
	if err := os.WriteFile(badPDF, []byte("%PDF-1.4\n1 0 obj\n<< /Length 20 >>\nstream\n\x00\x01\x02\xfe\xff\x80\x81\x82\nendstream\nendobj\n%%EOF"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Verify builtin PDF parser directly rejects binary garbage.
	if _, err := ParsePDFBuiltin(badPDF); !errors.Is(err, ErrPDFNotReadable) {
		t.Fatalf("expected ErrPDFNotReadable from ParsePDFBuiltin, got: %v", err)
	}

	// Pipeline with failing agent must NOT fall back to builtin PDF garbage; must preserve raw/ and create is_fallback_node=true.
	rt := runtimeenv.NewManager(st.RuntimeDir())
	agent := &AgentFileParser{
		Candidates: []AgentCandidate{{Name: "pi", Available: true, LoggedIn: true, IsActive: true}},
		Runner: stubAgentRunner{fn: func(ctx context.Context, matDir, relPath string, cand AgentCandidate) (string, error) {
			return "", errors.New("agent unavailable")
		}},
	}
	pipe := NewPipeline(st, rt, agent)
	res, err := pipe.ImportFiles(ctx, ImportRequest{
		CourseTitle:     "PDF 兜底测试",
		FilePaths:       []string{badPDF},
		PreferredEngine: EngineAgent,
	}, nil)
	if err != nil {
		t.Fatalf("ImportFiles failed: %v", err)
	}
	if res.FallbackCount != 1 {
		t.Fatalf("expected 1 fallback node, got %d", res.FallbackCount)
	}

	// Raw original file must be preserved in courses/<dir>/raw/.
	rawArchived := filepath.Join(st.CourseRawDir(res.Course.DirName), "scanned_garbled.pdf")
	if _, err := os.Stat(rawArchived); err != nil {
		t.Fatalf("expected raw file preserved at %s: %v", rawArchived, err)
	}

	nodes, err := st.ListNodes(ctx, res.Course.ID)
	if err != nil {
		t.Fatal(err)
	}
	foundFallback := false
	for _, n := range nodes {
		if n.IsFallbackNode {
			foundFallback = true
			if n.SourceFile != "scanned_garbled.pdf" {
				t.Fatalf("unexpected fallback source_file: %q", n.SourceFile)
			}
		}
	}
	if !foundFallback {
		t.Fatalf("expected is_fallback_node=true in DB nodes, got %+v", nodes)
	}
}

func TestPipelineAccurateChapterSectionLineMapping(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	st, err := store.Open(ctx, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	srcDir := t.TempDir()
	f1 := filepath.Join(srcDir, "第1章 词法分析.md")
	f2 := filepath.Join(srcDir, "第2章 语法分析.md")

	content1 := "# 第一章 词法分析\n\n导言段落。\n\n```python\n# code comment is not a chapter\nprint('ok')\n```\n\n## 1.1 正则表达式\n\n正则定义内容。\n\n## 1.2 有穷自动机\n\nNFA 与 DFA 转换。\n"
	content2 := "# 第二章 语法分析\n\n## 2.1 上下文无关文法\n\nCFG 推导规则。\n"
	if err := os.WriteFile(f1, []byte(content1), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f2, []byte(content2), 0o644); err != nil {
		t.Fatal(err)
	}

	pipe := NewPipeline(st, runtimeenv.NewManager(st.RuntimeDir()), nil)
	res, err := pipe.ImportFiles(ctx, ImportRequest{
		CourseTitle: "编译原理",
		FilePaths:   []string{f2, f1}, // intentionally out of order
	}, nil)
	if err != nil {
		t.Fatalf("ImportFiles failed: %v", err)
	}

	rawSource, err := os.ReadFile(res.SourceMDPath)
	if err != nil {
		t.Fatal(err)
	}
	sourceLines := strings.Split(strings.TrimRight(string(rawSource), "\n"), "\n")

	nodes, err := st.ListNodes(ctx, res.Course.ID)
	if err != nil {
		t.Fatal(err)
	}

	var chapters []model.Node
	var sections []model.Node
	for _, n := range nodes {
		if n.Kind == model.NodeKindChapter {
			chapters = append(chapters, n)
		} else if n.Kind == model.NodeKindSection {
			sections = append(sections, n)
		}
	}
	if len(chapters) != 2 {
		t.Fatalf("expected 2 chapters (ignoring fenced # comment), got %d: %+v", len(chapters), chapters)
	}
	if chapters[0].Title != "第一章 词法分析" || chapters[1].Title != "第二章 语法分析" {
		t.Fatalf("expected natural chapter order, got %q then %q", chapters[0].Title, chapters[1].Title)
	}
	if len(sections) != 3 {
		t.Fatalf("expected 3 sections, got %d", len(sections))
	}

	// Verify exact 1-based SourceStartLine / SourceEndLine against source.md lines!
	for _, n := range append(chapters, sections...) {
		if n.SourceStartLine < 1 || n.SourceEndLine < n.SourceStartLine || n.SourceEndLine > len(sourceLines) {
			t.Fatalf("invalid line range for %q: [%d, %d] (total %d)", n.Title, n.SourceStartLine, n.SourceEndLine, len(sourceLines))
		}
		firstLine := sourceLines[n.SourceStartLine-1]
		if !strings.Contains(firstLine, n.Title) {
			t.Fatalf("expected line %d of source.md to contain title %q, got %q", n.SourceStartLine, n.Title, firstLine)
		}
	}
}

func writeTestZip(t *testing.T, dst string, entries map[string][]byte) {
	t.Helper()
	f, err := os.Create(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	for name, data := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestAgentParserSkipsTextOnlyCLIsForScannedPDF(t *testing.T) {
	tmp := t.TempDir()
	materialsDir := filepath.Join(tmp, "materials")
	scannedPDF := filepath.Join(tmp, "scanned.pdf")
	if err := os.WriteFile(scannedPDF, []byte("%PDF-1.4\nfake-binary-pdf"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Only a text-only CLI (Pi) available: fail fast with a clear message instead of letting it
	// burn dozens of read/grep tool calls on binary PDF bytes.
	called := false
	piOnly := &AgentFileParser{
		Candidates: []AgentCandidate{{Name: "pi", Kind: "pi", Available: true, LoggedIn: true, IsActive: true}},
		Runner: stubAgentRunner{fn: func(ctx context.Context, matDir, relPath string, cand AgentCandidate) (string, error) {
			called = true
			return "# should not be called", nil
		}},
	}
	_, _, _, err := piOnly.Parse(context.Background(), materialsDir, scannedPDF, filepath.Join(tmp, "assets"), "p1")
	if err == nil || !strings.Contains(err.Error(), "扫描件") {
		t.Fatalf("expected clear scanned-PDF error, got: %v", err)
	}
	if called {
		t.Fatalf("text-only CLI must not be invoked for binary PDFs without a text layer")
	}

	// With a PDF-capable CLI (Claude) available, only that candidate is tried.
	var tried []string
	mixed := &AgentFileParser{
		Candidates: []AgentCandidate{
			{Name: "pi", Kind: "pi", Available: true, LoggedIn: true, IsActive: true},
			{Name: "claude", Kind: "claude", Available: true, LoggedIn: true, IsActive: false},
		},
		Runner: stubAgentRunner{fn: func(ctx context.Context, matDir, relPath string, cand AgentCandidate) (string, error) {
			tried = append(tried, cand.Name)
			if !strings.HasSuffix(relPath, "scanned.pdf") {
				t.Errorf("expected raw PDF path for native reader, got %q", relPath)
			}
			return "# Scanned PDF via Claude", nil
		}},
	}
	md, used, _, err := mixed.Parse(context.Background(), materialsDir, scannedPDF, filepath.Join(tmp, "assets"), "p2")
	if err != nil {
		t.Fatalf("expected claude to parse scanned PDF, got: %v", err)
	}
	if !reflect.DeepEqual(tried, []string{"claude"}) || used != "agent:claude" || !strings.HasPrefix(md, "# Scanned PDF") {
		t.Fatalf("unexpected candidates/result: tried=%v used=%s md=%q", tried, used, md)
	}
}

func TestAgentParserPreExtractsDOCXTextForAgent(t *testing.T) {
	tmp := t.TempDir()
	materialsDir := filepath.Join(tmp, "materials")
	docxPath := filepath.Join(tmp, "notes.docx")
	docXML := `<?xml version="1.0" encoding="UTF-8"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>Raw lecture note text</w:t></w:r></w:p></w:body></w:document>`
	writeTestZip(t, docxPath, map[string][]byte{"word/document.xml": []byte(docXML)})

	parser := &AgentFileParser{
		Candidates: []AgentCandidate{{Name: "pi", Kind: "pi", Available: true, LoggedIn: true, IsActive: true}},
		Runner: stubAgentRunner{fn: func(ctx context.Context, matDir, relPath string, cand AgentCandidate) (string, error) {
			if !strings.HasSuffix(relPath, ".extracted.txt") {
				t.Errorf("expected pre-extracted text staged for agent, got relPath %q", relPath)
				return "", errors.New("unexpected relPath")
			}
			raw, err := os.ReadFile(filepath.Join(matDir, filepath.FromSlash(relPath)))
			if err != nil {
				return "", err
			}
			if !strings.Contains(string(raw), "Raw lecture note text") {
				t.Errorf("expected extracted text content, got %q", string(raw))
			}
			return "# AI Refined DOCX", nil
		}},
	}
	md, used, _, err := parser.Parse(context.Background(), materialsDir, docxPath, filepath.Join(tmp, "assets"), "p1")
	if err != nil {
		t.Fatalf("AgentFileParser.Parse failed: %v", err)
	}
	if used != "agent:pi" || !strings.HasPrefix(md, "# AI Refined DOCX") {
		t.Fatalf("unexpected result: used=%s md=%q", used, md)
	}
}
