package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"forklearn/internal/i18n"
	"forklearn/internal/importer"
	"forklearn/internal/runtimeenv"
)

// ProcessStarter abstracts subprocess creation so CLI adapters can be deterministically unit-tested
// with mock streaming child processes without requiring real external CLIs.
type ProcessStarter func(ctx context.Context, exe string, args []string, workDir string, env []string) (*exec.Cmd, error)

// CLIEngine implements Engine for one of the 6 supported local AI Agent CLIs
// with read-only tool sandboxing, materials/ working directory isolation, and streaming JSON parsing.
type CLIEngine struct {
	Kind           CLIID
	Name           string
	ExecutablePath string
	StartProcess   ProcessStarter
}

// NewCLIEngine constructs a read-only CLIEngine for a detected CLIStatus.
func NewCLIEngine(status CLIStatus) *CLIEngine {
	name := status.Name
	if name == "" {
		name = string(status.Kind)
	}
	return &CLIEngine{
		Kind:           status.Kind,
		Name:           name,
		ExecutablePath: status.ExecutablePath,
	}
}

func (e *CLIEngine) ID() string          { return "cli:" + string(e.Kind) }
func (e *CLIEngine) DisplayName() string { return e.Name }

// PromptViaStdin reports whether the CLI kind reads the user prompt from stdin when no
// positional prompt is given. Lecture prompts routinely exceed Windows' 32767-character
// CreateProcess command-line limit, so these CLIs always receive the prompt over stdin.
func PromptViaStdin(kind CLIID) bool {
	switch kind {
	case CLIPi, CLIClaude, CLICodex:
		return true
	default:
		return false
	}
}

// inheritedHarnessEnvVars are injected by an outer Claude Code / Agent SDK host process.
// If ForkLearn is launched from such a host, children inherit them and Claude CLI tries to
// resolve host-managed credentials (provider-managed-by-host + host auth env var) instead of
// its own settings/auth files, failing with "Not logged in" / unrecognized_model. Strip them
// (but never user auth vars such as CLAUDE_CODE_OAUTH_TOKEN or ANTHROPIC_API_KEY/AUTH_TOKEN).
var inheritedHarnessEnvVars = map[string]bool{
	"CLAUDECODE":                            true,
	"CLAUDE_CODE_PROVIDER_MANAGED_BY_HOST":  true,
	"CLAUDE_CODE_HOST_AUTH_ENV_VAR":         true,
	"CLAUDE_CODE_ENTRYPOINT":                true,
	"CLAUDE_CODE_EXECPATH":                  true,
	"CLAUDE_CODE_SSE_PORT":                  true,
	"CLAUDE_CODE_HOST_SESSION_ID":           true,
	"CLAUDE_CODE_SDK_HAS_HOST_AUTH_REFRESH": true,
	"CLAUDE_CODE_CHILD_SESSION":             true,
	"CLAUDE_CODE_CHILD_NOTES_DIR":           true,
	"CLAUDE_CODE_MESSAGING_SOCKET":          true,
	"CLAUDE_CODE_MESSAGING_TOKEN":           true,
	"CLAUDE_CODE_DESKTOP_APP_VERSION":       true,
	"CLAUDE_AGENT_SDK_VERSION":              true,
	"CLAUDE_AGENT_SDK_MCP_NO_PREFIX":        true,
	"AI_AGENT":                              true,
}

// sanitizeCLIEnv builds the child environment, dropping host-injected harness variables
// for Claude so it authenticates with its own configuration.
func sanitizeCLIEnv(kind CLIID, environ []string) []string {
	out := make([]string, 0, len(environ)+2)
	for _, kv := range environ {
		if kind == CLIClaude {
			key := kv
			if i := strings.IndexByte(kv, '='); i >= 0 {
				key = kv[:i]
			}
			if inheritedHarnessEnvVars[key] {
				continue
			}
		}
		out = append(out, kv)
	}
	return append(out, "FORKLEARN_READONLY=1", "NO_COLOR=1")
}

