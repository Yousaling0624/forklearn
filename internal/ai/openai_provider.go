package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"forklearn/internal/i18n"
	"forklearn/internal/importer"
	"forklearn/internal/model"
)

// ParseProviderModels decodes models_json into a trimmed, deduplicated slice of model IDs.
func ParseProviderModels(modelsJSON string) []string {
	var raw []string
	if strings.TrimSpace(modelsJSON) != "" {
		_ = json.Unmarshal([]byte(modelsJSON), &raw)
	}
	return DedupeModelIDs(raw)
}

// EncodeProviderModels encodes a slice of model IDs to canonical JSON.
func EncodeProviderModels(models []string) string {
	clean := DedupeModelIDs(models)
	if clean == nil {
		clean = []string{}
	}
	b, err := json.Marshal(clean)
	if err != nil {
		return "[]"
	}
	return string(b)
}

// DedupeModelIDs trims whitespace and removes empty or duplicate model IDs while preserving order.
func DedupeModelIDs(models []string) []string {
	seen := make(map[string]struct{}, len(models))
	out := make([]string, 0, len(models))
	for _, m := range models {
		m = strings.TrimSpace(m)
		if m == "" {
			continue
		}
		if _, dup := seen[m]; dup {
			continue
		}
		seen[m] = struct{}{}
		out = append(out, m)
	}
	return out
}

// NormalizeOpenAIBaseURL normalizes a user-supplied OpenAI-compatible base URL.
// Examples:
//   - "https://api.openai.com" -> "https://api.openai.com/v1"
//   - "https://api.openai.com/v1/" -> "https://api.openai.com/v1"
//   - "https://api.openai.com/v1/chat/completions" -> "https://api.openai.com/v1"
//   - "https://open.bigmodel.cn/api/paas/v4" -> "https://open.bigmodel.cn/api/paas/v4"
func NormalizeOpenAIBaseURL(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimRight(s, "/")
	if s == "" {
		return ""
	}
	for _, suffix := range []string{"/chat/completions", "/models"} {
		if strings.HasSuffix(strings.ToLower(s), suffix) {
			s = strings.TrimRight(s[:len(s)-len(suffix)], "/")
		}
	}
	u, err := url.Parse(s)
	if err != nil {
		return s
	}
	if u.Path == "" || u.Path == "/" {
		u.Path = "/v1"
		return strings.TrimRight(u.String(), "/")
	}
	return s
}

// FetchProviderModels queries GET <baseURL>/models and returns sorted unique model IDs.
func FetchProviderModels(ctx context.Context, client *http.Client, baseURL, apiKey string) ([]string, error) {
	base := NormalizeOpenAIBaseURL(baseURL)
	if base == "" {
		return nil, errors.New(i18n.T("Base URL 不能为空"))
	}
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/models", nil)
	if err != nil {
		return nil, fmt.Errorf("build models request: %w", err)
	}
	if key := strings.TrimSpace(apiKey); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s%w", i18n.T("请求 /models 失败："), err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("/models 返回 HTTP %d: %s", resp.StatusCode, truncateRunes(strings.TrimSpace(string(body)), 200))
	}

	var parsed struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
		Models []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("%s%w", i18n.T("解析 /models 响应失败："), err)
	}

	var ids []string
	for _, item := range parsed.Data {
		if id := strings.TrimSpace(item.ID); id != "" {
			ids = append(ids, id)
		}
	}
	for _, item := range parsed.Models {
		if id := strings.TrimSpace(item.ID); id != "" {
			ids = append(ids, id)
		} else if name := strings.TrimSpace(item.Name); name != "" {
			ids = append(ids, name)
		}
	}
	ids = DedupeModelIDs(ids)
	sort.Strings(ids)
	if len(ids) == 0 {
		return nil, errors.New(i18n.T("接口返回成功，但未发现可用模型 ID，请尝试手动添加模型"))
	}
	return ids, nil
}

