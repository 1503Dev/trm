// Package i18n provides the small amount of localization trm needs. Two
// languages are supported: English and Simplified Chinese. The system locale
// is detected automatically; TRM_LANG may be used to force a language.
package i18n

import (
	"fmt"
	"os"
	"strings"
	"sync/atomic"
)

// Language identifies a supported UI language.
type Language string

// Supported languages.
const (
	English           Language = "en"
	ChineseSimplified Language = "zh-hans"
)

var current atomic.Value // Language

func init() {
	current.Store(detect())
}

// Current returns the active language.
func Current() Language {
	return current.Load().(Language)
}

// Set changes the active language. It is mainly useful in tests.
func Set(lang Language) {
	if _, ok := messages[lang]; !ok {
		lang = English
	}
	current.Store(lang)
}

// T translates key. Arguments are formatted with fmt.Sprintf when provided.
// Missing keys fall back to English and finally to the key itself.
func T(key string, args ...any) string {
	s, ok := messages[Current()][key]
	if !ok {
		s, ok = messages[English][key]
		if !ok {
			s = key
		}
	}
	if len(args) > 0 {
		return fmt.Sprintf(s, args...)
	}
	return s
}

// detect returns the language implied by the environment and system locale.
func detect() Language {
	if v := os.Getenv("TRM_LANG"); v != "" {
		if lang, ok := parseLocale(v); ok {
			return lang
		}
	}
	if lang, ok := parseLocale(systemLocale()); ok {
		return lang
	}
	return English
}

// parseLocale recognizes the languages trm supports. Unsupported locales are
// reported as not recognized so the caller can fall back to English.
func parseLocale(locale string) (Language, bool) {
	locale = strings.ToLower(strings.TrimSpace(locale))
	if locale == "" {
		return "", false
	}
	switch {
	case strings.HasPrefix(locale, "zh"):
		return ChineseSimplified, true
	case strings.HasPrefix(locale, "en"):
		return English, true
	}
	return "", false
}
