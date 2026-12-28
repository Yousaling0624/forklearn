package curriculum

import (
	"testing"

	"forklearn/internal/i18n"
)

func TestSourceErrorFollowsLanguage(t *testing.T) {
	const key = "检测到原始教材片段为二进制或乱码旧数据，已拦截精讲生成，请重新导入或使用 AI Agent/MinerU 重新解析原文件"
	if !i18n.HasTranslation(key) {
		t.Skip("English catalog entry not installed yet")
	}
	t.Cleanup(func() { i18n.Set(string(i18n.LanguageZhCN)) })

	zh := ErrBinarySourceData.Error()
	i18n.Set(string(i18n.LanguageEn))
	if got := ErrBinarySourceData.Error(); got == zh {
		t.Fatalf("source sentinel error did not localize: %q", got)
	}
}