// BuildCommandArgs constructs the read-only CLI invocation arguments for the given CLI kind and prompt.
// Exported so unit tests can assert that every CLI adapter explicitly injects read-only tool/sandbox flags.
// For CLIs with PromptViaStdin the prompt is not placed in args; StreamChat pipes it to stdin.
func (e *CLIEngine) BuildCommandArgs(req ChatRequest, prompt string) []string {
	viaStdin := PromptViaStdin(e.Kind)
	switch e.Kind {
	case CLIPi:
		args := []string{"--mode", "json"}
		if req.DisableTools {
			// Self-contained prompts (structured generation, lecture notes, inline extracted text):
			// skip tool calls, user skills, extensions, MCP servers, context files and session logs.
			args = append(args, "--no-tools", "--no-skills", "--no-extensions", "--no-mcp", "--no-context-files", "--no-session")
		} else {
			args = append(args, "--tools", "read,grep,find,ls")
			if strings.TrimSpace(req.PiSessionFile) != "" {
				args = append(args, "--session", strings.TrimSpace(req.PiSessionFile))
			}
			if strings.TrimSpace(req.PiParentEntryID) != "" {
				args = append(args, "--branch", strings.TrimSpace(req.PiParentEntryID))
			}
		}
		if lvl := strings.TrimSpace(req.ThinkingLevel); lvl != "" {
			args = append(args, "--thinking", lvl)
		}
		if strings.TrimSpace(req.Model) != "" {
			args = append(args, "--model", strings.TrimSpace(req.Model))
		}
		if viaStdin {
			args = append(args, "-p")
		} else {
			args = append(args, "-p", prompt)
		}
		return args

	case CLIClaude:
		args := []string{
			"-p",
			"--output-format", "stream-json",
			"--include-partial-messages",
			"--verbose",
		}
		if !viaStdin {
			args = append(args, prompt)
		}
		if req.DisableTools {
			args = append(args, "--tools", "", "--disable-slash-commands")
		} else {
			args = append(args, "--allowedTools", "Read,Grep,Glob,LS")
		}
		if strings.TrimSpace(req.Model) != "" {
			args = append(args, "--model", strings.TrimSpace(req.Model))
		}
		return args

	case CLICodex:
		args := []string{"exec", "--json", "--sandbox", "read-only"}
		if strings.TrimSpace(req.Model) != "" {
			args = append(args, "--model", strings.TrimSpace(req.Model))
		}
		if !viaStdin {
			args = append(args, prompt)
		}
		return args

	case CLIAgy:
		args := []string{"--output-format", "stream-json", "--sandbox", "read-only"}
		if strings.TrimSpace(req.Model) != "" {
			args = append(args, "--model", strings.TrimSpace(req.Model))
		}
		args = append(args, "-p", prompt)
		return args

	case CLIGemini:
		args := []string{
			"-p", prompt,
			"--output-format", "stream-json",
			"--allowed-tools", "read_file,grep_search,glob,list_directory",
		}
		if strings.TrimSpace(req.Model) != "" {
			args = append(args, "--model", strings.TrimSpace(req.Model))
		}
		return args

	case CLIOpenCode:
		args := []string{"run", "--format", "json"}
		if strings.TrimSpace(req.Model) != "" {
			args = append(args, "--model", strings.TrimSpace(req.Model))
		}
		args = append(args, prompt)
		return args

	default:
		return []string{"-p", prompt}
	}
}

