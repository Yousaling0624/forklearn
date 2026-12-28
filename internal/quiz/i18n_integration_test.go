package quiz

import (
	"testing"

	"forklearn/internal/i18n"
)

func TestExerciseTypeLabelsFollowLanguage(t *testing.T) {
	const key = "仅单选题（single_choice）"
	if !i18n.HasTranslation(key) {
		t.Skip("English catalog entry not installed yet")
	}
	t.Cleanup(func() { i18n.Set(string(i18n.LanguageZhCN)) })

	zh := qTypePrefLabel("single_choice")
	i18n.Set(string(i18n.LanguageEn))
	if got := qTypePrefLabel("single_choice"); got == zh {
		t.Fatalf("exercise type label did not localize: %q", got)
	}
}
