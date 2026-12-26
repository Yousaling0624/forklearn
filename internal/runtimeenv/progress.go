package runtimeenv

import (
	"bytes"
	"io"
	"regexp"
	"strconv"
	"strings"
)

var (
	ansiPattern    = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]|\x1b\][^\x07\x1b]*(\x07|\x1b\\)`)
	percentPattern = regexp.MustCompile(`(\d{1,3}(?:\.\d+)?)\s*%`)
)

// SplitProgressLines reads streaming command output and splits on both '\r' and '\n'
// (as well as "\r\n") in real time so uv/pip carriage-return progress bars surface
// immediately as individual log lines.
func SplitProgressLines(r io.Reader, emit func(line string)) error {
	if r == nil || emit == nil {
		return nil
	}
	buf := make([]byte, 4096)
	var pending bytes.Buffer

	flush := func() {
		if pending.Len() == 0 {
			return
		}
		raw := pending.String()
		pending.Reset()
		cleaned := cleanProgressLine(raw)
		if cleaned != "" {
			emit(cleaned)
		}
	}

	for {
		n, err := r.Read(buf)
		if n > 0 {
			chunk := buf[:n]
			for i := 0; i < len(chunk); i++ {
				b := chunk[i]
				if b == '\r' || b == '\n' {
					flush()
					continue
				}
				pending.WriteByte(b)
			}
		}
		if err != nil {
			flush()
			if err == io.EOF {
				return nil
			}
			return err
		}
	}
}

func cleanProgressLine(s string) string {
	s = ansiPattern.ReplaceAllString(s, "")
	return strings.TrimSpace(s)
}

// ParsePercent extracts a [0, 1] progress ratio from a log line containing a percentage (e.g., "42%").
func ParsePercent(line string) (float64, bool) {
	m := percentPattern.FindStringSubmatch(line)
	if len(m) < 2 {
		return 0, false
	}
	val, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return 0, false
	}
	if val < 0 {
		val = 0
	}
	if val > 100 {
		val = 100
	}
	return val / 100.0, true
}
