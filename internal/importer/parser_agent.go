package importer

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"forklearn/internal/i18n"
)

const agentPerCandidateTimeout = 5 * time.Minute

var (
	// ErrNoAgentAvailable indicates no logged-in CLI agent or text model parser is configured.
	ErrNoAgentAvailable = errors.New("未检测到可用的已登录 AI Agent 引擎")
	// ErrParseError wraps an explicit PARSE_ERROR returned by an AI agent.
	ErrParseError = errors.New("AI Agent 返回解析错误")
)

// AgentCandidate describes a local CLI agent available for document parsing.
type AgentCandidate struct {
	Name      string
	Kind      string
	Command   string
	Available bool
	LoggedIn  bool
	IsActive  bool
}

// AgentRunner invokes a CLI agent with workDir locked to materials/ and relPath pointing
// to the staged copy of the source file inside materials/.
type AgentRunner interface {
	ParseFile(ctx context.Context, materialsDir string, relPath string, candidate AgentCandidate) (string, error)
}

// TextModelParser converts plain text extracted from text-readable documents via an HTTP/custom model source.
type TextModelParser interface {
	ParseText(ctx context.Context, fileName string, rawText string) (string, error)
}

// AgentFileParser coordinates read-only CLI agent file parsing (with automatic failover across
// logged-in agents) and optional plain-text model source extraction.
type AgentFileParser struct {
	Candidates      []AgentCandidate
	Runner          AgentRunner
	TextModel       TextModelParser
	PreferTextModel bool
}

// CleanMarkdownFences strips outer ```markdown / ```md / ``` fenced blocks emitted by LLMs.
func CleanMarkdownFences(raw string) string {
	s := strings.TrimSpace(normalizeLineEndings(raw))
	if !strings.HasPrefix(s, "```") {
		return s
	}
	lines := strings.Split(s, "\n")
	if len(lines) < 2 {
		return s
	}
	first := strings.TrimSpace(lines[0])
	if !strings.HasPrefix(first, "```") {
		return s
	}
	last := strings.TrimSpace(lines[len(lines)-1])
	if last != "```" {
		return s
	}
	return strings.TrimSpace(strings.Join(lines[1:len(lines)-1], "\n"))
}

// CheckParseError detects a PARSE_ERROR sentinel emitted by an AI agent when a file is unreadable.
func CheckParseError(raw string) (string, bool) {
	cleaned := CleanMarkdownFences(raw)
	for _, line := range strings.Split(cleaned, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		upper := strings.ToUpper(trimmed)
		if strings.HasPrefix(upper, "PARSE_ERROR") {
			detail := strings.TrimSpace(strings.TrimPrefix(trimmed[len("PARSE_ERROR"):], ":"))
			if detail == "" {
				detail = i18n.T("无法解析该文档内容")
			}
			return detail, true
		}
		// Only inspect the first non-empty line for the PARSE_ERROR sentinel.
		break
	}
	return "", false
}

// CheckAgentRefusal detects meta-responses where a CLI agent indicates it received
// an empty/truncated prompt or asks for instructions instead of returning document content.
func CheckAgentRefusal(raw string) bool {
	s := strings.TrimSpace(CleanMarkdownFences(raw))
	if s == "" {
		return true
	}
	// Only flag short meta-replies (< 600 runes) containing clear refusal/missing-prompt markers.
	if len([]rune(s)) > 600 {
		return false
	}
	for _, marker := range []string{
		"没有具体内容",
		"没有收到具体问题",
		"请告诉我具体任务",
		"我已准备好承担",
		"粘贴时被截断",
	} {
		if strings.Contains(s, marker) {
			return true
		}
	}
	return false
}