// TestProviderConnection verifies connectivity against /chat/completions (when modelID is provided)
// or /models (when modelID is empty), returning elapsed latency and a concise summary message.
func TestProviderConnection(ctx context.Context, client *http.Client, baseURL, apiKey, modelID string) (time.Duration, string, error) {
	base := NormalizeOpenAIBaseURL(baseURL)
	if base == "" {
		return 0, "", errors.New(i18n.T("Base URL 不能为空"))
	}
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}

	start := time.Now()
	if strings.TrimSpace(modelID) == "" {
		models, err := FetchProviderModels(ctx, client, base, apiKey)
		elapsed := time.Since(start)
		if err != nil {
			return elapsed, "", err
		}
		return elapsed, i18n.Tf("连通正常（%dms，拉取到 %d 个模型）", elapsed.Milliseconds(), len(models)), nil
	}

	payload := map[string]any{
		"model":      strings.TrimSpace(modelID),
		"max_tokens": 8,
		"stream":     false,
		"messages": []map[string]string{
			{"role": "user", "content": "Reply with OK."},
		},
	}
	rawBody, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/chat/completions", bytes.NewReader(rawBody))
	if err != nil {
		return 0, "", fmt.Errorf("build test request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if key := strings.TrimSpace(apiKey); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}

	resp, err := client.Do(req)
	elapsed := time.Since(start)
	if err != nil {
		return elapsed, "", fmt.Errorf("%s%w", i18n.T("连接失败："), err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return elapsed, "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, truncateRunes(strings.TrimSpace(string(body)), 200))
	}
	return elapsed, i18n.Tf("连通正常（%dms，模型 %s 响应成功）", elapsed.Milliseconds(), strings.TrimSpace(modelID)), nil
}

// OpenAIEngine implements Engine for a custom OpenAI-compatible HTTP SSE provider.
type OpenAIEngine struct {
	Provider   model.AIProvider
	ModelID    string
	HTTPClient *http.Client
}

// NewOpenAIEngine creates a streaming OpenAIEngine for a provider + model pair.
func NewOpenAIEngine(provider model.AIProvider, modelID string, client *http.Client) *OpenAIEngine {
	if strings.TrimSpace(modelID) == "" {
		models := ParseProviderModels(provider.ModelsJSON)
		if len(models) > 0 {
			modelID = models[0]
		}
	}
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Minute}
	}
	return &OpenAIEngine{
		Provider:   provider,
		ModelID:    strings.TrimSpace(modelID),
		HTTPClient: client,
	}
}

func (e *OpenAIEngine) ID() string {
	return "provider:" + e.Provider.ID + "/" + e.ModelID
}

func (e *OpenAIEngine) DisplayName() string {
	if e.ModelID != "" {
		return e.Provider.Name + " · " + e.ModelID
	}
	return e.Provider.Name
}

// StreamChat invokes POST <baseURL>/chat/completions with stream=true and emits SSE text deltas.
func (e *OpenAIEngine) StreamChat(ctx context.Context, req ChatRequest, onChunk func(Chunk)) error {
	base := NormalizeOpenAIBaseURL(e.Provider.BaseURL)
	if base == "" {
		return errors.New(i18n.T("自定义模型源 Base URL 不能为空"))
	}
	modelID := strings.TrimSpace(req.Model)
	if modelID == "" {
		modelID = e.ModelID
	}
	if modelID == "" {
		return errors.New(i18n.Tf("模型源 %s 未选择模型 ID", e.Provider.Name))
	}

	messages := buildOpenAIMessages(req)
	payload := map[string]any{
		"model":    modelID,
		"stream":   true,
		"messages": messages,
	}
	rawBody, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal chat request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/chat/completions", bytes.NewReader(rawBody))
	if err != nil {
		return fmt.Errorf("build chat request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")
	if key := strings.TrimSpace(e.Provider.APIKey); key != "" {
		httpReq.Header.Set("Authorization", "Bearer "+key)
	}

	client := e.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Minute}
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return fmt.Errorf("%s%w", i18n.Tf("请求模型源 %s 失败：", e.Provider.Name), err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
		return errors.New(i18n.Tf("模型源 %s 返回 HTTP %d: %s", e.Provider.Name, resp.StatusCode, truncateRunes(strings.TrimSpace(string(errBody)), 240)))
	}

	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(contentType, "application/json") && !strings.Contains(contentType, "text/event-stream") {
		return e.parseNonStreamJSON(resp.Body, onChunk)
	}

	if err := e.parseSSEStream(resp.Body, onChunk); err != nil {
		return err
	}
	if onChunk != nil {
		onChunk(Chunk{EngineUsed: e.ID(), Done: true})
	}
	return nil
}

