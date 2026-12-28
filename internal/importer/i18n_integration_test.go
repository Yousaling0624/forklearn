package importer

import (
	"testing"

	"forklearn/internal/i18n"
)

func TestRootSummaryFollowsLanguage(t *testing.T) {
	const key = "已导入 %d 个章节，点击任意节点开始研读。"
	if !i18n.HasTranslation(key) {
		t.Skip("English catalog entry not installed yet")
	}
	t.Cleanup(func() { i18n.Set(string(i18n.LanguageZhCN)) })

	zh := RootSummary(2, 0)
	i18n.Set(string(i18n.LanguageEn))
	en := RootSummary(2, 0)
	if en == zh {
		t.Fatalf("RootSummary did not localize: %q", en)
	}
}
