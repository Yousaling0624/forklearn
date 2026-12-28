package i18n

import (
	"fmt"
	"strings"
	"sync/atomic"
)

// Language identifies a supported UI language.
type Language string

const (
	LanguageZhCN Language = "zh-CN"
	LanguageEn   Language = "en"
)

// SettingKey is the app_settings key used to persist the selected UI language.
const SettingKey = "ui_language_v1"

var currentLanguage atomic.Value

func init() {
	currentLanguage.Store(LanguageZhCN)
}

// Normalize maps common language tags to a supported language, defaulting to zh-CN.
func Normalize(tag string) Language {
	normalized := strings.ToLower(strings.TrimSpace(tag))
	switch {
	case normalized == "en", strings.HasPrefix(normalized, "en-"), strings.HasPrefix(normalized, "en_"), strings.HasPrefix(normalized, "en."):
		return LanguageEn
	default:
		return LanguageZhCN
	}
}

// Set changes the process-wide UI language and returns the normalized value.
func Set(tag string) Language {
	lang := Normalize(tag)
	currentLanguage.Store(lang)
	return lang
}

// Current returns the active UI language.
func Current() Language {
	return currentLanguage.Load().(Language)
}

// T returns the localized copy for source. Chinese source strings are the stable message keys,
// so untranslated or newly added copy safely falls back to Chinese.
func T(source string) string {
	if Current() == LanguageEn {
		if translated, ok := englishCatalog[source]; ok {
			return translated
		}
	}
	return source
}

// Tf localizes a format string and applies formatting arguments.
func Tf(source string, args ...any) string {
	return fmt.Sprintf(T(source), args...)
}

// HasTranslation reports whether source has an English catalog entry.
func HasTranslation(source string) bool {
	_, ok := englishCatalog[source]
	return ok
}