// StreamChat spawns the CLI inside materialsDir (read-only), parses streaming stdout JSON deltas,
// keeps stderr strictly for diagnostics, and emits Chunk.Reset on multi-turn assistant messages.
func (e *CLIEngine) StreamChat(ctx context.Context, req ChatRequest, onChunk func(Chunk)) error {
	if strings.TrimSpace(e.ExecutablePath) == "" {
		return errors.New(i18n.Tf("CLI %s 尚未安装或未配置可执行路径", e.Name))
	}

	workDir := strings.TrimSpace(req.MaterialsDir)
	var cleanupTempDir string
	if workDir == "" {
		tmp, err := os.MkdirTemp("", "forklearn-cli-ro-*")
		if err != nil {
			return fmt.Errorf("create isolated cli dir: %w", err)
		}
		workDir = tmp
		cleanupTempDir = tmp
	} else {
		_ = os.MkdirAll(workDir, 0o755)
	}
	if cleanupTempDir != "" {
		defer os.RemoveAll(cleanupTempDir)
	}

	prompt := NormalizePromptText(req)
	args := e.BuildCommandArgs(req, prompt)
	env := sanitizeCLIEnv(e.Kind, os.Environ())
	viaStdin := PromptViaStdin(e.Kind)

	var (
		cmd *exec.Cmd
		err error
	)
	if e.StartProcess != nil {
		cmd, err = e.StartProcess(ctx, e.ExecutablePath, args, workDir, env)
		if err != nil {
			return err
		}
	} else {
		resolvedExe, resolvedArgs, isBatch := ResolveWindowsCommand(e.ExecutablePath, args)
		if isBatch {
			resolvedArgs = SanitizeBatchArgs(resolvedArgs)
		}
		// Cancellation is handled below so the whole process tree can be terminated before waiting.
		cmd = exec.Command(resolvedExe, resolvedArgs...)
		runtimeenv.HideCommandWindow(cmd)
		cmd.Dir = workDir
		cmd.Env = env
	}
	prepareProcessCommand(cmd)
	if viaStdin {
		// Piping the prompt avoids Windows' 32767-character command-line limit, which large
		// chapter lecture prompts exceed ("The filename or extension is too long").
		cmd.Stdin = strings.NewReader(prompt)
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("cli stdout pipe: %w", err)
	}
	var stderrBuf bytes.Buffer
	cmd.Stderr = &limitedBuffer{buf: &stderrBuf, max: 16 * 1024}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start cli %s: %w", e.Name, err)
	}

	parser := newCLIStreamParser(e.Kind, e.ID(), onChunk)
	parseDone := make(chan error, 1)
	go func() {
		parseDone <- parser.parseStream(stdout)
	}()

	var scanErr error
	select {
	case scanErr = <-parseDone:
	case <-ctx.Done():
		terminateProcessTree(cmd)
		select {
		case <-parseDone:
		case <-time.After(3 * time.Second):
			_ = stdout.Close()
			select {
			case <-parseDone:
			case <-time.After(time.Second):
			}
		}
		waitDone := make(chan struct{})
		go func() {
			_ = cmd.Wait()
			close(waitDone)
		}()
		select {
		case <-waitDone:
		case <-time.After(2 * time.Second):
		}
		return ctx.Err()
	}
	waitErr := cmd.Wait()

	if ctx.Err() != nil {
		return ctx.Err()
	}
	if scanErr != nil {
		return fmt.Errorf("read cli %s stream: %w", e.Name, scanErr)
	}
	if waitErr != nil {
		errDetail := strings.TrimSpace(stderrBuf.String())
		if errDetail != "" {
			return errors.New(i18n.Tf("cli %s 退出异常 (%v): %s", e.Name, waitErr, truncateRunes(errDetail, 300)))
		}
		return fmt.Errorf("%s: %w", i18n.Tf("cli %s 退出异常", e.Name), waitErr)
	}

	if onChunk != nil {
		onChunk(Chunk{
			EngineUsed:    e.ID(),
			PiSessionFile: parser.piSessionFile,
			PiEntryID:     parser.piEntryID,
			Done:          true,
		})
	}
	return nil
}

// GenerateStructured invokes StreamChat and returns the final assembled text (respecting Chunk.Reset).
func (e *CLIEngine) GenerateStructured(ctx context.Context, req StructuredRequest) (string, error) {
	prompt := strings.TrimSpace(req.Prompt)
	if strings.TrimSpace(req.SchemaHint) != "" {
		prompt += i18n.T("\n\n请严格按以下 JSON 结构输出，不要包含多余解释：\n") + strings.TrimSpace(req.SchemaHint)
	}
	var buf strings.Builder
	err := e.StreamChat(ctx, ChatRequest{
		CourseID:     req.CourseID,
		MaterialsDir: req.MaterialsDir,
		SystemPrompt: req.SystemPrompt,
		Prompt:       prompt,
		Model:        req.Model,
		DisableTools: true,
	}, func(ch Chunk) {
		if ch.Reset {
			buf.Reset()
		}
		if ch.Delta != "" {
			buf.WriteString(ch.Delta)
		}
	})
	if err != nil {
		return "", err
	}
	return importer.CleanMarkdownFences(buf.String()), nil
}

// CLIAgentFileRunner adapts CLIEngine to M2's importer.AgentRunner interface so document import
// uses the exact same read-only CLI adapters locked to materials/.
type CLIAgentFileRunner struct {
	StartProcess ProcessStarter
}

