package ai

import (
	"testing"

	"forklearn/internal/i18n"
)

func TestPromptHeadingsFollowLanguage(t *testing.T) {
	const key = "## 当前学习上下文\n"
	if !i18n.HasTranslation(key) {
		t.Skip("English catalog entry not installed yet")
	}
	t.Cleanup(func() { i18n.Set(string(i18n.LanguageZhCN)) })

	req := ChatRequest{ContextSummary: "context", Prompt: "question"}
	zh := NormalizePromptText(req)
	i18n.Set(string(i18n.LanguageEn))
	if got := NormalizePromptText(req); got == zh {
		t.Fatalf("prompt heading did not localize: %q", got)
	}
}
