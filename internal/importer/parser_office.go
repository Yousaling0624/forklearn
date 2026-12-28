package importer

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"forklearn/internal/i18n"
)

type ooxmlRelationships struct {
	Items []ooxmlRelationship `xml:"Relationship"`
}

type ooxmlRelationship struct {
	ID     string `xml:"Id,attr"`
	Type   string `xml:"Type,attr"`
	Target string `xml:"Target,attr"`
}

// ParseDOCX extracts headings, paragraphs, tables, and embedded images from a .docx file
// using pure Go archive/zip + encoding/xml. Extracted images are written into assetsDir.
func ParseDOCX(filePath, assetsDir, assetPrefix string) (string, []string, error) {
	zr, err := zip.OpenReader(filePath)
	if err != nil {
		return "", nil, fmt.Errorf("open docx zip: %w", err)
	}
	defer zr.Close()

	files := indexZipFiles(zr.File)
	docFile, ok := files["word/document.xml"]
	if !ok {
		return "", nil, fmt.Errorf("docx missing word/document.xml")
	}

	rels := parseRels(files["word/_rels/document.xml.rels"], "word")
	extractedImages := make(map[string]string)
	var savedAssets []string

	extractImage := func(rID string) string {
		if rID == "" {
			return ""
		}
		target, ok := rels[rID]
		if !ok {
			return ""
		}
		if existing, done := extractedImages[target]; done {
			return existing
		}
		zf, ok := files[target]
		if !ok {
			return ""
		}
		savedName, err := saveZipAsset(zf, assetsDir, assetPrefix)
		if err != nil {
			return ""
		}
		extractedImages[target] = savedName
		savedAssets = append(savedAssets, savedName)
		return savedName
	}

	rc, err := docFile.Open()
	if err != nil {
		return "", nil, fmt.Errorf("open word/document.xml: %w", err)
	}
	defer rc.Close()

	dec := xml.NewDecoder(rc)
	var blocks []string

	var inBody bool
	var inPara bool
	var inTable bool
	var inRow bool
	var inCell bool
	var paraStyle string
	var paraBuf strings.Builder
	var paraImages []string
	var currentRow []string
	var currentTable [][]string
	var cellBuf strings.Builder

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", nil, fmt.Errorf("parse word/document.xml: %w", err)
		}

		switch t := tok.(type) {
		case xml.StartElement:
			local := t.Name.Local
			switch local {
			case "body":
				inBody = true
			case "tbl":
				if inBody {
					inTable = true
					currentTable = nil
				}
			case "tr":
				if inTable {
					inRow = true
					currentRow = nil
				}
			case "tc":
				if inRow {
					inCell = true
					cellBuf.Reset()
				}
			case "p":
				if inBody && !inTable {
					inPara = true
					paraStyle = ""
					paraBuf.Reset()
					paraImages = nil
				}
			case "pStyle":
				if inPara {
					for _, attr := range t.Attr {
						if attr.Name.Local == "val" {
							paraStyle = attr.Value
						}
					}
				}
			case "t":
				if inPara || inCell {
					var text string
					if err := dec.DecodeElement(&text, &t); err == nil {
						if inCell {
							cellBuf.WriteString(text)
						} else if inPara {
							paraBuf.WriteString(text)
						}
					}
				}
			case "tab":
				if inCell {
					cellBuf.WriteString(" ")
				} else if inPara {
					paraBuf.WriteString(" ")
				}
			case "br":
				if inCell {
					cellBuf.WriteString(" ")
				} else if inPara {
					paraBuf.WriteString("\n")
				}
			case "blip":
				if inPara {
					for _, attr := range t.Attr {
						if attr.Name.Local == "embed" {
							if img := extractImage(attr.Value); img != "" {
								paraImages = append(paraImages, img)
							}
						}
					}
				}
			case "imagedata":
				if inPara {
					for _, attr := range t.Attr {
						if attr.Name.Local == "id" {
							if img := extractImage(attr.Value); img != "" {
								paraImages = append(paraImages, img)
							}
						}
					}
				}
			}

		case xml.EndElement:
			local := t.Name.Local
			switch local {
			case "body":
				inBody = false
			case "p":
				if inPara {
					inPara = false
					text := strings.TrimSpace(paraBuf.String())
					if text != "" {
						if lvl := docxHeadingLevel(paraStyle); lvl > 0 {
							blocks = append(blocks, strings.Repeat("#", lvl)+" "+text)
						} else {
							blocks = append(blocks, text)
						}
					}
					for _, img := range paraImages {
						blocks = append(blocks, fmt.Sprintf("![%s](../assets/%s)", img, img))
					}
				}
			case "tc":
				if inCell {
					inCell = false
					currentRow = append(currentRow, strings.TrimSpace(cellBuf.String()))
				}
			case "tr":
				if inRow {
					inRow = false
					if len(currentRow) > 0 {
						currentTable = append(currentTable, currentRow)
					}
				}
			case "tbl":
				if inTable {
					inTable = false
					if mdTable := formatMarkdownTable(currentTable); mdTable != "" {
						blocks = append(blocks, mdTable)
					}
				}
			}
		}
	}

	content := strings.TrimSpace(strings.Join(blocks, "\n\n"))
	if content == "" {
		return "", savedAssets, errors.New(i18n.T("docx 未提取到有效文本或图片内容"))
	}
	return content, savedAssets, nil
}

