package executor

import (
	"strings"
	"testing"
)

func TestTablePrefixFromOptionsTable(t *testing.T) {
	tests := map[string]string{
		"wp_options":            "wp_",
		"wp_sadfasdfasfoptions": "wp_sadfasdfasf",
		"wp_ab12cd34_options":   "wp_ab12cd34_",
		"custom123_options":     "custom123_",
	}

	for tableName, want := range tests {
		got, ok := tablePrefixFromOptionsTable(tableName)
		if !ok {
			t.Fatalf("expected %q to be parsed", tableName)
		}
		if got != want {
			t.Fatalf("tablePrefixFromOptionsTable(%q) = %q, want %q", tableName, got, want)
		}
	}
}

func TestTablePrefixFromOptionsTableRejectsInvalidPrefix(t *testing.T) {
	if _, ok := tablePrefixFromOptionsTable("bad-prefix_options"); ok {
		t.Fatal("expected invalid table prefix to be rejected")
	}
}

func TestSiteDatabaseGrant(t *testing.T) {
	for _, tc := range []struct{ name, target string }{
		{"db_blog_123", "db\\_blog\\_123"},
		{"db__blog", "db\\_\\_blog"},
		{"plain", "plain"},
	} {
		got := siteDatabaseGrant(tc.name, "user_blog")
		want := "GRANT ALL PRIVILEGES ON `" + tc.target + "`.* TO 'user_blog'@'localhost';"
		if got != want {
			t.Fatalf("grant = %q, want %q", got, want)
		}
		// Simulate SHOW GRANTS as emitted by mariadb --batch.
		line := strings.ReplaceAll(strings.TrimSuffix(got, ";"), `\`, `\\`)
		if err := verifyAIDevelopmentGrants(tc.name, line); err != nil {
			t.Fatalf("grant for %q rejected: %v", tc.name, err)
		}
	}
}
