package runtimeenv

import (
	"testing"

	"forklearn/internal/i18n"
)

func TestStageLabelsFollowLanguage(t *testing.T) {
	const key = "检查运行环境与磁盘空间"
	if !i18n.HasTranslation(key) {
		t.Skip("English catalog entry not installed yet")
	}
	t.Cleanup(func() { i18n.Set(string(i18n.LanguageZhCN)) })

	zh := StageLabel(StageChecking)
	i18n.Set(string(i18n.LanguageEn))
	if got := StageLabel(StageChecking); got == zh {
		t.Fatalf("StageLabel did not localize: %q", got)
	}
}

func TestLocalizedSentinelError(t *testing.T) {
	const key = "未检测到本机 Node.js / npm 或 Bun 运行环境"
	if !i18n.HasTranslation(key) {
		t.Skip("English catalog entry not installed yet")
	}
	t.Cleanup(func() { i18n.Set(string(i18n.LanguageZhCN)) })

	zh := ErrNodeNotInstalled.Error()
	i18n.Set(string(i18n.LanguageEn))
	if got := ErrNodeNotInstalled.Error(); got == zh {
		t.Fatalf("sentinel error did not localize: %q", got)
	}
}
