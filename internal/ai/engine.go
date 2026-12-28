package ai

import (
	"context"
	"strings"

	"forklearn/internal/i18n"
)

// CLIID identifies one of the 6 supported local AI Agent CLIs.
type CLIID string

const (
	CLIPi       CLIID = "pi"
	CLIClaude   CLIID = "claude"
	CLICodex    CLIID = "codex"
	CLIAgy      CLIID = "agy"
	CLIGemini   CLIID = "gemini"
	CLIOpenCode CLIID = "opencode"
)

// AllCLIIDs defines the canonical display and failover order for the 6 supported local CLIs.
var AllCLIIDs = []CLIID{
	CLIPi,
	CLIClaude,
	CLICodex,
	CLIAgy,
	CLIGemini,
	CLIOpenCode,
}

// SelectionKind indicates which engine source is currently active.
type SelectionKind string

const (
	SelectionAuto     SelectionKind = "auto"
	SelectionCLI      SelectionKind = "cli"
	SelectionProvider SelectionKind = "provider"
	SelectionOffline  SelectionKind = "offline"
)

// EngineSelection persists the user's active engine/model choice in app_settings.
type EngineSelection struct {
	Kind       SelectionKind `json:"kind"`
	CLI        CLIID         `json:"cli,omitempty"`
	ProviderID string        `json:"provider_id,omitempty"`
	Model      string        `json:"model,omitempty"`
}

// ActiveEngineSettingsKey is the SQLite app_settings key storing EngineSelection.
const ActiveEngineSettingsKey = "active_engine_v1"

// Chunk represents a single incremental streaming event from an AI engine.
type Chunk struct {
	// Delta is the incremental Markdown/text fragment to append.
	Delta string
	// Reset signals the consumer to clear previously streamed text before applying subsequent deltas.
	// Used when a multi-turn CLI agent starts a new assistant message or when an online engine fails
	// mid-stream and falls back to offline textbook retrieval.
	Reset bool
	// EngineUsed identifies the engine that produced this chunk (e.g. "cli:pi", "provider:openai/gpt-4o", "offline").
	EngineUsed string
	// IsOfflineFallback is true when the response comes from local textbook retrieval.
	IsOfflineFallback bool
	// PiSessionFile and PiEntryID carry optional Pi native session branching metadata.
	PiSessionFile string
	PiEntryID     string
	// Done marks the end of the stream.
	Done bool
}

// ChatMessage is a role-tagged conversation turn.
type ChatMessage struct {
	Role       string
	Content    string
	EngineUsed string
	PiEntryID  string
}

// ChatRequest configures a streaming chat or Q&A invocation.
type ChatRequest struct {
	CourseID        string
	NodeID          string
	MaterialsDir    string
	SystemPrompt    string
	ContextSummary  string
	Messages        []ChatMessage
	Prompt          string
	Model           string
	PiSessionFile   string
	PiParentEntryID string
	DisableFallback bool
	// DisableTools marks the prompt as fully self-contained: CLI adapters may disable workspace tools,
	// skills, MCP servers and session persistence so the agent answers directly instead of spending
	// dozens of tool round-trips exploring files it doesn't need.
	DisableTools bool
	// ThinkingLevel optionally requests a specific reasoning effort for CLIs that support it
	// (e.g. Pi `--thinking low`). Empty keeps the CLI's default.
	ThinkingLevel string
}

// StructuredRequest configures a structured (typically JSON) generation call.
type StructuredRequest struct {
	CourseID     string
	MaterialsDir string
	SystemPrompt string
	Prompt       string
	SchemaHint   string
	Model        string
}

// Engine is the unified streaming AI interface implemented by local CLI adapters,
// custom OpenAI-compatible HTTP providers, and the offline textbook retriever.
type Engine interface {
	ID() string
	DisplayName() string
	StreamChat(ctx context.Context, req ChatRequest, onChunk func(Chunk)) error
	GenerateStructured(ctx context.Context, req StructuredRequest) (string, error)
}

// NormalizePromptText combines system prompt, context summary, conversation history, and latest prompt
// into a single self-contained prompt string for single-invocation CLI engines.
func NormalizePromptText(req ChatRequest) string {
	sys := strings.TrimSpace(req.SystemPrompt)
	ctxSum := strings.TrimSpace(req.ContextSummary)
	prompt := strings.TrimSpace(req.Prompt)
	if sys == "" && ctxSum == "" && len(req.Messages) == 0 {
		return prompt
	}

	var b strings.Builder
	if sys != "" {
		b.WriteString(sys)
		b.WriteString("\n\n")
	}
	if ctxSum != "" {
		b.WriteString(i18n.T("## 当前学习上下文\n"))
		b.WriteString(ctxSum)
		b.WriteString("\n\n")
	}
	if len(req.Messages) > 0 {
		b.WriteString(i18n.T("## 历史对话记录\n"))
		for _, m := range req.Messages {
			role := strings.TrimSpace(m.Role)
			if role == "" {
				role = "user"
			}
			b.WriteString("[")
			b.WriteString(role)
			b.WriteString("]: ")
			b.WriteString(strings.TrimSpace(m.Content))
			b.WriteString("\n\n")
		}
	}
	if prompt != "" {
		b.WriteString(i18n.T("## 当前问题\n"))
		b.WriteString(prompt)
		b.WriteString("\n")
	}
	return strings.TrimSpace(b.String())
}

// EffectiveUserPrompt extracts the latest user query from ChatRequest.
func EffectiveUserPrompt(req ChatRequest) string {
	if p := strings.TrimSpace(req.Prompt); p != "" {
		return p
	}
	for i := len(req.Messages) - 1; i >= 0; i-- {
		if req.Messages[i].Role == "user" && strings.TrimSpace(req.Messages[i].Content) != "" {
			return strings.TrimSpace(req.Messages[i].Content)
		}
	}
	return ""
}
