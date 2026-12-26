package importer

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// ErrPDFNotReadable indicates the PDF contains scanned images, custom CID encodings,
// or binary streams that cannot be reliably extracted as readable text by the pure-Go fallback.
var ErrPDFNotReadable = errors.New("纯 Go 内置 PDF 解析未能提取可读文本（可能为扫描件或自定义字体编码），已拒绝输出乱码")

var (
	bfcharBlockRe  = regexp.MustCompile(`(?s)beginbfchar(.*?)endbfchar`)
	bfrangeBlockRe = regexp.MustCompile(`(?s)beginbfrange(.*?)endbfrange`)
	bfcharPairRe   = regexp.MustCompile(`<([0-9A-Fa-f]+)>\s*<([0-9A-Fa-f]+)>`)
	bfrangeLineRe  = regexp.MustCompile(`<([0-9A-Fa-f]+)>\s*<([0-9A-Fa-f]+)>\s*(?:<([0-9A-Fa-f]+)>|\[([^\]]+)\])`)
	hexTokenRe     = regexp.MustCompile(`<([0-9A-Fa-f]+)>`)
)

// ParsePDFBuiltin performs pure-Go text extraction from uncompressed or FlateDecode PDF
// content streams, including ToUnicode CMap decoding (beginbfchar / beginbfrange) for
// Chinese/Unicode CID-encoded PDFs exported from PowerPoint, Word, and LaTeX.
// It strictly validates output readability and refuses to emit binary mojibake.
func ParsePDFBuiltin(filePath string) (string, error) {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return "", fmt.Errorf("read pdf: %w", err)
	}
	if !bytes.Contains(raw[:minInt(len(raw), 1024)], []byte("%PDF-")) {
		return "", ErrPDFNotReadable
	}

	// Pass 1: Decompress all streams once, separating ToUnicode CMap tables from content streams.
	var decodedStreams [][]byte
	cmap := make(map[uint16]string)

	offset := 0
	for {
		idx := bytes.Index(raw[offset:], []byte("stream"))
		if idx < 0 {
			break
		}
		streamStart := offset + idx + len("stream")
		if streamStart < len(raw) && raw[streamStart] == '\r' {
			streamStart++
		}
		if streamStart < len(raw) && raw[streamStart] == '\n' {
			streamStart++
		}
		endIdx := bytes.Index(raw[streamStart:], []byte("endstream"))
		if endIdx < 0 {
			break
		}
		streamData := bytes.TrimRight(raw[streamStart:streamStart+endIdx], "\r\n")
		offset = streamStart + endIdx + len("endstream")

		decoded := streamData
		if zr, err := zlib.NewReader(bytes.NewReader(streamData)); err == nil {
			if out, rerr := io.ReadAll(io.LimitReader(zr, 8*1024*1024)); rerr == nil && len(out) > 0 {
				decoded = out
			}
			_ = zr.Close()
		}

		if bytes.Contains(decoded, []byte("beginbfchar")) || bytes.Contains(decoded, []byte("beginbfrange")) {
			parseToUnicodeCMap(decoded, cmap)
			continue
		}
		decodedStreams = append(decodedStreams, decoded)
	}

	// Pass 2: Extract readable text from all content streams using the assembled ToUnicode CMap.
	var parts []string
	for _, decoded := range decodedStreams {
		if txt := extractPDFStreamText(decoded, cmap); txt != "" {
			parts = append(parts, txt)
		}
	}

	combined := strings.TrimSpace(strings.Join(parts, "\n\n"))
	if !IsReadableText(combined) {
		return "", ErrPDFNotReadable
	}
	return combined, nil
}

