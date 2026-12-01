package i18n

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAIDevelopmentFirstPromptsIncludeConnectionCommands(t *testing.T) {
	for _, lang := range []string{DefaultLang, English} {
		for _, key := range []string{"ai_development.first_prompt", "ai_development.first_prompt_php"} {
			prompt := T(lang, key)
			for _, required := range []string{
				`bash .wp-panel-ai/connect.sh 'echo SSH_OK'`,
				`.\.wp-panel-ai\connect.ps1 'echo SSH_OK'`,
				"scp -B -F .wp-panel-ai/ssh_config -i .wp-panel-ai/id_ed25519 -o UserKnownHostsFile=.wp-panel-ai/known_hosts wp-panel-ai:WP-PANEL-AI-HANDOFF.md",
				".wp-panel-ai/CONNECTION.md",
			} {
				if !strings.Contains(prompt, required) {
					t.Errorf("%s %s missing %q", lang, key, required)
				}
			}
		}
	}
}

func TestNormalizeLang(t *testing.T) {
	tests := map[string]string{
		"":      DefaultLang,
		"zh":    DefaultLang,
		"zh_CN": DefaultLang,
		"en":    English,
		"en_us": English,
	}
	for input, want := range tests {
		if got := NormalizeLang(input); got != want {
			t.Fatalf("NormalizeLang(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestTranslateAndFallback(t *testing.T) {
	if got := T(English, "nav.dashboard"); got != "Dashboard" {
		t.Fatalf("English dashboard = %q", got)
	}
	if got := T("bad", "nav.dashboard"); got != "控制台" {
		t.Fatalf("default language dashboard = %q", got)
	}

	originalMessages := messages
	messages = map[string]map[string]any{
		DefaultLang: {"sample": map[string]any{"fallback": "中文回退"}},
		English:     {"sample": map[string]any{}},
	}
	t.Cleanup(func() {
		messages = originalMessages
	})
	if got := T(English, "sample.fallback"); got != "中文回退" {
		t.Fatalf("English missing key fallback = %q", got)
	}
	if got := T(English, "missing.key"); got != "missing.key" {
		t.Fatalf("missing key = %q", got)
	}
}

func TestLangFromRequest(t *testing.T) {
	req := httptest.NewRequest("GET", "/panel?lang=en-US", nil)
	if got := LangFromRequest(req); got != English {
		t.Fatalf("query lang = %q", got)
	}

	req = httptest.NewRequest("GET", "/panel", nil)
	req.AddCookie(&http.Cookie{Name: CookieName, Value: English})
	if got := LangFromRequest(req); got != English {
		t.Fatalf("cookie lang = %q", got)
	}
}
