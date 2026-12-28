package ai_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"forklearn/internal/ai"
	"forklearn/internal/importer"
	"forklearn/internal/model"
	"forklearn/internal/store"
)

// TestHelperProcess is invoked as a mock CLI subprocess by CLI streaming tests.
func TestHelperProcess(t *testing.T) {
	if os.Getenv("FORKLEARN_MOCK_CLI") != "1" {
		return
	}
	mode := os.Getenv("FORKLEARN_MOCK_MODE")
	if stdinFile := os.Getenv("FORKLEARN_MOCK_STDIN_FILE"); stdinFile != "" {
		data, _ := io.ReadAll(os.Stdin)
		_ = os.WriteFile(stdinFile, data, 0o644)
	}
	switch mode {
	case "pi_multiturn":
		// Emit stderr diagnostic noise that must NOT appear in answer stream.
		fmt.Fprintln(os.Stderr, "[pi debug] loading read-only tools")
		fmt.Println(`{"type":"session","sessionFile":"/tmp/pi-sess.jsonl"}`)
		fmt.Println(`{"type":"message_start","role":"assistant"}`)
		fmt.Println(`{"type":"message_update","assistantMessageEvent":{"type":"text_delta","delta":"先读取教材目录…"}}`)
		// Second assistant turn resets intermediate narration.
		fmt.Println(`{"type":"message_start","role":"assistant"}`)
		fmt.Println(`{"type":"message_update","assistantMessageEvent":{"type":"text_delta","delta":"缩放点积注意力"}}`)
		fmt.Println(`{"type":"message_update","assistantMessageEvent":{"type":"text_delta","delta":"公式为 Softmax(QK^T/sqrt(d_k))V"}}`)
		fmt.Println(`{"type":"message_end","entryId":"entry_pi_42"}`)
	case "claude_stream":
		fmt.Fprintln(os.Stderr, "[claude stderr] trace info")
		fmt.Println(`{"type":"stream_event","event":{"type":"message_start"}}`)
		fmt.Println(`{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"思考中"}}}`)
		fmt.Println(`{"type":"stream_event","event":{"type":"message_start"}}`)
		fmt.Println(`{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"多头注意力"}}}`)
		fmt.Println(`{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"并行学习子空间表示。"}}}`)
	case "codex_stream":
		fmt.Println(`{"type":"item.started","item":{"id":"m1","type":"agent_message"}}`)
		fmt.Println(`{"type":"item.updated","item":{"id":"m1","type":"agent_message","text":"检查文件中"}}`)
		fmt.Println(`{"type":"item.started","item":{"id":"m2","type":"agent_message"}}`)
		fmt.Println(`{"type":"item.updated","item":{"id":"m2","type":"agent_message","text":"残差连接"}}`)
		fmt.Println(`{"type":"item.completed","item":{"id":"m2","type":"agent_message","text":"残差连接缓解梯度消失。"}}`)
	case "agy_stream":
		fmt.Println(`{"type":"message_start"}`)
		fmt.Println(`{"type":"text_delta","delta":"中间步骤"}`)
		fmt.Println(`{"type":"message_start"}`)
		fmt.Println(`{"type":"text_delta","delta":"层归一化稳定训练。"}`)
	case "partial_then_fail":
		fmt.Println(`{"type":"message_update","assistantMessageEvent":{"type":"text_delta","delta":"半截未完成的输出..."}}`)
		fmt.Fprintln(os.Stderr, "upstream connection reset by peer")
		os.Exit(1)
	case "stream_then_hang":
		fmt.Println(`{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"部分输出"}}}`)
		time.Sleep(30 * time.Second)
	}
	os.Exit(0)
}

func mockProcessStarter(mode string, capturedWorkDir *string, capturedArgs *[]string) ai.ProcessStarter {
	return func(ctx context.Context, _ string, args []string, workDir string, env []string) (*exec.Cmd, error) {
		if capturedWorkDir != nil {
			*capturedWorkDir = workDir
		}
		if capturedArgs != nil {
			*capturedArgs = append([]string(nil), args...)
		}
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=TestHelperProcess")
		cmd.Dir = workDir
		cmd.Env = append(append([]string(nil), env...),
			"FORKLEARN_MOCK_CLI=1",
			"FORKLEARN_MOCK_MODE="+mode,
		)
		return cmd, nil
	}
}