func parseToUnicodeCMap(data []byte, cmap map[uint16]string) {
	text := string(data)
	for _, blk := range bfcharBlockRe.FindAllStringSubmatch(text, -1) {
		if len(blk) < 2 {
			continue
		}
		for _, m := range bfcharPairRe.FindAllStringSubmatch(blk[1], -1) {
			if len(m) < 3 {
				continue
			}
			srcCode, err := strconv.ParseUint(m[1], 16, 16)
			if err != nil {
				continue
			}
			if dst := decodeUTF16BEHex(m[2]); dst != "" {
				cmap[uint16(srcCode)] = dst
			}
		}
	}
	for _, blk := range bfrangeBlockRe.FindAllStringSubmatch(text, -1) {
		if len(blk) < 2 {
			continue
		}
		for _, m := range bfrangeLineRe.FindAllStringSubmatch(blk[1], -1) {
			if len(m) < 5 {
				continue
			}
			startCode, err1 := strconv.ParseUint(m[1], 16, 16)
			endCode, err2 := strconv.ParseUint(m[2], 16, 16)
			if err1 != nil || err2 != nil || endCode < startCode || endCode-startCode > 4096 {
				continue
			}
			if m[3] != "" {
				baseRune, err3 := strconv.ParseUint(m[3], 16, 32)
				if err3 != nil {
					continue
				}
				for code := startCode; code <= endCode; code++ {
					r := rune(baseRune + (code - startCode))
					if utf8.ValidRune(r) && r != 0 {
						cmap[uint16(code)] = string(r)
					}
				}
			} else if m[4] != "" {
				toks := hexTokenRe.FindAllStringSubmatch(m[4], -1)
				for idx, tok := range toks {
					code := startCode + uint64(idx)
					if code > endCode || len(tok) < 2 {
						break
					}
					if dst := decodeUTF16BEHex(tok[1]); dst != "" {
						cmap[uint16(code)] = dst
					}
				}
			}
		}
	}
}

func decodeUTF16BEHex(hexStr string) string {
	s := strings.TrimSpace(hexStr)
	if len(s)%2 == 1 {
		s = "0" + s
	}
	b, err := hex.DecodeString(s)
	if err != nil || len(b) == 0 {
		return ""
	}
	if len(b) == 1 {
		return string(rune(b[0]))
	}
	if len(b)%2 == 0 {
		u16 := make([]uint16, len(b)/2)
		for i := 0; i < len(u16); i++ {
			u16[i] = binary.BigEndian.Uint16(b[i*2:])
		}
		return string(utf16.Decode(u16))
	}
	return ""
}

// IsReadableText verifies that extracted text is genuine human-readable prose rather than
// binary garbage, control bytes, or broken CID font glyph mappings.
func IsReadableText(s string) bool {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" || !utf8.ValidString(trimmed) {
		return false
	}

	var total, readable, meaningful, bad int
	for _, r := range trimmed {
		if unicode.IsSpace(r) {
			continue
		}
		total++
		switch {
		case r == unicode.ReplacementChar:
			bad++
		case r < 0x20 || (r >= 0x7F && r <= 0x9F):
			bad++
		case unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Han, r):
			readable++
			meaningful++
		case unicode.IsPunct(r) || unicode.IsSymbol(r):
			readable++
		default:
			bad++
		}
	}
	if total < 4 || meaningful < 3 {
		return false
	}
	if float64(bad)/float64(total) > 0.05 {
		return false
	}
	if float64(meaningful)/float64(total) < 0.35 {
		return false
	}
	return true
}

