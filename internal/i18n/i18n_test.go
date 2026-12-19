package i18n

import "testing"

func TestParseLocale(t *testing.T) {
	tests := []struct {
		locale string
		want   Language
		ok     bool
	}{
		{"zh_CN.UTF-8", ChineseSimplified, true},
		{"zh-Hans-CN", ChineseSimplified, true},
		{"zh", ChineseSimplified, true},
		{"en_US.UTF-8", English, true},
		{"en-GB", English, true},
		{"fr_FR.UTF-8", "", false},
		{"C", "", false},
		{"", "", false},
	}
	for _, tc := range tests {
		got, ok := parseLocale(tc.locale)
		if got != tc.want || ok != tc.ok {
			t.Errorf("parseLocale(%q) = (%q, %v), want (%q, %v)", tc.locale, got, ok, tc.want, tc.ok)
		}
	}
}

func TestDetect(t *testing.T) {
	t.Setenv("TRM_LANG", "zh-Hans")
	if got := detect(); got != ChineseSimplified {
		t.Errorf("detect with TRM_LANG=zh-Hans = %q, want zh-hans", got)
	}

	t.Setenv("TRM_LANG", "")
	t.Setenv("LC_ALL", "en_US.UTF-8")
	if got := detect(); got != English {
		t.Errorf("detect with LC_ALL=en_US.UTF-8 = %q, want en", got)
	}
	t.Setenv("LC_ALL", "zh_CN.UTF-8")
	if got := detect(); got != ChineseSimplified {
		t.Errorf("detect with LC_ALL=zh_CN.UTF-8 = %q, want zh-hans", got)
	}
}

func TestTranslate(t *testing.T) {
	old := Current()
	t.Cleanup(func() { Set(old) })

	Set(ChineseSimplified)
	if got := T("new.created", "demo"); got != `已创建会话 "demo"。` {
		t.Errorf("Chinese message = %q", got)
	}
	Set(English)
	if got := T("new.created", "demo"); got != `Created session "demo".` {
		t.Errorf("English message = %q", got)
	}
	if got := T("missing.key"); got != "missing.key" {
		t.Errorf("missing key = %q", got)
	}
}

func TestMessageCatalogsMatch(t *testing.T) {
	for key := range messages[English] {
		if _, ok := messages[ChineseSimplified][key]; !ok {
			t.Errorf("Chinese catalog is missing %q", key)
		}
	}
	for key := range messages[ChineseSimplified] {
		if _, ok := messages[English][key]; !ok {
			t.Errorf("English catalog is missing %q", key)
		}
	}
}
