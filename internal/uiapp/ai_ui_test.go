package uiapp_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"

	"forklearn/internal/ai"
	"forklearn/internal/config"
	"forklearn/internal/runtimeenv"
	"forklearn/internal/store"
	"forklearn/internal/uiapp"

	"github.com/egoist/mygo/ui"
)

func TestCustomProviderCRUDManualModelAndEngineSwitch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"id":"deepseek-chat"}]}`))
		case "/v1/chat/completions":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"OK"}}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	emptyScanner := &ai.CLIScanner{
		LookPathFn: func(string) (string, error) { return "", exec.ErrNotFound },
		StatFn:     func(string) (os.FileInfo, error) { return nil, os.ErrNotExist },
		GetenvFn:   func(string) string { return "" },
	}

	aiMgr := ai.NewManager(nil, t.TempDir(), ai.ManagerOptions{
		Scanner:    emptyScanner,
		HTTPClient: srv.Client(),
	})
	app, _, st := newTestApp(t, &stubDialogs{}, uiapp.Options{
		AIMgr:      aiMgr,
		HTTPClient: srv.Client(),
		NodeEnvFn:  func(context.Context) runtimeenv.NodeEnvStatus { return runtimeenv.NodeEnvStatus{} },
	})
	aiMgr.RebindStore(st, st.RuntimeDir())

	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()

	// Open settings directly to Custom Model Providers tab via topbar switcher.
	if err := tt.Click("切换 AI 引擎"); err != nil {
		t.Fatalf("open engine switcher menu: %v", err)
	}
	tt.Frame()
	if err := tt.Click("配置自定义模型源…"); err != nil {
		t.Fatalf("open custom providers settings tab: %v", err)
	}
	tt.Frame()
	if !app.SettingsOpen.Peek() || app.SettingsTab.Peek() != 2 {
		t.Fatalf("expected settings modal open on tab 2, got open=%v tab=%d", app.SettingsOpen.Peek(), app.SettingsTab.Peek())
	}

	// Fill custom provider form.
	app.ProviderFormName.Set("DeepSeek")
	app.ProviderFormBaseURL.Set(srv.URL)
	app.ProviderFormAPIKey.Set("sk-demo-key")
	tt.Frame()

	// 1. Fetch models from /v1/models.
	if err := tt.Click("拉取模型"); err != nil {
		t.Fatalf("click fetch models: %v", err)
	}
	waitUntil(t, tt, "fetched models from /v1/models", func() bool {
		return !app.ProviderFormBusy.Peek() && len(app.ProviderFormModels.Peek()) == 1
	})
	if app.ProviderFormModels.Peek()[0] != "deepseek-chat" {
		t.Fatalf("expected deepseek-chat, got %v", app.ProviderFormModels.Peek())
	}

	// 2. Manually add a custom model ID.
	app.ProviderManualModel.Set("deepseek-reasoner")
	tt.Frame()
	if err := tt.Click("添加模型"); err != nil {
		t.Fatalf("click add manual model: %v", err)
	}
	tt.Frame()
	if len(app.ProviderFormModels.Peek()) != 2 || app.ProviderFormModels.Peek()[1] != "deepseek-reasoner" {
		t.Fatalf("expected manual model appended, got %v", app.ProviderFormModels.Peek())
	}

	// 3. Test connectivity.
	if err := tt.Click("测试连通"); err != nil {
		t.Fatalf("click test connection: %v", err)
	}
	waitUntil(t, tt, "connectivity test succeeded", func() bool {
		return !app.ProviderFormBusy.Peek() && strings.Contains(app.ProviderFormStatus.Peek(), "连通正常")
	})

	// 4. Save new provider.
	if err := tt.Click("保存模型源"); err != nil {
		t.Fatalf("click save provider: %v", err)
	}
	waitUntil(t, tt, "provider saved to SQLite", func() bool {
		return len(app.AIProviders.Peek()) == 1
	})

	// 5. Activate the manually added model.
	if err := tt.Click("激活 DeepSeek deepseek-reasoner"); err != nil {
		t.Fatalf("click activate provider model: %v", err)
	}
	waitUntil(t, tt, "active engine switched to DeepSeek reasoner", func() bool {
		sel := app.ActiveEngineSel.Peek()
		return sel.Kind == ai.SelectionProvider && sel.Model == "deepseek-reasoner"
	})
	if !strings.Contains(app.ActiveEngineLabel.Peek(), "deepseek-reasoner") {
		t.Fatalf("expected active engine label to mention deepseek-reasoner, got %q", app.ActiveEngineLabel.Peek())
	}

	// 6. Edit provider name and save.
	if err := tt.Click("编辑 DeepSeek"); err != nil {
		t.Fatalf("click edit provider: %v", err)
	}
	tt.Frame()
	app.ProviderFormName.Set("DeepSeek Pro")
	tt.Frame()
	if err := tt.Click("保存模型源"); err != nil {
		t.Fatalf("click save updated provider: %v", err)
	}
	waitUntil(t, tt, "provider name updated", func() bool {
		provs := app.AIProviders.Peek()
		return len(provs) == 1 && provs[0].Name == "DeepSeek Pro"
	})

	// 7. Delete provider and verify clean fallback.
	if err := tt.Click("删除 DeepSeek Pro"); err != nil {
		t.Fatalf("click delete provider: %v", err)
	}
	waitUntil(t, tt, "provider deleted", func() bool {
		return len(app.AIProviders.Peek()) == 0
	})
	if app.ActiveEngineSel.Peek().Kind != ai.SelectionAuto {
		t.Fatalf("expected active selection reset to auto after deleting active provider, got %+v", app.ActiveEngineSel.Peek())
	}

	// Verify SQLite table is empty.
	provsInDB, err := st.ListAIProviders(context.Background())
	if err != nil || len(provsInDB) != 0 {
		t.Fatalf("expected 0 providers in SQLite, got %d (err=%v)", len(provsInDB), err)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
}

func TestNodeMissingGuidanceAndCLILoginUI(t *testing.T) {
	rtDir := t.TempDir()
	rtMgr := runtimeenv.NewManager(rtDir)
	rtMgr.CmdRunner = func(ctx context.Context, _ string, _ []string, _ []string, _ string, onLine func(string)) error {
		return runtimeenv.SplitProgressLines(strings.NewReader("reify:pi 50%\radded 10 packages\n"), onLine)
	}

	var nodeReady atomic.Bool
	var copiedCmd string
	var loginCalled string

	scanner := &ai.CLIScanner{
		RuntimeDir: rtDir,
		LookPathFn: func(file string) (string, error) {
			if strings.HasPrefix(file, "claude") {
				return "/usr/local/bin/claude", nil
			}
			return "", exec.ErrNotFound
		},
		StatFn:       func(string) (os.FileInfo, error) { return nil, os.ErrNotExist },
		GetenvFn:     func(string) string { return "" },
		RunVersionFn: func(context.Context, string) string { return "1.2.3" },
	}

	aiMgr := ai.NewManager(nil, rtDir, ai.ManagerOptions{Scanner: scanner})
	app, _, st := newTestApp(t, &stubDialogs{}, uiapp.Options{
		RuntimeMgr: rtMgr,
		AIMgr:      aiMgr,
		NodeEnvFn: func(context.Context) runtimeenv.NodeEnvStatus {
			if nodeReady.Load() {
				return runtimeenv.NodeEnvStatus{NodeInstalled: true, NodePath: "node", NpmPath: "npm", NodeVersion: "v22.0.0"}
			}
			return runtimeenv.NodeEnvStatus{}
		},
		CopyClipboardFn: func(text string) { copiedCmd = text },
		TerminalLoginFn: func(cliID, _ string) error {
			loginCalled = cliID
			return nil
		},
	})
	aiMgr.RebindStore(st, rtDir)

	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()

	app.OpenSettingsModalTab(1)
	waitUntil(t, tt, "CLI scan completed", func() bool {
		return len(app.CLIStatuses.Peek()) == 6
	})

	// Clicking install Pi without Node/Bun opens the guidance dialog.
	if err := tt.Click("安装 Pi"); err != nil {
		t.Fatalf("click install Pi: %v", err)
	}
	waitUntil(t, tt, "Node/Bun guidance modal opened", func() bool {
		return app.NodeGuideOpen.Peek()
	})
	if !tt.HasText("需要先安装 Node.js 或 Bun") {
		t.Fatalf("expected Node/Bun guidance text, got %q", tt.Texts())
	}

	if err := tt.Click("复制安装命令"); err != nil {
		t.Fatalf("click copy install command: %v", err)
	}
	tt.Frame()
	if copiedCmd == "" {
		t.Fatal("expected Node install command to be copied")
	}

	// Simulate user installing Node.js and clicking "重新检测".
	nodeReady.Store(true)
	if err := tt.Click("重新检测"); err != nil {
		t.Fatalf("click recheck node: %v", err)
	}
	waitUntil(t, tt, "Node detected and Pi install completed", func() bool {
		return !app.NodeGuideOpen.Peek() && !app.CLIInstallBusy.Peek() && strings.Contains(app.CLIInstallLogs.Peek(), "added 10 packages")
	})

	// Launch terminal login for detected Claude Code.
	if err := tt.Click("登录 Claude Code"); err != nil {
		t.Fatalf("click terminal login for Claude Code: %v", err)
	}
	waitUntil(t, tt, "terminal login launched", func() bool {
		return loginCalled == "claude"
	})

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
}

func TestStartupRestoresPersistedCLISelection(t *testing.T) {
	ctx := context.Background()
	cfgMgr, err := config.NewManager(t.TempDir())
	if err != nil {
		t.Fatalf("new config manager: %v", err)
	}
	st, err := store.Open(ctx, cfgMgr.DataDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if _, err := st.EnsureBuiltinSeed(ctx); err != nil {
		t.Fatalf("ensure builtin seed: %v", err)
	}

	scanner := &ai.CLIScanner{
		RuntimeDir: st.RuntimeDir(),
		LookPathFn: func(file string) (string, error) {
			if strings.HasPrefix(file, "claude") {
				return `/fake/bin/claude`, nil
			}
			return "", exec.ErrNotFound
		},
		StatFn: func(string) (os.FileInfo, error) { return nil, os.ErrNotExist },
		GetenvFn: func(key string) string {
			if key == "ANTHROPIC_API_KEY" {
				return "test-key"
			}
			return ""
		},
		RunVersionFn: func(context.Context, string) string { return "2.1.0" },
	}
	aiMgr := ai.NewManager(st, st.RuntimeDir(), ai.ManagerOptions{Scanner: scanner})
	if err := aiMgr.SetSelection(ctx, ai.EngineSelection{Kind: ai.SelectionCLI, CLI: ai.CLIClaude}); err != nil {
		t.Fatalf("persist selection: %v", err)
	}

	app, err := uiapp.New(cfgMgr, st, uiapp.Options{
		AIMgr:     aiMgr,
		NodeEnvFn: func(context.Context) runtimeenv.NodeEnvStatus { return runtimeenv.NodeEnvStatus{} },
	})
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	t.Cleanup(app.Close)

	sel := app.ActiveEngineSel.Peek()
	if sel.Kind != ai.SelectionCLI || sel.CLI != ai.CLIClaude {
		t.Fatalf("expected persisted Claude selection at startup, got %+v", sel)
	}
	label := app.ActiveEngineLabel.Peek()
	if !strings.Contains(label, "Claude Code") || strings.Contains(label, "离线") {
		t.Fatalf("expected startup engine label to resolve Claude Code, got %q", label)
	}
	eng, _ := aiMgr.ActiveEngine()
	if eng == nil || eng.ID() != "cli:claude" {
		t.Fatalf("expected active engine to be cli:claude after startup scan, got %v", eng)
	}
	foundClaude := false
	for _, status := range app.CLIStatuses.Peek() {
		if status.Kind == ai.CLIClaude && status.Installed && status.LoggedIn {
			foundClaude = true
		}
	}
	if !foundClaude {
		t.Fatalf("expected startup scan statuses to include installed Claude, got %+v", app.CLIStatuses.Peek())
	}
	raw, ok, err := st.GetSetting(ctx, ai.ActiveEngineSettingsKey)
	if err != nil || !ok {
		t.Fatalf("read persisted selection: ok=%v err=%v", ok, err)
	}
	if !strings.Contains(raw, `"cli":"claude"`) {
		t.Fatalf("startup must not overwrite persisted selection, got %s", raw)
	}
}