func extractPDFStreamText(data []byte, cmap map[uint16]string) string {
	var lines []string
	var cur strings.Builder

	flushLine := func() {
		if t := strings.TrimSpace(cur.String()); t != "" {
			lines = append(lines, t)
		}
		cur.Reset()
	}

	i := 0
	n := len(data)
	for i < n {
		switch data[i] {
		case '(':
			lit, next := readPDFLiteralString(data, i)
			i = next
			if lookAheadOperator(data, i, "Tj") || lookAheadOperator(data, i, "'") || lookAheadOperator(data, i, `"`) {
				cur.WriteString(decodePDFLiteralString(lit, cmap))
			}
		case '[':
			// TJ array: [(hello) -20 (world)] TJ or [<001A> -10 <002B>] TJ
			end := findPDFArrayEnd(data, i)
			if end > i && lookAheadOperator(data, end+1, "TJ") {
				cur.WriteString(extractPDFTJArray(data[i+1:end], cmap))
				i = end + 1
			} else {
				i++
			}
		case '<':
			if i+1 < n && data[i+1] != '<' {
				end := bytes.IndexByte(data[i+1:], '>')
				if end >= 0 {
					hexBytes := data[i+1 : i+1+end]
					next := i + 2 + end
					if lookAheadOperator(data, next, "Tj") {
						cur.WriteString(decodePDFHexString(hexBytes, cmap))
					}
					i = next
					continue
				}
			}
			i++
		case 'T':
			if i+1 < n && (data[i+1] == 'd' || data[i+1] == 'D' || data[i+1] == '*') {
				flushLine()
				i += 2
				continue
			}
			i++
		case 'E':
			if i+1 < n && data[i+1] == 'T' {
				flushLine()
				i += 2
				continue
			}
			i++
		default:
			i++
		}
	}
	flushLine()
	return strings.Join(lines, "\n")
}

func readPDFLiteralString(data []byte, start int) ([]byte, int) {
	var buf bytes.Buffer
	depth := 0
	i := start
	for i < len(data) {
		b := data[i]
		if b == '(' {
			if depth > 0 {
				buf.WriteByte('(')
			}
			depth++
			i++
			continue
		}
		if b == ')' {
			depth--
			i++
			if depth <= 0 {
				break
			}
			buf.WriteByte(')')
			continue
		}
		if b == '\\' && i+1 < len(data) {
			i++
			switch data[i] {
			case 'n':
				buf.WriteByte('\n')
			case 'r':
				buf.WriteByte('\r')
			case 't':
				buf.WriteByte('\t')
			case 'b':
				buf.WriteByte('\b')
			case 'f':
				buf.WriteByte('\f')
			case '(', ')', '\\':
				buf.WriteByte(data[i])
			default:
				if data[i] >= '0' && data[i] <= '7' {
					val := int(data[i] - '0')
					for k := 0; k < 2 && i+1 < len(data) && data[i+1] >= '0' && data[i+1] <= '7'; k++ {
						i++
						val = val*8 + int(data[i]-'0')
					}
					buf.WriteByte(byte(val))
				} else {
					buf.WriteByte(data[i])
				}
			}
			i++
			continue
		}
		buf.WriteByte(b)
		i++
	}
	return buf.Bytes(), i
}

// cp1252Table maps WinAnsi (Windows-1252) bytes 0x80..0x9F to Unicode runes.
var cp1252Table = [32]rune{
	0x20AC, 0x0081, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021, // 0x80..0x87
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x008D, 0x017D, 0x008F, // 0x88..0x8F
	0x0090, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014, // 0x90..0x97
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x009D, 0x017E, 0x0178, // 0x98..0x9F
}

func decodePDFLiteralString(raw []byte, cmap map[uint16]string) string {
	if len(raw) == 0 {
		return ""
	}
	// UTF-16BE with BOM
	if len(raw) >= 2 && raw[0] == 0xFE && raw[1] == 0xFF {
		pairs := (len(raw) - 2) / 2
		u16 := make([]uint16, pairs)
		for i := 0; i < pairs; i++ {
			u16[i] = binary.BigEndian.Uint16(raw[2+i*2:])
		}
		return string(utf16.Decode(u16))
	}
	// Try 2-byte CID lookup via ToUnicode CMap when present.
	if len(cmap) > 0 && len(raw) >= 2 && len(raw)%2 == 0 {
		var sb strings.Builder
		hits := 0
		pairs := len(raw) / 2
		for i := 0; i < pairs; i++ {
			code := binary.BigEndian.Uint16(raw[i*2:])
			if mapped, ok := cmap[code]; ok {
				sb.WriteString(mapped)
				hits++
			}
		}
		if hits > 0 && hits*2 >= pairs {
			return sb.String()
		}
	}
	if utf8.Valid(raw) {
		return string(raw)
	}
	// Fall back to WinAnsi / Latin-1 decoding so smart quotes (0x93/0x94) or NBSP (0xA0)
	// never invalidate the entire PDF text stream.
	var sb strings.Builder
	sb.Grow(len(raw))
	for _, b := range raw {
		switch {
		case b < 0x80:
			sb.WriteByte(b)
		case b < 0xA0:
			sb.WriteRune(cp1252Table[b-0x80])
		default:
			sb.WriteRune(rune(b))
		}
	}
	return sb.String()
}