// mockProcessStarterCapturingStdin is like mockProcessStarter but asks the mock child to
// persist everything it receives on stdin to stdinFile for assertions.
func mockProcessStarterCapturingStdin(mode string, capturedWorkDir *string, capturedArgs *[]string, stdinFile string) ai.ProcessStarter {
	return func(ctx context.Context, _ string, args []string, workDir string, env []string) (*exec.Cmd, error) {
		if capturedWorkDir != nil {
			*capturedWorkDir = workDir
		}
		if capturedArgs != nil {
			*capturedArgs = append([]string(nil), args...)
		}
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=TestHelperProcess")
		cmd.Dir = workDir
		cmd.Env = append(append([]string(nil), env...),
			"FORKLEARN_MOCK_CLI=1",
			"FORKLEARN_MOCK_MODE="+mode,
			"FORKLEARN_MOCK_STDIN_FILE="+stdinFile,
		)
		return cmd, nil
	}
}

// blockingProcessStarter deliberately does not use exec.CommandContext: it verifies that
// CLIEngine cancels a hanging subprocess itself (without relying on CommandContext).
func blockingProcessStarter(mode string) ai.ProcessStarter {
	return func(_ context.Context, _ string, _ []string, workDir string, env []string) (*exec.Cmd, error) {
		cmd := exec.Command(os.Args[0], "-test.run=TestHelperProcess")
		cmd.Dir = workDir
		cmd.Env = append(append([]string(nil), env...),
			"FORKLEARN_MOCK_CLI=1",
			"FORKLEARN_MOCK_MODE="+mode,
		)
		return cmd, nil
	}
}

func TestCLIStreamCancellationKillsHangingProcess(t *testing.T) {
	eng := &ai.CLIEngine{
		Kind:           ai.CLIClaude,
		Name:           "claude",
		ExecutablePath: "mock-claude",
		StartProcess:   blockingProcessStarter("stream_then_hang"),
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	gotDelta := make(chan struct{})
	var once sync.Once
	done := make(chan error, 1)
	go func() {
		done <- eng.StreamChat(ctx, ai.ChatRequest{MaterialsDir: t.TempDir(), Prompt: "hang"}, func(ch ai.Chunk) {
			if ch.Delta != "" {
				once.Do(func() { close(gotDelta) })
			}
		})
	}()

	select {
	case <-gotDelta:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for partial stream before cancel")
	}

	cancelStart := time.Now()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled after cancel, got %v", err)
		}
		if elapsed := time.Since(cancelStart); elapsed > 4*time.Second {
			t.Fatalf("cancellation took too long: %v", elapsed)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("StreamChat hung after context cancellation")
	}
}