// Parse stages srcPath into a temporary subdirectory under materialsDir (automatically cleaned up),
// runs the active CLI agent first and fails over to other logged-in agents, and optionally falls back
// to TextModelParser for text-extractable formats.
func (p *AgentFileParser) Parse(ctx context.Context, materialsDir, srcPath, assetsDir, assetPrefix string) (string, string, []string, error) {
	if p == nil {
		return "", "", nil, ErrNoAgentAvailable
	}

	// Pre-extract clean UTF-8 text from text-readable documents (PDF via ToUnicode CMap,
	// DOCX/PPTX via pure-Go OOXML) so CLI agents receive plain text inline instead of
	// slowly poking at binary files with read/grep tools.
	ext := strings.ToLower(filepath.Ext(srcPath))
	var preExtractedText string
	var preExtractedAssets []string
	switch ext {
	case ".pdf":
		if txt, pdfErr := ParsePDFBuiltin(srcPath); pdfErr == nil && IsReadableText(txt) {
			preExtractedText = txt
		}
	case ".docx":
		if txt, assets, dErr := ParseDOCX(srcPath, assetsDir, assetPrefix); dErr == nil && strings.TrimSpace(txt) != "" {
			preExtractedText = txt
			preExtractedAssets = assets
		}
	case ".pptx":
		if txt, assets, pErr := ParsePPTX(srcPath, assetsDir, assetPrefix); pErr == nil && strings.TrimSpace(txt) != "" {
			preExtractedText = txt
			preExtractedAssets = assets
		}
	}

	var lastErr error
	tryTextModel := func() (string, string, []string, error, bool) {
		if p.TextModel == nil {
			return "", "", nil, nil, false
		}
		var rawText string
		var assets []string
		var extractErr error
		switch ext {
		case ".pdf":
			if preExtractedText != "" {
				rawText = preExtractedText
			} else {
				extractErr = ErrPDFNotReadable
			}
		case ".docx":
			if preExtractedText != "" {
				rawText, assets = preExtractedText, preExtractedAssets
			} else {
				rawText, assets, extractErr = ParseDOCX(srcPath, assetsDir, assetPrefix)
			}
		case ".pptx":
			if preExtractedText != "" {
				rawText, assets = preExtractedText, preExtractedAssets
			} else {
				rawText, assets, extractErr = ParsePPTX(srcPath, assetsDir, assetPrefix)
			}
		case ".md", ".markdown", ".txt":
			rawText, _, extractErr = ParseTextFile(srcPath)
		default:
			extractErr = errors.New("binary format requires CLI agent or converter")
		}
		if extractErr != nil || strings.TrimSpace(rawText) == "" {
			return "", "", assets, nil, false
		}
		out, err := p.TextModel.ParseText(ctx, filepath.Base(srcPath), rawText)
		if err != nil {
			return "", "", assets, fmt.Errorf("text model parse: %w", err), true
		}
		if detail, isErr := CheckParseError(out); isErr {
			return "", "", assets, fmt.Errorf("%w: %s", ErrParseError, detail), true
		}
		cleaned := CleanMarkdownFences(out)
		if cleaned != "" {
			return cleaned, "agent:text_model", assets, nil, true
		}
		return "", "", assets, nil, false
	}

	if p.PreferTextModel && p.TextModel != nil {
		if md, used, assets, err, handled := tryTextModel(); handled {
			if err == nil {
				return md, used, assets, nil
			}
			if errors.Is(err, ErrParseError) {
				return "", "", assets, err
			}
			lastErr = err
		}
	}

	ordered := orderAgentCandidates(p.Candidates)
	var unsupportedBinaryErr error
	if preExtractedText == "" && len(ordered) > 0 {
		if filtered, ok := filterBinaryCapableCandidates(ordered, ext); ok {
			ordered = filtered
			if len(ordered) == 0 {
				if ext == ".pdf" {
					unsupportedBinaryErr = errors.New(i18n.T("该 PDF 未能提取可读文本（可能为扫描件或图片型 PDF），当前可用的纯文本 AI 引擎无法直接读取二进制 PDF；请改用支持原生读取 PDF 的 Claude/Gemini 引擎，或安装 MinerU / MarkItDown 后重试"))
				} else {
					unsupportedBinaryErr = errors.New(i18n.Tf("旧版二进制格式 %s 无法由纯文本 AI 引擎直接读取；请安装 MinerU / MarkItDown，或先将其另存为 .docx / .pptx 后重试", ext))
				}
			}
		}
	}
	if unsupportedBinaryErr != nil {
		lastErr = unsupportedBinaryErr
	}
	var parseErr error

	if len(ordered) > 0 && p.Runner != nil {
		if err := os.MkdirAll(materialsDir, 0o755); err != nil {
			return "", "", nil, fmt.Errorf("ensure materials dir: %w", err)
		}
		stageDirName := "agent_import_" + randomHexID(4)
		stageDir := filepath.Join(materialsDir, stageDirName)
		if err := os.MkdirAll(stageDir, 0o755); err != nil {
			return "", "", nil, fmt.Errorf("create agent stage dir: %w", err)
		}
		defer os.RemoveAll(stageDir)

		baseName := filepath.Base(srcPath)
		stagedPath := filepath.Join(stageDir, baseName)
		if err := copyFileBytes(srcPath, stagedPath); err != nil {
			return "", "", nil, fmt.Errorf("stage file for agent: %w", err)
		}
		relPath := filepath.ToSlash(filepath.Join(stageDirName, baseName))
		if preExtractedText != "" {
			txtName := strings.TrimSuffix(baseName, filepath.Ext(baseName)) + ".extracted.txt"
			if wErr := os.WriteFile(filepath.Join(stageDir, txtName), []byte(preExtractedText), 0o644); wErr == nil {
				relPath = filepath.ToSlash(filepath.Join(stageDirName, txtName))
			}
		}

		for _, cand := range ordered {
			if ctx.Err() != nil {
				return "", "", nil, ctx.Err()
			}
			candCtx, cancel := context.WithTimeout(ctx, agentPerCandidateTimeout)
			rawOut, err := p.Runner.ParseFile(candCtx, materialsDir, relPath, cand)
			cancel()
			if err != nil {
				if ctx.Err() != nil {
					return "", "", nil, ctx.Err()
				}
				lastErr = fmt.Errorf("agent %s: %w", cand.Name, err)
				continue
			}
			if detail, isErr := CheckParseError(rawOut); isErr {
				parseErr = fmt.Errorf("%w: %s", ErrParseError, detail)
				lastErr = parseErr
				continue
			}
			cleaned := CleanMarkdownFences(rawOut)
			if cleaned == "" || CheckAgentRefusal(cleaned) {
				lastErr = errors.New(i18n.Tf("agent %s 返回空内容或无效元回复", cand.Name))
				continue
			}
			return cleaned, "agent:" + cand.Name, nil, nil
		}
	}

	// If an explicit PARSE_ERROR was returned by an agent and no other agent succeeded, propagate it.
	if parseErr != nil {
		return "", "", nil, parseErr
	}

	// Optional plain-text model source fallback for text-extractable formats (PDF/DOCX/PPTX/TXT/MD).
	if !p.PreferTextModel && p.TextModel != nil {
		if md, used, assets, err, handled := tryTextModel(); handled {
			return md, used, assets, err
		}
	}

	if lastErr != nil {
		return "", "", nil, lastErr
	}
	return "", "", nil, ErrNoAgentAvailable
}