func findPDFArrayEnd(data []byte, start int) int {
	inStr := false
	depth := 0
	for i := start + 1; i < len(data); i++ {
		if inStr {
			if data[i] == '\\' {
				i++
				continue
			}
			if data[i] == '(' {
				depth++
			} else if data[i] == ')' {
				depth--
				if depth <= 0 {
					inStr = false
				}
			}
			continue
		}
		if data[i] == '(' {
			inStr = true
			depth = 1
		} else if data[i] == ']' {
			return i
		}
	}
	return -1
}

func extractPDFTJArray(arr []byte, cmap map[uint16]string) string {
	var sb strings.Builder
	for i := 0; i < len(arr); {
		switch arr[i] {
		case '(':
			s, next := readPDFLiteralString(arr, i)
			sb.WriteString(decodePDFLiteralString(s, cmap))
			i = next
		case '<':
			end := bytes.IndexByte(arr[i+1:], '>')
			if end >= 0 {
				sb.WriteString(decodePDFHexString(arr[i+1:i+1+end], cmap))
				i += end + 2
			} else {
				i++
			}
		default:
			i++
		}
	}
	return sb.String()
}

func decodePDFHexString(raw []byte, cmap map[uint16]string) string {
	cleaned := bytes.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, raw)
	if len(cleaned)%2 == 1 {
		cleaned = append(cleaned, '0')
	}
	decoded, err := hex.DecodeString(string(cleaned))
	if err != nil || len(decoded) == 0 {
		return ""
	}
	// UTF-16BE with BOM
	if len(decoded) >= 2 && decoded[0] == 0xFE && decoded[1] == 0xFF {
		pairs := (len(decoded) - 2) / 2
		u16 := make([]uint16, pairs)
		for i := 0; i < pairs; i++ {
			u16[i] = binary.BigEndian.Uint16(decoded[2+i*2:])
		}
		return string(utf16.Decode(u16))
	}
	// Try 2-byte CID lookup via ToUnicode CMap when present.
	if len(cmap) > 0 && len(decoded)%2 == 0 {
		var sb strings.Builder
		hits := 0
		pairs := len(decoded) / 2
		for i := 0; i < pairs; i++ {
			code := binary.BigEndian.Uint16(decoded[i*2:])
			if mapped, ok := cmap[code]; ok {
				sb.WriteString(mapped)
				hits++
			}
		}
		if hits > 0 && hits*2 >= pairs {
			return sb.String()
		}
	}
	// Try 1-byte lookup via ToUnicode CMap.
	if len(cmap) > 0 {
		var sb strings.Builder
		hits := 0
		for _, b := range decoded {
			if mapped, ok := cmap[uint16(b)]; ok {
				sb.WriteString(mapped)
				hits++
			}
		}
		if hits > 0 && hits*2 >= len(decoded) {
			return sb.String()
		}
	}
	if utf8.Valid(decoded) {
		return string(decoded)
	}
	return ""
}

func lookAheadOperator(data []byte, pos int, op string) bool {
	for pos < len(data) && (data[pos] == ' ' || data[pos] == '\t' || data[pos] == '\r' || data[pos] == '\n') {
		pos++
	}
	if pos+len(op) > len(data) {
		return false
	}
	if string(data[pos:pos+len(op)]) != op {
		return false
	}
	after := pos + len(op)
	if after < len(data) {
		c := data[after]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