func TestCLIReadOnlyFlagsAndStreamingProtocols(t *testing.T) {
	materialsDir := t.TempDir()

	cases := []struct {
		name        string
		kind        ai.CLIID
		mode        string
		mustHaveArg string
		wantFinal   string
		wantResets  int
		wantPiEntry string
		wantPiSess  string
	}{
		{
			name:        "Pi multi-turn reset + entryId + read-only tools",
			kind:        ai.CLIPi,
			mode:        "pi_multiturn",
			mustHaveArg: "read,grep,find,ls",
			wantFinal:   "缩放点积注意力公式为 Softmax(QK^T/sqrt(d_k))V",
			wantResets:  1,
			wantPiEntry: "entry_pi_42",
			wantPiSess:  "/tmp/pi-sess.jsonl",
		},
		{
			name:        "Claude stream-json partial messages + reset + allowedTools",
			kind:        ai.CLIClaude,
			mode:        "claude_stream",
			mustHaveArg: "Read,Grep,Glob,LS",
			wantFinal:   "多头注意力并行学习子空间表示。",
			wantResets:  1,
		},
		{
			name:        "Codex exec json + read-only sandbox + item reset",
			kind:        ai.CLICodex,
			mode:        "codex_stream",
			mustHaveArg: "read-only",
			wantFinal:   "残差连接缓解梯度消失。",
			wantResets:  1,
		},
		{
			name:        "Agy stream-json + read-only sandbox + reset",
			kind:        ai.CLIAgy,
			mode:        "agy_stream",
			mustHaveArg: "read-only",
			wantFinal:   "层归一化稳定训练。",
			wantResets:  1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotDir string
			var gotArgs []string
			eng := &ai.CLIEngine{
				Kind:           tc.kind,
				Name:           string(tc.kind),
				ExecutablePath: "mock-" + string(tc.kind),
				StartProcess:   mockProcessStarter(tc.mode, &gotDir, &gotArgs),
			}

			var assembled strings.Builder
			resets := 0
			var lastPiEntry, lastPiSess string
			err := eng.StreamChat(context.Background(), ai.ChatRequest{
				MaterialsDir: materialsDir,
				Prompt:       "解释核心概念",
			}, func(ch ai.Chunk) {
				if ch.Reset {
					resets++
					assembled.Reset()
				}
				if ch.Delta != "" {
					assembled.WriteString(ch.Delta)
				}
				if ch.PiEntryID != "" {
					lastPiEntry = ch.PiEntryID
				}
				if ch.PiSessionFile != "" {
					lastPiSess = ch.PiSessionFile
				}
			})
			if err != nil {
				t.Fatalf("StreamChat error: %v", err)
			}
			if gotDir != materialsDir {
				t.Fatalf("expected cmd.Dir locked to %q, got %q", materialsDir, gotDir)
			}
			joinedArgs := strings.Join(gotArgs, " ")
			if !strings.Contains(joinedArgs, tc.mustHaveArg) {
				t.Fatalf("expected read-only arg %q in %v", tc.mustHaveArg, gotArgs)
			}
			if resets != tc.wantResets {
				t.Fatalf("expected %d resets, got %d", tc.wantResets, resets)
			}
			if assembled.String() != tc.wantFinal {
				t.Fatalf("expected final text %q, got %q", tc.wantFinal, assembled.String())
			}
			if strings.Contains(assembled.String(), "stderr") || strings.Contains(assembled.String(), "debug") {
				t.Fatalf("stderr leaked into answer stream: %q", assembled.String())
			}
			if tc.wantPiEntry != "" && lastPiEntry != tc.wantPiEntry {
				t.Fatalf("expected Pi entryId %q, got %q", tc.wantPiEntry, lastPiEntry)
			}
			if tc.wantPiSess != "" && lastPiSess != tc.wantPiSess {
				t.Fatalf("expected Pi sessionFile %q, got %q", tc.wantPiSess, lastPiSess)
			}
		})
	}
}

func TestOpenAIProviderSSEModelsAndConnection(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk-test-123" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/v1/models":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"id":"gpt-4o-mini"},{"id":"deepseek-chat"}]}`))
		case "/v1/chat/completions":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if stream, _ := body["stream"].(bool); !stream {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"OK"}}]}`))
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			flusher, _ := w.(http.Flusher)
			events := []string{
				`data: {"choices":[{"delta":{"content":"Transformer "}}]}`,
				`data: {"choices":[{"delta":{"content":"核心是自注意力机制。"}}]}`,
				`data: [DONE]`,
			}
			for _, ev := range events {
				fmt.Fprintf(w, "%s\n\n", ev)
				if flusher != nil {
					flusher.Flush()
				}
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	models, err := ai.FetchProviderModels(ctx, srv.Client(), srv.URL, "sk-test-123")
	if err != nil {
		t.Fatalf("FetchProviderModels error: %v", err)
	}
	if len(models) != 2 || models[0] != "deepseek-chat" || models[1] != "gpt-4o-mini" {
		t.Fatalf("unexpected fetched models: %v", models)
	}

	_, msg, err := ai.TestProviderConnection(ctx, srv.Client(), srv.URL, "sk-test-123", "gpt-4o-mini")
	if err != nil {
		t.Fatalf("TestProviderConnection error: %v", err)
	}
	if !strings.Contains(msg, "连通正常") {
		t.Fatalf("unexpected connectivity message: %q", msg)
	}

	eng := ai.NewOpenAIEngine(model.AIProvider{
		ID:         "prov_1",
		Name:       "TestOpenAI",
		BaseURL:    srv.URL,
		APIKey:     "sk-test-123",
		ModelsJSON: ai.EncodeProviderModels(models),
	}, "gpt-4o-mini", srv.Client())

	var deltas []string
	var assembled strings.Builder
	err = eng.StreamChat(ctx, ai.ChatRequest{
		SystemPrompt: "你是耐心的导师。",
		Prompt:       "什么是 Transformer？",
	}, func(ch ai.Chunk) {
		if ch.Delta != "" {
			deltas = append(deltas, ch.Delta)
			assembled.WriteString(ch.Delta)
		}
	})
	if err != nil {
		t.Fatalf("OpenAIEngine StreamChat error: %v", err)
	}
	if len(deltas) != 2 {
		t.Fatalf("expected 2 SSE delta chunks, got %d (%v)", len(deltas), deltas)
	}
	if assembled.String() != "Transformer 核心是自注意力机制。" {
		t.Fatalf("unexpected assembled SSE text: %q", assembled.String())
	}
}