// maxInlineParseTextRunes caps pre-extracted text embedded directly in the CLI prompt.
// Windows CreateProcess limits the whole command line to 32767 UTF-16 code units, so larger
// documents are left on disk for the agent to read instead.
const maxInlineParseTextRunes = 24000

// ParseFile asks the selected CLI agent to convert relPath into clean Markdown.
// Pre-extracted plain text (.extracted.txt) is embedded inline with tools disabled, which avoids
// slow multi-round read/grep exploration; binary files are staged in their own isolated stage
// directory so the agent only sees the single file it was asked to parse.
func (r *CLIAgentFileRunner) ParseFile(ctx context.Context, materialsDir string, relPath string, candidate importer.AgentCandidate) (string, error) {
	kind := CLIID(strings.ToLower(strings.TrimSpace(candidate.Kind)))
	if kind == "" {
		kind = CLIID(strings.ToLower(strings.TrimSpace(candidate.Name)))
	}
	eng := &CLIEngine{
		Kind:           kind,
		Name:           candidate.Name,
		ExecutablePath: candidate.Command,
		StartProcess:   r.StartProcess,
	}

	fullPath := filepath.Join(materialsDir, filepath.FromSlash(relPath))
	stageDir := filepath.Dir(fullPath)
	if stageDir == "" || stageDir == "." {
		stageDir = materialsDir
	}
	baseName := filepath.Base(relPath)

	req := ChatRequest{
		MaterialsDir:  stageDir,
		ThinkingLevel: "low",
	}
	var prompt string
	if strings.HasSuffix(strings.ToLower(baseName), ".extracted.txt") {
		if raw, readErr := os.ReadFile(fullPath); readErr == nil {
			text := strings.TrimSpace(string(raw))
			if text != "" && utf8.RuneCountInString(text) <= maxInlineParseTextRunes {
				req.DisableTools = true
				prompt = i18n.Tf(
					"以下是文档 `%s` 的原始提取文本，请将其完整整理为结构清晰、保留标题层级、列表、表格与公式的 Markdown 教材内容（不添加多余前后缀说明）。直接输出 Markdown，不要使用代码围栏。若内容完全为乱码或无法辨识，请仅在第一行输出 `PARSE_ERROR: <原因>`。\n\n---\n%s",
					strings.TrimSuffix(baseName, ".extracted.txt"), text,
				)
			}
		}
	}
	if prompt == "" {
		// The agent runs with cwd locked to the stage dir containing only this one file.
		prompt = i18n.Tf(
			"请以只读方式读取当前目录下的文件 `%s`，将其完整整理为结构清晰的 Markdown 教材内容（保留章节标题、列表、表格与公式，不添加多余前后缀说明）。若文件损坏、加密或完全无法读取，请仅在第一行输出 `PARSE_ERROR: <原因>`。",
			baseName,
		)
	}

	req.Prompt = prompt

	var out strings.Builder
	err := eng.StreamChat(ctx, req, func(ch Chunk) {
		if ch.Reset {
			out.Reset()
		}
		if ch.Delta != "" {
			out.WriteString(ch.Delta)
		}
	})
	if err != nil {
		return "", err
	}
	return out.String(), nil
}

type cliStreamParser struct {
	kind          CLIID
	engineID      string
	onChunk       func(Chunk)
	emittedText   bool
	activeItemID  string
	activeItemLen int
	piSessionFile string
	piEntryID     string
}

func newCLIStreamParser(kind CLIID, engineID string, onChunk func(Chunk)) *cliStreamParser {
	return &cliStreamParser{
		kind:     kind,
		engineID: engineID,
		onChunk:  onChunk,
	}
}

func (p *cliStreamParser) emitDelta(delta string) {
	if delta == "" {
		return
	}
	p.emittedText = true
	if p.onChunk != nil {
		p.onChunk(Chunk{
			Delta:         delta,
			EngineUsed:    p.engineID,
			PiSessionFile: p.piSessionFile,
			PiEntryID:     p.piEntryID,
		})
	}
}

func (p *cliStreamParser) emitResetIfNeeded() {
	if !p.emittedText {
		return
	}
	p.emittedText = false
	p.activeItemLen = 0
	if p.onChunk != nil {
		p.onChunk(Chunk{
			Reset:         true,
			EngineUsed:    p.engineID,
			PiSessionFile: p.piSessionFile,
			PiEntryID:     p.piEntryID,
		})
	}
}

