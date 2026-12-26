package importer

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/unicode"
)

// DecodeTextBytes detects UTF-8, UTF-16 (LE/BE with or without BOM), or GB18030
// and decodes the payload into clean UTF-8 with normalized LF line endings.
func DecodeTextBytes(data []byte) (string, string, error) {
	if len(data) == 0 {
		return "", "utf-8", nil
	}

	// 1. UTF-8 BOM.
	if bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}) {
		return normalizeLineEndings(string(data[3:])), "utf-8-bom", nil
	}

	// 2. UTF-16 LE / BE BOM.
	if bytes.HasPrefix(data, []byte{0xFF, 0xFE}) {
		dec := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewDecoder()
		out, err := dec.Bytes(data)
		if err != nil {
			return "", "", fmt.Errorf("decode utf-16le: %w", err)
		}
		return normalizeLineEndings(string(out)), "utf-16le", nil
	}
	if bytes.HasPrefix(data, []byte{0xFE, 0xFF}) {
		dec := unicode.UTF16(unicode.BigEndian, unicode.UseBOM).NewDecoder()
		out, err := dec.Bytes(data)
		if err != nil {
			return "", "", fmt.Errorf("decode utf-16be: %w", err)
		}
		return normalizeLineEndings(string(out)), "utf-16be", nil
	}

	// 3. Heuristic UTF-16 without BOM (alternating NUL bytes on even length).
	if len(data) >= 4 && len(data)%2 == 0 {
		if endian, ok := detectBOMlessUTF16(data); ok {
			dec := unicode.UTF16(endian, unicode.IgnoreBOM).NewDecoder()
			if out, err := dec.Bytes(data); err == nil {
				encName := "utf-16le"
				if endian == unicode.BigEndian {
					encName = "utf-16be"
				}
				return normalizeLineEndings(string(out)), encName, nil
			}
		}
	}

	// 4. Valid UTF-8.
	if utf8.Valid(data) {
		return normalizeLineEndings(string(data)), "utf-8", nil
	}

	// 5. GB18030 fallback (superset of GBK / GB2312 for Chinese TXT files).
	dec := simplifiedchinese.GB18030.NewDecoder()
	out, err := dec.Bytes(data)
	if err != nil {
		return "", "", fmt.Errorf("decode gb18030: %w", err)
	}
	return normalizeLineEndings(string(out)), "gb18030", nil
}

// ParseTextFile reads a .md or .txt file with automatic encoding detection.
func ParseTextFile(path string) (string, string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", "", fmt.Errorf("read text file: %w", err)
	}
	return DecodeTextBytes(raw)
}

func detectBOMlessUTF16(data []byte) (unicode.Endianness, bool) {
	sample := data
	if len(sample) > 512 {
		sample = sample[:512]
	}
	pairs := len(sample) / 2
	if pairs < 2 {
		return unicode.LittleEndian, false
	}
	evenZero, oddZero := 0, 0
	for i := 0; i < pairs*2; i += 2 {
		if sample[i] == 0 {
			evenZero++
		}
		if sample[i+1] == 0 {
			oddZero++
		}
	}
	if oddZero > pairs/3 && evenZero == 0 {
		return unicode.LittleEndian, true
	}
	if evenZero > pairs/3 && oddZero == 0 {
		return unicode.BigEndian, true
	}
	return unicode.LittleEndian, false
}

func normalizeLineEndings(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return s
}
