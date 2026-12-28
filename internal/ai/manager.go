package ai

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"forklearn/internal/i18n"
	"forklearn/internal/importer"
	"forklearn/internal/model"
	"forklearn/internal/store"
)

// Manager coordinates local CLI scanning, custom OpenAI-compatible providers,
// active engine selection, cross-engine SQLite SSOT context assembly, and offline fallback.
type Manager struct {
	mu           sync.RWMutex
	store        *store.Store
	runtimeDir   string
	scanner      *CLIScanner
	httpClient   *http.Client
	startProcess ProcessStarter

	cliStatuses []CLIStatus
	providers   []model.AIProvider
	selection   EngineSelection
}

// ManagerOptions allows overriding dependencies (mainly for deterministic unit tests).
type ManagerOptions struct {
	Scanner      *CLIScanner
	HTTPClient   *http.Client
	StartProcess ProcessStarter
}

// NewManager creates an AI engine manager backed by st and runtimeDir.
func NewManager(st *store.Store, runtimeDir string, opts ...ManagerOptions) *Manager {
	m := &Manager{
		store:      st,
		runtimeDir: runtimeDir,
		scanner:    NewCLIScanner(runtimeDir),
		httpClient: &http.Client{Timeout: 5 * time.Minute},
		selection:  EngineSelection{Kind: SelectionAuto},
	}
	for _, opt := range opts {
		if opt.Scanner != nil {
			m.scanner = opt.Scanner
		}
		if opt.HTTPClient != nil {
			m.httpClient = opt.HTTPClient
		}
		if opt.StartProcess != nil {
			m.startProcess = opt.StartProcess
		}
	}
	return m
}

// RebindStore updates the underlying store and runtime directory after a data directory switch.
func (m *Manager) RebindStore(st *store.Store, runtimeDir string) {
	m.mu.Lock()
	m.store = st
	m.runtimeDir = runtimeDir
	if m.scanner != nil {
		m.scanner.RuntimeDir = runtimeDir
	} else {
		m.scanner = NewCLIScanner(runtimeDir)
	}
	m.mu.Unlock()
}

// Refresh reloads custom providers and active selection from SQLite and scans all 6 local CLIs.
func (m *Manager) Refresh(ctx context.Context) ([]CLIStatus, []model.AIProvider, EngineSelection, error) {
	m.mu.RLock()
	st := m.store
	scanner := m.scanner
	m.mu.RUnlock()

	clis := scanner.ScanAll(ctx)

	var providers []model.AIProvider
	sel := EngineSelection{Kind: SelectionAuto}
	var err error
	if st != nil {
		providers, err = st.ListAIProviders(ctx)
		if err != nil {
			return clis, nil, sel, err
		}
		if raw, ok, getErr := st.GetSetting(ctx, ActiveEngineSettingsKey); getErr == nil && ok {
			var parsed EngineSelection
			if json.Unmarshal([]byte(raw), &parsed) == nil && parsed.Kind != "" {
				sel = parsed
			}
		}
	}

	m.mu.Lock()
	m.cliStatuses = clis
	m.providers = providers
	m.selection = sel
	m.mu.Unlock()

	return clis, providers, sel, nil
}

// ReloadProviders refreshes only providers and active selection from SQLite without rescanning CLIs.
func (m *Manager) ReloadProviders(ctx context.Context) ([]model.AIProvider, EngineSelection, error) {
	m.mu.RLock()
	st := m.store
	sel := m.selection
	m.mu.RUnlock()

	if st == nil {
		return nil, sel, nil
	}
	providers, err := st.ListAIProviders(ctx)
	if err != nil {
		return nil, sel, err
	}
	if raw, ok, getErr := st.GetSetting(ctx, ActiveEngineSettingsKey); getErr == nil && ok {
		var parsed EngineSelection
		if json.Unmarshal([]byte(raw), &parsed) == nil && parsed.Kind != "" {
			sel = parsed
		}
	}

	m.mu.Lock()
	m.providers = providers
	m.selection = sel
	m.mu.Unlock()
	return providers, sel, nil
}

// SetSelection updates and persists the active engine selection.
func (m *Manager) SetSelection(ctx context.Context, sel EngineSelection) error {
	if sel.Kind == "" {
		sel.Kind = SelectionAuto
	}
	m.mu.Lock()
	m.selection = sel
	st := m.store
	m.mu.Unlock()

	if st != nil {
		raw, err := json.Marshal(sel)
		if err != nil {
			return err
		}
		return st.SetSetting(ctx, ActiveEngineSettingsKey, string(raw))
	}
	return nil
}

// Snapshot returns a thread-safe copy of scanned CLIs, custom providers, and active selection.
func (m *Manager) Snapshot() ([]CLIStatus, []model.AIProvider, EngineSelection) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	clis := append([]CLIStatus(nil), m.cliStatuses...)
	provs := append([]model.AIProvider(nil), m.providers...)
	return clis, provs, m.selection
}