// ParsePPTX extracts slide text and embedded images from a .pptx file using pure Go.
func ParsePPTX(filePath, assetsDir, assetPrefix string) (string, []string, error) {
	zr, err := zip.OpenReader(filePath)
	if err != nil {
		return "", nil, fmt.Errorf("open pptx zip: %w", err)
	}
	defer zr.Close()

	files := indexZipFiles(zr.File)
	var slidePaths []string
	for name := range files {
		if strings.HasPrefix(name, "ppt/slides/slide") && strings.HasSuffix(name, ".xml") {
			slidePaths = append(slidePaths, name)
		}
	}
	if len(slidePaths) == 0 {
		return "", nil, errors.New(i18n.T("pptx 未找到幻灯片内容 (ppt/slides/slide*.xml)"))
	}
	sort.Slice(slidePaths, func(i, j int) bool {
		return CompareNatural(slidePaths[i], slidePaths[j]) < 0
	})

	extractedImages := make(map[string]string)
	var savedAssets []string
	var sections []string

	for idx, sp := range slidePaths {
		slideNum := idx + 1
		base := path.Base(sp)
		relPath := "ppt/slides/_rels/" + base + ".rels"
		rels := parseRels(files[relPath], "ppt/slides")

		texts, rIDs, err := parseSlideXML(files[sp])
		if err != nil {
			return "", savedAssets, fmt.Errorf("parse %s: %w", sp, err)
		}

		var slideImgs []string
		for _, rID := range rIDs {
			target, ok := rels[rID]
			if !ok {
				continue
			}
			savedName, done := extractedImages[target]
			if !done {
				zf, exists := files[target]
				if !exists {
					continue
				}
				name, err := saveZipAsset(zf, assetsDir, assetPrefix)
				if err != nil {
					continue
				}
				extractedImages[target] = name
				savedAssets = append(savedAssets, name)
				savedName = name
			}
			slideImgs = append(slideImgs, savedName)
		}

		if len(texts) == 0 && len(slideImgs) == 0 {
			continue
		}

		var sb strings.Builder
		heading := fmt.Sprintf("Slide %d", slideNum)
		bodyStart := 0
		if len(texts) > 0 && len([]rune(texts[0])) <= 100 {
			heading = fmt.Sprintf("Slide %d: %s", slideNum, texts[0])
			bodyStart = 1
		}
		sb.WriteString("## ")
		sb.WriteString(heading)
		sb.WriteString("\n\n")

		for _, line := range texts[bodyStart:] {
			sb.WriteString("- ")
			sb.WriteString(line)
			sb.WriteString("\n")
		}
		for _, img := range slideImgs {
			sb.WriteString(fmt.Sprintf("\n![%s](../assets/%s)\n", img, img))
		}
		sections = append(sections, strings.TrimSpace(sb.String()))
	}

	content := strings.TrimSpace(strings.Join(sections, "\n\n"))
	if content == "" {
		return "", savedAssets, errors.New(i18n.T("pptx 未提取到有效文本或图片内容"))
	}
	return content, savedAssets, nil
}