func (p *cliStreamParser) parseStream(r io.Reader) error {
	scanner := bufio.NewScanner(r)
	// Support large JSON lines up to 4 MiB.
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		p.parseLine(line)
	}
	if err := scanner.Err(); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

func (p *cliStreamParser) parseLine(line string) {
	var obj map[string]any
	if err := json.Unmarshal([]byte(line), &obj); err != nil {
		// Ignore non-JSON diagnostic lines on stdout; never mix raw logs into structured CLI output
		// unless it's plain text fallback when no JSON protocol was used.
		return
	}

	// Capture Pi session metadata whenever present.
	if sf := strField(obj, "sessionFile", "session_file"); sf != "" {
		p.piSessionFile = sf
	}
	if eid := strField(obj, "entryId", "entry_id"); eid != "" {
		p.piEntryID = eid
	}

	switch p.kind {
	case CLIPi:
		p.parsePiEvent(obj)
	case CLIClaude:
		p.parseClaudeEvent(obj)
	case CLICodex:
		p.parseCodexEvent(obj)
	case CLIAgy:
		p.parseAgyEvent(obj)
	case CLIGemini:
		p.parseGeminiEvent(obj)
	case CLIOpenCode:
		p.parseOpenCodeEvent(obj)
	default:
		p.parseGenericEvent(obj)
	}
}

func (p *cliStreamParser) parsePiEvent(obj map[string]any) {
	evType := strField(obj, "type")
	switch evType {
	case "message_start":
		role := strField(obj, "role")
		if msg, ok := obj["message"].(map[string]any); ok && role == "" {
			role = strField(msg, "role")
		}
		if role == "" || role == "assistant" {
			p.emitResetIfNeeded()
		}
	case "message_update":
		// Pi --mode json emits assistantMessageEvent { type: "text_delta", delta: "..." }
		// or direct { delta: "..." } / { text_delta: "..." }.
		if ame, ok := obj["assistantMessageEvent"].(map[string]any); ok {
			if strField(ame, "type") == "text_delta" {
				p.emitDelta(strField(ame, "delta", "text"))
				return
			}
		}
		if d := strField(obj, "text_delta", "delta"); d != "" {
			p.emitDelta(d)
		}
	case "text_delta":
		p.emitDelta(strField(obj, "delta", "text"))
	case "message_end":
		if msg, ok := obj["message"].(map[string]any); ok {
			if eid := strField(msg, "entryId", "entry_id", "id"); eid != "" && p.piEntryID == "" {
				p.piEntryID = eid
			}
		}
	}
}

func (p *cliStreamParser) parseClaudeEvent(obj map[string]any) {
	evType := strField(obj, "type")
	switch evType {
	case "stream_event":
		ev, ok := obj["event"].(map[string]any)
		if !ok {
			return
		}
		switch strField(ev, "type") {
		case "message_start":
			p.emitResetIfNeeded()
		case "content_block_delta":
			if delta, ok := ev["delta"].(map[string]any); ok {
				if strField(delta, "type") == "text_delta" || strField(delta, "text") != "" {
					p.emitDelta(strField(delta, "text", "delta"))
				}
			}
		}
	case "content_block_delta":
		if delta, ok := obj["delta"].(map[string]any); ok {
			p.emitDelta(strField(delta, "text", "delta"))
		}
	case "assistant":
		// Fallback when partial messages were not emitted for this turn.
		if !p.emittedText {
			if msg, ok := obj["message"].(map[string]any); ok {
				if txt := extractContentArrayText(msg["content"]); txt != "" {
					p.emitDelta(txt)
				}
			}
		}
	case "result":
		if !p.emittedText {
			if txt := strField(obj, "result", "text"); txt != "" {
				p.emitDelta(txt)
			}
		}
	}
}