// ActiveEngine resolves the currently selected online Engine (nil if offline mode or no engine ready)
// and a concise display label for the UI topbar.
func (m *Manager) ActiveEngine() (Engine, string) {
	m.mu.RLock()
	clis := append([]CLIStatus(nil), m.cliStatuses...)
	provs := append([]model.AIProvider(nil), m.providers...)
	sel := m.selection
	httpClient := m.httpClient
	starter := m.startProcess
	m.mu.RUnlock()

	switch sel.Kind {
	case SelectionOffline:
		return nil, i18n.T("离线检索模式")

	case SelectionCLI:
		for _, c := range clis {
			if c.Kind == sel.CLI && c.Installed {
				eng := NewCLIEngine(c)
				eng.StartProcess = starter
				return eng, c.Name
			}
		}

	case SelectionProvider:
		for _, p := range provs {
			if p.ID == sel.ProviderID {
				eng := NewOpenAIEngine(p, sel.Model, httpClient)
				return eng, eng.DisplayName()
			}
		}
	}

	// Auto selection: prefer first logged-in installed CLI, then first custom provider with a model.
	for _, c := range clis {
		if c.Installed && c.LoggedIn {
			eng := NewCLIEngine(c)
			eng.StartProcess = starter
			return eng, c.Name + i18n.T("（自动）")
		}
	}
	for _, p := range provs {
		models := ParseProviderModels(p.ModelsJSON)
		if len(models) > 0 {
			eng := NewOpenAIEngine(p, models[0], httpClient)
			return eng, eng.DisplayName() + i18n.T("（自动）")
		}
	}
	return nil, i18n.T("离线检索模式")
}

// StreamChat runs the active engine with automatic cross-engine SQLite context assembly and
// clean offline fallback. If an online engine fails after already emitting partial deltas,
// Manager emits Chunk{Reset: true} before running the offline fallback so partial output is
// never concatenated with the fallback result.
func (m *Manager) StreamChat(ctx context.Context, req ChatRequest, onChunk func(Chunk)) error {
	m.mu.RLock()
	st := m.store
	m.mu.RUnlock()

	online, _ := m.ActiveEngine()
	targetID := "offline"
	if online != nil {
		targetID = online.ID()
	}

	// Enrich from SQLite SSOT when NodeID is specified and caller did not supply explicit history.
	if st != nil && strings.TrimSpace(req.NodeID) != "" && len(req.Messages) == 0 && strings.TrimSpace(req.ContextSummary) == "" {
		if convCtx, err := BuildConversationContext(ctx, st, req.NodeID, targetID); err == nil {
			req.ContextSummary = convCtx.ContextSummary
			req.Messages = convCtx.Messages
			if convCtx.CanReusePiTree {
				req.PiSessionFile = convCtx.PiSessionFile
				req.PiParentEntryID = convCtx.PiParentEntryID
			}
		}
	}

	offline := NewOfflineEngine(st)
	if online == nil {
		return offline.StreamChat(ctx, req, onChunk)
	}

	emittedDelta := false
	wrappedOnChunk := func(ch Chunk) {
		if ch.Reset {
			emittedDelta = false
		}
		if ch.Delta != "" {
			emittedDelta = true
		}
		if onChunk != nil {
			onChunk(ch)
		}
	}

	err := online.StreamChat(ctx, req, wrappedOnChunk)
	if err == nil {
		return nil
	}
	if ctx.Err() != nil || req.DisableFallback {
		return err
	}

	// Online engine failed: reset any half-streamed text before switching to offline textbook retrieval.
	if emittedDelta && onChunk != nil {
		onChunk(Chunk{
			Reset:             true,
			EngineUsed:        offline.ID(),
			IsOfflineFallback: true,
		})
	}
	return offline.StreamChat(ctx, req, onChunk)
}

// GenerateStructured executes structured generation on the currently active online engine.
func (m *Manager) GenerateStructured(ctx context.Context, req StructuredRequest) (string, error) {
	online, _ := m.ActiveEngine()
	if online == nil {
		return "", errors.New(i18n.T("当前未配置可用在线 AI 引擎，无法执行结构化生成"))
	}
	return online.GenerateStructured(ctx, req)
}

// BuildImporterAgentParser constructs an M2 importer.AgentFileParser backed by the currently
// scanned local CLIs and active custom model provider.
func (m *Manager) BuildImporterAgentParser() *importer.AgentFileParser {
	m.mu.RLock()
	clis := append([]CLIStatus(nil), m.cliStatuses...)
	provs := append([]model.AIProvider(nil), m.providers...)
	sel := m.selection
	httpClient := m.httpClient
	starter := m.startProcess
	m.mu.RUnlock()

	candidates := make([]importer.AgentCandidate, 0, len(clis))
	for _, c := range clis {
		candidates = append(candidates, importer.AgentCandidate{
			Name:      c.Name,
			Kind:      string(c.Kind),
			Command:   c.ExecutablePath,
			Available: c.Installed,
			LoggedIn:  c.LoggedIn,
			IsActive:  sel.Kind == SelectionCLI && sel.CLI == c.Kind,
		})
	}

	var textModel importer.TextModelParser
	if sel.Kind == SelectionProvider {
		for _, p := range provs {
			if p.ID == sel.ProviderID {
				textModel = NewOpenAIEngine(p, sel.Model, httpClient)
				break
			}
		}
	} else {
		for _, p := range provs {
			models := ParseProviderModels(p.ModelsJSON)
			if len(models) > 0 {
				textModel = NewOpenAIEngine(p, models[0], httpClient)
				break
			}
		}
	}

	return &importer.AgentFileParser{
		Candidates:      candidates,
		Runner:          &CLIAgentFileRunner{StartProcess: starter},
		TextModel:       textModel,
		PreferTextModel: sel.Kind == SelectionProvider,
	}
}