func (e *OpenAIEngine) parseNonStreamJSON(r io.Reader, onChunk func(Chunk)) error {
	body, err := io.ReadAll(io.LimitReader(r, 8*1024*1024))
	if err != nil {
		return err
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return fmt.Errorf("parse json chat response: %w", err)
	}
	if len(parsed.Choices) > 0 && parsed.Choices[0].Message.Content != "" && onChunk != nil {
		onChunk(Chunk{
			Delta:      parsed.Choices[0].Message.Content,
			EngineUsed: e.ID(),
		})
	}
	if onChunk != nil {
		onChunk(Chunk{EngineUsed: e.ID(), Done: true})
	}
	return nil
}

func (e *OpenAIEngine) parseSSEStream(r io.Reader, onChunk func(Chunk)) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" {
			continue
		}
		if data == "[DONE]" {
			return nil
		}

		var ev struct {
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
		}
		if err := json.Unmarshal([]byte(data), &ev); err != nil {
			continue
		}
		if ev.Error != nil && strings.TrimSpace(ev.Error.Message) != "" {
			return errors.New(i18n.Tf("模型源流式错误：%s", ev.Error.Message))
		}
		if len(ev.Choices) > 0 {
			delta := ev.Choices[0].Delta.Content
			if delta == "" {
				delta = ev.Choices[0].Message.Content
			}
			if delta != "" && onChunk != nil {
				onChunk(Chunk{
					Delta:      delta,
					EngineUsed: e.ID(),
				})
			}
		}
	}
	if err := scanner.Err(); err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("%s%w", i18n.T("读取 SSE 流失败："), err)
	}
	return nil
}

// GenerateStructured invokes StreamChat and strips outer Markdown fences.
func (e *OpenAIEngine) GenerateStructured(ctx context.Context, req StructuredRequest) (string, error) {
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

// ParseText implements importer.TextModelParser so custom OpenAI-compatible providers can clean
// and structure text extracted from DOCX/PPTX/TXT documents during import.
func (e *OpenAIEngine) ParseText(ctx context.Context, fileName string, rawText string) (string, error) {
	prompt := i18n.Tf(
		"以下是文档 `%s` 的原始提取文本，请将其整理为结构清晰、保留标题层级与公式的 Markdown 内容。若内容完全为乱码或无法辨识，请仅在第一行输出 `PARSE_ERROR: 无法辨识`。\n\n---\n%s",
		fileName, rawText,
	)
	return e.GenerateStructured(ctx, StructuredRequest{
		SystemPrompt: i18n.T("你是教材文档整理助手，请忠实保留原文信息并输出规范 Markdown。"),
		Prompt:       prompt,
	})
}

func buildOpenAIMessages(req ChatRequest) []map[string]string {
	msgs := make([]map[string]string, 0, len(req.Messages)+2)
	var sysParts []string
	if s := strings.TrimSpace(req.SystemPrompt); s != "" {
		sysParts = append(sysParts, s)
	}
	if ctxSum := strings.TrimSpace(req.ContextSummary); ctxSum != "" {
		sysParts = append(sysParts, i18n.T("## 当前学习上下文\n")+ctxSum)
	}
	if len(sysParts) > 0 {
		msgs = append(msgs, map[string]string{
			"role":    "system",
			"content": strings.Join(sysParts, "\n\n"),
		})
	}
	for _, m := range req.Messages {
		role := strings.TrimSpace(m.Role)
		if role != "system" && role != "user" && role != "assistant" {
			role = "user"
		}
		if strings.TrimSpace(m.Content) == "" {
			continue
		}
		msgs = append(msgs, map[string]string{
			"role":    role,
			"content": m.Content,
		})
	}
	if p := strings.TrimSpace(req.Prompt); p != "" {
		msgs = append(msgs, map[string]string{
			"role":    "user",
			"content": p,
		})
	}
	return msgs
}