// cliReadsBinaryNatively reports whether a CLI agent can natively read a binary file
// (e.g. scanned PDF) without a pre-extracted text layer.
func cliReadsBinaryNatively(cand AgentCandidate, ext string) bool {
	kind := strings.ToLower(strings.TrimSpace(cand.Kind))
	if kind == "" {
		kind = strings.ToLower(strings.TrimSpace(cand.Name))
	}
	switch ext {
	case ".pdf":
		// Claude Code Read and Gemini read_file understand PDFs natively; text-only agents (Pi, Codex, OpenCode, Agy) cannot.
		return kind == "claude" || kind == "gemini"
	case ".doc", ".ppt":
		return false
	default:
		return true
	}
}

// filterBinaryCapableCandidates drops candidates that cannot read a binary-only document.
// The second return value is true when the extension is a known binary format subject to filtering.
func filterBinaryCapableCandidates(cands []AgentCandidate, ext string) ([]AgentCandidate, bool) {
	if ext != ".pdf" && ext != ".doc" && ext != ".ppt" {
		return cands, false
	}
	kept := make([]AgentCandidate, 0, len(cands))
	for _, c := range cands {
		if cliReadsBinaryNatively(c, ext) {
			kept = append(kept, c)
		}
	}
	return kept, true
}

func orderAgentCandidates(cands []AgentCandidate) []AgentCandidate {
	var active []AgentCandidate
	var others []AgentCandidate
	var allAvailable []AgentCandidate
	for _, c := range cands {
		if !c.Available {
			continue
		}
		allAvailable = append(allAvailable, c)
		if c.IsActive {
			// Always honor an installed CLI explicitly selected by the user,
			// even if static auth-file heuristics didn't detect its login state.
			active = append(active, c)
			continue
		}
		if c.LoggedIn {
			others = append(others, c)
		}
	}
	if len(active) == 0 && len(others) == 0 {
		// Fall back to installed CLIs when static auth-file heuristics missed an OS-keychain login.
		return allAvailable
	}
	return append(active, others...)
}

func copyFileBytes(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func randomHexID(nBytes int) string {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return "0000"
	}
	return hex.EncodeToString(buf)
}