func (p *cliStreamParser) parseCodexEvent(obj map[string]any) {
	evType := strField(obj, "type")
	switch evType {
	case "item.started":
		if item, ok := obj["item"].(map[string]any); ok {
			if strField(item, "type") == "agent_message" {
				itemID := strField(item, "id")
				if p.emittedText && itemID != "" && itemID != p.activeItemID {
					p.emitResetIfNeeded()
				}
				p.activeItemID = itemID
				p.activeItemLen = 0
			}
		}
	case "item.delta":
		if itemType := strField(obj, "item_type"); itemType != "" && itemType != "agent_message" {
			return
		}
		itemID := strField(obj, "item_id")
		if p.emittedText && itemID != "" && p.activeItemID != "" && itemID != p.activeItemID {
			p.emitResetIfNeeded()
		}
		if itemID != "" {
			p.activeItemID = itemID
		}
		if delta := strField(obj, "delta", "text"); delta != "" {
			p.activeItemLen += len(delta)
			p.emitDelta(delta)
		}
	case "item.updated", "item.completed":
		item, ok := obj["item"].(map[string]any)
		if !ok {
			return
		}
		if strField(item, "type") != "agent_message" {
			return
		}
		itemID := strField(item, "id")
		if p.emittedText && itemID != "" && p.activeItemID != "" && itemID != p.activeItemID {
			p.emitResetIfNeeded()
		}
		if itemID != "" {
			p.activeItemID = itemID
		}
		fullText := strField(item, "text")
		if fullText == "" {
			fullText = extractContentArrayText(item["content"])
		}
		if len(fullText) > p.activeItemLen {
			delta := fullText[p.activeItemLen:]
			p.activeItemLen = len(fullText)
			p.emitDelta(delta)
		}
	}
}

func (p *cliStreamParser) parseAgyEvent(obj map[string]any) {
	evType := strField(obj, "type")
	switch evType {
	case "message_start", "turn_start":
		p.emitResetIfNeeded()
	case "stream_event":
		p.parseClaudeEvent(obj)
	case "text_delta", "content_delta", "message_delta", "delta":
		p.emitDelta(strField(obj, "delta", "text", "content"))
	case "assistant", "message":
		if strField(obj, "role") == "user" {
			return
		}
		if d := strField(obj, "delta"); d != "" {
			p.emitDelta(d)
		} else if !p.emittedText {
			p.emitDelta(strField(obj, "content", "text"))
		}
	case "result":
		if !p.emittedText {
			p.emitDelta(strField(obj, "result", "text", "content"))
		}
	}
}

func (p *cliStreamParser) parseGeminiEvent(obj map[string]any) {
	evType := strField(obj, "type")
	switch evType {
	case "message_start":
		p.emitResetIfNeeded()
	case "message":
		if strField(obj, "role") == "user" {
			return
		}
		if isDelta, _ := obj["delta"].(bool); isDelta {
			p.emitDelta(strField(obj, "content", "text"))
			return
		}
		if d := strField(obj, "delta"); d != "" {
			p.emitDelta(d)
			return
		}
		if !p.emittedText {
			p.emitDelta(strField(obj, "content", "text"))
		}
	case "content_delta", "text_delta":
		p.emitDelta(strField(obj, "delta", "text", "content"))
	case "result":
		if !p.emittedText {
			p.emitDelta(strField(obj, "response", "result", "text"))
		}
	}
}

func (p *cliStreamParser) parseOpenCodeEvent(obj map[string]any) {
	evType := strField(obj, "type")
	switch evType {
	case "step_start", "message_start":
		p.emitResetIfNeeded()
	case "text":
		if part, ok := obj["part"].(map[string]any); ok {
			p.emitDelta(strField(part, "text", "delta"))
			return
		}
		p.emitDelta(strField(obj, "text", "delta"))
	case "text_delta", "delta":
		p.emitDelta(strField(obj, "delta", "text"))
	}
}

func (p *cliStreamParser) parseGenericEvent(obj map[string]any) {
	if d := strField(obj, "delta", "text_delta", "text", "content"); d != "" {
		p.emitDelta(d)
	}
}

func strField(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s, ok := v.(string); ok && s != "" {
				return s
			}
		}
	}
	return ""
}

func extractContentArrayText(raw any) string {
	arr, ok := raw.([]any)
	if !ok {
		return ""
	}
	var b strings.Builder
	for _, elem := range arr {
		m, ok := elem.(map[string]any)
		if !ok {
			continue
		}
		if t := strField(m, "text", "content"); t != "" {
			b.WriteString(t)
		}
	}
	return b.String()
}

type limitedBuffer struct {
	buf *bytes.Buffer
	max int
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	if l.buf.Len() < l.max {
		remain := l.max - l.buf.Len()
		if len(p) > remain {
			l.buf.Write(p[:remain])
		} else {
			l.buf.Write(p)
		}
	}
	return len(p), nil
}