func parseSlideXML(zf *zip.File) ([]string, []string, error) {
	rc, err := zf.Open()
	if err != nil {
		return nil, nil, err
	}
	defer rc.Close()

	dec := xml.NewDecoder(rc)
	var lines []string
	var rIDs []string
	var inPara bool
	var paraBuf strings.Builder

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "p":
				inPara = true
				paraBuf.Reset()
			case "t":
				if inPara {
					var txt string
					if err := dec.DecodeElement(&txt, &t); err == nil {
						paraBuf.WriteString(txt)
					}
				}
			case "blip":
				for _, attr := range t.Attr {
					if attr.Name.Local == "embed" && attr.Value != "" {
						rIDs = append(rIDs, attr.Value)
					}
				}
			}
		case xml.EndElement:
			if t.Name.Local == "p" && inPara {
				inPara = false
				if s := strings.TrimSpace(paraBuf.String()); s != "" {
					lines = append(lines, s)
				}
			}
		}
	}
	return lines, rIDs, nil
}

func indexZipFiles(list []*zip.File) map[string]*zip.File {
	m := make(map[string]*zip.File, len(list))
	for _, f := range list {
		norm := strings.TrimPrefix(path.Clean(strings.ReplaceAll(f.Name, "\\", "/")), "/")
		m[norm] = f
	}
	return m
}

func parseRels(zf *zip.File, baseDir string) map[string]string {
	out := make(map[string]string)
	if zf == nil {
		return out
	}
	rc, err := zf.Open()
	if err != nil {
		return out
	}
	defer rc.Close()

	var rels ooxmlRelationships
	if err := xml.NewDecoder(rc).Decode(&rels); err != nil {
		return out
	}
	for _, item := range rels.Items {
		if item.ID == "" || item.Target == "" {
			continue
		}
		target := strings.ReplaceAll(item.Target, "\\", "/")
		if strings.HasPrefix(target, "/") {
			target = strings.TrimPrefix(path.Clean(target), "/")
		} else {
			target = strings.TrimPrefix(path.Clean(path.Join(baseDir, target)), "/")
		}
		out[item.ID] = target
	}
	return out
}

func saveZipAsset(zf *zip.File, assetsDir, prefix string) (string, error) {
	if assetsDir == "" {
		return "", fmt.Errorf("assetsDir is empty")
	}
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		return "", err
	}
	orig := filepath.Base(zf.Name)
	safeOrig := sanitizeFileName(orig)
	savedName := safeOrig
	if prefix != "" {
		savedName = sanitizeFileName(prefix) + "_" + safeOrig
	}
	rc, err := zf.Open()
	if err != nil {
		return "", err
	}
	defer rc.Close()

	dst := filepath.Join(assetsDir, savedName)
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, rc); err != nil {
		_ = out.Close()
		return "", err
	}
	if err := out.Close(); err != nil {
		return "", err
	}
	return savedName, nil
}

func docxHeadingLevel(style string) int {
	st := strings.TrimSpace(strings.ToLower(style))
	if st == "" {
		return 0
	}
	for _, prefix := range []string{"heading", "标题", "heading "} {
		if strings.HasPrefix(st, prefix) {
			rest := strings.TrimSpace(strings.TrimPrefix(st, prefix))
			if n, err := strconv.Atoi(rest); err == nil && n >= 1 && n <= 6 {
				return n
			}
		}
	}
	if n, err := strconv.Atoi(st); err == nil && n >= 1 && n <= 6 {
		return n
	}
	return 0
}

func formatMarkdownTable(rows [][]string) string {
	if len(rows) == 0 {
		return ""
	}
	cols := 0
	for _, r := range rows {
		if len(r) > cols {
			cols = len(r)
		}
	}
	if cols == 0 {
		return ""
	}

	var sb strings.Builder
	writeRow := func(r []string) {
		sb.WriteString("|")
		for i := 0; i < cols; i++ {
			cell := ""
			if i < len(r) {
				cell = strings.ReplaceAll(r[i], "|", `\|`)
			}
			sb.WriteString(" ")
			sb.WriteString(cell)
			sb.WriteString(" |")
		}
		sb.WriteString("\n")
	}

	writeRow(rows[0])
	sb.WriteString("|")
	for i := 0; i < cols; i++ {
		sb.WriteString(" --- |")
	}
	sb.WriteString("\n")
	for _, r := range rows[1:] {
		writeRow(r)
	}
	return strings.TrimSpace(sb.String())
}

func sanitizeFileName(name string) string {
	var sb strings.Builder
	for _, r := range name {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-':
			sb.WriteRune(r)
		default:
			sb.WriteByte('_')
		}
	}
	res := strings.Trim(sb.String(), "._")
	if res == "" {
		return "asset"
	}
	return res
}