func TestCrossEngineSQLiteContextAndPiFallback(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	if err := st.CreateCourse(ctx, model.Course{ID: "c1", Title: "深度学习", DirName: "c1"}); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateNode(ctx, model.Node{
		ID:              "sec1",
		CourseID:        "c1",
		TrunkAncestorID: "sec1",
		Kind:            model.NodeKindSection,
		Title:           "2.1 缩放点积注意力",
		Summary:         "介绍除以 sqrt(d_k) 的原因。",
		ContentMD:       "除以 sqrt(d_k) 可以防止内积方差过大导致 Softmax 梯度消失。",
	}); err != nil {
		t.Fatal(err)
	}

	// Create a real temp Pi session file on disk.
	piSessionFile := filepath.Join(t.TempDir(), "session.jsonl")
	if err := os.WriteFile(piSessionFile, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := st.CreateNode(ctx, model.Node{
		ID:              "fork1",
		CourseID:        "c1",
		ParentID:        "sec1",
		TrunkAncestorID: "sec1",
		Kind:            model.NodeKindFork,
		Title:           "追问 Softmax 饱和",
		OriginType:      "lesson_quote",
		QuoteText:       "防止内积方差过大",
		PiSessionFile:   piSessionFile,
		PiEntryID:       "pi_e1",
	}); err != nil {
		t.Fatal(err)
	}

	if err := st.CreateMessage(ctx, model.Message{
		ID:         "m1",
		NodeID:     "fork1",
		Role:       "user",
		ContentMD:  "为什么方差会随 d_k 增大？",
		EngineUsed: "cli:pi",
		CreatedAt:  100,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateMessage(ctx, model.Message{
		ID:         "m2",
		NodeID:     "fork1",
		Role:       "assistant",
		ContentMD:  "若 q 和 k 各分量独立且方差为 1，则点积方差为 d_k。",
		EngineUsed: "cli:pi",
		PiEntryID:  "pi_e1",
		CreatedAt:  101,
	}); err != nil {
		t.Fatal(err)
	}

	// 1. Staying on Pi should enable native Pi session tree reuse.
	piCtx, err := ai.BuildConversationContext(ctx, st, "fork1", "cli:pi")
	if err != nil {
		t.Fatalf("BuildConversationContext(pi): %v", err)
	}
	if !piCtx.CanReusePiTree || piCtx.PiParentEntryID != "pi_e1" || piCtx.PiSessionFile != piSessionFile {
		t.Fatalf("expected native Pi reuse, got %+v", piCtx)
	}
	if !strings.Contains(piCtx.ContextSummary, "2.1 缩放点积注意力") || !strings.Contains(piCtx.ContextSummary, "防止内积方差过大") {
		t.Fatalf("expected trunk lecture summary & quote in context, got %q", piCtx.ContextSummary)
	}

	// 2. Switching to Claude/OpenAI disables Pi tree reuse and carries full SQLite message chain.
	otherCtx, err := ai.BuildConversationContext(ctx, st, "fork1", "provider:p1/gpt-4o")
	if err != nil {
		t.Fatalf("BuildConversationContext(provider): %v", err)
	}
	if otherCtx.CanReusePiTree {
		t.Fatal("expected Pi tree reuse to be disabled when switching to non-Pi engine")
	}
	if len(otherCtx.Messages) != 2 || !strings.Contains(otherCtx.Messages[1].Content, "点积方差为 d_k") {
		t.Fatalf("expected full SQLite message chain for cross-engine continuity, got %+v", otherCtx.Messages)
	}

	// 3. After a non-Pi engine replies on the branch, returning to Pi must also fall back to SQLite SSOT.
	if err := st.CreateMessage(ctx, model.Message{
		ID:         "m3",
		NodeID:     "fork1",
		Role:       "assistant",
		ContentMD:  "补充：标准差为 sqrt(d_k)。",
		EngineUsed: "provider:p1/gpt-4o",
		CreatedAt:  102,
	}); err != nil {
		t.Fatal(err)
	}
	piAfterSwitch, err := ai.BuildConversationContext(ctx, st, "fork1", "cli:pi")
	if err != nil {
		t.Fatal(err)
	}
	if piAfterSwitch.CanReusePiTree {
		t.Fatal("expected Pi reuse disabled after another engine replied on the same branch")
	}
	if len(piAfterSwitch.Messages) != 3 {
		t.Fatalf("expected 3 SQLite messages, got %d", len(piAfterSwitch.Messages))
	}
}

func TestOfflineFallbackAndMidStreamResetOnFailure(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	if _, err := st.EnsureBuiltinSeed(ctx); err != nil {
		t.Fatalf("seed: %v", err)
	}
	courses, err := st.ListCourses(ctx)
	if err != nil || len(courses) == 0 {
		t.Fatalf("list courses: %v", err)
	}
	course := courses[0]

	// Case A: No online engine available -> directly returns matched textbook excerpts.
	emptyScanner := &ai.CLIScanner{
		LookPathFn: func(string) (string, error) { return "", exec.ErrNotFound },
		StatFn:     func(string) (os.FileInfo, error) { return nil, os.ErrNotExist },
		GetenvFn:   func(string) string { return "" },
	}
	mgr := ai.NewManager(st, st.RuntimeDir(), ai.ManagerOptions{Scanner: emptyScanner})
	if _, _, _, err := mgr.Refresh(ctx); err != nil {
		t.Fatal(err)
	}

	var offlineOut strings.Builder
	var sawOfflineFlag bool
	err = mgr.StreamChat(ctx, ai.ChatRequest{
		CourseID:     course.ID,
		MaterialsDir: st.CourseMaterialsDir(course.DirName),
		Prompt:       "为什么缩放点积注意力要除以 sqrt(d_k) 并使用 Softmax？",
	}, func(ch ai.Chunk) {
		if ch.IsOfflineFallback {
			sawOfflineFlag = true
		}
		offlineOut.WriteString(ch.Delta)
	})
	if err != nil {
		t.Fatalf("offline StreamChat error: %v", err)
	}
	if !sawOfflineFlag {
		t.Fatal("expected IsOfflineFallback=true")
	}
	if !strings.Contains(offlineOut.String(), "离线教材检索模式") || !strings.Contains(offlineOut.String(), "Softmax") {
		t.Fatalf("expected matched textbook excerpts in offline response, got %q", offlineOut.String())
	}

	// Case B: Online engine streams partial output and then fails -> MUST emit Chunk.Reset before offline fallback!
	failingScanner := &ai.CLIScanner{
		LookPathFn: func(file string) (string, error) {
			if strings.HasPrefix(file, "pi") {
				return "mock-pi", nil
			}
			return "", exec.ErrNotFound
		},
		StatFn: func(string) (os.FileInfo, error) { return nil, os.ErrNotExist },
		GetenvFn: func(k string) string {
			if k == "PI_API_KEY" {
				return "key"
			}
			return ""
		},
		RunVersionFn: func(context.Context, string) string { return "0.1.0" },
	}
	failMgr := ai.NewManager(st, st.RuntimeDir(), ai.ManagerOptions{
		Scanner:      failingScanner,
		StartProcess: mockProcessStarter("partial_then_fail", nil, nil),
	})
	if _, _, _, err := failMgr.Refresh(ctx); err != nil {
		t.Fatal(err)
	}

	var finalBuf strings.Builder
	resetCount := 0
	err = failMgr.StreamChat(ctx, ai.ChatRequest{
		CourseID:     course.ID,
		MaterialsDir: st.CourseMaterialsDir(course.DirName),
		Prompt:       "Softmax 注意力",
	}, func(ch ai.Chunk) {
		if ch.Reset {
			resetCount++
			finalBuf.Reset()
		}
		finalBuf.WriteString(ch.Delta)
	})
	if err != nil {
		t.Fatalf("mid-stream fallback error: %v", err)
	}
	if resetCount == 0 {
		t.Fatal("expected Chunk.Reset to be emitted before offline fallback after mid-stream failure")
	}
	if strings.Contains(finalBuf.String(), "半截未完成的输出") {
		t.Fatalf("partial failed text must be cleared on reset, got %q", finalBuf.String())
	}
	if !strings.Contains(finalBuf.String(), "离线教材检索模式") {
		t.Fatalf("expected offline fallback content after reset, got %q", finalBuf.String())
	}
}

func TestCLIScannerWindowsFallbackDirsAndExpandedAuth(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows-specific CLI fallback directory test")
	}
	home := t.TempDir()
	appData := t.TempDir()
	localAppData := t.TempDir()

	codexExe := filepath.Join(localAppData, "Programs", "OpenAI", "Codex", "bin", "codex.exe")
	codexAuth := filepath.Join(home, ".codex", "config.toml")
	agyExe := filepath.Join(localAppData, "agy", "bin", "agy.exe")
	agyAuth := filepath.Join(appData, "Antigravity", "User", "globalStorage", "storage.json")

	files := map[string]int64{
		codexExe:  100,
		codexAuth: 64,
		agyExe:    100,
		agyAuth:   128,
	}
	for p := range files {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", p, err)
		}
		if err := os.WriteFile(p, bytes.Repeat([]byte("x"), int(files[p])), 0o644); err != nil {
			t.Fatalf("write %s: %v", p, err)
		}
	}

	scanner := &ai.CLIScanner{
		RuntimeDir: t.TempDir(),
		HomeDir:    home,
		LookPathFn: func(string) (string, error) { return "", exec.ErrNotFound },
		StatFn:     os.Stat,
		GetenvFn: func(k string) string {
			switch k {
			case "APPDATA":
				return appData
			case "LOCALAPPDATA":
				return localAppData
			default:
				return ""
			}
		},
		RunVersionFn: func(context.Context, string) string { return "1.2.3" },
	}

	codex := scanner.ScanOne(context.Background(), ai.CLICodex)
	if !codex.Installed || !codex.LoggedIn || codex.ExecutablePath != codexExe {
		t.Fatalf("expected Codex installed & logged in via fallback dir and config.toml, got %+v", codex)
	}

	agy := scanner.ScanOne(context.Background(), ai.CLIAgy)
	if !agy.Installed || !agy.LoggedIn || agy.ExecutablePath != agyExe {
		t.Fatalf("expected agy installed & logged in via fallback dir and AppData storage.json, got %+v", agy)
	}
}

func TestCLIDisableToolsAndThinkingArgs(t *testing.T) {
	pi := &ai.CLIEngine{Kind: ai.CLIPi, Name: "pi"}
	selfContained := strings.Join(pi.BuildCommandArgs(ai.ChatRequest{
		Prompt:        "hello",
		DisableTools:  true,
		ThinkingLevel: "low",
	}, "hello"), " ")
	for _, want := range []string{"--no-tools", "--no-skills", "--no-extensions", "--no-mcp", "--no-context-files", "--no-session", "--thinking low"} {
		if !strings.Contains(selfContained, want) {
			t.Fatalf("expected %q in Pi self-contained args: %s", want, selfContained)
		}
	}
	if strings.Contains(selfContained, "--tools read,grep,find,ls") {
		t.Fatalf("self-contained Pi call must not enable workspace tools: %s", selfContained)
	}

	readonly := strings.Join(pi.BuildCommandArgs(ai.ChatRequest{Prompt: "hello"}, "hello"), " ")
	if !strings.Contains(readonly, "--tools read,grep,find,ls") || strings.Contains(readonly, "--no-tools") {
		t.Fatalf("default Pi call must keep read-only tools: %s", readonly)
	}

	claude := &ai.CLIEngine{Kind: ai.CLIClaude, Name: "claude"}
	claudeArgs := claude.BuildCommandArgs(ai.ChatRequest{Prompt: "hello", DisableTools: true}, "hello")
	joinedClaude := strings.Join(claudeArgs, "|")
	if !strings.Contains(joinedClaude, "--tools||") && !strings.HasSuffix(joinedClaude, "--tools|") {
		t.Fatalf("expected Claude --tools \"\" for self-contained call, got %v", claudeArgs)
	}
	if !strings.Contains(joinedClaude, "--disable-slash-commands") || strings.Contains(joinedClaude, "--allowedTools") {
		t.Fatalf("expected Claude tools disabled without --allowedTools, got %v", claudeArgs)
	}
	defaultClaude := strings.Join(claude.BuildCommandArgs(ai.ChatRequest{Prompt: "hello"}, "hello"), " ")
	if !strings.Contains(defaultClaude, "--allowedTools Read,Grep,Glob,LS") {
		t.Fatalf("default Claude call must keep read-only allowedTools: %s", defaultClaude)
	}
}

func TestCLIAgentFileRunnerInlinesExtractedTextAndIsolatesStageDir(t *testing.T) {
	materialsDir := t.TempDir()
	stageDir := filepath.Join(materialsDir, "agent_import_abcd")
	if err := os.MkdirAll(stageDir, 0o755); err != nil {
		t.Fatal(err)
	}
	extracted := "# 第一章\n\n这是预提取的教材正文，包含公式 $a^2+b^2=c^2$。"
	if err := os.WriteFile(filepath.Join(stageDir, "chapter.extracted.txt"), []byte(extracted), 0o644); err != nil {
		t.Fatal(err)
	}

	var gotDir string
	var gotArgs []string
	piStdinFile := filepath.Join(t.TempDir(), "pi-stdin.txt")
	runner := &ai.CLIAgentFileRunner{StartProcess: mockProcessStarterCapturingStdin("pi_multiturn", &gotDir, &gotArgs, piStdinFile)}
	out, err := runner.ParseFile(context.Background(), materialsDir, "agent_import_abcd/chapter.extracted.txt", importer.AgentCandidate{
		Name: "pi", Kind: "pi", Command: "mock-pi",
	})
	if err != nil {
		t.Fatalf("ParseFile failed: %v", err)
	}
	if !strings.Contains(out, "缩放点积注意力") {
		t.Fatalf("unexpected parse output: %q", out)
	}
	if filepath.Clean(gotDir) != filepath.Clean(stageDir) {
		t.Fatalf("expected cwd locked to stage dir %q, got %q", stageDir, gotDir)
	}
	joined := strings.Join(gotArgs, " ")
	if !strings.Contains(joined, "--no-tools") || !strings.Contains(joined, "--thinking low") {
		t.Fatalf("expected inline text parse to disable tools and use low thinking: %s", joined)
	}
	piStdin, err := os.ReadFile(piStdinFile)
	if err != nil {
		t.Fatalf("read mock stdin: %v", err)
	}
	if !strings.Contains(string(piStdin), extracted) {
		t.Fatalf("expected extracted text embedded inline in stdin prompt, got args: %s", joined)
	}
	if strings.Contains(joined, "预提取的教材正文") {
		t.Fatalf("prompt must be piped via stdin, not passed in args: %s", joined)
	}

	// Binary file (e.g. scanned PDF) stays on disk; the agent gets read-only tools and the bare file name.
	if err := os.WriteFile(filepath.Join(stageDir, "scan.pdf"), []byte("%PDF-1.4"), 0o644); err != nil {
		t.Fatal(err)
	}
	gotArgs = nil
	claudeStdinFile := filepath.Join(t.TempDir(), "claude-stdin.txt")
	runnerClaude := &ai.CLIAgentFileRunner{StartProcess: mockProcessStarterCapturingStdin("claude_stream", &gotDir, &gotArgs, claudeStdinFile)}
	if _, err := runnerClaude.ParseFile(context.Background(), materialsDir, "agent_import_abcd/scan.pdf", importer.AgentCandidate{
		Name: "claude", Kind: "claude", Command: "mock-claude",
	}); err != nil {
		t.Fatalf("ParseFile (binary) failed: %v", err)
	}
	if filepath.Clean(gotDir) != filepath.Clean(stageDir) {
		t.Fatalf("expected cwd locked to stage dir %q, got %q", stageDir, gotDir)
	}
	joinedClaude := strings.Join(gotArgs, " ")
	if strings.Contains(joinedClaude, "--no-tools") || !strings.Contains(joinedClaude, "--allowedTools Read,Grep,Glob,LS") {
		t.Fatalf("expected read-only tools for binary file: %s", joinedClaude)
	}
	claudeStdin, err := os.ReadFile(claudeStdinFile)
	if err != nil {
		t.Fatalf("read mock stdin: %v", err)
	}
	if !strings.Contains(string(claudeStdin), "`scan.pdf`") || strings.Contains(string(claudeStdin), "agent_import_abcd/scan.pdf") {
		t.Fatalf("expected bare file name relative to stage dir in stdin prompt: %s", string(claudeStdin))
	}
	if strings.Contains(joinedClaude, "scan.pdf") {
		t.Fatalf("prompt must be piped via stdin, not passed in args: %s", joinedClaude)
	}
}

func TestCLILargePromptUsesStdinAndSanitizesHarnessEnv(t *testing.T) {
	// A chapter prompt far beyond Windows' 32767 UTF-16 unit command-line limit.
	largePrompt := strings.Repeat("讲义正文段落。", 12000)
	for _, kind := range []ai.CLIID{ai.CLIClaude, ai.CLIPi, ai.CLICodex} {
		eng := &ai.CLIEngine{Kind: kind, Name: string(kind)}
		args := eng.BuildCommandArgs(ai.ChatRequest{Prompt: largePrompt, DisableTools: true}, largePrompt)
		for _, a := range args {
			if len(a) > 4000 {
				t.Fatalf("%s: large prompt must not be placed in command args (arg len %d)", kind, len(a))
			}
		}
		if !ai.PromptViaStdin(kind) {
			t.Fatalf("%s: expected PromptViaStdin=true", kind)
		}
	}

	var gotArgs []string
	var gotDir string
	stdinFile := filepath.Join(t.TempDir(), "claude-large-stdin.txt")
	eng := &ai.CLIEngine{
		Kind:           ai.CLIClaude,
		Name:           "claude",
		ExecutablePath: "mock-claude",
		StartProcess:   mockProcessStarterCapturingStdin("claude_stream", &gotDir, &gotArgs, stdinFile),
	}
	if err := eng.StreamChat(context.Background(), ai.ChatRequest{
		MaterialsDir: t.TempDir(),
		SystemPrompt: "系统提示",
		Prompt:       largePrompt,
		DisableTools: true,
	}, func(ai.Chunk) {}); err != nil {
		t.Fatalf("StreamChat large prompt failed: %v", err)
	}
	stdin, err := os.ReadFile(stdinFile)
	if err != nil {
		t.Fatalf("read mock stdin: %v", err)
	}
	if !strings.Contains(string(stdin), largePrompt) {
		t.Fatalf("expected full large prompt on stdin, got %d runes", len([]rune(string(stdin))))
	}
}

func TestClaudeCLIStripsInheritedHarnessEnv(t *testing.T) {
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("CLAUDE_CODE_PROVIDER_MANAGED_BY_HOST", "1")
	t.Setenv("CLAUDE_CODE_HOST_AUTH_ENV_VAR", "SOME_HOST_TOKEN")
	t.Setenv("CLAUDE_CODE_ENTRYPOINT", "sdk")
	t.Setenv("CLAUDE_CODE_EXECPATH", "/tmp/claude.exe")
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "keep-me")
	t.Setenv("ANTHROPIC_API_KEY", "keep-key")

	var gotEnv []string
	var gotDir string
	var gotArgs []string
	capture := func(ctx context.Context, _ string, args []string, workDir string, env []string) (*exec.Cmd, error) {
		gotEnv = append([]string(nil), env...)
		return mockProcessStarter("claude_stream", &gotDir, &gotArgs)(ctx, "", args, workDir, env)
	}
	eng := &ai.CLIEngine{Kind: ai.CLIClaude, Name: "claude", ExecutablePath: "mock-claude", StartProcess: capture}
	if err := eng.StreamChat(context.Background(), ai.ChatRequest{DisableTools: true, Prompt: "hi"}, func(ai.Chunk) {}); err != nil {
		t.Fatalf("StreamChat: %v", err)
	}
	envMap := map[string]string{}
	for _, kv := range gotEnv {
		if i := strings.IndexByte(kv, '='); i >= 0 {
			envMap[kv[:i]] = kv[i+1:]
		}
	}
	for _, stripped := range []string{"CLAUDECODE", "CLAUDE_CODE_PROVIDER_MANAGED_BY_HOST", "CLAUDE_CODE_HOST_AUTH_ENV_VAR", "CLAUDE_CODE_ENTRYPOINT", "CLAUDE_CODE_EXECPATH"} {
		if _, ok := envMap[stripped]; ok {
			t.Fatalf("expected %s to be stripped from Claude child env", stripped)
		}
	}
	if envMap["CLAUDE_CODE_OAUTH_TOKEN"] != "keep-me" || envMap["ANTHROPIC_API_KEY"] != "keep-key" {
		t.Fatalf("user auth env vars must be preserved")
	}
	if envMap["FORKLEARN_READONLY"] != "1" {
		t.Fatalf("expected FORKLEARN_READONLY=1")
	}
}
